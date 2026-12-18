package mihomo

import (
	"context"
	_ "embed"
	"fmt"
	"strings"

	"github.com/ztesfyfi/SingBox-Manager/backend/internal/node"
	"github.com/ztesfyfi/SingBox-Manager/backend/internal/singbox"
	"gopkg.in/yaml.v3"
)

//go:embed default.yaml
var defaultTemplate []byte

func DefaultTemplate() []byte { return append([]byte(nil),defaultTemplate...) }

func BuildYAML(ctx context.Context,repo *node.Repository,manager *singbox.Manager)([]byte,error){
	if repo==nil||manager==nil{return nil,fmt.Errorf("node repository and sing-box manager are required")}
	managed,err:=singbox.BuildManagedConfig(ctx,repo)
	if err!=nil{return nil,fmt.Errorf("managed server configuration is not ready: %w",err)}
	if output,err:=manager.CheckConfig(ctx,managed);err!=nil{return nil,fmt.Errorf("managed server configuration failed sing-box validation: %w: %s",err,output)}
	inbounds,err:=repo.ListInbounds(ctx);if err!=nil{return nil,err}
	byID:=make(map[string]node.Inbound,len(inbounds));for _,in:=range inbounds{byID[in.ID]=in}
	entries,err:=repo.ListEntries(ctx);if err!=nil{return nil,err}
	proxies:=make([]map[string]any,0,len(entries))
	names:=make([]string,0,len(entries));seen:=map[string]bool{}
	for _,entry:=range entries{
		if !entry.Enabled{continue}
		inbound,ok:=byID[entry.InboundID];if !ok||!inbound.Enabled{continue}
		if entry.Protocol!="vless"||entry.Transport!="tcp"||(entry.Security!="reality"&&entry.Security!="tls"){continue}
		name:=strings.TrimSpace(entry.Name)
		if name==""{return nil,fmt.Errorf("entry %q has an empty Mihomo node name",entry.ID)}
		if seen[name]{return nil,fmt.Errorf("duplicate Mihomo node name %q",name)}
		seen[name]=true
		var clientSecret struct{UUID string `json:"uuid"`}
		if err:=repo.GetEntrySecret(ctx,entry.ID,&clientSecret);err!=nil{return nil,fmt.Errorf("entry %q has no client UUID",entry.ID)}
		proxy:=map[string]any{
			"name":name,"type":"vless","server":entry.EndpointHost,"port":entry.EndpointPort,
			"uuid":clientSecret.UUID,"network":"tcp","tls":true,"client-fingerprint":"chrome",
		}
		if entry.Security=="reality"{
			var secret struct{PublicKey string `json:"public_key"`;ShortID string `json:"short_id"`;HandshakeServer string `json:"handshake_server"`}
			if err:=repo.GetInboundSecret(ctx,inbound.ID,&secret);err!=nil{return nil,fmt.Errorf("inbound %q has no REALITY client parameters",inbound.ID)}
			proxy["servername"]=secret.HandshakeServer
			proxy["reality-opts"]=map[string]any{"public-key":secret.PublicKey,"short-id":secret.ShortID}
		}else{
			proxy["servername"]=entry.EndpointHost
		}
		proxies=append(proxies,proxy);names=append(names,name)
	}
	if len(proxies)==0{return nil,fmt.Errorf("no enabled, validated VLESS nodes are available for Mihomo")}
	root:=map[string]any{}
	if err:=yaml.Unmarshal(defaultTemplate,&root);err!=nil{return nil,fmt.Errorf("parse embedded Mihomo template: %w",err)}
	root["proxies"]=proxies
	groups,ok:=root["proxy-groups"].([]any);if !ok{return nil,fmt.Errorf("Mihomo template proxy-groups must be a list")}
	foundProxy,foundAuto:=false,false
	for _,raw:=range groups{
		group,ok:=raw.(map[string]any);if !ok{return nil,fmt.Errorf("invalid Mihomo proxy group in template")}
		name,_:=group["name"].(string)
		switch name{
		case "PROXY":
			current,_:=group["proxies"].([]any)
			for _,nodeName:=range names{current=append(current,nodeName)}
			group["proxies"]=current;foundProxy=true
		case "AUTO":
			list:=make([]any,0,len(names));for _,nodeName:=range names{list=append(list,nodeName)}
			group["proxies"]=list;foundAuto=true
		}
	}
	if !foundProxy||!foundAuto{return nil,fmt.Errorf("Mihomo template must contain PROXY and AUTO groups")}
	output,err:=yaml.Marshal(root);if err!=nil{return nil,fmt.Errorf("serialize Mihomo YAML: %w",err)}
	if err:=ValidateYAML(output);err!=nil{return nil,err}
	return output,nil
}

func ValidateYAML(raw []byte)error{
	var root map[string]any
	if err:=yaml.Unmarshal(raw,&root);err!=nil{return fmt.Errorf("invalid Mihomo YAML: %w",err)}
	proxyList,ok:=root["proxies"].([]any);if !ok||len(proxyList)==0{return fmt.Errorf("Mihomo YAML must contain at least one proxy")}
	proxyNames:=map[string]bool{}
	for _,rawProxy:=range proxyList{
		proxy,ok:=rawProxy.(map[string]any);if !ok{return fmt.Errorf("invalid proxy entry")}
		name,_:=proxy["name"].(string);if name==""{return fmt.Errorf("proxy name is required")}
		if proxyNames[name]{return fmt.Errorf("duplicate proxy name %q",name)}
		proxyNames[name]=true
		if proxy["type"]!="vless"{return fmt.Errorf("unsupported generated proxy type")}
	}
	groupList,ok:=root["proxy-groups"].([]any);if !ok{return fmt.Errorf("proxy-groups must be a list")}
	groups:=map[string]bool{}
	for _,rawGroup:=range groupList{
		group,ok:=rawGroup.(map[string]any);if !ok{return fmt.Errorf("invalid proxy group")}
		name,_:=group["name"].(string);if name==""||groups[name]{return fmt.Errorf("missing or duplicate proxy group name")}
		groups[name]=true
	}
	for _,rawGroup:=range groupList{
		group:=rawGroup.(map[string]any);name:=group["name"].(string)
		refs,ok:=group["proxies"].([]any);if !ok{return fmt.Errorf("proxy group %q has no proxy list",name)}
		for _,rawRef:=range refs{
			ref,ok:=rawRef.(string);if !ok{return fmt.Errorf("proxy group %q contains a non-string reference",name)}
			if ref=="DIRECT"||ref=="REJECT"||ref=="PASS"||ref=="COMPATIBLE"{continue}
			if !groups[ref]&&!proxyNames[ref]{return fmt.Errorf("proxy group %q references unknown target %q",name,ref)}
		}
	}
	rules,ok:=root["rules"].([]any);if !ok||len(rules)==0{return fmt.Errorf("rules must be a non-empty list")}
	for _,rawRule:=range rules{
		rule,ok:=rawRule.(string);if !ok{return fmt.Errorf("rule must be a string")}
		parts:=strings.Split(rule,",");if len(parts)<2{return fmt.Errorf("invalid rule %q",rule)}
		target:=parts[len(parts)-1]
		if target=="no-resolve"{if len(parts)<3{return fmt.Errorf("invalid no-resolve rule %q",rule)};target=parts[len(parts)-2]}
		if target=="DIRECT"||target=="REJECT"||target=="PASS"{continue}
		if !groups[target]&&!proxyNames[target]{return fmt.Errorf("rule %q references unknown target %q",rule,target)}
	}
	return nil
}
