package httpapi

import (
    "database/sql"
    "net/http"
    "strings"
    "time"
    "github.com/ztesfyfi/SingBox-Manager/backend/internal/singbox"
)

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
