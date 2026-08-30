//
//  Generated code. Do not modify.
//  source: netpilot/v1/common.proto
//
// @dart = 3.3

// ignore_for_file: annotate_overrides, camel_case_types, comment_references
// ignore_for_file: constant_identifier_names, library_prefixes
// ignore_for_file: non_constant_identifier_names, prefer_final_fields
// ignore_for_file: unnecessary_import, unnecessary_this, unused_import

import 'dart:core' as $core;

import 'package:protobuf/protobuf.dart' as $pb;

/// Platform identifies the host that owns platform-specific operations.
class Platform extends $pb.ProtobufEnum {
  static const Platform PLATFORM_UNSPECIFIED =
      Platform._(0, _omitEnumNames ? '' : 'PLATFORM_UNSPECIFIED');
  static const Platform PLATFORM_ANDROID =
      Platform._(1, _omitEnumNames ? '' : 'PLATFORM_ANDROID');
  static const Platform PLATFORM_LINUX =
      Platform._(2, _omitEnumNames ? '' : 'PLATFORM_LINUX');
  static const Platform PLATFORM_MACOS =
      Platform._(3, _omitEnumNames ? '' : 'PLATFORM_MACOS');
  static const Platform PLATFORM_WINDOWS =
      Platform._(4, _omitEnumNames ? '' : 'PLATFORM_WINDOWS');

  static const $core.List<Platform> values = <Platform>[
    PLATFORM_UNSPECIFIED,
    PLATFORM_ANDROID,
    PLATFORM_LINUX,
    PLATFORM_MACOS,
    PLATFORM_WINDOWS,
  ];

  static final $core.Map<$core.int, Platform> _byValue =
      $pb.ProtobufEnum.initByValue(values);
  static Platform? valueOf($core.int value) => _byValue[value];

  const Platform._(super.v, super.n);
}

/// TunnelArtifactIngressMode selects the execution-engine ingress that a Host
/// can truthfully materialize. Core must never infer this value from Platform.
class TunnelArtifactIngressMode extends $pb.ProtobufEnum {
  static const TunnelArtifactIngressMode
      TUNNEL_ARTIFACT_INGRESS_MODE_UNSPECIFIED = TunnelArtifactIngressMode._(
          0, _omitEnumNames ? '' : 'TUNNEL_ARTIFACT_INGRESS_MODE_UNSPECIFIED');
  static const TunnelArtifactIngressMode TUNNEL_ARTIFACT_INGRESS_MODE_TUN =
      TunnelArtifactIngressMode._(
          1, _omitEnumNames ? '' : 'TUNNEL_ARTIFACT_INGRESS_MODE_TUN');

  static const $core.List<TunnelArtifactIngressMode> values =
      <TunnelArtifactIngressMode>[
    TUNNEL_ARTIFACT_INGRESS_MODE_UNSPECIFIED,
    TUNNEL_ARTIFACT_INGRESS_MODE_TUN,
  ];

  static final $core.Map<$core.int, TunnelArtifactIngressMode> _byValue =
      $pb.ProtobufEnum.initByValue(values);
  static TunnelArtifactIngressMode? valueOf($core.int value) => _byValue[value];

  const TunnelArtifactIngressMode._(super.v, super.n);
}

/// TunnelArtifactDNSCaptureMode describes how the selected ingress captures
/// DNS traffic. Additional modes require an explicit schema revision.
class TunnelArtifactDNSCaptureMode extends $pb.ProtobufEnum {
  static const TunnelArtifactDNSCaptureMode
      TUNNEL_ARTIFACT_DNS_CAPTURE_MODE_UNSPECIFIED =
      TunnelArtifactDNSCaptureMode._(0,
          _omitEnumNames ? '' : 'TUNNEL_ARTIFACT_DNS_CAPTURE_MODE_UNSPECIFIED');
  static const TunnelArtifactDNSCaptureMode
      TUNNEL_ARTIFACT_DNS_CAPTURE_MODE_HIJACK = TunnelArtifactDNSCaptureMode._(
          1, _omitEnumNames ? '' : 'TUNNEL_ARTIFACT_DNS_CAPTURE_MODE_HIJACK');

  static const $core.List<TunnelArtifactDNSCaptureMode> values =
      <TunnelArtifactDNSCaptureMode>[
    TUNNEL_ARTIFACT_DNS_CAPTURE_MODE_UNSPECIFIED,
    TUNNEL_ARTIFACT_DNS_CAPTURE_MODE_HIJACK,
  ];

  static final $core.Map<$core.int, TunnelArtifactDNSCaptureMode> _byValue =
      $pb.ProtobufEnum.initByValue(values);
  static TunnelArtifactDNSCaptureMode? valueOf($core.int value) =>
      _byValue[value];

  const TunnelArtifactDNSCaptureMode._(super.v, super.n);
}

/// TunnelArtifactRuleSetPolicy is the external-resource boundary accepted by
/// the Host. SELF_CONTAINED forbids remote downloads and Host filesystem paths.
class TunnelArtifactRuleSetPolicy extends $pb.ProtobufEnum {
  static const TunnelArtifactRuleSetPolicy
      TUNNEL_ARTIFACT_RULE_SET_POLICY_UNSPECIFIED =
      TunnelArtifactRuleSetPolicy._(0,
          _omitEnumNames ? '' : 'TUNNEL_ARTIFACT_RULE_SET_POLICY_UNSPECIFIED');
  static const TunnelArtifactRuleSetPolicy
      TUNNEL_ARTIFACT_RULE_SET_POLICY_SELF_CONTAINED =
      TunnelArtifactRuleSetPolicy._(
          1,
          _omitEnumNames
              ? ''
              : 'TUNNEL_ARTIFACT_RULE_SET_POLICY_SELF_CONTAINED');

  /// The selected engine may download and cache providers, but every provider
  /// path must remain inside the engine-owned home directory.
  static const TunnelArtifactRuleSetPolicy
      TUNNEL_ARTIFACT_RULE_SET_POLICY_ENGINE_MANAGED_REMOTE =
      TunnelArtifactRuleSetPolicy._(
          2,
          _omitEnumNames
              ? ''
              : 'TUNNEL_ARTIFACT_RULE_SET_POLICY_ENGINE_MANAGED_REMOTE');

