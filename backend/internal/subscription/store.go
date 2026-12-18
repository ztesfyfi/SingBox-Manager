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
	rows,err:=s.DB.QueryContext(ctx,`SELECT id,name,format,enabled,expires_at,created_at,updated_at FROM subscriptions ORDER BY created_at,id`)
	if err!=nil{return nil,err};defer rows.Close()
	items:=make([]Record,0)
	for rows.Next(){
		var v Record;var enabled int;var expires sql.NullString
		if err:=rows.Scan(&v.ID,&v.Name,&v.Format,&enabled,&expires,&v.CreatedAt,&v.UpdatedAt);err!=nil{return nil,err}
		v.Enabled=enabled==1;if expires.Valid{v.ExpiresAt=&expires.String};items=append(items,v)
	}
	return items,rows.Err()
}

func (s *Store) Get(ctx context.Context,id string) (Record,error) {
	var v Record;var enabled int;var expires sql.NullString
	err:=s.DB.QueryRowContext(ctx,`SELECT id,name,format,enabled,expires_at,created_at,updated_at FROM subscriptions WHERE id=?`,id).Scan(&v.ID,&v.Name,&v.Format,&enabled,&expires,&v.CreatedAt,&v.UpdatedAt)
	if err!=nil{return v,err};v.Enabled=enabled==1;if expires.Valid{v.ExpiresAt=&expires.String};return v,nil
}

func (s *Store) LookupToken(ctx context.Context,value string) (Record,error) {
	sum:=sha256.Sum256([]byte(value))
	hash:=hex.EncodeToString(sum[:])
	var v Record;var enabled int;var expires sql.NullString
	err:=s.DB.QueryRowContext(ctx,`SELECT id,name,format,enabled,expires_at,created_at,updated_at FROM subscriptions WHERE token_hash=? AND enabled=1 AND (expires_at IS NULL OR expires_at>CURRENT_TIMESTAMP)`,hash).Scan(&v.ID,&v.Name,&v.Format,&enabled,&expires,&v.CreatedAt,&v.UpdatedAt)
	if err!=nil{return v,err};v.Enabled=enabled==1;if expires.Valid{v.ExpiresAt=&expires.String};return v,nil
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
