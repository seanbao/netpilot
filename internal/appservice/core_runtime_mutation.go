package appservice

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/netip"
	"reflect"
	"regexp"
	"strings"
	"time"

	"github.com/seanbao/netpilot/internal/model"
	"github.com/seanbao/netpilot/internal/policycatalog"
)

const (
	maxRuntimeCommandPaths       = model.MaxRuntimePolicyPaths
	maxRuntimeCommandText        = 512
	maxRuntimeCacheTTLSeconds    = uint64(365 * 24 * 60 * 60)
	maxRuntimeProbeTimeoutMS     = uint32(120_000)
	maxRuntimeSuspectThreshold   = uint32(1_000)
	maxRuntimeProbeExpectedBytes = 128
	maxRuntimeBandwidthBytes     = uint64(1 << 40)
)

// The command structs deliberately declare fields in lexical JSON-key order.
// encoding/json therefore produces the same canonical object order used by
// the control.v1 fixture validator and the Dart client. Optional scalar
// presence is represented with pointers so an explicit false is retained.
type runtimeMutationPath struct {
	Name string `json:"name,omitempty"`
	Type string `json:"type"`
}

type runtimePolicyMutationCommand struct {
	BandwidthBytes   uint64                `json:"bandwidth_bytes,omitempty"`
	CacheTTLSeconds  uint64                `json:"cache_ttl_seconds,omitempty"`
	CandidatePaths   []runtimeMutationPath `json:"candidate_paths,omitempty"`
	Enabled          *bool                 `json:"enabled,omitempty"`
	LogLevel         string                `json:"log_level,omitempty"`
	ProbeExpected    string                `json:"probe_expected,omitempty"`
	ProbeTimeoutMS   uint32                `json:"probe_timeout_ms,omitempty"`
	Strategy         string                `json:"strategy,omitempty"`
	SuspectThreshold uint32                `json:"suspect_threshold,omitempty"`
}

type builtInPolicyMutationRef struct {
	ID      string `json:"id"`
	Version uint32 `json:"version"`
}

type selectBuiltInPolicyMutationCommand struct {
	ExpectedCurrentPolicySHA256  string                   `json:"expected_current_policy_sha256,omitempty"`
	ExpectedProfileContentSHA256 string                   `json:"expected_profile_content_sha256"`
	Ref                          builtInPolicyMutationRef `json:"ref"`
	SelectedProxyPath            *runtimeMutationPath     `json:"selected_proxy_path,omitempty"`
}

type upsertCustomRoutingPolicyMutationCommand struct {
	DynamicRulesEnabled          *bool                        `json:"dynamic_rules_enabled,omitempty"`
	ExpectedCurrentPolicySHA256  string                       `json:"expected_current_policy_sha256,omitempty"`
	ExpectedProfileContentSHA256 string                       `json:"expected_profile_content_sha256"`
	RuntimePolicy                runtimePolicyMutationCommand `json:"runtime_policy"`
}

type initialRoutingPolicySelectionMutation struct {
	BuiltIn *selectBuiltInPolicyMutationCommand       `json:"built_in,omitempty"`
	Custom  *upsertCustomRoutingPolicyMutationCommand `json:"custom,omitempty"`
}

type routingPolicyReconcileMutation struct {
	AcceptBuiltinResolution         *selectBuiltInPolicyMutationCommand `json:"accept_builtin_resolution,omitempty"`
	AcknowledgeCustomNeedsAttention *bool                               `json:"acknowledge_custom_needs_attention,omitempty"`
	ExpectedCurrentPolicySHA256     string                              `json:"expected_current_policy_sha256"`
}

type upsertRuntimePolicyMutationPayload struct {
	BuiltIn   *selectBuiltInPolicyMutationCommand       `json:"built_in,omitempty"`
	Custom    *upsertCustomRoutingPolicyMutationCommand `json:"custom,omitempty"`
	Policy    *runtimePolicyMutationCommand             `json:"policy,omitempty"`
	ProfileID string                                    `json:"profile_id"`
}

var builtInPolicyMutationIDPattern = regexp.MustCompile(`^[a-z][a-z0-9-]{0,63}$`)

type ruleOverlayMutationCommand struct {
	CacheTTLSeconds uint64                `json:"cache_ttl_seconds,omitempty"`
	CandidatePaths  []runtimeMutationPath `json:"candidate_paths,omitempty"`
	Enabled         *bool                 `json:"enabled,omitempty"`
	FixedPath       *runtimeMutationPath  `json:"fixed_path,omitempty"`
	Kind            string                `json:"kind,omitempty"`
	Name            string                `json:"name,omitempty"`
	Strategy        string                `json:"strategy,omitempty"`
	Value           string                `json:"value,omitempty"`
}

type updateRuleOverlayMutationCommand struct {
	Rule   ruleOverlayMutationCommand `json:"rule"`
	RuleID string                     `json:"rule_id"`
}

type upsertRuleOverlayMutationPayload struct {
	Create                        *ruleOverlayMutationCommand       `json:"create,omitempty"`
	ExpectedConfigurationRevision string                            `json:"expected_configuration_revision,omitempty"`
	ProfileID                     string                            `json:"profile_id"`
	Update                        *updateRuleOverlayMutationCommand `json:"update,omitempty"`
}

type deleteRuleOverlayMutationPayload struct {
	ExpectedConfigurationRevision string `json:"expected_configuration_revision,omitempty"`
	ProfileID                     string `json:"profile_id"`
	RuleID                        string `json:"rule_id"`
}

type clearAllDecisionCacheMutation struct{}

type decisionCacheMatchMutation struct {
	MatchKind  string `json:"match_kind"`
	MatchValue string `json:"match_value"`
}

type clearDecisionCacheMutationPayload struct {
	All       *clearAllDecisionCacheMutation `json:"all,omitempty"`
	Match     *decisionCacheMatchMutation    `json:"match,omitempty"`
	ProfileID string                         `json:"profile_id"`
}

type restoreDecisionCacheMutationPayload struct {
	ProfileID       string `json:"profile_id"`
	RuntimeChangeID string `json:"runtime_change_id"`
}

type clearRuntimeDiagnosticsMutationPayload struct {
	ProfileID string `json:"profile_id"`
}

