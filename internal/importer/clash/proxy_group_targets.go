package clash

import (
	"fmt"
	"strings"

	"github.com/metacubex/mihomo/common/structure"
)

type ProxyGroupConfigError struct {
	location string
	reason   string
}

func (e *ProxyGroupConfigError) Error() string {
	return e.location + " " + e.reason
}

func (e *ProxyGroupConfigError) FieldLocation() string { return e.location }

type proxyGroupMembers struct {
	Proxies             []string `group:"proxies,omitempty"`
	Use                 []string `group:"use,omitempty"`
	EmptyFallback       string   `group:"empty-fallback,omitempty"`
	IncludeAll          bool     `group:"include-all,omitempty"`
	IncludeAllProviders bool     `group:"include-all-providers,omitempty"`
	IncludeAllProxies   bool     `group:"include-all-proxies,omitempty"`
}

// SelectorGroupMembers indexes exact source names. A nil member list leaves
// membership to the engine, for example when a provider supplies the proxies.
func (cfg *Config) SelectorGroupMembers() map[string][]string {
	groups := make(map[string][]string)
	decoder := structure.NewDecoder(structure.Option{TagName: "group", WeaklyTypedInput: true})
	for _, group := range cfg.ProxyGroups {
		groupType, _ := group["type"].(string)
		if !strings.EqualFold(groupType, "select") || group["name"] == nil {
			continue
		}
		var options proxyGroupMembers
		if err := decoder.Decode(group, &options); err != nil {
			continue
		}
		name := fmt.Sprint(group["name"])
		if len(options.Use) != 0 || options.IncludeAll || options.IncludeAllProviders || options.IncludeAllProxies {
			groups[name] = nil
		} else {
			groups[name] = options.Proxies
		}
	}
	return groups
}

// ValidateProxyGroupTargets checks explicit group members using the same
// weak decoding and include-all-providers precedence as Mihomo. Provider
// contents and health remain runtime concerns.
func (cfg *Config) ValidateProxyGroupTargets() error {
	raw := cfg.Raw["proxy-groups"]
	if raw == nil {
		return nil
	}
	groups, ok := raw.([]any)
	if !ok {
		return &ProxyGroupConfigError{"proxy-groups", "must be a list of proxy groups"}
	}
	if len(groups) == 0 {
		return nil
	}
	outbounds := cfg.declaredOutbounds()
	providers, _ := cfg.Raw["proxy-providers"].(map[string]any)
	decoder := structure.NewDecoder(structure.Option{TagName: "group", WeaklyTypedInput: true})
	for i, rawGroup := range groups {
		group, ok := rawGroup.(map[string]any)
		location := fmt.Sprintf("proxy-groups[%d]", i)
		if !ok {
			return &ProxyGroupConfigError{location, "must be a mapping"}
		}
		var options proxyGroupMembers
		if err := decoder.Decode(group, &options); err != nil {
			return &ProxyGroupConfigError{location, "has invalid proxy group options"}
		}
		for member, name := range options.Proxies {
			if outbounds[name] == 0 {
				return &ProxyGroupConfigError{
					fmt.Sprintf("%s.proxies[%d]", location, member), "requires an existing outbound",
				}
			}
		}
		if !options.IncludeAll && !options.IncludeAllProviders {
			for member, name := range options.Use {
				if _, ok := providers[name].(map[string]any); !ok {
					return &ProxyGroupConfigError{
						fmt.Sprintf("%s.use[%d]", location, member), "requires an existing proxy provider",
					}
				}
			}
		}
		if options.EmptyFallback != "" && outbounds[options.EmptyFallback] != proxyOutbound {
			return &ProxyGroupConfigError{location + ".empty-fallback", "requires an existing non-group outbound"}
		}
	}
	return nil
}
