package appservice

import (
	"context"
	"net/netip"
	"strings"

	"github.com/seanbao/netpilot/internal/model"
	"github.com/seanbao/netpilot/internal/routing"
)

type runtimeCatalogEventAuthority struct {
	TransferTrial *routing.RouteTransferTrial
	Context       routing.RouteColdTemplateContext
	Template      routing.RouteColdTemplate
	Constraint    routing.RuleConstraint
	Binding       routing.RouteTemplateBinding
}

func runtimeCatalogIssuedEntry(ctx context.Context, store *stateStore, config *model.RuntimeConfig, req RuntimeTargetReportRequest,
	learning *runtimeTargetLearningState, event RuntimeTargetEvent, target routing.TargetIdentity) (routing.RoutePlanSnapshotEntry, *runtimeCatalogEventAuthority, error) {
	reject := func() (routing.RoutePlanSnapshotEntry, *runtimeCatalogEventAuthority, error) {
		return routing.RoutePlanSnapshotEntry{}, nil, ErrRuntimeCatalogFence
	}
	if learning.CatalogIdentitySHA256 == "" || event.CatalogIdentitySHA256 != learning.CatalogIdentitySHA256 || !event.RuleIndexKnown ||
		event.ResolutionMode != "rule" || event.IdentityOmitted || runtimeCatalogLocalTarget(event, target) || runtimeCatalogControlOutcome(event) {
		return reject()
	}
	accepted, err := runtimeCatalogCurrentLocked(ctx, store, config, learning.CatalogIdentitySHA256)
	if err != nil {
		return routing.RoutePlanSnapshotEntry{}, nil, err
	}
	source := accepted.Publication
	if req.ExpectedOwnerEpoch != source.OwnerEpoch || event.OwnerEpoch != source.OwnerEpoch || req.ArtifactSHA256 != source.ArtifactSHA256 ||
		event.NativeEpoch != source.NativeEpoch || event.RuleRevision != source.RuleRevision || event.ProxyRevision != source.ProxyRevision {
		return reject()
	}
	scopeID, err := routing.TargetEvidenceScopeSHA256(learning.Snapshot.Scope)
	if err != nil || event.TargetScopeIdentity != scopeID || event.TargetScopeEpoch != learning.ScopeEpoch {
		return reject()
	}
	for i := len(store.runtimeCatalogIssued) - 1; i >= 0; i-- {
		ticket := store.runtimeCatalogIssued[i]
		if ticket.Result.CatalogIdentitySHA256 != accepted.Catalog.IdentitySHA256 || ticket.Result.SourceStateVersion.Generation != event.PlanGeneration ||
			ticket.Result.LearningScope.Scope != learning.Snapshot.Scope || ticket.Result.LearningScope.Epoch != learning.ScopeEpoch ||
			event.StartedUnixNS/1_000_000 < ticket.IssuedAtUnixMS || event.StartedUnixNS/1_000_000 >= ticket.ValidUntilUnixMS ||
			runtimeCatalogExcluded(ticket.Result.ExcludedBindings, event.RuleSpace, event.RuleIndex, event.RuleFingerprint) {
			continue
		}
		for _, template := range ticket.Result.Templates {
			if template.IdentitySHA256 != event.TemplateIdentitySHA256 || runtimeTargetPathName(template.OriginalPath) != event.OriginalAdapter ||
				event.StartedUnixNS/1_000_000 >= template.ValidUntilUnixMS {
				continue
			}
			constraint, err := runtimeCatalogConstraint(ticket.Context, event.RuleSpace, event.RuleIndex, event.RuleFingerprint, template.OriginalPath)
			if err != nil {
				continue
			}
			if constraint.Source == routing.RuleConstraintSourceImportedRule && event.ResolutionKind != "concrete_rule" ||
				constraint.Source == routing.RuleConstraintSourceProfileFallback && event.ResolutionKind != "profile_fallback" {
				continue
			}
			index := event.RuleIndex
			binding := routing.RouteTemplateBinding{TemplateIdentitySHA256: template.IdentitySHA256,
				CatalogIdentitySHA256: event.CatalogIdentitySHA256, RuleSpace: event.RuleSpace, RuleIndex: &index,
				RuleFingerprint: event.RuleFingerprint, OriginalPath: template.OriginalPath}
			if routing.ValidateRouteTemplateBinding(ticket.Context, template, constraint, binding) != nil {
				continue
			}
			plan, exists := ticket.ColdPlans[template.IdentitySHA256]
			if !exists {
				continue
			}
			var transferTrial *routing.RouteTransferTrial
			if event.TargetEpoch == 0 {
				if event.PlanIdentity != template.IdentitySHA256 {
					continue
				}
			} else {
				found := false
				for _, hot := range ticket.Result.TargetPlans {
					if hot.PlanIdentitySHA256 == event.PlanIdentity && hot.Binding.RuleSpace == event.RuleSpace && hot.Binding.RuleIndex != nil &&
						*hot.Binding.RuleIndex == index && hot.Binding.RuleFingerprint == event.RuleFingerprint && hot.Binding.OriginalPath == template.OriginalPath &&
						hot.Binding.TargetIdentity == target && hot.Binding.TargetEpoch == event.TargetEpoch &&
						event.StartedUnixNS/1_000_000 < hot.Plan.ValidUntilUnixMS {
						plan, found = hot.Plan, true
						transferTrial = hot.TransferTrial
						break
					}
				}
				if !found {
					continue
				}
			}
			for _, candidate := range plan.OrderedCandidates {
				if runtimeTargetPathName(candidate) == event.CandidateAdapter {
					if event.TransferTrialIdentitySHA256 != "" && (transferTrial == nil ||
						event.TransferTrialIdentitySHA256 != transferTrial.IdentitySHA256 || candidate != transferTrial.Candidate ||
						event.StartedUnixNS/1_000_000 < transferTrial.IssuedAtUnixMS || event.StartedUnixNS/1_000_000 >= transferTrial.ValidUntilUnixMS) {
						continue
					}
					if event.TransferTrialIdentitySHA256 == "" {
						transferTrial = nil
					}
					return routing.RoutePlanSnapshotEntry{Constraint: constraint, Plan: plan},
						&runtimeCatalogEventAuthority{Context: ticket.Context, Template: template, Constraint: constraint, Binding: binding, TransferTrial: transferTrial}, nil
				}
			}
		}
	}
	return reject()
}

