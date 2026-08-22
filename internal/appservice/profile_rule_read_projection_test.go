package appservice

import (
	"bytes"
	"reflect"
	"strings"
	"testing"
	"time"

	"github.com/seanbao/netpilot/internal/importer/clash"
	"github.com/seanbao/netpilot/internal/model"
)

const legacyRuleProjectionYAML = `proxies:
  - {name: LogicalExit, type: http, server: proxy.example, port: 8080}
  - {name: RegexExit, type: http, server: proxy.example, port: 8081}
  - {name: business, type: http, server: proxy.example, port: 8082}
proxy-groups:
  - {name: SELECT, type: select, proxies: [LogicalExit, RegexExit, business]}
rules:
  - AND,((DOMAIN,example.com),(NETWORK,TCP)),LogicalExit
  - DOMAIN-REGEX,^api[0-9]{1,3}\.example$,RegexExit
  - SUB-RULE,(DOMAIN,sub.example),business
  - MATCH,SELECT
sub-rules:
  business:
    - MATCH,LogicalExit
`

func legacyRuleProjectionForTest(raw string) model.RouteRule {
	parts := strings.Split(raw, ",")
	rule := model.RouteRule{Raw: raw, Kind: strings.TrimSpace(parts[0])}
	if len(parts) > 1 {
		rule.Target = strings.TrimSpace(parts[1])
	}
	if len(parts) > 2 {
		rule.Policy = strings.TrimSpace(parts[2])
	}
	return rule
}

func TestLegacyStoredRuleReadProjectionReopensWithoutRewritingSQLiteOrIdentity(t *testing.T) {
	dir := t.TempDir()
	store, err := newFileStore(dir)
	if err != nil {
		t.Fatal(err)
	}
	svc := newServiceWithStore(store)
	profile, err := svc.SaveProfile(t.Context(), model.ImportProfileRequest{SourceName: "legacy-rules.yaml", Content: legacyRuleProjectionYAML})
	if err != nil {
		t.Fatal(err)
	}
	store.mu.Lock()
	err = store.mutateAndSaveLocked(func() {
		stored := cloneStoredProfile(store.state.Profiles[profile.ID])
		for i, rule := range stored.Profile.Rules {
			stored.Profile.Rules[i] = legacyRuleProjectionForTest(rule.Raw)
		}
		store.state.Profiles[profile.ID] = stored
	})
	store.mu.Unlock()
	if err != nil {
		t.Fatal(err)
	}
	var originalPayload []byte
	if err := store.coreState.history.db.QueryRow("SELECT payload FROM core_business_state WHERE singleton=1").Scan(&originalPayload); err != nil {
		t.Fatal(err)
	}
	if err := svc.Close(); err != nil {
		t.Fatal(err)
	}
	store, err = newFileStore(dir)
	if err != nil {
		t.Fatal(err)
	}
	svc = newServiceWithStore(store)
	t.Cleanup(func() { _ = svc.Close() })
	before, version := cloneStateFile(store.state), store.versionLocked()
	configuration, err := profileConfigurationRevision(before, profile.ID, version.Lineage)
	if err != nil {
		t.Fatal(err)
	}
	readPayload := func() []byte {
		var payload []byte
		if err := store.coreState.history.db.QueryRow("SELECT payload FROM core_business_state WHERE singleton=1").Scan(&payload); err != nil {
			t.Fatal(err)
		}
		return payload
	}
	beforePayload := readPayload()
	if !bytes.Equal(originalPayload, beforePayload) {
		t.Fatal("startup rewrote the stored legacy rule projection")
	}
	compiledBefore, err := svc.CompileProfile(t.Context(), model.CompileProfileRequest{ProfileID: profile.ID})
	if err != nil {
		t.Fatal(err)
	}
	want, _, err := clash.ImportProfile(profile.SourceName, []byte(legacyRuleProjectionYAML))
	if err != nil {
		t.Fatal(err)
	}
	detail, err := svc.GetProfileDetail(t.Context(), model.GetProfileDetailRequest{ProfileID: profile.ID, ExpectedContentSHA256: profile.ContentSHA256, MinimumStateVersion: &version})
	if err != nil {
		t.Fatal(err)
	}
	config, err := svc.RuntimeConfig(t.Context(), model.ListRuntimeConfigRequest{ProfileID: profile.ID})
	if err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(detail.Profile.Rules, want.Rules) || !reflect.DeepEqual(config.Profile.Rules, want.Rules) {
		t.Fatal("reopened detail/runtime still expose obsolete rule fields", detail.Profile.Rules, config.Profile.Rules, want.Rules)
	}
	paths := []model.PathRef{{Type: "node", Name: "LogicalExit"}, {Type: "node", Name: "RegexExit"}}
	if got := runtimeOriginalRuleNodePaths(config.Profile); !reflect.DeepEqual(got, paths) {
		t.Fatal("legacy stored profile lost actual original outlets", got, paths)
	}
	if config.ConfigurationRevision != configuration || detail.StateVersion != version || config.StateVersion != version ||
		!reflect.DeepEqual(before, store.state) || version != store.versionLocked() || !bytes.Equal(beforePayload, readPayload()) {
		t.Fatal("pure derived projection changed SQLite, configuration, policy or source identity")
	}
	compiledAfter, err := svc.CompileProfile(t.Context(), model.CompileProfileRequest{ProfileID: profile.ID})
	if err != nil || compiledAfter.ConfigHash != compiledBefore.ConfigHash || compiledAfter.ConfigYAML != compiledBefore.ConfigYAML {
		t.Fatal("read projection changed the executable raw configuration", err)
	}
	detail.Profile.Rules[0].Policy = "caller mutation"
	if !reflect.DeepEqual(config.Profile.Rules, want.Rules) || !reflect.DeepEqual(before, store.state) {
		t.Fatal("corrected read projection aliases another snapshot or the stored profile")
	}
}