func canonicalRuntimeMutationPayload(
	operation CoreMutationOperation,
	raw json.RawMessage,
) (json.RawMessage, any, bool, error) {
	if canonical, typed, handled, err := canonicalEnhancementGrantMutationPayload(operation, raw); handled {
		return canonical, typed, handled, err
	}
	if canonical, typed, handled, err := canonicalRuntimePersistentRepairMutation(operation, raw); handled {
		return canonical, typed, handled, err
	}
	if canonical, typed, handled, err := canonicalRuntimeTemporaryTargetMutation(operation, raw); handled {
		return canonical, typed, handled, err
	}
	switch operation {
	case CoreMutationUpsertRuntimePolicy:
		var payload upsertRuntimePolicyMutationPayload
		if err := decodeRuntimeMutationPayload(raw, operation, &payload); err != nil {
			return nil, nil, true, err
		}
		if err := validateRuntimeProfileID(payload.ProfileID, operation); err != nil {
			return nil, nil, true, err
		}
		selectionCount := 0
		if payload.Policy != nil {
			selectionCount++
			if err := validateRuntimePolicyCommand(*payload.Policy); err != nil {
				return nil, nil, true, err
			}
		}
		if payload.BuiltIn != nil {
			selectionCount++
			if err := validateBuiltInPolicyMutationCommand(*payload.BuiltIn); err != nil {
				return nil, nil, true, err
			}
		}
		if payload.Custom != nil {
			selectionCount++
			if err := validateCustomRoutingPolicyMutationCommand(*payload.Custom); err != nil {
				return nil, nil, true, err
			}
		}
		if selectionCount != 1 {
			return nil, nil, true, errors.New("mutation request: upsert_runtime_policy requires exactly one policy, built_in, or custom selection")
		}
		return marshalCanonicalRuntimePayload(payload, operation)
	case CoreMutationUpsertRuleOverlay:
		var payload upsertRuleOverlayMutationPayload
		if err := decodeRuntimeMutationPayload(raw, operation, &payload); err != nil {
			return nil, nil, true, err
		}
		if payload.ExpectedConfigurationRevision != "" && !validConfigurationRevision(payload.ExpectedConfigurationRevision) {
			return nil, nil, true, errors.New("mutation request: invalid configuration revision")
		}
		if err := validateRuntimeProfileID(payload.ProfileID, operation); err != nil {
			return nil, nil, true, err
		}
		if (payload.Create == nil) == (payload.Update == nil) {
			return nil, nil, true, errors.New("mutation request: upsert_rule_overlay requires exactly one create or update action")
		}
		if payload.Create != nil {
			if err := validateRuleOverlayCommand(*payload.Create); err != nil {
				return nil, nil, true, err
			}
		} else {
			if err := validateRuntimeIdentifier(payload.Update.RuleID, "upsert_rule_overlay rule_id"); err != nil {
				return nil, nil, true, err
			}
			if err := validateRuleOverlayCommand(payload.Update.Rule); err != nil {
				return nil, nil, true, err
			}
		}
		return marshalCanonicalRuntimePayload(payload, operation)
	case CoreMutationDeleteRuleOverlay:
		var payload deleteRuleOverlayMutationPayload
		if err := decodeRuntimeMutationPayload(raw, operation, &payload); err != nil {
			return nil, nil, true, err
		}
		if payload.ExpectedConfigurationRevision != "" && !validConfigurationRevision(payload.ExpectedConfigurationRevision) {
			return nil, nil, true, errors.New("mutation request: invalid configuration revision")
		}
		if err := validateRuntimeProfileID(payload.ProfileID, operation); err != nil {
			return nil, nil, true, err
		}
		if err := validateRuntimeIdentifier(payload.RuleID, "delete_rule_overlay rule_id"); err != nil {
			return nil, nil, true, err
		}
		return marshalCanonicalRuntimePayload(payload, operation)
	case CoreMutationClearDecisionCache:
		var payload clearDecisionCacheMutationPayload
		if err := decodeRuntimeMutationPayload(raw, operation, &payload); err != nil {
			return nil, nil, true, err
		}
		if err := validateRuntimeProfileID(payload.ProfileID, operation); err != nil {
			return nil, nil, true, err
		}
		if (payload.All == nil) == (payload.Match == nil) {
			return nil, nil, true, errors.New("mutation request: clear_decision_cache requires exactly one all or match scope")
		}
		if payload.Match != nil {
			if err := validateRuntimeMatch(payload.Match.MatchKind, payload.Match.MatchValue, false); err != nil {
				return nil, nil, true, err
			}
		}
		return marshalCanonicalRuntimePayload(payload, operation)
	case CoreMutationRestoreDecisionCache:
		var payload restoreDecisionCacheMutationPayload
		if err := decodeRuntimeMutationPayload(raw, operation, &payload); err != nil {
			return nil, nil, true, err
		}
		if err := validateRuntimeProfileID(payload.ProfileID, operation); err != nil {
			return nil, nil, true, err
		}
		if err := validateRuntimeIdentifier(payload.RuntimeChangeID, "restore_decision_cache runtime_change_id"); err != nil {
			return nil, nil, true, err
		}
		return marshalCanonicalRuntimePayload(payload, operation)
	case CoreMutationClearRuntimeTargetEvidence:
		var payload clearRuntimeTargetMutationPayload
		if err := decodeRuntimeMutationPayload(raw, operation, &payload); err != nil {
			return nil, nil, true, err
		}
		if err := validateClearRuntimeTargetMutation(payload); err != nil {
			return nil, nil, true, err
		}
		return marshalCanonicalRuntimePayload(payload, operation)
	case CoreMutationSetRuntimeTargetTransferPaused:
		var payload setRuntimeTargetTransferPausedPayload
		if err := decodeRuntimeMutationPayload(raw, operation, &payload); err != nil {
			return nil, nil, true, err
		}
		if err := validateSetRuntimeTargetTransferPaused(payload); err != nil {
			return nil, nil, true, err
		}
		return marshalCanonicalRuntimePayload(payload, operation)
	case CoreMutationSetSelectorGroupSelection:
		var payload setSelectorGroupSelectionPayload
		if err := decodeRuntimeMutationPayload(raw, operation, &payload); err != nil {
			return nil, nil, true, err
		}
		if err := validateSetSelectorGroupSelection(payload); err != nil {
			return nil, nil, true, err
		}
		return marshalCanonicalRuntimePayload(payload, operation)
	case CoreMutationClearRuntimeDiagnostics:
		var payload clearRuntimeDiagnosticsMutationPayload
		if err := decodeRuntimeMutationPayload(raw, operation, &payload); err != nil {
			return nil, nil, true, err
		}
		if err := validateRuntimeProfileID(payload.ProfileID, operation); err != nil {
			return nil, nil, true, err
		}
		return marshalCanonicalRuntimePayload(payload, operation)
	default:
		return nil, nil, false, nil
	}
}

