//
//  Generated code. Do not modify.
//  source: netpilot/v1/read_models.proto
//
// @dart = 3.3

// ignore_for_file: annotate_overrides, camel_case_types, comment_references
// ignore_for_file: constant_identifier_names, library_prefixes
// ignore_for_file: non_constant_identifier_names, prefer_final_fields
// ignore_for_file: unnecessary_import, unnecessary_this, unused_import

import 'dart:convert' as $convert;
import 'dart:core' as $core;
import 'dart:typed_data' as $typed_data;

@$core.Deprecated('Use runtimeStrategyDescriptor instead')
const RuntimeStrategy$json = {
  '1': 'RuntimeStrategy',
  '2': [
    {'1': 'RUNTIME_STRATEGY_UNSPECIFIED', '2': 0},
    {'1': 'RUNTIME_STRATEGY_BALANCED', '2': 1},
    {'1': 'RUNTIME_STRATEGY_MANUAL_ORDER', '2': 2},
    {'1': 'RUNTIME_STRATEGY_LATENCY_FIRST', '2': 3},
    {'1': 'RUNTIME_STRATEGY_BANDWIDTH_FIRST', '2': 4},
    {'1': 'RUNTIME_STRATEGY_STICKY', '2': 5},
  ],
};

/// Descriptor for `RuntimeStrategy`. Decode as a `google.protobuf.EnumDescriptorProto`.
final $typed_data.Uint8List runtimeStrategyDescriptor = $convert.base64Decode(
    'Cg9SdW50aW1lU3RyYXRlZ3kSIAocUlVOVElNRV9TVFJBVEVHWV9VTlNQRUNJRklFRBAAEh0KGV'
    'JVTlRJTUVfU1RSQVRFR1lfQkFMQU5DRUQQARIhCh1SVU5USU1FX1NUUkFURUdZX01BTlVBTF9P'
    'UkRFUhACEiIKHlJVTlRJTUVfU1RSQVRFR1lfTEFURU5DWV9GSVJTVBADEiQKIFJVTlRJTUVfU1'
    'RSQVRFR1lfQkFORFdJRFRIX0ZJUlNUEAQSGwoXUlVOVElNRV9TVFJBVEVHWV9TVElDS1kQBQ==');

@$core.Deprecated('Use runtimeLogLevelDescriptor instead')
const RuntimeLogLevel$json = {
  '1': 'RuntimeLogLevel',
  '2': [
    {'1': 'RUNTIME_LOG_LEVEL_UNSPECIFIED', '2': 0},
    {'1': 'RUNTIME_LOG_LEVEL_ERROR', '2': 1},
    {'1': 'RUNTIME_LOG_LEVEL_INFO', '2': 2},
    {'1': 'RUNTIME_LOG_LEVEL_DEBUG', '2': 3},
  ],
};

/// Descriptor for `RuntimeLogLevel`. Decode as a `google.protobuf.EnumDescriptorProto`.
final $typed_data.Uint8List runtimeLogLevelDescriptor = $convert.base64Decode(
    'Cg9SdW50aW1lTG9nTGV2ZWwSIQodUlVOVElNRV9MT0dfTEVWRUxfVU5TUEVDSUZJRUQQABIbCh'
    'dSVU5USU1FX0xPR19MRVZFTF9FUlJPUhABEhoKFlJVTlRJTUVfTE9HX0xFVkVMX0lORk8QAhIb'
    'ChdSVU5USU1FX0xPR19MRVZFTF9ERUJVRxAD');

@$core.Deprecated('Use pathTypeDescriptor instead')
const PathType$json = {
  '1': 'PathType',
  '2': [
    {'1': 'PATH_TYPE_UNSPECIFIED', '2': 0},
    {'1': 'PATH_TYPE_DIRECT', '2': 1},
    {'1': 'PATH_TYPE_PROXY_GROUP', '2': 2},
    {'1': 'PATH_TYPE_NODE', '2': 3},
  ],
};

/// Descriptor for `PathType`. Decode as a `google.protobuf.EnumDescriptorProto`.
final $typed_data.Uint8List pathTypeDescriptor = $convert.base64Decode(
    'CghQYXRoVHlwZRIZChVQQVRIX1RZUEVfVU5TUEVDSUZJRUQQABIUChBQQVRIX1RZUEVfRElSRU'
    'NUEAESGQoVUEFUSF9UWVBFX1BST1hZX0dST1VQEAISEgoOUEFUSF9UWVBFX05PREUQAw==');

@$core.Deprecated('Use routingPolicyModeDescriptor instead')
const RoutingPolicyMode$json = {
  '1': 'RoutingPolicyMode',
  '2': [
    {'1': 'ROUTING_POLICY_MODE_UNSPECIFIED', '2': 0},
    {'1': 'ROUTING_POLICY_MODE_BUILT_IN', '2': 1},
    {'1': 'ROUTING_POLICY_MODE_CUSTOM', '2': 2},
  ],
};

/// Descriptor for `RoutingPolicyMode`. Decode as a `google.protobuf.EnumDescriptorProto`.
final $typed_data.Uint8List routingPolicyModeDescriptor = $convert.base64Decode(
    'ChFSb3V0aW5nUG9saWN5TW9kZRIjCh9ST1VUSU5HX1BPTElDWV9NT0RFX1VOU1BFQ0lGSUVEEA'
    'ASIAocUk9VVElOR19QT0xJQ1lfTU9ERV9CVUlMVF9JThABEh4KGlJPVVRJTkdfUE9MSUNZX01P'
    'REVfQ1VTVE9NEAI=');

@$core.Deprecated('Use routingPolicyMigrationStateDescriptor instead')
const RoutingPolicyMigrationState$json = {
  '1': 'RoutingPolicyMigrationState',
  '2': [
    {'1': 'ROUTING_POLICY_MIGRATION_STATE_UNSPECIFIED', '2': 0},
    {'1': 'ROUTING_POLICY_MIGRATION_STATE_NOT_REQUIRED', '2': 1},
    {
      '1': 'ROUTING_POLICY_MIGRATION_STATE_LEGACY_HOST_PREFERENCE_REQUIRED',
      '2': 2
    },
    {'1': 'ROUTING_POLICY_MIGRATION_STATE_ADOPTED', '2': 3},
  ],
};

/// Descriptor for `RoutingPolicyMigrationState`. Decode as a `google.protobuf.EnumDescriptorProto`.
final $typed_data.Uint8List routingPolicyMigrationStateDescriptor = $convert.base64Decode(
    'ChtSb3V0aW5nUG9saWN5TWlncmF0aW9uU3RhdGUSLgoqUk9VVElOR19QT0xJQ1lfTUlHUkFUSU'
    '9OX1NUQVRFX1VOU1BFQ0lGSUVEEAASLworUk9VVElOR19QT0xJQ1lfTUlHUkFUSU9OX1NUQVRF'
    'X05PVF9SRVFVSVJFRBABEkIKPlJPVVRJTkdfUE9MSUNZX01JR1JBVElPTl9TVEFURV9MRUdBQ1'
    'lfSE9TVF9QUkVGRVJFTkNFX1JFUVVJUkVEEAISKgomUk9VVElOR19QT0xJQ1lfTUlHUkFUSU9O'
    'X1NUQVRFX0FET1BURUQQAw==');

@$core.Deprecated('Use routingPolicyCompatibilityDescriptor instead')
const RoutingPolicyCompatibility$json = {
  '1': 'RoutingPolicyCompatibility',
  '2': [
    {'1': 'ROUTING_POLICY_COMPATIBILITY_UNSPECIFIED', '2': 0},
    {'1': 'ROUTING_POLICY_COMPATIBILITY_APPLICABLE', '2': 1},
    {'1': 'ROUTING_POLICY_COMPATIBILITY_NEEDS_PATH_SELECTION', '2': 2},
    {'1': 'ROUTING_POLICY_COMPATIBILITY_PROFILE_CHANGED', '2': 3},
    {'1': 'ROUTING_POLICY_COMPATIBILITY_TEMPLATE_UNAVAILABLE', '2': 4},
    {'1': 'ROUTING_POLICY_COMPATIBILITY_MIGRATION_REQUIRED', '2': 5},
  ],
};

/// Descriptor for `RoutingPolicyCompatibility`. Decode as a `google.protobuf.EnumDescriptorProto`.
final $typed_data.Uint8List routingPolicyCompatibilityDescriptor = $convert.base64Decode(
    'ChpSb3V0aW5nUG9saWN5Q29tcGF0aWJpbGl0eRIsCihST1VUSU5HX1BPTElDWV9DT01QQVRJQk'
    'lMSVRZX1VOU1BFQ0lGSUVEEAASKwonUk9VVElOR19QT0xJQ1lfQ09NUEFUSUJJTElUWV9BUFBM'
    'SUNBQkxFEAESNQoxUk9VVElOR19QT0xJQ1lfQ09NUEFUSUJJTElUWV9ORUVEU19QQVRIX1NFTE'
    'VDVElPThACEjAKLFJPVVRJTkdfUE9MSUNZX0NPTVBBVElCSUxJVFlfUFJPRklMRV9DSEFOR0VE'
    'EAMSNQoxUk9VVElOR19QT0xJQ1lfQ09NUEFUSUJJTElUWV9URU1QTEFURV9VTkFWQUlMQUJMRR'
    'AEEjMKL1JPVVRJTkdfUE9MSUNZX0NPTVBBVElCSUxJVFlfTUlHUkFUSU9OX1JFUVVJUkVEEAU=');

@$core.Deprecated('Use adaptiveRoutingScopeDescriptor instead')
const AdaptiveRoutingScope$json = {
  '1': 'AdaptiveRoutingScope',
  '2': [
    {'1': 'ADAPTIVE_ROUTING_SCOPE_UNSPECIFIED', '2': 0},
    {'1': 'ADAPTIVE_ROUTING_SCOPE_FALLBACK_ONLY', '2': 1},
    {'1': 'ADAPTIVE_ROUTING_SCOPE_SELECTED_RULES', '2': 2},
    {'1': 'ADAPTIVE_ROUTING_SCOPE_ALL_RULES', '2': 3},
  ],
};

/// Descriptor for `AdaptiveRoutingScope`. Decode as a `google.protobuf.EnumDescriptorProto`.
final $typed_data.Uint8List adaptiveRoutingScopeDescriptor = $convert.base64Decode(
    'ChRBZGFwdGl2ZVJvdXRpbmdTY29wZRImCiJBREFQVElWRV9ST1VUSU5HX1NDT1BFX1VOU1BFQ0'
    'lGSUVEEAASKAokQURBUFRJVkVfUk9VVElOR19TQ09QRV9GQUxMQkFDS19PTkxZEAESKQolQURB'
    'UFRJVkVfUk9VVElOR19TQ09QRV9TRUxFQ1RFRF9SVUxFUxACEiQKIEFEQVBUSVZFX1JPVVRJTk'
    'dfU0NPUEVfQUxMX1JVTEVTEAM=');

@$core.Deprecated('Use adaptiveRoutingEnforcementModeDescriptor instead')
const AdaptiveRoutingEnforcementMode$json = {
  '1': 'AdaptiveRoutingEnforcementMode',
  '2': [
    {'1': 'ADAPTIVE_ROUTING_ENFORCEMENT_MODE_UNSPECIFIED', '2': 0},
    {'1': 'ADAPTIVE_ROUTING_ENFORCEMENT_MODE_OBSERVE', '2': 1},
    {'1': 'ADAPTIVE_ROUTING_ENFORCEMENT_MODE_ENFORCE', '2': 2},
  ],
};

/// Descriptor for `AdaptiveRoutingEnforcementMode`. Decode as a `google.protobuf.EnumDescriptorProto`.
final $typed_data.Uint8List adaptiveRoutingEnforcementModeDescriptor =
    $convert.base64Decode(
        'Ch5BZGFwdGl2ZVJvdXRpbmdFbmZvcmNlbWVudE1vZGUSMQotQURBUFRJVkVfUk9VVElOR19FTk'
        'ZPUkNFTUVOVF9NT0RFX1VOU1BFQ0lGSUVEEAASLQopQURBUFRJVkVfUk9VVElOR19FTkZPUkNF'
        'TUVOVF9NT0RFX09CU0VSVkUQARItCilBREFQVElWRV9ST1VUSU5HX0VORk9SQ0VNRU5UX01PRE'
        'VfRU5GT1JDRRAC');

@$core.Deprecated('Use adaptiveRoutingMigrationStateDescriptor instead')
const AdaptiveRoutingMigrationState$json = {
  '1': 'AdaptiveRoutingMigrationState',
  '2': [
    {'1': 'ADAPTIVE_ROUTING_MIGRATION_STATE_UNSPECIFIED', '2': 0},
    {'1': 'ADAPTIVE_ROUTING_MIGRATION_STATE_NOT_REQUIRED', '2': 1},
    {'1': 'ADAPTIVE_ROUTING_MIGRATION_STATE_PREVIEW_REQUIRED', '2': 2},
    {'1': 'ADAPTIVE_ROUTING_MIGRATION_STATE_APPLIED', '2': 3},
  ],
};

/// Descriptor for `AdaptiveRoutingMigrationState`. Decode as a `google.protobuf.EnumDescriptorProto`.
final $typed_data.Uint8List adaptiveRoutingMigrationStateDescriptor = $convert.base64Decode(
    'Ch1BZGFwdGl2ZVJvdXRpbmdNaWdyYXRpb25TdGF0ZRIwCixBREFQVElWRV9ST1VUSU5HX01JR1'
    'JBVElPTl9TVEFURV9VTlNQRUNJRklFRBAAEjEKLUFEQVBUSVZFX1JPVVRJTkdfTUlHUkFUSU9O'
    'X1NUQVRFX05PVF9SRVFVSVJFRBABEjUKMUFEQVBUSVZFX1JPVVRJTkdfTUlHUkFUSU9OX1NUQV'
    'RFX1BSRVZJRVdfUkVRVUlSRUQQAhIsCihBREFQVElWRV9ST1VUSU5HX01JR1JBVElPTl9TVEFU'
    'RV9BUFBMSUVEEAM=');

@$core.Deprecated('Use adaptiveRoutePlanReasonDescriptor instead')
const AdaptiveRoutePlanReason$json = {
  '1': 'AdaptiveRoutePlanReason',
  '2': [
    {'1': 'ADAPTIVE_ROUTE_PLAN_REASON_UNSPECIFIED', '2': 0},
    {'1': 'ADAPTIVE_ROUTE_PLAN_REASON_FIXED_PATH', '2': 1},
    {'1': 'ADAPTIVE_ROUTE_PLAN_REASON_ONLY_ELIGIBLE_PATH', '2': 2},
    {'1': 'ADAPTIVE_ROUTE_PLAN_REASON_HIGHEST_WEIGHTED_SCORE', '2': 3},
    {'1': 'ADAPTIVE_ROUTE_PLAN_REASON_PREFERENCE_TIE_BREAK', '2': 4},
    {'1': 'ADAPTIVE_ROUTE_PLAN_REASON_PREVIOUS_PLAN_HYSTERESIS', '2': 5},
    {'1': 'ADAPTIVE_ROUTE_PLAN_REASON_TARGET_TRANSFER_PREFERRED', '2': 6},
  ],
};

/// Descriptor for `AdaptiveRoutePlanReason`. Decode as a `google.protobuf.EnumDescriptorProto`.
final $typed_data.Uint8List adaptiveRoutePlanReasonDescriptor = $convert.base64Decode(
    'ChdBZGFwdGl2ZVJvdXRlUGxhblJlYXNvbhIqCiZBREFQVElWRV9ST1VURV9QTEFOX1JFQVNPTl'
    '9VTlNQRUNJRklFRBAAEikKJUFEQVBUSVZFX1JPVVRFX1BMQU5fUkVBU09OX0ZJWEVEX1BBVEgQ'
    'ARIxCi1BREFQVElWRV9ST1VURV9QTEFOX1JFQVNPTl9PTkxZX0VMSUdJQkxFX1BBVEgQAhI1Cj'
    'FBREFQVElWRV9ST1VURV9QTEFOX1JFQVNPTl9ISUdIRVNUX1dFSUdIVEVEX1NDT1JFEAMSMwov'
    'QURBUFRJVkVfUk9VVEVfUExBTl9SRUFTT05fUFJFRkVSRU5DRV9USUVfQlJFQUsQBBI3CjNBRE'
    'FQVElWRV9ST1VURV9QTEFOX1JFQVNPTl9QUkVWSU9VU19QTEFOX0hZU1RFUkVTSVMQBRI4CjRB'
    'REFQVElWRV9ST1VURV9QTEFOX1JFQVNPTl9UQVJHRVRfVFJBTlNGRVJfUFJFRkVSUkVEEAY=');

@$core.Deprecated('Use adaptiveRouteConstraintClassDescriptor instead')
const AdaptiveRouteConstraintClass$json = {
  '1': 'AdaptiveRouteConstraintClass',
  '2': [
    {'1': 'ADAPTIVE_ROUTE_CONSTRAINT_CLASS_UNSPECIFIED', '2': 0},
    {'1': 'ADAPTIVE_ROUTE_CONSTRAINT_CLASS_FIXED', '2': 1},
    {'1': 'ADAPTIVE_ROUTE_CONSTRAINT_CLASS_ADAPTIVE', '2': 2},
    {'1': 'ADAPTIVE_ROUTE_CONSTRAINT_CLASS_FALLBACK', '2': 3},
  ],
};

/// Descriptor for `AdaptiveRouteConstraintClass`. Decode as a `google.protobuf.EnumDescriptorProto`.
final $typed_data.Uint8List adaptiveRouteConstraintClassDescriptor = $convert.base64Decode(
    'ChxBZGFwdGl2ZVJvdXRlQ29uc3RyYWludENsYXNzEi8KK0FEQVBUSVZFX1JPVVRFX0NPTlNUUk'
    'FJTlRfQ0xBU1NfVU5TUEVDSUZJRUQQABIpCiVBREFQVElWRV9ST1VURV9DT05TVFJBSU5UX0NM'
    'QVNTX0ZJWEVEEAESLAooQURBUFRJVkVfUk9VVEVfQ09OU1RSQUlOVF9DTEFTU19BREFQVElWRR'
    'ACEiwKKEFEQVBUSVZFX1JPVVRFX0NPTlNUUkFJTlRfQ0xBU1NfRkFMTEJBQ0sQAw==');

@$core.Deprecated('Use adaptiveRouteConstraintSourceDescriptor instead')
const AdaptiveRouteConstraintSource$json = {
  '1': 'AdaptiveRouteConstraintSource',
  '2': [
    {'1': 'ADAPTIVE_ROUTE_CONSTRAINT_SOURCE_UNSPECIFIED', '2': 0},
    {'1': 'ADAPTIVE_ROUTE_CONSTRAINT_SOURCE_FIXED_OVERLAY', '2': 1},
    {'1': 'ADAPTIVE_ROUTE_CONSTRAINT_SOURCE_SELECTED_RULE', '2': 2},
    {'1': 'ADAPTIVE_ROUTE_CONSTRAINT_SOURCE_IMPORTED_RULE', '2': 3},
    {'1': 'ADAPTIVE_ROUTE_CONSTRAINT_SOURCE_PROFILE_FALLBACK', '2': 4},
    {'1': 'ADAPTIVE_ROUTE_CONSTRAINT_SOURCE_ENGINE_MODE', '2': 5},
    {'1': 'ADAPTIVE_ROUTE_CONSTRAINT_SOURCE_RESOLUTION_MISSING', '2': 6},
  ],
};

/// Descriptor for `AdaptiveRouteConstraintSource`. Decode as a `google.protobuf.EnumDescriptorProto`.
final $typed_data.Uint8List adaptiveRouteConstraintSourceDescriptor = $convert.base64Decode(
    'Ch1BZGFwdGl2ZVJvdXRlQ29uc3RyYWludFNvdXJjZRIwCixBREFQVElWRV9ST1VURV9DT05TVF'
    'JBSU5UX1NPVVJDRV9VTlNQRUNJRklFRBAAEjIKLkFEQVBUSVZFX1JPVVRFX0NPTlNUUkFJTlRf'
    'U09VUkNFX0ZJWEVEX09WRVJMQVkQARIyCi5BREFQVElWRV9ST1VURV9DT05TVFJBSU5UX1NPVV'
    'JDRV9TRUxFQ1RFRF9SVUxFEAISMgouQURBUFRJVkVfUk9VVEVfQ09OU1RSQUlOVF9TT1VSQ0Vf'
    'SU1QT1JURURfUlVMRRADEjUKMUFEQVBUSVZFX1JPVVRFX0NPTlNUUkFJTlRfU09VUkNFX1BST0'
    'ZJTEVfRkFMTEJBQ0sQBBIwCixBREFQVElWRV9ST1VURV9DT05TVFJBSU5UX1NPVVJDRV9FTkdJ'
    'TkVfTU9ERRAFEjcKM0FEQVBUSVZFX1JPVVRFX0NPTlNUUkFJTlRfU09VUkNFX1JFU09MVVRJT0'
    '5fTUlTU0lORxAG');

@$core.Deprecated('Use adaptiveRoutePlanRefreshStateDescriptor instead')
const AdaptiveRoutePlanRefreshState$json = {
  '1': 'AdaptiveRoutePlanRefreshState',
  '2': [
    {'1': 'ADAPTIVE_ROUTE_PLAN_REFRESH_STATE_UNSPECIFIED', '2': 0},
    {'1': 'ADAPTIVE_ROUTE_PLAN_REFRESH_STATE_IDLE', '2': 1},
    {'1': 'ADAPTIVE_ROUTE_PLAN_REFRESH_STATE_READY', '2': 2},
    {'1': 'ADAPTIVE_ROUTE_PLAN_REFRESH_STATE_NO_ELIGIBLE_PATH', '2': 3},
    {'1': 'ADAPTIVE_ROUTE_PLAN_REFRESH_STATE_FAILED', '2': 4},
  ],
};

/// Descriptor for `AdaptiveRoutePlanRefreshState`. Decode as a `google.protobuf.EnumDescriptorProto`.
final $typed_data.Uint8List adaptiveRoutePlanRefreshStateDescriptor = $convert.base64Decode(
    'Ch1BZGFwdGl2ZVJvdXRlUGxhblJlZnJlc2hTdGF0ZRIxCi1BREFQVElWRV9ST1VURV9QTEFOX1'
    'JFRlJFU0hfU1RBVEVfVU5TUEVDSUZJRUQQABIqCiZBREFQVElWRV9ST1VURV9QTEFOX1JFRlJF'
    'U0hfU1RBVEVfSURMRRABEisKJ0FEQVBUSVZFX1JPVVRFX1BMQU5fUkVGUkVTSF9TVEFURV9SRU'
    'FEWRACEjYKMkFEQVBUSVZFX1JPVVRFX1BMQU5fUkVGUkVTSF9TVEFURV9OT19FTElHSUJMRV9Q'
    'QVRIEAMSLAooQURBUFRJVkVfUk9VVEVfUExBTl9SRUZSRVNIX1NUQVRFX0ZBSUxFRBAE');

@$core.Deprecated('Use runtimeMatchKindDescriptor instead')
const RuntimeMatchKind$json = {
  '1': 'RuntimeMatchKind',
  '2': [
    {'1': 'RUNTIME_MATCH_KIND_UNSPECIFIED', '2': 0},
    {'1': 'RUNTIME_MATCH_KIND_MATCH', '2': 1},
    {'1': 'RUNTIME_MATCH_KIND_DOMAIN', '2': 2},
    {'1': 'RUNTIME_MATCH_KIND_DOMAIN_SUFFIX', '2': 3},
    {'1': 'RUNTIME_MATCH_KIND_DOMAIN_KEYWORD', '2': 4},
    {'1': 'RUNTIME_MATCH_KIND_IP_CIDR', '2': 5},
    {'1': 'RUNTIME_MATCH_KIND_IP_CIDR6', '2': 6},
  ],
};

/// Descriptor for `RuntimeMatchKind`. Decode as a `google.protobuf.EnumDescriptorProto`.
final $typed_data.Uint8List runtimeMatchKindDescriptor = $convert.base64Decode(
    'ChBSdW50aW1lTWF0Y2hLaW5kEiIKHlJVTlRJTUVfTUFUQ0hfS0lORF9VTlNQRUNJRklFRBAAEh'
    'wKGFJVTlRJTUVfTUFUQ0hfS0lORF9NQVRDSBABEh0KGVJVTlRJTUVfTUFUQ0hfS0lORF9ET01B'
    'SU4QAhIkCiBSVU5USU1FX01BVENIX0tJTkRfRE9NQUlOX1NVRkZJWBADEiUKIVJVTlRJTUVfTU'
    'FUQ0hfS0lORF9ET01BSU5fS0VZV09SRBAEEh4KGlJVTlRJTUVfTUFUQ0hfS0lORF9JUF9DSURS'
    'EAUSHwobUlVOVElNRV9NQVRDSF9LSU5EX0lQX0NJRFI2EAY=');

@$core.Deprecated('Use tunnelLifecycleStateDescriptor instead')
const TunnelLifecycleState$json = {
  '1': 'TunnelLifecycleState',
  '2': [
    {'1': 'TUNNEL_LIFECYCLE_STATE_UNSPECIFIED', '2': 0},
    {'1': 'TUNNEL_LIFECYCLE_STATE_STOPPED', '2': 1},
    {'1': 'TUNNEL_LIFECYCLE_STATE_AWAITING_AUTHORIZATION', '2': 2},
    {'1': 'TUNNEL_LIFECYCLE_STATE_STARTING', '2': 3},
    {'1': 'TUNNEL_LIFECYCLE_STATE_RUNNING', '2': 4},
    {'1': 'TUNNEL_LIFECYCLE_STATE_STOPPING', '2': 5},
    {'1': 'TUNNEL_LIFECYCLE_STATE_FAILED', '2': 6},
  ],
};

/// Descriptor for `TunnelLifecycleState`. Decode as a `google.protobuf.EnumDescriptorProto`.
final $typed_data.Uint8List tunnelLifecycleStateDescriptor = $convert.base64Decode(
    'ChRUdW5uZWxMaWZlY3ljbGVTdGF0ZRImCiJUVU5ORUxfTElGRUNZQ0xFX1NUQVRFX1VOU1BFQ0'
    'lGSUVEEAASIgoeVFVOTkVMX0xJRkVDWUNMRV9TVEFURV9TVE9QUEVEEAESMQotVFVOTkVMX0xJ'
    'RkVDWUNMRV9TVEFURV9BV0FJVElOR19BVVRIT1JJWkFUSU9OEAISIwofVFVOTkVMX0xJRkVDWU'
    'NMRV9TVEFURV9TVEFSVElORxADEiIKHlRVTk5FTF9MSUZFQ1lDTEVfU1RBVEVfUlVOTklORxAE'
    'EiMKH1RVTk5FTF9MSUZFQ1lDTEVfU1RBVEVfU1RPUFBJTkcQBRIhCh1UVU5ORUxfTElGRUNZQ0'
    'xFX1NUQVRFX0ZBSUxFRBAG');

@$core.Deprecated('Use putProfileContentStateDescriptor instead')
const PutProfileContentState$json = {
  '1': 'PutProfileContentState',
  '2': [
    {'1': 'PUT_PROFILE_CONTENT_STATE_UNSPECIFIED', '2': 0},
    {'1': 'PUT_PROFILE_CONTENT_STATE_UPLOADING', '2': 1},
    {'1': 'PUT_PROFILE_CONTENT_STATE_COMPLETE', '2': 2},
    {'1': 'PUT_PROFILE_CONTENT_STATE_RELEASED', '2': 3},
  ],
};

/// Descriptor for `PutProfileContentState`. Decode as a `google.protobuf.EnumDescriptorProto`.
final $typed_data.Uint8List putProfileContentStateDescriptor = $convert.base64Decode(
    'ChZQdXRQcm9maWxlQ29udGVudFN0YXRlEikKJVBVVF9QUk9GSUxFX0NPTlRFTlRfU1RBVEVfVU'
    '5TUEVDSUZJRUQQABInCiNQVVRfUFJPRklMRV9DT05URU5UX1NUQVRFX1VQTE9BRElORxABEiYK'
    'IlBVVF9QUk9GSUxFX0NPTlRFTlRfU1RBVEVfQ09NUExFVEUQAhImCiJQVVRfUFJPRklMRV9DT0'
    '5URU5UX1NUQVRFX1JFTEVBU0VEEAM=');

@$core.Deprecated('Use profileUpdateKindDescriptor instead')
const ProfileUpdateKind$json = {
  '1': 'ProfileUpdateKind',
  '2': [
    {'1': 'PROFILE_UPDATE_KIND_UNSPECIFIED', '2': 0},
    {'1': 'PROFILE_UPDATE_KIND_YAML', '2': 1},
    {'1': 'PROFILE_UPDATE_KIND_BACKUP', '2': 2},
    {'1': 'PROFILE_UPDATE_KIND_REVISION', '2': 3},
  ],
};

/// Descriptor for `ProfileUpdateKind`. Decode as a `google.protobuf.EnumDescriptorProto`.
final $typed_data.Uint8List profileUpdateKindDescriptor = $convert.base64Decode(
    'ChFQcm9maWxlVXBkYXRlS2luZBIjCh9QUk9GSUxFX1VQREFURV9LSU5EX1VOU1BFQ0lGSUVEEA'
    'ASHAoYUFJPRklMRV9VUERBVEVfS0lORF9ZQU1MEAESHgoaUFJPRklMRV9VUERBVEVfS0lORF9C'
    'QUNLVVAQAhIgChxQUk9GSUxFX1VQREFURV9LSU5EX1JFVklTSU9OEAM=');

@$core.Deprecated('Use appVpnScopeModeDescriptor instead')
const AppVpnScopeMode$json = {
  '1': 'AppVpnScopeMode',
  '2': [
    {'1': 'APP_VPN_SCOPE_MODE_UNSPECIFIED', '2': 0},
    {'1': 'APP_VPN_SCOPE_MODE_ALL', '2': 1},
    {'1': 'APP_VPN_SCOPE_MODE_INCLUDE', '2': 2},
    {'1': 'APP_VPN_SCOPE_MODE_EXCLUDE', '2': 3},
  ],
};

/// Descriptor for `AppVpnScopeMode`. Decode as a `google.protobuf.EnumDescriptorProto`.
final $typed_data.Uint8List appVpnScopeModeDescriptor = $convert.base64Decode(
    'Cg9BcHBWcG5TY29wZU1vZGUSIgoeQVBQX1ZQTl9TQ09QRV9NT0RFX1VOU1BFQ0lGSUVEEAASGg'
    'oWQVBQX1ZQTl9TQ09QRV9NT0RFX0FMTBABEh4KGkFQUF9WUE5fU0NPUEVfTU9ERV9JTkNMVURF'
    'EAISHgoaQVBQX1ZQTl9TQ09QRV9NT0RFX0VYQ0xVREUQAw==');

@$core.Deprecated('Use subscriptionCheckStatusDescriptor instead')
const SubscriptionCheckStatus$json = {
  '1': 'SubscriptionCheckStatus',
  '2': [
    {'1': 'SUBSCRIPTION_CHECK_STATUS_UNSPECIFIED', '2': 0},
    {'1': 'SUBSCRIPTION_CHECK_STATUS_UNCHANGED', '2': 1},
    {'1': 'SUBSCRIPTION_CHECK_STATUS_UPDATE_AVAILABLE', '2': 2},
    {'1': 'SUBSCRIPTION_CHECK_STATUS_CHECK_FAILED', '2': 3},
  ],
};

/// Descriptor for `SubscriptionCheckStatus`. Decode as a `google.protobuf.EnumDescriptorProto`.
final $typed_data.Uint8List subscriptionCheckStatusDescriptor = $convert.base64Decode(
    'ChdTdWJzY3JpcHRpb25DaGVja1N0YXR1cxIpCiVTVUJTQ1JJUFRJT05fQ0hFQ0tfU1RBVFVTX1'
    'VOU1BFQ0lGSUVEEAASJwojU1VCU0NSSVBUSU9OX0NIRUNLX1NUQVRVU19VTkNIQU5HRUQQARIu'
    'CipTVUJTQ1JJUFRJT05fQ0hFQ0tfU1RBVFVTX1VQREFURV9BVkFJTEFCTEUQAhIqCiZTVUJTQ1'
    'JJUFRJT05fQ0hFQ0tfU1RBVFVTX0NIRUNLX0ZBSUxFRBAD');

@$core.Deprecated('Use runtimeRouteSourceDescriptor instead')
const RuntimeRouteSource$json = {
  '1': 'RuntimeRouteSource',
  '2': [
    {'1': 'RUNTIME_ROUTE_SOURCE_UNSPECIFIED', '2': 0},
    {'1': 'RUNTIME_ROUTE_SOURCE_YAML', '2': 1},
    {'1': 'RUNTIME_ROUTE_SOURCE_NETPILOT', '2': 2},
  ],
};

/// Descriptor for `RuntimeRouteSource`. Decode as a `google.protobuf.EnumDescriptorProto`.
final $typed_data.Uint8List runtimeRouteSourceDescriptor = $convert.base64Decode(
    'ChJSdW50aW1lUm91dGVTb3VyY2USJAogUlVOVElNRV9ST1VURV9TT1VSQ0VfVU5TUEVDSUZJRU'
    'QQABIdChlSVU5USU1FX1JPVVRFX1NPVVJDRV9ZQU1MEAESIQodUlVOVElNRV9ST1VURV9TT1VS'
    'Q0VfTkVUUElMT1QQAg==');

@$core.Deprecated('Use runtimeRouteChangeReasonDescriptor instead')
const RuntimeRouteChangeReason$json = {
  '1': 'RuntimeRouteChangeReason',
  '2': [
    {'1': 'RUNTIME_ROUTE_CHANGE_REASON_UNSPECIFIED', '2': 0},
    {'1': 'RUNTIME_ROUTE_CHANGE_REASON_FALLBACK', '2': 1},
    {'1': 'RUNTIME_ROUTE_CHANGE_REASON_TRANSFER_COMPARISON', '2': 2},
    {'1': 'RUNTIME_ROUTE_CHANGE_REASON_TRIAL', '2': 3},
  ],
};

/// Descriptor for `RuntimeRouteChangeReason`. Decode as a `google.protobuf.EnumDescriptorProto`.
final $typed_data.Uint8List runtimeRouteChangeReasonDescriptor = $convert.base64Decode(
    'ChhSdW50aW1lUm91dGVDaGFuZ2VSZWFzb24SKwonUlVOVElNRV9ST1VURV9DSEFOR0VfUkVBU0'
    '9OX1VOU1BFQ0lGSUVEEAASKAokUlVOVElNRV9ST1VURV9DSEFOR0VfUkVBU09OX0ZBTExCQUNL'
    'EAESMwovUlVOVElNRV9ST1VURV9DSEFOR0VfUkVBU09OX1RSQU5TRkVSX0NPTVBBUklTT04QAh'
    'IlCiFSVU5USU1FX1JPVVRFX0NIQU5HRV9SRUFTT05fVFJJQUwQAw==');

@$core.Deprecated('Use flowAttemptSourceDescriptor instead')
const FlowAttemptSource$json = {
  '1': 'FlowAttemptSource',
  '2': [
    {'1': 'FLOW_ATTEMPT_SOURCE_UNSPECIFIED', '2': 0},
    {'1': 'FLOW_ATTEMPT_SOURCE_PASSIVE', '2': 1},
    {'1': 'FLOW_ATTEMPT_SOURCE_WARM_PROBE', '2': 2},
    {'1': 'FLOW_ATTEMPT_SOURCE_REACTIVE_PROBE', '2': 3},
    {'1': 'FLOW_ATTEMPT_SOURCE_HALF_OPEN', '2': 4},
  ],
};

/// Descriptor for `FlowAttemptSource`. Decode as a `google.protobuf.EnumDescriptorProto`.
final $typed_data.Uint8List flowAttemptSourceDescriptor = $convert.base64Decode(
    'ChFGbG93QXR0ZW1wdFNvdXJjZRIjCh9GTE9XX0FUVEVNUFRfU09VUkNFX1VOU1BFQ0lGSUVEEA'
    'ASHwobRkxPV19BVFRFTVBUX1NPVVJDRV9QQVNTSVZFEAESIgoeRkxPV19BVFRFTVBUX1NPVVJD'
    'RV9XQVJNX1BST0JFEAISJgoiRkxPV19BVFRFTVBUX1NPVVJDRV9SRUFDVElWRV9QUk9CRRADEi'
    'EKHUZMT1dfQVRURU1QVF9TT1VSQ0VfSEFMRl9PUEVOEAQ=');

@$core.Deprecated('Use tunnelArtifactTargetDescriptor instead')
const TunnelArtifactTarget$json = {
  '1': 'TunnelArtifactTarget',
  '2': [
    {'1': 'TUNNEL_ARTIFACT_TARGET_UNSPECIFIED', '2': 0},
    {'1': 'TUNNEL_ARTIFACT_TARGET_SING_BOX', '2': 1},
    {'1': 'TUNNEL_ARTIFACT_TARGET_MIHOMO', '2': 2},
  ],
};

/// Descriptor for `TunnelArtifactTarget`. Decode as a `google.protobuf.EnumDescriptorProto`.
final $typed_data.Uint8List tunnelArtifactTargetDescriptor = $convert.base64Decode(
    'ChRUdW5uZWxBcnRpZmFjdFRhcmdldBImCiJUVU5ORUxfQVJUSUZBQ1RfVEFSR0VUX1VOU1BFQ0'
    'lGSUVEEAASIwofVFVOTkVMX0FSVElGQUNUX1RBUkdFVF9TSU5HX0JPWBABEiEKHVRVTk5FTF9B'
    'UlRJRkFDVF9UQVJHRVRfTUlIT01PEAI=');

@$core.Deprecated('Use tunnelArtifactTunExecutionModeDescriptor instead')
const TunnelArtifactTunExecutionMode$json = {
  '1': 'TunnelArtifactTunExecutionMode',
  '2': [
    {'1': 'TUNNEL_ARTIFACT_TUN_EXECUTION_MODE_UNSPECIFIED', '2': 0},
    {'1': 'TUNNEL_ARTIFACT_TUN_EXECUTION_MODE_HOST_EXTERNAL_FD', '2': 1},
  ],
};

/// Descriptor for `TunnelArtifactTunExecutionMode`. Decode as a `google.protobuf.EnumDescriptorProto`.
final $typed_data.Uint8List tunnelArtifactTunExecutionModeDescriptor =
    $convert.base64Decode(
        'Ch5UdW5uZWxBcnRpZmFjdFR1bkV4ZWN1dGlvbk1vZGUSMgouVFVOTkVMX0FSVElGQUNUX1RVTl'
        '9FWEVDVVRJT05fTU9ERV9VTlNQRUNJRklFRBAAEjcKM1RVTk5FTF9BUlRJRkFDVF9UVU5fRVhF'
        'Q1VUSU9OX01PREVfSE9TVF9FWFRFUk5BTF9GRBAB');

@$core.Deprecated('Use runtimeMonitorConnectionStateDescriptor instead')
const RuntimeMonitorConnectionState$json = {
  '1': 'RuntimeMonitorConnectionState',
  '2': [
    {'1': 'RUNTIME_MONITOR_CONNECTION_STATE_UNSPECIFIED', '2': 0},
    {'1': 'RUNTIME_MONITOR_CONNECTION_STATE_NEW', '2': 1},
    {'1': 'RUNTIME_MONITOR_CONNECTION_STATE_STARTING', '2': 2},
    {'1': 'RUNTIME_MONITOR_CONNECTION_STATE_CONNECTED', '2': 3},
    {'1': 'RUNTIME_MONITOR_CONNECTION_STATE_FAILED', '2': 4},
    {'1': 'RUNTIME_MONITOR_CONNECTION_STATE_STOPPED', '2': 5},
  ],
};

/// Descriptor for `RuntimeMonitorConnectionState`. Decode as a `google.protobuf.EnumDescriptorProto`.
final $typed_data.Uint8List runtimeMonitorConnectionStateDescriptor = $convert.base64Decode(
    'Ch1SdW50aW1lTW9uaXRvckNvbm5lY3Rpb25TdGF0ZRIwCixSVU5USU1FX01PTklUT1JfQ09OTk'
    'VDVElPTl9TVEFURV9VTlNQRUNJRklFRBAAEigKJFJVTlRJTUVfTU9OSVRPUl9DT05ORUNUSU9O'
    'X1NUQVRFX05FVxABEi0KKVJVTlRJTUVfTU9OSVRPUl9DT05ORUNUSU9OX1NUQVRFX1NUQVJUSU'
    '5HEAISLgoqUlVOVElNRV9NT05JVE9SX0NPTk5FQ1RJT05fU1RBVEVfQ09OTkVDVEVEEAMSKwon'
    'UlVOVElNRV9NT05JVE9SX0NPTk5FQ1RJT05fU1RBVEVfRkFJTEVEEAQSLAooUlVOVElNRV9NT0'
    '5JVE9SX0NPTk5FQ1RJT05fU1RBVEVfU1RPUFBFRBAF');

@$core.Deprecated('Use tunnelArtifactApplyStateDescriptor instead')
const TunnelArtifactApplyState$json = {
  '1': 'TunnelArtifactApplyState',
  '2': [
    {'1': 'TUNNEL_ARTIFACT_APPLY_STATE_UNSPECIFIED', '2': 0},
    {'1': 'TUNNEL_ARTIFACT_APPLY_STATE_NOT_REQUIRED', '2': 1},
    {'1': 'TUNNEL_ARTIFACT_APPLY_STATE_PENDING', '2': 2},
    {'1': 'TUNNEL_ARTIFACT_APPLY_STATE_APPLIED', '2': 3},
    {'1': 'TUNNEL_ARTIFACT_APPLY_STATE_FAILED', '2': 4},
  ],
};

/// Descriptor for `TunnelArtifactApplyState`. Decode as a `google.protobuf.EnumDescriptorProto`.
final $typed_data.Uint8List tunnelArtifactApplyStateDescriptor = $convert.base64Decode(
    'ChhUdW5uZWxBcnRpZmFjdEFwcGx5U3RhdGUSKwonVFVOTkVMX0FSVElGQUNUX0FQUExZX1NUQV'
    'RFX1VOU1BFQ0lGSUVEEAASLAooVFVOTkVMX0FSVElGQUNUX0FQUExZX1NUQVRFX05PVF9SRVFV'
    'SVJFRBABEicKI1RVTk5FTF9BUlRJRkFDVF9BUFBMWV9TVEFURV9QRU5ESU5HEAISJwojVFVOTk'
    'VMX0FSVElGQUNUX0FQUExZX1NUQVRFX0FQUExJRUQQAxImCiJUVU5ORUxfQVJUSUZBQ1RfQVBQ'
    'TFlfU1RBVEVfRkFJTEVEEAQ=');

@$core.Deprecated('Use runtimeEvidenceProducerKindDescriptor instead')
const RuntimeEvidenceProducerKind$json = {
  '1': 'RuntimeEvidenceProducerKind',
  '2': [
    {'1': 'RUNTIME_EVIDENCE_PRODUCER_KIND_UNSPECIFIED', '2': 0},
    {'1': 'RUNTIME_EVIDENCE_PRODUCER_KIND_CONNECTION_MONITOR', '2': 1},
    {'1': 'RUNTIME_EVIDENCE_PRODUCER_KIND_AUTOMATIC_PROBE', '2': 2},
    {'1': 'RUNTIME_EVIDENCE_PRODUCER_KIND_MANUAL_PROBE', '2': 3},
    {'1': 'RUNTIME_EVIDENCE_PRODUCER_KIND_STARTUP_SELF_TEST', '2': 4},
  ],
};

/// Descriptor for `RuntimeEvidenceProducerKind`. Decode as a `google.protobuf.EnumDescriptorProto`.
final $typed_data.Uint8List runtimeEvidenceProducerKindDescriptor = $convert.base64Decode(
    'ChtSdW50aW1lRXZpZGVuY2VQcm9kdWNlcktpbmQSLgoqUlVOVElNRV9FVklERU5DRV9QUk9EVU'
    'NFUl9LSU5EX1VOU1BFQ0lGSUVEEAASNQoxUlVOVElNRV9FVklERU5DRV9QUk9EVUNFUl9LSU5E'
    'X0NPTk5FQ1RJT05fTU9OSVRPUhABEjIKLlJVTlRJTUVfRVZJREVOQ0VfUFJPRFVDRVJfS0lORF'
    '9BVVRPTUFUSUNfUFJPQkUQAhIvCitSVU5USU1FX0VWSURFTkNFX1BST0RVQ0VSX0tJTkRfTUFO'
    'VUFMX1BST0JFEAMSNAowUlVOVElNRV9FVklERU5DRV9QUk9EVUNFUl9LSU5EX1NUQVJUVVBfU0'
    'VMRl9URVNUEAQ=');

@$core.Deprecated('Use tunnelTransitionPhaseDescriptor instead')
const TunnelTransitionPhase$json = {
  '1': 'TunnelTransitionPhase',
  '2': [
    {'1': 'TUNNEL_TRANSITION_PHASE_UNSPECIFIED', '2': 0},
    {'1': 'TUNNEL_TRANSITION_PHASE_IDLE', '2': 1},
    {'1': 'TUNNEL_TRANSITION_PHASE_REQUESTING_HOST_RUNTIME', '2': 2},
    {'1': 'TUNNEL_TRANSITION_PHASE_AWAITING_AUTHORIZATION', '2': 3},
    {'1': 'TUNNEL_TRANSITION_PHASE_STARTING_RUNTIME', '2': 4},
    {'1': 'TUNNEL_TRANSITION_PHASE_STOPPING_RUNTIME', '2': 5},
    {'1': 'TUNNEL_TRANSITION_PHASE_RECOVERING', '2': 6},
  ],
};

/// Descriptor for `TunnelTransitionPhase`. Decode as a `google.protobuf.EnumDescriptorProto`.
final $typed_data.Uint8List tunnelTransitionPhaseDescriptor = $convert.base64Decode(
    'ChVUdW5uZWxUcmFuc2l0aW9uUGhhc2USJwojVFVOTkVMX1RSQU5TSVRJT05fUEhBU0VfVU5TUE'
    'VDSUZJRUQQABIgChxUVU5ORUxfVFJBTlNJVElPTl9QSEFTRV9JRExFEAESMwovVFVOTkVMX1RS'
    'QU5TSVRJT05fUEhBU0VfUkVRVUVTVElOR19IT1NUX1JVTlRJTUUQAhIyCi5UVU5ORUxfVFJBTl'
    'NJVElPTl9QSEFTRV9BV0FJVElOR19BVVRIT1JJWkFUSU9OEAMSLAooVFVOTkVMX1RSQU5TSVRJ'
    'T05fUEhBU0VfU1RBUlRJTkdfUlVOVElNRRAEEiwKKFRVTk5FTF9UUkFOU0lUSU9OX1BIQVNFX1'
    'NUT1BQSU5HX1JVTlRJTUUQBRImCiJUVU5ORUxfVFJBTlNJVElPTl9QSEFTRV9SRUNPVkVSSU5H'
    'EAY=');

@$core.Deprecated('Use tunnelRuntimeEventKindDescriptor instead')
const TunnelRuntimeEventKind$json = {
  '1': 'TunnelRuntimeEventKind',
  '2': [
    {'1': 'TUNNEL_RUNTIME_EVENT_KIND_UNSPECIFIED', '2': 0},
    {'1': 'TUNNEL_RUNTIME_EVENT_KIND_LIFECYCLE_CHANGED', '2': 1},
    {'1': 'TUNNEL_RUNTIME_EVENT_KIND_START_REQUESTED', '2': 2},
    {'1': 'TUNNEL_RUNTIME_EVENT_KIND_START_DELIVERED', '2': 3},
    {'1': 'TUNNEL_RUNTIME_EVENT_KIND_AUTHORIZATION_REQUESTED', '2': 4},
    {'1': 'TUNNEL_RUNTIME_EVENT_KIND_AUTHORIZATION_DENIED', '2': 5},
    {'1': 'TUNNEL_RUNTIME_EVENT_KIND_START_TIMED_OUT', '2': 6},
    {'1': 'TUNNEL_RUNTIME_EVENT_KIND_STOP_REQUESTED', '2': 7},
    {'1': 'TUNNEL_RUNTIME_EVENT_KIND_STOPPED', '2': 8},
    {'1': 'TUNNEL_RUNTIME_EVENT_KIND_RUNTIME_FAILED', '2': 9},
    {'1': 'TUNNEL_RUNTIME_EVENT_KIND_MONITOR_FAILED', '2': 10},
    {'1': 'TUNNEL_RUNTIME_EVENT_KIND_RECOVERY_REQUIRED', '2': 11},
  ],
};

/// Descriptor for `TunnelRuntimeEventKind`. Decode as a `google.protobuf.EnumDescriptorProto`.
final $typed_data.Uint8List tunnelRuntimeEventKindDescriptor = $convert.base64Decode(
    'ChZUdW5uZWxSdW50aW1lRXZlbnRLaW5kEikKJVRVTk5FTF9SVU5USU1FX0VWRU5UX0tJTkRfVU'
    '5TUEVDSUZJRUQQABIvCitUVU5ORUxfUlVOVElNRV9FVkVOVF9LSU5EX0xJRkVDWUNMRV9DSEFO'
    'R0VEEAESLQopVFVOTkVMX1JVTlRJTUVfRVZFTlRfS0lORF9TVEFSVF9SRVFVRVNURUQQAhItCi'
    'lUVU5ORUxfUlVOVElNRV9FVkVOVF9LSU5EX1NUQVJUX0RFTElWRVJFRBADEjUKMVRVTk5FTF9S'
    'VU5USU1FX0VWRU5UX0tJTkRfQVVUSE9SSVpBVElPTl9SRVFVRVNURUQQBBIyCi5UVU5ORUxfUl'
    'VOVElNRV9FVkVOVF9LSU5EX0FVVEhPUklaQVRJT05fREVOSUVEEAUSLQopVFVOTkVMX1JVTlRJ'
    'TUVfRVZFTlRfS0lORF9TVEFSVF9USU1FRF9PVVQQBhIsCihUVU5ORUxfUlVOVElNRV9FVkVOVF'
    '9LSU5EX1NUT1BfUkVRVUVTVEVEEAcSJQohVFVOTkVMX1JVTlRJTUVfRVZFTlRfS0lORF9TVE9Q'
    'UEVEEAgSLAooVFVOTkVMX1JVTlRJTUVfRVZFTlRfS0lORF9SVU5USU1FX0ZBSUxFRBAJEiwKKF'
    'RVTk5FTF9SVU5USU1FX0VWRU5UX0tJTkRfTU9OSVRPUl9GQUlMRUQQChIvCitUVU5ORUxfUlVO'
    'VElNRV9FVkVOVF9LSU5EX1JFQ09WRVJZX1JFUVVJUkVEEAs=');

@$core.Deprecated('Use uiTelemetryOwnerStateDescriptor instead')
const UiTelemetryOwnerState$json = {
  '1': 'UiTelemetryOwnerState',
  '2': [
    {'1': 'UI_TELEMETRY_OWNER_STATE_UNSPECIFIED', '2': 0},
    {'1': 'UI_TELEMETRY_OWNER_STATE_OPEN', '2': 1},
    {'1': 'UI_TELEMETRY_OWNER_STATE_POISONED', '2': 2},
    {'1': 'UI_TELEMETRY_OWNER_STATE_CLOSED', '2': 3},
  ],
};

/// Descriptor for `UiTelemetryOwnerState`. Decode as a `google.protobuf.EnumDescriptorProto`.
final $typed_data.Uint8List uiTelemetryOwnerStateDescriptor = $convert.base64Decode(
    'ChVVaVRlbGVtZXRyeU93bmVyU3RhdGUSKAokVUlfVEVMRU1FVFJZX09XTkVSX1NUQVRFX1VOU1'
    'BFQ0lGSUVEEAASIQodVUlfVEVMRU1FVFJZX09XTkVSX1NUQVRFX09QRU4QARIlCiFVSV9URUxF'
    'TUVUUllfT1dORVJfU1RBVEVfUE9JU09ORUQQAhIjCh9VSV9URUxFTUVUUllfT1dORVJfU1RBVE'
    'VfQ0xPU0VEEAM=');

@$core.Deprecated('Use uiTelemetryTerminalKindDescriptor instead')
const UiTelemetryTerminalKind$json = {
  '1': 'UiTelemetryTerminalKind',
  '2': [
    {'1': 'UI_TELEMETRY_TERMINAL_KIND_UNSPECIFIED', '2': 0},
    {'1': 'UI_TELEMETRY_TERMINAL_KIND_SUCCEEDED', '2': 1},
    {'1': 'UI_TELEMETRY_TERMINAL_KIND_ACTION_FAILED', '2': 2},
    {'1': 'UI_TELEMETRY_TERMINAL_KIND_START_DEADLINE_EXCEEDED', '2': 3},
    {
      '1':
          'UI_TELEMETRY_TERMINAL_KIND_RUNNING_DEADLINE_EXCEEDED_OUTCOME_UNKNOWN',
      '2': 4
    },
    {
      '1':
          'UI_TELEMETRY_TERMINAL_KIND_RUNNING_DEADLINE_UNAVAILABLE_BEFORE_ACTION',
      '2': 5
    },
    {'1': 'UI_TELEMETRY_TERMINAL_KIND_REJECTED_CAPACITY', '2': 6},
    {'1': 'UI_TELEMETRY_TERMINAL_KIND_REJECTED_DEADLINE_LANE', '2': 7},
    {'1': 'UI_TELEMETRY_TERMINAL_KIND_REJECTED_EXECUTION_LANE', '2': 8},
    {'1': 'UI_TELEMETRY_TERMINAL_KIND_REJECTED_SYNCHRONOUS_EXECUTION', '2': 9},
    {'1': 'UI_TELEMETRY_TERMINAL_KIND_REJECTED_OWNER_POISONED', '2': 10},
    {'1': 'UI_TELEMETRY_TERMINAL_KIND_REJECTED_OWNER_CLOSED', '2': 11},
    {'1': 'UI_TELEMETRY_TERMINAL_KIND_CLOSED_BEFORE_START', '2': 12},
    {'1': 'UI_TELEMETRY_TERMINAL_KIND_CLOSED_OUTCOME_UNKNOWN', '2': 13},
  ],
};

/// Descriptor for `UiTelemetryTerminalKind`. Decode as a `google.protobuf.EnumDescriptorProto`.
final $typed_data.Uint8List uiTelemetryTerminalKindDescriptor = $convert.base64Decode(
    'ChdVaVRlbGVtZXRyeVRlcm1pbmFsS2luZBIqCiZVSV9URUxFTUVUUllfVEVSTUlOQUxfS0lORF'
    '9VTlNQRUNJRklFRBAAEigKJFVJX1RFTEVNRVRSWV9URVJNSU5BTF9LSU5EX1NVQ0NFRURFRBAB'
    'EiwKKFVJX1RFTEVNRVRSWV9URVJNSU5BTF9LSU5EX0FDVElPTl9GQUlMRUQQAhI2CjJVSV9URU'
    'xFTUVUUllfVEVSTUlOQUxfS0lORF9TVEFSVF9ERUFETElORV9FWENFRURFRBADEkgKRFVJX1RF'
    'TEVNRVRSWV9URVJNSU5BTF9LSU5EX1JVTk5JTkdfREVBRExJTkVfRVhDRUVERURfT1VUQ09NRV'
    '9VTktOT1dOEAQSSQpFVUlfVEVMRU1FVFJZX1RFUk1JTkFMX0tJTkRfUlVOTklOR19ERUFETElO'
    'RV9VTkFWQUlMQUJMRV9CRUZPUkVfQUNUSU9OEAUSMAosVUlfVEVMRU1FVFJZX1RFUk1JTkFMX0'
    'tJTkRfUkVKRUNURURfQ0FQQUNJVFkQBhI1CjFVSV9URUxFTUVUUllfVEVSTUlOQUxfS0lORF9S'
    'RUpFQ1RFRF9ERUFETElORV9MQU5FEAcSNgoyVUlfVEVMRU1FVFJZX1RFUk1JTkFMX0tJTkRfUk'
    'VKRUNURURfRVhFQ1VUSU9OX0xBTkUQCBI9CjlVSV9URUxFTUVUUllfVEVSTUlOQUxfS0lORF9S'
    'RUpFQ1RFRF9TWU5DSFJPTk9VU19FWEVDVVRJT04QCRI2CjJVSV9URUxFTUVUUllfVEVSTUlOQU'
    'xfS0lORF9SRUpFQ1RFRF9PV05FUl9QT0lTT05FRBAKEjQKMFVJX1RFTEVNRVRSWV9URVJNSU5B'
    'TF9LSU5EX1JFSkVDVEVEX09XTkVSX0NMT1NFRBALEjIKLlVJX1RFTEVNRVRSWV9URVJNSU5BTF'
    '9LSU5EX0NMT1NFRF9CRUZPUkVfU1RBUlQQDBI1CjFVSV9URUxFTUVUUllfVEVSTUlOQUxfS0lO'
    'RF9DTE9TRURfT1VUQ09NRV9VTktOT1dOEA0=');

@$core.Deprecated('Use androidBatteryOptimizationStateDescriptor instead')
const AndroidBatteryOptimizationState$json = {
  '1': 'AndroidBatteryOptimizationState',
  '2': [
    {'1': 'ANDROID_BATTERY_OPTIMIZATION_STATE_UNSPECIFIED', '2': 0},
    {'1': 'ANDROID_BATTERY_OPTIMIZATION_STATE_NOT_APPLICABLE', '2': 1},
    {'1': 'ANDROID_BATTERY_OPTIMIZATION_STATE_EXEMPT', '2': 2},
    {'1': 'ANDROID_BATTERY_OPTIMIZATION_STATE_NOT_EXEMPT', '2': 3},
  ],
};

/// Descriptor for `AndroidBatteryOptimizationState`. Decode as a `google.protobuf.EnumDescriptorProto`.
final $typed_data.Uint8List androidBatteryOptimizationStateDescriptor = $convert.base64Decode(
    'Ch9BbmRyb2lkQmF0dGVyeU9wdGltaXphdGlvblN0YXRlEjIKLkFORFJPSURfQkFUVEVSWV9PUF'
    'RJTUlaQVRJT05fU1RBVEVfVU5TUEVDSUZJRUQQABI1CjFBTkRST0lEX0JBVFRFUllfT1BUSU1J'
    'WkFUSU9OX1NUQVRFX05PVF9BUFBMSUNBQkxFEAESLQopQU5EUk9JRF9CQVRURVJZX09QVElNSV'
    'pBVElPTl9TVEFURV9FWEVNUFQQAhIxCi1BTkRST0lEX0JBVFRFUllfT1BUSU1JWkFUSU9OX1NU'
    'QVRFX05PVF9FWEVNUFQQAw==');

@$core.Deprecated('Use hostDiagnosticSectionDescriptor instead')
const HostDiagnosticSection$json = {
  '1': 'HostDiagnosticSection',
  '2': [
    {'1': 'HOST_DIAGNOSTIC_SECTION_UNSPECIFIED', '2': 0},
    {'1': 'HOST_DIAGNOSTIC_SECTION_APPLICATION', '2': 1},
    {'1': 'HOST_DIAGNOSTIC_SECTION_UI', '2': 2},
    {'1': 'HOST_DIAGNOSTIC_SECTION_PLATFORM', '2': 3},
  ],
};

/// Descriptor for `HostDiagnosticSection`. Decode as a `google.protobuf.EnumDescriptorProto`.
final $typed_data.Uint8List hostDiagnosticSectionDescriptor = $convert.base64Decode(
    'ChVIb3N0RGlhZ25vc3RpY1NlY3Rpb24SJwojSE9TVF9ESUFHTk9TVElDX1NFQ1RJT05fVU5TUE'
    'VDSUZJRUQQABInCiNIT1NUX0RJQUdOT1NUSUNfU0VDVElPTl9BUFBMSUNBVElPThABEh4KGkhP'
    'U1RfRElBR05PU1RJQ19TRUNUSU9OX1VJEAISJAogSE9TVF9ESUFHTk9TVElDX1NFQ1RJT05fUE'
    'xBVEZPUk0QAw==');

@$core.Deprecated('Use experienceModeDescriptor instead')
const ExperienceMode$json = {
  '1': 'ExperienceMode',
  '2': [
    {'1': 'EXPERIENCE_MODE_UNSPECIFIED', '2': 0},
    {'1': 'EXPERIENCE_MODE_SIMPLE', '2': 1},
    {'1': 'EXPERIENCE_MODE_ADVANCED', '2': 2},
  ],
};

/// Descriptor for `ExperienceMode`. Decode as a `google.protobuf.EnumDescriptorProto`.
final $typed_data.Uint8List experienceModeDescriptor = $convert.base64Decode(
    'Cg5FeHBlcmllbmNlTW9kZRIfChtFWFBFUklFTkNFX01PREVfVU5TUEVDSUZJRUQQABIaChZFWF'
    'BFUklFTkNFX01PREVfU0lNUExFEAESHAoYRVhQRVJJRU5DRV9NT0RFX0FEVkFOQ0VEEAI=');

@$core.Deprecated('Use hostCommandPhaseDescriptor instead')
const HostCommandPhase$json = {
  '1': 'HostCommandPhase',
  '2': [
    {'1': 'HOST_COMMAND_PHASE_UNSPECIFIED', '2': 0},
    {'1': 'HOST_COMMAND_PHASE_PREPARING', '2': 1},
    {'1': 'HOST_COMMAND_PHASE_WAITING_EXTERNAL', '2': 2},
    {'1': 'HOST_COMMAND_PHASE_DISPATCHED', '2': 3},
    {'1': 'HOST_COMMAND_PHASE_SETTLED', '2': 4},
  ],
};

/// Descriptor for `HostCommandPhase`. Decode as a `google.protobuf.EnumDescriptorProto`.
final $typed_data.Uint8List hostCommandPhaseDescriptor = $convert.base64Decode(
    'ChBIb3N0Q29tbWFuZFBoYXNlEiIKHkhPU1RfQ09NTUFORF9QSEFTRV9VTlNQRUNJRklFRBAAEi'
    'AKHEhPU1RfQ09NTUFORF9QSEFTRV9QUkVQQVJJTkcQARInCiNIT1NUX0NPTU1BTkRfUEhBU0Vf'
    'V0FJVElOR19FWFRFUk5BTBACEiEKHUhPU1RfQ09NTUFORF9QSEFTRV9ESVNQQVRDSEVEEAMSHg'
    'oaSE9TVF9DT01NQU5EX1BIQVNFX1NFVFRMRUQQBA==');

@$core.Deprecated('Use tunnelStopReasonDescriptor instead')
const TunnelStopReason$json = {
  '1': 'TunnelStopReason',
  '2': [
    {'1': 'TUNNEL_STOP_REASON_UNSPECIFIED', '2': 0},
    {'1': 'TUNNEL_STOP_REASON_USER', '2': 1},
    {'1': 'TUNNEL_STOP_REASON_START_TIMEOUT', '2': 2},
    {'1': 'TUNNEL_STOP_REASON_RECOVERY', '2': 3},
  ],
};

/// Descriptor for `TunnelStopReason`. Decode as a `google.protobuf.EnumDescriptorProto`.
final $typed_data.Uint8List tunnelStopReasonDescriptor = $convert.base64Decode(
    'ChBUdW5uZWxTdG9wUmVhc29uEiIKHlRVTk5FTF9TVE9QX1JFQVNPTl9VTlNQRUNJRklFRBAAEh'
    'sKF1RVTk5FTF9TVE9QX1JFQVNPTl9VU0VSEAESJAogVFVOTkVMX1NUT1BfUkVBU09OX1NUQVJU'
    'X1RJTUVPVVQQAhIfChtUVU5ORUxfU1RPUF9SRUFTT05fUkVDT1ZFUlkQAw==');

@$core.Deprecated('Use uiLifecycleStateDescriptor instead')
const UiLifecycleState$json = {
  '1': 'UiLifecycleState',
  '2': [
    {'1': 'UI_LIFECYCLE_STATE_UNSPECIFIED', '2': 0},
    {'1': 'UI_LIFECYCLE_STATE_RESUMED', '2': 1},
    {'1': 'UI_LIFECYCLE_STATE_INACTIVE', '2': 2},
    {'1': 'UI_LIFECYCLE_STATE_PAUSED', '2': 3},
    {'1': 'UI_LIFECYCLE_STATE_DETACHED', '2': 4},
    {'1': 'UI_LIFECYCLE_STATE_HIDDEN', '2': 5},
  ],
};

/// Descriptor for `UiLifecycleState`. Decode as a `google.protobuf.EnumDescriptorProto`.
final $typed_data.Uint8List uiLifecycleStateDescriptor = $convert.base64Decode(
    'ChBVaUxpZmVjeWNsZVN0YXRlEiIKHlVJX0xJRkVDWUNMRV9TVEFURV9VTlNQRUNJRklFRBAAEh'
    '4KGlVJX0xJRkVDWUNMRV9TVEFURV9SRVNVTUVEEAESHwobVUlfTElGRUNZQ0xFX1NUQVRFX0lO'
    'QUNUSVZFEAISHQoZVUlfTElGRUNZQ0xFX1NUQVRFX1BBVVNFRBADEh8KG1VJX0xJRkVDWUNMRV'
    '9TVEFURV9ERVRBQ0hFRBAEEh0KGVVJX0xJRkVDWUNMRV9TVEFURV9ISURERU4QBQ==');

@$core.Deprecated('Use uiPointerEventKindDescriptor instead')
const UiPointerEventKind$json = {
  '1': 'UiPointerEventKind',
  '2': [
    {'1': 'UI_POINTER_EVENT_KIND_UNSPECIFIED', '2': 0},
    {'1': 'UI_POINTER_EVENT_KIND_DOWN', '2': 1},
    {'1': 'UI_POINTER_EVENT_KIND_UP', '2': 2},
    {'1': 'UI_POINTER_EVENT_KIND_CANCEL', '2': 3},
  ],
};

/// Descriptor for `UiPointerEventKind`. Decode as a `google.protobuf.EnumDescriptorProto`.
final $typed_data.Uint8List uiPointerEventKindDescriptor = $convert.base64Decode(
    'ChJVaVBvaW50ZXJFdmVudEtpbmQSJQohVUlfUE9JTlRFUl9FVkVOVF9LSU5EX1VOU1BFQ0lGSU'
    'VEEAASHgoaVUlfUE9JTlRFUl9FVkVOVF9LSU5EX0RPV04QARIcChhVSV9QT0lOVEVSX0VWRU5U'
    'X0tJTkRfVVAQAhIgChxVSV9QT0lOVEVSX0VWRU5UX0tJTkRfQ0FOQ0VMEAM=');

@$core.Deprecated('Use uiTelemetryDispositionDescriptor instead')
const UiTelemetryDisposition$json = {
  '1': 'UiTelemetryDisposition',
  '2': [
    {'1': 'UI_TELEMETRY_DISPOSITION_UNSPECIFIED', '2': 0},
    {'1': 'UI_TELEMETRY_DISPOSITION_ACCEPTED', '2': 1},
    {'1': 'UI_TELEMETRY_DISPOSITION_PERSISTED', '2': 2},
    {'1': 'UI_TELEMETRY_DISPOSITION_COALESCED', '2': 3},
    {'1': 'UI_TELEMETRY_DISPOSITION_ENDED', '2': 4},
    {'1': 'UI_TELEMETRY_DISPOSITION_ALREADY_ENDED', '2': 5},
    {'1': 'UI_TELEMETRY_DISPOSITION_STALE', '2': 6},
    {'1': 'UI_TELEMETRY_DISPOSITION_REJECTED_ENDED', '2': 7},
  ],
};

/// Descriptor for `UiTelemetryDisposition`. Decode as a `google.protobuf.EnumDescriptorProto`.
final $typed_data.Uint8List uiTelemetryDispositionDescriptor = $convert.base64Decode(
    'ChZVaVRlbGVtZXRyeURpc3Bvc2l0aW9uEigKJFVJX1RFTEVNRVRSWV9ESVNQT1NJVElPTl9VTl'
    'NQRUNJRklFRBAAEiUKIVVJX1RFTEVNRVRSWV9ESVNQT1NJVElPTl9BQ0NFUFRFRBABEiYKIlVJ'
    'X1RFTEVNRVRSWV9ESVNQT1NJVElPTl9QRVJTSVNURUQQAhImCiJVSV9URUxFTUVUUllfRElTUE'
    '9TSVRJT05fQ09BTEVTQ0VEEAMSIgoeVUlfVEVMRU1FVFJZX0RJU1BPU0lUSU9OX0VOREVEEAQS'
    'KgomVUlfVEVMRU1FVFJZX0RJU1BPU0lUSU9OX0FMUkVBRFlfRU5ERUQQBRIiCh5VSV9URUxFTU'
    'VUUllfRElTUE9TSVRJT05fU1RBTEUQBhIrCidVSV9URUxFTUVUUllfRElTUE9TSVRJT05fUkVK'
    'RUNURURfRU5ERUQQBw==');

@$core.Deprecated('Use pathProbeSourceDescriptor instead')
const PathProbeSource$json = {
  '1': 'PathProbeSource',
  '2': [
    {'1': 'PATH_PROBE_SOURCE_UNSPECIFIED', '2': 0},
    {'1': 'PATH_PROBE_SOURCE_REQUEST', '2': 1},
    {'1': 'PATH_PROBE_SOURCE_AVAILABLE_PATHS', '2': 2},
    {'1': 'PATH_PROBE_SOURCE_RULE_OVERLAY_FIXED', '2': 3},
    {'1': 'PATH_PROBE_SOURCE_RULE_OVERLAY', '2': 4},
    {'1': 'PATH_PROBE_SOURCE_RUNTIME_POLICY', '2': 5},
    {'1': 'PATH_PROBE_SOURCE_UNAVAILABLE', '2': 6},
  ],
};

/// Descriptor for `PathProbeSource`. Decode as a `google.protobuf.EnumDescriptorProto`.
final $typed_data.Uint8List pathProbeSourceDescriptor = $convert.base64Decode(
    'Cg9QYXRoUHJvYmVTb3VyY2USIQodUEFUSF9QUk9CRV9TT1VSQ0VfVU5TUEVDSUZJRUQQABIdCh'
    'lQQVRIX1BST0JFX1NPVVJDRV9SRVFVRVNUEAESJQohUEFUSF9QUk9CRV9TT1VSQ0VfQVZBSUxB'
    'QkxFX1BBVEhTEAISKAokUEFUSF9QUk9CRV9TT1VSQ0VfUlVMRV9PVkVSTEFZX0ZJWEVEEAMSIg'
    'oeUEFUSF9QUk9CRV9TT1VSQ0VfUlVMRV9PVkVSTEFZEAQSJAogUEFUSF9QUk9CRV9TT1VSQ0Vf'
    'UlVOVElNRV9QT0xJQ1kQBRIhCh1QQVRIX1BST0JFX1NPVVJDRV9VTkFWQUlMQUJMRRAG');

@$core.Deprecated('Use pathProbeSampleModeDescriptor instead')
const PathProbeSampleMode$json = {
  '1': 'PathProbeSampleMode',
  '2': [
    {'1': 'PATH_PROBE_SAMPLE_MODE_UNSPECIFIED', '2': 0},
    {'1': 'PATH_PROBE_SAMPLE_MODE_MANUAL', '2': 1},
    {'1': 'PATH_PROBE_SAMPLE_MODE_STARTUP_SELF_TEST', '2': 2},
  ],
};

/// Descriptor for `PathProbeSampleMode`. Decode as a `google.protobuf.EnumDescriptorProto`.
final $typed_data.Uint8List pathProbeSampleModeDescriptor = $convert.base64Decode(
    'ChNQYXRoUHJvYmVTYW1wbGVNb2RlEiYKIlBBVEhfUFJPQkVfU0FNUExFX01PREVfVU5TUEVDSU'
    'ZJRUQQABIhCh1QQVRIX1BST0JFX1NBTVBMRV9NT0RFX01BTlVBTBABEiwKKFBBVEhfUFJPQkVf'
    'U0FNUExFX01PREVfU1RBUlRVUF9TRUxGX1RFU1QQAg==');

@$core.Deprecated('Use activityRequestStateDescriptor instead')
const ActivityRequestState$json = {
  '1': 'ActivityRequestState',
  '2': [
    {'1': 'ACTIVITY_REQUEST_STATE_UNSPECIFIED', '2': 0},
    {'1': 'ACTIVITY_REQUEST_STATE_PENDING', '2': 1},
    {'1': 'ACTIVITY_REQUEST_STATE_COMPLETED', '2': 2},
    {'1': 'ACTIVITY_REQUEST_STATE_CANCELLED', '2': 3},
    {'1': 'ACTIVITY_REQUEST_STATE_EXPIRED', '2': 4},
    {'1': 'ACTIVITY_REQUEST_STATE_FAILED', '2': 5},
  ],
};

/// Descriptor for `ActivityRequestState`. Decode as a `google.protobuf.EnumDescriptorProto`.
final $typed_data.Uint8List activityRequestStateDescriptor = $convert.base64Decode(
    'ChRBY3Rpdml0eVJlcXVlc3RTdGF0ZRImCiJBQ1RJVklUWV9SRVFVRVNUX1NUQVRFX1VOU1BFQ0'
    'lGSUVEEAASIgoeQUNUSVZJVFlfUkVRVUVTVF9TVEFURV9QRU5ESU5HEAESJAogQUNUSVZJVFlf'
    'UkVRVUVTVF9TVEFURV9DT01QTEVURUQQAhIkCiBBQ1RJVklUWV9SRVFVRVNUX1NUQVRFX0NBTk'
    'NFTExFRBADEiIKHkFDVElWSVRZX1JFUVVFU1RfU1RBVEVfRVhQSVJFRBAEEiEKHUFDVElWSVRZ'
    'X1JFUVVFU1RfU1RBVEVfRkFJTEVEEAU=');

@$core.Deprecated('Use settingsDestinationDescriptor instead')
const SettingsDestination$json = {
  '1': 'SettingsDestination',
  '2': [
    {'1': 'SETTINGS_DESTINATION_UNSPECIFIED', '2': 0},
    {'1': 'SETTINGS_DESTINATION_APPLICATION_DETAILS', '2': 1},
    {'1': 'SETTINGS_DESTINATION_GENERAL', '2': 2},
    {'1': 'SETTINGS_DESTINATION_BATTERY_OPTIMIZATION', '2': 3},
  ],
};

/// Descriptor for `SettingsDestination`. Decode as a `google.protobuf.EnumDescriptorProto`.
final $typed_data.Uint8List settingsDestinationDescriptor = $convert.base64Decode(
    'ChNTZXR0aW5nc0Rlc3RpbmF0aW9uEiQKIFNFVFRJTkdTX0RFU1RJTkFUSU9OX1VOU1BFQ0lGSU'
    'VEEAASLAooU0VUVElOR1NfREVTVElOQVRJT05fQVBQTElDQVRJT05fREVUQUlMUxABEiAKHFNF'
    'VFRJTkdTX0RFU1RJTkFUSU9OX0dFTkVSQUwQAhItCilTRVRUSU5HU19ERVNUSU5BVElPTl9CQV'
    'RURVJZX09QVElNSVpBVElPThAD');

@$core.Deprecated('Use compileSummaryDescriptor instead')
const CompileSummary$json = {
  '1': 'CompileSummary',
  '2': [
    {'1': 'target', '3': 1, '4': 1, '5': 9, '10': 'target'},
    {'1': 'config_hash', '3': 2, '4': 1, '5': 9, '10': 'configHash'},
    {'1': 'config_format', '3': 3, '4': 1, '5': 9, '10': 'configFormat'},
    {
      '1': 'generated_unix_seconds',
      '3': 4,
      '4': 1,
      '5': 3,
      '10': 'generatedUnixSeconds'
    },
    {'1': 'warning_count', '3': 5, '4': 1, '5': 13, '10': 'warningCount'},
    {'1': 'last_error', '3': 6, '4': 1, '5': 9, '10': 'lastError'},
    {
      '1': 'updated_unix_seconds',
      '3': 7,
      '4': 1,
      '5': 3,
      '10': 'updatedUnixSeconds'
    },
  ],
};

/// Descriptor for `CompileSummary`. Decode as a `google.protobuf.DescriptorProto`.
final $typed_data.Uint8List compileSummaryDescriptor = $convert.base64Decode(
    'Cg5Db21waWxlU3VtbWFyeRIWCgZ0YXJnZXQYASABKAlSBnRhcmdldBIfCgtjb25maWdfaGFzaB'
    'gCIAEoCVIKY29uZmlnSGFzaBIjCg1jb25maWdfZm9ybWF0GAMgASgJUgxjb25maWdGb3JtYXQS'
    'NAoWZ2VuZXJhdGVkX3VuaXhfc2Vjb25kcxgEIAEoA1IUZ2VuZXJhdGVkVW5peFNlY29uZHMSIw'
    'oNd2FybmluZ19jb3VudBgFIAEoDVIMd2FybmluZ0NvdW50Eh0KCmxhc3RfZXJyb3IYBiABKAlS'
    'CWxhc3RFcnJvchIwChR1cGRhdGVkX3VuaXhfc2Vjb25kcxgHIAEoA1ISdXBkYXRlZFVuaXhTZW'
    'NvbmRz');

@$core.Deprecated('Use profileSummaryDescriptor instead')
const ProfileSummary$json = {
  '1': 'ProfileSummary',
  '2': [
    {'1': 'id', '3': 1, '4': 1, '5': 9, '10': 'id'},
    {'1': 'source_name', '3': 2, '4': 1, '5': 9, '10': 'sourceName'},
    {'1': 'engine', '3': 3, '4': 1, '5': 9, '10': 'engine'},
    {'1': 'config_hash', '3': 4, '4': 1, '5': 9, '10': 'configHash'},
    {
      '1': 'imported_unix_seconds',
      '3': 5,
      '4': 1,
      '5': 3,
      '10': 'importedUnixSeconds'
    },
    {
      '1': 'updated_unix_seconds',
      '3': 6,
      '4': 1,
      '5': 3,
      '10': 'updatedUnixSeconds'
    },
    {'1': 'node_count', '3': 7, '4': 1, '5': 13, '10': 'nodeCount'},
    {
      '1': 'proxy_group_count',
      '3': 8,
      '4': 1,
      '5': 13,
      '10': 'proxyGroupCount'
    },
    {'1': 'rule_count', '3': 9, '4': 1, '5': 13, '10': 'ruleCount'},
    {'1': 'warning_count', '3': 10, '4': 1, '5': 13, '10': 'warningCount'},
    {'1': 'active', '3': 11, '4': 1, '5': 8, '10': 'active'},
    {
      '1': 'content_size_bytes',
      '3': 13,
      '4': 1,
      '5': 4,
      '10': 'contentSizeBytes'
    },
    {'1': 'content_sha256', '3': 14, '4': 1, '5': 9, '10': 'contentSha256'},
  ],
  '9': [
    {'1': 12, '2': 13},
  ],
  '10': ['compile_summary'],
};

/// Descriptor for `ProfileSummary`. Decode as a `google.protobuf.DescriptorProto`.
final $typed_data.Uint8List profileSummaryDescriptor = $convert.base64Decode(
    'Cg5Qcm9maWxlU3VtbWFyeRIOCgJpZBgBIAEoCVICaWQSHwoLc291cmNlX25hbWUYAiABKAlSCn'
    'NvdXJjZU5hbWUSFgoGZW5naW5lGAMgASgJUgZlbmdpbmUSHwoLY29uZmlnX2hhc2gYBCABKAlS'
    'CmNvbmZpZ0hhc2gSMgoVaW1wb3J0ZWRfdW5peF9zZWNvbmRzGAUgASgDUhNpbXBvcnRlZFVuaX'
    'hTZWNvbmRzEjAKFHVwZGF0ZWRfdW5peF9zZWNvbmRzGAYgASgDUhJ1cGRhdGVkVW5peFNlY29u'
    'ZHMSHQoKbm9kZV9jb3VudBgHIAEoDVIJbm9kZUNvdW50EioKEXByb3h5X2dyb3VwX2NvdW50GA'
    'ggASgNUg9wcm94eUdyb3VwQ291bnQSHQoKcnVsZV9jb3VudBgJIAEoDVIJcnVsZUNvdW50EiMK'
    'DXdhcm5pbmdfY291bnQYCiABKA1SDHdhcm5pbmdDb3VudBIWCgZhY3RpdmUYCyABKAhSBmFjdG'
    'l2ZRIsChJjb250ZW50X3NpemVfYnl0ZXMYDSABKARSEGNvbnRlbnRTaXplQnl0ZXMSJQoOY29u'
    'dGVudF9zaGEyNTYYDiABKAlSDWNvbnRlbnRTaGEyNTZKBAgMEA1SD2NvbXBpbGVfc3VtbWFyeQ'
    '==');

@$core.Deprecated('Use profileNodeDescriptor instead')
const ProfileNode$json = {
  '1': 'ProfileNode',
  '2': [
    {'1': 'display_name', '3': 1, '4': 1, '5': 9, '10': 'displayName'},
    {'1': 'type', '3': 2, '4': 1, '5': 9, '10': 'type'},
    {'1': 'endpoint_hash', '3': 3, '4': 1, '5': 9, '10': 'endpointHash'},
  ],
};

/// Descriptor for `ProfileNode`. Decode as a `google.protobuf.DescriptorProto`.
final $typed_data.Uint8List profileNodeDescriptor = $convert.base64Decode(
    'CgtQcm9maWxlTm9kZRIhCgxkaXNwbGF5X25hbWUYASABKAlSC2Rpc3BsYXlOYW1lEhIKBHR5cG'
    'UYAiABKAlSBHR5cGUSIwoNZW5kcG9pbnRfaGFzaBgDIAEoCVIMZW5kcG9pbnRIYXNo');

@$core.Deprecated('Use profileProxyGroupDescriptor instead')
const ProfileProxyGroup$json = {
  '1': 'ProfileProxyGroup',
  '2': [
    {'1': 'name', '3': 1, '4': 1, '5': 9, '10': 'name'},
    {'1': 'type', '3': 2, '4': 1, '5': 9, '10': 'type'},
    {'1': 'proxies', '3': 3, '4': 3, '5': 9, '10': 'proxies'},
    {'1': 'default_selected', '3': 4, '4': 1, '5': 9, '10': 'defaultSelected'},
  ],
};

/// Descriptor for `ProfileProxyGroup`. Decode as a `google.protobuf.DescriptorProto`.
final $typed_data.Uint8List profileProxyGroupDescriptor = $convert.base64Decode(
    'ChFQcm9maWxlUHJveHlHcm91cBISCgRuYW1lGAEgASgJUgRuYW1lEhIKBHR5cGUYAiABKAlSBH'
    'R5cGUSGAoHcHJveGllcxgDIAMoCVIHcHJveGllcxIpChBkZWZhdWx0X3NlbGVjdGVkGAQgASgJ'
    'Ug9kZWZhdWx0U2VsZWN0ZWQ=');

@$core.Deprecated('Use profileRouteRuleDescriptor instead')
const ProfileRouteRule$json = {
  '1': 'ProfileRouteRule',
  '2': [
    {'1': 'raw', '3': 1, '4': 1, '5': 9, '10': 'raw'},
    {'1': 'kind', '3': 2, '4': 1, '5': 9, '10': 'kind'},
    {'1': 'target', '3': 3, '4': 1, '5': 9, '10': 'target'},
    {'1': 'policy', '3': 4, '4': 1, '5': 9, '10': 'policy'},
  ],
};

/// Descriptor for `ProfileRouteRule`. Decode as a `google.protobuf.DescriptorProto`.
final $typed_data.Uint8List profileRouteRuleDescriptor = $convert.base64Decode(
    'ChBQcm9maWxlUm91dGVSdWxlEhAKA3JhdxgBIAEoCVIDcmF3EhIKBGtpbmQYAiABKAlSBGtpbm'
    'QSFgoGdGFyZ2V0GAMgASgJUgZ0YXJnZXQSFgoGcG9saWN5GAQgASgJUgZwb2xpY3k=');

@$core.Deprecated('Use profileDescriptor instead')
const Profile$json = {
  '1': 'Profile',
  '2': [
    {'1': 'id', '3': 1, '4': 1, '5': 9, '10': 'id'},
    {'1': 'source_name', '3': 2, '4': 1, '5': 9, '10': 'sourceName'},
    {'1': 'config_hash', '3': 3, '4': 1, '5': 9, '10': 'configHash'},
    {'1': 'engine', '3': 4, '4': 1, '5': 9, '10': 'engine'},
    {
      '1': 'nodes',
      '3': 5,
      '4': 3,
      '5': 11,
      '6': '.netpilot.v1.ProfileNode',
      '10': 'nodes'
    },
    {
      '1': 'proxy_groups',
      '3': 6,
      '4': 3,
      '5': 11,
      '6': '.netpilot.v1.ProfileProxyGroup',
      '10': 'proxyGroups'
    },
    {
      '1': 'rules',
      '3': 7,
      '4': 3,
      '5': 11,
      '6': '.netpilot.v1.ProfileRouteRule',
      '10': 'rules'
    },
    {'1': 'warnings', '3': 8, '4': 3, '5': 9, '10': 'warnings'},
    {
      '1': 'content_size_bytes',
      '3': 9,
      '4': 1,
      '5': 4,
      '10': 'contentSizeBytes'
    },
    {'1': 'content_sha256', '3': 10, '4': 1, '5': 9, '10': 'contentSha256'},
  ],
};

/// Descriptor for `Profile`. Decode as a `google.protobuf.DescriptorProto`.
final $typed_data.Uint8List profileDescriptor = $convert.base64Decode(
    'CgdQcm9maWxlEg4KAmlkGAEgASgJUgJpZBIfCgtzb3VyY2VfbmFtZRgCIAEoCVIKc291cmNlTm'
    'FtZRIfCgtjb25maWdfaGFzaBgDIAEoCVIKY29uZmlnSGFzaBIWCgZlbmdpbmUYBCABKAlSBmVu'
    'Z2luZRIuCgVub2RlcxgFIAMoCzIYLm5ldHBpbG90LnYxLlByb2ZpbGVOb2RlUgVub2RlcxJBCg'
    'xwcm94eV9ncm91cHMYBiADKAsyHi5uZXRwaWxvdC52MS5Qcm9maWxlUHJveHlHcm91cFILcHJv'
    'eHlHcm91cHMSMwoFcnVsZXMYByADKAsyHS5uZXRwaWxvdC52MS5Qcm9maWxlUm91dGVSdWxlUg'
    'VydWxlcxIaCgh3YXJuaW5ncxgIIAMoCVIId2FybmluZ3MSLAoSY29udGVudF9zaXplX2J5dGVz'
    'GAkgASgEUhBjb250ZW50U2l6ZUJ5dGVzEiUKDmNvbnRlbnRfc2hhMjU2GAogASgJUg1jb250ZW'
    '50U2hhMjU2');

@$core.Deprecated('Use profileRecordDescriptor instead')
const ProfileRecord$json = {
  '1': 'ProfileRecord',
  '2': [
    {
      '1': 'profile',
      '3': 1,
      '4': 1,
      '5': 11,
      '6': '.netpilot.v1.Profile',
      '10': 'profile'
    },
    {
      '1': 'updated_unix_seconds',
      '3': 3,
      '4': 1,
      '5': 3,
      '10': 'updatedUnixSeconds'
    },
    {
      '1': 'compile_summary',
      '3': 4,
      '4': 1,
      '5': 11,
      '6': '.netpilot.v1.CompileSummary',
      '9': 0,
      '10': 'compileSummary',
      '17': true
    },
    {'1': 'active', '3': 5, '4': 1, '5': 8, '10': 'active'},
  ],
  '8': [
    {'1': '_compile_summary'},
  ],
  '9': [
    {'1': 2, '2': 3},
  ],
  '10': ['content'],
};

/// Descriptor for `ProfileRecord`. Decode as a `google.protobuf.DescriptorProto`.
final $typed_data.Uint8List profileRecordDescriptor = $convert.base64Decode(
    'Cg1Qcm9maWxlUmVjb3JkEi4KB3Byb2ZpbGUYASABKAsyFC5uZXRwaWxvdC52MS5Qcm9maWxlUg'
    'dwcm9maWxlEjAKFHVwZGF0ZWRfdW5peF9zZWNvbmRzGAMgASgDUhJ1cGRhdGVkVW5peFNlY29u'
    'ZHMSSQoPY29tcGlsZV9zdW1tYXJ5GAQgASgLMhsubmV0cGlsb3QudjEuQ29tcGlsZVN1bW1hcn'
    'lIAFIOY29tcGlsZVN1bW1hcnmIAQESFgoGYWN0aXZlGAUgASgIUgZhY3RpdmVCEgoQX2NvbXBp'
    'bGVfc3VtbWFyeUoECAIQA1IHY29udGVudA==');

@$core.Deprecated('Use profileContentDescriptorDescriptor instead')
const ProfileContentDescriptor$json = {
  '1': 'ProfileContentDescriptor',
  '2': [
    {
      '1': 'content_size_bytes',
      '3': 1,
      '4': 1,
      '5': 4,
      '9': 0,
      '10': 'contentSizeBytes',
      '17': true
    },
    {
      '1': 'content_sha256',
      '3': 2,
      '4': 1,
      '5': 9,
      '9': 1,
      '10': 'contentSha256',
      '17': true
    },
  ],
  '8': [
    {'1': '_content_size_bytes'},
    {'1': '_content_sha256'},
  ],
};

/// Descriptor for `ProfileContentDescriptor`. Decode as a `google.protobuf.DescriptorProto`.
final $typed_data.Uint8List profileContentDescriptorDescriptor = $convert.base64Decode(
    'ChhQcm9maWxlQ29udGVudERlc2NyaXB0b3ISMQoSY29udGVudF9zaXplX2J5dGVzGAEgASgESA'
    'BSEGNvbnRlbnRTaXplQnl0ZXOIAQESKgoOY29udGVudF9zaGEyNTYYAiABKAlIAVINY29udGVu'
    'dFNoYTI1NogBAUIVChNfY29udGVudF9zaXplX2J5dGVzQhEKD19jb250ZW50X3NoYTI1Ng==');

@$core.Deprecated('Use profileContentLeaseDescriptor instead')
const ProfileContentLease$json = {
  '1': 'ProfileContentLease',
  '2': [
    {
      '1': 'opaque_token',
      '3': 1,
      '4': 1,
      '5': 9,
      '9': 0,
      '10': 'opaqueToken',
      '17': true
    },
    {
      '1': 'descriptor',
      '3': 2,
      '4': 1,
      '5': 11,
      '6': '.netpilot.v1.ProfileContentDescriptor',
      '10': 'descriptor'
    },
    {
      '1': 'created_unix_ms',
      '3': 3,
      '4': 1,
      '5': 3,
      '9': 1,
      '10': 'createdUnixMs',
      '17': true
    },
    {
      '1': 'expires_unix_ms',
      '3': 4,
      '4': 1,
      '5': 3,
      '9': 2,
      '10': 'expiresUnixMs',
      '17': true
    },
  ],
  '8': [
    {'1': '_opaque_token'},
    {'1': '_created_unix_ms'},
    {'1': '_expires_unix_ms'},
  ],
};

/// Descriptor for `ProfileContentLease`. Decode as a `google.protobuf.DescriptorProto`.
final $typed_data.Uint8List profileContentLeaseDescriptor = $convert.base64Decode(
    'ChNQcm9maWxlQ29udGVudExlYXNlEiYKDG9wYXF1ZV90b2tlbhgBIAEoCUgAUgtvcGFxdWVUb2'
    'tlbogBARJFCgpkZXNjcmlwdG9yGAIgASgLMiUubmV0cGlsb3QudjEuUHJvZmlsZUNvbnRlbnRE'
    'ZXNjcmlwdG9yUgpkZXNjcmlwdG9yEisKD2NyZWF0ZWRfdW5peF9tcxgDIAEoA0gBUg1jcmVhdG'
    'VkVW5peE1ziAEBEisKD2V4cGlyZXNfdW5peF9tcxgEIAEoA0gCUg1leHBpcmVzVW5peE1ziAEB'
    'Qg8KDV9vcGFxdWVfdG9rZW5CEgoQX2NyZWF0ZWRfdW5peF9tc0ISChBfZXhwaXJlc191bml4X2'
    '1z');

@$core.Deprecated('Use importProfileRequestDescriptor instead')
const ImportProfileRequest$json = {
  '1': 'ImportProfileRequest',
  '2': [
    {'1': 'source_name', '3': 1, '4': 1, '5': 9, '10': 'sourceName'},
    {
      '1': 'content_descriptor',
      '3': 3,
      '4': 1,
      '5': 11,
      '6': '.netpilot.v1.ProfileContentDescriptor',
      '10': 'contentDescriptor'
    },
  ],
  '9': [
    {'1': 2, '2': 3},
  ],
  '10': ['content'],
};

/// Descriptor for `ImportProfileRequest`. Decode as a `google.protobuf.DescriptorProto`.
final $typed_data.Uint8List importProfileRequestDescriptor = $convert.base64Decode(
    'ChRJbXBvcnRQcm9maWxlUmVxdWVzdBIfCgtzb3VyY2VfbmFtZRgBIAEoCVIKc291cmNlTmFtZR'
    'JUChJjb250ZW50X2Rlc2NyaXB0b3IYAyABKAsyJS5uZXRwaWxvdC52MS5Qcm9maWxlQ29udGVu'
    'dERlc2NyaXB0b3JSEWNvbnRlbnREZXNjcmlwdG9ySgQIAhADUgdjb250ZW50');

@$core.Deprecated('Use importProfileResponseDescriptor instead')
const ImportProfileResponse$json = {
  '1': 'ImportProfileResponse',
  '2': [
    {
      '1': 'profile',
      '3': 1,
      '4': 1,
      '5': 11,
      '6': '.netpilot.v1.Profile',
      '10': 'profile'
    },
  ],
};

/// Descriptor for `ImportProfileResponse`. Decode as a `google.protobuf.DescriptorProto`.
final $typed_data.Uint8List importProfileResponseDescriptor = $convert.base64Decode(
    'ChVJbXBvcnRQcm9maWxlUmVzcG9uc2USLgoHcHJvZmlsZRgBIAEoCzIULm5ldHBpbG90LnYxLl'
    'Byb2ZpbGVSB3Byb2ZpbGU=');

@$core.Deprecated('Use saveProfileRequestDescriptor instead')
const SaveProfileRequest$json = {
  '1': 'SaveProfileRequest',
  '2': [
    {'1': 'source_name', '3': 1, '4': 1, '5': 9, '10': 'sourceName'},
    {
      '1': 'profile_id',
      '3': 3,
      '4': 1,
      '5': 9,
      '9': 0,
      '10': 'profileId',
      '17': true
    },
    {
      '1': 'content_descriptor',
      '3': 4,
      '4': 1,
      '5': 11,
      '6': '.netpilot.v1.ProfileContentDescriptor',
      '10': 'contentDescriptor'
    },
    {
      '1': 'expected_profile_content_sha256',
      '3': 5,
      '4': 1,
      '5': 9,
      '9': 1,
      '10': 'expectedProfileContentSha256',
      '17': true
    },
    {
      '1': 'initial_routing_policy',
      '3': 6,
      '4': 1,
      '5': 11,
      '6': '.netpilot.v1.InitialRoutingPolicySelection',
      '10': 'initialRoutingPolicy'
    },
    {
      '1': 'routing_policy_reconcile',
      '3': 7,
      '4': 1,
      '5': 11,
      '6': '.netpilot.v1.RoutingPolicyReconcileDecision',
      '10': 'routingPolicyReconcile'
    },
  ],
  '8': [
    {'1': '_profile_id'},
    {'1': '_expected_profile_content_sha256'},
  ],
  '9': [
    {'1': 2, '2': 3},
  ],
  '10': ['content'],
};

/// Descriptor for `SaveProfileRequest`. Decode as a `google.protobuf.DescriptorProto`.
final $typed_data.Uint8List saveProfileRequestDescriptor = $convert.base64Decode(
    'ChJTYXZlUHJvZmlsZVJlcXVlc3QSHwoLc291cmNlX25hbWUYASABKAlSCnNvdXJjZU5hbWUSIg'
    'oKcHJvZmlsZV9pZBgDIAEoCUgAUglwcm9maWxlSWSIAQESVAoSY29udGVudF9kZXNjcmlwdG9y'
    'GAQgASgLMiUubmV0cGlsb3QudjEuUHJvZmlsZUNvbnRlbnREZXNjcmlwdG9yUhFjb250ZW50RG'
    'VzY3JpcHRvchJKCh9leHBlY3RlZF9wcm9maWxlX2NvbnRlbnRfc2hhMjU2GAUgASgJSAFSHGV4'
    'cGVjdGVkUHJvZmlsZUNvbnRlbnRTaGEyNTaIAQESYAoWaW5pdGlhbF9yb3V0aW5nX3BvbGljeR'
    'gGIAEoCzIqLm5ldHBpbG90LnYxLkluaXRpYWxSb3V0aW5nUG9saWN5U2VsZWN0aW9uUhRpbml0'
    'aWFsUm91dGluZ1BvbGljeRJlChhyb3V0aW5nX3BvbGljeV9yZWNvbmNpbGUYByABKAsyKy5uZX'
    'RwaWxvdC52MS5Sb3V0aW5nUG9saWN5UmVjb25jaWxlRGVjaXNpb25SFnJvdXRpbmdQb2xpY3lS'
    'ZWNvbmNpbGVCDQoLX3Byb2ZpbGVfaWRCIgogX2V4cGVjdGVkX3Byb2ZpbGVfY29udGVudF9zaG'
    'EyNTZKBAgCEANSB2NvbnRlbnQ=');

@$core.Deprecated('Use saveProfileResponseDescriptor instead')
const SaveProfileResponse$json = {
  '1': 'SaveProfileResponse',
  '2': [
    {'1': 'profile_id', '3': 1, '4': 1, '5': 9, '10': 'profileId'},
    {
      '1': 'mutation',
      '3': 2,
      '4': 1,
      '5': 11,
      '6': '.netpilot.v1.MutationReceipt',
      '10': 'mutation'
    },
  ],
};

/// Descriptor for `SaveProfileResponse`. Decode as a `google.protobuf.DescriptorProto`.
final $typed_data.Uint8List saveProfileResponseDescriptor = $convert.base64Decode(
    'ChNTYXZlUHJvZmlsZVJlc3BvbnNlEh0KCnByb2ZpbGVfaWQYASABKAlSCXByb2ZpbGVJZBI4Cg'
    'htdXRhdGlvbhgCIAEoCzIcLm5ldHBpbG90LnYxLk11dGF0aW9uUmVjZWlwdFIIbXV0YXRpb24=');

@$core.Deprecated('Use listProfilesRequestDescriptor instead')
const ListProfilesRequest$json = {
  '1': 'ListProfilesRequest',
  '2': [
    {'1': 'page_size', '3': 1, '4': 1, '5': 13, '10': 'pageSize'},
    {'1': 'page_token', '3': 2, '4': 1, '5': 9, '10': 'pageToken'},
    {
      '1': 'minimum_state_version',
      '3': 3,
      '4': 1,
      '5': 11,
      '6': '.netpilot.v1.StateVersion',
      '9': 0,
      '10': 'minimumStateVersion',
      '17': true
    },
  ],
  '8': [
    {'1': '_minimum_state_version'},
  ],
};

/// Descriptor for `ListProfilesRequest`. Decode as a `google.protobuf.DescriptorProto`.
final $typed_data.Uint8List listProfilesRequestDescriptor = $convert.base64Decode(
    'ChNMaXN0UHJvZmlsZXNSZXF1ZXN0EhsKCXBhZ2Vfc2l6ZRgBIAEoDVIIcGFnZVNpemUSHQoKcG'
    'FnZV90b2tlbhgCIAEoCVIJcGFnZVRva2VuElIKFW1pbmltdW1fc3RhdGVfdmVyc2lvbhgDIAEo'
    'CzIZLm5ldHBpbG90LnYxLlN0YXRlVmVyc2lvbkgAUhNtaW5pbXVtU3RhdGVWZXJzaW9uiAEBQh'
    'gKFl9taW5pbXVtX3N0YXRlX3ZlcnNpb24=');

@$core.Deprecated('Use listProfilesResponseDescriptor instead')
const ListProfilesResponse$json = {
  '1': 'ListProfilesResponse',
  '2': [
    {'1': 'active_profile_id', '3': 1, '4': 1, '5': 9, '10': 'activeProfileId'},
    {
      '1': 'profiles',
      '3': 2,
      '4': 3,
      '5': 11,
      '6': '.netpilot.v1.ProfileSummary',
      '10': 'profiles'
    },
    {'1': 'next_page_token', '3': 3, '4': 1, '5': 9, '10': 'nextPageToken'},
    {
      '1': 'state_version',
      '3': 4,
      '4': 1,
      '5': 11,
      '6': '.netpilot.v1.StateVersion',
      '10': 'stateVersion'
    },
  ],
};

/// Descriptor for `ListProfilesResponse`. Decode as a `google.protobuf.DescriptorProto`.
final $typed_data.Uint8List listProfilesResponseDescriptor = $convert.base64Decode(
    'ChRMaXN0UHJvZmlsZXNSZXNwb25zZRIqChFhY3RpdmVfcHJvZmlsZV9pZBgBIAEoCVIPYWN0aX'
    'ZlUHJvZmlsZUlkEjcKCHByb2ZpbGVzGAIgAygLMhsubmV0cGlsb3QudjEuUHJvZmlsZVN1bW1h'
    'cnlSCHByb2ZpbGVzEiYKD25leHRfcGFnZV90b2tlbhgDIAEoCVINbmV4dFBhZ2VUb2tlbhI+Cg'
    '1zdGF0ZV92ZXJzaW9uGAQgASgLMhkubmV0cGlsb3QudjEuU3RhdGVWZXJzaW9uUgxzdGF0ZVZl'
    'cnNpb24=');

@$core.Deprecated('Use getProfileContentRequestDescriptor instead')
const GetProfileContentRequest$json = {
  '1': 'GetProfileContentRequest',
  '2': [
    {'1': 'profile_id', '3': 1, '4': 1, '5': 9, '10': 'profileId'},
    {
      '1': 'expected_content_sha256',
      '3': 2,
      '4': 1,
      '5': 9,
      '10': 'expectedContentSha256'
    },
  ],
};

/// Descriptor for `GetProfileContentRequest`. Decode as a `google.protobuf.DescriptorProto`.
final $typed_data.Uint8List getProfileContentRequestDescriptor = $convert.base64Decode(
    'ChhHZXRQcm9maWxlQ29udGVudFJlcXVlc3QSHQoKcHJvZmlsZV9pZBgBIAEoCVIJcHJvZmlsZU'
    'lkEjYKF2V4cGVjdGVkX2NvbnRlbnRfc2hhMjU2GAIgASgJUhVleHBlY3RlZENvbnRlbnRTaGEy'
    'NTY=');

@$core.Deprecated('Use getProfileContentResponseDescriptor instead')
const GetProfileContentResponse$json = {
  '1': 'GetProfileContentResponse',
  '2': [
    {'1': 'profile_id', '3': 1, '4': 1, '5': 9, '10': 'profileId'},
    {'1': 'content_sha256', '3': 2, '4': 1, '5': 9, '10': 'contentSha256'},
    {
      '1': 'content_size_bytes',
      '3': 3,
      '4': 1,
      '5': 4,
      '10': 'contentSizeBytes'
    },
    {'1': 'content', '3': 4, '4': 1, '5': 9, '10': 'content'},
    {
      '1': 'state_version',
      '3': 5,
      '4': 1,
      '5': 11,
      '6': '.netpilot.v1.StateVersion',
      '10': 'stateVersion'
    },
  ],
};

/// Descriptor for `GetProfileContentResponse`. Decode as a `google.protobuf.DescriptorProto`.
final $typed_data.Uint8List getProfileContentResponseDescriptor = $convert.base64Decode(
    'ChlHZXRQcm9maWxlQ29udGVudFJlc3BvbnNlEh0KCnByb2ZpbGVfaWQYASABKAlSCXByb2ZpbG'
    'VJZBIlCg5jb250ZW50X3NoYTI1NhgCIAEoCVINY29udGVudFNoYTI1NhIsChJjb250ZW50X3Np'
    'emVfYnl0ZXMYAyABKARSEGNvbnRlbnRTaXplQnl0ZXMSGAoHY29udGVudBgEIAEoCVIHY29udG'
    'VudBI+Cg1zdGF0ZV92ZXJzaW9uGAUgASgLMhkubmV0cGlsb3QudjEuU3RhdGVWZXJzaW9uUgxz'
    'dGF0ZVZlcnNpb24=');

@$core.Deprecated('Use getProfileDetailRequestDescriptor instead')
const GetProfileDetailRequest$json = {
  '1': 'GetProfileDetailRequest',
  '2': [
    {'1': 'profile_id', '3': 1, '4': 1, '5': 9, '10': 'profileId'},
    {
      '1': 'expected_content_sha256',
      '3': 2,
      '4': 1,
      '5': 9,
      '10': 'expectedContentSha256'
    },
    {
      '1': 'minimum_state_version',
      '3': 3,
      '4': 1,
      '5': 11,
      '6': '.netpilot.v1.StateVersion',
      '9': 0,
      '10': 'minimumStateVersion',
      '17': true
    },
  ],
  '8': [
    {'1': '_minimum_state_version'},
  ],
};

/// Descriptor for `GetProfileDetailRequest`. Decode as a `google.protobuf.DescriptorProto`.
final $typed_data.Uint8List getProfileDetailRequestDescriptor = $convert.base64Decode(
    'ChdHZXRQcm9maWxlRGV0YWlsUmVxdWVzdBIdCgpwcm9maWxlX2lkGAEgASgJUglwcm9maWxlSW'
    'QSNgoXZXhwZWN0ZWRfY29udGVudF9zaGEyNTYYAiABKAlSFWV4cGVjdGVkQ29udGVudFNoYTI1'
    'NhJSChVtaW5pbXVtX3N0YXRlX3ZlcnNpb24YAyABKAsyGS5uZXRwaWxvdC52MS5TdGF0ZVZlcn'
    'Npb25IAFITbWluaW11bVN0YXRlVmVyc2lvbogBAUIYChZfbWluaW11bV9zdGF0ZV92ZXJzaW9u');

@$core.Deprecated('Use getProfileDetailResponseDescriptor instead')
const GetProfileDetailResponse$json = {
  '1': 'GetProfileDetailResponse',
  '2': [
    {
      '1': 'profile',
      '3': 1,
      '4': 1,
      '5': 11,
      '6': '.netpilot.v1.Profile',
      '10': 'profile'
    },
    {
      '1': 'updated_unix_seconds',
      '3': 2,
      '4': 1,
      '5': 3,
      '10': 'updatedUnixSeconds'
    },
    {
      '1': 'state_version',
      '3': 3,
      '4': 1,
      '5': 11,
      '6': '.netpilot.v1.StateVersion',
      '10': 'stateVersion'
    },
  ],
};

/// Descriptor for `GetProfileDetailResponse`. Decode as a `google.protobuf.DescriptorProto`.
final $typed_data.Uint8List getProfileDetailResponseDescriptor = $convert.base64Decode(
    'ChhHZXRQcm9maWxlRGV0YWlsUmVzcG9uc2USLgoHcHJvZmlsZRgBIAEoCzIULm5ldHBpbG90Ln'
    'YxLlByb2ZpbGVSB3Byb2ZpbGUSMAoUdXBkYXRlZF91bml4X3NlY29uZHMYAiABKANSEnVwZGF0'
    'ZWRVbml4U2Vjb25kcxI+Cg1zdGF0ZV92ZXJzaW9uGAMgASgLMhkubmV0cGlsb3QudjEuU3RhdG'
    'VWZXJzaW9uUgxzdGF0ZVZlcnNpb24=');

@$core.Deprecated('Use beginPutProfileContentRequestDescriptor instead')
const BeginPutProfileContentRequest$json = {
  '1': 'BeginPutProfileContentRequest',
  '2': [
    {
      '1': 'lease',
      '3': 1,
      '4': 1,
      '5': 11,
      '6': '.netpilot.v1.ProfileContentLease',
      '10': 'lease'
    },
  ],
};

/// Descriptor for `BeginPutProfileContentRequest`. Decode as a `google.protobuf.DescriptorProto`.
final $typed_data.Uint8List beginPutProfileContentRequestDescriptor =
    $convert.base64Decode(
        'Ch1CZWdpblB1dFByb2ZpbGVDb250ZW50UmVxdWVzdBI2CgVsZWFzZRgBIAEoCzIgLm5ldHBpbG'
        '90LnYxLlByb2ZpbGVDb250ZW50TGVhc2VSBWxlYXNl');

@$core.Deprecated('Use appendPutProfileContentRequestDescriptor instead')
const AppendPutProfileContentRequest$json = {
  '1': 'AppendPutProfileContentRequest',
  '2': [
    {
      '1': 'lease',
      '3': 1,
      '4': 1,
      '5': 11,
      '6': '.netpilot.v1.ProfileContentLease',
      '10': 'lease'
    },
    {
      '1': 'offset_bytes',
      '3': 2,
      '4': 1,
      '5': 4,
      '9': 0,
      '10': 'offsetBytes',
      '17': true
    },
    {'1': 'chunk', '3': 3, '4': 1, '5': 12, '9': 1, '10': 'chunk', '17': true},
    {
      '1': 'chunk_sha256',
      '3': 4,
      '4': 1,
      '5': 9,
      '9': 2,
      '10': 'chunkSha256',
      '17': true
    },
  ],
  '8': [
    {'1': '_offset_bytes'},
    {'1': '_chunk'},
    {'1': '_chunk_sha256'},
  ],
};

/// Descriptor for `AppendPutProfileContentRequest`. Decode as a `google.protobuf.DescriptorProto`.
final $typed_data.Uint8List appendPutProfileContentRequestDescriptor = $convert.base64Decode(
    'Ch5BcHBlbmRQdXRQcm9maWxlQ29udGVudFJlcXVlc3QSNgoFbGVhc2UYASABKAsyIC5uZXRwaW'
    'xvdC52MS5Qcm9maWxlQ29udGVudExlYXNlUgVsZWFzZRImCgxvZmZzZXRfYnl0ZXMYAiABKARI'
    'AFILb2Zmc2V0Qnl0ZXOIAQESGQoFY2h1bmsYAyABKAxIAVIFY2h1bmuIAQESJgoMY2h1bmtfc2'
    'hhMjU2GAQgASgJSAJSC2NodW5rU2hhMjU2iAEBQg8KDV9vZmZzZXRfYnl0ZXNCCAoGX2NodW5r'
    'Qg8KDV9jaHVua19zaGEyNTY=');

@$core.Deprecated('Use queryPutProfileContentRequestDescriptor instead')
const QueryPutProfileContentRequest$json = {
  '1': 'QueryPutProfileContentRequest',
  '2': [
    {
      '1': 'lease',
      '3': 1,
      '4': 1,
      '5': 11,
      '6': '.netpilot.v1.ProfileContentLease',
      '10': 'lease'
    },
  ],
};

/// Descriptor for `QueryPutProfileContentRequest`. Decode as a `google.protobuf.DescriptorProto`.
final $typed_data.Uint8List queryPutProfileContentRequestDescriptor =
    $convert.base64Decode(
        'Ch1RdWVyeVB1dFByb2ZpbGVDb250ZW50UmVxdWVzdBI2CgVsZWFzZRgBIAEoCzIgLm5ldHBpbG'
        '90LnYxLlByb2ZpbGVDb250ZW50TGVhc2VSBWxlYXNl');

@$core.Deprecated('Use finalizePutProfileContentRequestDescriptor instead')
const FinalizePutProfileContentRequest$json = {
  '1': 'FinalizePutProfileContentRequest',
  '2': [
    {
      '1': 'lease',
      '3': 1,
      '4': 1,
      '5': 11,
      '6': '.netpilot.v1.ProfileContentLease',
      '10': 'lease'
    },
  ],
};

/// Descriptor for `FinalizePutProfileContentRequest`. Decode as a `google.protobuf.DescriptorProto`.
final $typed_data.Uint8List finalizePutProfileContentRequestDescriptor =
    $convert.base64Decode(
        'CiBGaW5hbGl6ZVB1dFByb2ZpbGVDb250ZW50UmVxdWVzdBI2CgVsZWFzZRgBIAEoCzIgLm5ldH'
        'BpbG90LnYxLlByb2ZpbGVDb250ZW50TGVhc2VSBWxlYXNl');

@$core.Deprecated('Use releasePutProfileContentRequestDescriptor instead')
const ReleasePutProfileContentRequest$json = {
  '1': 'ReleasePutProfileContentRequest',
  '2': [
    {
      '1': 'lease',
      '3': 1,
      '4': 1,
      '5': 11,
      '6': '.netpilot.v1.ProfileContentLease',
      '10': 'lease'
    },
  ],
};

/// Descriptor for `ReleasePutProfileContentRequest`. Decode as a `google.protobuf.DescriptorProto`.
final $typed_data.Uint8List releasePutProfileContentRequestDescriptor =
    $convert.base64Decode(
        'Ch9SZWxlYXNlUHV0UHJvZmlsZUNvbnRlbnRSZXF1ZXN0EjYKBWxlYXNlGAEgASgLMiAubmV0cG'
        'lsb3QudjEuUHJvZmlsZUNvbnRlbnRMZWFzZVIFbGVhc2U=');

@$core.Deprecated('Use putProfileContentRequestDescriptor instead')
const PutProfileContentRequest$json = {
  '1': 'PutProfileContentRequest',
  '2': [
    {
      '1': 'begin',
      '3': 1,
      '4': 1,
      '5': 11,
      '6': '.netpilot.v1.BeginPutProfileContentRequest',
      '9': 0,
      '10': 'begin'
    },
    {
      '1': 'append',
      '3': 2,
      '4': 1,
      '5': 11,
      '6': '.netpilot.v1.AppendPutProfileContentRequest',
      '9': 0,
      '10': 'append'
    },
    {
      '1': 'query',
      '3': 3,
      '4': 1,
      '5': 11,
      '6': '.netpilot.v1.QueryPutProfileContentRequest',
      '9': 0,
      '10': 'query'
    },
    {
      '1': 'finalize',
      '3': 4,
      '4': 1,
      '5': 11,
      '6': '.netpilot.v1.FinalizePutProfileContentRequest',
      '9': 0,
      '10': 'finalize'
    },
    {
      '1': 'release',
      '3': 5,
      '4': 1,
      '5': 11,
      '6': '.netpilot.v1.ReleasePutProfileContentRequest',
      '9': 0,
      '10': 'release'
    },
  ],
  '8': [
    {'1': 'action'},
  ],
};

/// Descriptor for `PutProfileContentRequest`. Decode as a `google.protobuf.DescriptorProto`.
final $typed_data.Uint8List putProfileContentRequestDescriptor = $convert.base64Decode(
    'ChhQdXRQcm9maWxlQ29udGVudFJlcXVlc3QSQgoFYmVnaW4YASABKAsyKi5uZXRwaWxvdC52MS'
    '5CZWdpblB1dFByb2ZpbGVDb250ZW50UmVxdWVzdEgAUgViZWdpbhJFCgZhcHBlbmQYAiABKAsy'
    'Ky5uZXRwaWxvdC52MS5BcHBlbmRQdXRQcm9maWxlQ29udGVudFJlcXVlc3RIAFIGYXBwZW5kEk'
    'IKBXF1ZXJ5GAMgASgLMioubmV0cGlsb3QudjEuUXVlcnlQdXRQcm9maWxlQ29udGVudFJlcXVl'
    'c3RIAFIFcXVlcnkSSwoIZmluYWxpemUYBCABKAsyLS5uZXRwaWxvdC52MS5GaW5hbGl6ZVB1dF'
    'Byb2ZpbGVDb250ZW50UmVxdWVzdEgAUghmaW5hbGl6ZRJICgdyZWxlYXNlGAUgASgLMiwubmV0'
    'cGlsb3QudjEuUmVsZWFzZVB1dFByb2ZpbGVDb250ZW50UmVxdWVzdEgAUgdyZWxlYXNlQggKBm'
    'FjdGlvbg==');

@$core.Deprecated('Use putProfileContentResponseDescriptor instead')
const PutProfileContentResponse$json = {
  '1': 'PutProfileContentResponse',
  '2': [
    {
      '1': 'lease',
      '3': 1,
      '4': 1,
      '5': 11,
      '6': '.netpilot.v1.ProfileContentLease',
      '10': 'lease'
    },
    {
      '1': 'state',
      '3': 2,
      '4': 1,
      '5': 14,
      '6': '.netpilot.v1.PutProfileContentState',
      '9': 0,
      '10': 'state',
      '17': true
    },
    {
      '1': 'bytes_received',
      '3': 3,
      '4': 1,
      '5': 4,
      '9': 1,
      '10': 'bytesReceived',
      '17': true
    },
    {
      '1': 'replayed',
      '3': 4,
      '4': 1,
      '5': 8,
      '9': 2,
      '10': 'replayed',
      '17': true
    },
  ],
  '8': [
    {'1': '_state'},
    {'1': '_bytes_received'},
    {'1': '_replayed'},
  ],
};

/// Descriptor for `PutProfileContentResponse`. Decode as a `google.protobuf.DescriptorProto`.
final $typed_data.Uint8List putProfileContentResponseDescriptor = $convert.base64Decode(
    'ChlQdXRQcm9maWxlQ29udGVudFJlc3BvbnNlEjYKBWxlYXNlGAEgASgLMiAubmV0cGlsb3Qudj'
    'EuUHJvZmlsZUNvbnRlbnRMZWFzZVIFbGVhc2USPgoFc3RhdGUYAiABKA4yIy5uZXRwaWxvdC52'
    'MS5QdXRQcm9maWxlQ29udGVudFN0YXRlSABSBXN0YXRliAEBEioKDmJ5dGVzX3JlY2VpdmVkGA'
    'MgASgESAFSDWJ5dGVzUmVjZWl2ZWSIAQESHwoIcmVwbGF5ZWQYBCABKAhIAlIIcmVwbGF5ZWSI'
    'AQFCCAoGX3N0YXRlQhEKD19ieXRlc19yZWNlaXZlZEILCglfcmVwbGF5ZWQ=');

@$core.Deprecated('Use activateProfileRequestDescriptor instead')
const ActivateProfileRequest$json = {
  '1': 'ActivateProfileRequest',
  '2': [
    {'1': 'profile_id', '3': 1, '4': 1, '5': 9, '10': 'profileId'},
  ],
};

/// Descriptor for `ActivateProfileRequest`. Decode as a `google.protobuf.DescriptorProto`.
final $typed_data.Uint8List activateProfileRequestDescriptor =
    $convert.base64Decode(
        'ChZBY3RpdmF0ZVByb2ZpbGVSZXF1ZXN0Eh0KCnByb2ZpbGVfaWQYASABKAlSCXByb2ZpbGVJZA'
        '==');

@$core.Deprecated('Use activateProfileResponseDescriptor instead')
const ActivateProfileResponse$json = {
  '1': 'ActivateProfileResponse',
  '2': [
    {'1': 'profile_id', '3': 1, '4': 1, '5': 9, '10': 'profileId'},
    {
      '1': 'mutation',
      '3': 2,
      '4': 1,
      '5': 11,
      '6': '.netpilot.v1.MutationReceipt',
      '10': 'mutation'
    },
  ],
};

/// Descriptor for `ActivateProfileResponse`. Decode as a `google.protobuf.DescriptorProto`.
final $typed_data.Uint8List activateProfileResponseDescriptor = $convert.base64Decode(
    'ChdBY3RpdmF0ZVByb2ZpbGVSZXNwb25zZRIdCgpwcm9maWxlX2lkGAEgASgJUglwcm9maWxlSW'
    'QSOAoIbXV0YXRpb24YAiABKAsyHC5uZXRwaWxvdC52MS5NdXRhdGlvblJlY2VpcHRSCG11dGF0'
    'aW9u');

@$core.Deprecated('Use profileCatalogMutationOwnerDescriptor instead')
const ProfileCatalogMutationOwner$json = {
  '1': 'ProfileCatalogMutationOwner',
  '2': [
    {
      '1': 'catalog_state_version',
      '3': 1,
      '4': 1,
      '5': 11,
      '6': '.netpilot.v1.StateVersion',
      '10': 'catalogStateVersion'
    },
    {
      '1': 'catalog_active_profile_id',
      '3': 2,
      '4': 1,
      '5': 9,
      '10': 'catalogActiveProfileId'
    },
    {
      '1': 'summary',
      '3': 3,
      '4': 1,
      '5': 11,
      '6': '.netpilot.v1.ProfileSummary',
      '10': 'summary'
    },
  ],
};

/// Descriptor for `ProfileCatalogMutationOwner`. Decode as a `google.protobuf.DescriptorProto`.
final $typed_data.Uint8List profileCatalogMutationOwnerDescriptor = $convert.base64Decode(
    'ChtQcm9maWxlQ2F0YWxvZ011dGF0aW9uT3duZXISTQoVY2F0YWxvZ19zdGF0ZV92ZXJzaW9uGA'
    'EgASgLMhkubmV0cGlsb3QudjEuU3RhdGVWZXJzaW9uUhNjYXRhbG9nU3RhdGVWZXJzaW9uEjkK'
    'GWNhdGFsb2dfYWN0aXZlX3Byb2ZpbGVfaWQYAiABKAlSFmNhdGFsb2dBY3RpdmVQcm9maWxlSW'
    'QSNQoHc3VtbWFyeRgDIAEoCzIbLm5ldHBpbG90LnYxLlByb2ZpbGVTdW1tYXJ5UgdzdW1tYXJ5');

@$core.Deprecated('Use renameProfileRequestDescriptor instead')
const RenameProfileRequest$json = {
  '1': 'RenameProfileRequest',
  '2': [
    {'1': 'profile_id', '3': 1, '4': 1, '5': 9, '10': 'profileId'},
    {'1': 'source_name', '3': 2, '4': 1, '5': 9, '10': 'sourceName'},
    {
      '1': 'owner',
      '3': 3,
      '4': 1,
      '5': 11,
      '6': '.netpilot.v1.ProfileCatalogMutationOwner',
      '10': 'owner'
    },
  ],
};

/// Descriptor for `RenameProfileRequest`. Decode as a `google.protobuf.DescriptorProto`.
final $typed_data.Uint8List renameProfileRequestDescriptor = $convert.base64Decode(
    'ChRSZW5hbWVQcm9maWxlUmVxdWVzdBIdCgpwcm9maWxlX2lkGAEgASgJUglwcm9maWxlSWQSHw'
    'oLc291cmNlX25hbWUYAiABKAlSCnNvdXJjZU5hbWUSPgoFb3duZXIYAyABKAsyKC5uZXRwaWxv'
    'dC52MS5Qcm9maWxlQ2F0YWxvZ011dGF0aW9uT3duZXJSBW93bmVy');

@$core.Deprecated('Use renameProfileResponseDescriptor instead')
const RenameProfileResponse$json = {
  '1': 'RenameProfileResponse',
  '2': [
    {'1': 'profile_id', '3': 1, '4': 1, '5': 9, '10': 'profileId'},
    {
      '1': 'mutation',
      '3': 2,
      '4': 1,
      '5': 11,
      '6': '.netpilot.v1.MutationReceipt',
      '10': 'mutation'
    },
  ],
};

/// Descriptor for `RenameProfileResponse`. Decode as a `google.protobuf.DescriptorProto`.
final $typed_data.Uint8List renameProfileResponseDescriptor = $convert.base64Decode(
    'ChVSZW5hbWVQcm9maWxlUmVzcG9uc2USHQoKcHJvZmlsZV9pZBgBIAEoCVIJcHJvZmlsZUlkEj'
    'gKCG11dGF0aW9uGAIgASgLMhwubmV0cGlsb3QudjEuTXV0YXRpb25SZWNlaXB0UghtdXRhdGlv'
    'bg==');

@$core.Deprecated('Use deleteProfileRequestDescriptor instead')
const DeleteProfileRequest$json = {
  '1': 'DeleteProfileRequest',
  '2': [
    {'1': 'profile_id', '3': 1, '4': 1, '5': 9, '10': 'profileId'},
    {
      '1': 'owner',
      '3': 2,
      '4': 1,
      '5': 11,
      '6': '.netpilot.v1.ProfileCatalogMutationOwner',
      '10': 'owner'
    },
  ],
};

/// Descriptor for `DeleteProfileRequest`. Decode as a `google.protobuf.DescriptorProto`.
final $typed_data.Uint8List deleteProfileRequestDescriptor = $convert.base64Decode(
    'ChREZWxldGVQcm9maWxlUmVxdWVzdBIdCgpwcm9maWxlX2lkGAEgASgJUglwcm9maWxlSWQSPg'
    'oFb3duZXIYAiABKAsyKC5uZXRwaWxvdC52MS5Qcm9maWxlQ2F0YWxvZ011dGF0aW9uT3duZXJS'
    'BW93bmVy');

@$core.Deprecated('Use deleteProfileResponseDescriptor instead')
const DeleteProfileResponse$json = {
  '1': 'DeleteProfileResponse',
  '2': [
    {'1': 'profile_id', '3': 1, '4': 1, '5': 9, '10': 'profileId'},
    {
      '1': 'mutation',
      '3': 2,
      '4': 1,
      '5': 11,
      '6': '.netpilot.v1.MutationReceipt',
      '10': 'mutation'
    },
  ],
};

/// Descriptor for `DeleteProfileResponse`. Decode as a `google.protobuf.DescriptorProto`.
final $typed_data.Uint8List deleteProfileResponseDescriptor = $convert.base64Decode(
    'ChVEZWxldGVQcm9maWxlUmVzcG9uc2USHQoKcHJvZmlsZV9pZBgBIAEoCVIJcHJvZmlsZUlkEj'
    'gKCG11dGF0aW9uGAIgASgLMhwubmV0cGlsb3QudjEuTXV0YXRpb25SZWNlaXB0UghtdXRhdGlv'
    'bg==');

@$core.Deprecated('Use profileRevisionSummaryDescriptor instead')
const ProfileRevisionSummary$json = {
  '1': 'ProfileRevisionSummary',
  '2': [
    {'1': 'revision_id', '3': 1, '4': 1, '5': 9, '10': 'revisionId'},
    {'1': 'source_name', '3': 2, '4': 1, '5': 9, '10': 'sourceName'},
    {'1': 'content_sha256', '3': 3, '4': 1, '5': 9, '10': 'contentSha256'},
    {
      '1': 'saved_unix_seconds',
      '3': 4,
      '4': 1,
      '5': 3,
      '10': 'savedUnixSeconds'
    },
    {'1': 'node_count', '3': 5, '4': 1, '5': 13, '10': 'nodeCount'},
    {'1': 'rule_count', '3': 6, '4': 1, '5': 13, '10': 'ruleCount'},
  ],
};

/// Descriptor for `ProfileRevisionSummary`. Decode as a `google.protobuf.DescriptorProto`.
final $typed_data.Uint8List profileRevisionSummaryDescriptor = $convert.base64Decode(
    'ChZQcm9maWxlUmV2aXNpb25TdW1tYXJ5Eh8KC3JldmlzaW9uX2lkGAEgASgJUgpyZXZpc2lvbk'
    'lkEh8KC3NvdXJjZV9uYW1lGAIgASgJUgpzb3VyY2VOYW1lEiUKDmNvbnRlbnRfc2hhMjU2GAMg'
    'ASgJUg1jb250ZW50U2hhMjU2EiwKEnNhdmVkX3VuaXhfc2Vjb25kcxgEIAEoA1IQc2F2ZWRVbm'
    'l4U2Vjb25kcxIdCgpub2RlX2NvdW50GAUgASgNUglub2RlQ291bnQSHQoKcnVsZV9jb3VudBgG'
    'IAEoDVIJcnVsZUNvdW50');

@$core.Deprecated('Use profileSubscriptionMetadataDescriptor instead')
const ProfileSubscriptionMetadata$json = {
  '1': 'ProfileSubscriptionMetadata',
  '2': [
    {'1': 'url', '3': 1, '4': 1, '5': 9, '10': 'url'},
    {'1': 'display_url', '3': 2, '4': 1, '5': 9, '10': 'displayUrl'},
    {'1': 'url_sha256', '3': 3, '4': 1, '5': 9, '10': 'urlSha256'},
    {
      '1': 'last_applied_unix_seconds',
      '3': 4,
      '4': 1,
      '5': 3,
      '10': 'lastAppliedUnixSeconds'
    },
    {
      '1': 'last_content_sha256',
      '3': 5,
      '4': 1,
      '5': 9,
      '10': 'lastContentSha256'
    },
    {'1': 'source_id', '3': 6, '4': 1, '5': 9, '10': 'sourceId'},
    {'1': 'trusted_lan_https', '3': 7, '4': 1, '5': 8, '10': 'trustedLanHttps'},
  ],
};

/// Descriptor for `ProfileSubscriptionMetadata`. Decode as a `google.protobuf.DescriptorProto`.
final $typed_data.Uint8List profileSubscriptionMetadataDescriptor = $convert.base64Decode(
    'ChtQcm9maWxlU3Vic2NyaXB0aW9uTWV0YWRhdGESEAoDdXJsGAEgASgJUgN1cmwSHwoLZGlzcG'
    'xheV91cmwYAiABKAlSCmRpc3BsYXlVcmwSHQoKdXJsX3NoYTI1NhgDIAEoCVIJdXJsU2hhMjU2'
    'EjkKGWxhc3RfYXBwbGllZF91bml4X3NlY29uZHMYBCABKANSFmxhc3RBcHBsaWVkVW5peFNlY2'
    '9uZHMSLgoTbGFzdF9jb250ZW50X3NoYTI1NhgFIAEoCVIRbGFzdENvbnRlbnRTaGEyNTYSGwoJ'
    'c291cmNlX2lkGAYgASgJUghzb3VyY2VJZBIqChF0cnVzdGVkX2xhbl9odHRwcxgHIAEoCFIPdH'
    'J1c3RlZExhbkh0dHBz');

@$core.Deprecated('Use getProfileLifecycleRequestDescriptor instead')
const GetProfileLifecycleRequest$json = {
  '1': 'GetProfileLifecycleRequest',
  '2': [
    {'1': 'profile_id', '3': 1, '4': 1, '5': 9, '10': 'profileId'},
  ],
};

/// Descriptor for `GetProfileLifecycleRequest`. Decode as a `google.protobuf.DescriptorProto`.
final $typed_data.Uint8List getProfileLifecycleRequestDescriptor =
    $convert.base64Decode(
        'ChpHZXRQcm9maWxlTGlmZWN5Y2xlUmVxdWVzdBIdCgpwcm9maWxlX2lkGAEgASgJUglwcm9maW'
        'xlSWQ=');

@$core.Deprecated('Use getProfileLifecycleResponseDescriptor instead')
const GetProfileLifecycleResponse$json = {
  '1': 'GetProfileLifecycleResponse',
  '2': [
    {'1': 'profile_id', '3': 1, '4': 1, '5': 9, '10': 'profileId'},
    {
      '1': 'configuration_revision',
      '3': 2,
      '4': 1,
      '5': 9,
      '10': 'configurationRevision'
    },
    {
      '1': 'revisions',
      '3': 3,
      '4': 3,
      '5': 11,
      '6': '.netpilot.v1.ProfileRevisionSummary',
      '10': 'revisions'
    },
    {
      '1': 'subscription',
      '3': 4,
      '4': 1,
      '5': 11,
      '6': '.netpilot.v1.ProfileSubscriptionMetadata',
      '10': 'subscription'
    },
    {
      '1': 'repair_state_revision',
      '3': 5,
      '4': 1,
      '5': 9,
      '10': 'repairStateRevision'
    },
  ],
};

/// Descriptor for `GetProfileLifecycleResponse`. Decode as a `google.protobuf.DescriptorProto`.
final $typed_data.Uint8List getProfileLifecycleResponseDescriptor = $convert.base64Decode(
    'ChtHZXRQcm9maWxlTGlmZWN5Y2xlUmVzcG9uc2USHQoKcHJvZmlsZV9pZBgBIAEoCVIJcHJvZm'
    'lsZUlkEjUKFmNvbmZpZ3VyYXRpb25fcmV2aXNpb24YAiABKAlSFWNvbmZpZ3VyYXRpb25SZXZp'
    'c2lvbhJBCglyZXZpc2lvbnMYAyADKAsyIy5uZXRwaWxvdC52MS5Qcm9maWxlUmV2aXNpb25TdW'
    '1tYXJ5UglyZXZpc2lvbnMSTAoMc3Vic2NyaXB0aW9uGAQgASgLMigubmV0cGlsb3QudjEuUHJv'
    'ZmlsZVN1YnNjcmlwdGlvbk1ldGFkYXRhUgxzdWJzY3JpcHRpb24SMgoVcmVwYWlyX3N0YXRlX3'
    'JldmlzaW9uGAUgASgJUhNyZXBhaXJTdGF0ZVJldmlzaW9u');

@$core.Deprecated('Use getProfileRevisionRequestDescriptor instead')
const GetProfileRevisionRequest$json = {
  '1': 'GetProfileRevisionRequest',
  '2': [
    {'1': 'profile_id', '3': 1, '4': 1, '5': 9, '10': 'profileId'},
    {'1': 'revision_id', '3': 2, '4': 1, '5': 9, '10': 'revisionId'},
    {
      '1': 'expected_configuration_revision',
      '3': 3,
      '4': 1,
      '5': 9,
      '10': 'expectedConfigurationRevision'
    },
    {'1': 'offset_bytes', '3': 4, '4': 1, '5': 4, '10': 'offsetBytes'},
    {'1': 'max_chunk_bytes', '3': 5, '4': 1, '5': 13, '10': 'maxChunkBytes'},
  ],
};

/// Descriptor for `GetProfileRevisionRequest`. Decode as a `google.protobuf.DescriptorProto`.
final $typed_data.Uint8List getProfileRevisionRequestDescriptor = $convert.base64Decode(
    'ChlHZXRQcm9maWxlUmV2aXNpb25SZXF1ZXN0Eh0KCnByb2ZpbGVfaWQYASABKAlSCXByb2ZpbG'
    'VJZBIfCgtyZXZpc2lvbl9pZBgCIAEoCVIKcmV2aXNpb25JZBJGCh9leHBlY3RlZF9jb25maWd1'
    'cmF0aW9uX3JldmlzaW9uGAMgASgJUh1leHBlY3RlZENvbmZpZ3VyYXRpb25SZXZpc2lvbhIhCg'
    'xvZmZzZXRfYnl0ZXMYBCABKARSC29mZnNldEJ5dGVzEiYKD21heF9jaHVua19ieXRlcxgFIAEo'
    'DVINbWF4Q2h1bmtCeXRlcw==');

@$core.Deprecated('Use getProfileRevisionResponseDescriptor instead')
const GetProfileRevisionResponse$json = {
  '1': 'GetProfileRevisionResponse',
  '2': [
    {
      '1': 'backup_descriptor',
      '3': 1,
      '4': 1,
      '5': 11,
      '6': '.netpilot.v1.ProfileContentDescriptor',
      '10': 'backupDescriptor'
    },
    {'1': 'offset_bytes', '3': 2, '4': 1, '5': 4, '10': 'offsetBytes'},
    {'1': 'chunk', '3': 3, '4': 1, '5': 12, '10': 'chunk'},
    {'1': 'complete', '3': 4, '4': 1, '5': 8, '10': 'complete'},
  ],
};

/// Descriptor for `GetProfileRevisionResponse`. Decode as a `google.protobuf.DescriptorProto`.
final $typed_data.Uint8List getProfileRevisionResponseDescriptor = $convert.base64Decode(
    'ChpHZXRQcm9maWxlUmV2aXNpb25SZXNwb25zZRJSChFiYWNrdXBfZGVzY3JpcHRvchgBIAEoCz'
    'IlLm5ldHBpbG90LnYxLlByb2ZpbGVDb250ZW50RGVzY3JpcHRvclIQYmFja3VwRGVzY3JpcHRv'
    'chIhCgxvZmZzZXRfYnl0ZXMYAiABKARSC29mZnNldEJ5dGVzEhQKBWNodW5rGAMgASgMUgVjaH'
    'VuaxIaCghjb21wbGV0ZRgEIAEoCFIIY29tcGxldGU=');

@$core.Deprecated('Use profileUpdateCommandDescriptor instead')
const ProfileUpdateCommand$json = {
  '1': 'ProfileUpdateCommand',
  '2': [
    {
      '1': 'profile_id',
      '3': 1,
      '4': 1,
      '5': 9,
      '9': 0,
      '10': 'profileId',
      '17': true
    },
    {
      '1': 'expected_configuration_revision',
      '3': 2,
      '4': 1,
      '5': 9,
      '10': 'expectedConfigurationRevision'
    },
    {
      '1': 'kind',
      '3': 3,
      '4': 1,
      '5': 14,
      '6': '.netpilot.v1.ProfileUpdateKind',
      '10': 'kind'
    },
    {'1': 'source_name', '3': 4, '4': 1, '5': 9, '10': 'sourceName'},
    {
      '1': 'content_descriptor',
      '3': 5,
      '4': 1,
      '5': 11,
      '6': '.netpilot.v1.ProfileContentDescriptor',
      '10': 'contentDescriptor'
    },
    {'1': 'revision_id', '3': 6, '4': 1, '5': 9, '10': 'revisionId'},
    {
      '1': 'subscription_url_sha256',
      '3': 7,
      '4': 1,
      '5': 9,
      '10': 'subscriptionUrlSha256'
    },
    {
      '1': 'expected_repair_state_revision',
      '3': 8,
      '4': 1,
      '5': 9,
      '10': 'expectedRepairStateRevision'
    },
    {
      '1': 'new_subscription_url',
      '3': 9,
      '4': 1,
      '5': 9,
      '10': 'newSubscriptionUrl'
    },
    {
      '1': 'new_subscription_trusted_lan_https',
      '3': 10,
      '4': 1,
      '5': 8,
      '10': 'newSubscriptionTrustedLanHttps'
    },
    {
      '1': 'expected_subscription_source_id',
      '3': 11,
      '4': 1,
      '5': 9,
      '10': 'expectedSubscriptionSourceId'
    },
  ],
  '8': [
    {'1': '_profile_id'},
  ],
};

/// Descriptor for `ProfileUpdateCommand`. Decode as a `google.protobuf.DescriptorProto`.
final $typed_data.Uint8List profileUpdateCommandDescriptor = $convert.base64Decode(
    'ChRQcm9maWxlVXBkYXRlQ29tbWFuZBIiCgpwcm9maWxlX2lkGAEgASgJSABSCXByb2ZpbGVJZI'
    'gBARJGCh9leHBlY3RlZF9jb25maWd1cmF0aW9uX3JldmlzaW9uGAIgASgJUh1leHBlY3RlZENv'
    'bmZpZ3VyYXRpb25SZXZpc2lvbhIyCgRraW5kGAMgASgOMh4ubmV0cGlsb3QudjEuUHJvZmlsZV'
    'VwZGF0ZUtpbmRSBGtpbmQSHwoLc291cmNlX25hbWUYBCABKAlSCnNvdXJjZU5hbWUSVAoSY29u'
    'dGVudF9kZXNjcmlwdG9yGAUgASgLMiUubmV0cGlsb3QudjEuUHJvZmlsZUNvbnRlbnREZXNjcm'
    'lwdG9yUhFjb250ZW50RGVzY3JpcHRvchIfCgtyZXZpc2lvbl9pZBgGIAEoCVIKcmV2aXNpb25J'
    'ZBI2ChdzdWJzY3JpcHRpb25fdXJsX3NoYTI1NhgHIAEoCVIVc3Vic2NyaXB0aW9uVXJsU2hhMj'
    'U2EkMKHmV4cGVjdGVkX3JlcGFpcl9zdGF0ZV9yZXZpc2lvbhgIIAEoCVIbZXhwZWN0ZWRSZXBh'
    'aXJTdGF0ZVJldmlzaW9uEjAKFG5ld19zdWJzY3JpcHRpb25fdXJsGAkgASgJUhJuZXdTdWJzY3'
    'JpcHRpb25VcmwSSgoibmV3X3N1YnNjcmlwdGlvbl90cnVzdGVkX2xhbl9odHRwcxgKIAEoCFIe'
    'bmV3U3Vic2NyaXB0aW9uVHJ1c3RlZExhbkh0dHBzEkUKH2V4cGVjdGVkX3N1YnNjcmlwdGlvbl'
    '9zb3VyY2VfaWQYCyABKAlSHGV4cGVjdGVkU3Vic2NyaXB0aW9uU291cmNlSWRCDQoLX3Byb2Zp'
    'bGVfaWQ=');

@$core.Deprecated('Use previewProfileUpdateRequestDescriptor instead')
const PreviewProfileUpdateRequest$json = {
  '1': 'PreviewProfileUpdateRequest',
  '2': [
    {
      '1': 'command',
      '3': 1,
      '4': 1,
      '5': 11,
      '6': '.netpilot.v1.ProfileUpdateCommand',
      '10': 'command'
    },
  ],
};

/// Descriptor for `PreviewProfileUpdateRequest`. Decode as a `google.protobuf.DescriptorProto`.
final $typed_data.Uint8List previewProfileUpdateRequestDescriptor =
    $convert.base64Decode(
        'ChtQcmV2aWV3UHJvZmlsZVVwZGF0ZVJlcXVlc3QSOwoHY29tbWFuZBgBIAEoCzIhLm5ldHBpbG'
        '90LnYxLlByb2ZpbGVVcGRhdGVDb21tYW5kUgdjb21tYW5k');

@$core.Deprecated('Use previewProfileUpdateResponseDescriptor instead')
const PreviewProfileUpdateResponse$json = {
  '1': 'PreviewProfileUpdateResponse',
  '2': [
    {
      '1': 'profile',
      '3': 1,
      '4': 1,
      '5': 11,
      '6': '.netpilot.v1.Profile',
      '10': 'profile'
    },
    {
      '1': 'expected_configuration_revision',
      '3': 2,
      '4': 1,
      '5': 9,
      '10': 'expectedConfigurationRevision'
    },
    {
      '1': 'preserves_user_configuration',
      '3': 3,
      '4': 1,
      '5': 8,
      '10': 'preservesUserConfiguration'
    },
    {
      '1': 'restored_rule_count',
      '3': 4,
      '4': 1,
      '5': 13,
      '10': 'restoredRuleCount'
    },
    {'1': 'warnings', '3': 5, '4': 3, '5': 9, '10': 'warnings'},
    {
      '1': 'expected_repair_state_revision',
      '3': 6,
      '4': 1,
      '5': 9,
      '10': 'expectedRepairStateRevision'
    },
    {
      '1': 'restored_repair_input_count',
      '3': 7,
      '4': 1,
      '5': 13,
      '10': 'restoredRepairInputCount'
    },
    {
      '1': 'current_settings',
      '3': 8,
      '4': 1,
      '5': 11,
      '6': '.netpilot.v1.ProfileUpdateSettingsSummary',
      '10': 'currentSettings'
    },
    {
      '1': 'candidate_settings',
      '3': 9,
      '4': 1,
      '5': 11,
      '6': '.netpilot.v1.ProfileUpdateSettingsSummary',
      '10': 'candidateSettings'
    },
    {
      '1': 'overlay_rules_changed',
      '3': 10,
      '4': 1,
      '5': 8,
      '9': 0,
      '10': 'overlayRulesChanged',
      '17': true
    },
    {
      '1': 'app_scope_selection_changed',
      '3': 11,
      '4': 1,
      '5': 8,
      '9': 1,
      '10': 'appScopeSelectionChanged',
      '17': true
    },
  ],
  '8': [
    {'1': '_overlay_rules_changed'},
    {'1': '_app_scope_selection_changed'},
  ],
};

/// Descriptor for `PreviewProfileUpdateResponse`. Decode as a `google.protobuf.DescriptorProto`.
final $typed_data.Uint8List previewProfileUpdateResponseDescriptor = $convert.base64Decode(
    'ChxQcmV2aWV3UHJvZmlsZVVwZGF0ZVJlc3BvbnNlEi4KB3Byb2ZpbGUYASABKAsyFC5uZXRwaW'
    'xvdC52MS5Qcm9maWxlUgdwcm9maWxlEkYKH2V4cGVjdGVkX2NvbmZpZ3VyYXRpb25fcmV2aXNp'
    'b24YAiABKAlSHWV4cGVjdGVkQ29uZmlndXJhdGlvblJldmlzaW9uEkAKHHByZXNlcnZlc191c2'
    'VyX2NvbmZpZ3VyYXRpb24YAyABKAhSGnByZXNlcnZlc1VzZXJDb25maWd1cmF0aW9uEi4KE3Jl'
    'c3RvcmVkX3J1bGVfY291bnQYBCABKA1SEXJlc3RvcmVkUnVsZUNvdW50EhoKCHdhcm5pbmdzGA'
    'UgAygJUgh3YXJuaW5ncxJDCh5leHBlY3RlZF9yZXBhaXJfc3RhdGVfcmV2aXNpb24YBiABKAlS'
    'G2V4cGVjdGVkUmVwYWlyU3RhdGVSZXZpc2lvbhI9ChtyZXN0b3JlZF9yZXBhaXJfaW5wdXRfY2'
    '91bnQYByABKA1SGHJlc3RvcmVkUmVwYWlySW5wdXRDb3VudBJUChBjdXJyZW50X3NldHRpbmdz'
    'GAggASgLMikubmV0cGlsb3QudjEuUHJvZmlsZVVwZGF0ZVNldHRpbmdzU3VtbWFyeVIPY3Vycm'
    'VudFNldHRpbmdzElgKEmNhbmRpZGF0ZV9zZXR0aW5ncxgJIAEoCzIpLm5ldHBpbG90LnYxLlBy'
    'b2ZpbGVVcGRhdGVTZXR0aW5nc1N1bW1hcnlSEWNhbmRpZGF0ZVNldHRpbmdzEjcKFW92ZXJsYX'
    'lfcnVsZXNfY2hhbmdlZBgKIAEoCEgAUhNvdmVybGF5UnVsZXNDaGFuZ2VkiAEBEkIKG2FwcF9z'
    'Y29wZV9zZWxlY3Rpb25fY2hhbmdlZBgLIAEoCEgBUhhhcHBTY29wZVNlbGVjdGlvbkNoYW5nZW'
    'SIAQFCGAoWX292ZXJsYXlfcnVsZXNfY2hhbmdlZEIeChxfYXBwX3Njb3BlX3NlbGVjdGlvbl9j'
    'aGFuZ2Vk');

@$core.Deprecated('Use profileUpdateSettingsSummaryDescriptor instead')
const ProfileUpdateSettingsSummary$json = {
  '1': 'ProfileUpdateSettingsSummary',
  '2': [
    {
      '1': 'routing_policy',
      '3': 1,
      '4': 1,
      '5': 11,
      '6': '.netpilot.v1.RoutingPolicyBundle',
      '10': 'routingPolicy'
    },
    {
      '1': 'overlay_rule_count',
      '3': 2,
      '4': 1,
      '5': 13,
      '10': 'overlayRuleCount'
    },
    {
      '1': 'app_scope_mode',
      '3': 3,
      '4': 1,
      '5': 14,
      '6': '.netpilot.v1.AppVpnScopeMode',
      '10': 'appScopeMode'
    },
    {
      '1': 'app_scope_package_count',
      '3': 4,
      '4': 1,
      '5': 13,
      '10': 'appScopePackageCount'
    },
  ],
};

/// Descriptor for `ProfileUpdateSettingsSummary`. Decode as a `google.protobuf.DescriptorProto`.
final $typed_data.Uint8List profileUpdateSettingsSummaryDescriptor = $convert.base64Decode(
    'ChxQcm9maWxlVXBkYXRlU2V0dGluZ3NTdW1tYXJ5EkcKDnJvdXRpbmdfcG9saWN5GAEgASgLMi'
    'AubmV0cGlsb3QudjEuUm91dGluZ1BvbGljeUJ1bmRsZVINcm91dGluZ1BvbGljeRIsChJvdmVy'
    'bGF5X3J1bGVfY291bnQYAiABKA1SEG92ZXJsYXlSdWxlQ291bnQSQgoOYXBwX3Njb3BlX21vZG'
    'UYAyABKA4yHC5uZXRwaWxvdC52MS5BcHBWcG5TY29wZU1vZGVSDGFwcFNjb3BlTW9kZRI1Chdh'
    'cHBfc2NvcGVfcGFja2FnZV9jb3VudBgEIAEoDVIUYXBwU2NvcGVQYWNrYWdlQ291bnQ=');

@$core.Deprecated('Use applyProfileUpdateRequestDescriptor instead')
const ApplyProfileUpdateRequest$json = {
  '1': 'ApplyProfileUpdateRequest',
  '2': [
    {
      '1': 'command',
      '3': 1,
      '4': 1,
      '5': 11,
      '6': '.netpilot.v1.ProfileUpdateCommand',
      '10': 'command'
    },
  ],
};

/// Descriptor for `ApplyProfileUpdateRequest`. Decode as a `google.protobuf.DescriptorProto`.
final $typed_data.Uint8List applyProfileUpdateRequestDescriptor =
    $convert.base64Decode(
        'ChlBcHBseVByb2ZpbGVVcGRhdGVSZXF1ZXN0EjsKB2NvbW1hbmQYASABKAsyIS5uZXRwaWxvdC'
        '52MS5Qcm9maWxlVXBkYXRlQ29tbWFuZFIHY29tbWFuZA==');

@$core.Deprecated('Use updateProfileSubscriptionRequestDescriptor instead')
const UpdateProfileSubscriptionRequest$json = {
  '1': 'UpdateProfileSubscriptionRequest',
  '2': [
    {'1': 'profile_id', '3': 1, '4': 1, '5': 9, '10': 'profileId'},
    {
      '1': 'expected_configuration_revision',
      '3': 2,
      '4': 1,
      '5': 9,
      '10': 'expectedConfigurationRevision'
    },
    {'1': 'url', '3': 3, '4': 1, '5': 9, '9': 0, '10': 'url', '17': true},
    {'1': 'trusted_lan_https', '3': 4, '4': 1, '5': 8, '10': 'trustedLanHttps'},
  ],
  '8': [
    {'1': '_url'},
  ],
};

/// Descriptor for `UpdateProfileSubscriptionRequest`. Decode as a `google.protobuf.DescriptorProto`.
final $typed_data.Uint8List updateProfileSubscriptionRequestDescriptor =
    $convert.base64Decode(
        'CiBVcGRhdGVQcm9maWxlU3Vic2NyaXB0aW9uUmVxdWVzdBIdCgpwcm9maWxlX2lkGAEgASgJUg'
        'lwcm9maWxlSWQSRgofZXhwZWN0ZWRfY29uZmlndXJhdGlvbl9yZXZpc2lvbhgCIAEoCVIdZXhw'
        'ZWN0ZWRDb25maWd1cmF0aW9uUmV2aXNpb24SFQoDdXJsGAMgASgJSABSA3VybIgBARIqChF0cn'
        'VzdGVkX2xhbl9odHRwcxgEIAEoCFIPdHJ1c3RlZExhbkh0dHBzQgYKBF91cmw=');

@$core.Deprecated('Use appVpnScopeDescriptor instead')
const AppVpnScope$json = {
  '1': 'AppVpnScope',
  '2': [
    {
      '1': 'mode',
      '3': 1,
      '4': 1,
      '5': 14,
      '6': '.netpilot.v1.AppVpnScopeMode',
      '10': 'mode'
    },
    {'1': 'package_names', '3': 2, '4': 3, '5': 9, '10': 'packageNames'},
  ],
};

/// Descriptor for `AppVpnScope`. Decode as a `google.protobuf.DescriptorProto`.
final $typed_data.Uint8List appVpnScopeDescriptor = $convert.base64Decode(
    'CgtBcHBWcG5TY29wZRIwCgRtb2RlGAEgASgOMhwubmV0cGlsb3QudjEuQXBwVnBuU2NvcGVNb2'
    'RlUgRtb2RlEiMKDXBhY2thZ2VfbmFtZXMYAiADKAlSDHBhY2thZ2VOYW1lcw==');

@$core.Deprecated('Use getAppVpnScopeRequestDescriptor instead')
const GetAppVpnScopeRequest$json = {
  '1': 'GetAppVpnScopeRequest',
  '2': [
    {'1': 'profile_id', '3': 1, '4': 1, '5': 9, '10': 'profileId'},
  ],
};

/// Descriptor for `GetAppVpnScopeRequest`. Decode as a `google.protobuf.DescriptorProto`.
final $typed_data.Uint8List getAppVpnScopeRequestDescriptor = $convert.base64Decode(
    'ChVHZXRBcHBWcG5TY29wZVJlcXVlc3QSHQoKcHJvZmlsZV9pZBgBIAEoCVIJcHJvZmlsZUlk');

@$core.Deprecated('Use getAppVpnScopeResponseDescriptor instead')
const GetAppVpnScopeResponse$json = {
  '1': 'GetAppVpnScopeResponse',
  '2': [
    {'1': 'profile_id', '3': 1, '4': 1, '5': 9, '10': 'profileId'},
    {
      '1': 'scope',
      '3': 2,
      '4': 1,
      '5': 11,
      '6': '.netpilot.v1.AppVpnScope',
      '10': 'scope'
    },
    {
      '1': 'configuration_revision',
      '3': 3,
      '4': 1,
      '5': 9,
      '10': 'configurationRevision'
    },
  ],
};

/// Descriptor for `GetAppVpnScopeResponse`. Decode as a `google.protobuf.DescriptorProto`.
final $typed_data.Uint8List getAppVpnScopeResponseDescriptor = $convert.base64Decode(
    'ChZHZXRBcHBWcG5TY29wZVJlc3BvbnNlEh0KCnByb2ZpbGVfaWQYASABKAlSCXByb2ZpbGVJZB'
    'IuCgVzY29wZRgCIAEoCzIYLm5ldHBpbG90LnYxLkFwcFZwblNjb3BlUgVzY29wZRI1ChZjb25m'
    'aWd1cmF0aW9uX3JldmlzaW9uGAMgASgJUhVjb25maWd1cmF0aW9uUmV2aXNpb24=');

@$core.Deprecated('Use updateAppVpnScopeRequestDescriptor instead')
const UpdateAppVpnScopeRequest$json = {
  '1': 'UpdateAppVpnScopeRequest',
  '2': [
    {'1': 'profile_id', '3': 1, '4': 1, '5': 9, '10': 'profileId'},
    {
      '1': 'scope',
      '3': 2,
      '4': 1,
      '5': 11,
      '6': '.netpilot.v1.AppVpnScope',
      '10': 'scope'
    },
    {
      '1': 'expected_configuration_revision',
      '3': 3,
      '4': 1,
      '5': 9,
      '10': 'expectedConfigurationRevision'
    },
  ],
};

/// Descriptor for `UpdateAppVpnScopeRequest`. Decode as a `google.protobuf.DescriptorProto`.
final $typed_data.Uint8List updateAppVpnScopeRequestDescriptor = $convert.base64Decode(
    'ChhVcGRhdGVBcHBWcG5TY29wZVJlcXVlc3QSHQoKcHJvZmlsZV9pZBgBIAEoCVIJcHJvZmlsZU'
    'lkEi4KBXNjb3BlGAIgASgLMhgubmV0cGlsb3QudjEuQXBwVnBuU2NvcGVSBXNjb3BlEkYKH2V4'
    'cGVjdGVkX2NvbmZpZ3VyYXRpb25fcmV2aXNpb24YAyABKAlSHWV4cGVjdGVkQ29uZmlndXJhdG'
    'lvblJldmlzaW9u');

@$core.Deprecated('Use listInstalledAppsRequestDescriptor instead')
const ListInstalledAppsRequest$json = {
  '1': 'ListInstalledAppsRequest',
};

/// Descriptor for `ListInstalledAppsRequest`. Decode as a `google.protobuf.DescriptorProto`.
final $typed_data.Uint8List listInstalledAppsRequestDescriptor =
    $convert.base64Decode('ChhMaXN0SW5zdGFsbGVkQXBwc1JlcXVlc3Q=');

@$core.Deprecated('Use installedAppDescriptor instead')
const InstalledApp$json = {
  '1': 'InstalledApp',
  '2': [
    {'1': 'package_name', '3': 1, '4': 1, '5': 9, '10': 'packageName'},
    {'1': 'label', '3': 2, '4': 1, '5': 9, '10': 'label'},
  ],
};

/// Descriptor for `InstalledApp`. Decode as a `google.protobuf.DescriptorProto`.
final $typed_data.Uint8List installedAppDescriptor = $convert.base64Decode(
    'CgxJbnN0YWxsZWRBcHASIQoMcGFja2FnZV9uYW1lGAEgASgJUgtwYWNrYWdlTmFtZRIUCgVsYW'
    'JlbBgCIAEoCVIFbGFiZWw=');

@$core.Deprecated('Use listInstalledAppsResponseDescriptor instead')
const ListInstalledAppsResponse$json = {
  '1': 'ListInstalledAppsResponse',
  '2': [
    {
      '1': 'apps',
      '3': 1,
      '4': 3,
      '5': 11,
      '6': '.netpilot.v1.InstalledApp',
      '10': 'apps'
    },
  ],
};

/// Descriptor for `ListInstalledAppsResponse`. Decode as a `google.protobuf.DescriptorProto`.
final $typed_data.Uint8List listInstalledAppsResponseDescriptor =
    $convert.base64Decode(
        'ChlMaXN0SW5zdGFsbGVkQXBwc1Jlc3BvbnNlEi0KBGFwcHMYASADKAsyGS5uZXRwaWxvdC52MS'
        '5JbnN0YWxsZWRBcHBSBGFwcHM=');

@$core.Deprecated('Use ruleDraftKeyDescriptor instead')
const RuleDraftKey$json = {
  '1': 'RuleDraftKey',
  '2': [
    {'1': 'profile_id', '3': 1, '4': 1, '5': 9, '10': 'profileId'},
    {'1': 'rule_id', '3': 2, '4': 1, '5': 9, '10': 'ruleId'},
  ],
};

/// Descriptor for `RuleDraftKey`. Decode as a `google.protobuf.DescriptorProto`.
final $typed_data.Uint8List ruleDraftKeyDescriptor = $convert.base64Decode(
    'CgxSdWxlRHJhZnRLZXkSHQoKcHJvZmlsZV9pZBgBIAEoCVIJcHJvZmlsZUlkEhcKB3J1bGVfaW'
    'QYAiABKAlSBnJ1bGVJZA==');

@$core.Deprecated('Use ruleDraftDocumentDescriptor instead')
const RuleDraftDocument$json = {
  '1': 'RuleDraftDocument',
  '2': [
    {'1': 'profile_id', '3': 1, '4': 1, '5': 9, '10': 'profileId'},
    {'1': 'rule_id', '3': 2, '4': 1, '5': 9, '10': 'ruleId'},
    {'1': 'write_id', '3': 3, '4': 1, '5': 9, '10': 'writeId'},
    {'1': 'updated_unix_ms', '3': 4, '4': 1, '5': 3, '10': 'updatedUnixMs'},
    {'1': 'json', '3': 5, '4': 1, '5': 12, '10': 'json'},
  ],
};

/// Descriptor for `RuleDraftDocument`. Decode as a `google.protobuf.DescriptorProto`.
final $typed_data.Uint8List ruleDraftDocumentDescriptor = $convert.base64Decode(
    'ChFSdWxlRHJhZnREb2N1bWVudBIdCgpwcm9maWxlX2lkGAEgASgJUglwcm9maWxlSWQSFwoHcn'
    'VsZV9pZBgCIAEoCVIGcnVsZUlkEhkKCHdyaXRlX2lkGAMgASgJUgd3cml0ZUlkEiYKD3VwZGF0'
    'ZWRfdW5peF9tcxgEIAEoA1INdXBkYXRlZFVuaXhNcxISCgRqc29uGAUgASgMUgRqc29u');

@$core.Deprecated('Use ruleDraftMetadataDescriptor instead')
const RuleDraftMetadata$json = {
  '1': 'RuleDraftMetadata',
  '2': [
    {'1': 'profile_id', '3': 1, '4': 1, '5': 9, '10': 'profileId'},
    {'1': 'rule_id', '3': 2, '4': 1, '5': 9, '10': 'ruleId'},
    {'1': 'write_id', '3': 3, '4': 1, '5': 9, '10': 'writeId'},
    {'1': 'updated_unix_ms', '3': 4, '4': 1, '5': 3, '10': 'updatedUnixMs'},
    {
      '1': 'content_size_bytes',
      '3': 5,
      '4': 1,
      '5': 13,
      '10': 'contentSizeBytes'
    },
    {'1': 'content_sha256', '3': 6, '4': 1, '5': 9, '10': 'contentSha256'},
  ],
};

/// Descriptor for `RuleDraftMetadata`. Decode as a `google.protobuf.DescriptorProto`.
final $typed_data.Uint8List ruleDraftMetadataDescriptor = $convert.base64Decode(
    'ChFSdWxlRHJhZnRNZXRhZGF0YRIdCgpwcm9maWxlX2lkGAEgASgJUglwcm9maWxlSWQSFwoHcn'
    'VsZV9pZBgCIAEoCVIGcnVsZUlkEhkKCHdyaXRlX2lkGAMgASgJUgd3cml0ZUlkEiYKD3VwZGF0'
    'ZWRfdW5peF9tcxgEIAEoA1INdXBkYXRlZFVuaXhNcxIsChJjb250ZW50X3NpemVfYnl0ZXMYBS'
    'ABKA1SEGNvbnRlbnRTaXplQnl0ZXMSJQoOY29udGVudF9zaGEyNTYYBiABKAlSDWNvbnRlbnRT'
    'aGEyNTY=');

@$core.Deprecated('Use readRuleDraftRequestDescriptor instead')
const ReadRuleDraftRequest$json = {
  '1': 'ReadRuleDraftRequest',
  '2': [
    {'1': 'profile_id', '3': 1, '4': 1, '5': 9, '10': 'profileId'},
    {
      '1': 'rule_id',
      '3': 2,
      '4': 1,
      '5': 9,
      '9': 0,
      '10': 'ruleId',
      '17': true
    },
    {
      '1': 'all_profiles_metadata',
      '3': 3,
      '4': 1,
      '5': 8,
      '9': 1,
      '10': 'allProfilesMetadata',
      '17': true
    },
  ],
  '8': [
    {'1': '_rule_id'},
    {'1': '_all_profiles_metadata'},
  ],
};

/// Descriptor for `ReadRuleDraftRequest`. Decode as a `google.protobuf.DescriptorProto`.
final $typed_data.Uint8List readRuleDraftRequestDescriptor = $convert.base64Decode(
    'ChRSZWFkUnVsZURyYWZ0UmVxdWVzdBIdCgpwcm9maWxlX2lkGAEgASgJUglwcm9maWxlSWQSHA'
    'oHcnVsZV9pZBgCIAEoCUgAUgZydWxlSWSIAQESNwoVYWxsX3Byb2ZpbGVzX21ldGFkYXRhGAMg'
    'ASgISAFSE2FsbFByb2ZpbGVzTWV0YWRhdGGIAQFCCgoIX3J1bGVfaWRCGAoWX2FsbF9wcm9maW'
    'xlc19tZXRhZGF0YQ==');

@$core.Deprecated('Use readRuleDraftResponseDescriptor instead')
const ReadRuleDraftResponse$json = {
  '1': 'ReadRuleDraftResponse',
  '2': [
    {
      '1': 'documents',
      '3': 1,
      '4': 3,
      '5': 11,
      '6': '.netpilot.v1.RuleDraftDocument',
      '10': 'documents'
    },
    {
      '1': 'metadata',
      '3': 2,
      '4': 3,
      '5': 11,
      '6': '.netpilot.v1.RuleDraftMetadata',
      '10': 'metadata'
    },
  ],
};

/// Descriptor for `ReadRuleDraftResponse`. Decode as a `google.protobuf.DescriptorProto`.
final $typed_data.Uint8List readRuleDraftResponseDescriptor = $convert.base64Decode(
    'ChVSZWFkUnVsZURyYWZ0UmVzcG9uc2USPAoJZG9jdW1lbnRzGAEgAygLMh4ubmV0cGlsb3Qudj'
    'EuUnVsZURyYWZ0RG9jdW1lbnRSCWRvY3VtZW50cxI6CghtZXRhZGF0YRgCIAMoCzIeLm5ldHBp'
    'bG90LnYxLlJ1bGVEcmFmdE1ldGFkYXRhUghtZXRhZGF0YQ==');

@$core.Deprecated('Use writeRuleDraftRequestDescriptor instead')
const WriteRuleDraftRequest$json = {
  '1': 'WriteRuleDraftRequest',
  '2': [
    {
      '1': 'document',
      '3': 1,
      '4': 1,
      '5': 11,
      '6': '.netpilot.v1.RuleDraftDocument',
      '10': 'document'
    },
    {'1': 'expected_write_id', '3': 2, '4': 1, '5': 9, '10': 'expectedWriteId'},
  ],
};

/// Descriptor for `WriteRuleDraftRequest`. Decode as a `google.protobuf.DescriptorProto`.
final $typed_data.Uint8List writeRuleDraftRequestDescriptor = $convert.base64Decode(
    'ChVXcml0ZVJ1bGVEcmFmdFJlcXVlc3QSOgoIZG9jdW1lbnQYASABKAsyHi5uZXRwaWxvdC52MS'
    '5SdWxlRHJhZnREb2N1bWVudFIIZG9jdW1lbnQSKgoRZXhwZWN0ZWRfd3JpdGVfaWQYAiABKAlS'
    'D2V4cGVjdGVkV3JpdGVJZA==');

@$core.Deprecated('Use writeRuleDraftResponseDescriptor instead')
const WriteRuleDraftResponse$json = {
  '1': 'WriteRuleDraftResponse',
  '2': [
    {
      '1': 'document',
      '3': 1,
      '4': 1,
      '5': 11,
      '6': '.netpilot.v1.RuleDraftDocument',
      '10': 'document'
    },
  ],
};

/// Descriptor for `WriteRuleDraftResponse`. Decode as a `google.protobuf.DescriptorProto`.
final $typed_data.Uint8List writeRuleDraftResponseDescriptor =
    $convert.base64Decode(
        'ChZXcml0ZVJ1bGVEcmFmdFJlc3BvbnNlEjoKCGRvY3VtZW50GAEgASgLMh4ubmV0cGlsb3Qudj'
        'EuUnVsZURyYWZ0RG9jdW1lbnRSCGRvY3VtZW50');

@$core.Deprecated('Use deleteRuleDraftRequestDescriptor instead')
const DeleteRuleDraftRequest$json = {
  '1': 'DeleteRuleDraftRequest',
  '2': [
    {
      '1': 'key',
      '3': 1,
      '4': 1,
      '5': 11,
      '6': '.netpilot.v1.RuleDraftKey',
      '10': 'key'
    },
    {'1': 'expected_write_id', '3': 2, '4': 1, '5': 9, '10': 'expectedWriteId'},
  ],
};

/// Descriptor for `DeleteRuleDraftRequest`. Decode as a `google.protobuf.DescriptorProto`.
final $typed_data.Uint8List deleteRuleDraftRequestDescriptor = $convert.base64Decode(
    'ChZEZWxldGVSdWxlRHJhZnRSZXF1ZXN0EisKA2tleRgBIAEoCzIZLm5ldHBpbG90LnYxLlJ1bG'
    'VEcmFmdEtleVIDa2V5EioKEWV4cGVjdGVkX3dyaXRlX2lkGAIgASgJUg9leHBlY3RlZFdyaXRl'
    'SWQ=');

@$core.Deprecated('Use deleteRuleDraftResponseDescriptor instead')
const DeleteRuleDraftResponse$json = {
  '1': 'DeleteRuleDraftResponse',
};

/// Descriptor for `DeleteRuleDraftResponse`. Decode as a `google.protobuf.DescriptorProto`.
final $typed_data.Uint8List deleteRuleDraftResponseDescriptor =
    $convert.base64Decode('ChdEZWxldGVSdWxlRHJhZnRSZXNwb25zZQ==');

@$core.Deprecated('Use fetchProfileSubscriptionRequestDescriptor instead')
const FetchProfileSubscriptionRequest$json = {
  '1': 'FetchProfileSubscriptionRequest',
  '2': [
    {'1': 'url', '3': 1, '4': 1, '5': 9, '10': 'url'},
    {
      '1': 'expected_url_sha256',
      '3': 2,
      '4': 1,
      '5': 9,
      '10': 'expectedUrlSha256'
    },
    {'1': 'trusted_lan_https', '3': 3, '4': 1, '5': 8, '10': 'trustedLanHttps'},
  ],
};

/// Descriptor for `FetchProfileSubscriptionRequest`. Decode as a `google.protobuf.DescriptorProto`.
final $typed_data.Uint8List fetchProfileSubscriptionRequestDescriptor =
    $convert.base64Decode(
        'Ch9GZXRjaFByb2ZpbGVTdWJzY3JpcHRpb25SZXF1ZXN0EhAKA3VybBgBIAEoCVIDdXJsEi4KE2'
        'V4cGVjdGVkX3VybF9zaGEyNTYYAiABKAlSEWV4cGVjdGVkVXJsU2hhMjU2EioKEXRydXN0ZWRf'
        'bGFuX2h0dHBzGAMgASgIUg90cnVzdGVkTGFuSHR0cHM=');

@$core.Deprecated('Use fetchProfileSubscriptionResponseDescriptor instead')
const FetchProfileSubscriptionResponse$json = {
  '1': 'FetchProfileSubscriptionResponse',
  '2': [
    {
      '1': 'lease',
      '3': 1,
      '4': 1,
      '5': 11,
      '6': '.netpilot.v1.ProfileContentLease',
      '10': 'lease'
    },
    {'1': 'source_url_sha256', '3': 2, '4': 1, '5': 9, '10': 'sourceUrlSha256'},
  ],
};

/// Descriptor for `FetchProfileSubscriptionResponse`. Decode as a `google.protobuf.DescriptorProto`.
final $typed_data.Uint8List fetchProfileSubscriptionResponseDescriptor =
    $convert.base64Decode(
        'CiBGZXRjaFByb2ZpbGVTdWJzY3JpcHRpb25SZXNwb25zZRI2CgVsZWFzZRgBIAEoCzIgLm5ldH'
        'BpbG90LnYxLlByb2ZpbGVDb250ZW50TGVhc2VSBWxlYXNlEioKEXNvdXJjZV91cmxfc2hhMjU2'
        'GAIgASgJUg9zb3VyY2VVcmxTaGEyNTY=');

@$core
    .Deprecated('Use profileSubscriptionCheckSettingsRequestDescriptor instead')
const ProfileSubscriptionCheckSettingsRequest$json = {
  '1': 'ProfileSubscriptionCheckSettingsRequest',
  '2': [
    {'1': 'profile_id', '3': 1, '4': 1, '5': 9, '10': 'profileId'},
    {
      '1': 'expected_url_sha256',
      '3': 2,
      '4': 1,
      '5': 9,
      '10': 'expectedUrlSha256'
    },
    {
      '1': 'enabled',
      '3': 3,
      '4': 1,
      '5': 8,
      '9': 0,
      '10': 'enabled',
      '17': true
    },
    {
      '1': 'expected_source_id',
      '3': 4,
      '4': 1,
      '5': 9,
      '10': 'expectedSourceId'
    },
  ],
  '8': [
    {'1': '_enabled'},
  ],
};

/// Descriptor for `ProfileSubscriptionCheckSettingsRequest`. Decode as a `google.protobuf.DescriptorProto`.
final $typed_data.Uint8List profileSubscriptionCheckSettingsRequestDescriptor =
    $convert.base64Decode(
        'CidQcm9maWxlU3Vic2NyaXB0aW9uQ2hlY2tTZXR0aW5nc1JlcXVlc3QSHQoKcHJvZmlsZV9pZB'
        'gBIAEoCVIJcHJvZmlsZUlkEi4KE2V4cGVjdGVkX3VybF9zaGEyNTYYAiABKAlSEWV4cGVjdGVk'
        'VXJsU2hhMjU2Eh0KB2VuYWJsZWQYAyABKAhIAFIHZW5hYmxlZIgBARIsChJleHBlY3RlZF9zb3'
        'VyY2VfaWQYBCABKAlSEGV4cGVjdGVkU291cmNlSWRCCgoIX2VuYWJsZWQ=');

@$core.Deprecated(
    'Use profileSubscriptionCheckSettingsResponseDescriptor instead')
const ProfileSubscriptionCheckSettingsResponse$json = {
  '1': 'ProfileSubscriptionCheckSettingsResponse',
  '2': [
    {'1': 'profile_id', '3': 1, '4': 1, '5': 9, '10': 'profileId'},
    {'1': 'url_sha256', '3': 2, '4': 1, '5': 9, '10': 'urlSha256'},
    {'1': 'enabled', '3': 3, '4': 1, '5': 8, '10': 'enabled'},
    {
      '1': 'last_checked_unix_ms',
      '3': 4,
      '4': 1,
      '5': 3,
      '10': 'lastCheckedUnixMs'
    },
    {
      '1': 'status',
      '3': 5,
      '4': 1,
      '5': 14,
      '6': '.netpilot.v1.SubscriptionCheckStatus',
      '10': 'status'
    },
    {'1': 'source_id', '3': 6, '4': 1, '5': 9, '10': 'sourceId'},
  ],
};

/// Descriptor for `ProfileSubscriptionCheckSettingsResponse`. Decode as a `google.protobuf.DescriptorProto`.
final $typed_data.Uint8List profileSubscriptionCheckSettingsResponseDescriptor =
    $convert.base64Decode(
        'CihQcm9maWxlU3Vic2NyaXB0aW9uQ2hlY2tTZXR0aW5nc1Jlc3BvbnNlEh0KCnByb2ZpbGVfaW'
        'QYASABKAlSCXByb2ZpbGVJZBIdCgp1cmxfc2hhMjU2GAIgASgJUgl1cmxTaGEyNTYSGAoHZW5h'
        'YmxlZBgDIAEoCFIHZW5hYmxlZBIvChRsYXN0X2NoZWNrZWRfdW5peF9tcxgEIAEoA1IRbGFzdE'
        'NoZWNrZWRVbml4TXMSPAoGc3RhdHVzGAUgASgOMiQubmV0cGlsb3QudjEuU3Vic2NyaXB0aW9u'
        'Q2hlY2tTdGF0dXNSBnN0YXR1cxIbCglzb3VyY2VfaWQYBiABKAlSCHNvdXJjZUlk');

@$core.Deprecated('Use pathRefDescriptor instead')
const PathRef$json = {
  '1': 'PathRef',
  '2': [
    {
      '1': 'type',
      '3': 1,
      '4': 1,
      '5': 14,
      '6': '.netpilot.v1.PathType',
      '10': 'type'
    },
    {'1': 'name', '3': 2, '4': 1, '5': 9, '10': 'name'},
  ],
};

/// Descriptor for `PathRef`. Decode as a `google.protobuf.DescriptorProto`.
final $typed_data.Uint8List pathRefDescriptor = $convert.base64Decode(
    'CgdQYXRoUmVmEikKBHR5cGUYASABKA4yFS5uZXRwaWxvdC52MS5QYXRoVHlwZVIEdHlwZRISCg'
    'RuYW1lGAIgASgJUgRuYW1l');

@$core.Deprecated('Use runtimePolicyDescriptor instead')
const RuntimePolicy$json = {
  '1': 'RuntimePolicy',
  '2': [
    {'1': 'profile_id', '3': 1, '4': 1, '5': 9, '10': 'profileId'},
    {
      '1': 'enabled',
      '3': 2,
      '4': 1,
      '5': 8,
      '9': 0,
      '10': 'enabled',
      '17': true
    },
    {
      '1': 'candidate_paths',
      '3': 3,
      '4': 3,
      '5': 11,
      '6': '.netpilot.v1.PathRef',
      '10': 'candidatePaths'
    },
    {
      '1': 'strategy',
      '3': 4,
      '4': 1,
      '5': 14,
      '6': '.netpilot.v1.RuntimeStrategy',
      '10': 'strategy'
    },
    {
      '1': 'log_level',
      '3': 5,
      '4': 1,
      '5': 14,
      '6': '.netpilot.v1.RuntimeLogLevel',
      '10': 'logLevel'
    },
    {'1': 'cache_ttl_seconds', '3': 6, '4': 1, '5': 3, '10': 'cacheTtlSeconds'},
    {
      '1': 'suspect_threshold',
      '3': 7,
      '4': 1,
      '5': 13,
      '10': 'suspectThreshold'
    },
    {'1': 'probe_timeout_ms', '3': 8, '4': 1, '5': 13, '10': 'probeTimeoutMs'},
    {'1': 'probe_expected', '3': 9, '4': 1, '5': 9, '10': 'probeExpected'},
    {'1': 'bandwidth_bytes', '3': 10, '4': 1, '5': 3, '10': 'bandwidthBytes'},
  ],
  '8': [
    {'1': '_enabled'},
  ],
};

/// Descriptor for `RuntimePolicy`. Decode as a `google.protobuf.DescriptorProto`.
final $typed_data.Uint8List runtimePolicyDescriptor = $convert.base64Decode(
    'Cg1SdW50aW1lUG9saWN5Eh0KCnByb2ZpbGVfaWQYASABKAlSCXByb2ZpbGVJZBIdCgdlbmFibG'
    'VkGAIgASgISABSB2VuYWJsZWSIAQESPQoPY2FuZGlkYXRlX3BhdGhzGAMgAygLMhQubmV0cGls'
    'b3QudjEuUGF0aFJlZlIOY2FuZGlkYXRlUGF0aHMSOAoIc3RyYXRlZ3kYBCABKA4yHC5uZXRwaW'
    'xvdC52MS5SdW50aW1lU3RyYXRlZ3lSCHN0cmF0ZWd5EjkKCWxvZ19sZXZlbBgFIAEoDjIcLm5l'
    'dHBpbG90LnYxLlJ1bnRpbWVMb2dMZXZlbFIIbG9nTGV2ZWwSKgoRY2FjaGVfdHRsX3NlY29uZH'
    'MYBiABKANSD2NhY2hlVHRsU2Vjb25kcxIrChFzdXNwZWN0X3RocmVzaG9sZBgHIAEoDVIQc3Vz'
    'cGVjdFRocmVzaG9sZBIoChBwcm9iZV90aW1lb3V0X21zGAggASgNUg5wcm9iZVRpbWVvdXRNcx'
    'IlCg5wcm9iZV9leHBlY3RlZBgJIAEoCVINcHJvYmVFeHBlY3RlZBInCg9iYW5kd2lkdGhfYnl0'
    'ZXMYCiABKANSDmJhbmR3aWR0aEJ5dGVzQgoKCF9lbmFibGVk');

@$core.Deprecated('Use builtInPolicyRefDescriptor instead')
const BuiltInPolicyRef$json = {
  '1': 'BuiltInPolicyRef',
  '2': [
    {'1': 'id', '3': 1, '4': 1, '5': 9, '10': 'id'},
    {'1': 'version', '3': 2, '4': 1, '5': 13, '10': 'version'},
  ],
};

/// Descriptor for `BuiltInPolicyRef`. Decode as a `google.protobuf.DescriptorProto`.
final $typed_data.Uint8List builtInPolicyRefDescriptor = $convert.base64Decode(
    'ChBCdWlsdEluUG9saWN5UmVmEg4KAmlkGAEgASgJUgJpZBIYCgd2ZXJzaW9uGAIgASgNUgd2ZX'
    'JzaW9u');

@$core.Deprecated('Use routingPolicyIssueDescriptor instead')
const RoutingPolicyIssue$json = {
  '1': 'RoutingPolicyIssue',
  '2': [
    {'1': 'code', '3': 1, '4': 1, '5': 9, '10': 'code'},
    {'1': 'message_key', '3': 2, '4': 1, '5': 9, '10': 'messageKey'},
    {'1': 'field', '3': 3, '4': 1, '5': 9, '10': 'field'},
    {
      '1': 'path',
      '3': 4,
      '4': 1,
      '5': 11,
      '6': '.netpilot.v1.PathRef',
      '10': 'path'
    },
  ],
};

/// Descriptor for `RoutingPolicyIssue`. Decode as a `google.protobuf.DescriptorProto`.
final $typed_data.Uint8List routingPolicyIssueDescriptor = $convert.base64Decode(
    'ChJSb3V0aW5nUG9saWN5SXNzdWUSEgoEY29kZRgBIAEoCVIEY29kZRIfCgttZXNzYWdlX2tleR'
    'gCIAEoCVIKbWVzc2FnZUtleRIUCgVmaWVsZBgDIAEoCVIFZmllbGQSKAoEcGF0aBgEIAEoCzIU'
    'Lm5ldHBpbG90LnYxLlBhdGhSZWZSBHBhdGg=');

@$core.Deprecated('Use routingPolicyBundleDescriptor instead')
const RoutingPolicyBundle$json = {
  '1': 'RoutingPolicyBundle',
  '2': [
    {'1': 'profile_id', '3': 1, '4': 1, '5': 9, '10': 'profileId'},
    {
      '1': 'mode',
      '3': 2,
      '4': 1,
      '5': 14,
      '6': '.netpilot.v1.RoutingPolicyMode',
      '10': 'mode'
    },
    {
      '1': 'built_in',
      '3': 3,
      '4': 1,
      '5': 11,
      '6': '.netpilot.v1.BuiltInPolicyRef',
      '10': 'builtIn'
    },
    {
      '1': 'runtime_policy',
      '3': 4,
      '4': 1,
      '5': 11,
      '6': '.netpilot.v1.RuntimePolicy',
      '10': 'runtimePolicy'
    },
    {
      '1': 'dynamic_rules_enabled',
      '3': 5,
      '4': 1,
      '5': 8,
      '9': 0,
      '10': 'dynamicRulesEnabled',
      '17': true
    },
    {'1': 'policy_sha256', '3': 6, '4': 1, '5': 9, '10': 'policySha256'},
    {
      '1': 'resolved_profile_content_sha256',
      '3': 7,
      '4': 1,
      '5': 9,
      '10': 'resolvedProfileContentSha256'
    },
    {
      '1': 'compatibility',
      '3': 8,
      '4': 1,
      '5': 14,
      '6': '.netpilot.v1.RoutingPolicyCompatibility',
      '10': 'compatibility'
    },
    {
      '1': 'issues',
      '3': 9,
      '4': 3,
      '5': 11,
      '6': '.netpilot.v1.RoutingPolicyIssue',
      '10': 'issues'
    },
    {
      '1': 'migration_state',
      '3': 10,
      '4': 1,
      '5': 14,
      '6': '.netpilot.v1.RoutingPolicyMigrationState',
      '10': 'migrationState'
    },
  ],
  '8': [
    {'1': '_dynamic_rules_enabled'},
  ],
};

/// Descriptor for `RoutingPolicyBundle`. Decode as a `google.protobuf.DescriptorProto`.
final $typed_data.Uint8List routingPolicyBundleDescriptor = $convert.base64Decode(
    'ChNSb3V0aW5nUG9saWN5QnVuZGxlEh0KCnByb2ZpbGVfaWQYASABKAlSCXByb2ZpbGVJZBIyCg'
    'Rtb2RlGAIgASgOMh4ubmV0cGlsb3QudjEuUm91dGluZ1BvbGljeU1vZGVSBG1vZGUSOAoIYnVp'
    'bHRfaW4YAyABKAsyHS5uZXRwaWxvdC52MS5CdWlsdEluUG9saWN5UmVmUgdidWlsdEluEkEKDn'
    'J1bnRpbWVfcG9saWN5GAQgASgLMhoubmV0cGlsb3QudjEuUnVudGltZVBvbGljeVINcnVudGlt'
    'ZVBvbGljeRI3ChVkeW5hbWljX3J1bGVzX2VuYWJsZWQYBSABKAhIAFITZHluYW1pY1J1bGVzRW'
    '5hYmxlZIgBARIjCg1wb2xpY3lfc2hhMjU2GAYgASgJUgxwb2xpY3lTaGEyNTYSRQofcmVzb2x2'
    'ZWRfcHJvZmlsZV9jb250ZW50X3NoYTI1NhgHIAEoCVIccmVzb2x2ZWRQcm9maWxlQ29udGVudF'
    'NoYTI1NhJNCg1jb21wYXRpYmlsaXR5GAggASgOMicubmV0cGlsb3QudjEuUm91dGluZ1BvbGlj'
    'eUNvbXBhdGliaWxpdHlSDWNvbXBhdGliaWxpdHkSNwoGaXNzdWVzGAkgAygLMh8ubmV0cGlsb3'
    'QudjEuUm91dGluZ1BvbGljeUlzc3VlUgZpc3N1ZXMSUQoPbWlncmF0aW9uX3N0YXRlGAogASgO'
    'MigubmV0cGlsb3QudjEuUm91dGluZ1BvbGljeU1pZ3JhdGlvblN0YXRlUg5taWdyYXRpb25TdG'
    'F0ZUIYChZfZHluYW1pY19ydWxlc19lbmFibGVk');

@$core.Deprecated('Use adaptiveRoutingPolicySummaryDescriptor instead')
const AdaptiveRoutingPolicySummary$json = {
  '1': 'AdaptiveRoutingPolicySummary',
  '2': [
    {'1': 'schema_version', '3': 1, '4': 1, '5': 13, '10': 'schemaVersion'},
    {
      '1': 'canonical_policy_sha256',
      '3': 2,
      '4': 1,
      '5': 9,
      '10': 'canonicalPolicySha256'
    },
    {
      '1': 'adaptive_scope',
      '3': 3,
      '4': 1,
      '5': 14,
      '6': '.netpilot.v1.AdaptiveRoutingScope',
      '10': 'adaptiveScope'
    },
    {
      '1': 'enforcement_mode',
      '3': 4,
      '4': 1,
      '5': 14,
      '6': '.netpilot.v1.AdaptiveRoutingEnforcementMode',
      '10': 'enforcementMode'
    },
    {
      '1': 'optimization_enabled',
      '3': 5,
      '4': 1,
      '5': 8,
      '9': 0,
      '10': 'optimizationEnabled',
      '17': true
    },
    {
      '1': 'allowed_path_count',
      '3': 6,
      '4': 1,
      '5': 13,
      '10': 'allowedPathCount'
    },
    {
      '1': 'direct_allowed',
      '3': 7,
      '4': 1,
      '5': 8,
      '9': 1,
      '10': 'directAllowed',
      '17': true
    },
    {
      '1': 'proxy_allowed',
      '3': 8,
      '4': 1,
      '5': 8,
      '9': 2,
      '10': 'proxyAllowed',
      '17': true
    },
    {
      '1': 'connection_fallback_enabled',
      '3': 9,
      '4': 1,
      '5': 8,
      '9': 3,
      '10': 'connectionFallbackEnabled',
      '17': true
    },
    {
      '1': 'max_parallel_attempts',
      '3': 10,
      '4': 1,
      '5': 13,
      '10': 'maxParallelAttempts'
    },
  ],
  '8': [
    {'1': '_optimization_enabled'},
    {'1': '_direct_allowed'},
    {'1': '_proxy_allowed'},
    {'1': '_connection_fallback_enabled'},
  ],
};

/// Descriptor for `AdaptiveRoutingPolicySummary`. Decode as a `google.protobuf.DescriptorProto`.
final $typed_data.Uint8List adaptiveRoutingPolicySummaryDescriptor = $convert.base64Decode(
    'ChxBZGFwdGl2ZVJvdXRpbmdQb2xpY3lTdW1tYXJ5EiUKDnNjaGVtYV92ZXJzaW9uGAEgASgNUg'
    '1zY2hlbWFWZXJzaW9uEjYKF2Nhbm9uaWNhbF9wb2xpY3lfc2hhMjU2GAIgASgJUhVjYW5vbmlj'
    'YWxQb2xpY3lTaGEyNTYSSAoOYWRhcHRpdmVfc2NvcGUYAyABKA4yIS5uZXRwaWxvdC52MS5BZG'
    'FwdGl2ZVJvdXRpbmdTY29wZVINYWRhcHRpdmVTY29wZRJWChBlbmZvcmNlbWVudF9tb2RlGAQg'
    'ASgOMisubmV0cGlsb3QudjEuQWRhcHRpdmVSb3V0aW5nRW5mb3JjZW1lbnRNb2RlUg9lbmZvcm'
    'NlbWVudE1vZGUSNgoUb3B0aW1pemF0aW9uX2VuYWJsZWQYBSABKAhIAFITb3B0aW1pemF0aW9u'
    'RW5hYmxlZIgBARIsChJhbGxvd2VkX3BhdGhfY291bnQYBiABKA1SEGFsbG93ZWRQYXRoQ291bn'
    'QSKgoOZGlyZWN0X2FsbG93ZWQYByABKAhIAVINZGlyZWN0QWxsb3dlZIgBARIoCg1wcm94eV9h'
    'bGxvd2VkGAggASgISAJSDHByb3h5QWxsb3dlZIgBARJDChtjb25uZWN0aW9uX2ZhbGxiYWNrX2'
    'VuYWJsZWQYCSABKAhIA1IZY29ubmVjdGlvbkZhbGxiYWNrRW5hYmxlZIgBARIyChVtYXhfcGFy'
    'YWxsZWxfYXR0ZW1wdHMYCiABKA1SE21heFBhcmFsbGVsQXR0ZW1wdHNCFwoVX29wdGltaXphdG'
    'lvbl9lbmFibGVkQhEKD19kaXJlY3RfYWxsb3dlZEIQCg5fcHJveHlfYWxsb3dlZEIeChxfY29u'
    'bmVjdGlvbl9mYWxsYmFja19lbmFibGVk');

@$core.Deprecated('Use adaptiveRoutingMigrationPreviewDescriptor instead')
const AdaptiveRoutingMigrationPreview$json = {
  '1': 'AdaptiveRoutingMigrationPreview',
  '2': [
    {
      '1': 'state',
      '3': 1,
      '4': 1,
      '5': 14,
      '6': '.netpilot.v1.AdaptiveRoutingMigrationState',
      '10': 'state'
    },
    {
      '1': 'source_model_version',
      '3': 2,
      '4': 1,
      '5': 13,
      '10': 'sourceModelVersion'
    },
    {
      '1': 'target_model_version',
      '3': 3,
      '4': 1,
      '5': 13,
      '10': 'targetModelVersion'
    },
    {
      '1': 'target_built_in',
      '3': 4,
      '4': 1,
      '5': 11,
      '6': '.netpilot.v1.BuiltInPolicyRef',
      '10': 'targetBuiltIn'
    },
    {
      '1': 'current_canonical_policy_sha256',
      '3': 5,
      '4': 1,
      '5': 9,
      '10': 'currentCanonicalPolicySha256'
    },
    {
      '1': 'target_canonical_policy_sha256',
      '3': 6,
      '4': 1,
      '5': 9,
      '10': 'targetCanonicalPolicySha256'
    },
    {
      '1': 'behavior_equivalent',
      '3': 7,
      '4': 1,
      '5': 8,
      '9': 0,
      '10': 'behaviorEquivalent',
      '17': true
    },
    {
      '1': 'selected_proxy_path',
      '3': 8,
      '4': 1,
      '5': 11,
      '6': '.netpilot.v1.PathRef',
      '10': 'selectedProxyPath'
    },
  ],
  '8': [
    {'1': '_behavior_equivalent'},
  ],
};

/// Descriptor for `AdaptiveRoutingMigrationPreview`. Decode as a `google.protobuf.DescriptorProto`.
final $typed_data.Uint8List adaptiveRoutingMigrationPreviewDescriptor = $convert.base64Decode(
    'Ch9BZGFwdGl2ZVJvdXRpbmdNaWdyYXRpb25QcmV2aWV3EkAKBXN0YXRlGAEgASgOMioubmV0cG'
    'lsb3QudjEuQWRhcHRpdmVSb3V0aW5nTWlncmF0aW9uU3RhdGVSBXN0YXRlEjAKFHNvdXJjZV9t'
    'b2RlbF92ZXJzaW9uGAIgASgNUhJzb3VyY2VNb2RlbFZlcnNpb24SMAoUdGFyZ2V0X21vZGVsX3'
    'ZlcnNpb24YAyABKA1SEnRhcmdldE1vZGVsVmVyc2lvbhJFCg90YXJnZXRfYnVpbHRfaW4YBCAB'
    'KAsyHS5uZXRwaWxvdC52MS5CdWlsdEluUG9saWN5UmVmUg10YXJnZXRCdWlsdEluEkUKH2N1cn'
    'JlbnRfY2Fub25pY2FsX3BvbGljeV9zaGEyNTYYBSABKAlSHGN1cnJlbnRDYW5vbmljYWxQb2xp'
    'Y3lTaGEyNTYSQwoedGFyZ2V0X2Nhbm9uaWNhbF9wb2xpY3lfc2hhMjU2GAYgASgJUht0YXJnZX'
    'RDYW5vbmljYWxQb2xpY3lTaGEyNTYSNAoTYmVoYXZpb3JfZXF1aXZhbGVudBgHIAEoCEgAUhJi'
    'ZWhhdmlvckVxdWl2YWxlbnSIAQESRAoTc2VsZWN0ZWRfcHJveHlfcGF0aBgIIAEoCzIULm5ldH'
    'BpbG90LnYxLlBhdGhSZWZSEXNlbGVjdGVkUHJveHlQYXRoQhYKFF9iZWhhdmlvcl9lcXVpdmFs'
    'ZW50');

@$core.Deprecated('Use adaptiveRoutePlanStatusDescriptor instead')
const AdaptiveRoutePlanStatus$json = {
  '1': 'AdaptiveRoutePlanStatus',
  '2': [
    {
      '1': 'installed',
      '3': 1,
      '4': 1,
      '5': 8,
      '9': 0,
      '10': 'installed',
      '17': true
    },
    {'1': 'profile_id', '3': 2, '4': 1, '5': 9, '10': 'profileId'},
    {
      '1': 'profile_content_sha256',
      '3': 3,
      '4': 1,
      '5': 9,
      '10': 'profileContentSha256'
    },
    {
      '1': 'canonical_policy_sha256',
      '3': 4,
      '4': 1,
      '5': 9,
      '10': 'canonicalPolicySha256'
    },
    {
      '1': 'network_context_id',
      '3': 5,
      '4': 1,
      '5': 9,
      '10': 'networkContextId'
    },
    {'1': 'generation', '3': 6, '4': 1, '5': 4, '10': 'generation'},
    {'1': 'plan_count', '3': 7, '4': 1, '5': 13, '10': 'planCount'},
    {
      '1': 'dropped_plan_count',
      '3': 8,
      '4': 1,
      '5': 13,
      '10': 'droppedPlanCount'
    },
    {
      '1': 'primary',
      '3': 9,
      '4': 1,
      '5': 11,
      '6': '.netpilot.v1.PathRef',
      '10': 'primary'
    },
    {
      '1': 'secondary',
      '3': 10,
      '4': 1,
      '5': 11,
      '6': '.netpilot.v1.PathRef',
      '10': 'secondary'
    },
    {'1': 'confidence_bps', '3': 11, '4': 1, '5': 13, '10': 'confidenceBps'},
    {
      '1': 'valid_until_unix_ms',
      '3': 12,
      '4': 1,
      '5': 3,
      '10': 'validUntilUnixMs'
    },
    {'1': 'hedge_delay_ms', '3': 13, '4': 1, '5': 13, '10': 'hedgeDelayMs'},
    {
      '1': 'eligible_candidate_count',
      '3': 14,
      '4': 1,
      '5': 13,
      '10': 'eligibleCandidateCount'
    },
    {
      '1': 'constraint_class',
      '3': 15,
      '4': 1,
      '5': 14,
      '6': '.netpilot.v1.AdaptiveRouteConstraintClass',
      '10': 'constraintClass'
    },
    {
      '1': 'constraint_source',
      '3': 16,
      '4': 1,
      '5': 14,
      '6': '.netpilot.v1.AdaptiveRouteConstraintSource',
      '10': 'constraintSource'
    },
    {
      '1': 'enforcement_mode',
      '3': 17,
      '4': 1,
      '5': 14,
      '6': '.netpilot.v1.AdaptiveRoutingEnforcementMode',
      '10': 'enforcementMode'
    },
    {
      '1': 'reason',
      '3': 18,
      '4': 1,
      '5': 14,
      '6': '.netpilot.v1.AdaptiveRoutePlanReason',
      '10': 'reason'
    },
    {
      '1': 'default_entry_absent',
      '3': 19,
      '4': 1,
      '5': 8,
      '10': 'defaultEntryAbsent'
    },
    {
      '1': 'catalog_identity_sha256',
      '3': 20,
      '4': 1,
      '5': 9,
      '10': 'catalogIdentitySha256'
    },
    {'1': 'template_count', '3': 21, '4': 1, '5': 13, '10': 'templateCount'},
    {
      '1': 'target_plan_count',
      '3': 22,
      '4': 1,
      '5': 13,
      '10': 'targetPlanCount'
    },
    {
      '1': 'overlay_plan_count',
      '3': 23,
      '4': 1,
      '5': 13,
      '10': 'overlayPlanCount'
    },
    {
      '1': 'temporary_plan_count',
      '3': 24,
      '4': 1,
      '5': 13,
      '10': 'temporaryPlanCount'
    },
    {
      '1': 'persistent_plan_count',
      '3': 25,
      '4': 1,
      '5': 13,
      '10': 'persistentPlanCount'
    },
    {
      '1': 'fixed_operation_count',
      '3': 26,
      '4': 1,
      '5': 13,
      '10': 'fixedOperationCount'
    },
  ],
  '8': [
    {'1': '_installed'},
  ],
};

/// Descriptor for `AdaptiveRoutePlanStatus`. Decode as a `google.protobuf.DescriptorProto`.
final $typed_data.Uint8List adaptiveRoutePlanStatusDescriptor = $convert.base64Decode(
    'ChdBZGFwdGl2ZVJvdXRlUGxhblN0YXR1cxIhCglpbnN0YWxsZWQYASABKAhIAFIJaW5zdGFsbG'
    'VkiAEBEh0KCnByb2ZpbGVfaWQYAiABKAlSCXByb2ZpbGVJZBI0ChZwcm9maWxlX2NvbnRlbnRf'
    'c2hhMjU2GAMgASgJUhRwcm9maWxlQ29udGVudFNoYTI1NhI2ChdjYW5vbmljYWxfcG9saWN5X3'
    'NoYTI1NhgEIAEoCVIVY2Fub25pY2FsUG9saWN5U2hhMjU2EiwKEm5ldHdvcmtfY29udGV4dF9p'
    'ZBgFIAEoCVIQbmV0d29ya0NvbnRleHRJZBIeCgpnZW5lcmF0aW9uGAYgASgEUgpnZW5lcmF0aW'
    '9uEh0KCnBsYW5fY291bnQYByABKA1SCXBsYW5Db3VudBIsChJkcm9wcGVkX3BsYW5fY291bnQY'
    'CCABKA1SEGRyb3BwZWRQbGFuQ291bnQSLgoHcHJpbWFyeRgJIAEoCzIULm5ldHBpbG90LnYxLl'
    'BhdGhSZWZSB3ByaW1hcnkSMgoJc2Vjb25kYXJ5GAogASgLMhQubmV0cGlsb3QudjEuUGF0aFJl'
    'ZlIJc2Vjb25kYXJ5EiUKDmNvbmZpZGVuY2VfYnBzGAsgASgNUg1jb25maWRlbmNlQnBzEi0KE3'
    'ZhbGlkX3VudGlsX3VuaXhfbXMYDCABKANSEHZhbGlkVW50aWxVbml4TXMSJAoOaGVkZ2VfZGVs'
    'YXlfbXMYDSABKA1SDGhlZGdlRGVsYXlNcxI4ChhlbGlnaWJsZV9jYW5kaWRhdGVfY291bnQYDi'
    'ABKA1SFmVsaWdpYmxlQ2FuZGlkYXRlQ291bnQSVAoQY29uc3RyYWludF9jbGFzcxgPIAEoDjIp'
    'Lm5ldHBpbG90LnYxLkFkYXB0aXZlUm91dGVDb25zdHJhaW50Q2xhc3NSD2NvbnN0cmFpbnRDbG'
    'FzcxJXChFjb25zdHJhaW50X3NvdXJjZRgQIAEoDjIqLm5ldHBpbG90LnYxLkFkYXB0aXZlUm91'
    'dGVDb25zdHJhaW50U291cmNlUhBjb25zdHJhaW50U291cmNlElYKEGVuZm9yY2VtZW50X21vZG'
    'UYESABKA4yKy5uZXRwaWxvdC52MS5BZGFwdGl2ZVJvdXRpbmdFbmZvcmNlbWVudE1vZGVSD2Vu'
    'Zm9yY2VtZW50TW9kZRI8CgZyZWFzb24YEiABKA4yJC5uZXRwaWxvdC52MS5BZGFwdGl2ZVJvdX'
    'RlUGxhblJlYXNvblIGcmVhc29uEjAKFGRlZmF1bHRfZW50cnlfYWJzZW50GBMgASgIUhJkZWZh'
    'dWx0RW50cnlBYnNlbnQSNgoXY2F0YWxvZ19pZGVudGl0eV9zaGEyNTYYFCABKAlSFWNhdGFsb2'
    'dJZGVudGl0eVNoYTI1NhIlCg50ZW1wbGF0ZV9jb3VudBgVIAEoDVINdGVtcGxhdGVDb3VudBIq'
    'ChF0YXJnZXRfcGxhbl9jb3VudBgWIAEoDVIPdGFyZ2V0UGxhbkNvdW50EiwKEm92ZXJsYXlfcG'
    'xhbl9jb3VudBgXIAEoDVIQb3ZlcmxheVBsYW5Db3VudBIwChR0ZW1wb3JhcnlfcGxhbl9jb3Vu'
    'dBgYIAEoDVISdGVtcG9yYXJ5UGxhbkNvdW50EjIKFXBlcnNpc3RlbnRfcGxhbl9jb3VudBgZIA'
    'EoDVITcGVyc2lzdGVudFBsYW5Db3VudBIyChVmaXhlZF9vcGVyYXRpb25fY291bnQYGiABKA1S'
    'E2ZpeGVkT3BlcmF0aW9uQ291bnRCDAoKX2luc3RhbGxlZA==');

@$core.Deprecated('Use adaptiveRoutePlanOutcomeDescriptor instead')
const AdaptiveRoutePlanOutcome$json = {
  '1': 'AdaptiveRoutePlanOutcome',
  '2': [
    {'1': 'generation', '3': 1, '4': 1, '5': 4, '10': 'generation'},
    {
      '1': 'recommended_adapter',
      '3': 2,
      '4': 1,
      '5': 9,
      '10': 'recommendedAdapter'
    },
    {'1': 'winner_adapter', '3': 3, '4': 1, '5': 9, '10': 'winnerAdapter'},
    {
      '1': 'failed_candidate_count',
      '3': 4,
      '4': 1,
      '5': 13,
      '10': 'failedCandidateCount'
    },
    {'1': 'hedged', '3': 5, '4': 1, '5': 8, '9': 0, '10': 'hedged', '17': true},
    {'1': 'observed_unix_ms', '3': 6, '4': 1, '5': 3, '10': 'observedUnixMs'},
  ],
  '8': [
    {'1': '_hedged'},
  ],
};

/// Descriptor for `AdaptiveRoutePlanOutcome`. Decode as a `google.protobuf.DescriptorProto`.
final $typed_data.Uint8List adaptiveRoutePlanOutcomeDescriptor = $convert.base64Decode(
    'ChhBZGFwdGl2ZVJvdXRlUGxhbk91dGNvbWUSHgoKZ2VuZXJhdGlvbhgBIAEoBFIKZ2VuZXJhdG'
    'lvbhIvChNyZWNvbW1lbmRlZF9hZGFwdGVyGAIgASgJUhJyZWNvbW1lbmRlZEFkYXB0ZXISJQoO'
    'd2lubmVyX2FkYXB0ZXIYAyABKAlSDXdpbm5lckFkYXB0ZXISNAoWZmFpbGVkX2NhbmRpZGF0ZV'
    '9jb3VudBgEIAEoDVIUZmFpbGVkQ2FuZGlkYXRlQ291bnQSGwoGaGVkZ2VkGAUgASgISABSBmhl'
    'ZGdlZIgBARIoChBvYnNlcnZlZF91bml4X21zGAYgASgDUg5vYnNlcnZlZFVuaXhNc0IJCgdfaG'
    'VkZ2Vk');

@$core.Deprecated('Use routingPolicyEvidenceDescriptor instead')
const RoutingPolicyEvidence$json = {
  '1': 'RoutingPolicyEvidence',
  '2': [
    {'1': 'policy_sha256', '3': 1, '4': 1, '5': 9, '10': 'policySha256'},
    {
      '1': 'mode',
      '3': 2,
      '4': 1,
      '5': 14,
      '6': '.netpilot.v1.RoutingPolicyMode',
      '10': 'mode'
    },
    {
      '1': 'built_in',
      '3': 3,
      '4': 1,
      '5': 11,
      '6': '.netpilot.v1.BuiltInPolicyRef',
      '10': 'builtIn'
    },
    {
      '1': 'dynamic_rules_enabled',
      '3': 4,
      '4': 1,
      '5': 8,
      '9': 0,
      '10': 'dynamicRulesEnabled',
      '17': true
    },
    {
      '1': 'profile_content_sha256',
      '3': 5,
      '4': 1,
      '5': 9,
      '10': 'profileContentSha256'
    },
  ],
  '8': [
    {'1': '_dynamic_rules_enabled'},
  ],
};

/// Descriptor for `RoutingPolicyEvidence`. Decode as a `google.protobuf.DescriptorProto`.
final $typed_data.Uint8List routingPolicyEvidenceDescriptor = $convert.base64Decode(
    'ChVSb3V0aW5nUG9saWN5RXZpZGVuY2USIwoNcG9saWN5X3NoYTI1NhgBIAEoCVIMcG9saWN5U2'
    'hhMjU2EjIKBG1vZGUYAiABKA4yHi5uZXRwaWxvdC52MS5Sb3V0aW5nUG9saWN5TW9kZVIEbW9k'
    'ZRI4CghidWlsdF9pbhgDIAEoCzIdLm5ldHBpbG90LnYxLkJ1aWx0SW5Qb2xpY3lSZWZSB2J1aW'
    'x0SW4SNwoVZHluYW1pY19ydWxlc19lbmFibGVkGAQgASgISABSE2R5bmFtaWNSdWxlc0VuYWJs'
    'ZWSIAQESNAoWcHJvZmlsZV9jb250ZW50X3NoYTI1NhgFIAEoCVIUcHJvZmlsZUNvbnRlbnRTaG'
    'EyNTZCGAoWX2R5bmFtaWNfcnVsZXNfZW5hYmxlZA==');

@$core.Deprecated('Use routingPolicyImpactDescriptor instead')
const RoutingPolicyImpact$json = {
  '1': 'RoutingPolicyImpact',
  '2': [
    {
      '1': 'old_profile_content_sha256',
      '3': 1,
      '4': 1,
      '5': 9,
      '10': 'oldProfileContentSha256'
    },
    {
      '1': 'new_profile_content_sha256',
      '3': 2,
      '4': 1,
      '5': 9,
      '10': 'newProfileContentSha256'
    },
    {'1': 'old_policy_sha256', '3': 3, '4': 1, '5': 9, '10': 'oldPolicySha256'},
    {'1': 'new_policy_sha256', '3': 4, '4': 1, '5': 9, '10': 'newPolicySha256'},
    {
      '1': 'compatibility',
      '3': 5,
      '4': 1,
      '5': 14,
      '6': '.netpilot.v1.RoutingPolicyCompatibility',
      '10': 'compatibility'
    },
    {
      '1': 'issues',
      '3': 6,
      '4': 3,
      '5': 11,
      '6': '.netpilot.v1.RoutingPolicyIssue',
      '10': 'issues'
    },
    {
      '1': 'requires_user_decision',
      '3': 7,
      '4': 1,
      '5': 8,
      '10': 'requiresUserDecision'
    },
  ],
};

/// Descriptor for `RoutingPolicyImpact`. Decode as a `google.protobuf.DescriptorProto`.
final $typed_data.Uint8List routingPolicyImpactDescriptor = $convert.base64Decode(
    'ChNSb3V0aW5nUG9saWN5SW1wYWN0EjsKGm9sZF9wcm9maWxlX2NvbnRlbnRfc2hhMjU2GAEgAS'
    'gJUhdvbGRQcm9maWxlQ29udGVudFNoYTI1NhI7ChpuZXdfcHJvZmlsZV9jb250ZW50X3NoYTI1'
    'NhgCIAEoCVIXbmV3UHJvZmlsZUNvbnRlbnRTaGEyNTYSKgoRb2xkX3BvbGljeV9zaGEyNTYYAy'
    'ABKAlSD29sZFBvbGljeVNoYTI1NhIqChFuZXdfcG9saWN5X3NoYTI1NhgEIAEoCVIPbmV3UG9s'
    'aWN5U2hhMjU2Ek0KDWNvbXBhdGliaWxpdHkYBSABKA4yJy5uZXRwaWxvdC52MS5Sb3V0aW5nUG'
    '9saWN5Q29tcGF0aWJpbGl0eVINY29tcGF0aWJpbGl0eRI3CgZpc3N1ZXMYBiADKAsyHy5uZXRw'
    'aWxvdC52MS5Sb3V0aW5nUG9saWN5SXNzdWVSBmlzc3VlcxI0ChZyZXF1aXJlc191c2VyX2RlY2'
    'lzaW9uGAcgASgIUhRyZXF1aXJlc1VzZXJEZWNpc2lvbg==');

@$core.Deprecated('Use ruleOverlayDescriptor instead')
const RuleOverlay$json = {
  '1': 'RuleOverlay',
  '2': [
    {'1': 'id', '3': 1, '4': 1, '5': 9, '10': 'id'},
    {'1': 'profile_id', '3': 2, '4': 1, '5': 9, '10': 'profileId'},
    {'1': 'name', '3': 3, '4': 1, '5': 9, '10': 'name'},
    {'1': 'enabled', '3': 4, '4': 1, '5': 8, '10': 'enabled'},
    {'1': 'kind', '3': 5, '4': 1, '5': 9, '10': 'kind'},
    {'1': 'value', '3': 6, '4': 1, '5': 9, '10': 'value'},
    {
      '1': 'candidate_paths',
      '3': 7,
      '4': 3,
      '5': 11,
      '6': '.netpilot.v1.PathRef',
      '10': 'candidatePaths'
    },
    {
      '1': 'strategy',
      '3': 8,
      '4': 1,
      '5': 14,
      '6': '.netpilot.v1.RuntimeStrategy',
      '10': 'strategy'
    },
    {'1': 'cache_ttl_seconds', '3': 9, '4': 1, '5': 3, '10': 'cacheTtlSeconds'},
    {
      '1': 'fixed_path',
      '3': 10,
      '4': 1,
      '5': 11,
      '6': '.netpilot.v1.PathRef',
      '9': 0,
      '10': 'fixedPath',
      '17': true
    },
    {
      '1': 'created_unix_seconds',
      '3': 11,
      '4': 1,
      '5': 3,
      '10': 'createdUnixSeconds'
    },
    {
      '1': 'updated_unix_seconds',
      '3': 12,
      '4': 1,
      '5': 3,
      '10': 'updatedUnixSeconds'
    },
  ],
  '8': [
    {'1': '_fixed_path'},
  ],
};

/// Descriptor for `RuleOverlay`. Decode as a `google.protobuf.DescriptorProto`.
final $typed_data.Uint8List ruleOverlayDescriptor = $convert.base64Decode(
    'CgtSdWxlT3ZlcmxheRIOCgJpZBgBIAEoCVICaWQSHQoKcHJvZmlsZV9pZBgCIAEoCVIJcHJvZm'
    'lsZUlkEhIKBG5hbWUYAyABKAlSBG5hbWUSGAoHZW5hYmxlZBgEIAEoCFIHZW5hYmxlZBISCgRr'
    'aW5kGAUgASgJUgRraW5kEhQKBXZhbHVlGAYgASgJUgV2YWx1ZRI9Cg9jYW5kaWRhdGVfcGF0aH'
    'MYByADKAsyFC5uZXRwaWxvdC52MS5QYXRoUmVmUg5jYW5kaWRhdGVQYXRocxI4CghzdHJhdGVn'
    'eRgIIAEoDjIcLm5ldHBpbG90LnYxLlJ1bnRpbWVTdHJhdGVneVIIc3RyYXRlZ3kSKgoRY2FjaG'
    'VfdHRsX3NlY29uZHMYCSABKANSD2NhY2hlVHRsU2Vjb25kcxI4CgpmaXhlZF9wYXRoGAogASgL'
    'MhQubmV0cGlsb3QudjEuUGF0aFJlZkgAUglmaXhlZFBhdGiIAQESMAoUY3JlYXRlZF91bml4X3'
    'NlY29uZHMYCyABKANSEmNyZWF0ZWRVbml4U2Vjb25kcxIwChR1cGRhdGVkX3VuaXhfc2Vjb25k'
    'cxgMIAEoA1ISdXBkYXRlZFVuaXhTZWNvbmRzQg0KC19maXhlZF9wYXRo');

@$core.Deprecated('Use decisionCacheDescriptor instead')
const DecisionCache$json = {
  '1': 'DecisionCache',
  '2': [
    {'1': 'id', '3': 1, '4': 1, '5': 9, '10': 'id'},
    {'1': 'profile_id', '3': 2, '4': 1, '5': 9, '10': 'profileId'},
    {'1': 'match_kind', '3': 3, '4': 1, '5': 9, '10': 'matchKind'},
    {'1': 'match_value', '3': 4, '4': 1, '5': 9, '10': 'matchValue'},
    {
      '1': 'selected_path',
      '3': 5,
      '4': 1,
      '5': 11,
      '6': '.netpilot.v1.PathRef',
      '10': 'selectedPath'
    },
    {
      '1': 'strategy',
      '3': 6,
      '4': 1,
      '5': 14,
      '6': '.netpilot.v1.RuntimeStrategy',
      '10': 'strategy'
    },
    {'1': 'reason', '3': 7, '4': 1, '5': 9, '10': 'reason'},
    {'1': 'confidence', '3': 8, '4': 1, '5': 1, '10': 'confidence'},
    {'1': 'latency_ms', '3': 9, '4': 1, '5': 3, '10': 'latencyMs'},
    {'1': 'throughput_bps', '3': 10, '4': 1, '5': 3, '10': 'throughputBps'},
    {'1': 'success_rate', '3': 11, '4': 1, '5': 1, '10': 'successRate'},
    {'1': 'source', '3': 12, '4': 1, '5': 9, '10': 'source'},
    {'1': 'sample_count', '3': 13, '4': 1, '5': 13, '10': 'sampleCount'},
    {
      '1': 'last_sample_unix_seconds',
      '3': 14,
      '4': 1,
      '5': 3,
      '10': 'lastSampleUnixSeconds'
    },
    {
      '1': 'created_unix_seconds',
      '3': 15,
      '4': 1,
      '5': 3,
      '10': 'createdUnixSeconds'
    },
    {
      '1': 'updated_unix_seconds',
      '3': 16,
      '4': 1,
      '5': 3,
      '10': 'updatedUnixSeconds'
    },
    {
      '1': 'expires_unix_seconds',
      '3': 17,
      '4': 1,
      '5': 3,
      '10': 'expiresUnixSeconds'
    },
  ],
};

/// Descriptor for `DecisionCache`. Decode as a `google.protobuf.DescriptorProto`.
final $typed_data.Uint8List decisionCacheDescriptor = $convert.base64Decode(
    'Cg1EZWNpc2lvbkNhY2hlEg4KAmlkGAEgASgJUgJpZBIdCgpwcm9maWxlX2lkGAIgASgJUglwcm'
    '9maWxlSWQSHQoKbWF0Y2hfa2luZBgDIAEoCVIJbWF0Y2hLaW5kEh8KC21hdGNoX3ZhbHVlGAQg'
    'ASgJUgptYXRjaFZhbHVlEjkKDXNlbGVjdGVkX3BhdGgYBSABKAsyFC5uZXRwaWxvdC52MS5QYX'
    'RoUmVmUgxzZWxlY3RlZFBhdGgSOAoIc3RyYXRlZ3kYBiABKA4yHC5uZXRwaWxvdC52MS5SdW50'
    'aW1lU3RyYXRlZ3lSCHN0cmF0ZWd5EhYKBnJlYXNvbhgHIAEoCVIGcmVhc29uEh4KCmNvbmZpZG'
    'VuY2UYCCABKAFSCmNvbmZpZGVuY2USHQoKbGF0ZW5jeV9tcxgJIAEoA1IJbGF0ZW5jeU1zEiUK'
    'DnRocm91Z2hwdXRfYnBzGAogASgDUg10aHJvdWdocHV0QnBzEiEKDHN1Y2Nlc3NfcmF0ZRgLIA'
    'EoAVILc3VjY2Vzc1JhdGUSFgoGc291cmNlGAwgASgJUgZzb3VyY2USIQoMc2FtcGxlX2NvdW50'
    'GA0gASgNUgtzYW1wbGVDb3VudBI3ChhsYXN0X3NhbXBsZV91bml4X3NlY29uZHMYDiABKANSFW'
    'xhc3RTYW1wbGVVbml4U2Vjb25kcxIwChRjcmVhdGVkX3VuaXhfc2Vjb25kcxgPIAEoA1ISY3Jl'
    'YXRlZFVuaXhTZWNvbmRzEjAKFHVwZGF0ZWRfdW5peF9zZWNvbmRzGBAgASgDUhJ1cGRhdGVkVW'
    '5peFNlY29uZHMSMAoUZXhwaXJlc191bml4X3NlY29uZHMYESABKANSEmV4cGlyZXNVbml4U2Vj'
    'b25kcw==');

@$core.Deprecated('Use runtimeTransferWindowDescriptor instead')
const RuntimeTransferWindow$json = {
  '1': 'RuntimeTransferWindow',
  '2': [
    {'1': 'sequence', '3': 1, '4': 1, '5': 3, '10': 'sequence'},
    {'1': 'started_unix_ns', '3': 2, '4': 1, '5': 3, '10': 'startedUnixNs'},
    {'1': 'observed_unix_ns', '3': 3, '4': 1, '5': 3, '10': 'observedUnixNs'},
    {'1': 'elapsed_ns', '3': 4, '4': 1, '5': 3, '10': 'elapsedNs'},
    {
      '1': 'upload_start_bytes',
      '3': 5,
      '4': 1,
      '5': 3,
      '10': 'uploadStartBytes'
    },
    {'1': 'upload_end_bytes', '3': 6, '4': 1, '5': 3, '10': 'uploadEndBytes'},
    {
      '1': 'download_start_bytes',
      '3': 7,
      '4': 1,
      '5': 3,
      '10': 'downloadStartBytes'
    },
    {
      '1': 'download_end_bytes',
      '3': 8,
      '4': 1,
      '5': 3,
      '10': 'downloadEndBytes'
    },
    {'1': 'terminal', '3': 9, '4': 1, '5': 8, '10': 'terminal'},
  ],
};

/// Descriptor for `RuntimeTransferWindow`. Decode as a `google.protobuf.DescriptorProto`.
final $typed_data.Uint8List runtimeTransferWindowDescriptor = $convert.base64Decode(
    'ChVSdW50aW1lVHJhbnNmZXJXaW5kb3cSGgoIc2VxdWVuY2UYASABKANSCHNlcXVlbmNlEiYKD3'
    'N0YXJ0ZWRfdW5peF9ucxgCIAEoA1INc3RhcnRlZFVuaXhOcxIoChBvYnNlcnZlZF91bml4X25z'
    'GAMgASgDUg5vYnNlcnZlZFVuaXhOcxIdCgplbGFwc2VkX25zGAQgASgDUgllbGFwc2VkTnMSLA'
    'oSdXBsb2FkX3N0YXJ0X2J5dGVzGAUgASgDUhB1cGxvYWRTdGFydEJ5dGVzEigKEHVwbG9hZF9l'
    'bmRfYnl0ZXMYBiABKANSDnVwbG9hZEVuZEJ5dGVzEjAKFGRvd25sb2FkX3N0YXJ0X2J5dGVzGA'
    'cgASgDUhJkb3dubG9hZFN0YXJ0Qnl0ZXMSLAoSZG93bmxvYWRfZW5kX2J5dGVzGAggASgDUhBk'
    'b3dubG9hZEVuZEJ5dGVzEhoKCHRlcm1pbmFsGAkgASgIUgh0ZXJtaW5hbA==');

@$core.Deprecated('Use runtimeTransferObservationDescriptor instead')
const RuntimeTransferObservation$json = {
  '1': 'RuntimeTransferObservation',
  '2': [
    {
      '1': 'native_owner_epoch',
      '3': 1,
      '4': 1,
      '5': 9,
      '10': 'nativeOwnerEpoch'
    },
    {'1': 'attempt_id', '3': 2, '4': 1, '5': 9, '10': 'attemptId'},
    {
      '1': 'windows',
      '3': 3,
      '4': 3,
      '5': 11,
      '6': '.netpilot.v1.RuntimeTransferWindow',
      '10': 'windows'
    },
  ],
};

/// Descriptor for `RuntimeTransferObservation`. Decode as a `google.protobuf.DescriptorProto`.
final $typed_data.Uint8List runtimeTransferObservationDescriptor = $convert.base64Decode(
    'ChpSdW50aW1lVHJhbnNmZXJPYnNlcnZhdGlvbhIsChJuYXRpdmVfb3duZXJfZXBvY2gYASABKA'
    'lSEG5hdGl2ZU93bmVyRXBvY2gSHQoKYXR0ZW1wdF9pZBgCIAEoCVIJYXR0ZW1wdElkEjwKB3dp'
    'bmRvd3MYAyADKAsyIi5uZXRwaWxvdC52MS5SdW50aW1lVHJhbnNmZXJXaW5kb3dSB3dpbmRvd3'
    'M=');

@$core.Deprecated('Use runtimeRouteDecisionDescriptor instead')
const RuntimeRouteDecision$json = {
  '1': 'RuntimeRouteDecision',
  '2': [
    {'1': 'original_adapter', '3': 1, '4': 1, '5': 9, '10': 'originalAdapter'},
    {'1': 'original_leaf', '3': 2, '4': 1, '5': 9, '10': 'originalLeaf'},
    {
      '1': 'reason',
      '3': 3,
      '4': 1,
      '5': 14,
      '6': '.netpilot.v1.RuntimeRouteChangeReason',
      '10': 'reason'
    },
    {'1': 'grant_sha256', '3': 4, '4': 1, '5': 9, '10': 'grantSha256'},
  ],
};

/// Descriptor for `RuntimeRouteDecision`. Decode as a `google.protobuf.DescriptorProto`.
final $typed_data.Uint8List runtimeRouteDecisionDescriptor = $convert.base64Decode(
    'ChRSdW50aW1lUm91dGVEZWNpc2lvbhIpChBvcmlnaW5hbF9hZGFwdGVyGAEgASgJUg9vcmlnaW'
    '5hbEFkYXB0ZXISIwoNb3JpZ2luYWxfbGVhZhgCIAEoCVIMb3JpZ2luYWxMZWFmEj0KBnJlYXNv'
    'bhgDIAEoDjIlLm5ldHBpbG90LnYxLlJ1bnRpbWVSb3V0ZUNoYW5nZVJlYXNvblIGcmVhc29uEi'
    'EKDGdyYW50X3NoYTI1NhgEIAEoCVILZ3JhbnRTaGEyNTY=');

@$core.Deprecated('Use runtimeObservationDescriptor instead')
const RuntimeObservation$json = {
  '1': 'RuntimeObservation',
  '2': [
    {'1': 'id', '3': 1, '4': 1, '5': 9, '10': 'id'},
    {'1': 'profile_id', '3': 2, '4': 1, '5': 9, '10': 'profileId'},
    {'1': 'state', '3': 3, '4': 1, '5': 9, '10': 'state'},
    {'1': 'host', '3': 4, '4': 1, '5': 9, '10': 'host'},
    {'1': 'destination', '3': 5, '4': 1, '5': 9, '10': 'destination'},
    {'1': 'rule', '3': 6, '4': 1, '5': 9, '10': 'rule'},
    {'1': 'outbound', '3': 7, '4': 1, '5': 9, '10': 'outbound'},
    {'1': 'outbound_type', '3': 8, '4': 1, '5': 9, '10': 'outboundType'},
    {'1': 'chain', '3': 9, '4': 3, '5': 9, '10': 'chain'},
    {'1': 'upload_bytes', '3': 10, '4': 1, '5': 3, '10': 'uploadBytes'},
    {'1': 'download_bytes', '3': 11, '4': 1, '5': 3, '10': 'downloadBytes'},
    {
      '1': 'created_unix_seconds',
      '3': 12,
      '4': 1,
      '5': 3,
      '10': 'createdUnixSeconds'
    },
    {
      '1': 'observed_unix_seconds',
      '3': 13,
      '4': 1,
      '5': 3,
      '10': 'observedUnixSeconds'
    },
    {
      '1': 'closed_unix_seconds',
      '3': 14,
      '4': 1,
      '5': 3,
      '10': 'closedUnixSeconds'
    },
    {'1': 'suspect', '3': 15, '4': 1, '5': 8, '10': 'suspect'},
    {'1': 'reason', '3': 16, '4': 1, '5': 9, '10': 'reason'},
    {
      '1': 'provenance',
      '3': 17,
      '4': 1,
      '5': 11,
      '6': '.netpilot.v1.RuntimeEvidenceProvenance',
      '10': 'provenance'
    },
    {'1': 'network', '3': 18, '4': 1, '5': 9, '10': 'network'},
    {
      '1': 'transfer',
      '3': 19,
      '4': 1,
      '5': 11,
      '6': '.netpilot.v1.RuntimeTransferObservation',
      '10': 'transfer'
    },
    {
      '1': 'route_source',
      '3': 20,
      '4': 1,
      '5': 14,
      '6': '.netpilot.v1.RuntimeRouteSource',
      '10': 'routeSource'
    },
    {
      '1': 'route_decision',
      '3': 21,
      '4': 1,
      '5': 11,
      '6': '.netpilot.v1.RuntimeRouteDecision',
      '10': 'routeDecision'
    },
  ],
};

/// Descriptor for `RuntimeObservation`. Decode as a `google.protobuf.DescriptorProto`.
final $typed_data.Uint8List runtimeObservationDescriptor = $convert.base64Decode(
    'ChJSdW50aW1lT2JzZXJ2YXRpb24SDgoCaWQYASABKAlSAmlkEh0KCnByb2ZpbGVfaWQYAiABKA'
    'lSCXByb2ZpbGVJZBIUCgVzdGF0ZRgDIAEoCVIFc3RhdGUSEgoEaG9zdBgEIAEoCVIEaG9zdBIg'
    'CgtkZXN0aW5hdGlvbhgFIAEoCVILZGVzdGluYXRpb24SEgoEcnVsZRgGIAEoCVIEcnVsZRIaCg'
    'hvdXRib3VuZBgHIAEoCVIIb3V0Ym91bmQSIwoNb3V0Ym91bmRfdHlwZRgIIAEoCVIMb3V0Ym91'
    'bmRUeXBlEhQKBWNoYWluGAkgAygJUgVjaGFpbhIhCgx1cGxvYWRfYnl0ZXMYCiABKANSC3VwbG'
    '9hZEJ5dGVzEiUKDmRvd25sb2FkX2J5dGVzGAsgASgDUg1kb3dubG9hZEJ5dGVzEjAKFGNyZWF0'
    'ZWRfdW5peF9zZWNvbmRzGAwgASgDUhJjcmVhdGVkVW5peFNlY29uZHMSMgoVb2JzZXJ2ZWRfdW'
    '5peF9zZWNvbmRzGA0gASgDUhNvYnNlcnZlZFVuaXhTZWNvbmRzEi4KE2Nsb3NlZF91bml4X3Nl'
    'Y29uZHMYDiABKANSEWNsb3NlZFVuaXhTZWNvbmRzEhgKB3N1c3BlY3QYDyABKAhSB3N1c3BlY3'
    'QSFgoGcmVhc29uGBAgASgJUgZyZWFzb24SRgoKcHJvdmVuYW5jZRgRIAEoCzImLm5ldHBpbG90'
    'LnYxLlJ1bnRpbWVFdmlkZW5jZVByb3ZlbmFuY2VSCnByb3ZlbmFuY2USGAoHbmV0d29yaxgSIA'
    'EoCVIHbmV0d29yaxJDCgh0cmFuc2ZlchgTIAEoCzInLm5ldHBpbG90LnYxLlJ1bnRpbWVUcmFu'
    'c2Zlck9ic2VydmF0aW9uUgh0cmFuc2ZlchJCCgxyb3V0ZV9zb3VyY2UYFCABKA4yHy5uZXRwaW'
    'xvdC52MS5SdW50aW1lUm91dGVTb3VyY2VSC3JvdXRlU291cmNlEkgKDnJvdXRlX2RlY2lzaW9u'
    'GBUgASgLMiEubmV0cGlsb3QudjEuUnVudGltZVJvdXRlRGVjaXNpb25SDXJvdXRlRGVjaXNpb2'
    '4=');

@$core.Deprecated('Use metricSampleDescriptor instead')
const MetricSample$json = {
  '1': 'MetricSample',
  '2': [
    {'1': 'profile_id', '3': 1, '4': 1, '5': 9, '10': 'profileId'},
    {'1': 'match_kind', '3': 2, '4': 1, '5': 9, '10': 'matchKind'},
    {'1': 'match_value', '3': 3, '4': 1, '5': 9, '10': 'matchValue'},
    {
      '1': 'path',
      '3': 4,
      '4': 1,
      '5': 11,
      '6': '.netpilot.v1.PathRef',
      '10': 'path'
    },
    {'1': 'success', '3': 5, '4': 1, '5': 8, '10': 'success'},
    {'1': 'latency_ms', '3': 6, '4': 1, '5': 3, '10': 'latencyMs'},
    {'1': 'throughput_bps', '3': 7, '4': 1, '5': 3, '10': 'throughputBps'},
    {'1': 'transfer_bytes', '3': 8, '4': 1, '5': 3, '10': 'transferBytes'},
    {'1': 'failure_reason', '3': 9, '4': 1, '5': 9, '10': 'failureReason'},
    {
      '1': 'recorded_unix_seconds',
      '3': 10,
      '4': 1,
      '5': 3,
      '10': 'recordedUnixSeconds'
    },
    {'1': 'id', '3': 11, '4': 1, '5': 9, '10': 'id'},
    {
      '1': 'provenance',
      '3': 12,
      '4': 1,
      '5': 11,
      '6': '.netpilot.v1.RuntimeEvidenceProvenance',
      '10': 'provenance'
    },
    {
      '1': 'network_context_id',
      '3': 13,
      '4': 1,
      '5': 9,
      '10': 'networkContextId'
    },
    {
      '1': 'route_plan_generation',
      '3': 14,
      '4': 1,
      '5': 4,
      '10': 'routePlanGeneration'
    },
    {
      '1': 'attempt_source',
      '3': 15,
      '4': 1,
      '5': 14,
      '6': '.netpilot.v1.FlowAttemptSource',
      '10': 'attemptSource'
    },
  ],
};

/// Descriptor for `MetricSample`. Decode as a `google.protobuf.DescriptorProto`.
final $typed_data.Uint8List metricSampleDescriptor = $convert.base64Decode(
    'CgxNZXRyaWNTYW1wbGUSHQoKcHJvZmlsZV9pZBgBIAEoCVIJcHJvZmlsZUlkEh0KCm1hdGNoX2'
    'tpbmQYAiABKAlSCW1hdGNoS2luZBIfCgttYXRjaF92YWx1ZRgDIAEoCVIKbWF0Y2hWYWx1ZRIo'
    'CgRwYXRoGAQgASgLMhQubmV0cGlsb3QudjEuUGF0aFJlZlIEcGF0aBIYCgdzdWNjZXNzGAUgAS'
    'gIUgdzdWNjZXNzEh0KCmxhdGVuY3lfbXMYBiABKANSCWxhdGVuY3lNcxIlCg50aHJvdWdocHV0'
    'X2JwcxgHIAEoA1INdGhyb3VnaHB1dEJwcxIlCg50cmFuc2Zlcl9ieXRlcxgIIAEoA1INdHJhbn'
    'NmZXJCeXRlcxIlCg5mYWlsdXJlX3JlYXNvbhgJIAEoCVINZmFpbHVyZVJlYXNvbhIyChVyZWNv'
    'cmRlZF91bml4X3NlY29uZHMYCiABKANSE3JlY29yZGVkVW5peFNlY29uZHMSDgoCaWQYCyABKA'
    'lSAmlkEkYKCnByb3ZlbmFuY2UYDCABKAsyJi5uZXRwaWxvdC52MS5SdW50aW1lRXZpZGVuY2VQ'
    'cm92ZW5hbmNlUgpwcm92ZW5hbmNlEiwKEm5ldHdvcmtfY29udGV4dF9pZBgNIAEoCVIQbmV0d2'
    '9ya0NvbnRleHRJZBIyChVyb3V0ZV9wbGFuX2dlbmVyYXRpb24YDiABKARSE3JvdXRlUGxhbkdl'
    'bmVyYXRpb24SRQoOYXR0ZW1wdF9zb3VyY2UYDyABKA4yHi5uZXRwaWxvdC52MS5GbG93QXR0ZW'
    '1wdFNvdXJjZVINYXR0ZW1wdFNvdXJjZQ==');

@$core.Deprecated('Use runtimeChangeDescriptor instead')
const RuntimeChange$json = {
  '1': 'RuntimeChange',
  '2': [
    {'1': 'id', '3': 1, '4': 1, '5': 9, '10': 'id'},
    {'1': 'profile_id', '3': 2, '4': 1, '5': 9, '10': 'profileId'},
    {'1': 'kind', '3': 3, '4': 1, '5': 9, '10': 'kind'},
    {'1': 'action', '3': 4, '4': 1, '5': 9, '10': 'action'},
    {'1': 'target_id', '3': 5, '4': 1, '5': 9, '10': 'targetId'},
    {'1': 'match_kind', '3': 6, '4': 1, '5': 9, '10': 'matchKind'},
    {'1': 'match_value', '3': 7, '4': 1, '5': 9, '10': 'matchValue'},
    {'1': 'selected_path', '3': 8, '4': 1, '5': 9, '10': 'selectedPath'},
    {'1': 'summary', '3': 9, '4': 1, '5': 9, '10': 'summary'},
    {'1': 'rollback_action', '3': 10, '4': 1, '5': 9, '10': 'rollbackAction'},
    {
      '1': 'previous_runtime_policy',
      '3': 11,
      '4': 1,
      '5': 11,
      '6': '.netpilot.v1.RuntimePolicy',
      '9': 0,
      '10': 'previousRuntimePolicy',
      '17': true
    },
    {
      '1': 'previous_rule_overlay',
      '3': 12,
      '4': 1,
      '5': 11,
      '6': '.netpilot.v1.RuleOverlay',
      '9': 1,
      '10': 'previousRuleOverlay',
      '17': true
    },
    {
      '1': 'previous_decision_cache',
      '3': 13,
      '4': 1,
      '5': 11,
      '6': '.netpilot.v1.DecisionCache',
      '9': 2,
      '10': 'previousDecisionCache',
      '17': true
    },
    {
      '1': 'previous_metric_samples',
      '3': 14,
      '4': 3,
      '5': 11,
      '6': '.netpilot.v1.MetricSample',
      '10': 'previousMetricSamples'
    },
    {
      '1': 'created_unix_seconds',
      '3': 15,
      '4': 1,
      '5': 3,
      '10': 'createdUnixSeconds'
    },
  ],
  '8': [
    {'1': '_previous_runtime_policy'},
    {'1': '_previous_rule_overlay'},
    {'1': '_previous_decision_cache'},
  ],
};

/// Descriptor for `RuntimeChange`. Decode as a `google.protobuf.DescriptorProto`.
final $typed_data.Uint8List runtimeChangeDescriptor = $convert.base64Decode(
    'Cg1SdW50aW1lQ2hhbmdlEg4KAmlkGAEgASgJUgJpZBIdCgpwcm9maWxlX2lkGAIgASgJUglwcm'
    '9maWxlSWQSEgoEa2luZBgDIAEoCVIEa2luZBIWCgZhY3Rpb24YBCABKAlSBmFjdGlvbhIbCgl0'
    'YXJnZXRfaWQYBSABKAlSCHRhcmdldElkEh0KCm1hdGNoX2tpbmQYBiABKAlSCW1hdGNoS2luZB'
    'IfCgttYXRjaF92YWx1ZRgHIAEoCVIKbWF0Y2hWYWx1ZRIjCg1zZWxlY3RlZF9wYXRoGAggASgJ'
    'UgxzZWxlY3RlZFBhdGgSGAoHc3VtbWFyeRgJIAEoCVIHc3VtbWFyeRInCg9yb2xsYmFja19hY3'
    'Rpb24YCiABKAlSDnJvbGxiYWNrQWN0aW9uElcKF3ByZXZpb3VzX3J1bnRpbWVfcG9saWN5GAsg'
    'ASgLMhoubmV0cGlsb3QudjEuUnVudGltZVBvbGljeUgAUhVwcmV2aW91c1J1bnRpbWVQb2xpY3'
    'mIAQESUQoVcHJldmlvdXNfcnVsZV9vdmVybGF5GAwgASgLMhgubmV0cGlsb3QudjEuUnVsZU92'
    'ZXJsYXlIAVITcHJldmlvdXNSdWxlT3ZlcmxheYgBARJXChdwcmV2aW91c19kZWNpc2lvbl9jYW'
    'NoZRgNIAEoCzIaLm5ldHBpbG90LnYxLkRlY2lzaW9uQ2FjaGVIAlIVcHJldmlvdXNEZWNpc2lv'
    'bkNhY2hliAEBElEKF3ByZXZpb3VzX21ldHJpY19zYW1wbGVzGA4gAygLMhkubmV0cGlsb3Qudj'
    'EuTWV0cmljU2FtcGxlUhVwcmV2aW91c01ldHJpY1NhbXBsZXMSMAoUY3JlYXRlZF91bml4X3Nl'
    'Y29uZHMYDyABKANSEmNyZWF0ZWRVbml4U2Vjb25kc0IaChhfcHJldmlvdXNfcnVudGltZV9wb2'
    'xpY3lCGAoWX3ByZXZpb3VzX3J1bGVfb3ZlcmxheUIaChhfcHJldmlvdXNfZGVjaXNpb25fY2Fj'
    'aGU=');

@$core.Deprecated('Use runtimeConfigRequestDescriptor instead')
const RuntimeConfigRequest$json = {
  '1': 'RuntimeConfigRequest',
  '2': [
    {'1': 'profile_id', '3': 1, '4': 1, '5': 9, '10': 'profileId'},
    {
      '1': 'observation_limit',
      '3': 2,
      '4': 1,
      '5': 13,
      '10': 'observationLimit'
    },
    {
      '1': 'metric_sample_limit',
      '3': 3,
      '4': 1,
      '5': 13,
      '10': 'metricSampleLimit'
    },
    {
      '1': 'change_history_limit',
      '3': 4,
      '4': 1,
      '5': 13,
      '10': 'changeHistoryLimit'
    },
  ],
};

/// Descriptor for `RuntimeConfigRequest`. Decode as a `google.protobuf.DescriptorProto`.
final $typed_data.Uint8List runtimeConfigRequestDescriptor = $convert.base64Decode(
    'ChRSdW50aW1lQ29uZmlnUmVxdWVzdBIdCgpwcm9maWxlX2lkGAEgASgJUglwcm9maWxlSWQSKw'
    'oRb2JzZXJ2YXRpb25fbGltaXQYAiABKA1SEG9ic2VydmF0aW9uTGltaXQSLgoTbWV0cmljX3Nh'
    'bXBsZV9saW1pdBgDIAEoDVIRbWV0cmljU2FtcGxlTGltaXQSMAoUY2hhbmdlX2hpc3RvcnlfbG'
    'ltaXQYBCABKA1SEmNoYW5nZUhpc3RvcnlMaW1pdA==');

@$core.Deprecated('Use selectorGroupSelectionDescriptor instead')
const SelectorGroupSelection$json = {
  '1': 'SelectorGroupSelection',
  '2': [
    {'1': 'group_name', '3': 1, '4': 1, '5': 9, '10': 'groupName'},
    {'1': 'selected_member', '3': 2, '4': 1, '5': 9, '10': 'selectedMember'},
  ],
};

/// Descriptor for `SelectorGroupSelection`. Decode as a `google.protobuf.DescriptorProto`.
final $typed_data.Uint8List selectorGroupSelectionDescriptor =
    $convert.base64Decode(
        'ChZTZWxlY3Rvckdyb3VwU2VsZWN0aW9uEh0KCmdyb3VwX25hbWUYASABKAlSCWdyb3VwTmFtZR'
        'InCg9zZWxlY3RlZF9tZW1iZXIYAiABKAlSDnNlbGVjdGVkTWVtYmVy');

@$core.Deprecated('Use selectorGroupOverridesSnapshotDescriptor instead')
const SelectorGroupOverridesSnapshot$json = {
  '1': 'SelectorGroupOverridesSnapshot',
  '2': [
    {'1': 'control_revision', '3': 1, '4': 1, '5': 4, '10': 'controlRevision'},
    {
      '1': 'selections',
      '3': 2,
      '4': 3,
      '5': 11,
      '6': '.netpilot.v1.SelectorGroupSelection',
      '10': 'selections'
    },
  ],
};

/// Descriptor for `SelectorGroupOverridesSnapshot`. Decode as a `google.protobuf.DescriptorProto`.
final $typed_data.Uint8List selectorGroupOverridesSnapshotDescriptor =
    $convert.base64Decode(
        'Ch5TZWxlY3Rvckdyb3VwT3ZlcnJpZGVzU25hcHNob3QSKQoQY29udHJvbF9yZXZpc2lvbhgBIA'
        'EoBFIPY29udHJvbFJldmlzaW9uEkMKCnNlbGVjdGlvbnMYAiADKAsyIy5uZXRwaWxvdC52MS5T'
        'ZWxlY3Rvckdyb3VwU2VsZWN0aW9uUgpzZWxlY3Rpb25z');

@$core.Deprecated('Use liveSelectorGroupStateDescriptor instead')
const LiveSelectorGroupState$json = {
  '1': 'LiveSelectorGroupState',
  '2': [
    {'1': 'group_name', '3': 1, '4': 1, '5': 9, '10': 'groupName'},
    {'1': 'now', '3': 2, '4': 1, '5': 9, '10': 'now'},
    {'1': 'default_selected', '3': 3, '4': 1, '5': 9, '10': 'defaultSelected'},
    {
      '1': 'effective_members',
      '3': 4,
      '4': 3,
      '5': 9,
      '10': 'effectiveMembers'
    },
    {'1': 'uses_provider', '3': 5, '4': 1, '5': 8, '10': 'usesProvider'},
    {'1': 'implicit_global', '3': 6, '4': 1, '5': 8, '10': 'implicitGlobal'},
    {
      '1': 'member_latency_ms',
      '3': 7,
      '4': 3,
      '5': 11,
      '6': '.netpilot.v1.LiveSelectorGroupState.MemberLatencyMsEntry',
      '10': 'memberLatencyMs'
    },
  ],
  '3': [LiveSelectorGroupState_MemberLatencyMsEntry$json],
};

@$core.Deprecated('Use liveSelectorGroupStateDescriptor instead')
const LiveSelectorGroupState_MemberLatencyMsEntry$json = {
  '1': 'MemberLatencyMsEntry',
  '2': [
    {'1': 'key', '3': 1, '4': 1, '5': 9, '10': 'key'},
    {'1': 'value', '3': 2, '4': 1, '5': 13, '10': 'value'},
  ],
  '7': {'7': true},
};

/// Descriptor for `LiveSelectorGroupState`. Decode as a `google.protobuf.DescriptorProto`.
final $typed_data.Uint8List liveSelectorGroupStateDescriptor = $convert.base64Decode(
    'ChZMaXZlU2VsZWN0b3JHcm91cFN0YXRlEh0KCmdyb3VwX25hbWUYASABKAlSCWdyb3VwTmFtZR'
    'IQCgNub3cYAiABKAlSA25vdxIpChBkZWZhdWx0X3NlbGVjdGVkGAMgASgJUg9kZWZhdWx0U2Vs'
    'ZWN0ZWQSKwoRZWZmZWN0aXZlX21lbWJlcnMYBCADKAlSEGVmZmVjdGl2ZU1lbWJlcnMSIwoNdX'
    'Nlc19wcm92aWRlchgFIAEoCFIMdXNlc1Byb3ZpZGVyEicKD2ltcGxpY2l0X2dsb2JhbBgGIAEo'
    'CFIOaW1wbGljaXRHbG9iYWwSZAoRbWVtYmVyX2xhdGVuY3lfbXMYByADKAsyOC5uZXRwaWxvdC'
    '52MS5MaXZlU2VsZWN0b3JHcm91cFN0YXRlLk1lbWJlckxhdGVuY3lNc0VudHJ5Ug9tZW1iZXJM'
    'YXRlbmN5TXMaQgoUTWVtYmVyTGF0ZW5jeU1zRW50cnkSEAoDa2V5GAEgASgJUgNrZXkSFAoFdm'
    'FsdWUYAiABKA1SBXZhbHVlOgI4AQ==');

@$core.Deprecated('Use runtimeConfigResponseDescriptor instead')
const RuntimeConfigResponse$json = {
  '1': 'RuntimeConfigResponse',
  '2': [
    {'1': 'profile_id', '3': 1, '4': 1, '5': 9, '10': 'profileId'},
    {
      '1': 'runtime_policy',
      '3': 2,
      '4': 1,
      '5': 11,
      '6': '.netpilot.v1.RuntimePolicy',
      '10': 'runtimePolicy'
    },
    {
      '1': 'available_paths',
      '3': 3,
      '4': 3,
      '5': 11,
      '6': '.netpilot.v1.PathRef',
      '10': 'availablePaths'
    },
    {
      '1': 'rule_overlays',
      '3': 4,
      '4': 3,
      '5': 11,
      '6': '.netpilot.v1.RuleOverlay',
      '10': 'ruleOverlays'
    },
    {
      '1': 'decision_cache',
      '3': 5,
      '4': 3,
      '5': 11,
      '6': '.netpilot.v1.DecisionCache',
      '10': 'decisionCache'
    },
    {
      '1': 'observations',
      '3': 6,
      '4': 3,
      '5': 11,
      '6': '.netpilot.v1.RuntimeObservation',
      '10': 'observations'
    },
    {
      '1': 'observation_total',
      '3': 7,
      '4': 1,
      '5': 13,
      '10': 'observationTotal'
    },
    {
      '1': 'metric_samples',
      '3': 8,
      '4': 3,
      '5': 11,
      '6': '.netpilot.v1.MetricSample',
      '10': 'metricSamples'
    },
    {
      '1': 'metric_sample_total',
      '3': 9,
      '4': 1,
      '5': 13,
      '10': 'metricSampleTotal'
    },
    {
      '1': 'change_history',
      '3': 10,
      '4': 3,
      '5': 11,
      '6': '.netpilot.v1.RuntimeChange',
      '10': 'changeHistory'
    },
    {
      '1': 'state_version',
      '3': 11,
      '4': 1,
      '5': 11,
      '6': '.netpilot.v1.StateVersion',
      '10': 'stateVersion'
    },
    {
      '1': 'change_history_total',
      '3': 12,
      '4': 1,
      '5': 13,
      '10': 'changeHistoryTotal'
    },
    {
      '1': 'routing_policy',
      '3': 13,
      '4': 1,
      '5': 11,
      '6': '.netpilot.v1.RoutingPolicyBundle',
      '10': 'routingPolicy'
    },
    {
      '1': 'adaptive_routing_policy',
      '3': 14,
      '4': 1,
      '5': 11,
      '6': '.netpilot.v1.AdaptiveRoutingPolicySummary',
      '10': 'adaptiveRoutingPolicy'
    },
    {
      '1': 'adaptive_routing_migration',
      '3': 15,
      '4': 1,
      '5': 11,
      '6': '.netpilot.v1.AdaptiveRoutingMigrationPreview',
      '10': 'adaptiveRoutingMigration'
    },
    {
      '1': 'configuration_revision',
      '3': 16,
      '4': 1,
      '5': 9,
      '10': 'configurationRevision'
    },
    {
      '1': 'profile_content_sha256',
      '3': 17,
      '4': 1,
      '5': 9,
      '10': 'profileContentSha256'
    },
    {
      '1': 'selector_overrides',
      '3': 18,
      '4': 1,
      '5': 11,
      '6': '.netpilot.v1.SelectorGroupOverridesSnapshot',
      '10': 'selectorOverrides'
    },
  ],
};

/// Descriptor for `RuntimeConfigResponse`. Decode as a `google.protobuf.DescriptorProto`.
final $typed_data.Uint8List runtimeConfigResponseDescriptor = $convert.base64Decode(
    'ChVSdW50aW1lQ29uZmlnUmVzcG9uc2USHQoKcHJvZmlsZV9pZBgBIAEoCVIJcHJvZmlsZUlkEk'
    'EKDnJ1bnRpbWVfcG9saWN5GAIgASgLMhoubmV0cGlsb3QudjEuUnVudGltZVBvbGljeVINcnVu'
    'dGltZVBvbGljeRI9Cg9hdmFpbGFibGVfcGF0aHMYAyADKAsyFC5uZXRwaWxvdC52MS5QYXRoUm'
    'VmUg5hdmFpbGFibGVQYXRocxI9Cg1ydWxlX292ZXJsYXlzGAQgAygLMhgubmV0cGlsb3QudjEu'
    'UnVsZU92ZXJsYXlSDHJ1bGVPdmVybGF5cxJBCg5kZWNpc2lvbl9jYWNoZRgFIAMoCzIaLm5ldH'
    'BpbG90LnYxLkRlY2lzaW9uQ2FjaGVSDWRlY2lzaW9uQ2FjaGUSQwoMb2JzZXJ2YXRpb25zGAYg'
    'AygLMh8ubmV0cGlsb3QudjEuUnVudGltZU9ic2VydmF0aW9uUgxvYnNlcnZhdGlvbnMSKwoRb2'
    'JzZXJ2YXRpb25fdG90YWwYByABKA1SEG9ic2VydmF0aW9uVG90YWwSQAoObWV0cmljX3NhbXBs'
    'ZXMYCCADKAsyGS5uZXRwaWxvdC52MS5NZXRyaWNTYW1wbGVSDW1ldHJpY1NhbXBsZXMSLgoTbW'
    'V0cmljX3NhbXBsZV90b3RhbBgJIAEoDVIRbWV0cmljU2FtcGxlVG90YWwSQQoOY2hhbmdlX2hp'
    'c3RvcnkYCiADKAsyGi5uZXRwaWxvdC52MS5SdW50aW1lQ2hhbmdlUg1jaGFuZ2VIaXN0b3J5Ej'
    '4KDXN0YXRlX3ZlcnNpb24YCyABKAsyGS5uZXRwaWxvdC52MS5TdGF0ZVZlcnNpb25SDHN0YXRl'
    'VmVyc2lvbhIwChRjaGFuZ2VfaGlzdG9yeV90b3RhbBgMIAEoDVISY2hhbmdlSGlzdG9yeVRvdG'
    'FsEkcKDnJvdXRpbmdfcG9saWN5GA0gASgLMiAubmV0cGlsb3QudjEuUm91dGluZ1BvbGljeUJ1'
    'bmRsZVINcm91dGluZ1BvbGljeRJhChdhZGFwdGl2ZV9yb3V0aW5nX3BvbGljeRgOIAEoCzIpLm'
    '5ldHBpbG90LnYxLkFkYXB0aXZlUm91dGluZ1BvbGljeVN1bW1hcnlSFWFkYXB0aXZlUm91dGlu'
    'Z1BvbGljeRJqChphZGFwdGl2ZV9yb3V0aW5nX21pZ3JhdGlvbhgPIAEoCzIsLm5ldHBpbG90Ln'
    'YxLkFkYXB0aXZlUm91dGluZ01pZ3JhdGlvblByZXZpZXdSGGFkYXB0aXZlUm91dGluZ01pZ3Jh'
    'dGlvbhI1ChZjb25maWd1cmF0aW9uX3JldmlzaW9uGBAgASgJUhVjb25maWd1cmF0aW9uUmV2aX'
    'Npb24SNAoWcHJvZmlsZV9jb250ZW50X3NoYTI1NhgRIAEoCVIUcHJvZmlsZUNvbnRlbnRTaGEy'
    'NTYSWgoSc2VsZWN0b3Jfb3ZlcnJpZGVzGBIgASgLMisubmV0cGlsb3QudjEuU2VsZWN0b3JHcm'
    '91cE92ZXJyaWRlc1NuYXBzaG90UhFzZWxlY3Rvck92ZXJyaWRlcw==');

@$core.Deprecated('Use mihomoExecutionSummaryDescriptor instead')
const MihomoExecutionSummary$json = {
  '1': 'MihomoExecutionSummary',
  '2': [
    {
      '1': 'tun_execution_mode',
      '3': 1,
      '4': 1,
      '5': 14,
      '6': '.netpilot.v1.TunnelArtifactTunExecutionMode',
      '10': 'tunExecutionMode'
    },
    {
      '1': 'host_auto_route_enabled',
      '3': 2,
      '4': 1,
      '5': 8,
      '10': 'hostAutoRouteEnabled'
    },
    {
      '1': 'host_strict_route_enabled',
      '3': 3,
      '4': 1,
      '5': 8,
      '10': 'hostStrictRouteEnabled'
    },
    {
      '1': 'config_tun_enabled',
      '3': 4,
      '4': 1,
      '5': 8,
      '10': 'configTunEnabled'
    },
    {
      '1': 'config_auto_route_enabled',
      '3': 5,
      '4': 1,
      '5': 8,
      '10': 'configAutoRouteEnabled'
    },
    {
      '1': 'config_strict_route_enabled',
      '3': 6,
      '4': 1,
      '5': 8,
      '10': 'configStrictRouteEnabled'
    },
    {
      '1': 'config_route_auto_detect_interface_enabled',
      '3': 7,
      '4': 1,
      '5': 8,
      '10': 'configRouteAutoDetectInterfaceEnabled'
    },
    {
      '1': 'dns_hijack_enabled',
      '3': 8,
      '4': 1,
      '5': 8,
      '10': 'dnsHijackEnabled'
    },
    {'1': 'tun_stack', '3': 9, '4': 1, '5': 9, '10': 'tunStack'},
    {'1': 'tun_mtu', '3': 10, '4': 1, '5': 13, '10': 'tunMtu'},
    {'1': 'route_rule_count', '3': 11, '4': 1, '5': 13, '10': 'routeRuleCount'},
    {'1': 'proxy_count', '3': 12, '4': 1, '5': 13, '10': 'proxyCount'},
    {
      '1': 'proxy_group_count',
      '3': 13,
      '4': 1,
      '5': 13,
      '10': 'proxyGroupCount'
    },
    {
      '1': 'first_match_rule_target',
      '3': 14,
      '4': 1,
      '5': 9,
      '9': 0,
      '10': 'firstMatchRuleTarget',
      '17': true
    },
  ],
  '8': [
    {'1': '_first_match_rule_target'},
  ],
};

/// Descriptor for `MihomoExecutionSummary`. Decode as a `google.protobuf.DescriptorProto`.
final $typed_data.Uint8List mihomoExecutionSummaryDescriptor = $convert.base64Decode(
    'ChZNaWhvbW9FeGVjdXRpb25TdW1tYXJ5ElkKEnR1bl9leGVjdXRpb25fbW9kZRgBIAEoDjIrLm'
    '5ldHBpbG90LnYxLlR1bm5lbEFydGlmYWN0VHVuRXhlY3V0aW9uTW9kZVIQdHVuRXhlY3V0aW9u'
    'TW9kZRI1Chdob3N0X2F1dG9fcm91dGVfZW5hYmxlZBgCIAEoCFIUaG9zdEF1dG9Sb3V0ZUVuYW'
    'JsZWQSOQoZaG9zdF9zdHJpY3Rfcm91dGVfZW5hYmxlZBgDIAEoCFIWaG9zdFN0cmljdFJvdXRl'
    'RW5hYmxlZBIsChJjb25maWdfdHVuX2VuYWJsZWQYBCABKAhSEGNvbmZpZ1R1bkVuYWJsZWQSOQ'
    'oZY29uZmlnX2F1dG9fcm91dGVfZW5hYmxlZBgFIAEoCFIWY29uZmlnQXV0b1JvdXRlRW5hYmxl'
    'ZBI9Chtjb25maWdfc3RyaWN0X3JvdXRlX2VuYWJsZWQYBiABKAhSGGNvbmZpZ1N0cmljdFJvdX'
    'RlRW5hYmxlZBJZCipjb25maWdfcm91dGVfYXV0b19kZXRlY3RfaW50ZXJmYWNlX2VuYWJsZWQY'
    'ByABKAhSJWNvbmZpZ1JvdXRlQXV0b0RldGVjdEludGVyZmFjZUVuYWJsZWQSLAoSZG5zX2hpam'
    'Fja19lbmFibGVkGAggASgIUhBkbnNIaWphY2tFbmFibGVkEhsKCXR1bl9zdGFjaxgJIAEoCVII'
    'dHVuU3RhY2sSFwoHdHVuX210dRgKIAEoDVIGdHVuTXR1EigKEHJvdXRlX3J1bGVfY291bnQYCy'
    'ABKA1SDnJvdXRlUnVsZUNvdW50Eh8KC3Byb3h5X2NvdW50GAwgASgNUgpwcm94eUNvdW50EioK'
    'EXByb3h5X2dyb3VwX2NvdW50GA0gASgNUg9wcm94eUdyb3VwQ291bnQSOgoXZmlyc3RfbWF0Y2'
    'hfcnVsZV90YXJnZXQYDiABKAlIAFIUZmlyc3RNYXRjaFJ1bGVUYXJnZXSIAQFCGgoYX2ZpcnN0'
    'X21hdGNoX3J1bGVfdGFyZ2V0');

@$core.Deprecated('Use tunnelArtifactExecutionSummaryDescriptor instead')
const TunnelArtifactExecutionSummary$json = {
  '1': 'TunnelArtifactExecutionSummary',
  '2': [
    {
      '1': 'mihomo',
      '3': 1,
      '4': 1,
      '5': 11,
      '6': '.netpilot.v1.MihomoExecutionSummary',
      '9': 0,
      '10': 'mihomo'
    },
  ],
  '8': [
    {'1': 'engine'},
  ],
};

/// Descriptor for `TunnelArtifactExecutionSummary`. Decode as a `google.protobuf.DescriptorProto`.
final $typed_data.Uint8List tunnelArtifactExecutionSummaryDescriptor =
    $convert.base64Decode(
        'Ch5UdW5uZWxBcnRpZmFjdEV4ZWN1dGlvblN1bW1hcnkSPQoGbWlob21vGAEgASgLMiMubmV0cG'
        'lsb3QudjEuTWlob21vRXhlY3V0aW9uU3VtbWFyeUgAUgZtaWhvbW9CCAoGZW5naW5l');

@$core.Deprecated('Use tunnelArtifactClashAPIDescriptor instead')
const TunnelArtifactClashAPI$json = {
  '1': 'TunnelArtifactClashAPI',
  '2': [
    {
      '1': 'enabled',
      '3': 1,
      '4': 1,
      '5': 8,
      '9': 0,
      '10': 'enabled',
      '17': true
    },
    {
      '1': 'external_controller',
      '3': 2,
      '4': 1,
      '5': 9,
      '10': 'externalController'
    },
    {'1': 'secret', '3': 3, '4': 1, '5': 9, '10': 'secret'},
  ],
  '8': [
    {'1': '_enabled'},
  ],
};

/// Descriptor for `TunnelArtifactClashAPI`. Decode as a `google.protobuf.DescriptorProto`.
final $typed_data.Uint8List tunnelArtifactClashAPIDescriptor = $convert.base64Decode(
    'ChZUdW5uZWxBcnRpZmFjdENsYXNoQVBJEh0KB2VuYWJsZWQYASABKAhIAFIHZW5hYmxlZIgBAR'
    'IvChNleHRlcm5hbF9jb250cm9sbGVyGAIgASgJUhJleHRlcm5hbENvbnRyb2xsZXISFgoGc2Vj'
    'cmV0GAMgASgJUgZzZWNyZXRCCgoIX2VuYWJsZWQ=');

@$core.Deprecated('Use prepareTunnelArtifactRequestDescriptor instead')
const PrepareTunnelArtifactRequest$json = {
  '1': 'PrepareTunnelArtifactRequest',
  '2': [
    {'1': 'profile_id', '3': 1, '4': 1, '5': 9, '10': 'profileId'},
    {
      '1': 'minimum_state_version',
      '3': 2,
      '4': 1,
      '5': 11,
      '6': '.netpilot.v1.StateVersion',
      '10': 'minimumStateVersion'
    },
    {
      '1': 'target',
      '3': 3,
      '4': 1,
      '5': 14,
      '6': '.netpilot.v1.TunnelArtifactTarget',
      '10': 'target'
    },
    {
      '1': 'smart_routing',
      '3': 4,
      '4': 1,
      '5': 8,
      '9': 0,
      '10': 'smartRouting',
      '17': true
    },
    {
      '1': 'clash_api',
      '3': 5,
      '4': 1,
      '5': 11,
      '6': '.netpilot.v1.TunnelArtifactClashAPI',
      '10': 'clashApi'
    },
    {
      '1': 'host_execution_capability',
      '3': 6,
      '4': 1,
      '5': 11,
      '6': '.netpilot.v1.TunnelArtifactHostExecutionCapability',
      '10': 'hostExecutionCapability'
    },
    {
      '1': 'expected_policy_sha256',
      '3': 7,
      '4': 1,
      '5': 9,
      '10': 'expectedPolicySha256'
    },
  ],
  '8': [
    {'1': '_smart_routing'},
  ],
};

/// Descriptor for `PrepareTunnelArtifactRequest`. Decode as a `google.protobuf.DescriptorProto`.
final $typed_data.Uint8List prepareTunnelArtifactRequestDescriptor = $convert.base64Decode(
    'ChxQcmVwYXJlVHVubmVsQXJ0aWZhY3RSZXF1ZXN0Eh0KCnByb2ZpbGVfaWQYASABKAlSCXByb2'
    'ZpbGVJZBJNChVtaW5pbXVtX3N0YXRlX3ZlcnNpb24YAiABKAsyGS5uZXRwaWxvdC52MS5TdGF0'
    'ZVZlcnNpb25SE21pbmltdW1TdGF0ZVZlcnNpb24SOQoGdGFyZ2V0GAMgASgOMiEubmV0cGlsb3'
    'QudjEuVHVubmVsQXJ0aWZhY3RUYXJnZXRSBnRhcmdldBIoCg1zbWFydF9yb3V0aW5nGAQgASgI'
    'SABSDHNtYXJ0Um91dGluZ4gBARJACgljbGFzaF9hcGkYBSABKAsyIy5uZXRwaWxvdC52MS5UdW'
    '5uZWxBcnRpZmFjdENsYXNoQVBJUghjbGFzaEFwaRJuChlob3N0X2V4ZWN1dGlvbl9jYXBhYmls'
    'aXR5GAYgASgLMjIubmV0cGlsb3QudjEuVHVubmVsQXJ0aWZhY3RIb3N0RXhlY3V0aW9uQ2FwYW'
    'JpbGl0eVIXaG9zdEV4ZWN1dGlvbkNhcGFiaWxpdHkSNAoWZXhwZWN0ZWRfcG9saWN5X3NoYTI1'
    'NhgHIAEoCVIUZXhwZWN0ZWRQb2xpY3lTaGEyNTZCEAoOX3NtYXJ0X3JvdXRpbmc=');

@$core.Deprecated('Use prepareTunnelArtifactResponseDescriptor instead')
const PrepareTunnelArtifactResponse$json = {
  '1': 'PrepareTunnelArtifactResponse',
  '2': [
    {'1': 'profile_id', '3': 1, '4': 1, '5': 9, '10': 'profileId'},
    {
      '1': 'source_state_version',
      '3': 2,
      '4': 1,
      '5': 11,
      '6': '.netpilot.v1.StateVersion',
      '10': 'sourceStateVersion'
    },
    {
      '1': 'target',
      '3': 3,
      '4': 1,
      '5': 14,
      '6': '.netpilot.v1.TunnelArtifactTarget',
      '10': 'target'
    },
    {'1': 'config_yaml', '3': 4, '4': 1, '5': 9, '10': 'configYaml'},
    {'1': 'config_hash', '3': 5, '4': 1, '5': 9, '10': 'configHash'},
    {'1': 'warnings', '3': 6, '4': 3, '5': 9, '10': 'warnings'},
    {
      '1': 'runtime_rules_applied',
      '3': 7,
      '4': 3,
      '5': 11,
      '6': '.netpilot.v1.CompiledRuntimeRule',
      '10': 'runtimeRulesApplied'
    },
    {
      '1': 'valid_until_unix_seconds',
      '3': 8,
      '4': 1,
      '5': 3,
      '10': 'validUntilUnixSeconds'
    },
    {
      '1': 'host_execution_capability',
      '3': 9,
      '4': 1,
      '5': 11,
      '6': '.netpilot.v1.TunnelArtifactHostExecutionCapability',
      '10': 'hostExecutionCapability'
    },
    {
      '1': 'execution_summary',
      '3': 10,
      '4': 1,
      '5': 11,
      '6': '.netpilot.v1.TunnelArtifactExecutionSummary',
      '10': 'executionSummary'
    },
    {
      '1': 'routing_policy_evidence',
      '3': 11,
      '4': 1,
      '5': 11,
      '6': '.netpilot.v1.RoutingPolicyEvidence',
      '10': 'routingPolicyEvidence'
    },
    {
      '1': 'app_scope',
      '3': 12,
      '4': 1,
      '5': 11,
      '6': '.netpilot.v1.AppVpnScope',
      '10': 'appScope'
    },
    {
      '1': 'profile_content_sha256',
      '3': 13,
      '4': 1,
      '5': 9,
      '10': 'profileContentSha256'
    },
    {
      '1': 'configuration_revision',
      '3': 14,
      '4': 1,
      '5': 9,
      '10': 'configurationRevision'
    },
  ],
};

/// Descriptor for `PrepareTunnelArtifactResponse`. Decode as a `google.protobuf.DescriptorProto`.
final $typed_data.Uint8List prepareTunnelArtifactResponseDescriptor = $convert.base64Decode(
    'Ch1QcmVwYXJlVHVubmVsQXJ0aWZhY3RSZXNwb25zZRIdCgpwcm9maWxlX2lkGAEgASgJUglwcm'
    '9maWxlSWQSSwoUc291cmNlX3N0YXRlX3ZlcnNpb24YAiABKAsyGS5uZXRwaWxvdC52MS5TdGF0'
    'ZVZlcnNpb25SEnNvdXJjZVN0YXRlVmVyc2lvbhI5CgZ0YXJnZXQYAyABKA4yIS5uZXRwaWxvdC'
    '52MS5UdW5uZWxBcnRpZmFjdFRhcmdldFIGdGFyZ2V0Eh8KC2NvbmZpZ195YW1sGAQgASgJUgpj'
    'b25maWdZYW1sEh8KC2NvbmZpZ19oYXNoGAUgASgJUgpjb25maWdIYXNoEhoKCHdhcm5pbmdzGA'
    'YgAygJUgh3YXJuaW5ncxJUChVydW50aW1lX3J1bGVzX2FwcGxpZWQYByADKAsyIC5uZXRwaWxv'
    'dC52MS5Db21waWxlZFJ1bnRpbWVSdWxlUhNydW50aW1lUnVsZXNBcHBsaWVkEjcKGHZhbGlkX3'
    'VudGlsX3VuaXhfc2Vjb25kcxgIIAEoA1IVdmFsaWRVbnRpbFVuaXhTZWNvbmRzEm4KGWhvc3Rf'
    'ZXhlY3V0aW9uX2NhcGFiaWxpdHkYCSABKAsyMi5uZXRwaWxvdC52MS5UdW5uZWxBcnRpZmFjdE'
    'hvc3RFeGVjdXRpb25DYXBhYmlsaXR5Uhdob3N0RXhlY3V0aW9uQ2FwYWJpbGl0eRJYChFleGVj'
    'dXRpb25fc3VtbWFyeRgKIAEoCzIrLm5ldHBpbG90LnYxLlR1bm5lbEFydGlmYWN0RXhlY3V0aW'
    '9uU3VtbWFyeVIQZXhlY3V0aW9uU3VtbWFyeRJaChdyb3V0aW5nX3BvbGljeV9ldmlkZW5jZRgL'
    'IAEoCzIiLm5ldHBpbG90LnYxLlJvdXRpbmdQb2xpY3lFdmlkZW5jZVIVcm91dGluZ1BvbGljeU'
    'V2aWRlbmNlEjUKCWFwcF9zY29wZRgMIAEoCzIYLm5ldHBpbG90LnYxLkFwcFZwblNjb3BlUghh'
    'cHBTY29wZRI0ChZwcm9maWxlX2NvbnRlbnRfc2hhMjU2GA0gASgJUhRwcm9maWxlQ29udGVudF'
    'NoYTI1NhI1ChZjb25maWd1cmF0aW9uX3JldmlzaW9uGA4gASgJUhVjb25maWd1cmF0aW9uUmV2'
    'aXNpb24=');

@$core.Deprecated('Use previewProfileArtifactRequestDescriptor instead')
const PreviewProfileArtifactRequest$json = {
  '1': 'PreviewProfileArtifactRequest',
  '2': [
    {'1': 'source_name', '3': 1, '4': 1, '5': 9, '10': 'sourceName'},
    {
      '1': 'content_descriptor',
      '3': 2,
      '4': 1,
      '5': 11,
      '6': '.netpilot.v1.ProfileContentDescriptor',
      '10': 'contentDescriptor'
    },
    {
      '1': 'base_profile_id',
      '3': 3,
      '4': 1,
      '5': 9,
      '9': 0,
      '10': 'baseProfileId',
      '17': true
    },
    {
      '1': 'expected_base_profile_content_sha256',
      '3': 4,
      '4': 1,
      '5': 9,
      '9': 1,
      '10': 'expectedBaseProfileContentSha256',
      '17': true
    },
    {
      '1': 'minimum_state_version',
      '3': 5,
      '4': 1,
      '5': 11,
      '6': '.netpilot.v1.StateVersion',
      '10': 'minimumStateVersion'
    },
    {
      '1': 'target',
      '3': 6,
      '4': 1,
      '5': 14,
      '6': '.netpilot.v1.TunnelArtifactTarget',
      '10': 'target'
    },
    {
      '1': 'smart_routing',
      '3': 7,
      '4': 1,
      '5': 8,
      '9': 2,
      '10': 'smartRouting',
      '17': true
    },
    {
      '1': 'clash_api',
      '3': 8,
      '4': 1,
      '5': 11,
      '6': '.netpilot.v1.TunnelArtifactClashAPI',
      '10': 'clashApi'
    },
    {
      '1': 'host_execution_capability',
      '3': 9,
      '4': 1,
      '5': 11,
      '6': '.netpilot.v1.TunnelArtifactHostExecutionCapability',
      '10': 'hostExecutionCapability'
    },
    {
      '1': 'expected_policy_sha256',
      '3': 10,
      '4': 1,
      '5': 9,
      '10': 'expectedPolicySha256'
    },
  ],
  '8': [
    {'1': '_base_profile_id'},
    {'1': '_expected_base_profile_content_sha256'},
    {'1': '_smart_routing'},
  ],
};

/// Descriptor for `PreviewProfileArtifactRequest`. Decode as a `google.protobuf.DescriptorProto`.
final $typed_data.Uint8List previewProfileArtifactRequestDescriptor = $convert.base64Decode(
    'Ch1QcmV2aWV3UHJvZmlsZUFydGlmYWN0UmVxdWVzdBIfCgtzb3VyY2VfbmFtZRgBIAEoCVIKc2'
    '91cmNlTmFtZRJUChJjb250ZW50X2Rlc2NyaXB0b3IYAiABKAsyJS5uZXRwaWxvdC52MS5Qcm9m'
    'aWxlQ29udGVudERlc2NyaXB0b3JSEWNvbnRlbnREZXNjcmlwdG9yEisKD2Jhc2VfcHJvZmlsZV'
    '9pZBgDIAEoCUgAUg1iYXNlUHJvZmlsZUlkiAEBElMKJGV4cGVjdGVkX2Jhc2VfcHJvZmlsZV9j'
    'b250ZW50X3NoYTI1NhgEIAEoCUgBUiBleHBlY3RlZEJhc2VQcm9maWxlQ29udGVudFNoYTI1No'
    'gBARJNChVtaW5pbXVtX3N0YXRlX3ZlcnNpb24YBSABKAsyGS5uZXRwaWxvdC52MS5TdGF0ZVZl'
    'cnNpb25SE21pbmltdW1TdGF0ZVZlcnNpb24SOQoGdGFyZ2V0GAYgASgOMiEubmV0cGlsb3Qudj'
    'EuVHVubmVsQXJ0aWZhY3RUYXJnZXRSBnRhcmdldBIoCg1zbWFydF9yb3V0aW5nGAcgASgISAJS'
    'DHNtYXJ0Um91dGluZ4gBARJACgljbGFzaF9hcGkYCCABKAsyIy5uZXRwaWxvdC52MS5UdW5uZW'
    'xBcnRpZmFjdENsYXNoQVBJUghjbGFzaEFwaRJuChlob3N0X2V4ZWN1dGlvbl9jYXBhYmlsaXR5'
    'GAkgASgLMjIubmV0cGlsb3QudjEuVHVubmVsQXJ0aWZhY3RIb3N0RXhlY3V0aW9uQ2FwYWJpbG'
    'l0eVIXaG9zdEV4ZWN1dGlvbkNhcGFiaWxpdHkSNAoWZXhwZWN0ZWRfcG9saWN5X3NoYTI1NhgK'
    'IAEoCVIUZXhwZWN0ZWRQb2xpY3lTaGEyNTZCEgoQX2Jhc2VfcHJvZmlsZV9pZEInCiVfZXhwZW'
    'N0ZWRfYmFzZV9wcm9maWxlX2NvbnRlbnRfc2hhMjU2QhAKDl9zbWFydF9yb3V0aW5n');

@$core.Deprecated('Use previewProfileArtifactResponseDescriptor instead')
const PreviewProfileArtifactResponse$json = {
  '1': 'PreviewProfileArtifactResponse',
  '2': [
    {
      '1': 'content_descriptor',
      '3': 1,
      '4': 1,
      '5': 11,
      '6': '.netpilot.v1.ProfileContentDescriptor',
      '10': 'contentDescriptor'
    },
    {
      '1': 'base_profile_id',
      '3': 2,
      '4': 1,
      '5': 9,
      '9': 0,
      '10': 'baseProfileId',
      '17': true
    },
    {
      '1': 'source_state_version',
      '3': 3,
      '4': 1,
      '5': 11,
      '6': '.netpilot.v1.StateVersion',
      '10': 'sourceStateVersion'
    },
    {
      '1': 'target',
      '3': 4,
      '4': 1,
      '5': 14,
      '6': '.netpilot.v1.TunnelArtifactTarget',
      '10': 'target'
    },
    {'1': 'config_yaml', '3': 5, '4': 1, '5': 9, '10': 'configYaml'},
    {'1': 'config_hash', '3': 6, '4': 1, '5': 9, '10': 'configHash'},
    {'1': 'warnings', '3': 7, '4': 3, '5': 9, '10': 'warnings'},
    {
      '1': 'runtime_rules_applied',
      '3': 8,
      '4': 3,
      '5': 11,
      '6': '.netpilot.v1.CompiledRuntimeRule',
      '10': 'runtimeRulesApplied'
    },
    {
      '1': 'valid_until_unix_seconds',
      '3': 9,
      '4': 1,
      '5': 3,
      '10': 'validUntilUnixSeconds'
    },
    {
      '1': 'host_execution_capability',
      '3': 10,
      '4': 1,
      '5': 11,
      '6': '.netpilot.v1.TunnelArtifactHostExecutionCapability',
      '10': 'hostExecutionCapability'
    },
    {
      '1': 'execution_summary',
      '3': 11,
      '4': 1,
      '5': 11,
      '6': '.netpilot.v1.TunnelArtifactExecutionSummary',
      '10': 'executionSummary'
    },
    {
      '1': 'routing_policy_evidence',
      '3': 12,
      '4': 1,
      '5': 11,
      '6': '.netpilot.v1.RoutingPolicyEvidence',
      '10': 'routingPolicyEvidence'
    },
    {
      '1': 'routing_policy_impact',
      '3': 13,
      '4': 1,
      '5': 11,
      '6': '.netpilot.v1.RoutingPolicyImpact',
      '10': 'routingPolicyImpact'
    },
  ],
  '8': [
    {'1': '_base_profile_id'},
  ],
};

/// Descriptor for `PreviewProfileArtifactResponse`. Decode as a `google.protobuf.DescriptorProto`.
final $typed_data.Uint8List previewProfileArtifactResponseDescriptor = $convert.base64Decode(
    'Ch5QcmV2aWV3UHJvZmlsZUFydGlmYWN0UmVzcG9uc2USVAoSY29udGVudF9kZXNjcmlwdG9yGA'
    'EgASgLMiUubmV0cGlsb3QudjEuUHJvZmlsZUNvbnRlbnREZXNjcmlwdG9yUhFjb250ZW50RGVz'
    'Y3JpcHRvchIrCg9iYXNlX3Byb2ZpbGVfaWQYAiABKAlIAFINYmFzZVByb2ZpbGVJZIgBARJLCh'
    'Rzb3VyY2Vfc3RhdGVfdmVyc2lvbhgDIAEoCzIZLm5ldHBpbG90LnYxLlN0YXRlVmVyc2lvblIS'
    'c291cmNlU3RhdGVWZXJzaW9uEjkKBnRhcmdldBgEIAEoDjIhLm5ldHBpbG90LnYxLlR1bm5lbE'
    'FydGlmYWN0VGFyZ2V0UgZ0YXJnZXQSHwoLY29uZmlnX3lhbWwYBSABKAlSCmNvbmZpZ1lhbWwS'
    'HwoLY29uZmlnX2hhc2gYBiABKAlSCmNvbmZpZ0hhc2gSGgoId2FybmluZ3MYByADKAlSCHdhcm'
    '5pbmdzElQKFXJ1bnRpbWVfcnVsZXNfYXBwbGllZBgIIAMoCzIgLm5ldHBpbG90LnYxLkNvbXBp'
    'bGVkUnVudGltZVJ1bGVSE3J1bnRpbWVSdWxlc0FwcGxpZWQSNwoYdmFsaWRfdW50aWxfdW5peF'
    '9zZWNvbmRzGAkgASgDUhV2YWxpZFVudGlsVW5peFNlY29uZHMSbgoZaG9zdF9leGVjdXRpb25f'
    'Y2FwYWJpbGl0eRgKIAEoCzIyLm5ldHBpbG90LnYxLlR1bm5lbEFydGlmYWN0SG9zdEV4ZWN1dG'
    'lvbkNhcGFiaWxpdHlSF2hvc3RFeGVjdXRpb25DYXBhYmlsaXR5ElgKEWV4ZWN1dGlvbl9zdW1t'
    'YXJ5GAsgASgLMisubmV0cGlsb3QudjEuVHVubmVsQXJ0aWZhY3RFeGVjdXRpb25TdW1tYXJ5Uh'
    'BleGVjdXRpb25TdW1tYXJ5EloKF3JvdXRpbmdfcG9saWN5X2V2aWRlbmNlGAwgASgLMiIubmV0'
    'cGlsb3QudjEuUm91dGluZ1BvbGljeUV2aWRlbmNlUhVyb3V0aW5nUG9saWN5RXZpZGVuY2USVA'
    'oVcm91dGluZ19wb2xpY3lfaW1wYWN0GA0gASgLMiAubmV0cGlsb3QudjEuUm91dGluZ1BvbGlj'
    'eUltcGFjdFITcm91dGluZ1BvbGljeUltcGFjdEISChBfYmFzZV9wcm9maWxlX2lk');

@$core.Deprecated('Use compiledRuntimeRuleDescriptor instead')
const CompiledRuntimeRule$json = {
  '1': 'CompiledRuntimeRule',
  '2': [
    {'1': 'source', '3': 1, '4': 1, '5': 9, '10': 'source'},
    {'1': 'source_id', '3': 2, '4': 1, '5': 9, '10': 'sourceId'},
    {'1': 'match_kind', '3': 3, '4': 1, '5': 9, '10': 'matchKind'},
    {'1': 'match_value', '3': 4, '4': 1, '5': 9, '10': 'matchValue'},
    {
      '1': 'path',
      '3': 5,
      '4': 1,
      '5': 11,
      '6': '.netpilot.v1.PathRef',
      '10': 'path'
    },
    {'1': 'reason', '3': 6, '4': 1, '5': 9, '10': 'reason'},
  ],
};

/// Descriptor for `CompiledRuntimeRule`. Decode as a `google.protobuf.DescriptorProto`.
final $typed_data.Uint8List compiledRuntimeRuleDescriptor = $convert.base64Decode(
    'ChNDb21waWxlZFJ1bnRpbWVSdWxlEhYKBnNvdXJjZRgBIAEoCVIGc291cmNlEhsKCXNvdXJjZV'
    '9pZBgCIAEoCVIIc291cmNlSWQSHQoKbWF0Y2hfa2luZBgDIAEoCVIJbWF0Y2hLaW5kEh8KC21h'
    'dGNoX3ZhbHVlGAQgASgJUgptYXRjaFZhbHVlEigKBHBhdGgYBSABKAsyFC5uZXRwaWxvdC52MS'
    '5QYXRoUmVmUgRwYXRoEhYKBnJlYXNvbhgGIAEoCVIGcmVhc29u');

@$core.Deprecated('Use runtimePolicyCommandDescriptor instead')
const RuntimePolicyCommand$json = {
  '1': 'RuntimePolicyCommand',
  '2': [
    {
      '1': 'enabled',
      '3': 1,
      '4': 1,
      '5': 8,
      '9': 0,
      '10': 'enabled',
      '17': true
    },
    {
      '1': 'candidate_paths',
      '3': 2,
      '4': 3,
      '5': 11,
      '6': '.netpilot.v1.PathRef',
      '10': 'candidatePaths'
    },
    {
      '1': 'strategy',
      '3': 3,
      '4': 1,
      '5': 14,
      '6': '.netpilot.v1.RuntimeStrategy',
      '10': 'strategy'
    },
    {
      '1': 'log_level',
      '3': 4,
      '4': 1,
      '5': 14,
      '6': '.netpilot.v1.RuntimeLogLevel',
      '10': 'logLevel'
    },
    {'1': 'cache_ttl_seconds', '3': 5, '4': 1, '5': 4, '10': 'cacheTtlSeconds'},
    {
      '1': 'suspect_threshold',
      '3': 6,
      '4': 1,
      '5': 13,
      '10': 'suspectThreshold'
    },
    {'1': 'probe_timeout_ms', '3': 7, '4': 1, '5': 13, '10': 'probeTimeoutMs'},
    {'1': 'probe_expected', '3': 8, '4': 1, '5': 9, '10': 'probeExpected'},
    {'1': 'bandwidth_bytes', '3': 9, '4': 1, '5': 4, '10': 'bandwidthBytes'},
  ],
  '8': [
    {'1': '_enabled'},
  ],
};

/// Descriptor for `RuntimePolicyCommand`. Decode as a `google.protobuf.DescriptorProto`.
final $typed_data.Uint8List runtimePolicyCommandDescriptor = $convert.base64Decode(
    'ChRSdW50aW1lUG9saWN5Q29tbWFuZBIdCgdlbmFibGVkGAEgASgISABSB2VuYWJsZWSIAQESPQ'
    'oPY2FuZGlkYXRlX3BhdGhzGAIgAygLMhQubmV0cGlsb3QudjEuUGF0aFJlZlIOY2FuZGlkYXRl'
    'UGF0aHMSOAoIc3RyYXRlZ3kYAyABKA4yHC5uZXRwaWxvdC52MS5SdW50aW1lU3RyYXRlZ3lSCH'
    'N0cmF0ZWd5EjkKCWxvZ19sZXZlbBgEIAEoDjIcLm5ldHBpbG90LnYxLlJ1bnRpbWVMb2dMZXZl'
    'bFIIbG9nTGV2ZWwSKgoRY2FjaGVfdHRsX3NlY29uZHMYBSABKARSD2NhY2hlVHRsU2Vjb25kcx'
    'IrChFzdXNwZWN0X3RocmVzaG9sZBgGIAEoDVIQc3VzcGVjdFRocmVzaG9sZBIoChBwcm9iZV90'
    'aW1lb3V0X21zGAcgASgNUg5wcm9iZVRpbWVvdXRNcxIlCg5wcm9iZV9leHBlY3RlZBgIIAEoCV'
    'INcHJvYmVFeHBlY3RlZBInCg9iYW5kd2lkdGhfYnl0ZXMYCSABKARSDmJhbmR3aWR0aEJ5dGVz'
    'QgoKCF9lbmFibGVk');

@$core.Deprecated('Use selectBuiltInPolicyCommandDescriptor instead')
const SelectBuiltInPolicyCommand$json = {
  '1': 'SelectBuiltInPolicyCommand',
  '2': [
    {
      '1': 'ref',
      '3': 1,
      '4': 1,
      '5': 11,
      '6': '.netpilot.v1.BuiltInPolicyRef',
      '10': 'ref'
    },
    {
      '1': 'selected_proxy_path',
      '3': 2,
      '4': 1,
      '5': 11,
      '6': '.netpilot.v1.PathRef',
      '9': 0,
      '10': 'selectedProxyPath',
      '17': true
    },
    {
      '1': 'expected_profile_content_sha256',
      '3': 3,
      '4': 1,
      '5': 9,
      '10': 'expectedProfileContentSha256'
    },
    {
      '1': 'expected_current_policy_sha256',
      '3': 4,
      '4': 1,
      '5': 9,
      '10': 'expectedCurrentPolicySha256'
    },
  ],
  '8': [
    {'1': '_selected_proxy_path'},
  ],
};

/// Descriptor for `SelectBuiltInPolicyCommand`. Decode as a `google.protobuf.DescriptorProto`.
final $typed_data.Uint8List selectBuiltInPolicyCommandDescriptor = $convert.base64Decode(
    'ChpTZWxlY3RCdWlsdEluUG9saWN5Q29tbWFuZBIvCgNyZWYYASABKAsyHS5uZXRwaWxvdC52MS'
    '5CdWlsdEluUG9saWN5UmVmUgNyZWYSSQoTc2VsZWN0ZWRfcHJveHlfcGF0aBgCIAEoCzIULm5l'
    'dHBpbG90LnYxLlBhdGhSZWZIAFIRc2VsZWN0ZWRQcm94eVBhdGiIAQESRQofZXhwZWN0ZWRfcH'
    'JvZmlsZV9jb250ZW50X3NoYTI1NhgDIAEoCVIcZXhwZWN0ZWRQcm9maWxlQ29udGVudFNoYTI1'
    'NhJDCh5leHBlY3RlZF9jdXJyZW50X3BvbGljeV9zaGEyNTYYBCABKAlSG2V4cGVjdGVkQ3Vycm'
    'VudFBvbGljeVNoYTI1NkIWChRfc2VsZWN0ZWRfcHJveHlfcGF0aA==');

@$core.Deprecated('Use upsertCustomRoutingPolicyCommandDescriptor instead')
const UpsertCustomRoutingPolicyCommand$json = {
  '1': 'UpsertCustomRoutingPolicyCommand',
  '2': [
    {
      '1': 'runtime_policy',
      '3': 1,
      '4': 1,
      '5': 11,
      '6': '.netpilot.v1.RuntimePolicyCommand',
      '10': 'runtimePolicy'
    },
    {
      '1': 'dynamic_rules_enabled',
      '3': 2,
      '4': 1,
      '5': 8,
      '9': 0,
      '10': 'dynamicRulesEnabled',
      '17': true
    },
    {
      '1': 'expected_profile_content_sha256',
      '3': 3,
      '4': 1,
      '5': 9,
      '10': 'expectedProfileContentSha256'
    },
    {
      '1': 'expected_current_policy_sha256',
      '3': 4,
      '4': 1,
      '5': 9,
      '10': 'expectedCurrentPolicySha256'
    },
  ],
  '8': [
    {'1': '_dynamic_rules_enabled'},
  ],
};

/// Descriptor for `UpsertCustomRoutingPolicyCommand`. Decode as a `google.protobuf.DescriptorProto`.
final $typed_data.Uint8List upsertCustomRoutingPolicyCommandDescriptor = $convert.base64Decode(
    'CiBVcHNlcnRDdXN0b21Sb3V0aW5nUG9saWN5Q29tbWFuZBJICg5ydW50aW1lX3BvbGljeRgBIA'
    'EoCzIhLm5ldHBpbG90LnYxLlJ1bnRpbWVQb2xpY3lDb21tYW5kUg1ydW50aW1lUG9saWN5EjcK'
    'FWR5bmFtaWNfcnVsZXNfZW5hYmxlZBgCIAEoCEgAUhNkeW5hbWljUnVsZXNFbmFibGVkiAEBEk'
    'UKH2V4cGVjdGVkX3Byb2ZpbGVfY29udGVudF9zaGEyNTYYAyABKAlSHGV4cGVjdGVkUHJvZmls'
    'ZUNvbnRlbnRTaGEyNTYSQwoeZXhwZWN0ZWRfY3VycmVudF9wb2xpY3lfc2hhMjU2GAQgASgJUh'
    'tleHBlY3RlZEN1cnJlbnRQb2xpY3lTaGEyNTZCGAoWX2R5bmFtaWNfcnVsZXNfZW5hYmxlZA==');

@$core.Deprecated('Use initialRoutingPolicySelectionDescriptor instead')
const InitialRoutingPolicySelection$json = {
  '1': 'InitialRoutingPolicySelection',
  '2': [
    {
      '1': 'built_in',
      '3': 1,
      '4': 1,
      '5': 11,
      '6': '.netpilot.v1.SelectBuiltInPolicyCommand',
      '9': 0,
      '10': 'builtIn'
    },
    {
      '1': 'custom',
      '3': 2,
      '4': 1,
      '5': 11,
      '6': '.netpilot.v1.UpsertCustomRoutingPolicyCommand',
      '9': 0,
      '10': 'custom'
    },
  ],
  '8': [
    {'1': 'selection'},
  ],
};

/// Descriptor for `InitialRoutingPolicySelection`. Decode as a `google.protobuf.DescriptorProto`.
final $typed_data.Uint8List initialRoutingPolicySelectionDescriptor = $convert.base64Decode(
    'Ch1Jbml0aWFsUm91dGluZ1BvbGljeVNlbGVjdGlvbhJECghidWlsdF9pbhgBIAEoCzInLm5ldH'
    'BpbG90LnYxLlNlbGVjdEJ1aWx0SW5Qb2xpY3lDb21tYW5kSABSB2J1aWx0SW4SRwoGY3VzdG9t'
    'GAIgASgLMi0ubmV0cGlsb3QudjEuVXBzZXJ0Q3VzdG9tUm91dGluZ1BvbGljeUNvbW1hbmRIAF'
    'IGY3VzdG9tQgsKCXNlbGVjdGlvbg==');

@$core.Deprecated('Use routingPolicyReconcileDecisionDescriptor instead')
const RoutingPolicyReconcileDecision$json = {
  '1': 'RoutingPolicyReconcileDecision',
  '2': [
    {
      '1': 'expected_current_policy_sha256',
      '3': 1,
      '4': 1,
      '5': 9,
      '10': 'expectedCurrentPolicySha256'
    },
    {
      '1': 'accept_builtin_resolution',
      '3': 2,
      '4': 1,
      '5': 11,
      '6': '.netpilot.v1.SelectBuiltInPolicyCommand',
      '9': 0,
      '10': 'acceptBuiltinResolution'
    },
    {
      '1': 'acknowledge_custom_needs_attention',
      '3': 3,
      '4': 1,
      '5': 8,
      '9': 0,
      '10': 'acknowledgeCustomNeedsAttention'
    },
  ],
  '8': [
    {'1': 'decision'},
  ],
};

/// Descriptor for `RoutingPolicyReconcileDecision`. Decode as a `google.protobuf.DescriptorProto`.
final $typed_data.Uint8List routingPolicyReconcileDecisionDescriptor = $convert.base64Decode(
    'Ch5Sb3V0aW5nUG9saWN5UmVjb25jaWxlRGVjaXNpb24SQwoeZXhwZWN0ZWRfY3VycmVudF9wb2'
    'xpY3lfc2hhMjU2GAEgASgJUhtleHBlY3RlZEN1cnJlbnRQb2xpY3lTaGEyNTYSZQoZYWNjZXB0'
    'X2J1aWx0aW5fcmVzb2x1dGlvbhgCIAEoCzInLm5ldHBpbG90LnYxLlNlbGVjdEJ1aWx0SW5Qb2'
    'xpY3lDb21tYW5kSABSF2FjY2VwdEJ1aWx0aW5SZXNvbHV0aW9uEk0KImFja25vd2xlZGdlX2N1'
    'c3RvbV9uZWVkc19hdHRlbnRpb24YAyABKAhIAFIfYWNrbm93bGVkZ2VDdXN0b21OZWVkc0F0dG'
    'VudGlvbkIKCghkZWNpc2lvbg==');

@$core.Deprecated('Use upsertRuntimePolicyRequestDescriptor instead')
const UpsertRuntimePolicyRequest$json = {
  '1': 'UpsertRuntimePolicyRequest',
  '2': [
    {'1': 'profile_id', '3': 1, '4': 1, '5': 9, '10': 'profileId'},
    {
      '1': 'policy',
      '3': 2,
      '4': 1,
      '5': 11,
      '6': '.netpilot.v1.RuntimePolicyCommand',
      '10': 'policy'
    },
    {
      '1': 'built_in',
      '3': 3,
      '4': 1,
      '5': 11,
      '6': '.netpilot.v1.SelectBuiltInPolicyCommand',
      '10': 'builtIn'
    },
    {
      '1': 'custom',
      '3': 4,
      '4': 1,
      '5': 11,
      '6': '.netpilot.v1.UpsertCustomRoutingPolicyCommand',
      '10': 'custom'
    },
  ],
};

/// Descriptor for `UpsertRuntimePolicyRequest`. Decode as a `google.protobuf.DescriptorProto`.
final $typed_data.Uint8List upsertRuntimePolicyRequestDescriptor = $convert.base64Decode(
    'ChpVcHNlcnRSdW50aW1lUG9saWN5UmVxdWVzdBIdCgpwcm9maWxlX2lkGAEgASgJUglwcm9maW'
    'xlSWQSOQoGcG9saWN5GAIgASgLMiEubmV0cGlsb3QudjEuUnVudGltZVBvbGljeUNvbW1hbmRS'
    'BnBvbGljeRJCCghidWlsdF9pbhgDIAEoCzInLm5ldHBpbG90LnYxLlNlbGVjdEJ1aWx0SW5Qb2'
    'xpY3lDb21tYW5kUgdidWlsdEluEkUKBmN1c3RvbRgEIAEoCzItLm5ldHBpbG90LnYxLlVwc2Vy'
    'dEN1c3RvbVJvdXRpbmdQb2xpY3lDb21tYW5kUgZjdXN0b20=');

@$core.Deprecated('Use listBuiltInPoliciesRequestDescriptor instead')
const ListBuiltInPoliciesRequest$json = {
  '1': 'ListBuiltInPoliciesRequest',
  '2': [
    {'1': 'profile_id', '3': 1, '4': 1, '5': 9, '10': 'profileId'},
    {
      '1': 'expected_profile_content_sha256',
      '3': 2,
      '4': 1,
      '5': 9,
      '10': 'expectedProfileContentSha256'
    },
    {
      '1': 'minimum_state_version',
      '3': 3,
      '4': 1,
      '5': 11,
      '6': '.netpilot.v1.StateVersion',
      '9': 0,
      '10': 'minimumStateVersion',
      '17': true
    },
  ],
  '8': [
    {'1': '_minimum_state_version'},
  ],
};

/// Descriptor for `ListBuiltInPoliciesRequest`. Decode as a `google.protobuf.DescriptorProto`.
final $typed_data.Uint8List listBuiltInPoliciesRequestDescriptor = $convert.base64Decode(
    'ChpMaXN0QnVpbHRJblBvbGljaWVzUmVxdWVzdBIdCgpwcm9maWxlX2lkGAEgASgJUglwcm9maW'
    'xlSWQSRQofZXhwZWN0ZWRfcHJvZmlsZV9jb250ZW50X3NoYTI1NhgCIAEoCVIcZXhwZWN0ZWRQ'
    'cm9maWxlQ29udGVudFNoYTI1NhJSChVtaW5pbXVtX3N0YXRlX3ZlcnNpb24YAyABKAsyGS5uZX'
    'RwaWxvdC52MS5TdGF0ZVZlcnNpb25IAFITbWluaW11bVN0YXRlVmVyc2lvbogBAUIYChZfbWlu'
    'aW11bV9zdGF0ZV92ZXJzaW9u');

@$core.Deprecated('Use builtInPolicyResolutionDescriptor instead')
const BuiltInPolicyResolution$json = {
  '1': 'BuiltInPolicyResolution',
  '2': [
    {
      '1': 'ref',
      '3': 1,
      '4': 1,
      '5': 11,
      '6': '.netpilot.v1.BuiltInPolicyRef',
      '10': 'ref'
    },
    {'1': 'display_name_key', '3': 2, '4': 1, '5': 9, '10': 'displayNameKey'},
    {'1': 'description_key', '3': 3, '4': 1, '5': 9, '10': 'descriptionKey'},
    {'1': 'icon_key', '3': 4, '4': 1, '5': 9, '10': 'iconKey'},
    {'1': 'display_order', '3': 5, '4': 1, '5': 13, '10': 'displayOrder'},
    {
      '1': 'compatibility',
      '3': 6,
      '4': 1,
      '5': 14,
      '6': '.netpilot.v1.RoutingPolicyCompatibility',
      '10': 'compatibility'
    },
    {
      '1': 'resolved',
      '3': 7,
      '4': 1,
      '5': 11,
      '6': '.netpilot.v1.RoutingPolicyBundle',
      '10': 'resolved'
    },
    {
      '1': 'issues',
      '3': 8,
      '4': 3,
      '5': 11,
      '6': '.netpilot.v1.RoutingPolicyIssue',
      '10': 'issues'
    },
    {
      '1': 'requires_proxy_path_selection',
      '3': 9,
      '4': 1,
      '5': 8,
      '10': 'requiresProxyPathSelection'
    },
  ],
};

/// Descriptor for `BuiltInPolicyResolution`. Decode as a `google.protobuf.DescriptorProto`.
final $typed_data.Uint8List builtInPolicyResolutionDescriptor = $convert.base64Decode(
    'ChdCdWlsdEluUG9saWN5UmVzb2x1dGlvbhIvCgNyZWYYASABKAsyHS5uZXRwaWxvdC52MS5CdW'
    'lsdEluUG9saWN5UmVmUgNyZWYSKAoQZGlzcGxheV9uYW1lX2tleRgCIAEoCVIOZGlzcGxheU5h'
    'bWVLZXkSJwoPZGVzY3JpcHRpb25fa2V5GAMgASgJUg5kZXNjcmlwdGlvbktleRIZCghpY29uX2'
    'tleRgEIAEoCVIHaWNvbktleRIjCg1kaXNwbGF5X29yZGVyGAUgASgNUgxkaXNwbGF5T3JkZXIS'
    'TQoNY29tcGF0aWJpbGl0eRgGIAEoDjInLm5ldHBpbG90LnYxLlJvdXRpbmdQb2xpY3lDb21wYX'
    'RpYmlsaXR5Ug1jb21wYXRpYmlsaXR5EjwKCHJlc29sdmVkGAcgASgLMiAubmV0cGlsb3QudjEu'
    'Um91dGluZ1BvbGljeUJ1bmRsZVIIcmVzb2x2ZWQSNwoGaXNzdWVzGAggAygLMh8ubmV0cGlsb3'
    'QudjEuUm91dGluZ1BvbGljeUlzc3VlUgZpc3N1ZXMSQQodcmVxdWlyZXNfcHJveHlfcGF0aF9z'
    'ZWxlY3Rpb24YCSABKAhSGnJlcXVpcmVzUHJveHlQYXRoU2VsZWN0aW9u');

@$core.Deprecated('Use listBuiltInPoliciesResponseDescriptor instead')
const ListBuiltInPoliciesResponse$json = {
  '1': 'ListBuiltInPoliciesResponse',
  '2': [
    {'1': 'profile_id', '3': 1, '4': 1, '5': 9, '10': 'profileId'},
    {
      '1': 'profile_content_sha256',
      '3': 2,
      '4': 1,
      '5': 9,
      '10': 'profileContentSha256'
    },
    {
      '1': 'policies',
      '3': 3,
      '4': 3,
      '5': 11,
      '6': '.netpilot.v1.BuiltInPolicyResolution',
      '10': 'policies'
    },
    {
      '1': 'state_version',
      '3': 4,
      '4': 1,
      '5': 11,
      '6': '.netpilot.v1.StateVersion',
      '10': 'stateVersion'
    },
    {'1': 'catalog_sha256', '3': 5, '4': 1, '5': 9, '10': 'catalogSha256'},
  ],
};

/// Descriptor for `ListBuiltInPoliciesResponse`. Decode as a `google.protobuf.DescriptorProto`.
final $typed_data.Uint8List listBuiltInPoliciesResponseDescriptor = $convert.base64Decode(
    'ChtMaXN0QnVpbHRJblBvbGljaWVzUmVzcG9uc2USHQoKcHJvZmlsZV9pZBgBIAEoCVIJcHJvZm'
    'lsZUlkEjQKFnByb2ZpbGVfY29udGVudF9zaGEyNTYYAiABKAlSFHByb2ZpbGVDb250ZW50U2hh'
    'MjU2EkAKCHBvbGljaWVzGAMgAygLMiQubmV0cGlsb3QudjEuQnVpbHRJblBvbGljeVJlc29sdX'
    'Rpb25SCHBvbGljaWVzEj4KDXN0YXRlX3ZlcnNpb24YBCABKAsyGS5uZXRwaWxvdC52MS5TdGF0'
    'ZVZlcnNpb25SDHN0YXRlVmVyc2lvbhIlCg5jYXRhbG9nX3NoYTI1NhgFIAEoCVINY2F0YWxvZ1'
    'NoYTI1Ng==');

@$core.Deprecated(
    'Use adoptLegacyRoutingPolicyAuthorityRequestDescriptor instead')
const AdoptLegacyRoutingPolicyAuthorityRequest$json = {
  '1': 'AdoptLegacyRoutingPolicyAuthorityRequest',
  '2': [
    {
      '1': 'expected_catalog_state_version',
      '3': 1,
      '4': 1,
      '5': 11,
      '6': '.netpilot.v1.StateVersion',
      '10': 'expectedCatalogStateVersion'
    },
    {
      '1': 'legacy_smart_routing',
      '3': 2,
      '4': 1,
      '5': 8,
      '9': 0,
      '10': 'legacySmartRouting',
      '17': true
    },
    {
      '1': 'legacy_preferences_generation',
      '3': 3,
      '4': 1,
      '5': 4,
      '10': 'legacyPreferencesGeneration'
    },
    {
      '1': 'legacy_host_state_version',
      '3': 4,
      '4': 1,
      '5': 11,
      '6': '.netpilot.v1.HostStateVersion',
      '10': 'legacyHostStateVersion'
    },
  ],
  '8': [
    {'1': '_legacy_smart_routing'},
  ],
};

/// Descriptor for `AdoptLegacyRoutingPolicyAuthorityRequest`. Decode as a `google.protobuf.DescriptorProto`.
final $typed_data.Uint8List adoptLegacyRoutingPolicyAuthorityRequestDescriptor = $convert.base64Decode(
    'CihBZG9wdExlZ2FjeVJvdXRpbmdQb2xpY3lBdXRob3JpdHlSZXF1ZXN0El4KHmV4cGVjdGVkX2'
    'NhdGFsb2dfc3RhdGVfdmVyc2lvbhgBIAEoCzIZLm5ldHBpbG90LnYxLlN0YXRlVmVyc2lvblIb'
    'ZXhwZWN0ZWRDYXRhbG9nU3RhdGVWZXJzaW9uEjUKFGxlZ2FjeV9zbWFydF9yb3V0aW5nGAIgAS'
    'gISABSEmxlZ2FjeVNtYXJ0Um91dGluZ4gBARJCCh1sZWdhY3lfcHJlZmVyZW5jZXNfZ2VuZXJh'
    'dGlvbhgDIAEoBFIbbGVnYWN5UHJlZmVyZW5jZXNHZW5lcmF0aW9uElgKGWxlZ2FjeV9ob3N0X3'
    'N0YXRlX3ZlcnNpb24YBCABKAsyHS5uZXRwaWxvdC52MS5Ib3N0U3RhdGVWZXJzaW9uUhZsZWdh'
    'Y3lIb3N0U3RhdGVWZXJzaW9uQhcKFV9sZWdhY3lfc21hcnRfcm91dGluZw==');

@$core.Deprecated(
    'Use adoptLegacyRoutingPolicyAuthorityResponseDescriptor instead')
const AdoptLegacyRoutingPolicyAuthorityResponse$json = {
  '1': 'AdoptLegacyRoutingPolicyAuthorityResponse',
  '2': [
    {
      '1': 'mutation',
      '3': 1,
      '4': 1,
      '5': 11,
      '6': '.netpilot.v1.MutationReceipt',
      '10': 'mutation'
    },
    {
      '1': 'adoption_witness_sha256',
      '3': 2,
      '4': 1,
      '5': 9,
      '10': 'adoptionWitnessSha256'
    },
  ],
};

/// Descriptor for `AdoptLegacyRoutingPolicyAuthorityResponse`. Decode as a `google.protobuf.DescriptorProto`.
final $typed_data.Uint8List
    adoptLegacyRoutingPolicyAuthorityResponseDescriptor = $convert.base64Decode(
        'CilBZG9wdExlZ2FjeVJvdXRpbmdQb2xpY3lBdXRob3JpdHlSZXNwb25zZRI4CghtdXRhdGlvbh'
        'gBIAEoCzIcLm5ldHBpbG90LnYxLk11dGF0aW9uUmVjZWlwdFIIbXV0YXRpb24SNgoXYWRvcHRp'
        'b25fd2l0bmVzc19zaGEyNTYYAiABKAlSFWFkb3B0aW9uV2l0bmVzc1NoYTI1Ng==');

@$core.Deprecated('Use ruleOverlayCommandDescriptor instead')
const RuleOverlayCommand$json = {
  '1': 'RuleOverlayCommand',
  '2': [
    {'1': 'name', '3': 1, '4': 1, '5': 9, '10': 'name'},
    {
      '1': 'enabled',
      '3': 2,
      '4': 1,
      '5': 8,
      '9': 0,
      '10': 'enabled',
      '17': true
    },
    {
      '1': 'kind',
      '3': 3,
      '4': 1,
      '5': 14,
      '6': '.netpilot.v1.RuntimeMatchKind',
      '10': 'kind'
    },
    {'1': 'value', '3': 4, '4': 1, '5': 9, '10': 'value'},
    {
      '1': 'candidate_paths',
      '3': 5,
      '4': 3,
      '5': 11,
      '6': '.netpilot.v1.PathRef',
      '10': 'candidatePaths'
    },
    {
      '1': 'strategy',
      '3': 6,
      '4': 1,
      '5': 14,
      '6': '.netpilot.v1.RuntimeStrategy',
      '10': 'strategy'
    },
    {'1': 'cache_ttl_seconds', '3': 7, '4': 1, '5': 4, '10': 'cacheTtlSeconds'},
    {
      '1': 'fixed_path',
      '3': 8,
      '4': 1,
      '5': 11,
      '6': '.netpilot.v1.PathRef',
      '10': 'fixedPath'
    },
  ],
  '8': [
    {'1': '_enabled'},
  ],
};

/// Descriptor for `RuleOverlayCommand`. Decode as a `google.protobuf.DescriptorProto`.
final $typed_data.Uint8List ruleOverlayCommandDescriptor = $convert.base64Decode(
    'ChJSdWxlT3ZlcmxheUNvbW1hbmQSEgoEbmFtZRgBIAEoCVIEbmFtZRIdCgdlbmFibGVkGAIgAS'
    'gISABSB2VuYWJsZWSIAQESMQoEa2luZBgDIAEoDjIdLm5ldHBpbG90LnYxLlJ1bnRpbWVNYXRj'
    'aEtpbmRSBGtpbmQSFAoFdmFsdWUYBCABKAlSBXZhbHVlEj0KD2NhbmRpZGF0ZV9wYXRocxgFIA'
    'MoCzIULm5ldHBpbG90LnYxLlBhdGhSZWZSDmNhbmRpZGF0ZVBhdGhzEjgKCHN0cmF0ZWd5GAYg'
    'ASgOMhwubmV0cGlsb3QudjEuUnVudGltZVN0cmF0ZWd5UghzdHJhdGVneRIqChFjYWNoZV90dG'
    'xfc2Vjb25kcxgHIAEoBFIPY2FjaGVUdGxTZWNvbmRzEjMKCmZpeGVkX3BhdGgYCCABKAsyFC5u'
    'ZXRwaWxvdC52MS5QYXRoUmVmUglmaXhlZFBhdGhCCgoIX2VuYWJsZWQ=');

@$core.Deprecated('Use updateRuleOverlayCommandDescriptor instead')
const UpdateRuleOverlayCommand$json = {
  '1': 'UpdateRuleOverlayCommand',
  '2': [
    {'1': 'rule_id', '3': 1, '4': 1, '5': 9, '10': 'ruleId'},
    {
      '1': 'rule',
      '3': 2,
      '4': 1,
      '5': 11,
      '6': '.netpilot.v1.RuleOverlayCommand',
      '10': 'rule'
    },
  ],
};

/// Descriptor for `UpdateRuleOverlayCommand`. Decode as a `google.protobuf.DescriptorProto`.
final $typed_data.Uint8List updateRuleOverlayCommandDescriptor =
    $convert.base64Decode(
        'ChhVcGRhdGVSdWxlT3ZlcmxheUNvbW1hbmQSFwoHcnVsZV9pZBgBIAEoCVIGcnVsZUlkEjMKBH'
        'J1bGUYAiABKAsyHy5uZXRwaWxvdC52MS5SdWxlT3ZlcmxheUNvbW1hbmRSBHJ1bGU=');

@$core.Deprecated('Use upsertRuleOverlayRequestDescriptor instead')
const UpsertRuleOverlayRequest$json = {
  '1': 'UpsertRuleOverlayRequest',
  '2': [
    {'1': 'profile_id', '3': 1, '4': 1, '5': 9, '10': 'profileId'},
    {
      '1': 'create',
      '3': 2,
      '4': 1,
      '5': 11,
      '6': '.netpilot.v1.RuleOverlayCommand',
      '9': 0,
      '10': 'create'
    },
    {
      '1': 'update',
      '3': 3,
      '4': 1,
      '5': 11,
      '6': '.netpilot.v1.UpdateRuleOverlayCommand',
      '9': 0,
      '10': 'update'
    },
    {
      '1': 'expected_configuration_revision',
      '3': 4,
      '4': 1,
      '5': 9,
      '9': 1,
      '10': 'expectedConfigurationRevision',
      '17': true
    },
  ],
  '8': [
    {'1': 'action'},
    {'1': '_expected_configuration_revision'},
  ],
};

/// Descriptor for `UpsertRuleOverlayRequest`. Decode as a `google.protobuf.DescriptorProto`.
final $typed_data.Uint8List upsertRuleOverlayRequestDescriptor = $convert.base64Decode(
    'ChhVcHNlcnRSdWxlT3ZlcmxheVJlcXVlc3QSHQoKcHJvZmlsZV9pZBgBIAEoCVIJcHJvZmlsZU'
    'lkEjkKBmNyZWF0ZRgCIAEoCzIfLm5ldHBpbG90LnYxLlJ1bGVPdmVybGF5Q29tbWFuZEgAUgZj'
    'cmVhdGUSPwoGdXBkYXRlGAMgASgLMiUubmV0cGlsb3QudjEuVXBkYXRlUnVsZU92ZXJsYXlDb2'
    '1tYW5kSABSBnVwZGF0ZRJLCh9leHBlY3RlZF9jb25maWd1cmF0aW9uX3JldmlzaW9uGAQgASgJ'
    'SAFSHWV4cGVjdGVkQ29uZmlndXJhdGlvblJldmlzaW9uiAEBQggKBmFjdGlvbkIiCiBfZXhwZW'
    'N0ZWRfY29uZmlndXJhdGlvbl9yZXZpc2lvbg==');

@$core.Deprecated('Use deleteRuleOverlayRequestDescriptor instead')
const DeleteRuleOverlayRequest$json = {
  '1': 'DeleteRuleOverlayRequest',
  '2': [
    {'1': 'profile_id', '3': 1, '4': 1, '5': 9, '10': 'profileId'},
    {'1': 'rule_id', '3': 2, '4': 1, '5': 9, '10': 'ruleId'},
    {
      '1': 'expected_configuration_revision',
      '3': 3,
      '4': 1,
      '5': 9,
      '9': 0,
      '10': 'expectedConfigurationRevision',
      '17': true
    },
  ],
  '8': [
    {'1': '_expected_configuration_revision'},
  ],
};

/// Descriptor for `DeleteRuleOverlayRequest`. Decode as a `google.protobuf.DescriptorProto`.
final $typed_data.Uint8List deleteRuleOverlayRequestDescriptor = $convert.base64Decode(
    'ChhEZWxldGVSdWxlT3ZlcmxheVJlcXVlc3QSHQoKcHJvZmlsZV9pZBgBIAEoCVIJcHJvZmlsZU'
    'lkEhcKB3J1bGVfaWQYAiABKAlSBnJ1bGVJZBJLCh9leHBlY3RlZF9jb25maWd1cmF0aW9uX3Jl'
    'dmlzaW9uGAMgASgJSABSHWV4cGVjdGVkQ29uZmlndXJhdGlvblJldmlzaW9uiAEBQiIKIF9leH'
    'BlY3RlZF9jb25maWd1cmF0aW9uX3JldmlzaW9u');

@$core.Deprecated('Use clearAllDecisionCacheDescriptor instead')
const ClearAllDecisionCache$json = {
  '1': 'ClearAllDecisionCache',
};

/// Descriptor for `ClearAllDecisionCache`. Decode as a `google.protobuf.DescriptorProto`.
final $typed_data.Uint8List clearAllDecisionCacheDescriptor =
    $convert.base64Decode('ChVDbGVhckFsbERlY2lzaW9uQ2FjaGU=');

@$core.Deprecated('Use decisionCacheMatchDescriptor instead')
const DecisionCacheMatch$json = {
  '1': 'DecisionCacheMatch',
  '2': [
    {
      '1': 'match_kind',
      '3': 1,
      '4': 1,
      '5': 14,
      '6': '.netpilot.v1.RuntimeMatchKind',
      '10': 'matchKind'
    },
    {'1': 'match_value', '3': 2, '4': 1, '5': 9, '10': 'matchValue'},
  ],
};

/// Descriptor for `DecisionCacheMatch`. Decode as a `google.protobuf.DescriptorProto`.
final $typed_data.Uint8List decisionCacheMatchDescriptor = $convert.base64Decode(
    'ChJEZWNpc2lvbkNhY2hlTWF0Y2gSPAoKbWF0Y2hfa2luZBgBIAEoDjIdLm5ldHBpbG90LnYxLl'
    'J1bnRpbWVNYXRjaEtpbmRSCW1hdGNoS2luZBIfCgttYXRjaF92YWx1ZRgCIAEoCVIKbWF0Y2hW'
    'YWx1ZQ==');

@$core.Deprecated('Use clearDecisionCacheRequestDescriptor instead')
const ClearDecisionCacheRequest$json = {
  '1': 'ClearDecisionCacheRequest',
  '2': [
    {'1': 'profile_id', '3': 1, '4': 1, '5': 9, '10': 'profileId'},
    {
      '1': 'all',
      '3': 2,
      '4': 1,
      '5': 11,
      '6': '.netpilot.v1.ClearAllDecisionCache',
      '9': 0,
      '10': 'all'
    },
    {
      '1': 'match',
      '3': 3,
      '4': 1,
      '5': 11,
      '6': '.netpilot.v1.DecisionCacheMatch',
      '9': 0,
      '10': 'match'
    },
  ],
  '8': [
    {'1': 'scope'},
  ],
};

/// Descriptor for `ClearDecisionCacheRequest`. Decode as a `google.protobuf.DescriptorProto`.
final $typed_data.Uint8List clearDecisionCacheRequestDescriptor = $convert.base64Decode(
    'ChlDbGVhckRlY2lzaW9uQ2FjaGVSZXF1ZXN0Eh0KCnByb2ZpbGVfaWQYASABKAlSCXByb2ZpbG'
    'VJZBI2CgNhbGwYAiABKAsyIi5uZXRwaWxvdC52MS5DbGVhckFsbERlY2lzaW9uQ2FjaGVIAFID'
    'YWxsEjcKBW1hdGNoGAMgASgLMh8ubmV0cGlsb3QudjEuRGVjaXNpb25DYWNoZU1hdGNoSABSBW'
    '1hdGNoQgcKBXNjb3Bl');

@$core.Deprecated('Use restoreDecisionCacheRequestDescriptor instead')
const RestoreDecisionCacheRequest$json = {
  '1': 'RestoreDecisionCacheRequest',
  '2': [
    {'1': 'profile_id', '3': 1, '4': 1, '5': 9, '10': 'profileId'},
    {'1': 'runtime_change_id', '3': 2, '4': 1, '5': 9, '10': 'runtimeChangeId'},
  ],
};

/// Descriptor for `RestoreDecisionCacheRequest`. Decode as a `google.protobuf.DescriptorProto`.
final $typed_data.Uint8List restoreDecisionCacheRequestDescriptor =
    $convert.base64Decode(
        'ChtSZXN0b3JlRGVjaXNpb25DYWNoZVJlcXVlc3QSHQoKcHJvZmlsZV9pZBgBIAEoCVIJcHJvZm'
        'lsZUlkEioKEXJ1bnRpbWVfY2hhbmdlX2lkGAIgASgJUg9ydW50aW1lQ2hhbmdlSWQ=');

@$core.Deprecated('Use clearRuntimeDiagnosticsRequestDescriptor instead')
const ClearRuntimeDiagnosticsRequest$json = {
  '1': 'ClearRuntimeDiagnosticsRequest',
  '2': [
    {'1': 'profile_id', '3': 1, '4': 1, '5': 9, '10': 'profileId'},
  ],
};

/// Descriptor for `ClearRuntimeDiagnosticsRequest`. Decode as a `google.protobuf.DescriptorProto`.
final $typed_data.Uint8List clearRuntimeDiagnosticsRequestDescriptor =
    $convert.base64Decode(
        'Ch5DbGVhclJ1bnRpbWVEaWFnbm9zdGljc1JlcXVlc3QSHQoKcHJvZmlsZV9pZBgBIAEoCVIJcH'
        'JvZmlsZUlk');

@$core.Deprecated('Use runtimeMutationResponseDescriptor instead')
const RuntimeMutationResponse$json = {
  '1': 'RuntimeMutationResponse',
  '2': [
    {'1': 'profile_id', '3': 1, '4': 1, '5': 9, '10': 'profileId'},
    {
      '1': 'mutation',
      '3': 2,
      '4': 1,
      '5': 11,
      '6': '.netpilot.v1.MutationReceipt',
      '10': 'mutation'
    },
  ],
};

/// Descriptor for `RuntimeMutationResponse`. Decode as a `google.protobuf.DescriptorProto`.
final $typed_data.Uint8List runtimeMutationResponseDescriptor = $convert.base64Decode(
    'ChdSdW50aW1lTXV0YXRpb25SZXNwb25zZRIdCgpwcm9maWxlX2lkGAEgASgJUglwcm9maWxlSW'
    'QSOAoIbXV0YXRpb24YAiABKAsyHC5uZXRwaWxvdC52MS5NdXRhdGlvblJlY2VpcHRSCG11dGF0'
    'aW9u');

@$core.Deprecated('Use reconcileExpiredDecisionCachesRequestDescriptor instead')
const ReconcileExpiredDecisionCachesRequest$json = {
  '1': 'ReconcileExpiredDecisionCachesRequest',
  '2': [
    {'1': 'profile_id', '3': 1, '4': 1, '5': 9, '10': 'profileId'},
  ],
};

/// Descriptor for `ReconcileExpiredDecisionCachesRequest`. Decode as a `google.protobuf.DescriptorProto`.
final $typed_data.Uint8List reconcileExpiredDecisionCachesRequestDescriptor =
    $convert.base64Decode(
        'CiVSZWNvbmNpbGVFeHBpcmVkRGVjaXNpb25DYWNoZXNSZXF1ZXN0Eh0KCnByb2ZpbGVfaWQYAS'
        'ABKAlSCXByb2ZpbGVJZA==');

@$core
    .Deprecated('Use reconcileExpiredDecisionCachesResponseDescriptor instead')
const ReconcileExpiredDecisionCachesResponse$json = {
  '1': 'ReconcileExpiredDecisionCachesResponse',
  '2': [
    {'1': 'profile_id', '3': 1, '4': 1, '5': 9, '10': 'profileId'},
    {'1': 'changed', '3': 2, '4': 1, '5': 8, '10': 'changed'},
    {
      '1': 'expired_decision_count',
      '3': 3,
      '4': 1,
      '5': 13,
      '10': 'expiredDecisionCount'
    },
    {
      '1': 'state_version',
      '3': 4,
      '4': 1,
      '5': 11,
      '6': '.netpilot.v1.StateVersion',
      '10': 'stateVersion'
    },
    {
      '1': 'committed_unix_seconds',
      '3': 5,
      '4': 1,
      '5': 3,
      '9': 0,
      '10': 'committedUnixSeconds',
      '17': true
    },
    {
      '1': 'next_decision_expiry_unix_seconds',
      '3': 6,
      '4': 1,
      '5': 3,
      '9': 1,
      '10': 'nextDecisionExpiryUnixSeconds',
      '17': true
    },
  ],
  '8': [
    {'1': '_committed_unix_seconds'},
    {'1': '_next_decision_expiry_unix_seconds'},
  ],
};

/// Descriptor for `ReconcileExpiredDecisionCachesResponse`. Decode as a `google.protobuf.DescriptorProto`.
final $typed_data.Uint8List reconcileExpiredDecisionCachesResponseDescriptor = $convert.base64Decode(
    'CiZSZWNvbmNpbGVFeHBpcmVkRGVjaXNpb25DYWNoZXNSZXNwb25zZRIdCgpwcm9maWxlX2lkGA'
    'EgASgJUglwcm9maWxlSWQSGAoHY2hhbmdlZBgCIAEoCFIHY2hhbmdlZBI0ChZleHBpcmVkX2Rl'
    'Y2lzaW9uX2NvdW50GAMgASgNUhRleHBpcmVkRGVjaXNpb25Db3VudBI+Cg1zdGF0ZV92ZXJzaW'
    '9uGAQgASgLMhkubmV0cGlsb3QudjEuU3RhdGVWZXJzaW9uUgxzdGF0ZVZlcnNpb24SOQoWY29t'
    'bWl0dGVkX3VuaXhfc2Vjb25kcxgFIAEoA0gAUhRjb21taXR0ZWRVbml4U2Vjb25kc4gBARJNCi'
    'FuZXh0X2RlY2lzaW9uX2V4cGlyeV91bml4X3NlY29uZHMYBiABKANIAVIdbmV4dERlY2lzaW9u'
    'RXhwaXJ5VW5peFNlY29uZHOIAQFCGQoXX2NvbW1pdHRlZF91bml4X3NlY29uZHNCJAoiX25leH'
    'RfZGVjaXNpb25fZXhwaXJ5X3VuaXhfc2Vjb25kcw==');

@$core.Deprecated('Use runtimeNodeTrafficDescriptor instead')
const RuntimeNodeTraffic$json = {
  '1': 'RuntimeNodeTraffic',
  '2': [
    {'1': 'upload_bytes', '3': 1, '4': 1, '5': 4, '10': 'uploadBytes'},
    {'1': 'download_bytes', '3': 2, '4': 1, '5': 4, '10': 'downloadBytes'},
  ],
};

/// Descriptor for `RuntimeNodeTraffic`. Decode as a `google.protobuf.DescriptorProto`.
final $typed_data.Uint8List runtimeNodeTrafficDescriptor = $convert.base64Decode(
    'ChJSdW50aW1lTm9kZVRyYWZmaWMSIQoMdXBsb2FkX2J5dGVzGAEgASgEUgt1cGxvYWRCeXRlcx'
    'IlCg5kb3dubG9hZF9ieXRlcxgCIAEoBFINZG93bmxvYWRCeXRlcw==');

@$core.Deprecated('Use runtimeSessionNodeTrafficDescriptor instead')
const RuntimeSessionNodeTraffic$json = {
  '1': 'RuntimeSessionNodeTraffic',
  '2': [
    {
      '1': 'nodes',
      '3': 1,
      '4': 3,
      '5': 11,
      '6': '.netpilot.v1.RuntimeSessionNodeTraffic.NodesEntry',
      '10': 'nodes'
    },
  ],
  '3': [RuntimeSessionNodeTraffic_NodesEntry$json],
};

@$core.Deprecated('Use runtimeSessionNodeTrafficDescriptor instead')
const RuntimeSessionNodeTraffic_NodesEntry$json = {
  '1': 'NodesEntry',
  '2': [
    {'1': 'key', '3': 1, '4': 1, '5': 9, '10': 'key'},
    {
      '1': 'value',
      '3': 2,
      '4': 1,
      '5': 11,
      '6': '.netpilot.v1.RuntimeNodeTraffic',
      '10': 'value'
    },
  ],
  '7': {'7': true},
};

/// Descriptor for `RuntimeSessionNodeTraffic`. Decode as a `google.protobuf.DescriptorProto`.
final $typed_data.Uint8List runtimeSessionNodeTrafficDescriptor = $convert.base64Decode(
    'ChlSdW50aW1lU2Vzc2lvbk5vZGVUcmFmZmljEkcKBW5vZGVzGAEgAygLMjEubmV0cGlsb3Qudj'
    'EuUnVudGltZVNlc3Npb25Ob2RlVHJhZmZpYy5Ob2Rlc0VudHJ5UgVub2RlcxpZCgpOb2Rlc0Vu'
    'dHJ5EhAKA2tleRgBIAEoCVIDa2V5EjUKBXZhbHVlGAIgASgLMh8ubmV0cGlsb3QudjEuUnVudG'
    'ltZU5vZGVUcmFmZmljUgV2YWx1ZToCOAE=');

@$core.Deprecated('Use runtimeMonitorStatusDescriptor instead')
const RuntimeMonitorStatus$json = {
  '1': 'RuntimeMonitorStatus',
  '2': [
    {'1': 'event_count', '3': 1, '4': 1, '5': 4, '10': 'eventCount'},
    {
      '1': 'observation_reports',
      '3': 2,
      '4': 1,
      '5': 4,
      '10': 'observationReports'
    },
    {
      '1': 'observations_reported',
      '3': 3,
      '4': 1,
      '5': 4,
      '10': 'observationsReported'
    },
    {'1': 'metric_reports', '3': 4, '4': 1, '5': 4, '10': 'metricReports'},
    {
      '1': 'metric_samples_reported',
      '3': 5,
      '4': 1,
      '5': 4,
      '10': 'metricSamplesReported'
    },
    {
      '1': 'successful_metric_samples_skipped',
      '3': 6,
      '4': 1,
      '5': 4,
      '10': 'successfulMetricSamplesSkipped'
    },
    {
      '1': 'skipped_event_count',
      '3': 7,
      '4': 1,
      '5': 4,
      '10': 'skippedEventCount'
    },
    {'1': 'probe_queued', '3': 8, '4': 1, '5': 4, '10': 'probeQueued'},
    {'1': 'probe_run', '3': 9, '4': 1, '5': 4, '10': 'probeRun'},
    {'1': 'report_failures', '3': 11, '4': 1, '5': 4, '10': 'reportFailures'},
    {'1': 'last_error', '3': 12, '4': 1, '5': 9, '10': 'lastError'},
    {
      '1': 'pending_event_batches',
      '3': 13,
      '4': 1,
      '5': 4,
      '10': 'pendingEventBatches'
    },
    {
      '1': 'dropped_event_batches',
      '3': 14,
      '4': 1,
      '5': 4,
      '10': 'droppedEventBatches'
    },
    {
      '1': 'connection_state',
      '3': 16,
      '4': 1,
      '5': 14,
      '6': '.netpilot.v1.RuntimeMonitorConnectionState',
      '10': 'connectionState'
    },
    {
      '1': 'adaptive_route_plan',
      '3': 17,
      '4': 1,
      '5': 11,
      '6': '.netpilot.v1.AdaptiveRoutePlanStatus',
      '10': 'adaptiveRoutePlan'
    },
    {
      '1': 'adaptive_route_plan_outcome',
      '3': 18,
      '4': 1,
      '5': 11,
      '6': '.netpilot.v1.AdaptiveRoutePlanOutcome',
      '10': 'adaptiveRoutePlanOutcome'
    },
    {
      '1': 'adaptive_route_plan_refresh_state',
      '3': 19,
      '4': 1,
      '5': 14,
      '6': '.netpilot.v1.AdaptiveRoutePlanRefreshState',
      '10': 'adaptiveRoutePlanRefreshState'
    },
    {
      '1': 'scoped_enhancement',
      '3': 20,
      '4': 1,
      '5': 11,
      '6': '.netpilot.v1.ScopedEnhancementExecutionStatus',
      '10': 'scopedEnhancement'
    },
    {
      '1': 'route_authority_source',
      '3': 21,
      '4': 1,
      '5': 11,
      '6': '.netpilot.v1.RouteAuthoritySource',
      '10': 'routeAuthoritySource'
    },
    {
      '1': 'session_node_traffic',
      '3': 22,
      '4': 1,
      '5': 11,
      '6': '.netpilot.v1.RuntimeSessionNodeTraffic',
      '10': 'sessionNodeTraffic'
    },
  ],
  '9': [
    {'1': 10, '2': 11},
    {'1': 15, '2': 16},
  ],
  '10': ['reload_requests'],
};

/// Descriptor for `RuntimeMonitorStatus`. Decode as a `google.protobuf.DescriptorProto`.
final $typed_data.Uint8List runtimeMonitorStatusDescriptor = $convert.base64Decode(
    'ChRSdW50aW1lTW9uaXRvclN0YXR1cxIfCgtldmVudF9jb3VudBgBIAEoBFIKZXZlbnRDb3VudB'
    'IvChNvYnNlcnZhdGlvbl9yZXBvcnRzGAIgASgEUhJvYnNlcnZhdGlvblJlcG9ydHMSMwoVb2Jz'
    'ZXJ2YXRpb25zX3JlcG9ydGVkGAMgASgEUhRvYnNlcnZhdGlvbnNSZXBvcnRlZBIlCg5tZXRyaW'
    'NfcmVwb3J0cxgEIAEoBFINbWV0cmljUmVwb3J0cxI2ChdtZXRyaWNfc2FtcGxlc19yZXBvcnRl'
    'ZBgFIAEoBFIVbWV0cmljU2FtcGxlc1JlcG9ydGVkEkkKIXN1Y2Nlc3NmdWxfbWV0cmljX3NhbX'
    'BsZXNfc2tpcHBlZBgGIAEoBFIec3VjY2Vzc2Z1bE1ldHJpY1NhbXBsZXNTa2lwcGVkEi4KE3Nr'
    'aXBwZWRfZXZlbnRfY291bnQYByABKARSEXNraXBwZWRFdmVudENvdW50EiEKDHByb2JlX3F1ZX'
    'VlZBgIIAEoBFILcHJvYmVRdWV1ZWQSGwoJcHJvYmVfcnVuGAkgASgEUghwcm9iZVJ1bhInCg9y'
    'ZXBvcnRfZmFpbHVyZXMYCyABKARSDnJlcG9ydEZhaWx1cmVzEh0KCmxhc3RfZXJyb3IYDCABKA'
    'lSCWxhc3RFcnJvchIyChVwZW5kaW5nX2V2ZW50X2JhdGNoZXMYDSABKARSE3BlbmRpbmdFdmVu'
    'dEJhdGNoZXMSMgoVZHJvcHBlZF9ldmVudF9iYXRjaGVzGA4gASgEUhNkcm9wcGVkRXZlbnRCYX'
    'RjaGVzElUKEGNvbm5lY3Rpb25fc3RhdGUYECABKA4yKi5uZXRwaWxvdC52MS5SdW50aW1lTW9u'
    'aXRvckNvbm5lY3Rpb25TdGF0ZVIPY29ubmVjdGlvblN0YXRlElQKE2FkYXB0aXZlX3JvdXRlX3'
    'BsYW4YESABKAsyJC5uZXRwaWxvdC52MS5BZGFwdGl2ZVJvdXRlUGxhblN0YXR1c1IRYWRhcHRp'
    'dmVSb3V0ZVBsYW4SZAobYWRhcHRpdmVfcm91dGVfcGxhbl9vdXRjb21lGBIgASgLMiUubmV0cG'
    'lsb3QudjEuQWRhcHRpdmVSb3V0ZVBsYW5PdXRjb21lUhhhZGFwdGl2ZVJvdXRlUGxhbk91dGNv'
    'bWUSdAohYWRhcHRpdmVfcm91dGVfcGxhbl9yZWZyZXNoX3N0YXRlGBMgASgOMioubmV0cGlsb3'
    'QudjEuQWRhcHRpdmVSb3V0ZVBsYW5SZWZyZXNoU3RhdGVSHWFkYXB0aXZlUm91dGVQbGFuUmVm'
    'cmVzaFN0YXRlElwKEnNjb3BlZF9lbmhhbmNlbWVudBgUIAEoCzItLm5ldHBpbG90LnYxLlNjb3'
    'BlZEVuaGFuY2VtZW50RXhlY3V0aW9uU3RhdHVzUhFzY29wZWRFbmhhbmNlbWVudBJXChZyb3V0'
    'ZV9hdXRob3JpdHlfc291cmNlGBUgASgLMiEubmV0cGlsb3QudjEuUm91dGVBdXRob3JpdHlTb3'
    'VyY2VSFHJvdXRlQXV0aG9yaXR5U291cmNlElgKFHNlc3Npb25fbm9kZV90cmFmZmljGBYgASgL'
    'MiYubmV0cGlsb3QudjEuUnVudGltZVNlc3Npb25Ob2RlVHJhZmZpY1ISc2Vzc2lvbk5vZGVUcm'
    'FmZmljSgQIChALSgQIDxAQUg9yZWxvYWRfcmVxdWVzdHM=');

@$core.Deprecated('Use routeAuthoritySourceDescriptor instead')
const RouteAuthoritySource$json = {
  '1': 'RouteAuthoritySource',
  '2': [
    {'1': 'owner_epoch', '3': 1, '4': 1, '5': 9, '10': 'ownerEpoch'},
    {'1': 'artifact_sha256', '3': 2, '4': 1, '5': 9, '10': 'artifactSha256'},
    {'1': 'profile_id', '3': 3, '4': 1, '5': 9, '10': 'profileId'},
  ],
};

/// Descriptor for `RouteAuthoritySource`. Decode as a `google.protobuf.DescriptorProto`.
final $typed_data.Uint8List routeAuthoritySourceDescriptor = $convert.base64Decode(
    'ChRSb3V0ZUF1dGhvcml0eVNvdXJjZRIfCgtvd25lcl9lcG9jaBgBIAEoCVIKb3duZXJFcG9jaB'
    'InCg9hcnRpZmFjdF9zaGEyNTYYAiABKAlSDmFydGlmYWN0U2hhMjU2Eh0KCnByb2ZpbGVfaWQY'
    'AyABKAlSCXByb2ZpbGVJZA==');

@$core.Deprecated('Use scopedEnhancementExecutionStatusDescriptor instead')
const ScopedEnhancementExecutionStatus$json = {
  '1': 'ScopedEnhancementExecutionStatus',
  '2': [
    {
      '1': 'installed',
      '3': 1,
      '4': 1,
      '5': 8,
      '9': 0,
      '10': 'installed',
      '17': true
    },
    {
      '1': 'current',
      '3': 2,
      '4': 1,
      '5': 8,
      '9': 1,
      '10': 'current',
      '17': true
    },
    {'1': 'scope_count', '3': 3, '4': 1, '5': 13, '10': 'scopeCount'},
    {'1': 'owner_epoch', '3': 4, '4': 1, '5': 9, '10': 'ownerEpoch'},
    {
      '1': 'loaded_artifact_sha256',
      '3': 5,
      '4': 1,
      '5': 9,
      '10': 'loadedArtifactSha256'
    },
    {
      '1': 'valid_until_unix_ms',
      '3': 6,
      '4': 1,
      '5': 3,
      '10': 'validUntilUnixMs'
    },
    {
      '1': 'tcp_only',
      '3': 7,
      '4': 1,
      '5': 8,
      '9': 2,
      '10': 'tcpOnly',
      '17': true
    },
    {
      '1': 'network_context_id',
      '3': 8,
      '4': 1,
      '5': 9,
      '10': 'networkContextId'
    },
    {
      '1': 'android_network_generation',
      '3': 9,
      '4': 1,
      '5': 4,
      '10': 'androidNetworkGeneration'
    },
    {
      '1': 'network_generation',
      '3': 10,
      '4': 1,
      '5': 4,
      '10': 'networkGeneration'
    },
    {'1': 'dns_epoch', '3': 11, '4': 1, '5': 4, '10': 'dnsEpoch'},
    {'1': 'route_epoch', '3': 12, '4': 1, '5': 4, '10': 'routeEpoch'},
    {'1': 'native_epoch', '3': 13, '4': 1, '5': 4, '10': 'nativeEpoch'},
    {'1': 'rule_revision', '3': 14, '4': 1, '5': 9, '10': 'ruleRevision'},
    {'1': 'proxy_revision', '3': 15, '4': 1, '5': 9, '10': 'proxyRevision'},
    {
      '1': 'udp_enabled',
      '3': 16,
      '4': 1,
      '5': 8,
      '9': 3,
      '10': 'udpEnabled',
      '17': true
    },
    {
      '1': 'udp_sniff_blocked',
      '3': 17,
      '4': 1,
      '5': 8,
      '9': 4,
      '10': 'udpSniffBlocked',
      '17': true
    },
  ],
  '8': [
    {'1': '_installed'},
    {'1': '_current'},
    {'1': '_tcp_only'},
    {'1': '_udp_enabled'},
    {'1': '_udp_sniff_blocked'},
  ],
};

/// Descriptor for `ScopedEnhancementExecutionStatus`. Decode as a `google.protobuf.DescriptorProto`.
final $typed_data.Uint8List scopedEnhancementExecutionStatusDescriptor = $convert.base64Decode(
    'CiBTY29wZWRFbmhhbmNlbWVudEV4ZWN1dGlvblN0YXR1cxIhCglpbnN0YWxsZWQYASABKAhIAF'
    'IJaW5zdGFsbGVkiAEBEh0KB2N1cnJlbnQYAiABKAhIAVIHY3VycmVudIgBARIfCgtzY29wZV9j'
    'b3VudBgDIAEoDVIKc2NvcGVDb3VudBIfCgtvd25lcl9lcG9jaBgEIAEoCVIKb3duZXJFcG9jaB'
    'I0ChZsb2FkZWRfYXJ0aWZhY3Rfc2hhMjU2GAUgASgJUhRsb2FkZWRBcnRpZmFjdFNoYTI1NhIt'
    'ChN2YWxpZF91bnRpbF91bml4X21zGAYgASgDUhB2YWxpZFVudGlsVW5peE1zEh4KCHRjcF9vbm'
    'x5GAcgASgISAJSB3RjcE9ubHmIAQESLAoSbmV0d29ya19jb250ZXh0X2lkGAggASgJUhBuZXR3'
    'b3JrQ29udGV4dElkEjwKGmFuZHJvaWRfbmV0d29ya19nZW5lcmF0aW9uGAkgASgEUhhhbmRyb2'
    'lkTmV0d29ya0dlbmVyYXRpb24SLQoSbmV0d29ya19nZW5lcmF0aW9uGAogASgEUhFuZXR3b3Jr'
    'R2VuZXJhdGlvbhIbCglkbnNfZXBvY2gYCyABKARSCGRuc0Vwb2NoEh8KC3JvdXRlX2Vwb2NoGA'
    'wgASgEUgpyb3V0ZUVwb2NoEiEKDG5hdGl2ZV9lcG9jaBgNIAEoBFILbmF0aXZlRXBvY2gSIwoN'
    'cnVsZV9yZXZpc2lvbhgOIAEoCVIMcnVsZVJldmlzaW9uEiUKDnByb3h5X3JldmlzaW9uGA8gAS'
    'gJUg1wcm94eVJldmlzaW9uEiQKC3VkcF9lbmFibGVkGBAgASgISANSCnVkcEVuYWJsZWSIAQES'
    'LwoRdWRwX3NuaWZmX2Jsb2NrZWQYESABKAhIBFIPdWRwU25pZmZCbG9ja2VkiAEBQgwKCl9pbn'
    'N0YWxsZWRCCgoIX2N1cnJlbnRCCwoJX3RjcF9vbmx5Qg4KDF91ZHBfZW5hYmxlZEIUChJfdWRw'
    'X3NuaWZmX2Jsb2NrZWQ=');

@$core.Deprecated('Use tunnelSessionRefDescriptor instead')
const TunnelSessionRef$json = {
  '1': 'TunnelSessionRef',
  '2': [
    {'1': 'opaque_id', '3': 1, '4': 1, '5': 9, '10': 'opaqueId'},
    {'1': 'generation', '3': 2, '4': 1, '5': 4, '10': 'generation'},
  ],
};

/// Descriptor for `TunnelSessionRef`. Decode as a `google.protobuf.DescriptorProto`.
final $typed_data.Uint8List tunnelSessionRefDescriptor = $convert.base64Decode(
    'ChBUdW5uZWxTZXNzaW9uUmVmEhsKCW9wYXF1ZV9pZBgBIAEoCVIIb3BhcXVlSWQSHgoKZ2VuZX'
    'JhdGlvbhgCIAEoBFIKZ2VuZXJhdGlvbg==');

@$core.Deprecated('Use tunnelSessionCursorDescriptor instead')
const TunnelSessionCursor$json = {
  '1': 'TunnelSessionCursor',
  '2': [
    {
      '1': 'ref',
      '3': 1,
      '4': 1,
      '5': 11,
      '6': '.netpilot.v1.TunnelSessionRef',
      '10': 'ref'
    },
    {'1': 'revision', '3': 2, '4': 1, '5': 4, '10': 'revision'},
    {'1': 'updated_unix_ms', '3': 3, '4': 1, '5': 3, '10': 'updatedUnixMs'},
  ],
};

/// Descriptor for `TunnelSessionCursor`. Decode as a `google.protobuf.DescriptorProto`.
final $typed_data.Uint8List tunnelSessionCursorDescriptor = $convert.base64Decode(
    'ChNUdW5uZWxTZXNzaW9uQ3Vyc29yEi8KA3JlZhgBIAEoCzIdLm5ldHBpbG90LnYxLlR1bm5lbF'
    'Nlc3Npb25SZWZSA3JlZhIaCghyZXZpc2lvbhgCIAEoBFIIcmV2aXNpb24SJgoPdXBkYXRlZF91'
    'bml4X21zGAMgASgDUg11cGRhdGVkVW5peE1z');

@$core.Deprecated('Use tunnelSessionExpectationDescriptor instead')
const TunnelSessionExpectation$json = {
  '1': 'TunnelSessionExpectation',
  '2': [
    {'1': 'absent', '3': 1, '4': 1, '5': 8, '9': 0, '10': 'absent'},
    {
      '1': 'session',
      '3': 2,
      '4': 1,
      '5': 11,
      '6': '.netpilot.v1.TunnelSessionCursor',
      '9': 0,
      '10': 'session'
    },
    {
      '1': 'corrupt',
      '3': 3,
      '4': 1,
      '5': 11,
      '6': '.netpilot.v1.CorruptTunnelSnapshot',
      '9': 0,
      '10': 'corrupt'
    },
  ],
  '8': [
    {'1': 'current'},
  ],
};

/// Descriptor for `TunnelSessionExpectation`. Decode as a `google.protobuf.DescriptorProto`.
final $typed_data.Uint8List tunnelSessionExpectationDescriptor = $convert.base64Decode(
    'ChhUdW5uZWxTZXNzaW9uRXhwZWN0YXRpb24SGAoGYWJzZW50GAEgASgISABSBmFic2VudBI8Cg'
    'dzZXNzaW9uGAIgASgLMiAubmV0cGlsb3QudjEuVHVubmVsU2Vzc2lvbkN1cnNvckgAUgdzZXNz'
    'aW9uEj4KB2NvcnJ1cHQYAyABKAsyIi5uZXRwaWxvdC52MS5Db3JydXB0VHVubmVsU25hcHNob3'
    'RIAFIHY29ycnVwdEIJCgdjdXJyZW50');

@$core.Deprecated('Use tunnelArtifactIdentityDescriptor instead')
const TunnelArtifactIdentity$json = {
  '1': 'TunnelArtifactIdentity',
  '2': [
    {'1': 'config_sha256', '3': 1, '4': 1, '5': 9, '10': 'configSha256'},
    {
      '1': 'source_state_version',
      '3': 2,
      '4': 1,
      '5': 11,
      '6': '.netpilot.v1.StateVersion',
      '10': 'sourceStateVersion'
    },
    {
      '1': 'smart_routing',
      '3': 3,
      '4': 1,
      '5': 8,
      '9': 0,
      '10': 'smartRouting',
      '17': true
    },
    {
      '1': 'routing_policy_sha256',
      '3': 4,
      '4': 1,
      '5': 9,
      '10': 'routingPolicySha256'
    },
  ],
  '8': [
    {'1': '_smart_routing'},
  ],
};

/// Descriptor for `TunnelArtifactIdentity`. Decode as a `google.protobuf.DescriptorProto`.
final $typed_data.Uint8List tunnelArtifactIdentityDescriptor = $convert.base64Decode(
    'ChZUdW5uZWxBcnRpZmFjdElkZW50aXR5EiMKDWNvbmZpZ19zaGEyNTYYASABKAlSDGNvbmZpZ1'
    'NoYTI1NhJLChRzb3VyY2Vfc3RhdGVfdmVyc2lvbhgCIAEoCzIZLm5ldHBpbG90LnYxLlN0YXRl'
    'VmVyc2lvblISc291cmNlU3RhdGVWZXJzaW9uEigKDXNtYXJ0X3JvdXRpbmcYAyABKAhIAFIMc2'
    '1hcnRSb3V0aW5niAEBEjIKFXJvdXRpbmdfcG9saWN5X3NoYTI1NhgEIAEoCVITcm91dGluZ1Bv'
    'bGljeVNoYTI1NkIQCg5fc21hcnRfcm91dGluZw==');

@$core.Deprecated('Use runtimeEvidenceProducerRefDescriptor instead')
const RuntimeEvidenceProducerRef$json = {
  '1': 'RuntimeEvidenceProducerRef',
  '2': [
    {'1': 'opaque_id', '3': 1, '4': 1, '5': 9, '10': 'opaqueId'},
    {'1': 'generation', '3': 2, '4': 1, '5': 4, '10': 'generation'},
    {
      '1': 'kind',
      '3': 3,
      '4': 1,
      '5': 14,
      '6': '.netpilot.v1.RuntimeEvidenceProducerKind',
      '10': 'kind'
    },
  ],
};

/// Descriptor for `RuntimeEvidenceProducerRef`. Decode as a `google.protobuf.DescriptorProto`.
final $typed_data.Uint8List runtimeEvidenceProducerRefDescriptor =
    $convert.base64Decode(
        'ChpSdW50aW1lRXZpZGVuY2VQcm9kdWNlclJlZhIbCglvcGFxdWVfaWQYASABKAlSCG9wYXF1ZU'
        'lkEh4KCmdlbmVyYXRpb24YAiABKARSCmdlbmVyYXRpb24SPAoEa2luZBgDIAEoDjIoLm5ldHBp'
        'bG90LnYxLlJ1bnRpbWVFdmlkZW5jZVByb2R1Y2VyS2luZFIEa2luZA==');

@$core.Deprecated('Use runtimeEvidenceProvenanceDescriptor instead')
const RuntimeEvidenceProvenance$json = {
  '1': 'RuntimeEvidenceProvenance',
  '2': [
    {'1': 'profile_id', '3': 1, '4': 1, '5': 9, '10': 'profileId'},
    {
      '1': 'tunnel_session',
      '3': 2,
      '4': 1,
      '5': 11,
      '6': '.netpilot.v1.TunnelSessionCursor',
      '10': 'tunnelSession'
    },
    {
      '1': 'tunnel_artifact',
      '3': 3,
      '4': 1,
      '5': 11,
      '6': '.netpilot.v1.TunnelArtifactIdentity',
      '10': 'tunnelArtifact'
    },
    {
      '1': 'producer',
      '3': 4,
      '4': 1,
      '5': 11,
      '6': '.netpilot.v1.RuntimeEvidenceProducerRef',
      '10': 'producer'
    },
  ],
};

/// Descriptor for `RuntimeEvidenceProvenance`. Decode as a `google.protobuf.DescriptorProto`.
final $typed_data.Uint8List runtimeEvidenceProvenanceDescriptor = $convert.base64Decode(
    'ChlSdW50aW1lRXZpZGVuY2VQcm92ZW5hbmNlEh0KCnByb2ZpbGVfaWQYASABKAlSCXByb2ZpbG'
    'VJZBJHCg50dW5uZWxfc2Vzc2lvbhgCIAEoCzIgLm5ldHBpbG90LnYxLlR1bm5lbFNlc3Npb25D'
    'dXJzb3JSDXR1bm5lbFNlc3Npb24STAoPdHVubmVsX2FydGlmYWN0GAMgASgLMiMubmV0cGlsb3'
    'QudjEuVHVubmVsQXJ0aWZhY3RJZGVudGl0eVIOdHVubmVsQXJ0aWZhY3QSQwoIcHJvZHVjZXIY'
    'BCABKAsyJy5uZXRwaWxvdC52MS5SdW50aW1lRXZpZGVuY2VQcm9kdWNlclJlZlIIcHJvZHVjZX'
    'I=');

@$core.Deprecated('Use runtimeEvidenceOwnerDescriptor instead')
const RuntimeEvidenceOwner$json = {
  '1': 'RuntimeEvidenceOwner',
  '2': [
    {'1': 'profile_id', '3': 1, '4': 1, '5': 9, '10': 'profileId'},
    {
      '1': 'tunnel_session',
      '3': 2,
      '4': 1,
      '5': 11,
      '6': '.netpilot.v1.TunnelSessionCursor',
      '10': 'tunnelSession'
    },
    {
      '1': 'tunnel_artifact',
      '3': 3,
      '4': 1,
      '5': 11,
      '6': '.netpilot.v1.TunnelArtifactIdentity',
      '10': 'tunnelArtifact'
    },
  ],
};

/// Descriptor for `RuntimeEvidenceOwner`. Decode as a `google.protobuf.DescriptorProto`.
final $typed_data.Uint8List runtimeEvidenceOwnerDescriptor = $convert.base64Decode(
    'ChRSdW50aW1lRXZpZGVuY2VPd25lchIdCgpwcm9maWxlX2lkGAEgASgJUglwcm9maWxlSWQSRw'
    'oOdHVubmVsX3Nlc3Npb24YAiABKAsyIC5uZXRwaWxvdC52MS5UdW5uZWxTZXNzaW9uQ3Vyc29y'
    'Ug10dW5uZWxTZXNzaW9uEkwKD3R1bm5lbF9hcnRpZmFjdBgDIAEoCzIjLm5ldHBpbG90LnYxLl'
    'R1bm5lbEFydGlmYWN0SWRlbnRpdHlSDnR1bm5lbEFydGlmYWN0');

@$core.Deprecated('Use corruptTunnelSnapshotDescriptor instead')
const CorruptTunnelSnapshot$json = {
  '1': 'CorruptTunnelSnapshot',
  '2': [
    {'1': 'sha256', '3': 1, '4': 1, '5': 9, '10': 'sha256'},
    {'1': 'size_bytes', '3': 2, '4': 1, '5': 4, '10': 'sizeBytes'},
  ],
};

/// Descriptor for `CorruptTunnelSnapshot`. Decode as a `google.protobuf.DescriptorProto`.
final $typed_data.Uint8List corruptTunnelSnapshotDescriptor = $convert.base64Decode(
    'ChVDb3JydXB0VHVubmVsU25hcHNob3QSFgoGc2hhMjU2GAEgASgJUgZzaGEyNTYSHQoKc2l6ZV'
    '9ieXRlcxgCIAEoBFIJc2l6ZUJ5dGVz');

@$core.Deprecated('Use hostStateVersionDescriptor instead')
const HostStateVersion$json = {
  '1': 'HostStateVersion',
  '2': [
    {'1': 'lineage', '3': 1, '4': 1, '5': 9, '10': 'lineage'},
    {'1': 'generation', '3': 2, '4': 1, '5': 4, '10': 'generation'},
  ],
};

/// Descriptor for `HostStateVersion`. Decode as a `google.protobuf.DescriptorProto`.
final $typed_data.Uint8List hostStateVersionDescriptor = $convert.base64Decode(
    'ChBIb3N0U3RhdGVWZXJzaW9uEhgKB2xpbmVhZ2UYASABKAlSB2xpbmVhZ2USHgoKZ2VuZXJhdG'
    'lvbhgCIAEoBFIKZ2VuZXJhdGlvbg==');

@$core.Deprecated('Use tunnelArtifactApplySnapshotDescriptor instead')
const TunnelArtifactApplySnapshot$json = {
  '1': 'TunnelArtifactApplySnapshot',
  '2': [
    {
      '1': 'state',
      '3': 1,
      '4': 1,
      '5': 14,
      '6': '.netpilot.v1.TunnelArtifactApplyState',
      '10': 'state'
    },
    {
      '1': 'target_core_state_version',
      '3': 2,
      '4': 1,
      '5': 11,
      '6': '.netpilot.v1.StateVersion',
      '10': 'targetCoreStateVersion'
    },
    {
      '1': 'applied_core_state_version',
      '3': 3,
      '4': 1,
      '5': 11,
      '6': '.netpilot.v1.StateVersion',
      '10': 'appliedCoreStateVersion'
    },
    {
      '1': 'desired_artifact',
      '3': 4,
      '4': 1,
      '5': 11,
      '6': '.netpilot.v1.TunnelArtifactIdentity',
      '10': 'desiredArtifact'
    },
    {
      '1': 'applied_artifact',
      '3': 5,
      '4': 1,
      '5': 11,
      '6': '.netpilot.v1.TunnelArtifactIdentity',
      '10': 'appliedArtifact'
    },
    {
      '1': 'failure',
      '3': 6,
      '4': 1,
      '5': 11,
      '6': '.netpilot.v1.StructuredError',
      '10': 'failure'
    },
    {
      '1': 'recovery_required',
      '3': 7,
      '4': 1,
      '5': 8,
      '9': 0,
      '10': 'recoveryRequired',
      '17': true
    },
  ],
  '8': [
    {'1': '_recovery_required'},
  ],
};

/// Descriptor for `TunnelArtifactApplySnapshot`. Decode as a `google.protobuf.DescriptorProto`.
final $typed_data.Uint8List tunnelArtifactApplySnapshotDescriptor = $convert.base64Decode(
    'ChtUdW5uZWxBcnRpZmFjdEFwcGx5U25hcHNob3QSOwoFc3RhdGUYASABKA4yJS5uZXRwaWxvdC'
    '52MS5UdW5uZWxBcnRpZmFjdEFwcGx5U3RhdGVSBXN0YXRlElQKGXRhcmdldF9jb3JlX3N0YXRl'
    'X3ZlcnNpb24YAiABKAsyGS5uZXRwaWxvdC52MS5TdGF0ZVZlcnNpb25SFnRhcmdldENvcmVTdG'
    'F0ZVZlcnNpb24SVgoaYXBwbGllZF9jb3JlX3N0YXRlX3ZlcnNpb24YAyABKAsyGS5uZXRwaWxv'
    'dC52MS5TdGF0ZVZlcnNpb25SF2FwcGxpZWRDb3JlU3RhdGVWZXJzaW9uEk4KEGRlc2lyZWRfYX'
    'J0aWZhY3QYBCABKAsyIy5uZXRwaWxvdC52MS5UdW5uZWxBcnRpZmFjdElkZW50aXR5Ug9kZXNp'
    'cmVkQXJ0aWZhY3QSTgoQYXBwbGllZF9hcnRpZmFjdBgFIAEoCzIjLm5ldHBpbG90LnYxLlR1bm'
    '5lbEFydGlmYWN0SWRlbnRpdHlSD2FwcGxpZWRBcnRpZmFjdBI2CgdmYWlsdXJlGAYgASgLMhwu'
    'bmV0cGlsb3QudjEuU3RydWN0dXJlZEVycm9yUgdmYWlsdXJlEjAKEXJlY292ZXJ5X3JlcXVpcm'
    'VkGAcgASgISABSEHJlY292ZXJ5UmVxdWlyZWSIAQFCFAoSX3JlY292ZXJ5X3JlcXVpcmVk');

@$core.Deprecated('Use tunnelLifecycleSnapshotDescriptor instead')
const TunnelLifecycleSnapshot$json = {
  '1': 'TunnelLifecycleSnapshot',
  '2': [
    {
      '1': 'state',
      '3': 1,
      '4': 1,
      '5': 14,
      '6': '.netpilot.v1.TunnelLifecycleState',
      '10': 'state'
    },
    {
      '1': 'session',
      '3': 2,
      '4': 1,
      '5': 11,
      '6': '.netpilot.v1.TunnelSessionExpectation',
      '10': 'session'
    },
    {
      '1': 'host_state_version',
      '3': 3,
      '4': 1,
      '5': 11,
      '6': '.netpilot.v1.HostStateVersion',
      '10': 'hostStateVersion'
    },
    {
      '1': 'profile_id',
      '3': 4,
      '4': 1,
      '5': 9,
      '9': 0,
      '10': 'profileId',
      '17': true
    },
    {
      '1': 'artifact_apply',
      '3': 5,
      '4': 1,
      '5': 11,
      '6': '.netpilot.v1.TunnelArtifactApplySnapshot',
      '10': 'artifactApply'
    },
    {
      '1': 'failure',
      '3': 6,
      '4': 1,
      '5': 11,
      '6': '.netpilot.v1.StructuredError',
      '10': 'failure'
    },
  ],
  '8': [
    {'1': '_profile_id'},
  ],
};

/// Descriptor for `TunnelLifecycleSnapshot`. Decode as a `google.protobuf.DescriptorProto`.
final $typed_data.Uint8List tunnelLifecycleSnapshotDescriptor = $convert.base64Decode(
    'ChdUdW5uZWxMaWZlY3ljbGVTbmFwc2hvdBI3CgVzdGF0ZRgBIAEoDjIhLm5ldHBpbG90LnYxLl'
    'R1bm5lbExpZmVjeWNsZVN0YXRlUgVzdGF0ZRI/CgdzZXNzaW9uGAIgASgLMiUubmV0cGlsb3Qu'
    'djEuVHVubmVsU2Vzc2lvbkV4cGVjdGF0aW9uUgdzZXNzaW9uEksKEmhvc3Rfc3RhdGVfdmVyc2'
    'lvbhgDIAEoCzIdLm5ldHBpbG90LnYxLkhvc3RTdGF0ZVZlcnNpb25SEGhvc3RTdGF0ZVZlcnNp'
    'b24SIgoKcHJvZmlsZV9pZBgEIAEoCUgAUglwcm9maWxlSWSIAQESTwoOYXJ0aWZhY3RfYXBwbH'
    'kYBSABKAsyKC5uZXRwaWxvdC52MS5UdW5uZWxBcnRpZmFjdEFwcGx5U25hcHNob3RSDWFydGlm'
    'YWN0QXBwbHkSNgoHZmFpbHVyZRgGIAEoCzIcLm5ldHBpbG90LnYxLlN0cnVjdHVyZWRFcnJvcl'
    'IHZmFpbHVyZUINCgtfcHJvZmlsZV9pZA==');

@$core.Deprecated('Use tunnelControlEndpointDescriptor instead')
const TunnelControlEndpoint$json = {
  '1': 'TunnelControlEndpoint',
  '2': [
    {'1': 'host', '3': 1, '4': 1, '5': 9, '9': 0, '10': 'host', '17': true},
    {'1': 'port', '3': 2, '4': 1, '5': 13, '9': 1, '10': 'port', '17': true},
  ],
  '8': [
    {'1': '_host'},
    {'1': '_port'},
  ],
};

/// Descriptor for `TunnelControlEndpoint`. Decode as a `google.protobuf.DescriptorProto`.
final $typed_data.Uint8List tunnelControlEndpointDescriptor = $convert.base64Decode(
    'ChVUdW5uZWxDb250cm9sRW5kcG9pbnQSFwoEaG9zdBgBIAEoCUgAUgRob3N0iAEBEhcKBHBvcn'
    'QYAiABKA1IAVIEcG9ydIgBAUIHCgVfaG9zdEIHCgVfcG9ydA==');

@$core.Deprecated('Use tunnelTransitionSnapshotDescriptor instead')
const TunnelTransitionSnapshot$json = {
  '1': 'TunnelTransitionSnapshot',
  '2': [
    {
      '1': 'phase',
      '3': 1,
      '4': 1,
      '5': 14,
      '6': '.netpilot.v1.TunnelTransitionPhase',
      '10': 'phase'
    },
    {
      '1': 'started_unix_ms',
      '3': 2,
      '4': 1,
      '5': 3,
      '9': 0,
      '10': 'startedUnixMs',
      '17': true
    },
    {
      '1': 'elapsed_ms',
      '3': 3,
      '4': 1,
      '5': 4,
      '9': 1,
      '10': 'elapsedMs',
      '17': true
    },
    {
      '1': 'timeout_ms',
      '3': 4,
      '4': 1,
      '5': 4,
      '9': 2,
      '10': 'timeoutMs',
      '17': true
    },
  ],
  '8': [
    {'1': '_started_unix_ms'},
    {'1': '_elapsed_ms'},
    {'1': '_timeout_ms'},
  ],
};

/// Descriptor for `TunnelTransitionSnapshot`. Decode as a `google.protobuf.DescriptorProto`.
final $typed_data.Uint8List tunnelTransitionSnapshotDescriptor = $convert.base64Decode(
    'ChhUdW5uZWxUcmFuc2l0aW9uU25hcHNob3QSOAoFcGhhc2UYASABKA4yIi5uZXRwaWxvdC52MS'
    '5UdW5uZWxUcmFuc2l0aW9uUGhhc2VSBXBoYXNlEisKD3N0YXJ0ZWRfdW5peF9tcxgCIAEoA0gA'
    'Ug1zdGFydGVkVW5peE1ziAEBEiIKCmVsYXBzZWRfbXMYAyABKARIAVIJZWxhcHNlZE1ziAEBEi'
    'IKCnRpbWVvdXRfbXMYBCABKARIAlIJdGltZW91dE1ziAEBQhIKEF9zdGFydGVkX3VuaXhfbXNC'
    'DQoLX2VsYXBzZWRfbXNCDQoLX3RpbWVvdXRfbXM=');

@$core.Deprecated('Use tunnelRuntimeEventDescriptor instead')
const TunnelRuntimeEvent$json = {
  '1': 'TunnelRuntimeEvent',
  '2': [
    {
      '1': 'kind',
      '3': 1,
      '4': 1,
      '5': 14,
      '6': '.netpilot.v1.TunnelRuntimeEventKind',
      '10': 'kind'
    },
    {'1': 'observed_unix_ms', '3': 2, '4': 1, '5': 3, '10': 'observedUnixMs'},
    {
      '1': 'lifecycle_state',
      '3': 3,
      '4': 1,
      '5': 14,
      '6': '.netpilot.v1.TunnelLifecycleState',
      '9': 0,
      '10': 'lifecycleState',
      '17': true
    },
    {'1': 'detail', '3': 4, '4': 1, '5': 9, '10': 'detail'},
  ],
  '8': [
    {'1': '_lifecycle_state'},
  ],
};

/// Descriptor for `TunnelRuntimeEvent`. Decode as a `google.protobuf.DescriptorProto`.
final $typed_data.Uint8List tunnelRuntimeEventDescriptor = $convert.base64Decode(
    'ChJUdW5uZWxSdW50aW1lRXZlbnQSNwoEa2luZBgBIAEoDjIjLm5ldHBpbG90LnYxLlR1bm5lbF'
    'J1bnRpbWVFdmVudEtpbmRSBGtpbmQSKAoQb2JzZXJ2ZWRfdW5peF9tcxgCIAEoA1IOb2JzZXJ2'
    'ZWRVbml4TXMSTwoPbGlmZWN5Y2xlX3N0YXRlGAMgASgOMiEubmV0cGlsb3QudjEuVHVubmVsTG'
    'lmZWN5Y2xlU3RhdGVIAFIObGlmZWN5Y2xlU3RhdGWIAQESFgoGZGV0YWlsGAQgASgJUgZkZXRh'
    'aWxCEgoQX2xpZmVjeWNsZV9zdGF0ZQ==');

@$core.Deprecated('Use tunnelRuntimeSnapshotDescriptor instead')
const TunnelRuntimeSnapshot$json = {
  '1': 'TunnelRuntimeSnapshot',
  '2': [
    {
      '1': 'host_runtime_active',
      '3': 1,
      '4': 1,
      '5': 8,
      '9': 0,
      '10': 'hostRuntimeActive',
      '17': true
    },
    {
      '1': 'ingress_active',
      '3': 2,
      '4': 1,
      '5': 8,
      '9': 1,
      '10': 'ingressActive',
      '17': true
    },
    {
      '1': 'control_endpoint_active',
      '3': 3,
      '4': 1,
      '5': 8,
      '9': 2,
      '10': 'controlEndpointActive',
      '17': true
    },
    {
      '1': 'native_owner_confirmed',
      '3': 4,
      '4': 1,
      '5': 8,
      '9': 3,
      '10': 'nativeOwnerConfirmed',
      '17': true
    },
    {
      '1': 'control_endpoint',
      '3': 5,
      '4': 1,
      '5': 11,
      '6': '.netpilot.v1.TunnelControlEndpoint',
      '10': 'controlEndpoint'
    },
    {
      '1': 'monitor',
      '3': 6,
      '4': 1,
      '5': 11,
      '6': '.netpilot.v1.RuntimeMonitorStatus',
      '10': 'monitor'
    },
    {
      '1': 'events',
      '3': 7,
      '4': 3,
      '5': 11,
      '6': '.netpilot.v1.TunnelRuntimeEvent',
      '10': 'events'
    },
    {
      '1': 'observed_unix_ms',
      '3': 8,
      '4': 1,
      '5': 3,
      '9': 4,
      '10': 'observedUnixMs',
      '17': true
    },
    {
      '1': 'active_since_unix_ms',
      '3': 9,
      '4': 1,
      '5': 3,
      '9': 5,
      '10': 'activeSinceUnixMs',
      '17': true
    },
    {
      '1': 'active_elapsed_ms',
      '3': 10,
      '4': 1,
      '5': 4,
      '9': 6,
      '10': 'activeElapsedMs',
      '17': true
    },
    {
      '1': 'transition',
      '3': 11,
      '4': 1,
      '5': 11,
      '6': '.netpilot.v1.TunnelTransitionSnapshot',
      '10': 'transition'
    },
  ],
  '8': [
    {'1': '_host_runtime_active'},
    {'1': '_ingress_active'},
    {'1': '_control_endpoint_active'},
    {'1': '_native_owner_confirmed'},
    {'1': '_observed_unix_ms'},
    {'1': '_active_since_unix_ms'},
    {'1': '_active_elapsed_ms'},
  ],
};

/// Descriptor for `TunnelRuntimeSnapshot`. Decode as a `google.protobuf.DescriptorProto`.
final $typed_data.Uint8List tunnelRuntimeSnapshotDescriptor = $convert.base64Decode(
    'ChVUdW5uZWxSdW50aW1lU25hcHNob3QSMwoTaG9zdF9ydW50aW1lX2FjdGl2ZRgBIAEoCEgAUh'
    'Fob3N0UnVudGltZUFjdGl2ZYgBARIqCg5pbmdyZXNzX2FjdGl2ZRgCIAEoCEgBUg1pbmdyZXNz'
    'QWN0aXZliAEBEjsKF2NvbnRyb2xfZW5kcG9pbnRfYWN0aXZlGAMgASgISAJSFWNvbnRyb2xFbm'
    'Rwb2ludEFjdGl2ZYgBARI5ChZuYXRpdmVfb3duZXJfY29uZmlybWVkGAQgASgISANSFG5hdGl2'
    'ZU93bmVyQ29uZmlybWVkiAEBEk0KEGNvbnRyb2xfZW5kcG9pbnQYBSABKAsyIi5uZXRwaWxvdC'
    '52MS5UdW5uZWxDb250cm9sRW5kcG9pbnRSD2NvbnRyb2xFbmRwb2ludBI7Cgdtb25pdG9yGAYg'
    'ASgLMiEubmV0cGlsb3QudjEuUnVudGltZU1vbml0b3JTdGF0dXNSB21vbml0b3ISNwoGZXZlbn'
    'RzGAcgAygLMh8ubmV0cGlsb3QudjEuVHVubmVsUnVudGltZUV2ZW50UgZldmVudHMSLQoQb2Jz'
    'ZXJ2ZWRfdW5peF9tcxgIIAEoA0gEUg5vYnNlcnZlZFVuaXhNc4gBARI0ChRhY3RpdmVfc2luY2'
    'VfdW5peF9tcxgJIAEoA0gFUhFhY3RpdmVTaW5jZVVuaXhNc4gBARIvChFhY3RpdmVfZWxhcHNl'
    'ZF9tcxgKIAEoBEgGUg9hY3RpdmVFbGFwc2VkTXOIAQESRQoKdHJhbnNpdGlvbhgLIAEoCzIlLm'
    '5ldHBpbG90LnYxLlR1bm5lbFRyYW5zaXRpb25TbmFwc2hvdFIKdHJhbnNpdGlvbkIWChRfaG9z'
    'dF9ydW50aW1lX2FjdGl2ZUIRCg9faW5ncmVzc19hY3RpdmVCGgoYX2NvbnRyb2xfZW5kcG9pbn'
    'RfYWN0aXZlQhkKF19uYXRpdmVfb3duZXJfY29uZmlybWVkQhMKEV9vYnNlcnZlZF91bml4X21z'
    'QhcKFV9hY3RpdmVfc2luY2VfdW5peF9tc0IUChJfYWN0aXZlX2VsYXBzZWRfbXM=');

@$core.Deprecated('Use tunnelStatusRequestDescriptor instead')
const TunnelStatusRequest$json = {
  '1': 'TunnelStatusRequest',
};

/// Descriptor for `TunnelStatusRequest`. Decode as a `google.protobuf.DescriptorProto`.
final $typed_data.Uint8List tunnelStatusRequestDescriptor =
    $convert.base64Decode('ChNUdW5uZWxTdGF0dXNSZXF1ZXN0');

@$core.Deprecated('Use tunnelStatusResponseDescriptor instead')
const TunnelStatusResponse$json = {
  '1': 'TunnelStatusResponse',
  '2': [
    {
      '1': 'lifecycle',
      '3': 1,
      '4': 1,
      '5': 11,
      '6': '.netpilot.v1.TunnelLifecycleSnapshot',
      '10': 'lifecycle'
    },
    {
      '1': 'runtime',
      '3': 2,
      '4': 1,
      '5': 11,
      '6': '.netpilot.v1.TunnelRuntimeSnapshot',
      '10': 'runtime'
    },
  ],
};

/// Descriptor for `TunnelStatusResponse`. Decode as a `google.protobuf.DescriptorProto`.
final $typed_data.Uint8List tunnelStatusResponseDescriptor = $convert.base64Decode(
    'ChRUdW5uZWxTdGF0dXNSZXNwb25zZRJCCglsaWZlY3ljbGUYASABKAsyJC5uZXRwaWxvdC52MS'
    '5UdW5uZWxMaWZlY3ljbGVTbmFwc2hvdFIJbGlmZWN5Y2xlEjwKB3J1bnRpbWUYAiABKAsyIi5u'
    'ZXRwaWxvdC52MS5UdW5uZWxSdW50aW1lU25hcHNob3RSB3J1bnRpbWU=');

@$core.Deprecated('Use hostApplicationDiagnosticsDescriptor instead')
const HostApplicationDiagnostics$json = {
  '1': 'HostApplicationDiagnostics',
  '2': [
    {
      '1': 'application_id',
      '3': 1,
      '4': 1,
      '5': 9,
      '9': 0,
      '10': 'applicationId',
      '17': true
    },
    {
      '1': 'version_name',
      '3': 2,
      '4': 1,
      '5': 9,
      '9': 1,
      '10': 'versionName',
      '17': true
    },
    {
      '1': 'version_code',
      '3': 3,
      '4': 1,
      '5': 4,
      '9': 2,
      '10': 'versionCode',
      '17': true
    },
  ],
  '8': [
    {'1': '_application_id'},
    {'1': '_version_name'},
    {'1': '_version_code'},
  ],
};

/// Descriptor for `HostApplicationDiagnostics`. Decode as a `google.protobuf.DescriptorProto`.
final $typed_data.Uint8List hostApplicationDiagnosticsDescriptor = $convert.base64Decode(
    'ChpIb3N0QXBwbGljYXRpb25EaWFnbm9zdGljcxIqCg5hcHBsaWNhdGlvbl9pZBgBIAEoCUgAUg'
    '1hcHBsaWNhdGlvbklkiAEBEiYKDHZlcnNpb25fbmFtZRgCIAEoCUgBUgt2ZXJzaW9uTmFtZYgB'
    'ARImCgx2ZXJzaW9uX2NvZGUYAyABKARIAlILdmVyc2lvbkNvZGWIAQFCEQoPX2FwcGxpY2F0aW'
    '9uX2lkQg8KDV92ZXJzaW9uX25hbWVCDwoNX3ZlcnNpb25fY29kZQ==');

@$core.Deprecated('Use uiSessionDiagnosticsDescriptor instead')
const UiSessionDiagnostics$json = {
  '1': 'UiSessionDiagnostics',
  '2': [
    {
      '1': 'session_id',
      '3': 1,
      '4': 1,
      '5': 9,
      '9': 0,
      '10': 'sessionId',
      '17': true
    },
    {
      '1': 'sequence',
      '3': 2,
      '4': 1,
      '5': 4,
      '9': 1,
      '10': 'sequence',
      '17': true
    },
    {
      '1': 'started_unix_ms',
      '3': 3,
      '4': 1,
      '5': 3,
      '9': 2,
      '10': 'startedUnixMs',
      '17': true
    },
    {
      '1': 'last_heartbeat_unix_ms',
      '3': 4,
      '4': 1,
      '5': 3,
      '9': 3,
      '10': 'lastHeartbeatUnixMs',
      '17': true
    },
    {
      '1': 'last_foreground_unix_ms',
      '3': 5,
      '4': 1,
      '5': 3,
      '9': 4,
      '10': 'lastForegroundUnixMs',
      '17': true
    },
    {
      '1': 'heartbeat_count',
      '3': 6,
      '4': 1,
      '5': 4,
      '9': 5,
      '10': 'heartbeatCount',
      '17': true
    },
    {
      '1': 'last_heartbeat_gap_ms',
      '3': 7,
      '4': 1,
      '5': 4,
      '9': 6,
      '10': 'lastHeartbeatGapMs',
      '17': true
    },
    {
      '1': 'max_heartbeat_gap_ms',
      '3': 8,
      '4': 1,
      '5': 4,
      '9': 7,
      '10': 'maxHeartbeatGapMs',
      '17': true
    },
    {
      '1': 'last_event_loop_lag_ms',
      '3': 9,
      '4': 1,
      '5': 4,
      '9': 8,
      '10': 'lastEventLoopLagMs',
      '17': true
    },
    {
      '1': 'max_event_loop_lag_ms',
      '3': 10,
      '4': 1,
      '5': 4,
      '9': 9,
      '10': 'maxEventLoopLagMs',
      '17': true
    },
    {
      '1': 'max_foreground_gap_ms',
      '3': 11,
      '4': 1,
      '5': 4,
      '9': 10,
      '10': 'maxForegroundGapMs',
      '17': true
    },
    {
      '1': 'tab_index',
      '3': 12,
      '4': 1,
      '5': 5,
      '9': 11,
      '10': 'tabIndex',
      '17': true
    },
    {'1': 'busy', '3': 13, '4': 1, '5': 8, '9': 12, '10': 'busy', '17': true},
    {
      '1': 'busy_phase',
      '3': 14,
      '4': 1,
      '5': 9,
      '9': 13,
      '10': 'busyPhase',
      '17': true
    },
    {
      '1': 'runtime_refresh_in_progress',
      '3': 15,
      '4': 1,
      '5': 8,
      '9': 14,
      '10': 'runtimeRefreshInProgress',
      '17': true
    },
    {
      '1': 'startup_self_test_in_progress',
      '3': 16,
      '4': 1,
      '5': 8,
      '9': 15,
      '10': 'startupSelfTestInProgress',
      '17': true
    },
    {
      '1': 'export_diagnostics_in_progress',
      '3': 17,
      '4': 1,
      '5': 8,
      '9': 16,
      '10': 'exportDiagnosticsInProgress',
      '17': true
    },
    {
      '1': 'lifecycle',
      '3': 18,
      '4': 1,
      '5': 14,
      '6': '.netpilot.v1.UiLifecycleState',
      '9': 17,
      '10': 'lifecycle',
      '17': true
    },
    {
      '1': 'tunnel_state',
      '3': 19,
      '4': 1,
      '5': 14,
      '6': '.netpilot.v1.TunnelLifecycleState',
      '9': 18,
      '10': 'tunnelState',
      '17': true
    },
    {
      '1': 'clean_shutdown',
      '3': 20,
      '4': 1,
      '5': 8,
      '9': 19,
      '10': 'cleanShutdown',
      '17': true
    },
    {
      '1': 'ended_unix_ms',
      '3': 21,
      '4': 1,
      '5': 3,
      '9': 20,
      '10': 'endedUnixMs',
      '17': true
    },
    {
      '1': 'end_reason',
      '3': 22,
      '4': 1,
      '5': 9,
      '9': 21,
      '10': 'endReason',
      '17': true
    },
    {
      '1': 'restart_gap_ms',
      '3': 23,
      '4': 1,
      '5': 4,
      '9': 22,
      '10': 'restartGapMs',
      '17': true
    },
    {
      '1': 'since_last_foreground_ms',
      '3': 24,
      '4': 1,
      '5': 4,
      '9': 23,
      '10': 'sinceLastForegroundMs',
      '17': true
    },
  ],
  '8': [
    {'1': '_session_id'},
    {'1': '_sequence'},
    {'1': '_started_unix_ms'},
    {'1': '_last_heartbeat_unix_ms'},
    {'1': '_last_foreground_unix_ms'},
    {'1': '_heartbeat_count'},
    {'1': '_last_heartbeat_gap_ms'},
    {'1': '_max_heartbeat_gap_ms'},
    {'1': '_last_event_loop_lag_ms'},
    {'1': '_max_event_loop_lag_ms'},
    {'1': '_max_foreground_gap_ms'},
    {'1': '_tab_index'},
    {'1': '_busy'},
    {'1': '_busy_phase'},
    {'1': '_runtime_refresh_in_progress'},
    {'1': '_startup_self_test_in_progress'},
    {'1': '_export_diagnostics_in_progress'},
    {'1': '_lifecycle'},
    {'1': '_tunnel_state'},
    {'1': '_clean_shutdown'},
    {'1': '_ended_unix_ms'},
    {'1': '_end_reason'},
    {'1': '_restart_gap_ms'},
    {'1': '_since_last_foreground_ms'},
  ],
};

/// Descriptor for `UiSessionDiagnostics`. Decode as a `google.protobuf.DescriptorProto`.
final $typed_data.Uint8List uiSessionDiagnosticsDescriptor = $convert.base64Decode(
    'ChRVaVNlc3Npb25EaWFnbm9zdGljcxIiCgpzZXNzaW9uX2lkGAEgASgJSABSCXNlc3Npb25JZI'
    'gBARIfCghzZXF1ZW5jZRgCIAEoBEgBUghzZXF1ZW5jZYgBARIrCg9zdGFydGVkX3VuaXhfbXMY'
    'AyABKANIAlINc3RhcnRlZFVuaXhNc4gBARI4ChZsYXN0X2hlYXJ0YmVhdF91bml4X21zGAQgAS'
    'gDSANSE2xhc3RIZWFydGJlYXRVbml4TXOIAQESOgoXbGFzdF9mb3JlZ3JvdW5kX3VuaXhfbXMY'
    'BSABKANIBFIUbGFzdEZvcmVncm91bmRVbml4TXOIAQESLAoPaGVhcnRiZWF0X2NvdW50GAYgAS'
    'gESAVSDmhlYXJ0YmVhdENvdW50iAEBEjYKFWxhc3RfaGVhcnRiZWF0X2dhcF9tcxgHIAEoBEgG'
    'UhJsYXN0SGVhcnRiZWF0R2FwTXOIAQESNAoUbWF4X2hlYXJ0YmVhdF9nYXBfbXMYCCABKARIB1'
    'IRbWF4SGVhcnRiZWF0R2FwTXOIAQESNwoWbGFzdF9ldmVudF9sb29wX2xhZ19tcxgJIAEoBEgI'
    'UhJsYXN0RXZlbnRMb29wTGFnTXOIAQESNQoVbWF4X2V2ZW50X2xvb3BfbGFnX21zGAogASgESA'
    'lSEW1heEV2ZW50TG9vcExhZ01ziAEBEjYKFW1heF9mb3JlZ3JvdW5kX2dhcF9tcxgLIAEoBEgK'
    'UhJtYXhGb3JlZ3JvdW5kR2FwTXOIAQESIAoJdGFiX2luZGV4GAwgASgFSAtSCHRhYkluZGV4iA'
    'EBEhcKBGJ1c3kYDSABKAhIDFIEYnVzeYgBARIiCgpidXN5X3BoYXNlGA4gASgJSA1SCWJ1c3lQ'
    'aGFzZYgBARJCChtydW50aW1lX3JlZnJlc2hfaW5fcHJvZ3Jlc3MYDyABKAhIDlIYcnVudGltZV'
    'JlZnJlc2hJblByb2dyZXNziAEBEkUKHXN0YXJ0dXBfc2VsZl90ZXN0X2luX3Byb2dyZXNzGBAg'
    'ASgISA9SGXN0YXJ0dXBTZWxmVGVzdEluUHJvZ3Jlc3OIAQESSAoeZXhwb3J0X2RpYWdub3N0aW'
    'NzX2luX3Byb2dyZXNzGBEgASgISBBSG2V4cG9ydERpYWdub3N0aWNzSW5Qcm9ncmVzc4gBARJA'
    'CglsaWZlY3ljbGUYEiABKA4yHS5uZXRwaWxvdC52MS5VaUxpZmVjeWNsZVN0YXRlSBFSCWxpZm'
    'VjeWNsZYgBARJJCgx0dW5uZWxfc3RhdGUYEyABKA4yIS5uZXRwaWxvdC52MS5UdW5uZWxMaWZl'
    'Y3ljbGVTdGF0ZUgSUgt0dW5uZWxTdGF0ZYgBARIqCg5jbGVhbl9zaHV0ZG93bhgUIAEoCEgTUg'
    '1jbGVhblNodXRkb3duiAEBEicKDWVuZGVkX3VuaXhfbXMYFSABKANIFFILZW5kZWRVbml4TXOI'
    'AQESIgoKZW5kX3JlYXNvbhgWIAEoCUgVUgllbmRSZWFzb26IAQESKQoOcmVzdGFydF9nYXBfbX'
    'MYFyABKARIFlIMcmVzdGFydEdhcE1ziAEBEjwKGHNpbmNlX2xhc3RfZm9yZWdyb3VuZF9tcxgY'
    'IAEoBEgXUhVzaW5jZUxhc3RGb3JlZ3JvdW5kTXOIAQFCDQoLX3Nlc3Npb25faWRCCwoJX3NlcX'
    'VlbmNlQhIKEF9zdGFydGVkX3VuaXhfbXNCGQoXX2xhc3RfaGVhcnRiZWF0X3VuaXhfbXNCGgoY'
    'X2xhc3RfZm9yZWdyb3VuZF91bml4X21zQhIKEF9oZWFydGJlYXRfY291bnRCGAoWX2xhc3RfaG'
    'VhcnRiZWF0X2dhcF9tc0IXChVfbWF4X2hlYXJ0YmVhdF9nYXBfbXNCGQoXX2xhc3RfZXZlbnRf'
    'bG9vcF9sYWdfbXNCGAoWX21heF9ldmVudF9sb29wX2xhZ19tc0IYChZfbWF4X2ZvcmVncm91bm'
    'RfZ2FwX21zQgwKCl90YWJfaW5kZXhCBwoFX2J1c3lCDQoLX2J1c3lfcGhhc2VCHgocX3J1bnRp'
    'bWVfcmVmcmVzaF9pbl9wcm9ncmVzc0IgCh5fc3RhcnR1cF9zZWxmX3Rlc3RfaW5fcHJvZ3Jlc3'
    'NCIQofX2V4cG9ydF9kaWFnbm9zdGljc19pbl9wcm9ncmVzc0IMCgpfbGlmZWN5Y2xlQg8KDV90'
    'dW5uZWxfc3RhdGVCEQoPX2NsZWFuX3NodXRkb3duQhAKDl9lbmRlZF91bml4X21zQg0KC19lbm'
    'RfcmVhc29uQhEKD19yZXN0YXJ0X2dhcF9tc0IbChlfc2luY2VfbGFzdF9mb3JlZ3JvdW5kX21z');

@$core.Deprecated('Use uiFrameDiagnosticsDescriptor instead')
const UiFrameDiagnostics$json = {
  '1': 'UiFrameDiagnostics',
  '2': [
    {
      '1': 'frame_count',
      '3': 1,
      '4': 1,
      '5': 4,
      '9': 0,
      '10': 'frameCount',
      '17': true
    },
    {
      '1': 'slow_frame_count',
      '3': 2,
      '4': 1,
      '5': 4,
      '9': 1,
      '10': 'slowFrameCount',
      '17': true
    },
    {
      '1': 'frozen_frame_count',
      '3': 3,
      '4': 1,
      '5': 4,
      '9': 2,
      '10': 'frozenFrameCount',
      '17': true
    },
    {
      '1': 'max_build_ms',
      '3': 4,
      '4': 1,
      '5': 4,
      '9': 3,
      '10': 'maxBuildMs',
      '17': true
    },
    {
      '1': 'max_raster_ms',
      '3': 5,
      '4': 1,
      '5': 4,
      '9': 4,
      '10': 'maxRasterMs',
      '17': true
    },
    {
      '1': 'max_total_ms',
      '3': 6,
      '4': 1,
      '5': 4,
      '9': 5,
      '10': 'maxTotalMs',
      '17': true
    },
    {
      '1': 'last_slow_frame_unix_ms',
      '3': 7,
      '4': 1,
      '5': 3,
      '9': 6,
      '10': 'lastSlowFrameUnixMs',
      '17': true
    },
  ],
  '8': [
    {'1': '_frame_count'},
    {'1': '_slow_frame_count'},
    {'1': '_frozen_frame_count'},
    {'1': '_max_build_ms'},
    {'1': '_max_raster_ms'},
    {'1': '_max_total_ms'},
    {'1': '_last_slow_frame_unix_ms'},
  ],
};

/// Descriptor for `UiFrameDiagnostics`. Decode as a `google.protobuf.DescriptorProto`.
final $typed_data.Uint8List uiFrameDiagnosticsDescriptor = $convert.base64Decode(
    'ChJVaUZyYW1lRGlhZ25vc3RpY3MSJAoLZnJhbWVfY291bnQYASABKARIAFIKZnJhbWVDb3VudI'
    'gBARItChBzbG93X2ZyYW1lX2NvdW50GAIgASgESAFSDnNsb3dGcmFtZUNvdW50iAEBEjEKEmZy'
    'b3plbl9mcmFtZV9jb3VudBgDIAEoBEgCUhBmcm96ZW5GcmFtZUNvdW50iAEBEiUKDG1heF9idW'
    'lsZF9tcxgEIAEoBEgDUgptYXhCdWlsZE1ziAEBEicKDW1heF9yYXN0ZXJfbXMYBSABKARIBFIL'
    'bWF4UmFzdGVyTXOIAQESJQoMbWF4X3RvdGFsX21zGAYgASgESAVSCm1heFRvdGFsTXOIAQESOQ'
    'oXbGFzdF9zbG93X2ZyYW1lX3VuaXhfbXMYByABKANIBlITbGFzdFNsb3dGcmFtZVVuaXhNc4gB'
    'AUIOCgxfZnJhbWVfY291bnRCEwoRX3Nsb3dfZnJhbWVfY291bnRCFQoTX2Zyb3plbl9mcmFtZV'
    '9jb3VudEIPCg1fbWF4X2J1aWxkX21zQhAKDl9tYXhfcmFzdGVyX21zQg8KDV9tYXhfdG90YWxf'
    'bXNCGgoYX2xhc3Rfc2xvd19mcmFtZV91bml4X21z');

@$core.Deprecated('Use pointerInputDiagnosticsDescriptor instead')
const PointerInputDiagnostics$json = {
  '1': 'PointerInputDiagnostics',
  '2': [
    {
      '1': 'pointer_down_count',
      '3': 1,
      '4': 1,
      '5': 4,
      '9': 0,
      '10': 'pointerDownCount',
      '17': true
    },
    {
      '1': 'pointer_up_count',
      '3': 2,
      '4': 1,
      '5': 4,
      '9': 1,
      '10': 'pointerUpCount',
      '17': true
    },
    {
      '1': 'pointer_cancel_count',
      '3': 3,
      '4': 1,
      '5': 4,
      '9': 2,
      '10': 'pointerCancelCount',
      '17': true
    },
    {
      '1': 'last_pointer_down_unix_ms',
      '3': 4,
      '4': 1,
      '5': 3,
      '9': 3,
      '10': 'lastPointerDownUnixMs',
      '17': true
    },
    {
      '1': 'last_pointer_up_unix_ms',
      '3': 5,
      '4': 1,
      '5': 3,
      '9': 4,
      '10': 'lastPointerUpUnixMs',
      '17': true
    },
    {
      '1': 'last_pointer_cancel_unix_ms',
      '3': 6,
      '4': 1,
      '5': 3,
      '9': 5,
      '10': 'lastPointerCancelUnixMs',
      '17': true
    },
    {
      '1': 'last_pointer_unix_ms',
      '3': 7,
      '4': 1,
      '5': 3,
      '9': 6,
      '10': 'lastPointerUnixMs',
      '17': true
    },
    {
      '1': 'last_pointer_kind',
      '3': 8,
      '4': 1,
      '5': 14,
      '6': '.netpilot.v1.UiPointerEventKind',
      '9': 7,
      '10': 'lastPointerKind',
      '17': true
    },
    {
      '1': 'last_pointer_age_ms',
      '3': 9,
      '4': 1,
      '5': 4,
      '9': 8,
      '10': 'lastPointerAgeMs',
      '17': true
    },
  ],
  '8': [
    {'1': '_pointer_down_count'},
    {'1': '_pointer_up_count'},
    {'1': '_pointer_cancel_count'},
    {'1': '_last_pointer_down_unix_ms'},
    {'1': '_last_pointer_up_unix_ms'},
    {'1': '_last_pointer_cancel_unix_ms'},
    {'1': '_last_pointer_unix_ms'},
    {'1': '_last_pointer_kind'},
    {'1': '_last_pointer_age_ms'},
  ],
};

/// Descriptor for `PointerInputDiagnostics`. Decode as a `google.protobuf.DescriptorProto`.
final $typed_data.Uint8List pointerInputDiagnosticsDescriptor = $convert.base64Decode(
    'ChdQb2ludGVySW5wdXREaWFnbm9zdGljcxIxChJwb2ludGVyX2Rvd25fY291bnQYASABKARIAF'
    'IQcG9pbnRlckRvd25Db3VudIgBARItChBwb2ludGVyX3VwX2NvdW50GAIgASgESAFSDnBvaW50'
    'ZXJVcENvdW50iAEBEjUKFHBvaW50ZXJfY2FuY2VsX2NvdW50GAMgASgESAJSEnBvaW50ZXJDYW'
    '5jZWxDb3VudIgBARI9ChlsYXN0X3BvaW50ZXJfZG93bl91bml4X21zGAQgASgDSANSFWxhc3RQ'
    'b2ludGVyRG93blVuaXhNc4gBARI5ChdsYXN0X3BvaW50ZXJfdXBfdW5peF9tcxgFIAEoA0gEUh'
    'NsYXN0UG9pbnRlclVwVW5peE1ziAEBEkEKG2xhc3RfcG9pbnRlcl9jYW5jZWxfdW5peF9tcxgG'
    'IAEoA0gFUhdsYXN0UG9pbnRlckNhbmNlbFVuaXhNc4gBARI0ChRsYXN0X3BvaW50ZXJfdW5peF'
    '9tcxgHIAEoA0gGUhFsYXN0UG9pbnRlclVuaXhNc4gBARJQChFsYXN0X3BvaW50ZXJfa2luZBgI'
    'IAEoDjIfLm5ldHBpbG90LnYxLlVpUG9pbnRlckV2ZW50S2luZEgHUg9sYXN0UG9pbnRlcktpbm'
    'SIAQESMgoTbGFzdF9wb2ludGVyX2FnZV9tcxgJIAEoBEgIUhBsYXN0UG9pbnRlckFnZU1ziAEB'
    'QhUKE19wb2ludGVyX2Rvd25fY291bnRCEwoRX3BvaW50ZXJfdXBfY291bnRCFwoVX3BvaW50ZX'
    'JfY2FuY2VsX2NvdW50QhwKGl9sYXN0X3BvaW50ZXJfZG93bl91bml4X21zQhoKGF9sYXN0X3Bv'
    'aW50ZXJfdXBfdW5peF9tc0IeChxfbGFzdF9wb2ludGVyX2NhbmNlbF91bml4X21zQhcKFV9sYX'
    'N0X3BvaW50ZXJfdW5peF9tc0IUChJfbGFzdF9wb2ludGVyX2tpbmRCFgoUX2xhc3RfcG9pbnRl'
    'cl9hZ2VfbXM=');

@$core.Deprecated('Use uiWatchdogDiagnosticsDescriptor instead')
const UiWatchdogDiagnostics$json = {
  '1': 'UiWatchdogDiagnostics',
  '2': [
    {
      '1': 'stall_count',
      '3': 1,
      '4': 1,
      '5': 4,
      '9': 0,
      '10': 'stallCount',
      '17': true
    },
    {
      '1': 'last_stall_unix_ms',
      '3': 2,
      '4': 1,
      '5': 3,
      '9': 1,
      '10': 'lastStallUnixMs',
      '17': true
    },
    {
      '1': 'last_stall_age_ms',
      '3': 3,
      '4': 1,
      '5': 4,
      '9': 2,
      '10': 'lastStallAgeMs',
      '17': true
    },
    {
      '1': 'max_stall_age_ms',
      '3': 4,
      '4': 1,
      '5': 4,
      '9': 3,
      '10': 'maxStallAgeMs',
      '17': true
    },
    {
      '1': 'last_stall_session_id',
      '3': 5,
      '4': 1,
      '5': 9,
      '9': 4,
      '10': 'lastStallSessionId',
      '17': true
    },
    {
      '1': 'last_stall_lifecycle',
      '3': 6,
      '4': 1,
      '5': 14,
      '6': '.netpilot.v1.UiLifecycleState',
      '9': 5,
      '10': 'lastStallLifecycle',
      '17': true
    },
    {
      '1': 'last_stall_tunnel_state',
      '3': 7,
      '4': 1,
      '5': 14,
      '6': '.netpilot.v1.TunnelLifecycleState',
      '9': 6,
      '10': 'lastStallTunnelState',
      '17': true
    },
    {
      '1': 'last_stall_busy_phase',
      '3': 8,
      '4': 1,
      '5': 9,
      '9': 7,
      '10': 'lastStallBusyPhase',
      '17': true
    },
  ],
  '8': [
    {'1': '_stall_count'},
    {'1': '_last_stall_unix_ms'},
    {'1': '_last_stall_age_ms'},
    {'1': '_max_stall_age_ms'},
    {'1': '_last_stall_session_id'},
    {'1': '_last_stall_lifecycle'},
    {'1': '_last_stall_tunnel_state'},
    {'1': '_last_stall_busy_phase'},
  ],
};

/// Descriptor for `UiWatchdogDiagnostics`. Decode as a `google.protobuf.DescriptorProto`.
final $typed_data.Uint8List uiWatchdogDiagnosticsDescriptor = $convert.base64Decode(
    'ChVVaVdhdGNoZG9nRGlhZ25vc3RpY3MSJAoLc3RhbGxfY291bnQYASABKARIAFIKc3RhbGxDb3'
    'VudIgBARIwChJsYXN0X3N0YWxsX3VuaXhfbXMYAiABKANIAVIPbGFzdFN0YWxsVW5peE1ziAEB'
    'Ei4KEWxhc3Rfc3RhbGxfYWdlX21zGAMgASgESAJSDmxhc3RTdGFsbEFnZU1ziAEBEiwKEG1heF'
    '9zdGFsbF9hZ2VfbXMYBCABKARIA1INbWF4U3RhbGxBZ2VNc4gBARI2ChVsYXN0X3N0YWxsX3Nl'
    'c3Npb25faWQYBSABKAlIBFISbGFzdFN0YWxsU2Vzc2lvbklkiAEBElQKFGxhc3Rfc3RhbGxfbG'
    'lmZWN5Y2xlGAYgASgOMh0ubmV0cGlsb3QudjEuVWlMaWZlY3ljbGVTdGF0ZUgFUhJsYXN0U3Rh'
    'bGxMaWZlY3ljbGWIAQESXQoXbGFzdF9zdGFsbF90dW5uZWxfc3RhdGUYByABKA4yIS5uZXRwaW'
    'xvdC52MS5UdW5uZWxMaWZlY3ljbGVTdGF0ZUgGUhRsYXN0U3RhbGxUdW5uZWxTdGF0ZYgBARI2'
    'ChVsYXN0X3N0YWxsX2J1c3lfcGhhc2UYCCABKAlIB1ISbGFzdFN0YWxsQnVzeVBoYXNliAEBQg'
    '4KDF9zdGFsbF9jb3VudEIVChNfbGFzdF9zdGFsbF91bml4X21zQhQKEl9sYXN0X3N0YWxsX2Fn'
    'ZV9tc0ITChFfbWF4X3N0YWxsX2FnZV9tc0IYChZfbGFzdF9zdGFsbF9zZXNzaW9uX2lkQhcKFV'
    '9sYXN0X3N0YWxsX2xpZmVjeWNsZUIaChhfbGFzdF9zdGFsbF90dW5uZWxfc3RhdGVCGAoWX2xh'
    'c3Rfc3RhbGxfYnVzeV9waGFzZQ==');

@$core.Deprecated('Use uiTelemetryOwnerDiagnosticsDescriptor instead')
const UiTelemetryOwnerDiagnostics$json = {
  '1': 'UiTelemetryOwnerDiagnostics',
  '2': [
    {
      '1': 'state',
      '3': 1,
      '4': 1,
      '5': 14,
      '6': '.netpilot.v1.UiTelemetryOwnerState',
      '10': 'state'
    },
    {'1': 'owner_generation', '3': 2, '4': 1, '5': 4, '10': 'ownerGeneration'},
    {
      '1': 'active_claim_id',
      '3': 3,
      '4': 1,
      '5': 4,
      '9': 0,
      '10': 'activeClaimId',
      '17': true
    },
    {
      '1': 'last_terminal',
      '3': 4,
      '4': 1,
      '5': 14,
      '6': '.netpilot.v1.UiTelemetryTerminalKind',
      '9': 1,
      '10': 'lastTerminal',
      '17': true
    },
    {'1': 'accepted_count', '3': 5, '4': 1, '5': 4, '10': 'acceptedCount'},
    {'1': 'rejected_count', '3': 6, '4': 1, '5': 4, '10': 'rejectedCount'},
    {
      '1': 'start_timeout_count',
      '3': 7,
      '4': 1,
      '5': 4,
      '10': 'startTimeoutCount'
    },
    {
      '1': 'running_timeout_count',
      '3': 8,
      '4': 1,
      '5': 4,
      '10': 'runningTimeoutCount'
    },
    {
      '1': 'late_completion_count',
      '3': 9,
      '4': 1,
      '5': 4,
      '10': 'lateCompletionCount'
    },
    {
      '1': 'lane_rotation_count',
      '3': 10,
      '4': 1,
      '5': 4,
      '10': 'laneRotationCount'
    },
    {
      '1': 'lane_exhaustion_count',
      '3': 11,
      '4': 1,
      '5': 4,
      '10': 'laneExhaustionCount'
    },
    {
      '1': 'terminal_callback_error_count',
      '3': 12,
      '4': 1,
      '5': 4,
      '10': 'terminalCallbackErrorCount'
    },
  ],
  '8': [
    {'1': '_active_claim_id'},
    {'1': '_last_terminal'},
  ],
};

/// Descriptor for `UiTelemetryOwnerDiagnostics`. Decode as a `google.protobuf.DescriptorProto`.
final $typed_data.Uint8List uiTelemetryOwnerDiagnosticsDescriptor = $convert.base64Decode(
    'ChtVaVRlbGVtZXRyeU93bmVyRGlhZ25vc3RpY3MSOAoFc3RhdGUYASABKA4yIi5uZXRwaWxvdC'
    '52MS5VaVRlbGVtZXRyeU93bmVyU3RhdGVSBXN0YXRlEikKEG93bmVyX2dlbmVyYXRpb24YAiAB'
    'KARSD293bmVyR2VuZXJhdGlvbhIrCg9hY3RpdmVfY2xhaW1faWQYAyABKARIAFINYWN0aXZlQ2'
    'xhaW1JZIgBARJOCg1sYXN0X3Rlcm1pbmFsGAQgASgOMiQubmV0cGlsb3QudjEuVWlUZWxlbWV0'
    'cnlUZXJtaW5hbEtpbmRIAVIMbGFzdFRlcm1pbmFsiAEBEiUKDmFjY2VwdGVkX2NvdW50GAUgAS'
    'gEUg1hY2NlcHRlZENvdW50EiUKDnJlamVjdGVkX2NvdW50GAYgASgEUg1yZWplY3RlZENvdW50'
    'Ei4KE3N0YXJ0X3RpbWVvdXRfY291bnQYByABKARSEXN0YXJ0VGltZW91dENvdW50EjIKFXJ1bm'
    '5pbmdfdGltZW91dF9jb3VudBgIIAEoBFITcnVubmluZ1RpbWVvdXRDb3VudBIyChVsYXRlX2Nv'
    'bXBsZXRpb25fY291bnQYCSABKARSE2xhdGVDb21wbGV0aW9uQ291bnQSLgoTbGFuZV9yb3RhdG'
    'lvbl9jb3VudBgKIAEoBFIRbGFuZVJvdGF0aW9uQ291bnQSMgoVbGFuZV9leGhhdXN0aW9uX2Nv'
    'dW50GAsgASgEUhNsYW5lRXhoYXVzdGlvbkNvdW50EkEKHXRlcm1pbmFsX2NhbGxiYWNrX2Vycm'
    '9yX2NvdW50GAwgASgEUhp0ZXJtaW5hbENhbGxiYWNrRXJyb3JDb3VudEISChBfYWN0aXZlX2Ns'
    'YWltX2lkQhAKDl9sYXN0X3Rlcm1pbmFs');

@$core.Deprecated('Use uiHostDiagnosticsDescriptor instead')
const UiHostDiagnostics$json = {
  '1': 'UiHostDiagnostics',
  '2': [
    {
      '1': 'current_session',
      '3': 1,
      '4': 1,
      '5': 11,
      '6': '.netpilot.v1.UiSessionDiagnostics',
      '10': 'currentSession'
    },
    {
      '1': 'current_frames',
      '3': 2,
      '4': 1,
      '5': 11,
      '6': '.netpilot.v1.UiFrameDiagnostics',
      '10': 'currentFrames'
    },
    {
      '1': 'current_input',
      '3': 3,
      '4': 1,
      '5': 11,
      '6': '.netpilot.v1.PointerInputDiagnostics',
      '10': 'currentInput'
    },
    {
      '1': 'previous_session',
      '3': 4,
      '4': 1,
      '5': 11,
      '6': '.netpilot.v1.UiSessionDiagnostics',
      '10': 'previousSession'
    },
    {
      '1': 'previous_frames',
      '3': 5,
      '4': 1,
      '5': 11,
      '6': '.netpilot.v1.UiFrameDiagnostics',
      '10': 'previousFrames'
    },
    {
      '1': 'previous_input',
      '3': 6,
      '4': 1,
      '5': 11,
      '6': '.netpilot.v1.PointerInputDiagnostics',
      '10': 'previousInput'
    },
    {
      '1': 'watchdog',
      '3': 7,
      '4': 1,
      '5': 11,
      '6': '.netpilot.v1.UiWatchdogDiagnostics',
      '10': 'watchdog'
    },
    {
      '1': 'telemetry_owner',
      '3': 8,
      '4': 1,
      '5': 11,
      '6': '.netpilot.v1.UiTelemetryOwnerDiagnostics',
      '10': 'telemetryOwner'
    },
  ],
};

/// Descriptor for `UiHostDiagnostics`. Decode as a `google.protobuf.DescriptorProto`.
final $typed_data.Uint8List uiHostDiagnosticsDescriptor = $convert.base64Decode(
    'ChFVaUhvc3REaWFnbm9zdGljcxJKCg9jdXJyZW50X3Nlc3Npb24YASABKAsyIS5uZXRwaWxvdC'
    '52MS5VaVNlc3Npb25EaWFnbm9zdGljc1IOY3VycmVudFNlc3Npb24SRgoOY3VycmVudF9mcmFt'
    'ZXMYAiABKAsyHy5uZXRwaWxvdC52MS5VaUZyYW1lRGlhZ25vc3RpY3NSDWN1cnJlbnRGcmFtZX'
    'MSSQoNY3VycmVudF9pbnB1dBgDIAEoCzIkLm5ldHBpbG90LnYxLlBvaW50ZXJJbnB1dERpYWdu'
    'b3N0aWNzUgxjdXJyZW50SW5wdXQSTAoQcHJldmlvdXNfc2Vzc2lvbhgEIAEoCzIhLm5ldHBpbG'
    '90LnYxLlVpU2Vzc2lvbkRpYWdub3N0aWNzUg9wcmV2aW91c1Nlc3Npb24SSAoPcHJldmlvdXNf'
    'ZnJhbWVzGAUgASgLMh8ubmV0cGlsb3QudjEuVWlGcmFtZURpYWdub3N0aWNzUg5wcmV2aW91c0'
    'ZyYW1lcxJLCg5wcmV2aW91c19pbnB1dBgGIAEoCzIkLm5ldHBpbG90LnYxLlBvaW50ZXJJbnB1'
    'dERpYWdub3N0aWNzUg1wcmV2aW91c0lucHV0Ej4KCHdhdGNoZG9nGAcgASgLMiIubmV0cGlsb3'
    'QudjEuVWlXYXRjaGRvZ0RpYWdub3N0aWNzUgh3YXRjaGRvZxJRCg90ZWxlbWV0cnlfb3duZXIY'
    'CCABKAsyKC5uZXRwaWxvdC52MS5VaVRlbGVtZXRyeU93bmVyRGlhZ25vc3RpY3NSDnRlbGVtZX'
    'RyeU93bmVy');

@$core.Deprecated('Use androidOsDiagnosticsDescriptor instead')
const AndroidOsDiagnostics$json = {
  '1': 'AndroidOsDiagnostics',
  '2': [
    {
      '1': 'sdk_int',
      '3': 1,
      '4': 1,
      '5': 13,
      '9': 0,
      '10': 'sdkInt',
      '17': true
    },
    {
      '1': 'release',
      '3': 2,
      '4': 1,
      '5': 9,
      '9': 1,
      '10': 'release',
      '17': true
    },
  ],
  '8': [
    {'1': '_sdk_int'},
    {'1': '_release'},
  ],
};

/// Descriptor for `AndroidOsDiagnostics`. Decode as a `google.protobuf.DescriptorProto`.
final $typed_data.Uint8List androidOsDiagnosticsDescriptor = $convert.base64Decode(
    'ChRBbmRyb2lkT3NEaWFnbm9zdGljcxIcCgdzZGtfaW50GAEgASgNSABSBnNka0ludIgBARIdCg'
    'dyZWxlYXNlGAIgASgJSAFSB3JlbGVhc2WIAQFCCgoIX3Nka19pbnRCCgoIX3JlbGVhc2U=');

@$core.Deprecated('Use androidDeviceDiagnosticsDescriptor instead')
const AndroidDeviceDiagnostics$json = {
  '1': 'AndroidDeviceDiagnostics',
  '2': [
    {
      '1': 'manufacturer',
      '3': 1,
      '4': 1,
      '5': 9,
      '9': 0,
      '10': 'manufacturer',
      '17': true
    },
    {'1': 'model', '3': 2, '4': 1, '5': 9, '9': 1, '10': 'model', '17': true},
    {'1': 'brand', '3': 3, '4': 1, '5': 9, '9': 2, '10': 'brand', '17': true},
    {'1': 'supported_abis', '3': 4, '4': 3, '5': 9, '10': 'supportedAbis'},
  ],
  '8': [
    {'1': '_manufacturer'},
    {'1': '_model'},
    {'1': '_brand'},
  ],
};

/// Descriptor for `AndroidDeviceDiagnostics`. Decode as a `google.protobuf.DescriptorProto`.
final $typed_data.Uint8List androidDeviceDiagnosticsDescriptor = $convert.base64Decode(
    'ChhBbmRyb2lkRGV2aWNlRGlhZ25vc3RpY3MSJwoMbWFudWZhY3R1cmVyGAEgASgJSABSDG1hbn'
    'VmYWN0dXJlcogBARIZCgVtb2RlbBgCIAEoCUgBUgVtb2RlbIgBARIZCgVicmFuZBgDIAEoCUgC'
    'UgVicmFuZIgBARIlCg5zdXBwb3J0ZWRfYWJpcxgEIAMoCVINc3VwcG9ydGVkQWJpc0IPCg1fbW'
    'FudWZhY3R1cmVyQggKBl9tb2RlbEIICgZfYnJhbmQ=');

@$core.Deprecated('Use androidMainLooperDiagnosticsDescriptor instead')
const AndroidMainLooperDiagnostics$json = {
  '1': 'AndroidMainLooperDiagnostics',
  '2': [
    {
      '1': 'session_started_unix_ms',
      '3': 1,
      '4': 1,
      '5': 3,
      '9': 0,
      '10': 'sessionStartedUnixMs',
      '17': true
    },
    {
      '1': 'last_ping_unix_ms',
      '3': 2,
      '4': 1,
      '5': 3,
      '9': 1,
      '10': 'lastPingUnixMs',
      '17': true
    },
    {
      '1': 'last_ack_unix_ms',
      '3': 3,
      '4': 1,
      '5': 3,
      '9': 2,
      '10': 'lastAckUnixMs',
      '17': true
    },
    {
      '1': 'pending',
      '3': 4,
      '4': 1,
      '5': 8,
      '9': 3,
      '10': 'pending',
      '17': true
    },
    {
      '1': 'pending_lag_ms',
      '3': 5,
      '4': 1,
      '5': 4,
      '9': 4,
      '10': 'pendingLagMs',
      '17': true
    },
    {
      '1': 'last_lag_ms',
      '3': 6,
      '4': 1,
      '5': 4,
      '9': 5,
      '10': 'lastLagMs',
      '17': true
    },
    {
      '1': 'max_lag_ms',
      '3': 7,
      '4': 1,
      '5': 4,
      '9': 6,
      '10': 'maxLagMs',
      '17': true
    },
    {
      '1': 'stall_count',
      '3': 8,
      '4': 1,
      '5': 4,
      '9': 7,
      '10': 'stallCount',
      '17': true
    },
    {
      '1': 'last_stall_unix_ms',
      '3': 9,
      '4': 1,
      '5': 3,
      '9': 8,
      '10': 'lastStallUnixMs',
      '17': true
    },
    {
      '1': 'last_stall_lag_ms',
      '3': 10,
      '4': 1,
      '5': 4,
      '9': 9,
      '10': 'lastStallLagMs',
      '17': true
    },
    {
      '1': 'last_stall_stack',
      '3': 11,
      '4': 1,
      '5': 9,
      '9': 10,
      '10': 'lastStallStack',
      '17': true
    },
  ],
  '8': [
    {'1': '_session_started_unix_ms'},
    {'1': '_last_ping_unix_ms'},
    {'1': '_last_ack_unix_ms'},
    {'1': '_pending'},
    {'1': '_pending_lag_ms'},
    {'1': '_last_lag_ms'},
    {'1': '_max_lag_ms'},
    {'1': '_stall_count'},
    {'1': '_last_stall_unix_ms'},
    {'1': '_last_stall_lag_ms'},
    {'1': '_last_stall_stack'},
  ],
};

/// Descriptor for `AndroidMainLooperDiagnostics`. Decode as a `google.protobuf.DescriptorProto`.
final $typed_data.Uint8List androidMainLooperDiagnosticsDescriptor = $convert.base64Decode(
    'ChxBbmRyb2lkTWFpbkxvb3BlckRpYWdub3N0aWNzEjoKF3Nlc3Npb25fc3RhcnRlZF91bml4X2'
    '1zGAEgASgDSABSFHNlc3Npb25TdGFydGVkVW5peE1ziAEBEi4KEWxhc3RfcGluZ191bml4X21z'
    'GAIgASgDSAFSDmxhc3RQaW5nVW5peE1ziAEBEiwKEGxhc3RfYWNrX3VuaXhfbXMYAyABKANIAl'
    'INbGFzdEFja1VuaXhNc4gBARIdCgdwZW5kaW5nGAQgASgISANSB3BlbmRpbmeIAQESKQoOcGVu'
    'ZGluZ19sYWdfbXMYBSABKARIBFIMcGVuZGluZ0xhZ01ziAEBEiMKC2xhc3RfbGFnX21zGAYgAS'
    'gESAVSCWxhc3RMYWdNc4gBARIhCgptYXhfbGFnX21zGAcgASgESAZSCG1heExhZ01ziAEBEiQK'
    'C3N0YWxsX2NvdW50GAggASgESAdSCnN0YWxsQ291bnSIAQESMAoSbGFzdF9zdGFsbF91bml4X2'
    '1zGAkgASgDSAhSD2xhc3RTdGFsbFVuaXhNc4gBARIuChFsYXN0X3N0YWxsX2xhZ19tcxgKIAEo'
    'BEgJUg5sYXN0U3RhbGxMYWdNc4gBARItChBsYXN0X3N0YWxsX3N0YWNrGAsgASgJSApSDmxhc3'
    'RTdGFsbFN0YWNriAEBQhoKGF9zZXNzaW9uX3N0YXJ0ZWRfdW5peF9tc0IUChJfbGFzdF9waW5n'
    'X3VuaXhfbXNCEwoRX2xhc3RfYWNrX3VuaXhfbXNCCgoIX3BlbmRpbmdCEQoPX3BlbmRpbmdfbG'
    'FnX21zQg4KDF9sYXN0X2xhZ19tc0INCgtfbWF4X2xhZ19tc0IOCgxfc3RhbGxfY291bnRCFQoT'
    'X2xhc3Rfc3RhbGxfdW5peF9tc0IUChJfbGFzdF9zdGFsbF9sYWdfbXNCEwoRX2xhc3Rfc3RhbG'
    'xfc3RhY2s=');

@$core.Deprecated('Use androidApplicationExitInfoDescriptor instead')
const AndroidApplicationExitInfo$json = {
  '1': 'AndroidApplicationExitInfo',
  '2': [
    {'1': 'reason', '3': 1, '4': 1, '5': 9, '10': 'reason'},
    {'1': 'reason_code', '3': 2, '4': 1, '5': 5, '10': 'reasonCode'},
    {'1': 'timestamp_unix_ms', '3': 3, '4': 1, '5': 3, '10': 'timestampUnixMs'},
    {'1': 'importance', '3': 4, '4': 1, '5': 5, '10': 'importance'},
    {'1': 'status', '3': 5, '4': 1, '5': 5, '10': 'status'},
    {'1': 'pss_kb', '3': 6, '4': 1, '5': 4, '10': 'pssKb'},
    {'1': 'rss_kb', '3': 7, '4': 1, '5': 4, '10': 'rssKb'},
    {'1': 'description', '3': 8, '4': 1, '5': 9, '10': 'description'},
  ],
};

/// Descriptor for `AndroidApplicationExitInfo`. Decode as a `google.protobuf.DescriptorProto`.
final $typed_data.Uint8List androidApplicationExitInfoDescriptor = $convert.base64Decode(
    'ChpBbmRyb2lkQXBwbGljYXRpb25FeGl0SW5mbxIWCgZyZWFzb24YASABKAlSBnJlYXNvbhIfCg'
    'tyZWFzb25fY29kZRgCIAEoBVIKcmVhc29uQ29kZRIqChF0aW1lc3RhbXBfdW5peF9tcxgDIAEo'
    'A1IPdGltZXN0YW1wVW5peE1zEh4KCmltcG9ydGFuY2UYBCABKAVSCmltcG9ydGFuY2USFgoGc3'
    'RhdHVzGAUgASgFUgZzdGF0dXMSFQoGcHNzX2tiGAYgASgEUgVwc3NLYhIVCgZyc3Nfa2IYByAB'
    'KARSBXJzc0tiEiAKC2Rlc2NyaXB0aW9uGAggASgJUgtkZXNjcmlwdGlvbg==');

@$core.Deprecated('Use androidVpnExactRouteDiagnosticsDescriptor instead')
const AndroidVpnExactRouteDiagnostics$json = {
  '1': 'AndroidVpnExactRouteDiagnostics',
  '2': [
    {
      '1': 'service_generation',
      '3': 1,
      '4': 1,
      '5': 4,
      '9': 0,
      '10': 'serviceGeneration',
      '17': true
    },
    {
      '1': 'tun_generation',
      '3': 2,
      '4': 1,
      '5': 4,
      '9': 1,
      '10': 'tunGeneration',
      '17': true
    },
    {
      '1': 'monitor_generation',
      '3': 3,
      '4': 1,
      '5': 4,
      '9': 2,
      '10': 'monitorGeneration',
      '17': true
    },
    {
      '1': 'transaction_state_revision',
      '3': 4,
      '4': 1,
      '5': 4,
      '9': 3,
      '10': 'transactionStateRevision',
      '17': true
    },
    {
      '1': 'network_revision',
      '3': 5,
      '4': 1,
      '5': 4,
      '9': 4,
      '10': 'networkRevision',
      '17': true
    },
    {
      '1': 'commit_revision',
      '3': 6,
      '4': 1,
      '5': 4,
      '9': 5,
      '10': 'commitRevision',
      '17': true
    },
    {
      '1': 'route_gate_generation',
      '3': 7,
      '4': 1,
      '5': 4,
      '9': 6,
      '10': 'routeGateGeneration',
      '17': true
    },
    {
      '1': 'network_handle',
      '3': 8,
      '4': 1,
      '5': 4,
      '9': 7,
      '10': 'networkHandle',
      '17': true
    },
    {'1': 'dns_servers', '3': 9, '4': 3, '5': 9, '10': 'dnsServers'},
    {
      '1': 'running',
      '3': 10,
      '4': 1,
      '5': 8,
      '9': 8,
      '10': 'running',
      '17': true
    },
    {'1': 'ready', '3': 11, '4': 1, '5': 8, '9': 9, '10': 'ready', '17': true},
    {
      '1': 'cleanup_pending',
      '3': 12,
      '4': 1,
      '5': 8,
      '9': 10,
      '10': 'cleanupPending',
      '17': true
    },
    {
      '1': 'coordinator_phase',
      '3': 13,
      '4': 1,
      '5': 9,
      '9': 11,
      '10': 'coordinatorPhase',
      '17': true
    },
    {
      '1': 'failure_stage',
      '3': 14,
      '4': 1,
      '5': 9,
      '9': 12,
      '10': 'failureStage',
      '17': true
    },
    {
      '1': 'failure_kind',
      '3': 15,
      '4': 1,
      '5': 9,
      '9': 13,
      '10': 'failureKind',
      '17': true
    },
    {
      '1': 'failure_detail',
      '3': 16,
      '4': 1,
      '5': 9,
      '9': 14,
      '10': 'failureDetail',
      '17': true
    },
    {
      '1': 'session_generation',
      '3': 17,
      '4': 1,
      '5': 4,
      '9': 15,
      '10': 'sessionGeneration',
      '17': true
    },
    {
      '1': 'session_revision',
      '3': 18,
      '4': 1,
      '5': 4,
      '9': 16,
      '10': 'sessionRevision',
      '17': true
    },
    {
      '1': 'exact_owner_consistent',
      '3': 19,
      '4': 1,
      '5': 8,
      '9': 17,
      '10': 'exactOwnerConsistent',
      '17': true
    },
    {
      '1': 'exact_tun_generation_consistent',
      '3': 20,
      '4': 1,
      '5': 8,
      '9': 18,
      '10': 'exactTunGenerationConsistent',
      '17': true
    },
    {
      '1': 'ready_invariants_satisfied',
      '3': 21,
      '4': 1,
      '5': 8,
      '9': 19,
      '10': 'readyInvariantsSatisfied',
      '17': true
    },
    {
      '1': 'route_attempt_count',
      '3': 22,
      '4': 1,
      '5': 4,
      '9': 20,
      '10': 'routeAttemptCount',
      '17': true
    },
    {
      '1': 'route_success_count',
      '3': 23,
      '4': 1,
      '5': 4,
      '9': 21,
      '10': 'routeSuccessCount',
      '17': true
    },
    {
      '1': 'protect_rejected_count',
      '3': 24,
      '4': 1,
      '5': 4,
      '9': 22,
      '10': 'protectRejectedCount',
      '17': true
    },
    {
      '1': 'bind_failure_count',
      '3': 25,
      '4': 1,
      '5': 4,
      '9': 23,
      '10': 'bindFailureCount',
      '17': true
    },
    {
      '1': 'stale_lease_rejected_count',
      '3': 26,
      '4': 1,
      '5': 4,
      '9': 24,
      '10': 'staleLeaseRejectedCount',
      '17': true
    },
    {
      '1': 'invalid_fd_rejected_count',
      '3': 27,
      '4': 1,
      '5': 4,
      '9': 25,
      '10': 'invalidFdRejectedCount',
      '17': true
    },
  ],
  '8': [
    {'1': '_service_generation'},
    {'1': '_tun_generation'},
    {'1': '_monitor_generation'},
    {'1': '_transaction_state_revision'},
    {'1': '_network_revision'},
    {'1': '_commit_revision'},
    {'1': '_route_gate_generation'},
    {'1': '_network_handle'},
    {'1': '_running'},
    {'1': '_ready'},
    {'1': '_cleanup_pending'},
    {'1': '_coordinator_phase'},
    {'1': '_failure_stage'},
    {'1': '_failure_kind'},
    {'1': '_failure_detail'},
    {'1': '_session_generation'},
    {'1': '_session_revision'},
    {'1': '_exact_owner_consistent'},
    {'1': '_exact_tun_generation_consistent'},
    {'1': '_ready_invariants_satisfied'},
    {'1': '_route_attempt_count'},
    {'1': '_route_success_count'},
    {'1': '_protect_rejected_count'},
    {'1': '_bind_failure_count'},
    {'1': '_stale_lease_rejected_count'},
    {'1': '_invalid_fd_rejected_count'},
  ],
};

/// Descriptor for `AndroidVpnExactRouteDiagnostics`. Decode as a `google.protobuf.DescriptorProto`.
final $typed_data.Uint8List androidVpnExactRouteDiagnosticsDescriptor = $convert.base64Decode(
    'Ch9BbmRyb2lkVnBuRXhhY3RSb3V0ZURpYWdub3N0aWNzEjIKEnNlcnZpY2VfZ2VuZXJhdGlvbh'
    'gBIAEoBEgAUhFzZXJ2aWNlR2VuZXJhdGlvbogBARIqCg50dW5fZ2VuZXJhdGlvbhgCIAEoBEgB'
    'Ug10dW5HZW5lcmF0aW9uiAEBEjIKEm1vbml0b3JfZ2VuZXJhdGlvbhgDIAEoBEgCUhFtb25pdG'
    '9yR2VuZXJhdGlvbogBARJBChp0cmFuc2FjdGlvbl9zdGF0ZV9yZXZpc2lvbhgEIAEoBEgDUhh0'
    'cmFuc2FjdGlvblN0YXRlUmV2aXNpb26IAQESLgoQbmV0d29ya19yZXZpc2lvbhgFIAEoBEgEUg'
    '9uZXR3b3JrUmV2aXNpb26IAQESLAoPY29tbWl0X3JldmlzaW9uGAYgASgESAVSDmNvbW1pdFJl'
    'dmlzaW9uiAEBEjcKFXJvdXRlX2dhdGVfZ2VuZXJhdGlvbhgHIAEoBEgGUhNyb3V0ZUdhdGVHZW'
    '5lcmF0aW9uiAEBEioKDm5ldHdvcmtfaGFuZGxlGAggASgESAdSDW5ldHdvcmtIYW5kbGWIAQES'
    'HwoLZG5zX3NlcnZlcnMYCSADKAlSCmRuc1NlcnZlcnMSHQoHcnVubmluZxgKIAEoCEgIUgdydW'
    '5uaW5niAEBEhkKBXJlYWR5GAsgASgISAlSBXJlYWR5iAEBEiwKD2NsZWFudXBfcGVuZGluZxgM'
    'IAEoCEgKUg5jbGVhbnVwUGVuZGluZ4gBARIwChFjb29yZGluYXRvcl9waGFzZRgNIAEoCUgLUh'
    'Bjb29yZGluYXRvclBoYXNliAEBEigKDWZhaWx1cmVfc3RhZ2UYDiABKAlIDFIMZmFpbHVyZVN0'
    'YWdliAEBEiYKDGZhaWx1cmVfa2luZBgPIAEoCUgNUgtmYWlsdXJlS2luZIgBARIqCg5mYWlsdX'
    'JlX2RldGFpbBgQIAEoCUgOUg1mYWlsdXJlRGV0YWlsiAEBEjIKEnNlc3Npb25fZ2VuZXJhdGlv'
    'bhgRIAEoBEgPUhFzZXNzaW9uR2VuZXJhdGlvbogBARIuChBzZXNzaW9uX3JldmlzaW9uGBIgAS'
    'gESBBSD3Nlc3Npb25SZXZpc2lvbogBARI5ChZleGFjdF9vd25lcl9jb25zaXN0ZW50GBMgASgI'
    'SBFSFGV4YWN0T3duZXJDb25zaXN0ZW50iAEBEkoKH2V4YWN0X3R1bl9nZW5lcmF0aW9uX2Nvbn'
    'Npc3RlbnQYFCABKAhIElIcZXhhY3RUdW5HZW5lcmF0aW9uQ29uc2lzdGVudIgBARJBChpyZWFk'
    'eV9pbnZhcmlhbnRzX3NhdGlzZmllZBgVIAEoCEgTUhhyZWFkeUludmFyaWFudHNTYXRpc2ZpZW'
    'SIAQESMwoTcm91dGVfYXR0ZW1wdF9jb3VudBgWIAEoBEgUUhFyb3V0ZUF0dGVtcHRDb3VudIgB'
    'ARIzChNyb3V0ZV9zdWNjZXNzX2NvdW50GBcgASgESBVSEXJvdXRlU3VjY2Vzc0NvdW50iAEBEj'
    'kKFnByb3RlY3RfcmVqZWN0ZWRfY291bnQYGCABKARIFlIUcHJvdGVjdFJlamVjdGVkQ291bnSI'
    'AQESMQoSYmluZF9mYWlsdXJlX2NvdW50GBkgASgESBdSEGJpbmRGYWlsdXJlQ291bnSIAQESQA'
    'oac3RhbGVfbGVhc2VfcmVqZWN0ZWRfY291bnQYGiABKARIGFIXc3RhbGVMZWFzZVJlamVjdGVk'
    'Q291bnSIAQESPgoZaW52YWxpZF9mZF9yZWplY3RlZF9jb3VudBgbIAEoBEgZUhZpbnZhbGlkRm'
    'RSZWplY3RlZENvdW50iAEBQhUKE19zZXJ2aWNlX2dlbmVyYXRpb25CEQoPX3R1bl9nZW5lcmF0'
    'aW9uQhUKE19tb25pdG9yX2dlbmVyYXRpb25CHQobX3RyYW5zYWN0aW9uX3N0YXRlX3JldmlzaW'
    '9uQhMKEV9uZXR3b3JrX3JldmlzaW9uQhIKEF9jb21taXRfcmV2aXNpb25CGAoWX3JvdXRlX2dh'
    'dGVfZ2VuZXJhdGlvbkIRCg9fbmV0d29ya19oYW5kbGVCCgoIX3J1bm5pbmdCCAoGX3JlYWR5Qh'
    'IKEF9jbGVhbnVwX3BlbmRpbmdCFAoSX2Nvb3JkaW5hdG9yX3BoYXNlQhAKDl9mYWlsdXJlX3N0'
    'YWdlQg8KDV9mYWlsdXJlX2tpbmRCEQoPX2ZhaWx1cmVfZGV0YWlsQhUKE19zZXNzaW9uX2dlbm'
    'VyYXRpb25CEwoRX3Nlc3Npb25fcmV2aXNpb25CGQoXX2V4YWN0X293bmVyX2NvbnNpc3RlbnRC'
    'IgogX2V4YWN0X3R1bl9nZW5lcmF0aW9uX2NvbnNpc3RlbnRCHQobX3JlYWR5X2ludmFyaWFudH'
    'Nfc2F0aXNmaWVkQhYKFF9yb3V0ZV9hdHRlbXB0X2NvdW50QhYKFF9yb3V0ZV9zdWNjZXNzX2Nv'
    'dW50QhkKF19wcm90ZWN0X3JlamVjdGVkX2NvdW50QhUKE19iaW5kX2ZhaWx1cmVfY291bnRCHQ'
    'obX3N0YWxlX2xlYXNlX3JlamVjdGVkX2NvdW50QhwKGl9pbnZhbGlkX2ZkX3JlamVjdGVkX2Nv'
    'dW50');

@$core.Deprecated('Use androidVpnServiceDiagnosticsBindingDescriptor instead')
const AndroidVpnServiceDiagnosticsBinding$json = {
  '1': 'AndroidVpnServiceDiagnosticsBinding',
  '2': [
    {'1': 'service_present', '3': 1, '4': 1, '5': 8, '10': 'servicePresent'},
    {
      '1': 'service_generation',
      '3': 2,
      '4': 1,
      '5': 4,
      '9': 0,
      '10': 'serviceGeneration',
      '17': true
    },
    {
      '1': 'tunnel_session',
      '3': 3,
      '4': 1,
      '5': 11,
      '6': '.netpilot.v1.TunnelSessionCursor',
      '10': 'tunnelSession'
    },
    {
      '1': 'resource_revision',
      '3': 4,
      '4': 1,
      '5': 4,
      '9': 1,
      '10': 'resourceRevision',
      '17': true
    },
    {
      '1': 'resource_route_atomic',
      '3': 5,
      '4': 1,
      '5': 8,
      '10': 'resourceRouteAtomic'
    },
    {
      '1': 'captured_unix_ms',
      '3': 6,
      '4': 1,
      '5': 3,
      '9': 2,
      '10': 'capturedUnixMs',
      '17': true
    },
  ],
  '8': [
    {'1': '_service_generation'},
    {'1': '_resource_revision'},
    {'1': '_captured_unix_ms'},
  ],
};

/// Descriptor for `AndroidVpnServiceDiagnosticsBinding`. Decode as a `google.protobuf.DescriptorProto`.
final $typed_data.Uint8List androidVpnServiceDiagnosticsBindingDescriptor = $convert.base64Decode(
    'CiNBbmRyb2lkVnBuU2VydmljZURpYWdub3N0aWNzQmluZGluZxInCg9zZXJ2aWNlX3ByZXNlbn'
    'QYASABKAhSDnNlcnZpY2VQcmVzZW50EjIKEnNlcnZpY2VfZ2VuZXJhdGlvbhgCIAEoBEgAUhFz'
    'ZXJ2aWNlR2VuZXJhdGlvbogBARJHCg50dW5uZWxfc2Vzc2lvbhgDIAEoCzIgLm5ldHBpbG90Ln'
    'YxLlR1bm5lbFNlc3Npb25DdXJzb3JSDXR1bm5lbFNlc3Npb24SMAoRcmVzb3VyY2VfcmV2aXNp'
    'b24YBCABKARIAVIQcmVzb3VyY2VSZXZpc2lvbogBARIyChVyZXNvdXJjZV9yb3V0ZV9hdG9taW'
    'MYBSABKAhSE3Jlc291cmNlUm91dGVBdG9taWMSLQoQY2FwdHVyZWRfdW5peF9tcxgGIAEoA0gC'
    'Ug5jYXB0dXJlZFVuaXhNc4gBAUIVChNfc2VydmljZV9nZW5lcmF0aW9uQhQKEl9yZXNvdXJjZV'
    '9yZXZpc2lvbkITChFfY2FwdHVyZWRfdW5peF9tcw==');

@$core.Deprecated('Use androidVpnDataPlaneDiagnosticsDescriptor instead')
const AndroidVpnDataPlaneDiagnostics$json = {
  '1': 'AndroidVpnDataPlaneDiagnostics',
  '2': [
    {
      '1': 'resource_revision',
      '3': 1,
      '4': 1,
      '5': 4,
      '9': 0,
      '10': 'resourceRevision',
      '17': true
    },
    {
      '1': 'tun_open',
      '3': 2,
      '4': 1,
      '5': 8,
      '9': 1,
      '10': 'tunOpen',
      '17': true
    },
    {
      '1': 'network_monitor_running',
      '3': 3,
      '4': 1,
      '5': 8,
      '9': 2,
      '10': 'networkMonitorRunning',
      '17': true
    },
    {
      '1': 'network_ready',
      '3': 4,
      '4': 1,
      '5': 8,
      '9': 3,
      '10': 'networkReady',
      '17': true
    },
    {
      '1': 'established_vpn_underlay_applied',
      '3': 5,
      '4': 1,
      '5': 8,
      '9': 4,
      '10': 'establishedVpnUnderlayApplied',
      '17': true
    },
    {
      '1': 'system_dns_published',
      '3': 6,
      '4': 1,
      '5': 8,
      '9': 5,
      '10': 'systemDnsPublished',
      '17': true
    },
    {
      '1': 'last_accepted_network_revision',
      '3': 7,
      '4': 1,
      '5': 4,
      '9': 6,
      '10': 'lastAcceptedNetworkRevision',
      '17': true
    },
    {
      '1': 'published_system_dns_servers',
      '3': 8,
      '4': 3,
      '5': 9,
      '10': 'publishedSystemDnsServers'
    },
    {
      '1': 'socket_protector_attached',
      '3': 9,
      '4': 1,
      '5': 8,
      '9': 7,
      '10': 'socketProtectorAttached',
      '17': true
    },
    {
      '1': 'socket_protector_generation',
      '3': 10,
      '4': 1,
      '5': 4,
      '9': 8,
      '10': 'socketProtectorGeneration',
      '17': true
    },
    {
      '1': 'protect_attempt_count',
      '3': 11,
      '4': 1,
      '5': 4,
      '9': 9,
      '10': 'protectAttemptCount',
      '17': true
    },
    {
      '1': 'protect_success_count',
      '3': 12,
      '4': 1,
      '5': 4,
      '9': 10,
      '10': 'protectSuccessCount',
      '17': true
    },
    {
      '1': 'protect_failure_count',
      '3': 13,
      '4': 1,
      '5': 4,
      '9': 11,
      '10': 'protectFailureCount',
      '17': true
    },
    {
      '1': 'protect_without_owner_count',
      '3': 14,
      '4': 1,
      '5': 4,
      '9': 12,
      '10': 'protectWithoutOwnerCount',
      '17': true
    },
    {
      '1': 'owning_app_routed_inside_vpn',
      '3': 15,
      '4': 1,
      '5': 8,
      '9': 13,
      '10': 'owningAppRoutedInsideVpn',
      '17': true
    },
    {
      '1': 'exact_physical_route',
      '3': 16,
      '4': 1,
      '5': 11,
      '6': '.netpilot.v1.AndroidVpnExactRouteDiagnostics',
      '9': 14,
      '10': 'exactPhysicalRoute',
      '17': true
    },
    {
      '1': 'service_binding',
      '3': 17,
      '4': 1,
      '5': 11,
      '6': '.netpilot.v1.AndroidVpnServiceDiagnosticsBinding',
      '10': 'serviceBinding'
    },
  ],
  '8': [
    {'1': '_resource_revision'},
    {'1': '_tun_open'},
    {'1': '_network_monitor_running'},
    {'1': '_network_ready'},
    {'1': '_established_vpn_underlay_applied'},
    {'1': '_system_dns_published'},
    {'1': '_last_accepted_network_revision'},
    {'1': '_socket_protector_attached'},
    {'1': '_socket_protector_generation'},
    {'1': '_protect_attempt_count'},
    {'1': '_protect_success_count'},
    {'1': '_protect_failure_count'},
    {'1': '_protect_without_owner_count'},
    {'1': '_owning_app_routed_inside_vpn'},
    {'1': '_exact_physical_route'},
  ],
};

/// Descriptor for `AndroidVpnDataPlaneDiagnostics`. Decode as a `google.protobuf.DescriptorProto`.
final $typed_data.Uint8List androidVpnDataPlaneDiagnosticsDescriptor = $convert.base64Decode(
    'Ch5BbmRyb2lkVnBuRGF0YVBsYW5lRGlhZ25vc3RpY3MSMAoRcmVzb3VyY2VfcmV2aXNpb24YAS'
    'ABKARIAFIQcmVzb3VyY2VSZXZpc2lvbogBARIeCgh0dW5fb3BlbhgCIAEoCEgBUgd0dW5PcGVu'
    'iAEBEjsKF25ldHdvcmtfbW9uaXRvcl9ydW5uaW5nGAMgASgISAJSFW5ldHdvcmtNb25pdG9yUn'
    'VubmluZ4gBARIoCg1uZXR3b3JrX3JlYWR5GAQgASgISANSDG5ldHdvcmtSZWFkeYgBARJMCiBl'
    'c3RhYmxpc2hlZF92cG5fdW5kZXJsYXlfYXBwbGllZBgFIAEoCEgEUh1lc3RhYmxpc2hlZFZwbl'
    'VuZGVybGF5QXBwbGllZIgBARI1ChRzeXN0ZW1fZG5zX3B1Ymxpc2hlZBgGIAEoCEgFUhJzeXN0'
    'ZW1EbnNQdWJsaXNoZWSIAQESSAoebGFzdF9hY2NlcHRlZF9uZXR3b3JrX3JldmlzaW9uGAcgAS'
    'gESAZSG2xhc3RBY2NlcHRlZE5ldHdvcmtSZXZpc2lvbogBARI/ChxwdWJsaXNoZWRfc3lzdGVt'
    'X2Ruc19zZXJ2ZXJzGAggAygJUhlwdWJsaXNoZWRTeXN0ZW1EbnNTZXJ2ZXJzEj8KGXNvY2tldF'
    '9wcm90ZWN0b3JfYXR0YWNoZWQYCSABKAhIB1IXc29ja2V0UHJvdGVjdG9yQXR0YWNoZWSIAQES'
    'Qwobc29ja2V0X3Byb3RlY3Rvcl9nZW5lcmF0aW9uGAogASgESAhSGXNvY2tldFByb3RlY3Rvck'
    'dlbmVyYXRpb26IAQESNwoVcHJvdGVjdF9hdHRlbXB0X2NvdW50GAsgASgESAlSE3Byb3RlY3RB'
    'dHRlbXB0Q291bnSIAQESNwoVcHJvdGVjdF9zdWNjZXNzX2NvdW50GAwgASgESApSE3Byb3RlY3'
    'RTdWNjZXNzQ291bnSIAQESNwoVcHJvdGVjdF9mYWlsdXJlX2NvdW50GA0gASgESAtSE3Byb3Rl'
    'Y3RGYWlsdXJlQ291bnSIAQESQgobcHJvdGVjdF93aXRob3V0X293bmVyX2NvdW50GA4gASgESA'
    'xSGHByb3RlY3RXaXRob3V0T3duZXJDb3VudIgBARJDChxvd25pbmdfYXBwX3JvdXRlZF9pbnNp'
    'ZGVfdnBuGA8gASgISA1SGG93bmluZ0FwcFJvdXRlZEluc2lkZVZwbogBARJjChRleGFjdF9waH'
    'lzaWNhbF9yb3V0ZRgQIAEoCzIsLm5ldHBpbG90LnYxLkFuZHJvaWRWcG5FeGFjdFJvdXRlRGlh'
    'Z25vc3RpY3NIDlISZXhhY3RQaHlzaWNhbFJvdXRliAEBElkKD3NlcnZpY2VfYmluZGluZxgRIA'
    'EoCzIwLm5ldHBpbG90LnYxLkFuZHJvaWRWcG5TZXJ2aWNlRGlhZ25vc3RpY3NCaW5kaW5nUg5z'
    'ZXJ2aWNlQmluZGluZ0IUChJfcmVzb3VyY2VfcmV2aXNpb25CCwoJX3R1bl9vcGVuQhoKGF9uZX'
    'R3b3JrX21vbml0b3JfcnVubmluZ0IQCg5fbmV0d29ya19yZWFkeUIjCiFfZXN0YWJsaXNoZWRf'
    'dnBuX3VuZGVybGF5X2FwcGxpZWRCFwoVX3N5c3RlbV9kbnNfcHVibGlzaGVkQiEKH19sYXN0X2'
    'FjY2VwdGVkX25ldHdvcmtfcmV2aXNpb25CHAoaX3NvY2tldF9wcm90ZWN0b3JfYXR0YWNoZWRC'
    'HgocX3NvY2tldF9wcm90ZWN0b3JfZ2VuZXJhdGlvbkIYChZfcHJvdGVjdF9hdHRlbXB0X2NvdW'
    '50QhgKFl9wcm90ZWN0X3N1Y2Nlc3NfY291bnRCGAoWX3Byb3RlY3RfZmFpbHVyZV9jb3VudEIe'
    'ChxfcHJvdGVjdF93aXRob3V0X293bmVyX2NvdW50Qh8KHV9vd25pbmdfYXBwX3JvdXRlZF9pbn'
    'NpZGVfdnBuQhcKFV9leGFjdF9waHlzaWNhbF9yb3V0ZQ==');

@$core.Deprecated('Use androidHostDiagnosticsDescriptor instead')
const AndroidHostDiagnostics$json = {
  '1': 'AndroidHostDiagnostics',
  '2': [
    {
      '1': 'os',
      '3': 1,
      '4': 1,
      '5': 11,
      '6': '.netpilot.v1.AndroidOsDiagnostics',
      '10': 'os'
    },
    {
      '1': 'device',
      '3': 2,
      '4': 1,
      '5': 11,
      '6': '.netpilot.v1.AndroidDeviceDiagnostics',
      '10': 'device'
    },
    {
      '1': 'battery_optimization',
      '3': 3,
      '4': 1,
      '5': 14,
      '6': '.netpilot.v1.AndroidBatteryOptimizationState',
      '9': 0,
      '10': 'batteryOptimization',
      '17': true
    },
    {
      '1': 'main_looper',
      '3': 4,
      '4': 1,
      '5': 11,
      '6': '.netpilot.v1.AndroidMainLooperDiagnostics',
      '10': 'mainLooper'
    },
    {
      '1': 'native_input',
      '3': 5,
      '4': 1,
      '5': 11,
      '6': '.netpilot.v1.PointerInputDiagnostics',
      '10': 'nativeInput'
    },
    {
      '1': 'previous_native_input',
      '3': 6,
      '4': 1,
      '5': 11,
      '6': '.netpilot.v1.PointerInputDiagnostics',
      '10': 'previousNativeInput'
    },
    {
      '1': 'recent_application_exits',
      '3': 7,
      '4': 3,
      '5': 11,
      '6': '.netpilot.v1.AndroidApplicationExitInfo',
      '10': 'recentApplicationExits'
    },
    {
      '1': 'vpn_data_plane',
      '3': 8,
      '4': 1,
      '5': 11,
      '6': '.netpilot.v1.AndroidVpnDataPlaneDiagnostics',
      '10': 'vpnDataPlane'
    },
  ],
  '8': [
    {'1': '_battery_optimization'},
  ],
};

/// Descriptor for `AndroidHostDiagnostics`. Decode as a `google.protobuf.DescriptorProto`.
final $typed_data.Uint8List androidHostDiagnosticsDescriptor = $convert.base64Decode(
    'ChZBbmRyb2lkSG9zdERpYWdub3N0aWNzEjEKAm9zGAEgASgLMiEubmV0cGlsb3QudjEuQW5kcm'
    '9pZE9zRGlhZ25vc3RpY3NSAm9zEj0KBmRldmljZRgCIAEoCzIlLm5ldHBpbG90LnYxLkFuZHJv'
    'aWREZXZpY2VEaWFnbm9zdGljc1IGZGV2aWNlEmQKFGJhdHRlcnlfb3B0aW1pemF0aW9uGAMgAS'
    'gOMiwubmV0cGlsb3QudjEuQW5kcm9pZEJhdHRlcnlPcHRpbWl6YXRpb25TdGF0ZUgAUhNiYXR0'
    'ZXJ5T3B0aW1pemF0aW9uiAEBEkoKC21haW5fbG9vcGVyGAQgASgLMikubmV0cGlsb3QudjEuQW'
    '5kcm9pZE1haW5Mb29wZXJEaWFnbm9zdGljc1IKbWFpbkxvb3BlchJHCgxuYXRpdmVfaW5wdXQY'
    'BSABKAsyJC5uZXRwaWxvdC52MS5Qb2ludGVySW5wdXREaWFnbm9zdGljc1ILbmF0aXZlSW5wdX'
    'QSWAoVcHJldmlvdXNfbmF0aXZlX2lucHV0GAYgASgLMiQubmV0cGlsb3QudjEuUG9pbnRlcklu'
    'cHV0RGlhZ25vc3RpY3NSE3ByZXZpb3VzTmF0aXZlSW5wdXQSYQoYcmVjZW50X2FwcGxpY2F0aW'
    '9uX2V4aXRzGAcgAygLMicubmV0cGlsb3QudjEuQW5kcm9pZEFwcGxpY2F0aW9uRXhpdEluZm9S'
    'FnJlY2VudEFwcGxpY2F0aW9uRXhpdHMSUQoOdnBuX2RhdGFfcGxhbmUYCCABKAsyKy5uZXRwaW'
    'xvdC52MS5BbmRyb2lkVnBuRGF0YVBsYW5lRGlhZ25vc3RpY3NSDHZwbkRhdGFQbGFuZUIXChVf'
    'YmF0dGVyeV9vcHRpbWl6YXRpb24=');

@$core.Deprecated('Use hostDiagnosticCollectionIssueDescriptor instead')
const HostDiagnosticCollectionIssue$json = {
  '1': 'HostDiagnosticCollectionIssue',
  '2': [
    {
      '1': 'section',
      '3': 1,
      '4': 1,
      '5': 14,
      '6': '.netpilot.v1.HostDiagnosticSection',
      '10': 'section'
    },
    {
      '1': 'code',
      '3': 2,
      '4': 1,
      '5': 14,
      '6': '.netpilot.v1.ErrorCode',
      '10': 'code'
    },
    {'1': 'message', '3': 3, '4': 1, '5': 9, '10': 'message'},
    {'1': 'retryable', '3': 4, '4': 1, '5': 8, '10': 'retryable'},
  ],
};

/// Descriptor for `HostDiagnosticCollectionIssue`. Decode as a `google.protobuf.DescriptorProto`.
final $typed_data.Uint8List hostDiagnosticCollectionIssueDescriptor = $convert.base64Decode(
    'Ch1Ib3N0RGlhZ25vc3RpY0NvbGxlY3Rpb25Jc3N1ZRI8CgdzZWN0aW9uGAEgASgOMiIubmV0cG'
    'lsb3QudjEuSG9zdERpYWdub3N0aWNTZWN0aW9uUgdzZWN0aW9uEioKBGNvZGUYAiABKA4yFi5u'
    'ZXRwaWxvdC52MS5FcnJvckNvZGVSBGNvZGUSGAoHbWVzc2FnZRgDIAEoCVIHbWVzc2FnZRIcCg'
    'lyZXRyeWFibGUYBCABKAhSCXJldHJ5YWJsZQ==');

@$core.Deprecated('Use hostDiagnosticsSnapshotDescriptor instead')
const HostDiagnosticsSnapshot$json = {
  '1': 'HostDiagnosticsSnapshot',
  '2': [
    {
      '1': 'app',
      '3': 1,
      '4': 1,
      '5': 11,
      '6': '.netpilot.v1.HostApplicationDiagnostics',
      '10': 'app'
    },
    {
      '1': 'ui',
      '3': 2,
      '4': 1,
      '5': 11,
      '6': '.netpilot.v1.UiHostDiagnostics',
      '10': 'ui'
    },
    {
      '1': 'observed_unix_ms',
      '3': 3,
      '4': 1,
      '5': 3,
      '9': 1,
      '10': 'observedUnixMs',
      '17': true
    },
    {
      '1': 'collection_issues',
      '3': 4,
      '4': 3,
      '5': 11,
      '6': '.netpilot.v1.HostDiagnosticCollectionIssue',
      '10': 'collectionIssues'
    },
    {
      '1': 'android',
      '3': 10,
      '4': 1,
      '5': 11,
      '6': '.netpilot.v1.AndroidHostDiagnostics',
      '9': 0,
      '10': 'android'
    },
  ],
  '8': [
    {'1': 'platform'},
    {'1': '_observed_unix_ms'},
  ],
};

/// Descriptor for `HostDiagnosticsSnapshot`. Decode as a `google.protobuf.DescriptorProto`.
final $typed_data.Uint8List hostDiagnosticsSnapshotDescriptor = $convert.base64Decode(
    'ChdIb3N0RGlhZ25vc3RpY3NTbmFwc2hvdBI5CgNhcHAYASABKAsyJy5uZXRwaWxvdC52MS5Ib3'
    'N0QXBwbGljYXRpb25EaWFnbm9zdGljc1IDYXBwEi4KAnVpGAIgASgLMh4ubmV0cGlsb3QudjEu'
    'VWlIb3N0RGlhZ25vc3RpY3NSAnVpEi0KEG9ic2VydmVkX3VuaXhfbXMYAyABKANIAVIOb2JzZX'
    'J2ZWRVbml4TXOIAQESVwoRY29sbGVjdGlvbl9pc3N1ZXMYBCADKAsyKi5uZXRwaWxvdC52MS5I'
    'b3N0RGlhZ25vc3RpY0NvbGxlY3Rpb25Jc3N1ZVIQY29sbGVjdGlvbklzc3VlcxI/CgdhbmRyb2'
    'lkGAogASgLMiMubmV0cGlsb3QudjEuQW5kcm9pZEhvc3REaWFnbm9zdGljc0gAUgdhbmRyb2lk'
    'QgoKCHBsYXRmb3JtQhMKEV9vYnNlcnZlZF91bml4X21z');

@$core.Deprecated('Use hostDiagnosticsRequestDescriptor instead')
const HostDiagnosticsRequest$json = {
  '1': 'HostDiagnosticsRequest',
};

/// Descriptor for `HostDiagnosticsRequest`. Decode as a `google.protobuf.DescriptorProto`.
final $typed_data.Uint8List hostDiagnosticsRequestDescriptor =
    $convert.base64Decode('ChZIb3N0RGlhZ25vc3RpY3NSZXF1ZXN0');

@$core.Deprecated('Use hostDiagnosticsResponseDescriptor instead')
const HostDiagnosticsResponse$json = {
  '1': 'HostDiagnosticsResponse',
  '2': [
    {
      '1': 'diagnostics',
      '3': 1,
      '4': 1,
      '5': 11,
      '6': '.netpilot.v1.HostDiagnosticsSnapshot',
      '10': 'diagnostics'
    },
  ],
};

/// Descriptor for `HostDiagnosticsResponse`. Decode as a `google.protobuf.DescriptorProto`.
final $typed_data.Uint8List hostDiagnosticsResponseDescriptor =
    $convert.base64Decode(
        'ChdIb3N0RGlhZ25vc3RpY3NSZXNwb25zZRJGCgtkaWFnbm9zdGljcxgBIAEoCzIkLm5ldHBpbG'
        '90LnYxLkhvc3REaWFnbm9zdGljc1NuYXBzaG90UgtkaWFnbm9zdGljcw==');

@$core.Deprecated('Use loadUiPreferencesRequestDescriptor instead')
const LoadUiPreferencesRequest$json = {
  '1': 'LoadUiPreferencesRequest',
};

/// Descriptor for `LoadUiPreferencesRequest`. Decode as a `google.protobuf.DescriptorProto`.
final $typed_data.Uint8List loadUiPreferencesRequestDescriptor =
    $convert.base64Decode('ChhMb2FkVWlQcmVmZXJlbmNlc1JlcXVlc3Q=');

@$core.Deprecated('Use uiPreferencesDescriptor instead')
const UiPreferences$json = {
  '1': 'UiPreferences',
  '2': [
    {'1': 'language_tag', '3': 1, '4': 1, '5': 9, '10': 'languageTag'},
    {
      '1': 'smart_routing',
      '3': 2,
      '4': 1,
      '5': 8,
      '9': 0,
      '10': 'smartRouting',
      '17': true
    },
    {'1': 'generation', '3': 3, '4': 1, '5': 4, '10': 'generation'},
    {
      '1': 'experience_mode',
      '3': 4,
      '4': 1,
      '5': 14,
      '6': '.netpilot.v1.ExperienceMode',
      '10': 'experienceMode'
    },
    {
      '1': 'quick_settings_hint_acknowledged',
      '3': 5,
      '4': 1,
      '5': 8,
      '9': 1,
      '10': 'quickSettingsHintAcknowledged',
      '17': true
    },
    {
      '1': 'profile_introduction_sha256',
      '3': 6,
      '4': 1,
      '5': 9,
      '9': 2,
      '10': 'profileIntroductionSha256',
      '17': true
    },
  ],
  '8': [
    {'1': '_smart_routing'},
    {'1': '_quick_settings_hint_acknowledged'},
    {'1': '_profile_introduction_sha256'},
  ],
};

/// Descriptor for `UiPreferences`. Decode as a `google.protobuf.DescriptorProto`.
final $typed_data.Uint8List uiPreferencesDescriptor = $convert.base64Decode(
    'Cg1VaVByZWZlcmVuY2VzEiEKDGxhbmd1YWdlX3RhZxgBIAEoCVILbGFuZ3VhZ2VUYWcSKAoNc2'
    '1hcnRfcm91dGluZxgCIAEoCEgAUgxzbWFydFJvdXRpbmeIAQESHgoKZ2VuZXJhdGlvbhgDIAEo'
    'BFIKZ2VuZXJhdGlvbhJECg9leHBlcmllbmNlX21vZGUYBCABKA4yGy5uZXRwaWxvdC52MS5FeH'
    'BlcmllbmNlTW9kZVIOZXhwZXJpZW5jZU1vZGUSTAogcXVpY2tfc2V0dGluZ3NfaGludF9hY2tu'
    'b3dsZWRnZWQYBSABKAhIAVIdcXVpY2tTZXR0aW5nc0hpbnRBY2tub3dsZWRnZWSIAQESQwobcH'
    'JvZmlsZV9pbnRyb2R1Y3Rpb25fc2hhMjU2GAYgASgJSAJSGXByb2ZpbGVJbnRyb2R1Y3Rpb25T'
    'aGEyNTaIAQFCEAoOX3NtYXJ0X3JvdXRpbmdCIwohX3F1aWNrX3NldHRpbmdzX2hpbnRfYWNrbm'
    '93bGVkZ2VkQh4KHF9wcm9maWxlX2ludHJvZHVjdGlvbl9zaGEyNTY=');

@$core.Deprecated('Use loadUiPreferencesResponseDescriptor instead')
const LoadUiPreferencesResponse$json = {
  '1': 'LoadUiPreferencesResponse',
  '2': [
    {
      '1': 'preferences',
      '3': 1,
      '4': 1,
      '5': 11,
      '6': '.netpilot.v1.UiPreferences',
      '10': 'preferences'
    },
  ],
};

/// Descriptor for `LoadUiPreferencesResponse`. Decode as a `google.protobuf.DescriptorProto`.
final $typed_data.Uint8List loadUiPreferencesResponseDescriptor =
    $convert.base64Decode(
        'ChlMb2FkVWlQcmVmZXJlbmNlc1Jlc3BvbnNlEjwKC3ByZWZlcmVuY2VzGAEgASgLMhoubmV0cG'
        'lsb3QudjEuVWlQcmVmZXJlbmNlc1ILcHJlZmVyZW5jZXM=');

@$core.Deprecated('Use hostCommandReceiptDescriptor instead')
const HostCommandReceipt$json = {
  '1': 'HostCommandReceipt',
  '2': [
    {
      '1': 'ref',
      '3': 1,
      '4': 1,
      '5': 11,
      '6': '.netpilot.v1.MutationRef',
      '10': 'ref'
    },
    {
      '1': 'state',
      '3': 2,
      '4': 1,
      '5': 14,
      '6': '.netpilot.v1.MutationState',
      '10': 'state'
    },
    {
      '1': 'phase',
      '3': 3,
      '4': 1,
      '5': 14,
      '6': '.netpilot.v1.HostCommandPhase',
      '10': 'phase'
    },
    {'1': 'replayed', '3': 4, '4': 1, '5': 8, '10': 'replayed'},
    {
      '1': 'tunnel_session',
      '3': 5,
      '4': 1,
      '5': 11,
      '6': '.netpilot.v1.TunnelSessionCursor',
      '10': 'tunnelSession'
    },
    {'1': 'updated_unix_ms', '3': 6, '4': 1, '5': 3, '10': 'updatedUnixMs'},
    {'1': 'terminal_unix_ms', '3': 7, '4': 1, '5': 3, '10': 'terminalUnixMs'},
    {
      '1': 'terminal_error',
      '3': 8,
      '4': 1,
      '5': 11,
      '6': '.netpilot.v1.StructuredError',
      '10': 'terminalError'
    },
    {
      '1': 'host_state_version',
      '3': 9,
      '4': 1,
      '5': 11,
      '6': '.netpilot.v1.HostStateVersion',
      '10': 'hostStateVersion'
    },
  ],
};

/// Descriptor for `HostCommandReceipt`. Decode as a `google.protobuf.DescriptorProto`.
final $typed_data.Uint8List hostCommandReceiptDescriptor = $convert.base64Decode(
    'ChJIb3N0Q29tbWFuZFJlY2VpcHQSKgoDcmVmGAEgASgLMhgubmV0cGlsb3QudjEuTXV0YXRpb2'
    '5SZWZSA3JlZhIwCgVzdGF0ZRgCIAEoDjIaLm5ldHBpbG90LnYxLk11dGF0aW9uU3RhdGVSBXN0'
    'YXRlEjMKBXBoYXNlGAMgASgOMh0ubmV0cGlsb3QudjEuSG9zdENvbW1hbmRQaGFzZVIFcGhhc2'
    'USGgoIcmVwbGF5ZWQYBCABKAhSCHJlcGxheWVkEkcKDnR1bm5lbF9zZXNzaW9uGAUgASgLMiAu'
    'bmV0cGlsb3QudjEuVHVubmVsU2Vzc2lvbkN1cnNvclINdHVubmVsU2Vzc2lvbhImCg91cGRhdG'
    'VkX3VuaXhfbXMYBiABKANSDXVwZGF0ZWRVbml4TXMSKAoQdGVybWluYWxfdW5peF9tcxgHIAEo'
    'A1IOdGVybWluYWxVbml4TXMSQwoOdGVybWluYWxfZXJyb3IYCCABKAsyHC5uZXRwaWxvdC52MS'
    '5TdHJ1Y3R1cmVkRXJyb3JSDXRlcm1pbmFsRXJyb3ISSwoSaG9zdF9zdGF0ZV92ZXJzaW9uGAkg'
    'ASgLMh0ubmV0cGlsb3QudjEuSG9zdFN0YXRlVmVyc2lvblIQaG9zdFN0YXRlVmVyc2lvbg==');

@$core.Deprecated('Use updateUiPreferencesRequestDescriptor instead')
const UpdateUiPreferencesRequest$json = {
  '1': 'UpdateUiPreferencesRequest',
  '2': [
    {
      '1': 'expected_generation',
      '3': 1,
      '4': 1,
      '5': 4,
      '10': 'expectedGeneration'
    },
    {
      '1': 'language_tag',
      '3': 2,
      '4': 1,
      '5': 9,
      '9': 0,
      '10': 'languageTag',
      '17': true
    },
    {
      '1': 'expected_host_state_version',
      '3': 3,
      '4': 1,
      '5': 11,
      '6': '.netpilot.v1.HostStateVersion',
      '10': 'expectedHostStateVersion'
    },
    {
      '1': 'experience_mode',
      '3': 4,
      '4': 1,
      '5': 14,
      '6': '.netpilot.v1.ExperienceMode',
      '10': 'experienceMode'
    },
    {
      '1': 'quick_settings_hint_acknowledged',
      '3': 5,
      '4': 1,
      '5': 8,
      '9': 1,
      '10': 'quickSettingsHintAcknowledged',
      '17': true
    },
    {
      '1': 'profile_introduction_sha256',
      '3': 6,
      '4': 1,
      '5': 9,
      '9': 2,
      '10': 'profileIntroductionSha256',
      '17': true
    },
  ],
  '8': [
    {'1': '_language_tag'},
    {'1': '_quick_settings_hint_acknowledged'},
    {'1': '_profile_introduction_sha256'},
  ],
};

/// Descriptor for `UpdateUiPreferencesRequest`. Decode as a `google.protobuf.DescriptorProto`.
final $typed_data.Uint8List updateUiPreferencesRequestDescriptor = $convert.base64Decode(
    'ChpVcGRhdGVVaVByZWZlcmVuY2VzUmVxdWVzdBIvChNleHBlY3RlZF9nZW5lcmF0aW9uGAEgAS'
    'gEUhJleHBlY3RlZEdlbmVyYXRpb24SJgoMbGFuZ3VhZ2VfdGFnGAIgASgJSABSC2xhbmd1YWdl'
    'VGFniAEBElwKG2V4cGVjdGVkX2hvc3Rfc3RhdGVfdmVyc2lvbhgDIAEoCzIdLm5ldHBpbG90Ln'
    'YxLkhvc3RTdGF0ZVZlcnNpb25SGGV4cGVjdGVkSG9zdFN0YXRlVmVyc2lvbhJECg9leHBlcmll'
    'bmNlX21vZGUYBCABKA4yGy5uZXRwaWxvdC52MS5FeHBlcmllbmNlTW9kZVIOZXhwZXJpZW5jZU'
    '1vZGUSTAogcXVpY2tfc2V0dGluZ3NfaGludF9hY2tub3dsZWRnZWQYBSABKAhIAVIdcXVpY2tT'
    'ZXR0aW5nc0hpbnRBY2tub3dsZWRnZWSIAQESQwobcHJvZmlsZV9pbnRyb2R1Y3Rpb25fc2hhMj'
    'U2GAYgASgJSAJSGXByb2ZpbGVJbnRyb2R1Y3Rpb25TaGEyNTaIAQFCDwoNX2xhbmd1YWdlX3Rh'
    'Z0IjCiFfcXVpY2tfc2V0dGluZ3NfaGludF9hY2tub3dsZWRnZWRCHgocX3Byb2ZpbGVfaW50cm'
    '9kdWN0aW9uX3NoYTI1Ng==');

@$core.Deprecated('Use updateUiPreferencesResponseDescriptor instead')
const UpdateUiPreferencesResponse$json = {
  '1': 'UpdateUiPreferencesResponse',
  '2': [
    {
      '1': 'preferences',
      '3': 1,
      '4': 1,
      '5': 11,
      '6': '.netpilot.v1.UiPreferences',
      '10': 'preferences'
    },
    {
      '1': 'command',
      '3': 2,
      '4': 1,
      '5': 11,
      '6': '.netpilot.v1.HostCommandReceipt',
      '10': 'command'
    },
  ],
};

/// Descriptor for `UpdateUiPreferencesResponse`. Decode as a `google.protobuf.DescriptorProto`.
final $typed_data.Uint8List updateUiPreferencesResponseDescriptor =
    $convert.base64Decode(
        'ChtVcGRhdGVVaVByZWZlcmVuY2VzUmVzcG9uc2USPAoLcHJlZmVyZW5jZXMYASABKAsyGi5uZX'
        'RwaWxvdC52MS5VaVByZWZlcmVuY2VzUgtwcmVmZXJlbmNlcxI5Cgdjb21tYW5kGAIgASgLMh8u'
        'bmV0cGlsb3QudjEuSG9zdENvbW1hbmRSZWNlaXB0Ugdjb21tYW5k');

@$core.Deprecated('Use applyTunnelPreferencesRequestDescriptor instead')
const ApplyTunnelPreferencesRequest$json = {
  '1': 'ApplyTunnelPreferencesRequest',
  '2': [
    {
      '1': 'expected_preferences_generation',
      '3': 1,
      '4': 1,
      '5': 4,
      '10': 'expectedPreferencesGeneration'
    },
    {
      '1': 'smart_routing',
      '3': 2,
      '4': 1,
      '5': 8,
      '9': 0,
      '10': 'smartRouting',
      '17': true
    },
    {
      '1': 'expected_tunnel',
      '3': 3,
      '4': 1,
      '5': 11,
      '6': '.netpilot.v1.TunnelSessionExpectation',
      '10': 'expectedTunnel'
    },
    {
      '1': 'expected_host_state_version',
      '3': 4,
      '4': 1,
      '5': 11,
      '6': '.netpilot.v1.HostStateVersion',
      '10': 'expectedHostStateVersion'
    },
  ],
  '8': [
    {'1': '_smart_routing'},
  ],
};

/// Descriptor for `ApplyTunnelPreferencesRequest`. Decode as a `google.protobuf.DescriptorProto`.
final $typed_data.Uint8List applyTunnelPreferencesRequestDescriptor = $convert.base64Decode(
    'Ch1BcHBseVR1bm5lbFByZWZlcmVuY2VzUmVxdWVzdBJGCh9leHBlY3RlZF9wcmVmZXJlbmNlc1'
    '9nZW5lcmF0aW9uGAEgASgEUh1leHBlY3RlZFByZWZlcmVuY2VzR2VuZXJhdGlvbhIoCg1zbWFy'
    'dF9yb3V0aW5nGAIgASgISABSDHNtYXJ0Um91dGluZ4gBARJOCg9leHBlY3RlZF90dW5uZWwYAy'
    'ABKAsyJS5uZXRwaWxvdC52MS5UdW5uZWxTZXNzaW9uRXhwZWN0YXRpb25SDmV4cGVjdGVkVHVu'
    'bmVsElwKG2V4cGVjdGVkX2hvc3Rfc3RhdGVfdmVyc2lvbhgEIAEoCzIdLm5ldHBpbG90LnYxLk'
    'hvc3RTdGF0ZVZlcnNpb25SGGV4cGVjdGVkSG9zdFN0YXRlVmVyc2lvbkIQCg5fc21hcnRfcm91'
    'dGluZw==');

@$core.Deprecated('Use applyTunnelPreferencesResponseDescriptor instead')
const ApplyTunnelPreferencesResponse$json = {
  '1': 'ApplyTunnelPreferencesResponse',
  '2': [
    {
      '1': 'preferences',
      '3': 1,
      '4': 1,
      '5': 11,
      '6': '.netpilot.v1.UiPreferences',
      '10': 'preferences'
    },
    {
      '1': 'command',
      '3': 2,
      '4': 1,
      '5': 11,
      '6': '.netpilot.v1.HostCommandReceipt',
      '10': 'command'
    },
    {
      '1': 'tunnel',
      '3': 3,
      '4': 1,
      '5': 11,
      '6': '.netpilot.v1.TunnelStatusResponse',
      '10': 'tunnel'
    },
  ],
};

/// Descriptor for `ApplyTunnelPreferencesResponse`. Decode as a `google.protobuf.DescriptorProto`.
final $typed_data.Uint8List applyTunnelPreferencesResponseDescriptor =
    $convert.base64Decode(
        'Ch5BcHBseVR1bm5lbFByZWZlcmVuY2VzUmVzcG9uc2USPAoLcHJlZmVyZW5jZXMYASABKAsyGi'
        '5uZXRwaWxvdC52MS5VaVByZWZlcmVuY2VzUgtwcmVmZXJlbmNlcxI5Cgdjb21tYW5kGAIgASgL'
        'Mh8ubmV0cGlsb3QudjEuSG9zdENvbW1hbmRSZWNlaXB0Ugdjb21tYW5kEjkKBnR1bm5lbBgDIA'
        'EoCzIhLm5ldHBpbG90LnYxLlR1bm5lbFN0YXR1c1Jlc3BvbnNlUgZ0dW5uZWw=');

@$core.Deprecated('Use startTunnelRequestDescriptor instead')
const StartTunnelRequest$json = {
  '1': 'StartTunnelRequest',
  '2': [
    {'1': 'profile_id', '3': 1, '4': 1, '5': 9, '10': 'profileId'},
    {
      '1': 'smart_routing',
      '3': 2,
      '4': 1,
      '5': 8,
      '9': 0,
      '10': 'smartRouting',
      '17': true
    },
    {
      '1': 'expected_tunnel',
      '3': 3,
      '4': 1,
      '5': 11,
      '6': '.netpilot.v1.TunnelSessionExpectation',
      '10': 'expectedTunnel'
    },
    {
      '1': 'expected_host_state_version',
      '3': 4,
      '4': 1,
      '5': 11,
      '6': '.netpilot.v1.HostStateVersion',
      '10': 'expectedHostStateVersion'
    },
    {
      '1': 'expected_routing_policy_sha256',
      '3': 5,
      '4': 1,
      '5': 9,
      '10': 'expectedRoutingPolicySha256'
    },
  ],
  '8': [
    {'1': '_smart_routing'},
  ],
};

/// Descriptor for `StartTunnelRequest`. Decode as a `google.protobuf.DescriptorProto`.
final $typed_data.Uint8List startTunnelRequestDescriptor = $convert.base64Decode(
    'ChJTdGFydFR1bm5lbFJlcXVlc3QSHQoKcHJvZmlsZV9pZBgBIAEoCVIJcHJvZmlsZUlkEigKDX'
    'NtYXJ0X3JvdXRpbmcYAiABKAhIAFIMc21hcnRSb3V0aW5niAEBEk4KD2V4cGVjdGVkX3R1bm5l'
    'bBgDIAEoCzIlLm5ldHBpbG90LnYxLlR1bm5lbFNlc3Npb25FeHBlY3RhdGlvblIOZXhwZWN0ZW'
    'RUdW5uZWwSXAobZXhwZWN0ZWRfaG9zdF9zdGF0ZV92ZXJzaW9uGAQgASgLMh0ubmV0cGlsb3Qu'
    'djEuSG9zdFN0YXRlVmVyc2lvblIYZXhwZWN0ZWRIb3N0U3RhdGVWZXJzaW9uEkMKHmV4cGVjdG'
    'VkX3JvdXRpbmdfcG9saWN5X3NoYTI1NhgFIAEoCVIbZXhwZWN0ZWRSb3V0aW5nUG9saWN5U2hh'
    'MjU2QhAKDl9zbWFydF9yb3V0aW5n');

@$core.Deprecated('Use startTunnelResponseDescriptor instead')
const StartTunnelResponse$json = {
  '1': 'StartTunnelResponse',
  '2': [
    {
      '1': 'command',
      '3': 1,
      '4': 1,
      '5': 11,
      '6': '.netpilot.v1.HostCommandReceipt',
      '10': 'command'
    },
    {
      '1': 'tunnel',
      '3': 2,
      '4': 1,
      '5': 11,
      '6': '.netpilot.v1.TunnelStatusResponse',
      '10': 'tunnel'
    },
  ],
};

/// Descriptor for `StartTunnelResponse`. Decode as a `google.protobuf.DescriptorProto`.
final $typed_data.Uint8List startTunnelResponseDescriptor = $convert.base64Decode(
    'ChNTdGFydFR1bm5lbFJlc3BvbnNlEjkKB2NvbW1hbmQYASABKAsyHy5uZXRwaWxvdC52MS5Ib3'
    'N0Q29tbWFuZFJlY2VpcHRSB2NvbW1hbmQSOQoGdHVubmVsGAIgASgLMiEubmV0cGlsb3QudjEu'
    'VHVubmVsU3RhdHVzUmVzcG9uc2VSBnR1bm5lbA==');

@$core.Deprecated('Use stopTunnelRequestDescriptor instead')
const StopTunnelRequest$json = {
  '1': 'StopTunnelRequest',
  '2': [
    {
      '1': 'expected_tunnel',
      '3': 1,
      '4': 1,
      '5': 11,
      '6': '.netpilot.v1.TunnelSessionCursor',
      '10': 'expectedTunnel'
    },
    {
      '1': 'reason',
      '3': 2,
      '4': 1,
      '5': 14,
      '6': '.netpilot.v1.TunnelStopReason',
      '10': 'reason'
    },
    {
      '1': 'expected_host_state_version',
      '3': 3,
      '4': 1,
      '5': 11,
      '6': '.netpilot.v1.HostStateVersion',
      '10': 'expectedHostStateVersion'
    },
  ],
};

/// Descriptor for `StopTunnelRequest`. Decode as a `google.protobuf.DescriptorProto`.
final $typed_data.Uint8List stopTunnelRequestDescriptor = $convert.base64Decode(
    'ChFTdG9wVHVubmVsUmVxdWVzdBJJCg9leHBlY3RlZF90dW5uZWwYASABKAsyIC5uZXRwaWxvdC'
    '52MS5UdW5uZWxTZXNzaW9uQ3Vyc29yUg5leHBlY3RlZFR1bm5lbBI1CgZyZWFzb24YAiABKA4y'
    'HS5uZXRwaWxvdC52MS5UdW5uZWxTdG9wUmVhc29uUgZyZWFzb24SXAobZXhwZWN0ZWRfaG9zdF'
    '9zdGF0ZV92ZXJzaW9uGAMgASgLMh0ubmV0cGlsb3QudjEuSG9zdFN0YXRlVmVyc2lvblIYZXhw'
    'ZWN0ZWRIb3N0U3RhdGVWZXJzaW9u');

@$core.Deprecated('Use stopTunnelResponseDescriptor instead')
const StopTunnelResponse$json = {
  '1': 'StopTunnelResponse',
  '2': [
    {
      '1': 'command',
      '3': 1,
      '4': 1,
      '5': 11,
      '6': '.netpilot.v1.HostCommandReceipt',
      '10': 'command'
    },
    {
      '1': 'tunnel',
      '3': 2,
      '4': 1,
      '5': 11,
      '6': '.netpilot.v1.TunnelStatusResponse',
      '10': 'tunnel'
    },
  ],
};

/// Descriptor for `StopTunnelResponse`. Decode as a `google.protobuf.DescriptorProto`.
final $typed_data.Uint8List stopTunnelResponseDescriptor = $convert.base64Decode(
    'ChJTdG9wVHVubmVsUmVzcG9uc2USOQoHY29tbWFuZBgBIAEoCzIfLm5ldHBpbG90LnYxLkhvc3'
    'RDb21tYW5kUmVjZWlwdFIHY29tbWFuZBI5CgZ0dW5uZWwYAiABKAsyIS5uZXRwaWxvdC52MS5U'
    'dW5uZWxTdGF0dXNSZXNwb25zZVIGdHVubmVs');

@$core.Deprecated('Use recoverTunnelSessionRequestDescriptor instead')
const RecoverTunnelSessionRequest$json = {
  '1': 'RecoverTunnelSessionRequest',
  '2': [
    {
      '1': 'expected_corrupt_snapshot',
      '3': 1,
      '4': 1,
      '5': 11,
      '6': '.netpilot.v1.CorruptTunnelSnapshot',
      '10': 'expectedCorruptSnapshot'
    },
  ],
};

/// Descriptor for `RecoverTunnelSessionRequest`. Decode as a `google.protobuf.DescriptorProto`.
final $typed_data.Uint8List recoverTunnelSessionRequestDescriptor =
    $convert.base64Decode(
        'ChtSZWNvdmVyVHVubmVsU2Vzc2lvblJlcXVlc3QSXgoZZXhwZWN0ZWRfY29ycnVwdF9zbmFwc2'
        'hvdBgBIAEoCzIiLm5ldHBpbG90LnYxLkNvcnJ1cHRUdW5uZWxTbmFwc2hvdFIXZXhwZWN0ZWRD'
        'b3JydXB0U25hcHNob3Q=');

@$core.Deprecated('Use tunnelSessionRecoveryEvidenceDescriptor instead')
const TunnelSessionRecoveryEvidence$json = {
  '1': 'TunnelSessionRecoveryEvidence',
  '2': [
    {'1': 'evidence_id', '3': 1, '4': 1, '5': 9, '10': 'evidenceId'},
    {
      '1': 'snapshot',
      '3': 2,
      '4': 1,
      '5': 11,
      '6': '.netpilot.v1.CorruptTunnelSnapshot',
      '10': 'snapshot'
    },
  ],
};

/// Descriptor for `TunnelSessionRecoveryEvidence`. Decode as a `google.protobuf.DescriptorProto`.
final $typed_data.Uint8List tunnelSessionRecoveryEvidenceDescriptor =
    $convert.base64Decode(
        'Ch1UdW5uZWxTZXNzaW9uUmVjb3ZlcnlFdmlkZW5jZRIfCgtldmlkZW5jZV9pZBgBIAEoCVIKZX'
        'ZpZGVuY2VJZBI+CghzbmFwc2hvdBgCIAEoCzIiLm5ldHBpbG90LnYxLkNvcnJ1cHRUdW5uZWxT'
        'bmFwc2hvdFIIc25hcHNob3Q=');

@$core.Deprecated('Use recoverTunnelSessionResponseDescriptor instead')
const RecoverTunnelSessionResponse$json = {
  '1': 'RecoverTunnelSessionResponse',
  '2': [
    {
      '1': 'command',
      '3': 1,
      '4': 1,
      '5': 11,
      '6': '.netpilot.v1.HostCommandReceipt',
      '10': 'command'
    },
    {
      '1': 'tunnel',
      '3': 2,
      '4': 1,
      '5': 11,
      '6': '.netpilot.v1.TunnelStatusResponse',
      '10': 'tunnel'
    },
    {
      '1': 'evidence',
      '3': 3,
      '4': 1,
      '5': 11,
      '6': '.netpilot.v1.TunnelSessionRecoveryEvidence',
      '10': 'evidence'
    },
  ],
};

/// Descriptor for `RecoverTunnelSessionResponse`. Decode as a `google.protobuf.DescriptorProto`.
final $typed_data.Uint8List recoverTunnelSessionResponseDescriptor = $convert.base64Decode(
    'ChxSZWNvdmVyVHVubmVsU2Vzc2lvblJlc3BvbnNlEjkKB2NvbW1hbmQYASABKAsyHy5uZXRwaW'
    'xvdC52MS5Ib3N0Q29tbWFuZFJlY2VpcHRSB2NvbW1hbmQSOQoGdHVubmVsGAIgASgLMiEubmV0'
    'cGlsb3QudjEuVHVubmVsU3RhdHVzUmVzcG9uc2VSBnR1bm5lbBJGCghldmlkZW5jZRgDIAEoCz'
    'IqLm5ldHBpbG90LnYxLlR1bm5lbFNlc3Npb25SZWNvdmVyeUV2aWRlbmNlUghldmlkZW5jZQ==');

@$core.Deprecated('Use queryHostCommandRequestDescriptor instead')
const QueryHostCommandRequest$json = {
  '1': 'QueryHostCommandRequest',
  '2': [
    {
      '1': 'ref',
      '3': 1,
      '4': 1,
      '5': 11,
      '6': '.netpilot.v1.MutationRef',
      '10': 'ref'
    },
  ],
};

/// Descriptor for `QueryHostCommandRequest`. Decode as a `google.protobuf.DescriptorProto`.
final $typed_data.Uint8List queryHostCommandRequestDescriptor =
    $convert.base64Decode(
        'ChdRdWVyeUhvc3RDb21tYW5kUmVxdWVzdBIqCgNyZWYYASABKAsyGC5uZXRwaWxvdC52MS5NdX'
        'RhdGlvblJlZlIDcmVm');

@$core.Deprecated('Use queryHostCommandResponseDescriptor instead')
const QueryHostCommandResponse$json = {
  '1': 'QueryHostCommandResponse',
  '2': [
    {
      '1': 'command',
      '3': 1,
      '4': 1,
      '5': 11,
      '6': '.netpilot.v1.HostCommandReceipt',
      '10': 'command'
    },
  ],
};

/// Descriptor for `QueryHostCommandResponse`. Decode as a `google.protobuf.DescriptorProto`.
final $typed_data.Uint8List queryHostCommandResponseDescriptor =
    $convert.base64Decode(
        'ChhRdWVyeUhvc3RDb21tYW5kUmVzcG9uc2USOQoHY29tbWFuZBgBIAEoCzIfLm5ldHBpbG90Ln'
        'YxLkhvc3RDb21tYW5kUmVjZWlwdFIHY29tbWFuZA==');

@$core.Deprecated('Use listHostCommandsRequestDescriptor instead')
const ListHostCommandsRequest$json = {
  '1': 'ListHostCommandsRequest',
  '2': [
    {
      '1': 'states',
      '3': 1,
      '4': 3,
      '5': 14,
      '6': '.netpilot.v1.MutationState',
      '10': 'states'
    },
    {'1': 'page_size', '3': 2, '4': 1, '5': 13, '10': 'pageSize'},
    {'1': 'page_token', '3': 3, '4': 1, '5': 9, '10': 'pageToken'},
  ],
};

/// Descriptor for `ListHostCommandsRequest`. Decode as a `google.protobuf.DescriptorProto`.
final $typed_data.Uint8List listHostCommandsRequestDescriptor = $convert.base64Decode(
    'ChdMaXN0SG9zdENvbW1hbmRzUmVxdWVzdBIyCgZzdGF0ZXMYASADKA4yGi5uZXRwaWxvdC52MS'
    '5NdXRhdGlvblN0YXRlUgZzdGF0ZXMSGwoJcGFnZV9zaXplGAIgASgNUghwYWdlU2l6ZRIdCgpw'
    'YWdlX3Rva2VuGAMgASgJUglwYWdlVG9rZW4=');

@$core.Deprecated('Use listHostCommandsResponseDescriptor instead')
const ListHostCommandsResponse$json = {
  '1': 'ListHostCommandsResponse',
  '2': [
    {
      '1': 'commands',
      '3': 1,
      '4': 3,
      '5': 11,
      '6': '.netpilot.v1.HostCommandReceipt',
      '10': 'commands'
    },
    {'1': 'next_page_token', '3': 2, '4': 1, '5': 9, '10': 'nextPageToken'},
    {
      '1': 'dedupe_floor_unix_ms',
      '3': 3,
      '4': 1,
      '5': 3,
      '10': 'dedupeFloorUnixMs'
    },
    {
      '1': 'snapshot_version',
      '3': 4,
      '4': 1,
      '5': 11,
      '6': '.netpilot.v1.HostStateVersion',
      '10': 'snapshotVersion'
    },
    {'1': 'snapshot_unix_ms', '3': 5, '4': 1, '5': 3, '10': 'snapshotUnixMs'},
  ],
};

/// Descriptor for `ListHostCommandsResponse`. Decode as a `google.protobuf.DescriptorProto`.
final $typed_data.Uint8List listHostCommandsResponseDescriptor = $convert.base64Decode(
    'ChhMaXN0SG9zdENvbW1hbmRzUmVzcG9uc2USOwoIY29tbWFuZHMYASADKAsyHy5uZXRwaWxvdC'
    '52MS5Ib3N0Q29tbWFuZFJlY2VpcHRSCGNvbW1hbmRzEiYKD25leHRfcGFnZV90b2tlbhgCIAEo'
    'CVINbmV4dFBhZ2VUb2tlbhIvChRkZWR1cGVfZmxvb3JfdW5peF9tcxgDIAEoA1IRZGVkdXBlRm'
    'xvb3JVbml4TXMSSAoQc25hcHNob3RfdmVyc2lvbhgEIAEoCzIdLm5ldHBpbG90LnYxLkhvc3RT'
    'dGF0ZVZlcnNpb25SD3NuYXBzaG90VmVyc2lvbhIoChBzbmFwc2hvdF91bml4X21zGAUgASgDUg'
    '5zbmFwc2hvdFVuaXhNcw==');

@$core.Deprecated('Use hostSnapshotRequestDescriptor instead')
const HostSnapshotRequest$json = {
  '1': 'HostSnapshotRequest',
};

/// Descriptor for `HostSnapshotRequest`. Decode as a `google.protobuf.DescriptorProto`.
final $typed_data.Uint8List hostSnapshotRequestDescriptor =
    $convert.base64Decode('ChNIb3N0U25hcHNob3RSZXF1ZXN0');

@$core.Deprecated('Use hostDurableSnapshotDescriptor instead')
const HostDurableSnapshot$json = {
  '1': 'HostDurableSnapshot',
  '2': [
    {
      '1': 'host_state_version',
      '3': 1,
      '4': 1,
      '5': 11,
      '6': '.netpilot.v1.HostStateVersion',
      '10': 'hostStateVersion'
    },
    {
      '1': 'preferences',
      '3': 2,
      '4': 1,
      '5': 11,
      '6': '.netpilot.v1.UiPreferences',
      '10': 'preferences'
    },
    {
      '1': 'tunnel_lifecycle',
      '3': 3,
      '4': 1,
      '5': 11,
      '6': '.netpilot.v1.TunnelLifecycleSnapshot',
      '10': 'tunnelLifecycle'
    },
    {
      '1': 'nonterminal_public_commands',
      '3': 4,
      '4': 3,
      '5': 11,
      '6': '.netpilot.v1.HostCommandReceipt',
      '10': 'nonterminalPublicCommands'
    },
    {
      '1': 'dedupe_floor_unix_ms',
      '3': 5,
      '4': 1,
      '5': 3,
      '10': 'dedupeFloorUnixMs'
    },
    {'1': 'captured_unix_ms', '3': 6, '4': 1, '5': 3, '10': 'capturedUnixMs'},
  ],
};

/// Descriptor for `HostDurableSnapshot`. Decode as a `google.protobuf.DescriptorProto`.
final $typed_data.Uint8List hostDurableSnapshotDescriptor = $convert.base64Decode(
    'ChNIb3N0RHVyYWJsZVNuYXBzaG90EksKEmhvc3Rfc3RhdGVfdmVyc2lvbhgBIAEoCzIdLm5ldH'
    'BpbG90LnYxLkhvc3RTdGF0ZVZlcnNpb25SEGhvc3RTdGF0ZVZlcnNpb24SPAoLcHJlZmVyZW5j'
    'ZXMYAiABKAsyGi5uZXRwaWxvdC52MS5VaVByZWZlcmVuY2VzUgtwcmVmZXJlbmNlcxJPChB0dW'
    '5uZWxfbGlmZWN5Y2xlGAMgASgLMiQubmV0cGlsb3QudjEuVHVubmVsTGlmZWN5Y2xlU25hcHNo'
    'b3RSD3R1bm5lbExpZmVjeWNsZRJfChtub250ZXJtaW5hbF9wdWJsaWNfY29tbWFuZHMYBCADKA'
    'syHy5uZXRwaWxvdC52MS5Ib3N0Q29tbWFuZFJlY2VpcHRSGW5vbnRlcm1pbmFsUHVibGljQ29t'
    'bWFuZHMSLwoUZGVkdXBlX2Zsb29yX3VuaXhfbXMYBSABKANSEWRlZHVwZUZsb29yVW5peE1zEi'
    'gKEGNhcHR1cmVkX3VuaXhfbXMYBiABKANSDmNhcHR1cmVkVW5peE1z');

@$core.Deprecated('Use hostSnapshotResponseDescriptor instead')
const HostSnapshotResponse$json = {
  '1': 'HostSnapshotResponse',
  '2': [
    {
      '1': 'durable',
      '3': 1,
      '4': 1,
      '5': 11,
      '6': '.netpilot.v1.HostDurableSnapshot',
      '10': 'durable'
    },
    {
      '1': 'runtime',
      '3': 2,
      '4': 1,
      '5': 11,
      '6': '.netpilot.v1.TunnelRuntimeSnapshot',
      '10': 'runtime'
    },
  ],
};

/// Descriptor for `HostSnapshotResponse`. Decode as a `google.protobuf.DescriptorProto`.
final $typed_data.Uint8List hostSnapshotResponseDescriptor = $convert.base64Decode(
    'ChRIb3N0U25hcHNob3RSZXNwb25zZRI6CgdkdXJhYmxlGAEgASgLMiAubmV0cGlsb3QudjEuSG'
    '9zdER1cmFibGVTbmFwc2hvdFIHZHVyYWJsZRI8CgdydW50aW1lGAIgASgLMiIubmV0cGlsb3Qu'
    'djEuVHVubmVsUnVudGltZVNuYXBzaG90UgdydW50aW1l');

@$core.Deprecated('Use notificationPermissionStatusRequestDescriptor instead')
const NotificationPermissionStatusRequest$json = {
  '1': 'NotificationPermissionStatusRequest',
};

/// Descriptor for `NotificationPermissionStatusRequest`. Decode as a `google.protobuf.DescriptorProto`.
final $typed_data.Uint8List notificationPermissionStatusRequestDescriptor =
    $convert
        .base64Decode('CiNOb3RpZmljYXRpb25QZXJtaXNzaW9uU3RhdHVzUmVxdWVzdA==');

@$core.Deprecated('Use notificationPermissionStatusResponseDescriptor instead')
const NotificationPermissionStatusResponse$json = {
  '1': 'NotificationPermissionStatusResponse',
  '2': [
    {
      '1': 'granted',
      '3': 1,
      '4': 1,
      '5': 8,
      '9': 0,
      '10': 'granted',
      '17': true
    },
    {
      '1': 'required',
      '3': 2,
      '4': 1,
      '5': 8,
      '9': 1,
      '10': 'required',
      '17': true
    },
    {
      '1': 'requested',
      '3': 3,
      '4': 1,
      '5': 8,
      '9': 2,
      '10': 'requested',
      '17': true
    },
    {
      '1': 'permanently_denied',
      '3': 4,
      '4': 1,
      '5': 8,
      '9': 3,
      '10': 'permanentlyDenied',
      '17': true
    },
  ],
  '8': [
    {'1': '_granted'},
    {'1': '_required'},
    {'1': '_requested'},
    {'1': '_permanently_denied'},
  ],
};

/// Descriptor for `NotificationPermissionStatusResponse`. Decode as a `google.protobuf.DescriptorProto`.
final $typed_data.Uint8List notificationPermissionStatusResponseDescriptor =
    $convert.base64Decode(
        'CiROb3RpZmljYXRpb25QZXJtaXNzaW9uU3RhdHVzUmVzcG9uc2USHQoHZ3JhbnRlZBgBIAEoCE'
        'gAUgdncmFudGVkiAEBEh8KCHJlcXVpcmVkGAIgASgISAFSCHJlcXVpcmVkiAEBEiEKCXJlcXVl'
        'c3RlZBgDIAEoCEgCUglyZXF1ZXN0ZWSIAQESMgoScGVybWFuZW50bHlfZGVuaWVkGAQgASgISA'
        'NSEXBlcm1hbmVudGx5RGVuaWVkiAEBQgoKCF9ncmFudGVkQgsKCV9yZXF1aXJlZEIMCgpfcmVx'
        'dWVzdGVkQhUKE19wZXJtYW5lbnRseV9kZW5pZWQ=');

@$core.Deprecated('Use reportUiHeartbeatRequestDescriptor instead')
const ReportUiHeartbeatRequest$json = {
  '1': 'ReportUiHeartbeatRequest',
  '2': [
    {
      '1': 'session_id',
      '3': 1,
      '4': 1,
      '5': 9,
      '9': 0,
      '10': 'sessionId',
      '17': true
    },
    {
      '1': 'sequence',
      '3': 2,
      '4': 1,
      '5': 4,
      '9': 1,
      '10': 'sequence',
      '17': true
    },
    {
      '1': 'client_unix_ms',
      '3': 3,
      '4': 1,
      '5': 3,
      '9': 2,
      '10': 'clientUnixMs',
      '17': true
    },
    {
      '1': 'tab_index',
      '3': 4,
      '4': 1,
      '5': 5,
      '9': 3,
      '10': 'tabIndex',
      '17': true
    },
    {'1': 'busy', '3': 5, '4': 1, '5': 8, '9': 4, '10': 'busy', '17': true},
    {
      '1': 'busy_phase',
      '3': 6,
      '4': 1,
      '5': 9,
      '9': 5,
      '10': 'busyPhase',
      '17': true
    },
    {
      '1': 'runtime_refresh_in_progress',
      '3': 7,
      '4': 1,
      '5': 8,
      '9': 6,
      '10': 'runtimeRefreshInProgress',
      '17': true
    },
    {
      '1': 'startup_self_test_in_progress',
      '3': 8,
      '4': 1,
      '5': 8,
      '9': 7,
      '10': 'startupSelfTestInProgress',
      '17': true
    },
    {
      '1': 'export_diagnostics_in_progress',
      '3': 9,
      '4': 1,
      '5': 8,
      '9': 8,
      '10': 'exportDiagnosticsInProgress',
      '17': true
    },
    {
      '1': 'lifecycle',
      '3': 10,
      '4': 1,
      '5': 14,
      '6': '.netpilot.v1.UiLifecycleState',
      '9': 9,
      '10': 'lifecycle',
      '17': true
    },
    {
      '1': 'tunnel_state',
      '3': 11,
      '4': 1,
      '5': 14,
      '6': '.netpilot.v1.TunnelLifecycleState',
      '9': 10,
      '10': 'tunnelState',
      '17': true
    },
    {
      '1': 'event_loop_lag_ms',
      '3': 12,
      '4': 1,
      '5': 4,
      '9': 11,
      '10': 'eventLoopLagMs',
      '17': true
    },
    {
      '1': 'max_event_loop_lag_ms',
      '3': 13,
      '4': 1,
      '5': 4,
      '9': 12,
      '10': 'maxEventLoopLagMs',
      '17': true
    },
    {
      '1': 'skipped_count',
      '3': 14,
      '4': 1,
      '5': 4,
      '9': 13,
      '10': 'skippedCount',
      '17': true
    },
    {
      '1': 'frame_count',
      '3': 15,
      '4': 1,
      '5': 4,
      '9': 14,
      '10': 'frameCount',
      '17': true
    },
    {
      '1': 'frame_slow_count',
      '3': 16,
      '4': 1,
      '5': 4,
      '9': 15,
      '10': 'frameSlowCount',
      '17': true
    },
    {
      '1': 'frame_frozen_count',
      '3': 17,
      '4': 1,
      '5': 4,
      '9': 16,
      '10': 'frameFrozenCount',
      '17': true
    },
    {
      '1': 'frame_max_build_ms',
      '3': 18,
      '4': 1,
      '5': 4,
      '9': 17,
      '10': 'frameMaxBuildMs',
      '17': true
    },
    {
      '1': 'frame_max_raster_ms',
      '3': 19,
      '4': 1,
      '5': 4,
      '9': 18,
      '10': 'frameMaxRasterMs',
      '17': true
    },
    {
      '1': 'frame_max_total_ms',
      '3': 20,
      '4': 1,
      '5': 4,
      '9': 19,
      '10': 'frameMaxTotalMs',
      '17': true
    },
    {
      '1': 'frame_last_slow_unix_ms',
      '3': 21,
      '4': 1,
      '5': 3,
      '9': 20,
      '10': 'frameLastSlowUnixMs',
      '17': true
    },
    {
      '1': 'input_pointer_down_count',
      '3': 22,
      '4': 1,
      '5': 4,
      '9': 21,
      '10': 'inputPointerDownCount',
      '17': true
    },
    {
      '1': 'input_pointer_up_count',
      '3': 23,
      '4': 1,
      '5': 4,
      '9': 22,
      '10': 'inputPointerUpCount',
      '17': true
    },
    {
      '1': 'input_pointer_cancel_count',
      '3': 24,
      '4': 1,
      '5': 4,
      '9': 23,
      '10': 'inputPointerCancelCount',
      '17': true
    },
    {
      '1': 'input_last_pointer_down_unix_ms',
      '3': 25,
      '4': 1,
      '5': 3,
      '9': 24,
      '10': 'inputLastPointerDownUnixMs',
      '17': true
    },
    {
      '1': 'input_last_pointer_up_unix_ms',
      '3': 26,
      '4': 1,
      '5': 3,
      '9': 25,
      '10': 'inputLastPointerUpUnixMs',
      '17': true
    },
    {
      '1': 'input_last_pointer_cancel_unix_ms',
      '3': 27,
      '4': 1,
      '5': 3,
      '9': 26,
      '10': 'inputLastPointerCancelUnixMs',
      '17': true
    },
    {
      '1': 'input_last_pointer_unix_ms',
      '3': 28,
      '4': 1,
      '5': 3,
      '9': 27,
      '10': 'inputLastPointerUnixMs',
      '17': true
    },
    {
      '1': 'input_last_pointer_kind',
      '3': 29,
      '4': 1,
      '5': 14,
      '6': '.netpilot.v1.UiPointerEventKind',
      '9': 28,
      '10': 'inputLastPointerKind',
      '17': true
    },
    {
      '1': 'reason',
      '3': 30,
      '4': 1,
      '5': 9,
      '9': 29,
      '10': 'reason',
      '17': true
    },
  ],
  '8': [
    {'1': '_session_id'},
    {'1': '_sequence'},
    {'1': '_client_unix_ms'},
    {'1': '_tab_index'},
    {'1': '_busy'},
    {'1': '_busy_phase'},
    {'1': '_runtime_refresh_in_progress'},
    {'1': '_startup_self_test_in_progress'},
    {'1': '_export_diagnostics_in_progress'},
    {'1': '_lifecycle'},
    {'1': '_tunnel_state'},
    {'1': '_event_loop_lag_ms'},
    {'1': '_max_event_loop_lag_ms'},
    {'1': '_skipped_count'},
    {'1': '_frame_count'},
    {'1': '_frame_slow_count'},
    {'1': '_frame_frozen_count'},
    {'1': '_frame_max_build_ms'},
    {'1': '_frame_max_raster_ms'},
    {'1': '_frame_max_total_ms'},
    {'1': '_frame_last_slow_unix_ms'},
    {'1': '_input_pointer_down_count'},
    {'1': '_input_pointer_up_count'},
    {'1': '_input_pointer_cancel_count'},
    {'1': '_input_last_pointer_down_unix_ms'},
    {'1': '_input_last_pointer_up_unix_ms'},
    {'1': '_input_last_pointer_cancel_unix_ms'},
    {'1': '_input_last_pointer_unix_ms'},
    {'1': '_input_last_pointer_kind'},
    {'1': '_reason'},
  ],
};

/// Descriptor for `ReportUiHeartbeatRequest`. Decode as a `google.protobuf.DescriptorProto`.
final $typed_data.Uint8List reportUiHeartbeatRequestDescriptor = $convert.base64Decode(
    'ChhSZXBvcnRVaUhlYXJ0YmVhdFJlcXVlc3QSIgoKc2Vzc2lvbl9pZBgBIAEoCUgAUglzZXNzaW'
    '9uSWSIAQESHwoIc2VxdWVuY2UYAiABKARIAVIIc2VxdWVuY2WIAQESKQoOY2xpZW50X3VuaXhf'
    'bXMYAyABKANIAlIMY2xpZW50VW5peE1ziAEBEiAKCXRhYl9pbmRleBgEIAEoBUgDUgh0YWJJbm'
    'RleIgBARIXCgRidXN5GAUgASgISARSBGJ1c3mIAQESIgoKYnVzeV9waGFzZRgGIAEoCUgFUgli'
    'dXN5UGhhc2WIAQESQgobcnVudGltZV9yZWZyZXNoX2luX3Byb2dyZXNzGAcgASgISAZSGHJ1bn'
    'RpbWVSZWZyZXNoSW5Qcm9ncmVzc4gBARJFCh1zdGFydHVwX3NlbGZfdGVzdF9pbl9wcm9ncmVz'
    'cxgIIAEoCEgHUhlzdGFydHVwU2VsZlRlc3RJblByb2dyZXNziAEBEkgKHmV4cG9ydF9kaWFnbm'
    '9zdGljc19pbl9wcm9ncmVzcxgJIAEoCEgIUhtleHBvcnREaWFnbm9zdGljc0luUHJvZ3Jlc3OI'
    'AQESQAoJbGlmZWN5Y2xlGAogASgOMh0ubmV0cGlsb3QudjEuVWlMaWZlY3ljbGVTdGF0ZUgJUg'
    'lsaWZlY3ljbGWIAQESSQoMdHVubmVsX3N0YXRlGAsgASgOMiEubmV0cGlsb3QudjEuVHVubmVs'
    'TGlmZWN5Y2xlU3RhdGVIClILdHVubmVsU3RhdGWIAQESLgoRZXZlbnRfbG9vcF9sYWdfbXMYDC'
    'ABKARIC1IOZXZlbnRMb29wTGFnTXOIAQESNQoVbWF4X2V2ZW50X2xvb3BfbGFnX21zGA0gASgE'
    'SAxSEW1heEV2ZW50TG9vcExhZ01ziAEBEigKDXNraXBwZWRfY291bnQYDiABKARIDVIMc2tpcH'
    'BlZENvdW50iAEBEiQKC2ZyYW1lX2NvdW50GA8gASgESA5SCmZyYW1lQ291bnSIAQESLQoQZnJh'
    'bWVfc2xvd19jb3VudBgQIAEoBEgPUg5mcmFtZVNsb3dDb3VudIgBARIxChJmcmFtZV9mcm96ZW'
    '5fY291bnQYESABKARIEFIQZnJhbWVGcm96ZW5Db3VudIgBARIwChJmcmFtZV9tYXhfYnVpbGRf'
    'bXMYEiABKARIEVIPZnJhbWVNYXhCdWlsZE1ziAEBEjIKE2ZyYW1lX21heF9yYXN0ZXJfbXMYEy'
    'ABKARIElIQZnJhbWVNYXhSYXN0ZXJNc4gBARIwChJmcmFtZV9tYXhfdG90YWxfbXMYFCABKARI'
    'E1IPZnJhbWVNYXhUb3RhbE1ziAEBEjkKF2ZyYW1lX2xhc3Rfc2xvd191bml4X21zGBUgASgDSB'
    'RSE2ZyYW1lTGFzdFNsb3dVbml4TXOIAQESPAoYaW5wdXRfcG9pbnRlcl9kb3duX2NvdW50GBYg'
    'ASgESBVSFWlucHV0UG9pbnRlckRvd25Db3VudIgBARI4ChZpbnB1dF9wb2ludGVyX3VwX2NvdW'
    '50GBcgASgESBZSE2lucHV0UG9pbnRlclVwQ291bnSIAQESQAoaaW5wdXRfcG9pbnRlcl9jYW5j'
    'ZWxfY291bnQYGCABKARIF1IXaW5wdXRQb2ludGVyQ2FuY2VsQ291bnSIAQESSAofaW5wdXRfbG'
    'FzdF9wb2ludGVyX2Rvd25fdW5peF9tcxgZIAEoA0gYUhppbnB1dExhc3RQb2ludGVyRG93blVu'
    'aXhNc4gBARJECh1pbnB1dF9sYXN0X3BvaW50ZXJfdXBfdW5peF9tcxgaIAEoA0gZUhhpbnB1dE'
    'xhc3RQb2ludGVyVXBVbml4TXOIAQESTAohaW5wdXRfbGFzdF9wb2ludGVyX2NhbmNlbF91bml4'
    'X21zGBsgASgDSBpSHGlucHV0TGFzdFBvaW50ZXJDYW5jZWxVbml4TXOIAQESPwoaaW5wdXRfbG'
    'FzdF9wb2ludGVyX3VuaXhfbXMYHCABKANIG1IWaW5wdXRMYXN0UG9pbnRlclVuaXhNc4gBARJb'
    'ChdpbnB1dF9sYXN0X3BvaW50ZXJfa2luZBgdIAEoDjIfLm5ldHBpbG90LnYxLlVpUG9pbnRlck'
    'V2ZW50S2luZEgcUhRpbnB1dExhc3RQb2ludGVyS2luZIgBARIbCgZyZWFzb24YHiABKAlIHVIG'
    'cmVhc29uiAEBQg0KC19zZXNzaW9uX2lkQgsKCV9zZXF1ZW5jZUIRCg9fY2xpZW50X3VuaXhfbX'
    'NCDAoKX3RhYl9pbmRleEIHCgVfYnVzeUINCgtfYnVzeV9waGFzZUIeChxfcnVudGltZV9yZWZy'
    'ZXNoX2luX3Byb2dyZXNzQiAKHl9zdGFydHVwX3NlbGZfdGVzdF9pbl9wcm9ncmVzc0IhCh9fZX'
    'hwb3J0X2RpYWdub3N0aWNzX2luX3Byb2dyZXNzQgwKCl9saWZlY3ljbGVCDwoNX3R1bm5lbF9z'
    'dGF0ZUIUChJfZXZlbnRfbG9vcF9sYWdfbXNCGAoWX21heF9ldmVudF9sb29wX2xhZ19tc0IQCg'
    '5fc2tpcHBlZF9jb3VudEIOCgxfZnJhbWVfY291bnRCEwoRX2ZyYW1lX3Nsb3dfY291bnRCFQoT'
    'X2ZyYW1lX2Zyb3plbl9jb3VudEIVChNfZnJhbWVfbWF4X2J1aWxkX21zQhYKFF9mcmFtZV9tYX'
    'hfcmFzdGVyX21zQhUKE19mcmFtZV9tYXhfdG90YWxfbXNCGgoYX2ZyYW1lX2xhc3Rfc2xvd191'
    'bml4X21zQhsKGV9pbnB1dF9wb2ludGVyX2Rvd25fY291bnRCGQoXX2lucHV0X3BvaW50ZXJfdX'
    'BfY291bnRCHQobX2lucHV0X3BvaW50ZXJfY2FuY2VsX2NvdW50QiIKIF9pbnB1dF9sYXN0X3Bv'
    'aW50ZXJfZG93bl91bml4X21zQiAKHl9pbnB1dF9sYXN0X3BvaW50ZXJfdXBfdW5peF9tc0IkCi'
    'JfaW5wdXRfbGFzdF9wb2ludGVyX2NhbmNlbF91bml4X21zQh0KG19pbnB1dF9sYXN0X3BvaW50'
    'ZXJfdW5peF9tc0IaChhfaW5wdXRfbGFzdF9wb2ludGVyX2tpbmRCCQoHX3JlYXNvbg==');

@$core.Deprecated('Use reportUiSessionEndRequestDescriptor instead')
const ReportUiSessionEndRequest$json = {
  '1': 'ReportUiSessionEndRequest',
  '2': [
    {
      '1': 'session_id',
      '3': 1,
      '4': 1,
      '5': 9,
      '9': 0,
      '10': 'sessionId',
      '17': true
    },
    {
      '1': 'sequence',
      '3': 2,
      '4': 1,
      '5': 4,
      '9': 1,
      '10': 'sequence',
      '17': true
    },
    {
      '1': 'client_unix_ms',
      '3': 3,
      '4': 1,
      '5': 3,
      '9': 2,
      '10': 'clientUnixMs',
      '17': true
    },
    {
      '1': 'lifecycle',
      '3': 4,
      '4': 1,
      '5': 14,
      '6': '.netpilot.v1.UiLifecycleState',
      '9': 3,
      '10': 'lifecycle',
      '17': true
    },
    {
      '1': 'tunnel_state',
      '3': 5,
      '4': 1,
      '5': 14,
      '6': '.netpilot.v1.TunnelLifecycleState',
      '9': 4,
      '10': 'tunnelState',
      '17': true
    },
    {'1': 'reason', '3': 6, '4': 1, '5': 9, '9': 5, '10': 'reason', '17': true},
  ],
  '8': [
    {'1': '_session_id'},
    {'1': '_sequence'},
    {'1': '_client_unix_ms'},
    {'1': '_lifecycle'},
    {'1': '_tunnel_state'},
    {'1': '_reason'},
  ],
};

/// Descriptor for `ReportUiSessionEndRequest`. Decode as a `google.protobuf.DescriptorProto`.
final $typed_data.Uint8List reportUiSessionEndRequestDescriptor = $convert.base64Decode(
    'ChlSZXBvcnRVaVNlc3Npb25FbmRSZXF1ZXN0EiIKCnNlc3Npb25faWQYASABKAlIAFIJc2Vzc2'
    'lvbklkiAEBEh8KCHNlcXVlbmNlGAIgASgESAFSCHNlcXVlbmNliAEBEikKDmNsaWVudF91bml4'
    'X21zGAMgASgDSAJSDGNsaWVudFVuaXhNc4gBARJACglsaWZlY3ljbGUYBCABKA4yHS5uZXRwaW'
    'xvdC52MS5VaUxpZmVjeWNsZVN0YXRlSANSCWxpZmVjeWNsZYgBARJJCgx0dW5uZWxfc3RhdGUY'
    'BSABKA4yIS5uZXRwaWxvdC52MS5UdW5uZWxMaWZlY3ljbGVTdGF0ZUgEUgt0dW5uZWxTdGF0ZY'
    'gBARIbCgZyZWFzb24YBiABKAlIBVIGcmVhc29uiAEBQg0KC19zZXNzaW9uX2lkQgsKCV9zZXF1'
    'ZW5jZUIRCg9fY2xpZW50X3VuaXhfbXNCDAoKX2xpZmVjeWNsZUIPCg1fdHVubmVsX3N0YXRlQg'
    'kKB19yZWFzb24=');

@$core.Deprecated('Use uiTelemetryReceiptDescriptor instead')
const UiTelemetryReceipt$json = {
  '1': 'UiTelemetryReceipt',
  '2': [
    {
      '1': 'session_id',
      '3': 1,
      '4': 1,
      '5': 9,
      '9': 0,
      '10': 'sessionId',
      '17': true
    },
    {
      '1': 'accepted_sequence',
      '3': 2,
      '4': 1,
      '5': 4,
      '9': 1,
      '10': 'acceptedSequence',
      '17': true
    },
    {
      '1': 'disposition',
      '3': 3,
      '4': 1,
      '5': 14,
      '6': '.netpilot.v1.UiTelemetryDisposition',
      '9': 2,
      '10': 'disposition',
      '17': true
    },
    {
      '1': 'durable_sequence',
      '3': 4,
      '4': 1,
      '5': 4,
      '9': 3,
      '10': 'durableSequence',
      '17': true
    },
    {
      '1': 'ended_sequence',
      '3': 5,
      '4': 1,
      '5': 4,
      '9': 4,
      '10': 'endedSequence',
      '17': true
    },
    {
      '1': 'accepted_unix_ms',
      '3': 6,
      '4': 1,
      '5': 3,
      '9': 5,
      '10': 'acceptedUnixMs',
      '17': true
    },
  ],
  '8': [
    {'1': '_session_id'},
    {'1': '_accepted_sequence'},
    {'1': '_disposition'},
    {'1': '_durable_sequence'},
    {'1': '_ended_sequence'},
    {'1': '_accepted_unix_ms'},
  ],
};

/// Descriptor for `UiTelemetryReceipt`. Decode as a `google.protobuf.DescriptorProto`.
final $typed_data.Uint8List uiTelemetryReceiptDescriptor = $convert.base64Decode(
    'ChJVaVRlbGVtZXRyeVJlY2VpcHQSIgoKc2Vzc2lvbl9pZBgBIAEoCUgAUglzZXNzaW9uSWSIAQ'
    'ESMAoRYWNjZXB0ZWRfc2VxdWVuY2UYAiABKARIAVIQYWNjZXB0ZWRTZXF1ZW5jZYgBARJKCgtk'
    'aXNwb3NpdGlvbhgDIAEoDjIjLm5ldHBpbG90LnYxLlVpVGVsZW1ldHJ5RGlzcG9zaXRpb25IAl'
    'ILZGlzcG9zaXRpb26IAQESLgoQZHVyYWJsZV9zZXF1ZW5jZRgEIAEoBEgDUg9kdXJhYmxlU2Vx'
    'dWVuY2WIAQESKgoOZW5kZWRfc2VxdWVuY2UYBSABKARIBFINZW5kZWRTZXF1ZW5jZYgBARItCh'
    'BhY2NlcHRlZF91bml4X21zGAYgASgDSAVSDmFjY2VwdGVkVW5peE1ziAEBQg0KC19zZXNzaW9u'
    'X2lkQhQKEl9hY2NlcHRlZF9zZXF1ZW5jZUIOCgxfZGlzcG9zaXRpb25CEwoRX2R1cmFibGVfc2'
    'VxdWVuY2VCEQoPX2VuZGVkX3NlcXVlbmNlQhMKEV9hY2NlcHRlZF91bml4X21z');

@$core.Deprecated('Use reportUiHeartbeatResponseDescriptor instead')
const ReportUiHeartbeatResponse$json = {
  '1': 'ReportUiHeartbeatResponse',
  '2': [
    {
      '1': 'receipt',
      '3': 1,
      '4': 1,
      '5': 11,
      '6': '.netpilot.v1.UiTelemetryReceipt',
      '10': 'receipt'
    },
  ],
};

/// Descriptor for `ReportUiHeartbeatResponse`. Decode as a `google.protobuf.DescriptorProto`.
final $typed_data.Uint8List reportUiHeartbeatResponseDescriptor =
    $convert.base64Decode(
        'ChlSZXBvcnRVaUhlYXJ0YmVhdFJlc3BvbnNlEjkKB3JlY2VpcHQYASABKAsyHy5uZXRwaWxvdC'
        '52MS5VaVRlbGVtZXRyeVJlY2VpcHRSB3JlY2VpcHQ=');

@$core.Deprecated('Use reportUiSessionEndResponseDescriptor instead')
const ReportUiSessionEndResponse$json = {
  '1': 'ReportUiSessionEndResponse',
  '2': [
    {
      '1': 'receipt',
      '3': 1,
      '4': 1,
      '5': 11,
      '6': '.netpilot.v1.UiTelemetryReceipt',
      '10': 'receipt'
    },
  ],
};

/// Descriptor for `ReportUiSessionEndResponse`. Decode as a `google.protobuf.DescriptorProto`.
final $typed_data.Uint8List reportUiSessionEndResponseDescriptor =
    $convert.base64Decode(
        'ChpSZXBvcnRVaVNlc3Npb25FbmRSZXNwb25zZRI5CgdyZWNlaXB0GAEgASgLMh8ubmV0cGlsb3'
        'QudjEuVWlUZWxlbWV0cnlSZWNlaXB0UgdyZWNlaXB0');

@$core.Deprecated('Use probePathsRequestDescriptor instead')
const ProbePathsRequest$json = {
  '1': 'ProbePathsRequest',
  '2': [
    {
      '1': 'profile_id',
      '3': 1,
      '4': 1,
      '5': 9,
      '9': 0,
      '10': 'profileId',
      '17': true
    },
    {'1': 'url', '3': 2, '4': 1, '5': 9, '9': 1, '10': 'url', '17': true},
    {
      '1': 'timeout_ms',
      '3': 3,
      '4': 1,
      '5': 13,
      '9': 2,
      '10': 'timeoutMs',
      '17': true
    },
    {
      '1': 'expected',
      '3': 4,
      '4': 1,
      '5': 9,
      '9': 3,
      '10': 'expected',
      '17': true
    },
    {
      '1': 'record_samples',
      '3': 6,
      '4': 1,
      '5': 8,
      '9': 4,
      '10': 'recordSamples',
      '17': true
    },
    {
      '1': 'max_paths',
      '3': 7,
      '4': 1,
      '5': 13,
      '9': 5,
      '10': 'maxPaths',
      '17': true
    },
  ],
  '8': [
    {'1': '_profile_id'},
    {'1': '_url'},
    {'1': '_timeout_ms'},
    {'1': '_expected'},
    {'1': '_record_samples'},
    {'1': '_max_paths'},
  ],
  '9': [
    {'1': 5, '2': 6},
  ],
};

/// Descriptor for `ProbePathsRequest`. Decode as a `google.protobuf.DescriptorProto`.
final $typed_data.Uint8List probePathsRequestDescriptor = $convert.base64Decode(
    'ChFQcm9iZVBhdGhzUmVxdWVzdBIiCgpwcm9maWxlX2lkGAEgASgJSABSCXByb2ZpbGVJZIgBAR'
    'IVCgN1cmwYAiABKAlIAVIDdXJsiAEBEiIKCnRpbWVvdXRfbXMYAyABKA1IAlIJdGltZW91dE1z'
    'iAEBEh8KCGV4cGVjdGVkGAQgASgJSANSCGV4cGVjdGVkiAEBEioKDnJlY29yZF9zYW1wbGVzGA'
    'YgASgISARSDXJlY29yZFNhbXBsZXOIAQESIAoJbWF4X3BhdGhzGAcgASgNSAVSCG1heFBhdGhz'
    'iAEBQg0KC19wcm9maWxlX2lkQgYKBF91cmxCDQoLX3RpbWVvdXRfbXNCCwoJX2V4cGVjdGVkQh'
    'EKD19yZWNvcmRfc2FtcGxlc0IMCgpfbWF4X3BhdGhzSgQIBRAG');

@$core.Deprecated('Use pathProbeResultDescriptor instead')
const PathProbeResult$json = {
  '1': 'PathProbeResult',
  '2': [
    {
      '1': 'path',
      '3': 1,
      '4': 1,
      '5': 11,
      '6': '.netpilot.v1.PathRef',
      '10': 'path'
    },
    {'1': 'tag', '3': 2, '4': 1, '5': 9, '9': 0, '10': 'tag', '17': true},
    {
      '1': 'elapsed_ms',
      '3': 3,
      '4': 1,
      '5': 4,
      '9': 1,
      '10': 'elapsedMs',
      '17': true
    },
    {'1': 'ok', '3': 4, '4': 1, '5': 8, '9': 2, '10': 'ok', '17': true},
    {
      '1': 'expected',
      '3': 5,
      '4': 1,
      '5': 9,
      '9': 3,
      '10': 'expected',
      '17': true
    },
    {
      '1': 'status_code',
      '3': 6,
      '4': 1,
      '5': 13,
      '9': 4,
      '10': 'statusCode',
      '17': true
    },
    {
      '1': 'delay_ms',
      '3': 7,
      '4': 1,
      '5': 4,
      '9': 5,
      '10': 'delayMs',
      '17': true
    },
    {'1': 'error', '3': 8, '4': 1, '5': 9, '9': 6, '10': 'error', '17': true},
  ],
  '8': [
    {'1': '_tag'},
    {'1': '_elapsed_ms'},
    {'1': '_ok'},
    {'1': '_expected'},
    {'1': '_status_code'},
    {'1': '_delay_ms'},
    {'1': '_error'},
  ],
};

/// Descriptor for `PathProbeResult`. Decode as a `google.protobuf.DescriptorProto`.
final $typed_data.Uint8List pathProbeResultDescriptor = $convert.base64Decode(
    'Cg9QYXRoUHJvYmVSZXN1bHQSKAoEcGF0aBgBIAEoCzIULm5ldHBpbG90LnYxLlBhdGhSZWZSBH'
    'BhdGgSFQoDdGFnGAIgASgJSABSA3RhZ4gBARIiCgplbGFwc2VkX21zGAMgASgESAFSCWVsYXBz'
    'ZWRNc4gBARITCgJvaxgEIAEoCEgCUgJva4gBARIfCghleHBlY3RlZBgFIAEoCUgDUghleHBlY3'
    'RlZIgBARIkCgtzdGF0dXNfY29kZRgGIAEoDUgEUgpzdGF0dXNDb2RliAEBEh4KCGRlbGF5X21z'
    'GAcgASgESAVSB2RlbGF5TXOIAQESGQoFZXJyb3IYCCABKAlIBlIFZXJyb3KIAQFCBgoEX3RhZ0'
    'INCgtfZWxhcHNlZF9tc0IFCgNfb2tCCwoJX2V4cGVjdGVkQg4KDF9zdGF0dXNfY29kZUILCglf'
    'ZGVsYXlfbXNCCAoGX2Vycm9y');

@$core.Deprecated('Use probePathsResponseDescriptor instead')
const ProbePathsResponse$json = {
  '1': 'ProbePathsResponse',
  '2': [
    {
      '1': 'profile_id',
      '3': 1,
      '4': 1,
      '5': 9,
      '9': 0,
      '10': 'profileId',
      '17': true
    },
    {'1': 'url', '3': 2, '4': 1, '5': 9, '9': 1, '10': 'url', '17': true},
    {
      '1': 'timeout_ms',
      '3': 3,
      '4': 1,
      '5': 13,
      '9': 2,
      '10': 'timeoutMs',
      '17': true
    },
    {
      '1': 'expected',
      '3': 4,
      '4': 1,
      '5': 9,
      '9': 3,
      '10': 'expected',
      '17': true
    },
    {
      '1': 'path_source',
      '3': 5,
      '4': 1,
      '5': 14,
      '6': '.netpilot.v1.PathProbeSource',
      '9': 4,
      '10': 'pathSource',
      '17': true
    },
    {
      '1': 'path_count',
      '3': 6,
      '4': 1,
      '5': 13,
      '9': 5,
      '10': 'pathCount',
      '17': true
    },
    {
      '1': 'path_count_total',
      '3': 7,
      '4': 1,
      '5': 13,
      '9': 6,
      '10': 'pathCountTotal',
      '17': true
    },
    {
      '1': 'max_paths',
      '3': 8,
      '4': 1,
      '5': 13,
      '9': 7,
      '10': 'maxPaths',
      '17': true
    },
    {
      '1': 'paths_truncated',
      '3': 9,
      '4': 1,
      '5': 8,
      '9': 8,
      '10': 'pathsTruncated',
      '17': true
    },
    {
      '1': 'record_samples',
      '3': 10,
      '4': 1,
      '5': 8,
      '9': 9,
      '10': 'recordSamples',
      '17': true
    },
    {
      '1': 'sample_mode',
      '3': 11,
      '4': 1,
      '5': 14,
      '6': '.netpilot.v1.PathProbeSampleMode',
      '9': 10,
      '10': 'sampleMode',
      '17': true
    },
    {
      '1': 'samples_recorded',
      '3': 12,
      '4': 1,
      '5': 8,
      '9': 11,
      '10': 'samplesRecorded',
      '17': true
    },
    {
      '1': 'sample_count',
      '3': 13,
      '4': 1,
      '5': 13,
      '9': 12,
      '10': 'sampleCount',
      '17': true
    },
    {
      '1': 'sample_error',
      '3': 14,
      '4': 1,
      '5': 9,
      '9': 13,
      '10': 'sampleError',
      '17': true
    },
    {
      '1': 'cache_updated',
      '3': 15,
      '4': 1,
      '5': 8,
      '9': 14,
      '10': 'cacheUpdated',
      '17': true
    },
    {
      '1': 'reload_requested',
      '3': 16,
      '4': 1,
      '5': 8,
      '9': 15,
      '10': 'reloadRequested',
      '17': true
    },
    {
      '1': 'results',
      '3': 17,
      '4': 3,
      '5': 11,
      '6': '.netpilot.v1.PathProbeResult',
      '10': 'results'
    },
    {
      '1': 'provenance',
      '3': 18,
      '4': 1,
      '5': 11,
      '6': '.netpilot.v1.RuntimeEvidenceProvenance',
      '10': 'provenance'
    },
  ],
  '8': [
    {'1': '_profile_id'},
    {'1': '_url'},
    {'1': '_timeout_ms'},
    {'1': '_expected'},
    {'1': '_path_source'},
    {'1': '_path_count'},
    {'1': '_path_count_total'},
    {'1': '_max_paths'},
    {'1': '_paths_truncated'},
    {'1': '_record_samples'},
    {'1': '_sample_mode'},
    {'1': '_samples_recorded'},
    {'1': '_sample_count'},
    {'1': '_sample_error'},
    {'1': '_cache_updated'},
    {'1': '_reload_requested'},
  ],
};

/// Descriptor for `ProbePathsResponse`. Decode as a `google.protobuf.DescriptorProto`.
final $typed_data.Uint8List probePathsResponseDescriptor = $convert.base64Decode(
    'ChJQcm9iZVBhdGhzUmVzcG9uc2USIgoKcHJvZmlsZV9pZBgBIAEoCUgAUglwcm9maWxlSWSIAQ'
    'ESFQoDdXJsGAIgASgJSAFSA3VybIgBARIiCgp0aW1lb3V0X21zGAMgASgNSAJSCXRpbWVvdXRN'
    'c4gBARIfCghleHBlY3RlZBgEIAEoCUgDUghleHBlY3RlZIgBARJCCgtwYXRoX3NvdXJjZRgFIA'
    'EoDjIcLm5ldHBpbG90LnYxLlBhdGhQcm9iZVNvdXJjZUgEUgpwYXRoU291cmNliAEBEiIKCnBh'
    'dGhfY291bnQYBiABKA1IBVIJcGF0aENvdW50iAEBEi0KEHBhdGhfY291bnRfdG90YWwYByABKA'
    '1IBlIOcGF0aENvdW50VG90YWyIAQESIAoJbWF4X3BhdGhzGAggASgNSAdSCG1heFBhdGhziAEB'
    'EiwKD3BhdGhzX3RydW5jYXRlZBgJIAEoCEgIUg5wYXRoc1RydW5jYXRlZIgBARIqCg5yZWNvcm'
    'Rfc2FtcGxlcxgKIAEoCEgJUg1yZWNvcmRTYW1wbGVziAEBEkYKC3NhbXBsZV9tb2RlGAsgASgO'
    'MiAubmV0cGlsb3QudjEuUGF0aFByb2JlU2FtcGxlTW9kZUgKUgpzYW1wbGVNb2RliAEBEi4KEH'
    'NhbXBsZXNfcmVjb3JkZWQYDCABKAhIC1IPc2FtcGxlc1JlY29yZGVkiAEBEiYKDHNhbXBsZV9j'
    'b3VudBgNIAEoDUgMUgtzYW1wbGVDb3VudIgBARImCgxzYW1wbGVfZXJyb3IYDiABKAlIDVILc2'
    'FtcGxlRXJyb3KIAQESKAoNY2FjaGVfdXBkYXRlZBgPIAEoCEgOUgxjYWNoZVVwZGF0ZWSIAQES'
    'LgoQcmVsb2FkX3JlcXVlc3RlZBgQIAEoCEgPUg9yZWxvYWRSZXF1ZXN0ZWSIAQESNgoHcmVzdW'
    'x0cxgRIAMoCzIcLm5ldHBpbG90LnYxLlBhdGhQcm9iZVJlc3VsdFIHcmVzdWx0cxJGCgpwcm92'
    'ZW5hbmNlGBIgASgLMiYubmV0cGlsb3QudjEuUnVudGltZUV2aWRlbmNlUHJvdmVuYW5jZVIKcH'
    'JvdmVuYW5jZUINCgtfcHJvZmlsZV9pZEIGCgRfdXJsQg0KC190aW1lb3V0X21zQgsKCV9leHBl'
    'Y3RlZEIOCgxfcGF0aF9zb3VyY2VCDQoLX3BhdGhfY291bnRCEwoRX3BhdGhfY291bnRfdG90YW'
    'xCDAoKX21heF9wYXRoc0ISChBfcGF0aHNfdHJ1bmNhdGVkQhEKD19yZWNvcmRfc2FtcGxlc0IO'
    'Cgxfc2FtcGxlX21vZGVCEwoRX3NhbXBsZXNfcmVjb3JkZWRCDwoNX3NhbXBsZV9jb3VudEIPCg'
    '1fc2FtcGxlX2Vycm9yQhAKDl9jYWNoZV91cGRhdGVkQhMKEV9yZWxvYWRfcmVxdWVzdGVk');

@$core.Deprecated('Use activityRequestRefDescriptor instead')
const ActivityRequestRef$json = {
  '1': 'ActivityRequestRef',
  '2': [
    {
      '1': 'logical_id',
      '3': 1,
      '4': 1,
      '5': 9,
      '9': 0,
      '10': 'logicalId',
      '17': true
    },
    {
      '1': 'operation',
      '3': 2,
      '4': 1,
      '5': 14,
      '6': '.netpilot.v1.Operation',
      '9': 1,
      '10': 'operation',
      '17': true
    },
    {
      '1': 'payload_fingerprint',
      '3': 3,
      '4': 1,
      '5': 9,
      '9': 2,
      '10': 'payloadFingerprint',
      '17': true
    },
    {
      '1': 'created_unix_ms',
      '3': 4,
      '4': 1,
      '5': 3,
      '9': 3,
      '10': 'createdUnixMs',
      '17': true
    },
    {
      '1': 'expires_unix_ms',
      '3': 5,
      '4': 1,
      '5': 3,
      '9': 4,
      '10': 'expiresUnixMs',
      '17': true
    },
  ],
  '8': [
    {'1': '_logical_id'},
    {'1': '_operation'},
    {'1': '_payload_fingerprint'},
    {'1': '_created_unix_ms'},
    {'1': '_expires_unix_ms'},
  ],
};

/// Descriptor for `ActivityRequestRef`. Decode as a `google.protobuf.DescriptorProto`.
final $typed_data.Uint8List activityRequestRefDescriptor = $convert.base64Decode(
    'ChJBY3Rpdml0eVJlcXVlc3RSZWYSIgoKbG9naWNhbF9pZBgBIAEoCUgAUglsb2dpY2FsSWSIAQ'
    'ESOQoJb3BlcmF0aW9uGAIgASgOMhYubmV0cGlsb3QudjEuT3BlcmF0aW9uSAFSCW9wZXJhdGlv'
    'bogBARI0ChNwYXlsb2FkX2ZpbmdlcnByaW50GAMgASgJSAJSEnBheWxvYWRGaW5nZXJwcmludI'
    'gBARIrCg9jcmVhdGVkX3VuaXhfbXMYBCABKANIA1INY3JlYXRlZFVuaXhNc4gBARIrCg9leHBp'
    'cmVzX3VuaXhfbXMYBSABKANIBFINZXhwaXJlc1VuaXhNc4gBAUINCgtfbG9naWNhbF9pZEIMCg'
    'pfb3BlcmF0aW9uQhYKFF9wYXlsb2FkX2ZpbmdlcnByaW50QhIKEF9jcmVhdGVkX3VuaXhfbXNC'
    'EgoQX2V4cGlyZXNfdW5peF9tcw==');

@$core.Deprecated('Use activityResumeFenceDescriptor instead')
const ActivityResumeFence$json = {
  '1': 'ActivityResumeFence',
  '2': [
    {
      '1': 'activity_generation',
      '3': 1,
      '4': 1,
      '5': 4,
      '9': 0,
      '10': 'activityGeneration',
      '17': true
    },
    {
      '1': 'resume_sequence',
      '3': 2,
      '4': 1,
      '5': 4,
      '9': 1,
      '10': 'resumeSequence',
      '17': true
    },
  ],
  '8': [
    {'1': '_activity_generation'},
    {'1': '_resume_sequence'},
  ],
};

/// Descriptor for `ActivityResumeFence`. Decode as a `google.protobuf.DescriptorProto`.
final $typed_data.Uint8List activityResumeFenceDescriptor = $convert.base64Decode(
    'ChNBY3Rpdml0eVJlc3VtZUZlbmNlEjQKE2FjdGl2aXR5X2dlbmVyYXRpb24YASABKARIAFISYW'
    'N0aXZpdHlHZW5lcmF0aW9uiAEBEiwKD3Jlc3VtZV9zZXF1ZW5jZRgCIAEoBEgBUg5yZXN1bWVT'
    'ZXF1ZW5jZYgBAUIWChRfYWN0aXZpdHlfZ2VuZXJhdGlvbkISChBfcmVzdW1lX3NlcXVlbmNl');

@$core.Deprecated('Use activityRequestReceiptDescriptor instead')
const ActivityRequestReceipt$json = {
  '1': 'ActivityRequestReceipt',
  '2': [
    {
      '1': 'ref',
      '3': 1,
      '4': 1,
      '5': 11,
      '6': '.netpilot.v1.ActivityRequestRef',
      '10': 'ref'
    },
    {
      '1': 'state',
      '3': 2,
      '4': 1,
      '5': 14,
      '6': '.netpilot.v1.ActivityRequestState',
      '9': 0,
      '10': 'state',
      '17': true
    },
    {
      '1': 'replayed',
      '3': 3,
      '4': 1,
      '5': 8,
      '9': 1,
      '10': 'replayed',
      '17': true
    },
    {
      '1': 'updated_unix_ms',
      '3': 4,
      '4': 1,
      '5': 3,
      '9': 2,
      '10': 'updatedUnixMs',
      '17': true
    },
    {
      '1': 'terminal_unix_ms',
      '3': 5,
      '4': 1,
      '5': 3,
      '9': 3,
      '10': 'terminalUnixMs',
      '17': true
    },
    {
      '1': 'terminal_error',
      '3': 6,
      '4': 1,
      '5': 11,
      '6': '.netpilot.v1.StructuredError',
      '10': 'terminalError'
    },
  ],
  '8': [
    {'1': '_state'},
    {'1': '_replayed'},
    {'1': '_updated_unix_ms'},
    {'1': '_terminal_unix_ms'},
  ],
};

/// Descriptor for `ActivityRequestReceipt`. Decode as a `google.protobuf.DescriptorProto`.
final $typed_data.Uint8List activityRequestReceiptDescriptor = $convert.base64Decode(
    'ChZBY3Rpdml0eVJlcXVlc3RSZWNlaXB0EjEKA3JlZhgBIAEoCzIfLm5ldHBpbG90LnYxLkFjdG'
    'l2aXR5UmVxdWVzdFJlZlIDcmVmEjwKBXN0YXRlGAIgASgOMiEubmV0cGlsb3QudjEuQWN0aXZp'
    'dHlSZXF1ZXN0U3RhdGVIAFIFc3RhdGWIAQESHwoIcmVwbGF5ZWQYAyABKAhIAVIIcmVwbGF5ZW'
    'SIAQESKwoPdXBkYXRlZF91bml4X21zGAQgASgDSAJSDXVwZGF0ZWRVbml4TXOIAQESLQoQdGVy'
    'bWluYWxfdW5peF9tcxgFIAEoA0gDUg50ZXJtaW5hbFVuaXhNc4gBARJDCg50ZXJtaW5hbF9lcn'
    'JvchgGIAEoCzIcLm5ldHBpbG90LnYxLlN0cnVjdHVyZWRFcnJvclINdGVybWluYWxFcnJvckII'
    'CgZfc3RhdGVCCwoJX3JlcGxheWVkQhIKEF91cGRhdGVkX3VuaXhfbXNCEwoRX3Rlcm1pbmFsX3'
    'VuaXhfbXM=');

@$core.Deprecated('Use queryActivityRequestDescriptor instead')
const QueryActivityRequest$json = {
  '1': 'QueryActivityRequest',
  '2': [
    {
      '1': 'ref',
      '3': 1,
      '4': 1,
      '5': 11,
      '6': '.netpilot.v1.ActivityRequestRef',
      '10': 'ref'
    },
  ],
};

/// Descriptor for `QueryActivityRequest`. Decode as a `google.protobuf.DescriptorProto`.
final $typed_data.Uint8List queryActivityRequestDescriptor = $convert.base64Decode(
    'ChRRdWVyeUFjdGl2aXR5UmVxdWVzdBIxCgNyZWYYASABKAsyHy5uZXRwaWxvdC52MS5BY3Rpdm'
    'l0eVJlcXVlc3RSZWZSA3JlZg==');

@$core.Deprecated('Use activityRequestCancelledDescriptor instead')
const ActivityRequestCancelled$json = {
  '1': 'ActivityRequestCancelled',
  '2': [
    {'1': 'reason', '3': 1, '4': 1, '5': 9, '9': 0, '10': 'reason', '17': true},
  ],
  '8': [
    {'1': '_reason'},
  ],
};

/// Descriptor for `ActivityRequestCancelled`. Decode as a `google.protobuf.DescriptorProto`.
final $typed_data.Uint8List activityRequestCancelledDescriptor =
    $convert.base64Decode(
        'ChhBY3Rpdml0eVJlcXVlc3RDYW5jZWxsZWQSGwoGcmVhc29uGAEgASgJSABSBnJlYXNvbogBAU'
        'IJCgdfcmVhc29u');

@$core.Deprecated('Use activityRequestExpiredDescriptor instead')
const ActivityRequestExpired$json = {
  '1': 'ActivityRequestExpired',
  '2': [
    {
      '1': 'expired_unix_ms',
      '3': 1,
      '4': 1,
      '5': 3,
      '9': 0,
      '10': 'expiredUnixMs',
      '17': true
    },
  ],
  '8': [
    {'1': '_expired_unix_ms'},
  ],
};

/// Descriptor for `ActivityRequestExpired`. Decode as a `google.protobuf.DescriptorProto`.
final $typed_data.Uint8List activityRequestExpiredDescriptor =
    $convert.base64Decode(
        'ChZBY3Rpdml0eVJlcXVlc3RFeHBpcmVkEisKD2V4cGlyZWRfdW5peF9tcxgBIAEoA0gAUg1leH'
        'BpcmVkVW5peE1ziAEBQhIKEF9leHBpcmVkX3VuaXhfbXM=');

@$core.Deprecated(
    'Use beginEnsureNotificationPermissionRequestDescriptor instead')
const BeginEnsureNotificationPermissionRequest$json = {
  '1': 'BeginEnsureNotificationPermissionRequest',
  '2': [
    {
      '1': 'ref',
      '3': 1,
      '4': 1,
      '5': 11,
      '6': '.netpilot.v1.ActivityRequestRef',
      '10': 'ref'
    },
  ],
};

/// Descriptor for `BeginEnsureNotificationPermissionRequest`. Decode as a `google.protobuf.DescriptorProto`.
final $typed_data.Uint8List beginEnsureNotificationPermissionRequestDescriptor =
    $convert.base64Decode(
        'CihCZWdpbkVuc3VyZU5vdGlmaWNhdGlvblBlcm1pc3Npb25SZXF1ZXN0EjEKA3JlZhgBIAEoCz'
        'IfLm5ldHBpbG90LnYxLkFjdGl2aXR5UmVxdWVzdFJlZlIDcmVm');

@$core.Deprecated('Use ensureNotificationPermissionRequestDescriptor instead')
const EnsureNotificationPermissionRequest$json = {
  '1': 'EnsureNotificationPermissionRequest',
  '2': [
    {
      '1': 'begin',
      '3': 1,
      '4': 1,
      '5': 11,
      '6': '.netpilot.v1.BeginEnsureNotificationPermissionRequest',
      '9': 0,
      '10': 'begin'
    },
    {
      '1': 'query',
      '3': 2,
      '4': 1,
      '5': 11,
      '6': '.netpilot.v1.QueryActivityRequest',
      '9': 0,
      '10': 'query'
    },
  ],
  '8': [
    {'1': 'action'},
  ],
};

/// Descriptor for `EnsureNotificationPermissionRequest`. Decode as a `google.protobuf.DescriptorProto`.
final $typed_data.Uint8List ensureNotificationPermissionRequestDescriptor =
    $convert.base64Decode(
        'CiNFbnN1cmVOb3RpZmljYXRpb25QZXJtaXNzaW9uUmVxdWVzdBJNCgViZWdpbhgBIAEoCzI1Lm'
        '5ldHBpbG90LnYxLkJlZ2luRW5zdXJlTm90aWZpY2F0aW9uUGVybWlzc2lvblJlcXVlc3RIAFIF'
        'YmVnaW4SOQoFcXVlcnkYAiABKAsyIS5uZXRwaWxvdC52MS5RdWVyeUFjdGl2aXR5UmVxdWVzdE'
        'gAUgVxdWVyeUIICgZhY3Rpb24=');

@$core.Deprecated('Use ensureNotificationPermissionResponseDescriptor instead')
const EnsureNotificationPermissionResponse$json = {
  '1': 'EnsureNotificationPermissionResponse',
  '2': [
    {
      '1': 'receipt',
      '3': 1,
      '4': 1,
      '5': 11,
      '6': '.netpilot.v1.ActivityRequestReceipt',
      '10': 'receipt'
    },
    {
      '1': 'completed',
      '3': 2,
      '4': 1,
      '5': 11,
      '6': '.netpilot.v1.NotificationPermissionStatusResponse',
      '9': 0,
      '10': 'completed'
    },
    {
      '1': 'cancelled',
      '3': 3,
      '4': 1,
      '5': 11,
      '6': '.netpilot.v1.ActivityRequestCancelled',
      '9': 0,
      '10': 'cancelled'
    },
    {
      '1': 'expired',
      '3': 4,
      '4': 1,
      '5': 11,
      '6': '.netpilot.v1.ActivityRequestExpired',
      '9': 0,
      '10': 'expired'
    },
  ],
  '8': [
    {'1': 'outcome'},
  ],
};

/// Descriptor for `EnsureNotificationPermissionResponse`. Decode as a `google.protobuf.DescriptorProto`.
final $typed_data.Uint8List ensureNotificationPermissionResponseDescriptor = $convert.base64Decode(
    'CiRFbnN1cmVOb3RpZmljYXRpb25QZXJtaXNzaW9uUmVzcG9uc2USPQoHcmVjZWlwdBgBIAEoCz'
    'IjLm5ldHBpbG90LnYxLkFjdGl2aXR5UmVxdWVzdFJlY2VpcHRSB3JlY2VpcHQSUQoJY29tcGxl'
    'dGVkGAIgASgLMjEubmV0cGlsb3QudjEuTm90aWZpY2F0aW9uUGVybWlzc2lvblN0YXR1c1Jlc3'
    'BvbnNlSABSCWNvbXBsZXRlZBJFCgljYW5jZWxsZWQYAyABKAsyJS5uZXRwaWxvdC52MS5BY3Rp'
    'dml0eVJlcXVlc3RDYW5jZWxsZWRIAFIJY2FuY2VsbGVkEj8KB2V4cGlyZWQYBCABKAsyIy5uZX'
    'RwaWxvdC52MS5BY3Rpdml0eVJlcXVlc3RFeHBpcmVkSABSB2V4cGlyZWRCCQoHb3V0Y29tZQ==');

@$core.Deprecated('Use beginOpenSettingsRequestDescriptor instead')
const BeginOpenSettingsRequest$json = {
  '1': 'BeginOpenSettingsRequest',
  '2': [
    {
      '1': 'ref',
      '3': 1,
      '4': 1,
      '5': 11,
      '6': '.netpilot.v1.ActivityRequestRef',
      '10': 'ref'
    },
    {
      '1': 'destination',
      '3': 2,
      '4': 1,
      '5': 14,
      '6': '.netpilot.v1.SettingsDestination',
      '9': 0,
      '10': 'destination',
      '17': true
    },
  ],
  '8': [
    {'1': '_destination'},
  ],
};

/// Descriptor for `BeginOpenSettingsRequest`. Decode as a `google.protobuf.DescriptorProto`.
final $typed_data.Uint8List beginOpenSettingsRequestDescriptor = $convert.base64Decode(
    'ChhCZWdpbk9wZW5TZXR0aW5nc1JlcXVlc3QSMQoDcmVmGAEgASgLMh8ubmV0cGlsb3QudjEuQW'
    'N0aXZpdHlSZXF1ZXN0UmVmUgNyZWYSRwoLZGVzdGluYXRpb24YAiABKA4yIC5uZXRwaWxvdC52'
    'MS5TZXR0aW5nc0Rlc3RpbmF0aW9uSABSC2Rlc3RpbmF0aW9uiAEBQg4KDF9kZXN0aW5hdGlvbg'
    '==');

@$core.Deprecated('Use openSettingsRequestDescriptor instead')
const OpenSettingsRequest$json = {
  '1': 'OpenSettingsRequest',
  '2': [
    {
      '1': 'begin',
      '3': 1,
      '4': 1,
      '5': 11,
      '6': '.netpilot.v1.BeginOpenSettingsRequest',
      '9': 0,
      '10': 'begin'
    },
    {
      '1': 'query',
      '3': 2,
      '4': 1,
      '5': 11,
      '6': '.netpilot.v1.QueryActivityRequest',
      '9': 0,
      '10': 'query'
    },
  ],
  '8': [
    {'1': 'action'},
  ],
};

/// Descriptor for `OpenSettingsRequest`. Decode as a `google.protobuf.DescriptorProto`.
final $typed_data.Uint8List openSettingsRequestDescriptor = $convert.base64Decode(
    'ChNPcGVuU2V0dGluZ3NSZXF1ZXN0Ej0KBWJlZ2luGAEgASgLMiUubmV0cGlsb3QudjEuQmVnaW'
    '5PcGVuU2V0dGluZ3NSZXF1ZXN0SABSBWJlZ2luEjkKBXF1ZXJ5GAIgASgLMiEubmV0cGlsb3Qu'
    'djEuUXVlcnlBY3Rpdml0eVJlcXVlc3RIAFIFcXVlcnlCCAoGYWN0aW9u');

@$core.Deprecated('Use settingsActivityStatusDescriptor instead')
const SettingsActivityStatus$json = {
  '1': 'SettingsActivityStatus',
  '2': [
    {
      '1': 'requested_destination',
      '3': 1,
      '4': 1,
      '5': 14,
      '6': '.netpilot.v1.SettingsDestination',
      '9': 0,
      '10': 'requestedDestination',
      '17': true
    },
    {
      '1': 'launched_destination',
      '3': 2,
      '4': 1,
      '5': 14,
      '6': '.netpilot.v1.SettingsDestination',
      '9': 1,
      '10': 'launchedDestination',
      '17': true
    },
    {
      '1': 'requested',
      '3': 3,
      '4': 1,
      '5': 8,
      '9': 2,
      '10': 'requested',
      '17': true
    },
    {
      '1': 'launched',
      '3': 4,
      '4': 1,
      '5': 8,
      '9': 3,
      '10': 'launched',
      '17': true
    },
    {
      '1': 'launch_fence',
      '3': 5,
      '4': 1,
      '5': 11,
      '6': '.netpilot.v1.ActivityResumeFence',
      '10': 'launchFence'
    },
    {
      '1': 'resumed_fence',
      '3': 6,
      '4': 1,
      '5': 11,
      '6': '.netpilot.v1.ActivityResumeFence',
      '10': 'resumedFence'
    },
  ],
  '8': [
    {'1': '_requested_destination'},
    {'1': '_launched_destination'},
    {'1': '_requested'},
    {'1': '_launched'},
  ],
};

/// Descriptor for `SettingsActivityStatus`. Decode as a `google.protobuf.DescriptorProto`.
final $typed_data.Uint8List settingsActivityStatusDescriptor = $convert.base64Decode(
    'ChZTZXR0aW5nc0FjdGl2aXR5U3RhdHVzEloKFXJlcXVlc3RlZF9kZXN0aW5hdGlvbhgBIAEoDj'
    'IgLm5ldHBpbG90LnYxLlNldHRpbmdzRGVzdGluYXRpb25IAFIUcmVxdWVzdGVkRGVzdGluYXRp'
    'b26IAQESWAoUbGF1bmNoZWRfZGVzdGluYXRpb24YAiABKA4yIC5uZXRwaWxvdC52MS5TZXR0aW'
    '5nc0Rlc3RpbmF0aW9uSAFSE2xhdW5jaGVkRGVzdGluYXRpb26IAQESIQoJcmVxdWVzdGVkGAMg'
    'ASgISAJSCXJlcXVlc3RlZIgBARIfCghsYXVuY2hlZBgEIAEoCEgDUghsYXVuY2hlZIgBARJDCg'
    'xsYXVuY2hfZmVuY2UYBSABKAsyIC5uZXRwaWxvdC52MS5BY3Rpdml0eVJlc3VtZUZlbmNlUgts'
    'YXVuY2hGZW5jZRJFCg1yZXN1bWVkX2ZlbmNlGAYgASgLMiAubmV0cGlsb3QudjEuQWN0aXZpdH'
    'lSZXN1bWVGZW5jZVIMcmVzdW1lZEZlbmNlQhgKFl9yZXF1ZXN0ZWRfZGVzdGluYXRpb25CFwoV'
    'X2xhdW5jaGVkX2Rlc3RpbmF0aW9uQgwKCl9yZXF1ZXN0ZWRCCwoJX2xhdW5jaGVk');

@$core.Deprecated('Use settingsActivityCompletedDescriptor instead')
const SettingsActivityCompleted$json = {
  '1': 'SettingsActivityCompleted',
};

/// Descriptor for `SettingsActivityCompleted`. Decode as a `google.protobuf.DescriptorProto`.
final $typed_data.Uint8List settingsActivityCompletedDescriptor =
    $convert.base64Decode('ChlTZXR0aW5nc0FjdGl2aXR5Q29tcGxldGVk');

@$core.Deprecated('Use openSettingsResponseDescriptor instead')
const OpenSettingsResponse$json = {
  '1': 'OpenSettingsResponse',
  '2': [
    {
      '1': 'receipt',
      '3': 1,
      '4': 1,
      '5': 11,
      '6': '.netpilot.v1.ActivityRequestReceipt',
      '10': 'receipt'
    },
    {
      '1': 'activity',
      '3': 2,
      '4': 1,
      '5': 11,
      '6': '.netpilot.v1.SettingsActivityStatus',
      '10': 'activity'
    },
    {
      '1': 'completed',
      '3': 3,
      '4': 1,
      '5': 11,
      '6': '.netpilot.v1.SettingsActivityCompleted',
      '9': 0,
      '10': 'completed'
    },
    {
      '1': 'cancelled',
      '3': 4,
      '4': 1,
      '5': 11,
      '6': '.netpilot.v1.ActivityRequestCancelled',
      '9': 0,
      '10': 'cancelled'
    },
    {
      '1': 'expired',
      '3': 5,
      '4': 1,
      '5': 11,
      '6': '.netpilot.v1.ActivityRequestExpired',
      '9': 0,
      '10': 'expired'
    },
  ],
  '8': [
    {'1': 'outcome'},
  ],
};

/// Descriptor for `OpenSettingsResponse`. Decode as a `google.protobuf.DescriptorProto`.
final $typed_data.Uint8List openSettingsResponseDescriptor = $convert.base64Decode(
    'ChRPcGVuU2V0dGluZ3NSZXNwb25zZRI9CgdyZWNlaXB0GAEgASgLMiMubmV0cGlsb3QudjEuQW'
    'N0aXZpdHlSZXF1ZXN0UmVjZWlwdFIHcmVjZWlwdBI/CghhY3Rpdml0eRgCIAEoCzIjLm5ldHBp'
    'bG90LnYxLlNldHRpbmdzQWN0aXZpdHlTdGF0dXNSCGFjdGl2aXR5EkYKCWNvbXBsZXRlZBgDIA'
    'EoCzImLm5ldHBpbG90LnYxLlNldHRpbmdzQWN0aXZpdHlDb21wbGV0ZWRIAFIJY29tcGxldGVk'
    'EkUKCWNhbmNlbGxlZBgEIAEoCzIlLm5ldHBpbG90LnYxLkFjdGl2aXR5UmVxdWVzdENhbmNlbG'
    'xlZEgAUgljYW5jZWxsZWQSPwoHZXhwaXJlZBgFIAEoCzIjLm5ldHBpbG90LnYxLkFjdGl2aXR5'
    'UmVxdWVzdEV4cGlyZWRIAFIHZXhwaXJlZEIJCgdvdXRjb21l');

@$core.Deprecated('Use diagnosticsExportManifestDescriptor instead')
const DiagnosticsExportManifest$json = {
  '1': 'DiagnosticsExportManifest',
  '2': [
    {
      '1': 'file_name',
      '3': 1,
      '4': 1,
      '5': 9,
      '9': 0,
      '10': 'fileName',
      '17': true
    },
    {
      '1': 'media_type',
      '3': 2,
      '4': 1,
      '5': 9,
      '9': 1,
      '10': 'mediaType',
      '17': true
    },
    {
      '1': 'content_size_bytes',
      '3': 3,
      '4': 1,
      '5': 4,
      '9': 2,
      '10': 'contentSizeBytes',
      '17': true
    },
    {
      '1': 'content_sha256',
      '3': 4,
      '4': 1,
      '5': 9,
      '9': 3,
      '10': 'contentSha256',
      '17': true
    },
    {
      '1': 'chunk_count',
      '3': 5,
      '4': 1,
      '5': 13,
      '9': 4,
      '10': 'chunkCount',
      '17': true
    },
  ],
  '8': [
    {'1': '_file_name'},
    {'1': '_media_type'},
    {'1': '_content_size_bytes'},
    {'1': '_content_sha256'},
    {'1': '_chunk_count'},
  ],
};

/// Descriptor for `DiagnosticsExportManifest`. Decode as a `google.protobuf.DescriptorProto`.
final $typed_data.Uint8List diagnosticsExportManifestDescriptor = $convert.base64Decode(
    'ChlEaWFnbm9zdGljc0V4cG9ydE1hbmlmZXN0EiAKCWZpbGVfbmFtZRgBIAEoCUgAUghmaWxlTm'
    'FtZYgBARIiCgptZWRpYV90eXBlGAIgASgJSAFSCW1lZGlhVHlwZYgBARIxChJjb250ZW50X3Np'
    'emVfYnl0ZXMYAyABKARIAlIQY29udGVudFNpemVCeXRlc4gBARIqCg5jb250ZW50X3NoYTI1Nh'
    'gEIAEoCUgDUg1jb250ZW50U2hhMjU2iAEBEiQKC2NodW5rX2NvdW50GAUgASgNSARSCmNodW5r'
    'Q291bnSIAQFCDAoKX2ZpbGVfbmFtZUINCgtfbWVkaWFfdHlwZUIVChNfY29udGVudF9zaXplX2'
    'J5dGVzQhEKD19jb250ZW50X3NoYTI1NkIOCgxfY2h1bmtfY291bnQ=');

@$core.Deprecated('Use diagnosticsExportChunkDescriptor instead')
const DiagnosticsExportChunk$json = {
  '1': 'DiagnosticsExportChunk',
  '2': [
    {'1': 'index', '3': 1, '4': 1, '5': 13, '9': 0, '10': 'index', '17': true},
    {'1': 'data', '3': 2, '4': 1, '5': 12, '9': 1, '10': 'data', '17': true},
    {
      '1': 'data_sha256',
      '3': 3,
      '4': 1,
      '5': 9,
      '9': 2,
      '10': 'dataSha256',
      '17': true
    },
  ],
  '8': [
    {'1': '_index'},
    {'1': '_data'},
    {'1': '_data_sha256'},
  ],
};

/// Descriptor for `DiagnosticsExportChunk`. Decode as a `google.protobuf.DescriptorProto`.
final $typed_data.Uint8List diagnosticsExportChunkDescriptor = $convert.base64Decode(
    'ChZEaWFnbm9zdGljc0V4cG9ydENodW5rEhkKBWluZGV4GAEgASgNSABSBWluZGV4iAEBEhcKBG'
    'RhdGEYAiABKAxIAVIEZGF0YYgBARIkCgtkYXRhX3NoYTI1NhgDIAEoCUgCUgpkYXRhU2hhMjU2'
    'iAEBQggKBl9pbmRleEIHCgVfZGF0YUIOCgxfZGF0YV9zaGEyNTY=');

@$core.Deprecated('Use beginExportDiagnosticsRequestDescriptor instead')
const BeginExportDiagnosticsRequest$json = {
  '1': 'BeginExportDiagnosticsRequest',
  '2': [
    {
      '1': 'ref',
      '3': 1,
      '4': 1,
      '5': 11,
      '6': '.netpilot.v1.ActivityRequestRef',
      '10': 'ref'
    },
    {
      '1': 'manifest',
      '3': 2,
      '4': 1,
      '5': 11,
      '6': '.netpilot.v1.DiagnosticsExportManifest',
      '10': 'manifest'
    },
    {
      '1': 'first_chunk',
      '3': 3,
      '4': 1,
      '5': 11,
      '6': '.netpilot.v1.DiagnosticsExportChunk',
      '10': 'firstChunk'
    },
  ],
};

/// Descriptor for `BeginExportDiagnosticsRequest`. Decode as a `google.protobuf.DescriptorProto`.
final $typed_data.Uint8List beginExportDiagnosticsRequestDescriptor = $convert.base64Decode(
    'Ch1CZWdpbkV4cG9ydERpYWdub3N0aWNzUmVxdWVzdBIxCgNyZWYYASABKAsyHy5uZXRwaWxvdC'
    '52MS5BY3Rpdml0eVJlcXVlc3RSZWZSA3JlZhJCCghtYW5pZmVzdBgCIAEoCzImLm5ldHBpbG90'
    'LnYxLkRpYWdub3N0aWNzRXhwb3J0TWFuaWZlc3RSCG1hbmlmZXN0EkQKC2ZpcnN0X2NodW5rGA'
    'MgASgLMiMubmV0cGlsb3QudjEuRGlhZ25vc3RpY3NFeHBvcnRDaHVua1IKZmlyc3RDaHVuaw==');

@$core.Deprecated('Use appendDiagnosticsExportChunkRequestDescriptor instead')
const AppendDiagnosticsExportChunkRequest$json = {
  '1': 'AppendDiagnosticsExportChunkRequest',
  '2': [
    {
      '1': 'ref',
      '3': 1,
      '4': 1,
      '5': 11,
      '6': '.netpilot.v1.ActivityRequestRef',
      '10': 'ref'
    },
    {
      '1': 'chunk',
      '3': 2,
      '4': 1,
      '5': 11,
      '6': '.netpilot.v1.DiagnosticsExportChunk',
      '10': 'chunk'
    },
  ],
};

/// Descriptor for `AppendDiagnosticsExportChunkRequest`. Decode as a `google.protobuf.DescriptorProto`.
final $typed_data.Uint8List appendDiagnosticsExportChunkRequestDescriptor =
    $convert.base64Decode(
        'CiNBcHBlbmREaWFnbm9zdGljc0V4cG9ydENodW5rUmVxdWVzdBIxCgNyZWYYASABKAsyHy5uZX'
        'RwaWxvdC52MS5BY3Rpdml0eVJlcXVlc3RSZWZSA3JlZhI5CgVjaHVuaxgCIAEoCzIjLm5ldHBp'
        'bG90LnYxLkRpYWdub3N0aWNzRXhwb3J0Q2h1bmtSBWNodW5r');

@$core.Deprecated('Use exportDiagnosticsRequestDescriptor instead')
const ExportDiagnosticsRequest$json = {
  '1': 'ExportDiagnosticsRequest',
  '2': [
    {
      '1': 'begin',
      '3': 1,
      '4': 1,
      '5': 11,
      '6': '.netpilot.v1.BeginExportDiagnosticsRequest',
      '9': 0,
      '10': 'begin'
    },
    {
      '1': 'append_chunk',
      '3': 2,
      '4': 1,
      '5': 11,
      '6': '.netpilot.v1.AppendDiagnosticsExportChunkRequest',
      '9': 0,
      '10': 'appendChunk'
    },
    {
      '1': 'query',
      '3': 3,
      '4': 1,
      '5': 11,
      '6': '.netpilot.v1.QueryActivityRequest',
      '9': 0,
      '10': 'query'
    },
  ],
  '8': [
    {'1': 'action'},
  ],
};

/// Descriptor for `ExportDiagnosticsRequest`. Decode as a `google.protobuf.DescriptorProto`.
final $typed_data.Uint8List exportDiagnosticsRequestDescriptor = $convert.base64Decode(
    'ChhFeHBvcnREaWFnbm9zdGljc1JlcXVlc3QSQgoFYmVnaW4YASABKAsyKi5uZXRwaWxvdC52MS'
    '5CZWdpbkV4cG9ydERpYWdub3N0aWNzUmVxdWVzdEgAUgViZWdpbhJVCgxhcHBlbmRfY2h1bmsY'
    'AiABKAsyMC5uZXRwaWxvdC52MS5BcHBlbmREaWFnbm9zdGljc0V4cG9ydENodW5rUmVxdWVzdE'
    'gAUgthcHBlbmRDaHVuaxI5CgVxdWVyeRgDIAEoCzIhLm5ldHBpbG90LnYxLlF1ZXJ5QWN0aXZp'
    'dHlSZXF1ZXN0SABSBXF1ZXJ5QggKBmFjdGlvbg==');

@$core.Deprecated('Use diagnosticsExportProgressDescriptor instead')
const DiagnosticsExportProgress$json = {
  '1': 'DiagnosticsExportProgress',
  '2': [
    {
      '1': 'manifest',
      '3': 1,
      '4': 1,
      '5': 11,
      '6': '.netpilot.v1.DiagnosticsExportManifest',
      '10': 'manifest'
    },
    {
      '1': 'chunks_received',
      '3': 2,
      '4': 1,
      '5': 13,
      '9': 0,
      '10': 'chunksReceived',
      '17': true
    },
    {
      '1': 'bytes_received',
      '3': 3,
      '4': 1,
      '5': 4,
      '9': 1,
      '10': 'bytesReceived',
      '17': true
    },
  ],
  '8': [
    {'1': '_chunks_received'},
    {'1': '_bytes_received'},
  ],
};

/// Descriptor for `DiagnosticsExportProgress`. Decode as a `google.protobuf.DescriptorProto`.
final $typed_data.Uint8List diagnosticsExportProgressDescriptor = $convert.base64Decode(
    'ChlEaWFnbm9zdGljc0V4cG9ydFByb2dyZXNzEkIKCG1hbmlmZXN0GAEgASgLMiYubmV0cGlsb3'
    'QudjEuRGlhZ25vc3RpY3NFeHBvcnRNYW5pZmVzdFIIbWFuaWZlc3QSLAoPY2h1bmtzX3JlY2Vp'
    'dmVkGAIgASgNSABSDmNodW5rc1JlY2VpdmVkiAEBEioKDmJ5dGVzX3JlY2VpdmVkGAMgASgESA'
    'FSDWJ5dGVzUmVjZWl2ZWSIAQFCEgoQX2NodW5rc19yZWNlaXZlZEIRCg9fYnl0ZXNfcmVjZWl2'
    'ZWQ=');

@$core.Deprecated('Use diagnosticsExportCompletedDescriptor instead')
const DiagnosticsExportCompleted$json = {
  '1': 'DiagnosticsExportCompleted',
  '2': [
    {
      '1': 'file_name',
      '3': 1,
      '4': 1,
      '5': 9,
      '9': 0,
      '10': 'fileName',
      '17': true
    },
    {
      '1': 'destination_uri',
      '3': 2,
      '4': 1,
      '5': 9,
      '9': 1,
      '10': 'destinationUri',
      '17': true
    },
    {
      '1': 'bytes_written',
      '3': 3,
      '4': 1,
      '5': 4,
      '9': 2,
      '10': 'bytesWritten',
      '17': true
    },
    {
      '1': 'content_sha256',
      '3': 4,
      '4': 1,
      '5': 9,
      '9': 3,
      '10': 'contentSha256',
      '17': true
    },
  ],
  '8': [
    {'1': '_file_name'},
    {'1': '_destination_uri'},
    {'1': '_bytes_written'},
    {'1': '_content_sha256'},
  ],
};

/// Descriptor for `DiagnosticsExportCompleted`. Decode as a `google.protobuf.DescriptorProto`.
final $typed_data.Uint8List diagnosticsExportCompletedDescriptor = $convert.base64Decode(
    'ChpEaWFnbm9zdGljc0V4cG9ydENvbXBsZXRlZBIgCglmaWxlX25hbWUYASABKAlIAFIIZmlsZU'
    '5hbWWIAQESLAoPZGVzdGluYXRpb25fdXJpGAIgASgJSAFSDmRlc3RpbmF0aW9uVXJpiAEBEigK'
    'DWJ5dGVzX3dyaXR0ZW4YAyABKARIAlIMYnl0ZXNXcml0dGVuiAEBEioKDmNvbnRlbnRfc2hhMj'
    'U2GAQgASgJSANSDWNvbnRlbnRTaGEyNTaIAQFCDAoKX2ZpbGVfbmFtZUISChBfZGVzdGluYXRp'
    'b25fdXJpQhAKDl9ieXRlc193cml0dGVuQhEKD19jb250ZW50X3NoYTI1Ng==');

@$core.Deprecated('Use exportDiagnosticsResponseDescriptor instead')
const ExportDiagnosticsResponse$json = {
  '1': 'ExportDiagnosticsResponse',
  '2': [
    {
      '1': 'receipt',
      '3': 1,
      '4': 1,
      '5': 11,
      '6': '.netpilot.v1.ActivityRequestReceipt',
      '10': 'receipt'
    },
    {
      '1': 'progress',
      '3': 2,
      '4': 1,
      '5': 11,
      '6': '.netpilot.v1.DiagnosticsExportProgress',
      '10': 'progress'
    },
    {
      '1': 'completed',
      '3': 3,
      '4': 1,
      '5': 11,
      '6': '.netpilot.v1.DiagnosticsExportCompleted',
      '9': 0,
      '10': 'completed'
    },
    {
      '1': 'cancelled',
      '3': 4,
      '4': 1,
      '5': 11,
      '6': '.netpilot.v1.ActivityRequestCancelled',
      '9': 0,
      '10': 'cancelled'
    },
    {
      '1': 'expired',
      '3': 5,
      '4': 1,
      '5': 11,
      '6': '.netpilot.v1.ActivityRequestExpired',
      '9': 0,
      '10': 'expired'
    },
  ],
  '8': [
    {'1': 'outcome'},
  ],
};

/// Descriptor for `ExportDiagnosticsResponse`. Decode as a `google.protobuf.DescriptorProto`.
final $typed_data.Uint8List exportDiagnosticsResponseDescriptor = $convert.base64Decode(
    'ChlFeHBvcnREaWFnbm9zdGljc1Jlc3BvbnNlEj0KB3JlY2VpcHQYASABKAsyIy5uZXRwaWxvdC'
    '52MS5BY3Rpdml0eVJlcXVlc3RSZWNlaXB0UgdyZWNlaXB0EkIKCHByb2dyZXNzGAIgASgLMiYu'
    'bmV0cGlsb3QudjEuRGlhZ25vc3RpY3NFeHBvcnRQcm9ncmVzc1IIcHJvZ3Jlc3MSRwoJY29tcG'
    'xldGVkGAMgASgLMicubmV0cGlsb3QudjEuRGlhZ25vc3RpY3NFeHBvcnRDb21wbGV0ZWRIAFIJ'
    'Y29tcGxldGVkEkUKCWNhbmNlbGxlZBgEIAEoCzIlLm5ldHBpbG90LnYxLkFjdGl2aXR5UmVxdW'
    'VzdENhbmNlbGxlZEgAUgljYW5jZWxsZWQSPwoHZXhwaXJlZBgFIAEoCzIjLm5ldHBpbG90LnYx'
    'LkFjdGl2aXR5UmVxdWVzdEV4cGlyZWRIAFIHZXhwaXJlZEIJCgdvdXRjb21l');

@$core.Deprecated('Use beginPickProfileFileRequestDescriptor instead')
const BeginPickProfileFileRequest$json = {
  '1': 'BeginPickProfileFileRequest',
  '2': [
    {
      '1': 'ref',
      '3': 1,
      '4': 1,
      '5': 11,
      '6': '.netpilot.v1.ActivityRequestRef',
      '10': 'ref'
    },
  ],
};

/// Descriptor for `BeginPickProfileFileRequest`. Decode as a `google.protobuf.DescriptorProto`.
final $typed_data.Uint8List beginPickProfileFileRequestDescriptor =
    $convert.base64Decode(
        'ChtCZWdpblBpY2tQcm9maWxlRmlsZVJlcXVlc3QSMQoDcmVmGAEgASgLMh8ubmV0cGlsb3Qudj'
        'EuQWN0aXZpdHlSZXF1ZXN0UmVmUgNyZWY=');

@$core.Deprecated('Use pickProfileFileRequestDescriptor instead')
const PickProfileFileRequest$json = {
  '1': 'PickProfileFileRequest',
  '2': [
    {
      '1': 'begin',
      '3': 1,
      '4': 1,
      '5': 11,
      '6': '.netpilot.v1.BeginPickProfileFileRequest',
      '9': 0,
      '10': 'begin'
    },
    {
      '1': 'query',
      '3': 2,
      '4': 1,
      '5': 11,
      '6': '.netpilot.v1.QueryActivityRequest',
      '9': 0,
      '10': 'query'
    },
  ],
  '8': [
    {'1': 'action'},
  ],
};

/// Descriptor for `PickProfileFileRequest`. Decode as a `google.protobuf.DescriptorProto`.
final $typed_data.Uint8List pickProfileFileRequestDescriptor = $convert.base64Decode(
    'ChZQaWNrUHJvZmlsZUZpbGVSZXF1ZXN0EkAKBWJlZ2luGAEgASgLMigubmV0cGlsb3QudjEuQm'
    'VnaW5QaWNrUHJvZmlsZUZpbGVSZXF1ZXN0SABSBWJlZ2luEjkKBXF1ZXJ5GAIgASgLMiEubmV0'
    'cGlsb3QudjEuUXVlcnlBY3Rpdml0eVJlcXVlc3RIAFIFcXVlcnlCCAoGYWN0aW9u');

@$core.Deprecated('Use pickedProfileFileDescriptor instead')
const PickedProfileFile$json = {
  '1': 'PickedProfileFile',
  '2': [
    {
      '1': 'source_name',
      '3': 1,
      '4': 1,
      '5': 9,
      '9': 0,
      '10': 'sourceName',
      '17': true
    },
    {
      '1': 'content_lease',
      '3': 5,
      '4': 1,
      '5': 11,
      '6': '.netpilot.v1.ProfileContentLease',
      '10': 'contentLease'
    },
  ],
  '8': [
    {'1': '_source_name'},
  ],
  '9': [
    {'1': 2, '2': 3},
    {'1': 3, '2': 4},
    {'1': 4, '2': 5},
  ],
  '10': ['content', 'content_size_bytes', 'content_sha256'],
};

/// Descriptor for `PickedProfileFile`. Decode as a `google.protobuf.DescriptorProto`.
final $typed_data.Uint8List pickedProfileFileDescriptor = $convert.base64Decode(
    'ChFQaWNrZWRQcm9maWxlRmlsZRIkCgtzb3VyY2VfbmFtZRgBIAEoCUgAUgpzb3VyY2VOYW1liA'
    'EBEkUKDWNvbnRlbnRfbGVhc2UYBSABKAsyIC5uZXRwaWxvdC52MS5Qcm9maWxlQ29udGVudExl'
    'YXNlUgxjb250ZW50TGVhc2VCDgoMX3NvdXJjZV9uYW1lSgQIAhADSgQIAxAESgQIBBAFUgdjb2'
    '50ZW50UhJjb250ZW50X3NpemVfYnl0ZXNSDmNvbnRlbnRfc2hhMjU2');

@$core.Deprecated('Use pickProfileFileResponseDescriptor instead')
const PickProfileFileResponse$json = {
  '1': 'PickProfileFileResponse',
  '2': [
    {
      '1': 'receipt',
      '3': 1,
      '4': 1,
      '5': 11,
      '6': '.netpilot.v1.ActivityRequestReceipt',
      '10': 'receipt'
    },
    {
      '1': 'completed',
      '3': 2,
      '4': 1,
      '5': 11,
      '6': '.netpilot.v1.PickedProfileFile',
      '9': 0,
      '10': 'completed'
    },
    {
      '1': 'cancelled',
      '3': 3,
      '4': 1,
      '5': 11,
      '6': '.netpilot.v1.ActivityRequestCancelled',
      '9': 0,
      '10': 'cancelled'
    },
    {
      '1': 'expired',
      '3': 4,
      '4': 1,
      '5': 11,
      '6': '.netpilot.v1.ActivityRequestExpired',
      '9': 0,
      '10': 'expired'
    },
  ],
  '8': [
    {'1': 'outcome'},
  ],
};

/// Descriptor for `PickProfileFileResponse`. Decode as a `google.protobuf.DescriptorProto`.
final $typed_data.Uint8List pickProfileFileResponseDescriptor = $convert.base64Decode(
    'ChdQaWNrUHJvZmlsZUZpbGVSZXNwb25zZRI9CgdyZWNlaXB0GAEgASgLMiMubmV0cGlsb3Qudj'
    'EuQWN0aXZpdHlSZXF1ZXN0UmVjZWlwdFIHcmVjZWlwdBI+Cgljb21wbGV0ZWQYAiABKAsyHi5u'
    'ZXRwaWxvdC52MS5QaWNrZWRQcm9maWxlRmlsZUgAUgljb21wbGV0ZWQSRQoJY2FuY2VsbGVkGA'
    'MgASgLMiUubmV0cGlsb3QudjEuQWN0aXZpdHlSZXF1ZXN0Q2FuY2VsbGVkSABSCWNhbmNlbGxl'
    'ZBI/CgdleHBpcmVkGAQgASgLMiMubmV0cGlsb3QudjEuQWN0aXZpdHlSZXF1ZXN0RXhwaXJlZE'
    'gAUgdleHBpcmVkQgkKB291dGNvbWU=');

@$core.Deprecated('Use runtimeEnhancementTLSHelloRaceDescriptor instead')
const RuntimeEnhancementTLSHelloRace$json = {
  '1': 'RuntimeEnhancementTLSHelloRace',
  '2': [
    {
      '1': 'primary_candidate_identity',
      '3': 1,
      '4': 1,
      '5': 9,
      '10': 'primaryCandidateIdentity'
    },
    {
      '1': 'secondary_candidate_identity',
      '3': 2,
      '4': 1,
      '5': 9,
      '10': 'secondaryCandidateIdentity'
    },
    {
      '1': 'winner_candidate_identity',
      '3': 3,
      '4': 1,
      '5': 9,
      '10': 'winnerCandidateIdentity'
    },
    {'1': 'winner_attempt_id', '3': 4, '4': 1, '5': 9, '10': 'winnerAttemptId'},
    {
      '1': 'client_hello_to_server_hello_us',
      '3': 5,
      '4': 1,
      '5': 4,
      '10': 'clientHelloToServerHelloUs'
    },
    {
      '1': 'observed_at_unix_ms',
      '3': 6,
      '4': 1,
      '5': 3,
      '10': 'observedAtUnixMs'
    },
  ],
};

/// Descriptor for `RuntimeEnhancementTLSHelloRace`. Decode as a `google.protobuf.DescriptorProto`.
final $typed_data.Uint8List runtimeEnhancementTLSHelloRaceDescriptor = $convert.base64Decode(
    'Ch5SdW50aW1lRW5oYW5jZW1lbnRUTFNIZWxsb1JhY2USPAoacHJpbWFyeV9jYW5kaWRhdGVfaW'
    'RlbnRpdHkYASABKAlSGHByaW1hcnlDYW5kaWRhdGVJZGVudGl0eRJAChxzZWNvbmRhcnlfY2Fu'
    'ZGlkYXRlX2lkZW50aXR5GAIgASgJUhpzZWNvbmRhcnlDYW5kaWRhdGVJZGVudGl0eRI6Chl3aW'
    '5uZXJfY2FuZGlkYXRlX2lkZW50aXR5GAMgASgJUhd3aW5uZXJDYW5kaWRhdGVJZGVudGl0eRIq'
    'ChF3aW5uZXJfYXR0ZW1wdF9pZBgEIAEoCVIPd2lubmVyQXR0ZW1wdElkEkMKH2NsaWVudF9oZW'
    'xsb190b19zZXJ2ZXJfaGVsbG9fdXMYBSABKARSGmNsaWVudEhlbGxvVG9TZXJ2ZXJIZWxsb1Vz'
    'Ei0KE29ic2VydmVkX2F0X3VuaXhfbXMYBiABKANSEG9ic2VydmVkQXRVbml4TXM=');
