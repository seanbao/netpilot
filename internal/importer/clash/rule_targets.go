package clash

import (
	"errors"
	"fmt"
	"sort"
	"strings"

	"github.com/metacubex/mihomo/common/structure"
)

// RuleTargetError describes a location in the user's rule tables. Neither
// the rule text nor the adapter/sub-rule name is safe to put in diagnostics.
type RuleTargetError struct {
	Location string
}

func (e *RuleTargetError) Error() string {
	return e.Location + " requires an existing outbound or sub-rule"
}

func (e *RuleTargetError) FieldLocation() string { return e.Location }

type outboundKind uint8

const (
	proxyOutbound outboundKind = iota + 1
	groupOutbound
)

var outboundNameDecoder = structure.NewDecoder(structure.Option{
	TagName: "proxy", WeaklyTypedInput: true, KeyReplacer: structure.DefaultKeyReplacer,
})

// OutboundName reads a source name with Mihomo's weak scalar and key conversion.
func OutboundName(entry map[string]any) string {
	if name, ok := entry["name"].(string); ok {
		return name
	}
	var fields struct {
		Name string `proxy:"name"`
	}
	if outboundNameDecoder.Decode(entry, &fields) != nil {
		return ""
	}
	return fields.Name
}

func (cfg *Config) declaredOutbounds() map[string]outboundKind {
	outbounds := map[string]outboundKind{
		"DIRECT": proxyOutbound, "REJECT": proxyOutbound, "REJECT-DROP": proxyOutbound,
		"COMPATIBLE": proxyOutbound, "PASS": proxyOutbound, "PASS-RULE": proxyOutbound,
	}
	for _, proxy := range cfg.Proxies {
		if name := OutboundName(proxy); name != "" {
			outbounds[name] = proxyOutbound
		}
	}
	for _, group := range cfg.ProxyGroups {
		if name := OutboundName(group); name != "" {
			outbounds[name] = groupOutbound
		}
	}
	return outbounds
}

// ValidateRuleTargets checks the static namespaces used by Mihomo's
// config.parseRules, without constructing adapters or loading providers.
func (cfg *Config) ValidateRuleTargets() error {
	outbounds := cfg.declaredOutbounds()
	// Mihomo creates the implicit GLOBAL selector after explicit groups.
	outbounds["GLOBAL"] = groupOutbound
	check := func(raw string) bool {
		rule := parseSourceRule(raw)
		if rule.Policy == "" {
			return false
		}
		if strings.EqualFold(rule.Kind, "SUB-RULE") {
			_, exists := cfg.subRules[rule.Policy]
			return exists
		}
		return outbounds[rule.Policy] != 0
	}
	if value := cfg.Raw["rules"]; value != nil {
		if _, ok := value.([]any); !ok {
			return errors.New("rules must be a list")
		}
	}
	for i, value := range cfg.Rules {
		raw, ok := value.(string)
		if !ok || !check(raw) {
			return &RuleTargetError{Location: fmt.Sprintf("rules[%d]", i)}
		}
	}
	if cfg.Raw["sub-rules"] != nil && cfg.subRules == nil {
		return errors.New("sub-rules must be a mapping of rule lists")
	}
	// Report table positions in document order without exposing their names.
	names := make([]string, 0, len(cfg.subRules))
	for name := range cfg.subRules {
		names = append(names, name)
	}
	sort.Slice(names, func(i, j int) bool {
		a, b := cfg.subRules[names[i]], cfg.subRules[names[j]]
		if a.Line != b.Line {
			return a.Line < b.Line
		}
		return a.Column < b.Column
	})
	for i, name := range names {
		node := cfg.subRules[name]
		var rules []string
		if name == "" || node.Decode(&rules) != nil {
			return errors.New("sub-rules must contain named lists of rules")
		}
		for j, raw := range rules {
			if !check(raw) {
				return &RuleTargetError{Location: fmt.Sprintf("sub-rules[%d].rules[%d]", i, j)}
			}
		}
	}
	return nil
}
