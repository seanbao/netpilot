package controlv1

import (
	"context"
	"errors"
	"fmt"
	"math"
	"time"

	"github.com/seanbao/netpilot/internal/appservice"
	contractv1 "github.com/seanbao/netpilot/internal/contract/gen/netpilot/v1"
	"github.com/seanbao/netpilot/internal/dnsevidence"
	"github.com/seanbao/netpilot/internal/model"
	"google.golang.org/protobuf/proto"
)

func (e *Executor) executeReportRuntimeDNSEvidence(ctx context.Context, request *contractv1.ReportRuntimeDNSEvidenceRequest, now time.Time) (*contractv1.ExecuteResponse, error) {
	const prefix = "report_runtime_dns_evidence"
	scope := modelRuntimeDNSScope(request.GetReportScope())
	profileID, batchID, _, _, err := runtimeEvidenceRequestMetadata(scope.ProfileID, request.GetEvidenceBatchId(), 0, 0, prefix)
	if err != nil {
		return nil, err
	}
	provenance, err := modelRuntimeEvidenceProvenance(request.GetProvenance(), profileID, prefix+".provenance", model.RuntimeEvidenceProducerConnectionMonitor)
	if err != nil {
		return nil, err
	}
	if !dnsevidence.ValidCapture(scope.Capture) || scope.Capture.OwnerEpoch != fmt.Sprintf("%s:%d", provenance.Producer.OpaqueID, provenance.Producer.Generation) || scope.Capture.ArtifactSHA256 != "sha256:"+provenance.TunnelArtifact.ConfigSHA256 {
		return nil, invalidRuntimeHostArgument("DNS report capture does not match the prepared reporter", prefix+".report_scope.current_capture_source")
	}
	if len(request.GetEntries()) > appservice.MaxRuntimeDNSEntries {
		return nil, invalidRuntimeHostArgument("DNS entries exceed the bounded envelope", prefix+".entries")
	}
	entries := make([]appservice.RuntimeDNSBufferedEvent, len(request.GetEntries()))
	for i, entry := range request.GetEntries() {
		event := entry.GetEvent()
		if event == nil || event.GetQueryType() > math.MaxUint16 || event.GetQueryClass() > math.MaxUint16 || event.GetDestinationPort() > math.MaxUint16 {
			return nil, invalidRuntimeHostArgument("DNS event port/type/class out of bounds", fmt.Sprintf("%s.entries[%d]", prefix, i))
		}
		entries[i] = appservice.RuntimeDNSBufferedEvent{Sequence: entry.GetSequence(), Event: modelRuntimeDNSEvent(event)}
	}
	result, err := e.Service.ReportRuntimeDNSEvidence(ctx, appservice.RuntimeDNSReportRequest{ReportScope: scope, BufferSnapshot: modelRuntimeDNSBuffer(request.GetBufferSnapshot()), Entries: entries, NowUnixMS: now.UnixMilli()})
	if err != nil {
		return nil, runtimeDNSExecutionError(err, prefix)
	}
	if uint64(result.AcceptedCount)+uint64(result.DuplicateCount)+uint64(result.IgnoredCount)+uint64(result.RejectedCount) != uint64(len(entries)) || len(result.Receipts) != len(entries) {
		return nil, errors.New("DNS Core receipts omitted entries")
	}
	version, err := stateVersionMessage(result.SourceStateVersion)
	if err != nil {
		return nil, err
	}
	response := &contractv1.ReportRuntimeDNSEvidenceResponse{ReportScope: runtimeDNSScopeMessage(scope), EvidenceBatchId: batchID, SourceStateVersion: version, ConfigurationRevision: result.ConfigurationRevision, AcceptedCount: result.AcceptedCount, DuplicateCount: result.DuplicateCount, IgnoredCount: result.IgnoredCount, RejectedCount: result.RejectedCount, BufferSnapshot: runtimeDNSBufferMessage(modelRuntimeDNSBuffer(request.GetBufferSnapshot()))}
	response.Provenance, err = runtimeEvidenceProvenanceMessage(provenance)
	if err != nil {
		return nil, err
	}
	for i, receipt := range result.Receipts {
		if receipt.Sequence != entries[i].Sequence || receipt.OperationID != entries[i].Event.OperationID || receipt.Stage != entries[i].Event.Stage {
			return nil, errors.New("DNS receipt changed producer identity")
		}
		response.Receipts = append(response.Receipts, &contractv1.RuntimeDNSEventReceipt{Sequence: receipt.Sequence, OperationId: receipt.OperationID, Stage: receipt.Stage, Disposition: receipt.Disposition, ReasonCode: receipt.ReasonCode})
	}
	return &contractv1.ExecuteResponse{Result: &contractv1.ExecuteResponse_ReportRuntimeDnsEvidence{ReportRuntimeDnsEvidence: response}}, nil
}
func (e *Executor) executeReadRuntimeDNSEvidence(ctx context.Context, request *contractv1.ReadRuntimeDNSEvidenceRequest, now time.Time) (*contractv1.ExecuteResponse, error) {
	const prefix = "read_runtime_dns_evidence"
	req := appservice.RuntimeDNSPageRequest{}
	switch selector := request.GetSelector().(type) {
	case *contractv1.ReadRuntimeDNSEvidenceRequest_FirstPage:
		if selector.FirstPage == nil {
			return nil, invalidRuntimeHostArgument("DNS first page missing", prefix+".first_page")
		}
		first := selector.FirstPage
		req.First = &appservice.RuntimeDNSPageFirst{ProfileID: first.GetProfileId(), PageSize: first.GetPageSize()}
		if first.GetMinimumStateVersion() != nil {
			version, err := modelStateVersion(first.GetMinimumStateVersion())
			if err != nil {
				return nil, err
			}
			req.First.MinimumStateVersion = &version
		}
	case *contractv1.ReadRuntimeDNSEvidenceRequest_PageToken:
		req.PageToken = selector.PageToken
	default:
		return nil, invalidRuntimeHostArgument("DNS page selector missing", prefix+".selector")
	}
	page, err := e.Service.ListRuntimeDNSEvidencePage(ctx, req, now)
	if err != nil {
		return nil, runtimeDNSExecutionError(err, prefix)
	}
	version, err := stateVersionMessage(page.SourceStateVersion)
	if err != nil {
		return nil, err
	}
	response := &contractv1.ReadRuntimeDNSEvidenceResponse{ProfileId: page.ProfileID, SourceStateVersion: version, ConfigurationRevision: page.ConfigurationRevision, BufferSnapshotsPartial: page.BufferSnapshotsPartial, SnapshotId: page.SnapshotID, SnapshotUnixMs: page.SnapshotUnixMS, Offset: page.Offset, TotalRetainedRecords: page.TotalRetainedRecords, NextPageToken: page.NextPageToken, Complete: page.Complete, RecordLimit: dnsevidence.MaxRecords, RetentionMs: dnsevidence.RetentionMS, RetentionSaturated: page.RetentionSaturated, HistoricalScopeOnly: true}
	for _, row := range page.Records {
		record, source := row.Record, row.Source
		response.Records = append(response.Records, &contractv1.RuntimeDNSRetainedRecord{ReportScope: runtimeDNSScopeMessage(record.ReportScope), Event: runtimeDNSEventMessage(record.Event), ContentSha256: "sha256:" + record.ContentSHA256, EvidenceClass: record.EvidenceClass, RetainedAtUnixMs: record.RetainedAtUnixMS, BufferEpoch: source.BufferEpoch, BatchToken: source.BatchToken, Sequence: source.Sequence})
	}
	for _, buffer := range page.BufferSnapshots {
		response.BufferSnapshots = append(response.BufferSnapshots, &contractv1.RuntimeDNSRetainedBufferSnapshot{ReportScope: runtimeDNSScopeMessage(buffer.ReportScope), Snapshot: runtimeDNSBufferMessage(buffer.Snapshot), RetainedAtUnixMs: buffer.RetainedAtUnixMS})
	}
	if proto.Size(response) > 60*1024 {
		return nil, executionError{code: contractv1.ErrorCode_ERROR_CODE_UNAVAILABLE, message: "DNS page exceeds the response budget", retryable: true}
	}
	return &contractv1.ExecuteResponse{Result: &contractv1.ExecuteResponse_ReadRuntimeDnsEvidence{ReadRuntimeDnsEvidence: response}}, nil
}
func runtimeDNSExecutionError(err error, prefix string) error {
	switch {
	case errors.Is(err, appservice.ErrRuntimeDNSRequest), errors.Is(err, dnsevidence.ErrInvalid):
		return invalidRuntimeHostArgument("DNS evidence or selector invalid", prefix)
	case errors.Is(err, appservice.ErrRuntimeDNSPageToken):
		return executionError{code: contractv1.ErrorCode_ERROR_CODE_FAILED_PRECONDITION, message: "DNS snapshot expired; refresh the first page", field: prefix + ".page_token"}
	case errors.Is(err, appservice.ErrRuntimeDNSPageCapacity):
		return executionError{code: contractv1.ErrorCode_ERROR_CODE_UNAVAILABLE, message: "DNS pagination capacity exhausted", retryable: true}
	case errors.Is(err, appservice.ErrRuntimeDNSMinimumVersion), errors.Is(err, dnsevidence.ErrClock):
		return executionError{code: contractv1.ErrorCode_ERROR_CODE_CONFLICT, message: "DNS evidence source version or clock changed", retryable: true}
	default:
		return runtimeEvidenceExecutionError(err, prefix+".profile_id")
	}
}
