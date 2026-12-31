package httpapi

import (
	"crypto/sha256"
	"database/sql"
	"encoding/hex"
	"net/http"
	"strings"
	"strconv"
	"context"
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
	db *sql.DB
}


func newSubscriptionAPI(db *sql.DB,repo *node.Repository,manager *singbox.Manager)*subscriptionAPI{
	return &subscriptionAPI{store:subscription.NewStore(db),repo:repo,manager:manager,db:db}
}

type createSubscriptionRequest struct {
	Name string `json:"name"`
	Format string `json:"format"`
	ExpiresAt string `json:"expires_at"`
}
type subscriptionEntriesRequest struct {
	Mode string `json:"mode"`
	EntryIDs []string `json:"entry_ids"`
	DisplayNames map[string]string `json:"display_names"`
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


func(a *subscriptionAPI) setEntries(w http.ResponseWriter,r *http.Request){
	id:=strings.TrimSpace(r.PathValue("id"))
	var q subscriptionEntriesRequest
	if !decodeJSON(w,r,&q){return}
	var err error
	switch q.Mode {
	case "all":
		err=a.store.UseAllEntries(r.Context(),id)
	case "selected":
		err=a.store.SetEntriesWithNames(r.Context(),id,q.EntryIDs,q.DisplayNames)
	default:
		writeJSON(w,http.StatusBadRequest,map[string]string{"error":"mode must be all or selected"});return
	}
	if err!=nil { if err==sql.ErrNoRows { writeJSON(w,http.StatusNotFound,map[string]string{"error":"active subscription not found"});return };writeJSON(w,http.StatusBadRequest,map[string]string{"error":err.Error()});return }
	record,err:=a.store.Get(r.Context(),id)
	if err!=nil { writeJSON(w,http.StatusInternalServerError,map[string]string{"error":"unable to load updated subscription"});return }
	writeJSON(w,http.StatusOK,map[string]any{"subscription":record})
}

func(a *subscriptionAPI) allowRequest(ctx context.Context,token string,now time.Time)(bool,error){
	sum:=sha256.Sum256([]byte(token));key:=hex.EncodeToString(sum[:])
	nowText:=now.UTC().Format(time.RFC3339Nano);cutoff:=now.Add(-time.Minute).UTC().Format(time.RFC3339Nano)
	var count int
	err:=a.db.QueryRowContext(ctx,`
		INSERT INTO subscription_rate_limits(token_hash,window_start,request_count) VALUES(?,?,1)
		ON CONFLICT(token_hash) DO UPDATE SET
			window_start=CASE WHEN julianday(subscription_rate_limits.window_start)<=julianday(?) THEN excluded.window_start ELSE subscription_rate_limits.window_start END,
			request_count=CASE WHEN julianday(subscription_rate_limits.window_start)<=julianday(?) THEN 1 ELSE subscription_rate_limits.request_count+1 END
		RETURNING request_count
	`,key,nowText,cutoff,cutoff).Scan(&count)
	if err!=nil{return false,err}
	return count<=30,nil
}

func(a *subscriptionAPI) serve(w http.ResponseWriter,r *http.Request){
	token:=strings.TrimSpace(r.PathValue("token"))
	if token==""{http.NotFound(w,r);return}
	record,err:=a.store.LookupToken(r.Context(),token)
	if err!=nil{http.NotFound(w,r);return}
	allowed,rateErr:=a.allowRequest(r.Context(),token,time.Now())
	if rateErr!=nil{http.Error(w,"subscription rate limiter unavailable",http.StatusServiceUnavailable);return}
	if !allowed{http.Error(w,"subscription rate limit exceeded",http.StatusTooManyRequests);return}
	var payload []byte
	skippedEntries := 0
	contentType:="text/plain; charset=utf-8"
	filename:="subscription.txt"
	switch record.Format {
	case "v2ray-base64":
		if record.EntriesMode=="selected" { payload,skippedEntries,err=subscription.BuildV2RayBase64ForEntriesWithNames(r.Context(),a.repo,a.manager,record.SelectedEntryIDs,record.SelectedEntryNames) } else { payload,skippedEntries,err=subscription.BuildV2RayBase64WithReport(r.Context(),a.repo,a.manager) }
	case "clash-yaml":
		if record.EntriesMode=="selected" { payload,skippedEntries,err=mihomo.BuildYAMLForEntriesWithNames(r.Context(),a.repo,a.manager,record.SelectedEntryIDs,record.SelectedEntryNames) } else { payload,skippedEntries,err=mihomo.BuildYAMLWithReport(r.Context(),a.repo,a.manager) }
		contentType="application/yaml; charset=utf-8"
		filename="mihomo.yaml"
	default:
		writeJSON(w,http.StatusNotImplemented,map[string]string{"error":"subscription format is not implemented"});return
	}
	if skippedEntries > 0 { w.Header().Set("X-SingBox-Manager-Skipped-Entries", strconv.Itoa(skippedEntries)) }
	if err!=nil{if skippedEntries > 0 { w.Header().Set("X-SingBox-Manager-Skipped-Entries", strconv.Itoa(skippedEntries)) };writeJSON(w,http.StatusServiceUnavailable,map[string]string{"error":"no validated nodes are currently available"});return}
	w.Header().Set("Content-Type",contentType)
	w.Header().Set("Cache-Control","no-store")
	w.Header().Set("Content-Disposition","inline; filename="+filename)
	w.WriteHeader(http.StatusOK)
	_,_=w.Write(payload)
	if record.Format=="v2ray-base64"{_,_=w.Write([]byte("\n"))}
}
