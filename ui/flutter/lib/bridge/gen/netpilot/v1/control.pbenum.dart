//
//  Generated code. Do not modify.
//  source: netpilot/v1/control.proto
//
// @dart = 3.3

// ignore_for_file: annotate_overrides, camel_case_types, comment_references
// ignore_for_file: constant_identifier_names, library_prefixes
// ignore_for_file: non_constant_identifier_names, prefer_final_fields
// ignore_for_file: unnecessary_import, unnecessary_this, unused_import

import 'dart:core' as $core;

import 'package:protobuf/protobuf.dart' as $pb;

class CoreLifecycleState extends $pb.ProtobufEnum {
  static const CoreLifecycleState CORE_LIFECYCLE_STATE_UNSPECIFIED =
      CoreLifecycleState._(
          0, _omitEnumNames ? '' : 'CORE_LIFECYCLE_STATE_UNSPECIFIED');
  static const CoreLifecycleState CORE_LIFECYCLE_STATE_INITIALIZED =
      CoreLifecycleState._(
          1, _omitEnumNames ? '' : 'CORE_LIFECYCLE_STATE_INITIALIZED');
  static const CoreLifecycleState CORE_LIFECYCLE_STATE_FLUSHED =
      CoreLifecycleState._(
          2, _omitEnumNames ? '' : 'CORE_LIFECYCLE_STATE_FLUSHED');
  static const CoreLifecycleState CORE_LIFECYCLE_STATE_CLOSED =
      CoreLifecycleState._(
          3, _omitEnumNames ? '' : 'CORE_LIFECYCLE_STATE_CLOSED');

  static const $core.List<CoreLifecycleState> values = <CoreLifecycleState>[
    CORE_LIFECYCLE_STATE_UNSPECIFIED,
    CORE_LIFECYCLE_STATE_INITIALIZED,
    CORE_LIFECYCLE_STATE_FLUSHED,
    CORE_LIFECYCLE_STATE_CLOSED,
  ];

  static final $core.Map<$core.int, CoreLifecycleState> _byValue =
      $pb.ProtobufEnum.initByValue(values);
  static CoreLifecycleState? valueOf($core.int value) => _byValue[value];

  const CoreLifecycleState._(super.v, super.n);
}

class RuntimeNetworkTransport extends $pb.ProtobufEnum {
  static const RuntimeNetworkTransport RUNTIME_NETWORK_TRANSPORT_UNSPECIFIED =
      RuntimeNetworkTransport._(
          0, _omitEnumNames ? '' : 'RUNTIME_NETWORK_TRANSPORT_UNSPECIFIED');
  static const RuntimeNetworkTransport RUNTIME_NETWORK_TRANSPORT_WIFI =
      RuntimeNetworkTransport._(
          1, _omitEnumNames ? '' : 'RUNTIME_NETWORK_TRANSPORT_WIFI');
  static const RuntimeNetworkTransport RUNTIME_NETWORK_TRANSPORT_ETHERNET =
      RuntimeNetworkTransport._(
          2, _omitEnumNames ? '' : 'RUNTIME_NETWORK_TRANSPORT_ETHERNET');
  static const RuntimeNetworkTransport RUNTIME_NETWORK_TRANSPORT_CELLULAR =
      RuntimeNetworkTransport._(
          3, _omitEnumNames ? '' : 'RUNTIME_NETWORK_TRANSPORT_CELLULAR');
  static const RuntimeNetworkTransport RUNTIME_NETWORK_TRANSPORT_OTHER =
      RuntimeNetworkTransport._(
          4, _omitEnumNames ? '' : 'RUNTIME_NETWORK_TRANSPORT_OTHER');

  static const $core.List<RuntimeNetworkTransport> values =
      <RuntimeNetworkTransport>[
    RUNTIME_NETWORK_TRANSPORT_UNSPECIFIED,
    RUNTIME_NETWORK_TRANSPORT_WIFI,
    RUNTIME_NETWORK_TRANSPORT_ETHERNET,
    RUNTIME_NETWORK_TRANSPORT_CELLULAR,
    RUNTIME_NETWORK_TRANSPORT_OTHER,
  ];

