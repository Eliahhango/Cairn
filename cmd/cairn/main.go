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

	"github.com/Eliahhango/Cairn/config"
	"github.com/Eliahhango/Cairn/db"
	"github.com/Eliahhango/Cairn/logbuf"
	"github.com/Eliahhango/Cairn/server"
)

func main() {
	log.SetOutput(logbuf.NewWriter(os.Stderr, logbuf.Default))
	cfg, err := config.Load()
	if err != nil {
		log.Fatalf("cairn: config: %v", err)
	}
	dsn, err := cfg.DSN()
	if err != nil {
		log.Fatalf("cairn: %v", err)
	}
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()
	store, err := db.Open(ctx, dsn)
	if err != nil {
		log.Fatalf("cairn: %v", err)
	}
	defer store.Close()
	if err := store.Migrate(ctx); err != nil {
		log.Fatalf("cairn: %v", err)
	}
	srv, err := server.New(cfg, store)
	if err != nil {
		log.Fatalf("cairn: server: %v", err)
	}
	httpSrv := &http.Server{
		Addr:              cfg.ListenAddr,
		Handler:           srv.Handler(),
		ReadHeaderTimeout: 10 * time.Second,
		ReadTimeout:       60 * time.Second,
		WriteTimeout:      120 * time.Second,
		IdleTimeout:       120 * time.Second,
	}
	go func() {
		log.Printf("cairn listening on %s (workspace %s)", cfg.ListenAddr, cfg.WorkspaceRoot)
		if err := httpSrv.ListenAndServe(); err != nil && !errors.Is(err, http.ErrServerClosed) {
			log.Fatalf("cairn: listen: %v", err)
		}
	}()
	<-ctx.Done()
	shutdownCtx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	if err := httpSrv.Shutdown(shutdownCtx); err != nil {
		log.Printf("cairn: shutdown: %v", err)
	}
}
