package rest

import (
	"encoding/json"
	"errors"
	"io"
	"log/slog"
	"net/http"
	"strconv"

	"github.com/go-chi/chi/v5"
	"github.com/go-chi/chi/v5/middleware"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/phedde/luhn-algorithm"
	orderRepository "gophermart/internal/order/repository"
	userRepository "gophermart/internal/user/repository"
	"gophermart/internal/user/service"
	"gophermart/internal/user/types"
	"gophermart/pkg/network"
)

type router struct {
	logger    *slog.Logger
	ur        *userRepository.UserRepository
	or        *orderRepository.OrderRepository
	as        *service.AuthService
	cs        *service.CookieService
	resp      *network.Response
	chiRouter *chi.Mux
}

func NewRouter(
	logger *slog.Logger,
	ur *userRepository.UserRepository,
	or *orderRepository.OrderRepository,
	as *service.AuthService,
	cs *service.CookieService,
	resp *network.Response,
) *chi.Mux {
	rt := &router{
		logger:    logger,
		ur:        ur,
		or:        or,
		as:        as,
		cs:        cs,
		resp:      resp,
		chiRouter: chi.NewRouter(),
	}

	rt.registerMiddlewares()
	rt.registerRoutes()

	return rt.chiRouter
}

func (rt *router) GetChiRouter() chi.Router {
	return rt.chiRouter
}

func (rt *router) registerMiddlewares() {
	rt.chiRouter.Use(Logger)
	rt.chiRouter.Use(middleware.SetHeader("Content-Type", "application/json"))
	rt.chiRouter.Use(middleware.RequestID)
	rt.chiRouter.Use(middleware.Compress(5))
	rt.chiRouter.Use(middleware.Throttle(1))
	rt.chiRouter.Use(middleware.Recoverer)
}

func (rt *router) registerRoutes() {
	rt.chiRouter.Route("/api/orders", func(r chi.Router) {
		r.Get("/{number}", rt.getPublicOrder())
	})
	rt.chiRouter.Route("/api/user", func(r chi.Router) {
		r.Post("/register", rt.registerUser())
		r.Post("/login", rt.loginUser())

		r.With(Auth).Get("/orders", rt.getUserOrders())
		r.With(Auth).Post("/orders", rt.saveOrder())
		r.With(Auth).Get("/balance", rt.getUserBalance())
		r.With(Auth).Post("/balance/withdraw", rt.withdrawalUserBalance())
		r.With(Auth).Get("/withdrawals", rt.getWithdrawalsUserBalance())
	})
}

func (rt *router) getPublicOrder() http.HandlerFunc {
	return func(writer http.ResponseWriter, req *http.Request) {
		orderNumber, convErr := strconv.ParseInt(req.PathValue("number"), 0, 64)
		if convErr != nil {
			writer.WriteHeader(http.StatusUnprocessableEntity)
			return
		}
		if isValid := luhn.IsValid(orderNumber); !isValid {
			writer.WriteHeader(http.StatusUnprocessableEntity)
			return
		}

		order, findErr := rt.or.FindOrderByNumber(req.Context(), orderNumber)
		if findErr != nil {
			rt.resp.BadRequestError(writer, findErr.Error())
			return
		}
		if !errors.Is(findErr, pgx.ErrNoRows) {
			writer.WriteHeader(http.StatusNoContent)
			return
		}

		rt.resp.Send(req.Context(), writer, http.StatusOK, order)
	}
}

func (rt *router) getOrder() http.HandlerFunc {
	return func(writer http.ResponseWriter, req *http.Request) {
		orderNumberParsed := req.PathValue("number")
		if orderNumberParsed == "" {
			rt.resp.BadRequestError(writer, "order number is required")
			return
		}

		orderNumber, convErr := strconv.ParseInt(orderNumberParsed, 0, 64)
		if convErr != nil {
			writer.WriteHeader(http.StatusUnprocessableEntity)
			return
		}

		_, findErr := rt.or.FindOrderByNumber(req.Context(), orderNumber)
		if findErr != nil && !errors.Is(findErr, pgx.ErrNoRows) {
			rt.resp.BadRequestError(writer, findErr.Error())
			return
		}
		if errors.Is(findErr, pgx.ErrNoRows) {
			writer.WriteHeader(http.StatusNoContent)
			return
		}

		rt.resp.Send(req.Context(), writer, http.StatusOK, nil)
	}
}

