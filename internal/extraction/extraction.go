// Package extraction finds the OTP and the links in a Message. Messages are untrusted, so
// everything here takes time in proportion to their size.
package extraction

import (
	"strings"
	"unicode"
)

// Message has the parts of a Message that are searched, in UTF-8 and with lines that end
// with "\n".
type Message struct {
	Subject string
	Text    *string // Nil when the Message has no plain text.
	HTML    *string // Nil when the Message has no HTML.
}

// body returns the text that an OTP is looked for in: the plain text or, when there is
// none or only white space, the text of the HTML.
func (m Message) body() string {
	switch {
	case m.hasPlainText():
		return *m.Text
	case m.HTML != nil:
		return htmlText(*m.HTML)
	}
	return ""
}

// TextFromHTML returns the text of the HTML if an OTP is looked for in that, and nil if
// the Message has plain text or no HTML.
func (m Message) TextFromHTML() *string {
	if m.hasPlainText() || m.HTML == nil {
		return nil
	}
	return new(htmlText(*m.HTML))
}

func (m Message) hasPlainText() bool {
	return m.Text != nil && strings.TrimSpace(*m.Text) != ""
}

// readable returns text the way it looks to a reader: without invisible characters, such
// as the zero-width spaces that keep mail apps from making a phone number out of a code,
// and with plain spaces instead of other kinds.
func readable(text string) string {
	return strings.Map(func(r rune) rune {
		switch {
		case unicode.Is(unicode.Cf, r):
			return -1
		case unicode.Is(unicode.Zs, r):
			return ' '
		}
		return r
	}, text)
}
