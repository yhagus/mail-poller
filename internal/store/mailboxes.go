package store

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"time"

	"github.com/yhagus/mail-poller/internal/provider"
)

// ErrNameTaken means that another record already has the name.
var ErrNameTaken = errors.New("name is taken")

// LoginStatus is how the last login to a Mailbox ended.
type LoginStatus string

const (
	// LoginUnknown means that no login with the current settings has ended yet.
	LoginUnknown LoginStatus = "unknown"
	LoginOK      LoginStatus = "ok"
	// LoginRejected means that the mail server refused the saved credentials.
	LoginRejected LoginStatus = "rejected"
)

// MailboxID identifies a Mailbox. It stays the same when the Mailbox is renamed.
type MailboxID string

// Mailbox is a registered Mailbox.
type Mailbox struct {
	// ID is chosen by the caller of CreateMailbox and never changes.
	ID       MailboxID
	Name     string
	Provider string
	Host     string
	Port     int
	TLSMode  provider.TLSMode
	Username string
	// EncryptedPassword is kept as it is. The store can't read it.
	EncryptedPassword []byte
	// SettingsVersion goes up when anything that a login uses changes.
	SettingsVersion int64
	LoginStatus     LoginStatus
	CreatedAt       time.Time
	UpdatedAt       time.Time
}

const selectMailboxes = `
	SELECT id, name, provider, host, port, tls_mode, username, encrypted_password,
		settings_version, login_status, created_at, updated_at
	FROM mailboxes `

// CreateMailbox saves m, or returns ErrNameTaken. Times are kept in milliseconds.
func (s *Store) CreateMailbox(ctx context.Context, m Mailbox) error {
	result, err := s.db.ExecContext(ctx, `
		INSERT INTO mailboxes (id, name, provider, host, port, tls_mode, username, encrypted_password,
			settings_version, login_status, created_at, updated_at)
		VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)
		ON CONFLICT (name) DO NOTHING`,
		m.ID, m.Name, m.Provider, m.Host, m.Port, m.TLSMode, m.Username, m.EncryptedPassword,
		m.SettingsVersion, m.LoginStatus, m.CreatedAt.UnixMilli(), m.UpdatedAt.UnixMilli())
	if err != nil {
		return fmt.Errorf("create Mailbox: %v", err)
	}
	created, err := result.RowsAffected()
	if err != nil {
		return fmt.Errorf("create Mailbox: %v", err)
	}
	if created == 0 {
		return ErrNameTaken
	}
	return nil
}

// Mailboxes returns every Mailbox, sorted by name.
func (s *Store) Mailboxes(ctx context.Context) ([]Mailbox, error) {
	rows, err := s.db.QueryContext(ctx, selectMailboxes+"ORDER BY name")
	if err != nil {
		return nil, fmt.Errorf("list Mailboxes: %v", err)
	}
	defer rows.Close()

	var mailboxes []Mailbox
	for rows.Next() {
		m, err := scanMailbox(rows)
		if err != nil {
			return nil, fmt.Errorf("list Mailboxes: %v", err)
		}
		mailboxes = append(mailboxes, m)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("list Mailboxes: %v", err)
	}
	return mailboxes, nil
}

// Mailbox returns the Mailbox with this ID, or ErrNotFound.
func (s *Store) Mailbox(ctx context.Context, id MailboxID) (Mailbox, error) {
	return findMailbox(s.db.QueryRowContext(ctx, selectMailboxes+"WHERE id = ?", id))
}

// MailboxByName returns the Mailbox with exactly this name, or ErrNotFound.
func (s *Store) MailboxByName(ctx context.Context, name string) (Mailbox, error) {
	return findMailbox(s.db.QueryRowContext(ctx, selectMailboxes+"WHERE name = ?", name))
}

// UpdateMailbox applies change to the Mailbox with this ID and returns the result. It
// returns ErrNotFound or ErrNameTaken without saving anything. change runs inside the
// transaction, so it must not wait for anything or use the store.
func (s *Store) UpdateMailbox(ctx context.Context, id MailboxID, change func(*Mailbox)) (Mailbox, error) {
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return Mailbox{}, fmt.Errorf("update Mailbox: %v", err)
	}
	defer tx.Rollback() // A no-op after Commit.

	m, err := findMailbox(tx.QueryRowContext(ctx, selectMailboxes+"WHERE id = ?", id))
	if err != nil {
		return Mailbox{}, err
	}
	change(&m)

	var nameTaken bool
	err = tx.QueryRowContext(ctx, "SELECT EXISTS (SELECT 1 FROM mailboxes WHERE name = ? AND id <> ?)", m.Name, id).Scan(&nameTaken)
	if err != nil {
		return Mailbox{}, fmt.Errorf("update Mailbox: %v", err)
	}
	if nameTaken {
		return Mailbox{}, ErrNameTaken
	}
	_, err = tx.ExecContext(ctx, `
		UPDATE mailboxes
		SET name = ?, provider = ?, host = ?, port = ?, tls_mode = ?, username = ?, encrypted_password = ?,
			settings_version = ?, login_status = ?, updated_at = ?
		WHERE id = ?`,
		m.Name, m.Provider, m.Host, m.Port, m.TLSMode, m.Username, m.EncryptedPassword,
		m.SettingsVersion, m.LoginStatus, m.UpdatedAt.UnixMilli(), id)
	if err != nil {
		return Mailbox{}, fmt.Errorf("update Mailbox: %v", err)
	}
	if err := tx.Commit(); err != nil {
		return Mailbox{}, fmt.Errorf("update Mailbox: %v", err)
	}
	return m, nil
}

// SetLoginStatus saves how a login ended. It does nothing when the Mailbox is gone or
// its settings are no longer the version that the login used.
func (s *Store) SetLoginStatus(ctx context.Context, id MailboxID, settingsVersion int64, status LoginStatus) error {
	_, err := s.db.ExecContext(ctx,
		"UPDATE mailboxes SET login_status = ? WHERE id = ? AND settings_version = ?", status, id, settingsVersion)
	if err != nil {
		return fmt.Errorf("save login status: %v", err)
	}
	return nil
}

// DeleteMailbox deletes a Mailbox with its encrypted password. Deleting one that is
// already gone is not an error.
func (s *Store) DeleteMailbox(ctx context.Context, id MailboxID) error {
	if _, err := s.db.ExecContext(ctx, "DELETE FROM mailboxes WHERE id = ?", id); err != nil {
		return fmt.Errorf("delete Mailbox: %v", err)
	}
	return nil
}

func findMailbox(row *sql.Row) (Mailbox, error) {
	m, err := scanMailbox(row)
	if errors.Is(err, sql.ErrNoRows) {
		return Mailbox{}, ErrNotFound
	}
	if err != nil {
		return Mailbox{}, fmt.Errorf("find Mailbox: %v", err)
	}
	return m, nil
}

// scanMailbox reads a row of selectMailboxes.
func scanMailbox(row interface{ Scan(...any) error }) (Mailbox, error) {
	var m Mailbox
	var createdAt, updatedAt int64
	err := row.Scan(&m.ID, &m.Name, &m.Provider, &m.Host, &m.Port, &m.TLSMode, &m.Username, &m.EncryptedPassword,
		&m.SettingsVersion, &m.LoginStatus, &createdAt, &updatedAt)
	if err != nil {
		return Mailbox{}, err
	}
	m.CreatedAt = time.UnixMilli(createdAt).UTC()
	m.UpdatedAt = time.UnixMilli(updatedAt).UTC()
	return m, nil
}
