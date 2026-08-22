package routing

import (
	"bytes"
	"encoding/json"
	"errors"
	"reflect"
	"strings"
	"testing"
)

func routeCatalogTestHash(character string) string { return "sha256:" + strings.Repeat(character, 64) }

func routeCatalogFixture(t testing.TB) (PathGraph, CanonicalPolicySpec, RouteCatalog) {
	t.Helper()
	graph, policy := rankFixture(t, "balanced", 241)
	policy.AdaptiveScope = AdaptiveScopeAllRules
	direct := findBoundPath(t, policy.AllowedPaths, PathTypeDirect, "")
	group := findBoundPath(t, policy.AllowedPaths, PathTypeProxyGroup, "AUTO")
	node := findBoundPath(t, policy.AllowedPaths, PathTypeNode, "standalone")
	catalog, err := BuildRouteCatalog(RouteCatalogBuildInput{
		Graph: graph, Complete: true, RuleObjectCount: 4, Source: RouteCatalogSource{
			Profile: graph.ProfileIdentity, ConfigurationRevision: routeCatalogTestHash("a"),
			OwnerEpoch: "rm1:" + strings.Repeat("b", 32) + ":1", ArtifactSHA256: routeCatalogTestHash("c"),
			RuleRevision: routeCatalogTestHash("d"), ProxyRevision: routeCatalogTestHash("e"), NativeEpoch: 2,
		}, Rules: []RouteCatalogRule{
			{RuleSpace: "sub:下载", RuleIndex: 0, RuleFingerprint: routeCatalogTestHash("3"), ResolutionKind: RuleResolutionConcreteRule,
				ActualAdapter: "standalone", OriginalPath: &node, Disposition: RouteCatalogRoute, Dependencies: []RouteCatalogDependency{}},
			{RuleSpace: "main", RuleIndex: 0, RuleFingerprint: routeCatalogTestHash("1"), ResolutionKind: RuleResolutionConcreteRule,
				ActualAdapter: "AUTO", OriginalPath: &group, Disposition: RouteCatalogRoute, Dependencies: []RouteCatalogDependency{
					{Kind: RouteDependencyRuleProvider, Name: "domains", Available: true, Revision: routeCatalogTestHash("4")},
					{Kind: RouteDependencyProxyGroup, Name: "AUTO", Available: true, Revision: routeCatalogTestHash("5")},
				}},
			{RuleSpace: "main", RuleIndex: 1, RuleFingerprint: routeCatalogTestHash("2"), ResolutionKind: RuleResolutionProfileFallback,
				ActualAdapter: "DIRECT", OriginalPath: &direct, Disposition: RouteCatalogRoute, Dependencies: []RouteCatalogDependency{}},
			{RuleSpace: "main", RuleIndex: 2, RuleFingerprint: routeCatalogTestHash("6"), ResolutionKind: RuleResolutionConcreteRule,
				ActualAdapter: "REJECT", Disposition: RouteCatalogReject, Dependencies: []RouteCatalogDependency{}},
		}})
	if err != nil {
		t.Fatal(err)
	}
	return graph, policy, catalog
}

