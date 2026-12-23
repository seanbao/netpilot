//go:build linux && netpilot_transfer_lab

package mihomo

import (
	"context"
	"encoding/json"
	"net"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"

	C "github.com/metacubex/mihomo/constant"
)

// These are real native URLTest groups, HTTP proxy sockets and health responses.
// No ForceSet, invented delay history, config publication or application replay
// creates the change. This isolates group identity freshness from speed relearning.
func TestDefaultTransferNativeAutomaticGroupChange(t *testing.T) {
	if direction := os.Getenv("NETPILOT_GROUP_LAB_CHILD"); direction != "" {
		runScopedMeasuredTransferLab(t, direction+"_autogroup")
		return
	}
	for _, direction := range []string{"proxy_to_direct", "direct_to_proxy"} {
		t.Run(direction, func(t *testing.T) {
			t.Parallel()
			executable, err := os.Executable()
			if err != nil {
				t.Fatal(err)
			}
			ctx, cancel := context.WithTimeout(context.Background(), 3*time.Minute)
			defer cancel()
			cmd := exec.CommandContext(ctx, "unshare", "-Urn", "sh", "-eu", "-c", `ip link set lo up
ip addr add 198.51.100.10/32 dev lo
ip addr add 198.51.100.11/32 dev lo
ip addr add 198.51.100.20/32 dev lo
ip addr add 198.51.100.21/32 dev lo
ip addr add 198.51.100.53/32 dev lo
exec "$@"`, "netpilot-group-lab", executable, "-test.run=^TestDefaultTransferNativeAutomaticGroupChange$", "-test.v")
			cmd.Env = append(os.Environ(), "NETPILOT_GROUP_LAB_CHILD="+direction)
			if dir := os.Getenv("NETPILOT_TRANSFER_LAB_DIR"); dir != "" {
				if err := os.MkdirAll(dir, 0755); err != nil {
					t.Fatal(err)
				}
			}
			output, err := cmd.CombinedOutput()
			if dir := os.Getenv("NETPILOT_TRANSFER_LAB_DIR"); dir != "" {
				if e := os.MkdirAll(dir, 0755); e != nil {
					t.Fatal(e)
				}
				if e := os.WriteFile(filepath.Join(dir, direction+"_autogroup.log"), output, 0644); e != nil {
					t.Fatal(e)
				}
			}
			if err != nil {
				t.Fatalf("isolated automatic group lab: %v\n%s", err, output)
			}
			t.Logf("%s", output)
		})
	}
}

const groupHealthURL = "http://198.51.100.20:8080/health"

func (lab *measuredTransferLab) startGroupHealthServer(t *testing.T) {
	t.Helper()
	listener, err := net.Listen("tcp4", "198.51.100.20:8080")
	if err != nil {
		t.Fatal(err)
	}
	server := &http.Server{Handler: http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/health" {
			http.NotFound(w, r)
			return
		}
		fromB := strings.HasPrefix(r.RemoteAddr, "198.51.100.21:")
		delay := 15 * time.Millisecond
		if fromB != lab.healthFastB.Load() {
			delay = 150 * time.Millisecond
		}
		time.Sleep(delay)
		w.WriteHeader(http.StatusNoContent)
	})}
	t.Cleanup(func() { server.Close() })
	go server.Serve(listener)
}

func (lab *measuredTransferLab) probeAutomaticGroup(t *testing.T, proxies map[string]C.Proxy, useB bool) {
	t.Helper()
	lab.healthFastB.Store(useB)
	// The first real request in a new network namespace also pays cold
	// initialization. Exercise both peers before measuring the intended
	// latency transition. Never seed or reset the group's ranking state.
	faster, slower := "test-node", "test-node-b"
	if useB {
		faster, slower = slower, faster
	}
	delays := map[string]uint16{}
	for round := range 2 {
		for _, name := range []string{"test-node", "test-node-b"} {
			ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
			delay, err := proxies[name].URLTest(ctx, groupHealthURL, nil)
			cancel()
			if err != nil {
				t.Fatal("real proxy health request", name, err)
			}
			delays[name] = delay
		}
		t.Logf("real health round=%d delays=%v", round+1, delays)
	}
	if delays[faster] >= delays[slower] {
		t.Fatalf("health fixture did not establish the requested delay order: %v", delays)
	}
	// Mihomo's normal fastSingle cache is ten seconds. Let it expire naturally;
	// resetting it or forcing selection would bypass the scenario under test.
	deadline := time.Now().Add(12 * time.Second)
	for {
		data, err := proxies["AUTO"].MarshalJSON()
		if err != nil {
			t.Fatal(err)
		}
		var group struct {
			Now string `json:"now"`
		}
		if err := json.Unmarshal(data, &group); err != nil {
			t.Fatal(err)
		}
		if group.Now == faster {
			t.Logf("real URLTest choice=%s delays=%v", group.Now, delays)
			return
		}
		if time.Now().After(deadline) {
			t.Fatalf("URLTest did not automatically choose %s: %s, delays=%v", faster, data, delays)
		}
		time.Sleep(100 * time.Millisecond)
	}
}
