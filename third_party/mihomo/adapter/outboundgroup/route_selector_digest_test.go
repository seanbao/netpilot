package outboundgroup

import (
	"crypto/sha256"
	"encoding/hex"
	"sync"
	"testing"

	C "github.com/metacubex/mihomo/constant"
	P "github.com/metacubex/mihomo/constant/provider"
)

func TestRouteSelectorDigestExactSettingsAndLiveMembers(t *testing.T) {
	first, second, pd := routeInspectionFixture(t)
	s, err := NewSelector(GroupCommonOption{Name: "manual", URL: C.DefaultTestURL}, SelectorOption{}, first, []P.ProxyProvider{pd})
	if err != nil {
		t.Fatal(err)
	}
	check := func() C.RouteNativeGroupInspection {
		t.Helper()
		out, err := s.RouteNativeGroupInspection()
		if err != nil {
			t.Fatal(err)
		}
		algorithm := routeGroupAlgorithm{TestURL: s.testUrl, DefaultSelected: s.routeDefaultSelected}
		empty, err := routeInspectionMemberIdentity(s.emptyFallback)
		if err != nil {
			t.Fatal(err)
		}
		want := routeGroupSettingsJSONOracle(s.GroupBase, out, "manual-select", "selector", s.routeDefaultSelected, s.disableUDP, algorithm, empty)
		sum := sha256.Sum256(want)
		if out.SemanticsSHA256 != "sha256:"+hex.EncodeToString(sum[:]) || out.RawSelected != s.selected.Load() {
			t.Fatal("selector digest or live choice disagrees with the original settings schema")
		}
		return out
	}
	initial := check()
	known := s.routeSettingsDigest.Load()
	if known == nil || known.digest != initial.SemanticsSHA256 {
		t.Fatal("default selector settings were not memoized")
	}
	// Equal provider settings can publish completely different live objects.
	s.selected.Store("second")
	s.providers[0] = routeInspectionProvider(t, pd.Name(), P.Inline, []C.Proxy{second})
	next := check()
	if s.routeSettingsDigest.Load() != known || len(next.EffectiveMembers) != 1 || next.EffectiveMembers[0] != second {
		t.Fatal("equal settings must reuse only the digest, not the member projection")
	}
	trap := &routeInspectionTrapProxy{}
	s.providers[0] = routeInspectionProvider(t, pd.Name(), P.Inline, []C.Proxy{trap})
	if _, err := s.RouteNativeGroupInspection(); err == nil || trap.calls != 0 {
		t.Fatal("warm selector accepted or invoked an opaque member")
	}
	s.providers[0] = pd
	s.routeDefaultSelected = "second"
	if check().SemanticsSHA256 == initial.SemanticsSHA256 || s.routeSettingsDigest.Load() == known {
		t.Fatal("configured default did not replace stale settings")
	}
	s.testUrl = ""
	check()
	current := s.routeSettingsDigest.Load()
	s.testUrl = "https://inspection.invalid/check?private=value"
	check()
	if s.routeSettingsDigest.Load() != current {
		t.Fatal("custom test URL was retained")
	}
	s.testUrl = ""
	s.providers = make([]P.ProxyProvider, C.MaxRouteNativeGroupProviders)
	for i := range s.providers {
		s.providers[i] = pd
	}
	check()
	if s.routeSettingsDigest.Load() != current {
		t.Fatal("oversized encoding was retained")
	}
}

func TestRouteSelectorDigestConcurrentIndependentResults(t *testing.T) {
	first, _, pd := routeInspectionFixture(t)
	s, err := NewSelector(GroupCommonOption{Name: "manual"}, SelectorOption{}, first, []P.ProxyProvider{pd})
	if err != nil {
		t.Fatal(err)
	}
	var wg sync.WaitGroup
	for i := 0; i < 8; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			for j := 0; j < 64; j++ {
				out, err := s.RouteNativeGroupInspection()
				if err != nil || out.EffectiveMembers[0] != first || out.Providers[0].Name != pd.Name() {
					t.Error("concurrent inspections returned inconsistent results")
					return
				}
				out.EffectiveMembers[0] = nil
				out.Providers[0].Name = "mutated-copy"
			}
		}()
	}
	wg.Wait()
}
