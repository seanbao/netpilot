//
//  Generated code. Do not modify.
//  source: netpilot/v1/read_models.proto
//
// @dart = 3.3

// ignore_for_file: annotate_overrides, camel_case_types, comment_references
// ignore_for_file: constant_identifier_names, library_prefixes
// ignore_for_file: non_constant_identifier_names, prefer_final_fields
// ignore_for_file: unnecessary_import, unnecessary_this, unused_import

import 'dart:core' as $core;

import 'package:protobuf/protobuf.dart' as $pb;

class RuntimeStrategy extends $pb.ProtobufEnum {
  static const RuntimeStrategy RUNTIME_STRATEGY_UNSPECIFIED = RuntimeStrategy._(
      0, _omitEnumNames ? '' : 'RUNTIME_STRATEGY_UNSPECIFIED');
  static const RuntimeStrategy RUNTIME_STRATEGY_BALANCED =
      RuntimeStrategy._(1, _omitEnumNames ? '' : 'RUNTIME_STRATEGY_BALANCED');
  static const RuntimeStrategy RUNTIME_STRATEGY_MANUAL_ORDER =
      RuntimeStrategy._(
          2, _omitEnumNames ? '' : 'RUNTIME_STRATEGY_MANUAL_ORDER');
  static const RuntimeStrategy RUNTIME_STRATEGY_LATENCY_FIRST =
      RuntimeStrategy._(
          3, _omitEnumNames ? '' : 'RUNTIME_STRATEGY_LATENCY_FIRST');
  static const RuntimeStrategy RUNTIME_STRATEGY_BANDWIDTH_FIRST =
      RuntimeStrategy._(
          4, _omitEnumNames ? '' : 'RUNTIME_STRATEGY_BANDWIDTH_FIRST');
  static const RuntimeStrategy RUNTIME_STRATEGY_STICKY =
      RuntimeStrategy._(5, _omitEnumNames ? '' : 'RUNTIME_STRATEGY_STICKY');

  static const $core.List<RuntimeStrategy> values = <RuntimeStrategy>[
    RUNTIME_STRATEGY_UNSPECIFIED,
    RUNTIME_STRATEGY_BALANCED,
    RUNTIME_STRATEGY_MANUAL_ORDER,
    RUNTIME_STRATEGY_LATENCY_FIRST,
    RUNTIME_STRATEGY_BANDWIDTH_FIRST,
    RUNTIME_STRATEGY_STICKY,
  ];

  static final $core.Map<$core.int, RuntimeStrategy> _byValue =
      $pb.ProtobufEnum.initByValue(values);
  static RuntimeStrategy? valueOf($core.int value) => _byValue[value];

  const RuntimeStrategy._(super.v, super.n);
}

class RuntimeLogLevel extends $pb.ProtobufEnum {
  static const RuntimeLogLevel RUNTIME_LOG_LEVEL_UNSPECIFIED =
      RuntimeLogLevel._(
          0, _omitEnumNames ? '' : 'RUNTIME_LOG_LEVEL_UNSPECIFIED');
  static const RuntimeLogLevel RUNTIME_LOG_LEVEL_ERROR =
      RuntimeLogLevel._(1, _omitEnumNames ? '' : 'RUNTIME_LOG_LEVEL_ERROR');
  static const RuntimeLogLevel RUNTIME_LOG_LEVEL_INFO =
      RuntimeLogLevel._(2, _omitEnumNames ? '' : 'RUNTIME_LOG_LEVEL_INFO');
  static const RuntimeLogLevel RUNTIME_LOG_LEVEL_DEBUG =
      RuntimeLogLevel._(3, _omitEnumNames ? '' : 'RUNTIME_LOG_LEVEL_DEBUG');

  static const $core.List<RuntimeLogLevel> values = <RuntimeLogLevel>[
    RUNTIME_LOG_LEVEL_UNSPECIFIED,
    RUNTIME_LOG_LEVEL_ERROR,
    RUNTIME_LOG_LEVEL_INFO,
    RUNTIME_LOG_LEVEL_DEBUG,
  ];

  static final $core.Map<$core.int, RuntimeLogLevel> _byValue =
      $pb.ProtobufEnum.initByValue(values);
  static RuntimeLogLevel? valueOf($core.int value) => _byValue[value];

  const RuntimeLogLevel._(super.v, super.n);
}

class PathType extends $pb.ProtobufEnum {
  static const PathType PATH_TYPE_UNSPECIFIED =
      PathType._(0, _omitEnumNames ? '' : 'PATH_TYPE_UNSPECIFIED');
  static const PathType PATH_TYPE_DIRECT =
      PathType._(1, _omitEnumNames ? '' : 'PATH_TYPE_DIRECT');
  static const PathType PATH_TYPE_PROXY_GROUP =
      PathType._(2, _omitEnumNames ? '' : 'PATH_TYPE_PROXY_GROUP');
  static const PathType PATH_TYPE_NODE =
      PathType._(3, _omitEnumNames ? '' : 'PATH_TYPE_NODE');

  static const $core.List<PathType> values = <PathType>[
    PATH_TYPE_UNSPECIFIED,
    PATH_TYPE_DIRECT,
    PATH_TYPE_PROXY_GROUP,
    PATH_TYPE_NODE,
  ];

  static final $core.Map<$core.int, PathType> _byValue =
      $pb.ProtobufEnum.initByValue(values);
  static PathType? valueOf($core.int value) => _byValue[value];

  const PathType._(super.v, super.n);
}

class RoutingPolicyMode extends $pb.ProtobufEnum {
  static const RoutingPolicyMode ROUTING_POLICY_MODE_UNSPECIFIED =
      RoutingPolicyMode._(
          0, _omitEnumNames ? '' : 'ROUTING_POLICY_MODE_UNSPECIFIED');
  static const RoutingPolicyMode ROUTING_POLICY_MODE_BUILT_IN =
      RoutingPolicyMode._(
          1, _omitEnumNames ? '' : 'ROUTING_POLICY_MODE_BUILT_IN');
  static const RoutingPolicyMode ROUTING_POLICY_MODE_CUSTOM =
      RoutingPolicyMode._(
          2, _omitEnumNames ? '' : 'ROUTING_POLICY_MODE_CUSTOM');

  static const $core.List<RoutingPolicyMode> values = <RoutingPolicyMode>[
    ROUTING_POLICY_MODE_UNSPECIFIED,
    ROUTING_POLICY_MODE_BUILT_IN,
    ROUTING_POLICY_MODE_CUSTOM,
  ];

  static final $core.Map<$core.int, RoutingPolicyMode> _byValue =
      $pb.ProtobufEnum.initByValue(values);
  static RoutingPolicyMode? valueOf($core.int value) => _byValue[value];

  const RoutingPolicyMode._(super.v, super.n);
}

class RoutingPolicyMigrationState extends $pb.ProtobufEnum {
  static const RoutingPolicyMigrationState
      ROUTING_POLICY_MIGRATION_STATE_UNSPECIFIED =
      RoutingPolicyMigrationState._(0,
          _omitEnumNames ? '' : 'ROUTING_POLICY_MIGRATION_STATE_UNSPECIFIED');
  static const RoutingPolicyMigrationState
      ROUTING_POLICY_MIGRATION_STATE_NOT_REQUIRED =
      RoutingPolicyMigrationState._(1,
          _omitEnumNames ? '' : 'ROUTING_POLICY_MIGRATION_STATE_NOT_REQUIRED');
  static const RoutingPolicyMigrationState
      ROUTING_POLICY_MIGRATION_STATE_LEGACY_HOST_PREFERENCE_REQUIRED =
      RoutingPolicyMigrationState._(
          2,
          _omitEnumNames
              ? ''
              : 'ROUTING_POLICY_MIGRATION_STATE_LEGACY_HOST_PREFERENCE_REQUIRED');
  static const RoutingPolicyMigrationState
      ROUTING_POLICY_MIGRATION_STATE_ADOPTED = RoutingPolicyMigrationState._(
          3, _omitEnumNames ? '' : 'ROUTING_POLICY_MIGRATION_STATE_ADOPTED');

  static const $core.List<RoutingPolicyMigrationState> values =
      <RoutingPolicyMigrationState>[
    ROUTING_POLICY_MIGRATION_STATE_UNSPECIFIED,
    ROUTING_POLICY_MIGRATION_STATE_NOT_REQUIRED,
    ROUTING_POLICY_MIGRATION_STATE_LEGACY_HOST_PREFERENCE_REQUIRED,
    ROUTING_POLICY_MIGRATION_STATE_ADOPTED,
  ];

  static final $core.Map<$core.int, RoutingPolicyMigrationState> _byValue =
      $pb.ProtobufEnum.initByValue(values);
  static RoutingPolicyMigrationState? valueOf($core.int value) =>
      _byValue[value];

  const RoutingPolicyMigrationState._(super.v, super.n);
}

class RoutingPolicyCompatibility extends $pb.ProtobufEnum {
  static const RoutingPolicyCompatibility
      ROUTING_POLICY_COMPATIBILITY_UNSPECIFIED = RoutingPolicyCompatibility._(
          0, _omitEnumNames ? '' : 'ROUTING_POLICY_COMPATIBILITY_UNSPECIFIED');
  static const RoutingPolicyCompatibility
      ROUTING_POLICY_COMPATIBILITY_APPLICABLE = RoutingPolicyCompatibility._(
          1, _omitEnumNames ? '' : 'ROUTING_POLICY_COMPATIBILITY_APPLICABLE');
  static const RoutingPolicyCompatibility
      ROUTING_POLICY_COMPATIBILITY_NEEDS_PATH_SELECTION =
      RoutingPolicyCompatibility._(
          2,
          _omitEnumNames
              ? ''
              : 'ROUTING_POLICY_COMPATIBILITY_NEEDS_PATH_SELECTION');
  static const RoutingPolicyCompatibility
      ROUTING_POLICY_COMPATIBILITY_PROFILE_CHANGED =
      RoutingPolicyCompatibility._(3,
          _omitEnumNames ? '' : 'ROUTING_POLICY_COMPATIBILITY_PROFILE_CHANGED');
  static const RoutingPolicyCompatibility
      ROUTING_POLICY_COMPATIBILITY_TEMPLATE_UNAVAILABLE =
      RoutingPolicyCompatibility._(
          4,
          _omitEnumNames
              ? ''
              : 'ROUTING_POLICY_COMPATIBILITY_TEMPLATE_UNAVAILABLE');
  static const RoutingPolicyCompatibility
      ROUTING_POLICY_COMPATIBILITY_MIGRATION_REQUIRED =
      RoutingPolicyCompatibility._(
          5,
          _omitEnumNames
              ? ''
              : 'ROUTING_POLICY_COMPATIBILITY_MIGRATION_REQUIRED');

  static const $core.List<RoutingPolicyCompatibility> values =
      <RoutingPolicyCompatibility>[
    ROUTING_POLICY_COMPATIBILITY_UNSPECIFIED,
    ROUTING_POLICY_COMPATIBILITY_APPLICABLE,
    ROUTING_POLICY_COMPATIBILITY_NEEDS_PATH_SELECTION,
    ROUTING_POLICY_COMPATIBILITY_PROFILE_CHANGED,
    ROUTING_POLICY_COMPATIBILITY_TEMPLATE_UNAVAILABLE,
    ROUTING_POLICY_COMPATIBILITY_MIGRATION_REQUIRED,
  ];

  static final $core.Map<$core.int, RoutingPolicyCompatibility> _byValue =
      $pb.ProtobufEnum.initByValue(values);
  static RoutingPolicyCompatibility? valueOf($core.int value) =>
      _byValue[value];

  const RoutingPolicyCompatibility._(super.v, super.n);
}

/// AdaptiveRoutingScope is the Core-owned, user-facing projection of the
/// canonical policy scope. Flutter renders this value but never derives it from
/// the legacy RuntimePolicy strategy or candidate order.
class AdaptiveRoutingScope extends $pb.ProtobufEnum {
  static const AdaptiveRoutingScope ADAPTIVE_ROUTING_SCOPE_UNSPECIFIED =
      AdaptiveRoutingScope._(
          0, _omitEnumNames ? '' : 'ADAPTIVE_ROUTING_SCOPE_UNSPECIFIED');
  static const AdaptiveRoutingScope ADAPTIVE_ROUTING_SCOPE_FALLBACK_ONLY =
      AdaptiveRoutingScope._(
          1, _omitEnumNames ? '' : 'ADAPTIVE_ROUTING_SCOPE_FALLBACK_ONLY');
  static const AdaptiveRoutingScope ADAPTIVE_ROUTING_SCOPE_SELECTED_RULES =
      AdaptiveRoutingScope._(
          2, _omitEnumNames ? '' : 'ADAPTIVE_ROUTING_SCOPE_SELECTED_RULES');
  static const AdaptiveRoutingScope ADAPTIVE_ROUTING_SCOPE_ALL_RULES =
      AdaptiveRoutingScope._(
          3, _omitEnumNames ? '' : 'ADAPTIVE_ROUTING_SCOPE_ALL_RULES');

  static const $core.List<AdaptiveRoutingScope> values = <AdaptiveRoutingScope>[
    ADAPTIVE_ROUTING_SCOPE_UNSPECIFIED,
    ADAPTIVE_ROUTING_SCOPE_FALLBACK_ONLY,
    ADAPTIVE_ROUTING_SCOPE_SELECTED_RULES,
    ADAPTIVE_ROUTING_SCOPE_ALL_RULES,
  ];

  static final $core.Map<$core.int, AdaptiveRoutingScope> _byValue =
      $pb.ProtobufEnum.initByValue(values);
  static AdaptiveRoutingScope? valueOf($core.int value) => _byValue[value];

  const AdaptiveRoutingScope._(super.v, super.n);
}

class AdaptiveRoutingEnforcementMode extends $pb.ProtobufEnum {
  static const AdaptiveRoutingEnforcementMode
      ADAPTIVE_ROUTING_ENFORCEMENT_MODE_UNSPECIFIED =
      AdaptiveRoutingEnforcementMode._(
          0,
          _omitEnumNames
              ? ''
              : 'ADAPTIVE_ROUTING_ENFORCEMENT_MODE_UNSPECIFIED');
  static const AdaptiveRoutingEnforcementMode
      ADAPTIVE_ROUTING_ENFORCEMENT_MODE_OBSERVE =
      AdaptiveRoutingEnforcementMode._(
          1, _omitEnumNames ? '' : 'ADAPTIVE_ROUTING_ENFORCEMENT_MODE_OBSERVE');
  static const AdaptiveRoutingEnforcementMode
      ADAPTIVE_ROUTING_ENFORCEMENT_MODE_ENFORCE =
      AdaptiveRoutingEnforcementMode._(
          2, _omitEnumNames ? '' : 'ADAPTIVE_ROUTING_ENFORCEMENT_MODE_ENFORCE');

  static const $core.List<AdaptiveRoutingEnforcementMode> values =
      <AdaptiveRoutingEnforcementMode>[
    ADAPTIVE_ROUTING_ENFORCEMENT_MODE_UNSPECIFIED,
    ADAPTIVE_ROUTING_ENFORCEMENT_MODE_OBSERVE,
    ADAPTIVE_ROUTING_ENFORCEMENT_MODE_ENFORCE,
  ];

