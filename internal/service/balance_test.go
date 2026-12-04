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

const (
	validNumber   = "12345678903"
	invalidNumber = "79927398710"
)

type fakeBalance struct {
	getBalance      func(ctx context.Context, userID int64) (model.Balance, error)
	withdraw        func(ctx context.Context, userID int64, number string, sum decimal.Decimal) error
	listWithdrawals func(ctx context.Context, userID int64) ([]model.Withdrawal, error)
}

func (f *fakeBalance) GetBalance(ctx context.Context, userID int64) (model.Balance, error) {
	return f.getBalance(ctx, userID)
}

func (f *fakeBalance) Withdraw(ctx context.Context, userID int64, number string, sum decimal.Decimal) error {
	return f.withdraw(ctx, userID, number, sum)
}

func (f *fakeBalance) ListWithdrawals(ctx context.Context, userID int64) ([]model.Withdrawal, error) {
	return f.listWithdrawals(ctx, userID)
}

func TestBalance_Get(t *testing.T) {
	t.Run("success", func(t *testing.T) {
		want := model.Balance{
			Current:   decimal.RequireFromString("500.5"),
			Withdrawn: decimal.RequireFromString("42"),
		}
		repo := &fakeBalance{
			getBalance: func(_ context.Context, userID int64) (model.Balance, error) {
				if userID != 7 {
					t.Errorf("userID = %d, want 7", userID)
				}
				return want, nil
			},
		}
		got, err := NewBalance(repo).Get(context.Background(), 7)
		if err != nil {
			t.Fatalf("Get: %v", err)
		}
		if !got.Current.Equal(want.Current) || !got.Withdrawn.Equal(want.Withdrawn) {
			t.Errorf("got %+v, want %+v", got, want)
		}
	})

	t.Run("repository error", func(t *testing.T) {
		errDB := errors.New("db down")
		repo := &fakeBalance{
			getBalance: func(context.Context, int64) (model.Balance, error) {
				return model.Balance{}, errDB
			},
		}
		_, err := NewBalance(repo).Get(context.Background(), 7)
		if !errors.Is(err, errDB) {
			t.Errorf("err = %v, want %v", err, errDB)
		}
	})
}

func TestBalance_Withdraw(t *testing.T) {
	errDB := errors.New("db down")
	sum := decimal.RequireFromString("751.25")

	tests := []struct {
		name     string
		number   string
		repoErr  error
		wantErr  error
		wantCall bool
	}{
		{name: "success", number: validNumber, wantCall: true},
		{name: "insufficient funds", number: validNumber, repoErr: model.ErrInsufficientFunds,
			wantErr: model.ErrInsufficientFunds, wantCall: true},
		{name: "withdrawal exists", number: validNumber, repoErr: model.ErrWithdrawalExists,
			wantErr: model.ErrWithdrawalExists, wantCall: true},
		{name: "repository error", number: validNumber, repoErr: errDB, wantErr: errDB, wantCall: true},
		{name: "bad luhn", number: invalidNumber, wantErr: model.ErrInvalidOrderNumber},
		{name: "not digits", number: "abc", wantErr: model.ErrInvalidOrderNumber},
		{name: "empty", number: "", wantErr: model.ErrInvalidOrderNumber},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			called := false
			repo := &fakeBalance{
				withdraw: func(_ context.Context, userID int64, number string, got decimal.Decimal) error {
					called = true
					if userID != 7 || number != tt.number || !got.Equal(sum) {
						t.Errorf("Withdraw(%d, %q, %s), want (7, %q, %s)", userID, number, got, tt.number, sum)
					}
					return tt.repoErr
				},
			}

			err := NewBalance(repo).Withdraw(context.Background(), 7, tt.number, sum)

			if !errors.Is(err, tt.wantErr) {
				t.Errorf("err = %v, want %v", err, tt.wantErr)
			}
			if called != tt.wantCall {
				t.Errorf("repository called = %v, want %v", called, tt.wantCall)
			}
		})
	}
}

func TestBalance_Withdrawals(t *testing.T) {
	t.Run("success", func(t *testing.T) {
		want := []model.Withdrawal{
			{OrderNumber: validNumber, Sum: decimal.RequireFromString("500"), ProcessedAt: time.Now()},
		}
		repo := &fakeBalance{
			listWithdrawals: func(_ context.Context, userID int64) ([]model.Withdrawal, error) {
				if userID != 7 {
					t.Errorf("userID = %d, want 7", userID)
				}
				return want, nil
			},
		}
		got, err := NewBalance(repo).Withdrawals(context.Background(), 7)
		if err != nil {
			t.Fatalf("Withdrawals: %v", err)
		}
		if !reflect.DeepEqual(got, want) {
			t.Errorf("got %+v, want %+v", got, want)
		}
	})

	t.Run("repository error", func(t *testing.T) {
		errDB := errors.New("db down")
		repo := &fakeBalance{
			listWithdrawals: func(context.Context, int64) ([]model.Withdrawal, error) {
				return nil, errDB
			},
		}
		_, err := NewBalance(repo).Withdrawals(context.Background(), 7)
		if !errors.Is(err, errDB) {
			t.Errorf("err = %v, want %v", err, errDB)
		}
	})
}
