package mihomo

import (
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"net/netip"
	"sync"
	"testing"
	"time"
)

// The operations read side is held by real route, DNS and measurement
// callers. A second pure reader must not act like a source replacement.
// Check both the native guard and an actual socket for the same lease.
func testRepairReadFence(t *testing.T, current func() bool) {
	t.Helper()
	if !current() {
		t.Fatal("missing original permit")
	}
	probe := func(exclusive bool) bool {
		t.Helper()
		if exclusive {
			operations.Lock()
			defer operations.Unlock()
		} else {
			operations.RLock()
			defer operations.RUnlock()
		}
		done := make(chan bool, 1)
		go func() { done <- current() }()
		select {
		case result := <-done:
			return result
		case <-time.After(time.Second):
			t.Fatal("guard blocked on a native source")
			return false
		}
	}
	if !probe(false) {
		t.Fatal("a concurrent metadata reader displaced the selected repair")
	}
	if probe(true) {
		t.Fatal("execution admitted during a native source write")
	}
	if !current() {
		t.Fatal("transient contention retired the original permit")
	}
}

func TestScopedRepairReadFenceTemporary(t *testing.T) {
	socks := newScopedSOCKSFixture(t)
	f, observed, grant := temporaryScopedRealFixture(t, socks)
	temporaryScopedRealApply(t, f, observed, grant, 49833)
	next, _ := temporaryScopedRealCollection(t, f, observed)
	if err := InstallTemporaryTargetScopedExecutionCollection(t.Context(), next, nil); err != nil {
		t.Fatal(err)
	}
	lease := next.private.leases[0]
	validUntil := lease.ValidUntilUnixMS()
	testRepairReadFence(t, next.private.prepared[0].permit.Current)
	body, m, err := temporaryScopedExchange(t)
	if err != nil || m.RouteScopedExecution == nil || !bytes.Equal(body, socks.body) || lease.ValidUntilUnixMS() != validUntil || socks.httpRequests.Load() != 2 {
		t.Fatal("temporary repair lost the original branch or replayed the request", err)
	}
}

func TestScopedRepairReadFencePersistent(t *testing.T) {
	f, review := persistentScopedActualFixture(t)
	read := persistentScopedActualApply(t, f, review, 91932)
	holder := persistentScopedActualInstall(t, f, read, nil)
	lease := holder.private.leases[0]
	validUntil := lease.ValidUntilUnixMS()
	testRepairReadFence(t, holder.private.bindings[0].permit.Current)
	body, m, err := scopedComparisonFutureTLS(t, f, netip.MustParseAddr("8.8.8.8"))
	digest := sha256.Sum256(body)
	if err != nil || m.RouteScopedExecution == nil || hex.EncodeToString(digest[:]) != f.r.HTTP.BodySHA256 || lease.ValidUntilUnixMS() != validUntil || f.originCalls.Load() != 2 {
		t.Fatal("persistent repair lost the original branch or replayed the request", err)
	}
}

func TestScopedRepairConcurrentRealSockets(t *testing.T) {
	const clients = 8
	concurrent := func(drain *sync.Mutex, request func()) {
		// A consumer can still be reading the previous burst when the next
		// one arrives. It must not cause the new sockets to lose their proof.
		drain.Lock()
		defer drain.Unlock()
		var wg sync.WaitGroup
		start := make(chan struct{})
		for range clients {
			wg.Go(func() { <-start; request() })
		}
		close(start)
		wg.Wait()
	}
	t.Run("temporary", func(t *testing.T) {
		socks := newScopedSOCKSFixture(t)
		f, observed, grant := temporaryScopedRealFixture(t, socks)
		temporaryScopedRealApply(t, f, observed, grant, 49836)
		next, _ := temporaryScopedRealCollection(t, f, observed)
		if err := InstallTemporaryTargetScopedExecutionCollection(t.Context(), next, nil); err != nil {
			t.Fatal(err)
		}
		concurrent(&temporaryScopedUses.mu, func() {
			body, m, err := temporaryScopedExchange(t)
			if err != nil || m.RouteScopedExecution == nil || !bytes.Equal(body, socks.body) {
				t.Errorf("temporary route lost a response or its selected actor: %v", err)
			}
		})
		uses := DrainRuntimeTemporaryTargetScopedUses(128)
		if len(uses) != clients || socks.httpRequests.Load() != clients+1 {
			t.Fatalf("temporary requests=%d receipts=%d", socks.httpRequests.Load()-1, len(uses))
		}
	})
	t.Run("persistent", func(t *testing.T) {
		f, review := persistentScopedActualFixture(t)
		read := persistentScopedActualApply(t, f, review, 91933)
		persistentScopedActualInstall(t, f, read, nil)
		concurrent(&persistentScopedUses.mu, func() {
			body, m, err := scopedComparisonFutureTLS(t, f, netip.MustParseAddr("8.8.8.8"))
			digest := sha256.Sum256(body)
			if err != nil || m.RouteScopedExecution == nil || hex.EncodeToString(digest[:]) != f.r.HTTP.BodySHA256 {
				t.Errorf("persistent route lost a response or its selected actor: %v", err)
			}
		})
		uses := DrainRuntimePersistentRepairScopedUses(128)
		if len(uses) != clients || f.originCalls.Load() != clients+1 {
			t.Fatalf("persistent requests=%d receipts=%d", f.originCalls.Load()-1, len(uses))
		}
	})
}

func (q *repairTerminals[T]) clearForTest() {
	q.mu.Lock()
	defer q.mu.Unlock()
	for i := range q.slots {
		q.slots[i].Store(nil)
	}
}
func (q *repairTerminals[T]) occupiedForTest() int {
	n := 0
	for i := range q.slots {
		if q.slots[i].Load() != nil {
			n++
		}
	}
	return n
}
