package service_test

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"maps"
	"net/http"
	"net/url"
	"reflect"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/emersion/go-imap/v2"
	"github.com/emersion/go-imap/v2/imapserver/imapmemserver"

	"github.com/yhagus/mail-poller/internal/imaptest"
)

// defaultInterval is how long a Poll waits between two checks unless told otherwise.
const defaultInterval = 3 * time.Second

// receivedAt is when every Message that a test delivers arrived, by the mail server's
// clock. It is long before the test's own time, because clocks must not matter.
var receivedAt = time.Date(2025, 11, 30, 23, 59, 58, 0, time.FixedZone("", 7*60*60))

// message is a Message as the API returns it.
type message struct {
	Sender     *address  `json:"sender"`
	Recipients []address `json:"recipients"`
	Subject    string    `json:"subject"`
	ReceivedAt time.Time `json:"receivedAt"`
	Text       *string   `json:"text"`
	HTML       *string   `json:"html"`
}

type address struct {
	Address string  `json:"address"`
	Name    *string `json:"name"`
}

// pollFixture is a service with the Mailbox "signup" on a mail server, and a Client
// that can use it.
type pollFixture struct {
	*testService
	t      *testing.T
	mail   *imaptest.Server
	admin  *apiCaller
	caller *apiCaller
	client issuedClient
}

// startPolling starts a mail server without the capabilities that it names.
func startPolling(t *testing.T, without ...imap.Cap) *pollFixture {
	t.Helper()
	server := startIMAP(t, without...)
	s := startService(t, trusting(t, server))
	admin := s.administrator(t)
	admin.createMailbox("signup", accountOn(server, nil))
	return &pollFixture{
		testService: s, t: t, mail: server, admin: admin,
		caller: s.newCaller(t), client: admin.createClient("Rina", "signup"),
	}
}

func bookmarksPath(mailboxName string) string {
	return ownMailboxesPath + "/" + url.PathEscape(mailboxName) + "/bookmarks"
}

func pollPath(mailboxName string) string {
	return ownMailboxesPath + "/" + url.PathEscape(mailboxName) + "/poll"
}

// deliver puts a Message in a folder. Lines in raw end with "\n".
func (f *pollFixture) deliver(folder, raw string) imap.UID {
	f.t.Helper()
	content := strings.ReplaceAll(raw, "\n", "\r\n")
	data, err := f.mail.Account.Append(folder, bytes.NewReader([]byte(content)), &imap.AppendOptions{Time: receivedAt})
	if err != nil {
		f.t.Fatal(err)
	}
	return data.UID
}

// mailTo returns a Message with this recipient and subject.
func mailTo(recipient, subject string) string {
	return "From: Shop <noreply@shop.example>\nTo: " + recipient + "\nSubject: " + subject + "\n\nHello.\n"
}

// bookmark takes a Bookmark on "signup". body is nil for the Inbox.
func (f *pollFixture) bookmark(body any) string {
	f.t.Helper()
	res := f.caller.request("POST", bookmarksPath("signup"), body, as(f.client))
	res.wantStatus(http.StatusOK)
	var taken map[string]string
	res.decode(&taken)
	if len(taken) != 1 || taken["bookmark"] == "" {
		f.t.Fatalf("body = %s, want only a Bookmark", res.body)
	}
	return taken["bookmark"]
}

// poll sends a Poll of "signup" and waits for its response.
func (f *pollFixture) poll(fields map[string]any) response {
	f.t.Helper()
	return f.caller.request("POST", pollPath("signup"), fields, as(f.client))
}

// startPoll sends a Poll of "signup" that stays open.
func (f *pollFixture) startPoll(fields map[string]any) <-chan response {
	answered := make(chan response, 1)
	go func() {
		res, err := f.caller.send("POST", pollPath("signup"), fields, as(f.client))
		if err != nil {
			f.t.Error(err)
		}
		answered <- res
	}()
	return answered
}

// wantMessage returns the Message of a Poll that succeeded.
func (r response) wantMessage() message {
	r.t.Helper()
	r.wantStatus(http.StatusOK)
	var found struct {
		Message *message `json:"message"`
	}
	r.decode(&found)
	if found.Message == nil {
		r.t.Fatalf("%s: body = %s, want a Message", r.request, r.body)
	}
	return *found.Message
}

func TestPollWaitsForAMessageNewerThanTheBookmark(t *testing.T) {
	t.Parallel()
	f := startPolling(t)
	f.deliver("INBOX", mailTo("qa@example.test", "Too old"))
	bookmark := f.bookmark(nil)

	answered := f.startPoll(map[string]any{"bookmark": bookmark})
	f.clock.waitForTimerIn(t, defaultInterval)
	f.deliver("INBOX", `From: "Toko Budi" <noreply@shop.example>
To: QA <qa+7@example.test>, second@example.test
Cc: third@example.test
Subject: Kode verifikasi
Content-Type: multipart/alternative; boundary=b

--b
Content-Type: text/plain; charset=utf-8

Kode Anda 482913
Terima kasih
--b
Content-Type: text/html; charset=utf-8

<p>Kode Anda <b>482913</b></p>
--b--
`)
	f.clock.Advance(defaultInterval)

	res := <-answered
	want := message{
		Sender: &address{"noreply@shop.example", new("Toko Budi")},
		Recipients: []address{
			{"qa+7@example.test", new("QA")}, {"second@example.test", nil}, {"third@example.test", nil},
		},
		Subject:    "Kode verifikasi",
		ReceivedAt: receivedAt.UTC(),
		Text:       new("Kode Anda 482913\nTerima kasih"),
		HTML:       new("<p>Kode Anda <b>482913</b></p>"),
	}
	if got := res.wantMessage(); !reflect.DeepEqual(got, want) {
		t.Errorf("Message = %s, want %+v", res.body, want)
	}
}

