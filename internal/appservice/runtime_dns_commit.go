package appservice

import (
	"context"
	"sync/atomic"
	"time"

	"github.com/seanbao/netpilot/internal/dnsevidence"
)

// One immutable offer per store. No extra worker, queue or database. Only
// telemetry can offer to wait, and only for an already authorized session.
// A second producer follows ordinary serialized admission. Keep a generous
// reserve for SQLite and return the caller's own deadline on cancellation.
const dnsJoinWindow = 40 * time.Millisecond

type dnsCommitOffer struct {
	ctx     context.Context
	req     RuntimeDNSReportRequest
	events  []dnsevidence.Event
	done    chan struct{}
	urgent  chan struct{}
	settled chan struct{}
	claimed atomic.Bool
	retry   bool
	result  RuntimeDNSReportResult
	err     error
}

// Keep the reservation until the reporter returns, even when it falls
// back to standalone I/O. A later page read or report must not advance the
// shared monotonic DNS clock ahead of a deliberately parked predecessor.
// Neither producer takes the state lock while awaiting its predecessor.
func (s *stateStore) expediteDNS(ctx context.Context) error {
	d := s.dnsOffer.Load()
	if d == nil {
		return nil
	}
	select {
	case d.urgent <- struct{}{}:
	default:
	}
	select {
	case <-d.settled:
		return nil
	case <-ctx.Done():
		return ctx.Err()
	}
}

func (d *dnsCommitOffer) release(store *stateStore) {
	store.dnsOffer.CompareAndSwap(d, nil)
	close(d.settled)
}

func (d *dnsCommitOffer) await(window time.Duration) bool {
	if until, bounded := d.ctx.Deadline(); bounded {
		window = min(window, time.Until(until)/8)
	}
	learningCounts.dnsOffered.Add(1)
	timer := time.NewTimer(window)
	defer timer.Stop()
	select {
	case <-d.done:
		return !d.retry
	case <-d.ctx.Done():
	case <-timer.C:
	case <-d.urgent:
	}
	if d.claimed.CompareAndSwap(false, true) {
		return false
	}
	// An admitted writer owns this request. No second write may start
	// until that writer has definitively returned it without attempting I/O.
	<-d.done
	return !d.retry
}

// The learning writer already owns the state lock. Inputs remain owned by
// the suspended caller until done. Invalid reports never enter a transaction.
// Duplicate reports return the already committed version even if the
// unrelated learning write subsequently fails.
func (store *stateStore) joinDNSLocked(profile string) *dnsCommitOffer {
	d := store.dnsOffer.Load()
	if d == nil || d.req.ReportScope.ProfileID != profile || !d.claimed.CompareAndSwap(false, true) {
		return nil
	}
	result, next, err := store.prepareRuntimeDNSLocked(d.ctx, d.req, d.events)
	if err != nil || next == nil {
		d.result, d.err = result, err
		close(d.done)
		return nil
	}
	d.result = result
	store.state.RuntimeDNSEvidence = next
	return d
}

func (d *dnsCommitOffer) finishLocked(store *stateStore, err error) {
	if err != nil {
		// Rollbacks and installed-but-uncertain commits yield no DNS ACK.
		d.result = RuntimeDNSReportResult{}
		d.err = err
		learningCounts.dnsJoinFailed.Add(1)
	} else {
		d.result.SourceStateVersion = store.versionLocked()
		learningCounts.dnsJoined.Add(1)
	}
	close(d.done)
}
