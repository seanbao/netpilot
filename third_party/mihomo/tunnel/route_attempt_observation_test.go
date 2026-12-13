package tunnel

import (
	"context"
	"encoding/json"
	"errors"
	"net"
	"strings"
	"sync/atomic"
	"syscall"
	"testing"
	"time"

	C "github.com/metacubex/mihomo/constant"
)

func routeAttemptTestObserver(t *testing.T) chan RouteAttemptObservation {
	t.Helper()
	observed := make(chan RouteAttemptObservation, 128)
	if err := SetRouteAttemptObserver(func(event RouteAttemptObservation) { observed <- event }); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(ClearRouteAttemptObserver)
	return observed
}

func routeAttemptTestCollect(t *testing.T, observed <-chan RouteAttemptObservation, settled int) []RouteAttemptObservation {
	t.Helper()
	var events []RouteAttemptObservation
	timer := time.NewTimer(2 * time.Second)
	defer timer.Stop()
	for settled > 0 {
		select {
		case event := <-observed:
			events = append(events, event)
			if event.Stage == "settled" {
				settled--
			}
		case <-timer.C:
			t.Fatalf("missing terminal attempt facts: %+v", events)
		}
	}
	return events
}

func TestRouteAttemptRecordsEveryRetryAndRealAdapterWithoutSecrets(t *testing.T) {
	observed := routeAttemptTestObserver(t)
	var calls atomic.Int32
	proxy := &routeDialTestProxy{name: "GROUP", dial: func(context.Context, *C.Metadata) (C.Conn, error) {
		if calls.Add(1) == 1 {
			return nil, &net.OpError{Op: "dial", Err: fmtSecretError{syscall.ECONNREFUSED}}
		}
		return newRouteDialTestConn("LEAF"), nil
	}}
	metadata := routeDialTestMetadata(0)
	metadata.RoutePlanSecondaryAdapter = ""
	metadata.RouteOriginalAdapter = "ORIGINAL"
	metadata.RoutePlanIdentity = "sha256:" + strings.Repeat("a", 64)
	metadata.RoutePlanGeneration = 7
	metadata.RouteTargetScopeIdentity = "sha256:" + strings.Repeat("b", 64)
	metadata.RouteTargetScopeEpoch = 5
	metadata.RouteTargetEpoch = 0
	metadata.RouteTargetHostSource, metadata.RouteTargetHostConfidence = "dns", "corroborated"
	metadata.RouteTargetOriginalIP, metadata.RouteTargetDNSValidUntilUnixMS = "192.0.2.8", 123456789
	metadata.RouteCatalogIdentitySHA256 = "sha256:" + strings.Repeat("c", 64)
	metadata.RouteTemplateIdentitySHA256 = "sha256:" + strings.Repeat("d", 64)
	metadata.RouteRuleSpace, metadata.RouteRuleIndex, metadata.RouteRuleIndexKnown = "main", 0, true
	metadata.RouteAuthorityEpoch = 9007199254740993
	metadata.RouteAuthorityRuleRevision = "sha256:" + strings.Repeat("e", 64)
	metadata.RouteAuthorityProxyRevision = "sha256:" + strings.Repeat("f", 64)
	conn, _, _, err := dialTCPRoutePlan(context.Background(), proxy, metadata, func(C.Proxy, error) {})
	if err != nil {
		t.Fatal(err)
	}
	defer conn.Close()
	events := routeAttemptTestCollect(t, observed, 2)
	if len(events) != 6 {
		t.Fatalf("unexpected attempt stages: %+v", events)
	}
	if events[0].AttemptID == events[3].AttemptID {
		t.Fatal("retry reused attempt identity")
	}
	if events[1].FailureKind != "connection_refused" || events[2].Disposition != "failed" || events[4].ActualAdapter != "LEAF" || events[5].Disposition != "winner" {
		t.Fatalf("bad factual outcomes: %+v", events)
	}
	for _, event := range events {
		if event.CatalogIdentitySHA256 != metadata.RouteCatalogIdentitySHA256 || event.TemplateIdentitySHA256 != metadata.RouteTemplateIdentitySHA256 ||
			event.RuleSpace != "main" || event.RuleIndex != 0 || !event.RuleIndexKnown || event.NativeEpoch != metadata.RouteAuthorityEpoch ||
			event.RuleRevision != metadata.RouteAuthorityRuleRevision || event.ProxyRevision != metadata.RouteAuthorityProxyRevision {
			t.Fatalf("lost exact catalog source across native dial stages: %+v", event)
		}
		if event.HostSource != "dns" || event.HostConfidence != "corroborated" || event.OriginalIP != "192.0.2.8" || event.DNSValidUntilUnixMS != 123456789 || event.DestinationIsFakeIP {
			t.Fatalf("lost DNS mapping provenance: %+v", event)
		}
		if event.OriginalAdapter != "ORIGINAL" || event.CandidateAdapter != "GROUP" || event.PlanGeneration != 7 || event.TargetScopeEpoch != 5 || event.TargetEpoch != 0 || event.TargetScopeIdentity != metadata.RouteTargetScopeIdentity {
			t.Fatalf("lost captured owner: %+v", event)
		}
		if event.Stage != "started" && (event.EndedUnixNS == 0 || event.ElapsedNS < 0) {
			t.Fatalf("missing dial completion time: %+v", event)
		}
	}
	encoded, _ := json.Marshal(events)
	if !strings.Contains(string(encoded), `"rule_index":0`) || !strings.Contains(string(encoded), `"native_epoch":9007199254740993`) {
		t.Fatal("native JSON lost known zero index or uint64 epoch precision")
	}
	if strings.Contains(string(encoded), "private-token") || strings.Contains(string(encoded), "https://") {
		t.Fatal("raw failure leaked")
	}
}

