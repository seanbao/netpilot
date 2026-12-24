package appservice

import (
	"slices"
	"time"

	"github.com/seanbao/netpilot/internal/routing"
)

// Bound the total number of intervals across networks, targets and exits.
// No socket handle, native custody, payload or new durable ID lives here.
// The immutable view is changed only after the normal final receipt fences.
// Clear, eviction, restart and chain retirement may freely discard the index.
const transportLifetimeMS = 90_000

type transportHistory struct {
	samples [128]*transportRecord
	count   int
}

// Keep the immutable index ordered at publication. A selection only reads
// the newest independent sites that can still affect it. A stale receipt
// cannot evict a newer row, including with a delayed batch or clock change.
func (h *transportHistory) add(r *transportRecord) {
	at := 0
	for at < h.count && h.samples[at].end > r.end {
		at++
	}
	if at == len(h.samples) {
		return
	}
	h.count = min(h.count+1, len(h.samples))
	copy(h.samples[at+1:h.count], h.samples[at:h.count-1])
	h.samples[at] = r
}

type transportRecord struct {
	sensor               RuntimeTransportObservation
	scope                trialScope
	target               string
	path                 routing.ScopedNativeRankCandidate
	chain                RuntimeEnhancementTargetNativeChainMetadata
	start, end, until    int64
	rawFailure, excluded bool
	tlsRace              bool
	review               transportVerdict
	veto                 string
}

func stageTransport(s RuntimeTransportObservation, k runtimeEnhancementLearningKey, f RuntimeEnhancementTargetOutcome, until int64) (r *transportRecord) {
	if s.AttemptID == "" {
		return nil
	}
	if s.Terminal == "" && s.AtUnixMS == 0 && f.Kind != "datagram_bidirectional" {
		return nil
	}
	r = &transportRecord{sensor: s, scope: trialScopeFor(k, f.Query), target: k.Target.Value, start: f.StartedAtUnixMS, end: f.ObservedAtUnixMS,
		until: min(until, f.ObservedAtUnixMS+transportLifetimeMS), rawFailure: f.CloseFailed,
		excluded: f.TLSReplyExcluded || f.Trial != nil}
	if f.Selection != nil {
		r.tlsRace = f.Selection.ActualAttemptLane == "tls_hello_race"
	}
	for _, c := range f.Query.Candidates {
		if c.Identity == s.CandidateIdentity {
			r.path = c
			break
		}
	}
	// Current() authenticated the actual leaf. A missing or malformed chain
	// can still supply process diagnostics, never a transferable observation.
	if f.NativeChain != nil {
		defer func() {
			if recover() != nil {
				r.chain = RuntimeEnhancementTargetNativeChainMetadata{}
			}
		}()
		m := f.NativeChain.Metadata()
		if scopedNativeChainMetadataValid(m) && slices.Equal(m.AdapterChain, f.AdapterChain) {
			r.chain = cloneScopedNativeChainMetadata(m)
		}
	}
	return r
}

func (r *transportRecord) key() runtimeEnhancementLearningKey {
	k := r.scope.key
	k.Target.Value = r.target
	return k
}

func (r *transportRecord) retained(v *runtimeEnhancementTargetLearningView, now int64) bool {
	if r == nil || r.excluded || r.target == "" || r.end > now || r.until <= now || r.path.Identity == "" || len(r.chain.AdapterChain) == 0 {
		return false
	}
	k := r.key()
	e, ok := v.entries[k]
	return ok && e.nativeAuthenticated && scopedComparisonWriteCurrent(e) && !scopedTransferChainWithdrawn(e) &&
		slices.Contains(e.candidates, r.path) && !runtimeEnhancementTargetCleared(v, k, r.start)
}

