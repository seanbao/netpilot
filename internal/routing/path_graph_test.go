package routing

import (
	"errors"
	"reflect"
	"strings"
	"testing"

	"github.com/seanbao/netpilot/internal/model"
)

const testProfileContentSHA256 = "sha256:aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa"

func TestBuildPathGraphIsCanonicalHierarchicalAndBound(t *testing.T) {
	profile := routingTestProfile()
	graph, err := BuildPathGraph(profile, 17)
	if err != nil {
		t.Fatal(err)
	}

	wantKinds := []PathType{PathTypeDirect, PathTypeProxyGroup, PathTypeStandaloneNode}
	if len(graph.Roots) != len(wantKinds) {
		t.Fatalf("roots = %#v, want DIRECT, one group, and one standalone node", graph.Roots)
	}
	for index, want := range wantKinds {
		if graph.Roots[index].Path.Type != want {
			t.Fatalf("root %d type = %q, want %q", index, graph.Roots[index].Path.Type, want)
		}
		assertBoundToGraph(t, graph, graph.Roots[index].Path)
	}
	if graph.Roots[1].Path.Name != "AUTO" {
		t.Fatalf("group root = %#v", graph.Roots[1])
	}
	wantMembers := []string{"node-a", "node-b"}
	if got := pathNames(graph.Roots[1].Members); !reflect.DeepEqual(got, wantMembers) {
		t.Fatalf("group members = %#v, want %#v", got, wantMembers)
	}
	for _, member := range graph.Roots[1].Members {
		assertBoundToGraph(t, graph, member)
	}
	if graph.Roots[2].Path.Name != "standalone" || len(graph.Roots[2].Members) != 0 {
		t.Fatalf("standalone root = %#v", graph.Roots[2])
	}

	shuffled := routingTestProfile()
	shuffled.Nodes[0], shuffled.Nodes[2] = shuffled.Nodes[2], shuffled.Nodes[0]
	shuffled.ProxyGroups[0].Proxies[0], shuffled.ProxyGroups[0].Proxies[1] =
		shuffled.ProxyGroups[0].Proxies[1], shuffled.ProxyGroups[0].Proxies[0]
	repeated, err := BuildPathGraph(shuffled, 17)
	if err != nil {
		t.Fatal(err)
	}
	firstBytes, err := CanonicalPathGraphBytes(graph)
	if err != nil {
		t.Fatal(err)
	}
	repeatedBytes, err := CanonicalPathGraphBytes(repeated)
	if err != nil {
		t.Fatal(err)
	}
	if string(firstBytes) != string(repeatedBytes) {
		t.Fatalf("canonical graph depends on parser order:\n%s\n%s", firstBytes, repeatedBytes)
	}
	firstHash, err := PathGraphSHA256(graph)
	if err != nil {
		t.Fatal(err)
	}
	repeatedHash, err := PathGraphSHA256(repeated)
	if err != nil {
		t.Fatal(err)
	}
	if firstHash != repeatedHash || !strings.HasPrefix(firstHash, "sha256:") {
		t.Fatalf("graph hashes = %q and %q", firstHash, repeatedHash)
	}
}

func TestBuildPathGraphRejectsInvalidIdentityGenerationAndMembership(t *testing.T) {
	tests := map[string]func(*model.Profile) uint64{
		"zero generation": func(_ *model.Profile) uint64 { return 0 },
		"invalid content hash": func(profile *model.Profile) uint64 {
			profile.ContentSHA256 = "not-a-hash"
			return 1
		},
		"duplicate node": func(profile *model.Profile) uint64 {
			profile.Nodes = append(profile.Nodes, model.Node{DisplayName: "node-a"})
			return 1
		},
		"node group collision": func(profile *model.Profile) uint64 {
			profile.Nodes = append(profile.Nodes, model.Node{DisplayName: "AUTO"})
			return 1
		},
		"unknown member": func(profile *model.Profile) uint64 {
			profile.ProxyGroups[0].Proxies = append(profile.ProxyGroups[0].Proxies, "missing")
			return 1
		},
	}
	for name, mutate := range tests {
		t.Run(name, func(t *testing.T) {
			profile := routingTestProfile()
			generation := mutate(profile)
			if _, err := BuildPathGraph(profile, generation); err == nil {
				t.Fatal("invalid graph input was accepted")
			}
		})
	}
}

