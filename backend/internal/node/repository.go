package node

import (
	"context"
	"database/sql"
	"encoding/json"
	"fmt"

	"github.com/ztesfyfi/SingBox-Manager/backend/internal/secretbox"
)

type Repository struct { DB *sql.DB; masterKey []byte }

func NewRepository(db *sql.DB) *Repository { return NewRepositoryWithKey(db, nil) }

func NewRepositoryWithKey(db *sql.DB, key []byte) *Repository {
	return &Repository{DB: db, masterKey: append([]byte(nil), key...)}
}

func (r *Repository) requireKey() error {
	if len(r.masterKey) != 32 { return fmt.Errorf("master encryption key is unavailable") }
	return nil
}

func (r *Repository) ListInbounds(ctx context.Context) ([]Inbound, error) {
	rows, err := r.DB.QueryContext(ctx, `SELECT id,name,protocol,transport,security,listen_address,listen_port,enabled,config_version,ipv6_only FROM inbounds ORDER BY created_at,id`)
	if err != nil { return nil, err }; defer rows.Close()
	items := make([]Inbound,0)
	for rows.Next() {
		var v Inbound; var port, enabled, ipv6Only int
		if err := rows.Scan(&v.ID,&v.Name,&v.Protocol,&v.Transport,&v.Security,&v.ListenAddress,&port,&enabled,&v.ConfigVersion,&ipv6Only); err != nil { return nil,err }
		v.ListenPort=uint16(port); v.Enabled=enabled==1; v.IPv6Only=ipv6Only==1; items=append(items,v)
	}
	return items, rows.Err()
}

func (r *Repository) GetInbound(ctx context.Context, id string) (Inbound,error) {
	var v Inbound; var port,enabled,ipv6Only int
	err:=r.DB.QueryRowContext(ctx,`SELECT id,name,protocol,transport,security,listen_address,listen_port,enabled,config_version,ipv6_only FROM inbounds WHERE id=?`,id).Scan(&v.ID,&v.Name,&v.Protocol,&v.Transport,&v.Security,&v.ListenAddress,&port,&enabled,&v.ConfigVersion,&ipv6Only)
	if err != nil { return v,err }
	v.ListenPort=uint16(port); v.Enabled=enabled==1; v.IPv6Only=ipv6Only==1
	return v,nil
}

func (r *Repository) SaveInbound(ctx context.Context, v Inbound) error {
	tx,err:=r.DB.BeginTx(ctx,nil); if err!=nil{return err}; defer tx.Rollback()
	rows,err:=tx.QueryContext(ctx,`SELECT id,name,protocol,transport,security,listen_address,listen_port,enabled,config_version,ipv6_only FROM inbounds WHERE id<>?`,v.ID)
	if err!=nil{return err}
	existing:=make([]Inbound,0)
	for rows.Next(){var x Inbound;var p,e,ipv6 int;if err=rows.Scan(&x.ID,&x.Name,&x.Protocol,&x.Transport,&x.Security,&x.ListenAddress,&p,&e,&x.ConfigVersion,&ipv6);err!=nil{rows.Close();return err};x.ListenPort=uint16(p);x.Enabled=e==1;x.IPv6Only=ipv6==1;existing=append(existing,x)}
	if err=rows.Err();err!=nil{rows.Close();return err}; rows.Close()
	if err=CheckPortConflicts(v,existing);err!=nil{return err}
	var incompatible int
	if err=tx.QueryRowContext(ctx,`SELECT COUNT(*) FROM client_entries WHERE inbound_id=? AND (protocol<>? OR transport<>? OR security<>?)`,v.ID,v.Protocol,v.Transport,v.Security).Scan(&incompatible);err!=nil{return err}
	if incompatible>0{return fmt.Errorf("inbound protocol, transport or security cannot change while linked client entries use the previous settings")}
	_,err=tx.ExecContext(ctx,`INSERT INTO inbounds(id,name,protocol,transport,security,listen_address,listen_port,config_json,enabled,config_version,ipv6_only) VALUES(?,?,?,?,?,?,?,'{}',?,1,?)
	ON CONFLICT(id) DO UPDATE SET name=excluded.name,protocol=excluded.protocol,transport=excluded.transport,security=excluded.security,listen_address=excluded.listen_address,listen_port=excluded.listen_port,enabled=excluded.enabled,ipv6_only=excluded.ipv6_only,config_version=inbounds.config_version+1,updated_at=CURRENT_TIMESTAMP`,
		v.ID,v.Name,v.Protocol,v.Transport,v.Security,v.ListenAddress,v.ListenPort,boolInt(v.Enabled),boolInt(v.IPv6Only))
	if err!=nil{return err}; return tx.Commit()
}

