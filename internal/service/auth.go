package service

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/golang-jwt/jwt/v5"
	"github.com/uzarra/gophermart/internal/model"
	"golang.org/x/crypto/bcrypt"
)

// Auth — сервис регистрации и аутентификации. Пароли хранятся в виде
// bcrypt-хешей, для авторизации выдаются JWT (HS256) с ограниченным сроком жизни.
type Auth struct {
	users  UserRepository
	secret []byte
	ttl    time.Duration
}

// NewAuth создаёт сервис аутентификации. secret должен быть не короче 32 байт,
// ttl — положительным, иначе возвращается ошибка.
func NewAuth(users UserRepository, secret []byte, ttl time.Duration) (*Auth, error) {
	if len(secret) < 32 {
		return nil, errors.New("jwt secret must be at least 32 bytes")
	}
	if ttl <= 0 {
		return nil, errors.New("jwt ttl must be positive")
	}
	return &Auth{
		users:  users,
		secret: secret,
		ttl:    ttl,
	}, nil
}

type claims struct {
	jwt.RegisteredClaims
	UserID int64 `json:"uid"`
}

// Register создаёт пользователя и возвращает токен авторизации для него.
// Если логин занят, возвращает model.ErrLoginTaken.
func (a *Auth) Register(ctx context.Context, login, password string) (string, error) {
	hash, err := bcrypt.GenerateFromPassword([]byte(password), bcrypt.DefaultCost)
	if err != nil {
		return "", fmt.Errorf("hash password: %w", err)
	}
	id, err := a.users.CreateUser(ctx, login, string(hash))
	if err != nil {
		return "", err
	}
	return a.issueToken(id)
}

// Login проверяет пару логин/пароль и возвращает токен авторизации.
// При неверном логине или пароле возвращает model.ErrInvalidCredentials.
func (a *Auth) Login(ctx context.Context, login, password string) (string, error) {
	user, err := a.users.GetUserByLogin(ctx, login)
	if err != nil {
		return "", err
	}
	if err := bcrypt.CompareHashAndPassword([]byte(user.PasswordHash), []byte(password)); err != nil {
		return "", model.ErrInvalidCredentials
	}
	return a.issueToken(user.ID)
}

// ParseToken проверяет подпись, алгоритм и срок действия токена
// и возвращает идентификатор пользователя.
func (a *Auth) ParseToken(token string) (int64, error) {
	var c claims
	_, err := jwt.ParseWithClaims(token, &c,
		func(t *jwt.Token) (any, error) { return a.secret, nil },
		jwt.WithValidMethods([]string{jwt.SigningMethodHS256.Alg()}),
		jwt.WithExpirationRequired(),
	)
	if err != nil {
		return 0, fmt.Errorf("parse token: %w", err)
	}
	return c.UserID, nil
}

func (a *Auth) issueToken(userID int64) (string, error) {
	now := time.Now()
	c := claims{
		IssuedAt:  jwt.NewNumericDate(now),
		ExpiresAt: jwt.NewNumericDate(now.Add(a.ttl)),
		UserID:    userID,
	}
	s, err := jwt.NewWithClaims(jwt.SigningMethodHS256, c).SignedString(a.secret)
	if err != nil {
		return "", fmt.Errorf("sign token: %w", err)
	}
	return s, nil
}
