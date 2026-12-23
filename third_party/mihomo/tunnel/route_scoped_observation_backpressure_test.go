package tunnel

import (
	"testing"
	"time"
)

func TestFullObservationSlotsCoalesceOnlyRedundantIO(t *testing.T) {
	f := &RouteScopedTCPFlow{started: time.Now()}
	c := &routeScopedTCPConn{flow: f}
	if !c.slotRetryDue(0) || !c.slotRetryDue(0) {
		t.Fatal("ordinary contention changed retry semantics")
	}
	f.NoteObservationSlotFull()
	c.upload.Store(1)
	if !c.slotRetryDue(0) {
		t.Fatal("first write withheld")
	}
	for i := 0; i < 4096; i++ {
		c.upload.Add(1)
		if c.slotRetryDue(time.Duration(i) * time.Nanosecond) {
			t.Fatal("repeated write retried immediately")
		}
	}
	for _, n := range []uint64{1, initialResponseBytes, payloadResponseBytes} {
		c.download.Store(n)
		if !c.slotRetryDue(time.Millisecond) || c.slotRetryDue(time.Millisecond) {
			t.Fatalf("reply boundary %d must be attempted once in a full turn", n)
		}
	}
	if c.slotRetryDue(4*time.Millisecond) || !c.slotRetryDue(5*time.Millisecond) {
		t.Fatal("first regular I/O after coalescing did not get a new opportunity")
	}
	c.terminalPending.Store(&routeScopedTerminalObservation{})
	if !c.slotRetryDue(5 * time.Millisecond) {
		t.Fatal("delayed pending Close")
	}
	f.started = time.Now().Add(-time.Second)
	if c.tryObservationAdmission() {
		t.Fatal("close extended the observation window")
	}
}
