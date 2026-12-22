package extraction

import (
	"slices"
	"strings"
)

// defaultRules finds the OTP in a text without a custom pattern. A wrong OTP does more
// harm than none, because the test goes on with it. So a number is chosen only when no
// other one has a claim that comes close.
//
// A candidate is a run of 4 to 8 digits that stands on its own. It isn't part of a longer
// number, word, URL, email address, phone number, price, date or time: "INV-482913",
// "+62 812-3456-7890", "Rp 150.000" and "24 December 2026" have no candidates. It isn't
// a quantity or a number of something else either, as in "3600 seconds", "limit 5000000",
// "until 2359", "call 1500888" and "kode pos 12190".
//
// What counts is where a candidate stands to a code word: "code", "OTP", "kode",
// "verifikasi" and the others in codeKindOf. It is
//
//   - named in "Kode OTP Anda adalah 482913", "482913 is your code" and "Kode OTP untuk
//     login: 482913", when the reader is asked for it in a sentence with a code word, as in
//     "Enter 482913 to verify your email", and when it is a line of its own right below a
//     text with a code word that names nothing yet. Right below is the next line, or the
//     next paragraph.
//   - near when it is in the same sentence. A sentence ends with ".", "!", "?" or the line.
//     The cells in one row of an HTML table are one line, and every other HTML block has
//     lines of its own.
//   - askedFor in a sentence without a code word: "Enter 482913".
//   - doubtful on a line of its own, after a "not" in a sentence with a code word, as in
//     "Never share this code with 5712", and in "OTP transaksi 482913".
//   - claimed when another word in a sentence with a code word has it: "Your code for order
//     48291377". Without a code word it isn't a candidate at all. After a colon it is near:
//     "Verification code for your account: 482913".
//   - unrelated otherwise.
//
// The OTP is the only candidate that is named or near. It has to be the only one that is
// asked for too and, when it is no more than near, the only doubtful one. When none is
// named or near, the OTP is the only candidate of all. In every other case the candidates
// that come into question are ambiguous. A claimed one is never the OTP, but it comes into
// question next to those that are neither named nor near.
//
// A code word can also name something that isn't a candidate, such as "K7QX2M" or
// "482 913". Then the Message has no OTP, unless a candidate is named too.
//
// A number from 1900 to 2099 is taken for a year, and is a candidate only when it is named
// or near, and not in a sentence about copyright.
func defaultRules(text string) OTP {
	var d detector
	for line := range strings.SplitSeq(withoutURLs(readable(text)), "\n") {
		if strings.TrimSpace(line) == "" {
			d.endParagraph()
		} else {
			d.readLine(line)
		}
	}
	return d.result()
}

// standing is where a candidate stands to the code words.
type standing int

const (
	unrelated standing = iota
	claimed
	doubtful
	askedFor
	near // Or named.
)

// detector applies the default rules to a text, line by line.
type detector struct {
	seen []candidate // In the order of the text, and at most maxCandidates of each standing.

	hasNamed     bool // A candidate is named.
	hasOtherForm bool // Something is named that isn't a candidate.

	above     passage // The text just above the next line.
	paragraph passage // The lines so far of the current paragraph.
}

type candidate struct {
	value    string
	standing standing
}

func (d *detector) add(added candidate) {
	same := 0
	for _, c := range d.seen {
		if c == added {
			return
		}
		if c.standing == added.standing {
			same++
		}
	}
	if same < maxCandidates {
		d.seen = append(d.seen, added)
	}
}

// among returns the candidates with one of these standings.
func (d *detector) among(standings ...standing) candidates {
	var values candidates
	for _, c := range d.seen {
		if slices.Contains(standings, c.standing) {
			values = values.with(c.value)
		}
	}
	return values
}

func (d *detector) result() OTP {
	switch {
	case d.hasNamed:
		return d.among(near, askedFor).result()
	case d.hasOtherForm:
		return OTP{Status: None}
	case len(d.among(near)) > 0:
		return d.among(near, askedFor, doubtful).result()
	case len(d.among(askedFor, doubtful, unrelated)) > 0:
		return d.among(askedFor, doubtful, unrelated, claimed).result()
	}
	return OTP{Status: None}
}

// passage is what matters of a line or a paragraph to a candidate below it.
type passage struct {
	hasLetters  bool
	hasCodeWord bool // One that isn't after a "not".
	hasOTP      bool // The code word names something, so it doesn't name what is below.
}

func (p *passage) add(other passage) {
	p.hasLetters = p.hasLetters || other.hasLetters
	p.hasCodeWord = p.hasCodeWord || other.hasCodeWord
	p.hasOTP = p.hasOTP || other.hasOTP
}

// namesNext reports whether the next line, when it is only a number, is the OTP.
func (p *passage) namesNext() bool {
	return p.hasCodeWord && !p.hasOTP
}

func (d *detector) endParagraph() {
	if d.paragraph.hasLetters {
		d.above = d.paragraph
		d.paragraph = passage{}
	}
}

func (d *detector) readLine(line string) {
	if d.above.namesNext() && isOtherForm(line) {
		d.hasOtherForm = true
		d.above.hasOTP = true
		return
	}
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
	read := passage{hasCodeWord: s.announcesCode, hasOTP: s.namesOtherForm}
	d.hasOtherForm = d.hasOtherForm || s.namesOtherForm
	isOwnLine := s.startsLine && s.words == 1
	for _, n := range s.numbers {
		isPlain := n.owner == nobody && !n.isNegated
		isNamed := n.isNamed || isOwnLine && d.above.namesNext() || n.isAskedFor && s.announcesCode && isPlain
		isNear := isNamed || n.isGiven || s.announcesCode && isPlain
		switch {
		case n.isYear && (s.isCopyright || !isNear):
		case isNear:
			d.add(candidate{n.value, near})
			d.hasNamed = d.hasNamed || isNamed
			read.hasOTP = read.hasOTP || isNamed
		case n.owner == otherWord && !s.mentionsCode:
		case n.owner == otherWord:
			d.add(candidate{n.value, claimed})
		case n.isAskedFor:
			d.add(candidate{n.value, askedFor})
		case s.mentionsCode, isOwnLine:
			d.add(candidate{n.value, doubtful})
		default:
			d.add(candidate{n.value, unrelated})
		}
	}
	return read
}