type fmtSecretError struct{ cause error }

func (e fmtSecretError) Error() string { return "https://secret.example/?token=private-token" }
func (e fmtSecretError) Unwrap() error { return e.cause }

func TestRouteAttemptAllFailedCandidatesAreRetained(t *testing.T) {
	observed := routeAttemptTestObserver(t)
	primary := &routeDialTestProxy{name: "PRIMARY", dial: func(context.Context, *C.Metadata) (C.Conn, error) { return nil, syscall.ECONNREFUSED }}
	secondary := &routeDialTestProxy{name: "SECONDARY", dial: func(context.Context, *C.Metadata) (C.Conn, error) { return nil, syscall.ENETUNREACH }}
	fallback := &routeDialTestProxy{name: "FALLBACK", dial: func(context.Context, *C.Metadata) (C.Conn, error) { return nil, nil }}
	t.Cleanup(installRouteDialTestProxies(primary, secondary, fallback))
	metadata := routeDialTestMetadata(50)
	metadata.RoutePlanFallbackAdapters = []string{"FALLBACK"}
	conn, _, _, err := dialTCPRoutePlan(context.Background(), primary, metadata, func(C.Proxy, error) {})
	if conn != nil || err == nil {
		t.Fatal("all failures were not returned")
	}
	events := routeAttemptTestCollect(t, observed, 3)
	completed := map[string]string{}
	for _, event := range events {
		if event.Stage == "completed" {
			completed[event.CandidateAdapter] = event.FailureKind
		}
		if event.Disposition == "winner" {
			t.Fatal("failed run invented winner")
		}
	}
	if len(completed) != 3 || completed["PRIMARY"] != "connection_refused" || completed["SECONDARY"] != "network_unreachable" || completed["FALLBACK"] != "missing_connection" {
		t.Fatalf("lost failure facts: %+v", completed)
	}
}

