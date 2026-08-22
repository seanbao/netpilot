//go:build linux && netpilot_transfer_lab

package mihomo

import (
	"context"
	"os"
	"os/exec"
	"path/filepath"
	"testing"
	"time"
)

// The parent alone creates an isolated namespace. No host route or public
// endpoint is changed/contacted; the public literal is local only in child.
func TestScopedTransferDirectionStopWholeExporter(t *testing.T) {
	if direction := os.Getenv("NETPILOT_SCOPED_DIRECTION_STOP_CHILD"); direction != "" {
		current, err := os.Readlink("/proc/self/ns/net")
		if err != nil || current == os.Getenv("NETPILOT_SCOPED_DIRECTION_STOP_PARENT_NS") || os.Getenv("NETPILOT_SCOPED_DIRECTION_STOP_PARENT_NS") == "" {
			t.Fatal("child requires a genuinely separate network namespace", err)
		}
		runScopedDirectionStop(t, direction)
		return
	}
	base := os.Getenv("NETPILOT_SCOPED_DIRECTION_STOP_DIR")
	if base != "" && (!filepath.IsAbs(base) || filepath.Clean(base) != base) {
		t.Fatal("export directory must be clean absolute")
	}
	parentNS, err := os.Readlink("/proc/self/ns/net")
	if err != nil {
		t.Fatal(err)
	}
	executable, err := os.Executable()
	if err != nil {
		t.Fatal(err)
	}
	for _, direction := range []string{"proxy_to_direct", "direct_to_proxy"} {
		t.Run(direction, func(t *testing.T) {
			ctx, cancel := context.WithTimeout(t.Context(), 2*time.Minute)
			defer cancel()
			cmd := exec.CommandContext(ctx, "unshare", "-Urn", "sh", "-eu", "-c", `ip link set lo up
ip addr add 8.8.8.8/32 dev lo
exec "$@"`, "scoped-direction-stop", executable, "-test.run=^TestScopedTransferDirectionStopWholeExporter$", "-test.v")
			cmd.Env = append(os.Environ(), "NETPILOT_SCOPED_DIRECTION_STOP_CHILD="+direction, "NETPILOT_SCOPED_DIRECTION_STOP_PARENT_NS="+parentNS)
			output, e := cmd.CombinedOutput()
			if base != "" {
				if err := os.WriteFile(filepath.Join(base, direction+".child.log"), output, 0600); err != nil {
					t.Fatal(err)
				}
			}
			if e != nil {
				t.Fatalf("real isolated current direction STOP: %v\n%s", e, output)
			}
			t.Logf("%s", output)
		})
	}
}
