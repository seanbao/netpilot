package contractschema

import (
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strconv"
	"strings"
	"testing"
	"time"

	"google.golang.org/protobuf/encoding/protojson"
	"google.golang.org/protobuf/proto"
	"google.golang.org/protobuf/reflect/protodesc"
	"google.golang.org/protobuf/reflect/protoreflect"
	"google.golang.org/protobuf/reflect/protoregistry"
	"google.golang.org/protobuf/types/descriptorpb"
	"google.golang.org/protobuf/types/dynamicpb"
)

const (
	contractRoot          = "../../contracts"
	schemaRoot            = contractRoot + "/netpilot/v1"
	contractPackage       = "netpilot.v1."
	protocolVersion       = 1
	canonicalFixtureCount = 223
)

var fixtureMutationOperations = map[protoreflect.Name]protoreflect.EnumNumber{
	"save_profile":                             104,
	"activate_profile":                         106,
	"rename_profile":                           107,
	"delete_profile":                           108,
	"upsert_runtime_policy":                    111,
	"upsert_rule_overlay":                      112,
	"delete_rule_overlay":                      113,
	"clear_decision_cache":                     114,
	"restore_decision_cache":                   115,
	"clear_runtime_diagnostics":                116,
	"clear_runtime_target_evidence":            143,
	"adopt_legacy_routing_policy_authority":    132,
	"confirm_enhancement_grant":                159,
	"revoke_enhancement_grant":                 160,
	"clear_runtime_enhancement_target_cache":   163,
	"restore_runtime_enhancement_target_cache": 164,
	"set_runtime_target_transfer_paused":       165,
	"set_selector_group_selection":             166,
}

var fixtureHostCommandOperations = map[protoreflect.Name]protoreflect.EnumNumber{
	"update_ui_preferences":    204,
	"apply_tunnel_preferences": 205,
	"start_tunnel":             212,
	"stop_tunnel":              213,
	"recover_tunnel_session":   215,
}

var fixtureMutationOperationNumbers = map[protoreflect.EnumNumber]protoreflect.Name{
	104: "save_profile",
	106: "activate_profile",
	107: "rename_profile",
	108: "delete_profile",
	111: "upsert_runtime_policy",
	112: "upsert_rule_overlay",
	113: "delete_rule_overlay",
	114: "clear_decision_cache",
	115: "restore_decision_cache",
	116: "clear_runtime_diagnostics",
	143: "clear_runtime_target_evidence",
	132: "adopt_legacy_routing_policy_authority",
	159: "confirm_enhancement_grant",
	160: "revoke_enhancement_grant",
	163: "clear_runtime_enhancement_target_cache",
	164: "restore_runtime_enhancement_target_cache",
	165: "set_runtime_target_transfer_paused",
	166: "set_selector_group_selection",
	204: "update_ui_preferences",
	205: "apply_tunnel_preferences",
	212: "start_tunnel",
	213: "stop_tunnel",
	215: "recover_tunnel_session",
}

func TestDailyUseOperationsPreserveTypedConfigurationAndWorkingDocumentBoundaries(t *testing.T) {
	_, files := loadSchema(t)
	for name, fields := range map[string]map[protoreflect.Name]protoreflect.FieldNumber{
		"ProfileRevisionSummary":                   {"revision_id": 1, "source_name": 2, "content_sha256": 3, "saved_unix_seconds": 4, "node_count": 5, "rule_count": 6},
		"ProfileSubscriptionMetadata":              {"url": 1, "display_url": 2, "url_sha256": 3, "last_applied_unix_seconds": 4, "last_content_sha256": 5, "source_id": 6, "trusted_lan_https": 7},
		"GetProfileLifecycleRequest":               {"profile_id": 1},
		"GetProfileLifecycleResponse":              {"profile_id": 1, "configuration_revision": 2, "revisions": 3, "subscription": 4, "repair_state_revision": 5},
		"GetProfileRevisionRequest":                {"profile_id": 1, "revision_id": 2, "expected_configuration_revision": 3, "offset_bytes": 4, "max_chunk_bytes": 5},
		"GetProfileRevisionResponse":               {"backup_descriptor": 1, "offset_bytes": 2, "chunk": 3, "complete": 4},
		"ProfileUpdateCommand":                     {"profile_id": 1, "expected_configuration_revision": 2, "kind": 3, "source_name": 4, "content_descriptor": 5, "revision_id": 6, "subscription_url_sha256": 7, "expected_repair_state_revision": 8, "new_subscription_url": 9, "new_subscription_trusted_lan_https": 10, "expected_subscription_source_id": 11},
		"PreviewProfileUpdateRequest":              {"command": 1},
		"PreviewProfileUpdateResponse":             {"profile": 1, "expected_configuration_revision": 2, "preserves_user_configuration": 3, "restored_rule_count": 4, "warnings": 5, "expected_repair_state_revision": 6, "restored_repair_input_count": 7, "current_settings": 8, "candidate_settings": 9, "overlay_rules_changed": 10, "app_scope_selection_changed": 11},
		"ProfileUpdateSettingsSummary":             {"routing_policy": 1, "overlay_rule_count": 2, "app_scope_mode": 3, "app_scope_package_count": 4},
		"ApplyProfileUpdateRequest":                {"command": 1},
		"UpdateProfileSubscriptionRequest":         {"profile_id": 1, "expected_configuration_revision": 2, "url": 3, "trusted_lan_https": 4},
		"AppVpnScope":                              {"mode": 1, "package_names": 2},
		"GetAppVpnScopeRequest":                    {"profile_id": 1},
		"GetAppVpnScopeResponse":                   {"profile_id": 1, "scope": 2, "configuration_revision": 3},
		"UpdateAppVpnScopeRequest":                 {"profile_id": 1, "scope": 2, "expected_configuration_revision": 3},
		"ListInstalledAppsRequest":                 {},
		"InstalledApp":                             {"package_name": 1, "label": 2},
		"ListInstalledAppsResponse":                {"apps": 1},
		"RuleDraftKey":                             {"profile_id": 1, "rule_id": 2},
		"RuleDraftDocument":                        {"profile_id": 1, "rule_id": 2, "write_id": 3, "updated_unix_ms": 4, "json": 5},
		"RuleDraftMetadata":                        {"profile_id": 1, "rule_id": 2, "write_id": 3, "updated_unix_ms": 4, "content_size_bytes": 5, "content_sha256": 6},
		"ReadRuleDraftRequest":                     {"profile_id": 1, "rule_id": 2, "all_profiles_metadata": 3},
		"ReadRuleDraftResponse":                    {"documents": 1, "metadata": 2},
		"WriteRuleDraftRequest":                    {"document": 1, "expected_write_id": 2},
		"WriteRuleDraftResponse":                   {"document": 1},
		"DeleteRuleDraftRequest":                   {"key": 1, "expected_write_id": 2},
		"DeleteRuleDraftResponse":                  {},
		"FetchProfileSubscriptionRequest":          {"url": 1, "expected_url_sha256": 2, "trusted_lan_https": 3},
		"FetchProfileSubscriptionResponse":         {"lease": 1, "source_url_sha256": 2},
		"ProfileSubscriptionCheckSettingsRequest":  {"profile_id": 1, "expected_url_sha256": 2, "enabled": 3, "expected_source_id": 4},
		"ProfileSubscriptionCheckSettingsResponse": {"profile_id": 1, "url_sha256": 2, "enabled": 3, "last_checked_unix_ms": 4, "status": 5, "source_id": 6},
	} {
		assertExactFields(t, messageDescriptor(t, files, protoreflect.Name(name)), fields)
	}
	for name, fieldNames := range map[string][]protoreflect.Name{
		"ProfileUpdateCommand":             {"profile_id"},
		"UpdateProfileSubscriptionRequest": {"url"},
		"ReadRuleDraftRequest":             {"rule_id"},
		"UpsertRuleOverlayRequest":         {"expected_configuration_revision"},
		"DeleteRuleOverlayRequest":         {"expected_configuration_revision"},
	} {
		for _, fieldName := range fieldNames {
			field := messageDescriptor(t, files, protoreflect.Name(name)).Fields().ByName(fieldName)
			if field.Kind() != protoreflect.StringKind || !field.HasOptionalKeyword() {
				t.Errorf("%s.%s must retain optional string presence", name, fieldName)
			}
		}
	}
	for _, item := range []struct{ message, field, target string }{
		{"ProfileUpdateCommand", "content_descriptor", "ProfileContentDescriptor"},
		{"GetProfileRevisionResponse", "backup_descriptor", "ProfileContentDescriptor"},
		{"FetchProfileSubscriptionResponse", "lease", "ProfileContentLease"},
		{"PrepareTunnelArtifactResponse", "app_scope", "AppVpnScope"},
		{"PreviewProfileUpdateResponse", "current_settings", "ProfileUpdateSettingsSummary"},
		{"PreviewProfileUpdateResponse", "candidate_settings", "ProfileUpdateSettingsSummary"},
		{"ProfileUpdateSettingsSummary", "routing_policy", "RoutingPolicyBundle"},
	} {
		field := messageDescriptor(t, files, protoreflect.Name(item.message)).Fields().ByName(protoreflect.Name(item.field))
		if messageName(field) != protoreflect.FullName(contractPackage+item.target) {
			t.Errorf("%s.%s must use typed %s", item.message, item.field, item.target)
		}
	}
	metadataQuery := messageDescriptor(t, files, "ReadRuleDraftRequest").Fields().ByName("all_profiles_metadata")
	if metadataQuery.Kind() != protoreflect.BoolKind || !metadataQuery.HasOptionalKeyword() || !metadataQuery.HasPresence() || metadataQuery.Cardinality() != protoreflect.Optional {
		t.Error("ReadRuleDraftRequest.all_profiles_metadata must require explicit boolean query presence")
	}
	enabled := messageDescriptor(t, files, "ProfileSubscriptionCheckSettingsRequest").Fields().ByName("enabled")
	if enabled.Kind() != protoreflect.BoolKind || !enabled.HasOptionalKeyword() || !enabled.HasPresence() {
		t.Error("ProfileSubscriptionCheckSettingsRequest.enabled must distinguish disabling from a read")
	}
	for _, item := range []struct {
		message, field protoreflect.Name
		number         protoreflect.FieldNumber
	}{
		{"ProfileSubscriptionMetadata", "source_id", 6},
		{"ProfileUpdateCommand", "expected_subscription_source_id", 11},
		{"ProfileSubscriptionCheckSettingsRequest", "expected_source_id", 4},
		{"ProfileSubscriptionCheckSettingsResponse", "source_id", 6},
	} {
		field := messageDescriptor(t, files, item.message).Fields().ByName(item.field)
		if field == nil || field.Kind() != protoreflect.StringKind || field.Number() != item.number {
			t.Errorf("%s.%s must preserve the subscription owner", item.message, item.field)
		}
	}
	for message, name := range map[protoreflect.Name]protoreflect.Name{
		"ProfileSubscriptionMetadata":      "trusted_lan_https",
		"ProfileUpdateCommand":             "new_subscription_trusted_lan_https",
		"UpdateProfileSubscriptionRequest": "trusted_lan_https",
		"FetchProfileSubscriptionRequest":  "trusted_lan_https",
	} {
		field := messageDescriptor(t, files, message).Fields().ByName(name)
		if field == nil || field.Kind() != protoreflect.BoolKind || field.HasPresence() || field.Cardinality() != protoreflect.Optional {
			t.Errorf("%s.%s must remain a singular implicit-presence boolean", message, name)
		}
	}
	metadata := messageDescriptor(t, files, "ReadRuleDraftResponse").Fields().ByName("metadata")
	if metadata.Cardinality() != protoreflect.Repeated || messageName(metadata) != contractPackage+"RuleDraftMetadata" {
		t.Error("ReadRuleDraftResponse.metadata must retain the typed bounded metadata list")
	}
	metadataSize := messageDescriptor(t, files, "RuleDraftMetadata").Fields().ByName("content_size_bytes")
	if metadataSize.Kind() != protoreflect.Uint32Kind || metadataSize.HasPresence() || metadataSize.Cardinality() != protoreflect.Optional {
		t.Error("RuleDraftMetadata.content_size_bytes must remain an implicit-presence uint32 byte count")
	}
	preview := messageDescriptor(t, files, "PreviewProfileUpdateResponse")
	for _, name := range []protoreflect.Name{"overlay_rules_changed", "app_scope_selection_changed"} {
		field := preview.Fields().ByName(name)
		if field.Kind() != protoreflect.BoolKind || !field.HasOptionalKeyword() || !field.HasPresence() || field.Cardinality() != protoreflect.Optional {
			t.Errorf("PreviewProfileUpdateResponse.%s must distinguish explicit false from an omitted review", name)
		}
	}
	settings := messageDescriptor(t, files, "ProfileUpdateSettingsSummary")
	for _, name := range []protoreflect.Name{"overlay_rule_count", "app_scope_package_count"} {
		field := settings.Fields().ByName(name)
		if field.Kind() != protoreflect.Uint32Kind || field.HasPresence() || field.Cardinality() != protoreflect.Optional || field.ContainingOneof() != nil {
			t.Errorf("ProfileUpdateSettingsSummary.%s must remain a singular implicit-presence uint32 count", name)
		}
	}
	appScopeMode := settings.Fields().ByName("app_scope_mode")
	if appScopeMode.Kind() != protoreflect.EnumKind || appScopeMode.Enum().FullName() != contractPackage+"AppVpnScopeMode" || appScopeMode.HasPresence() || appScopeMode.Cardinality() != protoreflect.Optional || appScopeMode.ContainingOneof() != nil {
		t.Error("ProfileUpdateSettingsSummary.app_scope_mode must retain the typed implicit-presence AppVpnScopeMode")
	}
	for _, item := range []struct{ message, field string }{{"GetProfileRevisionResponse", "chunk"}, {"RuleDraftDocument", "json"}} {
		field := messageDescriptor(t, files, protoreflect.Name(item.message)).Fields().ByName(protoreflect.Name(item.field))
		if field.Kind() != protoreflect.BytesKind {
			t.Errorf("%s.%s must remain bounded transport bytes", item.message, item.field)
		}
	}
	results := oneofDescriptor(t, files, "ExecuteResponse", "result")
	for _, operation := range []protoreflect.Name{"apply_profile_update", "update_profile_subscription", "update_app_vpn_scope"} {
		if messageName(results.Fields().ByName(operation)) != contractPackage+"RuntimeMutationResponse" {
			t.Errorf("%s must retain durable mutation receipt", operation)
		}
	}
}

func TestCommittedDescriptorAndSourceFingerprints(t *testing.T) {
	descriptorBytes := readFile(t, schemaRoot+"/schema.pb")
	wantDescriptorHash := strings.TrimSpace(string(readFile(t, schemaRoot+"/schema.fingerprint")))
	actualDescriptorHash := sha256.Sum256(descriptorBytes)
	if got := "sha256:" + hex.EncodeToString(actualDescriptorHash[:]); got != wantDescriptorHash {
		t.Fatalf("descriptor fingerprint = %q, want %q", got, wantDescriptorHash)
	}

	protoFiles, err := filepath.Glob(schemaRoot + "/*.proto")
	if err != nil {
		t.Fatalf("glob protobuf sources: %v", err)
	}
	sort.Strings(protoFiles)
	hasher := sha256.New()
	for _, path := range protoFiles {
		relative, err := filepath.Rel(contractRoot, path)
		if err != nil {
			t.Fatalf("relative protobuf path: %v", err)
		}
		hasher.Write([]byte(filepath.ToSlash(relative)))
		hasher.Write([]byte{0})
		hasher.Write(readFile(t, path))
		hasher.Write([]byte{0})
	}
	wantSourceHash := strings.TrimSpace(string(readFile(t, schemaRoot+"/schema-source.sha256")))
	if got := hex.EncodeToString(hasher.Sum(nil)); got != wantSourceHash {
		t.Fatalf("source fingerprint = %q, want %q; regenerate the descriptor", got, wantSourceHash)
	}
}

func TestOperationInventoryMatchesBothExecuteOneofs(t *testing.T) {
	_, files := loadSchema(t)
	operation := enumDescriptor(t, files, "Operation")
	requestOperation := oneofDescriptor(t, files, "ExecuteRequest", "operation")
	responseResult := oneofDescriptor(t, files, "ExecuteResponse", "result")

	expected := map[protoreflect.Name]protoreflect.EnumNumber{
		"OPERATION_INITIALIZE_CORE":                          100,
		"OPERATION_FLUSH_CORE":                               101,
		"OPERATION_CLOSE_CORE":                               102,
		"OPERATION_IMPORT_PROFILE":                           103,
		"OPERATION_SAVE_PROFILE":                             104,
		"OPERATION_LIST_PROFILES":                            105,
		"OPERATION_ACTIVATE_PROFILE":                         106,
		"OPERATION_RENAME_PROFILE":                           107,
		"OPERATION_DELETE_PROFILE":                           108,
		"OPERATION_PREPARE_TUNNEL_ARTIFACT":                  109,
		"OPERATION_GET_RUNTIME_CONFIG":                       110,
		"OPERATION_UPSERT_RUNTIME_POLICY":                    111,
		"OPERATION_UPSERT_RULE_OVERLAY":                      112,
		"OPERATION_DELETE_RULE_OVERLAY":                      113,
		"OPERATION_CLEAR_DECISION_CACHE":                     114,
		"OPERATION_RESTORE_DECISION_CACHE":                   115,
		"OPERATION_CLEAR_RUNTIME_DIAGNOSTICS":                116,
		"OPERATION_REPORT_METRIC_SAMPLES":                    117,
		"OPERATION_REPORT_RUNTIME_OBSERVATIONS":              118,
		"OPERATION_REDACT_TEXT":                              119,
		"OPERATION_QUERY_MUTATION":                           120,
		"OPERATION_LIST_MUTATIONS":                           121,
		"OPERATION_RECONCILE_EXPIRED_DECISION_CACHES":        122,
		"OPERATION_PLAN_RUNTIME_PATHS":                       123,
		"OPERATION_GET_PROFILE_CONTENT":                      124,
		"OPERATION_PUT_PROFILE_CONTENT":                      125,
		"OPERATION_PREVIEW_PROFILE_ARTIFACT":                 126,
		"OPERATION_LIST_RUNTIME_OBSERVATIONS":                127,
		"OPERATION_LIST_RUNTIME_METRIC_SAMPLES":              128,
		"OPERATION_LIST_RUNTIME_CHANGES":                     129,
		"OPERATION_GET_PROFILE_DETAIL":                       130,
		"OPERATION_LIST_BUILT_IN_POLICIES":                   131,
		"OPERATION_ADOPT_LEGACY_ROUTING_POLICY_AUTHORITY":    132,
		"OPERATION_BUILD_ROUTE_PLAN_SNAPSHOT":                133,
		"OPERATION_GET_PROFILE_LIFECYCLE":                    134,
		"OPERATION_GET_PROFILE_REVISION":                     135,
		"OPERATION_PREVIEW_PROFILE_UPDATE":                   136,
		"OPERATION_APPLY_PROFILE_UPDATE":                     137,
		"OPERATION_UPDATE_PROFILE_SUBSCRIPTION":              138,
		"OPERATION_GET_APP_VPN_SCOPE":                        139,
		"OPERATION_UPDATE_APP_VPN_SCOPE":                     140,
		"OPERATION_REPORT_RUNTIME_TARGET_EVIDENCE":           141,
		"OPERATION_READ_RUNTIME_TARGET_EVIDENCE":             142,
		"OPERATION_CLEAR_RUNTIME_TARGET_EVIDENCE":            143,
		"OPERATION_REPORT_RUNTIME_DNS_EVIDENCE":              144,
		"OPERATION_READ_RUNTIME_DNS_EVIDENCE":                145,
		"OPERATION_READ_RUNTIME_TEMPORARY_TARGET_ROUTE":      146,
		"OPERATION_PREVIEW_RUNTIME_TEMPORARY_TARGET_ROUTE":   147,
		"OPERATION_APPLY_RUNTIME_TEMPORARY_TARGET_ROUTE":     148,
		"OPERATION_REVOKE_RUNTIME_TEMPORARY_TARGET_ROUTE":    149,
		"OPERATION_READ_RUNTIME_PERSISTENT_REPAIRS":          150,
		"OPERATION_PREVIEW_RUNTIME_PERSISTENT_REPAIR":        151,
		"OPERATION_APPLY_RUNTIME_PERSISTENT_REPAIR":          152,
		"OPERATION_REVOKE_RUNTIME_PERSISTENT_REPAIR":         153,
		"OPERATION_SET_RUNTIME_PERSISTENT_REPAIR_ENABLED":    154,
		"OPERATION_READ_PROFILE_REPAIR_INPUTS":               155,
		"OPERATION_DELETE_PROFILE_REPAIR_INPUT":              156,
		"OPERATION_READ_ENHANCEMENT_GRANT_CHOICES":           157,
		"OPERATION_PREVIEW_ENHANCEMENT_GRANT":                158,
		"OPERATION_CONFIRM_ENHANCEMENT_GRANT":                159,
		"OPERATION_REVOKE_ENHANCEMENT_GRANT":                 160,
		"OPERATION_READ_ENHANCEMENT_GRANTS":                  161,
		"OPERATION_READ_RUNTIME_ENHANCEMENT_TARGET_CACHE":    162,
		"OPERATION_CLEAR_RUNTIME_ENHANCEMENT_TARGET_CACHE":   163,
		"OPERATION_RESTORE_RUNTIME_ENHANCEMENT_TARGET_CACHE": 164,
		"OPERATION_SET_RUNTIME_TARGET_TRANSFER_PAUSED":       165,
		"OPERATION_SET_SELECTOR_GROUP_SELECTION":             166,
		"OPERATION_READ_LIVE_SELECTOR_GROUPS":                167,
		"OPERATION_RECOVER_RUNTIME_DNS":                      225,
		"OPERATION_VERIFY_RUNTIME_TARGET":                    226,
		"OPERATION_TARGET_OPERATION_INTENT":                  227,
		"OPERATION_REPORT_UI_HEARTBEAT":                      200,
		"OPERATION_REPORT_UI_SESSION_END":                    201,
		"OPERATION_PROBE_PATHS":                              202,
		"OPERATION_LOAD_UI_PREFERENCES":                      203,
		"OPERATION_UPDATE_UI_PREFERENCES":                    204,
		"OPERATION_APPLY_TUNNEL_PREFERENCES":                 205,
		"OPERATION_GET_NOTIFICATION_PERMISSION_STATUS":       206,
		"OPERATION_ENSURE_NOTIFICATION_PERMISSION":           207,
		"OPERATION_OPEN_APP_SETTINGS":                        208,
		"OPERATION_OPEN_BATTERY_OPTIMIZATION_SETTINGS":       209,
		"OPERATION_EXPORT_DIAGNOSTICS":                       210,
		"OPERATION_PICK_PROFILE_FILE":                        211,
		"OPERATION_START_TUNNEL":                             212,
		"OPERATION_STOP_TUNNEL":                              213,
		"OPERATION_GET_TUNNEL_STATUS":                        214,
		"OPERATION_RECOVER_TUNNEL_SESSION":                   215,
		"OPERATION_QUERY_HOST_COMMAND":                       216,
		"OPERATION_LIST_HOST_COMMANDS":                       217,
		"OPERATION_GET_HOST_DIAGNOSTICS":                     218,
		"OPERATION_GET_HOST_SNAPSHOT":                        219,
		"OPERATION_LIST_INSTALLED_APPS":                      220,
		"OPERATION_READ_RULE_DRAFT":                          221,
		"OPERATION_WRITE_RULE_DRAFT":                         222,
		"OPERATION_DELETE_RULE_DRAFT":                        223,
		"OPERATION_FETCH_PROFILE_SUBSCRIPTION":               224,
		"OPERATION_PROFILE_SUBSCRIPTION_CHECK_SETTINGS":      228,
	}
	if got, want := operation.Values().Len()-1, len(expected); got != want {
		t.Fatalf("operation inventory size = %d, want %d", got, want)
	}
	for name, number := range expected {
		if value := operation.Values().ByName(name); value == nil || value.Number() != number {
			t.Errorf("%s = %v, want %d", name, value, number)
		}
	}
	for index := 0; index < operation.Values().Len(); index++ {
		value := operation.Values().Get(index)
		if value.Number() == 0 {
			continue
		}
		wireName := protoreflect.Name(strings.ToLower(strings.TrimPrefix(string(value.Name()), "OPERATION_")))
		requestField := requestOperation.Fields().ByNumber(protoreflect.FieldNumber(value.Number()))
		if requestField == nil || requestField.Name() != wireName {
			t.Errorf("%s request field = %v, want %s at number %d", value.Name(), requestField, wireName, value.Number())
		}
		responseField := responseResult.Fields().ByNumber(protoreflect.FieldNumber(value.Number()))
		if responseField == nil || responseField.Name() != wireName {
			t.Errorf("%s response field = %v, want %s at number %d", value.Name(), responseField, wireName, value.Number())
		}
	}
}

func TestCoreLifecycleAndRedactionOperationsHaveExactTypedSchemas(t *testing.T) {
	_, files := loadSchema(t)

	initialize := messageDescriptor(t, files, "InitializeCoreRequest")
	assertExactFields(t, initialize, map[protoreflect.Name]protoreflect.FieldNumber{"data_dir": 1})
	dataDir := initialize.Fields().ByName("data_dir")
	if dataDir.Kind() != protoreflect.StringKind || dataDir.HasPresence() {
		t.Fatalf("InitializeCoreRequest.data_dir kind/presence = %s/%t, want string/false", dataDir.Kind(), dataDir.HasPresence())
	}
	for _, name := range []protoreflect.Name{"FlushCoreRequest", "CloseCoreRequest"} {
		assertExactFields(t, messageDescriptor(t, files, name), map[protoreflect.Name]protoreflect.FieldNumber{})
	}
	lifecycle := messageDescriptor(t, files, "CoreLifecycleResponse")
	assertExactFields(t, lifecycle, map[protoreflect.Name]protoreflect.FieldNumber{"state": 1})
	state := lifecycle.Fields().ByName("state")
	if state.Kind() != protoreflect.EnumKind || state.Enum() == nil || state.Enum().FullName() != contractPackage+"CoreLifecycleState" {
		t.Fatalf("CoreLifecycleResponse.state type = %s/%v", state.Kind(), state.Enum())
	}
	assertEnumValues(t, enumDescriptor(t, files, "CoreLifecycleState"), map[protoreflect.Name]protoreflect.EnumNumber{
		"CORE_LIFECYCLE_STATE_UNSPECIFIED": 0,
		"CORE_LIFECYCLE_STATE_INITIALIZED": 1,
		"CORE_LIFECYCLE_STATE_FLUSHED":     2,
		"CORE_LIFECYCLE_STATE_CLOSED":      3,
	})
	for _, name := range []protoreflect.Name{"RedactTextRequest", "RedactTextResponse"} {
		message := messageDescriptor(t, files, name)
		assertExactFields(t, message, map[protoreflect.Name]protoreflect.FieldNumber{"text": 1})
		field := message.Fields().ByName("text")
		if field.Kind() != protoreflect.StringKind || field.HasPresence() {
			t.Errorf("%s.text kind/presence = %s/%t, want string/false", name, field.Kind(), field.HasPresence())
		}
	}

	requestOneof := oneofDescriptor(t, files, "ExecuteRequest", "operation")
	responseOneof := oneofDescriptor(t, files, "ExecuteResponse", "result")
	expected := map[protoreflect.Name]struct {
		number   protoreflect.FieldNumber
		request  protoreflect.FullName
		response protoreflect.FullName
	}{
		"initialize_core": {100, contractPackage + "InitializeCoreRequest", contractPackage + "CoreLifecycleResponse"},
		"flush_core":      {101, contractPackage + "FlushCoreRequest", contractPackage + "CoreLifecycleResponse"},
		"close_core":      {102, contractPackage + "CloseCoreRequest", contractPackage + "CoreLifecycleResponse"},
		"redact_text":     {119, contractPackage + "RedactTextRequest", contractPackage + "RedactTextResponse"},
	}
	for name, want := range expected {
		request := requestOneof.Fields().ByName(name)
		response := responseOneof.Fields().ByName(name)
		if request == nil || request.Number() != want.number || messageName(request) != want.request {
			t.Errorf("ExecuteRequest.%s = %v, want %s at %d", name, request, want.request, want.number)
		}
		if response == nil || response.Number() != want.number || messageName(response) != want.response {
			t.Errorf("ExecuteResponse.%s = %v, want %s at %d", name, response, want.response, want.number)
		}
	}
}

