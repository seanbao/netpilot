package appservice

import (
	"github.com/seanbao/netpilot/internal/dnsevidence"
	"github.com/seanbao/netpilot/internal/model"
)

// One Android telemetry turn or a desktop dequeue. The transport also
// bounds encoded bytes. Native acknowledgement still covers the entire
// frozen batch, including all pieces if its payload has to be split.
const MaxRuntimeDNSEntries = 32
const MaxRuntimeDNSPageSize uint32 = 8
const runtimeDNSBufferLimit = 16
const runtimeDNSReadBufferLimit = 4

type RuntimeDNSBufferSnapshot struct {
	BufferEpoch              string `json:"buffer_epoch"`
	BatchToken               string `json:"batch_token"`
	FirstSequence            uint64 `json:"first_sequence"`
	LastSequence             uint64 `json:"last_sequence"`
	Offered                  uint64 `json:"offered"`
	DroppedCapacity          uint64 `json:"dropped_capacity"`
	DroppedContended         uint64 `json:"dropped_contended"`
	DroppedInvalid           uint64 `json:"dropped_invalid"`
	DroppedSequenceExhausted uint64 `json:"dropped_sequence_exhausted"`
	AcknowledgedThrough      uint64 `json:"acknowledged_through"`
	BufferLastSequence       uint64 `json:"buffer_last_sequence"`
	Retained                 uint32 `json:"retained"`
	Capacity                 uint32 `json:"capacity"`
	MaxBatchBytes            uint32 `json:"max_batch_bytes"`
	PendingBatch             bool   `json:"pending_batch"`
	EvidenceKind             string `json:"evidence_kind"`
}
type RuntimeDNSBufferedEvent struct {
	Sequence uint64
	Event    dnsevidence.Event
}
type RuntimeDNSReportRequest struct {
	ReportScope    dnsevidence.Scope
	BufferSnapshot RuntimeDNSBufferSnapshot
	Entries        []RuntimeDNSBufferedEvent
	NowUnixMS      int64
}
type RuntimeDNSEventReceipt struct {
	Sequence                                    uint64
	OperationID, Stage, Disposition, ReasonCode string
}
type RuntimeDNSReportResult struct {
	SourceStateVersion                                         model.StateVersion
	ConfigurationRevision                                      string
	AcceptedCount, DuplicateCount, IgnoredCount, RejectedCount uint32
	Receipts                                                   []RuntimeDNSEventReceipt
}
type RuntimeDNSRecordSource struct {
	OperationID string `json:"operation_id"`
	Stage       string `json:"stage"`
	BufferEpoch string `json:"buffer_epoch"`
	BatchToken  string `json:"batch_token"`
	Sequence    uint64 `json:"sequence"`
}
type RuntimeDNSRetainedRecord struct {
	Record dnsevidence.Record
	Source RuntimeDNSRecordSource
}
type RuntimeDNSRetainedBufferSnapshot struct {
	ReportScope      dnsevidence.Scope        `json:"report_scope"`
	Snapshot         RuntimeDNSBufferSnapshot `json:"snapshot"`
	RetainedAtUnixMS int64                    `json:"retained_at_unix_ms"`
}
type RuntimeDNSPageFirst struct {
	ProfileID           string
	PageSize            uint32
	MinimumStateVersion *model.StateVersion
}
type RuntimeDNSPageRequest struct {
	First     *RuntimeDNSPageFirst
	PageToken string
}
type RuntimeDNSEvidencePage struct {
	ProfileID                    string
	SourceStateVersion           model.StateVersion
	ConfigurationRevision        string
	Records                      []RuntimeDNSRetainedRecord
	BufferSnapshots              []RuntimeDNSRetainedBufferSnapshot
	BufferSnapshotsPartial       bool
	SnapshotID                   string
	SnapshotUnixMS               int64
	Offset, TotalRetainedRecords uint32
	NextPageToken                string
	Complete                     bool
	RetentionSaturated           bool
}
