package routing

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"slices"
)

// Limits bound executable capabilities, not the experimental policy's choice
// of sample counts. Core must qualify evidence before issuing a trial.
const MaxTransferTrialConnections uint32 = 8
const MaxTransferTrialConcurrent uint32 = 2
const MaxTransferTrialLifetimeMS int64 = 300_000

var ErrRouteTransferTrial = errors.New("invalid route transfer trial")

// A trial adds a finite alternative to a hot plan. Plan.Primary continues to
// describe the baseline used when the native flow budget is unavailable.
// Identity excludes publication generation: republishing cannot renew credit.
type RouteTransferTrial struct {
	SchemaVersion            uint32       `json:"schema_version"`
	IdentitySHA256           string       `json:"identity_sha256"`
	BindingIdentitySHA256    string       `json:"binding_identity_sha256"`
	Candidate                BoundPathRef `json:"candidate"`
	IssuedAtUnixMS           int64        `json:"issued_at_unix_ms"`
	ValidUntilUnixMS         int64        `json:"valid_until_unix_ms"`
	MaxNewConnections        uint32       `json:"max_new_connections"`
	MaxConcurrentConnections uint32       `json:"max_concurrent_connections"`
	DialTimeoutMS            uint32       `json:"dial_timeout_ms"`
}

func RouteTransferTrialIdentitySHA256(value RouteTransferTrial) string {
	value.IdentitySHA256 = ""
	data, _ := json.Marshal(value) // this value contains no fallible JSON fields
	digest := sha256.Sum256(append([]byte("netpilot/transfer-trial/v1\x00"), data...))
	return "sha256:" + hex.EncodeToString(digest[:])
}

// BuildRouteTransferTrial binds explicit Core budget decisions. It neither
// discovers a candidate nor treats low passive byte rates as path failure.
func BuildRouteTransferTrial(plan RouteCatalogTargetPlan, candidate BoundPathRef, now, until int64, total, concurrent, timeoutMS uint32) (RouteTransferTrial, error) {
	binding, err := RouteObservedBindingSHA256(plan.Binding)
	if err != nil {
		return RouteTransferTrial{}, err
	}
	trial := RouteTransferTrial{SchemaVersion: 1, BindingIdentitySHA256: binding, Candidate: candidate,
		IssuedAtUnixMS: now, ValidUntilUnixMS: until, MaxNewConnections: total, MaxConcurrentConnections: concurrent, DialTimeoutMS: timeoutMS}
	trial.IdentitySHA256 = RouteTransferTrialIdentitySHA256(trial)
	plan.TransferTrial = &trial
	if err := ValidateRouteTransferTrial(plan); err != nil {
		return RouteTransferTrial{}, err
	}
	return trial, nil
}

func ValidateRouteTransferTrial(plan RouteCatalogTargetPlan) error {
	trial := plan.TransferTrial
	if trial == nil {
		return nil
	}
	binding, err := RouteObservedBindingSHA256(plan.Binding)
	if err != nil || trial.SchemaVersion != 1 || trial.IdentitySHA256 != RouteTransferTrialIdentitySHA256(*trial) ||
		trial.BindingIdentitySHA256 != binding || plan.Binding.TargetEpoch == 0 || plan.Binding.TargetIdentity.Protocol != TargetTCP ||
		trial.IssuedAtUnixMS <= 0 || trial.ValidUntilUnixMS <= trial.IssuedAtUnixMS || trial.ValidUntilUnixMS-trial.IssuedAtUnixMS > MaxTransferTrialLifetimeMS ||
		trial.MaxNewConnections == 0 || trial.MaxNewConnections > MaxTransferTrialConnections ||
		trial.MaxConcurrentConnections == 0 || trial.MaxConcurrentConnections > MaxTransferTrialConcurrent || trial.MaxConcurrentConnections > trial.MaxNewConnections ||
		trial.DialTimeoutMS < 100 || trial.DialTimeoutMS > 5_000 ||
		plan.Constraint.EnforcementMode != RouteEnforcementEnforce || (plan.Constraint.Class != RuleConstraintAdaptive && plan.Constraint.Class != RuleConstraintFallback) ||
		trial.Candidate == plan.Plan.Primary || !slices.Contains(plan.Plan.OrderedCandidates, trial.Candidate) ||
		!slices.Contains(plan.Scope.Candidates, trial.Candidate) || slices.Contains(plan.Constraint.ForbiddenPaths, trial.Candidate) {
		return ErrRouteTransferTrial
	}
	return nil
}
