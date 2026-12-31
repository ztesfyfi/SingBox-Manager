package httpapi

import (
	"context"
	"database/sql"
	"encoding/json"
	"net/http"
	"os"
	"time"

	"github.com/ztesfyfi/SingBox-Manager/backend/internal/configapply"
	"github.com/ztesfyfi/SingBox-Manager/backend/internal/node"
	"github.com/ztesfyfi/SingBox-Manager/backend/internal/portscan"
	"github.com/ztesfyfi/SingBox-Manager/backend/internal/singbox"
)

type API struct {
	db            *sql.DB
	singbox       *singbox.Manager
	nodes         *node.Repository
	scanListeners func(context.Context) ([]portscan.Listener, error)
}

func New(db *sql.DB) http.Handler { return NewWithKey(db, nil) }

func NewWithKey(db *sql.DB, key []byte) http.Handler {
	return newWithKeyAndScanner(db, key, portscan.Scan)
}

func newWithKeyAndScanner(db *sql.DB, key []byte, scanner func(context.Context) ([]portscan.Listener, error)) http.Handler {
	repo := node.NewRepositoryWithKey(db, key)
	auth := newAuthAPI(db)
	api := &API{db: db, singbox: singbox.New(), nodes: repo, scanListeners: scanner}

	configPath := os.Getenv("SINGBOX_MANAGER_CORE_CONFIG")
	if configPath == "" {
		configPath = "/etc/singbox-manager/sing-box.json"
	}
	coreRuntime := configapply.NewSystemdRuntime(configPath)
	applyTransaction := &configapply.Transaction{
		Validator: coreRuntime,
		Activator: coreRuntime,
		Health:    coreRuntime,
	}
	nodeHandlers := &nodeAPI{
		repo:             repo,
		scanListeners:    scanner,
		configPath:       configPath,
		applyTransaction: applyTransaction,
		auditApply: func(r *http.Request, action, result, resourceID string) {
			actor, _ := auth.sessionUsername(r)
			_ = auth.audit(r, actor, action, result, "config", resourceID)
		},
	}
	subscriptionHandlers := newSubscriptionAPI(db, repo, api.singbox)

	mux := http.NewServeMux()
	mux.HandleFunc("GET /api/health", api.health)
	registerAuthRoutes(mux, auth)
	registerSystemRoutes(mux, auth, api, nodeHandlers)
	registerNodeRoutes(mux, auth, nodeHandlers)
	registerSubscriptionRoutes(mux, auth, subscriptionHandlers)

	return securityHeaders(mux)
}

func (a *API) health(w http.ResponseWriter, r *http.Request) {
	if err := a.db.PingContext(r.Context()); err != nil {
		writeJSON(w, http.StatusServiceUnavailable, map[string]string{
			"status": "degraded", "database": "unavailable",
		})
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"status": "ok", "database": "ok", "time": time.Now().UTC(),
	})
}

func (a *API) singBoxStatus(w http.ResponseWriter, r *http.Request) {
	writeJSON(w, http.StatusOK, a.singbox.Status(r.Context()))
}

func (a *API) singBoxCheck(w http.ResponseWriter, r *http.Request) {
	output, err := a.singbox.Check(r.Context())
	if err != nil {
		writeJSON(w, http.StatusUnprocessableEntity, map[string]any{"valid": false, "output": output, "error": err.Error()})
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"valid": true, "output": output})
}

func (a *API) systemListeners(w http.ResponseWriter, r *http.Request) {
	items, err := a.scanListeners(r.Context())
	if err != nil {
		writeJSON(w, http.StatusServiceUnavailable, map[string]any{
			"error": "unable to inspect system listeners", "detail": err.Error(),
		})
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"items": items, "count": len(items)})
}

func (a *API) systemMetrics(w http.ResponseWriter, r *http.Request) {
	writeJSON(w, http.StatusOK, linuxSystemMetrics())
}

func (a *API) systemInfo(w http.ResponseWriter, r *http.Request) {
	writeJSON(w, http.StatusOK, map[string]any{
		"app": "SingBox-Manager", "version": "0.1.0-dev", "sing_box": a.singbox.Status(r.Context()),
	})
}

func (a *API) managedSingBoxCheck(w http.ResponseWriter, r *http.Request) {
	output, err := a.singbox.CheckManaged(r.Context())
	if err != nil {
		writeJSON(w, http.StatusUnprocessableEntity, map[string]any{"valid": false, "output": output, "error": err.Error()})
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"valid": true, "output": output})
}

func writeJSON(w http.ResponseWriter, status int, value any) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(value)
}

func securityHeaders(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("X-Content-Type-Options", "nosniff")
		w.Header().Set("X-Frame-Options", "DENY")
		w.Header().Set("Referrer-Policy", "no-referrer")
		w.Header().Set("Cache-Control", "no-store")
		next.ServeHTTP(w, r)
	})
}