func decodeRuntimeMutationPayload(raw json.RawMessage, operation CoreMutationOperation, target any) error {
	if err := decodeStrictJSON(raw, target); err != nil {
		return fmt.Errorf("mutation request: decode %s payload: %w", operation, err)
	}
	return nil
}

func marshalCanonicalRuntimePayload(payload any, operation CoreMutationOperation) (json.RawMessage, any, bool, error) {
	encoded, err := json.Marshal(payload)
	if err != nil {
		return nil, nil, true, fmt.Errorf("mutation request: encode %s payload: %w", operation, err)
	}
	return encoded, payload, true, nil
}

func validateRuntimeProfileID(profileID string, operation CoreMutationOperation) error {
	if strings.TrimSpace(profileID) == "" || strings.TrimSpace(profileID) != profileID || len(profileID) > 256 {
		return fmt.Errorf("mutation request: %s profile_id is missing or invalid", operation)
	}
	return nil
}

func validateRuntimeIdentifier(value string, field string) error {
	if strings.TrimSpace(value) == "" || strings.TrimSpace(value) != value || len(value) > 256 {
		return fmt.Errorf("mutation request: %s is missing or invalid", field)
	}
	return nil
}

func validateRuntimePolicyCommand(command runtimePolicyMutationCommand) error {
	if command.Enabled == nil {
		return errors.New("mutation request: runtime policy enabled presence is required")
	}
	if len(command.CandidatePaths) == 0 || len(command.CandidatePaths) > maxRuntimeCommandPaths {
		return fmt.Errorf("mutation request: runtime policy candidate_paths must contain 1-%d paths", maxRuntimeCommandPaths)
	}
	if _, err := runtimeMutationPaths(command.CandidatePaths); err != nil {
		return fmt.Errorf("mutation request: runtime policy candidate_paths: %w", err)
	}
	if _, ok := runtimeMutationStrategy(command.Strategy); !ok {
		return errors.New("mutation request: runtime policy strategy is unsupported")
	}
	if _, ok := runtimeMutationLogLevel(command.LogLevel); !ok {
		return errors.New("mutation request: runtime policy log_level is unsupported")
	}
	if command.CacheTTLSeconds <= 0 || command.CacheTTLSeconds > maxRuntimeCacheTTLSeconds {
		return errors.New("mutation request: runtime policy cache_ttl_seconds is out of range")
	}
	if command.SuspectThreshold == 0 || command.SuspectThreshold > maxRuntimeSuspectThreshold {
		return errors.New("mutation request: runtime policy suspect_threshold is out of range")
	}
	if command.ProbeTimeoutMS == 0 || command.ProbeTimeoutMS > maxRuntimeProbeTimeoutMS {
		return errors.New("mutation request: runtime policy probe_timeout_ms is out of range")
	}
	if strings.TrimSpace(command.ProbeExpected) == "" ||
		strings.TrimSpace(command.ProbeExpected) != command.ProbeExpected ||
		len(command.ProbeExpected) > maxRuntimeProbeExpectedBytes {
		return errors.New("mutation request: runtime policy probe_expected is missing or invalid")
	}
	if command.BandwidthBytes <= 0 || command.BandwidthBytes > maxRuntimeBandwidthBytes {
		return errors.New("mutation request: runtime policy bandwidth_bytes is out of range")
	}
	return nil
}

func validateBuiltInPolicyMutationCommand(command selectBuiltInPolicyMutationCommand) error {
	return validateBuiltInPolicyMutationCommandForContext(command, false)
}

func validateBuiltInPolicyMutationCommandForContext(
	command selectBuiltInPolicyMutationCommand,
	allowEmptyCurrentPolicy bool,
) error {
	if !builtInPolicyMutationIDPattern.MatchString(command.Ref.ID) ||
		command.Ref.Version == 0 || command.Ref.Version > 1<<31-1 {
		return errors.New("mutation request: built-in policy ref is invalid")
	}
	if !validCanonicalProfileContentSHA256(command.ExpectedProfileContentSHA256) ||
		(!allowEmptyCurrentPolicy || command.ExpectedCurrentPolicySHA256 != "") &&
			!validPayloadFingerprint(command.ExpectedCurrentPolicySHA256) {
		return errors.New("mutation request: built-in policy CAS fence is invalid")
	}
	if command.SelectedProxyPath != nil {
		path, err := modelPathFromRuntimeMutation(*command.SelectedProxyPath)
		if err != nil || path.Type == "direct" {
			return errors.New("mutation request: built-in selected_proxy_path is invalid")
		}
	}
	return nil
}

func validateCustomRoutingPolicyMutationCommand(command upsertCustomRoutingPolicyMutationCommand) error {
	return validateCustomRoutingPolicyMutationCommandForContext(command, false)
}

func validateCustomRoutingPolicyMutationCommandForContext(
	command upsertCustomRoutingPolicyMutationCommand,
	allowEmptyCurrentPolicy bool,
) error {
	if command.DynamicRulesEnabled == nil {
		return errors.New("mutation request: custom policy dynamic_rules_enabled presence is required")
	}
	if !validCanonicalProfileContentSHA256(command.ExpectedProfileContentSHA256) ||
		(!allowEmptyCurrentPolicy || command.ExpectedCurrentPolicySHA256 != "") &&
			!validPayloadFingerprint(command.ExpectedCurrentPolicySHA256) {
		return errors.New("mutation request: custom policy CAS fence is invalid")
	}
	if err := validateRuntimePolicyCommand(command.RuntimePolicy); err != nil {
		return err
	}
	return nil
}