func TestRouteCatalogCanonicalVariantsAndIsolation(t *testing.T) {
	graph, _, fixture := routeCatalogFixture(t)
	input := RouteCatalogBuildInput{Graph: graph, Source: fixture.Source, Complete: true, RuleObjectCount: fixture.RuleObjectCount, Rules: cloneRouteCatalogRules(fixture.Rules)}
	// SUB-RULE retains the outer position with different actual adapters and
	// actual fingerprints; its catalog cannot be collapsed into a leaf row.
	variant := input.Rules[0]
	variant.RuleFingerprint = routeCatalogTestHash("7")
	variant.ActualAdapter = "DIRECT"
	path := *input.Rules[1].OriginalPath
	variant.OriginalPath = &path
	input.Rules = append(input.Rules, variant)
	// An identical rule repeated later in the YAML is a distinct position but
	// may legitimately have the same native fingerprint and binding facts.
	repeated := input.Rules[0]
	repeated.RuleIndex = 5
	input.Rules = append(input.Rules, repeated)
	input.RuleObjectCount++
	catalog, err := BuildRouteCatalog(input)
	if err != nil {
		t.Fatal(err)
	}
	encoded, err := CanonicalRouteCatalogBytes(catalog)
	if err != nil {
		t.Fatal(err)
	}
	parsed, err := ParseCanonicalRouteCatalog(encoded)
	if err != nil || !reflect.DeepEqual(catalog, parsed) {
		t.Fatalf("round trip: %v", err)
	}
	input.Rules[0].OriginalPath.Name = "changed"
	input.Rules[0].Dependencies[0].Name = "changed"
	if err := ValidateRouteCatalog(graph, catalog); err != nil {
		t.Fatalf("caller mutation changed catalog: %v", err)
	}
	parsed.Rules[0].OriginalPath.Name = "changed-again"
	if err := ValidateRouteCatalog(graph, catalog); err != nil {
		t.Fatalf("decoded mutation changed catalog: %v", err)
	}
}

func TestRouteCatalogSourceCanonicalOwnerAndPublication(t *testing.T) {
	_, _, catalog := routeCatalogFixture(t)
	valid := catalog.Source
	for _, owner := range []string{"owner:1", "rm1:" + strings.Repeat("b", 32) + ":0", "rm1:" + strings.Repeat("0", 32) + ":1",
		"rm1:" + strings.Repeat("B", 32) + ":1", "rm1:" + strings.Repeat("b", 32) + ":01", "rm1:" + strings.Repeat("b", 32) + ":+1",
		"rm1:" + strings.Repeat("b", 32) + ":9223372036854775808"} {
		changed := valid
		changed.OwnerEpoch = owner
		if err := ValidateRouteCatalogSource(changed); err == nil {
			t.Fatalf("accepted noncanonical owner %q", owner)
		}
	}
	baseHash, err := RouteCatalogSourceSHA256(valid)
	if err != nil {
		t.Fatal(err)
	}
	changes := []func(*RouteCatalogSource){
		func(s *RouteCatalogSource) { s.NativeEpoch++ },
		func(s *RouteCatalogSource) { s.OwnerEpoch = "rm1:" + strings.Repeat("b", 32) + ":2" },
		func(s *RouteCatalogSource) { s.RuleRevision = routeCatalogTestHash("f") },
		func(s *RouteCatalogSource) { s.ProxyRevision = routeCatalogTestHash("f") },
		func(s *RouteCatalogSource) { s.ConfigurationRevision = routeCatalogTestHash("f") },
		func(s *RouteCatalogSource) { s.ArtifactSHA256 = routeCatalogTestHash("f") },
		func(s *RouteCatalogSource) { s.Profile.ContentSHA256 = routeCatalogTestHash("f") },
	}
	for i, change := range changes {
		changed := valid
		change(&changed)
		hash, err := RouteCatalogSourceSHA256(changed)
		if err != nil || hash == baseHash {
			t.Fatalf("source change %d did not invalidate identity: %v", i, err)
		}
	}
}

