package service

import (
	"context"
	"errors"
	"reflect"
	"testing"
	"time"

	"github.com/shopspring/decimal"
	"github.com/uzarra/gophermart/internal/model"
)

type fakeOrders struct {
	createOrder func(ctx context.Context, userID int64, number string) error
	listOrders  func(ctx context.Context, userID int64) ([]model.Order, error)
}

func (f *fakeOrders) CreateOrder(ctx context.Context, userID int64, number string) error {
	return f.createOrder(ctx, userID, number)
}

func (f *fakeOrders) ListOrders(ctx context.Context, userID int64) ([]model.Order, error) {
	return f.listOrders(ctx, userID)
}

func (f *fakeOrders) PendingOrders(context.Context, int) ([]string, error) {
	panic("PendingOrders is not expected in Orders service")
}

func (f *fakeOrders) ApplyAccrual(context.Context, string, model.OrderStatus, *decimal.Decimal) error {
	panic("ApplyAccrual is not expected in Orders service")
}

func TestOrders_Upload(t *testing.T) {
	errDB := errors.New("db down")

	tests := []struct {
		name     string
		number   string
		repoErr  error
		wantErr  error
		wantCall bool
	}{
		{name: "accepted", number: validNumber, wantCall: true},
		{name: "already uploaded", number: validNumber, repoErr: model.ErrOrderAlreadyUploaded,
			wantErr: model.ErrOrderAlreadyUploaded, wantCall: true},
		{name: "owned by another user", number: validNumber, repoErr: model.ErrOrderOwnedByAnotherUser,
			wantErr: model.ErrOrderOwnedByAnotherUser, wantCall: true},
		{name: "repository error", number: validNumber, repoErr: errDB, wantErr: errDB, wantCall: true},
		{name: "bad luhn", number: invalidNumber, wantErr: model.ErrInvalidOrderNumber},
		{name: "not digits", number: "12a45", wantErr: model.ErrInvalidOrderNumber},
		{name: "empty", number: "", wantErr: model.ErrInvalidOrderNumber},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			called := false
			repo := &fakeOrders{
				createOrder: func(_ context.Context, userID int64, number string) error {
					called = true
					if userID != 7 || number != tt.number {
						t.Errorf("CreateOrder(%d, %q), want (7, %q)", userID, number, tt.number)
					}
					return tt.repoErr
				},
			}

			err := NewOrders(repo).Upload(context.Background(), 7, tt.number)

			if !errors.Is(err, tt.wantErr) {
				t.Errorf("err = %v, want %v", err, tt.wantErr)
			}
			if called != tt.wantCall {
				t.Errorf("repository called = %v, want %v", called, tt.wantCall)
			}
		})
	}
}

func TestOrders_List(t *testing.T) {
	accrual := decimal.RequireFromString("500")
	want := []model.Order{
		{Number: validNumber, UserID: 7, Status: model.OrderStatusProcessed, Accrual: &accrual, UploadedAt: time.Now()},
		{Number: "9278923470", UserID: 7, Status: model.OrderStatusNew, UploadedAt: time.Now()},
	}

	t.Run("success", func(t *testing.T) {
		repo := &fakeOrders{
			listOrders: func(_ context.Context, userID int64) ([]model.Order, error) {
				if userID != 7 {
					t.Errorf("userID = %d, want 7", userID)
				}
				return want, nil
			},
		}
		got, err := NewOrders(repo).List(context.Background(), 7)
		if err != nil {
			t.Fatalf("List: %v", err)
		}
		if !reflect.DeepEqual(got, want) {
			t.Errorf("got %+v, want %+v", got, want)
		}
	})

	t.Run("repository error", func(t *testing.T) {
		errDB := errors.New("db down")
		repo := &fakeOrders{
			listOrders: func(context.Context, int64) ([]model.Order, error) {
				return nil, errDB
			},
		}
		_, err := NewOrders(repo).List(context.Background(), 7)
		if !errors.Is(err, errDB) {
			t.Errorf("err = %v, want %v", err, errDB)
		}
	})
}
