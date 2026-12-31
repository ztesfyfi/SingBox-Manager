package httpapi

import "net/http"

func registerSystemRoutes(mux *http.ServeMux, auth *authAPI, api *API, nodes *nodeAPI) {
	protected := func(handler http.HandlerFunc) http.Handler {
		return auth.requireSession(handler)
	}
	mux.Handle("GET /api/v1/system/info", protected(api.systemInfo))
	mux.Handle("GET /api/v1/system/metrics", protected(api.systemMetrics))
	mux.Handle("GET /api/v1/system/listeners", protected(api.systemListeners))
	mux.Handle("GET /api/v1/sing-box/status", protected(api.singBoxStatus))
	mux.Handle("POST /api/v1/sing-box/check", protected(api.singBoxCheck))
	mux.Handle("POST /api/v1/sing-box/managed/check", protected(api.managedSingBoxCheck))
	mux.Handle("POST /api/v1/sing-box/managed/preview", protected(nodes.previewManagedConfig))
	mux.Handle("POST /api/v1/sing-box/managed/apply", protected(nodes.applyManagedConfig))
	mux.Handle("POST /api/v1/sing-box/reality/check", protected(api.checkGeneratedRealityConfig))
}
