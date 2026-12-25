package api

import (
	"errors"
	"fmt"
	"net/http"
	"net/netip"
	"regexp"
	"strings"
	"time"
	"unicode"
	"unicode/utf8"

	"github.com/yhagus/mail-poller/internal/config"
	"github.com/yhagus/mail-poller/internal/mailbox"
	"github.com/yhagus/mail-poller/internal/provider"
	"github.com/yhagus/mail-poller/internal/store"
)

const (
	maxNameLength = 100 // characters
	maxPort       = 65535
)

// mailboxResponse describes a Mailbox to the administrator. It has no password, and
// nothing that tells whether there is a usable one.
type mailboxResponse struct {
	Name        string           `json:"name"`
	Provider    string           `json:"provider"`
	Host        string           `json:"host"`
	Port        int              `json:"port"`
	TLSMode     provider.TLSMode `json:"tlsMode"`
	Username    string           `json:"username"`
	LoginStatus string           `json:"loginStatus"`
	CreatedAt   time.Time        `json:"createdAt"`
	UpdatedAt   time.Time        `json:"updatedAt"`
}

func newMailboxResponse(m store.Mailbox) mailboxResponse {
	return mailboxResponse{
		Name:        m.Name,
		Provider:    m.Provider,
		Host:        m.Host,
		Port:        m.Port,
		TLSMode:     m.TLSMode,
		Username:    m.Username,
		LoginStatus: string(m.LoginStatus),
		CreatedAt:   m.CreatedAt,
		UpdatedAt:   m.UpdatedAt,
	}
}

// mailboxFields are the fields of a Mailbox in a request. One that is absent or null
// is nil.
type mailboxFields struct {
	Name     *string           `json:"name"`
	Provider *string           `json:"provider"`
	Host     *string           `json:"host"`
	Port     *int              `json:"port"`
	TLSMode  *provider.TLSMode `json:"tlsMode"`
	Username *string           `json:"username"`
	Password *string           `json:"password"`
}

// validate reports the first field that has an invalid value.
func (f *mailboxFields) validate() error {
	switch {
	case f.Name != nil && !validMailboxName(*f.Name):
		return invalidField("name", fmt.Sprintf(`"name" must have 1 to %d characters, without "/", line breaks, `+
			`or spaces at either end. "." and ".." aren't names.`, maxNameLength))
	case f.Provider != nil && *f.Provider != mailbox.ProviderIMAP:
		return invalidField("provider", fmt.Sprintf(`"provider" must be %q.`, mailbox.ProviderIMAP))
	case f.Host != nil && !validHost(*f.Host):
		return invalidField("host", `"host" must be a host name or an IP address, without a port.`)
	case f.Port != nil && (*f.Port < 1 || *f.Port > maxPort):
		return invalidField("port", fmt.Sprintf(`"port" must be a number from 1 to %d.`, maxPort))
	case f.TLSMode != nil && *f.TLSMode != provider.ImplicitTLS && *f.TLSMode != provider.STARTTLS:
		return invalidField("tlsMode", fmt.Sprintf(`"tlsMode" must be %q or %q.`, provider.ImplicitTLS, provider.STARTTLS))
	case f.Username != nil && !validCredential(*f.Username):
		return invalidField("username", `"username" must not be empty or contain control characters.`)
	case f.Password != nil && !validCredential(*f.Password):
		return invalidField("password", `"password" must not be empty or contain control characters.`)
	}
	return nil
}

// settings returns the connection settings, which must all be there and valid.
func (f *mailboxFields) settings() (provider.Settings, error) {
	switch {
	case f.Host == nil:
		return provider.Settings{}, missingField("host")
	case f.Port == nil:
		return provider.Settings{}, missingField("port")
	case f.TLSMode == nil:
		return provider.Settings{}, missingField("tlsMode")
	case f.Username == nil:
		return provider.Settings{}, missingField("username")
	case f.Password == nil:
		return provider.Settings{}, missingField("password")
	}
	if err := f.validate(); err != nil {
		return provider.Settings{}, err
	}
	return provider.Settings{
		Host:     *f.Host,
		Port:     *f.Port,
		TLSMode:  *f.TLSMode,
		Username: *f.Username,
		Password: config.Secret(*f.Password),
	}, nil
}

// validMailboxName reports whether name can be told apart in a list and used as one
// segment of a URL path.
func validMailboxName(name string) bool {
	return validName(name) && name != "." && name != ".." && !strings.Contains(name, "/")
}

// validName reports whether name can be told apart in a list.
func validName(name string) bool {
	return name != "" &&
		utf8.RuneCountInString(name) <= maxNameLength &&
		name == strings.TrimSpace(name) &&
		!strings.ContainsFunc(name, unicode.IsControl)
}

var hostNamePattern = regexp.MustCompile(`^[A-Za-z0-9_-]+(\.[A-Za-z0-9_-]+)*\.?$`)

// validHost reports whether host can be a mail server: an IP address, or a name that DNS
// can look up, where letters outside ASCII are written as "xn--...". validHostName accepts
// such letters, because URLs in Messages have them.
func validHost(host string) bool {
	if _, err := netip.ParseAddr(host); err == nil {
		return true
	}
	return len(host) <= maxHostNameLength && hostNamePattern.MatchString(host)
}

