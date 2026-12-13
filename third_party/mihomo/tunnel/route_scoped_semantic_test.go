package tunnel_test

import (
	"context"
	"errors"
	"strings"
	"testing"

	"github.com/metacubex/mihomo/adapter"
	"github.com/metacubex/mihomo/adapter/outbound"
	C "github.com/metacubex/mihomo/constant"
	RC "github.com/metacubex/mihomo/rules/common"
	. "github.com/metacubex/mihomo/tunnel"
)

// Optional inspection lets the same regression run against the retained
// pre-change Native: missing trusted semantics is a behavioral RED, not a
// compile error or a fabricated old fingerprint.
type scopedSemanticWitness interface{ CandidateSemanticSHA256() string }

type semanticBranchOptions struct {
	port, password, provider, selected, family string
	reversed, direct                           bool
}

func TestScopedSelectorPreferenceKeepsConsentAndSeparatesEvidence(t *testing.T) {
	scopedTestConfig(t)
	direct := adapter.NewProxy(outbound.NewDirect())
	a, b := nativeInspectionLeaf(t, "proxy-a", ""), nativeInspectionLeaf(t, "proxy-b", "")
	inner, via := nativeInspectionSelector(t, "inner", "proxy-a", direct, []C.Proxy{a, b})
	outer, rootProxy := nativeInspectionSelector(t, "root", "inner", direct, []C.Proxy{via, direct})
	UpdateProxies(map[string]C.Proxy{"root": rootProxy, "DIRECT": direct}, nil)
	UpdateRules([]C.Rule{RC.NewMatch("root")}, nil, nil)

	// Keep one physical candidate (DIRECT) constant while varying the
	// baseline. That branch must never import another baseline's measurements.
	type snapshot struct {
		graph  *RouteNativeInspection
		root   RouteNativeObject
		direct *RouteScopedExecution
	}
	read := func() snapshot {
		t.Helper()
		graph, rows := nativeBindingCapture(t)
		root := nativeInspectionNamed(t, rows, "root")
		member := nativeInspectionNamed(t, rows, "DIRECT")
		execution, _ := scopedTestPrepare(t, graph, root, member.ObjectID, C.TCP)
		return snapshot{graph, root, execution}
	}
	original := read()
	assertFresh := func(old snapshot, current snapshot) {
		t.Helper()
		if old.graph.Current() || old.direct.ReadObservationSource(context.Background()) == nil ||
			old.graph.Source() == current.graph.Source() {
			t.Fatal("a selector publication retained stale native execution")
		}
		if original.root.MemberSetSHA256 != current.root.MemberSetSHA256 ||
			original.root.SemanticSHA256 != current.root.SemanticSHA256 || original.graph.SemanticSHA256() != current.graph.SemanticSHA256() {
			t.Fatal("switching only a selector preference changed the authorized graph")
		}
		if old.direct.CandidateIdentity() != current.direct.CandidateIdentity() ||
			requireScopedSemantic(t, old.direct) == requireScopedSemantic(t, current.direct) {
			t.Fatal("baseline change reused stale evidence for a fixed alternative")
		}
	}
	if err := inner.Set("proxy-b"); err != nil {
		t.Fatal(err)
	}
	nested := read()
	assertFresh(original, nested)
	if nested.direct.Original() {
		t.Fatal("nested proxy selection changed the baseline to DIRECT")
	}
	facts := scopedTestFacts(nested.graph, nested.root)
	facts.ProxyToDirect = false
	restricted := &scopedTestPermit{facts: facts}
	restricted.live.Store(true)
	if _, err := PrepareRouteScopedExecution(context.Background(), restricted, nested.graph,
		RouteScopedExecutionRequest{RootObjectID: nested.root.ObjectID, RootMemberObjectID: nested.root.EffectiveMembers[1],
			Network: C.TCP, AddressFamily: "any"}); !errors.Is(err, C.ErrScopedExecutionRevoked) {
		t.Fatalf("selection bypassed proxy to direct permission: %v", err)
	}
	if err := outer.Set("DIRECT"); err != nil {
		t.Fatal(err)
	}
	moved := read()
	assertFresh(nested, moved)
	if !moved.direct.Original() || moved.root.RawSelected != "DIRECT" {
		t.Fatal("new selector preference did not become the actual baseline")
	}
	outer.ResetToDefault()
	inner.ResetToDefault()
	reset := read()
	assertFresh(moved, reset)
	if requireScopedSemantic(t, original.direct) != requireScopedSemantic(t, reset.direct) {
		t.Fatal("restoring the original settings lost the baseline measurement identity")
	}
}

