package service

import (
	"context"

	"github.com/shopspring/decimal"
	"github.com/uzarra/gophermart/internal/model"
)

// Balance — сервис баланса баллов лояльности и списаний.
type Balance struct {
	repo BalanceRepository
}

// NewBalance создаёт сервис баланса поверх репозитория repo.
func NewBalance(repo BalanceRepository) *Balance {
	return &Balance{repo: repo}
}

// Get возвращает текущий баланс пользователя.
func (b *Balance) Get(ctx context.Context, userID int64) (model.Balance, error) {
	return b.repo.GetBalance(ctx, userID)
}

// Withdraw списывает sum баллов в счёт заказа number. Если номер не проходит
// проверку по алгоритму Луна, возвращает model.ErrInvalidOrderNumber;
// иначе пробрасывает ошибки репозитория (model.ErrInsufficientFunds,
// model.ErrWithdrawalExists).
func (b *Balance) Withdraw(ctx context.Context, userID int64, number string, sum decimal.Decimal) error {
	if !validLuhn(number) {
		return model.ErrInvalidOrderNumber
	}
	return b.repo.Withdraw(ctx, userID, number, sum)
}

// Withdrawals возвращает списания пользователя от новых к старым.
func (b *Balance) Withdrawals(ctx context.Context, userID int64) ([]model.Withdrawal, error) {
	return b.repo.ListWithdrawals(ctx, userID)
}
