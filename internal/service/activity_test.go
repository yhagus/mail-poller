package service_test

import (
	"encoding/json"
	"fmt"
	"net/http"
	"net/url"
	"reflect"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/yhagus/mail-poller/internal/store"
)

const activityPath = "/api/v1/admin/activity"

// activityPage is one page of the Activity log.
type activityPage struct {
	Entries    []activityEntry `json:"entries"`
	NextCursor *string         `json:"nextCursor"`
}

type activityEntry struct {
	ID            int64           `json:"id"`
	Time          time.Time       `json:"time"`
	Actor         string          `json:"actor"`
	Client        *activityClient `json:"client"`
	Action        string          `json:"action"`
	Mailbox       *string         `json:"mailbox"`
	Filters       map[string]any  `json:"filters"`
	Outcome       string          `json:"outcome"`
	DurationMs    int64           `json:"durationMs"`
	SourceAddress string          `json:"sourceAddress"`
}

type activityClient struct {
	ClientID string `json:"clientId"`
	Name     string `json:"name"`
}

// activity reads a page of the Activity log. query is empty or starts with "?".
func (c *apiCaller) activity(query string) activityPage {
	c.t.Helper()
	res := c.request("GET", activityPath+query, nil)
	res.wantStatus(http.StatusOK)
	var page activityPage
	res.decode(&page)
	return page
}

func TestSignInsAndSignOutsAreRecorded(t *testing.T) {
	t.Parallel()
	s := startService(t, map[string]string{"MAIL_POLLER_TRUSTED_PROXIES": "127.0.0.1"})
	admin := s.newCaller(t)
	from := forwardedFor("203.0.113.7")

	admin.signIn("wrong-password", from).wantStatus(http.StatusUnauthorized)
	admin.signIn("", from).wantStatus(http.StatusBadRequest)
	admin.signIn(testPassword, from).wantStatus(http.StatusOK)
	admin.request("DELETE", sessionPath, nil, from).wantStatus(http.StatusNoContent)

	admin.signIn(testPassword).wantStatus(http.StatusOK)
	res := admin.request("GET", activityPath, nil)
	res.wantStatus(http.StatusOK)
	var got struct {
		Entries []map[string]any `json:"entries"`
	}
	res.decode(&got)
	for _, entry := range got.Entries {
		if id, ok := entry["id"].(float64); !ok || id <= 0 {
			t.Errorf("id = %v, want a positive number", entry["id"])
		}
		delete(entry, "id")
	}

	var want []map[string]any
	err := json.Unmarshal([]byte(`[
		{"action": "sign_in",  "outcome": "ok",              "sourceAddress": "127.0.0.1",
			"time": "2026-01-02T03:04:05Z", "actor": "administrator", "client": null, "mailbox": null, "filters": null, "durationMs": 0},
		{"action": "sign_out", "outcome": "ok",              "sourceAddress": "203.0.113.7",
			"time": "2026-01-02T03:04:05Z", "actor": "administrator", "client": null, "mailbox": null, "filters": null, "durationMs": 0},
		{"action": "sign_in",  "outcome": "ok",              "sourceAddress": "203.0.113.7",
			"time": "2026-01-02T03:04:05Z", "actor": "administrator", "client": null, "mailbox": null, "filters": null, "durationMs": 0},
		{"action": "sign_in",  "outcome": "invalid_request", "sourceAddress": "203.0.113.7",
			"time": "2026-01-02T03:04:05Z", "actor": "administrator", "client": null, "mailbox": null, "filters": null, "durationMs": 0},
		{"action": "sign_in",  "outcome": "unauthorized",    "sourceAddress": "203.0.113.7",
			"time": "2026-01-02T03:04:05Z", "actor": "administrator", "client": null, "mailbox": null, "filters": null, "durationMs": 0}
	]`), &want)
	if err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(got.Entries, want) {
		t.Errorf("entries = %s, want %v", res.body, want)
	}
}

