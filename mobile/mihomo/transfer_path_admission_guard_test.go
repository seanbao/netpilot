package mihomo

import (
	"context"
	"errors"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/metacubex/mihomo/adapter"
	"github.com/metacubex/mihomo/common/ruleauthority"
	C "github.com/metacubex/mihomo/constant"
	"github.com/metacubex/mihomo/tunnel"
	"github.com/seanbao/netpilot/internal/routing"
)

type concreteTransferGuardFixture struct {
	admission *nativeTransferPathAdmission
	metadata  *C.Metadata
	installed *installedRoutePlanSnapshotState
}

func newConcreteTransferGuardFixture(t *testing.T) concreteTransferGuardFixture {
	t.Helper()
	native := newEnhancementGrantNativeFixture(t)
	owner := currentRouteAuthorityOwner.Load()
	source := ruleauthority.Read().Source()
	row := native.catalog.Catalog.Rules[2]
	now := time.Now()
	until := now.Add(time.Minute).UnixMilli()
	resolution := tunnel.RouteResolution{SchemaVersion: 1, AuthoritySource: source, RuleSpace: row.RuleSpace,
		RuleIndex: row.RuleIndex, RuleIndexKnown: true, RuleFingerprint: row.RuleFingerprint,
		Kind: tunnel.RouteResolutionKind(row.ResolutionKind), Mode: "rule", OriginalAdapter: row.ActualAdapter,
		MatchedAdapterDisposition: "route", Host: "guard.example", HostSource: "explicit", HostConfidence: "observed", DestinationPort: 443, Network: "tcp"}
	target, err := routeResolutionTarget(resolution, now.UnixMilli())
	if err != nil {
		t.Fatal(err)
	}
	index := row.RuleIndex
	binding := routing.RouteObservedBinding{CatalogIdentitySHA256: native.catalog.Catalog.IdentitySHA256,
		RuleSpace: row.RuleSpace, RuleIndex: &index, RuleFingerprint: row.RuleFingerprint,
		OriginalPath: *row.OriginalPath, ScopeIdentitySHA256: "sha256:" + strings.Repeat("a", 64), ScopeEpoch: 1, TargetIdentity: target.Identity, TargetEpoch: 1}
	key, err := catalogExecutionHotKey(row.RuleSpace, index, row.RuleFingerprint, row.ActualAdapter, target.Identity)
	if err != nil {
		t.Fatal(err)
	}
	bindingSHA, err := routing.RouteObservedBindingSHA256(binding)
	if err != nil {
		t.Fatal(err)
	}
	guard := routing.RouteTransferPathGuard{SchemaVersion: 1, CohortIdentitySHA256: "sha256:" + strings.Repeat("b", 64),
		BindingIdentitySHA256: bindingSHA, CreatedAtUnixMS: now.Add(-time.Second).UnixMilli(), ValidUntilUnixMS: until,
		Paths: []routing.RouteTransferPathChain{
			{Path: binding.OriginalPath, AdapterChain: []string{"local-proxy", "Inner", "Review"}},
			{Path: routing.BoundPathRef{Type: routing.PathTypeDirect}, AdapterChain: []string{"DIRECT"}},
		}}
	guard.IdentitySHA256 = routing.RouteTransferPathGuardSHA256(guard)
	registered, err := owner.transferTrials.registerGuard(guard, now)
	if err != nil || registered == nil {
		t.Fatal("native restriction registry refused fixture", err)
	}
	// Owner, source, rules and nested groups above are actual compile/parse/read
	// outputs. Only this retained hot slot is a model fixture, not an issued Core
	// plan, installed grant, consent, or enabled automatic-routing execution.
	hot := routing.RouteCatalogTargetPlan{Binding: binding, Plan: routing.RoutePlan{ValidUntilUnixMS: until}, PlanIdentitySHA256: "sha256:" + strings.Repeat("c", 64)}
	installed := &installedRoutePlanSnapshotState{ownerEpoch: owner.OwnerEpoch,
		catalog:  &installedRouteCatalogExecution{source: source, hot: map[string]routing.RouteCatalogTargetPlan{key: hot}},
		snapshot: routing.RoutePlanSnapshot{Generation: 1, CatalogExecution: &routing.RouteCatalogExecution{EnforcementMode: routing.RouteEnforcementEnforce, ValidUntilUnixMS: until}}}
	installedRoutePlanSnapshot.Store(installed)
	a := &nativeTransferPathAdmission{owner: owner, installed: installed, binding: registered, hotKey: key, resolution: resolution}
	selection := tunnel.RouteResolutionSelection{OwnerEpoch: owner.OwnerEpoch, CatalogIdentitySHA256: binding.CatalogIdentitySHA256,
		PlanIdentitySHA256: hot.PlanIdentitySHA256, SnapshotGeneration: 1, ValidUntilUnixMS: until,
		TargetScopeIdentity: binding.ScopeIdentitySHA256, TargetScopeEpoch: binding.ScopeEpoch, TargetEpoch: binding.TargetEpoch,
		RuleSpace: row.RuleSpace, RuleIndex: index, RuleIndexKnown: true, NativeEpoch: source.NativeEpoch, RuleRevision: source.RuleRevision, ProxyRevision: source.ProxyRevision}
	m := nativeTransferTestMetadata(resolution, selection)
	m.RouteTransferPathAdmission = a
	if !a.current(m) || !a.Allows(m) {
		t.Fatal("actual native owner/source/nested path positive control rejected")
	}
	return concreteTransferGuardFixture{admission: a, metadata: m, installed: installed}
}