// pollOnce polls with a new Bookmark for what deliver puts in the Inbox.
func (f *pollFixture) pollOnce(deliver func(), filters map[string]any) response {
	f.t.Helper()
	fields := map[string]any{"bookmark": f.bookmark(nil), "timeoutSeconds": 0}
	maps.Copy(fields, filters)
	deliver()
	return f.poll(fields)
}

// wantTimeout checks a Poll that found nothing, and how many Messages it rejected.
func (r response) wantTimeout(rejected int) {
	r.t.Helper()
	if details := r.wantError(http.StatusRequestTimeout, "poll_timeout"); details["rejectedMessages"] != float64(rejected) {
		r.t.Errorf("%s: details = %v, want %d rejected Messages", r.request, details, rejected)
	}
}

// inboxStatus returns everything about the Inbox that reading it could change.
func (f *pollFixture) inboxStatus() imap.StatusData {
	f.t.Helper()
	data, err := f.mail.Account.Status("INBOX", &imap.StatusOptions{NumMessages: true, NumUnseen: true, NumDeleted: true, Size: true, UIDNext: true})
	if err != nil {
		f.t.Fatal(err)
	}
	return *data
}

func TestPollReturnsTheOldestMatchAndChangesNothing(t *testing.T) {
	t.Parallel()
	f := startPolling(t)
	f.deliver("INBOX", mailTo("qa@example.test", "Before"))
	bookmark := f.bookmark(nil)
	for _, subject := range []string{"First", "Second", "Third"} {
		f.deliver("INBOX", mailTo("qa@example.test", subject))
	}
	before := f.inboxStatus()

	for _, tt := range []struct{ filter, want string }{
		{"", "First"}, {"", "First"}, // The first Poll didn't use it up.
		{"second", "Second"}, {"", "First"},
	} {
		fields := map[string]any{"bookmark": bookmark, "timeoutSeconds": 0}
		if tt.filter != "" {
			fields["subject"] = tt.filter
		}
		if got := f.poll(fields).wantMessage(); got.Subject != tt.want {
			t.Errorf("subject with filter %q = %q, want %q", tt.filter, got.Subject, tt.want)
		}
	}
	if after := f.inboxStatus(); !reflect.DeepEqual(after, before) {
		t.Errorf("folder after the Polls = %+v, want it unchanged: %+v", after, before)
	}
}

// remove deletes a Message from the Inbox, as another mail client would.
func (f *pollFixture) remove(number imap.UID) {
	f.t.Helper()
	f.flag(number, imap.FlagDeleted)
	f.expunge()
}

// flag adds a flag to a Message in the Inbox, as another mail client would.
func (f *pollFixture) flag(number imap.UID, flag imap.Flag) {
	f.t.Helper()
	f.asOtherClient(func(other *imapmemserver.UserSession) error {
		return other.Store(nil, imap.UIDSetNum(number), &imap.StoreFlags{Op: imap.StoreFlagsAdd, Flags: []imap.Flag{flag}, Silent: true}, nil)
	})
}

// expunge removes the Messages in the Inbox that are flagged as deleted.
func (f *pollFixture) expunge() {
	f.t.Helper()
	f.asOtherClient(func(other *imapmemserver.UserSession) error { return other.Expunge(nil, nil) })
}

// asOtherClient changes the Inbox over a connection of its own.
func (f *pollFixture) asOtherClient(change func(*imapmemserver.UserSession) error) {
	f.t.Helper()
	other := imapmemserver.NewUserSession(f.mail.Account)
	defer other.Close()
	if _, err := other.Select("INBOX", nil); err != nil {
		f.t.Fatal(err)
	}
	if err := change(other); err != nil {
		f.t.Fatal(err)
	}
}

func TestOldMessageIsNeverNew(t *testing.T) {
	t.Parallel()
	f := startPolling(t)
	nothing := func() {}

	f.pollOnce(nothing, nil).wantTimeout(0) // The Inbox is empty.
	f.deliver("INBOX", mailTo("qa@example.test", "Old"))
	f.pollOnce(nothing, nil).wantTimeout(0)

	newest := f.deliver("INBOX", mailTo("qa@example.test", "Deleted before the Bookmark"))
	f.remove(newest)
	f.pollOnce(nothing, nil).wantTimeout(0)
	f.pollOnce(func() {
		f.remove(f.deliver("INBOX", mailTo("qa@example.test", "Deleted after the Bookmark")))
	}, nil).wantTimeout(0)

	res := f.pollOnce(func() { f.deliver("INBOX", mailTo("qa@example.test", "New")) }, nil)
	if got := res.wantMessage(); got.Subject != "New" {
		t.Errorf("subject = %q, want the new Message", got.Subject)
	}
}

func TestBookmarkCanBeInAnotherFolder(t *testing.T) {
	t.Parallel()
	f := startPolling(t)
	const folder = "Uji coba/Kode & é"
	if err := f.mail.Account.Create(folder, nil); err != nil {
		t.Fatal(err)
	}
	inFolder := f.bookmark(map[string]any{"folder": folder})
	inInbox := []string{f.bookmark(nil), f.bookmark(map[string]any{}), f.bookmark(map[string]any{"folder": nil}), f.bookmark(map[string]any{"folder": "inbox"})}

	f.deliver(folder, mailTo("qa@example.test", "In the folder"))
	f.deliver("INBOX", mailTo("qa@example.test", "In the Inbox"))

	poll := func(bookmark string) string {
		t.Helper()
		return f.poll(map[string]any{"bookmark": bookmark, "timeoutSeconds": 0}).wantMessage().Subject
	}
	if got := poll(inFolder); got != "In the folder" {
		t.Errorf("subject = %q, want the one in the folder", got)
	}
	for _, bookmark := range inInbox {
		if got := poll(bookmark); got != "In the Inbox" {
			t.Errorf("subject = %q, want the one in the Inbox", got)
		}
	}
}