  static final $core.Map<$core.int, RuntimeNetworkTransport> _byValue =
      $pb.ProtobufEnum.initByValue(values);
  static RuntimeNetworkTransport? valueOf($core.int value) => _byValue[value];

  const RuntimeNetworkTransport._(super.v, super.n);
}

class RuntimePathPlanSource extends $pb.ProtobufEnum {
  static const RuntimePathPlanSource RUNTIME_PATH_PLAN_SOURCE_UNSPECIFIED =
      RuntimePathPlanSource._(
          0, _omitEnumNames ? '' : 'RUNTIME_PATH_PLAN_SOURCE_UNSPECIFIED');
  static const RuntimePathPlanSource RUNTIME_PATH_PLAN_SOURCE_AVAILABLE_PATHS =
      RuntimePathPlanSource._(
          1, _omitEnumNames ? '' : 'RUNTIME_PATH_PLAN_SOURCE_AVAILABLE_PATHS');
  static const RuntimePathPlanSource
      RUNTIME_PATH_PLAN_SOURCE_RULE_OVERLAY_FIXED = RuntimePathPlanSource._(2,
          _omitEnumNames ? '' : 'RUNTIME_PATH_PLAN_SOURCE_RULE_OVERLAY_FIXED');
  static const RuntimePathPlanSource RUNTIME_PATH_PLAN_SOURCE_RULE_OVERLAY =
      RuntimePathPlanSource._(
          3, _omitEnumNames ? '' : 'RUNTIME_PATH_PLAN_SOURCE_RULE_OVERLAY');
  static const RuntimePathPlanSource RUNTIME_PATH_PLAN_SOURCE_RUNTIME_POLICY =
      RuntimePathPlanSource._(
          4, _omitEnumNames ? '' : 'RUNTIME_PATH_PLAN_SOURCE_RUNTIME_POLICY');

  static const $core.List<RuntimePathPlanSource> values =
      <RuntimePathPlanSource>[
    RUNTIME_PATH_PLAN_SOURCE_UNSPECIFIED,
    RUNTIME_PATH_PLAN_SOURCE_AVAILABLE_PATHS,
    RUNTIME_PATH_PLAN_SOURCE_RULE_OVERLAY_FIXED,
    RUNTIME_PATH_PLAN_SOURCE_RULE_OVERLAY,
    RUNTIME_PATH_PLAN_SOURCE_RUNTIME_POLICY,
  ];

  static final $core.Map<$core.int, RuntimePathPlanSource> _byValue =
      $pb.ProtobufEnum.initByValue(values);
  static RuntimePathPlanSource? valueOf($core.int value) => _byValue[value];

  const RuntimePathPlanSource._(super.v, super.n);
}

class RoutePlanReasonCode extends $pb.ProtobufEnum {
  static const RoutePlanReasonCode ROUTE_PLAN_REASON_CODE_UNSPECIFIED =
      RoutePlanReasonCode._(
          0, _omitEnumNames ? '' : 'ROUTE_PLAN_REASON_CODE_UNSPECIFIED');
  static const RoutePlanReasonCode ROUTE_PLAN_REASON_CODE_FIXED_PATH =
      RoutePlanReasonCode._(
          1, _omitEnumNames ? '' : 'ROUTE_PLAN_REASON_CODE_FIXED_PATH');
  static const RoutePlanReasonCode ROUTE_PLAN_REASON_CODE_ONLY_ELIGIBLE_PATH =
      RoutePlanReasonCode._(
          2, _omitEnumNames ? '' : 'ROUTE_PLAN_REASON_CODE_ONLY_ELIGIBLE_PATH');
  static const RoutePlanReasonCode
      ROUTE_PLAN_REASON_CODE_HIGHEST_WEIGHTED_SCORE = RoutePlanReasonCode._(
          3,
          _omitEnumNames
              ? ''
              : 'ROUTE_PLAN_REASON_CODE_HIGHEST_WEIGHTED_SCORE');
  static const RoutePlanReasonCode ROUTE_PLAN_REASON_CODE_PREFERENCE_TIE_BREAK =
      RoutePlanReasonCode._(4,
          _omitEnumNames ? '' : 'ROUTE_PLAN_REASON_CODE_PREFERENCE_TIE_BREAK');
  static const RoutePlanReasonCode
      ROUTE_PLAN_REASON_CODE_PREVIOUS_PLAN_HYSTERESIS = RoutePlanReasonCode._(
          5,
          _omitEnumNames
              ? ''
              : 'ROUTE_PLAN_REASON_CODE_PREVIOUS_PLAN_HYSTERESIS');
  static const RoutePlanReasonCode
      ROUTE_PLAN_REASON_CODE_TARGET_TRANSFER_PREFERRED = RoutePlanReasonCode._(
          6,
          _omitEnumNames
              ? ''
              : 'ROUTE_PLAN_REASON_CODE_TARGET_TRANSFER_PREFERRED');

