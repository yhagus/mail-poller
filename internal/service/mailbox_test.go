package service_test

import (
	"bytes"
	"maps"
	"net/http"
	"net/url"
	"os"
	"reflect"
	"strings"
	"testing"
	"time"

	"github.com/emersion/go-imap/v2"

	"github.com/yhagus/mail-poller/internal/imaptest"
)

const (
	mailboxesPath      = "/api/v1/admin/mailboxes"
	connectionTestPath = "/api/v1/admin/connection-test"
)

// testMailPassword is an invented password for Mailboxes that no test signs in to.
const testMailPassword = "open-sesame-42"

type mailbox struct {
	Name        string    `json:"name"`
	Provider    string    `json:"provider"`
	Host        string    `json:"host"`
	Port        int       `json:"port"`
	TLSMode     string    `json:"tlsMode"`
	Username    string    `json:"username"`
	LoginStatus string    `json:"loginStatus"`
	CreatedAt   time.Time `json:"createdAt"`
	UpdatedAt   time.Time `json:"updatedAt"`
}

// mailboxFields returns valid fields for a new Mailbox, changed by overrides. A nil
// override leaves the field out.
func mailboxFields(name string, overrides map[string]any) map[string]any {
	fields := map[string]any{
		"name":     name,
		"host":     "imap.example.com",
		"port":     993,
		"tlsMode":  "implicit",
		"username": "qa@example.com",
		"password": testMailPassword,
	}
	maps.Copy(fields, overrides)
	maps.DeleteFunc(fields, func(_ string, value any) bool { return value == nil })
	return fields
}

func mailboxPath(name string) string {
	return mailboxesPath + "/" + url.PathEscape(name)
}

func (c *apiCaller) createMailbox(name string, overrides map[string]any) mailbox {
	c.t.Helper()
	res := c.request("POST", mailboxesPath, mailboxFields(name, overrides))
	res.wantStatus(http.StatusCreated)
	var created mailbox
	res.decode(&created)
	return created
}

func (c *apiCaller) mailbox(name string) mailbox {
	c.t.Helper()
	res := c.request("GET", mailboxPath(name), nil)
	res.wantStatus(http.StatusOK)
	var found mailbox
	res.decode(&found)
	return found
}

func (c *apiCaller) mailboxNames() []string {
	c.t.Helper()
	res := c.request("GET", mailboxesPath, nil)
	res.wantStatus(http.StatusOK)
	var list struct {
		Mailboxes []mailbox `json:"mailboxes"`
	}
	res.decode(&list)
	names := []string{}
	for _, m := range list.Mailboxes {
		names = append(names, m.Name)
	}
	return names
}

func TestAdministratorManagesMailboxes(t *testing.T) {
	t.Parallel()
	s := startService(t, nil)
	admin := s.administrator(t)
	if got := string(admin.request("GET", mailboxesPath, nil).body); strings.TrimSpace(got) != `{"mailboxes":[]}` {
		t.Errorf("list without Mailboxes = %s, want an empty list", got)
	}
	createdAt := s.clock.Now()

	created := admin.createMailbox("signup", nil)
	want := mailbox{
		Name: "signup", Provider: "imap", Host: "imap.example.com", Port: 993, TLSMode: "implicit",
		Username: "qa@example.com", LoginStatus: "unknown", CreatedAt: createdAt, UpdatedAt: createdAt,
	}
	if created != want {
		t.Errorf("created = %+v, want %+v", created, want)
	}
	admin.createMailbox("billing", nil)
	if got, want := admin.mailboxNames(), []string{"billing", "signup"}; !reflect.DeepEqual(got, want) {
		t.Errorf("names = %q, want %q", got, want)
	}

	s.clock.Advance(time.Minute)
	res := admin.request("PATCH", mailboxPath("signup"), map[string]any{"name": "sign-up", "port": 143, "tlsMode": "starttls"})
	res.wantStatus(http.StatusOK)
	want.Name, want.Port, want.TLSMode, want.UpdatedAt = "sign-up", 143, "starttls", createdAt.Add(time.Minute)
	var updated mailbox
	if res.decode(&updated); updated != want {
		t.Errorf("updated = %+v, want %+v", updated, want)
	}
	if got := admin.mailbox("sign-up"); got != want {
		t.Errorf("after the update = %+v, want %+v", got, want)
	}
	admin.request("GET", mailboxPath("signup"), nil).wantError(http.StatusNotFound, "mailbox_not_found")

	admin.request("DELETE", mailboxPath("billing"), nil).wantStatus(http.StatusNoContent)
	if got, want := admin.mailboxNames(), []string{"sign-up"}; !reflect.DeepEqual(got, want) {
		t.Errorf("names = %q, want %q", got, want)
	}
}

