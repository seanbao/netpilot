package appservice

import (
	"context"
	"reflect"
	"slices"
	"time"

	"github.com/seanbao/netpilot/internal/routing"
)

// These are actual settled business-transport facts. They attest neither TLS/
// HTTP health nor target learning and never become an automatic route sample.
type RuntimeTemporaryTargetScopedUseFacts struct {
	SchemaVersion         uint32   `json:"schema_version"`
	AttemptReference      string   `json:"attempt_reference"`
	RecordID              string   `json:"record_id"`
	RecordRevision        uint64   `json:"record_revision"`
	RecordSHA256          string   `json:"record_sha256"`
	StartedAtUnixMS       int64    `json:"started_at_unix_ms"`
	SettledAtUnixMS       int64    `json:"settled_at_unix_ms"`
	DialOutcome           string   `json:"dial_outcome"`
	CandidateReference    string   `json:"candidate_reference"`
	AdapterChain          []string `json:"adapter_chain"`
	OriginalDestinationIP string   `json:"original_destination_ip"`
	DestinationIP         string   `json:"destination_ip"`
	DestinationIsFakeIP   bool     `json:"destination_is_fake_ip"`
	UploadBytes           uint64   `json:"upload_bytes"`
	DownloadBytes         uint64   `json:"download_bytes"`
}

// Native retains its original actual allocation/use object, including the
// opaque execution lease consumed before that allocation. NativeCurrent may
// authenticate an already established flow after the preparation window ends;
// it grants no additional allocation and cannot be reconstructed from Facts.
type RuntimeTemporaryTargetScopedUseWitness interface {
	NativeCurrent() bool
	Execution() *RuntimeTemporaryTargetScopedExecutionLease
	Facts() RuntimeTemporaryTargetScopedUseFacts
}
type RuntimeTemporaryTargetScopedUseReceipt struct{ AttemptReference, Disposition, ReasonCode string }
type RuntimeTemporaryTargetScopedUseReportResult struct {
	AcceptedCount, DuplicateCount, IgnoredCount, RejectedCount uint32
	Receipts                                                   []RuntimeTemporaryTargetScopedUseReceipt
}

func temporaryScopedUseWitnessCurrent(w RuntimeTemporaryTargetScopedUseWitness) (ok bool) {
	defer func() {
		if recover() != nil {
			ok = false
		}
	}()
	return w != nil && w.NativeCurrent()
}
func temporaryScopedUseMatchesRecord(f RuntimeTemporaryTargetScopedUseFacts, r RuntimeTemporaryTargetScopedRecord) bool {
	if f.SchemaVersion != 1 || !runtimeCatalogBoundedText(f.AttemptReference, 256) || f.RecordID != r.RecordID || f.RecordRevision != r.Revision ||
		f.RecordSHA256 != r.IdentitySHA256 || f.StartedAtUnixMS < r.CreatedAtUnixMS || f.StartedAtUnixMS >= r.ExpiresAtUnixMS ||
		f.SettledAtUnixMS < f.StartedAtUnixMS || r.Source.SelectedCandidate == nil || f.CandidateReference != r.Source.SelectedCandidate.CandidateReference ||
		!reflect.DeepEqual(f.AdapterChain, r.Source.SelectedCandidate.NativeChain.AdapterChain) {
		return false
	}
	return temporaryScopedObservationValid(RuntimeTemporaryTargetScopedObservation{AttemptReference: f.AttemptReference, StartedAtUnixMS: f.StartedAtUnixMS,
		SettledAtUnixMS: f.SettledAtUnixMS, DialOutcome: f.DialOutcome, OriginalDestinationIP: f.OriginalDestinationIP,
		DestinationIP: f.DestinationIP, DestinationIsFakeIP: f.DestinationIsFakeIP}, f.StartedAtUnixMS, f.SettledAtUnixMS)
}

