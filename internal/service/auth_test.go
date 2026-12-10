package service

import (
	"context"
	"errors"
	"strings"
	"testing"
	"time"

	"github.com/golang-jwt/jwt/v5"
	"github.com/uzarra/gophermart/internal/model"
	"golang.org/x/crypto/bcrypt"
)

var testSecret = []byte(strings.Repeat("s", 32))

type fakeUsers struct {
	createUser     func(ctx context.Context, login, hash string) (int64, error)
	getUserByLogin func(ctx context.Context, login string) (model.User, error)
}

func (f *fakeUsers) CreateUser(ctx context.Context, login, hash string) (int64, error) {
	return f.createUser(ctx, login, hash)
}

func (f *fakeUsers) GetUserByLogin(ctx context.Context, login string) (model.User, error) {
	return f.getUserByLogin(ctx, login)
}

func newTestAuth(t *testing.T, users UserRepository) *Auth {
	t.Helper()
	a, err := NewAuth(users, testSecret, time.Hour)
	if err != nil {
		t.Fatalf("NewAuth: %v", err)
	}
	return a
}

func signed(t *testing.T, method jwt.SigningMethod, key any, c claims) string {
	t.Helper()
	s, err := jwt.NewWithClaims(method, c).SignedString(key)
	if err != nil {
		t.Fatal(err)
	}
	return s
}

func TestNewAuth(t *testing.T) {
	tests := []struct {
		name    string
		secret  []byte
		ttl     time.Duration
		wantErr bool
	}{
		{name: "success", secret: testSecret, ttl: time.Hour},
		{name: "short secret", secret: []byte("short"), ttl: time.Hour, wantErr: true},
		{name: "nil secret", secret: nil, ttl: time.Hour, wantErr: true},
		{name: "zero ttl", secret: testSecret, ttl: 0, wantErr: true},
		{name: "negative ttl", secret: testSecret, ttl: -3, wantErr: true},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			a, err := NewAuth(&fakeUsers{}, tt.secret, tt.ttl)
			if tt.wantErr {
				if err == nil {
					t.Fatal("NewAuth should have returned an error")
				}
				return
			}
			if err != nil {
				t.Fatalf("NewAuth should not have returned an error: %v", err)
			}
			if a == nil {
				t.Fatal("NewAuth should have returned a non-nil Auth")
			}
		})
	}
}

func TestAuth_Register(t *testing.T) {
	ctx := context.Background()

	t.Run("success", func(t *testing.T) {
		var gotLogin, gotHash string
		users := &fakeUsers{
			createUser: func(ctx context.Context, login, hash string) (int64, error) {
				gotLogin, gotHash = login, hash
				return 42, nil
			},
		}
		a := newTestAuth(t, users)
		token, err := a.Register(ctx, "alice", "secret")
		if err != nil {
			t.Fatalf("Register: %v", err)
		}
		if gotLogin != "alice" {
			t.Errorf("Register: got %q, want %q", gotLogin, "alice")
		}
		if err := bcrypt.CompareHashAndPassword([]byte(gotHash), []byte("secret")); err != nil {
			t.Errorf("stored hash does not match password: %v", err)
		}
		id, err := a.ParseToken(token)
		if err != nil {
			t.Fatalf("ParseToken: %v", err)
		}
		if id != 42 {
			t.Errorf("ParseToken: got %v, want %v", id, 42)
		}
	})

	t.Run("login taken", func(t *testing.T) {
		users := &fakeUsers{
			createUser: func(context.Context, string, string) (int64, error) {
				return 0, model.ErrLoginTaken
			},
		}
		token, err := newTestAuth(t, users).Register(ctx, "alice", "secret")
		if !errors.Is(err, model.ErrLoginTaken) {
			t.Fatalf("err = %v, want ErrLoginTaken", err)
		}
		if token != "" {
			t.Errorf("token = %q, want empty", token)
		}
	})

	t.Run("password too long", func(t *testing.T) {
		users := &fakeUsers{
			createUser: func(context.Context, string, string) (int64, error) {
				t.Fatal("CreateUser must not be called")
				return 0, nil
			},
		}
		_, err := newTestAuth(t, users).Register(ctx, "alice", strings.Repeat("p", 73))
		if err == nil {
			t.Fatal("expected error, got nil")
		}
	})
}

