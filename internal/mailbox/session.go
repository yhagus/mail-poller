package mailbox

import (
	"context"
	"errors"
	"time"

	"github.com/yhagus/mail-poller/internal/clock"
	"github.com/yhagus/mail-poller/internal/provider"
	"github.com/yhagus/mail-poller/internal/store"
)

// ReadLimit is how long reading a Mailbox may take, from signing in to the last byte.
const ReadLimit = 30 * time.Second

// WithinReadLimit returns what read reads from a Mailbox. When ReadLimit runs out first,
// on the clock behind after, it ends the context of read and returns
// provider.ErrUnreachable.
func WithinReadLimit[T any](ctx context.Context, after clock.After, read func(context.Context) (T, error)) (T, error) {
	limited, cancel := clock.WithTimeout(ctx, ReadLimit, after)
	defer cancel()
	value, err := read(limited)
	if err != nil && ctx.Err() == nil && limited.Err() != nil {
		err = provider.ErrUnreachable
	}
	return value, err
}

// Session reads one Mailbox, for one caller at a time. It signs in when it has to, and
// keeps the connection until it breaks.
type Session struct {
	registry  *Registry
	mailboxID store.MailboxID
	connected provider.Session // Nil while there is no connection.
}

// Session returns a Session for the Mailbox with this ID. The caller must Close it.
func (r *Registry) Session(id store.MailboxID) *Session {
	return &Session{registry: r, mailboxID: id}
}

// Read runs step, and returns its error or one of SignIn.
//
// When step can't reach the mail server, that says little about the server: the
// connection can have been idle for too long, or somebody changed the folder just then.
// So it runs step once more on a new connection. It doesn't sign in again when signing in
// is what failed.
func (s *Session) Read(ctx context.Context, step func(provider.Session) error) error {
	if err := s.connect(ctx); err != nil {
		return err
	}
	err := step(s.connected)
	if !errors.Is(err, provider.ErrUnreachable) {
		return err
	}
	s.Close()
	if err := s.connect(ctx); err != nil {
		return err
	}
	if err := step(s.connected); err != nil {
		s.Close()
		return err
	}
	return nil
}

func (s *Session) connect(ctx context.Context) error {
	if s.connected != nil {
		return nil
	}
	connected, err := s.registry.SignIn(ctx, s.mailboxID)
	if err != nil {
		return err
	}
	s.connected = connected
	return nil
}

// Close ends the connection, if there is one. The next Read makes a new one.
func (s *Session) Close() {
	if s.connected != nil {
		s.connected.Close()
		s.connected = nil
	}
}
