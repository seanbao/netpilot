package mihomo

import (
	"errors"
	"net/netip"
	"strconv"
	"strings"
	"time"

	"github.com/metacubex/mihomo/common/ruleauthority"
	"github.com/metacubex/mihomo/tunnel"
	"github.com/seanbao/netpilot/internal/routing"
)

type installedRouteCatalogExecution struct {
	source    ruleauthority.Source
	templates map[string]routing.RouteColdTemplate
	excluded  map[string]bool
	hot       map[string]routing.RouteCatalogTargetPlan
	trials    map[string]*nativeTransferTrialBudget
	guards    map[string]*nativeTransferPathBinding
}

func catalogExecutionRowKey(space string, index uint32, fingerprint, adapter string) string {
	return space + "\x00" + strconv.FormatUint(uint64(index), 10) + "\x00" + fingerprint + "\x00" + adapter
}

func catalogExecutionHotKey(space string, index uint32, fingerprint, adapter string, target routing.TargetIdentity) (string, error) {
	key, err := routing.TargetIdentityKey(target)
	if err != nil {
		return "", err
	}
	return catalogExecutionRowKey(space, index, fingerprint, adapter) + "\x00" + key, nil
}

// Called on the native control lane under operations. A Core snapshot cannot
// bind a catalog captured from another apply, owner, TUN or provider version.
func prepareInstalledRouteCatalogExecution(snapshot routing.RoutePlanSnapshot, ownerEpoch string) (*installedRouteCatalogExecution, error) {
	execution := snapshot.CatalogExecution
	if execution == nil {
		return nil, nil
	}
	owner := currentRouteAuthorityOwner.Load()
	if owner == nil || !owner.currentLocked() || owner.OwnerEpoch != ownerEpoch || execution.Source.OwnerEpoch != ownerEpoch || execution.Source.ArtifactSHA256 != owner.ArtifactSHA256 {
		return nil, ErrRoutePlanSnapshotOwner
	}
	catalog, err := tunnel.CurrentRouteAuthorityCatalog()
	if err != nil {
		return nil, err
	}
	source := ruleauthority.Source{NativeEpoch: execution.Source.NativeEpoch, RuleRevision: execution.Source.RuleRevision, ProxyRevision: execution.Source.ProxyRevision}
	if catalog.Source() != source || !catalog.Current() {
		return nil, errors.New("route catalog source changed before install")
	}
	installed := &installedRouteCatalogExecution{source: source, templates: make(map[string]routing.RouteColdTemplate), excluded: make(map[string]bool), hot: make(map[string]routing.RouteCatalogTargetPlan)}
	installed.trials = make(map[string]*nativeTransferTrialBudget)
	installed.guards = make(map[string]*nativeTransferPathBinding)
	if owner.transferTrials == nil {
		owner.transferTrials = transferTrialRegistryForOwner(owner)
	}
	for _, template := range execution.Templates {
		installed.templates[routePlanPathTag(template.OriginalPath)] = template
	}
	for _, binding := range execution.ExcludedBindings {
		installed.excluded[catalogExecutionRowKey(binding.RuleSpace, binding.RuleIndex, binding.RuleFingerprint, binding.ActualAdapter)] = true
	}
	for _, plan := range execution.TargetPlans {
		key, err := catalogExecutionHotKey(plan.Binding.RuleSpace, *plan.Binding.RuleIndex, plan.Binding.RuleFingerprint, routePlanPathTag(plan.Binding.OriginalPath), plan.Binding.TargetIdentity)
		if err != nil {
			return nil, err
		}
		installed.hot[key] = plan
		if execution.AutomaticRoutingState.GrantsAutomaticRouting() && plan.TransferPathGuard != nil && owner.transferTrials != nil {
			binding, err := owner.transferTrials.registerGuard(*plan.TransferPathGuard, time.Now())
			if err != nil {
				return nil, err
			}
			installed.guards[key] = binding
		}
		if execution.AutomaticRoutingState.GrantsAutomaticRouting() && plan.TransferTrial != nil && owner.transferTrials != nil {
			budget, err := owner.transferTrials.register(*plan.TransferTrial, time.Now().UnixMilli())
			if err != nil {
				return nil, err
			}
			if budget != nil {
				installed.trials[key] = budget
			}
		}
	}
	return installed, nil
}

