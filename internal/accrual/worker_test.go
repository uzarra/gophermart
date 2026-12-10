package accrual

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/shopspring/decimal"
	"github.com/uzarra/gophermart/internal/model"
)

type applyCall struct {
	number  string
	status  model.OrderStatus
	accrual *decimal.Decimal
}

type fakeRepo struct {
	pending      []string
	pendingErr   error
	applyErr     error
	gotLimit     int
	pendingCalls int
	applied      []applyCall
	onPending    func()
}

func (f *fakeRepo) PendingOrders(_ context.Context, limit int) ([]string, error) {
	f.pendingCalls++
	f.gotLimit = limit
	if f.onPending != nil {
		f.onPending()
	}
	return f.pending, f.pendingErr
}

func (f *fakeRepo) ApplyAccrual(_ context.Context, number string, status model.OrderStatus, accrual *decimal.Decimal) error {
	f.applied = append(f.applied, applyCall{number: number, status: status, accrual: accrual})
	return f.applyErr
}

type fakeFetcher struct {
	results map[string]OrderResult
	errs    map[string]error
	calls   []string
}

func (f *fakeFetcher) GetOrder(_ context.Context, number string) (OrderResult, error) {
	f.calls = append(f.calls, number)
	if err, ok := f.errs[number]; ok {
		return OrderResult{}, err
	}
	return f.results[number], nil
}

func dec(s string) *decimal.Decimal {
	d := decimal.RequireFromString(s)
	return &d
}

func TestWorker_processOrder(t *testing.T) {
	tests := []struct {
		name      string
		result    OrderResult
		err       error
		applyErr  error
		wantPause time.Duration
		wantApply *applyCall
	}{
		{
			name:      "processed with accrual",
			result:    OrderResult{Order: "1", Status: StatusProcessed, Accrual: dec("500")},
			wantApply: &applyCall{number: "1", status: model.OrderStatusProcessed, accrual: dec("500")},
		},
		{
			name:      "registered maps to processing",
			result:    OrderResult{Order: "1", Status: StatusRegistered},
			wantApply: &applyCall{number: "1", status: model.OrderStatusProcessing},
		},
		{
			name:      "processing",
			result:    OrderResult{Order: "1", Status: StatusProcessing},
			wantApply: &applyCall{number: "1", status: model.OrderStatusProcessing},
		},
		{
			name:      "invalid",
			result:    OrderResult{Order: "1", Status: StatusInvalid},
			wantApply: &applyCall{number: "1", status: model.OrderStatusInvalid},
		},
		{
			name: "not registered",
			err:  ErrNotRegistered,
		},
		{
			name:      "rate limited",
			err:       &RateLimiterError{RetryAfter: 30 * time.Second},
			wantPause: 30 * time.Second,
		},
		{
			name: "fetch error",
			err:  errors.New("connection refused"),
		},
		{
			name:   "unknown status",
			result: OrderResult{Order: "1", Status: "SOMETHING"},
		},
		{
			name:      "apply error is not fatal",
			result:    OrderResult{Order: "1", Status: StatusInvalid},
			applyErr:  errors.New("db down"),
			wantApply: &applyCall{number: "1", status: model.OrderStatusInvalid},
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			repo := &fakeRepo{applyErr: tt.applyErr}
			fetcher := &fakeFetcher{
				results: map[string]OrderResult{"1": tt.result},
				errs:    map[string]error{},
			}
			if tt.err != nil {
				fetcher.errs["1"] = tt.err
			}
			w := NewWorker(repo, fetcher, time.Second, 10)

			pause := w.processOrder(context.Background(), "1")

			if pause != tt.wantPause {
				t.Errorf("pause = %s, want %s", pause, tt.wantPause)
			}
			if tt.wantApply == nil {
				if len(repo.applied) != 0 {
					t.Errorf("ApplyAccrual must not be called, got %+v", repo.applied)
				}
				return
			}
			if len(repo.applied) != 1 {
				t.Fatalf("ApplyAccrual calls = %d, want 1", len(repo.applied))
			}
			got := repo.applied[0]
			if got.number != tt.wantApply.number || got.status != tt.wantApply.status {
				t.Errorf("ApplyAccrual(%q, %s), want (%q, %s)",
					got.number, got.status, tt.wantApply.number, tt.wantApply.status)
			}
			switch {
			case tt.wantApply.accrual == nil && got.accrual != nil:
				t.Errorf("accrual = %s, want nil", got.accrual)
			case tt.wantApply.accrual != nil && (got.accrual == nil || !got.accrual.Equal(*tt.wantApply.accrual)):
				t.Errorf("accrual = %v, want %s", got.accrual, tt.wantApply.accrual)
			}
		})
	}
}

