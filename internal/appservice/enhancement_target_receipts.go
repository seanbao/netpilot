package appservice

import (
	"slices"

	"github.com/seanbao/netpilot/internal/routing"
)

// A new, authenticated event must never vouch for every other event in a
// same-key row that came from disk or lost a publication fence. Keep one
// canonical history for persistence, retention and replay protection. The
// ordinary all-live case needs no second snapshot.
func (e *runtimeEnhancementTargetLearningEntry) isolateUnconfirmed() {
	if !e.nativeAuthenticated {
		e.promptDirectUntil = 0
		e.quic = nil
	}
	if !e.nativeAuthenticated && e.rawAdoptions == nil && len(e.adoptions) != 0 {
		e.rawAdoptions, e.adoptions = e.adoptions, nil
	}
	if !e.nativeAuthenticated && e.history == nil && len(e.snapshot.Records) != 0 {
		full := e.snapshot
		e.history = &full
		e.snapshot.Records = nil
	}
}

func (e *runtimeEnhancementTargetLearningEntry) recordedEvidence() routing.TargetEvidenceSnapshot {
	if e.history != nil {
		return *e.history
	}
	return e.snapshot
}

// Always reduce against the full original history, including its watermark.
// If the row has mixed custody, intersect the canonical result with only
// already-live events and the exact receipt now being admitted. In particular
// a retried event retains its first Core admission and original deadline.
func (e *runtimeEnhancementTargetLearningEntry) admitObservation(target routing.TargetIdentity, event routing.TargetObservation, now int64) error {
	full, err := routing.AdmitColdTargetEvidence(routing.ColdTargetEvidenceInput{
		Previous: e.recordedEvidence(), Scope: e.snapshot.Scope, ScopeEpoch: e.snapshot.ScopeEpoch, Target: target,
		SourcePlanIdentitySHA256: event.PlanIdentitySHA256, SourcePlanGeneration: event.PlanGeneration,
		MinimumPlanGeneration: 1, NowUnixMS: now, Events: []routing.TargetObservation{event},
	})
	if err != nil {
		return err
	}
	if e.history == nil {
		e.snapshot = full
		return nil
	}
	return e.admitMixedHistory(full, event)
}

func (e *runtimeEnhancementTargetLearningEntry) admitMixedHistory(full routing.TargetEvidenceSnapshot, event routing.TargetObservation) error {
	eligible := make(map[routing.TargetObservation]bool)
	for _, row := range e.snapshot.Records {
		for _, retained := range row.Events {
			eligible[retained] = true
		}
	}
	filtered := full
	filtered.Records = slices.Clone(full.Records)
	all := true
	for i := range filtered.Records {
		row := &filtered.Records[i]
		row.Events = slices.DeleteFunc(slices.Clone(row.Events), func(value routing.TargetObservation) bool {
			if eligible[value] {
				return false
			}
			value.CoreAdmission = routing.TargetColdAdmission{}
			if value == event {
				return false
			}
			all = false
			return true
		})
	}
	if all {
		e.snapshot, e.history = full, nil
		return nil
	}
	// Recompute the projection from the retained events. No persisted
	// summary, deadline or selection can substitute for a witnessed event.
	active, err := runtimeEnhancementTargetEvidenceAt(filtered, full.ObservedAtUnixMS)
	if err != nil {
		return err
	}
	e.snapshot, e.history = active, &full
	return nil
}

// The retained attempt list is also diagnostic. A later event may make
// only its own selection current; an unauthenticated terminal must not
// release a live exploration offer or suppress another candidate.
func (e *runtimeEnhancementTargetLearningEntry) recordedAdoptions() []RuntimeEnhancementTargetTransferAdoption {
	if e.rawAdoptions != nil {
		return e.rawAdoptions
	}
	return e.adoptions
}

// Adoption history is bounded to 16 rows. Compare exact detached facts
// without converting both structs to interfaces for each pair. The caller
// decides whether the persisted nil/empty representation matters.
func sameScopedAdoption(a, b *RuntimeEnhancementTargetTransferAdoption) bool {
	return a.AttemptID == b.AttemptID && a.Stage == b.Stage && a.CandidateIdentity == b.CandidateIdentity &&
		a.ObservedAtUnixMS == b.ObservedAtUnixMS && a.Selection == b.Selection && a.UploadBytes == b.UploadBytes &&
		a.DownloadBytes == b.DownloadBytes && slices.Equal(a.AdapterChain, b.AdapterChain)
}

func (e *runtimeEnhancementTargetLearningEntry) intersectAdoptions(full, live []RuntimeEnhancementTargetTransferAdoption) {
	var current []RuntimeEnhancementTargetTransferAdoption
	for _, a := range full {
		for i := range live {
			if sameScopedAdoption(&a, &live[i]) {
				current = append(current, a)
				break
			}
		}
	}
	if len(current) == len(full) {
		e.adoptions, e.rawAdoptions = full, nil
	} else {
		e.adoptions, e.rawAdoptions = current, full
	}
}

