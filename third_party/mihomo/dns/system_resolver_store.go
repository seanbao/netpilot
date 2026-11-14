package dns

import (
	"sync"

	"github.com/metacubex/mihomo/component/resolver"
)

func FlushCacheWithDefaultResolver() {
	resolver.ClearCacheSync()
	resolver.ResetConnection()
}

// systemResolverStore publishes immutable snapshots of Android's current
// underlying-network DNS clients. The upstream CMFA hook used a package-level
// slice directly, which allowed ConnectivityManager callbacks to replace its
// multiword header while resolver goroutines were reading it.
type systemResolverStore struct {
	mu      sync.RWMutex
	clients []dnsClient
}

func (s *systemResolverStore) replace(clients []dnsClient) {
	snapshot := append([]dnsClient(nil), clients...)
	s.mu.Lock()
	s.clients = snapshot
	s.mu.Unlock()
}

func (s *systemResolverStore) snapshot() []dnsClient {
	s.mu.RLock()
	defer s.mu.RUnlock()
	return append([]dnsClient(nil), s.clients...)
}

func (s *systemResolverStore) resetConnections() {
	for _, client := range s.snapshot() {
		client.ResetConnection()
	}
}
