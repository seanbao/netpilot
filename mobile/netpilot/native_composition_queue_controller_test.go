//go:build netpilot_native_composition

package netpilot

import (
	"errors"
	"reflect"
	"testing"
	"time"

	C "github.com/metacubex/mihomo/constant"
	"github.com/seanbao/netpilot/internal/appservice"
	native "github.com/seanbao/netpilot/mobile/mihomo"
)

// These helpers append a separate, destructive, final case to an already
// genuinely admitted/public-review-confirmed composition fixture. A controller
// mutexes only prevent the existing worker from ACKing this test's real terminal
// receipt before the failure is inspected. The normal worker lock order is kept.
// Nothing replaces Core/native source,
// the opaque lease, Current, the parser, a native outcome, or a physical owner.
// This build tag still supplies test-owned host platform/TUN lifecycle only;
// these are host composition tests, not Android or physical network evidence.
func compositionTemporaryClosedCoreUse(t *testing.T, svc *appservice.Service, profile string, body []byte, exchange func() ([]byte, *C.Metadata, error)) int64 {
	t.Helper()
	productionScopedEnhancements.mu.Lock()
	defer productionScopedEnhancements.mu.Unlock()
	c := &productionTemporaryTargets
	c.mu.Lock()
	locked := true
	defer func() {
		if locked {
			c.mu.Unlock()
		}
	}()
	if c.service != svc || c.profile != profile || c.owned == nil || !c.owned.Installed() {
		t.Fatal("queue case does not own the original real temporary installation")
	}
	owned := c.owned
	if err := c.flushLocked(t.Context(), svc); err != nil {
		t.Fatal("original temporary receipts must settle before distinct case", err)
	}
	if rows := native.DrainRuntimeTemporaryTargetScopedUses(128); len(rows) != 0 {
		t.Fatal("original temporary receipt unexpectedly remained pending", len(rows))
	}
	// The orchestration must propagate a real cross-controller busy fence, not
	// drain rows owned by the busy controller or install a replacement actor.
	if err := (&scopedEnhancementController{}).flush(t.Context(), svc); !errors.Is(err, appservice.ErrRuntimeTemporaryTargetRouteSource) {
		t.Fatal("temporary busy fence was not propagated", err)
	}
	got, metadata, err := exchange()
	if err != nil || !reflect.DeepEqual(got, body) || metadata == nil || metadata.RouteScopedExecution == nil {
		t.Fatal("queue case needs a genuine selected full HTTP response", err)
	}
	rows := native.DrainRuntimeTemporaryTargetScopedUses(128)
	if len(rows) != 1 || rows[0] == nil || rows[0].Execution() == nil {
		t.Fatal("actual temporary terminal queue missing or foreign rows", len(rows))
	}
	facts, execution := rows[0].Facts(), rows[0].Execution()
	if execution.Record() == nil || execution.Record().ProfileID != profile || facts.AttemptReference == "" || facts.DialOutcome != "returned_connection" || facts.UploadBytes == 0 || facts.DownloadBytes < uint64(len(body)) || !native.RuntimeTemporaryTargetScopedUsesPending(rows) {
		t.Fatal("actual temporary native receipt is incomplete or already ACKed")
	}
	if err := svc.Close(); err != nil {
		t.Fatal("close actual Core", err)
	}
	// Exactly the real report lane, once per explicit caller. Its original
	// native freshness guard and original close+500ms bound are not extended.
	if err := c.flushLocked(t.Context(), svc); !errors.Is(err, appservice.ErrServiceClosed) {
		t.Fatal("closed Core temporary report must fail without ACK", err)
	}
	assertPending := func() {
		t.Helper()
		after := native.DrainRuntimeTemporaryTargetScopedUses(128)
		if len(after) != 1 || after[0].Execution() != execution || !reflect.DeepEqual(after[0].Facts(), facts) || !native.RuntimeTemporaryTargetScopedUsesPending(after) || c.owned != owned || c.service != svc || c.profile != profile {
			t.Fatal("failed temporary report lost/rebased/ACKed receipt or ownership")
		}
	}
	assertPending()
	c.mu.Unlock()
	locked = false
	if err := c.flushOwned(t.Context()); !errors.Is(err, appservice.ErrServiceClosed) {
		t.Fatal("temporary owned flush swallowed real report failure", err)
	}
	if err := c.refresh(t.Context(), svc, profile); !errors.Is(err, appservice.ErrServiceClosed) {
		t.Fatal("temporary refresh swallowed failed old owned queue", err)
	}
	c.mu.Lock()
	locked = true
	assertPending()
	if time.Now().UnixMilli()-facts.SettledAtUnixMS >= 500 {
		t.Fatal("test exceeded original receipt report window; not an ACK proof")
	}
	return facts.SettledAtUnixMS + 500
}

