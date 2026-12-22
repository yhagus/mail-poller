package service_test

import (
	"bytes"
	"net/http"
	"os"
	"path/filepath"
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

func TestDashboardAssetsAreServedAsTheyAre(t *testing.T) {
	t.Parallel()
	caller := startService(t, nil).newCaller(t)
	const asset = "/placeholder.css"
	want, err := os.ReadFile(filepath.Join("..", "dashboard", "files", asset))
	if err != nil {
		t.Fatal(err)
	}

	if home := caller.request("GET", "/", nil); !strings.Contains(string(home.body), asset) {
		t.Errorf("home page = %q, want it to use %s", home.body, asset)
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
