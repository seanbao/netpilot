package appservice

import (
	"fmt"
	"testing"
	"time"
)

// Controlled trusted-Native-port fixture for Core response-start composition.
// The original JSON values remain diagnostics; this explicitly independent
// typed fixture is not an actual VLESS/AnyTLS socket, target TCP RTT, proxy ACK,
// TLS/HTTP/business success or proof that the overall Goal is complete.
type currentScenarioResponseStartWitness struct {
	*enhancementLearningTestWitness
	timing RuntimeEnhancementResponseStartTiming
}

func (w *currentScenarioResponseStartWitness) ResponseStartTiming() (RuntimeEnhancementResponseStartTiming, bool) {
	return w.timing, true
}

func currentScenarioResponseStart(t *testing.T, f currentManualFixture, candidate int, prefix string, waitingMS int64) {
	t.Helper()
	if waitingMS <= 0 || waitingMS > 500 || candidate < 0 || candidate >= len(f.query.Candidates) {
		t.Fatal("scenario requires original positive prompt response-start fixture", candidate, waitingMS)
	}
	identity := f.query.Candidates[candidate].Identity
	chain := f.chains[identity]
	if chain == nil || !chain.NativeCurrent() {
		t.Fatal("current original private candidate chain missing")
	}
	for stream := 0; stream < 3; stream++ {
		if f.clock.Load()+1010 >= f.lease.Binding().ValidUntilUnixMS {
			t.Fatal("scenario response fixture would leave original admitted scope; no renewal permitted")
		}
		flow := scopedChainOpenedForTest(t, f.learner, f.lease, f.query, f.clock,
			fmt.Sprintf("%s-independent-%d", prefix, stream), identity, nil, chain)
		original := flow.private.facts
		finished := original.StartedAtUnixMS + waitingMS
		observed := original.StartedUnixNS + int64(time.Second)
		if finished <= original.StartedAtUnixMS || finished*1_000_000 > observed {
			t.Fatal("original response interval not contained in its actual independent window")
		}
		facts := cloneScopedTransferFacts(original)
		facts.Flow, facts.Kind = flow, "transport_progress"
		facts.ObservedUnixNS, facts.ObservedAtUnixMS = observed, observed/1_000_000
		facts.ElapsedMS = 1000 // Transport window duration is never the waiting measurement.
		facts.UploadBytes, facts.DownloadBytes = 7, 11
		facts.Windows = []RuntimeEnhancementTransferWindow{{Sequence: 1, StartedUnixNS: original.StartedUnixNS,
			ObservedUnixNS: observed, ElapsedNS: int64(time.Second), UploadEndBytes: 7, DownloadEndBytes: 11}}
		f.clock.Store(facts.ObservedAtUnixMS)
		plain := &enhancementLearningTestWitness{lease: flow.private.lease, current: true, facts: facts}
		if _, accepted := scopedResponseStartTiming(plain, facts); accepted {
			t.Fatal("plain transport elapsed/bytes automatically became response timing")
		}
		witness := &currentScenarioResponseStartWitness{enhancementLearningTestWitness: plain,
			timing: RuntimeEnhancementResponseStartTiming{AttemptID: original.AttemptID, CandidateIdentity: identity,
				StartedAtUnixMS: original.StartedAtUnixMS, FinishedAtUnixMS: finished, Elapsed: time.Duration(waitingMS) * time.Millisecond}}
		result, err := f.learner.Ingest(t.Context(), []RuntimeEnhancementTargetOutcomeWitness{witness})
		if err != nil || result.Accepted != 1 || result.Ignored != 0 {
			t.Fatal("independent original response/window custody rejected", result, err)
		}
	}
	health, hot := f.learner.Read(f.lease, f.query, f.clock.Load())
	if !hot {
		t.Fatal("three independent current bidirectional response streams unavailable")
	}
	found := false
	for _, row := range health.Health {
		if row.Identity != identity {
			continue
		}
		found = true
		if row.Health.ResponseStartSampleCount != 3 || row.Health.ResponseStartWaitingP50MS != uint32(waitingMS) ||
			row.Health.ConnectLatencyP50MS != 0 || row.Health.ConnectLatencyP95MS != 0 ||
			row.Health.ProxySetupSampleCount != 0 || row.Health.ProxySetupLatencyP50MS != 0 {
			t.Fatal("response-start mislabeled RTT/ACK or pooled/rebased independent streams", row)
		}
	}
	if !found {
		t.Fatal("response-start fixture crossed original target/candidate")
	}
}
