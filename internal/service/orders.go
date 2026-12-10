package service

import (
	"context"

	"github.com/uzarra/gophermart/internal/model"
)

// Orders — сервис приёма и просмотра заказов пользователя.
type Orders struct {
	repo OrderRepository
}

// NewOrders создаёт сервис заказов поверх репозитория repo.
func NewOrders(repo OrderRepository) *Orders {
	return &Orders{
		repo: repo,
	}
}

// Upload принимает номер заказа от пользователя. Если номер не проходит
// проверку по алгоритму Луна, возвращает model.ErrInvalidOrderNumber;
// иначе пробрасывает ошибки репозитория (model.ErrOrderAlreadyUploaded,
// model.ErrOrderOwnedByAnotherUser).
func (o *Orders) Upload(ctx context.Context, userID int64, number string) error {
	if !validLuhn(number) {
		return model.ErrInvalidOrderNumber
	}
	return o.repo.CreateOrder(ctx, userID, number)
}

// List возвращает заказы пользователя от новых к старым.
func (o *Orders) List(ctx context.Context, userID int64) ([]model.Order, error) {
	return o.repo.ListOrders(ctx, userID)
}