func (e *runtimeEnhancementTargetLearningEntry) adopt(facts RuntimeEnhancementTargetOutcome) {
	updated := scopedTransferAdoptions(e.adoptions, facts)
	if e.rawAdoptions == nil {
		e.adoptions = updated
		return
	}
	e.intersectAdoptions(scopedTransferAdoptions(e.rawAdoptions, facts), updated)
}

// Intersect a previously authenticated snapshot with the new ledger. Keep
// the old read clock and lease. Only the raw side owns the new high-water
// mark, so a withdrawn write can neither renew old health nor undo pruning.
func (e *runtimeEnhancementTargetLearningEntry) retainConfirmed(raw runtimeEnhancementTargetLearningEntry) bool {
	full := raw.recordedEvidence()
	if !sameScopedHistory(&e.snapshot, &full) {
		e.history = &full
		active := e.snapshot
		active.Records = nil
		dropped := false
		for _, record := range e.snapshot.Records {
			i := slices.IndexFunc(full.Records, func(row routing.TargetEvidenceRecord) bool {
				return row.Key == record.Key && row.TargetEpoch == record.TargetEpoch
			})
			if i < 0 {
				dropped = true
				continue
			}
			kept := slices.DeleteFunc(slices.Clone(record.Events), func(event routing.TargetObservation) bool {
				return !slices.Contains(full.Records[i].Events, event)
			})
			dropped = dropped || len(kept) != len(record.Events)
			if len(kept) > 0 {
				record.Events = kept
				active.Records = append(active.Records, record)
			}
		}
		if dropped {
			current, err := runtimeEnhancementTargetEvidenceAt(active, active.ObservedAtUnixMS)
			if err != nil {
				return false
			}
			// Dropping previously authenticated evidence also discards its
			// in-flight shadow version. A rejected addition alone must
			// preserve the complete original private projection.
			e.openingRevision = nil
			e.snapshot = current
		}
	}
	e.intersectAdoptions(raw.recordedAdoptions(), e.adoptions)
	e.datagramAttempts, e.datagramAttemptsTruncated = raw.datagramAttempts, raw.datagramAttemptsTruncated
	e.passiveQualification = raw.passiveQualification
	e.shortBudget = raw.shortBudget
	return slices.ContainsFunc(e.snapshot.Records, func(r routing.TargetEvidenceRecord) bool { return len(r.Events) != 0 })
}

// Borrowed for synchronous serialization only. A detached copy must own any
// data installed in a state file, undo snapshot or returned to another caller.
func (e *runtimeEnhancementTargetLearningEntry) stored(key runtimeEnhancementLearningKey) runtimeEnhancementTargetCacheStoredEntry {
	history, lastUsed := e.recordedEvidence(), e.lastUsed
	if e.history != nil {
		lastUsed = max(lastUsed, history.ObservedAtUnixMS)
	}
	return runtimeEnhancementTargetCacheStoredEntry{
		ShortBudget: e.shortBudget, PassiveQualification: e.passiveQualification,
		Key: key, Candidates: e.candidates, Snapshot: history, LastUsedUnixMS: lastUsed,
		UDPTransfer: e.udpTransfer, Transfer: e.transfer, Adoptions: e.recordedAdoptions(),
		DatagramAttempts: e.datagramAttempts, DatagramAttemptsTruncated: e.datagramAttemptsTruncated,
	}
}

// Capture the immutable identity used to admit this row once. Check the
// original source again on each side of I/O without cloning the entire
// window history just to distinguish established flows from fresh attempts.
type scopedAdmission struct {
	transport *transportRecord
	w         RuntimeEnhancementTargetOutcomeWitness
	lease     *RuntimeEnhancementExecutionLease
	flow      *RuntimeEnhancementTargetFlow
	order     string
	datagram  *scopedDatagramReceipt
}

func (a scopedAdmission) current(checks *learningSourceChecks) bool {
	if a.datagram != nil {
		if !a.datagram.current(checks, a.w) {
			return false
		}
	} else if !checks.witnessCurrent(a.w) {
		return false
	}
	return a.w.Lease() == a.lease && (a.flow != nil || checks.check(a.lease.CurrentWithContext))
}

// Match the complete original producer event, including plan, candidate path,
// failure kind and expiry. A stored attempt ID alone cannot grant a retry.
func scopedObservationRetained(snapshot routing.TargetEvidenceSnapshot, event routing.TargetObservation) bool {
	for _, record := range snapshot.Records {
		for _, retained := range record.Events {
			admission := retained.CoreAdmission
			retained.CoreAdmission = routing.TargetColdAdmission{}
			if retained == event && admission.TargetEpoch == record.TargetEpoch && admission.TargetEpoch != 0 &&
				admission.SourcePlanIdentitySHA256 == event.PlanIdentitySHA256 && admission.SourcePlanGeneration == event.PlanGeneration {
				return true
			}
		}
	}
	return false
}
