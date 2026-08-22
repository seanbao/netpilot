package appservice

import (
	"fmt"
	"net/netip"
	"strings"

	"github.com/seanbao/netpilot/internal/model"
	"github.com/seanbao/netpilot/internal/routing"
)

// This projection consumes only retained explicit FixedPath instructions. A
// candidate, learned cache, all_rules policy or migration marker never enters
// this independent authority lane. The original YAML is not rewritten.
func buildRuntimeFixedRouteOperations(config *model.RuntimeConfig, graph routing.PathGraph, catalog routing.RouteCatalog, network routing.NetworkContext, deadline int64) (*routing.FixedRouteOperationCollection, error) {
	if config == nil || config.Profile == nil || config.ProfileID != graph.ProfileIdentity.ID ||
		catalog.Source.Profile != graph.ProfileIdentity || config.ConfigurationRevision != catalog.Source.ConfigurationRevision {
		return nil, routing.ErrFixedRouteOperation
	}
	entries := make([]routing.FixedRouteOperation, 0)
	for _, overlay := range config.RuleOverlays {
		if !overlay.Enabled || overlay.FixedPath == nil {
			continue
		}
		if overlay.ProfileID != "" && overlay.ProfileID != config.ProfileID {
			return nil, routing.ErrFixedRouteOperation
		}
		path, err := runtimeSnapshotBoundPath(graph, *overlay.FixedPath)
		if err != nil {
			return nil, fmt.Errorf("fixed operation %q: %w", overlay.ID, err)
		}
		key := routing.RouteMatchKey{Kind: strings.ToUpper(strings.TrimSpace(overlay.Kind)), Value: strings.TrimSpace(overlay.Value)}
		if key.Kind == "IP-CIDR" || key.Kind == "IP-CIDR6" {
			prefix, err := netip.ParsePrefix(key.Value)
			if err != nil {
				return nil, fmt.Errorf("fixed operation %q: invalid prefix", overlay.ID)
			}
			key.Value = prefix.Masked().String()
		}
		entries = append(entries, routing.FixedRouteOperation{RecordID: overlay.ID, MatchKey: key, Path: path})
	}
	// Empty current publication needs no separate revocation counter: replacing
	// the atomically installed snapshot revokes every prior per-flow capability.
	if len(entries) == 0 {
		return nil, nil
	}
	collection, err := routing.BuildFixedRouteOperationCollection(catalog.Source, catalog.IdentitySHA256, network, deadline, entries)
	if err != nil {
		return nil, err
	}
	return &collection, nil
}
