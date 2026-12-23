package controlv1

import (
	"context"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	contractv1 "github.com/seanbao/netpilot/internal/contract/gen/netpilot/v1"
	"github.com/seanbao/netpilot/internal/dnsevidence"
	"github.com/seanbao/netpilot/internal/model"
	"google.golang.org/protobuf/proto"
)

func TestExecutorDNSBinaryReportReadPreservesSourceAndLossWithoutLearning(t *testing.T) {
	service, profileID, base, executor := runtimeHostExecutorForTest(t)
	base = base.Add(-time.Second)
	now := base.Add(20 * time.Millisecond)
	executor.Now = func() time.Time { return now }
	provenance := runtimeEvidenceProvenanceForTest(t, service, profileID, contractv1.RuntimeEvidenceProducerKind_RUNTIME_EVIDENCE_PRODUCER_KIND_CONNECTION_MONITOR)
	config, err := service.RuntimeConfig(context.Background(), model.ListRuntimeConfigRequest{ProfileID: profileID})
	if err != nil {
		t.Fatal(err)
	}
	network, dns, _ := dnsevidence.ContextIDs(7, 3, 3)
	source := &contractv1.RuntimeDNSCaptureSource{CaptureId: strings.Repeat("c", 32), OwnerEpoch: fmt.Sprintf("%s:%d", provenance.Producer.OpaqueId, provenance.Producer.Generation), ArtifactSha256: "sha256:" + provenance.TunnelArtifact.ConfigSha256, AndroidNetworkGeneration: 7, NetworkGeneration: 3, DnsEpoch: 3, NetworkContextId: network, DnsContextId: dns}
	event := &contractv1.RuntimeDNSEvent{Source: source, SchemaVersion: 1, OperationId: "dns:1", Stage: "completed", Phase: "dns_exchange", Host: "dns.example", QueryType: 1, QueryClass: 1, ResponseCode: 3, Outcome: "failed", FailureKind: "nxdomain", StartedUnixNs: base.UnixNano(), EndedUnixNs: base.Add(time.Millisecond).UnixNano(), ObservedUnixNs: base.Add(time.Millisecond).UnixNano(), ElapsedNs: 1_000_000}
	foreign := proto.Clone(event).(*contractv1.RuntimeDNSEvent)
	foreign.OperationId = "dns:2"
	foreign.Source.OwnerEpoch = "rm1:" + strings.Repeat("d", 32) + ":1"
	epoch := strings.Repeat("e", 32)
	req := &contractv1.ReportRuntimeDNSEvidenceRequest{ReportScope: &contractv1.RuntimeDNSReportScope{ProfileId: profileID, ConfigurationRevision: config.ConfigurationRevision, CurrentCaptureSource: source}, Provenance: provenance, EvidenceBatchId: "dns-batch:1", BufferSnapshot: &contractv1.RuntimeDNSBufferSnapshot{BufferEpoch: epoch, BatchToken: epoch + ":1:2", FirstSequence: 1, LastSequence: 2, Offered: 6, DroppedCapacity: 4, BufferLastSequence: 2, Retained: 2, Capacity: 512, MaxBatchBytes: 256 * 1024, PendingBatch: true, EvidenceKind: "native_dns_and_pre_match_facts_only"}, Entries: []*contractv1.RuntimeDNSBufferedEvent{{Sequence: 1, Event: event}, {Sequence: 2, Event: foreign}}}
	report := func(request *contractv1.ReportRuntimeDNSEvidenceRequest) *contractv1.ResponseEnvelope {
		return executeEnvelopeForTest(t, executor, coreReadEnvelopeForTest(now, "dns-report", &contractv1.ExecuteRequest{Operation: &contractv1.ExecuteRequest_ReportRuntimeDnsEvidence{ReportRuntimeDnsEvidence: request}}))
	}
	response := report(req)
	if response.GetError() != nil {
		t.Fatal(response.GetError())
	}
	got := response.GetExecute().GetReportRuntimeDnsEvidence()
	if got.GetAcceptedCount() != 1 || got.GetRejectedCount() != 1 || len(got.GetReceipts()) != 2 || got.Receipts[1].ReasonCode != "source_owner_mismatch" || !proto.Equal(got.BufferSnapshot, req.BufferSnapshot) || !proto.Equal(got.ReportScope, req.ReportScope) {
		t.Fatalf("receipt: %v", got)
	}
	again := report(req).GetExecute().GetReportRuntimeDnsEvidence()
	if again.GetDuplicateCount() != 1 || !proto.Equal(again.SourceStateVersion, got.SourceStateVersion) {
		t.Fatal("binary replay changed commit")
	}
	readRequest := coreReadEnvelopeForTest(now, "dns-read", &contractv1.ExecuteRequest{Operation: &contractv1.ExecuteRequest_ReadRuntimeDnsEvidence{ReadRuntimeDnsEvidence: &contractv1.ReadRuntimeDNSEvidenceRequest{Selector: &contractv1.ReadRuntimeDNSEvidenceRequest_FirstPage{FirstPage: &contractv1.RuntimeDNSEvidenceFirstPage{ProfileId: profileID, PageSize: 8}}}}})
	read := executeEnvelopeForTest(t, executor, readRequest)
	if read.GetError() != nil {
		t.Fatal(read.GetError())
	}
	page := read.GetExecute().GetReadRuntimeDnsEvidence()
	if len(page.GetRecords()) != 1 || !proto.Equal(page.Records[0].Event, event) || page.Records[0].Sequence != 1 || page.Records[0].BatchToken != req.BufferSnapshot.BatchToken || !page.HistoricalScopeOnly || len(page.BufferSnapshots) != 1 || page.BufferSnapshots[0].Snapshot.DroppedCapacity != 4 || page.GetConfigurationRevision() != config.ConfigurationRevision {
		t.Fatalf("page: %v", page)
	}
	if row := page.Records[0]; len(row.ContentSha256) != 71 || !strings.HasPrefix(row.ContentSha256, "sha256:") || row.EvidenceClass != "configured_resolver_result" {
		t.Fatalf("Core DNS mapper changed content hash or evidence class: %v", row)
	}
	// A legitimate reporter cannot pass a different owner/artifact as its prepared source.
	forged := proto.Clone(req).(*contractv1.ReportRuntimeDNSEvidenceRequest)
	forged.ReportScope.CurrentCaptureSource.OwnerEpoch = foreign.Source.OwnerEpoch
	if report(forged).GetError().GetCode() != contractv1.ErrorCode_ERROR_CODE_INVALID_ARGUMENT {
		t.Fatal("forged prepared capture accepted")
	}
	// Empty native status is reportable; loss is not an event and has no receipt.
	loss := proto.Clone(req).(*contractv1.ReportRuntimeDNSEvidenceRequest)
	loss.Entries = nil
	loss.BufferSnapshot.FirstSequence = 0
	loss.BufferSnapshot.LastSequence = 0
	loss.BufferSnapshot.BatchToken = ""
	loss.BufferSnapshot.PendingBatch = false
	loss.BufferSnapshot.Retained = 0
	loss.BufferSnapshot.AcknowledgedThrough = 2
	if response := report(loss); response.GetError() != nil || len(response.GetExecute().GetReportRuntimeDnsEvidence().GetReceipts()) != 0 {
		t.Fatalf("loss-only: %v", response)
	}
	t.Run("bounded_native_turn", func(t *testing.T) {
		full := proto.Clone(req).(*contractv1.ReportRuntimeDNSEvidenceRequest)
		full.EvidenceBatchId = "dns-batch:2"
		full.Entries = nil
		buf := full.BufferSnapshot
		buf.BufferEpoch = strings.Repeat("f", 32)
		buf.DroppedCapacity = 0
		for seq := uint64(1); seq <= 33; seq++ {
			e := proto.Clone(event).(*contractv1.RuntimeDNSEvent)
			e.OperationId = fmt.Sprintf("dns:%d", seq+10)
			full.Entries = append(full.Entries, &contractv1.RuntimeDNSBufferedEvent{Sequence: seq, Event: e})
			if seq < 32 {
				continue
			}
			buf.BatchToken = fmt.Sprintf("%s:1:%d", buf.BufferEpoch, seq)
			buf.Offered, buf.LastSequence, buf.BufferLastSequence, buf.Retained = seq, seq, seq, uint32(seq)
			reply := report(full)
			if seq > 32 {
				if reply.GetError().GetCode() != contractv1.ErrorCode_ERROR_CODE_INVALID_ARGUMENT || reply.GetExecute().GetReportRuntimeDnsEvidence() != nil {
					t.Fatal("oversized report partially acknowledged", reply)
				}
				continue
			}
			got := reply.GetExecute().GetReportRuntimeDnsEvidence()
			if got.GetAcceptedCount() != 32 || len(got.GetReceipts()) != 32 || !proto.Equal(got.GetBufferSnapshot(), buf) {
				t.Fatal("lost native receipts", reply.GetError())
			}
			for i, r := range got.Receipts {
				if r.Sequence != uint64(i+1) || r.OperationId != full.Entries[i].Event.OperationId {
					t.Fatal("wrong receipt identity", i)
				}
			}
			if again := report(full).GetExecute().GetReportRuntimeDnsEvidence(); again.GetDuplicateCount() != 32 || !proto.Equal(again.GetSourceStateVersion(), got.SourceStateVersion) {
				t.Fatal("full chunk replay advanced the durable version")
			}
		}
	})
	// Opt-in export of the actual production Core mapper packet. The source
	// event is this test's report input, not a Native/phone DNS observation.
	if directory := os.Getenv("NETPILOT_DNS_CORE_FIXTURE_DIR"); directory != "" {
		if err := os.MkdirAll(directory, 0700); err != nil {
			t.Fatal(err)
		}
		for suffix, message := range map[string]proto.Message{"request": readRequest, "response": read} {
			bytes, err := proto.Marshal(message)
			if err != nil {
				t.Fatal(err)
			}
			if err := os.WriteFile(filepath.Join(directory, "read."+suffix+".pb"), bytes, 0600); err != nil {
				t.Fatal(err)
			}
		}
	}
}
