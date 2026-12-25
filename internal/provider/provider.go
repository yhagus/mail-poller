// Package provider defines what the service needs from a Provider, a way of reaching
// Mailboxes. Nothing here depends on the protocol a Provider speaks.
package provider

import (
	"context"
	"errors"
	"fmt"

	"github.com/yhagus/mail-poller/internal/config"
)

// Why a Mailbox couldn't be reached. A Provider returns these errors without the mail
// server's own words, which can quote what was sent to it.
var (
	// ErrUnreachable is a network problem, or a server that doesn't speak the protocol
	// or can't take a login now. Trying again later can succeed.
	ErrUnreachable = errors.New("the mail server can't be reached")
	// ErrLoginInterrupted means the connection succeeded but sign-in could not finish.
	ErrLoginInterrupted = fmt.Errorf("login interrupted: %w", ErrUnreachable)
	// ErrCertificate means that the server's certificate isn't valid for its host.
	ErrCertificate = errors.New("the mail server's certificate isn't valid")
	// ErrLoginRejected means that the server refused the credentials. Trying them again
	// can lock the account.
	ErrLoginRejected = errors.New("the mail server rejected the login")
)

// Why a Mailbox couldn't be read, although it was reached.
var (
	// ErrFolderNotFound means that there is no such folder, or that it can't be opened.
	ErrFolderNotFound = errors.New("the folder doesn't exist")
	// ErrPositionInvalid means that a Position doesn't belong to the folder any more,
	// for example because the folder was deleted and created again.
	ErrPositionInvalid = errors.New("the position is no longer valid in the folder")
	// ErrMessageNotFound means that a Message has been moved or deleted.
	ErrMessageNotFound = errors.New("the Message is no longer in the folder")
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
	// Connect reaches the mail server and checks its certificate, but sends no
	// credentials yet. The caller must call Login or Close on the connection.
	//
	// It gives up when ctx ends, and after a time limit of its own. It returns
	// ErrUnreachable, ErrCertificate, or the error of a ctx that ended first.
	Connect(ctx context.Context, settings Settings) (Connection, error)
}

// Connection is a connection to a mail server that isn't signed in yet.
type Connection interface {
	// Login signs in once and never retries. The caller must Close the session. When
	// Login fails, it closes the connection itself.
	//
	// It gives up when ctx ends, and after a time limit of its own. Giving up doesn't
	// take the credentials back: the server can still reject them, and nobody learns
	// of it. It returns ErrUnreachable, ErrLoginRejected, or the error of a ctx that
	// ended first.
	Login(ctx context.Context) (Session, error)
	// Close ends the connection without signing in.
	Close()
}

// Session is a signed-in connection to one Mailbox, for one caller at a time. Nothing
// it does changes the Mailbox.
//
// Every method that takes a ctx gives up when it ends, and after a time limit of its
// own. Each can return ErrUnreachable or the error of a ctx that ended first. The
// session is of no use after either, except to Close it.
type Session interface {
	// Folders returns the folders that can be opened: the Inbox first, then the others by
	// name, with each folder before the ones in it.
	Folders(ctx context.Context) ([]Folder, error)
	// Position returns the position that every Message now in folder is at or before,
	// and every later one is after. It returns ErrFolderNotFound.
	Position(ctx context.Context, folder string) (Position, error)
	// HeadersAfter returns the headers of the Messages in folder after position, oldest
	// first. It returns ErrFolderNotFound and ErrPositionInvalid.
	HeadersAfter(ctx context.Context, folder string, position Position) ([]Header, error)
	// Page returns the headers of the newest Messages in folder, at most limit. With before,
	// it returns the newest ones that arrived before that position, whether or not there is
	// still a Message at it. It returns ErrFolderNotFound and ErrPositionInvalid.
	Page(ctx context.Context, folder string, before *Position, limit int) (Page, error)
	// Message returns the Message at position in folder, decoded as far as possible. It
	// returns ErrFolderNotFound, ErrPositionInvalid and ErrMessageNotFound.
	Message(ctx context.Context, folder string, position Position) (Message, error)
	// Close ends the connection.
	Close()
}
