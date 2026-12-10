package model

import (
	"time"

	"github.com/shopspring/decimal"
)

// OrderStatus — статус обработки заказа в системе лояльности.
type OrderStatus string

// Статусы обработки заказа.
const (
	// OrderStatusNew — заказ загружен, но ещё не попал в обработку.
	OrderStatusNew OrderStatus = "NEW"
	// OrderStatusProcessing — вознаграждение за заказ рассчитывается.
	OrderStatusProcessing OrderStatus = "PROCESSING"
	// OrderStatusInvalid — система расчёта отказала в начислении. Статус окончательный.
	OrderStatusInvalid OrderStatus = "INVALID"
	// OrderStatusProcessed — расчёт завершён, начисление (если есть) зачислено. Статус окончательный.
	OrderStatusProcessed OrderStatus = "PROCESSED"
)

// Order — заказ, загруженный пользователем для расчёта вознаграждения.
type Order struct {
	// Number — номер заказа, уникальный во всей системе.
	Number string
	// UserID — идентификатор пользователя, загрузившего заказ.
	UserID int64
	// Status — текущий статус обработки.
	Status OrderStatus
	// Accrual — начисленные баллы; nil, если начисления нет или расчёт не завершён.
	Accrual *decimal.Decimal
	// UploadedAt — время загрузки заказа.
	UploadedAt time.Time
}

// Withdrawal — факт списания баллов в счёт оплаты заказа.
type Withdrawal struct {
	// OrderNumber — номер заказа, в счёт которого списаны баллы.
	OrderNumber string
	// Sum — количество списанных баллов.
	Sum decimal.Decimal
	// ProcessedAt — время списания.
	ProcessedAt time.Time
}

// Balance — состояние счёта баллов лояльности пользователя.
type Balance struct {
	// Current — доступный остаток баллов.
	Current decimal.Decimal
	// Withdrawn — сумма баллов, списанных за всё время.
	Withdrawn decimal.Decimal
}

// User — зарегистрированный пользователь.
type User struct {
	// ID — внутренний идентификатор пользователя.
	ID int64
	// Login — уникальный логин.
	Login string
	// PasswordHash — bcrypt-хеш пароля.
	PasswordHash string
}
