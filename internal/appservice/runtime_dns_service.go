package appservice

import (
	"context"
	"errors"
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
	for i, entry := range req.Entries {
		if entry.Sequence < req.BufferSnapshot.FirstSequence || entry.Sequence > req.BufferSnapshot.LastSequence ||
			i > 0 && (entry.Sequence <= req.Entries[i-1].Sequence || entry.Sequence-req.Entries[i-1].Sequence != 1) {
			return RuntimeDNSReportResult{}, ErrRuntimeDNSRequest
		}
		events[i] = entry.Event
	}
	store := s.stateStore()
	// A report is historical. Only this telemetry caller may wait to share a
	// commit. Neither the resolver nor the learning worker waits for a peer.
	var reserved *dnsCommitOffer
	if len(events) > 0 {
		if head, ok := readRuntimeEnhancementAuthority(store); ok && head.committedCount > 0 &&
			!head.durabilityUncertain && head.catalogProfileID == req.ReportScope.ProfileID {
			offer := &dnsCommitOffer{ctx: ctx, req: req, events: events, done: make(chan struct{}), urgent: make(chan struct{}, 1), settled: make(chan struct{})}
			if store.dnsOffer.CompareAndSwap(nil, offer) {
				reserved = offer
				defer offer.release(store)
				if offer.await(dnsJoinWindow) {
					return offer.result, offer.err
				}
			}
		}
	}
	if reserved == nil {
		if err := store.expediteDNS(ctx); err != nil {
			return RuntimeDNSReportResult{}, err
		}
	}
	if err := store.mu.lockContext(ctx); err != nil {
		return RuntimeDNSReportResult{}, err
	}
	defer store.mu.Unlock()
	store.mu.label(writerDNS)
	result, next, err := store.prepareRuntimeDNSLocked(ctx, req, events)
	if err != nil || next == nil {
		return result, err
	}
	learningCounts.dnsSeparate.Add(1)
	evidence := beginRuntimeEnhancementAuthorityRuntimeEvidenceMutationLocked(store)
	defer endRuntimeEnhancementAuthorityRuntimeEvidenceMutationLocked(store, evidence)
	before := store.state
	store.state.RuntimeDNSEvidence = next
	if err := store.commitRuntimeEvidenceLocked(before); err != nil {
		return RuntimeDNSReportResult{}, err
	}
	result.SourceStateVersion = store.versionLocked()
	return result, nil
}

