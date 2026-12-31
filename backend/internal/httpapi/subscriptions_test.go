package httpapi

import (
	"context"
	"encoding/base64"
	"encoding/json"
	"net/http"
	"strings"
	"testing"
	"time"

	"github.com/ztesfyfi/SingBox-Manager/backend/internal/node"

	"github.com/ztesfyfi/SingBox-Manager/backend/internal/portscan"
)

func TestRemoteV2RaySubscriptionCreateRotateAndRevoke(t *testing.T) {
	db:=testDB(t)
	scanner:=func(_ context.Context)([]portscan.Listener,error){return []portscan.Listener{},nil}
	handler:=newWithKeyAndScanner(db,[]byte("0123456789abcdef0123456789abcdef"),scanner)
	setup:=perform(handler,http.MethodPost,"/api/auth/setup",`{"username":"owner","password":"another-long-test-password"}`,nil)
	if setup.Code!=http.StatusCreated{t.Fatalf("setup=%d %s",setup.Code,setup.Body.String())}
	login:=perform(handler,http.MethodPost,"/api/auth/login",`{"username":"owner","password":"another-long-test-password"}`,nil)
	if login.Code!=http.StatusOK{t.Fatalf("login=%d %s",login.Code,login.Body.String())}
	cookie:=login.Result().Cookies()[0]
	in:=perform(handler,http.MethodPost,"/api/v1/inbounds",`{"id":"sub-tls","name":"TLS Inbound","protocol":"vless","transport":"tcp","security":"tls","listen_address":"127.0.0.1","listen_port":18501,"enabled":true}`,cookie)
	if in.Code!=http.StatusOK{t.Fatalf("inbound=%d %s",in.Code,in.Body.String())}
	cert,key:=makeTestTLSPEM(t)
	certJSON,_:=json.Marshal(map[string]string{"certificate_pem":cert,"private_key_pem":key})
	saved:=perform(handler,http.MethodPost,"/api/v1/inbounds/sub-tls/tls/certificate",string(certJSON),cookie)
	if saved.Code!=http.StatusCreated{t.Fatalf("certificate=%d %s",saved.Code,saved.Body.String())}
	entry:=perform(handler,http.MethodPost,"/api/v1/client-entries",`{"id":"sub-entry","inbound_id":"sub-tls","name":"TLS Node","endpoint_host":"edge.example.com","endpoint_port":18501,"protocol":"vless","transport":"tcp","security":"tls","template_id":"vless-tls-tcp","fingerprint":"sub-entry-fp","enabled":true}`,cookie)
	if entry.Code!=http.StatusOK{t.Fatalf("entry=%d %s",entry.Code,entry.Body.String())}
	uuid:=perform(handler,http.MethodPost,"/api/v1/client-entries/sub-entry/uuid",`{}`,cookie)
	if uuid.Code!=http.StatusCreated{t.Fatalf("uuid=%d %s",uuid.Code,uuid.Body.String())}
	// A corrupt second entry must not invalidate feeds containing the healthy node.
	repo := node.NewRepositoryWithKey(db, []byte("0123456789abcdef0123456789abcdef"))
	badEntry := node.ClientEntry{ID:"sub-entry-bad",InboundID:"sub-tls",Name:"Broken TLS Node",EndpointHost:"broken.example.com",EndpointPort:18501,Protocol:"vless",Transport:"tcp",Security:"tls",TemplateID:"vless-tls-tcp",Fingerprint:"sub-entry-bad-fp",Enabled:true}
	if err := repo.SaveEntry(context.Background(), badEntry); err != nil { t.Fatal(err) }
	if err := repo.SaveEntrySecret(context.Background(), badEntry.ID, map[string]string{"uuid":"not-a-uuid"}); err != nil { t.Fatal(err) }
	created:=perform(handler,http.MethodPost,"/api/v1/subscriptions",`{"name":"V2Ray phones","format":"v2ray-base64"}`,cookie)
	if created.Code!=http.StatusCreated{t.Fatalf("create subscription=%d %s",created.Code,created.Body.String())}
	selection:=perform(handler,http.MethodPut,"/api/v1/subscriptions/"+mustSubscriptionID(t,created.Body.Bytes())+"/entries",`{"mode":"selected","entry_ids":["sub-entry"],"display_names":{"sub-entry":"My Phone"}}`,cookie)
	if selection.Code!=http.StatusOK { t.Fatalf("save subscription selection=%d %s",selection.Code,selection.Body.String()) }
	var response struct{Token string `json:"token"`;URLPath string `json:"url_path"`}
	if err:=json.Unmarshal(created.Body.Bytes(),&response);err!=nil{t.Fatal(err)}
	if response.Token==""||response.URLPath!="/sub/"+response.Token{t.Fatalf("invalid one-time token response: %s",created.Body.String())}
	var storedHash string
	if err:=db.QueryRow("SELECT token_hash FROM subscriptions").Scan(&storedHash);err!=nil{t.Fatal(err)}
	if strings.Contains(storedHash,response.Token){t.Fatal("subscription token was stored in plaintext")}
	feed:=perform(handler,http.MethodGet,response.URLPath,"",nil)
	if feed.Code!=http.StatusOK{t.Fatalf("public feed=%d %s",feed.Code,feed.Body.String())}
	if feed.Header().Get("X-SingBox-Manager-Skipped-Entries")!="" { t.Fatalf("selected feed unexpectedly skipped an entry: %q", feed.Header().Get("X-SingBox-Manager-Skipped-Entries")) }
	decoded,err:=base64.StdEncoding.DecodeString(strings.TrimSpace(feed.Body.String()));if err!=nil{t.Fatal(err)}
	if !strings.Contains(string(decoded),"vless://")||!strings.Contains(string(decoded),"security=tls")||!strings.Contains(string(decoded),"edge.example.com"){t.Fatalf("unexpected V2Ray feed: %s",decoded)}
	if !strings.Contains(string(decoded),"My%20Phone") { t.Fatalf("subscription alias not applied: %s",decoded) }
	listed:=perform(handler,http.MethodGet,"/api/v1/subscriptions","",cookie)
	if listed.Code!=http.StatusOK||strings.Contains(listed.Body.String(),response.Token)||strings.Contains(listed.Body.String(),"token_hash"){t.Fatalf("subscription list exposed secret: %d %s",listed.Code,listed.Body.String())}
	rotated:=perform(handler,http.MethodPost,"/api/v1/subscriptions/"+mustSubscriptionID(t,created.Body.Bytes())+"/rotate",`{}`,cookie)
	if rotated.Code!=http.StatusOK{t.Fatalf("rotate=%d %s",rotated.Code,rotated.Body.String())}
	var rotatedResponse struct{Token string `json:"token"`}
	if err:=json.Unmarshal(rotated.Body.Bytes(),&rotatedResponse);err!=nil{t.Fatal(err)}
	if rotatedResponse.Token==response.Token{t.Fatal("rotation reused the previous token")}
	oldFeed:=perform(handler,http.MethodGet,response.URLPath,"",nil)
	if oldFeed.Code!=http.StatusNotFound{t.Fatalf("old token remained valid after rotation: %d",oldFeed.Code)}
	newFeed:=perform(handler,http.MethodGet,"/sub/"+rotatedResponse.Token,"",nil)
	if newFeed.Code!=http.StatusOK{t.Fatalf("rotated token failed: %d %s",newFeed.Code,newFeed.Body.String())}
	clashCreated:=perform(handler,http.MethodPost,"/api/v1/subscriptions",`{"name":"Mihomo phones","format":"clash-yaml"}`,cookie)
	if clashCreated.Code!=http.StatusCreated{t.Fatalf("create Mihomo subscription=%d %s",clashCreated.Code,clashCreated.Body.String())}
	var clashResponse struct{Token string `json:"token"`;URLPath string `json:"url_path"`}
	if err:=json.Unmarshal(clashCreated.Body.Bytes(),&clashResponse);err!=nil{t.Fatal(err)}
	clashFeed:=perform(handler,http.MethodGet,clashResponse.URLPath,"",nil)
	if clashFeed.Code!=http.StatusOK{t.Fatalf("Mihomo feed=%d %s",clashFeed.Code,clashFeed.Body.String())}
	if clashFeed.Header().Get("X-SingBox-Manager-Skipped-Entries")!="1" { t.Fatalf("Mihomo skipped entry header=%q", clashFeed.Header().Get("X-SingBox-Manager-Skipped-Entries")) }
	if !strings.Contains(clashFeed.Header().Get("Content-Type"),"application/yaml")||!containsAll(clashFeed.Body.String(),"proxies:","type: vless","dns:","GEOSITE,private,DIRECT"){t.Fatalf("unexpected Mihomo YAML feed: %s",clashFeed.Body.String())}

	revoked:=perform(handler,http.MethodPost,"/api/v1/subscriptions/"+mustSubscriptionID(t,created.Body.Bytes())+"/revoke",`{}`,cookie)
	if revoked.Code!=http.StatusOK{t.Fatalf("revoke=%d %s",revoked.Code,revoked.Body.String())}
	revokedFeed:=perform(handler,http.MethodGet,"/sub/"+rotatedResponse.Token,"",nil)
	if revokedFeed.Code!=http.StatusNotFound{t.Fatalf("revoked token remained valid: %d",revokedFeed.Code)}
}

