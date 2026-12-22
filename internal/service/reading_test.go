package service_test

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"net/url"
	"reflect"
	"slices"
	"strconv"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/emersion/go-imap/v2"

	"github.com/yhagus/mail-poller/internal/imaptest"
)

func foldersPath(mailboxName string) string {
	return mailboxPath(mailboxName) + "/folders"
}

// messagesPath takes the query as pairs of a name and a value.
func messagesPath(mailboxName string, query ...string) string {
	values := url.Values{}
	for i := 0; i < len(query); i += 2 {
		values.Set(query[i], query[i+1])
	}
	return mailboxPath(mailboxName) + "/messages?" + values.Encode()
}

type folder struct {
	Name string  `json:"name"`
	Role *string `json:"role"`
}

// folders lists the folders of "signup".
func (f *pollFixture) folders() []folder {
	f.t.Helper()
	res := f.admin.request("GET", foldersPath("signup"), nil)
	res.wantStatus(http.StatusOK)
	var list struct {
		Folders []folder `json:"folders"`
	}
	res.decode(&list)
	return list.Folders
}

// createFolder adds a folder to the account behind "signup".
func (f *pollFixture) createFolder(name string, attrs ...imap.MailboxAttr) {
	f.t.Helper()
	if err := f.mail.CreateFolder(name, attrs...); err != nil {
		f.t.Fatal(err)
	}
}

func TestFoldersAreListedWithTheirRole(t *testing.T) {
	t.Parallel()
	tests := map[string]struct {
		without  []imap.Cap
		hasRoles bool
	}{
		"with SPECIAL-USE":                     {nil, true},
		"without SPECIAL-USE":                  {[]imap.Cap{imap.CapSpecialUse}, false},
		"without LIST-EXTENDED":                {[]imap.Cap{imap.CapListExtended}, false},
		"without SPECIAL-USE or LIST-EXTENDED": {[]imap.Cap{imap.CapSpecialUse, imap.CapListExtended}, false},
	}
	for name, tt := range tests {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			f := startPolling(t, tt.without...)
			role := func(name string) *string {
				if !tt.hasRoles {
					return nil
				}
				return &name
			}
			f.createFolder("work-old")
			f.createFolder("Work", imap.MailboxAttrNoSelect)
			f.createFolder("Gone", imap.MailboxAttrNonExistent)
			f.createFolder("Work/Uji coba")
			f.createFolder("Work/Kode & é 受信箱")
			f.createFolder(`100% "a+b"?c=d#e\f`)
			f.createFolder("Trash", imap.MailboxAttrTrash)
			f.createFolder("Sent", imap.MailboxAttrSent)
			f.createFolder("Junk", imap.MailboxAttrJunk)
			f.createFolder("Everything", imap.MailboxAttrAll)
			f.createFolder("Drafts", imap.MailboxAttrDrafts)
			f.createFolder("Archive", imap.MailboxAttrArchive)
			f.createFolder("INBOX/Codes")

			want := []folder{
				{"INBOX", new("inbox")},
				{"INBOX/Codes", nil},
				{`100% "a+b"?c=d#e\f`, nil},
				{"Archive", role("archive")},
				{"Drafts", role("drafts")},
				{"Everything", nil},
				{"Junk", role("junk")},
				{"Sent", role("sent")},
				{"Trash", role("trash")},
				{"Work/Kode & é 受信箱", nil},
				{"Work/Uji coba", nil},
				{"work-old", nil},
			}
			if got := f.folders(); !reflect.DeepEqual(got, want) {
				t.Errorf("folders = %+v, want %+v", got, want)
			}
		})
	}
}

// listedMessage is a Message in a list. Text and HTML are only there to notice them.
type listedMessage struct {
	ID         string     `json:"id"`
	Sender     *address   `json:"sender"`
	Recipients []address  `json:"recipients"`
	Subject    string     `json:"subject"`
	ReceivedAt *time.Time `json:"receivedAt"`
	Text       any        `json:"text"`
	HTML       any        `json:"html"`
}

type messagePage struct {
	Messages   []listedMessage `json:"messages"`
	NextCursor *string         `json:"nextCursor"`
}

// messages lists Messages of "signup". query is that of messagesPath.
func (f *pollFixture) messages(query ...string) messagePage {
	f.t.Helper()
	res := f.admin.request("GET", messagesPath("signup", query...), nil)
	res.wantStatus(http.StatusOK)
	var page messagePage
	res.decode(&page)
	if page.Messages == nil {
		f.t.Fatalf("%s: body = %s, want a list", res.request, res.body)
	}
	return page
}