func TestLegacyRuleReadProjectionPreservesCommittedNativeGrantAndCatalogFingerprints(t *testing.T) {
	store, err := newFileStore(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	svc, request, reader, now := enhancementExecutionFixture(t, store)
	_, confirmed := enhancementRuntimeTestConfirm(t, svc, request, now, 864881)
	store.mu.Lock()
	err = store.mutateAndSaveLocked(func() {
		stored := cloneStoredProfile(store.state.Profiles[request.ProfileID])
		for i, rule := range stored.Profile.Rules {
			stored.Profile.Rules[i] = legacyRuleProjectionForTest(rule.Raw)
		}
		store.state.Profiles[request.ProfileID] = stored
	})
	store.mu.Unlock()
	if err != nil {
		t.Fatal(err)
	}
	lease := enhancementExecutionIssue(t, svc, request, confirmed.EnhancementGrant.RecordID, func() time.Time { return now.Add(3 * time.Millisecond) })
	before, version, binding := cloneStateFile(store.state), store.versionLocked(), lease.Binding()
	catalog, capture := store.runtimeCatalogAccepted, reader.capture
	capture.Rules = cloneRuntimeCatalogNativeRules(reader.capture.Rules)
	revision, err := profileConfigurationRevision(before, request.ProfileID, version.Lineage)
	if err != nil {
		t.Fatal(err)
	}
	detail, err := svc.GetProfileDetail(t.Context(), model.GetProfileDetailRequest{ProfileID: request.ProfileID,
		ExpectedContentSHA256: binding.ProfileContentSHA256, MinimumStateVersion: &version})
	if err != nil {
		t.Fatal(err)
	}
	config, err := svc.RuntimeConfig(t.Context(), model.ListRuntimeConfigRequest{ProfileID: request.ProfileID})
	if err != nil {
		t.Fatal(err)
	}
	for _, profile := range []*model.Profile{detail.Profile, config.Profile} {
		last := profile.Rules[len(profile.Rules)-1]
		if last.Kind != "MATCH" || last.Target != "" || last.Policy != "REJECT" {
			t.Fatal("legacy MATCH projection was not repaired in the detached read", last)
		}
	}
	if config.ConfigurationRevision != revision || config.StateVersion != version || detail.StateVersion != version ||
		!reflect.DeepEqual(before, store.state) || store.versionLocked() != version || !reflect.DeepEqual(binding, lease.Binding()) || !lease.Current() ||
		store.runtimeCatalogAccepted != catalog || !reflect.DeepEqual(capture, reader.capture) {
		t.Fatal("derived rule read changed committed grant, current source, native fingerprints or configuration identity")
	}
}

func TestContradictoryRawRuleFieldsCannotAcquireAnOriginalOutlet(t *testing.T) {
	profile, _, err := clash.ImportProfile("conflicting-rules.yaml", []byte(legacyRuleProjectionYAML))
	if err != nil {
		t.Fatal(err)
	}
	profile.Rules[0] = legacyRuleProjectionForTest(profile.Rules[0].Raw)
	profile.Rules[0].Policy = "business" // Neither the original nor current projection.
	profile.Rules[3].Policy = "business" // Contradicts the actual MATCH,SELECT source.
	want := []model.PathRef{{Type: "node", Name: "RegexExit"}}
	if got := runtimeOriginalRuleNodePaths(profile); !reflect.DeepEqual(got, want) {
		t.Fatal("contradictory raw metadata supplied new/default node candidates", got, want)
	}
	projected := projectProfileReadModel(profile, legacyRuleProjectionYAML)
	if projected.Rules[0] != profile.Rules[0] || projected.Rules[3] != profile.Rules[3] {
		t.Fatal("unknown metadata was silently rewritten")
	}
}

func TestLegacyRawRuleMustMatchImmutableYAMLBeforeItCanSupplyAnOutlet(t *testing.T) {
	svc := New()
	profile, err := svc.ImportProfile(t.Context(), model.ImportProfileRequest{SourceName: "source-bound.yaml", Content: legacyRuleProjectionYAML})
	if err != nil {
		t.Fatal(err)
	}
	profile.Rules[0] = legacyRuleProjectionForTest("AND,((DOMAIN,foreign.example),(NETWORK,TCP)),business")
	before := cloneProfile(profile)
	for _, content := range []string{legacyRuleProjectionYAML, legacyRuleProjectionYAML + "\n# wrong content digest\n", "rules: ["} {
		projected := projectProfileReadModel(profile, content)
		if projected.Rules[0] != before.Rules[0] || !reflect.DeepEqual(before, profile) {
			t.Fatal("mismatching raw source was silently repaired or changed the original")
		}
		for _, path := range runtimeOriginalRuleNodePaths(projected) {
			if path.Name == "business" {
				t.Fatal("redundant Raw conflicting with immutable YAML acquired an outlet")
			}
		}
	}
}
