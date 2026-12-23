package routing

// ColdTargetEvidenceInput is accepted only after the Core service verifies the
// source plan against its issued-plan registry, matching rules, approved
// candidates, source lifetime and target-clear/capacity generation barriers.
// The pure model cannot establish that a caller's plan was actually issued.
type ColdTargetEvidenceInput struct {
	Previous                 TargetEvidenceSnapshot
	Scope                    TargetEvidenceScope
	ScopeEpoch               uint64
	Target                   TargetIdentity
	SourcePlanIdentitySHA256 string
	SourcePlanGeneration     uint64
	MinimumPlanGeneration    uint64
	NowUnixMS                int64
	Events                   []TargetObservation
}

// AdmitColdTargetEvidence atomically allocates/uses a target lease and reduces
// a verified cohort of epoch-zero producer receipts. Admission is a separate
// fact; every producer epoch and timestamp is retained verbatim.
func AdmitColdTargetEvidence(input ColdTargetEvidenceInput) (TargetEvidenceSnapshot, error) {
	if err := ValidateTargetEvidenceSnapshot(input.Previous, input.Scope, input.ScopeEpoch, input.NowUnixMS); err != nil {
		return TargetEvidenceSnapshot{}, err
	}
	if !validSHA256(input.SourcePlanIdentitySHA256) || input.SourcePlanGeneration == 0 ||
		input.SourcePlanGeneration < input.MinimumPlanGeneration || len(input.Events) == 0 || len(input.Events) > MaxTargetEvidenceBatch {
		return TargetEvidenceSnapshot{}, ErrTargetEvidenceFence
	}
	snapshot, lease, err := acquireValidatedTargetLease(input.Previous, input.Target, input.NowUnixMS)
	if err != nil {
		return TargetEvidenceSnapshot{}, err
	}
	events := make([]TargetObservation, 0, len(input.Events))
	for _, event := range input.Events {
		if event.TargetEpoch != 0 || event.CoreAdmission != (TargetColdAdmission{}) || event.Key.Target != input.Target ||
			event.Scope != input.Scope || event.ScopeEpoch != input.ScopeEpoch ||
			event.PlanGeneration != input.SourcePlanGeneration || event.PlanIdentitySHA256 != input.SourcePlanIdentitySHA256 {
			return TargetEvidenceSnapshot{}, ErrTargetEvidenceFence
		}
		event.CoreAdmission = TargetColdAdmission{TargetEpoch: lease.Epoch, SourcePlanIdentitySHA256: input.SourcePlanIdentitySHA256,
			SourcePlanGeneration: input.SourcePlanGeneration, AdmittedAtUnixMS: input.NowUnixMS}
		// A repeated transport delivery retains its first admission timestamp.
		for _, record := range snapshot.Records {
			if record.Key != event.Key {
				continue
			}
			for _, previous := range record.Events {
				if !sameTargetAttempt(previous, event) {
					continue
				}
				candidate := previous
				candidate.CoreAdmission = event.CoreAdmission
				if candidate == event {
					event.CoreAdmission = previous.CoreAdmission
				}
			}
		}
		events = append(events, event)
	}
	return reduceOwnedTargetEvidence(ReduceTargetEvidenceInput{Previous: snapshot, Scope: input.Scope, ScopeEpoch: input.ScopeEpoch,
		NowUnixMS: input.NowUnixMS, Events: events}, true, input.NowUnixMS)
}

func targetObservationEpoch(event TargetObservation) uint64 {
	if event.TargetEpoch == 0 {
		return event.CoreAdmission.TargetEpoch
	}
	return event.TargetEpoch
}
