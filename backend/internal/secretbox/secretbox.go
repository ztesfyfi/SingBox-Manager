package secretbox

import (
	"crypto/aes"
	"crypto/cipher"
	"crypto/rand"
	"encoding/base64"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
)

const keySize = 32
const envelopeVersion = "v1:"

// LoadOrCreateKey loads a 256-bit master key or atomically creates it with owner-only permissions.
// Existing keys with group/other permission bits are rejected instead of silently accepted.
func LoadOrCreateKey(path string) ([]byte,error) {
	if err:=os.MkdirAll(filepath.Dir(path),0700);err!=nil{return nil,fmt.Errorf("create key directory: %w",err)}
	key,err:=os.ReadFile(path)
	if err==nil {
		info,statErr:=os.Stat(path);if statErr!=nil{return nil,statErr}
		if info.Mode().Perm()&0077!=0{return nil,fmt.Errorf("master key permissions are too broad: %o",info.Mode().Perm())}
		if len(key)!=keySize{return nil,fmt.Errorf("invalid master key length")}
		return key,nil
	}
	if !errors.Is(err,os.ErrNotExist){return nil,fmt.Errorf("read master key: %w",err)}
	key=make([]byte,keySize);if _,err:=io.ReadFull(rand.Reader,key);err!=nil{return nil,fmt.Errorf("generate master key: %w",err)}
	file,err:=os.OpenFile(path,os.O_WRONLY|os.O_CREATE|os.O_EXCL,0600)
	if err!=nil {
		if errors.Is(err,os.ErrExist){return LoadOrCreateKey(path)}
		return nil,fmt.Errorf("create master key: %w",err)
	}
	if _,err=file.Write(key);err!=nil{file.Close();os.Remove(path);return nil,fmt.Errorf("write master key: %w",err)}
	if err=file.Sync();err!=nil{file.Close();return nil,fmt.Errorf("sync master key: %w",err)}
	if err=file.Close();err!=nil{return nil,err}
	return key,nil
}

func Encrypt(key, plaintext, associatedData []byte) (string,error) {
	block,err:=aes.NewCipher(key);if err!=nil{return "",err}
	gcm,err:=cipher.NewGCM(block);if err!=nil{return "",err}
	nonce:=make([]byte,gcm.NonceSize());if _,err:=io.ReadFull(rand.Reader,nonce);err!=nil{return "",err}
	sealed:=gcm.Seal(nonce,nonce,plaintext,associatedData)
	return envelopeVersion+base64.RawStdEncoding.EncodeToString(sealed),nil
}

func Decrypt(key []byte, envelope string, associatedData []byte) ([]byte,error) {
	if len(envelope)<len(envelopeVersion)||envelope[:len(envelopeVersion)]!=envelopeVersion{return nil,fmt.Errorf("unsupported encrypted secret format")}
	sealed,err:=base64.RawStdEncoding.DecodeString(envelope[len(envelopeVersion):]);if err!=nil{return nil,fmt.Errorf("decode encrypted secret: %w",err)}
	block,err:=aes.NewCipher(key);if err!=nil{return nil,err}
	gcm,err:=cipher.NewGCM(block);if err!=nil{return nil,err}
	if len(sealed)<gcm.NonceSize()+gcm.Overhead(){return nil,fmt.Errorf("encrypted secret is truncated")}
	nonce,ciphertext:=sealed[:gcm.NonceSize()],sealed[gcm.NonceSize():]
	plaintext,err:=gcm.Open(nil,nonce,ciphertext,associatedData);if err!=nil{return nil,fmt.Errorf("decrypt secret: %w",err)}
	return plaintext,nil
}