func (r *Repository) DeleteInbound(ctx context.Context,id string) error {
	res,err:=r.DB.ExecContext(ctx,`DELETE FROM inbounds WHERE id=? AND NOT EXISTS(SELECT 1 FROM client_entries WHERE inbound_id=?)`,id,id)
	if err!=nil{return err}; n,_:=res.RowsAffected(); if n==0{return fmt.Errorf("inbound not found or still referenced by client entries")};return nil
}

func (r *Repository) ListEntries(ctx context.Context) ([]ClientEntry,error) {
	rows,err:=r.DB.QueryContext(ctx,`SELECT id,inbound_id,name,endpoint_host,endpoint_port,protocol,transport,security,template_id,fingerprint,enabled,sort_order,category_tags FROM client_entries ORDER BY sort_order,id`)
	if err!=nil{return nil,err};defer rows.Close();items:=make([]ClientEntry,0)
	for rows.Next(){var v ClientEntry;var p,e int;var tags string;if err:=rows.Scan(&v.ID,&v.InboundID,&v.Name,&v.EndpointHost,&p,&v.Protocol,&v.Transport,&v.Security,&v.TemplateID,&v.Fingerprint,&e,&v.SortOrder,&tags);err!=nil{return nil,err};v.EndpointPort=uint16(p);v.Enabled=e==1;if err:=json.Unmarshal([]byte(tags),&v.CategoryTags);err!=nil{return nil,fmt.Errorf("decode entry category tags: %w",err)};items=append(items,v)}
	return items,rows.Err()
}

func (r *Repository) SaveEntry(ctx context.Context,v ClientEntry) error {
	tx,err:=r.DB.BeginTx(ctx,nil);if err!=nil{return err};defer tx.Rollback()
	var in Inbound;var port,enabled,ipv6 int
	err=tx.QueryRowContext(ctx,`SELECT id,name,protocol,transport,security,listen_address,listen_port,enabled,config_version,ipv6_only FROM inbounds WHERE id=?`,v.InboundID).Scan(&in.ID,&in.Name,&in.Protocol,&in.Transport,&in.Security,&in.ListenAddress,&port,&enabled,&in.ConfigVersion,&ipv6)
	if err!=nil{return err};in.ListenPort=uint16(port);in.Enabled=enabled==1;in.IPv6Only=ipv6==1
	if err=v.ValidateFor(in);err!=nil{return err}
	categoryJSON,marshalErr:=json.Marshal(v.CategoryTags);if marshalErr!=nil{return marshalErr}
	_,err=tx.ExecContext(ctx,`INSERT INTO client_entries(id,inbound_id,name,endpoint_host,endpoint_port,protocol,transport,security,client_config_json,template_id,fingerprint,enabled,sort_order,category_tags) VALUES(?,?,?,?,?,?,?,?, '{}',?,?,?,?,?)
	ON CONFLICT(id) DO UPDATE SET inbound_id=excluded.inbound_id,name=excluded.name,endpoint_host=excluded.endpoint_host,endpoint_port=excluded.endpoint_port,protocol=excluded.protocol,transport=excluded.transport,security=excluded.security,template_id=excluded.template_id,fingerprint=excluded.fingerprint,enabled=excluded.enabled,sort_order=excluded.sort_order,category_tags=excluded.category_tags,updated_at=CURRENT_TIMESTAMP`,
		v.ID,v.InboundID,v.Name,v.EndpointHost,v.EndpointPort,v.Protocol,v.Transport,v.Security,v.TemplateID,v.Fingerprint,boolInt(v.Enabled),v.SortOrder,string(categoryJSON))
	if err!=nil{return err};return tx.Commit()
}