  static const $core.List<TunnelArtifactRuleSetPolicy> values =
      <TunnelArtifactRuleSetPolicy>[
    TUNNEL_ARTIFACT_RULE_SET_POLICY_UNSPECIFIED,
    TUNNEL_ARTIFACT_RULE_SET_POLICY_SELF_CONTAINED,
    TUNNEL_ARTIFACT_RULE_SET_POLICY_ENGINE_MANAGED_REMOTE,
  ];

  static final $core.Map<$core.int, TunnelArtifactRuleSetPolicy> _byValue =
      $pb.ProtobufEnum.initByValue(values);
  static TunnelArtifactRuleSetPolicy? valueOf($core.int value) =>
      _byValue[value];

  const TunnelArtifactRuleSetPolicy._(super.v, super.n);
}

/// TunnelArtifactOwnerRuleResolution declares whether the Host can attach a
/// trustworthy process/package and UID owner to connections accepted through
/// the selected ingress. Core must reject owner-dependent rules when this is
/// explicitly unavailable instead of compiling rules that silently fall
/// through at runtime.
class TunnelArtifactOwnerRuleResolution extends $pb.ProtobufEnum {
  static const TunnelArtifactOwnerRuleResolution
      TUNNEL_ARTIFACT_OWNER_RULE_RESOLUTION_UNSPECIFIED =
      TunnelArtifactOwnerRuleResolution._(
          0,
          _omitEnumNames
              ? ''
              : 'TUNNEL_ARTIFACT_OWNER_RULE_RESOLUTION_UNSPECIFIED');
  static const TunnelArtifactOwnerRuleResolution
      TUNNEL_ARTIFACT_OWNER_RULE_RESOLUTION_UNAVAILABLE =
      TunnelArtifactOwnerRuleResolution._(
          1,
          _omitEnumNames
              ? ''
              : 'TUNNEL_ARTIFACT_OWNER_RULE_RESOLUTION_UNAVAILABLE');
  static const TunnelArtifactOwnerRuleResolution
      TUNNEL_ARTIFACT_OWNER_RULE_RESOLUTION_PROCESS_AND_UID =
      TunnelArtifactOwnerRuleResolution._(
          2,
          _omitEnumNames
              ? ''
              : 'TUNNEL_ARTIFACT_OWNER_RULE_RESOLUTION_PROCESS_AND_UID');

  static const $core.List<TunnelArtifactOwnerRuleResolution> values =
      <TunnelArtifactOwnerRuleResolution>[
    TUNNEL_ARTIFACT_OWNER_RULE_RESOLUTION_UNSPECIFIED,
    TUNNEL_ARTIFACT_OWNER_RULE_RESOLUTION_UNAVAILABLE,
    TUNNEL_ARTIFACT_OWNER_RULE_RESOLUTION_PROCESS_AND_UID,
  ];

  static final $core.Map<$core.int, TunnelArtifactOwnerRuleResolution>
      _byValue = $pb.ProtobufEnum.initByValue(values);
  static TunnelArtifactOwnerRuleResolution? valueOf($core.int value) =>
      _byValue[value];

  const TunnelArtifactOwnerRuleResolution._(super.v, super.n);
}

/// OperationOwner keeps the platform-independent core boundary explicit.
class OperationOwner extends $pb.ProtobufEnum {
  static const OperationOwner OPERATION_OWNER_UNSPECIFIED =
      OperationOwner._(0, _omitEnumNames ? '' : 'OPERATION_OWNER_UNSPECIFIED');
  static const OperationOwner OPERATION_OWNER_CORE =
      OperationOwner._(1, _omitEnumNames ? '' : 'OPERATION_OWNER_CORE');
  static const OperationOwner OPERATION_OWNER_PLATFORM_HOST = OperationOwner._(
      2, _omitEnumNames ? '' : 'OPERATION_OWNER_PLATFORM_HOST');
  static const OperationOwner OPERATION_OWNER_HOST_INTERNAL = OperationOwner._(
      3, _omitEnumNames ? '' : 'OPERATION_OWNER_HOST_INTERNAL');

  static const $core.List<OperationOwner> values = <OperationOwner>[
    OPERATION_OWNER_UNSPECIFIED,
    OPERATION_OWNER_CORE,
    OPERATION_OWNER_PLATFORM_HOST,
    OPERATION_OWNER_HOST_INTERNAL,
  ];

  static final $core.Map<$core.int, OperationOwner> _byValue =
      $pb.ProtobufEnum.initByValue(values);
  static OperationOwner? valueOf($core.int value) => _byValue[value];

  const OperationOwner._(super.v, super.n);
}

