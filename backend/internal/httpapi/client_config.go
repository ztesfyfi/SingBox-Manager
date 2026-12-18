package httpapi

import (
	"database/sql"
	"net/http"
	"strings"

	"github.com/ztesfyfi/SingBox-Manager/backend/internal/singbox"
)

func(a *nodeAPI)exportSingBoxClient(w http.ResponseWriter,r *http.Request){
	id:=strings.TrimSpace(r.PathValue("id"));if id==""{writeJSON(w,400,map[string]string{"error":"client entry id required"});return}
	entry,err:=a.repo.GetEntry(r.Context(),id);if err!=nil{if err==sql.ErrNoRows{writeJSON(w,404,map[string]string{"error":"client entry not found"});return};writeJSON(w,500,map[string]string{"error":"unable to load client entry"});return}
	if !entry.Enabled{writeJSON(w,409,map[string]string{"error":"client entry is disabled"});return}
	if entry.Protocol!="vless"||entry.Transport!="tcp"||(entry.Security!="reality"&&entry.Security!="tls"){writeJSON(w,409,map[string]string{"error":"sing-box export currently supports VLESS TCP REALITY and TLS entries"});return}
	inbound,err:=a.repo.GetInbound(r.Context(),entry.InboundID);if err!=nil{writeJSON(w,409,map[string]string{"error":"referenced inbound is unavailable"});return}
	if !inbound.Enabled{writeJSON(w,409,map[string]string{"error":"referenced inbound is disabled"});return}
	var clientSecret struct{UUID string `json:"uuid"`}
	if err=a.repo.GetEntrySecret(r.Context(),entry.ID,&clientSecret);err!=nil{writeJSON(w,409,map[string]string{"error":"client UUID is unavailable"});return}
	var outbound map[string]any
	if entry.Security == "reality" {
		var serverSecret struct{PublicKey string `json:"public_key"`;ShortID string `json:"short_id"`;HandshakeServer string `json:"handshake_server"`}
		if err=a.repo.GetInboundSecret(r.Context(),inbound.ID,&serverSecret);err!=nil{writeJSON(w,409,map[string]string{"error":"REALITY public credentials are unavailable"});return}
		outbound,err=singbox.BuildVLESSRealityClient(singbox.RealityClientOptions{
			Tag:entry.Name,Server:entry.EndpointHost,ServerPort:entry.EndpointPort,
			ServerName:serverSecret.HandshakeServer,UUID:clientSecret.UUID,
			PublicKey:serverSecret.PublicKey,ShortID:serverSecret.ShortID,
		})
	} else {
		outbound,err=singbox.BuildVLESSTLSClient(singbox.TLSClientOptions{
			Tag:entry.Name,Server:entry.EndpointHost,ServerPort:entry.EndpointPort,
			ServerName:entry.EndpointHost,UUID:clientSecret.UUID,
		})
	}
	if err!=nil{writeJSON(w,422,map[string]string{"error":"unable to build client outbound: "+err.Error()});return}
	config,err:=singbox.MarshalConfig(map[string]any{"outbounds":[]any{outbound}})
	if err!=nil{writeJSON(w,500,map[string]string{"error":"unable to serialize client config"});return}
	writeJSON(w,200,map[string]any{"entry_id":entry.ID,"format":"sing-box-outbound-json","config":string(config)})
}
