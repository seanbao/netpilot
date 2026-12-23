package routing

import (
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"reflect"
	"sort"
)

const (
	RoutePlanSnapshotSchemaVersion uint32 = 5
	MaxRoutePlanSnapshotPlans             = 4_096
	MaxRoutePlanSnapshotInputPlans        = 8_192
	MaxRoutePlanSnapshotBytes             = 1024 * 1024
)

var (
	ErrInvalidRoutePlanSnapshot  = errors.New("adaptive routing: RoutePlanSnapshot is invalid")
	ErrRoutePlanSnapshotFence    = errors.New("adaptive routing: RoutePlanSnapshot fence mismatch")
	ErrRoutePlanSnapshotCapacity = errors.New("adaptive routing: RoutePlanSnapshot capacity exceeded")
)

type RoutePlanSnapshotEntry struct {
	Target *RoutePlanTargetBinding `json:"target,omitempty"`
	// BuildPolicy is a Core-only input attachment. It is consumed and cleared by
	// BuildRoutePlanSnapshot and never serialized into the 1 MiB data-plane payload.
	BuildPolicy        *CanonicalPolicySpec `json:"-"`
	Constraint         RuleConstraint       `json:"constraint"`
	Plan               RoutePlan            `json:"plan"`
	PlanIdentitySHA256 string               `json:"plan_identity_sha256"`
	Scope              CandidateScope       `json:"candidate_scope"`
}

type RoutePlanSnapshot struct {
	DefaultEntryAbsent       bool                     `json:"default_entry_absent,omitempty"`
	CatalogExecution         *RouteCatalogExecution   `json:"catalog_execution,omitempty"`
	LearningScope            *RoutePlanLearningScope  `json:"learning_scope,omitempty"`
	DNSEpoch                 uint64                   `json:"dns_epoch,omitempty"`
	AndroidNetworkGeneration uint64                   `json:"android_network_generation"`
	ContentSHA256            string                   `json:"content_sha256"`
	DefaultEntry             RoutePlanSnapshotEntry   `json:"default_entry"`
	DroppedPlanCount         uint32                   `json:"dropped_plan_count"`
	Entries                  []RoutePlanSnapshotEntry `json:"entries"`
	Generation               uint64                   `json:"generation"`
	GraphGeneration          uint64                   `json:"graph_generation"`
	GraphSHA256              string                   `json:"graph_sha256"`
	NetworkContextID         string                   `json:"network_context_id"`
	NetworkGeneration        uint64                   `json:"network_generation"`
	PolicySHA256             string                   `json:"policy_sha256"`
	ProfileIdentity          ProfileIdentity          `json:"profile_identity"`
	SchemaVersion            uint32                   `json:"schema_version"`
	SourcePlanCount          uint32                   `json:"source_plan_count"`
}

type RoutePlanSnapshotBuildInput struct {
	LearningScope *RoutePlanLearningScope
	DefaultEntry  RoutePlanSnapshotEntry
	Entries       []RoutePlanSnapshotEntry
	Generation    uint64
	Graph         PathGraph
	Network       NetworkContext
	Policy        CanonicalPolicySpec
}

type routePlanSnapshotLimits struct {
	maxPlans      int
	maxBytes      int
	maxInputPlans int
}

func BuildRoutePlanSnapshot(input RoutePlanSnapshotBuildInput) (RoutePlanSnapshot, error) {
	return buildRoutePlanSnapshotWithLimits(input, routePlanSnapshotLimits{
		maxPlans:      MaxRoutePlanSnapshotPlans,
		maxBytes:      MaxRoutePlanSnapshotBytes,
		maxInputPlans: MaxRoutePlanSnapshotInputPlans,
	})
}