/// Operation is the stable capability identifier. Field numbers intentionally
/// match the corresponding ExecuteRequest and ExecuteResponse oneof fields.
class Operation extends $pb.ProtobufEnum {
  static const Operation OPERATION_UNSPECIFIED =
      Operation._(0, _omitEnumNames ? '' : 'OPERATION_UNSPECIFIED');
  static const Operation OPERATION_INITIALIZE_CORE =
      Operation._(100, _omitEnumNames ? '' : 'OPERATION_INITIALIZE_CORE');
  static const Operation OPERATION_FLUSH_CORE =
      Operation._(101, _omitEnumNames ? '' : 'OPERATION_FLUSH_CORE');
  static const Operation OPERATION_CLOSE_CORE =
      Operation._(102, _omitEnumNames ? '' : 'OPERATION_CLOSE_CORE');
  static const Operation OPERATION_IMPORT_PROFILE =
      Operation._(103, _omitEnumNames ? '' : 'OPERATION_IMPORT_PROFILE');
  static const Operation OPERATION_SAVE_PROFILE =
      Operation._(104, _omitEnumNames ? '' : 'OPERATION_SAVE_PROFILE');
  static const Operation OPERATION_LIST_PROFILES =
      Operation._(105, _omitEnumNames ? '' : 'OPERATION_LIST_PROFILES');
  static const Operation OPERATION_ACTIVATE_PROFILE =
      Operation._(106, _omitEnumNames ? '' : 'OPERATION_ACTIVATE_PROFILE');
  static const Operation OPERATION_RENAME_PROFILE =
      Operation._(107, _omitEnumNames ? '' : 'OPERATION_RENAME_PROFILE');
  static const Operation OPERATION_DELETE_PROFILE =
      Operation._(108, _omitEnumNames ? '' : 'OPERATION_DELETE_PROFILE');
  static const Operation OPERATION_PREPARE_TUNNEL_ARTIFACT = Operation._(
      109, _omitEnumNames ? '' : 'OPERATION_PREPARE_TUNNEL_ARTIFACT');
  static const Operation OPERATION_GET_RUNTIME_CONFIG =
      Operation._(110, _omitEnumNames ? '' : 'OPERATION_GET_RUNTIME_CONFIG');
  static const Operation OPERATION_UPSERT_RUNTIME_POLICY =
      Operation._(111, _omitEnumNames ? '' : 'OPERATION_UPSERT_RUNTIME_POLICY');
  static const Operation OPERATION_UPSERT_RULE_OVERLAY =
      Operation._(112, _omitEnumNames ? '' : 'OPERATION_UPSERT_RULE_OVERLAY');
  static const Operation OPERATION_DELETE_RULE_OVERLAY =
      Operation._(113, _omitEnumNames ? '' : 'OPERATION_DELETE_RULE_OVERLAY');
  static const Operation OPERATION_CLEAR_DECISION_CACHE =
      Operation._(114, _omitEnumNames ? '' : 'OPERATION_CLEAR_DECISION_CACHE');
  static const Operation OPERATION_RESTORE_DECISION_CACHE = Operation._(
      115, _omitEnumNames ? '' : 'OPERATION_RESTORE_DECISION_CACHE');
  static const Operation OPERATION_CLEAR_RUNTIME_DIAGNOSTICS = Operation._(
      116, _omitEnumNames ? '' : 'OPERATION_CLEAR_RUNTIME_DIAGNOSTICS');
  static const Operation OPERATION_REPORT_METRIC_SAMPLES =
      Operation._(117, _omitEnumNames ? '' : 'OPERATION_REPORT_METRIC_SAMPLES');
  static const Operation OPERATION_REPORT_RUNTIME_OBSERVATIONS = Operation._(
      118, _omitEnumNames ? '' : 'OPERATION_REPORT_RUNTIME_OBSERVATIONS');
  static const Operation OPERATION_REDACT_TEXT =
      Operation._(119, _omitEnumNames ? '' : 'OPERATION_REDACT_TEXT');
  static const Operation OPERATION_QUERY_MUTATION =
      Operation._(120, _omitEnumNames ? '' : 'OPERATION_QUERY_MUTATION');
  static const Operation OPERATION_LIST_MUTATIONS =
      Operation._(121, _omitEnumNames ? '' : 'OPERATION_LIST_MUTATIONS');

  /// Core-owned maintenance transition. The caller selects a profile, while
  /// Core supplies the evaluation clock and returns the authoritative snapshot
  /// reached after reconciling every due decision-cache entry.
  static const Operation OPERATION_RECONCILE_EXPIRED_DECISION_CACHES =
      Operation._(122,
          _omitEnumNames ? '' : 'OPERATION_RECONCILE_EXPIRED_DECISION_CACHES');

  /// Host-internal pure planning operation. Platform hosts send an immutable
  /// runtime planning snapshot; Core interprets policy and rule precedence.
  static const Operation OPERATION_PLAN_RUNTIME_PATHS =
      Operation._(123, _omitEnumNames ? '' : 'OPERATION_PLAN_RUNTIME_PATHS');

  /// Content-addressed Core read. Profile lists expose metadata only; callers
  /// must fence an explicit raw-content read with the full content SHA-256.
  static const Operation OPERATION_GET_PROFILE_CONTENT =
      Operation._(124, _omitEnumNames ? '' : 'OPERATION_GET_PROFILE_CONTENT');

  /// Core-owned bounded upload state machine. Large profile bodies cross the
  /// 64 KiB control envelope only as independently verified chunks.
  static const Operation OPERATION_PUT_PROFILE_CONTENT =
      Operation._(125, _omitEnumNames ? '' : 'OPERATION_PUT_PROFILE_CONTENT');

  /// Pure Mihomo artifact preview for staged draft content. The body is carried
  /// by the same OP125 lease attachment used by import/save and is never stored.
  static const Operation OPERATION_PREVIEW_PROFILE_ARTIFACT = Operation._(
      126, _omitEnumNames ? '' : 'OPERATION_PREVIEW_PROFILE_ARTIFACT');

  /// Stable Core-owned pagination over the complete currently retained runtime
  /// observation window after exact tunnel-owner filtering.
  static const Operation OPERATION_LIST_RUNTIME_OBSERVATIONS = Operation._(
      127, _omitEnumNames ? '' : 'OPERATION_LIST_RUNTIME_OBSERVATIONS');

  /// Stable Core-owned pagination over the complete currently retained runtime
  /// metric-sample window after exact tunnel-owner filtering.
  static const Operation OPERATION_LIST_RUNTIME_METRIC_SAMPLES = Operation._(
      128, _omitEnumNames ? '' : 'OPERATION_LIST_RUNTIME_METRIC_SAMPLES');

  /// Stable Core-owned pagination over one profile's retained runtime-change
  /// history. Runtime changes are Core history and never inherit tunnel owner.
  static const Operation OPERATION_LIST_RUNTIME_CHANGES =
      Operation._(129, _omitEnumNames ? '' : 'OPERATION_LIST_RUNTIME_CHANGES');

  /// Content-addressed typed detail read. This keeps OP105 catalogue pages
  /// bounded while preserving one exact full Profile snapshot for hydration.
  static const Operation OPERATION_GET_PROFILE_DETAIL =
      Operation._(130, _omitEnumNames ? '' : 'OPERATION_GET_PROFILE_DETAIL');

  /// Core-owned bounded resolution of every versioned built-in routing policy
  /// against one exact Profile snapshot.
  static const Operation OPERATION_LIST_BUILT_IN_POLICIES = Operation._(
      131, _omitEnumNames ? '' : 'OPERATION_LIST_BUILT_IN_POLICIES');

  /// Host-internal durable handoff from the legacy Android smart-routing
  /// preference to Core-owned RoutingPolicyBundle authority.
  static const Operation OPERATION_ADOPT_LEGACY_ROUTING_POLICY_AUTHORITY =
      Operation._(
          132,
          _omitEnumNames
              ? ''
              : 'OPERATION_ADOPT_LEGACY_ROUTING_POLICY_AUTHORITY');

