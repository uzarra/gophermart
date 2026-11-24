package handler

import (
	"context"
	"net/http"

	"github.com/gin-gonic/gin"
	"github.com/shopspring/decimal"
	"github.com/uzarra/gophermart/internal/model"
)

type AuthService interface {
	Register(ctx context.Context, login, password string) (token string, err error)
	Login(ctx context.Context, login, password string) (token string, err error)
	ParseToken(token string) (userID int64, err error)
}

type OrderService interface {
	Upload(ctx context.Context, userID int64, number string) error
	List(ctx context.Context, userID int64) ([]model.Order, error)
}

type BalanceService interface {
	Get(ctx context.Context, userID int64) (model.Balance, error)
	Withdraw(ctx context.Context, userID int64, order string, sum decimal.Decimal) error
	Withdrawals(ctx context.Context, userID int64) ([]model.Withdrawal, error)
}

type Handler struct {
	auth    AuthService
	orders  OrderService
	balance BalanceService
}

func New(auth AuthService, orders OrderService, balance BalanceService) *Handler {
	return &Handler{
		auth:    auth,
		orders:  orders,
		balance: balance,
	}
}

func (h *Handler) Routes(r gin.IRouter) {
	api := r.Group("/api/user")
	api.POST("/register", h.register)
	api.POST("/login", h.login)

	authed := r.Group("/api/user", h.requireAuth)
	authed.POST("/orders", h.uploadOrder)
	authed.GET("/orders", h.listOrders)
	authed.GET("/balance", h.getBalance)
	authed.POST("/balance/withdraw", h.withdraw)
	authed.GET("/withdrawals", h.listWithdrawals)
}

func internalError(c *gin.Context, err error) {
	_ = c.Error(err)
	c.AbortWithStatus(http.StatusInternalServerError)
}
