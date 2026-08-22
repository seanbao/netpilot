package appservice

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"reflect"
	"strings"
	"testing"
	"time"

	"github.com/seanbao/netpilot/internal/model"
	"gopkg.in/yaml.v3"
)

// A real explicit desired package-capture instruction changes compiler bytes;
// legacy overlay/history data is retained separately and cannot prepend YAML.
func artifactSnapshotSetScope(t *testing.T, svc *Service, profileID, pkg string, nonce int) (model.StateVersion, error) {
	current, err := svc.GetAppVpnScope(context.Background(), profileID)
	if err != nil {
		return model.StateVersion{}, err
	}
	// Normal typed mutation validation/journal/CAS, not a fake native actor.
	command := mutationRequestForTest(t, time.Now(), nonce, CoreMutationUpdateAppVpnScope, map[string]any{
		"profile_id": profileID, "expected_configuration_revision": current.ConfigurationRevision,
		"scope": map[string]any{"mode": "APP_VPN_SCOPE_MODE_INCLUDE", "package_names": []string{pkg}},
	})
	result, err := svc.ExecuteCoreMutation(context.Background(), command)
	if err != nil || result.State != MutationStateCommitted {
		return model.StateVersion{}, fmt.Errorf("explicit package selection: %v %+v", err, result)
	}
	return result.StateVersion, nil
}

func artifactSnapshotScope(t *testing.T, svc *Service, profileID, pkg string, nonce int) model.StateVersion {
	t.Helper()
	v, err := artifactSnapshotSetScope(t, svc, profileID, pkg, nonce)
	if err != nil {
		t.Fatal(err)
	}
	return v
}

func artifactSnapshotAssertBytes(t *testing.T, config, fullHash, original, pkg string) {
	t.Helper()
	scope, err := ExtractArtifactAppVpnScope(config)
	if err != nil || scope.Mode != model.AppVpnScopeInclude || !reflect.DeepEqual(scope.PackageNames, []string{pkg}) {
		t.Fatal("compiler omitted explicit same-snapshot package scope", scope, err)
	}
	var before, after map[string]any
	if err := yaml.Unmarshal([]byte(original), &before); err != nil {
		t.Fatal(err)
	}
	if err := yaml.Unmarshal([]byte(config), &after); err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(before["rules"], after["rules"]) {
		t.Fatal("artifact changed original first-match rules")
	}
	digest := sha256.Sum256([]byte(config))
	if fullHash != hex.EncodeToString(digest[:]) {
		t.Fatal("artifact full hash does not describe exact compiler bytes")
	}
}

func TestCurrentArtifactSnapshotFixedInstructionHasPublicSourceBoundCollection(t *testing.T) {
	svc, req, reader, admit := runtimeCatalogTestFixture(t)
	original := prepareTunnelArtifactForTest(t, svc, req.ProfileID, req.ExpectedStateVersion)
	rules := append([]RuntimeCatalogNativeRule(nil), reader.capture.Rules...)
	const marker = "current-artifact-fixed.example"
	config, overlayID := createRuleOverlayForTest(t, svc, req.ProfileID, model.RuleOverlay{Enabled: true, Kind: "DOMAIN", Value: marker, FixedPath: &model.PathRef{Type: "direct"}})
	compiled := prepareTunnelArtifactForTest(t, svc, req.ProfileID, config.StateVersion)
	if compiled.ConfigYAML != original.ConfigYAML || compiled.ConfigHash != original.ConfigHash || strings.Contains(compiled.ConfigYAML, marker) {
		t.Fatal("fixed instruction borrowed original YAML first-match authority")
	}
	admit.ExpectedStateVersion, admit.ExpectedConfigurationRevision = config.StateVersion, config.ConfigurationRevision
	accepted, err := svc.AdmitRuntimeRouteCatalog(t.Context(), admit, reader)
	if err != nil {
		t.Fatal(err)
	}
	req.ExpectedStateVersion, req.CatalogIdentitySHA256 = accepted.SourceStateVersion, accepted.Catalog.IdentitySHA256
	plans := runtimeCatalogTestBuild(t, svc, req)
	operations := plans.BaselineSnapshot.CatalogExecution.FixedRouteOperations
	if operations == nil || len(operations.Entries) != 1 || operations.Entries[0].RecordID != overlayID ||
		operations.Entries[0].MatchKey.Value != marker || operations.Entries[0].Path.Type != "direct" || !reflect.DeepEqual(reader.capture.Rules, rules) {
		t.Fatal("explicit post-match source-bound fixed operation disappeared", operations)
	}
}
