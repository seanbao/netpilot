package runtimecatalog

import (
	"context"
	"encoding/json"

	"github.com/seanbao/netpilot/internal/appservice"
	"github.com/seanbao/netpilot/internal/routing"
	"github.com/seanbao/netpilot/internal/rulerepair"
)

func (r *temporaryTargetReader) ReadRuntimePersistentRepairSource(ctx context.Context, authority appservice.RuntimeTemporaryTargetRouteNativeAuthority, identity string) (rulerepair.PersistentRepairSource, error) {
	var zero rulerepair.PersistentRepairSource
	if err := ctx.Err(); err != nil {
		return zero, err
	}
	if r.port.ReadPersistentRepairSource == nil {
		return zero, appservice.ErrRuntimeTemporaryTargetRouteSource
	}
	proof, err := r.ReadRuntimeTargetComparison(ctx, authority, identity)
	if err != nil {
		return zero, err
	}
	if proof.Source.OwnerEpoch != authority.Publication.OwnerEpoch || proof.Source.ArtifactSHA256 != authority.Publication.ArtifactSHA256 ||
		proof.Source.NativeEpoch != authority.Publication.NativeEpoch || proof.Source.RuleRevision != authority.Publication.RuleRevision ||
		proof.Source.ProxyRevision != authority.Publication.ProxyRevision || proof.DNSCapture != routing.TargetComparisonDNSCapture(authority.DNSCapture) {
		return zero, appservice.ErrRuntimeTemporaryTargetRouteSource
	}
	expected, err := json.Marshal(temporaryTargetWireFromAuthority(authority))
	if err != nil {
		return zero, err
	}
	raw, err := r.port.ReadPersistentRepairSource(string(expected), identity)
	if err != nil {
		return zero, err
	}
	var source rulerepair.PersistentRepairSource
	if err := decodeNativeCatalogJSON(raw, rulerepair.MaxPersistentRepairSourceBytes, &source); err != nil {
		return zero, err
	}
	canonical, err := json.Marshal(source)
	if err != nil || string(canonical) != raw {
		return zero, appservice.ErrRuntimeTemporaryTargetRouteSource
	}
	if _, err := rulerepair.ValidatePersistentRepairSource(source, proof); err != nil {
		return zero, err
	}
	if err := r.ValidateRuntimeTemporaryTargetRouteAuthority(ctx, authority); err != nil {
		return zero, err
	}
	return source, ctx.Err()
}
