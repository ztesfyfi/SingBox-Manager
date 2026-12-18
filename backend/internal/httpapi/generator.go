package httpapi

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/netip"
	"strings"
	"time"

	"github.com/ztesfyfi/SingBox-Manager/backend/internal/generator"
	"github.com/ztesfyfi/SingBox-Manager/backend/internal/node"
	"github.com/ztesfyfi/SingBox-Manager/backend/internal/singbox"
)

type generatorCandidateRequest struct {
	InboundID string `json:"inbound_id"`
	Name string `json:"name"`
	EndpointHost string `json:"endpoint_host"`
	EndpointPort uint16 `json:"endpoint_port"`
	CategoryTags []string `json:"category_tags"`
	Priority int `json:"priority"`
}

type generatorPreviewRequest struct {
	Candidates []generatorCandidateRequest `json:"candidates"`
}

type generatorApplyRequest struct {
	Candidates []generatorCandidateRequest `json:"candidates"`
	ExpectedPlanSHA256 string `json:"expected_plan_sha256"`
}

func (a *nodeAPI) getGeneratorSettings(w http.ResponseWriter,r *http.Request) {
	settings,err:=generator.LoadSettings(r.Context(),a.repo.DB)
	if err!=nil { writeJSON(w,http.StatusInternalServerError,map[string]string{"error":"unable to load entry generator settings"});return }
	writeJSON(w,http.StatusOK,settings)
}

func (a *nodeAPI) saveGeneratorSettings(w http.ResponseWriter,r *http.Request) {
	var settings generator.Settings
	if !decodeJSON(w,r,&settings) { return }
	if err:=generator.SaveSettings(r.Context(),a.repo.DB,settings);err!=nil {
		writeJSON(w,http.StatusBadRequest,map[string]string{"error":err.Error()});return
	}
	writeJSON(w,http.StatusOK,map[string]any{"saved":true,"settings":settings})
}

func (a *nodeAPI) buildEntryGenerationPlan(ctx context.Context,q generatorPreviewRequest) (generator.Plan,error) {
	settings,err:=generator.LoadSettings(ctx,a.repo.DB)
	if err!=nil { return generator.Plan{},fmt.Errorf("unable to load entry generator settings: %w",err) }
	existing,err:=a.repo.ListEntries(ctx)
	if err!=nil { return generator.Plan{},fmt.Errorf("unable to load existing entries: %w",err) }
	candidates:=make([]generator.Candidate,0,len(q.Candidates))
	for index,item:=range q.Candidates {
		inbound,err:=a.repo.GetInbound(ctx,strings.TrimSpace(item.InboundID))
		if err!=nil { return generator.Plan{},fmt.Errorf("candidate %d references an unknown inbound",index) }
		if !inbound.Enabled { return generator.Plan{},fmt.Errorf("candidate %d inbound is disabled",index) }
		host:=strings.TrimSpace(item.EndpointHost)
		if host=="" || strings.ContainsAny(host," \t\r\n/") { return generator.Plan{},fmt.Errorf("candidate %d endpoint_host must be a hostname or IP address",index) }
		if _,ipErr:=netip.ParseAddr(host);ipErr!=nil && !singbox.ValidHandshakeHost(host) {
			return generator.Plan{},fmt.Errorf("candidate %d endpoint_host must be a valid hostname or IP address",index)
		}
		templateID:=""
		switch {
		case inbound.Protocol=="vless" && inbound.Transport=="tcp" && inbound.Security=="reality": templateID="vless-reality-tcp"
		case inbound.Protocol=="vless" && inbound.Transport=="tcp" && inbound.Security=="tls": templateID="vless-tls-tcp"
		default: return generator.Plan{},fmt.Errorf("candidate %d has no compatible entry template",index)
		}
		for _,tag:=range item.CategoryTags {
			if strings.EqualFold(strings.TrimSpace(tag),"cdn") {
				return generator.Plan{},fmt.Errorf("candidate %d: CDN candidates are disabled until an explicit verified origin/relay path can be stored and checked",index)
			}
		}
		if inbound.Security=="reality" {
			var secret struct {
				PrivateKey string `json:"private_key"`
				PublicKey string `json:"public_key"`
				ShortID string `json:"short_id"`
				HandshakeServer string `json:"handshake_server"`
				HandshakePort uint16 `json:"handshake_port"`
			}
			if err:=a.repo.GetInboundSecret(ctx,inbound.ID,&secret);err!=nil{return generator.Plan{},fmt.Errorf("candidate %d: REALITY credentials are not configured",index)}
			_,err:=singbox.BuildVLESSRealityInbound(singbox.RealityInboundOptions{
				Tag:"generator-validation",Listen:inbound.ListenAddress,ListenPort:inbound.ListenPort,
				HandshakeServer:secret.HandshakeServer,HandshakePort:secret.HandshakePort,
				Users:[]singbox.VLESSUser{{Name:"validation",UUID:"11111111-1111-4111-8111-111111111111"}},
				Credentials:singbox.RealityCredentials{PrivateKey:secret.PrivateKey,PublicKey:secret.PublicKey,ShortID:secret.ShortID},
			})
			if err!=nil{return generator.Plan{},fmt.Errorf("candidate %d: invalid REALITY server credentials: %w",index,err)}
		} else {
			var certificate singbox.TLSCertificate
			if err:=a.repo.GetInboundSecret(ctx,inbound.ID,&certificate);err!=nil{return generator.Plan{},fmt.Errorf("candidate %d: TLS certificate is not configured",index)}
			if _,err:=singbox.ValidateTLSCertificate(certificate,time.Now());err!=nil{return generator.Plan{},fmt.Errorf("candidate %d: invalid TLS certificate: %w",index,err)}
		}
		entry:=node.ClientEntry{
			InboundID:inbound.ID,Name:strings.TrimSpace(item.Name),EndpointHost:host,EndpointPort:item.EndpointPort,
			Protocol:inbound.Protocol,Transport:inbound.Transport,Security:inbound.Security,
			TemplateID:templateID,Enabled:true,CategoryTags:item.CategoryTags,
		}
		if entry.Name=="" { entry.Name=host }
		entry.Fingerprint=generator.Fingerprint(entry)
		entry.ID="auto-"+entry.Fingerprint[:20]
		if err:=entry.ValidateFor(inbound);err!=nil { return generator.Plan{},fmt.Errorf("candidate %d: %w",index,err) }
		candidates=append(candidates,generator.Candidate{Entry:entry,Priority:item.Priority})
	}
	return generator.PlanEntries(existing,candidates,settings)
}

