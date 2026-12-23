package appservice

import (
	"context"
	"maps"
	"math"
	"slices"
	"time"

	"github.com/seanbao/netpilot/internal/routing"
)

// In-process native witness only. Neither counters nor persisted samples can
// stand in for the original matched exchange, allocation ticket and chain.
type udpTransferWindow struct {
	Sequence, StartedUnixNS, ElapsedNS                         int64
	UploadBytes, DownloadBytes, UploadPackets, DownloadPackets uint64
}

// The adapter can construct native window values, but only the in-process
// association witness can admit them. This type has no bridge encoding.
type RuntimeEnhancementDatagramWindow = udpTransferWindow

type datagramTransferWitness interface {
	DatagramSelectionTicket() *RuntimeEnhancementTargetSelectionTicket
	DatagramWindows() []RuntimeEnhancementDatagramWindow
}

type establishedDatagram struct {
	admission *runtimeScopedSelectionTicket
	capture   runtimeScopedNativeChainCapture
	windows   []RuntimeEnhancementDatagramWindow
	exchange  RuntimeEnhancementTargetDatagramExchange
	progress  quicProgress
}

func (l *RuntimeEnhancementTargetLearner) datagramTicket(checks *learningSourceChecks, w RuntimeEnhancementTargetOutcomeWitness, f RuntimeEnhancementTargetOutcome) (*runtimeScopedSelectionTicket, bool) {
	typed, ok := w.(datagramTransferWitness)
	if !ok || l == nil || l.private == nil || f.Query.Target.Identity.Protocol != routing.TargetUDP {
		return nil, false
	}
	t := typed.DatagramSelectionTicket()
	if t == nil || t.private == nil || !checks.check(t.CurrentWithContext) {
		return nil, false
	}
	p := t.private
	k, ok := l.private.key(w.Lease(), f.Query, l.private.clock().UnixMilli())
	if !ok || p.learner.cache != l.private.cache || p.lease != w.Lease() || p.key != k ||
		f.StartedAtUnixMS < p.issued || f.ObservedAtUnixMS >= p.until ||
		!sameScopedSelectionQuery(f.Query, p.facts.Query) ||
		!slices.Contains(p.ranked.OrderedCandidateIdentities, f.CandidateIdentity) ||
		!scopedTransferControlEnabled(l.private.collection.private.store, k.Scope.ProfileID, k.Target) {
		return nil, false
	}
	capture := p.captures[f.CandidateIdentity]
	if capture.custody == nil || !sameScopedNativeChainCustody(capture.custody, f.NativeChain) ||
		len(f.AdapterChain) == 0 || !slices.Equal(capture.metadata.AdapterChain, f.AdapterChain) ||
		!checks.check(func(ctx context.Context) bool { return scopedNativeChainCaptureCurrentWithContext(ctx, capture) }) {
		return nil, false
	}
	return p, true
}

func (l *RuntimeEnhancementTargetLearner) AdmitEstablishedDatagram(ctx context.Context, w RuntimeEnhancementTargetOutcomeWitness) (*establishedDatagram, bool) {
	if ctx == nil {
		return nil, false
	}
	checks := newLearningSourceChecks(ctx)
	return l.admitEstablishedDatagram(&checks, w)
}

func (l *RuntimeEnhancementTargetLearner) admitEstablishedDatagram(checks *learningSourceChecks, w RuntimeEnhancementTargetOutcomeWitness) (*establishedDatagram, bool) {
	if _, ok := w.(datagramTransferWitness); !ok || !checks.witnessCurrent(w) {
		return nil, false
	}
	f := w.Facts()
	exchange, ok := checks.scopedDatagramExchange(w, f)
	if !ok || f.Kind != "datagram_bidirectional" || f.RequestedAddress != exchange.PeerIP {
		return nil, false
	}
	t, ok := l.datagramTicket(checks, w, f)
	if !ok {
		return nil, false
	}
	windows := w.(datagramTransferWitness).DatagramWindows()
	if len(windows) > 8 {
		return nil, false
	}
	a := &establishedDatagram{admission: t, capture: t.captures[f.CandidateIdentity], windows: slices.Clone(windows), exchange: exchange}
	if source, ok := w.(interface {
		QUICProgress() func() (uint32, int64, bool)
	}); ok && knownQUICInitial(exchange.QUICInitialState) {
		a.progress = source.QUICProgress()
	}
	return a, true
}

