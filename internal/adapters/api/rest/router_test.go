package rest

import (
	"bytes"
	"context"
	"encoding/json"
	"log"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"sync"
	"testing"
	"time"

	"github.com/go-chi/chi/v5"
	"github.com/google/uuid"
	orderRepository "gophermart/internal/order/repository"
	userRepository "gophermart/internal/user/repository"
	"gophermart/internal/user/service"
	"gophermart/internal/user/types"
	"gophermart/pkg/config"
	"gophermart/pkg/db"
	"gophermart/pkg/network"
)

var (
	containerSync sync.Once
	c             container
)

type container struct {
	pool      *db.Pool
	conf      *config.Config
	logger    *slog.Logger
	ur        *userRepository.UserRepository
	or        *orderRepository.OrderRepository
	as        *service.AuthService
	cs        *service.CookieService
	resp      *network.Response
	chiRouter *chi.Mux
}

func getContainer() *container {
	containerSync.Do(func() {
		ctx := context.Background()
		conf, err := config.NewConfig(ctx, "../../../../pkg/config")
		if err != nil {
			log.Fatal(err)
		}

		conf.DSN = "postgres://root:root@localhost:5432/gophermart_test?sslmode=disable"
		conf.Address = "localhost:8889"

		logger := slog.Default()
		pool := db.NewPoolConn(ctx, logger, conf)
		ur := userRepository.NewRepository(pool)
		or := orderRepository.NewRepository(pool)
		authService := service.NewAuthService(conf)
		cookieService := service.NewCookieService(conf)
		response := network.NewResponse(logger, conf)
		c = container{
			conf:      conf,
			pool:      pool,
			logger:    logger,
			ur:        ur,
			or:        or,
			as:        authService,
			cs:        cookieService,
			resp:      response,
			chiRouter: NewRouter(logger, ur, or, authService, cookieService, response),
		}
	})

	return &c
}

func getRouter() *router {
	c := getContainer()
	return &router{
		logger:    c.logger,
		ur:        c.ur,
		or:        c.or,
		as:        c.as,
		cs:        c.cs,
		resp:      c.resp,
		chiRouter: c.chiRouter,
	}
}

func teardown(pool *db.Pool) {
	ctx := context.Background()
	conn := pool.GetConn(ctx)
	defer conn.Release()

	_, err := conn.Exec(ctx, "TRUNCATE TABLE users, balances, orders, withdrawals")
	if err != nil {
		log.Fatal(err)
	}
}

func TestRegisterUser(t *testing.T) {
	c := getContainer()

	hashedPass, _ := service.HashPassword("password")
	userUUID := uuid.New()
	tests := []struct {
		name      string
		users     []*service.User
		newLogins []string
		want      int
		srcBody   string
	}{
		{
			name:      "OK",
			users:     make([]*service.User, 0),
			newLogins: []string{"testUser"},
			want:      http.StatusOK,
		},
		{
			name: "Duplicate",
			users: []*service.User{{
				UUID:     userUUID,
				Login:    "testUser1",
				Password: hashedPass,
			}},
			newLogins: []string{"testUser1"},
			want:      http.StatusConflict,
		},
		{
			name:      "Bad request",
			users:     make([]*service.User, 0),
			newLogins: []string{"testUser"},
			want:      http.StatusBadRequest,
			srcBody:   `{"error":"invalid request"}`,
		},
		{
			name:      "Server error",
			users:     make([]*service.User, 0),
			newLogins: []string{"testUser"},
			want:      http.StatusInternalServerError,
			srcBody:   `{"error":"internal server error"`,
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			defer teardown(c.pool)
			for _, user := range tt.users {
				_ = c.ur.CreateUser(context.Background(), user)
			}

			host := "http://" + c.conf.GetAddress()
			for _, newLogin := range tt.newLogins {
				var data []byte
				if tt.srcBody == "" {
					form := types.RegisterForm{
						Login: types.Login(newLogin),
						PasswordForm: types.PasswordForm{
							Password: "password",
						},
					}
					data, _ = json.Marshal(form)
				} else {
					data = []byte(tt.srcBody)
				}

				w := httptest.NewRecorder()
				req := httptest.NewRequest(
					http.MethodPost,
					host+"/api/user/register",
					bytes.NewReader(data),
				)
				getRouter().chiRouter.ServeHTTP(w, req)

				if w.Code != tt.want {
					t.Errorf("got %v, want %v", w.Code, tt.want)
				}
			}
		})
	}
}