  static const $core.List<RoutePlanReasonCode> values = <RoutePlanReasonCode>[
    ROUTE_PLAN_REASON_CODE_UNSPECIFIED,
    ROUTE_PLAN_REASON_CODE_FIXED_PATH,
    ROUTE_PLAN_REASON_CODE_ONLY_ELIGIBLE_PATH,
    ROUTE_PLAN_REASON_CODE_HIGHEST_WEIGHTED_SCORE,
    ROUTE_PLAN_REASON_CODE_PREFERENCE_TIE_BREAK,
    ROUTE_PLAN_REASON_CODE_PREVIOUS_PLAN_HYSTERESIS,
    ROUTE_PLAN_REASON_CODE_TARGET_TRANSFER_PREFERRED,
  ];

  static final $core.Map<$core.int, RoutePlanReasonCode> _byValue =
      $pb.ProtobufEnum.initByValue(values);
  static RoutePlanReasonCode? valueOf($core.int value) => _byValue[value];

  const RoutePlanReasonCode._(super.v, super.n);
}

class RuntimeTemporaryTargetRouteState extends $pb.ProtobufEnum {
  static const RuntimeTemporaryTargetRouteState
      RUNTIME_TEMPORARY_TARGET_ROUTE_STATE_UNSPECIFIED =
      RuntimeTemporaryTargetRouteState._(
          0,
          _omitEnumNames
              ? ''
              : 'RUNTIME_TEMPORARY_TARGET_ROUTE_STATE_UNSPECIFIED');
  static const RuntimeTemporaryTargetRouteState
      RUNTIME_TEMPORARY_TARGET_ROUTE_STATE_ACTIVE =
      RuntimeTemporaryTargetRouteState._(1,
          _omitEnumNames ? '' : 'RUNTIME_TEMPORARY_TARGET_ROUTE_STATE_ACTIVE');
  static const RuntimeTemporaryTargetRouteState
      RUNTIME_TEMPORARY_TARGET_ROUTE_STATE_REVOKED =
      RuntimeTemporaryTargetRouteState._(2,
          _omitEnumNames ? '' : 'RUNTIME_TEMPORARY_TARGET_ROUTE_STATE_REVOKED');
  static const RuntimeTemporaryTargetRouteState
      RUNTIME_TEMPORARY_TARGET_ROUTE_STATE_EXPIRED =
      RuntimeTemporaryTargetRouteState._(3,
          _omitEnumNames ? '' : 'RUNTIME_TEMPORARY_TARGET_ROUTE_STATE_EXPIRED');
  static const RuntimeTemporaryTargetRouteState
      RUNTIME_TEMPORARY_TARGET_ROUTE_STATE_INVALIDATED =
      RuntimeTemporaryTargetRouteState._(
          4,
          _omitEnumNames
              ? ''
              : 'RUNTIME_TEMPORARY_TARGET_ROUTE_STATE_INVALIDATED');

  static const $core.List<RuntimeTemporaryTargetRouteState> values =
      <RuntimeTemporaryTargetRouteState>[
    RUNTIME_TEMPORARY_TARGET_ROUTE_STATE_UNSPECIFIED,
    RUNTIME_TEMPORARY_TARGET_ROUTE_STATE_ACTIVE,
    RUNTIME_TEMPORARY_TARGET_ROUTE_STATE_REVOKED,
    RUNTIME_TEMPORARY_TARGET_ROUTE_STATE_EXPIRED,
    RUNTIME_TEMPORARY_TARGET_ROUTE_STATE_INVALIDATED,
  ];

