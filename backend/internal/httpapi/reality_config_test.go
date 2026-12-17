package httpapi

import (
	"encoding/json"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestGeneratedRealityConfigValidation(t *testing.T){
	db:=testDB(t);key:=[]byte("0123456789abcdef0123456789abcdef");handler:=NewWithKey(db,key)
	setup:=perform(handler,http.MethodPost,"/api/auth/setup",`{"username":"owner","password":"another-long-test-password"}`,nil)
	if setup.Code!=http.StatusCreated{t.Fatalf("setup=%d %s",setup.Code,setup.Body.String())}
	login:=perform(handler,http.MethodPost,"/api/auth/login",`{"username":"owner","password":"another-long-test-password"}`,nil)
	if login.Code!=http.StatusOK{t.Fatalf("login=%d %s",login.Code,login.Body.String())};cookie:=login.Result().Cookies()[0]
	in:=perform(handler,http.MethodPost,"/api/v1/inbounds",`{"id":"in-check","name":"Reality","protocol":"vless","transport":"tcp","security":"reality","listen_address":"127.0.0.1","listen_port":18443,"enabled":true}`,cookie)
	if in.Code!=http.StatusOK{t.Fatalf("inbound=%d %s",in.Code,in.Body.String())}
	cred:=perform(handler,http.MethodPost,"/api/v1/inbounds/in-check/reality/credentials",`{"handshake_server":"www.example.com","handshake_port":443}`,cookie)
	if cred.Code!=http.StatusCreated{t.Fatalf("credentials=%d %s",cred.Code,cred.Body.String())}
	entry:=perform(handler,http.MethodPost,"/api/v1/client-entries",`{"id":"entry-check","inbound_id":"in-check","name":"Edge","endpoint_host":"edge.example.com","endpoint_port":18443,"protocol":"vless","transport":"tcp","security":"reality","template_id":"vless-reality-tcp","fingerprint":"entry-check-fp","enabled":true}`,cookie)
	if entry.Code!=http.StatusOK{t.Fatalf("entry=%d %s",entry.Code,entry.Body.String())}
	uuid:=perform(handler,http.MethodPost,"/api/v1/client-entries/entry-check/uuid",`{}`,cookie)
	if uuid.Code!=http.StatusCreated{t.Fatalf("uuid=%d %s",uuid.Code,uuid.Body.String())}
	export:=perform(handler,http.MethodGet,"/api/v1/client-entries/entry-check/sing-box","",cookie)
	if export.Code!=http.StatusOK{t.Fatalf("client export=%d %s",export.Code,export.Body.String())}
	var exported struct{Format string `json:"format"`;Config string `json:"config"`}
	if err:=json.Unmarshal(export.Body.Bytes(),&exported);err!=nil{t.Fatal(err)}
	if exported.Format!="sing-box-outbound-json"||!containsAll(exported.Config,`"public_key"`,`"server_name"`,`"www.example.com"`,`"utls"`,`"chrome"`){t.Fatalf("incomplete client config: %s",exported.Config)}
	if strings.Contains(exported.Config,"private_key"){t.Fatalf("client export leaked server private key: %s",exported.Config)}
	binDir:=t.TempDir();binary:=filepath.Join(binDir,"sing-box")
	if err:=os.WriteFile(binary,[]byte("#!/bin/sh\nexit 0\n"),0700);err!=nil{t.Fatal(err)}
	t.Setenv("PATH",binDir)
	check:=perform(handler,http.MethodPost,"/api/v1/sing-box/reality/check",`{}`,cookie)
	if check.Code!=http.StatusOK{t.Fatalf("generated config check=%d %s",check.Code,check.Body.String())}
	if !containsAll(check.Body.String(),`"valid":true`,`"inbounds":1`){t.Fatalf("unexpected validation response: %s",check.Body.String())}
}
func containsAll(s string,parts ...string)bool{for _,p:=range parts{if !strings.Contains(s,p){return false}};return true}
