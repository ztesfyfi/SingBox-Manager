package node

import (
	"context"
	"database/sql"
	"fmt"
)

type Repository struct { DB *sql.DB }

func NewRepository(db *sql.DB) *Repository { return &Repository{DB: db} }

func (r *Repository) ListInbounds(ctx context.Context) ([]Inbound, error) {
	rows, err := r.DB.QueryContext(ctx, `SELECT id,name,protocol,transport,security,listen_address,listen_port,enabled,config_version FROM inbounds ORDER BY created_at,id`)
	if err != nil { return nil, err }; defer rows.Close()
	items := make([]Inbound,0)
	for rows.Next() {
		var v Inbound; var port int; var enabled int
		if err := rows.Scan(&v.ID,&v.Name,&v.Protocol,&v.Transport,&v.Security,&v.ListenAddress,&port,&enabled,&v.ConfigVersion); err != nil { return nil,err }
		v.ListenPort=uint16(port); v.Enabled=enabled==1; items=append(items,v)
	}
	return items, rows.Err()
}

func (r *Repository) GetInbound(ctx context.Context, id string) (Inbound,error) {
	var v Inbound; var port,enabled int
	err:=r.DB.QueryRowContext(ctx,`SELECT id,name,protocol,transport,security,listen_address,listen_port,enabled,config_version FROM inbounds WHERE id=?`,id).Scan(&v.ID,&v.Name,&v.Protocol,&v.Transport,&v.Security,&v.ListenAddress,&port,&enabled,&v.ConfigVersion)
	v.ListenPort=uint16(port); v.Enabled=enabled==1
	return v,err
}

func (r *Repository) SaveInbound(ctx context.Context, v Inbound) error {
	tx,err:=r.DB.BeginTx(ctx,nil); if err!=nil{return err}; defer tx.Rollback()
	rows,err:=tx.QueryContext(ctx,`SELECT id,name,protocol,transport,security,listen_address,listen_port,enabled,config_version FROM inbounds WHERE id<>?`,v.ID)
	if err!=nil{return err}
	existing:=make([]Inbound,0)
	for rows.Next(){var x Inbound;var p,e int;if err=rows.Scan(&x.ID,&x.Name,&x.Protocol,&x.Transport,&x.Security,&x.ListenAddress,&p,&e,&x.ConfigVersion);err!=nil{rows.Close();return err};x.ListenPort=uint16(p);x.Enabled=e==1;existing=append(existing,x)}
	if err=rows.Err();err!=nil{rows.Close();return err}; rows.Close()
	if err=CheckPortConflicts(v,existing);err!=nil{return err}
	var incompatible int
	if err=tx.QueryRowContext(ctx,`SELECT COUNT(*) FROM client_entries WHERE inbound_id=? AND (protocol<>? OR transport<>? OR security<>?)`,v.ID,v.Protocol,v.Transport,v.Security).Scan(&incompatible);err!=nil{return err}
	if incompatible>0{return fmt.Errorf("inbound protocol, transport or security cannot change while linked client entries use the previous settings")}
	_,err=tx.ExecContext(ctx,`INSERT INTO inbounds(id,name,protocol,transport,security,listen_address,listen_port,config_json,enabled,config_version) VALUES(?,?,?,?,?,?,?,'{}',?,1)
	ON CONFLICT(id) DO UPDATE SET name=excluded.name,protocol=excluded.protocol,transport=excluded.transport,security=excluded.security,listen_address=excluded.listen_address,listen_port=excluded.listen_port,enabled=excluded.enabled,config_version=inbounds.config_version+1,updated_at=CURRENT_TIMESTAMP`,
		v.ID,v.Name,v.Protocol,v.Transport,v.Security,v.ListenAddress,v.ListenPort,boolInt(v.Enabled))
	if err!=nil{return err}; return tx.Commit()
}

func (r *Repository) DeleteInbound(ctx context.Context,id string) error {
	res,err:=r.DB.ExecContext(ctx,`DELETE FROM inbounds WHERE id=? AND NOT EXISTS(SELECT 1 FROM client_entries WHERE inbound_id=?)`,id,id)
	if err!=nil{return err}; n,_:=res.RowsAffected(); if n==0{return fmt.Errorf("inbound not found or still referenced by client entries")};return nil
}

func (r *Repository) ListEntries(ctx context.Context) ([]ClientEntry,error) {
	rows,err:=r.DB.QueryContext(ctx,`SELECT id,inbound_id,name,endpoint_host,endpoint_port,protocol,transport,security,template_id,fingerprint,enabled,sort_order FROM client_entries ORDER BY sort_order,id`)
	if err!=nil{return nil,err};defer rows.Close();items:=make([]ClientEntry,0)
	for rows.Next(){var v ClientEntry;var p,e int;if err:=rows.Scan(&v.ID,&v.InboundID,&v.Name,&v.EndpointHost,&p,&v.Protocol,&v.Transport,&v.Security,&v.TemplateID,&v.Fingerprint,&e,&v.SortOrder);err!=nil{return nil,err};v.EndpointPort=uint16(p);v.Enabled=e==1;items=append(items,v)}
	return items,rows.Err()
}

func (r *Repository) SaveEntry(ctx context.Context,v ClientEntry) error {
	in,err:=r.GetInbound(ctx,v.InboundID);if err!=nil{return err}
	if err=v.ValidateFor(in);err!=nil{return err}
	_,err=r.DB.ExecContext(ctx,`INSERT INTO client_entries(id,inbound_id,name,endpoint_host,endpoint_port,protocol,transport,security,client_config_json,template_id,fingerprint,enabled,sort_order) VALUES(?,?,?,?,?,?,?,?, '{}',?,?,?,?)
	ON CONFLICT(id) DO UPDATE SET inbound_id=excluded.inbound_id,name=excluded.name,endpoint_host=excluded.endpoint_host,endpoint_port=excluded.endpoint_port,protocol=excluded.protocol,transport=excluded.transport,security=excluded.security,template_id=excluded.template_id,fingerprint=excluded.fingerprint,enabled=excluded.enabled,sort_order=excluded.sort_order,updated_at=CURRENT_TIMESTAMP`,
		v.ID,v.InboundID,v.Name,v.EndpointHost,v.EndpointPort,v.Protocol,v.Transport,v.Security,v.TemplateID,v.Fingerprint,boolInt(v.Enabled),v.SortOrder)
	return err
}

func (r *Repository) DeleteEntry(ctx context.Context,id string) error {
	res,err:=r.DB.ExecContext(ctx,`DELETE FROM client_entries WHERE id=?`,id);if err!=nil{return err};n,_:=res.RowsAffected();if n==0{return sql.ErrNoRows};return nil
}

func boolInt(v bool) int { if v{return 1};return 0 }