  /// Host-internal pure read of one canonical observe-only RoutePlanSnapshot.
  /// The response is installed through the separate lightweight native API and
  /// never implies a Mihomo YAML reload.
  static const Operation OPERATION_BUILD_ROUTE_PLAN_SNAPSHOT = Operation._(
      133, _omitEnumNames ? '' : 'OPERATION_BUILD_ROUTE_PLAN_SNAPSHOT');
  static const Operation OPERATION_GET_PROFILE_LIFECYCLE =
      Operation._(134, _omitEnumNames ? '' : 'OPERATION_GET_PROFILE_LIFECYCLE');
  static const Operation OPERATION_GET_PROFILE_REVISION =
      Operation._(135, _omitEnumNames ? '' : 'OPERATION_GET_PROFILE_REVISION');
  static const Operation OPERATION_PREVIEW_PROFILE_UPDATE = Operation._(
      136, _omitEnumNames ? '' : 'OPERATION_PREVIEW_PROFILE_UPDATE');
  static const Operation OPERATION_APPLY_PROFILE_UPDATE =
      Operation._(137, _omitEnumNames ? '' : 'OPERATION_APPLY_PROFILE_UPDATE');
  static const Operation OPERATION_UPDATE_PROFILE_SUBSCRIPTION = Operation._(
      138, _omitEnumNames ? '' : 'OPERATION_UPDATE_PROFILE_SUBSCRIPTION');
  static const Operation OPERATION_GET_APP_VPN_SCOPE =
      Operation._(139, _omitEnumNames ? '' : 'OPERATION_GET_APP_VPN_SCOPE');
  static const Operation OPERATION_UPDATE_APP_VPN_SCOPE =
      Operation._(140, _omitEnumNames ? '' : 'OPERATION_UPDATE_APP_VPN_SCOPE');

  /// Host-internal native attempt facts. This never asserts application success.
  static const Operation OPERATION_REPORT_RUNTIME_TARGET_EVIDENCE = Operation._(
      141, _omitEnumNames ? '' : 'OPERATION_REPORT_RUNTIME_TARGET_EVIDENCE');
  static const Operation OPERATION_READ_RUNTIME_TARGET_EVIDENCE = Operation._(
      142, _omitEnumNames ? '' : 'OPERATION_READ_RUNTIME_TARGET_EVIDENCE');
  static const Operation OPERATION_CLEAR_RUNTIME_TARGET_EVIDENCE = Operation._(
      143, _omitEnumNames ? '' : 'OPERATION_CLEAR_RUNTIME_TARGET_EVIDENCE');
  static const Operation OPERATION_REPORT_RUNTIME_DNS_EVIDENCE = Operation._(
      144, _omitEnumNames ? '' : 'OPERATION_REPORT_RUNTIME_DNS_EVIDENCE');
  static const Operation OPERATION_READ_RUNTIME_DNS_EVIDENCE = Operation._(
      145, _omitEnumNames ? '' : 'OPERATION_READ_RUNTIME_DNS_EVIDENCE');

  /// Independent, bounded target directives; never persistent YAML overlays.
  static const Operation OPERATION_READ_RUNTIME_TEMPORARY_TARGET_ROUTE =
      Operation._(
          146,
          _omitEnumNames
              ? ''
              : 'OPERATION_READ_RUNTIME_TEMPORARY_TARGET_ROUTE');
  static const Operation OPERATION_PREVIEW_RUNTIME_TEMPORARY_TARGET_ROUTE =
      Operation._(
          147,
          _omitEnumNames
              ? ''
              : 'OPERATION_PREVIEW_RUNTIME_TEMPORARY_TARGET_ROUTE');
  static const Operation OPERATION_APPLY_RUNTIME_TEMPORARY_TARGET_ROUTE =
      Operation._(
          148,
          _omitEnumNames
              ? ''
              : 'OPERATION_APPLY_RUNTIME_TEMPORARY_TARGET_ROUTE');
  static const Operation OPERATION_REVOKE_RUNTIME_TEMPORARY_TARGET_ROUTE =
      Operation._(
          149,
          _omitEnumNames
              ? ''
              : 'OPERATION_REVOKE_RUNTIME_TEMPORARY_TARGET_ROUTE');
  static const Operation OPERATION_READ_RUNTIME_PERSISTENT_REPAIRS =
      Operation._(150,
          _omitEnumNames ? '' : 'OPERATION_READ_RUNTIME_PERSISTENT_REPAIRS');
  static const Operation OPERATION_PREVIEW_RUNTIME_PERSISTENT_REPAIR =
      Operation._(151,
          _omitEnumNames ? '' : 'OPERATION_PREVIEW_RUNTIME_PERSISTENT_REPAIR');
  static const Operation OPERATION_APPLY_RUNTIME_PERSISTENT_REPAIR =
      Operation._(152,
          _omitEnumNames ? '' : 'OPERATION_APPLY_RUNTIME_PERSISTENT_REPAIR');
  static const Operation OPERATION_REVOKE_RUNTIME_PERSISTENT_REPAIR =
      Operation._(153,
          _omitEnumNames ? '' : 'OPERATION_REVOKE_RUNTIME_PERSISTENT_REPAIR');
  static const Operation OPERATION_SET_RUNTIME_PERSISTENT_REPAIR_ENABLED =
      Operation._(
          154,
          _omitEnumNames
              ? ''
              : 'OPERATION_SET_RUNTIME_PERSISTENT_REPAIR_ENABLED');
  static const Operation OPERATION_READ_PROFILE_REPAIR_INPUTS = Operation._(
      155, _omitEnumNames ? '' : 'OPERATION_READ_PROFILE_REPAIR_INPUTS');
  static const Operation OPERATION_DELETE_PROFILE_REPAIR_INPUT = Operation._(
      156, _omitEnumNames ? '' : 'OPERATION_DELETE_PROFILE_REPAIR_INPUT');
  static const Operation OPERATION_READ_ENHANCEMENT_GRANT_CHOICES = Operation._(
      157, _omitEnumNames ? '' : 'OPERATION_READ_ENHANCEMENT_GRANT_CHOICES');
  static const Operation OPERATION_PREVIEW_ENHANCEMENT_GRANT = Operation._(
      158, _omitEnumNames ? '' : 'OPERATION_PREVIEW_ENHANCEMENT_GRANT');
  static const Operation OPERATION_CONFIRM_ENHANCEMENT_GRANT = Operation._(
      159, _omitEnumNames ? '' : 'OPERATION_CONFIRM_ENHANCEMENT_GRANT');
  static const Operation OPERATION_REVOKE_ENHANCEMENT_GRANT = Operation._(
      160, _omitEnumNames ? '' : 'OPERATION_REVOKE_ENHANCEMENT_GRANT');
  static const Operation OPERATION_READ_ENHANCEMENT_GRANTS = Operation._(
      161, _omitEnumNames ? '' : 'OPERATION_READ_ENHANCEMENT_GRANTS');

