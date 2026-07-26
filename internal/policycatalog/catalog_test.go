package policycatalog

import (
	"reflect"
	"regexp"
	"testing"

	"github.com/seanbao/netpilot/internal/model"
)

func TestTemplatesAreStableUniqueAndIsolated(t *testing.T) {
	wantIDs := []string{
		"smart-balanced-v1",
		"low-latency-v1",
		"stable-v1",
		"large-transfer-v1",
		"direct-first-v1",
		"proxy-first-v1",
	}
	templates := Templates()
	if len(templates) != len(wantIDs) {
		t.Fatalf("template count = %d, want %d", len(templates), len(wantIDs))
	}
	for index, template := range templates {
		if template.Ref.ID != wantIDs[index] || template.Ref.Version != CurrentBuiltInPolicyModelVersion {
			t.Fatalf("template %d ref = %#v, want %s@%d", index, template.Ref, wantIDs[index], CurrentBuiltInPolicyModelVersion)
		}
		if template.DisplayOrder != uint32(index+1) ||
			template.DisplayNameKey == "" ||
			template.DescriptionKey == "" ||
			template.IconKey == "" {
			t.Fatalf("template %d metadata is incomplete: %#v", index, template)
		}
	}

	templates[0].Ref.ID = "caller-mutated"
	if repeated := Templates(); repeated[0].Ref.ID != wantIDs[0] {
		t.Fatalf("catalog leaked caller mutation: %#v", repeated[0])
	}
	const wantCatalogSHA256 = "sha256:787b5d9e82dca9a695c377d802a522e350f3e8b9191ca23a706aea5a4866d37c"
	if got := CatalogSHA256(); got != wantCatalogSHA256 {
		t.Fatalf("catalog hash = %q, want frozen golden %q", got, wantCatalogSHA256)
	}
}

func TestAvailablePathsUsesDirectThenCanonicalTypeAndNameOrder(t *testing.T) {
	profile := &model.Profile{
		ProxyGroups: []model.ProxyGroup{
			{Name: "AUTO"},
			{Name: "AUTO"},
			{Name: "SELECT"},
		},
		Nodes: []model.Node{
			{DisplayName: "node-a"},
			{DisplayName: "node-a"},
			{DisplayName: "node-b"},
		},
	}
	want := []model.PathRef{
		{Type: "direct"},
		{Type: "proxy_group", Name: "AUTO"},
		{Type: "proxy_group", Name: "SELECT"},
		{Type: "node", Name: "node-a"},
		{Type: "node", Name: "node-b"},
	}
	if got := AvailablePaths(profile); !reflect.DeepEqual(got, want) {
		t.Fatalf("available paths = %#v, want %#v", got, want)
	}
	profile.ProxyGroups[0], profile.ProxyGroups[2] = profile.ProxyGroups[2], profile.ProxyGroups[0]
	profile.Nodes[0], profile.Nodes[2] = profile.Nodes[2], profile.Nodes[0]
	if got := AvailablePaths(profile); !reflect.DeepEqual(got, want) {
		t.Fatalf("reordered available paths = %#v, want %#v", got, want)
	}
}