// A branch has at most three independent associations. Store the qualified
// segment with its receipt so a load can revalidate bytes, packets and time.
type udpTransferSample struct {
	AttemptID                        string
	StartedAtUnixMS, MatchedAtUnixMS int64
	Sample                           runtimeTransferSample
	Windows                          []udpTransferWindow
}
type udpTransferPath struct {
	Identity                  string
	Samples                   []udpTransferSample `json:",omitempty"`
	LastAttempt, LastKind     string
	LastAtUnixMS              int64
	RetiredAtUnixMS           int64
	RetiredBy, RetiredAttempt string
}
type udpTransferLedger struct {
	Original string
	Paths    []udpTransferPath
}

func cloneUDPTransferLedger(v *udpTransferLedger) *udpTransferLedger {
	return scopedCachePointer(v, func(l udpTransferLedger) udpTransferLedger {
		l.Paths = scopedCacheSlice(l.Paths, false, func(p udpTransferPath) udpTransferPath {
			p.Samples = scopedCacheSlice(p.Samples, true, func(s udpTransferSample) udpTransferSample {
				s.Sample = cloneScopedCacheSample(s.Sample)
				s.Windows = slices.Clone(s.Windows)
				return scopedCacheJSONLeaf(s, s.AttemptID)
			})
			return scopedCacheJSONLeaf(p, p.Identity, p.LastAttempt, p.LastKind, p.RetiredBy, p.RetiredAttempt)
		})
		return scopedCacheJSONLeaf(l, l.Original)
	})
}

func (p udpTransferPath) quarantineUntil() int64 {
	if p.RetiredAtUnixMS == 0 {
		return 0
	}
	return p.RetiredAtUnixMS + defaultTransferDecisionTTLMS
}

func (l *udpTransferLedger) path(identity string) *udpTransferPath {
	if l != nil {
		for i := range l.Paths {
			if l.Paths[i].Identity == identity {
				return &l.Paths[i]
			}
		}
	}
	return nil
}

func (l *udpTransferLedger) until() int64 {
	var until int64
	if l != nil {
		for _, p := range l.Paths {
			until = max(until, p.quarantineUntil(), p.LastAtUnixMS+defaultTransferDecisionTTLMS)
			for _, s := range p.Samples {
				until = max(until, s.Sample.ObservedUnixNS/1e6+defaultTransferDecisionTTLMS)
			}
		}
	}
	return until
}

func (p *udpTransferPath) retire(kind, attempt string, at int64) {
	p.RetiredBy, p.RetiredAttempt, p.RetiredAtUnixMS = kind, attempt, at
	p.Samples = nil
}

func datagramSample(key runtimeEnhancementLearningKey, path routing.BoundPathRef, f RuntimeEnhancementTargetOutcome, segment []RuntimeEnhancementDatagramWindow) runtimeTransferSample {
	var bytes int64
	for _, w := range segment {
		bytes += int64(w.DownloadBytes)
	}
	first, last := segment[0], segment[len(segment)-1]
	return runtimeTransferSample{Path: path, StreamSHA256: speedPriorHash([]any{key, f.AttemptID, f.StartedAtUnixMS}), AdapterChain: slices.Clone(f.AdapterChain),
		RequestedAddress: f.RequestedAddress, DestinationIsFakeIP: f.DestinationIsFakeIP, StartedUnixNS: first.StartedUnixNS, ObservedUnixNS: last.StartedUnixNS + last.ElapsedNS,
		ElapsedNS: int64(len(segment)) * int64(time.Second), DownloadBytes: bytes, Windows: uint32(len(segment))}
}