  /// Inert scoped evidence lifecycle. These operations never grant execution.
  static const Operation OPERATION_READ_RUNTIME_ENHANCEMENT_TARGET_CACHE =
      Operation._(
          162,
          _omitEnumNames
              ? ''
              : 'OPERATION_READ_RUNTIME_ENHANCEMENT_TARGET_CACHE');
  static const Operation OPERATION_CLEAR_RUNTIME_ENHANCEMENT_TARGET_CACHE =
      Operation._(
          163,
          _omitEnumNames
              ? ''
              : 'OPERATION_CLEAR_RUNTIME_ENHANCEMENT_TARGET_CACHE');
  static const Operation OPERATION_RESTORE_RUNTIME_ENHANCEMENT_TARGET_CACHE =
      Operation._(
          164,
          _omitEnumNames
              ? ''
              : 'OPERATION_RESTORE_RUNTIME_ENHANCEMENT_TARGET_CACHE');

  /// Exact TCP target control; never grants routes or refills trial allowance.
  static const Operation OPERATION_SET_RUNTIME_TARGET_TRANSFER_PAUSED =
      Operation._(165,
          _omitEnumNames ? '' : 'OPERATION_SET_RUNTIME_TARGET_TRANSFER_PAUSED');
  static const Operation OPERATION_SET_SELECTOR_GROUP_SELECTION = Operation._(
      166, _omitEnumNames ? '' : 'OPERATION_SET_SELECTOR_GROUP_SELECTION');

  /// Read-only PLATFORM_HOST operation over the active native tunnel.
  static const Operation OPERATION_READ_LIVE_SELECTOR_GROUPS = Operation._(
      167, _omitEnumNames ? '' : 'OPERATION_READ_LIVE_SELECTOR_GROUPS');
  static const Operation OPERATION_RECOVER_RUNTIME_DNS =
      Operation._(225, _omitEnumNames ? '' : 'OPERATION_RECOVER_RUNTIME_DNS');
  static const Operation OPERATION_VERIFY_RUNTIME_TARGET =
      Operation._(226, _omitEnumNames ? '' : 'OPERATION_VERIFY_RUNTIME_TARGET');
  static const Operation OPERATION_TARGET_OPERATION_INTENT = Operation._(
      227, _omitEnumNames ? '' : 'OPERATION_TARGET_OPERATION_INTENT');
  static const Operation OPERATION_REPORT_UI_HEARTBEAT =
      Operation._(200, _omitEnumNames ? '' : 'OPERATION_REPORT_UI_HEARTBEAT');
  static const Operation OPERATION_REPORT_UI_SESSION_END =
      Operation._(201, _omitEnumNames ? '' : 'OPERATION_REPORT_UI_SESSION_END');
  static const Operation OPERATION_PROBE_PATHS =
      Operation._(202, _omitEnumNames ? '' : 'OPERATION_PROBE_PATHS');

  /// Dedicated Host preference read; never carries Core profile data.
  static const Operation OPERATION_LOAD_UI_PREFERENCES =
      Operation._(203, _omitEnumNames ? '' : 'OPERATION_LOAD_UI_PREFERENCES');

  /// Explicit Host language-preference mutation with compare-and-set fencing.
  static const Operation OPERATION_UPDATE_UI_PREFERENCES =
      Operation._(204, _omitEnumNames ? '' : 'OPERATION_UPDATE_UI_PREFERENCES');
  static const Operation OPERATION_APPLY_TUNNEL_PREFERENCES = Operation._(
      205, _omitEnumNames ? '' : 'OPERATION_APPLY_TUNNEL_PREFERENCES');
  static const Operation OPERATION_GET_NOTIFICATION_PERMISSION_STATUS =
      Operation._(206,
          _omitEnumNames ? '' : 'OPERATION_GET_NOTIFICATION_PERMISSION_STATUS');
  static const Operation OPERATION_ENSURE_NOTIFICATION_PERMISSION = Operation._(
      207, _omitEnumNames ? '' : 'OPERATION_ENSURE_NOTIFICATION_PERMISSION');
  static const Operation OPERATION_OPEN_APP_SETTINGS =
      Operation._(208, _omitEnumNames ? '' : 'OPERATION_OPEN_APP_SETTINGS');

  /// Reserved disabled tombstone. Battery-optimization settings are opened via
  /// OPERATION_OPEN_APP_SETTINGS with SETTINGS_DESTINATION_BATTERY_OPTIMIZATION.
  static const Operation OPERATION_OPEN_BATTERY_OPTIMIZATION_SETTINGS =
      Operation._(209,
          _omitEnumNames ? '' : 'OPERATION_OPEN_BATTERY_OPTIMIZATION_SETTINGS');
  static const Operation OPERATION_EXPORT_DIAGNOSTICS =
      Operation._(210, _omitEnumNames ? '' : 'OPERATION_EXPORT_DIAGNOSTICS');
  static const Operation OPERATION_PICK_PROFILE_FILE =
      Operation._(211, _omitEnumNames ? '' : 'OPERATION_PICK_PROFILE_FILE');
  static const Operation OPERATION_START_TUNNEL =
      Operation._(212, _omitEnumNames ? '' : 'OPERATION_START_TUNNEL');
  static const Operation OPERATION_STOP_TUNNEL =
      Operation._(213, _omitEnumNames ? '' : 'OPERATION_STOP_TUNNEL');
  static const Operation OPERATION_GET_TUNNEL_STATUS =
      Operation._(214, _omitEnumNames ? '' : 'OPERATION_GET_TUNNEL_STATUS');
  static const Operation OPERATION_RECOVER_TUNNEL_SESSION = Operation._(
      215, _omitEnumNames ? '' : 'OPERATION_RECOVER_TUNNEL_SESSION');
  static const Operation OPERATION_QUERY_HOST_COMMAND =
      Operation._(216, _omitEnumNames ? '' : 'OPERATION_QUERY_HOST_COMMAND');
  static const Operation OPERATION_LIST_HOST_COMMANDS =
      Operation._(217, _omitEnumNames ? '' : 'OPERATION_LIST_HOST_COMMANDS');
  static const Operation OPERATION_GET_HOST_DIAGNOSTICS =
      Operation._(218, _omitEnumNames ? '' : 'OPERATION_GET_HOST_DIAGNOSTICS');

