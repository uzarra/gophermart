package repository

import (
	"context"
	"errors"
	"testing"

	"github.com/uzarra/gophermart/internal/model"
)

func TestCreateUser(t *testing.T) {
	repo := setupRepo(t)
	ctx := context.Background()

	id, err := repo.CreateUser(ctx, "alice", "hash")
	if err != nil {
		t.Fatalf("CreateUser: %v", err)
	}
	if id <= 0 {
		t.Errorf("id = %d, want positive", id)
	}

	if _, err := repo.CreateUser(ctx, "alice", "other-hash"); !errors.Is(err, model.ErrLoginTaken) {
		t.Errorf("duplicate login: err = %v, want ErrLoginTaken", err)
	}
}

func TestGetUserByLogin(t *testing.T) {
	repo := setupRepo(t)
	ctx := context.Background()
	id := mustCreateUser(t, repo, "alice")

	u, err := repo.GetUserByLogin(ctx, "alice")
	if err != nil {
		t.Fatalf("GetUserByLogin: %v", err)
	}
	if u.ID != id || u.Login != "alice" || u.PasswordHash != "hash-alice" {
		t.Errorf("got %+v", u)
	}

	if _, err := repo.GetUserByLogin(ctx, "bob"); !errors.Is(err, model.ErrInvalidCredentials) {
		t.Errorf("unknown login: err = %v, want ErrInvalidCredentials", err)
	}
}
