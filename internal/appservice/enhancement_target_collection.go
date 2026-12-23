package appservice

import (
	"math"
	"slices"
	"time"

	"github.com/seanbao/netpilot/internal/routing"
)

// One qualified high-volume stream on a naturally selected path is
// already useful work. Keep its measurement as the starting point when
// it crossed the DIRECT boundary. Smaller responses do not displace the
// rule. This choice spends no trial credit and cannot declare a winner.
func scopedInitialBaseline(d *runtimeTransferDecision) routing.BoundPathRef {
	original := d.Binding.OriginalPath
	if len(d.Samples) == 0 {
		return original
	}
	first := d.Samples[0]
	if first.TrialIdentitySHA256 != "" || first.ObservedUnixNS <= first.StartedUnixNS {
		return original
	}
	if d.RelearnAfterUnixMS > 0 {
		// Only new streams after natural expiry can start the next cohort.
		if d.CreatedUnixMS > d.RelearnAfterUnixMS && first.StartedUnixNS/1_000_000 > d.RelearnAfterUnixMS {
			return first.Path
		}
		return original
	}
	proxy := func(p routing.BoundPathRef) bool {
		return p.Type == routing.PathTypeNode || p.Type == routing.PathTypeProxyGroup
	}
	opposite := first.Path.Type == routing.PathTypeDirect && proxy(original) ||
		original.Type == routing.PathTypeDirect && proxy(first.Path)
	if opposite && first.DownloadBytes >= closedBulkMinBytes && first.Windows >= defaultTransferMinWindows &&
		validRuntimeTransferSampleDuration(first) {
		return first.Path
	}
	return original
}

// Test the unmeasured original before other group members when the cold
// collection started on the opposite side. Only reorder eligible paths.
// The caller still rejects unhealthy or already tested paths and requires
// a separately authorized trial for the entire comparison.
func scopedInitialChallengers(d *runtimeTransferDecision, baseline routing.BoundPathRef, eligible []routing.BoundPathRef) []routing.BoundPathRef {
	if d.Baseline != nil || d.Trial != nil || d.RelearnAfterUnixMS != 0 || baseline == d.Binding.OriginalPath {
		return eligible
	}
	if i := slices.Index(eligible, d.Binding.OriginalPath); i > 0 {
		eligible = slices.Clone(eligible)
		copy(eligible[1:i+1], eligible[:i])
		eligible[0] = d.Binding.OriginalPath
	}
	return eligible
}

// A single sustained response does not make every connection to this target
// a download. Bound the initial preference for the rule's original path when
// demand changes. The measurement ledger has its own (longer) lifetime.
// This RAM-only hint carries no score, authority or trial credit.
type scopedCollectionDemand struct {
	lastBulkNS, lastEndNS, untilMS int64
	rounds                         uint8
}

func (m scopedCollectionDemand) full(now int64) bool {
	return m.rounds >= defaultTransferSamplesPerPath && m.lastEndNS/1_000_000 <= now && now < m.untilMS
}

// Record actual sustained delivery, including subsequent active windows
// from the same download. The transfer ledger deliberately keeps just one
// sample per stream. A repeated final receipt must not restart this clock.
func (e *runtimeEnhancementTargetLearningEntry) observeCollectionDemand(sample runtimeTransferSample) {
	m := &e.collectionDemand
	if sample.ObservedUnixNS <= m.lastBulkNS || sample.ObservedUnixNS <= m.lastEndNS {
		return
	}
	*m = scopedCollectionDemand{lastBulkNS: sample.ObservedUnixNS}
	// Do not refund a debit or reissue a pending comparison.
	e.shortOffer = nil
}

