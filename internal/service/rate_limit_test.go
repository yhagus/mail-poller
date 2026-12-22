package service_test

import (
	"net/http"
	"strconv"
	"testing"
	"time"
)

// forwardedFor adds one X-Forwarded-For header line per value.
func forwardedFor(values ...string) func(*http.Request) {
	return func(r *http.Request) {
		for _, value := range values {
			r.Header.Add("X-Forwarded-For", value)
		}
	}
}

// failUntilLimited sends wrong passwords until the service returns rate_limited,
// and returns that response.
func failUntilLimited(c *testClient, edits ...func(*http.Request)) response {
	t := c.service.t
	t.Helper()
	const plenty = 50
	for range plenty {
		res := c.signIn("wrong-password", edits...)
		if res.status == http.StatusTooManyRequests {
			res.wantError(http.StatusTooManyRequests, "rate_limited")
			return res
		}
		res.wantError(http.StatusUnauthorized, "unauthorized")
	}
	t.Fatalf("still not rate-limited after %d wrong passwords", plenty)
	return response{}
}

func TestRepeatedFailedSignInsAreRateLimited(t *testing.T) {
	t.Parallel()
	s := startService(t, nil)
	admin := s.administrator()
	client := s.client()

	limited := failUntilLimited(client)
	seconds, err := strconv.Atoi(limited.header.Get("Retry-After"))
	if err != nil || seconds <= 0 {
		t.Fatalf("Retry-After = %q, want a positive number of seconds", limited.header.Get("Retry-After"))
	}

	// The right password is refused too, or guessing could simply go on.
	client.signIn(testPassword).wantError(http.StatusTooManyRequests, "rate_limited")
	admin.request("GET", sessionPath, nil).wantStatus(http.StatusOK)

	s.clock.Advance(time.Duration(seconds)*time.Second - time.Second)
	client.signIn(testPassword).wantError(http.StatusTooManyRequests, "rate_limited")
	s.clock.Advance(time.Second)
	client.signIn(testPassword).wantStatus(http.StatusOK)
}

func TestSuccessfulSignInsAreNotRateLimited(t *testing.T) {
	t.Parallel()
	client := startService(t, nil).client()
	for range 50 {
		client.signIn(testPassword).wantStatus(http.StatusOK)
	}
}

func TestForwardedAddressFromUntrustedSourceIsIgnored(t *testing.T) {
	t.Parallel()
	client := startService(t, map[string]string{"MAIL_POLLER_TRUSTED_PROXIES": "192.0.2.1"}).client()

	failUntilLimited(client, forwardedFor("203.0.113.1"))

	client.signIn(testPassword, forwardedFor("203.0.113.2")).wantError(http.StatusTooManyRequests, "rate_limited")
	client.signIn(testPassword).wantError(http.StatusTooManyRequests, "rate_limited")
}

func TestSourceAddressBehindTrustedProxies(t *testing.T) {
	t.Parallel()
	client := startService(t, map[string]string{
		"MAIL_POLLER_TRUSTED_PROXIES": "127.0.0.1, 10.0.0.0/8",
	}).client()
	failUntilLimited(client, forwardedFor("203.0.113.1"))
	failUntilLimited(client, forwardedFor("2001:db8:0:1::1"))

	tests := map[string]struct {
		forwarded   []string
		wantLimited bool
	}{
		"same address":                      {[]string{"203.0.113.1"}, true},
		"same address, forged entry before": {[]string{"198.51.100.7, 203.0.113.1"}, true},
		"same address, forged header line":  {[]string{"198.51.100.7", "203.0.113.1"}, true},
		"same address, garbage before":      {[]string{"unknown, 203.0.113.1"}, true},
		"same address, two proxies":         {[]string{"203.0.113.1, 10.1.2.3"}, true},
		"same address, with port":           {[]string{"203.0.113.1:4711"}, true},
		"same address, IPv6 notation":       {[]string{"::ffff:203.0.113.1"}, true},
		"same IPv6 network":                 {[]string{"2001:db8:0:1::2"}, true},
		"other IPv6 network":                {[]string{"2001:db8:0:2::1"}, false},
		"other address":                     {[]string{"203.0.113.2"}, false},
		"other address, forged entry":       {[]string{"203.0.113.1, 203.0.113.2"}, false},
		"no forwarded address":              {nil, false},
	}
	for name, tt := range tests {
		t.Run(name, func(t *testing.T) {
			want := http.StatusOK
			if tt.wantLimited {
				want = http.StatusTooManyRequests
			}
			client.signIn(testPassword, forwardedFor(tt.forwarded...)).wantStatus(want)
		})
	}
}
