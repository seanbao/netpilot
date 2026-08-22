package appservice

import (
	"context"
	"fmt"
	"reflect"
	"testing"
	"time"

	"github.com/seanbao/netpilot/internal/routing"
)

// Public exact Rule0/1 consent and the genuine Core opaque collection/flow/trial
// constructors over the established trusted Native test port. Controlled facts
// prove Core/SQLite contracts, not actual Native sockets, rates or device routing.
func currentScopedFreshnessIdentityMatrix(t *testing.T, ctx context.Context, writeFailure bool) {
	for _, row := range []uint32{0, 1} {
		for _, baselineChanged := range []bool{false, true} {
			for _, rawFirst := range []bool{false, true} {
				t.Run(fmt.Sprintf("row%d-baseline%t-windowsFirst%t", row, baselineChanged, rawFirst), func(t *testing.T) {
					// These cases verify durable identity and SQL failure isolation,
					// not concurrent throughput. Keep their real SQLite preparation
					// sequential so sibling fixtures do not consume the unchanged
					// two-second source-validation budget under atomic coverage.
					dir := t.TempDir()
					store, err := newFileStore(dir)
					if err != nil {
						t.Fatal(err)
					}
					c := newCurrentScopedReviewFixture(t, store, row)
					metadata := c.trial.Metadata()
					other := currentScopedFreshnessOtherTarget(t, c)
					otherBefore := cloneScopedTransferState(other.f.entry(t).transfer)
					candidate := 1
					if baselineChanged {
						candidate = 0
					}
					flow := currentScopedFreshnessChangedFlow(t, c, candidate, rawFirst)
					if c.f.rank(t, c.f.health(t)).Plan.ReasonCode != routing.RoutePlanReasonTargetTransfer || !c.trial.Current() {
						t.Fatal("admission alone retired still-qualified cached comparison")
					}
					if !rawFirst {
						for seq := int64(1); seq <= 2; seq++ {
							facts := c.f.window(t, flow, seq, currentScopedReviewOriginalRate)
							c.reports = append(c.reports, facts)
						}
					}
					if c.f.rank(t, c.f.health(t)).Plan.ReasonCode != routing.RoutePlanReasonTargetTransfer || !c.trial.Current() {
						t.Fatal("unqualified two-window prefix retired cached comparison")
					}
					var pending RuntimeEnhancementTargetOutcome
					if rawFirst {
						pending = currentScopedFreshnessThreeWindowFacts(flow.private.facts)
						pending.Flow = flow
					} else {
						pending = scopedTransferNextFacts(flow, c.f.clock, 3, time.Second, currentScopedReviewOriginalRate)
					}
					witness := &enhancementLearningTestWitness{lease: flow.private.lease, current: true, facts: pending}
					db := store.coreState.history.db
					if writeFailure {
						if _, err := db.Exec("CREATE TRIGGER fail_cohort_retirement BEFORE UPDATE ON core_business_state BEGIN SELECT RAISE(ABORT,'injected cohort write failure'); END"); err != nil {
							t.Fatal(err)
						}
						before, progress, lastSequence := cloneRuntimeEnhancementTargetCacheState(store.state.RuntimeScopedTargetCache), flow.private.stream.Progress, currentScopedFreshnessLastSequence(flow)
						result, err := c.f.learner.Ingest(ctx, []RuntimeEnhancementTargetOutcomeWitness{witness})
						if err == nil || result.Accepted != 0 || !reflect.DeepEqual(before, store.state.RuntimeScopedTargetCache) ||
							!reflect.DeepEqual(progress, flow.private.stream.Progress) || currentScopedFreshnessLastSequence(flow) != lastSequence {
							t.Fatal("actual SQL ABORT advanced pending cursor or claimed durable retirement", result, err)
						}
						h := c.f.health(t)
						if h.TransferComparison != nil || h.Trial != nil || h.TransferTrialPreference != nil || c.trial.Current() || c.f.rank(t, h).Plan.ReasonCode == routing.RoutePlanReasonTargetTransfer {
							t.Fatal("failed path-identity write returned executable cached old comparison/allowance",
								"comparison", h.TransferComparison != nil, "trialHandle", h.Trial != nil, "trialCurrent", c.trial.Current(),
								"targetTransferRank", c.f.rank(t, h).Plan.ReasonCode == routing.RoutePlanReasonTargetTransfer,
								"comparisonIdentity", h.ComparisonIdentitySHA256)
						}
						currentScopedFreshnessUnaffected(t, other, otherBefore)
						if _, err := db.Exec("DROP TRIGGER fail_cohort_retirement"); err != nil {
							t.Fatal(err)
						}
					}
					result, err := c.f.learner.Ingest(ctx, []RuntimeEnhancementTargetOutcomeWitness{witness})
					if err != nil || result.Accepted != 1 || result.Ignored != 0 || currentScopedFreshnessLastSequence(flow) != 3 {
						t.Fatal("same original private pending window could not persist retirement", result, err)
					}
					c.reports = append(c.reports, pending)
					d := c.decision(t)
					h := c.f.health(t)
					if h.TransferComparison != nil || h.Trial != nil || h.TransferTrialPreference != nil || c.trial.Current() ||
						c.f.rank(t, h).Plan.ReasonCode == routing.RoutePlanReasonTargetTransfer {
						t.Fatal("full sample cap retained comparison/allowance after qualified actual path identity changed",
							"comparison", h.TransferComparison != nil, "trialHandle", h.Trial != nil, "trialCurrent", c.trial.Current(),
							"targetTransferRank", c.f.rank(t, h).Plan.ReasonCode == routing.RoutePlanReasonTargetTransfer,
							"sampleCount", len(d.Samples), "originalSamplesEqual", reflect.DeepEqual(c.original.Samples, d.Samples),
							"trialEqual", reflect.DeepEqual(c.original.Trial, d.Trial), "deadlineEqual", c.original.ValidUntilUnixMS == d.ValidUntilUnixMS)
					}
					if len(d.Samples) != 6 || !reflect.DeepEqual(c.original.Samples, d.Samples) || !reflect.DeepEqual(c.original.Trial, d.Trial) ||
						c.original.ValidUntilUnixMS != d.ValidUntilUnixMS || c.trial.Metadata() != metadata {
						t.Fatal("identity retirement rewrote full original6 or renewed trial credits/deadline")
					}
					currentScopedFreshnessUnaffected(t, other, otherBefore)
					read, err := c.f.svc.ReadRuntimeEnhancementTargetCache(ctx, RuntimeEnhancementTargetCacheRequest{
						ProfileID: c.f.lease.Binding().ProfileID, Target: &c.f.query.Target.Identity, NowUnixMS: c.f.clock.Load()})
					if err != nil {
						t.Fatal("exact affected-target public read", err)
					}
					expectedSource := scopedTransferReadSource(flow.private.key)
					var page RuntimeEnhancementTargetCacheEntry
					matches := 0
					for _, entry := range read.Entries {
						if entry.Target != c.f.query.Target.Identity {
							t.Fatal("exact affected-target selector returned another target", entry.Target)
						}
						if entry.ProfileID == flow.private.key.Scope.ProfileID && entry.RecordID == flow.private.key.Scope.RecordID && reflect.DeepEqual(entry.Source, expectedSource) {
							page, matches = entry, matches+1
						}
					}
					if matches != 1 {
						t.Fatal("affected-target read lost exact original record/source", matches, read)
					}
					if page.Transfer == nil || page.Transfer.State != "incomparable" || page.Transfer.ComparisonIdentitySHA256 != "" {
						t.Fatal("public facts still promise usable retired comparison", page.Transfer)
					}
					c.replayAll(t)
					if err := validateRuntimeEnhancementTargetCacheState(&store.state); err != nil {
						t.Fatal(err)
					}
					raw, version := cloneRuntimeEnhancementTargetCacheState(store.state.RuntimeScopedTargetCache), store.versionLocked()
					if err := c.f.svc.Close(); err != nil {
						t.Fatal(err)
					}
					reopened, err := newFileStore(dir)
					if err != nil {
						t.Fatal(err)
					}
					resumed := newServiceWithStore(reopened)
					defer resumed.Close()
					if !reflect.DeepEqual(raw, reopened.state.RuntimeScopedTargetCache) || version != reopened.versionLocked() || len(reopened.enhancementGrantCommitted) != 0 || c.trial.Current() {
						t.Fatal("actual SQLite restart rewrote cohort or revived allowance")
					}
					for _, entry := range newRuntimeEnhancementTargetLearningStore(reopened.state.RuntimeScopedTargetCache).view.Load().entries {
						if entry.nativeAuthenticated || entry.transferAuthenticated || entry.trial != nil || entry.chainFence != nil || len(entry.chainCaptures) != 0 {
							t.Fatal("inert raw restart minted source/private allowance")
						}
					}
				})
			}
		}
	}
}

