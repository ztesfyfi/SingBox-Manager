package node

import (
	"context"
	"database/sql"
	"encoding/json"
	"fmt"
	"strings"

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
	return r.saveInbound(ctx, v, nil)
}

func (r *Repository) SaveInboundVersioned(ctx context.Context, v Inbound, expectedVersion int64) error {
	if expectedVersion < 0 { return fmt.Errorf("expected config version cannot be negative") }
	return r.saveInbound(ctx, v, &expectedVersion)
}

func (r *Repository) saveInbound(ctx context.Context, v Inbound, expectedVersion *int64) error {
	tx,err:=r.DB.BeginTx(ctx,nil); if err!=nil{return err}; defer tx.Rollback()
	var currentVersion int64
	var currentProtocol, currentTransport, currentSecurity string
	lookupErr := tx.QueryRowContext(ctx, `SELECT config_version,protocol,transport,security FROM inbounds WHERE id=?`, v.ID).Scan(&currentVersion,&currentProtocol,&currentTransport,&currentSecurity)
	if lookupErr == nil {
		if expectedVersion != nil && *expectedVersion != currentVersion { return fmt.Errorf("inbound changed since it was loaded; refresh and retry") }
		if currentProtocol != v.Protocol || currentTransport != v.Transport || currentSecurity != v.Security {
			return fmt.Errorf("inbound protocol, transport and security are immutable; create a new inbound instead")
		}
	} else if lookupErr != sql.ErrNoRows { return lookupErr
	} else if expectedVersion != nil && *expectedVersion != 0 { return fmt.Errorf("inbound no longer exists; refresh and retry") }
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
	// Existing entries remain bound to their original inbound. Moving one can
	// silently change protocol/security semantics while retaining its UUID.
	var originalInboundID string
	lookupErr := tx.QueryRowContext(ctx,"SELECT inbound_id FROM client_entries WHERE id=?",v.ID).Scan(&originalInboundID)
	if lookupErr == nil && originalInboundID != v.InboundID {
		return fmt.Errorf("client entry cannot be moved to a different inbound; create a new entry instead")
	}
	if lookupErr != nil && lookupErr != sql.ErrNoRows { return lookupErr }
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


type EntryLimits struct {
	ExpectedSettingsJSON string
	Global int
	Reality int
	CDN int
	TLS int
}

// SaveGeneratedBatch persists a preview-approved batch and its UUID secrets in
// one SQLite transaction. Quotas are re-counted inside the write transaction.
func (r *Repository) SaveGeneratedBatch(ctx context.Context, entries []ClientEntry, uuids []string, limits EntryLimits) error {
	if len(entries)==0 { return nil }
	if len(entries)!=len(uuids) { return fmt.Errorf("generated entries and UUIDs must have matching lengths") }
	if err:=r.requireKey();err!=nil{return err}
	for name,value:=range map[string]int{"global":limits.Global,"reality":limits.Reality,"cdn":limits.CDN,"tls":limits.TLS} {
		if value<0 { return fmt.Errorf("%s entry limit cannot be negative",name) }
	}
	tx,err:=r.DB.BeginTx(ctx,nil);if err!=nil{return err};defer tx.Rollback()
	if limits.ExpectedSettingsJSON!="" { var currentSettings string; if err:=tx.QueryRowContext(ctx,`SELECT value FROM settings WHERE key=?`,"entry_generator_settings").Scan(&currentSettings);err!=nil{return err};if currentSettings!=limits.ExpectedSettingsJSON{return fmt.Errorf("generator settings changed after preview")} }
	rows,err:=tx.QueryContext(ctx,`SELECT fingerprint,security,category_tags FROM client_entries`)
	if err!=nil{return err}
	fingerprints:=map[string]bool{}
	categoryFingerprints:=map[string]map[string]bool{"reality":{},"cdn":{},"tls":{}}
	for rows.Next(){
		var fp,security,tagsRaw string
		if err:=rows.Scan(&fp,&security,&tagsRaw);err!=nil{rows.Close();return err}
		fingerprints[fp]=true
		cats:=[]string{}
		if security=="reality"{cats=append(cats,"reality")}
		if security=="tls"{cats=append(cats,"tls")}
		var tags []string
		if err:=json.Unmarshal([]byte(tagsRaw),&tags);err!=nil{rows.Close();return fmt.Errorf("decode stored entry categories: %w",err)}
		for _,tag:=range tags{if strings.EqualFold(strings.TrimSpace(tag),"cdn"){cats=append(cats,"cdn")}}
		for _,cat:=range cats{categoryFingerprints[cat][fp]=true}
	}
	if err:=rows.Err();err!=nil{rows.Close();return err};rows.Close()
	counts:=map[string]int{"reality":len(categoryFingerprints["reality"]),"cdn":len(categoryFingerprints["cdn"]),"tls":len(categoryFingerprints["tls"])}
	for index,entry:=range entries{
		if fingerprints[entry.Fingerprint]{return fmt.Errorf("generated entry %q already exists",entry.Fingerprint)}
		if limits.Global==0||len(fingerprints)>=limits.Global{return fmt.Errorf("global entry limit reached while applying generated batch")}
		var inbound Inbound;var port,enabled,ipv6 int
		err=tx.QueryRowContext(ctx,`SELECT id,name,protocol,transport,security,listen_address,listen_port,enabled,config_version,ipv6_only FROM inbounds WHERE id=?`,entry.InboundID).Scan(&inbound.ID,&inbound.Name,&inbound.Protocol,&inbound.Transport,&inbound.Security,&inbound.ListenAddress,&port,&enabled,&inbound.ConfigVersion,&ipv6)
		if err!=nil{return err};inbound.ListenPort=uint16(port);inbound.Enabled=enabled==1;inbound.IPv6Only=ipv6==1
		if !inbound.Enabled{return fmt.Errorf("generated entry inbound %q is disabled",entry.InboundID)}
		if err=entry.ValidateFor(inbound);err!=nil{return err}
		if !validUUIDValue(uuids[index]){return fmt.Errorf("generated entry %q has an invalid UUID",entry.ID)}
		cats:=[]string{}
		if entry.Security=="reality"{cats=append(cats,"reality")}
		if entry.Security=="tls"{cats=append(cats,"tls")}
		for _,tag:=range entry.CategoryTags{if strings.EqualFold(strings.TrimSpace(tag),"cdn"){cats=append(cats,"cdn")}}
		for _,cat:=range cats{
			limit:=limits.Reality;if cat=="cdn"{limit=limits.CDN};if cat=="tls"{limit=limits.TLS}
			if limit==0||counts[cat]>=limit{return fmt.Errorf("%s category limit reached while applying generated batch",cat)}
		}
		categoryJSON,err:=json.Marshal(entry.CategoryTags);if err!=nil{return err}
		_,err=tx.ExecContext(ctx,`INSERT INTO client_entries(id,inbound_id,name,endpoint_host,endpoint_port,protocol,transport,security,client_config_json,template_id,fingerprint,enabled,sort_order,category_tags) VALUES(?,?,?,?,?,?,?,?, '{}',?,?,?,?,?)`,
			entry.ID,entry.InboundID,entry.Name,entry.EndpointHost,entry.EndpointPort,entry.Protocol,entry.Transport,entry.Security,entry.TemplateID,entry.Fingerprint,1,entry.SortOrder,string(categoryJSON))
		if err!=nil{return err}
		plain,err:=json.Marshal(map[string]string{"uuid":uuids[index]});if err!=nil{return err}
		encrypted,err:=secretbox.Encrypt(r.masterKey,plain,[]byte("entry:"+entry.ID));if err!=nil{return err}
		if _,err=tx.ExecContext(ctx,`INSERT INTO client_entry_secrets(entry_id,encrypted_payload) VALUES(?,?)`,entry.ID,encrypted);err!=nil{return err}
		fingerprints[entry.Fingerprint]=true
		for _,cat:=range cats{if !categoryFingerprints[cat][entry.Fingerprint]{categoryFingerprints[cat][entry.Fingerprint]=true;counts[cat]++}}
	}
	return tx.Commit()
}

func validUUIDValue(value string) bool {
	if len(value)!=36 { return false }
	for index,ch:=range value {
		if index==8||index==13||index==18||index==23 { if ch!='-' { return false };continue }
		if !((ch>='0'&&ch<='9')||(ch>='a'&&ch<='f')||(ch>='A'&&ch<='F')) { return false }
	}
	return true
}

func boolInt(v bool) int { if v{return 1};return 0 }
