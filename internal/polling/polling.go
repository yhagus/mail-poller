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
	"github.com/yhagus/mail-poller/internal/provider"
)

// The limits of a Poll, and what it uses unless told otherwise.
const (
	DefaultTimeout  = 60 * time.Second
	MaxTimeout      = 120 * time.Second
	DefaultInterval = 3 * time.Second
	MinInterval     = 1 * time.Second
	MaxInterval     = MaxTimeout
)

// checkLimit is how long one check may take from signing in to reading the Message. The
// last check of a Poll starts when its timeout ends, so a Poll can take this much longer
// than its timeout, and at most 150 seconds. The read timeout of a reverse proxy in front
// of the service has to be longer than that.
const checkLimit = 30 * time.Second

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

// Mailboxes signs in to Mailboxes.
type Mailboxes interface {
	// Connect signs in to the Mailbox with this ID. The caller must Close the session.
	Connect(ctx context.Context, mailboxID string) (provider.Session, error)
}

// Poller takes Bookmarks and Polls. It is safe for concurrent use.
//
// Its methods return the errors of package provider and those of Mailboxes as they are,
// and the error of a ctx that ended first.
type Poller struct {
	mailboxes Mailboxes
	bookmarks bookmarkSealer
	now       func() time.Time
	after     func(time.Duration) <-chan time.Time
}

// New returns a Poller. Bookmarks stay valid for as long as encryptionKey is the same.
// now and after are the clock it waits by, as time.Now and time.After are.
func New(mailboxes Mailboxes, encryptionKey config.Secret, now func() time.Time, after func(time.Duration) <-chan time.Time) (*Poller, error) {
	bookmarks, err := newBookmarkSealer(encryptionKey)
	if err != nil {
		return nil, err
	}
	return &Poller{mailboxes: mailboxes, bookmarks: bookmarks, now: now, after: after}, nil
}

// TakeBookmark returns a Bookmark for the current position in a folder of the Mailbox
// with this ID.
func (p *Poller) TakeBookmark(ctx context.Context, mailboxID, folder string) (string, error) {
	limited, cancel := clock.WithTimeout(ctx, checkLimit, p.after)
	defer cancel()
	position, err := p.currentPosition(limited, mailboxID, folder)
	switch {
	case err == nil:
		return p.bookmarks.seal(mailboxID, folder, position), nil
	case ctx.Err() == nil && limited.Err() != nil:
		return "", provider.ErrUnreachable
	}
	return "", err
}

func (p *Poller) currentPosition(ctx context.Context, mailboxID, folder string) (provider.Position, error) {
	session, err := p.mailboxes.Connect(ctx, mailboxID)
	if err != nil {
		return provider.Position{}, err
	}
	defer session.Close()
	return session.Position(ctx, folder)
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
// It returns ErrBookmarkInvalid, and a *TimeoutError when nothing matched in time.
func (p *Poller) Poll(ctx context.Context, mailboxID string, req Request) (provider.Message, error) {
	folder, position, err := p.bookmarks.open(mailboxID, req.Bookmark)
	if err != nil {
		return provider.Message{}, err
	}
	run := &run{mailboxes: p.mailboxes, mailboxID: mailboxID, folder: folder, position: position, filter: req.Filter}
	defer run.disconnect()

	deadline := p.now().Add(req.Timeout)
	limited, cancel := clock.WithTimeout(ctx, req.Timeout+checkLimit, p.after)
	defer cancel()
	for {
		isLast := !p.now().Before(deadline)
		found, err := run.check(limited)
		switch {
		case found != nil:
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

// run is the state of one Poll. It has at most one session at a time.
type run struct {
	mailboxes Mailboxes
	mailboxID string
	folder    string
	filter    Filter

	session  provider.Session  // Nil while there is no connection.
	position provider.Position // Every Message up to here has been looked at.
	rejected int
}

// check looks at the Messages that no earlier check has seen, and returns the first that
// matches, or nil.
//
// A connection that breaks says little about the server, least of all when nobody has
// used it since the last check. So this replaces it once before it gives up.
func (r *run) check(ctx context.Context) (*provider.Message, error) {
	if err := r.connect(ctx); err != nil {
		return nil, err
	}
	found, err := r.readNew(ctx)
	if !errors.Is(err, provider.ErrUnreachable) {
		return found, err
	}
	r.disconnect()
	if err := r.connect(ctx); err != nil {
		return nil, err
	}
	found, err = r.readNew(ctx)
	if err != nil {
		r.disconnect()
	}
	return found, err
}

// connect signs in unless the last check left a connection.
func (r *run) connect(ctx context.Context) error {
	if r.session != nil {
		return nil
	}
	session, err := r.mailboxes.Connect(ctx, r.mailboxID)
	if err != nil {
		return err
	}
	r.session = session
	return nil
}

func (r *run) readNew(ctx context.Context) (*provider.Message, error) {
	headers, err := r.session.HeadersAfter(ctx, r.folder, r.position)
	if err != nil {
		return nil, err
	}
	for _, header := range headers {
		if !r.filter.matches(header) {
			r.rejected++
			r.position = header.Position
			continue
		}
		found, err := r.session.Message(ctx, r.folder, header.Position)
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

func (r *run) disconnect() {
	if r.session != nil {
		r.session.Close()
		r.session = nil
	}
}