func buildRoutePlanSnapshotWithLimits(
	input RoutePlanSnapshotBuildInput,
	limits routePlanSnapshotLimits,
) (RoutePlanSnapshot, error) {
	if limits.maxPlans <= 0 || limits.maxPlans > MaxRoutePlanSnapshotPlans ||
		limits.maxBytes <= 0 || limits.maxBytes > MaxRoutePlanSnapshotBytes ||
		limits.maxInputPlans < limits.maxPlans || limits.maxInputPlans > MaxRoutePlanSnapshotInputPlans {
		return RoutePlanSnapshot{}, fmt.Errorf("%w: build limits are invalid", ErrRoutePlanSnapshotCapacity)
	}
	if err := validatePathGraph(input.Graph); err != nil {
		return RoutePlanSnapshot{}, err
	}
	if err := ValidateCanonicalPolicySpec(input.Graph, input.Policy); err != nil {
		return RoutePlanSnapshot{}, err
	}
	if !validNetworkContext(input.Network) || input.Generation == 0 ||
		input.Network.ProfileContentSHA256 != input.Graph.ProfileIdentity.ContentSHA256 {
		return RoutePlanSnapshot{}, fmt.Errorf("%w: network or generation is invalid", ErrRoutePlanSnapshotFence)
	}
	policySHA256, err := CanonicalPolicySHA256(input.Policy)
	if err != nil {
		return RoutePlanSnapshot{}, err
	}
	if input.Network.PolicySHA256 != policySHA256 {
		return RoutePlanSnapshot{}, fmt.Errorf("%w: network differs from policy", ErrRoutePlanSnapshotFence)
	}
	graphSHA256, err := PathGraphSHA256(input.Graph)
	if err != nil {
		return RoutePlanSnapshot{}, err
	}
	sourceCount := 1 + len(input.Entries)
	if sourceCount <= 0 || sourceCount > limits.maxInputPlans {
		return RoutePlanSnapshot{}, fmt.Errorf("%w: source plan count exceeds %d", ErrRoutePlanSnapshotCapacity, limits.maxInputPlans)
	}
	defaultEntry, err := prepareRoutePlanSnapshotEntry(
		input.Graph, input.Policy, input.Network, input.Generation, graphSHA256, policySHA256,
		input.DefaultEntry,
	)
	if err != nil {
		return RoutePlanSnapshot{}, err
	}
	if defaultEntry.Plan.MatchKey != (RouteMatchKey{Kind: "MATCH"}) ||
		defaultEntry.Constraint.Class != RuleConstraintFallback {
		return RoutePlanSnapshot{}, fmt.Errorf("%w: default entry is not the fallback MATCH plan", ErrInvalidRoutePlanSnapshot)
	}
	prepared := make([]RoutePlanSnapshotEntry, len(input.Entries))
	seen := map[string]struct{}{routePlanSnapshotEntryKey(defaultEntry): {}}
	seenFingerprints := map[string]struct{}{routePlanSnapshotRuleKey(defaultEntry): {}}
	for index, entry := range input.Entries {
		entryPolicy := input.Policy
		if entry.BuildPolicy != nil {
			entryPolicy = clonePreparedPolicy(*entry.BuildPolicy)
		}
		if entryPolicy.EnforcementMode != input.Policy.EnforcementMode {
			return RoutePlanSnapshot{}, fmt.Errorf("entry %d: %w: enforcement differs from default policy", index, ErrRoutePlanSnapshotFence)
		}
		entryPolicySHA256, hashErr := CanonicalPolicySHA256(entryPolicy)
		if hashErr != nil {
			return RoutePlanSnapshot{}, fmt.Errorf("entry %d: %w", index, hashErr)
		}
		entryNetwork := input.Network
		entryNetwork.PolicySHA256 = entryPolicySHA256
		prepared[index], err = prepareRoutePlanSnapshotEntry(
			input.Graph, entryPolicy, entryNetwork, input.Generation, graphSHA256, entryPolicySHA256,
			entry,
		)
		if err != nil {
			return RoutePlanSnapshot{}, fmt.Errorf("entry %d: %w", index, err)
		}
		key := routePlanSnapshotEntryKey(prepared[index])
		if _, duplicate := seen[key]; duplicate {
			return RoutePlanSnapshot{}, fmt.Errorf("%w: duplicate plan identity", ErrInvalidRoutePlanSnapshot)
		}
		seen[key] = struct{}{}
		fingerprint := routePlanSnapshotRuleKey(prepared[index])
		if _, duplicate := seenFingerprints[fingerprint]; duplicate {
			return RoutePlanSnapshot{}, fmt.Errorf("%w: duplicate rule fingerprint", ErrInvalidRoutePlanSnapshot)
		}
		seenFingerprints[fingerprint] = struct{}{}
	}
	sort.Slice(prepared, func(i, j int) bool {
		left, right := prepared[i], prepared[j]
		if left.Plan.ConfidenceBPS != right.Plan.ConfidenceBPS {
			return left.Plan.ConfidenceBPS > right.Plan.ConfidenceBPS
		}
		if left.Plan.ValidUntilUnixMS != right.Plan.ValidUntilUnixMS {
			return left.Plan.ValidUntilUnixMS > right.Plan.ValidUntilUnixMS
		}
		return routePlanSnapshotEntryKey(left) < routePlanSnapshotEntryKey(right)
	})
	maximumEntries := min(len(prepared), limits.maxPlans-1)
	base := RoutePlanSnapshot{
		LearningScope:            cloneRoutePlanLearningScope(input.LearningScope),
		DNSEpoch:                 input.Network.DNSEpoch,
		AndroidNetworkGeneration: input.Network.AndroidNetworkGeneration,
		DefaultEntry:             defaultEntry,
		Generation:               input.Generation,
		GraphGeneration:          input.Graph.Generation,
		GraphSHA256:              graphSHA256,
		NetworkContextID:         input.Network.OpaqueID,
		NetworkGeneration:        input.Network.Generation,
		PolicySHA256:             policySHA256,
		ProfileIdentity:          input.Graph.ProfileIdentity,
		SchemaVersion:            RoutePlanSnapshotSchemaVersion,
		SourcePlanCount:          uint32(sourceCount),
	}
	low, high := 0, maximumEntries
	var best *RoutePlanSnapshot
	for low <= high {
		mid := low + (high-low)/2
		candidate := base
		candidate.Entries = cloneRoutePlanSnapshotEntries(prepared[:mid])
		sort.Slice(candidate.Entries, func(i, j int) bool {
			return routePlanSnapshotEntryKey(candidate.Entries[i]) < routePlanSnapshotEntryKey(candidate.Entries[j])
		})
		candidate.DroppedPlanCount = uint32(sourceCount - 1 - mid)
		finalized, encoded, finalizeErr := finalizeRoutePlanSnapshot(candidate)
		if finalizeErr == nil && len(encoded) <= limits.maxBytes {
			value := finalized
			best = &value
			low = mid + 1
		} else {
			high = mid - 1
		}
	}
	if best == nil {
		return RoutePlanSnapshot{}, fmt.Errorf("%w: default snapshot exceeds %d bytes", ErrRoutePlanSnapshotCapacity, limits.maxBytes)
	}
	if err := ValidateRoutePlanSnapshot(input.Graph, input.Policy, input.Network, *best); err != nil {
		return RoutePlanSnapshot{}, err
	}
	return *best, nil
}

