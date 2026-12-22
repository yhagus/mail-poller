package service_test

import (
	"bytes"
	"errors"
	"io/fs"
	"net/http"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"
)

func TestDashboardFilesAreServed(t *testing.T) {
	t.Parallel()
	caller := startService(t, nil).newCaller(t)

	home := caller.request("GET", "/", nil)
	home.wantStatus(http.StatusOK)
	if got := home.header.Get("Content-Type"); !strings.HasPrefix(got, "text/html") {
		t.Errorf("Content-Type = %q, want text/html", got)
	}
	if !strings.Contains(string(home.body), "Mail Poller") {
		t.Errorf("home page = %q, want it to name Mail Poller", home.body)
	}

	caller.request("POST", "/", map[string]string{}).wantStatus(http.StatusMethodNotAllowed)
}

// It passes with the placeholder and with a built dashboard.
func TestDashboardAssetsAreServedAsTheyAre(t *testing.T) {
	t.Parallel()
	caller := startService(t, nil).newCaller(t)

	home := caller.request("GET", "/", nil)
	stylesheet := regexp.MustCompile(`href="(/[^"]+\.css)"`).FindSubmatch(home.body)
	if stylesheet == nil {
		t.Fatalf("home page = %q, want it to use a stylesheet", home.body)
	}
	asset := string(stylesheet[1])
	want, err := os.ReadFile(filepath.Join("..", "dashboard", "dist", asset))
	if errors.Is(err, fs.ErrNotExist) {
		want, err = os.ReadFile(filepath.Join("..", "dashboard", "placeholder", asset))
	}
	if err != nil {
		t.Fatal(err)
	}

	res := caller.request("GET", asset, nil)
	res.wantStatus(http.StatusOK)
	if got := res.header.Get("Content-Type"); !strings.HasPrefix(got, "text/css") {
		t.Errorf("Content-Type = %q, want text/css", got)
	}
	if !bytes.Equal(res.body, want) {
		t.Errorf("GET %s = %q, want %q", asset, res.body, want)
	}
}

func TestUnknownPathsReturnDashboardFallbackPage(t *testing.T) {
	t.Parallel()
	caller := startService(t, nil).newCaller(t)
	for _, path := range []string{"/mailboxes", "/mailboxes/qa/messages", "/clients/", "/missing.js", "/apiary"} {
		res := caller.request("GET", path, nil)
		res.wantStatus(http.StatusOK)
		if !strings.Contains(string(res.body), "Mail Poller") {
			t.Errorf("GET %s = %q, want the fallback page", path, res.body)
		}
	}
}

func TestDashboardLoadsNothingFromOtherSites(t *testing.T) {
	t.Parallel()
	home := startService(t, nil).newCaller(t).request("GET", "/", nil)

	policy := home.header.Get("Content-Security-Policy")
	for _, rule := range []string{"default-src 'self'", "img-src 'self' data:", "frame-ancestors 'none'"} {
		if !strings.Contains(policy, rule) {
			t.Errorf("Content-Security-Policy = %q, want it to have %q", policy, rule)
		}
	}
	if got := home.header.Get("Referrer-Policy"); got != "no-referrer" {
		t.Errorf("Referrer-Policy = %q, want no-referrer", got)
	}
}
