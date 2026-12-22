package service_test

import (
	"bytes"
	"net/http"
	"reflect"
	"strconv"
	"strings"
	"sync"
	"testing"
	"time"
)

const ownMailboxesPath = "/api/v1/mailboxes"

// ownMailboxes lists the Mailboxes that a Client gets to see with its credentials.
func (c *apiCaller) ownMailboxes(credentials issuedClient) []string {
	c.t.Helper()
	res := c.request("GET", ownMailboxesPath, nil, as(credentials))
	res.wantStatus(http.StatusOK)
	var list struct {
		Mailboxes []map[string]string `json:"mailboxes"`
	}
	res.decode(&list)
	if list.Mailboxes == nil {
		c.t.Errorf("body = %s, want a list", res.body)
	}
	names := []string{}
	for _, m := range list.Mailboxes {
		if len(m) != 1 {
			c.t.Errorf("Mailbox = %v, want only its name", m)
		}
		names = append(names, m["name"])
	}
	return names
}

func TestClientListsOnlyItsOwnMailboxes(t *testing.T) {
	t.Parallel()
	s := startService(t, nil)
	admin, caller := s.administrator(t), s.newCaller(t)
	for _, name := range []string{"signup", "billing", "reset"} {
		admin.createMailbox(name, nil)
	}
	rina := admin.createClient("Rina", "signup", "billing")
	budi := admin.createClient("Budi")
	wantOwn := func(when string, credentials issuedClient, want ...string) {
		t.Helper()
		if got := caller.ownMailboxes(credentials); !reflect.DeepEqual(got, append([]string{}, want...)) {
			t.Errorf("%s: %s's Mailboxes = %q, want %q", when, credentials.Name, got, want)
		}
	}
	wantOwn("at first", rina, "billing", "signup")
	wantOwn("at first", budi)

	// Every change shows in the next request.
	admin.request("PATCH", clientPath(rina.ClientID), map[string]any{"mailboxes": []string{"signup", "reset"}}).wantStatus(http.StatusOK)
	wantOwn("after an edit", rina, "reset", "signup")
	admin.request("PATCH", mailboxPath("reset"), map[string]any{"name": "password"}).wantStatus(http.StatusOK)
	wantOwn("after a rename", rina, "password", "signup")

	admin.request("DELETE", mailboxPath("signup"), nil).wantStatus(http.StatusNoContent)
	wantOwn("after a removal", rina, "password")
	if got, want := admin.client(rina.ClientID).Mailboxes, []string{"password"}; !reflect.DeepEqual(got, want) {
		t.Errorf("Mailboxes after a removal = %q, want %q", got, want)
	}
	admin.createMailbox("signup", nil) // Another Mailbox, which nobody gave to Rina.
	wantOwn("after the name is used again", rina, "password")
}

func TestSecretReplacementAndRevocationWorkAtOnce(t *testing.T) {
	t.Parallel()
	s := startService(t, nil)
	admin, caller := s.administrator(t), s.newCaller(t)
	admin.createMailbox("signup", nil)
	leaked := admin.createClient("Rina", "signup")
	other := admin.createClient("Budi", "signup")
	caller.ownMailboxes(leaked)
	want := leaked.client
	want.LastUsedAt = new(s.clock.Now())

	s.clock.Advance(time.Minute)
	res := admin.request("POST", clientPath(leaked.ClientID)+"/secret", nil)
	res.wantStatus(http.StatusOK)
	var replaced issuedClient
	res.decode(&replaced)
	want.UpdatedAt = s.clock.Now()
	if !reflect.DeepEqual(replaced.client, want) {
		t.Errorf("after replacing the secret = %+v, want %+v", replaced.client, want)
	}
	caller.request("GET", ownMailboxesPath, nil, as(leaked)).wantError(http.StatusUnauthorized, "unauthorized")
	caller.ownMailboxes(replaced)
	want.LastUsedAt = new(s.clock.Now())

	s.clock.Advance(time.Minute)
	want.RevokedAt, want.UpdatedAt = new(s.clock.Now()), s.clock.Now()
	for _, attempt := range []string{"revoke", "revoke again"} {
		res := admin.request("POST", clientPath(leaked.ClientID)+"/revoke", nil)
		res.wantStatus(http.StatusOK)
		var revoked client
		if res.decode(&revoked); !reflect.DeepEqual(revoked, want) {
			t.Errorf("%s = %+v, want %+v", attempt, revoked, want)
		}
		s.clock.Advance(time.Minute)
	}
	caller.request("GET", ownMailboxesPath, nil, as(replaced)).wantError(http.StatusUnauthorized, "unauthorized")
	caller.ownMailboxes(other)

	admin.request("PATCH", clientPath(leaked.ClientID), map[string]any{"name": "R"}).wantError(http.StatusConflict, "client_revoked")
	admin.request("POST", clientPath(leaked.ClientID)+"/secret", nil).wantError(http.StatusConflict, "client_revoked")
	if got := admin.client(leaked.ClientID); !reflect.DeepEqual(got, want) {
		t.Errorf("after refused changes = %+v, want %+v", got, want)
	}
}

