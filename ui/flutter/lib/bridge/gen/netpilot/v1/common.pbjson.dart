//
//  Generated code. Do not modify.
//  source: netpilot/v1/common.proto
//
// @dart = 3.3

// ignore_for_file: annotate_overrides, camel_case_types, comment_references
// ignore_for_file: constant_identifier_names, library_prefixes
// ignore_for_file: non_constant_identifier_names, prefer_final_fields
// ignore_for_file: unnecessary_import, unnecessary_this, unused_import

import 'dart:convert' as $convert;
import 'dart:core' as $core;
import 'dart:typed_data' as $typed_data;

@$core.Deprecated('Use platformDescriptor instead')
const Platform$json = {
  '1': 'Platform',
  '2': [
    {'1': 'PLATFORM_UNSPECIFIED', '2': 0},
    {'1': 'PLATFORM_ANDROID', '2': 1},
    {'1': 'PLATFORM_LINUX', '2': 2},
    {'1': 'PLATFORM_MACOS', '2': 3},
    {'1': 'PLATFORM_WINDOWS', '2': 4},
  ],
};

/// Descriptor for `Platform`. Decode as a `google.protobuf.EnumDescriptorProto`.
final $typed_data.Uint8List platformDescriptor = $convert.base64Decode(
    'CghQbGF0Zm9ybRIYChRQTEFURk9STV9VTlNQRUNJRklFRBAAEhQKEFBMQVRGT1JNX0FORFJPSU'
    'QQARISCg5QTEFURk9STV9MSU5VWBACEhIKDlBMQVRGT1JNX01BQ09TEAMSFAoQUExBVEZPUk1f'
    'V0lORE9XUxAE');

@$core.Deprecated('Use tunnelArtifactIngressModeDescriptor instead')
const TunnelArtifactIngressMode$json = {
  '1': 'TunnelArtifactIngressMode',
  '2': [
    {'1': 'TUNNEL_ARTIFACT_INGRESS_MODE_UNSPECIFIED', '2': 0},
    {'1': 'TUNNEL_ARTIFACT_INGRESS_MODE_TUN', '2': 1},
  ],
};

/// Descriptor for `TunnelArtifactIngressMode`. Decode as a `google.protobuf.EnumDescriptorProto`.
final $typed_data.Uint8List tunnelArtifactIngressModeDescriptor = $convert.base64Decode(
    'ChlUdW5uZWxBcnRpZmFjdEluZ3Jlc3NNb2RlEiwKKFRVTk5FTF9BUlRJRkFDVF9JTkdSRVNTX0'
    '1PREVfVU5TUEVDSUZJRUQQABIkCiBUVU5ORUxfQVJUSUZBQ1RfSU5HUkVTU19NT0RFX1RVThAB');

@$core.Deprecated('Use tunnelArtifactDNSCaptureModeDescriptor instead')
const TunnelArtifactDNSCaptureMode$json = {
  '1': 'TunnelArtifactDNSCaptureMode',
  '2': [
    {'1': 'TUNNEL_ARTIFACT_DNS_CAPTURE_MODE_UNSPECIFIED', '2': 0},
    {'1': 'TUNNEL_ARTIFACT_DNS_CAPTURE_MODE_HIJACK', '2': 1},
  ],
};

/// Descriptor for `TunnelArtifactDNSCaptureMode`. Decode as a `google.protobuf.EnumDescriptorProto`.
final $typed_data.Uint8List tunnelArtifactDNSCaptureModeDescriptor =
    $convert.base64Decode(
        'ChxUdW5uZWxBcnRpZmFjdEROU0NhcHR1cmVNb2RlEjAKLFRVTk5FTF9BUlRJRkFDVF9ETlNfQ0'
        'FQVFVSRV9NT0RFX1VOU1BFQ0lGSUVEEAASKwonVFVOTkVMX0FSVElGQUNUX0ROU19DQVBUVVJF'
        'X01PREVfSElKQUNLEAE=');

@$core.Deprecated('Use tunnelArtifactRuleSetPolicyDescriptor instead')
const TunnelArtifactRuleSetPolicy$json = {
  '1': 'TunnelArtifactRuleSetPolicy',
  '2': [
    {'1': 'TUNNEL_ARTIFACT_RULE_SET_POLICY_UNSPECIFIED', '2': 0},
    {'1': 'TUNNEL_ARTIFACT_RULE_SET_POLICY_SELF_CONTAINED', '2': 1},
    {'1': 'TUNNEL_ARTIFACT_RULE_SET_POLICY_ENGINE_MANAGED_REMOTE', '2': 2},
  ],
};

/// Descriptor for `TunnelArtifactRuleSetPolicy`. Decode as a `google.protobuf.EnumDescriptorProto`.
final $typed_data.Uint8List tunnelArtifactRuleSetPolicyDescriptor = $convert.base64Decode(
    'ChtUdW5uZWxBcnRpZmFjdFJ1bGVTZXRQb2xpY3kSLworVFVOTkVMX0FSVElGQUNUX1JVTEVfU0'
    'VUX1BPTElDWV9VTlNQRUNJRklFRBAAEjIKLlRVTk5FTF9BUlRJRkFDVF9SVUxFX1NFVF9QT0xJ'
    'Q1lfU0VMRl9DT05UQUlORUQQARI5CjVUVU5ORUxfQVJUSUZBQ1RfUlVMRV9TRVRfUE9MSUNZX0'
    'VOR0lORV9NQU5BR0VEX1JFTU9URRAC');

@$core.Deprecated('Use tunnelArtifactOwnerRuleResolutionDescriptor instead')
const TunnelArtifactOwnerRuleResolution$json = {
  '1': 'TunnelArtifactOwnerRuleResolution',
  '2': [
    {'1': 'TUNNEL_ARTIFACT_OWNER_RULE_RESOLUTION_UNSPECIFIED', '2': 0},
    {'1': 'TUNNEL_ARTIFACT_OWNER_RULE_RESOLUTION_UNAVAILABLE', '2': 1},
    {'1': 'TUNNEL_ARTIFACT_OWNER_RULE_RESOLUTION_PROCESS_AND_UID', '2': 2},
  ],
};

/// Descriptor for `TunnelArtifactOwnerRuleResolution`. Decode as a `google.protobuf.EnumDescriptorProto`.
final $typed_data.Uint8List tunnelArtifactOwnerRuleResolutionDescriptor =
    $convert.base64Decode(
        'CiFUdW5uZWxBcnRpZmFjdE93bmVyUnVsZVJlc29sdXRpb24SNQoxVFVOTkVMX0FSVElGQUNUX0'
        '9XTkVSX1JVTEVfUkVTT0xVVElPTl9VTlNQRUNJRklFRBAAEjUKMVRVTk5FTF9BUlRJRkFDVF9P'
        'V05FUl9SVUxFX1JFU09MVVRJT05fVU5BVkFJTEFCTEUQARI5CjVUVU5ORUxfQVJUSUZBQ1RfT1'
        'dORVJfUlVMRV9SRVNPTFVUSU9OX1BST0NFU1NfQU5EX1VJRBAC');

@$core.Deprecated('Use operationOwnerDescriptor instead')
const OperationOwner$json = {
  '1': 'OperationOwner',
  '2': [
    {'1': 'OPERATION_OWNER_UNSPECIFIED', '2': 0},
    {'1': 'OPERATION_OWNER_CORE', '2': 1},
    {'1': 'OPERATION_OWNER_PLATFORM_HOST', '2': 2},
    {'1': 'OPERATION_OWNER_HOST_INTERNAL', '2': 3},
  ],
};

/// Descriptor for `OperationOwner`. Decode as a `google.protobuf.EnumDescriptorProto`.
final $typed_data.Uint8List operationOwnerDescriptor = $convert.base64Decode(
    'Cg5PcGVyYXRpb25Pd25lchIfChtPUEVSQVRJT05fT1dORVJfVU5TUEVDSUZJRUQQABIYChRPUE'
    'VSQVRJT05fT1dORVJfQ09SRRABEiEKHU9QRVJBVElPTl9PV05FUl9QTEFURk9STV9IT1NUEAIS'
    'IQodT1BFUkFUSU9OX09XTkVSX0hPU1RfSU5URVJOQUwQAw==');

