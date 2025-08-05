package repository

import (
	"context"
	"fmt"

	"gophermart/internal/user/service"
	"gophermart/internal/user/types"
	"gophermart/pkg/db"
)

type UserRepository struct {
	pool *db.Pool
}

func NewRepository(pool *db.Pool) *UserRepository {
	return &UserRepository{pool: pool}
}

func (ur *UserRepository) IsExistUser(ctx context.Context, login types.Login) bool {
	conn := ur.pool.GetConn(ctx)
	defer conn.Release()

	var isExist bool
	err := conn.
		QueryRow(ctx, "SELECT EXISTS(SELECT 1 FROM users WHERE login=$1)", login).
		Scan(&isExist)
	if err != nil {
		return false
	}

	return isExist
}

func (ur *UserRepository) CreateUser(ctx context.Context, user *service.User) error {
	conn := ur.pool.GetConn(ctx)
	defer conn.Release()

	_, err := conn.
		Exec(
			ctx,
			"INSERT INTO users (uuid, login, password) VALUES ($1,$2,$3)",
			user.UUID,
			user.Login,
			user.Password,
		)
	if err != nil {
		return fmt.Errorf("could not create user: %w", err)
	}

	return nil
}

func (ur *UserRepository) FindUserByLogin(
	ctx context.Context,
	login types.Login,
) (*service.User, error) {
	conn := ur.pool.GetConn(ctx)
	defer conn.Release()

	row := conn.
		QueryRow(ctx, "SELECT uuid, login, password FROM users WHERE login = $1", login)

	var user service.User
	err := row.Scan(&user.UUID, &user.Login, &user.Password)
	if err != nil {
		return nil, fmt.Errorf("could not find user: %w", err)
	}

	return &user, err
}