  static final $core.Map<$core.int, AdaptiveRoutingEnforcementMode> _byValue =
      $pb.ProtobufEnum.initByValue(values);
  static AdaptiveRoutingEnforcementMode? valueOf($core.int value) =>
      _byValue[value];

  const AdaptiveRoutingEnforcementMode._(super.v, super.n);
}

class AdaptiveRoutingMigrationState extends $pb.ProtobufEnum {
  static const AdaptiveRoutingMigrationState
      ADAPTIVE_ROUTING_MIGRATION_STATE_UNSPECIFIED =
      AdaptiveRoutingMigrationState._(0,
          _omitEnumNames ? '' : 'ADAPTIVE_ROUTING_MIGRATION_STATE_UNSPECIFIED');
  static const AdaptiveRoutingMigrationState
      ADAPTIVE_ROUTING_MIGRATION_STATE_NOT_REQUIRED =
      AdaptiveRoutingMigrationState._(
          1,
          _omitEnumNames
              ? ''
              : 'ADAPTIVE_ROUTING_MIGRATION_STATE_NOT_REQUIRED');
  static const AdaptiveRoutingMigrationState
      ADAPTIVE_ROUTING_MIGRATION_STATE_PREVIEW_REQUIRED =
      AdaptiveRoutingMigrationState._(
          2,
          _omitEnumNames
              ? ''
              : 'ADAPTIVE_ROUTING_MIGRATION_STATE_PREVIEW_REQUIRED');
  static const AdaptiveRoutingMigrationState
      ADAPTIVE_ROUTING_MIGRATION_STATE_APPLIED =
      AdaptiveRoutingMigrationState._(
          3, _omitEnumNames ? '' : 'ADAPTIVE_ROUTING_MIGRATION_STATE_APPLIED');

  static const $core.List<AdaptiveRoutingMigrationState> values =
      <AdaptiveRoutingMigrationState>[
    ADAPTIVE_ROUTING_MIGRATION_STATE_UNSPECIFIED,
    ADAPTIVE_ROUTING_MIGRATION_STATE_NOT_REQUIRED,
    ADAPTIVE_ROUTING_MIGRATION_STATE_PREVIEW_REQUIRED,
    ADAPTIVE_ROUTING_MIGRATION_STATE_APPLIED,
  ];

  static final $core.Map<$core.int, AdaptiveRoutingMigrationState> _byValue =
      $pb.ProtobufEnum.initByValue(values);
  static AdaptiveRoutingMigrationState? valueOf($core.int value) =>
      _byValue[value];

  const AdaptiveRoutingMigrationState._(super.v, super.n);
}

class AdaptiveRoutePlanReason extends $pb.ProtobufEnum {
  static const AdaptiveRoutePlanReason ADAPTIVE_ROUTE_PLAN_REASON_UNSPECIFIED =
      AdaptiveRoutePlanReason._(
          0, _omitEnumNames ? '' : 'ADAPTIVE_ROUTE_PLAN_REASON_UNSPECIFIED');
  static const AdaptiveRoutePlanReason ADAPTIVE_ROUTE_PLAN_REASON_FIXED_PATH =
      AdaptiveRoutePlanReason._(
          1, _omitEnumNames ? '' : 'ADAPTIVE_ROUTE_PLAN_REASON_FIXED_PATH');
  static const AdaptiveRoutePlanReason
      ADAPTIVE_ROUTE_PLAN_REASON_ONLY_ELIGIBLE_PATH = AdaptiveRoutePlanReason._(
          2,
          _omitEnumNames
              ? ''
              : 'ADAPTIVE_ROUTE_PLAN_REASON_ONLY_ELIGIBLE_PATH');
  static const AdaptiveRoutePlanReason
      ADAPTIVE_ROUTE_PLAN_REASON_HIGHEST_WEIGHTED_SCORE =
      AdaptiveRoutePlanReason._(
          3,
          _omitEnumNames
              ? ''
              : 'ADAPTIVE_ROUTE_PLAN_REASON_HIGHEST_WEIGHTED_SCORE');
  static const AdaptiveRoutePlanReason
      ADAPTIVE_ROUTE_PLAN_REASON_PREFERENCE_TIE_BREAK =
      AdaptiveRoutePlanReason._(
          4,
          _omitEnumNames
              ? ''
              : 'ADAPTIVE_ROUTE_PLAN_REASON_PREFERENCE_TIE_BREAK');
  static const AdaptiveRoutePlanReason
      ADAPTIVE_ROUTE_PLAN_REASON_PREVIOUS_PLAN_HYSTERESIS =
      AdaptiveRoutePlanReason._(
          5,
          _omitEnumNames
              ? ''
              : 'ADAPTIVE_ROUTE_PLAN_REASON_PREVIOUS_PLAN_HYSTERESIS');
  static const AdaptiveRoutePlanReason
      ADAPTIVE_ROUTE_PLAN_REASON_TARGET_TRANSFER_PREFERRED =
      AdaptiveRoutePlanReason._(
          6,
          _omitEnumNames
              ? ''
              : 'ADAPTIVE_ROUTE_PLAN_REASON_TARGET_TRANSFER_PREFERRED');

  static const $core.List<AdaptiveRoutePlanReason> values =
      <AdaptiveRoutePlanReason>[
    ADAPTIVE_ROUTE_PLAN_REASON_UNSPECIFIED,
    ADAPTIVE_ROUTE_PLAN_REASON_FIXED_PATH,
    ADAPTIVE_ROUTE_PLAN_REASON_ONLY_ELIGIBLE_PATH,
    ADAPTIVE_ROUTE_PLAN_REASON_HIGHEST_WEIGHTED_SCORE,
    ADAPTIVE_ROUTE_PLAN_REASON_PREFERENCE_TIE_BREAK,
    ADAPTIVE_ROUTE_PLAN_REASON_PREVIOUS_PLAN_HYSTERESIS,
    ADAPTIVE_ROUTE_PLAN_REASON_TARGET_TRANSFER_PREFERRED,
  ];

  static final $core.Map<$core.int, AdaptiveRoutePlanReason> _byValue =
      $pb.ProtobufEnum.initByValue(values);
  static AdaptiveRoutePlanReason? valueOf($core.int value) => _byValue[value];

  const AdaptiveRoutePlanReason._(super.v, super.n);
}

class AdaptiveRouteConstraintClass extends $pb.ProtobufEnum {
  static const AdaptiveRouteConstraintClass
      ADAPTIVE_ROUTE_CONSTRAINT_CLASS_UNSPECIFIED =
      AdaptiveRouteConstraintClass._(0,
          _omitEnumNames ? '' : 'ADAPTIVE_ROUTE_CONSTRAINT_CLASS_UNSPECIFIED');
  static const AdaptiveRouteConstraintClass
      ADAPTIVE_ROUTE_CONSTRAINT_CLASS_FIXED = AdaptiveRouteConstraintClass._(
          1, _omitEnumNames ? '' : 'ADAPTIVE_ROUTE_CONSTRAINT_CLASS_FIXED');
  static const AdaptiveRouteConstraintClass
      ADAPTIVE_ROUTE_CONSTRAINT_CLASS_ADAPTIVE = AdaptiveRouteConstraintClass._(
          2, _omitEnumNames ? '' : 'ADAPTIVE_ROUTE_CONSTRAINT_CLASS_ADAPTIVE');
  static const AdaptiveRouteConstraintClass
      ADAPTIVE_ROUTE_CONSTRAINT_CLASS_FALLBACK = AdaptiveRouteConstraintClass._(
          3, _omitEnumNames ? '' : 'ADAPTIVE_ROUTE_CONSTRAINT_CLASS_FALLBACK');

  static const $core.List<AdaptiveRouteConstraintClass> values =
      <AdaptiveRouteConstraintClass>[
    ADAPTIVE_ROUTE_CONSTRAINT_CLASS_UNSPECIFIED,
    ADAPTIVE_ROUTE_CONSTRAINT_CLASS_FIXED,
    ADAPTIVE_ROUTE_CONSTRAINT_CLASS_ADAPTIVE,
    ADAPTIVE_ROUTE_CONSTRAINT_CLASS_FALLBACK,
  ];

  static final $core.Map<$core.int, AdaptiveRouteConstraintClass> _byValue =
      $pb.ProtobufEnum.initByValue(values);
  static AdaptiveRouteConstraintClass? valueOf($core.int value) =>
      _byValue[value];

  const AdaptiveRouteConstraintClass._(super.v, super.n);
}

class AdaptiveRouteConstraintSource extends $pb.ProtobufEnum {
  static const AdaptiveRouteConstraintSource
      ADAPTIVE_ROUTE_CONSTRAINT_SOURCE_UNSPECIFIED =
      AdaptiveRouteConstraintSource._(0,
          _omitEnumNames ? '' : 'ADAPTIVE_ROUTE_CONSTRAINT_SOURCE_UNSPECIFIED');
  static const AdaptiveRouteConstraintSource
      ADAPTIVE_ROUTE_CONSTRAINT_SOURCE_FIXED_OVERLAY =
      AdaptiveRouteConstraintSource._(
          1,
          _omitEnumNames
              ? ''
              : 'ADAPTIVE_ROUTE_CONSTRAINT_SOURCE_FIXED_OVERLAY');
  static const AdaptiveRouteConstraintSource
      ADAPTIVE_ROUTE_CONSTRAINT_SOURCE_SELECTED_RULE =
      AdaptiveRouteConstraintSource._(
          2,
          _omitEnumNames
              ? ''
              : 'ADAPTIVE_ROUTE_CONSTRAINT_SOURCE_SELECTED_RULE');
  static const AdaptiveRouteConstraintSource
      ADAPTIVE_ROUTE_CONSTRAINT_SOURCE_IMPORTED_RULE =
      AdaptiveRouteConstraintSource._(
          3,
          _omitEnumNames
              ? ''
              : 'ADAPTIVE_ROUTE_CONSTRAINT_SOURCE_IMPORTED_RULE');
  static const AdaptiveRouteConstraintSource
      ADAPTIVE_ROUTE_CONSTRAINT_SOURCE_PROFILE_FALLBACK =
      AdaptiveRouteConstraintSource._(
          4,
          _omitEnumNames
              ? ''
              : 'ADAPTIVE_ROUTE_CONSTRAINT_SOURCE_PROFILE_FALLBACK');
  static const AdaptiveRouteConstraintSource
      ADAPTIVE_ROUTE_CONSTRAINT_SOURCE_ENGINE_MODE =
      AdaptiveRouteConstraintSource._(5,
          _omitEnumNames ? '' : 'ADAPTIVE_ROUTE_CONSTRAINT_SOURCE_ENGINE_MODE');
  static const AdaptiveRouteConstraintSource
      ADAPTIVE_ROUTE_CONSTRAINT_SOURCE_RESOLUTION_MISSING =
      AdaptiveRouteConstraintSource._(
          6,
          _omitEnumNames
              ? ''
              : 'ADAPTIVE_ROUTE_CONSTRAINT_SOURCE_RESOLUTION_MISSING');

  static const $core.List<AdaptiveRouteConstraintSource> values =
      <AdaptiveRouteConstraintSource>[
    ADAPTIVE_ROUTE_CONSTRAINT_SOURCE_UNSPECIFIED,
    ADAPTIVE_ROUTE_CONSTRAINT_SOURCE_FIXED_OVERLAY,
    ADAPTIVE_ROUTE_CONSTRAINT_SOURCE_SELECTED_RULE,
    ADAPTIVE_ROUTE_CONSTRAINT_SOURCE_IMPORTED_RULE,
    ADAPTIVE_ROUTE_CONSTRAINT_SOURCE_PROFILE_FALLBACK,
    ADAPTIVE_ROUTE_CONSTRAINT_SOURCE_ENGINE_MODE,
    ADAPTIVE_ROUTE_CONSTRAINT_SOURCE_RESOLUTION_MISSING,
  ];

  static final $core.Map<$core.int, AdaptiveRouteConstraintSource> _byValue =
      $pb.ProtobufEnum.initByValue(values);
  static AdaptiveRouteConstraintSource? valueOf($core.int value) =>
      _byValue[value];

  const AdaptiveRouteConstraintSource._(super.v, super.n);
}

class AdaptiveRoutePlanRefreshState extends $pb.ProtobufEnum {
  static const AdaptiveRoutePlanRefreshState
      ADAPTIVE_ROUTE_PLAN_REFRESH_STATE_UNSPECIFIED =
      AdaptiveRoutePlanRefreshState._(
          0,
          _omitEnumNames
              ? ''
              : 'ADAPTIVE_ROUTE_PLAN_REFRESH_STATE_UNSPECIFIED');
  static const AdaptiveRoutePlanRefreshState
      ADAPTIVE_ROUTE_PLAN_REFRESH_STATE_IDLE = AdaptiveRoutePlanRefreshState._(
          1, _omitEnumNames ? '' : 'ADAPTIVE_ROUTE_PLAN_REFRESH_STATE_IDLE');
  static const AdaptiveRoutePlanRefreshState
      ADAPTIVE_ROUTE_PLAN_REFRESH_STATE_READY = AdaptiveRoutePlanRefreshState._(
          2, _omitEnumNames ? '' : 'ADAPTIVE_ROUTE_PLAN_REFRESH_STATE_READY');
  static const AdaptiveRoutePlanRefreshState
      ADAPTIVE_ROUTE_PLAN_REFRESH_STATE_NO_ELIGIBLE_PATH =
      AdaptiveRoutePlanRefreshState._(
          3,
          _omitEnumNames
              ? ''
              : 'ADAPTIVE_ROUTE_PLAN_REFRESH_STATE_NO_ELIGIBLE_PATH');
  static const AdaptiveRoutePlanRefreshState
      ADAPTIVE_ROUTE_PLAN_REFRESH_STATE_FAILED =
      AdaptiveRoutePlanRefreshState._(
          4, _omitEnumNames ? '' : 'ADAPTIVE_ROUTE_PLAN_REFRESH_STATE_FAILED');

  static const $core.List<AdaptiveRoutePlanRefreshState> values =
      <AdaptiveRoutePlanRefreshState>[
    ADAPTIVE_ROUTE_PLAN_REFRESH_STATE_UNSPECIFIED,
    ADAPTIVE_ROUTE_PLAN_REFRESH_STATE_IDLE,
    ADAPTIVE_ROUTE_PLAN_REFRESH_STATE_READY,
    ADAPTIVE_ROUTE_PLAN_REFRESH_STATE_NO_ELIGIBLE_PATH,
    ADAPTIVE_ROUTE_PLAN_REFRESH_STATE_FAILED,
  ];

  static final $core.Map<$core.int, AdaptiveRoutePlanRefreshState> _byValue =
      $pb.ProtobufEnum.initByValue(values);
  static AdaptiveRoutePlanRefreshState? valueOf($core.int value) =>
      _byValue[value];

  const AdaptiveRoutePlanRefreshState._(super.v, super.n);
}

