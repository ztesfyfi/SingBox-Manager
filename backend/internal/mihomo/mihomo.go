package mihomo

import (
	"context"
	_ "embed"
	"fmt"
	"strings"

	"github.com/ztesfyfi/SingBox-Manager/backend/internal/node"
	"github.com/ztesfyfi/SingBox-Manager/backend/internal/singbox"
	"github.com/ztesfyfi/SingBox-Manager/backend/internal/subscription"
	"gopkg.in/yaml.v3"
)

//go:embed default.yaml
var defaultTemplate []byte

func DefaultTemplate() []byte { return append([]byte(nil),defaultTemplate...) }

func BuildYAML(ctx context.Context, repo *node.Repository, manager *singbox.Manager) ([]byte, error) {
	output, _, err := BuildYAMLWithReport(ctx, repo, manager)
	return output, err
}

func BuildYAMLWithReport(ctx context.Context, repo *node.Repository, manager *singbox.Manager) ([]byte, int, error) {
	if repo == nil || manager == nil { return nil, 0, fmt.Errorf("node repository and sing-box manager are required") }
	return BuildYAMLForEntries(ctx, repo, manager, nil)
}

func BuildYAMLForEntries(ctx context.Context, repo *node.Repository, manager *singbox.Manager, selectedIDs []string) ([]byte, int, error) { return BuildYAMLForEntriesWithNames(ctx,repo,manager,selectedIDs,nil) }

func BuildYAMLForEntriesWithNames(ctx context.Context, repo *node.Repository, manager *singbox.Manager, selectedIDs []string, displayNames map[string]string) ([]byte, int, error) {
	if repo == nil || manager == nil { return nil, 0, fmt.Errorf("node repository and sing-box manager are required") }
	var entries []subscription.ValidatedEntry
	var failures []subscription.EntryFailure
	var err error
	if selectedIDs == nil { entries, failures, err = subscription.ValidateEntries(ctx, repo, manager) } else { entries, failures, err = subscription.ValidateSelectedEntries(ctx, repo, manager, selectedIDs) }
	if err != nil { return nil, 0, err }
	subscription.ApplyDisplayNames(entries,displayNames)
	proxies := make([]map[string]any, 0, len(entries))
	names := make([]string, 0, len(entries))
	for _, item := range entries {
		entry := item.Entry
		proxy := map[string]any{
			"name": strings.TrimSpace(entry.Name), "type": "vless", "server": entry.EndpointHost,
			"port": entry.EndpointPort, "uuid": item.UUID, "network": "tcp", "tls": true,
			"client-fingerprint": "chrome",
		}
		if entry.Security == "reality" {
			proxy["servername"] = item.RealityServerName
			proxy["reality-opts"] = map[string]any{"public-key": item.RealityPublicKey, "short-id": item.RealityShortID}
		} else {
			proxy["servername"] = entry.EndpointHost
		}
		proxies = append(proxies, proxy)
		names = append(names, strings.TrimSpace(entry.Name))
	}
	_ = failures // callers expose the skipped count through response metadata
	if len(proxies)==0{return nil, len(failures), fmt.Errorf("no enabled, validated VLESS nodes are available for Mihomo")}
	root:=map[string]any{}
	if err:=yaml.Unmarshal(defaultTemplate,&root);err!=nil{return nil, len(failures), fmt.Errorf("parse embedded Mihomo template: %w",err)}
	root["proxies"]=proxies
	groups,ok:=root["proxy-groups"].([]any);if !ok{return nil, len(failures), fmt.Errorf("Mihomo template proxy-groups must be a list")}
	foundProxy,foundAuto:=false,false
	for _,raw:=range groups{
		group,ok:=raw.(map[string]any);if !ok{return nil, len(failures), fmt.Errorf("invalid Mihomo proxy group in template")}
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
	if !foundProxy||!foundAuto{return nil, len(failures), fmt.Errorf("Mihomo template must contain PROXY and AUTO groups")}
	output,err:=yaml.Marshal(root);if err!=nil{return nil, len(failures), fmt.Errorf("serialize Mihomo YAML: %w",err)}
	if err:=ValidateYAML(output);err!=nil{return nil, len(failures), err}
	return output, len(failures), nil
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