func TestMailboxesSurviveARestart(t *testing.T) {
	t.Parallel()
	s := startService(t, nil)
	admin := s.administrator(t)
	created := admin.createMailbox("signup", nil)

	s.restart()

	if got := admin.mailbox("signup"); got != created {
		t.Errorf("after the restart = %+v, want %+v", got, created)
	}
}

func TestUnknownMailboxIsNotFound(t *testing.T) {
	t.Parallel()
	admin := startService(t, nil).administrator(t)
	for _, req := range []struct{ method, path string }{
		{"GET", mailboxPath("nobody")},
		{"PATCH", mailboxPath("nobody")},
		{"DELETE", mailboxPath("nobody")},
		{"POST", mailboxPath("nobody") + "/connection-test"},
	} {
		admin.request(req.method, req.path, map[string]any{}).wantError(http.StatusNotFound, "mailbox_not_found")
	}
}

func TestMailboxManagementNeedsASession(t *testing.T) {
	t.Parallel()
	caller := startService(t, nil).newCaller(t)
	for _, req := range []struct{ method, path string }{
		{"GET", mailboxesPath},
		{"POST", mailboxesPath},
		{"GET", mailboxPath("signup")},
		{"PATCH", mailboxPath("signup")},
		{"DELETE", mailboxPath("signup")},
		{"POST", mailboxPath("signup") + "/connection-test"},
		{"POST", connectionTestPath},
	} {
		caller.request(req.method, req.path, map[string]any{}).wantError(http.StatusUnauthorized, "unauthorized")
	}
}

func TestMailboxNamesAreUnique(t *testing.T) {
	t.Parallel()
	admin := startService(t, nil).administrator(t)
	admin.createMailbox("signup", nil)
	admin.createMailbox("billing", nil)

	for name, res := range map[string]response{
		"create": admin.request("POST", mailboxesPath, mailboxFields("signup", nil)),
		"rename": admin.request("PATCH", mailboxPath("billing"), map[string]any{"name": "signup"}),
	} {
		if details := res.wantError(http.StatusBadRequest, "invalid_request"); details["field"] != "name" {
			t.Errorf("%s: details = %v, want field name", name, details)
		}
	}
	admin.request("PATCH", mailboxPath("signup"), map[string]any{"name": "signup"}).wantStatus(http.StatusOK)
}

func TestMailboxNamesWithSpecialCharacters(t *testing.T) {
	t.Parallel()
	admin := startService(t, nil).administrator(t)
	for _, name := range []string{"QA signup", "qa+signup@example.com", "50% off?", "#1", "kotak-masuk é", "..."} {
		admin.createMailbox(name, nil)
		if got := admin.mailbox(name).Name; got != name {
			t.Errorf("name = %q, want %q", got, name)
		}
	}
}

func TestInvalidMailboxFieldsAreNamed(t *testing.T) {
	t.Parallel()
	admin := startService(t, nil).administrator(t)
	created := admin.createMailbox("signup", nil)
	tests := map[string]struct {
		field string
		value any
	}{
		"empty name":              {"name", ""},
		"name with a slash":       {"name", "qa/signup"},
		"name that is a dot path": {"name", ".."},
		"name with outer spaces":  {"name", " signup"},
		"name with a line break":  {"name", "sign\nup"},
		"long name":               {"name", strings.Repeat("a", 101)},
		"other Provider":          {"provider", "pop3"},
		"empty host":              {"host", ""},
		"host with a port":        {"host", "imap.example.com:993"},
		"host that is a URL":      {"host", "imaps://imap.example.com"},
		"host with a space":       {"host", "imap.example.com "},
		"port 0":                  {"port", 0},
		"port out of range":       {"port", 65536},
		"port as text":            {"port", "993"},
		"no TLS":                  {"tlsMode", "none"},
		"empty username":          {"username", ""},
		"username, line break":    {"username", "qa\r\nA1 LOGOUT"},
		"empty password":          {"password", ""},
		"password, line break":    {"password", "open\nsesame"},
		"unknown field":           {"insecure", true},
	}
	for name, tt := range tests {
		t.Run(name, func(t *testing.T) {
			caller := *admin
			caller.t = t
			invalid := map[string]any{tt.field: tt.value}
			for _, res := range []response{
				caller.request("POST", mailboxesPath, mailboxFields("other", invalid)),
				caller.request("PATCH", mailboxPath("signup"), invalid),
			} {
				if details := res.wantError(http.StatusBadRequest, "invalid_request"); details["field"] != tt.field {
					t.Errorf("%s: details = %v, want field %q", res.request, details, tt.field)
				}
			}
		})
	}
	if got := admin.mailbox("signup"); got != created {
		t.Errorf("after refused edits = %+v, want %+v", got, created)
	}
}

func TestMissingMailboxFieldsAreNamed(t *testing.T) {
	t.Parallel()
	admin := startService(t, nil).administrator(t)
	for _, field := range []string{"name", "host", "port", "tlsMode", "username", "password"} {
		body := mailboxFields("signup", map[string]any{field: nil})
		details := admin.request("POST", mailboxesPath, body).wantError(http.StatusBadRequest, "invalid_request")
		if details["field"] != field {
			t.Errorf("without %s: details = %v, want that field", field, details)
		}
	}
}

