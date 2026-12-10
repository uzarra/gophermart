package service

import (
	"context"

	"github.com/shopspring/decimal"
	"github.com/uzarra/gophermart/internal/model"
)

// UserRepository — хранилище пользователей, необходимое сервису Auth.
type UserRepository interface {
	CreateUser(ctx context.Context, login, passwordHash string) (int64, error)
	GetUserByLogin(ctx context.Context, login string) (model.User, error)
}

// OrderRepository — хранилище заказов, необходимое сервису Orders.
type OrderRepository interface {
	CreateOrder(ctx context.Context, userID int64, number string) error
	ListOrders(ctx context.Context, userID int64) ([]model.Order, error)
	PendingOrders(ctx context.Context, limit int) ([]string, error)
	ApplyAccrual(ctx context.Context, number string, status model.OrderStatus, accrual *decimal.Decimal) error
}

// BalanceRepository — хранилище баланса и списаний, необходимое сервису Balance.
type BalanceRepository interface {
	GetBalance(ctx context.Context, userID int64) (model.Balance, error)
	Withdraw(ctx context.Context, userID int64, number string, sum decimal.Decimal) error
	ListWithdrawals(ctx context.Context, userID int64) ([]model.Withdrawal, error)
}
