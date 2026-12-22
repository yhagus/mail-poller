package service

import (
	"errors"
	"io"
	"net"
	"net/http"
	"os"
	"testing"
	"testing/synctest"
	"time"
)

// This test uses limitBodyTime directly, with an in-memory connection, so that it
// can run on synctest's clock. Over the network it would take 30 seconds.
func TestSlowRequestBodyIsCutOff(t *testing.T) {
	t.Parallel()
	synctest.Test(t, func(t *testing.T) {
		start := time.Now()
		type result struct {
			err   error
			after time.Duration
		}
		results := make(chan result, 1)
		sendRequest(t, "Content-Length: 10\r\n\r\nhalf", func(_ http.ResponseWriter, r *http.Request) {
			_, err := io.ReadAll(r.Body)
			results <- result{err, time.Since(start)}
		})

		got := <-results
		if !errors.Is(got.err, os.ErrDeadlineExceeded) || got.after != 30*time.Second {
			t.Errorf("reading the body ended with %v after %v, want a deadline error after 30s", got.err, got.after)
		}
	})
}

// sendRequest serves handler behind limitBodyTime and sends it one POST request
// that ends with rest: more headers, an empty line and the body.
func sendRequest(t *testing.T, rest string, handler http.HandlerFunc) {
	t.Helper()
	caller, accepted := net.Pipe()
	listener := &singleConnListener{conns: make(chan net.Conn, 1)}
	listener.conns <- accepted
	closed := make(chan struct{})
	server := &http.Server{
		Handler: limitBodyTime(handler),
		ConnState: func(_ net.Conn, state http.ConnState) {
			if state == http.StateClosed {
				close(closed)
			}
		},
	}
	go server.Serve(listener)
	t.Cleanup(func() {
		_ = caller.Close()
		_ = server.Close()
		// The server can pause before it closes a connection whose body wasn't read to the
		// end. synctest wants every goroutine to have ended by the end of the test.
		<-closed
	})
	go io.Copy(io.Discard, caller) // Ends when caller is closed.

	if _, err := io.WriteString(caller, "POST / HTTP/1.1\r\nHost: localhost\r\n"+rest); err != nil {
		t.Fatalf("send request: %v", err)
	}
}

// singleConnListener accepts the connections in conns until it is closed.
type singleConnListener struct {
	conns chan net.Conn
}

func (l *singleConnListener) Accept() (net.Conn, error) {
	conn, ok := <-l.conns
	if !ok {
		return nil, net.ErrClosed
	}
	return conn, nil
}

func (l *singleConnListener) Close() error {
	close(l.conns)
	return nil
}

func (l *singleConnListener) Addr() net.Addr {
	return &net.TCPAddr{}
}
