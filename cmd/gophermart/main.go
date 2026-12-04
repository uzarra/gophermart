package main

import (
	"context"
	"errors"
	"fmt"
	"log"
	"net/http"
	"os"
	"os/signal"
	"sync"
	"syscall"
	"time"

	"github.com/gin-gonic/gin"

	"github.com/uzarra/gophermart/internal/accrual"
	"github.com/uzarra/gophermart/internal/config"
	"github.com/uzarra/gophermart/internal/handler"
	"github.com/uzarra/gophermart/internal/repository"
	"github.com/uzarra/gophermart/internal/service"
)

func main() {
	if err := run(); err != nil {
		log.Fatal(err)
	}
}

func run() error {
	cfg, err := config.Load(os.Args[1:])
	if err != nil {
		return fmt.Errorf("load config: %w", err)
	}
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()
	repo, err := repository.NewPostgresRepo(ctx, cfg.DatabaseURI)
	if err != nil {
		return fmt.Errorf("init postgres repo: %w", err)
	}
	defer func() {
		if err := repo.Close(); err != nil {
			log.Printf("close postgres repo: %v", err)
		}
	}()
	accrualClient := accrual.NewClient(cfg.AccrualSystemAddress, &http.Client{Timeout: time.Second * 10})
	worker := accrual.NewWorker(repo, accrualClient, cfg.AccrualPollInterval, cfg.AccrualBatchSize)
	var wg sync.WaitGroup
	wg.Go(func() {
		worker.Run(ctx)
	})
	defer func() {
		stop()
		wg.Wait()
	}()
	secret, err := config.JWTSecret(cfg.JWTSecret)
	if err != nil {
		return err
	}
	authSvc, err := service.NewAuth(repo, secret, cfg.TokenTTL)
	if err != nil {
		return fmt.Errorf("init auth service: %w", err)
	}
	h := handler.New(authSvc, service.NewOrders(repo), service.NewBalance(repo))
	router := gin.Default()
	h.Routes(router)
	srv := &http.Server{
		Addr:              cfg.RunAddress,
		Handler:           router,
		ReadHeaderTimeout: 5 * time.Second,
	}
	errCh := make(chan error, 1)
	go func() {
		if err := srv.ListenAndServe(); err != nil && !errors.Is(err, http.ErrServerClosed) {
			errCh <- err
		}
		close(errCh)
	}()
	select {
	case err := <-errCh:
		return fmt.Errorf("server error: %w", err)
	case <-ctx.Done():
		log.Println("shutting down server...")
	}
	shutdownCtx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	if err := srv.Shutdown(shutdownCtx); err != nil {
		return fmt.Errorf("shutdown server: %w", err)
	}
	return nil
}
