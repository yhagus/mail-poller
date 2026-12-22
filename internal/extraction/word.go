package extraction

import (
	"regexp"
	"strings"
	"unicode"
	"unicode/utf8"
)

// word is a run of letters and digits in a line, with the apostrophes inside it.
type word struct {
	text       string // In lower case.
	start, end int    // Its place in the line, in bytes.
}

// nextWord returns the first word in line at or after a position.
func nextWord(line string, from int) (word, bool) {
	start := strings.IndexFunc(line[from:], isWordRune)
	if start < 0 {
		return word{}, false
	}
	start += from
	end := start
	for end < len(line) {
		r, size := utf8.DecodeRuneInString(line[end:])
		if !isWordRune(r) {
			following, _ := utf8.DecodeRuneInString(line[end+size:])
			if r != '\'' && r != '’' || !unicode.IsLetter(following) {
				break
			}
		}
		end += size
	}
	return word{strings.ToLower(line[start:end]), start, end}, true
}

func isWordRune(r rune) bool {
	return unicode.IsLetter(r) || unicode.IsNumber(r) || unicode.IsMark(r)
}

// isNumber reports whether w has only the digits 0 to 9.
func (w word) isNumber() bool {
	return w.text != "" && strings.Trim(w.text, "0123456789") == ""
}

func (w word) isYear() bool {
	return w.isNumber() && len(w.text) == 4 && (w.text[:2] == "19" || w.text[:2] == "20")
}

// isDay reports whether w can be a day of a month: "24" or "24th".
func (w word) isDay() bool {
	return w.text != "" && len(w.text) <= len("24th") && isDigit(rune(w.text[0]))
}

// isCandidate reports whether w is a number that can be an OTP.
func isCandidate(line string, around neighbours, w word) bool {
	return w.isNumber() && len(w.text) >= 4 && len(w.text) <= 8 &&
		isStandalone(line[:w.start], line[w.end:]) &&
		!isPrice(line, around, w) &&
		!hasUnit(line, around, w) &&
		!(w.isYear() && isInDate(around))
}

// otherFormPattern matches the start of a text that looks like a code, but not like a
// candidate: "K7QX2M", "G-482913", "482 913" and "4", "8", "2", "9" in cells of a table.
// Letters are capital ones, so that names such as "toko24" aren't codes.
var otherFormPattern = regexp.MustCompile(
	`^(?:[A-Z]+[0-9][A-Z0-9]*|[0-9]+[A-Z][A-Z0-9]*|[A-Z]{1,4}-[0-9]{4,8}|[0-9]{1,4}(?:[ \t-][0-9]{1,4})+)\b`)

// datePattern matches a date that otherFormPattern matches too: "24-12-2026".
var datePattern = regexp.MustCompile(`^(?:[0-9]{1,2}[ -][0-9]{1,2}[ -](?:19|20)[0-9]{2}|(?:19|20)[0-9]{2}-[0-9]{1,2}-[0-9]{1,2})$`)

// otherForm returns what otherFormPattern matches at the start of text, if that has 4 to
// 10 letters and digits. More are a phone number, for example.
func otherForm(text string) string {
	const minLength, maxLength = 4, 10
	const longest = 2*maxLength + 1 // With what is between the characters, and one more.
	form := otherFormPattern.FindString(text[:min(len(text), longest)])
	length := len(form) - strings.Count(form, " ") - strings.Count(form, "\t") - strings.Count(form, "-")
	if length < minLength || length > maxLength || datePattern.MatchString(form) {
		return ""
	}
	return form
}

// isOtherForm reports whether line has nothing else than what otherForm returns.
func isOtherForm(line string) bool {
	content := strings.TrimFunc(line, func(r rune) bool { return !isWordRune(r) })
	return content != "" && otherForm(content) == content
}

// hasUnit reports whether w is a quantity: "3600 seconds".
func hasUnit(line string, around neighbours, w word) bool {
	return units[around.next.text] && strings.Trim(line[w.end:around.next.start], " (") == ""
}

// isInDate reports whether a year comes after a month: "24 December 2026", "Dec 24, 2026".
func isInDate(around neighbours) bool {
	return months[around.previous.text] || months[around.beforePrevious.text] && around.previous.isDay()
}

// isPrice reports whether a currency is next to w: "Rp. 150000", "1250 USD". Symbols such
// as "$" are for isStandalone.
func isPrice(line string, around neighbours, w word) bool {
	return currencies[around.previous.text] && strings.Trim(line[around.previous.end:w.start], " .:") == "" ||
		currencies[around.next.text] && strings.Trim(line[w.end:around.next.start], " ") == ""
}

// isStandalone reports whether a number between before and after isn't part of something
// longer.
func isStandalone(before, after string) bool {
	isHidden := startsMask(after)
	var left, right [3]rune // The closest is first. They are 0 beyond the line.
	for i := range left {
		r, size := utf8.DecodeLastRuneInString(before)
		if size > 0 {
			left[i], before = r, before[:len(before)-size]
		}
		if r, size = utf8.DecodeRuneInString(after); size > 0 {
			right[i], after = r, after[size:]
		}
	}
	switch {
	case isJoined(left), isJoined(right), isHidden:
		return false
	case left[0] == '+', left[0] == '#', right[0] == '%':
		return false
	case left[0] == ')' && isDigit(left[1]), left[0] == ' ' && left[1] == ')' && isDigit(left[2]): // "(021) 5550123"
		return false
	case isMask(left) && right[0] != '*' && right[1] != '*': // "**** 4821", but not "**482913**"
		return false
	}
	return true
}

// isJoined reports whether the characters next to a number, the closest first, make it a
// part of something longer.
func isJoined(beside [3]rune) bool {
	closest, second := beside[0], beside[1]
	switch closest {
	case ' ': // "0812 3456 7890", "$ 1250"
		return isDigit(second) || unicode.Is(unicode.Sc, second)
	case ',', ':': // "1250,00", "14:30:4829", but not "Code:482913"
		return isDigit(second)
	case '.', '/', '\\', '_', '@', '=', '&', '-', '‐', '‑', '–', '−': // "INV-482913", "shop.example/482913"
		return isWordRune(second)
	}
	return unicode.Is(unicode.Sc, closest)
}

// isMask reports whether the characters before a number, the closest first, stand for
// digits that are left out.
func isMask(before [3]rune) bool {
	if before[0] == ' ' {
		before[0], before[1] = before[1], before[2]
	}
	return before[0] == before[1] && (before[0] == '*' || before[0] == '•')
}

// startsMask reports whether after a number come characters that stand for digits, and
// then more digits: "0812****3456".
func startsMask(after string) bool {
	rest := strings.TrimLeft(after, "*•")
	return len(after)-len(rest) >= len("**") && rest != "" && isDigit(rune(rest[0]))
}

func isDigit(r rune) bool {
	return r >= '0' && r <= '9'
}
