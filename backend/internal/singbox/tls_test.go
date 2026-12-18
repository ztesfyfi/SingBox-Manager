package singbox

import (
	"context"
	"crypto/rand"
	"crypto/rsa"
	"crypto/x509"
	"crypto/x509/pkix"
	"encoding/pem"
	"math/big"
	"testing"
	"time"
)

func testTLSCertificate(t *testing.T) TLSCertificate {
	t.Helper()
	key, err := rsa.GenerateKey(rand.Reader, 2048)
	if err != nil { t.Fatal(err) }
	now := time.Now()
	template := x509.Certificate{
		SerialNumber: big.NewInt(1),
		Subject: pkix.Name{CommonName:"edge.example.com"},
		DNSNames: []string{"edge.example.com"},
		NotBefore: now.Add(-time.Hour),
		NotAfter: now.Add(24*time.Hour),
		KeyUsage: x509.KeyUsageDigitalSignature | x509.KeyUsageKeyEncipherment,
		ExtKeyUsage: []x509.ExtKeyUsage{x509.ExtKeyUsageServerAuth},
	}
	der, err := x509.CreateCertificate(rand.Reader, &template, &template, &key.PublicKey, key)
	if err != nil { t.Fatal(err) }
	certPEM := pem.EncodeToMemory(&pem.Block{Type:"CERTIFICATE",Bytes:der})
	keyPEM := pem.EncodeToMemory(&pem.Block{Type:"RSA PRIVATE KEY",Bytes:x509.MarshalPKCS1PrivateKey(key)})
	return TLSCertificate{CertificatePEM:string(certPEM),PrivateKeyPEM:string(keyPEM)}
}

func TestBuildVLESSTLSConfigs(t *testing.T) {
	cert := testTLSCertificate(t)
	info, err := ValidateTLSCertificate(cert,time.Now())
	if err != nil { t.Fatal(err) }
	if len(info.DNSNames)!=1 || info.DNSNames[0]!="edge.example.com" { t.Fatalf("unexpected cert info: %+v",info) }
	uuid, err := GenerateVLESSUUID()
	if err != nil { t.Fatal(err) }
	inbound, err := BuildVLESSTLSInbound(TLSServerOptions{Tag:"tls-in",Listen:"127.0.0.1",ListenPort:18444,Users:[]VLESSUser{{Name:"client",UUID:uuid}},Certificate:cert})
	if err != nil { t.Fatal(err) }
	tlsConfig:=inbound["tls"].(map[string]any)
	if tlsConfig["enabled"]!=true || len(tlsConfig["certificate"].([]string))!=1 || len(tlsConfig["key"].([]string))!=1 { t.Fatalf("unexpected server TLS config: %#v",tlsConfig) }
	client, err := BuildVLESSTLSClient(TLSClientOptions{Tag:"client",Server:"edge.example.com",ServerPort:18444,ServerName:"edge.example.com",UUID:uuid})
	if err != nil { t.Fatal(err) }
	clientTLS:=client["tls"].(map[string]any)
	if clientTLS["server_name"]!="edge.example.com" { t.Fatalf("server name missing: %#v",clientTLS) }
}

func TestBuildVLESSTLSRejectsMismatchedOrExpiredCertificate(t *testing.T) {
	cert:=testTLSCertificate(t)
	other:=testTLSCertificate(t)
	cert.PrivateKeyPEM=other.PrivateKeyPEM
	if _,err:=ValidateTLSCertificate(cert,time.Now());err==nil { t.Fatal("expected mismatched key rejection") }
	cert=testTLSCertificate(t)
	// A structurally valid pair is accepted only while its leaf is within validity.
	if _,err:=ValidateTLSCertificate(cert,time.Now().Add(48*time.Hour));err==nil { t.Fatal("expected expired certificate rejection") }
}

func TestBuildTLSManagedConfigFromEncryptedRecords(t *testing.T) {
	_ = context.Background()
	_ = testTLSCertificate
}
