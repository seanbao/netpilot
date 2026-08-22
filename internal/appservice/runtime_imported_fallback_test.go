package appservice

import (
	"crypto/sha256"
	"encoding/hex"
	"strings"
	"testing"

	"github.com/seanbao/netpilot/internal/importer/clash"
	"github.com/seanbao/netpilot/internal/model"
	"github.com/seanbao/netpilot/internal/routing"
)

func TestImportedMATCHRetainsActualProxyInIssuedSnapshot(t *testing.T) {
	yaml := []byte("mode: rule\nproxies:\n  - name: TargetLabProxy\n    type: http\n    server: 127.0.0.1\n    port: 8080\nrules:\n  - DOMAIN,control.example,DIRECT\n  - MATCH,TargetLabProxy\n")
	profile, _, err := clash.ImportProfile("fallback.yaml", yaml)
	if err != nil {
		t.Fatal(err)
	}
	if rule := profile.Rules[1]; rule.Kind != "MATCH" || rule.Policy != "TargetLabProxy" || rule.Target != "" {
		t.Fatalf("MATCH must parse its second field as the policy, not a target: %#v", rule)
	}
	paths := []model.PathRef{{Type: "direct"}, {Type: "node", Name: "TargetLabProxy"}}
	config := runtimePlanConfig(model.RuntimePolicy{Enabled: true, CandidatePaths: paths}, nil, paths)
	profile.ID = config.ProfileID // The catalogue owns the stable profile ID.
	digest := sha256.Sum256(yaml)
	profile.ContentSHA256 = "sha256:" + hex.EncodeToString(digest[:]) // The content store binds imported bytes.
	config.Profile = profile
	request := model.RuntimePathPlanRequest{RuntimeConfig: config, NowUnixMS: 1_000_000,
		NetworkContext: &model.RuntimeNetworkContextObservation{AndroidNetworkGeneration: 7, Revision: 3, Transport: "wifi", IPv4Available: true, DNSEpoch: 3, RouteEpoch: 3}}
	result, err := BuildRuntimeRoutePlanSnapshot(request)
	if err != nil {
		t.Fatal(err)
	}
	if original := result.Snapshot.DefaultEntry.Constraint.OriginalPath; original.Type != routing.PathTypeNode || original.Name != "TargetLabProxy" {
		t.Fatalf("imported MATCH source differs from actual Mihomo original adapter: %#v; imported=%#v", original, profile.Rules)
	}
}

func TestLegacyMATCHMetadataUsesRawOriginalWithoutReimport(t *testing.T) {
	paths := []model.PathRef{{Type: "direct"}, {Type: "node", Name: "TargetLabProxy"}}
	config := runtimePlanConfig(model.RuntimePolicy{Enabled: true, CandidatePaths: paths}, nil, paths)
	graph, err := routing.BuildPathGraph(config.Profile, 1)
	if err != nil {
		t.Fatal(err)
	}
	for _, rule := range []model.RouteRule{
		{Raw: "MATCH,TargetLabProxy", Kind: "MATCH", Target: "TargetLabProxy"},
		{Kind: "MATCH", Target: "TargetLabProxy"},
		{Raw: "MATCH,TargetLabProxy", Kind: "MATCH", Policy: "TargetLabProxy"},
	} {
		config.Profile.Rules = []model.RouteRule{rule}
		path, kind, err := runtimeSnapshotDefaultPath(graph, config.Profile)
		if err != nil || path.Name != "TargetLabProxy" || kind != routing.RuleResolutionProfileFallback {
			t.Fatalf("legacy metadata original path: %#v %s %v", path, kind, err)
		}
	}
	for _, rule := range []model.RouteRule{
		{Kind: "MATCH"},
		{Raw: "MATCH,", Kind: "MATCH"},
		{Raw: "MATCH,TargetLabProxy", Kind: "MATCH", Policy: "DIRECT"},
		{Raw: "MATCH,missing", Kind: "MATCH", Policy: "missing"},
		{Raw: "MATCH,REJECT", Kind: "MATCH", Policy: "REJECT"},
	} {
		config.Profile.Rules = []model.RouteRule{rule}
		if path, _, err := runtimeSnapshotDefaultPath(graph, config.Profile); err == nil {
			t.Fatalf("missing, conflicting, or non-routable fallback silently accepted: %#v -> %#v", rule, path)
		}
	}
	// A configured reject must never turn into a direct plan due to an empty
	// proxy name comparison, including the older Target-only projection.
	config.Profile.Rules = []model.RouteRule{{Raw: "MATCH,REJECT", Kind: "MATCH", Target: "REJECT"}}
	if _, _, err := runtimeSnapshotDefaultPath(graph, config.Profile); err == nil || !strings.Contains(err.Error(), "REJECT") {
		t.Fatalf("legacy rejection lost: %v", err)
	}
}