func CanonicalRoutePlanSnapshotBytes(snapshot RoutePlanSnapshot) ([]byte, error) {
	if err := validateRoutePlanSnapshotShape(snapshot); err != nil {
		return nil, err
	}
	expected, err := routePlanSnapshotContentSHA256(snapshot)
	if err != nil {
		return nil, err
	}
	if snapshot.ContentSHA256 != expected {
		return nil, fmt.Errorf("%w: content hash differs", ErrRoutePlanSnapshotFence)
	}
	encoded, err := json.Marshal(snapshot)
	if err != nil {
		return nil, fmt.Errorf("%w: canonical encode: %v", ErrInvalidRoutePlanSnapshot, err)
	}
	if len(encoded) == 0 || len(encoded) > MaxRoutePlanSnapshotBytes {
		return nil, fmt.Errorf("%w: canonical payload exceeds %d bytes", ErrRoutePlanSnapshotCapacity, MaxRoutePlanSnapshotBytes)
	}
	return encoded, nil
}

func ParseCanonicalRoutePlanSnapshot(encoded []byte) (RoutePlanSnapshot, error) {
	if len(encoded) == 0 || len(encoded) > MaxRoutePlanSnapshotBytes {
		return RoutePlanSnapshot{}, fmt.Errorf("%w: encoded snapshot size is outside bounds", ErrRoutePlanSnapshotCapacity)
	}
	decoder := json.NewDecoder(bytes.NewReader(encoded))
	decoder.DisallowUnknownFields()
	var snapshot RoutePlanSnapshot
	if err := decoder.Decode(&snapshot); err != nil {
		return RoutePlanSnapshot{}, fmt.Errorf("%w: decode: %v", ErrInvalidRoutePlanSnapshot, err)
	}
	if err := requireSnapshotJSONEOF(decoder); err != nil {
		return RoutePlanSnapshot{}, err
	}
	canonical, err := CanonicalRoutePlanSnapshotBytes(snapshot)
	if err != nil {
		return RoutePlanSnapshot{}, err
	}
	if !bytes.Equal(encoded, canonical) {
		return RoutePlanSnapshot{}, fmt.Errorf("%w: encoded snapshot is not canonical", ErrInvalidRoutePlanSnapshot)
	}
	// Decoding constructed a fresh object graph. No caller retains the
	// input slices or can mutate the result through the original bytes.
	return snapshot, nil
}

