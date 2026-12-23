package runtimecatalog

import (
	"context"
	"fmt"

	"github.com/seanbao/netpilot/internal/appservice"
	"github.com/seanbao/netpilot/internal/routing"
)

func (r *nativeRuntimeCatalogReader) ReadRuntimeTransferPathRetirements(ctx context.Context, publication appservice.RuntimeCatalogPublication) ([]routing.RouteTransferPathRetirement, error) {
	r.mu.RLock()
	defer r.mu.RUnlock()
	if r.port.TransferPathRetirements == nil {
		return nil, nil
	}
	if r.capture == nil || r.validateLocked(ctx, r.capture.CaptureID, publication) != nil {
		return nil, appservice.ErrRuntimeCatalogSource
	}
	raw, err := r.port.TransferPathRetirements()
	if err != nil {
		return nil, fmt.Errorf("%w: %v", appservice.ErrRuntimeCatalogSource, err)
	}
	var wire struct {
		Owner  catalogOwnerWire `json:"owner"`
		Source struct {
			NativeEpoch   uint64 `json:"native_epoch"`
			RuleRevision  string `json:"rule_revision"`
			ProxyRevision string `json:"proxy_revision"`
		} `json:"source"`
		Retirements []routing.RouteTransferPathRetirement `json:"retirements"`
	}
	if err := decodeNativeCatalogJSON(raw, 2*1024*1024, &wire); err != nil {
		return nil, err
	}
	var owner catalogOwnerWire
	if decodeNativeCatalogJSON(r.owner, readMaxPageBytes, &owner) != nil || wire.Owner != owner || len(wire.Retirements) > 256 ||
		wire.Source.NativeEpoch != publication.NativeEpoch || wire.Source.RuleRevision != publication.RuleRevision || wire.Source.ProxyRevision != publication.ProxyRevision {
		return nil, appservice.ErrRuntimeCatalogSource
	}
	if err := r.validateLocked(ctx, r.capture.CaptureID, publication); err != nil {
		return nil, err
	}
	return wire.Retirements, nil
}
