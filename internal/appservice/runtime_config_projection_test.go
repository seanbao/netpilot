package appservice

import (
	"context"
	"errors"
	"fmt"
	"reflect"
	"runtime"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/seanbao/netpilot/internal/model"
)

func runtimeConfigPreviewFixture(t testing.TB, nodes, rules int) (*Service, *stateStore, *model.Profile) {
	t.Helper()
	var yaml strings.Builder
	yaml.WriteString("proxies:\n")
	for i := range nodes {
		fmt.Fprintf(&yaml, "  - {name: node-%03d, type: http, server: 192.0.2.1, port: %d}\n", i, 8000+i)
	}
	yaml.WriteString("proxy-groups:\n  - name: AUTO\n    type: select\n    proxies:\n")
	for i := range nodes {
		fmt.Fprintf(&yaml, "      - node-%03d\n", i)
	}
	yaml.WriteString("rules:\n")
	for i := range rules - 1 {
		fmt.Fprintf(&yaml, "  - DOMAIN,site-%04d.example,AUTO\n", i)
	}
	yaml.WriteString("  - MATCH,AUTO\n")
	store := newMemoryStore()
	svc := newServiceWithStore(store)
	profile, err := svc.SaveProfile(context.Background(), model.ImportProfileRequest{
		SourceName: "preview.yaml", Content: yaml.String(),
	})
	if err != nil {
		t.Fatal(err)
	}
	return svc, store, profile
}

func TestRuntimeConfigProjectionInvalidatesCommittedMutations(t *testing.T) {
	svc, store, profile := runtimeConfigPreviewFixture(t, 2, 3)
	id := profile.ID
	read := func(profileID string) *model.RuntimeConfig {
		t.Helper()
		return runtimeConfigForMutationTest(t, svc, profileID)
	}
	commit := func(change func(*stateFile)) {
		t.Helper()
		store.mu.Lock()
		err := store.mutateAndSaveLocked(func() { change(&store.state) })
		store.mu.Unlock()
		if err != nil {
			t.Fatal(err)
		}
	}

	before := read(id)
	entry := store.runtimeConfigProjection
	hit := read(id)
	if store.runtimeConfigProjection != entry || !reflect.DeepEqual(before, hit) {
		t.Fatal("same committed profile/version did not reuse its static projection")
	}
	presentation, err := entry.adaptiveRouting()
	if err != nil || presentation.graph.ProfileIdentity.ContentSHA256 != before.Profile.ContentSHA256 {
		t.Fatalf("cached graph = %#v, %v", presentation.graph.ProfileIdentity, err)
	}
	before.AdaptiveRoutingPolicy.CanonicalPolicySHA256 = "changed by caller"
	before.AdaptiveRoutingMigration.State = "changed by caller"
	before.Profile.Nodes[0].Attributes["server"] = "changed by caller"
	before.Profile.ProxyGroups[0].Proxies[0] = "changed by caller"
	before.Profile.Rules[0].Raw = "changed by caller"
	before.AvailablePaths[0].Type = "changed by caller"
	if !reflect.DeepEqual(hit, read(id)) {
		t.Fatal("caller mutation changed data returned by a later cache hit")
	}

	policy := cloneRuntimePolicy(hit.RuntimePolicy)
	policy.LogLevel = "debug"
	upsertRuntimePolicyForTest(t, svc, id, policy)
	if store.runtimeConfigProjection == entry || read(id).RuntimePolicy.LogLevel != "debug" {
		t.Fatal("runtime policy commit did not invalidate the projection")
	}
	for _, tc := range []struct {
		name   string
		change func(*stateFile)
	}{
		{"routing policy bundle", func(state *stateFile) {
			bundle := state.RoutingPolicy[id]
			bundle.PolicySHA256 = "new-canonical-bundle"
			state.RoutingPolicy[id] = bundle
		}},
		{"overlay create", func(state *stateFile) {
			state.RuleOverlays[id] = []model.RuleOverlay{{
				ID: "overlay", Enabled: true, Kind: "DOMAIN", Value: "one.example",
			}}
		}},
		{"overlay edit", func(state *stateFile) { state.RuleOverlays[id][0].Value = "two.example" }},
		{"overlay delete", func(state *stateFile) { delete(state.RuleOverlays, id) }},
		{"application scope save", func(state *stateFile) {
			state.AppVpnScopes[id] = model.AppVpnScope{
				Mode: model.AppVpnScopeInclude, PackageNames: []string{"org.example.browser"},
			}
		}},
		{"application scope clear", func(state *stateFile) { delete(state.AppVpnScopes, id) }},
		{"profile rename", func(state *stateFile) { state.Profiles[id].Profile.SourceName = "renamed.yaml" }},
		{"subscription source", func(state *stateFile) {
			stored := state.Profiles[id]
			stored.Subscription = &model.ProfileSubscriptionMetadata{URL: "https://example.test/subscription"}
			state.Profiles[id] = stored
		}},
		{"subscription remove", func(state *stateFile) {
			stored := state.Profiles[id]
			stored.Subscription = nil
			state.Profiles[id] = stored
		}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			previous := read(id)
			cached := store.runtimeConfigProjection
			commit(tc.change)
			next := read(id)
			want, err := profileConfigurationRevision(store.state, id, store.version.Lineage)
			if err != nil || next.ConfigurationRevision != want ||
				next.ConfigurationRevision == previous.ConfigurationRevision ||
				next.StateVersion.Generation != previous.StateVersion.Generation+1 ||
				store.runtimeConfigProjection == cached {
				t.Fatalf("query revision = %q at %+v, want fresh %q: %v", next.ConfigurationRevision, next.StateVersion, want, err)
			}
		})
	}
	previous := read(id)
	stored := store.state.Profiles[id]
	changed, err := svc.SaveProfile(context.Background(), model.ImportProfileRequest{
		ProfileID: &id, SourceName: stored.Profile.SourceName,
		Content:                      stored.Content + "\n# new profile body\n",
		ExpectedProfileContentSHA256: &stored.Profile.ContentSHA256,
	})
	if err != nil {
		t.Fatal(err)
	}
	if got := read(id); got.Profile.ContentSHA256 != changed.ContentSHA256 ||
		got.Profile.ContentSHA256 == previous.Profile.ContentSHA256 ||
		got.ConfigurationRevision == previous.ConfigurationRevision {
		t.Fatal("replacement profile content did not refresh the projection")
	}

	other, err := svc.SaveProfile(context.Background(), model.ImportProfileRequest{
		SourceName: "other.yaml", Content: stored.Content,
	})
	if err != nil {
		t.Fatal(err)
	}
	if read("").ProfileID != other.ID || read(id).ProfileID != id || read("").ProfileID != other.ID {
		t.Fatal("explicit/active profile reads crossed cache ownership")
	}
	commit(func(state *stateFile) { state.LastProfileID = id })
	if read("").ProfileID != id {
		t.Fatal("active profile selection did not change the projection")
	}
	beforeReset := read(id)
	store.version.Lineage = mustNewStateVersion().Lineage
	afterReset := read(id)
	if afterReset.StateVersion.Lineage == beforeReset.StateVersion.Lineage ||
		afterReset.ConfigurationRevision == beforeReset.ConfigurationRevision {
		t.Fatal("lineage replacement reused the previous projection")
	}
	commit(func(state *stateFile) {
		delete(state.Profiles, id)
		delete(state.RuntimePolicy, id)
		delete(state.RoutingPolicy, id)
		state.LastProfileID = other.ID
	})
	if _, err := svc.RuntimeConfig(context.Background(), model.ListRuntimeConfigRequest{ProfileID: id}); !errors.Is(err, ErrProfileNotFound) {
		t.Fatalf("deleted profile read = %v, want not found", err)
	}
}

