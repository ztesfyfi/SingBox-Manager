package httpapi

import (
	"context"
	"database/sql"
	"encoding/json"
	"os"
	"net/http"
	"time"

	"github.com/ztesfyfi/SingBox-Manager/backend/internal/configapply"
	"github.com/ztesfyfi/SingBox-Manager/backend/internal/node"
	"github.com/ztesfyfi/SingBox-Manager/backend/internal/portscan"
	"github.com/ztesfyfi/SingBox-Manager/backend/internal/singbox"
)

type API struct { db *sql.DB; singbox *singbox.Manager; nodes *node.Repository; scanListeners func(context.Context)([]portscan.Listener,error) }
func New(db *sql.DB)http.Handler{return NewWithKey(db,nil)}
func NewWithKey(db *sql.DB,key []byte)http.Handler{return newWithKeyAndScanner(db,key,portscan.Scan)}
func newWithKeyAndScanner(db *sql.DB,key []byte,scanner func(context.Context)([]portscan.Listener,error))http.Handler{
	repo:=node.NewRepositoryWithKey(db,key)
	auth:=newAuthAPI(db)
	a:=&API{db:db,singbox:singbox.New(),nodes:repo,scanListeners:scanner}
	configPath:=os.Getenv("SINGBOX_MANAGER_CORE_CONFIG")
	if configPath=="" { configPath="/etc/singbox-manager/sing-box.json" }
	coreRuntime:=configapply.NewSystemdRuntime(configPath)
	applyTransaction:=&configapply.Transaction{Validator:coreRuntime,Activator:coreRuntime,Health:coreRuntime}
	nodeHandlers:=&nodeAPI{repo:repo,scanListeners:scanner,configPath:configPath,applyTransaction:applyTransaction,auditApply:func(r *http.Request,action,result,resourceID string){ actor,_:=auth.sessionUsername(r); _=auth.audit(r,actor,action,result,"config",resourceID) }}
	subscriptionHandlers:=newSubscriptionAPI(db,repo,a.singbox)
	mux:=http.NewServeMux()
	mux.HandleFunc("GET /api/health",a.health)
	mux.HandleFunc("GET /api/auth/status",auth.status)
	mux.HandleFunc("POST /api/auth/setup",auth.setup)
	mux.HandleFunc("POST /api/auth/login",auth.login)
	mux.Handle("POST /api/auth/logout",auth.requireSession(http.HandlerFunc(auth.logout)))
	mux.Handle("GET /api/auth/me",auth.requireSession(http.HandlerFunc(auth.me)))
	mux.Handle("GET /api/v1/system/info",auth.requireSession(http.HandlerFunc(a.systemInfo)))
	mux.Handle("GET /api/v1/system/metrics",auth.requireSession(http.HandlerFunc(a.systemMetrics)))
	mux.Handle("GET /api/v1/system/listeners",auth.requireSession(http.HandlerFunc(a.systemListeners)))
	mux.Handle("GET /api/v1/sing-box/status",auth.requireSession(http.HandlerFunc(a.singBoxStatus)))
	mux.Handle("POST /api/v1/sing-box/check",auth.requireSession(http.HandlerFunc(a.singBoxCheck)))
	mux.Handle("POST /api/v1/sing-box/managed/check",auth.requireSession(http.HandlerFunc(a.managedSingBoxCheck)))
	mux.Handle("POST /api/v1/sing-box/managed/preview",auth.requireSession(http.HandlerFunc(nodeHandlers.previewManagedConfig)))
	mux.Handle("POST /api/v1/sing-box/managed/apply",auth.requireSession(http.HandlerFunc(nodeHandlers.applyManagedConfig)))
	mux.Handle("POST /api/v1/sing-box/reality/check",auth.requireSession(http.HandlerFunc(a.checkGeneratedRealityConfig)))
	mux.Handle("GET /api/v1/inbounds",auth.requireSession(http.HandlerFunc(nodeHandlers.listInbounds)))
	mux.Handle("POST /api/v1/inbounds",auth.requireSession(http.HandlerFunc(nodeHandlers.saveInbound)))
	mux.Handle("POST /api/v1/inbounds/check-port",auth.requireSession(http.HandlerFunc(nodeHandlers.checkInboundPort)))
	mux.Handle("DELETE /api/v1/inbounds/{id}",auth.requireSession(http.HandlerFunc(nodeHandlers.deleteInbound)))
	mux.Handle("POST /api/v1/inbounds/{id}/reality/credentials",auth.requireSession(http.HandlerFunc(nodeHandlers.generateRealityCredentials)))
	mux.Handle("GET /api/v1/inbounds/{id}/reality",auth.requireSession(http.HandlerFunc(nodeHandlers.realityInfo)))
	mux.Handle("POST /api/v1/inbounds/{id}/tls/certificate",auth.requireSession(http.HandlerFunc(nodeHandlers.saveTLSCertificate)))
	mux.Handle("GET /api/v1/inbounds/{id}/tls/certificate",auth.requireSession(http.HandlerFunc(nodeHandlers.tlsCertificateInfo)))
	mux.Handle("GET /api/v1/client-entries",auth.requireSession(http.HandlerFunc(nodeHandlers.listEntries)))
	mux.Handle("POST /api/v1/client-entries",auth.requireSession(http.HandlerFunc(nodeHandlers.saveEntry)))
	mux.Handle("DELETE /api/v1/client-entries/{id}",auth.requireSession(http.HandlerFunc(nodeHandlers.deleteEntry)))
	mux.Handle("POST /api/v1/client-entries/{id}/uuid",auth.requireSession(http.HandlerFunc(nodeHandlers.generateEntryUUID)))
	mux.Handle("GET /api/v1/client-entries/{id}/sing-box",auth.requireSession(http.HandlerFunc(nodeHandlers.exportSingBoxClient)))
	mux.Handle("GET /api/v1/entry-generator/settings",auth.requireSession(http.HandlerFunc(nodeHandlers.getGeneratorSettings)))
	mux.Handle("PUT /api/v1/entry-generator/settings",auth.requireSession(http.HandlerFunc(nodeHandlers.saveGeneratorSettings)))
	mux.Handle("POST /api/v1/entry-generator/preview",auth.requireSession(http.HandlerFunc(nodeHandlers.previewEntryGeneration)))
	mux.Handle("POST /api/v1/entry-generator/apply",auth.requireSession(http.HandlerFunc(nodeHandlers.applyEntryGeneration)))
	mux.Handle("GET /api/v1/subscriptions",auth.requireSession(http.HandlerFunc(subscriptionHandlers.list)))
	mux.Handle("POST /api/v1/subscriptions",auth.requireSession(http.HandlerFunc(subscriptionHandlers.create)))
	mux.Handle("POST /api/v1/subscriptions/{id}/rotate",auth.requireSession(http.HandlerFunc(subscriptionHandlers.rotate)))
	mux.Handle("PUT /api/v1/subscriptions/{id}/entries",auth.requireSession(http.HandlerFunc(subscriptionHandlers.setEntries)))
	mux.Handle("POST /api/v1/subscriptions/{id}/revoke",auth.requireSession(http.HandlerFunc(subscriptionHandlers.revoke)))
	mux.HandleFunc("GET /sub/{token}",subscriptionHandlers.serve)
	return securityHeaders(mux)
}
func(a *API)health(w http.ResponseWriter,r *http.Request){if err:=a.db.PingContext(r.Context());err!=nil{writeJSON(w,http.StatusServiceUnavailable,map[string]string{"status":"degraded","database":"unavailable"});return};writeJSON(w,http.StatusOK,map[string]any{"status":"ok","database":"ok","time":time.Now().UTC()})}
func(a *API)singBoxStatus(w http.ResponseWriter,r *http.Request){writeJSON(w,http.StatusOK,a.singbox.Status(r.Context()))}
func(a *API)singBoxCheck(w http.ResponseWriter,r *http.Request){output,err:=a.singbox.Check(r.Context());if err!=nil{writeJSON(w,http.StatusUnprocessableEntity,map[string]any{"valid":false,"output":output,"error":err.Error()});return};writeJSON(w,http.StatusOK,map[string]any{"valid":true,"output":output})}
func(a *API)systemListeners(w http.ResponseWriter,r *http.Request){items,err:=a.scanListeners(r.Context());if err!=nil{writeJSON(w,http.StatusServiceUnavailable,map[string]any{"error":"unable to inspect system listeners","detail":err.Error()});return};writeJSON(w,http.StatusOK,map[string]any{"items":items,"count":len(items)})}
func(a *API)systemMetrics(w http.ResponseWriter,r *http.Request){writeJSON(w,http.StatusOK,linuxSystemMetrics())}
func(a *API)systemInfo(w http.ResponseWriter,r *http.Request){writeJSON(w,http.StatusOK,map[string]any{"app":"SingBox-Manager","version":"0.1.0-dev","sing_box":a.singbox.Status(r.Context())})}
func writeJSON(w http.ResponseWriter,status int,value any){w.Header().Set("Content-Type","application/json; charset=utf-8");w.WriteHeader(status);_ = json.NewEncoder(w).Encode(value)}
func securityHeaders(next http.Handler)http.Handler{return http.HandlerFunc(func(w http.ResponseWriter,r *http.Request){w.Header().Set("X-Content-Type-Options","nosniff");w.Header().Set("X-Frame-Options","DENY");w.Header().Set("Referrer-Policy","no-referrer");w.Header().Set("Cache-Control","no-store");next.ServeHTTP(w,r)})}

func (a *API) managedSingBoxCheck(w http.ResponseWriter, r *http.Request) {
	output, err := a.singbox.CheckManaged(r.Context())
	if err != nil { writeJSON(w, http.StatusUnprocessableEntity, map[string]any{"valid":false,"output":output,"error":err.Error()}); return }
	writeJSON(w, http.StatusOK, map[string]any{"valid":true,"output":output})
}