func TestRuntimeDomainEnumsMatchCurrentModel(t *testing.T) {
	_, files := loadSchema(t)
	assertEnumValues(t, enumDescriptor(t, files, "RuntimeStrategy"), map[protoreflect.Name]protoreflect.EnumNumber{
		"RUNTIME_STRATEGY_UNSPECIFIED":     0,
		"RUNTIME_STRATEGY_BALANCED":        1,
		"RUNTIME_STRATEGY_MANUAL_ORDER":    2,
		"RUNTIME_STRATEGY_LATENCY_FIRST":   3,
		"RUNTIME_STRATEGY_BANDWIDTH_FIRST": 4,
		"RUNTIME_STRATEGY_STICKY":          5,
	})
	assertEnumValues(t, enumDescriptor(t, files, "PathType"), map[protoreflect.Name]protoreflect.EnumNumber{
		"PATH_TYPE_UNSPECIFIED": 0,
		"PATH_TYPE_DIRECT":      1,
		"PATH_TYPE_PROXY_GROUP": 2,
		"PATH_TYPE_NODE":        3,
	})
	assertEnumValues(t, enumDescriptor(t, files, "RuntimeMatchKind"), map[protoreflect.Name]protoreflect.EnumNumber{
		"RUNTIME_MATCH_KIND_UNSPECIFIED":    0,
		"RUNTIME_MATCH_KIND_MATCH":          1,
		"RUNTIME_MATCH_KIND_DOMAIN":         2,
		"RUNTIME_MATCH_KIND_DOMAIN_SUFFIX":  3,
		"RUNTIME_MATCH_KIND_DOMAIN_KEYWORD": 4,
		"RUNTIME_MATCH_KIND_IP_CIDR":        5,
		"RUNTIME_MATCH_KIND_IP_CIDR6":       6,
	})
	assertEnumValues(t, enumDescriptor(t, files, "TunnelLifecycleState"), map[protoreflect.Name]protoreflect.EnumNumber{
		"TUNNEL_LIFECYCLE_STATE_UNSPECIFIED":            0,
		"TUNNEL_LIFECYCLE_STATE_STOPPED":                1,
		"TUNNEL_LIFECYCLE_STATE_AWAITING_AUTHORIZATION": 2,
		"TUNNEL_LIFECYCLE_STATE_STARTING":               3,
		"TUNNEL_LIFECYCLE_STATE_RUNNING":                4,
		"TUNNEL_LIFECYCLE_STATE_STOPPING":               5,
		"TUNNEL_LIFECYCLE_STATE_FAILED":                 6,
	})
	assertEnumValues(t, enumDescriptor(t, files, "RuntimeMonitorConnectionState"), map[protoreflect.Name]protoreflect.EnumNumber{
		"RUNTIME_MONITOR_CONNECTION_STATE_UNSPECIFIED": 0,
		"RUNTIME_MONITOR_CONNECTION_STATE_NEW":         1,
		"RUNTIME_MONITOR_CONNECTION_STATE_STARTING":    2,
		"RUNTIME_MONITOR_CONNECTION_STATE_CONNECTED":   3,
		"RUNTIME_MONITOR_CONNECTION_STATE_FAILED":      4,
		"RUNTIME_MONITOR_CONNECTION_STATE_STOPPED":     5,
	})
	assertEnumValues(t, enumDescriptor(t, files, "TunnelArtifactApplyState"), map[protoreflect.Name]protoreflect.EnumNumber{
		"TUNNEL_ARTIFACT_APPLY_STATE_UNSPECIFIED":  0,
		"TUNNEL_ARTIFACT_APPLY_STATE_NOT_REQUIRED": 1,
		"TUNNEL_ARTIFACT_APPLY_STATE_PENDING":      2,
		"TUNNEL_ARTIFACT_APPLY_STATE_APPLIED":      3,
		"TUNNEL_ARTIFACT_APPLY_STATE_FAILED":       4,
	})
	assertEnumValues(t, enumDescriptor(t, files, "MutationState"), map[protoreflect.Name]protoreflect.EnumNumber{
		"MUTATION_STATE_UNSPECIFIED":       0,
		"MUTATION_STATE_RESERVED":          1,
		"MUTATION_STATE_RUNNING":           2,
		"MUTATION_STATE_COMMITTED":         3,
		"MUTATION_STATE_REJECTED_TERMINAL": 4,
		"MUTATION_STATE_UNKNOWN":           5,
		"MUTATION_STATE_OUTCOME_EVICTED":   6,
		"MUTATION_STATE_EXPIRED":           7,
		"MUTATION_STATE_NOT_FOUND":         8,
	})
}

func TestPhaseOneReadOperationsAreFullyTyped(t *testing.T) {
	_, files := loadSchema(t)
	requestOperation := oneofDescriptor(t, files, "ExecuteRequest", "operation")
	responseResult := oneofDescriptor(t, files, "ExecuteResponse", "result")
	typed := map[protoreflect.Name][2]protoreflect.FullName{
		"list_profiles":                      {contractPackage + "ListProfilesRequest", contractPackage + "ListProfilesResponse"},
		"get_profile_content":                {contractPackage + "GetProfileContentRequest", contractPackage + "GetProfileContentResponse"},
		"get_profile_detail":                 {contractPackage + "GetProfileDetailRequest", contractPackage + "GetProfileDetailResponse"},
		"prepare_tunnel_artifact":            {contractPackage + "PrepareTunnelArtifactRequest", contractPackage + "PrepareTunnelArtifactResponse"},
		"preview_profile_artifact":           {contractPackage + "PreviewProfileArtifactRequest", contractPackage + "PreviewProfileArtifactResponse"},
		"get_runtime_config":                 {contractPackage + "RuntimeConfigRequest", contractPackage + "RuntimeConfigResponse"},
		"list_runtime_observations":          {contractPackage + "ListRuntimeObservationsRequest", contractPackage + "ListRuntimeObservationsResponse"},
		"list_runtime_metric_samples":        {contractPackage + "ListRuntimeMetricSamplesRequest", contractPackage + "ListRuntimeMetricSamplesResponse"},
		"list_runtime_changes":               {contractPackage + "ListRuntimeChangesRequest", contractPackage + "ListRuntimeChangesResponse"},
		"get_tunnel_status":                  {contractPackage + "TunnelStatusRequest", contractPackage + "TunnelStatusResponse"},
		"load_ui_preferences":                {contractPackage + "LoadUiPreferencesRequest", contractPackage + "LoadUiPreferencesResponse"},
		"get_notification_permission_status": {contractPackage + "NotificationPermissionStatusRequest", contractPackage + "NotificationPermissionStatusResponse"},
		"update_ui_preferences":              {contractPackage + "UpdateUiPreferencesRequest", contractPackage + "UpdateUiPreferencesResponse"},
		"apply_tunnel_preferences":           {contractPackage + "ApplyTunnelPreferencesRequest", contractPackage + "ApplyTunnelPreferencesResponse"},
		"start_tunnel":                       {contractPackage + "StartTunnelRequest", contractPackage + "StartTunnelResponse"},
		"stop_tunnel":                        {contractPackage + "StopTunnelRequest", contractPackage + "StopTunnelResponse"},
		"recover_tunnel_session":             {contractPackage + "RecoverTunnelSessionRequest", contractPackage + "RecoverTunnelSessionResponse"},
		"query_host_command":                 {contractPackage + "QueryHostCommandRequest", contractPackage + "QueryHostCommandResponse"},
		"list_host_commands":                 {contractPackage + "ListHostCommandsRequest", contractPackage + "ListHostCommandsResponse"},
		"get_host_diagnostics":               {contractPackage + "HostDiagnosticsRequest", contractPackage + "HostDiagnosticsResponse"},
		"get_host_snapshot":                  {contractPackage + "HostSnapshotRequest", contractPackage + "HostSnapshotResponse"},
	}
	for fieldName, messages := range typed {
		requestField := requestOperation.Fields().ByName(fieldName)
		if requestField == nil || requestField.Message().FullName() != messages[0] {
			t.Errorf("%s request type = %v, want %s", fieldName, messageName(requestField), messages[0])
		}
		responseField := responseResult.Fields().ByName(fieldName)
		if responseField == nil || responseField.Message().FullName() != messages[1] {
			t.Errorf("%s response type = %v, want %s", fieldName, messageName(responseField), messages[1])
		}
	}
	for _, responseName := range []protoreflect.Name{"ListProfilesResponse", "RuntimeConfigResponse"} {
		field := messageDescriptor(t, files, responseName).Fields().ByName("state_version")
		if field == nil || !field.HasPresence() || messageName(field) != contractPackage+"StateVersion" {
			t.Errorf("%s.state_version type/presence = %v", responseName, messageName(field))
		}
	}
	listMinimum := messageDescriptor(t, files, "ListProfilesRequest").
		Fields().
		ByName("minimum_state_version")
	if listMinimum == nil ||
		listMinimum.Number() != 3 ||
		!listMinimum.HasPresence() ||
		messageName(listMinimum) != contractPackage+"StateVersion" {
		t.Errorf(
			"ListProfilesRequest.minimum_state_version number/type/presence = %v/%v/%t",
			fieldNumber(listMinimum),
			messageName(listMinimum),
			listMinimum != nil && listMinimum.HasPresence(),
		)
	}
	assertEnumValues(t, enumDescriptor(t, files, "TunnelArtifactTarget"), map[protoreflect.Name]protoreflect.EnumNumber{
		"TUNNEL_ARTIFACT_TARGET_UNSPECIFIED": 0,
		"TUNNEL_ARTIFACT_TARGET_SING_BOX":    1,
		"TUNNEL_ARTIFACT_TARGET_MIHOMO":      2,
	})
	assertEnumValues(t, enumDescriptor(t, files, "TunnelArtifactTunExecutionMode"), map[protoreflect.Name]protoreflect.EnumNumber{
		"TUNNEL_ARTIFACT_TUN_EXECUTION_MODE_UNSPECIFIED":      0,
		"TUNNEL_ARTIFACT_TUN_EXECUTION_MODE_HOST_EXTERNAL_FD": 1,
	})
	assertExactFields(t, messageDescriptor(t, files, "MihomoExecutionSummary"), map[protoreflect.Name]protoreflect.FieldNumber{
		"tun_execution_mode":                         1,
		"host_auto_route_enabled":                    2,
		"host_strict_route_enabled":                  3,
		"config_tun_enabled":                         4,
		"config_auto_route_enabled":                  5,
		"config_strict_route_enabled":                6,
		"config_route_auto_detect_interface_enabled": 7,
		"dns_hijack_enabled":                         8,
		"tun_stack":                                  9,
		"tun_mtu":                                    10,
		"route_rule_count":                           11,
		"proxy_count":                                12,
		"proxy_group_count":                          13,
		"first_match_rule_target":                    14,
	})
	assertExactFields(t, messageDescriptor(t, files, "TunnelArtifactExecutionSummary"), map[protoreflect.Name]protoreflect.FieldNumber{
		"mihomo": 1,
	})
	executionSummary := messageDescriptor(t, files, "TunnelArtifactExecutionSummary")
	mihomoSummary := executionSummary.Fields().ByName("mihomo")
	if mihomoSummary == nil || !mihomoSummary.HasPresence() ||
		messageName(mihomoSummary) != contractPackage+"MihomoExecutionSummary" ||
		mihomoSummary.ContainingOneof() == nil ||
		mihomoSummary.ContainingOneof().Name() != "engine" {
		t.Errorf(
			"TunnelArtifactExecutionSummary.mihomo type/presence/oneof = %s/%t/%v",
			messageName(mihomoSummary),
			mihomoSummary != nil && mihomoSummary.HasPresence(),
			mihomoSummary != nil && mihomoSummary.ContainingOneof() != nil,
		)
	}
	assertEnumValues(t, enumDescriptor(t, files, "TunnelArtifactIngressMode"), map[protoreflect.Name]protoreflect.EnumNumber{
		"TUNNEL_ARTIFACT_INGRESS_MODE_UNSPECIFIED": 0,
		"TUNNEL_ARTIFACT_INGRESS_MODE_TUN":         1,
	})
	assertEnumValues(t, enumDescriptor(t, files, "TunnelArtifactDNSCaptureMode"), map[protoreflect.Name]protoreflect.EnumNumber{
		"TUNNEL_ARTIFACT_DNS_CAPTURE_MODE_UNSPECIFIED": 0,
		"TUNNEL_ARTIFACT_DNS_CAPTURE_MODE_HIJACK":      1,
	})
	assertEnumValues(t, enumDescriptor(t, files, "TunnelArtifactRuleSetPolicy"), map[protoreflect.Name]protoreflect.EnumNumber{
		"TUNNEL_ARTIFACT_RULE_SET_POLICY_UNSPECIFIED":           0,
		"TUNNEL_ARTIFACT_RULE_SET_POLICY_SELF_CONTAINED":        1,
		"TUNNEL_ARTIFACT_RULE_SET_POLICY_ENGINE_MANAGED_REMOTE": 2,
	})
	assertEnumValues(t, enumDescriptor(t, files, "TunnelArtifactOwnerRuleResolution"), map[protoreflect.Name]protoreflect.EnumNumber{
		"TUNNEL_ARTIFACT_OWNER_RULE_RESOLUTION_UNSPECIFIED":     0,
		"TUNNEL_ARTIFACT_OWNER_RULE_RESOLUTION_UNAVAILABLE":     1,
		"TUNNEL_ARTIFACT_OWNER_RULE_RESOLUTION_PROCESS_AND_UID": 2,
	})
	assertExactFields(t, messageDescriptor(t, files, "TunnelArtifactTunExecutionCapability"), map[protoreflect.Name]protoreflect.FieldNumber{
		"addresses":        1,
		"mtu":              2,
		"dns_capture_mode": 3,
		"dns_addresses":    4,
		"auto_route":       5,
		"strict_route":     6,
		"stack":            7,
	})
	assertExactFields(t, messageDescriptor(t, files, "TunnelArtifactHostExecutionCapability"), map[protoreflect.Name]protoreflect.FieldNumber{
		"capability_id":               1,
		"revision":                    2,
		"platform":                    3,
		"ingress_mode":                4,
		"tun":                         5,
		"route_auto_detect_interface": 6,
		"rule_set_policy":             7,
		"owner_rule_resolution":       8,
	})
	hostCapability := messageDescriptor(t, files, "TunnelArtifactHostExecutionCapability")
	for _, fieldName := range []protoreflect.Name{"tun", "route_auto_detect_interface"} {
		field := hostCapability.Fields().ByName(fieldName)
		if field == nil || !field.HasPresence() {
			t.Errorf("TunnelArtifactHostExecutionCapability.%s must preserve presence", fieldName)
		}
	}
	tunCapability := messageDescriptor(t, files, "TunnelArtifactTunExecutionCapability")
	for _, fieldName := range []protoreflect.Name{"auto_route", "strict_route"} {
		field := tunCapability.Fields().ByName(fieldName)
		if field == nil || !field.HasPresence() {
			t.Errorf("TunnelArtifactTunExecutionCapability.%s must preserve presence", fieldName)
		}
	}
	assertExactFields(t, messageDescriptor(t, files, "PrepareTunnelArtifactRequest"), map[protoreflect.Name]protoreflect.FieldNumber{
		"profile_id":                1,
		"minimum_state_version":     2,
		"target":                    3,
		"smart_routing":             4,
		"clash_api":                 5,
		"host_execution_capability": 6,
		"expected_policy_sha256":    7,
	})
	assertExactFields(t, messageDescriptor(t, files, "PrepareTunnelArtifactResponse"), map[protoreflect.Name]protoreflect.FieldNumber{
		"profile_id":                1,
		"source_state_version":      2,
		"target":                    3,
		"config_yaml":               4,
		"config_hash":               5,
		"warnings":                  6,
		"runtime_rules_applied":     7,
		"valid_until_unix_seconds":  8,
		"host_execution_capability": 9,
		"execution_summary":         10,
		"routing_policy_evidence":   11,
		"app_scope":                 12,
		"profile_content_sha256":    13,
		"configuration_revision":    14,
	})
	assertExactFields(t, messageDescriptor(t, files, "PreviewProfileArtifactRequest"), map[protoreflect.Name]protoreflect.FieldNumber{
		"source_name":                          1,
		"content_descriptor":                   2,
		"base_profile_id":                      3,
		"expected_base_profile_content_sha256": 4,
		"minimum_state_version":                5,
		"target":                               6,
		"smart_routing":                        7,
		"clash_api":                            8,
		"host_execution_capability":            9,
		"expected_policy_sha256":               10,
	})
	assertExactFields(t, messageDescriptor(t, files, "PreviewProfileArtifactResponse"), map[protoreflect.Name]protoreflect.FieldNumber{
		"content_descriptor":        1,
		"base_profile_id":           2,
		"source_state_version":      3,
		"target":                    4,
		"config_yaml":               5,
		"config_hash":               6,
		"warnings":                  7,
		"runtime_rules_applied":     8,
		"valid_until_unix_seconds":  9,
		"host_execution_capability": 10,
		"execution_summary":         11,
		"routing_policy_evidence":   12,
		"routing_policy_impact":     13,
	})
	for _, descriptorName := range []protoreflect.Name{"PreviewProfileArtifactRequest", "PreviewProfileArtifactResponse"} {
		descriptor := messageDescriptor(t, files, descriptorName)
		hostCapability := descriptor.Fields().ByName("host_execution_capability")
		if hostCapability == nil || !hostCapability.HasPresence() ||
			messageName(hostCapability) != contractPackage+"TunnelArtifactHostExecutionCapability" {
			t.Errorf(
				"%s.host_execution_capability type/presence = %s/%t",
				descriptorName,
				messageName(hostCapability),
				hostCapability != nil && hostCapability.HasPresence(),
			)
		}
	}
	previewRequest := messageDescriptor(t, files, "PreviewProfileArtifactRequest")
	for _, fieldName := range []protoreflect.Name{
		"base_profile_id",
		"expected_base_profile_content_sha256",
		"smart_routing",
	} {
		field := previewRequest.Fields().ByName(fieldName)
		if field == nil || !field.HasPresence() {
			t.Errorf("PreviewProfileArtifactRequest.%s must preserve presence", fieldName)
		}
	}
	previewContent := previewRequest.Fields().ByName("content_descriptor")
	if previewContent == nil || !previewContent.HasPresence() ||
		messageName(previewContent) != contractPackage+"ProfileContentDescriptor" {
		t.Errorf(
			"PreviewProfileArtifactRequest.content_descriptor type/presence = %s/%t",
			messageName(previewContent),
			previewContent != nil && previewContent.HasPresence(),
		)
	}
	for _, descriptorName := range []protoreflect.Name{"PrepareTunnelArtifactRequest", "PrepareTunnelArtifactResponse"} {
		field := messageDescriptor(t, files, descriptorName).Fields().ByName("host_execution_capability")
		if field == nil || !field.HasPresence() || messageName(field) != contractPackage+"TunnelArtifactHostExecutionCapability" {
			t.Errorf("%s.host_execution_capability type/presence = %s/%t", descriptorName, messageName(field), field != nil && field.HasPresence())
		}
	}
	artifactExecutionSummary := messageDescriptor(t, files, "PrepareTunnelArtifactResponse").Fields().ByName("execution_summary")
	if artifactExecutionSummary == nil || !artifactExecutionSummary.HasPresence() ||
		messageName(artifactExecutionSummary) != contractPackage+"TunnelArtifactExecutionSummary" {
		t.Errorf(
			"PrepareTunnelArtifactResponse.execution_summary type/presence = %s/%t",
			messageName(artifactExecutionSummary),
			artifactExecutionSummary != nil && artifactExecutionSummary.HasPresence(),
		)
	}
	operationCapability := messageDescriptor(t, files, "OperationCapability")
	assertExactFields(t, operationCapability, map[protoreflect.Name]protoreflect.FieldNumber{
		"operation":             1,
		"owner":                 2,
		"enabled":               3,
		"cancellable":           4,
		"mutation_ref_required": 5,
		"max_request_bytes":     6,
		"max_response_bytes":    7,
		"tunnel_artifact_host_execution_capability": 8,
	})
	negotiatedHostCapability := operationCapability.Fields().ByName("tunnel_artifact_host_execution_capability")
	if negotiatedHostCapability == nil || !negotiatedHostCapability.HasPresence() || messageName(negotiatedHostCapability) != contractPackage+"TunnelArtifactHostExecutionCapability" {
		t.Errorf(
			"OperationCapability.tunnel_artifact_host_execution_capability type/presence = %s/%t",
			messageName(negotiatedHostCapability),
			negotiatedHostCapability != nil && negotiatedHostCapability.HasPresence(),
		)
	}
	assertExactFields(t, messageDescriptor(t, files, "CompiledRuntimeRule"), map[protoreflect.Name]protoreflect.FieldNumber{
		"source":      1,
		"source_id":   2,
		"match_kind":  3,
		"match_value": 4,
		"path":        5,
		"reason":      6,
	})
}

func TestProfileMetadataAndContentReadSchemasAreExact(t *testing.T) {
	_, files := loadSchema(t)

	profile := messageDescriptor(t, files, "Profile")
	assertExactFields(t, profile, map[protoreflect.Name]protoreflect.FieldNumber{
		"id":                 1,
		"source_name":        2,
		"config_hash":        3,
		"engine":             4,
		"nodes":              5,
		"proxy_groups":       6,
		"rules":              7,
		"warnings":           8,
		"content_size_bytes": 9,
		"content_sha256":     10,
	})
	if field := profile.Fields().ByName("content_size_bytes"); field == nil ||
		field.Kind() != protoreflect.Uint64Kind || field.HasPresence() {
		t.Fatalf("Profile.content_size_bytes kind/presence = %v", field)
	}
	if field := profile.Fields().ByName("content_sha256"); field == nil ||
		field.Kind() != protoreflect.StringKind || field.HasPresence() {
		t.Fatalf("Profile.content_sha256 kind/presence = %v", field)
	}

	summary := messageDescriptor(t, files, "ProfileSummary")
	assertExactFields(t, summary, map[protoreflect.Name]protoreflect.FieldNumber{
		"id":                    1,
		"source_name":           2,
		"engine":                3,
		"config_hash":           4,
		"imported_unix_seconds": 5,
		"updated_unix_seconds":  6,
		"node_count":            7,
		"proxy_group_count":     8,
		"rule_count":            9,
		"warning_count":         10,
		"active":                11,
		"content_size_bytes":    13,
		"content_sha256":        14,
	})
	if field := summary.Fields().ByName("content_size_bytes"); field == nil ||
		field.Kind() != protoreflect.Uint64Kind || field.HasPresence() {
		t.Fatalf("ProfileSummary.content_size_bytes kind/presence = %v", field)
	}
	if field := summary.Fields().ByName("content_sha256"); field == nil ||
		field.Kind() != protoreflect.StringKind || field.HasPresence() {
		t.Fatalf("ProfileSummary.content_sha256 kind/presence = %v", field)
	}
	reservedCompileSummary := false
	for index := 0; index < summary.ReservedRanges().Len(); index++ {
		fieldRange := summary.ReservedRanges().Get(index)
		if fieldRange[0] <= 12 && 12 < fieldRange[1] {
			reservedCompileSummary = true
			break
		}
	}
	if !reservedCompileSummary {
		t.Fatal("ProfileSummary field 12 must remain reserved")
	}
	reservedCompileSummaryName := false
	for index := 0; index < summary.ReservedNames().Len(); index++ {
		if summary.ReservedNames().Get(index) == "compile_summary" {
			reservedCompileSummaryName = true
			break
		}
	}
	if !reservedCompileSummaryName {
		t.Fatal(`ProfileSummary name "compile_summary" must remain reserved`)
	}

	listResponse := messageDescriptor(t, files, "ListProfilesResponse")
	profiles := listResponse.Fields().ByName("profiles")
	if profiles == nil || profiles.Cardinality() != protoreflect.Repeated ||
		messageName(profiles) != contractPackage+"ProfileSummary" {
		t.Fatalf(
			"ListProfilesResponse.profiles cardinality/type = %v/%v",
			fieldCardinality(profiles),
			messageName(profiles),
		)
	}

	record := messageDescriptor(t, files, "ProfileRecord")
	assertExactFields(t, record, map[protoreflect.Name]protoreflect.FieldNumber{
		"profile":              1,
		"updated_unix_seconds": 3,
		"compile_summary":      4,
		"active":               5,
	})
	reservedTwo := false
	for index := 0; index < record.ReservedRanges().Len(); index++ {
		fieldRange := record.ReservedRanges().Get(index)
		if fieldRange[0] <= 2 && 2 < fieldRange[1] {
			reservedTwo = true
			break
		}
	}
	if !reservedTwo {
		t.Fatal("ProfileRecord field 2 must remain reserved")
	}
	reservedContent := false
	for index := 0; index < record.ReservedNames().Len(); index++ {
		if record.ReservedNames().Get(index) == "content" {
			reservedContent = true
			break
		}
	}
	if !reservedContent {
		t.Fatal(`ProfileRecord name "content" must remain reserved`)
	}

	assertExactFields(t, messageDescriptor(t, files, "GetProfileContentRequest"), map[protoreflect.Name]protoreflect.FieldNumber{
		"profile_id":              1,
		"expected_content_sha256": 2,
	})
	assertExactFields(t, messageDescriptor(t, files, "GetProfileContentResponse"), map[protoreflect.Name]protoreflect.FieldNumber{
		"profile_id":         1,
		"content_sha256":     2,
		"content_size_bytes": 3,
		"content":            4,
		"state_version":      5,
	})
	responseState := messageDescriptor(t, files, "GetProfileContentResponse").Fields().ByName("state_version")
	if responseState == nil || !responseState.HasPresence() ||
		messageName(responseState) != contractPackage+"StateVersion" {
		t.Fatalf("GetProfileContentResponse.state_version type/presence = %v", responseState)
	}

	requestField := oneofDescriptor(t, files, "ExecuteRequest", "operation").Fields().ByName("get_profile_content")
	responseField := oneofDescriptor(t, files, "ExecuteResponse", "result").Fields().ByName("get_profile_content")
	if requestField == nil || requestField.Number() != 124 ||
		messageName(requestField) != contractPackage+"GetProfileContentRequest" {
		t.Fatalf("ExecuteRequest.get_profile_content = %v", requestField)
	}
	if responseField == nil || responseField.Number() != 124 ||
		messageName(responseField) != contractPackage+"GetProfileContentResponse" {
		t.Fatalf("ExecuteResponse.get_profile_content = %v", responseField)
	}

	assertExactFields(t, messageDescriptor(t, files, "GetProfileDetailRequest"), map[protoreflect.Name]protoreflect.FieldNumber{
		"profile_id":              1,
		"expected_content_sha256": 2,
		"minimum_state_version":   3,
	})
	detailMinimum := messageDescriptor(t, files, "GetProfileDetailRequest").
		Fields().
		ByName("minimum_state_version")
	if detailMinimum == nil || !detailMinimum.HasPresence() ||
		messageName(detailMinimum) != contractPackage+"StateVersion" {
		t.Fatalf("GetProfileDetailRequest.minimum_state_version type/presence = %v", detailMinimum)
	}
	assertExactFields(t, messageDescriptor(t, files, "GetProfileDetailResponse"), map[protoreflect.Name]protoreflect.FieldNumber{
		"profile":              1,
		"updated_unix_seconds": 2,
		"state_version":        3,
	})
	detailResponse := messageDescriptor(t, files, "GetProfileDetailResponse")
	if detailResponse.Fields().ByName("profile") == nil ||
		!detailResponse.Fields().ByName("profile").HasPresence() ||
		messageName(detailResponse.Fields().ByName("profile")) != contractPackage+"Profile" ||
		detailResponse.Fields().ByName("state_version") == nil ||
		!detailResponse.Fields().ByName("state_version").HasPresence() ||
		messageName(detailResponse.Fields().ByName("state_version")) != contractPackage+"StateVersion" {
		t.Fatalf("GetProfileDetailResponse typed fields are incomplete: %v", detailResponse)
	}

	detailRequestField := oneofDescriptor(t, files, "ExecuteRequest", "operation").Fields().ByName("get_profile_detail")
	detailResponseField := oneofDescriptor(t, files, "ExecuteResponse", "result").Fields().ByName("get_profile_detail")
	if detailRequestField == nil || detailRequestField.Number() != 130 ||
		messageName(detailRequestField) != contractPackage+"GetProfileDetailRequest" {
		t.Fatalf("ExecuteRequest.get_profile_detail = %v", detailRequestField)
	}
	if detailResponseField == nil || detailResponseField.Number() != 130 ||
		messageName(detailResponseField) != contractPackage+"GetProfileDetailResponse" {
		t.Fatalf("ExecuteResponse.get_profile_detail = %v", detailResponseField)
	}
}