func requireSnapshotJSONEOF(decoder *json.Decoder) error {
	var trailing any
	if err := decoder.Decode(&trailing); !errors.Is(err, io.EOF) {
		if err == nil {
			return fmt.Errorf("%w: trailing JSON value", ErrInvalidRoutePlanSnapshot)
		}
		return fmt.Errorf("%w: trailing JSON: %v", ErrInvalidRoutePlanSnapshot, err)
	}
	return nil
}

func ValidateRoutePlanSnapshot(
	graph PathGraph,
	policy CanonicalPolicySpec,
	network NetworkContext,
	snapshot RoutePlanSnapshot,
) error {
	if err := validatePathGraph(graph); err != nil {
		return err
	}
	if err := ValidateCanonicalPolicySpec(graph, policy); err != nil {
		return err
	}
	if !validNetworkContext(network) {
		return fmt.Errorf("%w: NetworkContext is invalid", ErrRoutePlanSnapshotFence)
	}
	graphSHA256, err := PathGraphSHA256(graph)
	if err != nil {
		return err
	}
	policySHA256, err := CanonicalPolicySHA256(policy)
	if err != nil {
		return err
	}
	if snapshot.ProfileIdentity != graph.ProfileIdentity || snapshot.GraphGeneration != graph.Generation ||
		snapshot.GraphSHA256 != graphSHA256 || snapshot.PolicySHA256 != policySHA256 ||
		snapshot.NetworkContextID != network.OpaqueID ||
		snapshot.AndroidNetworkGeneration != network.AndroidNetworkGeneration ||
		snapshot.NetworkGeneration != network.Generation || snapshot.DNSEpoch != network.DNSEpoch || network.PolicySHA256 != policySHA256 ||
		network.ProfileContentSHA256 != graph.ProfileIdentity.ContentSHA256 {
		return fmt.Errorf("%w: snapshot identity differs from graph, policy, or network", ErrRoutePlanSnapshotFence)
	}
	if err := validateRoutePlanSnapshotShape(snapshot); err != nil {
		return err
	}
	if execution := snapshot.CatalogExecution; execution != nil {
		if err := validateFixedRouteSnapshotPolicy(graph, network, execution.FixedRouteOperations); err != nil {
			return err
		}
		if err := validatePersistentTargetSnapshotPolicy(graph, policy, network, execution.PersistentTargetRoutes); err != nil {
			return err
		}
		if err := validateTemporaryTargetSnapshotPolicy(graph, policy, network, execution.TemporaryTargetRoutes); err != nil {
			return err
		}
	}
	if !snapshot.DefaultEntryAbsent && (snapshot.DefaultEntry.Plan.MatchKey != (RouteMatchKey{Kind: "MATCH"}) ||
		snapshot.DefaultEntry.Constraint.Class != RuleConstraintFallback) {
		return fmt.Errorf("%w: default entry is invalid", ErrInvalidRoutePlanSnapshot)
	}
	seen := make(map[string]struct{}, 1+len(snapshot.Entries))
	seenFingerprints := make(map[string]struct{}, 1+len(snapshot.Entries))
	if !snapshot.DefaultEntryAbsent {
		if err := validateRoutePlanSnapshotEntry(
			graph, policy, network, snapshot.Generation, graphSHA256, policySHA256, snapshot.DefaultEntry,
		); err != nil {
			return fmt.Errorf("entry 0: %w", err)
		}
	}
	entries := routePlanSnapshotEntriesWithDefault(snapshot)
	for index, entry := range entries {
		if snapshot.DefaultEntryAbsent || index > 0 {
			if err := validateSerializedRoutePlanSnapshotEntry(
				graph, network, snapshot.Generation, graphSHA256, policy.EnforcementMode, entry,
			); err != nil {
				return fmt.Errorf("entry %d: %w", index, err)
			}
		}
		key := routePlanSnapshotEntryKey(entry)
		if _, duplicate := seen[key]; duplicate {
			return fmt.Errorf("%w: duplicate entry", ErrInvalidRoutePlanSnapshot)
		}
		seen[key] = struct{}{}
		fingerprint := routePlanSnapshotRuleKey(entry)
		if _, duplicate := seenFingerprints[fingerprint]; duplicate {
			return fmt.Errorf("%w: duplicate rule fingerprint", ErrInvalidRoutePlanSnapshot)
		}
		seenFingerprints[fingerprint] = struct{}{}
	}
	previous := ""
	for index, entry := range snapshot.Entries {
		key := routePlanSnapshotEntryKey(entry)
		if index > 0 && key <= previous {
			return fmt.Errorf("%w: entries are not uniquely canonical", ErrInvalidRoutePlanSnapshot)
		}
		previous = key
	}
	expected, err := routePlanSnapshotContentSHA256(snapshot)
	if err != nil {
		return err
	}
	if snapshot.ContentSHA256 != expected {
		return fmt.Errorf("%w: snapshot content hash differs", ErrRoutePlanSnapshotFence)
	}
	_, err = CanonicalRoutePlanSnapshotBytes(snapshot)
	return err
}

