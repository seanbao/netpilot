package mihomo

import (
	"encoding/json"
	"fmt"
	"maps"
	"slices"
	"time"

	"github.com/metacubex/mihomo/adapter/outboundgroup"
	"github.com/metacubex/mihomo/adapter/provider"
	"github.com/metacubex/mihomo/common/ruleauthority"
	C "github.com/metacubex/mihomo/constant"
	"github.com/metacubex/mihomo/tunnel"
	"github.com/metacubex/mihomo/tunnel/statistic"
	"github.com/seanbao/netpilot/internal/appservice"
)

type selectorSelectionReceipt struct {
	AppliedGroups     []string `json:"applied_groups"`
	ClosedConnections int      `json:"closed_connections"`
}

const (
	maxLiveSelectorMembers = 512
	maxLiveSelectorJSON    = 1 << 20
)

type liveSelectorGroups struct {
	TunnelRunning bool              `json:"tunnel_running"`
	OwnerEpoch    string            `json:"owner_epoch,omitempty"`
	ProxyRevision uint64            `json:"proxy_revision,omitempty,string"`
	Groups        []json.RawMessage `json:"groups"`
}

type liveSelectorGroup struct {
	GroupName        string            `json:"group_name"`
	Now              string            `json:"now"`
	DefaultSelected  string            `json:"default_selected"`
	EffectiveMembers []string          `json:"effective_members"`
	UsesProvider     bool              `json:"uses_provider"`
	ImplicitGlobal   bool              `json:"implicit_global"`
	MemberLatencyMS  map[string]uint16 `json:"member_latency_ms,omitempty"`
}

// ReadLiveSelectorGroupsJSON samples the selectors belonging to the current
// TUN. The optional expected epoch binds the read to a previously selected
// Host owner. The structural token fences asynchronous provider publications.
func ReadLiveSelectorGroupsJSON(expectedOwnerEpoch string) (string, error) {
	operations.Lock()
	defer operations.Unlock()
	owner := currentRouteAuthorityOwner.Load()
	if owner == nil || !owner.currentLocked() {
		return `{"tunnel_running":false,"groups":[]}`, nil
	}
	if expectedOwnerEpoch != "" && owner.OwnerEpoch != expectedOwnerEpoch {
		return "", errRouteAuthorityReadStale
	}

	token := ruleauthority.Read()
	revision := token.Source().NativeEpoch
	if revision == 0 {
		return "", errRouteAuthorityReadStale
	}
	result := liveSelectorGroups{
		TunnelRunning: true, OwnerEpoch: owner.OwnerEpoch, ProxyRevision: revision,
		Groups: []json.RawMessage{},
	}
	proxies := tunnel.Proxies()
	encodedSize := 256 // Allow for the surrounding fields and owner.
	for _, name := range slices.Sorted(maps.Keys(proxies)) {
		if sel := runtimeSelector(proxies[name]); sel != nil {
			group, err := json.Marshal(readLiveSelectorGroup(name, sel))
			if err != nil {
				return "", err
			}
			// OP167 has no pagination token. Keep complete groups within the
			// byte budget; an omitted group has no confirmed live inventory.
			if encodedSize+len(group)+1 > maxLiveSelectorJSON {
				continue
			}
			encodedSize += len(group) + 1
			result.Groups = append(result.Groups, group)
		}
	}
	if !ruleauthority.Current(token) || currentRouteAuthorityOwner.Load() != owner || !owner.currentLocked() {
		return "", errRouteAuthorityReadStale
	}
	encoded, err := json.Marshal(result)
	return string(encoded), err
}

func readLiveSelectorGroup(name string, sel *outboundgroup.Selector) liveSelectorGroup {
	members := sel.Proxies()
	providers := sel.Providers()
	group := liveSelectorGroup{
		GroupName: name, Now: sel.CurrentMember(members), DefaultSelected: sel.RouteDefaultSelected(),
		EffectiveMembers: make([]string, 0, min(len(members), maxLiveSelectorMembers)),
		UsesProvider:     sel.HasDynamicMembership(),
		ImplicitGlobal:   name == "GLOBAL" && len(providers) == 1 && providers[0].Name() == provider.ReservedName,
	}
	seen := make(map[string]bool, cap(group.EffectiveMembers))
	for _, member := range members {
		name := member.Name()
		if seen[name] {
			continue
		}
		seen[name] = true
		group.EffectiveMembers = append(group.EffectiveMembers, name)
		history := member.DelayHistory()
		if len(history) != 0 && history[len(history)-1].Delay != 0 {
			if group.MemberLatencyMS == nil {
				group.MemberLatencyMS = make(map[string]uint16)
			}
			group.MemberLatencyMS[name] = history[len(history)-1].Delay
		}
		if len(group.EffectiveMembers) == maxLiveSelectorMembers {
			break
		}
	}
	return group
}

