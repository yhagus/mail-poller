package api

import (
	"fmt"
	"net/http"
	"net/url"
	"slices"
	"strconv"
	"time"
)

var errInvalidCursor = invalidField("cursor", `"cursor" must be the nextCursor of an earlier page.`)

// readQuery returns the query parameters of r, which must be among known. Like
// readJSON it refuses anything else, so a misspelled filter is never silently
// ignored. Each parameter is sent at most once, and an empty one counts as not sent.
func readQuery(r *http.Request, known ...string) (url.Values, error) {
	query, err := url.ParseQuery(r.URL.RawQuery)
	if err != nil {
		return nil, invalidRequest("The query string isn't valid.")
	}
	for name, values := range query {
		if !slices.Contains(known, name) {
			return nil, invalidField(name, fmt.Sprintf("%q is not a known query parameter.", name))
		}
		if len(values) > 1 {
			return nil, invalidField(name, fmt.Sprintf("Send %q only once.", name))
		}
	}
	return query, nil
}

// queryTime reads an RFC 3339 time, or the zero time when name isn't in query.
func queryTime(query url.Values, name string) (time.Time, error) {
	text := query.Get(name)
	if text == "" {
		return time.Time{}, nil
	}
	value, err := time.Parse(time.RFC3339, text)
	if err != nil {
		return time.Time{}, invalidField(name, fmt.Sprintf("%q must be an RFC 3339 time, such as 2026-01-02T03:04:05Z.", name))
	}
	return value, nil
}

// queryLimit reads the page size in "limit", which is byDefault when it isn't in query.
func queryLimit(query url.Values, byDefault, highest int) (int, error) {
	text := query.Get("limit")
	if text == "" {
		return byDefault, nil
	}
	limit, err := strconv.Atoi(text)
	if err != nil || limit < 1 || limit > highest {
		return 0, invalidField("limit", fmt.Sprintf(`"limit" must be a number from 1 to %d.`, highest))
	}
	return limit, nil
}