func seedRuntimeConfigPreviewEvidence(store *stateStore, id string, now time.Time) {
	provenance := &model.RuntimeEvidenceProvenance{
		ProfileID: id, Producer: model.RuntimeEvidenceProducerRef{OpaqueID: "preview", Generation: 1},
	}
	for i := range maxObservations {
		store.state.Observations[id] = append(store.state.Observations[id], model.RuntimeObservation{
			ID: fmt.Sprintf("history-%04d", i), ProfileID: id, State: "closed",
			Provenance: provenance, Chain: []string{"AUTO", "node-000"},
			ObservedAt: now.Unix() - int64(maxObservations-i), Suspect: i%3 == 0,
		})
	}
	for i := range maxMetricSamples {
		store.state.MetricSamples[id] = append(store.state.MetricSamples[id], model.MetricSample{
			ID: fmt.Sprintf("metric-%04d", i), Provenance: provenance, MatchKind: "MATCH",
			Path: model.PathRef{Type: "direct"}, RecordedAt: now.Unix(), LatencyMS: 120,
			Success: i%2 == 0,
		})
	}
	for i := range maxRuntimeChanges {
		store.state.RuntimeChanges[id] = append(store.state.RuntimeChanges[id], model.RuntimeChange{
			ID:                    fmt.Sprintf("change-%04d", i),
			PreviousMetricSamples: store.state.MetricSamples[id][i : i+1],
		})
	}
}

