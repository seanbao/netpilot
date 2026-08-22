package mihomo

import (
	"encoding/json"
	"reflect"
	"time"

	"github.com/metacubex/mihomo/component/resolver"
	"github.com/seanbao/netpilot/internal/routing"
)

// The existing job is the sole owner of this bounded projection. There is no
// second verification store, new diagnostic request or passive learning event.
func retainFixedAddressComparisonLocked(job *targetVerificationJob) {
	r := job.receipt
	if !job.comparisonRule.RuleIndexKnown || job.request.FixedDestinationIP == "" || len(r.Results) != 2 ||
		r.NativeCallsPending || r.DNSExchanges != 0 || job.installed == nil || job.installed.snapshot.CatalogExecution == nil {
		return
	}
	now := time.Now().UnixMilli()
	authority, err := temporaryTargetAuthorityLocked(now)
	if err != nil || installedRoutePlanSnapshot.Load() != job.installed || dnsCapture != job.capture {
		return
	}
	var original, selected *targetVerificationResult
	for i := range r.Results {
		row := &r.Results[i]
		if row.Path != row.ActualAdapter {
			return
		}
		if row.Path == r.OriginalAdapter {
			original = row
		} else {
			selected = row
		}
	}
	if original == nil || selected == nil {
		return
	}
	template, ok := job.installed.catalog.templates[r.OriginalAdapter]
	if !ok {
		return
	}
	var selectedPath routing.BoundPathRef
	for _, path := range template.Candidates {
		if routePlanPathTag(path) == selected.Path {
			selectedPath = path
		}
	}
	source := job.request.Ticket.Source
	execution := job.installed.snapshot.CatalogExecution
	proof := routing.FixedAddressComparison{VerificationID: job.request.Ticket.VerificationID, Source: execution.Source,
		CatalogIdentitySHA256: execution.CatalogIdentitySHA256, SnapshotIdentitySHA256: job.request.Ticket.RouteSnapshotSHA256,
		SnapshotGeneration: job.request.Ticket.RouteSnapshotGeneration,
		DNSCapture: routing.TargetComparisonDNSCapture{CaptureID: source.CaptureID, OwnerEpoch: source.OwnerEpoch, ArtifactSHA256: source.ArtifactSHA256,
			AndroidNetworkGeneration: source.AndroidNetworkGeneration, NetworkGeneration: source.NetworkGeneration, DNSEpoch: source.DNSEpoch,
			NetworkContextID: source.NetworkContextID, DNSContextID: source.DNSContextID},
		Rule: job.comparisonRule, Target: job.request.Target, DestinationIP: job.request.FixedDestinationIP,
		SelectedPath: selectedPath, Original: original.Result, Selected: selected.Result, HTTP: job.request.HTTP,
		StartedAtUnixMS: r.StartedUnixNS / 1_000_000, VerifiedAtUnixMS: r.EndedUnixNS / 1_000_000,
		ValidUntilUnixMS: min(job.retainUntil, r.EndedUnixNS/1_000_000+120_000, routePlanSnapshotValidUntil(job.installed.snapshot))}
	proof.IdentitySHA256, err = routing.FixedAddressComparisonIdentity(proof)
	if err != nil || routing.ValidateFixedAddressComparison(proof) != nil {
		return
	}
	job.comparison, job.comparisonAuthority = &proof, authority
	job.receipt.ComparisonIdentitySHA256 = proof.IdentitySHA256
}

// ReadRuntimeTargetComparisonJSON is a trusted in-process lookup, never a
// caller-supplied proof. It CASes the actual current authority and rejects old
// configuration, owner, DNS publication, synthetic addresses and lost jobs.
// A newer learning snapshot may keep the SAME source; it cannot renew validity.
func ReadRuntimeTargetComparisonJSON(expectedAuthority, identity string) (string, error) {
	if len(expectedAuthority) == 0 || len(expectedAuthority) > 4096 || !validTargetVerificationHash(identity) {
		return "", errRouteAuthorityReadStale
	}
	operations.Lock()
	defer operations.Unlock()
	now := time.Now().UnixMilli()
	current, err := temporaryTargetAuthorityLocked(now)
	if err != nil {
		return "", err
	}
	encoded, err := json.Marshal(current)
	if err != nil || string(encoded) != expectedAuthority {
		return "", errRouteAuthorityReadStale
	}
	for _, job := range targetVerifications.jobs {
		proof := job.comparison
		if proof == nil || proof.IdentitySHA256 != identity {
			continue
		}
		expected, live := job.comparisonAuthority, current
		expected.SnapshotIdentitySHA256, live.SnapshotIdentitySHA256 = "", ""
		expected.SnapshotGeneration, live.SnapshotGeneration = 0, 0
		address, ok := routing.PublicTargetAddress(proof.DestinationIP)
		mapperCurrent := targetComparisonMapperCurrent(job)
		if job == targetVerifications.active || now < proof.VerifiedAtUnixMS || now >= proof.ValidUntilUnixMS || now >= job.retainUntil ||
			expected != live || dnsCapture != job.capture || !mapperCurrent || !ok || job.isFakeIP(address) ||
			routing.ValidateFixedAddressComparison(*proof) != nil {
			return "", errRouteAuthorityReadStale
		}
		out, err := json.Marshal(proof)
		after, afterErr := temporaryTargetAuthorityLocked(time.Now().UnixMilli())
		if err != nil || afterErr != nil || after != current {
			return "", errRouteAuthorityReadStale
		}
		return string(out), nil
	}
	return "", errRouteAuthorityReadStale
}

func targetComparisonMapperCurrent(job *targetVerificationJob) bool {
	return job.mapper == nil && resolver.DefaultHostMapper == nil || job.mapper != nil && reflect.TypeOf(job.mapper).Comparable() && resolver.DefaultHostMapper == job.mapper
}
