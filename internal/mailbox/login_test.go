package mailbox_test

import (
	"context"
	"crypto/x509"
	"errors"
	"path/filepath"
	"sync"
	"testing"
	"testing/synctest"
	"time"

	"github.com/yhagus/mail-poller/internal/config"
	"github.com/yhagus/mail-poller/internal/imaptest"
	"github.com/yhagus/mail-poller/internal/mailbox"
	"github.com/yhagus/mail-poller/internal/provider"
	"github.com/yhagus/mail-poller/internal/provider/imap"
	"github.com/yhagus/mail-poller/internal/store"
)

// These tests use the package directly, because they are about parallel logins, and
// a caller of the API can't tell when another request is waiting.

const testEncryptionKey = "only-for-tests-0123456789abcdef!" // 32 bytes, invented.

func newRegistry(t *testing.T, reach provider.Provider) *mailbox.Registry {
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
	registry, err := mailbox.NewRegistry(dataStore, reach, config.Secret(testEncryptionKey), time.Now)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { registry.Close(context.Background()) })
	return registry
}

// create registers a Mailbox with this password on server and returns its ID.
func create(t *testing.T, registry *mailbox.Registry, server *imaptest.Server, password string) string {
	t.Helper()
	m, err := registry.Create(t.Context(), "signup", provider.Settings{
		Host:     imaptest.Host,
		Port:     server.ImplicitTLSPort,
		TLSMode:  provider.ImplicitTLS,
		Username: imaptest.Username,
		Password: config.Secret(password),
	})
	if err != nil {
		t.Fatal(err)
	}
	return m.ID
}

func startIMAP(t *testing.T) (*imaptest.Server, provider.Provider) {
	t.Helper()
	server, err := imaptest.Start(t.Output())
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		if err := server.Close(); err != nil {
			t.Error(err)
		}
	})
	authorities := x509.NewCertPool()
	authorities.AppendCertsFromPEM(server.AuthorityPEM)
	return server, imap.New(authorities, time.After)
}

// inParallel calls connect several times at once and returns the errors.
func inParallel(connect func() error) []error {
	const callers = 8
	errs := make([]error, callers)
	var wg sync.WaitGroup
	for i := range callers {
		wg.Go(func() { errs[i] = connect() })
	}
	wg.Wait()
	return errs
}

func connectOnce(ctx context.Context, registry *mailbox.Registry, id string) error {
	session, err := registry.Connect(ctx, id)
	if err != nil {
		return err
	}
	session.Close()
	return nil
}

func TestRejectedLoginIsTriedOnce(t *testing.T) {
	t.Parallel()
	server, reach := startIMAP(t)
	registry := newRegistry(t, reach)
	id := create(t, registry, server, "wrong")

	connect := func() error { return connectOnce(t.Context(), registry, id) }
	for _, err := range append(inParallel(connect), connect()) {
		if !errors.Is(err, provider.ErrLoginRejected) {
			t.Errorf("Connect = %v, want ErrLoginRejected", err)
		}
	}
	if got := server.Logins(); got != 1 {
		t.Errorf("logins = %d, want 1", got)
	}

	if _, err := registry.Update(t.Context(), id, mailbox.Change{Password: config.Secret(imaptest.Password)}); err != nil {
		t.Fatal(err)
	}
	if err := connect(); err != nil {
		t.Errorf("Connect with the replaced password = %v, want success", err)
	}
}

func TestSuccessfulTestLiftsARejection(t *testing.T) {
	t.Parallel()
	server, reach := startIMAP(t)
	registry := newRegistry(t, reach)
	server.SetPassword("another")
	id := create(t, registry, server, imaptest.Password)
	if err := connectOnce(t.Context(), registry, id); !errors.Is(err, provider.ErrLoginRejected) {
		t.Fatalf("Connect = %v, want ErrLoginRejected", err)
	}

	server.SetPassword(imaptest.Password)
	if err := connectOnce(t.Context(), registry, id); !errors.Is(err, provider.ErrLoginRejected) {
		t.Errorf("Connect before the test = %v, want ErrLoginRejected without a login", err)
	}
	if err := registry.Test(t.Context(), id); err != nil {
		t.Errorf("Test = %v, want success", err)
	}
	for _, err := range inParallel(func() error { return connectOnce(t.Context(), registry, id) }) {
		if err != nil {
			t.Errorf("Connect after the test = %v, want success", err)
		}
	}
}

// heldProvider is a Provider whose logins all fail, once answer is closed.
type heldProvider struct {
	answer  chan struct{}
	failure error
	// unreachable makes it wait before the login, while it connects.
	unreachable bool

	mu       sync.Mutex
	attempts int
}

func (p *heldProvider) Connect(ctx context.Context, _ provider.Settings) (provider.Connection, error) {
	p.mu.Lock()
	p.attempts++
	p.mu.Unlock()
	if p.unreachable {
		return nil, p.wait(ctx)
	}
	return heldConnection{p}, nil
}

