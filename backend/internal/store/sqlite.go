package store

import (
	"database/sql"
	"fmt"
	"os"
	"path/filepath"

	_ "modernc.org/sqlite"
)

func Open(path string) (*sql.DB, error) {
	if err := os.MkdirAll(filepath.Dir(path), 0700); err != nil {
		return nil, fmt.Errorf("create data directory: %w", err)
	}
	db, err := sql.Open("sqlite", path)
	if err != nil {
		return nil, fmt.Errorf("open sqlite: %w", err)
	}
	db.SetMaxOpenConns(1)
	if _, err := db.Exec("PRAGMA journal_mode=WAL; PRAGMA foreign_keys=ON;"); err != nil {
		db.Close()
		return nil, fmt.Errorf("configure sqlite: %w", err)
	}
	schema := []string{
		`CREATE TABLE IF NOT EXISTS schema_migrations (version INTEGER PRIMARY KEY, applied_at DATETIME NOT NULL DEFAULT CURRENT_TIMESTAMP)`,
		`CREATE TABLE IF NOT EXISTS settings (key TEXT PRIMARY KEY, value TEXT NOT NULL, updated_at DATETIME NOT NULL DEFAULT CURRENT_TIMESTAMP)`,
		`CREATE TABLE IF NOT EXISTS audit_logs (id INTEGER PRIMARY KEY AUTOINCREMENT, actor TEXT NOT NULL DEFAULT 'system', action TEXT NOT NULL, detail TEXT NOT NULL DEFAULT '', created_at DATETIME NOT NULL DEFAULT CURRENT_TIMESTAMP)`,
		`CREATE TABLE IF NOT EXISTS admins (id INTEGER PRIMARY KEY AUTOINCREMENT, username TEXT NOT NULL UNIQUE, password_hash TEXT NOT NULL, created_at DATETIME NOT NULL DEFAULT CURRENT_TIMESTAMP)`,
		`CREATE TABLE IF NOT EXISTS sessions (token_hash TEXT PRIMARY KEY, admin_id INTEGER NOT NULL REFERENCES admins(id) ON DELETE CASCADE, expires_at DATETIME NOT NULL, created_at DATETIME NOT NULL DEFAULT CURRENT_TIMESTAMP)`,
		`CREATE INDEX IF NOT EXISTS idx_sessions_expires_at ON sessions(expires_at)`,
	}
	for _, statement := range schema {
		if _, err := db.Exec(statement); err != nil {
			db.Close()
			return nil, fmt.Errorf("apply base schema: %w", err)
		}
	}
	if _, err := db.Exec("INSERT OR IGNORE INTO schema_migrations(version) VALUES (1)"); err != nil {
		db.Close()
		return nil, fmt.Errorf("record migration 1: %w", err)
	}
	if err := migrateInboundEntryV2(db); err != nil {
		db.Close()
		return nil, err
	}
	if err := migrateSecretsV3(db); err != nil {
		db.Close()
		return nil, err
	}
	if err := migrateSubscriptionsV4(db); err != nil {
		db.Close()
		return nil, err
	}
	if err := migrateLoginFailuresV5(db); err != nil {
		db.Close()
		return nil, err
	}
	if err := migrateAuditFieldsV6(db); err != nil {
		db.Close()
		return nil, err
	}
	if err := migrateSubscriptionRateLimitsV7(db); err != nil {
		db.Close()
		return nil, err
	}
	if err := migrateSubscriptionEntriesV8(db); err != nil {
		db.Close()
		return nil, err
	}
	if err := migrateLegacyConfigColumnsV9(db); err != nil {
		db.Close()
		return nil, err
	}
	if err := migrateSubscriptionDisplayNamesV10(db); err != nil {
		db.Close()
		return nil, err
	}
	return db, nil
}

func migrationApplied(db *sql.DB, version int) (bool, error) {
	var count int
	err := db.QueryRow("SELECT COUNT(*) FROM schema_migrations WHERE version=?", version).Scan(&count)
	return count != 0, err
}