func canonicalInitialRoutingPolicySelection(
	raw json.RawMessage,
) (json.RawMessage, *initialRoutingPolicySelectionMutation, error) {
	var selection initialRoutingPolicySelectionMutation
	if err := decodeStrictJSON(raw, &selection); err != nil {
		return nil, nil, fmt.Errorf("mutation request: decode initial_routing_policy: %w", err)
	}
	if (selection.BuiltIn == nil) == (selection.Custom == nil) {
		return nil, nil, errors.New("mutation request: initial_routing_policy requires exactly one built_in or custom selection")
	}
	if selection.BuiltIn != nil {
		if selection.BuiltIn.ExpectedCurrentPolicySHA256 != "" {
			return nil, nil, errors.New("mutation request: initial built-in policy forbids a current-policy hash")
		}
		if err := validateBuiltInPolicyMutationCommandForContext(*selection.BuiltIn, true); err != nil {
			return nil, nil, err
		}
	} else {
		if selection.Custom.ExpectedCurrentPolicySHA256 != "" {
			return nil, nil, errors.New("mutation request: initial custom policy forbids a current-policy hash")
		}
		if err := validateCustomRoutingPolicyMutationCommandForContext(*selection.Custom, true); err != nil {
			return nil, nil, err
		}
	}
	canonical, err := json.Marshal(selection)
	return canonical, &selection, err
}

func canonicalRoutingPolicyReconcile(
	raw json.RawMessage,
) (json.RawMessage, *routingPolicyReconcileMutation, error) {
	var reconcile routingPolicyReconcileMutation
	if err := decodeStrictJSON(raw, &reconcile); err != nil {
		return nil, nil, fmt.Errorf("mutation request: decode routing_policy_reconcile: %w", err)
	}
	if !validPayloadFingerprint(reconcile.ExpectedCurrentPolicySHA256) ||
		(reconcile.AcceptBuiltinResolution == nil) ==
			(reconcile.AcknowledgeCustomNeedsAttention == nil) {
		return nil, nil, errors.New("mutation request: routing_policy_reconcile shape or current-policy hash is invalid")
	}
	if reconcile.AcceptBuiltinResolution != nil {
		if err := validateBuiltInPolicyMutationCommand(*reconcile.AcceptBuiltinResolution); err != nil {
			return nil, nil, err
		}
		if reconcile.AcceptBuiltinResolution.ExpectedCurrentPolicySHA256 != reconcile.ExpectedCurrentPolicySHA256 {
			return nil, nil, errors.New("mutation request: routing_policy_reconcile current-policy hashes differ")
		}
	} else if !*reconcile.AcknowledgeCustomNeedsAttention {
		return nil, nil, errors.New("mutation request: custom needs-attention acknowledgement must be true")
	}
	canonical, err := json.Marshal(reconcile)
	return canonical, &reconcile, err
}

func validateRuleOverlayCommand(command ruleOverlayMutationCommand) error {
	if command.Enabled == nil {
		return errors.New("mutation request: rule overlay enabled presence is required")
	}
	if len(command.Name) > maxRuntimeCommandText || strings.TrimSpace(command.Name) != command.Name {
		return errors.New("mutation request: rule overlay name is invalid")
	}
	if err := validateRuntimeMatch(command.Kind, command.Value, true); err != nil {
		return err
	}
	if len(command.CandidatePaths) > maxRuntimeCommandPaths {
		return fmt.Errorf("mutation request: rule overlay candidate_paths exceeds %d paths", maxRuntimeCommandPaths)
	}
	if len(command.CandidatePaths) > 0 {
		if _, err := runtimeMutationPaths(command.CandidatePaths); err != nil {
			return fmt.Errorf("mutation request: rule overlay candidate_paths: %w", err)
		}
	}
	if command.FixedPath == nil && len(command.CandidatePaths) == 0 {
		return errors.New("mutation request: rule overlay requires fixed_path or candidate_paths")
	}
	if command.FixedPath != nil {
		if _, err := modelPathFromRuntimeMutation(*command.FixedPath); err != nil {
			return fmt.Errorf("mutation request: rule overlay fixed_path: %w", err)
		}
	}
	if _, ok := runtimeMutationStrategy(command.Strategy); !ok {
		return errors.New("mutation request: rule overlay strategy is unsupported")
	}
	if command.CacheTTLSeconds <= 0 || command.CacheTTLSeconds > maxRuntimeCacheTTLSeconds {
		return errors.New("mutation request: rule overlay cache_ttl_seconds is out of range")
	}
	return nil
}

func validateRuntimeMatch(kind string, value string, allowEmptyMatch bool) error {
	if strings.TrimSpace(kind) != kind || strings.TrimSpace(value) != value || len(value) > maxRuntimeCommandText {
		return errors.New("mutation request: runtime match kind or value is missing or invalid")
	}
	if value == "" && !(allowEmptyMatch && kind == "RUNTIME_MATCH_KIND_MATCH") {
		return errors.New("mutation request: runtime match value is required")
	}
	switch kind {
	case "RUNTIME_MATCH_KIND_MATCH",
		"RUNTIME_MATCH_KIND_DOMAIN",
		"RUNTIME_MATCH_KIND_DOMAIN_SUFFIX",
		"RUNTIME_MATCH_KIND_DOMAIN_KEYWORD":
		return nil
	case "RUNTIME_MATCH_KIND_IP_CIDR", "RUNTIME_MATCH_KIND_IP_CIDR6":
		prefix, err := netip.ParsePrefix(value)
		if err != nil ||
			kind == "RUNTIME_MATCH_KIND_IP_CIDR" && !prefix.Addr().Is4() ||
			kind == "RUNTIME_MATCH_KIND_IP_CIDR6" && !prefix.Addr().Is6() {
			return errors.New("mutation request: runtime CIDR match is invalid")
		}
		return nil
	default:
		return errors.New("mutation request: runtime match kind is unsupported")
	}
}

