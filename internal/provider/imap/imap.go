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

	"github.com/yhagus/mail-poller/internal/provider"
)

// connectTimeout limits everything from the host name lookup to the login's answer.
const connectTimeout = 30 * time.Second

// Provider reaches Mailboxes over IMAP.
type Provider struct {
	authorities *x509.CertPool
	after       func(time.Duration) <-chan time.Time
}

var _ provider.Provider = (*Provider)(nil)

// New returns a Provider that accepts only certificates signed by authorities. after is
// the clock behind its time limits, as time.After is.
func New(authorities *x509.CertPool, after func(time.Duration) <-chan time.Time) *Provider {
	return &Provider{authorities: authorities, after: after}
}

// Connect implements provider.Provider.
func (p *Provider) Connect(ctx context.Context, settings provider.Settings) (provider.Session, error) {
	limited, cancel := p.withTimeout(ctx, connectTimeout)
	defer cancel()

	client, err := p.signIn(limited, settings)
	switch {
	case err == nil:
		return &session{client: client}, nil
	case errors.Is(err, provider.ErrLoginRejected):
		return nil, err // Also when the caller has left, so that it isn't tried again.
	case ctx.Err() != nil:
		return nil, ctx.Err()
	}
	return nil, err
}

// withTimeout is context.WithTimeout on the Provider's clock.
func (p *Provider) withTimeout(ctx context.Context, limit time.Duration) (context.Context, context.CancelFunc) {
	ctx, cancel := context.WithCancel(ctx)
	expired := p.after(limit)
	go func() {
		select {
		case <-expired:
			cancel()
		case <-ctx.Done():
		}
	}()
	return ctx, cancel
}

// signIn returns a signed-in client, or one of the errors of package provider.
func (p *Provider) signIn(ctx context.Context, settings provider.Settings) (*imapclient.Client, error) {
	tlsConfig := &tls.Config{RootCAs: p.authorities, ServerName: settings.Host}
	conn, err := dial(ctx, settings, tlsConfig)
	if err != nil {
		return nil, connectionFailure(err)
	}
	return await(ctx, conn, func() (*imapclient.Client, error) {
		client, err := startClient(conn, settings.TLSMode, tlsConfig)
		if err != nil {
			conn.Close()
			return nil, connectionFailure(err)
		}
		if err := client.Login(settings.Username, string(settings.Password)).Wait(); err != nil {
			client.Close()
			return nil, loginFailure(err)
		}
		return client, nil
	})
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

// startClient waits for the server's greeting, and for TLS when conn is still plain.
func startClient(conn net.Conn, mode provider.TLSMode, tlsConfig *tls.Config) (*imapclient.Client, error) {
	if mode == provider.ImplicitTLS {
		client := imapclient.New(conn, nil)
		return client, client.WaitGreeting()
	}
	return imapclient.NewStartTLS(conn, &imapclient.Options{TLSConfig: tlsConfig})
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

// connectionFailure sorts an error from before the login. The error itself is dropped,
// because it can hold the server's words.
func connectionFailure(err error) error {
	if _, ok := errors.AsType[*tls.CertificateVerificationError](err); ok {
		return provider.ErrCertificate
	}
	return provider.ErrUnreachable
}

// loginFailure sorts an error from the login, and drops it like connectionFailure. Any
// refusal counts as rejected credentials, because older servers give no reason, unless
// the server says that the problem is its own.
func loginFailure(err error) error {
	refusal, ok := errors.AsType[*goimap.Error](err)
	if !ok {
		return provider.ErrUnreachable
	}
	switch refusal.Code {
	case goimap.ResponseCodeUnavailable, goimap.ResponseCodeInUse, goimap.ResponseCodeLimit, goimap.ResponseCodeServerBug:
		return provider.ErrUnreachable
	}
	return provider.ErrLoginRejected
}

// session implements provider.Session.
type session struct {
	client *imapclient.Client
}

// Close implements provider.Session. The client's error is dropped: there is nothing
// left to do about it, and it can hold the server's words.
func (s *session) Close() {
	_ = s.client.Close()
}
