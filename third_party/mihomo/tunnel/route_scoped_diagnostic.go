package tunnel

import (
	"context"
	"net/netip"
	"slices"

	C "github.com/metacubex/mihomo/constant"
)

// DialPreparedScopedDiagnostic is a transport port for the trusted separately
// admitted manual diagnostic. It uses the exact retained preparation and the
// original settled ordinary match. It neither matches a rule nor discovers an
// adapter by name, and publishes no passive/scoped learning outcome.
//
// A proxy's remotely resolved origin remains unknown when the original actual
// destination metadata contains only a domain. The caller cannot fill that gap
// with an asserted IP: fixed must equal the original settled native address.
func (m *RouteObservedTargetMatch) DialPreparedScopedDiagnostic(ctx context.Context, e *RouteScopedExecution, fixed netip.Addr) (C.Conn, error) {
	if ctx == nil || ctx.Err() != nil || m == nil || m.metadata == nil || !m.NativeCurrent() || e == nil || !e.NativeCurrent() ||
		e.root != m.root || e.facts.Source != m.resolution.AuthoritySource || e.request.Network != C.TCP ||
		!fixed.IsValid() || fixed != fixed.Unmap() || !fixed.IsGlobalUnicast() || fixed.IsPrivate() || fixed.IsLoopback() || fixed.IsLinkLocalUnicast() {
		return nil, C.ErrScopedExecutionRevoked
	}
	actual := m.SettledTCPAttempt()
	if actual == nil || !actual.NativeCurrent() || !actual.NativeChainCurrent() || actual.match != m {
		return nil, C.ErrScopedExecutionRevoked
	}
	f := actual.Facts()
	address, err := netip.ParseAddr(f.DestinationIP)
	if err != nil || address != fixed || f.DestinationIsFakeIP || f.DialOutcome != "failed" && f.DialOutcome != "returned_connection" {
		return nil, C.ErrScopedExecutionRevoked
	}
	original, baseline := actual.NativeChainMetadata(), e.baselineChain.Metadata()
	if !slices.Equal(original.AdapterChain, baseline.AdapterChain) || !slices.Equal(original.Generations, baseline.Generations) || !e.current(ctx) {
		return nil, C.ErrScopedExecutionRevoked
	}
	branch, err := e.candidate.resolve(ctx, false)
	if err != nil || branch.root != e.candidateRoot {
		return nil, C.ErrScopedExecutionRevoked
	}
	metadata := m.metadata.WithFixedDialAddress(fixed)
	dialBranch, entry := branch.branch, branch.root
	if len(branch.branch) > 1 && branch.root.Type() == C.Selector {
		dialBranch, entry = branch.branch[1:], branch.entry
	}
	actor := &routeScopedProxy{Proxy: e.root, execution: e, entry: entry, transport: branch.entry, branch: append([]C.Proxy(nil), dialBranch...),
		target: metadata.RouteTargetIdentity(), port: metadata.DstPort, network: C.TCP, resolution: m.resolution}
	metadata.RouteScopedExecution = actor
	if !actor.current(ctx, metadata) || !actual.NativeCurrent() || !actual.NativeChainCurrent() {
		return nil, C.ErrScopedExecutionRevoked
	}
	ctx = C.WithScopedExecutionGuard(ctx, actor)
	if !actor.touchRoot(ctx, metadata) {
		return nil, C.ErrScopedExecutionRevoked
	}
	// Enter the actual configured adapter with the usual scoped traversal guard,
	// but omit routeScopedProxy's business-flow/outcome wrapper intentionally.
	conn, err := entry.DialContext(ctx, metadata)
	if !actor.current(ctx, metadata) || !actual.NativeCurrent() || !actual.NativeChainCurrent() || ctx.Err() != nil {
		if conn != nil {
			_ = conn.Close()
		}
		return nil, C.ErrScopedExecutionRevoked
	}
	if conn != nil && entry != e.candidateRoot {
		conn.AppendToChains(e.candidateRoot)
	}
	return conn, err
}
