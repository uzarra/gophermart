package repository

import (
	"context"
	"errors"
	"fmt"
	"sync"
	"testing"

	"github.com/shopspring/decimal"
	"github.com/uzarra/gophermart/internal/model"
)

func TestGetBalance(t *testing.T) {
	repo := setupRepo(t)
	alice := mustCreateUser(t, repo, "alice")

	assertBalance(t, mustBalance(t, repo, alice), "0", "0")

	fund(t, repo, alice, "100", "500.5")
	assertBalance(t, mustBalance(t, repo, alice), "500.5", "0")

	if _, err := repo.GetBalance(context.Background(), 999); err == nil {
		t.Error("unknown user: expected error")
	}
}

func TestWithdraw(t *testing.T) {
	repo := setupRepo(t)
	ctx := context.Background()
	alice := mustCreateUser(t, repo, "alice")
	fund(t, repo, alice, "100", "100")

	if err := repo.Withdraw(ctx, alice, "w1", decimal.RequireFromString("30.5")); err != nil {
		t.Fatalf("Withdraw: %v", err)
	}
	assertBalance(t, mustBalance(t, repo, alice), "69.5", "30.5")

	err := repo.Withdraw(ctx, alice, "w2", decimal.RequireFromString("1000"))
	if !errors.Is(err, model.ErrInsufficientFunds) {
		t.Errorf("insufficient funds: err = %v, want ErrInsufficientFunds", err)
	}
	assertBalance(t, mustBalance(t, repo, alice), "69.5", "30.5")

	err = repo.Withdraw(ctx, alice, "w1", decimal.RequireFromString("10"))
	if !errors.Is(err, model.ErrWithdrawalExists) {
		t.Errorf("duplicate order: err = %v, want ErrWithdrawalExists", err)
	}
	assertBalance(t, mustBalance(t, repo, alice), "69.5", "30.5")
}

func TestWithdraw_Concurrent(t *testing.T) {
	repo := setupRepo(t)
	alice := mustCreateUser(t, repo, "alice")
	fund(t, repo, alice, "100", "100")

	const attempts = 10
	var (
		wg        sync.WaitGroup
		mu        sync.Mutex
		succeeded int
	)
	for i := range attempts {
		wg.Go(func() {
			err := repo.Withdraw(context.Background(), alice, fmt.Sprintf("w%d", i), decimal.NewFromInt(30))
			switch {
			case err == nil:
				mu.Lock()
				succeeded++
				mu.Unlock()
			case errors.Is(err, model.ErrInsufficientFunds):
				// ok
			default:
				t.Errorf("Withdraw: unexpected error %v", err)
			}
		})
	}
	wg.Wait()

	if succeeded != 3 {
		t.Errorf("succeeded = %d, want 3 (100 / 30)", succeeded)
	}
	assertBalance(t, mustBalance(t, repo, alice), "10", "90")
}

func TestListWithdrawals(t *testing.T) {
	repo := setupRepo(t)
	ctx := context.Background()
	alice := mustCreateUser(t, repo, "alice")
	bob := mustCreateUser(t, repo, "bob")
	fund(t, repo, alice, "100", "100")
	fund(t, repo, bob, "200", "100")

	got, err := repo.ListWithdrawals(ctx, alice)
	if err != nil {
		t.Fatalf("ListWithdrawals on empty: %v", err)
	}
	if len(got) != 0 {
		t.Fatalf("got %d, want 0", len(got))
	}

	for _, w := range []struct {
		user   int64
		number string
	}{{alice, "old"}, {alice, "new"}, {bob, "bobs"}} {
		if err := repo.Withdraw(ctx, w.user, w.number, decimal.NewFromInt(10)); err != nil {
			t.Fatalf("Withdraw(%q): %v", w.number, err)
		}
	}
	if _, err := repo.db.ExecContext(ctx,
		`UPDATE withdrawals SET processed_at = now() - interval '1 hour' WHERE order_number = 'old'`); err != nil {
		t.Fatal(err)
	}

	got, err = repo.ListWithdrawals(ctx, alice)
	if err != nil {
		t.Fatalf("ListWithdrawals: %v", err)
	}
	if len(got) != 2 || got[0].OrderNumber != "new" || got[1].OrderNumber != "old" {
		t.Fatalf("got %+v, want [new old] (newest first, bob's excluded)", got)
	}
	if !got[0].Sum.Equal(decimal.NewFromInt(10)) || got[0].ProcessedAt.IsZero() {
		t.Errorf("withdrawal = %+v", got[0])
	}
}
