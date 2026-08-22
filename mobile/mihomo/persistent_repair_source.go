package mihomo

import (
	"encoding/json"
	"time"

	"github.com/seanbao/netpilot/internal/routing"
	"github.com/seanbao/netpilot/internal/rulerepair"
)

// ReadRuntimePersistentRepairSourceJSON returns the exact retained original
// rule/provider projection of a completed comparison. It performs no recapture,
// rule mutation or grant renewal. Core still supplies independent permission
// and joins the original observation before offering any persistent preview.
func ReadRuntimePersistentRepairSourceJSON(expectedAuthority, comparisonIdentity string) (string, error) {
	if _, err := ReadRuntimeTargetComparisonJSON(expectedAuthority, comparisonIdentity); err != nil {
		return "", err
	}
	operations.Lock()
	defer operations.Unlock()
	now := time.Now().UnixMilli()
	current, err := temporaryTargetAuthorityLocked(now)
	encoded, encodeErr := json.Marshal(current)
	if err != nil || encodeErr != nil || string(encoded) != expectedAuthority {
		return "", errRouteAuthorityReadStale
	}
	for _, job := range targetVerifications.jobs {
		proof := job.comparison
		if proof == nil || proof.IdentitySHA256 != comparisonIdentity {
			continue
		}
		projection := job.ruleProjection
		address, public := routing.PublicTargetAddress(proof.DestinationIP)
		if projection == nil || !projection.native.Current() || now < proof.VerifiedAtUnixMS || now >= proof.ValidUntilUnixMS || now >= job.retainUntil ||
			job == targetVerifications.active || dnsCapture != job.capture || !targetComparisonMapperCurrent(job) || !public || job.isFakeIP(address) {
			return "", errRouteAuthorityReadStale
		}
		source := rulerepair.PersistentRepairSource{ComparisonIdentitySHA256: comparisonIdentity, SnapshotIdentitySHA256: projection.snapshot.Identity(),
			ValidUntilUnixMS: proof.ValidUntilUnixMS, Snapshot: projection.snapshot.Input()}
		if _, err := rulerepair.ValidatePersistentRepairSource(source, *proof); err != nil {
			return "", err
		}
		out, err := json.Marshal(source)
		after, afterErr := temporaryTargetAuthorityLocked(time.Now().UnixMilli())
		if err != nil || len(out) > rulerepair.MaxPersistentRepairSourceBytes || afterErr != nil || after != current || !projection.native.Current() || time.Now().UnixMilli() >= proof.ValidUntilUnixMS {
			return "", errRouteAuthorityReadStale
		}
		return string(out), nil
	}
	return "", errRouteAuthorityReadStale
}
