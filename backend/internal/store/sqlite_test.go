package store

import (
	"path/filepath"
	"testing"
)

func TestOpenAppliesInboundEntryAndSecretMigrations(t *testing.T) {
	dbPath := filepath.Join(t.TempDir(), "data", "manager.db")
	db, err := Open(dbPath)
	if err != nil { t.Fatalf("Open() error = %v", err) }
	defer db.Close()

	for _, table := range []string{"inbounds", "client_entries", "inbound_secrets", "client_entry_secrets", "subscriptions", "login_failures", "subscription_rate_limits"} {
		var name string
		if err := db.QueryRow("SELECT name FROM sqlite_master WHERE type='table' AND name=?", table).Scan(&name); err != nil {
			t.Fatalf("table %q missing: %v", table, err)
		}
	}
	var version int
	if err := db.QueryRow("SELECT MAX(version) FROM schema_migrations").Scan(&version); err != nil { t.Fatal(err) }
	if version != 7 { t.Fatalf("schema version = %d, want 7", version) }
	var columnCount int
	if err := db.QueryRow("SELECT COUNT(*) FROM pragma_table_info('inbounds') WHERE name='ipv6_only'").Scan(&columnCount); err != nil { t.Fatal(err) }
	if columnCount != 1 { t.Fatal("ipv6_only column missing") }
	for _, column := range []string{"ip", "result", "resource_type", "resource_id"} { var n int; if err := db.QueryRow("SELECT COUNT(*) FROM pragma_table_info('audit_logs') WHERE name=?", column).Scan(&n); err != nil || n != 1 { t.Fatalf("audit_logs.%s missing: count=%d err=%v", column, n, err) } }
}

func TestInboundEntryForeignKeyPreventsOrphanEntry(t *testing.T) {
	db, err := Open(filepath.Join(t.TempDir(), "manager.db"))
	if err != nil { t.Fatal(err) }
	defer db.Close()
	_, err = db.Exec(`INSERT INTO client_entries
		(id,inbound_id,name,endpoint_host,endpoint_port,protocol,transport,security,template_id,fingerprint)
		VALUES ('entry-1','missing','Entry','example.com',443,'vless','tcp','reality','vless-reality-tcp','fp-1')`)
	if err == nil { t.Fatal("expected foreign-key violation for missing inbound") }
}

func TestOpenMigrationIsIdempotent(t *testing.T) {
	path := filepath.Join(t.TempDir(), "manager.db")
	for i := 0; i < 2; i++ {
		db, err := Open(path)
		if err != nil { t.Fatalf("Open() iteration %d: %v", i, err) }
		db.Close()
	}
}
