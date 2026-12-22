package service_test

import (
	"bytes"
	"net/http"
	"os"
	"reflect"
	"strings"
	"testing"
	"time"
)

const clientsPath = "/api/v1/admin/clients"

type client struct {
	ClientID   string     `json:"clientId"`
	Name       string     `json:"name"`
	Mailboxes  []string   `json:"mailboxes"`
	LastUsedAt *time.Time `json:"lastUsedAt"`
	RevokedAt  *time.Time `json:"revokedAt"`
	CreatedAt  time.Time  `json:"createdAt"`
	UpdatedAt  time.Time  `json:"updatedAt"`
}

// issuedClient is a Client in the two responses that show its secret.
type issuedClient struct {
	client
	ClientSecret string `json:"clientSecret"`
}

func clientPath(clientID string) string {
	return clientsPath + "/" + clientID
}

// clientFields are the fields of a new Client. Without mailboxes it can use none.
func clientFields(name string, mailboxes ...string) map[string]any {
	return map[string]any{"name": name, "mailboxes": append([]string{}, mailboxes...)}
}

func (c *apiCaller) createClient(name string, mailboxes ...string) issuedClient {
	c.t.Helper()
	res := c.request("POST", clientsPath, clientFields(name, mailboxes...))
	res.wantStatus(http.StatusCreated)
	var created issuedClient
	res.decode(&created)
	return created
}

// client reads one Client as an administrator.
func (c *apiCaller) client(clientID string) client {
	c.t.Helper()
	res := c.request("GET", clientPath(clientID), nil)
	res.wantStatus(http.StatusOK)
	var found client
	res.decode(&found)
	return found
}

func (c *apiCaller) clients() []client {
	c.t.Helper()
	res := c.request("GET", clientsPath, nil)
	res.wantStatus(http.StatusOK)
	var list struct {
		Clients []client `json:"clients"`
	}
	res.decode(&list)
	return list.Clients
}

func TestAdministratorManagesClients(t *testing.T) {
	t.Parallel()
	s := startService(t, nil)
	admin := s.administrator(t)
	admin.createMailbox("signup", nil)
	admin.createMailbox("billing", nil)
	if got := string(admin.request("GET", clientsPath, nil).body); strings.TrimSpace(got) != `{"clients":[]}` {
		t.Errorf("list without Clients = %s, want an empty list", got)
	}
	createdAt := s.clock.Now()

	rina := admin.createClient("Rina", "signup", "billing", "signup")
	want := client{
		ClientID: rina.ClientID, Name: "Rina", Mailboxes: []string{"billing", "signup"}, CreatedAt: createdAt, UpdatedAt: createdAt,
	}
	if !reflect.DeepEqual(rina.client, want) {
		t.Errorf("created = %+v, want %+v", rina.client, want)
	}
	budi := admin.createClient("Budi")
	if budi.Mailboxes == nil || len(budi.Mailboxes) > 0 {
		t.Errorf("Mailboxes = %#v, want an empty list", budi.Mailboxes)
	}
	if got, want := admin.clients(), []client{budi.client, rina.client}; !reflect.DeepEqual(got, want) {
		t.Errorf("list = %+v, want %+v", got, want)
	}

	s.clock.Advance(time.Minute)
	res := admin.request("PATCH", clientPath(rina.ClientID), map[string]any{"mailboxes": []string{"signup"}})
	res.wantStatus(http.StatusOK)
	want.Mailboxes, want.UpdatedAt = []string{"signup"}, createdAt.Add(time.Minute)
	var updated client
	if res.decode(&updated); !reflect.DeepEqual(updated, want) {
		t.Errorf("after changing Mailboxes = %+v, want %+v", updated, want)
	}
	admin.request("PATCH", clientPath(rina.ClientID), map[string]any{"name": "Rina S."}).wantStatus(http.StatusOK)
	want.Name = "Rina S."
	if got := admin.client(rina.ClientID); !reflect.DeepEqual(got, want) {
		t.Errorf("after changing the name = %+v, want %+v", got, want)
	}
	admin.request("PATCH", clientPath(rina.ClientID), map[string]any{"mailboxes": []string{}}).wantStatus(http.StatusOK)
	if got := admin.client(rina.ClientID).Mailboxes; got == nil || len(got) > 0 {
		t.Errorf("Mailboxes = %#v, want an empty list", got)
	}
}

