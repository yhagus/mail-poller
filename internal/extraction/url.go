package extraction

import (
	"strings"
	"unicode"
)

// nextURL returns the place of the first HTTP or HTTPS URL in a text, at or after a
// position.
func nextURL(text string, from int) (start, end int, ok bool) {
	const separator = "://"
	for {
		i := strings.Index(text[from:], separator)
		if i < 0 {
			return 0, 0, false
		}
		scheme := text[from : from+i]
		from += i + len(separator)
		for _, name := range []string{"https", "http"} {
			if start := len(scheme) - len(name); start >= 0 && strings.EqualFold(scheme[start:], name) {
				if rest := urlLength(text[from:]); rest > 0 {
					return from - len(separator) - len(name), from + rest, true
				}
			}
		}
	}
}

// urlLength returns how much of the start of text belongs to a URL. Punctuation and
// closing brackets at the end belong to the sentence around it, unless the bracket was
// opened inside the URL.
func urlLength(text string) int {
	if end := strings.IndexFunc(text, cannotBeInURL); end >= 0 {
		text = text[:end]
	}
	extra := map[byte]int{
		')': strings.Count(text, ")") - strings.Count(text, "("),
		']': strings.Count(text, "]") - strings.Count(text, "["),
	}
	for text != "" {
		last := text[len(text)-1]
		switch {
		case strings.IndexByte(".,;:!?'*", last) >= 0:
		case extra[last] > 0:
			extra[last]--
		default:
			return len(text)
		}
		text = text[:len(text)-1]
	}
	return 0
}

func cannotBeInURL(r rune) bool {
	switch r {
	case '<', '>', '"', '`', '{', '}', '|', '\\', '^':
		return true
	}
	return unicode.IsSpace(r) || unicode.IsControl(r) || r > unicode.MaxASCII && (unicode.IsPunct(r) || unicode.IsSymbol(r))
}

// withoutURLs replaces every URL in text with a space.
func withoutURLs(text string) string {
	var rest strings.Builder
	from := 0
	for {
		start, end, ok := nextURL(text, from)
		if !ok {
			break
		}
		rest.WriteString(text[from:start])
		rest.WriteByte(' ')
		from = end
	}
	if from == 0 {
		return text
	}
	rest.WriteString(text[from:])
	return rest.String()
}
