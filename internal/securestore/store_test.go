package securestore

import (
	"bytes"
	"context"
	"database/sql"
	"github.com/faaaaq/ReelScarey/internal/database"
	"os"
	"path/filepath"
	"testing"
)

func TestEncryptionAndKeyLifecycle(t *testing.T) {
	ctx := context.Background()
	dir := t.TempDir()
	db, err := database.Open(ctx, dir)
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	store, err := New(ctx, db, dir)
	if err != nil {
		t.Fatal(err)
	}
	token := "a-test-token-that-is-not-a-real-credential"
	if err := store.Set(ctx, token); err != nil {
		t.Fatal(err)
	}
	var ciphertext []byte
	if err := db.QueryRow("SELECT ciphertext FROM provider_secrets").Scan(&ciphertext); err != nil {
		t.Fatal(err)
	}
	if bytes.Contains(ciphertext, []byte(token)) {
		t.Fatal("provider token stored in plaintext")
	}
	store, err = New(ctx, db, dir)
	if err != nil {
		t.Fatal(err)
	}
	value, err := store.Get(ctx)
	if err != nil || value != token {
		t.Fatal("credential did not survive reopen")
	}
	keyPath := filepath.Join(dir, "secrets.key")
	key, err := os.ReadFile(keyPath)
	if err != nil {
		t.Fatal(err)
	}
	if err := os.Remove(keyPath); err != nil {
		t.Fatal(err)
	}
	if _, err := New(ctx, db, dir); err == nil {
		t.Fatal("missing key silently regenerated")
	}
	if _, err := os.Stat(keyPath); !os.IsNotExist(err) {
		t.Fatal("missing key was replaced")
	}
	if err := os.WriteFile(keyPath, key, 0600); err != nil {
		t.Fatal(err)
	}
	ciphertext[len(ciphertext)-1] ^= 1
	if _, err := db.Exec("UPDATE provider_secrets SET ciphertext=?", ciphertext); err != nil {
		t.Fatal(err)
	}
	if _, err := New(ctx, db, dir); err == nil {
		t.Fatal("tampered secret accepted")
	}
	if err := store.Delete(ctx); err != nil {
		t.Fatal(err)
	}
	configured, _, err := store.Status(ctx)
	if err != nil || configured {
		t.Fatal("credential removal failed")
	}
}

func TestIndexerOnlyKeyLifecycle(t *testing.T) {
	ctx := context.Background()
	dir := t.TempDir()
	db, e := database.Open(ctx, dir)
	if e != nil {
		t.Fatal(e)
	}
	defer db.Close()
	store, e := New(ctx, db, dir)
	if e != nil {
		t.Fatal(e)
	}
	cipher, e := store.Seal("indexer:fixture", []byte("private fixture cookie"))
	if e != nil {
		t.Fatal(e)
	}
	if _, e = db.Exec(`INSERT INTO indexers(id,name,kind,enabled,generation,ciphertext,updated_at) VALUES('fixture','Fixture','rss',1,'one',?,1)`, cipher); e != nil {
		t.Fatal(e)
	}
	if _, e = New(ctx, db, dir); e != nil {
		t.Fatal(e)
	}
	if e = os.Remove(filepath.Join(dir, "secrets.key")); e != nil {
		t.Fatal(e)
	}
	if _, e = New(ctx, db, dir); e == nil {
		t.Fatal("indexer-only config silently generated a replacement key")
	}
}

// TestNotificationOnlyKeyLifecycle proves a lost key is fatal even when the
// only sealed record is a notification channel secret. The old row count
// ignored notification_channels, so startup silently generated a new key and
// every saved channel secret became undecryptable.
func TestNotificationOnlyKeyLifecycle(t *testing.T) {
	ctx := context.Background()
	dir := t.TempDir()
	db, err := database.Open(ctx, dir)
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	store, err := New(ctx, db, dir)
	if err != nil {
		t.Fatal(err)
	}
	sealed, err := store.Seal("notification:1", []byte("https://ntfy.example/private-topic"))
	if err != nil {
		t.Fatal(err)
	}
	if _, err = db.Exec(`INSERT INTO notification_channels(id,name,kind,enabled,config_json,events_json,secret_ciphertext,created_at,updated_at)
		VALUES(1,'Owner','ntfy',1,'{}','[]',?,1,1)`, sealed); err != nil {
		t.Fatal(err)
	}
	keyPath := filepath.Join(dir, "secrets.key")
	if err = os.Remove(keyPath); err != nil {
		t.Fatal(err)
	}
	if _, err = New(ctx, db, dir); err == nil {
		t.Fatal("notification-only secret silently generated a replacement key")
	}
	if _, err = os.Stat(keyPath); !os.IsNotExist(err) {
		t.Fatal("missing key was replaced")
	}
	if err = Validate(ctx, db, dir); err == nil {
		t.Fatal("validation accepted a missing key")
	}
}

