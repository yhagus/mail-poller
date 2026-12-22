package store

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"slices"
	"time"
)

var (
	// ErrUnknownMailbox means that a Client was given a Mailbox that doesn't exist.
	ErrUnknownMailbox = errors.New("unknown Mailbox")
	// ErrClientRevoked means that a Client can't change, because it is revoked.
	ErrClientRevoked = errors.New("the Client is revoked")
)

// ClientID is a client ID, which a Client signs its requests with.
type ClientID string

// Client is a registered Client.
type Client struct {
	// ID is chosen by the caller of CreateClient and never changes.
	ID         ClientID
	Name       string
	SecretHash []byte
	// Mailboxes holds the names of the Mailboxes that the Client can use, sorted and
	// without duplicates.
	Mailboxes  []string
	LastUsedAt time.Time // Zero when the Client was never used.
	RevokedAt  time.Time // Zero when the Client isn't revoked.
	CreatedAt  time.Time
	UpdatedAt  time.Time
}

const selectClients = `
	SELECT id, name, secret_hash, last_used_at, revoked_at, created_at, updated_at,
		(SELECT json_group_array(mailboxes.name ORDER BY mailboxes.name)
			FROM client_mailboxes JOIN mailboxes ON mailboxes.id = client_mailboxes.mailbox_id
			WHERE client_mailboxes.client_id = clients.id)
	FROM clients `

// CreateClient saves c, which was never used nor revoked, or returns
// ErrUnknownMailbox. Times are kept in milliseconds.
func (s *Store) CreateClient(ctx context.Context, c Client) error {
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return fmt.Errorf("create Client: %v", err)
	}
	defer tx.Rollback() // A no-op after Commit.

	_, err = tx.ExecContext(ctx, "INSERT INTO clients (id, name, secret_hash, created_at, updated_at) VALUES (?, ?, ?, ?, ?)",
		c.ID, c.Name, c.SecretHash, c.CreatedAt.UnixMilli(), c.UpdatedAt.UnixMilli())
	if err != nil {
		return fmt.Errorf("create Client: %v", err)
	}
	if err := addClientMailboxes(ctx, tx, c); err != nil {
		return err
	}
	if err := tx.Commit(); err != nil {
		return fmt.Errorf("create Client: %v", err)
	}
	return nil
}

// Clients returns every Client, sorted by name.
func (s *Store) Clients(ctx context.Context) ([]Client, error) {
	rows, err := s.db.QueryContext(ctx, selectClients+"ORDER BY name, id")
	if err != nil {
		return nil, fmt.Errorf("list Clients: %v", err)
	}
	defer rows.Close()

	var clients []Client
	for rows.Next() {
		c, err := scanClient(rows)
		if err != nil {
			return nil, fmt.Errorf("list Clients: %v", err)
		}
		clients = append(clients, c)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("list Clients: %v", err)
	}
	return clients, nil
}

// Client returns the Client with this client ID, or ErrNotFound.
func (s *Store) Client(ctx context.Context, id ClientID) (Client, error) {
	return findClient(ctx, s.db, id)
}

// ClientCanUse reports whether the Mailbox with the ID mailboxID is one of those that
// the Client can use.
func (s *Store) ClientCanUse(ctx context.Context, clientID ClientID, mailboxID MailboxID) (bool, error) {
	var usable bool
	err := s.db.QueryRowContext(ctx,
		"SELECT EXISTS (SELECT 1 FROM client_mailboxes WHERE client_id = ? AND mailbox_id = ?)", clientID, mailboxID,
	).Scan(&usable)
	if err != nil {
		return false, fmt.Errorf("find Mailbox of Client: %v", err)
	}
	return usable, nil
}

