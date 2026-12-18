package subscription

import (
	"context"
	"database/sql"
	"path/filepath"
	"strings"
	"testing"
	"time"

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
