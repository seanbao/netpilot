package routing

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"reflect"
	"slices"
	"sort"
	"strconv"
)

// AutomaticRoutingState describes the migration boundary, not a routing grant.
// Neither a legacy/missing state nor an old all_rules policy can authorize an
// automatic exit change. A future grant must have its own verified scope and
// lifetime; this compatibility marker deliberately has no enabled state.
type AutomaticRoutingState string

const (
	AutomaticRoutingLegacy            AutomaticRoutingState = "legacy"
	AutomaticRoutingMigrationRequired AutomaticRoutingState = "migration_required"
)

func (AutomaticRoutingState) GrantsAutomaticRouting() bool { return false }

func validAutomaticRoutingState(state AutomaticRoutingState) bool {
	return state == "" || state == AutomaticRoutingLegacy || state == AutomaticRoutingMigrationRequired
}

// RouteCatalogExecution is the bounded data-plane projection of an admitted
// catalog. Native already retains the actual catalog, so rules/providers are
// not copied into every 1 MiB RoutePlanSnapshot.
type RouteCatalogExecution struct {
	FixedRouteOperations   *FixedRouteOperationCollection   `json:"fixed_route_operations,omitempty"`
	AutomaticRoutingState  AutomaticRoutingState            `json:"automatic_routing_state,omitempty"`
	PersistentTargetRoutes *PersistentTargetRouteCollection `json:"persistent_target_routes,omitempty"`
	// Independent of learning epochs; even an empty collection carries the
	// revocation fence in the same atomic publication as automatic decisions.
	TemporaryTargetRoutes *TemporaryTargetRouteCollection `json:"temporary_target_routes,omitempty"`
	EnforcementMode       RouteEnforcementMode            `json:"enforcement_mode"`
	ValidUntilUnixMS      int64                           `json:"valid_until_unix_ms"`
	CatalogIdentitySHA256 string                          `json:"catalog_identity_sha256"`
	Source                RouteCatalogSource              `json:"source"`
	Templates             []RouteColdTemplate             `json:"templates"`
	ExcludedBindings      []RouteCatalogExcludedBinding   `json:"excluded_bindings"`
	TargetPlans           []RouteCatalogTargetPlan        `json:"target_plans"`
}

type RouteCatalogExcludedBinding struct {
	RuleSpace       string `json:"rule_space"`
	RuleIndex       uint32 `json:"rule_index"`
	RuleFingerprint string `json:"rule_fingerprint"`
	ActualAdapter   string `json:"actual_adapter"`
	ReasonCode      string `json:"reason_code"`
}

type RouteCatalogTargetPlan struct {
	TransferPathGuard  *RouteTransferPathGuard `json:"transfer_path_guard,omitempty"`
	TransferTrial      *RouteTransferTrial     `json:"transfer_trial,omitempty"`
	Binding            RouteObservedBinding    `json:"binding"`
	Constraint         RuleConstraint          `json:"constraint"`
	Scope              CandidateScope          `json:"candidate_scope"`
	Plan               RoutePlan               `json:"plan"`
	PlanIdentitySHA256 string                  `json:"plan_identity_sha256"`
}

func RouteCatalogTargetPlanIdentitySHA256(plan RouteCatalogTargetPlan) (string, error) {
	plan.PlanIdentitySHA256 = ""
	encoded, err := json.Marshal(plan)
	if err != nil {
		return "", err
	}
	digest := sha256.Sum256(append([]byte("netpilot/catalog-target-plan/v1\x00"), encoded...))
	return "sha256:" + hex.EncodeToString(digest[:]), nil
}

func RoutePlanSnapshotPlanCount(snapshot RoutePlanSnapshot) int {
	count := len(snapshot.Entries)
	if !snapshot.DefaultEntryAbsent {
		count++
	}
	if execution := snapshot.CatalogExecution; execution != nil {
		if execution.FixedRouteOperations != nil {
			count += len(execution.FixedRouteOperations.Entries)
		}
		if execution.PersistentTargetRoutes != nil {
			count += len(execution.PersistentTargetRoutes.Entries)
		}
		count += len(execution.Templates) + len(execution.TargetPlans)
		if execution.TemporaryTargetRoutes != nil {
			count += len(execution.TemporaryTargetRoutes.Entries)
		}
	}
	return count
}

