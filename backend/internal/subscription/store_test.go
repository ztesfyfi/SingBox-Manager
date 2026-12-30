package subscription

import (
	"context"
	"encoding/base64"
	"database/sql"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/ztesfyfi/SingBox-Manager/backend/internal/node"
	"github.com/ztesfyfi/SingBox-Manager/backend/internal/singbox"

	"github.com/ztesfyfi/SingBox-Manager/backend/internal/store"
)

func TestSubscriptionTokenLifecycleAndExpiration(t *testing.T) {
	db,err:=store.Open(filepath.Join(t.TempDir(),"subscriptions.db"));if err!=nil{t.Fatal(err)};defer db.Close()
	repo:=NewStore(db);ctx:=context.Background()
	record,token,err:=repo.Create(ctx,"Phones","v2ray-base64",nil);if err!=nil{t.Fatal(err)}
	if len(token)<40{t.Fatalf("token entropy encoding unexpectedly short: %d",len(token))}
	var stored string
	if err:=db.QueryRow("SELECT token_hash FROM subscriptions WHERE id=?",record.ID).Scan(&stored);err!=nil{t.Fatal(err)}
	if stored==token||strings.Contains(stored,token){t.Fatal("token stored in plaintext")}
	if _,err:=repo.LookupToken(ctx,token);err!=nil{t.Fatalf("lookup valid token: %v",err)}
	rotated,err:=repo.Rotate(ctx,record.ID);if err!=nil{t.Fatal(err)}
	if rotated==token{t.Fatal("rotation reused token")}
	if _,err:=repo.LookupToken(ctx,token);err!=sql.ErrNoRows{t.Fatalf("old token lookup error=%v",err)}
	if _,err:=repo.LookupToken(ctx,rotated);err!=nil{t.Fatalf("rotated token lookup: %v",err)}
	if err:=repo.Revoke(ctx,record.ID);err!=nil{t.Fatal(err)}
	if _,err:=repo.LookupToken(ctx,rotated);err!=sql.ErrNoRows{t.Fatalf("revoked token lookup error=%v",err)}

	expiry:=time.Now().UTC().Add(-time.Minute)
	_,expiredToken,err:=repo.Create(ctx,"Expired","v2ray-base64",&expiry);if err!=nil{t.Fatal(err)}
	if _,err:=repo.LookupToken(ctx,expiredToken);err!=sql.ErrNoRows{t.Fatalf("expired token lookup error=%v",err)}
}

func TestSubscriptionRejectsUnsupportedFormat(t *testing.T) {
	db,err:=store.Open(filepath.Join(t.TempDir(),"subscriptions.db"));if err!=nil{t.Fatal(err)};defer db.Close()
	if _,_,err:=NewStore(db).Create(context.Background(),"Bad","sing-box-json",nil);err==nil{t.Fatal("expected unsupported format rejection")}
}

func TestValidateEntriesSkipsOnlyEntryWithInvalidUUID(t *testing.T) {
	db, err := store.Open(filepath.Join(t.TempDir(), "entry-isolation.db"))
	if err != nil { t.Fatal(err) }
	defer db.Close()
	repo := node.NewRepositoryWithKey(db, []byte("0123456789abcdef0123456789abcdef"))
	ctx := context.Background()
	inbound := node.Inbound{ID:"reality-isolation",Name:"Reality",Protocol:"vless",Transport:"tcp",Security:"reality",ListenAddress:"127.0.0.1",ListenPort:19443,Enabled:true}
	if err := repo.SaveInbound(ctx, inbound); err != nil { t.Fatal(err) }
	credentials, err := singbox.GenerateRealityServerCredentials()
	if err != nil { t.Fatal(err) }
	if err := repo.SaveInboundSecret(ctx, inbound.ID, map[string]any{
		"private_key":credentials.PrivateKey,"public_key":credentials.PublicKey,"short_id":credentials.ShortID,
		"handshake_server":"www.example.com","handshake_port":443,
	}); err != nil { t.Fatal(err) }
	for _, item := range []struct{id,name,uuid string}{
		{"entry-good","Good Node","123e4567-e89b-42d3-a456-426614174000"},
		{"entry-bad","Bad Node","not-a-uuid"},
	} {
		entry := node.ClientEntry{ID:item.id,InboundID:inbound.ID,Name:item.name,EndpointHost:"edge.example.com",EndpointPort:19443,Protocol:"vless",Transport:"tcp",Security:"reality",TemplateID:"vless-reality-tcp",Fingerprint:item.id,Enabled:true}
		if err := repo.SaveEntry(ctx, entry); err != nil { t.Fatal(err) }
		if err := repo.SaveEntrySecret(ctx, entry.ID, map[string]string{"uuid":item.uuid}); err != nil { t.Fatal(err) }
	}
	checkCalls := 0
	valid, failures, err := validateEntries(ctx, repo, func(_ context.Context, config []byte) (string,error) {
		checkCalls++
		if len(config)==0 { t.Fatal("empty isolated config") }
		return "valid",nil
	})
	if err != nil { t.Fatal(err) }
	if len(valid)!=1 || valid[0].Entry.ID!="entry-good" { t.Fatalf("valid entries=%+v", valid) }
	if len(failures)!=1 || failures[0].EntryID!="entry-bad" { t.Fatalf("failures=%+v", failures) }
	if checkCalls!=1 { t.Fatalf("sing-box checker calls=%d, want 1", checkCalls) }
}

func TestBuildV2RayBase64FromValidatedEntries(t *testing.T) {
	entries := []ValidatedEntry{{
		Entry:node.ClientEntry{Name:"Good Node",EndpointHost:"edge.example.com",EndpointPort:443,Security:"reality"},
		UUID:"123e4567-e89b-42d3-a456-426614174000",RealityPublicKey:"public-key",RealityShortID:"abcd",RealityServerName:"www.example.com",
	}}
	encoded, err := buildV2RayBase64(entries)
	if err != nil { t.Fatal(err) }
	decoded, err := base64.StdEncoding.DecodeString(string(encoded))
	if err != nil { t.Fatal(err) }
	if !strings.Contains(string(decoded),"vless://") || !strings.Contains(string(decoded),"pbk=public-key") {
		t.Fatalf("unexpected V2Ray payload: %s", decoded)
	}
}
