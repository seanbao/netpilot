//go:build netpilot_native_composition

package mihomo

import (
	"crypto/sha256"
	"fmt"
	"net/netip"
	"reflect"
	"testing"
	"time"

	"github.com/metacubex/mihomo/tunnel"
	"github.com/seanbao/netpilot/internal/appservice"
)

// These exercise test-fixture storage plumbing only. The pointer sentinels are
// deliberately not authentic business witnesses and never enter a reporter.
func compositionQueueStorageFixture(t *testing.T) (*routeAttemptObservationBuffer, *routeAttemptObservationBuffer) {
	t.Helper()
	b, err := newRouteAttemptObservationBuffer(4)
	if err != nil {
		t.Fatal(err)
	}
	fresh, err := newRouteAttemptObservationBuffer(4)
	if err != nil {
		t.Fatal(err)
	}
	b.head, b.size, b.nextSequence, b.acknowledgedThrough = 1, 1, 9, 8
	b.ring[1] = routeAttemptBufferEntry{Sequence: 9, witness: &tunnel.RouteAttemptObservationWitness{},
		owner: &routeAuthorityOwner{}, dns: &dnsCaptureState{}}
	b.pending.Store(&routeAttemptBatch{BufferEpoch: b.epoch, BatchToken: "old-private-pending", FirstSequence: 9, LastSequence: 9,
		Entries: []routeAttemptBufferEntry{b.ring[1]}})
	b.pendingWitnessEntries = []routeAttemptBufferEntry{b.ring[1]}
	b.retained.Store(int32(b.size))
	b.lastAck = &routeAttemptAcknowledgement{BufferEpoch: b.epoch, BatchToken: "old-private-ack", LastSequence: 8}
	b.offered.Store(11)
	b.droppedCapacity.Store(2)
	b.droppedContended.Store(3)
	b.droppedInvalid.Store(4)
	b.droppedExhausted.Store(5)
	return b, fresh
}

func TestNativeCompositionQueueIsolationPreservesOldCustodyAndCounterDeltas(t *testing.T) {
	b, fresh := compositionQueueStorageFixture(t)
	original := nativeCompositionSaveQueue(b)
	globalBuffer := routeAttemptObservations
	b.mu.Lock()
	old := nativeCompositionTakeQueue(b, fresh)
	b.mu.Unlock()
	if b == fresh || b.epoch != fresh.epoch || b.size != 0 || b.pending.Load() != nil || b.pendingWitnessEntries != nil || b.retained.Load() != 0 || b.lastAck != nil {
		t.Fatal("isolation replaced the original buffer or retained old pending in the fixture view")
	}
	// Deterministic increments after the Swap boundary and immediately before
	// restoration would be erased by the previous Load/Store implementation.
	b.offered.Add(7)
	b.droppedCapacity.Add(8)
	b.droppedContended.Add(9)
	b.droppedInvalid.Add(10)
	b.droppedExhausted.Add(11)
	b.mu.Lock()
	nativeCompositionRestoreQueue(b, old)
	b.mu.Unlock()
	b.offered.Add(1)
	b.droppedContended.Add(1)
	if routeAttemptObservations != globalBuffer || b.epoch != original.epoch || &b.ring[0] != &original.ring[0] ||
		b.pending.Load() != original.pending || &b.pendingWitnessEntries[0] != &original.pendingWitnessEntries[0] || b.retained.Load() != int32(original.size) || b.lastAck != original.lastAck || b.ring[1].witness != original.ring[1].witness ||
		b.ring[1].owner != original.ring[1].owner || b.ring[1].dns != original.ring[1].dns ||
		b.head != original.head || b.size != original.size || b.nextSequence != original.nextSequence || b.acknowledgedThrough != original.acknowledgedThrough {
		t.Fatal("restore changed original ring, custody, pending/ACK, epoch or sequence identities")
	}
	if b.offered.Load() != 19 || b.droppedCapacity.Load() != 10 || b.droppedContended.Load() != 13 ||
		b.droppedInvalid.Load() != 14 || b.droppedExhausted.Load() != 16 {
		t.Fatal("restore erased a counter increment at the isolation boundary")
	}
}