func mustSubscriptionID(t *testing.T,raw []byte) string {
	t.Helper()
	var v struct{Subscription struct{ID string `json:"id"`} `json:"subscription"`}
	if err:=json.Unmarshal(raw,&v);err!=nil{t.Fatal(err)}
	if v.Subscription.ID==""{t.Fatal("subscription ID missing")}
	return v.Subscription.ID
}

func TestSubscriptionRateLimitPersistsAcrossAPIInstances(t *testing.T) {
	db := testDB(t)
	first := newSubscriptionAPI(db, nil, nil)
	now := time.Now().UTC()
	for i := 0; i < 30; i++ {
		allowed, err := first.allowRequest(context.Background(), "test-token", now)
		if err != nil || !allowed { t.Fatalf("request %d allowed=%v err=%v", i+1, allowed, err) }
	}
	second := newSubscriptionAPI(db, nil, nil)
	allowed, err := second.allowRequest(context.Background(), "test-token", now.Add(time.Second))
	if err != nil { t.Fatal(err) }
	if allowed { t.Fatal("31st request from a new API instance should be rate limited") }
	allowed, err = second.allowRequest(context.Background(), "test-token", now.Add(61*time.Second))
	if err != nil || !allowed { t.Fatalf("request after window allowed=%v err=%v", allowed, err) }
}