func TestRefusedCredentialsLookTheSameAndAreRecorded(t *testing.T) {
	t.Parallel()
	s := startService(t, nil)
	admin := s.administrator(t)
	rina, revoked := admin.createClient("Rina"), admin.createClient("Budi")
	admin.request("POST", clientPath(revoked.ClientID)+"/revoke", nil).wantStatus(http.StatusOK)
	with := func(clientID, secret string) func(*http.Request) {
		return func(r *http.Request) { r.SetBasicAuth(clientID, secret) }
	}
	const typedID, typedSecret = "typed-client-id", "typed-client-secret"
	tests := []struct {
		name       string
		caller     *apiCaller
		edit       func(*http.Request)
		wantClient *activityClient // In the Activity log.
	}{
		{"nothing", s.newCaller(t), func(*http.Request) {}, nil},
		{"a dashboard session", admin, func(*http.Request) {}, nil},
		{"another scheme", s.newCaller(t), func(r *http.Request) { r.Header.Set("Authorization", "Bearer "+rina.ClientSecret) }, nil},
		{"broken Basic credentials", s.newCaller(t), func(r *http.Request) { r.Header.Set("Authorization", "Basic "+rina.ClientSecret) }, nil},
		{"empty credentials", s.newCaller(t), with("", ""), nil},
		{"an unknown client ID", s.newCaller(t), with(typedID, rina.ClientSecret), nil},
		{"ID and secret swapped", s.newCaller(t), with(rina.ClientSecret, rina.ClientID), nil},
		{"a wrong secret", s.newCaller(t), with(rina.ClientID, typedSecret), &activityClient{rina.ClientID, "Rina"}},
		{"no secret", s.newCaller(t), with(rina.ClientID, ""), &activityClient{rina.ClientID, "Rina"}},
		{"another Client's secret", s.newCaller(t), with(rina.ClientID, revoked.ClientSecret), &activityClient{rina.ClientID, "Rina"}},
		{"a revoked Client", s.newCaller(t), as(revoked), &activityClient{revoked.ClientID, "Budi"}},
	}
	var first response
	for i, tt := range tests {
		res := tt.caller.request("GET", ownMailboxesPath, nil, tt.edit)
		res.wantError(http.StatusUnauthorized, "unauthorized")
		if got, want := res.header.Get("WWW-Authenticate"), `Basic realm="Mail Poller", charset="UTF-8"`; got != want {
			t.Errorf("%s: WWW-Authenticate = %q, want %q", tt.name, got, want)
		}
		if i == 0 {
			first = res
		}
		if !bytes.Equal(res.body, first.body) || len(res.header) != len(first.header) {
			t.Errorf("%s: response = %v %s, want the same as without credentials: %v %s", tt.name, res.header, res.body, first.header, first.body)
		}
		entry := admin.activity("?limit=1").Entries[0]
		if entry.Actor != "client" || entry.Action != "mailbox_list" || entry.Outcome != "unauthorized" || !reflect.DeepEqual(entry.Client, tt.wantClient) {
			t.Errorf("%s: entry = %+v with Client %v, want a refused Client request with Client %v", tt.name, entry, entry.Client, tt.wantClient)
		}
	}

	log := admin.request("GET", activityPath, nil)
	log.wantStatus(http.StatusOK)
	dropAllTables(t, s.dataPath) // Makes the service report errors on the console.
	admin.request("GET", ownMailboxesPath, nil, as(rina)).wantError(http.StatusInternalServerError, "internal_error")
	for name, text := range map[string]string{"Activity log": string(log.body), "console": s.console.String()} {
		if !strings.Contains(text, "mailbox_list") {
			t.Errorf("%s = %q, want it to mention the requests", name, text)
		}
		for _, hidden := range []string{typedID, typedSecret, rina.ClientSecret, revoked.ClientSecret} {
			if strings.Contains(text, hidden) {
				t.Errorf("%s contains %q", name, hidden)
			}
		}
	}
}