// A domain can move to a different CDN address while its learning key stays
// unchanged. A mixed three-association cohort cannot be compared and would
// occupy every slot until expiry. Only a newer qualified association may
// replace an incompatible destination. Late windows from an old connection
// must not roll the cohort back or contribute to the new destination.
func (p *udpTransferPath) reserveDestination(f RuntimeEnhancementTargetOutcome, sample runtimeTransferSample) bool {
	sameDestination := func(s udpTransferSample) bool {
		return s.Sample.RequestedAddress == sample.RequestedAddress && s.Sample.DestinationIsFakeIP == sample.DestinationIsFakeIP
	}
	for _, s := range p.Samples {
		if s.AttemptID == f.AttemptID || !sameDestination(s) && s.StartedAtUnixMS >= f.StartedAtUnixMS ||
			sameDestination(s) && datagramWindowsOverlap(s.Sample, sample) {
			return false
		}
	}
	p.Samples = slices.DeleteFunc(p.Samples, func(s udpTransferSample) bool { return !sameDestination(s) })
	return len(p.Samples) < defaultTransferSamplesPerPath
}

// Distinct association IDs can still split a single stream's bandwidth.
// Use the actual qualified intervals, not the lifetime of an idle socket.
func datagramWindowsOverlap(a, b runtimeTransferSample) bool {
	return a.StartedUnixNS < b.ObservedUnixNS && b.StartedUnixNS < a.ObservedUnixNS
}

// Old ledgers remain readable, but their overlapping associations must not
// produce a comparison, a reusable prior or a "comparison ready" report.
func (p udpTransferPath) comparable(now int64) bool {
	if now < p.quarantineUntil() || len(p.Samples) != defaultTransferSamplesPerPath {
		return false
	}
	for i, x := range p.Samples {
		for _, y := range p.Samples[:i] {
			if x.AttemptID == y.AttemptID || datagramWindowsOverlap(x.Sample, y.Sample) {
				return false
			}
		}
	}
	return true
}