// Both standalone and grouped reports use exactly the same application,
// replay checks, clock and per-event receipts. A nil partition has no delta.
func (store *stateStore) prepareRuntimeDNSLocked(ctx context.Context, req RuntimeDNSReportRequest, events []dnsevidence.Event) (RuntimeDNSReportResult, *runtimeDNSEvidenceState, error) {
	if err := ctx.Err(); err != nil {
		return RuntimeDNSReportResult{}, nil, err
	}
	if req.NowUnixMS < store.runtimeDNSClockUnixMS {
		return RuntimeDNSReportResult{}, nil, dnsevidence.ErrClock
	}
	// This is a historical report. Its receipt needs the committed revision,
	// not an assembled copy of every live connection, metric and route.
	_, config, err := committedConfigBaseLocked(store, req.ReportScope.ProfileID)
	if err != nil {
		return RuntimeDNSReportResult{}, nil, err
	}
	var previous runtimeDNSEvidenceState
	if committed := runtimeDNSCommittedState(store); committed != nil {
		previous = *committed
	}
	bufferIndex := -1
	for i, buffer := range previous.Buffers {
		if buffer.RetainedAtUnixMS > req.NowUnixMS {
			return RuntimeDNSReportResult{}, nil, dnsevidence.ErrClock
		}
		if buffer.Snapshot.BufferEpoch == req.BufferSnapshot.BufferEpoch {
			bufferIndex = i
		}
	}
	applied, err := dnsevidence.Apply(previous.Snapshot, req.ReportScope, events, req.NowUnixMS)
	if err != nil {
		return RuntimeDNSReportResult{}, nil, err
	}
	store.runtimeDNSClockUnixMS = req.NowUnixMS
	result := RuntimeDNSReportResult{SourceStateVersion: store.versionLocked(), ConfigurationRevision: config.configurationRevision, AcceptedCount: applied.Accepted, DuplicateCount: applied.Duplicate, IgnoredCount: applied.Ignored, RejectedCount: applied.Rejected, Receipts: make([]RuntimeDNSEventReceipt, 0, len(req.Entries))}
	for i, receipt := range applied.Receipts {
		result.Receipts = append(result.Receipts, RuntimeDNSEventReceipt{Sequence: req.Entries[i].Sequence, OperationID: receipt.OperationID, Stage: receipt.Stage, Disposition: receipt.Disposition, ReasonCode: receipt.Reason})
	}
	// Preserve an exact cumulative buffer snapshot, never sum overlapping reports
	// or reinterpret dropped telemetry as a DNS failure. Older deliveries can be
	// acknowledged without replacing a newer snapshot of the same native buffer.
	bufferChanged := bufferIndex < 0 || (previous.Buffers[bufferIndex].Snapshot != req.BufferSnapshot &&
		runtimeDNSBufferNotOlder(req.BufferSnapshot, previous.Buffers[bufferIndex].Snapshot))
	if !applied.Changed && !bufferChanged {
		return result, nil, nil
	}
	if applied.Changed {
		sourceByID := make(map[string]RuntimeDNSRecordSource, len(previous.Sources)+int(applied.Accepted))
		for _, source := range previous.Sources {
			sourceByID[source.OperationID+":"+source.Stage] = source
		}
		for _, receipt := range result.Receipts {
			if receipt.Disposition == "accepted" {
				sourceByID[receipt.OperationID+":"+receipt.Stage] = RuntimeDNSRecordSource{
					OperationID: receipt.OperationID, Stage: receipt.Stage, Sequence: receipt.Sequence,
					BufferEpoch: req.BufferSnapshot.BufferEpoch, BatchToken: req.BufferSnapshot.BatchToken,
				}
			}
		}
		previous.Snapshot = applied.Snapshot
		previous.Sources = make([]RuntimeDNSRecordSource, 0, len(applied.Snapshot.Records))
		for _, record := range applied.Snapshot.Records {
			previous.Sources = append(previous.Sources, sourceByID[record.Event.OperationID+":"+record.Event.Stage])
		}
	}
	if bufferChanged {
		previous.Buffers = cloneStateSlice(previous.Buffers)
		updated := RuntimeDNSRetainedBufferSnapshot{ReportScope: req.ReportScope, Snapshot: req.BufferSnapshot, RetainedAtUnixMS: req.NowUnixMS}
		if bufferIndex < 0 {
			previous.Buffers = append(previous.Buffers, updated)
		} else {
			previous.Buffers[bufferIndex] = updated
		}
		sort.SliceStable(previous.Buffers, func(i, j int) bool {
			return previous.Buffers[i].RetainedAtUnixMS > previous.Buffers[j].RetainedAtUnixMS
		})
		if len(previous.Buffers) > runtimeDNSBufferLimit {
			previous.Buffers = previous.Buffers[:runtimeDNSBufferLimit]
		}
	}
	// Apply detached the changed records. Only this partition is replaced.
	// As for ordinary and scoped observations, use the original state as
	// the rollback image without cloning profiles or reconciling unrelated
	// grants. Keep the same synchronous SQLite boundary for every receipt.
	if err := ctx.Err(); err != nil {
		return RuntimeDNSReportResult{}, nil, err
	}
	if err := store.ensureWritableLocked(); err != nil {
		return RuntimeDNSReportResult{}, nil, err
	}
	if store.coreState == nil {
		validation := stateFile{Profiles: store.state.Profiles, RuntimeDNSEvidence: &previous}
		if err := validateRuntimeDNSEvidenceState(&validation); err != nil {
			return RuntimeDNSReportResult{}, nil, err
		}
	}
	return result, &previous, nil
}