func (rt *router) registerUser() http.HandlerFunc {
	return func(writer http.ResponseWriter, req *http.Request) {
		var registerForm types.RegisterForm

		decErr := json.NewDecoder(req.Body).Decode(&registerForm)
		if decErr != nil {
			http.Error(writer, decErr.Error(), http.StatusInternalServerError)
			return
		}

		if registerForm.Password == "" || registerForm.Login == "" {
			http.Error(writer, "login/password is required", http.StatusBadRequest)
			return
		}

		isExistUser := rt.ur.IsExistUser(req.Context(), registerForm.Login)
		if isExistUser {
			http.Error(writer, "user isn't unique", http.StatusConflict)
			return
		}

		user, userErr := service.NewUserFromForm(registerForm)
		if userErr != nil {
			http.Error(writer, userErr.Error(), http.StatusInternalServerError)
			return
		}

		createUserErr := rt.ur.CreateUser(req.Context(), user)
		if createUserErr != nil {
			http.Error(writer, createUserErr.Error(), http.StatusInternalServerError)
			return
		}

		balance := &orderRepository.Balance{
			OwnerUUID: user.UUID,
			Current:   0,
			Withdrawn: 0,
		}
		createUserBalanceErr := rt.or.CreateBalance(req.Context(), balance)
		if createUserBalanceErr != nil {
			http.Error(writer, createUserBalanceErr.Error(), http.StatusInternalServerError)
			return
		}

		auth, authErr := rt.as.NewAuth(user)
		if authErr != nil {
			http.Error(writer, authErr.Error(), http.StatusInternalServerError)
			return
		}

		cookieAToken := rt.cs.BuildAccessTokenCookie(auth.GetAccessTokenEncoded())
		http.SetCookie(writer, cookieAToken)

		rt.resp.Send(req.Context(), writer, http.StatusOK, nil)
	}
}

func (rt *router) loginUser() http.HandlerFunc {
	return func(writer http.ResponseWriter, req *http.Request) {
		var loginForm types.LoginForm

		decErr := json.NewDecoder(req.Body).Decode(&loginForm)
		if decErr != nil {
			http.Error(writer, decErr.Error(), http.StatusInternalServerError)
			return
		}

		if loginForm.Password == "" || loginForm.Login == "" {
			http.Error(writer, "login/password is required", http.StatusBadRequest)
			return
		}

		user, userErr := rt.ur.FindUserByLogin(req.Context(), loginForm.Login)
		if userErr != nil {
			if errors.Is(userErr, pgx.ErrNoRows) {
				http.Error(writer, userErr.Error(), http.StatusBadRequest)
			}
			http.Error(writer, userErr.Error(), http.StatusInternalServerError)
			return
		}

		matchErr := service.CheckPasswordHash(loginForm.Password, user.Password)
		if matchErr != nil {
			http.Error(writer, "Password isn't correct", http.StatusUnauthorized)
			return
		}

		auth, authErr := rt.as.NewAuth(user)
		if authErr != nil {
			http.Error(writer, authErr.Error(), http.StatusInternalServerError)
			return
		}

		cookieAToken := rt.cs.BuildAccessTokenCookie(auth.GetAccessTokenEncoded())
		http.SetCookie(writer, cookieAToken)

		rt.resp.Send(req.Context(), writer, http.StatusOK, nil)
	}
}

func (rt *router) saveOrder() http.HandlerFunc {
	return func(writer http.ResponseWriter, req *http.Request) {
		orderNumberParsed, decErr := io.ReadAll(req.Body)
		if decErr != nil || string(orderNumberParsed) == "" {
			rt.resp.BadRequestError(writer, "order number is required")
			return
		}

		orderNumber, convErr := strconv.ParseInt(string(orderNumberParsed), 0, 64)
		if convErr != nil {
			writer.WriteHeader(http.StatusUnprocessableEntity)
			return
		}
		if isValid := luhn.IsValid(orderNumber); !isValid {
			writer.WriteHeader(http.StatusUnprocessableEntity)
			return
		}

		claims, parseTokenErr := rt.cs.ParseAccessToken(req)
		if parseTokenErr != nil {
			rt.resp.BadRequestError(writer, parseTokenErr.Error())
			return
		}

		userUUID, subErr := claims.GetSubject()
		if subErr != nil {
			rt.resp.BadRequestError(writer, subErr.Error())
			return
		}

		order, findErr := rt.or.FindOrderByNumber(req.Context(), orderNumber)
		if findErr != nil && !errors.Is(findErr, pgx.ErrNoRows) {
			rt.resp.BadRequestError(writer, findErr.Error())
			return
		}

		userUUIDParsed := uuid.MustParse(userUUID)
		if order != nil {
			if order.OwnerUUID != userUUIDParsed {
				writer.WriteHeader(http.StatusConflict)
				return
			}
			writer.WriteHeader(http.StatusOK)
			return
		}
		if errors.Is(findErr, pgx.ErrNoRows) {
			order = &orderRepository.Order{
				Number:    orderNumber,
				Status:    "NEW",
				OwnerUUID: userUUIDParsed,
			}
		}

		err := rt.or.SaveOrder(req.Context(), order)
		if err != nil {
			rt.resp.BadRequestError(writer, err.Error())
			return
		}

		if errors.Is(findErr, pgx.ErrNoRows) {
			writer.WriteHeader(http.StatusAccepted)
		} else {
			rt.resp.Send(req.Context(), writer, http.StatusOK, nil)
		}
	}
}

