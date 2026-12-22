package service_test

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"log/slog"
	"maps"
	"net/http"
	"net/http/cookiejar"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/yhagus/mail-poller/internal/config"
	"github.com/yhagus/mail-poller/internal/service"
)

// Invented secrets, used only by these tests.
const (
	testPassword      = "correct-horse-battery"
	testEncryptionKey = "dGVzdC1vbmx5LWtleS0wMTIzNDU2Nzg5YWJjZGVmISE=" // 32 bytes
)

// testService is the real service, listening on a loopback port with its own
// SQLite file and a clock that moves only when the test advances it.
type testService struct {
	t        *testing.T
	clock    *testClock
	console  *testConsole
	dataPath string
	env      map[string]string
	running  *service.Service
	// transport holds the connections of every caller.
	transport *http.Transport
}

// startService starts the service with valid settings, changed by env, and
// stops it when the test ends. An empty value in env unsets that setting.
func startService(t *testing.T, env map[string]string) *testService {
	t.Helper()
	dataPath := filepath.Join(t.TempDir(), "mail-poller.db")
	s := &testService{
		t:         t,
		clock:     &testClock{now: time.Date(2026, 1, 2, 3, 4, 5, 0, time.UTC)},
		console:   &testConsole{t: t},
		dataPath:  dataPath,
		env:       testEnv(dataPath, env),
		transport: &http.Transport{},
	}
	s.start()
	t.Cleanup(s.stop)
	return s
}

// restart stops the service and starts it again on the same data file. Callers
// made before the restart keep their cookies and talk to the new instance.
func (s *testService) restart() {
	s.t.Helper()
	s.stop()
	s.start()
}

func (s *testService) start() {
	s.t.Helper()
	running, err := startWithEnv(s.t, s.env, service.Options{
		Logger: slog.New(slog.NewTextHandler(s.console, nil)),
		Now:    s.clock.Now,
		After:  s.clock.After,
	})
	if err != nil {
		s.t.Fatalf("start service: %v", err)
	}
	s.running = running
}

func (s *testService) stop() {
	s.t.Helper()
	if s.running == nil {
		return
	}
	// Parallel requests can leave spare connections that never carried a request.
	// Shutdown would wait five seconds for each of those to send one.
	s.transport.CloseIdleConnections()
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	if err := s.running.Shutdown(ctx); err != nil {
		s.t.Errorf("stop service: %v", err)
	}
	s.running = nil
}

// testEnv returns valid settings with overrides applied on top.
func testEnv(dataPath string, overrides map[string]string) map[string]string {
	env := map[string]string{
		"MAIL_POLLER_ADMIN_PASSWORD": testPassword,
		"MAIL_POLLER_ENCRYPTION_KEY": testEncryptionKey,
		"MAIL_POLLER_LISTEN_ADDR":    "127.0.0.1:0",
		"MAIL_POLLER_DATA_PATH":      dataPath,
	}
	maps.Copy(env, overrides)
	return env
}

// startWithEnv starts the service the way main does, reading settings from env.
func startWithEnv(t *testing.T, env map[string]string, opts service.Options) (*service.Service, error) {
	t.Helper()
	cfg, err := config.Load(func(name string) string { return env[name] })
	if err != nil {
		return nil, err
	}
	return service.Start(t.Context(), cfg, opts)
}

// systemOptions are the options main uses, except that the console is the test's
// output.
func systemOptions(t *testing.T) service.Options {
	return service.Options{
		Logger: slog.New(slog.NewTextHandler(t.Output(), nil)),
		Now:    time.Now,
		After:  time.After,
	}
}

// startError starts the service with settings it should refuse and returns the
// error an operator would see.
func startError(t *testing.T, env map[string]string) string {
	t.Helper()
	env = testEnv(filepath.Join(t.TempDir(), "mail-poller.db"), env)
	running, err := startWithEnv(t, env, systemOptions(t))
	if err == nil {
		if err := running.Shutdown(t.Context()); err != nil {
			t.Errorf("stop service: %v", err)
		}
		t.Fatal("service started, want it to refuse")
	}
	return err.Error()
}

// testClock is a clock that moves only when advanced.
type testClock struct {
	mu     sync.Mutex
	now    time.Time
	timers []testTimer // Those that haven't fired yet.
}

type testTimer struct {
	at    time.Time
	fires chan time.Time
}

func (c *testClock) Now() time.Time {
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.now
}

// After returns a channel that delivers once the clock has been advanced by d.
func (c *testClock) After(d time.Duration) <-chan time.Time {
	c.mu.Lock()
	defer c.mu.Unlock()
	timer := testTimer{at: c.now.Add(d), fires: make(chan time.Time, 1)}
	c.timers = append(c.timers, timer)
	return timer.fires
}

func (c *testClock) Advance(d time.Duration) {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.now = c.now.Add(d)
	c.timers = slices.DeleteFunc(c.timers, func(timer testTimer) bool {
		if timer.at.After(c.now) {
			return false
		}
		timer.fires <- c.now
		return true
	})
}

// waitForTimer waits until the service is waiting for the clock. The work that the
// last Advance started in the background is done by then.
func (c *testClock) waitForTimer(t *testing.T) {
	t.Helper()
	for deadline := time.Now().Add(10 * time.Second); time.Now().Before(deadline); time.Sleep(time.Millisecond) {
		c.mu.Lock()
		waiting := len(c.timers) > 0
		c.mu.Unlock()
		if waiting {
			return
		}
	}
	t.Fatal("the service isn't waiting for the clock")
}

