package main

import (
	"context"
	"errors"
	"log"
	"net/http"
	"os"
	"os/signal"
	"syscall"
	"time"

	"github.com/ztesfyfi/SingBox-Manager/backend/internal/config"
	"github.com/ztesfyfi/SingBox-Manager/backend/internal/httpapi"
	"github.com/ztesfyfi/SingBox-Manager/backend/internal/secretbox"
	"github.com/ztesfyfi/SingBox-Manager/backend/internal/store"
)

func main() {
	cfg := config.Load()
	masterKey, err := secretbox.LoadOrCreateKey(cfg.MasterKeyPath)
	if err != nil {
		log.Fatalf("load master encryption key (refusing to start): %v", err)
	}

	db, err := store.Open(cfg.DatabasePath)
	if err != nil {
		log.Fatalf("open database: %v", err)
	}
	defer db.Close()

	server := &http.Server{
		Addr: cfg.ListenAddr, Handler: httpapi.NewWithKey(db, masterKey),
		ReadHeaderTimeout: 5 * time.Second,
		ReadTimeout: 15 * time.Second, WriteTimeout: 30 * time.Second,
		IdleTimeout: 60 * time.Second,
	}
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()
	go func() {
		log.Printf("SingBox-Manager API listening on %s", cfg.ListenAddr)
		if err := server.ListenAndServe(); err != nil && !errors.Is(err, http.ErrServerClosed) {
			log.Fatalf("http server: %v", err)
		}
	}()
	<-ctx.Done()
	shutdownCtx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	if err := server.Shutdown(shutdownCtx); err != nil {
		log.Printf("shutdown: %v", err)
	}
}