func applyDatagramTransfer(view *runtimeEnhancementTargetLearningView, e runtimeEnhancementTargetLearningEntry, key runtimeEnhancementLearningKey, f RuntimeEnhancementTargetOutcome, witnessed *establishedDatagram, now int64) (runtimeEnhancementTargetLearningEntry, bool) {
	idx := slices.IndexFunc(e.candidates, func(c routing.ScopedNativeRankCandidate) bool { return c.Identity == f.CandidateIdentity })
	if idx < 0 || idx >= len(e.paths) {
		return e, false
	}
	ledger := cloneUDPTransferLedger(e.udpTransfer)
	if ledger == nil {
		ledger = &udpTransferLedger{Original: f.Query.OriginalCandidateIdentity}
	}
	if ledger.Original != f.Query.OriginalCandidateIdentity {
		return e, false
	}
	path := ledger.path(f.CandidateIdentity)
	if path == nil {
		ledger.Paths = append(ledger.Paths, udpTransferPath{Identity: f.CandidateIdentity})
		path = &ledger.Paths[len(ledger.Paths)-1]
	}
	path.inheritGuard(datagramBranchGuard(view, key, e.candidates[idx]))
	changed := false
	newExchange := f.AttemptID != path.LastAttempt && (f.ObservedAtUnixMS > path.LastAtUnixMS || f.ObservedAtUnixMS == path.LastAtUnixMS && (witnessed == nil || len(witnessed.windows) == 0))
	if newExchange {
		if f.Kind == routing.TargetFailureQUICInitialTimeout && path.LastKind == f.Kind && f.ObservedAtUnixMS-path.LastAtUnixMS <= defaultTransferDecisionTTLMS && f.ObservedAtUnixMS >= path.quarantineUntil() {
			path.retire(f.Kind, f.AttemptID, f.ObservedAtUnixMS)
		}
		path.LastKind, path.LastAttempt, path.LastAtUnixMS = f.Kind, f.AttemptID, f.ObservedAtUnixMS
		changed = true
	}
	if witnessed != nil && len(witnessed.windows) > 0 && f.StartedAtUnixMS >= path.quarantineUntil() {
		segment, collapse := qualifyDatagramWindows(witnessed.windows, f.StartedAtUnixMS, witnessed.exchange.ObservedAtUnixMS, now)
		if collapse > 0 {
			path.retire("udp_upload_dominant", f.AttemptID, collapse)
			changed = true
		} else if len(segment) > 0 && now-f.StartedAtUnixMS < defaultTransferDecisionTTLMS {
			sample := datagramSample(key, e.paths[idx], f, segment)
			// Restored history can be displayed, but only fresh private
			// associations may enter a new executable comparison.
			old := e.chainCaptures[f.CandidateIdentity]
			if old.custody == nil || !sameScopedSelectionChainMetadata(old.metadata, witnessed.capture.metadata) {
				path.Samples = nil
			}
			path.Samples = slices.DeleteFunc(path.Samples, func(s udpTransferSample) bool { return now-s.Sample.ObservedUnixNS/1e6 >= defaultTransferDecisionTTLMS })
			if transferSampleRate(sample) > 0 && path.reserveDestination(f, sample) {
				path.Samples = append(path.Samples, udpTransferSample{f.AttemptID, f.StartedAtUnixMS, witnessed.exchange.ObservedAtUnixMS, sample, slices.Clone(segment)})
				e.chainCaptures = maps.Clone(e.chainCaptures)
				if e.chainCaptures == nil {
					e.chainCaptures = map[string]runtimeScopedNativeChainCapture{}
				}
				e.chainCaptures[f.CandidateIdentity] = witnessed.capture
				d := f.Query.SpeedDestination
				if f.DestinationIsFakeIP || d.OriginAddress != witnessed.exchange.PeerIP {
					d.OriginAddress = ""
				}
				e = rememberSpeedWitness(e, sample.StreamSHA256, speedPriorSampleWitness{d, f.Query.Target.DNSValidUntilUnixMS, now, stableSpeedExit(f.NativeChain)})
				changed = true
			}
		}
	}
	if changed {
		e.udpTransfer = ledger
		propagateDatagramGuard(view, key, e.candidates[idx], *path, now, newExchange)
		if e.comparisonFence == nil {
			e.comparisonFence = &runtimeScopedComparisonWriteFence{}
		}
	}
	return e, changed
}

