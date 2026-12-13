//go:build !(android && cmfa)

package dns

import (
	"slices"
	"testing"
	"time"
)

func TestSystemClientDropsRetiredNameserverOnUnderlayReset(t *testing.T) {
	c := newSystemClient()
	old := &systemResolverStoreTestClient{}
	c.dnsClients["retired-network"] = &systemDnsClient{dnsClient: old}
	c.lastFlush = time.Now()
	if clients, err := c.getDnsClients(); err != nil || !slices.Contains(clients, dnsClient(old)) {
		t.Fatal("fixture did not retain the original server", err)
	}
	c.ResetConnection()
	// The OS may have no usable DNS server. In either case a new lookup
	// must not reach a server retained from the previous network.
	if clients, _ := c.getDnsClients(); slices.Contains(clients, dnsClient(old)) {
		t.Fatal("query after underlay change can still reach the retired server")
	}
}