func prepareSemanticBranch(t *testing.T, o semanticBranchOptions) (*RouteNativeInspection, *RouteScopedExecution) {
	t.Helper()
	if o.port == "" {
		o.port = "12345"
	}
	if o.password == "" {
		o.password = "private-test-credential"
	}
	if o.provider == "" {
		o.provider = "fixture-provider"
	}
	if o.selected == "" {
		o.selected = "proxy"
	}
	if o.family == "" {
		o.family = "any"
	}
	leaf, err := adapter.ParseProxy(map[string]any{"type": "socks5", "name": "proxy", "server": "127.0.0.1", "port": o.port,
		"username": "fixture-user", "password": o.password, "udp": true}, adapter.WithProviderName(o.provider))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = leaf.Close() })
	direct := adapter.NewProxy(outbound.NewDirect())
	members := []C.Proxy{leaf, direct}
	if o.reversed {
		members[0], members[1] = members[1], members[0]
	}
	_, rootProxy := nativeInspectionSelector(t, "root", o.selected, direct, members)
	UpdateProxies(map[string]C.Proxy{"root": rootProxy, "DIRECT": direct}, nil)
	UpdateRules([]C.Rule{RC.NewMatch("root")}, nil, nil)
	capture, rows := nativeBindingCapture(t)
	root := nativeInspectionNamed(t, rows, "root")
	name := "proxy"
	if o.direct {
		name = "DIRECT"
	}
	member := nativeInspectionNamed(t, rows, name)
	permit := &scopedTestPermit{facts: scopedTestFacts(capture, root)}
	permit.live.Store(true)
	execution, err := PrepareRouteScopedExecution(context.Background(), permit, capture, RouteScopedExecutionRequest{
		RootObjectID: root.ObjectID, RootMemberObjectID: member.ObjectID, Network: C.TCP, AddressFamily: o.family})
	if err != nil {
		t.Fatal(err)
	}
	return capture, execution
}

func requireScopedSemantic(t *testing.T, execution *RouteScopedExecution) string {
	t.Helper()
	witness, ok := any(execution).(scopedSemanticWitness)
	if !ok {
		t.Fatal("actual qualified Native branch has no trusted stable semantic witness")
	}
	value := witness.CandidateSemanticSHA256()
	if len(value) != 71 || !strings.HasPrefix(value, "sha256:") || strings.Trim(value[7:], "0123456789abcdef") != "" {
		t.Fatal("actual Native branch did not supply a canonical semantic digest")
	}
	return value
}

func TestScopedCandidateSemanticIdentityTracksActualNativeBranch(t *testing.T) {
	scopedTestConfig(t)
	t.Run("same_semantics_new_runtime", func(t *testing.T) {
		firstCapture, first := prepareSemanticBranch(t, semanticBranchOptions{})
		firstSemantic := requireScopedSemantic(t, first)
		secondCapture, second := prepareSemanticBranch(t, semanticBranchOptions{})
		if firstCapture.Current() || firstCapture.Source() == secondCapture.Source() || first.CandidateIdentity() == second.CandidateIdentity() ||
			firstSemantic != requireScopedSemantic(t, second) || first.ReadObservationSource(context.Background()) == nil {
			t.Fatal("fresh real objects did not preserve only semantics while retiring old execution/source")
		}
	})
	t.Run("direct_is_bound_to_original_root_not_a_global_name", func(t *testing.T) {
		_, first := prepareSemanticBranch(t, semanticBranchOptions{direct: true})
		semantic := requireScopedSemantic(t, first)
		_, same := prepareSemanticBranch(t, semanticBranchOptions{direct: true})
		_, changed := prepareSemanticBranch(t, semanticBranchOptions{direct: true, password: "changed-private-test-credential"})
		if semantic != requireScopedSemantic(t, same) || semantic == requireScopedSemantic(t, changed) {
			t.Fatal("DIRECT evidence lost its actual matched root/configuration boundary")
		}
	})
	for _, tc := range []struct {
		name    string
		options semanticBranchOptions
	}{
		{"endpoint", semanticBranchOptions{port: "12346"}},
		{"credential", semanticBranchOptions{password: "changed-private-test-credential"}},
		{"provider", semanticBranchOptions{provider: "other-fixture-provider"}},
		{"member_order", semanticBranchOptions{reversed: true}},
		{"actual_manual_selection", semanticBranchOptions{selected: "DIRECT"}},
		{"address_family", semanticBranchOptions{family: "ipv4"}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			_, before := prepareSemanticBranch(t, semanticBranchOptions{})
			semantic := requireScopedSemantic(t, before)
			_, after := prepareSemanticBranch(t, tc.options)
			if semantic == requireScopedSemantic(t, after) {
				t.Fatal("real branch/configuration change reused passive evidence identity")
			}
		})
	}
}