  /// One atomic Host-durable startup snapshot followed by a separately sampled
  /// volatile runtime observation. The runtime section never claims the Host
  /// version carried by the durable section.
  static const Operation OPERATION_GET_HOST_SNAPSHOT =
      Operation._(219, _omitEnumNames ? '' : 'OPERATION_GET_HOST_SNAPSHOT');
  static const Operation OPERATION_LIST_INSTALLED_APPS =
      Operation._(220, _omitEnumNames ? '' : 'OPERATION_LIST_INSTALLED_APPS');
  static const Operation OPERATION_READ_RULE_DRAFT =
      Operation._(221, _omitEnumNames ? '' : 'OPERATION_READ_RULE_DRAFT');
  static const Operation OPERATION_WRITE_RULE_DRAFT =
      Operation._(222, _omitEnumNames ? '' : 'OPERATION_WRITE_RULE_DRAFT');
  static const Operation OPERATION_DELETE_RULE_DRAFT =
      Operation._(223, _omitEnumNames ? '' : 'OPERATION_DELETE_RULE_DRAFT');
  static const Operation OPERATION_FETCH_PROFILE_SUBSCRIPTION = Operation._(
      224, _omitEnumNames ? '' : 'OPERATION_FETCH_PROFILE_SUBSCRIPTION');
  static const Operation OPERATION_PROFILE_SUBSCRIPTION_CHECK_SETTINGS =
      Operation._(
          228,
          _omitEnumNames
              ? ''
              : 'OPERATION_PROFILE_SUBSCRIPTION_CHECK_SETTINGS');

  static const $core.List<Operation> values = <Operation>[
    OPERATION_UNSPECIFIED,
    OPERATION_INITIALIZE_CORE,
    OPERATION_FLUSH_CORE,
    OPERATION_CLOSE_CORE,
    OPERATION_IMPORT_PROFILE,
    OPERATION_SAVE_PROFILE,
    OPERATION_LIST_PROFILES,
    OPERATION_ACTIVATE_PROFILE,
    OPERATION_RENAME_PROFILE,
    OPERATION_DELETE_PROFILE,
    OPERATION_PREPARE_TUNNEL_ARTIFACT,
    OPERATION_GET_RUNTIME_CONFIG,
    OPERATION_UPSERT_RUNTIME_POLICY,
    OPERATION_UPSERT_RULE_OVERLAY,
    OPERATION_DELETE_RULE_OVERLAY,
    OPERATION_CLEAR_DECISION_CACHE,
    OPERATION_RESTORE_DECISION_CACHE,
    OPERATION_CLEAR_RUNTIME_DIAGNOSTICS,
    OPERATION_REPORT_METRIC_SAMPLES,
    OPERATION_REPORT_RUNTIME_OBSERVATIONS,
    OPERATION_REDACT_TEXT,
    OPERATION_QUERY_MUTATION,
    OPERATION_LIST_MUTATIONS,
    OPERATION_RECONCILE_EXPIRED_DECISION_CACHES,
    OPERATION_PLAN_RUNTIME_PATHS,
    OPERATION_GET_PROFILE_CONTENT,
    OPERATION_PUT_PROFILE_CONTENT,
    OPERATION_PREVIEW_PROFILE_ARTIFACT,
    OPERATION_LIST_RUNTIME_OBSERVATIONS,
    OPERATION_LIST_RUNTIME_METRIC_SAMPLES,
    OPERATION_LIST_RUNTIME_CHANGES,
    OPERATION_GET_PROFILE_DETAIL,
    OPERATION_LIST_BUILT_IN_POLICIES,
    OPERATION_ADOPT_LEGACY_ROUTING_POLICY_AUTHORITY,
    OPERATION_BUILD_ROUTE_PLAN_SNAPSHOT,
    OPERATION_GET_PROFILE_LIFECYCLE,
    OPERATION_GET_PROFILE_REVISION,
    OPERATION_PREVIEW_PROFILE_UPDATE,
    OPERATION_APPLY_PROFILE_UPDATE,
    OPERATION_UPDATE_PROFILE_SUBSCRIPTION,
    OPERATION_GET_APP_VPN_SCOPE,
    OPERATION_UPDATE_APP_VPN_SCOPE,
    OPERATION_REPORT_RUNTIME_TARGET_EVIDENCE,
    OPERATION_READ_RUNTIME_TARGET_EVIDENCE,
    OPERATION_CLEAR_RUNTIME_TARGET_EVIDENCE,
    OPERATION_REPORT_RUNTIME_DNS_EVIDENCE,
    OPERATION_READ_RUNTIME_DNS_EVIDENCE,
    OPERATION_READ_RUNTIME_TEMPORARY_TARGET_ROUTE,
    OPERATION_PREVIEW_RUNTIME_TEMPORARY_TARGET_ROUTE,
    OPERATION_APPLY_RUNTIME_TEMPORARY_TARGET_ROUTE,
    OPERATION_REVOKE_RUNTIME_TEMPORARY_TARGET_ROUTE,
    OPERATION_READ_RUNTIME_PERSISTENT_REPAIRS,
    OPERATION_PREVIEW_RUNTIME_PERSISTENT_REPAIR,
    OPERATION_APPLY_RUNTIME_PERSISTENT_REPAIR,
    OPERATION_REVOKE_RUNTIME_PERSISTENT_REPAIR,
    OPERATION_SET_RUNTIME_PERSISTENT_REPAIR_ENABLED,
    OPERATION_READ_PROFILE_REPAIR_INPUTS,
    OPERATION_DELETE_PROFILE_REPAIR_INPUT,
    OPERATION_READ_ENHANCEMENT_GRANT_CHOICES,
    OPERATION_PREVIEW_ENHANCEMENT_GRANT,
    OPERATION_CONFIRM_ENHANCEMENT_GRANT,
    OPERATION_REVOKE_ENHANCEMENT_GRANT,
    OPERATION_READ_ENHANCEMENT_GRANTS,
    OPERATION_READ_RUNTIME_ENHANCEMENT_TARGET_CACHE,
    OPERATION_CLEAR_RUNTIME_ENHANCEMENT_TARGET_CACHE,
    OPERATION_RESTORE_RUNTIME_ENHANCEMENT_TARGET_CACHE,
    OPERATION_SET_RUNTIME_TARGET_TRANSFER_PAUSED,
    OPERATION_SET_SELECTOR_GROUP_SELECTION,
    OPERATION_READ_LIVE_SELECTOR_GROUPS,
    OPERATION_RECOVER_RUNTIME_DNS,
    OPERATION_VERIFY_RUNTIME_TARGET,
    OPERATION_TARGET_OPERATION_INTENT,
    OPERATION_REPORT_UI_HEARTBEAT,
    OPERATION_REPORT_UI_SESSION_END,
    OPERATION_PROBE_PATHS,
    OPERATION_LOAD_UI_PREFERENCES,
    OPERATION_UPDATE_UI_PREFERENCES,
    OPERATION_APPLY_TUNNEL_PREFERENCES,
    OPERATION_GET_NOTIFICATION_PERMISSION_STATUS,
    OPERATION_ENSURE_NOTIFICATION_PERMISSION,
    OPERATION_OPEN_APP_SETTINGS,
    OPERATION_OPEN_BATTERY_OPTIMIZATION_SETTINGS,
    OPERATION_EXPORT_DIAGNOSTICS,
    OPERATION_PICK_PROFILE_FILE,
    OPERATION_START_TUNNEL,
    OPERATION_STOP_TUNNEL,
    OPERATION_GET_TUNNEL_STATUS,
    OPERATION_RECOVER_TUNNEL_SESSION,
    OPERATION_QUERY_HOST_COMMAND,
    OPERATION_LIST_HOST_COMMANDS,
    OPERATION_GET_HOST_DIAGNOSTICS,
    OPERATION_GET_HOST_SNAPSHOT,
    OPERATION_LIST_INSTALLED_APPS,
    OPERATION_READ_RULE_DRAFT,
    OPERATION_WRITE_RULE_DRAFT,
    OPERATION_DELETE_RULE_DRAFT,
    OPERATION_FETCH_PROFILE_SUBSCRIPTION,
    OPERATION_PROFILE_SUBSCRIPTION_CHECK_SETTINGS,
  ];

