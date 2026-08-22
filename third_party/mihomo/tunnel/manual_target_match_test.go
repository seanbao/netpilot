package tunnel

import (
	"context"
	"errors"
	"net/netip"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/metacubex/mihomo/common/ruleauthority"
	"github.com/metacubex/mihomo/component/resource"
	C "github.com/metacubex/mihomo/constant"
	P "github.com/metacubex/mihomo/constant/provider"
	R "github.com/metacubex/mihomo/rules"
	RC "github.com/metacubex/mihomo/rules/common"
	RP "github.com/metacubex/mihomo/rules/provider"
	RW "github.com/metacubex/mihomo/rules/wrapper"
)

func manualMatchFixture(t *testing.T) {
	t.Helper()
	oldRules, oldProxies, oldProviders, oldRuleProviders, oldMode := Rules(), Proxies(), Providers(), RuleProviders(), Mode()
	t.Cleanup(func() {
		UpdateRules(oldRules, nil, oldRuleProviders)
		UpdateProxies(oldProxies, oldProviders)
		SetMode(oldMode)
	})
	SetMode(Rule)
	UpdateProxies(map[string]C.Proxy{"DIRECT": &routeResolutionTestProxy{name: "DIRECT", adapterType: C.Direct}, "AUTO": &routeResolutionTestProxy{name: "AUTO", adapterType: C.Selector}, "REJECT": &routeResolutionTestProxy{name: "REJECT", adapterType: C.Reject}}, nil)
}

func TestManualMatchDoesNotBlockConfigurationReplacementWhileResolving(t *testing.T) {
	manualMatchFixture(t)
	ipRule, err := RC.NewIPCIDR("192.0.2.0/24", "DIRECT")
	if err != nil {
		t.Fatal(err)
	}
	UpdateRules([]C.Rule{ipRule, RC.NewMatch("AUTO")}, nil, nil)
	metadata := &C.Metadata{Type: C.INNER, NetWork: C.TCP, Host: "changing.controlled.test", DstPort: 443}
	entered, release := make(chan struct{}), make(chan struct{})
	matched := make(chan error, 1)
	go func() {
		_, err := MatchManualTarget(context.Background(), metadata, func() error {
			close(entered)
			<-release
			metadata.DstIP = netip.MustParseAddr("192.0.2.1")
			return nil
		})
		matched <- err
	}()
	<-entered
	updated := make(chan struct{})
	go func() { UpdateRules([]C.Rule{RC.NewMatch("REJECT")}, nil, nil); close(updated) }()
	blocked := false
	select {
	case <-updated:
	case <-time.After(200 * time.Millisecond):
		blocked = true
	}
	close(release)
	<-updated
	err = <-matched
	if blocked {
		t.Fatal("manual DNS held the configuration lock; replacement waited for the network")
	}
	if !errors.Is(err, ErrManualTargetUnsupported) {
		t.Fatalf("changed rule snapshot was accepted: %v", err)
	}
}

func TestManualMatchUsesActualFixedRuleAndNeverFallsThroughRejectionOrMissingIdentity(t *testing.T) {
	manualMatchFixture(t)
	m := func() *C.Metadata {
		return &C.Metadata{Type: C.INNER, NetWork: C.TCP, Host: "fixed.controlled.test", DstPort: 443}
	}
	UpdateRules([]C.Rule{RC.NewDomain("fixed.controlled.test", "DIRECT"), RC.NewMatch("AUTO")}, nil, nil)
	matched, err := MatchManualTarget(context.Background(), m(), nil)
	if err != nil || matched.Resolution.OriginalAdapter != "DIRECT" || matched.Resolution.Kind != RouteResolutionConcreteRule {
		t.Fatalf("actual match lost: %+v %v", matched, err)
	}
	UpdateRules([]C.Rule{RC.NewDomain("fixed.controlled.test", "REJECT"), RC.NewMatch("AUTO")}, nil, nil)
	if matched.Current() {
		t.Fatal("old rule owner survived replacement")
	}
	if _, err := MatchManualTarget(context.Background(), m(), nil); !errors.Is(err, ErrManualTargetRejected) {
		t.Fatalf("reject bypassed: %v", err)
	}
	uid, err := RC.NewUid("10001", "REJECT")
	if err != nil {
		t.Fatal(err)
	}
	UpdateRules([]C.Rule{uid, RC.NewMatch("AUTO")}, nil, nil)
	if _, err := MatchManualTarget(context.Background(), m(), nil); !errors.Is(err, ErrManualTargetUnsupported) {
		t.Fatalf("unknown source became MATCH permission: %v", err)
	}
	UpdateRules(nil, nil, nil)
	if _, err := MatchManualTarget(context.Background(), m(), nil); !errors.Is(err, ErrManualTargetUnmatched) {
		t.Fatalf("implicit DIRECT: %v", err)
	}
}