  static final $core.Map<$core.int, RuntimeTemporaryTargetRouteState> _byValue =
      $pb.ProtobufEnum.initByValue(values);
  static RuntimeTemporaryTargetRouteState? valueOf($core.int value) =>
      _byValue[value];

  const RuntimeTemporaryTargetRouteState._(super.v, super.n);
}

class RuntimeTemporaryTargetExecutionState extends $pb.ProtobufEnum {
  static const RuntimeTemporaryTargetExecutionState
      RUNTIME_TEMPORARY_TARGET_EXECUTION_STATE_UNSPECIFIED =
      RuntimeTemporaryTargetExecutionState._(
          0,
          _omitEnumNames
              ? ''
              : 'RUNTIME_TEMPORARY_TARGET_EXECUTION_STATE_UNSPECIFIED');
  static const RuntimeTemporaryTargetExecutionState
      RUNTIME_TEMPORARY_TARGET_EXECUTION_STATE_UNAVAILABLE =
      RuntimeTemporaryTargetExecutionState._(
          1,
          _omitEnumNames
              ? ''
              : 'RUNTIME_TEMPORARY_TARGET_EXECUTION_STATE_UNAVAILABLE');
  static const RuntimeTemporaryTargetExecutionState
      RUNTIME_TEMPORARY_TARGET_EXECUTION_STATE_PENDING_INSTALL =
      RuntimeTemporaryTargetExecutionState._(
          2,
          _omitEnumNames
              ? ''
              : 'RUNTIME_TEMPORARY_TARGET_EXECUTION_STATE_PENDING_INSTALL');
  static const RuntimeTemporaryTargetExecutionState
      RUNTIME_TEMPORARY_TARGET_EXECUTION_STATE_CONFIRMED_ACTIVE =
      RuntimeTemporaryTargetExecutionState._(
          3,
          _omitEnumNames
              ? ''
              : 'RUNTIME_TEMPORARY_TARGET_EXECUTION_STATE_CONFIRMED_ACTIVE');
  static const RuntimeTemporaryTargetExecutionState
      RUNTIME_TEMPORARY_TARGET_EXECUTION_STATE_CONFIRMED_INACTIVE =
      RuntimeTemporaryTargetExecutionState._(
          4,
          _omitEnumNames
              ? ''
              : 'RUNTIME_TEMPORARY_TARGET_EXECUTION_STATE_CONFIRMED_INACTIVE');

  static const $core.List<RuntimeTemporaryTargetExecutionState> values =
      <RuntimeTemporaryTargetExecutionState>[
    RUNTIME_TEMPORARY_TARGET_EXECUTION_STATE_UNSPECIFIED,
    RUNTIME_TEMPORARY_TARGET_EXECUTION_STATE_UNAVAILABLE,
    RUNTIME_TEMPORARY_TARGET_EXECUTION_STATE_PENDING_INSTALL,
    RUNTIME_TEMPORARY_TARGET_EXECUTION_STATE_CONFIRMED_ACTIVE,
    RUNTIME_TEMPORARY_TARGET_EXECUTION_STATE_CONFIRMED_INACTIVE,
  ];

  static final $core.Map<$core.int, RuntimeTemporaryTargetExecutionState>
      _byValue = $pb.ProtobufEnum.initByValue(values);
  static RuntimeTemporaryTargetExecutionState? valueOf($core.int value) =>
      _byValue[value];

  const RuntimeTemporaryTargetExecutionState._(super.v, super.n);
}