func TestRouteAttemptLateConnectedLoserIsNotWinnerOrBusinessSuccess(t *testing.T) {
	observed := routeAttemptTestObserver(t)
	release := make(chan struct{})
	primary := &routeDialTestProxy{name: "PRIMARY", dial: func(context.Context, *C.Metadata) (C.Conn, error) {
		<-release
		return newRouteDialTestConn("PRIMARY-LEAF"), nil
	}}
	secondary := &routeDialTestProxy{name: "SECONDARY", dial: successfulRouteDial("SECONDARY-LEAF", nil)}
	t.Cleanup(installRouteDialTestProxies(primary, secondary))
	metadata := routeDialTestMetadata(50)
	metadata.RouteOwnerEpoch = "rm1:" + strings.Repeat("a", 32) + ":1"
	conn, selected, _, err := dialTCPRoutePlan(context.Background(), primary, metadata, func(C.Proxy, error) {})
	if err != nil {
		t.Fatal(err)
	}
	defer conn.Close()
	close(release)
	events := routeAttemptTestCollect(t, observed, 2)
	winners, cancelSignals := 0, 0
	for _, event := range events {
		if event.Disposition == "winner" {
			winners++
			if event.CandidateAdapter != "SECONDARY" || selected.RouteAttemptID != event.AttemptID || selected.RouteAttemptOwnerEpoch != event.OwnerEpoch {
				t.Fatal("late primary became winner")
			}
		}
		if event.Stage == "cancel_requested" && event.CandidateAdapter == "PRIMARY" && event.CancellationReason == "race_loser" {
			cancelSignals++
		}
		if event.CandidateAdapter == "PRIMARY" && event.Stage == "settled" && (event.Disposition != "late_connection_closed" || event.DialOutcome != "returned_connection" || !event.ConnectionCloseRequested) {
			t.Fatalf("late completion evidence incorrect: %+v", event)
		}
		if event.CandidateAdapter == "PRIMARY" && event.AttemptID == selected.RouteAttemptID {
			t.Fatal("late loser replaced the selected stream attempt")
		}
	}
	if winners != 1 || cancelSignals != 1 {
		t.Fatalf("winner/cancel counts %d/%d", winners, cancelSignals)
	}
}

func TestRouteAttemptCallerCancellationRemainsSeparateFromFailedDial(t *testing.T) {
	observed := routeAttemptTestObserver(t)
	entered := make(chan struct{})
	primary := &routeDialTestProxy{name: "PRIMARY", dial: func(ctx context.Context, _ *C.Metadata) (C.Conn, error) {
		close(entered)
		<-ctx.Done()
		return nil, ctx.Err()
	}}
	secondary := &routeDialTestProxy{name: "SECONDARY", dial: successfulRouteDial("SECONDARY", nil)}
	t.Cleanup(installRouteDialTestProxies(primary, secondary))
	ctx, cancel := context.WithCancel(context.Background())
	go func() { <-entered; cancel() }()
	metadata := routeDialTestMetadata(2000)
	conn, _, _, err := dialTCPRoutePlan(ctx, primary, metadata, func(C.Proxy, error) {})
	if conn != nil || !errors.Is(err, context.Canceled) {
		t.Fatalf("result conn=%v err=%v", conn, err)
	}
	if len(metadata.RoutePlanFailedAdapters) != 0 {
		t.Fatal("caller cancellation created path failure samples", metadata.RoutePlanFailedAdapters)
	}
	events := routeAttemptTestCollect(t, observed, 1)
	for _, event := range events {
		if event.Stage == "completed" && event.DialOutcome != "cancelled" {
			t.Fatalf("cancellation misclassified: %+v", event)
		}
		if event.Disposition == "winner" {
			t.Fatal("cancelled request invented winner")
		}
	}
}

