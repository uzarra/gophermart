package handler

import (
	"errors"
	"net/http"

	"github.com/gin-gonic/gin"
	"github.com/uzarra/gophermart/internal/model"
)

type credentials struct {
	Login    string `json:"login" binding:"required"`
	Password string `json:"password" binding:"required"`
}

func (h *Handler) register(c *gin.Context) {
	var req credentials
	if err := c.ShouldBindJSON(&req); err != nil {
		c.AbortWithStatus(http.StatusBadRequest)
		return
	}
	token, err := h.auth.Register(c.Request.Context(), req.Login, req.Password)
	switch {
	case errors.Is(err, model.ErrLoginTaken):
		c.AbortWithStatus(http.StatusConflict)
		return
	case err != nil:
		internalError(c, err)
		return
	}
	setToken(c, token)
	c.Status(http.StatusOK)
}

func (h *Handler) login(c *gin.Context) {
	var req credentials
	if err := c.ShouldBindJSON(&req); err != nil {
		c.AbortWithStatus(http.StatusBadRequest)
		return
	}
	token, err := h.auth.Login(c.Request.Context(), req.Login, req.Password)
	switch {
	case errors.Is(err, model.ErrInvalidCredentials):
		c.AbortWithStatus(http.StatusUnauthorized)
		return
	case err != nil:
		internalError(c, err)
		return
	}
	setToken(c, token)
	c.Status(http.StatusOK)
}
