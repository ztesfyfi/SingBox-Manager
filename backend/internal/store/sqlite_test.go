package store

import (
	"database/sql"
	"path/filepath"
	"testing"
)

func TestOpenAppliesInboundEntryAndSecretMigrations(t *testing.T) {
	dbPath := filepath.Join(t.TempDir(), "data", "manager.db")
	db, err := Open(dbPath)
	if err != nil { t.Fatalf("Open() error = %v", err) }
	defer db.Close()

	for _, table := range []string{"inbounds", "client_entries", "inbound_secrets", "client_entry_secrets", "subscriptions", "login_failures", "subscription_rate_limits", "subscription_entries", "legacy_config_snapshots"} {
		var name string
		if err := db.QueryRow("SELECT name FROM sqlite_master WHERE type='table' AND name=?", table).Scan(&name); err != nil {
			t.Fatalf("table %q missing: %v", table, err)
		}
	}
	var version int
	if err := db.QueryRow("SELECT MAX(version) FROM schema_migrations").Scan(&version); err != nil { t.Fatal(err) }
	if version != 10 { t.Fatalf("schema version = %d, want 10", version) }
	var columnCount int
	if err := db.QueryRow("SELECT COUNT(*) FROM pragma_table_info('inbounds') WHERE name='ipv6_only'").Scan(&columnCount); err != nil { t.Fatal(err) }
	if columnCount != 1 { t.Fatal("ipv6_only column missing") }
	var aliasColumn int
	if err := db.QueryRow("SELECT COUNT(*) FROM pragma_table_info('subscription_entries') WHERE name='display_name'").Scan(&aliasColumn); err != nil || aliasColumn != 1 { t.Fatalf("subscription_entries.display_name missing: count=%d err=%v",aliasColumn,err) }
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


func TestMigrationV9ArchivesCustomConfigAndDropsUnusedColumns(t *testing.T) {
	db, err := sql.Open("sqlite", filepath.Join(t.TempDir(), "legacy.db"))
	if err != nil { t.Fatal(err) }
	defer db.Close()
	statements := []string{
		`CREATE TABLE schema_migrations(version INTEGER PRIMARY KEY)`,
		`INSERT INTO schema_migrations(version) VALUES(8)`,
		`CREATE TABLE inbounds(id TEXT PRIMARY KEY, config_json TEXT NOT NULL)`,
		`CREATE TABLE client_entries(id TEXT PRIMARY KEY, client_config_json TEXT NOT NULL)`,
		`INSERT INTO inbounds(id,config_json) VALUES('in-custom','{"legacy":true}'),('in-default','{}')`,
		`INSERT INTO client_entries(id,client_config_json) VALUES('entry-custom','{"client":"legacy"}'),('entry-default','{}')`,
	}
	for _, statement := range statements { if _, err := db.Exec(statement); err != nil { t.Fatal(err) } }
	if err := migrateLegacyConfigColumnsV9(db); err != nil { t.Fatal(err) }
	var archived int
	if err := db.QueryRow(`SELECT COUNT(*) FROM legacy_config_snapshots`).Scan(&archived); err != nil { t.Fatal(err) }
	if archived != 2 { t.Fatalf("archived custom configs=%d, want 2", archived) }
	var archivedInbound, archivedEntry string
	if err := db.QueryRow(`SELECT config_json FROM legacy_config_snapshots WHERE source_table='inbounds' AND source_id='in-custom'`).Scan(&archivedInbound); err != nil { t.Fatal(err) }
	if err := db.QueryRow(`SELECT config_json FROM legacy_config_snapshots WHERE source_table='client_entries' AND source_id='entry-custom'`).Scan(&archivedEntry); err != nil { t.Fatal(err) }
	if archivedInbound != `{"legacy":true}` || archivedEntry != `{"client":"legacy"}` { t.Fatalf("legacy config data changed: inbound=%q entry=%q", archivedInbound, archivedEntry) }
	for _, item := range []struct{table,column string}{{"inbounds","config_json"},{"client_entries","client_config_json"}} {
		var count int
		if err := db.QueryRow("SELECT COUNT(*) FROM pragma_table_info(?) WHERE name=?", item.table, item.column).Scan(&count); err != nil { t.Fatal(err) }
		if count != 0 { t.Fatalf("unused column %s.%s still exists", item.table, item.column) }
	}
	var version int
	if err := db.QueryRow("SELECT MAX(version) FROM schema_migrations").Scan(&version); err != nil { t.Fatal(err) }
	if version != 9 { t.Fatalf("schema version=%d want 9", version) }
}
