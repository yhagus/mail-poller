package service_test

import (
	"bufio"
	"context"
	"database/sql"
	"errors"
	"fmt"
	"maps"
	"net"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/emersion/go-imap/v2"

	"github.com/yhagus/mail-poller/internal/imaptest"
)

// startIMAP runs a mail server until the test ends. without names capabilities that it
// should lack.
func startIMAP(t *testing.T, without ...imap.Cap) *imaptest.Server {
	t.Helper()
	server, err := imaptest.Start(t.Output(), without...)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		if err := server.Close(); err != nil {
			t.Error(err)
		}
	})
	return server
}

// trusting returns the setting that makes the service trust server's certificate.
func trusting(t *testing.T, server *imaptest.Server) map[string]string {
	t.Helper()
	path := filepath.Join(t.TempDir(), "authority.pem")
	if err := os.WriteFile(path, server.AuthorityPEM, 0o600); err != nil {
		t.Fatal(err)
	}
	return map[string]string{"MAIL_POLLER_CA_FILE": path}
}

// accountOn returns the fields that reach server's account with implicit TLS, changed
// by overrides.
func accountOn(server *imaptest.Server, overrides map[string]any) map[string]any {
	fields := map[string]any{
		"host":     imaptest.Host,
		"port":     server.ImplicitTLSPort,
		"tlsMode":  "implicit",
		"username": imaptest.Username,
		"password": imaptest.Password,
	}
	maps.Copy(fields, overrides)
	return fields
}

// wantConnected checks the response to a connection test that succeeds.
func (r response) wantConnected() {
	r.t.Helper()
	r.wantStatus(http.StatusOK)
	if got := strings.TrimSpace(string(r.body)); got != `{"status":"ok"}` {
		r.t.Errorf("%s: body = %s, want status ok", r.request, got)
	}
}

// wantConnectionError checks the response to a connection test that fails.
func (r response) wantConnectionError(code, reason string) {
	r.t.Helper()
	if details := r.wantError(http.StatusBadGateway, code); details["reason"] != reason {
		r.t.Errorf("%s: details = %v, want reason %q", r.request, details, reason)
	}
}

// testMailbox runs the connection test of a saved Mailbox.
func (c *apiCaller) testMailbox(name string) response {
	c.t.Helper()
	return c.request("POST", mailboxPath(name)+"/connection-test", nil)
}

func TestConnectionIsTestedBeforeSaving(t *testing.T) {
	t.Parallel()
	server := startIMAP(t)
	admin := startService(t, trusting(t, server)).administrator(t)
	closed := closedPort(t)

	tests := map[string]struct {
		overrides    map[string]any
		code, reason string // Empty when the test succeeds.
	}{
		"implicit TLS":            {},
		"STARTTLS":                {overrides: map[string]any{"port": server.STARTTLSPort, "tlsMode": "starttls"}},
		"name and Provider given": {overrides: map[string]any{"name": "", "provider": "imap"}},
		"wrong password":          {map[string]any{"password": "wrong"}, "mailbox_login_rejected", "login"},
		"wrong password, not ASCII": {map[string]any{"password": "kata sandi é"},
			"mailbox_login_rejected", "login"},
		"nothing listens":            {map[string]any{"port": closed}, "mailbox_unreachable", "network"},
		"implicit TLS on plain port": {map[string]any{"port": server.STARTTLSPort}, "mailbox_unreachable", "network"},
		"STARTTLS on TLS port":       {map[string]any{"tlsMode": "starttls"}, "mailbox_unreachable", "network"},
		"certificate for other host": {map[string]any{"host": "localhost"}, "mailbox_unreachable", "certificate"},
		"the same through STARTTLS":  {map[string]any{"host": "localhost", "port": server.STARTTLSPort, "tlsMode": "starttls"}, "mailbox_unreachable", "certificate"},
	}
	for name, tt := range tests {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			caller := *admin
			caller.t = t
			res := caller.request("POST", connectionTestPath, accountOn(server, tt.overrides))
			if tt.code == "" {
				res.wantConnected()
				return
			}
			res.wantConnectionError(tt.code, tt.reason)
		})
	}
}