  static final $core.Map<$core.int, Operation> _byValue =
      $pb.ProtobufEnum.initByValue(values);
  static Operation? valueOf($core.int value) => _byValue[value];

  const Operation._(super.v, super.n);
}

class ErrorCode extends $pb.ProtobufEnum {
  static const ErrorCode ERROR_CODE_UNSPECIFIED =
      ErrorCode._(0, _omitEnumNames ? '' : 'ERROR_CODE_UNSPECIFIED');
  static const ErrorCode ERROR_CODE_INVALID_ARGUMENT =
      ErrorCode._(1, _omitEnumNames ? '' : 'ERROR_CODE_INVALID_ARGUMENT');
  static const ErrorCode ERROR_CODE_NOT_FOUND =
      ErrorCode._(2, _omitEnumNames ? '' : 'ERROR_CODE_NOT_FOUND');
  static const ErrorCode ERROR_CODE_CONFLICT =
      ErrorCode._(3, _omitEnumNames ? '' : 'ERROR_CODE_CONFLICT');
  static const ErrorCode ERROR_CODE_FAILED_PRECONDITION =
      ErrorCode._(4, _omitEnumNames ? '' : 'ERROR_CODE_FAILED_PRECONDITION');
  static const ErrorCode ERROR_CODE_PERMISSION_DENIED =
      ErrorCode._(5, _omitEnumNames ? '' : 'ERROR_CODE_PERMISSION_DENIED');
  static const ErrorCode ERROR_CODE_UNAVAILABLE =
      ErrorCode._(6, _omitEnumNames ? '' : 'ERROR_CODE_UNAVAILABLE');
  static const ErrorCode ERROR_CODE_DEADLINE_EXCEEDED =
      ErrorCode._(7, _omitEnumNames ? '' : 'ERROR_CODE_DEADLINE_EXCEEDED');
  static const ErrorCode ERROR_CODE_CANCELLED =
      ErrorCode._(8, _omitEnumNames ? '' : 'ERROR_CODE_CANCELLED');
  static const ErrorCode ERROR_CODE_UNSUPPORTED_OPERATION =
      ErrorCode._(9, _omitEnumNames ? '' : 'ERROR_CODE_UNSUPPORTED_OPERATION');
  static const ErrorCode ERROR_CODE_PERSISTENCE_FAILED =
      ErrorCode._(10, _omitEnumNames ? '' : 'ERROR_CODE_PERSISTENCE_FAILED');
  static const ErrorCode ERROR_CODE_INTERNAL =
      ErrorCode._(11, _omitEnumNames ? '' : 'ERROR_CODE_INTERNAL');
  static const ErrorCode ERROR_CODE_PROTOCOL_MISMATCH =
      ErrorCode._(12, _omitEnumNames ? '' : 'ERROR_CODE_PROTOCOL_MISMATCH');

  static const $core.List<ErrorCode> values = <ErrorCode>[
    ERROR_CODE_UNSPECIFIED,
    ERROR_CODE_INVALID_ARGUMENT,
    ERROR_CODE_NOT_FOUND,
    ERROR_CODE_CONFLICT,
    ERROR_CODE_FAILED_PRECONDITION,
    ERROR_CODE_PERMISSION_DENIED,
    ERROR_CODE_UNAVAILABLE,
    ERROR_CODE_DEADLINE_EXCEEDED,
    ERROR_CODE_CANCELLED,
    ERROR_CODE_UNSUPPORTED_OPERATION,
    ERROR_CODE_PERSISTENCE_FAILED,
    ERROR_CODE_INTERNAL,
    ERROR_CODE_PROTOCOL_MISMATCH,
  ];

