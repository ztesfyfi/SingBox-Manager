package httpapi

import (
	"crypto/sha256"
	"database/sql"
	"encoding/hex"
	"net/http"
	"strings"
	"sync"
	"time"

	"github.com/ztesfyfi/SingBox-Manager/backend/internal/mihomo"
	"github.com/ztesfyfi/SingBox-Manager/backend/internal/node"
	"github.com/ztesfyfi/SingBox-Manager/backend/internal/singbox"
	"github.com/ztesfyfi/SingBox-Manager/backend/internal/subscription"
)

type subscriptionAPI struct {
	store *subscription.Store
	repo *node.Repository
	manager *singbox.Manager
	mu sync.Mutex
	rates map[string]rateWindow
}

type rateWindow struct { start time.Time; count int }

func newSubscriptionAPI(db *sql.DB,repo *node.Repository,manager *singbox.Manager)*subscriptionAPI{
	return &subscriptionAPI{store:subscription.NewStore(db),repo:repo,manager:manager,rates:make(map[string]rateWindow)}
}

type createSubscriptionRequest struct {
	Name string `json:"name"`
	Format string `json:"format"`
	ExpiresAt string `json:"expires_at"`
}

func(a *subscriptionAPI) list(w http.ResponseWriter,r *http.Request){
	items,err:=a.store.List(r.Context());if err!=nil{writeJSON(w,http.StatusInternalServerError,map[string]string{"error":"unable to list subscriptions"});return}
	writeJSON(w,http.StatusOK,map[string]any{"items":items})
}

func(a *subscriptionAPI) create(w http.ResponseWriter,r *http.Request){
	var q createSubscriptionRequest;if !decodeJSON(w,r,&q){return}
	var expiry *time.Time
	if strings.TrimSpace(q.ExpiresAt)!=""{parsed,err:=time.Parse(time.RFC3339,q.ExpiresAt);if err!=nil{writeJSON(w,http.StatusBadRequest,map[string]string{"error":"expires_at must be RFC3339"});return};if !parsed.After(time.Now()){writeJSON(w,http.StatusBadRequest,map[string]string{"error":"expires_at must be in the future"});return};expiry=&parsed}
	record,token,err:=a.store.Create(r.Context(),q.Name,q.Format,expiry)
	if err!=nil{writeJSON(w,http.StatusBadRequest,map[string]string{"error":err.Error()});return}
	writeJSON(w,http.StatusCreated,map[string]any{"subscription":record,"token":token,"url_path":"/sub/"+token,"token_display":"shown_once"})
}

func(a *subscriptionAPI) rotate(w http.ResponseWriter,r *http.Request){
	id:=strings.TrimSpace(r.PathValue("id"))
	token,err:=a.store.Rotate(r.Context(),id)
	if err!=nil{if err==sql.ErrNoRows{writeJSON(w,http.StatusNotFound,map[string]string{"error":"active subscription not found"});return};writeJSON(w,http.StatusInternalServerError,map[string]string{"error":"unable to rotate subscription token"});return}
	writeJSON(w,http.StatusOK,map[string]any{"token":token,"url_path":"/sub/"+token,"token_display":"shown_once"})
}

func(a *subscriptionAPI) revoke(w http.ResponseWriter,r *http.Request){
	id:=strings.TrimSpace(r.PathValue("id"))
	if err:=a.store.Revoke(r.Context(),id);err!=nil{if err==sql.ErrNoRows{writeJSON(w,http.StatusNotFound,map[string]string{"error":"active subscription not found"});return};writeJSON(w,http.StatusInternalServerError,map[string]string{"error":"unable to revoke subscription"});return}
	writeJSON(w,http.StatusOK,map[string]bool{"revoked":true})
}

func(a *subscriptionAPI) allowRequest(token string,now time.Time)bool{
	sum:=sha256.Sum256([]byte(token));key:=hex.EncodeToString(sum[:])
	a.mu.Lock();defer a.mu.Unlock()
	window:=a.rates[key]
	if window.start.IsZero()||now.Sub(window.start)>=time.Minute{window=rateWindow{start:now}}
	if window.count>=30{a.rates[key]=window;return false}
	window.count++;a.rates[key]=window
	return true
}

func(a *subscriptionAPI) serve(w http.ResponseWriter,r *http.Request){
	token:=strings.TrimSpace(r.PathValue("token"))
	if token==""{http.NotFound(w,r);return}
	record,err:=a.store.LookupToken(r.Context(),token)
	if err!=nil{http.NotFound(w,r);return}
	if !a.allowRequest(token,time.Now()){writeJSON(w,http.StatusTooManyRequests,map[string]string{"error":"subscription rate limit exceeded"});return}
	var payload []byte
	contentType:="text/plain; charset=utf-8"
	filename:="subscription.txt"
	switch record.Format {
	case "v2ray-base64":
		payload,err=subscription.BuildV2RayBase64(r.Context(),a.repo,a.manager)
	case "clash-yaml":
		payload,err=mihomo.BuildYAML(r.Context(),a.repo,a.manager)
		contentType="application/yaml; charset=utf-8"
		filename="mihomo.yaml"
	default:
		writeJSON(w,http.StatusNotImplemented,map[string]string{"error":"subscription format is not implemented"});return
	}
	if err!=nil{writeJSON(w,http.StatusServiceUnavailable,map[string]string{"error":"no validated nodes are currently available"});return}
	w.Header().Set("Content-Type",contentType)
	w.Header().Set("Cache-Control","no-store")
	w.Header().Set("Content-Disposition","inline; filename="+filename)
	w.WriteHeader(http.StatusOK)
	_,_=w.Write(payload)
	if record.Format=="v2ray-base64"{_,_=w.Write([]byte("\n"))}
}