func TestProfileContentStagingSchemasAreExact(t *testing.T) {
	_, files := loadSchema(t)

	descriptor := messageDescriptor(t, files, "ProfileContentDescriptor")
	assertExactFields(t, descriptor, map[protoreflect.Name]protoreflect.FieldNumber{
		"content_size_bytes": 1,
		"content_sha256":     2,
	})
	for _, name := range []protoreflect.Name{"content_size_bytes", "content_sha256"} {
		field := descriptor.Fields().ByName(name)
		if field == nil || !field.HasPresence() {
			t.Errorf("ProfileContentDescriptor.%s must preserve presence", name)
		}
	}

	lease := messageDescriptor(t, files, "ProfileContentLease")
	assertExactFields(t, lease, map[protoreflect.Name]protoreflect.FieldNumber{
		"opaque_token":    1,
		"descriptor":      2,
		"created_unix_ms": 3,
		"expires_unix_ms": 4,
	})
	if field := lease.Fields().ByName("descriptor"); field == nil ||
		!field.HasPresence() || messageName(field) != contractPackage+"ProfileContentDescriptor" {
		t.Errorf("ProfileContentLease.descriptor type/presence = %v/%t", messageName(field), field != nil && field.HasPresence())
	}
	for _, name := range []protoreflect.Name{"opaque_token", "created_unix_ms", "expires_unix_ms"} {
		field := lease.Fields().ByName(name)
		if field == nil || !field.HasPresence() {
			t.Errorf("ProfileContentLease.%s must preserve presence", name)
		}
	}

	importProfile := messageDescriptor(t, files, "ImportProfileRequest")
	assertExactFields(t, importProfile, map[protoreflect.Name]protoreflect.FieldNumber{
		"source_name":        1,
		"content_descriptor": 3,
	})
	assertReservedProfileContentField(t, importProfile, 2, "content")
	if field := importProfile.Fields().ByName("content_descriptor"); field == nil ||
		!field.HasPresence() || messageName(field) != contractPackage+"ProfileContentDescriptor" {
		t.Errorf("ImportProfileRequest.content_descriptor type/presence = %v/%t", messageName(field), field != nil && field.HasPresence())
	}

	saveProfile := messageDescriptor(t, files, "SaveProfileRequest")
	assertExactFields(t, saveProfile, map[protoreflect.Name]protoreflect.FieldNumber{
		"source_name":                     1,
		"profile_id":                      3,
		"content_descriptor":              4,
		"expected_profile_content_sha256": 5,
		"initial_routing_policy":          6,
		"routing_policy_reconcile":        7,
	})
	assertReservedProfileContentField(t, saveProfile, 2, "content")
	if field := saveProfile.Fields().ByName("content_descriptor"); field == nil ||
		!field.HasPresence() || messageName(field) != contractPackage+"ProfileContentDescriptor" {
		t.Errorf("SaveProfileRequest.content_descriptor type/presence = %v/%t", messageName(field), field != nil && field.HasPresence())
	}

	action := oneofDescriptor(t, files, "PutProfileContentRequest", "action")
	expectedActions := map[protoreflect.Name]protoreflect.FullName{
		"begin":    contractPackage + "BeginPutProfileContentRequest",
		"append":   contractPackage + "AppendPutProfileContentRequest",
		"query":    contractPackage + "QueryPutProfileContentRequest",
		"finalize": contractPackage + "FinalizePutProfileContentRequest",
		"release":  contractPackage + "ReleasePutProfileContentRequest",
	}
	if action.Fields().Len() != len(expectedActions) {
		t.Fatalf("PutProfileContentRequest.action field count = %d, want %d", action.Fields().Len(), len(expectedActions))
	}
	for name, want := range expectedActions {
		field := action.Fields().ByName(name)
		if field == nil || messageName(field) != want {
			t.Errorf("PutProfileContentRequest.%s type = %v, want %s", name, messageName(field), want)
		}
	}
	assertExactFields(t, messageDescriptor(t, files, "AppendPutProfileContentRequest"), map[protoreflect.Name]protoreflect.FieldNumber{
		"lease":        1,
		"offset_bytes": 2,
		"chunk":        3,
		"chunk_sha256": 4,
	})
	appendChunk := messageDescriptor(t, files, "AppendPutProfileContentRequest").Fields().ByName("chunk")
	if appendChunk == nil || appendChunk.Kind() != protoreflect.BytesKind || !appendChunk.HasPresence() {
		t.Errorf("AppendPutProfileContentRequest.chunk kind/presence = %v/%t", fieldKind(appendChunk), appendChunk != nil && appendChunk.HasPresence())
	}
	for _, message := range []protoreflect.Name{
		"BeginPutProfileContentRequest",
		"QueryPutProfileContentRequest",
		"FinalizePutProfileContentRequest",
		"ReleasePutProfileContentRequest",
	} {
		assertExactFields(t, messageDescriptor(t, files, message), map[protoreflect.Name]protoreflect.FieldNumber{"lease": 1})
	}
	assertExactFields(t, messageDescriptor(t, files, "PutProfileContentResponse"), map[protoreflect.Name]protoreflect.FieldNumber{
		"lease":          1,
		"state":          2,
		"bytes_received": 3,
		"replayed":       4,
	})
	assertEnumValues(t, enumDescriptor(t, files, "PutProfileContentState"), map[protoreflect.Name]protoreflect.EnumNumber{
		"PUT_PROFILE_CONTENT_STATE_UNSPECIFIED": 0,
		"PUT_PROFILE_CONTENT_STATE_UPLOADING":   1,
		"PUT_PROFILE_CONTENT_STATE_COMPLETE":    2,
		"PUT_PROFILE_CONTENT_STATE_RELEASED":    3,
	})

	requestField := oneofDescriptor(t, files, "ExecuteRequest", "operation").Fields().ByName("put_profile_content")
	responseField := oneofDescriptor(t, files, "ExecuteResponse", "result").Fields().ByName("put_profile_content")
	if requestField == nil || requestField.Number() != 125 ||
		messageName(requestField) != contractPackage+"PutProfileContentRequest" {
		t.Fatalf("ExecuteRequest.put_profile_content = %v", requestField)
	}
	if responseField == nil || responseField.Number() != 125 ||
		messageName(responseField) != contractPackage+"PutProfileContentResponse" {
		t.Fatalf("ExecuteResponse.put_profile_content = %v", responseField)
	}
}

func TestDecisionCacheExpiryMaintenanceContractIsFullyTyped(t *testing.T) {
	_, files := loadSchema(t)
	requestOperation := oneofDescriptor(t, files, "ExecuteRequest", "operation")
	responseResult := oneofDescriptor(t, files, "ExecuteResponse", "result")
	requestField := requestOperation.Fields().ByName("reconcile_expired_decision_caches")
	responseField := responseResult.Fields().ByName("reconcile_expired_decision_caches")
	if requestField == nil || requestField.Number() != 122 ||
		messageName(requestField) != contractPackage+"ReconcileExpiredDecisionCachesRequest" {
		t.Fatalf("OP122 request field = %v/%v", requestField, messageName(requestField))
	}
	if responseField == nil || responseField.Number() != 122 ||
		messageName(responseField) != contractPackage+"ReconcileExpiredDecisionCachesResponse" {
		t.Fatalf("OP122 response field = %v/%v", responseField, messageName(responseField))
	}
	assertExactFields(
		t,
		messageDescriptor(t, files, "ReconcileExpiredDecisionCachesRequest"),
		map[protoreflect.Name]protoreflect.FieldNumber{"profile_id": 1},
	)
	response := messageDescriptor(t, files, "ReconcileExpiredDecisionCachesResponse")
	assertExactFields(t, response, map[protoreflect.Name]protoreflect.FieldNumber{
		"profile_id":                        1,
		"changed":                           2,
		"expired_decision_count":            3,
		"state_version":                     4,
		"committed_unix_seconds":            5,
		"next_decision_expiry_unix_seconds": 6,
	})
	stateVersion := response.Fields().ByName("state_version")
	if stateVersion == nil || !stateVersion.HasPresence() ||
		messageName(stateVersion) != contractPackage+"StateVersion" {
		t.Fatalf("OP122 state_version type/presence = %v/%t", messageName(stateVersion), stateVersion != nil && stateVersion.HasPresence())
	}
	for _, fieldName := range []protoreflect.Name{
		"committed_unix_seconds",
		"next_decision_expiry_unix_seconds",
	} {
		field := response.Fields().ByName(fieldName)
		if field == nil || !field.HasPresence() {
			t.Errorf("OP122 %s must preserve optional presence", fieldName)
		}
	}
	for _, fieldName := range []protoreflect.Name{"changed", "expired_decision_count"} {
		field := response.Fields().ByName(fieldName)
		if field == nil || field.HasPresence() {
			t.Errorf("OP122 %s has unexpected scalar presence", fieldName)
		}
	}

	requestFixture := decodeCanonicalFixtureEnvelope(
		t,
		files,
		schemaRoot+"/testdata/reconcile_expired_decision_caches/minimal.request.json",
		true,
	)
	mutationRef := requestFixture.message.Descriptor().Fields().ByName("mutation_ref")
	if mutationRef == nil || requestFixture.message.Has(mutationRef) {
		t.Fatal("OP122 canonical request must not carry MutationRef")
	}
}

func TestOriginalSourceIdentityAndOrdinaryObservationFieldContracts(t *testing.T) {
	_, files := loadSchema(t)
	type fieldContract struct {
		name     protoreflect.Name
		number   protoreflect.FieldNumber
		kind     protoreflect.Kind
		presence bool
		optional bool
		message  protoreflect.FullName
	}
	contracts := map[protoreflect.Name][]fieldContract{
		"PrepareTunnelArtifactResponse": {
			{"profile_content_sha256", 13, protoreflect.StringKind, false, false, ""},
			{"configuration_revision", 14, protoreflect.StringKind, false, false, ""},
		},
		"RuntimeConfigResponse": {
			{"profile_content_sha256", 17, protoreflect.StringKind, false, false, ""},
		},
		"RuntimeTargetEvent": {
			{"ordinary_observation", 57, protoreflect.MessageKind, true, false, contractPackage + "RuntimeOrdinaryTargetObservationMetadata"},
			{"rule_type", 58, protoreflect.StringKind, false, false, ""},
			{"rule_provider_name", 59, protoreflect.StringKind, false, false, ""},
			{"rule_provider_revision", 60, protoreflect.StringKind, false, false, ""},
		},
		"RuntimeOrdinaryTargetObservationSource": {
			{"profile_id", 1, protoreflect.StringKind, false, false, ""},
			{"profile_content_sha256", 2, protoreflect.StringKind, false, false, ""},
			{"configuration_revision", 3, protoreflect.StringKind, false, false, ""},
			{"publication", 4, protoreflect.MessageKind, true, false, contractPackage + "RuntimeEnhancementTargetCachePublication"},
			{"network_context", 5, protoreflect.MessageKind, true, false, contractPackage + "RuntimeNetworkContextSnapshot"},
			{"dns_context_id", 6, protoreflect.StringKind, false, false, ""},
			{"issued_at_unix_ms", 7, protoreflect.Int64Kind, false, false, ""},
			{"valid_until_unix_ms", 8, protoreflect.Int64Kind, false, false, ""},
			{"identity_sha256", 9, protoreflect.StringKind, false, false, ""},
		},
		"RuntimeOrdinaryTargetObservationMetadata": {
			{"source", 1, protoreflect.MessageKind, true, false, contractPackage + "RuntimeOrdinaryTargetObservationSource"},
			{"uid", 2, protoreflect.Uint32Kind, true, true, ""},
			{"inbound_id", 3, protoreflect.StringKind, false, false, ""},
			{"peer_ip", 4, protoreflect.StringKind, false, false, ""},
			{"peer_port", 5, protoreflect.Uint32Kind, false, false, ""},
			{"sent_bytes", 6, protoreflect.Uint64Kind, false, false, ""},
			{"received_bytes", 7, protoreflect.Uint64Kind, false, false, ""},
			{"diagnostic_until_unix_ms", 8, protoreflect.Int64Kind, false, false, ""},
			{"matched_datagram", 9, protoreflect.BoolKind, false, false, ""},
			{"configuration_source_kind", 10, protoreflect.StringKind, false, false, ""},
			{"configuration_source_name", 11, protoreflect.StringKind, false, false, ""},
			{"subscription_url_sha256", 12, protoreflect.StringKind, false, false, ""},
		},
	}
	for name, fields := range contracts {
		message := messageDescriptor(t, files, name)
		// Ordinary metadata contains only inert raw source/transport facts. An
		// extra grant, learning ticket or application-success field must fail.
		if name == "RuntimeOrdinaryTargetObservationSource" || name == "RuntimeOrdinaryTargetObservationMetadata" {
			expected := make(map[protoreflect.Name]protoreflect.FieldNumber, len(fields))
			for _, want := range fields {
				expected[want.name] = want.number
			}
			assertExactFields(t, message, expected)
		}
		for _, want := range fields {
			field := message.Fields().ByName(want.name)
			if field == nil {
				t.Errorf("%s.%s is missing", name, want.name)
				continue
			}
			if field.Number() != want.number || field.Kind() != want.kind || field.Cardinality() != protoreflect.Optional ||
				field.HasPresence() != want.presence || field.HasOptionalKeyword() != want.optional || messageName(field) != want.message {
				t.Errorf("%s.%s must retain field %d, singular %s, presence=%t, optional=%t, message=%s: %v",
					name, want.name, want.number, want.kind, want.presence, want.optional, want.message, field)
			}
			oneof := field.ContainingOneof()
			if want.optional {
				if oneof == nil || !oneof.IsSynthetic() || oneof.Fields().Len() != 1 || oneof.Fields().Get(0) != field {
					t.Errorf("%s.%s must retain only its synthetic optional-presence oneof", name, want.name)
				}
			} else if oneof != nil {
				t.Errorf("%s.%s must not enter a command/authority oneof", name, want.name)
			}
		}
	}
	if t.Failed() {
		return // Reject a changed descriptor before constructing typed wire values.
	}
	// Unknown UID is absent, but a real UID zero must survive binary transport;
	// large byte counters must remain exact and must not pass through doubles.
	metadata := messageDescriptor(t, files, "RuntimeOrdinaryTargetObservationMetadata")
	uid := metadata.Fields().ByName("uid")
	sent, received := metadata.Fields().ByName("sent_bytes"), metadata.Fields().ByName("received_bytes")
	for _, known := range []bool{false, true} {
		message := dynamicpb.NewMessage(metadata)
		if known {
			message.Set(uid, protoreflect.ValueOfUint32(0))
		}
		message.Set(sent, protoreflect.ValueOfUint64(^uint64(0)))
		message.Set(received, protoreflect.ValueOfUint64(^uint64(0)-1))
		wire, err := proto.Marshal(message)
		if err != nil {
			t.Fatal(err)
		}
		decoded := dynamicpb.NewMessage(metadata)
		if err := proto.Unmarshal(wire, decoded); err != nil {
			t.Fatal(err)
		}
		if decoded.Has(uid) != known || decoded.Get(uid).Uint() != 0 || decoded.Get(sent).Uint() != ^uint64(0) || decoded.Get(received).Uint() != ^uint64(0)-1 {
			t.Fatal("ordinary raw binary projection lost UID presence or exact uint64 counters")
		}
	}
}

