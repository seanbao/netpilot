package routing

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
)

func CanonicalRoutePlanBytes(plan RoutePlan) ([]byte, error) {
	if err := validateRoutePlanShape(plan); err != nil {
		return nil, err
	}
	encoded, err := json.Marshal(plan)
	if err != nil {
		return nil, fmt.Errorf("%w: canonical encode: %v", ErrInvalidRoutePlan, err)
	}
	if len(encoded) == 0 || len(encoded) > MaxRoutePlanBytes {
		return nil, fmt.Errorf("%w: canonical payload exceeds %d bytes", ErrInvalidRoutePlan, MaxRoutePlanBytes)
	}
	return encoded, nil
}

func RoutePlanSHA256(plan RoutePlan) (string, error) {
	encoded, err := CanonicalRoutePlanBytes(plan)
	if err != nil {
		return "", err
	}
	digest := sha256.Sum256(encoded)
	return "sha256:" + hex.EncodeToString(digest[:]), nil
}

func validateRoutePlanShape(plan RoutePlan) error {
	if plan.SchemaVersion != RoutePlanSchemaVersion || plan.Generation == 0 || plan.GraphGeneration == 0 ||
		!validSHA256(plan.GraphSHA256) || !validSHA256(plan.PolicySHA256) ||
		plan.NetworkContextID == "" || !validRouteMatchKey(plan.MatchKey) ||
		plan.ValidUntilUnixMS <= 0 || plan.ConfidenceBPS > PolicyWeightScale {
		return fmt.Errorf("%w: identity, match, time, or confidence is invalid", ErrInvalidRoutePlan)
	}
	if len(plan.OrderedCandidates) == 0 || len(plan.OrderedCandidates) > MaxRoutePlanCandidates ||
		int(plan.EligibleCandidateCount) < len(plan.OrderedCandidates) ||
		plan.EligibleCandidateCount > MaxPolicyPaths {
		return fmt.Errorf("%w: candidate capacity is invalid", ErrInvalidRoutePlan)
	}
	seen := make(map[string]struct{}, len(plan.OrderedCandidates))
	for _, path := range plan.OrderedCandidates {
		if !validPathTypeAndName(path.Type, path.Name) || path.GraphGeneration != plan.GraphGeneration {
			return fmt.Errorf("%w: candidate shape or generation is invalid", ErrInvalidRoutePlan)
		}
		key := boundPathKey(path)
		if _, duplicate := seen[key]; duplicate {
			return fmt.Errorf("%w: duplicate candidate", ErrInvalidRoutePlan)
		}
		seen[key] = struct{}{}
	}
	if plan.Primary != plan.OrderedCandidates[0] {
		return fmt.Errorf("%w: primary is not the first ordered candidate", ErrInvalidRoutePlan)
	}
	if plan.Secondary == nil {
		if plan.HedgeDelayMS != 0 {
			return fmt.Errorf("%w: hedge delay exists without secondary", ErrInvalidRoutePlan)
		}
	} else if len(plan.OrderedCandidates) < 2 || *plan.Secondary != plan.OrderedCandidates[1] ||
		plan.HedgeDelayMS == 0 || plan.HedgeDelayMS > 2_000 {
		return fmt.Errorf("%w: secondary or hedge delay is inconsistent", ErrInvalidRoutePlan)
	}
	switch plan.ReasonCode {
	case RoutePlanReasonFixedPath, RoutePlanReasonOnlyEligible, RoutePlanReasonWeightedScore,
		RoutePlanReasonShortExploration, RoutePlanReasonPostHelloReply, RoutePlanReasonInteractionHistory, RoutePlanReasonPreferenceTieBreak, RoutePlanReasonPreviousHysteresis, RoutePlanReasonOriginalPreferred, RoutePlanReasonTargetTransfer, RoutePlanReasonTransferConsistency, RoutePlanReasonTransferBaselineRetained, RoutePlanReasonTransferTrial, RoutePlanReasonTransferCollection, RoutePlanReasonTransferTrialEnded:
		return nil
	default:
		return fmt.Errorf("%w: reason code is invalid", ErrInvalidRoutePlan)
	}
}
