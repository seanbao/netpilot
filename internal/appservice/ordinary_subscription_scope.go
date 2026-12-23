package appservice

import (
	"reflect"
	"strings"

	"github.com/seanbao/netpilot/internal/importer/clash"
	"github.com/seanbao/netpilot/internal/model"
)

// A subscription can change unrelated nodes or rules without changing the
// decision reviewed by the user. Keep the ordered matching prefix and every
// referenced static outbound. Unknown/dynamic dependencies require review.
type ordinarySubscriptionProof struct {
	old, next               *clash.Config
	oldObjects, nextObjects map[string]map[string]any
}

func newOrdinarySubscriptionProof(before, after *stateFile, id string) *ordinarySubscriptionProof {
	a, b := before.Profiles[id], after.Profiles[id]
	if a.Profile == nil || b.Profile == nil || a.Subscription == nil || b.Subscription == nil || a.Subscription.URL == "" || a.Subscription.URL != b.Subscription.URL ||
		a.Subscription.EffectiveSourceID() == "" || a.Subscription.EffectiveSourceID() != b.Subscription.EffectiveSourceID() ||
		a.Subscription.TrustedLANHTTPS != b.Subscription.TrustedLANHTTPS ||
		a.Profile.SourceName != b.Profile.SourceName || a.Content == b.Content ||
		validateProfileContentStringBody(a.Content, a.ContentRef) != nil || validateProfileContentStringBody(b.Content, b.ContentRef) != nil {
		return nil
	}
	p, q := before.RoutingPolicy[id], after.RoutingPolicy[id]
	// Both hashes are derived from the source bytes. Compare the constituent
	// policy fields, as well as all independent execution settings.
	p.ResolvedProfileContentSHA256, q.ResolvedProfileContentSHA256 = "", ""
	p.PolicySHA256, q.PolicySHA256 = "", ""
	if !reflect.DeepEqual(p, q) || !reflect.DeepEqual(before.RuntimePolicy[id], after.RuntimePolicy[id]) ||
		!reflect.DeepEqual(before.RuleOverlays[id], after.RuleOverlays[id]) || !reflect.DeepEqual(before.AppVpnScopes[id], after.AppVpnScopes[id]) {
		return nil
	}
	x, err := clash.Parse([]byte(a.Content))
	if err != nil {
		return nil
	}
	y, err := clash.Parse([]byte(b.Content))
	if err != nil {
		return nil
	}
	settings := func(cfg *clash.Config) map[string]any {
		m := map[string]any{}
		for k, v := range cfg.Raw {
			if k != "rules" && k != "proxies" && k != "proxy-groups" {
				m[k] = v
			}
		}
		return m
	}
	if !reflect.DeepEqual(settings(x), settings(y)) {
		return nil
	}
	objects := func(c *clash.Config) map[string]map[string]any {
		all := map[string]map[string]any{}
		for _, rows := range [][]map[string]any{c.Proxies, c.ProxyGroups} {
			for _, obj := range rows {
				name, ok := obj["name"].(string)
				if !ok || name == "" || all[name] != nil {
					return nil
				}
				all[name] = obj
			}
		}
		return all
	}
	left, right := objects(x), objects(y)
	if left == nil || right == nil {
		return nil
	}
	return &ordinarySubscriptionProof{x, y, left, right}
}
func (p *ordinarySubscriptionProof) matches(record *model.EnhancementGrantRecord) bool {
	if p == nil || record == nil || record.Scope.Kind != "rule" || record.Scope.Rule == nil || record.Scope.Rule.RuleSpace != "main" {
		return false
	}
	r, permissions := record.Scope.Rule, record.Permissions
	if permissions.WithinOriginalGroup == nil || permissions.Hedge == nil || permissions.ActiveProbe == nil || *permissions.ActiveProbe ||
		permissions.DirectToProxy == nil || permissions.ProxyToDirect == nil {
		return false
	}
	// The reviewed MATCH,DIRECT covers the members of one named backup.
	// Keep either mode only if the complete ordered group passes sameExit.
	direct := r.OriginalAdapter == "DIRECT"
	directMatch := direct && r.OriginalAdapterType == "direct" && r.OriginalGroup == nil &&
		strings.EqualFold(r.Kind, "MATCH") && !*permissions.WithinOriginalGroup
	if (!directMatch && *permissions.WithinOriginalGroup != *permissions.Hedge) ||
		(*permissions.WithinOriginalGroup && r.OriginalGroup == nil) {
		return false
	}
	if *permissions.DirectToProxy != direct || *permissions.ProxyToDirect == direct || direct && len(permissions.OtherGroups) != 1 || !direct && len(permissions.OtherGroups) != 0 {
		return false
	}
	visited := map[string]bool{}
	var sameExit func(string) bool
	sameExit = func(name string) bool {
		if name == "DIRECT" || name == "REJECT" || name == "REJECT-DROP" {
			return true
		}
		if done, visitedBefore := visited[name]; visitedBefore {
			return done
		}
		visited[name] = false
		a, b := p.oldObjects[name], p.nextObjects[name]
		if a == nil || !reflect.DeepEqual(a, b) {
			return false
		}
		for _, key := range []string{"use", "include-all", "include-all-proxies", "include-all-providers"} {
			if _, ok := a[key]; ok {
				return false
			}
		}
		if members, ok := a["proxies"]; ok {
			list, ok := members.([]any)
			if !ok {
				return false
			}
			for _, m := range list {
				s, ok := m.(string)
				if !ok || !sameExit(s) {
					return false
				}
			}
		}
		if dialer, ok := a["dialer-proxy"]; ok {
			s, ok := dialer.(string)
			if !ok || !sameExit(s) {
				return false
			}
		}
		visited[name] = true
		return true
	}
	kind := func(s string) string { return strings.ReplaceAll(strings.ToUpper(s), "-", "") }
	wanted := kind(r.Kind)
	if wanted != "MATCH" && wanted != "DOMAIN" && wanted != "DOMAINSUFFIX" && wanted != "RULESET" {
		return false
	}
	for _, g := range permissions.OtherGroups {
		if !sameExit(g.Name) {
			return false
		}
	}
	for i, old := range p.old.Rules {
		if i >= len(p.next.Rules) || !reflect.DeepEqual(old, p.next.Rules[i]) {
			return false
		}
		line, ok := old.(string)
		if !ok {
			return false
		}
		parts := strings.Split(line, ",")
		for j := range parts {
			parts[j] = strings.TrimSpace(parts[j])
		}
		if len(parts) < 2 {
			return false
		}
		t := kind(parts[0])
		value, exit := "", parts[1]
		switch t {
		case "MATCH":
			if len(parts) != 2 {
				return false
			}
		case "DOMAIN", "DOMAINSUFFIX", "DOMAINKEYWORD", "IPCIDR", "IPCIDR6", "GEOIP", "GEOSITE", "RULESET":
			if len(parts) < 3 {
				return false
			}
			value, exit = parts[1], parts[2]
		default:
			return false
		}
		if !sameExit(exit) {
			return false
		}
		if t == wanted && value == r.Value && exit == r.OriginalAdapter {
			// Ordinals include actual adapter output bindings. Never guess
			// across a provider/expansion or a repeated rule occurrence.
			return i == int(r.BindingOrdinal) && (t != "RULESET" || r.RuleProviderSemanticSHA256 != "")
		}
		if t == "MATCH" || t == "RULESET" || t == "GEOIP" || t == "GEOSITE" {
			return false
		}
	}
	return false
}
