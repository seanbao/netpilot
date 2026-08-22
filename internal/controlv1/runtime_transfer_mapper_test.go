package controlv1

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	contractv1 "github.com/seanbao/netpilot/internal/contract/gen/netpilot/v1"
	"google.golang.org/protobuf/proto"
)

func TestExecutorTransferObservationBinaryRoundTripAndInvalidIsolation(t *testing.T) {
	service, profileID, base, executor := runtimeHostExecutorForTest(t)
	const started = int64(1_700_000_000_123_456_789)
	value := &contractv1.RuntimeObservation{Id: "binary-transfer", ProfileId: profileID, State: "active", Network: "tcp", Host: "download.example",
		CreatedUnixSeconds: started / 1_000_000_000, ObservedUnixSeconds: started/1_000_000_000 + 2, DownloadBytes: 1000,
		Transfer: &contractv1.RuntimeTransferObservation{NativeOwnerEpoch: "rm1:" + strings.Repeat("a", 32) + ":9007199254740993",
			AttemptId: strings.Repeat("b", 32) + ":18446744073709551615", Windows: []*contractv1.RuntimeTransferWindow{{
				Sequence: 1, StartedUnixNs: started, ObservedUnixNs: started + 1_000_000_000, ElapsedNs: 1_000_000_000, DownloadEndBytes: 1000,
			}}}}
	bad := proto.Clone(value).(*contractv1.RuntimeObservation)
	bad.Id = "invalid-transfer"
	bad.Transfer.Windows[0].Sequence = -1
	request := &contractv1.ReportRuntimeObservationsRequest{ProfileId: profileID, EvidenceBatchId: "transfer-binary-report",
		Provenance:   runtimeEvidenceProvenanceForTest(t, service, profileID, contractv1.RuntimeEvidenceProducerKind_RUNTIME_EVIDENCE_PRODUCER_KIND_CONNECTION_MONITOR),
		Observations: []*contractv1.RuntimeObservation{value, bad}}
	encoded, err := proto.Marshal(request)
	if err != nil {
		t.Fatal(err)
	}
	var decoded contractv1.ReportRuntimeObservationsRequest
	if err := proto.Unmarshal(encoded, &decoded); err != nil {
		t.Fatal(err)
	}
	envelope := coreReadEnvelopeForTest(base, "binary-transfer-report", &contractv1.ExecuteRequest{
		Operation: &contractv1.ExecuteRequest_ReportRuntimeObservations{ReportRuntimeObservations: &decoded}})
	responseEnvelope := executeEnvelopeForTest(t, executor, envelope)
	response := responseEnvelope.GetExecute().GetReportRuntimeObservations()
	if response.GetAcceptedCount() != 1 || response.GetIgnoredCount() != 1 || len(response.GetRuntimeConfig().GetObservations()) != 1 {
		t.Fatalf("report failed: %+v", response)
	}
	row := response.GetRuntimeConfig().GetObservations()[0]
	if !proto.Equal(row.GetTransfer(), value.GetTransfer()) {
		t.Fatal("Core wire response lost exact transfer values")
	}
	if directory := os.Getenv("NETPILOT_TRANSFER_FIXTURE_DIR"); directory != "" {
		if err := os.MkdirAll(directory, 0755); err != nil {
			t.Fatal(err)
		}
		for suffix, message := range map[string]proto.Message{"request": envelope, "response": responseEnvelope} {
			data, err := proto.Marshal(message)
			if err != nil {
				t.Fatal(err)
			}
			if err := os.WriteFile(filepath.Join(directory, "report."+suffix+".pb"), data, 0644); err != nil {
				t.Fatal(err)
			}
		}
	}
	encoded, err = proto.Marshal(row)
	if err != nil {
		t.Fatal(err)
	}
	var wire contractv1.RuntimeObservation
	if err := proto.Unmarshal(encoded, &wire); err != nil || !proto.Equal(wire.GetTransfer(), value.GetTransfer()) {
		t.Fatal("read-back binary changed exact nanos or counters", err)
	}
	row.Transfer.Windows[0].DownloadEndBytes = 99999
	replayed := executeEnvelopeForTest(t, executor, envelope).GetExecute().GetReportRuntimeObservations()
	if replayed.GetDuplicateCount() != 1 || replayed.GetIgnoredCount() != 1 || !proto.Equal(replayed.GetRuntimeConfig().GetObservations()[0].GetTransfer(), value.GetTransfer()) {
		t.Fatal("response mutation or exact retry changed Core transfer history")
	}
}