func TestFilters(t *testing.T) {
	t.Parallel()
	f := startPolling(t)
	const raw = `Delivered-To: final@example.test
X-Original-To: <original@example.test>
Envelope-To: exim@example.test, exim2@example.test
X-Envelope-To: filter@example.test
X-Delivered-To: cyrus@example.test
From: "a@shop.example" <NoReply@Shop.example>
To: QA <qa+7@example.test>,
 Second <second@example.test>
Cc: copy@example.test
Reply-To: help@shop.example
Subject: =?utf-8?q?Kode_verifikasi_=C3=89?= Toko

Not in the subject: secret-word, body@example.test
`
	tests := map[string]struct {
		filters map[string]any
		want    bool
	}{
		"To":                         {map[string]any{"recipient": "qa+7@example.test"}, true},
		"To in another case":         {map[string]any{"recipient": "QA+7@Example.TEST"}, true},
		"second in To":               {map[string]any{"recipient": "second@example.test"}, true},
		"Cc":                         {map[string]any{"recipient": "copy@example.test"}, true},
		"Delivered-To":               {map[string]any{"recipient": "Final@example.test"}, true},
		"X-Original-To":              {map[string]any{"recipient": "original@example.test"}, true},
		"Envelope-To":                {map[string]any{"recipient": "exim2@example.test"}, true},
		"X-Envelope-To":              {map[string]any{"recipient": "filter@example.test"}, true},
		"X-Delivered-To":             {map[string]any{"recipient": "cyrus@example.test"}, true},
		"recipient without its tag":  {map[string]any{"recipient": "qa@example.test"}, false},
		"recipient with another tag": {map[string]any{"recipient": "qa+77@example.test"}, false},
		"part of a recipient":        {map[string]any{"recipient": "example.test"}, false},
		"name of a recipient":        {map[string]any{"recipient": "Second"}, false},
		"sender as recipient":        {map[string]any{"recipient": "noreply@shop.example"}, false},
		"address in the body":        {map[string]any{"recipient": "body@example.test"}, false},

		"sender":                 {map[string]any{"sender": "noreply@shop.example"}, true},
		"part of the sender":     {map[string]any{"sender": "reply@shop.example"}, false},
		"name of the sender":     {map[string]any{"sender": "a@shop.example"}, false},
		"Reply-To as the sender": {map[string]any{"sender": "help@shop.example"}, false},

		"part of the subject":  {map[string]any{"subject": "VERIFIKASI é t"}, true},
		"text not in the body": {map[string]any{"subject": "secret-word"}, false},

		"all three": {map[string]any{"recipient": "qa+7@example.test", "sender": "noreply@shop.example", "subject": "kode"}, true},
		"one wrong": {map[string]any{"recipient": "qa+7@example.test", "sender": "noreply@shop.example", "subject": "code"}, false},
	}
	for name, tt := range tests {
		res := f.pollOnce(func() { f.deliver("INBOX", raw) }, tt.filters)
		if got := res.status == http.StatusOK; got != tt.want {
			t.Errorf("%s: matched = %t, want %t; body: %s", name, got, tt.want, res.body)
		}
		if !tt.want {
			res.wantTimeout(1)
		}
	}
}

// nextCheck lets a Poll that waits for exactly d make its next check.
func (f *pollFixture) nextCheck(d time.Duration) {
	f.t.Helper()
	f.clock.waitForTimerIn(f.t, d)
	f.clock.Advance(d)
}

func TestLastCheckIsMadeWhenTheTimeoutEnds(t *testing.T) {
	t.Parallel()
	f := startPolling(t)
	fields := map[string]any{"bookmark": f.bookmark(nil), "timeoutSeconds": 10, "intervalSeconds": 4}
	const untilTimeout = 2 * time.Second // After checks at 0, 4 and 8 seconds.

	answered := f.startPoll(fields)
	f.nextCheck(4 * time.Second)
	f.nextCheck(4 * time.Second)
	f.nextCheck(untilTimeout)
	res := <-answered
	res.wantTimeout(0)

	answered = f.startPoll(fields)
	f.nextCheck(4 * time.Second)
	f.nextCheck(4 * time.Second)
	f.clock.waitForTimerIn(t, untilTimeout)
	f.deliver("INBOX", mailTo("qa@example.test", "Just in time"))
	f.clock.Advance(untilTimeout)
	res = <-answered
	if got := res.wantMessage(); got.Subject != "Just in time" {
		t.Errorf("subject = %q, want the Message that arrived before the timeout", got.Subject)
	}
}

func TestPollTimeoutSaysWhatWasUsed(t *testing.T) {
	t.Parallel()
	f := startPolling(t)

	answered := f.startPoll(map[string]any{"bookmark": f.bookmark(nil)})
	for range 20 { // A minute.
		f.nextCheck(defaultInterval)
	}
	res := <-answered
	want := map[string]any{
		"filters":          map[string]any{"recipient": nil, "sender": nil, "subject": nil, "linkDomain": nil, "linkText": nil, "timeoutSeconds": 60.0, "intervalSeconds": 3.0},
		"rejectedMessages": 0.0,
	}
	if got := res.wantError(http.StatusRequestTimeout, "poll_timeout"); !reflect.DeepEqual(got, want) {
		t.Errorf("details = %v, want %v", got, want)
	}

	filters := map[string]any{
		"recipient": "QA+7@example.test", "sender": "a@shop.example", "subject": "Kode", "linkDomain": "shop.example", "linkText": "Verifikasi",
	}
	want["filters"] = map[string]any{
		"recipient": "QA+7@example.test", "sender": "a@shop.example", "subject": "Kode", "linkDomain": "shop.example", "linkText": "Verifikasi",
		"timeoutSeconds": 0.0, "intervalSeconds": 3.0,
	}
	res = f.pollOnce(func() {}, filters)
	if got := res.wantError(http.StatusRequestTimeout, "poll_timeout"); !reflect.DeepEqual(got, want) {
		t.Errorf("details = %v, want %v", got, want)
	}
}

