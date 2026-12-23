//go:build linux && netpilot_transfer_lab

package mihomo

import (
	"context"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"testing"
	"time"
)

// Actual sockets and tracker windows, including the native rolling-window
// overlap. No hand-authored rates, injected Core events or clock advances.
func TestDefaultTransferNativeLateCohortProgress(t *testing.T) {
	if direction := os.Getenv("NETPILOT_LATE_COHORT_CHILD"); direction != "" {
		runScopedMeasuredTransferLab(t, direction)
		return
	}
	for _, direction := range []string{"proxy_to_direct_late_cohort", "direct_to_proxy_late_cohort", "proxy_to_direct_late_collect", "direct_to_proxy_late_collect"} {
		t.Run(direction, func(t *testing.T) {
			t.Parallel()
			executable, err := os.Executable()
			if err != nil {
				t.Fatal(err)
			}
			ctx, cancel := context.WithTimeout(context.Background(), 4*time.Minute)
			defer cancel()
			cmd := exec.CommandContext(ctx, "unshare", "-Urn", "sh", "-eu", "-c", `ip link set lo up
ip addr add 198.51.100.10/32 dev lo
ip addr add 198.51.100.11/32 dev lo
ip addr add 198.51.100.20/32 dev lo
ip addr add 198.51.100.21/32 dev lo
ip addr add 198.51.100.53/32 dev lo
exec "$@"`, "netpilot-late-cohort-lab", executable, "-test.run=^TestDefaultTransferNativeLateCohortProgress$", "-test.v")
			cmd.Env = append(os.Environ(), "NETPILOT_LATE_COHORT_CHILD="+direction)
			if dir := os.Getenv("NETPILOT_TRANSFER_LAB_DIR"); dir != "" {
				if err := os.MkdirAll(dir, 0755); err != nil {
					t.Fatal(err)
				}
			}
			output, err := cmd.CombinedOutput()
			if dir := os.Getenv("NETPILOT_TRANSFER_LAB_DIR"); dir != "" {
				if e := os.WriteFile(filepath.Join(dir, direction+".log"), output, 0644); e != nil {
					t.Fatal(e)
				}
			}
			if err != nil {
				t.Fatalf("isolated late-cohort lab: %v\n%s", err, output)
			}
			t.Logf("%s", output)
		})
	}
}

type nativeLateCohortProgress struct{ CompletedComparison bool }

func (lab *measuredTransferLab) observeScopedLateProgress(t *testing.T) {
	t.Helper()
	s := lab.scoped
	if s.readings["withdrawn"] != nil {
		return
	}
	read := s.export(t, fmt.Sprintf("live-progress-%02d", len(s.readings)))
	var n uint32
	for _, p := range read.Paths {
		n += p.TrialSampleCount
	}
	expected := uint32(1)
	if lab.lateCohort.CompletedComparison {
		expected = 3
	}
	if s.initial == nil && n == expected {
		h := s.health(t)
		if expected == 3 {
			if read.State != "comparison_ready" || h.TransferComparison == nil {
				t.Fatal("early progress did not create comparison", read.State)
			}
		} else if h.Trial == nil || h.TransferComparison != nil || h.Trial.Metadata().IdentitySHA256 != s.originalTrial.IdentitySHA256 {
			t.Fatal("incomplete progress recreated or closed the trial", read.State, h.Trial)
		}
		s.initial = read
	}
	if read.State != "incomparable" {
		return
	}
	h := s.health(t)
	if s.initial == nil || read.GetWithdrawal().GetReasonCode() != "contrary_active_progress" ||
		h.Trial != nil || h.TransferComparison != nil || read.RequestedDestinationRelation != "" || len(read.ReviewPaths) != 0 ||
		time.Now().UnixMilli() >= s.originalTrial.ValidUntilUnixMS {
		t.Fatal("late cohort lost its withdrawal boundary", read)
	}
	s.checkOriginal(t, read, "late progress")
	s.readings["withdrawn"] = read
}
func (lab *measuredTransferLab) checkLateScopedCohort(t *testing.T, direction string, r measuredResource, finish func(), baseline []measuredTransferReceipt) {
	t.Helper()
	s := lab.scoped
	n := 0
	if lab.lateCohort.CompletedComparison {
		n = 2
	}
	for i := 0; i < n; i++ {
		r(fmt.Sprintf("early-trial-%d", i), s.fast, "trial_candidate")
	}
	late := r("late-cohort", s.fast, "trial_candidate")
	if s.readings["withdrawn"] == nil || late.Bytes != len(lab.body) {
		t.Fatal("missing withdrawal while the same real socket was still active", late)
	}
	for i := 0; i < 2; i++ {
		h := s.health(t)
		if h.TransferComparison != nil || h.Trial != nil {
			t.Fatal("withdrawn comparison or trial returned")
		}
		r(fmt.Sprintf("after-late-%d", i), s.original, "ordinary")
	}
	r("other-after-late-progress", "AUTO", "ungranted")
	finish()
	s.checkPermission(t)
	lab.verifyMeasuredResources(t, direction, baseline, nil, 8+n, nil, nil)
}