func prepareRoutePlanSnapshotEntry(
	graph PathGraph,
	policy CanonicalPolicySpec,
	network NetworkContext,
	generation uint64,
	graphSHA256 string,
	policySHA256 string,
	entry RoutePlanSnapshotEntry,
) (RoutePlanSnapshotEntry, error) {
	entry = cloneRoutePlanSnapshotEntry(entry)
	entry.BuildPolicy = nil
	entry.PlanIdentitySHA256 = ""
	if err := validateRoutePlanSnapshotEntry(
		graph, policy, network, generation, graphSHA256, policySHA256, entry,
	); err != nil && !errors.Is(err, errMissingSnapshotPlanIdentity) {
		return RoutePlanSnapshotEntry{}, err
	}
	identity, err := routePlanSnapshotEntrySHA256(entry)
	if err != nil {
		return RoutePlanSnapshotEntry{}, err
	}
	entry.PlanIdentitySHA256 = identity
	if err := validateRoutePlanSnapshotEntry(
		graph, policy, network, generation, graphSHA256, policySHA256, entry,
	); err != nil {
		return RoutePlanSnapshotEntry{}, err
	}
	return entry, nil
}

var errMissingSnapshotPlanIdentity = errors.New("snapshot entry identity is missing")

func validateRoutePlanSnapshotEntry(
	graph PathGraph,
	policy CanonicalPolicySpec,
	network NetworkContext,
	generation uint64,
	graphSHA256 string,
	policySHA256 string,
	entry RoutePlanSnapshotEntry,
) error {
	if err := ValidateRuleConstraint(graph, policy, entry.Constraint); err != nil {
		return fmt.Errorf("%w: constraint: %v", ErrRoutePlanSnapshotFence, err)
	}
	expectedScope, err := BuildCandidateScope(graph, policy, entry.Constraint)
	if err != nil {
		return fmt.Errorf("%w: candidate scope: %v", ErrInvalidRoutePlanSnapshot, err)
	}
	if !reflect.DeepEqual(expectedScope, entry.Scope) {
		return fmt.Errorf("%w: candidate scope differs from constraint", ErrRoutePlanSnapshotFence)
	}
	if err := validateRoutePlanShape(entry.Plan); err != nil {
		return fmt.Errorf("%w: plan shape: %v", ErrInvalidRoutePlanSnapshot, err)
	}
	if entry.Plan.Generation != generation || entry.Plan.GraphGeneration != graph.Generation ||
		entry.Plan.GraphSHA256 != graphSHA256 || entry.Plan.PolicySHA256 != policySHA256 ||
		entry.Plan.NetworkContextID != network.OpaqueID {
		return fmt.Errorf(
			"%w: plan identity differs from snapshot (generation=%d/%d graph_generation=%d/%d graph=%t policy=%t context=%t)",
			ErrRoutePlanSnapshotFence,
			entry.Plan.Generation,
			generation,
			entry.Plan.GraphGeneration,
			graph.Generation,
			entry.Plan.GraphSHA256 == graphSHA256,
			entry.Plan.PolicySHA256 == policySHA256,
			entry.Plan.NetworkContextID == network.OpaqueID,
		)
	}
	allowed := make(map[string]struct{}, len(entry.Scope.Candidates))
	for _, path := range entry.Scope.Candidates {
		allowed[boundPathKey(path)] = struct{}{}
	}
	if int(entry.Plan.EligibleCandidateCount) > len(entry.Scope.Candidates) {
		return fmt.Errorf("%w: eligible count exceeds candidate scope", ErrInvalidRoutePlanSnapshot)
	}
	for _, path := range entry.Plan.OrderedCandidates {
		if _, ok := allowed[boundPathKey(path)]; !ok {
			return fmt.Errorf("%w: plan candidate is outside scope", ErrRoutePlanSnapshotFence)
		}
	}
	if entry.Constraint.Class == RuleConstraintFixed &&
		(entry.Plan.Primary != entry.Constraint.OriginalPath || entry.Plan.Secondary != nil) {
		return fmt.Errorf("%w: fixed constraint changed original path", ErrRoutePlanSnapshotFence)
	}
	if entry.PlanIdentitySHA256 == "" {
		return errMissingSnapshotPlanIdentity
	}
	expectedIdentity, err := routePlanSnapshotEntrySHA256(entry)
	if err != nil {
		return err
	}
	if entry.PlanIdentitySHA256 != expectedIdentity {
		return fmt.Errorf("%w: plan entry identity differs", ErrRoutePlanSnapshotFence)
	}
	return nil
}