func (a *nodeAPI) previewEntryGeneration(w http.ResponseWriter,r *http.Request) {
	var q generatorPreviewRequest
	if !decodeJSON(w,r,&q) { return }
	plan,err:=a.buildEntryGenerationPlan(r.Context(),q)
	if err!=nil { writeJSON(w,http.StatusUnprocessableEntity,map[string]string{"error":err.Error()});return }
	digest,err:=generator.PlanDigest(plan)
	if err!=nil { writeJSON(w,http.StatusInternalServerError,map[string]string{"error":"unable to calculate preview digest"});return }
	writeJSON(w,http.StatusOK,map[string]any{"plan":plan,"plan_sha256":digest})
}

func (a *nodeAPI) applyEntryGeneration(w http.ResponseWriter,r *http.Request) {
	var q generatorApplyRequest
	if !decodeJSON(w,r,&q) { return }
	if len(q.ExpectedPlanSHA256)!=64 { writeJSON(w,http.StatusBadRequest,map[string]string{"error":"expected_plan_sha256 from preview is required"});return }
	plan,err:=a.buildEntryGenerationPlan(r.Context(),generatorPreviewRequest{Candidates:q.Candidates})
	if err!=nil { writeJSON(w,http.StatusUnprocessableEntity,map[string]string{"error":err.Error()});return }
	digest,err:=generator.PlanDigest(plan)
	if err!=nil { writeJSON(w,http.StatusInternalServerError,map[string]string{"error":"unable to calculate plan digest"});return }
	if digest!=q.ExpectedPlanSHA256 { writeJSON(w,http.StatusConflict,map[string]string{"error":"entry data or generator settings changed after preview; preview again"});return }
	if len(plan.Accepted)==0 { writeJSON(w,http.StatusOK,map[string]any{"created":0,"items":[]any{},"plan_sha256":digest});return }
	settings:=plan.Settings
	entries:=make([]node.ClientEntry,0,len(plan.Accepted))
	uuids:=make([]string,0,len(plan.Accepted))
	for _,decision:=range plan.Accepted {
		uuid,err:=singbox.GenerateVLESSUUID()
		if err!=nil { writeJSON(w,http.StatusInternalServerError,map[string]string{"error":"unable to generate client UUIDs"});return }
		entries=append(entries,decision.Entry)
		uuids=append(uuids,uuid)
	}
	settingsJSON,err:=json.Marshal(settings)
	if err!=nil{writeJSON(w,http.StatusInternalServerError,map[string]string{"error":"unable to serialize generator settings"});return}
	limits:=node.EntryLimits{ExpectedSettingsJSON:string(settingsJSON),Global:settings.GlobalLimit,Reality:settings.RealityLimit,CDN:settings.CDNLimit,TLS:settings.TLSLimit}
	if err:=a.repo.SaveGeneratedBatch(r.Context(),entries,uuids,limits);err!=nil {
		writeJSON(w,http.StatusConflict,map[string]any{"created":0,"error":err.Error()});return
	}
	items:=make([]map[string]string,0,len(entries))
	for i,entry:=range entries { items=append(items,map[string]string{"entry_id":entry.ID,"name":entry.Name,"uuid":uuids[i],"uuid_display":"shown_once"}) }
	writeJSON(w,http.StatusCreated,map[string]any{"created":len(items),"items":items,"plan_sha256":digest})
}