func TestLoginUser(t *testing.T) {
	c := getContainer()

	hashedPass, _ := service.HashPassword("password")
	userUUID := uuid.New()
	tests := []struct {
		name    string
		users   []*service.User
		login   string
		pass    string
		want    int
		srcBody string
	}{
		{
			name: "OK",
			users: []*service.User{{
				UUID:     userUUID,
				Login:    "testUser1",
				Password: hashedPass,
			}},
			login: "testUser1",
			pass:  "password",
			want:  http.StatusOK,
		},
		{
			name: "Invalid credentials",
			users: []*service.User{{
				UUID:     userUUID,
				Login:    "testUser1",
				Password: hashedPass,
			}},
			login: "testUser1",
			pass:  "invalid",
			want:  http.StatusUnauthorized,
		},
		{
			name:    "Bad request",
			users:   make([]*service.User, 0),
			want:    http.StatusBadRequest,
			srcBody: `{"error":"invalid request"}`,
		},
		{
			name:    "Server error",
			users:   make([]*service.User, 0),
			want:    http.StatusInternalServerError,
			srcBody: `{"error":"internal server error"`,
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			defer teardown(c.pool)
			for _, user := range tt.users {
				_ = c.ur.CreateUser(context.Background(), user)
			}

			host := "http://" + c.conf.GetAddress()
			var data []byte
			if tt.srcBody == "" {
				form := types.LoginForm{
					Login: types.Login(tt.login),
					PasswordForm: types.PasswordForm{
						Password: types.PasswordPlain(tt.pass),
					},
				}
				data, _ = json.Marshal(form)
			} else {
				data = []byte(tt.srcBody)
			}

			w := httptest.NewRecorder()
			req := httptest.NewRequest(
				http.MethodPost,
				host+"/api/user/login",
				bytes.NewReader(data),
			)
			getRouter().chiRouter.ServeHTTP(w, req)

			if w.Code != tt.want {
				t.Errorf("got %v, want %v", w.Code, tt.want)
			}
		})
	}
}

func TestSaveOrder(t *testing.T) {
	c := getContainer()

	hashedPass, _ := service.HashPassword("password")
	userUUID := uuid.New()
	userUUID2 := uuid.New()
	tests := []struct {
		name    string
		users   []*service.User
		orders  []*orderRepository.Order
		want    int
		srcBody string
	}{
		{
			name: "Success save order by owner",
			users: []*service.User{{
				UUID:     userUUID,
				Login:    "testUser1",
				Password: hashedPass,
			}},
			srcBody: "12345678903",
			want:    http.StatusAccepted,
		},
		{
			name: "Duplicate save order by owner",
			users: []*service.User{{
				UUID:     userUUID,
				Login:    "testUser1",
				Password: hashedPass,
			}},
			orders: []*orderRepository.Order{
				{
					OwnerUUID: userUUID,
					Number:    12345678903,
					Status:    "PROCESSING",
				},
			},
			srcBody: "12345678903",
			want:    http.StatusOK,
		},
		{
			name: "Bad request",
			users: []*service.User{{
				UUID:     userUUID,
				Login:    "testUser1",
				Password: hashedPass,
			}},
			want: http.StatusBadRequest,
		},
		{
			name: "Not authorized",
			want: http.StatusUnauthorized,
		},
		{
			name: "Duplicate save order by another user",
			users: []*service.User{{
				UUID:     userUUID,
				Login:    "testUser1",
				Password: hashedPass,
			}, {
				UUID:     userUUID2,
				Login:    "testUser2",
				Password: hashedPass,
			}},
			orders: []*orderRepository.Order{
				{
					OwnerUUID: userUUID,
					Number:    12345678903,
					Status:    "PROCESSING",
				},
			},
			srcBody: "12345678903",
			want:    http.StatusConflict,
		},
		{
			name: "Invalid number",
			users: []*service.User{{
				UUID:     userUUID,
				Login:    "testUser1",
				Password: hashedPass,
			}},
			srcBody: "12345678904",
			want:    http.StatusUnprocessableEntity,
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			defer teardown(c.pool)
			for _, user := range tt.users {
				_ = c.ur.CreateUser(context.Background(), user)
			}
			for _, order := range tt.orders {
				_ = c.or.SaveOrder(context.Background(), order)
			}

			data := []byte(tt.srcBody)

			w := httptest.NewRecorder()
			req := httptest.NewRequest(
				http.MethodPost,
				"http://"+c.conf.GetAddress()+"/api/user/orders",
				bytes.NewReader(data),
			)

			if len(tt.users) > 0 {
				firstUser := tt.users[len(tt.users)-1]
				auth, _ := c.as.NewAuth(firstUser)
				cookieAToken := c.cs.BuildAccessTokenCookie(auth.GetAccessTokenEncoded())
				req.AddCookie(cookieAToken)
			}

			getRouter().chiRouter.ServeHTTP(w, req)

			if w.Code != tt.want {
				t.Errorf("got %v, want %v", w.Code, tt.want)
			}
		})
	}
}

