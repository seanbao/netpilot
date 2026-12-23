package tunnel_test

import (
	"errors"
	"testing"

	"github.com/metacubex/mihomo/adapter"
	"github.com/metacubex/mihomo/adapter/outbound"
	C "github.com/metacubex/mihomo/constant"
	RC "github.com/metacubex/mihomo/rules/common"
	. "github.com/metacubex/mihomo/tunnel"
)

type scopedBackupRootPermit struct {
	*scopedTestPermit
	root RouteScopedNativeRootIdentity
}

func (p *scopedBackupRootPermit) AllowsRouteScopedCandidateRoot(r RouteScopedNativeRootIdentity) bool {
	return p.root == r
}

type scopedBackupOverridePermit struct {
	*scopedBackupRootPermit
	enabled bool
}

func (p *scopedBackupOverridePermit) AllowsRouteScopedBackupMembers(r RouteScopedNativeRootIdentity) bool {
	return p.enabled && p.root == r
}

func TestScopedExecutionBackupOverrideNeedsAdditionalLiveAuthority(t *testing.T) {
	scopedTestConfig(t)
	direct := adapter.NewProxy(outbound.NewDirect())
	a, b := nativeInspectionLeaf(t, "a", ""), nativeInspectionLeaf(t, "b", "")
	selector, backup := nativeInspectionSelector(t, "backup", "a", direct, []C.Proxy{a, b})
	UpdateProxies(map[string]C.Proxy{"backup": backup, "DIRECT": direct}, nil)
	UpdateRules([]C.Rule{RC.NewMatch("DIRECT")}, nil, nil)
	capture, rows := nativeBindingCapture(t)
	base, group := nativeInspectionNamed(t, rows, "DIRECT"), nativeInspectionNamed(t, rows, "backup")
	p := &scopedBackupRootPermit{
		scopedTestPermit: &scopedTestPermit{facts: scopedTestFacts(capture, base)},
		root: RouteScopedNativeRootIdentity{Name: group.Name, Kind: group.Kind, RuntimeIdentity: group.RuntimeIdentity,
			SemanticSHA256: group.SemanticSHA256, MemberSetSHA256: group.MemberSetSHA256},
	}
	p.facts.ScopeKind, p.facts.RuleSpace, p.facts.OriginalAdapter = "rule", "main", base.Name
	p.facts.RuleFingerprint, p.facts.WithinOriginalGroup = p.facts.RecordSHA256, false
	p.live.Store(true)
	q := RouteScopedExecutionRequest{RootObjectID: base.ObjectID, CandidateRootObjectID: group.ObjectID, Network: C.TCP, AddressFamily: "any"}
	current, err := PrepareRouteScopedExecution(t.Context(), p, capture, q)
	if err != nil || current.NativeChainMetadata().AdapterChain[0] != "a" {
		t.Fatal("original cross-group permission lost its normal choice", err)
	}
	q.RootMemberObjectID = nativeInspectionNamed(t, rows, "b").ObjectID
	if e, err := PrepareRouteScopedExecution(t.Context(), p, capture, q); e != nil || !errors.Is(err, C.ErrScopedExecutionRevoked) {
		t.Fatal("root-only permission admitted an explicit candidate override", err)
	}
	grant := &scopedBackupOverridePermit{scopedBackupRootPermit: p, enabled: true}
	override, err := PrepareRouteScopedExecution(t.Context(), grant, capture, q)
	if err != nil || override.NativeChainMetadata().AdapterChain[0] != "b" || selector.Now() != "a" {
		t.Fatal("qualified candidate did not preserve the selected group member", err)
	}
	grant.enabled = false
	if ScopedExecutionTestCurrent(override, t.Context()) || !ScopedExecutionTestCurrent(current, t.Context()) {
		t.Fatal("withdrawing sibling permission must invalidate only its explicit override")
	}
}