  static final $core.Map<$core.int, ErrorCode> _byValue =
      $pb.ProtobufEnum.initByValue(values);
  static ErrorCode? valueOf($core.int value) => _byValue[value];

  const ErrorCode._(super.v, super.n);
}

class ErrorOrigin extends $pb.ProtobufEnum {
  static const ErrorOrigin ERROR_ORIGIN_UNSPECIFIED =
      ErrorOrigin._(0, _omitEnumNames ? '' : 'ERROR_ORIGIN_UNSPECIFIED');
  static const ErrorOrigin ERROR_ORIGIN_TRANSPORT =
      ErrorOrigin._(1, _omitEnumNames ? '' : 'ERROR_ORIGIN_TRANSPORT');
  static const ErrorOrigin ERROR_ORIGIN_CORE =
      ErrorOrigin._(2, _omitEnumNames ? '' : 'ERROR_ORIGIN_CORE');
  static const ErrorOrigin ERROR_ORIGIN_PLATFORM_HOST =
      ErrorOrigin._(3, _omitEnumNames ? '' : 'ERROR_ORIGIN_PLATFORM_HOST');

  static const $core.List<ErrorOrigin> values = <ErrorOrigin>[
    ERROR_ORIGIN_UNSPECIFIED,
    ERROR_ORIGIN_TRANSPORT,
    ERROR_ORIGIN_CORE,
    ERROR_ORIGIN_PLATFORM_HOST,
  ];

  static final $core.Map<$core.int, ErrorOrigin> _byValue =
      $pb.ProtobufEnum.initByValue(values);
  static ErrorOrigin? valueOf($core.int value) => _byValue[value];

  const ErrorOrigin._(super.v, super.n);
}

class CancelDisposition extends $pb.ProtobufEnum {
  static const CancelDisposition CANCEL_DISPOSITION_UNSPECIFIED =
      CancelDisposition._(
          0, _omitEnumNames ? '' : 'CANCEL_DISPOSITION_UNSPECIFIED');
  static const CancelDisposition CANCEL_DISPOSITION_ACCEPTED =
      CancelDisposition._(
          1, _omitEnumNames ? '' : 'CANCEL_DISPOSITION_ACCEPTED');
  static const CancelDisposition CANCEL_DISPOSITION_ALREADY_COMPLETED =
      CancelDisposition._(
          2, _omitEnumNames ? '' : 'CANCEL_DISPOSITION_ALREADY_COMPLETED');
  static const CancelDisposition CANCEL_DISPOSITION_NOT_FOUND =
      CancelDisposition._(
          3, _omitEnumNames ? '' : 'CANCEL_DISPOSITION_NOT_FOUND');
  static const CancelDisposition CANCEL_DISPOSITION_NOT_CANCELLABLE =
      CancelDisposition._(
          4, _omitEnumNames ? '' : 'CANCEL_DISPOSITION_NOT_CANCELLABLE');

  static const $core.List<CancelDisposition> values = <CancelDisposition>[
    CANCEL_DISPOSITION_UNSPECIFIED,
    CANCEL_DISPOSITION_ACCEPTED,
    CANCEL_DISPOSITION_ALREADY_COMPLETED,
    CANCEL_DISPOSITION_NOT_FOUND,
    CANCEL_DISPOSITION_NOT_CANCELLABLE,
  ];

  static final $core.Map<$core.int, CancelDisposition> _byValue =
      $pb.ProtobufEnum.initByValue(values);
  static CancelDisposition? valueOf($core.int value) => _byValue[value];

  const CancelDisposition._(super.v, super.n);
}

/// MutationState is the durable lifecycle of one logical user intent. A
/// transport timeout never changes a committed mutation back into a new one.
class MutationState extends $pb.ProtobufEnum {
  static const MutationState MUTATION_STATE_UNSPECIFIED =
      MutationState._(0, _omitEnumNames ? '' : 'MUTATION_STATE_UNSPECIFIED');
  static const MutationState MUTATION_STATE_RESERVED =
      MutationState._(1, _omitEnumNames ? '' : 'MUTATION_STATE_RESERVED');
  static const MutationState MUTATION_STATE_RUNNING =
      MutationState._(2, _omitEnumNames ? '' : 'MUTATION_STATE_RUNNING');
  static const MutationState MUTATION_STATE_COMMITTED =
      MutationState._(3, _omitEnumNames ? '' : 'MUTATION_STATE_COMMITTED');
  static const MutationState MUTATION_STATE_REJECTED_TERMINAL = MutationState._(
      4, _omitEnumNames ? '' : 'MUTATION_STATE_REJECTED_TERMINAL');
  static const MutationState MUTATION_STATE_UNKNOWN =
      MutationState._(5, _omitEnumNames ? '' : 'MUTATION_STATE_UNKNOWN');
  static const MutationState MUTATION_STATE_OUTCOME_EVICTED = MutationState._(
      6, _omitEnumNames ? '' : 'MUTATION_STATE_OUTCOME_EVICTED');
  static const MutationState MUTATION_STATE_EXPIRED =
      MutationState._(7, _omitEnumNames ? '' : 'MUTATION_STATE_EXPIRED');
  static const MutationState MUTATION_STATE_NOT_FOUND =
      MutationState._(8, _omitEnumNames ? '' : 'MUTATION_STATE_NOT_FOUND');

  static const $core.List<MutationState> values = <MutationState>[
    MUTATION_STATE_UNSPECIFIED,
    MUTATION_STATE_RESERVED,
    MUTATION_STATE_RUNNING,
    MUTATION_STATE_COMMITTED,
    MUTATION_STATE_REJECTED_TERMINAL,
    MUTATION_STATE_UNKNOWN,
    MUTATION_STATE_OUTCOME_EVICTED,
    MUTATION_STATE_EXPIRED,
    MUTATION_STATE_NOT_FOUND,
  ];

  static final $core.Map<$core.int, MutationState> _byValue =
      $pb.ProtobufEnum.initByValue(values);
  static MutationState? valueOf($core.int value) => _byValue[value];

  const MutationState._(super.v, super.n);
}

const _omitEnumNames = $core.bool.fromEnvironment('protobuf.omit_enum_names');
