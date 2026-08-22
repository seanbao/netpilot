package routing

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"slices"
	"strings"
	"unicode"
)

// A guard is a restriction on evidence, not a new routing permission. Chains
// come from admitted transfer streams, in Mihomo's leaf-to-root order. The
// cohort remains the original trial even as its candidate samples arrive.
type RouteTransferPathGuard struct {
	SchemaVersion         uint32                   `json:"schema_version"`
	IdentitySHA256        string                   `json:"identity_sha256"`
	CohortIdentitySHA256  string                   `json:"cohort_identity_sha256"`
	BindingIdentitySHA256 string                   `json:"binding_identity_sha256"`
	CreatedAtUnixMS       int64                    `json:"created_at_unix_ms"`
	ValidUntilUnixMS      int64                    `json:"valid_until_unix_ms"`
	Paths                 []RouteTransferPathChain `json:"paths"`
}

type RouteTransferPathChain struct {
	Path         BoundPathRef `json:"path"`
	AdapterChain []string     `json:"adapter_chain"`
}

// Native can only retire an installed guard. This control fact is separate
// from socket failures, transfer samples and application completion evidence.
type RouteTransferPathRetirement struct {
	Guard            RouteTransferPathGuard `json:"guard"`
	Path             BoundPathRef           `json:"path"`
	ObservedChain    []string               `json:"observed_chain"`
	ObservedAtUnixMS int64                  `json:"observed_at_unix_ms"`
	Kind             string                 `json:"kind"`
}

func RouteTransferPathGuardSHA256(value RouteTransferPathGuard) string {
	value.IdentitySHA256 = ""
	data, _ := json.Marshal(value)
	sum := sha256.Sum256(append([]byte("netpilot/transfer-path-guard/v1\x00"), data...))
	return "sha256:" + hex.EncodeToString(sum[:])
}

func ValidateRouteTransferPathGuard(plan RouteCatalogTargetPlan) error {
	bad := errors.New("invalid route transfer path guard")
	g := plan.TransferPathGuard
	if g == nil {
		if plan.TransferTrial != nil || plan.Plan.ReasonCode == RoutePlanReasonTargetTransfer || plan.Plan.ReasonCode == RoutePlanReasonTransferBaselineRetained {
			return bad
		}
		return nil
	}
	binding, err := RouteObservedBindingSHA256(plan.Binding)
	if err != nil || g.SchemaVersion != 1 || g.IdentitySHA256 != RouteTransferPathGuardSHA256(*g) ||
		!validSHA256(g.CohortIdentitySHA256) || g.BindingIdentitySHA256 != binding ||
		plan.Binding.TargetIdentity.Protocol != TargetTCP || plan.Binding.TargetEpoch == 0 ||
		g.CreatedAtUnixMS <= 0 || g.ValidUntilUnixMS <= g.CreatedAtUnixMS || g.ValidUntilUnixMS-g.CreatedAtUnixMS > MaxTransferTrialLifetimeMS ||
		len(g.Paths) == 0 || len(g.Paths) > 2 {
		return bad
	}
	if plan.TransferTrial != nil && (plan.TransferTrial.IdentitySHA256 != g.CohortIdentitySHA256 ||
		plan.TransferTrial.IssuedAtUnixMS < g.CreatedAtUnixMS || plan.TransferTrial.ValidUntilUnixMS > g.ValidUntilUnixMS) {
		return bad
	}
	if (plan.Plan.ReasonCode == RoutePlanReasonTargetTransfer || plan.Plan.ReasonCode == RoutePlanReasonTransferBaselineRetained) && len(g.Paths) != 2 {
		return bad
	}
	seen := map[BoundPathRef]bool{}
	for _, p := range g.Paths {
		if seen[p.Path] || !slices.Contains(plan.Scope.Candidates, p.Path) || len(p.AdapterChain) == 0 || len(p.AdapterChain) > 8 {
			return bad
		}
		seen[p.Path] = true
		root := p.Path.Name
		if p.Path.Type == PathTypeDirect {
			root = "DIRECT"
		}
		if p.AdapterChain[len(p.AdapterChain)-1] != root {
			return bad
		}
		names := map[string]bool{}
		for _, name := range p.AdapterChain {
			if name == "" || len(name) > 256 || names[name] || strings.IndexFunc(name, unicode.IsControl) >= 0 || strings.Contains(name, "://") {
				return bad
			}
			names[name] = true
		}
	}
	if (plan.TransferTrial != nil || plan.Plan.ReasonCode == RoutePlanReasonTargetTransfer || plan.Plan.ReasonCode == RoutePlanReasonTransferBaselineRetained) && !seen[plan.Plan.Primary] {
		return bad
	}
	return nil
}
