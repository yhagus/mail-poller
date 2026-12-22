package api

import (
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/yhagus/mail-poller/internal/store"
)

// This test uses the package directly, because it is about what every endpoint on one
// of a Client's Mailboxes has in common.

func TestClientReachesOnlyItsOwnMailboxesByName(t *testing.T) {
	t.Parallel()
	const secret = "open-sesame" // Invented.
	rina := store.Client{ID: "client-1", Name: "Rina", SecretHash: hashSecret(secret), Mailboxes: []string{"signup"}}
	var refusals []string
	tests := []struct {
		name, mailbox string
		wantStatus    int
		wantOutcome   string
		wantLogged    any // The Mailbox in the Activity log.
	}{
		{"its own", "signup", http.StatusNoContent, "ok", "signup"},
		{"another Client's", "billing", http.StatusNotFound, "mailbox_not_found", "billing"},
		{"one that doesn't exist", "pasted-secret", http.StatusNotFound, "mailbox_not_found", nil},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			a := newRecordingAPI(t, nil)
			for _, name := range []string{"signup", "billing"} {
				m := store.Mailbox{ID: "id-of-" + name, Name: name, EncryptedPassword: []byte("sealed")}
				if err := a.store.CreateMailbox(t.Context(), m); err != nil {
					t.Fatal(err)
				}
			}
			if err := a.store.CreateClient(t.Context(), rina); err != nil {
				t.Fatal(err)
			}
			a.route("/api/v1/mailboxes/{name}/test", methods{
				http.MethodPost: a.clientMailboxAction("test", func(w http.ResponseWriter, _ *http.Request, c store.Client, m store.Mailbox) error {
					if c.ID != "client-1" || m.ID != "id-of-signup" {
						t.Errorf("handler got Client %q and Mailbox %q, want client-1 and id-of-signup", c.ID, m.ID)
					}
					w.WriteHeader(http.StatusNoContent)
					return nil
				}),
			})

			req := httptest.NewRequestWithContext(t.Context(), http.MethodPost, "/api/v1/mailboxes/"+tt.mailbox+"/test", nil)
			req.SetBasicAuth(rina.ID, secret)
			res := httptest.NewRecorder()
			a.ServeHTTP(res, req)

			if res.Code != tt.wantStatus {
				t.Errorf("status = %d, want %d; body: %s", res.Code, tt.wantStatus, res.Body)
			}
			if res.Code == http.StatusNotFound {
				refusals = append(refusals, res.Body.String())
			}
			if err := a.store.DeleteMailbox(t.Context(), "id-of-"+tt.mailbox); err != nil {
				t.Fatal(err)
			}
			a.wantOneEntry(map[string]any{
				"actor":   "client",
				"client":  map[string]any{"clientId": "client-1", "name": "Rina"},
				"mailbox": tt.wantLogged, // Also after the Mailbox is gone.
				"outcome": tt.wantOutcome,
			})
		})
	}
	if len(refusals) != 2 || refusals[0] != refusals[1] {
		t.Errorf("refusals = %q, want two that are the same", refusals)
	}
}