func runtimeMutationPaths(paths []runtimeMutationPath) ([]model.PathRef, error) {
	result := make([]model.PathRef, 0, len(paths))
	seen := make(map[string]struct{}, len(paths))
	for _, path := range paths {
		converted, err := modelPathFromRuntimeMutation(path)
		if err != nil {
			return nil, err
		}
		key := pathKey(converted)
		if _, duplicate := seen[key]; duplicate {
			return nil, errors.New("duplicate path")
		}
		seen[key] = struct{}{}
		result = append(result, converted)
	}
	return result, nil
}

func modelPathFromRuntimeMutation(path runtimeMutationPath) (model.PathRef, error) {
	if strings.TrimSpace(path.Name) != path.Name || len(path.Name) > maxRuntimeCommandText {
		return model.PathRef{}, errors.New("path name is invalid")
	}
	switch path.Type {
	case "PATH_TYPE_DIRECT":
		if path.Name != "" {
			return model.PathRef{}, errors.New("direct path must not have a name")
		}
		return model.PathRef{Type: "direct"}, nil
	case "PATH_TYPE_PROXY_GROUP":
		if path.Name == "" {
			return model.PathRef{}, errors.New("proxy group path requires a name")
		}
		return model.PathRef{Type: "proxy_group", Name: path.Name}, nil
	case "PATH_TYPE_NODE":
		if path.Name == "" {
			return model.PathRef{}, errors.New("node path requires a name")
		}
		return model.PathRef{Type: "node", Name: path.Name}, nil
	default:
		return model.PathRef{}, errors.New("path type is unsupported")
	}
}

func runtimePolicyFromMutationCommand(
	command runtimePolicyMutationCommand,
	profileID string,
	paths []model.PathRef,
) model.RuntimePolicy {
	candidates, _ := runtimeMutationPaths(command.CandidatePaths)
	strategy, _ := runtimeMutationStrategy(command.Strategy)
	logLevel, _ := runtimeMutationLogLevel(command.LogLevel)
	return normalizeRuntimePolicy(model.RuntimePolicy{
		Enabled:          *command.Enabled,
		CandidatePaths:   candidates,
		Strategy:         strategy,
		LogLevel:         logLevel,
		CacheTTLSeconds:  int64(command.CacheTTLSeconds),
		SuspectThreshold: int(command.SuspectThreshold),
		ProbeTimeoutMS:   int(command.ProbeTimeoutMS),
		ProbeExpected:    command.ProbeExpected,
		BandwidthBytes:   int64(command.BandwidthBytes),
	}, profileID, paths)
}

func runtimeMutationStrategy(value string) (string, bool) {
	switch value {
	case "RUNTIME_STRATEGY_BALANCED":
		return "balanced", true
	case "RUNTIME_STRATEGY_MANUAL_ORDER":
		return "manual_order", true
	case "RUNTIME_STRATEGY_LATENCY_FIRST":
		return "latency_first", true
	case "RUNTIME_STRATEGY_BANDWIDTH_FIRST":
		return "bandwidth_first", true
	case "RUNTIME_STRATEGY_STICKY":
		return "sticky", true
	default:
		return "", false
	}
}

func runtimeMutationLogLevel(value string) (string, bool) {
	switch value {
	case "RUNTIME_LOG_LEVEL_ERROR":
		return "error", true
	case "RUNTIME_LOG_LEVEL_INFO":
		return "info", true
	case "RUNTIME_LOG_LEVEL_DEBUG":
		return "debug", true
	default:
		return "", false
	}
}

func runtimeMutationMatchKind(value string) (string, bool) {
	switch value {
	case "RUNTIME_MATCH_KIND_MATCH":
		return "MATCH", true
	case "RUNTIME_MATCH_KIND_DOMAIN":
		return "DOMAIN", true
	case "RUNTIME_MATCH_KIND_DOMAIN_SUFFIX":
		return "DOMAIN-SUFFIX", true
	case "RUNTIME_MATCH_KIND_DOMAIN_KEYWORD":
		return "DOMAIN-KEYWORD", true
	case "RUNTIME_MATCH_KIND_IP_CIDR":
		return "IP-CIDR", true
	case "RUNTIME_MATCH_KIND_IP_CIDR6":
		return "IP-CIDR6", true
	default:
		return "", false
	}
}

