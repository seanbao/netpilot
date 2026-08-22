package appservice

import (
	"context"
	"time"

	"github.com/seanbao/netpilot/internal/routing"
)

func temporaryExecutionUnavailable(now int64) RuntimeTemporaryTargetExecutionStatus {
	return RuntimeTemporaryTargetExecutionStatus{State: "unavailable", ReasonCode: "native_execution_not_observed", ObservedAtUnixMS: now}
}

// Called with the Core state lock held. Native read/CAS cannot modify Core;
// neither current learning nor a saved use event grants installation authority.
func observeRuntimeTemporaryTargetExecutionLocked(ctx context.Context, store *stateStore, req RuntimeTemporaryTargetRouteReadRequest,
	result *RuntimeTemporaryTargetRouteReadResult, reader RuntimeTemporaryTargetExecutionReader, clock func() time.Time) {
	result.ExecutionStatuses = map[string]RuntimeTemporaryTargetExecutionStatus{}
	for _, r := range result.Records {
		result.ExecutionStatuses[temporaryStoredRecordID(r)] = temporaryExecutionUnavailable(result.ObservedAtUnixMS)
	}
	if req.Target != nil && len(result.Records) == 0 {
		v := temporaryExecutionUnavailable(result.ObservedAtUnixMS)
		result.EmptySlotExecutionStatus = &v
	}
	if reader == nil || ctx.Err() != nil {
		return
	}
	publication, err := reader.ReadRuntimeTemporaryTargetExecution(ctx)
	if err != nil {
		return
	}
	now := clock().UnixMilli()
	a, c := publication.Authority, publication.Collection
	if publication.ObservedAtUnixMS < result.ObservedAtUnixMS || publication.ObservedAtUnixMS > now || now-result.ObservedAtUnixMS > 5_000 ||
		validateRuntimeTemporaryTargetNative(a) != nil || c.Source.Profile.ID != result.ProfileID || c.Source.ConfigurationRevision != result.ConfigurationRevision ||
		a.Publication != (RuntimeCatalogPublication{OwnerEpoch: c.Source.OwnerEpoch, ArtifactSHA256: c.Source.ArtifactSHA256, NativeEpoch: c.Source.NativeEpoch, RuleRevision: c.Source.RuleRevision, ProxyRevision: c.Source.ProxyRevision}) ||
		a.DNSCapture.OwnerEpoch != c.Source.OwnerEpoch || a.DNSCapture.ArtifactSHA256 != c.Source.ArtifactSHA256 || a.DNSCapture.AndroidNetworkGeneration != c.Network.AndroidNetworkGeneration ||
		a.DNSCapture.NetworkGeneration != c.Network.Generation || a.DNSCapture.DNSEpoch != c.Network.DNSEpoch {
		return
	}
	if _, err := routing.PrepareTemporaryTargetRouteCollection(c); err != nil {
		return
	}
	issued := false
	for _, ticket := range store.runtimeTemporaryTargetIssued {
		if ticket.Generation == a.SnapshotGeneration && ticket.SnapshotIdentitySHA256 == a.SnapshotIdentitySHA256 && ticket.Collection.IdentitySHA256 == c.IdentitySHA256 && ticket.ValidUntil > now {
			issued = true
			break
		}
	}
	if !issued {
		return
	}
	entries := map[string]routing.TemporaryTargetRouteExecution{}
	for _, entry := range c.Entries {
		entries[entry.Record.RecordID] = entry
	}
	live := map[string]bool{}
	for _, id := range publication.LiveRecordIDs {
		entry, ok := entries[id]
		if !ok || live[id] || entry.IssuedAtUnixMS > publication.ObservedAtUnixMS || entry.ValidUntilUnixMS <= now || entry.Record.ExpiresAtUnixMS <= now {
			return
		}
		live[id] = true
	}
	base := RuntimeTemporaryTargetExecutionStatus{ObservedAtUnixMS: publication.ObservedAtUnixMS, SnapshotSHA256: a.SnapshotIdentitySHA256, SnapshotGeneration: a.SnapshotGeneration,
		CollectionEpoch: c.Epoch, CollectionSHA256: c.IdentitySHA256, OwnerEpoch: c.Source.OwnerEpoch}
	statuses := map[string]RuntimeTemporaryTargetExecutionStatus{}
	for _, stored := range result.Records {
		if stored.Scoped != nil {
			continue
		}
		r := stored.Record
		status := base
		status.RecordID, status.RecordRevision, status.RecordSHA256 = r.RecordID, r.Revision, r.IdentitySHA256
		entry, present := entries[r.RecordID]
		if present && (entry.Record.Revision != r.Revision || entry.Record.IdentitySHA256 != r.IdentitySHA256) {
			return
		}
		if present {
			status.ExecutionSHA256 = entry.IdentitySHA256
		}
		switch {
		case stored.State == RuntimeTemporaryTargetActive && live[r.RecordID] && r.Authority.Source == c.Source:
			status.State, status.ReasonCode = "confirmed_active", "native_current_record_installed"
		case stored.State != RuntimeTemporaryTargetActive && !present && c.Epoch >= stored.Revision:
			status.State, status.ReasonCode = "confirmed_inactive", "native_record_not_active"
		case stored.State != RuntimeTemporaryTargetActive:
			status.State, status.ReasonCode = "pending_install", "native_revocation_pending"
		default:
			status.State, status.ReasonCode = "pending_install", "native_install_pending"
		}
		statuses[r.RecordID] = status
	}
	var empty *RuntimeTemporaryTargetExecutionStatus
	if result.EmptySlotExecutionStatus != nil {
		value := base
		value.State, value.ReasonCode = "confirmed_inactive", "native_slot_empty"
		if c.Epoch < result.Epoch {
			value.State, value.ReasonCode = "pending_install", "native_collection_behind"
		}
		for _, entry := range c.Entries {
			if temporaryTargetScopeIdentity(entry.Record.MatchScope) == *req.Target {
				value.State, value.ReasonCode = "pending_install", "native_slot_retirement_pending"
			}
		}
		empty = &value
	}
	if err := reader.ValidateRuntimeTemporaryTargetExecution(ctx, publication); err != nil || ctx.Err() != nil {
		return
	}
	finished := clock().UnixMilli()
	if finished < now || finished-result.ObservedAtUnixMS > 5_000 {
		return
	}
	for id := range live {
		if entries[id].ValidUntilUnixMS <= finished || entries[id].Record.ExpiresAtUnixMS <= finished {
			return
		}
	}
	result.ExecutionStatuses, result.EmptySlotExecutionStatus = statuses, empty
}
