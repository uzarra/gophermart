package handler

import (
	"errors"
	"io"
	"mime"
	"net/http"
	"strings"

	"github.com/gin-gonic/gin"
	"github.com/uzarra/gophermart/internal/model"
)

const maxOrderBody = 256

func (h *Handler) uploadOrder(c *gin.Context) {
	if mediaType, _, err := mime.ParseMediaType(c.ContentType()); err != nil || mediaType != "text/plain" {
		c.AbortWithStatus(http.StatusBadRequest)
		return
	}
	body, err := io.ReadAll(io.LimitReader(c.Request.Body, maxOrderBody))
	if err != nil {
		c.AbortWithStatus(http.StatusBadRequest)
		return
	}
	number := strings.TrimSpace(string(body))
	if number == "" {
		c.AbortWithStatus(http.StatusBadRequest)
		return
	}
	err = h.orders.Upload(c.Request.Context(), currentUserID(c), number)
	switch {
	case err == nil:
		c.Status(http.StatusAccepted)
	case errors.Is(err, model.ErrOrderAlreadyUploaded):
		c.Status(http.StatusOK)
	case errors.Is(err, model.ErrOrderOwnedByAnotherUser):
		c.AbortWithStatus(http.StatusConflict)
	case errors.Is(err, model.ErrInvalidOrderNumber):
		c.AbortWithStatus(http.StatusUnprocessableEntity)
	default:
		internalError(c, err)
	}
}

func (h *Handler) listOrders(c *gin.Context) {
	orders, err := h.orders.List(c.Request.Context(), currentUserID(c))
	if err != nil {
		internalError(c, err)
		return
	}
	if len(orders) == 0 {
		c.Status(http.StatusNoContent)
		return
	}
	resp := make([]orderResponse, 0, len(orders))
	for _, o := range orders {
		resp = append(resp, newOrderResponse(o))
	}
	c.JSON(http.StatusOK, resp)
}
