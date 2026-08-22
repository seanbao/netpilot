package mihomo

import (
	"context"
	"crypto/sha256"
	"fmt"
	"net/http"
	"strconv"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/metacubex/mihomo/tunnel"
	"github.com/seanbao/netpilot/internal/appservice"
	"github.com/seanbao/netpilot/internal/routing"
)

// The existing real SOCKS beforeTCPReply hook occurs after native actor/credit
// selection, immediately before adapter return and the observation-only flow
// admission. A real origin GET releases only the test's short registry lock;
// flushed HTTP headers give the same original private flow actual early Read
// I/O before the unchanged >=1s body chunks and 500ms observation deadline.
// No socket/permit/quota/attempt or producer timestamp is renewed.
func TestScopedTransferActualObservationRegistryContentionDoesNotReplayOrRefill(t *testing.T) {
	for _, busy := range []bool{false, true} {
		name := "registered-control"
		if busy {
			name = "observation-registry-busy"
		}
		t.Run(name, func(t *testing.T) {
			l := newScopedTransferNativeLab(t)
			for i := 0; i < 3; i++ {
				l.download(t)
			}
			trial := l.health(t).Trial
			if trial == nil || !trial.Current() {
				t.Fatal("actual three-baseline public scoped trial absent")
			}
			metadata := trial.Metadata()
			scopedMigrationReadmit(t, &l.f)
			l.collection, l.learner = scopedMigrationRefresh(t, l.f, l.planning, l.collection)
			if l.health(t).Trial != trial || trial.Metadata() != metadata {
				t.Fatal("normal read capture renewed actual Core trial")
			}
			session := installedScopedEnhancements.Load().sessions[0]
			var lockHeld, timeoutReleased atomic.Bool
			var hookCalls, originCalls atomic.Int64
			var releaseOnce sync.Once
			var lockStarted, lockEnded, headersFlushed atomic.Int64
			observationTrace := make(chan tunnel.RouteSelectionDiagnosticResult, 64)
			var traceDropped atomic.Int64
			// Native candidate identities join two runtime identities with "/";
			// compare their existing detached diagnostic hash, not a new receipt.
			diagnosticCandidate := fmt.Sprintf("sha256:%x", sha256.Sum256([]byte("route-selection-diagnostic-candidate-v1\x00"+metadata.CandidateIdentity)))
			restoreDiagnostic := tunnel.SetRouteSelectionDiagnosticObserver(func(row tunnel.RouteSelectionDiagnosticResult) {
				if row.EventKind != "scoped_observation_return" || row.CandidateSHA256 != diagnosticCandidate {
					return
				}
				select {
				case observationTrace <- row:
				default:
					traceDropped.Add(1)
				}
			})
			var lockBusyAt, retryRetainedAt, admittedAt int64
			logObservationTrace := func() {
				for len(observationTrace) != 0 {
					row := <-observationTrace
					switch row.OutcomeStage {
					case "mobile_flow_lock_busy":
						lockBusyAt = row.FinishedUnixNS
					case "native_flow_retry_retained":
						retryRetainedAt = row.FinishedUnixNS
					case "native_flow_admitted":
						admittedAt = row.FinishedUnixNS
					}
					t.Logf("original observation busy=%t stage=%s at_ns=%d candidate=%s admitted_known=%t admitted=%t stage_accepted_known=%t stage_accepted=%t", busy, row.OutcomeStage, row.FinishedUnixNS, row.CandidateSHA256, row.ObservationAdmittedKnown, row.ObservationAdmitted, row.StageAcceptedKnown, row.StageAccepted)
				}
			}
			defer func() {
				restoreDiagnostic()
				logObservationTrace()
				t.Logf("original observation timing busy=%t lock_started_ns=%d lock_ended_ns=%d headers_flushed_ns=%d lock_busy_ns=%d retry_retained_ns=%d admitted_ns=%d trace_dropped=%d", busy, lockStarted.Load(), lockEnded.Load(), headersFlushed.Load(), lockBusyAt, retryRetainedAt, admittedAt, traceDropped.Load())
			}()
			release := func() {
				releaseOnce.Do(func() {
					if lockHeld.Load() {
						lockEnded.Store(time.Now().UnixNano())
						session.flowMu.Unlock()
					}
				})
			}
			t.Cleanup(release)
			original := l.fast.origin.Config.Handler
			l.fast.origin.Config.Handler = http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				if r.Header.Get("X-Scoped-Pause-Receipt") == "registry-one-business-request" {
					originCalls.Add(1)
					release() // Original TCP reply/one-shot admission already preceded this GET.
					// Send real response bytes within the original admission window.
					// The shared fixture still sends its three unchanged body chunks.
					w.Header().Set("Content-Length", strconv.Itoa(len(l.fast.body)))
					w.Header().Set("Connection", "close")
					w.WriteHeader(http.StatusOK)
					w.(http.Flusher).Flush()
					headersFlushed.Store(time.Now().UnixNano())
				}
				original.ServeHTTP(w, r)
			})
			if busy {
				l.fast.mu.Lock()
				l.fast.beforeTCPReply = func() {
					hookCalls.Add(1)
					session.flowMu.Lock()
					lockStarted.Store(time.Now().UnixNano())
					lockHeld.Store(true)
					// Safety only: if the original GET never arrives, unblock the
					// fixture without claiming that the precise counterfactual ran.
					time.AfterFunc(500*time.Millisecond, func() {
						if lockEnded.Load() == 0 {
							timeoutReleased.Store(true)
							release()
						}
					})
				}
				l.fast.mu.Unlock()
			}
			body, m, err := scopedPauseExchange(t, "scope.example", "/fixture", "registry-one-business-request")
			logObservationTrace()
			if err != nil || m.RouteScopedExecution == nil || sha256.Sum256(body) != sha256.Sum256(l.fast.body) || originCalls.Load() != 1 || l.fast.tcpConnects.Load() != 1 || l.fast.httpRequests.Load() != 1 || l.slow.tcpConnects.Load() != 3 || l.slow.httpRequests.Load() != 3 {
				t.Fatalf("one real original candidate request/body changed: error=%v origin=%d candidate=%d/%d baseline=%d/%d", err, originCalls.Load(), l.fast.tcpConnects.Load(), l.fast.httpRequests.Load(), l.slow.tcpConnects.Load(), l.slow.httpRequests.Load())
			}
			if busy && (hookCalls.Load() != 1 || timeoutReleased.Load() || lockEnded.Load() <= lockStarted.Load() || lockEnded.Load()-lockStarted.Load() >= int64(500*time.Millisecond)) {
				t.Fatal("observation-only lock cut not achieved before original GET/safety timeout")
			}
			if headersFlushed.Load() == 0 || traceDropped.Load() != 0 || busy &&
				(lockBusyAt < lockStarted.Load() || lockBusyAt >= lockEnded.Load() || retryRetainedAt < lockBusyAt || retryRetainedAt >= lockEnded.Load() || headersFlushed.Load() < lockEnded.Load() || headersFlushed.Load()-lockEnded.Load() >= int64(500*time.Millisecond)) {
				t.Fatal("original registry miss/retained flow/prompt response cut was not observed", busy, lockBusyAt, retryRetainedAt, headersFlushed.Load(), traceDropped.Load())
			}
			// Structural snapshot only under registry lock; Source Current reads
			// never extend this test's lock or create an observer admission miss.
			var registered int
			var registeredCore *appservice.RuntimeEnhancementTargetFlow
			var actualTrialFlow *tunnel.RouteScopedTCPFlow
			session.flowMu.Lock()
			for native, retained := range session.flows {
				if permit, ok := native.TrialPermit().(*scopedEnhancementTransferTrialAdmission); ok && permit.trial == trial {
					registered++
					registeredCore = retained.flow
					actualTrialFlow = native
				}
			}
			session.flowMu.Unlock()
			if registered != 1 || registeredCore == nil || actualTrialFlow == nil {
				t.Fatalf("same original flow was not observed after bounded early-I/O retry: registered=%d lock_busy_ns=%d retry_retained_ns=%d headers_flushed_ns=%d admitted_ns=%d", registered, lockBusyAt, retryRetainedAt, headersFlushed.Load(), admittedAt)
			}
			originalFlow := actualTrialFlow.Facts()
			t.Logf("original registered flow busy=%t attempt=%s started_ns=%d observed_ns=%d admitted_ns=%d observation_budget_ns=%d", busy, originalFlow.AttemptID, originalFlow.StartedUnixNS, originalFlow.ObservedUnixNS, admittedAt, int64(500*time.Millisecond))
			if admittedAt < originalFlow.StartedUnixNS || admittedAt-originalFlow.StartedUnixNS >= int64(500*time.Millisecond) || busy && admittedAt < lockEnded.Load() {
				t.Fatal("original flow observation escaped its unchanged early-I/O window", admittedAt, originalFlow.StartedUnixNS, lockEnded.Load())
			}
			rows := DrainScopedEnhancementTCPOutcomes(64)
			var windows, qualifiedBodyWindows int
			var genuineBidirectionalClose bool
			for _, row := range rows {
				facts := row.Facts()
				if facts.CandidateIdentity != metadata.CandidateIdentity {
					t.Fatal("single actual socket attributed to another branch")
				}
				if facts.Kind != "adapter_return" && facts.Flow != registeredCore {
					t.Fatal("byte custody did not retain exact original registered Core flow")
				}
				if facts.Kind == "transport_closed" && facts.UploadBytes > 0 && facts.DownloadBytes > 0 {
					genuineBidirectionalClose = true
				}
				t.Logf("original outcome busy=%t kind=%s upload=%d download=%d core_flow=%t windows=%d", busy, facts.Kind, facts.UploadBytes, facts.DownloadBytes, facts.Flow != nil, len(facts.Windows))
				windows += len(facts.Windows)
				for _, window := range facts.Windows {
					if window.ElapsedNS >= int64(time.Second) && window.DownloadEndBytes > window.DownloadStartBytes {
						qualifiedBodyWindows++
					}
				}
			}
			if windows < 3 || qualifiedBodyWindows < 3 {
				t.Fatal("positive same-scope control lacks actual qualified body windows", windows, qualifiedBodyWindows)
			}
			if len(rows) > 0 {
				result, err := l.learner.Ingest(context.Background(), rows)
				if err != nil || result.Accepted != len(rows) || result.Ignored != 0 {
					t.Fatal("actual bounded outcome ingestion", result, err)
				}
			}
			health := l.health(t)
			if health.TransferComparison != nil || health.Trial != trial || trial.Metadata() != metadata {
				t.Fatal("one candidate/missing custody produced comparison or another trial")
			}
			if busy {
				for _, row := range health.Health {
					if row.Identity == metadata.CandidateIdentity {
						// The real Native close/windows have authenticated custody.
						// A short observation retry never changes connect RTT or
						// asserts TLS/HTTP/application completion.
						if row.Health.State == routing.PathHealthHealthy && !genuineBidirectionalClose {
							t.Fatal("unknown adapter return manufactured positive health")
						}
						if row.Health.ConnectLatencyP50MS != 0 || row.Health.ConnectLatencyP95MS != 0 {
							t.Fatal("close duration became connect latency")
						}
					}
				}
			}
			book := currentRouteAuthorityOwner.Load().transferTrials
			book.mu.Lock()
			budget := book.scopedEntries[metadata.IdentitySHA256]
			validBudget := budget != nil && budget.metadata == metadata && budget.used == 1 && budget.active == 0 && !budget.retired && budget.metadata.MaxNewConnections-budget.used == 2
			book.mu.Unlock()
			if !validBudget {
				t.Fatal("dropped observation refilled/retired original spent Native credit")
			}
			t.Logf("actual cut busy=%t lock_ns=%d registered=%d windows=%d qualified_body_windows=%d tcp_candidate=1 http_candidate=1 body_sha256=%x native_used=1 active=0 remaining=2 original_trial=%s", busy, lockEnded.Load()-lockStarted.Load(), registered, windows, qualifiedBodyWindows, sha256.Sum256(body), metadata.IdentitySHA256)
		})
	}
}
