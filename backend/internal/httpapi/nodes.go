package httpapi

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"database/sql"
	"net/http"
	"os"
	"path/filepath"

	"github.com/ztesfyfi/SingBox-Manager/backend/internal/configapply"
	"strings"
	"time"

	"github.com/ztesfyfi/SingBox-Manager/backend/internal/generator"
	"github.com/ztesfyfi/SingBox-Manager/backend/internal/node"
	"github.com/ztesfyfi/SingBox-Manager/backend/internal/portscan"
	"github.com/ztesfyfi/SingBox-Manager/backend/internal/singbox"
)

type nodeAPI struct { repo *node.Repository; scanListeners func(context.Context)([]portscan.Listener,error); configPath string; applyTransaction *configapply.Transaction; auditApply func(*http.Request,string,string,string) }
type inboundRequest struct { ID string `json:"id"`; ExpectedConfigVersion int64 `json:"expected_config_version"`; Name string `json:"name"`; Protocol string `json:"protocol"`; Transport string `json:"transport"`; Security string `json:"security"`; ListenAddress string `json:"listen_address"`; ListenPort uint16 `json:"listen_port"`; IPv6Only bool `json:"ipv6_only"`; Enabled bool `json:"enabled"` }
type entryRequest struct { ID string `json:"id"`; InboundID string `json:"inbound_id"`; Name string `json:"name"`; EndpointHost string `json:"endpoint_host"`; EndpointPort uint16 `json:"endpoint_port"`; Protocol string `json:"protocol"`; Transport string `json:"transport"`; Security string `json:"security"`; TemplateID string `json:"template_id"`; Fingerprint string `json:"fingerprint"`; Enabled bool `json:"enabled"`; SortOrder int `json:"sort_order"`; CategoryTags []string `json:"category_tags"` }
type realityCredentialRequest struct { HandshakeServer string `json:"handshake_server"`; HandshakePort uint16 `json:"handshake_port"`; Reset bool `json:"reset"` }
type resetCredentialRequest struct { Reset bool `json:"reset"` }
type tlsCertificateRequest struct { CertificatePEM string `json:"certificate_pem"`; PrivateKeyPEM string `json:"private_key_pem"`; Reset bool `json:"reset"` }