func TestWorker_processBatch(t *testing.T) {
	t.Run("processes all pending orders", func(t *testing.T) {
		repo := &fakeRepo{pending: []string{"1", "2", "3"}}
		fetcher := &fakeFetcher{
			results: map[string]OrderResult{
				"1": {Order: "1", Status: StatusProcessed, Accrual: dec("10")},
				"2": {Order: "2", Status: StatusInvalid},
				"3": {Order: "3", Status: StatusProcessing},
			},
		}
		w := NewWorker(repo, fetcher, time.Second, 25)

		if pause := w.processBatch(context.Background()); pause != 0 {
			t.Errorf("pause = %s, want 0", pause)
		}
		if repo.gotLimit != 25 {
			t.Errorf("PendingOrders limit = %d, want 25", repo.gotLimit)
		}
		if len(fetcher.calls) != 3 || len(repo.applied) != 3 {
			t.Errorf("fetched %v, applied %d, want 3 and 3", fetcher.calls, len(repo.applied))
		}
	})

	t.Run("stops on rate limit", func(t *testing.T) {
		repo := &fakeRepo{pending: []string{"1", "2", "3"}}
		fetcher := &fakeFetcher{
			results: map[string]OrderResult{"1": {Order: "1", Status: StatusInvalid}},
			errs:    map[string]error{"2": &RateLimiterError{RetryAfter: 45 * time.Second}},
		}
		w := NewWorker(repo, fetcher, time.Second, 10)

		if pause := w.processBatch(context.Background()); pause != 45*time.Second {
			t.Errorf("pause = %s, want 45s", pause)
		}
		if len(fetcher.calls) != 2 {
			t.Errorf("fetched %v, want [1 2]: order 3 must not be requested", fetcher.calls)
		}
		if len(repo.applied) != 1 || repo.applied[0].number != "1" {
			t.Errorf("applied %+v, want only order 1", repo.applied)
		}
	})

	t.Run("pending orders error", func(t *testing.T) {
		repo := &fakeRepo{pendingErr: errors.New("db down")}
		fetcher := &fakeFetcher{}
		w := NewWorker(repo, fetcher, time.Second, 10)

		if pause := w.processBatch(context.Background()); pause != 0 {
			t.Errorf("pause = %s, want 0", pause)
		}
		if len(fetcher.calls) != 0 {
			t.Errorf("GetOrder must not be called, got %v", fetcher.calls)
		}
	})

	t.Run("cancelled context", func(t *testing.T) {
		repo := &fakeRepo{pending: []string{"1", "2"}}
		fetcher := &fakeFetcher{}
		w := NewWorker(repo, fetcher, time.Second, 10)

		ctx, cancel := context.WithCancel(context.Background())
		cancel()

		w.processBatch(ctx)
		if len(fetcher.calls) != 0 {
			t.Errorf("GetOrder must not be called after cancel, got %v", fetcher.calls)
		}
	})
}

func TestWorker_Run_StopsOnCancel(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	repo := &fakeRepo{onPending: cancel}
	w := NewWorker(repo, &fakeFetcher{}, time.Hour, 10)

	done := make(chan struct{})
	go func() {
		w.Run(ctx)
		close(done)
	}()

	select {
	case <-done:
	case <-time.After(2 * time.Second):
		t.Fatal("Run did not stop after context cancel")
	}
	if repo.pendingCalls != 1 {
		t.Errorf("PendingOrders calls = %d, want 1", repo.pendingCalls)
	}
}
