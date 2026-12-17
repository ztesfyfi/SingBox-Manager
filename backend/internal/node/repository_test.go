package node_test

import (
	"context"
	"testing"

	"github.com/ztesfyfi/SingBox-Manager/backend/internal/node"
	"github.com/ztesfyfi/SingBox-Manager/backend/internal/store"
)

func testInbound(id, addr string, port uint16) node.Inbound {
	return node.Inbound{ID:id,Name:id,Protocol:"vless",Transport:"tcp",Security:"reality",ListenAddress:addr,ListenPort:port,Enabled:true}
}

func TestRepositoryInboundConflictAndEntryLifecycle(t *testing.T) {
	db,err:=store.Open(t.TempDir()+"/nodes.db");if err!=nil{t.Fatal(err)};defer db.Close()
	repo:=node.NewRepository(db);ctx:=context.Background()
	first:=testInbound("in-1","0.0.0.0",443)
	if err:=repo.SaveInbound(ctx,first);err!=nil{t.Fatal(err)}
	conflict:=testInbound("in-2","192.0.2.10",443)
	if err:=repo.SaveInbound(ctx,conflict);err==nil{t.Fatal("expected wildcard listener conflict")}
	entry:=node.ClientEntry{ID:"entry-1",InboundID:first.ID,Name:"US",EndpointHost:"example.com",EndpointPort:443,Protocol:"vless",Transport:"tcp",Security:"reality",TemplateID:"vless-reality-tcp",Fingerprint:"stable-entry-1",Enabled:true}
	if err:=repo.SaveEntry(ctx,entry);err!=nil{t.Fatal(err)}
	changed:=first;changed.Security="tls"
	if err:=repo.SaveInbound(ctx,changed);err==nil{t.Fatal("expected incompatible inbound update to be rejected")}
	if err:=repo.DeleteInbound(ctx,first.ID);err==nil{t.Fatal("expected referenced inbound deletion to be rejected")}
	items,err:=repo.ListEntries(ctx);if err!=nil{t.Fatal(err)};if len(items)!=1{t.Fatalf("entries=%d, want 1",len(items))}
	if err:=repo.DeleteEntry(ctx,entry.ID);err!=nil{t.Fatal(err)}
	if err:=repo.DeleteInbound(ctx,first.ID);err!=nil{t.Fatal(err)}
}

func TestRepositoryEntryRejectsMissingInbound(t *testing.T) {
	db,err:=store.Open(t.TempDir()+"/nodes.db");if err!=nil{t.Fatal(err)};defer db.Close()
	repo:=node.NewRepository(db)
	entry:=node.ClientEntry{ID:"entry",InboundID:"missing",Name:"node",EndpointHost:"example.com",EndpointPort:443,Protocol:"vless",Transport:"tcp",Security:"reality",TemplateID:"template",Fingerprint:"fp",Enabled:true}
	if err:=repo.SaveEntry(context.Background(),entry);err==nil{t.Fatal("expected missing inbound error")}
}