/// RuntimeMatchKind is the closed command vocabulary accepted by the current
/// Core decision engine. New kinds can be added without weakening validation of
/// existing clients.
class RuntimeMatchKind extends $pb.ProtobufEnum {
  static const RuntimeMatchKind RUNTIME_MATCH_KIND_UNSPECIFIED =
      RuntimeMatchKind._(
          0, _omitEnumNames ? '' : 'RUNTIME_MATCH_KIND_UNSPECIFIED');
  static const RuntimeMatchKind RUNTIME_MATCH_KIND_MATCH =
      RuntimeMatchKind._(1, _omitEnumNames ? '' : 'RUNTIME_MATCH_KIND_MATCH');
  static const RuntimeMatchKind RUNTIME_MATCH_KIND_DOMAIN =
      RuntimeMatchKind._(2, _omitEnumNames ? '' : 'RUNTIME_MATCH_KIND_DOMAIN');
  static const RuntimeMatchKind RUNTIME_MATCH_KIND_DOMAIN_SUFFIX =
      RuntimeMatchKind._(
          3, _omitEnumNames ? '' : 'RUNTIME_MATCH_KIND_DOMAIN_SUFFIX');
  static const RuntimeMatchKind RUNTIME_MATCH_KIND_DOMAIN_KEYWORD =
      RuntimeMatchKind._(
          4, _omitEnumNames ? '' : 'RUNTIME_MATCH_KIND_DOMAIN_KEYWORD');
  static const RuntimeMatchKind RUNTIME_MATCH_KIND_IP_CIDR =
      RuntimeMatchKind._(5, _omitEnumNames ? '' : 'RUNTIME_MATCH_KIND_IP_CIDR');
  static const RuntimeMatchKind RUNTIME_MATCH_KIND_IP_CIDR6 =
      RuntimeMatchKind._(
          6, _omitEnumNames ? '' : 'RUNTIME_MATCH_KIND_IP_CIDR6');

  static const $core.List<RuntimeMatchKind> values = <RuntimeMatchKind>[
    RUNTIME_MATCH_KIND_UNSPECIFIED,
    RUNTIME_MATCH_KIND_MATCH,
    RUNTIME_MATCH_KIND_DOMAIN,
    RUNTIME_MATCH_KIND_DOMAIN_SUFFIX,
    RUNTIME_MATCH_KIND_DOMAIN_KEYWORD,
    RUNTIME_MATCH_KIND_IP_CIDR,
    RUNTIME_MATCH_KIND_IP_CIDR6,
  ];

  static final $core.Map<$core.int, RuntimeMatchKind> _byValue =
      $pb.ProtobufEnum.initByValue(values);
  static RuntimeMatchKind? valueOf($core.int value) => _byValue[value];

  const RuntimeMatchKind._(super.v, super.n);
}

/// TunnelLifecycleState is the platform-independent user-visible lifecycle.
/// Durable session identity and corruption evidence are carried separately by
/// TunnelSessionExpectation, so this enum never encodes persistence ownership.
class TunnelLifecycleState extends $pb.ProtobufEnum {
  static const TunnelLifecycleState TUNNEL_LIFECYCLE_STATE_UNSPECIFIED =
      TunnelLifecycleState._(
          0, _omitEnumNames ? '' : 'TUNNEL_LIFECYCLE_STATE_UNSPECIFIED');
  static const TunnelLifecycleState TUNNEL_LIFECYCLE_STATE_STOPPED =
      TunnelLifecycleState._(
          1, _omitEnumNames ? '' : 'TUNNEL_LIFECYCLE_STATE_STOPPED');
  static const TunnelLifecycleState
      TUNNEL_LIFECYCLE_STATE_AWAITING_AUTHORIZATION = TunnelLifecycleState._(
          2,
          _omitEnumNames
              ? ''
              : 'TUNNEL_LIFECYCLE_STATE_AWAITING_AUTHORIZATION');
  static const TunnelLifecycleState TUNNEL_LIFECYCLE_STATE_STARTING =
      TunnelLifecycleState._(
          3, _omitEnumNames ? '' : 'TUNNEL_LIFECYCLE_STATE_STARTING');
  static const TunnelLifecycleState TUNNEL_LIFECYCLE_STATE_RUNNING =
      TunnelLifecycleState._(
          4, _omitEnumNames ? '' : 'TUNNEL_LIFECYCLE_STATE_RUNNING');
  static const TunnelLifecycleState TUNNEL_LIFECYCLE_STATE_STOPPING =
      TunnelLifecycleState._(
          5, _omitEnumNames ? '' : 'TUNNEL_LIFECYCLE_STATE_STOPPING');
  static const TunnelLifecycleState TUNNEL_LIFECYCLE_STATE_FAILED =
      TunnelLifecycleState._(
          6, _omitEnumNames ? '' : 'TUNNEL_LIFECYCLE_STATE_FAILED');

  static const $core.List<TunnelLifecycleState> values = <TunnelLifecycleState>[
    TUNNEL_LIFECYCLE_STATE_UNSPECIFIED,
    TUNNEL_LIFECYCLE_STATE_STOPPED,
    TUNNEL_LIFECYCLE_STATE_AWAITING_AUTHORIZATION,
    TUNNEL_LIFECYCLE_STATE_STARTING,
    TUNNEL_LIFECYCLE_STATE_RUNNING,
    TUNNEL_LIFECYCLE_STATE_STOPPING,
    TUNNEL_LIFECYCLE_STATE_FAILED,
  ];

  static final $core.Map<$core.int, TunnelLifecycleState> _byValue =
      $pb.ProtobufEnum.initByValue(values);
  static TunnelLifecycleState? valueOf($core.int value) => _byValue[value];

  const TunnelLifecycleState._(super.v, super.n);
}

class PutProfileContentState extends $pb.ProtobufEnum {
  static const PutProfileContentState PUT_PROFILE_CONTENT_STATE_UNSPECIFIED =
      PutProfileContentState._(
          0, _omitEnumNames ? '' : 'PUT_PROFILE_CONTENT_STATE_UNSPECIFIED');
  static const PutProfileContentState PUT_PROFILE_CONTENT_STATE_UPLOADING =
      PutProfileContentState._(
          1, _omitEnumNames ? '' : 'PUT_PROFILE_CONTENT_STATE_UPLOADING');
  static const PutProfileContentState PUT_PROFILE_CONTENT_STATE_COMPLETE =
      PutProfileContentState._(
          2, _omitEnumNames ? '' : 'PUT_PROFILE_CONTENT_STATE_COMPLETE');
  static const PutProfileContentState PUT_PROFILE_CONTENT_STATE_RELEASED =
      PutProfileContentState._(
          3, _omitEnumNames ? '' : 'PUT_PROFILE_CONTENT_STATE_RELEASED');

  static const $core.List<PutProfileContentState> values =
      <PutProfileContentState>[
    PUT_PROFILE_CONTENT_STATE_UNSPECIFIED,
    PUT_PROFILE_CONTENT_STATE_UPLOADING,
    PUT_PROFILE_CONTENT_STATE_COMPLETE,
    PUT_PROFILE_CONTENT_STATE_RELEASED,
  ];

  static final $core.Map<$core.int, PutProfileContentState> _byValue =
      $pb.ProtobufEnum.initByValue(values);
  static PutProfileContentState? valueOf($core.int value) => _byValue[value];

  const PutProfileContentState._(super.v, super.n);
}

class ProfileUpdateKind extends $pb.ProtobufEnum {
  static const ProfileUpdateKind PROFILE_UPDATE_KIND_UNSPECIFIED =
      ProfileUpdateKind._(
          0, _omitEnumNames ? '' : 'PROFILE_UPDATE_KIND_UNSPECIFIED');
  static const ProfileUpdateKind PROFILE_UPDATE_KIND_YAML =
      ProfileUpdateKind._(1, _omitEnumNames ? '' : 'PROFILE_UPDATE_KIND_YAML');
  static const ProfileUpdateKind PROFILE_UPDATE_KIND_BACKUP =
      ProfileUpdateKind._(
          2, _omitEnumNames ? '' : 'PROFILE_UPDATE_KIND_BACKUP');
  static const ProfileUpdateKind PROFILE_UPDATE_KIND_REVISION =
      ProfileUpdateKind._(
          3, _omitEnumNames ? '' : 'PROFILE_UPDATE_KIND_REVISION');

  static const $core.List<ProfileUpdateKind> values = <ProfileUpdateKind>[
    PROFILE_UPDATE_KIND_UNSPECIFIED,
    PROFILE_UPDATE_KIND_YAML,
    PROFILE_UPDATE_KIND_BACKUP,
    PROFILE_UPDATE_KIND_REVISION,
  ];

  static final $core.Map<$core.int, ProfileUpdateKind> _byValue =
      $pb.ProtobufEnum.initByValue(values);
  static ProfileUpdateKind? valueOf($core.int value) => _byValue[value];

  const ProfileUpdateKind._(super.v, super.n);
}

class AppVpnScopeMode extends $pb.ProtobufEnum {
  static const AppVpnScopeMode APP_VPN_SCOPE_MODE_UNSPECIFIED =
      AppVpnScopeMode._(
          0, _omitEnumNames ? '' : 'APP_VPN_SCOPE_MODE_UNSPECIFIED');
  static const AppVpnScopeMode APP_VPN_SCOPE_MODE_ALL =
      AppVpnScopeMode._(1, _omitEnumNames ? '' : 'APP_VPN_SCOPE_MODE_ALL');
  static const AppVpnScopeMode APP_VPN_SCOPE_MODE_INCLUDE =
      AppVpnScopeMode._(2, _omitEnumNames ? '' : 'APP_VPN_SCOPE_MODE_INCLUDE');
  static const AppVpnScopeMode APP_VPN_SCOPE_MODE_EXCLUDE =
      AppVpnScopeMode._(3, _omitEnumNames ? '' : 'APP_VPN_SCOPE_MODE_EXCLUDE');

  static const $core.List<AppVpnScopeMode> values = <AppVpnScopeMode>[
    APP_VPN_SCOPE_MODE_UNSPECIFIED,
    APP_VPN_SCOPE_MODE_ALL,
    APP_VPN_SCOPE_MODE_INCLUDE,
    APP_VPN_SCOPE_MODE_EXCLUDE,
  ];

  static final $core.Map<$core.int, AppVpnScopeMode> _byValue =
      $pb.ProtobufEnum.initByValue(values);
  static AppVpnScopeMode? valueOf($core.int value) => _byValue[value];

  const AppVpnScopeMode._(super.v, super.n);
}

class SubscriptionCheckStatus extends $pb.ProtobufEnum {
  static const SubscriptionCheckStatus SUBSCRIPTION_CHECK_STATUS_UNSPECIFIED =
      SubscriptionCheckStatus._(
          0, _omitEnumNames ? '' : 'SUBSCRIPTION_CHECK_STATUS_UNSPECIFIED');
  static const SubscriptionCheckStatus SUBSCRIPTION_CHECK_STATUS_UNCHANGED =
      SubscriptionCheckStatus._(
          1, _omitEnumNames ? '' : 'SUBSCRIPTION_CHECK_STATUS_UNCHANGED');
  static const SubscriptionCheckStatus
      SUBSCRIPTION_CHECK_STATUS_UPDATE_AVAILABLE = SubscriptionCheckStatus._(2,
          _omitEnumNames ? '' : 'SUBSCRIPTION_CHECK_STATUS_UPDATE_AVAILABLE');
  static const SubscriptionCheckStatus SUBSCRIPTION_CHECK_STATUS_CHECK_FAILED =
      SubscriptionCheckStatus._(
          3, _omitEnumNames ? '' : 'SUBSCRIPTION_CHECK_STATUS_CHECK_FAILED');

  static const $core.List<SubscriptionCheckStatus> values =
      <SubscriptionCheckStatus>[
    SUBSCRIPTION_CHECK_STATUS_UNSPECIFIED,
    SUBSCRIPTION_CHECK_STATUS_UNCHANGED,
    SUBSCRIPTION_CHECK_STATUS_UPDATE_AVAILABLE,
    SUBSCRIPTION_CHECK_STATUS_CHECK_FAILED,
  ];

  static final $core.Map<$core.int, SubscriptionCheckStatus> _byValue =
      $pb.ProtobufEnum.initByValue(values);
  static SubscriptionCheckStatus? valueOf($core.int value) => _byValue[value];

  const SubscriptionCheckStatus._(super.v, super.n);
}

class RuntimeRouteSource extends $pb.ProtobufEnum {
  static const RuntimeRouteSource RUNTIME_ROUTE_SOURCE_UNSPECIFIED =
      RuntimeRouteSource._(
          0, _omitEnumNames ? '' : 'RUNTIME_ROUTE_SOURCE_UNSPECIFIED');
  static const RuntimeRouteSource RUNTIME_ROUTE_SOURCE_YAML =
      RuntimeRouteSource._(
          1, _omitEnumNames ? '' : 'RUNTIME_ROUTE_SOURCE_YAML');
  static const RuntimeRouteSource RUNTIME_ROUTE_SOURCE_NETPILOT =
      RuntimeRouteSource._(
          2, _omitEnumNames ? '' : 'RUNTIME_ROUTE_SOURCE_NETPILOT');

  static const $core.List<RuntimeRouteSource> values = <RuntimeRouteSource>[
    RUNTIME_ROUTE_SOURCE_UNSPECIFIED,
    RUNTIME_ROUTE_SOURCE_YAML,
    RUNTIME_ROUTE_SOURCE_NETPILOT,
  ];

  static final $core.Map<$core.int, RuntimeRouteSource> _byValue =
      $pb.ProtobufEnum.initByValue(values);
  static RuntimeRouteSource? valueOf($core.int value) => _byValue[value];

  const RuntimeRouteSource._(super.v, super.n);
}

class RuntimeRouteChangeReason extends $pb.ProtobufEnum {
  static const RuntimeRouteChangeReason
      RUNTIME_ROUTE_CHANGE_REASON_UNSPECIFIED = RuntimeRouteChangeReason._(
          0, _omitEnumNames ? '' : 'RUNTIME_ROUTE_CHANGE_REASON_UNSPECIFIED');
  static const RuntimeRouteChangeReason RUNTIME_ROUTE_CHANGE_REASON_FALLBACK =
      RuntimeRouteChangeReason._(
          1, _omitEnumNames ? '' : 'RUNTIME_ROUTE_CHANGE_REASON_FALLBACK');
  static const RuntimeRouteChangeReason
      RUNTIME_ROUTE_CHANGE_REASON_TRANSFER_COMPARISON =
      RuntimeRouteChangeReason._(
          2,
          _omitEnumNames
              ? ''
              : 'RUNTIME_ROUTE_CHANGE_REASON_TRANSFER_COMPARISON');
  static const RuntimeRouteChangeReason RUNTIME_ROUTE_CHANGE_REASON_TRIAL =
      RuntimeRouteChangeReason._(
          3, _omitEnumNames ? '' : 'RUNTIME_ROUTE_CHANGE_REASON_TRIAL');

  static const $core.List<RuntimeRouteChangeReason> values =
      <RuntimeRouteChangeReason>[
    RUNTIME_ROUTE_CHANGE_REASON_UNSPECIFIED,
    RUNTIME_ROUTE_CHANGE_REASON_FALLBACK,
    RUNTIME_ROUTE_CHANGE_REASON_TRANSFER_COMPARISON,
    RUNTIME_ROUTE_CHANGE_REASON_TRIAL,
  ];