func TestGetOrders(t *testing.T) {
	c := getContainer()

	hashedPass, _ := service.HashPassword("password")
	userUUID := uuid.New()
	userUUID2 := uuid.New()
	tests := []struct {
		name   string
		users  []*service.User
		orders []*orderRepository.Order
		want   struct {
			code     int
			respData []*orderRepository.Order
		}
	}{
		{
			name: "Success get orders",
			users: []*service.User{{
				UUID:     userUUID,
				Login:    "testUser1",
				Password: hashedPass,
			}},
			orders: []*orderRepository.Order{
				{
					OwnerUUID:  userUUID,
					Number:     9278923470,
					Status:     "PROCESSED",
					Accrual:    500,
					UploadedAt: parseTime("2020-12-10T15:15:45+03:00"),
				},
				{
					OwnerUUID:  userUUID,
					Number:     12345678903,
					Status:     "PROCESSING",
					UploadedAt: parseTime("2020-12-10T15:12:01+03:00"),
				},
				{
					OwnerUUID:  userUUID,
					Number:     346436439,
					Status:     "INVALID",
					UploadedAt: parseTime("2020-12-09T16:09:53+03:00"),
				},
			},
			want: struct {
				code     int
				respData []*orderRepository.Order
			}{
				code: http.StatusOK,
				respData: []*orderRepository.Order{
					{
						OwnerUUID:  userUUID,
						Number:     9278923470,
						Status:     "PROCESSED",
						Accrual:    500,
						UploadedAt: parseTime("2020-12-10T15:15:45+03:00"),
					},
					{
						OwnerUUID:  userUUID,
						Number:     12345678903,
						Status:     "PROCESSING",
						UploadedAt: parseTime("2020-12-10T15:12:01+03:00"),
					},
					{
						OwnerUUID:  userUUID,
						Number:     346436439,
						Status:     "INVALID",
						UploadedAt: parseTime("2020-12-09T16:09:53+03:00"),
					},
				},
			},
		},
		{
			name: "Get empty orders",
			users: []*service.User{{
				UUID:     userUUID,
				Login:    "testUser1",
				Password: hashedPass,
			}, {
				UUID:     userUUID2,
				Login:    "testUser2",
				Password: hashedPass,
			}},
			orders: []*orderRepository.Order{
				{
					OwnerUUID:  userUUID2,
					Number:     9278923470,
					Status:     "PROCESSED",
					Accrual:    500,
					UploadedAt: parseTime("2020-12-10T15:15:45+03:00"),
				},
				{
					OwnerUUID:  userUUID2,
					Number:     12345678903,
					Status:     "PROCESSING",
					UploadedAt: parseTime("2020-12-10T15:12:01+03:00"),
				},
				{
					OwnerUUID:  userUUID2,
					Number:     346436439,
					Status:     "INVALID",
					UploadedAt: parseTime("2020-12-09T16:09:53+03:00"),
				},
			},
			want: struct {
				code     int
				respData []*orderRepository.Order
			}{
				code: http.StatusNoContent,
			},
		},
		{
			name: "Not authorized",
			want: struct {
				code     int
				respData []*orderRepository.Order
			}{
				code: http.StatusUnauthorized,
			},
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			defer teardown(c.pool)
			for _, user := range tt.users {
				_ = c.ur.CreateUser(context.Background(), user)
			}
			for _, order := range tt.orders {
				_ = c.or.SaveOrder(context.Background(), order)
			}

			w := httptest.NewRecorder()
			req := httptest.NewRequest(
				http.MethodGet,
				"http://"+c.conf.GetAddress()+"/api/user/orders",
				nil,
			)

			if len(tt.users) > 0 {
				firstUser := tt.users[0]
				auth, _ := c.as.NewAuth(firstUser)
				cookieAToken := c.cs.BuildAccessTokenCookie(auth.GetAccessTokenEncoded())
				req.AddCookie(cookieAToken)
			}

			getRouter().chiRouter.ServeHTTP(w, req)

			if w.Code != tt.want.code {
				t.Errorf("got %v, want %v", w.Code, tt.want)
			}
			if w.Body.Len() > 0 {
				var respData []orderRepository.Order
				_ = json.Unmarshal(w.Body.Bytes(), &respData)

				if len(respData) != len(tt.want.respData) {
					t.Errorf(
						"got items count %v, want %v count",
						len(respData),
						len(tt.want.respData),
					)
				}

				if len(respData) == len(tt.want.respData) {
					rd, _ := json.Marshal(respData)
					wantRd, _ := json.Marshal(tt.want.respData)

					if !bytes.Equal(rd, wantRd) {
						t.Error("json's body does not match")
					}
				}
			}
		})
	}
}

