package httpapi

import (
	"net/http"
	"net/netip"
	"strings"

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

func (a *nodeAPI) previewEntryGeneration(w http.ResponseWriter,r *http.Request) {
	var q generatorPreviewRequest
	if !decodeJSON(w,r,&q) { return }
	settings,err:=generator.LoadSettings(r.Context(),a.repo.DB)
	if err!=nil { writeJSON(w,http.StatusInternalServerError,map[string]string{"error":"unable to load entry generator settings"});return }
	existing,err:=a.repo.ListEntries(r.Context())
	if err!=nil { writeJSON(w,http.StatusInternalServerError,map[string]string{"error":"unable to load existing entries"});return }
	candidates:=make([]generator.Candidate,0,len(q.Candidates))
	for index,item:=range q.Candidates {
		inbound,err:=a.repo.GetInbound(r.Context(),strings.TrimSpace(item.InboundID))
		if err!=nil { writeJSON(w,http.StatusUnprocessableEntity,map[string]any{"candidate_index":index,"error":"candidate references an unknown inbound"});return }
		if !inbound.Enabled { writeJSON(w,http.StatusUnprocessableEntity,map[string]any{"candidate_index":index,"error":"candidate inbound is disabled"});return }
		host:=strings.TrimSpace(item.EndpointHost)
		if host=="" || strings.ContainsAny(host," \t\r\n/") { writeJSON(w,http.StatusBadRequest,map[string]any{"candidate_index":index,"error":"endpoint_host must be a hostname or IP address"});return }
		if _,ipErr:=netip.ParseAddr(host);ipErr!=nil && !singbox.ValidHandshakeHost(host) {
			writeJSON(w,http.StatusBadRequest,map[string]any{"candidate_index":index,"error":"endpoint_host must be a valid hostname or IP address"});return
		}
		templateID:=""
		switch {
		case inbound.Protocol=="vless" && inbound.Transport=="tcp" && inbound.Security=="reality": templateID="vless-reality-tcp"
		case inbound.Protocol=="vless" && inbound.Transport=="tcp" && inbound.Security=="tls": templateID="vless-tls-tcp"
		default: writeJSON(w,http.StatusUnprocessableEntity,map[string]any{"candidate_index":index,"error":"no compatible entry template for this inbound"});return
		}
		for _,tag:=range item.CategoryTags {
			if strings.EqualFold(strings.TrimSpace(tag),"cdn") {
				writeJSON(w,http.StatusUnprocessableEntity,map[string]any{"candidate_index":index,"error":"CDN candidates are disabled until an explicit verified origin/relay path can be stored and checked"});return
			}
		}
		entry:=node.ClientEntry{
			InboundID:inbound.ID,Name:strings.TrimSpace(item.Name),EndpointHost:host,EndpointPort:item.EndpointPort,
			Protocol:inbound.Protocol,Transport:inbound.Transport,Security:inbound.Security,
			TemplateID:templateID,Enabled:true,CategoryTags:item.CategoryTags,
		}
		if entry.Name=="" { entry.Name=host }
		entry.Fingerprint=generator.Fingerprint(entry)
		entry.ID="auto-"+entry.Fingerprint[:20]
		if err:=entry.ValidateFor(inbound);err!=nil { writeJSON(w,http.StatusBadRequest,map[string]any{"candidate_index":index,"error":err.Error()});return }
		candidates=append(candidates,generator.Candidate{Entry:entry,Priority:item.Priority})
	}
	plan,err:=generator.PlanEntries(existing,candidates,settings)
	if err!=nil { writeJSON(w,http.StatusBadRequest,map[string]string{"error":err.Error()});return }
	writeJSON(w,http.StatusOK,plan)
}
