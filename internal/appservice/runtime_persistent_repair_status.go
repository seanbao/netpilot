package appservice

import (
	"context"
	"time"

	"github.com/seanbao/netpilot/internal/routing"
	"github.com/seanbao/netpilot/internal/rulerepair"
)

const runtimePersistentRepairIssuedLimit = 32

// Kept independently of target learning; this records issuance only, never
// installation. A live native read must identify this exact publication.
type runtimePersistentRepairIssued struct {
	Scoped                 *RuntimePersistentRepairScopedExecutionCollection
	Generation             uint64
	SnapshotIdentitySHA256 string
	Collection             routing.PersistentTargetRouteCollection
	ValidUntilUnixMS       int64
	Prepared               map[string]*rulerepair.PreparedPersistentExecution
	Inspection             *rulerepair.Snapshot
	Temporary              routing.PreparedTemporaryTargetRouteCollection
}

func rememberRuntimePersistentRepairIssuanceLocked(ctx context.Context, store *stateStore, snapshot routing.RoutePlanSnapshot, now int64) error {
	retained := store.runtimePersistentRepairIssued[:0]
	for _, old := range store.runtimePersistentRepairIssued {
		if old.ValidUntilUnixMS > now-runtimePersistentRepairReportWindowMS {
			retained = append(retained, old)
		}
	}
	store.runtimePersistentRepairIssued = retained
	if snapshot.CatalogExecution == nil || snapshot.CatalogExecution.PersistentTargetRoutes == nil {
		return nil
	}
	// A cache hit is the same immutable Core publication, already fenced by the
	// current catalog check. Do not copy its full source or add duplicate tickets.
	for _, old := range retained {
		if old.Generation == snapshot.Generation && old.SnapshotIdentitySHA256 == snapshot.ContentSHA256 {
			return nil
		}
	}
	c, err := routing.BuildPersistentTargetRouteCollection(*snapshot.CatalogExecution.PersistentTargetRoutes)
	if err != nil {
		return err
	}
	ticket := runtimePersistentRepairIssued{Generation: snapshot.Generation, SnapshotIdentitySHA256: snapshot.ContentSHA256, Collection: c, ValidUntilUnixMS: snapshot.CatalogExecution.ValidUntilUnixMS, Prepared: map[string]*rulerepair.PreparedPersistentExecution{}}
	if temporary := snapshot.CatalogExecution.TemporaryTargetRoutes; temporary != nil {
		prepared, err := routing.PrepareTemporaryTargetRouteCollection(*temporary)
		if err != nil {
			return err
		}
		ticket.Temporary = prepared
	}
	if len(c.Entries) > 0 {
		accepted := store.runtimeCatalogAccepted
		if accepted == nil {
			return ErrRuntimeCatalogSource
		}
		reader, ok := accepted.Reader.(RuntimePersistentRepairInspectionReader)
		if !ok {
			return ErrRuntimeCatalogSource
		}
		s, err := reader.ReadRuntimePersistentRepairInspection(ctx, accepted.CaptureID, accepted.Publication, c.Source.Profile.ID, c.Source.ConfigurationRevision)
		if err != nil {
			return err
		}
		// New grants often share one unchanged source. Matchers retain only
		// this immutable snapshot, not a separate provider tree per grant.
		for _, old := range retained {
			if old.Inspection != nil && s != nil && old.Inspection.Identity() == s.Identity() {
				s = old.Inspection
				break
			}
		}
		for _, e := range c.Entries {
			prepared, err := rulerepair.PreparePersistentExecution(s, e)
			if err != nil {
				return err
			}
			ticket.Prepared[e.RecordID] = prepared
		}
		ticket.Inspection = s
	}
	store.runtimePersistentRepairIssued = append(retained, ticket)
	if len(store.runtimePersistentRepairIssued) > runtimePersistentRepairIssuedLimit {
		store.runtimePersistentRepairIssued = store.runtimePersistentRepairIssued[len(store.runtimePersistentRepairIssued)-runtimePersistentRepairIssuedLimit:]
	}
	return nil
}

