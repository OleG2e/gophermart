package repository

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"gophermart/pkg/db"
)

type Order struct {
	OwnerUUID  uuid.UUID `json:"-"`
	Number     int64     `json:"number"`
	Status     string    `json:"status"`
	Accrual    int       `json:"accrual"`
	UploadedAt time.Time `json:"uploaded_at"`
}
type Balance struct {
	OwnerUUID uuid.UUID `json:"-"`
	Current   float64   `json:"current"`
	Withdrawn int       `json:"withdrawn"`
}

type Withdrawal struct {
	OwnerUUID   uuid.UUID `json:"-"`
	Order       int64     `json:"order"`
	Sum         int       `json:"sum"`
	ProcessedAt time.Time `json:"processed_at"`
}

type OrderRepository struct {
	pool *db.Pool
}

func NewRepository(pool *db.Pool) *OrderRepository {
	return &OrderRepository{pool: pool}
}

func (or *OrderRepository) SaveOrder(ctx context.Context, order *Order) error {
	conn := or.pool.GetConn(ctx)
	defer conn.Release()

	_, err := conn.
		Exec(
			ctx,
			"INSERT INTO orders (uuid, owner_uuid, number, accrual, status, uploaded_at) VALUES ($1, $2, $3, $4, $5, $6)",
			uuid.Must(uuid.NewV7()),
			order.OwnerUUID,
			order.Number,
			order.Accrual,
			order.Status,
			order.UploadedAt,
		)
	if err != nil {
		return fmt.Errorf("insert order: %w", err)
	}

	return nil
}

func (or *OrderRepository) SaveWithdrawal(
	ctx context.Context,
	withdrawal *Withdrawal,
) error {
	conn := or.pool.GetConn(ctx)
	defer conn.Release()

	_, err := conn.
		Exec(
			ctx,
			`INSERT INTO withdrawals (uuid, owner_uuid, "order", sum) VALUES ($1, $2, $3, $4)`,
			uuid.Must(uuid.NewV7()),
			withdrawal.OwnerUUID,
			withdrawal.Order,
			withdrawal.Sum,
		)
	if err != nil {
		return fmt.Errorf("insert withdrawal: %w", err)
	}

	return nil
}

func (or *OrderRepository) IsExistOrder(
	ctx context.Context,
	orderNumber int64,
	userUUID uuid.UUID,
) bool {
	conn := or.pool.GetConn(ctx)
	defer conn.Release()

	var isExist bool
	err := conn.
		QueryRow(
			ctx,
			"SELECT EXISTS(SELECT 1 FROM orders WHERE number=$1 AND owner_uuid=$2)",
			orderNumber,
			userUUID,
		).
		Scan(&isExist)
	if err != nil {
		return false
	}

	return isExist
}

func (or *OrderRepository) FindOrderByNumber(
	ctx context.Context,
	orderNumber int64,
) (*Order, error) {
	conn := or.pool.GetConn(ctx)
	defer conn.Release()

	var order Order
	err := conn.
		QueryRow(
			ctx,
			"SELECT owner_uuid, number, accrual, status, uploaded_at FROM orders WHERE number = $1",
			orderNumber,
		).Scan(&order.OwnerUUID, &order.Number, &order.Accrual, &order.Status, &order.UploadedAt)
	if err != nil {
		return nil, fmt.Errorf("find orders by number: %w", err)
	}

	return &order, nil
}

func (or *OrderRepository) FindUserOrdersByUUID(
	ctx context.Context,
	userUUID uuid.UUID,
) ([]Order, error) {
	conn := or.pool.GetConn(ctx)
	defer conn.Release()

	rows, err := conn.
		Query(
			ctx,
			"SELECT owner_uuid, number, status, accrual, uploaded_at FROM orders WHERE owner_uuid = $1 ORDER BY uploaded_at DESC",
			userUUID,
		)
	if err != nil {
		return nil, fmt.Errorf("get order by uuid: %w", err)
	}

	return pgx.CollectRows(rows, pgx.RowToStructByName[Order])
}

func (or *OrderRepository) FindUserWithdrawalsByUUID(
	ctx context.Context,
	userUUID uuid.UUID,
) ([]Withdrawal, error) {
	conn := or.pool.GetConn(ctx)
	defer conn.Release()

	rows, err := conn.
		Query(
			ctx,
			`SELECT owner_uuid, "order", sum, processed_at FROM withdrawals WHERE owner_uuid = $1 ORDER BY processed_at DESC`,
			userUUID,
		)
	if err != nil {
		return nil, fmt.Errorf("get withdrawals by uuid: %w", err)
	}

	return pgx.CollectRows(rows, pgx.RowToStructByName[Withdrawal])
}

func (or *OrderRepository) FindUserBalanceByUUID(
	ctx context.Context,
	userUUID uuid.UUID,
) (*Balance, error) {
	conn := or.pool.GetConn(ctx)
	defer conn.Release()

	rows, err := conn.Query(
		ctx,
		"SELECT owner_uuid, current, withdrawn FROM balances WHERE owner_uuid = $1",
		userUUID,
	)
	if err != nil && !errors.Is(err, pgx.ErrNoRows) {
		return nil, fmt.Errorf("get balance by uuid: %w", err)
	}

	return pgx.CollectOneRow(rows, pgx.RowToAddrOfStructByName[Balance])
}

func (or *OrderRepository) CreateBalance(
	ctx context.Context,
	balance *Balance,
) error {
	conn := or.pool.GetConn(ctx)
	defer conn.Release()

	_, err := conn.
		Exec(
			ctx,
			`INSERT INTO balances (uuid, owner_uuid, current, withdrawn) VALUES ($1, $2, $3, $4)`,
			uuid.Must(uuid.NewV7()),
			balance.OwnerUUID,
			balance.Current,
			balance.Withdrawn,
		)
	if err != nil {
		return fmt.Errorf("insert balance: %w", err)
	}

	return nil
}

func (or *OrderRepository) UpdateUserBalanceByUUID(
	ctx context.Context,
	userUUID uuid.UUID,
	withdrawn int,
) error {
	conn := or.pool.GetConn(ctx)
	defer conn.Release()

	_, err := conn.
		Exec(
			ctx,
			"UPDATE balances SET current=current-$1, withdrawn=withdrawn+$1 WHERE owner_uuid=$2",
			withdrawn,
			userUUID,
		)
	if err != nil {
		return fmt.Errorf("update user balance by uuid: %w", err)
	}

	return nil
}