func TestManualMatchRequestsBoundedDNSOnlyWhenRealIPRuleNeedsIt(t *testing.T) {
	manualMatchFixture(t)
	ipRule, err := RC.NewIPCIDR("192.0.2.0/24", "DIRECT")
	if err != nil {
		t.Fatal(err)
	}
	UpdateRules([]C.Rule{RC.NewDomain("no-dns.controlled.test", "AUTO"), ipRule, RC.NewMatch("AUTO")}, nil, nil)
	m := &C.Metadata{Type: C.INNER, NetWork: C.TCP, Host: "no-dns.controlled.test", DstPort: 443}
	calls := 0
	lookup := func() error { calls++; m.DstIP = netip.MustParseAddr("192.0.2.1"); return nil }
	if _, err := MatchManualTarget(context.Background(), m, lookup); err != nil || calls != 0 {
		t.Fatalf("unneeded DNS: %d %v", calls, err)
	}
	m.Host = "ip-rule.controlled.test"
	matched, err := MatchManualTarget(context.Background(), m, lookup)
	if err != nil || calls != 1 || matched.Resolution.OriginalAdapter != "DIRECT" {
		t.Fatalf("real IP match: %d %+v %v", calls, matched, err)
	}
	m.DstIP = netip.Addr{}
	if _, err := MatchManualTarget(context.Background(), m, func() error { return context.DeadlineExceeded }); !errors.Is(err, context.DeadlineExceeded) {
		t.Fatal("DNS failure was skipped to MATCH")
	}
}

func TestManualMatchRejectsSyntheticSourceClaimsAndCancelledWork(t *testing.T) {
	manualMatchFixture(t)
	UpdateRules([]C.Rule{RC.NewMatch("DIRECT")}, nil, nil)
	m := &C.Metadata{Type: C.INNER, NetWork: C.TCP, Host: "controlled.test", DstPort: 443, Uid: 10001}
	if _, err := MatchManualTarget(context.Background(), m, nil); !errors.Is(err, ErrManualTargetUnsupported) {
		t.Fatal("manual context accepted caller UID")
	}
	m.Uid = 0
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	if _, err := MatchManualTarget(ctx, m, nil); !errors.Is(err, context.Canceled) {
		t.Fatal("cancelled match proceeded")
	}
}

