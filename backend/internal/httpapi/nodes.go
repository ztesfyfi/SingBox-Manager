package httpapi

import (
	"encoding/json"
	"errors"
	"net/http"
	"strings"

	"github.com/ztesfyfi/SingBox-Manager/backend/internal/node"
)

type nodeAPI struct { repo *node.Repository }

type inboundRequest struct {
	ID string `json:"id"`
	Name string `json:"name"`
	Protocol string `json:"protocol"`
	Transport string `json:"transport"`
	Security string `json:"security"`
	ListenAddress string `json:"listen_address"`
	ListenPort uint16 `json:"listen_port"`
	Enabled bool `json:"enabled"`
}
type entryRequest struct {
	ID string `json:"id"`
	InboundID string `json:"inbound_id"`
	Name string `json:"name"`
	EndpointHost string `json:"endpoint_host"`
	EndpointPort uint16 `json:"endpoint_port"`
	Protocol string `json:"protocol"`
	Transport string `json:"transport"`
	Security string `json:"security"`
	TemplateID string `json:"template_id"`
	Fingerprint string `json:"fingerprint"`
	Enabled bool `json:"enabled"`
	SortOrder int `json:"sort_order"`
}

func (a *nodeAPI) listInbounds(w http.ResponseWriter,r *http.Request){v,e:=a.repo.ListInbounds(r.Context());if e!=nil{writeJSON(w,500,map[string]string{"error":"database error"});return};writeJSON(w,200,map[string]any{"items":v})}
func (a *nodeAPI) saveInbound(w http.ResponseWriter,r *http.Request){
	var q inboundRequest;if !decodeJSON(w,r,&q){return}
	v:=node.Inbound{ID:strings.TrimSpace(q.ID),Name:strings.TrimSpace(q.Name),Protocol:q.Protocol,Transport:q.Transport,Security:q.Security,ListenAddress:q.ListenAddress,ListenPort:q.ListenPort,Enabled:q.Enabled}
	if e:=a.repo.SaveInbound(r.Context(),v);e!=nil{writeJSON(w,400,map[string]string{"error":e.Error()});return}
	writeJSON(w,200,map[string]any{"saved":true,"id":v.ID})
}
func (a *nodeAPI) deleteInbound(w http.ResponseWriter,r *http.Request){
	id:=strings.TrimSpace(r.PathValue("id"));if id==""{writeJSON(w,400,map[string]string{"error":"id required"});return}
	if e:=a.repo.DeleteInbound(r.Context(),id);e!=nil{writeJSON(w,409,map[string]string{"error":e.Error()});return};writeJSON(w,200,map[string]bool{"deleted":true})
}
func (a *nodeAPI) listEntries(w http.ResponseWriter,r *http.Request){v,e:=a.repo.ListEntries(r.Context());if e!=nil{writeJSON(w,500,map[string]string{"error":"database error"});return};writeJSON(w,200,map[string]any{"items":v})}
func (a *nodeAPI) saveEntry(w http.ResponseWriter,r *http.Request){
	var q entryRequest;if !decodeJSON(w,r,&q){return}
	v:=node.ClientEntry{ID:strings.TrimSpace(q.ID),InboundID:strings.TrimSpace(q.InboundID),Name:strings.TrimSpace(q.Name),EndpointHost:strings.TrimSpace(q.EndpointHost),EndpointPort:q.EndpointPort,Protocol:q.Protocol,Transport:q.Transport,Security:q.Security,TemplateID:q.TemplateID,Fingerprint:q.Fingerprint,Enabled:q.Enabled,SortOrder:q.SortOrder}
	if e:=a.repo.SaveEntry(r.Context(),v);e!=nil{status:=400;if errors.Is(e,errors.ErrUnsupported){status=400};writeJSON(w,status,map[string]string{"error":e.Error()});return}
	writeJSON(w,200,map[string]any{"saved":true,"id":v.ID})
}
func (a *nodeAPI) deleteEntry(w http.ResponseWriter,r *http.Request){
	id:=strings.TrimSpace(r.PathValue("id"));if id==""{writeJSON(w,400,map[string]string{"error":"id required"});return}
	if e:=a.repo.DeleteEntry(r.Context(),id);e!=nil{if errors.Is(e,json.InvalidUnmarshalError{}){writeJSON(w,400,map[string]string{"error":"invalid id"});return};writeJSON(w,404,map[string]string{"error":"entry not found"});return};writeJSON(w,200,map[string]bool{"deleted":true})
}
