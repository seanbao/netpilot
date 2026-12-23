package mihomo

import (
	"fmt"
	"slices"
	"strings"
	"testing"

	C "github.com/metacubex/mihomo/constant"
	"github.com/metacubex/mihomo/tunnel"
	"github.com/seanbao/netpilot/internal/appservice"
)

// The catalog, group membership, approval and native projection are real.
// No listener or DNS server is needed to verify pre-allocation authority.
const scopedBackupProfile = `mode: rule
proxies:
  - {name: local-proxy, type: socks5, server: 127.0.0.1, port: 9}
  - {name: alternate, type: socks5, server: 127.0.0.1, port: 10}
  - {name: outside, type: socks5, server: 127.0.0.1, port: 11}
proxy-groups:
  - {name: Inner, type: select, proxies: [local-proxy, outside]}
  - {name: Review, type: select, proxies: [Inner, alternate, DIRECT, REJECT]}
rules:
  - DOMAIN,first.example,DIRECT
  - MATCH,DIRECT
`

func scopedBackupFixture(t *testing.T, source, initial string, ordinal uint32, permitProxy bool) (enhancementGrantNativeFixture, *ScopedEnhancementExecution) {
	t.Helper()
	var choices map[string]string
	if initial != "" {
		choices = map[string]string{"Review": initial}
	}
	f := newEnhancementGrantNativeFixtureWithYAML(t, source, choices)
	planning := scopedEnhancementDNSPlanning(t, f)
	config := enhancementGrantNativeConfig(t, f.service, f.profile.ID)
	no := false
	review, err := f.service.PreviewEnhancementRuleGrant(t.Context(), appservice.EnhancementRuleGrantReviewRequest{
		ProfileID: f.profile.ID, ExpectedStateVersion: config.StateVersion, ExpectedConfigurationRevision: config.ConfigurationRevision,
		CatalogIdentitySHA256: f.catalog.Catalog.IdentitySHA256, BindingOrdinal: ordinal,
		Permissions: appservice.EnhancementGrantPermissionIntent{WithinOriginalGroup: &no, OtherGroupNames: []string{"Review"},
			DirectToProxy: &permitProxy, ProxyToDirect: &no, ActiveProbe: &no, Hedge: &no}})
	if err != nil {
		t.Fatal(err)
	}
	lease := scopedEnhancementIssue(t, f, review, 46108)
	s, err := PrepareScopedEnhancementExecution(t.Context(), lease, planning)
	if err != nil {
		t.Fatal(err)
	}
	return f, s
}

func TestScopedBackupMembershipPreservesNestedAndManualSelections(t *testing.T) {
	for _, tc := range []struct {
		name, initial string
		ordinal       uint32
		permitProxy   bool
		want          []string
	}{
		{"match", "alternate", 1, true, []string{"DIRECT", "alternate/Review", "local-proxy/Inner/Review"}},
		{"direct-selected", "DIRECT", 1, true, []string{"DIRECT", "local-proxy/Inner/Review", "alternate/Review"}},
		{"reject-selected", "REJECT", 1, true, []string{"DIRECT", "local-proxy/Inner/Review", "alternate/Review"}},
		{"specific-rule", "alternate", 0, true, []string{"DIRECT", "alternate/Review"}},
		{"direction-denied", "alternate", 1, false, []string{"DIRECT"}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			f, s := scopedBackupFixture(t, scopedBackupProfile, tc.initial, tc.ordinal, tc.permitProxy)
			var got []string
			for i, b := range s.networks["tcp"].branches {
				if b.info.Original != (i == 0) || b.inOriginalGroup || i > 0 && b.info.Direction != "proxy" {
					t.Fatal("incorrect native branch authority", b.info)
				}
				got = append(got, strings.Join(b.execution.NativeChainMetadata().AdapterChain, "/"))
			}
			if !slices.Equal(got, tc.want) || !s.Current() || f.outer.Now() != tc.initial || f.inner.Now() != "local-proxy" {
				t.Fatalf("prepared %q, want %q, selectors %s / %s", got, tc.want, f.outer.Now(), f.inner.Now())
			}
		})
	}
}

