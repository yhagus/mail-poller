package main

import (
	"bufio"
	"context"
	"crypto/x509"
	"encoding/json"
	"errors"
	"io"
	"io/fs"
	"os"
	"reflect"
	"strings"
	"testing"
	"time"

	"github.com/yhagus/mail-poller/internal/config"
	"github.com/yhagus/mail-poller/internal/provider"
	"github.com/yhagus/mail-poller/internal/provider/imap"
)

// testServer is the program while it runs, seen from the one that started it.
type testServer struct {
	t      *testing.T
	input  *io.PipeWriter
	output *bufio.Reader
	stop   context.CancelFunc
	ended  <-chan error
	// ready is the first line it printed.
	ready struct {
		CAFile          string `json:"caFile"`
		Host            string `json:"host"`
		ImplicitTLSPort int    `json:"implicitTlsPort"`
		STARTTLSPort    int    `json:"starttlsPort"`
		Username        string `json:"username"`
		Password        string `json:"password"`
	}
}

func startProgram(t *testing.T) *testServer {
	t.Helper()
	ctx, stop := context.WithCancel(t.Context())
	t.Cleanup(stop)
	stdin, input := io.Pipe()
	t.Cleanup(func() { input.Close() })
	output, stdout := io.Pipe()
	ended := make(chan error, 1)
	go func() { ended <- run(ctx, stdin, stdout, t.Output()) }()

	s := &testServer{t: t, input: input, output: bufio.NewReader(output), stop: stop, ended: ended}
	s.readLine(&s.ready)
	return s
}

// readLine decodes the next line that the program prints.
func (s *testServer) readLine(target any) {
	s.t.Helper()
	line, err := s.output.ReadBytes('\n')
	if err != nil {
		s.t.Fatal(err)
	}
	if err := json.Unmarshal(line, target); err != nil {
		s.t.Fatalf("printed %q: %v", line, err)
	}
}

// signIn returns a session on the only account.
func (s *testServer) signIn(mode provider.TLSMode, port int) provider.Session {
	s.t.Helper()
	authority, err := os.ReadFile(s.ready.CAFile)
	if err != nil {
		s.t.Fatal(err)
	}
	authorities := x509.NewCertPool()
	authorities.AppendCertsFromPEM(authority)
	connection, err := imap.New(authorities, time.After).Connect(s.t.Context(), provider.Settings{
		Host: s.ready.Host, Port: port, TLSMode: mode, Username: s.ready.Username, Password: config.Secret(s.ready.Password),
	})
	if err != nil {
		s.t.Fatalf("connect with TLS mode %s: %v", mode, err)
	}
	session, err := connection.Login(s.t.Context())
	if err != nil {
		s.t.Fatalf("sign in with TLS mode %s: %v", mode, err)
	}
	s.t.Cleanup(session.Close)
	return session
}

func TestPrintsWhatItTakesToSignIn(t *testing.T) {
	t.Parallel()
	s := startProgram(t)
	s.signIn(provider.ImplicitTLS, s.ready.ImplicitTLSPort)
	s.signIn(provider.STARTTLS, s.ready.STARTTLSPort)

	s.stop()
	if err := <-s.ended; err != nil {
		t.Errorf("run = %v, want nil after a normal stop", err)
	}
	if _, err := os.Stat(s.ready.CAFile); !errors.Is(err, fs.ErrNotExist) {
		t.Errorf("the authority's file is still there: %v", err)
	}
}

func TestDeliversMessagesFromStandardInput(t *testing.T) {
	t.Parallel()
	s := startProgram(t)
	session := s.signIn(provider.ImplicitTLS, s.ready.ImplicitTLSPort)
	type answer struct {
		Delivered bool   `json:"delivered"`
		Error     string `json:"error"`
	}
	send := func(line string) answer {
		t.Helper()
		if _, err := io.WriteString(s.input, line+"\n"); err != nil {
			t.Fatal(err)
		}
		var got answer
		s.readLine(&got)
		return got
	}
	deliver := func(folder, message string) {
		t.Helper()
		line, err := json.Marshal(map[string]string{"folder": folder, "message": message})
		if err != nil {
			t.Fatal(err)
		}
		if got := send(string(line)); got != (answer{Delivered: true}) {
			t.Fatalf("answer for %q = %+v, want it delivered", folder, got)
		}
	}
	const email = "From: noreply@shop.example\nSubject: Kode\n\nKode 482913\n"
	text := func(folder string) string {
		t.Helper()
		page, err := session.Page(t.Context(), folder, nil, 1)
		if err != nil || len(page.Headers) != 1 {
			t.Fatalf("Messages in %q = %+v, %v, want one", folder, page, err)
		}
		found, err := session.Message(t.Context(), folder, page.Headers[0].Position)
		if err != nil || found.Text == nil {
			t.Fatalf("Message in %q = %+v, %v, want its text", folder, found, err)
		}
		return *found.Text
	}

	for folder, message := range map[string]string{
		"inbox":           email,
		"Junk":            strings.ReplaceAll(email, "\n", "\r\n"),
		"Work/Kode & é":   email,
		"INBOX/Promotion": email,
	} {
		deliver(folder, message)
		if got := text(folder); got != "Kode 482913\n" {
			t.Errorf("text in %q = %q, want that of the email", folder, got)
		}
	}
	deliver("Junk", email) // The folder is there already.
	long := strings.Repeat("0123456789abcdef\n", 1<<16)
	deliver("Junk", email+long)
	if got := text("Junk"); got != "Kode 482913\n"+long {
		t.Errorf("a long Message has %d bytes of text, want %d", len(got), len("Kode 482913\n"+long))
	}

	for _, line := range []string{"", "not JSON", `{"folder": "INBOX"}`, `{"message": "Subject: Kode\n\n"}`, `{"folder": "INBOX", "message": "x", "flags": []}`} {
		if got := send(line); got.Delivered || got.Error == "" {
			t.Errorf("answer for %q = %+v, want an error", line, got)
		}
	}

	s.input.Close() // Like a program that has nothing more to deliver.
	folders, err := session.Folders(t.Context())
	if err != nil {
		t.Fatal(err)
	}
	want := []provider.Folder{
		{Name: "INBOX", Role: provider.RoleInbox}, {Name: "INBOX/Promotion"},
		{Name: "Junk", Role: provider.RoleJunk}, {Name: "Work/Kode & é"},
	}
	if !reflect.DeepEqual(folders, want) {
		t.Errorf("folders = %+v, want %+v", folders, want)
	}
}