func TestRejectedMessageIsReadAndCountedOnce(t *testing.T) {
	t.Parallel()
	f := startPolling(t)
	var mu sync.Mutex
	headers, contents := map[imap.UID]int{}, map[imap.UID]int{}
	f.mail.OnFetch(func(messages imap.NumSet, options *imap.FetchOptions) {
		mu.Lock()
		defer mu.Unlock()
		read := headers
		if options.BodySection[0].Specifier == imap.PartSpecifierNone {
			read = contents
		}
		const most = 10
		for number := range imap.UID(most) {
			if set := messages.(imap.UIDSet); set.Contains(number) {
				read[number]++
			}
		}
	})
	bookmark := f.bookmark(nil)
	filtered := map[string]any{"bookmark": bookmark, "timeoutSeconds": 12, "recipient": "me@example.test"}

	f.deliver("INBOX", mailTo("other@example.test", "Unrelated"))
	answered := f.startPoll(filtered)
	f.clock.waitForTimerIn(t, defaultInterval)
	f.deliver("INBOX", mailTo("another@example.test", "Unrelated too"))
	f.nextCheck(defaultInterval)
	f.nextCheck(defaultInterval) // Nothing new this time.
	f.nextCheck(defaultInterval)
	f.nextCheck(defaultInterval)
	res := <-answered
	res.wantTimeout(2)
	if want := map[imap.UID]int{1: 1, 2: 1}; !reflect.DeepEqual(headers, want) || len(contents) > 0 {
		t.Errorf("headers read = %v and contents read = %v, want only the headers, once each", headers, contents)
	}

	f.deliver("INBOX", mailTo("me@example.test", "Mine"))
	f.poll(filtered).wantMessage()
	if want := map[imap.UID]int{3: 1}; !reflect.DeepEqual(contents, want) {
		t.Errorf("contents read = %v, want only the match: %v", contents, want)
	}
}

func TestParallelPollsGetTheirOwnMessage(t *testing.T) {
	t.Parallel()
	f := startPolling(t)
	const workers = 8
	bookmark := f.bookmark(nil)
	recipient := func(worker int) string { return fmt.Sprintf("qa+%d@example.test", worker) }

	var answers []<-chan response
	for worker := range workers {
		answers = append(answers, f.startPoll(map[string]any{"bookmark": bookmark, "recipient": recipient(worker)}))
	}
	f.clock.waitForTimersIn(t, workers, defaultInterval)
	for worker := range workers {
		f.deliver("INBOX", mailTo(recipient(worker), recipient(worker)))
	}
	f.clock.Advance(defaultInterval)
	for worker, answered := range answers {
		res := <-answered
		if got := res.wantMessage().Subject; got != recipient(worker) {
			t.Errorf("Poll %d got the Message for %q", worker, got)
		}
	}
}

// waitForConnections waits until the mail server has this many open connections. It
// learns a little later than the service that one has been closed.
func (f *pollFixture) waitForConnections(want int) {
	f.t.Helper()
	for deadline := time.Now().Add(10 * time.Second); time.Now().Before(deadline); time.Sleep(time.Millisecond) {
		if f.mail.Connections() == want {
			return
		}
	}
	f.t.Fatalf("open connections = %d, want %d", f.mail.Connections(), want)
}

// temporaryProblem is an answer to a login that says nothing about the credentials. Its
// text must not reach anyone.
func temporaryProblem(string) error {
	return &imap.Error{Type: imap.StatusResponseTypeNo, Code: imap.ResponseCodeUnavailable, Text: "server-own-words"}
}

func TestPollOutlastsNetworkProblems(t *testing.T) {
	t.Parallel()
	f := startPolling(t)
	fields := map[string]any{"bookmark": f.bookmark(nil), "timeoutSeconds": 9}
	f.waitForConnections(0) // The Bookmark needs none any more.

	f.mail.OnLogin(temporaryProblem)
	answered := f.startPoll(fields)
	f.clock.waitForTimerIn(t, defaultInterval)
	f.waitForConnections(0)
	f.mail.OnLogin(nil)
	f.nextCheck(defaultInterval)
	f.clock.waitForTimerIn(t, defaultInterval)
	f.waitForConnections(1)
	logins := f.mail.Logins()

	f.nextCheck(defaultInterval)
	f.clock.waitForTimerIn(t, defaultInterval)
	if got := f.mail.Logins(); got != logins {
		t.Errorf("logins = %d, want the connection used again after %d", got, logins)
	}

	// The connection breaks before the last check, which then makes a new one.
	f.mail.Disconnect()
	f.waitForConnections(0)
	f.deliver("INBOX", mailTo("qa@example.test", "After all"))
	f.clock.Advance(defaultInterval)
	res := <-answered
	if got := res.wantMessage(); got.Subject != "After all" {
		t.Errorf("subject = %q, want the new Message", got.Subject)
	}
	f.waitForConnections(0)
}

