//go:build netpilot_native_composition

package netpilot

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/seanbao/netpilot/internal/appservice"
	"github.com/seanbao/netpilot/internal/model"
	native "github.com/seanbao/netpilot/mobile/mihomo"
)

// Reproduce a burst of requests to ONE hot target. Different targets would
// never exercise the health history's discard watermark. There is no forced
// flush: the real process worker must consume the final wake on its own.
func TestNativeCompositionLearningBurst(t *testing.T) {
	for _, group := range []string{"fallback", "url-test"} {
		t.Run(group, func(t *testing.T) {
			const total, workers = 120, 12
			service, err := appservice.Open(t.TempDir())
			if err != nil {
				t.Fatal(err)
			}
			c := &productionScopedEnhancements
			f := newCompositionChainWorkload(t, c, service, false, group, 7*time.Millisecond)
			// Observe the actual controller delegate under its existing mutex.
			// Counting distinct opaque flows prevents a retry masking a lost ACK.
			closed := make(map[*appservice.RuntimeEnhancementTargetFlow]struct{})
			changed := make(chan struct{}, 1)
			c.mu.Lock()
			ingest := c.ports.ingest
			c.ports.ingest = func(ctx context.Context, learner *appservice.RuntimeEnhancementTargetLearner, rows []appservice.RuntimeEnhancementTargetOutcomeWitness) error {
				err := ingest(ctx, learner, rows)
				for _, row := range rows {
					if x := row.Facts(); x.Flow != nil && x.Kind == "transport_closed" {
						closed[x.Flow] = struct{}{}
					}
				}
				select {
				case changed <- struct{}{}:
				default:
				}
				return err
			}
			c.mu.Unlock()
			t.Cleanup(func() {
				c.mu.Lock()
				defer c.mu.Unlock()
				c.ports.ingest = ingest
			})
			finishReports := f.startConcurrentReports(t)
			var clients sync.WaitGroup
			var delivered, scoped atomic.Int32
			start := make(chan struct{})
			for worker := range workers {
				clients.Go(func() {
					<-start
					for i := worker; i < total; i += workers {
						body, m, err := f.exchangeFrom(uint16(32100 + i))
						if err != nil || !bytes.Equal(body, f.body) {
							t.Errorf("connection %d, incomplete verified HTTPS response: %v", i, err)
							continue
						}
						delivered.Add(1)
						if m.RouteScopedExecution != nil {
							scoped.Add(1)
						}
					}
				})
			}
			close(start)
			clients.Wait()
			reports := finishReports()
			if requests := f.applicationRequests.Load(); requests != total || delivered.Load() != total || reports < 1 || scoped.Load() == 0 {
				t.Fatalf("requests=%d delivered=%d scoped=%d reports=%d", requests, delivered.Load(), scoped.Load(), reports)
			}
			deadline := time.NewTimer(4 * time.Second)
			defer deadline.Stop()
			for {
				c.mu.Lock()
				settled := 0
				for flow := range closed {
					if flow.TerminalSettled() {
						settled++
					}
				}
				received, pending := len(closed), len(c.pending)
				c.mu.Unlock()
				if received == int(scoped.Load()) && settled == received && pending == 0 {
					t.Logf("verified=%d scoped=%d durable ACKs=%d reports=%d", delivered.Load(), scoped.Load(), settled, reports)
					break
				}
				select {
				case <-changed:
				case <-deadline.C:
					t.Fatalf("worker stalled: scoped=%d closed=%d settled=%d pending=%d", scoped.Load(), received, settled, pending)
				}
			}
		})
	}
}

