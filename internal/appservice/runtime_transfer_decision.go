package appservice

import (
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"math"
	"math/bits"
	"reflect"
	"slices"
	"sort"
	"time"

	"github.com/seanbao/netpilot/internal/model"
	"github.com/seanbao/netpilot/internal/routing"
)

// These initial defaults are exercised by the implementation tests. G1 still
// requires controlled full-resource experiments before release acceptance.
const (
	defaultTransferMinWindows           = 3
	closedBulkMinBytes                  = 8 << 20
	closedBulkMinElapsedNS        int64 = 2_000_000_000
	closedBulkMaxElapsedNS        int64 = 5_000_000_000
	defaultTransferMinBytes       int64 = 64 << 10
	defaultTransferMinElapsedNS   int64 = 3_000_000_000
	defaultTransferSamplesPerPath       = 3
	defaultTransferDecisionTTLMS  int64 = 300_000
	defaultTransferTrialTTLMS     int64 = 60_000
	maxRuntimeTransferDecisions         = 256
	maxRuntimeTransferSamples           = routing.MaxRoutePlanCandidates * defaultTransferSamplesPerPath
)

// One compact observation per native stream, never a lifetime average or an
// application completion claim. Address is the requested destination; a proxy
// may resolve the origin remotely, so this field must not be shown as proof of
// an actual origin address. The native adapter chain is retained independently.
type runtimeTransferSample struct {
	ClosedBulk          bool                 `json:"closed_bulk,omitempty"`
	StreamSHA256        string               `json:"stream_sha256"`
	Path                routing.BoundPathRef `json:"path"`
	AdapterChain        []string             `json:"adapter_chain"`
	RequestedAddress    string               `json:"requested_address,omitempty"`
	DestinationIsFakeIP bool                 `json:"destination_is_fake_ip,omitempty"`
	TrialIdentitySHA256 string               `json:"trial_identity_sha256,omitempty"`
	StartedUnixNS       int64                `json:"started_unix_ns"`
	ObservedUnixNS      int64                `json:"observed_unix_ns"`
	ElapsedNS           int64                `json:"elapsed_ns"`
	DownloadBytes       int64                `json:"download_bytes"`
	Windows             uint32               `json:"windows"`
}

// Trial issuance is durable. Rebuilding a plan cannot create a fresh allowance
// from the same samples. It remains retired through this decision's TTL even
// after the shorter native trial expires. There is no persisted live capability.
type runtimeTransferDecision struct {
	// A later cohort accepts only connections admitted after the prior expiry.
	RelearnAfterUnixMS          int64                                `json:"relearn_after_unix_ms,omitempty"`
	PathInvalidatedBy           *routing.RouteTransferPathRetirement `json:"path_invalidated_by,omitempty"`
	Binding                     routing.RouteObservedBinding         `json:"binding"`
	Samples                     []runtimeTransferSample              `json:"samples"`
	CreatedUnixMS               int64                                `json:"created_unix_ms"`
	ValidUntilUnixMS            int64                                `json:"valid_until_unix_ms"`
	Baseline                    *routing.BoundPathRef                `json:"baseline,omitempty"`
	BaselineTrialIdentitySHA256 string                               `json:"baseline_trial_identity_sha256,omitempty"`
	Trial                       *routing.RouteTransferTrial          `json:"trial,omitempty"`
	TrialStoppedBy              *runtimeTransferTrialStop            `json:"trial_stopped_by,omitempty"`
	CohortInvalidatedBy         *runtimeTransferCohortInvalidation   `json:"cohort_invalidated_by,omitempty"`
	Reviews                     []runtimeTransferReview              `json:"reviews,omitempty"`
	RetiredAtUnixMS             int64                                `json:"retired_at_unix_ms,omitempty"`
	ReviewInvalidatedBy         *runtimeTransferReviewSample         `json:"review_invalidated_by,omitempty"`
	ReviewContinuation          *runtimeTransferReviewContinuation   `json:"review_continuation,omitempty"`
}

