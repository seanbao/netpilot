package appservice

import (
	"context"
	"reflect"
	"strings"
	"testing"

	"github.com/seanbao/netpilot/internal/model"
	"github.com/seanbao/netpilot/internal/routing"
)

func TestOrdinaryObservationBindingDisabledPreparedSubjectIsPure(t *testing.T) {
	svc, w, _ := newOrdinaryObservationFixture(t, nil)
	store := svc.stateStore()
	before := cloneStateFile(store.state)
	version := store.versionLocked()
	for i := 0; i < 2; i++ {
		if err := svc.ValidateRuntimeOrdinaryObservationBinding(t.Context(), w.source.Profile, w.source.ConfigurationRevision, w.source.Publication.ArtifactSHA256, version); err != nil {
			t.Fatal("independent actually prepared subject rejected with policy disabled", err)
		}
	}
	if store.versionLocked() != version || !reflect.DeepEqual(before, store.state) || store.state.RuntimeTargetLearning != nil || store.scopedEnhancementLearning != nil || len(store.enhancementGrantCommitted) != 0 || store.state.RuntimePolicy[w.source.Profile.ID].Enabled {
		t.Fatal("binding validation created scope/permission/history or changed data version")
	}
}

func TestOrdinaryObservationBindingRejectsForeignMissingAndStaleSubjects(t *testing.T) {
	for _, scenario := range []string{"profile", "content", "config", "artifact", "missing-artifact", "foreign-lineage", "future-minimum", "missing-minimum", "cancelled", "busy"} {
		t.Run(scenario, func(t *testing.T) {
			svc, w, _ := newOrdinaryObservationFixture(t, nil)
			store := svc.stateStore()
			profile, revision, artifact, minimum := w.source.Profile, w.source.ConfigurationRevision, w.source.Publication.ArtifactSHA256, store.versionLocked()
			ctx := t.Context()
			switch scenario {
			case "profile":
				profile.ID = "caller-wanted-profile"
			case "content":
				profile.ContentSHA256 = "sha256:" + strings.Repeat("e", 64)
			case "config":
				revision = "sha256:" + strings.Repeat("e", 64)
			case "artifact":
				artifact = "sha256:" + strings.Repeat("e", 64)
			case "missing-artifact":
				artifact = ""
			case "foreign-lineage":
				minimum.Lineage = "s1:" + strings.Repeat("e", 32)
			case "future-minimum":
				minimum.Generation++
			case "missing-minimum":
				minimum = model.StateVersion{}
			case "cancelled":
				var cancel context.CancelFunc
				ctx, cancel = context.WithCancel(ctx)
				cancel()
			}
			before := cloneStateFile(store.state)
			version := store.versionLocked()
			if scenario == "busy" {
				store.mu.Lock()
			}
			err := svc.ValidateRuntimeOrdinaryObservationBinding(ctx, profile, revision, artifact, minimum)
			if scenario == "busy" {
				store.mu.Unlock()
			}
			if err == nil || store.versionLocked() != version || !reflect.DeepEqual(before, store.state) || store.state.RuntimeTargetLearning != nil {
				t.Fatal("invalid subject acquired binding permission or mutated original state", err)
			}
			// Neither decline nor transient lock contention consumes the real
			// prepared subject. No preparation/source timestamp is renewed here.
			if err := svc.ValidateRuntimeOrdinaryObservationBinding(t.Context(), w.source.Profile, w.source.ConfigurationRevision, w.source.Publication.ArtifactSHA256, version); err != nil {
				t.Fatal("decline consumed original prepared subject", err)
			}
		})
	}
}

