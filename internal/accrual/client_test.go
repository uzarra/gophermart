package accrual

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/shopspring/decimal"
)

func TestClient_GetOrder(t *testing.T) {
	tests := []struct {
		name    string
		handler http.HandlerFunc
		check   func(t *testing.T, r OrderResult, err error)
	}{
		{
			name: "processed with accrual",
			handler: func(w http.ResponseWriter, _ *http.Request) {
				w.Header().Set("Content-Type", "application/json")
				fmt.Fprint(w, `{"order":"123","status":"PROCESSED","accrual":729.98}`)
			},
			check: func(t *testing.T, r OrderResult, err error) {
				if err != nil {
					t.Fatalf("unexpected error: %v", err)
				}
				if r.Order != "123" || r.Status != StatusProcessed {
					t.Errorf("got %+v", r)
				}
				if r.Accrual == nil || !r.Accrual.Equal(decimal.RequireFromString("729.98")) {
					t.Errorf("accrual = %v, want 729.98", r.Accrual)
				}
			},
		},
		{
			name: "without accrual",
			handler: func(w http.ResponseWriter, _ *http.Request) {
				fmt.Fprint(w, `{"order":"123","status":"INVALID"}`)
			},
			check: func(t *testing.T, r OrderResult, err error) {
				if err != nil {
					t.Fatalf("unexpected error: %v", err)
				}
				if r.Status != StatusInvalid || r.Accrual != nil {
					t.Errorf("got %+v, want INVALID with nil accrual", r)
				}
			},
		},
		{
			name: "not registered",
			handler: func(w http.ResponseWriter, _ *http.Request) {
				w.WriteHeader(http.StatusNoContent)
			},
			check: func(t *testing.T, _ OrderResult, err error) {
				if !errors.Is(err, ErrNotRegistered) {
					t.Errorf("err = %v, want ErrNotRegistered", err)
				}
			},
		},
		{
			name: "rate limited with Retry-After",
			handler: func(w http.ResponseWriter, _ *http.Request) {
				w.Header().Set("Retry-After", "7")
				w.WriteHeader(http.StatusTooManyRequests)
			},
			check: func(t *testing.T, _ OrderResult, err error) {
				var rl *RateLimiterError
				if !errors.As(err, &rl) {
					t.Fatalf("err = %v, want *RateLimiterError", err)
				}
				if rl.RetryAfter != 7*time.Second {
					t.Errorf("RetryAfter = %s, want 7s", rl.RetryAfter)
				}
				if rl.Error() == "" {
					t.Error("empty error message")
				}
			},
		},
		{
			name: "rate limited without Retry-After",
			handler: func(w http.ResponseWriter, _ *http.Request) {
				w.WriteHeader(http.StatusTooManyRequests)
			},
			check: func(t *testing.T, _ OrderResult, err error) {
				var rl *RateLimiterError
				if !errors.As(err, &rl) || rl.RetryAfter != 60*time.Second {
					t.Errorf("err = %v, want RateLimiterError with 60s", err)
				}
			},
		},
		{
			name: "internal server error",
			handler: func(w http.ResponseWriter, _ *http.Request) {
				w.WriteHeader(http.StatusInternalServerError)
			},
			check: func(t *testing.T, _ OrderResult, err error) {
				if err == nil {
					t.Fatal("expected error, got nil")
				}
				var rl *RateLimiterError
				if errors.Is(err, ErrNotRegistered) || errors.As(err, &rl) {
					t.Errorf("500 must be a generic error, got %v", err)
				}
			},
		},
		{
			name: "broken json",
			handler: func(w http.ResponseWriter, _ *http.Request) {
				fmt.Fprint(w, `{"order":`)
			},
			check: func(t *testing.T, _ OrderResult, err error) {
				if err == nil {
					t.Fatal("expected error, got nil")
				}
			},
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				if r.Method != http.MethodGet || r.URL.Path != "/api/orders/123" {
					t.Errorf("request = %s %s, want GET /api/orders/123", r.Method, r.URL.Path)
				}
				tt.handler(w, r)
			}))
			defer srv.Close()

			r, err := NewClient(srv.URL, srv.Client()).GetOrder(context.Background(), "123")
			tt.check(t, r, err)
		})
	}
}

func TestClient_GetOrder_ServerUnavailable(t *testing.T) {
	srv := httptest.NewServer(http.NotFoundHandler())
	url := srv.URL
	srv.Close()

	_, err := NewClient(url, http.DefaultClient).GetOrder(context.Background(), "123")
	if err == nil {
		t.Fatal("expected error, got nil")
	}
}

func TestParseRetryAfter(t *testing.T) {
	tests := []struct {
		in   string
		want time.Duration
	}{
		{"7", 7 * time.Second},
		{" 120 ", 120 * time.Second},
		{"", 60 * time.Second},
		{"abc", 60 * time.Second},
		{"0", 60 * time.Second},
		{"-5", 60 * time.Second},
	}
	for _, tt := range tests {
		t.Run(tt.in, func(t *testing.T) {
			if got := parseRetryAfter(tt.in); got != tt.want {
				t.Errorf("parseRetryAfter(%q) = %s, want %s", tt.in, got, tt.want)
			}
		})
	}
}
