package tunnel

import (
	"errors"
	"fmt"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/metacubex/mihomo/common/ruleauthority"
	C "github.com/metacubex/mihomo/constant"
	P "github.com/metacubex/mihomo/constant/provider"
	R "github.com/metacubex/mihomo/rules"
	RC "github.com/metacubex/mihomo/rules/common"
	RW "github.com/metacubex/mihomo/rules/wrapper"
)

func preserveAuthorityConfig(t *testing.T) {
	t.Helper()
	configMux.RLock()
	oldRules, oldSubs, oldProxies, oldProviders, oldRuleProviders, oldMode := rules, subRules, proxies, providers, ruleProviders, mode.Load()
	configMux.RUnlock()
	ClearRouteResolutionObserver()
	ClearRouteResolutionSelector()
	t.Cleanup(func() {
		ClearRouteResolutionObserver()
		ClearRouteResolutionSelector()
		UpdateRules(oldRules, oldSubs, oldRuleProviders)
		UpdateProxies(oldProxies, oldProviders)
		SetMode(oldMode)
	})
	SetMode(Rule)
	UpdateProxies(map[string]C.Proxy{
		"DIRECT": &routeResolutionTestProxy{name: "DIRECT", adapterType: C.Direct},
		"REJECT": &routeResolutionTestProxy{name: "REJECT", adapterType: C.Reject},
	}, nil)
}

func authorityResolve(t *testing.T, host, sub string) RouteResolution {
	t.Helper()
	var resolution RouteResolution
	SetRouteResolutionObserver(func(value RouteResolution) { resolution = value })
	_, _, err := resolveMetadata(&C.Metadata{NetWork: C.TCP, Host: host, DstPort: 443, SpecialRules: sub, Type: C.INNER})
	ClearRouteResolutionObserver()
	if err != nil {
		t.Fatal(err)
	}
	return resolution
}

func TestAuthorityCatalogUsesActualOrderedAndSubRuleBindings(t *testing.T) {
	preserveAuthorityConfig(t)
	subs := map[string][]C.Rule{"downloads": {
		RC.NewDomain("blocked.example", "REJECT"),
		RC.NewMatch("DIRECT"),
	}}
	outer, err := R.ParseRule("SUB-RULE", "(DOMAIN-SUFFIX,example)", "downloads", nil, subs)
	if err != nil {
		t.Fatal(err)
	}
	and, err := R.ParseRule("AND", "((DOMAIN-SUFFIX,other.test),(DST-PORT,443))", "DIRECT", nil, nil)
	if err != nil {
		t.Fatal(err)
	}
	UpdateRules([]C.Rule{RW.NewRuleWrapper(outer), and, RC.NewMatch("REJECT")}, subs, nil)
	catalog, err := CaptureRouteAuthorityCatalog()
	if err != nil {
		t.Fatal(err)
	}
	if catalog.Len() != 6 { // two outer bindings, AND, MATCH, two child rows
		t.Fatalf("catalog has %d bindings; logical predicates are not separate rows", catalog.Len())
	}
	main := authorityResolve(t, "download.example", "")
	if main.RuleType != C.SubRules.String() || main.RuleIndex != 0 || main.RuleSpace != "main" || main.OriginalAdapter != "DIRECT" {
		t.Fatalf("actual SUB-RULE identity lost: %+v", main)
	}
	mainBinding, ok := LookupRouteAuthorityBinding(main)
	if !ok || !mainBinding.RuleDescriptorKnown || mainBinding.RuleKind != C.SubRules.String() || mainBinding.RuleValue != "(DOMAIN-SUFFIX,example)" || mainBinding.BindingOrdinal != 0 {
		t.Fatal("actual outer SUB-RULE fingerprint absent from catalog")
	}
	logical := authorityResolve(t, "service.other.test", "")
	if _, ok := LookupRouteAuthorityBinding(logical); !ok || logical.RuleIndex != 1 || logical.RuleType != C.AND.String() {
		t.Fatalf("logical rule was replayed as child route rows: %+v", logical)
	}
	child := authorityResolve(t, "download.example", "downloads")
	if child.RuleSpace != "sub:downloads" || child.RuleIndex != 1 || child.RuleFingerprint == main.RuleFingerprint || child.Kind != RouteResolutionProfileFallback {
		t.Fatalf("direct sub-table match forged an outer/leaf identity: %+v", child)
	}
	if _, ok := LookupRouteAuthorityBinding(child); !ok {
		t.Fatal("actual direct sub-table match absent from catalog")
	}
	forged := child
	forged.RuleSpace = "main"
	if _, ok := LookupRouteAuthorityBinding(forged); ok {
		t.Fatal("same adapter authorized a different rule space")
	}
	reject := authorityResolve(t, "blocked.example", "")
	if row, ok := LookupRouteAuthorityBinding(reject); !ok || row.Disposition != "reject" || reject.MatchedAdapterDisposition != "reject" || row.BindingOrdinal != 1 || row.RuleIndex != mainBinding.RuleIndex || row.RuleKind != mainBinding.RuleKind || row.RuleValue != mainBinding.RuleValue || row.RuleFingerprint == mainBinding.RuleFingerprint {
		t.Fatalf("actual rejection lost: row=%+v resolution=%+v", row, reject)
	}
	page, err := catalog.Page(0, MaxRouteAuthorityPageSize)
	if err != nil {
		t.Fatal(err)
	}
	for ordinal, row := range page {
		if row.BindingOrdinal != uint32(ordinal) || !row.RuleDescriptorKnown {
			t.Fatalf("captured binding ordinal/descriptor is not exact: %+v", row)
		}
	}
}

