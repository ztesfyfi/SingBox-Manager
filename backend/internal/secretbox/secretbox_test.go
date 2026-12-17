package secretbox

import (
	"os"
	"path/filepath"
	"testing"
)

func TestEncryptDecryptAndAuthenticate(t *testing.T) {
	key:=make([]byte,keySize)
	for i:=range key{key[i]=byte(i+1)}
	plain:=[]byte("reality-private-key")
	encoded,err:=Encrypt(key,plain,[]byte("inbound:one"));if err!=nil{t.Fatal(err)}
	decoded,err:=Decrypt(key,encoded,[]byte("inbound:one"));if err!=nil{t.Fatal(err)}
	if string(decoded)!=string(plain){t.Fatal("plaintext mismatch")}
	if _,err:=Decrypt(key,encoded,[]byte("inbound:two"));err==nil{t.Fatal("expected associated-data authentication failure")}
}

func TestLoadOrCreateKeyPermissionsAndStability(t *testing.T) {
	path:=filepath.Join(t.TempDir(),"private","master.key")
	first,err:=LoadOrCreateKey(path);if err!=nil{t.Fatal(err)}
	second,err:=LoadOrCreateKey(path);if err!=nil{t.Fatal(err)}
	if string(first)!=string(second){t.Fatal("master key changed between loads")}
	info,err:=os.Stat(path);if err!=nil{t.Fatal(err)}
	if info.Mode().Perm()!=0600{t.Fatalf("permissions=%o, want 600",info.Mode().Perm())}
	if err:=os.Chmod(path,0644);err!=nil{t.Fatal(err)}
	if _,err:=LoadOrCreateKey(path);err==nil{t.Fatal("expected broad permissions to be rejected")}
}
