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

	"google.golang.org/protobuf/proto"
)

// Natural wall-clock expiry, real TLS resources and native winner reports.
// No synthetic progress, altered TTL, subscription edit or replayed request.
func TestDefaultTransferNativeRelearning(t *testing.T) {
	if dir := os.Getenv("NETPILOT_TRANSFER_LAB_DIR"); dir != "" {
		if err := os.MkdirAll(dir, 0755); err != nil {
			t.Fatal(err)
		}
	}
	if direction := os.Getenv("NETPILOT_RELEARN_LAB_CHILD"); direction != "" {
		runScopedMeasuredTransferLab(t, direction+"_relearn")
		return
	}
	for _, direction := range []string{"proxy_to_direct", "direct_to_proxy"} {
		t.Run(direction, func(t *testing.T) {
			t.Parallel()
			executable, err := os.Executable()
			if err != nil {
				t.Fatal(err)
			}
			ctx, cancel := context.WithTimeout(context.Background(), 8*time.Minute)
			defer cancel()
			cmd := exec.CommandContext(ctx, "unshare", "-Urn", "--", "sh", "-ec", `ip link set lo up
ip address add 198.51.100.10/32 dev lo
ip address add 198.51.100.11/32 dev lo
ip address add 198.51.100.20/32 dev lo
ip address add 198.51.100.21/32 dev lo
ip address add 198.51.100.53/32 dev lo
exec "$@"`, "netpilot-relearning-lab", executable, "-test.run=^TestDefaultTransferNativeRelearning$", "-test.v")
			cmd.Env = append(os.Environ(), "NETPILOT_RELEARN_LAB_CHILD="+direction)
			output, err := cmd.CombinedOutput()
			if dir := os.Getenv("NETPILOT_TRANSFER_LAB_DIR"); dir != "" {
				if e := os.MkdirAll(dir, 0755); e != nil {
					t.Fatal(e)
				}
				if e := os.WriteFile(filepath.Join(dir, direction+"_relearning.log"), output, 0644); e != nil {
					t.Fatal(e)
				}
			}
			if err != nil {
				t.Fatalf("isolated relearning lab: %v\n%s", err, output)
			}
			t.Logf("%s", output)
		})
	}
}

// Wait on the actual cohort deadline. A renewal may refresh permissions,
// never the sample window. Only sockets started after expiry can relearn.
func (lab *measuredTransferLab) checkScopedRelearning(t *testing.T, direction string, r measuredResource, finish func(), baseline []measuredTransferReceipt) {
	t.Helper()
	s := lab.scoped
	old := s.initial
	deadline := time.UnixMilli(old.ValidUntilUnixMs)
	t.Logf("natural cohort deadline in %v", time.Until(deadline))
	time.Sleep(time.Until(deadline.Add(-23 * time.Second)))
	for i := 0; i < 3; i++ {
		id := fmt.Sprintf("late-old-%d", i)
		r(id, s.fast, "ordinary")
		s.checkOriginal(t, s.export(t, id), id)
	}
	time.Sleep(time.Until(deadline.Add(50 * time.Millisecond)))
	s.ensureSource(t)
	if h := s.health(t); h.Trial != nil || h.TransferComparison != nil {
		t.Fatal("old associations renewed expired authority")
	}
	for i := 0; i < 3; i++ {
		// Ordinary ranking may retain a fast path after the permission
		// to use a stored comparison expires. Isolate the new sample count.
		r(fmt.Sprintf("fresh-baseline-%d", i), s.fast, "ordinary")
		if h := s.health(t); h.TransferComparison != nil || i < 2 && h.Trial != nil {
			t.Fatal("insufficient fresh samples issued authority")
		}
	}
	s.trial = s.health(t).Trial
	if s.trial == nil {
		t.Fatal("no trial after three fresh samples")
	}
	m := s.trial.Metadata()
	if m.IdentitySHA256 == s.originalTrial.IdentitySHA256 || m.MaxNewConnections != 3 || m.MaxConcurrentConnections != 1 {
		t.Fatal("fresh finite trial mismatch", m)
	}
	s.originalTrial = m
	for i := 0; i < 3; i++ {
		r(fmt.Sprintf("fresh-trial-%d", i), s.original, "trial_candidate")
		if i < 2 && s.health(t).TransferComparison != nil {
			t.Fatal("incomplete trial promoted")
		}
	}
	v := s.export(t, "second-comparison")
	if v.State != "comparison_ready" || v.CreatedAtUnixMs <= old.ValidUntilUnixMs || v.ComparisonIdentitySha256 == old.ComparisonIdentitySha256 ||
		v.GetTrial().GetIdentitySha256() != m.IdentitySHA256 || proto.Equal(v.Trial, old.Trial) || s.health(t).TransferComparison == nil {
		t.Fatal("independent comparison not established", v)
	}
	var warm []measuredTransferReceipt
	for i := 0; i < 3; i++ {
		warm = append(warm, r(fmt.Sprintf("fresh-adopted-%d", i), s.fast, "ordinary"))
		r(fmt.Sprintf("other-fresh-%d", i), "AUTO", "ungranted")
	}
	finish()
	s.checkPermission(t)
	lab.verifyMeasuredResources(t, direction, baseline, warm, 22, nil, nil)
}
