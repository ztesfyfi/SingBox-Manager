package generator

import (
	"context"
	"crypto/sha256"
	"database/sql"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"net/netip"
	"sort"
	"strings"

	"github.com/ztesfyfi/SingBox-Manager/backend/internal/node"
)

const settingsKey = "entry_generator_settings"

type Settings struct {
	Enabled bool `json:"enabled"`
	GlobalLimit int `json:"global_limit"`
	RealityLimit int `json:"reality_limit"`
	CDNLimit int `json:"cdn_limit"`
	TLSLimit int `json:"tls_limit"`
}

func DefaultSettings() Settings {
	return Settings{Enabled:true,GlobalLimit:30,RealityLimit:10,CDNLimit:10,TLSLimit:10}
}

func (s Settings) Validate() error {
	for name,value:=range map[string]int{"global_limit":s.GlobalLimit,"reality_limit":s.RealityLimit,"cdn_limit":s.CDNLimit,"tls_limit":s.TLSLimit} {
		if value<0 || value>1000 { return fmt.Errorf("%s must be between 0 and 1000",name) }
	}
	return nil
}

func LoadSettings(ctx context.Context, db *sql.DB) (Settings,error) {
	var raw string
	err:=db.QueryRowContext(ctx,"SELECT value FROM settings WHERE key=?",settingsKey).Scan(&raw)
	if err==sql.ErrNoRows { defaults:=DefaultSettings();if saveErr:=SaveSettings(ctx,db,defaults);saveErr!=nil{return Settings{},saveErr};return defaults,nil }
	if err!=nil { return Settings{},err }
	var s Settings
	if err=json.Unmarshal([]byte(raw),&s);err!=nil{return Settings{},fmt.Errorf("decode generator settings: %w",err)}
	if err=s.Validate();err!=nil{return Settings{},err}
	return s,nil
}

func SaveSettings(ctx context.Context, db *sql.DB, s Settings) error {
	if err:=s.Validate();err!=nil{return err}
	raw,err:=json.Marshal(s);if err!=nil{return err}
	_,err=db.ExecContext(ctx,`INSERT INTO settings(key,value) VALUES(?,?) ON CONFLICT(key) DO UPDATE SET value=excluded.value,updated_at=CURRENT_TIMESTAMP`,settingsKey,string(raw))
	return err
}

type Candidate struct {
	Entry node.ClientEntry
	Priority int
}

type Decision struct {
	Entry node.ClientEntry `json:"entry"`
	Action string `json:"action"`
	Categories []string `json:"categories"`
	Reason string `json:"reason,omitempty"`
}

type Plan struct {
	Settings Settings `json:"settings"`
	ExistingCount int `json:"existing_count"`
	Accepted []Decision `json:"accepted"`
	Skipped []Decision `json:"skipped"`
	Unchanged []Decision `json:"unchanged"`
	GlobalRemaining int `json:"global_remaining"`
	RealityCount int `json:"reality_count"`
	CDNCount int `json:"cdn_count"`
	TLSCount int `json:"tls_count"`
}

func Fingerprint(e node.ClientEntry) string {
	host := strings.TrimSpace(e.EndpointHost)
	if address, err := netip.ParseAddr(strings.Trim(host, "[]")); err == nil {
		host = address.Unmap().String()
	} else {
		host = strings.TrimSuffix(strings.ToLower(host), ".")
	}
	canonical := strings.ToLower(strings.TrimSpace(e.InboundID)) + "|" +
		host + "|" +
		fmt.Sprint(e.EndpointPort) + "|" +
		strings.ToLower(strings.TrimSpace(e.Protocol)) + "|" +
		strings.ToLower(strings.TrimSpace(e.Transport)) + "|" +
		strings.ToLower(strings.TrimSpace(e.Security)) + "|" +
		strings.ToLower(strings.TrimSpace(e.TemplateID))
	sum := sha256.Sum256([]byte(canonical))
	return hex.EncodeToString(sum[:])
}