func TestActivityLogNeedsASession(t *testing.T) {
	t.Parallel()
	s := startService(t, nil)
	s.newCaller(t).request("GET", activityPath, nil).wantError(http.StatusUnauthorized, "unauthorized")
	s.newCaller(t).request("DELETE", sessionPath, nil).wantError(http.StatusUnauthorized, "unauthorized")

	// Neither request had a session, so neither is an administrator's action.
	if got := s.administrator(t).activity(""); len(got.Entries) != 1 || got.Entries[0].Action != "sign_in" {
		t.Errorf("entries = %+v, want only the sign-in", got.Entries)
	}
}

func TestReadingTheActivityLogIsRecorded(t *testing.T) {
	t.Parallel()
	admin := startService(t, nil).administrator(t)
	if got := admin.activity("").Entries; len(got) != 1 || got[0].Action != "sign_in" {
		t.Errorf("entries = %+v, want only the sign-in, because the request itself hasn't ended", got)
	}
	admin.activity("?client=Rina&mailbox=signup&action=poll&outcome=ok" +
		"&from=2026-01-01T19:00:00%2B07:00&to=2026-01-03T00:00:00Z&limit=10&cursor=1")
	admin.request("GET", activityPath+"?mailbox=signup&limit=0", nil).wantError(http.StatusBadRequest, "invalid_request")

	type summary struct {
		Actor, Outcome string
		Filters        map[string]any
	}
	var got []summary
	for _, entry := range admin.activity("?action=activity_list").Entries {
		got = append(got, summary{entry.Actor, entry.Outcome, entry.Filters})
	}
	want := []summary{
		{"administrator", "invalid_request", nil},
		{"administrator", "ok", map[string]any{
			"client": "Rina", "mailbox": "signup", "action": "poll", "outcome": "ok",
			"from": "2026-01-01T12:00:00Z", "to": "2026-01-03T00:00:00Z",
		}},
		{"administrator", "ok", nil},
	}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("entries = %+v, want %+v", got, want)
	}
}

func TestFailureToSaveAnEntryIsLoggedAndKeepsTheResponse(t *testing.T) {
	t.Parallel()
	s := startService(t, nil)
	dropAllTables(t, s.dataPath)

	s.newCaller(t).signIn("wrong-password").wantError(http.StatusUnauthorized, "unauthorized")

	if got := s.console.String(); !strings.Contains(got, "sign_in") {
		t.Errorf("console = %q, want it to report the entry that wasn't saved", got)
	}
}

func TestActivityLogAndConsoleHoldNoSecrets(t *testing.T) {
	t.Parallel()
	const guess = "guessed-password"
	s := startService(t, nil)
	admin := s.newCaller(t)
	admin.signIn(guess).wantStatus(http.StatusUnauthorized)
	admin.request("POST", sessionPath, []string{guess}).wantStatus(http.StatusBadRequest)
	admin.request("POST", sessionPath, map[string]string{"password": testPassword, guess: "x"}).wantStatus(http.StatusBadRequest)
	ended := admin.signIn(testPassword).sessionCookie()
	admin.request("DELETE", sessionPath, nil).wantStatus(http.StatusNoContent)
	current := admin.signIn(testPassword).sessionCookie()

	log := admin.request("GET", activityPath, nil)
	log.wantStatus(http.StatusOK)
	dropAllTables(t, s.dataPath) // Makes the service report errors on the console.
	admin.signIn(guess).wantStatus(http.StatusUnauthorized)
	admin.signIn(testPassword).wantStatus(http.StatusInternalServerError)

	for name, text := range map[string]string{"Activity log": string(log.body), "console": s.console.String()} {
		if !strings.Contains(text, "sign_in") {
			t.Errorf("%s = %q, want it to mention the sign-ins", name, text)
		}
		for _, secret := range []string{guess, testPassword, ended.Value, current.Value} {
			if strings.Contains(text, secret) {
				t.Errorf("%s contains the secret %q", name, secret)
			}
		}
	}
}