func TestRuntimeEvidenceAndPathPlanningContractsAreFullyTyped(t *testing.T) {
	_, files := loadSchema(t)
	type fieldContract struct {
		name        protoreflect.Name
		number      protoreflect.FieldNumber
		kind        protoreflect.Kind
		cardinality protoreflect.Cardinality
		presence    bool
		message     protoreflect.FullName
		enum        protoreflect.FullName
	}
	assertMessage := func(descriptorName protoreflect.Name, fields []fieldContract) {
		t.Helper()
		message := messageDescriptor(t, files, descriptorName)
		expected := make(map[protoreflect.Name]protoreflect.FieldNumber, len(fields))
		for _, want := range fields {
			expected[want.name] = want.number
		}
		assertExactFields(t, message, expected)
		for _, want := range fields {
			field := message.Fields().ByName(want.name)
			if field == nil {
				continue
			}
			if field.Kind() != want.kind || field.Cardinality() != want.cardinality || field.HasPresence() != want.presence {
				t.Errorf(
					"%s.%s kind/cardinality/presence = %s/%s/%t, want %s/%s/%t",
					descriptorName, want.name, field.Kind(), field.Cardinality(), field.HasPresence(),
					want.kind, want.cardinality, want.presence,
				)
			}
			if want.message != "" && messageName(field) != want.message {
				t.Errorf("%s.%s message = %s, want %s", descriptorName, want.name, messageName(field), want.message)
			}
			if want.enum != "" && field.Enum().FullName() != want.enum {
				t.Errorf("%s.%s enum = %s, want %s", descriptorName, want.name, field.Enum().FullName(), want.enum)
			}
		}
	}
	scalar := protoreflect.Optional
	repeated := protoreflect.Repeated
	assertMessage("ReportMetricSamplesRequest", []fieldContract{
		{"profile_id", 1, protoreflect.StringKind, scalar, false, "", ""},
		{"evidence_batch_id", 2, protoreflect.StringKind, scalar, false, "", ""},
		{"samples", 3, protoreflect.MessageKind, repeated, false, contractPackage + "MetricSample", ""},
		{"observation_limit", 4, protoreflect.Uint32Kind, scalar, false, "", ""},
		{"metric_sample_limit", 5, protoreflect.Uint32Kind, scalar, false, "", ""},
		{"provenance", 6, protoreflect.MessageKind, scalar, true, contractPackage + "RuntimeEvidenceProvenance", ""},
	})
	assertMessage("ReportMetricSamplesResponse", []fieldContract{
		{"evidence_batch_id", 1, protoreflect.StringKind, scalar, false, "", ""},
		{"runtime_config", 2, protoreflect.MessageKind, scalar, true, contractPackage + "RuntimeConfigResponse", ""},
		{"executable_route_changed", 3, protoreflect.BoolKind, scalar, false, "", ""},
		{"committed_state_version", 4, protoreflect.MessageKind, scalar, true, contractPackage + "StateVersion", ""},
		{"committed_unix_seconds", 5, protoreflect.Int64Kind, scalar, true, "", ""},
		{"next_decision_expiry_unix_seconds", 6, protoreflect.Int64Kind, scalar, true, "", ""},
		{"accepted_count", 7, protoreflect.Uint32Kind, scalar, false, "", ""},
		{"ignored_count", 8, protoreflect.Uint32Kind, scalar, false, "", ""},
		{"duplicate_count", 9, protoreflect.Uint32Kind, scalar, false, "", ""},
		{"provenance", 10, protoreflect.MessageKind, scalar, true, contractPackage + "RuntimeEvidenceProvenance", ""},
	})
	assertMessage("ReportRuntimeObservationsRequest", []fieldContract{
		{"profile_id", 1, protoreflect.StringKind, scalar, false, "", ""},
		{"evidence_batch_id", 2, protoreflect.StringKind, scalar, false, "", ""},
		{"observations", 3, protoreflect.MessageKind, repeated, false, contractPackage + "RuntimeObservation", ""},
		{"observation_limit", 4, protoreflect.Uint32Kind, scalar, false, "", ""},
		{"metric_sample_limit", 5, protoreflect.Uint32Kind, scalar, false, "", ""},
		{"provenance", 6, protoreflect.MessageKind, scalar, true, contractPackage + "RuntimeEvidenceProvenance", ""},
		{"receipt_only", 7, protoreflect.BoolKind, scalar, true, "", ""},
	})
	receiptOnlyField := messageDescriptor(t, files, "ReportRuntimeObservationsRequest").Fields().ByName("receipt_only")
	if !receiptOnlyField.HasOptionalKeyword() || receiptOnlyField.ContainingOneof() == nil || !receiptOnlyField.ContainingOneof().IsSynthetic() {
		t.Fatal("receipt_only must retain proto3 optional scalar presence")
	}
	assertMessage("RuntimeObservationReportReceipt", []fieldContract{
		{"profile_id", 1, protoreflect.StringKind, scalar, false, "", ""},
		{"committed_state_version", 2, protoreflect.MessageKind, scalar, true, contractPackage + "StateVersion", ""},
	})
	assertMessage("ReportRuntimeObservationsResponse", []fieldContract{
		{"evidence_batch_id", 1, protoreflect.StringKind, scalar, false, "", ""},
		{"runtime_config", 2, protoreflect.MessageKind, scalar, true, contractPackage + "RuntimeConfigResponse", ""},
		{"accepted_count", 3, protoreflect.Uint32Kind, scalar, false, "", ""},
		{"ignored_count", 4, protoreflect.Uint32Kind, scalar, false, "", ""},
		{"duplicate_count", 5, protoreflect.Uint32Kind, scalar, false, "", ""},
		{"provenance", 6, protoreflect.MessageKind, scalar, true, contractPackage + "RuntimeEvidenceProvenance", ""},
		{"receipt", 7, protoreflect.MessageKind, scalar, true, contractPackage + "RuntimeObservationReportReceipt", ""},
	})
	assertMessage("RuntimeEvidenceOwner", []fieldContract{
		{"profile_id", 1, protoreflect.StringKind, scalar, false, "", ""},
		{"tunnel_session", 2, protoreflect.MessageKind, scalar, true, contractPackage + "TunnelSessionCursor", ""},
		{"tunnel_artifact", 3, protoreflect.MessageKind, scalar, true, contractPackage + "TunnelArtifactIdentity", ""},
	})
	assertMessage("ListRuntimeObservationsStart", []fieldContract{
		{"owner", 1, protoreflect.MessageKind, scalar, true, contractPackage + "RuntimeEvidenceOwner", ""},
		{"page_size", 2, protoreflect.Uint32Kind, scalar, false, "", ""},
		{"minimum_state_version", 3, protoreflect.MessageKind, scalar, true, contractPackage + "StateVersion", ""},
	})
	assertMessage("ListRuntimeObservationsRequest", []fieldContract{
		{"start", 1, protoreflect.MessageKind, scalar, true, contractPackage + "ListRuntimeObservationsStart", ""},
		{"page_token", 2, protoreflect.StringKind, scalar, true, "", ""},
	})
	_ = oneofDescriptor(t, files, "ListRuntimeObservationsRequest", "page")
	assertMessage("ListRuntimeObservationsResponse", []fieldContract{
		{"owner", 1, protoreflect.MessageKind, scalar, true, contractPackage + "RuntimeEvidenceOwner", ""},
		{"observations", 2, protoreflect.MessageKind, repeated, false, contractPackage + "RuntimeObservation", ""},
		{"source_total", 3, protoreflect.Uint32Kind, scalar, false, "", ""},
		{"matched_total", 4, protoreflect.Uint32Kind, scalar, false, "", ""},
		{"next_page_token", 5, protoreflect.StringKind, scalar, false, "", ""},
		{"state_version", 6, protoreflect.MessageKind, scalar, true, contractPackage + "StateVersion", ""},
		{"snapshot_id", 7, protoreflect.StringKind, scalar, false, "", ""},
		{"snapshot_unix_ms", 8, protoreflect.Int64Kind, scalar, false, "", ""},
		{"source_retention_saturated", 9, protoreflect.BoolKind, scalar, false, "", ""},
	})
	assertMessage("ListRuntimeMetricSamplesStart", []fieldContract{
		{"owner", 1, protoreflect.MessageKind, scalar, true, contractPackage + "RuntimeEvidenceOwner", ""},
		{"page_size", 2, protoreflect.Uint32Kind, scalar, false, "", ""},
		{"minimum_state_version", 3, protoreflect.MessageKind, scalar, true, contractPackage + "StateVersion", ""},
	})
	assertMessage("ListRuntimeMetricSamplesRequest", []fieldContract{
		{"start", 1, protoreflect.MessageKind, scalar, true, contractPackage + "ListRuntimeMetricSamplesStart", ""},
		{"page_token", 2, protoreflect.StringKind, scalar, true, "", ""},
	})
	_ = oneofDescriptor(t, files, "ListRuntimeMetricSamplesRequest", "page")
	assertMessage("ListRuntimeMetricSamplesResponse", []fieldContract{
		{"owner", 1, protoreflect.MessageKind, scalar, true, contractPackage + "RuntimeEvidenceOwner", ""},
		{"samples", 2, protoreflect.MessageKind, repeated, false, contractPackage + "MetricSample", ""},
		{"source_total", 3, protoreflect.Uint32Kind, scalar, false, "", ""},
		{"matched_total", 4, protoreflect.Uint32Kind, scalar, false, "", ""},
		{"next_page_token", 5, protoreflect.StringKind, scalar, false, "", ""},
		{"state_version", 6, protoreflect.MessageKind, scalar, true, contractPackage + "StateVersion", ""},
		{"snapshot_id", 7, protoreflect.StringKind, scalar, false, "", ""},
		{"snapshot_unix_ms", 8, protoreflect.Int64Kind, scalar, false, "", ""},
		{"source_retention_saturated", 9, protoreflect.BoolKind, scalar, false, "", ""},
	})
	assertMessage("ListRuntimeChangesStart", []fieldContract{
		{"profile_id", 1, protoreflect.StringKind, scalar, false, "", ""},
		{"page_size", 2, protoreflect.Uint32Kind, scalar, false, "", ""},
		{"minimum_state_version", 3, protoreflect.MessageKind, scalar, true, contractPackage + "StateVersion", ""},
	})
	assertMessage("ListRuntimeChangesRequest", []fieldContract{
		{"start", 1, protoreflect.MessageKind, scalar, true, contractPackage + "ListRuntimeChangesStart", ""},
		{"page_token", 2, protoreflect.StringKind, scalar, true, "", ""},
	})
	_ = oneofDescriptor(t, files, "ListRuntimeChangesRequest", "page")
	assertMessage("ListRuntimeChangesResponse", []fieldContract{
		{"profile_id", 1, protoreflect.StringKind, scalar, false, "", ""},
		{"changes", 2, protoreflect.MessageKind, repeated, false, contractPackage + "RuntimeChange", ""},
		{"source_total", 3, protoreflect.Uint32Kind, scalar, false, "", ""},
		{"next_page_token", 4, protoreflect.StringKind, scalar, false, "", ""},
		{"state_version", 5, protoreflect.MessageKind, scalar, true, contractPackage + "StateVersion", ""},
		{"snapshot_id", 6, protoreflect.StringKind, scalar, false, "", ""},
		{"snapshot_unix_ms", 7, protoreflect.Int64Kind, scalar, false, "", ""},
		{"source_retention_saturated", 8, protoreflect.BoolKind, scalar, false, "", ""},
	})
	assertMessage("RuntimePathPlanningSnapshot", []fieldContract{
		{"profile_id", 1, protoreflect.StringKind, scalar, false, "", ""},
		{"state_version", 2, protoreflect.MessageKind, scalar, true, contractPackage + "StateVersion", ""},
		{"runtime_policy", 3, protoreflect.MessageKind, scalar, true, contractPackage + "RuntimePolicy", ""},
		{"available_paths", 4, protoreflect.MessageKind, repeated, false, contractPackage + "PathRef", ""},
		{"rule_overlays", 5, protoreflect.MessageKind, repeated, false, contractPackage + "RuleOverlay", ""},
	})
	assertMessage("RuntimePathPlanningContext", []fieldContract{
		{"profile_id", 1, protoreflect.StringKind, scalar, false, "", ""},
		{"expected_state_version", 2, protoreflect.MessageKind, scalar, true, contractPackage + "StateVersion", ""},
		{"network_context", 3, protoreflect.MessageKind, scalar, true, contractPackage + "RuntimeNetworkContextSnapshot", ""},
	})
	assertMessage("PlanRuntimePathsRequest", []fieldContract{
		{"snapshot", 1, protoreflect.MessageKind, scalar, true, contractPackage + "RuntimePathPlanningSnapshot", ""},
		{"host", 2, protoreflect.StringKind, scalar, false, "", ""},
		{"context", 3, protoreflect.MessageKind, scalar, true, contractPackage + "RuntimePathPlanningContext", ""},
		{"additional_hosts", 4, protoreflect.StringKind, repeated, false, "", ""},
	})
	assertMessage("PlanRuntimePathsResponse", []fieldContract{
		{"profile_id", 1, protoreflect.StringKind, scalar, true, "", ""},
		{"source_state_version", 2, protoreflect.MessageKind, scalar, true, contractPackage + "StateVersion", ""},
		{"paths", 3, protoreflect.MessageKind, repeated, false, contractPackage + "PathRef", ""},
		{"source", 4, protoreflect.EnumKind, scalar, false, "", contractPackage + "RuntimePathPlanSource"},
		{"match_key", 5, protoreflect.MessageKind, scalar, true, contractPackage + "RuntimePathMatchKey", ""},
		{"probe_policy", 6, protoreflect.MessageKind, scalar, true, contractPackage + "RuntimeProbePolicySnapshot", ""},
		{"primary", 7, protoreflect.MessageKind, scalar, true, contractPackage + "PathRef", ""},
		{"secondary", 8, protoreflect.MessageKind, scalar, true, contractPackage + "PathRef", ""},
		{"hedge_delay_ms", 9, protoreflect.Uint32Kind, scalar, false, "", ""},
		{"confidence_bps", 10, protoreflect.Uint32Kind, scalar, false, "", ""},
		{"reason_code", 11, protoreflect.EnumKind, scalar, false, "", contractPackage + "RoutePlanReasonCode"},
		{"valid_until_unix_ms", 12, protoreflect.Int64Kind, scalar, false, "", ""},
		{"route_plan_generation", 13, protoreflect.Uint64Kind, scalar, false, "", ""},
		{"graph_generation", 14, protoreflect.Uint64Kind, scalar, false, "", ""},
		{"graph_sha256", 15, protoreflect.StringKind, scalar, false, "", ""},
		{"policy_sha256", 16, protoreflect.StringKind, scalar, false, "", ""},
		{"eligible_candidate_count", 17, protoreflect.Uint32Kind, scalar, false, "", ""},
		{"network_context_id", 18, protoreflect.StringKind, scalar, false, "", ""},
		{"additional_plans", 19, protoreflect.MessageKind, repeated, false, contractPackage + "RuntimeHostPlan", ""},
	})
	assertMessage("RuntimeHostPlan", []fieldContract{
		{"host", 1, protoreflect.StringKind, scalar, false, "", ""},
		{"plan", 2, protoreflect.MessageKind, scalar, true, contractPackage + "PlanRuntimePathsResponse", ""},
	})
	assertMessage("BuildRoutePlanSnapshotRequest", []fieldContract{
		{"context", 1, protoreflect.MessageKind, scalar, true, contractPackage + "RuntimePathPlanningContext", ""},
		{"artifact_sha256", 2, protoreflect.StringKind, scalar, false, "", ""},
	})
	assertMessage("BuildRoutePlanSnapshotResponse", []fieldContract{
		{"profile_id", 1, protoreflect.StringKind, scalar, false, "", ""},
		{"source_state_version", 2, protoreflect.MessageKind, scalar, true, contractPackage + "StateVersion", ""},
		{"canonical_snapshot_json", 3, protoreflect.BytesKind, scalar, false, "", ""},
		{"generation", 4, protoreflect.Uint64Kind, scalar, false, "", ""},
		{"content_sha256", 5, protoreflect.StringKind, scalar, false, "", ""},
		{"graph_sha256", 6, protoreflect.StringKind, scalar, false, "", ""},
		{"policy_sha256", 7, protoreflect.StringKind, scalar, false, "", ""},
		{"network_context_id", 8, protoreflect.StringKind, scalar, false, "", ""},
		{"plan_count", 9, protoreflect.Uint32Kind, scalar, false, "", ""},
		{"source_plan_count", 10, protoreflect.Uint32Kind, scalar, false, "", ""},
		{"dropped_plan_count", 11, protoreflect.Uint32Kind, scalar, false, "", ""},
		{"schema_version", 12, protoreflect.Uint32Kind, scalar, false, "", ""},
		{"graph_generation", 13, protoreflect.Uint64Kind, scalar, false, "", ""},
		{"android_network_generation", 14, protoreflect.Uint64Kind, scalar, false, "", ""},
		{"network_generation", 15, protoreflect.Uint64Kind, scalar, false, "", ""},
		{"configuration_revision", 16, protoreflect.StringKind, scalar, false, "", ""},
	})
	assertMessage("RuntimePathMatchKey", []fieldContract{
		{"kind", 1, protoreflect.EnumKind, scalar, false, "", contractPackage + "RuntimeMatchKind"},
		{"value", 2, protoreflect.StringKind, scalar, false, "", ""},
	})
	assertMessage("RuntimeProbePolicySnapshot", []fieldContract{
		{"enabled", 1, protoreflect.BoolKind, scalar, false, "", ""},
		{"log_level", 2, protoreflect.EnumKind, scalar, false, "", contractPackage + "RuntimeLogLevel"},
		{"suspect_threshold", 3, protoreflect.Uint32Kind, scalar, false, "", ""},
		{"probe_timeout_ms", 4, protoreflect.Uint32Kind, scalar, false, "", ""},
		{"probe_expected", 5, protoreflect.StringKind, scalar, false, "", ""},
	})
	assertMessage("RuntimeEvidenceProducerRef", []fieldContract{
		{"opaque_id", 1, protoreflect.StringKind, scalar, false, "", ""},
		{"generation", 2, protoreflect.Uint64Kind, scalar, false, "", ""},
		{"kind", 3, protoreflect.EnumKind, scalar, false, "", contractPackage + "RuntimeEvidenceProducerKind"},
	})
	assertMessage("RuntimeEvidenceProvenance", []fieldContract{
		{"profile_id", 1, protoreflect.StringKind, scalar, false, "", ""},
		{"tunnel_session", 2, protoreflect.MessageKind, scalar, true, contractPackage + "TunnelSessionCursor", ""},
		{"tunnel_artifact", 3, protoreflect.MessageKind, scalar, true, contractPackage + "TunnelArtifactIdentity", ""},
		{"producer", 4, protoreflect.MessageKind, scalar, true, contractPackage + "RuntimeEvidenceProducerRef", ""},
	})

	metricID := messageDescriptor(t, files, "MetricSample").Fields().ByName("id")
	if metricID == nil || metricID.Number() != 11 || metricID.Kind() != protoreflect.StringKind || metricID.HasPresence() {
		t.Errorf("MetricSample.id contract = %v", metricID)
	}
	metricProvenance := messageDescriptor(t, files, "MetricSample").Fields().ByName("provenance")
	if metricProvenance == nil || metricProvenance.Number() != 12 ||
		messageName(metricProvenance) != contractPackage+"RuntimeEvidenceProvenance" ||
		!metricProvenance.HasPresence() {
		t.Errorf("MetricSample.provenance contract = %v", metricProvenance)
	}
	observation := messageDescriptor(t, files, "RuntimeObservation")
	for name, number := range map[protoreflect.Name]protoreflect.FieldNumber{"id": 1, "profile_id": 2} {
		field := observation.Fields().ByName(name)
		if field == nil || field.Number() != number || field.Kind() != protoreflect.StringKind || field.HasPresence() {
			t.Errorf("RuntimeObservation.%s contract = %v", name, field)
		}
	}
	observationProvenance := observation.Fields().ByName("provenance")
	if observationProvenance == nil || observationProvenance.Number() != 17 ||
		messageName(observationProvenance) != contractPackage+"RuntimeEvidenceProvenance" ||
		!observationProvenance.HasPresence() {
		t.Errorf("RuntimeObservation.provenance contract = %v", observationProvenance)
	}
	probeProvenance := messageDescriptor(t, files, "ProbePathsResponse").Fields().ByName("provenance")
	if probeProvenance == nil || probeProvenance.Number() != 18 ||
		messageName(probeProvenance) != contractPackage+"RuntimeEvidenceProvenance" ||
		!probeProvenance.HasPresence() {
		t.Errorf("ProbePathsResponse.provenance contract = %v", probeProvenance)
	}
	assertEnumValues(t, enumDescriptor(t, files, "RuntimeEvidenceProducerKind"), map[protoreflect.Name]protoreflect.EnumNumber{
		"RUNTIME_EVIDENCE_PRODUCER_KIND_UNSPECIFIED":        0,
		"RUNTIME_EVIDENCE_PRODUCER_KIND_CONNECTION_MONITOR": 1,
		"RUNTIME_EVIDENCE_PRODUCER_KIND_AUTOMATIC_PROBE":    2,
		"RUNTIME_EVIDENCE_PRODUCER_KIND_MANUAL_PROBE":       3,
		"RUNTIME_EVIDENCE_PRODUCER_KIND_STARTUP_SELF_TEST":  4,
	})
	assertEnumValues(t, enumDescriptor(t, files, "RuntimePathPlanSource"), map[protoreflect.Name]protoreflect.EnumNumber{
		"RUNTIME_PATH_PLAN_SOURCE_UNSPECIFIED":        0,
		"RUNTIME_PATH_PLAN_SOURCE_AVAILABLE_PATHS":    1,
		"RUNTIME_PATH_PLAN_SOURCE_RULE_OVERLAY_FIXED": 2,
		"RUNTIME_PATH_PLAN_SOURCE_RULE_OVERLAY":       3,
		"RUNTIME_PATH_PLAN_SOURCE_RUNTIME_POLICY":     4,
	})
}

func TestLegacyPlatformOperationsHaveFailClosedTypedSchemas(t *testing.T) {
	_, files := loadSchema(t)
	requestOperation := oneofDescriptor(t, files, "ExecuteRequest", "operation")
	responseResult := oneofDescriptor(t, files, "ExecuteResponse", "result")
	typed := map[protoreflect.Name][2]protoreflect.FullName{
		"report_ui_heartbeat":            {contractPackage + "ReportUiHeartbeatRequest", contractPackage + "ReportUiHeartbeatResponse"},
		"report_ui_session_end":          {contractPackage + "ReportUiSessionEndRequest", contractPackage + "ReportUiSessionEndResponse"},
		"probe_paths":                    {contractPackage + "ProbePathsRequest", contractPackage + "ProbePathsResponse"},
		"ensure_notification_permission": {contractPackage + "EnsureNotificationPermissionRequest", contractPackage + "EnsureNotificationPermissionResponse"},
		"open_app_settings":              {contractPackage + "OpenSettingsRequest", contractPackage + "OpenSettingsResponse"},
		"export_diagnostics":             {contractPackage + "ExportDiagnosticsRequest", contractPackage + "ExportDiagnosticsResponse"},
		"pick_profile_file":              {contractPackage + "PickProfileFileRequest", contractPackage + "PickProfileFileResponse"},
	}
	for fieldName, messages := range typed {
		requestField := requestOperation.Fields().ByName(fieldName)
		if messageName(requestField) != messages[0] {
			t.Errorf("%s request type = %v, want %s", fieldName, messageName(requestField), messages[0])
		}
		responseField := responseResult.Fields().ByName(fieldName)
		if messageName(responseField) != messages[1] {
			t.Errorf("%s response type = %v, want %s", fieldName, messageName(responseField), messages[1])
		}
	}
	for _, execute := range []protoreflect.OneofDescriptor{requestOperation, responseResult} {
		field := execute.Fields().ByName("open_battery_optimization_settings")
		want := protoreflect.FullName(contractPackage + "DeferredOperationRequest")
		if execute == responseResult {
			want = contractPackage + "DeferredOperationResponse"
		}
		if messageName(field) != want {
			t.Errorf("OP209 tombstone type = %v, want %s", messageName(field), want)
		}
	}

	assertEnumValues(t, enumDescriptor(t, files, "UiLifecycleState"), map[protoreflect.Name]protoreflect.EnumNumber{
		"UI_LIFECYCLE_STATE_UNSPECIFIED": 0,
		"UI_LIFECYCLE_STATE_RESUMED":     1,
		"UI_LIFECYCLE_STATE_INACTIVE":    2,
		"UI_LIFECYCLE_STATE_PAUSED":      3,
		"UI_LIFECYCLE_STATE_DETACHED":    4,
		"UI_LIFECYCLE_STATE_HIDDEN":      5,
	})
	assertEnumValues(t, enumDescriptor(t, files, "UiPointerEventKind"), map[protoreflect.Name]protoreflect.EnumNumber{
		"UI_POINTER_EVENT_KIND_UNSPECIFIED": 0,
		"UI_POINTER_EVENT_KIND_DOWN":        1,
		"UI_POINTER_EVENT_KIND_UP":          2,
		"UI_POINTER_EVENT_KIND_CANCEL":      3,
	})
	heartbeat := messageDescriptor(t, files, "ReportUiHeartbeatRequest")
	assertExactFields(t, heartbeat, map[protoreflect.Name]protoreflect.FieldNumber{
		"session_id":                        1,
		"sequence":                          2,
		"client_unix_ms":                    3,
		"tab_index":                         4,
		"busy":                              5,
		"busy_phase":                        6,
		"runtime_refresh_in_progress":       7,
		"startup_self_test_in_progress":     8,
		"export_diagnostics_in_progress":    9,
		"lifecycle":                         10,
		"tunnel_state":                      11,
		"event_loop_lag_ms":                 12,
		"max_event_loop_lag_ms":             13,
		"skipped_count":                     14,
		"frame_count":                       15,
		"frame_slow_count":                  16,
		"frame_frozen_count":                17,
		"frame_max_build_ms":                18,
		"frame_max_raster_ms":               19,
		"frame_max_total_ms":                20,
		"frame_last_slow_unix_ms":           21,
		"input_pointer_down_count":          22,
		"input_pointer_up_count":            23,
		"input_pointer_cancel_count":        24,
		"input_last_pointer_down_unix_ms":   25,
		"input_last_pointer_up_unix_ms":     26,
		"input_last_pointer_cancel_unix_ms": 27,
		"input_last_pointer_unix_ms":        28,
		"input_last_pointer_kind":           29,
		"reason":                            30,
	})
	for index := 0; index < heartbeat.Fields().Len(); index++ {
		if field := heartbeat.Fields().Get(index); !field.HasPresence() {
			t.Errorf("ReportUiHeartbeatRequest.%s must preserve presence", field.Name())
		}
	}
	sessionEnd := messageDescriptor(t, files, "ReportUiSessionEndRequest")
	assertExactFields(t, sessionEnd, map[protoreflect.Name]protoreflect.FieldNumber{
		"session_id":     1,
		"sequence":       2,
		"client_unix_ms": 3,
		"lifecycle":      4,
		"tunnel_state":   5,
		"reason":         6,
	})
	for index := 0; index < sessionEnd.Fields().Len(); index++ {
		if field := sessionEnd.Fields().Get(index); !field.HasPresence() {
			t.Errorf("ReportUiSessionEndRequest.%s must preserve presence", field.Name())
		}
	}
	telemetryReceipt := messageDescriptor(t, files, "UiTelemetryReceipt")
	assertEnumValues(t, enumDescriptor(t, files, "UiTelemetryDisposition"), map[protoreflect.Name]protoreflect.EnumNumber{
		"UI_TELEMETRY_DISPOSITION_UNSPECIFIED":    0,
		"UI_TELEMETRY_DISPOSITION_ACCEPTED":       1,
		"UI_TELEMETRY_DISPOSITION_PERSISTED":      2,
		"UI_TELEMETRY_DISPOSITION_COALESCED":      3,
		"UI_TELEMETRY_DISPOSITION_ENDED":          4,
		"UI_TELEMETRY_DISPOSITION_ALREADY_ENDED":  5,
		"UI_TELEMETRY_DISPOSITION_STALE":          6,
		"UI_TELEMETRY_DISPOSITION_REJECTED_ENDED": 7,
	})
	assertExactFields(t, telemetryReceipt, map[protoreflect.Name]protoreflect.FieldNumber{
		"session_id":        1,
		"accepted_sequence": 2,
		"disposition":       3,
		"durable_sequence":  4,
		"ended_sequence":    5,
		"accepted_unix_ms":  6,
	})
	for index := 0; index < telemetryReceipt.Fields().Len(); index++ {
		if field := telemetryReceipt.Fields().Get(index); !field.HasPresence() {
			t.Errorf("UiTelemetryReceipt.%s must preserve presence", field.Name())
		}
	}

	assertEnumValues(t, enumDescriptor(t, files, "PathProbeSource"), map[protoreflect.Name]protoreflect.EnumNumber{
		"PATH_PROBE_SOURCE_UNSPECIFIED":        0,
		"PATH_PROBE_SOURCE_REQUEST":            1,
		"PATH_PROBE_SOURCE_AVAILABLE_PATHS":    2,
		"PATH_PROBE_SOURCE_RULE_OVERLAY_FIXED": 3,
		"PATH_PROBE_SOURCE_RULE_OVERLAY":       4,
		"PATH_PROBE_SOURCE_RUNTIME_POLICY":     5,
		"PATH_PROBE_SOURCE_UNAVAILABLE":        6,
	})
	probeRequest := messageDescriptor(t, files, "ProbePathsRequest")
	assertExactFields(t, probeRequest, map[protoreflect.Name]protoreflect.FieldNumber{
		"profile_id":     1,
		"url":            2,
		"timeout_ms":     3,
		"expected":       4,
		"record_samples": 6,
		"max_paths":      7,
	})
	probeResult := messageDescriptor(t, files, "PathProbeResult")
	if field := probeResult.Fields().ByName("path"); messageName(field) != contractPackage+"PathRef" {
		t.Errorf("PathProbeResult.path type = %v", messageName(field))
	}

	assertEnumValues(t, enumDescriptor(t, files, "ActivityRequestState"), map[protoreflect.Name]protoreflect.EnumNumber{
		"ACTIVITY_REQUEST_STATE_UNSPECIFIED": 0,
		"ACTIVITY_REQUEST_STATE_PENDING":     1,
		"ACTIVITY_REQUEST_STATE_COMPLETED":   2,
		"ACTIVITY_REQUEST_STATE_CANCELLED":   3,
		"ACTIVITY_REQUEST_STATE_EXPIRED":     4,
		"ACTIVITY_REQUEST_STATE_FAILED":      5,
	})
	activityRef := messageDescriptor(t, files, "ActivityRequestRef")
	assertExactFields(t, activityRef, map[protoreflect.Name]protoreflect.FieldNumber{
		"logical_id":          1,
		"operation":           2,
		"payload_fingerprint": 3,
		"created_unix_ms":     4,
		"expires_unix_ms":     5,
	})
	for index := 0; index < activityRef.Fields().Len(); index++ {
		if field := activityRef.Fields().Get(index); !field.HasPresence() {
			t.Errorf("ActivityRequestRef.%s must preserve presence", field.Name())
		}
	}
	assertExactFields(t, messageDescriptor(t, files, "ActivityResumeFence"), map[protoreflect.Name]protoreflect.FieldNumber{
		"activity_generation": 1,
		"resume_sequence":     2,
	})
	assertExactFields(t, messageDescriptor(t, files, "ActivityRequestReceipt"), map[protoreflect.Name]protoreflect.FieldNumber{
		"ref":              1,
		"state":            2,
		"replayed":         3,
		"updated_unix_ms":  4,
		"terminal_unix_ms": 5,
		"terminal_error":   6,
	})

	activityActions := map[protoreflect.Name]map[protoreflect.Name]protoreflect.FullName{
		"EnsureNotificationPermissionRequest": {
			"begin": contractPackage + "BeginEnsureNotificationPermissionRequest",
			"query": contractPackage + "QueryActivityRequest",
		},
		"OpenSettingsRequest": {
			"begin": contractPackage + "BeginOpenSettingsRequest",
			"query": contractPackage + "QueryActivityRequest",
		},
		"ExportDiagnosticsRequest": {
			"begin":        contractPackage + "BeginExportDiagnosticsRequest",
			"append_chunk": contractPackage + "AppendDiagnosticsExportChunkRequest",
			"query":        contractPackage + "QueryActivityRequest",
		},
		"PickProfileFileRequest": {
			"begin": contractPackage + "BeginPickProfileFileRequest",
			"query": contractPackage + "QueryActivityRequest",
		},
	}
	for message, expected := range activityActions {
		action := oneofDescriptor(t, files, message, "action")
		if got := action.Fields().Len(); got != len(expected) {
			t.Errorf("%s.action field count = %d, want %d", message, got, len(expected))
		}
		for name, want := range expected {
			if got := messageName(action.Fields().ByName(name)); got != want {
				t.Errorf("%s.%s type = %v, want %s", message, name, got, want)
			}
		}
	}

	assertEnumValues(t, enumDescriptor(t, files, "SettingsDestination"), map[protoreflect.Name]protoreflect.EnumNumber{
		"SETTINGS_DESTINATION_UNSPECIFIED":          0,
		"SETTINGS_DESTINATION_APPLICATION_DETAILS":  1,
		"SETTINGS_DESTINATION_GENERAL":              2,
		"SETTINGS_DESTINATION_BATTERY_OPTIMIZATION": 3,
	})
	settingsStatus := messageDescriptor(t, files, "SettingsActivityStatus")
	assertExactFields(t, settingsStatus, map[protoreflect.Name]protoreflect.FieldNumber{
		"requested_destination": 1,
		"launched_destination":  2,
		"requested":             3,
		"launched":              4,
		"launch_fence":          5,
		"resumed_fence":         6,
	})
	for _, name := range []protoreflect.Name{"requested_destination", "launched_destination", "requested", "launched"} {
		if field := settingsStatus.Fields().ByName(name); field == nil || !field.HasPresence() {
			t.Errorf("SettingsActivityStatus.%s must preserve presence", name)
		}
	}

	manifest := messageDescriptor(t, files, "DiagnosticsExportManifest")
	assertExactFields(t, manifest, map[protoreflect.Name]protoreflect.FieldNumber{
		"file_name":          1,
		"media_type":         2,
		"content_size_bytes": 3,
		"content_sha256":     4,
		"chunk_count":        5,
	})
	chunk := messageDescriptor(t, files, "DiagnosticsExportChunk")
	assertExactFields(t, chunk, map[protoreflect.Name]protoreflect.FieldNumber{
		"index":       1,
		"data":        2,
		"data_sha256": 3,
	})
	if field := chunk.Fields().ByName("data"); field == nil || field.Kind() != protoreflect.BytesKind || !field.HasPresence() {
		t.Errorf("DiagnosticsExportChunk.data kind/presence = %v/%v", fieldKind(field), field != nil && field.HasPresence())
	}
	assertExactFields(t, messageDescriptor(t, files, "PickedProfileFile"), map[protoreflect.Name]protoreflect.FieldNumber{
		"source_name":   1,
		"content_lease": 5,
	})
	picked := messageDescriptor(t, files, "PickedProfileFile")
	for fieldNumber, fieldName := range map[protoreflect.FieldNumber]protoreflect.Name{
		2: "content",
		3: "content_size_bytes",
		4: "content_sha256",
	} {
		assertReservedProfileContentField(t, picked, fieldNumber, fieldName)
	}
	if field := picked.Fields().ByName("content_lease"); field == nil ||
		!field.HasPresence() || messageName(field) != contractPackage+"ProfileContentLease" {
		t.Errorf("PickedProfileFile.content_lease type/presence = %v/%t", messageName(field), field != nil && field.HasPresence())
	}

	activityOutcomes := map[protoreflect.Name][]protoreflect.Name{
		"EnsureNotificationPermissionResponse": {"completed", "cancelled", "expired"},
		"OpenSettingsResponse":                 {"completed", "cancelled", "expired"},
		"ExportDiagnosticsResponse":            {"completed", "cancelled", "expired"},
		"PickProfileFileResponse":              {"completed", "cancelled", "expired"},
	}
	for message, expected := range activityOutcomes {
		outcome := oneofDescriptor(t, files, message, "outcome")
		if got := outcome.Fields().Len(); got != len(expected) {
			t.Errorf("%s.outcome field count = %d, want %d", message, got, len(expected))
		}
		for _, name := range expected {
			if outcome.Fields().ByName(name) == nil {
				t.Errorf("%s.outcome.%s is missing", message, name)
			}
		}
	}
}

