package mihomo

import (
	"context"
	"testing"

	"github.com/metacubex/mihomo/adapter"
	"github.com/metacubex/mihomo/adapter/outbound"
	OG "github.com/metacubex/mihomo/adapter/outboundgroup"
	C "github.com/metacubex/mihomo/constant"
	P "github.com/metacubex/mihomo/constant/provider"
	R "github.com/metacubex/mihomo/rules"
	RC "github.com/metacubex/mihomo/rules/common"
	RP "github.com/metacubex/mihomo/rules/provider"
	RW "github.com/metacubex/mihomo/rules/wrapper"
	"github.com/metacubex/mihomo/tunnel"
	"github.com/seanbao/netpilot/internal/routing"
	"github.com/seanbao/netpilot/internal/rulerepair"
)

const projectionHash = "sha256:aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa"

func projectionRuntime(t *testing.T) {
	t.Helper()
	oldRules, oldRuleProviders, oldProxies, oldProviders, oldMode := tunnel.Rules(), tunnel.RuleProviders(), tunnel.Proxies(), tunnel.Providers(), tunnel.Mode()
	t.Cleanup(func() {
		tunnel.UpdateRules(oldRules, nil, oldRuleProviders)
		tunnel.UpdateProxies(oldProxies, oldProviders)
		tunnel.SetMode(oldMode)
	})
	tunnel.SetMode(tunnel.Rule)
	tunnel.UpdateProxies(map[string]C.Proxy{"DIRECT": adapter.NewProxy(outbound.NewDirect())}, nil)
}
func captureProjection(t *testing.T) *ruleRepairProjection {
	t.Helper()
	p, err := captureRuleRepairProjection("profile", projectionHash, projectionHash)
	if err != nil {
		t.Fatal(err)
	}
	return p
}
func projectionContext(p *ruleRepairProjection) rulerepair.Context {
	return rulerepair.Context{SnapshotIdentity: p.snapshot.Identity(), OwnerEpoch: "owner", NetworkContextID: "network", DNSContextID: "dns"}
}
func projectionTarget() rulerepair.Target {
	return rulerepair.Target{Identity: routing.TargetIdentity{Kind: routing.TargetDomain, Value: "download.example.test", Port: 443, Protocol: routing.TargetTCP, Family: routing.TargetFamilyAny}, Address: "192.0.2.1"}
}

func TestRuleRepairProjectionActualOrderAndCompound(t *testing.T) {
	projectionRuntime(t)
	compound, err := R.ParseRule("AND", "((DOMAIN-SUFFIX,example.test),(DST-PORT,443))", "DIRECT", nil, nil)
	if err != nil {
		t.Fatal(err)
	}
	tunnel.UpdateRules([]C.Rule{RC.NewDomain("download.example.test", "DIRECT"), compound, RC.NewMatch("DIRECT")}, nil, nil)
	p := captureProjection(t)
	input := p.snapshot.Input()
	if input.Rules[1].Predicate.Kind != "all" || len(input.Rules[1].Predicate.Children) != 2 {
		t.Fatalf("compound was reparsed/flattened: %+v", input.Rules[1])
	}
	a, err := p.snapshot.AnalyzePriority(projectionContext(p), projectionTarget(), 0, input.Rules[0].Fingerprint)
	if err != nil {
		t.Fatal(err)
	}
	if !a.Complete || len(a.Later) != 2 || a.Later[0].Index != 1 || a.Later[0].PredicateResult != rulerepair.Matches {
		t.Fatalf("actual order lost: %+v", a)
	}
	// Existing v1 facts can identify the native rule but not its historic revision.
	resolution := tunnel.RouteResolution{SchemaVersion: 1, Mode: "rule", Kind: tunnel.RouteResolutionConcreteRule, RuleType: "Domain", OriginalAdapter: "DIRECT", RuleFingerprint: input.Rules[0].Fingerprint}
	association := p.associateRuleHit(resolution)
	if association.Status != "rule_identity_only" || association.RepairEligible || len(association.CandidateIndices) != 1 {
		t.Fatalf("fabricated repair binding: %+v", association)
	}
	actual, err := tunnel.MatchManualTarget(context.Background(), &C.Metadata{Type: C.INNER, NetWork: C.TCP, Host: "download.example.test", DstPort: 443}, nil)
	if err != nil || actual.Resolution.RuleFingerprint != resolution.RuleFingerprint {
		t.Fatalf("projection fingerprint differs from actual native match: %+v %v", actual, err)
	}
	tunnel.UpdateRules([]C.Rule{compound, RC.NewDomain("download.example.test", "DIRECT"), RC.NewMatch("DIRECT")}, nil, nil)
	if p.currentNativeDefinitions() {
		t.Fatal("rule reorder did not revoke captured definition")
	}
}

