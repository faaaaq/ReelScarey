package database

import (
	"context"
	"database/sql"
	"errors"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

// TestReadTxDoesNotBlockWriters holds a read transaction open and commits a
// write from the primary pool. The write must not queue behind the reader up
// to the 5 s busy timeout, and the reader must keep its snapshot.
func TestReadTxDoesNotBlockWriters(t *testing.T) {
	ctx := context.Background()
	dir := t.TempDir()
	db, err := OpenDB(ctx, dir)
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()

	tx, err := db.ReadTx(ctx)
	if err != nil {
		t.Fatal(err)
	}
	var before string
	if err := tx.QueryRowContext(ctx, `SELECT library_name FROM settings WHERE id=1`).Scan(&before); err != nil {
		t.Fatal(err)
	}

	writeCtx, cancel := context.WithTimeout(ctx, 2*time.Second)
	defer cancel()
	start := time.Now()
	if _, err := db.ExecContext(writeCtx, `UPDATE settings SET library_name='Concurrent writer' WHERE id=1`); err != nil {
		tx.Rollback()
		t.Fatalf("writer blocked behind the read transaction: %v", err)
	}
	if elapsed := time.Since(start); elapsed > time.Second {
		tx.Rollback()
		t.Fatalf("writer waited %v behind a read transaction; busy timeout is 5s", elapsed)
	}

	var during string
	if err := tx.QueryRowContext(ctx, `SELECT library_name FROM settings WHERE id=1`).Scan(&during); err != nil {
		tx.Rollback()
		t.Fatal(err)
	}
	if during != before {
		tx.Rollback()
		t.Fatalf("read transaction lost its snapshot: %q then %q", before, during)
	}
	if err := tx.Commit(); err != nil {
		t.Fatal(err)
	}

	var current string
	if err := db.QueryRowContext(ctx, `SELECT library_name FROM settings WHERE id=1`).Scan(&current); err != nil {
		t.Fatal(err)
	}
	if current != "Concurrent writer" {
		t.Fatalf("committed write missing after the read transaction ended: %q", current)
	}
}

// TestImmediatePoolStillBlocksWriters documents why the read pool exists: a
// transaction from the primary pool takes the write lock on BEGIN.
func TestImmediatePoolStillBlocksWriters(t *testing.T) {
	ctx := context.Background()
	db, err := Open(ctx, t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()

	tx, err := db.BeginTx(ctx, nil)
	if err != nil {
		t.Fatal(err)
	}
	defer tx.Rollback()
	if _, err := tx.ExecContext(ctx, `SELECT COUNT(*) FROM settings`); err != nil {
		t.Fatal(err)
	}

	writeCtx, cancel := context.WithTimeout(ctx, 200*time.Millisecond)
	defer cancel()
	if _, err = db.ExecContext(writeCtx, `UPDATE settings SET library_name='blocked' WHERE id=1`); err == nil {
		t.Fatal("primary-pool transaction did not hold the write lock")
	}
}

// TestReadTxCannotWrite proves the read pool fails closed: even an explicit
// UPDATE issued inside a read transaction is rejected by PRAGMA query_only.
func TestReadTxCannotWrite(t *testing.T) {
	ctx := context.Background()
	db, err := OpenDB(ctx, t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	var before string
	if err = db.QueryRowContext(ctx, `SELECT library_name FROM settings WHERE id=1`).Scan(&before); err != nil {
		t.Fatal(err)
	}

	tx, err := db.ReadTx(ctx)
	if err != nil {
		t.Fatal(err)
	}
	if _, err = tx.ExecContext(ctx, `UPDATE settings SET library_name='not allowed' WHERE id=1`); err == nil {
		t.Fatal("read transaction accepted a write")
	}
	if err := tx.Rollback(); err != nil {
		t.Fatal(err)
	}
	if _, err = db.Read().ExecContext(ctx, `UPDATE settings SET library_name='not allowed' WHERE id=1`); err == nil {
		t.Fatal("read pool accepted a write")
	}

	var after string
	if err = db.QueryRowContext(ctx, `SELECT library_name FROM settings WHERE id=1`).Scan(&after); err != nil {
		t.Fatal(err)
	}
	if after != before {
		t.Fatalf("rejected write changed the database: %q then %q", before, after)
	}
}

// TestReadPoolSharesFileAndPragmas keeps the read pool honest about pointing
// at the same database with the same connection pragmas.
func TestReadPoolSharesFileAndPragmas(t *testing.T) {
	ctx := context.Background()
	dir := t.TempDir()
	db, err := OpenDB(ctx, dir)
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()

	var readPath, writePath string
	if err = db.Read().QueryRowContext(ctx, `PRAGMA database_list`).Scan(new(any), new(any), &readPath); err != nil {
		t.Fatal(err)
	}
	if err = db.QueryRowContext(ctx, `PRAGMA database_list`).Scan(new(any), new(any), &writePath); err != nil {
		t.Fatal(err)
	}
	expected := filepath.Join(dir, "reelscarey.db")
	if filepath.Clean(readPath) != expected || filepath.Clean(writePath) != expected {
		t.Fatalf("pools opened different files: read=%q write=%q want %q", readPath, writePath, expected)
	}

	tx, err := db.ReadTx(ctx)
	if err != nil {
		t.Fatal(err)
	}
	defer tx.Rollback()
	var journal string
	var foreignKeys, timeout int
	if err = tx.QueryRowContext(ctx, `PRAGMA journal_mode`).Scan(&journal); err != nil {
		t.Fatal(err)
	}
	if err = tx.QueryRowContext(ctx, `PRAGMA foreign_keys`).Scan(&foreignKeys); err != nil {
		t.Fatal(err)
	}
	if err = tx.QueryRowContext(ctx, `PRAGMA busy_timeout`).Scan(&timeout); err != nil {
		t.Fatal(err)
	}
	if !strings.EqualFold(journal, "wal") || foreignKeys != 1 || timeout != 5000 {
		t.Fatalf("read pool pragmas lost: journal=%q foreign_keys=%d busy_timeout=%d", journal, foreignKeys, timeout)
	}
}

// TestViewRollsBackOnError checks the helper contract.
func TestViewRollsBackOnError(t *testing.T) {
	ctx := context.Background()
	db, err := OpenDB(ctx, t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	probe := errors.New("probe failure")
	err = db.View(ctx, func(tx *sql.Tx) error { return probe })
	if !errors.Is(err, probe) {
		t.Fatalf("View did not return the callback error: %v", err)
	}
	var value string
	if err = db.View(ctx, func(tx *sql.Tx) error {
		return tx.QueryRowContext(ctx, `SELECT library_name FROM settings WHERE id=1`).Scan(&value)
	}); err != nil || value == "" {
		t.Fatalf("View did not run a successful read: %q %v", value, err)
	}
}