// closedPort returns a loopback port that refuses connections.
func closedPort(t *testing.T) int {
	t.Helper()
	listener, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	defer listener.Close()
	return listener.Addr().(*net.TCPAddr).Port
}

func TestUnknownCertificateAuthorityIsRefused(t *testing.T) {
	t.Parallel()
	server := startIMAP(t)
	other := startIMAP(t)
	for name, env := range map[string]map[string]string{
		"no added authority": nil,
		"another authority":  trusting(t, other),
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			admin := startService(t, env).administrator(t)
			for mode, port := range map[string]int{"implicit": server.ImplicitTLSPort, "starttls": server.STARTTLSPort} {
				fields := accountOn(server, map[string]any{"tlsMode": mode, "port": port})
				admin.request("POST", connectionTestPath, fields).wantConnectionError("mailbox_unreachable", "certificate")
			}
			if got := server.Logins(); got != 0 {
				t.Errorf("logins = %d, want no password sent to a server without a valid certificate", got)
			}
		})
	}
}

func TestInvalidConnectionTestFieldsAreNamed(t *testing.T) {
	t.Parallel()
	admin := startService(t, nil).administrator(t)
	for name, tt := range map[string]struct {
		overrides map[string]any
		field     string
	}{
		"no password":  {map[string]any{"password": nil}, "password"},
		"no host":      {map[string]any{"host": nil}, "host"},
		"invalid port": {map[string]any{"port": 0}, "port"},
	} {
		details := admin.request("POST", connectionTestPath, mailboxFields("signup", tt.overrides)).
			wantError(http.StatusBadRequest, "invalid_request")
		if details["field"] != tt.field {
			t.Errorf("%s: details = %v, want field %q", name, details, tt.field)
		}
	}
}

// startStuckServer accepts connections, runs talk on each and then keeps it open. The
// channel tells when talk has ended.
func startStuckServer(t *testing.T, talk func(net.Conn)) (port int, stuck <-chan struct{}) {
	t.Helper()
	listener, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { listener.Close() })
	reached := make(chan struct{}, 1)
	go func() {
		conn, err := listener.Accept()
		if err != nil {
			return // The test ended first.
		}
		t.Cleanup(func() { conn.Close() })
		talk(conn)
		reached <- struct{}{}
	}()
	return listener.Addr().(*net.TCPAddr).Port, reached
}

func TestConnectionTestGivesUpOnAStuckServer(t *testing.T) {
	t.Parallel()
	tests := map[string]struct {
		tlsMode string
		talk    func(net.Conn)
	}{
		"silent, implicit TLS": {"implicit", func(net.Conn) {}},
		"silent, STARTTLS":     {"starttls", func(net.Conn) {}},
		// After this reply go-imap closes the connection, which ends the loop, and still
		// waits forever.
		"malformed STARTTLS reply": {"starttls", func(conn net.Conn) {
			fmt.Fprint(conn, "* OK ready\r\n")
			for lines := bufio.NewScanner(conn); lines.Scan(); {
				if tag, isSTARTTLS := strings.CutSuffix(lines.Text(), " STARTTLS"); isSTARTTLS {
					fmt.Fprintf(conn, "%s OK go ahead\rnow", tag)
				}
			}
		}},
	}
	for name, tt := range tests {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			s := startService(t, nil)
			admin := s.administrator(t)
			port, stuck := startStuckServer(t, tt.talk)

			answered := make(chan response, 1)
			go func() {
				res, err := admin.send("POST", connectionTestPath,
					mailboxFields("signup", map[string]any{"host": "127.0.0.1", "port": port, "tlsMode": tt.tlsMode}))
				if err != nil {
					t.Error(err)
				}
				answered <- res
			}()
			<-stuck
			s.clock.Advance(time.Minute)

			res := <-answered
			res.wantConnectionError("mailbox_unreachable", "network")
		})
	}
}

