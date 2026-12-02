package model

import (
	"time"

	"github.com/shopspring/decimal"
)

type OrderStatus string

const (
	OrderStatusNew        OrderStatus = "NEW"
	OrderStatusProcessing OrderStatus = "PROCESSING"
	OrderStatusInvalid    OrderStatus = "INVALID"
	OrderStatusProcessed  OrderStatus = "PROCESSED"
)

type Order struct {
	Number     string
	UserID     int64
	Status     OrderStatus
	Accrual    *decimal.Decimal
	UploadedAt time.Time
}

type Withdrawal struct {
	OrderNumber string
	Sum         decimal.Decimal
	ProcessedAt time.Time
}

type Balance struct {
	Current   decimal.Decimal
	Withdrawn decimal.Decimal
}

type User struct {
	ID           int64
	Login        string
	PasswordHash string
}