func(a *nodeAPI)listInbounds(w http.ResponseWriter,r *http.Request){v,e:=a.repo.ListInbounds(r.Context());if e!=nil{writeJSON(w,500,map[string]string{"error":"database error"});return};writeJSON(w,200,map[string]any{"items":v})}
func(a *nodeAPI)checkInboundPort(w http.ResponseWriter,r *http.Request){
	var q inboundRequest;if !decodeJSON(w,r,&q){return}
	if q.ListenPort==0||strings.TrimSpace(q.ListenAddress)==""{writeJSON(w,400,map[string]string{"error":"listen_address and listen_port are required"});return}
	listeners,err:=a.scanListeners(r.Context());if err!=nil{writeJSON(w,503,map[string]any{"available":false,"error":"system listener scan unavailable","detail":err.Error()});return}
	conflicts:=portscan.Conflicts(q.ListenAddress,q.ListenPort,q.Transport,q.IPv6Only,listeners)
	writeJSON(w,200,map[string]any{"available":len(conflicts)==0,"conflicts":conflicts})
}
func(a *nodeAPI)saveInbound(w http.ResponseWriter,r *http.Request){
	var q inboundRequest;if !decodeJSON(w,r,&q){return}
	v:=node.Inbound{ID:strings.TrimSpace(q.ID),Name:strings.TrimSpace(q.Name),Protocol:q.Protocol,Transport:q.Transport,Security:q.Security,ListenAddress:q.ListenAddress,ListenPort:q.ListenPort,IPv6Only:q.IPv6Only,Enabled:q.Enabled}
	if v.Enabled{
		listeners,err:=a.scanListeners(r.Context());if err!=nil{writeJSON(w,503,map[string]string{"error":"system listener scan unavailable; refusing to save an unverified listener"});return}
		conflicts:=portscan.Conflicts(v.ListenAddress,v.ListenPort,v.Transport,v.IPv6Only,listeners)
		if len(conflicts)>0{writeJSON(w,409,map[string]any{"error":"requested listener conflicts with an active system socket","conflicts":conflicts});return}
	}
	if q.ExpectedConfigVersion < 0 { writeJSON(w,400,map[string]string{"error":"expected_config_version cannot be negative"});return }
	if e:=a.repo.SaveInboundVersioned(r.Context(),v,q.ExpectedConfigVersion);e!=nil{
		status:=http.StatusBadRequest
		if strings.Contains(e.Error(),"changed since") || strings.Contains(e.Error(),"no longer exists") { status=http.StatusConflict }
		writeJSON(w,status,map[string]string{"error":e.Error()});return
	}
	writeJSON(w,200,map[string]any{"saved":true,"id":v.ID})
}
func(a *nodeAPI)deleteInbound(w http.ResponseWriter,r *http.Request){id:=strings.TrimSpace(r.PathValue("id"));if id==""{writeJSON(w,400,map[string]string{"error":"id required"});return};if e:=a.repo.DeleteInbound(r.Context(),id);e!=nil{writeJSON(w,409,map[string]string{"error":e.Error()});return};writeJSON(w,200,map[string]bool{"deleted":true})}
func(a *nodeAPI)listEntries(w http.ResponseWriter,r *http.Request){v,e:=a.repo.ListEntries(r.Context());if e!=nil{writeJSON(w,500,map[string]string{"error":"database error"});return};writeJSON(w,200,map[string]any{"items":v})}
func(a *nodeAPI)saveEntry(w http.ResponseWriter,r *http.Request){var q entryRequest;if !decodeJSON(w,r,&q){return};v:=node.ClientEntry{ID:strings.TrimSpace(q.ID),InboundID:strings.TrimSpace(q.InboundID),Name:strings.TrimSpace(q.Name),EndpointHost:strings.TrimSpace(q.EndpointHost),EndpointPort:q.EndpointPort,Protocol:q.Protocol,Transport:q.Transport,Security:q.Security,TemplateID:q.TemplateID,Enabled:q.Enabled,SortOrder:q.SortOrder,CategoryTags:q.CategoryTags};v.Fingerprint=generator.Fingerprint(v);if e:=a.repo.SaveEntry(r.Context(),v);e!=nil{writeJSON(w,400,map[string]string{"error":e.Error()});return};writeJSON(w,200,map[string]any{"saved":true,"id":v.ID})}
func(a *nodeAPI)deleteEntry(w http.ResponseWriter,r *http.Request){id:=strings.TrimSpace(r.PathValue("id"));if id==""{writeJSON(w,400,map[string]string{"error":"id required"});return};if e:=a.repo.DeleteEntry(r.Context(),id);e!=nil{writeJSON(w,404,map[string]string{"error":"entry not found"});return};writeJSON(w,200,map[string]bool{"deleted":true})}