// validCredential refuses what no mail server accepts in a username or password.
func validCredential(value string) bool {
	return value != "" && !strings.ContainsFunc(value, unicode.IsControl)
}

// adminMailboxAction is adminAction for an endpoint on one Mailbox, which it finds by the
// name in the path.
func (a *API) adminMailboxAction(action string, next func(http.ResponseWriter, *http.Request, store.Mailbox) error) handler {
	return a.adminAction(action, func(w http.ResponseWriter, r *http.Request, _ session) error {
		m, err := a.store.MailboxByName(r.Context(), r.PathValue("name"))
		if err != nil {
			return mailboxError(err)
		}
		activityOf(r).setMailbox(m.Name)
		return next(w, r, m)
	})
}

// mailboxError returns what the caller sees of an error about a Mailbox or its mail
// server.
func mailboxError(err error) error {
	switch {
	case errors.Is(err, store.ErrNotFound):
		return errMailboxNotFound
	case errors.Is(err, store.ErrNameTaken):
		return invalidField("name", "Another Mailbox already has this name.")
	case errors.Is(err, provider.ErrLoginRejected):
		return errLoginRejected
	case errors.Is(err, provider.ErrLoginInterrupted):
		return errLoginInterrupted
	case errors.Is(err, provider.ErrUnreachable):
		return errMailServerUnreachable
	case errors.Is(err, provider.ErrCertificate):
		return errMailServerCertificate
	case errors.Is(err, provider.ErrFolderNotFound):
		return errFolderNotFound
	case errors.Is(err, provider.ErrMessageNotFound):
		return errMessageNotFound
	case errors.Is(err, mailbox.ErrPasswordUnreadable):
		return errPasswordUnreadable
	}
	return err
}

func (a *API) listMailboxes(w http.ResponseWriter, r *http.Request, _ session) error {
	stored, err := a.store.Mailboxes(r.Context())
	if err != nil {
		return err
	}
	list := struct {
		Mailboxes []mailboxResponse `json:"mailboxes"`
	}{Mailboxes: []mailboxResponse{}}
	for _, m := range stored {
		list.Mailboxes = append(list.Mailboxes, newMailboxResponse(m))
	}
	writeJSON(w, http.StatusOK, list)
	return nil
}

func (a *API) createMailbox(w http.ResponseWriter, r *http.Request, _ session) error {
	var fields mailboxFields
	if err := readJSON(w, r, &fields); err != nil {
		return err
	}
	if fields.Name == nil {
		return missingField("name")
	}
	settings, err := fields.settings()
	if err != nil {
		return err
	}
	created, err := a.mailboxes.Create(r.Context(), *fields.Name, settings)
	if err != nil {
		return mailboxError(err)
	}
	activityOf(r).setMailbox(created.Name)
	writeJSON(w, http.StatusCreated, newMailboxResponse(created))
	return nil
}

func (a *API) readMailbox(w http.ResponseWriter, _ *http.Request, m store.Mailbox) error {
	writeJSON(w, http.StatusOK, newMailboxResponse(m))
	return nil
}

// updateMailbox edits a Mailbox. The Activity log keeps the name it had before.
func (a *API) updateMailbox(w http.ResponseWriter, r *http.Request, m store.Mailbox) error {
	var fields mailboxFields
	if err := readJSON(w, r, &fields); err != nil {
		return err
	}
	if err := fields.validate(); err != nil {
		return err
	}
	change := mailbox.Change{
		Name:     fields.Name,
		Host:     fields.Host,
		Port:     fields.Port,
		TLSMode:  fields.TLSMode,
		Username: fields.Username,
	}
	if fields.Password != nil {
		change.Password = config.Secret(*fields.Password)
	}
	updated, err := a.mailboxes.Update(r.Context(), m.ID, change)
	if err != nil {
		return mailboxError(err)
	}
	writeJSON(w, http.StatusOK, newMailboxResponse(updated))
	return nil
}

func (a *API) deleteMailbox(w http.ResponseWriter, r *http.Request, m store.Mailbox) error {
	if err := a.store.DeleteMailbox(r.Context(), m.ID); err != nil {
		return err
	}
	w.WriteHeader(http.StatusNoContent)
	return nil
}

// testSettings tries settings that aren't saved. The saved password never takes the
// place of a missing one, because it would go to whatever host the caller names.
func (a *API) testSettings(w http.ResponseWriter, r *http.Request, _ session) error {
	var fields mailboxFields
	if err := readJSON(w, r, &fields); err != nil {
		return err
	}
	fields.Name = nil // Not needed yet, so it isn't checked either.
	settings, err := fields.settings()
	if err != nil {
		return err
	}
	if err := a.mailboxes.TestSettings(r.Context(), settings); err != nil {
		return mailboxError(err)
	}
	writeConnected(w)
	return nil
}

// testMailbox tries the saved settings, even when their login is marked as rejected.
func (a *API) testMailbox(w http.ResponseWriter, r *http.Request, m store.Mailbox) error {
	if err := a.mailboxes.Test(r.Context(), m.ID); err != nil {
		return mailboxError(err)
	}
	writeConnected(w)
	return nil
}

// writeConnected reports a connection test that succeeded.
func writeConnected(w http.ResponseWriter) {
	writeJSON(w, http.StatusOK, map[string]string{"status": "ok"})
}