  static final $core.Map<$core.int, RuntimeRouteChangeReason> _byValue =
      $pb.ProtobufEnum.initByValue(values);
  static RuntimeRouteChangeReason? valueOf($core.int value) => _byValue[value];

  const RuntimeRouteChangeReason._(super.v, super.n);
}

/// Display-only evidence about the actor returned for one connection. A
/// candidate is not a dial. Only TLS_RACE implies overlapping handshakes.
class RuntimeRouteSelectionBasis extends $pb.ProtobufEnum {
  static const RuntimeRouteSelectionBasis
      RUNTIME_ROUTE_SELECTION_BASIS_UNSPECIFIED = RuntimeRouteSelectionBasis._(
          0, _omitEnumNames ? '' : 'RUNTIME_ROUTE_SELECTION_BASIS_UNSPECIFIED');
  static const RuntimeRouteSelectionBasis RUNTIME_ROUTE_SELECTION_BASIS_SCOPED =
      RuntimeRouteSelectionBasis._(
          1, _omitEnumNames ? '' : 'RUNTIME_ROUTE_SELECTION_BASIS_SCOPED');
  static const RuntimeRouteSelectionBasis
      RUNTIME_ROUTE_SELECTION_BASIS_ORIGINAL = RuntimeRouteSelectionBasis._(
          2, _omitEnumNames ? '' : 'RUNTIME_ROUTE_SELECTION_BASIS_ORIGINAL');
  static const RuntimeRouteSelectionBasis
      RUNTIME_ROUTE_SELECTION_BASIS_ONLY_ELIGIBLE =
      RuntimeRouteSelectionBasis._(3,
          _omitEnumNames ? '' : 'RUNTIME_ROUTE_SELECTION_BASIS_ONLY_ELIGIBLE');
  static const RuntimeRouteSelectionBasis RUNTIME_ROUTE_SELECTION_BASIS_RANKED =
      RuntimeRouteSelectionBasis._(
          4, _omitEnumNames ? '' : 'RUNTIME_ROUTE_SELECTION_BASIS_RANKED');
  static const RuntimeRouteSelectionBasis RUNTIME_ROUTE_SELECTION_BASIS_STABLE =
      RuntimeRouteSelectionBasis._(
          5, _omitEnumNames ? '' : 'RUNTIME_ROUTE_SELECTION_BASIS_STABLE');
  static const RuntimeRouteSelectionBasis
      RUNTIME_ROUTE_SELECTION_BASIS_TLS_RACE = RuntimeRouteSelectionBasis._(
          6, _omitEnumNames ? '' : 'RUNTIME_ROUTE_SELECTION_BASIS_TLS_RACE');
  static const RuntimeRouteSelectionBasis
      RUNTIME_ROUTE_SELECTION_BASIS_FALLBACK = RuntimeRouteSelectionBasis._(
          7, _omitEnumNames ? '' : 'RUNTIME_ROUTE_SELECTION_BASIS_FALLBACK');
  static const RuntimeRouteSelectionBasis
      RUNTIME_ROUTE_SELECTION_BASIS_EXPLORATION = RuntimeRouteSelectionBasis._(
          8, _omitEnumNames ? '' : 'RUNTIME_ROUTE_SELECTION_BASIS_EXPLORATION');
  static const RuntimeRouteSelectionBasis
      RUNTIME_ROUTE_SELECTION_BASIS_TRANSFER = RuntimeRouteSelectionBasis._(
          9, _omitEnumNames ? '' : 'RUNTIME_ROUTE_SELECTION_BASIS_TRANSFER');
  static const RuntimeRouteSelectionBasis RUNTIME_ROUTE_SELECTION_BASIS_FIXED =
      RuntimeRouteSelectionBasis._(
          10, _omitEnumNames ? '' : 'RUNTIME_ROUTE_SELECTION_BASIS_FIXED');

  /// Download sampling, trial completion and comparison retention are
  /// distinct from score hysteresis. None implies a race on this connection.
  static const RuntimeRouteSelectionBasis
      RUNTIME_ROUTE_SELECTION_BASIS_COLLECTING = RuntimeRouteSelectionBasis._(
          11, _omitEnumNames ? '' : 'RUNTIME_ROUTE_SELECTION_BASIS_COLLECTING');
  static const RuntimeRouteSelectionBasis
      RUNTIME_ROUTE_SELECTION_BASIS_TRIAL_ENDED = RuntimeRouteSelectionBasis._(
          12,
          _omitEnumNames ? '' : 'RUNTIME_ROUTE_SELECTION_BASIS_TRIAL_ENDED');
  static const RuntimeRouteSelectionBasis
      RUNTIME_ROUTE_SELECTION_BASIS_TRANSFER_RETAINED =
      RuntimeRouteSelectionBasis._(
          13,
          _omitEnumNames
              ? ''
              : 'RUNTIME_ROUTE_SELECTION_BASIS_TRANSFER_RETAINED');

  static const $core.List<RuntimeRouteSelectionBasis> values =
      <RuntimeRouteSelectionBasis>[
    RUNTIME_ROUTE_SELECTION_BASIS_UNSPECIFIED,
    RUNTIME_ROUTE_SELECTION_BASIS_SCOPED,
    RUNTIME_ROUTE_SELECTION_BASIS_ORIGINAL,
    RUNTIME_ROUTE_SELECTION_BASIS_ONLY_ELIGIBLE,
    RUNTIME_ROUTE_SELECTION_BASIS_RANKED,
    RUNTIME_ROUTE_SELECTION_BASIS_STABLE,
    RUNTIME_ROUTE_SELECTION_BASIS_TLS_RACE,
    RUNTIME_ROUTE_SELECTION_BASIS_FALLBACK,
    RUNTIME_ROUTE_SELECTION_BASIS_EXPLORATION,
    RUNTIME_ROUTE_SELECTION_BASIS_TRANSFER,
    RUNTIME_ROUTE_SELECTION_BASIS_FIXED,
    RUNTIME_ROUTE_SELECTION_BASIS_COLLECTING,
    RUNTIME_ROUTE_SELECTION_BASIS_TRIAL_ENDED,
    RUNTIME_ROUTE_SELECTION_BASIS_TRANSFER_RETAINED,
  ];

  static final $core.Map<$core.int, RuntimeRouteSelectionBasis> _byValue =
      $pb.ProtobufEnum.initByValue(values);
  static RuntimeRouteSelectionBasis? valueOf($core.int value) =>
      _byValue[value];

  const RuntimeRouteSelectionBasis._(super.v, super.n);
}

/// A closed, display-only description of the decision on the winning socket.
/// Absence (including older senders) never implies a comparison or a win.
/// No name, rule, key, time of day, peer address or raw native error is valid.
class RuntimeSelectionDetail extends $pb.ProtobufEnum {
  static const RuntimeSelectionDetail RUNTIME_SELECTION_DETAIL_UNSPECIFIED =
      RuntimeSelectionDetail._(
          0, _omitEnumNames ? '' : 'RUNTIME_SELECTION_DETAIL_UNSPECIFIED');
  static const RuntimeSelectionDetail RUNTIME_SELECTION_DETAIL_COLD =
      RuntimeSelectionDetail._(
          1, _omitEnumNames ? '' : 'RUNTIME_SELECTION_DETAIL_COLD');
  static const RuntimeSelectionDetail RUNTIME_SELECTION_DETAIL_LEARNING =
      RuntimeSelectionDetail._(
          2, _omitEnumNames ? '' : 'RUNTIME_SELECTION_DETAIL_LEARNING');
  static const RuntimeSelectionDetail RUNTIME_SELECTION_DETAIL_WAITING =
      RuntimeSelectionDetail._(
          3, _omitEnumNames ? '' : 'RUNTIME_SELECTION_DETAIL_WAITING');
  static const RuntimeSelectionDetail RUNTIME_SELECTION_DETAIL_COOLDOWN =
      RuntimeSelectionDetail._(
          4, _omitEnumNames ? '' : 'RUNTIME_SELECTION_DETAIL_COOLDOWN');
  static const RuntimeSelectionDetail RUNTIME_SELECTION_DETAIL_BUDGET =
      RuntimeSelectionDetail._(
          5, _omitEnumNames ? '' : 'RUNTIME_SELECTION_DETAIL_BUDGET');
  static const RuntimeSelectionDetail RUNTIME_SELECTION_DETAIL_WINDOW =
      RuntimeSelectionDetail._(
          6, _omitEnumNames ? '' : 'RUNTIME_SELECTION_DETAIL_WINDOW');
  static const RuntimeSelectionDetail RUNTIME_SELECTION_DETAIL_OPENING =
      RuntimeSelectionDetail._(
          7, _omitEnumNames ? '' : 'RUNTIME_SELECTION_DETAIL_OPENING');
  static const RuntimeSelectionDetail RUNTIME_SELECTION_DETAIL_DISCOVERY =
      RuntimeSelectionDetail._(
          8, _omitEnumNames ? '' : 'RUNTIME_SELECTION_DETAIL_DISCOVERY');
  static const RuntimeSelectionDetail RUNTIME_SELECTION_DETAIL_CONFIRMATION =
      RuntimeSelectionDetail._(
          9, _omitEnumNames ? '' : 'RUNTIME_SELECTION_DETAIL_CONFIRMATION');
  static const RuntimeSelectionDetail RUNTIME_SELECTION_DETAIL_RECHECK =
      RuntimeSelectionDetail._(
          10, _omitEnumNames ? '' : 'RUNTIME_SELECTION_DETAIL_RECHECK');
  static const RuntimeSelectionDetail RUNTIME_SELECTION_DETAIL_RECENT =
      RuntimeSelectionDetail._(
          11, _omitEnumNames ? '' : 'RUNTIME_SELECTION_DETAIL_RECENT');
  static const RuntimeSelectionDetail RUNTIME_SELECTION_DETAIL_HISTORY =
      RuntimeSelectionDetail._(
          12, _omitEnumNames ? '' : 'RUNTIME_SELECTION_DETAIL_HISTORY');
  static const RuntimeSelectionDetail RUNTIME_SELECTION_DETAIL_SERVICE =
      RuntimeSelectionDetail._(
          13, _omitEnumNames ? '' : 'RUNTIME_SELECTION_DETAIL_SERVICE');
  static const RuntimeSelectionDetail RUNTIME_SELECTION_DETAIL_STALLED =
      RuntimeSelectionDetail._(
          14, _omitEnumNames ? '' : 'RUNTIME_SELECTION_DETAIL_STALLED');
  static const RuntimeSelectionDetail RUNTIME_SELECTION_DETAIL_BULK =
      RuntimeSelectionDetail._(
          15, _omitEnumNames ? '' : 'RUNTIME_SELECTION_DETAIL_BULK');
  static const RuntimeSelectionDetail RUNTIME_SELECTION_DETAIL_DATAGRAM =
      RuntimeSelectionDetail._(
          16, _omitEnumNames ? '' : 'RUNTIME_SELECTION_DETAIL_DATAGRAM');
  static const RuntimeSelectionDetail RUNTIME_SELECTION_DETAIL_QUIC_TRIAL =
      RuntimeSelectionDetail._(
          17, _omitEnumNames ? '' : 'RUNTIME_SELECTION_DETAIL_QUIC_TRIAL');
  static const RuntimeSelectionDetail RUNTIME_SELECTION_DETAIL_QUIC_RECOVERY =
      RuntimeSelectionDetail._(
          18, _omitEnumNames ? '' : 'RUNTIME_SELECTION_DETAIL_QUIC_RECOVERY');
  static const RuntimeSelectionDetail RUNTIME_SELECTION_DETAIL_QUIC_COMPARISON =
      RuntimeSelectionDetail._(
          19, _omitEnumNames ? '' : 'RUNTIME_SELECTION_DETAIL_QUIC_COMPARISON');
  static const RuntimeSelectionDetail RUNTIME_SELECTION_DETAIL_EARLY_REVIEW =
      RuntimeSelectionDetail._(
          20, _omitEnumNames ? '' : 'RUNTIME_SELECTION_DETAIL_EARLY_REVIEW');

  /// A paced measurement leaves the ordinary decision in place. No claim
  /// about the relative performance of an untested exit is implied.
  static const RuntimeSelectionDetail RUNTIME_SELECTION_DETAIL_BATCH_WAIT =
      RuntimeSelectionDetail._(
          21, _omitEnumNames ? '' : 'RUNTIME_SELECTION_DETAIL_BATCH_WAIT');
  static const RuntimeSelectionDetail RUNTIME_SELECTION_DETAIL_COST_GUARD =
      RuntimeSelectionDetail._(
          22, _omitEnumNames ? '' : 'RUNTIME_SELECTION_DETAIL_COST_GUARD');
  static const RuntimeSelectionDetail RUNTIME_SELECTION_DETAIL_SHORT_PAIR =
      RuntimeSelectionDetail._(
          23, _omitEnumNames ? '' : 'RUNTIME_SELECTION_DETAIL_SHORT_PAIR');
  static const RuntimeSelectionDetail RUNTIME_SELECTION_DETAIL_INTERACTIVE =
      RuntimeSelectionDetail._(
          24, _omitEnumNames ? '' : 'RUNTIME_SELECTION_DETAIL_INTERACTIVE');
  static const RuntimeSelectionDetail RUNTIME_SELECTION_DETAIL_SEGMENTS =
      RuntimeSelectionDetail._(
          25, _omitEnumNames ? '' : 'RUNTIME_SELECTION_DETAIL_SEGMENTS');
  static const RuntimeSelectionDetail RUNTIME_SELECTION_DETAIL_HISTORY_PAUSED =
      RuntimeSelectionDetail._(
          26, _omitEnumNames ? '' : 'RUNTIME_SELECTION_DETAIL_HISTORY_PAUSED');
  static const RuntimeSelectionDetail RUNTIME_SELECTION_DETAIL_HISTORY_EXPIRED =
      RuntimeSelectionDetail._(
          27, _omitEnumNames ? '' : 'RUNTIME_SELECTION_DETAIL_HISTORY_EXPIRED');
  static const RuntimeSelectionDetail RUNTIME_SELECTION_DETAIL_HISTORY_CONTEXT =
      RuntimeSelectionDetail._(
          28, _omitEnumNames ? '' : 'RUNTIME_SELECTION_DETAIL_HISTORY_CONTEXT');
  static const RuntimeSelectionDetail
      RUNTIME_SELECTION_DETAIL_TCP_CONNECT_RACE = RuntimeSelectionDetail._(29,
          _omitEnumNames ? '' : 'RUNTIME_SELECTION_DETAIL_TCP_CONNECT_RACE');