// BuildRouteCatalogOnlySnapshot represents all actual rule decisions through
// their native catalog binding. Missing or REJECT MATCH is not replaced by a
// fabricated DIRECT fallback. Empty plans remain a valid bounded observation
// of an unchanged native policy, with no new route permission.
func BuildRouteCatalogOnlySnapshot(input RoutePlanSnapshotBuildInput, catalog RouteCatalog, execution RouteCatalogExecution) (RoutePlanSnapshot, error) {
	if !reflect.DeepEqual(input.DefaultEntry, RoutePlanSnapshotEntry{}) || input.Policy.AdaptiveScope != AdaptiveScopeAllRules || input.Generation == 0 || input.LearningScope == nil {
		return RoutePlanSnapshot{}, ErrRoutePlanSnapshotFence
	}
	if err := ValidateCanonicalPolicySpec(input.Graph, input.Policy); err != nil {
		return RoutePlanSnapshot{}, err
	}
	graphID, err := PathGraphSHA256(input.Graph)
	if err != nil {
		return RoutePlanSnapshot{}, err
	}
	policyID, err := CanonicalPolicySHA256(input.Policy)
	if err != nil {
		return RoutePlanSnapshot{}, err
	}
	if !validNetworkContext(input.Network) || input.Network.ProfileContentSHA256 != input.Graph.ProfileIdentity.ContentSHA256 || input.Network.PolicySHA256 != policyID || execution.EnforcementMode != input.Policy.EnforcementMode {
		return RoutePlanSnapshot{}, ErrRoutePlanSnapshotFence
	}
	if err := validatePersistentTargetSnapshotPolicy(input.Graph, input.Policy, input.Network, execution.PersistentTargetRoutes); err != nil {
		return RoutePlanSnapshot{}, err
	}
	if err := validateFixedRouteSnapshotPolicy(input.Graph, input.Network, execution.FixedRouteOperations); err != nil {
		return RoutePlanSnapshot{}, err
	}
	if err := validateTemporaryTargetSnapshotPolicy(input.Graph, input.Policy, input.Network, execution.TemporaryTargetRoutes); err != nil {
		return RoutePlanSnapshot{}, err
	}
	if len(input.Entries) > MaxRoutePlanSnapshotInputPlans {
		return RoutePlanSnapshot{}, ErrRoutePlanSnapshotCapacity
	}
	entries := make([]RoutePlanSnapshotEntry, 0, len(input.Entries))
	for _, entry := range input.Entries {
		policy := input.Policy
		if entry.BuildPolicy != nil {
			policy = clonePreparedPolicy(*entry.BuildPolicy)
		}
		if policy.EnforcementMode != input.Policy.EnforcementMode {
			return RoutePlanSnapshot{}, ErrRoutePlanSnapshotFence
		}
		entryPolicyID, err := CanonicalPolicySHA256(policy)
		if err != nil {
			return RoutePlanSnapshot{}, err
		}
		network := input.Network
		network.PolicySHA256 = entryPolicyID
		prepared, err := prepareRoutePlanSnapshotEntry(input.Graph, policy, network, input.Generation, graphID, entryPolicyID, entry)
		if err != nil {
			return RoutePlanSnapshot{}, err
		}
		entries = append(entries, prepared)
	}
	sort.Slice(entries, func(i, j int) bool {
		return routePlanSnapshotEntryKey(entries[i]) < routePlanSnapshotEntryKey(entries[j])
	})
	snapshot := RoutePlanSnapshot{DefaultEntryAbsent: true, LearningScope: cloneRoutePlanLearningScope(input.LearningScope), DNSEpoch: input.Network.DNSEpoch,
		AndroidNetworkGeneration: input.Network.AndroidNetworkGeneration, Entries: entries, Generation: input.Generation, GraphGeneration: input.Graph.Generation, GraphSHA256: graphID,
		NetworkContextID: input.Network.OpaqueID, NetworkGeneration: input.Network.Generation, PolicySHA256: policyID, ProfileIdentity: input.Graph.ProfileIdentity,
		SchemaVersion: RoutePlanSnapshotSchemaVersion, SourcePlanCount: uint32(len(entries))}
	return attachRouteCatalogExecution(snapshot, catalog, execution)
}