func (v *runtimeEnhancementTargetLearningView) indexTransport(previous *runtimeEnhancementTargetLearningView, batch []scopedAdmission, now int64) {
	var old *transportHistory
	if previous != nil && previous.observedAt <= now {
		old = previous.transport
	}
	v.transport = old
	// Remove expired rows at the next publication, even if the new batch
	// carries no sensor. A clear or retirement has its own fresh view.
	if old != nil && old.count > 0 && old.samples[old.count-1].until <= now {
		v.transport = new(transportHistory)
		for _, r := range old.samples[:old.count] {
			if r.until > now {
				v.transport.samples[v.transport.count] = r
				v.transport.count++
			}
		}
	}
	for _, a := range batch {
		r := a.transport
		if r == nil {
			continue
		}
		if a.flow != nil {
			if a.flow.private == nil || a.flow.private.key != r.key() {
				continue
			}
			if _, ok := v.entries[a.flow.private.key]; !ok {
				continue
			}
		}
		transportTotals.record(r, a)
		r.review = reviewTransport(a, r, v)
		if !r.retained(v, now) || r.sensor.AtUnixMS == 0 && r.review == 0 && r.veto == "" && !r.abnormal() {
			continue
		}
		if v.transport == old {
			v.transport = new(transportHistory)
			if old != nil {
				*v.transport = *old
			}
		}
		v.transport.add(r)
	}
}

// A zero-code stop with incomplete I/O cannot certify delivery, nor
// penalize the whole tunnel. Its independent numeric interval is still useful.
func (r *transportRecord) vetoNode() bool {
	return r.sensor.Terminal != "peer_stop_late_write" && r.sensor.Terminal != "peer_stop_io" && r.sensor.Terminal != "peer_stop_unconfirmed" && r.abnormal()
}
func (r *transportRecord) abnormal() bool {
	switch r.sensor.Terminal {
	case "peer_reset", "peer_stop_late_write", "peer_stop_io", "peer_stop_unconfirmed", "io_error", "other_error":
		return true
	}
	return r.rawFailure && r.sensor.Terminal != "peer_stop_eof"
}

// Use separate transport units. A single retransmission, a corrected loss,
// missing counters or a lone slow RTT cannot prove persistent congestion.
func (s RuntimeTransportObservation) cost() challengerCost {
	if s.AtUnixMS <= 0 || s.Correction {
		return challengerUnknown
	}
	bad := s.Retransmitted
	if s.Kind == "quic" {
		bad = s.Lost
	}
	if s.Congested || s.RTT >= 250*time.Millisecond || s.Deviation >= 100*time.Millisecond ||
		bad >= 2 && s.Sent >= bad && bad*100 >= s.Sent*3 {
		return challengerLate
	}
	if s.RTT <= 100*time.Millisecond && s.Deviation <= 40*time.Millisecond && bad == 0 {
		return challengerPrompt
	}
	return challengerUnknown
}

type transportClass struct {
	kind                       string
	family                     uint8
	shared, reused, concurrent bool
}

func (s RuntimeTransportObservation) class() transportClass {
	return transportClass{s.Kind, s.Family, s.Shared, s.Reused, s.Concurrent}
}

// Common degradation is a reason to abstain from a node-specific decision.
// Count only one most recent interval per independent proxy leaf or DIRECT
// target. The environment can only veto, never select a direction.
func (v *runtimeEnhancementTargetLearningView) networkPressure(k runtimeEnhancementLearningKey, family uint8, now int64) bool {
	if v == nil || v.transport == nil || family == 0 {
		return false
	}
	type peer struct {
		direct bool
		id     string
	}
	var peers [8]peer
	n, bad := 0, 0
	for _, r := range v.transport.samples[:v.transport.count] {
		if now-r.end > 20_000 {
			break
		}
		if r.sensor.Family != family || r.sensor.AtUnixMS == 0 || now-r.sensor.AtUnixMS > 20_000 ||
			len(r.chain.AdapterChain) == 0 || r.scope.key.Scope.Network != k.Scope.Network ||
			r.scope.key.Scope.ProfileID != k.Scope.ProfileID || r.scope.key.Scope.ConfigurationRevision != k.Scope.ConfigurationRevision {
			continue
		}
		p := peer{id: r.chain.AdapterChain[0]}
		if r.path.Direction == "direct" {
			p = peer{true, r.target}
		}
		if slices.Contains(peers[:n], p) || !r.retained(v, now) {
			continue
		}
		peers[n] = p
		n++
		if r.sensor.cost() == challengerLate {
			bad++
		}
		if n == len(peers) {
			break
		}
	}
	return bad >= 3 && bad*4 >= n*3
}