func TestTemporaryServerProblemIsNotARejectedLogin(t *testing.T) {
	t.Parallel()
	server := startIMAP(t)
	admin := startService(t, trusting(t, server)).administrator(t)
	admin.createMailbox("signup", accountOn(server, nil))
	for _, code := range []imap.ResponseCode{"UNAVAILABLE", "INUSE", "LIMIT", "SERVERBUG"} {
		server.OnLogin(func(string) error {
			return &imap.Error{Type: imap.StatusResponseTypeNo, Code: code, Text: "Try again later"}
		})
		res := admin.testMailbox("signup")
		res.wantConnectionError("mailbox_unreachable", "network")
		if details := res.wantError(http.StatusBadGateway, "mailbox_unreachable"); details["stage"] != "login" {
			t.Errorf("%s: details = %v, want login stage", code, details)
		}
		if got := admin.mailbox("signup").LoginStatus; got != "unknown" {
			t.Errorf("%s: login status = %q, want it still unknown", code, got)
		}
	}
}

func TestSavedMailboxShowsHowItsLoginEnded(t *testing.T) {
	t.Parallel()
	server := startIMAP(t)
	s := startService(t, trusting(t, server))
	admin := s.administrator(t)
	created := admin.createMailbox("signup", accountOn(server, nil))
	s.clock.Advance(time.Minute)

	admin.testMailbox("signup").wantConnected()
	want := created
	want.LoginStatus = "ok" // And no other change: a login isn't an edit.
	if got := admin.mailbox("signup"); got != want {
		t.Errorf("after a login = %+v, want %+v", got, want)
	}

	server.SetPassword("changed-on-the-server")
	admin.testMailbox("signup").wantConnectionError("mailbox_login_rejected", "login")
	s.restart()
	want.LoginStatus = "rejected"
	if got := admin.mailbox("signup"); got != want {
		t.Errorf("after a rejected login and a restart = %+v, want %+v", got, want)
	}

	server.SetPassword(imaptest.Password)
	admin.testMailbox("signup").wantConnected()
	if got := admin.mailbox("signup"); got.LoginStatus != "ok" {
		t.Errorf("login status = %q, want a successful test to lift the rejection", got.LoginStatus)
	}
}

func TestEditingAMailboxKeepsItsPasswordUnlessOneIsGiven(t *testing.T) {
	t.Parallel()
	server := startIMAP(t)
	admin := startService(t, trusting(t, server)).administrator(t)
	admin.createMailbox("signup", accountOn(server, nil))
	admin.testMailbox("signup").wantConnected()

	admin.request("PATCH", mailboxPath("signup"), map[string]any{
		"name": "sign-up", "port": server.STARTTLSPort, "tlsMode": "starttls",
	}).wantStatus(http.StatusOK)
	if got := admin.mailbox("sign-up").LoginStatus; got != "unknown" {
		t.Errorf("login status = %q, want unknown for settings that weren't tried", got)
	}
	admin.testMailbox("sign-up").wantConnected()

	admin.request("PATCH", mailboxPath("sign-up"), map[string]any{"password": "wrong"}).wantStatus(http.StatusOK)
	admin.testMailbox("sign-up").wantConnectionError("mailbox_login_rejected", "login")
	admin.request("PATCH", mailboxPath("sign-up"), map[string]any{"name": "signup", "tlsMode": "implicit", "port": server.ImplicitTLSPort}).
		wantStatus(http.StatusOK)
	if got := admin.mailbox("signup").LoginStatus; got != "rejected" {
		t.Errorf("login status = %q, want it rejected until the password is replaced", got)
	}
	admin.request("PATCH", mailboxPath("signup"), map[string]any{"password": imaptest.Password}).wantStatus(http.StatusOK)
	if got := admin.mailbox("signup").LoginStatus; got != "unknown" {
		t.Errorf("login status = %q, want unknown for a new password", got)
	}
	admin.testMailbox("signup").wantConnected()
}

