package appservice

import (
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/seanbao/netpilot/internal/routing"
)

func enhancementQualifiedFixture(t *testing.T) (*Service, *RuntimeEnhancementTargetLearner, *RuntimeEnhancementExecutionLease, RuntimeEnhancementTargetQuery, *enhancementExecutionTestReader, *atomic.Int64, string) {
	t.Helper()
	dir := t.TempDir()
	store, err := newFileStore(dir)
	if err != nil {
		t.Fatal(err)
	}
	svc, _, old, q, reader, clock := enhancementLearningFixtureWithStore(t, store)
	reader.capture.Rules[0].RuleDescriptorKnown = true
	reader.capture.Rules[0].RuleKind, reader.capture.Rules[0].RuleValue = "Domain", "a.example"
	config := runtimeConfigForMutationTest(t, svc, old.Binding().ProfileID)
	if _, err := svc.AdmitRuntimeRouteCatalog(t.Context(), RuntimeCatalogAdmissionRequest{ProfileID: config.ProfileID, ExpectedStateVersion: config.StateVersion,
		ExpectedConfigurationRevision: config.ConfigurationRevision, ExpectedOwnerEpoch: reader.capture.Publication.OwnerEpoch,
		ExpectedArtifactSHA256: reader.capture.Publication.ArtifactSHA256, NowUnixMS: clock.Load()}, reader); err != nil {
		t.Fatal(err)
	}
	request := enhancementCollectionRequest(t, svc, old.Binding().ProfileID)
	request.NetworkContext.StableUnderlaySHA256 = "sha256:" + strings.Repeat("4", 64)
	c, err := svc.prepareRuntimeEnhancementExecutionCollection(t.Context(), request, func() time.Time { return time.UnixMilli(clock.Load()) })
	if err != nil {
		t.Fatal(err)
	}
	l, err := svc.PrepareRuntimeEnhancementTargetLearning(t.Context(), c)
	if err != nil {
		t.Fatal(err)
	}
	q.Candidates[0].SemanticSHA256 = "sha256:" + strings.Repeat("1", 64)
	q.Candidates[1].SemanticSHA256 = "sha256:" + strings.Repeat("2", 64)
	q.BindingOrdinal = 0
	q.RuleFingerprint = reader.capture.Rules[0].RuleFingerprint
	q.RuleSpace = reader.capture.Rules[0].RuleSpace
	q.Target.Identity.Value = "a.example"
	return svc, l, c.Leases()[0], q, reader, clock, dir
}

func TestEnhancementPassiveQualificationPostPersistWithdrawCannotWarmAfterSQLiteReopen(t *testing.T) {
	svc, l, lease, q, reader, clock, dir := enhancementQualifiedFixture(t)
	store := svc.stateStore()
	first := &enhancementNonFlowSettlementWitness{enhancementLearningTestWitness: &enhancementLearningTestWitness{lease: lease, current: true,
		facts: enhancementNonFlowSettlementFacts(lease, q, clock.Add(10), "qualification:first")}}
	if got, err := l.Ingest(t.Context(), []RuntimeEnhancementTargetOutcomeWitness{first}); err != nil || got.Accepted != 1 || first.acknowledgements != 1 {
		t.Fatal(got, err)
	}
	facts := enhancementNonFlowSettlementFacts(lease, q, clock.Add(10), "qualification:withdrawn")
	second := &enhancementNonFlowSettlementWitness{enhancementLearningTestWitness: &enhancementLearningTestWitness{lease: lease, current: true, facts: facts}}
	withdrawn := false
	second.onCurrent = func() {
		if events, _ := enhancementNonFlowRetainedCounts(store, facts.AttemptID); events == 1 {
			withdrawn = true
			second.current = false
		}
	}
	got, err := l.Ingest(t.Context(), []RuntimeEnhancementTargetOutcomeWitness{second})
	if !withdrawn || err == nil || got.Accepted != 0 || second.acknowledgements != 0 {
		t.Fatal("original final-fence withdrawal was not exercised", got, err)
	}
	profile := lease.Binding().ProfileID
	if err := svc.Close(); err != nil {
		t.Fatal(err)
	}
	reopened, err := newFileStore(dir)
	if err != nil {
		t.Fatal(err)
	}
	fresh := newServiceWithStore(reopened)
	t.Cleanup(func() { _ = fresh.Close() })
	now := time.UnixMilli(clock.Load() + 1000)
	enhancementResumeAdmit(t, fresh, profile, reader, now)
	request := enhancementCollectionRequest(t, fresh, profile)
	request.NetworkContext.StableUnderlaySHA256 = "sha256:" + strings.Repeat("4", 64)
	c, err := fresh.prepareRuntimeEnhancementExecutionCollection(t.Context(), request, func() time.Time { return now })
	if err != nil || len(c.Leases()) != 1 {
		t.Fatal(err)
	}
	current, err := fresh.PrepareRuntimeEnhancementTargetLearning(t.Context(), c)
	if err != nil {
		t.Fatal(err)
	}
	q.Candidates[0].Identity = "new/" + q.Candidates[0].Identity
	q.Candidates[1].Identity = "new/" + q.Candidates[1].Identity
	health, ok := current.Read(c.Leases()[0], q, now.UnixMilli())
	if !ok || len(health.Health) != 1 || health.Health[0].Identity != q.Candidates[0].Identity ||
		health.Health[0].Health.State != routing.PathHealthDegraded || health.Health[0].Health.ConsecutiveFailures != 1 ||
		health.Health[0].Health.LastObservedUnixMS != first.facts.ObservedAtUnixMS {
		t.Fatal("only the first, settled failure should survive reopen", health)
	}
}

