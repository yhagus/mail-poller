package extraction

import (
	"errors"
	"fmt"
	"regexp"
	"regexp/syntax"
	"strings"
	"unicode"
	"unicode/utf8"
)

const (
	maxPatternLength = 300 // characters

	// maxPatternSize is how many instructions a pattern may compile to. Each can cost some
	// time for every character of a Message, and "x{1000}" alone has a thousand. Without
	// repeat counts, no pattern of maxPatternLength reaches this.
	maxPatternSize = 500

	// maxMatches is how many matches of a pattern are looked at in the subject, and in the
	// body. A pattern such as "a*" matches between all characters of a Message.
	maxMatches = 10_000

	// maxSearched is how much of the subject, and of the body, a pattern looks at, in
	// bytes. A slow pattern would keep a processor busy for many seconds in the longest
	// Message, and no OTP comes after that much text.
	maxSearched = 256 << 10
)

// Pattern is a custom pattern for OTPs.
type Pattern struct {
	expression *regexp.Regexp
}

// ParsePattern reads a regular expression in Go's syntax. An error says what is wrong with
// the pattern without quoting it.
func ParsePattern(pattern string) (*Pattern, error) {
	if strings.TrimSpace(pattern) == "" {
		return nil, errors.New("it is empty")
	}
	if utf8.RuneCountInString(pattern) > maxPatternLength {
		return nil, fmt.Errorf("it is longer than %d characters", maxPatternLength)
	}
	parsed, err := syntax.Parse(pattern, syntax.Perl)
	if err != nil {
		return nil, withoutPattern(err)
	}
	program, err := syntax.Compile(parsed.Simplify())
	if err != nil {
		return nil, withoutPattern(err)
	}
	if len(program.Inst) > maxPatternSize {
		return nil, errors.New("it is too large, use lower repeat counts")
	}
	expression, err := regexp.Compile(pattern)
	if err != nil {
		return nil, withoutPattern(err)
	}
	return &Pattern{expression}, nil
}

// withoutPattern returns an error with the kind of mistake only. The original quotes the
// part of the pattern that has it.
func withoutPattern(err error) error {
	if mistake, ok := errors.AsType[*syntax.Error](err); ok {
		return errors.New(mistake.Code.String())
	}
	return errors.New("it is invalid")
}

// beginning returns the first maxSearched bytes of text at most. It never cuts through a
// word, because half of a code would look like a code.
func beginning(text string) string {
	if len(text) <= maxSearched {
		return text
	}
	lastSpace := strings.LastIndexFunc(text[:maxSearched], unicode.IsSpace)
	return text[:lastSpace+1]
}

// find looks for the pattern in the subject and then in the body of a Message, both as
// readable returns them.
//
// A match gives the text of the first capture group, or all of it when the pattern has no
// groups. When that is empty or white space, the match doesn't count. All other matches
// are equally likely.
func (p *Pattern) find(m Message) OTP {
	var found candidates
	for _, text := range []string{readable(m.Subject), readable(m.body())} {
		text = beginning(text)
		for _, match := range p.expression.FindAllStringSubmatchIndex(text, maxMatches) {
			start, end := match[0], match[1]
			if len(match) > 2 {
				start, end = match[2], match[3]
			}
			if start < 0 { // The group is in a part of the pattern that wasn't used.
				continue
			}
			if value := text[start:end]; strings.TrimSpace(value) != "" {
				found = found.with(value)
			}
		}
	}
	return found.result()
}
