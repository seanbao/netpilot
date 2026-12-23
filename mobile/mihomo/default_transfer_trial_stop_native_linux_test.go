//go:build linux && netpilot_transfer_lab

package mihomo

import (
	"testing"
	"time"
)

// Release the same already-sent response after Core withdraws its trial.
// A single full client/server receipt detects both interruption and replay.
func (lab *measuredTransferLab) checkScopedTrialStop(t *testing.T, direction string, r measuredResource, finish func(), baseline []measuredTransferReceipt) {
	t.Helper()
	s := lab.scoped
	r("progress-budget", s.fast, "trial_candidate")
	v := s.export(t, "stopped")
	if !lab.progressStopPublished || time.Now().UnixMilli() >= s.originalTrial.ValidUntilUnixMS ||
		v.State != "trial_stopped" || v.GetWithdrawal().GetReasonCode() != "early_progress_budget" || v.GetTrial().GetIdentitySha256() != s.originalTrial.IdentitySHA256 {
		t.Fatal("real stalled trial did not stop before expiry", v)
	}
	r("after-progress-stop-1", s.original, "ordinary")
	r("after-progress-stop-2", s.original, "ordinary")
	r("proxy-only-after-progress-stop", "AUTO", "ungranted")
	finish()
	s.checkPermission(t)
	lab.verifyMeasuredResources(t, direction, baseline, nil, 8, nil, nil)
}