  static const $core.List<RuntimeSelectionDetail> values =
      <RuntimeSelectionDetail>[
    RUNTIME_SELECTION_DETAIL_UNSPECIFIED,
    RUNTIME_SELECTION_DETAIL_COLD,
    RUNTIME_SELECTION_DETAIL_LEARNING,
    RUNTIME_SELECTION_DETAIL_WAITING,
    RUNTIME_SELECTION_DETAIL_COOLDOWN,
    RUNTIME_SELECTION_DETAIL_BUDGET,
    RUNTIME_SELECTION_DETAIL_WINDOW,
    RUNTIME_SELECTION_DETAIL_OPENING,
    RUNTIME_SELECTION_DETAIL_DISCOVERY,
    RUNTIME_SELECTION_DETAIL_CONFIRMATION,
    RUNTIME_SELECTION_DETAIL_RECHECK,
    RUNTIME_SELECTION_DETAIL_RECENT,
    RUNTIME_SELECTION_DETAIL_HISTORY,
    RUNTIME_SELECTION_DETAIL_SERVICE,
    RUNTIME_SELECTION_DETAIL_STALLED,
    RUNTIME_SELECTION_DETAIL_BULK,
    RUNTIME_SELECTION_DETAIL_DATAGRAM,
    RUNTIME_SELECTION_DETAIL_QUIC_TRIAL,
    RUNTIME_SELECTION_DETAIL_QUIC_RECOVERY,
    RUNTIME_SELECTION_DETAIL_QUIC_COMPARISON,
    RUNTIME_SELECTION_DETAIL_EARLY_REVIEW,
    RUNTIME_SELECTION_DETAIL_BATCH_WAIT,
    RUNTIME_SELECTION_DETAIL_COST_GUARD,
    RUNTIME_SELECTION_DETAIL_SHORT_PAIR,
    RUNTIME_SELECTION_DETAIL_INTERACTIVE,
    RUNTIME_SELECTION_DETAIL_SEGMENTS,
    RUNTIME_SELECTION_DETAIL_HISTORY_PAUSED,
    RUNTIME_SELECTION_DETAIL_HISTORY_EXPIRED,
    RUNTIME_SELECTION_DETAIL_HISTORY_CONTEXT,
    RUNTIME_SELECTION_DETAIL_TCP_CONNECT_RACE,
  ];

  static final $core.Map<$core.int, RuntimeSelectionDetail> _byValue =
      $pb.ProtobufEnum.initByValue(values);
  static RuntimeSelectionDetail? valueOf($core.int value) => _byValue[value];

  const RuntimeSelectionDetail._(super.v, super.n);
}

class FlowAttemptSource extends $pb.ProtobufEnum {
  static const FlowAttemptSource FLOW_ATTEMPT_SOURCE_UNSPECIFIED =
      FlowAttemptSource._(
          0, _omitEnumNames ? '' : 'FLOW_ATTEMPT_SOURCE_UNSPECIFIED');
  static const FlowAttemptSource FLOW_ATTEMPT_SOURCE_PASSIVE =
      FlowAttemptSource._(
          1, _omitEnumNames ? '' : 'FLOW_ATTEMPT_SOURCE_PASSIVE');
  static const FlowAttemptSource FLOW_ATTEMPT_SOURCE_WARM_PROBE =
      FlowAttemptSource._(
          2, _omitEnumNames ? '' : 'FLOW_ATTEMPT_SOURCE_WARM_PROBE');
  static const FlowAttemptSource FLOW_ATTEMPT_SOURCE_REACTIVE_PROBE =
      FlowAttemptSource._(
          3, _omitEnumNames ? '' : 'FLOW_ATTEMPT_SOURCE_REACTIVE_PROBE');
  static const FlowAttemptSource FLOW_ATTEMPT_SOURCE_HALF_OPEN =
      FlowAttemptSource._(
          4, _omitEnumNames ? '' : 'FLOW_ATTEMPT_SOURCE_HALF_OPEN');

  static const $core.List<FlowAttemptSource> values = <FlowAttemptSource>[
    FLOW_ATTEMPT_SOURCE_UNSPECIFIED,
    FLOW_ATTEMPT_SOURCE_PASSIVE,
    FLOW_ATTEMPT_SOURCE_WARM_PROBE,
    FLOW_ATTEMPT_SOURCE_REACTIVE_PROBE,
    FLOW_ATTEMPT_SOURCE_HALF_OPEN,
  ];

  static final $core.Map<$core.int, FlowAttemptSource> _byValue =
      $pb.ProtobufEnum.initByValue(values);
  static FlowAttemptSource? valueOf($core.int value) => _byValue[value];

  const FlowAttemptSource._(super.v, super.n);
}

class TunnelArtifactTarget extends $pb.ProtobufEnum {
  static const TunnelArtifactTarget TUNNEL_ARTIFACT_TARGET_UNSPECIFIED =
      TunnelArtifactTarget._(
          0, _omitEnumNames ? '' : 'TUNNEL_ARTIFACT_TARGET_UNSPECIFIED');

  /// Retired target retained only for wire compatibility; production rejects it.
  static const TunnelArtifactTarget TUNNEL_ARTIFACT_TARGET_SING_BOX =
      TunnelArtifactTarget._(
          1, _omitEnumNames ? '' : 'TUNNEL_ARTIFACT_TARGET_SING_BOX');
  static const TunnelArtifactTarget TUNNEL_ARTIFACT_TARGET_MIHOMO =
      TunnelArtifactTarget._(
          2, _omitEnumNames ? '' : 'TUNNEL_ARTIFACT_TARGET_MIHOMO');

  static const $core.List<TunnelArtifactTarget> values = <TunnelArtifactTarget>[
    TUNNEL_ARTIFACT_TARGET_UNSPECIFIED,
    TUNNEL_ARTIFACT_TARGET_SING_BOX,
    TUNNEL_ARTIFACT_TARGET_MIHOMO,
  ];

  static final $core.Map<$core.int, TunnelArtifactTarget> _byValue =
      $pb.ProtobufEnum.initByValue(values);
  static TunnelArtifactTarget? valueOf($core.int value) => _byValue[value];

  const TunnelArtifactTarget._(super.v, super.n);
}

/// TunnelArtifactTunExecutionMode identifies the owner of the platform TUN and
/// the boundary used by the selected engine. HOST_EXTERNAL_FD means the Host
/// owns the OS interface while the engine attaches to a duplicated copy of its
/// borrowed descriptor; it does not mean the engine's external-FD listener is
/// disabled.
class TunnelArtifactTunExecutionMode extends $pb.ProtobufEnum {
  static const TunnelArtifactTunExecutionMode
      TUNNEL_ARTIFACT_TUN_EXECUTION_MODE_UNSPECIFIED =
      TunnelArtifactTunExecutionMode._(
          0,
          _omitEnumNames
              ? ''
              : 'TUNNEL_ARTIFACT_TUN_EXECUTION_MODE_UNSPECIFIED');
  static const TunnelArtifactTunExecutionMode
      TUNNEL_ARTIFACT_TUN_EXECUTION_MODE_HOST_EXTERNAL_FD =
      TunnelArtifactTunExecutionMode._(
          1,
          _omitEnumNames
              ? ''
              : 'TUNNEL_ARTIFACT_TUN_EXECUTION_MODE_HOST_EXTERNAL_FD');

  static const $core.List<TunnelArtifactTunExecutionMode> values =
      <TunnelArtifactTunExecutionMode>[
    TUNNEL_ARTIFACT_TUN_EXECUTION_MODE_UNSPECIFIED,
    TUNNEL_ARTIFACT_TUN_EXECUTION_MODE_HOST_EXTERNAL_FD,
  ];

  static final $core.Map<$core.int, TunnelArtifactTunExecutionMode> _byValue =
      $pb.ProtobufEnum.initByValue(values);
  static TunnelArtifactTunExecutionMode? valueOf($core.int value) =>
      _byValue[value];

  const TunnelArtifactTunExecutionMode._(super.v, super.n);
}

/// RuntimeMonitorConnectionState exposes the monitor's process-local lifecycle
/// without collapsing startup and terminal failures into a single boolean.
class RuntimeMonitorConnectionState extends $pb.ProtobufEnum {
  static const RuntimeMonitorConnectionState
      RUNTIME_MONITOR_CONNECTION_STATE_UNSPECIFIED =
      RuntimeMonitorConnectionState._(0,
          _omitEnumNames ? '' : 'RUNTIME_MONITOR_CONNECTION_STATE_UNSPECIFIED');
  static const RuntimeMonitorConnectionState
      RUNTIME_MONITOR_CONNECTION_STATE_NEW = RuntimeMonitorConnectionState._(
          1, _omitEnumNames ? '' : 'RUNTIME_MONITOR_CONNECTION_STATE_NEW');
  static const RuntimeMonitorConnectionState
      RUNTIME_MONITOR_CONNECTION_STATE_STARTING =
      RuntimeMonitorConnectionState._(
          2, _omitEnumNames ? '' : 'RUNTIME_MONITOR_CONNECTION_STATE_STARTING');
  static const RuntimeMonitorConnectionState
      RUNTIME_MONITOR_CONNECTION_STATE_CONNECTED =
      RuntimeMonitorConnectionState._(3,
          _omitEnumNames ? '' : 'RUNTIME_MONITOR_CONNECTION_STATE_CONNECTED');
  static const RuntimeMonitorConnectionState
      RUNTIME_MONITOR_CONNECTION_STATE_FAILED = RuntimeMonitorConnectionState._(
          4, _omitEnumNames ? '' : 'RUNTIME_MONITOR_CONNECTION_STATE_FAILED');
  static const RuntimeMonitorConnectionState
      RUNTIME_MONITOR_CONNECTION_STATE_STOPPED =
      RuntimeMonitorConnectionState._(
          5, _omitEnumNames ? '' : 'RUNTIME_MONITOR_CONNECTION_STATE_STOPPED');

  static const $core.List<RuntimeMonitorConnectionState> values =
      <RuntimeMonitorConnectionState>[
    RUNTIME_MONITOR_CONNECTION_STATE_UNSPECIFIED,
    RUNTIME_MONITOR_CONNECTION_STATE_NEW,
    RUNTIME_MONITOR_CONNECTION_STATE_STARTING,
    RUNTIME_MONITOR_CONNECTION_STATE_CONNECTED,
    RUNTIME_MONITOR_CONNECTION_STATE_FAILED,
    RUNTIME_MONITOR_CONNECTION_STATE_STOPPED,
  ];

  static final $core.Map<$core.int, RuntimeMonitorConnectionState> _byValue =
      $pb.ProtobufEnum.initByValue(values);
  static RuntimeMonitorConnectionState? valueOf($core.int value) =>
      _byValue[value];

  const RuntimeMonitorConnectionState._(super.v, super.n);
}

/// TunnelArtifactApplyState describes the Host-owned stage after a Core state
/// commit. It never changes the authority of the referenced Core StateVersion.
class TunnelArtifactApplyState extends $pb.ProtobufEnum {
  static const TunnelArtifactApplyState
      TUNNEL_ARTIFACT_APPLY_STATE_UNSPECIFIED = TunnelArtifactApplyState._(
          0, _omitEnumNames ? '' : 'TUNNEL_ARTIFACT_APPLY_STATE_UNSPECIFIED');
  static const TunnelArtifactApplyState
      TUNNEL_ARTIFACT_APPLY_STATE_NOT_REQUIRED = TunnelArtifactApplyState._(
          1, _omitEnumNames ? '' : 'TUNNEL_ARTIFACT_APPLY_STATE_NOT_REQUIRED');
  static const TunnelArtifactApplyState TUNNEL_ARTIFACT_APPLY_STATE_PENDING =
      TunnelArtifactApplyState._(
          2, _omitEnumNames ? '' : 'TUNNEL_ARTIFACT_APPLY_STATE_PENDING');
  static const TunnelArtifactApplyState TUNNEL_ARTIFACT_APPLY_STATE_APPLIED =
      TunnelArtifactApplyState._(
          3, _omitEnumNames ? '' : 'TUNNEL_ARTIFACT_APPLY_STATE_APPLIED');
  static const TunnelArtifactApplyState TUNNEL_ARTIFACT_APPLY_STATE_FAILED =
      TunnelArtifactApplyState._(
          4, _omitEnumNames ? '' : 'TUNNEL_ARTIFACT_APPLY_STATE_FAILED');

  static const $core.List<TunnelArtifactApplyState> values =
      <TunnelArtifactApplyState>[
    TUNNEL_ARTIFACT_APPLY_STATE_UNSPECIFIED,
    TUNNEL_ARTIFACT_APPLY_STATE_NOT_REQUIRED,
    TUNNEL_ARTIFACT_APPLY_STATE_PENDING,
    TUNNEL_ARTIFACT_APPLY_STATE_APPLIED,
    TUNNEL_ARTIFACT_APPLY_STATE_FAILED,
  ];

  static final $core.Map<$core.int, TunnelArtifactApplyState> _byValue =
      $pb.ProtobufEnum.initByValue(values);
  static TunnelArtifactApplyState? valueOf($core.int value) => _byValue[value];

  const TunnelArtifactApplyState._(super.v, super.n);
}

/// RuntimeEvidenceProducerKind identifies the exact Host producer generation.
/// A profile or timestamp is never sufficient provenance for runtime evidence.
class RuntimeEvidenceProducerKind extends $pb.ProtobufEnum {
  static const RuntimeEvidenceProducerKind
      RUNTIME_EVIDENCE_PRODUCER_KIND_UNSPECIFIED =
      RuntimeEvidenceProducerKind._(0,
          _omitEnumNames ? '' : 'RUNTIME_EVIDENCE_PRODUCER_KIND_UNSPECIFIED');
  static const RuntimeEvidenceProducerKind
      RUNTIME_EVIDENCE_PRODUCER_KIND_CONNECTION_MONITOR =
      RuntimeEvidenceProducerKind._(
          1,
          _omitEnumNames
              ? ''
              : 'RUNTIME_EVIDENCE_PRODUCER_KIND_CONNECTION_MONITOR');
  static const RuntimeEvidenceProducerKind
      RUNTIME_EVIDENCE_PRODUCER_KIND_AUTOMATIC_PROBE =
      RuntimeEvidenceProducerKind._(
          2,
          _omitEnumNames
              ? ''
              : 'RUNTIME_EVIDENCE_PRODUCER_KIND_AUTOMATIC_PROBE');
  static const RuntimeEvidenceProducerKind
      RUNTIME_EVIDENCE_PRODUCER_KIND_MANUAL_PROBE =
      RuntimeEvidenceProducerKind._(3,
          _omitEnumNames ? '' : 'RUNTIME_EVIDENCE_PRODUCER_KIND_MANUAL_PROBE');
  static const RuntimeEvidenceProducerKind
      RUNTIME_EVIDENCE_PRODUCER_KIND_STARTUP_SELF_TEST =
      RuntimeEvidenceProducerKind._(
          4,
          _omitEnumNames
              ? ''
              : 'RUNTIME_EVIDENCE_PRODUCER_KIND_STARTUP_SELF_TEST');

  static const $core.List<RuntimeEvidenceProducerKind> values =
      <RuntimeEvidenceProducerKind>[
    RUNTIME_EVIDENCE_PRODUCER_KIND_UNSPECIFIED,
    RUNTIME_EVIDENCE_PRODUCER_KIND_CONNECTION_MONITOR,
    RUNTIME_EVIDENCE_PRODUCER_KIND_AUTOMATIC_PROBE,
    RUNTIME_EVIDENCE_PRODUCER_KIND_MANUAL_PROBE,
    RUNTIME_EVIDENCE_PRODUCER_KIND_STARTUP_SELF_TEST,
  ];