func (rt *router) getUserOrders() http.HandlerFunc {
	return func(writer http.ResponseWriter, req *http.Request) {
		claims, parseTokenErr := rt.cs.ParseAccessToken(req)
		if parseTokenErr != nil {
			rt.resp.BadRequestError(writer, parseTokenErr.Error())
			return
		}

		userUUID, subErr := claims.GetSubject()
		if subErr != nil {
			rt.resp.BadRequestError(writer, subErr.Error())
			return
		}

		orders, err := rt.or.FindUserOrdersByUUID(req.Context(), uuid.MustParse(userUUID))
		if err != nil {
			rt.resp.BadRequestError(writer, err.Error())
			return
		}
		if len(orders) == 0 {
			http.Error(writer, "orders is empty", http.StatusNoContent)
			return
		}

		rt.resp.Send(req.Context(), writer, http.StatusOK, orders)
	}
}

func (rt *router) getUserBalance() http.HandlerFunc {
	return func(writer http.ResponseWriter, req *http.Request) {
		claims, parseTokenErr := rt.cs.ParseAccessToken(req)
		if parseTokenErr != nil {
			rt.resp.BadRequestError(writer, parseTokenErr.Error())
			return
		}

		userUUID, subErr := claims.GetSubject()
		if subErr != nil {
			rt.resp.BadRequestError(writer, subErr.Error())
			return
		}

		balance, err := rt.or.FindUserBalanceByUUID(req.Context(), uuid.MustParse(userUUID))
		if err != nil {
			rt.resp.BadRequestError(writer, err.Error())
			return
		}

		rt.resp.Send(req.Context(), writer, http.StatusOK, &balance)
	}
}

func (rt *router) withdrawalUserBalance() http.HandlerFunc {
	return func(writer http.ResponseWriter, req *http.Request) {
		claims, parseTokenErr := rt.cs.ParseAccessToken(req)
		if parseTokenErr != nil {
			rt.resp.BadRequestError(writer, parseTokenErr.Error())
			return
		}

		userUUID, subErr := claims.GetSubject()
		if subErr != nil {
			rt.resp.BadRequestError(writer, subErr.Error())
			return
		}

		userUUIDParsed := uuid.MustParse(userUUID)
		balance, err := rt.or.FindUserBalanceByUUID(req.Context(), userUUIDParsed)
		if err != nil {
			rt.resp.BadRequestError(writer, err.Error())
			return
		}

		var withdrawal orderRepository.Withdrawal
		decodeErr := json.NewDecoder(req.Body).Decode(&withdrawal)
		if decodeErr != nil {
			rt.resp.BadRequestError(writer, decodeErr.Error())
			return
		}
		withdrawal.OwnerUUID = userUUIDParsed

		isExistOrder := rt.or.IsExistOrder(req.Context(), withdrawal.Order, userUUIDParsed)
		if !isExistOrder {
			writer.WriteHeader(http.StatusUnprocessableEntity)
			return
		}

		if balance.Current < float64(withdrawal.Sum) {
			writer.WriteHeader(http.StatusPaymentRequired)
			return
		}

		saveErr := rt.or.SaveWithdrawal(req.Context(), &withdrawal)
		if saveErr != nil {
			rt.resp.BadRequestError(writer, saveErr.Error())
			return
		}

		updateBalanceErr := rt.or.UpdateUserBalanceByUUID(
			req.Context(),
			userUUIDParsed,
			withdrawal.Sum,
		)
		if updateBalanceErr != nil {
			rt.resp.BadRequestError(writer, updateBalanceErr.Error())
			return
		}

		rt.resp.Send(req.Context(), writer, http.StatusOK, balance)
	}
}

func (rt *router) getWithdrawalsUserBalance() http.HandlerFunc {
	return func(writer http.ResponseWriter, req *http.Request) {
		claims, parseTokenErr := rt.cs.ParseAccessToken(req)
		if parseTokenErr != nil {
			rt.resp.BadRequestError(writer, parseTokenErr.Error())
			return
		}

		userUUID, subErr := claims.GetSubject()
		if subErr != nil {
			rt.resp.BadRequestError(writer, subErr.Error())
			return
		}

		withdrawals, err := rt.or.FindUserWithdrawalsByUUID(req.Context(), uuid.MustParse(userUUID))
		if err != nil {
			rt.resp.BadRequestError(writer, err.Error())
			return
		}
		if len(withdrawals) == 0 {
			http.Error(writer, "withdrawals is empty", http.StatusNoContent)
			return
		}

		rt.resp.Send(req.Context(), writer, http.StatusOK, withdrawals)
	}
}