func TestMutationRecoveryContractIsFullyTyped(t *testing.T) {
	_, files := loadSchema(t)
	requestOperation := oneofDescriptor(t, files, "ExecuteRequest", "operation")
	responseResult := oneofDescriptor(t, files, "ExecuteResponse", "result")
	if field := requestOperation.Fields().ByName("query_mutation"); field == nil || field.Message().FullName() != contractPackage+"QueryMutationRequest" {
		t.Fatalf("query_mutation request type = %v", messageName(field))
	}
	if field := responseResult.Fields().ByName("query_mutation"); field == nil || field.Message().FullName() != contractPackage+"QueryMutationResponse" {
		t.Fatalf("query_mutation response type = %v", messageName(field))
	}
	if field := requestOperation.Fields().ByName("list_mutations"); field == nil || field.Message().FullName() != contractPackage+"ListMutationsRequest" {
		t.Fatalf("list_mutations request type = %v", messageName(field))
	}
	if field := responseResult.Fields().ByName("list_mutations"); field == nil || field.Message().FullName() != contractPackage+"ListMutationsResponse" {
		t.Fatalf("list_mutations response type = %v", messageName(field))
	}
	assertExactFields(t, messageDescriptor(t, files, "MutationRef"), map[protoreflect.Name]protoreflect.FieldNumber{
		"logical_id":          1,
		"operation":           2,
		"payload_fingerprint": 3,
		"created_unix_ms":     4,
		"expires_unix_ms":     5,
	})
	assertExactFields(t, messageDescriptor(t, files, "StateVersion"), map[protoreflect.Name]protoreflect.FieldNumber{
		"lineage":    1,
		"generation": 2,
	})
	assertExactFields(t, messageDescriptor(t, files, "MutationReceipt"), map[protoreflect.Name]protoreflect.FieldNumber{
		"ref":              1,
		"state":            2,
		"state_version":    3,
		"terminal_unix_ms": 4,
	})
	if field := messageDescriptor(t, files, "MutationReceipt").Fields().ByName("state_version"); messageName(field) != contractPackage+"StateVersion" {
		t.Errorf("MutationReceipt.state_version type = %v", messageName(field))
	}
	assertExactFields(t, messageDescriptor(t, files, "ListMutationsResponse"), map[protoreflect.Name]protoreflect.FieldNumber{
		"mutations":            1,
		"next_page_token":      2,
		"dedupe_floor_unix_ms": 3,
		"snapshot_version":     4,
		"snapshot_unix_ms":     5,
	})
	if field := messageDescriptor(t, files, "ListMutationsResponse").Fields().ByName("snapshot_version"); messageName(field) != contractPackage+"StateVersion" {
		t.Errorf("ListMutationsResponse.snapshot_version type = %v", messageName(field))
	}
	queryResponse := messageDescriptor(t, files, "QueryMutationResponse")
	assertExactFields(t, queryResponse, map[protoreflect.Name]protoreflect.FieldNumber{
		"receipt":                  1,
		"committed_profile_id":     2,
		"target_clear":             3,
		"temporary_target_route":   4,
		"persistent_repair":        5,
		"enhancement_grant":        6,
		"enhancement_target_cache": 7,
		"target_transfer_control":  8,
		"terminal_error":           13,
	})
	if got := queryResponse.Oneofs().Len(); got != 1 {
		t.Errorf("QueryMutationResponse oneof count = %d, want 1 synthetic optional", got)
	}
	if field := queryResponse.Fields().ByName("receipt"); messageName(field) != contractPackage+"MutationReceipt" {
		t.Errorf("QueryMutationResponse.receipt type = %v", messageName(field))
	}
	if field := queryResponse.Fields().ByName("terminal_error"); messageName(field) != contractPackage+"StructuredError" {
		t.Errorf("QueryMutationResponse.terminal_error type = %v", messageName(field))
	} else if field.ContainingOneof() != nil {
		t.Errorf("QueryMutationResponse.terminal_error must not belong to a oneof")
	}
	if field := queryResponse.Fields().ByName("committed_profile_id"); field == nil || !field.HasPresence() {
		t.Errorf("QueryMutationResponse.committed_profile_id must preserve presence")
	}
	for _, responseName := range []protoreflect.Name{
		"SaveProfileResponse",
		"ActivateProfileResponse",
		"RenameProfileResponse",
		"DeleteProfileResponse",
	} {
		message := messageDescriptor(t, files, responseName)
		assertExactFields(t, message, map[protoreflect.Name]protoreflect.FieldNumber{
			"profile_id": 1,
			"mutation":   2,
		})
		if field := message.Fields().ByName("profile_id"); field == nil {
			t.Errorf("%s.profile_id is missing", responseName)
		} else if field.Kind() != protoreflect.StringKind {
			t.Errorf("%s.profile_id kind = %v, want string", responseName, field.Kind())
		}
		field := message.Fields().ByName("mutation")
		if messageName(field) != contractPackage+"MutationReceipt" {
			t.Errorf("%s.mutation type = %v", responseName, messageName(field))
		}
	}
}

func TestRuntimeMutationOperationsAreFullyTyped(t *testing.T) {
	_, files := loadSchema(t)
	requestOperation := oneofDescriptor(t, files, "ExecuteRequest", "operation")
	responseResult := oneofDescriptor(t, files, "ExecuteResponse", "result")
	typed := map[protoreflect.Name]protoreflect.FullName{
		"upsert_runtime_policy":     contractPackage + "UpsertRuntimePolicyRequest",
		"upsert_rule_overlay":       contractPackage + "UpsertRuleOverlayRequest",
		"delete_rule_overlay":       contractPackage + "DeleteRuleOverlayRequest",
		"clear_decision_cache":      contractPackage + "ClearDecisionCacheRequest",
		"restore_decision_cache":    contractPackage + "RestoreDecisionCacheRequest",
		"clear_runtime_diagnostics": contractPackage + "ClearRuntimeDiagnosticsRequest",
	}
	for fieldName, requestType := range typed {
		requestField := requestOperation.Fields().ByName(fieldName)
		if requestField == nil || requestField.Message().FullName() != requestType {
			t.Errorf("%s request type = %v, want %s", fieldName, messageName(requestField), requestType)
		}
		responseField := responseResult.Fields().ByName(fieldName)
		if responseField == nil || responseField.Message().FullName() != contractPackage+"RuntimeMutationResponse" {
			t.Errorf("%s response type = %v, want %sRuntimeMutationResponse", fieldName, messageName(responseField), contractPackage)
		}
	}

	assertExactFields(t, messageDescriptor(t, files, "RuntimePolicyCommand"), map[protoreflect.Name]protoreflect.FieldNumber{
		"enabled":           1,
		"candidate_paths":   2,
		"strategy":          3,
		"log_level":         4,
		"cache_ttl_seconds": 5,
		"suspect_threshold": 6,
		"probe_timeout_ms":  7,
		"probe_expected":    8,
		"bandwidth_bytes":   9,
	})
	if field := messageDescriptor(t, files, "RuntimePolicyCommand").Fields().ByName("enabled"); field == nil || !field.HasPresence() {
		t.Error("RuntimePolicyCommand.enabled must preserve presence")
	}
	for _, fieldName := range []protoreflect.Name{"cache_ttl_seconds", "bandwidth_bytes"} {
		if field := messageDescriptor(t, files, "RuntimePolicyCommand").Fields().ByName(fieldName); field == nil || field.Kind() != protoreflect.Uint64Kind {
			t.Errorf("RuntimePolicyCommand.%s kind = %v, want uint64", fieldName, fieldKind(field))
		}
	}
	policyRequest := messageDescriptor(t, files, "UpsertRuntimePolicyRequest")
	assertExactFields(t, policyRequest, map[protoreflect.Name]protoreflect.FieldNumber{
		"profile_id": 1,
		"policy":     2,
		"built_in":   3,
		"custom":     4,
	})
	if got := messageName(policyRequest.Fields().ByName("policy")); got != contractPackage+"RuntimePolicyCommand" {
		t.Errorf("UpsertRuntimePolicyRequest.policy type = %v", got)
	}

	assertExactFields(t, messageDescriptor(t, files, "RuleOverlayCommand"), map[protoreflect.Name]protoreflect.FieldNumber{
		"name":              1,
		"enabled":           2,
		"kind":              3,
		"value":             4,
		"candidate_paths":   5,
		"strategy":          6,
		"cache_ttl_seconds": 7,
		"fixed_path":        8,
	})
	if field := messageDescriptor(t, files, "RuleOverlayCommand").Fields().ByName("enabled"); field == nil || !field.HasPresence() {
		t.Error("RuleOverlayCommand.enabled must preserve presence")
	}
	if field := messageDescriptor(t, files, "RuleOverlayCommand").Fields().ByName("kind"); field == nil || field.Kind() != protoreflect.EnumKind || field.Enum().FullName() != contractPackage+"RuntimeMatchKind" {
		t.Errorf("RuleOverlayCommand.kind type = %v, want RuntimeMatchKind", fieldKind(field))
	}
	if field := messageDescriptor(t, files, "RuleOverlayCommand").Fields().ByName("cache_ttl_seconds"); field == nil || field.Kind() != protoreflect.Uint64Kind {
		t.Errorf("RuleOverlayCommand.cache_ttl_seconds kind = %v, want uint64", fieldKind(field))
	}
	updateRule := messageDescriptor(t, files, "UpdateRuleOverlayCommand")
	assertExactFields(t, updateRule, map[protoreflect.Name]protoreflect.FieldNumber{
		"rule_id": 1,
		"rule":    2,
	})
	if got := messageName(updateRule.Fields().ByName("rule")); got != contractPackage+"RuleOverlayCommand" {
		t.Errorf("UpdateRuleOverlayCommand.rule type = %v", got)
	}
	ruleRequest := messageDescriptor(t, files, "UpsertRuleOverlayRequest")
	assertExactFields(t, ruleRequest, map[protoreflect.Name]protoreflect.FieldNumber{
		"profile_id":                      1,
		"create":                          2,
		"update":                          3,
		"expected_configuration_revision": 4,
	})
	ruleAction := oneofDescriptor(t, files, "UpsertRuleOverlayRequest", "action")
	if got := ruleAction.Fields().Len(); got != 2 {
		t.Errorf("UpsertRuleOverlayRequest.action field count = %d, want 2", got)
	}
	if got := messageName(ruleAction.Fields().ByName("create")); got != contractPackage+"RuleOverlayCommand" {
		t.Errorf("UpsertRuleOverlayRequest.create type = %v", got)
	}
	if got := messageName(ruleAction.Fields().ByName("update")); got != contractPackage+"UpdateRuleOverlayCommand" {
		t.Errorf("UpsertRuleOverlayRequest.update type = %v", got)
	}

	assertExactFields(t, messageDescriptor(t, files, "DeleteRuleOverlayRequest"), map[protoreflect.Name]protoreflect.FieldNumber{
		"profile_id":                      1,
		"rule_id":                         2,
		"expected_configuration_revision": 3,
	})
	assertExactFields(t, messageDescriptor(t, files, "DecisionCacheMatch"), map[protoreflect.Name]protoreflect.FieldNumber{
		"match_kind":  1,
		"match_value": 2,
	})
	if field := messageDescriptor(t, files, "DecisionCacheMatch").Fields().ByName("match_kind"); field == nil || field.Kind() != protoreflect.EnumKind || field.Enum().FullName() != contractPackage+"RuntimeMatchKind" {
		t.Errorf("DecisionCacheMatch.match_kind type = %v, want RuntimeMatchKind", fieldKind(field))
	}
	assertExactFields(t, messageDescriptor(t, files, "ClearAllDecisionCache"), map[protoreflect.Name]protoreflect.FieldNumber{})
	cacheRequest := messageDescriptor(t, files, "ClearDecisionCacheRequest")
	assertExactFields(t, cacheRequest, map[protoreflect.Name]protoreflect.FieldNumber{
		"profile_id": 1,
		"all":        2,
		"match":      3,
	})
	cacheScope := oneofDescriptor(t, files, "ClearDecisionCacheRequest", "scope")
	if got := cacheScope.Fields().Len(); got != 2 {
		t.Errorf("ClearDecisionCacheRequest.scope field count = %d, want 2", got)
	}
	if got := messageName(cacheScope.Fields().ByName("all")); got != contractPackage+"ClearAllDecisionCache" {
		t.Errorf("ClearDecisionCacheRequest.all type = %v", got)
	}
	if got := messageName(cacheScope.Fields().ByName("match")); got != contractPackage+"DecisionCacheMatch" {
		t.Errorf("ClearDecisionCacheRequest.match type = %v", got)
	}

	assertExactFields(t, messageDescriptor(t, files, "RestoreDecisionCacheRequest"), map[protoreflect.Name]protoreflect.FieldNumber{
		"profile_id":        1,
		"runtime_change_id": 2,
	})
	assertExactFields(t, messageDescriptor(t, files, "ClearRuntimeDiagnosticsRequest"), map[protoreflect.Name]protoreflect.FieldNumber{
		"profile_id": 1,
	})
	runtimeResponse := messageDescriptor(t, files, "RuntimeMutationResponse")
	assertExactFields(t, runtimeResponse, map[protoreflect.Name]protoreflect.FieldNumber{
		"profile_id": 1,
		"mutation":   2,
	})
	if got := messageName(runtimeResponse.Fields().ByName("mutation")); got != contractPackage+"MutationReceipt" {
		t.Errorf("RuntimeMutationResponse.mutation type = %v", got)
	}
}

func TestRoutingPolicyContractIsTypedVersionedAndPresenceAware(t *testing.T) {
	_, files := loadSchema(t)
	assertEnumValues(t, enumDescriptor(t, files, "RoutingPolicyMode"), map[protoreflect.Name]protoreflect.EnumNumber{
		"ROUTING_POLICY_MODE_UNSPECIFIED": 0,
		"ROUTING_POLICY_MODE_BUILT_IN":    1,
		"ROUTING_POLICY_MODE_CUSTOM":      2,
	})
	assertEnumValues(t, enumDescriptor(t, files, "RoutingPolicyMigrationState"), map[protoreflect.Name]protoreflect.EnumNumber{
		"ROUTING_POLICY_MIGRATION_STATE_UNSPECIFIED":                     0,
		"ROUTING_POLICY_MIGRATION_STATE_NOT_REQUIRED":                    1,
		"ROUTING_POLICY_MIGRATION_STATE_LEGACY_HOST_PREFERENCE_REQUIRED": 2,
		"ROUTING_POLICY_MIGRATION_STATE_ADOPTED":                         3,
	})
	assertEnumValues(t, enumDescriptor(t, files, "RoutingPolicyCompatibility"), map[protoreflect.Name]protoreflect.EnumNumber{
		"ROUTING_POLICY_COMPATIBILITY_UNSPECIFIED":          0,
		"ROUTING_POLICY_COMPATIBILITY_APPLICABLE":           1,
		"ROUTING_POLICY_COMPATIBILITY_NEEDS_PATH_SELECTION": 2,
		"ROUTING_POLICY_COMPATIBILITY_PROFILE_CHANGED":      3,
		"ROUTING_POLICY_COMPATIBILITY_TEMPLATE_UNAVAILABLE": 4,
		"ROUTING_POLICY_COMPATIBILITY_MIGRATION_REQUIRED":   5,
	})

	assertExactFields(t, messageDescriptor(t, files, "BuiltInPolicyRef"), map[protoreflect.Name]protoreflect.FieldNumber{
		"id": 1, "version": 2,
	})
	assertExactFields(t, messageDescriptor(t, files, "RoutingPolicyIssue"), map[protoreflect.Name]protoreflect.FieldNumber{
		"code": 1, "message_key": 2, "field": 3, "path": 4,
	})
	bundle := messageDescriptor(t, files, "RoutingPolicyBundle")
	assertExactFields(t, bundle, map[protoreflect.Name]protoreflect.FieldNumber{
		"profile_id": 1, "mode": 2, "built_in": 3, "runtime_policy": 4,
		"dynamic_rules_enabled": 5, "policy_sha256": 6,
		"resolved_profile_content_sha256": 7, "compatibility": 8,
		"issues": 9, "migration_state": 10,
	})
	if field := bundle.Fields().ByName("dynamic_rules_enabled"); field == nil || !field.HasPresence() {
		t.Fatal("RoutingPolicyBundle.dynamic_rules_enabled must preserve presence")
	}
	for fieldName, expectedType := range map[protoreflect.Name]protoreflect.FullName{
		"built_in":       contractPackage + "BuiltInPolicyRef",
		"runtime_policy": contractPackage + "RuntimePolicy",
		"issues":         contractPackage + "RoutingPolicyIssue",
	} {
		field := bundle.Fields().ByName(fieldName)
		if field == nil || messageName(field) != expectedType {
			t.Errorf("RoutingPolicyBundle.%s type = %v, want %s", fieldName, messageName(field), expectedType)
		}
	}

	assertExactFields(t, messageDescriptor(t, files, "RoutingPolicyEvidence"), map[protoreflect.Name]protoreflect.FieldNumber{
		"policy_sha256": 1, "mode": 2, "built_in": 3,
		"dynamic_rules_enabled": 4, "profile_content_sha256": 5,
	})
	assertExactFields(t, messageDescriptor(t, files, "RoutingPolicyImpact"), map[protoreflect.Name]protoreflect.FieldNumber{
		"old_profile_content_sha256": 1, "new_profile_content_sha256": 2,
		"old_policy_sha256": 3, "new_policy_sha256": 4, "compatibility": 5,
		"issues": 6, "requires_user_decision": 7,
	})

	selectBuiltIn := messageDescriptor(t, files, "SelectBuiltInPolicyCommand")
	assertExactFields(t, selectBuiltIn, map[protoreflect.Name]protoreflect.FieldNumber{
		"ref": 1, "selected_proxy_path": 2,
		"expected_profile_content_sha256": 3, "expected_current_policy_sha256": 4,
	})
	if field := selectBuiltIn.Fields().ByName("selected_proxy_path"); field == nil || !field.HasPresence() {
		t.Fatal("SelectBuiltInPolicyCommand.selected_proxy_path must preserve presence")
	}
	custom := messageDescriptor(t, files, "UpsertCustomRoutingPolicyCommand")
	assertExactFields(t, custom, map[protoreflect.Name]protoreflect.FieldNumber{
		"runtime_policy": 1, "dynamic_rules_enabled": 2,
		"expected_profile_content_sha256": 3, "expected_current_policy_sha256": 4,
	})
	if field := custom.Fields().ByName("dynamic_rules_enabled"); field == nil || !field.HasPresence() {
		t.Fatal("UpsertCustomRoutingPolicyCommand.dynamic_rules_enabled must preserve presence")
	}

	initial := oneofDescriptor(t, files, "InitialRoutingPolicySelection", "selection")
	if initial.Fields().Len() != 2 || initial.Fields().ByName("built_in") == nil || initial.Fields().ByName("custom") == nil {
		t.Fatalf("InitialRoutingPolicySelection.selection = %v, want built_in/custom", initial.Fields())
	}
	reconcile := oneofDescriptor(t, files, "RoutingPolicyReconcileDecision", "decision")
	if reconcile.Fields().Len() != 2 || reconcile.Fields().ByName("accept_builtin_resolution") == nil || reconcile.Fields().ByName("acknowledge_custom_needs_attention") == nil {
		t.Fatalf("RoutingPolicyReconcileDecision.decision = %v", reconcile.Fields())
	}

	assertExactFields(t, messageDescriptor(t, files, "ListBuiltInPoliciesRequest"), map[protoreflect.Name]protoreflect.FieldNumber{
		"profile_id": 1, "expected_profile_content_sha256": 2, "minimum_state_version": 3,
	})
	assertExactFields(t, messageDescriptor(t, files, "BuiltInPolicyResolution"), map[protoreflect.Name]protoreflect.FieldNumber{
		"ref": 1, "display_name_key": 2, "description_key": 3, "icon_key": 4,
		"display_order": 5, "compatibility": 6, "resolved": 7, "issues": 8,
		"requires_proxy_path_selection": 9,
	})
	assertExactFields(t, messageDescriptor(t, files, "ListBuiltInPoliciesResponse"), map[protoreflect.Name]protoreflect.FieldNumber{
		"profile_id": 1, "profile_content_sha256": 2, "policies": 3,
		"state_version": 4, "catalog_sha256": 5,
	})
	assertExactFields(t, messageDescriptor(t, files, "AdoptLegacyRoutingPolicyAuthorityRequest"), map[protoreflect.Name]protoreflect.FieldNumber{
		"expected_catalog_state_version": 1, "legacy_smart_routing": 2,
		"legacy_preferences_generation": 3, "legacy_host_state_version": 4,
	})
	assertExactFields(t, messageDescriptor(t, files, "AdoptLegacyRoutingPolicyAuthorityResponse"), map[protoreflect.Name]protoreflect.FieldNumber{
		"mutation": 1, "adoption_witness_sha256": 2,
	})

	requestOperation := oneofDescriptor(t, files, "ExecuteRequest", "operation")
	responseResult := oneofDescriptor(t, files, "ExecuteResponse", "result")
	for name, types := range map[protoreflect.Name][2]protoreflect.FullName{
		"list_built_in_policies": {
			contractPackage + "ListBuiltInPoliciesRequest",
			contractPackage + "ListBuiltInPoliciesResponse",
		},
		"adopt_legacy_routing_policy_authority": {
			contractPackage + "AdoptLegacyRoutingPolicyAuthorityRequest",
			contractPackage + "AdoptLegacyRoutingPolicyAuthorityResponse",
		},
	} {
		if got := messageName(requestOperation.Fields().ByName(name)); got != types[0] {
			t.Errorf("ExecuteRequest.%s type = %s, want %s", name, got, types[0])
		}
		if got := messageName(responseResult.Fields().ByName(name)); got != types[1] {
			t.Errorf("ExecuteResponse.%s type = %s, want %s", name, got, types[1])
		}
	}
}

func TestCanonicalTypedMutationJSONIsPresenceAwareAndStable(t *testing.T) {
	_, files := loadSchema(t)

	rule := dynamicpb.NewMessage(messageDescriptor(t, files, "UpsertRuleOverlayRequest"))
	if err := (protojson.UnmarshalOptions{DiscardUnknown: false}).Unmarshal([]byte(`{
		"profileId":"profile-home",
		"update":{
			"ruleId":"rule-1",
			"rule":{
				"enabled":false,
				"kind":"RUNTIME_MATCH_KIND_DOMAIN",
				"candidatePaths":[{"type":"PATH_TYPE_DIRECT"}],
				"strategy":"RUNTIME_STRATEGY_STICKY"
			}
		}
	}`), rule); err != nil {
		t.Fatalf("decode typed mutation: %v", err)
	}
	ruleJSON, err := json.Marshal(canonicalTypedMutationMessage(rule.ProtoReflect()))
	if err != nil {
		t.Fatalf("canonicalize typed mutation: %v", err)
	}
	const wantRule = `{"profile_id":"profile-home","update":{"rule":{"candidate_paths":[{"type":"PATH_TYPE_DIRECT"}],"enabled":false,"kind":"RUNTIME_MATCH_KIND_DOMAIN","strategy":"RUNTIME_STRATEGY_STICKY"},"rule_id":"rule-1"}}`
	if got := string(ruleJSON); got != wantRule {
		t.Fatalf("canonical rule mutation = %s, want %s", got, wantRule)
	}

	clearAll := dynamicpb.NewMessage(messageDescriptor(t, files, "ClearDecisionCacheRequest"))
	if err := (protojson.UnmarshalOptions{DiscardUnknown: false}).Unmarshal([]byte(`{
		"profileId":"profile-home",
		"all":{}
	}`), clearAll); err != nil {
		t.Fatalf("decode clear-all mutation: %v", err)
	}
	clearAllJSON, err := json.Marshal(canonicalTypedMutationMessage(clearAll.ProtoReflect()))
	if err != nil {
		t.Fatalf("canonicalize clear-all mutation: %v", err)
	}
	if got, want := string(clearAllJSON), `{"all":{},"profile_id":"profile-home"}`; got != want {
		t.Fatalf("canonical clear-all mutation = %s, want %s", got, want)
	}

	save := dynamicpb.NewMessage(messageDescriptor(t, files, "SaveProfileRequest"))
	assertExactFields(t, save.Descriptor(), map[protoreflect.Name]protoreflect.FieldNumber{
		"source_name":                     1,
		"profile_id":                      3,
		"content_descriptor":              4,
		"expected_profile_content_sha256": 5,
		"initial_routing_policy":          6,
		"routing_policy_reconcile":        7,
	})
	if err := (protojson.UnmarshalOptions{DiscardUnknown: false}).Unmarshal([]byte(`{
		"sourceName":"saved.yaml",
		"contentDescriptor":{
			"contentSizeBytes":"10",
			"contentSha256":"sha256:1111111111111111111111111111111111111111111111111111111111111111"
		}
	}`), save); err != nil {
		t.Fatalf("decode profile mutation: %v", err)
	}
	saveJSON, err := json.Marshal(canonicalTypedMutationMessage(save.ProtoReflect()))
	if err != nil {
		t.Fatalf("canonicalize profile mutation: %v", err)
	}
	if got, want := string(saveJSON), `{"content_descriptor":{"content_sha256":"sha256:1111111111111111111111111111111111111111111111111111111111111111","content_size_bytes":10},"source_name":"saved.yaml"}`; got != want {
		t.Fatalf("canonical save mutation = %s, want %s", got, want)
	}
}

func TestAllRulesCatalogStatusAndNativePublicationFieldContracts(t *testing.T) {
	_, files := loadSchema(t)
	assertEnumValues(t, enumDescriptor(t, files, "AdaptiveRoutingScope"), map[protoreflect.Name]protoreflect.EnumNumber{
		"ADAPTIVE_ROUTING_SCOPE_UNSPECIFIED":    0,
		"ADAPTIVE_ROUTING_SCOPE_FALLBACK_ONLY":  1,
		"ADAPTIVE_ROUTING_SCOPE_SELECTED_RULES": 2,
		"ADAPTIVE_ROUTING_SCOPE_ALL_RULES":      3,
	})
	scope := messageDescriptor(t, files, "AdaptiveRoutingPolicySummary").Fields().ByName("adaptive_scope")
	if scope == nil || scope.Number() != 3 || scope.Kind() != protoreflect.EnumKind || scope.Enum().FullName() != contractPackage+"AdaptiveRoutingScope" {
		t.Fatalf("adaptive policy must expose the Core-owned scope enum at field 3: %v", scope)
	}

	// Counts describe separate template, observed-target, overlay, temporary,
	// persistent and fixed-operation populations. An absent global default is
	// explicit, not a fabricated path.
	status := messageDescriptor(t, files, "AdaptiveRoutePlanStatus")
	for name, kind := range map[protoreflect.Name]protoreflect.Kind{
		"default_entry_absent":    protoreflect.BoolKind,
		"catalog_identity_sha256": protoreflect.StringKind,
		"template_count":          protoreflect.Uint32Kind,
		"target_plan_count":       protoreflect.Uint32Kind,
		"overlay_plan_count":      protoreflect.Uint32Kind,
		"temporary_plan_count":    protoreflect.Uint32Kind,
		"persistent_plan_count":   protoreflect.Uint32Kind,
		"fixed_operation_count":   protoreflect.Uint32Kind,
	} {
		field := status.Fields().ByName(name)
		if field == nil || field.Kind() != kind || field.Cardinality() != protoreflect.Optional || field.HasPresence() || field.ContainingOneof() != nil {
			t.Errorf("AdaptiveRoutePlanStatus.%s must remain a singular implicit-presence %s: %v", name, kind, field)
		}
	}
	if field := status.Fields().ByName("installed"); field == nil || field.Kind() != protoreflect.BoolKind || !field.HasPresence() {
		t.Fatal("observed installed=false must remain distinct from an unspecified installation state")
	}
	for _, name := range []protoreflect.Name{"primary", "secondary"} {
		field := status.Fields().ByName(name)
		if field == nil || !field.HasPresence() || messageName(field) != contractPackage+"PathRef" {
			t.Errorf("catalog-only status must be able to omit global %s", name)
		}
	}

	event := messageDescriptor(t, files, "RuntimeTargetEvent")
	assertExactFields(t, event, map[protoreflect.Name]protoreflect.FieldNumber{
		"schema_version": 1, "attempt_id": 2, "stage": 3,
		"host": 4, "host_source": 5, "host_confidence": 6,
		"dns_valid_until_unix_ms": 7, "original_ip": 8,
		"destination_is_fake_ip": 9, "destination_ip": 10,
		"destination_port": 11, "transport": 12, "inbound_type": 13,
		"resolution_kind": 14, "resolution_mode": 15,
		"rule_fingerprint": 16, "original_adapter": 17,
		"plan_identity": 18, "plan_generation": 19,
		"target_scope_identity": 20, "target_scope_epoch": 21, "target_epoch": 22,
		"candidate_adapter": 23, "actual_adapter": 24, "adapter_chain": 25,
		"started_unix_ns": 26, "observed_unix_ns": 27, "ended_unix_ns": 28, "elapsed_ns": 29,
		"dial_outcome": 30, "failure_kind": 31, "context_state": 32,
		"disposition": 33, "cancellation_reason": 34,
		"connection_close_requested": 35, "close_failure_kind": 36,
		"identity_omitted": 37, "owner_epoch": 38,
		"catalog_identity_sha256": 39, "template_identity_sha256": 40,
		"rule_space": 41, "rule_index": 42, "rule_index_known": 43,
		"native_epoch": 44, "rule_revision": 45, "proxy_revision": 46,
		"route_selection_kind": 47, "temporary_record_id": 48,
		"temporary_record_revision": 49, "temporary_execution_identity_sha256": 50,
		"temporary_routes_epoch":               51,
		"persistent_record_id":                 52,
		"persistent_record_revision":           53,
		"persistent_execution_identity_sha256": 54,
		"persistent_routes_epoch":              55,
		"transfer_trial_identity_sha256":       56,
		"ordinary_observation":                 57,
		"rule_type":                            58,
		"rule_provider_name":                   59,
		"rule_provider_revision":               60,
	})
	// Rule zero is valid only with the separate known flag. Native epochs are
	// uint64 publication fences and must not become a lossy floating-point ID.
	for name, kind := range map[protoreflect.Name]protoreflect.Kind{
		"catalog_identity_sha256":        protoreflect.StringKind,
		"template_identity_sha256":       protoreflect.StringKind,
		"rule_space":                     protoreflect.StringKind,
		"rule_index":                     protoreflect.Uint32Kind,
		"rule_index_known":               protoreflect.BoolKind,
		"native_epoch":                   protoreflect.Uint64Kind,
		"rule_revision":                  protoreflect.StringKind,
		"proxy_revision":                 protoreflect.StringKind,
		"transfer_trial_identity_sha256": protoreflect.StringKind,
		"rule_type":                      protoreflect.StringKind,
		"rule_provider_name":             protoreflect.StringKind,
		"rule_provider_revision":         protoreflect.StringKind,
	} {
		field := event.Fields().ByName(name)
		if field == nil || field.Kind() != kind || field.Cardinality() != protoreflect.Optional || field.HasPresence() || field.ContainingOneof() != nil {
			t.Errorf("RuntimeTargetEvent.%s must remain a singular implicit-presence %s: %v", name, kind, field)
		}
	}
}