@$core.Deprecated('Use operationDescriptor instead')
const Operation$json = {
  '1': 'Operation',
  '2': [
    {'1': 'OPERATION_UNSPECIFIED', '2': 0},
    {'1': 'OPERATION_INITIALIZE_CORE', '2': 100},
    {'1': 'OPERATION_FLUSH_CORE', '2': 101},
    {'1': 'OPERATION_CLOSE_CORE', '2': 102},
    {'1': 'OPERATION_IMPORT_PROFILE', '2': 103},
    {'1': 'OPERATION_SAVE_PROFILE', '2': 104},
    {'1': 'OPERATION_LIST_PROFILES', '2': 105},
    {'1': 'OPERATION_ACTIVATE_PROFILE', '2': 106},
    {'1': 'OPERATION_RENAME_PROFILE', '2': 107},
    {'1': 'OPERATION_DELETE_PROFILE', '2': 108},
    {'1': 'OPERATION_PREPARE_TUNNEL_ARTIFACT', '2': 109},
    {'1': 'OPERATION_GET_RUNTIME_CONFIG', '2': 110},
    {'1': 'OPERATION_UPSERT_RUNTIME_POLICY', '2': 111},
    {'1': 'OPERATION_UPSERT_RULE_OVERLAY', '2': 112},
    {'1': 'OPERATION_DELETE_RULE_OVERLAY', '2': 113},
    {'1': 'OPERATION_CLEAR_DECISION_CACHE', '2': 114},
    {'1': 'OPERATION_RESTORE_DECISION_CACHE', '2': 115},
    {'1': 'OPERATION_CLEAR_RUNTIME_DIAGNOSTICS', '2': 116},
    {'1': 'OPERATION_REPORT_METRIC_SAMPLES', '2': 117},
    {'1': 'OPERATION_REPORT_RUNTIME_OBSERVATIONS', '2': 118},
    {'1': 'OPERATION_REDACT_TEXT', '2': 119},
    {'1': 'OPERATION_QUERY_MUTATION', '2': 120},
    {'1': 'OPERATION_LIST_MUTATIONS', '2': 121},
    {'1': 'OPERATION_RECONCILE_EXPIRED_DECISION_CACHES', '2': 122},
    {'1': 'OPERATION_PLAN_RUNTIME_PATHS', '2': 123},
    {'1': 'OPERATION_GET_PROFILE_CONTENT', '2': 124},
    {'1': 'OPERATION_PUT_PROFILE_CONTENT', '2': 125},
    {'1': 'OPERATION_PREVIEW_PROFILE_ARTIFACT', '2': 126},
    {'1': 'OPERATION_LIST_RUNTIME_OBSERVATIONS', '2': 127},
    {'1': 'OPERATION_LIST_RUNTIME_METRIC_SAMPLES', '2': 128},
    {'1': 'OPERATION_LIST_RUNTIME_CHANGES', '2': 129},
    {'1': 'OPERATION_GET_PROFILE_DETAIL', '2': 130},
    {'1': 'OPERATION_LIST_BUILT_IN_POLICIES', '2': 131},
    {'1': 'OPERATION_ADOPT_LEGACY_ROUTING_POLICY_AUTHORITY', '2': 132},
    {'1': 'OPERATION_BUILD_ROUTE_PLAN_SNAPSHOT', '2': 133},
    {'1': 'OPERATION_GET_PROFILE_LIFECYCLE', '2': 134},
    {'1': 'OPERATION_GET_PROFILE_REVISION', '2': 135},
    {'1': 'OPERATION_PREVIEW_PROFILE_UPDATE', '2': 136},
    {'1': 'OPERATION_APPLY_PROFILE_UPDATE', '2': 137},
    {'1': 'OPERATION_UPDATE_PROFILE_SUBSCRIPTION', '2': 138},
    {'1': 'OPERATION_GET_APP_VPN_SCOPE', '2': 139},
    {'1': 'OPERATION_UPDATE_APP_VPN_SCOPE', '2': 140},
    {'1': 'OPERATION_REPORT_RUNTIME_TARGET_EVIDENCE', '2': 141},
    {'1': 'OPERATION_READ_RUNTIME_TARGET_EVIDENCE', '2': 142},
    {'1': 'OPERATION_CLEAR_RUNTIME_TARGET_EVIDENCE', '2': 143},
    {'1': 'OPERATION_REPORT_RUNTIME_DNS_EVIDENCE', '2': 144},
    {'1': 'OPERATION_READ_RUNTIME_DNS_EVIDENCE', '2': 145},
    {'1': 'OPERATION_READ_RUNTIME_TEMPORARY_TARGET_ROUTE', '2': 146},
    {'1': 'OPERATION_PREVIEW_RUNTIME_TEMPORARY_TARGET_ROUTE', '2': 147},
    {'1': 'OPERATION_APPLY_RUNTIME_TEMPORARY_TARGET_ROUTE', '2': 148},
    {'1': 'OPERATION_REVOKE_RUNTIME_TEMPORARY_TARGET_ROUTE', '2': 149},
    {'1': 'OPERATION_READ_RUNTIME_PERSISTENT_REPAIRS', '2': 150},
    {'1': 'OPERATION_PREVIEW_RUNTIME_PERSISTENT_REPAIR', '2': 151},
    {'1': 'OPERATION_APPLY_RUNTIME_PERSISTENT_REPAIR', '2': 152},
    {'1': 'OPERATION_REVOKE_RUNTIME_PERSISTENT_REPAIR', '2': 153},
    {'1': 'OPERATION_SET_RUNTIME_PERSISTENT_REPAIR_ENABLED', '2': 154},
    {'1': 'OPERATION_READ_PROFILE_REPAIR_INPUTS', '2': 155},
    {'1': 'OPERATION_DELETE_PROFILE_REPAIR_INPUT', '2': 156},
    {'1': 'OPERATION_READ_ENHANCEMENT_GRANT_CHOICES', '2': 157},
    {'1': 'OPERATION_PREVIEW_ENHANCEMENT_GRANT', '2': 158},
    {'1': 'OPERATION_CONFIRM_ENHANCEMENT_GRANT', '2': 159},
    {'1': 'OPERATION_REVOKE_ENHANCEMENT_GRANT', '2': 160},
    {'1': 'OPERATION_READ_ENHANCEMENT_GRANTS', '2': 161},
    {'1': 'OPERATION_READ_RUNTIME_ENHANCEMENT_TARGET_CACHE', '2': 162},
    {'1': 'OPERATION_CLEAR_RUNTIME_ENHANCEMENT_TARGET_CACHE', '2': 163},
    {'1': 'OPERATION_RESTORE_RUNTIME_ENHANCEMENT_TARGET_CACHE', '2': 164},
    {'1': 'OPERATION_SET_RUNTIME_TARGET_TRANSFER_PAUSED', '2': 165},
    {'1': 'OPERATION_SET_SELECTOR_GROUP_SELECTION', '2': 166},
    {'1': 'OPERATION_READ_LIVE_SELECTOR_GROUPS', '2': 167},
    {'1': 'OPERATION_RECOVER_RUNTIME_DNS', '2': 225},
    {'1': 'OPERATION_VERIFY_RUNTIME_TARGET', '2': 226},
    {'1': 'OPERATION_TARGET_OPERATION_INTENT', '2': 227},
    {'1': 'OPERATION_REPORT_UI_HEARTBEAT', '2': 200},
    {'1': 'OPERATION_REPORT_UI_SESSION_END', '2': 201},
    {'1': 'OPERATION_PROBE_PATHS', '2': 202},
    {'1': 'OPERATION_LOAD_UI_PREFERENCES', '2': 203},
    {'1': 'OPERATION_UPDATE_UI_PREFERENCES', '2': 204},
    {'1': 'OPERATION_APPLY_TUNNEL_PREFERENCES', '2': 205},
    {'1': 'OPERATION_GET_NOTIFICATION_PERMISSION_STATUS', '2': 206},
    {'1': 'OPERATION_ENSURE_NOTIFICATION_PERMISSION', '2': 207},
    {'1': 'OPERATION_OPEN_APP_SETTINGS', '2': 208},
    {'1': 'OPERATION_OPEN_BATTERY_OPTIMIZATION_SETTINGS', '2': 209},
    {'1': 'OPERATION_EXPORT_DIAGNOSTICS', '2': 210},
    {'1': 'OPERATION_PICK_PROFILE_FILE', '2': 211},
    {'1': 'OPERATION_START_TUNNEL', '2': 212},
    {'1': 'OPERATION_STOP_TUNNEL', '2': 213},
    {'1': 'OPERATION_GET_TUNNEL_STATUS', '2': 214},
    {'1': 'OPERATION_RECOVER_TUNNEL_SESSION', '2': 215},
    {'1': 'OPERATION_QUERY_HOST_COMMAND', '2': 216},
    {'1': 'OPERATION_LIST_HOST_COMMANDS', '2': 217},
    {'1': 'OPERATION_GET_HOST_DIAGNOSTICS', '2': 218},
    {'1': 'OPERATION_GET_HOST_SNAPSHOT', '2': 219},
    {'1': 'OPERATION_LIST_INSTALLED_APPS', '2': 220},
    {'1': 'OPERATION_READ_RULE_DRAFT', '2': 221},
    {'1': 'OPERATION_WRITE_RULE_DRAFT', '2': 222},
    {'1': 'OPERATION_DELETE_RULE_DRAFT', '2': 223},
    {'1': 'OPERATION_FETCH_PROFILE_SUBSCRIPTION', '2': 224},
    {'1': 'OPERATION_PROFILE_SUBSCRIPTION_CHECK_SETTINGS', '2': 228},
  ],
};