// Concurrently exercise the public runtime writer and health projection. This
// uses a real receipt-only report with the fixture's session and artifact.
func (f *compositionChainFixture) startConcurrentReports(t *testing.T) func() int {
	t.Helper()
	cfg, err := f.service.RuntimeConfig(t.Context(), model.ListRuntimeConfigRequest{ProfileID: f.profile})
	if err != nil {
		t.Fatal(err)
	}
	req := model.ReportRuntimeObservationRequest{
		ProfileID: f.profile, ReceiptOnly: true,
		Provenance: &model.RuntimeEvidenceProvenance{
			ProfileID:      f.profile,
			TunnelSession:  model.RuntimeEvidenceTunnelSession{OpaqueID: strings.Repeat("1", 64), Generation: 1, Revision: 1, UpdatedUnixMS: 1},
			TunnelArtifact: model.RuntimeEvidenceTunnelArtifact{ConfigSHA256: strings.TrimPrefix(f.artifact, "sha256:"), SourceStateVersion: cfg.StateVersion, SmartRouting: true},
			Producer:       model.RuntimeEvidenceProducerRef{OpaqueID: "rm1:" + strings.Repeat("7", 32), Generation: 1, Kind: model.RuntimeEvidenceProducerConnectionMonitor},
		},
	}
	now := time.Now().Unix()
	for i := range 32 {
		req.Observations = append(req.Observations, model.RuntimeObservation{ProfileID: f.profile, ID: fmt.Sprintf("report-%d", i), Network: "TCP", Host: "load.example", State: "active", CreatedAt: now - 1, ObservedAt: now})
	}
	stop, done := make(chan struct{}), make(chan struct{})
	reports := 0
	go func() {
		defer close(done)
		ticker := time.NewTicker(4 * time.Millisecond)
		defer ticker.Stop()
		for {
			select {
			case <-stop:
				return
			case <-t.Context().Done():
				return
			case <-ticker.C:
			}
			for i := range req.Observations {
				req.Observations[i].DownloadBytes = int64(70*reports + i + 1)
			}
			res, err := f.service.ReportRuntimeObservationsWithEvidence(t.Context(), req)
			if err != nil || res.AcceptedCount == 0 {
				t.Errorf("concurrent telemetry report rejected: %v", err)
				return
			}
			if _, err = f.service.RuntimeConfig(t.Context(), model.ListRuntimeConfigRequest{ProfileID: f.profile, MaxObservations: 100, IncludeHealthEvidence: true}); err != nil {
				t.Errorf("concurrent runtime health read failed: %v", err)
				return
			}
			reports++
		}
	}()
	return func() int { close(stop); <-done; return reports }
}

// A stalled consumer can fill all 256 observation slots. The next 256
// completed connections then have no flow to adopt. Their selection slots
// must still be available to the following request, before the lease expires.
func TestNativeCompositionSelectionSurvivesLearningBacklog(t *testing.T) {
	const count, workers = 576, 12
	c := &productionScopedEnhancements
	f := newCompositionChainWorkload(t, c, nil, false, "fallback", time.Microsecond)
	counts := func() (int64, int64) {
		t.Helper()
		raw, err := native.TrafficJSON()
		var stats map[string]int64
		if err != nil || json.Unmarshal([]byte(raw), &stats) != nil {
			t.Fatal("cannot read anonymous native counters", err)
		}
		return stats["scopedSelectionSlotDeclined"], stats["learningFlowSlotMisses"]
	}
	rejected, missed := counts()
	run := func(start, end int) int32 {
		var admitted atomic.Int32
		var clients sync.WaitGroup
		for worker := range workers {
			clients.Go(func() {
				for i := start + worker; i < end; i += workers {
					body, m, err := f.exchangeFrom(uint16(34200 + i))
					if err != nil || !bytes.Equal(body, f.body) {
						t.Errorf("connection %d, incomplete HTTPS response: %v", i, err)
						return
					}
					if m.RouteScopedExecution != nil {
						admitted.Add(1)
					}
				}
			})
		}
		clients.Wait()
		return admitted.Load()
	}
	c.mu.Lock()
	defer c.mu.Unlock()
	first := run(0, 512)
	last := run(512, count)
	discarded, attempts := counts()
	if got := f.applicationRequests.Load(); got != count {
		t.Fatalf("server received %d requests, want %d", got, count)
	}
	t.Logf("scoped %d/%d + %d/%d, learning admission misses %d, capacity declines %d", first, 512, last, count-512, attempts-missed, discarded-rejected)
	if discarded != rejected || first+last <= 512 || last == 0 {
		t.Fatal("closed flows without observation capacity blocked further selections")
	}
}