func currentScopedFreshnessOtherTarget(t *testing.T, c *currentScopedReviewFixture) *currentScopedReviewFixture {
	t.Helper()
	c.f.freshCapture(t) // Same real source metadata; no original credit/deadline renewal.
	f := *c.f
	f.query.Target.Identity.Port = 8443
	other := &currentScopedReviewFixture{f: &f}
	for i := 0; i < 3; i++ {
		other.stream(t, fmt.Sprintf("freshness-unaffected-original-%d", i), 0, nil, currentScopedReviewOriginalRate, false, false)
	}
	h := other.f.health(t)
	if h.Trial == nil {
		t.Fatal("independent same-rule target lacks its own original3 trial")
	}
	other.trial = h.Trial
	for i := 0; i < 3; i++ {
		other.stream(t, fmt.Sprintf("freshness-unaffected-trial-%d", i), 1, other.trial, currentScopedReviewOriginalRate*4, false, false)
	}
	other.original = other.decision(t)
	currentScopedFreshnessUnaffected(t, other, cloneScopedTransferState(other.f.entry(t).transfer))
	return other
}

func currentScopedFreshnessUnaffected(t *testing.T, other *currentScopedReviewFixture, before *runtimeScopedTransferState) {
	t.Helper()
	h := other.f.health(t)
	if !reflect.DeepEqual(before, other.f.entry(t).transfer) || h.TransferComparison == nil || h.TransferComparison.BaselineSamples != 3 ||
		h.TransferComparison.CandidateSamples != 3 || other.f.rank(t, h).Plan.ReasonCode != routing.RoutePlanReasonTargetTransfer || !other.trial.Current() {
		t.Fatal("single affected target retirement changed independent qualified target", h)
	}
}

