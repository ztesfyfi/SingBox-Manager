package httpapi

import (
	"database/sql"
	"encoding/json"
	"net/http"
	"time"
)

type API struct { db *sql.DB }

func New(db *sql.DB) http.Handler {
	a := &API{db: db}
	auth := newAuthAPI(db)
	mux := http.NewServeMux()
	mux.HandleFunc("GET /api/health", a.health)
	mux.HandleFunc("GET /api/auth/status", auth.status)
	mux.HandleFunc("POST /api/auth/setup", auth.setup)
	mux.HandleFunc("POST /api/auth/login", auth.login)
	mux.Handle("POST /api/auth/logout", auth.requireSession(http.HandlerFunc(auth.logout)))
	mux.Handle("GET /api/auth/me", auth.requireSession(http.HandlerFunc(auth.me)))
	mux.Handle("GET /api/v1/system/info", auth.requireSession(http.HandlerFunc(a.systemInfo)))
	mux.Handle("GET /api/v1/system/metrics", auth.requireSession(http.HandlerFunc(a.systemMetrics)))
	return securityHeaders(mux)
}

func (a *API) health(w http.ResponseWriter, r *http.Request) {
	if err := a.db.PingContext(r.Context()); err != nil {
		writeJSON(w, http.StatusServiceUnavailable, map[string]string{"status":"degraded","database":"unavailable"})
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"status":"ok","database":"ok","time":time.Now().UTC()})
}

func (a *API) systemMetrics(w http.ResponseWriter, r *http.Request) {
	writeJSON(w, http.StatusOK, linuxSystemMetrics())
}

func (a *API) systemInfo(w http.ResponseWriter, r *http.Request) {
	writeJSON(w, http.StatusOK, map[string]any{
		"app":"SingBox-Manager", "version":"0.1.0-dev",
		"sing_box":map[string]any{"detected":false,"message":"检测模块将在后续迭代接入"},
	})
}

func writeJSON(w http.ResponseWriter, status int, value any) {
	w.Header().Set("Content-Type","application/json; charset=utf-8")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(value)
}

func securityHeaders(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter,r *http.Request) {
		w.Header().Set("X-Content-Type-Options","nosniff")
		w.Header().Set("X-Frame-Options","DENY")
		w.Header().Set("Referrer-Policy","no-referrer")
		w.Header().Set("Cache-Control","no-store")
		next.ServeHTTP(w,r)
	})
}
