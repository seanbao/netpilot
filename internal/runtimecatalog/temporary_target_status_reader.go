package runtimecatalog

import (
	"context"
	"encoding/json"

	"github.com/seanbao/netpilot/internal/appservice"
	"github.com/seanbao/netpilot/internal/routing"
)

type temporaryTargetExecutionWire struct {
	Authority        temporaryTargetWire                    `json:"authority"`
	Collection       routing.TemporaryTargetRouteCollection `json:"collection"`
	LiveRecordIDs    []string                               `json:"live_record_ids"`
	ObservedAtUnixMS int64                                  `json:"observed_at_unix_ms"`
}

func temporaryTargetExecutionToWire(v appservice.RuntimeTemporaryTargetExecutionPublication) temporaryTargetExecutionWire {
	return temporaryTargetExecutionWire{Authority: temporaryTargetWireFromAuthority(v.Authority), Collection: v.Collection, LiveRecordIDs: v.LiveRecordIDs, ObservedAtUnixMS: v.ObservedAtUnixMS}
}

func (r *temporaryTargetReader) ReadRuntimeTemporaryTargetExecution(ctx context.Context) (appservice.RuntimeTemporaryTargetExecutionPublication, error) {
	var zero appservice.RuntimeTemporaryTargetExecutionPublication
	if err := ctx.Err(); err != nil {
		return zero, err
	}
	if r.port.ReadExecution == nil || r.port.ValidateExecution == nil {
		return zero, appservice.ErrRuntimeTemporaryTargetRouteSource
	}
	raw, err := r.port.ReadExecution()
	if err != nil {
		return zero, err
	}
	var wire temporaryTargetExecutionWire
	if err := decodeNativeCatalogJSON(raw, 300*1024, &wire); err != nil {
		return zero, err
	}
	canonical, err := json.Marshal(wire)
	if err != nil || string(canonical) != raw {
		return zero, appservice.ErrRuntimeTemporaryTargetRouteSource
	}
	a := wire.Authority
	value := appservice.RuntimeTemporaryTargetExecutionPublication{Authority: appservice.RuntimeTemporaryTargetRouteNativeAuthority{
		Publication:            appservice.RuntimeCatalogPublication{OwnerEpoch: a.OwnerEpoch, ArtifactSHA256: a.ArtifactSHA256, NativeEpoch: a.NativeEpoch, RuleRevision: a.RuleRevision, ProxyRevision: a.ProxyRevision},
		SnapshotIdentitySHA256: a.SnapshotIdentitySHA256, SnapshotGeneration: a.SnapshotGeneration, DNSRuntimeToken: a.DNSRuntimeToken, SystemDNSPublicationToken: a.SystemDNSPublicationToken, DNSCapture: a.DNSCapture},
		Collection: wire.Collection, LiveRecordIDs: wire.LiveRecordIDs, ObservedAtUnixMS: wire.ObservedAtUnixMS}
	return value, ctx.Err()
}

func (r *temporaryTargetReader) ValidateRuntimeTemporaryTargetExecution(ctx context.Context, expected appservice.RuntimeTemporaryTargetExecutionPublication) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	if r.port.ValidateExecution == nil {
		return appservice.ErrRuntimeTemporaryTargetRouteSource
	}
	encoded, err := json.Marshal(temporaryTargetExecutionToWire(expected))
	if err != nil {
		return err
	}
	if len(encoded) > 300*1024 {
		return appservice.ErrRuntimeTemporaryTargetRouteSource
	}
	if err := r.port.ValidateExecution(string(encoded)); err != nil {
		return err
	}
	return ctx.Err()
}
