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
	"github.com/seanbao/netpilot/internal/controlv1"
	"github.com/seanbao/netpilot/internal/model"
	"github.com/seanbao/netpilot/internal/routing"
	"google.golang.org/protobuf/proto"
)

// Independent processes and network namespaces in both directions. This
// mechanism experiment is not the twenty-sample E4e contract or Android TUN.
func TestDefaultTransferNativeRepeatedRateReview(t *testing.T) {
	if direction := os.Getenv("NETPILOT_TRANSFER_CONTINUATION_CHILD"); direction != "" {
		runMeasuredTransferLab(t, direction)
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

func (lab *measuredTransferLab) continuationRead(t *testing.T, direction, label string) *contractv1.RuntimeTargetTransferEvidence {
	t.Helper()
	version, fingerprint, id, deadline := contractv1.ProtocolVersion, contractv1.SchemaFingerprint, "recurring-transfer-"+label, time.Now().Add(time.Minute).UnixMilli()
	operation := &contractv1.ExecuteRequest{Operation: &contractv1.ExecuteRequest_ReadRuntimeTargetEvidence{ReadRuntimeTargetEvidence: &contractv1.ReadRuntimeTargetEvidenceRequest{
		Selector: &contractv1.ReadRuntimeTargetEvidenceRequest_FirstPage{FirstPage: &contractv1.RuntimeTargetEvidenceFirstPage{ProfileId: lab.profile, PageSize: 1,
			Target: &contractv1.RuntimeTargetIdentity{Kind: "domain", Value: "download.example", Port: 443, Protocol: "tcp", Family: "any"}}}}}}
	input, err := proto.Marshal(&contractv1.RequestEnvelope{ProtocolVersion: &version, SchemaFingerprint: &fingerprint, RequestId: &id, DeadlineUnixMs: &deadline, Request: &contractv1.RequestEnvelope_Execute{Execute: operation}})
	if err != nil {
		t.Fatal(err)
	}
	output := controlv1.NewExecutor(lab.svc).Execute(context.Background(), input)
	var response contractv1.ResponseEnvelope
	if err := proto.Unmarshal(output, &response); err != nil || response.GetError() != nil {
		t.Fatal("recurring read", err, response.GetError())
	}
	page := response.GetExecute().GetReadRuntimeTargetEvidence()
	if len(page.GetItems()) != 1 || page.Items[0].Transfer == nil {
		t.Fatal("missing transfer read", page)
	}
	if dir := os.Getenv("NETPILOT_TRANSFER_CONTINUATION_LAB_DIR"); dir != "" {
		dir = filepath.Join(dir, direction)
		if err := os.MkdirAll(dir, 0755); err != nil {
			t.Fatal(err)
		}
		for suffix, data := range map[string][]byte{"request": input, "response": output} {
			if err := os.WriteFile(filepath.Join(dir, label+"."+suffix+".pb"), data, 0644); err != nil {
				t.Fatal(err)
			}
		}
		data, err := json.MarshalIndent(map[string]any{"accepted": lab.accepted, "reports": lab.transferReports, "read": page.Items[0].Transfer}, "", "  ")
		if err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(filepath.Join(dir, label+".evidence.json"), data, 0644); err != nil {
			t.Fatal(err)
		}
	}
	return page.Items[0].Transfer
}

func (lab *measuredTransferLab) checkRepeatedTransferReview(t *testing.T, direction, original, fast string, finishHeld func()) {
	t.Helper()
	before := lab.continuationRead(t, direction, "initial")
	initialPlan := lab.targetPlan(t, lab.build(t))
	guard := initialPlan.TransferPathGuard
	if before.Trial == nil || guard == nil || before.State != "comparison_ready" {
		t.Fatal("initial comparative evidence missing")
	}
	config, err := lab.svc.RuntimeConfig(context.Background(), model.ListRuntimeConfigRequest{ProfileID: lab.profile})
	if err != nil || config.RoutingPolicy.Mode != model.RoutingPolicyModeBuiltIn {
		t.Fatal("default identity missing", err)
	}
	policy := config.RoutingPolicy
	readings := map[string]*contractv1.RuntimeTargetTransferEvidence{"initial": before}
	checkRead := func(label string) *contractv1.RuntimeTargetTransferEvidence {
		v := lab.continuationRead(t, direction, label)
		if !proto.Equal(v.Trial, before.Trial) || !reflect.DeepEqual(v.Paths, before.Paths) || v.ValidUntilUnixMs != before.ValidUntilUnixMs || v.CreatedAtUnixMs != before.CreatedAtUnixMs || time.Now().UnixMilli() >= before.ValidUntilUnixMs {
			t.Fatal("review renewed trial/lifetime, replaced initial facts or crossed TTL", label)
		}
		readings[label] = v
		return v
	}
	checkNew := func(id, path string) {
		r := lab.download(t, "download.example", id, true)
		if r.Path != path || lab.accepted[len(lab.accepted)-1].TransferTrialIdentitySHA256 != "" {
			t.Fatal("ordinary connection did not adopt expected path", r)
		}
	}
	checkOther := func(id string) {
		if r := lab.download(t, "proxy-only.example", id, false); r.Path != "AUTO" {
			t.Fatal("unrelated proxy-only flow changed", r)
		}
	}
	checkNew("first-adopted", fast)
	lab.build(t)
	checkOther("other-before-review")
	lab.reviewPhase.Store(1)
	for n := 1; n <= 3; n++ {
		checkNew(fmt.Sprintf("first-reversal-%d", n), fast)
		p := lab.targetPlan(t, lab.build(t))
		want := fast
		if n == 3 {
			want = original
		}
		if routePlanPathTag(p.Plan.Primary) != want || p.TransferTrial != nil || !reflect.DeepEqual(p.TransferPathGuard, guard) {
			t.Fatal("first reversal plan", n, p)
		}
		checkRead(fmt.Sprintf("first-review-%d", n))
	}
	checkNew("reverse-adopted", original)
	lab.build(t)
	seed := checkRead("seeded")
	if seed.ReviewContinuation == nil || seed.ReviewContinuation.Generation != 1 || seed.ReviewContinuation.Phase != "comparison_ready" {
		t.Fatal("first continuation missing", seed)
	}
	checkOther("other-after-first")
	lab.reviewPhase.Store(2)
	for n := 1; n <= 3; n++ {
		checkNew(fmt.Sprintf("second-reversal-%d", n), original)
		p := lab.targetPlan(t, lab.build(t))
		want := original
		if n == 3 {
			want = fast
		}
		if routePlanPathTag(p.Plan.Primary) != want || p.Plan.ReasonCode != routing.RoutePlanReasonTargetTransfer || p.TransferTrial != nil || !reflect.DeepEqual(p.TransferPathGuard, guard) {
			t.Fatal("second reversal plan", n, p)
		}
		v := checkRead(fmt.Sprintf("second-review-%d", n))
		c := v.ReviewContinuation
		generation := uint32(1)
		if n == 3 {
			generation = 2
		}
		if c == nil || c.Generation != generation || c.Phase != "comparison_ready" || len(c.Latest) != 2 {
			t.Fatal("second review evidence", v)
		}
		if n == 3 && (c.CurrentComparisonIdentitySha256 == seed.ReviewContinuation.CurrentComparisonIdentitySha256 || c.LastWithdrawalIdentitySha256 != seed.ReviewContinuation.CurrentComparisonIdentitySha256) {
			t.Fatal("comparison identity was not superseded")
		}
	}
	checkNew("second-reverse-adopted", fast)
	lab.build(t)
	checkRead("adopted")
	checkOther("other-after-second")
	finishHeld()
	lab.build(t)
	final := checkRead("held-complete")
	if final.ReviewContinuation.Generation != 2 {
		t.Fatal("old held stream advanced review")
	}
	current, err := lab.svc.RuntimeConfig(context.Background(), model.ListRuntimeConfigRequest{ProfileID: lab.profile})
	if err != nil || !reflect.DeepEqual(policy, current.RoutingPolicy) {
		t.Fatal("experiment changed preset", err)
	}
	lab.mu.Lock()
	receipts := append([]measuredTransferReceipt(nil), lab.receipts...)
	lab.mu.Unlock()
	if len(receipts) != 19 || len(lab.clients) != 19 {
		t.Fatal("missing full completions", len(receipts), len(lab.clients))
	}
	seen := map[string]bool{}
	for _, r := range receipts {
		if seen[r.ID] {
			t.Fatal("duplicate resource", r.ID)
		}
		seen[r.ID] = true
	}
	if dir := os.Getenv("NETPILOT_TRANSFER_CONTINUATION_LAB_DIR"); dir != "" {
		data, err := json.MarshalIndent(map[string]any{"direction": direction, "policy": policy, "guard": guard, "readings": readings, "client_receipts": lab.clients, "server_receipts": receipts,
			"scope": "actual Linux namespace native TLS complete resources; three successive path choices within original cohort TTL; not Android TUN or full E4e"}, "", "  ")
		if err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(filepath.Join(dir, direction+".json"), data, 0644); err != nil {
			t.Fatal(err)
		}
	}
}
