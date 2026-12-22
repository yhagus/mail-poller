package imap

import (
	"context"
	"slices"

	goimap "github.com/emersion/go-imap/v2"

	"github.com/yhagus/mail-poller/internal/provider"
)

// maxProbes is how many Messages countBefore looks at in one round trip. Two rounds are
// enough for a folder with 10,000 Messages, and three for one with a million.
const maxProbes = 100

// Page implements provider.Session.
//
// It goes by sequence numbers, which count the Messages in the folder from 1, the oldest,
// without gaps. The UIDs in positions have gaps of any size, so a range of those can hold
// no Message at all or far too many. While a folder is open, the server may only renumber
// its Messages during commands that this doesn't use, of which UID FETCH is one.
func (s *session) Page(ctx context.Context, folder string, before *provider.Position, limit int) (provider.Page, error) {
	opened, err := s.open(ctx, folder)
	if err != nil {
		return provider.Page{}, err
	}
	left := opened.NumMessages // The Messages 1 to left are still to be read.
	if before != nil {
		if before.Validity != opened.UIDValidity {
			return provider.Page{}, provider.ErrPositionInvalid
		}
		if left, err = s.countBefore(ctx, left, goimap.UID(before.Number)); err != nil {
			return provider.Page{}, err
		}
	}

	var page provider.Page
	// One round is enough, unless Messages have been removed since the folder was opened.
	for left > 0 && len(page.Headers) < limit {
		size := min(left, uint32(limit-len(page.Headers)))
		var newest goimap.SeqSet
		newest.AddRange(left-size+1, left)
		headers, err := s.headers(ctx, newest, opened.UIDValidity)
		if err != nil {
			return provider.Page{}, err
		}
		slices.Reverse(headers)
		page.Headers = append(page.Headers, headers...)
		left -= size
	}
	page.HasOlder = left > 0
	return page, nil
}

// countBefore returns how many of the total Messages in the open folder have a UID below
// uid. Those are the Messages with the sequence numbers up to that count, because both
// numbers go up in the order of arrival.
//
// It searches by asking for the UIDs of a few Messages at a time. The server could name
// all UIDs in a range at once, but there can be tens of thousands.
func (s *session) countBefore(ctx context.Context, total uint32, uid goimap.UID) (uint32, error) {
	below, notBelow := uint32(0), total+1 // Sequence numbers. Neither has to exist.
	for below+1 < notBelow {
		var probes goimap.SeqSet
		step := (notBelow-below)/(maxProbes+1) + 1
		for number := below; notBelow-number > step; {
			number += step
			probes.AddNum(number)
		}
		found, err := s.uids(ctx, probes)
		if err != nil {
			return 0, err
		}
		for number, probed := range found {
			if probed < uid {
				below = max(below, number)
			} else {
				notBelow = min(notBelow, number)
			}
		}
	}
	return below, nil
}

// uids returns the UIDs of messages in the open folder by sequence number. There is at
// least one: a Message that is gone is left out, but when all are gone, that is an error.
func (s *session) uids(ctx context.Context, messages goimap.SeqSet) (map[uint32]goimap.UID, error) {
	return within(ctx, s.link, readTimeout, func() (map[uint32]goimap.UID, error) {
		found, err := s.client.Fetch(messages, &goimap.FetchOptions{UID: true}).Collect()
		if err != nil || len(found) == 0 {
			return nil, provider.ErrUnreachable
		}
		uids := make(map[uint32]goimap.UID, len(found))
		for _, message := range found {
			if message.UID == 0 {
				return nil, provider.ErrUnreachable // See readMessage for how this happens.
			}
			uids[message.SeqNum] = message.UID
		}
		return uids, nil
	})
}