func TestNativeCompositionQueueIsolationFailureRetainsBothPrivateStates(t *testing.T) {
	b, fresh := compositionQueueStorageFixture(t)
	oldBinding := currentOrdinaryCoreObservationBinding.Load()
	nativeCompositionQueueCustody.Lock()
	priorActive, priorFailed := nativeCompositionQueueCustody.active, nativeCompositionQueueCustody.failed
	nativeCompositionQueueCustody.active, nativeCompositionQueueCustody.failed = true, nil
	nativeCompositionQueueCustody.Unlock()
	t.Cleanup(func() {
		currentOrdinaryCoreObservationBinding.Store(oldBinding)
		nativeCompositionQueueCustody.Lock()
		nativeCompositionQueueCustody.active, nativeCompositionQueueCustody.failed = priorActive, priorFailed
		nativeCompositionQueueCustody.Unlock()
	})
	b.mu.Lock()
	old := nativeCompositionTakeQueue(b, fresh)
	b.mu.Unlock()
	b.size, b.nextSequence = 1, 1
	b.ring[0] = routeAttemptBufferEntry{Sequence: 1, witness: &tunnel.RouteAttemptObservationWitness{}}
	b.pending.Store(&routeAttemptBatch{BufferEpoch: b.epoch, BatchToken: "fixture-private-pending", FirstSequence: 1, LastSequence: 1,
		Entries: []routeAttemptBufferEntry{b.ring[0]}})
	b.retained.Store(int32(b.size))
	b.offered.Add(1)
	fixture := nativeCompositionSaveQueue(b)
	if err := nativeCompositionRestoreIsolatedQueue(b, old, oldBinding); err == nil {
		t.Fatal("unacknowledged fixture custody was silently discarded")
	}
	nativeCompositionQueueCustody.Lock()
	defer nativeCompositionQueueCustody.Unlock()
	if nativeCompositionQueueCustody.active || len(nativeCompositionQueueCustody.failed) != 1 {
		t.Fatal("failure was not explicitly retained once")
	}
	retained := nativeCompositionQueueCustody.failed[0]
	if retained.buffer != b || retained.old.pending != old.pending || retained.fixture.pending != fixture.pending ||
		&retained.old.ring[0] != &old.ring[0] || &retained.fixture.ring[0] != &fixture.ring[0] ||
		!reflect.DeepEqual(retained.old, old) || !reflect.DeepEqual(retained.fixture, fixture) ||
		b.pending.Load() != old.pending || b.retained.Load() != int32(old.size) || b.lastAck != old.lastAck || &b.ring[0] != &old.ring[0] || b.offered.Load() != 12 {
		t.Fatal("failure lost, acknowledged or reattributed old or fixture objects")
	}
}

