package config

import (
	"errors"
	"flag"
	"fmt"
	"net/url"
	"strings"

	"github.com/caarlos0/env/v11"
)

type Configuration struct {
	RunAddress           string `env:"RUN_ADDRESS"`
	DatabaseURI          string `env:"DATABASE_URI"`
	AccrualSystemAddress string `env:"ACCRUAL_SYSTEM_ADDRESS"`
}

func Load() (*Configuration, error) {
	var cfg Configuration

	flag.StringVar(&cfg.RunAddress, "a", ":8080", "The address to run the server on")
	flag.StringVar(&cfg.DatabaseURI, "d", "", "The database URI")
	flag.StringVar(&cfg.AccrualSystemAddress, "r", "http://localhost:9090", "The address of the accrual system")
	flag.Parse()
	if err := env.Parse(&cfg); err != nil {
		return nil, fmt.Errorf("parse env: %w", err)
	}
	if cfg.DatabaseURI == "" {
		return nil, errors.New("DATABASE_URI is required")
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
