package mihomo

import (
	"encoding/json"
	"fmt"
	"maps"
	"slices"
	"time"

	"github.com/metacubex/mihomo/adapter/outboundgroup"
	C "github.com/metacubex/mihomo/constant"
	"github.com/metacubex/mihomo/tunnel"
	"github.com/metacubex/mihomo/tunnel/statistic"
)

type selectorSelectionReceipt struct {
	AppliedGroups     []string `json:"applied_groups"`
	ClosedConnections int      `json:"closed_connections"`
}

// ApplySelectorGroupSelectionJSON changes the selection of the current runtime
// owner in memory. Only subsequent dials use the selection by default.
func ApplySelectorGroupSelectionJSON(ownerEpoch, groupName, memberName string, resetToDefault, resetAll, closeExisting bool) (string, error) {
	operations.Lock()
	defer operations.Unlock()
	owner := currentRouteAuthorityOwner.Load()
	if owner == nil || owner.OwnerEpoch != ownerEpoch || !owner.currentLocked() {
		return "", errRouteAuthorityReadStale
	}

	proxies := tunnel.Proxies()
	groups := []string{groupName}
	if resetAll {
		groups = slices.Sorted(maps.Keys(proxies))
	}
	switchStarted := time.Now()
	receipt := selectorSelectionReceipt{AppliedGroups: []string{}}
	for _, group := range groups {
		sel := runtimeSelector(proxies[group])
		if sel == nil {
			if resetAll {
				continue
			}
			return "", fmt.Errorf("Mihomo group %q is not a selector", group)
		}
		target := memberName
		if resetToDefault || resetAll {
			target = selectorDefault(sel)
		}
		if err := sel.Set(target); err != nil {
			if resetAll {
				continue // A provider can replace members while its selector is being reset.
			}
			return "", fmt.Errorf("set Mihomo selector %q: %w", group, err)
		}
		receipt.AppliedGroups = append(receipt.AppliedGroups, group)
	}
	if len(receipt.AppliedGroups) > 0 {
		// Publish structural observation authority for the new selector state.
		// A failed capture must preserve the successful selection.
		_, _ = tunnel.CaptureRouteAuthorityCatalog()
		if closeExisting {
			statistic.DefaultManager.Range(func(tracker statistic.Tracker) bool {
				info := tracker.Info()
				if !info.Start.After(switchStarted) && slices.ContainsFunc(info.Chain, func(name string) bool {
					_, switched := slices.BinarySearch(receipt.AppliedGroups, name)
					return switched
				}) && tracker.Close() == nil {
					receipt.ClosedConnections++
				}
				return true
			})
		}
	}
	return encodeSelectorSelectionReceipt(receipt)
}

// ApplyInitialSelectorOverridesJSON replays Core's saved choices after a native
// configuration load or replacement and before its observation owner is bound.
func ApplyInitialSelectorOverridesJSON(overridesJSON string) (string, error) {
	operations.Lock()
	defer operations.Unlock()
	var overrides map[string]string
	if err := json.Unmarshal([]byte(overridesJSON), &overrides); err != nil {
		return "", fmt.Errorf("decode Mihomo selector overrides: %w", err)
	}
	receipt := selectorSelectionReceipt{AppliedGroups: []string{}}
	proxies := tunnel.Proxies()
	for _, group := range slices.Sorted(maps.Keys(overrides)) {
		if sel := runtimeSelector(proxies[group]); sel != nil && sel.Set(overrides[group]) == nil {
			receipt.AppliedGroups = append(receipt.AppliedGroups, group)
		}
	}
	return encodeSelectorSelectionReceipt(receipt)
}

func runtimeSelector(proxy C.Proxy) *outboundgroup.Selector {
	if proxy == nil || proxy.Type() != C.Selector {
		return nil
	}
	sel, _ := proxy.Adapter().(*outboundgroup.Selector)
	return sel
}

func selectorDefault(sel *outboundgroup.Selector) string {
	members := sel.Proxies()
	defaultName := sel.RouteDefaultSelected()
	for _, member := range members {
		if member.Name() == defaultName {
			return defaultName
		}
	}
	if len(members) == 0 {
		return ""
	}
	return members[0].Name()
}

func encodeSelectorSelectionReceipt(receipt selectorSelectionReceipt) (string, error) {
	encoded, err := json.Marshal(receipt)
	return string(encoded), err
}