func transferStreamSHA256(key runtimeTransferKey) string {
	sum := sha256.Sum256([]byte("netpilot/transfer-sample/v1\x00" + key.owner + "\x00" + key.attempt))
	return "sha256:" + hex.EncodeToString(sum[:])
}

func transferSampleRate(sample runtimeTransferSample) uint64 {
	if sample.DownloadBytes <= 0 || sample.ElapsedNS <= 0 {
		return 0
	}
	hi, lo := bits.Mul64(uint64(sample.DownloadBytes), 1_000_000_000)
	if hi >= uint64(sample.ElapsedNS) {
		return 0
	}
	rate, _ := bits.Div64(hi, lo, uint64(sample.ElapsedNS))
	if rate > routing.MaxHealthThroughputBPS {
		return 0
	}
	return rate
}

// Native elapsed time uses time.Time.Sub's monotonic clock. Unix timestamps
// serve admission/expiry and may differ even by nanoseconds without a clock
// reset. Never replace measured elapsed time with their wall-clock difference.
// https://pkg.go.dev/time#hdr-Monotonic_Clocks
func validRuntimeTransferSampleDuration(sample runtimeTransferSample) bool {
	minElapsed, maxElapsed := defaultTransferMinElapsedNS, defaultTransferDecisionTTLMS*1_000_000
	if sample.ClosedBulk {
		if sample.DownloadBytes < closedBulkMinBytes || sample.Windows < defaultTransferMinWindows || sample.Windows > 8 {
			return false
		}
		minElapsed, maxElapsed = closedBulkMinElapsedNS, closedBulkMaxElapsedNS
	}
	return sample.StartedUnixNS > 0 && sample.ObservedUnixNS > sample.StartedUnixNS &&
		sample.ElapsedNS >= minElapsed && sample.ElapsedNS <= maxElapsed
}

func qualifyRuntimeTransferSample(stream *runtimeTargetTransferStream) (runtimeTransferSample, bool) {
	var sample runtimeTransferSample
	a := stream.Admission
	if !admittedTCPTransferStream(a) || stream.Last == nil || stream.Last.Transfer == nil {
		return sample, false
	}
	windows := stream.Last.Transfer.Windows
	// A later contiguous active segment may qualify after a pause or lost
	// prefix. Never fill the missing/idle interval with an inferred byte rate.
	end := len(windows)
	if end > 0 {
		last := windows[end-1]
		// A keepalive can leave an idle socket open for seconds after the
		// download finished. Its EOF still carries the measured active tail.
		idle := last.UploadEndBytes == last.UploadStartBytes && last.DownloadEndBytes == last.DownloadStartBytes
		if last.Terminal && (last.ElapsedNS < 1_000_000_000 || idle) {
			end--
		}
	}
	start := end
	for start > 0 {
		w := windows[start-1]
		download := w.DownloadEndBytes - w.DownloadStartBytes
		upload := w.UploadEndBytes - w.UploadStartBytes
		if download <= 0 || upload > download || w.ElapsedNS < 1_000_000_000 {
			break
		}
		if start < end {
			next := windows[start]
			if next.Sequence != w.Sequence+1 || next.StartedUnixNS != w.ObservedUnixNS ||
				next.DownloadStartBytes != w.DownloadEndBytes || next.UploadStartBytes != w.UploadEndBytes {
				break
			}
		}
		if download > math.MaxInt64-sample.DownloadBytes || w.ElapsedNS > math.MaxInt64-sample.ElapsedNS {
			return runtimeTransferSample{}, false
		}
		sample.DownloadBytes += download
		sample.ElapsedNS += w.ElapsedNS
		start--
	}
	if end-start < defaultTransferMinWindows || sample.DownloadBytes < defaultTransferMinBytes || sample.ElapsedNS < defaultTransferMinElapsedNS {
		return runtimeTransferSample{}, false
	}
	return formRuntimeTransferSample(a, windows[start:end], sample)
}

