package singbox

import (
	"encoding/json"
	"testing"
)

func TestGenerateRealityCredentialsAndBuildConfigs(t *testing.T) {
	credentials,err:=GenerateRealityCredentials();if err!=nil{t.Fatal(err)}
	if err:=validateRealityCredentials(credentials);err!=nil{t.Fatal(err)}
	inbound,err:=BuildVLESSRealityInbound(RealityInboundOptions{
		Tag:"vless-in-443",Listen:"0.0.0.0",ListenPort:443,
		HandshakeServer:"www.example.com",HandshakePort:443,
		Users:[]VLESSUser{{Name:"test-user",UUID:credentials.UUID,Flow:"xtls-rprx-vision"}},
		Credentials:credentials,
	});if err!=nil{t.Fatal(err)}
	raw,err:=MarshalConfig(map[string]any{"inbounds":[]any{inbound}});if err!=nil{t.Fatal(err)}
	var decoded map[string]any;if err:=json.Unmarshal(raw,&decoded);err!=nil{t.Fatal(err)}
	outbound,err:=BuildVLESSRealityClient(RealityClientOptions{
		Tag:"proxy",Server:"edge.example.com",ServerPort:443,ServerName:"www.example.com",
		UUID:credentials.UUID,Flow:"xtls-rprx-vision",PublicKey:credentials.PublicKey,ShortID:credentials.ShortID,
	});if err!=nil{t.Fatal(err)}
	if outbound["network"]!="tcp"{t.Fatalf("network=%v",outbound["network"])}
	tls:=outbound["tls"].(map[string]any);reality:=tls["reality"].(map[string]any)
	if reality["public_key"]!=credentials.PublicKey{t.Fatal("public key mismatch")}
}

func TestBuildRealityRejectsInvalidInputs(t *testing.T) {
	credentials,err:=GenerateRealityCredentials();if err!=nil{t.Fatal(err)}
	credentials.ShortID="not-hex!"
	_,err=BuildVLESSRealityInbound(RealityInboundOptions{Tag:"x",Listen:"0.0.0.0",ListenPort:443,HandshakeServer:"example.com",HandshakePort:443,Users:[]VLESSUser{{Name:"u",UUID:credentials.UUID}},Credentials:credentials})
	if err==nil{t.Fatal("expected invalid short id error")}
	credentials,err=GenerateRealityCredentials();if err!=nil{t.Fatal(err)}
	_,err=BuildVLESSRealityClient(RealityClientOptions{Server:"host",ServerPort:443,ServerName:"sni",UUID:"bad",PublicKey:credentials.PublicKey,ShortID:credentials.ShortID})
	if err==nil{t.Fatal("expected invalid UUID error")}
}
