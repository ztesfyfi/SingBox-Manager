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
	secondEntry := node.ClientEntry{ID:"entry-second",InboundID:inbound.ID,Name:"Second Node",EndpointHost:"edge2.example.com",EndpointPort:19443,Protocol:"vless",Transport:"tcp",Security:"reality",TemplateID:"vless-reality-tcp",Fingerprint:"entry-second",Enabled:true}
	if err := repo.SaveEntry(ctx, secondEntry); err != nil { t.Fatal(err) }
	if err := repo.SaveEntrySecret(ctx, secondEntry.ID, map[string]string{"uuid":"123e4567-e89b-42d3-a456-426614174001"}); err != nil { t.Fatal(err) }
	checkCalls := 0
	valid, failures, err := validateEntries(ctx, repo, func(_ context.Context, config []byte) (string,error) {
		checkCalls++
		if len(config)==0 { t.Fatal("empty isolated config") }
		return "valid",nil
	})
	if err != nil { t.Fatal(err) }
	if len(valid)!=2 || valid[0].Entry.ID!="entry-good" || valid[1].Entry.ID!="entry-second" { t.Fatalf("valid entries=%+v", valid) }
	if len(failures)!=1 || failures[0].EntryID!="entry-bad" { t.Fatalf("failures=%+v", failures) }
	if checkCalls!=2 { t.Fatalf("sing-box checker calls=%d, want 2", checkCalls) }
	selected, selectedFailures, err := validateSelectedEntries(ctx, repo, func(_ context.Context, config []byte) (string,error) {
		return "valid", nil
	}, []string{"entry-good"})
	if err != nil { t.Fatal(err) }
	if len(selected)!=1 || selected[0].Entry.ID!="entry-good" || len(selectedFailures)!=0 {
		t.Fatalf("selected subscription entries=%+v failures=%+v", selected, selectedFailures)
	}
	reversed, _, err := validateSelectedEntries(ctx, repo, func(_ context.Context, config []byte) (string,error) { return "valid",nil }, []string{"entry-second","entry-good"})
	if err != nil { t.Fatal(err) }
	if len(reversed)!=2 || reversed[0].Entry.ID!="entry-second" || reversed[1].Entry.ID!="entry-good" { t.Fatalf("selected ordering/filtering mismatch: %+v",reversed) }
	if _,err:=db.Exec(`UPDATE client_entries SET enabled=0 WHERE id='entry-good'`);err!=nil{t.Fatal(err)}
	disabled,_,err:=validateSelectedEntries(ctx,repo,func(_ context.Context,config []byte)(string,error){t.Fatal("disabled node must not be validated");return "",nil},[]string{"entry-good"})
	if err!=nil{t.Fatal(err)}
	if len(disabled)!=0{t.Fatalf("disabled selected node was emitted: %+v",disabled)}
	if _,err:=db.Exec(`UPDATE client_entries SET enabled=1 WHERE id='entry-good'`);err!=nil{t.Fatal(err)}
	restored,_,err:=validateSelectedEntries(ctx,repo,func(_ context.Context,config []byte)(string,error){return "valid",nil},[]string{"entry-good"})
	if err!=nil{t.Fatal(err)}
	if len(restored)!=1 || restored[0].Entry.ID!="entry-good" { t.Fatalf("re-enabled selected node did not return: %+v",restored) }
	empty, _, err := validateSelectedEntries(ctx, repo, func(_ context.Context, config []byte) (string,error) {
		t.Fatal("checker must not run for an empty selection")
		return "", nil
	}, []string{})
	if err != nil { t.Fatal(err) }
	if len(empty)!=0 { t.Fatalf("empty selection unexpectedly included nodes: %+v", empty) }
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