func (p messagePage) subjects() []string {
	var subjects []string
	for _, m := range p.Messages {
		subjects = append(subjects, m.Subject)
	}
	return subjects
}

func TestMessagesAreListedNewestFirst(t *testing.T) {
	t.Parallel()
	f := startPolling(t)
	const folder = `Work/Kode & é 受信箱 100%+"b"`
	f.createFolder(folder)
	if got := f.messages(); len(got.Messages) > 0 || got.NextCursor != nil {
		t.Errorf("an empty Inbox has the page %+v, want an empty one", got)
	}

	f.deliver("INBOX", "X-Other: 1\n\nhidden-body\n")
	f.deliver("INBOX", `From: "Toko Budi" <noreply@shop.example>
To: QA <qa+7@example.test>, second@example.test
Cc: third@example.test
Subject: Kode verifikasi

hidden-body
`)
	f.deliver(folder, mailTo("qa@example.test", "In the folder"))

	got := f.messages()
	want := []listedMessage{
		{
			Sender: &address{"noreply@shop.example", new("Toko Budi")},
			Recipients: []address{
				{"qa+7@example.test", new("QA")}, {"second@example.test", nil}, {"third@example.test", nil},
			},
			Subject: "Kode verifikasi", ReceivedAt: new(receivedAt.UTC()),
		},
		{Recipients: []address{}, ReceivedAt: new(receivedAt.UTC())},
	}
	for i := range min(len(want), len(got.Messages)) {
		want[i].ID = got.Messages[i].ID
	}
	if !reflect.DeepEqual(got.Messages, want) || got.NextCursor != nil {
		t.Errorf("page = %+v, want only the Messages %+v", got, want)
	}
	if got := f.messages("folder", folder).subjects(); !slices.Equal(got, []string{"In the folder"}) {
		t.Errorf("subjects in the folder = %q, want its own Message", got)
	}
}

// wantPage checks the subjects on a page, and returns the cursor of the next one. isLast
// tells that there must be none.
func (p messagePage) wantPage(t *testing.T, isLast bool, subjects ...string) string {
	t.Helper()
	if got := p.subjects(); !slices.Equal(got, subjects) {
		t.Errorf("subjects = %q, want %q", got, subjects)
	}
	if (p.NextCursor == nil) != isLast {
		t.Fatalf("nextCursor = %v, want one unless this is the last page: %t", p.NextCursor, isLast)
	}
	if isLast {
		return ""
	}
	return *p.NextCursor
}

func TestPagesHoldEveryMessageOnce(t *testing.T) {
	t.Parallel()
	f := startPolling(t)
	numbers := map[int]imap.UID{}
	deliver := func(subject int) {
		numbers[subject] = f.deliver("INBOX", mailTo("qa@example.test", strconv.Itoa(subject)))
	}
	remove := func(subjects ...int) {
		for _, subject := range subjects {
			f.remove(numbers[subject])
		}
	}
	for subject := range 12 {
		deliver(subject + 1)
	}
	remove(3, 4, 9)

	first := f.messages("limit", "3")
	cursor := first.wantPage(t, false, "12", "11", "10")
	deliver(13)
	remove(10) // The one that the cursor stands for.
	cursor = f.messages("limit", "3", "cursor", cursor).wantPage(t, false, "8", "7", "6")
	deliver(14)
	remove(12, 7, 5)
	f.messages("limit", "2", "cursor", cursor).wantPage(t, true, "2", "1")
	remove(1, 2)
	f.messages("cursor", cursor).wantPage(t, true)

	f.messages("limit", "4").wantPage(t, false, "14", "13", "11", "8")
	f.messages("limit", "5").wantPage(t, true, "14", "13", "11", "8", "6")
}

func TestPageSizeOfMessages(t *testing.T) {
	t.Parallel()
	f := startPolling(t)
	for range 120 {
		f.deliver("INBOX", mailTo("qa@example.test", "Kode"))
	}
	for limit, want := range map[string]int{"": 25, "1": 1, "100": 100} {
		if got := len(f.messages("limit", limit).Messages); got != want {
			t.Errorf("limit %q returned %d Messages, want %d", limit, got, want)
		}
	}
}