func validateUDPTransferLedger(entry runtimeEnhancementTargetCacheStoredEntry) error {
	l := entry.UDPTransfer
	if l == nil {
		return nil
	}
	invalid := ErrRuntimeEnhancementTargetLearning
	if entry.Key.Target.Protocol != routing.TargetUDP || entry.Transfer != nil || len(entry.Adoptions) != 0 || len(l.Paths) == 0 || len(l.Paths) > len(entry.Candidates) {
		return invalid
	}
	known := map[string]routing.BoundPathRef{}
	for i, c := range entry.Candidates {
		if i >= len(entry.Snapshot.Paths) {
			return invalid
		}
		known[c.Identity] = entry.Snapshot.Paths[i]
	}
	if _, ok := known[l.Original]; !ok {
		return invalid
	}
	seen := map[string]bool{}
	attempts := map[string]bool{}
	for _, p := range l.Paths {
		path, ok := known[p.Identity]
		if !ok || seen[p.Identity] || len(p.Samples) > defaultTransferSamplesPerPath || p.LastAtUnixMS <= 0 || p.LastAtUnixMS > entry.LastUsedUnixMS ||
			!runtimeCatalogBoundedText(p.LastAttempt, 256) || p.LastKind != "datagram_bidirectional" && p.LastKind != routing.TargetFailureQUICInitialTimeout {
			return invalid
		}
		seen[p.Identity] = true
		if p.LastAtUnixMS > math.MaxInt64-defaultTransferDecisionTTLMS {
			return invalid
		}
		if p.RetiredAtUnixMS != 0 {
			if p.RetiredAtUnixMS < 0 || p.RetiredAtUnixMS > entry.LastUsedUnixMS || p.RetiredAtUnixMS > math.MaxInt64-defaultTransferDecisionTTLMS ||
				!runtimeCatalogBoundedText(p.RetiredAttempt, 256) || p.RetiredBy != "udp_upload_dominant" && p.RetiredBy != routing.TargetFailureQUICInitialTimeout {
				return invalid
			}
		} else if p.RetiredAttempt != "" || p.RetiredBy != "" {
			return invalid
		}
		for _, s := range p.Samples {
			v := s.Sample
			if attempts[s.AttemptID] || !runtimeCatalogBoundedText(s.AttemptID, 256) || s.StartedAtUnixMS < p.quarantineUntil() ||
				v.Path != path || !validScopedDatagramPeer(entry.Key.Target, v.RequestedAddress, entry.Key.Target.Port) || v.TrialIdentitySHA256 != "" || len(v.AdapterChain) == 0 || !validScopedDatagramChain(v.AdapterChain) ||
				v.StreamSHA256 != speedPriorHash([]any{entry.Key, s.AttemptID, s.StartedAtUnixMS}) {
				return invalid
			}
			attempts[s.AttemptID] = true
			for _, exchange := range entry.DatagramAttempts {
				if exchange.AttemptID == s.AttemptID && (exchange.Stage != "" && exchange.Stage != "matched_bidirectional" || exchange.CandidateIdentity != p.Identity ||
					exchange.StartedAtUnixMS != s.StartedAtUnixMS || exchange.ObservedAtUnixMS != s.MatchedAtUnixMS || exchange.PeerIP != v.RequestedAddress || !slices.Equal(exchange.AdapterChain, v.AdapterChain)) {
					return invalid
				}
			}
			run, _ := qualifyDatagramWindows(s.Windows, s.StartedAtUnixMS, s.MatchedAtUnixMS, entry.LastUsedUnixMS)
			if len(run) == 0 || len(run) != len(s.Windows) {
				return invalid
			}
			var bytes int64
			for _, w := range run {
				bytes += int64(w.DownloadBytes)
			}
			if v.Windows != uint32(len(run)) || v.ElapsedNS != int64(len(run))*int64(time.Second) || v.DownloadBytes != bytes ||
				v.StartedUnixNS != run[0].StartedUnixNS || v.ObservedUnixNS != v.StartedUnixNS+v.ElapsedNS || transferSampleRate(v) == 0 {
				return invalid
			}
		}
	}
	return nil
}

func scopedEntryComparison(e runtimeEnhancementTargetLearningEntry, k runtimeEnhancementLearningKey, now int64, capture ...*runtimeTransferComparedSamples) *routing.TargetTransferComparison {
	if k.Target.Protocol == routing.TargetUDP {
		var groups runtimeTransferComparedSamples
		c := udpTransferComparison(k, e.udpTransfer, now, &groups)
		if c == nil {
			return nil
		}
		for _, group := range [][]runtimeTransferSample{groups.baseline, groups.candidate} {
			for _, s := range group {
				if _, ok := e.speedSamples[s.StreamSHA256]; !ok {
					return nil
				}
			}
		}
		if len(capture) > 0 {
			*capture[0] = groups
		}
		return c
	}
	_, c := scopedTransferSelectedComparison(e.transfer, now, capture...)
	return c
}