// AttachRouteCatalogExecution publishes one atomic bounded snapshot. It never
// truncates the catalog projection, exclusions or actually observed hot pairs.
// The full catalog remains a Core-side validation input; native already owns
// those structural facts under Source and independently rechecks them.
func AttachRouteCatalogExecution(snapshot RoutePlanSnapshot, catalog RouteCatalog, execution RouteCatalogExecution) (RoutePlanSnapshot, error) {
	if snapshot.CatalogExecution != nil {
		return RoutePlanSnapshot{}, ErrRoutePlanSnapshotFence
	}
	if _, err := CanonicalRoutePlanSnapshotBytes(snapshot); err != nil {
		return RoutePlanSnapshot{}, err
	}
	return attachRouteCatalogExecution(snapshot, catalog, execution)
}

func attachRouteCatalogExecution(snapshot RoutePlanSnapshot, catalog RouteCatalog, execution RouteCatalogExecution) (RoutePlanSnapshot, error) {
	if _, err := CanonicalRouteCatalogBytes(catalog); err != nil {
		return RoutePlanSnapshot{}, err
	}
	if catalog.IdentitySHA256 != execution.CatalogIdentitySHA256 || catalog.Source != execution.Source {
		return RoutePlanSnapshot{}, ErrRouteCatalogFence
	}
	// All exclusions must name an actual captured binding. No inferred wildcard
	// or guessed rule position can fence an unrelated flow.
	rows := make(map[string]RouteCatalogRule, len(catalog.Rules))
	for _, row := range catalog.Rules {
		rows[routeCatalogExecutionRowKey(row.RuleSpace, row.RuleIndex, row.RuleFingerprint, row.ActualAdapter)] = row
	}
	for _, excluded := range execution.ExcludedBindings {
		if _, ok := rows[routeCatalogExecutionRowKey(excluded.RuleSpace, excluded.RuleIndex, excluded.RuleFingerprint, excluded.ActualAdapter)]; !ok {
			return RoutePlanSnapshot{}, ErrRouteCatalogFence
		}
	}
	for _, hot := range execution.TargetPlans {
		if hot.Binding.RuleIndex == nil {
			return RoutePlanSnapshot{}, ErrRouteCatalogFence
		}
		row, exists := rows[routeCatalogExecutionRowKey(hot.Binding.RuleSpace, *hot.Binding.RuleIndex, hot.Binding.RuleFingerprint, routeCatalogPathAdapter(hot.Binding.OriginalPath))]
		if !exists || !routeCatalogRuleBindable(row) || *row.OriginalPath != hot.Binding.OriginalPath {
			return RoutePlanSnapshot{}, ErrRouteCatalogFence
		}
	}
	if persistent := execution.PersistentTargetRoutes; persistent != nil {
		for _, entry := range persistent.Entries {
			binding := entry.Authority.Rule
			row, exists := rows[routeCatalogExecutionRowKey(binding.RuleSpace, binding.RuleIndex, binding.RuleFingerprint, routeCatalogPathAdapter(binding.OriginalPath))]
			if !exists || !routeCatalogRuleBindable(row) || *row.OriginalPath != binding.OriginalPath || row.ResolutionKind != binding.ResolutionKind {
				return RoutePlanSnapshot{}, ErrPersistentTargetRoute
			}
		}
	}
	if temporary := execution.TemporaryTargetRoutes; temporary != nil {
		for _, entry := range temporary.Entries {
			binding := entry.Record.Authority.Rule
			row, exists := rows[routeCatalogExecutionRowKey(binding.RuleSpace, binding.RuleIndex, binding.RuleFingerprint, routeCatalogPathAdapter(binding.OriginalPath))]
			if !exists || !routeCatalogRuleBindable(row) || *row.OriginalPath != binding.OriginalPath || row.ResolutionKind != binding.ResolutionKind {
				return RoutePlanSnapshot{}, ErrTemporaryTargetRouteFence
			}
		}
	}
	owned := CloneRouteCatalogExecution(execution)
	sort.Slice(owned.Templates, func(i, j int) bool {
		return boundPathKey(owned.Templates[i].OriginalPath) < boundPathKey(owned.Templates[j].OriginalPath)
	})
	sort.Slice(owned.ExcludedBindings, func(i, j int) bool {
		return routeCatalogExcludedKey(owned.ExcludedBindings[i]) < routeCatalogExcludedKey(owned.ExcludedBindings[j])
	})
	sort.Slice(owned.TargetPlans, func(i, j int) bool {
		a, _ := RouteObservedBindingSHA256(owned.TargetPlans[i].Binding)
		b, _ := RouteObservedBindingSHA256(owned.TargetPlans[j].Binding)
		return a < b
	})
	if owned.PersistentTargetRoutes != nil {
		snapshot.SourcePlanCount += uint32(len(owned.PersistentTargetRoutes.Entries))
	}
	if owned.FixedRouteOperations != nil {
		snapshot.SourcePlanCount += uint32(len(owned.FixedRouteOperations.Entries))
	}
	snapshot.CatalogExecution = &owned
	snapshot.SourcePlanCount += uint32(len(owned.Templates) + len(owned.TargetPlans))
	if owned.TemporaryTargetRoutes != nil {
		snapshot.SourcePlanCount += uint32(len(owned.TemporaryTargetRoutes.Entries))
	}
	// This exact value has just been hashed and encoded. Check its final
	// shape and the actual encoded size before it leaves the builder.
	snapshot, encoded, err := finalizeRoutePlanSnapshot(snapshot)
	if err != nil {
		return RoutePlanSnapshot{}, err
	}
	if err := validateRoutePlanSnapshotShape(snapshot); err != nil {
		return RoutePlanSnapshot{}, err
	}
	if len(encoded) == 0 || len(encoded) > MaxRoutePlanSnapshotBytes {
		return RoutePlanSnapshot{}, fmt.Errorf("%w: canonical payload exceeds %d bytes", ErrRoutePlanSnapshotCapacity, MaxRoutePlanSnapshotBytes)
	}
	return snapshot, nil
}

