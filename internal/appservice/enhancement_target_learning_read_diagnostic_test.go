package appservice

import (
	"context"
	"encoding/json"
	"errors"
	"reflect"
	"slices"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/seanbao/netpilot/internal/routing"
)

// These controls issue opaque Core leases through the existing public
// Preview/Confirm fixture. Trusted Native-port witnesses and deliberate RAM
// corruption below do not establish actual native socket authority.
type learningReadDiagnosticFixture struct {
	svc     *Service
	learner *RuntimeEnhancementTargetLearner
	lease   *RuntimeEnhancementExecutionLease
	query   RuntimeEnhancementTargetQuery
	reader  *enhancementExecutionTestReader
	clock   *atomic.Int64
}

func newLearningReadDiagnosticFixture(t *testing.T) learningReadDiagnosticFixture {
	t.Helper()
	svc, learner, lease, query, reader, clock := enhancementLearningFixture(t)
	t.Cleanup(func() { _ = svc.Close() })
	enhancementLearningIngest(t, learner, lease, query, clock, "read-diagnostic-exchange", query.Candidates[1].Identity, "two_way", "")
	return learningReadDiagnosticFixture{svc, learner, lease, query, reader, clock}
}

func (f *learningReadDiagnosticFixture) mutateEntry(t *testing.T, edit func(*runtimeEnhancementTargetLearningEntry)) {
	t.Helper()
	key, ok := f.learner.private.key(f.lease, f.query, f.clock.Load())
	if !ok {
		t.Fatal("fixture key")
	}
	old := f.learner.private.cache.view.Load()
	view := *old
	view.entries = make(map[runtimeEnhancementLearningKey]runtimeEnhancementTargetLearningEntry, len(old.entries))
	for key, entry := range old.entries {
		view.entries[key] = entry
	}
	entry := view.entries[key]
	edit(&entry)
	view.entries[key] = entry
	f.learner.private.cache.view.Store(&view)
}

// Preserve the original read behavior as an independent diagnostic parity
// oracle (source backup SHA b54ee1116f684f4bb60e12a719e98e96612f65c330bfe13450c8a126430bafbe).
// It intentionally retains the original combined short-circuit expressions.
func learningReadDiagnosticOriginal(l *RuntimeEnhancementTargetLearner, lease *RuntimeEnhancementExecutionLease, q RuntimeEnhancementTargetQuery, nativeNow int64) (RuntimeEnhancementTargetHealth, bool) {
	if !l.Current() {
		return RuntimeEnhancementTargetHealth{}, false
	}
	p := l.private
	now := p.clock().UnixMilli()
	if nativeNow <= 0 || nativeNow > now || now-nativeNow > 1000 {
		return RuntimeEnhancementTargetHealth{}, false
	}
	key, ok := p.key(lease, q, now)
	if !ok {
		return RuntimeEnhancementTargetHealth{}, false
	}
	view := p.cache.view.Load()
	if view == nil || now < view.observedAt {
		return RuntimeEnhancementTargetHealth{}, false
	}
	entry, ok := view.entries[key]
	if !ok || !entry.nativeAuthenticated || !sameEnhancementLearningCandidates(q.Candidates, entry.candidates) {
		return RuntimeEnhancementTargetHealth{}, false
	}
	evidence, err := runtimeEnhancementTargetEvidenceAt(entry.snapshot, now)
	if err != nil {
		return RuntimeEnhancementTargetHealth{}, false
	}
	base := routing.PathHealthSnapshot{ContextID: p.network.OpaqueID, Paths: []routing.PathHealth{}}
	projected := runtimeEnhancementTargetRankHealth(base, evidence, q.Target.Identity, now)
	result := RuntimeEnhancementTargetHealth{ObservedAtUnixMS: entry.snapshot.ObservedAtUnixMS, ValidUntilUnixMS: projected.ValidUntilUnixMS}
	for _, row := range projected.Paths {
		for i, path := range entry.paths {
			if row.Path == path {
				if scopedTransferCandidateChainWithdrawn(entry, entry.candidates[i].Identity) {
					continue
				}
				if capture, exists := entry.chainCaptures[entry.candidates[i].Identity]; exists && !scopedNativeChainCaptureCurrent(capture) {
					continue
				}
				row.Path = routing.BoundPathRef{}
				result.Health = append(result.Health, routing.ScopedNativeRankHealth{Identity: entry.candidates[i].Identity, Health: row})
				break
			}
		}
	}
	// Keep the pre-optimization independent reductions as a parity oracle.
	if prior, err := runtimeEnhancementTargetEvidenceAt(entry.snapshot, now); err == nil {
		projectUnoptimizedTiming(entry, key.Target, prior, &result, projectProxyTiming)
	}
	if prior, err := runtimeEnhancementTargetEvidenceAt(entry.snapshot, now); err == nil {
		projectUnoptimizedTiming(entry, key.Target, prior, &result, projectResponseTiming)
	}
	p.projectScopedTransfer(entry, now, &result)
	if entry.transfer != nil && result.TransferComparison != nil {
		decision, _ := scopedTransferSelectedComparison(entry.transfer, now)
		result.ComparisonIdentitySHA256 = scopedTransferComparisonIdentity(key, decision, result.TransferComparison)
	}
	result.ChainGuard = p.scopedTransferChainGuard(key, lease, entry, result.ComparisonIdentitySHA256)
	if len(result.Health) == 0 && result.TransferComparison == nil && result.TransferTrialPreference == nil && result.TransferCollectionPreference == nil || result.ValidUntilUnixMS <= now || !l.Current() {
		return RuntimeEnhancementTargetHealth{}, false
	}
	return result, true
}

