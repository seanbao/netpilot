package tunnel

import (
	"bytes"
	"context"
	"errors"
	"io"
	"net"
	"strings"
	"sync"
	"sync/atomic"
	"syscall"
	"testing"
	"time"

	N "github.com/metacubex/mihomo/common/net"
	C "github.com/metacubex/mihomo/constant"
)

type transferTrialTestAdmission struct {
	reserved      atomic.Int32
	released      atomic.Int32
	retired       atomic.Bool
	retireCalls   atomic.Int32
	deny, revoked bool
}

func (a *transferTrialTestAdmission) Begin(*C.Metadata) C.TransferTrialReservation {
	if a.deny || a.retired.Load() {
		return C.TransferTrialReservation{}
	}
	a.reserved.Add(1)
	return C.TransferTrialReservation{IdentitySHA256: "sha256:" + strings.Repeat("a", 64), Candidate: "TRIAL", DialTimeoutMS: 100,
		Release: func() { a.released.Add(1) },
		Retire:  func() { a.retireCalls.Add(1); a.retired.Store(true) }}
}

func (a *transferTrialTestAdmission) Allows(_ *C.Metadata, candidate string) bool {
	return !a.revoked && candidate == "TRIAL"
}

func TestTransferTrialNewConnectionKeepsPayloadAndCreditUntilClose(t *testing.T) {
	observed := routeAttemptTestObserver(t)
	var baselineCalls, trialCalls atomic.Int32
	stream := newRouteDialTestConn("trial-leaf")
	defer stream.Close()
	_ = stream.SetDeadline(time.Now().Add(3 * time.Second))
	_ = stream.peer.SetDeadline(time.Now().Add(3 * time.Second))
	baseline := &routeDialTestProxy{name: "BASELINE", dial: func(context.Context, *C.Metadata) (C.Conn, error) {
		baselineCalls.Add(1)
		return newRouteDialTestConn("baseline-leaf"), nil
	}}
	trial := &routeDialTestProxy{name: "TRIAL", dial: func(context.Context, *C.Metadata) (C.Conn, error) { trialCalls.Add(1); return stream, nil }}
	t.Cleanup(installRouteDialTestProxies(baseline, trial))
	a := &transferTrialTestAdmission{}
	m := routeDialTestMetadata(0)
	m.RoutePlanSecondaryAdapter = ""
	m.RouteOriginalAdapter = "BASELINE"
	m.RoutePlanEnforced = true
	m.RouteTransferTrialAdmission = a
	conn, selected, winner, err := dialTCPRoutePlan(context.Background(), baseline, m, func(C.Proxy, error) {})
	for _, event := range routeAttemptTestCollect(t, observed, 1) {
		if event.TransferTrialIdentitySHA256 != "sha256:"+strings.Repeat("a", 64) {
			t.Fatal("native trial lost its actual reservation identity")
		}
	}
	if err != nil || winner != trial || selected.RoutePlanWinnerAdapter != "TRIAL" || trialCalls.Load() != 1 || baselineCalls.Load() != 0 || a.reserved.Load() != 1 || a.released.Load() != 0 {
		t.Fatal("trial did not consume exactly one new flow", err)
	}
	payload := bytes.Repeat([]byte("original-business-payload"), 4096)
	written := make(chan error, 1)
	go func() { _, err := stream.peer.Write(payload); written <- err }()
	got := make([]byte, len(payload))
	if _, err := io.ReadFull(conn, got); err != nil {
		t.Fatal(err)
	}
	if err := <-written; err != nil || !bytes.Equal(got, payload) {
		t.Fatal("payload changed", err)
	}
	if a.released.Load() != 0 {
		t.Fatal("credit released while existing stream still active")
	}
	_ = conn.Close()
	_ = conn.Close()
	if a.released.Load() != 1 || baselineCalls.Load() != 0 || a.retired.Load() {
		t.Fatal("close refilled credit twice or replayed payload to baseline")
	}
}

