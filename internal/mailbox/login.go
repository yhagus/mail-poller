package mailbox

import (
	"context"
	"errors"
	"sync/atomic"

	"github.com/yhagus/mail-poller/internal/provider"
	"github.com/yhagus/mail-poller/internal/store"
)

// errSettingsChanged means that a connection was made with settings that have been
// edited since.
var errSettingsChanged = errors.New("the Mailbox was edited during the login")

// SignIn signs in to the Mailbox with this ID. The caller must Close the session.
//
// It never tries credentials that the mail server has rejected: until the password is
// replaced or Test succeeds, it returns provider.ErrLoginRejected. Its other errors are
// those of package provider, ErrPasswordUnreadable and store.ErrNotFound.
//
// When ctx ends, it returns at once. A login that has started by then still runs to its
// answer in the background, because a rejection has to be recorded.
func (r *Registry) SignIn(ctx context.Context, id store.MailboxID) (provider.Session, error) {
	return r.connectAndLogin(ctx, id, false)
}

// Test signs in to the Mailbox with this ID, also when its login is marked as
// rejected, and signs out again. It returns the same errors as SignIn.
func (r *Registry) Test(ctx context.Context, id store.MailboxID) error {
	session, err := r.connectAndLogin(ctx, id, true)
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

// attempt is one call to SignIn or Test.
type attempt struct {
	mailboxID store.MailboxID
	// isTest makes it try credentials that the mail server has rejected.
	isTest bool
	turn   *turn
	// endedBefore is how many logins to the Mailbox had ended when the call began.
	endedBefore int64
}

// connectAndLogin reaches the mail server and then logs in. Any number of calls can reach the
// server at once, but the logins to one Mailbox take turns. Parallel requests would
// otherwise all send a password that has stopped working, until the mail server locks
// the account.
func (r *Registry) connectAndLogin(ctx context.Context, id store.MailboxID, isTest bool) (provider.Session, error) {
	turn := r.turn(id)
	call := attempt{mailboxID: id, isTest: isTest, turn: turn, endedBefore: turn.ended.Load()}
	for {
		m, err := r.mailboxFor(ctx, call)
		if err != nil {
			return nil, err
		}
		connection, err := r.reach(ctx, m)
		if err != nil {
			return nil, err
		}
		session, err := r.loginInTurn(ctx, call, connection, m.SettingsVersion)
		if !errors.Is(err, errSettingsChanged) {
			return session, err
		}
	}
}

// mailboxFor returns the Mailbox that call is about, or provider.ErrLoginRejected when
// call may not try its credentials.
func (r *Registry) mailboxFor(ctx context.Context, call attempt) (store.Mailbox, error) {
	m, err := r.store.Mailbox(ctx, call.mailboxID)
	if err != nil {
		return store.Mailbox{}, err
	}
	if m.LoginStatus == store.LoginRejected && !call.isTest {
		return store.Mailbox{}, provider.ErrLoginRejected
	}
	return m, nil
}

// loginInTurn waits until no other login to the Mailbox runs, and logs in over
// connection unless something that happened meanwhile speaks against it. It returns
// errSettingsChanged when connection was made with older settings than the current ones.
//
// The turn lasts until the login has its answer, also when the caller has left.
func (r *Registry) loginInTurn(ctx context.Context, call attempt, connection provider.Connection, settingsVersion int64) (provider.Session, error) {
	if err := call.turn.take(ctx); err != nil {
		connection.Close()
		return nil, err
	}
	m, err := r.mailboxFor(ctx, call) // Read again, because the last login may have changed it.
	switch {
	case err != nil:
	case m.SettingsVersion != settingsVersion:
		err = errSettingsChanged
	case call.isTest:
		// Requests learn of a rejection from the login status, and tests don't look at that.
		err = call.turn.failureAfter(call.endedBefore, settingsVersion)
	}
	if err != nil {
		call.turn.end()
		connection.Close()
		return nil, err
	}
	return r.inBackground(ctx, func() (provider.Session, error) {
		defer call.turn.end()
		session, err := r.login(ctx, connection, m)
		call.turn.record(settingsVersion, err)
		return session, err
	})
}

// reach connects to the mail server of m, without sending the credentials yet.
func (r *Registry) reach(ctx context.Context, m store.Mailbox) (provider.Connection, error) {
	password, err := r.passwords.decrypt(m.ID, m.EncryptedPassword)
	if err != nil {
		return nil, err
	}
	return r.provider.Connect(ctx, provider.Settings{
		Host:     m.Host,
		Port:     m.Port,
		TLSMode:  m.TLSMode,
		Username: m.Username,
		Password: password,
	})
}

// login sends the credentials over connection and saves the new login status. The status
// is saved for the settings in m only, so it never marks a password that was replaced
// meanwhile.
//
// The end of ctx doesn't end it: once the credentials are sent the answer counts, whether
// or not the caller waits for it.
func (r *Registry) login(ctx context.Context, connection provider.Connection, m store.Mailbox) (provider.Session, error) {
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
	// ended counts the logins so far.
	ended atomic.Int64

	// How the last login ended, and with which settings. Only the call that has the turn
	// uses these. failure is nil when it succeeded.
	failure         error
	settingsVersion int64
}

// take waits until no other login runs, or returns the error of ctx when that ends
// first. There is no turn to end then.
func (t *turn) take(ctx context.Context) error {
	select {
	case t.taken <- struct{}{}:
		return nil
	case <-ctx.Done():
		return ctx.Err()
	}
}

func (t *turn) end() {
	<-t.taken
}

// record keeps how a login with these settings ended. err is nil when it succeeded.
func (t *turn) record(settingsVersion int64, err error) {
	t.settingsVersion, t.failure = settingsVersion, err
	t.ended.Add(1)
}

// failureAfter returns the failure of the last login, if that used these settings and
// ended after the first endedBefore ones.
func (t *turn) failureAfter(endedBefore, settingsVersion int64) error {
	if t.ended.Load() == endedBefore || t.settingsVersion != settingsVersion {
		return nil
	}
	return t.failure
}

// turn returns the one turn of the Mailbox with this ID.
func (r *Registry) turn(id store.MailboxID) *turn {
	r.mu.Lock()
	defer r.mu.Unlock()
	if r.turns[id] == nil {
		r.turns[id] = &turn{taken: make(chan struct{}, 1)}
	}
	return r.turns[id]
}
