package api

import (
	"errors"
	"fmt"
	"net/http"
	"strings"
	"time"
	"unicode"
	"unicode/utf8"

	"github.com/yhagus/mail-poller/internal/extraction"
	"github.com/yhagus/mail-poller/internal/polling"
	"github.com/yhagus/mail-poller/internal/provider"
	"github.com/yhagus/mail-poller/internal/store"
)

const (
	maxFolderLength = 1000 // characters
	maxFilterLength = 1000 // characters, about as long as a line in a Message can be.

	// The limits of DNS, in bytes.
	maxHostNameLength  = 253
	maxHostLabelLength = 63
)

// takeBookmark returns a Bookmark for the current position in a folder.
func (a *API) takeBookmark(w http.ResponseWriter, r *http.Request, _ store.Client, m store.Mailbox) error {
	var fields struct {
		Folder *string `json:"folder"`
	}
	if err := readOptionalJSON(w, r, &fields); err != nil {
		return err
	}
	folder := provider.Inbox
	if fields.Folder != nil {
		if !validFolder(*fields.Folder) {
			return errInvalidFolder
		}
		folder = *fields.Folder
	}
	bookmark, err := a.poller.TakeBookmark(r.Context(), m.ID, folder)
	if err != nil {
		return mailboxError(err)
	}
	writeJSON(w, http.StatusOK, map[string]string{"bookmark": bookmark})
	return nil
}

var errInvalidFolder = invalidField("folder", fmt.Sprintf(`"folder" must have 1 to %d characters, without line breaks. `+
	`Leave it out for the Inbox.`, maxFolderLength))

func validFolder(name string) bool {
	return name != "" &&
		utf8.RuneCountInString(name) <= maxFolderLength &&
		!strings.ContainsFunc(name, unicode.IsControl)
}

// pollFields are the fields of a Poll in a request. One that is absent or null is nil.
type pollFields struct {
	Bookmark        *string `json:"bookmark"`
	TimeoutSeconds  *int    `json:"timeoutSeconds"`
	IntervalSeconds *int    `json:"intervalSeconds"`
	Recipient       *string `json:"recipient"`
	Sender          *string `json:"sender"`
	Subject         *string `json:"subject"`
	OTPPattern      *string `json:"otpPattern"`
	LinkDomain      *string `json:"linkDomain"`
	LinkText        *string `json:"linkText"`
}

// pollFilters are the filters and times that a Poll used, defaults included. A filter
// that wasn't used is nil. The link filters select links, not Messages.
type pollFilters struct {
	Recipient       *string `json:"recipient"`
	Sender          *string `json:"sender"`
	Subject         *string `json:"subject"`
	LinkDomain      *string `json:"linkDomain"`
	LinkText        *string `json:"linkText"`
	TimeoutSeconds  int     `json:"timeoutSeconds"`
	IntervalSeconds int     `json:"intervalSeconds"`
}

// filters fills in the defaults, or reports the first field that has an invalid value.
func (f *pollFields) filters() (pollFilters, error) {
	used := pollFilters{
		Recipient:       f.Recipient,
		Sender:          f.Sender,
		Subject:         f.Subject,
		LinkDomain:      f.LinkDomain,
		LinkText:        f.LinkText,
		TimeoutSeconds:  seconds(polling.DefaultTimeout),
		IntervalSeconds: seconds(polling.DefaultInterval),
	}
	if f.TimeoutSeconds != nil {
		used.TimeoutSeconds = *f.TimeoutSeconds
	}
	if f.IntervalSeconds != nil {
		used.IntervalSeconds = *f.IntervalSeconds
	}
	switch {
	case !between(used.TimeoutSeconds, 0, polling.MaxTimeout):
		return pollFilters{}, invalidSeconds("timeoutSeconds", 0, polling.MaxTimeout)
	case !between(used.IntervalSeconds, polling.MinInterval, polling.MaxInterval):
		return pollFilters{}, invalidSeconds("intervalSeconds", polling.MinInterval, polling.MaxInterval)
	case !validFilter(f.Recipient):
		return pollFilters{}, invalidFilter("recipient")
	case !validFilter(f.Sender):
		return pollFilters{}, invalidFilter("sender")
	case !validFilter(f.Subject):
		return pollFilters{}, invalidFilter("subject")
	case f.LinkDomain != nil && !validHostName(*f.LinkDomain):
		return pollFilters{}, invalidField("linkDomain", `"linkDomain" must be a host name such as "shop.example", `+
			`without a scheme, port or path. Leave it out to get the links to every domain.`)
	case !validFilter(f.LinkText):
		return pollFilters{}, invalidFilter("linkText")
	}
	return used, nil
}

