//go:build foss && with_gvisor && cmfa && !no_tailscale

package dns

import "fmt"

// TailscaleRegistryTestSnapshot is an opaque observation of the actual DNS
// registry, not a fake resolver, restored entry, or routing capability. Registry
// IDs are minted by RegisterTailscaleDnsClient and identify its immutable entry.
type TailscaleRegistryTestSnapshot struct {
	id      uint64
	present bool
	client  dnsClient
}

func (s TailscaleRegistryTestSnapshot) Equal(other TailscaleRegistryTestSnapshot) bool {
	return s.id == other.id && s.present == other.present
}

func (s TailscaleRegistryTestSnapshot) String() string {
	return fmt.Sprintf("registration_id=%d present=%t client_type=%T", s.id, s.present, s.client)
}

// ReadTailscaleRegistryForTest does not create, replace, delete, query, or close
// any registration. The external test imports this actual package to avoid the
// dns -> config -> dns test import cycle.
func ReadTailscaleRegistryForTest(name string) TailscaleRegistryTestSnapshot {
	tailscaleResolverMu.RLock()
	entry, present := tailscaleResolvers[name]
	tailscaleResolverMu.RUnlock()
	return TailscaleRegistryTestSnapshot{id: entry.id, present: present, client: entry.client}
}

// NewNamedTailscaleResolverForTest exercises the same late name lookup used by
// the real configured tailscale:// DNS client. It never registers a substitute.
func NewNamedTailscaleResolverForTest(name string) *Resolver {
	return NewResolverFromClient(newTailscaleClient(name))
}
