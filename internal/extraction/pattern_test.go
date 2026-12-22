package extraction_test

import (
	"slices"
	"strings"
	"testing"

	"github.com/yhagus/mail-poller/internal/extraction"
)

func TestPatternSearchesOnlyTheBeginningOfALongMessage(t *testing.T) {
	t.Parallel()
	const searched = 256 << 10
	pattern, err := extraction.ParsePattern(`[0-9]{4,8}`)
	if err != nil {
		t.Fatal(err)
	}

	for name, test := range map[string]struct {
		text string
		want []string
	}{
		"code at the start":    {"482913 " + strings.Repeat("a ", searched), []string{"482913"}},
		"code after the limit": {strings.Repeat("a ", searched) + "482913", nil},
		// The limit falls behind the fourth digit, which alone would match as well.
		"code across the limit": {strings.Repeat("a", searched-5) + " 482913 a", nil},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			otp := extraction.FindOTP(extraction.Message{Text: &test.text}, pattern)
			var got []string
			if otp.Status != extraction.None {
				got = append(otp.Candidates, otp.Value)
			}
			if !slices.Equal(got, test.want) {
				t.Errorf("FindOTP = %+v, want %v", otp, test.want)
			}
		})
	}
}