// A pending comparison, an issued or spent trial and an active bulk stream
// keep precedence. Only the initial attempt to collect a baseline
// may yield. Use the same gate for projection, staging, allocation and commit.
// Zero blocks short exploration, including previously staged offers.
func (e *runtimeEnhancementTargetLearningEntry) shortCollectionDeadline(now int64) int64 {
	t := e.transfer
	if t == nil || now >= t.Decision.ValidUntilUnixMS {
		return math.MaxInt64
	}
	m := e.collectionDemand
	// In the absence of further download activity the next request may
	// compete normally. This never extends the samples, a grant or DNS.
	quiet := m.lastBulkNS > 0 && now-m.lastBulkNS/1_000_000 >= responseComparisonTTLMS
	if (!quiet && !m.full(now)) || !e.transferAuthenticated || e.trial != nil ||
		t.DialStoppedAtUnixMS != 0 || t.IdentityChangedBy != nil || len(t.CompletedRounds) != 0 ||
		e.bulkActivity != nil && now < e.bulkActivity.until ||
		scopedTransferChainWithdrawn(*e) || !scopedComparisonWriteCurrent(*e) {
		return 0
	}
	d := &t.Decision
	if d.Trial != nil || d.Baseline != nil || d.RetiredAtUnixMS != 0 || d.TrialStoppedBy != nil ||
		d.PathInvalidatedBy != nil || d.CohortInvalidatedBy != nil || now < d.CreatedUnixMS || len(d.Samples) == 0 ||
		runtimeTransferBaselineSampleCount(*d, scopedInitialBaseline(d), now) >= defaultTransferSamplesPerPath {
		return 0
	}
	if quiet {
		return d.ValidUntilUnixMS
	}
	return min(d.ValidUntilUnixMS, m.untilMS)
}

// Called only after the original flow and its contiguous native windows have
// been checked. The value is part of the staged entry, so a failed write or
// source recheck cannot publish progress. A new qualified sample resets it.
func (e *runtimeEnhancementTargetLearningEntry) observeCollectionMiss(flow *runtimeScopedTransferFlow, x RuntimeEnhancementTargetOutcome, stream *runtimeTargetTransferStream, until, now int64) {
	if e.transfer == nil || !e.transferAuthenticated || e.trial != nil || x.Trial != nil ||
		x.CloseFailed || x.ClosedBulkProgress || x.ClosedDownloadActivity || !smallCompletedExchange(x) ||
		stream.Progress.MissingWindows || until <= now {
		return
	}
	sel := x.Selection
	if sel == nil || sel.RankBasis != string(routing.RoutePlanReasonTransferCollection) ||
		sel.ActualAttemptLane != "rank_selected" || sel.SelectedCandidateIdentity != x.CandidateIdentity {
		return
	}
	item := &e.transfer.Decision
	initial := scopedInitialBaseline(item)
	if item.Trial != nil || item.Baseline != nil || item.RetiredAtUnixMS != 0 ||
		len(item.Samples) == 0 || now >= item.ValidUntilUnixMS || stream.Admission.Path != initial ||
		item.RelearnAfterUnixMS == 0 && initial == item.Binding.OriginalPath && x.CandidateIdentity != x.Query.OriginalCandidateIdentity {
		return
	}
	end := x.Windows[len(x.Windows)-1]
	// Include the dial in the interval. Two handshakes already in flight
	// at once cannot be independent evidence of changing demand.
	startMS := flow.facts.StartedAtUnixMS
	if startMS <= 0 || startMS > end.ObservedUnixNS/1_000_000 || end.ObservedUnixNS/1_000_000 > now {
		return
	}
	start := startMS * 1_000_000
	if end.DownloadEndBytes >= defaultTransferMinBytes || start >= end.ObservedUnixNS ||
		end.ObservedUnixNS-start > int64(30*time.Second) {
		return
	}
	for _, sample := range item.Samples {
		if start < sample.ObservedUnixNS {
			return
		}
	}
	m := &e.collectionDemand
	if start < m.lastBulkNS || m.full(now) {
		return
	}
	if now >= m.untilMS {
		*m = scopedCollectionDemand{lastBulkNS: m.lastBulkNS, untilMS: min(until, item.ValidUntilUnixMS)}
	}
	// Only accepted intervals advance the boundary. Extending it on every
	// overlap would pin a busy target until all concurrency stopped.
	if start < m.lastEndNS {
		return
	}
	m.rounds++
	m.untilMS = min(m.untilMS, until)
	m.lastEndNS = end.ObservedUnixNS
}
