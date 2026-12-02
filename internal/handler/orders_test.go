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

func TestUploadOrder(t *testing.T) {
	tests := []struct {
		name        string
		contentType string
		body        string
		svcErr      error
		wantCode    int
		wantCall    bool
	}{
		{name: "accepted", contentType: "text/plain", body: "12345678903",
			wantCode: http.StatusAccepted, wantCall: true},
		{name: "charset and whitespace", contentType: "text/plain; charset=utf-8", body: "  12345678903\n",
			wantCode: http.StatusAccepted, wantCall: true},
		{name: "already uploaded by user", contentType: "text/plain", body: "12345678903",
			svcErr: model.ErrOrderAlreadyUploaded, wantCode: http.StatusOK, wantCall: true},
		{name: "uploaded by another user", contentType: "text/plain", body: "12345678903",
			svcErr: model.ErrOrderOwnedByAnotherUser, wantCode: http.StatusConflict, wantCall: true},
		{name: "invalid number", contentType: "text/plain", body: "12345678903",
			svcErr: model.ErrInvalidOrderNumber, wantCode: http.StatusUnprocessableEntity, wantCall: true},
		{name: "internal error", contentType: "text/plain", body: "12345678903",
			svcErr: errInternal, wantCode: http.StatusInternalServerError, wantCall: true},
		{name: "wrong content type", contentType: "application/json", body: "12345678903",
			wantCode: http.StatusBadRequest},
		{name: "no content type", contentType: "", body: "12345678903",
			wantCode: http.StatusBadRequest},
		{name: "empty body", contentType: "text/plain", body: "   ",
			wantCode: http.StatusBadRequest},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			called := false
			orders := &fakeOrderService{
				upload: func(_ context.Context, userID int64, number string) error {
					called = true
					if userID != testUserID || number != "12345678903" {
						t.Errorf("Upload(%d, %q), want (%d, 12345678903)", userID, number, testUserID)
					}
					return tt.svcErr
				},
			}
			r := newTestRouter(&fakeAuth{}, orders, &fakeBalanceService{})

			w := doRequest(t, r, http.MethodPost, "/api/user/orders", tt.contentType, tt.body, testToken)

			if w.Code != tt.wantCode {
				t.Errorf("code = %d, want %d", w.Code, tt.wantCode)
			}
			if called != tt.wantCall {
				t.Errorf("service called = %v, want %v", called, tt.wantCall)
			}
		})
	}
}

func TestListOrders(t *testing.T) {
	msk := time.FixedZone("MSK", 3*60*60)

	t.Run("success", func(t *testing.T) {
		accrual := decimal.RequireFromString("500")
		orders := &fakeOrderService{
			list: func(_ context.Context, userID int64) ([]model.Order, error) {
				if userID != testUserID {
					t.Errorf("userID = %d, want %d", userID, testUserID)
				}
				return []model.Order{
					{Number: "9278923470", Status: model.OrderStatusProcessed, Accrual: &accrual,
						UploadedAt: time.Date(2020, 12, 10, 15, 15, 45, 0, msk)},
					{Number: "12345678903", Status: model.OrderStatusProcessing,
						UploadedAt: time.Date(2020, 12, 10, 15, 12, 1, 0, msk)},
				}, nil
			},
		}
		r := newTestRouter(&fakeAuth{}, orders, &fakeBalanceService{})

		w := doRequest(t, r, http.MethodGet, "/api/user/orders", "", "", testToken)

		if w.Code != http.StatusOK {
			t.Fatalf("code = %d, want 200", w.Code)
		}
		if ct := w.Header().Get("Content-Type"); ct != "application/json; charset=utf-8" {
			t.Errorf("Content-Type = %q", ct)
		}
		var got []map[string]any
		if err := json.Unmarshal(w.Body.Bytes(), &got); err != nil {
			t.Fatalf("decode body %q: %v", w.Body.String(), err)
		}
		if len(got) != 2 {
			t.Fatalf("got %d orders, want 2", len(got))
		}

		first := got[0]
		if first["number"] != "9278923470" || first["status"] != "PROCESSED" {
			t.Errorf("first order = %v", first)
		}
		if acc, ok := first["accrual"].(float64); !ok || acc != 500 {
			t.Errorf("accrual = %#v, want JSON number 500", first["accrual"])
		}
		if first["uploaded_at"] != "2020-12-10T15:15:45+03:00" {
			t.Errorf("uploaded_at = %v, want RFC3339", first["uploaded_at"])
		}

		if _, ok := got[1]["accrual"]; ok {
			t.Errorf("accrual must be omitted when absent, got %v", got[1])
		}
	})

	t.Run("no orders", func(t *testing.T) {
		orders := &fakeOrderService{
			list: func(context.Context, int64) ([]model.Order, error) { return nil, nil },
		}
		r := newTestRouter(&fakeAuth{}, orders, &fakeBalanceService{})

		w := doRequest(t, r, http.MethodGet, "/api/user/orders", "", "", testToken)

		if w.Code != http.StatusNoContent {
			t.Errorf("code = %d, want 204", w.Code)
		}
	})

	t.Run("internal error", func(t *testing.T) {
		orders := &fakeOrderService{
			list: func(context.Context, int64) ([]model.Order, error) { return nil, errInternal },
		}
		r := newTestRouter(&fakeAuth{}, orders, &fakeBalanceService{})

		w := doRequest(t, r, http.MethodGet, "/api/user/orders", "", "", testToken)

		if w.Code != http.StatusInternalServerError {
			t.Errorf("code = %d, want 500", w.Code)
		}
	})
}
