package mihomo

import (
	"net/netip"
	"testing"

	"github.com/metacubex/mihomo/common/ruleauthority"
	"github.com/metacubex/mihomo/component/fakeip"
	C "github.com/metacubex/mihomo/constant"
	"github.com/metacubex/mihomo/dns"
	"github.com/metacubex/mihomo/tunnel"
	"github.com/seanbao/netpilot/internal/routing"
)

func testInstalledTemporaryTargetSelection(t *testing.T, record routing.TemporaryTargetRouteRecord) func() {
	t.Helper()
	a, b, target := record.Authority, record.Authority.Rule, *record.MatchScope.ExactTarget
	r := tunnel.RouteResolution{SchemaVersion: 1, AuthoritySource: ruleauthority.Source{NativeEpoch: a.Source.NativeEpoch,
		RuleRevision: a.Source.RuleRevision, ProxyRevision: a.Source.ProxyRevision}, RuleSpace: b.RuleSpace, RuleIndex: b.RuleIndex,
		RuleIndexKnown: true, RuleFingerprint: b.RuleFingerprint, Kind: tunnel.RouteResolutionKind(b.ResolutionKind), Mode: "rule", Network: string(target.Protocol),
		Host: target.Value, DestinationPort: target.Port, HostSource: "explicit", HostConfidence: "observed",
		OriginalDestinationIP: "183.2.172.177", DestinationIP: "183.2.172.177", OriginalAdapter: routePlanPathTag(b.OriginalPath), MatchedAdapterDisposition: "route"}
	s := selectInstalledRoutePlan(r)
	if s.SelectionKind != "temporary" || s.TemporaryAdmission == nil || s.Adapter != routePlanPathTag(record.SelectedPath) ||
		s.TemporaryRecordID != record.RecordID || s.TemplateIdentitySHA256 != "" || s.TargetScopeIdentity != "" || s.TargetScopeEpoch != 0 || s.TargetEpoch != 0 ||
		s.SecondaryAdapter != "" || len(s.FallbackAdapters) != 0 || s.HedgeDelayMS != 0 {
		t.Fatalf("native selector lost exclusive independent user choice: %+v", s)
	}
	m := &C.Metadata{NetWork: C.TCP, Type: C.TUN, Host: r.Host, DstPort: r.DestinationPort, DstIP: netip.MustParseAddr(r.DestinationIP), DNSMode: C.DNSMapping,
		RouteTargetHostSource: r.HostSource, RouteTargetHostConfidence: r.HostConfidence, RouteTargetOriginalIP: r.OriginalDestinationIP,
		RouteSelectionKind: s.SelectionKind, RouteTemporaryRecordID: s.TemporaryRecordID, RouteTemporaryRecordRevision: s.TemporaryRecordRevision,
		RouteTemporaryExecutionSHA256: s.TemporaryExecutionSHA256, RouteTemporaryRoutesEpoch: s.TemporaryRoutesEpoch, RouteTemporaryAdmission: s.TemporaryAdmission,
		RouteOwnerEpoch: s.OwnerEpoch, RoutePlanIdentity: s.PlanIdentitySHA256, RoutePlanGeneration: s.SnapshotGeneration,
		RouteCatalogIdentitySHA256: s.CatalogIdentitySHA256, RouteAuthorityEpoch: s.NativeEpoch, RouteAuthorityRuleRevision: s.RuleRevision, RouteAuthorityProxyRevision: s.ProxyRevision,
		RouteRuleSpace: b.RuleSpace, RouteRuleIndex: b.RuleIndex, RouteRuleIndexKnown: true, RouteRuleFingerprint: b.RuleFingerprint,
		RouteOriginalAdapter: r.OriginalAdapter, RouteResolutionKind: string(r.Kind), RouteResolutionMode: r.Mode}
	if !s.TemporaryAdmission.Allows(m, s.Adapter) {
		t.Fatal("actual current installed choice rejected before dial")
	}
	pure := m.Pure()
	if pure == m || pure.Host != "" || !s.TemporaryAdmission.Allows(pure, s.Adapter) {
		t.Fatal("Pure lost immutable target or opaque admission")
	}
	for name, change := range map[string]func(*C.Metadata){
		"generation": func(v *C.Metadata) { v.RoutePlanGeneration++ },
		"record":     func(v *C.Metadata) { v.RouteTemporaryRecordRevision++ },
		"epoch":      func(v *C.Metadata) { v.RouteTemporaryRoutesEpoch++ },
		"learning":   func(v *C.Metadata) { v.RouteTargetEpoch++ },
		"host":       func(v *C.Metadata) { v.Host = "another.example" },
		"local":      func(v *C.Metadata) { v.DstIP = netip.MustParseAddr("127.0.0.1") },
		"unknown IP": func(v *C.Metadata) { v.DstIP = netip.Addr{} },
		"port":       func(v *C.Metadata) { v.DstPort++ },
		"transport":  func(v *C.Metadata) { v.NetWork = C.UDP },
	} {
		copy := m.Clone()
		change(copy)
		if s.TemporaryAdmission.Allows(copy, s.Adapter) {
			t.Fatalf("changed %s borrowed temporary execution", name)
		}
	}
	if s.TemporaryAdmission.Allows(m, "REJECT") {
		t.Fatal("guard granted another adapter")
	}
	// A public-looking address inside the actual configured synthetic pool
	// cannot be sent as a real target. Mapping eviction must also retire a saved
	// fake-IP flow even while its record and native owner remain unchanged.
	c := installedRoutePlanSnapshot.Load().temporary
	previousMapper := c.mapper
	defer func() { c.mapper = previousMapper }()
	pool, err := fakeip.New(fakeip.Options{IPNet: netip.MustParsePrefix("183.2.172.0/24"), Size: 16})
	if err != nil {
		t.Fatal(err)
	}
	c.mapper = dns.NewEnhancer(dns.EnhancerConfig{EnhancedMode: C.DNSFakeIP, FakeIPPool: pool})
	if s.TemporaryAdmission.Allows(m, s.Adapter) {
		t.Fatal("configured fake pool treated as actual public destination")
	}
	pool, err = fakeip.New(fakeip.Options{IPNet: netip.MustParsePrefix("198.18.0.0/16"), Size: 16})
	if err != nil {
		t.Fatal(err)
	}
	c.mapper = dns.NewEnhancer(dns.EnhancerConfig{EnhancedMode: C.DNSFakeIP, FakeIPPool: pool})
	fake := m.Clone()
	fake.RouteTargetOriginalIP = pool.Lookup(target.Value).String()
	fake.RouteTargetDestinationIsFakeIP = true
	fake.RouteTargetHostSource, fake.RouteTargetHostConfidence = "fake_ip", "current_mapping"
	if !s.TemporaryAdmission.Allows(fake.Pure(), s.Adapter) {
		t.Fatal("current actual fake-IP mapping rejected")
	}
	if err := pool.FlushFakeIP(); err != nil {
		t.Fatal(err)
	}
	if s.TemporaryAdmission.Allows(fake.Pure(), s.Adapter) {
		t.Fatal("evicted mapping retained temporary admission")
	}
	return func() {
		if s.TemporaryAdmission.Allows(pure, s.Adapter) {
			t.Fatal("revoked installed membership still allows saved Pure handle")
		}
		if next := selectInstalledRoutePlan(r); next.SelectionKind == "temporary" {
			t.Fatal("removed record selected after empty publication")
		}
	}
}
