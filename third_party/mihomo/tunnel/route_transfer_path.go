package tunnel

import (
	"context"
	"slices"

	C "github.com/metacubex/mihomo/constant"
)

// Read the normal Unwrap result without touching provider health or sending
// probes. The actual adapter traversal is checked separately at DialContext.
func RouteTransferPathChain(name string, m *C.Metadata) (chain []string, ok bool) {
	defer func() {
		if recover() != nil {
			chain, ok = nil, false
		}
	}()
	configMux.RLock()
	p := proxies[name]
	configMux.RUnlock()
	for p != nil && len(chain) < 8 {
		if slices.Contains(chain, p.Name()) {
			return nil, false
		}
		chain = append(chain, p.Name())
		next := p.Unwrap(m, false)
		if next == nil {
			slices.Reverse(chain)
			return chain, true
		}
		p = next
	}
	return nil, false
}

func transferPathAllows(m *C.Metadata) (allowed bool) {
	defer func() {
		if recover() != nil {
			allowed = false
		}
	}()
	return m == nil || m.RouteTransferPathAdmission == nil || m.RouteTransferPathAdmission.Allows(m)
}

func refreshRetiredTransferRoute(ctx context.Context, m *C.Metadata, selected C.Proxy) (C.Proxy, error) {
	if transferPathAllows(m) {
		return selected, nil
	}
	return refreshRouteSelection(ctx, m, selected)
}
