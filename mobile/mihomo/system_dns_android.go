//go:build android && cmfa

package mihomo

import mdns "github.com/metacubex/mihomo/dns"

func applySystemDNS(addresses []string) error {
	mdns.UpdateSystemDNS(addresses)
	mdns.FlushCacheWithDefaultResolver()
	return nil
}