func (s *Service) ReportRuntimeScopedTemporaryTargetUses(ctx context.Context, profileID string, witnesses []RuntimeTemporaryTargetScopedUseWitness) (RuntimeTemporaryTargetScopedUseReportResult, error) {
	return s.reportRuntimeScopedTemporaryTargetUses(ctx, profileID, witnesses, time.Now)
}
func (s *Service) reportRuntimeScopedTemporaryTargetUses(ctx context.Context, profileID string, witnesses []RuntimeTemporaryTargetScopedUseWitness, clock func() time.Time) (RuntimeTemporaryTargetScopedUseReportResult, error) {
	result := RuntimeTemporaryTargetScopedUseReportResult{Receipts: []RuntimeTemporaryTargetScopedUseReceipt{}}
	if !runtimeCatalogBoundedText(profileID, 128) || len(witnesses) == 0 || len(witnesses) > 128 || ctx.Err() != nil {
		return result, ErrRuntimeTemporaryTargetRouteObservation
	}
	store := s.stateStore()
	store.mu.Lock()
	defer store.mu.Unlock()
	started := clock()
	now := started.UnixMilli()
	if err := runtimeTemporaryTargetClockLocked(store, now); err != nil {
		return result, err
	}
	value := cloneRuntimeTemporaryTargetRoutes(store.state.RuntimeTemporaryTargetRoutes)
	changed := false
	accepted := []RuntimeTemporaryTargetScopedUseWitness{}
	acceptedFacts := []RuntimeTemporaryTargetScopedUseFacts{}
	for _, w := range witnesses {
		f := RuntimeTemporaryTargetScopedUseFacts{}
		if w != nil {
			f = w.Facts()
			f.AdapterChain = slices.Clone(f.AdapterChain)
		}
		receipt := RuntimeTemporaryTargetScopedUseReceipt{AttemptReference: f.AttemptReference, Disposition: "rejected", ReasonCode: "temporary_unrecognized_execution"}
		process := func() {
			if !temporaryScopedUseWitnessCurrent(w) || w.Execution() == nil || w.Execution().private == nil || value == nil {
				return
			}
			p := w.Execution().private
			if p.store != store || p.lineage != store.version.Lineage || p.stored.Scoped == nil || p.stored.Scoped.ProfileID != profileID ||
				f.StartedAtUnixMS < p.issued.UnixMilli() || f.StartedAtUnixMS >= p.validUntil || f.SettledAtUnixMS > now || f.SettledAtUnixMS <= now-runtimeTemporaryTargetReportWindowMS ||
				!temporaryScopedUseMatchesRecord(f, *p.stored.Scoped) {
				receipt.ReasonCode = "temporary_invalid_event"
				return
			}
			catalog := store.runtimeCatalogAccepted
			if catalog == nil || catalog.Catalog.IdentitySHA256 != p.stored.Scoped.Source.Grant.CatalogIdentitySHA256 || catalog.Publication != p.source.Publication {
				receipt.ReasonCode = "temporary_source_changed"
				return
			}
			index := -1
			for i, stored := range value.Records {
				if stored.Scoped != nil && stored.Scoped.RecordID == f.RecordID && stored.Scoped.IdentitySHA256 == f.RecordSHA256 {
					index = i
					break
				}
			}
			if index < 0 {
				return
			}
			for _, old := range value.Records[index].ScopedRecentUses {
				if old.AttemptReference == f.AttemptReference {
					if reflect.DeepEqual(old, f) {
						receipt.Disposition, receipt.ReasonCode = "duplicate", "temporary_already_recorded"
					} else {
						receipt.ReasonCode = "conflicting_duplicate"
					}
					return
				}
			}
			value.Records[index].ScopedRecentUses = append(value.Records[index].ScopedRecentUses, f)
			pruneRuntimeTemporaryTargetUses(value)
			for _, retained := range value.Records[index].ScopedRecentUses {
				if retained.AttemptReference == f.AttemptReference {
					changed = true
					accepted = append(accepted, w)
					acceptedFacts = append(acceptedFacts, f)
					receipt.Disposition, receipt.ReasonCode = "accepted", "temporary_dial_fact_only"
					return
				}
			}
			receipt.Disposition, receipt.ReasonCode = "ignored", "temporary_history_window_full"
		}
		process()
		switch receipt.Disposition {
		case "accepted":
			result.AcceptedCount++
		case "duplicate":
			result.DuplicateCount++
		case "ignored":
			result.IgnoredCount++
		default:
			result.RejectedCount++
		}
		result.Receipts = append(result.Receipts, receipt)
	}
	if !changed {
		return result, nil
	}
	if ctx.Err() != nil {
		return RuntimeTemporaryTargetScopedUseReportResult{}, ctx.Err()
	}
	for _, witness := range accepted {
		if !temporaryScopedUseWitnessCurrent(witness) {
			return RuntimeTemporaryTargetScopedUseReportResult{}, ErrRuntimeTemporaryTargetRouteSource
		}
	}
	// Native validation may cross the original report window or cancel the
	// request. Recheck the detached accepted facts against the final monotonic
	// clock before persistence; established transport does not need a renewed
	// preparation lease, but late validation cannot renew settlement freshness.
	finished := clock()
	if finished.Before(started) {
		return RuntimeTemporaryTargetScopedUseReportResult{}, routing.ErrTargetEvidenceClock
	}
	if err := runtimeTemporaryTargetClockLocked(store, finished.UnixMilli()); err != nil {
		return RuntimeTemporaryTargetScopedUseReportResult{}, err
	}
	if err := ctx.Err(); err != nil {
		return RuntimeTemporaryTargetScopedUseReportResult{}, err
	}
	for _, fact := range acceptedFacts {
		if fact.SettledAtUnixMS > finished.UnixMilli() || fact.SettledAtUnixMS <= finished.UnixMilli()-runtimeTemporaryTargetReportWindowMS {
			return RuntimeTemporaryTargetScopedUseReportResult{}, ErrRuntimeTemporaryTargetRouteObservation
		}
	}
	value.ClockUnixMS = max(value.ClockUnixMS, finished.UnixMilli())
	if err := store.mutateAndSaveLocked(func() { store.state.RuntimeTemporaryTargetRoutes = value }); err != nil {
		return RuntimeTemporaryTargetScopedUseReportResult{}, err
	}
	return result, nil
}