/// Descriptor for `Operation`. Decode as a `google.protobuf.EnumDescriptorProto`.
final $typed_data.Uint8List operationDescriptor = $convert.base64Decode(
    'CglPcGVyYXRpb24SGQoVT1BFUkFUSU9OX1VOU1BFQ0lGSUVEEAASHQoZT1BFUkFUSU9OX0lOSV'
    'RJQUxJWkVfQ09SRRBkEhgKFE9QRVJBVElPTl9GTFVTSF9DT1JFEGUSGAoUT1BFUkFUSU9OX0NM'
    'T1NFX0NPUkUQZhIcChhPUEVSQVRJT05fSU1QT1JUX1BST0ZJTEUQZxIaChZPUEVSQVRJT05fU0'
    'FWRV9QUk9GSUxFEGgSGwoXT1BFUkFUSU9OX0xJU1RfUFJPRklMRVMQaRIeChpPUEVSQVRJT05f'
    'QUNUSVZBVEVfUFJPRklMRRBqEhwKGE9QRVJBVElPTl9SRU5BTUVfUFJPRklMRRBrEhwKGE9QRV'
    'JBVElPTl9ERUxFVEVfUFJPRklMRRBsEiUKIU9QRVJBVElPTl9QUkVQQVJFX1RVTk5FTF9BUlRJ'
    'RkFDVBBtEiAKHE9QRVJBVElPTl9HRVRfUlVOVElNRV9DT05GSUcQbhIjCh9PUEVSQVRJT05fVV'
    'BTRVJUX1JVTlRJTUVfUE9MSUNZEG8SIQodT1BFUkFUSU9OX1VQU0VSVF9SVUxFX09WRVJMQVkQ'
    'cBIhCh1PUEVSQVRJT05fREVMRVRFX1JVTEVfT1ZFUkxBWRBxEiIKHk9QRVJBVElPTl9DTEVBUl'
    '9ERUNJU0lPTl9DQUNIRRByEiQKIE9QRVJBVElPTl9SRVNUT1JFX0RFQ0lTSU9OX0NBQ0hFEHMS'
    'JwojT1BFUkFUSU9OX0NMRUFSX1JVTlRJTUVfRElBR05PU1RJQ1MQdBIjCh9PUEVSQVRJT05fUk'
    'VQT1JUX01FVFJJQ19TQU1QTEVTEHUSKQolT1BFUkFUSU9OX1JFUE9SVF9SVU5USU1FX09CU0VS'
    'VkFUSU9OUxB2EhkKFU9QRVJBVElPTl9SRURBQ1RfVEVYVBB3EhwKGE9QRVJBVElPTl9RVUVSWV'
    '9NVVRBVElPThB4EhwKGE9QRVJBVElPTl9MSVNUX01VVEFUSU9OUxB5Ei8KK09QRVJBVElPTl9S'
    'RUNPTkNJTEVfRVhQSVJFRF9ERUNJU0lPTl9DQUNIRVMQehIgChxPUEVSQVRJT05fUExBTl9SVU'
    '5USU1FX1BBVEhTEHsSIQodT1BFUkFUSU9OX0dFVF9QUk9GSUxFX0NPTlRFTlQQfBIhCh1PUEVS'
    'QVRJT05fUFVUX1BST0ZJTEVfQ09OVEVOVBB9EiYKIk9QRVJBVElPTl9QUkVWSUVXX1BST0ZJTE'
    'VfQVJUSUZBQ1QQfhInCiNPUEVSQVRJT05fTElTVF9SVU5USU1FX09CU0VSVkFUSU9OUxB/EioK'
    'JU9QRVJBVElPTl9MSVNUX1JVTlRJTUVfTUVUUklDX1NBTVBMRVMQgAESIwoeT1BFUkFUSU9OX0'
    'xJU1RfUlVOVElNRV9DSEFOR0VTEIEBEiEKHE9QRVJBVElPTl9HRVRfUFJPRklMRV9ERVRBSUwQ'
    'ggESJQogT1BFUkFUSU9OX0xJU1RfQlVJTFRfSU5fUE9MSUNJRVMQgwESNAovT1BFUkFUSU9OX0'
    'FET1BUX0xFR0FDWV9ST1VUSU5HX1BPTElDWV9BVVRIT1JJVFkQhAESKAojT1BFUkFUSU9OX0JV'
    'SUxEX1JPVVRFX1BMQU5fU05BUFNIT1QQhQESJAofT1BFUkFUSU9OX0dFVF9QUk9GSUxFX0xJRk'
    'VDWUNMRRCGARIjCh5PUEVSQVRJT05fR0VUX1BST0ZJTEVfUkVWSVNJT04QhwESJQogT1BFUkFU'
    'SU9OX1BSRVZJRVdfUFJPRklMRV9VUERBVEUQiAESIwoeT1BFUkFUSU9OX0FQUExZX1BST0ZJTE'
    'VfVVBEQVRFEIkBEioKJU9QRVJBVElPTl9VUERBVEVfUFJPRklMRV9TVUJTQ1JJUFRJT04QigES'
    'IAobT1BFUkFUSU9OX0dFVF9BUFBfVlBOX1NDT1BFEIsBEiMKHk9QRVJBVElPTl9VUERBVEVfQV'
    'BQX1ZQTl9TQ09QRRCMARItCihPUEVSQVRJT05fUkVQT1JUX1JVTlRJTUVfVEFSR0VUX0VWSURF'
    'TkNFEI0BEisKJk9QRVJBVElPTl9SRUFEX1JVTlRJTUVfVEFSR0VUX0VWSURFTkNFEI4BEiwKJ0'
    '9QRVJBVElPTl9DTEVBUl9SVU5USU1FX1RBUkdFVF9FVklERU5DRRCPARIqCiVPUEVSQVRJT05f'
    'UkVQT1JUX1JVTlRJTUVfRE5TX0VWSURFTkNFEJABEigKI09QRVJBVElPTl9SRUFEX1JVTlRJTU'
    'VfRE5TX0VWSURFTkNFEJEBEjIKLU9QRVJBVElPTl9SRUFEX1JVTlRJTUVfVEVNUE9SQVJZX1RB'
    'UkdFVF9ST1VURRCSARI1CjBPUEVSQVRJT05fUFJFVklFV19SVU5USU1FX1RFTVBPUkFSWV9UQV'
    'JHRVRfUk9VVEUQkwESMwouT1BFUkFUSU9OX0FQUExZX1JVTlRJTUVfVEVNUE9SQVJZX1RBUkdF'
    'VF9ST1VURRCUARI0Ci9PUEVSQVRJT05fUkVWT0tFX1JVTlRJTUVfVEVNUE9SQVJZX1RBUkdFVF'
    '9ST1VURRCVARIuCilPUEVSQVRJT05fUkVBRF9SVU5USU1FX1BFUlNJU1RFTlRfUkVQQUlSUxCW'
    'ARIwCitPUEVSQVRJT05fUFJFVklFV19SVU5USU1FX1BFUlNJU1RFTlRfUkVQQUlSEJcBEi4KKU'
    '9QRVJBVElPTl9BUFBMWV9SVU5USU1FX1BFUlNJU1RFTlRfUkVQQUlSEJgBEi8KKk9QRVJBVElP'
    'Tl9SRVZPS0VfUlVOVElNRV9QRVJTSVNURU5UX1JFUEFJUhCZARI0Ci9PUEVSQVRJT05fU0VUX1'
    'JVTlRJTUVfUEVSU0lTVEVOVF9SRVBBSVJfRU5BQkxFRBCaARIpCiRPUEVSQVRJT05fUkVBRF9Q'
    'Uk9GSUxFX1JFUEFJUl9JTlBVVFMQmwESKgolT1BFUkFUSU9OX0RFTEVURV9QUk9GSUxFX1JFUE'
    'FJUl9JTlBVVBCcARItCihPUEVSQVRJT05fUkVBRF9FTkhBTkNFTUVOVF9HUkFOVF9DSE9JQ0VT'
    'EJ0BEigKI09QRVJBVElPTl9QUkVWSUVXX0VOSEFOQ0VNRU5UX0dSQU5UEJ4BEigKI09QRVJBVE'
    'lPTl9DT05GSVJNX0VOSEFOQ0VNRU5UX0dSQU5UEJ8BEicKIk9QRVJBVElPTl9SRVZPS0VfRU5I'
    'QU5DRU1FTlRfR1JBTlQQoAESJgohT1BFUkFUSU9OX1JFQURfRU5IQU5DRU1FTlRfR1JBTlRTEK'
    'EBEjQKL09QRVJBVElPTl9SRUFEX1JVTlRJTUVfRU5IQU5DRU1FTlRfVEFSR0VUX0NBQ0hFEKIB'
    'EjUKME9QRVJBVElPTl9DTEVBUl9SVU5USU1FX0VOSEFOQ0VNRU5UX1RBUkdFVF9DQUNIRRCjAR'
    'I3CjJPUEVSQVRJT05fUkVTVE9SRV9SVU5USU1FX0VOSEFOQ0VNRU5UX1RBUkdFVF9DQUNIRRCk'
    'ARIxCixPUEVSQVRJT05fU0VUX1JVTlRJTUVfVEFSR0VUX1RSQU5TRkVSX1BBVVNFRBClARIrCi'
    'ZPUEVSQVRJT05fU0VUX1NFTEVDVE9SX0dST1VQX1NFTEVDVElPThCmARIoCiNPUEVSQVRJT05f'
    'UkVBRF9MSVZFX1NFTEVDVE9SX0dST1VQUxCnARIiCh1PUEVSQVRJT05fUkVDT1ZFUl9SVU5USU'
    '1FX0ROUxDhARIkCh9PUEVSQVRJT05fVkVSSUZZX1JVTlRJTUVfVEFSR0VUEOIBEiYKIU9QRVJB'
    'VElPTl9UQVJHRVRfT1BFUkFUSU9OX0lOVEVOVBDjARIiCh1PUEVSQVRJT05fUkVQT1JUX1VJX0'
    'hFQVJUQkVBVBDIARIkCh9PUEVSQVRJT05fUkVQT1JUX1VJX1NFU1NJT05fRU5EEMkBEhoKFU9Q'
    'RVJBVElPTl9QUk9CRV9QQVRIUxDKARIiCh1PUEVSQVRJT05fTE9BRF9VSV9QUkVGRVJFTkNFUx'
    'DLARIkCh9PUEVSQVRJT05fVVBEQVRFX1VJX1BSRUZFUkVOQ0VTEMwBEicKIk9QRVJBVElPTl9B'
    'UFBMWV9UVU5ORUxfUFJFRkVSRU5DRVMQzQESMQosT1BFUkFUSU9OX0dFVF9OT1RJRklDQVRJT0'
    '5fUEVSTUlTU0lPTl9TVEFUVVMQzgESLQooT1BFUkFUSU9OX0VOU1VSRV9OT1RJRklDQVRJT05f'
    'UEVSTUlTU0lPThDPARIgChtPUEVSQVRJT05fT1BFTl9BUFBfU0VUVElOR1MQ0AESMQosT1BFUk'
    'FUSU9OX09QRU5fQkFUVEVSWV9PUFRJTUlaQVRJT05fU0VUVElOR1MQ0QESIQocT1BFUkFUSU9O'
    'X0VYUE9SVF9ESUFHTk9TVElDUxDSARIgChtPUEVSQVRJT05fUElDS19QUk9GSUxFX0ZJTEUQ0w'
    'ESGwoWT1BFUkFUSU9OX1NUQVJUX1RVTk5FTBDUARIaChVPUEVSQVRJT05fU1RPUF9UVU5ORUwQ'
    '1QESIAobT1BFUkFUSU9OX0dFVF9UVU5ORUxfU1RBVFVTENYBEiUKIE9QRVJBVElPTl9SRUNPVk'
    'VSX1RVTk5FTF9TRVNTSU9OENcBEiEKHE9QRVJBVElPTl9RVUVSWV9IT1NUX0NPTU1BTkQQ2AES'
    'IQocT1BFUkFUSU9OX0xJU1RfSE9TVF9DT01NQU5EUxDZARIjCh5PUEVSQVRJT05fR0VUX0hPU1'
    'RfRElBR05PU1RJQ1MQ2gESIAobT1BFUkFUSU9OX0dFVF9IT1NUX1NOQVBTSE9UENsBEiIKHU9Q'
    'RVJBVElPTl9MSVNUX0lOU1RBTExFRF9BUFBTENwBEh4KGU9QRVJBVElPTl9SRUFEX1JVTEVfRF'
    'JBRlQQ3QESHwoaT1BFUkFUSU9OX1dSSVRFX1JVTEVfRFJBRlQQ3gESIAobT1BFUkFUSU9OX0RF'
    'TEVURV9SVUxFX0RSQUZUEN8BEikKJE9QRVJBVElPTl9GRVRDSF9QUk9GSUxFX1NVQlNDUklQVE'
    'lPThDgARIyCi1PUEVSQVRJT05fUFJPRklMRV9TVUJTQ1JJUFRJT05fQ0hFQ0tfU0VUVElOR1MQ'
    '5AE=');

