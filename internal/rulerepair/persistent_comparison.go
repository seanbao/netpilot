package rulerepair

import "github.com/seanbao/netpilot/internal/routing"

// PreviewPersistentRepairFromComparison preserves the ACTUAL native job and
// result identities. It does not invent per-path timestamps, synthetic grants
// or passive business failures from a diagnostic comparison. Core must first
// join that job to the retained original observation and current permission.
func PreviewPersistentRepairFromComparison(source PersistentRepairSource, proof routing.FixedAddressComparison, authority RepairAuthority, scope PersistentRepairScope, nowMS int64) (*PersistentRepairProposal, error) {
	s, err := ValidatePersistentRepairSource(source, proof)
	if err != nil {
		return nil, err
	}
	proof = clone(proof)
	if err := validatePersistentComparison(s, proof, authority, nowMS); err != nil {
		return nil, err
	}
	layer := "tls"
	if proof.HTTP != nil {
		layer = "http"
	}
	base := ProposalView{ProfileID: proof.Source.Profile.ID, ConfigurationRevision: proof.Source.ConfigurationRevision,
		Target: Target{Identity: proof.Target, Address: proof.DestinationIP}, Path: proof.Selected.Path,
		InsertBeforeIndex: int(proof.Rule.RuleIndex), InsertBeforeFingerprint: proof.Rule.RuleFingerprint,
		ComparisonIdentity: proof.IdentitySHA256, VerifiedLayer: layer}
	base.Identity = contentHash(struct{ Domain, Comparison string }{"netpilot-persistent-native-comparison-proposal-v1", proof.IdentitySHA256})
	base.FailureIdentity = contentHash(struct {
		Domain, Comparison string
		Failure            routing.TargetVerificationResult
	}{"netpilot-native-diagnostic-failure-v1", proof.IdentitySHA256, proof.Original})
	p, err := buildPersistentRepairPreview(s, base, scope, "native_fixed_address_comparison", nowMS, proof.VerifiedAtUnixMS, proof.ValidUntilUnixMS)
	if err != nil {
		return nil, err
	}
	p.revalidate = func(current *Snapshot, a RepairAuthority, now int64) error {
		return validatePersistentComparison(current, proof, a, now)
	}
	return p, nil
}

func validatePersistentComparison(s *Snapshot, proof routing.FixedAddressComparison, authority RepairAuthority, nowMS int64) error {
	if s == nil || routing.ValidateFixedAddressComparison(proof) != nil || !authority.Context.valid() || authority.Context.SnapshotIdentity != s.identity ||
		s.input.ProfileID != proof.Source.Profile.ID || s.input.ConfigurationRevision != proof.Source.ConfigurationRevision || s.input.ArtifactSHA256 != proof.Source.ArtifactSHA256 ||
		authority.Context.OwnerEpoch != proof.Source.OwnerEpoch || authority.Context.NetworkContextID != proof.DNSCapture.NetworkContextID || authority.Context.DNSContextID != proof.DNSCapture.DNSContextID ||
		proof.Rule.RuleSpace != "main" || !proof.Rule.RuleIndexKnown || uint64(proof.Rule.RuleIndex) >= uint64(len(s.input.Rules)) {
		return ErrFence
	}
	if nowMS < proof.VerifiedAtUnixMS || nowMS >= proof.ValidUntilUnixMS {
		return ErrExpired
	}
	row := s.input.Rules[proof.Rule.RuleIndex]
	if row.Fingerprint != proof.Rule.RuleFingerprint || row.Path != proof.Original.Path {
		return ErrFence
	}
	if !canRepair(s, FailureInput{Target: Target{Identity: proof.Target, Address: proof.DestinationIP}, RuleIndex: int(proof.Rule.RuleIndex)}, proof.Selected.Path, authority) {
		return ErrDenied
	}
	return nil
}
