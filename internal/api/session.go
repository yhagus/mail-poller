package api

import (
	"crypto/rand"
	"crypto/sha256"
	"crypto/subtle"
	"encoding/base64"
	"errors"
	"net/http"
	"strings"
	"time"

	"github.com/yhagus/mail-poller/internal/store"
)

const (
	sessionCookie   = "mail_poller_session"
	sessionLifetime = 12 * time.Hour
	secretBytes     = 32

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
		idHash := hashSecret(cookie.Value)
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
		return missingField("password")
	}
	correct, wait := a.signInLimiter.Try(a.sourceAddr(r), func() bool {
		return equalSecrets([]byte(body.Password), a.adminPassword)
	})
	if wait > 0 {
		return rateLimited(wait)
	}
	if !correct {
		return unauthorized("The password is wrong.")
	}

	id := newSecret()
	now := a.now()
	// Expiry is stored in whole seconds.
	expiresAt := now.Add(sessionLifetime).UTC().Truncate(time.Second)
	if err := a.store.CreateSession(r.Context(), hashSecret(id), expiresAt, now); err != nil {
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

// newSecret returns a new session identifier or client secret.
func newSecret() string {
	secret := make([]byte, secretBytes)
	rand.Read(secret) // Never returns an error.
	return base64.RawURLEncoding.EncodeToString(secret)
}

// hashSecret returns the only form of a secret from newSecret that is stored. A
// plain hash is enough because the secret is long and random.
func hashSecret(secret string) []byte {
	hash := sha256.Sum256([]byte(secret))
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
		Secure:   !isLocalRequest(r),
	}
}

// forwardingHeaders are the headers a reverse proxy adds to what it passes on.
var forwardingHeaders = []string{"Forwarded", "X-Forwarded-For", "X-Forwarded-Host", "X-Forwarded-Proto"}

// isLocalRequest reports whether a browser on this machine called the service
// directly. Browsers may refuse a Secure cookie there, since it has no HTTPS. The
// Host header alone doesn't tell: a reverse proxy may replace it with the address
// it forwards to.
func isLocalRequest(r *http.Request) bool {
	for _, name := range forwardingHeaders {
		if len(r.Header.Values(name)) > 0 {
			return false
		}
	}
	peer, ok := parseAddr(r.RemoteAddr)
	return ok && peer.IsLoopback() && isLocalHost(r.Host)
}

// isLocalHost reports whether a Host header, with or without a port, names this
// machine.
func isLocalHost(hostport string) bool {
	if addr, ok := parseAddr(hostport); ok {
		return addr.IsLoopback()
	}
	name, _, _ := strings.Cut(hostport, ":")
	return strings.EqualFold(name, "localhost")
}
