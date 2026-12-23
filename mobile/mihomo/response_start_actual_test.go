package mihomo

import (
	"bytes"
	"crypto/sha256"
	"crypto/tls"
	"encoding/binary"
	C "github.com/metacubex/mihomo/constant"
	"github.com/metacubex/mihomo/tunnel"
	"io"
	"net"
	"net/netip"
	"os"
	"strings"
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

// A peer can reject a ClientHello even when the path does not support a
// pre-business race. Compare the exact same response on a non-TLS stream.
func TestScopedResponseStartRejectsTLSAlertOnOrdinaryRelay(t *testing.T) {
	l := newScopedTransferNativeLab(t)
	alert := []byte{21, 3, 3, 0, 2, 2, 40}
	l.slow.mu.Lock()
	l.slow.respondTCP = func(c net.Conn) {
		var head [5]byte
		if _, err := io.ReadFull(c, head[:]); err != nil {
			return
		}
		if head[0] == 22 {
			if _, err := io.CopyN(io.Discard, c, int64(binary.BigEndian.Uint16(head[3:]))); err != nil {
				return
			}
		} else if string(head[:]) != "plain" {
			return
		}
		_, _ = c.Write(alert)
	}
	l.slow.mu.Unlock()

	const host = "scope.example"
	timed := 0
	for i := 0; i < 6; i++ {
		hello := i < 3
		client, ingress := net.Pipe()
		m := &C.Metadata{Type: C.INNER, NetWork: C.TCP, DNSMode: C.DNSNormal, Host: host,
			DstIP: netip.MustParseAddr("198.51.100.10"), DstPort: 80, SrcIP: netip.MustParseAddr("127.0.0.1"), SrcPort: uint16(32100 + i)}
		done := make(chan struct{})
		go func() { tunnel.Tunnel.HandleTCPConn(ingress, m); close(done) }()
		_ = client.SetDeadline(time.Now().Add(3 * time.Second))
		if hello {
			s := tls.Client(client, &tls.Config{ServerName: host, MinVersion: tls.VersionTLS12, MaxVersion: tls.VersionTLS12, CurvePreferences: []tls.CurveID{tls.CurveP256}})
			if err := s.Handshake(); err == nil || !strings.Contains(err.Error(), "handshake failure") {
				t.Fatal("expected the original peer alert", err)
			}
		} else {
			if _, err := io.WriteString(client, "plain"); err != nil {
				t.Fatal(err)
			}
			got := make([]byte, len(alert))
			if _, err := io.ReadFull(client, got); err != nil || !bytes.Equal(got, alert) {
				t.Fatal("opaque reply changed", err)
			}
		}
		_ = client.Close()
		select {
		case <-done:
		case <-time.After(2 * time.Second):
			t.Fatal("relay did not close")
		}
		if m.RouteScopedExecution == nil || l.slow.tcpConnects.Load() != int64(i+1) || l.fast.tcpConnects.Load() != 0 {
			t.Fatal("unexpected extra dial or missing execution")
		}
		rows := DrainScopedEnhancementTCPOutcomes(64)
		var terminal *appservice.RuntimeEnhancementTargetFlow
		for _, r := range rows {
			f := r.Facts()
			if f.Kind != "transport_closed" {
				continue
			}
			if terminal != nil || f.UploadBytes == 0 || f.DownloadBytes != uint64(len(alert)) || f.TLSReplyExcluded != hello {
				t.Fatal("lost terminal, classification or counters", i, f.UploadBytes, f.DownloadBytes, f.TLSReplyExcluded)
			}
			provider, ok := r.(appservice.RuntimeEnhancementResponseStartTimingWitness)
			if !ok {
				t.Fatal("missing response timing provider")
			}
			if _, valid := provider.ResponseStartTiming(); valid {
				if hello {
					t.Fatal("rejection produced a timing receipt")
				}
				timed++
			}
			l.query, terminal = f.Query, f.Flow
		}
		scopedTransferIngestLiveOriginalRows(t, l.learner, rows)
		if terminal == nil || !terminal.TerminalSettled() {
			t.Fatal("missing settlement", i)
		}
		if i == 2 {
			session := installedScopedEnhancements.Load().sessions[0]
			health, _ := l.learner.Read(session.lease, l.query, time.Now().UnixMilli())
			for _, row := range health.Health {
				h := row.Health
				if h.ResponseStartSampleCount > 0 || h.ShortExchangeSampleCount > 0 || h.ConsecutiveFailures > 0 || h.AvailabilityConfidenceBPS > 0 {
					t.Fatal("rejected handshakes affected health", h)
				}
			}
		}
	}
	// All three ordinary exchanges prove delivery. Their independent
	// timing prior requires three receipts with Write completed before
	// Read. Never backfill a timing for a faster, concurrent reply.
	var wantTimings uint32
	if timed == 3 {
		wantTimings = 3
	}
	health := l.health(t)
	for _, row := range health.Health {
		if row.Identity == l.query.OriginalCandidateIdentity && row.Health.ResponseStartSampleCount == wantTimings &&
			row.Health.EvidenceCount == 3 && row.Health.ConsecutiveFailures == 0 && row.Health.AvailabilityConfidenceBPS > 0 {
			return
		}
	}
	t.Fatal("only the three opaque replies should count", timed, health)
}