func TestPageOfAHugeFolderReadsLittle(t *testing.T) {
	t.Parallel()
	f := startPolling(t)
	const half = 5000
	deliverHalf := func(subject string) {
		for range half {
			f.deliver("INBOX", mailTo("qa@example.test", subject))
		}
	}
	deliverHalf("Older")
	cursor := f.messages("limit", "1").wantPage(t, false, "Older")
	deliverHalf("Newer")

	var headers, numbers int
	f.mail.OnFetch(func(messages imap.NumSet, options *imap.FetchOptions) {
		var count int
		switch set := messages.(type) {
		case imap.SeqSet:
			asked, isFinite := set.Nums()
			if !isFinite {
				t.Errorf("the service asked for %v, want a range with an end", set)
			}
			count = len(asked)
		default:
			t.Errorf("the service asked for %v, which can have any number of Messages", set)
		}
		if len(options.BodySection) > 0 {
			headers += count
		} else {
			numbers += count
		}
	})
	f.messages("limit", "2", "cursor", cursor).wantPage(t, false, "Older", "Older")
	const most = 300
	if headers != 2 || numbers > most {
		t.Errorf("read %d headers and %d numbers, want only the 2 headers and at most %d numbers", headers, numbers, most)
	}
}

func TestPageIsReadWhileTheFolderChanges(t *testing.T) {
	t.Parallel()
	tests := map[string]struct {
		change func(f *pollFixture, numbers map[string]imap.UID)
		first  []string
		second []string
	}{
		"a Message is removed": {
			func(f *pollFixture, _ map[string]imap.UID) { f.expunge() },
			[]string{"5", "3"}, []string{"2", "1"},
		},
		"a Message arrives": {
			func(f *pollFixture, _ map[string]imap.UID) { f.deliver("INBOX", mailTo("qa@example.test", "6")) },
			[]string{"5", "4"}, []string{"3", "2", "1"},
		},
		// go-imap takes this for the answer, so the page has to be read again.
		"a Message is flagged and removed": {
			func(f *pollFixture, numbers map[string]imap.UID) { f.remove(numbers["5"]) },
			[]string{"3", "2"}, []string{"1"},
		},
	}
	for name, tt := range tests {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			f := startPolling(t)
			numbers := map[string]imap.UID{}
			for _, subject := range []string{"1", "2", "3", "4", "5"} {
				numbers[subject] = f.deliver("INBOX", mailTo("qa@example.test", subject))
			}
			f.flag(numbers["4"], imap.FlagDeleted) // Only removed by an expunge.
			var once sync.Once
			f.mail.OnFetch(func(imap.NumSet, *imap.FetchOptions) {
				once.Do(func() { tt.change(f, numbers) })
			})

			cursor := f.messages("limit", "2").wantPage(t, false, tt.first...)
			f.messages("cursor", cursor).wantPage(t, true, tt.second...)
		})
	}
}

// openedMessage is a Message that is opened, with what is found in it.
type openedMessage struct {
	Message *struct {
		ID string `json:"id"`
		message
	} `json:"message"`
	TextFromHTML *string `json:"textFromHtml"`
	extracted
}

func messagePath(mailboxName, id, folder string) string {
	path := mailboxPath(mailboxName) + "/messages/" + url.PathEscape(id)
	if folder == "" {
		return path
	}
	return path + "?folder=" + url.QueryEscape(folder)
}

// open opens a Message of "signup". folder is empty for the Inbox.
func (f *pollFixture) open(id, folder string) openedMessage {
	f.t.Helper()
	res := f.admin.request("GET", messagePath("signup", id, folder), nil)
	res.wantStatus(http.StatusOK)
	var opened openedMessage
	res.decode(&opened)
	if opened.Message == nil || opened.OTP == nil || opened.Links == nil {
		f.t.Fatalf("body = %s, want a Message, an OTP status and a list of links", res.body)
	}
	return opened
}

