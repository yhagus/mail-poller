// Package api serves the HTTP API under /api.
package api

import (
	"errors"
	"log/slog"
	"maps"
	"net/http"
	"net/netip"
	"slices"
	"strings"
	"time"

	"github.com/yhagus/mail-poller/internal/config"
	"github.com/yhagus/mail-poller/internal/ratelimit"
	"github.com/yhagus/mail-poller/internal/store"
)

// API answers every request under /api.
type API struct {
	mux            *http.ServeMux
	store          *store.Store
	logger         *slog.Logger
	now            func() time.Time
	adminPassword  config.Secret
	trustedProxies []netip.Prefix
	signInLimiter  *ratelimit.Limiter
}

// New returns the API on top of data. now is the clock behind every expiry.
func New(cfg config.Config, data *store.Store, logger *slog.Logger, now func() time.Time) *API {
	a := &API{
		mux:            http.NewServeMux(),
		store:          data,
		logger:         logger,
		now:            now,
		adminPassword:  cfg.AdminPassword,
		trustedProxies: cfg.TrustedProxies,
		signInLimiter:  ratelimit.New(maxFailedSignIns, failedSignInWindow, now),
	}
	a.route("/api/v1/health", methods{"GET": a.health})
	a.route("/api/v1/admin/session", methods{
		"GET":    a.requireSession(a.currentSession),
		"POST":   a.signIn,
		"DELETE": a.requireSession(a.signOut),
	})
	a.mux.Handle("/api", a.handle(notFound))
	a.mux.Handle("/api/", a.handle(notFound))
	return a
}

func (a *API) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	a.mux.ServeHTTP(w, r)
}

// handler answers one request, or returns an error to send instead. It must not
// return an error after writing a response.
type handler func(w http.ResponseWriter, r *http.Request) error

// methods maps an HTTP method to its handler. GET also answers HEAD.
type methods map[string]handler

// route serves path, and answers any method not in byMethod with an error.
func (a *API) route(path string, byMethod methods) {
	if get, ok := byMethod["GET"]; ok {
		byMethod["HEAD"] = get
	}
	allowed := strings.Join(slices.Sorted(maps.Keys(byMethod)), ", ")

	a.mux.Handle(path, a.handle(func(w http.ResponseWriter, r *http.Request) error {
		next, ok := byMethod[r.Method]
		if !ok {
			w.Header().Set("Allow", allowed)
			return errMethodNotAllowed
		}
		return next(w, r)
	}))
}

// handle turns the error a handler returns into a response. Anything but an
// *apiError is logged and reaches the caller only as internal_error.
func (a *API) handle(next handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		err := next(w, r)
		if err == nil {
			return
		}
		known, ok := errors.AsType[*apiError](err)
		if !ok {
			a.logger.ErrorContext(r.Context(), "request failed", "method", r.Method, "path", r.URL.Path, "error", err)
			known = errInternal
		}
		writeError(w, known)
	})
}

func (a *API) health(w http.ResponseWriter, _ *http.Request) error {
	writeJSON(w, http.StatusOK, map[string]string{"status": "ok"})
	return nil
}

func notFound(http.ResponseWriter, *http.Request) error {
	return errNotFound
}