@$core.Deprecated('Use errorCodeDescriptor instead')
const ErrorCode$json = {
  '1': 'ErrorCode',
  '2': [
    {'1': 'ERROR_CODE_UNSPECIFIED', '2': 0},
    {'1': 'ERROR_CODE_INVALID_ARGUMENT', '2': 1},
    {'1': 'ERROR_CODE_NOT_FOUND', '2': 2},
    {'1': 'ERROR_CODE_CONFLICT', '2': 3},
    {'1': 'ERROR_CODE_FAILED_PRECONDITION', '2': 4},
    {'1': 'ERROR_CODE_PERMISSION_DENIED', '2': 5},
    {'1': 'ERROR_CODE_UNAVAILABLE', '2': 6},
    {'1': 'ERROR_CODE_DEADLINE_EXCEEDED', '2': 7},
    {'1': 'ERROR_CODE_CANCELLED', '2': 8},
    {'1': 'ERROR_CODE_UNSUPPORTED_OPERATION', '2': 9},
    {'1': 'ERROR_CODE_PERSISTENCE_FAILED', '2': 10},
    {'1': 'ERROR_CODE_INTERNAL', '2': 11},
    {'1': 'ERROR_CODE_PROTOCOL_MISMATCH', '2': 12},
  ],
};

/// Descriptor for `ErrorCode`. Decode as a `google.protobuf.EnumDescriptorProto`.
final $typed_data.Uint8List errorCodeDescriptor = $convert.base64Decode(
    'CglFcnJvckNvZGUSGgoWRVJST1JfQ09ERV9VTlNQRUNJRklFRBAAEh8KG0VSUk9SX0NPREVfSU'
    '5WQUxJRF9BUkdVTUVOVBABEhgKFEVSUk9SX0NPREVfTk9UX0ZPVU5EEAISFwoTRVJST1JfQ09E'
    'RV9DT05GTElDVBADEiIKHkVSUk9SX0NPREVfRkFJTEVEX1BSRUNPTkRJVElPThAEEiAKHEVSUk'
    '9SX0NPREVfUEVSTUlTU0lPTl9ERU5JRUQQBRIaChZFUlJPUl9DT0RFX1VOQVZBSUxBQkxFEAYS'
    'IAocRVJST1JfQ09ERV9ERUFETElORV9FWENFRURFRBAHEhgKFEVSUk9SX0NPREVfQ0FOQ0VMTE'
    'VEEAgSJAogRVJST1JfQ09ERV9VTlNVUFBPUlRFRF9PUEVSQVRJT04QCRIhCh1FUlJPUl9DT0RF'
    'X1BFUlNJU1RFTkNFX0ZBSUxFRBAKEhcKE0VSUk9SX0NPREVfSU5URVJOQUwQCxIgChxFUlJPUl'
    '9DT0RFX1BST1RPQ09MX01JU01BVENIEAw=');