// The scoped native transport supplies clean peer EOF, no observed I/O error,
// and two actual byte milestones separated by at least a second. Account for
// the entire original stream, including first-response wait and terminal tail.
func qualifyScopedClosedBulk(stream *runtimeTargetTransferStream, facts RuntimeEnhancementTargetOutcome) (runtimeTransferSample, bool) {
	if facts.Kind != "transport_closed" || !facts.ClosedBulkProgress || facts.CloseFailed || !admittedTCPTransferStream(stream.Admission) {
		return runtimeTransferSample{}, false
	}
	p := stream.Progress
	if stream.Last == nil || stream.Last.Transfer == nil || stream.Last.State != "closed" || !p.Terminal || p.MissingWindows ||
		p.DownloadBytes < closedBulkMinBytes || p.UploadBytes <= 0 || p.UploadBytes >= p.DownloadBytes {
		return runtimeTransferSample{}, false
	}
	w := stream.Last.Transfer.Windows
	if len(w) < defaultTransferMinWindows || len(w) > 8 || p.Windows != int64(len(w)) ||
		w[0].Sequence != 1 || w[0].DownloadStartBytes != 0 || w[0].UploadStartBytes != 0 || !w[len(w)-1].Terminal {
		return runtimeTransferSample{}, false
	}
	terminal := w[len(w)-1]
	if uint64(terminal.DownloadEndBytes) != facts.DownloadBytes || uint64(terminal.UploadEndBytes) != facts.UploadBytes ||
		p.DownloadBytes != terminal.DownloadEndBytes || p.UploadBytes != terminal.UploadEndBytes {
		return runtimeTransferSample{}, false
	}
	substantial := 0
	for _, v := range w {
		if down := v.DownloadEndBytes - v.DownloadStartBytes; down >= 1<<20 {
			substantial++
		} else if v.ElapsedNS >= 500_000_000 {
			return runtimeTransferSample{}, false
		}
	}
	if substantial < 2 {
		return runtimeTransferSample{}, false
	}
	return formRuntimeTransferSample(stream.Admission, w, runtimeTransferSample{ClosedBulk: true, DownloadBytes: p.DownloadBytes, ElapsedNS: p.ElapsedNS})
}

func admittedTCPTransferStream(a runtimeTransferAdmission) bool {
	return a.CatalogBinding != nil && a.Target.Identity.Protocol == routing.TargetTCP && len(a.AdapterChain) > 0 && len(a.AdapterChain) <= 8
}

func formRuntimeTransferSample(a runtimeTransferAdmission, windows []model.RuntimeTransferWindow, sample runtimeTransferSample) (runtimeTransferSample, bool) {
	sample.StreamSHA256 = transferStreamSHA256(a.Key)
	sample.Path = a.Path
	sample.AdapterChain = append([]string(nil), a.AdapterChain...)
	sample.RequestedAddress = a.DestinationIP
	sample.DestinationIsFakeIP = a.DestinationIsFakeIP
	sample.TrialIdentitySHA256 = a.TrialIdentitySHA256
	sample.StartedUnixNS = windows[0].StartedUnixNS
	sample.ObservedUnixNS = windows[len(windows)-1].ObservedUnixNS
	sample.Windows = uint32(len(windows))
	return sample, validRuntimeTransferSampleDuration(sample) && transferSampleRate(sample) > 0
}

func runtimeTransferBindingCurrent(value *runtimeTargetLearningState, binding routing.RouteObservedBinding) bool {
	if value == nil || value.Snapshot == nil {
		return false
	}
	for _, actual := range value.ObservedBindings {
		if reflect.DeepEqual(actual, binding) {
			return true
		}
	}
	return false
}

func pruneRuntimeTransferDecisions(value *runtimeTargetLearningState, now int64) {
	kept := value.TransferDecisions[:0]
	for _, item := range value.TransferDecisions {
		// Keep the expired boundary until every pre-expiry native admission
		// must also have expired. Other targets must not erase this fence.
		if runtimeTransferBindingCurrent(value, item.Binding) &&
			(now < item.ValidUntilUnixMS || now-item.ValidUntilUnixMS < defaultTransferDecisionTTLMS) {
			kept = append(kept, item)
		}
	}
	value.TransferDecisions = kept
}