// ApplySelectorGroupSelectionJSON changes the selection of the current runtime
// owner in memory. Only subsequent dials use the selection by default.
func ApplySelectorGroupSelectionJSON(ownerEpoch, groupName, memberName string, resetToDefault, resetAll, closeExisting bool) (string, error) {
	return applySelectorGroupSelection(appservice.DefaultService(), ownerEpoch, groupName, memberName, resetToDefault, resetAll, closeExisting)
}

func applySelectorGroupSelection(service *appservice.Service, ownerEpoch, groupName, memberName string, resetToDefault, resetAll, closeExisting bool) (string, error) {
	var receipt selectorSelectionReceipt
	var switchStarted time.Time
	var owner *routeAuthorityOwner
	err := service.ApplyRuntimeSelectorChange(func() (previous, next appservice.RuntimeCatalogPublication, err error) {
		operations.Lock()
		defer operations.Unlock()
		owner = currentRouteAuthorityOwner.Load()
		if owner == nil || owner.OwnerEpoch != ownerEpoch || !owner.currentLocked() {
			return previous, next, errRouteAuthorityReadStale
		}
		switchStarted = time.Now()
		before := ruleauthority.Read().Source()
		receipt, err = applySelectorGroupSelectionLocked(groupName, memberName, resetToDefault, resetAll)
		if err != nil || len(receipt.AppliedGroups) == 0 || before.NativeEpoch == 0 {
			return previous, next, err
		}
		previous = appservice.RuntimeCatalogPublication{OwnerEpoch: owner.OwnerEpoch, ArtifactSHA256: owner.ArtifactSHA256,
			NativeEpoch: before.NativeEpoch, RuleRevision: before.RuleRevision, ProxyRevision: before.ProxyRevision}
		// Each successful Set/Reset owns exactly one Begin/End pair. An
		// intervening provider, rule or config write must retire the previous
		// publication without attributing that change to the manual selection.
		token := ruleauthority.Read()
		after := token.Source()
		if after.NativeEpoch > before.NativeEpoch && after.NativeEpoch-before.NativeEpoch == 2*uint64(len(receipt.AppliedGroups)) &&
			after.RuleRevision == before.RuleRevision && after.ProxyRevision != before.ProxyRevision &&
			currentRouteAuthorityOwner.Load() == owner && owner.currentLocked() && ruleauthority.Current(token) {
			next = appservice.RuntimeCatalogPublication{OwnerEpoch: owner.OwnerEpoch, ArtifactSHA256: owner.ArtifactSHA256,
				NativeEpoch: after.NativeEpoch, RuleRevision: after.RuleRevision, ProxyRevision: after.ProxyRevision}
		}
		return previous, next, nil
	})
	if err != nil {
		return "", err
	}
	if len(receipt.AppliedGroups) > 0 {
		// Rebuild ordinary observation facts outside Core's store lock. A
		// capture failure cannot undo a selection or make the old source current.
		operations.Lock()
		if currentRouteAuthorityOwner.Load() == owner && owner.currentLocked() {
			_, _ = tunnel.CaptureRouteAuthorityCatalog()
		}
		operations.Unlock()
	}
	if closeExisting && len(receipt.AppliedGroups) > 0 {
		statistic.DefaultManager.Range(func(tracker statistic.Tracker) bool {
			info := tracker.Info()
			if !info.Start.After(switchStarted) && slices.ContainsFunc(info.Chain, func(name string) bool {
				_, switched := slices.BinarySearch(receipt.AppliedGroups, name)
				return switched
			}) {
				if closed, err := tunnel.CloseTrackedTransport(tracker); closed && err == nil {
					receipt.ClosedConnections++
				}
			}
			return true
		})
	}
	return encodeSelectorSelectionReceipt(receipt)
}

func applySelectorGroupSelectionLocked(groupName, memberName string, resetToDefault, resetAll bool) (selectorSelectionReceipt, error) {
	receipt := selectorSelectionReceipt{AppliedGroups: []string{}}
	proxies := tunnel.Proxies()
	groups := []string{groupName}
	if resetAll {
		groups = slices.Sorted(maps.Keys(proxies))
	}
	for _, group := range groups {
		sel := runtimeSelector(proxies[group])
		if sel == nil {
			if resetAll {
				continue
			}
			return receipt, fmt.Errorf("Mihomo group %q is not a selector", group)
		}
		if resetToDefault || resetAll {
			sel.ResetToDefault()
		} else if err := sel.Set(memberName); err != nil {
			return receipt, fmt.Errorf("set Mihomo selector %q: %w", group, err)
		}
		receipt.AppliedGroups = append(receipt.AppliedGroups, group)
	}
	return receipt, nil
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
	if len(receipt.AppliedGroups) > 0 {
		_, _ = tunnel.CaptureRouteAuthorityCatalog()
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

func encodeSelectorSelectionReceipt(receipt selectorSelectionReceipt) (string, error) {
	encoded, err := json.Marshal(receipt)
	return string(encoded), err
}
