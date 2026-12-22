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
	"path"
	"strings"
	"sync"
	"time"

	"github.com/yhagus/mail-poller/internal/api"
	"github.com/yhagus/mail-poller/internal/clock"
	"github.com/yhagus/mail-poller/internal/config"
	"github.com/yhagus/mail-poller/internal/dashboard"
	"github.com/yhagus/mail-poller/internal/mailbox"
	"github.com/yhagus/mail-poller/internal/polling"
	"github.com/yhagus/mail-poller/internal/provider/imap"
	"github.com/yhagus/mail-poller/internal/reading"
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
	// After waits on the same clock.
	After clock.After
}

// Service is a running service.
type Service struct {
	listener net.Listener
	server   *http.Server
	store    *store.Store
	// mailboxes can still be signing in for callers that have left.
	mailboxes *mailbox.Registry
	failed    chan error
	// background counts the goroutines that use the store, one per open connection
	// included. Shutdown waits for them before it closes the store.
	background sync.WaitGroup
	// stopCleanup ends the hourly cleanup of the Activity log.
	stopCleanup context.CancelFunc
}

// Start opens the data file and begins serving. The context covers startup only.
// The caller must call Shutdown.
func Start(ctx context.Context, cfg config.Config, opts Options) (*Service, error) {
	pages, err := dashboard.Handler()
	if err != nil {
		return nil, err
	}
	dataStore, err := store.Open(ctx, cfg.DataPath)
	if err != nil {
		return nil, err
	}
	if err := deleteOldActivity(ctx, dataStore, opts.Now()); err != nil {
		return nil, errors.Join(err, dataStore.Close())
	}
	mailboxes, err := mailbox.NewRegistry(dataStore, imap.New(cfg.MailAuthorities, opts.After), cfg.EncryptionKey, opts.Now)
	if err != nil {
		return nil, errors.Join(err, dataStore.Close())
	}
	fail := func(err error) (*Service, error) {
		mailboxes.Close(ctx)
		return nil, errors.Join(err, dataStore.Close())
	}
	poller, err := polling.New(mailboxes, cfg.EncryptionKey, opts.Now, opts.After)
	if err != nil {
		return fail(err)
	}
	var listen net.ListenConfig
	listener, err := listen.Listen(ctx, "tcp", cfg.ListenAddr)
	if err != nil {
		return fail(fmt.Errorf("start listening: %w", err))
	}

	reader := reading.New(mailboxes, opts.After)
	handler := splitAPI(api.New(cfg, dataStore, mailboxes, poller, reader, opts.Logger, opts.Now), pages)
	cleanupCtx, stopCleanup := context.WithCancel(context.Background())
	s := &Service{
		listener: listener,
		// ReadTimeout and WriteTimeout stay unset: either one would cut off a
		// request that is held open while it waits for a Message. limitBodyTime
		// guards against slow senders instead.
		server: &http.Server{
			Handler:           limitBodyTime(handler),
			ReadHeaderTimeout: readHeaderTimeout,
			IdleTimeout:       idleTimeout,
			ErrorLog:          slog.NewLogLogger(opts.Logger.Handler(), slog.LevelWarn),
		},
		store:       dataStore,
		mailboxes:   mailboxes,
		failed:      make(chan error, 1),
		stopCleanup: stopCleanup,
	}
	s.server.ConnState = s.countConnection
	s.background.Go(func() { keepDeletingOldActivity(cleanupCtx, dataStore, opts) })
	s.background.Go(func() {
		if err := s.server.Serve(listener); !errors.Is(err, http.ErrServerClosed) {
			s.failed <- err
		}
	})
	return s, nil
}

// splitAPI sends every path that means one under /api to apiHandler, and the rest
// to pages. http.ServeMux can't make that split: it would redirect "//api" and take
// "/api%2Fv1" for a page.
func splitAPI(apiHandler, pages http.Handler) http.Handler {
	pagesMux := http.NewServeMux() // Redirects unclean page paths.
	pagesMux.Handle("/", pages)
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		cleaned := path.Clean("/" + r.URL.Path)
		if cleaned == "/api" || strings.HasPrefix(cleaned, "/api/") {
			apiHandler.ServeHTTP(w, r)
			return
		}
		pagesMux.ServeHTTP(w, r)
	})
}

// countConnection keeps a connection's goroutine in s.background. server.Close
// doesn't wait for running requests, and those still write to the Activity log.
func (s *Service) countConnection(_ net.Conn, state http.ConnState) {
	switch state {
	case http.StateNew:
		s.background.Add(1)
	case http.StateClosed, http.StateHijacked:
		s.background.Done()
	}
}

// Addr returns the host:port the service listens on.
func (s *Service) Addr() string {
	return s.listener.Addr().String()
}

// Failed delivers an error if the service stops serving on its own. It delivers
// nothing after a normal Shutdown.
func (s *Service) Failed() <-chan error {
	return s.failed
}

// Shutdown stops accepting requests and waits for running ones until ctx ends. It
// then cuts off the rest, waits for their handlers to return, and closes the data
// file. Logins to mail servers whose callers have left count as running too.
func (s *Service) Shutdown(ctx context.Context) error {
	err := s.server.Shutdown(ctx)
	if err != nil {
		err = errors.Join(fmt.Errorf("wait for running requests: %w", err), s.server.Close())
	}
	s.stopCleanup()
	s.background.Wait()
	s.mailboxes.Close(ctx)
	return errors.Join(err, s.store.Close())
}