func TestRouteAttemptConnectionReturnedAfterCallerCancellationIsClosed(t *testing.T) {
	for _, fallback := range []bool{false, true} {
		name := "single"
		if fallback {
			name = "fallback"
		}
		t.Run(name, func(t *testing.T) {
			observed := routeAttemptTestObserver(t)
			ctx, cancel := context.WithCancel(context.Background())
			defer cancel()
			late := newRouteDialTestConn("LATE-LEAF")
			defer late.Close()
			ignoresCancellation := &routeDialTestProxy{name: "LATE", dial: func(context.Context, *C.Metadata) (C.Conn, error) {
				cancel()
				return late, nil
			}}
			metadata := routeDialTestMetadata(50)
			primary := ignoresCancellation
			metadata.RoutePlanSecondaryAdapter = ""
			settled := 1
			if fallback {
				primary = &routeDialTestProxy{name: "PRIMARY", dial: func(context.Context, *C.Metadata) (C.Conn, error) { return nil, syscall.ECONNREFUSED }}
				secondary := &routeDialTestProxy{name: "SECONDARY", dial: func(context.Context, *C.Metadata) (C.Conn, error) { return nil, syscall.ECONNREFUSED }}
				t.Cleanup(installRouteDialTestProxies(primary, secondary, ignoresCancellation))
				metadata.RoutePlanSecondaryAdapter = "SECONDARY"
				metadata.RoutePlanFallbackAdapters = []string{"LATE"}
				settled = 3
			}
			conn, _, _, err := dialTCPRoutePlan(ctx, primary, metadata, func(C.Proxy, error) {})
			if conn != nil || !errors.Is(err, context.Canceled) || !late.closed.Load() || metadata.RoutePlanWinnerAdapter != "" {
				t.Fatalf("cancelled connection accepted: returned=%t error=%v closed=%t winner=%q", conn != nil, err, late.closed.Load(), metadata.RoutePlanWinnerAdapter)
			}
			if len(metadata.RoutePlanFailedAdapters) != settled-1 {
				t.Fatal("cancellation lost confirmed failures or penalized a cancelled dial", metadata.RoutePlanFailedAdapters)
			}
			events := routeAttemptTestCollect(t, observed, settled)
			lateSettled := false
			for _, event := range events {
				if event.Disposition == "winner" {
					t.Fatal("cancelled adapter became winner")
				}
				if event.CandidateAdapter == "LATE" && event.Stage == "settled" {
					lateSettled = true
					if event.DialOutcome != "returned_connection" || event.ContextState != "cancelled" || event.Disposition != "late_connection_closed" || event.CancellationReason != "caller_cancelled" || !event.ConnectionCloseRequested {
						t.Fatalf("late connection evidence lost: %+v", event)
					}
				}
			}
			if !lateSettled {
				t.Fatal("missing cancelled connection settlement")
			}
		})
	}
}

func TestRouteAttemptQueuedResultCannotWinAfterCallerCancellation(t *testing.T) {
	observed := routeAttemptTestObserver(t)
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	metadata := routeDialTestMetadata(50)
	proxy := &routeDialTestProxy{name: "PRIMARY", dial: successfulRouteDial("LEAF", nil)}
	observation := beginRouteAttempt(metadata, proxy)
	conn, err := proxy.DialContext(ctx, metadata)
	if err != nil {
		t.Fatal(err)
	}
	defer conn.Close()
	observation.complete(ctx, conn, err)
	// The same production acceptance point is used after receiving a hedged
	// result. Complete the dial first, then cancel before accepting its result;
	// no select scheduling assumption is needed to exercise this boundary.
	queued := tcpRouteDialResult{conn: conn, metadata: metadata, proxy: proxy, observation: observation}
	cancel()
	if err := rejectCancelledTCPRouteDialResult(ctx, queued); !errors.Is(err, context.Canceled) || !conn.(*routeDialTestConn).closed.Load() {
		t.Fatalf("queued result not rejected and closed: %v", err)
	}
	events := routeAttemptTestCollect(t, observed, 1)
	last := events[len(events)-1]
	if last.Disposition != "late_connection_closed" || last.DialOutcome != "returned_connection" || last.CancellationReason != "caller_cancelled" || !last.ConnectionCloseRequested {
		t.Fatalf("queued completion evidence lost: %+v", last)
	}
	// Context was live at completion: cancellation must not rewrite that fact.
	if last.ContextState != "" {
		t.Fatalf("completion-time context state rewritten: %+v", last)
	}
}

func TestRouteAttemptObserverPanicCannotBreakDial(t *testing.T) {
	if err := SetRouteAttemptObserver(func(RouteAttemptObservation) { panic("consumer failed") }); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(ClearRouteAttemptObserver)
	proxy := &routeDialTestProxy{name: "PRIMARY", dial: successfulRouteDial("LEAF", nil)}
	metadata := routeDialTestMetadata(0)
	metadata.RoutePlanSecondaryAdapter = ""
	conn, _, _, err := dialTCPRoutePlan(context.Background(), proxy, metadata, func(C.Proxy, error) {})
	if err != nil || conn == nil {
		t.Fatalf("observer changed dial: %v", err)
	}
	conn.Close()
}

