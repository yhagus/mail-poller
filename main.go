// Mail Poller lets end-to-end tests read the emails an application sends.
package main

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"os"
	"os/signal"
	"syscall"
	"time"

	"github.com/yhagus/mail-poller/internal/config"
	"github.com/yhagus/mail-poller/internal/service"
)

// shutdownTimeout is how long running requests may take to finish on shutdown.
const shutdownTimeout = 10 * time.Second

func main() {
	if err := run(); err != nil {
		fmt.Fprintln(os.Stderr, "mail-poller:", err)
		os.Exit(1)
	}
}

func run() error {
	cfg, err := config.Load(os.Getenv)
	if err != nil {
		return err
	}
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()

	logger := slog.New(slog.NewTextHandler(os.Stderr, nil))
	running, err := service.Start(ctx, cfg, service.Options{Logger: logger, Now: time.Now, After: time.After})
	if err != nil {
		return err
	}
	logger.Info("service started", "address", running.Addr(), "data", cfg.DataPath)

	var failure error
	select {
	case failure = <-running.Failed():
	case <-ctx.Done():
		logger.Info("service stopping")
		stop() // A second signal ends the process at once.
	}
	shutdownCtx, cancel := context.WithTimeout(context.Background(), shutdownTimeout)
	defer cancel()
	return errors.Join(failure, running.Shutdown(shutdownCtx))
}