func TestManualMatchBindsActualCatalogPositionAndRejectsProviderPublication(t *testing.T) {
	manualMatchFixture(t)
	UpdateRules([]C.Rule{RC.NewDomain("other.example", "DIRECT"), RC.NewDomain("manual.example", "DIRECT"), RC.NewMatch("REJECT")}, nil, nil)
	catalog, err := CaptureRouteAuthorityCatalog()
	if err != nil {
		t.Fatal(err)
	}
	metadata := &C.Metadata{Type: C.INNER, NetWork: C.TCP, Host: "manual.example", DstPort: 443,
		RouteRuleSpace: "sub:forged", RouteRuleIndex: 99, RouteRuleIndexKnown: true, RouteAuthorityEpoch: 99,
		RouteAuthorityRuleRevision: "forged", RouteAuthorityProxyRevision: "forged", RouteMatchedAdapterDisposition: "reject"}
	matched, err := MatchManualTarget(context.Background(), metadata, nil)
	if err != nil {
		t.Fatal(err)
	}
	resolution := matched.Resolution
	row, ok := LookupRouteAuthorityBinding(resolution)
	if !ok || resolution.AuthoritySource != catalog.Source() || resolution.RuleSpace != "main" || resolution.RuleIndex != 1 || !resolution.RuleIndexKnown ||
		resolution.MatchedAdapterDisposition != "route" || row.OriginalAdapter != "DIRECT" {
		t.Fatalf("manual match did not bind its actual catalog row: %+v %+v", resolution, row)
	}
	if _, ok := matched.Adapter("DIRECT"); !ok {
		t.Fatal("actual current adapter unavailable")
	}
	// Providers publish under this epoch even when the top-level rule objects
	// and proxy identities remain unchanged.
	finish := ruleauthority.Begin(ruleauthority.Rules)
	finish()
	if matched.Current() {
		t.Fatal("manual match survived provider publication")
	}
	if _, ok := matched.Adapter("DIRECT"); ok {
		t.Fatal("stale match reacquired a current adapter")
	}
}

func TestManualMatchRechecksOriginalGroupWhenOnlyAlternativeWasRequested(t *testing.T) {
	manualMatchFixture(t)
	ps := Proxies()
	group := &authorityTestGroup{routeResolutionTestProxy: &routeResolutionTestProxy{name: "AUTO", adapterType: C.Selector},
		members: []C.Proxy{ps["DIRECT"], ps["REJECT"]}, selected: ps["DIRECT"]}
	ps["AUTO"] = group
	UpdateProxies(ps, nil)
	UpdateRules([]C.Rule{RC.NewMatch("AUTO")}, nil, nil)
	matched, err := MatchManualTarget(context.Background(), &C.Metadata{Type: C.INNER, NetWork: C.TCP, Host: "manual.example", DstPort: 443}, nil)
	if err != nil {
		t.Fatal(err)
	}
	if _, ok := matched.Adapter("DIRECT"); !ok {
		t.Fatal("current requested alternative unavailable")
	}
	group.selected = ps["REJECT"]
	if matched.Current() {
		t.Fatal("same group identity hid selected REJECT")
	}
	if _, ok := matched.Adapter("DIRECT"); ok {
		t.Fatal("alternative escaped changed original REJECT")
	}
}

func manualParsedRule(t *testing.T, kind, payload, adapter string, params ...string) C.Rule {
	t.Helper()
	rule, err := R.ParseRule(kind, payload, adapter, params, nil)
	if err != nil {
		t.Fatal(err)
	}
	return rule
}

func manualDestinationProviders() map[string]P.RuleProvider {
	RP.SetTunnel(Tunnel)
	return map[string]P.RuleProvider{
		"domains": RP.NewInlineProvider("domains", P.Domain, []string{"+.manual.example"}, R.ParseRule),
		"other":   RP.NewInlineProvider("other", P.Domain, []string{"other.example"}, R.ParseRule),
		"ips":     RP.NewInlineProvider("ips", P.IPCIDR, []string{"192.0.2.0/24"}, R.ParseRule),
	}
}

