package handler

import (
	"context"
	"encoding/json"
	"net/http"
	"testing"
	"time"

	"github.com/shopspring/decimal"
	"github.com/uzarra/gophermart/internal/model"
)

func TestGetBalance(t *testing.T) {
	t.Run("success", func(t *testing.T) {
		balance := &fakeBalanceService{
			get: func(context.Context, int64) (model.Balance, error) {
				return model.Balance{
					Current:   decimal.RequireFromString("500.5"),
					Withdrawn: decimal.RequireFromString("42"),
				}, nil
			},
		}
		r := newTestRouter(&fakeAuth{}, &fakeOrderService{}, balance)

		w := doRequest(t, r, http.MethodGet, "/api/user/balance", "", "", testToken)

		if w.Code != http.StatusOK {
			t.Fatalf("code = %d, want 200", w.Code)
		}
		var got map[string]any
		if err := json.Unmarshal(w.Body.Bytes(), &got); err != nil {
			t.Fatalf("decode body %q: %v", w.Body.String(), err)
		}
		if v, ok := got["current"].(float64); !ok || v != 500.5 {
			t.Errorf("current = %#v, want JSON number 500.5", got["current"])
		}
		if v, ok := got["withdrawn"].(float64); !ok || v != 42 {
			t.Errorf("withdrawn = %#v, want JSON number 42", got["withdrawn"])
		}
	})

	t.Run("internal error", func(t *testing.T) {
		balance := &fakeBalanceService{
			get: func(context.Context, int64) (model.Balance, error) { return model.Balance{}, errInternal },
		}
		r := newTestRouter(&fakeAuth{}, &fakeOrderService{}, balance)

		w := doRequest(t, r, http.MethodGet, "/api/user/balance", "", "", testToken)

		if w.Code != http.StatusInternalServerError {
			t.Errorf("code = %d, want 500", w.Code)
		}
	})
}

func TestWithdraw(t *testing.T) {
	const okBody = `{"order":"2377225624","sum":751}`

	tests := []struct {
		name     string
		body     string
		svcErr   error
		wantCode int
		wantCall bool
	}{
		{name: "success", body: okBody, wantCode: http.StatusOK, wantCall: true},
		{name: "insufficient funds", body: okBody, svcErr: model.ErrInsufficientFunds,
			wantCode: http.StatusPaymentRequired, wantCall: true},
		{name: "invalid order number", body: okBody, svcErr: model.ErrInvalidOrderNumber,
			wantCode: http.StatusUnprocessableEntity, wantCall: true},
		{name: "withdrawal exists", body: okBody, svcErr: model.ErrWithdrawalExists,
			wantCode: http.StatusUnprocessableEntity, wantCall: true},
		{name: "internal error", body: okBody, svcErr: errInternal,
			wantCode: http.StatusInternalServerError, wantCall: true},
		{name: "broken json", body: `{"order":`, wantCode: http.StatusBadRequest},
		{name: "missing order", body: `{"sum":751}`, wantCode: http.StatusBadRequest},
		{name: "missing sum", body: `{"order":"2377225624"}`, wantCode: http.StatusBadRequest},
		{name: "zero sum", body: `{"order":"2377225624","sum":0}`, wantCode: http.StatusBadRequest},
		{name: "negative sum", body: `{"order":"2377225624","sum":-10}`, wantCode: http.StatusBadRequest},
		{name: "three decimal places", body: `{"order":"2377225624","sum":1.234}`, wantCode: http.StatusBadRequest},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			called := false
			balance := &fakeBalanceService{
				withdraw: func(_ context.Context, userID int64, order string, sum decimal.Decimal) error {
					called = true
					if userID != testUserID || order != "2377225624" || !sum.Equal(decimal.NewFromInt(751)) {
						t.Errorf("Withdraw(%d, %q, %s), want (%d, 2377225624, 751)", userID, order, sum, testUserID)
					}
					return tt.svcErr
				},
			}
			r := newTestRouter(&fakeAuth{}, &fakeOrderService{}, balance)

			w := doRequest(t, r, http.MethodPost, "/api/user/balance/withdraw", "application/json", tt.body, testToken)

			if w.Code != tt.wantCode {
				t.Errorf("code = %d, want %d", w.Code, tt.wantCode)
			}
			if called != tt.wantCall {
				t.Errorf("service called = %v, want %v", called, tt.wantCall)
			}
		})
	}
}

func TestListWithdrawals(t *testing.T) {
	msk := time.FixedZone("MSK", 3*60*60)

	t.Run("success", func(t *testing.T) {
		balance := &fakeBalanceService{
			withdrawals: func(_ context.Context, userID int64) ([]model.Withdrawal, error) {
				if userID != testUserID {
					t.Errorf("userID = %d, want %d", userID, testUserID)
				}
				return []model.Withdrawal{{
					OrderNumber: "2377225624",
					Sum:         decimal.RequireFromString("500"),
					ProcessedAt: time.Date(2020, 12, 9, 16, 9, 57, 0, msk),
				}}, nil
			},
		}
		r := newTestRouter(&fakeAuth{}, &fakeOrderService{}, balance)

		w := doRequest(t, r, http.MethodGet, "/api/user/withdrawals", "", "", testToken)

		if w.Code != http.StatusOK {
			t.Fatalf("code = %d, want 200", w.Code)
		}
		var got []map[string]any
		if err := json.Unmarshal(w.Body.Bytes(), &got); err != nil {
			t.Fatalf("decode body %q: %v", w.Body.String(), err)
		}
		if len(got) != 1 {
			t.Fatalf("got %d withdrawals, want 1", len(got))
		}
		if got[0]["order"] != "2377225624" {
			t.Errorf("order = %v", got[0]["order"])
		}
		if v, ok := got[0]["sum"].(float64); !ok || v != 500 {
			t.Errorf("sum = %#v, want JSON number 500", got[0]["sum"])
		}
		if got[0]["processed_at"] != "2020-12-09T16:09:57+03:00" {
			t.Errorf("processed_at = %v, want RFC3339", got[0]["processed_at"])
		}
	})

	t.Run("no withdrawals", func(t *testing.T) {
		balance := &fakeBalanceService{
			withdrawals: func(context.Context, int64) ([]model.Withdrawal, error) { return nil, nil },
		}
		r := newTestRouter(&fakeAuth{}, &fakeOrderService{}, balance)

		w := doRequest(t, r, http.MethodGet, "/api/user/withdrawals", "", "", testToken)

		if w.Code != http.StatusNoContent {
			t.Errorf("code = %d, want 204", w.Code)
		}
	})

	t.Run("internal error", func(t *testing.T) {
		balance := &fakeBalanceService{
			withdrawals: func(context.Context, int64) ([]model.Withdrawal, error) { return nil, errInternal },
		}
		r := newTestRouter(&fakeAuth{}, &fakeOrderService{}, balance)

		w := doRequest(t, r, http.MethodGet, "/api/user/withdrawals", "", "", testToken)

		if w.Code != http.StatusInternalServerError {
			t.Errorf("code = %d, want 500", w.Code)
		}
	})
}
