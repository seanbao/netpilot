package tunnel

import (
	"context"
	"net/netip"
	"testing"
	"time"

	"github.com/metacubex/mihomo/common/ruleauthority"
	C "github.com/metacubex/mihomo/constant"
)

// Reaches only the first permission gate. No fake approval or socket.
type tcpGuardRefusal struct {
	facts RouteScopedPermitFacts
	seen  context.Context
	calls int
}

func (p *tcpGuardRefusal) Current() bool                 { p.calls++; return false }
func (p *tcpGuardRefusal) Facts() RouteScopedPermitFacts { return p.facts }
func (p *tcpGuardRefusal) CurrentWithContextFor(ctx context.Context, original RouteScopedExecutionPermit) (bool, string) {
	p.calls++
	if original == p {
		p.seen = ctx
	}
	return false, "scoped_current_native_revoked"
}

func TestTransportGuardOnlyAfterTCPAssignment(t *testing.T) {
	for _, mode := range []string{"apply", "ordinary", "telemetry", "allocation", "relay", "udp", "early", "cancelled", "other"} {
		t.Run(mode, func(t *testing.T) {
			want := mode == "allocation" || mode == "relay" || mode == "early"
			network := C.TCP
			if mode == "udp" {
				network = C.UDP
			}
			facts := RouteScopedPermitFacts{Source: ruleauthority.Read().Source(), ValidUntilUnixMS: time.Now().Add(time.Minute).UnixMilli()}
			permit := &tcpGuardRefusal{facts: facts}
			m := &C.Metadata{Host: "unit.invalid", DstIP: netip.MustParseAddr("198.51.100.10"), DstPort: 443, NetWork: network}
			p := &routeScopedProxy{execution: &RouteScopedExecution{facts: facts, permit: permit}, target: m.RouteTargetIdentity(), port: 443, network: network}
			p.leafInvoked.Store(true)
			m.RouteScopedExecution = p
			m.RouteAuthorityEpoch, m.RouteAuthorityRuleRevision, m.RouteAuthorityProxyRevision = facts.Source.NativeEpoch, facts.Source.RuleRevision, facts.Source.ProxyRevision
			if mode == "other" {
				m.RouteScopedExecution = nil
			}
			limit := time.Second
			if mode == "early" {
				limit = 10 * time.Millisecond
			}
			ctx, cancel := context.WithTimeout(t.Context(), limit)
			defer cancel()
			if mode == "cancelled" {
				cancel()
			}
			valid := false
			start := time.Now()
			switch mode {
			case "apply":
				valid = p.checkCurrent(ctx, m, nil, nil, true, nil)
			case "ordinary":
				valid = p.current(context.Background(), m)
			case "telemetry":
				valid = p.currentWithSourceBudget(ctx, m, nil, nil, true)
			case "relay":
				valid = admitRouteScopedPreRelay(ctx, m, p, false) == nil
			default:
				valid = p.allocationCurrent(ctx, m)
			}
			if valid {
				t.Fatal("negative permit accepted")
			}
			if mode == "cancelled" {
				if permit.calls != 0 {
					t.Fatal("cancelled before admission")
				}
				return
			}
			if permit.calls != 1 {
				t.Fatal("unexpected validation count", permit.calls)
			}
			g, actual := permit.seen.(interface{ RouteScopedTCPGuardStart() time.Time })
			if actual != want {
				t.Fatal("unexpected transport check", actual)
			}
			if !actual {
				return
			}
			until, ok := permit.seen.Deadline()
			owner, _ := ctx.Deadline()
			if !ok || until.After(owner) || g.RouteScopedTCPGuardStart().Before(start) || until.Sub(g.RouteScopedTCPGuardStart()) > C.DefaultTCPTimeout {
				t.Fatal("validation escaped owner deadline")
			}
			if until != owner {
				t.Fatal("changed original setup deadline")
			}
			if ctx.Err() != nil {
				t.Fatal("released caller's context")
			}
		})
	}
}
