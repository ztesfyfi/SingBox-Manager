package singbox

import (
	"context"
	"os/exec"
	"testing"
)

func TestGeneratedRealityConfigAcceptedBySingBox(t *testing.T){
	if _,err:=exec.LookPath("sing-box");err!=nil{t.Skip("sing-box binary is not installed; CI installs a pinned version for this test")}
	credentials,err:=GenerateRealityServerCredentials();if err!=nil{t.Fatal(err)}
	uuid,err:=GenerateVLESSUUID();if err!=nil{t.Fatal(err)}
	serverCredentials:=RealityCredentials{PrivateKey:credentials.PrivateKey,PublicKey:credentials.PublicKey,ShortID:credentials.ShortID}
	inbound,err:=BuildVLESSRealityInbound(RealityInboundOptions{
		Tag:"reality-test",Listen:"127.0.0.1",ListenPort:18443,
		HandshakeServer:"www.example.com",HandshakePort:443,
		Users:[]VLESSUser{{Name:"test-client",UUID:uuid}},Credentials:serverCredentials,
	})
	if err!=nil{t.Fatal(err)}
	client,err:=BuildVLESSRealityClient(RealityClientOptions{
		Tag:"reality-client",Server:"edge.example.com",ServerPort:18443,
		ServerName:"www.example.com",UUID:uuid,PublicKey:credentials.PublicKey,ShortID:credentials.ShortID,
	})
	if err!=nil{t.Fatal(err)}
	config,err:=MarshalConfig(map[string]any{
		"log":map[string]any{"level":"info"},
		"inbounds":[]any{inbound},
		"outbounds":[]any{client,map[string]any{"type":"direct","tag":"direct"}},
	})
	if err!=nil{t.Fatal(err)}
	output,err:=New().CheckConfig(context.Background(),config)
	if err!=nil{t.Fatalf("pinned sing-box rejected generated REALITY server/client config: %v; output: %s",err,output)}
}