func TestBuildPathGraphRejectsProxyGroupMembershipCycles(t *testing.T) {
	profile := routingTestProfile()
	profile.ProxyGroups = []model.ProxyGroup{
		{Name: "A", Proxies: []string{"B"}},
		{Name: "B", Proxies: []string{"A"}},
	}
	if _, err := BuildPathGraph(profile, 2); !errors.Is(err, ErrInvalidPathGraph) {
		t.Fatalf("cycle error = %v, want ErrInvalidPathGraph", err)
	}
}

func TestCanonicalPolicyGenerationFenceRejectsStaleGraphAndPathReferences(t *testing.T) {
	profile := routingTestProfile()
	graph, err := BuildPathGraph(profile, 7)
	if err != nil {
		t.Fatal(err)
	}
	spec, err := CompileCanonicalPolicy(PolicyCompileInput{
		Graph:         graph,
		RuntimePolicy: routingTestRuntimePolicy(profile.ID),
	})
	if err != nil {
		t.Fatal(err)
	}
	newGraph, err := BuildPathGraph(profile, 8)
	if err != nil {
		t.Fatal(err)
	}
	if err := ValidateCanonicalPolicySpec(newGraph, spec); !errors.Is(err, ErrGraphFence) {
		t.Fatalf("stale generation error = %v, want ErrGraphFence", err)
	}

	tampered := spec
	tampered.AllowedPaths = append([]BoundPathRef(nil), spec.AllowedPaths...)
	tampered.AllowedPaths[0].ProfileContentSHA256 =
		"sha256:bbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbb"
	if err := ValidateCanonicalPolicySpec(graph, tampered); !errors.Is(err, ErrGraphFence) {
		t.Fatalf("stale path error = %v, want ErrGraphFence", err)
	}
}

func routingTestProfile() *model.Profile {
	return &model.Profile{
		ID:            "profile-adaptive",
		ContentSHA256: testProfileContentSHA256,
		Nodes: []model.Node{
			{DisplayName: "node-b"},
			{DisplayName: "standalone"},
			{DisplayName: "node-a"},
		},
		ProxyGroups: []model.ProxyGroup{{
			Name:    "AUTO",
			Type:    "url-test",
			Proxies: []string{"node-b", "node-a"},
		}},
	}
}

func routingTestRuntimePolicy(profileID string) model.RuntimePolicy {
	return model.RuntimePolicy{
		ProfileID:        profileID,
		Enabled:          true,
		CandidatePaths:   []model.PathRef{{Type: "direct"}, {Type: "proxy_group", Name: "AUTO"}, {Type: "node", Name: "node-a"}, {Type: "node", Name: "standalone"}},
		Strategy:         "balanced",
		CacheTTLSeconds:  604800,
		SuspectThreshold: 2,
		ProbeTimeoutMS:   5000,
		ProbeExpected:    "auto",
		BandwidthBytes:   524288,
	}
}

func assertBoundToGraph(t *testing.T, graph PathGraph, path BoundPathRef) {
	t.Helper()
	if path.ProfileID != graph.ProfileIdentity.ID ||
		path.ProfileContentSHA256 != graph.ProfileIdentity.ContentSHA256 ||
		path.GraphGeneration != graph.Generation {
		t.Fatalf("path is not graph-bound: graph=%#v path=%#v", graph.ProfileIdentity, path)
	}
}

func pathNames(paths []BoundPathRef) []string {
	result := make([]string, len(paths))
	for index, path := range paths {
		result[index] = path.Name
	}
	return result
}
