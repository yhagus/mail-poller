package api

import (
	"errors"
	"fmt"
	"net/http"
	"net/url"
	"strconv"
	"strings"

	"github.com/yhagus/mail-poller/internal/extraction"
	"github.com/yhagus/mail-poller/internal/provider"
	"github.com/yhagus/mail-poller/internal/store"
)

// The page size of a list of Messages.
const (
	defaultMessageLimit = 25
	maxMessageLimit     = 100
)

// folderResponse is a folder of a Mailbox in a response.
type folderResponse struct {
	Name string         `json:"name"`
	Role *provider.Role `json:"role"`
}

// listFolders lists the folders of a Mailbox that can be opened, the Inbox first.
func (a *API) listFolders(w http.ResponseWriter, r *http.Request, m store.Mailbox) error {
	folders, err := a.reader.Folders(r.Context(), m.ID)
	if err != nil {
		return mailboxError(err)
	}
	list := struct {
		Folders []folderResponse `json:"folders"`
	}{Folders: []folderResponse{}}
	for _, folder := range folders {
		added := folderResponse{Name: folder.Name}
		if folder.Role != "" {
			added.Role = &folder.Role
		}
		list.Folders = append(list.Folders, added)
	}
	writeJSON(w, http.StatusOK, list)
	return nil
}

// listedMessage is a Message in a list.
type listedMessage struct {
	ID string `json:"id"`
	headerResponse
}

// openedMessage is a Message that was opened by its id.
type openedMessage struct {
	ID string `json:"id"`
	messageResponse
}

// listMessages lists the Messages in a folder, newest first.
func (a *API) listMessages(w http.ResponseWriter, r *http.Request, m store.Mailbox) error {
	query, err := readQuery(r, "folder", "limit", "cursor")
	if err != nil {
		return err
	}
	folder, err := queryFolder(query)
	if err != nil {
		return err
	}
	limit, err := queryLimit(query, defaultMessageLimit, maxMessageLimit)
	if err != nil {
		return err
	}
	before, err := queryCursor(query)
	if err != nil {
		return err
	}
	activityOf(r).setFilter("folder", folder)

	page, err := a.reader.Messages(r.Context(), m.ID, folder, before, limit)
	if errors.Is(err, provider.ErrPositionInvalid) {
		return invalidField("cursor", `The folder has been replaced since the last page. Leave "cursor" out to start again.`)
	}
	if err != nil {
		return mailboxError(err)
	}
	list := struct {
		Messages   []listedMessage `json:"messages"`
		NextCursor *string         `json:"nextCursor"`
	}{Messages: []listedMessage{}}
	for _, header := range page.Headers {
		list.Messages = append(list.Messages, listedMessage{messageID(header.Position), newHeaderResponse(header)})
	}
	if page.HasOlder {
		list.NextCursor = new(messageID(page.Headers[len(page.Headers)-1].Position))
	}
	writeJSON(w, http.StatusOK, list)
	return nil
}

// readMessage returns one Message, with the OTP and links that a Poll without an OTP
// pattern or link filters would find in it.
func (a *API) readMessage(w http.ResponseWriter, r *http.Request, m store.Mailbox) error {
	query, err := readQuery(r, "folder")
	if err != nil {
		return err
	}
	folder, err := queryFolder(query)
	if err != nil {
		return err
	}
	activityOf(r).setFilter("folder", folder)
	position, ok := parseMessageID(r.PathValue("id"))
	if !ok {
		return errMessageNotFound
	}

	found, err := a.reader.Message(r.Context(), m.ID, folder, position)
	if errors.Is(err, provider.ErrPositionInvalid) {
		return errMessageNotFound
	}
	if err != nil {
		return mailboxError(err)
	}
	content := messageContent(found)
	writeJSON(w, http.StatusOK, struct {
		Message      openedMessage  `json:"message"`
		TextFromHTML *string        `json:"textFromHtml"`
		OTP          otpResponse    `json:"otp"`
		Links        []linkResponse `json:"links"`
	}{
		openedMessage{messageID(found.Position), newMessageResponse(found)},
		content.TextFromHTML(),
		newOTPResponse(extraction.FindOTP(content, nil)),
		newLinkResponses(extraction.FindLinks(content, extraction.LinkFilter{})),
	})
	return nil
}

// queryFolder reads the name in "folder", which is the Inbox when it isn't in query.
func queryFolder(query url.Values) (string, error) {
	folder := query.Get("folder")
	if folder == "" {
		return provider.Inbox, nil
	}
	if !validFolder(folder) {
		return "", errInvalidFolder
	}
	return folder, nil
}

// queryCursor reads the position in "cursor", or nil when it isn't in query. It is the id
// of the last Message on the page before.
func queryCursor(query url.Values) (*provider.Position, error) {
	cursor := query.Get("cursor")
	if cursor == "" {
		return nil, nil
	}
	position, ok := parseMessageID(cursor)
	if !ok {
		return nil, errInvalidCursor
	}
	return &position, nil
}

// messageID returns the id of the Message at position. It is only valid in its folder,
// and callers must not look into it.
func messageID(position provider.Position) string {
	return fmt.Sprintf("%d-%d", position.Validity, position.Number)
}

// parseMessageID returns the position in an id, and whether id is one that messageID could
// have made for a Message.
func parseMessageID(id string) (provider.Position, bool) {
	validity, number, _ := strings.Cut(id, "-")
	v, err := strconv.ParseUint(validity, 10, 32)
	if err != nil {
		return provider.Position{}, false
	}
	n, err := strconv.ParseUint(number, 10, 32)
	if err != nil {
		return provider.Position{}, false
	}
	position := provider.Position{Validity: uint32(v), Number: uint32(n)}
	// No Message has the number 0, which means the newest one to a mail server.
	return position, position.Number != 0 && messageID(position) == id
}
