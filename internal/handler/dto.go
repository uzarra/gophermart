package handler

import (
	"time"

	"github.com/shopspring/decimal"
	"github.com/uzarra/gophermart/internal/model"
)

// init включает сериализацию decimal в JSON числами ({"current": 500.5})
// вместо строк: этого требует спецификация API. Флаг глобальный и
// выставляется до запуска любых горутин.
func init() {
	decimal.MarshalJSONWithoutQuotes = true
}

type orderResponse struct {
	Number     string           `json:"number"`
	Status     string           `json:"status"`
	Accrual    *decimal.Decimal `json:"accrual,omitempty"`
	UploadedAt string           `json:"uploaded_at"`
}

func newOrderResponse(o model.Order) orderResponse {
	return orderResponse{
		Number:     o.Number,
		Status:     string(o.Status),
		Accrual:    o.Accrual,
		UploadedAt: o.UploadedAt.Format(time.RFC3339),
	}
}

type balanceResponse struct {
	Current   decimal.Decimal `json:"current"`
	Withdrawn decimal.Decimal `json:"withdrawn"`
}

type withdrawRequest struct {
	Order string          `json:"order" binding:"required"`
	Sum   decimal.Decimal `json:"sum" binding:"required"`
}

type withdrawalResponse struct {
	Order       string          `json:"order"`
	Sum         decimal.Decimal `json:"sum"`
	ProcessedAt string          `json:"processed_at"`
}
