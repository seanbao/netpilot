package mihomo

import (
	"crypto/sha256"
	"os"
	"testing"
	"time"

	"github.com/seanbao/netpilot/internal/appservice"
)

// Production Native wrapper/queue/facade over an actual complete SOCKS-backed
// original request. Waiting remains a separate observation, not TCP/HTTP RTT.
func TestScopedResponseStartActualFacadeKeepsOriginalWaitingSeparate(t *testing.T) {
	l := newScopedTransferNativeLab(t)
	scopedTransferTraceOriginalSelection(t)
	measuredAttempts := map[string]bool{}
	for attempt := 0; attempt < 3; attempt++ {
		body, metadata, err := scopedTransferNativeExchange(t, "scope.example")
		if err != nil || sha256.Sum256(body) != sha256.Sum256(l.slow.body) || metadata.RouteScopedExecution == nil {
			t.Fatalf("actual original scoped response: attempt=%d error=%v bytes=%d hash_equal=%t scoped_execution=%t slow_connections=%d fast_connections=%d slow_requests=%d fast_requests=%d", attempt, err, len(body), sha256.Sum256(body) == sha256.Sum256(l.slow.body), metadata.RouteScopedExecution != nil, l.slow.tcpConnects.Load(), l.fast.tcpConnects.Load(), l.slow.httpRequests.Load(), l.fast.httpRequests.Load())
		}
		rows := DrainScopedEnhancementTCPOutcomes(64)
		measured := false
		for _, witness := range rows {
			facts := witness.Facts()
			l.query = facts.Query
			if facts.Flow == nil {
				continue
			}
			provider, ok := witness.(appservice.RuntimeEnhancementResponseStartTimingWitness)
			if !ok {
				t.Fatal("production facade lacks optional response-start source")
			}
			value, valid := provider.ResponseStartTiming()
			if !valid {
				continue
			}
			if value.AttemptID != facts.AttemptID || value.CandidateIdentity != facts.CandidateIdentity || value.Elapsed <= 0 || value.Elapsed > 120*time.Second ||
				value.FinishedAtUnixMS > facts.ObservedAtUnixMS || value.StartedAtUnixMS > facts.StartedAtUnixMS ||
				facts.Kind != "transport_progress" && facts.Kind != "transport_closed" {
				t.Fatal("waiting source lost its actual original actor/flow/time/event join", value, facts.Kind)
			}
			measured = true
			measuredAttempts[facts.AttemptID] = true
			if value.Elapsed >= 3*time.Second {
				t.Fatal("first-response waiting was replaced by complete-body/connection lifetime", value.Elapsed)
			}
		}
		if !measured || l.slow.tcpConnects.Load() != int64(attempt+1) || l.slow.httpRequests.Load() != int64(attempt+1) || l.fast.tcpConnects.Load() != 0 {
			t.Fatal("actual optional observation missing or added a probe/replay/alternate")
		}
		scopedTransferIngestLiveOriginalRows(t, l.learner, rows)
	}
	health := l.health(t)
	if len(measuredAttempts) != 3 {
		t.Fatal("three independent original response-start receipts absent", len(measuredAttempts))
	}
	qualified := false
	for _, row := range health.Health {
		if row.Identity == l.query.OriginalCandidateIdentity {
			qualified = row.Health.ResponseStartSampleCount == 3 && row.Health.ResponseStartWaitingP50MS > 0 && row.Health.ConnectLatencyP50MS == 0
		}
	}
	if !qualified {
		t.Fatal("actual original response-start measurements did not reach independent Core prior", health)
	}
	directory := os.Getenv("NETPILOT_RESPONSE_START_FIXTURE_DIR")
	if directory != "" {
		if err := os.MkdirAll(directory, 0700); err != nil {
			t.Fatal(err)
		}
	}
	page := exportScopedF8Read(t, l, directory, "response-start-current")
	priors := page.Entries[0].ResponseStartPriors
	if len(priors) != 1 || priors[0].SampleCount != 3 || priors[0].MeasurementKind != "dial_to_first_down" || priors[0].WaitingP50Ms == 0 || priors[0].SourceCurrent == nil || !*priors[0].SourceCurrent || priors[0].EligibleForRank == nil || !*priors[0].EligibleForRank {
		t.Fatal("actual OP162 did not project the original captured current I/O source", priors)
	}
}