func TestInvalidClientFieldsAreNamed(t *testing.T) {
	t.Parallel()
	admin := startService(t, nil).administrator(t)
	admin.createMailbox("signup", nil)
	created := admin.createClient("Rina", "signup")
	tests := map[string]struct {
		field string
		value any
	}{
		"empty name":               {"name", ""},
		"name with outer spaces":   {"name", "Rina "},
		"name with a line break":   {"name", "Ri\nna"},
		"long name":                {"name", strings.Repeat("a", 101)},
		"name as a number":         {"name", 7},
		"unknown Mailbox":          {"mailboxes", []string{"signup", "nobody"}},
		"Mailbox in another case":  {"mailboxes", []string{"Signup"}},
		"Mailboxes as text":        {"mailboxes", "signup"},
		"Mailbox name as a number": {"mailboxes", []int{7}},
		"chosen client secret":     {"clientSecret", "open-sesame"},
	}
	for name, tt := range tests {
		t.Run(name, func(t *testing.T) {
			caller := *admin
			caller.t = t
			invalid := clientFields("Budi")
			invalid[tt.field] = tt.value
			for _, res := range []response{
				caller.request("POST", clientsPath, invalid),
				caller.request("PATCH", clientPath(created.ClientID), map[string]any{tt.field: tt.value}),
			} {
				if details := res.wantError(http.StatusBadRequest, "invalid_request"); details["field"] != tt.field {
					t.Errorf("%s: details = %v, want field %q", res.request, details, tt.field)
				}
			}
		})
	}
	if got, want := admin.clients(), []client{created.client}; !reflect.DeepEqual(got, want) {
		t.Errorf("after refused requests = %+v, want %+v", got, want)
	}
}

func TestMissingClientFieldsAreNamed(t *testing.T) {
	t.Parallel()
	admin := startService(t, nil).administrator(t)
	for _, field := range []string{"name", "mailboxes"} {
		body := clientFields("Rina")
		delete(body, field)
		details := admin.request("POST", clientsPath, body).wantError(http.StatusBadRequest, "invalid_request")
		if details["field"] != field {
			t.Errorf("without %s: details = %v, want that field", field, details)
		}
	}
}

func TestUnknownClientIsNotFound(t *testing.T) {
	t.Parallel()
	admin := startService(t, nil).administrator(t)
	for _, req := range []struct{ method, path string }{
		{"GET", clientPath("nobody")},
		{"PATCH", clientPath("nobody")},
		{"POST", clientPath("nobody") + "/secret"},
		{"POST", clientPath("nobody") + "/revoke"},
	} {
		admin.request(req.method, req.path, map[string]any{}).wantError(http.StatusNotFound, "client_not_found")
	}
}

func TestClientManagementNeedsASession(t *testing.T) {
	t.Parallel()
	s := startService(t, nil)
	created := s.administrator(t).createClient("Rina")
	caller := s.newCaller(t)
	for _, req := range []struct{ method, path string }{
		{"GET", clientsPath},
		{"POST", clientsPath},
		{"GET", clientPath(created.ClientID)},
		{"PATCH", clientPath(created.ClientID)},
		{"POST", clientPath(created.ClientID) + "/secret"},
		{"POST", clientPath(created.ClientID) + "/revoke"},
		{"GET", mailboxesPath},
	} {
		res := caller.request(req.method, req.path, map[string]any{}, as(created))
		res.wantError(http.StatusUnauthorized, "unauthorized")
	}
}

// as sends the credentials of a Client with a request.
func as(c issuedClient) func(*http.Request) {
	return func(r *http.Request) { r.SetBasicAuth(c.ClientID, c.ClientSecret) }
}