@$core.Deprecated('Use errorOriginDescriptor instead')
const ErrorOrigin$json = {
  '1': 'ErrorOrigin',
  '2': [
    {'1': 'ERROR_ORIGIN_UNSPECIFIED', '2': 0},
    {'1': 'ERROR_ORIGIN_TRANSPORT', '2': 1},
    {'1': 'ERROR_ORIGIN_CORE', '2': 2},
    {'1': 'ERROR_ORIGIN_PLATFORM_HOST', '2': 3},
  ],
};

/// Descriptor for `ErrorOrigin`. Decode as a `google.protobuf.EnumDescriptorProto`.
final $typed_data.Uint8List errorOriginDescriptor = $convert.base64Decode(
    'CgtFcnJvck9yaWdpbhIcChhFUlJPUl9PUklHSU5fVU5TUEVDSUZJRUQQABIaChZFUlJPUl9PUk'
    'lHSU5fVFJBTlNQT1JUEAESFQoRRVJST1JfT1JJR0lOX0NPUkUQAhIeChpFUlJPUl9PUklHSU5f'
    'UExBVEZPUk1fSE9TVBAD');

@$core.Deprecated('Use cancelDispositionDescriptor instead')
const CancelDisposition$json = {
  '1': 'CancelDisposition',
  '2': [
    {'1': 'CANCEL_DISPOSITION_UNSPECIFIED', '2': 0},
    {'1': 'CANCEL_DISPOSITION_ACCEPTED', '2': 1},
    {'1': 'CANCEL_DISPOSITION_ALREADY_COMPLETED', '2': 2},
    {'1': 'CANCEL_DISPOSITION_NOT_FOUND', '2': 3},
    {'1': 'CANCEL_DISPOSITION_NOT_CANCELLABLE', '2': 4},
  ],
};

/// Descriptor for `CancelDisposition`. Decode as a `google.protobuf.EnumDescriptorProto`.
final $typed_data.Uint8List cancelDispositionDescriptor = $convert.base64Decode(
    'ChFDYW5jZWxEaXNwb3NpdGlvbhIiCh5DQU5DRUxfRElTUE9TSVRJT05fVU5TUEVDSUZJRUQQAB'
    'IfChtDQU5DRUxfRElTUE9TSVRJT05fQUNDRVBURUQQARIoCiRDQU5DRUxfRElTUE9TSVRJT05f'
    'QUxSRUFEWV9DT01QTEVURUQQAhIgChxDQU5DRUxfRElTUE9TSVRJT05fTk9UX0ZPVU5EEAMSJg'
    'oiQ0FOQ0VMX0RJU1BPU0lUSU9OX05PVF9DQU5DRUxMQUJMRRAE');

@$core.Deprecated('Use mutationStateDescriptor instead')
const MutationState$json = {
  '1': 'MutationState',
  '2': [
    {'1': 'MUTATION_STATE_UNSPECIFIED', '2': 0},
    {'1': 'MUTATION_STATE_RESERVED', '2': 1},
    {'1': 'MUTATION_STATE_RUNNING', '2': 2},
    {'1': 'MUTATION_STATE_COMMITTED', '2': 3},
    {'1': 'MUTATION_STATE_REJECTED_TERMINAL', '2': 4},
    {'1': 'MUTATION_STATE_UNKNOWN', '2': 5},
    {'1': 'MUTATION_STATE_OUTCOME_EVICTED', '2': 6},
    {'1': 'MUTATION_STATE_EXPIRED', '2': 7},
    {'1': 'MUTATION_STATE_NOT_FOUND', '2': 8},
  ],
};

/// Descriptor for `MutationState`. Decode as a `google.protobuf.EnumDescriptorProto`.
final $typed_data.Uint8List mutationStateDescriptor = $convert.base64Decode(
    'Cg1NdXRhdGlvblN0YXRlEh4KGk1VVEFUSU9OX1NUQVRFX1VOU1BFQ0lGSUVEEAASGwoXTVVUQV'
    'RJT05fU1RBVEVfUkVTRVJWRUQQARIaChZNVVRBVElPTl9TVEFURV9SVU5OSU5HEAISHAoYTVVU'
    'QVRJT05fU1RBVEVfQ09NTUlUVEVEEAMSJAogTVVUQVRJT05fU1RBVEVfUkVKRUNURURfVEVSTU'
    'lOQUwQBBIaChZNVVRBVElPTl9TVEFURV9VTktOT1dOEAUSIgoeTVVUQVRJT05fU1RBVEVfT1VU'
    'Q09NRV9FVklDVEVEEAYSGgoWTVVUQVRJT05fU1RBVEVfRVhQSVJFRBAHEhwKGE1VVEFUSU9OX1'
    'NUQVRFX05PVF9GT1VORBAI');

@$core.Deprecated('Use tunnelArtifactTunExecutionCapabilityDescriptor instead')
const TunnelArtifactTunExecutionCapability$json = {
  '1': 'TunnelArtifactTunExecutionCapability',
  '2': [
    {'1': 'addresses', '3': 1, '4': 3, '5': 9, '10': 'addresses'},
    {'1': 'mtu', '3': 2, '4': 1, '5': 13, '10': 'mtu'},
    {
      '1': 'dns_capture_mode',
      '3': 3,
      '4': 1,
      '5': 14,
      '6': '.netpilot.v1.TunnelArtifactDNSCaptureMode',
      '10': 'dnsCaptureMode'
    },
    {'1': 'dns_addresses', '3': 4, '4': 3, '5': 9, '10': 'dnsAddresses'},
    {
      '1': 'auto_route',
      '3': 5,
      '4': 1,
      '5': 8,
      '9': 0,
      '10': 'autoRoute',
      '17': true
    },
    {
      '1': 'strict_route',
      '3': 6,
      '4': 1,
      '5': 8,
      '9': 1,
      '10': 'strictRoute',
      '17': true
    },
    {'1': 'stack', '3': 7, '4': 1, '5': 9, '10': 'stack'},
  ],
  '8': [
    {'1': '_auto_route'},
    {'1': '_strict_route'},
  ],
};

/// Descriptor for `TunnelArtifactTunExecutionCapability`. Decode as a `google.protobuf.DescriptorProto`.
final $typed_data.Uint8List tunnelArtifactTunExecutionCapabilityDescriptor = $convert.base64Decode(
    'CiRUdW5uZWxBcnRpZmFjdFR1bkV4ZWN1dGlvbkNhcGFiaWxpdHkSHAoJYWRkcmVzc2VzGAEgAy'
    'gJUglhZGRyZXNzZXMSEAoDbXR1GAIgASgNUgNtdHUSUwoQZG5zX2NhcHR1cmVfbW9kZRgDIAEo'
    'DjIpLm5ldHBpbG90LnYxLlR1bm5lbEFydGlmYWN0RE5TQ2FwdHVyZU1vZGVSDmRuc0NhcHR1cm'
    'VNb2RlEiMKDWRuc19hZGRyZXNzZXMYBCADKAlSDGRuc0FkZHJlc3NlcxIiCgphdXRvX3JvdXRl'
    'GAUgASgISABSCWF1dG9Sb3V0ZYgBARImCgxzdHJpY3Rfcm91dGUYBiABKAhIAVILc3RyaWN0Um'
    '91dGWIAQESFAoFc3RhY2sYByABKAlSBXN0YWNrQg0KC19hdXRvX3JvdXRlQg8KDV9zdHJpY3Rf'
    'cm91dGU=');