func TestLastCheckDecidesHowAPollEnds(t *testing.T) {
	t.Parallel()
	f := startPolling(t)
	fields := map[string]any{"bookmark": f.bookmark(nil), "timeoutSeconds": 3}

	f.mail.OnLogin(temporaryProblem)
	answered := f.startPoll(fields)
	f.clock.waitForTimerIn(t, defaultInterval)
	f.mail.OnLogin(nil)
	f.clock.Advance(defaultInterval)
	res := <-answered
	res.wantTimeout(0)

	answered = f.startPoll(fields)
	f.clock.waitForTimerIn(t, defaultInterval)
	f.mail.OnLogin(temporaryProblem)
	f.mail.Disconnect()
	f.waitForConnections(0)
	f.clock.Advance(defaultInterval)
	res = <-answered
	res.wantConnectionError("mailbox_unreachable", "network")

	f.caller.request("POST", bookmarksPath("signup"), nil, as(f.client)).wantConnectionError("mailbox_unreachable", "network")
}

func TestPollHasThirtySecondsAfterItsTimeout(t *testing.T) {
	t.Parallel()
	f := startPolling(t)
	const slowLogin = 20 * time.Second
	reading, stuck := make(chan struct{}, 1), make(chan struct{})
	defer close(stuck)
	answered := f.startPoll(map[string]any{"bookmark": f.bookmark(nil), "timeoutSeconds": 3})
	f.clock.waitForTimerIn(t, defaultInterval)

	f.mail.Disconnect()
	f.waitForConnections(0)
	f.mail.OnLogin(func(string) error {
		f.clock.Advance(slowLogin)
		return nil
	})
	f.mail.OnFetch(func(imap.NumSet, *imap.FetchOptions) {
		reading <- struct{}{}
		<-stuck
	})
	f.deliver("INBOX", mailTo("qa@example.test", "Never read"))
	f.clock.Advance(defaultInterval)
	<-reading
	f.clock.Advance(30*time.Second - slowLogin)

	res := <-answered
	res.wantConnectionError("mailbox_unreachable", "network")
}

func TestRejectedLoginEndsAPollAtOnce(t *testing.T) {
	t.Parallel()
	f := startPolling(t)
	bookmark := f.bookmark(nil)
	f.mail.SetPassword("changed-on-the-server")
	logins := f.mail.Logins()

	for range 2 {
		f.poll(map[string]any{"bookmark": bookmark}).wantConnectionError("mailbox_login_rejected", "login")
		f.caller.request("POST", bookmarksPath("signup"), nil, as(f.client)).wantConnectionError("mailbox_login_rejected", "login")
	}
	if got := f.mail.Logins() - logins; got != 1 {
		t.Errorf("logins with the rejected password = %d, want 1", got)
	}
}

func TestInvalidCertificateEndsAPollAtOnce(t *testing.T) {
	t.Parallel()
	f := startPolling(t)
	bookmark := f.bookmark(nil)
	f.admin.request("PATCH", mailboxPath("signup"), map[string]any{"host": "localhost"}).wantStatus(http.StatusOK)

	f.poll(map[string]any{"bookmark": bookmark}).wantConnectionError("mailbox_unreachable", "certificate")
}

func TestMessageRemovedWhileItIsReadIsSkipped(t *testing.T) {
	t.Parallel()
	f := startPolling(t)
	bookmark := f.bookmark(nil)
	removed := f.deliver("INBOX", mailTo("qa@example.test", "Removed"))
	f.deliver("INBOX", mailTo("qa@example.test", "Kept"))
	var once sync.Once
	f.mail.OnFetch(func(_ imap.NumSet, options *imap.FetchOptions) {
		if options.BodySection[0].Specifier == imap.PartSpecifierNone {
			once.Do(func() { f.remove(removed) })
		}
	})

	got := f.poll(map[string]any{"bookmark": bookmark, "timeoutSeconds": 0}).wantMessage()
	if got.Subject != "Kept" {
		t.Errorf("subject = %q, want the Message that is still there", got.Subject)
	}
}

func TestBookmarkThatIsNotValidIsRefused(t *testing.T) {
	t.Parallel()
	f := startPolling(t)
	f.admin.createMailbox("billing", accountOn(f.mail, nil))
	f.admin.request("PATCH", clientPath(f.client.ClientID), map[string]any{"mailboxes": []string{"signup", "billing"}}).wantStatus(http.StatusOK)
	bookmark := f.bookmark(nil)
	f.deliver("INBOX", mailTo("qa@example.test", "New"))
	refused := func(when, mailboxName, bookmark string) {
		t.Helper()
		fields := map[string]any{"bookmark": bookmark, "timeoutSeconds": 0}
		res := f.caller.request("POST", pollPath(mailboxName), fields, as(f.client))
		if res.status != http.StatusConflict {
			t.Errorf("%s: status = %d, want %d; body: %s", when, res.status, http.StatusConflict, res.body)
			return
		}
		res.wantError(http.StatusConflict, "bookmark_invalid")
	}

	logins := f.mail.Logins()
	for i := range bookmark {
		changed := []byte(bookmark)
		if changed[i]++; changed[i] == bookmark[i] {
			continue
		}
		refused(fmt.Sprintf("with character %d changed", i), "signup", string(changed))
	}
	refused("cut off", "signup", bookmark[:len(bookmark)-1])
	refused("with a line break", "signup", bookmark+"\n")
	refused("made up", "signup", "AAAA")
	refused("of another Mailbox", "billing", bookmark)
	if got := f.mail.Logins(); got != logins {
		t.Errorf("logins = %d, want none for a Bookmark that was changed", got-logins)
	}
	f.poll(map[string]any{"bookmark": bookmark, "timeoutSeconds": 0}).wantMessage()

	f.restart()
	f.poll(map[string]any{"bookmark": bookmark, "timeoutSeconds": 0}).wantMessage()      // Nothing had to be stored.
	f.env["MAIL_POLLER_ENCRYPTION_KEY"] = "YW5vdGhlci10ZXN0LWtleS0wMTIzNDU2Nzg5YWJjZGU=" // 32 bytes
	f.restart()
	refused("made with another encryption key", "signup", bookmark)
}

