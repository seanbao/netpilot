package runtimecatalog

import (
	"context"
	"encoding/json"
	"github.com/seanbao/netpilot/internal/routing"
	"net/netip"

	"github.com/seanbao/netpilot/internal/appservice"
	"github.com/seanbao/netpilot/internal/dnsevidence"
)

type TemporaryTargetNativePort struct {
	// Private in-process witnesses; never JSON, protobuf or caller assertions.
	PrepareScoped               func(context.Context, appservice.RuntimeTemporaryTargetScopedPrepareRequest) (appservice.RuntimeTemporaryTargetScopedPreparedWitness, error)
	PrepareComparison           func(context.Context, appservice.RuntimeTemporaryTargetScopedComparisonPrepareRequest) (appservice.RuntimeTemporaryTargetScopedPreparedWitness, error)
	PrepareRecord               func(context.Context, appservice.RuntimeTemporaryTargetScopedRecordPrepareRequest) (appservice.RuntimeTemporaryTargetScopedPreparedWitness, error)
	ReadScopedExecution         func(context.Context, string) (appservice.RuntimeTemporaryTargetScopedInstallationWitness, error)
	ReadScopedComparison        func(context.Context, string) (appservice.RuntimeTemporaryTargetScopedComparisonWitness, error)
	Read                        func() (string, error)
	Validate                    func(expected, destination string) error
	ReadExecution               func() (string, error)
	ValidateExecution           func(string) error
	ReadComparison              func(expectedAuthority, identity string) (string, error)
	ReadPersistentRepairSource  func(expectedAuthority, identity string) (string, error)
	ReadPersistentExecution     func() (string, error)
	ValidatePersistentExecution func(string) error
}

func (r *temporaryTargetReader) ReadRuntimeTargetComparison(ctx context.Context, authority appservice.RuntimeTemporaryTargetRouteNativeAuthority, identity string) (routing.FixedAddressComparison, error) {
	var zero routing.FixedAddressComparison
	if err := ctx.Err(); err != nil {
		return zero, err
	}
	if r.port.ReadComparison == nil {
		return zero, appservice.ErrRuntimeTemporaryTargetRouteSource
	}
	expected, err := json.Marshal(temporaryTargetWireFromAuthority(authority))
	if err != nil {
		return zero, err
	}
	raw, err := r.port.ReadComparison(string(expected), identity)
	if err != nil {
		return zero, err
	}
	var value routing.FixedAddressComparison
	if err := decodeNativeCatalogJSON(raw, routing.MaxComparisonBytes, &value); err != nil {
		return zero, err
	}
	canonical, err := json.Marshal(value)
	if err != nil || string(canonical) != raw || value.IdentitySHA256 != identity || routing.ValidateFixedAddressComparison(value) != nil {
		return zero, appservice.ErrRuntimeTemporaryTargetRouteObservation
	}
	if err := ctx.Err(); err != nil {
		return zero, err
	}
	return value, nil
}

type temporaryTargetReader struct{ port TemporaryTargetNativePort }

func NewTemporaryTargetReader(port TemporaryTargetNativePort) appservice.RuntimeTemporaryTargetRouteAuthorityReader {
	return &temporaryTargetReader{port: port}
}

// Field order/tags mirror the canonical native read. No request controls these
// bytes; callers receive the typed Core view and validation reconstructs it.
type temporaryTargetWire struct {
	OwnerEpoch                string              `json:"owner_epoch"`
	ArtifactSHA256            string              `json:"artifact_sha256"`
	NativeEpoch               uint64              `json:"native_epoch"`
	RuleRevision              string              `json:"rule_revision"`
	ProxyRevision             string              `json:"proxy_revision"`
	SnapshotIdentitySHA256    string              `json:"snapshot_identity_sha256"`
	SnapshotGeneration        uint64              `json:"snapshot_generation"`
	DNSRuntimeToken           string              `json:"dns_runtime_token"`
	SystemDNSPublicationToken string              `json:"system_dns_publication_token"`
	DNSCapture                dnsevidence.Capture `json:"dns_capture"`
}

func temporaryTargetWireFromAuthority(v appservice.RuntimeTemporaryTargetRouteNativeAuthority) temporaryTargetWire {
	return temporaryTargetWire{OwnerEpoch: v.Publication.OwnerEpoch, ArtifactSHA256: v.Publication.ArtifactSHA256,
		NativeEpoch: v.Publication.NativeEpoch, RuleRevision: v.Publication.RuleRevision, ProxyRevision: v.Publication.ProxyRevision,
		SnapshotIdentitySHA256: v.SnapshotIdentitySHA256, SnapshotGeneration: v.SnapshotGeneration, DNSRuntimeToken: v.DNSRuntimeToken,
		SystemDNSPublicationToken: v.SystemDNSPublicationToken, DNSCapture: v.DNSCapture}
}

func (r *temporaryTargetReader) ReadRuntimeTemporaryTargetRouteAuthority(ctx context.Context) (appservice.RuntimeTemporaryTargetRouteNativeAuthority, error) {
	var zero appservice.RuntimeTemporaryTargetRouteNativeAuthority
	if err := ctx.Err(); err != nil {
		return zero, err
	}
	if r.port.Read == nil || r.port.Validate == nil {
		return zero, appservice.ErrRuntimeTemporaryTargetRouteSource
	}
	raw, err := r.port.Read()
	if err != nil {
		return zero, err
	}
	var wire temporaryTargetWire
	if err := decodeNativeCatalogJSON(raw, 4096, &wire); err != nil {
		return zero, err
	}
	canonical, err := json.Marshal(wire)
	if err != nil || string(canonical) != raw {
		return zero, appservice.ErrRuntimeTemporaryTargetRouteSource
	}
	if err := ctx.Err(); err != nil {
		return zero, err
	}
	return appservice.RuntimeTemporaryTargetRouteNativeAuthority{
		Publication: appservice.RuntimeCatalogPublication{OwnerEpoch: wire.OwnerEpoch, ArtifactSHA256: wire.ArtifactSHA256,
			NativeEpoch: wire.NativeEpoch, RuleRevision: wire.RuleRevision, ProxyRevision: wire.ProxyRevision},
		SnapshotIdentitySHA256: wire.SnapshotIdentitySHA256, SnapshotGeneration: wire.SnapshotGeneration,
		DNSRuntimeToken: wire.DNSRuntimeToken, SystemDNSPublicationToken: wire.SystemDNSPublicationToken, DNSCapture: wire.DNSCapture}, nil
}

func (r *temporaryTargetReader) ValidateRuntimeTemporaryTargetRouteAuthority(ctx context.Context, expected appservice.RuntimeTemporaryTargetRouteNativeAuthority) error {
	return r.validate(ctx, expected, "")
}

func (r *temporaryTargetReader) ValidateRuntimeTemporaryTargetRouteDestination(ctx context.Context, expected appservice.RuntimeTemporaryTargetRouteNativeAuthority, destination string) error {
	if _, err := netip.ParseAddr(destination); err != nil {
		return appservice.ErrRuntimeTemporaryTargetRouteObservation
	}
	return r.validate(ctx, expected, destination)
}

func (r *temporaryTargetReader) validate(ctx context.Context, expected appservice.RuntimeTemporaryTargetRouteNativeAuthority, destination string) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	if r.port.Validate == nil {
		return appservice.ErrRuntimeTemporaryTargetRouteSource
	}
	encoded, err := json.Marshal(temporaryTargetWireFromAuthority(expected))
	if err != nil {
		return err
	}
	if err := r.port.Validate(string(encoded), destination); err != nil {
		return err
	}
	return ctx.Err()
}
