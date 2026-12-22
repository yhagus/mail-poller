package imap

import (
	"cmp"
	"context"
	"io"
	"slices"

	goimap "github.com/emersion/go-imap/v2"
	"github.com/emersion/go-imap/v2/imapclient"

	"github.com/yhagus/mail-poller/internal/provider"
)

// How much of one Message is read into memory. The rest is left out: text that far
// behind comes after a large attachment.
const (
	maxHeaderBytes  = 1 << 20
	maxMessageBytes = 5 << 20
)

// session implements provider.Session.
type session struct {
	link
}

// open opens folder read-only. What it returns always has UIDValidity and UIDNext.
func (s *session) open(ctx context.Context, folder string) (*goimap.SelectData, error) {
	return within(ctx, s.link, openTimeout, func() (*goimap.SelectData, error) {
		opened, err := s.client.Select(folder, &goimap.SelectOptions{ReadOnly: true}).Wait()
		if refused(err) {
			return nil, provider.ErrFolderNotFound
		}
		// Servers from before 2003 can leave the numbers out, and then there are no positions.
		if err != nil || opened.UIDValidity == 0 || opened.UIDNext == 0 {
			return nil, provider.ErrUnreachable
		}
		return opened, nil
	})
}

// Position implements provider.Session.
//
// The position comes from UIDNEXT, the number that the server gives to the next Message.
// Unlike the number of the newest Message, it is there in an empty folder too, and stays
// right when the newest Message is deleted.
func (s *session) Position(ctx context.Context, folder string) (provider.Position, error) {
	opened, err := s.open(ctx, folder)
	if err != nil {
		return provider.Position{}, err
	}
	return provider.Position{Validity: opened.UIDValidity, Number: uint32(opened.UIDNext) - 1}, nil
}

// HeadersAfter implements provider.Session.
func (s *session) HeadersAfter(ctx context.Context, folder string, position provider.Position) ([]provider.Header, error) {
	newest, err := s.Position(ctx, folder)
	if err != nil {
		return nil, err
	}
	if newest.Validity != position.Validity {
		return nil, provider.ErrPositionInvalid
	}
	if newest.Number <= position.Number {
		return nil, nil
	}

	// The range ends in a number, because one that ends in "*" always includes the newest
	// Message, also when that is older than the start of the range.
	var numbers goimap.UIDSet
	numbers.AddRange(goimap.UID(position.Number+1), goimap.UID(newest.Number))
	return s.headers(ctx, numbers, position.Validity)
}

// headers returns the headers of messages in the open folder, oldest first. A Message that
// is gone is left out.
func (s *session) headers(ctx context.Context, messages goimap.NumSet, validity uint32) ([]provider.Header, error) {
	section := &goimap.FetchItemBodySection{
		Specifier:    goimap.PartSpecifierHeader,
		HeaderFields: headerFields,
		Peek:         true,
	}
	headers, err := fetch(ctx, s.link, messages, section, maxHeaderBytes, func(raw rawMessage) provider.Header {
		return raw.header(validity)
	})
	if err != nil {
		return nil, err
	}
	slices.SortFunc(headers, func(a, b provider.Header) int {
		return cmp.Compare(a.Position.Number, b.Position.Number)
	})
	return headers, nil
}

// Message implements provider.Session.
func (s *session) Message(ctx context.Context, folder string, position provider.Position) (provider.Message, error) {
	newest, err := s.Position(ctx, folder)
	if err != nil {
		return provider.Message{}, err
	}
	if newest.Validity != position.Validity {
		return provider.Message{}, provider.ErrPositionInvalid
	}
	section := &goimap.FetchItemBodySection{
		Partial: &goimap.SectionPartial{Size: maxMessageBytes},
		Peek:    true,
	}
	message := goimap.UIDSetNum(goimap.UID(position.Number))
	found, err := fetch(ctx, s.link, message, section, maxMessageBytes, func(raw rawMessage) provider.Message {
		return raw.message(position.Validity)
	})
	if err != nil {
		return provider.Message{}, err
	}
	if len(found) == 0 {
		return provider.Message{}, provider.ErrMessageNotFound
	}
	return found[0], nil
}

// fetch reads section of messages in the open folder, up to maxBytes of each, and returns
// what decode makes of them. A Message that is gone is left out. section must have Peek
// set: without it, reading marks the Message as seen.
func fetch[T any](ctx context.Context, l link, messages goimap.NumSet, section *goimap.FetchItemBodySection, maxBytes int64, decode func(rawMessage) T) ([]T, error) {
	return within(ctx, l, readTimeout, func() ([]T, error) {
		command := l.client.Fetch(messages, &goimap.FetchOptions{
			UID:          true,
			InternalDate: true,
			BodySection:  []*goimap.FetchItemBodySection{section},
		})
		defer command.Close()

		var decoded []T
		for data := command.Next(); data != nil; data = command.Next() {
			raw, complete := readMessage(data, maxBytes)
			if !complete {
				return nil, provider.ErrUnreachable
			}
			decoded = append(decoded, decode(raw))
		}
		if err := command.Close(); err != nil {
			return nil, provider.ErrUnreachable
		}
		return decoded, nil
	})
}

// readMessage reads one Message of a FETCH response, and reports whether everything that
// was asked for is there. It isn't when another client changes the Message's flags just
// then: go-imap takes that news for the answer, and drops the real one.
func readMessage(data *imapclient.FetchMessageData, maxBytes int64) (raw rawMessage, complete bool) {
	for item := data.Next(); item != nil; item = data.Next() {
		switch item := item.(type) {
		case imapclient.FetchItemDataUID:
			raw.number = uint32(item.UID)
		case imapclient.FetchItemDataInternalDate:
			raw.receivedAt = item.Time
		case imapclient.FetchItemDataBodySection:
			complete = true
			if item.Literal == nil {
				continue // The section is empty.
			}
			content, err := io.ReadAll(io.LimitReader(item.Literal, maxBytes))
			if err != nil {
				return rawMessage{}, false
			}
			raw.content = content
		}
	}
	return raw, complete && raw.number != 0 && !raw.receivedAt.IsZero()
}

// Close implements provider.Session. The client's error is dropped: there is nothing
// left to do about it, and it can hold the server's words.
func (s *session) Close() {
	_ = s.client.Close()
}