func TestRejectedOldPasswordDoesNotMarkItsReplacement(t *testing.T) {
	t.Parallel()
	server := startIMAP(t)
	admin := startService(t, trusting(t, server)).administrator(t)
	admin.createMailbox("signup", accountOn(server, map[string]any{"password": "old-password"}))
	started, answer := make(chan struct{}), make(chan struct{})
	server.OnLogin(func(string) error {
		close(started)
		<-answer
		return nil
	})

	tested := make(chan response, 1)
	go func() {
		res, err := admin.send("POST", mailboxPath("signup")+"/connection-test", nil)
		if err != nil {
			t.Error(err)
		}
		tested <- res
	}()
	<-started
	server.OnLogin(nil)
	admin.request("PATCH", mailboxPath("signup"), map[string]any{"password": imaptest.Password}).wantStatus(http.StatusOK)
	close(answer)

	res := <-tested
	res.wantConnectionError("mailbox_login_rejected", "login")
	if got := admin.mailbox("signup").LoginStatus; got != "unknown" {
		t.Errorf("login status = %q, want the new password unmarked", got)
	}
	admin.testMailbox("signup").wantConnected()
}

func TestLoginIsRecordedAfterItsCallerHasLeft(t *testing.T) {
	t.Parallel()
	server := startIMAP(t)
	s := startService(t, trusting(t, server))
	admin := s.administrator(t)
	admin.createMailbox("signup", accountOn(server, map[string]any{"password": "wrong"}))
	started := make(chan struct{})
	address := s.running.Addr()
	server.OnLogin(func(string) error {
		close(started)
		// The answer comes when the caller has left and the service is shutting down.
		for {
			conn, err := net.Dial("tcp", address)
			if err != nil {
				return nil
			}
			conn.Close()
			time.Sleep(time.Millisecond)
		}
	})

	ctx, leave := context.WithCancel(t.Context())
	left := make(chan error, 1)
	go func() {
		_, err := admin.send("POST", mailboxPath("signup")+"/connection-test", nil,
			func(r *http.Request) { *r = *r.WithContext(ctx) })
		left <- err
	}()
	<-started
	server.OnLogin(nil)
	leave()
	if err := <-left; !errors.Is(err, context.Canceled) {
		t.Fatalf("the caller got %v, want its request cancelled", err)
	}

	s.restart() // Waits for the login to end.
	if got := admin.mailbox("signup").LoginStatus; got != "rejected" {
		t.Errorf("login status = %q, want the rejection recorded", got)
	}
	entries := admin.activity("?action=mailbox_test&outcome=caller_disconnected").Entries
	if len(entries) != 1 || entries[0].Mailbox == nil || *entries[0].Mailbox != "signup" {
		t.Errorf("entries = %+v, want one for the caller that left", entries)
	}
}

func TestPasswordNeedsTheKeyItWasEncryptedWith(t *testing.T) {
	t.Parallel()
	server := startIMAP(t)
	s := startService(t, trusting(t, server))
	admin := s.administrator(t)
	admin.createMailbox("signup", accountOn(server, nil))

	s.env["MAIL_POLLER_ENCRYPTION_KEY"] = "YW5vdGhlci10ZXN0LWtleS0wMTIzNDU2Nzg5YWJjZGU=" // 32 bytes
	s.restart()

	admin.testMailbox("signup").wantError(http.StatusInternalServerError, "mailbox_password_unreadable")
	if got := server.Logins(); got != 0 {
		t.Errorf("logins = %d, want none without the password", got)
	}
	admin.request("PATCH", mailboxPath("signup"), map[string]any{"password": imaptest.Password}).wantStatus(http.StatusOK)
	admin.testMailbox("signup").wantConnected()
}

func TestPasswordMovedToAnotherMailboxIsUnreadable(t *testing.T) {
	t.Parallel()
	server := startIMAP(t)
	s := startService(t, trusting(t, server))
	admin := s.administrator(t)
	admin.createMailbox("signup", accountOn(server, nil))
	admin.createMailbox("other", accountOn(server, nil))

	db, err := sql.Open("sqlite", s.dataPath)
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	_, err = db.ExecContext(t.Context(), `UPDATE mailboxes SET encrypted_password =
		(SELECT encrypted_password FROM mailboxes WHERE name = 'signup') WHERE name = 'other'`)
	if err != nil {
		t.Fatal(err)
	}

	admin.testMailbox("other").wantError(http.StatusInternalServerError, "mailbox_password_unreadable")
	admin.testMailbox("signup").wantConnected()
}
