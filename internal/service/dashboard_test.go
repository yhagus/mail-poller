package service_test

import (
	"net/http"
	"strings"
	"testing"
)

func TestDashboardFilesAreServed(t *testing.T) {
	t.Parallel()
	client := startService(t, nil).client()

	home := client.request("GET", "/", nil)
	home.wantStatus(http.StatusOK)
	if got := home.header.Get("Content-Type"); !strings.HasPrefix(got, "text/html") {
		t.Errorf("Content-Type = %q, want text/html", got)
	}
	if !strings.Contains(string(home.body), "Mail Poller") {
		t.Errorf("home page = %q, want it to name Mail Poller", home.body)
	}

	client.request("POST", "/", map[string]string{}).wantStatus(http.StatusMethodNotAllowed)
}

func TestUnknownPathsReturnDashboardFallbackPage(t *testing.T) {
	t.Parallel()
	client := startService(t, nil).client()
	for _, path := range []string{"/mailboxes", "/mailboxes/qa/messages", "/clients/", "/missing.js", "/apiary"} {
		res := client.request("GET", path, nil)
		res.wantStatus(http.StatusOK)
		if !strings.Contains(string(res.body), "Mail Poller") {
			t.Errorf("GET %s = %q, want the fallback page", path, res.body)
		}
	}
}
