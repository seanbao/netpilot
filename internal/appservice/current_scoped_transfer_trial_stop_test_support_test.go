package appservice

import (
	"reflect"
	"testing"

	"github.com/seanbao/netpilot/internal/routing"
)

// Current public rule consent/opaque trial/flow over the trusted Native test
// port. Controlled elapsed windows are Core/SQLite proof, not wall downloads.
type scopedTrialStopFixture struct {
	f             *defaultScopedTransferFixture
	flow          *RuntimeEnhancementTargetFlow
	trial         *RuntimeEnhancementTransferTrial
	third         RuntimeEnhancementTargetOutcome
	health        routing.TargetEvidenceSnapshot
	baselineQuery RuntimeEnhancementTargetQuery
}

func newScopedTrialStopFixture(t *testing.T, store *stateStore, windowsFirst bool) scopedTrialStopFixture {
	t.Helper()
	f := newDefaultScopedTransfer(t, store, 0, false)
	scopedReadThree(t, f, "stop-original-baseline")
	trial := f.health(t).Trial
	if trial == nil || !trial.Current() {
		t.Fatal("actual normal-confirm issued opaque trial missing")
	}
	baselineQuery := f.query // Retain the real baseline's ORIGINAL context.
	if !windowsFirst {
		f.query.Target.DNSValidUntilUnixMS = f.clock.Load() + 10_000
	}
	admission := f.admission("actual-slow-trial", 1, trial)
	start := admission.facts.StartedUnixNS
	queued := cloneScopedTransferFacts(admission.facts)
	queued.Kind = "transport_progress"
	queued.ObservedUnixNS, queued.ObservedAtUnixMS = start+12_000_000_000, (start+12_000_000_000)/1_000_000
	for sequence := int64(1); sequence <= 3; sequence++ {
		before := int64(1024)
		if sequence == 1 {
			before = 0
		}
		queued.Windows = append(queued.Windows, RuntimeEnhancementTransferWindow{Sequence: sequence,
			StartedUnixNS: start + (sequence-1)*4_000_000_000, ObservedUnixNS: start + sequence*4_000_000_000, ElapsedNS: 4_000_000_000,
			UploadStartBytes: before, UploadEndBytes: 1024, DownloadStartBytes: before, DownloadEndBytes: 1024})
	}
	if windowsFirst {
		f.clock.Store(queued.ObservedAtUnixMS)
		before := cloneRuntimeEnhancementTargetCacheState(f.svc.stateStore().state.RuntimeScopedTargetCache)
		version := f.svc.stateStore().versionLocked()
		r, err := f.learner.Ingest(t.Context(), []RuntimeEnhancementTargetOutcomeWitness{&enhancementLearningTestWitness{lease: f.lease, current: true, facts: queued}})
		if err != nil || r.Accepted != 0 || r.Ignored != 1 || !trial.Current() || f.svc.stateStore().versionLocked() != version ||
			!reflect.DeepEqual(before, f.svc.stateStore().state.RuntimeScopedTargetCache) {
			t.Fatal("unadmitted telemetry spent a trial or created custody", r, err)
		}
	}
	flow, err := f.learner.AdmitEstablishedFlow(admission)
	if err != nil || flow == nil || !flow.Current() {
		t.Fatal("actual retained opened actor custody missing", err)
	}
	if !windowsFirst {
		// These are measured non-progress intervals, not new failure facts.
		for sequence := int64(1); sequence <= 2; sequence++ {
			facts := cloneScopedTransferFacts(admission.facts)
			facts.Flow, facts.Kind = flow, "transport_progress"
			facts.Windows = []RuntimeEnhancementTransferWindow{queued.Windows[sequence-1]}
			facts.ObservedUnixNS, facts.ObservedAtUnixMS = facts.Windows[0].ObservedUnixNS, facts.Windows[0].ObservedUnixNS/1_000_000
			f.clock.Store(facts.ObservedAtUnixMS)
			r, err := defaultScopedTransferIngest(f, facts)
			if err != nil || r.Accepted != 1 {
				t.Fatal("actual bounded early progress missing", r, err)
			}
		}
		queued.Windows = queued.Windows[2:]
	}
	queued.Flow = flow
	f.clock.Store(queued.ObservedAtUnixMS)
	x := scopedTrialStopFixture{f: f, flow: flow, trial: trial, third: queued, baselineQuery: baselineQuery}
	x.health = x.entry().snapshot
	return x
}

func scopedTrialStopCommit(t *testing.T, x scopedTrialStopFixture) {
	t.Helper()
	r, err := defaultScopedTransferIngest(x.f, x.third)
	if err != nil || r.Accepted != 1 || r.Ignored != 0 {
		t.Fatal("original opaque trial progress receipt failed", r, err)
	}
}

func (x scopedTrialStopFixture) entry() runtimeEnhancementTargetLearningEntry {
	// Original admitted flow custody survives its DNS expiry for subtraction;
	// a NEW current-key lookup must still reject that expired DNS context.
	return x.f.learner.private.cache.view.Load().entries[x.flow.private.key]
}

func (x scopedTrialStopFixture) retainedHealth(t *testing.T) RuntimeEnhancementTargetHealth {
	t.Helper()
	h, ok := x.f.learner.Read(x.f.lease, x.baselineQuery, x.f.clock.Load())
	if !ok {
		t.Fatal("original independently observed baseline context unavailable")
	}
	return h
}

func (x scopedTrialStopFixture) stored(t *testing.T) runtimeEnhancementTargetCacheStoredEntry {
	t.Helper()
	for _, e := range x.f.svc.stateStore().state.RuntimeScopedTargetCache.Entries {
		if e.Key == x.flow.private.key {
			return cloneRuntimeEnhancementTargetCacheState(&runtimeEnhancementTargetCacheState{Entries: []runtimeEnhancementTargetCacheStoredEntry{e}}).Entries[0]
		}
	}
	t.Fatal("retained exact admitted flow ledger absent")
	return runtimeEnhancementTargetCacheStoredEntry{}
}
