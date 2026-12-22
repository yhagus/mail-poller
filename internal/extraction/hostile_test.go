package extraction_test

import (
	"fmt"
	"net/url"
	"regexp"
	"strings"
	"testing"
	"time"

	"github.com/yhagus/mail-poller/internal/extraction"
)

// hostileSize is a part of the 5 MiB that is read of a Message, to keep the test short
// with the race detector. Time that grows with the square of it would still be minutes.
const hostileSize = 256 << 10 // bytes

func TestHostileMessageIsSearchedInTime(t *testing.T) {
	t.Parallel()
	repeat := func(s string) string { return strings.Repeat(s, hostileSize/len(s)) }
	numbered := func(format string) string {
		var b strings.Builder
		for i := 0; b.Len() < hostileSize; i++ {
			fmt.Fprintf(&b, format, 1000+i)
		}
		return b.String()
	}
	contents := map[string]string{
		"different numbers":     numbered("%d, "),
		"different codes":       numbered("code: %d\n"),
		"numbers in lines":      "code\n" + numbered("%d\n"),
		"words":                 repeat("a "),
		"one word":              repeat("a"),
		"apostrophes":           repeat("a'"),
		"no words":              repeat("("),
		"invisible characters":  repeat("\u200b"),
		"empty URLs":            repeat("http://. "),
		"separators":            repeat("://"),
		"URLs in one":           repeat("http://"),
		"brackets in a URL":     "http://a.example/" + repeat("(") + repeat(")"),
		"different URLs":        numbered("http://a.example/%d "),
		"different anchors":     numbered("<a href=http://a.example/%d>x"),
		"end tags":              repeat("</a>"),
		"open tags":             repeat("<b>"),
		"open hidden elements":  repeat("<div hidden>"),
		"open comments":         repeat("<!--"),
		"open tag":              repeat("<a "),
		"attributes":            "<a " + repeat("href=http://a.example ") + ">",
		"declarations in style": `<a style="` + repeat("display:none;") + `">`,
		"entities":              repeat("&lt;"),
		"less-than signs":       repeat("<"),
	}
	pattern, err := extraction.ParsePattern(`(?i)(?:code|kode)\D{0,40}(\d{4,8})|()a*`)
	if err != nil {
		t.Fatal(err)
	}
	for name, content := range contents {
		for kind, m := range map[string]extraction.Message{"text": {Text: &content}, "HTML": {HTML: &content}} {
			startedAt := time.Now()
			extraction.FindOTP(m, nil)
			extraction.FindOTP(m, pattern)
			extraction.FindLinks(m, extraction.LinkFilter{Domain: "a.example"})
			// Each takes well under a second, unless the time grows with the square of the size.
			// The limit is far above that, because a busy machine can take many times as long.
			if took := time.Since(startedAt); took > 30*time.Second {
				t.Errorf("%s as %s: took %v", name, kind, took)
			}
		}
	}
}

func TestResultsAreLimited(t *testing.T) {
	t.Parallel()
	var text strings.Builder
	for i := range 2000 {
		fmt.Fprintf(&text, "code: %d https://shop.example/%d\n", 3000+i, i)
	}
	m := extraction.Message{Text: new(text.String())}
	if got := extraction.FindOTP(m, nil); got.Status != extraction.Ambiguous || len(got.Candidates) != 20 || got.Candidates[0] != "3000" {
		t.Errorf("OTP = %v, want the first 20 candidates", got)
	}
	links := extraction.FindLinks(m, extraction.LinkFilter{})
	if len(links) != 1000 || links[0].URL != "https://shop.example/0" {
		t.Errorf("%d links, want the first 1000", len(links))
	}
}

func FuzzExtraction(f *testing.F) {
	f.Add("Kode 482913", "Your code is 482913.\n\n571204 (https://shop.example/a).", "")
	f.Add("", "", `<table><tr><td hidden>Kode<td>4829</table><a href=" HTTP://a.example/&amp;">b<br></a><style>`)
	f.Add("\u200b©2026", "Rp. 1500 +62 812-3456 \xff don't", "<a href=x><a <!-- </")
	anOTP := regexp.MustCompile(`^[0-9]{4,8}$`)
	f.Fuzz(func(t *testing.T, subject, text, html string) {
		for _, m := range []extraction.Message{{Subject: subject, Text: &text, HTML: &html}, {Subject: subject, HTML: &html}} {
			otp := extraction.FindOTP(m, nil)
			values := otp.Candidates
			if otp.Status == extraction.Found {
				values = []string{otp.Value}
			}
			for _, value := range values {
				if !anOTP.MatchString(value) {
					t.Errorf("%q isn't an OTP", value)
				}
			}
			for _, l := range extraction.FindLinks(m, extraction.LinkFilter{}) {
				scheme, _, _ := strings.Cut(l.URL, ":")
				if scheme = strings.ToLower(scheme); scheme != "http" && scheme != "https" {
					t.Errorf("%q has another scheme", l.URL)
				}
				if u, err := url.Parse(l.URL); err == nil && u.Host == "" {
					t.Errorf("%q has no host", l.URL)
				}
			}
		}
	})
}