// TestTOTPOnlyKeyLifecycle covers the singleton administrator TOTP secret,
// which was also missing from the fail-closed row count.
func TestTOTPOnlyKeyLifecycle(t *testing.T) {
	ctx := context.Background()
	dir := t.TempDir()
	db, err := database.Open(ctx, dir)
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	store, err := New(ctx, db, dir)
	if err != nil {
		t.Fatal(err)
	}
	sealed, err := store.Seal("config:admin-totp", []byte("JBSWY3DPEHPK3PXP"))
	if err != nil {
		t.Fatal(err)
	}
	if _, err = db.Exec(`INSERT INTO admin_totp(id,secret_ciphertext,recovery_hashes,enabled,created_at,updated_at)
		VALUES(1,?,'',0,1,1)`, sealed); err != nil {
		t.Fatal(err)
	}
	if err = Validate(ctx, db, dir); err != nil {
		t.Fatalf("validation rejected a readable TOTP secret: %v", err)
	}
	keyPath := filepath.Join(dir, "secrets.key")
	if err = os.Remove(keyPath); err != nil {
		t.Fatal(err)
	}
	if _, err = New(ctx, db, dir); err == nil {
		t.Fatal("TOTP-only secret silently generated a replacement key")
	}
	if _, err = os.Stat(keyPath); !os.IsNotExist(err) {
		t.Fatal("missing key was replaced")
	}
	if err = Validate(ctx, db, dir); err == nil {
		t.Fatal("validation accepted a missing key")
	}
}

// TestValidateRejectsMismatchedTOTPKey proves backup validation decrypts the
// administrator TOTP secret rather than only proving that a key file exists.
func TestValidateRejectsMismatchedTOTPKey(t *testing.T) {
	ctx := context.Background()
	dir := t.TempDir()
	db, err := database.Open(ctx, dir)
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	store, err := New(ctx, db, dir)
	if err != nil {
		t.Fatal(err)
	}
	sealed, err := store.Seal("config:admin-totp", []byte("JBSWY3DPEHPK3PXP"))
	if err != nil {
		t.Fatal(err)
	}
	if _, err = db.Exec(`INSERT INTO admin_totp(id,secret_ciphertext,recovery_hashes,enabled,created_at,updated_at)
		VALUES(1,?,'',0,1,1)`, sealed); err != nil {
		t.Fatal(err)
	}
	if _, err = SecretFile(filepath.Join(dir, "secrets.key"), 32, true); err != nil {
		t.Fatal(err)
	}
	// Replace the key with an unrelated but well-formed key.
	if err = os.Remove(filepath.Join(dir, "secrets.key")); err != nil {
		t.Fatal(err)
	}
	if _, err = SecretFile(filepath.Join(dir, "secrets.key"), 32, true); err != nil {
		t.Fatal(err)
	}
	if err = Validate(ctx, db, dir); err == nil {
		t.Fatal("validation accepted a key that cannot decrypt the TOTP secret")
	}
}

// TestKeyCreatedForLegacySchema keeps the schema guard honest: an older
// snapshot without the newer encrypted tables still opens and creates a key.
func TestKeyCreatedForLegacySchema(t *testing.T) {
	ctx := context.Background()
	dir := t.TempDir()
	db, err := sql.Open("sqlite", filepath.Join(dir, "reelscarey.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	for _, statement := range []string{
		`CREATE TABLE provider_secrets(provider TEXT PRIMARY KEY, ciphertext BLOB NOT NULL, updated_at TEXT NOT NULL DEFAULT '')`,
		`CREATE TABLE integration_configs(name TEXT PRIMARY KEY, ciphertext BLOB NOT NULL, updated_at TEXT NOT NULL DEFAULT '')`,
	} {
		if _, err = db.Exec(statement); err != nil {
			t.Fatal(err)
		}
	}
	if _, err = New(ctx, db, dir); err != nil {
		t.Fatalf("legacy schema without newer encrypted tables failed: %v", err)
	}
	if _, err = os.Stat(filepath.Join(dir, "secrets.key")); err != nil {
		t.Fatal("fresh key not created for an empty legacy schema", err)
	}
}