func currentScopedFreshnessChangedFlow(t *testing.T, c *currentScopedReviewFixture, candidate int, rawFirst bool) *RuntimeEnhancementTargetFlow {
	t.Helper()
	admission := c.f.admission("freshness-actual-new-path", candidate, nil)
	if c.f.query.Candidates[candidate].Direction == "direct" {
		admission.facts.RequestedAddress = "198.51.100.2"
	} else {
		admission.facts.AdapterChain = []string{"different-retained-proxy-leaf", "AUTO"}
	}
	if rawFirst {
		before, version := cloneRuntimeEnhancementTargetCacheState(c.f.svc.stateStore().state.RuntimeScopedTargetCache), c.f.svc.stateStore().versionLocked()
		raw := currentScopedFreshnessThreeWindowFacts(admission.facts)
		c.f.clock.Store(raw.ObservedAtUnixMS)
		result, err := c.f.learner.Ingest(t.Context(), []RuntimeEnhancementTargetOutcomeWitness{&enhancementLearningTestWitness{lease: c.f.lease, current: true, facts: raw}})
		if err != nil || result.Accepted != 0 || result.Ignored != 1 || !reflect.DeepEqual(before, c.f.svc.stateStore().state.RuntimeScopedTargetCache) || version != c.f.svc.stateStore().versionLocked() {
			t.Fatal("raw windows without native admission retired full original comparison", result, err)
		}
	}
	flow, err := c.f.learner.AdmitEstablishedFlow(admission)
	if err != nil || flow == nil || !flow.Current() {
		t.Fatal("ordinary changed path lacked actual opaque established custody", err)
	}
	return flow
}

func currentScopedFreshnessThreeWindowFacts(original RuntimeEnhancementTargetOutcome) RuntimeEnhancementTargetOutcome {
	raw := cloneScopedTransferFacts(original)
	raw.Kind = "transport_progress"
	raw.ObservedUnixNS = original.StartedUnixNS + int64(3*time.Second)
	raw.ObservedAtUnixMS = raw.ObservedUnixNS / 1_000_000
	for seq := int64(1); seq <= 3; seq++ {
		start := original.StartedUnixNS + (seq-1)*int64(time.Second)
		raw.Windows = append(raw.Windows, RuntimeEnhancementTransferWindow{Sequence: seq, StartedUnixNS: start, ObservedUnixNS: start + int64(time.Second),
			ElapsedNS: int64(time.Second), UploadStartBytes: (seq - 1) * 100, UploadEndBytes: seq * 100,
			DownloadStartBytes: (seq - 1) * currentScopedReviewOriginalRate, DownloadEndBytes: seq * currentScopedReviewOriginalRate})
	}
	return raw
}

func currentScopedFreshnessLastSequence(flow *RuntimeEnhancementTargetFlow) int64 {
	if flow.private.stream.Last == nil {
		return 0
	}
	windows := flow.private.stream.Last.Transfer.Windows
	return windows[len(windows)-1].Sequence
}