func compositionPersistentClosedCoreUse(t *testing.T, svc *appservice.Service, profile string, body []byte, exchange func() ([]byte, *C.Metadata, error)) int64 {
	t.Helper()
	productionScopedEnhancements.mu.Lock()
	defer productionScopedEnhancements.mu.Unlock()
	c := &productionPersistentRepairs
	c.mu.Lock()
	locked := true
	defer func() {
		if locked {
			c.mu.Unlock()
		}
	}()
	if c.service != svc || c.profile != profile || c.owned == nil || !c.owned.Installed() {
		t.Fatal("queue case does not own the original real persistent installation")
	}
	owned := c.owned
	if err := c.flushLocked(t.Context()); err != nil {
		t.Fatal("original persistent receipts must settle before distinct case", err)
	}
	if rows := native.DrainRuntimePersistentRepairScopedUses(128); len(rows) != 0 {
		t.Fatal("original persistent receipt unexpectedly remained pending", len(rows))
	}
	if err := (&scopedEnhancementController{}).flush(t.Context(), svc); !errors.Is(err, appservice.ErrRuntimeTemporaryTargetRouteSource) {
		t.Fatal("persistent busy fence was not propagated", err)
	}
	got, metadata, err := exchange()
	if err != nil || !reflect.DeepEqual(got, body) || metadata == nil || metadata.RouteScopedExecution == nil {
		t.Fatal("persistent queue case requires genuine TLS/full HTTP body", err)
	}
	rows := native.DrainRuntimePersistentRepairScopedUses(128)
	if len(rows) != 1 || rows[0] == nil || rows[0].Execution() == nil {
		t.Fatal("actual persistent terminal queue missing or foreign rows", len(rows))
	}
	facts, execution := rows[0].Facts(), rows[0].Execution()
	if execution.Record() == nil || execution.Record().Reviewed.ProfileID != profile || facts.AttemptReference == "" || facts.Outcome != "stream_complete" || facts.UploadBytes == 0 || facts.DownloadBytes < uint64(len(body)) || !native.RuntimePersistentRepairScopedUsesPending(rows) {
		t.Fatal("actual persistent native receipt is incomplete or already ACKed")
	}
	if err := svc.Close(); err != nil {
		t.Fatal("close actual Core", err)
	}
	if err := c.flushLocked(t.Context()); !errors.Is(err, appservice.ErrServiceClosed) {
		t.Fatal("closed Core persistent report must fail without ACK", err)
	}
	assertPending := func() {
		t.Helper()
		after := native.DrainRuntimePersistentRepairScopedUses(128)
		if len(after) != 1 || after[0].Execution() != execution || !reflect.DeepEqual(after[0].Facts(), facts) || !native.RuntimePersistentRepairScopedUsesPending(after) || c.owned != owned || c.service != svc || c.profile != profile {
			t.Fatal("failed persistent report lost/rebased/ACKed receipt or ownership")
		}
	}
	assertPending()
	c.mu.Unlock()
	locked = false
	if err := c.flushOwned(t.Context()); !errors.Is(err, appservice.ErrServiceClosed) {
		t.Fatal("persistent owned flush swallowed real report failure", err)
	}
	if err := c.refresh(t.Context(), svc, profile); !errors.Is(err, appservice.ErrServiceClosed) {
		t.Fatal("persistent refresh swallowed failed old owned queue", err)
	}
	c.mu.Lock()
	locked = true
	assertPending()
	if time.Now().UnixMilli()-facts.EndedAtUnixMS >= 500 {
		t.Fatal("test exceeded original receipt report window; not an ACK proof")
	}
	return facts.EndedAtUnixMS + 500
}

// The no-ACK proof above has already finished within the original native
// Close+500ms window. Stop retires the holder but deliberately preserves terminal
// historical receipts until that fixed boundary. This test-owned cleanup waits
// only for this actual row's original expiry and invokes the production drain's
// expiry pruning once, preventing a foreign next fixture from inheriting it.
// It neither ACKs the row nor clears a private queue nor extends any deadline.
// This is host fixture resource retirement, not recovery or physical proof.
func compositionRetireClosedCoreUse(t *testing.T, originalExpiryUnixMS int64, drainCount func() int) {
	t.Helper()
	productionScopedEnhancements.mu.Lock()
	defer productionScopedEnhancements.mu.Unlock()
	if originalExpiryUnixMS <= 0 || originalExpiryUnixMS-time.Now().UnixMilli() > 500 {
		t.Fatal("cleanup lacks the actual terminal receipt's original expiry")
	}
	if wait := time.Until(time.UnixMilli(originalExpiryUnixMS)); wait > 0 {
		timer := time.NewTimer(wait)
		defer timer.Stop()
		select {
		case <-timer.C:
		case <-t.Context().Done():
			t.Fatal("owned terminal receipt cleanup cancelled", t.Context().Err())
		}
	}
	if time.Now().UnixMilli() < originalExpiryUnixMS {
		t.Fatal("cleanup returned before original terminal expiry")
	}
	if count := drainCount(); count != 0 {
		t.Fatal("production expiry pruning retained stopped fixture's terminal receipts", count)
	}
}