func TestResolveBuiltInTemplatesUsesFrozenParameters(t *testing.T) {
	profile := policyTestProfile()
	tests := []struct {
		id        string
		strategy  string
		ttl       int64
		suspect   int
		timeoutMS int
		bandwidth int64
		wantHash  string
	}{
		{"smart-balanced-v1", "balanced", 604800, 2, 5000, 524288, "sha256:53e4d752f3f0aa93d5f59a60aaeeedd228f626f3237fb934984e01952861af22"},
		{"low-latency-v1", "latency_first", 86400, 2, 3000, 131072, "sha256:9e5488ce3f11f7121922e1760743e2e6a2e24af5a8a45ce212b6e56ee1239782"},
		{"stable-v1", "sticky", 604800, 3, 10000, 524288, "sha256:afd70824e0d99fcb51ef2a172c7e32b7cd77dc91e4a2dfaff54a15f9f789c7a0"},
		{"large-transfer-v1", "bandwidth_first", 86400, 2, 10000, 2097152, "sha256:823c6a43a2b046fc86dbd712ca5450e6e950f307ec02fe5c85bba5ba7a3b8add"},
	}
	for _, test := range tests {
		t.Run(test.id, func(t *testing.T) {
			resolution, err := Resolve(profile, model.BuiltInPolicyRef{ID: test.id, Version: 1}, ResolveOptions{})
			if err != nil {
				t.Fatalf("resolve: %v", err)
			}
			if resolution.Compatibility != model.RoutingPolicyCompatibilityApplicable || resolution.Bundle == nil {
				t.Fatalf("resolution = %#v", resolution)
			}
			bundle := resolution.Bundle
			policy := bundle.RuntimePolicy
			if bundle.Mode != model.RoutingPolicyModeBuiltIn || bundle.BuiltIn == nil ||
				bundle.BuiltIn.ID != test.id || bundle.BuiltIn.Version != 1 ||
				bundle.DynamicRulesEnabled == nil || !*bundle.DynamicRulesEnabled ||
				bundle.MigrationState != model.RoutingPolicyMigrationNotRequired ||
				bundle.ResolvedProfileContentSHA256 != profile.ContentSHA256 ||
				policy.ProfileID != profile.ID || !policy.Enabled ||
				policy.Strategy != test.strategy || policy.LogLevel != "error" ||
				policy.CacheTTLSeconds != test.ttl || policy.SuspectThreshold != test.suspect ||
				policy.ProbeTimeoutMS != test.timeoutMS || policy.ProbeExpected != "auto" ||
				policy.BandwidthBytes != test.bandwidth ||
				!reflect.DeepEqual(policy.CandidatePaths, AvailablePaths(profile)) {
				t.Fatalf("bundle = %#v", bundle)
			}
			if !regexp.MustCompile(`^sha256:[0-9a-f]{64}$`).MatchString(bundle.PolicySHA256) {
				t.Fatalf("policy hash = %q", bundle.PolicySHA256)
			}
			if bundle.PolicySHA256 != test.wantHash {
				t.Errorf("policy hash = %q, want frozen golden %q", bundle.PolicySHA256, test.wantHash)
			}
		})
	}
}

func TestDirectAndProxyFirstRequireAnExactProxySelection(t *testing.T) {
	profile := policyTestProfile()
	wantHashes := map[string]string{
		"direct-first-v1": "sha256:7626808bb2160c1d63c16d453626a0ad496aaf8a6b8b3eae8db63d5c62a23c99",
		"proxy-first-v1":  "sha256:b6505e0b155af8fb5457bc412d2221c88d274925795266e4dfe5fa6743d89610",
	}
	for _, id := range []string{"direct-first-v1", "proxy-first-v1"} {
		resolution, err := Resolve(profile, model.BuiltInPolicyRef{ID: id, Version: 1}, ResolveOptions{})
		if err != nil {
			t.Fatalf("resolve %s without selection: %v", id, err)
		}
		if resolution.Compatibility != model.RoutingPolicyCompatibilityNeedsPathSelection ||
			!resolution.RequiresProxyPathSelection || resolution.Bundle != nil || len(resolution.Issues) != 1 {
			t.Fatalf("unselected %s resolution = %#v", id, resolution)
		}

		selected := model.PathRef{Type: "proxy_group", Name: "AUTO"}
		resolved, err := Resolve(
			profile,
			model.BuiltInPolicyRef{ID: id, Version: 1},
			ResolveOptions{SelectedProxyPath: &selected},
		)
		if err != nil {
			t.Fatalf("resolve selected %s: %v", id, err)
		}
		if resolved.Bundle == nil {
			t.Fatalf("selected %s resolution = %#v", id, resolved)
		}
		want := []model.PathRef{{Type: "direct"}, selected}
		if id == "proxy-first-v1" {
			want[0], want[1] = want[1], want[0]
		}
		if !reflect.DeepEqual(resolved.Bundle.RuntimePolicy.CandidatePaths, want) ||
			resolved.Bundle.RuntimePolicy.Strategy != "manual_order" {
			t.Fatalf("selected %s bundle = %#v, want paths %#v", id, resolved.Bundle, want)
		}
		if resolved.Bundle.PolicySHA256 != wantHashes[id] {
			t.Errorf("selected %s policy hash = %q, want frozen golden %q", id, resolved.Bundle.PolicySHA256, wantHashes[id])
		}
	}
}

