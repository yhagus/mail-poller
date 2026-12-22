// Package service assembles the store, the API and the dashboard into one
// running HTTP service.
package service

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"net"
	"net/http"
	"time"

	"github.com/yhagus/mail-poller/internal/api"
	"github.com/yhagus/mail-poller/internal/config"
	"github.com/yhagus/mail-poller/internal/dashboard"
	"github.com/yhagus/mail-poller/internal/store"
)

const (
	readHeaderTimeout = 10 * time.Second
	idleTimeout       = 2 * time.Minute
)

// Options are what the service needs besides its settings.
type Options struct {
	Logger *slog.Logger
	// Now is the clock behind every stored time and every expiry.
	Now func() time.Time
}

// Service is a running service.
type Service struct {
	listener net.Listener
	server   *http.Server
	store    *store.Store
	served   chan error
}

// Start opens the data file and begins serving. The context covers startup only.
// The caller must call Shutdown.
func Start(ctx context.Context, cfg config.Config, opts Options) (*Service, error) {
	pages, err := dashboard.Handler()
	if err != nil {
		return nil, err
	}
	data, err := store.Open(ctx, cfg.DataPath)
	if err != nil {
		return nil, err
	}
	var listen net.ListenConfig
	listener, err := listen.Listen(ctx, "tcp", cfg.ListenAddr)
	if err != nil {
		return nil, errors.Join(fmt.Errorf("start listening: %w", err), data.Close())
	}

	apiHandler := api.New(cfg, data, opts.Logger, opts.Now)
	mux := http.NewServeMux()
	mux.Handle("/api", apiHandler)
	mux.Handle("/api/", apiHandler)
	mux.Handle("/", pages)

	s := &Service{
		listener: listener,
		// ReadTimeout and WriteTimeout stay unset: either one would cut off a
		// request that is held open while it waits for a Message. limitBodyTime
		// guards against slow senders instead.
		server: &http.Server{
			Handler:           limitBodyTime(mux),
			ReadHeaderTimeout: readHeaderTimeout,
			IdleTimeout:       idleTimeout,
			ErrorLog:          slog.NewLogLogger(opts.Logger.Handler(), slog.LevelWarn),
		},
		store:  data,
		served: make(chan error, 1),
	}
	go func() { s.served <- s.server.Serve(listener) }()
	return s, nil
}

// Addr returns the host:port the service listens on.
func (s *Service) Addr() string {
	return s.listener.Addr().String()
}

// Failed delivers an error if the service stops serving on its own.
func (s *Service) Failed() <-chan error {
	return s.served
}

// Shutdown stops accepting requests, waits for running ones until ctx ends, then
// closes the data file.
func (s *Service) Shutdown(ctx context.Context) error {
	err := s.server.Shutdown(ctx)
	if err != nil {
		err = errors.Join(fmt.Errorf("wait for running requests: %w", err), s.server.Close())
	}
	return errors.Join(err, s.store.Close())
}