func(a *nodeAPI)generateRealityCredentials(w http.ResponseWriter,r *http.Request){
	id:=strings.TrimSpace(r.PathValue("id"));if id==""{writeJSON(w,400,map[string]string{"error":"inbound id required"});return}
	in,err:=a.repo.GetInbound(r.Context(),id);if err!=nil{writeJSON(w,404,map[string]string{"error":"inbound not found"});return}
	if in.Protocol!="vless"||in.Transport!="tcp"||in.Security!="reality"{writeJSON(w,409,map[string]string{"error":"only VLESS TCP REALITY inbounds support these credentials"});return}
	var q realityCredentialRequest;if !decodeJSON(w,r,&q){return};handshake:=strings.TrimSpace(q.HandshakeServer)
	if !singbox.ValidHandshakeHost(handshake)||q.HandshakePort==0{writeJSON(w,400,map[string]string{"error":"valid handshake_server and handshake_port are required"});return}
	var old map[string]any;err=a.repo.GetInboundSecret(r.Context(),id,&old)
	if err==nil&&!q.Reset{writeJSON(w,409,map[string]string{"error":"credentials already exist; set reset=true to rotate"});return};if err!=nil&&err!=sql.ErrNoRows{writeJSON(w,500,map[string]string{"error":"unable to read stored credentials"});return}
	creds,err:=singbox.GenerateRealityServerCredentials();if err!=nil{writeJSON(w,500,map[string]string{"error":"unable to generate REALITY keypair"});return}
	payload:=map[string]any{"private_key":creds.PrivateKey,"public_key":creds.PublicKey,"short_id":creds.ShortID,"handshake_server":handshake,"handshake_port":q.HandshakePort}
	if err=a.repo.SaveInboundSecret(r.Context(),id,payload);err!=nil{writeJSON(w,500,map[string]string{"error":"unable to securely store REALITY credentials"});return}
	writeJSON(w,201,map[string]any{"inbound_id":id,"private_key":creds.PrivateKey,"public_key":creds.PublicKey,"short_id":creds.ShortID,"handshake_server":handshake,"handshake_port":q.HandshakePort,"private_key_display":"shown_once"})
}
func(a *nodeAPI)realityInfo(w http.ResponseWriter,r *http.Request){
	id:=strings.TrimSpace(r.PathValue("id"));var secret struct{PublicKey string `json:"public_key"`;ShortID string `json:"short_id"`;HandshakeServer string `json:"handshake_server"`;HandshakePort uint16 `json:"handshake_port"`}
	if err:=a.repo.GetInboundSecret(r.Context(),id,&secret);err!=nil{if err==sql.ErrNoRows{writeJSON(w,404,map[string]string{"error":"REALITY credentials not found"});return};writeJSON(w,500,map[string]string{"error":"unable to read REALITY metadata"});return}
	writeJSON(w,200,map[string]any{"inbound_id":id,"public_key":secret.PublicKey,"short_id":secret.ShortID,"handshake_server":secret.HandshakeServer,"handshake_port":secret.HandshakePort})
}
func(a *nodeAPI)generateEntryUUID(w http.ResponseWriter,r *http.Request){
	id:=strings.TrimSpace(r.PathValue("id"));entries,err:=a.repo.ListEntries(r.Context());if err!=nil{writeJSON(w,500,map[string]string{"error":"database error"});return};var entry *node.ClientEntry
	for i:=range entries{if entries[i].ID==id{entry=&entries[i];break}}
	if entry==nil{writeJSON(w,404,map[string]string{"error":"client entry not found"});return};if entry.Protocol!="vless"||(entry.Security!="reality"&&entry.Security!="tls"){writeJSON(w,409,map[string]string{"error":"UUID generation currently supports VLESS REALITY and TLS entries"});return}
	var q resetCredentialRequest;if !decodeJSON(w,r,&q){return};var old map[string]string;err=a.repo.GetEntrySecret(r.Context(),id,&old)
	if err==nil&&!q.Reset{writeJSON(w,409,map[string]string{"error":"entry UUID already exists; set reset=true to rotate"});return};if err!=nil&&err!=sql.ErrNoRows{writeJSON(w,500,map[string]string{"error":"unable to read stored UUID"});return}
	uuid,err:=singbox.GenerateVLESSUUID();if err!=nil{writeJSON(w,500,map[string]string{"error":"unable to generate UUID"});return};if err=a.repo.SaveEntrySecret(r.Context(),id,map[string]string{"uuid":uuid});err!=nil{writeJSON(w,500,map[string]string{"error":"unable to securely store UUID"});return}
	writeJSON(w,201,map[string]any{"entry_id":id,"uuid":uuid,"display":"shown_once"})
}

 
// previewManagedConfig assembles the candidate in memory and validates it with
// the installed sing-box binary. It never writes the active config or restarts a service.
func (a *nodeAPI) previewManagedConfig(w http.ResponseWriter, r *http.Request) {
	config, err := singbox.BuildManagedConfig(r.Context(), a.repo)
	if err != nil {
		writeJSON(w, http.StatusUnprocessableEntity, map[string]any{"valid": false, "error": err.Error()})
		return
	}
	output, err := singbox.New().CheckConfig(r.Context(), config)
	if err != nil {
		writeJSON(w, http.StatusUnprocessableEntity, map[string]any{"valid": false, "output": output, "error": "generated sing-box configuration failed validation"})
		return
	}
	inbounds, err := a.repo.ListInbounds(r.Context())
	if err != nil {
		writeJSON(w, http.StatusInternalServerError, map[string]string{"error": "unable to count managed inbounds"})
		return
	}
	entries, err := a.repo.ListEntries(r.Context())
	if err != nil {
		writeJSON(w, http.StatusInternalServerError, map[string]string{"error": "unable to count client entries"})
		return
	}
	activeInbounds := make(map[string]bool)
	for _, inbound := range inbounds {
		if inbound.Enabled {
			activeInbounds[inbound.ID] = true
		}
	}
	activeEntries := 0
	for _, entry := range entries {
		if entry.Enabled && activeInbounds[entry.InboundID] {
			activeEntries++
		}
	}
	sum := sha256.Sum256(config)
	response := map[string]any{
		"valid": true,
		"config_sha256": hex.EncodeToString(sum[:]),
		"config_bytes": len(config),
		"inbound_count": len(activeInbounds),
		"client_count": activeEntries,
		"apply_ready": false,
		"output": output,
	}
	if active, readErr := os.ReadFile(a.configPath); readErr == nil {
		sumActive := sha256.Sum256(active)
		response["active_config_sha256"] = hex.EncodeToString(sumActive[:])
		response["apply_ready"] = true
	}
	writeJSON(w, http.StatusOK, response)
}

 
type applyManagedConfigRequest struct {
	ExpectedActiveSHA256 string `json:"expected_active_sha256"`
	ExpectedCandidateSHA256 string `json:"expected_candidate_sha256"`
}