func applyRuntimeMutationToState(
	_ context.Context,
	state *stateFile,
	validated validatedCoreMutation,
	now time.Time,
	currentVersion model.StateVersion,
) (json.RawMessage, *mutationRejection, bool) {
	store := &stateStore{state: *state, version: currentVersion}
	reject := func(code string, format string, args ...any) (json.RawMessage, *mutationRejection, bool) {
		return nil, &mutationRejection{code: code, message: fmt.Sprintf(format, args...)}, true
	}
	commit := func(profileID string) (json.RawMessage, *mutationRejection, bool) {
		*state = store.state
		result, rejection := marshalCoreMutationResult(profileID)
		if rejection != nil {
			return nil, rejection, true
		}
		return result, nil, true
	}

	switch payload := validated.typedPayload.(type) {
	case setSelectorGroupSelectionPayload:
		result, rejection := applySetSelectorGroupSelection(state, payload, currentVersion, now)
		return result, rejection, true
	case setRuntimeTargetTransferPausedPayload:
		result, rejection := applySetRuntimeTargetTransferPaused(state, payload, currentVersion)
		return result, rejection, true
	case clearRuntimeTargetMutationPayload:
		result, rejection := applyClearRuntimeTargetMutation(state, payload, now, currentVersion)
		return result, rejection, true
	case upsertRuntimePolicyMutationPayload:
		stored, ok := store.state.Profiles[payload.ProfileID]
		if !ok {
			return reject("not_found", "profile %q not found", payload.ProfileID)
		}
		paths := availablePaths(stored.Profile)
		previous, existed := store.state.RuntimePolicy[payload.ProfileID]
		if existed {
			previous = cloneRuntimePolicy(previous)
		}
		var policy model.RuntimePolicy
		if payload.Policy != nil {
			if store.state.RoutingPolicyAuthority.MigrationState == model.RoutingPolicyMigrationAdopted {
				return reject("failed_precondition", "legacy runtime-policy command is disabled after authority adoption")
			}
			policy = runtimePolicyFromMutationCommand(*payload.Policy, payload.ProfileID, paths)
			setLegacyRoutingPolicyProjection(&store.state, stored.Profile, policy)
		} else {
			if store.state.RoutingPolicyAuthority.MigrationState != model.RoutingPolicyMigrationAdopted {
				return reject("failed_precondition", "routing-policy authority migration is incomplete")
			}
			current, exists := store.state.RoutingPolicy[payload.ProfileID]
			if !exists || !validPayloadFingerprint(current.PolicySHA256) {
				return reject("failed_precondition", "current routing-policy bundle is unavailable")
			}
			expectedProfileHash := ""
			expectedPolicyHash := ""
			if payload.BuiltIn != nil {
				expectedProfileHash = payload.BuiltIn.ExpectedProfileContentSHA256
				expectedPolicyHash = payload.BuiltIn.ExpectedCurrentPolicySHA256
			} else {
				expectedProfileHash = payload.Custom.ExpectedProfileContentSHA256
				expectedPolicyHash = payload.Custom.ExpectedCurrentPolicySHA256
			}
			if stored.Profile == nil || stored.Profile.ContentSHA256 != expectedProfileHash ||
				current.PolicySHA256 != expectedPolicyHash {
				return reject("conflict", "routing-policy profile or current-policy fence changed")
			}
			var bundle model.RoutingPolicyBundle
			if payload.BuiltIn != nil {
				var selected *model.PathRef
				if payload.BuiltIn.SelectedProxyPath != nil {
					path, pathErr := modelPathFromRuntimeMutation(*payload.BuiltIn.SelectedProxyPath)
					if pathErr != nil {
						return reject("invalid_payload", "selected proxy path is invalid")
					}
					selected = &path
				}
				resolution, resolveErr := policycatalog.Resolve(
					stored.Profile,
					model.BuiltInPolicyRef{ID: payload.BuiltIn.Ref.ID, Version: payload.BuiltIn.Ref.Version},
					policycatalog.ResolveOptions{SelectedProxyPath: selected},
				)
				if resolveErr != nil {
					return reject("invalid_payload", "%s", resolveErr.Error())
				}
				if resolution.Bundle == nil || resolution.Compatibility != model.RoutingPolicyCompatibilityApplicable {
					return reject("failed_precondition", "built-in policy requires an applicable exact path selection")
				}
				bundle = model.CloneRoutingPolicyBundle(*resolution.Bundle)
				bundle.MigrationState = model.RoutingPolicyMigrationAdopted
			} else {
				candidates, pathErr := runtimeMutationPaths(payload.Custom.RuntimePolicy.CandidatePaths)
				if pathErr != nil {
					return reject("invalid_payload", "%s", pathErr.Error())
				}
				known := knownPathMap(paths)
				for _, candidate := range candidates {
					if _, exists := known[pathKey(candidate)]; !exists {
						return reject("failed_precondition", "custom routing policy contains a path outside the exact Profile")
					}
				}
				policy = runtimePolicyFromMutationCommand(payload.Custom.RuntimePolicy, payload.ProfileID, paths)
				dynamicRulesEnabled := *payload.Custom.DynamicRulesEnabled
				bundle = model.RoutingPolicyBundle{
					ProfileID:                    payload.ProfileID,
					Mode:                         model.RoutingPolicyModeCustom,
					RuntimePolicy:                policy,
					DynamicRulesEnabled:          &dynamicRulesEnabled,
					ResolvedProfileContentSHA256: stored.Profile.ContentSHA256,
					Compatibility:                model.RoutingPolicyCompatibilityApplicable,
					MigrationState:               model.RoutingPolicyMigrationAdopted,
				}
				hash, hashErr := policycatalog.CanonicalPolicySHA256(bundle)
				if hashErr != nil {
					return reject("invalid_payload", "custom routing policy could not be canonicalized")
				}
				bundle.PolicySHA256 = hash
			}
			policy = cloneRuntimePolicy(bundle.RuntimePolicy)
			store.state.RoutingPolicy[payload.ProfileID] = bundle
			store.state.RuntimePolicy[payload.ProfileID] = policy
		}
		previousEffective := defaultRuntimePolicy(payload.ProfileID, paths)
		if existed {
			previousEffective = normalizeRuntimePolicy(previous, payload.ProfileID, paths)
		}
		store.state.RuntimePolicy[payload.ProfileID] = policy
		if !policy.Enabled || runtimePolicyLearningSemanticsChanged(previousEffective, policy) {
			store.state.DecisionCache[payload.ProfileID] = nil
			store.state.MetricSamples[payload.ProfileID] = nil
			delete(
				store.state.MetricSampleRetentionSaturated,
				payload.ProfileID,
			)
		}
		if !existed || !reflect.DeepEqual(previous, policy) {
			action := "create"
			rollback := "edit_policy"
			var previousPolicy *model.RuntimePolicy
			if existed {
				action = "update"
				rollback = "restore_policy"
				copy := cloneRuntimePolicy(previous)
				previousPolicy = &copy
			}
			appendRuntimeChangeLocked(store, payload.ProfileID, model.RuntimeChange{
				Kind:                  "runtime_policy",
				Action:                action,
				Summary:               runtimePolicySummary(policy),
				RollbackAction:        rollback,
				PreviousRuntimePolicy: previousPolicy,
				CreatedAt:             now.Unix(),
			})
		}
		return commit(payload.ProfileID)

	case upsertRuleOverlayMutationPayload:
		stored, ok := store.state.Profiles[payload.ProfileID]
		if !ok {
			return reject("not_found", "profile %q not found", payload.ProfileID)
		}
		if !configurationRevisionMatches(store, payload.ProfileID, payload.ExpectedConfigurationRevision) {
			return reject("conflict", "configuration changed; review the rule against the current configuration")
		}
		paths := availablePaths(stored.Profile)
		rules := store.state.RuleOverlays[payload.ProfileID]
		if payload.Create != nil {
			rule := runtimeRuleOverlay(*payload.Create, payload.ProfileID, "rule_"+shortHash([]byte(validated.request.LogicalID)), now)
			rule = normalizeRuleFieldsAt(rule, payload.ProfileID, paths, false, now.Unix())
			for _, existing := range rules {
				if existing.ID == rule.ID {
					return reject("conflict", "rule %q already exists", rule.ID)
				}
			}
			store.state.RuleOverlays[payload.ProfileID] = append(rules, rule)
			clearLearningForOverlay(store, payload.ProfileID, rule)
			appendRuntimeChangeLocked(store, payload.ProfileID, model.RuntimeChange{
				Kind:           "rule_overlay",
				Action:         "create",
				TargetID:       rule.ID,
				MatchKind:      rule.Kind,
				MatchValue:     rule.Value,
				Summary:        ruleOverlaySummary(rule),
				RollbackAction: "delete_rule",
				CreatedAt:      now.Unix(),
			})
			return commit(payload.ProfileID)
		}

		index := -1
		for i, existing := range rules {
			if existing.ID == payload.Update.RuleID {
				index = i
				break
			}
		}
		if index < 0 {
			return reject("not_found", "rule %q not found", payload.Update.RuleID)
		}
		previous := rules[index]
		rule := runtimeRuleOverlay(payload.Update.Rule, payload.ProfileID, payload.Update.RuleID, now)
		if previous.CreatedAt > 0 {
			rule.CreatedAt = previous.CreatedAt
		}
		rule = normalizeRuleFieldsAt(rule, payload.ProfileID, paths, false, now.Unix())
		clearLearningForOverlay(store, payload.ProfileID, previous)
		rules[index] = rule
		store.state.RuleOverlays[payload.ProfileID] = rules
		clearLearningForOverlay(store, payload.ProfileID, rule)
		if !reflect.DeepEqual(previous, rule) {
			copy := previous
			appendRuntimeChangeLocked(store, payload.ProfileID, model.RuntimeChange{
				Kind:                "rule_overlay",
				Action:              "update",
				TargetID:            rule.ID,
				MatchKind:           rule.Kind,
				MatchValue:          rule.Value,
				Summary:             ruleOverlaySummary(rule),
				RollbackAction:      "restore_rule",
				PreviousRuleOverlay: &copy,
				CreatedAt:           now.Unix(),
			})
		}
		return commit(payload.ProfileID)

	case deleteRuleOverlayMutationPayload:
		if _, ok := store.state.Profiles[payload.ProfileID]; !ok {
			return reject("not_found", "profile %q not found", payload.ProfileID)
		}
		if !configurationRevisionMatches(store, payload.ProfileID, payload.ExpectedConfigurationRevision) {
			return reject("conflict", "configuration changed; review the rule against the current configuration")
		}
		rules := store.state.RuleOverlays[payload.ProfileID]
		index := -1
		for i, rule := range rules {
			if rule.ID == payload.RuleID {
				index = i
				break
			}
		}
		if index < 0 {
			return reject("not_found", "rule %q not found", payload.RuleID)
		}
		deleted := rules[index]
		clearLearningForOverlay(store, payload.ProfileID, deleted)
		store.state.RuleOverlays[payload.ProfileID] = append(rules[:index], rules[index+1:]...)
		copy := deleted
		appendRuntimeChangeLocked(store, payload.ProfileID, model.RuntimeChange{
			Kind:                "rule_overlay",
			Action:              "delete",
			TargetID:            deleted.ID,
			MatchKind:           deleted.Kind,
			MatchValue:          deleted.Value,
			Summary:             ruleOverlaySummary(deleted),
			RollbackAction:      "restore_rule",
			PreviousRuleOverlay: &copy,
			CreatedAt:           now.Unix(),
		})
		return commit(payload.ProfileID)

	case clearDecisionCacheMutationPayload:
		if _, ok := store.state.Profiles[payload.ProfileID]; !ok {
			return reject("not_found", "profile %q not found", payload.ProfileID)
		}
		removedCaches := 0
		removedSamples := 0
		var previousCache *model.DecisionCache
		var matchKind, matchValue, action string
		if payload.All != nil {
			action = "clear_all"
			removedCaches = len(store.state.DecisionCache[payload.ProfileID])
			removedSamples = len(store.state.MetricSamples[payload.ProfileID])
			store.state.DecisionCache[payload.ProfileID] = nil
			store.state.MetricSamples[payload.ProfileID] = nil
			delete(
				store.state.MetricSampleRetentionSaturated,
				payload.ProfileID,
			)
		} else {
			action = "clear_match"
			matchKind, _ = runtimeMutationMatchKind(payload.Match.MatchKind)
			matchValue = payload.Match.MatchValue
			caches := store.state.DecisionCache[payload.ProfileID]
			filtered := make([]model.DecisionCache, 0, len(caches))
			for _, cache := range caches {
				if strings.EqualFold(cache.MatchKind, matchKind) && cache.MatchValue == matchValue {
					removedCaches++
					if previousCache == nil {
						copy := cache
						previousCache = &copy
					}
					continue
				}
				filtered = append(filtered, cache)
			}
			store.state.DecisionCache[payload.ProfileID] = filtered
			before := len(store.state.MetricSamples[payload.ProfileID])
			store.state.MetricSamples[payload.ProfileID] = filterMetricSamples(
				store.state.MetricSamples[payload.ProfileID],
				matchKind,
				matchValue,
			)
			removedSamples = before - len(store.state.MetricSamples[payload.ProfileID])
		}
		if removedCaches > 0 || removedSamples > 0 {
			rollback := "learn_again"
			if previousCache != nil {
				rollback = "restore_cache"
			}
			appendRuntimeChangeLocked(store, payload.ProfileID, model.RuntimeChange{
				Kind:                  "decision_cache",
				Action:                action,
				TargetID:              decisionCacheTargetID(previousCache),
				MatchKind:             matchKind,
				MatchValue:            matchValue,
				SelectedPath:          decisionCacheSelectedPath(previousCache),
				Summary:               fmt.Sprintf("removed_caches=%d removed_samples=%d", removedCaches, removedSamples),
				RollbackAction:        rollback,
				PreviousDecisionCache: previousCache,
				CreatedAt:             now.Unix(),
			})
		}
		return commit(payload.ProfileID)

	case restoreDecisionCacheMutationPayload:
		stored, ok := store.state.Profiles[payload.ProfileID]
		if !ok {
			return reject("not_found", "profile %q not found", payload.ProfileID)
		}
		var source *model.RuntimeChange
		changes := store.state.RuntimeChanges[payload.ProfileID]
		for index := len(changes) - 1; index >= 0; index-- {
			if changes[index].ID == payload.RuntimeChangeID {
				copy := changes[index]
				source = &copy
				break
			}
		}
		if source == nil {
			return reject("not_found", "runtime change %q not found", payload.RuntimeChangeID)
		}
		if source.Kind != "decision_cache" || source.Action != "clear_match" || source.PreviousDecisionCache == nil {
			return reject("failed_precondition", "runtime change %q has no restorable cache snapshot", payload.RuntimeChangeID)
		}
		paths := availablePaths(stored.Profile)
		policy, exists := store.state.RuntimePolicy[payload.ProfileID]
		if !exists {
			policy = defaultRuntimePolicy(payload.ProfileID, paths)
		} else {
			policy = normalizeRuntimePolicy(policy, payload.ProfileID, paths)
		}
		if !policy.Enabled {
			return reject("failed_precondition", "runtime policy is disabled")
		}
		cache, ok := normalizeRestoredDecisionCacheAt(
			*source.PreviousDecisionCache,
			payload.ProfileID,
			policy,
			paths,
			now,
		)
		if !ok {
			return reject("failed_precondition", "runtime change %q contains an invalid cache snapshot", payload.RuntimeChangeID)
		}
		store.state.RuntimePolicy[payload.ProfileID] = policy
		if store.state.RoutingPolicyAuthority.MigrationState != model.RoutingPolicyMigrationAdopted {
			setLegacyRoutingPolicyProjection(&store.state, stored.Profile, policy)
		}
		filtered := make([]model.DecisionCache, 0, len(store.state.DecisionCache[payload.ProfileID]))
		for _, existing := range store.state.DecisionCache[payload.ProfileID] {
			if existing.ID == cache.ID || existing.MatchKind == cache.MatchKind && existing.MatchValue == cache.MatchValue {
				continue
			}
			filtered = append(filtered, existing)
		}
		store.state.DecisionCache[payload.ProfileID] = append(filtered, cache)
		appendRuntimeChangeLocked(store, payload.ProfileID, model.RuntimeChange{
			Kind:           "decision_cache",
			Action:         "restore",
			TargetID:       cache.ID,
			MatchKind:      cache.MatchKind,
			MatchValue:     cache.MatchValue,
			SelectedPath:   runtimeChangePathLabel(cache.SelectedPath),
			Summary:        fmt.Sprintf("restored_path=%s source_change=%s", runtimeChangePathLabel(cache.SelectedPath), payload.RuntimeChangeID),
			RollbackAction: "clear_cache",
			CreatedAt:      now.Unix(),
		})
		return commit(payload.ProfileID)

	case clearRuntimeDiagnosticsMutationPayload:
		if _, ok := store.state.Profiles[payload.ProfileID]; !ok {
			return reject("not_found", "profile %q not found", payload.ProfileID)
		}
		removedObservations := len(store.state.Observations[payload.ProfileID])
		removedSamples := len(store.state.MetricSamples[payload.ProfileID])
		removedCaches := len(store.state.DecisionCache[payload.ProfileID])
		store.state.Observations[payload.ProfileID] = nil
		store.state.MetricSamples[payload.ProfileID] = nil
		delete(
			store.state.MetricSampleRetentionSaturated,
			payload.ProfileID,
		)
		store.state.DecisionCache[payload.ProfileID] = nil
		if removedObservations > 0 || removedSamples > 0 || removedCaches > 0 {
			appendRuntimeChangeLocked(store, payload.ProfileID, model.RuntimeChange{
				Kind:           "runtime_diagnostics",
				Action:         "clear",
				Summary:        fmt.Sprintf("removed_observations=%d removed_samples=%d removed_caches=%d", removedObservations, removedSamples, removedCaches),
				RollbackAction: "collect_again",
				CreatedAt:      now.Unix(),
			})
		}
		return commit(payload.ProfileID)
	default:
		return nil, nil, false
	}
}