// seedActivity adds entries to the data file of the running service, so that a test can
// choose everything in them. The oldest comes first.
func (s *testService) seedActivity(entries ...store.ActivityEntry) {
	s.t.Helper()
	dataStore, err := store.Open(s.t.Context(), s.dataPath)
	if err != nil {
		s.t.Fatal(err)
	}
	defer dataStore.Close()
	for _, entry := range entries {
		if err := dataStore.AddActivity(s.t.Context(), entry); err != nil {
			s.t.Fatal(err)
		}
	}
}

func TestActivityLogIsFiltered(t *testing.T) {
	t.Parallel()
	s := startService(t, nil)
	admin := s.administrator(t)
	at := func(minutes int) time.Time { return time.Date(2026, 1, 1, 12, minutes, 0, 0, time.UTC) }
	// The two Clients have the same name. Mailbox names tell the entries apart.
	s.seedActivity(
		store.ActivityEntry{EndedAt: at(0), Actor: "client", ClientID: "client-1", ClientName: "Rina", Action: "poll", Mailbox: "signup", Outcome: "ok"},
		store.ActivityEntry{EndedAt: at(1), Actor: "client", ClientID: "client-2", ClientName: "Rina", Action: "poll", Mailbox: "billing", Outcome: "poll_timeout"},
		store.ActivityEntry{EndedAt: at(2), Actor: "client", ClientID: "client-3", ClientName: "Budi", Action: "bookmark_create", Mailbox: "signup", Outcome: "ok"},
		store.ActivityEntry{EndedAt: at(3), Actor: "administrator", Action: "mailbox_test", Mailbox: "reset", Outcome: "mailbox_unreachable"},
	)
	tests := map[string]struct {
		query string
		want  []string // "minute action"
	}{
		"Client ID":              {"?client=client-1", []string{"0 poll"}},
		"Client name":            {"?client=Rina", []string{"1 poll", "0 poll"}},
		"Mailbox":                {"?mailbox=signup", []string{"2 bookmark_create", "0 poll"}},
		"action":                 {"?action=poll", []string{"1 poll", "0 poll"}},
		"outcome":                {"?outcome=mailbox_unreachable", []string{"3 mailbox_test"}},
		"from is included":       {"?from=2026-01-01T12:02:00Z&action=bookmark_create", []string{"2 bookmark_create"}},
		"to is excluded":         {"?to=2026-01-01T12:02:00Z", []string{"1 poll", "0 poll"}},
		"time zone offset":       {"?to=2026-01-01T19:01:00%2B07:00", []string{"0 poll"}},
		"all of them":            {"?client=Rina&mailbox=billing&action=poll&outcome=poll_timeout&from=2026-01-01T12:00:00Z&to=2026-01-01T13:00:00Z", []string{"1 poll"}},
		"filters are combined":   {"?client=Rina&outcome=mailbox_unreachable", nil},
		"no match":               {"?mailbox=sign", nil},
		"empty means not used":   {"?client=&mailbox=&outcome=ok&action=poll&from=&to=&cursor=&limit=", []string{"0 poll"}},
		"nothing is a wild card": {"?mailbox=%25", nil},
		"an unknown action":      {"?action=nothing", nil},
	}
	for name, tt := range tests {
		t.Run(name, func(t *testing.T) {
			var got []string
			caller := *admin
			caller.t = t
			for _, entry := range caller.activity(tt.query).Entries {
				got = append(got, fmt.Sprintf("%d %s", entry.Time.Minute(), entry.Action))
			}
			if !slices.Equal(got, tt.want) {
				t.Errorf("entries for %s = %q, want %q", tt.query, got, tt.want)
			}
		})
	}
}