// These are real Store transactions and final trusted-port witness checks, not
// injected certificates. The second transaction alone is rejected after raw
// diagnostics have reached SQLite.
func TestEnhancementPassiveQualificationSecondWriteFailureDoesNotPublishInMemoryOrAfterReopen(t *testing.T) {
	for _, mode := range []string{"busy", "sqlite_abort"} {
		t.Run(mode, func(t *testing.T) {
			svc, _, oldLease, q, reader, clock, dir := enhancementQualifiedFixture(t)
			store := svc.stateStore()
			profile := oldLease.Binding().ProfileID
			clock.Add(1000)
			reader.valid = false
			native := enhancementResumeAdmit(t, svc, profile, reader, time.UnixMilli(clock.Load()))
			request := enhancementCollectionRequest(t, svc, profile)
			request.NetworkContext.StableUnderlaySHA256 = "sha256:" + strings.Repeat("4", 64)
			collection, err := svc.prepareRuntimeEnhancementExecutionCollection(t.Context(), request, func() time.Time { return time.UnixMilli(clock.Load()) })
			if err != nil || len(collection.Leases()) != 1 || !collection.Leases()[0].private.anchor.ResumedConsent {
				t.Fatal("real fresh session did not resume original consent", err)
			}
			lease := collection.Leases()[0]
			l, err := svc.PrepareRuntimeEnhancementTargetLearning(t.Context(), collection)
			if err != nil {
				t.Fatal(err)
			}
			rows := make([]RuntimeEnhancementTargetOutcomeWitness, 0, 2)
			witnesses := make([]*enhancementNonFlowSettlementWitness, 0, 2)
			for _, id := range []string{"second-write:first", "second-write:second"} {
				w := &enhancementNonFlowSettlementWitness{enhancementLearningTestWitness: &enhancementLearningTestWitness{lease: lease, current: true,
					facts: enhancementNonFlowSettlementFacts(lease, q, clock.Add(10), id)}}
				rows, witnesses = append(rows, w), append(witnesses, w)
			}
			db := store.runtimeHistory.(*sqliteRuntimeHistoryStore).db
			held, injected := false, false
			var injectErr error
			witnesses[0].onCurrent = func() {
				if n, _ := enhancementNonFlowRetainedCounts(store, "second-write:second"); n != 1 || injected {
					return
				}
				injected = true
				if mode == "busy" {
					store.mu.Lock()
					held = true
				} else {
					_, injectErr = db.Exec("CREATE TRIGGER fail_only_qualification BEFORE UPDATE ON core_business_state BEGIN SELECT RAISE(ABORT,'qualification write failed'); END")
				}
			}
			got, ingestErr := l.Ingest(t.Context(), rows)
			if held {
				store.mu.Unlock()
			}
			if mode == "sqlite_abort" && injected {
				_, err = db.Exec("DROP TRIGGER fail_only_qualification")
				if err != nil {
					t.Fatal(err)
				}
			}
			if injectErr != nil || !injected || ingestErr == nil || got.Accepted != 0 || witnesses[0].acknowledgements != 0 || witnesses[1].acknowledgements != 0 {
				t.Fatal("second qualification write failure was not exercised", got, ingestErr, injectErr, injected)
			}
			for _, w := range witnesses {
				if n, _ := enhancementNonFlowRetainedCounts(store, w.facts.AttemptID); n != 1 {
					t.Fatal("first raw transaction was lost", n)
				}
			}
			for _, row := range store.state.RuntimeScopedTargetCache.Entries {
				if row.PassiveQualification != nil {
					t.Fatal("failed second transaction installed proposal")
				}
			}
			if health, ok := l.Read(lease, q, clock.Load()); ok {
				t.Fatal("unpersisted qualification was published by failure withdrawal in the same process", health)
			}
			if err := svc.Close(); err != nil {
				t.Fatal(err)
			}
			reopened, err := newFileStore(dir)
			if err != nil {
				t.Fatal(err)
			}
			fresh := newServiceWithStore(reopened)
			t.Cleanup(func() { _ = fresh.Close() })
			clock.Add(1000)
			enhancementResumeAdmitOwner(t, fresh, profile, native, time.UnixMilli(clock.Load()), "rm1:"+strings.Repeat("a", 32)+":1")
			request = enhancementCollectionRequest(t, fresh, profile)
			request.NetworkContext.StableUnderlaySHA256 = "sha256:" + strings.Repeat("4", 64)
			c, err := fresh.prepareRuntimeEnhancementExecutionCollection(t.Context(), request, func() time.Time { return time.UnixMilli(clock.Load()) })
			if err != nil || len(c.Leases()) != 1 {
				t.Fatal(err)
			}
			current, err := fresh.PrepareRuntimeEnhancementTargetLearning(t.Context(), c)
			if err != nil {
				t.Fatal(err)
			}
			if health, ok := current.Read(c.Leases()[0], q, clock.Load()); ok {
				t.Fatal("raw diagnostics acquired qualification after SQLite reopen", health)
			}
		})
	}
}

