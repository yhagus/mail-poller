// Package polling waits for Messages. It knows Bookmarks, filters and timeouts, but
// neither how a Mailbox is reached nor who asks.
package polling

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/yhagus/mail-poller/internal/clock"
	"github.com/yhagus/mail-poller/internal/config"
	"github.com/yhagus/mail-poller/internal/mailbox"
	"github.com/yhagus/mail-poller/internal/provider"
	"github.com/yhagus/mail-poller/internal/store"
)

// The limits of a Poll, and what it uses unless told otherwise.
const (
	DefaultTimeout  = 60 * time.Second
	MaxTimeout      = 120 * time.Second
	DefaultInterval = 3 * time.Second
	MinInterval     = 1 * time.Second
	MaxInterval     = MaxTimeout
)

// ErrBookmarkInvalid means that a new Bookmark has to be taken: this one was changed, is
// for another Mailbox, or is from before its folder was replaced.
var ErrBookmarkInvalid = errors.New("the Bookmark is not valid")

// TimeoutError means that no Message matched in time, although the Mailbox could be read.
type TimeoutError struct {
	// RejectedMessages counts the Messages after the Bookmark that didn't match.
	RejectedMessages int
}

func (e *TimeoutError) Error() string {
	return fmt.Sprintf("no Message matched in time, and %d didn't match", e.RejectedMessages)
}

// Poller takes Bookmarks and Polls. It is safe for concurrent use.
//
// Its methods return the errors of package provider and of mailbox.Registry as they
// are, and the error of a ctx that ended first.
type Poller struct {
	mailboxes *mailbox.Registry
	bookmarks bookmarkSealer
	now       func() time.Time
	after     clock.After
}

// New returns a Poller. Bookmarks stay valid for as long as encryptionKey is the same.
// now and after are the clock it waits by.
func New(mailboxes *mailbox.Registry, encryptionKey config.Secret, now func() time.Time, after clock.After) (*Poller, error) {
	bookmarks, err := newBookmarkSealer(encryptionKey)
	if err != nil {
		return nil, err
	}
	return &Poller{mailboxes: mailboxes, bookmarks: bookmarks, now: now, after: after}, nil
}

// TakeBookmark returns a Bookmark for the current position in a folder of the Mailbox
// with this ID.
func (p *Poller) TakeBookmark(ctx context.Context, mailboxID store.MailboxID, folder string) (string, error) {
	position, err := mailbox.WithinReadLimit(ctx, p.after, func(ctx context.Context) (provider.Position, error) {
		session, err := p.mailboxes.SignIn(ctx, mailboxID)
		if err != nil {
			return provider.Position{}, err
		}
		defer session.Close()
		return session.Position(ctx, folder)
	})
	if err != nil {
		return "", err
	}
	return p.bookmarks.seal(mailboxID, folder, position), nil
}

// Filter selects Messages. A field that is empty matches every Message.
type Filter struct {
	Recipient string // An address, in any case.
	Sender    string // An address, in any case.
	Subject   string // Part of the subject, in any case.
}

func (f Filter) matches(header provider.Header) bool {
	return (f.Recipient == "" || isRecipient(f.Recipient, header)) &&
		(f.Sender == "" || header.Sender != nil && strings.EqualFold(header.Sender.Address, f.Sender)) &&
		strings.Contains(strings.ToLower(header.Subject), strings.ToLower(f.Subject))
}

func isRecipient(address string, header provider.Header) bool {
	for _, recipient := range header.Recipients {
		if strings.EqualFold(recipient.Address, address) {
			return true
		}
	}
	for _, delivered := range header.DeliveredTo {
		if strings.EqualFold(delivered, address) {
			return true
		}
	}
	return false
}

// Request is what a Poll waits for, and for how long.
type Request struct {
	Bookmark string
	Filter   Filter
	Timeout  time.Duration // With 0 the Poll checks once.
	Interval time.Duration // Between two checks.
}

// Poll waits for a matching Message newer than the Bookmark in the Mailbox with this ID,
// and returns the oldest one. It checks at once, after every interval, and when the
// timeout ends. A check that can't reach the mail server doesn't end the Poll unless it
// is the last one.
//
// The last check starts when the timeout ends, so a Poll can take mailbox.ReadLimit
// longer than its timeout, and at most 150 seconds. The read timeout of a reverse proxy in
// front of the service has to be longer than that.
//
// It returns ErrBookmarkInvalid, and a *TimeoutError when nothing matched in time.
func (p *Poller) Poll(ctx context.Context, mailboxID store.MailboxID, req Request) (provider.Message, error) {
	folder, position, err := p.bookmarks.open(mailboxID, req.Bookmark)
	if err != nil {
		return provider.Message{}, err
	}
	run := &run{session: p.mailboxes.Session(mailboxID), folder: folder, position: position, filter: req.Filter}
	defer run.session.Close()

	deadline := p.now().Add(req.Timeout)
	limited, cancel := clock.WithTimeout(ctx, req.Timeout+mailbox.ReadLimit, p.after)
	defer cancel()
	for {
		isLast := !p.now().Before(deadline)
		found, err := run.check(limited)
		switch {
		case err == nil && found != nil:
			return *found, nil
		case ctx.Err() != nil:
			return provider.Message{}, ctx.Err()
		case limited.Err() != nil:
			return provider.Message{}, provider.ErrUnreachable
		case errors.Is(err, provider.ErrPositionInvalid):
			return provider.Message{}, ErrBookmarkInvalid
		case err != nil && (isLast || !errors.Is(err, provider.ErrUnreachable)):
			return provider.Message{}, err
		case isLast:
			return provider.Message{}, &TimeoutError{RejectedMessages: run.rejected}
		}
		if err := p.wait(ctx, min(req.Interval, deadline.Sub(p.now()))); err != nil {
			return provider.Message{}, err
		}
	}
}

// wait returns after d, or with the error of ctx when that ends first.
func (p *Poller) wait(ctx context.Context, d time.Duration) error {
	if d <= 0 {
		return nil
	}
	select {
	case <-p.after(d):
		return nil
	case <-ctx.Done():
		return ctx.Err()
	}
}

// run is the state of one Poll.
type run struct {
	session *mailbox.Session
	folder  string
	filter  Filter

	position provider.Position // Every Message up to here has been looked at.
	rejected int
}

// check looks at the Messages that no earlier check has seen, and returns the first that
// matches, or nil.
func (r *run) check(ctx context.Context) (found *provider.Message, err error) {
	err = r.session.Read(ctx, func(session provider.Session) (err error) {
		found, err = r.readNew(ctx, session)
		return err
	})
	return found, err
}

func (r *run) readNew(ctx context.Context, session provider.Session) (*provider.Message, error) {
	headers, err := session.HeadersAfter(ctx, r.folder, r.position)
	if err != nil {
		return nil, err
	}
	for _, header := range headers {
		if !r.filter.matches(header) {
			r.rejected++
			r.position = header.Position
			continue
		}
		found, err := session.Message(ctx, r.folder, header.Position)
		if err == nil {
			return &found, nil
		}
		if !errors.Is(err, provider.ErrMessageNotFound) {
			return nil, err
		}
		r.position = header.Position // It was removed after its header was read.
	}
	return nil, nil
}
