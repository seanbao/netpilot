package appservice

import (
	"sync/atomic"
	"testing"

	"github.com/seanbao/netpilot/internal/model"
)

var runtimeMutationTestNonce atomic.Int64

func executeRuntimeMutationCommandForTest(
	t *testing.T,
	svc *Service,
	operation CoreMutationOperation,
	payload any,
) *CoreMutationOutcome {
	t.Helper()
	nonce := int(runtimeMutationTestNonce.Add(1)) + 10_000
	request := mutationRequestForTest(t, mutationTestNow, nonce, operation, payload)
	return executeMutationForTest(t, svc, request, mutationTestNow)
}

func commitRuntimeMutationCommandForTest(
	t *testing.T,
	svc *Service,
	profileID string,
	operation CoreMutationOperation,
	payload any,
) *model.RuntimeConfig {
	t.Helper()
	outcome := executeRuntimeMutationCommandForTest(t, svc, operation, payload)
	if outcome.State != MutationStateCommitted ||
		!outcome.Terminal ||
		outcome.Replayed ||
		outcome.DurabilityUncertain {
		t.Fatalf("%s outcome = %#v, want a new terminal commit", operation, outcome)
	}
	if got := mutationResultProfileIDForTest(t, outcome); got != profileID {
		t.Fatalf("%s result profile = %q, want %q", operation, got, profileID)
	}
	config := runtimeConfigForMutationTest(t, svc, profileID)
	if config.StateVersion.Generation != outcome.StateVersion.Generation {
		t.Fatalf(
			"%s hydrated generation = %d, want committed %d",
			operation,
			config.StateVersion.Generation,
			outcome.StateVersion.Generation,
		)
	}
	return config
}

func upsertRuntimePolicyForTest(
	t *testing.T,
	svc *Service,
	profileID string,
	policy model.RuntimePolicy,
) *model.RuntimeConfig {
	t.Helper()
	payload := runtimePolicyMutationPayloadForTest(t, svc, profileID, policy)
	return commitRuntimeMutationCommandForTest(
		t,
		svc,
		profileID,
		CoreMutationUpsertRuntimePolicy,
		payload,
	)
}

func createRuleOverlayForTest(
	t *testing.T,
	svc *Service,
	profileID string,
	rule model.RuleOverlay,
) (*model.RuntimeConfig, string) {
	t.Helper()
	if rule.ID != "" {
		t.Fatalf("typed rule create must not supply a client-owned ID %q", rule.ID)
	}
	before := runtimeConfigForMutationTest(t, svc, profileID)
	existing := make(map[string]struct{}, len(before.RuleOverlays))
	for _, item := range before.RuleOverlays {
		existing[item.ID] = struct{}{}
	}
	payload := upsertRuleOverlayMutationPayload{
		ProfileID: profileID,
		Create:    runtimeRuleMutationCommandForTest(t, svc, profileID, rule),
	}
	config := commitRuntimeMutationCommandForTest(
		t,
		svc,
		profileID,
		CoreMutationUpsertRuleOverlay,
		payload,
	)
	createdID := ""
	for _, item := range config.RuleOverlays {
		if _, ok := existing[item.ID]; ok {
			continue
		}
		if createdID != "" {
			t.Fatalf("typed rule create added multiple rules: %#v", config.RuleOverlays)
		}
		createdID = item.ID
	}
	if createdID == "" {
		t.Fatalf("typed rule create did not add a rule: %#v", config.RuleOverlays)
	}
	return config, createdID
}

func updateRuleOverlayForTest(
	t *testing.T,
	svc *Service,
	profileID string,
	ruleID string,
	rule model.RuleOverlay,
) *model.RuntimeConfig {
	t.Helper()
	if ruleID == "" {
		t.Fatal("typed rule update requires the Core-owned rule ID")
	}
	payload := upsertRuleOverlayMutationPayload{
		ProfileID: profileID,
		Update: &updateRuleOverlayMutationCommand{
			RuleID: ruleID,
			Rule:   *runtimeRuleMutationCommandForTest(t, svc, profileID, rule),
		},
	}
	return commitRuntimeMutationCommandForTest(
		t,
		svc,
		profileID,
		CoreMutationUpsertRuleOverlay,
		payload,
	)
}

