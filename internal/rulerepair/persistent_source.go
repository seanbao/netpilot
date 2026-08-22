package rulerepair

import "github.com/seanbao/netpilot/internal/routing"

// This projection is an internal native-to-Core read, not an editable draft.
// Its source has already been retained by the actual completed comparison job.
// The native port must recheck its private rule/provider handles and owner;
// validating this structure alone never establishes that authority.
type PersistentRepairSource struct {
	ComparisonIdentitySHA256 string        `json:"comparison_identity_sha256"`
	SnapshotIdentitySHA256   string        `json:"snapshot_identity_sha256"`
	ValidUntilUnixMS         int64         `json:"valid_until_unix_ms"`
	Snapshot                 SnapshotInput `json:"snapshot"`
}

const MaxPersistentRepairSourceBytes = 8 * 1024 * 1024

func ValidatePersistentRepairSource(source PersistentRepairSource, proof routing.FixedAddressComparison) (*Snapshot, error) {
	// CapturedRulesRevision identifies the full rule-inspection snapshot;
	// proof.Source.RuleRevision identifies the route catalog. These are different
	// digest domains. Their association is owned by the retained native job and
	// its private Current() checks, not an equality between unrelated hashes.
	if routing.ValidateFixedAddressComparison(proof) != nil || source.ComparisonIdentitySHA256 != proof.IdentitySHA256 ||
		source.ValidUntilUnixMS != proof.ValidUntilUnixMS || source.Snapshot.ProfileID != proof.Source.Profile.ID ||
		source.Snapshot.ConfigurationRevision != proof.Source.ConfigurationRevision || source.Snapshot.ArtifactSHA256 != proof.Source.ArtifactSHA256 ||
		proof.Rule.RuleSpace != "main" || !proof.Rule.RuleIndexKnown {
		return nil, ErrFence
	}
	s, err := FreezeSnapshot(source.Snapshot)
	if err != nil || s.Identity() != source.SnapshotIdentitySHA256 || uint64(proof.Rule.RuleIndex) >= uint64(len(source.Snapshot.Rules)) {
		return nil, ErrFence
	}
	r := source.Snapshot.Rules[proof.Rule.RuleIndex]
	if r.Fingerprint != proof.Rule.RuleFingerprint || r.Path != proof.Original.Path || r.Disposition != "route" ||
		s.evaluate(r.Predicate, Target{Identity: proof.Target, Address: proof.DestinationIP}) != Matches {
		return nil, ErrUnsupported
	}
	return s, nil
}
