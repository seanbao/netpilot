package outboundgroup

import (
	"context"

	C "github.com/metacubex/mihomo/constant"
)

// A private DNS/provider TLS dial may ask for one other member before
// sending HTTP. The group keeps control of selection. No pin is cleared,
// health test started or preference persisted by this offer.
type httpsRetryKey struct{}
type httpsRetry struct {
	owner           *Fallback
	primary, backup C.Proxy
}

func (f *Fallback) httpsPair() (httpsRetry, bool) {
	if f.selected.Load() != "" {
		return httpsRetry{}, false
	}
	members := f.GetProxies(false)
	var first, next C.Proxy
	for _, p := range members {
		if !p.AliveForTestUrl(f.testUrl) {
			continue
		}
		if first == nil {
			first = p
		} else if p.Name() != first.Name() {
			next = p
			break
		}
	}
	// nativeSelectFirstAlive still uses the first member if the check URL
	// failed for the entire group. That URL need not be the encrypted DNS
	// or bootstrap endpoint. Keep the same first member and allow just the
	// next configured member if the real handshake also times out.
	allChecksFailed := first == nil
	if allChecksFailed && len(members) >= 2 {
		first, next = members[0], members[1]
	}
	if first == nil || next == nil || first.Name() == next.Name() {
		return httpsRetry{}, false
	}
	for _, p := range [...]C.Proxy{first, next} {
		// A rule action, nested group or L3 adapter may change the route
		// or how the upstream name is resolved. Leave it to native policy.
		if p.Type() < C.Shadowsocks || p.Type() > C.GostRelay ||
			p.IsL3Protocol(&C.Metadata{Type: C.INNER, NetWork: C.TCP}) {
			return httpsRetry{}, false
		}
	}
	return httpsRetry{owner: f, primary: first, backup: next}, allChecksFailed
}

// PrepareHTTPSRetry is available only on automatic fallback groups. It
// captures the ordered pair for a single handshake, never for a DNS answer.
func (f *Fallback) PrepareHTTPSRetry() (bind func(context.Context) context.Context, allChecksFailed bool) {
	pair, allChecksFailed := f.httpsPair()
	if pair.owner == nil {
		return nil, false
	}
	return func(ctx context.Context) context.Context { return context.WithValue(ctx, httpsRetryKey{}, pair) }, allChecksFailed
}

// A retry must not clear a new pin, change the native selection or walk a
// different candidate graph. It uses only the exact original pair.
func (f *Fallback) dialMember(ctx context.Context, m *C.Metadata) (C.Proxy, error) {
	if m != nil && m.Type == C.INNER && m.NetWork == C.TCP {
		if retry, ok := ctx.Value(httpsRetryKey{}).(httpsRetry); ok && retry.owner == f {
			if err := ctx.Err(); err != nil {
				return nil, err
			}
			if pair, _ := f.httpsPair(); pair != retry {
				return nil, C.ErrScopedExecutionRevoked
			}
			return retry.backup, nil
		}
	}
	return f.findAliveProxy(true), nil
}
