package httpapi

import "net/http"

func registerNodeRoutes(mux *http.ServeMux, auth *authAPI, nodes *nodeAPI) {
	protected := func(handler http.HandlerFunc) http.Handler {
		return auth.requireSession(handler)
	}
	mux.Handle("GET /api/v1/inbounds", protected(nodes.listInbounds))
	mux.Handle("POST /api/v1/inbounds", protected(nodes.saveInbound))
	mux.Handle("POST /api/v1/inbounds/check-port", protected(nodes.checkInboundPort))
	mux.Handle("DELETE /api/v1/inbounds/{id}", protected(nodes.deleteInbound))
	mux.Handle("POST /api/v1/inbounds/{id}/reality/credentials", protected(nodes.generateRealityCredentials))
	mux.Handle("GET /api/v1/inbounds/{id}/reality", protected(nodes.realityInfo))
	mux.Handle("POST /api/v1/inbounds/{id}/tls/certificate", protected(nodes.saveTLSCertificate))
	mux.Handle("GET /api/v1/inbounds/{id}/tls/certificate", protected(nodes.tlsCertificateInfo))
	mux.Handle("GET /api/v1/client-entries", protected(nodes.listEntries))
	mux.Handle("POST /api/v1/client-entries", protected(nodes.saveEntry))
	mux.Handle("DELETE /api/v1/client-entries/{id}", protected(nodes.deleteEntry))
	mux.Handle("POST /api/v1/client-entries/{id}/uuid", protected(nodes.generateEntryUUID))
	mux.Handle("GET /api/v1/client-entries/{id}/sing-box", protected(nodes.exportSingBoxClient))
	mux.Handle("GET /api/v1/entry-generator/settings", protected(nodes.getGeneratorSettings))
	mux.Handle("PUT /api/v1/entry-generator/settings", protected(nodes.saveGeneratorSettings))
	mux.Handle("POST /api/v1/entry-generator/preview", protected(nodes.previewEntryGeneration))
	mux.Handle("POST /api/v1/entry-generator/apply", protected(nodes.applyEntryGeneration))
}