func TestEnhancementTargetLearningReadDiagnosticPrivateOriginsPreserveReadAndSerialization(t *testing.T) {
	for _, origin := range []string{nativeAuthenticationRawLoad, nativeAuthenticationPostPersistFlowWithdraw} {
		t.Run(origin, func(t *testing.T) {
			f := newLearningReadDiagnosticFixture(t) // Actual accepted A and public consent fixture.
			key, valid := f.learner.private.key(f.lease, f.query, f.clock.Load())
			if !valid {
				t.Fatal("original key unavailable")
			}
			previous := f.learner.private.cache.view.Load()
			view := newRuntimeEnhancementTargetLearningStore(runtimeEnhancementTargetCacheStateFromView(previous)).view.Load()
			if origin == nativeAuthenticationPostPersistFlowWithdraw {
				view = scopedIngestWithdrawnView(previous, previous, map[runtimeEnhancementLearningKey]struct{}{key: {}})
			}
			f.learner.private.cache.view.Store(view)
			var reason string
			got, usable := f.learner.readWithReason(f.lease, f.query, f.clock.Load(), &reason)
			want, originalUsable := learningReadDiagnosticOriginal(f.learner, f.lease, f.query, f.clock.Load())
			if usable || usable != originalUsable || !reflect.DeepEqual(got, want) || reason != "native_unauthenticated_"+origin {
				t.Fatal("production-origin diagnostic changed original read", usable, reason)
			}
			encoded, err := json.Marshal(runtimeEnhancementTargetCacheStateFromView(view))
			if err != nil || strings.Contains(string(encoded), origin) || strings.Contains(string(encoded), "nativeAuthenticationOrigin") {
				t.Fatal("private diagnostic origin entered persisted raw state", err)
			}
			enhancementLearningIngest(t, f.learner, f.lease, f.query, f.clock, "origin-actual-new-exchange", f.query.Candidates[1].Identity, "two_way", "")
			if entry := f.learner.private.cache.view.Load().entries[key]; !entry.nativeAuthenticated || entry.nativeAuthenticationOrigin != "" {
				t.Fatal("actual authenticated Ingest retained stale origin")
			}
		})
	}
	f := newLearningReadDiagnosticFixture(t)
	f.mutateEntry(t, func(entry *runtimeEnhancementTargetLearningEntry) {
		entry.nativeAuthenticated, entry.nativeAuthenticationOrigin = false, "untrusted-model-label"
	}) // Deliberate unknown-model diagnostic, not a production-origin claim.
	var reason string
	if _, usable := f.learner.readWithReason(f.lease, f.query, f.clock.Load(), &reason); usable || reason != "native_unauthenticated" {
		t.Fatal("unknown private origin escaped closed generic fallback", usable, reason)
	}
}