func TestRouteAttemptLocalConnReturnDoesNotClaimExternalConnection(t *testing.T) {
	observed := routeAttemptTestObserver(t)
	metadata := routeDialTestMetadata(0)
	metadata.RoutePlanSecondaryAdapter = ""
	// net.Pipe is a local-only connection: a successful adapter API can return
	// one without any external TCP handshake (as REJECT's nopConn also does).
	proxy := &routeDialTestProxy{name: "LOCAL-ONLY", dial: successfulRouteDial("LOCAL-ONLY", nil)}
	conn, _, _, err := dialTCPRoutePlan(context.Background(), proxy, metadata, func(C.Proxy, error) {})
	if err != nil || conn == nil {
		t.Fatalf("expected original local reject connection: %v", err)
	}
	defer conn.Close()
	events := routeAttemptTestCollect(t, observed, 1)
	if len(events) != 3 || events[1].DialOutcome != "returned_connection" || events[1].ActualAdapter != "LOCAL-ONLY" {
		t.Fatalf("reject API result misrepresented: %+v", events)
	}
	encoded, _ := json.Marshal(events)
	for _, overclaim := range []string{`"dial_outcome":"connected"`, `http_success`, `tls_success`, `business_success`} {
		if strings.Contains(string(encoded), overclaim) {
			t.Fatalf("unsupported success claim: %s", overclaim)
		}
	}
}

func TestRouteAttemptSniffedHostRetainsOriginalSyntheticEvidence(t *testing.T) {
	observed := routeAttemptTestObserver(t)
	metadata := routeDialTestMetadata(0)
	metadata.RoutePlanSecondaryAdapter = ""
	metadata.RouteTargetOriginalIP = "198.18.0.4"
	metadata.RouteTargetDestinationIsFakeIP = true
	metadata.RouteTargetHostSource, metadata.RouteTargetHostConfidence = "fake_ip", "missing"
	metadata.RouteTargetDNSValidUntilUnixMS = 1234
	metadata.Host, metadata.SniffHost = "sniffed.example", "sniffed.example"
	updateRouteTargetSniffedHostEvidence(metadata, "")
	proxy := &routeDialTestProxy{name: "PRIMARY", dial: successfulRouteDial("LEAF", nil)}
	conn, _, _, err := dialTCPRoutePlan(context.Background(), proxy, metadata, func(C.Proxy, error) {})
	if err != nil || conn == nil {
		t.Fatalf("dial changed: %v", err)
	}
	defer conn.Close()
	for _, event := range routeAttemptTestCollect(t, observed, 1) {
		if event.Host != "sniffed.example" || event.HostSource != "sniffed" || event.HostConfidence != "observed" || event.DNSValidUntilUnixMS != 0 || event.OriginalIP != "198.18.0.4" || !event.DestinationIsFakeIP {
			t.Fatalf("sniffed origin was dropped or promoted to DNS/TLS proof: %+v", event)
		}
	}
}

func TestRouteAttemptLateCompletionKeepsOwnerCapturedAtBegin(t *testing.T) {
	observed := routeAttemptTestObserver(t)
	metadata := routeDialTestMetadata(0)
	oldOwner := "rm1:" + strings.Repeat("a", 32) + ":1"
	metadata.RouteOwnerEpoch = oldOwner
	proxy := &routeDialTestProxy{name: "PRIMARY", dial: successfulRouteDial("LEAF", nil)}
	recorder := beginRouteAttempt(metadata, proxy)
	metadata.RouteOwnerEpoch = "rm1:" + strings.Repeat("b", 32) + ":2"
	connection := newRouteDialTestConn("LEAF")
	defer connection.Close()
	recorder.complete(context.Background(), connection, nil)
	recorder.settle("late_result_closed", "caller_cancelled", true, nil)
	for _, event := range routeAttemptTestCollect(t, observed, 1) {
		if event.OwnerEpoch != oldOwner {
			t.Fatalf("late event borrowed new owner: %+v", event)
		}
	}
}
