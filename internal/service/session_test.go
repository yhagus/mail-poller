package service_test

import (
	"bytes"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

const sessionPath = "/api/v1/admin/session"

func TestAdministratorSignsInAndOut(t *testing.T) {
	t.Parallel()
	admin := startService(t, nil).client()
	admin.request("GET", sessionPath, nil).wantError(http.StatusUnauthorized, "unauthorized")

	signedIn := admin.signIn(testPassword)
	signedIn.wantStatus(http.StatusOK)
	stolen := signedIn.sessionCookie()
	admin.request("GET", sessionPath, nil).wantStatus(http.StatusOK)

	admin.request("DELETE", sessionPath, nil).wantStatus(http.StatusNoContent)
	admin.request("GET", sessionPath, nil).wantError(http.StatusUnauthorized, "unauthorized")

	// Signing out ends the session itself, not only the browser's cookie.
	replay := func(r *http.Request) { r.AddCookie(stolen) }
	admin.request("GET", sessionPath, nil, replay).wantError(http.StatusUnauthorized, "unauthorized")
}

func TestSignOutLeavesOtherSessions(t *testing.T) {
	t.Parallel()
	s := startService(t, nil)
	laptop, phone := s.administrator(), s.administrator()

	laptop.request("DELETE", sessionPath, nil).wantStatus(http.StatusNoContent)

	phone.request("GET", sessionPath, nil).wantStatus(http.StatusOK)
}

func TestWithoutValidSessionManagementIsRefused(t *testing.T) {
	t.Parallel()
	client := startService(t, nil).client()
	madeUp := func(r *http.Request) {
		r.AddCookie(&http.Cookie{Name: "mail_poller_session", Value: "made-up"})
	}
	basicAuth := func(r *http.Request) { r.SetBasicAuth("admin", testPassword) }

	client.request("GET", sessionPath, nil, madeUp).wantError(http.StatusUnauthorized, "unauthorized")
	client.request("GET", sessionPath, nil, basicAuth).wantError(http.StatusUnauthorized, "unauthorized")
	client.request("DELETE", sessionPath, nil).wantError(http.StatusUnauthorized, "unauthorized")
}

func TestSignInRefusesWrongPassword(t *testing.T) {
	t.Parallel()
	res := startService(t, nil).client().signIn(testPassword + "x")
	res.wantError(http.StatusUnauthorized, "unauthorized")
	if len(res.cookies) != 0 {
		t.Errorf("cookies = %v, want none", res.cookies)
	}
}

func TestSignInRefusesInvalidRequests(t *testing.T) {
	t.Parallel()
	client := startService(t, nil).client()

	details := client.request("POST", sessionPath, map[string]string{}).wantError(http.StatusBadRequest, "invalid_request")
	if details["field"] != "password" {
		t.Errorf(`details = %v, want field "password"`, details)
	}

	bodies := map[string]any{
		"no body":        nil,
		"not an object":  "password",
		"wrong type":     map[string]int{"password": 123456789012},
		"unknown field":  map[string]string{"password": testPassword, "username": "admin"},
		"body too large": map[string]string{"password": strings.Repeat("x", 100_000)},
	}
	for name, body := range bodies {
		t.Run(name, func(t *testing.T) {
			client.request("POST", sessionPath, body).wantError(http.StatusBadRequest, "invalid_request")
		})
	}

	asForm := func(r *http.Request) { r.Header.Set("Content-Type", "text/plain") }
	client.signIn(testPassword, asForm).wantError(http.StatusBadRequest, "invalid_request")
	withCharset := func(r *http.Request) { r.Header.Set("Content-Type", "application/json; charset=utf-8") }
	client.signIn(testPassword, withCharset).wantStatus(http.StatusOK)
}

func TestSessionLastsTwelveHoursAcrossRestarts(t *testing.T) {
	t.Parallel()
	s := startService(t, nil)
	admin := s.client()

	var signedIn, current struct {
		ExpiresAt time.Time `json:"expiresAt"`
	}
	want := s.clock.Now().Add(12 * time.Hour)
	admin.signIn(testPassword).decode(&signedIn)
	if !signedIn.ExpiresAt.Equal(want) {
		t.Errorf("sign-in expiresAt = %v, want %v", signedIn.ExpiresAt, want)
	}

	s.clock.Advance(12*time.Hour - time.Second)
	s.restart()
	res := admin.request("GET", sessionPath, nil)
	res.wantStatus(http.StatusOK)
	res.decode(&current)
	if !current.ExpiresAt.Equal(want) {
		t.Errorf("session expiresAt = %v, want %v", current.ExpiresAt, want)
	}

	s.clock.Advance(time.Second)
	admin.request("GET", sessionPath, nil).wantError(http.StatusUnauthorized, "unauthorized")
}

func TestSessionCookieIsProtected(t *testing.T) {
	t.Parallel()
	client := startService(t, nil).client()
	tests := map[string]struct {
		host       string
		wantSecure bool
	}{
		"public host":            {"poller.example.com", true},
		"public host with port":  {"poller.example.com:8443", true},
		"private address":        {"192.0.2.10:8080", true},
		"looks like localhost":   {"localhost.example.com", true},
		"localhost":              {"localhost:8080", false},
		"loopback address":       {"127.0.0.1:8080", false},
		"IPv6 loopback":          {"[::1]:8080", false},
		"IPv6 loopback, no port": {"[::1]", false},
	}
	for name, tt := range tests {
		t.Run(name, func(t *testing.T) {
			res := client.signIn(testPassword, func(r *http.Request) { r.Host = tt.host })
			res.wantStatus(http.StatusOK)
			cookie := res.sessionCookie()
			if !cookie.HttpOnly || cookie.SameSite != http.SameSiteStrictMode || cookie.Path != "/" || cookie.MaxAge != 12*60*60 {
				t.Errorf("cookie = %v, want HttpOnly, SameSite=Strict, Path=/ and Max-Age of 12 hours", cookie)
			}
			if cookie.Secure != tt.wantSecure {
				t.Errorf("cookie Secure = %t, want %t", cookie.Secure, tt.wantSecure)
			}
		})
	}
}

func TestSessionIsStoredOnlyAsHash(t *testing.T) {
	t.Parallel()
	s := startService(t, nil)
	cookie := s.client().signIn(testPassword).sessionCookie()

	files, err := filepath.Glob(s.dataPath + "*")
	if err != nil || len(files) == 0 {
		t.Fatalf("data files = %v, %v, want at least one", files, err)
	}
	for _, file := range files {
		content, err := os.ReadFile(file)
		if err != nil {
			t.Fatal(err)
		}
		if bytes.Contains(content, []byte(cookie.Value)) {
			t.Errorf("%s contains the session identifier", filepath.Base(file))
		}
	}
}
