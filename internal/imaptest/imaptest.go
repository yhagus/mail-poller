// Package imaptest runs an in-memory IMAP server over TLS for tests. The service
// itself must never import it.
package imaptest

import (
	"crypto/tls"
	"errors"
	"fmt"
	"io"
	"net"
	"sync"

	"github.com/emersion/go-imap/v2/imapserver"
	"github.com/emersion/go-imap/v2/imapserver/imapmemserver"
)

// Host is where the server listens. Its certificate is valid for this address only, so
// connecting through another name, such as localhost, is a certificate problem.
const Host = "127.0.0.1"

// The only account, with invented credentials.
const (
	Username = "qa@example.test"
	Password = "invented-mail-password"
)

// Server is a running IMAP server with one account. It is safe for concurrent use.
type Server struct {
	// AuthorityPEM is the certificate authority behind the server's certificate. It is
	// new for every server.
	AuthorityPEM []byte
	// ImplicitTLSPort and STARTTLSPort reach the same account.
	ImplicitTLSPort int
	STARTTLSPort    int
	// Account holds the folders and Messages. It starts with an empty INBOX.
	Account *imapmemserver.User

	imap *imapserver.Server
	log  *serverLog
	// serving counts the goroutines that accept connections.
	serving sync.WaitGroup

	mu       sync.Mutex
	password string
	onLogin  func(password string) error
	logins   int
}

// Start runs a server on two free ports of Host. It writes its problems to output,
// which it no longer uses after Close. The caller must Close the server.
func Start(output io.Writer) (*Server, error) {
	authorityPEM, certificate, err := newCertificate()
	if err != nil {
		return nil, fmt.Errorf("start test IMAP server: %w", err)
	}
	s := &Server{
		AuthorityPEM: authorityPEM,
		Account:      imapmemserver.NewUser(Username, Password),
		log:          &serverLog{output: output},
		password:     Password,
	}
	if err := s.Account.Create("INBOX", nil); err != nil {
		return nil, fmt.Errorf("start test IMAP server: %w", err)
	}

	tlsConfig := &tls.Config{Certificates: []tls.Certificate{certificate}}
	s.imap = imapserver.New(&imapserver.Options{
		NewSession: func(*imapserver.Conn) (imapserver.Session, *imapserver.GreetingData, error) {
			return &session{server: s}, nil, nil
		},
		TLSConfig: tlsConfig,
		Logger:    s.log,
	})
	implicit, err := net.Listen("tcp", net.JoinHostPort(Host, "0"))
	if err != nil {
		return nil, fmt.Errorf("start test IMAP server: %w", err)
	}
	startTLS, err := net.Listen("tcp", net.JoinHostPort(Host, "0"))
	if err != nil {
		return nil, errors.Join(fmt.Errorf("start test IMAP server: %w", err), implicit.Close())
	}
	s.ImplicitTLSPort = implicit.Addr().(*net.TCPAddr).Port
	s.STARTTLSPort = startTLS.Addr().(*net.TCPAddr).Port
	s.serve(tls.NewListener(implicit, tlsConfig))
	s.serve(startTLS)
	return s, nil
}

func (s *Server) serve(listener net.Listener) {
	s.serving.Go(func() {
		if err := s.imap.Serve(listener); err != nil {
			s.log.Printf("stopped serving %s: %v", listener.Addr(), err)
		}
	})
}

// Close stops the server and cuts off its connections.
func (s *Server) Close() error {
	err := s.imap.Close()
	s.serving.Wait()
	s.log.stop()
	return err
}

// Logins returns how many times a client has tried to sign in, whatever the outcome.
func (s *Server) Logins() int {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.logins
}

// SetPassword changes the account's password for later logins, as its owner would on
// a real mail server.
func (s *Server) SetPassword(password string) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.password = password
}

// OnLogin calls hook with the password of every login attempt before it is checked. An
// error from hook refuses the login. An *imap.Error is sent as it is. While hook
// waits, so does the client. A nil hook removes the current one.
func (s *Server) OnLogin(hook func(password string) error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.onLogin = hook
}

func (s *Server) login(username, password string) error {
	s.mu.Lock()
	s.logins++
	hook, want := s.onLogin, s.password
	s.mu.Unlock()

	if hook != nil {
		if err := hook(password); err != nil {
			return err
		}
	}
	if username != Username || password != want {
		return imapserver.ErrAuthFailed
	}
	return nil
}

// session is one connection. Until its login succeeds it has no UserSession.
type session struct {
	*imapmemserver.UserSession
	server *Server
}

func (sess *session) Login(username, password string) error {
	if err := sess.server.login(username, password); err != nil {
		return err
	}
	sess.UserSession = imapmemserver.NewUserSession(sess.server.Account)
	return nil
}

// serverLog passes on what the IMAP server reports until it is stopped. Connections
// that Close cuts off can still report something after a test, when its output is gone.
type serverLog struct {
	mu     sync.Mutex
	output io.Writer // Nil once stopped.
}

func (l *serverLog) Printf(format string, args ...any) {
	l.mu.Lock()
	defer l.mu.Unlock()
	if l.output != nil {
		fmt.Fprintf(l.output, "test IMAP server: "+format+"\n", args...)
	}
}

func (l *serverLog) stop() {
	l.mu.Lock()
	defer l.mu.Unlock()
	l.output = nil
}