func TestEnhancementPassiveQualificationBindsPolicyScopePathsAndExactEvents(t *testing.T) {
	svc, l, lease, q, _, clock, _ := enhancementQualifiedFixture(t)
	t.Cleanup(func() { _ = svc.Close() })
	for _, id := range []string{"bound:first", "bound:second"} {
		w := &enhancementNonFlowSettlementWitness{enhancementLearningTestWitness: &enhancementLearningTestWitness{lease: lease, current: true, facts: enhancementNonFlowSettlementFacts(lease, q, clock.Add(10), id)}}
		if got, err := l.Ingest(t.Context(), []RuntimeEnhancementTargetOutcomeWitness{w}); err != nil || got.Accepted != 1 || w.acknowledgements != 1 {
			t.Fatal(got, err)
		}
	}
	key, ok := l.private.key(lease, q, clock.Load())
	if !ok {
		t.Fatal("key")
	}
	entry := l.private.cache.view.Load().entries[key]
	if _, ok := qualifiedPassiveSnapshot(key, entry); !ok {
		t.Fatal("real final facts did not acquire qualification")
	}
	for _, reason := range []string{"legacy", "key", "candidate", "limits", "scope", "scope_epoch", "paths", "event", "deadline", "proof"} {
		t.Run(reason, func(t *testing.T) {
			stored := cloneRuntimeEnhancementTargetCacheState(runtimeEnhancementTargetCacheStateFromView(l.private.cache.view.Load()))
			changed := newRuntimeEnhancementTargetLearningStore(stored).view.Load().entries[key]
			k := key
			switch reason {
			case "legacy":
				changed.passiveQualification = nil
			case "key":
				k.Target.Value = "other.example"
			case "candidate":
				changed.candidates[0].SemanticSHA256 = "sha256:" + strings.Repeat("9", 64)
			case "limits":
				changed.snapshot.Limits.FailureThreshold = 1
			case "scope":
				changed.snapshot.Scope.DNSContextID = "other"
			case "scope_epoch":
				changed.snapshot.ScopeEpoch++
			case "paths":
				changed.snapshot.Paths[0].GraphGeneration++
			case "event", "deadline":
				for i := range changed.snapshot.Records {
					for j := range changed.snapshot.Records[i].Events {
						if reason == "event" {
							changed.snapshot.Records[i].Events[j].FailureCode = "timeout"
						} else {
							changed.snapshot.Records[i].Events[j].ValidUntilUnixMS++
						}
					}
				}
			case "proof":
				changed.passiveQualification.BindingSHA256 = "sha256:" + strings.Repeat("9", 64)
			}
			if _, ok := qualifiedPassiveSnapshot(k, changed); ok {
				t.Fatal("changed certificate input reused original qualification", reason)
			}
		})
	}
	// An unqualified later observation/read does not grant a more recent cohort.
	changed := entry
	changed.snapshot.ObservedAtUnixMS += 100
	if _, ok := qualifiedPassiveSnapshot(key, changed); !ok || changed.passiveQualification.ObservedAtUnixMS != entry.passiveQualification.ObservedAtUnixMS {
		t.Fatal("diagnostic time renewed or erased historical qualification")
	}
}