func TestAuthorityCatalogGroupIsRouteAndActualSelectedRejectIsPreserved(t *testing.T) {
	preserveAuthorityConfig(t)
	ps := Proxies()
	nodes := []C.Proxy{ps["DIRECT"], ps["REJECT"]}
	group := &authorityTestGroup{routeResolutionTestProxy: &routeResolutionTestProxy{name: "AUTO", adapterType: C.Selector}, members: nodes, selected: nodes[0]}
	UpdateProxies(map[string]C.Proxy{"DIRECT": nodes[0], "REJECT": nodes[1], "AUTO": group}, nil)
	UpdateRules([]C.Rule{RC.NewMatch("AUTO")}, nil, nil)
	catalog, err := CaptureRouteAuthorityCatalog()
	if err != nil {
		t.Fatal(err)
	}
	good := authorityResolve(t, "example.invalid", "")
	row, ok := LookupRouteAuthorityBinding(good)
	if !ok || row.Disposition != "route" || !row.AdapterIsGroup || good.MatchedAdapterDisposition != "route" || good.MatchedAdapter != "DIRECT" {
		t.Fatalf("ordinary group was mislabeled as managed: %+v / %+v", row, good)
	}
	blockedGroup := &authorityTestGroup{routeResolutionTestProxy: group.routeResolutionTestProxy, members: nodes, selected: nodes[1]}
	UpdateProxies(map[string]C.Proxy{"DIRECT": nodes[0], "REJECT": nodes[1], "AUTO": blockedGroup}, nil)
	if catalog.Current() {
		t.Fatal("same-name group replacement kept old authority current")
	}
	if _, ok := LookupRouteAuthorityBinding(good); ok {
		t.Fatal("old flow was rebound to new group selection")
	}
	if _, err := CaptureRouteAuthorityCatalog(); err != nil {
		t.Fatal(err)
	}
	blocked := authorityResolve(t, "example.invalid", "")
	row, ok = LookupRouteAuthorityBinding(blocked)
	if !ok || row.Disposition != "route" || blocked.MatchedAdapterDisposition != "reject" || blocked.MatchedAdapter != "REJECT" {
		t.Fatalf("group shell hid the actual selected rejection: %+v / %+v", row, blocked)
	}
}