func TestBookmarkEndsWithItsFolder(t *testing.T) {
	t.Parallel()
	f := startPolling(t)
	replaceFolder := func(folder string, createAgain bool) {
		t.Helper()
		if err := f.mail.Account.Delete(folder); err != nil {
			t.Fatal(err)
		}
		if !createAgain {
			return
		}
		if err := f.mail.Account.Create(folder, nil); err != nil {
			t.Fatal(err)
		}
	}
	const folder = "Codes"
	if err := f.mail.Account.Create(folder, nil); err != nil {
		t.Fatal(err)
	}
	bookmark := f.bookmark(map[string]any{"folder": folder})

	answered := f.startPoll(map[string]any{"bookmark": bookmark})
	f.clock.waitForTimerIn(t, defaultInterval)
	replaceFolder(folder, true)
	f.clock.Advance(defaultInterval)
	res := <-answered
	res.wantError(http.StatusConflict, "bookmark_invalid")

	replaceFolder(folder, false)
	f.poll(map[string]any{"bookmark": bookmark}).wantError(http.StatusNotFound, "folder_not_found")
	f.caller.request("POST", bookmarksPath("signup"), map[string]any{"folder": folder}, as(f.client)).
		wantError(http.StatusNotFound, "folder_not_found")
}

func TestInvalidPollAndBookmarkFieldsAreNamed(t *testing.T) {
	t.Parallel()
	f := startPolling(t)
	bookmark := f.bookmark(nil)
	const tooLong = 1001
	tests := []struct {
		path  string
		field string
		value any
	}{
		{pollPath("signup"), "bookmark", nil},
		{pollPath("signup"), "bookmark", ""},
		{pollPath("signup"), "bookmark", 7},
		{pollPath("signup"), "timeoutSeconds", -1},
		{pollPath("signup"), "timeoutSeconds", 121},
		{pollPath("signup"), "timeoutSeconds", 1.5},
		{pollPath("signup"), "timeoutSeconds", "60"},
		{pollPath("signup"), "intervalSeconds", 0},
		{pollPath("signup"), "intervalSeconds", 121},
		{pollPath("signup"), "recipient", ""},
		{pollPath("signup"), "recipient", strings.Repeat("a", tooLong)},
		{pollPath("signup"), "sender", ""},
		{pollPath("signup"), "subject", " "},
		{pollPath("signup"), "subjcet", "Kode"},
		{bookmarksPath("signup"), "folder", ""},
		{bookmarksPath("signup"), "folder", "In\nbox"},
		{bookmarksPath("signup"), "folder", strings.Repeat("a", tooLong)},
		{bookmarksPath("signup"), "mailbox", "signup"},
	}
	for _, tt := range tests {
		fields := map[string]any{tt.field: tt.value}
		if tt.path == pollPath("signup") {
			fields = map[string]any{"bookmark": bookmark, "timeoutSeconds": 0}
			fields[tt.field] = tt.value
		}
		details := f.caller.request("POST", tt.path, fields, as(f.client)).wantError(http.StatusBadRequest, "invalid_request")
		if details["field"] != tt.field {
			t.Errorf("%s with %s = %v: details = %v, want that field", tt.path, tt.field, tt.value, details)
		}
	}
	f.caller.request("POST", pollPath("signup"), nil, as(f.client)).wantError(http.StatusBadRequest, "invalid_request")

	f.poll(map[string]any{"bookmark": bookmark, "timeoutSeconds": 0, "intervalSeconds": 120}).wantTimeout(0)
}

func TestUnusableMailboxCannotBePolled(t *testing.T) {
	t.Parallel()
	f := startPolling(t)
	f.admin.createMailbox("billing", accountOn(f.mail, nil)) // Rina can't use this one.
	bookmark := f.bookmark(nil)
	f.poll(map[string]any{"bookmark": bookmark, "timeoutSeconds": 0}).wantTimeout(0)

	for _, path := range []func(string) string{bookmarksPath, pollPath} {
		exists := f.caller.request("POST", path("billing"), map[string]any{"bookmark": bookmark}, as(f.client))
		missing := f.caller.request("POST", path("nobody"), map[string]any{"bookmark": bookmark}, as(f.client))
		exists.wantError(http.StatusNotFound, "mailbox_not_found")
		if missing.status != exists.status || !bytes.Equal(missing.body, exists.body) {
			t.Errorf("responses = %s and %s, want no difference", exists.body, missing.body)
		}
		f.caller.request("POST", path("signup"), nil).wantError(http.StatusUnauthorized, "unauthorized")
	}

	// Only the Activity log tells a Mailbox that exists from one that doesn't, also after
	// it is gone. A name that doesn't exist can be a secret in the wrong place.
	f.admin.request("DELETE", mailboxPath("billing"), nil).wantStatus(http.StatusNoContent)
	var got []string
	for _, entry := range f.admin.activity("?action=poll&client=" + f.client.ClientID).Entries {
		mailboxName := "no Mailbox"
		if entry.Mailbox != nil {
			mailboxName = *entry.Mailbox
		}
		got = append(got, fmt.Sprintf("%s %s: %s", entry.Client.Name, mailboxName, entry.Outcome))
	}
	want := []string{"Rina no Mailbox: mailbox_not_found", "Rina billing: mailbox_not_found", "Rina signup: poll_timeout"}
	if !slices.Equal(got, want) {
		t.Errorf("entries = %q, want %q", got, want)
	}
}