func validateSerializedRoutePlanSnapshotEntry(
	graph PathGraph,
	network NetworkContext,
	generation uint64,
	graphSHA256 string,
	enforcement RouteEnforcementMode,
	entry RoutePlanSnapshotEntry,
) error {
	if err := validateRoutePlanSnapshotEntryShape(entry); err != nil {
		return err
	}
	if entry.Constraint.EnforcementMode != enforcement {
		return fmt.Errorf("%w: entry enforcement differs from snapshot", ErrRoutePlanSnapshotFence)
	}
	for _, collection := range [][]BoundPathRef{
		{entry.Constraint.OriginalPath},
		entry.Constraint.AllowedPaths,
		entry.Constraint.ForbiddenPaths,
		entry.Scope.Candidates,
		entry.Plan.OrderedCandidates,
	} {
		for _, path := range collection {
			if err := validateBoundPath(graph, path); err != nil || !graphContainsPath(graph, path) {
				return fmt.Errorf("%w: entry path differs from graph", ErrRoutePlanSnapshotFence)
			}
		}
	}
	if entry.Plan.Generation != generation || entry.Plan.GraphGeneration != graph.Generation ||
		entry.Plan.GraphSHA256 != graphSHA256 || entry.Plan.NetworkContextID != network.OpaqueID {
		return fmt.Errorf("%w: entry plan identity differs from snapshot", ErrRoutePlanSnapshotFence)
	}
	return nil
}

func validateRoutePlanSnapshotShape(snapshot RoutePlanSnapshot) error {
	if err := validateRoutePlanLearningScope(snapshot); err != nil {
		return err
	}
	if err := validateRouteCatalogExecutionShape(snapshot); err != nil {
		return err
	}
	retained := RoutePlanSnapshotPlanCount(snapshot)
	if snapshot.SchemaVersion != RoutePlanSnapshotSchemaVersion || snapshot.Generation == 0 ||
		snapshot.GraphGeneration == 0 || snapshot.NetworkGeneration == 0 || !validProfileIdentity(
		snapshot.ProfileIdentity.ID, snapshot.ProfileIdentity.ContentSHA256,
	) || !validSHA256(snapshot.GraphSHA256) || !validSHA256(snapshot.PolicySHA256) ||
		!validSHA256(snapshot.ContentSHA256) || snapshot.NetworkContextID == "" {
		return fmt.Errorf("%w: snapshot identity is invalid", ErrInvalidRoutePlanSnapshot)
	}
	if snapshot.Entries == nil || retained < 0 || (retained == 0 && !snapshot.DefaultEntryAbsent) || retained > MaxRoutePlanSnapshotPlans ||
		snapshot.SourcePlanCount < uint32(retained) ||
		snapshot.DroppedPlanCount != snapshot.SourcePlanCount-uint32(retained) ||
		snapshot.SourcePlanCount > MaxRoutePlanSnapshotInputPlans {
		return fmt.Errorf("%w: snapshot plan counts are invalid", ErrRoutePlanSnapshotCapacity)
	}
	entries := routePlanSnapshotEntriesWithDefault(snapshot)
	if snapshot.DefaultEntryAbsent && (snapshot.CatalogExecution == nil || !reflect.DeepEqual(snapshot.DefaultEntry, RoutePlanSnapshotEntry{})) {
		return fmt.Errorf("%w: absent default requires catalog-only authority", ErrRoutePlanSnapshotFence)
	}
	if !snapshot.DefaultEntryAbsent && (snapshot.DefaultEntry.Plan.MatchKey != (RouteMatchKey{Kind: "MATCH"}) ||
		snapshot.DefaultEntry.Constraint.Class != RuleConstraintFallback ||
		snapshot.DefaultEntry.Plan.PolicySHA256 != snapshot.PolicySHA256) {
		return fmt.Errorf("%w: default authority differs from snapshot", ErrRoutePlanSnapshotFence)
	}
	seenRules := make(map[string]struct{}, len(entries))
	previousKey := ""
	for index, entry := range entries {
		if err := validateRoutePlanSnapshotEntryShape(entry); err != nil {
			return fmt.Errorf("entry %d: %w", index, err)
		}
		// The native parser does not own the full PathGraph. It must still
		// reject individually valid entries copied from a different snapshot;
		// content hashes establish consistency, not cross-entry authority.
		if entry.Plan.Generation != snapshot.Generation ||
			entry.Plan.GraphGeneration != snapshot.GraphGeneration ||
			entry.Plan.GraphSHA256 != snapshot.GraphSHA256 ||
			entry.Plan.NetworkContextID != snapshot.NetworkContextID ||
			entry.Constraint.ProfileIdentity != snapshot.ProfileIdentity ||
			entry.Constraint.GraphGeneration != snapshot.GraphGeneration ||
			entry.Constraint.EnforcementMode != RoutePlanSnapshotEnforcementMode(snapshot) {
			return fmt.Errorf("%w: entry %d authority differs from snapshot", ErrRoutePlanSnapshotFence, index)
		}
		ruleKey := routePlanSnapshotRuleKey(entry)
		if _, duplicate := seenRules[ruleKey]; duplicate {
			return fmt.Errorf("%w: duplicate rule or target entry", ErrInvalidRoutePlanSnapshot)
		}
		seenRules[ruleKey] = struct{}{}
		if snapshot.DefaultEntryAbsent || index > 0 {
			key := routePlanSnapshotEntryKey(entry)
			if previousKey != "" && key <= previousKey {
				return fmt.Errorf("%w: entries are not uniquely canonical", ErrInvalidRoutePlanSnapshot)
			}
			previousKey = key
		}
	}
	return nil
}

