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
package main

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"os/signal"
	"path/filepath"
	"syscall"

	"github.com/yhagus/mail-poller/internal/imaptest"
)

func main() {
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()
	if err := run(ctx, os.Stdout, os.Stderr); err != nil {
		fmt.Fprintln(os.Stderr, "testserver:", err)
		os.Exit(1)
	}
}

// run serves until ctx ends.
func run(ctx context.Context, stdout, stderr io.Writer) (err error) {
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
	<-ctx.Done()
	return nil
}