  static final $core.Map<$core.int, RuntimeEvidenceProducerKind> _byValue =
      $pb.ProtobufEnum.initByValue(values);
  static RuntimeEvidenceProducerKind? valueOf($core.int value) =>
      _byValue[value];

  const RuntimeEvidenceProducerKind._(super.v, super.n);
}

class TunnelTransitionPhase extends $pb.ProtobufEnum {
  static const TunnelTransitionPhase TUNNEL_TRANSITION_PHASE_UNSPECIFIED =
      TunnelTransitionPhase._(
          0, _omitEnumNames ? '' : 'TUNNEL_TRANSITION_PHASE_UNSPECIFIED');
  static const TunnelTransitionPhase TUNNEL_TRANSITION_PHASE_IDLE =
      TunnelTransitionPhase._(
          1, _omitEnumNames ? '' : 'TUNNEL_TRANSITION_PHASE_IDLE');
  static const TunnelTransitionPhase
      TUNNEL_TRANSITION_PHASE_REQUESTING_HOST_RUNTIME = TunnelTransitionPhase._(
          2,
          _omitEnumNames
              ? ''
              : 'TUNNEL_TRANSITION_PHASE_REQUESTING_HOST_RUNTIME');
  static const TunnelTransitionPhase
      TUNNEL_TRANSITION_PHASE_AWAITING_AUTHORIZATION = TunnelTransitionPhase._(
          3,
          _omitEnumNames
              ? ''
              : 'TUNNEL_TRANSITION_PHASE_AWAITING_AUTHORIZATION');
  static const TunnelTransitionPhase TUNNEL_TRANSITION_PHASE_STARTING_RUNTIME =
      TunnelTransitionPhase._(
          4, _omitEnumNames ? '' : 'TUNNEL_TRANSITION_PHASE_STARTING_RUNTIME');
  static const TunnelTransitionPhase TUNNEL_TRANSITION_PHASE_STOPPING_RUNTIME =
      TunnelTransitionPhase._(
          5, _omitEnumNames ? '' : 'TUNNEL_TRANSITION_PHASE_STOPPING_RUNTIME');
  static const TunnelTransitionPhase TUNNEL_TRANSITION_PHASE_RECOVERING =
      TunnelTransitionPhase._(
          6, _omitEnumNames ? '' : 'TUNNEL_TRANSITION_PHASE_RECOVERING');

  static const $core.List<TunnelTransitionPhase> values =
      <TunnelTransitionPhase>[
    TUNNEL_TRANSITION_PHASE_UNSPECIFIED,
    TUNNEL_TRANSITION_PHASE_IDLE,
    TUNNEL_TRANSITION_PHASE_REQUESTING_HOST_RUNTIME,
    TUNNEL_TRANSITION_PHASE_AWAITING_AUTHORIZATION,
    TUNNEL_TRANSITION_PHASE_STARTING_RUNTIME,
    TUNNEL_TRANSITION_PHASE_STOPPING_RUNTIME,
    TUNNEL_TRANSITION_PHASE_RECOVERING,
  ];

  static final $core.Map<$core.int, TunnelTransitionPhase> _byValue =
      $pb.ProtobufEnum.initByValue(values);
  static TunnelTransitionPhase? valueOf($core.int value) => _byValue[value];

  const TunnelTransitionPhase._(super.v, super.n);
}

class TunnelRuntimeEventKind extends $pb.ProtobufEnum {
  static const TunnelRuntimeEventKind TUNNEL_RUNTIME_EVENT_KIND_UNSPECIFIED =
      TunnelRuntimeEventKind._(
          0, _omitEnumNames ? '' : 'TUNNEL_RUNTIME_EVENT_KIND_UNSPECIFIED');
  static const TunnelRuntimeEventKind
      TUNNEL_RUNTIME_EVENT_KIND_LIFECYCLE_CHANGED = TunnelRuntimeEventKind._(1,
          _omitEnumNames ? '' : 'TUNNEL_RUNTIME_EVENT_KIND_LIFECYCLE_CHANGED');
  static const TunnelRuntimeEventKind
      TUNNEL_RUNTIME_EVENT_KIND_START_REQUESTED = TunnelRuntimeEventKind._(
          2, _omitEnumNames ? '' : 'TUNNEL_RUNTIME_EVENT_KIND_START_REQUESTED');
  static const TunnelRuntimeEventKind
      TUNNEL_RUNTIME_EVENT_KIND_START_DELIVERED = TunnelRuntimeEventKind._(
          3, _omitEnumNames ? '' : 'TUNNEL_RUNTIME_EVENT_KIND_START_DELIVERED');
  static const TunnelRuntimeEventKind
      TUNNEL_RUNTIME_EVENT_KIND_AUTHORIZATION_REQUESTED =
      TunnelRuntimeEventKind._(
          4,
          _omitEnumNames
              ? ''
              : 'TUNNEL_RUNTIME_EVENT_KIND_AUTHORIZATION_REQUESTED');
  static const TunnelRuntimeEventKind
      TUNNEL_RUNTIME_EVENT_KIND_AUTHORIZATION_DENIED = TunnelRuntimeEventKind._(
          5,
          _omitEnumNames
              ? ''
              : 'TUNNEL_RUNTIME_EVENT_KIND_AUTHORIZATION_DENIED');
  static const TunnelRuntimeEventKind
      TUNNEL_RUNTIME_EVENT_KIND_START_TIMED_OUT = TunnelRuntimeEventKind._(
          6, _omitEnumNames ? '' : 'TUNNEL_RUNTIME_EVENT_KIND_START_TIMED_OUT');
  static const TunnelRuntimeEventKind TUNNEL_RUNTIME_EVENT_KIND_STOP_REQUESTED =
      TunnelRuntimeEventKind._(
          7, _omitEnumNames ? '' : 'TUNNEL_RUNTIME_EVENT_KIND_STOP_REQUESTED');
  static const TunnelRuntimeEventKind TUNNEL_RUNTIME_EVENT_KIND_STOPPED =
      TunnelRuntimeEventKind._(
          8, _omitEnumNames ? '' : 'TUNNEL_RUNTIME_EVENT_KIND_STOPPED');
  static const TunnelRuntimeEventKind TUNNEL_RUNTIME_EVENT_KIND_RUNTIME_FAILED =
      TunnelRuntimeEventKind._(
          9, _omitEnumNames ? '' : 'TUNNEL_RUNTIME_EVENT_KIND_RUNTIME_FAILED');
  static const TunnelRuntimeEventKind TUNNEL_RUNTIME_EVENT_KIND_MONITOR_FAILED =
      TunnelRuntimeEventKind._(
          10, _omitEnumNames ? '' : 'TUNNEL_RUNTIME_EVENT_KIND_MONITOR_FAILED');
  static const TunnelRuntimeEventKind
      TUNNEL_RUNTIME_EVENT_KIND_RECOVERY_REQUIRED = TunnelRuntimeEventKind._(11,
          _omitEnumNames ? '' : 'TUNNEL_RUNTIME_EVENT_KIND_RECOVERY_REQUIRED');

  static const $core.List<TunnelRuntimeEventKind> values =
      <TunnelRuntimeEventKind>[
    TUNNEL_RUNTIME_EVENT_KIND_UNSPECIFIED,
    TUNNEL_RUNTIME_EVENT_KIND_LIFECYCLE_CHANGED,
    TUNNEL_RUNTIME_EVENT_KIND_START_REQUESTED,
    TUNNEL_RUNTIME_EVENT_KIND_START_DELIVERED,
    TUNNEL_RUNTIME_EVENT_KIND_AUTHORIZATION_REQUESTED,
    TUNNEL_RUNTIME_EVENT_KIND_AUTHORIZATION_DENIED,
    TUNNEL_RUNTIME_EVENT_KIND_START_TIMED_OUT,
    TUNNEL_RUNTIME_EVENT_KIND_STOP_REQUESTED,
    TUNNEL_RUNTIME_EVENT_KIND_STOPPED,
    TUNNEL_RUNTIME_EVENT_KIND_RUNTIME_FAILED,
    TUNNEL_RUNTIME_EVENT_KIND_MONITOR_FAILED,
    TUNNEL_RUNTIME_EVENT_KIND_RECOVERY_REQUIRED,
  ];

  static final $core.Map<$core.int, TunnelRuntimeEventKind> _byValue =
      $pb.ProtobufEnum.initByValue(values);
  static TunnelRuntimeEventKind? valueOf($core.int value) => _byValue[value];

  const TunnelRuntimeEventKind._(super.v, super.n);
}

/// UiTelemetryOwnerState describes the bounded Host lane that persists UI
/// heartbeat/session telemetry. It is platform-neutral: every Host may choose a
/// different implementation, but must expose the same fail-closed owner states.
class UiTelemetryOwnerState extends $pb.ProtobufEnum {
  static const UiTelemetryOwnerState UI_TELEMETRY_OWNER_STATE_UNSPECIFIED =
      UiTelemetryOwnerState._(
          0, _omitEnumNames ? '' : 'UI_TELEMETRY_OWNER_STATE_UNSPECIFIED');
  static const UiTelemetryOwnerState UI_TELEMETRY_OWNER_STATE_OPEN =
      UiTelemetryOwnerState._(
          1, _omitEnumNames ? '' : 'UI_TELEMETRY_OWNER_STATE_OPEN');
  static const UiTelemetryOwnerState UI_TELEMETRY_OWNER_STATE_POISONED =
      UiTelemetryOwnerState._(
          2, _omitEnumNames ? '' : 'UI_TELEMETRY_OWNER_STATE_POISONED');
  static const UiTelemetryOwnerState UI_TELEMETRY_OWNER_STATE_CLOSED =
      UiTelemetryOwnerState._(
          3, _omitEnumNames ? '' : 'UI_TELEMETRY_OWNER_STATE_CLOSED');

  static const $core.List<UiTelemetryOwnerState> values =
      <UiTelemetryOwnerState>[
    UI_TELEMETRY_OWNER_STATE_UNSPECIFIED,
    UI_TELEMETRY_OWNER_STATE_OPEN,
    UI_TELEMETRY_OWNER_STATE_POISONED,
    UI_TELEMETRY_OWNER_STATE_CLOSED,
  ];

  static final $core.Map<$core.int, UiTelemetryOwnerState> _byValue =
      $pb.ProtobufEnum.initByValue(values);
  static UiTelemetryOwnerState? valueOf($core.int value) => _byValue[value];

  const UiTelemetryOwnerState._(super.v, super.n);
}

class UiTelemetryTerminalKind extends $pb.ProtobufEnum {
  static const UiTelemetryTerminalKind UI_TELEMETRY_TERMINAL_KIND_UNSPECIFIED =
      UiTelemetryTerminalKind._(
          0, _omitEnumNames ? '' : 'UI_TELEMETRY_TERMINAL_KIND_UNSPECIFIED');
  static const UiTelemetryTerminalKind UI_TELEMETRY_TERMINAL_KIND_SUCCEEDED =
      UiTelemetryTerminalKind._(
          1, _omitEnumNames ? '' : 'UI_TELEMETRY_TERMINAL_KIND_SUCCEEDED');
  static const UiTelemetryTerminalKind
      UI_TELEMETRY_TERMINAL_KIND_ACTION_FAILED = UiTelemetryTerminalKind._(
          2, _omitEnumNames ? '' : 'UI_TELEMETRY_TERMINAL_KIND_ACTION_FAILED');
  static const UiTelemetryTerminalKind
      UI_TELEMETRY_TERMINAL_KIND_START_DEADLINE_EXCEEDED =
      UiTelemetryTerminalKind._(
          3,
          _omitEnumNames
              ? ''
              : 'UI_TELEMETRY_TERMINAL_KIND_START_DEADLINE_EXCEEDED');
  static const UiTelemetryTerminalKind
      UI_TELEMETRY_TERMINAL_KIND_RUNNING_DEADLINE_EXCEEDED_OUTCOME_UNKNOWN =
      UiTelemetryTerminalKind._(
          4,
          _omitEnumNames
              ? ''
              : 'UI_TELEMETRY_TERMINAL_KIND_RUNNING_DEADLINE_EXCEEDED_OUTCOME_UNKNOWN');
  static const UiTelemetryTerminalKind
      UI_TELEMETRY_TERMINAL_KIND_RUNNING_DEADLINE_UNAVAILABLE_BEFORE_ACTION =
      UiTelemetryTerminalKind._(
          5,
          _omitEnumNames
              ? ''
              : 'UI_TELEMETRY_TERMINAL_KIND_RUNNING_DEADLINE_UNAVAILABLE_BEFORE_ACTION');
  static const UiTelemetryTerminalKind
      UI_TELEMETRY_TERMINAL_KIND_REJECTED_CAPACITY = UiTelemetryTerminalKind._(
          6,
          _omitEnumNames ? '' : 'UI_TELEMETRY_TERMINAL_KIND_REJECTED_CAPACITY');
  static const UiTelemetryTerminalKind
      UI_TELEMETRY_TERMINAL_KIND_REJECTED_DEADLINE_LANE =
      UiTelemetryTerminalKind._(
          7,
          _omitEnumNames
              ? ''
              : 'UI_TELEMETRY_TERMINAL_KIND_REJECTED_DEADLINE_LANE');
  static const UiTelemetryTerminalKind
      UI_TELEMETRY_TERMINAL_KIND_REJECTED_EXECUTION_LANE =
      UiTelemetryTerminalKind._(
          8,
          _omitEnumNames
              ? ''
              : 'UI_TELEMETRY_TERMINAL_KIND_REJECTED_EXECUTION_LANE');
  static const UiTelemetryTerminalKind
      UI_TELEMETRY_TERMINAL_KIND_REJECTED_SYNCHRONOUS_EXECUTION =
      UiTelemetryTerminalKind._(
          9,
          _omitEnumNames
              ? ''
              : 'UI_TELEMETRY_TERMINAL_KIND_REJECTED_SYNCHRONOUS_EXECUTION');
  static const UiTelemetryTerminalKind
      UI_TELEMETRY_TERMINAL_KIND_REJECTED_OWNER_POISONED =
      UiTelemetryTerminalKind._(
          10,
          _omitEnumNames
              ? ''
              : 'UI_TELEMETRY_TERMINAL_KIND_REJECTED_OWNER_POISONED');
  static const UiTelemetryTerminalKind
      UI_TELEMETRY_TERMINAL_KIND_REJECTED_OWNER_CLOSED =
      UiTelemetryTerminalKind._(
          11,
          _omitEnumNames
              ? ''
              : 'UI_TELEMETRY_TERMINAL_KIND_REJECTED_OWNER_CLOSED');
  static const UiTelemetryTerminalKind
      UI_TELEMETRY_TERMINAL_KIND_CLOSED_BEFORE_START =
      UiTelemetryTerminalKind._(
          12,
          _omitEnumNames
              ? ''
              : 'UI_TELEMETRY_TERMINAL_KIND_CLOSED_BEFORE_START');
  static const UiTelemetryTerminalKind
      UI_TELEMETRY_TERMINAL_KIND_CLOSED_OUTCOME_UNKNOWN =
      UiTelemetryTerminalKind._(
          13,
          _omitEnumNames
              ? ''
              : 'UI_TELEMETRY_TERMINAL_KIND_CLOSED_OUTCOME_UNKNOWN');