func TestOpenedMessageHasWhatAPollReturns(t *testing.T) {
	t.Parallel()
	f := startPolling(t)
	const folder = "Kode & é"
	f.createFolder(folder)
	const html = `<p>Kode <b>48</b>2913</p><a href="https://shop.example/verify?a=1&amp;b=2">Verifikasi</a>`
	tests := map[string]struct {
		raw          string
		textFromHTML *string
	}{
		"text":                  {textEmail("Kode verifikasi", "Kode 482913\nhttps://shop.example/verify\n"), nil},
		"HTML":                  {htmlEmail("Kode verifikasi", html), new("Kode 482913\n\nVerifikasi")},
		"text and HTML":         {bothEmail("Kode 113355", html), nil},
		"white space and HTML":  {bothEmail(" \n ", html), new("Kode 482913\n\nVerifikasi")},
		"several OTPs":          {textEmail("Kode", "Kode 482913. Kode 113355."), nil},
		"no text, HTML or OTP":  {"From: noreply@shop.example\nContent-Type: image/png\n\nAAAA\n", nil},
		"addresses and subject": {mailTo("QA <qa@example.test>, second@example.test", "=?utf-8?q?Kode_=C3=A9?="), nil},
	}
	for name, tt := range tests {
		bookmark := f.bookmark(map[string]any{"folder": folder})
		f.deliver(folder, tt.raw)
		polled := f.poll(map[string]any{"bookmark": bookmark, "timeoutSeconds": 0})
		var want extracted
		polled.decode(&want)

		id := f.messages("folder", folder, "limit", "1").Messages[0].ID
		got := f.open(id, folder)
		if got.Message.ID != id {
			t.Errorf("%s: id = %q, want %q as in the list", name, got.Message.ID, id)
		}
		if want := polled.wantMessage(); !reflect.DeepEqual(got.Message.message, want) {
			t.Errorf("%s: Message = %+v, want that of the Poll: %+v", name, got.Message.message, want)
		}
		if !reflect.DeepEqual(got.extracted, want) {
			t.Errorf("%s: OTP = %v and links = %v, want those of the Poll: %s", name, got.OTP, got.Links, polled.body)
		}
		if !reflect.DeepEqual(got.TextFromHTML, tt.textFromHTML) {
			t.Errorf("%s: textFromHtml = %q, want %q", name, textOf(got.TextFromHTML), textOf(tt.textFromHTML))
		}
	}
}

// textOf makes a text that can be null readable in a failure.
func textOf(text *string) string {
	if text == nil {
		return "null"
	}
	return *text
}

func TestMessageThatIsGoneIsNotFound(t *testing.T) {
	t.Parallel()
	f := startPolling(t)
	const folder = "Codes"
	f.createFolder(folder)
	f.deliver(folder, mailTo("qa@example.test", "In a folder that is replaced"))
	inFolder := f.messages("folder", folder, "limit", "1").Messages[0].ID
	removed := f.deliver("INBOX", mailTo("qa@example.test", "Removed"))
	inInbox := f.messages().Messages[0].ID
	f.deliver("INBOX", mailTo("qa@example.test", "The newest one"))

	gone := func(id, folder string) {
		t.Helper()
		f.admin.request("GET", messagePath("signup", id, folder), nil).wantError(http.StatusNotFound, "message_not_found")
	}
	f.open(inInbox, "")
	f.remove(removed)
	gone(inInbox, "")

	f.open(inFolder, folder)
	if err := f.mail.Account.Delete(folder); err != nil {
		t.Fatal(err)
	}
	if err := f.mail.Account.Create(folder, nil); err != nil {
		t.Fatal(err)
	}
	f.deliver(folder, mailTo("qa@example.test", "In the new folder"))
	gone(inFolder, folder)
	details := f.admin.request("GET", messagesPath("signup", "folder", folder, "cursor", inFolder), nil).
		wantError(http.StatusBadRequest, "invalid_request")
	if details["field"] != "cursor" {
		t.Errorf("cursor of the old folder: details = %v, want that field", details)
	}

	logins := f.mail.Logins()
	for _, madeUp := range []string{"0", "1", "1-", "1-0", "1-*", "1-1:2", "1-+1", "01-1", "1-4294967296", "a/b", "é"} {
		gone(madeUp, "")
	}
	if got := f.mail.Logins(); got != logins {
		t.Errorf("logins = %d, want none for ids that no Message can have", got-logins)
	}
}

// readingPaths returns every endpoint that reads the Mailbox with this name.
func readingPaths(mailboxName string) []string {
	return []string{foldersPath(mailboxName), messagesPath(mailboxName), messagePath(mailboxName, "1-1", "")}
}