func TestScopedBackupMemberOverrideRequiresRealEdgeAndLiveGrant(t *testing.T) {
	_, s := scopedBackupFixture(t, scopedBackupProfile, "Inner", 1, true)
	p, err := projectScopedEnhancementNative(t.Context(), s.native)
	if err != nil {
		t.Fatal(err)
	}
	ids := map[string]string{}
	for id, object := range p.objects {
		ids[object.Name] = id
	}
	prepare := func(member string) bool {
		t.Helper()
		if ids[member] == "" {
			t.Fatal("missing test member", member)
		}
		e, err := tunnel.PrepareRouteScopedExecution(t.Context(), s, s.native.inspection, tunnel.RouteScopedExecutionRequest{
			RootObjectID: ids["DIRECT"], CandidateRootObjectID: ids["Review"], RootMemberObjectID: ids[member], Network: C.TCP, AddressFamily: "any"})
		return err == nil && e != nil
	}
	if !prepare("alternate") || prepare("outside") || prepare("local-proxy") || prepare("DIRECT") || prepare("REJECT") {
		t.Fatal("backup permission must cover only first-edge proxy branches")
	}
	s.retired.Store(true)
	if prepare("alternate") {
		t.Fatal("retired grant retained a backup override")
	}
}

func TestScopedBackupMembersQualifyAutomaticGroupSiblings(t *testing.T) {
	for _, mode := range []string{"url-test", "fallback"} {
		t.Run(mode, func(t *testing.T) {
			source := strings.Replace(scopedBackupProfile, "name: Review, type: select, proxies: [Inner, alternate, DIRECT, REJECT]",
				"name: Review, type: "+mode+", url: http://scope.example/fixture, interval: 0, lazy: true, proxies: [Inner, alternate]", 1)
			_, s := scopedBackupFixture(t, source, "", 1, true)
			var got []string
			for _, b := range s.networks["tcp"].branches {
				got = append(got, strings.Join(b.execution.NativeChainMetadata().AdapterChain, "/"))
			}
			if len(got) != 3 || got[0] != "DIRECT" || !slices.Contains(got, "alternate/Review") || !slices.Contains(got, "local-proxy/Inner/Review") {
				t.Fatalf("unexpected %s projection %q", mode, got)
			}
		})
	}
}

func TestScopedBackupMembersKeepDirectInEveryBoundedWindow(t *testing.T) {
	var extra, names string
	for i := 0; i < 9; i++ {
		extra += fmt.Sprintf("  - {name: extra-%d, type: socks5, server: 127.0.0.1, port: %d}\n", i, 12+i)
		names += fmt.Sprintf(", extra-%d", i)
	}
	source := strings.Replace(scopedBackupProfile, "proxy-groups:", extra+"proxy-groups:", 1)
	source = strings.Replace(source, "alternate, DIRECT", "alternate"+names+", DIRECT", 1)
	f, s := scopedBackupFixture(t, source, "extra-8", 1, true)
	lane := s.networks["tcp"]
	seen := map[string]bool{}
	for _, window := range lane.windows {
		if len(window) < 2 || len(window) > tunnel.MaxRouteScopedTCPAttempts || !window[0].info.Original || window[0].info.Direction != "direct" {
			t.Fatal("missing DIRECT or oversized window")
		}
		for _, branch := range window[1:] {
			if branch.info.Direction != "proxy" || seen[branch.info.Identity] {
				t.Fatal("duplicate or unexpected branch")
			}
			seen[branch.info.Identity] = true
		}
	}
	if len(seen) != 11 || f.outer.Now() != "extra-8" {
		t.Fatalf("expected all 11 approved branches exactly once, got %d", len(seen))
	}
}
