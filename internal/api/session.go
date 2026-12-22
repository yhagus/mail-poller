package api

import (
	"crypto/rand"
	"crypto/sha256"
	"crypto/subtle"
	"encoding/base64"
	"errors"
	"net"
	"net/http"
	"net/netip"
	"strings"
	"time"

	"github.com/yhagus/mail-poller/internal/store"
)

const (
	sessionCookie   = "mail_poller_session"
	sessionLifetime = 12 * time.Hour
	sessionIDBytes  = 32

	maxFailedSignIns   = 10
	failedSignInWindow = 15 * time.Minute
)

// session is the administrator's session behind a request.
type session struct {
	idHash    []byte
	expiresAt time.Time
}

// sessionResponse describes a session to the administrator who holds it.
type sessionResponse struct {
	ExpiresAt time.Time `json:"expiresAt"`
}

// requireSession wraps a management endpoint so that it runs only with a valid
// session. Every endpoint under /api/v1/admin except sign-in goes through it.
func (a *API) requireSession(next func(http.ResponseWriter, *http.Request, session) error) handler {
	return func(w http.ResponseWriter, r *http.Request) error {
		errNoSession := unauthorized("Sign in first. There is no session, or it has ended.")
		cookie, err := r.Cookie(sessionCookie)
		if err != nil {
			return errNoSession
		}
		idHash := hashSessionID(cookie.Value)
		expiresAt, err := a.store.SessionExpiry(r.Context(), idHash, a.now())
		if errors.Is(err, store.ErrNotFound) {
			return errNoSession
		}
		if err != nil {
			return err
		}
		return next(w, r, session{idHash: idHash, expiresAt: expiresAt})
	}
}

func (a *API) signIn(w http.ResponseWriter, r *http.Request) error {
	var body struct {
		Password string `json:"password"`
	}
	if err := readJSON(w, r, &body); err != nil {
		return err
	}
	if body.Password == "" {
		return invalidField("password", `"password" is required.`)
	}
	source := a.sourceAddr(r)
	if wait := a.signInLimiter.Blocked(source); wait > 0 {
		return rateLimited(wait)
	}
	if !equalSecrets([]byte(body.Password), a.adminPassword) {
		a.signInLimiter.Failed(source)
		return unauthorized("The password is wrong.")
	}

	id := newSessionID()
	now := a.now()
	// Expiry is stored in whole seconds.
	expiresAt := now.Add(sessionLifetime).UTC().Truncate(time.Second)
	if err := a.store.CreateSession(r.Context(), hashSessionID(id), expiresAt, now); err != nil {
		return err
	}
	http.SetCookie(w, newSessionCookie(r, id, int(sessionLifetime.Seconds())))
	writeJSON(w, http.StatusOK, sessionResponse{ExpiresAt: expiresAt})
	return nil
}

func (a *API) currentSession(w http.ResponseWriter, _ *http.Request, s session) error {
	writeJSON(w, http.StatusOK, sessionResponse{ExpiresAt: s.expiresAt})
	return nil
}

func (a *API) signOut(w http.ResponseWriter, r *http.Request, s session) error {
	if err := a.store.DeleteSession(r.Context(), s.idHash); err != nil {
		return err
	}
	const deleteNow = -1
	http.SetCookie(w, newSessionCookie(r, "", deleteNow))
	w.WriteHeader(http.StatusNoContent)
	return nil
}

// equalSecrets compares in constant time. Hashing first hides the length too.
func equalSecrets(a, b []byte) bool {
	hashA, hashB := sha256.Sum256(a), sha256.Sum256(b)
	return subtle.ConstantTimeCompare(hashA[:], hashB[:]) == 1
}

func newSessionID() string {
	id := make([]byte, sessionIDBytes)
	rand.Read(id) // Never returns an error.
	return base64.RawURLEncoding.EncodeToString(id)
}

// hashSessionID returns the only form of a session identifier that is stored. A
// plain hash is enough because the identifier is long and random.
func hashSessionID(id string) []byte {
	hash := sha256.Sum256([]byte(id))
	return hash[:]
}

func newSessionCookie(r *http.Request, value string, maxAge int) *http.Cookie {
	return &http.Cookie{
		Name:     sessionCookie,
		Value:    value,
		Path:     "/",
		MaxAge:   maxAge,
		HttpOnly: true,
		SameSite: http.SameSiteStrictMode,
		Secure:   !isLocalHost(r.Host),
	}
}

// isLocalHost reports whether a Host header, with or without a port, names this
// machine. Browsers may refuse a Secure cookie there, since it has no HTTPS.
func isLocalHost(hostport string) bool {
	host, _, err := net.SplitHostPort(hostport)
	if err != nil { // No port.
		host = strings.Trim(hostport, "[]")
	}
	if strings.EqualFold(host, "localhost") {
		return true
	}
	addr, err := netip.ParseAddr(host)
	return err == nil && addr.Unmap().IsLoopback()
}