func TestCatalogFollowsActualNestedSubRuleReferencesAndRejectsCycles(t *testing.T) {
	preserveAuthorityConfig(t)
	subs := map[string][]C.Rule{"inner": {RC.NewMatch("DIRECT")}}
	nested, err := R.ParseRule("SUB-RULE", "(DOMAIN-SUFFIX,example)", "inner", nil, subs)
	if err != nil {
		t.Fatal(err)
	}
	subs["outer"] = []C.Rule{nested}
	outer, err := R.ParseRule("SUB-RULE", "(DOMAIN-SUFFIX,example)", "outer", nil, subs)
	if err != nil {
		t.Fatal(err)
	}
	UpdateRules([]C.Rule{outer}, subs, nil)
	if _, err := CaptureRouteAuthorityCatalog(); err != nil {
		t.Fatal(err)
	}
	resolution := authorityResolve(t, "nested.example", "")
	if _, ok := LookupRouteAuthorityBinding(resolution); !ok || resolution.RuleSpace != "main" || resolution.OriginalAdapter != "DIRECT" {
		t.Fatalf("nested table lost the actual outer binding: %+v", resolution)
	}
	// Native parsing normally rejects cycles. A custom installed rule object
	// must still fail closed in the inspector without recursion or fake rows.
	cyclic := map[string][]C.Rule{}
	cycle, err := R.ParseRule("SUB-RULE", "(DOMAIN-SUFFIX,example)", "cycle", nil, cyclic)
	if err != nil {
		t.Fatal(err)
	}
	cyclic["cycle"] = []C.Rule{cycle}
	UpdateRules([]C.Rule{cycle}, cyclic, nil)
	if _, err := CaptureRouteAuthorityCatalog(); !errors.Is(err, ErrRouteAuthorityUnknown) {
		t.Fatalf("cyclic native structure did not fail closed: %v", err)
	}
}

func TestCatalogUnavailableProviderRevisionCannotMasqueradeAsKnown(t *testing.T) {
	preserveAuthorityConfig(t)
	rule, err := R.ParseRule("RULE-SET", "missing-provider", "DIRECT", nil, nil)
	if err != nil {
		t.Fatal(err)
	}
	UpdateRules([]C.Rule{rule}, nil, nil)
	catalog, err := CaptureRouteAuthorityCatalog()
	if err != nil {
		t.Fatal(err)
	}
	page, err := catalog.Page(0, 1)
	if err != nil || len(page) != 1 {
		t.Fatalf("unavailable provider facts lost: %v %v", page, err)
	}
	if page[0].Disposition != "unavailable" || len(page[0].Dependencies) != 1 || page[0].Dependencies[0].Available || page[0].Dependencies[0].Revision != "" {
		t.Fatalf("missing provider acquired invented revision: %+v", page[0])
	}
	page[0].Dependencies[0].Revision = "caller mutation"
	pageAgain, _ := catalog.Page(0, 1)
	if pageAgain[0].Dependencies[0].Revision != "" {
		t.Fatal("returned dependency slice mutated the installed catalog")
	}
	SetMode(Global)
	if _, err := CaptureRouteAuthorityCatalog(); !errors.Is(err, ErrRouteAuthorityUnknown) {
		t.Fatal("global-mode engine route acquired fictional concrete matches")
	}
}

type authorityTestGroup struct {
	*routeResolutionTestProxy
	members  []C.Proxy
	selected C.Proxy
}

func (g *authorityTestGroup) Adapter() C.ProxyAdapter          { return g }
func (g *authorityTestGroup) Unwrap(*C.Metadata, bool) C.Proxy { return g.selected }
func (g *authorityTestGroup) Providers() []P.ProxyProvider     { return nil }
func (g *authorityTestGroup) Proxies() []C.Proxy               { return g.members }

type authorityBlockingRule struct {
	C.Rule
	entered chan struct{}
	resume  chan struct{}
}

func (r *authorityBlockingRule) Match(m *C.Metadata, h C.RuleMatchHelper) (bool, string) {
	close(r.entered)
	<-r.resume
	return r.Rule.Match(m, h)
}

