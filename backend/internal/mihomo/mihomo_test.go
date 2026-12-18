package mihomo

import (
	"context"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	"github.com/ztesfyfi/SingBox-Manager/backend/internal/node"
	"github.com/ztesfyfi/SingBox-Manager/backend/internal/singbox"
	"github.com/ztesfyfi/SingBox-Manager/backend/internal/store"
	"gopkg.in/yaml.v3"
)

func TestEmbeddedTemplateMatchesRepositoryAsset(t *testing.T) {
	path:=filepath.Join("..","..","..","configs","mihomo","default.yaml")
	disk,err:=os.ReadFile(path);if err!=nil{t.Fatal(err)}
	if string(disk)!=string(DefaultTemplate()){t.Fatal("embedded Mihomo template differs from configs/mihomo/default.yaml")}
}

func TestBuildYAMLUsesTemplateAndValidatedRealityNode(t *testing.T) {
	if _,err:=exec.LookPath("sing-box");err!=nil{t.Skip("sing-box binary is not installed")}
	db,err:=store.Open(filepath.Join(t.TempDir(),"mihomo.db"));if err!=nil{t.Fatal(err)};defer db.Close()
	repo:=node.NewRepositoryWithKey(db,[]byte("0123456789abcdef0123456789abcdef"))
	ctx:=context.Background()
	in:=node.Inbound{ID:"reality",Name:"Reality",Protocol:"vless",Transport:"tcp",Security:"reality",ListenAddress:"127.0.0.1",ListenPort:18502,Enabled:true}
	if err:=repo.SaveInbound(ctx,in);err!=nil{t.Fatal(err)}
	creds,err:=singbox.GenerateRealityServerCredentials();if err!=nil{t.Fatal(err)}
	secret:=map[string]any{"private_key":creds.PrivateKey,"public_key":creds.PublicKey,"short_id":creds.ShortID,"handshake_server":"www.example.com","handshake_port":443}
	if err:=repo.SaveInboundSecret(ctx,in.ID,secret);err!=nil{t.Fatal(err)}
	uuid,err:=singbox.GenerateVLESSUUID();if err!=nil{t.Fatal(err)}
	entry:=node.ClientEntry{ID:"entry",InboundID:in.ID,Name:"Reality Node",EndpointHost:"edge.example.com",EndpointPort:18502,Protocol:"vless",Transport:"tcp",Security:"reality",TemplateID:"vless-reality-tcp",Fingerprint:"mihomo-fp",Enabled:true}
	if err:=repo.SaveEntry(ctx,entry);err!=nil{t.Fatal(err)}
	if err:=repo.SaveEntrySecret(ctx,entry.ID,map[string]string{"uuid":uuid});err!=nil{t.Fatal(err)}
	output,err:=BuildYAML(ctx,repo,singbox.New());if err!=nil{t.Fatal(err)}
	if err:=ValidateYAML(output);err!=nil{t.Fatal(err)}
	if binary,err:=exec.LookPath("mihomo");err==nil {
		configPath:=filepath.Join(t.TempDir(),"config.yaml")
		if err:=os.WriteFile(configPath,output,0600);err!=nil{t.Fatal(err)}
		if checked,err:=exec.Command(binary,"-t","-f",configPath).CombinedOutput();err!=nil{t.Fatalf("pinned Mihomo rejected generated YAML: %v: %s",err,checked)}
	}
	var root map[string]any
	if err:=yaml.Unmarshal(output,&root);err!=nil{t.Fatal(err)}
	if !strings.Contains(string(output),"public-key")||!strings.Contains(string(output),"short-id"){t.Fatalf("REALITY parameters missing: %s",output)}
	if !strings.Contains(string(output),"geosite:cn")||!strings.Contains(string(output),"GEOSITE,private,DIRECT"){t.Fatal("DNS or rule template was not preserved")}
	groups:=root["proxy-groups"].([]any)
	foundAuto:=false
	for _,raw:=range groups{g:=raw.(map[string]any);if g["name"]=="AUTO"{foundAuto=true;if len(g["proxies"].([]any))!=1{t.Fatalf("AUTO group should contain the generated node: %#v",g)}}}
	if !foundAuto{t.Fatal("AUTO group missing")}
}