func migrateInboundEntryV2(db *sql.DB) error {
	applied, err := migrationApplied(db, 2)
	if err != nil { return fmt.Errorf("check migration 2: %w", err) }
	if applied { return nil }
	tx, err := db.Begin()
	if err != nil { return fmt.Errorf("begin migration 2: %w", err) }
	statements := []string{
		`CREATE TABLE inbounds (
			id TEXT PRIMARY KEY, name TEXT NOT NULL, protocol TEXT NOT NULL, transport TEXT NOT NULL,
			security TEXT NOT NULL, listen_address TEXT NOT NULL,
			listen_port INTEGER NOT NULL CHECK(listen_port BETWEEN 1 AND 65535),
			config_json TEXT NOT NULL, enabled INTEGER NOT NULL DEFAULT 1 CHECK(enabled IN (0,1)),
			config_version INTEGER NOT NULL DEFAULT 1,
			created_at DATETIME NOT NULL DEFAULT CURRENT_TIMESTAMP, updated_at DATETIME NOT NULL DEFAULT CURRENT_TIMESTAMP
		)`,
		`CREATE INDEX idx_inbounds_listener ON inbounds(listen_address, listen_port)`,
		`CREATE TABLE client_entries (
			id TEXT PRIMARY KEY, inbound_id TEXT NOT NULL REFERENCES inbounds(id) ON DELETE RESTRICT,
			name TEXT NOT NULL, endpoint_host TEXT NOT NULL,
			endpoint_port INTEGER NOT NULL CHECK(endpoint_port BETWEEN 1 AND 65535),
			protocol TEXT NOT NULL, transport TEXT NOT NULL, security TEXT NOT NULL,
			client_config_json TEXT NOT NULL DEFAULT '{}', template_id TEXT NOT NULL,
			fingerprint TEXT NOT NULL UNIQUE, category_tags TEXT NOT NULL DEFAULT '[]',
			enabled INTEGER NOT NULL DEFAULT 1 CHECK(enabled IN (0,1)), sort_order INTEGER NOT NULL DEFAULT 0,
			created_at DATETIME NOT NULL DEFAULT CURRENT_TIMESTAMP, updated_at DATETIME NOT NULL DEFAULT CURRENT_TIMESTAMP
		)`,
		`CREATE INDEX idx_client_entries_inbound ON client_entries(inbound_id)`,
		`CREATE INDEX idx_client_entries_enabled_order ON client_entries(enabled, sort_order)`,
		`INSERT INTO schema_migrations(version) VALUES (2)`,
	}
	for _, statement := range statements {
		if _, err := tx.Exec(statement); err != nil { _ = tx.Rollback(); return fmt.Errorf("apply migration 2: %w", err) }
	}
	if err := tx.Commit(); err != nil { return fmt.Errorf("commit migration 2: %w", err) }
	return nil
}

func migrateSecretsV3(db *sql.DB) error {
	applied, err := migrationApplied(db, 3)
	if err != nil { return fmt.Errorf("check migration 3: %w", err) }
	if applied { return nil }
	tx, err := db.Begin()
	if err != nil { return fmt.Errorf("begin migration 3: %w", err) }
	statements := []string{
		`ALTER TABLE inbounds ADD COLUMN ipv6_only INTEGER NOT NULL DEFAULT 0 CHECK(ipv6_only IN (0,1))`,
		`CREATE TABLE inbound_secrets (
			inbound_id TEXT PRIMARY KEY REFERENCES inbounds(id) ON DELETE CASCADE,
			encrypted_payload TEXT NOT NULL,
			updated_at DATETIME NOT NULL DEFAULT CURRENT_TIMESTAMP
		)`,
		`CREATE TABLE client_entry_secrets (
			entry_id TEXT PRIMARY KEY REFERENCES client_entries(id) ON DELETE CASCADE,
			encrypted_payload TEXT NOT NULL,
			updated_at DATETIME NOT NULL DEFAULT CURRENT_TIMESTAMP
		)`,
		`INSERT INTO schema_migrations(version) VALUES (3)`,
	}
	for _, statement := range statements {
		if _, err := tx.Exec(statement); err != nil { _ = tx.Rollback(); return fmt.Errorf("apply migration 3: %w", err) }
	}
	if err := tx.Commit(); err != nil { return fmt.Errorf("commit migration 3: %w", err) }
	return nil
}


