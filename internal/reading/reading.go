// Package reading shows what is in a Mailbox now. It reads everything from the mail server
// when it is asked for, and stores nothing.
package reading

import (
	"context"

	"github.com/yhagus/mail-poller/internal/clock"
	"github.com/yhagus/mail-poller/internal/mailbox"
	"github.com/yhagus/mail-poller/internal/provider"
	"github.com/yhagus/mail-poller/internal/store"
)

// Reader reads Mailboxes. It is safe for concurrent use.
//
// Its methods return the errors of package provider and of mailbox.Registry as they
// are, and the error of a ctx that ended first.
type Reader struct {
	mailboxes *mailbox.Registry
	after     clock.After
}

// New returns a Reader. after is the clock behind its time limit.
func New(mailboxes *mailbox.Registry, after clock.After) *Reader {
	return &Reader{mailboxes: mailboxes, after: after}
}

// Folders returns the folders of the Mailbox with this ID that can be opened, in the order
// of provider.Session.
func (r *Reader) Folders(ctx context.Context, mailboxID store.MailboxID) ([]provider.Folder, error) {
	return read(ctx, r, mailboxID, func(ctx context.Context, session provider.Session) ([]provider.Folder, error) {
		return session.Folders(ctx)
	})
}

// Messages returns a page of the Messages in a folder of the Mailbox with this ID, as
// provider.Session does.
func (r *Reader) Messages(ctx context.Context, mailboxID store.MailboxID, folder string, before *provider.Position, limit int) (provider.Page, error) {
	return read(ctx, r, mailboxID, func(ctx context.Context, session provider.Session) (provider.Page, error) {
		return session.Page(ctx, folder, before, limit)
	})
}

// Message returns the Message at position in a folder of the Mailbox with this ID.
func (r *Reader) Message(ctx context.Context, mailboxID store.MailboxID, folder string, position provider.Position) (provider.Message, error) {
	return read(ctx, r, mailboxID, func(ctx context.Context, session provider.Session) (provider.Message, error) {
		return session.Message(ctx, folder, position)
	})
}

// read returns what step reads from the Mailbox with this ID, within mailbox.ReadLimit.
func read[T any](ctx context.Context, r *Reader, mailboxID store.MailboxID, step func(context.Context, provider.Session) (T, error)) (T, error) {
	return mailbox.WithinReadLimit(ctx, r.after, func(ctx context.Context) (value T, err error) {
		session := r.mailboxes.Session(mailboxID)
		defer session.Close()
		err = session.Read(ctx, func(connected provider.Session) (err error) {
			value, err = step(ctx, connected)
			return err
		})
		return value, err
	})
}
