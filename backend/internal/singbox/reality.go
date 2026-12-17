package singbox

import (
	"bytes"
	"crypto/ecdh"
	"crypto/rand"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"net/netip"
	"strings"
)

type RealityCredentials struct { PrivateKey string `json:"private_key"`; PublicKey string `json:"public_key"`; ShortID string `json:"short_id"`; UUID string `json:"uuid,omitempty"` }
type RealityServerCredentials struct { PrivateKey string `json:"private_key"`; PublicKey string `json:"public_key"`; ShortID string `json:"short_id"` }
type VLESSUser struct { Name string `json:"name"`; UUID string `json:"uuid"`; Flow string `json:"flow,omitempty"` }
type RealityInboundOptions struct { Tag,Listen string; ListenPort uint16; HandshakeServer string; HandshakePort uint16; Users []VLESSUser; Credentials RealityCredentials }
type RealityClientOptions struct { Tag,Server string; ServerPort uint16; ServerName,UUID,Flow,PublicKey,ShortID string }

func GenerateRealityServerCredentials()(RealityServerCredentials,error){
	key,err:=ecdh.X25519().GenerateKey(rand.Reader);if err!=nil{return RealityServerCredentials{},fmt.Errorf("generate reality keypair: %w",err)}
	sid:=make([]byte,4);if _,err:=rand.Read(sid);err!=nil{return RealityServerCredentials{},fmt.Errorf("generate short id: %w",err)}
	return RealityServerCredentials{PrivateKey:base64.RawURLEncoding.EncodeToString(key.Bytes()),PublicKey:base64.RawURLEncoding.EncodeToString(key.PublicKey().Bytes()),ShortID:hex.EncodeToString(sid)},nil
}
func GenerateVLESSUUID()(string,error){b:=make([]byte,16);if _,err:=rand.Read(b);err!=nil{return "",fmt.Errorf("generate UUID: %w",err)};b[6]=(b[6]&0x0f)|0x40;b[8]=(b[8]&0x3f)|0x80;return fmt.Sprintf("%08x-%04x-%04x-%04x-%012x",b[0:4],b[4:6],b[6:8],b[8:10],b[10:16]),nil}
func GenerateRealityCredentials()(RealityCredentials,error){s,err:=GenerateRealityServerCredentials();if err!=nil{return RealityCredentials{},err};u,err:=GenerateVLESSUUID();if err!=nil{return RealityCredentials{},err};return RealityCredentials{PrivateKey:s.PrivateKey,PublicKey:s.PublicKey,ShortID:s.ShortID,UUID:u},nil}
func BuildVLESSRealityInbound(o RealityInboundOptions)(map[string]any,error){
	if strings.TrimSpace(o.Tag)==""||o.ListenPort==0{return nil,fmt.Errorf("inbound tag and listen port are required")}
	if _,err:=netip.ParseAddr(o.Listen);err!=nil{return nil,fmt.Errorf("listen must be an IP address: %w",err)}
	if !ValidHandshakeHost(o.HandshakeServer)||o.HandshakePort==0{return nil,fmt.Errorf("valid REALITY handshake server and port are required")}
	if err:=validateRealityServerCredentials(o.Credentials);err!=nil{return nil,err}
	if len(o.Users)==0{return nil,fmt.Errorf("at least one VLESS user is required")}
	users:=make([]map[string]string,0,len(o.Users));seen:=map[string]bool{}
	for _,u:=range o.Users{if strings.TrimSpace(u.Name)==""||!validUUID(u.UUID){return nil,fmt.Errorf("each VLESS user requires a name and valid UUID")};if seen[strings.ToLower(u.UUID)]{return nil,fmt.Errorf("duplicate VLESS user UUID")};seen[strings.ToLower(u.UUID)]=true;if u.Flow!=""&&u.Flow!="xtls-rprx-vision"{return nil,fmt.Errorf("unsupported VLESS flow %q",u.Flow)};item:=map[string]string{"name":u.Name,"uuid":u.UUID};if u.Flow!=""{item["flow"]=u.Flow};users=append(users,item)}
	return map[string]any{"type":"vless","tag":o.Tag,"listen":o.Listen,"listen_port":o.ListenPort,"users":users,"tls":map[string]any{"enabled":true,"reality":map[string]any{"enabled":true,"handshake":map[string]any{"server":o.HandshakeServer,"server_port":o.HandshakePort},"private_key":o.Credentials.PrivateKey,"short_id":[]string{o.Credentials.ShortID}}}},nil
}
func BuildVLESSRealityClient(o RealityClientOptions)(map[string]any,error){
	if strings.TrimSpace(o.Server)==""||o.ServerPort==0||strings.TrimSpace(o.ServerName)==""{return nil,fmt.Errorf("server, server port and server name are required")};if !validUUID(o.UUID){return nil,fmt.Errorf("valid VLESS UUID is required")};if o.Flow!=""&&o.Flow!="xtls-rprx-vision"{return nil,fmt.Errorf("unsupported VLESS flow %q",o.Flow)}
	p,err:=base64.RawURLEncoding.DecodeString(o.PublicKey);if err!=nil||len(p)!=32{return nil,fmt.Errorf("invalid reality public key")};if len(o.ShortID)>8||len(o.ShortID)%2!=0{return nil,fmt.Errorf("reality short id must contain 0-8 even hexadecimal characters")};if _,err:=hex.DecodeString(o.ShortID);err!=nil{return nil,fmt.Errorf("invalid reality short id")}
	tls:=map[string]any{"enabled":true,"server_name":o.ServerName,"utls":map[string]any{"enabled":true,"fingerprint":"chrome"},"reality":map[string]any{"enabled":true,"public_key":o.PublicKey,"short_id":o.ShortID}}
	out:=map[string]any{"type":"vless","server":o.Server,"server_port":o.ServerPort,"uuid":o.UUID,"network":"tcp","tls":tls};if o.Tag!=""{out["tag"]=o.Tag};if o.Flow!=""{out["flow"]=o.Flow};return out,nil
}
func validateRealityServerCredentials(c RealityCredentials)error{
	privateBytes,err:=base64.RawURLEncoding.DecodeString(c.PrivateKey);if err!=nil||len(privateBytes)!=32{return fmt.Errorf("invalid reality private key")}
	publicBytes,err:=base64.RawURLEncoding.DecodeString(c.PublicKey);if err!=nil||len(publicBytes)!=32{return fmt.Errorf("invalid reality public key")}
	privateKey,err:=ecdh.X25519().NewPrivateKey(privateBytes);if err!=nil{return fmt.Errorf("invalid reality private key")};if !bytes.Equal(privateKey.PublicKey().Bytes(),publicBytes){return fmt.Errorf("reality public key does not match private key")}
	if len(c.ShortID)>8||len(c.ShortID)%2!=0{return fmt.Errorf("reality short id must contain 0-8 even hexadecimal characters")};if _,err:=hex.DecodeString(c.ShortID);err!=nil{return fmt.Errorf("invalid reality short id")};return nil
}
func validateRealityCredentials(c RealityCredentials)error{if err:=validateRealityServerCredentials(c);err!=nil{return err};if !validUUID(c.UUID){return fmt.Errorf("invalid VLESS UUID")};return nil}
func ValidHandshakeHost(host string)bool{
	if strings.TrimSpace(host)!=host||host==""{return false};if _,err:=netip.ParseAddr(host);err==nil{return true};if len(host)>253{return false}
	for _,label:=range strings.Split(host,"."){if len(label)==0||len(label)>63||label[0]=='-'||label[len(label)-1]=='-'{return false};for _,r:=range label{if !(r>='a'&&r<='z'||r>='A'&&r<='Z'||r>='0'&&r<='9'||r=='-'){return false}}};return true
}
func validUUID(v string)bool{if len(v)!=36||v[8]!='-'||v[13]!='-'||v[18]!='-'||v[23]!='-'{return false};s:=strings.ReplaceAll(v,"-","");if len(s)!=32{return false};_,err:=hex.DecodeString(s);return err==nil}
func MarshalConfig(v any)([]byte,error){return json.MarshalIndent(v,"","  ")}
