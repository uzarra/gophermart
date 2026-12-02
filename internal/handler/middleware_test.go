package handler

import (
	"context"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/uzarra/gophermart/internal/model"
)

func TestRequireAuth(t *testing.T) {
	tests := []struct {
		name     string
		header   string
		wantCode int
	}{
		{name: "valid token", header: "Bearer " + testToken, wantCode: http.StatusOK},
		{name: "no header", header: "", wantCode: http.StatusUnauthorized},
		{name: "not bearer", header: "Basic dXNlcjpwYXNz", wantCode: http.StatusUnauthorized},
		{name: "empty token", header: "Bearer ", wantCode: http.StatusUnauthorized},
		{name: "invalid token", header: "Bearer bad", wantCode: http.StatusUnauthorized},
		{name: "lowercase scheme", header: "bearer " + testToken, wantCode: http.StatusUnauthorized},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			called := false
			balance := &fakeBalanceService{
				get: func(_ context.Context, userID int64) (model.Balance, error) {
					called = true
					if userID != testUserID {
						t.Errorf("userID = %d, want %d", userID, testUserID)
					}
					return model.Balance{}, nil
				},
			}
			r := newTestRouter(&fakeAuth{}, &fakeOrderService{}, balance)

			req := httptest.NewRequest(http.MethodGet, "/api/user/balance", nil)
			if tt.header != "" {
				req.Header.Set("Authorization", tt.header)
			}
			w := httptest.NewRecorder()
			r.ServeHTTP(w, req)

			if w.Code != tt.wantCode {
				t.Errorf("code = %d, want %d", w.Code, tt.wantCode)
			}
			if wantCall := tt.wantCode == http.StatusOK; called != wantCall {
				t.Errorf("handler called = %v, want %v", called, wantCall)
			}
		})
	}
}