func TestClientSecretIsShownOnlyWhenIssued(t *testing.T) {
	t.Parallel()
	s := startService(t, nil)
	admin := s.administrator(t)
	first := admin.createClient("Rina")
	var second issuedClient
	admin.request("POST", clientPath(first.ClientID)+"/secret", nil).decode(&second)
	const long = 32
	if len(first.ClientSecret) < long || len(second.ClientSecret) < long || first.ClientSecret == second.ClientSecret {
		t.Errorf("client secrets = %q and %q, want two long ones that differ", first.ClientSecret, second.ClientSecret)
	}

	log := admin.request("GET", activityPath, nil)
	for _, res := range []response{
		admin.request("GET", clientsPath, nil),
		admin.request("GET", clientPath(first.ClientID), nil),
		admin.request("PATCH", clientPath(first.ClientID), map[string]any{"name": "Rina S."}),
		admin.request("POST", clientPath(first.ClientID)+"/revoke", nil),
		log,
	} {
		res.wantStatus(http.StatusOK)
		if strings.Contains(strings.ToLower(string(res.body)), `secret"`) {
			t.Errorf("%s: body = %s, must not have a field for the secret", res.request, res.body)
		}
	}
	data, err := os.ReadFile(s.dataPath)
	if err != nil {
		t.Fatal(err)
	}
	for _, secret := range []string{first.ClientSecret, second.ClientSecret} {
		if bytes.Contains(data, []byte(secret)) {
			t.Error("the data file contains a client secret, want only its hash")
		}
		if bytes.Contains(log.body, []byte(secret)) {
			t.Error("the Activity log contains a client secret")
		}
	}
}

func TestClientActionsAreRecordedUnderTheNamesOfThatTime(t *testing.T) {
	t.Parallel()
	s := startService(t, nil)
	admin := s.administrator(t)
	admin.createMailbox("signup", nil)

	admin.request("GET", clientsPath, nil)
	rina := admin.createClient("Rina", "signup")
	admin.request("POST", clientsPath, clientFields("pasted-secret", "nobody"))
	admin.request("GET", clientPath(rina.ClientID), nil)
	admin.request("GET", clientPath("pasted-secret"), nil)
	s.newCaller(t).ownMailboxes(rina)
	admin.request("PATCH", clientPath(rina.ClientID), map[string]any{"name": "Rina S."})
	s.newCaller(t).ownMailboxes(rina)
	admin.request("PATCH", mailboxPath("signup"), map[string]any{"name": "sign-up"})
	admin.request("DELETE", mailboxPath("sign-up"), nil)
	admin.request("POST", clientPath(rina.ClientID)+"/secret", nil)
	admin.request("POST", clientPath(rina.ClientID)+"/revoke", nil)
	admin.request("PATCH", clientPath(rina.ClientID), map[string]any{"name": "R"})

	// Neither a rename, a removal nor a revocation changes an earlier entry. A client ID
	// that no Client has is left out, because it can be a secret in the wrong field.
	want := []string{
		"administrator client_update Rina S. - client_revoked",
		"administrator client_revoke Rina S. - ok",
		"administrator client_secret_replace Rina S. - ok",
		"administrator mailbox_delete - sign-up ok",
		"administrator mailbox_update - signup ok",
		"client mailbox_list Rina S. - ok",
		"administrator client_update Rina - ok",
		"client mailbox_list Rina - ok",
		"administrator client_read - - client_not_found",
		"administrator client_read Rina - ok",
		"administrator client_create - - invalid_request",
		"administrator client_create Rina - ok",
		"administrator client_list - - ok",
		"administrator mailbox_create - signup ok",
		"administrator sign_in - - ok",
	}
	var got []string
	for _, entry := range admin.activity("").Entries {
		clientName, mailboxName := "-", "-"
		if entry.Client != nil {
			clientName = entry.Client.Name
			if entry.Client.ClientID != rina.ClientID {
				t.Errorf("client ID = %q, want %q", entry.Client.ClientID, rina.ClientID)
			}
		}
		if entry.Mailbox != nil {
			mailboxName = *entry.Mailbox
		}
		got = append(got, strings.Join([]string{entry.Actor, entry.Action, clientName, mailboxName, entry.Outcome}, " "))
	}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("entries = %q, want %q", got, want)
	}
}