func observeRuntimePersistentRepairExecutionLocked(ctx context.Context, store *stateStore, result *RuntimePersistentRepairReadResult, reader RuntimePersistentRepairExecutionReader, clock func() time.Time) {
	result.ExecutionStatuses = map[string]RuntimePersistentRepairExecutionStatus{}
	for _, r := range result.Records {
		result.ExecutionStatuses[r.RecordID()] = RuntimePersistentRepairExecutionStatus{State: "unavailable", ReasonCode: "native_execution_not_observed", ObservedAtUnixMS: result.ObservedAtUnixMS}
	}
	if reader == nil || ctx.Err() != nil {
		return
	}
	publication, err := reader.ReadRuntimePersistentRepairExecution(ctx)
	if err != nil {
		return
	}
	now := clock().UnixMilli()
	a, c := publication.Authority, publication.Collection
	if publication.ObservedAtUnixMS < result.ObservedAtUnixMS || publication.ObservedAtUnixMS > now || now-result.ObservedAtUnixMS > 5_000 ||
		validateRuntimeTemporaryTargetNative(a) != nil || c.Source.Profile.ID != result.ProfileID || c.Source.ConfigurationRevision != result.ConfigurationRevision || c.Epoch > result.Epoch ||
		a.Publication != (RuntimeCatalogPublication{OwnerEpoch: c.Source.OwnerEpoch, ArtifactSHA256: c.Source.ArtifactSHA256, NativeEpoch: c.Source.NativeEpoch, RuleRevision: c.Source.RuleRevision, ProxyRevision: c.Source.ProxyRevision}) ||
		a.DNSCapture.OwnerEpoch != c.Source.OwnerEpoch || a.DNSCapture.ArtifactSHA256 != c.Source.ArtifactSHA256 || a.DNSCapture.AndroidNetworkGeneration != c.Network.AndroidNetworkGeneration ||
		a.DNSCapture.NetworkGeneration != c.Network.Generation || a.DNSCapture.DNSEpoch != c.Network.DNSEpoch {
		return
	}
	if _, err := routing.CanonicalPersistentTargetRouteCollectionBytes(c); err != nil {
		return
	}
	issuedDeadline := int64(0)
	for _, ticket := range store.runtimePersistentRepairIssued {
		if ticket.Generation == a.SnapshotGeneration && ticket.SnapshotIdentitySHA256 == a.SnapshotIdentitySHA256 && ticket.Collection.IdentitySHA256 == c.IdentitySHA256 && ticket.ValidUntilUnixMS > now {
			issuedDeadline = ticket.ValidUntilUnixMS
			break
		}
	}
	if issuedDeadline == 0 {
		return
	}
	entries := map[string]routing.PersistentTargetRouteExecution{}
	for _, e := range c.Entries {
		entries[e.RecordID] = e
	}
	live := map[string]bool{}
	for _, id := range publication.LiveRecordIDs {
		e, ok := entries[id]
		if !ok || live[id] || e.IssuedAtUnixMS > publication.ObservedAtUnixMS || e.ValidUntilUnixMS <= now {
			return
		}
		live[id] = true
	}
	base := RuntimePersistentRepairExecutionStatus{ObservedAtUnixMS: publication.ObservedAtUnixMS, SnapshotSHA256: a.SnapshotIdentitySHA256, SnapshotGeneration: a.SnapshotGeneration, CollectionEpoch: c.Epoch, CollectionSHA256: c.IdentitySHA256, OwnerEpoch: c.Source.OwnerEpoch}
	statuses := map[string]RuntimePersistentRepairExecutionStatus{}
	for _, stored := range result.Records {
		r := stored.Record
		status := base
		status.RecordID, status.RecordRevision, status.RecordSHA256 = r.ID, r.Revision, r.IdentitySHA256
		e, present := entries[r.ID]
		if present && (e.RecordRevision != r.Revision || e.RecordIdentitySHA256 != r.IdentitySHA256) {
			return
		}
		if present {
			status.ExecutionSHA256 = e.IdentitySHA256
		}
		switch {
		case stored.State == RuntimePersistentRepairEnabled && live[r.ID] && c.Epoch >= stored.Revision && e.ActivationRevision == stored.Revision:
			status.State, status.ReasonCode = "confirmed_active", "native_current_record_installed"
		case stored.State != RuntimePersistentRepairEnabled && !present && c.Epoch >= stored.Revision:
			status.State, status.ReasonCode = "confirmed_inactive", "native_record_not_active"
		case stored.State != RuntimePersistentRepairEnabled:
			status.State, status.ReasonCode = "pending_install", "native_revocation_pending"
		default:
			status.State, status.ReasonCode = "pending_install", "native_install_pending"
		}
		statuses[r.ID] = status
	}
	if reader.ValidateRuntimePersistentRepairExecution(ctx, publication) != nil || ctx.Err() != nil {
		return
	}
	finished := clock().UnixMilli()
	if finished < now || finished-result.ObservedAtUnixMS > 5_000 || issuedDeadline <= finished {
		return
	}
	for id := range live {
		if entries[id].ValidUntilUnixMS <= finished {
			return
		}
	}
	result.ExecutionStatuses = statuses
}