func TestRuntimeConfigPreviewKeepsOrderTotalsAndFreshEvidenceOnAHit(t *testing.T) {
	svc, store, profile := runtimeConfigPreviewFixture(t, 2, 2)
	id := profile.ID
	now := time.Now()
	seedRuntimeConfigPreviewEvidence(store, id, now)
	policy := store.state.RuntimePolicy[id]
	policy.LogLevel = "info"
	store.state.RuntimePolicy[id] = policy
	rows := store.state.Observations[id]
	rows[0].State = "open"
	rows[0].Suspect = false
	previous := rows[len(rows)-2]
	live := store.liveRuntimeObservationsLocked(id)
	live[runtimeEvidenceIdentityKey(previous.Provenance, previous.ID)] = processRuntimeObservation{
		observation: model.RuntimeObservation{
			ID: previous.ID, ProfileID: id, Provenance: previous.Provenance, ObservedAt: now.Unix() - 1,
		}, seenAt: now.Unix(),
	}
	live["expired"] = processRuntimeObservation{
		observation: model.RuntimeObservation{ID: "expired"}, seenAt: now.Unix() - liveRuntimeObservationTTLSeconds - 1,
	}
	req := model.ListRuntimeConfigRequest{
		ProfileID: id, MaxObservations: 40, MaxMetricSamples: 40, MaxChangeHistory: 20,
	}
	read := func(req model.ListRuntimeConfigRequest) *model.RuntimeConfig {
		t.Helper()
		cfg, err := svc.RuntimeConfig(context.Background(), req)
		if err != nil {
			t.Fatal(err)
		}
		return cfg
	}
	first := read(req)
	entry := store.runtimeConfigProjection
	total := read(model.ListRuntimeConfigRequest{ProfileID: id})
	if len(first.Observations) != 40 || first.ObservationTotal != maxObservations-1 ||
		first.Observations[39].ID != previous.ID || len(first.Observations[39].Chain) != 2 ||
		!reflect.DeepEqual(first.Observations, total.Observations[len(total.Observations)-40:]) ||
		len(first.MetricSamples) != 40 || first.MetricSampleTotal != maxMetricSamples ||
		!reflect.DeepEqual(first.MetricSamples, total.MetricSamples[len(total.MetricSamples)-40:]) ||
		first.ChangeHistoryTotal != maxRuntimeChanges || len(first.ChangeHistory) != 20 ||
		first.ChangeHistory[0].ID != "change-0199" || first.ChangeHistory[19].ID != "change-0180" {
		t.Fatal("preview did not preserve the retained windows, merged order, or total counts")
	}

	first.Observations[39].Chain[0] = "caller mutation"
	first.MetricSamples[0].Provenance.ProfileID = "caller mutation"
	first.ChangeHistory[0].PreviousMetricSamples[0].Provenance.ProfileID = "caller mutation"
	live["new"] = processRuntimeObservation{
		observation: model.RuntimeObservation{ID: "new", ProfileID: id, ObservedAt: now.Unix()},
		seenAt:      now.Unix(),
	}
	fresh := read(req)
	if store.runtimeConfigProjection != entry || fresh.StateVersion != first.StateVersion ||
		fresh.ObservationTotal != maxObservations || fresh.Observations[39].ID != "new" ||
		fresh.Observations[38].Chain[0] != "AUTO" ||
		fresh.MetricSamples[0].Provenance.ProfileID != id ||
		fresh.ChangeHistory[0].PreviousMetricSamples[0].Provenance.ProfileID != id {
		t.Fatal("cache hit reused evidence or exposed mutable evidence aliases")
	}
}

func TestRuntimeConfigProjectionConcurrentReadsAndCommits(t *testing.T) {
	svc, store, profile := runtimeConfigPreviewFixture(t, 3, 10)
	ctx := context.Background()
	req := model.ListRuntimeConfigRequest{ProfileID: profile.ID, MaxObservations: 1}
	var work sync.WaitGroup
	for range 4 {
		work.Go(func() {
			for range 30 {
				config, err := svc.RuntimeConfig(ctx, req)
				if err != nil {
					t.Error(err)
					return
				}
				if config.Profile.SourceName != profile.SourceName ||
					config.AdaptiveRoutingPolicy.OptimizationEnabled != config.RuntimePolicy.Enabled {
					t.Errorf("mixed static config at %+v", config.StateVersion)
					return
				}
				config.Profile.SourceName = "caller mutation"
				config.AdaptiveRoutingPolicy.OptimizationEnabled = false
			}
		})
	}
	for i := range 30 {
		store.mu.Lock()
		err := store.mutateAndSaveLocked(func() {
			policy := store.state.RuntimePolicy[profile.ID]
			policy.Enabled = i%2 == 0
			store.state.RuntimePolicy[profile.ID] = policy
		})
		store.mu.Unlock()
		if err != nil {
			t.Error(err)
			break
		}
	}
	work.Wait()
}

func BenchmarkRuntimeConfigPreview500Nodes2000Rules(b *testing.B) {
	for _, cached := range []bool{false, true} {
		name := "Uncached"
		if cached {
			name = "Cached"
		}
		b.Run(name, func(b *testing.B) {
			svc, store, profile := runtimeConfigPreviewFixture(b, 500, 2000)
			seedRuntimeConfigPreviewEvidence(store, profile.ID, time.Now())
			req := model.ListRuntimeConfigRequest{
				ProfileID: profile.ID, MaxObservations: 40, MaxMetricSamples: 40, MaxChangeHistory: 20,
			}
			ctx := context.Background()
			if _, err := svc.RuntimeConfig(ctx, req); err != nil {
				b.Fatal(err)
			}
			b.ReportAllocs()
			b.ResetTimer()
			for range b.N {
				if !cached {
					store.mu.Lock()
					store.runtimeConfigProjection = nil
					store.mu.Unlock()
				}
				config, err := svc.RuntimeConfig(ctx, req)
				if err != nil {
					b.Fatal(err)
				}
				runtime.KeepAlive(config)
			}
		})
	}
}