func TestDirectFirstAutomaticallyUsesTheOnlyProxyPath(t *testing.T) {
	profile := policyTestProfile()
	profile.ProxyGroups = profile.ProxyGroups[:1]
	profile.Nodes = nil
	resolution, err := Resolve(
		profile,
		model.BuiltInPolicyRef{ID: "direct-first-v1", Version: 1},
		ResolveOptions{},
	)
	if err != nil {
		t.Fatalf("resolve: %v", err)
	}
	want := []model.PathRef{{Type: "direct"}, {Type: "proxy_group", Name: "AUTO"}}
	if resolution.Bundle == nil ||
		!reflect.DeepEqual(resolution.Bundle.RuntimePolicy.CandidatePaths, want) ||
		resolution.RequiresProxyPathSelection {
		t.Fatalf("resolution = %#v, want paths %#v", resolution, want)
	}
}

func TestResolutionRejectsUnknownOrCrossProfilePath(t *testing.T) {
	profile := policyTestProfile()
	if _, err := Resolve(profile, model.BuiltInPolicyRef{ID: "unknown-v1", Version: 1}, ResolveOptions{}); err == nil {
		t.Fatal("unknown template succeeded")
	}
	if _, err := Resolve(profile, model.BuiltInPolicyRef{ID: "stable-v1", Version: 3}, ResolveOptions{}); err == nil {
		t.Fatal("unknown template version succeeded")
	}
	missing := model.PathRef{Type: "proxy_group", Name: "MISSING"}
	if _, err := Resolve(
		profile,
		model.BuiltInPolicyRef{ID: "proxy-first-v1", Version: 1},
		ResolveOptions{SelectedProxyPath: &missing},
	); err == nil {
		t.Fatal("unknown selected path succeeded")
	}
}

func TestResolveMigrationTargetKeepsExactLegacyPreferencePath(t *testing.T) {
	profile := policyTestProfile()
	selected := model.PathRef{Type: "proxy_group", Name: "AUTO"}
	legacy, err := Resolve(
		profile,
		model.BuiltInPolicyRef{ID: "proxy-first-v1", Version: LegacyBuiltInPolicyModelVersion},
		ResolveOptions{SelectedProxyPath: &selected},
	)
	if err != nil || legacy.Bundle == nil {
		t.Fatalf("resolve legacy preference: resolution=%#v err=%v", legacy, err)
	}
	target, available, err := ResolveMigrationTarget(profile, *legacy.Bundle)
	if err != nil || !available || target.Bundle == nil || target.Bundle.BuiltIn == nil {
		t.Fatalf("resolve migration target: resolution=%#v available=%t err=%v", target, available, err)
	}
	if target.Bundle.BuiltIn.Version != CurrentBuiltInPolicyModelVersion ||
		target.SelectedProxyPath == nil || *target.SelectedProxyPath != selected ||
		!reflect.DeepEqual(
			target.Bundle.RuntimePolicy.CandidatePaths,
			legacy.Bundle.RuntimePolicy.CandidatePaths,
		) {
		t.Fatalf("migration target changed preference behavior: legacy=%#v target=%#v", legacy, target)
	}
}

