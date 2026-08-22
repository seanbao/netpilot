package mihomo

import (
	"context"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/seanbao/netpilot/internal/appservice"
	contractv1 "github.com/seanbao/netpilot/internal/contract/gen/netpilot/v1"
	"github.com/seanbao/netpilot/internal/controlv1"
	"github.com/seanbao/netpilot/internal/routing"
	"google.golang.org/protobuf/proto"
)

// Real Core read after the existing actual importer/catalog/report/default
// issuance pipeline. Its counters remain controlled inputs, not download proof.
func testTargetTransferReadPipeline(t *testing.T, svc *appservice.Service, profile string, target routing.TargetIdentity, now time.Time) {
	t.Helper()
	executor := controlv1.NewExecutor(svc)
	executor.Now = func() time.Time { return now }
	selector := &contractv1.ReadRuntimeTargetEvidenceRequest{Selector: &contractv1.ReadRuntimeTargetEvidenceRequest_FirstPage{FirstPage: &contractv1.RuntimeTargetEvidenceFirstPage{
		ProfileId: profile, PageSize: 1, Target: &contractv1.RuntimeTargetIdentity{Kind: string(target.Kind), Value: target.Value, Port: uint32(target.Port), Protocol: string(target.Protocol), Family: string(target.Family)}}}}
	var first *contractv1.ReadRuntimeTargetEvidenceResponse
	for _, label := range []string{"first", "continuation"} {
		protocol, fingerprint, id, deadline := contractv1.ProtocolVersion, contractv1.SchemaFingerprint, "transfer-read-"+label, now.Add(time.Minute).UnixMilli()
		envelope := &contractv1.RequestEnvelope{ProtocolVersion: &protocol, SchemaFingerprint: &fingerprint, RequestId: &id, DeadlineUnixMs: &deadline,
			Request: &contractv1.RequestEnvelope_Execute{Execute: &contractv1.ExecuteRequest{Operation: &contractv1.ExecuteRequest_ReadRuntimeTargetEvidence{ReadRuntimeTargetEvidence: selector}}}}
		input, err := proto.Marshal(envelope)
		if err != nil {
			t.Fatal(err)
		}
		output := executor.Execute(context.Background(), input)
		var response contractv1.ResponseEnvelope
		if err := proto.Unmarshal(output, &response); err != nil || response.GetError() != nil || len(output) > 64*1024 {
			t.Fatal("target read failed", err, response.GetError())
		}
		page := response.GetExecute().GetReadRuntimeTargetEvidence()
		if len(page.Items) != 1 || !page.TargetFound || !proto.Equal(page.SelectedTarget, envelope.GetExecute().GetReadRuntimeTargetEvidence().GetFirstPage().GetTarget()) && first == nil {
			t.Fatal("target read scope lost")
		}
		if first == nil {
			first = page
			v := page.Items[0].Transfer
			if v == nil || page.Items[0].Detail != nil || v.State != "collecting" || v.Trial == nil || v.Trial.MaxNewConnections != 3 || len(v.Paths) != 1 || v.Paths[0].SampleCount != 3 || v.Paths[0].TrialSampleCount != 0 || !v.Paths[0].ConsistentIdentity || page.Complete {
				t.Fatalf("transfer read failed: %+v", v)
			}
			selector = &contractv1.ReadRuntimeTargetEvidenceRequest{Selector: &contractv1.ReadRuntimeTargetEvidenceRequest_PageToken{PageToken: page.NextPageToken}}
		} else if page.SnapshotId != first.SnapshotId || !proto.Equal(page.SourceStateVersion, first.SourceStateVersion) || page.Offset != 1 || page.Items[0].Detail == nil || page.Items[0].Transfer != nil {
			t.Fatal("frozen continuation lost typed row or identity")
		}
		if dir := os.Getenv("NETPILOT_TARGET_TRANSFER_FIXTURE_DIR"); dir != "" {
			if err := os.MkdirAll(dir, 0755); err != nil {
				t.Fatal(err)
			}
			for suffix, data := range map[string][]byte{"request": input, "response": output} {
				if err := os.WriteFile(filepath.Join(dir, label+"."+suffix+".pb"), data, 0644); err != nil {
					t.Fatal(err)
				}
			}
		}
	}
}