  static const $core.List<UiTelemetryTerminalKind> values =
      <UiTelemetryTerminalKind>[
    UI_TELEMETRY_TERMINAL_KIND_UNSPECIFIED,
    UI_TELEMETRY_TERMINAL_KIND_SUCCEEDED,
    UI_TELEMETRY_TERMINAL_KIND_ACTION_FAILED,
    UI_TELEMETRY_TERMINAL_KIND_START_DEADLINE_EXCEEDED,
    UI_TELEMETRY_TERMINAL_KIND_RUNNING_DEADLINE_EXCEEDED_OUTCOME_UNKNOWN,
    UI_TELEMETRY_TERMINAL_KIND_RUNNING_DEADLINE_UNAVAILABLE_BEFORE_ACTION,
    UI_TELEMETRY_TERMINAL_KIND_REJECTED_CAPACITY,
    UI_TELEMETRY_TERMINAL_KIND_REJECTED_DEADLINE_LANE,
    UI_TELEMETRY_TERMINAL_KIND_REJECTED_EXECUTION_LANE,
    UI_TELEMETRY_TERMINAL_KIND_REJECTED_SYNCHRONOUS_EXECUTION,
    UI_TELEMETRY_TERMINAL_KIND_REJECTED_OWNER_POISONED,
    UI_TELEMETRY_TERMINAL_KIND_REJECTED_OWNER_CLOSED,
    UI_TELEMETRY_TERMINAL_KIND_CLOSED_BEFORE_START,
    UI_TELEMETRY_TERMINAL_KIND_CLOSED_OUTCOME_UNKNOWN,
  ];

  static final $core.Map<$core.int, UiTelemetryTerminalKind> _byValue =
      $pb.ProtobufEnum.initByValue(values);
  static UiTelemetryTerminalKind? valueOf($core.int value) => _byValue[value];

  const UiTelemetryTerminalKind._(super.v, super.n);
}

class AndroidBatteryOptimizationState extends $pb.ProtobufEnum {
  static const AndroidBatteryOptimizationState
      ANDROID_BATTERY_OPTIMIZATION_STATE_UNSPECIFIED =
      AndroidBatteryOptimizationState._(
          0,
          _omitEnumNames
              ? ''
              : 'ANDROID_BATTERY_OPTIMIZATION_STATE_UNSPECIFIED');
  static const AndroidBatteryOptimizationState
      ANDROID_BATTERY_OPTIMIZATION_STATE_NOT_APPLICABLE =
      AndroidBatteryOptimizationState._(
          1,
          _omitEnumNames
              ? ''
              : 'ANDROID_BATTERY_OPTIMIZATION_STATE_NOT_APPLICABLE');
  static const AndroidBatteryOptimizationState
      ANDROID_BATTERY_OPTIMIZATION_STATE_EXEMPT =
      AndroidBatteryOptimizationState._(
          2, _omitEnumNames ? '' : 'ANDROID_BATTERY_OPTIMIZATION_STATE_EXEMPT');
  static const AndroidBatteryOptimizationState
      ANDROID_BATTERY_OPTIMIZATION_STATE_NOT_EXEMPT =
      AndroidBatteryOptimizationState._(
          3,
          _omitEnumNames
              ? ''
              : 'ANDROID_BATTERY_OPTIMIZATION_STATE_NOT_EXEMPT');

  static const $core.List<AndroidBatteryOptimizationState> values =
      <AndroidBatteryOptimizationState>[
    ANDROID_BATTERY_OPTIMIZATION_STATE_UNSPECIFIED,
    ANDROID_BATTERY_OPTIMIZATION_STATE_NOT_APPLICABLE,
    ANDROID_BATTERY_OPTIMIZATION_STATE_EXEMPT,
    ANDROID_BATTERY_OPTIMIZATION_STATE_NOT_EXEMPT,
  ];

  static final $core.Map<$core.int, AndroidBatteryOptimizationState> _byValue =
      $pb.ProtobufEnum.initByValue(values);
  static AndroidBatteryOptimizationState? valueOf($core.int value) =>
      _byValue[value];

  const AndroidBatteryOptimizationState._(super.v, super.n);
}

class HostDiagnosticSection extends $pb.ProtobufEnum {
  static const HostDiagnosticSection HOST_DIAGNOSTIC_SECTION_UNSPECIFIED =
      HostDiagnosticSection._(
          0, _omitEnumNames ? '' : 'HOST_DIAGNOSTIC_SECTION_UNSPECIFIED');
  static const HostDiagnosticSection HOST_DIAGNOSTIC_SECTION_APPLICATION =
      HostDiagnosticSection._(
          1, _omitEnumNames ? '' : 'HOST_DIAGNOSTIC_SECTION_APPLICATION');
  static const HostDiagnosticSection HOST_DIAGNOSTIC_SECTION_UI =
      HostDiagnosticSection._(
          2, _omitEnumNames ? '' : 'HOST_DIAGNOSTIC_SECTION_UI');
  static const HostDiagnosticSection HOST_DIAGNOSTIC_SECTION_PLATFORM =
      HostDiagnosticSection._(
          3, _omitEnumNames ? '' : 'HOST_DIAGNOSTIC_SECTION_PLATFORM');

  static const $core.List<HostDiagnosticSection> values =
      <HostDiagnosticSection>[
    HOST_DIAGNOSTIC_SECTION_UNSPECIFIED,
    HOST_DIAGNOSTIC_SECTION_APPLICATION,
    HOST_DIAGNOSTIC_SECTION_UI,
    HOST_DIAGNOSTIC_SECTION_PLATFORM,
  ];

  static final $core.Map<$core.int, HostDiagnosticSection> _byValue =
      $pb.ProtobufEnum.initByValue(values);
  static HostDiagnosticSection? valueOf($core.int value) => _byValue[value];

  const HostDiagnosticSection._(super.v, super.n);
}

class ExperienceMode extends $pb.ProtobufEnum {
  static const ExperienceMode EXPERIENCE_MODE_UNSPECIFIED =
      ExperienceMode._(0, _omitEnumNames ? '' : 'EXPERIENCE_MODE_UNSPECIFIED');
  static const ExperienceMode EXPERIENCE_MODE_SIMPLE =
      ExperienceMode._(1, _omitEnumNames ? '' : 'EXPERIENCE_MODE_SIMPLE');
  static const ExperienceMode EXPERIENCE_MODE_ADVANCED =
      ExperienceMode._(2, _omitEnumNames ? '' : 'EXPERIENCE_MODE_ADVANCED');

  static const $core.List<ExperienceMode> values = <ExperienceMode>[
    EXPERIENCE_MODE_UNSPECIFIED,
    EXPERIENCE_MODE_SIMPLE,
    EXPERIENCE_MODE_ADVANCED,
  ];

  static final $core.Map<$core.int, ExperienceMode> _byValue =
      $pb.ProtobufEnum.initByValue(values);
  static ExperienceMode? valueOf($core.int value) => _byValue[value];

  const ExperienceMode._(super.v, super.n);
}

/// HostCommandReceipt uses MutationRef only as a durable idempotency identity.
/// It deliberately has no Core StateVersion: Android platform side effects and
/// Core state commits have different authorities.
class HostCommandPhase extends $pb.ProtobufEnum {
  static const HostCommandPhase HOST_COMMAND_PHASE_UNSPECIFIED =
      HostCommandPhase._(
          0, _omitEnumNames ? '' : 'HOST_COMMAND_PHASE_UNSPECIFIED');
  static const HostCommandPhase HOST_COMMAND_PHASE_PREPARING =
      HostCommandPhase._(
          1, _omitEnumNames ? '' : 'HOST_COMMAND_PHASE_PREPARING');
  static const HostCommandPhase HOST_COMMAND_PHASE_WAITING_EXTERNAL =
      HostCommandPhase._(
          2, _omitEnumNames ? '' : 'HOST_COMMAND_PHASE_WAITING_EXTERNAL');
  static const HostCommandPhase HOST_COMMAND_PHASE_DISPATCHED =
      HostCommandPhase._(
          3, _omitEnumNames ? '' : 'HOST_COMMAND_PHASE_DISPATCHED');
  static const HostCommandPhase HOST_COMMAND_PHASE_SETTLED =
      HostCommandPhase._(4, _omitEnumNames ? '' : 'HOST_COMMAND_PHASE_SETTLED');

  static const $core.List<HostCommandPhase> values = <HostCommandPhase>[
    HOST_COMMAND_PHASE_UNSPECIFIED,
    HOST_COMMAND_PHASE_PREPARING,
    HOST_COMMAND_PHASE_WAITING_EXTERNAL,
    HOST_COMMAND_PHASE_DISPATCHED,
    HOST_COMMAND_PHASE_SETTLED,
  ];

  static final $core.Map<$core.int, HostCommandPhase> _byValue =
      $pb.ProtobufEnum.initByValue(values);
  static HostCommandPhase? valueOf($core.int value) => _byValue[value];

  const HostCommandPhase._(super.v, super.n);
}

class TunnelStopReason extends $pb.ProtobufEnum {
  static const TunnelStopReason TUNNEL_STOP_REASON_UNSPECIFIED =
      TunnelStopReason._(
          0, _omitEnumNames ? '' : 'TUNNEL_STOP_REASON_UNSPECIFIED');
  static const TunnelStopReason TUNNEL_STOP_REASON_USER =
      TunnelStopReason._(1, _omitEnumNames ? '' : 'TUNNEL_STOP_REASON_USER');
  static const TunnelStopReason TUNNEL_STOP_REASON_START_TIMEOUT =
      TunnelStopReason._(
          2, _omitEnumNames ? '' : 'TUNNEL_STOP_REASON_START_TIMEOUT');
  static const TunnelStopReason TUNNEL_STOP_REASON_RECOVERY =
      TunnelStopReason._(
          3, _omitEnumNames ? '' : 'TUNNEL_STOP_REASON_RECOVERY');

  static const $core.List<TunnelStopReason> values = <TunnelStopReason>[
    TUNNEL_STOP_REASON_UNSPECIFIED,
    TUNNEL_STOP_REASON_USER,
    TUNNEL_STOP_REASON_START_TIMEOUT,
    TUNNEL_STOP_REASON_RECOVERY,
  ];

  static final $core.Map<$core.int, TunnelStopReason> _byValue =
      $pb.ProtobufEnum.initByValue(values);
  static TunnelStopReason? valueOf($core.int value) => _byValue[value];

  const TunnelStopReason._(super.v, super.n);
}

/// UiLifecycleState is the closed Flutter application lifecycle vocabulary.
/// Presence is mandatory on telemetry requests so an omitted value cannot be
/// mistaken for an observed lifecycle state.
class UiLifecycleState extends $pb.ProtobufEnum {
  static const UiLifecycleState UI_LIFECYCLE_STATE_UNSPECIFIED =
      UiLifecycleState._(
          0, _omitEnumNames ? '' : 'UI_LIFECYCLE_STATE_UNSPECIFIED');
  static const UiLifecycleState UI_LIFECYCLE_STATE_RESUMED =
      UiLifecycleState._(1, _omitEnumNames ? '' : 'UI_LIFECYCLE_STATE_RESUMED');
  static const UiLifecycleState UI_LIFECYCLE_STATE_INACTIVE =
      UiLifecycleState._(
          2, _omitEnumNames ? '' : 'UI_LIFECYCLE_STATE_INACTIVE');
  static const UiLifecycleState UI_LIFECYCLE_STATE_PAUSED =
      UiLifecycleState._(3, _omitEnumNames ? '' : 'UI_LIFECYCLE_STATE_PAUSED');
  static const UiLifecycleState UI_LIFECYCLE_STATE_DETACHED =
      UiLifecycleState._(
          4, _omitEnumNames ? '' : 'UI_LIFECYCLE_STATE_DETACHED');
  static const UiLifecycleState UI_LIFECYCLE_STATE_HIDDEN =
      UiLifecycleState._(5, _omitEnumNames ? '' : 'UI_LIFECYCLE_STATE_HIDDEN');

  static const $core.List<UiLifecycleState> values = <UiLifecycleState>[
    UI_LIFECYCLE_STATE_UNSPECIFIED,
    UI_LIFECYCLE_STATE_RESUMED,
    UI_LIFECYCLE_STATE_INACTIVE,
    UI_LIFECYCLE_STATE_PAUSED,
    UI_LIFECYCLE_STATE_DETACHED,
    UI_LIFECYCLE_STATE_HIDDEN,
  ];

  static final $core.Map<$core.int, UiLifecycleState> _byValue =
      $pb.ProtobufEnum.initByValue(values);
  static UiLifecycleState? valueOf($core.int value) => _byValue[value];

  const UiLifecycleState._(super.v, super.n);
}

class UiPointerEventKind extends $pb.ProtobufEnum {
  static const UiPointerEventKind UI_POINTER_EVENT_KIND_UNSPECIFIED =
      UiPointerEventKind._(
          0, _omitEnumNames ? '' : 'UI_POINTER_EVENT_KIND_UNSPECIFIED');
  static const UiPointerEventKind UI_POINTER_EVENT_KIND_DOWN =
      UiPointerEventKind._(
          1, _omitEnumNames ? '' : 'UI_POINTER_EVENT_KIND_DOWN');
  static const UiPointerEventKind UI_POINTER_EVENT_KIND_UP =
      UiPointerEventKind._(2, _omitEnumNames ? '' : 'UI_POINTER_EVENT_KIND_UP');
  static const UiPointerEventKind UI_POINTER_EVENT_KIND_CANCEL =
      UiPointerEventKind._(
          3, _omitEnumNames ? '' : 'UI_POINTER_EVENT_KIND_CANCEL');

  static const $core.List<UiPointerEventKind> values = <UiPointerEventKind>[
    UI_POINTER_EVENT_KIND_UNSPECIFIED,
    UI_POINTER_EVENT_KIND_DOWN,
    UI_POINTER_EVENT_KIND_UP,
    UI_POINTER_EVENT_KIND_CANCEL,
  ];

  static final $core.Map<$core.int, UiPointerEventKind> _byValue =
      $pb.ProtobufEnum.initByValue(values);
  static UiPointerEventKind? valueOf($core.int value) => _byValue[value];

  const UiPointerEventKind._(super.v, super.n);
}

