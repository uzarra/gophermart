package config

import (
	"crypto/rand"
	"errors"
	"flag"
	"fmt"
	"log"
	"net/url"
	"strings"
	"time"

	"github.com/caarlos0/env/v11"
)

type Configuration struct {
	RunAddress           string        `env:"RUN_ADDRESS"`
	DatabaseURI          string        `env:"DATABASE_URI"`
	AccrualSystemAddress string        `env:"ACCRUAL_SYSTEM_ADDRESS"`
	AccrualPollInterval  time.Duration `env:"ACCRUAL_POLL_INTERVAL" envDefault:"1s"`
	AccrualBatchSize     int           `env:"ACCRUAL_BATCH_SIZE" envDefault:"50"`
	JWTSecret            string        `env:"JWT_SECRET"`
	TokenTTL             time.Duration `env:"TOKEN_TTL" envDefault:"24h"`
}

func Load(args []string) (*Configuration, error) {
	var cfg Configuration

	fs := flag.NewFlagSet("gophermart", flag.ContinueOnError)
	fs.StringVar(&cfg.RunAddress, "a", ":8080", "The address to run the server on")
	fs.StringVar(&cfg.DatabaseURI, "d", "", "The database URI")
	fs.StringVar(&cfg.AccrualSystemAddress, "r", "http://localhost:9090", "The address of the accrual system")
	fs.StringVar(&cfg.JWTSecret, "j", "", "JWT signing secret (random if empty)")
	if err := fs.Parse(args); err != nil {
		return nil, fmt.Errorf("parse flags: %w", err)
	}
	if err := env.Parse(&cfg); err != nil {
		return nil, fmt.Errorf("parse env: %w", err)
	}
	if cfg.DatabaseURI == "" {
		return nil, errors.New("DATABASE_URI is required")
	}
	if cfg.AccrualBatchSize <= 0 {
		return nil, errors.New("ACCRUAL_BATCH_SIZE must be greater than zero")
	}
	if cfg.AccrualPollInterval <= 0 {
		return nil, errors.New("ACCRUAL_POLL_INTERVAL must be greater than zero")
	}
	if cfg.TokenTTL <= 0 {
		return nil, fmt.Errorf("token ttl must be positive")
	}
	accrual, err := normalizeBaseURL(cfg.AccrualSystemAddress)
	if err != nil {
		return nil, fmt.Errorf("invalid ACCRUAL_SYSTEM_ADDRESS %q: %w", cfg.AccrualSystemAddress, err)
	}
	cfg.AccrualSystemAddress = accrual
	return &cfg, nil
}

func normalizeBaseURL(raw string) (string, error) {
	u, err := url.Parse(raw)
	if err != nil {
		return "", err
	}
	if u.Scheme != "http" && u.Scheme != "https" {
		return "", errors.New("scheme must be http or https")
	}
	if u.Host == "" {
		return "", errors.New("host is required")
	}
	return strings.TrimRight(u.String(), "/"), nil
}

func JWTSecret(fromCfg string) ([]byte, error) {
	if fromCfg != "" {
		return []byte(fromCfg), nil
	}
	b := make([]byte, 32)
	if _, err := rand.Read(b); err != nil {
		return nil, fmt.Errorf("generate jwt secret: %w", err)
	}
	log.Println("JWT_SECRET is not set, using random secret: tokens will not survive restart")
	return b, nil
}