func TestMailboxPasswordIsNeverShown(t *testing.T) {
	t.Parallel()
	s := startService(t, nil)
	admin := s.administrator(t)
	const replaced = "swordfish-77"
	for _, res := range []response{
		admin.request("POST", mailboxesPath, mailboxFields("signup", nil)),
		admin.request("PATCH", mailboxPath("signup"), map[string]any{"password": replaced}),
		admin.request("GET", mailboxPath("signup"), nil),
		admin.request("GET", mailboxesPath, nil),
	} {
		if res.status >= http.StatusMultipleChoices {
			t.Errorf("%s: status = %d, want success", res.request, res.status)
		}
		for _, secret := range []string{testMailPassword, replaced, "password"} {
			if strings.Contains(string(res.body), secret) {
				t.Errorf("%s: body = %s, must not contain %q", res.request, res.body, secret)
			}
		}
	}

	data, err := os.ReadFile(s.dataPath)
	if err != nil {
		t.Fatal(err)
	}
	for _, secret := range []string{testMailPassword, replaced} {
		if bytes.Contains(data, []byte(secret)) {
			t.Errorf("the data file contains %q, want it encrypted", secret)
		}
	}
}

func TestMailboxActionsAreRecorded(t *testing.T) {
	t.Parallel()
	server := startIMAP(t)
	admin := startService(t, trusting(t, server)).administrator(t)

	admin.request("GET", mailboxesPath, nil)
	admin.request("POST", mailboxesPath, mailboxFields("signup", accountOn(server, nil)))
	admin.request("POST", mailboxesPath, mailboxFields("signup", nil)) // The name is taken.
	admin.request("POST", mailboxesPath, mailboxFields("pasted-secret", map[string]any{"port": 0}))
	admin.request("GET", mailboxPath("signup"), nil)
	admin.request("GET", mailboxPath("pasted-secret"), nil)
	admin.request("POST", connectionTestPath, accountOn(server, map[string]any{"password": "wrong"}))
	admin.request("POST", mailboxPath("signup")+"/connection-test", nil)
	admin.request("PATCH", mailboxPath("signup"), map[string]any{"name": "sign-up"})
	admin.request("DELETE", mailboxPath("sign-up"), nil)

	// Names stay after the Mailbox is renamed and removed. One that no Mailbox has is
	// left out, because it can be a secret in the wrong field.
	want := []string{
		"mailbox_delete sign-up ok",
		"mailbox_update signup ok",
		"mailbox_test signup ok",
		"mailbox_test - mailbox_login_rejected",
		"mailbox_read - mailbox_not_found",
		"mailbox_read signup ok",
		"mailbox_create - invalid_request",
		"mailbox_create - invalid_request",
		"mailbox_create signup ok",
		"mailbox_list - ok",
		"sign_in - ok",
	}
	var got []string
	for _, entry := range admin.activity("").Entries {
		name := "-"
		if entry.Mailbox != nil {
			name = *entry.Mailbox
		}
		got = append(got, entry.Action+" "+name+" "+entry.Outcome)
		if entry.Actor != "administrator" || entry.Filters != nil {
			t.Errorf("entry = %+v, want an administrator's without filters", entry)
		}
	}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("entries = %q, want %q", got, want)
	}
}

func TestMailServerWordsAndPasswordsStayHidden(t *testing.T) {
	t.Parallel()
	server := startIMAP(t)
	s := startService(t, trusting(t, server))
	admin := s.administrator(t)
	const quote = "You sent"
	server.OnLogin(func(password string) error {
		return &imap.Error{Type: imap.StatusResponseTypeNo, Text: quote + " " + password}
	})

	admin.createMailbox("signup", accountOn(server, nil))
	saved := admin.testMailbox("signup")
	saved.wantConnectionError("mailbox_login_rejected", "login")
	unsaved := admin.request("POST", connectionTestPath, accountOn(server, nil))
	unsaved.wantConnectionError("mailbox_login_rejected", "login")
	log := admin.request("GET", activityPath, nil)
	log.wantStatus(http.StatusOK)
	dropAllTables(t, s.dataPath) // Makes the service report errors on the console.
	admin.testMailbox("signup").wantStatus(http.StatusInternalServerError)

	for name, text := range map[string]string{
		"saved Mailbox's test": string(saved.body),
		"unsaved test":         string(unsaved.body),
		"Activity log":         string(log.body),
		"console":              s.console.String(),
	} {
		for _, hidden := range []string{quote, imaptest.Password} {
			if strings.Contains(text, hidden) {
				t.Errorf("%s = %q, must not contain %q", name, text, hidden)
			}
		}
	}
}