func TestTypedRuntimeModelsMatchCurrentPayloads(t *testing.T) {
	_, files := loadSchema(t)
	assertExactFields(t, messageDescriptor(t, files, "RuntimeConfigResponse"), map[protoreflect.Name]protoreflect.FieldNumber{
		"profile_id":                 1,
		"runtime_policy":             2,
		"available_paths":            3,
		"rule_overlays":              4,
		"decision_cache":             5,
		"observations":               6,
		"observation_total":          7,
		"metric_samples":             8,
		"metric_sample_total":        9,
		"change_history":             10,
		"state_version":              11,
		"change_history_total":       12,
		"routing_policy":             13,
		"adaptive_routing_policy":    14,
		"adaptive_routing_migration": 15,
		"configuration_revision":     16,
		"profile_content_sha256":     17,
		"selector_overrides":         18,
	})
	assertExactFields(t, messageDescriptor(t, files, "RuntimeChange"), map[protoreflect.Name]protoreflect.FieldNumber{
		"id":                      1,
		"profile_id":              2,
		"kind":                    3,
		"action":                  4,
		"target_id":               5,
		"match_kind":              6,
		"match_value":             7,
		"selected_path":           8,
		"summary":                 9,
		"rollback_action":         10,
		"previous_runtime_policy": 11,
		"previous_rule_overlay":   12,
		"previous_decision_cache": 13,
		"previous_metric_samples": 14,
		"created_unix_seconds":    15,
	})
	assertExactFields(t, messageDescriptor(t, files, "RuntimeMonitorStatus"), map[protoreflect.Name]protoreflect.FieldNumber{
		"event_count":                       1,
		"observation_reports":               2,
		"observations_reported":             3,
		"metric_reports":                    4,
		"metric_samples_reported":           5,
		"successful_metric_samples_skipped": 6,
		"skipped_event_count":               7,
		"probe_queued":                      8,
		"probe_run":                         9,
		"report_failures":                   11,
		"last_error":                        12,
		"pending_event_batches":             13,
		"dropped_event_batches":             14,
		"connection_state":                  16,
		"adaptive_route_plan":               17,
		"adaptive_route_plan_outcome":       18,
		"adaptive_route_plan_refresh_state": 19,
		"scoped_enhancement":                20,
		"route_authority_source":            21,
		"session_node_traffic":              22,
	})
	assertExactFields(t, messageDescriptor(t, files, "RuntimeNodeTraffic"), map[protoreflect.Name]protoreflect.FieldNumber{
		"upload_bytes":   1,
		"download_bytes": 2,
	})
	nodeTraffic := messageDescriptor(t, files, "RuntimeSessionNodeTraffic")
	assertExactFields(t, nodeTraffic, map[protoreflect.Name]protoreflect.FieldNumber{"nodes": 1})
	if nodes := nodeTraffic.Fields().ByName("nodes"); !nodes.IsMap() ||
		nodes.MapKey().Kind() != protoreflect.StringKind || nodes.MapValue().Message().Name() != "RuntimeNodeTraffic" {
		t.Fatal("session node traffic must map observed hop names to typed byte totals")
	}
	assertExactFields(t, messageDescriptor(t, files, "AdaptiveRoutingPolicySummary"), map[protoreflect.Name]protoreflect.FieldNumber{
		"schema_version":              1,
		"canonical_policy_sha256":     2,
		"adaptive_scope":              3,
		"enforcement_mode":            4,
		"optimization_enabled":        5,
		"allowed_path_count":          6,
		"direct_allowed":              7,
		"proxy_allowed":               8,
		"connection_fallback_enabled": 9,
		"max_parallel_attempts":       10,
	})
	assertExactFields(t, messageDescriptor(t, files, "AdaptiveRoutingMigrationPreview"), map[protoreflect.Name]protoreflect.FieldNumber{
		"state":                           1,
		"source_model_version":            2,
		"target_model_version":            3,
		"target_built_in":                 4,
		"current_canonical_policy_sha256": 5,
		"target_canonical_policy_sha256":  6,
		"behavior_equivalent":             7,
		"selected_proxy_path":             8,
	})
	assertExactFields(t, messageDescriptor(t, files, "AdaptiveRoutePlanStatus"), map[protoreflect.Name]protoreflect.FieldNumber{
		"installed":                1,
		"profile_id":               2,
		"profile_content_sha256":   3,
		"canonical_policy_sha256":  4,
		"network_context_id":       5,
		"generation":               6,
		"plan_count":               7,
		"dropped_plan_count":       8,
		"primary":                  9,
		"secondary":                10,
		"confidence_bps":           11,
		"valid_until_unix_ms":      12,
		"hedge_delay_ms":           13,
		"eligible_candidate_count": 14,
		"constraint_class":         15,
		"constraint_source":        16,
		"enforcement_mode":         17,
		"reason":                   18,
		"default_entry_absent":     19,
		"catalog_identity_sha256":  20,
		"template_count":           21,
		"target_plan_count":        22,
		"overlay_plan_count":       23,
		"temporary_plan_count":     24,
		"persistent_plan_count":    25,
		"fixed_operation_count":    26,
	})
	assertExactFields(t, messageDescriptor(t, files, "AdaptiveRoutePlanOutcome"), map[protoreflect.Name]protoreflect.FieldNumber{
		"generation":             1,
		"recommended_adapter":    2,
		"winner_adapter":         3,
		"failed_candidate_count": 4,
		"hedged":                 5,
		"observed_unix_ms":       6,
	})
	artifactApply := messageDescriptor(t, files, "TunnelArtifactApplySnapshot")
	assertExactFields(t, artifactApply, map[protoreflect.Name]protoreflect.FieldNumber{
		"state":                      1,
		"target_core_state_version":  2,
		"applied_core_state_version": 3,
		"desired_artifact":           4,
		"applied_artifact":           5,
		"failure":                    6,
		"recovery_required":          7,
	})
	for fieldName, wantType := range map[protoreflect.Name]protoreflect.FullName{
		"target_core_state_version":  contractPackage + "StateVersion",
		"applied_core_state_version": contractPackage + "StateVersion",
		"desired_artifact":           contractPackage + "TunnelArtifactIdentity",
		"applied_artifact":           contractPackage + "TunnelArtifactIdentity",
		"failure":                    contractPackage + "StructuredError",
	} {
		if field := artifactApply.Fields().ByName(fieldName); field == nil || !field.HasPresence() || messageName(field) != wantType {
			t.Errorf("TunnelArtifactApplySnapshot.%s must be a present %s", fieldName, wantType)
		}
	}
	if field := artifactApply.Fields().ByName("state"); field == nil || field.Kind() != protoreflect.EnumKind || field.Enum().FullName() != contractPackage+"TunnelArtifactApplyState" {
		t.Errorf("TunnelArtifactApplySnapshot.state type = %v", fieldKind(field))
	}
	if field := artifactApply.Fields().ByName("recovery_required"); field == nil || field.Kind() != protoreflect.BoolKind || !field.HasPresence() {
		t.Errorf("TunnelArtifactApplySnapshot.recovery_required must be an optional bool")
	}
}

func TestTunnelStatusAndHostDiagnosticsHaveSeparateTypedModels(t *testing.T) {
	_, files := loadSchema(t)

	for _, retired := range []protoreflect.Name{
		"DiagnosticsSnapshot",
		"DiagnosticEntry",
		"DiagnosticValue",
		"AndroidProcessExit",
		"TunnelSessionPhase",
		"RuntimeApplyState",
		"RuntimeApplyOutcome",
	} {
		if descriptor, err := files.FindDescriptorByName(protoreflect.FullName(contractPackage + string(retired))); err == nil {
			t.Errorf("retired descriptor %s still exists as %T", retired, descriptor)
		}
	}

	tunnelStatus := messageDescriptor(t, files, "TunnelStatusResponse")
	assertExactFields(t, tunnelStatus, map[protoreflect.Name]protoreflect.FieldNumber{
		"lifecycle": 1,
		"runtime":   2,
	})
	for fieldName, wantType := range map[protoreflect.Name]protoreflect.FullName{
		"lifecycle": contractPackage + "TunnelLifecycleSnapshot",
		"runtime":   contractPackage + "TunnelRuntimeSnapshot",
	} {
		field := tunnelStatus.Fields().ByName(fieldName)
		if field == nil || field.Kind() != protoreflect.MessageKind || messageName(field) != wantType {
			t.Errorf("TunnelStatusResponse.%s type = %v/%s, want message %s", fieldName, fieldKind(field), messageName(field), wantType)
		}
	}

	assertExactFields(t, messageDescriptor(t, files, "HostDiagnosticsRequest"), map[protoreflect.Name]protoreflect.FieldNumber{})
	hostDiagnosticsResponse := messageDescriptor(t, files, "HostDiagnosticsResponse")
	assertExactFields(t, hostDiagnosticsResponse, map[protoreflect.Name]protoreflect.FieldNumber{"diagnostics": 1})
	if field := hostDiagnosticsResponse.Fields().ByName("diagnostics"); field == nil || field.Kind() != protoreflect.MessageKind || messageName(field) != contractPackage+"HostDiagnosticsSnapshot" {
		t.Errorf("HostDiagnosticsResponse.diagnostics type = %v/%s, want HostDiagnosticsSnapshot", fieldKind(field), messageName(field))
	}

	hostDiagnostics := messageDescriptor(t, files, "HostDiagnosticsSnapshot")
	assertFields(t, hostDiagnostics, map[protoreflect.Name]protoreflect.FieldNumber{
		"app": 1,
		"ui":  2,
	})
	for _, fieldName := range []protoreflect.Name{"app", "ui"} {
		field := hostDiagnostics.Fields().ByName(fieldName)
		if field == nil || field.Kind() != protoreflect.MessageKind {
			t.Errorf("HostDiagnosticsSnapshot.%s must be a typed message section, got %v", fieldName, fieldKind(field))
		}
	}
	platform := oneofDescriptor(t, files, "HostDiagnosticsSnapshot", "platform")
	if got := platform.Fields().Len(); got != 1 {
		t.Fatalf("HostDiagnosticsSnapshot.platform field count = %d, want 1", got)
	}
	android := platform.Fields().ByName("android")
	if android == nil || android.Kind() != protoreflect.MessageKind || messageName(android) != contractPackage+"AndroidHostDiagnostics" {
		t.Errorf("HostDiagnosticsSnapshot.platform.android type = %v/%s, want AndroidHostDiagnostics", fieldKind(android), messageName(android))
	}
	if android != nil && android.ContainingOneof() != platform {
		t.Errorf("HostDiagnosticsSnapshot.android must belong to platform oneof")
	}

	dataPlane := messageDescriptor(t, files, "AndroidVpnDataPlaneDiagnostics")
	assertFields(t, dataPlane, map[protoreflect.Name]protoreflect.FieldNumber{
		"service_binding": 17,
	})
	if field := dataPlane.Fields().ByName("service_binding"); field == nil || field.Kind() != protoreflect.MessageKind || messageName(field) != contractPackage+"AndroidVpnServiceDiagnosticsBinding" {
		t.Errorf("AndroidVpnDataPlaneDiagnostics.service_binding type = %v/%s, want AndroidVpnServiceDiagnosticsBinding", fieldKind(field), messageName(field))
	}
	assertExactFields(t, messageDescriptor(t, files, "AndroidVpnServiceDiagnosticsBinding"), map[protoreflect.Name]protoreflect.FieldNumber{
		"service_present":       1,
		"service_generation":    2,
		"tunnel_session":        3,
		"resource_revision":     4,
		"resource_route_atomic": 5,
		"captured_unix_ms":      6,
	})
}

func TestHostLifecycleCommandsAreFullyTyped(t *testing.T) {
	_, files := loadSchema(t)
	assertEnumValues(t, enumDescriptor(t, files, "HostCommandPhase"), map[protoreflect.Name]protoreflect.EnumNumber{
		"HOST_COMMAND_PHASE_UNSPECIFIED":      0,
		"HOST_COMMAND_PHASE_PREPARING":        1,
		"HOST_COMMAND_PHASE_WAITING_EXTERNAL": 2,
		"HOST_COMMAND_PHASE_DISPATCHED":       3,
		"HOST_COMMAND_PHASE_SETTLED":          4,
	})
	assertEnumValues(t, enumDescriptor(t, files, "TunnelStopReason"), map[protoreflect.Name]protoreflect.EnumNumber{
		"TUNNEL_STOP_REASON_UNSPECIFIED":   0,
		"TUNNEL_STOP_REASON_USER":          1,
		"TUNNEL_STOP_REASON_START_TIMEOUT": 2,
		"TUNNEL_STOP_REASON_RECOVERY":      3,
	})
	assertExactFields(t, messageDescriptor(t, files, "TunnelSessionRef"), map[protoreflect.Name]protoreflect.FieldNumber{
		"opaque_id":  1,
		"generation": 2,
	})
	assertExactFields(t, messageDescriptor(t, files, "TunnelSessionCursor"), map[protoreflect.Name]protoreflect.FieldNumber{
		"ref":             1,
		"revision":        2,
		"updated_unix_ms": 3,
	})
	assertExactFields(t, messageDescriptor(t, files, "CorruptTunnelSnapshot"), map[protoreflect.Name]protoreflect.FieldNumber{
		"sha256":     1,
		"size_bytes": 2,
	})
	assertExactFields(t, messageDescriptor(t, files, "TunnelArtifactIdentity"), map[protoreflect.Name]protoreflect.FieldNumber{
		"config_sha256":         1,
		"source_state_version":  2,
		"smart_routing":         3,
		"routing_policy_sha256": 4,
	})
	assertExactFields(t, messageDescriptor(t, files, "HostCommandReceipt"), map[protoreflect.Name]protoreflect.FieldNumber{
		"ref":                1,
		"state":              2,
		"phase":              3,
		"replayed":           4,
		"tunnel_session":     5,
		"updated_unix_ms":    6,
		"terminal_unix_ms":   7,
		"terminal_error":     8,
		"host_state_version": 9,
	})
	assertExactFields(t, messageDescriptor(t, files, "HostStateVersion"), map[protoreflect.Name]protoreflect.FieldNumber{
		"lineage":    1,
		"generation": 2,
	})
	assertExactFields(t, messageDescriptor(t, files, "HostSnapshotRequest"), map[protoreflect.Name]protoreflect.FieldNumber{})
	hostSnapshot := messageDescriptor(t, files, "HostDurableSnapshot")
	assertExactFields(t, hostSnapshot, map[protoreflect.Name]protoreflect.FieldNumber{
		"host_state_version":          1,
		"preferences":                 2,
		"tunnel_lifecycle":            3,
		"nonterminal_public_commands": 4,
		"dedupe_floor_unix_ms":        5,
		"captured_unix_ms":            6,
	})
	for fieldName, expectedType := range map[protoreflect.Name]protoreflect.FullName{
		"host_state_version": contractPackage + "HostStateVersion",
		"preferences":        contractPackage + "UiPreferences",
		"tunnel_lifecycle":   contractPackage + "TunnelLifecycleSnapshot",
	} {
		field := hostSnapshot.Fields().ByName(fieldName)
		if field == nil || !field.HasPresence() || messageName(field) != expectedType {
			t.Errorf("HostDurableSnapshot.%s type/presence = %s/%t, want %s/true", fieldName, messageName(field), field != nil && field.HasPresence(), expectedType)
		}
	}
	commands := hostSnapshot.Fields().ByName("nonterminal_public_commands")
	if commands == nil || commands.Cardinality() != protoreflect.Repeated || messageName(commands) != contractPackage+"HostCommandReceipt" {
		t.Errorf("HostDurableSnapshot.nonterminal_public_commands type/cardinality = %s/%v", messageName(commands), fieldCardinality(commands))
	}
	hostSnapshotResponse := messageDescriptor(t, files, "HostSnapshotResponse")
	assertExactFields(t, hostSnapshotResponse, map[protoreflect.Name]protoreflect.FieldNumber{
		"durable": 1,
		"runtime": 2,
	})
	for fieldName, expectedType := range map[protoreflect.Name]protoreflect.FullName{
		"durable": contractPackage + "HostDurableSnapshot",
		"runtime": contractPackage + "TunnelRuntimeSnapshot",
	} {
		field := hostSnapshotResponse.Fields().ByName(fieldName)
		if field == nil || !field.HasPresence() || messageName(field) != expectedType {
			t.Errorf("HostSnapshotResponse.%s type/presence = %s/%t, want %s/true", fieldName, messageName(field), field != nil && field.HasPresence(), expectedType)
		}
	}
	for _, responseName := range []protoreflect.Name{
		"StartTunnelResponse",
		"StopTunnelResponse",
		"ApplyTunnelPreferencesResponse",
		"RecoverTunnelSessionResponse",
	} {
		field := messageDescriptor(t, files, responseName).Fields().ByName("command")
		if field == nil || !field.HasPresence() || messageName(field) != contractPackage+"HostCommandReceipt" {
			t.Errorf("%s.command type/presence = %v", responseName, messageName(field))
		}
	}
}

func TestEnvelopeAndStructuredErrorShape(t *testing.T) {
	_, files := loadSchema(t)
	requestEnvelope := messageDescriptor(t, files, "RequestEnvelope")
	assertFields(t, requestEnvelope, map[protoreflect.Name]protoreflect.FieldNumber{
		"protocol_version":      1,
		"schema_fingerprint":    2,
		"request_id":            3,
		"deadline_unix_ms":      4,
		"mutation_ref":          5,
		"trace_context":         6,
		"profile_content_lease": 7,
		"negotiate":             10,
		"execute":               11,
		"cancel":                12,
	})
	responseEnvelope := messageDescriptor(t, files, "ResponseEnvelope")
	assertFields(t, responseEnvelope, map[protoreflect.Name]protoreflect.FieldNumber{
		"protocol_version":   1,
		"schema_fingerprint": 2,
		"request_id":         3,
		"completed_unix_ms":  4,
		"trace_context":      5,
		"negotiate":          10,
		"execute":            11,
		"cancel":             12,
		"error":              13,
	})
	assertFields(t, messageDescriptor(t, files, "StructuredError"), map[protoreflect.Name]protoreflect.FieldNumber{
		"code":             1,
		"origin":           2,
		"message":          3,
		"retryable":        4,
		"field_violations": 5,
		"metadata":         6,
	})
	traceContext := messageDescriptor(t, files, "TraceContext")
	assertFields(t, traceContext, map[protoreflect.Name]protoreflect.FieldNumber{
		"traceparent": 1,
		"tracestate":  2,
	})
	_ = oneofDescriptor(t, files, "RequestEnvelope", "request")
	_ = oneofDescriptor(t, files, "ResponseEnvelope", "response")
	for _, envelope := range []protoreflect.MessageDescriptor{requestEnvelope, responseEnvelope} {
		for _, fieldName := range []protoreflect.Name{"protocol_version", "schema_fingerprint", "request_id"} {
			if field := envelope.Fields().ByName(fieldName); field == nil || !field.HasPresence() {
				t.Errorf("%s.%s must preserve scalar presence", envelope.Name(), fieldName)
			}
		}
	}
	if field := requestEnvelope.Fields().ByName("deadline_unix_ms"); field == nil || !field.HasPresence() {
		t.Error("RequestEnvelope.deadline_unix_ms must preserve scalar presence")
	}
	if field := requestEnvelope.Fields().ByName("mutation_ref"); field == nil || !field.HasPresence() || field.Message() == nil || field.Message().FullName() != contractPackage+"MutationRef" {
		t.Error("RequestEnvelope.mutation_ref must be a presence-aware MutationRef")
	}
	if field := requestEnvelope.Fields().ByName("profile_content_lease"); field == nil ||
		!field.HasPresence() || messageName(field) != contractPackage+"ProfileContentLease" {
		t.Error("RequestEnvelope.profile_content_lease must be a presence-aware ProfileContentLease")
	}
	if field := responseEnvelope.Fields().ByName("completed_unix_ms"); field == nil || !field.HasPresence() {
		t.Error("ResponseEnvelope.completed_unix_ms must preserve scalar presence")
	}
	for _, fieldName := range []protoreflect.Name{"traceparent", "tracestate"} {
		if field := traceContext.Fields().ByName(fieldName); field == nil || !field.HasPresence() {
			t.Errorf("TraceContext.%s must preserve scalar presence", fieldName)
		}
	}
	for _, envelope := range []protoreflect.MessageDescriptor{requestEnvelope, responseEnvelope} {
		field := envelope.Fields().ByName("trace_context")
		if field == nil || field.Message() == nil || field.Message().FullName() != contractPackage+"TraceContext" {
			t.Errorf("%s.trace_context type = %v, want %sTraceContext", envelope.Name(), messageName(field), contractPackage)
		}
	}
}

func TestCanonicalFixturesDecodeStrictly(t *testing.T) {
	_, files := loadSchema(t)
	fingerprint := strings.TrimSpace(string(readFile(t, schemaRoot+"/schema.fingerprint")))
	fixtures, err := filepath.Glob(schemaRoot + "/testdata/*/*.json")
	if err != nil {
		t.Fatalf("glob canonical fixtures: %v", err)
	}
	if len(fixtures) != canonicalFixtureCount {
		t.Fatalf("canonical fixture count = %d, want %d", len(fixtures), canonicalFixtureCount)
	}
	for _, path := range fixtures {
		path := path
		t.Run(filepath.Base(filepath.Dir(path))+"/"+filepath.Base(path), func(t *testing.T) {
			t.Parallel()
			messageType := "RequestEnvelope"
			oneofName := protoreflect.Name("request")
			if strings.HasSuffix(path, ".response.json") {
				messageType = "ResponseEnvelope"
				oneofName = "response"
			} else if !strings.HasSuffix(path, ".request.json") {
				t.Fatalf("fixture has no envelope suffix: %s", path)
			}
			descriptor := messageDescriptor(t, files, protoreflect.Name(messageType))
			message := dynamicpb.NewMessage(descriptor)
			if err := (protojson.UnmarshalOptions{DiscardUnknown: false}).Unmarshal(readFile(t, path), message); err != nil {
				t.Fatalf("strict ProtoJSON decode: %v", err)
			}
			reflection := message.ProtoReflect()
			if got := reflection.Get(descriptor.Fields().ByName("protocol_version")).Uint(); got != protocolVersion {
				t.Fatalf("protocol_version = %d, want %d", got, protocolVersion)
			}
			if got := reflection.Get(descriptor.Fields().ByName("schema_fingerprint")).String(); got != fingerprint {
				t.Fatalf("schema_fingerprint = %q, want %q", got, fingerprint)
			}
			if got := reflection.Get(descriptor.Fields().ByName("request_id")).String(); strings.TrimSpace(got) == "" {
				t.Fatal("request_id is empty")
			}
			timestampField := descriptor.Fields().ByName("deadline_unix_ms")
			if messageType == "ResponseEnvelope" {
				timestampField = descriptor.Fields().ByName("completed_unix_ms")
			}
			if timestampField == nil {
				t.Fatal("envelope timestamp field is missing from the descriptor")
			}
			if !reflection.Has(timestampField) {
				t.Fatalf("%s is absent", timestampField.Name())
			}
			selected := reflection.WhichOneof(descriptor.Oneofs().ByName(oneofName))
			if selected == nil {
				t.Fatalf("%s oneof is empty", oneofName)
			}
			if selected.Name() == "execute" {
				execute := reflection.Get(selected).Message()
				operation := execute.WhichOneof(execute.Descriptor().Oneofs().Get(0))
				if operation == nil {
					t.Fatal("execute operation oneof is empty")
				}
				if messageType == "RequestEnvelope" {
					validateFixtureMutationRef(t, reflection, descriptor, execute, operation)
				}
			}
			if selected.Name() == "error" {
				errorMessage := reflection.Get(selected).Message()
				if errorMessage.Get(errorMessage.Descriptor().Fields().ByName("code")).Enum() == 0 {
					t.Fatal("structured error code is unspecified")
				}
				if errorMessage.Get(errorMessage.Descriptor().Fields().ByName("origin")).Enum() == 0 {
					t.Fatal("structured error origin is unspecified")
				}
			}
		})
	}
}

type canonicalFixtureEnvelope struct {
	path     string
	message  protoreflect.Message
	selected protoreflect.FieldDescriptor
}

func TestCanonicalFixturePairsPreserveSemantics(t *testing.T) {
	_, files := loadSchema(t)
	fixtures, err := filepath.Glob(schemaRoot + "/testdata/*/*.json")
	if err != nil {
		t.Fatalf("glob canonical fixtures: %v", err)
	}
	requests := make(map[string]canonicalFixtureEnvelope)
	responses := make(map[string]canonicalFixtureEnvelope)
	for _, path := range fixtures {
		request := strings.HasSuffix(path, ".request.json")
		response := strings.HasSuffix(path, ".response.json")
		if !request && !response {
			t.Fatalf("fixture has no envelope suffix: %s", path)
		}
		fixture := decodeCanonicalFixtureEnvelope(t, files, path, request)
		requestIDField := fixture.message.Descriptor().Fields().ByName("request_id")
		requestID := fixture.message.Get(requestIDField).String()
		target := responses
		kind := "response"
		if request {
			target = requests
			kind = "request"
		}
		if previous, exists := target[requestID]; exists {
			t.Fatalf("duplicate %s fixture for %q: %s and %s", kind, requestID, previous.path, path)
		}
		target[requestID] = fixture
	}

	for requestID, request := range requests {
		response, paired := responses[requestID]
		if !paired {
			if operation := canonicalFixtureExecuteOperation(request); operation == "initialize_core" ||
				operation == "flush_core" || operation == "close_core" || operation == "redact_text" {
				t.Fatalf("%s fixture %q omitted its correlated response", operation, requestID)
			}
			continue
		}
		t.Run(requestID, func(t *testing.T) {
			validateCanonicalFixturePair(t, request, response)
		})
	}
}

