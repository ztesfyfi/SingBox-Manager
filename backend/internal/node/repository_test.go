package node_test

import (
	"context"
	"database/sql"
	"strings"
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

func TestRepositoryEncryptsSecretsAndBindsAAD(t *testing.T) {
	ctx:=context.Background()
	db,err:=store.Open(t.TempDir()+"/secrets.db");if err!=nil{t.Fatal(err)};defer db.Close()
	key:=[]byte("0123456789abcdef0123456789abcdef")
	repo:=node.NewRepositoryWithKey(db,key)
	in:=testInbound("secure-in","127.0.0.1",8443)
	if err:=repo.SaveInbound(ctx,in);err!=nil{t.Fatal(err)}
	secret:=map[string]string{"private_key":"do-not-store-in-plaintext","short_id":"a1b2"}
	if err:=repo.SaveInboundSecret(ctx,in.ID,secret);err!=nil{t.Fatal(err)}
	var raw string
	if err:=db.QueryRow("SELECT encrypted_payload FROM inbound_secrets WHERE inbound_id=?",in.ID).Scan(&raw);err!=nil{t.Fatal(err)}
	if strings.Contains(raw,secret["private_key"]){t.Fatal("secret was stored in plaintext")}
	var got map[string]string
	if err:=repo.GetInboundSecret(ctx,in.ID,&got);err!=nil{t.Fatal(err)}
	if got["private_key"]!=secret["private_key"]{t.Fatal("decrypted secret mismatch")}
	wrongKeyRepo:=node.NewRepositoryWithKey(db,[]byte("abcdef0123456789abcdef0123456789"))
	if err:=wrongKeyRepo.GetInboundSecret(ctx,in.ID,&got);err==nil{t.Fatal("expected wrong-key authentication failure")}
	if err:=repo.GetInboundSecret(ctx,"other-inbound",&got);err!=sql.ErrNoRows{t.Fatalf("missing secret error=%v",err)}
}

func TestRepositoryPersistsIPv6Only(t *testing.T) {
	ctx:=context.Background()
	db,err:=store.Open(t.TempDir()+"/ipv6.db");if err!=nil{t.Fatal(err)};defer db.Close()
	repo:=node.NewRepository(db)
	in:=testInbound("v6","::",443);in.IPv6Only=true
	if err:=repo.SaveInbound(ctx,in);err!=nil{t.Fatal(err)}
	got,err:=repo.GetInbound(ctx,in.ID);if err!=nil{t.Fatal(err)}
	if !got.IPv6Only{t.Fatal("IPv6Only flag was not persisted")}
}

func TestSaveGeneratedBatchIsAtomicAndEnforcesQuotas(t *testing.T) {
	ctx:=context.Background()
	db,err:=store.Open(t.TempDir()+"/generated.db");if err!=nil{t.Fatal(err)};defer db.Close()
	repo:=node.NewRepositoryWithKey(db,[]byte("0123456789abcdef0123456789abcdef"))
	in:=testInbound("tls-in","127.0.0.1",18447);in.Security="tls"
	if err:=repo.SaveInbound(ctx,in);err!=nil{t.Fatal(err)}
	entries:=[]node.ClientEntry{
		{ID:"generated-1",InboundID:in.ID,Name:"one",EndpointHost:"one.example.com",EndpointPort:443,Protocol:"vless",Transport:"tcp",Security:"tls",TemplateID:"vless-tls-tcp",Fingerprint:"generated-fp-1",Enabled:true},
		{ID:"generated-2",InboundID:in.ID,Name:"two",EndpointHost:"two.example.com",EndpointPort:443,Protocol:"vless",Transport:"tcp",Security:"tls",TemplateID:"vless-tls-tcp",Fingerprint:"generated-fp-2",Enabled:true},
	}
	uuids:=[]string{"11111111-1111-4111-8111-111111111111","22222222-2222-4222-8222-222222222222"}
	limits:=node.EntryLimits{Global:10,Reality:10,CDN:10,TLS:1}
	if err:=repo.SaveGeneratedBatch(ctx,entries,uuids,limits);err==nil{t.Fatal("expected TLS category quota rejection")}
	items,err:=repo.ListEntries(ctx);if err!=nil{t.Fatal(err)}
	if len(items)!=0{t.Fatalf("failed batch partially committed %d entries",len(items))}
	if err:=repo.SaveGeneratedBatch(ctx,entries[:1],uuids[:1],limits);err!=nil{t.Fatal(err)}
	items,err=repo.ListEntries(ctx);if err!=nil{t.Fatal(err)}
	if len(items)!=1||items[0].ID!="generated-1"{t.Fatalf("unexpected committed entries: %+v",items)}
	var secretCount int
	if err:=db.QueryRow("SELECT COUNT(*) FROM client_entry_secrets").Scan(&secretCount);err!=nil{t.Fatal(err)}
	if secretCount!=1{t.Fatalf("secret rows=%d, want 1",secretCount)}
}

func TestRepositoryEntryCannotMoveBetweenInbounds(t *testing.T) {
	ctx := context.Background()
	db, err := store.Open(t.TempDir()+"/move.db")
	if err != nil { t.Fatal(err) }
	defer db.Close()
	repo := node.NewRepository(db)
	first := testInbound("first", "127.0.0.1", 18443)
	second := testInbound("second", "127.0.0.1", 18444)
	if err := repo.SaveInbound(ctx, first); err != nil { t.Fatal(err) }
	if err := repo.SaveInbound(ctx, second); err != nil { t.Fatal(err) }
	entry := node.ClientEntry{ID:"stable-entry", InboundID:first.ID, Name:"entry", EndpointHost:"edge.example.com", EndpointPort:443, Protocol:"vless", Transport:"tcp", Security:"reality", TemplateID:"vless-reality-tcp", Fingerprint:"stable-fp", Enabled:true}
	if err := repo.SaveEntry(ctx, entry); err != nil { t.Fatal(err) }
	entry.InboundID = second.ID
	if err := repo.SaveEntry(ctx, entry); err == nil { t.Fatal("expected inbound reassignment to be rejected") }
	stored, err := repo.ListEntries(ctx)
	if err != nil { t.Fatal(err) }
	if len(stored) != 1 || stored[0].InboundID != first.ID { t.Fatalf("entry binding changed unexpectedly: %#v", stored) }
}

func TestSaveInboundVersionedRejectsStaleAndImmutableChanges(t *testing.T) {
	ctx := context.Background()
	db, err := store.Open(t.TempDir()+"/versioned.db")
	if err != nil { t.Fatal(err) }
	defer db.Close()
	repo := node.NewRepository(db)
	in := testInbound("versioned", "127.0.0.1", 18443)
	if err := repo.SaveInboundVersioned(ctx, in, 0); err != nil { t.Fatal(err) }
	stored, err := repo.GetInbound(ctx, in.ID)
	if err != nil { t.Fatal(err) }
	if stored.ConfigVersion != 1 { t.Fatalf("initial config version=%d want 1", stored.ConfigVersion) }
	stale := stored
	stale.Name = "stale write"
	if err := repo.SaveInboundVersioned(ctx, stale, 0); err == nil { t.Fatal("expected stale version rejection") }
	current := stored
	current.Name = "renamed"
	current.ListenPort = 18444
	if err := repo.SaveInboundVersioned(ctx, current, stored.ConfigVersion); err != nil { t.Fatal(err) }
	updated, err := repo.GetInbound(ctx, in.ID)
	if err != nil { t.Fatal(err) }
	if updated.ConfigVersion != 2 || updated.Name != "renamed" || updated.ListenPort != 18444 { t.Fatalf("unexpected updated inbound: %+v", updated) }
	changedSecurity := updated
	changedSecurity.Security = "tls"
	if err := repo.SaveInboundVersioned(ctx, changedSecurity, updated.ConfigVersion); err == nil { t.Fatal("expected immutable security change rejection") }
}

func TestSaveGeneratedBatchConcurrentWritersCannotExceedQuotas(t *testing.T) {
	ctx := context.Background()
	db, err := store.Open(t.TempDir()+"/generated-concurrent.db")
	if err != nil { t.Fatal(err) }
	defer db.Close()
	repo := node.NewRepositoryWithKey(db, []byte("0123456789abcdef0123456789abcdef"))
	in := testInbound("tls-concurrent", "127.0.0.1", 18448)
	in.Security = "tls"
	if err := repo.SaveInbound(ctx, in); err != nil { t.Fatal(err) }
	limits := node.EntryLimits{Global: 1, Reality: 10, CDN: 10, TLS: 1}
	makeBatch := func(id, host, uuid string) ([]node.ClientEntry, []string) {
		return []node.ClientEntry{{ID:id, InboundID:in.ID, Name:id, EndpointHost:host, EndpointPort:443, Protocol:"vless", Transport:"tcp", Security:"tls", TemplateID:"vless-tls-tcp", Fingerprint:"fp-"+id, Enabled:true}}, []string{uuid}
	}
	entriesA, uuidsA := makeBatch("concurrent-a", "a.example.com", "11111111-1111-4111-8111-111111111111")
	entriesB, uuidsB := makeBatch("concurrent-b", "b.example.com", "22222222-2222-4222-8222-222222222222")
	start := make(chan struct{})
	errs := make(chan error, 2)
	go func() { <-start; errs <- repo.SaveGeneratedBatch(ctx, entriesA, uuidsA, limits) }()
	go func() { <-start; errs <- repo.SaveGeneratedBatch(ctx, entriesB, uuidsB, limits) }()
	close(start)
	errA, errB := <-errs, <-errs
	successes, failures := 0, 0
	for _, result := range []error{errA, errB} { if result == nil { successes++ } else { failures++ } }
	if successes != 1 || failures != 1 { t.Fatalf("concurrent quota writes: successes=%d failures=%d errors=(%v, %v)", successes, failures, errA, errB) }
	items, err := repo.ListEntries(ctx)
	if err != nil { t.Fatal(err) }
	if len(items) != 1 { t.Fatalf("stored entries=%d, quota permits exactly one", len(items)) }
	var secrets int
	if err := db.QueryRowContext(ctx, "SELECT COUNT(*) FROM client_entry_secrets").Scan(&secrets); err != nil { t.Fatal(err) }
	if secrets != 1 { t.Fatalf("secret rows=%d, want one atomic entry+secret pair", secrets) }
}