func TestPolicyHashBindsProfileContentAndReturnsDeepCopies(t *testing.T) {
	profile := policyTestProfile()
	ref := model.BuiltInPolicyRef{ID: "smart-balanced-v1", Version: 1}
	first, err := Resolve(profile, ref, ResolveOptions{})
	if err != nil {
		t.Fatalf("first resolve: %v", err)
	}
	repeated, err := Resolve(profile, ref, ResolveOptions{})
	if err != nil {
		t.Fatalf("repeated resolve: %v", err)
	}
	if first.Bundle.PolicySHA256 != repeated.Bundle.PolicySHA256 {
		t.Fatalf("deterministic hash changed: %q != %q", first.Bundle.PolicySHA256, repeated.Bundle.PolicySHA256)
	}

	first.Bundle.RuntimePolicy.CandidatePaths[0].Type = "caller-mutated"
	if repeated.Bundle.RuntimePolicy.CandidatePaths[0].Type != "direct" {
		t.Fatalf("resolution leaked candidate path alias: %#v", repeated.Bundle)
	}

	changedID := *profile
	changedID.ID = "profile-other"
	otherID, err := Resolve(&changedID, ref, ResolveOptions{})
	if err != nil {
		t.Fatalf("other ID resolve: %v", err)
	}
	changedContent := *profile
	changedContent.ContentSHA256 = "sha256:bbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbb"
	otherContent, err := Resolve(&changedContent, ref, ResolveOptions{})
	if err != nil {
		t.Fatalf("other content resolve: %v", err)
	}
	if repeated.Bundle.PolicySHA256 == otherID.Bundle.PolicySHA256 ||
		repeated.Bundle.PolicySHA256 == otherContent.Bundle.PolicySHA256 {
		t.Fatal("policy hash was not bound to profile identity and content")
	}
}

func TestResolutionHashIgnoresEquivalentProfileCollectionOrder(t *testing.T) {
	firstProfile := policyTestProfile()
	secondProfile := policyTestProfile()
	secondProfile.ProxyGroups[0], secondProfile.ProxyGroups[1] =
		secondProfile.ProxyGroups[1], secondProfile.ProxyGroups[0]
	first, err := Resolve(firstProfile, model.BuiltInPolicyRef{ID: "stable-v1", Version: 1}, ResolveOptions{})
	if err != nil {
		t.Fatalf("resolve first: %v", err)
	}
	second, err := Resolve(secondProfile, model.BuiltInPolicyRef{ID: "stable-v1", Version: 1}, ResolveOptions{})
	if err != nil {
		t.Fatalf("resolve reordered: %v", err)
	}
	if first.Bundle.PolicySHA256 != second.Bundle.PolicySHA256 ||
		!reflect.DeepEqual(first.Bundle.RuntimePolicy, second.Bundle.RuntimePolicy) {
		t.Fatalf("equivalent reordered Profile changed resolution: %#v / %#v", first.Bundle, second.Bundle)
	}
}

func FuzzResolveBuiltInPolicy(f *testing.F) {
	for _, seed := range []struct {
		id       string
		version  uint32
		group    string
		selected bool
	}{
		{"smart-balanced-v1", 1, "AUTO", false},
		{"direct-first-v1", 1, "Proxy", true},
		{"unknown", 2, "", false},
	} {
		f.Add(seed.id, seed.version, seed.group, seed.selected)
	}
	f.Fuzz(func(t *testing.T, id string, version uint32, group string, selected bool) {
		if len(id) > 128 || len(group) > 512 {
			t.Skip()
		}
		profile := &model.Profile{
			ID:            "profile-fuzz",
			ContentSHA256: "sha256:aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa",
		}
		if group != "" {
			profile.ProxyGroups = []model.ProxyGroup{{Name: group}}
		}
		options := ResolveOptions{}
		if selected && group != "" {
			path := model.PathRef{Type: "proxy_group", Name: group}
			options.SelectedProxyPath = &path
		}
		resolution, err := Resolve(profile, model.BuiltInPolicyRef{ID: id, Version: version}, options)
		if err != nil || resolution.Bundle == nil {
			return
		}
		repeated, repeatErr := Resolve(profile, model.BuiltInPolicyRef{ID: id, Version: version}, options)
		if repeatErr != nil || repeated.Bundle == nil ||
			resolution.Bundle.PolicySHA256 != repeated.Bundle.PolicySHA256 {
			t.Fatalf("successful resolution was not deterministic")
		}
	})
}

func policyTestProfile() *model.Profile {
	return &model.Profile{
		ID:            "profile-a",
		ContentSHA256: "sha256:aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa",
		ProxyGroups: []model.ProxyGroup{
			{Name: "AUTO"},
			{Name: "SELECT"},
		},
		Nodes: []model.Node{{DisplayName: "node-a"}},
	}
}
