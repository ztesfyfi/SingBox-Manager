package httpapi

import (
	"context"
	"encoding/json"
	"net/http"
	"strings"
	"testing"

	"github.com/ztesfyfi/SingBox-Manager/backend/internal/portscan"
)

func TestEntryGeneratorSettingsPreviewAndAtomicApply(t *testing.T) {
	db:=testDB(t)
	scanner:=func(_ context.Context)([]portscan.Listener,error){return []portscan.Listener{},nil}
	handler:=newWithKeyAndScanner(db,[]byte("0123456789abcdef0123456789abcdef"),scanner)
	setup:=perform(handler,http.MethodPost,"/api/auth/setup",`{"username":"owner","password":"another-long-test-password"}`,nil)
	if setup.Code!=http.StatusCreated{t.Fatalf("setup=%d %s",setup.Code,setup.Body.String())}
	login:=perform(handler,http.MethodPost,"/api/auth/login",`{"username":"owner","password":"another-long-test-password"}`,nil)
	if login.Code!=http.StatusOK{t.Fatalf("login=%d %s",login.Code,login.Body.String())}
	cookie:=login.Result().Cookies()[0]
	defaults:=perform(handler,http.MethodGet,"/api/v1/entry-generator/settings","",cookie)
	if defaults.Code!=http.StatusOK||!containsAll(defaults.Body.String(),`"enabled":true`,`"global_limit":30`,`"reality_limit":10`,`"cdn_limit":10`,`"tls_limit":10`){t.Fatalf("unexpected generator defaults: %d %s",defaults.Code,defaults.Body.String())}
	settings:=perform(handler,http.MethodPut,"/api/v1/entry-generator/settings",`{"enabled":true,"global_limit":2,"reality_limit":1,"cdn_limit":0,"tls_limit":1}`,cookie)
	if settings.Code!=http.StatusOK{t.Fatalf("save settings=%d %s",settings.Code,settings.Body.String())}
	inbound:=perform(handler,http.MethodPost,"/api/v1/inbounds",`{"id":"tls-generator","name":"TLS Generator","protocol":"vless","transport":"tcp","security":"tls","listen_address":"127.0.0.1","listen_port":18500,"enabled":true}`,cookie)
	if inbound.Code!=http.StatusOK{t.Fatalf("inbound=%d %s",inbound.Code,inbound.Body.String())}
	cert,key:=makeTestTLSPEM(t)
	certBody,_:=json.Marshal(map[string]string{"certificate_pem":cert,"private_key_pem":key})
	savedCert:=perform(handler,http.MethodPost,"/api/v1/inbounds/tls-generator/tls/certificate",string(certBody),cookie)
	if savedCert.Code!=http.StatusCreated{t.Fatalf("save TLS certificate=%d %s",savedCert.Code,savedCert.Body.String())}
	candidates:=[]map[string]any{{"inbound_id":"tls-generator","endpoint_host":"edge.example.com","endpoint_port":443,"priority":10}}
	candidateJSON,_:=json.Marshal(map[string]any{"candidates":candidates})
	preview:=perform(handler,http.MethodPost,"/api/v1/entry-generator/preview",string(candidateJSON),cookie)
	if preview.Code!=http.StatusOK||!containsAll(preview.Body.String(),`"action":"create"`,`"template_id":"vless-tls-tcp"`,`"global_remaining":1`){t.Fatalf("generator preview failed: %d %s",preview.Code,preview.Body.String())}
	var previewResult struct{ PlanSHA256 string `json:"plan_sha256"` }
	if err:=json.Unmarshal(preview.Body.Bytes(),&previewResult);err!=nil{t.Fatal(err)}
	if len(previewResult.PlanSHA256)!=64{t.Fatalf("missing plan digest: %s",preview.Body.String())}
	applyBody,_:=json.Marshal(map[string]any{"candidates":candidates,"expected_plan_sha256":previewResult.PlanSHA256})
	applied:=perform(handler,http.MethodPost,"/api/v1/entry-generator/apply",string(applyBody),cookie)
	if applied.Code!=http.StatusCreated||!containsAll(applied.Body.String(),`"created":1`,`"uuid_display":"shown_once"`){t.Fatalf("generator apply failed: %d %s",applied.Code,applied.Body.String())}
	entries:=perform(handler,http.MethodGet,"/api/v1/client-entries","",cookie)
	if entries.Code!=http.StatusOK||!strings.Contains(entries.Body.String(),`"template_id":"vless-tls-tcp"`){t.Fatalf("generated entry not persisted: %d %s",entries.Code,entries.Body.String())}
	stale:=perform(handler,http.MethodPost,"/api/v1/entry-generator/apply",string(applyBody),cookie)
	if stale.Code!=http.StatusConflict{t.Fatalf("stale preview should be rejected, got %d %s",stale.Code,stale.Body.String())}
}
