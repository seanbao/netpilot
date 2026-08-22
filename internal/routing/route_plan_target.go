package routing

import (
	"fmt"
	"strconv"
)

// RoutePlanTargetBinding identifies a previously admitted target. Epochs come
// from Core's persisted target leases, never from data-plane guesses.
type RoutePlanTargetBinding struct {
	Identity TargetIdentity `json:"identity"`
	Epoch    uint64         `json:"epoch"`
}

// RoutePlanLearningScope also accompanies the cold fallback plan. A cold
// attempt has no target lease yet; its scope and source plan still fence any
// later admission by Core. It cannot be assigned a newer lease by the Host.
type RoutePlanLearningScope struct {
	Scope          TargetEvidenceScope `json:"scope"`
	Epoch          uint64              `json:"epoch"`
	IdentitySHA256 string              `json:"identity_sha256"`
}

func NewRoutePlanLearningScope(scope TargetEvidenceScope, epoch uint64) (*RoutePlanLearningScope, error) {
	identity, err := TargetEvidenceScopeSHA256(scope)
	if err != nil || epoch == 0 {
		return nil, fmt.Errorf("%w: invalid learning scope", ErrRoutePlanSnapshotFence)
	}
	return &RoutePlanLearningScope{Scope: scope, Epoch: epoch, IdentitySHA256: identity}, nil
}

// RoutePlanDNSContextID binds resolver generations to the underlying network.
func RoutePlanDNSContextID(networkContextID string, dnsEpoch uint64) string {
	return networkContextID + ":dns:" + strconv.FormatUint(dnsEpoch, 10)
}

func RoutePlanTargetMatchKey(target TargetIdentity) (RouteMatchKey, error) {
	if err := ValidateTargetIdentity(target); err != nil {
		return RouteMatchKey{}, err
	}
	switch target.Kind {
	case TargetDomain:
		return RouteMatchKey{Kind: "DOMAIN", Value: target.Value}, nil
	case TargetIPv4:
		return RouteMatchKey{Kind: "IP-CIDR", Value: target.Value + "/32"}, nil
	case TargetIPv6:
		return RouteMatchKey{Kind: "IP-CIDR6", Value: target.Value + "/128"}, nil
	default:
		return RouteMatchKey{}, ErrInvalidTarget
	}
}

// RoutePlanTargetLookupKey is used to construct an immutable execution index.
// It includes the actual rule fingerprint: a target plan for MATCH cannot be
// reused after an explicit rule selects a different constraint.
func RoutePlanTargetLookupKey(fingerprint string, target TargetIdentity) (string, error) {
	if !validSHA256(fingerprint) {
		return "", ErrRoutePlanSnapshotFence
	}
	key, err := TargetIdentityKey(target)
	if err != nil {
		return "", err
	}
	return fingerprint + "\x00" + key, nil
}

func routePlanSnapshotRuleKey(entry RoutePlanSnapshotEntry) string {
	if entry.Target == nil {
		return "rule\x00" + entry.Constraint.MatchedRuleFingerprint
	}
	key, _ := RoutePlanTargetLookupKey(entry.Constraint.MatchedRuleFingerprint, entry.Target.Identity)
	return "target\x00" + key
}

func validateRoutePlanTargetBinding(entry RoutePlanSnapshotEntry) error {
	if entry.Target == nil {
		return nil
	}
	key, err := RoutePlanTargetMatchKey(entry.Target.Identity)
	if err != nil || entry.Target.Epoch == 0 || entry.Plan.MatchKey != key ||
		(entry.Constraint.Class != RuleConstraintFallback && entry.Constraint.Class != RuleConstraintAdaptive) {
		return fmt.Errorf("%w: target binding or match differs", ErrRoutePlanSnapshotFence)
	}
	return nil
}

func validateRoutePlanLearningScope(snapshot RoutePlanSnapshot) error {
	if snapshot.DefaultEntry.Target != nil {
		return fmt.Errorf("%w: default entry must not bind a target", ErrRoutePlanSnapshotFence)
	}
	if snapshot.LearningScope == nil {
		for _, entry := range snapshot.Entries {
			if entry.Target != nil {
				return fmt.Errorf("%w: target entry requires learning scope", ErrRoutePlanSnapshotFence)
			}
		}
		return nil
	}
	learning := snapshot.LearningScope
	expected, err := TargetEvidenceScopeSHA256(learning.Scope)
	if err != nil || learning.Epoch == 0 || learning.IdentitySHA256 != expected ||
		learning.Scope.Profile != snapshot.ProfileIdentity || learning.Scope.PathGraphSHA256 != snapshot.GraphSHA256 ||
		learning.Scope.PolicySHA256 != snapshot.PolicySHA256 || learning.Scope.NetworkContextID != snapshot.NetworkContextID ||
		learning.Scope.DNSContextID != RoutePlanDNSContextID(snapshot.NetworkContextID, snapshot.DNSEpoch) {
		return fmt.Errorf("%w: learning scope differs from snapshot", ErrRoutePlanSnapshotFence)
	}
	return nil
}

func cloneRoutePlanLearningScope(value *RoutePlanLearningScope) *RoutePlanLearningScope {
	if value == nil {
		return nil
	}
	clone := *value
	return &clone
}
