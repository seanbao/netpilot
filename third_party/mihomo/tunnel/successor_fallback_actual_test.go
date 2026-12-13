package tunnel_test

import (
	"context"
	"testing"

	"github.com/metacubex/mihomo/adapter"
	"github.com/metacubex/mihomo/adapter/outbound"
	C "github.com/metacubex/mihomo/constant"
	RC "github.com/metacubex/mihomo/rules/common"
	. "github.com/metacubex/mihomo/tunnel"
)

type successorTrialSocketPermit struct {
	scopedTrialDiagnosticPermitSpy
	fallback string
}

func (p *successorTrialSocketPermit) FallbackIdentity() string { return p.fallback }

func TestScopedSuccessorTrialKeepsMeasuredAndRankedActorsDistinct(t *testing.T) {
	for _, mode := range []string{"measured", "exhausted", "revoked after prepare", "mismatched baseline", "unbound route", "mismatched candidate"} {
		t.Run(mode, func(t *testing.T) {
			scopedTestConfig(t)
			a, ah, _ := scopedTestSocksPeer(t, nil)
			b, bh, _ := scopedTestSocksPeer(t, nil)
			c, ch, _ := scopedTestSocksPeer(t, nil)
			base, challenger, winner := scopedTestSocketLeaf(t, "historical", a), scopedTestSocketLeaf(t, "challenger", b), scopedTestSocketLeaf(t, "ordinary", c)
			direct := adapter.NewProxy(outbound.NewDirect())
			_, group := nativeInspectionSelector(t, "root", "historical", direct, []C.Proxy{base, challenger, winner})
			UpdateProxies(map[string]C.Proxy{"root": group, "historical": base, "challenger": challenger, "ordinary": winner, "DIRECT": direct}, nil)
			UpdateRules([]C.Rule{RC.NewMatch("root")}, nil, nil)
			capture, objects := nativeBindingCapture(t)
			root := nativeInspectionNamed(t, objects, "root")
			approved := &scopedTestPermit{facts: scopedTestFacts(capture, root)}
			approved.live.Store(true)
			prepare := func(name string) (*RouteScopedExecution, string) {
				m := nativeInspectionNamed(t, objects, name)
				e, err := PrepareRouteScopedExecution(context.Background(), approved, capture, RouteScopedExecutionRequest{RootObjectID: root.ObjectID, RootMemberObjectID: m.ObjectID, Network: C.TCP, AddressFamily: "any"})
				if err != nil {
					t.Fatal(err)
				}
				return e, root.RuntimeIdentity + "/" + m.RuntimeIdentity
			}
			baseline, baselineID := prepare("historical")
			candidate, candidateID := prepare("challenger")
			ordinary, ordinaryID := prepare("ordinary")
			permit := &successorTrialSocketPermit{scopedTrialDiagnosticPermitSpy: scopedTrialDiagnosticPermitSpy{baseline: baselineID, candidate: candidateID, timeout: 1000, live: true, execution: approved}, fallback: ordinaryID}
			if mode == "mismatched baseline" {
				permit.baseline = ordinaryID
			}
			if mode == "mismatched candidate" {
				permit.candidate = ordinaryID
			}
			if mode == "unbound route" {
				permit.fallback = candidateID
			}
			if mode == "exhausted" {
				permit.mode = "reserve_false"
			}
			prepared := false
			SetRouteResolutionSelector(func(r RouteResolution) RouteResolutionSelection {
				normal := ordinary.Select(r)
				chosen := PrepareRouteScopedTCPSuccessorTrial(context.Background(), normal, baseline.Select(r), candidate.Select(r), permit)
				prepared = chosen != nil
				if !prepared {
					chosen = normal
				}
				return RouteResolutionSelection{ScopedExecution: chosen}
			})
			defer SetRouteResolutionSelector(nil)
			metadata := scopedTestMetadata(C.TCP)
			selected, err := ScopedExecutionTestResolve(metadata)
			if err != nil {
				t.Fatal(err)
			}
			if mode == "revoked after prepare" {
				permit.live = false
			}
			conn, err := ScopedExecutionTestTCP(context.Background(), selected, metadata)
			if err != nil || conn == nil {
				t.Fatalf("ordinary authorized socket missing: %v", err)
			}
			_ = conn.Close()
			validBefore := mode == "measured" || mode == "exhausted" || mode == "revoked after prepare"
			if prepared != validBefore {
				t.Errorf("prepared %v, want %v", prepared, validBefore)
			}
			allowed := mode == "measured"
			if ah.Load() != 0 || (bh.Load() == 1) != allowed || (ch.Load() == 1) == allowed || bh.Load()+ch.Load() != 1 {
				t.Errorf("unexpected sockets baseline=%d challenger=%d ordinary=%d", ah.Load(), bh.Load(), ch.Load())
			}
		})
	}
}