func TestEnhancementTargetLearningReadDiagnosticOriginalParityAndClosedReasons(t *testing.T) {
	cases := []struct {
		name, reason string
		prepare      func(*testing.T, *learningReadDiagnosticFixture, *int64)
	}{
		{name: "positive", reason: "accepted"},
		{name: "native-zero", reason: "native_time", prepare: func(_ *testing.T, _ *learningReadDiagnosticFixture, now *int64) { *now = 0 }},
		{name: "native-future", reason: "native_time", prepare: func(_ *testing.T, _ *learningReadDiagnosticFixture, now *int64) { *now++ }},
		{name: "native-old", reason: "native_time", prepare: func(_ *testing.T, _ *learningReadDiagnosticFixture, now *int64) { *now -= 1001 }},
		{name: "literal-lease", reason: "key_invalid", prepare: func(_ *testing.T, f *learningReadDiagnosticFixture, _ *int64) {
			f.lease = &RuntimeEnhancementExecutionLease{}
		}},
		{name: "changed-dns", reason: "entry_missing", prepare: func(_ *testing.T, f *learningReadDiagnosticFixture, _ *int64) {
			f.query.DNSContextID = "different-native-dns"
		}},
		{name: "changed-candidate", reason: "candidates_changed", prepare: func(_ *testing.T, f *learningReadDiagnosticFixture, _ *int64) {
			f.query.Candidates = slices.Clone(f.query.Candidates)
			f.query.Candidates[1].Identity = "different-native-branch"
		}},
		{name: "model-view-missing", reason: "view_missing", prepare: func(_ *testing.T, f *learningReadDiagnosticFixture, _ *int64) {
			f.learner.private.cache.view.Store(nil)
		}},
		{name: "model-view-clock", reason: "view_time", prepare: func(_ *testing.T, f *learningReadDiagnosticFixture, _ *int64) {
			view := *f.learner.private.cache.view.Load()
			view.observedAt = f.clock.Load() + 1
			f.learner.private.cache.view.Store(&view)
		}},
		{name: "model-unauthenticated", reason: "native_unauthenticated", prepare: func(t *testing.T, f *learningReadDiagnosticFixture, _ *int64) {
			f.mutateEntry(t, func(e *runtimeEnhancementTargetLearningEntry) { e.nativeAuthenticated = false })
		}},
		{name: "model-invalid-evidence", reason: "evidence_declined", prepare: func(t *testing.T, f *learningReadDiagnosticFixture, _ *int64) {
			f.mutateEntry(t, func(e *runtimeEnhancementTargetLearningEntry) { e.snapshot.SchemaVersion++ })
		}},
		{name: "model-no-confirmed-health", reason: "health_empty", prepare: func(t *testing.T, f *learningReadDiagnosticFixture, _ *int64) {
			f.mutateEntry(t, func(e *runtimeEnhancementTargetLearningEntry) { e.snapshot.Records = nil })
		}},
		{name: "model-withdrawn-health", reason: "health_chain_withdrawn", prepare: func(t *testing.T, f *learningReadDiagnosticFixture, _ *int64) {
			f.mutateEntry(t, func(e *runtimeEnhancementTargetLearningEntry) {
				e.chainFence = &runtimeScopedTransferChainFence{}
				for i, candidate := range e.candidates {
					if candidate.Identity == f.query.Candidates[1].Identity {
						e.chainFence.retired.Store(1 << uint(i))
					}
				}
			})
		}},
		{name: "model-native-chain-not-current", reason: "health_chain_not_current", prepare: func(t *testing.T, f *learningReadDiagnosticFixture, _ *int64) {
			custody := scopedChainCustodyForTest(f.query.Candidates[1].Identity, 1)
			custody.current.Store(false)
			f.mutateEntry(t, func(e *runtimeEnhancementTargetLearningEntry) {
				e.chainCaptures = map[string]runtimeScopedNativeChainCapture{f.query.Candidates[1].Identity: {custody: custody, metadata: custody.Metadata()}}
			})
		}},
		{name: "source-declined", reason: "learner_current", prepare: func(_ *testing.T, f *learningReadDiagnosticFixture, _ *int64) {
			f.reader.sourceErr = ErrRuntimeCatalogSource
		}},
		{name: "final-source-declined", reason: "final_current", prepare: func(_ *testing.T, f *learningReadDiagnosticFixture, _ *int64) {
			base := f.reader.sourceCalls.Load()
			f.reader.onSource = func(context.Context) {
				if f.reader.sourceCalls.Load() == base+2 {
					f.reader.sourceErr = errors.New("trusted-port final source declined")
				}
			}
		}},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			for _, diagnostic := range []bool{false, true} {
				f := newLearningReadDiagnosticFixture(t)
				nativeNow := f.clock.Load()
				if tc.prepare != nil {
					tc.prepare(t, &f, &nativeNow)
				}
				callsBefore := f.reader.sourceCalls.Load()
				clock := f.learner.private.clock
				clockCalls := 0
				countClock := func() time.Time { clockCalls++; return clock() }
				f.learner.private.clock = countClock
				f.learner.private.collection.private.clock = countClock
				var got RuntimeEnhancementTargetHealth
				var available bool
				if diagnostic {
					reason := "old-caller-value"
					got, available = f.learner.readWithReason(f.lease, f.query, nativeNow, &reason)
					if reason != tc.reason {
						t.Fatalf("diagnostic got %q want %q", reason, tc.reason)
					}
				} else {
					got, available = learningReadDiagnosticOriginal(f.learner, f.lease, f.query, nativeNow)
				}
				if available != (tc.reason == "accepted") || available && (len(got.Health) != 1 || got.Health[0].Health.State != routing.PathHealthHealthy) || !available && !reflect.DeepEqual(got, RuntimeEnhancementTargetHealth{}) {
					t.Fatal("original result changed", available, got)
				}
				wantSources, wantClocks := int64(1), 3
				if tc.reason == "accepted" || tc.reason == "final_current" {
					wantSources, wantClocks = 2, 5
				}
				if tc.reason == "final_current" {
					wantClocks = 4 // Rejected source skips the original after-source clock.
				}
				if tc.reason == "learner_current" {
					wantClocks = 1
				}
				if sourceCalls := f.reader.sourceCalls.Load() - callsBefore; sourceCalls != wantSources || clockCalls != wantClocks {
					t.Fatalf("diagnostic %v calls sources/clocks %d/%d want %d/%d", diagnostic, sourceCalls, clockCalls, wantSources, wantClocks)
				}
			}
		})
	}
}