// UpdateClient applies change to the name, secret hash, Mailboxes and update time of
// the Client with this client ID, and returns the result. It returns ErrNotFound,
// ErrClientRevoked or ErrUnknownMailbox without saving anything. change runs inside
// the transaction, so it must not wait for anything or use the store.
func (s *Store) UpdateClient(ctx context.Context, id ClientID, change func(*Client)) (Client, error) {
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return Client{}, fmt.Errorf("update Client: %v", err)
	}
	defer tx.Rollback() // A no-op after Commit.

	c, err := findClient(ctx, tx, id)
	if err != nil {
		return Client{}, err
	}
	if !c.RevokedAt.IsZero() {
		return Client{}, ErrClientRevoked
	}
	mailboxesBefore := slices.Clone(c.Mailboxes)
	change(&c)

	_, err = tx.ExecContext(ctx, "UPDATE clients SET name = ?, secret_hash = ?, updated_at = ? WHERE id = ?",
		c.Name, c.SecretHash, c.UpdatedAt.UnixMilli(), id)
	if err != nil {
		return Client{}, fmt.Errorf("update Client: %v", err)
	}
	if !slices.Equal(c.Mailboxes, mailboxesBefore) {
		if _, err := tx.ExecContext(ctx, "DELETE FROM client_mailboxes WHERE client_id = ?", id); err != nil {
			return Client{}, fmt.Errorf("update Client: %v", err)
		}
		if err := addClientMailboxes(ctx, tx, c); err != nil {
			return Client{}, err
		}
	}
	if err := tx.Commit(); err != nil {
		return Client{}, fmt.Errorf("update Client: %v", err)
	}
	return c, nil
}

// RevokeClient revokes the Client with this client ID and returns the result, or
// ErrNotFound. It changes nothing when the Client is already revoked.
func (s *Store) RevokeClient(ctx context.Context, id ClientID, now time.Time) (Client, error) {
	_, err := s.db.ExecContext(ctx, "UPDATE clients SET revoked_at = @now, updated_at = @now WHERE id = @id AND revoked_at IS NULL",
		sql.Named("now", now.UnixMilli()), sql.Named("id", id))
	if err != nil {
		return Client{}, fmt.Errorf("revoke Client: %v", err)
	}
	return s.Client(ctx, id)
}

// SetClientLastUsed saves when a Client was last used. It never moves that time back.
func (s *Store) SetClientLastUsed(ctx context.Context, id ClientID, usedAt time.Time) error {
	_, err := s.db.ExecContext(ctx,
		"UPDATE clients SET last_used_at = @at WHERE id = @id AND (last_used_at IS NULL OR last_used_at < @at)",
		sql.Named("at", usedAt.UnixMilli()), sql.Named("id", id))
	if err != nil {
		return fmt.Errorf("save when Client was last used: %v", err)
	}
	return nil
}

// addClientMailboxes links c to the Mailboxes it names, or returns ErrUnknownMailbox.
func addClientMailboxes(ctx context.Context, tx *sql.Tx, c Client) error {
	for _, name := range c.Mailboxes {
		result, err := tx.ExecContext(ctx,
			"INSERT INTO client_mailboxes (client_id, mailbox_id) SELECT ?, id FROM mailboxes WHERE name = ?", c.ID, name)
		if err != nil {
			return fmt.Errorf("add Mailbox to Client: %v", err)
		}
		added, err := result.RowsAffected()
		if err != nil {
			return fmt.Errorf("add Mailbox to Client: %v", err)
		}
		if added == 0 {
			return ErrUnknownMailbox
		}
	}
	return nil
}

// findClient reads from the database, or from the transaction that is open.
func findClient(ctx context.Context, from interface {
	QueryRowContext(context.Context, string, ...any) *sql.Row
}, id ClientID) (Client, error) {
	c, err := scanClient(from.QueryRowContext(ctx, selectClients+"WHERE id = ?", id))
	if errors.Is(err, sql.ErrNoRows) {
		return Client{}, ErrNotFound
	}
	if err != nil {
		return Client{}, fmt.Errorf("find Client: %v", err)
	}
	return c, nil
}

// scanClient reads a row of selectClients.
func scanClient(row interface{ Scan(...any) error }) (Client, error) {
	var c Client
	var lastUsedAt, revokedAt sql.NullInt64
	var createdAt, updatedAt int64
	var mailboxes []byte
	err := row.Scan(&c.ID, &c.Name, &c.SecretHash, &lastUsedAt, &revokedAt, &createdAt, &updatedAt, &mailboxes)
	if err != nil {
		return Client{}, err
	}
	if err := json.Unmarshal(mailboxes, &c.Mailboxes); err != nil {
		return Client{}, fmt.Errorf("decode Mailbox names: %w", err)
	}
	if lastUsedAt.Valid {
		c.LastUsedAt = time.UnixMilli(lastUsedAt.Int64).UTC()
	}
	if revokedAt.Valid {
		c.RevokedAt = time.UnixMilli(revokedAt.Int64).UTC()
	}
	c.CreatedAt = time.UnixMilli(createdAt).UTC()
	c.UpdatedAt = time.UnixMilli(updatedAt).UTC()
	return c, nil
}
