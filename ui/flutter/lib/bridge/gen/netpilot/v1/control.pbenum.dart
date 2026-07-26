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

  static const $core.List<RoutePlanReasonCode> values = <RoutePlanReasonCode>[
    ROUTE_PLAN_REASON_CODE_UNSPECIFIED,
    ROUTE_PLAN_REASON_CODE_FIXED_PATH,
    ROUTE_PLAN_REASON_CODE_ONLY_ELIGIBLE_PATH,
    ROUTE_PLAN_REASON_CODE_HIGHEST_WEIGHTED_SCORE,
    ROUTE_PLAN_REASON_CODE_PREFERENCE_TIE_BREAK,
    ROUTE_PLAN_REASON_CODE_PREVIOUS_PLAN_HYSTERESIS,
  ];

  static final $core.Map<$core.int, RoutePlanReasonCode> _byValue =
      $pb.ProtobufEnum.initByValue(values);
  static RoutePlanReasonCode? valueOf($core.int value) => _byValue[value];

  const RoutePlanReasonCode._(super.v, super.n);
}

const _omitEnumNames = $core.bool.fromEnvironment('protobuf.omit_enum_names');