func TestRouteCatalogRejectsWrongGraphAndNonRoutableAuthority(t *testing.T) {
	tests := map[string]func(*RouteCatalogBuildInput){
		"foreign-profile":    func(i *RouteCatalogBuildInput) { i.Source.Profile.ID = "other" },
		"foreign-generation": func(i *RouteCatalogBuildInput) { i.Rules[0].OriginalPath.GraphGeneration++ },
		"outside-graph": func(i *RouteCatalogBuildInput) {
			i.Rules[0].ActualAdapter = "missing"
			i.Rules[0].OriginalPath.Name = "missing"
		},
		"wrong-adapter":      func(i *RouteCatalogBuildInput) { i.Rules[0].ActualAdapter = "DIRECT" },
		"route-without-path": func(i *RouteCatalogBuildInput) { i.Rules[0].OriginalPath = nil },
		"reject-with-path":   func(i *RouteCatalogBuildInput) { i.Rules[2].OriginalPath = i.Rules[0].OriginalPath },
		"control-as-route": func(i *RouteCatalogBuildInput) {
			i.Rules[0].ActualAdapter = "PASS"
			i.Rules[0].OriginalPath.Name = "PASS"
		},
		"empty-space":       func(i *RouteCatalogBuildInput) { i.Rules[0].RuleSpace = "" },
		"empty-sub-space":   func(i *RouteCatalogBuildInput) { i.Rules[0].RuleSpace = "sub:" },
		"space-control":     func(i *RouteCatalogBuildInput) { i.Rules[0].RuleSpace = "sub:bad\x00name" },
		"invalid-utf8":      func(i *RouteCatalogBuildInput) { i.Rules[0].ActualAdapter = "bad\xff" },
		"unmatched-row":     func(i *RouteCatalogBuildInput) { i.Rules[0].ResolutionKind = RuleResolutionUnmatched },
		"engine-row":        func(i *RouteCatalogBuildInput) { i.Rules[0].ResolutionKind = RuleResolutionEngineMode },
		"uppercase-hash":    func(i *RouteCatalogBuildInput) { i.Source.RuleRevision = routeCatalogTestHash("A") },
		"zero-native-epoch": func(i *RouteCatalogBuildInput) { i.Source.NativeEpoch = 0 },
		"duplicate-row":     func(i *RouteCatalogBuildInput) { i.Rules = append(i.Rules, i.Rules[0]) },
		"conflicting-outlet": func(i *RouteCatalogBuildInput) {
			r := i.Rules[0]
			r.RuleIndex = 5
			r.ActualAdapter = "DIRECT"
			r.OriginalPath = i.Rules[1].OriginalPath
			i.Rules = append(i.Rules, r)
		},
		"missing-dependency-revision": func(i *RouteCatalogBuildInput) { i.Rules[0].Dependencies[0].Revision = "" },
		"unknown-with-revision":       func(i *RouteCatalogBuildInput) { i.Rules[0].Dependencies[0].Available = false },
		"duplicate-dependency": func(i *RouteCatalogBuildInput) {
			i.Rules[0].Dependencies = append(i.Rules[0].Dependencies, i.Rules[0].Dependencies[0])
		},
		"false-complete":         func(i *RouteCatalogBuildInput) { i.OmittedRuleCount = 1 },
		"unaccounted-incomplete": func(i *RouteCatalogBuildInput) { i.Complete = false },
	}
	for name, change := range tests {
		t.Run(name, func(t *testing.T) {
			graph, _, catalog := routeCatalogFixture(t)
			input := RouteCatalogBuildInput{Graph: graph, Source: catalog.Source, RuleObjectCount: catalog.RuleObjectCount, Rules: catalog.Rules, Complete: true}
			change(&input)
			if _, err := BuildRouteCatalog(input); err == nil {
				t.Fatal("accepted invalid catalog")
			}
		})
	}
}