func TestManualMatchDestinationRuleSetsAndBooleanParsedRules(t *testing.T) {
	for _, scenario := range []struct {
		name, kind, payload string
	}{
		{"domain-provider", "RULE-SET", "domains"},
		{"AND-domain-and-provider", "AND", "((DOMAIN-SUFFIX,manual.example),(RULE-SET,domains))"},
		{"OR-domain-and-provider", "OR", "((DOMAIN,other.example),(RULE-SET,domains))"},
		{"NOT-provider", "NOT", "((RULE-SET,other))"},
		{"nested-boolean", "AND", "((NETWORK,TCP),(OR,((DOMAIN,other.example),(RULE-SET,domains))))"},
	} {
		t.Run(scenario.name, func(t *testing.T) {
			manualMatchFixture(t)
			providers := manualDestinationProviders()
			rule := RW.NewRuleWrapper(manualParsedRule(t, scenario.kind, scenario.payload, "DIRECT"))
			UpdateRules([]C.Rule{rule, RC.NewMatch("AUTO")}, nil, providers)
			calls := 0
			metadata := &C.Metadata{Type: C.INNER, NetWork: C.TCP, Host: "www.manual.example", DstPort: 443}
			matched, err := MatchManualTarget(context.Background(), metadata, func() error { calls++; return errors.New("unneeded DNS") })
			if err != nil || matched.Resolution.OriginalAdapter != "DIRECT" || matched.Resolution.RuleIndex != 0 || calls != 0 || rule.HitCount() != 1 {
				t.Fatalf("real parsed destination predicate failed: %+v %v DNS=%d hits=%d", matched, err, calls, rule.HitCount())
			}
			// Retain the actual wrapper semantics, rather than matching a
			// detached unwrapped rule or inventing a second boolean evaluator.
			rule.SetDisabled(true)
			if matched.Current() {
				t.Fatal("disabled predicate left its old publication current")
			}
			fallback, err := MatchManualTarget(context.Background(), metadata, nil)
			if err != nil || fallback.Resolution.OriginalAdapter != "AUTO" || rule.HitCount() != 1 {
				t.Fatalf("disabled wrapper was bypassed: %+v %v", fallback, err)
			}
		})
	}
}

func TestManualMatchIPProviderUsesConfiguredLookupAndPreservesNoResolve(t *testing.T) {
	for _, noResolve := range []bool{false, true} {
		t.Run(map[bool]string{false: "configured-lookup", true: "no-resolve"}[noResolve], func(t *testing.T) {
			manualMatchFixture(t)
			providers := manualDestinationProviders()
			var params []string
			if noResolve {
				params = []string{"no-resolve"}
			}
			rule := RW.NewRuleWrapper(manualParsedRule(t, "RULE-SET", "ips", "DIRECT", params...))
			UpdateRules([]C.Rule{rule, RC.NewMatch("AUTO")}, nil, providers)
			metadata := &C.Metadata{Type: C.INNER, NetWork: C.TCP, Host: "www.manual.example", DstPort: 443}
			calls := 0
			matched, err := MatchManualTarget(context.Background(), metadata, func() error {
				calls++
				metadata.DstIP = netip.MustParseAddr("192.0.2.1")
				return nil
			})
			want, lookups := "DIRECT", 1
			if noResolve {
				want, lookups = "AUTO", 0
			}
			if err != nil || matched.Resolution.OriginalAdapter != want || calls != lookups {
				t.Fatalf("provider changed configured DNS semantics: %+v %v calls=%d", matched, err, calls)
			}
			metadata.DstIP = netip.MustParseAddr("192.0.2.1")
			matched, err = MatchManualTarget(context.Background(), metadata, nil)
			if err != nil || matched.Resolution.OriginalAdapter != "DIRECT" {
				t.Fatalf("proved destination was lost: %+v %v", matched, err)
			}
		})
	}
}