func TestOrdinaryObservationBindingSQLiteReopenCannotRestoreCompilerReceipt(t *testing.T) {
	dir := t.TempDir()
	store, err := newFileStore(dir)
	if err != nil {
		t.Fatal(err)
	}
	svc, w, _ := newOrdinaryObservationFixture(t, store)
	version := store.versionLocked()
	if err := svc.ValidateRuntimeOrdinaryObservationBinding(t.Context(), w.source.Profile, w.source.ConfigurationRevision, w.source.Publication.ArtifactSHA256, version); err != nil {
		t.Fatal(err)
	}
	before := cloneStateFile(store.state)
	if err := svc.Close(); err != nil {
		t.Fatal(err)
	}
	loaded, err := newFileStore(dir)
	if err != nil {
		t.Fatal(err)
	}
	fresh := newServiceWithStore(loaded)
	t.Cleanup(func() { _ = fresh.Close() })
	if loaded.versionLocked() != version || len(loaded.runtimeArtifactIssued) != 0 || loaded.runtimeCatalogAccepted != nil {
		t.Fatal("real reopen changed version or revived compiler/catalog capability")
	}
	assertOrdinaryBindingReopenedState(t, before, loaded.state)
	if err := fresh.ValidateRuntimeOrdinaryObservationBinding(t.Context(), w.source.Profile, w.source.ConfigurationRevision, w.source.Publication.ArtifactSHA256, version); err == nil {
		t.Fatal("copied public artifact hash restored private compiler receipt")
	}
	// A real public preparation after reopen is the positive counterpart,
	// without admitting a catalog, enabling policy, or creating a witness.
	config := runtimeConfigForMutationTest(t, fresh, w.source.Profile.ID)
	prepared := prepareTunnelArtifactForTest(t, fresh, config.ProfileID, config.StateVersion)
	if err := fresh.ValidateRuntimeOrdinaryObservationBinding(t.Context(), routing.ProfileIdentity{ID: config.ProfileID, ContentSHA256: config.Profile.ContentSHA256}, config.ConfigurationRevision, "sha256:"+prepared.ConfigHash, config.StateVersion); err != nil {
		t.Fatal("real independent preparation failed to recreate compiler subject", err)
	}
	if loaded.versionLocked() != version || loaded.state.RuntimeTargetLearning != nil || len(loaded.enhancementGrantCommitted) != 0 {
		t.Fatal("preparation or binding validation mutated source/permissions/history")
	}
	assertOrdinaryBindingReopenedState(t, before, loaded.state)
}

func assertOrdinaryBindingReopenedState(t *testing.T, before, after stateFile) {
	t.Helper()
	old, next := cloneStateFile(before), cloneStateFile(after)
	// Exact diagnostics confirmed only these two empty representation changes
	// from importer/SQLite hydration. Nonempty warnings/samples must still be
	// identical; content, refs, history, policy, receipts and all other fields
	// are compared by the final complete-state equality below.
	for id, record := range old.Profiles {
		other, exists := next.Profiles[id]
		if !exists || record.Profile == nil || other.Profile == nil {
			t.Fatal("reopen lost profile")
		}
		if len(record.Profile.Warnings) == 0 || len(other.Profile.Warnings) == 0 {
			if len(record.Profile.Warnings) != 0 || len(other.Profile.Warnings) != 0 {
				t.Fatal("reopen changed nonempty warnings")
			}
			record.Profile.Warnings, other.Profile.Warnings = nil, nil
		}
		old.Profiles[id], next.Profiles[id] = record, other
	}
	for id, samples := range old.MetricSamples {
		if len(samples) == 0 {
			if len(next.MetricSamples[id]) != 0 {
				t.Fatal("reopen created metric samples")
			}
			delete(old.MetricSamples, id)
		}
	}
	for id, samples := range next.MetricSamples {
		if len(samples) == 0 {
			if len(old.MetricSamples[id]) != 0 {
				t.Fatal("reopen lost metric samples")
			}
			delete(next.MetricSamples, id)
		}
	}
	if !reflect.DeepEqual(old, next) {
		t.Fatal("reopen/preparation changed complete persisted state beyond confirmed empty representations")
	}
}

func TestOrdinaryObservationBindingClosedOriginalServiceCannotBind(t *testing.T) {
	svc, w, _ := newOrdinaryObservationFixture(t, nil)
	store := svc.stateStore()
	version := store.versionLocked()
	if err := svc.ValidateRuntimeOrdinaryObservationBinding(t.Context(), w.source.Profile, w.source.ConfigurationRevision, w.source.Publication.ArtifactSHA256, version); err != nil {
		t.Fatal("open genuine prepared subject", err)
	}
	before := cloneStateFile(store.state)
	if err := svc.Close(); err != nil {
		t.Fatal(err)
	}
	if err := svc.ValidateRuntimeOrdinaryObservationBinding(t.Context(), w.source.Profile, w.source.ConfigurationRevision, w.source.Publication.ArtifactSHA256, version); err == nil {
		t.Fatal("closed old Service still authenticated a new binding")
	}
	if store.versionLocked() != version || !reflect.DeepEqual(before, store.state) {
		t.Fatal("closed binding decline changed durable data")
	}
}
