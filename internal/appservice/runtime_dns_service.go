package appservice

import (
	"context"
	"errors"
	"reflect"
	"sort"

	"github.com/seanbao/netpilot/internal/dnsevidence"
)

var ErrRuntimeDNSRequest = errors.New("invalid DNS evidence request")

func (s *Service) ReportRuntimeDNSEvidence(ctx context.Context, req RuntimeDNSReportRequest) (RuntimeDNSReportResult, error) {
	if err := ctx.Err(); err != nil {
		return RuntimeDNSReportResult{}, err
	}
	if !validRuntimeDNSScope(req.ReportScope) || !validRuntimeDNSBuffer(req.BufferSnapshot) || len(req.Entries) > MaxRuntimeDNSEntries || req.NowUnixMS <= 0 || (len(req.Entries) == 0) != (req.BufferSnapshot.FirstSequence == 0) {
		return RuntimeDNSReportResult{}, ErrRuntimeDNSRequest
	}
	events := make([]dnsevidence.Event, len(req.Entries))
	seen := map[uint64]bool{}
	for i, entry := range req.Entries {
		if entry.Sequence < req.BufferSnapshot.FirstSequence || entry.Sequence > req.BufferSnapshot.LastSequence || seen[entry.Sequence] || i > 0 && entry.Sequence != req.Entries[i-1].Sequence+1 {
			return RuntimeDNSReportResult{}, ErrRuntimeDNSRequest
		}
		seen[entry.Sequence] = true
		events[i] = entry.Event
	}
	store := s.stateStore()
	store.mu.Lock()
	defer store.mu.Unlock()
	if req.NowUnixMS < store.runtimeDNSClockUnixMS {
		return RuntimeDNSReportResult{}, dnsevidence.ErrClock
	}
	config, err := runtimeTargetConfigLocked(store, req.ReportScope.ProfileID, req.NowUnixMS)
	if err != nil {
		return RuntimeDNSReportResult{}, err
	}
	value := cloneRuntimeDNSEvidence(runtimeDNSCommittedState(store))
	if value == nil {
		value = &runtimeDNSEvidenceState{}
	}
	for _, buffer := range value.Buffers {
		if buffer.RetainedAtUnixMS > req.NowUnixMS {
			return RuntimeDNSReportResult{}, dnsevidence.ErrClock
		}
	}
	applied, err := dnsevidence.Apply(value.Snapshot, req.ReportScope, events, req.NowUnixMS)
	if err != nil {
		return RuntimeDNSReportResult{}, err
	}
	store.runtimeDNSClockUnixMS = req.NowUnixMS
	sourceByID := map[string]RuntimeDNSRecordSource{}
	for _, source := range value.Sources {
		sourceByID[source.OperationID+":"+source.Stage] = source
	}
	result := RuntimeDNSReportResult{SourceStateVersion: config.StateVersion, ConfigurationRevision: config.ConfigurationRevision, AcceptedCount: applied.Accepted, DuplicateCount: applied.Duplicate, IgnoredCount: applied.Ignored, RejectedCount: applied.Rejected, Receipts: make([]RuntimeDNSEventReceipt, 0, len(req.Entries))}
	for i, receipt := range applied.Receipts {
		result.Receipts = append(result.Receipts, RuntimeDNSEventReceipt{Sequence: req.Entries[i].Sequence, OperationID: receipt.OperationID, Stage: receipt.Stage, Disposition: receipt.Disposition, ReasonCode: receipt.Reason})
		if receipt.Disposition == "accepted" {
			sourceByID[receipt.OperationID+":"+receipt.Stage] = RuntimeDNSRecordSource{OperationID: receipt.OperationID, Stage: receipt.Stage, BufferEpoch: req.BufferSnapshot.BufferEpoch, BatchToken: req.BufferSnapshot.BatchToken, Sequence: req.Entries[i].Sequence}
		}
	}
	value.Snapshot = applied.Snapshot
	value.Sources = nil
	for _, record := range value.Snapshot.Records {
		value.Sources = append(value.Sources, sourceByID[record.Event.OperationID+":"+record.Event.Stage])
	}
	// Preserve an exact cumulative buffer snapshot, never sum overlapping reports
	// or reinterpret dropped telemetry as a DNS failure. Older deliveries can be
	// acknowledged without replacing a newer snapshot of the same native buffer.
	updated := RuntimeDNSRetainedBufferSnapshot{ReportScope: req.ReportScope, Snapshot: req.BufferSnapshot, RetainedAtUnixMS: req.NowUnixMS}
	changed := applied.Changed
	index := -1
	for i, buffer := range value.Buffers {
		if buffer.Snapshot.BufferEpoch == req.BufferSnapshot.BufferEpoch {
			index = i
			break
		}
	}
	if index < 0 {
		value.Buffers = append(value.Buffers, updated)
		changed = true
	} else if !reflect.DeepEqual(value.Buffers[index].Snapshot, req.BufferSnapshot) && runtimeDNSBufferNotOlder(req.BufferSnapshot, value.Buffers[index].Snapshot) {
		value.Buffers[index] = updated
		changed = true
	}
	sort.SliceStable(value.Buffers, func(i, j int) bool { return value.Buffers[i].RetainedAtUnixMS > value.Buffers[j].RetainedAtUnixMS })
	if len(value.Buffers) > runtimeDNSBufferLimit {
		value.Buffers = value.Buffers[:runtimeDNSBufferLimit]
	}
	if changed {
		if err := store.mutateAndSaveLocked(func() { store.state.RuntimeDNSEvidence = value }); err != nil {
			return RuntimeDNSReportResult{}, err
		}
		result.SourceStateVersion = store.versionLocked()
	}
	return result, nil
}
