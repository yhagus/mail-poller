package api

import (
	"context"
	"crypto/sha256"
	"crypto/subtle"
	"errors"
	"net/http"
	"time"

	"github.com/yhagus/mail-poller/internal/store"
)

const (
	// Client secrets are too long to guess. The limit is there to slow down whoever
	// tries, and is short because the test suites of a whole team can share an address
	// with one that has an old secret.
	maxFailedClientRequests   = 20
	failedClientRequestWindow = time.Minute

	// lastUsedPrecision is how old a saved time of last use gets before a request
	// replaces it, so that a busy test suite doesn't write one for every request.
	lastUsedPrecision = time.Minute
)

// noSecretHash stands in for the hash of a Client that doesn't exist. No secret has it.
var noSecretHash = make([]byte, sha256.Size)

// clientAction wraps an endpoint for Clients, whose use the Activity log records. It
// runs next only for a request with the credentials of a Client that isn't revoked. A
// request with other credentials is refused, and recorded too.
func (a *API) clientAction(action string, next func(http.ResponseWriter, *http.Request, store.Client) error) handler {
	return a.record(actorClient, action, func(w http.ResponseWriter, r *http.Request) error {
		c, err := a.authenticateClient(r)
		if err != nil {
			return err
		}
		return next(w, r, c)
	})
}

// clientMailboxAction is clientAction for an endpoint on one Mailbox, which it finds by
// the name in the path. A Mailbox that the Client can't use gets the same error as one
// that doesn't exist. Only the Activity log tells them apart, by naming the first.
func (a *API) clientMailboxAction(action string, next func(http.ResponseWriter, *http.Request, store.Client, store.Mailbox) error) handler {
	return a.clientAction(action, func(w http.ResponseWriter, r *http.Request, c store.Client) error {
		m, err := a.store.MailboxByName(r.Context(), r.PathValue("name"))
		if err != nil {
			return mailboxError(err)
		}
		activityOf(r).setMailbox(m.Name)
		// c.Mailboxes has names, and those can have moved to other Mailboxes since.
		usable, err := a.store.ClientCanUse(r.Context(), c.ID, m.ID)
		if err != nil {
			return err
		}
		if !usable {
			return errMailboxNotFound
		}
		return next(w, r, c, m)
	})
}

// authenticateClient returns the Client whose credentials the request carries. The
// caller gets the same error whether they are missing, wrong or revoked. Only the
// Activity log tells whose they are, and only when a Client has that client ID: an
// unknown one can be a secret in the wrong field.
//
// Wrong and revoked credentials count as failures of the source address. A request
// without any guesses nothing, so it doesn't count.
func (a *API) authenticateClient(r *http.Request) (store.Client, error) {
	clientID, secret, ok := r.BasicAuth()
	if !ok {
		return store.Client{}, errClientUnauthorized
	}
	c, err := a.store.Client(r.Context(), clientID)
	switch {
	case err == nil:
		activityOf(r).setClient(c.ID, c.Name)
	case errors.Is(err, store.ErrNotFound):
		c.SecretHash = noSecretHash
	default:
		return store.Client{}, err
	}

	// The limiter runs one check at a time for all callers, so the check only compares:
	// waiting for the store in it would make parallel test workers queue. An unknown
	// client ID is compared too, so that it takes as long as a wrong secret.
	secretHash := hashSecret(secret)
	accepted, wait := a.clientLimiter.Try(a.sourceAddr(r), func() bool {
		correct := subtle.ConstantTimeCompare(secretHash, c.SecretHash) == 1
		return correct && c.RevokedAt.IsZero()
	})
	if wait > 0 {
		return store.Client{}, rateLimited(wait)
	}
	if !accepted {
		return store.Client{}, errClientUnauthorized
	}
	a.saveLastUse(r.Context(), c)
	return c, nil
}

// saveLastUse saves that c is used now, unless the saved time is recent enough. A
// failure goes to the console only, because it is no reason to refuse the request.
func (a *API) saveLastUse(ctx context.Context, c store.Client) {
	now := store.Timestamp(a.now())
	if now.Sub(c.LastUsedAt) < lastUsedPrecision {
		return
	}
	ctx = context.WithoutCancel(ctx)
	if err := a.store.SetClientLastUsed(ctx, c.ID, now); err != nil {
		a.logger.ErrorContext(ctx, "last use of a Client not saved", "client", c.ID, "error", err)
	}
}

// clientMailbox is a Mailbox as the Clients that can use it see it.
type clientMailbox struct {
	Name string `json:"name"`
}

func (a *API) listClientMailboxes(w http.ResponseWriter, _ *http.Request, c store.Client) error {
	list := struct {
		Mailboxes []clientMailbox `json:"mailboxes"`
	}{Mailboxes: []clientMailbox{}}
	for _, name := range c.Mailboxes {
		list.Mailboxes = append(list.Mailboxes, clientMailbox{Name: name})
	}
	writeJSON(w, http.StatusOK, list)
	return nil
}
