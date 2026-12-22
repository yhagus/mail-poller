// Testserver runs the in-memory IMAP server of package imaptest for tests that aren't
// written in Go.
//
// Once the server is ready, it prints one line of JSON:
//
//	{"caFile":"/tmp/.../authority.pem","host":"127.0.0.1","implicitTlsPort":50001,
//	 "starttlsPort":50002,"username":"qa@example.test","password":"..."}
//
// caFile is what MAIL_POLLER_CA_FILE needs to trust the server. The program runs until
// it gets SIGINT or SIGTERM, and then deletes that file. Build it before starting it
// from another program: "go run" doesn't pass SIGTERM on.
//
// Each line of JSON on standard input delivers a Message, whose lines can end with "\n":
//
//	{"folder":"INBOX","message":"From: noreply@shop.example\nSubject: Code\n\n482913\n"}
//
// A folder that doesn't exist is created. One called Junk, Sent, Drafts, Trash or Archive
// gets the special-use attribute of that name. The program answers every line with one on
// standard output, in the same order. After {"delivered":true} the Message is there.
// Otherwise it is {"delivered":false,"error":"..."}. The end of standard input doesn't
// stop the program.
package main

import (
	"bufio"
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"os/signal"
	"path/filepath"
	"strings"
	"syscall"

	"github.com/emersion/go-imap/v2"

	"github.com/yhagus/mail-poller/internal/imaptest"
)

func main() {
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()
	if err := run(ctx, os.Stdin, os.Stdout, os.Stderr); err != nil {
		fmt.Fprintln(os.Stderr, "testserver:", err)
		os.Exit(1)
	}
}

// run serves until ctx ends. Reading stdin can't be interrupted, so that goes on until its
// end or the end of the program.
func run(ctx context.Context, stdin io.Reader, stdout, stderr io.Writer) (err error) {
	server, err := imaptest.Start(stderr)
	if err != nil {
		return err
	}
	defer func() { err = errors.Join(err, server.Close()) }()

	folder, err := os.MkdirTemp("", "mail-poller-testserver-")
	if err != nil {
		return err
	}
	defer func() { err = errors.Join(err, os.RemoveAll(folder)) }()
	caFile := filepath.Join(folder, "authority.pem")
	if err := os.WriteFile(caFile, server.AuthorityPEM, 0o600); err != nil {
		return err
	}

	err = json.NewEncoder(stdout).Encode(struct {
		CAFile          string `json:"caFile"`
		Host            string `json:"host"`
		ImplicitTLSPort int    `json:"implicitTlsPort"`
		STARTTLSPort    int    `json:"starttlsPort"`
		Username        string `json:"username"`
		Password        string `json:"password"`
	}{caFile, imaptest.Host, server.ImplicitTLSPort, server.STARTTLSPort, imaptest.Username, imaptest.Password})
	if err != nil {
		return err
	}
	go func() {
		if err := deliverAll(server, stdin, stdout); err != nil {
			fmt.Fprintln(stderr, "testserver: stopped delivering:", err)
		}
	}()
	<-ctx.Done()
	return nil
}

// answer is what the program prints for a line on standard input.
type answer struct {
	Delivered bool   `json:"delivered"`
	Error     string `json:"error,omitempty"`
}

// deliverAll delivers what each line of input asks for, until input ends.
func deliverAll(server *imaptest.Server, input io.Reader, output io.Writer) error {
	lines := bufio.NewReader(input) // Not a Scanner, which has a limit for a line.
	answers := json.NewEncoder(output)
	for {
		line, err := lines.ReadBytes('\n')
		if errors.Is(err, io.EOF) && len(line) == 0 {
			return nil
		}
		if err != nil && !errors.Is(err, io.EOF) {
			return err
		}
		answered := answer{Delivered: true}
		if err := deliver(server, line); err != nil {
			answered = answer{Error: err.Error()}
		}
		if err := answers.Encode(answered); err != nil {
			return err
		}
	}
}

// specialFolders are the attributes of the folders that mail servers usually have.
var specialFolders = map[string]imap.MailboxAttr{
	"Junk":    imap.MailboxAttrJunk,
	"Sent":    imap.MailboxAttrSent,
	"Drafts":  imap.MailboxAttrDrafts,
	"Trash":   imap.MailboxAttrTrash,
	"Archive": imap.MailboxAttrArchive,
}

// deliver delivers the Message in line, which is a line of standard input.
func deliver(server *imaptest.Server, line []byte) error {
	var fields struct {
		Folder  string `json:"folder"`
		Message string `json:"message"`
	}
	decoder := json.NewDecoder(bytes.NewReader(line))
	decoder.DisallowUnknownFields()
	if err := decoder.Decode(&fields); err != nil {
		return fmt.Errorf("read the line as JSON: %w", err)
	}
	if fields.Folder == "" || fields.Message == "" {
		return errors.New(`"folder" and "message" are required`)
	}
	folder := fields.Folder
	if strings.EqualFold(folder, "INBOX") {
		folder = "INBOX" // The only name without regard to case, and what clients send.
	}
	message := strings.ReplaceAll(strings.ReplaceAll(fields.Message, "\r\n", "\n"), "\n", "\r\n")

	if _, err := server.Account.Status(folder, &imap.StatusOptions{}); err != nil {
		var attrs []imap.MailboxAttr
		if attr, ok := specialFolders[folder]; ok {
			attrs = append(attrs, attr)
		}
		if err := server.CreateFolder(folder, attrs...); err != nil {
			return fmt.Errorf("create the folder: %w", err)
		}
	}
	if _, err := server.Account.Append(folder, strings.NewReader(message), &imap.AppendOptions{}); err != nil {
		return fmt.Errorf("deliver the Message: %w", err)
	}
	return nil
}
