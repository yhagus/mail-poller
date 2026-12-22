// Package imaptest runs an in-memory IMAP server over TLS for tests. The service
// itself must never import it.
package imaptest

import (
	"crypto/tls"
	"errors"
	"fmt"
	"io"
	"net"
	"slices"
	"sync"

	"github.com/emersion/go-imap/v2"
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
	// Account holds the folders and Messages. It starts with an empty INBOX. A folder that
	// is created here instead of with CreateFolder can be opened but isn't listed.
	Account *imapmemserver.User

	imap *imapserver.Server
	caps imap.CapSet
	log  *serverLog
	// serving counts the goroutines that accept connections.
	serving sync.WaitGroup

	mu          sync.Mutex
	folders     []listedFolder
	password    string
	onLogin     func(password string) error
	logins      int
	onFetch     func(messages imap.NumSet, options *imap.FetchOptions)
	connections map[*imapserver.Conn]struct{}
}

// folderDelimiter separates the names in the name of a folder that is in another one.
const folderDelimiter = '/'

// listedFolder is a folder that LIST shows.
type listedFolder struct {
	name  string
	attrs []imap.MailboxAttr
}

// Start runs a server on two free ports of Host. It writes its problems to output,
// which it no longer uses after Close. The caller must Close the server.
//
// The server tells what a folder is for, with LIST-EXTENDED and SPECIAL-USE. without
// takes capabilities away, because not every real server has them.
func Start(output io.Writer, without ...imap.Cap) (*Server, error) {
	authorityPEM, certificate, err := newCertificate()
	if err != nil {
		return nil, fmt.Errorf("start test IMAP server: %w", err)
	}
	s := &Server{
		AuthorityPEM: authorityPEM,
		Account:      imapmemserver.NewUser(Username, Password),
		caps:         imap.CapSet{imap.CapIMAP4rev1: {}, imap.CapListExtended: {}, imap.CapSpecialUse: {}},
		log:          &serverLog{output: output},
		password:     Password,
		connections:  make(map[*imapserver.Conn]struct{}),
	}
	for _, missing := range without {
		delete(s.caps, missing)
	}
	if err := s.CreateFolder("INBOX"); err != nil {
		return nil, fmt.Errorf("start test IMAP server: %w", err)
	}

	tlsConfig := &tls.Config{Certificates: []tls.Certificate{certificate}}
	s.imap = imapserver.New(&imapserver.Options{
		NewSession: func(conn *imapserver.Conn) (imapserver.Session, *imapserver.GreetingData, error) {
			s.mu.Lock()
			defer s.mu.Unlock()
			s.connections[conn] = struct{}{}
			return &session{server: s, conn: conn}, nil, nil
		},
		Caps:      s.caps,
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

// CreateFolder adds a folder. attrs is what LIST tells about it, such as what it is for or
// that it can't be opened.
func (s *Server) CreateFolder(name string, attrs ...imap.MailboxAttr) error {
	if err := s.Account.Create(name, nil); err != nil {
		return err
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	s.folders = append(s.folders, listedFolder{name: name, attrs: attrs})
	return nil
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

// OnFetch calls hook before every FETCH command is answered. While hook waits, so does
// the client. A nil hook removes the current one.
func (s *Server) OnFetch(hook func(messages imap.NumSet, options *imap.FetchOptions)) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.onFetch = hook
}

// Connections returns how many connections are open now.
func (s *Server) Connections() int {
	s.mu.Lock()
	defer s.mu.Unlock()
	return len(s.connections)
}

// Disconnect cuts off every open connection. The server accepts new ones.
func (s *Server) Disconnect() {
	s.mu.Lock()
	defer s.mu.Unlock()
	for conn := range s.connections {
		conn.NetConn().Close()
	}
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
	conn   *imapserver.Conn
}

func (sess *session) Login(username, password string) error {
	if err := sess.server.login(username, password); err != nil {
		return err
	}
	sess.UserSession = imapmemserver.NewUserSession(sess.server.Account)
	return nil
}

// Select opens a folder. It refuses SELECT, which can change a folder, and allows only
// EXAMINE: the in-memory server doesn't tell them apart, and Mailboxes are read-only.
func (sess *session) Select(folder string, options *imap.SelectOptions) (*imap.SelectData, error) {
	if !options.ReadOnly {
		return nil, &imap.Error{Type: imap.StatusResponseTypeNo, Code: imap.ResponseCodeNoPerm, Text: "Open folders read-only"}
	}
	return sess.UserSession.Select(folder, options)
}

// List lists the folders that CreateFolder made. The in-memory server knows no
// attributes. As RFC 6154 allows, the ones that tell what a folder is for are only there
// when the client asks for them.
func (sess *session) List(w *imapserver.ListWriter, ref string, patterns []string, options *imap.ListOptions) error {
	if options.ReturnSpecialUse && !(sess.server.caps.Has(imap.CapListExtended) && sess.server.caps.Has(imap.CapSpecialUse)) {
		return &imap.Error{Type: imap.StatusResponseTypeBad, Code: imap.ResponseCodeClientBug, Text: "Unknown LIST option"}
	}
	sess.server.mu.Lock()
	folders := slices.Clone(sess.server.folders)
	sess.server.mu.Unlock()

	for _, folder := range folders {
		matches := func(pattern string) bool {
			return imapserver.MatchList(folder.name, folderDelimiter, ref, pattern)
		}
		if !slices.ContainsFunc(patterns, matches) {
			continue
		}
		data := &imap.ListData{Mailbox: folder.name, Delim: folderDelimiter}
		for _, attr := range folder.attrs {
			if options.ReturnSpecialUse || attr == imap.MailboxAttrNoSelect || attr == imap.MailboxAttrNonExistent {
				data.Attrs = append(data.Attrs, attr)
			}
		}
		if err := w.WriteList(data); err != nil {
			return err
		}
	}
	return nil
}

func (sess *session) Fetch(w *imapserver.FetchWriter, messages imap.NumSet, options *imap.FetchOptions) error {
	sess.server.mu.Lock()
	hook := sess.server.onFetch
	sess.server.mu.Unlock()
	if hook != nil {
		hook(messages, options)
	}
	return sess.UserSession.Fetch(w, messages, options)
}

func (sess *session) Close() error {
	sess.server.mu.Lock()
	delete(sess.server.connections, sess.conn)
	sess.server.mu.Unlock()
	return sess.UserSession.Close()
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
