package accrual

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"time"

	"github.com/shopspring/decimal"
)

// ErrNotRegistered означает, что система расчёта ещё не знает о заказе (ответ 204).
var ErrNotRegistered = errors.New("order is not registered in accrual system")

// RateLimiterError возвращается, когда система расчёта ограничила частоту
// запросов (ответ 429).
type RateLimiterError struct {
	// RetryAfter — сколько ждать перед следующим запросом (из заголовка Retry-After).
	RetryAfter time.Duration
}

// Error реализует интерфейс error.
func (e *RateLimiterError) Error() string {
	return fmt.Sprintf("accrual rate limiter exceeded, retry after %v", e.RetryAfter)
}

// Status — статус расчёта начисления во внешней системе.
type Status string

// Статусы расчёта во внешней системе.
const (
	// StatusRegistered — заказ зарегистрирован, вознаграждение ещё не рассчитано.
	StatusRegistered Status = "REGISTERED"
	// StatusInvalid — заказ не принят к расчёту. Статус окончательный.
	StatusInvalid Status = "INVALID"
	// StatusProcessing — расчёт начисления в процессе.
	StatusProcessing Status = "PROCESSING"
	// StatusProcessed — расчёт окончен. Статус окончательный.
	StatusProcessed Status = "PROCESSED"
)

// OrderResult — ответ системы расчёта по одному заказу.
type OrderResult struct {
	// Order — номер заказа.
	Order string `json:"order"`
	// Status — статус расчёта.
	Status Status `json:"status"`
	// Accrual — рассчитанные баллы; nil, если начисления нет.
	Accrual *decimal.Decimal `json:"accrual,omitempty"`
}

// Client — HTTP-клиент системы расчёта начислений.
type Client struct {
	baseURL    string
	httpClient *http.Client
}

// NewClient создаёт клиент для системы расчёта с базовым адресом baseURL
// (без завершающего слеша), выполняющий запросы через httpClient.
func NewClient(baseURL string, httpClient *http.Client) *Client {
	return &Client{
		baseURL:    baseURL,
		httpClient: httpClient,
	}
}

// GetOrder запрашивает результат расчёта для заказа number.
// Возвращает ErrNotRegistered, если заказ неизвестен системе, и
// *RateLimiterError, если превышен лимит запросов.
func (c *Client) GetOrder(ctx context.Context, number string) (OrderResult, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet,
		fmt.Sprintf("%s/api/orders/%s", c.baseURL, url.PathEscape(number)), nil)
	if err != nil {
		return OrderResult{}, fmt.Errorf("build accrual request: %w", err)
	}
	resp, err := c.httpClient.Do(req)
	if err != nil {
		return OrderResult{}, fmt.Errorf("do accrual request: %w", err)
	}
	defer resp.Body.Close()
	switch resp.StatusCode {
	case http.StatusOK:
		var r OrderResult
		if err := json.NewDecoder(resp.Body).Decode(&r); err != nil {
			return OrderResult{}, fmt.Errorf("decode accrual response: %w", err)
		}
		return r, nil
	case http.StatusNoContent:
		return OrderResult{}, ErrNotRegistered
	case http.StatusTooManyRequests:
		return OrderResult{}, &RateLimiterError{RetryAfter: parseRetryAfter(resp.Header.Get("Retry-After"))}
	default:
		_, _ = io.Copy(io.Discard, io.LimitReader(resp.Body, 4<<10))
		return OrderResult{}, fmt.Errorf("accrual: unexpected status code %d", resp.StatusCode)
	}
}

func parseRetryAfter(v string) time.Duration {
	if s, err := strconv.Atoi(strings.TrimSpace(v)); err == nil && s > 0 {
		return time.Duration(s) * time.Second
	}
	return 60 * time.Second
}