func TestRuleRepairProjectionNOTORAndDisabled(t *testing.T) {
	projectionRuntime(t)
	for _, sample := range []struct{ kind, payload string }{{"OR", "((DOMAIN,elsewhere.test),(DST-PORT,443))"}, {"NOT", "((DOMAIN,elsewhere.test))"}} {
		compound, err := R.ParseRule(sample.kind, sample.payload, "DIRECT", nil, nil)
		if err != nil {
			t.Fatal(err)
		}
		disabled := RW.NewRuleWrapper(RC.NewMatch("DIRECT"))
		disabled.SetDisabled(true)
		tunnel.UpdateRules([]C.Rule{RC.NewDomain("download.example.test", "DIRECT"), compound, disabled, RC.NewMatch("DIRECT")}, nil, nil)
		p := captureProjection(t)
		a, err := p.snapshot.AnalyzePriority(projectionContext(p), projectionTarget(), 0, p.snapshot.Input().Rules[0].Fingerprint)
		if err != nil || !a.Complete || a.Later[0].PredicateResult != rulerepair.Matches || a.Later[1].PredicateResult != rulerepair.DoesNotMatch {
			t.Fatalf("compound/disabled semantics: %+v %v", a, err)
		}
		disabled.SetDisabled(false)
		if p.currentNativeDefinitions() {
			t.Fatal("enabled flag did not invalidate inspection")
		}
	}
}

func TestRuleRepairProjectionNormalGroupKeepsPredicateWithoutClaimingFinalNodeOrAuthority(t *testing.T) {
	projectionRuntime(t)
	direct := adapter.NewProxy(outbound.NewDirect())
	group, err := OG.NewSelector(OG.GroupCommonOption{Name: "Proxy"}, OG.SelectorOption{}, direct, nil)
	if err != nil {
		t.Fatal(err)
	}
	tunnel.UpdateProxies(map[string]C.Proxy{"DIRECT": direct, "Proxy": adapter.NewProxy(group)}, nil)
	tunnel.UpdateRules([]C.Rule{RC.NewDomain("download.example.test", "DIRECT"), RC.NewDomainSuffix("example.test", "Proxy"), RC.NewMatch("DIRECT")}, nil, nil)
	p := captureProjection(t)
	rows := p.snapshot.Input().Rules
	native := p.native.Rules[1]
	if rows[1].Disposition != "route" || rows[1].Path != "Proxy" || rows[1].Predicate.Kind != "domain_suffix" {
		t.Fatalf("normal group mislabeled as managed/opaque: %+v", rows[1])
	}
	if !native.AdapterIsGroup || native.AdapterKind != "Selector" || native.SupportsUDPKnown {
		t.Fatalf("group selection was silently frozen: %+v", native)
	}
	a, err := p.snapshot.AnalyzePriority(projectionContext(p), projectionTarget(), 0, rows[0].Fingerprint)
	if err != nil || a.Later[0].PredicateResult != rulerepair.Matches {
		t.Fatalf("known group rule condition became unknown: %+v %v", a, err)
	}
	association := p.associateRuleHit(tunnel.RouteResolution{SchemaVersion: 1, Mode: "rule", Kind: tunnel.RouteResolutionConcreteRule, RuleType: "DomainSuffix", OriginalAdapter: "Proxy", RuleFingerprint: rows[1].Fingerprint})
	if association.Status != "rule_identity_only" || association.RepairEligible {
		t.Fatalf("group identity granted repair authority: %+v", association)
	}
}