func sameRuntimeTransferPathIdentity(a, b runtimeTransferSample) bool {
	return slices.Equal(a.AdapterChain, b.AdapterChain) && a.RequestedAddress == b.RequestedAddress &&
		a.DestinationIsFakeIP == b.DestinationIsFakeIP
}

func runtimeTransferPathIdentityConsistent(item runtimeTransferDecision, path routing.BoundPathRef) bool {
	var first *runtimeTransferSample
	for i := range item.Samples {
		sample := &item.Samples[i]
		if sample.Path != path {
			continue
		}
		if first == nil {
			first = sample
		} else if !sameRuntimeTransferPathIdentity(*first, *sample) {
			return false
		}
	}
	return true
}

// Keep the bounded trial cohort, including its reservation markers. A new
// connection proving a different path identity retires that comparison by
// retaining one actual contradictory sample. The mixed cohort stays retired
// until its existing expiry: repeated/old reports cannot rotate it back to a
// coherent cohort or mint another trial from the same observations.
func runtimeTransferSampleSlot(item runtimeTransferDecision, sample runtimeTransferSample, admittedUnixNS int64) (replace int, keep bool) {
	first, oldest, count := -1, -1, 0
	coherent := true
	var latestObserved int64
	for i, prior := range item.Samples {
		if prior.StreamSHA256 == sample.StreamSHA256 {
			return -1, false
		}
		if prior.Path != sample.Path {
			continue
		}
		count++
		if first < 0 {
			first, oldest = i, i
		}
		coherent = coherent && sameRuntimeTransferPathIdentity(item.Samples[first], prior)
		latestObserved = max(latestObserved, prior.ObservedUnixNS)
		if prior.ObservedUnixNS < item.Samples[oldest].ObservedUnixNS {
			oldest = i
		}
	}
	if count < defaultTransferSamplesPerPath {
		return -1, len(item.Samples) < maxRuntimeTransferSamples
	}
	// An older established connection can keep transferring after a group
	// changes nodes. Its late windows do not describe a newly selected path.
	if count == defaultTransferSamplesPerPath && coherent && admittedUnixNS > latestObserved &&
		!sameRuntimeTransferPathIdentity(item.Samples[first], sample) {
		return oldest, true
	}
	return -1, false
}