func TestEnhancementTargetLearningReadDiagnosticNilAndDetachedResult(t *testing.T) {
	var learner *RuntimeEnhancementTargetLearner
	reason := "old"
	if _, hot := learner.readWithReason(nil, RuntimeEnhancementTargetQuery{}, 1, &reason); hot || reason != "learner_current" {
		t.Fatal("nil learner fabricated authority", hot, reason)
	}
	f := newLearningReadDiagnosticFixture(t)
	originalView := f.learner.private.cache.view.Load()
	version := f.svc.stateStore().versionLocked()
	raw := cloneRuntimeEnhancementTargetCacheState(f.svc.stateStore().state.RuntimeScopedTargetCache)
	health, hot := f.learner.readWithReason(f.lease, f.query, f.clock.Load(), &reason)
	if !hot || reason != "accepted" {
		t.Fatal("positive diagnostic", hot, reason)
	}
	want, hot := f.learner.Read(f.lease, f.query, f.clock.Load())
	if !hot || !reflect.DeepEqual(health, want) {
		t.Fatal("nil diagnostic changed result")
	}
	health.Health[0].Identity = "caller changed"
	health.Health[0].Health.State = routing.PathHealthUnhealthy
	again, hot := f.learner.readWithReason(f.lease, f.query, f.clock.Load(), &reason)
	if !hot || !reflect.DeepEqual(again, want) || f.learner.private.cache.view.Load() != originalView || version != f.svc.stateStore().versionLocked() || !reflect.DeepEqual(raw, f.svc.stateStore().state.RuntimeScopedTargetCache) {
		t.Fatal("diagnostic changed detached result, evidence times or durable state")
	}
}

type learningReadDiagnosticCountingChain struct {
	base                *scopedChainTestCustody
	currentCalls, reads int
}

func (c *learningReadDiagnosticCountingChain) NativeCurrent() bool {
	c.currentCalls++
	return c.base.NativeCurrent()
}

func (c *learningReadDiagnosticCountingChain) Metadata() RuntimeEnhancementTargetNativeChainMetadata {
	c.reads++
	return c.base.Metadata()
}

