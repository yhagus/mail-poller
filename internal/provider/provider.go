// Package provider defines what the service needs from a Provider, a way of reaching
// Mailboxes. Nothing here depends on the protocol a Provider speaks.
package provider

import (
	"context"
	"errors"

	"github.com/yhagus/mail-poller/internal/config"
)

// Why a Mailbox couldn't be reached. A Provider returns these errors without the mail
// server's own words, which can quote what was sent to it.
var (
	// ErrUnreachable is a network problem, or a server that doesn't speak the protocol
	// or can't take a login now. Trying again later can succeed.
	ErrUnreachable = errors.New("the mail server can't be reached")
	// ErrCertificate means that the server's certificate isn't valid for its host.
	ErrCertificate = errors.New("the mail server's certificate isn't valid")
	// ErrLoginRejected means that the server refused the credentials. Trying them again
	// can lock the account.
	ErrLoginRejected = errors.New("the mail server rejected the login")
)

// TLSMode is how a connection to a mail server becomes encrypted. There is no mode
// without TLS.
type TLSMode string

const (
	// ImplicitTLS encrypts the connection from the start.
	ImplicitTLS TLSMode = "implicit"
	// STARTTLS upgrades a plain connection before anything secret is sent.
	STARTTLS TLSMode = "starttls"
)

// Settings are what it takes to sign in to a Mailbox.
type Settings struct {
	Host     string // A host name or an IP address.
	Port     int
	TLSMode  TLSMode
	Username string
	Password config.Secret
}

// Provider is a way of reaching Mailboxes. It is safe for concurrent use.
type Provider interface {
	// Connect signs in once and never retries. Succeeding verifies the settings. The
	// caller must Close the session.
	//
	// It gives up when ctx ends, and after a time limit of its own. It returns
	// ErrUnreachable, ErrCertificate, ErrLoginRejected, or the error of a ctx that
	// ended first.
	Connect(ctx context.Context, settings Settings) (Session, error)
}

// Session is a signed-in connection to one Mailbox, for one caller at a time. Nothing
// it does changes the Mailbox.
type Session interface {
	// Close ends the connection.
	Close()
}