// Called from both report orders. A qualifying segment is committed once;
// repeated 1 Hz progress/reports and new diagnostic IDs do not rewrite Core.
func commitRuntimeTransferSamplesLocked(store *stateStore, now int64) error {
	current := runtimeTargetCommittedLearning(store)
	if current == nil || current.Snapshot == nil || len(store.runtimeTargetTransfers) == 0 {
		return nil
	}
	var next *runtimeTargetLearningState
	keys := make([]runtimeTransferKey, 0, len(store.runtimeTargetTransfers))
	for key := range store.runtimeTargetTransfers {
		keys = append(keys, key)
	}
	sort.Slice(keys, func(i, j int) bool {
		a, b := store.runtimeTargetTransfers[keys[i]].Admission, store.runtimeTargetTransfers[keys[j]].Admission
		if a.EndedUnixNS != b.EndedUnixNS {
			return a.EndedUnixNS < b.EndedUnixNS
		}
		return transferStreamSHA256(keys[i]) < transferStreamSHA256(keys[j])
	})
	for _, key := range keys {
		stream := store.runtimeTargetTransfers[key]
		if runtimeTransferCustodyDeadline(stream.Admission, current, now) <= now {
			continue
		}
		value := current
		if next != nil {
			value = next
		}
		if index, stop := runtimeTransferTrialProgressStop(value, stream, now); stop != nil {
			if next == nil {
				next = cloneRuntimeTargetLearning(current)
			}
			next.TransferDecisions[index].TrialStoppedBy = stop
			continue
		}
		if !runtimeTransferAdmissionCurrent(stream.Admission, current, now) {
			continue // Extended passive custody can only withdraw an issued trial.
		}
		sample, ok := qualifyRuntimeTransferSample(stream)
		if !ok || sample.ObservedUnixNS/1_000_000 > now || now > math.MaxInt64-defaultTransferDecisionTTLMS {
			continue
		}
		binding := *stream.Admission.CatalogBinding
		if !runtimeTransferBindingCurrent(value, binding) {
			continue
		}
		index := -1
		var relearnAfter int64
		for i, item := range value.TransferDecisions {
			if !reflect.DeepEqual(item.Binding, binding) {
				continue
			}
			relearnAfter = item.RelearnAfterUnixMS
			if now >= item.ValidUntilUnixMS {
				relearnAfter = max(relearnAfter, item.ValidUntilUnixMS)
			} else {
				index = i
			}
			break
		}
		if stream.Admission.EndedUnixNS/1_000_000 <= relearnAfter {
			continue // Late windows and reports cannot mint a new trial cohort.
		}
		replace := -1
		if index >= 0 {
			if value.TransferDecisions[index].PathInvalidatedBy != nil || value.TransferDecisions[index].TrialStoppedBy != nil || value.TransferDecisions[index].CohortInvalidatedBy != nil {
				continue // No old cohort, trial credit or rate review can revive it.
			}
			if invalidated, changed := invalidateRuntimeTransferCohort(value.TransferDecisions[index], sample, stream.Admission.EndedUnixNS, now); changed {
				if next == nil {
					next = cloneRuntimeTargetLearning(current)
				}
				next.TransferDecisions[index] = invalidated
				continue
			}
			if value.TransferDecisions[index].RetiredAtUnixMS != 0 {
				reviewed, changed := invalidateRuntimeTransferReview(value.TransferDecisions[index], sample, stream.Admission.EndedUnixNS)
				if !changed {
					reviewed, changed = continueRuntimeTransferReview(reviewed, sample, stream.Admission.EndedUnixNS, now)
				}
				if changed {
					if next == nil {
						next = cloneRuntimeTargetLearning(current)
					}
					next.TransferDecisions[index] = reviewed
				}
				continue
			}
			var keep bool
			replace, keep = runtimeTransferSampleSlot(value.TransferDecisions[index], sample, stream.Admission.EndedUnixNS)
			if !keep {
				if reviewed, changed := reviewRuntimeTransferDecision(value.TransferDecisions[index], sample, stream.Admission.EndedUnixNS, now); changed {
					if next == nil {
						next = cloneRuntimeTargetLearning(current)
					}
					next.TransferDecisions[index] = reviewed
				}
				continue
			}
		}
		if next == nil {
			next = cloneRuntimeTargetLearning(current)
		}
		pruneRuntimeTransferDecisions(next, now)
		index = -1
		for i, item := range next.TransferDecisions {
			if reflect.DeepEqual(item.Binding, binding) {
				index = i
				break
			}
		}
		if index < 0 || now >= next.TransferDecisions[index].ValidUntilUnixMS {
			if index < 0 {
				if len(next.TransferDecisions) >= maxRuntimeTransferDecisions {
					continue
				}
				next.TransferDecisions = append(next.TransferDecisions, runtimeTransferDecision{})
				index = len(next.TransferDecisions) - 1
			}
			copy := binding
			row := *binding.RuleIndex
			copy.RuleIndex = &row
			next.TransferDecisions[index] = runtimeTransferDecision{Binding: copy, Samples: []runtimeTransferSample{}, CreatedUnixMS: now, ValidUntilUnixMS: now + defaultTransferDecisionTTLMS, RelearnAfterUnixMS: relearnAfter}
		}
		if replace >= 0 {
			next.TransferDecisions[index].Samples[replace] = sample
			next.TransferDecisions[index].Reviews = nil
		} else {
			next.TransferDecisions[index].Samples = append(next.TransferDecisions[index].Samples, sample)
		}
	}
	if next == nil || reflect.DeepEqual(current, next) {
		return nil
	}
	return store.mutateAndSaveLocked(func() { store.state.RuntimeTargetLearning = next })
}

