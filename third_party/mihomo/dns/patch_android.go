//go:build android && cmfa

package dns

import (
	"github.com/metacubex/mihomo/component/resolver"
)

var systemResolver systemResolverStore

func FlushCacheWithDefaultResolver() {
	resolver.ClearCache()
	resolver.ResetConnection()
}

func UpdateSystemDNS(addr []string) {
	if len(addr) == 0 {
		systemResolver.replace(nil)
		return
	}

	ns := make([]NameServer, 0, len(addr))
	for _, d := range addr {
		ns = append(ns, NameServer{Addr: d})
	}

	systemResolver.replace(transform(ns, nil))
}

func (c *systemClient) getDnsClients() ([]dnsClient, error) {
	return systemResolver.snapshot(), nil
}

func (c *systemClient) ResetConnection() {
	systemResolver.resetConnections()
}
