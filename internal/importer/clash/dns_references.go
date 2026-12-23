package clash

import (
	"net/url"
	"strings"
)

const dnsOutboundReference = "dns-outbound-reference"

// A DNS fragment can name a proxy, a group or an interface on the eventual
// VPN host. Never resolve it on the importing machine. Only report the fact
// that it needs checking, without echoing a potentially private resolver URL,
// policy domain, interface, token or outbound label.
func (cfg *Config) hasExternalDNSReference() bool {
	dns, _ := cfg.Raw["dns"].(map[string]any)
	if len(dns) == 0 {
		return false
	}
	iface, _ := cfg.Raw["interface-name"].(string)
	var outbounds map[string]outboundKind
	check := func(raw any) bool {
		server, _ := raw.(string)
		_, fragment, ok := strings.Cut(server, "#")
		if !ok || fragment == "" {
			return false
		}
		// Matches config.parseNameServer. URL fragments are decoded before
		// splitting. The last bare element wins, even when it is empty.
		decoded, err := url.PathUnescape(fragment)
		if err != nil {
			return false
		}
		var name string
		for part := range strings.SplitSeq(decoded, "&") {
			if !strings.Contains(part, "=") {
				name = part
			}
		}
		if name == "" || name == "RULES" || name == "GLOBAL" || name == iface {
			return false
		}
		if outbounds == nil {
			outbounds = cfg.declaredOutbounds()
		}
		return outbounds[name] == 0
	}
	servers := func(value any) bool {
		if check(value) {
			return true
		}
		for _, v := range anySlice(value) {
			if check(v) {
				return true
			}
		}
		return false
	}
	for _, k := range []string{"nameserver", "fallback", "default-nameserver", "direct-nameserver", "proxy-server-nameserver"} {
		if servers(dns[k]) {
			return true
		}
	}
	for _, k := range []string{"nameserver-policy", "proxy-server-nameserver-policy"} {
		policy, _ := dns[k].(map[string]any)
		for _, v := range policy {
			if servers(v) {
				return true
			}
		}
	}
	return false
}
