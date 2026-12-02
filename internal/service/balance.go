package service

import (
	"context"

	"github.com/shopspring/decimal"
	"github.com/uzarra/gophermart/internal/model"
)

type Balance struct {
	repo BalanceRepository
}

func NewBalance(repo BalanceRepository) *Balance {
	return &Balance{repo: repo}
}

func (b *Balance) Get(ctx context.Context, userID int64) (model.Balance, error) {
	return b.repo.GetBalance(ctx, userID)
}

func (b *Balance) Withdraw(ctx context.Context, userID int64, number string, sum decimal.Decimal) error {
	if !validLuhn(number) {
		return model.ErrInvalidOrderNumber
	}
	return b.repo.Withdraw(ctx, userID, number, sum)
}

func (b *Balance) Withdrawals(ctx context.Context, userID int64) ([]model.Withdrawal, error) {
	return b.repo.ListWithdrawals(ctx, userID)
}