func TestEnhancementTargetLearningReadDiagnosticChainFiltersKeepOriginalCalls(t *testing.T) {
	for _, scenario := range []string{"current", "all-not-current", "mixed-filter-empty", "partial-health-accepted"} {
		t.Run(scenario, func(t *testing.T) {
			f := newLearningReadDiagnosticFixture(t)
			enhancementLearningIngest(t, f.learner, f.lease, f.query, f.clock, "read-diagnostic-other-exchange", f.query.Candidates[0].Identity, "two_way", "")
			chains := make(map[string]*learningReadDiagnosticCountingChain)
			for _, candidate := range f.query.Candidates {
				chains[candidate.Identity] = &learningReadDiagnosticCountingChain{base: scopedChainCustodyForTest(candidate.Identity, 1)}
			}
			f.mutateEntry(t, func(e *runtimeEnhancementTargetLearningEntry) {
				e.chainCaptures = make(map[string]runtimeScopedNativeChainCapture)
				for id, chain := range chains {
					e.chainCaptures[id] = runtimeScopedNativeChainCapture{custody: chain, metadata: chain.base.Metadata()}
				}
				for i, candidate := range e.candidates {
					if scenario == "all-not-current" || candidate.Identity == f.query.Candidates[1].Identity && scenario != "current" {
						chains[candidate.Identity].base.current.Store(false)
					}
					if scenario == "mixed-filter-empty" && candidate.Identity == f.query.Candidates[0].Identity {
						e.chainFence = &runtimeScopedTransferChainFence{}
						e.chainFence.retired.Store(1 << uint(i))
					}
				}
			})
			expected, available := learningReadDiagnosticOriginal(f.learner, f.lease, f.query, f.clock.Load())
			calls := make(map[string][2]int)
			for id, chain := range chains {
				calls[id] = [2]int{chain.currentCalls, chain.reads}
				chain.currentCalls, chain.reads = 0, 0
			}
			reason := "caller-local"
			actual, hot := f.learner.readWithReason(f.lease, f.query, f.clock.Load(), &reason)
			if hot != available || !reflect.DeepEqual(actual, expected) {
				t.Fatal("original health/filter result changed", hot, available)
			}
			for id, chain := range chains {
				if got := [2]int{chain.currentCalls, chain.reads}; got != calls[id] {
					t.Fatalf("chain %q Current/Metadata got %v want %v", id, got, calls[id])
				}
			}
			want := "accepted"
			switch scenario {
			case "all-not-current":
				want = "health_chain_not_current"
			case "mixed-filter-empty":
				want = "health_empty"
			case "partial-health-accepted":
				if !hot || len(actual.Health) != 1 {
					t.Fatal("partial healthy row was discarded")
				}
			}
			if reason != want {
				t.Fatalf("got %q want %q", reason, want)
			}
		})
	}
}

func TestEnhancementTargetLearningReadDiagnosticConcurrentCallerLocal(t *testing.T) {
	f := newLearningReadDiagnosticFixture(t)
	const readers = 16
	var wg sync.WaitGroup
	failures := make(chan string, readers)
	for i := 0; i < readers; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			reason := "caller-local"
			for n := 0; n < 25; n++ {
				health, hot := f.learner.readWithReason(f.lease, f.query, f.clock.Load(), &reason)
				// Existing fail-closed TryLock can decline a contended read.
				if hot && (reason != "accepted" || len(health.Health) != 1) || !hot && reason != "learner_current" && reason != "final_current" {
					failures <- reason
					return
				}
			}
		}()
	}
	wg.Wait()
	close(failures)
	for reason := range failures {
		t.Error("unexpected local result", reason)
	}
}

// Preserve the old independent path-health reduction on each phase. The
// production projection reuses the existing health row. This reference
// deliberately recomputes it from the detached evidence to catch drift.
func projectUnoptimizedTiming(e runtimeEnhancementTargetLearningEntry, target routing.TargetIdentity, evidence routing.TargetEvidenceSnapshot, health *RuntimeEnhancementTargetHealth, project func(runtimeEnhancementTargetLearningEntry, int64, int64, *routing.ScopedNativeRankHealth, *RuntimeEnhancementTargetHealth)) {
	for i := range health.Health {
		row := &health.Health[i]
		if row.Health.State != routing.PathHealthHealthy || row.Health.EvidenceCount < 3 || scopedTransferCandidateChainWithdrawn(e, row.Identity) {
			continue
		}
		for j, c := range e.candidates {
			if c.Identity == row.Identity && scopedProxySetupPathHealthy(evidence, target, e.paths[j], evidence.ObservedAtUnixMS) {
				project(e, evidence.ObservedAtUnixMS, evidence.ObservedAtUnixMS, row, health)
				break
			}
		}
	}
}
