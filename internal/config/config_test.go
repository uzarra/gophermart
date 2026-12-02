package config

import (
	"os"
	"testing"
	"time"
)

var envKeys = []string{
	"RUN_ADDRESS", "DATABASE_URI", "ACCRUAL_SYSTEM_ADDRESS",
	"ACCRUAL_POLL_INTERVAL", "ACCRUAL_BATCH_SIZE", "JWT_SECRET", "TOKEN_TTL",
}

func clearEnv(t *testing.T) {
	t.Helper()
	for _, k := range envKeys {
		t.Setenv(k, "")
		if err := os.Unsetenv(k); err != nil {
			t.Fatalf("unset %s: %v", k, err)
		}
	}
}

func TestLoad_Defaults(t *testing.T) {
	clearEnv(t)

	cfg, err := Load([]string{"-d", "postgres://localhost/db"})
	if err != nil {
		t.Fatalf("Load: %v", err)
	}

	if cfg.RunAddress != ":8080" {
		t.Errorf("RunAddress = %q, want :8080", cfg.RunAddress)
	}
	if cfg.DatabaseURI != "postgres://localhost/db" {
		t.Errorf("DatabaseURI = %q", cfg.DatabaseURI)
	}
	if cfg.AccrualSystemAddress != "http://localhost:9090" {
		t.Errorf("AccrualSystemAddress = %q, want http://localhost:9090", cfg.AccrualSystemAddress)
	}
	if cfg.AccrualPollInterval != time.Second {
		t.Errorf("AccrualPollInterval = %s, want 1s", cfg.AccrualPollInterval)
	}
	if cfg.AccrualBatchSize != 50 {
		t.Errorf("AccrualBatchSize = %d, want 50", cfg.AccrualBatchSize)
	}
	if cfg.TokenTTL != 24*time.Hour {
		t.Errorf("TokenTTL = %s, want 24h", cfg.TokenTTL)
	}
	if cfg.JWTSecret != "" {
		t.Errorf("JWTSecret = %q, want empty", cfg.JWTSecret)
	}
}

func TestLoad_Flags(t *testing.T) {
	clearEnv(t)

	cfg, err := Load([]string{
		"-a", ":9000",
		"-d", "postgres://flag/db",
		"-r", "http://accrual:8080/",
		"-j", "flag-secret",
	})
	if err != nil {
		t.Fatalf("Load: %v", err)
	}

	if cfg.RunAddress != ":9000" {
		t.Errorf("RunAddress = %q, want :9000", cfg.RunAddress)
	}
	if cfg.DatabaseURI != "postgres://flag/db" {
		t.Errorf("DatabaseURI = %q", cfg.DatabaseURI)
	}
	if cfg.AccrualSystemAddress != "http://accrual:8080" {
		t.Errorf("AccrualSystemAddress = %q, want trailing slash trimmed", cfg.AccrualSystemAddress)
	}
	if cfg.JWTSecret != "flag-secret" {
		t.Errorf("JWTSecret = %q", cfg.JWTSecret)
	}
}

func TestLoad_EnvOverridesFlags(t *testing.T) {
	clearEnv(t)
	t.Setenv("RUN_ADDRESS", ":7000")
	t.Setenv("DATABASE_URI", "postgres://env/db")
	t.Setenv("ACCRUAL_SYSTEM_ADDRESS", "https://accrual.env")
	t.Setenv("ACCRUAL_POLL_INTERVAL", "5s")
	t.Setenv("ACCRUAL_BATCH_SIZE", "10")
	t.Setenv("JWT_SECRET", "env-secret")
	t.Setenv("TOKEN_TTL", "1h30m")

	cfg, err := Load([]string{
		"-a", ":9000",
		"-d", "postgres://flag/db",
		"-r", "http://accrual:8080",
		"-j", "flag-secret",
	})
	if err != nil {
		t.Fatalf("Load: %v", err)
	}

	if cfg.RunAddress != ":7000" {
		t.Errorf("RunAddress = %q, want env value :7000", cfg.RunAddress)
	}
	if cfg.DatabaseURI != "postgres://env/db" {
		t.Errorf("DatabaseURI = %q, want env value", cfg.DatabaseURI)
	}
	if cfg.AccrualSystemAddress != "https://accrual.env" {
		t.Errorf("AccrualSystemAddress = %q, want env value", cfg.AccrualSystemAddress)
	}
	if cfg.AccrualPollInterval != 5*time.Second {
		t.Errorf("AccrualPollInterval = %s, want 5s", cfg.AccrualPollInterval)
	}
	if cfg.AccrualBatchSize != 10 {
		t.Errorf("AccrualBatchSize = %d, want 10", cfg.AccrualBatchSize)
	}
	if cfg.JWTSecret != "env-secret" {
		t.Errorf("JWTSecret = %q, want env value", cfg.JWTSecret)
	}
	if cfg.TokenTTL != 90*time.Minute {
		t.Errorf("TokenTTL = %s, want 1h30m", cfg.TokenTTL)
	}
}

