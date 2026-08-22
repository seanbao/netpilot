//go:build linux && netpilot_transfer_lab

package mihomo

import (
	"context"
	"encoding/json"
	"os"
	"path/filepath"
	"testing"
	"time"

	contractv1 "github.com/seanbao/netpilot/internal/contract/gen/netpilot/v1"
	"github.com/seanbao/netpilot/internal/controlv1"
	"github.com/seanbao/netpilot/internal/routing"
	"google.golang.org/protobuf/proto"
)

func (lab *measuredTransferLab) checkTrialProgressBudget(t *testing.T, direction, baseline, candidate string, trial routing.RouteTransferTrial, finishHeld func()) {
	t.Helper()
	// The origin releases the same already-sent request only after the new
	// native snapshot drops trial admission. Completion proves that publishing
	// the stop did not close/replay this established TLS stream.
	first := lab.download(t, "download.example", "progress-budget", true)
	if first.Path != candidate || !lab.progressStopPublished || lab.accepted[len(lab.accepted)-1].TransferTrialIdentitySHA256 != trial.IdentitySHA256 {
		t.Fatal("actual trial was not stopped while the original socket survived", first)
	}
	if time.Now().UnixMilli() >= trial.ValidUntilUnixMS {
		t.Fatal("trial expiry, not progress withdrawal, could explain the next route")
	}
	var later []measuredTransferReceipt
	for _, id := range []string{"after-progress-stop-1", "after-progress-stop-2"} {
		lab.build(t)
		r := lab.download(t, "download.example", id, true)
		if r.Path != baseline || lab.accepted[len(lab.accepted)-1].TransferTrialIdentitySHA256 != "" {
			t.Fatal("remaining allowance retried the unproductive candidate", r)
		}
		later = append(later, r)
	}
	other := lab.download(t, "proxy-only.example", "proxy-only-after-progress-stop", false)
	if other.Path != "AUTO" {
		t.Fatal("trial stop damaged unrelated proxy-only traffic", other)
	}
	finishHeld()
	lab.build(t)
	version, fingerprint, id, deadline := contractv1.ProtocolVersion, contractv1.SchemaFingerprint, "trial-progress-stop-read", time.Now().Add(time.Minute).UnixMilli()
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
		t.Fatal("actual trial stop read", err, response.GetError())
	}
	page := response.GetExecute().GetReadRuntimeTargetEvidence()
	if len(page.GetItems()) != 1 || page.Items[0].Transfer == nil || page.Items[0].Transfer.State != "trial_stopped" ||
		page.Items[0].Transfer.RequestedDestinationRelation != "" || page.Items[0].Transfer.Trial.IdentitySha256 != trial.IdentitySHA256 {
		t.Fatal("actual stopped trial mislabeled as comparison or fresh trial", page)
	}
	if dir := os.Getenv("NETPILOT_TRANSFER_LAB_DIR"); dir != "" {
		data, err := json.MarshalIndent(map[string]any{"status": "native_trial_progress_budget_passed", "direction": direction,
			"issued_trial": trial, "resumed_same_trial_connection": first, "subsequent_baseline_resources": later,
			"proxy_only_resource": other, "original_held_stream_completed": true, "trial_stop_published_before_response": true,
			"read_state": page.Items[0].Transfer.State, "scope": "Isolated native TCP/TLS/HTTP and Core; not Android TUN, battery or full E4e acceptance."}, "", "  ")
		if err != nil {
			t.Fatal(err)
		}
		for suffix, body := range map[string][]byte{"json": data, "request.pb": input, "response.pb": output} {
			if err := os.WriteFile(filepath.Join(dir, direction+"."+suffix), body, 0644); err != nil {
				t.Fatal(err)
			}
		}
	}
}
