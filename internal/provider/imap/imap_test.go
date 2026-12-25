package imap

import (
	"bufio"
	"context"
	"fmt"
	"net"
	"strings"
	"testing"
	"time"

	"github.com/yhagus/mail-poller/internal/provider"
)

// Some proxies stop responding if LOGIN overlaps the initial CAPABILITY command.
func TestLoginWaitsForCapabilities(t *testing.T) {
	client, server := net.Pipe()
	defer server.Close()
	defer client.Close()
	ctx, cancel := context.WithTimeout(t.Context(), 3*time.Second)
	defer cancel()
	done := make(chan error, 1)
	go func() {
		imap, err := startClient(client, provider.ImplicitTLS, nil)
		if err == nil {
			c := connection{link: link{conn: client, client: imap, after: time.After}, username: "user"}
			_, err = c.Login(ctx)
		}
		done <- err
	}()
	server.SetDeadline(time.Now().Add(3 * time.Second))
	reader := bufio.NewReader(server)
	command := func(want string) string {
		t.Helper()
		line, err := reader.ReadString('\n')
		fields := strings.Fields(line)
		if err != nil || len(fields) < 2 || fields[1] != want {
			t.Fatalf("expected %s, got %q (%v)", want, line, err)
		}
		return fields[0]
	}
	fmt.Fprint(server, "* OK proxy ready\r\n")
	tag := command("CAPABILITY")
	server.SetReadDeadline(time.Now().Add(100 * time.Millisecond))
	if _, err := reader.Peek(1); err == nil {
		t.Fatal("client sent another command before CAPABILITY completed")
	}
	server.SetReadDeadline(time.Now().Add(3 * time.Second))
	fmt.Fprintf(server, "* CAPABILITY IMAP4rev1\r\n%s OK done\r\n", tag)
	tag = command("LOGIN")
	fmt.Fprintf(server, "%s OK [CAPABILITY IMAP4rev1] logged in\r\n", tag)
	if err := <-done; err != nil {
		t.Fatal(err)
	}
}
