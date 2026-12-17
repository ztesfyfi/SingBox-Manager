package node

import (
	"context"
	"database/sql"
)

func(r *Repository)GetEntry(ctx context.Context,id string)(ClientEntry,error){
	var v ClientEntry;var port,enabled int
	err:=r.DB.QueryRowContext(ctx,`SELECT id,inbound_id,name,endpoint_host,endpoint_port,protocol,transport,security,template_id,fingerprint,enabled,sort_order FROM client_entries WHERE id=?`,id).Scan(&v.ID,&v.InboundID,&v.Name,&v.EndpointHost,&port,&v.Protocol,&v.Transport,&v.Security,&v.TemplateID,&v.Fingerprint,&enabled,&v.SortOrder)
	if err!=nil{return v,err}
	v.EndpointPort=uint16(port);v.Enabled=enabled==1
	return v,nil
}

var _ = sql.ErrNoRows
