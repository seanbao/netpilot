package appservice

import (
	"context"
	"errors"
	"reflect"
	"runtime"
	"testing"
	"time"

	"github.com/seanbao/netpilot/internal/dnsevidence"
)

func testDNSOffer(ctx context.Context, req RuntimeDNSReportRequest) *dnsCommitOffer {
	d := &dnsCommitOffer{ctx: ctx, req: req, done: make(chan struct{}), urgent: make(chan struct{}, 1), settled: make(chan struct{})}
	for _, v := range req.Entries {
		d.events = append(d.events, v.Event)
	}
	return d
}

func TestRuntimeDNSCombinedSQLiteReceipt(t *testing.T) {
	for _, mode := range []string{"commit", "learner-cancel", "error", "cancel", "duplicate", "rollback-clock"} {
		t.Run(mode, func(t *testing.T) {
			s, err := newFileStore(t.TempDir())
			if err != nil {
				t.Fatal(err)
			}
			svc, learner, lease, query, _, clock := enhancementLearningFixtureWithStore(t, s)
			defer svc.Close()
			head, ok := readRuntimeEnhancementAuthority(s)
			if !ok || head.catalogProfileID == "" || head.committedCount == 0 {
				t.Fatal("expected active catalog")
			}
			req := runtimeDNSTestRequest(t, svc, head.catalogProfileID, 3)
			if mode == "duplicate" {
				runtimeDNSTestReport(t, svc, req)
			}
			ctx, cancel := context.WithCancel(t.Context())
			defer cancel()
			if mode == "cancel" {
				cancel()
			}
			if mode == "rollback-clock" {
				s.runtimeDNSClockUnixMS = req.NowUnixMS + 1
			}
			fault := errors.New("forced write rollback")
			if mode == "error" {
				s.runtimeSaveErr = fault
			}
			d := testDNSOffer(ctx, req)
			before := s.version
			s.dnsOffer.Store(d)
			if s.joinDNSLocked("not-this-profile") != nil || s.dnsOffer.Load() != d {
				t.Fatal("cross-profile handoff")
			}
			facts := enhancementNonFlowSettlementFacts(lease, query, clock.Add(10), "shared:1")
			w := &enhancementNonFlowSettlementWitness{enhancementLearningTestWitness: &enhancementLearningTestWitness{lease: lease, current: true, facts: facts}}
			write, stop := context.WithTimeout(t.Context(), 2*time.Second)
			defer stop()
			if mode == "learner-cancel" {
				d.ctx = dnsCancelLearning{ctx, stop}
			}
			_, err = learner.IngestPending(write, []RuntimeEnhancementTargetOutcomeWitness{w})
			select {
			case <-d.done:
			default:
				t.Fatal("no final DNS result", err)
			}
			d.release(s)
			if s.dnsOffer.Load() != nil {
				t.Fatal("retained offer")
			}
			loaded, loadErr := s.coreState.Load()
			if loadErr != nil || loaded.version != s.version || !reflect.DeepEqual(loaded.state.RuntimeDNSEvidence, s.state.RuntimeDNSEvidence) {
				t.Fatal("database and projection diverged", loadErr)
			}
			if mode == "learner-cancel" {
				if err == nil || !d.retry || d.err != nil || s.state.RuntimeDNSEvidence != nil || s.version != before {
					t.Fatal("lost independent DNS on cancelled learning", err)
				}
				if got := runtimeDNSTestReport(t, svc, req); got.AcceptedCount != 3 {
					t.Fatal("DNS retry")
				}
				return
			}
			if mode == "error" {
				if !errors.Is(err, fault) || !errors.Is(d.err, fault) || s.version != before || s.state.RuntimeDNSEvidence != nil || len(d.result.Receipts) != 0 {
					t.Fatal("receipt escaped rollback", err, d.err, d.result)
				}
				if got := runtimeDNSTestReport(t, svc, req); got.AcceptedCount != 3 {
					t.Fatal("lost retried DNS")
				}
				return
			}
			if err != nil || s.version.Generation != before.Generation+1 || s.state.RuntimeScopedTargetCache == nil {
				t.Fatal("expected one learning transaction", err, s.version.Generation-before.Generation)
			}
			switch mode {
			case "cancel", "rollback-clock":
				if d.err == nil || s.state.RuntimeDNSEvidence != nil || len(d.result.Receipts) != 0 {
					t.Fatal("invalid DNS advanced")
				}
			case "duplicate":
				if d.err != nil || d.result.SourceStateVersion != before || d.result.DuplicateCount != 3 {
					t.Fatal("duplicate not tied to predecessor")
				}
			default:
				if d.err != nil || d.result.SourceStateVersion != s.version || d.result.AcceptedCount != 3 || len(d.result.Receipts) != 3 {
					t.Fatal("mismatched commit receipt", d.err, d.result)
				}
				for i, r := range d.result.Receipts {
					if r.Sequence != req.Entries[i].Sequence {
						t.Fatal("sequence")
					}
				}
				if got := runtimeDNSTestReport(t, svc, req); got.DuplicateCount != 3 || got.SourceStateVersion != s.version {
					t.Fatal("duplicate advanced generation")
				}
			}
		})
	}
}

