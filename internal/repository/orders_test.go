package repository

import (
	"context"
	"errors"
	"testing"

	"github.com/shopspring/decimal"
	"github.com/uzarra/gophermart/internal/model"
)

func TestCreateOrder(t *testing.T) {
	repo := setupRepo(t)
	ctx := context.Background()
	alice := mustCreateUser(t, repo, "alice")
	bob := mustCreateUser(t, repo, "bob")

	if err := repo.CreateOrder(ctx, alice, "100"); err != nil {
		t.Fatalf("new order: %v", err)
	}
	if err := repo.CreateOrder(ctx, alice, "100"); !errors.Is(err, model.ErrOrderAlreadyUploaded) {
		t.Errorf("same user: err = %v, want ErrOrderAlreadyUploaded", err)
	}
	if err := repo.CreateOrder(ctx, bob, "100"); !errors.Is(err, model.ErrOrderOwnedByAnotherUser) {
		t.Errorf("another user: err = %v, want ErrOrderOwnedByAnotherUser", err)
	}
}

func TestListOrders(t *testing.T) {
	repo := setupRepo(t)
	ctx := context.Background()
	alice := mustCreateUser(t, repo, "alice")
	bob := mustCreateUser(t, repo, "bob")

	got, err := repo.ListOrders(ctx, alice)
	if err != nil {
		t.Fatalf("ListOrders on empty: %v", err)
	}
	if len(got) != 0 {
		t.Fatalf("got %d orders, want 0", len(got))
	}

	for _, n := range []string{"old", "new"} {
		if err := repo.CreateOrder(ctx, alice, n); err != nil {
			t.Fatalf("CreateOrder(%q): %v", n, err)
		}
	}
	if err := repo.CreateOrder(ctx, bob, "bobs"); err != nil {
		t.Fatalf("CreateOrder(bobs): %v", err)
	}
	if _, err := repo.db.ExecContext(ctx,
		`UPDATE orders SET uploaded_at = now() - interval '1 hour' WHERE number = 'old'`); err != nil {
		t.Fatal(err)
	}
	accrual := decimal.RequireFromString("729.98")
	if err := repo.ApplyAccrual(ctx, "new", model.OrderStatusProcessed, &accrual); err != nil {
		t.Fatal(err)
	}

	got, err = repo.ListOrders(ctx, alice)
	if err != nil {
		t.Fatalf("ListOrders: %v", err)
	}
	if len(got) != 2 {
		t.Fatalf("got %d orders, want 2 (bob's order must not be listed)", len(got))
	}
	if got[0].Number != "new" || got[1].Number != "old" {
		t.Errorf("order = [%s %s], want [new old] (newest first)", got[0].Number, got[1].Number)
	}
	if got[0].Status != model.OrderStatusProcessed || got[0].Accrual == nil || !got[0].Accrual.Equal(accrual) {
		t.Errorf("new order = %+v, want PROCESSED with accrual 729.98", got[0])
	}
	if got[1].Status != model.OrderStatusNew || got[1].Accrual != nil {
		t.Errorf("old order = %+v, want NEW without accrual", got[1])
	}
	if got[1].UploadedAt.IsZero() {
		t.Error("uploaded_at is not scanned")
	}
}

func TestPendingOrders(t *testing.T) {
	repo := setupRepo(t)
	ctx := context.Background()
	alice := mustCreateUser(t, repo, "alice")

	for _, n := range []string{"new", "processing", "invalid", "processed"} {
		if err := repo.CreateOrder(ctx, alice, n); err != nil {
			t.Fatalf("CreateOrder(%q): %v", n, err)
		}
	}
	if _, err := repo.db.ExecContext(ctx,
		`UPDATE orders SET uploaded_at = now() - interval '1 hour' WHERE number = 'processing'`); err != nil {
		t.Fatal(err)
	}
	for number, status := range map[string]model.OrderStatus{
		"processing": model.OrderStatusProcessing,
		"invalid":    model.OrderStatusInvalid,
		"processed":  model.OrderStatusProcessed,
	} {
		if err := repo.ApplyAccrual(ctx, number, status, nil); err != nil {
			t.Fatalf("ApplyAccrual(%q): %v", number, err)
		}
	}

	got, err := repo.PendingOrders(ctx, 10)
	if err != nil {
		t.Fatalf("PendingOrders: %v", err)
	}
	if len(got) != 2 || got[0] != "processing" || got[1] != "new" {
		t.Errorf("got %v, want [processing new] (oldest first, final statuses excluded)", got)
	}

	got, err = repo.PendingOrders(ctx, 1)
	if err != nil {
		t.Fatalf("PendingOrders with limit: %v", err)
	}
	if len(got) != 1 {
		t.Errorf("got %d orders, want 1 (limit)", len(got))
	}
}

func TestApplyAccrual(t *testing.T) {
	repo := setupRepo(t)
	ctx := context.Background()
	alice := mustCreateUser(t, repo, "alice")
	if err := repo.CreateOrder(ctx, alice, "100"); err != nil {
		t.Fatal(err)
	}

	if err := repo.ApplyAccrual(ctx, "100", model.OrderStatusProcessing, nil); err != nil {
		t.Fatalf("PROCESSING: %v", err)
	}
	assertBalance(t, mustBalance(t, repo, alice), "0", "0")

	sum := decimal.RequireFromString("500")
	if err := repo.ApplyAccrual(ctx, "100", model.OrderStatusProcessed, &sum); err != nil {
		t.Fatalf("PROCESSED: %v", err)
	}
	assertBalance(t, mustBalance(t, repo, alice), "500", "0")

	if err := repo.ApplyAccrual(ctx, "100", model.OrderStatusProcessed, &sum); err != nil {
		t.Fatalf("repeated PROCESSED: %v", err)
	}
	if err := repo.ApplyAccrual(ctx, "100", model.OrderStatusInvalid, nil); err != nil {
		t.Fatalf("INVALID after PROCESSED: %v", err)
	}
	assertBalance(t, mustBalance(t, repo, alice), "500", "0")

	orders, err := repo.ListOrders(ctx, alice)
	if err != nil {
		t.Fatal(err)
	}
	if orders[0].Status != model.OrderStatusProcessed {
		t.Errorf("status = %s, want PROCESSED to stay final", orders[0].Status)
	}

	if err := repo.ApplyAccrual(ctx, "unknown", model.OrderStatusProcessed, &sum); err != nil {
		t.Errorf("unknown order: %v", err)
	}
}