func TestRouteCatalogExplicitUnknownCoverageAndCapacity(t *testing.T) {
	graph, _, catalog := routeCatalogFixture(t)
	input := RouteCatalogBuildInput{Graph: graph, Source: catalog.Source, RuleObjectCount: catalog.RuleObjectCount, Rules: catalog.Rules, Complete: false, OmittedRuleCount: 12}
	input.Rules[0].Dependencies[0].Available = false
	input.Rules[0].Dependencies[0].Revision = ""
	partial, err := BuildRouteCatalog(input)
	if err != nil || partial.Complete || partial.OmittedRuleCount != 12 || routeCatalogRuleBindable(partial.Rules[0]) {
		t.Fatalf("unknown dependency/coverage was not retained: %v", err)
	}
	input.Rules = make([]RouteCatalogRule, MaxRouteCatalogBindings+1)
	if _, err := BuildRouteCatalog(input); !errors.Is(err, ErrRouteCatalogCapacity) {
		t.Fatalf("oversized input: %v", err)
	}
	input.Rules = make([]RouteCatalogRule, MaxRouteCatalogRules+1)
	for i := range input.Rules {
		input.Rules[i] = catalog.Rules[1]
		input.Rules[i].RuleIndex = uint32(i)
	}
	if _, err := BuildRouteCatalog(input); !errors.Is(err, ErrRouteCatalogCapacity) {
		t.Fatalf("oversized distinct rule objects: %v", err)
	}
	input.Rules = []RouteCatalogRule{catalog.Rules[0]}
	input.Rules[0].Dependencies = make([]RouteCatalogDependency, MaxRouteCatalogDependencies+1)
	if _, err := BuildRouteCatalog(input); !errors.Is(err, ErrRouteCatalogCapacity) {
		t.Fatalf("oversized dependencies: %v", err)
	}
	if _, err := ParseCanonicalRouteCatalog(make([]byte, MaxRouteCatalogBytes+1)); !errors.Is(err, ErrRouteCatalogCapacity) {
		t.Fatalf("oversized JSON: %v", err)
	}
}

func TestRouteCatalogRetainsNativeObjectsWithoutOutputBindings(t *testing.T) {
	graph, _, catalog := routeCatalogFixture(t)
	input := RouteCatalogBuildInput{Graph: graph, Source: catalog.Source, Rules: catalog.Rules,
		Complete: true, RuleObjectCount: catalog.RuleObjectCount + 1}
	// An empty SUB-RULE object is counted by native capture but creates no
	// invented fingerprint, path or output row.
	withEmpty, err := BuildRouteCatalog(input)
	if err != nil || len(withEmpty.Rules) != len(catalog.Rules) || withEmpty.RuleObjectCount != catalog.RuleObjectCount+1 {
		t.Fatalf("lost true native object count: %v", err)
	}
	input.RuleObjectCount = catalog.RuleObjectCount - 1
	if _, err := BuildRouteCatalog(input); err == nil {
		t.Fatal("accepted fewer native objects than exported positions")
	}
}

func TestRouteCatalogParserRejectsAlternateJSONAndTampering(t *testing.T) {
	_, _, catalog := routeCatalogFixture(t)
	encoded, err := CanonicalRouteCatalogBytes(catalog)
	if err != nil {
		t.Fatal(err)
	}
	unknown := append([]byte(`{"unknown":1,`), encoded[1:]...)
	duplicate := append([]byte(`{"schema_version":1,`), encoded[1:]...)
	changed := catalog
	changed.Source.NativeEpoch++
	tampered, _ := json.Marshal(changed)
	for i, invalid := range [][]byte{unknown, duplicate, append(bytes.Clone(encoded), []byte(`{}`)...), append([]byte(" "), encoded...),
		bytes.Replace(encoded, []byte(`"complete":true`), []byte(`"complete":null`), 1), tampered} {
		if _, err := ParseCanonicalRouteCatalog(invalid); err == nil {
			t.Fatalf("accepted alternate or tampered JSON %d", i)
		}
	}
}

func FuzzParseCanonicalRouteCatalog(f *testing.F) {
	_, _, catalog := routeCatalogFixture(f)
	encoded, err := CanonicalRouteCatalogBytes(catalog)
	if err != nil {
		f.Fatal(err)
	}
	f.Add(encoded)
	f.Add([]byte(`{"schema_version":1,"schema_version":1}`))
	f.Fuzz(func(t *testing.T, data []byte) {
		parsed, err := ParseCanonicalRouteCatalog(data)
		if err != nil {
			return
		}
		canonical, err := CanonicalRouteCatalogBytes(parsed)
		if err != nil || !bytes.Equal(data, canonical) {
			t.Fatalf("accepted noncanonical catalog: %v", err)
		}
	})
}