// Real owned sockets and Core receipts distinguish contention from empty;
// a busy read cannot consume, rebase or acknowledge the original terminal.
func TestNativeCompositionScopedUseDrainContentionPreservesOriginalTerminalAndACK(t *testing.T) {
	t.Run("persistent", func(t *testing.T) {
		f, preview := persistentScopedActualFixture(t)
		before := persistentScopedActualApply(t, f, preview, 94931)
		persistentScopedActualInstall(t, f, before, nil)
		body, metadata, err := scopedComparisonFutureTLS(t, f, netip.MustParseAddr("8.8.8.8"))
		if err != nil || metadata.RouteScopedExecution == nil || fmt.Sprintf("%x", sha256.Sum256(body)) != f.r.HTTP.BodySHA256 {
			t.Fatal("original persistent TLS/full body did not settle", err, metadata)
		}
		rows, busy := DrainRuntimePersistentRepairScopedUsesWithStatus(128)
		if busy || len(rows) != 1 || !rows[0].NativeCurrent() {
			t.Fatal("original persistent terminal missing", busy, rows)
		}
		original := rows[0].Facts()
		deadline := original.EndedAtUnixMS + 500
		good, origins, bad := f.good.Load(), f.originCalls.Load(), f.bad.Load()
		persistentScopedUses.mu.Lock()
		func() {
			defer persistentScopedUses.mu.Unlock()
			count := persistentScopedUses.occupiedForTest()
			blocked, contended := DrainRuntimePersistentRepairScopedUsesWithStatus(128)
			invalid, invalidBusy := DrainRuntimePersistentRepairScopedUsesWithStatus(0)
			legacy := DrainRuntimePersistentRepairScopedUses(128)
			if !contended || blocked != nil || invalid != nil || invalidBusy || legacy != nil || persistentScopedUses.occupiedForTest() != count {
				t.Fatal("persistent contention was empty, consumed custody, or changed legacy/invalid behavior")
			}
		}()
		released, busy := DrainRuntimePersistentRepairScopedUsesWithStatus(128)
		if busy || len(released) != 1 || released[0] != rows[0] || !reflect.DeepEqual(released[0].Facts(), original) || time.Now().UnixMilli() >= deadline {
			t.Fatal("persistent busy read changed the original witness/facts/deadline", busy)
		}
		result, err := f.f.service.ReportRuntimeScopedPersistentRepairUses(t.Context(), f.f.profile.ID, released)
		if err != nil || result.AcceptedCount != 1 || len(result.AcceptedAttemptReferences) != 1 || result.AcceptedAttemptReferences[0] != original.AttemptReference {
			t.Fatal("original persistent terminal was not durably reported", err, result)
		}
		AcknowledgeRuntimePersistentRepairScopedUses(released, result)
		empty, busy := DrainRuntimePersistentRepairScopedUsesWithStatus(128)
		after, err := f.f.service.ReadRuntimePersistentRepairs(t.Context(), f.f.profile.ID)
		if busy || len(empty) != 0 || RuntimePersistentRepairScopedUsesPending(released) || err != nil || len(after.Records) != 1 || len(after.Records[0].ScopedRecentUses) != 1 ||
			!reflect.DeepEqual(after.Records[0].ScopedRecentUses[0], original) || !reflect.DeepEqual(after.Records[0].Scoped, before.Records[0].Scoped) ||
			f.good.Load() != good || f.originCalls.Load() != origins || f.bad.Load() != bad {
			t.Fatal("persistent ACK/true empty/durable original identity or no-new-I/O failed", err, busy)
		}
	})
	t.Run("temporary", func(t *testing.T) {
		socks := newScopedSOCKSFixture(t)
		f, observed, grant := temporaryScopedRealFixture(t, socks)
		temporaryScopedRealApply(t, f, observed, grant, 94941)
		holder, before := temporaryScopedRealCollection(t, f, observed)
		if err := InstallTemporaryTargetScopedExecutionCollection(t.Context(), holder, nil); err != nil {
			t.Fatal(err)
		}
		body, metadata, err := temporaryScopedExchange(t)
		if err != nil || metadata.RouteScopedExecution == nil || sha256.Sum256(body) != sha256.Sum256(socks.body) {
			t.Fatal("original temporary full body did not settle", err, metadata)
		}
		rows, busy := DrainRuntimeTemporaryTargetScopedUsesWithStatus(128)
		if busy || len(rows) != 1 || !rows[0].NativeCurrent() {
			t.Fatal("original temporary terminal missing", busy, rows)
		}
		original := rows[0].Facts()
		deadline := original.SettledAtUnixMS + 500
		connects, requests := socks.tcpConnects.Load(), socks.httpRequests.Load()
		temporaryScopedUses.mu.Lock()
		func() {
			defer temporaryScopedUses.mu.Unlock()
			count := temporaryScopedUses.occupiedForTest()
			blocked, contended := DrainRuntimeTemporaryTargetScopedUsesWithStatus(128)
			invalid, invalidBusy := DrainRuntimeTemporaryTargetScopedUsesWithStatus(0)
			legacy := DrainRuntimeTemporaryTargetScopedUses(128)
			if !contended || blocked != nil || invalid != nil || invalidBusy || legacy != nil || temporaryScopedUses.occupiedForTest() != count {
				t.Fatal("temporary contention was empty, consumed custody, or changed legacy/invalid behavior")
			}
		}()
		released, busy := DrainRuntimeTemporaryTargetScopedUsesWithStatus(128)
		if busy || len(released) != 1 || released[0] != rows[0] || !reflect.DeepEqual(released[0].Facts(), original) || time.Now().UnixMilli() >= deadline {
			t.Fatal("temporary busy read changed the original witness/facts/deadline", busy)
		}
		result, err := f.service.ReportRuntimeScopedTemporaryTargetUses(t.Context(), f.profile.ID, released)
		if err != nil || result.AcceptedCount != 1 {
			t.Fatal("original temporary terminal was not durably reported", err, result)
		}
		AcknowledgeRuntimeTemporaryTargetScopedUses(released, result)
		empty, busy := DrainRuntimeTemporaryTargetScopedUsesWithStatus(128)
		after, err := f.service.ReadRuntimeTemporaryTargetRoute(t.Context(), appservice.RuntimeTemporaryTargetRouteReadRequest{ProfileID: f.profile.ID})
		if busy || len(empty) != 0 || RuntimeTemporaryTargetScopedUsesPending(released) || err != nil || len(after.Records) != 1 || len(after.Records[0].ScopedRecentUses) != 1 ||
			!reflect.DeepEqual(after.Records[0].ScopedRecentUses[0], original) || !reflect.DeepEqual(after.Records[0].Scoped, before.Records[0].Scoped) ||
			socks.tcpConnects.Load() != connects || socks.httpRequests.Load() != requests {
			t.Fatal("temporary ACK/true empty/durable original identity or no-new-I/O failed", err, busy)
		}
	})
}
