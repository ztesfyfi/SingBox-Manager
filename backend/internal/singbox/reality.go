package singbox

import (
	"crypto/ecdh"
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"encoding/base64"
	"fmt"
	"net/netip"
	"strings"
)

type RealityCredentials struct {
	PrivateKey string `json:"private_key"`
	PublicKey string `json:"public_key"`
	ShortID string `json:"short_id"`
	UUID string `json:"uuid"`
}

type VLESSUser struct {
	Name string `json:"name"`
	UUID string `json:"uuid"`
	Flow string `json:"flow,omitempty"`
}

type RealityInboundOptions struct {
	Tag string
	Listen string
	ListenPort uint16
	HandshakeServer string
	HandshakePort uint16
	Users []VLESSUser
	Credentials RealityCredentials
}

type RealityClientOptions struct {
	Tag string
	Server string
	ServerPort uint16
	ServerName string
	UUID string
	Flow string
	PublicKey string
	ShortID string
}

func GenerateRealityCredentials() (RealityCredentials, error) {
	curve := ecdh.X25519()
	privateKey, err := curve.GenerateKey(rand.Reader)
	if err != nil { return RealityCredentials{}, fmt.Errorf("generate reality keypair: %w", err) }
	shortID := make([]byte, 4)
	if _, err := rand.Read(shortID); err != nil { return RealityCredentials{}, fmt.Errorf("generate short id: %w", err) }
	uuid := make([]byte,16)
	if _, err := rand.Read(uuid); err != nil { return RealityCredentials{}, fmt.Errorf("generate UUID: %w", err) }
	uuid[6] = (uuid[6] & 0x0f) | 0x40
	uuid[8] = (uuid[8] & 0x3f) | 0x80
	uuidText := fmt.Sprintf("%08x-%04x-%04x-%04x-%012x",
		uuid[0:4], uuid[4:6], uuid[6:8], uuid[8:10], uuid[10:16])
	return RealityCredentials{
		PrivateKey: base64.RawURLEncoding.EncodeToString(privateKey.Bytes()),
		PublicKey: base64.RawURLEncoding.EncodeToString(privateKey.PublicKey().Bytes()),
		ShortID: hex.EncodeToString(shortID),
		UUID: uuidText,
	}, nil
}

func BuildVLESSRealityInbound(o RealityInboundOptions) (map[string]any,error) {
	if strings.TrimSpace(o.Tag)=="" || o.ListenPort==0 { return nil,fmt.Errorf("inbound tag and listen port are required") }
	if _,err:=netip.ParseAddr(o.Listen);err!=nil{return nil,fmt.Errorf("listen must be an IP address: %w",err)}
	if strings.TrimSpace(o.HandshakeServer)=="" || o.HandshakePort==0{return nil,fmt.Errorf("reality handshake server and port are required")}
	if err:=validateRealityCredentials(o.Credentials);err!=nil{return nil,err}
	if len(o.Users)==0{return nil,fmt.Errorf("at least one VLESS user is required")}
	users:=make([]map[string]string,0,len(o.Users))
	seen:=map[string]bool{}
	for _,u:=range o.Users {
		if strings.TrimSpace(u.Name)=="" || !validUUID(u.UUID){return nil,fmt.Errorf("each VLESS user requires a name and valid UUID")}
		if seen[strings.ToLower(u.UUID)]{return nil,fmt.Errorf("duplicate VLESS user UUID")}
		seen[strings.ToLower(u.UUID)]=true
		if u.Flow!="" && u.Flow!="xtls-rprx-vision"{return nil,fmt.Errorf("unsupported VLESS flow %q",u.Flow)}
		user:=map[string]string{"name":u.Name,"uuid":u.UUID}
		if u.Flow!=""{user["flow"]=u.Flow};users=append(users,user)
	}
	return map[string]any{
		"type":"vless","tag":o.Tag,"listen":o.Listen,"listen_port":o.ListenPort,"users":users,
		"tls":map[string]any{"enabled":true,"reality":map[string]any{
			"enabled":true,"handshake":map[string]any{"server":o.HandshakeServer,"server_port":o.HandshakePort},
			"private_key":o.Credentials.PrivateKey,"short_id":[]string{o.Credentials.ShortID},
		}},
	},nil
}

func BuildVLESSRealityClient(o RealityClientOptions) (map[string]any,error) {
	if strings.TrimSpace(o.Server)=="" || o.ServerPort==0 || strings.TrimSpace(o.ServerName)=="" {return nil,fmt.Errorf("server, server port and server name are required")}
	if !validUUID(o.UUID){return nil,fmt.Errorf("valid VLESS UUID is required")}
	if o.Flow!="" && o.Flow!="xtls-rprx-vision"{return nil,fmt.Errorf("unsupported VLESS flow %q",o.Flow)}
	if _,err:=base64.RawURLEncoding.DecodeString(o.PublicKey);err!=nil{return nil,fmt.Errorf("invalid reality public key")}
	if len(o.ShortID)>8 || len(o.ShortID)%2!=0 {return nil,fmt.Errorf("reality short id must contain 0-8 even hexadecimal characters")}
	if _,err:=hex.DecodeString(o.ShortID);err!=nil{return nil,fmt.Errorf("invalid reality short id")}
	tls:=map[string]any{"enabled":true,"server_name":o.ServerName,"reality":map[string]any{"enabled":true,"public_key":o.PublicKey,"short_id":o.ShortID}}
	out:=map[string]any{"type":"vless","server":o.Server,"server_port":o.ServerPort,"uuid":o.UUID,"network":"tcp","tls":tls}
	if o.Tag!=""{out["tag"]=o.Tag};if o.Flow!=""{out["flow"]=o.Flow}
	return out,nil
}

func validateRealityCredentials(c RealityCredentials) error {
	privateBytes,err:=base64.RawURLEncoding.DecodeString(c.PrivateKey);if err!=nil || len(privateBytes)!=32{return fmt.Errorf("invalid reality private key")}
	publicBytes,err:=base64.RawURLEncoding.DecodeString(c.PublicKey);if err!=nil || len(publicBytes)!=32{return fmt.Errorf("invalid reality public key")}
	if len(c.ShortID)>8 || len(c.ShortID)%2!=0{return fmt.Errorf("reality short id must contain 0-8 even hexadecimal characters")}
	if _,err:=hex.DecodeString(c.ShortID);err!=nil{return fmt.Errorf("invalid reality short id")}
	if !validUUID(c.UUID){return fmt.Errorf("invalid VLESS UUID")}
	return nil
}

func validUUID(value string) bool {
	if len(value)!=36 || value[8]!='-' || value[13]!='-' || value[18]!='-' || value[23]!='-' {return false}
	compact:=strings.ReplaceAll(value,"-","")
	if len(compact)!=32{return false}
	_,err:=hex.DecodeString(compact);return err==nil
}

func MarshalConfig(value any) ([]byte,error) { return json.MarshalIndent(value,"","  ") }
