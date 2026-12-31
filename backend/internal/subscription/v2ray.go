package subscription

import (
	"context"
	"encoding/base64"
	"fmt"
	"net"
	"net/url"
	"strconv"
	"strings"

	"github.com/ztesfyfi/SingBox-Manager/backend/internal/node"
	"github.com/ztesfyfi/SingBox-Manager/backend/internal/singbox"
)

func BuildV2RayBase64(ctx context.Context, repo *node.Repository, manager *singbox.Manager) ([]byte, error) {
	output, _, err := BuildV2RayBase64WithReport(ctx, repo, manager)
	return output, err
}

func BuildV2RayBase64WithReport(ctx context.Context, repo *node.Repository, manager *singbox.Manager) ([]byte, int, error) {
	return BuildV2RayBase64ForEntries(ctx, repo, manager, nil)
}

func BuildV2RayBase64ForEntries(ctx context.Context, repo *node.Repository, manager *singbox.Manager, selectedIDs []string) ([]byte, int, error) { return BuildV2RayBase64ForEntriesWithNames(ctx,repo,manager,selectedIDs,nil) }

func BuildV2RayBase64ForEntriesWithNames(ctx context.Context, repo *node.Repository, manager *singbox.Manager, selectedIDs []string, displayNames map[string]string) ([]byte, int, error) {
	var entries []ValidatedEntry
	var failures []EntryFailure
	var err error
	if selectedIDs == nil { entries, failures, err = ValidateEntries(ctx, repo, manager) } else { entries, failures, err = ValidateSelectedEntries(ctx, repo, manager, selectedIDs) }
	if err != nil { return nil, 0, err }
	ApplyDisplayNames(entries,displayNames)
	output, err := buildV2RayBase64(entries)
	return output, len(failures), err
}

func buildV2RayBase64(entries []ValidatedEntry) ([]byte, error) {
	uris := make([]string, 0, len(entries))
	seenNames := make(map[string]bool, len(entries))
	for _, item := range entries {
		name := strings.TrimSpace(item.Entry.Name)
		if name == "" || seenNames[name] { return nil, fmt.Errorf("subscription node names must be non-empty and unique") }
		seenNames[name] = true
		entry := item.Entry
		query := url.Values{"encryption": []string{"none"}, "type": []string{"tcp"}}
		if entry.Security == "reality" {
			query.Set("security", "reality")
			query.Set("sni", item.RealityServerName)
			query.Set("fp", "chrome")
			query.Set("pbk", item.RealityPublicKey)
			query.Set("sid", item.RealityShortID)
		} else {
			query.Set("security", "tls")
			query.Set("sni", entry.EndpointHost)
			query.Set("fp", "chrome")
		}
		host := net.JoinHostPort(entry.EndpointHost, strconv.Itoa(int(entry.EndpointPort)))
		link := url.URL{Scheme:"vless", User:url.User(item.UUID), Host:host, RawQuery:query.Encode(), Fragment:entry.Name}
		uris = append(uris, link.String())
	}
	if len(uris) == 0 { return nil, fmt.Errorf("no enabled, validated VLESS entries are available for this subscription") }
	return []byte(base64.StdEncoding.EncodeToString([]byte(strings.Join(uris, "\n")))), nil
}
