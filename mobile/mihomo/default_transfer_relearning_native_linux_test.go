//go:build linux && netpilot_transfer_lab

package mihomo

import (
	"context"
	"encoding/json"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"testing"
	"time"

	"github.com/seanbao/netpilot/internal/appservice"
	"github.com/seanbao/netpilot/internal/routing"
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
		runMeasuredTransferLab(t, direction+"_autogroup")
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

func (lab *measuredTransferLab) checkFreshTransferCohort(t *testing.T, direction string, old routing.RouteTransferPathGuard, original, fast string) {
	t.Helper()
	proof := map[string]any{"direction": direction, "old_guard": old, "evidence": "isolated Linux, actual native TLS downloads and natural expiry; not Android or public performance"}
	save := func(phase string) {
		proof["phase"] = phase
		proof["observed_at"] = time.Now().UTC().Format(time.RFC3339Nano)
		if dir := os.Getenv("NETPILOT_TRANSFER_LAB_DIR"); dir != "" {
			data, err := json.MarshalIndent(proof, "", "  ")
			if err != nil {
				t.Fatal(err)
			}
			if err := os.WriteFile(filepath.Join(dir, direction+"_relearning.json"), data, 0644); err != nil {
				t.Fatal(err)
			}
		}
	}
	waitUntil := func(at int64) {
		for time.Now().UnixMilli() < at {
			time.Sleep(min(time.Second, time.Until(time.UnixMilli(at))))
		}
	}
	save("waiting_for_original_cohort_expiry")
	// Three permitted-path downloads finish shortly before the old boundary.
	// Health-based selection may already prefer DIRECT after group retirement;
	// the assertion concerns transfer authority, not an unconditional original route.
	// Their native admissions remain live beyond that boundary and used to
	// mint a second cohort even though no post-expiry connection existed.
	waitUntil(old.ValidUntilUnixMS - 30_000)
	var late []measuredTransferReceipt
	var latePlans []routing.RouteCatalogTargetPlan
	for i := 0; i < 3; i++ {
		before := lab.targetPlan(t, lab.build(t))
		latePlans = append(latePlans, before)
		if before.TransferTrial != nil || before.Plan.ReasonCode == routing.RoutePlanReasonTargetTransfer {
			t.Fatal("old retired transfer authority returned before expiry", before)
		}
		r := lab.download(t, "download.example", fmt.Sprintf("late-old-%d", i), true)
		e := lab.accepted[len(lab.accepted)-1]
		if r.Path != routePlanPathTag(before.Plan.Primary) || e.EndedUnixNS/1_000_000 >= old.ValidUntilUnixMS || time.Now().UnixMilli() >= old.ValidUntilUnixMS {
			t.Fatal("late baseline missed original cohort", r)
		}
		late = append(late, r)
	}
	proof["late_old_downloads"] = late
	proof["late_old_plans"] = latePlans
	proof["configured_original"] = original
	save("old_downloads_completed_before_expiry")
	waitUntil(old.ValidUntilUnixMS + 50)
	after := lab.targetPlan(t, lab.build(t))
	if after.TransferTrial != nil || after.Plan.ReasonCode == routing.RoutePlanReasonTargetTransfer {
		t.Fatal("old connections renewed transfer authority after expiry", after)
	}
	proof["old_streams_did_not_renew_trial"] = true
	save("expired_without_fresh_trial")
	baseline := routePlanPathTag(after.Plan.Primary)
	proof["fresh_baseline"] = baseline
	for i := 0; i < 3; i++ {
		r := lab.download(t, "download.example", fmt.Sprintf("fresh-baseline-%d", i), true)
		e := lab.accepted[len(lab.accepted)-1]
		if r.Path != baseline || e.EndedUnixNS/1_000_000 <= old.ValidUntilUnixMS {
			t.Fatal("fresh baseline admission wrong", r)
		}
		after = lab.targetPlan(t, lab.build(t))
		if i < 2 && after.TransferTrial != nil {
			t.Fatal("new trial issued without three fresh samples")
		}
	}
	trial := after.TransferTrial
	if trial == nil || trial.IdentitySHA256 == old.CohortIdentitySHA256 || trial.MaxNewConnections != 3 || trial.MaxConcurrentConnections != 1 {
		t.Fatal("fresh finite trial missing", trial)
	}
	proof["new_trial"] = trial
	save("fresh_trial_issued")
	for i := 0; i < 3; i++ {
		r := lab.download(t, "download.example", fmt.Sprintf("fresh-trial-%d", i), true)
		e := lab.accepted[len(lab.accepted)-1]
		if r.Path != routePlanPathTag(trial.Candidate) || e.TransferTrialIdentitySHA256 != trial.IdentitySHA256 {
			t.Fatal("fresh candidate admission wrong", r)
		}
		after = lab.targetPlan(t, lab.build(t))
		if i < 2 && after.Plan.ReasonCode == routing.RoutePlanReasonTargetTransfer {
			t.Fatal("partial new comparison promoted")
		}
	}
	if routePlanPathTag(after.Plan.Primary) != fast {
		t.Fatal("fresh real comparison failed to retain or adopt the better path", after)
	}
	// A winning baseline may retain the original descriptor until its expiry.
	// Its three native reservations are already spent: retaining this exact
	// descriptor must not issue another allowance or send a fourth trial flow.
	if v := after.TransferTrial; v != nil && (baseline != fast || v.IdentitySHA256 != trial.IdentitySHA256 || v.MaxNewConnections != 3) {
		t.Fatal("completed comparison replaced its finite trial allowance", after)
	}
	if baseline != fast && (after.Plan.ReasonCode != routing.RoutePlanReasonTargetTransfer || after.TransferPathGuard == nil || after.TransferPathGuard.CohortIdentitySHA256 != trial.IdentitySHA256) {
		t.Fatal("fresh improvement is not bound to the new cohort", after)
	}
	page, err := lab.svc.ListRuntimeTargetEvidencePage(context.Background(), appservice.RuntimeTargetPageRequest{First: &appservice.RuntimeTargetPageFirst{ProfileID: lab.profile, Target: &after.Binding.TargetIdentity, PageSize: 1, NetworkContext: lab.network}}, time.Now())
	if err != nil || len(page.Items) != 1 || page.Items[0].Transfer == nil || page.Items[0].Transfer.State != "comparison_ready" || page.Items[0].Transfer.Trial == nil || page.Items[0].Transfer.Trial.IdentitySHA256 != trial.IdentitySHA256 {
		t.Fatal("actual new comparison read missing", page, err)
	}
	proof["fresh_transfer_read"] = page.Items[0].Transfer

	for i := 0; i < 3; i++ {
		lab.build(t)
		r := lab.download(t, "download.example", fmt.Sprintf("fresh-adopted-%d", i), true)
		if r.Path != fast || lab.accepted[len(lab.accepted)-1].TransferTrialIdentitySHA256 != "" {
			t.Fatal("fresh preferred path not adopted", r)
		}
		// A completed download can cross another target's snapshot expiry.
		// Refresh before the independent request in this controlled lab;
		// do not grant learning authority to an unowned passthrough event.
		lab.build(t)
		other := lab.download(t, "proxy-only.example", fmt.Sprintf("other-fresh-%d", i), false)
		if other.Path != "AUTO" {
			t.Fatal("unrelated proxy target changed", other)
		}
		lab.build(t)
	}
	lab.mu.Lock()
	receipts := append([]measuredTransferReceipt(nil), lab.receipts...)
	lab.mu.Unlock()
	if len(receipts) != 24 || len(lab.clients) != len(receipts) {
		t.Fatalf("unexpected resource count %d/%d", len(receipts), len(lab.clients))
	}
	byID := map[string]measuredTransferReceipt{}
	for _, r := range receipts {
		if _, ok := byID[r.ID]; ok {
			t.Fatal("duplicate business request", r.ID)
		}
		byID[r.ID] = r
	}
	for _, r := range lab.clients {
		server, ok := byID[r.ID]
		if !ok || server.SHA256 != r.SHA256 || server.Bytes != r.Bytes || server.Path != r.Path {
			t.Fatal("resource mismatch", r, server)
		}
	}
	proof["client_receipts"] = lab.clients
	proof["server_receipts"] = receipts
	proof["new_preference"] = after.Plan.Primary
	save("passed")
}