func routeCatalogPathAdapter(path BoundPathRef) string {
	if path.Type == PathTypeDirect {
		return "DIRECT"
	}
	return path.Name
}

func routeCatalogExecutionRowKey(space string, index uint32, fingerprint, adapter string) string {
	return space + "\x00" + strconv.FormatUint(uint64(index), 10) + "\x00" + fingerprint + "\x00" + adapter
}

func routeCatalogExcludedKey(value RouteCatalogExcludedBinding) string {
	return routeCatalogExecutionRowKey(value.RuleSpace, value.RuleIndex, value.RuleFingerprint, value.ActualAdapter)
}

func validateRouteCatalogExecutionShape(snapshot RoutePlanSnapshot) error {
	execution := snapshot.CatalogExecution
	if execution == nil {
		return nil
	}
	if err := ValidateRouteCatalogSource(execution.Source); err != nil {
		return err
	}
	if !validSHA256(execution.CatalogIdentitySHA256) || execution.Source.Profile != snapshot.ProfileIdentity || snapshot.LearningScope == nil || execution.ValidUntilUnixMS <= 0 ||
		!validAutomaticRoutingState(execution.AutomaticRoutingState) ||
		(execution.EnforcementMode != RouteEnforcementEnforce && execution.EnforcementMode != RouteEnforcementObserve) ||
		execution.Source.ConfigurationRevision != snapshot.LearningScope.Scope.ConfigurationRevision ||
		execution.Templates == nil || execution.ExcludedBindings == nil || execution.TargetPlans == nil ||
		len(execution.Templates) > MaxRouteColdTemplates || len(execution.ExcludedBindings) > MaxRouteCatalogBindings || len(execution.TargetPlans) > MaxRouteObservedBindings {
		return fmt.Errorf("%w: catalog execution identity or capacity differs", ErrRoutePlanSnapshotFence)
	}
	templates := make(map[BoundPathRef]RouteColdTemplate, len(execution.Templates))
	previous := ""
	for _, template := range execution.Templates {
		if _, err := CanonicalRouteColdTemplateBytes(template); err != nil {
			return err
		}
		key := boundPathKey(template.OriginalPath)
		if key <= previous || template.ValidUntilUnixMS < execution.ValidUntilUnixMS || template.CatalogIdentitySHA256 != execution.CatalogIdentitySHA256 || template.Profile != snapshot.ProfileIdentity ||
			template.Generation != snapshot.Generation || template.GraphGeneration != snapshot.GraphGeneration || template.GraphSHA256 != snapshot.GraphSHA256 ||
			template.PolicySHA256 != snapshot.PolicySHA256 || template.NetworkContextID != snapshot.NetworkContextID || template.NetworkGeneration != snapshot.NetworkGeneration ||
			template.DNSEpoch != snapshot.DNSEpoch || template.ScopeIdentitySHA256 != snapshot.LearningScope.IdentitySHA256 || template.ScopeEpoch != snapshot.LearningScope.Epoch {
			return fmt.Errorf("%w: cold template context differs", ErrRoutePlanSnapshotFence)
		}
		templates[template.OriginalPath], previous = template, key
	}
	excluded := make(map[string]bool, len(execution.ExcludedBindings))
	previous = ""
	for _, binding := range execution.ExcludedBindings {
		key := routeCatalogExcludedKey(binding)
		if key <= previous || !validRouteCatalogSpace(binding.RuleSpace) || !validSHA256(binding.RuleFingerprint) || !validRouteCatalogText(binding.ActualAdapter) || !validRouteCatalogText(binding.ReasonCode) {
			return ErrInvalidRoutePlanSnapshot
		}
		excluded[key], previous = true, key
	}
	previous = ""
	for _, hot := range execution.TargetPlans {
		key, err := RouteObservedBindingSHA256(hot.Binding)
		if err != nil {
			return err
		}
		if err := ValidateRouteTransferTrial(hot); err != nil {
			return err
		}
		if err := ValidateRouteTransferPathGuard(hot); err != nil {
			return err
		}
		if key <= previous || hot.Binding.RuleIndex == nil || hot.Binding.CatalogIdentitySHA256 != execution.CatalogIdentitySHA256 ||
			hot.Binding.ScopeIdentitySHA256 != snapshot.LearningScope.IdentitySHA256 || hot.Binding.ScopeEpoch != snapshot.LearningScope.Epoch ||
			excluded[routeCatalogExecutionRowKey(hot.Binding.RuleSpace, *hot.Binding.RuleIndex, hot.Binding.RuleFingerprint, routeCatalogPathAdapter(hot.Binding.OriginalPath))] {
			return fmt.Errorf("%w: hot binding source or exclusion differs", ErrRoutePlanSnapshotFence)
		}
		previous = key
		template, exists := templates[hot.Binding.OriginalPath]
		if !exists || hot.Constraint.Class == RuleConstraintFixed || hot.Constraint.MatchedRuleFingerprint != hot.Binding.RuleFingerprint || hot.Constraint.OriginalPath != hot.Binding.OriginalPath ||
			!sameBoundPathCollection(hot.Constraint.AllowedPaths, template.Candidates) || len(hot.Constraint.ForbiddenPaths) != 0 {
			return fmt.Errorf("%w: hot constraint differs from original template", ErrRoutePlanSnapshotFence)
		}
		identity, err := RouteCatalogTargetPlanIdentitySHA256(hot)
		if err != nil || identity != hot.PlanIdentitySHA256 {
			return fmt.Errorf("%w: hot plan identity differs", ErrRoutePlanSnapshotFence)
		}
		entry := RoutePlanSnapshotEntry{Constraint: hot.Constraint, Scope: hot.Scope, Plan: hot.Plan}
		entry.PlanIdentitySHA256, err = routePlanSnapshotEntrySHA256(entry)
		if err != nil {
			return err
		}
		if err = validateRoutePlanSnapshotEntryShape(entry); err != nil {
			return err
		}
		match, err := RoutePlanTargetMatchKey(hot.Binding.TargetIdentity)
		if err != nil || hot.Plan.MatchKey != match || hot.Plan.Generation != snapshot.Generation || hot.Plan.GraphGeneration != snapshot.GraphGeneration || hot.Plan.GraphSHA256 != snapshot.GraphSHA256 || hot.Plan.PolicySHA256 != snapshot.PolicySHA256 || hot.Plan.NetworkContextID != snapshot.NetworkContextID {
			return fmt.Errorf("%w: hot rank context differs", ErrRoutePlanSnapshotFence)
		}
		// Shape validation above enforces a positive target deadline. Its
		// earlier expiry only removes this hot decision, not the cold template
		// or the independently bounded catalog authorization.
		if hot.Constraint.ProfileIdentity != snapshot.ProfileIdentity || hot.Constraint.GraphGeneration != snapshot.GraphGeneration || hot.Constraint.EnforcementMode != RoutePlanSnapshotEnforcementMode(snapshot) ||
			!routeCatalogScopeMatchesTemplate(hot.Scope.Candidates, template) {
			return fmt.Errorf("%w: hot scope differs", ErrRoutePlanSnapshotFence)
		}
	}
	if err := validateCatalogPersistentTargetRoutes(snapshot, excluded); err != nil {
		return err
	}
	if err := validateCatalogFixedRouteOperations(snapshot); err != nil {
		return err
	}
	return validateCatalogTemporaryTargetRoutes(snapshot, excluded)
}

