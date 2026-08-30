package appservice

import (
	"errors"
	"fmt"
	"regexp"
	"strconv"
	"strings"

	"github.com/seanbao/netpilot/internal/dnsevidence"
)

type runtimeDNSEvidenceState struct {
	Snapshot dnsevidence.Snapshot               `json:"snapshot"`
	Sources  []RuntimeDNSRecordSource           `json:"sources"`
	Buffers  []RuntimeDNSRetainedBufferSnapshot `json:"buffers"`
}

var runtimeDNSBufferEpoch = regexp.MustCompile(`^[0-9a-f]{32}$`)

func cloneRuntimeDNSEvidence(value *runtimeDNSEvidenceState) *runtimeDNSEvidenceState {
	if value == nil {
		return nil
	}
	clone := *value
	clone.Sources = cloneStateSlice(value.Sources)
	clone.Buffers = cloneStateSlice(value.Buffers)
	clone.Snapshot.Records = cloneStateSlice(value.Snapshot.Records)
	for i := range clone.Snapshot.Records {
		event := &clone.Snapshot.Records[i].Event
		event.Addresses = cloneStateSlice(event.Addresses)
	}
	return &clone
}
func validRuntimeDNSBuffer(value RuntimeDNSBufferSnapshot) bool {
	if !runtimeDNSBufferEpoch.MatchString(value.BufferEpoch) || value.BufferEpoch == strings.Repeat("0", 32) || value.Offered < value.BufferLastSequence || value.AcknowledgedThrough > value.BufferLastSequence || value.Capacity == 0 || value.Capacity > 512 || value.Retained > value.Capacity || value.MaxBatchBytes != 256*1024 || value.EvidenceKind != "native_dns_and_pre_match_facts_only" {
		return false
	}
	// Counters overlap neither each other nor assigned native sequence numbers.
	remaining := value.Offered
	for _, dropped := range []uint64{value.DroppedCapacity, value.DroppedContended, value.DroppedInvalid, value.DroppedSequenceExhausted} {
		if dropped > remaining {
			return false
		}
		remaining -= dropped
	}
	if remaining < value.BufferLastSequence {
		return false
	}
	if value.FirstSequence == 0 || value.LastSequence == 0 {
		return value.FirstSequence == 0 && value.LastSequence == 0 && value.BatchToken == "" && !value.PendingBatch && value.Retained == 0
	}
	if value.LastSequence < value.FirstSequence || value.LastSequence-value.FirstSequence >= 128 || value.BufferLastSequence < value.LastSequence || value.AcknowledgedThrough >= value.FirstSequence || uint64(value.Retained) < value.LastSequence-value.FirstSequence+1 || !value.PendingBatch {
		return false
	}
	return value.BatchToken == value.BufferEpoch+":"+strconv.FormatUint(value.FirstSequence, 10)+":"+strconv.FormatUint(value.LastSequence, 10)
}
func runtimeDNSBufferNotOlder(next, previous RuntimeDNSBufferSnapshot) bool {
	return next.Offered >= previous.Offered && next.BufferLastSequence >= previous.BufferLastSequence && next.AcknowledgedThrough >= previous.AcknowledgedThrough && next.DroppedCapacity >= previous.DroppedCapacity && next.DroppedContended >= previous.DroppedContended && next.DroppedInvalid >= previous.DroppedInvalid && next.DroppedSequenceExhausted >= previous.DroppedSequenceExhausted
}
func validRuntimeDNSRecordSource(source RuntimeDNSRecordSource) bool {
	parts := strings.Split(source.BatchToken, ":")
	if len(parts) != 3 || parts[0] != source.BufferEpoch || !runtimeDNSBufferEpoch.MatchString(source.BufferEpoch) || source.BufferEpoch == strings.Repeat("0", 32) {
		return false
	}
	first, firstErr := strconv.ParseUint(parts[1], 10, 64)
	last, lastErr := strconv.ParseUint(parts[2], 10, 64)
	return firstErr == nil && lastErr == nil && first > 0 && last >= first && last-first < 128 && parts[1] == strconv.FormatUint(first, 10) && parts[2] == strconv.FormatUint(last, 10) && source.Sequence >= first && source.Sequence <= last
}
func validRuntimeDNSScope(value dnsevidence.Scope) bool {
	return value.ProfileID != "" && len(value.ProfileID) <= 256 && validConfigurationRevision(value.ConfigurationRevision) && dnsevidence.ValidCapture(value.Capture)
}
func validateRuntimeDNSEvidenceState(state *stateFile) error {
	value := state.RuntimeDNSEvidence
	if value == nil {
		return nil
	}
	if err := dnsevidence.ValidateSnapshot(value.Snapshot); err != nil {
		return err
	}
	if len(value.Sources) != len(value.Snapshot.Records) || len(value.Buffers) > runtimeDNSBufferLimit {
		return errors.New("DNS evidence source capacity differs")
	}
	seen := map[string]bool{}
	for i, source := range value.Sources {
		record := value.Snapshot.Records[i]
		key := source.OperationID + ":" + source.Stage
		if source.OperationID != record.Event.OperationID || source.Stage != record.Event.Stage || !validRuntimeDNSRecordSource(source) || seen[key] {
			return errors.New("DNS evidence source identity differs")
		}
		if _, exists := state.Profiles[record.ReportScope.ProfileID]; !exists {
			return fmt.Errorf("DNS evidence profile is absent")
		}
		seen[key] = true
	}
	seen = map[string]bool{}
	for _, buffer := range value.Buffers {
		if !validRuntimeDNSScope(buffer.ReportScope) || !validRuntimeDNSBuffer(buffer.Snapshot) || buffer.RetainedAtUnixMS <= 0 || seen[buffer.Snapshot.BufferEpoch] {
			return errors.New("DNS buffer snapshot invalid")
		}
		if _, exists := state.Profiles[buffer.ReportScope.ProfileID]; !exists {
			return errors.New("DNS buffer profile is absent")
		}
		seen[buffer.Snapshot.BufferEpoch] = true
	}
	return nil
}

// Deleting a Profile retires its retained DNS facts, without relabeling history
// when only its desired configuration or current runtime changes.
func invalidateRuntimeDNSDeletedProfiles(state *stateFile) {
	value := state.RuntimeDNSEvidence
	if value == nil {
		return
	}
	records := value.Snapshot.Records[:0]
	sources := value.Sources[:0]
	for i, record := range value.Snapshot.Records {
		if _, exists := state.Profiles[record.ReportScope.ProfileID]; exists {
			records = append(records, record)
			sources = append(sources, value.Sources[i])
		}
	}
	value.Snapshot.Records, value.Sources = records, sources
	buffers := value.Buffers[:0]
	for _, buffer := range value.Buffers {
		if _, exists := state.Profiles[buffer.ReportScope.ProfileID]; exists {
			buffers = append(buffers, buffer)
		}
	}
	value.Buffers = buffers
}
func runtimeDNSCommittedState(store *stateStore) *runtimeDNSEvidenceState {
	if store.runtimeSavePending && store.runtimeSaveBaseline != nil {
		return store.runtimeSaveBaseline.RuntimeDNSEvidence
	}
	return store.state.RuntimeDNSEvidence
}