func TestAuth_Login(t *testing.T) {
	hash, err := bcrypt.GenerateFromPassword([]byte("secret"), bcrypt.MinCost)
	if err != nil {
		t.Fatal(err)
	}
	errDB := errors.New("db down")
	users := &fakeUsers{
		getUserByLogin: func(_ context.Context, login string) (model.User, error) {
			switch login {
			case "alice":
				return model.User{ID: 7, Login: "alice", PasswordHash: string(hash)}, nil
			case "broken":
				return model.User{}, errDB
			default:
				return model.User{}, model.ErrInvalidCredentials
			}
		},
	}
	a := newTestAuth(t, users)

	tests := []struct {
		name     string
		login    string
		password string
		wantID   int64
		wantErr  error
	}{
		{name: "success", login: "alice", password: "secret", wantID: 7},
		{name: "wrong password", login: "alice", password: "wrong", wantErr: model.ErrInvalidCredentials},
		{name: "unknown login", login: "bob", password: "secret", wantErr: model.ErrInvalidCredentials},
		{name: "repository error", login: "broken", password: "secret", wantErr: errDB},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			token, err := a.Login(context.Background(), tt.login, tt.password)
			if tt.wantErr != nil {
				if !errors.Is(err, tt.wantErr) {
					t.Fatalf("err = %v, want %v", err, tt.wantErr)
				}
				return
			}
			if err != nil {
				t.Fatalf("Login: %v", err)
			}
			id, err := a.ParseToken(token)
			if err != nil {
				t.Fatalf("ParseToken: %v", err)
			}
			if id != tt.wantID {
				t.Errorf("user id = %d, want %d", id, tt.wantID)
			}
		})
	}
}

func TestAuth_ParseToken(t *testing.T) {
	a := newTestAuth(t, &fakeUsers{})

	valid := claims{UserID: 99,
		ExpiresAt: jwt.NewNumericDate(time.Now().Add(time.Hour))}

	expired := claims{UserID: 99,
		ExpiresAt: jwt.NewNumericDate(time.Now().Add(-time.Minute))}

	noExp := claims{UserID: 99}

	otherSecret := []byte(strings.Repeat("x", 32))

	tests := []struct {
		name    string
		token   string
		wantID  int64
		wantErr bool
	}{
		{name: "valid", token: signed(t, jwt.SigningMethodHS256, testSecret, valid), wantID: 99},
		{name: "expired", token: signed(t, jwt.SigningMethodHS256, testSecret, expired), wantErr: true},
		{name: "without exp", token: signed(t, jwt.SigningMethodHS256, testSecret, noExp), wantErr: true},
		{name: "other secret", token: signed(t, jwt.SigningMethodHS256, otherSecret, valid), wantErr: true},
		{name: "other HMAC alg", token: signed(t, jwt.SigningMethodHS512, testSecret, valid), wantErr: true},
		{name: "alg none", token: signed(t, jwt.SigningMethodNone, jwt.UnsafeAllowNoneSignatureType, valid), wantErr: true},
		{name: "garbage", token: "not-a-token", wantErr: true},
		{name: "empty", token: "", wantErr: true},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			id, err := a.ParseToken(tt.token)
			if tt.wantErr {
				if err == nil {
					t.Fatalf("expected error, got id=%d", id)
				}
				return
			}
			if err != nil {
				t.Fatalf("ParseToken: %v", err)
			}
			if id != tt.wantID {
				t.Errorf("user id = %d, want %d", id, tt.wantID)
			}
		})
	}
}