func selectInstalledCatalogRoutePlan(installed *installedRoutePlanSnapshotState, resolution tunnel.RouteResolution, nowMS int64) tunnel.RouteResolutionSelection {
	decline := func(reason string) tunnel.RouteResolutionSelection {
		return tunnel.RouteResolutionSelection{DiagnosticReason: reason}
	}
	execution := installed.snapshot.CatalogExecution
	if execution == nil || execution.ValidUntilUnixMS <= nowMS {
		return decline("catalog_snapshot_expired")
	}
	owner := currentRouteAuthorityOwner.Load()
	if owner == nil || owner.OwnerEpoch != installed.ownerEpoch || resolution.AuthoritySource != installed.catalog.source {
		return decline("catalog_source_changed")
	}
	// Reject/control is observed from actual native match-time Unwrap. A group
	// containing a REJECT member is still usable when its actual result is a route.
	if resolution.MatchedAdapterDisposition != "route" {
		return decline("catalog_actual_outlet_not_route")
	}
	// Local-service reachability is a flow boundary, never a reason to explore
	// arbitrary external proxy paths using a shared cold template.
	if routeCatalogLocalDestination(resolution) {
		return decline("catalog_local_destination")
	}
	// A real unmatched DIRECT has no rule index or catalog row. Only its
	// private synchronous native matcher can admit a fixed MATCH instruction.
	unmatched := resolution.Kind == tunnel.RouteResolutionUnmatched && resolution.Mode == "rule" && !resolution.RuleIndexKnown && resolution.OriginalAdapter == "DIRECT"
	var row tunnel.RouteAuthorityRuleFacts
	if !unmatched {
		var ok bool
		row, ok = tunnel.LookupRouteAuthorityBinding(resolution)
		if !ok || row.Disposition != "route" {
			return decline("catalog_binding_unavailable")
		}
	}
	if selection, ok := selectInstalledFixedRouteOperation(installed, resolution, nowMS); ok {
		return selection
	}
	if unmatched {
		return decline("catalog_unmatched_original")
	}
	rowKey := catalogExecutionRowKey(row.RuleSpace, row.RuleIndex, row.RuleFingerprint, row.OriginalAdapter)
	if installed.catalog.excluded[rowKey] {
		selection := selectInstalledLegacyRoutePlan(installed, resolution)
		if selection.Enforce {
			// Explicit candidate overlays retain their independent plan identity.
			// Their delayed attempts still belong to this current native source.
			selection.NativeEpoch = installed.catalog.source.NativeEpoch
			selection.RuleRevision, selection.ProxyRevision = installed.catalog.source.RuleRevision, installed.catalog.source.ProxyRevision
			selection.RuleSpace, selection.RuleIndex, selection.RuleIndexKnown = row.RuleSpace, row.RuleIndex, true
			selection.ValidUntilUnixMS = min(selection.ValidUntilUnixMS, execution.ValidUntilUnixMS, routePlanSnapshotValidUntil(installed.snapshot))
		}
		return selection
	}
	if selection, ok := selectInstalledTemporaryTargetRoute(installed, resolution, row, nowMS); ok {
		return selection
	}
	if selection, ok := selectInstalledPersistentTargetRoute(installed, resolution, row, nowMS); ok {
		return selection
	}
	template, ok := installed.catalog.templates[row.OriginalAdapter]
	if !ok || template.ValidUntilUnixMS <= nowMS || !sameRoutePlanAdapter(routePlanPathTag(template.OriginalPath), resolution.OriginalAdapter) {
		return decline("catalog_template_unavailable")
	}
	if !execution.AutomaticRoutingState.GrantsAutomaticRouting() {
		// Observation custody is not permission to replace the outlet. Preserve
		// the real rule/source diagnostic, but decline before generic apply can
		// tag original traffic with legacy execution identities. The private
		// match witness supplies ordinary history's source independently.
		// Never consult a legacy hot choice or expose a trial/secondary.
		return tunnel.RouteResolutionSelection{ValidUntilUnixMS: min(execution.ValidUntilUnixMS, template.ValidUntilUnixMS),
			DiagnosticReason: "scope_grant_required", OwnerEpoch: installed.ownerEpoch,
			CatalogIdentitySHA256: execution.CatalogIdentitySHA256, TemplateIdentitySHA256: template.IdentitySHA256,
			RuleSpace: row.RuleSpace, RuleIndex: row.RuleIndex, RuleIndexKnown: true,
			NativeEpoch: installed.catalog.source.NativeEpoch, RuleRevision: installed.catalog.source.RuleRevision, ProxyRevision: installed.catalog.source.ProxyRevision}
	}
	ordered, secondary, delay, identity := template.OrderedCandidates, template.Secondary, template.HedgeDelayMS, template.IdentitySHA256
	validUntil := min(execution.ValidUntilUnixMS, template.ValidUntilUnixMS)
	reason, targetEpoch := "catalog_cold_template", uint64(0)
	var trialAdmission *nativeTransferTrialAdmission
	var pathAdmission *nativeTransferPathAdmission
	if target, err := routeResolutionTarget(resolution, nowMS); err == nil {
		key, keyErr := catalogExecutionHotKey(row.RuleSpace, row.RuleIndex, row.RuleFingerprint, row.OriginalAdapter, target.Identity)
		if hot, ok := installed.catalog.hot[key]; keyErr == nil && ok && hot.Plan.ValidUntilUnixMS > nowMS &&
			(hot.TransferPathGuard == nil || installed.catalog.guards[key].live(time.Now())) {
			if hot.TransferPathGuard != nil {
				pathAdmission = &nativeTransferPathAdmission{owner: owner, installed: installed, binding: installed.catalog.guards[key], hotKey: key, resolution: resolution}
			}
			ordered, secondary, delay, identity = hot.Plan.OrderedCandidates, hot.Plan.Secondary, hot.Plan.HedgeDelayMS, hot.PlanIdentitySHA256
			reason, targetEpoch = "catalog_target_plan", hot.Binding.TargetEpoch
			validUntil = min(validUntil, hot.Plan.ValidUntilUnixMS)
			if budget := installed.catalog.trials[key]; budget != nil && execution.EnforcementMode == routing.RouteEnforcementEnforce {
				trialAdmission = &nativeTransferTrialAdmission{budget: budget, owner: owner, hotKey: key, planIdentity: identity, generation: installed.snapshot.Generation, resolution: resolution}
			}
		}
	}
	if len(ordered) == 0 {
		return decline("catalog_candidates_missing")
	}
	selection := tunnel.RouteResolutionSelection{ValidUntilUnixMS: validUntil, DiagnosticReason: reason, OwnerEpoch: installed.ownerEpoch,
		CatalogIdentitySHA256: execution.CatalogIdentitySHA256, TemplateIdentitySHA256: template.IdentitySHA256,
		RuleSpace: row.RuleSpace, RuleIndex: row.RuleIndex, RuleIndexKnown: true, NativeEpoch: installed.catalog.source.NativeEpoch,
		RuleRevision: installed.catalog.source.RuleRevision, ProxyRevision: installed.catalog.source.ProxyRevision,
		TargetScopeIdentity: template.ScopeIdentitySHA256, TargetScopeEpoch: template.ScopeEpoch, TargetEpoch: targetEpoch,
		Adapter: routePlanPathTag(ordered[0]), Enforce: execution.EnforcementMode == routing.RouteEnforcementEnforce,
		PlanIdentitySHA256: identity, SnapshotGeneration: installed.snapshot.Generation}
	if pathAdmission != nil && selection.Enforce {
		selection.TransferPathAdmission = pathAdmission
	}
	if trialAdmission != nil {
		selection.TransferTrialAdmission = trialAdmission
	}
	if selection.Enforce && secondary != nil {
		selection.SecondaryAdapter, selection.HedgeDelayMS = routePlanPathTag(*secondary), delay
		for _, path := range ordered[2:] {
			selection.FallbackAdapters = append(selection.FallbackAdapters, routePlanPathTag(path))
		}
	}
	return selection
}

// Fake-IP provenance describes the original inbound address, not a later real
// DNS result. A known local destination must keep the original route.
func routeCatalogLocalDestination(resolution tunnel.RouteResolution) bool {
	host := strings.ToLower(strings.TrimSuffix(resolution.Host, "."))
	if host == "localhost" || strings.HasSuffix(host, ".localhost") || strings.HasSuffix(host, ".local") {
		return true
	}
	values := []string{resolution.Host, resolution.DestinationIP}
	if !resolution.DestinationIsFakeIP {
		values = append(values, resolution.OriginalDestinationIP)
	}
	for _, value := range values {
		if address, err := netip.ParseAddr(value); err == nil {
			address = address.Unmap()
			if !address.IsGlobalUnicast() || address.IsPrivate() || address.IsLoopback() || address.IsLinkLocalUnicast() {
				return true
			}
		}
	}
	return false
}
