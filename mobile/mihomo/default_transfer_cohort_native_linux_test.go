//go:build linux && netpilot_transfer_lab

package mihomo

import (
	"context"
	"encoding/json"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"reflect"
	"testing"
	"time"

	contractv1 "github.com/seanbao/netpilot/internal/contract/gen/netpilot/v1"
	"github.com/seanbao/netpilot/internal/routing"
	"google.golang.org/protobuf/proto"
)

// Actual sockets and tracker windows, including the native rolling-window
// overlap. No hand-authored rates, injected Core events or clock advances.
func TestDefaultTransferNativeLateCohortProgress(t *testing.T) {
	if direction := os.Getenv("NETPILOT_LATE_COHORT_CHILD"); direction != "" {
		runMeasuredTransferLab(t, direction)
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

type nativeLateCohortProgress struct {
	CompletedComparison bool                                      `json:"completed_comparison"`
	Initial             *contractv1.RuntimeTargetTransferEvidence `json:"initial_read"`
	Retired             *contractv1.RuntimeTargetTransferEvidence `json:"retired_read"`
	RetiredAtUnixMS     int64                                     `json:"retired_at_unix_ms"`
	Plan                routing.RouteCatalogTargetPlan            `json:"initial_plan"`
}

func (lab *measuredTransferLab) observeLateCohortProgress(t *testing.T) {
	t.Helper()
	progress := lab.lateCohort
	if progress.Retired != nil {
		return
	}
	hot := lab.targetPlan(t, lab.build(t))
	read := lab.continuationRead(t, "late-cohort", "passive-progress")
	if !reflect.DeepEqual(hot.Binding, progress.Plan.Binding) {
		t.Fatal("controlled rate change unexpectedly changed binding")
	}
	want := uint32(1)
	if progress.CompletedComparison {
		want = 3
	}
	var trialSamples uint32
	for _, p := range read.Paths {
		trialSamples += p.TrialSampleCount
	}
	if progress.Initial == nil && trialSamples == want {
		if progress.CompletedComparison {
			if read.State != "comparison_ready" || hot.Plan.ReasonCode != routing.RoutePlanReasonTargetTransfer || hot.Plan.Primary != progress.Plan.TransferTrial.Candidate {
				t.Fatal("early real prefix did not establish the comparison", hot, read)
			}
		} else if read.State != "collecting" || hot.TransferTrial == nil || hot.Plan.Primary != progress.Plan.Plan.Primary {
			t.Fatal("incomplete real cohort did not retain the original bounded trial", hot, read)
		}
		progress.Initial = read
	}
	if read.State != "incomparable" {
		return
	}
	if progress.Initial == nil || hot.TransferTrial != nil || hot.Plan.ReasonCode != routing.RoutePlanReasonTransferTrialEnded ||
		hot.Plan.Primary != progress.Plan.Plan.Primary || hot.TransferPathGuard == nil ||
		read.ValidUntilUnixMs != progress.Initial.ValidUntilUnixMs || !proto.Equal(read.Trial, progress.Initial.Trial) ||
		len(read.Paths) != len(progress.Initial.Paths) || read.RequestedDestinationRelation != "" || len(read.ReviewPaths) != 0 {
		t.Fatal("late progress did not only withdraw the original comparison/allowance", hot, read)
	}
	for i, p := range read.Paths {
		if !proto.Equal(p, progress.Initial.Paths[i]) {
			t.Fatal("late progress rewrote independent original samples")
		}
	}
	progress.Retired, progress.RetiredAtUnixMS = read, time.Now().UnixMilli()
	if progress.RetiredAtUnixMS >= progress.Plan.TransferTrial.ValidUntilUnixMS {
		t.Fatal("natural trial expiry could explain withdrawal")
	}
}

func (lab *measuredTransferLab) checkLateCohortProgress(t *testing.T, direction, baseline, candidate string, plan routing.RouteCatalogTargetPlan, finishHeld func()) {
	t.Helper()
	lab.lateCohort.Plan = plan
	if lab.lateCohort.CompletedComparison {
		for i := 0; i < 2; i++ {
			r := lab.download(t, "download.example", fmt.Sprintf("early-trial-%d", i), true)
			if r.Path != candidate {
				t.Fatal("first actual trials missed candidate")
			}
			lab.build(t)
		}
	}
	late := lab.download(t, "download.example", "late-cohort", true)
	if late.Path != candidate || lab.lateCohort.Initial == nil || lab.lateCohort.Retired == nil ||
		lab.accepted[len(lab.accepted)-1].TransferTrialIdentitySHA256 != plan.TransferTrial.IdentitySHA256 {
		t.Fatal("later same-stream progress failed to withdraw authority", late, lab.lateCohort)
	}
	var after []measuredTransferReceipt
	for _, id := range []string{"after-late-progress-1", "after-late-progress-2"} {
		hot := lab.targetPlan(t, lab.build(t))
		if hot.TransferTrial != nil || hot.Plan.ReasonCode != routing.RoutePlanReasonTransferTrialEnded {
			t.Fatal("retired allowance/comparison revived", hot)
		}
		r := lab.download(t, "download.example", id, true)
		if r.Path != baseline || lab.accepted[len(lab.accepted)-1].TransferTrialIdentitySHA256 != "" {
			t.Fatal("subsequent actual request did not return to baseline", r)
		}
		after = append(after, r)
	}
	other := lab.download(t, "proxy-only.example", "other-after-late-progress", false)
	if other.Path != "AUTO" {
		t.Fatal("unrelated proxy-only target rerouted")
	}
	finishHeld()
	lab.mu.Lock()
	receipts := append([]measuredTransferReceipt(nil), lab.receipts...)
	lab.mu.Unlock()
	want := 8 // three baselines, the late trial, two later requests, proxy-only, held
	if lab.lateCohort.CompletedComparison {
		want += 2
	}
	if len(receipts) != want || len(lab.clients) != want {
		t.Fatal("missing completion or unexpected request/replay", len(receipts), len(lab.clients))
	}
	seen := map[string]measuredTransferReceipt{}
	for _, r := range receipts {
		if _, exists := seen[r.ID]; exists {
			t.Fatal("business request replayed", r.ID)
		}
		seen[r.ID] = r
	}
	for _, client := range lab.clients {
		server := seen[client.ID]
		if client.SHA256 != server.SHA256 || client.Bytes != server.Bytes || client.Path != server.Path || client.Origin != server.Origin {
			t.Fatal("full resource client/server mismatch", client, server)
		}
	}
	if dir := os.Getenv("NETPILOT_TRANSFER_LAB_DIR"); dir != "" {
		data, err := json.MarshalIndent(map[string]any{"status": "native_late_cohort_progress_passed", "direction": direction,
			"progress": lab.lateCohort, "same_socket_completed_resource": late, "subsequent_baseline_resources": after,
			"proxy_only_resource": other, "clients": lab.clients, "servers": receipts,
			"scope": "Real isolated native TCP/TLS/HTTP and tracker windows; not Android TUN, subway, public causality or full E4e acceptance."}, "", "  ")
		if err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(filepath.Join(dir, direction+".json"), data, 0644); err != nil {
			t.Fatal(err)
		}
	}
}
