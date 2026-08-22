package mihomo

import (
	"crypto/sha256"
	"os"
	"testing"

	"github.com/seanbao/netpilot/internal/appservice"
)

// Actual scoped native SOCKS command ACKs, actual full HTTP business bodies and
// the production queue/Core ingest. Host composition, not Android or proxy RTT.
func TestScopedProxySetupPriorActualSOCKSAcknowledgementsStaySeparateFromTargetTCP(t *testing.T) {
	l := newScopedTransferNativeLab(t)
	scopedTransferTraceOriginalSelection(t)
	acks := map[string]bool{}
	for i := 0; i < 3; i++ {
		body, m, err := scopedTransferNativeExchange(t, "scope.example")
		if err != nil || sha256.Sum256(body) != sha256.Sum256(l.slow.body) || m.RouteScopedExecution == nil {
			t.Fatalf("actual original scoped response: attempt=%d error=%v bytes=%d hash_equal=%t scoped_execution=%t slow_connections=%d fast_connections=%d slow_requests=%d fast_requests=%d", i, err, len(body), sha256.Sum256(body) == sha256.Sum256(l.slow.body), m.RouteScopedExecution != nil, l.slow.tcpConnects.Load(), l.fast.tcpConnects.Load(), l.slow.httpRequests.Load(), l.fast.httpRequests.Load())
		}
		rows := DrainScopedEnhancementTCPOutcomes(64)
		for _, w := range rows {
			facts := w.Facts()
			l.query = facts.Query
			if facts.Flow == nil {
				continue
			}
			provider, ok := w.(appservice.RuntimeEnhancementProxySetupTimingWitness)
			if !ok {
				t.Fatal("actual native outcome lacks private proxy setup facet")
			}
			timing, valid := provider.ProxySetupTiming()
			if !valid || timing.AttemptID != facts.AttemptID || timing.CandidateIdentity != facts.CandidateIdentity || timing.Protocol != "socks5_connect" || timing.Elapsed <= 0 || timing.FinishedAtUnixMS > facts.ObservedAtUnixMS {
				t.Fatalf("real command ACK private provenance missing: %+v valid=%v", timing, valid)
			}
			acks[timing.AttemptID] = true
		}
		scopedTransferIngestLiveOriginalRows(t, l.learner, rows)
	}
	h := l.health(t)
	if len(acks) != 3 || len(h.Health) == 0 {
		t.Fatal("three independent actual SOCKS acknowledgements missing", len(acks))
	}
	qualified := false
	for _, row := range h.Health {
		if row.Identity != l.query.OriginalCandidateIdentity {
			continue
		}
		if row.Health.ConnectLatencyP50MS != 0 || row.Health.ConnectLatencyP95MS != 0 || row.Health.ProxySetupSampleCount != 3 || row.Health.ProxySetupLatencyP50MS == 0 {
			t.Fatalf("real proxy waiting prior became target TCP RTT or lost its independent samples: %+v", row)
		}
		qualified = true
	}
	if !qualified || l.slow.tcpConnects.Load() != 3 || l.slow.httpRequests.Load() != 3 || l.fast.tcpConnects.Load() != 0 {
		t.Fatal("proxy observation created probes/replay or changed baseline request count")
	}
	if h.Trial == nil || h.Trial.Metadata().MaxNewConnections != 3 || h.Trial.Metadata().MaxConcurrentConnections != 1 {
		t.Fatal("measurement lost the ordinary finite transfer trial")
	}
	// Capture the whole production OP162 envelope, never patch historical
	// fixture headers. Consumer gates must use these actual socket/Core bytes.
	directory := os.Getenv("NETPILOT_PROXY_SETUP_FIXTURE_DIR")
	if directory != "" {
		if err := os.MkdirAll(directory, 0700); err != nil {
			t.Fatal(err)
		}
	}
	page := exportScopedF8Read(t, l, directory, "proxy-setup-current")
	priors := page.Entries[0].SetupPriors
	if len(priors) != 1 || priors[0].CandidateIdentity != l.query.OriginalCandidateIdentity || priors[0].Protocol != "socks5_connect" ||
		priors[0].SampleCount != 3 || priors[0].WaitingP50Ms == 0 || priors[0].LastObservedUnixMs > page.SnapshotUnixMs {
		t.Fatal("actual protocol command observations did not reach the public diagnostic", priors)
	}
}
