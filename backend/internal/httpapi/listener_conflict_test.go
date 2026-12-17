package httpapi

import (
	"context"
	"errors"
	"net/http"
	"strings"
	"testing"

	"github.com/ztesfyfi/SingBox-Manager/backend/internal/node"
	"github.com/ztesfyfi/SingBox-Manager/backend/internal/portscan"
)

func TestSaveInboundBlocksSystemListenerConflict(t *testing.T){
	db:=testDB(t)
	api:=&nodeAPI{repo:node.NewRepositoryWithKey(db,make([]byte,32)),scanListeners:func(context.Context)([]portscan.Listener,error){
		return []portscan.Listener{{Protocol:"tcp",Address:"0.0.0.0",Port:24443,Process:"hiddify-core",PID:987}},nil
	}}
	rec:=perform(http.HandlerFunc(api.saveInbound),http.MethodPost,"/api/v1/inbounds",`{"id":"blocked","name":"Blocked","protocol":"vless","transport":"tcp","security":"reality","listen_address":"192.0.2.20","listen_port":24443,"enabled":true}`,nil)
	if rec.Code!=http.StatusConflict{t.Fatalf("status=%d body=%s",rec.Code,rec.Body.String())}
	if got:=rec.Body.String();!strings.Contains(got,"hiddify-core"){t.Fatalf("conflict response must identify process: %s",got)}
	if _,err:=api.repo.GetInbound(context.Background(),"blocked");err==nil{t.Fatal("conflicting inbound was persisted")}
}

func TestSaveInboundFailsClosedWhenListenerScanUnavailable(t *testing.T){
	db:=testDB(t)
	api:=&nodeAPI{repo:node.NewRepositoryWithKey(db,make([]byte,32)),scanListeners:func(context.Context)([]portscan.Listener,error){return nil,errors.New("ss missing")}}
	rec:=perform(http.HandlerFunc(api.saveInbound),http.MethodPost,"/api/v1/inbounds",`{"id":"unknown","name":"Unknown","protocol":"vless","transport":"tcp","security":"reality","listen_address":"127.0.0.1","listen_port":24444,"enabled":true}`,nil)
	if rec.Code!=http.StatusServiceUnavailable{t.Fatalf("status=%d body=%s",rec.Code,rec.Body.String())}
	if _,err:=api.repo.GetInbound(context.Background(),"unknown");err==nil{t.Fatal("inbound was persisted despite failed listener scan")}
}