// waitForTimerIn waits until the service is waiting for exactly d from now, as a Poll
// does between two checks. Other work of the service can be waiting too.
func (c *testClock) waitForTimerIn(t *testing.T, d time.Duration) {
	t.Helper()
	c.waitForTimersIn(t, 1, d)
}

// waitForTimersIn is waitForTimerIn for several Polls at once.
func (c *testClock) waitForTimersIn(t *testing.T, count int, d time.Duration) {
	t.Helper()
	for deadline := time.Now().Add(10 * time.Second); time.Now().Before(deadline); time.Sleep(time.Millisecond) {
		waiting := 0
		c.mu.Lock()
		for _, timer := range c.timers {
			if timer.at.Equal(c.now.Add(d)) {
				waiting++
			}
		}
		c.mu.Unlock()
		if waiting >= count {
			return
		}
	}
	t.Fatalf("the service isn't waiting for the clock to advance by %v", d)
}

// testConsole keeps what the service logs, and shows it in the test's output.
type testConsole struct {
	t    *testing.T
	mu   sync.Mutex
	text strings.Builder
}

func (c *testConsole) Write(p []byte) (int, error) {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.text.Write(p)
	return c.t.Output().Write(p)
}

func (c *testConsole) String() string {
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.text.String()
}

// apiCaller calls the API and keeps cookies between requests, as a browser does.
// It doesn't follow redirects, so tests see them. Its failures count against the
// test it was made for, so a subtest makes its own.
type apiCaller struct {
	t       *testing.T
	service *testService
	http    *http.Client
}

// newCaller returns a caller with no session.
func (s *testService) newCaller(t *testing.T) *apiCaller {
	t.Helper()
	jar, err := cookiejar.New(nil)
	if err != nil {
		t.Fatalf("create cookie jar: %v", err)
	}
	return &apiCaller{t: t, service: s, http: &http.Client{
		Transport:     s.transport,
		Jar:           jar,
		Timeout:       10 * time.Second,
		CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse },
	}}
}

// request sends body as JSON, or no body when it is nil. Each edit can change
// the request before it is sent, for example to add a header.
func (c *apiCaller) request(method, path string, body any, edits ...func(*http.Request)) response {
	c.t.Helper()
	res, err := c.send(method, path, body, edits...)
	if err != nil {
		c.t.Fatalf("%s %s: %v", method, path, err)
	}
	return res
}

// send is request for goroutines a test starts, which must not end the test: it
// returns the error instead.
func (c *apiCaller) send(method, path string, body any, edits ...func(*http.Request)) (response, error) {
	var payload io.Reader
	if body != nil {
		encoded, err := json.Marshal(body)
		if err != nil {
			return response{}, err
		}
		payload = bytes.NewReader(encoded)
	}
	req, err := http.NewRequestWithContext(c.t.Context(), method, "http://"+c.service.running.Addr()+path, payload)
	if err != nil {
		return response{}, err
	}
	if body != nil {
		req.Header.Set("Content-Type", "application/json")
	}
	for _, edit := range edits {
		edit(req)
	}

	res, err := c.http.Do(req)
	if err != nil {
		return response{}, err
	}
	defer res.Body.Close()
	content, err := io.ReadAll(res.Body)
	if err != nil {
		return response{}, fmt.Errorf("read response: %w", err)
	}
	return response{
		t:       c.t,
		request: method + " " + path,
		status:  res.StatusCode,
		header:  res.Header,
		cookies: res.Cookies(),
		body:    content,
	}, nil
}

// response is an API response with its body already read.
type response struct {
	t       *testing.T
	request string
	status  int
	header  http.Header
	cookies []*http.Cookie
	body    []byte
}

func (r response) wantStatus(status int) {
	r.t.Helper()
	if r.status != status {
		r.t.Fatalf("%s: status = %d, want %d; body: %s", r.request, r.status, status, r.body)
	}
}

// decode reads the JSON body into target.
func (r response) decode(target any) {
	r.t.Helper()
	if got := r.header.Get("Content-Type"); got != "application/json" {
		r.t.Errorf("%s: Content-Type = %q, want application/json", r.request, got)
	}
	if err := json.Unmarshal(r.body, target); err != nil {
		r.t.Fatalf("%s: decode %q: %v", r.request, r.body, err)
	}
}

// wantError checks the status, the shared error shape and the stable code, and
// returns the details, nil when there are none.
func (r response) wantError(status int, code string) map[string]any {
	r.t.Helper()
	r.wantStatus(status)
	var got struct {
		Error struct {
			Code    string         `json:"code"`
			Message string         `json:"message"`
			Details map[string]any `json:"details"`
		} `json:"error"`
	}
	r.decode(&got)
	if got.Error.Code != code {
		r.t.Errorf("%s: error code = %q, want %q", r.request, got.Error.Code, code)
	}
	if got.Error.Message == "" {
		r.t.Errorf("%s: error message is empty", r.request)
	}
	return got.Error.Details
}

// sessionCookie returns the session cookie the response sets.
func (r response) sessionCookie() *http.Cookie {
	r.t.Helper()
	if len(r.cookies) != 1 || r.cookies[0].Name != "mail_poller_session" {
		r.t.Fatalf("%s: cookies = %v, want only mail_poller_session", r.request, r.cookies)
	}
	return r.cookies[0]
}

// signIn tries password at the sign-in endpoint.
func (c *apiCaller) signIn(password string, edits ...func(*http.Request)) response {
	c.t.Helper()
	return c.request("POST", "/api/v1/admin/session", map[string]string{"password": password}, edits...)
}

// administrator returns a caller that is already signed in.
func (s *testService) administrator(t *testing.T) *apiCaller {
	t.Helper()
	c := s.newCaller(t)
	c.signIn(testPassword).wantStatus(http.StatusOK)
	return c
}
