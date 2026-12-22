package extraction

import "slices"

// Status says whether a Message has an OTP.
type Status string

const (
	Found     Status = "found"
	None      Status = "none"
	Ambiguous Status = "ambiguous"
)

// OTP is the result of looking for an OTP in a Message.
type OTP struct {
	Status     Status
	Value      string   // Empty unless Status is Found.
	Candidates []string // Empty unless Status is Ambiguous. In the order of the Message.
}

// maxCandidates is how many different candidates an OTP holds. More are left out: a
// Message with that many has no code that anyone could pick.
const maxCandidates = 20

// FindOTP looks for the OTP in the subject and body of a Message. The body is the plain
// text, or the text of the HTML when there is no plain text. pattern is nil for the
// default rules, which are explained at defaultRules.
func FindOTP(m Message, pattern *Pattern) OTP {
	if pattern != nil {
		return pattern.find(m)
	}
	return defaultRules(m.Subject + "\n\n" + m.body())
}

// candidates are different values in the order they were added.
type candidates []string

func (c *candidates) add(value string) {
	if len(*c) < maxCandidates && !slices.Contains(*c, value) {
		*c = append(*c, value)
	}
}

// result returns the OTP when all candidates are equally likely.
func (c candidates) result() OTP {
	switch len(c) {
	case 0:
		return OTP{Status: None}
	case 1:
		return OTP{Status: Found, Value: c[0]}
	}
	return OTP{Status: Ambiguous, Candidates: c}
}
