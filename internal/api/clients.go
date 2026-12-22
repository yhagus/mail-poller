package api

import (
	"crypto/rand"
	"errors"
	"fmt"
	"net/http"
	"slices"
	"time"

	"github.com/yhagus/mail-poller/internal/store"
)

// clientResponse describes a Client to the administrator. It has no client secret,
// and nothing that is derived from one.
type clientResponse struct {
	ClientID   string     `json:"clientId"`
	Name       string     `json:"name"`
	Mailboxes  []string   `json:"mailboxes"`
	LastUsedAt *time.Time `json:"lastUsedAt"`
	RevokedAt  *time.Time `json:"revokedAt"`
	CreatedAt  time.Time  `json:"createdAt"`
	UpdatedAt  time.Time  `json:"updatedAt"`
}

// issuedClientResponse also holds a new client secret. The service keeps only its
// hash, so this is the one time that anybody sees it.
type issuedClientResponse struct {
	clientResponse
	ClientSecret string `json:"clientSecret"`
}

func newClientResponse(c store.Client) clientResponse {
	res := clientResponse{
		ClientID:  c.ID,
		Name:      c.Name,
		Mailboxes: append([]string{}, c.Mailboxes...), // Never null.
		CreatedAt: c.CreatedAt,
		UpdatedAt: c.UpdatedAt,
	}
	if !c.LastUsedAt.IsZero() {
		res.LastUsedAt = &c.LastUsedAt
	}
	if !c.RevokedAt.IsZero() {
		res.RevokedAt = &c.RevokedAt
	}
	return res
}

// clientFields are the fields of a Client in a request. One that is absent or null
// is nil.
type clientFields struct {
	Name      *string  `json:"name"`
	Mailboxes []string `json:"mailboxes"`
}

// validateName reports a name that is there and invalid. Only the store can tell
// whether the Mailboxes exist.
func (f *clientFields) validateName() error {
	if f.Name != nil && !validName(*f.Name) {
		return invalidField("name", fmt.Sprintf(`"name" must have 1 to %d characters, without line breaks or `+
			`spaces at either end.`, maxNameLength))
	}
	return nil
}

// adminClientAction is adminAction for an endpoint on one Client, which it finds by
// the client ID in the path.
func (a *API) adminClientAction(action string, next func(http.ResponseWriter, *http.Request, store.Client) error) handler {
	return a.adminAction(action, func(w http.ResponseWriter, r *http.Request, _ session) error {
		c, err := a.store.Client(r.Context(), r.PathValue("clientId"))
		if err != nil {
			return clientError(err)
		}
		activityOf(r).setClient(c.ID, c.Name)
		return next(w, r, c)
	})
}

// clientError returns what the administrator sees of an error about a Client.
func clientError(err error) error {
	switch {
	case errors.Is(err, store.ErrNotFound):
		return errClientNotFound
	case errors.Is(err, store.ErrClientRevoked):
		return errClientRevoked
	case errors.Is(err, store.ErrUnknownMailbox):
		return invalidField("mailboxes", `"mailboxes" has the name of a Mailbox that doesn't exist.`)
	}
	return err
}

func (a *API) listClients(w http.ResponseWriter, r *http.Request, _ session) error {
	stored, err := a.store.Clients(r.Context())
	if err != nil {
		return err
	}
	list := struct {
		Clients []clientResponse `json:"clients"`
	}{Clients: []clientResponse{}}
	for _, c := range stored {
		list.Clients = append(list.Clients, newClientResponse(c))
	}
	writeJSON(w, http.StatusOK, list)
	return nil
}

func (a *API) createClient(w http.ResponseWriter, r *http.Request, _ session) error {
	var fields clientFields
	if err := readJSON(w, r, &fields); err != nil {
		return err
	}
	switch {
	case fields.Name == nil:
		return missingField("name")
	case fields.Mailboxes == nil:
		return missingField("mailboxes")
	}
	if err := fields.validateName(); err != nil {
		return err
	}
	now := a.storedNow()
	secret := newSecret()
	created := store.Client{
		ID:         rand.Text(),
		Name:       *fields.Name,
		SecretHash: hashSecret(secret),
		Mailboxes:  sortedUnique(fields.Mailboxes),
		CreatedAt:  now,
		UpdatedAt:  now,
	}
	if err := a.store.CreateClient(r.Context(), created); err != nil {
		return clientError(err)
	}
	activityOf(r).setClient(created.ID, created.Name)
	writeJSON(w, http.StatusCreated, issuedClientResponse{newClientResponse(created), secret})
	return nil
}

func (a *API) readClient(w http.ResponseWriter, _ *http.Request, c store.Client) error {
	writeJSON(w, http.StatusOK, newClientResponse(c))
	return nil
}

// updateClient edits a Client. The Activity log keeps the name it had before.
func (a *API) updateClient(w http.ResponseWriter, r *http.Request, c store.Client) error {
	var fields clientFields
	if err := readJSON(w, r, &fields); err != nil {
		return err
	}
	if err := fields.validateName(); err != nil {
		return err
	}
	updated, err := a.store.UpdateClient(r.Context(), c.ID, func(c *store.Client) {
		if fields.Name != nil {
			c.Name = *fields.Name
		}
		if fields.Mailboxes != nil {
			c.Mailboxes = sortedUnique(fields.Mailboxes)
		}
		c.UpdatedAt = a.storedNow()
	})
	if err != nil {
		return clientError(err)
	}
	writeJSON(w, http.StatusOK, newClientResponse(updated))
	return nil
}

// replaceClientSecret gives a Client a new secret. The one it had stops working.
func (a *API) replaceClientSecret(w http.ResponseWriter, r *http.Request, c store.Client) error {
	secret := newSecret()
	updated, err := a.store.UpdateClient(r.Context(), c.ID, func(c *store.Client) {
		c.SecretHash = hashSecret(secret)
		c.UpdatedAt = a.storedNow()
	})
	if err != nil {
		return clientError(err)
	}
	writeJSON(w, http.StatusOK, issuedClientResponse{newClientResponse(updated), secret})
	return nil
}

// revokeClient ends a Client's access for good. Doing it twice is not an error.
func (a *API) revokeClient(w http.ResponseWriter, r *http.Request, c store.Client) error {
	revoked, err := a.store.RevokeClient(r.Context(), c.ID, a.storedNow())
	if err != nil {
		return clientError(err)
	}
	writeJSON(w, http.StatusOK, newClientResponse(revoked))
	return nil
}

// storedNow returns the current time as the store keeps it.
func (a *API) storedNow() time.Time {
	return a.now().UTC().Truncate(time.Millisecond)
}

func sortedUnique(names []string) []string {
	return slices.Compact(slices.Sorted(slices.Values(names)))
}