type dnsCancelLearning struct {
	context.Context
	stop context.CancelFunc
}

func (c dnsCancelLearning) Err() error { c.stop(); return c.Context.Err() }

func TestRuntimeDNSOfferWithdrawalAndAdmission(t *testing.T) {
	var s stateStore
	for _, claimed := range []bool{false, true} {
		ctx, cancel := context.WithCancel(t.Context())
		d := testDNSOffer(ctx, RuntimeDNSReportRequest{})
		s.dnsOffer.Store(d)
		if claimed {
			d.claimed.Store(true)
		}
		done := make(chan bool, 1)
		go func() { done <- d.await(time.Second) }()
		cancel()
		if claimed {
			select {
			case <-done:
				t.Fatal("abandoned admitted write")
			default:
			}
			d.err = dnsevidence.ErrClock
			close(d.done)
		}
		if <-done != claimed || !d.claimed.Load() {
			t.Fatal("duplicate write or leaked offer")
		}
		d.release(&s)
	}
	d := testDNSOffer(t.Context(), RuntimeDNSReportRequest{})
	if d.await(time.Millisecond) || !d.claimed.Load() {
		t.Fatal("timed out offer remained claimable")
	}
}

func TestRuntimeDNSPreservesOrderDuringCoalescing(t *testing.T) {
	for _, query := range []bool{false, true} {
		s, err := newFileStore(t.TempDir())
		if err != nil {
			t.Fatal(err)
		}
		svc, _, _, _, _, _ := enhancementLearningFixtureWithStore(t, s)
		defer svc.Close()
		head, _ := readRuntimeEnhancementAuthority(s)
		req := runtimeDNSTestRequest(t, svc, head.catalogProfileID, 2)
		next := req
		next.NowUnixMS++
		ctx, stop := context.WithTimeout(t.Context(), time.Second*3)
		defer stop()
		s.mu.Lock()
		done := make(chan error, 1)
		go func() { _, err := svc.ReportRuntimeDNSEvidence(ctx, req); done <- err }()
		for s.dnsOffer.Load() == nil {
			if ctx.Err() != nil {
				s.mu.Unlock()
				t.Fatal("no queued report")
			}
			runtime.Gosched()
		}
		other := make(chan error, 1)
		go func() {
			if query {
				page, err := svc.ListRuntimeDNSEvidencePage(ctx, RuntimeDNSPageRequest{First: &RuntimeDNSPageFirst{ProfileID: head.catalogProfileID}}, time.UnixMilli(next.NowUnixMS))
				if err == nil && page.TotalRetainedRecords != 2 {
					err = errors.New("read overtook queued evidence")
				}
				other <- err
			} else {
				r, err := svc.ReportRuntimeDNSEvidence(ctx, next)
				if err == nil && r.DuplicateCount != 2 {
					err = errors.New("later report overtook predecessor")
				}
				other <- err
			}
		}()
		for !s.dnsOffer.Load().claimed.Load() {
			if ctx.Err() != nil {
				s.mu.Unlock()
				t.Fatal("offer not released")
			}
			runtime.Gosched()
		}
		s.mu.Unlock()
		if a, b := <-done, <-other; a != nil || b != nil || s.dnsOffer.Load() != nil {
			t.Fatal(a, b)
		}
	}
}