func TestRealMatchCrossingPublicationNeverGetsTheNewSource(t *testing.T) {
	preserveAuthorityConfig(t)
	rule := &authorityBlockingRule{Rule: RC.NewMatch("DIRECT"), entered: make(chan struct{}), resume: make(chan struct{})}
	wrapper := RW.NewRuleWrapper(rule)
	UpdateRules([]C.Rule{wrapper}, nil, nil)
	if _, err := CaptureRouteAuthorityCatalog(); !errors.Is(err, ErrRouteAuthorityUnknown) {
		t.Fatalf("custom blocking rule acquired native descriptor authority: %v", err)
	}
	done := make(chan RouteResolution, 1)
	SetRouteResolutionObserver(func(r RouteResolution) { done <- r })
	go func() { _, _, _ = resolveMetadata(&C.Metadata{NetWork: C.TCP, Host: "example.invalid", Type: C.INNER}) }()
	<-rule.entered
	// A real independent mutation does not require configMux. The match holds
	// the old array while its authority becomes stale.
	wrapper.SetDisabled(true)
	close(rule.resume)
	got := <-done
	if got.AuthoritySource != (ruleauthority.Source{}) || got.OriginalAdapter != "DIRECT" {
		t.Fatalf("old match acquired new authority or lost normal routing: %+v", got)
	}
	if _, ok := LookupRouteAuthorityBinding(got); ok {
		t.Fatal("cross-publication evidence entered the catalog")
	}
}

type authorityCountingRule struct {
	C.Rule
	reads *atomic.Uint64
}

func (r authorityCountingRule) Payload() string { r.reads.Add(1); return r.Rule.Payload() }
func (r authorityCountingRule) Match(*C.Metadata, C.RuleMatchHelper) (bool, string) {
	panic("catalog must never replay a predicate")
}

func TestCatalogUnknownRuleNeverCallsVirtualDescriptorOrMatch(t *testing.T) {
	preserveAuthorityConfig(t)
	var reads atomic.Uint64
	rule := &authorityCountingRule{Rule: RC.NewMatch("DIRECT"), reads: &reads}
	UpdateRules([]C.Rule{rule}, nil, nil)
	if _, err := CaptureRouteAuthorityCatalog(); !errors.Is(err, ErrRouteAuthorityUnknown) {
		t.Fatalf("custom rule masqueraded as native Match: %v", err)
	}
	if reads.Load() != 0 {
		t.Fatal("unknown rule payload getter ran during authority capture")
	}
}

func TestCatalogLookupIsImmutableAndNeverReparsesRules(t *testing.T) {
	preserveAuthorityConfig(t)
	rule := RC.NewMatch("DIRECT")
	UpdateRules([]C.Rule{rule}, nil, nil)
	catalog, err := CaptureRouteAuthorityCatalog()
	if err != nil {
		t.Fatal(err)
	}
	page, err := catalog.Page(0, 1)
	if err != nil {
		t.Fatal(err)
	}
	row := page[0]
	resolution := RouteResolution{AuthoritySource: catalog.Source(), RuleSpace: row.RuleSpace, RuleIndexKnown: true,
		RuleIndex: row.RuleIndex, RuleFingerprint: row.RuleFingerprint, OriginalAdapter: row.OriginalAdapter, Kind: row.ResolutionKind}
	page[0].RuleFingerprint = "corrupted caller copy"
	if allocs := testing.AllocsPerRun(1000, func() {
		if _, ok := LookupRouteAuthorityBinding(resolution); !ok {
			t.Fatal("immutable lookup changed")
		}
	}); allocs != 0 {
		t.Fatalf("connection lookup allocated %f times", allocs)
	}
	UpdateRules([]C.Rule{rule}, nil, nil)
	if _, err := catalog.Page(0, 1); !errors.Is(err, ErrRouteAuthorityChanged) {
		t.Fatal("stale paged catalog remained readable as current")
	}
}

func TestCatalogCapacityIsNotSilentTopLevelTruncation(t *testing.T) {
	preserveAuthorityConfig(t)
	rows := make([]C.Rule, 5000)
	for i := range rows {
		rows[i] = RC.NewMatch("DIRECT")
	}
	UpdateRules(rows, nil, nil)
	catalog, err := CaptureRouteAuthorityCatalog()
	if err != nil || catalog.Len() != len(rows) {
		t.Fatalf("valid >4096 rule catalog truncated: %v, %v", catalog, err)
	}
	UpdateRules(rows, map[string][]C.Rule{"extra": rows}, nil)
	if _, err := CaptureRouteAuthorityCatalog(); !errors.Is(err, ErrRouteAuthorityCapacity) {
		t.Fatalf("sub-rule capacity was ignored or silently truncated: %v", err)
	}
	if _, err := CurrentRouteAuthorityCatalog(); !errors.Is(err, ErrRouteAuthorityChanged) {
		t.Fatal("failed capture revived the previous catalog")
	}
}