func TestPollEndsWhenItsCallerLeaves(t *testing.T) {
	t.Parallel()
	f := startPolling(t)
	bookmark := f.bookmark(nil)
	ctx, leave := context.WithCancel(t.Context())
	left := make(chan error, 1)
	go func() {
		_, err := f.caller.send("POST", pollPath("signup"), map[string]any{"bookmark": bookmark, "recipient": "qa@example.test"},
			as(f.client), func(r *http.Request) { *r = *r.WithContext(ctx) })
		left <- err
	}()
	f.nextCheck(defaultInterval)
	f.clock.waitForTimerIn(t, defaultInterval)
	f.waitForConnections(1)

	leave()
	if err := <-left; !errors.Is(err, context.Canceled) {
		t.Fatalf("the caller got %v, want its request cancelled", err)
	}
	f.waitForConnections(0)
	f.restart() // The entry is written by the time the service has stopped.

	entries := f.admin.activity("?action=poll").Entries
	if len(entries) != 1 {
		t.Fatalf("entries = %+v, want one", entries)
	}
	want := map[string]any{"recipient": "qa@example.test", "timeoutSeconds": 60.0, "intervalSeconds": 3.0}
	got := entries[0]
	if got.Outcome != "caller_disconnected" || got.DurationMs != defaultInterval.Milliseconds() || !reflect.DeepEqual(got.Filters, want) {
		t.Errorf("entry = %+v, want caller_disconnected after %v with filters %v", got, defaultInterval, want)
	}
}

func TestPollsAreRecordedWithoutWhatTheyRead(t *testing.T) {
	t.Parallel()
	f := startPolling(t)
	bookmark := f.bookmark(nil)
	f.caller.request("POST", bookmarksPath("signup"), map[string]any{"folder": "nowhere"}, as(f.client)).
		wantError(http.StatusNotFound, "folder_not_found")
	filters := map[string]any{
		"recipient": "qa@example.test", "sender": "noreply@shop.example", "subject": "kode", "linkDomain": "shop.example", "linkText": "open",
	}
	fields := map[string]any{"bookmark": bookmark, "intervalSeconds": 5, "otpPattern": "hidden-pattern|(\\d{6})"}
	maps.Copy(fields, filters)

	answered := f.startPoll(fields)
	f.nextCheck(5 * time.Second)
	f.clock.waitForTimerIn(t, 5*time.Second)
	f.deliver("INBOX", mailTo("qa@example.test", "Kode hidden-subject")+"hidden-body 482913 https://shop.example/hidden-link\n")
	f.clock.Advance(5 * time.Second)
	res := <-answered
	if res.wantMessage(); !strings.Contains(string(res.body), `"value":"482913"`) {
		t.Errorf("body = %s, want the OTP", res.body)
	}
	noMatch := f.poll(map[string]any{"bookmark": bookmark, "timeoutSeconds": 0, "subject": "nothing", "otpPattern": "hidden-pattern"})
	if noMatch.wantTimeout(1); strings.Contains(string(noMatch.body), "hidden-") {
		t.Errorf("body = %s, want it without the pattern", noMatch.body)
	}
	f.poll(map[string]any{"bookmark": "hidden-bookmark"}).wantError(http.StatusConflict, "bookmark_invalid")
	f.poll(map[string]any{"bookmark": bookmark, "subject": "", "recipient": "qa@example.test"}).wantStatus(http.StatusBadRequest)
	f.poll(map[string]any{"bookmark": bookmark, "otpPattern": "hidden-pattern("}).wantStatus(http.StatusBadRequest)
	f.mail.OnLogin(temporaryProblem)
	f.poll(map[string]any{"bookmark": bookmark, "timeoutSeconds": 0}).wantConnectionError("mailbox_unreachable", "network")

	type summary struct {
		Action, Outcome string
		DurationMs      int64
		Filters         map[string]any
	}
	filters["timeoutSeconds"], filters["intervalSeconds"] = 60.0, 5.0
	want := []summary{
		{"poll", "mailbox_unreachable", 0, map[string]any{"timeoutSeconds": 0.0, "intervalSeconds": 3.0}},
		{"poll", "invalid_request", 0, nil},
		{"poll", "invalid_request", 0, nil},
		{"poll", "bookmark_invalid", 0, map[string]any{"timeoutSeconds": 60.0, "intervalSeconds": 3.0}},
		{"poll", "poll_timeout", 0, map[string]any{"subject": "nothing", "timeoutSeconds": 0.0, "intervalSeconds": 3.0}},
		{"poll", "ok", 10_000, filters},
		{"bookmark_create", "folder_not_found", 0, nil},
		{"bookmark_create", "ok", 0, nil},
	}
	log := f.admin.request("GET", activityPath+"?mailbox=signup&client="+f.client.ClientID, nil)
	log.wantStatus(http.StatusOK)
	var page activityPage
	log.decode(&page)
	var got []summary
	for _, entry := range page.Entries {
		got = append(got, summary{entry.Action, entry.Outcome, entry.DurationMs, entry.Filters})
	}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("entries = %+v, want %+v", got, want)
	}
	for name, text := range map[string]string{"Activity log": string(log.body), "console": f.console.String()} {
		for _, hidden := range []string{bookmark, "hidden-", "482913", "server-own-words", "nowhere"} {
			if strings.Contains(text, hidden) {
				t.Errorf("%s contains %q", name, hidden)
			}
		}
	}
}

