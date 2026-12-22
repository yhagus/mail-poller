package imap

import (
	"cmp"
	"context"
	"crypto/x509"
	"os"
	"slices"
	"strconv"
	"testing"
	"time"

	goimap "github.com/emersion/go-imap/v2"

	"github.com/yhagus/mail-poller/internal/config"
	"github.com/yhagus/mail-poller/internal/provider"
)

// TestRealMailServer checks by hand that a real mail server is understood. It needs these
// environment variables, and is skipped without the first:
//
//	MAIL_POLLER_REAL_IMAP_HOST
//	MAIL_POLLER_REAL_IMAP_USERNAME
//	MAIL_POLLER_REAL_IMAP_PASSWORD
//	MAIL_POLLER_REAL_IMAP_PORT      993 unless set
//	MAIL_POLLER_REAL_IMAP_TLS_MODE  "implicit" unless set, or "starttls"
//	MAIL_POLLER_REAL_IMAP_FOLDER    the Inbox unless set
//	MAIL_POLLER_CA_FILE             as for the service
//
// Run it with:
//
//	go test ./internal/provider/imap -run TestRealMailServer -count=1 -v
//
// It only reads, and prints nothing of what it reads except counts and sizes. The folder
// should hold a few Messages, the newest one unread.
func TestRealMailServer(t *testing.T) {
	setting := func(name, fallback string) string {
		return cmp.Or(os.Getenv("MAIL_POLLER_REAL_IMAP_"+name), fallback)
	}
	host := setting("HOST", "")
	if host == "" {
		t.Skip("MAIL_POLLER_REAL_IMAP_HOST isn't set")
	}
	port, err := strconv.Atoi(setting("PORT", "993"))
	if err != nil {
		t.Fatal("MAIL_POLLER_REAL_IMAP_PORT isn't a number")
	}
	authorities, err := x509.SystemCertPool()
	if err != nil {
		t.Fatal(err)
	}
	if path := os.Getenv("MAIL_POLLER_CA_FILE"); path != "" {
		added, err := os.ReadFile(path)
		if err != nil {
			t.Fatal(err)
		}
		authorities.AppendCertsFromPEM(added)
	}
	folder := setting("FOLDER", provider.Inbox)
	ctx, cancel := context.WithTimeout(t.Context(), 2*time.Minute)
	defer cancel()

	connection, err := New(authorities, time.After).Connect(ctx, provider.Settings{
		Host:     host,
		Port:     port,
		TLSMode:  provider.TLSMode(setting("TLS_MODE", string(provider.ImplicitTLS))),
		Username: setting("USERNAME", ""),
		Password: config.Secret(setting("PASSWORD", "")),
	})
	if err != nil {
		t.Fatalf("connect: %v", err)
	}
	signedIn, err := connection.Login(ctx)
	if err != nil {
		t.Fatalf("sign in: %v", err)
	}
	defer signedIn.Close()

	newest, err := signedIn.Position(ctx, folder)
	if err != nil {
		t.Fatalf("take a position: %v", err)
	}
	if headers, err := signedIn.HeadersAfter(ctx, folder, newest); err != nil || len(headers) > 0 {
		t.Errorf("after the newest position: %d Messages, %v, want none unless one arrived just now", len(headers), err)
	}

	const lookBack = 50 // Numbers, of which not all have a Message.
	earlier := newest
	earlier.Number -= min(lookBack, newest.Number)
	headers, err := signedIn.HeadersAfter(ctx, folder, earlier)
	if err != nil {
		t.Fatalf("read headers: %v", err)
	}
	t.Logf("read the headers of %d Messages", len(headers))
	if len(headers) == 0 {
		t.Skip("there is no recent Message to read")
	}
	withoutSender := 0
	for _, header := range headers {
		if header.Sender == nil {
			withoutSender++
		}
	}
	t.Logf("%d of them have no sender", withoutSender)

	last := headers[len(headers)-1].Position
	seen := isSeen(ctx, t, signedIn, last)
	message, err := signedIn.Message(ctx, folder, last)
	if err != nil {
		t.Fatalf("read the newest Message: %v", err)
	}
	t.Logf("the newest has %d recipients, %d delivery addresses, text of %d bytes and HTML of %d bytes",
		len(message.Recipients), len(message.DeliveredTo), size(message.Text), size(message.HTML))
	if message.Text == nil && message.HTML == nil {
		t.Error("the newest Message has neither text nor HTML")
	}
	if isSeen(ctx, t, signedIn, last) != seen {
		t.Error("reading the newest Message changed whether it is seen")
	}
	checkFoldersAndPages(ctx, t, signedIn, folder)
}

// checkFoldersAndPages reads what an administrator sees of a Mailbox.
func checkFoldersAndPages(ctx context.Context, t *testing.T, signedIn provider.Session, folder string) {
	t.Helper()
	folders, err := signedIn.Folders(ctx)
	if err != nil {
		t.Fatalf("list the folders: %v", err)
	}
	withRole := 0
	for _, f := range folders {
		if f.Role != "" {
			withRole++
		}
	}
	t.Logf("there are %d folders, %d with a role", len(folders), withRole)
	if len(folders) == 0 || folders[0].Role != provider.RoleInbox {
		t.Error("the Inbox isn't the first folder")
	}

	const pageSize = 5
	first, err := signedIn.Page(ctx, folder, nil, pageSize)
	if err != nil {
		t.Fatalf("read the first page: %v", err)
	}
	t.Logf("the first page has %d Messages, and there are older ones: %t", len(first.Headers), first.HasOlder)
	if !first.HasOlder {
		return
	}
	last := first.Headers[len(first.Headers)-1].Position
	second, err := signedIn.Page(ctx, folder, &last, pageSize)
	if err != nil {
		t.Fatalf("read the second page: %v", err)
	}
	t.Logf("the second page has %d Messages", len(second.Headers))
	for _, header := range second.Headers {
		if header.Position.Number >= last.Number {
			t.Error("the second page has a Message that isn't older than those on the first")
		}
	}
}

// isSeen reports whether the Message at position is marked as seen. Its folder is open.
func isSeen(ctx context.Context, t *testing.T, signedIn provider.Session, position provider.Position) bool {
	t.Helper()
	s := signedIn.(*session)
	flags, err := within(ctx, s.link, readTimeout, func() ([]goimap.Flag, error) {
		found, err := s.client.Fetch(goimap.UIDSetNum(goimap.UID(position.Number)), &goimap.FetchOptions{Flags: true}).Collect()
		if err != nil || len(found) != 1 {
			return nil, provider.ErrUnreachable
		}
		return found[0].Flags, nil
	})
	if err != nil {
		t.Fatalf("read the flags of the newest Message: %v", err)
	}
	return slices.Contains(flags, goimap.FlagSeen)
}

func size(text *string) int {
	if text == nil {
		return 0
	}
	return len(*text)
}
