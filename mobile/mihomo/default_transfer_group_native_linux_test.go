//go:build linux && netpilot_transfer_lab

package mihomo

import (
	"context"
	"encoding/json"
	"fmt"
	"net"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/metacubex/mihomo/common/ruleauthority"
	C "github.com/metacubex/mihomo/constant"
	"github.com/seanbao/netpilot/internal/routing"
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
	delays := map[string]uint16{}
	for _, name := range []string{"test-node", "test-node-b"} {
		ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
		delay, err := proxies[name].URLTest(ctx, groupHealthURL, nil)
		cancel()
		if err != nil {
			t.Fatal("real proxy health request", name, err)
		}
		delays[name] = delay
	}
	expected := "test-node"
	if useB {
		expected = "test-node-b"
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
		if group.Now == expected {
			t.Logf("real URLTest choice=%s delays=%v", group.Now, delays)
			return
		}
		if time.Now().After(deadline) {
			t.Fatalf("URLTest did not automatically choose %s: %s, delays=%v", expected, data, delays)
		}
		time.Sleep(100 * time.Millisecond)
	}
}

func (lab *measuredTransferLab) checkAutomaticGroupBeforeDial(t *testing.T, direction string, proxies map[string]C.Proxy, finishHeld func()) {
	t.Helper()
	original := "AUTO"
	if strings.HasPrefix(direction, "direct_to_proxy") {
		original = "DIRECT"
	}
	before := lab.targetPlan(t, lab.build(t))
	source := ruleauthority.Read().Source()
	lab.probeAutomaticGroup(t, proxies, true)
	if ruleauthority.Read().Source() != source {
		t.Fatal("automatic choice must not masquerade as a structural provider/config change")
	}
	after := lab.download(t, "download.example", "after-automatic-group-change", true)
	other := lab.download(t, "proxy-only.example", "other-after-group-change", false)
	rebuilt := lab.targetPlan(t, lab.build(t))
	if rebuilt.Plan.ReasonCode == routing.RoutePlanReasonTargetTransfer || rebuilt.TransferTrial != nil || rebuilt.TransferPathGuard != nil {
		t.Fatal("Core republished retired transfer cohort", rebuilt)
	}
	finishHeld()
	lab.mu.Lock()
	receipts := append([]measuredTransferReceipt(nil), lab.receipts...)
	lab.mu.Unlock()
	if len(receipts) != 9 || len(lab.clients) != len(receipts) {
		t.Fatalf("unexpected/replayed or missing resource: server=%d client=%d", len(receipts), len(lab.clients))
	}
	byID := map[string]measuredTransferReceipt{}
	for _, receipt := range receipts {
		if _, ok := byID[receipt.ID]; ok {
			t.Fatal("duplicate application request", receipt.ID)
		}
		byID[receipt.ID] = receipt
	}
	for _, client := range lab.clients {
		server, ok := byID[client.ID]
		if !ok || client.SHA256 != server.SHA256 || client.Bytes != server.Bytes || client.Path != server.Path {
			t.Fatalf("unmatched completed content: %v %v", client, server)
		}
	}
	if other.Path != "AUTO" {
		t.Fatal("unrelated proxy target was rerouted", other)
	}
	proof := map[string]any{"direction": direction, "source_before_and_after": source, "old_plan_primary": before.Plan.Primary, "actual_auto_member": "test-node-b", "after_change": after, "unrelated": other, "old_connection_preserved": true, "client_receipts": lab.clients, "server_receipts": receipts, "evidence": "real native group and sockets in isolated Linux; no Android/public-performance claim"}
	if dir := os.Getenv("NETPILOT_TRANSFER_LAB_DIR"); dir != "" {
		data, err := json.MarshalIndent(proof, "", "  ")
		if err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(filepath.Join(dir, direction+".json"), data, 0644); err != nil {
			t.Fatal(err)
		}
	}
	if after.Path != original {
		t.Fatalf("old throughput conclusion survived actual URLTest member change before the next dial: old=%s member=test-node-b actual=%s want cold original=%s; completed=%+v", fmt.Sprint(before.Plan.Primary), after.Path, original, after)
	}
}
