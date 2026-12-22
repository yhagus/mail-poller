// Package store keeps the service's data in one SQLite file.
package store

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"time"

	_ "modernc.org/sqlite" // Registers the "sqlite" driver, which needs no cgo.
)

// ErrNotFound means that no current record matches.
var ErrNotFound = errors.New("not found")

// Store reads and writes the service's data. It is safe for concurrent use.
//
// Its errors carry the SQL driver's message but don't wrap its errors, so callers
// can only match the errors this package exports.
type Store struct {
	db *sql.DB
}

// Open opens the data file at path, creates it when missing and brings its
// schema up to date. The caller must Close the store.
func Open(ctx context.Context, path string) (*Store, error) {
	if err := ensureFile(path); err != nil {
		return nil, fmt.Errorf("open data file: %w", err)
	}
	dsn, err := dataSource(path)
	if err != nil {
		return nil, fmt.Errorf("open data file: %w", err)
	}
	db, err := sql.Open("sqlite", dsn)
	if err != nil {
		return nil, fmt.Errorf("open data file %s: %v", path, err)
	}
	// SQLite allows one writer at a time. Sharing one connection makes callers queue
	// in order, where separate ones would retry until the busy timeout and then fail.
	// While a transaction is open, use only that transaction: s.db would wait for it.
	db.SetMaxOpenConns(1)
	s := &Store{db: db}
	if err := migrate(ctx, db); err != nil {
		return nil, errors.Join(fmt.Errorf("migrate data file %s: %v", path, err), s.Close())
	}
	return s, nil
}

// Timestamp returns t as the store keeps it: in UTC, and in whole milliseconds.
func Timestamp(t time.Time) time.Time {
	return t.UTC().Truncate(time.Millisecond)
}

// Close releases the data file.
func (s *Store) Close() error {
	if err := s.db.Close(); err != nil {
		return fmt.Errorf("close data file: %v", err)
	}
	return nil
}

// ensureFile creates the data file when missing. SQLite would create it
// readable by every user on the machine.
func ensureFile(path string) error {
	file, err := os.OpenFile(path, os.O_RDWR|os.O_CREATE, 0o600)
	if err != nil {
		return err
	}
	return file.Close()
}

// dataSource returns the driver's name for the file at path. The path goes in as
// a URI, so a "?" in it isn't read as the start of the options.
//
// The journal mode stays at SQLite's default. WAL would keep recent changes in a
// second file while the service runs, and operators expect one file to back up.
func dataSource(path string) (string, error) {
	absolute, err := filepath.Abs(path)
	if err != nil {
		return "", err
	}
	uriPath := filepath.ToSlash(absolute)
	if !strings.HasPrefix(uriPath, "/") { // A Windows drive letter.
		uriPath = "/" + uriPath
	}
	options := url.Values{
		"_busy_timeout": {"5000"}, // milliseconds
		"_foreign_keys": {"on"},
		"_txlock":       {"immediate"},
	}
	uri := url.URL{Scheme: "file", Path: uriPath, RawQuery: options.Encode()}
	return uri.String(), nil
}
