package database

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"net/url"
	"strings"
)

// DB owns the two SQLite connection pools used by the application.
//
// The embedded *sql.DB is the primary read-write pool. Every transaction it
// starts begins with BEGIN IMMEDIATE (see Open) so fenced read-modify-write
// transactions always hold the write lock and see a current snapshot. That
// serialization is wrong for read-only paths: a browsing snapshot that only
// reads would otherwise block writers for its whole duration.
//
// Read-only work therefore uses ReadTx/View (or Read for single statements),
// which run on a second pool over the same file whose connections begin
// deferred transactions and have PRAGMA query_only set. A read transaction
// sees one consistent WAL snapshot, never takes the write lock, and cannot
// mutate the database even by mistake.
type DB struct {
	*sql.DB
	read *sql.DB
}

// OpenDB opens the primary pool exactly like Open and adds the read-only pool.
func OpenDB(ctx context.Context, dir string) (*DB, error) {
	write, uri, err := openWrite(ctx, dir)
	if err != nil {
		return nil, err
	}
	read, err := openRead(ctx, uri)
	if err != nil {
		write.Close()
		return nil, err
	}
	return &DB{DB: write, read: read}, nil
}

// openRead builds the read-only pool from the primary pool's file URI. WAL is
// already configured by the primary pool; requesting a journal mode change on
// a read-only connection would be a write.
func openRead(ctx context.Context, writeURI string) (*sql.DB, error) {
	u, err := url.Parse(writeURI)
	if err != nil {
		return nil, err
	}
	query := u.Query()
	query.Set("_txlock", "deferred")
	// query_only makes every connection reject writes, so a caller that
	// accidentally routes a mutation through the read pool fails closed.
	query.Set("_query_only", "1")
	pragmas := make([]string, 0, len(query["_pragma"]))
	for _, pragma := range query["_pragma"] {
		if strings.HasPrefix(strings.ToLower(strings.TrimSpace(pragma)), "journal_mode") {
			continue
		}
		pragmas = append(pragmas, pragma)
	}
	query.Del("_pragma")
	for _, pragma := range pragmas {
		query.Add("_pragma", pragma)
	}
	u.RawQuery = query.Encode()
	read, err := sql.Open("sqlite", u.String())
	if err != nil {
		return nil, err
	}
	// Readers only wait on checkpoint traffic, so the read pool never needs to
	// queue behind the write pool's own connections.
	read.SetMaxOpenConns(4)
	read.SetMaxIdleConns(4)
	if err := read.PingContext(ctx); err != nil {
		read.Close()
		return nil, fmt.Errorf("connect to read-only database: %w", err)
	}
	return read, nil
}

// ReadTx starts a deferred read-only transaction. It reads a consistent WAL
// snapshot without taking the write lock, so concurrent writers continue to
// commit. Callers must Commit or Rollback it; use View for the common case.
func (db *DB) ReadTx(ctx context.Context) (*sql.Tx, error) {
	if db.read == nil {
		return nil, errors.New("read-only database pool is not configured")
	}
	// ReadOnly makes the driver issue a plain BEGIN even if a begin mode were
	// configured; enforcement itself comes from PRAGMA query_only.
	return db.read.BeginTx(ctx, &sql.TxOptions{ReadOnly: true})
}

// View runs fn inside a read-only transaction and rolls back if fn fails.
func (db *DB) View(ctx context.Context, fn func(*sql.Tx) error) error {
	tx, err := db.ReadTx(ctx)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	if err := fn(tx); err != nil {
		return err
	}
	return tx.Commit()
}

// Read exposes the read-only pool for single-statement reads that do not need
// a consistent multi-statement snapshot. It never accepts writes.
func (db *DB) Read() *sql.DB { return db.read }

// Close closes both pools and reports the first failure.
func (db *DB) Close() error {
	err := db.DB.Close()
	if db.read != nil {
		err = errors.Join(err, db.read.Close())
	}
	return err
}
