package subscription

import (
	"context"
	"crypto/rand"
	"crypto/sha256"
	"database/sql"
	"encoding/base64"
	"encoding/hex"
	"fmt"
	"strings"
	"time"
)

type Record struct {
	ID string `json:"id"`
	Name string `json:"name"`
	Format string `json:"format"`
	Enabled bool `json:"enabled"`
	EntriesMode string `json:"entries_mode"`
	SelectedEntryIDs []string `json:"selected_entry_ids"`
	SelectedEntryNames map[string]string `json:"selected_entry_names"`
	ExpiresAt *string `json:"expires_at,omitempty"`
	CreatedAt string `json:"created_at"`
	UpdatedAt string `json:"updated_at"`
}

type Store struct { DB *sql.DB }

func NewStore(db *sql.DB) *Store { return &Store{DB:db} }

func token() (string,string,error) {
	raw:=make([]byte,32)
	if _,err:=rand.Read(raw);err!=nil{return "","",fmt.Errorf("generate subscription token: %w",err)}
	value:=base64.RawURLEncoding.EncodeToString(raw)
	sum:=sha256.Sum256([]byte(value))
	return value,hex.EncodeToString(sum[:]),nil
}

func newID() (string,error) {
	raw:=make([]byte,16)
	if _,err:=rand.Read(raw);err!=nil{return "",err}
	return hex.EncodeToString(raw),nil
}

func (s *Store) Create(ctx context.Context,name,format string,expiresAt *time.Time) (Record,string,error) {
	name=strings.TrimSpace(name)
	if name=="" { return Record{},"",fmt.Errorf("subscription name is required") }
	if format!="v2ray-base64" && format!="clash-yaml" { return Record{},"",fmt.Errorf("unsupported subscription format %q",format) }
	value,hash,err:=token();if err!=nil{return Record{},"",err}
	id,err:=newID();if err!=nil{return Record{},"",err}
	var expiry any
	if expiresAt!=nil { expiry=expiresAt.UTC().Format("2006-01-02 15:04:05") }
	_,err=s.DB.ExecContext(ctx,`INSERT INTO subscriptions(id,name,format,token_hash,enabled,expires_at) VALUES(?,?,?,?,1,?)`,id,name,format,hash,expiry)
	if err!=nil{return Record{},"",err}
	record,err:=s.Get(ctx,id)
	return record,value,err
}

func (s *Store) List(ctx context.Context) ([]Record,error) {
	rows,err:=s.DB.QueryContext(ctx,`SELECT id,name,format,enabled,expires_at,created_at,updated_at,entries_mode FROM subscriptions ORDER BY created_at,id`)
	if err!=nil{return nil,err}
	items:=make([]Record,0)
	for rows.Next(){
		var v Record;var enabled int;var expires sql.NullString
		if err:=rows.Scan(&v.ID,&v.Name,&v.Format,&enabled,&expires,&v.CreatedAt,&v.UpdatedAt,&v.EntriesMode);err!=nil{rows.Close();return nil,err}
		v.Enabled=enabled==1
		if expires.Valid{v.ExpiresAt=&expires.String}
		items=append(items,v)
	}
	if err:=rows.Err();err!=nil{rows.Close();return nil,err}
	if err:=rows.Close();err!=nil{return nil,err}
	// Load child rows only after closing the parent cursor. The SQLite pool is
	// intentionally single-connection, so nested queries while iterating would deadlock.
	for index:=range items {
		if err:=s.loadSelection(ctx,&items[index]);err!=nil{return nil,err}
	}
	return items,nil
}

func (s *Store) Get(ctx context.Context,id string) (Record,error) {
	var v Record;var enabled int;var expires sql.NullString
	err:=s.DB.QueryRowContext(ctx,`SELECT id,name,format,enabled,expires_at,created_at,updated_at,entries_mode FROM subscriptions WHERE id=?`,id).Scan(&v.ID,&v.Name,&v.Format,&enabled,&expires,&v.CreatedAt,&v.UpdatedAt,&v.EntriesMode)
	if err!=nil{return v,err};v.Enabled=enabled==1;if expires.Valid{v.ExpiresAt=&expires.String};if err:=s.loadSelection(ctx,&v);err!=nil{return v,err};return v,nil
}

func (s *Store) LookupToken(ctx context.Context,value string) (Record,error) {
	sum:=sha256.Sum256([]byte(value))
	hash:=hex.EncodeToString(sum[:])
	var v Record;var enabled int;var expires sql.NullString
	err:=s.DB.QueryRowContext(ctx,`SELECT id,name,format,enabled,expires_at,created_at,updated_at,entries_mode FROM subscriptions WHERE token_hash=? AND enabled=1 AND (expires_at IS NULL OR expires_at>CURRENT_TIMESTAMP)`,hash).Scan(&v.ID,&v.Name,&v.Format,&enabled,&expires,&v.CreatedAt,&v.UpdatedAt,&v.EntriesMode)
	if err!=nil{return v,err};v.Enabled=enabled==1;if expires.Valid{v.ExpiresAt=&expires.String};if err:=s.loadSelection(ctx,&v);err!=nil{return v,err};return v,nil
}