@$core.Deprecated('Use tunnelArtifactHostExecutionCapabilityDescriptor instead')
const TunnelArtifactHostExecutionCapability$json = {
  '1': 'TunnelArtifactHostExecutionCapability',
  '2': [
    {'1': 'capability_id', '3': 1, '4': 1, '5': 9, '10': 'capabilityId'},
    {'1': 'revision', '3': 2, '4': 1, '5': 13, '10': 'revision'},
    {
      '1': 'platform',
      '3': 3,
      '4': 1,
      '5': 14,
      '6': '.netpilot.v1.Platform',
      '10': 'platform'
    },
    {
      '1': 'ingress_mode',
      '3': 4,
      '4': 1,
      '5': 14,
      '6': '.netpilot.v1.TunnelArtifactIngressMode',
      '10': 'ingressMode'
    },
    {
      '1': 'tun',
      '3': 5,
      '4': 1,
      '5': 11,
      '6': '.netpilot.v1.TunnelArtifactTunExecutionCapability',
      '10': 'tun'
    },
    {
      '1': 'route_auto_detect_interface',
      '3': 6,
      '4': 1,
      '5': 8,
      '9': 0,
      '10': 'routeAutoDetectInterface',
      '17': true
    },
    {
      '1': 'rule_set_policy',
      '3': 7,
      '4': 1,
      '5': 14,
      '6': '.netpilot.v1.TunnelArtifactRuleSetPolicy',
      '10': 'ruleSetPolicy'
    },
    {
      '1': 'owner_rule_resolution',
      '3': 8,
      '4': 1,
      '5': 14,
      '6': '.netpilot.v1.TunnelArtifactOwnerRuleResolution',
      '10': 'ownerRuleResolution'
    },
  ],
  '8': [
    {'1': '_route_auto_detect_interface'},
  ],
};

/// Descriptor for `TunnelArtifactHostExecutionCapability`. Decode as a `google.protobuf.DescriptorProto`.
final $typed_data.Uint8List tunnelArtifactHostExecutionCapabilityDescriptor = $convert.base64Decode(
    'CiVUdW5uZWxBcnRpZmFjdEhvc3RFeGVjdXRpb25DYXBhYmlsaXR5EiMKDWNhcGFiaWxpdHlfaW'
    'QYASABKAlSDGNhcGFiaWxpdHlJZBIaCghyZXZpc2lvbhgCIAEoDVIIcmV2aXNpb24SMQoIcGxh'
    'dGZvcm0YAyABKA4yFS5uZXRwaWxvdC52MS5QbGF0Zm9ybVIIcGxhdGZvcm0SSQoMaW5ncmVzc1'
    '9tb2RlGAQgASgOMiYubmV0cGlsb3QudjEuVHVubmVsQXJ0aWZhY3RJbmdyZXNzTW9kZVILaW5n'
    'cmVzc01vZGUSQwoDdHVuGAUgASgLMjEubmV0cGlsb3QudjEuVHVubmVsQXJ0aWZhY3RUdW5FeG'
    'VjdXRpb25DYXBhYmlsaXR5UgN0dW4SQgobcm91dGVfYXV0b19kZXRlY3RfaW50ZXJmYWNlGAYg'
    'ASgISABSGHJvdXRlQXV0b0RldGVjdEludGVyZmFjZYgBARJQCg9ydWxlX3NldF9wb2xpY3kYBy'
    'ABKA4yKC5uZXRwaWxvdC52MS5UdW5uZWxBcnRpZmFjdFJ1bGVTZXRQb2xpY3lSDXJ1bGVTZXRQ'
    'b2xpY3kSYgoVb3duZXJfcnVsZV9yZXNvbHV0aW9uGAggASgOMi4ubmV0cGlsb3QudjEuVHVubm'
    'VsQXJ0aWZhY3RPd25lclJ1bGVSZXNvbHV0aW9uUhNvd25lclJ1bGVSZXNvbHV0aW9uQh4KHF9y'
    'b3V0ZV9hdXRvX2RldGVjdF9pbnRlcmZhY2U=');

@$core.Deprecated('Use mutationRefDescriptor instead')
const MutationRef$json = {
  '1': 'MutationRef',
  '2': [
    {'1': 'logical_id', '3': 1, '4': 1, '5': 9, '10': 'logicalId'},
    {
      '1': 'operation',
      '3': 2,
      '4': 1,
      '5': 14,
      '6': '.netpilot.v1.Operation',
      '10': 'operation'
    },
    {
      '1': 'payload_fingerprint',
      '3': 3,
      '4': 1,
      '5': 9,
      '10': 'payloadFingerprint'
    },
    {'1': 'created_unix_ms', '3': 4, '4': 1, '5': 3, '10': 'createdUnixMs'},
    {'1': 'expires_unix_ms', '3': 5, '4': 1, '5': 3, '10': 'expiresUnixMs'},
  ],
};

/// Descriptor for `MutationRef`. Decode as a `google.protobuf.DescriptorProto`.
final $typed_data.Uint8List mutationRefDescriptor = $convert.base64Decode(
    'CgtNdXRhdGlvblJlZhIdCgpsb2dpY2FsX2lkGAEgASgJUglsb2dpY2FsSWQSNAoJb3BlcmF0aW'
    '9uGAIgASgOMhYubmV0cGlsb3QudjEuT3BlcmF0aW9uUglvcGVyYXRpb24SLwoTcGF5bG9hZF9m'
    'aW5nZXJwcmludBgDIAEoCVIScGF5bG9hZEZpbmdlcnByaW50EiYKD2NyZWF0ZWRfdW5peF9tcx'
    'gEIAEoA1INY3JlYXRlZFVuaXhNcxImCg9leHBpcmVzX3VuaXhfbXMYBSABKANSDWV4cGlyZXNV'
    'bml4TXM=');

@$core.Deprecated('Use stateVersionDescriptor instead')
const StateVersion$json = {
  '1': 'StateVersion',
  '2': [
    {'1': 'lineage', '3': 1, '4': 1, '5': 9, '10': 'lineage'},
    {'1': 'generation', '3': 2, '4': 1, '5': 4, '10': 'generation'},
  ],
};

/// Descriptor for `StateVersion`. Decode as a `google.protobuf.DescriptorProto`.
final $typed_data.Uint8List stateVersionDescriptor = $convert.base64Decode(
    'CgxTdGF0ZVZlcnNpb24SGAoHbGluZWFnZRgBIAEoCVIHbGluZWFnZRIeCgpnZW5lcmF0aW9uGA'
    'IgASgEUgpnZW5lcmF0aW9u');

@$core.Deprecated('Use mutationReceiptDescriptor instead')
const MutationReceipt$json = {
  '1': 'MutationReceipt',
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
      '1': 'state_version',
      '3': 3,
      '4': 1,
      '5': 11,
      '6': '.netpilot.v1.StateVersion',
      '10': 'stateVersion'
    },
    {'1': 'terminal_unix_ms', '3': 4, '4': 1, '5': 3, '10': 'terminalUnixMs'},
  ],
};

/// Descriptor for `MutationReceipt`. Decode as a `google.protobuf.DescriptorProto`.
final $typed_data.Uint8List mutationReceiptDescriptor = $convert.base64Decode(
    'Cg9NdXRhdGlvblJlY2VpcHQSKgoDcmVmGAEgASgLMhgubmV0cGlsb3QudjEuTXV0YXRpb25SZW'
    'ZSA3JlZhIwCgVzdGF0ZRgCIAEoDjIaLm5ldHBpbG90LnYxLk11dGF0aW9uU3RhdGVSBXN0YXRl'
    'Ej4KDXN0YXRlX3ZlcnNpb24YAyABKAsyGS5uZXRwaWxvdC52MS5TdGF0ZVZlcnNpb25SDHN0YX'
    'RlVmVyc2lvbhIoChB0ZXJtaW5hbF91bml4X21zGAQgASgDUg50ZXJtaW5hbFVuaXhNcw==');

@$core.Deprecated('Use fieldViolationDescriptor instead')
const FieldViolation$json = {
  '1': 'FieldViolation',
  '2': [
    {'1': 'field', '3': 1, '4': 1, '5': 9, '10': 'field'},
    {'1': 'description', '3': 2, '4': 1, '5': 9, '10': 'description'},
  ],
};

/// Descriptor for `FieldViolation`. Decode as a `google.protobuf.DescriptorProto`.
final $typed_data.Uint8List fieldViolationDescriptor = $convert.base64Decode(
    'Cg5GaWVsZFZpb2xhdGlvbhIUCgVmaWVsZBgBIAEoCVIFZmllbGQSIAoLZGVzY3JpcHRpb24YAi'
    'ABKAlSC2Rlc2NyaXB0aW9u');

