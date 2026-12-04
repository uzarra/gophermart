package handler

import (
	"errors"
	"net/http"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/uzarra/gophermart/internal/model"
)

func (h *Handler) getBalance(c *gin.Context) {
	b, err := h.balance.Get(c.Request.Context(), currentUserID(c))
	if err != nil {
		internalError(c, err)
		return
	}
	c.JSON(http.StatusOK, balanceResponse{
		Current:   b.Current,
		Withdrawn: b.Withdrawn,
	})
}

func (h *Handler) withdraw(c *gin.Context) {
	var req withdrawRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		c.AbortWithStatus(http.StatusBadRequest)
		return
	}
	if !req.Sum.IsPositive() || !req.Sum.Equal(req.Sum.Truncate(2)) {
		c.AbortWithStatus(http.StatusBadRequest)
		return
	}
	err := h.balance.Withdraw(c.Request.Context(), currentUserID(c), req.Order, req.Sum)
	switch {
	case err == nil:
		c.Status(http.StatusOK)
	case errors.Is(err, model.ErrInsufficientFunds):
		c.AbortWithStatus(http.StatusPaymentRequired)
	case errors.Is(err, model.ErrInvalidOrderNumber) || errors.Is(err, model.ErrWithdrawalExists):
		c.AbortWithStatus(http.StatusUnprocessableEntity)
	default:
		internalError(c, err)
	}
}

func (h *Handler) listWithdrawals(c *gin.Context) {
	ws, err := h.balance.Withdrawals(c.Request.Context(), currentUserID(c))
	if err != nil {
		internalError(c, err)
		return
	}
	if len(ws) == 0 {
		c.Status(http.StatusNoContent)
		return
	}
	resp := make([]withdrawalResponse, 0, len(ws))
	for _, w := range ws {
		resp = append(resp, withdrawalResponse{
			Order:       w.OrderNumber,
			Sum:         w.Sum,
			ProcessedAt: w.ProcessedAt.Format(time.RFC3339),
		})
	}
	c.JSON(http.StatusOK, resp)
}
