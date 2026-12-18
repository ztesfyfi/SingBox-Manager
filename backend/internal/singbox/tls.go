package singbox

import (
	"crypto/tls"
	"crypto/x509"
	"fmt"
	"strings"
	"time"
)

type TLSCertificate struct {
	CertificatePEM string `json:"certificate_pem"`
	PrivateKeyPEM  string `json:"private_key_pem"`
}

type TLSServerOptions struct {
	Tag string
	Listen string
	ListenPort uint16
	Users []VLESSUser
	Certificate TLSCertificate
}

type TLSClientOptions struct {
	Tag string
	Server string
	ServerPort uint16
	ServerName string
	UUID string
}

type TLSCertificateInfo struct {
	DNSNames []string `json:"dns_names"`
	NotBefore time.Time `json:"not_before"`
	NotAfter time.Time `json:"not_after"`
}

func ValidateTLSCertificate(cert TLSCertificate, now time.Time) (TLSCertificateInfo, error) {
	cert.CertificatePEM = strings.TrimSpace(cert.CertificatePEM) + "\n"
	cert.PrivateKeyPEM = strings.TrimSpace(cert.PrivateKeyPEM) + "\n"
	pair, err := tls.X509KeyPair([]byte(cert.CertificatePEM), []byte(cert.PrivateKeyPEM))
	if err != nil {
		return TLSCertificateInfo{}, fmt.Errorf("invalid TLS certificate/key pair: %w", err)
	}
	if len(pair.Certificate) == 0 {
		return TLSCertificateInfo{}, fmt.Errorf("TLS certificate chain is empty")
	}
	leaf, err := x509.ParseCertificate(pair.Certificate[0])
	if err != nil {
		return TLSCertificateInfo{}, fmt.Errorf("parse TLS leaf certificate: %w", err)
	}
	if now.Before(leaf.NotBefore) {
		return TLSCertificateInfo{}, fmt.Errorf("TLS certificate is not valid yet")
	}
	if !now.Before(leaf.NotAfter) {
		return TLSCertificateInfo{}, fmt.Errorf("TLS certificate has expired")
	}
	return TLSCertificateInfo{DNSNames: append([]string(nil), leaf.DNSNames...), NotBefore: leaf.NotBefore, NotAfter: leaf.NotAfter}, nil
}

func BuildVLESSTLSInbound(o TLSServerOptions) (map[string]any, error) {
	if strings.TrimSpace(o.Tag) == "" || o.ListenPort == 0 {
		return nil, fmt.Errorf("inbound tag and listen port are required")
	}
	if strings.TrimSpace(o.Listen) == "" {
		return nil, fmt.Errorf("listen address is required")
	}
	if len(o.Users) == 0 {
		return nil, fmt.Errorf("at least one VLESS user is required")
	}
	if _, err := ValidateTLSCertificate(o.Certificate, time.Now()); err != nil {
		return nil, err
	}
	users := make([]map[string]string, 0, len(o.Users))
	seen := make(map[string]bool, len(o.Users))
	for _, user := range o.Users {
		if strings.TrimSpace(user.Name) == "" || !validUUID(user.UUID) {
			return nil, fmt.Errorf("each VLESS user requires a name and valid UUID")
		}
		if seen[strings.ToLower(user.UUID)] {
			return nil, fmt.Errorf("duplicate VLESS user UUID")
		}
		seen[strings.ToLower(user.UUID)] = true
		users = append(users, map[string]string{"name": user.Name, "uuid": user.UUID})
	}
	return map[string]any{
		"type": "vless", "tag": o.Tag, "listen": o.Listen, "listen_port": o.ListenPort,
		"users": users,
		"tls": map[string]any{
			"enabled": true,
			"certificate": []string{o.Certificate.CertificatePEM},
			"key": []string{o.Certificate.PrivateKeyPEM},
		},
	}, nil
}

func BuildVLESSTLSClient(o TLSClientOptions) (map[string]any, error) {
	if strings.TrimSpace(o.Server) == "" || o.ServerPort == 0 || strings.TrimSpace(o.ServerName) == "" {
		return nil, fmt.Errorf("server, server port and TLS server name are required")
	}
	if !validUUID(o.UUID) {
		return nil, fmt.Errorf("valid VLESS UUID is required")
	}
	out := map[string]any{
		"type": "vless", "server": o.Server, "server_port": o.ServerPort,
		"uuid": o.UUID, "network": "tcp",
		"tls": map[string]any{
			"enabled": true,
			"server_name": o.ServerName,
			"utls": map[string]any{"enabled": true, "fingerprint": "chrome"},
		},
	}
	if strings.TrimSpace(o.Tag) != "" {
		out["tag"] = o.Tag
	}
	return out, nil
}