func TestLastUseIsKeptToTheMinute(t *testing.T) {
	t.Parallel()
	s := startService(t, nil)
	admin, caller := s.administrator(t), s.newCaller(t)
	rina := admin.createClient("Rina")
	wrong := rina
	wrong.ClientSecret = "wrong-secret"
	caller.request("GET", ownMailboxesPath, nil, as(wrong)).wantStatus(http.StatusUnauthorized)
	if got := admin.client(rina.ClientID).LastUsedAt; got != nil {
		t.Errorf("after a refused request = %v, want null", got)
	}

	firstUse := s.clock.Now()
	for _, use := range []struct{ after, want time.Duration }{
		{0, 0},
		{59 * time.Second, 0}, // Not worth a write.
		{time.Second, time.Minute},
		{time.Hour, time.Hour + time.Minute},
	} {
		s.clock.Advance(use.after)
		caller.ownMailboxes(rina)
		if got, want := admin.client(rina.ClientID).LastUsedAt, firstUse.Add(use.want); got == nil || !got.Equal(want) {
			t.Errorf("after a use at %v = %v, want %v", s.clock.Now(), got, want)
		}
	}
}

func TestRepeatedWrongClientCredentialsAreRateLimited(t *testing.T) {
	t.Parallel()
	s := startService(t, map[string]string{"MAIL_POLLER_TRUSTED_PROXIES": "127.0.0.1"})
	admin, caller := s.administrator(t), s.newCaller(t)
	rina := admin.createClient("Rina")
	wrong := rina
	wrong.ClientSecret = "wrong-secret"
	list := func(edits ...func(*http.Request)) response {
		t.Helper()
		return caller.request("GET", ownMailboxesPath, nil, edits...)
	}

	const plenty = 100
	for range plenty {
		list().wantError(http.StatusUnauthorized, "unauthorized") // Without credentials nothing is guessed.
	}
	limited := list(as(wrong))
	for range plenty {
		if limited.status != http.StatusUnauthorized {
			break
		}
		limited = list(as(wrong))
	}
	limited.wantError(http.StatusTooManyRequests, "rate_limited")
	seconds, err := strconv.Atoi(limited.header.Get("Retry-After"))
	if err != nil || seconds <= 0 {
		t.Fatalf("Retry-After = %q, want a positive number of seconds", limited.header.Get("Retry-After"))
	}
	entry := admin.activity("?limit=1").Entries[0]
	if want := (&activityClient{rina.ClientID, "Rina"}); entry.Outcome != "rate_limited" || !reflect.DeepEqual(entry.Client, want) {
		t.Errorf("entry = %+v with Client %v, want rate_limited with Client %v", entry, entry.Client, want)
	}

	// The right credentials are refused too, but only from this address and only here.
	list(as(rina)).wantError(http.StatusTooManyRequests, "rate_limited")
	list(as(rina), forwardedFor("203.0.113.1")).wantStatus(http.StatusOK)
	s.newCaller(t).signIn(testPassword).wantStatus(http.StatusOK)

	s.clock.Advance(time.Duration(seconds) * time.Second)
	list(as(rina)).wantStatus(http.StatusOK)
}

func TestFailedSignInsDoNotBlockClients(t *testing.T) {
	t.Parallel()
	s := startService(t, nil)
	rina := s.administrator(t).createClient("Rina")

	failUntilLimited(s.newCaller(t))

	s.newCaller(t).ownMailboxes(rina)
}

func TestParallelWorkersShareOneClient(t *testing.T) {
	t.Parallel()
	const workers = 60
	s := startService(t, nil)
	rina := s.administrator(t).createClient("Rina")
	caller := s.newCaller(t)

	var wg sync.WaitGroup
	for range workers {
		wg.Go(func() {
			res, err := caller.send("GET", ownMailboxesPath, nil, as(rina))
			if err != nil {
				t.Errorf("list Mailboxes: %v", err)
				return
			}
			if res.status != http.StatusOK {
				t.Errorf("status = %d, want %d; body: %s", res.status, http.StatusOK, res.body)
			}
		})
	}
	wg.Wait()
}