func TestGetBalance(t *testing.T) {
	c := getContainer()

	hashedPass, _ := service.HashPassword("password")
	userUUID := uuid.New()
	userUUID2 := uuid.New()
	tests := []struct {
		name     string
		users    []*service.User
		balances []orderRepository.Balance
		want     struct {
			code     int
			respData orderRepository.Balance
		}
	}{
		{
			name: "Success",
			users: []*service.User{{
				UUID:     userUUID,
				Login:    "testUser1",
				Password: hashedPass,
			}, {
				UUID:     userUUID2,
				Login:    "testUser2",
				Password: hashedPass,
			}},
			balances: []orderRepository.Balance{
				{
					OwnerUUID: userUUID,
					Current:   500.5,
					Withdrawn: 42,
				},
				{
					OwnerUUID: userUUID2,
					Current:   10,
					Withdrawn: 0,
				},
			},
			want: struct {
				code     int
				respData orderRepository.Balance
			}{
				code: http.StatusOK,
				respData: orderRepository.Balance{
					OwnerUUID: userUUID,
					Current:   500.5,
					Withdrawn: 42,
				},
			},
		},
		{
			name: "Not authorized",
			want: struct {
				code     int
				respData orderRepository.Balance
			}{
				code: http.StatusUnauthorized,
			},
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			defer teardown(c.pool)
			for _, user := range tt.users {
				_ = c.ur.CreateUser(context.Background(), user)
			}
			for _, balance := range tt.balances {
				_ = c.or.CreateBalance(context.Background(), &balance)
			}
			w := httptest.NewRecorder()
			req := httptest.NewRequest(
				http.MethodGet,
				"http://"+c.conf.GetAddress()+"/api/user/balance",
				nil,
			)

			if len(tt.users) > 0 {
				firstUser := tt.users[0]
				auth, _ := c.as.NewAuth(firstUser)
				cookieAToken := c.cs.BuildAccessTokenCookie(auth.GetAccessTokenEncoded())
				req.AddCookie(cookieAToken)
			}

			getRouter().chiRouter.ServeHTTP(w, req)

			if w.Code != tt.want.code {
				t.Errorf("got %v, want %v", w.Code, tt.want)
			}
			if w.Body.Len() > 0 {
				var respData orderRepository.Balance
				_ = json.Unmarshal(w.Body.Bytes(), &respData)

				rd, _ := json.Marshal(respData)
				wantRd, _ := json.Marshal(tt.want.respData)

				if !bytes.Equal(rd, wantRd) {
					t.Error("json's body does not match")
				}
			}
		})
	}
}