func TestCatalogLookupAndRulePublicationAreRaceFree(t *testing.T) {
	preserveAuthorityConfig(t)
	UpdateRules([]C.Rule{RC.NewMatch("DIRECT")}, nil, nil)
	var wg sync.WaitGroup
	wg.Add(1)
	go func() {
		defer wg.Done()
		for i := 0; i < 200; i++ {
			UpdateRules([]C.Rule{RC.NewMatch("DIRECT")}, nil, nil)
		}
	}()
	for i := 0; i < 200; i++ {
		catalog, err := CaptureRouteAuthorityCatalog()
		if err != nil {
			if !errors.Is(err, ErrRouteAuthorityChanged) {
				t.Fatal(err)
			}
			continue
		}
		page, err := catalog.Page(0, 1)
		if err == nil && len(page) != 1 {
			t.Fatal("torn catalog")
		}
	}
	wg.Wait()
	if _, err := CaptureRouteAuthorityCatalog(); err != nil {
		t.Fatal(err)
	}
}

func TestCatalogRepeatedOutputFingerprintWorkIsCaptureWideBounded(t *testing.T) {
	preserveAuthorityConfig(t)
	UpdateRules([]C.Rule{RC.NewMatch("DIRECT")}, nil, nil)
	previous, err := CaptureRouteAuthorityCatalog()
	if err != nil {
		t.Fatal(err)
	}
	large := RC.NewDomain(strings.Repeat("a", R.MaxRouteNativeRuleValueBytes), "DIRECT")
	rows := make([]C.Rule, 256)
	for n := range rows {
		rows[n] = large
	} // one memoized native object, 256 real row hashes
	UpdateRules(rows, nil, nil)
	if _, err := CaptureRouteAuthorityCatalog(); !errors.Is(err, ErrRouteAuthorityCapacity) {
		t.Fatalf("repeated row hashing bypassed 8 MiB work limit: %v", err)
	}
	if previous.Current() {
		t.Fatal("bounded failure revived the previous source")
	}
}

func TestCatalogSharedSubRuleOutputMemoCannotBypassDepthLimit(t *testing.T) {
	preserveAuthorityConfig(t)
	subs := map[string][]C.Rule{"leaf": {RC.NewMatch("DIRECT")}}
	var shared C.Rule = subs["leaf"][0]
	name := "leaf"
	for n := 0; n < 10; n++ {
		rule, err := R.ParseRule("SUB-RULE", "(DOMAIN-SUFFIX,example)", name, nil, subs)
		if err != nil {
			t.Fatal(err)
		}
		shared, name = rule, fmt.Sprintf("shared-%02d", n)
		subs[name] = []C.Rule{rule}
	}
	deep := shared
	for n := 0; n < 55; n++ {
		rule, err := R.ParseRule("SUB-RULE", "(DOMAIN-SUFFIX,example)", name, nil, subs)
		if err != nil {
			t.Fatal(err)
		}
		deep, name = rule, fmt.Sprintf("deep-%02d", n)
		subs[name] = []C.Rule{rule}
	}
	UpdateRules([]C.Rule{shared, deep}, subs, nil)
	if _, err := CaptureRouteAuthorityCatalog(); !errors.Is(err, ErrRouteAuthorityUnknown) {
		t.Fatalf("shared output memo bypassed composed reference/predicate depth: %v", err)
	}
}

func TestCatalogCaptureDeadlineUsesElapsedTime(t *testing.T) {
	started := time.Now()
	if !routeAuthorityCaptureWithinBudget(started) {
		t.Fatal("new capture already expired")
	}
	if routeAuthorityCaptureWithinBudget(started.Add(-MaxRouteAuthorityCaptureDuration)) {
		t.Fatal("expired monotonic capture deadline renewed")
	}
}