class RuntimePersistentRepairState extends $pb.ProtobufEnum {
  static const RuntimePersistentRepairState
      RUNTIME_PERSISTENT_REPAIR_STATE_UNSPECIFIED =
      RuntimePersistentRepairState._(0,
          _omitEnumNames ? '' : 'RUNTIME_PERSISTENT_REPAIR_STATE_UNSPECIFIED');
  static const RuntimePersistentRepairState
      RUNTIME_PERSISTENT_REPAIR_STATE_ENABLED = RuntimePersistentRepairState._(
          1, _omitEnumNames ? '' : 'RUNTIME_PERSISTENT_REPAIR_STATE_ENABLED');
  static const RuntimePersistentRepairState
      RUNTIME_PERSISTENT_REPAIR_STATE_DISABLED = RuntimePersistentRepairState._(
          2, _omitEnumNames ? '' : 'RUNTIME_PERSISTENT_REPAIR_STATE_DISABLED');
  static const RuntimePersistentRepairState
      RUNTIME_PERSISTENT_REPAIR_STATE_NEEDS_REVIEW =
      RuntimePersistentRepairState._(3,
          _omitEnumNames ? '' : 'RUNTIME_PERSISTENT_REPAIR_STATE_NEEDS_REVIEW');
  static const RuntimePersistentRepairState
      RUNTIME_PERSISTENT_REPAIR_STATE_REVOKED = RuntimePersistentRepairState._(
          4, _omitEnumNames ? '' : 'RUNTIME_PERSISTENT_REPAIR_STATE_REVOKED');

  static const $core.List<RuntimePersistentRepairState> values =
      <RuntimePersistentRepairState>[
    RUNTIME_PERSISTENT_REPAIR_STATE_UNSPECIFIED,
    RUNTIME_PERSISTENT_REPAIR_STATE_ENABLED,
    RUNTIME_PERSISTENT_REPAIR_STATE_DISABLED,
    RUNTIME_PERSISTENT_REPAIR_STATE_NEEDS_REVIEW,
    RUNTIME_PERSISTENT_REPAIR_STATE_REVOKED,
  ];

  static final $core.Map<$core.int, RuntimePersistentRepairState> _byValue =
      $pb.ProtobufEnum.initByValue(values);
  static RuntimePersistentRepairState? valueOf($core.int value) =>
      _byValue[value];

  const RuntimePersistentRepairState._(super.v, super.n);
}

/// Current enhancement consent is independent from temporary routes, repairs
/// and the legacy smart-routing flag. These responses carry desired metadata,
/// never a native execution lease, first-match receipt or execution attestation.
class EnhancementGrantChoiceKind extends $pb.ProtobufEnum {
  static const EnhancementGrantChoiceKind
      ENHANCEMENT_GRANT_CHOICE_KIND_UNSPECIFIED = EnhancementGrantChoiceKind._(
          0, _omitEnumNames ? '' : 'ENHANCEMENT_GRANT_CHOICE_KIND_UNSPECIFIED');
  static const EnhancementGrantChoiceKind ENHANCEMENT_GRANT_CHOICE_KIND_GROUP =
      EnhancementGrantChoiceKind._(
          1, _omitEnumNames ? '' : 'ENHANCEMENT_GRANT_CHOICE_KIND_GROUP');
  static const EnhancementGrantChoiceKind ENHANCEMENT_GRANT_CHOICE_KIND_RULE =
      EnhancementGrantChoiceKind._(
          2, _omitEnumNames ? '' : 'ENHANCEMENT_GRANT_CHOICE_KIND_RULE');
  static const EnhancementGrantChoiceKind ENHANCEMENT_GRANT_CHOICE_KIND_TARGET =
      EnhancementGrantChoiceKind._(
          3, _omitEnumNames ? '' : 'ENHANCEMENT_GRANT_CHOICE_KIND_TARGET');

  static const $core.List<EnhancementGrantChoiceKind> values =
      <EnhancementGrantChoiceKind>[
    ENHANCEMENT_GRANT_CHOICE_KIND_UNSPECIFIED,
    ENHANCEMENT_GRANT_CHOICE_KIND_GROUP,
    ENHANCEMENT_GRANT_CHOICE_KIND_RULE,
    ENHANCEMENT_GRANT_CHOICE_KIND_TARGET,
  ];

  static final $core.Map<$core.int, EnhancementGrantChoiceKind> _byValue =
      $pb.ProtobufEnum.initByValue(values);
  static EnhancementGrantChoiceKind? valueOf($core.int value) =>
      _byValue[value];

  const EnhancementGrantChoiceKind._(super.v, super.n);
}

const _omitEnumNames = $core.bool.fromEnvironment('protobuf.omit_enum_names');
