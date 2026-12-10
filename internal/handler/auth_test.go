package handler

import (
	"context"
	"net/http"
	"testing"

	"github.com/uzarra/gophermart/internal/model"
)

func TestRegister(t *testing.T) {
	tests := []struct {
		name       string
		body       string
		svcErr     error
		wantCode   int
		wantCall   bool
		wantHeader string
	}{
		{name: "success", body: `{"login":"alice","password":"secret"}`,
			wantCode: http.StatusOK, wantCall: true, wantHeader: "Bearer tok"},
		{name: "login taken", body: `{"login":"alice","password":"secret"}`, svcErr: model.ErrLoginTaken,
			wantCode: http.StatusConflict, wantCall: true},
		{name: "internal error", body: `{"login":"alice","password":"secret"}`, svcErr: errInternal,
			wantCode: http.StatusInternalServerError, wantCall: true},
		{name: "broken json", body: `{"login":`, wantCode: http.StatusBadRequest},
		{name: "missing password", body: `{"login":"alice"}`, wantCode: http.StatusBadRequest},
		{name: "empty login", body: `{"login":"","password":"secret"}`, wantCode: http.StatusBadRequest},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			called := false
			auth := &fakeAuth{
				register: func(_ context.Context, login, password string) (string, error) {
					called = true
					if login != "alice" || password != "secret" {
						t.Errorf("Register(%q, %q), want (alice, secret)", login, password)
					}
					if tt.svcErr != nil {
						return "", tt.svcErr
					}
					return "tok", nil
				},
			}
			r := newTestRouter(auth, &fakeOrderService{}, &fakeBalanceService{})

			w := doRequest(t, r, http.MethodPost, "/api/user/register", "application/json", tt.body, "")

			if w.Code != tt.wantCode {
				t.Errorf("code = %d, want %d", w.Code, tt.wantCode)
			}
			if called != tt.wantCall {
				t.Errorf("service called = %v, want %v", called, tt.wantCall)
			}
			if got := w.Header().Get("Authorization"); got != tt.wantHeader {
				t.Errorf("Authorization = %q, want %q", got, tt.wantHeader)
			}
		})
	}
}

func TestLogin(t *testing.T) {
	tests := []struct {
		name       string
		body       string
		svcErr     error
		wantCode   int
		wantCall   bool
		wantHeader string
	}{
		{name: "success", body: `{"login":"alice","password":"secret"}`,
			wantCode: http.StatusOK, wantCall: true, wantHeader: "Bearer tok"},
		{name: "invalid credentials", body: `{"login":"alice","password":"secret"}`, svcErr: model.ErrInvalidCredentials,
			wantCode: http.StatusUnauthorized, wantCall: true},
		{name: "internal error", body: `{"login":"alice","password":"secret"}`, svcErr: errInternal,
			wantCode: http.StatusInternalServerError, wantCall: true},
		{name: "broken json", body: `not json`, wantCode: http.StatusBadRequest},
		{name: "missing login", body: `{"password":"secret"}`, wantCode: http.StatusBadRequest},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			called := false
			auth := &fakeAuth{
				login: func(_ context.Context, login, password string) (string, error) {
					called = true
					if tt.svcErr != nil {
						return "", tt.svcErr
					}
					return "tok", nil
				},
			}
			r := newTestRouter(auth, &fakeOrderService{}, &fakeBalanceService{})

			w := doRequest(t, r, http.MethodPost, "/api/user/login", "application/json", tt.body, "")

			if w.Code != tt.wantCode {
				t.Errorf("code = %d, want %d", w.Code, tt.wantCode)
			}
			if called != tt.wantCall {
				t.Errorf("service called = %v, want %v", called, tt.wantCall)
			}
			if got := w.Header().Get("Authorization"); got != tt.wantHeader {
				t.Errorf("Authorization = %q, want %q", got, tt.wantHeader)
			}
		})
	}
}
