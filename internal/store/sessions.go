package store

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"time"
)

// CreateSession saves a session under the hash of its identifier, in whole
// seconds, and deletes the sessions that have expired by now.
func (s *Store) CreateSession(ctx context.Context, idHash []byte, expiresAt, now time.Time) error {
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return fmt.Errorf("create session: %v", err)
	}
	defer tx.Rollback() // A no-op after Commit.

	if _, err := tx.ExecContext(ctx, "DELETE FROM sessions WHERE expires_at <= ?", now.Unix()); err != nil {
		return fmt.Errorf("delete expired sessions: %v", err)
	}
	if _, err := tx.ExecContext(ctx, "INSERT INTO sessions (id_hash, expires_at) VALUES (?, ?)", idHash, expiresAt.Unix()); err != nil {
		return fmt.Errorf("create session: %v", err)
	}
	if err := tx.Commit(); err != nil {
		return fmt.Errorf("create session: %v", err)
	}
	return nil
}

// SessionExpiry returns when a session ends, or ErrNotFound when there is no such
// session or it has expired by now.
func (s *Store) SessionExpiry(ctx context.Context, idHash []byte, now time.Time) (time.Time, error) {
	var expiresAt int64
	err := s.db.QueryRowContext(ctx,
		"SELECT expires_at FROM sessions WHERE id_hash = ? AND expires_at > ?", idHash, now.Unix(),
	).Scan(&expiresAt)
	if errors.Is(err, sql.ErrNoRows) {
		return time.Time{}, ErrNotFound
	}
	if err != nil {
		return time.Time{}, fmt.Errorf("find session: %v", err)
	}
	return time.Unix(expiresAt, 0).UTC(), nil
}

// DeleteSession ends a session. Deleting one that is already gone is not an error.
func (s *Store) DeleteSession(ctx context.Context, idHash []byte) error {
	if _, err := s.db.ExecContext(ctx, "DELETE FROM sessions WHERE id_hash = ?", idHash); err != nil {
		return fmt.Errorf("delete session: %v", err)
	}
	return nil
}