var errConcreteTransferDelegate = errors.New("counted delegate entered without allocating a socket")

type concreteTransferDelegate struct {
	C.ProxyAdapter
	name     string
	kind     C.AdapterType
	child    C.Proxy
	tcpCalls atomic.Int32
	udpCalls atomic.Int32
}

func (p *concreteTransferDelegate) Name() string        { return p.name }
func (p *concreteTransferDelegate) Type() C.AdapterType { return p.kind }
func (p *concreteTransferDelegate) DialContext(ctx context.Context, m *C.Metadata) (C.Conn, error) {
	p.tcpCalls.Add(1)
	if p.child != nil {
		return p.child.DialContext(ctx, m)
	}
	return nil, errConcreteTransferDelegate
}
func (p *concreteTransferDelegate) ListenPacketContext(ctx context.Context, m *C.Metadata) (C.PacketConn, error) {
	p.udpCalls.Add(1)
	if p.child != nil {
		return p.child.ListenPacketContext(ctx, m)
	}
	return nil, errConcreteTransferDelegate
}

func concreteTransferProxyChain(root, leaf string) (*adapter.Proxy, []*concreteTransferDelegate) {
	last := &concreteTransferDelegate{name: leaf, kind: C.Socks5}
	inner := &concreteTransferDelegate{name: "Inner", kind: C.Selector, child: &adapter.Proxy{ProxyAdapter: last}}
	first := &concreteTransferDelegate{name: root, kind: C.Selector, child: &adapter.Proxy{ProxyAdapter: inner}}
	return &adapter.Proxy{ProxyAdapter: first}, []*concreteTransferDelegate{first, inner, last}
}