func migrateSubscriptionsV4(db *sql.DB) error {
	applied,err:=migrationApplied(db,4)
	if err!=nil{return fmt.Errorf("check migration 4: %w",err)}
	if applied{return nil}
	tx,err:=db.Begin()
	if err!=nil{return fmt.Errorf("begin migration 4: %w",err)}
	statements:=[]string{
		`CREATE TABLE subscriptions (
			id TEXT PRIMARY KEY,
			name TEXT NOT NULL,
			format TEXT NOT NULL,
			token_hash TEXT NOT NULL UNIQUE,
			enabled INTEGER NOT NULL DEFAULT 1 CHECK(enabled IN (0,1)),
			expires_at DATETIME NULL,
			created_at DATETIME NOT NULL DEFAULT CURRENT_TIMESTAMP,
			updated_at DATETIME NOT NULL DEFAULT CURRENT_TIMESTAMP
		)`,
		`CREATE INDEX idx_subscriptions_enabled ON subscriptions(enabled)`,
		`INSERT INTO schema_migrations(version) VALUES (4)`,
	}
	for _,statement:=range statements{
		if _,err:=tx.Exec(statement);err!=nil{_ = tx.Rollback();return fmt.Errorf("apply migration 4: %w",err)}
	}
	if err:=tx.Commit();err!=nil{return fmt.Errorf("commit migration 4: %w",err)}
	return nil
}

func migrateLoginFailuresV5(db *sql.DB) error {
	applied, err := migrationApplied(db, 5)
	if err != nil { return fmt.Errorf("check migration 5: %w", err) }
	if applied { return nil }
	tx, err := db.Begin()
	if err != nil { return fmt.Errorf("begin migration 5: %w", err) }
	statements := []string{
		`CREATE TABLE login_failures (ip TEXT PRIMARY KEY, failure_count INTEGER NOT NULL CHECK(failure_count >= 0), window_until DATETIME NOT NULL, updated_at DATETIME NOT NULL DEFAULT CURRENT_TIMESTAMP)`,
		`CREATE INDEX idx_login_failures_window_until ON login_failures(window_until)`,
		`INSERT INTO schema_migrations(version) VALUES (5)`,
	}
	for _, statement := range statements {
		if _, err := tx.Exec(statement); err != nil { _ = tx.Rollback(); return fmt.Errorf("apply migration 5: %w", err) }
	}
	if err := tx.Commit(); err != nil { return fmt.Errorf("commit migration 5: %w", err) }
	return nil
}

func migrateAuditFieldsV6(db *sql.DB) error {
	applied, err := migrationApplied(db, 6)
	if err != nil { return fmt.Errorf("check migration 6: %w", err) }
	if applied { return nil }
	tx, err := db.Begin()
	if err != nil { return fmt.Errorf("begin migration 6: %w", err) }
	statements := []string{
		`ALTER TABLE audit_logs ADD COLUMN ip TEXT NOT NULL DEFAULT ''`,
		`ALTER TABLE audit_logs ADD COLUMN result TEXT NOT NULL DEFAULT 'success'`,
		`ALTER TABLE audit_logs ADD COLUMN resource_type TEXT NOT NULL DEFAULT ''`,
		`ALTER TABLE audit_logs ADD COLUMN resource_id TEXT NOT NULL DEFAULT ''`,
		`CREATE INDEX idx_audit_logs_created_at ON audit_logs(created_at)`,
		`CREATE INDEX idx_audit_logs_action_result ON audit_logs(action, result)`,
		`INSERT INTO schema_migrations(version) VALUES (6)`,
	}
	for _, statement := range statements { if _, err := tx.Exec(statement); err != nil { _ = tx.Rollback(); return fmt.Errorf("apply migration 6: %w", err) } }
	if err := tx.Commit(); err != nil { return fmt.Errorf("commit migration 6: %w", err) }
	return nil
}

func migrateSubscriptionRateLimitsV7(db *sql.DB) error {
	applied, err := migrationApplied(db, 7)
	if err != nil { return fmt.Errorf("check migration 7: %w", err) }
	if applied { return nil }
	tx, err := db.Begin()
	if err != nil { return fmt.Errorf("begin migration 7: %w", err) }
	statements := []string{
		`CREATE TABLE subscription_rate_limits (token_hash TEXT PRIMARY KEY, window_start TEXT NOT NULL, request_count INTEGER NOT NULL CHECK(request_count >= 0), updated_at DATETIME NOT NULL DEFAULT CURRENT_TIMESTAMP)`,
		`CREATE INDEX idx_subscription_rate_limits_updated_at ON subscription_rate_limits(updated_at)`,
		`INSERT INTO schema_migrations(version) VALUES (7)`,
	}
	for _, statement := range statements { if _, err := tx.Exec(statement); err != nil { _ = tx.Rollback(); return fmt.Errorf("apply migration 7: %w", err) } }
	if err := tx.Commit(); err != nil { return fmt.Errorf("commit migration 7: %w", err) }
	return nil
}