func runtimeTransferBaselineSampleCount(item runtimeTransferDecision, path routing.BoundPathRef, now int64) int {
	var selected *runtimeTransferSample
	count := 0
	for i := range item.Samples {
		v := &item.Samples[i]
		if v.Path != path || v.TrialIdentitySHA256 != item.BaselineTrialIdentitySHA256 || now < v.ObservedUnixNS/1_000_000 || now-v.ObservedUnixNS/1_000_000 >= defaultTransferDecisionTTLMS {
			continue
		}
		if selected == nil {
			selected = v
		}
		if !slices.Equal(selected.AdapterChain, v.AdapterChain) || selected.RequestedAddress != v.RequestedAddress || selected.DestinationIsFakeIP != v.DestinationIsFakeIP {
			return 0
		}
		count++
	}
	return count
}

func validateRuntimeTransferDecisions(value *runtimeTargetLearningState) error {
	bad := errors.New("runtime transfer decision: invalid bounded state")
	if len(value.TransferDecisions) > maxRuntimeTransferDecisions {
		return bad
	}
	seen := map[string]bool{}
	for _, item := range value.TransferDecisions {
		if item.BaselineTrialIdentitySHA256 != "" && !validConfigurationRevision(item.BaselineTrialIdentitySHA256) {
			return bad
		}
		key, err := routing.RouteObservedBindingSHA256(item.Binding)
		if err != nil || seen[key] || !runtimeTransferBindingCurrent(value, item.Binding) || item.Binding.TargetIdentity.Protocol != routing.TargetTCP ||
			item.CreatedUnixMS <= 0 || item.RelearnAfterUnixMS < 0 || item.RelearnAfterUnixMS >= item.CreatedUnixMS || item.CreatedUnixMS > math.MaxInt64-defaultTransferDecisionTTLMS || item.ValidUntilUnixMS != item.CreatedUnixMS+defaultTransferDecisionTTLMS ||
			len(item.Samples) == 0 || len(item.Samples) > maxRuntimeTransferSamples {
			return bad
		}
		seen[key] = true
		if err := validateRuntimeTransferTrialStop(item); err != nil {
			return err
		}
		if err := validateRuntimeTransferCohortInvalidation(item); err != nil {
			return err
		}
		if err := validateRuntimeTransferPathRetirement(item, value.Snapshot.Paths); err != nil {
			return err
		}
		if err := validateRuntimeTransferReviews(item); err != nil {
			return err
		}
		if err := validateRuntimeTransferReviewContinuation(item); err != nil {
			return err
		}
		samples := map[string]bool{}
		paths := map[routing.BoundPathRef]int{}
		for _, s := range item.Samples {
			paths[s.Path]++
			if !validConfigurationRevision(s.StreamSHA256) || samples[s.StreamSHA256] || paths[s.Path] > defaultTransferSamplesPerPath ||
				!slices.Contains(value.Snapshot.Paths, s.Path) || len(s.AdapterChain) == 0 || len(s.AdapterChain) > 8 || len(s.RequestedAddress) > 64 ||
				s.StartedUnixNS <= 0 || s.StartedUnixNS/1_000_000 <= item.RelearnAfterUnixMS || s.ObservedUnixNS <= s.StartedUnixNS || s.ObservedUnixNS/1_000_000 >= item.ValidUntilUnixMS ||
				!validRuntimeTransferSampleDuration(s) ||
				s.Windows < defaultTransferMinWindows || s.Windows > 8 || s.DownloadBytes < defaultTransferMinBytes || transferSampleRate(s) == 0 ||
				s.TrialIdentitySHA256 != "" && !validConfigurationRevision(s.TrialIdentitySHA256) {
				return bad
			}
			for _, name := range s.AdapterChain {
				if len(name) == 0 || len(name) > 256 {
					return bad
				}
			}
			samples[s.StreamSHA256] = true
		}
		if item.Trial == nil {
			if item.Baseline != nil {
				return bad
			}
			continue
		}
		t := item.Trial
		if item.Baseline == nil || !slices.Contains(value.Snapshot.Paths, *item.Baseline) || !slices.Contains(value.Snapshot.Paths, t.Candidate) || t.Candidate == *item.Baseline ||
			t.SchemaVersion != 1 || t.IdentitySHA256 != routing.RouteTransferTrialIdentitySHA256(*t) || t.BindingIdentitySHA256 != key ||
			t.IssuedAtUnixMS < item.CreatedUnixMS || t.ValidUntilUnixMS <= t.IssuedAtUnixMS || t.ValidUntilUnixMS > item.ValidUntilUnixMS || t.ValidUntilUnixMS-t.IssuedAtUnixMS > defaultTransferTrialTTLMS ||
			(t.MaxNewConnections != 1 && t.MaxNewConnections != 3) || t.MaxConcurrentConnections != 1 || t.DialTimeoutMS != 1000 {
			return bad
		}
	}
	return nil
}

