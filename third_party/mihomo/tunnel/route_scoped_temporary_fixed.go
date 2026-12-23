package tunnel

import (
	"net/netip"

	C "github.com/metacubex/mihomo/constant"
)

// This optional address comes from an installed temporary lease with a genuine
// completed manual comparison. It describes the adapter destination, never a
// proxy's remotely resolved origin.
type RouteScopedFixedDestinationPermit interface {
	FixedRouteScopedDestinationIP() netip.Addr
}

func routeScopedFixedDestination(p *routeScopedProxy) netip.Addr {
	if p == nil || p.execution == nil {
		return netip.Addr{}
	}
	if p.background != nil {
		return p.background.ip
	}
	fixed, ok := p.execution.permit.(RouteScopedFixedDestinationPermit)
	if !ok {
		return netip.Addr{}
	}
	return fixed.FixedRouteScopedDestinationIP().Unmap()
}

func routeScopedFixedDialMetadata(p *routeScopedProxy, m *C.Metadata) (*C.Metadata, error) {
	fixed := routeScopedFixedDestination(p)
	if p != nil && p.execution != nil {
		if actual, ok := p.execution.permit.(RouteScopedActualDestinationPermit); ok && actual.RequiresRouteScopedActualDestinationIP() {
			if m == nil || !m.DstIP.IsValid() || m.RouteTargetIdentity().DestinationIsFakeIP {
				return nil, C.ErrScopedExecutionRevoked
			}
			fixed = m.DstIP.Unmap()
		}
	}
	if !fixed.IsValid() {
		return m, nil
	}
	if m == nil || m.DstIP.Unmap() != fixed || !fixed.IsGlobalUnicast() || fixed.IsPrivate() || fixed.IsLoopback() || fixed.IsLinkLocalUnicast() {
		return nil, C.ErrScopedExecutionRevoked
	}
	// Pure freezes the original host provenance while the proxy receives the
	// proved concrete destination. UID/inbound/subrule stay on the original copy.
	copy := m.Clone()
	copy.DNSMode = C.DNSHosts
	return copy.Pure(), nil
}
