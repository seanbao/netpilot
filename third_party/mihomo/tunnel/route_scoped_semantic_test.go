package tunnel_test

import (
	"context"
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
