// Package api serves the HTTP API under /api.
package api

import (
	"context"
	"errors"
	"log/slog"
	"maps"
	"net/http"
	"net/netip"
	"path"
	"slices"
	"strings"
	"time"

	"github.com/yhagus/mail-poller/internal/config"
	"github.com/yhagus/mail-poller/internal/mailbox"
	"github.com/yhagus/mail-poller/internal/polling"
	"github.com/yhagus/mail-poller/internal/ratelimit"
	"github.com/yhagus/mail-poller/internal/reading"
	"github.com/yhagus/mail-poller/internal/store"
)

// API answers every request under /api.
type API struct {
	mux            *http.ServeMux
	store          *store.Store
	mailboxes      *mailbox.Registry
	poller         *polling.Poller
	reader         *reading.Reader
	logger         *slog.Logger
	now            func() time.Time
	adminPassword  config.Secret
	trustedProxies []netip.Prefix
	signInLimiter  *ratelimit.Limiter
	// clientLimiter is apart from signInLimiter, so that a test suite with wrong
	// credentials doesn't lock the administrator out from the same address.
	clientLimiter *ratelimit.Limiter
}

// New returns the API on top of dataStore, mailboxes, poller and reader, which must share
// that store. now is the clock behind every expiry.
func New(cfg config.Config, dataStore *store.Store, mailboxes *mailbox.Registry, poller *polling.Poller, reader *reading.Reader, logger *slog.Logger, now func() time.Time) *API {
	a := &API{
		mux:            http.NewServeMux(),
		store:          dataStore,
		mailboxes:      mailboxes,
		poller:         poller,
		reader:         reader,
		logger:         logger,
		now:            now,
		adminPassword:  slices.Clone(cfg.AdminPassword),
		trustedProxies: slices.Clone(cfg.TrustedProxies),
		signInLimiter:  ratelimit.New(maxFailedSignIns, failedSignInWindow, now),
		clientLimiter:  ratelimit.New(maxFailedClientRequests, failedClientRequestWindow, now),
	}
	a.route("/api/v1/health", methods{http.MethodGet: a.health})
	a.route("/api/v1/admin/session", methods{
		http.MethodGet:    a.requireSession(a.currentSession),
		http.MethodPost:   a.record(actorAdministrator, "sign_in", a.signIn),
		http.MethodDelete: a.adminAction("sign_out", a.signOut),
	})
	a.route("/api/v1/admin/activity", methods{http.MethodGet: a.adminAction("activity_list", a.listActivity)})
	a.route("/api/v1/admin/mailboxes", methods{
		http.MethodGet:  a.adminAction("mailbox_list", a.listMailboxes),
		http.MethodPost: a.adminAction("mailbox_create", a.createMailbox),
	})
	a.route("/api/v1/admin/mailboxes/{name}", methods{
		http.MethodGet:    a.adminMailboxAction("mailbox_read", a.readMailbox),
		http.MethodPatch:  a.adminMailboxAction("mailbox_update", a.updateMailbox),
		http.MethodDelete: a.adminMailboxAction("mailbox_delete", a.deleteMailbox),
	})
	a.route("/api/v1/admin/mailboxes/{name}/connection-test", methods{
		http.MethodPost: a.adminMailboxAction("mailbox_test", a.testMailbox),
	})
	a.route("/api/v1/admin/mailboxes/{name}/folders", methods{
		http.MethodGet: a.adminMailboxAction("folder_list", a.listFolders),
	})
	a.route("/api/v1/admin/mailboxes/{name}/messages", methods{
		http.MethodGet: a.adminMailboxAction("message_list", a.listMessages),
	})
	a.route("/api/v1/admin/mailboxes/{name}/messages/{id}", methods{
		http.MethodGet: a.adminMailboxAction("message_read", a.readMessage),
	})
	a.route("/api/v1/admin/connection-test", methods{http.MethodPost: a.adminAction("mailbox_test", a.testSettings)})
	a.route("/api/v1/admin/clients", methods{
		http.MethodGet:  a.adminAction("client_list", a.listClients),
		http.MethodPost: a.adminAction("client_create", a.createClient),
	})
	a.route("/api/v1/admin/clients/{clientId}", methods{
		http.MethodGet:   a.adminClientAction("client_read", a.readClient),
		http.MethodPatch: a.adminClientAction("client_update", a.updateClient),
	})
	a.route("/api/v1/admin/clients/{clientId}/secret", methods{
		http.MethodPost: a.adminClientAction("client_secret_replace", a.replaceClientSecret),
	})
	a.route("/api/v1/admin/clients/{clientId}/revoke", methods{
		http.MethodPost: a.adminClientAction("client_revoke", a.revokeClient),
	})
	a.route("/api/v1/mailboxes", methods{http.MethodGet: a.clientAction("mailbox_list", a.listClientMailboxes)})
	a.route("/api/v1/mailboxes/{name}/bookmarks", methods{
		http.MethodPost: a.clientMailboxAction("bookmark_create", a.takeBookmark),
	})
	a.route("/api/v1/mailboxes/{name}/poll", methods{http.MethodPost: a.clientMailboxAction("poll", a.poll)})
	a.mux.Handle("/", a.handle(notFound))
	return a
}

// ServeHTTP answers a request with JSON, whatever its path. http.ServeMux would
// redirect a path with empty or dot segments, so those get not_found here.
func (a *API) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	requested := r.URL.EscapedPath()
	if path.Clean(requested) != strings.TrimSuffix(requested, "/") {
		writeError(w, errNotFound)
		return
	}
	a.mux.ServeHTTP(w, r)
}

// handler answers one request, or returns an error to send instead. It must not
// return an error after writing a response.
type handler func(w http.ResponseWriter, r *http.Request) error

// methods maps an HTTP method to its handler. GET also answers HEAD.
type methods map[string]handler

// route serves pattern, and answers any method not in byMethod with an error.
func (a *API) route(pattern string, byMethod methods) {
	if get, ok := byMethod[http.MethodGet]; ok {
		byMethod[http.MethodHead] = get
	}
	allowed := strings.Join(slices.Sorted(maps.Keys(byMethod)), ", ")

	a.mux.Handle(pattern, a.handle(func(w http.ResponseWriter, r *http.Request) error {
		next, ok := byMethod[r.Method]
		if !ok {
			w.Header().Set("Allow", allowed)
			return errMethodNotAllowed
		}
		return next(w, r)
	}))
}

// handle turns the error a handler returns into a response. A cause the caller must
// not see is logged and reaches the caller only as internal_error.
func (a *API) handle(next handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		err := next(w, r)
		if err == nil {
			return
		}
		visible := visibleError(r.Context(), err)
		if visible == errInternal {
			a.logger.ErrorContext(r.Context(), "request failed", "method", r.Method, "path", r.URL.Path, "error", err)
		}
		writeError(w, visible)
	})
}

// visibleError returns what the caller gets to see of an error from a handler. ctx
// is the request's context, which ends early when the caller leaves.
func visibleError(ctx context.Context, err error) *apiError {
	if visible, ok := errors.AsType[*apiError](err); ok {
		return visible
	}
	if ctx.Err() != nil {
		return errCallerDisconnected
	}
	return errInternal
}

func (a *API) health(w http.ResponseWriter, _ *http.Request) error {
	writeJSON(w, http.StatusOK, map[string]string{"status": "ok"})
	return nil
}

func notFound(http.ResponseWriter, *http.Request) error {
	return errNotFound
}
