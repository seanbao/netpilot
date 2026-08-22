package clash

import (
	"crypto/sha256"
	"fmt"
	"strings"
)

const LocalDirectDefaultNotice = "NetPilot local direct default"

// Rule mode with no rules already falls through to DIRECT in Mihomo. Name that
// choice so it can be explicitly reviewed. Imported bytes and Raw stay intact.
func (cfg *Config) prepareLocalDirectDefault() {
	if raw, present := cfg.Raw["mode"]; present {
		mode, ok := raw.(string)
		if !ok || strings.ToLower(mode) != "rule" {
			return
		}
	}
	for _, key := range []string{"rules", "sub-rules", "rule-providers", "script"} {
		if value := cfg.Raw[key]; value != nil {
			switch v := value.(type) {
			case []any:
				if key != "rules" || len(v) != 0 {
					return
				}
			case map[string]any:
				if key == "rules" || len(v) != 0 {
					return
				}
			default:
				return
			}
		}
	}
	if len(cfg.ProxyGroups) == 0 {
		if len(cfg.Proxies) == 0 || len(cfg.Proxies) > 4096 {
			return
		}
		if _, defined := cfg.Raw["proxy-groups"]; defined {
			rows, ok := cfg.Raw["proxy-groups"].([]any)
			if !ok || len(rows) != 0 {
				return
			}
		}
		used := map[string]bool{}
		for _, node := range cfg.Proxies {
			name, ok := node["name"].(string)
			if !ok || name == "" || strings.TrimSpace(name) != name || used[name] {
				return
			}
			used[name] = true
		}
		groups := make([]map[string]any, 0, len(cfg.Proxies))
		for _, node := range cfg.Proxies {
			name := node["name"].(string)
			group := "NetPilot · " + name
			if len(group) > 240 || used[group] || strings.ContainsAny(group, ",\r\n") {
				group = fmt.Sprintf("NetPilot-%x", sha256.Sum256([]byte(name)))
			}
			if used[group] {
				return
			}
			used[group] = true
			groups = append(groups, map[string]any{"name": group, "type": "select", "proxies": []any{name}})
		}
		cfg.ProxyGroups = groups
	}
	cfg.Rules = []any{"MATCH,DIRECT"}
	cfg.LocalDirectDefault = true
}