func runtimeCatalogObserveBinding(bindings []routing.RouteObservedBinding, authority runtimeCatalogEventAuthority,
	snapshot routing.TargetEvidenceSnapshot, target routing.TargetIdentity) ([]routing.RouteObservedBinding, error) {
	index := *authority.Binding.RuleIndex
	binding := routing.RouteObservedBinding{CatalogIdentitySHA256: authority.Binding.CatalogIdentitySHA256,
		RuleSpace: authority.Binding.RuleSpace, RuleIndex: &index, RuleFingerprint: authority.Binding.RuleFingerprint,
		OriginalPath: authority.Binding.OriginalPath, ScopeIdentitySHA256: authority.Context.LearningScope.IdentitySHA256,
		ScopeEpoch: snapshot.ScopeEpoch, TargetIdentity: target, TargetEpoch: runtimeTargetLeaseEpoch(snapshot, target)}
	if err := routing.ValidateRouteObservedBinding(routing.RouteObservedBindingValidationInput{Context: authority.Context,
		Template: authority.Template, Constraint: authority.Constraint, Binding: binding,
		TargetLease: routing.RoutePlanTargetBinding{Identity: target, Epoch: binding.TargetEpoch}}); err != nil {
		return nil, err
	}
	key, err := routing.RouteObservedBindingSHA256(binding)
	if err != nil {
		return nil, err
	}
	for _, previous := range bindings {
		previousKey, err := routing.RouteObservedBindingSHA256(previous)
		if err != nil {
			return nil, err
		}
		if previousKey == key {
			return bindings, nil
		}
	}
	if len(bindings) >= routing.MaxRouteObservedBindings {
		return nil, ErrRuntimeCatalogCapacity
	}
	return append(bindings, binding), nil
}

// A generic ordinary-rule template cannot establish reachability to local
// services. Execution has the matching guard; a forged receipt cannot learn a
// proxy route around it. Fake-IP itself is excluded from address classification.
func runtimeCatalogLocalTarget(event RuntimeTargetEvent, target routing.TargetIdentity) bool {
	host := strings.ToLower(strings.TrimSuffix(target.Value, "."))
	if host == "localhost" || strings.HasSuffix(host, ".localhost") || strings.HasSuffix(host, ".local") {
		return true
	}
	values := []string{target.Value, event.DestinationIP}
	if !event.DestinationIsFakeIP {
		values = append(values, event.OriginalIP)
	}
	for _, value := range values {
		if address, err := netip.ParseAddr(value); err == nil {
			address = address.Unmap()
			if address.IsPrivate() || address.IsLoopback() || address.IsLinkLocalUnicast() || address.IsMulticast() || address.IsUnspecified() {
				return true
			}
		}
	}
	return false
}

func runtimeCatalogControlOutcome(event RuntimeTargetEvent) bool {
	for _, adapter := range append([]string{event.ActualAdapter}, event.AdapterChain...) {
		switch adapter {
		case "REJECT", "REJECT-DROP", "PASS", "COMPATIBLE":
			return true
		}
	}
	return false
}
