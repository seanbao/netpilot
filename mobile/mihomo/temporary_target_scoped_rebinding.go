package mihomo

import (
	"context"
	"reflect"
	"time"

	"github.com/metacubex/mihomo/tunnel"
	"github.com/seanbao/netpilot/internal/appservice"
)

// References constrain an already retained private completed job. Neither a
// detached comparison DTO nor another same-named branch can prepare actors.
func PrepareRuntimeTemporaryTargetScopedComparison(ctx context.Context, request appservice.RuntimeTemporaryTargetScopedComparisonPrepareRequest) (appservice.RuntimeTemporaryTargetScopedPreparedWitness, error) {
	proof, err := ReadRuntimeTemporaryTargetScopedComparison(ctx, request.ComparisonReference)
	if err != nil {
		return nil, err
	}
	w, ok := proof.(*nativeTemporaryScopedComparison)
	if !ok || w == nil || request.SelectedCandidateReference != w.facts.SelectedCandidateReference ||
		request.ObservationReference != w.facts.ObservationReference || request.Target != w.facts.Target {
		return nil, appservice.ErrRuntimeTemporaryTargetRouteSource
	}
	return prepareTemporaryScopedFromCompleted(ctx, w, request.Grant, nil)
}

func temporaryScopedSameConfirmedGrant(old, current appservice.RuntimeEnhancementBinding) bool {
	return old.ProfileID == current.ProfileID && old.ProfileContentSHA256 == current.ProfileContentSHA256 &&
		old.ConfigurationRevision == current.ConfigurationRevision &&
		old.CatalogIdentitySHA256 == current.CatalogIdentitySHA256 && old.RecordID == current.RecordID && old.RecordRevision == current.RecordRevision &&
		old.RecordSHA256 == current.RecordSHA256 && old.SlotRevision == current.SlotRevision && old.ScopeSHA256 == current.ScopeSHA256 &&
		old.Publication == current.Publication && reflect.DeepEqual(old.Scope, current.Scope) && reflect.DeepEqual(old.Permissions, current.Permissions) &&
		reflect.DeepEqual(old.Roots, current.Roots)
}

// This is used only after either a current completed proof or a genuine
// committed-record authority has authenticated the same private source.
func prepareTemporaryScopedFromCompleted(ctx context.Context, proof *nativeTemporaryScopedComparison, grant *appservice.RuntimeEnhancementExecutionLease, record *nativeTemporaryScopedCommittedSource) (appservice.RuntimeTemporaryTargetScopedPreparedWitness, error) {
	if ctx == nil || ctx.Err() != nil || proof == nil || proof.manual == nil || proof.manual.prepared == nil || grant == nil || !grant.Current() {
		return nil, appservice.ErrRuntimeTemporaryTargetRouteSource
	}
	origin, binding := proof.manual.prepared, grant.Binding()
	if !temporaryScopedSameConfirmedGrant(origin.grant.Binding(), binding) || !operations.TryLock() {
		return nil, appservice.ErrRuntimeTemporaryTargetRouteSource
	}
	current := proof.currentLocked(time.Now().UnixMilli())
	if record != nil {
		current = record.proof == proof && nativeTemporaryScopedCommittedSources[record.id] == record && proof.sourceCurrentLocked(time.Now().UnixMilli())
	}
	parent, parentCurrent := targetCaptureParentCurrent(ctx, binding.CatalogCaptureID, binding.CaptureID, binding.Publication)
	operations.Unlock()
	if !current || !parentCurrent {
		return nil, appservice.ErrRuntimeTemporaryTargetRouteSource
	}
	now := time.Now().UnixMilli()
	until := min(now+30_000, binding.ValidUntilUnixMS, parent.header.ValidUntilUnixMS, proof.facts.ValidUntilUnixMS)
	if record != nil {
		until = min(now+30_000, binding.ValidUntilUnixMS, parent.header.ValidUntilUnixMS, record.expires)
	}
	if until <= now {
		return nil, appservice.ErrRuntimeTemporaryTargetRouteSource
	}
	p := &nativeTemporaryScopedPreparation{grant: grant, observed: origin.observed, attempt: origin.attempt, native: parent,
		branches: make(map[string]*tunnel.RouteScopedExecution), comparison: proof, committed: record, facts: origin.Facts()}
	// Historical Target/DNS/Observation fields remain byte-for-byte original.
	// Only current preparation/inspection identifiers and execution time change.
	p.facts.IssuedAtUnixMS, p.facts.ValidUntilUnixMS = now, until
	p.facts.CatalogCaptureID, p.facts.EnhancementCaptureID = binding.CatalogCaptureID, binding.CaptureID
	p.facts.CaptureReference = temporaryScopedNativeReference("comparison-capture", []any{proof.facts.ComparisonReference, binding.CaptureID, binding.RecordID, now})
	p.facts.Candidates = nil
	p.facts.OriginalCandidateReference, p.facts.OriginalDirection = "", ""
	return prepareNativeTemporaryScopedBranches(ctx, p, proof.facts.Target)
}