// otpPattern returns the custom pattern for the OTP, or nil when there is none. It isn't
// one of the filters, because those are recorded and a pattern can hold a part of the OTP.
func (f *pollFields) otpPattern() (*extraction.Pattern, error) {
	if f.OTPPattern == nil {
		return nil, nil
	}
	pattern, err := extraction.ParsePattern(*f.OTPPattern)
	if err != nil {
		return nil, invalidField("otpPattern", fmt.Sprintf(`"otpPattern" isn't a regular expression that can be used: %v. `+
			`Leave it out for the default rules.`, err))
	}
	return pattern, nil
}

// record adds the filters to the Activity log entry.
func (f pollFilters) record(act *activity) {
	for name, value := range map[string]*string{
		"recipient": f.Recipient, "sender": f.Sender, "subject": f.Subject, "linkDomain": f.LinkDomain, "linkText": f.LinkText,
	} {
		if value != nil {
			act.setFilter(name, *value)
		}
	}
	act.setFilter("timeoutSeconds", f.TimeoutSeconds)
	act.setFilter("intervalSeconds", f.IntervalSeconds)
}

func seconds(d time.Duration) int {
	return int(d / time.Second)
}

// between reports whether a number of seconds is in the range from low to high.
func between(value int, low, high time.Duration) bool {
	return value >= seconds(low) && value <= seconds(high)
}

func invalidSeconds(field string, low, high time.Duration) *apiError {
	return invalidField(field, fmt.Sprintf("%q must be a whole number from %d to %d.", field, seconds(low), seconds(high)))
}

// validFilter refuses an empty filter, which is nearly always a variable that the test
// forgot to set. Without the filter, the Poll could return the Message of another test.
func validFilter(value *string) bool {
	return value == nil || strings.TrimSpace(*value) != "" && utf8.RuneCountInString(*value) <= maxFilterLength
}

// validHostName reports whether name can be the host in a URL. It accepts IPv4 addresses,
// and letters outside ASCII.
func validHostName(name string) bool {
	name = strings.TrimSuffix(name, ".")
	if len(name) > maxHostNameLength {
		return false
	}
	for label := range strings.SplitSeq(name, ".") {
		if label == "" || len(label) > maxHostLabelLength || label[0] == '-' || label[len(label)-1] == '-' {
			return false
		}
		for _, r := range label {
			if r != '-' && r != '_' && !unicode.IsLetter(r) && !unicode.IsDigit(r) && !unicode.IsMark(r) {
				return false
			}
		}
	}
	return true
}

func invalidFilter(field string) *apiError {
	return invalidField(field, fmt.Sprintf("%q must not be empty or longer than %d characters. Leave it out to match everything.",
		field, maxFilterLength))
}

// poll waits for a matching Message newer than a Bookmark.
func (a *API) poll(w http.ResponseWriter, r *http.Request, _ store.Client, m store.Mailbox) error {
	var fields pollFields
	if err := readJSON(w, r, &fields); err != nil {
		return err
	}
	if fields.Bookmark == nil || *fields.Bookmark == "" {
		return missingField("bookmark")
	}
	filters, err := fields.filters()
	if err != nil {
		return err
	}
	otpPattern, err := fields.otpPattern()
	if err != nil {
		return err
	}
	filters.record(activityOf(r))

	found, err := a.poller.Poll(r.Context(), m.ID, polling.Request{
		Bookmark: *fields.Bookmark,
		Filter: polling.Filter{
			Recipient: valueOf(filters.Recipient),
			Sender:    valueOf(filters.Sender),
			Subject:   valueOf(filters.Subject),
		},
		Timeout:  time.Duration(filters.TimeoutSeconds) * time.Second,
		Interval: time.Duration(filters.IntervalSeconds) * time.Second,
	})
	if err != nil {
		return pollError(err, filters)
	}
	content := messageContent(found)
	writeJSON(w, http.StatusOK, struct {
		Message messageResponse `json:"message"`
		OTP     otpResponse     `json:"otp"`
		Links   []linkResponse  `json:"links"`
	}{
		newMessageResponse(found),
		newOTPResponse(extraction.FindOTP(content, otpPattern)),
		newLinkResponses(extraction.FindLinks(content, extraction.LinkFilter{
			Domain: valueOf(filters.LinkDomain),
			Text:   valueOf(filters.LinkText),
		})),
	})
	return nil
}

// valueOf returns the string that s points to, or "" when it is nil.
func valueOf(s *string) string {
	if s == nil {
		return ""
	}
	return *s
}

// pollError returns what the caller sees of an error from a Poll.
func pollError(err error, used pollFilters) error {
	if timeout, ok := errors.AsType[*polling.TimeoutError](err); ok {
		return &apiError{
			status: http.StatusRequestTimeout,
			code:   "poll_timeout",
			message: "No Message matched in time. The details have the filters used, " +
				"and how many new Messages they rejected.",
			details: struct {
				Filters          pollFilters `json:"filters"`
				RejectedMessages int         `json:"rejectedMessages"`
			}{used, timeout.RejectedMessages},
		}
	}
	if errors.Is(err, polling.ErrBookmarkInvalid) {
		return errBookmarkInvalid
	}
	return mailboxError(err)
}