func validateCatalogTemporaryTargetRoutes(snapshot RoutePlanSnapshot, excluded map[string]bool) error {
	execution := snapshot.CatalogExecution
	collection := execution.TemporaryTargetRoutes
	if collection == nil {
		return nil
	}
	if _, err := CanonicalTemporaryTargetRouteCollectionBytes(*collection); err != nil {
		return err
	}
	network := collection.Network
	if collection.Source != execution.Source || collection.CatalogIdentitySHA256 != execution.CatalogIdentitySHA256 ||
		network.OpaqueID != snapshot.NetworkContextID || network.Generation != snapshot.NetworkGeneration || network.DNSEpoch != snapshot.DNSEpoch ||
		network.AndroidNetworkGeneration != snapshot.AndroidNetworkGeneration || network.PolicySHA256 != snapshot.PolicySHA256 ||
		len(collection.Entries) > 0 && execution.EnforcementMode != RouteEnforcementEnforce {
		return ErrTemporaryTargetRouteFence
	}
	for _, entry := range collection.Entries {
		record := entry.Record
		authority, binding := record.Authority, record.Authority.Rule
		if excluded[routeCatalogExecutionRowKey(binding.RuleSpace, binding.RuleIndex, binding.RuleFingerprint, routeCatalogPathAdapter(binding.OriginalPath))] ||
			authority.GraphSHA256 != snapshot.GraphSHA256 || authority.GraphGeneration != snapshot.GraphGeneration || authority.PolicySHA256 != snapshot.PolicySHA256 ||
			entry.ValidUntilUnixMS > execution.ValidUntilUnixMS || record.Revision > collection.Epoch {
			return ErrTemporaryTargetRouteFence
		}
	}
	return nil
}