func validateRoutePlanSnapshotEntryShape(entry RoutePlanSnapshotEntry) error {
	if err := validateRoutePlanTargetBinding(entry); err != nil {
		return err
	}
	if err := validateRuleConstraintShape(entry.Constraint); err != nil {
		return fmt.Errorf("%w: constraint shape: %v", ErrInvalidRoutePlanSnapshot, err)
	}
	if err := validateRoutePlanShape(entry.Plan); err != nil {
		return fmt.Errorf("%w: plan shape: %v", ErrInvalidRoutePlanSnapshot, err)
	}
	if entry.Scope.Class != entry.Constraint.Class ||
		entry.Scope.EnforcementMode != entry.Constraint.EnforcementMode ||
		entry.Scope.MatchedRuleFingerprint != entry.Constraint.MatchedRuleFingerprint ||
		entry.Scope.OriginalPath != entry.Constraint.OriginalPath ||
		len(entry.Scope.Candidates) == 0 || len(entry.Scope.Candidates) > MaxPolicyPaths {
		return fmt.Errorf("%w: CandidateScope identity or capacity is invalid", ErrInvalidRoutePlanSnapshot)
	}
	allowed := make(map[string]struct{}, len(entry.Scope.Candidates))
	for _, path := range entry.Scope.Candidates {
		if !boundPathMatchesConstraint(entry.Constraint, path) || !validPathTypeAndName(path.Type, path.Name) {
			return fmt.Errorf("%w: CandidateScope path is invalid", ErrRoutePlanSnapshotFence)
		}
		key := boundPathKey(path)
		if _, duplicate := allowed[key]; duplicate {
			return fmt.Errorf("%w: CandidateScope path is duplicated", ErrInvalidRoutePlanSnapshot)
		}
		allowed[key] = struct{}{}
	}
	if entry.Constraint.Class == RuleConstraintFixed &&
		(len(entry.Scope.Candidates) != 1 || entry.Scope.Candidates[0] != entry.Constraint.OriginalPath) {
		return fmt.Errorf("%w: fixed CandidateScope differs from original path", ErrRoutePlanSnapshotFence)
	}
	for _, path := range entry.Plan.OrderedCandidates {
		if _, ok := allowed[boundPathKey(path)]; !ok {
			return fmt.Errorf("%w: plan candidate is outside CandidateScope", ErrRoutePlanSnapshotFence)
		}
	}
	if !validSHA256(entry.PlanIdentitySHA256) {
		return fmt.Errorf("%w: plan entry identity is invalid", ErrInvalidRoutePlanSnapshot)
	}
	expected, err := routePlanSnapshotEntrySHA256(entry)
	if err != nil {
		return err
	}
	if entry.PlanIdentitySHA256 != expected {
		return fmt.Errorf("%w: plan entry identity differs", ErrRoutePlanSnapshotFence)
	}
	return nil
}

