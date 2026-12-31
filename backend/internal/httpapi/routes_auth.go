package httpapi

import "net/http"

func registerAuthRoutes(mux *http.ServeMux, auth *authAPI) {
	mux.HandleFunc("GET /api/auth/status", auth.status)
	mux.HandleFunc("POST /api/auth/setup", auth.setup)
	mux.HandleFunc("POST /api/auth/login", auth.login)
	mux.Handle("POST /api/auth/logout", auth.requireSession(http.HandlerFunc(auth.logout)))
	mux.Handle("GET /api/auth/me", auth.requireSession(http.HandlerFunc(auth.me)))
}