func TestTransferTrialFailureRevocationAndQuotaUseOriginalBaseline(t *testing.T) {
	for _, mode := range []string{"failure", "empty", "timeout", "timeout_no_connection", "revoked", "quota"} {
		t.Run(mode, func(t *testing.T) {
			observed := routeAttemptTestObserver(t)
			var baseCalls, trialCalls atomic.Int32
			base := &routeDialTestProxy{name: "BASELINE", dial: func(context.Context, *C.Metadata) (C.Conn, error) {
				baseCalls.Add(1)
				return newRouteDialTestConn("base-leaf"), nil
			}}
			trial := &routeDialTestProxy{name: "TRIAL", dial: func(ctx context.Context, _ *C.Metadata) (C.Conn, error) {
				trialCalls.Add(1)
				if mode == "empty" {
					return nil, nil
				}
				if mode == "timeout" || mode == "timeout_no_connection" {
					<-ctx.Done()
					if mode == "timeout_no_connection" {
						return nil, ctx.Err()
					}
					return newRouteDialTestConn("late-leaf"), nil
				}
				return nil, syscall.ECONNREFUSED
			}}
			t.Cleanup(installRouteDialTestProxies(base, trial))
			a := &transferTrialTestAdmission{deny: mode == "quota", revoked: mode == "revoked"}
			m := routeDialTestMetadata(0)
			m.RoutePlanSecondaryAdapter = ""
			m.RouteOriginalAdapter = "BASELINE"
			m.RoutePlanEnforced = true
			m.RouteTransferTrialAdmission = a
			conn, _, winner, err := dialTCPRoutePlan(context.Background(), base, m, func(C.Proxy, error) {})
			if err != nil || winner != base || baseCalls.Load() != 1 {
				t.Fatal("baseline was not recovered", err)
			}
			defer conn.Close()
			want := int32(1)
			if mode == "quota" || mode == "revoked" {
				want = 0
			}
			if trialCalls.Load() != want || a.reserved.Load() != a.released.Load() {
				t.Fatal("denied trial dialed or reserved budget leaked")
			}
			if a.retireCalls.Load() != want {
				t.Fatal("failed exploration was not retired or denied admission was treated as a dial failure")
			}
			for _, event := range routeAttemptTestCollect(t, observed, int(want)+1) {
				if event.CandidateAdapter == "TRIAL" && event.TransferTrialIdentitySHA256 != "sha256:"+strings.Repeat("a", 64) || event.CandidateAdapter == "BASELINE" && event.TransferTrialIdentitySHA256 != "" {
					t.Fatal("trial identity leaked into ordinary fallback")
				}
			}
			// A different inbound flow with the same trial must not spend the
			// remaining allowance repeating a failed exploratory dial.
			next := routeDialTestMetadata(0)
			next.RoutePlanSecondaryAdapter = ""
			next.RouteOriginalAdapter, next.RoutePlanEnforced, next.RouteTransferTrialAdmission = "BASELINE", true, a
			follow, selected, winner, err := dialTCPRoutePlan(context.Background(), base, next, func(C.Proxy, error) {})
			if err != nil || winner != base || baseCalls.Load() != 2 || trialCalls.Load() != want || selected.RouteTransferTrialIdentitySHA256 != "" {
				t.Fatal("next user flow repeated failed trial or lost the baseline", err)
			}
			_ = follow.Close()
		})
	}
}

func TestTransferTrialCallerCancellationDoesNotRetireExploration(t *testing.T) {
	for _, mode := range []string{"cancel", "deadline"} {
		t.Run(mode, func(t *testing.T) {
			ctx, cancel := context.WithCancel(context.Background())
			if mode == "deadline" {
				cancel()
				ctx, cancel = context.WithTimeout(context.Background(), 20*time.Millisecond)
			}
			defer cancel()
			var baselineCalls atomic.Int32
			base := &routeDialTestProxy{name: "BASELINE", dial: successfulRouteDial("BASELINE", &baselineCalls)}
			trial := &routeDialTestProxy{name: "TRIAL", dial: func(trialCtx context.Context, _ *C.Metadata) (C.Conn, error) {
				if mode == "cancel" {
					cancel()
				}
				<-trialCtx.Done()
				return nil, trialCtx.Err()
			}}
			t.Cleanup(installRouteDialTestProxies(base, trial))
			a := &transferTrialTestAdmission{}
			m := routeDialTestMetadata(0)
			m.RoutePlanSecondaryAdapter = ""
			m.RouteOriginalAdapter, m.RoutePlanEnforced, m.RouteTransferTrialAdmission = "BASELINE", true, a
			conn, _, _, err := dialTCPRoutePlan(ctx, base, m, func(C.Proxy, error) {})
			if conn != nil {
				_ = conn.Close()
			}
			if err == nil || !errors.Is(err, ctx.Err()) || baselineCalls.Load() != 0 || a.reserved.Load() != 1 || a.released.Load() != 1 || a.retireCalls.Load() != 0 {
				t.Fatal("caller cancellation became a failed-path trial or continued dialing", err)
			}
			if next := a.Begin(m); next.Release == nil {
				t.Fatal("caller cancellation retired future exploration")
			} else {
				next.Release()
			}
		})
	}
}