// applyManagedConfig is an explicit, authenticated action. It can only replace
// the dedicated manager config and restart singbox-manager-core.service.
func (a *nodeAPI) applyManagedConfig(w http.ResponseWriter, r *http.Request) {
	auditResult := "failure"
	auditResourceID := "unavailable"
	defer func() { if a.auditApply != nil { a.auditApply(r, "config.apply", auditResult, auditResourceID) } }()
	if strings.TrimSpace(a.configPath) == "" {
		writeJSON(w, http.StatusServiceUnavailable, map[string]string{"error":"managed sing-box config path is not configured"})
		return
	}
	var q applyManagedConfigRequest
	if !decodeJSON(w, r, &q) { return }
	if len(q.ExpectedActiveSHA256) != 64 || len(q.ExpectedCandidateSHA256) != 64 {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error":"expected_active_sha256 and expected_candidate_sha256 must be 64-character SHA-256 values from preview"})
		return
	}
	candidate, err := singbox.BuildManagedConfig(r.Context(), a.repo)
	if err != nil {
		writeJSON(w, http.StatusUnprocessableEntity, map[string]any{"applied":false,"error":err.Error()})
		return
	}
	// Recheck the live socket table immediately before applying. The scanner
	// excludes only sockets proven by /proc/<pid>/cgroup to belong to our
	// dedicated core unit; all unrelated listeners remain hard conflicts.
	inboundsForPorts, scanErr := a.repo.ListInbounds(r.Context())
	if scanErr != nil {
		writeJSON(w, http.StatusInternalServerError, map[string]string{"error":"unable to load managed inbounds for final port validation"})
		return
	}
	listeners, scanErr := a.scanListeners(r.Context())
	if scanErr != nil {
		writeJSON(w, http.StatusServiceUnavailable, map[string]string{"error":"system listener scan unavailable; refusing to apply configuration"})
		return
	}
	for _, inbound := range inboundsForPorts {
		if !inbound.Enabled { continue }
		conflicts := portscan.Conflicts(inbound.ListenAddress, inbound.ListenPort, inbound.Transport, inbound.IPv6Only, listeners)
		if len(conflicts) > 0 {
			writeJSON(w, http.StatusConflict, map[string]any{"error":"managed inbound listener conflicts with an active system socket; configuration was not applied","inbound_id":inbound.ID,"conflicts":conflicts})
			return
		}
	}
	candidateSum := sha256.Sum256(candidate)
	auditResourceID = hex.EncodeToString(candidateSum[:])
	if auditResourceID != q.ExpectedCandidateSHA256 {
		writeJSON(w, http.StatusConflict, map[string]string{"error":"managed data changed after preview; preview again before applying"})
		return
	}
	if a.applyTransaction == nil {
		writeJSON(w, http.StatusServiceUnavailable, map[string]string{"error":"managed config apply runtime is unavailable"})
		return
	}
	result, err := a.applyTransaction.Apply(r.Context(), filepath.Clean(a.configPath), candidate, q.ExpectedActiveSHA256)
	if err != nil {
		if result.RolledBack { auditResult = "rollback_success" } else if result.BackupPath != "" { auditResult = "rollback_failed" }
		status := http.StatusConflict
		if result.RolledBack { status = http.StatusServiceUnavailable }
		writeJSON(w, status, map[string]any{"applied":false,"rolled_back":result.RolledBack,"stage":result.Stage,"backup_path":result.BackupPath,"error":err.Error(),"result":result})
		return
	}
	auditResult = "success"
	writeJSON(w, http.StatusOK, map[string]any{"applied":true,"rolled_back":false,"stage":result.Stage,"backup_path":result.BackupPath,"result":result})
}

 
func (a *nodeAPI) saveTLSCertificate(w http.ResponseWriter, r *http.Request) {
	id := strings.TrimSpace(r.PathValue("id"))
	if id == "" { writeJSON(w, http.StatusBadRequest, map[string]string{"error":"inbound id required"}); return }
	inbound, err := a.repo.GetInbound(r.Context(), id)
	if err != nil { writeJSON(w, http.StatusNotFound, map[string]string{"error":"inbound not found"}); return }
	if inbound.Protocol != "vless" || inbound.Transport != "tcp" || inbound.Security != "tls" {
		writeJSON(w, http.StatusConflict, map[string]string{"error":"TLS certificates are supported only for VLESS TCP TLS inbounds"})
		return
	}
	var q tlsCertificateRequest
	if !decodeJSONWithLimit(w, r, &q, 256*1024) { return }
	certificate := singbox.TLSCertificate{CertificatePEM:q.CertificatePEM, PrivateKeyPEM:q.PrivateKeyPEM}
	info, err := singbox.ValidateTLSCertificate(certificate, time.Now())
	if err != nil { writeJSON(w, http.StatusBadRequest, map[string]string{"error":err.Error()}); return }
	var existing map[string]string
	err = a.repo.GetInboundSecret(r.Context(), id, &existing)
	if err == nil && !q.Reset {
		writeJSON(w, http.StatusConflict, map[string]string{"error":"TLS certificate already exists; set reset=true to replace it"})
		return
	}
	if err != nil && err != sql.ErrNoRows {
		writeJSON(w, http.StatusInternalServerError, map[string]string{"error":"unable to inspect stored TLS certificate"})
		return
	}
	if err = a.repo.SaveInboundSecret(r.Context(), id, certificate); err != nil {
		writeJSON(w, http.StatusInternalServerError, map[string]string{"error":"unable to securely store TLS certificate"})
		return
	}
	writeJSON(w, http.StatusCreated, map[string]any{"inbound_id":id,"dns_names":info.DNSNames,"not_before":info.NotBefore,"not_after":info.NotAfter,"private_key_display":"stored_encrypted"})
}