func canonicalFixtureExecuteOperation(fixture canonicalFixtureEnvelope) protoreflect.Name {
	if fixture.selected.Name() != "execute" {
		return ""
	}
	execute := fixture.message.Get(fixture.selected).Message()
	operation := execute.WhichOneof(execute.Descriptor().Oneofs().ByName("operation"))
	if operation == nil {
		return ""
	}
	return operation.Name()
}

func decodeCanonicalFixtureEnvelope(
	t *testing.T,
	files *protoregistry.Files,
	path string,
	request bool,
) canonicalFixtureEnvelope {
	t.Helper()
	messageName := protoreflect.Name("ResponseEnvelope")
	oneofName := protoreflect.Name("response")
	if request {
		messageName = "RequestEnvelope"
		oneofName = "request"
	}
	descriptor := messageDescriptor(t, files, messageName)
	message := dynamicpb.NewMessage(descriptor)
	if err := (protojson.UnmarshalOptions{DiscardUnknown: false}).Unmarshal(readFile(t, path), message); err != nil {
		t.Fatalf("strict ProtoJSON decode %s: %v", path, err)
	}
	selected := message.ProtoReflect().WhichOneof(descriptor.Oneofs().ByName(oneofName))
	if selected == nil {
		t.Fatalf("%s has no %s oneof selection", path, oneofName)
	}
	return canonicalFixtureEnvelope{
		path:     path,
		message:  message.ProtoReflect(),
		selected: selected,
	}
}

func validateCanonicalFixturePair(
	t *testing.T,
	request canonicalFixtureEnvelope,
	response canonicalFixtureEnvelope,
) {
	t.Helper()
	if response.selected.Name() == "error" {
		return
	}
	if request.selected.Name() != response.selected.Name() {
		t.Fatalf(
			"paired fixture envelope changed from %s to %s",
			request.selected.Name(),
			response.selected.Name(),
		)
	}
	if request.selected.Name() != "execute" {
		return
	}
	requestExecute := request.message.Get(request.selected).Message()
	responseExecute := response.message.Get(response.selected).Message()
	requestOperation := requestExecute.WhichOneof(requestExecute.Descriptor().Oneofs().ByName("operation"))
	responseOperation := responseExecute.WhichOneof(responseExecute.Descriptor().Oneofs().ByName("result"))
	if requestOperation == nil || responseOperation == nil {
		t.Fatal("paired execute fixture omitted its operation")
	}
	if requestOperation.Number() != responseOperation.Number() || requestOperation.Name() != responseOperation.Name() {
		t.Fatalf(
			"paired execute operation changed from %s/%d to %s/%d",
			requestOperation.Name(),
			requestOperation.Number(),
			responseOperation.Name(),
			responseOperation.Number(),
		)
	}

	validateCanonicalProfileContentAttachment(t, request, requestExecute, requestOperation)
	if _, mutation := fixtureMutationOperations[requestOperation.Name()]; mutation {
		validateCanonicalMutationExecutePair(t, request, responseExecute.Get(responseOperation).Message(), requestOperation)
		return
	}
	if _, command := fixtureHostCommandOperations[requestOperation.Name()]; command {
		validateCanonicalHostCommandPair(t, request, responseExecute.Get(responseOperation).Message(), requestOperation)
		return
	}
	switch requestOperation.Name() {
	case "initialize_core", "flush_core", "close_core":
		validateCanonicalCoreLifecyclePair(
			t,
			requestExecute.Get(requestOperation).Message(),
			responseExecute.Get(responseOperation).Message(),
			requestOperation.Name(),
		)
	case "redact_text":
		validateCanonicalRedactTextPair(
			t,
			requestExecute.Get(requestOperation).Message(),
			responseExecute.Get(responseOperation).Message(),
		)
	case "report_metric_samples", "report_runtime_observations":
		validateCanonicalRuntimeEvidencePair(
			t,
			requestExecute.Get(requestOperation).Message(),
			responseExecute.Get(responseOperation).Message(),
			requestOperation.Name(),
		)
	case "plan_runtime_paths":
		validateCanonicalRuntimePathPlanPair(
			t,
			requestExecute.Get(requestOperation).Message(),
			responseExecute.Get(responseOperation).Message(),
		)
	case "get_profile_content":
		validateCanonicalGetProfileContentPair(
			t,
			requestExecute.Get(requestOperation).Message(),
			responseExecute.Get(responseOperation).Message(),
		)
	case "put_profile_content":
		validateCanonicalPutProfileContentPair(
			t,
			requestExecute.Get(requestOperation).Message(),
			responseExecute.Get(responseOperation).Message(),
		)
	case "pick_profile_file":
		validateCanonicalPickedProfileFilePair(
			t,
			responseExecute.Get(responseOperation).Message(),
		)
	case "query_mutation":
		validateCanonicalQueryMutationPair(
			t,
			requestExecute.Get(requestOperation).Message(),
			responseExecute.Get(responseOperation).Message(),
		)
	case "list_mutations":
		validateCanonicalListMutationsPair(
			t,
			requestExecute.Get(requestOperation).Message(),
			responseExecute.Get(responseOperation).Message(),
		)
	}
}

func validateCanonicalProfileContentAttachment(
	t *testing.T,
	request canonicalFixtureEnvelope,
	execute protoreflect.Message,
	operation protoreflect.FieldDescriptor,
) {
	t.Helper()
	leaseField := request.message.Descriptor().Fields().ByName("profile_content_lease")
	if leaseField == nil {
		t.Fatal("RequestEnvelope.profile_content_lease descriptor is missing")
	}
	if operation.Name() != "import_profile" &&
		operation.Name() != "save_profile" &&
		operation.Name() != "preview_profile_artifact" {
		if request.message.Has(leaseField) {
			t.Fatalf("%s fixture unexpectedly carries RequestEnvelope.profile_content_lease", operation.Name())
		}
		return
	}
	if !request.message.Has(leaseField) {
		t.Fatalf("%s fixture omitted RequestEnvelope.profile_content_lease", operation.Name())
	}
	lease := request.message.Get(leaseField).Message()
	leaseDescriptor := validateCanonicalProfileContentLease(t, lease, false)
	operationRequest := execute.Get(operation).Message()
	descriptorField := operationRequest.Descriptor().Fields().ByName("content_descriptor")
	if descriptorField == nil || !operationRequest.Has(descriptorField) {
		t.Fatalf("%s fixture omitted content_descriptor", operation.Name())
	}
	if !proto.Equal(leaseDescriptor.Interface(), operationRequest.Get(descriptorField).Message().Interface()) {
		t.Fatalf("%s fixture lease descriptor does not match its business descriptor", operation.Name())
	}
}

func validateCanonicalPutProfileContentPair(
	t *testing.T,
	request protoreflect.Message,
	response protoreflect.Message,
) {
	t.Helper()
	action := request.WhichOneof(request.Descriptor().Oneofs().ByName("action"))
	if action == nil {
		t.Fatal("put_profile_content fixture omitted its action")
	}
	actionRequest := request.Get(action).Message()
	leaseField := actionRequest.Descriptor().Fields().ByName("lease")
	if leaseField == nil || !actionRequest.Has(leaseField) {
		t.Fatalf("put_profile_content %s fixture omitted its lease", action.Name())
	}
	requestLease := actionRequest.Get(leaseField).Message()
	descriptor := validateCanonicalProfileContentLease(t, requestLease, true)

	responseLeaseField := response.Descriptor().Fields().ByName("lease")
	if responseLeaseField == nil || !response.Has(responseLeaseField) {
		t.Fatal("put_profile_content response omitted its lease")
	}
	responseLease := response.Get(responseLeaseField).Message()
	validateCanonicalProfileContentLease(t, responseLease, true)
	if !proto.Equal(requestLease.Interface(), responseLease.Interface()) {
		t.Fatal("put_profile_content response changed its lease")
	}

	stateField := response.Descriptor().Fields().ByName("state")
	bytesField := response.Descriptor().Fields().ByName("bytes_received")
	replayedField := response.Descriptor().Fields().ByName("replayed")
	if stateField == nil || bytesField == nil || replayedField == nil ||
		!response.Has(stateField) || !response.Has(bytesField) || !response.Has(replayedField) {
		t.Fatal("put_profile_content response omitted state, bytes_received, or replayed presence")
	}
	contentSize := descriptor.Get(descriptor.Descriptor().Fields().ByName("content_size_bytes")).Uint()
	switch action.Name() {
	case "begin":
		if state := response.Get(stateField).Enum(); state != 1 {
			t.Fatalf("put_profile_content begin state = %d, want uploading", state)
		}
		if received := response.Get(bytesField).Uint(); received != 0 {
			t.Fatalf("put_profile_content begin bytes_received = %d, want 0", received)
		}
	case "finalize":
		if state := response.Get(stateField).Enum(); state != 2 {
			t.Fatalf("put_profile_content finalize state = %d, want complete", state)
		}
		if received := response.Get(bytesField).Uint(); received != contentSize {
			t.Fatalf("put_profile_content finalize bytes_received = %d, want %d", received, contentSize)
		}
	default:
		t.Fatalf("canonical put_profile_content fixture action = %s, want begin or finalize", action.Name())
	}
}

func validateCanonicalPickedProfileFilePair(t *testing.T, response protoreflect.Message) {
	t.Helper()
	outcome := response.WhichOneof(response.Descriptor().Oneofs().ByName("outcome"))
	if outcome == nil || outcome.Name() != "completed" {
		return
	}
	completed := response.Get(outcome).Message()
	leaseField := completed.Descriptor().Fields().ByName("content_lease")
	if leaseField == nil || !completed.Has(leaseField) {
		t.Fatal("completed pick_profile_file fixture omitted content_lease")
	}
	validateCanonicalProfileContentLease(t, completed.Get(leaseField).Message(), false)
	for _, rawField := range []protoreflect.Name{"content", "content_size_bytes", "content_sha256"} {
		if completed.Descriptor().Fields().ByName(rawField) != nil {
			t.Fatalf("PickedProfileFile restored forbidden raw field %s", rawField)
		}
	}
}

func validateCanonicalProfileContentLease(
	t *testing.T,
	lease protoreflect.Message,
	requireOneMiB bool,
) protoreflect.Message {
	t.Helper()
	leaseDescriptor := lease.Descriptor()
	tokenField := leaseDescriptor.Fields().ByName("opaque_token")
	descriptorField := leaseDescriptor.Fields().ByName("descriptor")
	createdField := leaseDescriptor.Fields().ByName("created_unix_ms")
	expiresField := leaseDescriptor.Fields().ByName("expires_unix_ms")
	if tokenField == nil || descriptorField == nil || createdField == nil || expiresField == nil ||
		!lease.Has(tokenField) || !lease.Has(descriptorField) ||
		!lease.Has(createdField) || !lease.Has(expiresField) {
		t.Fatal("profile content lease omitted token, descriptor, or lifetime presence")
	}
	if token := lease.Get(tokenField).String(); token == "" || token != strings.TrimSpace(token) {
		t.Fatalf("profile content lease token is invalid: %q", token)
	}
	created := lease.Get(createdField).Int()
	expires := lease.Get(expiresField).Int()
	if created <= 0 || expires <= created {
		t.Fatalf("profile content lease lifetime = %d..%d", created, expires)
	}
	descriptor := lease.Get(descriptorField).Message()
	sizeField := descriptor.Descriptor().Fields().ByName("content_size_bytes")
	hashField := descriptor.Descriptor().Fields().ByName("content_sha256")
	if sizeField == nil || hashField == nil || !descriptor.Has(sizeField) || !descriptor.Has(hashField) {
		t.Fatal("profile content descriptor omitted size or hash presence")
	}
	size := descriptor.Get(sizeField).Uint()
	hash := descriptor.Get(hashField).String()
	if size == 0 || size > 1<<20 {
		t.Fatalf("profile content descriptor size = %d, want 1..1 MiB", size)
	}
	if requireOneMiB && size != 1<<20 {
		t.Fatalf("canonical OP125 descriptor size = %d, want exactly 1 MiB", size)
	}
	if matched, _ := regexp.MatchString(`^sha256:[0-9a-f]{64}$`, hash); !matched {
		t.Fatalf("profile content descriptor hash is not canonical: %q", hash)
	}
	return descriptor
}

func validateCanonicalGetProfileContentPair(
	t *testing.T,
	request protoreflect.Message,
	response protoreflect.Message,
) {
	t.Helper()
	requestProfile := request.Get(request.Descriptor().Fields().ByName("profile_id")).String()
	expectedHash := request.Get(request.Descriptor().Fields().ByName("expected_content_sha256")).String()
	responseProfile := response.Get(response.Descriptor().Fields().ByName("profile_id")).String()
	responseHash := response.Get(response.Descriptor().Fields().ByName("content_sha256")).String()
	content := response.Get(response.Descriptor().Fields().ByName("content")).String()
	contentSize := response.Get(response.Descriptor().Fields().ByName("content_size_bytes")).Uint()
	if requestProfile == "" || requestProfile != strings.TrimSpace(requestProfile) ||
		requestProfile != responseProfile {
		t.Fatalf("profile content fixture changed profile identity %q -> %q", requestProfile, responseProfile)
	}
	if matched, _ := regexp.MatchString(`^sha256:[0-9a-f]{64}$`, expectedHash); !matched ||
		responseHash != expectedHash {
		t.Fatalf("profile content fixture hash fence = %q/%q", expectedHash, responseHash)
	}
	raw := []byte(content)
	if contentSize != uint64(len(raw)) || contentSize > 1<<20 {
		t.Fatalf("profile content fixture size = %d, want exact UTF-8 size %d", contentSize, len(raw))
	}
	sum := sha256.Sum256(raw)
	if got := "sha256:" + hex.EncodeToString(sum[:]); got != expectedHash {
		t.Fatalf("profile content fixture SHA-256 = %q, want %q", got, expectedHash)
	}
	stateField := response.Descriptor().Fields().ByName("state_version")
	if stateField == nil || !response.Has(stateField) {
		t.Fatal("profile content fixture has no StateVersion")
	}
	validateCanonicalStateVersion(t, response.Get(stateField).Message())
}

func validateCanonicalCoreLifecyclePair(
	t *testing.T,
	request protoreflect.Message,
	response protoreflect.Message,
	operation protoreflect.Name,
) {
	t.Helper()
	expected := map[protoreflect.Name]protoreflect.EnumNumber{
		"initialize_core": 1,
		"flush_core":      2,
		"close_core":      3,
	}[operation]
	if operation == "initialize_core" {
		dataDir := request.Get(request.Descriptor().Fields().ByName("data_dir")).String()
		if strings.TrimSpace(dataDir) == "" || dataDir != strings.TrimSpace(dataDir) || strings.ContainsRune(dataDir, '\x00') {
			t.Fatalf("initialize_core data_dir is invalid: %q", dataDir)
		}
	} else if request.Descriptor().Fields().Len() != 0 {
		t.Fatalf("%s request unexpectedly carries fields", operation)
	}
	state := response.Get(response.Descriptor().Fields().ByName("state")).Enum()
	if state != expected {
		t.Fatalf("%s response state = %d, want %d", operation, state, expected)
	}
}

func validateCanonicalRedactTextPair(
	t *testing.T,
	request protoreflect.Message,
	response protoreflect.Message,
) {
	t.Helper()
	input := request.Get(request.Descriptor().Fields().ByName("text")).String()
	redacted := response.Get(response.Descriptor().Fields().ByName("text")).String()
	if strings.TrimSpace(input) == "" || strings.TrimSpace(redacted) == "" || input == redacted || strings.Contains(redacted, input) {
		t.Fatalf("redact_text fixture did not remove its original input")
	}
	secret := strings.TrimPrefix(input, "password=")
	if secret != input && secret != "" && strings.Contains(redacted, secret) {
		t.Fatal("redact_text response leaked the original password")
	}
}

func validateCanonicalRuntimeEvidencePair(
	t *testing.T,
	request protoreflect.Message,
	response protoreflect.Message,
	operation protoreflect.Name,
) {
	t.Helper()
	profileID := request.Get(request.Descriptor().Fields().ByName("profile_id")).String()
	batchID := request.Get(request.Descriptor().Fields().ByName("evidence_batch_id")).String()
	if strings.TrimSpace(profileID) == "" || strings.TrimSpace(batchID) == "" {
		t.Fatalf("%s request omitted profile or evidence batch identity", operation)
	}
	itemsName := protoreflect.Name("samples")
	if operation == "report_runtime_observations" {
		itemsName = "observations"
	}
	items := request.Get(request.Descriptor().Fields().ByName(itemsName)).List()
	if items.Len() == 0 {
		t.Fatalf("%s request has no evidence items", operation)
	}
	itemIDs := make(map[string]struct{}, items.Len())
	for index := 0; index < items.Len(); index++ {
		item := items.Get(index).Message()
		itemID := item.Get(item.Descriptor().Fields().ByName("id")).String()
		itemProfileID := item.Get(item.Descriptor().Fields().ByName("profile_id")).String()
		if strings.TrimSpace(itemID) == "" || itemProfileID != profileID {
			t.Fatalf("%s item %d has invalid ID/profile", operation, index)
		}
		if _, duplicate := itemIDs[itemID]; duplicate {
			t.Fatalf("%s request repeats item ID %q", operation, itemID)
		}
		itemIDs[itemID] = struct{}{}
	}
	responseBatchID := response.Get(response.Descriptor().Fields().ByName("evidence_batch_id")).String()
	if responseBatchID != batchID {
		t.Fatalf("%s response batch ID = %q, want %q", operation, responseBatchID, batchID)
	}
	var count uint64
	for _, name := range []protoreflect.Name{"accepted_count", "ignored_count", "duplicate_count"} {
		count += response.Get(response.Descriptor().Fields().ByName(name)).Uint()
	}
	if count != uint64(items.Len()) {
		t.Fatalf("%s response count sum = %d, want %d", operation, count, items.Len())
	}
	if operation == "report_runtime_observations" {
		if err := canonicalObservationProjectionError(request, response); err != nil {
			t.Fatal(err)
		}
		receiptOnly := request.Descriptor().Fields().ByName("receipt_only")
		if request.Get(receiptOnly).Bool() {
			receipt := response.Get(response.Descriptor().Fields().ByName("receipt")).Message()
			validateCanonicalStateVersion(t, receipt.Get(receipt.Descriptor().Fields().ByName("committed_state_version")).Message())
			return
		}
	}
	runtimeConfigField := response.Descriptor().Fields().ByName("runtime_config")
	if runtimeConfigField == nil || !response.Has(runtimeConfigField) {
		t.Fatalf("%s response omitted runtime_config", operation)
	}
	runtimeConfig := response.Get(runtimeConfigField).Message()
	if got := runtimeConfig.Get(runtimeConfig.Descriptor().Fields().ByName("profile_id")).String(); got != profileID {
		t.Fatalf("%s runtime config profile = %q, want %q", operation, got, profileID)
	}
	stateField := runtimeConfig.Descriptor().Fields().ByName("state_version")
	if stateField == nil || !runtimeConfig.Has(stateField) {
		t.Fatalf("%s runtime config omitted state_version", operation)
	}
	runtimeState := runtimeConfig.Get(stateField).Message()
	validateCanonicalStateVersion(t, runtimeState)
	if operation == "report_metric_samples" {
		committedField := response.Descriptor().Fields().ByName("committed_state_version")
		if committedField == nil || !response.Has(committedField) ||
			!proto.Equal(response.Get(committedField).Message().Interface(), runtimeState.Interface()) {
			t.Fatal("report_metric_samples committed state does not match runtime config")
		}
	}
}

// The opt-in projection is a receipt, never a partially populated RuntimeConfig.
// Omitted and explicitly false requests retain the complete legacy response.
func TestObservationReportProjectionModesRejectMalformedPairs(t *testing.T) {
	_, files := loadSchema(t)
	newPair := func(mode *bool) (protoreflect.Message, protoreflect.Message) {
		request := dynamicpb.NewMessage(messageDescriptor(t, files, "ReportRuntimeObservationsRequest"))
		response := dynamicpb.NewMessage(messageDescriptor(t, files, "ReportRuntimeObservationsResponse"))
		request.Set(request.Descriptor().Fields().ByName("profile_id"), protoreflect.ValueOfString("profile-home"))
		if mode != nil {
			request.Set(request.Descriptor().Fields().ByName("receipt_only"), protoreflect.ValueOfBool(*mode))
		}
		provenance := request.Mutable(request.Descriptor().Fields().ByName("provenance")).Message()
		artifact := provenance.Mutable(provenance.Descriptor().Fields().ByName("tunnel_artifact")).Message()
		source := artifact.Mutable(artifact.Descriptor().Fields().ByName("source_state_version")).Message()
		source.Set(source.Descriptor().Fields().ByName("lineage"), protoreflect.ValueOfString("s1:11111111111111111111111111111111"))
		source.Set(source.Descriptor().Fields().ByName("generation"), protoreflect.ValueOfUint64(8))
		response.Set(response.Descriptor().Fields().ByName("provenance"), protoreflect.ValueOfMessage(proto.Clone(provenance.Interface()).ProtoReflect()))
		if mode != nil && *mode {
			receipt := response.Mutable(response.Descriptor().Fields().ByName("receipt")).Message()
			receipt.Set(receipt.Descriptor().Fields().ByName("profile_id"), protoreflect.ValueOfString("profile-home"))
			version := receipt.Mutable(receipt.Descriptor().Fields().ByName("committed_state_version")).Message()
			version.Set(version.Descriptor().Fields().ByName("lineage"), source.Get(source.Descriptor().Fields().ByName("lineage")))
			version.Set(version.Descriptor().Fields().ByName("generation"), protoreflect.ValueOfUint64(9))
		} else {
			response.Mutable(response.Descriptor().Fields().ByName("runtime_config"))
		}
		return request, response
	}
	yes, no := true, false
	for _, mode := range []*bool{nil, &no, &yes} {
		request, response := newPair(mode)
		field := request.Descriptor().Fields().ByName("receipt_only")
		wire, err := proto.Marshal(request.Interface())
		if err != nil {
			t.Fatal(err)
		}
		decoded := dynamicpb.NewMessage(request.Descriptor())
		if err := proto.Unmarshal(wire, decoded); err != nil {
			t.Fatal(err)
		}
		if decoded.Has(field) != (mode != nil) || decoded.Get(field).Bool() != (mode != nil && *mode) {
			t.Fatal("receipt_only omitted/explicit false/true presence changed in binary round trip")
		}
		if err := canonicalObservationProjectionError(request, response); err != nil {
			t.Fatal(err)
		}
	}
	for _, name := range []string{"missing", "both", "wrong-profile", "missing-version", "wrong-lineage", "old-generation", "wrong-provenance"} {
		t.Run(name, func(t *testing.T) {
			request, response := newPair(&yes)
			receiptField := response.Descriptor().Fields().ByName("receipt")
			receipt := response.Get(receiptField).Message()
			versionField := receipt.Descriptor().Fields().ByName("committed_state_version")
			switch name {
			case "missing":
				response.Clear(receiptField)
			case "both":
				response.Mutable(response.Descriptor().Fields().ByName("runtime_config"))
			case "wrong-profile":
				receipt.Set(receipt.Descriptor().Fields().ByName("profile_id"), protoreflect.ValueOfString("another-profile"))
			case "missing-version":
				receipt.Clear(versionField)
			case "wrong-lineage":
				version := receipt.Get(versionField).Message()
				version.Set(version.Descriptor().Fields().ByName("lineage"), protoreflect.ValueOfString("s1:22222222222222222222222222222222"))
			case "old-generation":
				version := receipt.Get(versionField).Message()
				version.Set(version.Descriptor().Fields().ByName("generation"), protoreflect.ValueOfUint64(7))
			case "wrong-provenance":
				response.Clear(response.Descriptor().Fields().ByName("provenance"))
			}
			if err := canonicalObservationProjectionError(request, response); err == nil {
				t.Fatal("malformed receipt projection accepted")
			}
		})
	}
	for _, mode := range []*bool{nil, &no} {
		request, response := newPair(mode)
		response.Mutable(response.Descriptor().Fields().ByName("receipt"))
		if err := canonicalObservationProjectionError(request, response); err == nil {
			t.Fatal("legacy request accepted an unexpected receipt")
		}
	}
}

func canonicalObservationProjectionError(request, response protoreflect.Message) error {
	receiptOnly := request.Get(request.Descriptor().Fields().ByName("receipt_only")).Bool()
	receiptField := response.Descriptor().Fields().ByName("receipt")
	configField := response.Descriptor().Fields().ByName("runtime_config")
	if !receiptOnly {
		if response.Has(receiptField) || !response.Has(configField) {
			return fmt.Errorf("legacy observation response must contain only runtime_config")
		}
		return nil
	}
	if !response.Has(receiptField) || response.Has(configField) {
		return fmt.Errorf("receipt-only observation response must contain only receipt")
	}
	receipt := response.Get(receiptField).Message()
	if receipt.Get(receipt.Descriptor().Fields().ByName("profile_id")).String() != request.Get(request.Descriptor().Fields().ByName("profile_id")).String() {
		return fmt.Errorf("observation receipt profile differs")
	}
	versionField := receipt.Descriptor().Fields().ByName("committed_state_version")
	if !receipt.Has(versionField) {
		return fmt.Errorf("observation receipt omitted committed_state_version")
	}
	provenance := request.Get(request.Descriptor().Fields().ByName("provenance")).Message()
	echo := response.Get(response.Descriptor().Fields().ByName("provenance")).Message()
	if !proto.Equal(provenance.Interface(), echo.Interface()) {
		return fmt.Errorf("observation receipt provenance differs")
	}
	artifact := provenance.Get(provenance.Descriptor().Fields().ByName("tunnel_artifact")).Message()
	source := artifact.Get(artifact.Descriptor().Fields().ByName("source_state_version")).Message()
	version := receipt.Get(versionField).Message()
	if version.Get(version.Descriptor().Fields().ByName("lineage")).String() != source.Get(source.Descriptor().Fields().ByName("lineage")).String() ||
		version.Get(version.Descriptor().Fields().ByName("generation")).Uint() < source.Get(source.Descriptor().Fields().ByName("generation")).Uint() {
		return fmt.Errorf("observation receipt committed version does not cover artifact source")
	}
	return nil
}