func migrateSubscriptionEntriesV8(db *sql.DB) error {
	applied, err := migrationApplied(db, 8)
	if err != nil { return fmt.Errorf("check migration 8: %w", err) }
	if applied { return nil }
	tx, err := db.Begin()
	if err != nil { return fmt.Errorf("begin migration 8: %w", err) }
	statements := []string{
		`ALTER TABLE subscriptions ADD COLUMN entries_mode TEXT NOT NULL DEFAULT 'all' CHECK(entries_mode IN ('all','selected'))`,
		`CREATE TABLE subscription_entries (
			subscription_id TEXT NOT NULL REFERENCES subscriptions(id) ON DELETE CASCADE,
			entry_id TEXT NOT NULL REFERENCES client_entries(id) ON DELETE CASCADE,
			sort_order INTEGER NOT NULL DEFAULT 0,
			PRIMARY KEY(subscription_id, entry_id)
		)`,
		`CREATE INDEX idx_subscription_entries_order ON subscription_entries(subscription_id, sort_order, entry_id)`,
		`INSERT INTO schema_migrations(version) VALUES (8)`,
	}
	for _, statement := range statements {
		if _, err := tx.Exec(statement); err != nil { _ = tx.Rollback(); return fmt.Errorf("apply migration 8: %w", err) }
	}
	if err := tx.Commit(); err != nil { return fmt.Errorf("commit migration 8: %w", err) }
	return nil
}


// migrateLegacyConfigColumnsV9 removes unused JSON placeholder columns from
// active node records. Non-default values are preserved in an archive table
// before the columns are dropped, so an upgrade does not silently discard
// data written by older or external tooling.
func migrateLegacyConfigColumnsV9(db *sql.DB) error {
	applied, err := migrationApplied(db, 9)
	if err != nil { return fmt.Errorf("check migration 9: %w", err) }
	if applied { return nil }
	tx, err := db.Begin()
	if err != nil { return fmt.Errorf("begin migration 9: %w", err) }
	statements := []string{
		`CREATE TABLE legacy_config_snapshots (
			id INTEGER PRIMARY KEY AUTOINCREMENT,
			source_table TEXT NOT NULL CHECK(source_table IN ('inbounds','client_entries')),
			source_id TEXT NOT NULL,
			config_json TEXT NOT NULL,
			archived_at DATETIME NOT NULL DEFAULT CURRENT_TIMESTAMP
		)`,
		`INSERT INTO legacy_config_snapshots(source_table,source_id,config_json)
			SELECT 'inbounds',id,config_json FROM inbounds
			WHERE TRIM(config_json) NOT IN ('','{}')`,
		`INSERT INTO legacy_config_snapshots(source_table,source_id,config_json)
			SELECT 'client_entries',id,client_config_json FROM client_entries
			WHERE TRIM(client_config_json) NOT IN ('','{}')`,
		`ALTER TABLE inbounds DROP COLUMN config_json`,
		`ALTER TABLE client_entries DROP COLUMN client_config_json`,
		`CREATE INDEX idx_legacy_config_snapshots_source ON legacy_config_snapshots(source_table,source_id)`,
		`INSERT INTO schema_migrations(version) VALUES (9)`,
	}
	for _, statement := range statements {
		if _, err := tx.Exec(statement); err != nil {
			_ = tx.Rollback()
			return fmt.Errorf("apply migration 9: %w", err)
		}
	}
	if err := tx.Commit(); err != nil { return fmt.Errorf("commit migration 9: %w", err) }
	return nil
}


// migrateSubscriptionDisplayNamesV10 stores per-subscription node labels alongside
// the ordered entry relation. Empty labels intentionally inherit the current entry name.
func migrateSubscriptionDisplayNamesV10(db *sql.DB) error {
	applied, err := migrationApplied(db, 10)
	if err != nil { return fmt.Errorf("check migration 10: %w", err) }
	if applied { return nil }
	tx, err := db.Begin()
	if err != nil { return fmt.Errorf("begin migration 10: %w", err) }
	if _, err = tx.Exec(`ALTER TABLE subscription_entries ADD COLUMN display_name TEXT NOT NULL DEFAULT ''`); err != nil {
		_ = tx.Rollback()
		return fmt.Errorf("add subscription display name: %w", err)
	}
	if _, err = tx.Exec(`INSERT INTO schema_migrations(version) VALUES (10)`); err != nil {
		_ = tx.Rollback()
		return fmt.Errorf("record migration 10: %w", err)
	}
	if err = tx.Commit(); err != nil { return fmt.Errorf("commit migration 10: %w", err) }
	return nil
}