func (a *nodeAPI) tlsCertificateInfo(w http.ResponseWriter, r *http.Request) {
	id := strings.TrimSpace(r.PathValue("id"))
	inbound, err := a.repo.GetInbound(r.Context(), id)
	if err != nil { writeJSON(w, http.StatusNotFound, map[string]string{"error":"inbound not found"}); return }
	if inbound.Security != "tls" { writeJSON(w, http.StatusConflict, map[string]string{"error":"inbound does not use TLS"}); return }
	var certificate singbox.TLSCertificate
	if err = a.repo.GetInboundSecret(r.Context(), id, &certificate); err != nil {
		if err == sql.ErrNoRows { writeJSON(w, http.StatusNotFound, map[string]string{"error":"TLS certificate not configured"}); return }
		writeJSON(w, http.StatusInternalServerError, map[string]string{"error":"unable to read TLS certificate metadata"}); return
	}
	info, err := singbox.ValidateTLSCertificate(certificate, time.Now())
	if err != nil { writeJSON(w, http.StatusUnprocessableEntity, map[string]string{"error":"stored TLS certificate is invalid or expired"}); return }
	writeJSON(w, http.StatusOK, map[string]any{"inbound_id":id,"dns_names":info.DNSNames,"not_before":info.NotBefore,"not_after":info.NotAfter})
}