func finalizeRoutePlanSnapshot(snapshot RoutePlanSnapshot) (RoutePlanSnapshot, []byte, error) {
	snapshot.ContentSHA256 = ""
	digest, err := routePlanSnapshotContentSHA256(snapshot)
	if err != nil {
		return RoutePlanSnapshot{}, nil, err
	}
	snapshot.ContentSHA256 = digest
	encoded, err := json.Marshal(snapshot)
	if err != nil {
		return RoutePlanSnapshot{}, nil, fmt.Errorf("%w: encode: %v", ErrInvalidRoutePlanSnapshot, err)
	}
	return snapshot, encoded, nil
}

func routePlanSnapshotContentSHA256(snapshot RoutePlanSnapshot) (string, error) {
	projection := snapshot
	projection.ContentSHA256 = ""
	encoded, err := json.Marshal(projection)
	if err != nil {
		return "", fmt.Errorf("%w: content projection: %v", ErrInvalidRoutePlanSnapshot, err)
	}
	digest := sha256.Sum256(encoded)
	return "sha256:" + hex.EncodeToString(digest[:]), nil
}

func routePlanSnapshotEntrySHA256(entry RoutePlanSnapshotEntry) (string, error) {
	projection := entry
	projection.PlanIdentitySHA256 = ""
	encoded, err := json.Marshal(projection)
	if err != nil {
		return "", fmt.Errorf("%w: entry projection: %v", ErrInvalidRoutePlanSnapshot, err)
	}
	digest := sha256.Sum256(encoded)
	return "sha256:" + hex.EncodeToString(digest[:]), nil
}

func routePlanSnapshotEntryKey(entry RoutePlanSnapshotEntry) string {
	return entry.Plan.MatchKey.Kind + "\x00" + entry.Plan.MatchKey.Value + "\x00" +
		routePlanSnapshotRuleKey(entry)
}

// ClonePublishedRoutePlanSnapshot copies transport-visible fields only.
// BuildPolicy is consumed by the builder and is never part of a receipt.
func ClonePublishedRoutePlanSnapshot(value RoutePlanSnapshot) RoutePlanSnapshot {
	return cloneRoutePlanSnapshot(value)
}

func cloneRoutePlanSnapshot(value RoutePlanSnapshot) RoutePlanSnapshot {
	value.LearningScope = cloneRoutePlanLearningScope(value.LearningScope)
	value.DefaultEntry = cloneRoutePlanSnapshotEntry(value.DefaultEntry)
	value.DefaultEntry.BuildPolicy = nil
	if value.Entries != nil {
		value.Entries = cloneRoutePlanSnapshotEntries(value.Entries)
		for i := range value.Entries {
			value.Entries[i].BuildPolicy = nil
		}
	}
	if value.CatalogExecution != nil {
		clone := CloneRouteCatalogExecution(*value.CatalogExecution)
		value.CatalogExecution = &clone
	}
	return value
}

func cloneRoutePlanSnapshotEntries(values []RoutePlanSnapshotEntry) []RoutePlanSnapshotEntry {
	result := make([]RoutePlanSnapshotEntry, len(values))
	for index, value := range values {
		result[index] = cloneRoutePlanSnapshotEntry(value)
	}
	return result
}

func cloneRoutePlanSnapshotEntry(value RoutePlanSnapshotEntry) RoutePlanSnapshotEntry {
	if value.Target != nil {
		target := *value.Target
		value.Target = &target
	}
	value.Constraint.AllowedPaths = cloneSlicePreservingNil(value.Constraint.AllowedPaths)
	value.Constraint.ForbiddenPaths = cloneSlicePreservingNil(value.Constraint.ForbiddenPaths)
	value.Scope.Candidates = cloneSlicePreservingNil(value.Scope.Candidates)
	value.Plan.OrderedCandidates = cloneSlicePreservingNil(value.Plan.OrderedCandidates)
	if value.Plan.Secondary != nil {
		secondary := *value.Plan.Secondary
		value.Plan.Secondary = &secondary
	}
	return value
}