func udpTransferReadEvidence(entry runtimeEnhancementTargetCacheStoredEntry, now int64) *RuntimeEnhancementTargetTransferEvidence {
	l := entry.UDPTransfer
	v := &RuntimeEnhancementTargetTransferEvidence{State: "collecting", HistoricalOnly: true}
	var samples []runtimeTransferSample
	for _, p := range l.Paths {
		for _, s := range p.Samples {
			if now >= s.Sample.ObservedUnixNS/1e6+defaultTransferDecisionTTLMS {
				continue
			}
			samples = append(samples, s.Sample)
			at := s.Sample.StartedUnixNS / 1e6
			if v.CreatedAtUnixMS == 0 || at < v.CreatedAtUnixMS {
				v.CreatedAtUnixMS = at
			}
			v.ValidUntilUnixMS = max(v.ValidUntilUnixMS, s.Sample.ObservedUnixNS/1e6+defaultTransferDecisionTTLMS)
		}
		if now < p.quarantineUntil() && (v.Withdrawal == nil || v.Withdrawal.ObservedAtUnixMS < p.RetiredAtUnixMS) {
			v.State = "preference_retired"
			v.Withdrawal = &RuntimeEnhancementTargetTransferWithdrawal{ReasonCode: p.RetiredBy, AttemptID: p.RetiredAttempt, ObservedAtUnixMS: p.RetiredAtUnixMS}
			if v.CreatedAtUnixMS == 0 || p.RetiredAtUnixMS < v.CreatedAtUnixMS {
				v.CreatedAtUnixMS = p.RetiredAtUnixMS
			}
			v.ValidUntilUnixMS = max(v.ValidUntilUnixMS, p.quarantineUntil())
		}
	}
	if v.CreatedAtUnixMS == 0 {
		return nil
	}
	for _, p := range runtimeTransferPathSummaries(samples, nil) {
		v.Paths = append(v.Paths, scopedTransferReadPath(entry, p))
	}
	if c := udpTransferComparison(entry.Key, l, now); c != nil && v.Withdrawal == nil {
		v.State = "comparison_ready"
		v.ComparisonIdentitySHA256 = scopedTransferComparisonIdentity(entry.Key, runtimeTransferDecision{}, c)
		v.RequestedDestinationRelation = map[routing.RequestedDestinationRelation]string{routing.TransferSameRequestedDestination: "same", routing.TransferChangedRequestedDestination: "changed", routing.TransferOriginUnobserved: "unobserved"}[c.RequestedDestinationRelation]
	}
	return v
}

// A grant may cover multiple rule occurrences. They keep independent positive
// samples, but a branch's verified timeout sequence and quarantine span those
// occurrences on the same network and exact protocol-bearing target.
func sameDatagramGuardScope(a, b runtimeEnhancementLearningKey) bool {
	return a.Target == b.Target && a.Scope.ProfileID == b.Scope.ProfileID && a.Scope.Lineage == b.Scope.Lineage &&
		a.Scope.RecordSHA256 == b.Scope.RecordSHA256 && a.Scope.Network == b.Scope.Network
}

func sameDatagramGuardBranch(a, b routing.ScopedNativeRankCandidate, sameKey bool) bool {
	if a.Direction != b.Direction || a.SemanticSHA256 != b.SemanticSHA256 {
		return false
	}
	return validConfigurationRevision(a.SemanticSHA256) || sameKey && a.Identity == b.Identity
}

// A publication may contain several rules for the same grant and target.
// Build the exclusion set from one immutable snapshot for the whole
// candidate window. Skip unrelated keys *before* retrieving the (large)
// learning entry. Keep identities, not order indices, as Rank may reorder.
type datagramExclusions struct {
	ids [routing.MaxRoutePlanCandidates]string
	n   int
}

func datagramCooldowns(view *runtimeEnhancementTargetLearningView, key runtimeEnhancementLearningKey, candidates []routing.ScopedNativeRankCandidate, now int64) datagramExclusions {
	var blocked datagramExclusions
	if view == nil {
		return blocked
	}
	if len(candidates) > len(blocked.ids) {
		blocked.n = -1
		return blocked
	}
	for k := range view.entries {
		if !sameDatagramGuardScope(k, key) {
			continue
		}
		e := view.entries[k]
		if e.udpTransfer == nil {
			continue
		}
		for _, other := range e.candidates {
			p := e.udpTransfer.path(other.Identity)
			if p == nil || p.quarantineUntil() <= now {
				continue
			}
			for _, c := range candidates {
				if sameDatagramGuardBranch(c, other, k == key) && !blocked.has(c.Identity) {
					blocked.ids[blocked.n] = c.Identity
					blocked.n++
				}
			}
		}
	}
	return blocked
}

