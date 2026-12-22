// Package mailbox registers Mailboxes, keeps their passwords encrypted, and opens
// every connection that uses a saved one.
package mailbox

import (
	"context"
	"crypto/rand"
	"sync"
	"time"

	"github.com/yhagus/mail-poller/internal/config"
	"github.com/yhagus/mail-poller/internal/provider"
	"github.com/yhagus/mail-poller/internal/store"
)

// ProviderIMAP is the only Provider, as Mailboxes and the API name it.
const ProviderIMAP = "imap"

// Registry registers Mailboxes and signs in to them. It is safe for concurrent use.
// Reading and deleting them needs nothing from here: use the store.
type Registry struct {
	store     *store.Store
	provider  provider.Provider
	passwords passwordCipher
	now       func() time.Time

	// logins counts those that run, also the ones whose callers have left. They end when
	// running does.
	logins       sync.WaitGroup
	running      context.Context
	cutOffLogins context.CancelFunc

	mu sync.Mutex
	// turns has an entry for every Mailbox that has had to log in alone since startup.
	// They are few and small, so those of deleted Mailboxes stay.
	turns map[string]*turn
}

// NewRegistry returns a registry that keeps its Mailboxes in dataStore, reaches them
// through imap, and encrypts their passwords with encryptionKey, which must be 32 bytes.
// The caller must Close it before dataStore.
func NewRegistry(dataStore *store.Store, imap provider.Provider, encryptionKey config.Secret, now func() time.Time) (*Registry, error) {
	passwords, err := newPasswordCipher(encryptionKey)
	if err != nil {
		return nil, err
	}
	running, cutOffLogins := context.WithCancel(context.Background())
	return &Registry{
		store:        dataStore,
		provider:     imap,
		passwords:    passwords,
		now:          now,
		running:      running,
		cutOffLogins: cutOffLogins,
		turns:        make(map[string]*turn),
	}, nil
}

// Create registers a Mailbox, or returns store.ErrNameTaken. It doesn't connect.
func (r *Registry) Create(ctx context.Context, name string, settings provider.Settings) (store.Mailbox, error) {
	id := rand.Text()
	now := r.now().UTC().Truncate(time.Millisecond) // As the store keeps it.
	m := store.Mailbox{
		ID:                id,
		Name:              name,
		Provider:          ProviderIMAP,
		Host:              settings.Host,
		Port:              settings.Port,
		TLSMode:           string(settings.TLSMode),
		Username:          settings.Username,
		EncryptedPassword: r.passwords.encrypt(id, settings.Password),
		SettingsVersion:   1,
		LoginStatus:       store.LoginUnknown,
		CreatedAt:         now,
		UpdatedAt:         now,
	}
	if err := r.store.CreateMailbox(ctx, m); err != nil {
		return store.Mailbox{}, err
	}
	return m, nil
}

// Change holds the new values of an edit. A nil field stays as it is.
type Change struct {
	Name     *string
	Host     *string
	Port     *int
	TLSMode  *provider.TLSMode
	Username *string
	Password config.Secret
}

// Update edits the Mailbox with this ID and returns the result, or store.ErrNotFound
// or store.ErrNameTaken.
//
// A new password makes the login status unknown again. Without one, a rejected login
// stays rejected, whatever else changes.
func (r *Registry) Update(ctx context.Context, id string, change Change) (store.Mailbox, error) {
	var encryptedPassword []byte
	if change.Password != nil {
		encryptedPassword = r.passwords.encrypt(id, change.Password)
	}
	return r.store.UpdateMailbox(ctx, id, func(m *store.Mailbox) {
		before := *m
		setIfGiven(&m.Name, change.Name)
		setIfGiven(&m.Host, change.Host)
		setIfGiven(&m.Port, change.Port)
		setIfGiven(&m.TLSMode, (*string)(change.TLSMode))
		setIfGiven(&m.Username, change.Username)
		m.UpdatedAt = r.now().UTC().Truncate(time.Millisecond)

		switch {
		case encryptedPassword != nil:
			m.EncryptedPassword = encryptedPassword
			m.LoginStatus = store.LoginUnknown
			m.SettingsVersion++
		case m.Host != before.Host || m.Port != before.Port || m.TLSMode != before.TLSMode || m.Username != before.Username:
			if m.LoginStatus == store.LoginOK {
				m.LoginStatus = store.LoginUnknown
			}
			m.SettingsVersion++
		}
	})
}

func setIfGiven[T any](target, value *T) {
	if value != nil {
		*target = *value
	}
}

// TestSettings signs in with settings that aren't saved, and returns an error of
// package provider when that fails.
func (r *Registry) TestSettings(ctx context.Context, settings provider.Settings) error {
	connection, err := r.provider.Connect(ctx, settings)
	if err != nil {
		return err
	}
	session, err := connection.Login(ctx)
	if err != nil {
		return err
	}
	session.Close()
	return nil
}
