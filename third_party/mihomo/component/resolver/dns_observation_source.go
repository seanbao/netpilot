package resolver

import (
	"context"
	"errors"
	"math"
	"regexp"
	"strconv"
	"strings"
	"sync/atomic"
)

// DNSObservationSource is an immutable capture fence published by the runtime
// owner. Empty fields mean unbound evidence, never the current reader's owner.
// It identifies the loaded artifact and observed underlay, not a selected path.
type DNSObservationSource struct {
	CaptureID                string `json:"capture_id,omitempty"`
	OwnerEpoch               string `json:"owner_epoch,omitempty"`
	ArtifactSHA256           string `json:"artifact_sha256,omitempty"`
	AndroidNetworkGeneration uint64 `json:"android_network_generation,omitempty"`
	NetworkGeneration        uint64 `json:"network_generation,omitempty"`
	DNSEpoch                 uint64 `json:"dns_epoch,omitempty"`
	NetworkContextID         string `json:"network_context_id,omitempty"`
	DNSContextID             string `json:"dns_context_id,omitempty"`
}

type dnsObservationSourceKey struct{}
type dnsRecoveryLineageKey struct{}

type DNSRecoveryLineage struct {
	RecoveryID                 string `json:"recovery_id,omitempty"`
	RecoveryTriggerOperationID string `json:"recovery_trigger_operation_id,omitempty"`
	RecoveryCandidateID        string `json:"recovery_candidate_id,omitempty"`
}

// WithDNSRecoveryLineage associates an already admitted recovery with its
// triggering fact. It grants no permission and does not change resolver policy.
func WithDNSRecoveryLineage(ctx context.Context, lineage DNSRecoveryLineage) context.Context {
	return context.WithValue(ctx, dnsRecoveryLineageKey{}, lineage)
}

var dnsObservationSource atomic.Pointer[DNSObservationSource]

var dnsSourceHash = regexp.MustCompile(`^sha256:[0-9a-f]{64}$`)
var dnsCaptureID = regexp.MustCompile(`^[0-9a-f]{32}$`)

// DNSObservationContextIDs derives a versioned DNS diagnostic context from actual underlay
// generations. This identity is independent of adaptive-routing target scopes.
func DNSObservationContextIDs(androidGeneration, networkGeneration, dnsEpoch uint64) (string, string, error) {
	if androidGeneration == 0 || androidGeneration > math.MaxInt64 || networkGeneration == 0 || networkGeneration > math.MaxInt64 || dnsEpoch == 0 || dnsEpoch > math.MaxInt64 {
		return "", "", errors.New("invalid DNS context generations")
	}
	network := "dns-network-v1:" + strconv.FormatUint(androidGeneration, 10) + ":" + strconv.FormatUint(networkGeneration, 10)
	return network, network + ":dns:" + strconv.FormatUint(dnsEpoch, 10), nil
}

// ValidDNSObservationSource accepts either a wholly absent source or a complete
// capture fence. Partial provenance cannot acquire authority by being merged.
func ValidDNSObservationSource(source DNSObservationSource) bool {
	if source == (DNSObservationSource{}) {
		return true
	}
	owner := strings.Split(source.OwnerEpoch, ":")
	if len(owner) != 3 || owner[0] != "rm1" || !dnsCaptureID.MatchString(owner[1]) || owner[1] == strings.Repeat("0", 32) {
		return false
	}
	network, dns, contextErr := DNSObservationContextIDs(source.AndroidNetworkGeneration, source.NetworkGeneration, source.DNSEpoch)
	generation, err := strconv.ParseUint(owner[2], 10, 63)
	return err == nil && generation != 0 && strconv.FormatUint(generation, 10) == owner[2] &&
		dnsCaptureID.MatchString(source.CaptureID) && source.CaptureID != strings.Repeat("0", 32) &&
		dnsSourceHash.MatchString(source.ArtifactSHA256) && source.AndroidNetworkGeneration > 0 &&
		source.NetworkGeneration > 0 && source.DNSEpoch > 0 &&
		contextErr == nil && source.NetworkContextID == network && source.DNSContextID == dns
}

// SetDNSObservationSource copies an already validated mobile capture fence.
// Publication does not update queries which have begun, including their later
// background children. Clear it before changing the runtime or underlay.
func SetDNSObservationSource(source DNSObservationSource) error {
	if source == (DNSObservationSource{}) || !ValidDNSObservationSource(source) {
		return errors.New("invalid DNS observation source")
	}
	dnsObservationSource.Store(&source)
	return nil
}

func ClearDNSObservationSource() { dnsObservationSource.Store(nil) }

func captureDNSObservationSource(ctx context.Context) DNSObservationSource {
	if source, ok := ctx.Value(dnsObservationSourceKey{}).(DNSObservationSource); ok {
		return source // an explicitly unbound parent stays unbound
	}
	if source := dnsObservationSource.Load(); source != nil {
		return *source
	}
	return DNSObservationSource{}
}