func TestTransferTrialKeepsEarlyHandshakeAndNeverReplaysFailedWrite(t *testing.T) {
	stream := newRouteDialTestConn("trial-leaf")
	stream.needHandshake = true
	stream.writeErr = errors.New("first write outcome unknown")
	defer stream.Close()
	var baselineCalls atomic.Int32
	baseline := &routeDialTestProxy{name: "BASELINE", dial: successfulRouteDial("BASELINE", &baselineCalls)}
	trial := &routeDialTestProxy{name: "TRIAL", dial: func(context.Context, *C.Metadata) (C.Conn, error) { return stream, nil }}
	t.Cleanup(installRouteDialTestProxies(baseline, trial))
	a := &transferTrialTestAdmission{}
	m := routeDialTestMetadata(0)
	m.RoutePlanSecondaryAdapter = ""
	m.RouteOriginalAdapter, m.RoutePlanEnforced, m.RouteTransferTrialAdmission = "BASELINE", true, a
	conn, _, _, err := dialTCPRoutePlan(context.Background(), baseline, m, func(C.Proxy, error) {})
	if err != nil {
		t.Fatal(err)
	}
	defer conn.Close()
	in, peer := net.Pipe()
	defer in.Close()
	defer peer.Close()
	_ = in.SetDeadline(time.Now().Add(3 * time.Second))
	_ = peer.SetDeadline(time.Now().Add(3 * time.Second))
	payload := []byte("POST /download HTTP/1.1\r\n\r\nrequest-once")
	done := make(chan error, 1)
	go func() { _, err := peer.Write(payload); done <- err }()
	buffered := N.NewBufferedConn(in)
	if _, err := buffered.Peek(len(payload)); err != nil {
		t.Fatal(err)
	}
	_, err = completeTCPRouteHandshake(buffered, conn, &sync.Mutex{})
	if !errors.Is(err, stream.writeErr) || stream.writeCalls.Load() != 1 || !bytes.Equal(stream.written, payload) || baselineCalls.Load() != 0 {
		t.Fatal("trial lost early handshake or replayed failed write", err)
	}
	if err := <-done; err != nil {
		t.Fatal(err)
	}
}

type transferTrialCloseErrorConn struct{ C.Conn }

func (c transferTrialCloseErrorConn) Close() error { return syscall.EIO }

func TestTransferTrialLateUnclosedResultCannotFreeActiveCredit(t *testing.T) {
	late := newRouteDialTestConn("late-leaf")
	defer late.Close()
	var baselineCalls atomic.Int32
	baseline := &routeDialTestProxy{name: "BASELINE", dial: successfulRouteDial("BASELINE", &baselineCalls)}
	trial := &routeDialTestProxy{name: "TRIAL", dial: func(ctx context.Context, _ *C.Metadata) (C.Conn, error) {
		<-ctx.Done()
		return transferTrialCloseErrorConn{late}, nil
	}}
	t.Cleanup(installRouteDialTestProxies(baseline, trial))
	a := &transferTrialTestAdmission{}
	m := routeDialTestMetadata(0)
	m.RoutePlanSecondaryAdapter = ""
	m.RouteOriginalAdapter, m.RoutePlanEnforced, m.RouteTransferTrialAdmission = "BASELINE", true, a
	conn, _, winner, err := dialTCPRoutePlan(context.Background(), baseline, m, func(C.Proxy, error) {})
	if err != nil {
		t.Fatal(err)
	}
	defer conn.Close()
	if winner != baseline || a.reserved.Load() != 1 || a.released.Load() != 0 {
		t.Fatal("uncertain late close replenished active quota")
	}
}