func TestRuleRepairProjectionProviderContentAndUnknown(t *testing.T) {
	projectionRuntime(t)
	rule, _ := RP.NewRuleSet("downloads", "DIRECT", false, false)
	provider := RP.NewInlineProvider("downloads", P.Domain, []string{"download.example.test"}, R.ParseRule)
	tunnel.UpdateRules([]C.Rule{RC.NewDomain("download.example.test", "DIRECT"), rule, RC.NewMatch("DIRECT")}, nil, map[string]P.RuleProvider{"downloads": provider})
	p := captureProjection(t)
	input := p.snapshot.Input()
	if len(input.Providers) != 1 || input.Providers[0].ContentRevision == "" {
		t.Fatal("loaded provider content was not versioned")
	}
	a, err := p.snapshot.AnalyzePriority(projectionContext(p), projectionTarget(), 0, input.Rules[0].Fingerprint)
	if err != nil || a.Later[0].PredicateResult != rulerepair.Matches {
		t.Fatalf("provider match: %+v %v", a, err)
	}
	provider.Update() // timestamp change alone is not a content update
	if !p.currentNativeDefinitions() {
		t.Fatal("timestamp invented a content revision")
	}
	replacement := RP.NewInlineProvider("downloads", P.Domain, []string{"other.example.test"}, R.ParseRule)
	tunnel.UpdateRules(tunnel.Rules(), nil, map[string]P.RuleProvider{"downloads": replacement})
	if p.currentNativeDefinitions() {
		t.Fatal("same-name provider replacement kept old revision")
	}
	changed := captureProjection(t)
	if changed.snapshot.Input().Providers[0].ContentRevision == input.Providers[0].ContentRevision {
		t.Fatal("provider content revision ignored real payload")
	}
	tunnel.UpdateRules(tunnel.Rules(), nil, nil)
	unknown := captureProjection(t)
	ua, err := unknown.snapshot.AnalyzePriority(projectionContext(unknown), projectionTarget(), 0, unknown.snapshot.Input().Rules[0].Fingerprint)
	if err != nil || ua.Complete || ua.Later[0].PredicateResult != rulerepair.Unknown {
		t.Fatalf("missing provider treated as empty: %+v %v", ua, err)
	}
}

func TestRuleRepairProjectionUnexplainableAndDuplicates(t *testing.T) {
	projectionRuntime(t)
	noResolve, _ := RC.NewIPCIDR("192.0.2.0/24", "DIRECT", RC.WithIPCIDRNoResolve(true))
	uid, err := R.ParseRule("UID", "10001", "DIRECT", nil, nil)
	if err != nil {
		t.Fatal(err)
	}
	for _, opaque := range []C.Rule{noResolve, uid} {
		tunnel.UpdateRules([]C.Rule{RC.NewDomain("download.example.test", "DIRECT"), opaque, RC.NewMatch("DIRECT")}, nil, nil)
		p := captureProjection(t)
		rows := p.snapshot.Input().Rules
		a, err := p.snapshot.AnalyzePriority(projectionContext(p), projectionTarget(), 0, rows[0].Fingerprint)
		if err != nil || a.Complete || len(a.Later) != 1 || a.Later[0].PredicateResult != rulerepair.Unknown {
			t.Fatalf("opaque rule skipped: %+v %v", a, err)
		}
	}
	rule := RC.NewDomain("download.example.test", "DIRECT")
	tunnel.UpdateRules([]C.Rule{rule, rule, RC.NewMatch("DIRECT")}, nil, nil)
	p := captureProjection(t)
	a := p.associateRuleHit(tunnel.RouteResolution{SchemaVersion: 1, Mode: "rule", Kind: tunnel.RouteResolutionConcreteRule, RuleType: "Domain", OriginalAdapter: "DIRECT", RuleFingerprint: p.snapshot.Input().Rules[0].Fingerprint})
	if a.Status != "ambiguous_rule_identity" || len(a.CandidateIndices) != 2 || a.RepairEligible {
		t.Fatalf("duplicate row guessed: %+v", a)
	}
}
