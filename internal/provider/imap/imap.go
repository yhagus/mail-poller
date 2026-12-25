// Package imap reaches Mailboxes over IMAP with TLS.
package imap

import (
	"context"
	"crypto/tls"
	"crypto/x509"
	"errors"
	"net"
	"strconv"
	"time"

	goimap "github.com/emersion/go-imap/v2"
	"github.com/emersion/go-imap/v2/imapclient"

	"github.com/yhagus/mail-poller/internal/clock"
	"github.com/yhagus/mail-poller/internal/config"
	"github.com/yhagus/mail-poller/internal/provider"
)

// How long the mail server gets for each step.
const (
	// connectTimeout covers everything from the host name lookup to the greeting.
	connectTimeout = 30 * time.Second
	loginTimeout   = 30 * time.Second
	// openTimeout is short, because opening the folder is the first thing done with a
	// connection that has been idle, and so the step that finds out that it is dead.
	openTimeout = 15 * time.Second
	readTimeout = 30 * time.Second
)

// Provider reaches Mailboxes over IMAP.
type Provider struct {
	authorities *x509.CertPool
	after       clock.After
}

var _ provider.Provider = (*Provider)(nil)

// New returns a Provider that accepts only certificates signed by authorities. after is
// the clock behind its time limits.
func New(authorities *x509.CertPool, after clock.After) *Provider {
	return &Provider{authorities: authorities, after: after}
}

// link is a connection with a client on top of it.
type link struct {
	conn   net.Conn
	client *imapclient.Client
	after  clock.After
}

// Connect implements provider.Provider.
func (p *Provider) Connect(ctx context.Context, settings provider.Settings) (provider.Connection, error) {
	limited, cancel := clock.WithTimeout(ctx, connectTimeout, p.after)
	defer cancel()

	opened, err := p.open(limited, settings)
	if err != nil {
		if ctx.Err() != nil {
			return nil, ctx.Err()
		}
		return nil, err
	}
	return &connection{link: opened, username: settings.Username, password: settings.Password}, nil
}

// open returns a link that has had the server's greeting and is encrypted.
func (p *Provider) open(ctx context.Context, settings provider.Settings) (link, error) {
	tlsConfig := &tls.Config{RootCAs: p.authorities, ServerName: settings.Host}
	conn, err := dial(ctx, settings, tlsConfig)
	if err != nil {
		return link{}, connectionFailure(err)
	}
	client, err := await(ctx, conn, func() (*imapclient.Client, error) {
		client, err := startClient(conn, settings.TLSMode, tlsConfig)
		if err != nil {
			conn.Close()
			return nil, connectionFailure(err)
		}
		return client, nil
	})
	if err != nil {
		return link{}, err
	}
	return link{conn: conn, client: client, after: p.after}, nil
}

// dial connects to the server. The connection is encrypted already with implicit TLS,
// and still plain with STARTTLS.
func dial(ctx context.Context, settings provider.Settings, tlsConfig *tls.Config) (net.Conn, error) {
	addr := net.JoinHostPort(settings.Host, strconv.Itoa(settings.Port))
	if settings.TLSMode == provider.ImplicitTLS {
		dialer := tls.Dialer{Config: tlsConfig}
		return dialer.DialContext(ctx, "tcp", addr)
	}
	var dialer net.Dialer
	return dialer.DialContext(ctx, "tcp", addr)
}

// startClient finishes TLS and capability discovery before allowing a login.
func startClient(conn net.Conn, mode provider.TLSMode, tlsConfig *tls.Config) (*imapclient.Client, error) {
	var client *imapclient.Client
	var err error
	if mode == provider.ImplicitTLS {
		client = imapclient.New(conn, nil)
		err = client.WaitGreeting()
	} else {
		client, err = imapclient.NewStartTLS(conn, &imapclient.Options{TLSConfig: tlsConfig})
	}
	if err != nil {
		return nil, err
	}
	// go-imap requests missing capabilities asynchronously. Some IMAP proxies
	// stop responding if LOGIN arrives while that request is still pending.
	if client.Caps() == nil {
		return nil, provider.ErrUnreachable
	}
	return client, nil
}

// await returns the result of step, which talks to the mail server over conn. When ctx
// ends first, it closes conn and returns ErrUnreachable at once.
//
// go-imap knows no contexts, so every call that waits for the server has to go through
// here. Closing conn normally ends step too. The exception is a STARTTLS reply that
// breaks off, after which go-imap waits forever: that leaves the goroutine behind, but
// not the caller. See https://github.com/emersion/go-imap/issues/789.
func await[T any](ctx context.Context, conn net.Conn, step func() (T, error)) (T, error) {
	type result struct {
		value T
		err   error
	}
	done := make(chan result, 1)
	go func() {
		value, err := step()
		done <- result{value, err}
	}()
	select {
	case res := <-done:
		return res.value, res.err
	case <-ctx.Done():
		conn.Close()
		var none T
		return none, provider.ErrUnreachable
	}
}

// within runs step, which uses l, and gives it no more time than limit. Its error is one
// of package provider, or that of a ctx that ended first.
func within[T any](ctx context.Context, l link, limit time.Duration, step func() (T, error)) (T, error) {
	limited, cancel := clock.WithTimeout(ctx, limit, l.after)
	defer cancel()
	value, err := await(limited, l.conn, step)
	if errors.Is(err, provider.ErrUnreachable) && ctx.Err() != nil {
		return value, ctx.Err()
	}
	return value, err
}

// connectionFailure sorts an error from before the login. The error itself is dropped,
// because it can hold the server's words.
func connectionFailure(err error) error {
	if _, ok := errors.AsType[*tls.CertificateVerificationError](err); ok {
		return provider.ErrCertificate
	}
	return provider.ErrUnreachable
}

// refused reports whether err is the server's answer to a command that it understood and
// turned down. A server that says that the problem is its own hasn't refused anything.
func refused(err error) bool {
	refusal, ok := errors.AsType[*goimap.Error](err)
	if !ok {
		return false
	}
	switch refusal.Code {
	case goimap.ResponseCodeUnavailable, goimap.ResponseCodeInUse, goimap.ResponseCodeLimit, goimap.ResponseCodeServerBug:
		return false
	}
	return true
}

// connection implements provider.Connection.
type connection struct {
	link
	username string
	password config.Secret
}

// Login implements provider.Connection. Any refusal counts as rejected credentials,
// because older servers give no reason.
func (c *connection) Login(ctx context.Context) (provider.Session, error) {
	session, err := within(ctx, c.link, loginTimeout, func() (provider.Session, error) {
		err := c.client.Login(c.username, string(c.password)).Wait()
		if err == nil {
			return &session{link: c.link}, nil
		}
		_ = c.client.Close()
		if refused(err) {
			return nil, provider.ErrLoginRejected
		}
		return nil, provider.ErrUnreachable
	})
	if errors.Is(err, provider.ErrUnreachable) {
		return nil, provider.ErrLoginInterrupted
	}
	return session, err
}

// Close implements provider.Connection. The error is dropped as in session.Close.
func (c *connection) Close() {
	_ = c.client.Close()
}