func TestManualMatchUnsupportedProviderAndHiddenContextNeverBorrowMATCH(t *testing.T) {
	for _, scenario := range []struct {
		name, kind, payload string
		params              []string
	}{
		{"source-provider", "RULE-SET", "domains", []string{"src"}},
		{"source-provider-no-resolve", "RULE-SET", "ips", []string{"src", "no-resolve"}},
		{"missing-provider", "RULE-SET", "missing", nil},
		{"empty-provider", "RULE-SET", "empty", nil},
		{"classical-provider", "RULE-SET", "classical", nil},
		{"AND-hidden-UID", "AND", "((DOMAIN,other.example),(UID,10001))", nil},
		{"OR-hidden-process", "OR", "((DOMAIN-SUFFIX,manual.example),(PROCESS-NAME,example))", nil},
		{"NOT-hidden-source", "NOT", "((SRC-IP-CIDR,192.0.2.0/24))", nil},
		{"AND-hidden-source-provider", "AND", "((DOMAIN,other.example),(RULE-SET,ips,src))", nil},
	} {
		t.Run(scenario.name, func(t *testing.T) {
			manualMatchFixture(t)
			providers := manualDestinationProviders()
			providers["empty"] = RP.NewInlineProvider("empty", P.Domain, nil, R.ParseRule)
			providers["classical"] = RP.NewInlineProvider("classical", P.Classical, []string{"DOMAIN,www.manual.example"}, R.ParseRule)
			rule := RW.NewRuleWrapper(manualParsedRule(t, scenario.kind, scenario.payload, "DIRECT", scenario.params...))
			UpdateRules([]C.Rule{rule, RC.NewMatch("AUTO")}, nil, providers)
			metadata := &C.Metadata{Type: C.INNER, NetWork: C.TCP, Host: "www.manual.example", DstPort: 443}
			calls := 0
			_, err := MatchManualTarget(context.Background(), metadata, func() error { calls++; return nil })
			if !errors.Is(err, ErrManualTargetUnsupported) || calls != 0 || rule.HitCount() != 0 {
				t.Fatalf("unsupported context was evaluated/skipped: %v DNS=%d hits=%d", err, calls, rule.HitCount())
			}
		})
	}
}

func TestManualMatchProviderRuleOrderAndRejectRemainNative(t *testing.T) {
	manualMatchFixture(t)
	providers := manualDestinationProviders()
	first := RW.NewRuleWrapper(manualParsedRule(t, "RULE-SET", "other", "REJECT"))
	reject := RW.NewRuleWrapper(manualParsedRule(t, "AND", "((DOMAIN-SUFFIX,manual.example),(RULE-SET,domains))", "REJECT"))
	UpdateRules([]C.Rule{first, reject, RC.NewMatch("DIRECT")}, nil, providers)
	_, err := MatchManualTarget(context.Background(), &C.Metadata{Type: C.INNER, NetWork: C.TCP, Host: "www.manual.example", DstPort: 443}, nil)
	if !errors.Is(err, ErrManualTargetRejected) || first.HitCount() != 0 || reject.HitCount() != 1 {
		t.Fatalf("actual provider/boolean REJECT fell through to DIRECT: %v", err)
	}
}

func TestManualMatchBooleanDepthAndNodeBudgetsRejectBeforeEvaluation(t *testing.T) {
	for _, deep := range []bool{false, true} {
		t.Run(map[bool]string{false: "wide", true: "deep"}[deep], func(t *testing.T) {
			manualMatchFixture(t)
			payload := "(" + strings.Repeat("(DOMAIN,other.example),", 64) + "(DOMAIN,www.manual.example))"
			kind := "OR"
			if deep {
				child := "(DOMAIN,www.manual.example)"
				for i := 0; i < 10; i++ {
					child = "(NOT,(" + child + "))"
				}
				kind, payload = "NOT", "("+child+")"
			}
			rule := RW.NewRuleWrapper(manualParsedRule(t, kind, payload, "DIRECT"))
			UpdateRules([]C.Rule{rule, RC.NewMatch("AUTO")}, nil, nil)
			_, err := MatchManualTarget(context.Background(), &C.Metadata{Type: C.INNER, NetWork: C.TCP, Host: "www.manual.example", DstPort: 443}, nil)
			if !errors.Is(err, ErrManualTargetUnsupported) || rule.HitCount() != 0 {
				t.Fatalf("unbounded boolean predicate was evaluated: %v", err)
			}
		})
	}
}

