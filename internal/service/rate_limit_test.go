package service_test

import (
	"fmt"
	"maps"
	"net/http"
	"strconv"
	"strings"
	"sync"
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
func failUntilLimited(c *apiCaller, edits ...func(*http.Request)) response {
	c.t.Helper()
	const plenty = 50
	for range plenty {
		res := c.signIn("wrong-password", edits...)
		if res.status == http.StatusTooManyRequests {
			res.wantError(http.StatusTooManyRequests, "rate_limited")
			return res
		}
		res.wantError(http.StatusUnauthorized, "unauthorized")
	}
	c.t.Fatalf("still not rate-limited after %d wrong passwords", plenty)
	return response{}
}

func TestRepeatedFailedSignInsAreRateLimited(t *testing.T) {
	t.Parallel()
	s := startService(t, nil)
	admin := s.administrator(t)
	caller := s.newCaller(t)

	limited := failUntilLimited(caller)
	seconds, err := strconv.Atoi(limited.header.Get("Retry-After"))
	if err != nil || seconds <= 0 {
		t.Fatalf("Retry-After = %q, want a positive number of seconds", limited.header.Get("Retry-After"))
	}

	// The right password is refused too, or guessing could simply go on.
	caller.signIn(testPassword).wantError(http.StatusTooManyRequests, "rate_limited")
	admin.request("GET", sessionPath, nil).wantStatus(http.StatusOK)

	s.clock.Advance(time.Duration(seconds)*time.Second - time.Second)
	caller.signIn(testPassword).wantError(http.StatusTooManyRequests, "rate_limited")
	s.clock.Advance(time.Second)
	caller.signIn(testPassword).wantStatus(http.StatusOK)
}

func TestSuccessfulSignInsAreNotRateLimited(t *testing.T) {
	t.Parallel()
	caller := startService(t, nil).newCaller(t)
	for range 50 {
		caller.signIn(testPassword).wantStatus(http.StatusOK)
	}
}

func TestSimultaneousWrongPasswordsStayWithinTheLimit(t *testing.T) {
	t.Parallel()
	const limit, guesses, sources = 10, 40, 25
	s := startService(t, map[string]string{"MAIL_POLLER_TRUSTED_PROXIES": "127.0.0.1"})
	caller := s.newCaller(t)
	// A long guess takes longer to compare, which gives the others time to get in
	// between the check and the count.
	guess := strings.Repeat("x", 60_000)

	for i := range sources {
		from := forwardedFor(fmt.Sprintf("203.0.113.%d", i+1))
		statuses := signInTogether(caller, guesses, guess, from)
		want := map[int]int{http.StatusUnauthorized: limit, http.StatusTooManyRequests: guesses - limit}
		if !maps.Equal(statuses, want) {
			t.Errorf("source %d: responses by status = %v, want %v", i+1, statuses, want)
		}
	}
}

func TestSuccessfulSignInsLeaveTheFailureCountAlone(t *testing.T) {
	t.Parallel()
	const limit, signIns = 10, 12
	caller := startService(t, nil).newCaller(t)
	for range limit - 1 {
		caller.signIn("wrong-password").wantError(http.StatusUnauthorized, "unauthorized")
	}

	statuses := signInTogether(caller, signIns, testPassword)
	if want := map[int]int{http.StatusOK: signIns}; !maps.Equal(statuses, want) {
		t.Errorf("responses by status = %v, want %v", statuses, want)
	}

	caller.signIn("wrong-password").wantError(http.StatusUnauthorized, "unauthorized")
	caller.signIn("wrong-password").wantError(http.StatusTooManyRequests, "rate_limited")
}

// signInTogether sends count sign-ins at the same time and returns how many
// responses had each status.
func signInTogether(c *apiCaller, count int, password string, edits ...func(*http.Request)) map[int]int {
	c.t.Helper()
	var (
		wg       sync.WaitGroup
		mu       sync.Mutex
		statuses = map[int]int{}
		start    = make(chan struct{})
	)
	for range count {
		wg.Go(func() {
			<-start
			res, err := c.send("POST", sessionPath, map[string]string{"password": password}, edits...)
			if err != nil {
				c.t.Errorf("sign in: %v", err)
				return
			}
			mu.Lock()
			defer mu.Unlock()
			statuses[res.status]++
		})
	}
	close(start)
	wg.Wait()
	return statuses
}

func TestForwardedAddressFromUntrustedSourceIsIgnored(t *testing.T) {
	t.Parallel()
	caller := startService(t, map[string]string{"MAIL_POLLER_TRUSTED_PROXIES": "192.0.2.1"}).newCaller(t)

	failUntilLimited(caller, forwardedFor("203.0.113.1"))

	caller.signIn(testPassword, forwardedFor("203.0.113.2")).wantError(http.StatusTooManyRequests, "rate_limited")
	caller.signIn(testPassword).wantError(http.StatusTooManyRequests, "rate_limited")
}

func TestSourceAddressBehindTrustedProxies(t *testing.T) {
	t.Parallel()
	s := startService(t, map[string]string{"MAIL_POLLER_TRUSTED_PROXIES": "127.0.0.1, 10.0.0.0/8"})
	guesser := s.newCaller(t)
	failUntilLimited(guesser, forwardedFor("203.0.113.1"))
	failUntilLimited(guesser, forwardedFor("2001:db8:0:1::1"))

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
			s.newCaller(t).signIn(testPassword, forwardedFor(tt.forwarded...)).wantStatus(want)
		})
	}
}
