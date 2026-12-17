package singbox

import "testing"

func TestRealityRejectsMismatchedKeypair(t *testing.T){
	first,err:=GenerateRealityServerCredentials();if err!=nil{t.Fatal(err)}
	second,err:=GenerateRealityServerCredentials();if err!=nil{t.Fatal(err)}
	err=validateRealityServerCredentials(RealityCredentials{PrivateKey:first.PrivateKey,PublicKey:second.PublicKey,ShortID:first.ShortID})
	if err==nil{t.Fatal("expected mismatched X25519 keypair to be rejected")}
}
func TestValidHandshakeHost(t *testing.T){
	for _,host:=range []string{"www.example.com","example.net","192.0.2.1","2001:db8::1"}{if !ValidHandshakeHost(host){t.Errorf("expected %q to be valid",host)}}
	for _,host:=range []string{"","-bad.example","bad..example","bad host","https://example.com","bad_.example"}{if ValidHandshakeHost(host){t.Errorf("expected %q to be invalid",host)}}
}
