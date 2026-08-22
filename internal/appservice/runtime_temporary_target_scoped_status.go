package appservice

import (
	"context"
	"time"

	"github.com/seanbao/netpilot/internal/routing"
)

type RuntimeTemporaryTargetScopedInstallationFacts struct {
	ProfileID                                    string
	ConfigurationRevision, CatalogIdentitySHA256 string
	Publication                                  RuntimeCatalogPublication
	InstallationReference                        string
	CollectionEpoch                              uint64
	ObservedAtUnixMS                             int64
}

// Native reads its ACTUALLY installed scoped holder, not a desired record or a
// prior use. Installed leases are the original opaque objects handed to that
// holder. An empty current holder still needs its own actual epoch/source CAS.
type RuntimeTemporaryTargetScopedInstallationWitness interface {
	NativeCurrent() bool
	Facts() RuntimeTemporaryTargetScopedInstallationFacts
	Installed() []*RuntimeTemporaryTargetScopedExecutionLease
}
type RuntimeTemporaryTargetScopedExecutionReader interface {
	ReadRuntimeTemporaryTargetScopedExecution(context.Context, string) (RuntimeTemporaryTargetScopedInstallationWitness, error)
}

// Optional actual Native absence facet. It must consult the complete original
// opaque Core-issued state directory AND actual holder members, not merely its
// eligible/Prepared lease subset. It is Native-only (no Core callbacks/renewal).
// An active pending slot can never prove absence; other active targets do not
// prevent proof that this exact requested target has no directive or actor.
type RuntimeTemporaryTargetScopedAbsenceWitness interface {
	CanConfirmScopedTargetAbsent(routing.TargetIdentity) bool
}

func temporaryScopedTargetAbsent(w RuntimeTemporaryTargetScopedInstallationWitness, target routing.TargetIdentity) (ok bool) {
	defer func() {
		if recover() != nil {
			ok = false
		}
	}()
	absence, supported := w.(RuntimeTemporaryTargetScopedAbsenceWitness)
	return supported && absence.CanConfirmScopedTargetAbsent(target)
}

func temporaryScopedInstallationCurrent(w RuntimeTemporaryTargetScopedInstallationWitness) (ok bool) {
	defer func() {
		if recover() != nil {
			ok = false
		}
	}()
	return w != nil && w.NativeCurrent()
}

