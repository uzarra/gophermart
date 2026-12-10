package handler

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/gin-gonic/gin"
	"github.com/shopspring/decimal"
	"github.com/uzarra/gophermart/internal/model"
)

const (
	testToken  = "good"
	testUserID = int64(42)
)

var errInternal = errors.New("db down")

type fakeAuth struct {
	register func(ctx context.Context, login, password string) (string, error)
	login    func(ctx context.Context, login, password string) (string, error)
}

func (f *fakeAuth) Register(ctx context.Context, login, password string) (string, error) {
	return f.register(ctx, login, password)
}

func (f *fakeAuth) Login(ctx context.Context, login, password string) (string, error) {
	return f.login(ctx, login, password)
}

func (f *fakeAuth) ParseToken(token string) (int64, error) {
	if token == testToken {
		return testUserID, nil
	}
	return 0, errors.New("bad token")
}

type fakeOrderService struct {
	upload func(ctx context.Context, userID int64, number string) error
	list   func(ctx context.Context, userID int64) ([]model.Order, error)
}

func (f *fakeOrderService) Upload(ctx context.Context, userID int64, number string) error {
	return f.upload(ctx, userID, number)
}

func (f *fakeOrderService) List(ctx context.Context, userID int64) ([]model.Order, error) {
	return f.list(ctx, userID)
}

type fakeBalanceService struct {
	get         func(ctx context.Context, userID int64) (model.Balance, error)
	withdraw    func(ctx context.Context, userID int64, order string, sum decimal.Decimal) error
	withdrawals func(ctx context.Context, userID int64) ([]model.Withdrawal, error)
}

func (f *fakeBalanceService) Get(ctx context.Context, userID int64) (model.Balance, error) {
	return f.get(ctx, userID)
}

func (f *fakeBalanceService) Withdraw(ctx context.Context, userID int64, order string, sum decimal.Decimal) error {
	return f.withdraw(ctx, userID, order, sum)
}

func (f *fakeBalanceService) Withdrawals(ctx context.Context, userID int64) ([]model.Withdrawal, error) {
	return f.withdrawals(ctx, userID)
}

func newTestRouter(auth AuthService, orders OrderService, balance BalanceService) *gin.Engine {
	gin.SetMode(gin.TestMode)
	r := gin.New()
	New(auth, orders, balance).Routes(r)
	return r
}

func doRequest(t *testing.T, r http.Handler, method, path, contentType, body, token string) *httptest.ResponseRecorder {
	t.Helper()
	req := httptest.NewRequest(method, path, strings.NewReader(body))
	if contentType != "" {
		req.Header.Set("Content-Type", contentType)
	}
	if token != "" {
		req.Header.Set("Authorization", "Bearer "+token)
	}
	w := httptest.NewRecorder()
	r.ServeHTTP(w, req)
	return w
}