func TestManualMatchProviderReplacementDuringDNSCannotAdoptNewPublication(t *testing.T) {
	manualMatchFixture(t)
	providers := manualDestinationProviders()
	rule := RW.NewRuleWrapper(manualParsedRule(t, "RULE-SET", "ips", "DIRECT"))
	UpdateRules([]C.Rule{rule, RC.NewMatch("AUTO")}, nil, providers)
	metadata := &C.Metadata{Type: C.INNER, NetWork: C.TCP, Host: "www.manual.example", DstPort: 443}
	_, err := MatchManualTarget(context.Background(), metadata, func() error {
		// This also proves the matcher retains no configuration lock across DNS.
		replacement := manualDestinationProviders()
		UpdateRules([]C.Rule{rule, RC.NewMatch("AUTO")}, nil, replacement)
		metadata.DstIP = netip.MustParseAddr("192.0.2.1")
		return nil
	})
	if !errors.Is(err, ErrManualTargetUnsupported) {
		t.Fatalf("in-flight match adopted a new provider table: %v", err)
	}
}

func TestManualMatchActualProviderRefreshAndABAInvalidateRetainedMatch(t *testing.T) {
	manualMatchFixture(t)
	RP.SetTunnel(Tunnel)
	directory := t.TempDir()
	source, watched := filepath.Join(directory, "source.yaml"), filepath.Join(directory, "provider.yaml")
	first, second := []byte("payload:\n  - '192.0.2.0/24'\n"), []byte("payload:\n  - '198.51.100.0/24'\n")
	if err := os.WriteFile(source, first, 0o600); err != nil {
		t.Fatal(err)
	}
	// The original watcher observes the symlink name; writing its backing file
	// leaves each explicit Update as this test's sole publication operation.
	if err := os.Symlink(source, watched); err != nil {
		t.Fatal(err)
	}
	provider := RP.NewRuleSetProvider("actual-ips", P.IPCIDR, P.YamlRule, 0, resource.NewFileVehicle(watched), nil, nil, R.ParseRule).(*RP.RuleSetProvider)
	t.Cleanup(func() {
		if err := provider.Close(); err != nil {
			t.Error(err)
		}
	})
	if err := provider.Initial(); err != nil {
		t.Fatal(err)
	}
	rule := RW.NewRuleWrapper(manualParsedRule(t, "RULE-SET", "actual-ips", "DIRECT"))
	UpdateRules([]C.Rule{rule, RC.NewMatch("AUTO")}, nil, map[string]P.RuleProvider{"actual-ips": provider})
	metadata := &C.Metadata{Type: C.INNER, NetWork: C.TCP, Host: "www.manual.example", DstIP: netip.MustParseAddr("192.0.2.1"), DstPort: 443}
	matched, err := MatchManualTarget(context.Background(), metadata, nil)
	if err != nil || matched.Resolution.OriginalAdapter != "DIRECT" {
		t.Fatalf("actual loaded file provider was unavailable: %+v %v", matched, err)
	}
	metadata.DstIP = netip.Addr{}
	_, err = MatchManualTarget(context.Background(), metadata, func() error {
		if err := os.WriteFile(source, second, 0o600); err != nil {
			return err
		}
		if err := provider.Update(); err != nil {
			return err
		}
		metadata.DstIP = netip.MustParseAddr("192.0.2.1")
		return nil
	})
	if !errors.Is(err, ErrManualTargetUnsupported) || matched.Current() {
		t.Fatalf("same-object publication during DNS kept old authority: %v", err)
	}
	fresh, err := MatchManualTarget(context.Background(), metadata, nil)
	if err != nil || fresh.Resolution.OriginalAdapter != "AUTO" {
		t.Fatalf("new match did not use actual refreshed content: %+v %v", fresh, err)
	}
	if err := os.WriteFile(source, first, 0o600); err != nil {
		t.Fatal(err)
	}
	if err := provider.Update(); err != nil {
		t.Fatal(err)
	}
	if matched.Current() || fresh.Current() {
		t.Fatal("A -> B -> A provider content revived old publication authority")
	}
	current, err := MatchManualTarget(context.Background(), metadata, nil)
	if err != nil || current.Resolution.OriginalAdapter != "DIRECT" {
		t.Fatalf("new original match did not use restored provider content: %+v %v", current, err)
	}
}