func deleteRuleOverlayForTest(
	t *testing.T,
	svc *Service,
	profileID string,
	ruleID string,
) *model.RuntimeConfig {
	t.Helper()
	return commitRuntimeMutationCommandForTest(
		t,
		svc,
		profileID,
		CoreMutationDeleteRuleOverlay,
		deleteRuleOverlayMutationPayload{ProfileID: profileID, RuleID: ruleID},
	)
}

func clearDecisionCacheMatchForTest(
	t *testing.T,
	svc *Service,
	profileID string,
	matchKind string,
	matchValue string,
) *model.RuntimeConfig {
	t.Helper()
	return commitRuntimeMutationCommandForTest(
		t,
		svc,
		profileID,
		CoreMutationClearDecisionCache,
		clearDecisionCacheMutationPayload{
			ProfileID: profileID,
			Match: &decisionCacheMatchMutation{
				MatchKind:  runtimeMutationMatchKindEnumForTest(t, matchKind),
				MatchValue: matchValue,
			},
		},
	)
}

func clearAllDecisionCacheForTest(
	t *testing.T,
	svc *Service,
	profileID string,
) *model.RuntimeConfig {
	t.Helper()
	return commitRuntimeMutationCommandForTest(
		t,
		svc,
		profileID,
		CoreMutationClearDecisionCache,
		clearDecisionCacheMutationPayload{
			ProfileID: profileID,
			All:       &clearAllDecisionCacheMutation{},
		},
	)
}

func restoreDecisionCacheForTest(
	t *testing.T,
	svc *Service,
	profileID string,
	runtimeChangeID string,
) *model.RuntimeConfig {
	t.Helper()
	return commitRuntimeMutationCommandForTest(
		t,
		svc,
		profileID,
		CoreMutationRestoreDecisionCache,
		restoreDecisionCacheMutationPayload{
			ProfileID:       profileID,
			RuntimeChangeID: runtimeChangeID,
		},
	)
}

func clearRuntimeDiagnosticsForTest(
	t *testing.T,
	svc *Service,
	profileID string,
) *model.RuntimeConfig {
	t.Helper()
	return commitRuntimeMutationCommandForTest(
		t,
		svc,
		profileID,
		CoreMutationClearRuntimeDiagnostics,
		clearRuntimeDiagnosticsMutationPayload{ProfileID: profileID},
	)
}

func runtimePolicyMutationPayloadForTest(
	t *testing.T,
	svc *Service,
	profileID string,
	policy model.RuntimePolicy,
) upsertRuntimePolicyMutationPayload {
	t.Helper()
	paths := policy.CandidatePaths
	if len(paths) == 0 {
		paths = runtimeConfigForMutationTest(t, svc, profileID).AvailablePaths
	}
	strategy := policy.Strategy
	if strategy == "" {
		strategy = defaultStrategy
	}
	logLevel := policy.LogLevel
	if logLevel == "" {
		logLevel = defaultRuntimeLogLevel
	}
	cacheTTL := policy.CacheTTLSeconds
	if cacheTTL <= 0 {
		cacheTTL = defaultCacheTTLSeconds
	}
	suspectThreshold := policy.SuspectThreshold
	if suspectThreshold <= 0 {
		suspectThreshold = 2
	}
	probeTimeout := policy.ProbeTimeoutMS
	if probeTimeout <= 0 {
		probeTimeout = defaultProbeTimeoutMS
	}
	probeExpected := policy.ProbeExpected
	if probeExpected == "" {
		probeExpected = "auto"
	}
	bandwidthBytes := policy.BandwidthBytes
	if bandwidthBytes <= 0 {
		bandwidthBytes = 512 * 1024
	}
	enabled := policy.Enabled
	return upsertRuntimePolicyMutationPayload{
		ProfileID: profileID,
		Policy: &runtimePolicyMutationCommand{
			BandwidthBytes:   uint64(bandwidthBytes),
			CacheTTLSeconds:  uint64(cacheTTL),
			CandidatePaths:   runtimeMutationPathsForTest(t, paths),
			Enabled:          &enabled,
			LogLevel:         runtimeMutationLogLevelEnumForTest(t, logLevel),
			ProbeExpected:    probeExpected,
			ProbeTimeoutMS:   uint32(probeTimeout),
			Strategy:         runtimeMutationStrategyEnumForTest(t, strategy),
			SuspectThreshold: uint32(suspectThreshold),
		},
	}
}