func (s *Store) Rotate(ctx context.Context,id string) (string,error) {
	value,hash,err:=token();if err!=nil{return "",err}
	result,err:=s.DB.ExecContext(ctx,`UPDATE subscriptions SET token_hash=?,updated_at=CURRENT_TIMESTAMP WHERE id=? AND enabled=1`,hash,id)
	if err!=nil{return "",err};count,_:=result.RowsAffected();if count==0{return "",sql.ErrNoRows}
	return value,nil
}

func (s *Store) Revoke(ctx context.Context,id string) error {
	result,err:=s.DB.ExecContext(ctx,`UPDATE subscriptions SET enabled=0,updated_at=CURRENT_TIMESTAMP WHERE id=? AND enabled=1`,id)
	if err!=nil{return err};count,_:=result.RowsAffected();if count==0{return sql.ErrNoRows};return nil
}


// loadSelection loads explicit entry IDs in their configured order. "all" remains
// backward compatible with subscriptions created before selection was introduced.
func (s *Store) loadSelection(ctx context.Context, record *Record) error {
	if record.EntriesMode == "" { record.EntriesMode = "all" }
	record.SelectedEntryIDs = []string{}
	record.SelectedEntryNames = map[string]string{}
	if record.EntriesMode != "selected" { return nil }
	rows, err := s.DB.QueryContext(ctx, `SELECT entry_id,display_name FROM subscription_entries WHERE subscription_id=? ORDER BY sort_order,entry_id`, record.ID)
	if err != nil { return err }
	defer rows.Close()
	for rows.Next() { var id, displayName string; if err := rows.Scan(&id,&displayName); err != nil { return err }; record.SelectedEntryIDs = append(record.SelectedEntryIDs,id); if displayName != "" { record.SelectedEntryNames[id] = displayName } }
	return rows.Err()
}

// SetEntries replaces a subscription's selected client entries atomically.
// An empty selection is allowed but intentionally produces an unavailable subscription.
func (s *Store) SetEntries(ctx context.Context, id string, entryIDs []string) error {
	return s.SetEntriesWithNames(ctx,id,entryIDs,nil)
}

// SetEntriesWithNames atomically persists the selected order and optional stable display aliases.
func (s *Store) SetEntriesWithNames(ctx context.Context, id string, entryIDs []string, displayNames map[string]string) error {
	tx, err := s.DB.BeginTx(ctx,nil); if err != nil { return err }; defer tx.Rollback()
	var exists int
	if err=tx.QueryRowContext(ctx,`SELECT COUNT(*) FROM subscriptions WHERE id=? AND enabled=1`,id).Scan(&exists);err!=nil{return err}
	if exists==0{return sql.ErrNoRows}
	seen:=map[string]bool{}
	for _,entryID:=range entryIDs {
		entryID=strings.TrimSpace(entryID)
		if entryID=="" || seen[entryID] { return fmt.Errorf("entry IDs must be non-empty and unique") }
		seen[entryID]=true
		var count int
		if err=tx.QueryRowContext(ctx,`SELECT COUNT(*) FROM client_entries WHERE id=?`,entryID).Scan(&count);err!=nil{return err}
		if count==0{return fmt.Errorf("client entry %q does not exist",entryID)}
	}
	if _,err=tx.ExecContext(ctx,`DELETE FROM subscription_entries WHERE subscription_id=?`,id);err!=nil{return err}
	for index,entryID:=range entryIDs {
		entryID = strings.TrimSpace(entryID)
		displayName := strings.TrimSpace(displayNames[entryID])
		if len(displayName) > 64 { return fmt.Errorf("subscription display name for entry %q exceeds 64 characters",entryID) }
		if strings.ContainsAny(displayName, "\\r\\n\\x00") { return fmt.Errorf("subscription display name for entry %q contains invalid characters",entryID) }
		if _,err=tx.ExecContext(ctx,`INSERT INTO subscription_entries(subscription_id,entry_id,sort_order,display_name) VALUES(?,?,?,?)`,id,entryID,index,displayName);err!=nil{return err}
	}
	if _,err=tx.ExecContext(ctx,`UPDATE subscriptions SET entries_mode='selected',updated_at=CURRENT_TIMESTAMP WHERE id=?`,id);err!=nil{return err}
	return tx.Commit()
}

// UseAllEntries restores dynamic inclusion of every enabled client entry.
func (s *Store) UseAllEntries(ctx context.Context,id string) error {
	tx,err:=s.DB.BeginTx(ctx,nil);if err!=nil{return err};defer tx.Rollback()
	result,err:=tx.ExecContext(ctx,`UPDATE subscriptions SET entries_mode='all',updated_at=CURRENT_TIMESTAMP WHERE id=? AND enabled=1`,id)
	if err!=nil{return err};count,_:=result.RowsAffected();if count==0{return sql.ErrNoRows}
	if _,err=tx.ExecContext(ctx,`DELETE FROM subscription_entries WHERE subscription_id=?`,id);err!=nil{return err}
	return tx.Commit()
}