func (b *datagramExclusions) has(id string) bool {
	return b.n < 0 || b.n > 0 && slices.Contains(b.ids[:b.n], id)
}

// Retain the actual first path as the baseline. If it is on cooldown,
// ordinary routing (including failover) stands, without a timing override.
func (b *datagramExclusions) eligible(ids []string, dst *[routing.MaxRoutePlanCandidates]string) []string {
	if len(ids) == 0 || len(ids) > len(dst) || b.has(ids[0]) {
		return nil
	}
	if b.n == 0 {
		return ids
	}
	out := dst[:0]
	for _, id := range ids {
		if !b.has(id) {
			out = append(out, id)
		}
	}
	return out
}

func datagramBranchGuard(view *runtimeEnhancementTargetLearningView, key runtimeEnhancementLearningKey, candidate routing.ScopedNativeRankCandidate) udpTransferPath {
	var guard udpTransferPath
	if view == nil {
		return guard
	}
	for k := range view.entries {
		if !sameDatagramGuardScope(k, key) {
			continue
		}
		e := view.entries[k]
		if e.udpTransfer == nil {
			continue
		}
		for _, other := range e.candidates {
			if !sameDatagramGuardBranch(candidate, other, k == key) {
				continue
			}
			path := e.udpTransfer.path(other.Identity)
			if path == nil {
				continue
			}
			if path.LastAtUnixMS > guard.LastAtUnixMS || path.LastAtUnixMS == guard.LastAtUnixMS && path.LastKind == "datagram_bidirectional" {
				guard.LastAtUnixMS, guard.LastKind, guard.LastAttempt = path.LastAtUnixMS, path.LastKind, path.LastAttempt
			}
			if path.RetiredAtUnixMS > guard.RetiredAtUnixMS {
				guard.retire(path.RetiredBy, path.RetiredAttempt, path.RetiredAtUnixMS)
			}
		}
	}
	return guard
}

func (p *udpTransferPath) inheritGuard(guard udpTransferPath) {
	if guard.LastAtUnixMS > p.LastAtUnixMS || guard.LastAtUnixMS == p.LastAtUnixMS && guard.LastKind == "datagram_bidirectional" {
		p.LastAtUnixMS, p.LastKind, p.LastAttempt = guard.LastAtUnixMS, guard.LastKind, guard.LastAttempt
	}
	if guard.RetiredAtUnixMS > p.RetiredAtUnixMS {
		p.retire(guard.RetiredBy, guard.RetiredAttempt, guard.RetiredAtUnixMS)
	}
}

func propagateDatagramGuard(view *runtimeEnhancementTargetLearningView, key runtimeEnhancementLearningKey, candidate routing.ScopedNativeRankCandidate, path udpTransferPath, now int64, newExchange bool) {
	for k, e := range view.entries {
		if k == key || e.udpTransfer == nil || !sameDatagramGuardScope(k, key) {
			continue
		}
		for _, other := range e.candidates {
			if !sameDatagramGuardBranch(candidate, other, false) {
				continue
			}
			local := e.udpTransfer.path(other.Identity)
			if local == nil {
				continue
			}
			advance := newExchange && path.LastAtUnixMS >= local.LastAtUnixMS && path.LastAttempt != local.LastAttempt
			if !advance && path.RetiredAtUnixMS <= local.RetiredAtUnixMS {
				continue
			}
			e.udpTransfer = cloneUDPTransferLedger(e.udpTransfer)
			shared := e.udpTransfer.path(other.Identity)
			shared.inheritGuard(path)
			if advance {
				shared.LastAtUnixMS, shared.LastKind, shared.LastAttempt = path.LastAtUnixMS, path.LastKind, path.LastAttempt
			}
			e.lastUsed = now
			view.entries[k] = e
		}
	}
}
