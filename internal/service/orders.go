package service

import (
	"context"

	"github.com/uzarra/gophermart/internal/model"
)

type Orders struct {
	repo OrderRepository
}

func NewOrders(repo OrderRepository) *Orders {
	return &Orders{
		repo: repo,
	}
}

func (o *Orders) Upload(ctx context.Context, userID int64, number string) error {
	if !validLuhn(number) {
		return model.ErrInvalidOrderNumber
	}
	return o.repo.CreateOrder(ctx, userID, number)
}

func (o *Orders) List(ctx context.Context, userID int64) ([]model.Order, error) {
	return o.repo.ListOrders(ctx, userID)
}