func TestSubscriptionEntrySelectionPersistsOrderAndCanReturnToAll(t *testing.T) {
	db,err:=store.Open(filepath.Join(t.TempDir(),"selection.db"));if err!=nil{t.Fatal(err)};defer db.Close()
	ctx:=context.Background()
	subStore:=NewStore(db)
	record,token,err:=subStore.Create(ctx,"Selected","v2ray-base64",nil);if err!=nil{t.Fatal(err)}
	_,err=db.Exec(`INSERT INTO inbounds(id,name,protocol,transport,security,listen_address,listen_port,enabled,config_version,ipv6_only) VALUES('in','Inbound','vless','tcp','reality','127.0.0.1',19443,1,1,0)`)
	if err!=nil{t.Fatal(err)}
	for _,id:=range []string{"entry-a","entry-b"} {
		_,err=db.Exec(`INSERT INTO client_entries(id,inbound_id,name,endpoint_host,endpoint_port,protocol,transport,security,template_id,fingerprint,enabled,sort_order,category_tags) VALUES(?, 'in', ?, 'edge.example.com', 443, 'vless','tcp','reality','vless-reality-tcp',?,1,0,'[]')`,id,id,id)
		if err!=nil{t.Fatal(err)}
	}
	if err:=subStore.SetEntriesWithNames(ctx,record.ID,[]string{"entry-b","entry-a"},map[string]string{"entry-b":"Phone West","entry-a":"Phone East"});err!=nil{t.Fatal(err)}
	got,err:=subStore.Get(ctx,record.ID);if err!=nil{t.Fatal(err)}
	if got.EntriesMode!="selected" || len(got.SelectedEntryIDs)!=2 || got.SelectedEntryIDs[0]!="entry-b" || got.SelectedEntryIDs[1]!="entry-a" {t.Fatalf("unexpected selected entries: %+v",got)}
	if got.SelectedEntryNames["entry-b"]!="Phone West" || got.SelectedEntryNames["entry-a"]!="Phone East" { t.Fatalf("subscription aliases not persisted: %+v",got.SelectedEntryNames) }
	byToken,err:=subStore.LookupToken(ctx,token);if err!=nil{t.Fatal(err)}
	if byToken.SelectedEntryIDs[0]!="entry-b" || byToken.SelectedEntryNames["entry-b"]!="Phone West" { t.Fatalf("public token lookup lost selected order or aliases: %+v",byToken) }
	listed,err:=subStore.List(ctx);if err!=nil{t.Fatal(err)}
	if len(listed)!=1 || listed[0].EntriesMode!="selected" || listed[0].SelectedEntryIDs[0]!="entry-b" {t.Fatalf("selection missing from list: %+v",listed)}
	if err:=subStore.UseAllEntries(ctx,record.ID);err!=nil{t.Fatal(err)}
	got,err=subStore.Get(ctx,record.ID);if err!=nil{t.Fatal(err)}
	if got.EntriesMode!="all" || len(got.SelectedEntryIDs)!=0 || len(got.SelectedEntryNames)!=0 {t.Fatalf("all mode not restored: %+v",got)}
	if err:=subStore.SetEntriesWithNames(ctx,record.ID,[]string{"entry-b","entry-a"},map[string]string{"entry-a":"Phone East"});err!=nil{t.Fatal(err)}
	if _,err:=db.Exec(`DELETE FROM client_entries WHERE id='entry-b'`);err!=nil{t.Fatal(err)}
	got,err=subStore.Get(ctx,record.ID);if err!=nil{t.Fatal(err)}
	if len(got.SelectedEntryIDs)!=1 || got.SelectedEntryIDs[0]!="entry-a" || got.SelectedEntryNames["entry-a"]!="Phone East" { t.Fatalf("deleting a node did not cascade only its selection: %+v",got) }
}

func TestSubscriptionEntrySelectionRejectsUnknownAndDuplicateIDsAtomically(t *testing.T) {
	db,err:=store.Open(filepath.Join(t.TempDir(),"selection-atomic.db"));if err!=nil{t.Fatal(err)};defer db.Close()
	ctx:=context.Background();subStore:=NewStore(db)
	record,_,err:=subStore.Create(ctx,"Selected","clash-yaml",nil);if err!=nil{t.Fatal(err)}
	if err:=subStore.SetEntries(ctx,record.ID,[]string{"missing"});err==nil{t.Fatal("expected unknown entry rejection")}
	if err:=subStore.SetEntries(ctx,record.ID,[]string{"same","same"});err==nil{t.Fatal("expected duplicate entry rejection")}
	got,err:=subStore.Get(ctx,record.ID);if err!=nil{t.Fatal(err)}
	if got.EntriesMode!="all" {t.Fatalf("failed update changed selection mode: %+v",got)}
}