func TestReadingFailsWithTheCodesOfAPoll(t *testing.T) {
	t.Parallel()
	f := startPolling(t)
	f.deliver("INBOX", mailTo("qa@example.test", "Kode"))

	for _, path := range readingPaths("nobody") {
		f.admin.request("GET", path, nil).wantError(http.StatusNotFound, "mailbox_not_found")
	}
	for _, path := range []string{messagesPath("signup", "folder", "nowhere"), messagePath("signup", "1-1", "nowhere")} {
		f.admin.request("GET", path, nil).wantError(http.StatusNotFound, "folder_not_found")
	}

	f.mail.OnLogin(temporaryProblem)
	for _, path := range readingPaths("signup") {
		logins := f.mail.Logins()
		f.admin.request("GET", path, nil).wantConnectionError("mailbox_unreachable", "network")
		if got := f.mail.Logins() - logins; got != 1 {
			t.Errorf("%s: logins = %d, want one that isn't repeated", path, got)
		}
	}
	f.mail.OnLogin(nil)

	f.admin.request("PATCH", mailboxPath("signup"), map[string]any{"host": "localhost"}).wantStatus(http.StatusOK)
	for _, path := range readingPaths("signup") {
		f.admin.request("GET", path, nil).wantConnectionError("mailbox_unreachable", "certificate")
	}
	f.admin.request("PATCH", mailboxPath("signup"), map[string]any{"host": imaptest.Host}).wantStatus(http.StatusOK)

	f.mail.SetPassword("changed-on-the-server")
	logins := f.mail.Logins()
	for _, path := range readingPaths("signup") {
		f.admin.request("GET", path, nil).wantConnectionError("mailbox_login_rejected", "login")
	}
	if got := f.mail.Logins() - logins; got != 1 {
		t.Errorf("logins with the rejected password = %d, want 1", got)
	}
}

func TestReadingNeedsASession(t *testing.T) {
	t.Parallel()
	f := startPolling(t)
	f.deliver("INBOX", mailTo("qa@example.test", "Kode"))
	for _, path := range readingPaths("signup") {
		f.admin.request("GET", path, nil).wantStatus(http.StatusOK)
		f.caller.request("GET", path, nil).wantError(http.StatusUnauthorized, "unauthorized")
		f.caller.request("GET", path, nil, as(f.client)).wantError(http.StatusUnauthorized, "unauthorized")
	}
}

func TestInvalidQueriesForMessagesAreNamed(t *testing.T) {
	t.Parallel()
	f := startPolling(t)
	f.deliver("INBOX", mailTo("qa@example.test", "Kode"))
	id := f.messages().Messages[0].ID
	for _, tt := range []struct{ path, field string }{
		{messagesPath("signup", "limit", "0"), "limit"},
		{messagesPath("signup", "limit", "101"), "limit"},
		{messagesPath("signup", "limit", "ten"), "limit"},
		{messagesPath("signup", "cursor", "made-up"), "cursor"},
		{messagesPath("signup", "cursor", "1-0"), "cursor"},
		{messagesPath("signup", "folder", "In\nbox"), "folder"},
		{messagesPath("signup", "folder", strings.Repeat("a", 1001)), "folder"},
		{messagesPath("signup", "foldr", "INBOX"), "foldr"},
		{messagePath("signup", id, "In\nbox"), "folder"},
		{messagePath("signup", id, "") + "?foldr=INBOX", "foldr"},
	} {
		details := f.admin.request("GET", tt.path, nil).wantError(http.StatusBadRequest, "invalid_request")
		if details["field"] != tt.field {
			t.Errorf("%.80s: details = %v, want field %q", tt.path, details, tt.field)
		}
	}
	f.messages("folder", "", "limit", "", "cursor", "").wantPage(t, true, "Kode") // As if not sent.
}

func TestReadingChangesNothing(t *testing.T) {
	t.Parallel()
	f := startPolling(t)
	for _, subject := range []string{"First", "Second", "Third"} {
		f.deliver("INBOX", mailTo("qa@example.test", subject))
	}
	state := func() imap.StatusData {
		t.Helper()
		data, err := f.mail.Account.Status("INBOX", &imap.StatusOptions{NumMessages: true, NumUnseen: true, NumDeleted: true, Size: true, UIDNext: true})
		if err != nil {
			t.Fatal(err)
		}
		return *data
	}
	before := state()

	f.folders()
	cursor := f.messages("limit", "1").wantPage(t, false, "Third")
	page := f.messages("cursor", cursor)
	page.wantPage(t, true, "Second", "First")
	for range 2 {
		f.open(page.Messages[0].ID, "")
	}
	if after := state(); !reflect.DeepEqual(after, before) {
		t.Errorf("folder after reading = %+v, want it unchanged: %+v", after, before)
	}
	f.waitForConnections(0)
}