func TestMessageIsDecoded(t *testing.T) {
	t.Parallel()
	f := startPolling(t)
	const from = "From: noreply@shop.example\nTo: qa@example.test\nSubject: Kode\n"
	text := func(content string) message {
		return message{
			Sender: &address{"noreply@shop.example", nil}, Recipients: []address{{"qa@example.test", nil}},
			Subject: "Kode", ReceivedAt: receivedAt.UTC(), Text: &content,
		}
	}
	html := func(content string) message {
		m := text("")
		m.Text, m.HTML = nil, &content
		return m
	}
	tests := map[string]struct {
		raw  string
		want message
	}{
		"no MIME": {from + "\nKode: 482913\n", text("Kode: 482913\n")},
		"quoted-printable ISO 8859-1": {
			from + "Content-Type: text/plain; charset=ISO-8859-1\nContent-Transfer-Encoding: quoted-printable\n\nCaf=E9: 482=\n913\n",
			text("Caf\u00e9: 482913\n"),
		},
		"base64 Windows-1252": {
			from + "Content-Type: text/plain; charset=windows-1252\nContent-Transfer-Encoding: base64\n\ngDUgZm9yIDQ4MjkxMw==\n",
			text("\u20ac5 for 482913"),
		},
		"HTML only": {
			from + "Content-Type: TEXT/HTML; charset=\"UTF-8\"\n\n<b>482913</b>",
			html("<b>482913</b>"),
		},
		"unknown character set": {
			from + "Content-Type: text/plain; charset=x-invented\n\nKode \xe9 482913",
			text("Kode \ufffd 482913"),
		},
		"unknown transfer encoding": {
			from + "Content-Transfer-Encoding: x-invented\n\n482913",
			text("482913"),
		},
		"malformed parameters": {
			from + "Content-Type: text/html; charset=utf-8; charset=other\n\n482913",
			html("482913"),
		},
		"broken base64": {
			from + "Content-Transfer-Encoding: base64\n\nS29kZSA0ODI5MTM=!!!",
			text("Kode 482913"),
		},
		"no last boundary": {
			from + "Content-Type: multipart/mixed; boundary=b\n\n--b\n\n482913\n",
			text("482913"),
		},
		"no boundary at all": {
			from + "Content-Type: multipart/mixed\n\n482913\n",
			func() message { m := text(""); m.Text = nil; return m }(),
		},
		"attachments and nested parts": {
			from + `Content-Type: multipart/mixed; boundary=outer

--outer
Content-Type: multipart/related; boundary=inner

--inner
Content-Type: text/html

<b>482913</b>
--inner
Content-Type: image/png
Content-Transfer-Encoding: base64

AAAA
--inner--
--outer
Content-Type: text/plain
Content-Disposition: Attachment; filename="notes.txt"

attached
--outer
Content-Type: message/rfc822

Subject: Forwarded

forwarded
--outer
Content-Type: text/plain

first
--outer
Content-Type: text/plain
Content-Disposition: inline

second
--outer--
`,
			func() message { m := html("<b>482913</b>"); m.Text = new("first\nsecond"); return m }(),
		},
		"no header fields that matter": {
			"X-Other: 1\n\n482913",
			message{Recipients: []address{}, ReceivedAt: receivedAt.UTC(), Text: new("482913")},
		},
		"encoded and malformed addresses": {
			"From: =?iso-8859-1?q?Caf=E9_Budi?= <budi@shop.example>, second@shop.example\n" +
				"To: Test [QA] <qa@example.test>, qa+1@example.test, \"Doe, J\" <doe@example.test>, qa@x <qa+2@example.test>\n" +
				"Cc: undisclosed-recipients:;\n" +
				"Subject: =?x-invented?q?Kode_=E9?= =?utf-8?b?NDgyOTEz?=\n\n482913",
			message{
				Sender: &address{"budi@shop.example", new("Caf\u00e9 Budi")},
				Recipients: []address{
					{"qa@example.test", new("Test [QA]")}, {"qa+1@example.test", nil},
					{"doe@example.test", new("J")}, {"qa+2@example.test", new("qa@x")},
				},
				Subject: "Kode \ufffd482913", ReceivedAt: receivedAt.UTC(), Text: new("482913"),
			},
		},
	}
	for name, tt := range tests {
		res := f.pollOnce(func() { f.deliver("INBOX", tt.raw) }, nil)
		if got := res.wantMessage(); !reflect.DeepEqual(got, tt.want) {
			want, err := json.Marshal(tt.want)
			if err != nil {
				t.Fatal(err)
			}
			t.Errorf("%s: Message = %s, want %s", name, res.body, want)
		}
	}
}

func TestOnlyTheStartOfAHugeMessageIsRead(t *testing.T) {
	t.Parallel()
	f := startPolling(t)
	const line = "0123456789abcdef0123456789abcdef0123456789abcdef0123456789abcd\n"
	attachment := strings.Repeat(line, 7<<20/len(line)) // The service reads 5 MiB.
	f.mail.OnFetch(func(_ imap.NumSet, options *imap.FetchOptions) {
		if section := options.BodySection[0]; section.Specifier == imap.PartSpecifierNone && section.Partial == nil {
			t.Error("the service asked for the whole Message, want only the part it uses")
		}
	})

	res := f.pollOnce(func() {
		f.deliver("INBOX", "From: noreply@shop.example\nContent-Type: multipart/mixed; boundary=b\n\n"+
			"--b\n\n482913\n--b\n\n"+attachment+"\n--b--\n")
	}, nil)
	got := res.wantMessage()
	if got.Text == nil || !strings.HasPrefix(*got.Text, "482913\n0123") {
		t.Fatalf("the text doesn't start with the first part")
	}
	if len(*got.Text) > 6<<20 {
		t.Errorf("text has %d bytes, want the rest left out", len(*got.Text))
	}
}