class UiTelemetryDisposition extends $pb.ProtobufEnum {
  static const UiTelemetryDisposition UI_TELEMETRY_DISPOSITION_UNSPECIFIED =
      UiTelemetryDisposition._(
          0, _omitEnumNames ? '' : 'UI_TELEMETRY_DISPOSITION_UNSPECIFIED');
  static const UiTelemetryDisposition UI_TELEMETRY_DISPOSITION_ACCEPTED =
      UiTelemetryDisposition._(
          1, _omitEnumNames ? '' : 'UI_TELEMETRY_DISPOSITION_ACCEPTED');
  static const UiTelemetryDisposition UI_TELEMETRY_DISPOSITION_PERSISTED =
      UiTelemetryDisposition._(
          2, _omitEnumNames ? '' : 'UI_TELEMETRY_DISPOSITION_PERSISTED');
  static const UiTelemetryDisposition UI_TELEMETRY_DISPOSITION_COALESCED =
      UiTelemetryDisposition._(
          3, _omitEnumNames ? '' : 'UI_TELEMETRY_DISPOSITION_COALESCED');
  static const UiTelemetryDisposition UI_TELEMETRY_DISPOSITION_ENDED =
      UiTelemetryDisposition._(
          4, _omitEnumNames ? '' : 'UI_TELEMETRY_DISPOSITION_ENDED');
  static const UiTelemetryDisposition UI_TELEMETRY_DISPOSITION_ALREADY_ENDED =
      UiTelemetryDisposition._(
          5, _omitEnumNames ? '' : 'UI_TELEMETRY_DISPOSITION_ALREADY_ENDED');
  static const UiTelemetryDisposition UI_TELEMETRY_DISPOSITION_STALE =
      UiTelemetryDisposition._(
          6, _omitEnumNames ? '' : 'UI_TELEMETRY_DISPOSITION_STALE');
  static const UiTelemetryDisposition UI_TELEMETRY_DISPOSITION_REJECTED_ENDED =
      UiTelemetryDisposition._(
          7, _omitEnumNames ? '' : 'UI_TELEMETRY_DISPOSITION_REJECTED_ENDED');

  static const $core.List<UiTelemetryDisposition> values =
      <UiTelemetryDisposition>[
    UI_TELEMETRY_DISPOSITION_UNSPECIFIED,
    UI_TELEMETRY_DISPOSITION_ACCEPTED,
    UI_TELEMETRY_DISPOSITION_PERSISTED,
    UI_TELEMETRY_DISPOSITION_COALESCED,
    UI_TELEMETRY_DISPOSITION_ENDED,
    UI_TELEMETRY_DISPOSITION_ALREADY_ENDED,
    UI_TELEMETRY_DISPOSITION_STALE,
    UI_TELEMETRY_DISPOSITION_REJECTED_ENDED,
  ];

  static final $core.Map<$core.int, UiTelemetryDisposition> _byValue =
      $pb.ProtobufEnum.initByValue(values);
  static UiTelemetryDisposition? valueOf($core.int value) => _byValue[value];

  const UiTelemetryDisposition._(super.v, super.n);
}

class PathProbeSource extends $pb.ProtobufEnum {
  static const PathProbeSource PATH_PROBE_SOURCE_UNSPECIFIED =
      PathProbeSource._(
          0, _omitEnumNames ? '' : 'PATH_PROBE_SOURCE_UNSPECIFIED');
  static const PathProbeSource PATH_PROBE_SOURCE_REQUEST =
      PathProbeSource._(1, _omitEnumNames ? '' : 'PATH_PROBE_SOURCE_REQUEST');
  static const PathProbeSource PATH_PROBE_SOURCE_AVAILABLE_PATHS =
      PathProbeSource._(
          2, _omitEnumNames ? '' : 'PATH_PROBE_SOURCE_AVAILABLE_PATHS');
  static const PathProbeSource PATH_PROBE_SOURCE_RULE_OVERLAY_FIXED =
      PathProbeSource._(
          3, _omitEnumNames ? '' : 'PATH_PROBE_SOURCE_RULE_OVERLAY_FIXED');
  static const PathProbeSource PATH_PROBE_SOURCE_RULE_OVERLAY =
      PathProbeSource._(
          4, _omitEnumNames ? '' : 'PATH_PROBE_SOURCE_RULE_OVERLAY');
  static const PathProbeSource PATH_PROBE_SOURCE_RUNTIME_POLICY =
      PathProbeSource._(
          5, _omitEnumNames ? '' : 'PATH_PROBE_SOURCE_RUNTIME_POLICY');
  static const PathProbeSource PATH_PROBE_SOURCE_UNAVAILABLE =
      PathProbeSource._(
          6, _omitEnumNames ? '' : 'PATH_PROBE_SOURCE_UNAVAILABLE');

  static const $core.List<PathProbeSource> values = <PathProbeSource>[
    PATH_PROBE_SOURCE_UNSPECIFIED,
    PATH_PROBE_SOURCE_REQUEST,
    PATH_PROBE_SOURCE_AVAILABLE_PATHS,
    PATH_PROBE_SOURCE_RULE_OVERLAY_FIXED,
    PATH_PROBE_SOURCE_RULE_OVERLAY,
    PATH_PROBE_SOURCE_RUNTIME_POLICY,
    PATH_PROBE_SOURCE_UNAVAILABLE,
  ];

  static final $core.Map<$core.int, PathProbeSource> _byValue =
      $pb.ProtobufEnum.initByValue(values);
  static PathProbeSource? valueOf($core.int value) => _byValue[value];

  const PathProbeSource._(super.v, super.n);
}

class PathProbeSampleMode extends $pb.ProtobufEnum {
  static const PathProbeSampleMode PATH_PROBE_SAMPLE_MODE_UNSPECIFIED =
      PathProbeSampleMode._(
          0, _omitEnumNames ? '' : 'PATH_PROBE_SAMPLE_MODE_UNSPECIFIED');
  static const PathProbeSampleMode PATH_PROBE_SAMPLE_MODE_MANUAL =
      PathProbeSampleMode._(
          1, _omitEnumNames ? '' : 'PATH_PROBE_SAMPLE_MODE_MANUAL');
  static const PathProbeSampleMode PATH_PROBE_SAMPLE_MODE_STARTUP_SELF_TEST =
      PathProbeSampleMode._(
          2, _omitEnumNames ? '' : 'PATH_PROBE_SAMPLE_MODE_STARTUP_SELF_TEST');

  static const $core.List<PathProbeSampleMode> values = <PathProbeSampleMode>[
    PATH_PROBE_SAMPLE_MODE_UNSPECIFIED,
    PATH_PROBE_SAMPLE_MODE_MANUAL,
    PATH_PROBE_SAMPLE_MODE_STARTUP_SELF_TEST,
  ];

  static final $core.Map<$core.int, PathProbeSampleMode> _byValue =
      $pb.ProtobufEnum.initByValue(values);
  static PathProbeSampleMode? valueOf($core.int value) => _byValue[value];

  const PathProbeSampleMode._(super.v, super.n);
}

class ActivityRequestState extends $pb.ProtobufEnum {
  static const ActivityRequestState ACTIVITY_REQUEST_STATE_UNSPECIFIED =
      ActivityRequestState._(
          0, _omitEnumNames ? '' : 'ACTIVITY_REQUEST_STATE_UNSPECIFIED');
  static const ActivityRequestState ACTIVITY_REQUEST_STATE_PENDING =
      ActivityRequestState._(
          1, _omitEnumNames ? '' : 'ACTIVITY_REQUEST_STATE_PENDING');
  static const ActivityRequestState ACTIVITY_REQUEST_STATE_COMPLETED =
      ActivityRequestState._(
          2, _omitEnumNames ? '' : 'ACTIVITY_REQUEST_STATE_COMPLETED');
  static const ActivityRequestState ACTIVITY_REQUEST_STATE_CANCELLED =
      ActivityRequestState._(
          3, _omitEnumNames ? '' : 'ACTIVITY_REQUEST_STATE_CANCELLED');
  static const ActivityRequestState ACTIVITY_REQUEST_STATE_EXPIRED =
      ActivityRequestState._(
          4, _omitEnumNames ? '' : 'ACTIVITY_REQUEST_STATE_EXPIRED');
  static const ActivityRequestState ACTIVITY_REQUEST_STATE_FAILED =
      ActivityRequestState._(
          5, _omitEnumNames ? '' : 'ACTIVITY_REQUEST_STATE_FAILED');

  static const $core.List<ActivityRequestState> values = <ActivityRequestState>[
    ACTIVITY_REQUEST_STATE_UNSPECIFIED,
    ACTIVITY_REQUEST_STATE_PENDING,
    ACTIVITY_REQUEST_STATE_COMPLETED,
    ACTIVITY_REQUEST_STATE_CANCELLED,
    ACTIVITY_REQUEST_STATE_EXPIRED,
    ACTIVITY_REQUEST_STATE_FAILED,
  ];

  static final $core.Map<$core.int, ActivityRequestState> _byValue =
      $pb.ProtobufEnum.initByValue(values);
  static ActivityRequestState? valueOf($core.int value) => _byValue[value];

  const ActivityRequestState._(super.v, super.n);
}

class SettingsDestination extends $pb.ProtobufEnum {
  static const SettingsDestination SETTINGS_DESTINATION_UNSPECIFIED =
      SettingsDestination._(
          0, _omitEnumNames ? '' : 'SETTINGS_DESTINATION_UNSPECIFIED');
  static const SettingsDestination SETTINGS_DESTINATION_APPLICATION_DETAILS =
      SettingsDestination._(
          1, _omitEnumNames ? '' : 'SETTINGS_DESTINATION_APPLICATION_DETAILS');
  static const SettingsDestination SETTINGS_DESTINATION_GENERAL =
      SettingsDestination._(
          2, _omitEnumNames ? '' : 'SETTINGS_DESTINATION_GENERAL');
  static const SettingsDestination SETTINGS_DESTINATION_BATTERY_OPTIMIZATION =
      SettingsDestination._(
          3, _omitEnumNames ? '' : 'SETTINGS_DESTINATION_BATTERY_OPTIMIZATION');

  static const $core.List<SettingsDestination> values = <SettingsDestination>[
    SETTINGS_DESTINATION_UNSPECIFIED,
    SETTINGS_DESTINATION_APPLICATION_DETAILS,
    SETTINGS_DESTINATION_GENERAL,
    SETTINGS_DESTINATION_BATTERY_OPTIMIZATION,
  ];

  static final $core.Map<$core.int, SettingsDestination> _byValue =
      $pb.ProtobufEnum.initByValue(values);
  static SettingsDestination? valueOf($core.int value) => _byValue[value];

  const SettingsDestination._(super.v, super.n);
}

/// No host, extension, application identity, payload or free-form error.
/// Never supplies route authority or a speed measurement.
class RuntimeTLSRaceSkip extends $pb.ProtobufEnum {
  static const RuntimeTLSRaceSkip RUNTIME_TLS_RACE_SKIP_UNSPECIFIED =
      RuntimeTLSRaceSkip._(
          0, _omitEnumNames ? '' : 'RUNTIME_TLS_RACE_SKIP_UNSPECIFIED');
  static const RuntimeTLSRaceSkip RUNTIME_TLS_RACE_SKIP_DISABLED =
      RuntimeTLSRaceSkip._(
          1, _omitEnumNames ? '' : 'RUNTIME_TLS_RACE_SKIP_DISABLED');
  static const RuntimeTLSRaceSkip RUNTIME_TLS_RACE_SKIP_NO_STANDBY =
      RuntimeTLSRaceSkip._(
          2, _omitEnumNames ? '' : 'RUNTIME_TLS_RACE_SKIP_NO_STANDBY');
  static const RuntimeTLSRaceSkip RUNTIME_TLS_RACE_SKIP_SERIAL_PLAN =
      RuntimeTLSRaceSkip._(
          3, _omitEnumNames ? '' : 'RUNTIME_TLS_RACE_SKIP_SERIAL_PLAN');
  static const RuntimeTLSRaceSkip RUNTIME_TLS_RACE_SKIP_TRANSFER_ACTIVE =
      RuntimeTLSRaceSkip._(
          4, _omitEnumNames ? '' : 'RUNTIME_TLS_RACE_SKIP_TRANSFER_ACTIVE');
  static const RuntimeTLSRaceSkip RUNTIME_TLS_RACE_SKIP_MEASURED_LEAD =
      RuntimeTLSRaceSkip._(
          5, _omitEnumNames ? '' : 'RUNTIME_TLS_RACE_SKIP_MEASURED_LEAD');
  static const RuntimeTLSRaceSkip RUNTIME_TLS_RACE_SKIP_UNSUPPORTED_PATH =
      RuntimeTLSRaceSkip._(
          6, _omitEnumNames ? '' : 'RUNTIME_TLS_RACE_SKIP_UNSUPPORTED_PATH');
  static const RuntimeTLSRaceSkip RUNTIME_TLS_RACE_SKIP_NON_TLS =
      RuntimeTLSRaceSkip._(
          7, _omitEnumNames ? '' : 'RUNTIME_TLS_RACE_SKIP_NON_TLS');
  static const RuntimeTLSRaceSkip RUNTIME_TLS_RACE_SKIP_INCOMPLETE =
      RuntimeTLSRaceSkip._(
          8, _omitEnumNames ? '' : 'RUNTIME_TLS_RACE_SKIP_INCOMPLETE');
  static const RuntimeTLSRaceSkip RUNTIME_TLS_RACE_SKIP_UNSUPPORTED_HELLO =
      RuntimeTLSRaceSkip._(
          9, _omitEnumNames ? '' : 'RUNTIME_TLS_RACE_SKIP_UNSUPPORTED_HELLO');
  static const RuntimeTLSRaceSkip RUNTIME_TLS_RACE_SKIP_TRAILING_DATA =
      RuntimeTLSRaceSkip._(
          10, _omitEnumNames ? '' : 'RUNTIME_TLS_RACE_SKIP_TRAILING_DATA');
  static const RuntimeTLSRaceSkip RUNTIME_TLS_RACE_SKIP_PRIMARY_READY =
      RuntimeTLSRaceSkip._(
          11, _omitEnumNames ? '' : 'RUNTIME_TLS_RACE_SKIP_PRIMARY_READY');

  static const $core.List<RuntimeTLSRaceSkip> values = <RuntimeTLSRaceSkip>[
    RUNTIME_TLS_RACE_SKIP_UNSPECIFIED,
    RUNTIME_TLS_RACE_SKIP_DISABLED,
    RUNTIME_TLS_RACE_SKIP_NO_STANDBY,
    RUNTIME_TLS_RACE_SKIP_SERIAL_PLAN,
    RUNTIME_TLS_RACE_SKIP_TRANSFER_ACTIVE,
    RUNTIME_TLS_RACE_SKIP_MEASURED_LEAD,
    RUNTIME_TLS_RACE_SKIP_UNSUPPORTED_PATH,
    RUNTIME_TLS_RACE_SKIP_NON_TLS,
    RUNTIME_TLS_RACE_SKIP_INCOMPLETE,
    RUNTIME_TLS_RACE_SKIP_UNSUPPORTED_HELLO,
    RUNTIME_TLS_RACE_SKIP_TRAILING_DATA,
    RUNTIME_TLS_RACE_SKIP_PRIMARY_READY,
  ];

  static final $core.Map<$core.int, RuntimeTLSRaceSkip> _byValue =
      $pb.ProtobufEnum.initByValue(values);
  static RuntimeTLSRaceSkip? valueOf($core.int value) => _byValue[value];

  const RuntimeTLSRaceSkip._(super.v, super.n);
}

const _omitEnumNames = $core.bool.fromEnvironment('protobuf.omit_enum_names');