func (s *Service) ReadRuntimeScopedTemporaryTargetRouteWithExecution(ctx context.Context, req RuntimeTemporaryTargetRouteReadRequest,
	reader RuntimeTemporaryTargetScopedExecutionReader) (RuntimeTemporaryTargetRouteReadResult, error) {
	return s.readRuntimeScopedTemporaryTargetRouteWithExecution(ctx, req, reader, time.Now)
}
func (s *Service) readRuntimeScopedTemporaryTargetRouteWithExecution(ctx context.Context, req RuntimeTemporaryTargetRouteReadRequest,
	reader RuntimeTemporaryTargetScopedExecutionReader, clock func() time.Time) (RuntimeTemporaryTargetRouteReadResult, error) {
	result, err := s.readRuntimeTemporaryTargetRoute(ctx, req, clock)
	if err != nil || reader == nil || ctx.Err() != nil {
		return result, err
	}
	witness, err := reader.ReadRuntimeTemporaryTargetScopedExecution(ctx, req.ProfileID) // No Core mutex.
	if err != nil || !temporaryScopedInstallationCurrent(witness) {
		return result, nil
	}
	facts, installed := witness.Facts(), witness.Installed()
	if len(installed) > runtimeTemporaryTargetActiveLimit {
		return result, nil
	}
	store := s.stateStore()
	store.mu.Lock()
	defer store.mu.Unlock()
	clockSample := sampleRuntimeEnhancementControlClockLocked(store, clock)
	now := clockSample.at
	accepted := store.runtimeCatalogAccepted
	if store.versionLocked() != result.SourceStateVersion || accepted == nil || facts.ProfileID != req.ProfileID || facts.ConfigurationRevision != result.ConfigurationRevision ||
		facts.CatalogIdentitySHA256 != accepted.Catalog.IdentitySHA256 || facts.Publication != accepted.Publication ||
		!runtimeCatalogBoundedText(facts.InstallationReference, 256) || facts.CollectionEpoch == 0 || facts.ObservedAtUnixMS < result.ObservedAtUnixMS ||
		facts.ObservedAtUnixMS > now.UnixMilli() || now.UnixMilli()-result.ObservedAtUnixMS > 5_000 || facts.CollectionEpoch > result.Epoch {
		return result, nil
	}
	index := map[string]*RuntimeTemporaryTargetScopedExecutionLease{}
	for _, lease := range installed {
		if lease == nil || lease.private == nil || lease.private.store != store || lease.private.lineage != store.version.Lineage || lease.private.stored.Scoped == nil {
			return result, nil
		}
		p := lease.private
		id := p.stored.Scoped.RecordID
		if index[id] != nil || p.stored.Scoped.ProfileID != req.ProfileID || p.source.Publication != facts.Publication {
			return result, nil
		}
		index[id] = lease
	}
	statuses := map[string]RuntimeTemporaryTargetExecutionStatus{}
	for _, stored := range result.Records {
		if stored.Scoped == nil {
			continue
		}
		r := stored.Scoped
		status := RuntimeTemporaryTargetExecutionStatus{RecordID: r.RecordID, RecordRevision: r.Revision, RecordSHA256: r.IdentitySHA256,
			CollectionEpoch: facts.CollectionEpoch, OwnerEpoch: facts.Publication.OwnerEpoch, ObservedAtUnixMS: facts.ObservedAtUnixMS,
			InstallationReference: facts.InstallationReference, State: "pending_install", ReasonCode: "native_install_pending"}
		lease := index[r.RecordID]
		if lease != nil && (lease.private.stored.Scoped.Revision != r.Revision || lease.private.stored.Scoped.IdentitySHA256 != r.IdentitySHA256) {
			return result, nil
		}
		if lease == nil && stored.State != RuntimeTemporaryTargetActive && facts.CollectionEpoch >= stored.Revision {
			status.State, status.ReasonCode = "confirmed_inactive", "native_record_not_active"
		} else if lease != nil && stored.State == RuntimeTemporaryTargetActive && !lease.private.retired.Load() && !now.Before(lease.private.issued) &&
			now.UnixMilli() < lease.private.validUntil && temporaryScopedRecordStillCurrentLocked(store, lease.private.stored, lease.private.slotRevision, now.UnixMilli()) &&
			temporaryScopedGrantCoreCurrentWithFloorLocked(store, lease.private.custody, now, clockSample.floor, clockSample.epoch) && temporaryScopedNativeCurrent(lease.private.custody.Witness) {
			status.State, status.ReasonCode = "confirmed_active", "native_current_record_installed"
		} else if stored.State != RuntimeTemporaryTargetActive {
			status.ReasonCode = "native_revocation_pending"
		}
		statuses[r.RecordID] = status
	}
	var empty *RuntimeTemporaryTargetExecutionStatus
	if result.EmptySlotExecutionStatus != nil {
		value := RuntimeTemporaryTargetExecutionStatus{State: "pending_install", ReasonCode: "native_slot_absence_unconfirmed", CollectionEpoch: facts.CollectionEpoch,
			OwnerEpoch: facts.Publication.OwnerEpoch, ObservedAtUnixMS: facts.ObservedAtUnixMS, InstallationReference: facts.InstallationReference}
		if facts.CollectionEpoch >= result.Epoch && temporaryScopedTargetAbsent(witness, *req.Target) {
			value.State, value.ReasonCode = "confirmed_inactive", "native_slot_empty"
		} else if facts.CollectionEpoch < result.Epoch {
			value.State, value.ReasonCode = "pending_install", "native_collection_behind"
		}
		for _, lease := range installed {
			if temporaryStoredTarget(lease.private.stored) == *req.Target {
				value.State, value.ReasonCode = "pending_install", "native_slot_retirement_pending"
			}
		}
		empty = &value
	}
	if !temporaryScopedInstallationCurrent(witness) || ctx.Err() != nil {
		return result, nil
	}
	if empty != nil && empty.State == "confirmed_inactive" && !temporaryScopedTargetAbsent(witness, *req.Target) {
		return result, nil
	}
	finished := clock()
	if finished.Before(now) || finished.UnixMilli()-result.ObservedAtUnixMS > 5_000 {
		return result, nil
	}
	for id, status := range statuses {
		if status.State == "confirmed_active" && finished.UnixMilli() >= index[id].private.validUntil {
			return result, nil
		}
	}
	for id, status := range statuses {
		result.ExecutionStatuses[id] = status
	}
	if empty != nil {
		result.EmptySlotExecutionStatus = empty
	}
	return result, nil
}
