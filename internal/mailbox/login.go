package mailbox

import (
	"context"
	"errors"

	"github.com/yhagus/mail-poller/internal/provider"
	"github.com/yhagus/mail-poller/internal/store"
)

// Connect signs in to the Mailbox with this ID. The caller must Close the session.
//
// It never tries credentials that the mail server has rejected: until the password is
// replaced or Test succeeds, it returns provider.ErrLoginRejected without connecting.
// Its other errors are those of package provider, ErrPasswordUnreadable and
// store.ErrNotFound.
//
// When ctx ends, it returns at once. A login that has started by then still runs to its
// answer in the background, because a rejection has to be recorded.
func (r *Registry) Connect(ctx context.Context, id string) (provider.Session, error) {
	m, err := r.store.Mailbox(ctx, id)
	if err != nil {
		return nil, err
	}
	if m.LoginStatus == store.LoginOK {
		return r.inBackground(ctx, func() (provider.Session, error) { return r.login(ctx, m) })
	}
	return r.loginInTurn(ctx, id, false)
}

// Test signs in to the Mailbox with this ID, also when its login is marked as
// rejected, and signs out again. It returns the same errors as Connect.
func (r *Registry) Test(ctx context.Context, id string) error {
	session, err := r.loginInTurn(ctx, id, true)
	if err != nil {
		return err
	}
	session.Close()
	return nil
}

// Close waits for the logins that still run in the background. When ctx ends first, it
// cuts them off. Nothing may use the registry any more when Close is called.
func (r *Registry) Close(ctx context.Context) {
	defer r.cutOffLogins() // Frees the context when nothing had to be cut off.
	stop := context.AfterFunc(ctx, r.cutOffLogins)
	defer stop()
	r.logins.Wait()
}

// inBackground returns what login returns, or the error of ctx when that ends first.
// login then runs on, and nobody uses the session it returns.
func (r *Registry) inBackground(ctx context.Context, login func() (provider.Session, error)) (provider.Session, error) {
	type result struct {
		session provider.Session
		err     error
	}
	results := make(chan result)
	r.logins.Go(func() {
		session, err := login()
		select {
		case results <- result{session, err}:
		case <-ctx.Done():
			if err == nil {
				session.Close()
			}
		}
	})
	select {
	case res := <-results:
		return res.session, res.err
	case <-ctx.Done():
		return nil, ctx.Err()
	}
}

// loginInTurn logs in while no other call does so for the same Mailbox. Parallel
// requests would otherwise repeat a wrong password until the mail server locks the
// account. A call that had to wait shares the failure of the login it waited for.
//
// The turn lasts until the login has its answer, also when the caller has left.
func (r *Registry) loginInTurn(ctx context.Context, id string, evenIfRejected bool) (provider.Session, error) {
	turn := r.turn(id)
	waited, err := turn.take(ctx)
	if err != nil {
		return nil, err
	}
	return r.inBackground(ctx, func() (provider.Session, error) {
		defer turn.end()

		m, err := r.store.Mailbox(ctx, id) // Read only now, because the last login may have changed it.
		if err != nil {
			return nil, err
		}
		if m.LoginStatus == store.LoginRejected && !evenIfRejected {
			return nil, provider.ErrLoginRejected
		}
		if waited && turn.failure != nil && turn.settingsVersion == m.SettingsVersion {
			return nil, turn.failure
		}

		session, err := r.login(ctx, m)
		turn.settingsVersion, turn.failure = m.SettingsVersion, err
		if ctx.Err() != nil && errors.Is(err, ctx.Err()) {
			turn.failure = nil // This caller left, which says nothing about the Mailbox.
		}
		return session, err
	})
}

// login logs in with the settings in m and saves the new login status. The status is
// saved for those settings only, so it never marks a password that was replaced
// meanwhile.
//
// ctx can end it only until the credentials are sent. After that the answer counts,
// whether or not the caller waits for it.
func (r *Registry) login(ctx context.Context, m store.Mailbox) (provider.Session, error) {
	password, err := r.passwords.decrypt(m.ID, m.EncryptedPassword)
	if err != nil {
		return nil, err
	}
	connection, err := r.provider.Connect(ctx, provider.Settings{
		Host:     m.Host,
		Port:     m.Port,
		TLSMode:  provider.TLSMode(m.TLSMode),
		Username: m.Username,
		Password: password,
	})
	if err != nil {
		return nil, err
	}
	session, err := connection.Login(r.running)
	if errors.Is(err, provider.ErrLoginRejected) {
		if err := r.saveLoginStatus(ctx, m, store.LoginRejected); err != nil {
			return nil, err
		}
		return nil, err
	}
	if err != nil {
		return nil, err
	}
	if m.LoginStatus != store.LoginOK {
		if err := r.saveLoginStatus(ctx, m, store.LoginOK); err != nil {
			session.Close()
			return nil, err
		}
	}
	return session, nil
}

// saveLoginStatus saves status even when ctx has ended, so that a rejected login isn't
// tried again only because its caller left.
func (r *Registry) saveLoginStatus(ctx context.Context, m store.Mailbox, status store.LoginStatus) error {
	return r.store.SetLoginStatus(context.WithoutCancel(ctx), m.ID, m.SettingsVersion, status)
}

// turn lets the logins to one Mailbox take turns.
type turn struct {
	// taken is full while a login runs. It is a channel so that waiting can end early.
	taken chan struct{}

	// How the last login ended, and with which settings. Only the login that has the
	// turn uses these.
	failure         error
	settingsVersion int64
}

// take waits until no other login runs, and reports whether it had to wait. After an
// error there is no turn to end.
func (t *turn) take(ctx context.Context) (waited bool, err error) {
	select {
	case t.taken <- struct{}{}:
		return false, nil
	default:
	}
	select {
	case t.taken <- struct{}{}:
		return true, nil
	case <-ctx.Done():
		return true, ctx.Err()
	}
}

func (t *turn) end() {
	<-t.taken
}

// turn returns the one turn of the Mailbox with this ID.
func (r *Registry) turn(id string) *turn {
	r.mu.Lock()
	defer r.mu.Unlock()
	if r.turns[id] == nil {
		r.turns[id] = &turn{taken: make(chan struct{}, 1)}
	}
	return r.turns[id]
}
