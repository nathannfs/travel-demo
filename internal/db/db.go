// Package db creates the small SQLite files the demo works on and names their errors.
package db

import (
	"context"
	"database/sql"
	_ "embed"
	"errors"
	"fmt"
	"net/url"
	"strings"
	"time"

	_ "modernc.org/sqlite" // "sqlite" driver, no cgo
)

// Errors every repository answers with.
var (
	ErrNotFound  = errors.New("not found")
	ErrDuplicate = errors.New("duplicate")
	ErrInUse     = errors.New("in use")
	ErrFull      = errors.New("limit reached")
)

//go:embed schema.sql
var schema string

// Create makes a new database file with the schema. The data is disposable by design,
// so nothing waits for the disk: a crash loses the file, and that is fine here.
// A file never grows past 512 pages (2 MiB).
func Create(ctx context.Context, path string) (*sql.DB, error) {
	q := url.Values{}
	for _, p := range []string{"foreign_keys(1)", "journal_mode(MEMORY)", "synchronous(OFF)", "busy_timeout(5000)", "cache_size(-512)", "max_page_count(512)"} {
		q.Add("_pragma", p)
	}
	d, err := sql.Open("sqlite", "file:"+path+"?"+q.Encode())
	if err != nil {
		return nil, fmt.Errorf("open database: %w", err)
	}
	d.SetMaxOpenConns(1)              // one visitor, one writer
	d.SetConnMaxIdleTime(time.Minute) // an idle visitor holds no memory, only the file
	if _, err := d.ExecContext(ctx, schema); err != nil {
		d.Close()
		return nil, fmt.Errorf("create schema: %w", err)
	}
	return d, nil
}

// Translate turns what SQLite refused into one of the errors above.
func Translate(err error) error {
	switch {
	case err == nil:
		return nil
	case errors.Is(err, sql.ErrNoRows):
		return ErrNotFound
	case strings.Contains(err.Error(), "UNIQUE constraint failed"):
		return ErrDuplicate
	case strings.Contains(err.Error(), "FOREIGN KEY constraint failed"):
		return ErrInUse
	case strings.Contains(err.Error(), "limit reached"), strings.Contains(err.Error(), "database or disk is full"):
		return ErrFull
	}
	return err
}

// OneRow is for updates and deletes by id: no row touched means there was nothing there.
func OneRow(res sql.Result, err error) error {
	if err != nil {
		return Translate(err)
	}
	if n, err := res.RowsAffected(); err != nil || n == 0 {
		return ErrNotFound
	}
	return nil
}

// InTx runs f in a transaction and undoes everything if it fails.
func InTx(ctx context.Context, d *sql.DB, f func(*sql.Tx) error) error {
	tx, err := d.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	if err := f(tx); err != nil {
		return Translate(err)
	}
	return Translate(tx.Commit())
}
