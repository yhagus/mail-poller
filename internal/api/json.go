package api

import (
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"mime"
	"net/http"
	"strings"
)

const maxBodyBytes = 64 << 10

// readJSON decodes the request body into target, a pointer to a struct. Unknown
// fields are errors, so a misspelled option is never silently ignored. Messages
// don't quote the body, because it can hold secrets.
func readJSON(w http.ResponseWriter, r *http.Request, target any) error {
	mediaType, _, err := mime.ParseMediaType(r.Header.Get("Content-Type"))
	if err != nil || mediaType != "application/json" {
		return invalidRequest("Send a JSON body with Content-Type: application/json.")
	}

	decoder := json.NewDecoder(http.MaxBytesReader(w, r.Body, maxBodyBytes))
	decoder.DisallowUnknownFields()
	if err := decoder.Decode(target); err != nil {
		return invalidBody(err)
	}
	if err := decoder.Decode(&struct{}{}); !errors.Is(err, io.EOF) {
		return invalidRequest("The body must hold a single JSON object.")
	}
	return nil
}

// readOptionalJSON is readJSON for an endpoint that works without a body. Without one it
// leaves target as it is.
func readOptionalJSON(w http.ResponseWriter, r *http.Request, target any) error {
	if r.ContentLength == 0 {
		return nil
	}
	return readJSON(w, r, target)
}

// invalidBody explains a decoding error without quoting the body's values.
func invalidBody(err error) *apiError {
	if tooLarge, ok := errors.AsType[*http.MaxBytesError](err); ok {
		return invalidRequest(fmt.Sprintf("The body is larger than %d bytes.", tooLarge.Limit))
	}
	if wrongType, ok := errors.AsType[*json.UnmarshalTypeError](err); ok && wrongType.Field != "" {
		return invalidField(wrongType.Field, fmt.Sprintf("%q has the wrong type.", wrongType.Field))
	}
	// encoding/json has no error type for this case.
	if quoted, ok := strings.CutPrefix(err.Error(), "json: unknown field "); ok {
		return invalidField(strings.Trim(quoted, `"`), fmt.Sprintf("%s is not a known field.", quoted))
	}
	return invalidRequest("The body isn't a valid JSON object.")
}

// writeJSON sends body with the given status. A failure to send can't be
// reported to the caller any more, so it is dropped.
func writeJSON(w http.ResponseWriter, status int, body any) {
	w.Header().Set("Content-Type", "application/json")
	w.Header().Set("Cache-Control", "no-store")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(body)
}