@$core.Deprecated('Use structuredErrorDescriptor instead')
const StructuredError$json = {
  '1': 'StructuredError',
  '2': [
    {
      '1': 'code',
      '3': 1,
      '4': 1,
      '5': 14,
      '6': '.netpilot.v1.ErrorCode',
      '10': 'code'
    },
    {
      '1': 'origin',
      '3': 2,
      '4': 1,
      '5': 14,
      '6': '.netpilot.v1.ErrorOrigin',
      '10': 'origin'
    },
    {'1': 'message', '3': 3, '4': 1, '5': 9, '10': 'message'},
    {'1': 'retryable', '3': 4, '4': 1, '5': 8, '10': 'retryable'},
    {
      '1': 'field_violations',
      '3': 5,
      '4': 3,
      '5': 11,
      '6': '.netpilot.v1.FieldViolation',
      '10': 'fieldViolations'
    },
    {
      '1': 'metadata',
      '3': 6,
      '4': 3,
      '5': 11,
      '6': '.netpilot.v1.StructuredError.MetadataEntry',
      '10': 'metadata'
    },
  ],
  '3': [StructuredError_MetadataEntry$json],
};

@$core.Deprecated('Use structuredErrorDescriptor instead')
const StructuredError_MetadataEntry$json = {
  '1': 'MetadataEntry',
  '2': [
    {'1': 'key', '3': 1, '4': 1, '5': 9, '10': 'key'},
    {'1': 'value', '3': 2, '4': 1, '5': 9, '10': 'value'},
  ],
  '7': {'7': true},
};

/// Descriptor for `StructuredError`. Decode as a `google.protobuf.DescriptorProto`.
final $typed_data.Uint8List structuredErrorDescriptor = $convert.base64Decode(
    'Cg9TdHJ1Y3R1cmVkRXJyb3ISKgoEY29kZRgBIAEoDjIWLm5ldHBpbG90LnYxLkVycm9yQ29kZV'
    'IEY29kZRIwCgZvcmlnaW4YAiABKA4yGC5uZXRwaWxvdC52MS5FcnJvck9yaWdpblIGb3JpZ2lu'
    'EhgKB21lc3NhZ2UYAyABKAlSB21lc3NhZ2USHAoJcmV0cnlhYmxlGAQgASgIUglyZXRyeWFibG'
    'USRgoQZmllbGRfdmlvbGF0aW9ucxgFIAMoCzIbLm5ldHBpbG90LnYxLkZpZWxkVmlvbGF0aW9u'
    'Ug9maWVsZFZpb2xhdGlvbnMSRgoIbWV0YWRhdGEYBiADKAsyKi5uZXRwaWxvdC52MS5TdHJ1Y3'
    'R1cmVkRXJyb3IuTWV0YWRhdGFFbnRyeVIIbWV0YWRhdGEaOwoNTWV0YWRhdGFFbnRyeRIQCgNr'
    'ZXkYASABKAlSA2tleRIUCgV2YWx1ZRgCIAEoCVIFdmFsdWU6AjgB');

@$core.Deprecated('Use traceContextDescriptor instead')
const TraceContext$json = {
  '1': 'TraceContext',
  '2': [
    {
      '1': 'traceparent',
      '3': 1,
      '4': 1,
      '5': 9,
      '9': 0,
      '10': 'traceparent',
      '17': true
    },
    {
      '1': 'tracestate',
      '3': 2,
      '4': 1,
      '5': 9,
      '9': 1,
      '10': 'tracestate',
      '17': true
    },
  ],
  '8': [
    {'1': '_traceparent'},
    {'1': '_tracestate'},
  ],
};

/// Descriptor for `TraceContext`. Decode as a `google.protobuf.DescriptorProto`.
final $typed_data.Uint8List traceContextDescriptor = $convert.base64Decode(
    'CgxUcmFjZUNvbnRleHQSJQoLdHJhY2VwYXJlbnQYASABKAlIAFILdHJhY2VwYXJlbnSIAQESIw'
    'oKdHJhY2VzdGF0ZRgCIAEoCUgBUgp0cmFjZXN0YXRliAEBQg4KDF90cmFjZXBhcmVudEINCgtf'
    'dHJhY2VzdGF0ZQ==');

@$core.Deprecated('Use transportLimitsDescriptor instead')
const TransportLimits$json = {
  '1': 'TransportLimits',
  '2': [
    {
      '1': 'max_request_bytes',
      '3': 1,
      '4': 1,
      '5': 13,
      '10': 'maxRequestBytes'
    },
    {
      '1': 'max_response_bytes',
      '3': 2,
      '4': 1,
      '5': 13,
      '10': 'maxResponseBytes'
    },
    {
      '1': 'max_in_flight_requests',
      '3': 3,
      '4': 1,
      '5': 13,
      '10': 'maxInFlightRequests'
    },
    {
      '1': 'default_deadline_ms',
      '3': 4,
      '4': 1,
      '5': 13,
      '10': 'defaultDeadlineMs'
    },
  ],
};

/// Descriptor for `TransportLimits`. Decode as a `google.protobuf.DescriptorProto`.
final $typed_data.Uint8List transportLimitsDescriptor = $convert.base64Decode(
    'Cg9UcmFuc3BvcnRMaW1pdHMSKgoRbWF4X3JlcXVlc3RfYnl0ZXMYASABKA1SD21heFJlcXVlc3'
    'RCeXRlcxIsChJtYXhfcmVzcG9uc2VfYnl0ZXMYAiABKA1SEG1heFJlc3BvbnNlQnl0ZXMSMwoW'
    'bWF4X2luX2ZsaWdodF9yZXF1ZXN0cxgDIAEoDVITbWF4SW5GbGlnaHRSZXF1ZXN0cxIuChNkZW'
    'ZhdWx0X2RlYWRsaW5lX21zGAQgASgNUhFkZWZhdWx0RGVhZGxpbmVNcw==');

@$core.Deprecated('Use operationCapabilityDescriptor instead')
const OperationCapability$json = {
  '1': 'OperationCapability',
  '2': [
    {
      '1': 'operation',
      '3': 1,
      '4': 1,
      '5': 14,
      '6': '.netpilot.v1.Operation',
      '10': 'operation'
    },
    {
      '1': 'owner',
      '3': 2,
      '4': 1,
      '5': 14,
      '6': '.netpilot.v1.OperationOwner',
      '10': 'owner'
    },
    {'1': 'enabled', '3': 3, '4': 1, '5': 8, '10': 'enabled'},
    {'1': 'cancellable', '3': 4, '4': 1, '5': 8, '10': 'cancellable'},
    {
      '1': 'mutation_ref_required',
      '3': 5,
      '4': 1,
      '5': 8,
      '10': 'mutationRefRequired'
    },
    {
      '1': 'max_request_bytes',
      '3': 6,
      '4': 1,
      '5': 13,
      '10': 'maxRequestBytes'
    },
    {
      '1': 'max_response_bytes',
      '3': 7,
      '4': 1,
      '5': 13,
      '10': 'maxResponseBytes'
    },
    {
      '1': 'tunnel_artifact_host_execution_capability',
      '3': 8,
      '4': 1,
      '5': 11,
      '6': '.netpilot.v1.TunnelArtifactHostExecutionCapability',
      '10': 'tunnelArtifactHostExecutionCapability'
    },
  ],
};

/// Descriptor for `OperationCapability`. Decode as a `google.protobuf.DescriptorProto`.
final $typed_data.Uint8List operationCapabilityDescriptor = $convert.base64Decode(
    'ChNPcGVyYXRpb25DYXBhYmlsaXR5EjQKCW9wZXJhdGlvbhgBIAEoDjIWLm5ldHBpbG90LnYxLk'
    '9wZXJhdGlvblIJb3BlcmF0aW9uEjEKBW93bmVyGAIgASgOMhsubmV0cGlsb3QudjEuT3BlcmF0'
    'aW9uT3duZXJSBW93bmVyEhgKB2VuYWJsZWQYAyABKAhSB2VuYWJsZWQSIAoLY2FuY2VsbGFibG'
    'UYBCABKAhSC2NhbmNlbGxhYmxlEjIKFW11dGF0aW9uX3JlZl9yZXF1aXJlZBgFIAEoCFITbXV0'
    'YXRpb25SZWZSZXF1aXJlZBIqChFtYXhfcmVxdWVzdF9ieXRlcxgGIAEoDVIPbWF4UmVxdWVzdE'
    'J5dGVzEiwKEm1heF9yZXNwb25zZV9ieXRlcxgHIAEoDVIQbWF4UmVzcG9uc2VCeXRlcxKMAQop'
    'dHVubmVsX2FydGlmYWN0X2hvc3RfZXhlY3V0aW9uX2NhcGFiaWxpdHkYCCABKAsyMi5uZXRwaW'
    'xvdC52MS5UdW5uZWxBcnRpZmFjdEhvc3RFeGVjdXRpb25DYXBhYmlsaXR5UiV0dW5uZWxBcnRp'
    'ZmFjdEhvc3RFeGVjdXRpb25DYXBhYmlsaXR5');

