package runtimecatalog

import (
	"context"
	"encoding/json"

	"github.com/seanbao/netpilot/internal/appservice"
	"github.com/seanbao/netpilot/internal/routing"
)

type persistentRepairExecutionWire struct {
	Authority        temporaryTargetWire                     `json:"authority"`
	Collection       routing.PersistentTargetRouteCollection `json:"collection"`
	LiveRecordIDs    []string                                `json:"live_record_ids"`
	ObservedAtUnixMS int64                                   `json:"observed_at_unix_ms"`
}

func persistentRepairExecutionToWire(v appservice.RuntimePersistentRepairExecutionPublication) persistentRepairExecutionWire {
	return persistentRepairExecutionWire{Authority: temporaryTargetWireFromAuthority(v.Authority), Collection: v.Collection, LiveRecordIDs: v.LiveRecordIDs, ObservedAtUnixMS: v.ObservedAtUnixMS}
}

func (r *temporaryTargetReader) ReadRuntimePersistentRepairExecution(ctx context.Context) (appservice.RuntimePersistentRepairExecutionPublication, error) {
	var zero appservice.RuntimePersistentRepairExecutionPublication
	if err := ctx.Err(); err != nil {
		return zero, err
	}
	if r.port.ReadPersistentExecution == nil || r.port.ValidatePersistentExecution == nil {
		return zero, appservice.ErrRuntimeTemporaryTargetRouteSource
	}
	raw, err := r.port.ReadPersistentExecution()
	if err != nil {
		return zero, err
	}
	var wire persistentRepairExecutionWire
	if err := decodeNativeCatalogJSON(raw, routing.MaxPersistentTargetCollectionBytes+8*1024, &wire); err != nil {
		return zero, err
	}
	canonical, err := json.Marshal(wire)
	if err != nil || string(canonical) != raw {
		return zero, appservice.ErrRuntimeTemporaryTargetRouteSource
	}
	a := wire.Authority
	value := appservice.RuntimePersistentRepairExecutionPublication{Authority: appservice.RuntimeTemporaryTargetRouteNativeAuthority{
		Publication:            appservice.RuntimeCatalogPublication{OwnerEpoch: a.OwnerEpoch, ArtifactSHA256: a.ArtifactSHA256, NativeEpoch: a.NativeEpoch, RuleRevision: a.RuleRevision, ProxyRevision: a.ProxyRevision},
		SnapshotIdentitySHA256: a.SnapshotIdentitySHA256, SnapshotGeneration: a.SnapshotGeneration, DNSRuntimeToken: a.DNSRuntimeToken, SystemDNSPublicationToken: a.SystemDNSPublicationToken, DNSCapture: a.DNSCapture},
		Collection: wire.Collection, LiveRecordIDs: wire.LiveRecordIDs, ObservedAtUnixMS: wire.ObservedAtUnixMS}
	return value, ctx.Err()
}

func (r *temporaryTargetReader) ValidateRuntimePersistentRepairExecution(ctx context.Context, expected appservice.RuntimePersistentRepairExecutionPublication) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	if r.port.ValidatePersistentExecution == nil {
		return appservice.ErrRuntimeTemporaryTargetRouteSource
	}
	encoded, err := json.Marshal(persistentRepairExecutionToWire(expected))
	if err != nil {
		return err
	}
	if len(encoded) > routing.MaxPersistentTargetCollectionBytes+8*1024 {
		return appservice.ErrRuntimeTemporaryTargetRouteSource
	}
	if err := r.port.ValidatePersistentExecution(string(encoded)); err != nil {
		return err
	}
	return ctx.Err()
}
