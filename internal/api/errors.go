package api

import (
	"fmt"
	"math"
	"net/http"
	"strconv"
	"time"
)

// statusCallerDisconnected is what proxies commonly log for such a request. HTTP
// defines no status for it, because nobody is left to receive one.
const statusCallerDisconnected = 499

// apiError is an error the caller is meant to see. Codes are part of the API
// contract and never change. Messages may.
type apiError struct {
	status  int
	code    string
	message string
	details any // Left out of the response when nil.
	// retryAfter fills the Retry-After header when it isn't 0.
	retryAfter time.Duration
	// challenge fills the WWW-Authenticate header when it isn't empty.
	challenge string
}

func (e *apiError) Error() string {
	return e.code + ": " + e.message
}

var (
	errNotFound = &apiError{
		status:  http.StatusNotFound,
		code:    "not_found",
		message: "There is no such API endpoint.",
	}
	errMethodNotAllowed = &apiError{
		status:  http.StatusMethodNotAllowed,
		code:    "method_not_allowed",
		message: "This endpoint doesn't support that method. The Allow header lists the ones it does.",
	}
	errInternal = &apiError{
		status:  http.StatusInternalServerError,
		code:    "internal_error",
		message: "Something went wrong in the service. Its log has the cause.",
	}
	// errMailboxNotFound also answers a Client that can't use the Mailbox, without
	// telling it that the Mailbox exists.
	errMailboxNotFound = &apiError{
		status:  http.StatusNotFound,
		code:    "mailbox_not_found",
		message: "There is no Mailbox with this name that you can use.",
	}
	errFolderNotFound = &apiError{
		status:  http.StatusNotFound,
		code:    "folder_not_found",
		message: "The Mailbox has no folder with this name, or it can't be opened.",
	}
	errMessageNotFound = &apiError{
		status:  http.StatusNotFound,
		code:    "message_not_found",
		message: "The folder has no Message with this ID any more. It may have been moved or deleted.",
	}
	errBookmarkInvalid = &apiError{
		status: http.StatusConflict,
		code:   "bookmark_invalid",
		message: "This Bookmark isn't valid for this Mailbox any more, or it was changed. " +
			"Take a new one before triggering the email.",
	}
	errClientNotFound = &apiError{
		status:  http.StatusNotFound,
		code:    "client_not_found",
		message: "There is no Client with this client ID.",
	}
	// errClientUnauthorized is for the endpoints that Clients use. It doesn't tell what
	// is wrong with the credentials.
	errClientUnauthorized = &apiError{
		status: http.StatusUnauthorized,
		code:   "unauthorized",
		message: "Send a client ID and client secret with HTTP Basic authentication. " +
			"They are missing or wrong, or the Client is revoked.",
		challenge: `Basic realm="Mail Poller", charset="UTF-8"`,
	}
	errClientRevoked = &apiError{
		status:  http.StatusConflict,
		code:    "client_revoked",
		message: "This Client is revoked, which is final. Create a new one instead.",
	}
	errLoginRejected = &apiError{
		status:  http.StatusBadGateway,
		code:    "mailbox_login_rejected",
		message: "The mail server rejected the login. Check the username and password.",
		details: map[string]string{"reason": "login"},
	}
	errLoginInterrupted = &apiError{
		status:  http.StatusBadGateway,
		code:    "mailbox_unreachable",
		message: "The IMAP server accepted the connection but sign-in could not finish. Try again later.",
		details: map[string]string{"reason": "network", "stage": "login"},
	}
	errMailServerUnreachable = &apiError{
		status:  http.StatusBadGateway,
		code:    "mailbox_unreachable",
		message: "The mail server didn't answer as expected. Check the host, port and TLS mode, or try again later.",
		details: map[string]string{"reason": "network"},
	}
	errMailServerCertificate = &apiError{
		status: http.StatusBadGateway,
		code:   "mailbox_unreachable",
		message: "The mail server's certificate isn't valid. It may have expired, belong to another host name, " +
			"or come from a certificate authority that the service doesn't know.",
		details: map[string]string{"reason": "certificate"},
	}
	errPasswordUnreadable = &apiError{
		status: http.StatusInternalServerError,
		code:   "mailbox_password_unreadable",
		message: "The saved password can't be decrypted. The service's encryption key has probably changed. " +
			"An administrator has to enter the password again.",
	}
	// errCallerDisconnected reaches no caller. It is the outcome in the Activity log.
	errCallerDisconnected = &apiError{
		status:  statusCallerDisconnected,
		code:    "caller_disconnected",
		message: "The caller disconnected before the response was ready.",
	}
)

// invalidRequest reports a request the caller has to change.
func invalidRequest(message string) *apiError {
	return &apiError{status: http.StatusBadRequest, code: "invalid_request", message: message}
}

// invalidField reports the one field that is missing or wrong.
func invalidField(field, message string) *apiError {
	err := invalidRequest(message)
	err.details = map[string]string{"field": field}
	return err
}

// missingField reports a required field that wasn't sent.
func missingField(field string) *apiError {
	return invalidField(field, fmt.Sprintf("%q is required.", field))
}

// unauthorized reports a missing session or a wrong password.
func unauthorized(message string) *apiError {
	return &apiError{status: http.StatusUnauthorized, code: "unauthorized", message: message}
}

// rateLimited reports a source that has to wait before it tries again.
func rateLimited(wait time.Duration) *apiError {
	return &apiError{
		status:     http.StatusTooManyRequests,
		code:       "rate_limited",
		message:    "Too many failed attempts from this address. Wait for the time in the Retry-After header.",
		retryAfter: wait,
	}
}

func writeError(w http.ResponseWriter, err *apiError) {
	type errorBody struct {
		Code    string `json:"code"`
		Message string `json:"message"`
		Details any    `json:"details,omitempty"`
	}
	if err.retryAfter > 0 {
		seconds := math.Ceil(err.retryAfter.Seconds())
		w.Header().Set("Retry-After", strconv.Itoa(int(seconds)))
	}
	if err.challenge != "" {
		w.Header().Set("WWW-Authenticate", err.challenge)
	}
	writeJSON(w, err.status, map[string]errorBody{
		"error": {Code: err.code, Message: err.message, Details: err.details},
	})
}