func validateTemporaryTargetSnapshotPolicy(graph PathGraph, policy CanonicalPolicySpec, network NetworkContext, collection *TemporaryTargetRouteCollection) error {
	if collection == nil {
		return nil
	}
	if collection.Network != network || len(collection.Entries) > 0 && policy.EnforcementMode != RouteEnforcementEnforce {
		return ErrTemporaryTargetRouteFence
	}
	for _, entry := range collection.Entries {
		record, rule := entry.Record, entry.Record.Authority.Rule
		constraint, err := ResolveRuleConstraint(RuleConstraintResolutionInput{Graph: graph, Policy: policy,
			Evidence: RuleResolutionEvidence{Kind: rule.ResolutionKind, OriginalPath: rule.OriginalPath, MatchedRuleFingerprint: rule.RuleFingerprint}})
		if err != nil {
			return err
		}
		digest, err := routeCatalogDigest("netpilot/temporary-target-constraint/v1", constraint)
		if err != nil || digest != record.Authority.ConstraintSHA256 ||
			!slices.Contains(constraint.AllowedPaths, record.SelectedPath) || slices.Contains(constraint.ForbiddenPaths, record.SelectedPath) || slices.Contains(policy.ForbiddenPaths, record.SelectedPath) {
			return ErrTemporaryTargetRouteFence
		}
	}
	return nil
}

func routeCatalogScopeMatchesTemplate(candidates []BoundPathRef, template RouteColdTemplate) bool {
	allowed := make(map[BoundPathRef]bool, len(template.Candidates))
	for _, path := range template.Candidates {
		allowed[path] = true
	}
	for _, path := range template.ForbiddenPaths {
		delete(allowed, path)
	}
	if len(candidates) != len(allowed) {
		return false
	}
	for _, path := range candidates {
		if !allowed[path] {
			return false
		}
		delete(allowed, path)
	}
	return len(allowed) == 0
}

func RoutePlanSnapshotEnforcementMode(snapshot RoutePlanSnapshot) RouteEnforcementMode {
	if snapshot.DefaultEntryAbsent && snapshot.CatalogExecution != nil {
		return snapshot.CatalogExecution.EnforcementMode
	}
	return snapshot.DefaultEntry.Constraint.EnforcementMode
}

func routePlanSnapshotEntriesWithDefault(snapshot RoutePlanSnapshot) []RoutePlanSnapshotEntry {
	entries := make([]RoutePlanSnapshotEntry, 0, len(snapshot.Entries)+1)
	if !snapshot.DefaultEntryAbsent {
		entries = append(entries, snapshot.DefaultEntry)
	}
	return append(entries, snapshot.Entries...)
}
