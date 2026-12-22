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
	"testing"
	"time"

	"github.com/yhagus/mail-poller/internal/config"
	"github.com/yhagus/mail-poller/internal/provider"
	"github.com/yhagus/mail-poller/internal/provider/imap"
)

func TestPrintsWhatItTakesToSignIn(t *testing.T) {
	t.Parallel()
	ctx, stop := context.WithCancel(t.Context())
	defer stop()
	stdout, printed := io.Pipe()
	ended := make(chan error, 1)
	go func() { ended <- run(ctx, printed, t.Output()) }()

	line, err := bufio.NewReader(stdout).ReadBytes('\n')
	if err != nil {
		t.Fatal(err)
	}
	var got struct {
		CAFile          string `json:"caFile"`
		Host            string `json:"host"`
		ImplicitTLSPort int    `json:"implicitTlsPort"`
		STARTTLSPort    int    `json:"starttlsPort"`
		Username        string `json:"username"`
		Password        string `json:"password"`
	}
	if err := json.Unmarshal(line, &got); err != nil {
		t.Fatalf("printed %q: %v", line, err)
	}

	authority, err := os.ReadFile(got.CAFile)
	if err != nil {
		t.Fatal(err)
	}
	authorities := x509.NewCertPool()
	authorities.AppendCertsFromPEM(authority)
	reach := imap.New(authorities, time.After)
	for mode, port := range map[provider.TLSMode]int{
		provider.ImplicitTLS: got.ImplicitTLSPort,
		provider.STARTTLS:    got.STARTTLSPort,
	} {
		connection, err := reach.Connect(t.Context(), provider.Settings{
			Host: got.Host, Port: port, TLSMode: mode, Username: got.Username, Password: config.Secret(got.Password),
		})
		if err != nil {
			t.Errorf("connect with TLS mode %s: %v", mode, err)
			continue
		}
		session, err := connection.Login(t.Context())
		if err != nil {
			t.Errorf("sign in with TLS mode %s: %v", mode, err)
			continue
		}
		session.Close()
	}

	stop()
	if err := <-ended; err != nil {
		t.Errorf("run = %v, want nil after a normal stop", err)
	}
	if _, err := os.Stat(got.CAFile); !errors.Is(err, fs.ErrNotExist) {
		t.Errorf("the authority's file is still there: %v", err)
	}
}