func runtimeRuleMutationCommandForTest(
	t *testing.T,
	svc *Service,
	profileID string,
	rule model.RuleOverlay,
) *ruleOverlayMutationCommand {
	t.Helper()
	paths := rule.CandidatePaths
	if len(paths) == 0 && rule.FixedPath == nil {
		paths = runtimeConfigForMutationTest(t, svc, profileID).AvailablePaths
	}
	strategy := rule.Strategy
	if strategy == "" {
		strategy = defaultStrategy
	}
	cacheTTL := rule.CacheTTLSeconds
	if cacheTTL <= 0 {
		cacheTTL = defaultCacheTTLSeconds
	}
	enabled := rule.Enabled
	command := &ruleOverlayMutationCommand{
		CacheTTLSeconds: uint64(cacheTTL),
		CandidatePaths:  runtimeMutationPathsForTest(t, paths),
		Enabled:         &enabled,
		Kind:            runtimeMutationMatchKindEnumForTest(t, rule.Kind),
		Name:            rule.Name,
		Strategy:        runtimeMutationStrategyEnumForTest(t, strategy),
		Value:           rule.Value,
	}
	if rule.FixedPath != nil {
		fixed := runtimeMutationPathForTest(t, *rule.FixedPath)
		command.FixedPath = &fixed
	}
	return command
}

func runtimeMutationPathsForTest(t *testing.T, paths []model.PathRef) []runtimeMutationPath {
	t.Helper()
	result := make([]runtimeMutationPath, 0, len(paths))
	for _, path := range paths {
		result = append(result, runtimeMutationPathForTest(t, path))
	}
	return result
}

func runtimeMutationPathForTest(t *testing.T, path model.PathRef) runtimeMutationPath {
	t.Helper()
	switch path.Type {
	case "direct":
		if path.Name != "" {
			t.Fatalf("direct test path must not carry a name: %#v", path)
		}
		return runtimeMutationPath{Type: "PATH_TYPE_DIRECT"}
	case "proxy_group":
		return runtimeMutationPath{Type: "PATH_TYPE_PROXY_GROUP", Name: path.Name}
	case "node":
		return runtimeMutationPath{Type: "PATH_TYPE_NODE", Name: path.Name}
	default:
		t.Fatalf("unsupported typed test path: %#v", path)
		return runtimeMutationPath{}
	}
}

func runtimeMutationStrategyEnumForTest(t *testing.T, value string) string {
	t.Helper()
	switch value {
	case "balanced":
		return "RUNTIME_STRATEGY_BALANCED"
	case "manual_order":
		return "RUNTIME_STRATEGY_MANUAL_ORDER"
	case "latency_first":
		return "RUNTIME_STRATEGY_LATENCY_FIRST"
	case "bandwidth_first":
		return "RUNTIME_STRATEGY_BANDWIDTH_FIRST"
	case "sticky":
		return "RUNTIME_STRATEGY_STICKY"
	default:
		t.Fatalf("unsupported typed test strategy %q", value)
		return ""
	}
}

func runtimeMutationLogLevelEnumForTest(t *testing.T, value string) string {
	t.Helper()
	switch value {
	case "error":
		return "RUNTIME_LOG_LEVEL_ERROR"
	case "info":
		return "RUNTIME_LOG_LEVEL_INFO"
	case "debug":
		return "RUNTIME_LOG_LEVEL_DEBUG"
	default:
		t.Fatalf("unsupported typed test log level %q", value)
		return ""
	}
}

func runtimeMutationMatchKindEnumForTest(t *testing.T, value string) string {
	t.Helper()
	switch value {
	case "MATCH":
		return "RUNTIME_MATCH_KIND_MATCH"
	case "DOMAIN":
		return "RUNTIME_MATCH_KIND_DOMAIN"
	case "DOMAIN-SUFFIX":
		return "RUNTIME_MATCH_KIND_DOMAIN_SUFFIX"
	case "DOMAIN-KEYWORD":
		return "RUNTIME_MATCH_KIND_DOMAIN_KEYWORD"
	case "IP-CIDR":
		return "RUNTIME_MATCH_KIND_IP_CIDR"
	case "IP-CIDR6":
		return "RUNTIME_MATCH_KIND_IP_CIDR6"
	default:
		t.Fatalf("unsupported typed test match kind %q", value)
		return ""
	}
}
