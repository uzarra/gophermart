package repository

import (
	"context"
	"flag"
	"log"
	"os"
	"testing"

	"github.com/shopspring/decimal"
	"github.com/testcontainers/testcontainers-go"
	"github.com/testcontainers/testcontainers-go/modules/postgres"
	"github.com/uzarra/gophermart/internal/model"
)

var testRepo *PostgresRepo

func TestMain(m *testing.M) {
	os.Exit(runTests(m))
}

func runTests(m *testing.M) int {
	flag.Parse()
	if testing.Short() {
		return m.Run()
	}

	ctx := context.Background()
	ctr, err := postgres.Run(ctx, "postgres:16-alpine",
		postgres.WithDatabase("gophermart"),
		postgres.WithUsername("gophermart"),
		postgres.WithPassword("gophermart"),
		postgres.BasicWaitStrategies(),
	)
	if err != nil {
		log.Printf("postgres container is not available, repository tests will be skipped: %v", err)
		return m.Run()
	}
	defer func() {
		if err := testcontainers.TerminateContainer(ctr); err != nil {
			log.Printf("terminate postgres container: %v", err)
		}
	}()

	dsn, err := ctr.ConnectionString(ctx, "sslmode=disable")
	if err != nil {
		log.Printf("postgres connection string: %v", err)
		return 1
	}
	testRepo, err = NewPostgresRepo(ctx, dsn)
	if err != nil {
		log.Printf("init repository: %v", err)
		return 1
	}
	defer testRepo.Close()

	return m.Run()
}

func setupRepo(t *testing.T) *PostgresRepo {
	t.Helper()
	if testRepo == nil {
		t.Skip("postgres is not available (docker is not running or -short is set)")
	}
	_, err := testRepo.db.ExecContext(context.Background(),
		`TRUNCATE withdrawals, orders, users RESTART IDENTITY CASCADE`)
	if err != nil {
		t.Fatalf("truncate tables: %v", err)
	}
	return testRepo
}

func mustCreateUser(t *testing.T, repo *PostgresRepo, login string) int64 {
	t.Helper()
	id, err := repo.CreateUser(context.Background(), login, "hash-"+login)
	if err != nil {
		t.Fatalf("CreateUser(%q): %v", login, err)
	}
	return id
}

func fund(t *testing.T, repo *PostgresRepo, userID int64, number, amount string) {
	t.Helper()
	ctx := context.Background()
	if err := repo.CreateOrder(ctx, userID, number); err != nil {
		t.Fatalf("CreateOrder(%q): %v", number, err)
	}
	sum := decimal.RequireFromString(amount)
	if err := repo.ApplyAccrual(ctx, number, model.OrderStatusProcessed, &sum); err != nil {
		t.Fatalf("ApplyAccrual(%q): %v", number, err)
	}
}

func mustBalance(t *testing.T, repo *PostgresRepo, userID int64) model.Balance {
	t.Helper()
	b, err := repo.GetBalance(context.Background(), userID)
	if err != nil {
		t.Fatalf("GetBalance: %v", err)
	}
	return b
}

func assertBalance(t *testing.T, got model.Balance, current, withdrawn string) {
	t.Helper()
	if !got.Current.Equal(decimal.RequireFromString(current)) ||
		!got.Withdrawn.Equal(decimal.RequireFromString(withdrawn)) {
		t.Errorf("balance = {current: %s, withdrawn: %s}, want {current: %s, withdrawn: %s}",
			got.Current, got.Withdrawn, current, withdrawn)
	}
}
