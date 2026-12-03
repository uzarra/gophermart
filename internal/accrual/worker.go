package accrual

import (
	"context"
	"errors"
	"log"
	"time"

	"github.com/shopspring/decimal"
	"github.com/uzarra/gophermart/internal/model"
)

// Repository — хранилище заказов, необходимое воркеру.
type Repository interface {
	PendingOrders(ctx context.Context, limit int) ([]string, error)
	ApplyAccrual(ctx context.Context, number string, status model.OrderStatus, accrual *decimal.Decimal) error
}

// OrderFetcher — источник результатов расчёта по заказу. Реализуется *Client.
type OrderFetcher interface {
	GetOrder(ctx context.Context, number string) (OrderResult, error)
}

// Worker периодически запрашивает у системы расчёта статусы заказов
// в NEW и PROCESSING и сохраняет результаты через Repository.
// При ответе 429 приостанавливает опрос на время из Retry-After.
type Worker struct {
	repository Repository
	client     OrderFetcher
	interval   time.Duration
	batchSize  int
}

// NewWorker создаёт воркер, который каждые interval обрабатывает
// до batchSize необработанных заказов.
func NewWorker(repository Repository, client OrderFetcher, interval time.Duration, batchSize int) *Worker {
	return &Worker{
		repository: repository,
		client:     client,
		interval:   interval,
		batchSize:  batchSize,
	}
}

// Run запускает цикл опроса и блокируется до отмены ctx.
// Первый проход выполняется сразу после запуска.
func (w *Worker) Run(ctx context.Context) {
	timer := time.NewTimer(0)
	defer timer.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-timer.C:
		}
		wait := w.interval
		if pause := w.processBatch(ctx); pause > 0 {
			wait = pause
		}
		timer.Reset(wait)
	}
}

func (w *Worker) processBatch(ctx context.Context) time.Duration {
	numbers, err := w.repository.PendingOrders(ctx, w.batchSize)
	if err != nil {
		log.Printf("accrual: load pending orders: %v", err)
		return 0
	}
	for _, number := range numbers {
		if ctx.Err() != nil {
			return 0
		}
		if pause := w.processOrder(ctx, number); pause > 0 {
			return pause
		}
	}
	return 0
}

func (w *Worker) processOrder(ctx context.Context, number string) time.Duration {
	result, err := w.client.GetOrder(ctx, number)
	var rl *RateLimiterError
	switch {
	case errors.As(err, &rl):
		log.Printf("accrual: %v", rl)
		return rl.RetryAfter
	case errors.Is(err, ErrNotRegistered):
		return 0
	case err != nil:
		log.Printf("accrual: order %s: %v", number, err)
		return 0
	}
	status, ok := toOrderStatus(result.Status)
	if !ok {
		log.Printf("accrual: order %s: unknown status: %q", number, result.Status)
		return 0
	}
	if err = w.repository.ApplyAccrual(ctx, number, status, result.Accrual); err != nil {
		log.Printf("accrual: apply order %s: %v", number, err)
	}
	return 0
}

func toOrderStatus(s Status) (model.OrderStatus, bool) {
	switch s {
	case StatusRegistered, StatusProcessing:
		return model.OrderStatusProcessing, true
	case StatusInvalid:
		return model.OrderStatusInvalid, true
	case StatusProcessed:
		return model.OrderStatusProcessed, true
	default:
		return "", false
	}
}