// Issuance changes the committed Core version once, before native publication.
// Subsequent builds reuse that exact descriptor; an expired trial is not
// replenished from its old samples, even if an owner or plan is republished.
func issueDefaultRuntimeTransferTrialsLocked(store *stateStore, plans []RuntimeCatalogTargetPlan, now int64) (bool, error) {
	current := runtimeTargetCommittedLearning(store)
	if current == nil || current.Snapshot == nil || len(current.TransferDecisions) == 0 {
		return false, nil
	}
	var next *runtimeTargetLearningState
	for _, plan := range plans {
		if runtimeCommittedTransferControl(store, current.Snapshot.Scope.Profile.ID, plan.Binding.TargetIdentity).Paused {
			continue
		}
		for index, item := range current.TransferDecisions {
			if !reflect.DeepEqual(item.Binding, plan.Binding) || item.Trial != nil || now < item.CreatedUnixMS || now >= item.ValidUntilUnixMS-1000 ||
				runtimeTransferBaselineSampleCount(item, plan.Plan.Primary, now) < defaultTransferSamplesPerPath {
				continue
			}
			for _, candidate := range plan.Plan.OrderedCandidates {
				if candidate == plan.Plan.Primary {
					continue
				}
				// The comparison requires three independent candidate streams on
				// every network. One metered credit could never produce that evidence.
				// These are user-initiated new flows, not additional downloads. Keep
				// one concurrent trial and the same finite lifetime/dial budget. An
				// existing descriptor (including legacy one-credit trials) is never
				// expanded or reissued by this policy change.
				total := uint32(defaultTransferSamplesPerPath)
				trial, err := routing.BuildRouteTransferTrial(plan, candidate, now, min(now+defaultTransferTrialTTLMS, item.ValidUntilUnixMS), total, 1, 1000)
				if err != nil {
					continue
				}
				if next == nil {
					next = cloneRuntimeTargetLearning(current)
				}
				baseline := plan.Plan.Primary
				next.TransferDecisions[index].Baseline = &baseline
				next.TransferDecisions[index].Trial = &trial
				break
			}
		}
	}
	if next == nil {
		return false, nil
	}
	if err := store.mutateAndSaveLocked(func() { store.state.RuntimeTargetLearning = next }); err != nil {
		return false, err
	}
	return true, nil
}

func attachDefaultRuntimeTransferTrial(value *runtimeTargetLearningState, plan *RuntimeCatalogTargetPlan, now int64) {
	for _, item := range value.TransferDecisions {
		if item.Trial == nil || item.Baseline == nil || item.TrialStoppedBy != nil || item.PathInvalidatedBy != nil || item.CohortInvalidatedBy != nil || item.RetiredAtUnixMS != 0 || *item.Baseline != plan.Plan.Primary || !reflect.DeepEqual(item.Binding, plan.Binding) ||
			now < item.Trial.IssuedAtUnixMS || now >= item.Trial.ValidUntilUnixMS || now >= item.ValidUntilUnixMS ||
			!runtimeTransferPathIdentityConsistent(item, *item.Baseline) || !runtimeTransferPathIdentityConsistent(item, item.Trial.Candidate) {
			continue
		}
		trial := *item.Trial
		plan.TransferTrial = &trial
		if routing.ValidateRouteTransferTrial(*plan) != nil {
			plan.TransferTrial = nil
		}
		return
	}
}

