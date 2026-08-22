package appservice

import (
	"strconv"

	"github.com/seanbao/netpilot/internal/model"
	"github.com/seanbao/netpilot/internal/routing"
)

// Numeric Android network generations can restart in a new process. The
// accepted catalog supplies an independently validated native runtime owner;
// only passive metrics from that exact owner and artifact may inform its
// health prior. Old records remain available as diagnostics, not current
// authority. Target receipts have their own catalog/lease admission lane.
func runtimeCatalogPathHealthSnapshot(
	spec routing.CanonicalPolicySpec,
	network routing.NetworkContext,
	source routing.RouteCatalogSource,
	samples []model.MetricSample,
	nowUnixMS int64,
) (routing.PathHealthSnapshot, error) {
	if err := routing.ValidateRouteCatalogSource(source); err != nil {
		return routing.PathHealthSnapshot{}, err
	}
	owned := make([]model.MetricSample, 0, len(samples))
	for _, sample := range samples {
		provenance := sample.Provenance
		if sample.ProfileID != source.Profile.ID || provenance == nil ||
			provenance.ProfileID != source.Profile.ID ||
			"sha256:"+provenance.TunnelArtifact.ConfigSHA256 != source.ArtifactSHA256 ||
			provenance.Producer.OpaqueID+":"+strconv.FormatUint(provenance.Producer.Generation, 10) != source.OwnerEpoch {
			continue
		}
		if err := validateRuntimeEvidenceProvenance(provenance, source.Profile.ID, model.StateVersion{},
			model.RuntimeEvidenceProducerConnectionMonitor); err != nil {
			continue
		}
		owned = append(owned, sample)
	}
	return runtimePathHealthSnapshot(spec, network, owned, nowUnixMS)
}