func (p *heldProvider) wait(ctx context.Context) error {
	select {
	case <-p.answer:
		return p.failure
	case <-ctx.Done():
		return ctx.Err()
	}
}

type heldConnection struct{ provider *heldProvider }

func (c heldConnection) Login(ctx context.Context) (provider.Session, error) {
	return nil, c.provider.wait(ctx)
}

func TestCallersThatWaitShareAFailedLogin(t *testing.T) {
	t.Parallel()
	for name, failure := range map[string]error{
		"rejected":    provider.ErrLoginRejected,
		"unreachable": provider.ErrUnreachable,
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			synctest.Test(t, func(t *testing.T) {
				held := &heldProvider{answer: make(chan struct{}), failure: failure}
				registry := newRegistry(t, held)
				m, err := registry.Create(t.Context(), "signup", provider.Settings{Password: config.Secret("invented")})
				if err != nil {
					t.Fatal(err)
				}

				errs := make(chan []error, 1)
				go func() { errs <- inParallel(func() error { return registry.Test(t.Context(), m.ID) }) }()
				synctest.Wait() // One caller logs in, and the others wait for it.
				close(held.answer)

				for _, err := range <-errs {
					if !errors.Is(err, failure) {
						t.Errorf("Test = %v, want %v", err, failure)
					}
				}
				if held.attempts != 1 {
					t.Errorf("logins = %d, want 1", held.attempts)
				}
			})
		})
	}
}

func TestCallerThatLeavesWhileConnectingDoesNotFailTheOnesThatWait(t *testing.T) {
	t.Parallel()
	synctest.Test(t, func(t *testing.T) {
		held := &heldProvider{answer: make(chan struct{}), failure: provider.ErrUnreachable, unreachable: true}
		registry := newRegistry(t, held)
		m, err := registry.Create(t.Context(), "signup", provider.Settings{Password: config.Secret("invented")})
		if err != nil {
			t.Fatal(err)
		}
		ctx, leave := context.WithCancel(t.Context())
		first, second := make(chan error, 1), make(chan error, 1)
		go func() { first <- registry.Test(ctx, m.ID) }()
		synctest.Wait()
		go func() { second <- registry.Test(t.Context(), m.ID) }()
		synctest.Wait()

		leave()
		if err := <-first; !errors.Is(err, context.Canceled) {
			t.Errorf("Test of the caller that left = %v, want context.Canceled", err)
		}
		synctest.Wait()
		close(held.answer)
		if err := <-second; !errors.Is(err, provider.ErrUnreachable) {
			t.Errorf("Test of the caller that waited = %v, want its own answer", err)
		}
		if held.attempts != 2 {
			t.Errorf("attempts = %d, want 2", held.attempts)
		}
	})
}

func TestRejectionCountsAfterItsCallerHasLeft(t *testing.T) {
	t.Parallel()
	synctest.Test(t, func(t *testing.T) {
		held := &heldProvider{answer: make(chan struct{}), failure: provider.ErrLoginRejected}
		registry := newRegistry(t, held)
		m, err := registry.Create(t.Context(), "signup", provider.Settings{Password: config.Secret("invented")})
		if err != nil {
			t.Fatal(err)
		}
		ctx, leave := context.WithCancel(t.Context())
		first, second := make(chan error, 1), make(chan error, 1)
		go func() { first <- connectOnce(ctx, registry, m.ID) }()
		synctest.Wait() // The credentials are sent now.
		go func() { second <- connectOnce(t.Context(), registry, m.ID) }()
		synctest.Wait()

		leave()
		if err := <-first; !errors.Is(err, context.Canceled) {
			t.Errorf("Connect of the caller that left = %v, want context.Canceled at once", err)
		}
		close(held.answer)
		for _, err := range []error{<-second, connectOnce(t.Context(), registry, m.ID)} {
			if !errors.Is(err, provider.ErrLoginRejected) {
				t.Errorf("Connect afterwards = %v, want ErrLoginRejected", err)
			}
		}
		if held.attempts != 1 {
			t.Errorf("logins = %d, want 1", held.attempts)
		}
	})
}

func TestCloseCutsOffALoginThatGetsNoAnswer(t *testing.T) {
	t.Parallel()
	synctest.Test(t, func(t *testing.T) {
		registry := newRegistry(t, &heldProvider{answer: make(chan struct{})})
		m, err := registry.Create(t.Context(), "signup", provider.Settings{Password: config.Secret("invented")})
		if err != nil {
			t.Fatal(err)
		}
		ctx, leave := context.WithCancel(t.Context())
		left := make(chan error, 1)
		go func() { left <- connectOnce(ctx, registry, m.ID) }()
		synctest.Wait()
		leave()
		<-left

		const patience = 10 * time.Second
		limited, cancel := context.WithTimeout(t.Context(), patience)
		defer cancel()
		startedAt := time.Now()
		registry.Close(limited) // Would wait forever without the limit.
		if waited := time.Since(startedAt); waited != patience {
			t.Errorf("Close returned after %v, want it to give the login all of %v", waited, patience)
		}
	})
}
