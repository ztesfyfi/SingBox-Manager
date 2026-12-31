package subscription

import (
	"context"
	"fmt"
	"sort"
	"strings"

	"github.com/ztesfyfi/SingBox-Manager/backend/internal/node"
	"github.com/ztesfyfi/SingBox-Manager/backend/internal/singbox"
)

type ValidatedEntry struct {
	Entry node.ClientEntry
	Inbound node.Inbound
	UUID string
	RealityPublicKey string
	RealityShortID string
	RealityServerName string
}

type EntryFailure struct {
	EntryID string
	Reason string
}

type configChecker func(context.Context, []byte) (string, error)

// ValidateEntries isolates validation by client entry. A broken credential or
// endpoint skips only that entry; database/list failures remain fatal.
func ValidateEntries(ctx context.Context, repo *node.Repository, manager *singbox.Manager) ([]ValidatedEntry, []EntryFailure, error) {
	if repo == nil || manager == nil { return nil, nil, fmt.Errorf("node repository and sing-box manager are required") }
	return validateEntries(ctx, repo, manager.CheckConfig)
}

// ValidateSelectedEntries validates only the ordered entry IDs assigned to a subscription.
func ValidateSelectedEntries(ctx context.Context, repo *node.Repository, manager *singbox.Manager, entryIDs []string) ([]ValidatedEntry, []EntryFailure, error) {
	if repo == nil || manager == nil { return nil, nil, fmt.Errorf("node repository and sing-box manager are required") }
	return validateSelectedEntries(ctx, repo, manager.CheckConfig, entryIDs)
}

func validateEntries(ctx context.Context, repo *node.Repository, check configChecker) ([]ValidatedEntry, []EntryFailure, error) {
	return validateSelectedEntries(ctx, repo, check, nil)
}

func validateSelectedEntries(ctx context.Context, repo *node.Repository, check configChecker, selectedIDs []string) ([]ValidatedEntry, []EntryFailure, error) {
	inbounds, err := repo.ListInbounds(ctx)
	if err != nil { return nil, nil, err }
	byID := make(map[string]node.Inbound, len(inbounds))
	for _, inbound := range inbounds { byID[inbound.ID] = inbound }
	entries, err := repo.ListEntries(ctx)
	if err != nil { return nil, nil, err }
	selected := make(map[string]bool, len(selectedIDs))
	selectedOrder := make(map[string]int, len(selectedIDs))
	for index, id := range selectedIDs { selected[id] = true; if _, exists := selectedOrder[id]; !exists { selectedOrder[id] = index } }
	valid := make([]ValidatedEntry, 0, len(entries))
	failures := make([]EntryFailure, 0)
	seenNames := make(map[string]bool)
	for _, entry := range entries {
		if selectedIDs != nil && !selected[entry.ID] { continue }
		if !entry.Enabled { continue }
		inbound, ok := byID[entry.InboundID]
		if !ok || !inbound.Enabled { continue }
		fail := func(reason string) { failures = append(failures, EntryFailure{EntryID: entry.ID, Reason: reason}) }
		if entry.Protocol != "vless" || entry.Transport != "tcp" || (entry.Security != "reality" && entry.Security != "tls") {
			fail("unsupported protocol, transport or security"); continue
		}
		name := strings.TrimSpace(entry.Name)
		if name == "" { fail("empty node name"); continue }
		if seenNames[name] { fail("duplicate node name"); continue }
		if strings.TrimSpace(entry.EndpointHost) == "" || entry.EndpointPort == 0 { fail("invalid endpoint"); continue }
		var clientSecret struct { UUID string `json:"uuid"` }
		if err := repo.GetEntrySecret(ctx, entry.ID, &clientSecret); err != nil { fail("client UUID unavailable"); continue }
		var serverConfig map[string]any
		result := ValidatedEntry{Entry: entry, Inbound: inbound, UUID: clientSecret.UUID}
		switch entry.Security {
		case "reality":
			var secret struct {
				PrivateKey string `json:"private_key"`
				PublicKey string `json:"public_key"`
				ShortID string `json:"short_id"`
				HandshakeServer string `json:"handshake_server"`
				HandshakePort uint16 `json:"handshake_port"`
			}
			if err := repo.GetInboundSecret(ctx, inbound.ID, &secret); err != nil { fail("REALITY credentials unavailable"); continue }
			serverConfig, err = singbox.BuildVLESSRealityInbound(singbox.RealityInboundOptions{
				Tag: "subscription-" + inbound.ID, Listen: inbound.ListenAddress, ListenPort: inbound.ListenPort,
				HandshakeServer: secret.HandshakeServer, HandshakePort: secret.HandshakePort,
				Users: []singbox.VLESSUser{{Name: entry.Name, UUID: clientSecret.UUID}},
				Credentials: singbox.RealityCredentials{PrivateKey: secret.PrivateKey, PublicKey: secret.PublicKey, ShortID: secret.ShortID},
			})
			result.RealityPublicKey, result.RealityShortID, result.RealityServerName = secret.PublicKey, secret.ShortID, secret.HandshakeServer
		case "tls":
			var cert singbox.TLSCertificate
			if err := repo.GetInboundSecret(ctx, inbound.ID, &cert); err != nil { fail("TLS certificate unavailable"); continue }
			serverConfig, err = singbox.BuildVLESSTLSInbound(singbox.TLSServerOptions{
				Tag: "subscription-" + inbound.ID, Listen: inbound.ListenAddress, ListenPort: inbound.ListenPort,
				Users: []singbox.VLESSUser{{Name: entry.Name, UUID: clientSecret.UUID}}, Certificate: cert,
			})
		}
		if err != nil { fail("server credentials or client UUID are invalid"); continue }
		config, err := singbox.MarshalConfig(map[string]any{
			"log": map[string]any{"level":"error"},
			"inbounds": []map[string]any{serverConfig},
			"outbounds": []map[string]any{{"type":"direct","tag":"direct"}},
			"route": map[string]any{"final":"direct"},
		})
		if err != nil { fail("unable to encode isolated node config"); continue }
		if output, err := check(ctx, config); err != nil {
			_ = output
			fail("sing-box rejected isolated node config"); continue
		}
		seenNames[name] = true
		valid = append(valid, result)
	}
	if selectedIDs != nil {
		sort.SliceStable(valid, func(i, j int) bool { return selectedOrder[valid[i].Entry.ID] < selectedOrder[valid[j].Entry.ID] })
	}
	return valid, failures, nil
}


// ApplyDisplayNames overlays subscription-local aliases without mutating persisted client entries.
func ApplyDisplayNames(entries []ValidatedEntry, displayNames map[string]string) {
	if len(displayNames) == 0 { return }
	for index := range entries {
		if name := strings.TrimSpace(displayNames[entries[index].Entry.ID]); name != "" {
			entries[index].Entry.Name = name
		}
	}
}
