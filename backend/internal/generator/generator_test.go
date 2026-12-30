package generator

import (
	"context"
	"path/filepath"
	"testing"

	"github.com/ztesfyfi/SingBox-Manager/backend/internal/node"
	"github.com/ztesfyfi/SingBox-Manager/backend/internal/store"
)

func TestDefaultSettingsAndPersistence(t *testing.T) {
	db,err:=store.Open(filepath.Join(t.TempDir(),"generator.db"));if err!=nil{t.Fatal(err)};defer db.Close()
	got,err:=LoadSettings(context.Background(),db);if err!=nil{t.Fatal(err)}
	if got!=DefaultSettings(){t.Fatalf("defaults=%+v",got)}
	got.CDNLimit=4
	if err:=SaveSettings(context.Background(),db,got);err!=nil{t.Fatal(err)}
	loaded,err:=LoadSettings(context.Background(),db);if err!=nil{t.Fatal(err)}
	if loaded!=got{t.Fatalf("persisted settings=%+v want %+v",loaded,got)}
}

func TestPlanEntriesEnforcesOverlappingCategoryAndGlobalLimits(t *testing.T) {
	settings:=Settings{Enabled:true,GlobalLimit:3,RealityLimit:1,CDNLimit:2,TLSLimit:1}
	existing:=[]node.ClientEntry{{ID:"old",InboundID:"in",Name:"old",EndpointHost:"old.example.com",EndpointPort:443,Protocol:"vless",Transport:"tcp",Security:"reality",TemplateID:"vless-reality-tcp",Fingerprint:"old-fp",Enabled:true}}
	candidates:=[]Candidate{
		{Priority:10,Entry:node.ClientEntry{InboundID:"in",Name:"cdn tls",EndpointHost:"cdn.example.com",EndpointPort:443,Protocol:"vless",Transport:"tcp",Security:"tls",TemplateID:"vless-tls-tcp",CategoryTags:[]string{"cdn"}}},
		{Priority:5,Entry:node.ClientEntry{InboundID:"in",Name:"reality",EndpointHost:"r.example.com",EndpointPort:443,Protocol:"vless",Transport:"tcp",Security:"reality",TemplateID:"vless-reality-tcp"}},
		{Priority:1,Entry:node.ClientEntry{InboundID:"in",Name:"extra tls",EndpointHost:"tls.example.com",EndpointPort:443,Protocol:"vless",Transport:"tcp",Security:"tls",TemplateID:"vless-tls-tcp"}},
	}
	plan,err:=PlanEntries(existing,candidates,settings);if err!=nil{t.Fatal(err)}
	if len(plan.Accepted)!=1{t.Fatalf("accepted=%d skipped=%d",len(plan.Accepted),len(plan.Skipped))}
	got:=plan.Accepted[0]
	if got.Entry.Name!="cdn tls"{t.Fatalf("priority order failed: %+v",got)}
	if len(got.Categories)!=2 || got.Categories[0]!="cdn" || got.Categories[1]!="tls"{t.Fatalf("overlapping categories lost: %+v",got.Categories)}
	if plan.GlobalRemaining!=1 || plan.CDNCount!=1 || plan.TLSCount!=1 || plan.RealityCount!=1 {t.Fatalf("incorrect quota counts: %+v",plan)}
}

func TestPlanEntriesDisabledAndZeroLimits(t *testing.T) {
	candidate:=Candidate{Entry:node.ClientEntry{InboundID:"in",EndpointHost:"x.example.com",EndpointPort:443,Protocol:"vless",Transport:"tcp",Security:"reality",TemplateID:"vless-reality-tcp"}}
	plan,err:=PlanEntries(nil,[]Candidate{candidate},Settings{Enabled:false,GlobalLimit:30,RealityLimit:10,CDNLimit:10,TLSLimit:10})
	if err!=nil{t.Fatal(err)}
	if len(plan.Skipped)!=1 || plan.Skipped[0].Reason!="automatic entry generation is disabled"{t.Fatalf("unexpected disabled plan: %+v",plan)}
	plan,err=PlanEntries(nil,[]Candidate{candidate},Settings{Enabled:true,GlobalLimit:30,RealityLimit:0,CDNLimit:10,TLSLimit:10})
	if err!=nil{t.Fatal(err)}
	if len(plan.Accepted)!=0 || len(plan.Skipped)!=1 {t.Fatalf("zero category limit was not enforced: %+v",plan)}
}

func TestFingerprintStableAcrossHostCaseAndWhitespace(t *testing.T) {
	a := node.ClientEntry{InboundID: "IN", EndpointHost: " EDGE.EXAMPLE.COM. ", EndpointPort: 443, Protocol: "vless", Transport: "tcp", Security: "tls", TemplateID: "VLESS-TLS-TCP"}
	b := node.ClientEntry{InboundID: "in", EndpointHost: "edge.example.com", EndpointPort: 443, Protocol: "vless", Transport: "tcp", Security: "tls", TemplateID: "vless-tls-tcp"}
	if Fingerprint(a) != Fingerprint(b) {
		t.Fatal("fingerprint should be stable for normalized DNS endpoint inputs")
	}
}

func TestFingerprintCanonicalizesEquivalentIPAddresses(t *testing.T) {
	tests := []struct {
		name string
		a    string
		b    string
	}{
		{name: "ipv4 mapped ipv6", a: "::ffff:192.0.2.10", b: "192.0.2.10"},
		{name: "ipv6 expanded", a: "2001:0db8:0000:0000:0000:0000:0000:0001", b: "2001:db8::1"},
		{name: "bracketed ipv6", a: "[2001:db8::1]", b: "2001:db8::1"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			a := node.ClientEntry{InboundID: "in", EndpointHost: tt.a, EndpointPort: 443, Protocol: "vless", Transport: "tcp", Security: "tls", TemplateID: "vless-tls-tcp"}
			b := a
			b.EndpointHost = tt.b
			if Fingerprint(a) != Fingerprint(b) {
				t.Fatalf("equivalent IP endpoints produced different fingerprints: %q and %q", tt.a, tt.b)
			}
		})
	}
}