func TestConcreteTransferPathGuardRequiresRegisteredRootAndActualMember(t *testing.T) {
	for _, scenario := range []string{"valid_nested", "unknown_group_root", "unknown_leaf_root", "wrong_member", "tcp_only_udp", "counterfeit_owner", "missing_restriction"} {
		t.Run(scenario, func(t *testing.T) {
			f := newConcreteTransferGuardFixture(t)
			root, leaf := "Review", "local-proxy"
			if scenario == "unknown_group_root" {
				root = "foreign-root"
			}
			if scenario == "wrong_member" {
				leaf = "foreign-leaf"
			}
			proxy, delegates := concreteTransferProxyChain(root, leaf)
			if scenario == "unknown_leaf_root" {
				delegates = []*concreteTransferDelegate{{name: "foreign-leaf", kind: C.Socks5}}
				proxy = &adapter.Proxy{ProxyAdapter: delegates[0]}
			}
			m := f.metadata.Clone()
			if scenario == "tcp_only_udp" {
				m.NetWork = C.UDP
			}
			if scenario == "counterfeit_owner" || scenario == "missing_restriction" {
				m.RouteOwnerEpoch = "counterfeit-owner"
			}
			if scenario == "missing_restriction" {
				m.RouteTransferPathAdmission = nil // ordinary adapter behavior, NOT consent
			}
			var err error
			if m.NetWork == C.UDP {
				_, err = proxy.ListenPacketContext(context.Background(), m)
			} else {
				_, err = proxy.DialContext(context.Background(), m)
			}
			allowed := scenario == "valid_nested" || scenario == "missing_restriction"
			if allowed {
				if !errors.Is(err, errConcreteTransferDelegate) {
					t.Fatal("positive/native traversal did not enter counted leaf", err)
				}
				for _, delegate := range delegates {
					if delegate.tcpCalls.Load() != 1 || delegate.udpCalls.Load() != 0 {
						t.Fatal("positive/native actual traversal changed")
					}
				}
			} else {
				if !errors.Is(err, C.ErrTransferPathChanged) || delegates[len(delegates)-1].tcpCalls.Load() != 0 || delegates[len(delegates)-1].udpCalls.Load() != 0 {
					t.Fatal("concrete restriction reached unadmitted leaf", err)
				}
				if scenario != "wrong_member" && (delegates[0].tcpCalls.Load() != 0 || delegates[0].udpCalls.Load() != 0) {
					t.Fatal("invalid root/metadata entered delegate")
				}
			}
			if scenario == "unknown_group_root" || scenario == "unknown_leaf_root" {
				if !f.admission.Allows(f.metadata) || f.admission.binding.fence.retired.Load() != nil {
					t.Fatal("unknown root denial changed the valid registered cohort")
				}
			}
			if scenario == "wrong_member" {
				retired := f.admission.binding.fence.retired.Load()
				if retired == nil || retired.Kind != "dial_traversal" || f.admission.Allows(f.metadata) || delegates[0].tcpCalls.Load() != 1 || delegates[1].tcpCalls.Load() != 1 {
					t.Fatal("actual wrong member lost retirement or entered leaf")
				}
			}
		})
	}
}

func TestConcreteTransferPathGuardCurrentLifetimeAndBoundsRemainFailClosed(t *testing.T) {
	for _, scenario := range []string{"retired", "retired_owner", "replaced_snapshot", "replaced_source", "deadline", "wall_expiry", "future_created", "cancelled", "caller_deadline", "empty_chain", "overbound_chain", "unknown_nonterminal", "unknown_terminal"} {
		t.Run(scenario, func(t *testing.T) {
			f := newConcreteTransferGuardFixture(t)
			a := f.admission
			ctx, cancel := context.WithCancel(context.Background())
			wantContext := error(nil)
			switch scenario {
			case "retired":
				a.binding.retire(a.binding.guard.Paths[0].Path, []string{"foreign-leaf", "Review"}, "dial_traversal")
			case "retired_owner":
				ClearRouteAuthorityOwner(a.owner.OwnerEpoch)
			case "replaced_snapshot":
				copy := *f.installed
				installedRoutePlanSnapshot.Store(&copy)
			case "replaced_source":
				tunnel.UpdateRules(tunnel.Rules(), nil, tunnel.RuleProviders())
			case "deadline":
				a.binding.fence.deadline = time.Now().Add(-time.Second)
			case "wall_expiry":
				a.binding.fence.until = time.Now().Add(-time.Second).UnixMilli()
			case "future_created":
				a.binding.fence.created = time.Now().Add(time.Minute).UnixMilli()
			case "cancelled":
				cancel()
				wantContext = context.Canceled
			case "caller_deadline":
				cancel()
				ctx, cancel = context.WithDeadline(context.Background(), time.Now().Add(-time.Second))
				wantContext = context.DeadlineExceeded
			}
			defer cancel()
			if scenario == "empty_chain" || scenario == "overbound_chain" || scenario == "unknown_nonterminal" || scenario == "unknown_terminal" {
				chain := []string{"foreign-root"}
				if scenario == "empty_chain" {
					chain = nil
				}
				if scenario == "overbound_chain" {
					chain = make([]string, 9)
				}
				if a.CheckChain(f.metadata, chain, scenario == "unknown_terminal") {
					t.Fatal("invalid concrete chain admitted")
				}
				return
			}
			proxy, delegates := concreteTransferProxyChain("Review", "local-proxy")
			_, err := proxy.DialContext(ctx, f.metadata)
			if !errors.Is(err, C.ErrTransferPathChanged) || wantContext != nil && !errors.Is(err, wantContext) {
				t.Fatal("concrete invalidation lost control/caller error", err)
			}
			for _, delegate := range delegates {
				if delegate.tcpCalls.Load() != 0 || delegate.udpCalls.Load() != 0 {
					t.Fatal("stale native lifetime allocated/entered delegate")
				}
			}
		})
	}
}