func TestCatalogReusedSharedSubRuleOutputCopiesHaveHardByteBudget(t *testing.T) {
	preserveAuthorityConfig(t)
	subs := map[string][]C.Rule{"leaf": {RC.NewMatch("DIRECT")}}
	shared, err := R.ParseRule("SUB-RULE", "(DOMAIN-SUFFIX,example)", "leaf", nil, subs)
	if err != nil {
		t.Fatal(err)
	}
	reused := make([]C.Rule, 4096)
	for n := range reused {
		reused[n] = shared
	}
	subs["reused"] = reused
	outer, err := R.ParseRule("SUB-RULE", "(DOMAIN-SUFFIX,example)", "reused", nil, subs)
	if err != nil {
		t.Fatal(err)
	}
	t.Run("normal-full-native-capture-and-actual-match", func(t *testing.T) {
		UpdateRules([]C.Rule{outer}, subs, nil)
		catalog, err := CaptureRouteAuthorityCatalog()
		if err != nil || catalog.Len() != 4098 {
			t.Fatalf("normal shared actual table failed: %v %v", catalog, err)
		}
		actual := authorityResolve(t, "download.example", "")
		row, ok := LookupRouteAuthorityBinding(actual)
		if !ok || !row.RuleDescriptorKnown || row.BindingOrdinal != 0 || row.OriginalAdapter != "DIRECT" || row.RuleKind != C.SubRules.String() {
			t.Fatalf("normal capture lost actual native outer binding: %+v", row)
		}
	})
	t.Run("shared-output-memo-and-copy-exhaustion", func(t *testing.T) {
		inspector := R.NewRouteNativeRuleInspector(MaxRouteAuthorityBindings, 64)
		memo := make(map[C.Rule]routeAuthorityOutputs)
		adapters, deps, err := routeAuthorityRuleOutputs(shared, 0, make(map[C.Rule]bool), memo, inspector)
		if err != nil || len(adapters) != 1 || adapters[0] != "DIRECT" || len(deps) != 0 {
			t.Fatalf("normal memo seed failed: %v", err)
		}
		adapters[0] = "caller-mutated"
		again, _, err := routeAuthorityRuleOutputs(shared, 0, make(map[C.Rule]bool), memo, inspector)
		if err != nil || again[0] != "DIRECT" {
			t.Fatal("returned output clone modified retained native memo")
		}
		// The inspector-only reference copies for this graph fit in400KiB.
		// Whole output-enumeration copies/growth must also fit the same budget.
		if err := inspector.ConsumeWork(R.MaxRouteNativeRuleWorkBytes - 400*1024); err != nil {
			t.Fatal(err)
		}
		if _, _, err := routeAuthorityRuleOutputs(outer, 0, make(map[C.Rule]bool), memo, inspector); !errors.Is(err, ErrRouteAuthorityCapacity) {
			t.Fatalf("reused output copies bypassed shared remaining-work budget: %v", err)
		}
		if memo[shared].adapters[0] != "DIRECT" || reused[0] != shared {
			t.Fatal("budget rejection changed retained outputs or actual native table")
		}
	})
}

func TestCatalogOutputSlotCopiesReserveBudgetBeforeAllocating(t *testing.T) {
	for _, tc := range []struct {
		name string
		copy func(*R.RouteNativeRuleInspector) error
	}{
		{"provider-seed-copy", func(i *R.RouteNativeRuleInspector) error {
			_, err := routeAuthorityCopyStrings([]string{"provider"}, i)
			return err
		}},
		{"child-output-append", func(i *R.RouteNativeRuleInspector) error {
			_, err := routeAuthorityAppendStrings(nil, []string{"DIRECT"}, i)
			return err
		}},
		{"memo-return-clones", func(i *R.RouteNativeRuleInspector) error {
			_, _, err := routeAuthorityCloneOutputs(routeAuthorityOutputs{adapters: []string{"DIRECT"}, providers: []string{"provider"}}, i)
			return err
		}},
		{"unique-output-key-and-array", func(i *R.RouteNativeRuleInspector) error {
			_, err := routeAuthoritySortedUnique([]string{"DIRECT"}, i)
			return err
		}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			i := R.NewRouteNativeRuleInspector(128, 64)
			if err := i.ConsumeWork(R.MaxRouteNativeRuleWorkBytes - routeAuthorityStringSlotBytes + 1); err != nil {
				t.Fatal(err)
			}
			if err := tc.copy(i); !errors.Is(err, ErrRouteAuthorityCapacity) {
				t.Fatalf("copy allocated without slot budget: %v", err)
			}
		})
	}
}