func TestActivityLogIsPaged(t *testing.T) {
	t.Parallel()
	s := startService(t, nil)
	admin := s.administrator(t)
	poll := func(mailbox string, minutesAgo int) store.ActivityEntry {
		endedAt := s.clock.Now().Add(-time.Duration(minutesAgo) * time.Minute)
		return store.ActivityEntry{EndedAt: endedAt, Actor: "client", Action: "poll", Mailbox: mailbox, Outcome: "ok"}
	}
	// "b" to "d" ended at the same time, and "e" was saved after them although it
	// ended before.
	s.seedActivity(poll("f", 3), poll("d", 1), poll("c", 1), poll("b", 1), poll("e", 2), poll("a", 0))

	var got []string
	query := "?action=poll&limit=2"
	for page := 1; ; page++ {
		log := admin.activity(query)
		var mailboxes string
		for _, entry := range log.Entries {
			mailboxes += *entry.Mailbox
		}
		got = append(got, mailboxes)
		if log.NextCursor == nil || page > 10 {
			break
		}
		query = "?action=poll&limit=2&cursor=" + url.QueryEscape(*log.NextCursor)
		s.seedActivity(poll("new", 0)) // Must not move entries to another page.
	}

	if want := []string{"ab", "cd", "ef"}; !slices.Equal(got, want) {
		t.Errorf("pages = %q, want %q", got, want)
	}
}

func TestActivityLogPageSize(t *testing.T) {
	t.Parallel()
	s := startService(t, nil)
	admin := s.administrator(t)
	entry := store.ActivityEntry{EndedAt: s.clock.Now(), Actor: "client", Action: "poll", Outcome: "ok"}
	s.seedActivity(slices.Repeat([]store.ActivityEntry{entry}, 250)...)

	for query, want := range map[string]int{"": 50, "?limit=1": 1, "?limit=200": 200} {
		if got := len(admin.activity(query).Entries); got != want {
			t.Errorf("%q returned %d entries, want %d", query, got, want)
		}
	}
}

func TestActivityLogRefusesInvalidQueries(t *testing.T) {
	t.Parallel()
	admin := startService(t, nil).administrator(t)
	tests := map[string]string{
		"?limit=0":                          "limit",
		"?limit=201":                        "limit",
		"?limit=ten":                        "limit",
		"?cursor=made-up":                   "cursor",
		"?cursor=0":                         "cursor",
		"?from=yesterday":                   "from",
		"?to=2026-01-02":                    "to",
		"?mailbx=signup":                    "mailbx",
		"?action=sign_in&action=sign_out":   "action",
		"?from=2026-01-02T03:04:05&limit=0": "from",
	}
	for query, field := range tests {
		details := admin.request("GET", activityPath+query, nil).wantError(http.StatusBadRequest, "invalid_request")
		if details["field"] != field {
			t.Errorf("%s: details = %v, want field %q", query, details, field)
		}
	}
	admin.request("GET", activityPath+"?mailbox=%zz", nil).wantError(http.StatusBadRequest, "invalid_request")
}

const sevenDays = 7 * 24 * time.Hour

func TestOldEntriesAreDeletedEveryHour(t *testing.T) {
	t.Parallel()
	s := startService(t, nil)
	s.newCaller(t).signIn("wrong-password").wantStatus(http.StatusUnauthorized)
	s.clock.waitForTimer(t)

	s.clock.Advance(sevenDays)
	s.clock.waitForTimer(t)
	admin := s.administrator(t)
	const signIns = "?action=sign_in"
	if got := len(admin.activity(signIns).Entries); got != 2 {
		t.Errorf("%d entries, want 2: one is exactly 7 days old, and one is new", got)
	}

	s.clock.Advance(time.Hour)
	s.clock.waitForTimer(t)
	if got := admin.activity(signIns).Entries; len(got) != 1 || got[0].Outcome != "ok" {
		t.Errorf("entries = %+v, want only the new one", got)
	}
}

func TestOldEntriesAreDeletedAtStartup(t *testing.T) {
	t.Parallel()
	s := startService(t, nil)
	s.newCaller(t).signIn("wrong-password").wantStatus(http.StatusUnauthorized)
	s.clock.Advance(time.Hour)
	s.newCaller(t).signIn("wrong-password").wantStatus(http.StatusUnauthorized)

	s.stop()
	s.clock.Advance(sevenDays)
	s.start()

	// The new sign-in and the later failed one, which is exactly 7 days old.
	if got := len(s.administrator(t).activity("").Entries); got != 2 {
		t.Errorf("%d entries, want 2", got)
	}
}
