package appservice

import (
	"errors"
	"reflect"
)

// Limit an unproductive exploratory stream, not an ordinary connection. This
// is a budget decision, never a failure/HTTP-completion claim. Existing streams
// keep running and may recover; only subsequent trial admissions are withdrawn.
const defaultTransferTrialProgressBudgetNS int64 = 10_000_000_000

type runtimeTransferTrialStop struct {
	StreamSHA256        string `json:"stream_sha256"`
	AdmittedUnixNS      int64  `json:"admitted_unix_ns"`
	FirstObservedUnixNS int64  `json:"first_observed_unix_ns"`
	ObservedUnixNS      int64  `json:"observed_unix_ns"`
	ElapsedNS           int64  `json:"elapsed_ns"`
	Windows             int64  `json:"windows"`
	UploadBytes         int64  `json:"upload_bytes"`
	DownloadBytes       int64  `json:"download_bytes"`
	StoppedAtUnixMS     int64  `json:"stopped_at_unix_ms"`
}

// An established stream retains its identity after a short DNS observation
// expires. For the rest of its already-issued trial only, keep passive custody
// to spend that budget. This cannot renew DNS/positive evidence, admit a flow,
// extend a trial, or create a comparison from expired observations.
func runtimeTransferCustodyDeadline(a runtimeTransferAdmission, value *runtimeTargetLearningState, now int64) int64 {
	if !runtimeTransferScopeCurrent(a, value, now) {
		return 0
	}
	until := a.ValidUntilUnixMS
	if until > now || a.CatalogBinding == nil || a.TrialIdentitySHA256 == "" {
		return until
	}
	for _, item := range value.TransferDecisions {
		if item.Trial != nil && item.TrialStoppedBy == nil && item.PathInvalidatedBy == nil && item.CohortInvalidatedBy == nil &&
			item.Trial.IdentitySHA256 == a.TrialIdentitySHA256 && item.Trial.Candidate == a.Path &&
			reflect.DeepEqual(item.Binding, *a.CatalogBinding) && now >= item.Trial.IssuedAtUnixMS && now < item.ValidUntilUnixMS {
			until = max(until, min(item.Trial.ValidUntilUnixMS, item.ValidUntilUnixMS))
		}
	}
	return until
}

func validateRuntimeTransferTrialStop(item runtimeTransferDecision) error {
	s := item.TrialStoppedBy
	if s == nil {
		return nil
	}
	if item.Trial == nil || item.Baseline == nil || !validConfigurationRevision(s.StreamSHA256) ||
		s.AdmittedUnixNS <= 0 || s.AdmittedUnixNS/1_000_000 < item.Trial.IssuedAtUnixMS ||
		s.FirstObservedUnixNS < s.AdmittedUnixNS || s.ObservedUnixNS <= s.FirstObservedUnixNS ||
		s.ObservedUnixNS/1_000_000 >= item.Trial.ValidUntilUnixMS ||
		s.ElapsedNS < defaultTransferTrialProgressBudgetNS || s.ElapsedNS > defaultTransferTrialTTLMS*1_000_000 ||
		s.Windows < defaultTransferMinWindows || s.Windows > 64 || s.UploadBytes <= 0 ||
		s.DownloadBytes < 0 || s.DownloadBytes >= defaultTransferMinBytes ||
		s.StoppedAtUnixMS < s.ObservedUnixNS/1_000_000 || s.StoppedAtUnixMS >= item.ValidUntilUnixMS ||
		len(item.Reviews) != 0 || item.RetiredAtUnixMS != 0 || item.ReviewContinuation != nil {
		return errors.New("runtime transfer trial stop: invalid progress budget receipt")
	}
	for _, sample := range item.Samples {
		if sample.StreamSHA256 == s.StreamSHA256 {
			return errors.New("runtime transfer trial stop: stream already has qualified progress")
		}
	}
	if runtimeTransferOriginalComparison(item, s.StoppedAtUnixMS) != nil ||
		runtimeTransferBaselineSampleCount(item, *item.Baseline, s.StoppedAtUnixMS) != defaultTransferSamplesPerPath {
		return errors.New("runtime transfer trial stop: missing baseline or comparison already complete")
	}
	return nil
}

func runtimeTransferTrialProgressStop(value *runtimeTargetLearningState, stream *runtimeTargetTransferStream, now int64) (int, *runtimeTransferTrialStop) {
	a, p := stream.Admission, stream.Progress
	if a.CatalogBinding == nil || a.TrialIdentitySHA256 == "" || stream.Last == nil ||
		p.MissingWindows || p.ElapsedNS < defaultTransferTrialProgressBudgetNS ||
		p.UploadBytes <= 0 || p.DownloadBytes >= defaultTransferMinBytes {
		return -1, nil
	}
	for i, item := range value.TransferDecisions {
		if item.Trial == nil || item.Baseline == nil || item.TrialStoppedBy != nil || item.PathInvalidatedBy != nil || item.CohortInvalidatedBy != nil ||
			item.Trial.IdentitySHA256 != a.TrialIdentitySHA256 || item.Trial.Candidate != a.Path ||
			!reflect.DeepEqual(item.Binding, *a.CatalogBinding) || now < item.CreatedUnixMS || now >= item.ValidUntilUnixMS ||
			runtimeTransferBaselineSampleCount(item, *item.Baseline, now) != defaultTransferSamplesPerPath {
			continue
		}
		stop := &runtimeTransferTrialStop{StreamSHA256: transferStreamSHA256(a.Key), AdmittedUnixNS: a.EndedUnixNS,
			FirstObservedUnixNS: p.FirstObservedUnixNS, ObservedUnixNS: p.LastObservedUnixNS,
			ElapsedNS: p.ElapsedNS, Windows: p.Windows, UploadBytes: p.UploadBytes, DownloadBytes: p.DownloadBytes, StoppedAtUnixMS: now}
		item.TrialStoppedBy = stop
		if validateRuntimeTransferTrialStop(item) == nil {
			return i, stop
		}
	}
	return -1, nil
}
