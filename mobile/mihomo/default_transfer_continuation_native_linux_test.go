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

	pb "github.com/seanbao/netpilot/internal/contract/gen/netpilot/v1"
)

// Independent processes and network namespaces in both directions. This
// mechanism experiment is not the twenty-sample E4e contract or Android TUN.
func TestDefaultTransferNativeRepeatedRateReview(t *testing.T) {
	if direction := os.Getenv("NETPILOT_TRANSFER_CONTINUATION_CHILD"); direction != "" {
		runScopedMeasuredTransferLab(t, direction)
		return
	}
	for _, direction := range []string{"proxy_to_direct_repeated", "direct_to_proxy_repeated"} {
		t.Run(direction, func(t *testing.T) {
			t.Parallel()
			executable, err := os.Executable()
			if err != nil {
				t.Fatal(err)
			}
			ctx, cancel := context.WithTimeout(context.Background(), 5*time.Minute)
			defer cancel()
			cmd := exec.CommandContext(ctx, "unshare", "-Urn", "sh", "-eu", "-c", `ip link set lo up
ip addr add 198.51.100.10/32 dev lo
ip addr add 198.51.100.11/32 dev lo
ip addr add 198.51.100.20/32 dev lo
ip addr add 198.51.100.21/32 dev lo
ip addr add 198.51.100.53/32 dev lo
exec "$@"`, "netpilot-continuation-lab", executable, "-test.run=^TestDefaultTransferNativeRepeatedRateReview$", "-test.v")
			cmd.Env = append(os.Environ(), "NETPILOT_TRANSFER_CONTINUATION_CHILD="+direction)
			output, err := cmd.CombinedOutput()
			if dir := os.Getenv("NETPILOT_TRANSFER_CONTINUATION_LAB_DIR"); dir != "" {
				if e := os.MkdirAll(dir, 0755); e != nil {
					t.Fatal(e)
				}
				if e := os.WriteFile(filepath.Join(dir, direction+".log"), output, 0644); e != nil {
					t.Fatal(e)
				}
			}
			if err != nil {
				t.Fatalf("isolated recurring review: %v\n%s", err, output)
			}
			t.Logf("%s", output)
		})
	}
}

func (lab *measuredTransferLab) checkScopedRecurringRate(t *testing.T, direction string, r measuredResource, finish func(), baseline []measuredTransferReceipt) {
	t.Helper()
	s := lab.scoped
	review := func(label string) *pb.RuntimeEnhancementTargetTransferEvidence {
		v := s.export(t, label)
		s.checkOriginal(t, v, label)
		// A spent descriptor may stay attached to a live comparison.
		// Resource settlement independently requires the ordinary lane.
		if trial := s.health(t).Trial; trial != nil && (trial.Metadata().IdentitySHA256 != s.originalTrial.IdentitySHA256 || trial.Metadata().MaxNewConnections != 3) {
			t.Fatal("ordinary review recreated a trial", label)
		}
		return v
	}
	r("first-adopted", s.fast, "ordinary")
	r("other-before-review", "AUTO", "ungranted")
	lab.reviewPhase.Store(1)
	for i := 1; i <= 3; i++ {
		id := fmt.Sprintf("first-reversal-%d", i)
		r(id, s.fast, "ordinary")
		v := review(id)
		if i < 3 && v.State != "comparison_ready" || i == 3 && v.GetWithdrawal().GetReasonCode() != "rate_advantage_lost" {
			t.Fatal("first reversal boundary", i, v.State)
		}
	}
	r("reverse-adopted", s.original, "ordinary")
	seed := review("seeded").ReviewContinuation
	if seed == nil || seed.Generation != 1 || seed.Phase != "comparison_ready" {
		t.Fatal("missing reversal comparison", seed)
	}
	r("other-after-first", "AUTO", "ungranted")
	lab.reviewPhase.Store(2)
	for i := 1; i <= 3; i++ {
		id := fmt.Sprintf("second-reversal-%d", i)
		r(id, s.original, "ordinary")
		c := review(id).ReviewContinuation
		gen := uint32(1)
		if i == 3 {
			gen = 2
		}
		if c == nil || c.Generation != gen || c.Phase != "comparison_ready" || len(c.Latest) != 2 {
			t.Fatal("second reversal boundary", i, c)
		}
		if i == 3 && (c.CurrentComparisonIdentitySha256 == seed.CurrentComparisonIdentitySha256 || c.LastWithdrawalIdentitySha256 != seed.CurrentComparisonIdentitySha256) {
			t.Fatal("previous comparison not retired")
		}
	}
	r("second-reverse-adopted", s.fast, "ordinary")
	review("adopted-after-review")
	r("other-after-second", "AUTO", "ungranted")
	finish()
	s.checkPermission(t)
	lab.verifyMeasuredResources(t, direction, baseline, nil, 19, nil, nil)
}