func TestSaveWithdraw(t *testing.T) {
	c := getContainer()

	hashedPass, _ := service.HashPassword("password")
	userUUID := uuid.New()
	userUUID2 := uuid.New()
	tests := []struct {
		name     string
		users    []*service.User
		balances []orderRepository.Balance
		orders   []orderRepository.Order
		want     struct {
			code int
		}
	}{
		{
			name: "Success",
			users: []*service.User{{
				UUID:     userUUID,
				Login:    "testUser1",
				Password: hashedPass,
			}, {
				UUID:     userUUID2,
				Login:    "testUser2",
				Password: hashedPass,
			}},
			balances: []orderRepository.Balance{
				{
					OwnerUUID: userUUID,
					Current:   500.5,
					Withdrawn: 42,
				},
				{
					OwnerUUID: userUUID2,
					Current:   10,
					Withdrawn: 0,
				},
			},
			orders: []orderRepository.Order{
				{
					OwnerUUID: userUUID,
					Number:    12345678903,
					Status:    "PROCESSED",
				},
			},
			want: struct {
				code int
			}{
				code: http.StatusOK,
			},
		},
		{
			name: "Not enough money",
			users: []*service.User{{
				UUID:     userUUID,
				Login:    "testUser1",
				Password: hashedPass,
			}, {
				UUID:     userUUID2,
				Login:    "testUser2",
				Password: hashedPass,
			}},
			balances: []orderRepository.Balance{
				{
					OwnerUUID: userUUID,
					Current:   100,
					Withdrawn: 42,
				},
				{
					OwnerUUID: userUUID2,
					Current:   10,
					Withdrawn: 0,
				},
			},
			orders: []orderRepository.Order{
				{
					OwnerUUID: userUUID,
					Number:    12345678903,
					Status:    "PROCESSED",
				},
			},
			want: struct {
				code int
			}{
				code: http.StatusPaymentRequired,
			},
		},
		{
			name: "Undefined order number",
			users: []*service.User{{
				UUID:     userUUID,
				Login:    "testUser1",
				Password: hashedPass,
			}, {
				UUID:     userUUID2,
				Login:    "testUser2",
				Password: hashedPass,
			}},
			balances: []orderRepository.Balance{
				{
					OwnerUUID: userUUID,
					Current:   100,
					Withdrawn: 42,
				},
				{
					OwnerUUID: userUUID2,
					Current:   10,
					Withdrawn: 0,
				},
			},
			want: struct {
				code int
			}{
				code: http.StatusUnprocessableEntity,
			},
		},
		{
			name: "Not authorized",
			want: struct {
				code int
			}{
				code: http.StatusUnauthorized,
			},
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			defer teardown(c.pool)
			for _, user := range tt.users {
				_ = c.ur.CreateUser(context.Background(), user)
			}
			for _, balance := range tt.balances {
				_ = c.or.CreateBalance(context.Background(), &balance)
			}
			for _, order := range tt.orders {
				_ = c.or.SaveOrder(context.Background(), &order)
			}

			withdrawal := orderRepository.Withdrawal{
				OwnerUUID: userUUID,
				Order:     12345678903,
				Sum:       500,
			}
			data, _ := json.Marshal(withdrawal)

			w := httptest.NewRecorder()
			req := httptest.NewRequest(
				http.MethodPost,
				"http://"+c.conf.GetAddress()+"/api/user/balance/withdraw",
				bytes.NewReader(data),
			)

			if len(tt.users) > 0 {
				firstUser := tt.users[0]
				auth, _ := c.as.NewAuth(firstUser)
				cookieAToken := c.cs.BuildAccessTokenCookie(auth.GetAccessTokenEncoded())
				req.AddCookie(cookieAToken)
			}

			getRouter().chiRouter.ServeHTTP(w, req)

			if w.Code != tt.want.code {
				t.Errorf("got %v, want %v", w.Code, tt.want)
			}
		})
	}
}