@$core.Deprecated('Use negotiateRequestDescriptor instead')
const NegotiateRequest$json = {
  '1': 'NegotiateRequest',
  '2': [
    {
      '1': 'supported_protocol_versions',
      '3': 1,
      '4': 3,
      '5': 13,
      '10': 'supportedProtocolVersions'
    },
    {
      '1': 'schema_fingerprint',
      '3': 2,
      '4': 1,
      '5': 9,
      '9': 0,
      '10': 'schemaFingerprint',
      '17': true
    },
    {'1': 'client_name', '3': 3, '4': 1, '5': 9, '10': 'clientName'},
    {'1': 'client_version', '3': 4, '4': 1, '5': 9, '10': 'clientVersion'},
    {
      '1': 'platform',
      '3': 5,
      '4': 1,
      '5': 14,
      '6': '.netpilot.v1.Platform',
      '10': 'platform'
    },
    {
      '1': 'requested_operations',
      '3': 6,
      '4': 3,
      '5': 14,
      '6': '.netpilot.v1.Operation',
      '10': 'requestedOperations'
    },
  ],
  '8': [
    {'1': '_schema_fingerprint'},
  ],
};

/// Descriptor for `NegotiateRequest`. Decode as a `google.protobuf.DescriptorProto`.
final $typed_data.Uint8List negotiateRequestDescriptor = $convert.base64Decode(
    'ChBOZWdvdGlhdGVSZXF1ZXN0Ej4KG3N1cHBvcnRlZF9wcm90b2NvbF92ZXJzaW9ucxgBIAMoDV'
    'IZc3VwcG9ydGVkUHJvdG9jb2xWZXJzaW9ucxIyChJzY2hlbWFfZmluZ2VycHJpbnQYAiABKAlI'
    'AFIRc2NoZW1hRmluZ2VycHJpbnSIAQESHwoLY2xpZW50X25hbWUYAyABKAlSCmNsaWVudE5hbW'
    'USJQoOY2xpZW50X3ZlcnNpb24YBCABKAlSDWNsaWVudFZlcnNpb24SMQoIcGxhdGZvcm0YBSAB'
    'KA4yFS5uZXRwaWxvdC52MS5QbGF0Zm9ybVIIcGxhdGZvcm0SSQoUcmVxdWVzdGVkX29wZXJhdG'
    'lvbnMYBiADKA4yFi5uZXRwaWxvdC52MS5PcGVyYXRpb25SE3JlcXVlc3RlZE9wZXJhdGlvbnNC'
    'FQoTX3NjaGVtYV9maW5nZXJwcmludA==');

@$core.Deprecated('Use negotiateResponseDescriptor instead')
const NegotiateResponse$json = {
  '1': 'NegotiateResponse',
  '2': [
    {
      '1': 'selected_protocol_version',
      '3': 1,
      '4': 1,
      '5': 13,
      '9': 0,
      '10': 'selectedProtocolVersion',
      '17': true
    },
    {
      '1': 'schema_fingerprint',
      '3': 2,
      '4': 1,
      '5': 9,
      '9': 1,
      '10': 'schemaFingerprint',
      '17': true
    },
    {
      '1': 'platform',
      '3': 3,
      '4': 1,
      '5': 14,
      '6': '.netpilot.v1.Platform',
      '10': 'platform'
    },
    {'1': 'platform_version', '3': 4, '4': 1, '5': 9, '10': 'platformVersion'},
    {'1': 'core_version', '3': 5, '4': 1, '5': 9, '10': 'coreVersion'},
    {
      '1': 'operations',
      '3': 6,
      '4': 3,
      '5': 11,
      '6': '.netpilot.v1.OperationCapability',
      '10': 'operations'
    },
    {
      '1': 'limits',
      '3': 7,
      '4': 1,
      '5': 11,
      '6': '.netpilot.v1.TransportLimits',
      '10': 'limits'
    },
    {
      '1': 'diagnostic_schema_version',
      '3': 8,
      '4': 1,
      '5': 13,
      '10': 'diagnosticSchemaVersion'
    },
    {'1': 'features', '3': 9, '4': 3, '5': 9, '10': 'features'},
  ],
  '8': [
    {'1': '_selected_protocol_version'},
    {'1': '_schema_fingerprint'},
  ],
};

/// Descriptor for `NegotiateResponse`. Decode as a `google.protobuf.DescriptorProto`.
final $typed_data.Uint8List negotiateResponseDescriptor = $convert.base64Decode(
    'ChFOZWdvdGlhdGVSZXNwb25zZRI/ChlzZWxlY3RlZF9wcm90b2NvbF92ZXJzaW9uGAEgASgNSA'
    'BSF3NlbGVjdGVkUHJvdG9jb2xWZXJzaW9uiAEBEjIKEnNjaGVtYV9maW5nZXJwcmludBgCIAEo'
    'CUgBUhFzY2hlbWFGaW5nZXJwcmludIgBARIxCghwbGF0Zm9ybRgDIAEoDjIVLm5ldHBpbG90Ln'
    'YxLlBsYXRmb3JtUghwbGF0Zm9ybRIpChBwbGF0Zm9ybV92ZXJzaW9uGAQgASgJUg9wbGF0Zm9y'
    'bVZlcnNpb24SIQoMY29yZV92ZXJzaW9uGAUgASgJUgtjb3JlVmVyc2lvbhJACgpvcGVyYXRpb2'
    '5zGAYgAygLMiAubmV0cGlsb3QudjEuT3BlcmF0aW9uQ2FwYWJpbGl0eVIKb3BlcmF0aW9ucxI0'
    'CgZsaW1pdHMYByABKAsyHC5uZXRwaWxvdC52MS5UcmFuc3BvcnRMaW1pdHNSBmxpbWl0cxI6Ch'
    'lkaWFnbm9zdGljX3NjaGVtYV92ZXJzaW9uGAggASgNUhdkaWFnbm9zdGljU2NoZW1hVmVyc2lv'
    'bhIaCghmZWF0dXJlcxgJIAMoCVIIZmVhdHVyZXNCHAoaX3NlbGVjdGVkX3Byb3RvY29sX3Zlcn'
    'Npb25CFQoTX3NjaGVtYV9maW5nZXJwcmludA==');

@$core.Deprecated('Use cancelRequestDescriptor instead')
const CancelRequest$json = {
  '1': 'CancelRequest',
  '2': [
    {'1': 'target_request_id', '3': 1, '4': 1, '5': 9, '10': 'targetRequestId'},
    {'1': 'reason', '3': 2, '4': 1, '5': 9, '10': 'reason'},
  ],
};

/// Descriptor for `CancelRequest`. Decode as a `google.protobuf.DescriptorProto`.
final $typed_data.Uint8List cancelRequestDescriptor = $convert.base64Decode(
    'Cg1DYW5jZWxSZXF1ZXN0EioKEXRhcmdldF9yZXF1ZXN0X2lkGAEgASgJUg90YXJnZXRSZXF1ZX'
    'N0SWQSFgoGcmVhc29uGAIgASgJUgZyZWFzb24=');

@$core.Deprecated('Use cancelResponseDescriptor instead')
const CancelResponse$json = {
  '1': 'CancelResponse',
  '2': [
    {'1': 'target_request_id', '3': 1, '4': 1, '5': 9, '10': 'targetRequestId'},
    {
      '1': 'disposition',
      '3': 2,
      '4': 1,
      '5': 14,
      '6': '.netpilot.v1.CancelDisposition',
      '10': 'disposition'
    },
  ],
};

/// Descriptor for `CancelResponse`. Decode as a `google.protobuf.DescriptorProto`.
final $typed_data.Uint8List cancelResponseDescriptor = $convert.base64Decode(
    'Cg5DYW5jZWxSZXNwb25zZRIqChF0YXJnZXRfcmVxdWVzdF9pZBgBIAEoCVIPdGFyZ2V0UmVxdW'
    'VzdElkEkAKC2Rpc3Bvc2l0aW9uGAIgASgOMh4ubmV0cGlsb3QudjEuQ2FuY2VsRGlzcG9zaXRp'
    'b25SC2Rpc3Bvc2l0aW9u');