func categories(e node.ClientEntry) []string {
	set:=map[string]bool{}
	switch e.Security { case "reality": set["reality"]=true; case "tls": set["tls"]=true }
	for _,tag:=range e.CategoryTags {
		tag=strings.ToLower(strings.TrimSpace(tag))
		if tag=="cdn" { set["cdn"]=true }
	}
	out:=make([]string,0,len(set))
	for _,v:=range []string{"reality","cdn","tls"} { if set[v] { out=append(out,v) } }
	return out
}

func PlanEntries(existing []node.ClientEntry, candidates []Candidate, settings Settings) (Plan,error) {
	if err:=settings.Validate();err!=nil{return Plan{},err}
	plan:=Plan{Settings:settings,ExistingCount:len(existing),Accepted:[]Decision{},Skipped:[]Decision{},Unchanged:[]Decision{}}
	fingerprints:=map[string]bool{}
	for _,e:=range existing {
		fp:=e.Fingerprint
		if fp=="" { fp=Fingerprint(e) }
		fingerprints[fp]=true
	}
	globalCount:=len(fingerprints)
	counts:=map[string]int{"reality":0,"cdn":0,"tls":0}
	seenByCategory:=map[string]map[string]bool{"reality":{},"cdn":{},"tls":{}}
	for _,e:=range existing {
		fp:=e.Fingerprint;if fp==""{fp=Fingerprint(e)}
		for _,cat:=range categories(e) { if !seenByCategory[cat][fp] { seenByCategory[cat][fp]=true;counts[cat]++ } }
	}
	sort.SliceStable(candidates,func(i,j int)bool{
		if candidates[i].Priority!=candidates[j].Priority{return candidates[i].Priority>candidates[j].Priority}
		return Fingerprint(candidates[i].Entry)<Fingerprint(candidates[j].Entry)
	})
	for _,candidate:=range candidates {
		e:=candidate.Entry
		fp:=Fingerprint(e);e.Fingerprint=fp
		if e.ID=="" { e.ID="auto-"+fp[:20] }
		if !e.Enabled { e.Enabled=true }
		cats:=categories(e)
		decision:=Decision{Entry:e,Categories:cats}
		if fingerprints[fp] {
			decision.Action="unchanged";decision.Reason="stable fingerprint already exists";plan.Unchanged=append(plan.Unchanged,decision);continue
		}
		if !settings.Enabled {
			decision.Action="skipped";decision.Reason="automatic entry generation is disabled";plan.Skipped=append(plan.Skipped,decision);continue
		}
		reason:=""
		if settings.GlobalLimit==0 || globalCount>=settings.GlobalLimit { reason="global entry limit reached" }
		for _,cat:=range cats {
			limit:=settings.RealityLimit
			if cat=="cdn"{limit=settings.CDNLimit};if cat=="tls"{limit=settings.TLSLimit}
			if limit==0 || counts[cat]>=limit { if reason=="" { reason=cat+" category limit reached" };break }
		}
		if reason!="" { decision.Action="skipped";decision.Reason=reason;plan.Skipped=append(plan.Skipped,decision);continue }
		decision.Action="create";plan.Accepted=append(plan.Accepted,decision);fingerprints[fp]=true;globalCount++
		for _,cat:=range cats { counts[cat]++ }
	}
	plan.GlobalRemaining=settings.GlobalLimit-globalCount
	if plan.GlobalRemaining<0 { plan.GlobalRemaining=0 }
	plan.RealityCount=counts["reality"];plan.CDNCount=counts["cdn"];plan.TLSCount=counts["tls"]
	return plan,nil
}

func PlanDigest(plan Plan) (string,error) {
	raw,err:=json.Marshal(plan);if err!=nil{return "",err}
	sum:=sha256.Sum256(raw)
	return hex.EncodeToString(sum[:]),nil
}
