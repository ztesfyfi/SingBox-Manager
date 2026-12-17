package httpapi

import (
	"net/http"
	"strings"
	"testing"
)

func TestRealityCredentialLifecycle(t *testing.T) {
	db:=testDB(t)
	key:=[]byte("0123456789abcdef0123456789abcdef")
	handler:=NewWithKey(db,key)
	setup:=perform(handler,http.MethodPost,"/api/auth/setup",`{"username":"owner","password":"another-long-test-password"}`,nil)
	if setup.Code!=http.StatusCreated{t.Fatalf("setup=%d %s",setup.Code,setup.Body.String())}
	login:=perform(handler,http.MethodPost,"/api/auth/login",`{"username":"owner","password":"another-long-test-password"}`,nil)
	if login.Code!=http.StatusOK{t.Fatalf("login=%d %s",login.Code,login.Body.String())}
	cookies:=login.Result().Cookies();if len(cookies)!=1{t.Fatal("session cookie missing")};cookie:=cookies[0]
	in:=perform(handler,http.MethodPost,"/api/v1/inbounds",`{"id":"reality-in","name":"Reality","protocol":"vless","transport":"tcp","security":"reality","listen_address":"127.0.0.1","listen_port":18443,"enabled":true}`,cookie)
	if in.Code!=http.StatusOK{t.Fatalf("create inbound=%d %s",in.Code,in.Body.String())}
	generated:=perform(handler,http.MethodPost,"/api/v1/inbounds/reality-in/reality/credentials",`{"handshake_server":"www.example.com","handshake_port":443}`,cookie)
	if generated.Code!=http.StatusCreated{t.Fatalf("generate REALITY=%d %s",generated.Code,generated.Body.String())}
	if !strings.Contains(generated.Body.String(),`"private_key"`){t.Fatal("explicit generation response should contain one-time private key")}
	again:=perform(handler,http.MethodPost,"/api/v1/inbounds/reality-in/reality/credentials",`{"handshake_server":"www.example.com","handshake_port":443}`,cookie)
	if again.Code!=http.StatusConflict{t.Fatalf("duplicate generation=%d, want 409",again.Code)}
	info:=perform(handler,http.MethodGet,"/api/v1/inbounds/reality-in/reality","",cookie)
	if info.Code!=http.StatusOK||strings.Contains(info.Body.String(),"private_key"){t.Fatalf("public metadata leaked private key: %d %s",info.Code,info.Body.String())}
	entry:=perform(handler,http.MethodPost,"/api/v1/client-entries",`{"id":"reality-entry","inbound_id":"reality-in","name":"US","endpoint_host":"edge.example.com","endpoint_port":18443,"protocol":"vless","transport":"tcp","security":"reality","template_id":"vless-reality-tcp","fingerprint":"entry-fingerprint","enabled":true}`,cookie)
	if entry.Code!=http.StatusOK{t.Fatalf("create entry=%d %s",entry.Code,entry.Body.String())}
	uuid:=perform(handler,http.MethodPost,"/api/v1/client-entries/reality-entry/uuid",`{}`,cookie)
	if uuid.Code!=http.StatusCreated||!strings.Contains(uuid.Body.String(),`"uuid"`){t.Fatalf("generate UUID=%d %s",uuid.Code,uuid.Body.String())}
	list:=perform(handler,http.MethodGet,"/api/v1/client-entries","",cookie)
	if list.Code!=http.StatusOK||strings.Contains(list.Body.String(),"uuid"){t.Fatalf("entry list must not expose UUID: %d %s",list.Code,list.Body.String())}
	var encrypted string
	if err:=db.QueryRow("SELECT encrypted_payload FROM inbound_secrets WHERE inbound_id='reality-in'").Scan(&encrypted);err!=nil{t.Fatal(err)}
	if strings.Contains(encrypted,"private_key"){t.Fatal("private key appears in plaintext database ciphertext")}
}
