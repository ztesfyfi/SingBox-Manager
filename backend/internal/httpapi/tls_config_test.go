package httpapi

import (
	"crypto/rand"
	"crypto/rsa"
	"crypto/x509"
	"crypto/x509/pkix"
	"encoding/json"
	"encoding/pem"
	"math/big"
	"net/http"
	"strings"
	"testing"
	"time"
)

func makeTestTLSPEM(t *testing.T) (string,string) {
	t.Helper()
	key,err:=rsa.GenerateKey(rand.Reader,2048);if err!=nil{t.Fatal(err)}
	now:=time.Now()
	tpl:=x509.Certificate{SerialNumber:big.NewInt(42),Subject:pkix.Name{CommonName:"edge.example.com"},DNSNames:[]string{"edge.example.com"},NotBefore:now.Add(-time.Hour),NotAfter:now.Add(24*time.Hour),KeyUsage:x509.KeyUsageDigitalSignature|x509.KeyUsageKeyEncipherment,ExtKeyUsage:[]x509.ExtKeyUsage{x509.ExtKeyUsageServerAuth}}
	der,err:=x509.CreateCertificate(rand.Reader,&tpl,&tpl,&key.PublicKey,key);if err!=nil{t.Fatal(err)}
	cert:=pem.EncodeToMemory(&pem.Block{Type:"CERTIFICATE",Bytes:der})
	priv:=pem.EncodeToMemory(&pem.Block{Type:"RSA PRIVATE KEY",Bytes:x509.MarshalPKCS1PrivateKey(key)})
	return string(cert),string(priv)
}

func TestVLESSTLSCertificateAPIAndClientExport(t *testing.T) {
	db:=testDB(t)
	handler:=NewWithKey(db,[]byte("0123456789abcdef0123456789abcdef"))
	setup:=perform(handler,http.MethodPost,"/api/auth/setup",`{"username":"owner","password":"another-long-test-password"}`,nil)
	if setup.Code!=http.StatusCreated{t.Fatalf("setup=%d %s",setup.Code,setup.Body.String())}
	login:=perform(handler,http.MethodPost,"/api/auth/login",`{"username":"owner","password":"another-long-test-password"}`,nil)
	if login.Code!=http.StatusOK{t.Fatalf("login=%d %s",login.Code,login.Body.String())}
	cookie:=login.Result().Cookies()[0]
	in:=perform(handler,http.MethodPost,"/api/v1/inbounds",`{"id":"tls-in","name":"TLS Inbound","protocol":"vless","transport":"tcp","security":"tls","listen_address":"127.0.0.1","listen_port":18446,"enabled":true}`,cookie)
	if in.Code!=http.StatusOK{t.Fatalf("inbound=%d %s",in.Code,in.Body.String())}
	cert,key:=makeTestTLSPEM(t)
	payload,_:=json.Marshal(map[string]string{"certificate_pem":cert,"private_key_pem":key})
	saved:=perform(handler,http.MethodPost,"/api/v1/inbounds/tls-in/tls/certificate",string(payload),cookie)
	if saved.Code!=http.StatusCreated{t.Fatalf("save certificate=%d %s",saved.Code,saved.Body.String())}
	if strings.Contains(saved.Body.String(),key){t.Fatal("certificate API leaked private key")}
	info:=perform(handler,http.MethodGet,"/api/v1/inbounds/tls-in/tls/certificate","",cookie)
	if info.Code!=http.StatusOK||strings.Contains(info.Body.String(),key){t.Fatalf("certificate info leaked key or failed: %d %s",info.Code,info.Body.String())}
	entry:=perform(handler,http.MethodPost,"/api/v1/client-entries",`{"id":"tls-entry","inbound_id":"tls-in","name":"TLS Client","endpoint_host":"edge.example.com","endpoint_port":18446,"protocol":"vless","transport":"tcp","security":"tls","template_id":"vless-tls-tcp","fingerprint":"tls-entry-fp","enabled":true}`,cookie)
	if entry.Code!=http.StatusOK{t.Fatalf("entry=%d %s",entry.Code,entry.Body.String())}
	uuid:=perform(handler,http.MethodPost,"/api/v1/client-entries/tls-entry/uuid",`{}`,cookie)
	if uuid.Code!=http.StatusCreated{t.Fatalf("uuid=%d %s",uuid.Code,uuid.Body.String())}
	export:=perform(handler,http.MethodGet,"/api/v1/client-entries/tls-entry/sing-box","",cookie)
	if export.Code!=http.StatusOK{t.Fatalf("export=%d %s",export.Code,export.Body.String())}
	var exported struct { Config string `json:"config"` }
	if err:=json.Unmarshal(export.Body.Bytes(),&exported);err!=nil{t.Fatal(err)}
	if !containsAll(exported.Config,`"server_name": "edge.example.com"`,`"utls"`,`"chrome"`){t.Fatalf("TLS client export incomplete: %s",exported.Config)}
	if strings.Contains(exported.Config,"private_key")||strings.Contains(exported.Config,key){t.Fatalf("client export leaked server private key: %s",exported.Config)}
}
