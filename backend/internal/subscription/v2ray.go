package subscription

import (
	"context"
	"encoding/base64"
	"fmt"
	"net"
	"net/url"
	"strconv"
	"strings"

	"github.com/ztesfyfi/SingBox-Manager/backend/internal/node"
	"github.com/ztesfyfi/SingBox-Manager/backend/internal/singbox"
)

func BuildV2RayBase64(ctx context.Context,repo *node.Repository,manager *singbox.Manager)([]byte,error) {
	if repo==nil||manager==nil{return nil,fmt.Errorf("node repository and sing-box manager are required")}
	managed,err:=singbox.BuildManagedConfig(ctx,repo)
	if err!=nil{return nil,fmt.Errorf("managed server configuration is not ready: %w",err)}
	if output,err:=manager.CheckConfig(ctx,managed);err!=nil{return nil,fmt.Errorf("managed server configuration failed sing-box validation: %w: %s",err,output)}
	inbounds,err:=repo.ListInbounds(ctx);if err!=nil{return nil,err}
	byID:=make(map[string]node.Inbound,len(inbounds))
	for _,in:=range inbounds{byID[in.ID]=in}
	entries,err:=repo.ListEntries(ctx);if err!=nil{return nil,err}
	uris:=make([]string,0,len(entries))
	for _,entry:=range entries{
		if !entry.Enabled{continue}
		inbound,ok:=byID[entry.InboundID]
		if !ok||!inbound.Enabled{continue}
		if entry.Protocol!="vless"||entry.Transport!="tcp"||(entry.Security!="reality"&&entry.Security!="tls"){continue}
		var clientSecret struct{UUID string `json:"uuid"`}
		if err:=repo.GetEntrySecret(ctx,entry.ID,&clientSecret);err!=nil{return nil,fmt.Errorf("entry %q has no valid client UUID",entry.ID)}
		query:=url.Values{"encryption":[]string{"none"},"type":[]string{"tcp"}}
		if entry.Security=="reality"{
			var serverSecret struct{
				PublicKey string `json:"public_key"`
				ShortID string `json:"short_id"`
				HandshakeServer string `json:"handshake_server"`
			}
			if err:=repo.GetInboundSecret(ctx,inbound.ID,&serverSecret);err!=nil{return nil,fmt.Errorf("inbound %q has no REALITY public parameters",inbound.ID)}
			query.Set("security","reality")
			query.Set("sni",serverSecret.HandshakeServer)
			query.Set("fp","chrome")
			query.Set("pbk",serverSecret.PublicKey)
			query.Set("sid",serverSecret.ShortID)
		}else{
			query.Set("security","tls")
			query.Set("sni",entry.EndpointHost)
			query.Set("fp","chrome")
		}
		host:=net.JoinHostPort(entry.EndpointHost,strconv.Itoa(int(entry.EndpointPort)))
		link:=url.URL{Scheme:"vless",User:url.User(clientSecret.UUID),Host:host,RawQuery:query.Encode(),Fragment:entry.Name}
		uris=append(uris,link.String())
	}
	if len(uris)==0{return nil,fmt.Errorf("no enabled, validated VLESS entries are available for this subscription")}
	payload:=strings.Join(uris,"\n")
	return []byte(base64.StdEncoding.EncodeToString([]byte(payload))),nil
}
