package httpapi

import (
	"fmt"
	"net/http"

	"github.com/ztesfyfi/SingBox-Manager/backend/internal/node"
	"github.com/ztesfyfi/SingBox-Manager/backend/internal/singbox"
)

func (a *API) checkGeneratedRealityConfig(w http.ResponseWriter,r *http.Request){
	inbounds,err:=a.nodesRepository().ListInbounds(r.Context())
	if err!=nil{writeJSON(w,500,map[string]string{"error":"unable to load inbounds"});return}
	entries,err:=a.nodesRepository().ListEntries(r.Context())
	if err!=nil{writeJSON(w,500,map[string]string{"error":"unable to load client entries"});return}
	generated:=make([]any,0,len(inbounds));activeCount:=0
	for _,in:=range inbounds{
		if !in.Enabled{continue}
		if in.Protocol!="vless"||in.Transport!="tcp"||in.Security!="reality"{writeJSON(w,422,map[string]string{"error":fmt.Sprintf("inbound %q uses a protocol/security mode not supported by the REALITY config builder",in.Name)});return}
		var secret struct{PrivateKey string `json:"private_key"`;PublicKey string `json:"public_key"`;ShortID string `json:"short_id"`;HandshakeServer string `json:"handshake_server"`;HandshakePort uint16 `json:"handshake_port"`}
		if err:=a.nodesRepository().GetInboundSecret(r.Context(),in.ID,&secret);err!=nil{writeJSON(w,422,map[string]string{"error":fmt.Sprintf("inbound %q has no readable REALITY credentials",in.Name)});return}
		users:=make([]singbox.VLESSUser,0)
		for _,entry:=range entries{
			if !entry.Enabled||entry.InboundID!=in.ID{continue}
			var clientSecret struct{UUID string `json:"uuid"`}
			if err:=a.nodesRepository().GetEntrySecret(r.Context(),entry.ID,&clientSecret);err!=nil{writeJSON(w,422,map[string]string{"error":fmt.Sprintf("client entry %q has no readable UUID",entry.Name)});return}
			users=append(users,singbox.VLESSUser{Name:entry.Name,UUID:clientSecret.UUID})
		}
		if len(users)==0{writeJSON(w,422,map[string]string{"error":fmt.Sprintf("inbound %q has no enabled client entries",in.Name)});return}
		built,err:=singbox.BuildVLESSRealityInbound(singbox.RealityInboundOptions{
			Tag:"inbound-"+in.ID,Listen:in.ListenAddress,ListenPort:in.ListenPort,
			HandshakeServer:secret.HandshakeServer,HandshakePort:secret.HandshakePort,Users:users,
			Credentials:singbox.RealityCredentials{PrivateKey:secret.PrivateKey,PublicKey:secret.PublicKey,ShortID:secret.ShortID},
		})
		if err!=nil{writeJSON(w,422,map[string]string{"error":fmt.Sprintf("inbound %q failed config validation: %v",in.Name,err)});return}
		generated=append(generated,built);activeCount++
	}
	if activeCount==0{writeJSON(w,422,map[string]string{"error":"no enabled VLESS REALITY inbound is available"});return}
	config,err:=singbox.MarshalConfig(map[string]any{
		"log":map[string]any{"level":"info"},
		"inbounds":generated,
		"outbounds":[]any{map[string]any{"type":"direct","tag":"direct"}},
	})
	if err!=nil{writeJSON(w,500,map[string]string{"error":"unable to serialize generated config"});return}
	output,err:=a.singbox.CheckConfig(r.Context(),config)
	if err!=nil{writeJSON(w,422,map[string]any{"valid":false,"inbounds":activeCount,"output":output,"error":"installed sing-box rejected generated config or is unavailable"});return}
	writeJSON(w,200,map[string]any{"valid":true,"inbounds":activeCount,"output":output})
}

// Keep repository access centralized on the authenticated API instance.
func(a *API)nodesRepository()*node.Repository{return a.nodes}
