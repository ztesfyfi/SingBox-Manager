package httpapi

import (
    "crypto/sha256"
    "encoding/hex"
    "net/http"
    "os"
    "path/filepath"
    "strings"
    "github.com/ztesfyfi/SingBox-Manager/backend/internal/portscan"
    "github.com/ztesfyfi/SingBox-Manager/backend/internal/singbox"
)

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