// Decision caches and metric samples are derived under one complete learning policy. Reusing
// them after any input to that policy changes can keep a path that is no longer a candidate or
// immediately reconstruct a decision from evidence gathered under different probe semantics.
// Log level only controls projection/diagnostic detail, so it deliberately preserves learning.
func runtimePolicyLearningSemanticsChanged(previous model.RuntimePolicy, next model.RuntimePolicy) bool {
	return previous.Enabled != next.Enabled ||
		!reflect.DeepEqual(previous.CandidatePaths, next.CandidatePaths) ||
		previous.Strategy != next.Strategy ||
		previous.CacheTTLSeconds != next.CacheTTLSeconds ||
		previous.SuspectThreshold != next.SuspectThreshold ||
		previous.ProbeTimeoutMS != next.ProbeTimeoutMS ||
		previous.ProbeExpected != next.ProbeExpected ||
		previous.BandwidthBytes != next.BandwidthBytes
}

func runtimeRuleOverlay(
	command ruleOverlayMutationCommand,
	profileID string,
	ruleID string,
	now time.Time,
) model.RuleOverlay {
	paths, _ := runtimeMutationPaths(command.CandidatePaths)
	strategy, _ := runtimeMutationStrategy(command.Strategy)
	var fixed *model.PathRef
	if command.FixedPath != nil {
		path, _ := modelPathFromRuntimeMutation(*command.FixedPath)
		fixed = &path
	}
	return model.RuleOverlay{
		ID:              ruleID,
		ProfileID:       profileID,
		Name:            command.Name,
		Enabled:         *command.Enabled,
		Kind:            runtimeMutationMatchKindValue(command.Kind),
		Value:           command.Value,
		CandidatePaths:  paths,
		Strategy:        strategy,
		CacheTTLSeconds: int64(command.CacheTTLSeconds),
		FixedPath:       fixed,
		CreatedAt:       now.Unix(),
		UpdatedAt:       now.Unix(),
	}
}

func runtimeMutationMatchKindValue(value string) string {
	kind, _ := runtimeMutationMatchKind(value)
	return kind
}