func runtimeTransferPendingPreference(value *runtimeTargetLearningState, binding routing.RouteObservedBinding, now int64) *routing.TransferTrialPreference {
	if value == nil {
		return nil
	}
	for _, item := range value.TransferDecisions {
		if !reflect.DeepEqual(item.Binding, binding) || item.Trial == nil || item.Baseline == nil || item.TrialStoppedBy != nil || item.PathInvalidatedBy != nil || item.CohortInvalidatedBy != nil || item.RetiredAtUnixMS != 0 ||
			now < item.Trial.IssuedAtUnixMS || now >= item.Trial.ValidUntilUnixMS || now >= item.ValidUntilUnixMS ||
			item.Trial.MaxNewConnections < defaultTransferSamplesPerPath || runtimeTransferBaselineSampleCount(item, *item.Baseline, now) != defaultTransferSamplesPerPath ||
			!runtimeTransferPathIdentityConsistent(item, item.Trial.Candidate) {
			continue
		}
		count := 0
		for _, s := range item.Samples {
			if s.Path == item.Trial.Candidate && s.TrialIdentitySHA256 == item.Trial.IdentitySHA256 {
				count++
			}
		}
		if count >= defaultTransferSamplesPerPath {
			return nil
		}
		key, err := routing.RoutePlanTargetMatchKey(binding.TargetIdentity)
		if err != nil {
			return nil
		}
		return &routing.TransferTrialPreference{MatchKey: key, Baseline: *item.Baseline, Candidate: item.Trial.Candidate, ValidUntilUnixMS: min(item.Trial.ValidUntilUnixMS, item.ValidUntilUnixMS)}
	}
	return nil
}

// A delivered snapshot overlaps earlier snapshots. Look for a contiguous
// run, but check every complete post-establishment window for collapse first.
func qualifyDatagramWindows(windows []RuntimeEnhancementDatagramWindow, started, matched, now int64) (segment []RuntimeEnhancementDatagramWindow, collapse int64) {
	if len(windows) > 8 || started <= 0 || matched < started || now < matched {
		return nil, 0
	}
	var last RuntimeEnhancementDatagramWindow
	first := 0
	var bytes uint64
	for i, w := range windows {
		if w.Sequence <= 0 || w.StartedUnixNS <= 0 || w.StartedUnixNS/1e6 < started || w.ElapsedNS != int64(time.Second) ||
			w.StartedUnixNS > math.MaxInt64-w.ElapsedNS || (w.StartedUnixNS+w.ElapsedNS)/1e6 > now ||
			i > 0 && (w.Sequence <= last.Sequence || w.StartedUnixNS < last.StartedUnixNS+last.ElapsedNS) ||
			w.UploadBytes > 0 && w.UploadPackets == 0 || w.DownloadBytes > 0 && w.DownloadPackets == 0 {
			return nil, 0
		}
		if w.StartedUnixNS/1e6 >= matched && w.UploadBytes > w.DownloadBytes {
			collapse = (w.StartedUnixNS + w.ElapsedNS) / 1e6
		}
		if w.Sequence != last.Sequence+1 || w.StartedUnixNS != last.StartedUnixNS+last.ElapsedNS {
			first = i
			bytes = 0
		}
		last = w
		if w.StartedUnixNS/1e6 < matched || w.DownloadPackets == 0 || w.DownloadBytes/w.DownloadPackets < 900 ||
			w.UploadBytes > w.DownloadBytes || w.DownloadBytes > math.MaxInt64-bytes {
			first = i + 1
			bytes = 0
			continue
		}
		run := windows[first : i+1]
		bytes += w.DownloadBytes
		if len(run) >= defaultTransferMinWindows && bytes >= uint64(defaultTransferMinBytes) {
			segment = run
		}
	}
	if collapse > 0 {
		return nil, collapse
	}
	return segment, 0
}