// A saved preference can retain its original successful proof after the
// reading window. The registry is populated only from Core's opaque committed
// record authority while that exact proof is still current, never from JSON.
type nativeTemporaryScopedCommittedSource struct {
	id, identity string
	expires      int64
	record       *appservice.RuntimeTemporaryTargetScopedRecord
	proof        *nativeTemporaryScopedComparison
}

var nativeTemporaryScopedCommittedSources = make(map[string]*nativeTemporaryScopedCommittedSource)

func PrepareRuntimeTemporaryTargetScopedRecord(ctx context.Context, request appservice.RuntimeTemporaryTargetScopedRecordPrepareRequest) (appservice.RuntimeTemporaryTargetScopedPreparedWitness, error) {
	if ctx == nil || ctx.Err() != nil || request.Record == nil || !request.Record.Current() || request.Grant == nil || !request.Grant.Current() {
		return nil, appservice.ErrRuntimeTemporaryTargetRouteSource
	}
	r := request.Record.Record()
	if r == nil || r.Source.SelectedCandidate == nil || len(r.Source.VerifiedAddresses) != 1 || !operations.TryLock() {
		return nil, appservice.ErrRuntimeTemporaryTargetRouteSource
	}
	now := time.Now().UnixMilli()
	for id, previous := range nativeTemporaryScopedCommittedSources {
		if previous == nil || now >= previous.expires || previous.proof == nil || previous.proof.manual == nil ||
			previous.proof.manual.prepared.observed.owner != currentRouteAuthorityOwner.Load() {
			delete(nativeTemporaryScopedCommittedSources, id)
		}
	}
	bound := nativeTemporaryScopedCommittedSources[r.RecordID]
	if bound != nil && (bound.identity != r.IdentitySHA256 || !reflect.DeepEqual(bound.record, r)) {
		operations.Unlock()
		return nil, appservice.ErrRuntimeTemporaryTargetRouteSource
	}
	if bound == nil {
		address := r.Source.VerifiedAddresses[0]
		var w *nativeTemporaryScopedComparison
		for _, job := range targetVerifications.jobs {
			if job.scopedComparison != nil && job.scopedComparison.facts.IdentitySHA256 == address.VerificationIdentitySHA256 {
				if w != nil {
					operations.Unlock()
					return nil, appservice.ErrRuntimeTemporaryTargetRouteSource
				}
				w = job.scopedComparison
			}
		}
		if w == nil || !w.currentLocked(now) || len(nativeTemporaryScopedCommittedSources) >= 256 {
			operations.Unlock()
			return nil, appservice.ErrRuntimeTemporaryTargetRouteSource
		}
		if r.CreatedAtUnixMS < w.facts.VerifiedAtUnixMS || r.CreatedAtUnixMS >= w.facts.ValidUntilUnixMS || r.ExpiresAtUnixMS <= now ||
			address.Address != w.facts.DestinationIP || address.VerifiedAtUnixMS != w.facts.VerifiedAtUnixMS || address.ValidUntilUnixMS != w.facts.ValidUntilUnixMS ||
			r.Source.SelectedCandidate.CandidateReference != w.facts.SelectedCandidateReference || r.Source.Source.ObservationReference != w.facts.ObservationReference ||
			r.Source.Source.Observation != w.manual.prepared.facts.Observation || r.Source.Source.Target != w.manual.prepared.facts.Target ||
			r.Source.Source.OriginalObservedAtUnixMS != w.manual.prepared.facts.OriginalObservedAtUnixMS || r.Source.Source.ObservationValidUntilUnixMS != w.manual.prepared.facts.ObservationValidUntilUnixMS ||
			r.Source.Source.Publication != w.facts.Publication || r.Source.Source.NetworkContextID != w.facts.NetworkContextID || r.Source.Source.DNSContextID != w.facts.DNSContextID ||
			!reflect.DeepEqual(r.Source.Source.Rule, w.facts.Rule) || !temporaryScopedSameConfirmedGrant(w.manual.prepared.grant.Binding(), r.Source.Grant) {
			operations.Unlock()
			return nil, appservice.ErrRuntimeTemporaryTargetRouteSource
		}
		selected := false
		for _, branch := range w.manual.prepared.facts.Candidates {
			selected = selected || reflect.DeepEqual(branch, *r.Source.SelectedCandidate)
		}
		if !selected {
			operations.Unlock()
			return nil, appservice.ErrRuntimeTemporaryTargetRouteSource
		}
		bound = &nativeTemporaryScopedCommittedSource{id: r.RecordID, identity: r.IdentitySHA256, expires: r.ExpiresAtUnixMS, record: persistentScopedDetached(r), proof: w}
		nativeTemporaryScopedCommittedSources[r.RecordID] = bound
	}
	operations.Unlock()
	if !request.Record.Current() {
		return nil, appservice.ErrRuntimeTemporaryTargetRouteSource
	}
	return prepareTemporaryScopedFromCompleted(ctx, bound.proof, request.Grant, bound)
}
