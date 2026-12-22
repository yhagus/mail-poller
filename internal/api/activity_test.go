package api

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
	"time"

	"github.com/yhagus/mail-poller/internal/config"
	"github.com/yhagus/mail-poller/internal/store"
)

// These tests use the package directly, because they are about handlers that
// record their action, whatever the action is.

const testPassword = "correct-horse-battery" // Invented.

// recordingAPI is an API whose clock the test sets, with one more endpoint: a
// Client's action called "test".
type recordingAPI struct {
	*API
	t       *testing.T
	clock   time.Time
	console bytes.Buffer
}

func newRecordingAPI(t *testing.T, action handler) *recordingAPI {
	t.Helper()
	dataStore, err := store.Open(t.Context(), filepath.Join(t.TempDir(), "mail-poller.db"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		if err := dataStore.Close(); err != nil {
			t.Error(err)
		}
	})
	a := &recordingAPI{t: t, clock: time.Date(2026, 1, 2, 3, 4, 5, 0, time.UTC)}
	logger := slog.New(slog.NewTextHandler(&a.console, nil))
	a.API = New(config.Config{AdminPassword: config.Secret(testPassword)}, dataStore, nil, nil, nil, logger, func() time.Time { return a.clock })
	a.route("/api/v1/test", methods{http.MethodPost: a.record(actorClient, "test", action)})
	return a
}

// act calls the test endpoint.
func (a *recordingAPI) act(ctx context.Context) *httptest.ResponseRecorder {
	res := httptest.NewRecorder()
	a.ServeHTTP(res, httptest.NewRequestWithContext(ctx, http.MethodPost, "/api/v1/test", nil))
	return res
}

// wantOneEntry checks that the Activity log has one entry for the test endpoint,
// with these fields among others.
func (a *recordingAPI) wantOneEntry(want map[string]any) {
	a.t.Helper()
	signIn := httptest.NewRequest(http.MethodPost, "/api/v1/admin/session", strings.NewReader(`{"password":"`+testPassword+`"}`))
	signIn.Header.Set("Content-Type", "application/json")
	signedIn := httptest.NewRecorder()
	a.ServeHTTP(signedIn, signIn)
	list := httptest.NewRequest(http.MethodGet, "/api/v1/admin/activity", nil)
	for _, cookie := range signedIn.Result().Cookies() {
		list.AddCookie(cookie)
	}
	res := httptest.NewRecorder()
	a.ServeHTTP(res, list)

	var page struct {
		Entries []map[string]any `json:"entries"`
	}
	if err := json.Unmarshal(res.Body.Bytes(), &page); err != nil {
		a.t.Fatalf("decode %s: %v", res.Body, err)
	}
	var got []map[string]any
	for _, entry := range page.Entries {
		if entry["action"] == "test" {
			got = append(got, entry)
		}
	}
	if len(got) != 1 {
		a.t.Fatalf("Activity log = %s, want one entry for the test action", res.Body)
	}
	for field, value := range want {
		if !reflect.DeepEqual(got[0][field], value) {
			a.t.Errorf("%s = %v, want %v", field, got[0][field], value)
		}
	}
}

func TestHandlerAddsDetailsToItsEntry(t *testing.T) {
	t.Parallel()
	var a *recordingAPI
	a = newRecordingAPI(t, func(w http.ResponseWriter, r *http.Request) error {
		entry := activityOf(r)
		entry.setClient("client-1", "Rina")
		entry.setMailbox("signup-tests")
		entry.setFilter("recipient", "new+1@example.com")
		entry.setFilter("subject", "")
		entry.setFilter("timeoutSeconds", 0)
		a.clock = a.clock.Add(90*time.Second + 250*time.Millisecond)
		w.WriteHeader(http.StatusNoContent)
		return nil
	})

	a.act(t.Context())

	a.wantOneEntry(map[string]any{
		"actor":      "client",
		"client":     map[string]any{"clientId": "client-1", "name": "Rina"},
		"mailbox":    "signup-tests",
		"filters":    map[string]any{"recipient": "new+1@example.com", "timeoutSeconds": 0.0},
		"outcome":    "ok",
		"time":       "2026-01-02T03:05:35.25Z",
		"durationMs": 90_250.0,
	})
}

func TestEntryIsSavedWhenTheCallerLeaves(t *testing.T) {
	t.Parallel()
	ctx, leave := context.WithCancel(t.Context())
	a := newRecordingAPI(t, func(_ http.ResponseWriter, r *http.Request) error {
		activityOf(r).setMailbox("signup-tests")
		leave()
		<-r.Context().Done()
		return fmt.Errorf("wait for a Message: %w", r.Context().Err())
	})

	a.act(ctx)

	a.wantOneEntry(map[string]any{"outcome": "caller_disconnected", "mailbox": "signup-tests"})
	if a.console.Len() > 0 {
		t.Errorf("console = %s, want nothing: a caller that leaves is not a fault", &a.console)
	}
}

func TestEntryHoldsTheErrorCodeTheCallerGets(t *testing.T) {
	t.Parallel()
	tests := map[string]struct {
		err  error
		want string
	}{
		"API error":   {fmt.Errorf("poll: %w", rateLimited(time.Minute)), "rate_limited"},
		"other error": {errors.New("no such host"), "internal_error"},
	}
	for name, tt := range tests {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			a := newRecordingAPI(t, func(http.ResponseWriter, *http.Request) error { return tt.err })

			res := a.act(t.Context())

			if !strings.Contains(res.Body.String(), `"`+tt.want+`"`) {
				t.Errorf("response = %s, want the code %s", res.Body, tt.want)
			}
			a.wantOneEntry(map[string]any{"outcome": tt.want})
		})
	}
}

func TestEntryIsSavedWhenTheHandlerPanics(t *testing.T) {
	t.Parallel()
	a := newRecordingAPI(t, func(http.ResponseWriter, *http.Request) error { panic("broken") })

	func() {
		defer func() {
			if recover() == nil {
				t.Error("the panic didn't reach the server, which logs it")
			}
		}()
		a.act(t.Context())
	}()

	a.wantOneEntry(map[string]any{"outcome": "internal_error"})
}