func TestLoad_Errors(t *testing.T) {
	validDB := []string{"-d", "postgres://localhost/db"}

	tests := []struct {
		name string
		args []string
		env  map[string]string
	}{
		{name: "no database uri", args: nil},
		{name: "unknown flag", args: append([]string{"-x", "1"}, validDB...)},
		{name: "flag without value", args: []string{"-d"}},
		{name: "bad token ttl", args: validDB, env: map[string]string{"TOKEN_TTL": "abc"}},
		{name: "zero token ttl", args: validDB, env: map[string]string{"TOKEN_TTL": "0s"}},
		{name: "negative token ttl", args: validDB, env: map[string]string{"TOKEN_TTL": "-1h"}},
		{name: "zero poll interval", args: validDB, env: map[string]string{"ACCRUAL_POLL_INTERVAL": "0s"}},
		{name: "bad batch size", args: validDB, env: map[string]string{"ACCRUAL_BATCH_SIZE": "abc"}},
		{name: "zero batch size", args: validDB, env: map[string]string{"ACCRUAL_BATCH_SIZE": "0"}},
		{name: "accrual without scheme", args: append([]string{"-r", "localhost:9090"}, validDB...)},
		{name: "accrual ftp scheme", args: append([]string{"-r", "ftp://accrual"}, validDB...)},
		{name: "accrual without host", args: append([]string{"-r", "http://"}, validDB...)},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			clearEnv(t)
			for k, v := range tt.env {
				t.Setenv(k, v)
			}

			cfg, err := Load(tt.args)
			if err == nil {
				t.Fatalf("expected error, got config %+v", cfg)
			}
		})
	}
}

func TestNormalizeBaseURL(t *testing.T) {
	tests := []struct {
		in      string
		want    string
		wantErr bool
	}{
		{in: "http://localhost:9090", want: "http://localhost:9090"},
		{in: "http://localhost:9090/", want: "http://localhost:9090"},
		{in: "https://accrual.example/api//", want: "https://accrual.example/api"},
		{in: "localhost:9090", wantErr: true},
		{in: "ftp://accrual", wantErr: true},
		{in: "http://", wantErr: true},
		{in: "://bad", wantErr: true},
		{in: "", wantErr: true},
	}
	for _, tt := range tests {
		t.Run(tt.in, func(t *testing.T) {
			got, err := normalizeBaseURL(tt.in)
			if tt.wantErr {
				if err == nil {
					t.Fatalf("expected error, got %q", got)
				}
				return
			}
			if err != nil {
				t.Fatalf("unexpected error: %v", err)
			}
			if got != tt.want {
				t.Errorf("normalizeBaseURL(%q) = %q, want %q", tt.in, got, tt.want)
			}
		})
	}
}

func TestJWTSecret(t *testing.T) {
	t.Run("from config", func(t *testing.T) {
		got, err := JWTSecret("configured-secret")
		if err != nil {
			t.Fatalf("JWTSecret: %v", err)
		}
		if string(got) != "configured-secret" {
			t.Errorf("got %q, want configured value", got)
		}
	})

	t.Run("random when empty", func(t *testing.T) {
		a, err := JWTSecret("")
		if err != nil {
			t.Fatalf("JWTSecret: %v", err)
		}
		b, err := JWTSecret("")
		if err != nil {
			t.Fatalf("JWTSecret: %v", err)
		}
		if len(a) != 32 || len(b) != 32 {
			t.Errorf("len = %d and %d, want 32", len(a), len(b))
		}
		if string(a) == string(b) {
			t.Error("two random secrets must differ")
		}
	})
}
