package extraction

import (
	"strings"
	"unicode"
	"unicode/utf8"
)

// defaultRules finds the OTP in a text without a custom pattern.
//
// A candidate is a run of 4 to 8 digits that stands on its own. It isn't part of a longer
// number, word, URL, email address, phone number, price, date or time. "INV-482913",
// "+62 812-3456-7890", "Rp 150.000" and "24 December 2026" have no candidates.
//
// A candidate is near a code word ("code", "OTP", "kode", "verifikasi" and the others in
// codeWords) in one of two cases:
//
//  1. Both are in the same sentence, as in "Your code is 482913" and "482913 adalah kode
//     verifikasi Anda". A sentence ends with ".", "!", "?" or the line, but not after "No."
//     and "Rp.". The cells in one row of an HTML table are one line, and every other HTML
//     block has lines of its own.
//  2. The candidate starts a line, is a sentence by itself, and the text just above it has
//     a code word but no candidate near one. The text just above is the previous line, or
//     the whole previous paragraph after a blank line. Lines without letters are skipped.
//
// Three things are never near a code word:
//
//   - What comes after "not", "never", "jangan", "tidak" and the like in a sentence. Code
//     words don't count there either: "Never share your code" announces nothing.
//   - A number that another word lays claim to, as in "order 48291377", "kode pos 12190"
//     or "card ending in 4821". Without a code word in its sentence it isn't a candidate.
//   - A number from 1900 to 2099 in a sentence about copyright.
//
// The OTP is the only candidate near a code word or, when there is none, the only
// candidate at all. Several different ones are ambiguous. A number from 1900 to 2099 is
// taken for a year, and is a candidate only near a code word.
func defaultRules(text string) OTP {
	var d detector
	for line := range strings.SplitSeq(withoutURLs(readable(text)), "\n") {
		if strings.TrimSpace(line) == "" {
			d.endParagraph()
		} else {
			d.readLine(line)
		}
	}
	if len(d.near) > 0 {
		return d.near.result()
	}
	return d.others.result()
}

// detector applies the default rules to a text, line by line.
type detector struct {
	near, others candidates
	above        passage // The text just above the next line.
	paragraph    passage // The lines so far of the current paragraph.
}

// passage is what matters of a line or a paragraph to a candidate below it.
type passage struct {
	hasLetters   bool
	hasCodeWord  bool
	hasCandidate bool // One near a code word.
}

func (p *passage) add(other passage) {
	p.hasLetters = p.hasLetters || other.hasLetters
	p.hasCodeWord = p.hasCodeWord || other.hasCodeWord
	p.hasCandidate = p.hasCandidate || other.hasCandidate
}

func (d *detector) endParagraph() {
	if d.paragraph.hasLetters {
		d.above = d.paragraph
		d.paragraph = passage{}
	}
}

func (d *detector) readLine(line string) {
	var read passage
	current := sentence{startsLine: true}
	var beforePrevious, previous word
	w, ok := nextWord(line, 0)
	for ok {
		next, hasNext := nextWord(line, w.end)
		current.add(line, neighbours{beforePrevious, previous, next}, w)
		if !w.isNumber() {
			read.hasLetters = true
		}
		beforePrevious, previous = previous, w
		if !hasNext || endsSentence(w, line[w.end:next.start]) {
			read.add(d.endSentence(current))
			current = sentence{}
			beforePrevious, previous = word{}, word{end: w.end}
		}
		w, ok = next, hasNext
	}
	if read.hasLetters {
		d.above = read
		d.paragraph.add(read)
	}
}

// endSentence decides about the numbers in a sentence.
func (d *detector) endSentence(s sentence) passage {
	announced := s.startsLine && s.words == 1 && d.above.hasCodeWord && !d.above.hasCandidate
	read := passage{hasCodeWord: s.hasCodeWord}
	for _, n := range s.numbers {
		near := announced || s.hasCodeWord && !n.afterNegation && !n.isLabelled
		switch {
		case n.isYear && (s.isCopyright || !near):
		case near:
			d.near.add(n.value)
			read.hasCandidate = true
		case !n.isLabelled || s.hasCodeWord:
			d.others.add(n.value)
		}
	}
	return read
}

// sentence is what the rules need to know of a sentence.
type sentence struct {
	startsLine  bool
	words       int
	numbers     []number
	hasCodeWord bool
	isNegated   bool // From here on.
	isLabelling bool // The next number belongs to a word such as "order".
	isCopyright bool
}

// number is a run of digits that can be an OTP.
type number struct {
	value         string
	isYear        bool
	isLabelled    bool
	afterNegation bool
}

// neighbours are the words around another one. Those before it are empty at the start of
// a sentence, and the one after it is empty at the end of a line.
type neighbours struct {
	beforePrevious, previous, next word
}

func (s *sentence) add(line string, around neighbours, w word) {
	s.words++
	if strings.Contains(line[around.previous.end:w.start], "©") || copyrightWords[w.text] {
		s.isCopyright = true
	}
	switch {
	case isNegation(w.text):
		s.isNegated = true
	case !s.isNegated && isCodeWord(around, w):
		s.hasCodeWord = true
	}

	isYear := w.isYear()
	if w.isNumber() && len(w.text) >= 4 && len(w.text) <= 8 &&
		isStandalone(line[:w.start], line[w.end:]) && !isPrice(line, around, w) && !(isYear && isInDate(around)) {
		s.numbers = append(s.numbers, number{w.text, isYear, s.isLabelling, s.isNegated})
	}

	switch {
	case otherLabels[w.text], isCode(w.text) && otherLabels[around.previous.text]: // "order", "postal code"
		s.isLabelling = true
	case !linkingWords[w.text]:
		s.isLabelling = false
	}
}

// endsSentence reports whether a sentence ends after w, with gap up to the next word.
func endsSentence(w word, gap string) bool {
	if isAbbreviation := w.text == "no" || w.text == "rp"; isAbbreviation && gap == ". " {
		return false
	}
	// In "example.com" and "14.30" the sentence goes on.
	return len(gap) > 1 && strings.ContainsAny(gap[:len(gap)-1], ".!?")
}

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
	case isJoined(left), isJoined(right):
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

func isDigit(r rune) bool {
	return r >= '0' && r <= '9'
}
