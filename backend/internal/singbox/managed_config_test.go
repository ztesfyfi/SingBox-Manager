package singbox

import (
	"context"
	"encoding/json"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	"github.com/ztesfyfi/SingBox-Manager/backend/internal/node"
	"github.com/ztesfyfi/SingBox-Manager/backend/internal/store"
)

func TestBuildManagedConfigAggregatesEnabledEntries(t *testing.T) {
	db, err := store.Open(filepath.Join(t.TempDir(), "manager.db"))
	if err != nil { t.Fatal(err) }
	defer db.Close()
	key := make([]byte, 32)
	for i := range key { key[i] = byte(i + 1) }
	repo := node.NewRepositoryWithKey(db, key)
	ctx := context.Background()

	in := node.Inbound{ID:"edge-a", Name:"Edge A", Protocol:"vless", Transport:"tcp", Security:"reality", ListenAddress:"0.0.0.0", ListenPort:24443, Enabled:true}
	if err := repo.SaveInbound(ctx, in); err != nil { t.Fatal(err) }
	creds, err := GenerateRealityServerCredentials()
	if err != nil { t.Fatal(err) }
	if err := repo.SaveInboundSecret(ctx, in.ID, map[string]any{
		"private_key":creds.PrivateKey, "public_key":creds.PublicKey, "short_id":creds.ShortID,
		"handshake_server":"www.example.com", "handshake_port":443,
	}); err != nil { t.Fatal(err) }

	for _, item := range []struct{id,name,uuid string; enabled bool}{
		{"entry-a","Phone","11111111-1111-4111-8111-111111111111",true},
		{"entry-b","Laptop","22222222-2222-4222-8222-222222222222",true},
		{"entry-c","Disabled","33333333-3333-4333-8333-333333333333",false},
	} {
		entry := node.ClientEntry{ID:item.id, InboundID:in.ID, Name:item.name, EndpointHost:"node.example.com", EndpointPort:24443,
			Protocol:"vless", Transport:"tcp", Security:"reality", TemplateID:"vless-reality-tcp", Fingerprint:item.id, Enabled:item.enabled}
		if err := repo.SaveEntry(ctx, entry); err != nil { t.Fatal(err) }
		if err := repo.SaveEntrySecret(ctx, item.id, map[string]string{"uuid":item.uuid}); err != nil { t.Fatal(err) }
	}

	encoded, err := BuildManagedConfig(ctx, repo)
	if err != nil { t.Fatal(err) }
	var root struct {
		Inbounds []struct {
			Tag string `json:"tag"`
			Users []struct { Name string `json:"name"`; UUID string `json:"uuid"` } `json:"users"`
			TLS struct { Reality struct { PrivateKey string `json:"private_key"` } `json:"reality"` } `json:"tls"`
		} `json:"inbounds"`
	}
	if err := json.Unmarshal(encoded, &root); err != nil { t.Fatal(err) }
	if len(root.Inbounds) != 1 { t.Fatalf("expected one inbound, got %d", len(root.Inbounds)) }
	got := root.Inbounds[0]
	if got.Tag != "managed-edge-a" || len(got.Users) != 2 { t.Fatalf("unexpected inbound/users: %+v", got) }
	if got.TLS.Reality.PrivateKey != creds.PrivateKey { t.Fatal("server private key missing from server config") }
	if strings.Contains(string(encoded), "node.example.com") { t.Fatal("client-only endpoint leaked into server config") }
	if strings.Contains(string(encoded), "entry-c") { t.Fatal("disabled entry leaked into server config") }
	if _, err := exec.LookPath("sing-box"); err == nil {
		if output, checkErr := New().CheckConfig(ctx, encoded); checkErr != nil { t.Fatalf("pinned sing-box rejected managed config: %v: %s", checkErr, output) }
	}
}

func TestBuildManagedConfigRejectsEnabledInboundWithoutUsers(t *testing.T) {
	db, err := store.Open(filepath.Join(t.TempDir(), "manager.db"))
	if err != nil { t.Fatal(err) }
	defer db.Close()
	repo := node.NewRepositoryWithKey(db, make([]byte, 32))
	if err := repo.SaveInbound(context.Background(), node.Inbound{ID:"empty",Name:"Empty",Protocol:"vless",Transport:"tcp",Security:"reality",ListenAddress:"127.0.0.1",ListenPort:24444,Enabled:true}); err != nil { t.Fatal(err) }
	if _, err := BuildManagedConfig(context.Background(), repo); err == nil || !strings.Contains(err.Error(), "no enabled client entries") {
		t.Fatalf("expected empty inbound rejection, got %v", err)
	}
}

func TestBuildManagedConfigAllowsDirectOnlyWhenNoInboundsExist(t *testing.T) {
	db, err := store.Open(filepath.Join(t.TempDir(), "manager.db"))
	if err != nil { t.Fatal(err) }
	defer db.Close()
	repo := node.NewRepositoryWithKey(db, make([]byte, 32))
	encoded, err := BuildManagedConfig(context.Background(), repo)
	if err != nil { t.Fatal(err) }
	var root struct {
		Inbounds []any `json:"inbounds"`
		Outbounds []struct { Type string `json:"type"`; Tag string `json:"tag"` } `json:"outbounds"`
		Route struct { Final string `json:"final"` } `json:"route"`
	}
	if err := json.Unmarshal(encoded, &root); err != nil { t.Fatal(err) }
	if len(root.Inbounds) != 0 { t.Fatalf("expected no inbounds, got %d", len(root.Inbounds)) }
	if len(root.Outbounds) != 1 || root.Outbounds[0].Type != "direct" || root.Outbounds[0].Tag != "direct" || root.Route.Final != "direct" {
		t.Fatalf("unexpected direct-only config: %s", encoded)
	}
	if _, err := exec.LookPath("sing-box"); err == nil {
		if output, checkErr := New().CheckConfig(context.Background(), encoded); checkErr != nil { t.Fatalf("sing-box rejected direct-only config: %v: %s", checkErr, output) }
	}
}
