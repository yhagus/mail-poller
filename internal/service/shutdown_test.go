package service_test

import (
	"bufio"
	"context"
	"errors"
	"io"
	"net"
	"strings"
	"testing"
)

func TestNormalShutdownIsNotReportedAsFailure(t *testing.T) {
	t.Parallel()
	s := startService(t, nil)
	failed := s.running.Failed()

	s.stop()

	select {
	case err := <-failed:
		t.Errorf("Failed() delivered %v after a normal shutdown, want nothing", err)
	default:
	}
}

func TestRequestCutOffByShutdownIsStillRecorded(t *testing.T) {
	t.Parallel()
	s := startService(t, nil)
	conn, err := net.Dial("tcp", s.running.Addr())
	if err != nil {
		t.Fatal(err)
	}
	defer conn.Close()
	// The service asks for the body once it is handling the request. None follows.
	_, err = io.WriteString(conn, "POST /api/v1/admin/session HTTP/1.1\r\nHost: localhost\r\n"+
		"Content-Type: application/json\r\nContent-Length: 10\r\nExpect: 100-continue\r\n\r\n")
	if err != nil {
		t.Fatal(err)
	}
	if line, err := bufio.NewReader(conn).ReadString('\n'); err != nil || !strings.Contains(line, "100") {
		t.Fatalf("service answered %q, %v, want it to ask for the body", line, err)
	}

	noTime, cancel := context.WithCancel(t.Context())
	cancel()
	if err := s.running.Shutdown(noTime); !errors.Is(err, context.Canceled) {
		t.Errorf("Shutdown = %v, want it to report the request it cut off", err)
	}
	s.start()

	entries := s.administrator(t).activity("").Entries
	if len(entries) != 2 || entries[1].Action != "sign_in" || entries[1].Outcome == "ok" {
		t.Errorf("entries = %+v, want the failed sign-in below the new one", entries)
	}
}