func (r *Repository) DeleteEntry(ctx context.Context,id string) error {
	res,err:=r.DB.ExecContext(ctx,`DELETE FROM client_entries WHERE id=?`,id);if err!=nil{return err};n,_:=res.RowsAffected();if n==0{return sql.ErrNoRows};return nil
}

// SaveInboundSecret encrypts a JSON payload and binds it cryptographically to this inbound ID.
func (r *Repository) SaveInboundSecret(ctx context.Context, id string, payload any) error {
	return r.saveSecret(ctx, "inbound_secrets", "inbound_id", "inbound:"+id, id, payload, "inbounds")
}

// SaveEntrySecret encrypts a JSON payload and binds it cryptographically to this entry ID.
func (r *Repository) SaveEntrySecret(ctx context.Context, id string, payload any) error {
	return r.saveSecret(ctx, "client_entry_secrets", "entry_id", "entry:"+id, id, payload, "client_entries")
}

func (r *Repository) saveSecret(ctx context.Context, table, idColumn, aad, id string, payload any, parentTable string) error {
	if err := r.requireKey(); err != nil { return err }
	plain, err := json.Marshal(payload); if err != nil { return fmt.Errorf("encode secret payload: %w", err) }
	encrypted, err := secretbox.Encrypt(r.masterKey, plain, []byte(aad)); if err != nil { return fmt.Errorf("encrypt secret payload: %w", err) }
	tx, err := r.DB.BeginTx(ctx,nil); if err != nil { return err }; defer tx.Rollback()
	var exists int
	if err = tx.QueryRowContext(ctx,"SELECT COUNT(*) FROM "+parentTable+" WHERE id=?",id).Scan(&exists); err != nil { return err }
	if exists == 0 { return sql.ErrNoRows }
	query := "INSERT INTO "+table+"("+idColumn+",encrypted_payload) VALUES(?,?) ON CONFLICT("+idColumn+") DO UPDATE SET encrypted_payload=excluded.encrypted_payload,updated_at=CURRENT_TIMESTAMP"
	if _,err=tx.ExecContext(ctx,query,id,encrypted);err!=nil{return err}
	return tx.Commit()
}

func (r *Repository) GetInboundSecret(ctx context.Context,id string,dst any) error {
	return r.getSecret(ctx,"inbound_secrets","inbound_id","inbound:"+id,id,dst)
}

func (r *Repository) GetEntrySecret(ctx context.Context,id string,dst any) error {
	return r.getSecret(ctx,"client_entry_secrets","entry_id","entry:"+id,id,dst)
}

func (r *Repository) getSecret(ctx context.Context,table,idColumn,aad,id string,dst any) error {
	if err:=r.requireKey();err!=nil{return err}
	var encrypted string
	if err:=r.DB.QueryRowContext(ctx,"SELECT encrypted_payload FROM "+table+" WHERE "+idColumn+"=?",id).Scan(&encrypted);err!=nil{return err}
	plain,err:=secretbox.Decrypt(r.masterKey,encrypted,[]byte(aad));if err!=nil{return fmt.Errorf("decrypt stored secret: %w",err)}
	if err=json.Unmarshal(plain,dst);err!=nil{return fmt.Errorf("decode stored secret: %w",err)}
	return nil
}

func boolInt(v bool) int { if v{return 1};return 0 }
