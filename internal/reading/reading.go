// Package reading shows what is in a Mailbox now. It reads everything from the mail server
// when it is asked for, and stores nothing.
package reading

import (
	"context"
	"errors"
	"time"

	"github.com/yhagus/mail-poller/internal/clock"
	"github.com/yhagus/mail-poller/internal/provider"
)

// readLimit is how long one method may take, from signing in to the last byte.
const readLimit = 30 * time.Second

// Mailboxes signs in to Mailboxes.
type Mailboxes interface {
	// Connect signs in to the Mailbox with this ID. The caller must Close the session.
	Connect(ctx context.Context, mailboxID string) (provider.Session, error)
}

// Reader reads Mailboxes. It is safe for concurrent use.
//
// Its methods return the errors of package provider and those of Mailboxes as they are,
// and the error of a ctx that ended first.
type Reader struct {
	mailboxes Mailboxes
	after     func(time.Duration) <-chan time.Time
}

// New returns a Reader. after is the clock behind its time limit, as time.After is.
func New(mailboxes Mailboxes, after func(time.Duration) <-chan time.Time) *Reader {
	return &Reader{mailboxes: mailboxes, after: after}
}

// Folders returns the folders of the Mailbox with this ID that can be opened, in the order
// of provider.Session.
func (r *Reader) Folders(ctx context.Context, mailboxID string) ([]provider.Folder, error) {
	return read(ctx, r, mailboxID, func(ctx context.Context, session provider.Session) ([]provider.Folder, error) {
		return session.Folders(ctx)
	})
}

// Messages returns a page of the Messages in a folder of the Mailbox with this ID, as
// provider.Session does.
func (r *Reader) Messages(ctx context.Context, mailboxID, folder string, before *provider.Position, limit int) (provider.Page, error) {
	return read(ctx, r, mailboxID, func(ctx context.Context, session provider.Session) (provider.Page, error) {
		return session.Page(ctx, folder, before, limit)
	})
}

// Message returns the Message at position in a folder of the Mailbox with this ID.
func (r *Reader) Message(ctx context.Context, mailboxID, folder string, position provider.Position) (provider.Message, error) {
	return read(ctx, r, mailboxID, func(ctx context.Context, session provider.Session) (provider.Message, error) {
		return session.Message(ctx, folder, position)
	})
}

// read returns what step reads from the Mailbox with this ID, within readLimit.
//
// When step can't read, that says little about the server: the connection can also be of
// no use because somebody changed the folder just then. So it tries once more on another
// one. It doesn't sign in again when signing in is what failed.
func read[T any](ctx context.Context, r *Reader, mailboxID string, step func(context.Context, provider.Session) (T, error)) (T, error) {
	limited, cancel := clock.WithTimeout(ctx, readLimit, r.after)
	defer cancel()
	try := func() (value T, connected bool, err error) {
		session, err := r.mailboxes.Connect(limited, mailboxID)
		if err != nil {
			return value, false, err
		}
		defer session.Close()
		value, err = step(limited, session)
		return value, true, err
	}

	value, connected, err := try()
	if connected && errors.Is(err, provider.ErrUnreachable) {
		value, _, err = try()
	}
	if err != nil && ctx.Err() == nil && limited.Err() != nil {
		err = provider.ErrUnreachable
	}
	return value, err
}
