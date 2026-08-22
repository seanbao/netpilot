package rulerepair

import "github.com/seanbao/netpilot/internal/routing"

// The control lane binds the compact execution projection to actual original
// definitions. It performs no I/O; the native owner must retain and revalidate
// its rule/provider objects. Per-flow matching never hashes or decodes records.
type PreparedPersistentExecution struct {
	execution routing.PersistentTargetRouteExecution
	snapshot  *Snapshot
	predicate Predicate
}

func PersistentRepairSourceBinding(s *Snapshot) string { return persistentSourceBinding(s) }

func PreparePersistentExecution(s *Snapshot, execution routing.PersistentTargetRouteExecution) (*PreparedPersistentExecution, error) {
	if s == nil || routing.ValidatePersistentTargetRouteExecution(execution) != nil || persistentSourceBinding(s) != execution.SourceBindingSHA256 ||
		s.input.ProfileID != execution.Authority.Source.Profile.ID || s.input.ConfigurationRevision != execution.Authority.Source.ConfigurationRevision ||
		s.input.ArtifactSHA256 != execution.Authority.Source.ArtifactSHA256 || uint64(execution.Authority.Rule.RuleIndex) >= uint64(len(s.input.Rules)) {
		return nil, ErrFence
	}
	rule := s.input.Rules[execution.Authority.Rule.RuleIndex]
	original := execution.Authority.Rule.OriginalPath.Name
	if execution.Authority.Rule.OriginalPath.Type == routing.PathTypeDirect {
		original = "DIRECT"
	}
	if rule.Fingerprint != execution.Authority.Rule.RuleFingerprint || rule.Path != original || rule.Disposition != "route" {
		return nil, ErrDenied
	}
	base := Target{Identity: execution.VerifiedTarget, Address: execution.VerifiedAddress}
	predicate, err := scopePredicate(s, execution.Scope, base)
	if err != nil {
		return nil, err
	}
	return &PreparedPersistentExecution{execution: clone(execution), snapshot: s, predicate: predicate}, nil
}

func (p *PreparedPersistentExecution) Match(input PersistentRepairMatchInput) (Truth, error) {
	if p == nil || p.snapshot == nil {
		return Unknown, ErrInput
	}
	e := p.execution
	if input.Target.NowUnixMS < e.IssuedAtUnixMS || input.Target.NowUnixMS >= e.ValidUntilUnixMS ||
		!input.Authority.Context.valid() || input.Authority.Context.SnapshotIdentity != p.snapshot.identity || input.Authority.Context.OwnerEpoch != e.Authority.Source.OwnerEpoch {
		return Unknown, ErrFence
	}
	if input.RuleIndex != int(e.Authority.Rule.RuleIndex) || input.RuleFingerprint != e.Authority.Rule.RuleFingerprint {
		return DoesNotMatch, nil
	}
	if input.OriginalPath != p.snapshot.input.Rules[input.RuleIndex].Path {
		return Unknown, ErrFence
	}
	if input.ActualAddressIsFake {
		return DoesNotMatch, nil
	}
	if _, public := routing.PublicTargetAddress(input.Target.DestinationIP); !public {
		return DoesNotMatch, nil
	}
	normalized, err := routing.NormalizeTarget(input.Target)
	if err != nil {
		return Unknown, err
	}
	target := Target{Identity: normalized.Identity, Address: input.Target.DestinationIP}
	path := e.SelectedPath.Name
	if e.SelectedPath.Type == routing.PathTypeDirect {
		path = "DIRECT"
	}
	if !target.valid() || localRepairDomain(target.Identity.Value) || !canRepair(p.snapshot, FailureInput{Target: target, RuleIndex: input.RuleIndex}, path, input.Authority) {
		return DoesNotMatch, nil
	}
	return p.snapshot.evaluate(p.predicate, target), nil
}
