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

var ErrNotRegistered = errors.New("order is not registered in accrual system")

type RateLimiterError struct {
	RetryAfter time.Duration
}

func (e *RateLimiterError) Error() string {
	return fmt.Sprintf("accrual rate limiter exceeded, retry after %v", e.RetryAfter)
}

type Status string

const (
	StatusRegistered Status = "REGISTERED"
	StatusInvalid    Status = "INVALID"
	StatusProcessing Status = "PROCESSING"
	StatusProcessed  Status = "PROCESSED"
)

type OrderResult struct {
	Order   string           `json:"order"`
	Status  Status           `json:"status"`
	Accrual *decimal.Decimal `json:"accrual,omitempty"`
}

type Client struct {
	baseURL    string
	httpClient *http.Client
}

func NewClient(baseURL string, httpClient *http.Client) *Client {
	return &Client{
		baseURL:    baseURL,
		httpClient: httpClient,
	}
}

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
