package mailbox_test

import (
	"context"
	"crypto/x509"
	"errors"
	"path/filepath"
	"slices"
	"sync"
	"testing"
	"testing/synctest"
	"time"

	goimap "github.com/emersion/go-imap/v2"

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
	return server, reaching(server, time.After)
}

// reaching returns the Provider that the service uses, with after as its clock.
func reaching(server *imaptest.Server, after func(time.Duration) <-chan time.Time) provider.Provider {
	authorities := x509.NewCertPool()
	authorities.AppendCertsFromPEM(server.AuthorityPEM)
	return imap.New(authorities, after)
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

func TestPasswordThatStoppedWorkingIsTriedOnce(t *testing.T) {
	t.Parallel()
	server, reach := startIMAP(t)
	registry := newRegistry(t, reach)
	id := create(t, registry, server, imaptest.Password)
	connect := func() error { return connectOnce(t.Context(), registry, id) }
	if err := connect(); err != nil {
		t.Fatal(err)
	}

	server.SetPassword("changed-on-the-server")
	before := server.Logins()
	for _, err := range inParallel(connect) {
		if !errors.Is(err, provider.ErrLoginRejected) {
			t.Errorf("Connect = %v, want ErrLoginRejected", err)
		}
	}
	if got := server.Logins() - before; got != 1 {
		t.Errorf("logins with the rejected password = %d, want 1", got)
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

func TestNetworkProblemOfOneLoginDoesNotFailTheOthers(t *testing.T) {
	t.Parallel()
	server, reach := startIMAP(t)
	registry := newRegistry(t, reach)
	id := create(t, registry, server, imaptest.Password)
	server.OnLogin(func(string) error {
		server.OnLogin(nil)
		return &goimap.Error{Type: goimap.StatusResponseTypeNo, Code: goimap.ResponseCodeUnavailable, Text: "Try again later"}
	})

	failed := 0
	for _, err := range inParallel(func() error { return connectOnce(t.Context(), registry, id) }) {
		switch {
		case errors.Is(err, provider.ErrUnreachable):
			failed++
		case err != nil:
			t.Errorf("Connect = %v, want success or ErrUnreachable", err)
		}
	}
	if failed != 1 {
		t.Errorf("%d callers got ErrUnreachable, want only the one whose login failed", failed)
	}
}

func TestStalledLoginHoldsUpOthersForItsTimeLimit(t *testing.T) {
	t.Parallel()
	server, _ := startIMAP(t)
	timers := make(chan chan time.Time, 10)
	registry := newRegistry(t, reaching(server, func(time.Duration) <-chan time.Time {
		timer := make(chan time.Time, 1)
		timers <- timer
		return timer
	}))
	id := create(t, registry, server, imaptest.Password)
	stalled, stop := make(chan struct{}), make(chan struct{})
	defer close(stop)
	server.OnLogin(func(string) error {
		server.OnLogin(nil)
		close(stalled)
		<-stop
		return nil
	})

	first, second := make(chan error, 1), make(chan error, 1)
	go func() { first <- connectOnce(t.Context(), registry, id) }()
	<-stalled
	<-timers // For reaching the server.
	loginTimer := <-timers
	go func() { second <- connectOnce(t.Context(), registry, id) }()
	<-timers // The second caller is on its way.

	loginTimer <- time.Now()
	if err := <-first; !errors.Is(err, provider.ErrUnreachable) {
		t.Errorf("Connect with the stalled login = %v, want ErrUnreachable", err)
	}
	if err := <-second; err != nil {
		t.Errorf("Connect of the caller that waited = %v, want success", err)
	}
}

// heldProvider is a Provider whose logins all fail, once answer is closed.
type heldProvider struct {
	answer  chan struct{}
	failure error
	// unreachable makes it wait before the login, while it connects.
	unreachable bool

	mu        sync.Mutex
	connected int
	closed    int      // Connections that were closed without a login.
	passwords []string // Of the logins, in their order.
}

func (p *heldProvider) Connect(ctx context.Context, settings provider.Settings) (provider.Connection, error) {
	p.mu.Lock()
	p.connected++
	unreachable := p.unreachable
	p.mu.Unlock()
	if unreachable {
		return nil, p.wait(ctx)
	}
	return &heldConnection{p, string(settings.Password)}, nil
}

func (p *heldProvider) wait(ctx context.Context) error {
	select {
	case <-p.answer:
		return p.failure
	case <-ctx.Done():
		return ctx.Err()
	}
}

// wantLogins checks which passwords were sent.
func (p *heldProvider) wantLogins(t *testing.T, want ...string) {
	t.Helper()
	p.mu.Lock()
	defer p.mu.Unlock()
	if !slices.Equal(p.passwords, want) {
		t.Errorf("logins with %q, want %q", p.passwords, want)
	}
}

type heldConnection struct {
	provider *heldProvider
	password string
}

func (c *heldConnection) Login(ctx context.Context) (provider.Session, error) {
	c.provider.mu.Lock()
	c.provider.passwords = append(c.provider.passwords, c.password)
	c.provider.mu.Unlock()
	return nil, c.provider.wait(ctx)
}

func (c *heldConnection) Close() {
	c.provider.mu.Lock()
	defer c.provider.mu.Unlock()
	c.provider.closed++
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
				held.wantLogins(t, "invented")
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
		if held.connected != 2 {
			t.Errorf("connections = %d, want one for each caller", held.connected)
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
		held.wantLogins(t, "invented")
	})
}

func TestCallerStopsWaitingForItsTurn(t *testing.T) {
	t.Parallel()
	synctest.Test(t, func(t *testing.T) {
		held := &heldProvider{answer: make(chan struct{}), failure: provider.ErrUnreachable}
		registry := newRegistry(t, held)
		m, err := registry.Create(t.Context(), "signup", provider.Settings{Password: config.Secret("invented")})
		if err != nil {
			t.Fatal(err)
		}
		first := make(chan error, 1)
		go func() { first <- connectOnce(t.Context(), registry, m.ID) }()
		synctest.Wait() // It has the turn now, and gets no answer.

		ctx, leave := context.WithCancel(t.Context())
		left := make(chan error, 1)
		go func() { left <- connectOnce(ctx, registry, m.ID) }()
		synctest.Wait()
		leave()
		if err := <-left; !errors.Is(err, context.Canceled) {
			t.Errorf("Connect of the caller that left = %v, want context.Canceled", err)
		}

		const patience = 30 * time.Second
		limited, cancel := context.WithTimeout(t.Context(), patience)
		defer cancel()
		startedAt := time.Now()
		if err := connectOnce(limited, registry, m.ID); !errors.Is(err, context.DeadlineExceeded) {
			t.Errorf("Connect after its time limit = %v, want context.DeadlineExceeded", err)
		}
		if waited := time.Since(startedAt); waited != patience {
			t.Errorf("Connect returned after %v, want its time limit of %v", waited, patience)
		}

		if held.closed != 2 {
			t.Errorf("closed connections = %d, want those of the two callers that stopped", held.closed)
		}
		close(held.answer)
		<-first
		held.wantLogins(t, "invented")
	})
}

func TestPasswordThatIsReplacedDuringTheWaitIsNeverSent(t *testing.T) {
	t.Parallel()
	synctest.Test(t, func(t *testing.T) {
		held := &heldProvider{answer: make(chan struct{}), failure: provider.ErrLoginRejected}
		registry := newRegistry(t, held)
		m, err := registry.Create(t.Context(), "signup", provider.Settings{Password: config.Secret("old")})
		if err != nil {
			t.Fatal(err)
		}
		errs := make(chan []error, 1)
		go func() { errs <- inParallel(func() error { return connectOnce(t.Context(), registry, m.ID) }) }()
		synctest.Wait() // One caller sends the old password, and the others wait for it.

		if _, err := registry.Update(t.Context(), m.ID, mailbox.Change{Password: config.Secret("new")}); err != nil {
			t.Fatal(err)
		}
		close(held.answer)
		for _, err := range <-errs {
			if !errors.Is(err, provider.ErrLoginRejected) {
				t.Errorf("Connect = %v, want ErrLoginRejected", err)
			}
		}
		held.wantLogins(t, "old", "new")
	})
}

func TestReachingTheServerDoesNotTakeTurns(t *testing.T) {
	t.Parallel()
	synctest.Test(t, func(t *testing.T) {
		held := &heldProvider{answer: make(chan struct{}), failure: provider.ErrUnreachable, unreachable: true}
		registry := newRegistry(t, held)
		m, err := registry.Create(t.Context(), "signup", provider.Settings{Password: config.Secret("invented")})
		if err != nil {
			t.Fatal(err)
		}
		first, second := make(chan error, 1), make(chan error, 1)
		go func() { first <- connectOnce(t.Context(), registry, m.ID) }()
		synctest.Wait() // It hangs before it can log in.

		held.mu.Lock()
		held.unreachable = false
		held.mu.Unlock()
		go func() { second <- connectOnce(t.Context(), registry, m.ID) }()
		synctest.Wait()
		held.wantLogins(t, "invented")

		close(held.answer)
		<-first
		<-second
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