func validateCanonicalRuntimePathPlanPair(
	t *testing.T,
	request protoreflect.Message,
	response protoreflect.Message,
) {
	t.Helper()
	contextField := request.Descriptor().Fields().ByName("context")
	if contextField == nil || !request.Has(contextField) {
		t.Fatal("plan_runtime_paths fixture omitted its context")
	}
	context := request.Get(contextField).Message()
	profileID := context.Get(context.Descriptor().Fields().ByName("profile_id")).String()
	stateField := context.Descriptor().Fields().ByName("expected_state_version")
	if strings.TrimSpace(profileID) == "" || !context.Has(stateField) {
		t.Fatal("plan_runtime_paths context is incomplete")
	}
	state := context.Get(stateField).Message()
	validateCanonicalStateVersion(t, state)
	responseProfileField := response.Descriptor().Fields().ByName("profile_id")
	responseStateField := response.Descriptor().Fields().ByName("source_state_version")
	if !response.Has(responseProfileField) || response.Get(responseProfileField).String() != profileID ||
		!response.Has(responseStateField) || !proto.Equal(response.Get(responseStateField).Message().Interface(), state.Interface()) {
		t.Fatal("plan_runtime_paths response did not echo context identity/version")
	}
	paths := response.Get(response.Descriptor().Fields().ByName("paths")).List()
	if paths.Len() == 0 || paths.Len() > 8 {
		t.Fatal("plan_runtime_paths response path count is outside 1-8")
	}
	primaryField := response.Descriptor().Fields().ByName("primary")
	if primaryField == nil || !response.Has(primaryField) ||
		!proto.Equal(response.Get(primaryField).Message().Interface(), paths.Get(0).Message().Interface()) {
		t.Fatal("plan_runtime_paths primary is not paths[0]")
	}
	secondaryField := response.Descriptor().Fields().ByName("secondary")
	hedge := response.Get(response.Descriptor().Fields().ByName("hedge_delay_ms")).Uint()
	if response.Has(secondaryField) {
		if paths.Len() < 2 || !proto.Equal(response.Get(secondaryField).Message().Interface(), paths.Get(1).Message().Interface()) || hedge == 0 || hedge > 2000 {
			t.Fatal("plan_runtime_paths secondary/hedge is inconsistent")
		}
	} else if hedge != 0 {
		t.Fatal("plan_runtime_paths hedge exists without secondary")
	}
	source := response.Get(response.Descriptor().Fields().ByName("source")).Enum()
	if source < 1 || source > 4 {
		t.Fatal("plan_runtime_paths source is unspecified")
	}
	confidence := response.Get(response.Descriptor().Fields().ByName("confidence_bps")).Uint()
	eligible := response.Get(response.Descriptor().Fields().ByName("eligible_candidate_count")).Uint()
	if confidence > 10_000 || eligible < uint64(paths.Len()) || eligible > 256 {
		t.Fatal("plan_runtime_paths confidence or eligible count is invalid")
	}
	for _, name := range []protoreflect.Name{"valid_until_unix_ms", "route_plan_generation", "graph_generation"} {
		field := response.Descriptor().Fields().ByName(name)
		if (field.Kind() == protoreflect.Int64Kind && response.Get(field).Int() <= 0) ||
			(field.Kind() == protoreflect.Uint64Kind && response.Get(field).Uint() == 0) {
			t.Fatalf("plan_runtime_paths %s is not positive", name)
		}
	}
	for _, name := range []protoreflect.Name{"graph_sha256", "policy_sha256"} {
		value := response.Get(response.Descriptor().Fields().ByName(name)).String()
		if matched, _ := regexp.MatchString(`^sha256:[0-9a-f]{64}$`, value); !matched {
			t.Fatalf("plan_runtime_paths %s is not canonical", name)
		}
	}
	if response.Get(response.Descriptor().Fields().ByName("reason_code")).Enum() == 0 ||
		strings.TrimSpace(response.Get(response.Descriptor().Fields().ByName("network_context_id")).String()) == "" {
		t.Fatal("plan_runtime_paths reason or context identity is missing")
	}
}

func reflectiveMessageListContains(values protoreflect.List, expected protoreflect.Message) bool {
	for index := 0; index < values.Len(); index++ {
		if proto.Equal(values.Get(index).Message().Interface(), expected.Interface()) {
			return true
		}
	}
	return false
}

func validateCanonicalMutationExecutePair(
	t *testing.T,
	request canonicalFixtureEnvelope,
	response protoreflect.Message,
	operation protoreflect.FieldDescriptor,
) {
	t.Helper()
	requestRefField := request.message.Descriptor().Fields().ByName("mutation_ref")
	if requestRefField == nil || !request.message.Has(requestRefField) {
		t.Fatalf("mutation fixture %s omitted RequestEnvelope.mutation_ref", operation.Name())
	}
	requestRef := request.message.Get(requestRefField).Message()
	receiptField := response.Descriptor().Fields().ByName("mutation")
	if receiptField == nil || !response.Has(receiptField) {
		t.Fatalf("mutation fixture %s response omitted its receipt", operation.Name())
	}
	state := validateCanonicalMutationReceipt(t, response.Get(receiptField).Message(), requestRef)
	if state != 3 {
		t.Fatalf("successful mutation fixture %s state = %d, want committed", operation.Name(), state)
	}
	if operation.Name() == "adopt_legacy_routing_policy_authority" {
		witnessField := response.Descriptor().Fields().ByName("adoption_witness_sha256")
		if witnessField == nil || !response.Has(witnessField) {
			t.Fatal("routing-policy adoption fixture omitted its witness")
		}
		witness := response.Get(witnessField).String()
		if matched, _ := regexp.MatchString(`^sha256:[0-9a-f]{64}$`, witness); !matched {
			t.Fatalf("routing-policy adoption witness is not canonical: %q", witness)
		}
		return
	}
	if operation.Name() == "confirm_enhancement_grant" || operation.Name() == "revoke_enhancement_grant" {
		validateCanonicalEnhancementGrantMutationResult(t, request, response, operation)
		return
	}
	profileResponse := response
	if operation.Name() == "clear_runtime_enhancement_target_cache" || operation.Name() == "restore_runtime_enhancement_target_cache" {
		resultField := response.Descriptor().Fields().ByName("result")
		if resultField == nil || !response.Has(resultField) {
			t.Fatal("scoped cache mutation omitted its compact result")
		}
		profileResponse = response.Get(resultField).Message()
		count := profileResponse.Descriptor().Fields().ByName("affected_targets")
		if profileResponse.Get(count).Uint() > 256 {
			t.Fatal("scoped cache mutation exceeds the retained target limit")
		}
		if operation.Name() == "restore_runtime_enhancement_target_cache" {
			snapshot := profileResponse.Descriptor().Fields().ByName("snapshot_id")
			requestBody := request.message.Get(request.selected).Message().Get(operation).Message()
			if profileResponse.Get(snapshot).String() != requestBody.Get(requestBody.Descriptor().Fields().ByName("snapshot_id")).String() {
				t.Fatal("scoped cache restore changed the recorded snapshot reference")
			}
		}
	}
	profileIDField := profileResponse.Descriptor().Fields().ByName("profile_id")
	if profileIDField == nil {
		t.Fatalf("mutation fixture %s response omitted profile_id from its schema", operation.Name())
	}
	profileID := profileResponse.Get(profileIDField).String()
	if strings.TrimSpace(profileID) == "" {
		t.Fatalf("successful mutation fixture %s omitted profile_id", operation.Name())
	}
	if operation.Name() != "save_profile" {
		requestExecute := request.message.Get(request.selected).Message()
		requestBody := requestExecute.Get(operation).Message()
		requestProfileIDField := requestBody.Descriptor().Fields().ByName("profile_id")
		if requestProfileIDField == nil {
			t.Fatalf("mutation fixture %s request omitted profile_id from its schema", operation.Name())
		}
		if requestedProfileID := requestBody.Get(requestProfileIDField).String(); profileID != requestedProfileID {
			t.Fatalf(
				"successful mutation fixture %s profile_id = %q, want request profile_id %q",
				operation.Name(),
				profileID,
				requestedProfileID,
			)
		}
	}
}

func validateCanonicalHostCommandPair(
	t *testing.T,
	request canonicalFixtureEnvelope,
	response protoreflect.Message,
	operation protoreflect.FieldDescriptor,
) {
	t.Helper()
	requestRefField := request.message.Descriptor().Fields().ByName("mutation_ref")
	if requestRefField == nil || !request.message.Has(requestRefField) {
		t.Fatalf("host command fixture %s omitted RequestEnvelope.mutation_ref", operation.Name())
	}
	requestRef := request.message.Get(requestRefField).Message()
	commandField := response.Descriptor().Fields().ByName("command")
	if commandField == nil || !response.Has(commandField) {
		t.Fatalf("host command fixture %s response omitted its receipt", operation.Name())
	}
	receipt := response.Get(commandField).Message()
	refField := receipt.Descriptor().Fields().ByName("ref")
	if refField == nil || !receipt.Has(refField) || !proto.Equal(receipt.Get(refField).Message().Interface(), requestRef.Interface()) {
		t.Fatalf("host command fixture %s receipt ref does not match request", operation.Name())
	}
}

func validateCanonicalQueryMutationPair(
	t *testing.T,
	request protoreflect.Message,
	response protoreflect.Message,
) {
	t.Helper()
	requestRefField := request.Descriptor().Fields().ByName("ref")
	if requestRefField == nil || !request.Has(requestRefField) {
		t.Fatal("query_mutation fixture omitted request ref")
	}
	requestRef := request.Get(requestRefField).Message()
	receiptField := response.Descriptor().Fields().ByName("receipt")
	if receiptField == nil || !response.Has(receiptField) {
		t.Fatal("query_mutation fixture omitted response receipt")
	}
	state := validateCanonicalMutationReceipt(t, response.Get(receiptField).Message(), requestRef)
	terminalErrorField := response.Descriptor().Fields().ByName("terminal_error")
	if terminalErrorField == nil {
		t.Fatal("query_mutation response schema omitted terminal_error")
	}
	hasTerminalError := response.Has(terminalErrorField)
	if state == 4 {
		if !hasTerminalError {
			t.Fatal("rejected query_mutation fixture omitted terminal_error")
		}
		terminalError := response.Get(terminalErrorField).Message()
		for _, fieldName := range []protoreflect.Name{"code", "origin"} {
			field := terminalError.Descriptor().Fields().ByName(fieldName)
			if field == nil || terminalError.Get(field).Enum() == 0 {
				t.Fatalf("rejected query_mutation terminal_error omitted %s", fieldName)
			}
		}
	} else if hasTerminalError {
		t.Fatalf("non-rejected query_mutation state %d unexpectedly included terminal_error", state)
	}
}

func validateCanonicalListMutationsPair(
	t *testing.T,
	request protoreflect.Message,
	response protoreflect.Message,
) {
	t.Helper()
	stateField := request.Descriptor().Fields().ByName("states")
	states := request.Get(stateField).List()
	filter := make(map[protoreflect.EnumNumber]struct{}, states.Len())
	for index := 0; index < states.Len(); index++ {
		state := states.Get(index).Enum()
		if state < 1 || state > 7 {
			t.Fatalf("list_mutations request contains unsupported state %d", state)
		}
		if _, duplicate := filter[state]; duplicate {
			t.Fatalf("list_mutations request contains duplicate state %d", state)
		}
		filter[state] = struct{}{}
	}
	pageSizeField := request.Descriptor().Fields().ByName("page_size")
	if pageSize := request.Get(pageSizeField).Uint(); pageSize > 256 {
		t.Fatalf("list_mutations page_size = %d, want at most 256", pageSize)
	}
	for _, fieldName := range []protoreflect.Name{
		"dedupe_floor_unix_ms",
		"snapshot_unix_ms",
	} {
		field := response.Descriptor().Fields().ByName(fieldName)
		value := response.Get(field)
		positive := false
		switch field.Kind() {
		case protoreflect.Uint64Kind:
			positive = value.Uint() > 0
		case protoreflect.Int64Kind:
			positive = value.Int() > 0
		default:
			t.Fatalf("list_mutations response %s has unsupported kind %s", fieldName, field.Kind())
		}
		if !positive {
			t.Fatalf("list_mutations response %s must be positive", fieldName)
		}
	}
	snapshotVersionField := response.Descriptor().Fields().ByName("snapshot_version")
	if snapshotVersionField == nil || !response.Has(snapshotVersionField) {
		t.Fatal("list_mutations response omitted snapshot_version")
	}
	validateCanonicalStateVersion(t, response.Get(snapshotVersionField).Message())
	mutationsField := response.Descriptor().Fields().ByName("mutations")
	mutations := response.Get(mutationsField).List()
	logicalIDs := make(map[string]struct{}, mutations.Len())
	for index := 0; index < mutations.Len(); index++ {
		receipt := mutations.Get(index).Message()
		state := validateCanonicalMutationReceipt(t, receipt, nil)
		if state == 8 || state == 0 {
			t.Fatalf("list_mutations response contains unlistable state %d", state)
		}
		if len(filter) != 0 {
			if _, allowed := filter[state]; !allowed {
				t.Fatalf("list_mutations response state %d is outside the request filter", state)
			}
		}
		refField := receipt.Descriptor().Fields().ByName("ref")
		ref := receipt.Get(refField).Message()
		logicalIDField := ref.Descriptor().Fields().ByName("logical_id")
		logicalID := ref.Get(logicalIDField).String()
		if _, duplicate := logicalIDs[logicalID]; duplicate {
			t.Fatalf("list_mutations response repeated logical ID %q", logicalID)
		}
		logicalIDs[logicalID] = struct{}{}
	}
}

func validateCanonicalMutationReceipt(
	t *testing.T,
	receipt protoreflect.Message,
	expectedRef protoreflect.Message,
) protoreflect.EnumNumber {
	t.Helper()
	refField := receipt.Descriptor().Fields().ByName("ref")
	if refField == nil || !receipt.Has(refField) {
		t.Fatal("mutation receipt omitted ref")
	}
	ref := receipt.Get(refField).Message()
	validateFixtureMutationRefShape(t, ref, 0)
	if expectedRef != nil && !proto.Equal(ref.Interface(), expectedRef.Interface()) {
		t.Fatal("mutation receipt ref does not match request ref")
	}
	stateField := receipt.Descriptor().Fields().ByName("state")
	state := receipt.Get(stateField).Enum()
	if state < 1 || state > 8 {
		t.Fatalf("mutation receipt has unsupported state %d", state)
	}
	versionField := receipt.Descriptor().Fields().ByName("state_version")
	terminalField := receipt.Descriptor().Fields().ByName("terminal_unix_ms")
	terminalUnixMS := receipt.Get(terminalField).Int()
	terminal := state == 3 || state == 4 || state == 6 || state == 7
	if terminal && (versionField == nil || !receipt.Has(versionField) || terminalUnixMS <= 0) {
		t.Fatalf("terminal mutation state %d has incomplete terminal metadata", state)
	}
	if versionField != nil && receipt.Has(versionField) {
		validateCanonicalStateVersion(t, receipt.Get(versionField).Message())
	}
	if !terminal && terminalUnixMS != 0 {
		t.Fatalf("non-terminal mutation state %d has terminal time %d", state, terminalUnixMS)
	}
	expiresField := ref.Descriptor().Fields().ByName("expires_unix_ms")
	if terminalUnixMS > ref.Get(expiresField).Int() {
		t.Fatalf("mutation terminal time %d exceeds expiry", terminalUnixMS)
	}
	return state
}

func validateCanonicalStateVersion(t *testing.T, version protoreflect.Message) {
	t.Helper()
	lineageField := version.Descriptor().Fields().ByName("lineage")
	generationField := version.Descriptor().Fields().ByName("generation")
	lineage := version.Get(lineageField).String()
	if matched, _ := regexp.MatchString(`^s1:[0-9a-f]{32}$`, lineage); !matched {
		t.Fatalf("state version lineage is not canonical: %q", lineage)
	}
	if generation := version.Get(generationField).Uint(); generation == 0 {
		t.Fatal("state version generation must be positive")
	}
}

func validateFixtureMutationRef(
	t *testing.T,
	envelope protoreflect.Message,
	envelopeDescriptor protoreflect.MessageDescriptor,
	execute protoreflect.Message,
	operation protoreflect.FieldDescriptor,
) {
	t.Helper()
	refField := envelopeDescriptor.Fields().ByName("mutation_ref")
	if refField == nil {
		t.Fatal("RequestEnvelope.mutation_ref descriptor is missing")
	}
	_, mutation := fixtureMutationOperations[operation.Name()]
	if !mutation {
		_, mutation = fixtureHostCommandOperations[operation.Name()]
	}
	if !mutation {
		if envelope.Has(refField) {
			t.Fatalf("non-mutation fixture %s unexpectedly has mutation_ref", operation.Name())
		}
		if operation.Name() == "query_mutation" || operation.Name() == "query_host_command" {
			query := execute.Get(operation).Message()
			queryRefField := query.Descriptor().Fields().ByName("ref")
			if queryRefField == nil || !query.Has(queryRefField) {
				t.Fatal("query_mutation fixture omitted its durable ref")
			}
			validateFixtureMutationRefShape(t, query.Get(queryRefField).Message(), 0)
		}
		return
	}
	if !envelope.Has(refField) {
		t.Fatalf("mutation fixture %s omitted RequestEnvelope.mutation_ref", operation.Name())
	}
	ref := envelope.Get(refField).Message()
	validateFixtureMutationRefShape(t, ref, protoreflect.EnumNumber(operation.Number()))

	wire, err := canonicalFixtureMutationPayload(execute, operation)
	if err != nil {
		t.Fatalf("canonicalize execute request for mutation fingerprint: %v", err)
	}
	digest := sha256.Sum256(wire)
	want := "sha256:" + hex.EncodeToString(digest[:])
	refDescriptor := ref.Descriptor()
	got := ref.Get(refDescriptor.Fields().ByName("payload_fingerprint")).String()
	if got != want {
		t.Fatalf("mutation_ref payload fingerprint = %q, want %q", got, want)
	}
}

func validateFixtureMutationRefShape(
	t *testing.T,
	ref protoreflect.Message,
	expectedOperation protoreflect.EnumNumber,
) {
	t.Helper()
	refDescriptor := ref.Descriptor()
	logicalID := ref.Get(refDescriptor.Fields().ByName("logical_id")).String()
	created := ref.Get(refDescriptor.Fields().ByName("created_unix_ms")).Int()
	expires := ref.Get(refDescriptor.Fields().ByName("expires_unix_ms")).Int()
	parts := strings.Split(logicalID, ":")
	if len(parts) != 4 || parts[0] != "m1" || parts[1] != strconv.FormatInt(created, 10) ||
		parts[2] != strconv.FormatInt(expires, 10) || expires <= created ||
		expires-created > int64(30*24*time.Hour/time.Millisecond) {
		t.Fatalf("mutation_ref logical ID does not canonically bind timestamps: %q", logicalID)
	}
	nonce, err := hex.DecodeString(parts[3])
	if err != nil || len(nonce) != 16 || bytes.Equal(nonce, make([]byte, 16)) {
		t.Fatalf("mutation_ref logical ID has invalid nonce: %q", logicalID)
	}
	refOperation := ref.Get(refDescriptor.Fields().ByName("operation")).Enum()
	if _, ok := fixtureMutationOperationNumbers[refOperation]; !ok {
		t.Fatalf("mutation_ref operation = %d is not a supported mutation", refOperation)
	}
	if expectedOperation != 0 && refOperation != expectedOperation {
		t.Fatalf("mutation_ref operation = %d, want %d", refOperation, expectedOperation)
	}
	fingerprint := ref.Get(refDescriptor.Fields().ByName("payload_fingerprint")).String()
	if !strings.HasPrefix(fingerprint, "sha256:") || len(fingerprint) != len("sha256:")+sha256.Size*2 {
		t.Fatalf("mutation_ref payload fingerprint is not canonical: %q", fingerprint)
	}
	if _, err := hex.DecodeString(strings.TrimPrefix(fingerprint, "sha256:")); err != nil || strings.ToLower(fingerprint) != fingerprint {
		t.Fatalf("mutation_ref payload fingerprint is not canonical: %q", fingerprint)
	}
}

func canonicalFixtureMutationPayload(
	execute protoreflect.Message,
	operation protoreflect.FieldDescriptor,
) ([]byte, error) {
	request := execute.Get(operation).Message()
	_, supportedMutation := fixtureMutationOperations[operation.Name()]
	_, supportedCommand := fixtureHostCommandOperations[operation.Name()]
	if !supportedMutation && !supportedCommand {
		return nil, fmt.Errorf("unsupported fixture mutation operation %s", operation.Name())
	}
	return json.Marshal(canonicalTypedMutationMessage(request))
}

// canonicalTypedMutationMessage defines the cross-language fingerprint input
// for every typed mutation. It uses protobuf field names, enum symbols,
// presence-aware values and recursively sorted JSON object keys (encoding/json
// sorts string map keys). The envelope and MutationRef are intentionally out of
// scope so transport retries preserve the same payload identity.
func canonicalTypedMutationMessage(message protoreflect.Message) map[string]any {
	result := make(map[string]any)
	fields := message.Descriptor().Fields()
	for index := 0; index < fields.Len(); index++ {
		field := fields.Get(index)
		if field.IsList() {
			list := message.Get(field).List()
			if list.Len() == 0 {
				continue
			}
			values := make([]any, list.Len())
			for item := 0; item < list.Len(); item++ {
				values[item] = canonicalTypedMutationValue(field, list.Get(item))
			}
			result[string(field.Name())] = values
			continue
		}
		if !message.Has(field) {
			continue
		}
		result[string(field.Name())] = canonicalTypedMutationValue(field, message.Get(field))
	}
	return result
}

func canonicalTypedMutationValue(
	field protoreflect.FieldDescriptor,
	value protoreflect.Value,
) any {
	switch field.Kind() {
	case protoreflect.BoolKind:
		return value.Bool()
	case protoreflect.EnumKind:
		enumValue := field.Enum().Values().ByNumber(value.Enum())
		if enumValue == nil {
			return value.Enum()
		}
		return string(enumValue.Name())
	case protoreflect.Int32Kind,
		protoreflect.Sint32Kind,
		protoreflect.Sfixed32Kind,
		protoreflect.Int64Kind,
		protoreflect.Sint64Kind,
		protoreflect.Sfixed64Kind:
		return value.Int()
	case protoreflect.Uint32Kind,
		protoreflect.Fixed32Kind,
		protoreflect.Uint64Kind,
		protoreflect.Fixed64Kind:
		return value.Uint()
	case protoreflect.FloatKind,
		protoreflect.DoubleKind:
		return value.Float()
	case protoreflect.StringKind:
		return value.String()
	case protoreflect.BytesKind:
		return value.Bytes()
	case protoreflect.MessageKind,
		protoreflect.GroupKind:
		return canonicalTypedMutationMessage(value.Message())
	default:
		return nil
	}
}

func FuzzDescriptorSetDecodeNeverPanics(f *testing.F) {
	f.Add(readFile(f, schemaRoot+"/schema.pb"))
	f.Add([]byte("not a descriptor"))
	f.Fuzz(func(t *testing.T, value []byte) {
		if len(value) > 1<<20 {
			t.Skip()
		}
		var descriptorSet descriptorpb.FileDescriptorSet
		if err := proto.Unmarshal(value, &descriptorSet); err != nil {
			return
		}
		_, _ = protodesc.NewFiles(&descriptorSet)
	})
}

type fatalTesting interface {
	Helper()
	Fatalf(string, ...any)
}

func readFile(t fatalTesting, path string) []byte {
	t.Helper()
	value, err := os.ReadFile(path)
	if err != nil {
		t.Fatalf("read %s: %v", path, err)
	}
	return value
}

func loadSchema(t *testing.T) (*descriptorpb.FileDescriptorSet, *protoregistry.Files) {
	t.Helper()
	var descriptorSet descriptorpb.FileDescriptorSet
	if err := proto.Unmarshal(readFile(t, schemaRoot+"/schema.pb"), &descriptorSet); err != nil {
		t.Fatalf("decode descriptor set: %v", err)
	}
	files, err := protodesc.NewFiles(&descriptorSet)
	if err != nil {
		t.Fatalf("index descriptor set: %v", err)
	}
	return &descriptorSet, files
}

func messageDescriptor(t *testing.T, files *protoregistry.Files, name protoreflect.Name) protoreflect.MessageDescriptor {
	t.Helper()
	descriptor, err := files.FindDescriptorByName(protoreflect.FullName(contractPackage + string(name)))
	if err != nil {
		t.Fatalf("find message %s: %v", name, err)
	}
	message, ok := descriptor.(protoreflect.MessageDescriptor)
	if !ok {
		t.Fatalf("%s is %T, want a message descriptor", name, descriptor)
	}
	return message
}

func enumDescriptor(t *testing.T, files *protoregistry.Files, name protoreflect.Name) protoreflect.EnumDescriptor {
	t.Helper()
	descriptor, err := files.FindDescriptorByName(protoreflect.FullName(contractPackage + string(name)))
	if err != nil {
		t.Fatalf("find enum %s: %v", name, err)
	}
	enum, ok := descriptor.(protoreflect.EnumDescriptor)
	if !ok {
		t.Fatalf("%s is %T, want an enum descriptor", name, descriptor)
	}
	return enum
}

func oneofDescriptor(t *testing.T, files *protoregistry.Files, messageName, oneofName protoreflect.Name) protoreflect.OneofDescriptor {
	t.Helper()
	message := messageDescriptor(t, files, messageName)
	oneof := message.Oneofs().ByName(oneofName)
	if oneof == nil {
		t.Fatalf("%s.%s oneof is missing", messageName, oneofName)
	}
	return oneof
}

func assertFields(t *testing.T, message protoreflect.MessageDescriptor, expected map[protoreflect.Name]protoreflect.FieldNumber) {
	t.Helper()
	for name, number := range expected {
		field := message.Fields().ByName(name)
		if field == nil || field.Number() != number {
			t.Errorf("%s.%s = %v, want field number %d", message.Name(), name, field, number)
		}
	}
}

func assertExactFields(t *testing.T, message protoreflect.MessageDescriptor, expected map[protoreflect.Name]protoreflect.FieldNumber) {
	t.Helper()
	if got := message.Fields().Len(); got != len(expected) {
		t.Errorf("%s field count = %d, want %d", message.Name(), got, len(expected))
	}
	assertFields(t, message, expected)
}

func assertReservedProfileContentField(
	t *testing.T,
	message protoreflect.MessageDescriptor,
	number protoreflect.FieldNumber,
	name protoreflect.Name,
) {
	t.Helper()
	reservedNumber := false
	for index := 0; index < message.ReservedRanges().Len(); index++ {
		fieldRange := message.ReservedRanges().Get(index)
		if fieldRange[0] <= number && number < fieldRange[1] {
			reservedNumber = true
			break
		}
	}
	if !reservedNumber {
		t.Errorf("%s field %d must remain reserved", message.FullName(), number)
	}
	reservedName := false
	for index := 0; index < message.ReservedNames().Len(); index++ {
		if message.ReservedNames().Get(index) == name {
			reservedName = true
			break
		}
	}
	if !reservedName {
		t.Errorf("%s name %q must remain reserved", message.FullName(), name)
	}
}

func assertEnumValues(t *testing.T, enum protoreflect.EnumDescriptor, expected map[protoreflect.Name]protoreflect.EnumNumber) {
	t.Helper()
	if got := enum.Values().Len(); got != len(expected) {
		t.Errorf("%s value count = %d, want %d", enum.Name(), got, len(expected))
	}
	for name, number := range expected {
		value := enum.Values().ByName(name)
		if value == nil || value.Number() != number {
			t.Errorf("%s.%s = %v, want %d", enum.Name(), name, value, number)
		}
	}
}

func messageName(field protoreflect.FieldDescriptor) protoreflect.FullName {
	if field == nil || field.Message() == nil {
		return ""
	}
	return field.Message().FullName()
}

func fieldKind(field protoreflect.FieldDescriptor) any {
	if field == nil {
		return nil
	}
	return field.Kind()
}

func fieldNumber(field protoreflect.FieldDescriptor) any {
	if field == nil {
		return nil
	}
	return field.Number()
}

func fieldCardinality(field protoreflect.FieldDescriptor) any {
	if field == nil {
		return nil
	}
	return field.Cardinality()
}

func TestCanonicalSourceEncodingIsUnambiguous(t *testing.T) {
	left := bytes.Join([][]byte{[]byte("a.proto"), []byte("syntax")}, []byte{0})
	right := bytes.Join([][]byte{[]byte("a.protos"), []byte("yntax")}, []byte{0})
	if bytes.Equal(left, right) {
		t.Fatal("source manifest framing is ambiguous")
	}
}
