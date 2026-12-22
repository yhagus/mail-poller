package imap

import (
	"fmt"
	"reflect"
	"strings"
	"testing"
	"time"
	"unicode/utf8"

	"github.com/yhagus/mail-poller/internal/provider"
)

// These tests are here because the in-memory mail server only hands out Messages that it
// can parse itself. What Messages look like otherwise is tested through the HTTP API.

func decodeText(lines ...string) provider.Message {
	return rawMessage{content: []byte(strings.Join(lines, "\r\n"))}.message(0)
}

func TestMalformedHeaderLinesAreSkipped(t *testing.T) {
	t.Parallel()
	for name, first := range map[string]string{
		"mbox separator":      "From noreply@shop.example Fri Jan  2 03:04:05 2026",
		"continuation first":  "  of nothing",
		"name with a space":   "Not a field: at all",
		"only a colon":        ": nothing",
		"no malformed fields": "X-Other: 1",
	} {
		got := decodeText(first, "To: a@example.test", "no colon here", "To: b@example.test", "Subject: Kode", "", "482913")
		var recipients []string
		for _, r := range got.Recipients {
			recipients = append(recipients, r.Address)
		}
		if want := []string{"a@example.test", "b@example.test"}; !reflect.DeepEqual(recipients, want) {
			t.Errorf("%s: recipients = %q, want %q", name, recipients, want)
		}
		if got.Subject != "Kode" || got.Text == nil || *got.Text != "482913" {
			t.Errorf("%s: Message = %+v, want its subject and text", name, got)
		}
	}
}

func TestPartsBeforeAMalformedOneAreKept(t *testing.T) {
	t.Parallel()
	got := decodeText("Content-Type: multipart/mixed; boundary=b", "",
		"--b", "", "482913", "--b", "no colon here", "", "lost", "--b--")
	if got.Text == nil || *got.Text != "482913" {
		t.Errorf("text = %v, want that of the first part", got.Text)
	}
}

func TestDeeplyNestedPartsAreCutOff(t *testing.T) {
	t.Parallel()
	lines := []string{"Content-Type: multipart/mixed; boundary=b0", ""}
	const levels = 10_000
	for level := range levels {
		if level == 1 {
			lines = append(lines, "--b0", "", "482913")
		}
		lines = append(lines, fmt.Sprintf("--b%d", level), fmt.Sprintf("Content-Type: multipart/mixed; boundary=b%d", level+1), "")
	}
	got := decodeText(append(lines, fmt.Sprintf("--b%d", levels), "", "too deep")...)
	if got.Text != nil && strings.Contains(*got.Text, "too deep") {
		t.Errorf("text = %q, want nothing from the deepest part", *got.Text)
	}
}

// It doesn't run in parallel, so that other tests don't use up its time.
func TestHostileMessageIsDecodedInTime(t *testing.T) {
	repeat := func(s string, size int) string { return strings.Repeat(s, size/len(s)) }
	for name, content := range map[string]string{
		"addresses without commas": `To: "` + repeat("x@y ", maxHeaderBytes),
		"addresses with commas":    `To: "` + repeat("x@y, <", maxHeaderBytes),
		"malformed lines":          repeat("x\r\n", maxHeaderBytes),
		"many parts":               "Content-Type: multipart/mixed; boundary=b\r\n" + repeat("\r\n--b\r\n\r\nx", maxMessageBytes/4),
	} {
		startedAt := time.Now()
		rawMessage{content: []byte(content)}.message(0)
		// Each takes well under a second, unless the time grows with the square of the size.
		// The limit is far above that, because a busy machine can take many times as long.
		if took := time.Since(startedAt); took > 30*time.Second {
			t.Errorf("%s: took %v", name, took)
		}
	}
}

func FuzzMessage(f *testing.F) {
	f.Add([]byte("From: a <a@b.c>\r\nTo: x@y.z, =?utf-8?q?=C3=A9?= <e@f.g>\r\nSubject: =?x?b?AA==?=\r\n\r\ntext"))
	f.Add([]byte("Content-Type: multipart/mixed; boundary=b\r\n\r\n--b\r\nContent-Type: text/html; charset=utf-16\r\n" +
		"Content-Transfer-Encoding: base64\r\n\r\nAAAA\r\n--b--"))
	f.Add([]byte("no colon\r\n From: x\r\nTo: <<a@b>,;:\"\r\n"))
	f.Fuzz(func(t *testing.T, content []byte) {
		got := rawMessage{content: content}.message(0)
		texts := []string{got.Subject}
		for _, text := range []*string{got.Text, got.HTML} {
			if text != nil {
				texts = append(texts, *text)
			}
		}
		for _, address := range got.Recipients {
			texts = append(texts, address.Name, address.Address)
		}
		for _, text := range texts {
			if !utf8.ValidString(text) {
				t.Errorf("%q isn't valid UTF-8", text)
			}
		}
	})
}
