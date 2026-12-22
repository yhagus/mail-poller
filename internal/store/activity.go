package store

import (
	"context"
	"database/sql"
	"encoding/json"
	"fmt"
	"math"
	"time"
)

// ActivityEntry is one entry of the Activity log. A text field that doesn't apply
// is empty.
type ActivityEntry struct {
	ID int64
	// EndedAt is when the action ended, in whole milliseconds.
	EndedAt  time.Time
	Duration time.Duration
	Actor    string
	// ClientID and ClientName are the Client that acted, or that the administrator
	// acted on.
	ClientID   ClientID
	ClientName string
	Action     string
	Mailbox    string
	// Filters holds the filters used by name. It is nil when there are none.
	Filters       map[string]any
	Outcome       string
	SourceAddress string
}

// AddActivity saves entry under a new ID.
func (s *Store) AddActivity(ctx context.Context, entry ActivityEntry) error {
	var filters []byte
	if len(entry.Filters) > 0 {
		var err error
		if filters, err = json.Marshal(entry.Filters); err != nil {
			return fmt.Errorf("add activity: encode filters: %w", err)
		}
	}
	_, err := s.db.ExecContext(ctx, `
		INSERT INTO activity (ended_at, duration_ms, actor, client_id, client_name, action, mailbox, filters, outcome, source_address)
		VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?)`,
		entry.EndedAt.UnixMilli(), entry.Duration.Milliseconds(), entry.Actor, entry.ClientID, entry.ClientName,
		entry.Action, entry.Mailbox, string(filters), entry.Outcome, entry.SourceAddress)
	if err != nil {
		return fmt.Errorf("add activity: %v", err)
	}
	return nil
}

// ActivityFilter selects entries of the Activity log. An empty field selects all,
// except for Limit.
type ActivityFilter struct {
	Client  string // A client ID, or the exact name of a Client.
	Mailbox string
	Action  string
	Outcome string
	From    time.Time // Included.
	To      time.Time // Excluded.
	After   int64     // The ID of the entry that the selected ones follow in the list.
	Limit   int       // How many entries to return at most.
}

// Activity returns the entries that match every field of filter, newest first.
//
// When the entry filter.After has expired and is gone, so is everything that
// followed it, and the result is empty.
func (s *Store) Activity(ctx context.Context, filter ActivityFilter) ([]ActivityEntry, error) {
	to := int64(math.MaxInt64)
	if !filter.To.IsZero() {
		to = filter.To.UnixMilli()
	}
	rows, err := s.db.QueryContext(ctx, `
		SELECT id, ended_at, duration_ms, actor, client_id, client_name, action, mailbox, filters, outcome, source_address
		FROM activity
		WHERE ended_at >= @from AND ended_at < @to
			AND @client IN ('', client_id, client_name)
			AND @mailbox IN ('', mailbox)
			AND @action IN ('', action)
			AND @outcome IN ('', outcome)
			AND (@after = 0 OR (ended_at, id) < (SELECT ended_at, id FROM activity WHERE id = @after))
		ORDER BY ended_at DESC, id DESC
		LIMIT @limit`,
		sql.Named("from", filter.From.UnixMilli()), sql.Named("to", to), sql.Named("client", filter.Client),
		sql.Named("mailbox", filter.Mailbox), sql.Named("action", filter.Action), sql.Named("outcome", filter.Outcome),
		sql.Named("after", filter.After), sql.Named("limit", filter.Limit))
	if err != nil {
		return nil, fmt.Errorf("list activity: %v", err)
	}
	defer rows.Close()

	var entries []ActivityEntry
	for rows.Next() {
		var entry ActivityEntry
		var endedAt, duration int64
		var filters string
		err := rows.Scan(&entry.ID, &endedAt, &duration, &entry.Actor, &entry.ClientID, &entry.ClientName,
			&entry.Action, &entry.Mailbox, &filters, &entry.Outcome, &entry.SourceAddress)
		if err != nil {
			return nil, fmt.Errorf("list activity: %v", err)
		}
		entry.EndedAt = time.UnixMilli(endedAt).UTC()
		entry.Duration = time.Duration(duration) * time.Millisecond
		if filters != "" {
			if err := json.Unmarshal([]byte(filters), &entry.Filters); err != nil {
				return nil, fmt.Errorf("list activity: decode filters of entry %d: %w", entry.ID, err)
			}
		}
		entries = append(entries, entry)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("list activity: %v", err)
	}
	return entries, nil
}

// DeleteActivityBefore deletes the entries of actions that ended before cutoff.
func (s *Store) DeleteActivityBefore(ctx context.Context, cutoff time.Time) error {
	if _, err := s.db.ExecContext(ctx, "DELETE FROM activity WHERE ended_at < ?", cutoff.UnixMilli()); err != nil {
		return fmt.Errorf("delete activity: %v", err)
	}
	return nil
}
