package extraction

import "strings"

// sentence is what the rules need to know of a sentence. It is filled word by word.
type sentence struct {
	startsLine  bool
	start       int // The place of its first word in the line, in bytes.
	words       int
	numbers     []number
	isCopyright bool
	isNegated   bool // From here on.

	mentionsCode   bool // It has a code word.
	announcesCode  bool // It has one that isn't after a "not".
	namesOtherForm bool // A code word names something that isn't a candidate.

	// What is known about the next word, for when it is a number.
	owner       owner
	followsCode bool     // Only small words came after the last code word.
	openCode    codeKind // The code word in this clause, if it has no number yet.
	isAskedFor  bool     // "Enter".
}

// number is a candidate in a sentence.
type number struct {
	value      string
	isYear     bool
	owner      owner
	isNamed    bool
	isGiven    bool // A colon or "is" gives it to a code word.
	isAskedFor bool
	isSubject  bool // As in "482913 is".
	isNegated  bool // It comes after a "not".
}

// codeKind is how sure it is that a code word means an OTP.
type codeKind int

const (
	noCode   codeKind = iota
	someCode          // "code" and "kode", which can also be the code of a shop.
	otpCode
)

// owner is the word that a number belongs to, apart from code words.
type owner int

const (
	nobody owner = iota
	// codeName is a word such as "transaksi" in "OTP transaksi 482913". It can say what
	// the OTP is for, or that the number isn't the OTP.
	codeName
	otherWord // "order 48291377"
	// quantity stands for every word whose number can't be an OTP: "limit 5000000".
	quantity
)

// neighbours are the words around another one. Those before it are empty at the start of
// a sentence, and the one after it is empty at the end of a line.
type neighbours struct {
	beforePrevious, previous, next word
}

func (s *sentence) add(line string, around neighbours, w word) {
	if s.words == 0 {
		s.start = w.start
	}
	s.words++
	gap := line[around.previous.end:w.start]
	if strings.Contains(gap, "©") || copyrightWords[w.text] {
		s.isCopyright = true
	}
	if strings.ContainsAny(gap, ",;") { // The end of a clause.
		s.followsCode, s.openCode = false, noCode
	}

	isGiven := s.givesToCode(gap, around.previous)
	if (s.followsCode || isGiven) && otherForm(line[w.start:]) != "" {
		s.namesOtherForm = true
	}
	if w.isNumber() {
		s.addNumber(line, around, w, isGiven)
	} else {
		s.addWord(line, around, w)
	}
}

// givesToCode reports whether gap and the word before it give what comes next to a code
// word further back, as in "code for your account: 482913". In "code for order number:
// 48291377" they don't.
func (s *sentence) givesToCode(gap string, previous word) bool {
	if s.openCode == noCode || s.owner == quantity || s.owner != nobody && numberWords[previous.text] {
		return false
	}
	return strings.ContainsAny(gap, ":\t-–—") || copulas[previous.text]
}

func (s *sentence) addNumber(line string, around neighbours, w word, isGiven bool) {
	n := number{
		value:      w.text,
		isYear:     w.isYear(),
		owner:      s.owner,
		isNamed:    s.followsCode || isGiven && s.openCode == otpCode && s.owner == nobody,
		isGiven:    isGiven,
		isAskedFor: s.isAskedFor,
		isSubject:  s.owner == nobody && copulas[around.next.text],
		isNegated:  s.isNegated,
	}
	s.owner, s.followsCode, s.isAskedFor = nobody, false, false
	if !isCandidate(line, around, w) {
		return
	}
	if n.owner == quantity {
		if s.openCode == noCode || !strings.Contains(line[around.previous.end:w.start], ":") {
			return
		}
		n.owner = otherWord // "OTP reference: 482913" can mean both.
	}
	if n.isGiven || n.owner == nobody {
		s.openCode = noCode
	}
	s.numbers = append(s.numbers, n)
}

func (s *sentence) addWord(line string, around neighbours, w word) {
	switch kind := codeKindOf(around, w); {
	case isNegation(w.text):
		s.isNegated = true
		s.owner, s.followsCode, s.isAskedFor = nobody, false, false
	case kind != noCode:
		s.mentionsCode = true
		s.owner, s.followsCode, s.isAskedFor = nobody, true, false
		s.openCode = max(s.openCode, kind)
		if !s.isNegated {
			s.nameSubject(line)
			s.announcesCode = true
		}
	default:
		s.owner = s.nextOwner(around.previous, w)
		s.followsCode = s.followsCode && (copulas[w.text] || smallWords[w.text])
		s.isAskedFor = askingWords[w.text] && !isNegation(around.previous.text) || s.isAskedFor && askingLinks[w.text]
	}
}

// nameSubject names what comes before "is" and a code word: "482913 is your code", or
// "G-482913 is your code" at the start of the sentence.
func (s *sentence) nameSubject(line string) {
	if last := len(s.numbers) - 1; last >= 0 && s.numbers[last].isSubject {
		s.numbers[last].isNamed = true
	}
	if s.announcesCode {
		return // An earlier code word has done the rest.
	}
	if form := otherForm(line[s.start:]); form != "" {
		after, _ := nextWord(line, s.start+len(form))
		s.namesOtherForm = s.namesOtherForm || copulas[after.text]
	}
}

// nextOwner returns who the next number belongs to after w, which isn't a code word.
func (s *sentence) nextOwner(previous, w word) owner {
	switch {
	case quantityWords[w.text], otherCodes[w.text]:
		return quantity
	case isCode(w.text), linkingWords[w.text] && s.owner != nobody: // "postal code", "order number"
		return s.owner
	case s.owner == quantity && (things[w.text] || quantityLinks[w.text] || copulas[w.text] || smallWords[w.text]):
		return quantity // "limit transaksi harian Anda adalah"
	case things[w.text] && (s.owner == codeName || codeNames[previous.text]):
		return codeName
	case things[w.text], placeWords[w.text]:
		return otherWord
	}
	return nobody
}

// endsSentence reports whether a sentence ends after w, with gap up to the next word.
func endsSentence(w word, gap string) bool {
	if isAbbreviation := w.text == "no" || w.text == "rp"; isAbbreviation && gap == ". " {
		return false
	}
	// In "example.com" and "14.30" the sentence goes on.
	return len(gap) > 1 && strings.ContainsAny(gap[:len(gap)-1], ".!?")
}