func TestReadingIsRecordedWithoutWhatWasRead(t *testing.T) {
	t.Parallel()
	f := startPolling(t)
	const folder = "Work/Kode & é"
	f.createFolder(folder)
	f.deliver(folder, mailTo("hidden-recipient@example.test", "Kode hidden-subject")+"hidden-body 482913 https://shop.example/hidden-link\n")
	id := f.messages("folder", folder).Messages[0].ID

	f.folders()
	f.messages()
	f.messages("folder", folder, "limit", "1", "cursor", id)
	f.open(id, folder)
	f.admin.request("GET", messagePath("signup", "1-99999", ""), nil).wantStatus(http.StatusNotFound)
	f.admin.request("GET", messagesPath("signup", "folder", "nowhere"), nil).wantStatus(http.StatusNotFound)
	f.admin.request("GET", messagesPath("signup", "cursor", "made-up"), nil).wantStatus(http.StatusBadRequest)
	f.admin.request("GET", messagesPath("hidden-mailbox"), nil).wantStatus(http.StatusNotFound)

	log := f.admin.request("GET", activityPath+"?limit=8", nil)
	log.wantStatus(http.StatusOK)
	var page activityPage
	log.decode(&page)
	var got []string
	for _, entry := range page.Entries {
		mailbox := "-"
		if entry.Mailbox != nil {
			mailbox = *entry.Mailbox
		}
		got = append(got, fmt.Sprintf("%s %s %s %s %v", entry.Actor, entry.Action, mailbox, entry.Outcome, entry.Filters))
	}
	want := []string{
		"administrator message_list - mailbox_not_found map[]",
		"administrator message_list signup invalid_request map[]",
		"administrator message_list signup folder_not_found map[folder:nowhere]",
		"administrator message_read signup message_not_found map[folder:INBOX]",
		"administrator message_read signup ok map[folder:" + folder + "]",
		"administrator message_list signup ok map[folder:" + folder + "]",
		"administrator message_list signup ok map[folder:INBOX]",
		"administrator folder_list signup ok map[]",
	}
	if !slices.Equal(got, want) {
		t.Errorf("entries = %q, want %q", got, want)
	}
	for name, text := range map[string]string{"Activity log": string(log.body), "console": f.console.String()} {
		for _, hidden := range []string{"hidden-", "482913", id, "1-99999", "made-up"} {
			if strings.Contains(text, hidden) {
				t.Errorf("%s = %s, must not contain %q", name, text, hidden)
			}
		}
	}
}

// startReading sends a request that reads "signup" and stays open.
func (f *pollFixture) startReading(ctx context.Context, path string) <-chan error {
	answered := make(chan error, 1)
	go func() {
		res, err := f.admin.send("GET", path, nil, func(r *http.Request) { *r = *r.WithContext(ctx) })
		if err == nil && res.status != http.StatusBadGateway {
			err = fmt.Errorf("status = %d, want 502; body: %s", res.status, res.body)
		}
		answered <- err
	}()
	return answered
}

func TestReadingHasThirtySeconds(t *testing.T) {
	t.Parallel()
	f := startPolling(t)
	f.deliver("INBOX", mailTo("qa@example.test", "Kode"))
	const slowLogin = 20 * time.Second
	reading, stuck := make(chan struct{}, 1), make(chan struct{})
	defer close(stuck)
	f.mail.OnLogin(func(string) error {
		f.clock.Advance(slowLogin)
		return nil
	})
	f.mail.OnFetch(func(imap.NumSet, *imap.FetchOptions) {
		reading <- struct{}{}
		<-stuck
	})

	for _, path := range readingPaths("signup")[1:] {
		answered := f.startReading(t.Context(), path)
		<-reading
		f.clock.Advance(30*time.Second - slowLogin)
		if err := <-answered; err != nil {
			t.Errorf("%s: %v", path, err)
		}
	}
}

func TestReadingEndsWhenItsCallerLeaves(t *testing.T) {
	t.Parallel()
	f := startPolling(t)
	f.deliver("INBOX", mailTo("qa@example.test", "Kode"))
	reading, stuck := make(chan struct{}, 1), make(chan struct{})
	defer close(stuck)
	f.mail.OnFetch(func(imap.NumSet, *imap.FetchOptions) {
		reading <- struct{}{}
		<-stuck
	})
	ctx, leave := context.WithCancel(t.Context())
	answered := f.startReading(ctx, messagesPath("signup"))
	<-reading

	leave()
	if err := <-answered; !errors.Is(err, context.Canceled) {
		t.Fatalf("the caller got %v, want its request cancelled", err)
	}
	f.restart() // It waits for running requests, and the entry is written by then.
	entries := f.admin.activity("?action=message_list").Entries
	if len(entries) != 1 || entries[0].Outcome != "caller_disconnected" {
		t.Errorf("entries = %+v, want one with caller_disconnected", entries)
	}
}