func TestGetWithdrawals(t *testing.T) {
	c := getContainer()

	hashedPass, _ := service.HashPassword("password")
	userUUID := uuid.New()
	userUUID2 := uuid.New()
	tests := []struct {
		name        string
		users       []*service.User
		balances    []orderRepository.Balance
		orders      []orderRepository.Order
		withdrawals []orderRepository.Withdrawal
		want        struct {
			code     int
			respData []orderRepository.Withdrawal
		}
	}{
		{
			name: "Success",
			users: []*service.User{{
				UUID:     userUUID,
				Login:    "testUser1",
				Password: hashedPass,
			}, {
				UUID:     userUUID2,
				Login:    "testUser2",
				Password: hashedPass,
			}},
			balances: []orderRepository.Balance{
				{
					OwnerUUID: userUUID,
					Current:   500.5,
					Withdrawn: 42,
				},
				{
					OwnerUUID: userUUID2,
					Current:   10,
					Withdrawn: 0,
				},
			},
			orders: []orderRepository.Order{
				{
					OwnerUUID: userUUID,
					Number:    12345678903,
					Status:    "PROCESSED",
				},
			},
			withdrawals: []orderRepository.Withdrawal{
				{
					OwnerUUID: userUUID,
					Order:     12345678903,
					Sum:       500,
				},
			},
			want: struct {
				code     int
				respData []orderRepository.Withdrawal
			}{
				code: http.StatusOK,
				respData: []orderRepository.Withdrawal{
					{
						OwnerUUID: userUUID,
						Order:     12345678903,
						Sum:       500,
					},
				},
			},
		},
		{
			name: "Empty list",
			users: []*service.User{{
				UUID:     userUUID,
				Login:    "testUser1",
				Password: hashedPass,
			}},
			balances: []orderRepository.Balance{
				{
					OwnerUUID: userUUID,
					Current:   500.5,
					Withdrawn: 42,
				},
				{
					OwnerUUID: userUUID2,
					Current:   10,
					Withdrawn: 0,
				},
			},
			orders: []orderRepository.Order{
				{
					OwnerUUID: userUUID,
					Number:    12345678903,
					Status:    "PROCESSED",
				},
			},
			want: struct {
				code     int
				respData []orderRepository.Withdrawal
			}{
				code: http.StatusNoContent,
			},
		},
		{
			name: "Not authorized",
			want: struct {
				code     int
				respData []orderRepository.Withdrawal
			}{
				code:     http.StatusUnauthorized,
				respData: []orderRepository.Withdrawal{},
			},
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			defer teardown(c.pool)
			for _, user := range tt.users {
				_ = c.ur.CreateUser(context.Background(), user)
			}
			for _, balance := range tt.balances {
				_ = c.or.CreateBalance(context.Background(), &balance)
			}
			for _, order := range tt.orders {
				_ = c.or.SaveOrder(context.Background(), &order)
			}
			for _, withdrawal := range tt.withdrawals {
				_ = c.or.SaveWithdrawal(context.Background(), &withdrawal)
			}

			w := httptest.NewRecorder()
			req := httptest.NewRequest(
				http.MethodGet,
				"http://"+c.conf.GetAddress()+"/api/user/withdrawals",
				nil,
			)

			if len(tt.users) > 0 {
				firstUser := tt.users[0]
				auth, _ := c.as.NewAuth(firstUser)
				cookieAToken := c.cs.BuildAccessTokenCookie(auth.GetAccessTokenEncoded())
				req.AddCookie(cookieAToken)
			}

			getRouter().chiRouter.ServeHTTP(w, req)

			if w.Code != tt.want.code {
				t.Errorf("got %v, want %v", w.Code, tt.want.code)
			}

			if w.Body.Len() > 0 {
				var respData []orderRepository.Withdrawal
				_ = json.Unmarshal(w.Body.Bytes(), &respData)

				if len(respData) != len(tt.want.respData) {
					t.Errorf(
						"got items count %v, want %v count",
						len(respData),
						len(tt.want.respData),
					)
				}

				if len(respData) > 0 {
					if respData[0].Order != tt.want.respData[0].Order {
						t.Errorf("got %v, want %v", respData[0].Order, tt.want.respData[0].Order)
					}
				}
			}
		})
	}
}

func parseTime(t string) time.Time {
	v, _ := time.Parse(time.RFC3339, t)
	return v.UTC()
}
