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

import 'package:fixnum/fixnum.dart' as $fixnum;
import 'package:protobuf/protobuf.dart' as $pb;

import 'common.pbenum.dart';

export 'package:protobuf/protobuf.dart' show GeneratedMessageGenericExtensions;

export 'common.pbenum.dart';

class TunnelArtifactTunExecutionCapability extends $pb.GeneratedMessage {
  factory TunnelArtifactTunExecutionCapability({
    $core.Iterable<$core.String>? addresses,
    $core.int? mtu,
    TunnelArtifactDNSCaptureMode? dnsCaptureMode,
    $core.Iterable<$core.String>? dnsAddresses,
    $core.bool? autoRoute,
    $core.bool? strictRoute,
    $core.String? stack,
  }) {
    final $result = create();
    if (addresses != null) {
      $result.addresses.addAll(addresses);
    }
    if (mtu != null) {
      $result.mtu = mtu;
    }
    if (dnsCaptureMode != null) {
      $result.dnsCaptureMode = dnsCaptureMode;
    }
    if (dnsAddresses != null) {
      $result.dnsAddresses.addAll(dnsAddresses);
    }
    if (autoRoute != null) {
      $result.autoRoute = autoRoute;
    }
    if (strictRoute != null) {
      $result.strictRoute = strictRoute;
    }
    if (stack != null) {
      $result.stack = stack;
    }
    return $result;
  }
  TunnelArtifactTunExecutionCapability._() : super();
  factory TunnelArtifactTunExecutionCapability.fromBuffer(
          $core.List<$core.int> i,
          [$pb.ExtensionRegistry r = $pb.ExtensionRegistry.EMPTY]) =>
      create()..mergeFromBuffer(i, r);
  factory TunnelArtifactTunExecutionCapability.fromJson($core.String i,
          [$pb.ExtensionRegistry r = $pb.ExtensionRegistry.EMPTY]) =>
      create()..mergeFromJson(i, r);

  static final $pb.BuilderInfo _i = $pb.BuilderInfo(
      _omitMessageNames ? '' : 'TunnelArtifactTunExecutionCapability',
      package: const $pb.PackageName(_omitMessageNames ? '' : 'netpilot.v1'),
      createEmptyInstance: create)
    ..pPS(1, _omitFieldNames ? '' : 'addresses')
    ..a<$core.int>(2, _omitFieldNames ? '' : 'mtu', $pb.PbFieldType.OU3)
    ..e<TunnelArtifactDNSCaptureMode>(
        3, _omitFieldNames ? '' : 'dnsCaptureMode', $pb.PbFieldType.OE,
        defaultOrMaker: TunnelArtifactDNSCaptureMode
            .TUNNEL_ARTIFACT_DNS_CAPTURE_MODE_UNSPECIFIED,
        valueOf: TunnelArtifactDNSCaptureMode.valueOf,
        enumValues: TunnelArtifactDNSCaptureMode.values)
    ..pPS(4, _omitFieldNames ? '' : 'dnsAddresses')
    ..aOB(5, _omitFieldNames ? '' : 'autoRoute')
    ..aOB(6, _omitFieldNames ? '' : 'strictRoute')
    ..aOS(7, _omitFieldNames ? '' : 'stack')
    ..hasRequiredFields = false;

  @$core.Deprecated('Using this can add significant overhead to your binary. '
      'Use [GeneratedMessageGenericExtensions.deepCopy] instead. '
      'Will be removed in next major version')
  TunnelArtifactTunExecutionCapability clone() =>
      TunnelArtifactTunExecutionCapability()..mergeFromMessage(this);
  @$core.Deprecated('Using this can add significant overhead to your binary. '
      'Use [GeneratedMessageGenericExtensions.rebuild] instead. '
      'Will be removed in next major version')
  TunnelArtifactTunExecutionCapability copyWith(
          void Function(TunnelArtifactTunExecutionCapability) updates) =>
      super.copyWith((message) =>
              updates(message as TunnelArtifactTunExecutionCapability))
          as TunnelArtifactTunExecutionCapability;

  $pb.BuilderInfo get info_ => _i;

  @$core.pragma('dart2js:noInline')
  static TunnelArtifactTunExecutionCapability create() =>
      TunnelArtifactTunExecutionCapability._();
  TunnelArtifactTunExecutionCapability createEmptyInstance() => create();
  static $pb.PbList<TunnelArtifactTunExecutionCapability> createRepeated() =>
      $pb.PbList<TunnelArtifactTunExecutionCapability>();
  @$core.pragma('dart2js:noInline')
  static TunnelArtifactTunExecutionCapability getDefault() =>
      _defaultInstance ??= $pb.GeneratedMessage.$_defaultFor<
          TunnelArtifactTunExecutionCapability>(create);
  static TunnelArtifactTunExecutionCapability? _defaultInstance;

  @$pb.TagNumber(1)
  $pb.PbList<$core.String> get addresses => $_getList(0);

  @$pb.TagNumber(2)
  $core.int get mtu => $_getIZ(1);
  @$pb.TagNumber(2)
  set mtu($core.int v) {
    $_setUnsignedInt32(1, v);
  }

  @$pb.TagNumber(2)
  $core.bool hasMtu() => $_has(1);
  @$pb.TagNumber(2)
  void clearMtu() => $_clearField(2);

  @$pb.TagNumber(3)
  TunnelArtifactDNSCaptureMode get dnsCaptureMode => $_getN(2);
  @$pb.TagNumber(3)
  set dnsCaptureMode(TunnelArtifactDNSCaptureMode v) {
    $_setField(3, v);
  }

  @$pb.TagNumber(3)
  $core.bool hasDnsCaptureMode() => $_has(2);
  @$pb.TagNumber(3)
  void clearDnsCaptureMode() => $_clearField(3);

  @$pb.TagNumber(4)
  $pb.PbList<$core.String> get dnsAddresses => $_getList(3);

  @$pb.TagNumber(5)
  $core.bool get autoRoute => $_getBF(4);
  @$pb.TagNumber(5)
  set autoRoute($core.bool v) {
    $_setBool(4, v);
  }

  @$pb.TagNumber(5)
  $core.bool hasAutoRoute() => $_has(4);
  @$pb.TagNumber(5)
  void clearAutoRoute() => $_clearField(5);

  @$pb.TagNumber(6)
  $core.bool get strictRoute => $_getBF(5);
  @$pb.TagNumber(6)
  set strictRoute($core.bool v) {
    $_setBool(5, v);
  }

  @$pb.TagNumber(6)
  $core.bool hasStrictRoute() => $_has(5);
  @$pb.TagNumber(6)
  void clearStrictRoute() => $_clearField(6);

  @$pb.TagNumber(7)
  $core.String get stack => $_getSZ(6);
  @$pb.TagNumber(7)
  set stack($core.String v) {
    $_setString(6, v);
  }

  @$pb.TagNumber(7)
  $core.bool hasStack() => $_has(6);
  @$pb.TagNumber(7)
  void clearStack() => $_clearField(7);
}

/// TunnelArtifactHostExecutionCapability is immutable, Host-authored input to
/// OP109. capability_id/revision identify the Host contract, while every field
/// that shapes artifact bytes remains explicit. Platform is provenance only;
/// Core must not branch on it to synthesize platform defaults.
class TunnelArtifactHostExecutionCapability extends $pb.GeneratedMessage {
  factory TunnelArtifactHostExecutionCapability({
    $core.String? capabilityId,
    $core.int? revision,
    Platform? platform,
    TunnelArtifactIngressMode? ingressMode,
    TunnelArtifactTunExecutionCapability? tun,
    $core.bool? routeAutoDetectInterface,
    TunnelArtifactRuleSetPolicy? ruleSetPolicy,
    TunnelArtifactOwnerRuleResolution? ownerRuleResolution,
  }) {
    final $result = create();
    if (capabilityId != null) {
      $result.capabilityId = capabilityId;
    }
    if (revision != null) {
      $result.revision = revision;
    }
    if (platform != null) {
      $result.platform = platform;
    }
    if (ingressMode != null) {
      $result.ingressMode = ingressMode;
    }
    if (tun != null) {
      $result.tun = tun;
    }
    if (routeAutoDetectInterface != null) {
      $result.routeAutoDetectInterface = routeAutoDetectInterface;
    }
    if (ruleSetPolicy != null) {
      $result.ruleSetPolicy = ruleSetPolicy;
    }
    if (ownerRuleResolution != null) {
      $result.ownerRuleResolution = ownerRuleResolution;
    }
    return $result;
  }
  TunnelArtifactHostExecutionCapability._() : super();
  factory TunnelArtifactHostExecutionCapability.fromBuffer(
          $core.List<$core.int> i,
          [$pb.ExtensionRegistry r = $pb.ExtensionRegistry.EMPTY]) =>
      create()..mergeFromBuffer(i, r);
  factory TunnelArtifactHostExecutionCapability.fromJson($core.String i,
          [$pb.ExtensionRegistry r = $pb.ExtensionRegistry.EMPTY]) =>
      create()..mergeFromJson(i, r);

  static final $pb.BuilderInfo _i = $pb.BuilderInfo(
      _omitMessageNames ? '' : 'TunnelArtifactHostExecutionCapability',
      package: const $pb.PackageName(_omitMessageNames ? '' : 'netpilot.v1'),
      createEmptyInstance: create)
    ..aOS(1, _omitFieldNames ? '' : 'capabilityId')
    ..a<$core.int>(2, _omitFieldNames ? '' : 'revision', $pb.PbFieldType.OU3)
    ..e<Platform>(3, _omitFieldNames ? '' : 'platform', $pb.PbFieldType.OE,
        defaultOrMaker: Platform.PLATFORM_UNSPECIFIED,
        valueOf: Platform.valueOf,
        enumValues: Platform.values)
    ..e<TunnelArtifactIngressMode>(
        4, _omitFieldNames ? '' : 'ingressMode', $pb.PbFieldType.OE,
        defaultOrMaker:
            TunnelArtifactIngressMode.TUNNEL_ARTIFACT_INGRESS_MODE_UNSPECIFIED,
        valueOf: TunnelArtifactIngressMode.valueOf,
        enumValues: TunnelArtifactIngressMode.values)
    ..aOM<TunnelArtifactTunExecutionCapability>(5, _omitFieldNames ? '' : 'tun',
        subBuilder: TunnelArtifactTunExecutionCapability.create)
    ..aOB(6, _omitFieldNames ? '' : 'routeAutoDetectInterface')
    ..e<TunnelArtifactRuleSetPolicy>(
        7, _omitFieldNames ? '' : 'ruleSetPolicy', $pb.PbFieldType.OE,
        defaultOrMaker: TunnelArtifactRuleSetPolicy
            .TUNNEL_ARTIFACT_RULE_SET_POLICY_UNSPECIFIED,
        valueOf: TunnelArtifactRuleSetPolicy.valueOf,
        enumValues: TunnelArtifactRuleSetPolicy.values)
    ..e<TunnelArtifactOwnerRuleResolution>(
        8, _omitFieldNames ? '' : 'ownerRuleResolution', $pb.PbFieldType.OE,
        defaultOrMaker: TunnelArtifactOwnerRuleResolution
            .TUNNEL_ARTIFACT_OWNER_RULE_RESOLUTION_UNSPECIFIED,
        valueOf: TunnelArtifactOwnerRuleResolution.valueOf,
        enumValues: TunnelArtifactOwnerRuleResolution.values)
    ..hasRequiredFields = false;

  @$core.Deprecated('Using this can add significant overhead to your binary. '
      'Use [GeneratedMessageGenericExtensions.deepCopy] instead. '
      'Will be removed in next major version')
  TunnelArtifactHostExecutionCapability clone() =>
      TunnelArtifactHostExecutionCapability()..mergeFromMessage(this);
  @$core.Deprecated('Using this can add significant overhead to your binary. '
      'Use [GeneratedMessageGenericExtensions.rebuild] instead. '
      'Will be removed in next major version')
  TunnelArtifactHostExecutionCapability copyWith(
          void Function(TunnelArtifactHostExecutionCapability) updates) =>
      super.copyWith((message) =>
              updates(message as TunnelArtifactHostExecutionCapability))
          as TunnelArtifactHostExecutionCapability;

  $pb.BuilderInfo get info_ => _i;

  @$core.pragma('dart2js:noInline')
  static TunnelArtifactHostExecutionCapability create() =>
      TunnelArtifactHostExecutionCapability._();
  TunnelArtifactHostExecutionCapability createEmptyInstance() => create();
  static $pb.PbList<TunnelArtifactHostExecutionCapability> createRepeated() =>
      $pb.PbList<TunnelArtifactHostExecutionCapability>();
  @$core.pragma('dart2js:noInline')
  static TunnelArtifactHostExecutionCapability getDefault() =>
      _defaultInstance ??= $pb.GeneratedMessage.$_defaultFor<
          TunnelArtifactHostExecutionCapability>(create);
  static TunnelArtifactHostExecutionCapability? _defaultInstance;

  @$pb.TagNumber(1)
  $core.String get capabilityId => $_getSZ(0);
  @$pb.TagNumber(1)
  set capabilityId($core.String v) {
    $_setString(0, v);
  }

  @$pb.TagNumber(1)
  $core.bool hasCapabilityId() => $_has(0);
  @$pb.TagNumber(1)
  void clearCapabilityId() => $_clearField(1);

  @$pb.TagNumber(2)
  $core.int get revision => $_getIZ(1);
  @$pb.TagNumber(2)
  set revision($core.int v) {
    $_setUnsignedInt32(1, v);
  }

  @$pb.TagNumber(2)
  $core.bool hasRevision() => $_has(1);
  @$pb.TagNumber(2)
  void clearRevision() => $_clearField(2);

  @$pb.TagNumber(3)
  Platform get platform => $_getN(2);
  @$pb.TagNumber(3)
  set platform(Platform v) {
    $_setField(3, v);
  }

  @$pb.TagNumber(3)
  $core.bool hasPlatform() => $_has(2);
  @$pb.TagNumber(3)
  void clearPlatform() => $_clearField(3);

  @$pb.TagNumber(4)
  TunnelArtifactIngressMode get ingressMode => $_getN(3);
  @$pb.TagNumber(4)
  set ingressMode(TunnelArtifactIngressMode v) {
    $_setField(4, v);
  }

  @$pb.TagNumber(4)
  $core.bool hasIngressMode() => $_has(3);
  @$pb.TagNumber(4)
  void clearIngressMode() => $_clearField(4);

  @$pb.TagNumber(5)
  TunnelArtifactTunExecutionCapability get tun => $_getN(4);
  @$pb.TagNumber(5)
  set tun(TunnelArtifactTunExecutionCapability v) {
    $_setField(5, v);
  }

  @$pb.TagNumber(5)
  $core.bool hasTun() => $_has(4);
  @$pb.TagNumber(5)
  void clearTun() => $_clearField(5);
  @$pb.TagNumber(5)
  TunnelArtifactTunExecutionCapability ensureTun() => $_ensure(4);

  @$pb.TagNumber(6)
  $core.bool get routeAutoDetectInterface => $_getBF(5);
  @$pb.TagNumber(6)
  set routeAutoDetectInterface($core.bool v) {
    $_setBool(5, v);
  }

  @$pb.TagNumber(6)
  $core.bool hasRouteAutoDetectInterface() => $_has(5);
  @$pb.TagNumber(6)
  void clearRouteAutoDetectInterface() => $_clearField(6);

  @$pb.TagNumber(7)
  TunnelArtifactRuleSetPolicy get ruleSetPolicy => $_getN(6);
  @$pb.TagNumber(7)
  set ruleSetPolicy(TunnelArtifactRuleSetPolicy v) {
    $_setField(7, v);
  }

  @$pb.TagNumber(7)
  $core.bool hasRuleSetPolicy() => $_has(6);
  @$pb.TagNumber(7)
  void clearRuleSetPolicy() => $_clearField(7);

  @$pb.TagNumber(8)
  TunnelArtifactOwnerRuleResolution get ownerRuleResolution => $_getN(7);
  @$pb.TagNumber(8)
  set ownerRuleResolution(TunnelArtifactOwnerRuleResolution v) {
    $_setField(8, v);
  }

  @$pb.TagNumber(8)
  $core.bool hasOwnerRuleResolution() => $_has(7);
  @$pb.TagNumber(8)
  void clearOwnerRuleResolution() => $_clearField(8);
}

/// MutationRef survives transport retries and identifies exactly one typed
/// mutation payload within the advertised recovery horizon. payload_fingerprint
/// is "sha256:" plus the lowercase SHA-256 of the operation's canonical typed
/// JSON request body. Canonical JSON recursively uses protobuf source field
/// names, includes only present/non-default fields, emits enum symbols and JSON
/// scalar values, preserves list order, sorts object keys lexicographically,
/// uses Go encoding/json string escaping and contains no insignificant space.
/// It must never depend on protobuf wire field ordering.
class MutationRef extends $pb.GeneratedMessage {
  factory MutationRef({
    $core.String? logicalId,
    Operation? operation,
    $core.String? payloadFingerprint,
    $fixnum.Int64? createdUnixMs,
    $fixnum.Int64? expiresUnixMs,
  }) {
    final $result = create();
    if (logicalId != null) {
      $result.logicalId = logicalId;
    }
    if (operation != null) {
      $result.operation = operation;
    }
    if (payloadFingerprint != null) {
      $result.payloadFingerprint = payloadFingerprint;
    }
    if (createdUnixMs != null) {
      $result.createdUnixMs = createdUnixMs;
    }
    if (expiresUnixMs != null) {
      $result.expiresUnixMs = expiresUnixMs;
    }
    return $result;
  }
  MutationRef._() : super();
  factory MutationRef.fromBuffer($core.List<$core.int> i,
          [$pb.ExtensionRegistry r = $pb.ExtensionRegistry.EMPTY]) =>
      create()..mergeFromBuffer(i, r);
  factory MutationRef.fromJson($core.String i,
          [$pb.ExtensionRegistry r = $pb.ExtensionRegistry.EMPTY]) =>
      create()..mergeFromJson(i, r);

  static final $pb.BuilderInfo _i = $pb.BuilderInfo(
      _omitMessageNames ? '' : 'MutationRef',
      package: const $pb.PackageName(_omitMessageNames ? '' : 'netpilot.v1'),
      createEmptyInstance: create)
    ..aOS(1, _omitFieldNames ? '' : 'logicalId')
    ..e<Operation>(2, _omitFieldNames ? '' : 'operation', $pb.PbFieldType.OE,
        defaultOrMaker: Operation.OPERATION_UNSPECIFIED,
        valueOf: Operation.valueOf,
        enumValues: Operation.values)
    ..aOS(3, _omitFieldNames ? '' : 'payloadFingerprint')
    ..aInt64(4, _omitFieldNames ? '' : 'createdUnixMs')
    ..aInt64(5, _omitFieldNames ? '' : 'expiresUnixMs')
    ..hasRequiredFields = false;

  @$core.Deprecated('Using this can add significant overhead to your binary. '
      'Use [GeneratedMessageGenericExtensions.deepCopy] instead. '
      'Will be removed in next major version')
  MutationRef clone() => MutationRef()..mergeFromMessage(this);
  @$core.Deprecated('Using this can add significant overhead to your binary. '
      'Use [GeneratedMessageGenericExtensions.rebuild] instead. '
      'Will be removed in next major version')
  MutationRef copyWith(void Function(MutationRef) updates) =>
      super.copyWith((message) => updates(message as MutationRef))
          as MutationRef;

  $pb.BuilderInfo get info_ => _i;

  @$core.pragma('dart2js:noInline')
  static MutationRef create() => MutationRef._();
  MutationRef createEmptyInstance() => create();
  static $pb.PbList<MutationRef> createRepeated() => $pb.PbList<MutationRef>();
  @$core.pragma('dart2js:noInline')
  static MutationRef getDefault() => _defaultInstance ??=
      $pb.GeneratedMessage.$_defaultFor<MutationRef>(create);
  static MutationRef? _defaultInstance;

  @$pb.TagNumber(1)
  $core.String get logicalId => $_getSZ(0);
  @$pb.TagNumber(1)
  set logicalId($core.String v) {
    $_setString(0, v);
  }

  @$pb.TagNumber(1)
  $core.bool hasLogicalId() => $_has(0);
  @$pb.TagNumber(1)
  void clearLogicalId() => $_clearField(1);

  @$pb.TagNumber(2)
  Operation get operation => $_getN(1);
  @$pb.TagNumber(2)
  set operation(Operation v) {
    $_setField(2, v);
  }

  @$pb.TagNumber(2)
  $core.bool hasOperation() => $_has(1);
  @$pb.TagNumber(2)
  void clearOperation() => $_clearField(2);

  @$pb.TagNumber(3)
  $core.String get payloadFingerprint => $_getSZ(2);
  @$pb.TagNumber(3)
  set payloadFingerprint($core.String v) {
    $_setString(2, v);
  }

  @$pb.TagNumber(3)
  $core.bool hasPayloadFingerprint() => $_has(2);
  @$pb.TagNumber(3)
  void clearPayloadFingerprint() => $_clearField(3);

  @$pb.TagNumber(4)
  $fixnum.Int64 get createdUnixMs => $_getI64(3);
  @$pb.TagNumber(4)
  set createdUnixMs($fixnum.Int64 v) {
    $_setInt64(3, v);
  }

  @$pb.TagNumber(4)
  $core.bool hasCreatedUnixMs() => $_has(3);
  @$pb.TagNumber(4)
  void clearCreatedUnixMs() => $_clearField(4);

  @$pb.TagNumber(5)
  $fixnum.Int64 get expiresUnixMs => $_getI64(4);
  @$pb.TagNumber(5)
  set expiresUnixMs($fixnum.Int64 v) {
    $_setInt64(4, v);
  }

  @$pb.TagNumber(5)
  $core.bool hasExpiresUnixMs() => $_has(4);
  @$pb.TagNumber(5)
  void clearExpiresUnixMs() => $_clearField(5);
}

/// StateVersion is the durable identity of one Core snapshot. generation is
/// ordered only inside the same lineage. Restoring an older backup always
/// creates a new lineage, so a reused numeric generation cannot prove that an
/// earlier mutation is still present.
class StateVersion extends $pb.GeneratedMessage {
  factory StateVersion({
    $core.String? lineage,
    $fixnum.Int64? generation,
  }) {
    final $result = create();
    if (lineage != null) {
      $result.lineage = lineage;
    }
    if (generation != null) {
      $result.generation = generation;
    }
    return $result;
  }
  StateVersion._() : super();
  factory StateVersion.fromBuffer($core.List<$core.int> i,
          [$pb.ExtensionRegistry r = $pb.ExtensionRegistry.EMPTY]) =>
      create()..mergeFromBuffer(i, r);
  factory StateVersion.fromJson($core.String i,
          [$pb.ExtensionRegistry r = $pb.ExtensionRegistry.EMPTY]) =>
      create()..mergeFromJson(i, r);

  static final $pb.BuilderInfo _i = $pb.BuilderInfo(
      _omitMessageNames ? '' : 'StateVersion',
      package: const $pb.PackageName(_omitMessageNames ? '' : 'netpilot.v1'),
      createEmptyInstance: create)
    ..aOS(1, _omitFieldNames ? '' : 'lineage')
    ..a<$fixnum.Int64>(
        2, _omitFieldNames ? '' : 'generation', $pb.PbFieldType.OU6,
        defaultOrMaker: $fixnum.Int64.ZERO)
    ..hasRequiredFields = false;

  @$core.Deprecated('Using this can add significant overhead to your binary. '
      'Use [GeneratedMessageGenericExtensions.deepCopy] instead. '
      'Will be removed in next major version')
  StateVersion clone() => StateVersion()..mergeFromMessage(this);
  @$core.Deprecated('Using this can add significant overhead to your binary. '
      'Use [GeneratedMessageGenericExtensions.rebuild] instead. '
      'Will be removed in next major version')
  StateVersion copyWith(void Function(StateVersion) updates) =>
      super.copyWith((message) => updates(message as StateVersion))
          as StateVersion;

  $pb.BuilderInfo get info_ => _i;

  @$core.pragma('dart2js:noInline')
  static StateVersion create() => StateVersion._();
  StateVersion createEmptyInstance() => create();
  static $pb.PbList<StateVersion> createRepeated() =>
      $pb.PbList<StateVersion>();
  @$core.pragma('dart2js:noInline')
  static StateVersion getDefault() => _defaultInstance ??=
      $pb.GeneratedMessage.$_defaultFor<StateVersion>(create);
  static StateVersion? _defaultInstance;

  @$pb.TagNumber(1)
  $core.String get lineage => $_getSZ(0);
  @$pb.TagNumber(1)
  set lineage($core.String v) {
    $_setString(0, v);
  }

  @$pb.TagNumber(1)
  $core.bool hasLineage() => $_has(0);
  @$pb.TagNumber(1)
  void clearLineage() => $_clearField(1);

  @$pb.TagNumber(2)
  $fixnum.Int64 get generation => $_getI64(1);
  @$pb.TagNumber(2)
  set generation($fixnum.Int64 v) {
    $_setInt64(1, v);
  }

  @$pb.TagNumber(2)
  $core.bool hasGeneration() => $_has(1);
  @$pb.TagNumber(2)
  void clearGeneration() => $_clearField(2);
}

class MutationReceipt extends $pb.GeneratedMessage {
  factory MutationReceipt({
    MutationRef? ref,
    MutationState? state,
    StateVersion? stateVersion,
    $fixnum.Int64? terminalUnixMs,
  }) {
    final $result = create();
    if (ref != null) {
      $result.ref = ref;
    }
    if (state != null) {
      $result.state = state;
    }
    if (stateVersion != null) {
      $result.stateVersion = stateVersion;
    }
    if (terminalUnixMs != null) {
      $result.terminalUnixMs = terminalUnixMs;
    }
    return $result;
  }
  MutationReceipt._() : super();
  factory MutationReceipt.fromBuffer($core.List<$core.int> i,
          [$pb.ExtensionRegistry r = $pb.ExtensionRegistry.EMPTY]) =>
      create()..mergeFromBuffer(i, r);
  factory MutationReceipt.fromJson($core.String i,
          [$pb.ExtensionRegistry r = $pb.ExtensionRegistry.EMPTY]) =>
      create()..mergeFromJson(i, r);

  static final $pb.BuilderInfo _i = $pb.BuilderInfo(
      _omitMessageNames ? '' : 'MutationReceipt',
      package: const $pb.PackageName(_omitMessageNames ? '' : 'netpilot.v1'),
      createEmptyInstance: create)
    ..aOM<MutationRef>(1, _omitFieldNames ? '' : 'ref',
        subBuilder: MutationRef.create)
    ..e<MutationState>(2, _omitFieldNames ? '' : 'state', $pb.PbFieldType.OE,
        defaultOrMaker: MutationState.MUTATION_STATE_UNSPECIFIED,
        valueOf: MutationState.valueOf,
        enumValues: MutationState.values)
    ..aOM<StateVersion>(3, _omitFieldNames ? '' : 'stateVersion',
        subBuilder: StateVersion.create)
    ..aInt64(4, _omitFieldNames ? '' : 'terminalUnixMs')
    ..hasRequiredFields = false;

  @$core.Deprecated('Using this can add significant overhead to your binary. '
      'Use [GeneratedMessageGenericExtensions.deepCopy] instead. '
      'Will be removed in next major version')
  MutationReceipt clone() => MutationReceipt()..mergeFromMessage(this);
  @$core.Deprecated('Using this can add significant overhead to your binary. '
      'Use [GeneratedMessageGenericExtensions.rebuild] instead. '
      'Will be removed in next major version')
  MutationReceipt copyWith(void Function(MutationReceipt) updates) =>
      super.copyWith((message) => updates(message as MutationReceipt))
          as MutationReceipt;

  $pb.BuilderInfo get info_ => _i;

  @$core.pragma('dart2js:noInline')
  static MutationReceipt create() => MutationReceipt._();
  MutationReceipt createEmptyInstance() => create();
  static $pb.PbList<MutationReceipt> createRepeated() =>
      $pb.PbList<MutationReceipt>();
  @$core.pragma('dart2js:noInline')
  static MutationReceipt getDefault() => _defaultInstance ??=
      $pb.GeneratedMessage.$_defaultFor<MutationReceipt>(create);
  static MutationReceipt? _defaultInstance;

  @$pb.TagNumber(1)
  MutationRef get ref => $_getN(0);
  @$pb.TagNumber(1)
  set ref(MutationRef v) {
    $_setField(1, v);
  }

  @$pb.TagNumber(1)
  $core.bool hasRef() => $_has(0);
  @$pb.TagNumber(1)
  void clearRef() => $_clearField(1);
  @$pb.TagNumber(1)
  MutationRef ensureRef() => $_ensure(0);

  @$pb.TagNumber(2)
  MutationState get state => $_getN(1);
  @$pb.TagNumber(2)
  set state(MutationState v) {
    $_setField(2, v);
  }

  @$pb.TagNumber(2)
  $core.bool hasState() => $_has(1);
  @$pb.TagNumber(2)
  void clearState() => $_clearField(2);

  @$pb.TagNumber(3)
  StateVersion get stateVersion => $_getN(2);
  @$pb.TagNumber(3)
  set stateVersion(StateVersion v) {
    $_setField(3, v);
  }

  @$pb.TagNumber(3)
  $core.bool hasStateVersion() => $_has(2);
  @$pb.TagNumber(3)
  void clearStateVersion() => $_clearField(3);
  @$pb.TagNumber(3)
  StateVersion ensureStateVersion() => $_ensure(2);

  @$pb.TagNumber(4)
  $fixnum.Int64 get terminalUnixMs => $_getI64(3);
  @$pb.TagNumber(4)
  set terminalUnixMs($fixnum.Int64 v) {
    $_setInt64(3, v);
  }

  @$pb.TagNumber(4)
  $core.bool hasTerminalUnixMs() => $_has(3);
  @$pb.TagNumber(4)
  void clearTerminalUnixMs() => $_clearField(4);
}

class FieldViolation extends $pb.GeneratedMessage {
  factory FieldViolation({
    $core.String? field_1,
    $core.String? description,
  }) {
    final $result = create();
    if (field_1 != null) {
      $result.field_1 = field_1;
    }
    if (description != null) {
      $result.description = description;
    }
    return $result;
  }
  FieldViolation._() : super();
  factory FieldViolation.fromBuffer($core.List<$core.int> i,
          [$pb.ExtensionRegistry r = $pb.ExtensionRegistry.EMPTY]) =>
      create()..mergeFromBuffer(i, r);
  factory FieldViolation.fromJson($core.String i,
          [$pb.ExtensionRegistry r = $pb.ExtensionRegistry.EMPTY]) =>
      create()..mergeFromJson(i, r);

  static final $pb.BuilderInfo _i = $pb.BuilderInfo(
      _omitMessageNames ? '' : 'FieldViolation',
      package: const $pb.PackageName(_omitMessageNames ? '' : 'netpilot.v1'),
      createEmptyInstance: create)
    ..aOS(1, _omitFieldNames ? '' : 'field')
    ..aOS(2, _omitFieldNames ? '' : 'description')
    ..hasRequiredFields = false;

  @$core.Deprecated('Using this can add significant overhead to your binary. '
      'Use [GeneratedMessageGenericExtensions.deepCopy] instead. '
      'Will be removed in next major version')
  FieldViolation clone() => FieldViolation()..mergeFromMessage(this);
  @$core.Deprecated('Using this can add significant overhead to your binary. '
      'Use [GeneratedMessageGenericExtensions.rebuild] instead. '
      'Will be removed in next major version')
  FieldViolation copyWith(void Function(FieldViolation) updates) =>
      super.copyWith((message) => updates(message as FieldViolation))
          as FieldViolation;

  $pb.BuilderInfo get info_ => _i;

  @$core.pragma('dart2js:noInline')
  static FieldViolation create() => FieldViolation._();
  FieldViolation createEmptyInstance() => create();
  static $pb.PbList<FieldViolation> createRepeated() =>
      $pb.PbList<FieldViolation>();
  @$core.pragma('dart2js:noInline')
  static FieldViolation getDefault() => _defaultInstance ??=
      $pb.GeneratedMessage.$_defaultFor<FieldViolation>(create);
  static FieldViolation? _defaultInstance;

  /// field is a protobuf field path rooted at the operation request.
  @$pb.TagNumber(1)
  $core.String get field_1 => $_getSZ(0);
  @$pb.TagNumber(1)
  set field_1($core.String v) {
    $_setString(0, v);
  }

  @$pb.TagNumber(1)
  $core.bool hasField_1() => $_has(0);
  @$pb.TagNumber(1)
  void clearField_1() => $_clearField(1);

  @$pb.TagNumber(2)
  $core.String get description => $_getSZ(1);
  @$pb.TagNumber(2)
  set description($core.String v) {
    $_setString(1, v);
  }

  @$pb.TagNumber(2)
  $core.bool hasDescription() => $_has(1);
  @$pb.TagNumber(2)
  void clearDescription() => $_clearField(2);
}

class StructuredError extends $pb.GeneratedMessage {
  factory StructuredError({
    ErrorCode? code,
    ErrorOrigin? origin,
    $core.String? message,
    $core.bool? retryable,
    $core.Iterable<FieldViolation>? fieldViolations,
    $core.Iterable<$core.MapEntry<$core.String, $core.String>>? metadata,
  }) {
    final $result = create();
    if (code != null) {
      $result.code = code;
    }
    if (origin != null) {
      $result.origin = origin;
    }
    if (message != null) {
      $result.message = message;
    }
    if (retryable != null) {
      $result.retryable = retryable;
    }
    if (fieldViolations != null) {
      $result.fieldViolations.addAll(fieldViolations);
    }
    if (metadata != null) {
      $result.metadata.addEntries(metadata);
    }
    return $result;
  }
  StructuredError._() : super();
  factory StructuredError.fromBuffer($core.List<$core.int> i,
          [$pb.ExtensionRegistry r = $pb.ExtensionRegistry.EMPTY]) =>
      create()..mergeFromBuffer(i, r);
  factory StructuredError.fromJson($core.String i,
          [$pb.ExtensionRegistry r = $pb.ExtensionRegistry.EMPTY]) =>
      create()..mergeFromJson(i, r);

  static final $pb.BuilderInfo _i = $pb.BuilderInfo(
      _omitMessageNames ? '' : 'StructuredError',
      package: const $pb.PackageName(_omitMessageNames ? '' : 'netpilot.v1'),
      createEmptyInstance: create)
    ..e<ErrorCode>(1, _omitFieldNames ? '' : 'code', $pb.PbFieldType.OE,
        defaultOrMaker: ErrorCode.ERROR_CODE_UNSPECIFIED,
        valueOf: ErrorCode.valueOf,
        enumValues: ErrorCode.values)
    ..e<ErrorOrigin>(2, _omitFieldNames ? '' : 'origin', $pb.PbFieldType.OE,
        defaultOrMaker: ErrorOrigin.ERROR_ORIGIN_UNSPECIFIED,
        valueOf: ErrorOrigin.valueOf,
        enumValues: ErrorOrigin.values)
    ..aOS(3, _omitFieldNames ? '' : 'message')
    ..aOB(4, _omitFieldNames ? '' : 'retryable')
    ..pc<FieldViolation>(
        5, _omitFieldNames ? '' : 'fieldViolations', $pb.PbFieldType.PM,
        subBuilder: FieldViolation.create)
    ..m<$core.String, $core.String>(6, _omitFieldNames ? '' : 'metadata',
        entryClassName: 'StructuredError.MetadataEntry',
        keyFieldType: $pb.PbFieldType.OS,
        valueFieldType: $pb.PbFieldType.OS,
        packageName: const $pb.PackageName('netpilot.v1'))
    ..hasRequiredFields = false;

  @$core.Deprecated('Using this can add significant overhead to your binary. '
      'Use [GeneratedMessageGenericExtensions.deepCopy] instead. '
      'Will be removed in next major version')
  StructuredError clone() => StructuredError()..mergeFromMessage(this);
  @$core.Deprecated('Using this can add significant overhead to your binary. '
      'Use [GeneratedMessageGenericExtensions.rebuild] instead. '
      'Will be removed in next major version')
  StructuredError copyWith(void Function(StructuredError) updates) =>
      super.copyWith((message) => updates(message as StructuredError))
          as StructuredError;

  $pb.BuilderInfo get info_ => _i;

  @$core.pragma('dart2js:noInline')
  static StructuredError create() => StructuredError._();
  StructuredError createEmptyInstance() => create();
  static $pb.PbList<StructuredError> createRepeated() =>
      $pb.PbList<StructuredError>();
  @$core.pragma('dart2js:noInline')
  static StructuredError getDefault() => _defaultInstance ??=
      $pb.GeneratedMessage.$_defaultFor<StructuredError>(create);
  static StructuredError? _defaultInstance;

  @$pb.TagNumber(1)
  ErrorCode get code => $_getN(0);
  @$pb.TagNumber(1)
  set code(ErrorCode v) {
    $_setField(1, v);
  }

  @$pb.TagNumber(1)
  $core.bool hasCode() => $_has(0);
  @$pb.TagNumber(1)
  void clearCode() => $_clearField(1);

  @$pb.TagNumber(2)
  ErrorOrigin get origin => $_getN(1);
  @$pb.TagNumber(2)
  set origin(ErrorOrigin v) {
    $_setField(2, v);
  }

  @$pb.TagNumber(2)
  $core.bool hasOrigin() => $_has(1);
  @$pb.TagNumber(2)
  void clearOrigin() => $_clearField(2);

  /// message must already be redacted at its origin.
  @$pb.TagNumber(3)
  $core.String get message => $_getSZ(2);
  @$pb.TagNumber(3)
  set message($core.String v) {
    $_setString(2, v);
  }

  @$pb.TagNumber(3)
  $core.bool hasMessage() => $_has(2);
  @$pb.TagNumber(3)
  void clearMessage() => $_clearField(3);

  @$pb.TagNumber(4)
  $core.bool get retryable => $_getBF(3);
  @$pb.TagNumber(4)
  set retryable($core.bool v) {
    $_setBool(3, v);
  }

  @$pb.TagNumber(4)
  $core.bool hasRetryable() => $_has(3);
  @$pb.TagNumber(4)
  void clearRetryable() => $_clearField(4);

  @$pb.TagNumber(5)
  $pb.PbList<FieldViolation> get fieldViolations => $_getList(4);

  @$pb.TagNumber(6)
  $pb.PbMap<$core.String, $core.String> get metadata => $_getMap(5);
}

/// TraceContext carries the W3C Trace Context accepted by the transport.
/// traceparent must use the canonical version-00 form with lowercase hexadecimal
/// identifiers and non-zero trace/span identifiers. tracestate, when present,
/// must satisfy the W3C member grammar and limits (at most 32 members and 512
/// ASCII characters). A malformed context must be rejected, never ignored.
class TraceContext extends $pb.GeneratedMessage {
  factory TraceContext({
    $core.String? traceparent,
    $core.String? tracestate,
  }) {
    final $result = create();
    if (traceparent != null) {
      $result.traceparent = traceparent;
    }
    if (tracestate != null) {
      $result.tracestate = tracestate;
    }
    return $result;
  }
  TraceContext._() : super();
  factory TraceContext.fromBuffer($core.List<$core.int> i,
          [$pb.ExtensionRegistry r = $pb.ExtensionRegistry.EMPTY]) =>
      create()..mergeFromBuffer(i, r);
  factory TraceContext.fromJson($core.String i,
          [$pb.ExtensionRegistry r = $pb.ExtensionRegistry.EMPTY]) =>
      create()..mergeFromJson(i, r);

  static final $pb.BuilderInfo _i = $pb.BuilderInfo(
      _omitMessageNames ? '' : 'TraceContext',
      package: const $pb.PackageName(_omitMessageNames ? '' : 'netpilot.v1'),
      createEmptyInstance: create)
    ..aOS(1, _omitFieldNames ? '' : 'traceparent')
    ..aOS(2, _omitFieldNames ? '' : 'tracestate')
    ..hasRequiredFields = false;

  @$core.Deprecated('Using this can add significant overhead to your binary. '
      'Use [GeneratedMessageGenericExtensions.deepCopy] instead. '
      'Will be removed in next major version')
  TraceContext clone() => TraceContext()..mergeFromMessage(this);
  @$core.Deprecated('Using this can add significant overhead to your binary. '
      'Use [GeneratedMessageGenericExtensions.rebuild] instead. '
      'Will be removed in next major version')
  TraceContext copyWith(void Function(TraceContext) updates) =>
      super.copyWith((message) => updates(message as TraceContext))
          as TraceContext;

  $pb.BuilderInfo get info_ => _i;

  @$core.pragma('dart2js:noInline')
  static TraceContext create() => TraceContext._();
  TraceContext createEmptyInstance() => create();
  static $pb.PbList<TraceContext> createRepeated() =>
      $pb.PbList<TraceContext>();
  @$core.pragma('dart2js:noInline')
  static TraceContext getDefault() => _defaultInstance ??=
      $pb.GeneratedMessage.$_defaultFor<TraceContext>(create);
  static TraceContext? _defaultInstance;

  @$pb.TagNumber(1)
  $core.String get traceparent => $_getSZ(0);
  @$pb.TagNumber(1)
  set traceparent($core.String v) {
    $_setString(0, v);
  }

  @$pb.TagNumber(1)
  $core.bool hasTraceparent() => $_has(0);
  @$pb.TagNumber(1)
  void clearTraceparent() => $_clearField(1);

  @$pb.TagNumber(2)
  $core.String get tracestate => $_getSZ(1);
  @$pb.TagNumber(2)
  set tracestate($core.String v) {
    $_setString(1, v);
  }

  @$pb.TagNumber(2)
  $core.bool hasTracestate() => $_has(1);
  @$pb.TagNumber(2)
  void clearTracestate() => $_clearField(2);
}

class TransportLimits extends $pb.GeneratedMessage {
  factory TransportLimits({
    $core.int? maxRequestBytes,
    $core.int? maxResponseBytes,
    $core.int? maxInFlightRequests,
    $core.int? defaultDeadlineMs,
  }) {
    final $result = create();
    if (maxRequestBytes != null) {
      $result.maxRequestBytes = maxRequestBytes;
    }
    if (maxResponseBytes != null) {
      $result.maxResponseBytes = maxResponseBytes;
    }
    if (maxInFlightRequests != null) {
      $result.maxInFlightRequests = maxInFlightRequests;
    }
    if (defaultDeadlineMs != null) {
      $result.defaultDeadlineMs = defaultDeadlineMs;
    }
    return $result;
  }
  TransportLimits._() : super();
  factory TransportLimits.fromBuffer($core.List<$core.int> i,
          [$pb.ExtensionRegistry r = $pb.ExtensionRegistry.EMPTY]) =>
      create()..mergeFromBuffer(i, r);
  factory TransportLimits.fromJson($core.String i,
          [$pb.ExtensionRegistry r = $pb.ExtensionRegistry.EMPTY]) =>
      create()..mergeFromJson(i, r);

  static final $pb.BuilderInfo _i = $pb.BuilderInfo(
      _omitMessageNames ? '' : 'TransportLimits',
      package: const $pb.PackageName(_omitMessageNames ? '' : 'netpilot.v1'),
      createEmptyInstance: create)
    ..a<$core.int>(
        1, _omitFieldNames ? '' : 'maxRequestBytes', $pb.PbFieldType.OU3)
    ..a<$core.int>(
        2, _omitFieldNames ? '' : 'maxResponseBytes', $pb.PbFieldType.OU3)
    ..a<$core.int>(
        3, _omitFieldNames ? '' : 'maxInFlightRequests', $pb.PbFieldType.OU3)
    ..a<$core.int>(
        4, _omitFieldNames ? '' : 'defaultDeadlineMs', $pb.PbFieldType.OU3)
    ..hasRequiredFields = false;

  @$core.Deprecated('Using this can add significant overhead to your binary. '
      'Use [GeneratedMessageGenericExtensions.deepCopy] instead. '
      'Will be removed in next major version')
  TransportLimits clone() => TransportLimits()..mergeFromMessage(this);
  @$core.Deprecated('Using this can add significant overhead to your binary. '
      'Use [GeneratedMessageGenericExtensions.rebuild] instead. '
      'Will be removed in next major version')
  TransportLimits copyWith(void Function(TransportLimits) updates) =>
      super.copyWith((message) => updates(message as TransportLimits))
          as TransportLimits;

  $pb.BuilderInfo get info_ => _i;

  @$core.pragma('dart2js:noInline')
  static TransportLimits create() => TransportLimits._();
  TransportLimits createEmptyInstance() => create();
  static $pb.PbList<TransportLimits> createRepeated() =>
      $pb.PbList<TransportLimits>();
  @$core.pragma('dart2js:noInline')
  static TransportLimits getDefault() => _defaultInstance ??=
      $pb.GeneratedMessage.$_defaultFor<TransportLimits>(create);
  static TransportLimits? _defaultInstance;

  @$pb.TagNumber(1)
  $core.int get maxRequestBytes => $_getIZ(0);
  @$pb.TagNumber(1)
  set maxRequestBytes($core.int v) {
    $_setUnsignedInt32(0, v);
  }

  @$pb.TagNumber(1)
  $core.bool hasMaxRequestBytes() => $_has(0);
  @$pb.TagNumber(1)
  void clearMaxRequestBytes() => $_clearField(1);

  @$pb.TagNumber(2)
  $core.int get maxResponseBytes => $_getIZ(1);
  @$pb.TagNumber(2)
  set maxResponseBytes($core.int v) {
    $_setUnsignedInt32(1, v);
  }

  @$pb.TagNumber(2)
  $core.bool hasMaxResponseBytes() => $_has(1);
  @$pb.TagNumber(2)
  void clearMaxResponseBytes() => $_clearField(2);

  @$pb.TagNumber(3)
  $core.int get maxInFlightRequests => $_getIZ(2);
  @$pb.TagNumber(3)
  set maxInFlightRequests($core.int v) {
    $_setUnsignedInt32(2, v);
  }

  @$pb.TagNumber(3)
  $core.bool hasMaxInFlightRequests() => $_has(2);
  @$pb.TagNumber(3)
  void clearMaxInFlightRequests() => $_clearField(3);

  @$pb.TagNumber(4)
  $core.int get defaultDeadlineMs => $_getIZ(3);
  @$pb.TagNumber(4)
  set defaultDeadlineMs($core.int v) {
    $_setUnsignedInt32(3, v);
  }

  @$pb.TagNumber(4)
  $core.bool hasDefaultDeadlineMs() => $_has(3);
  @$pb.TagNumber(4)
  void clearDefaultDeadlineMs() => $_clearField(4);
}

class OperationCapability extends $pb.GeneratedMessage {
  factory OperationCapability({
    Operation? operation,
    OperationOwner? owner,
    $core.bool? enabled,
    $core.bool? cancellable,
    $core.bool? mutationRefRequired,
    $core.int? maxRequestBytes,
    $core.int? maxResponseBytes,
    TunnelArtifactHostExecutionCapability?
        tunnelArtifactHostExecutionCapability,
  }) {
    final $result = create();
    if (operation != null) {
      $result.operation = operation;
    }
    if (owner != null) {
      $result.owner = owner;
    }
    if (enabled != null) {
      $result.enabled = enabled;
    }
    if (cancellable != null) {
      $result.cancellable = cancellable;
    }
    if (mutationRefRequired != null) {
      $result.mutationRefRequired = mutationRefRequired;
    }
    if (maxRequestBytes != null) {
      $result.maxRequestBytes = maxRequestBytes;
    }
    if (maxResponseBytes != null) {
      $result.maxResponseBytes = maxResponseBytes;
    }
    if (tunnelArtifactHostExecutionCapability != null) {
      $result.tunnelArtifactHostExecutionCapability =
          tunnelArtifactHostExecutionCapability;
    }
    return $result;
  }
  OperationCapability._() : super();
  factory OperationCapability.fromBuffer($core.List<$core.int> i,
          [$pb.ExtensionRegistry r = $pb.ExtensionRegistry.EMPTY]) =>
      create()..mergeFromBuffer(i, r);
  factory OperationCapability.fromJson($core.String i,
          [$pb.ExtensionRegistry r = $pb.ExtensionRegistry.EMPTY]) =>
      create()..mergeFromJson(i, r);

  static final $pb.BuilderInfo _i = $pb.BuilderInfo(
      _omitMessageNames ? '' : 'OperationCapability',
      package: const $pb.PackageName(_omitMessageNames ? '' : 'netpilot.v1'),
      createEmptyInstance: create)
    ..e<Operation>(1, _omitFieldNames ? '' : 'operation', $pb.PbFieldType.OE,
        defaultOrMaker: Operation.OPERATION_UNSPECIFIED,
        valueOf: Operation.valueOf,
        enumValues: Operation.values)
    ..e<OperationOwner>(2, _omitFieldNames ? '' : 'owner', $pb.PbFieldType.OE,
        defaultOrMaker: OperationOwner.OPERATION_OWNER_UNSPECIFIED,
        valueOf: OperationOwner.valueOf,
        enumValues: OperationOwner.values)
    ..aOB(3, _omitFieldNames ? '' : 'enabled')
    ..aOB(4, _omitFieldNames ? '' : 'cancellable')
    ..aOB(5, _omitFieldNames ? '' : 'mutationRefRequired')
    ..a<$core.int>(
        6, _omitFieldNames ? '' : 'maxRequestBytes', $pb.PbFieldType.OU3)
    ..a<$core.int>(
        7, _omitFieldNames ? '' : 'maxResponseBytes', $pb.PbFieldType.OU3)
    ..aOM<TunnelArtifactHostExecutionCapability>(
        8, _omitFieldNames ? '' : 'tunnelArtifactHostExecutionCapability',
        subBuilder: TunnelArtifactHostExecutionCapability.create)
    ..hasRequiredFields = false;

  @$core.Deprecated('Using this can add significant overhead to your binary. '
      'Use [GeneratedMessageGenericExtensions.deepCopy] instead. '
      'Will be removed in next major version')
  OperationCapability clone() => OperationCapability()..mergeFromMessage(this);
  @$core.Deprecated('Using this can add significant overhead to your binary. '
      'Use [GeneratedMessageGenericExtensions.rebuild] instead. '
      'Will be removed in next major version')
  OperationCapability copyWith(void Function(OperationCapability) updates) =>
      super.copyWith((message) => updates(message as OperationCapability))
          as OperationCapability;

  $pb.BuilderInfo get info_ => _i;

  @$core.pragma('dart2js:noInline')
  static OperationCapability create() => OperationCapability._();
  OperationCapability createEmptyInstance() => create();
  static $pb.PbList<OperationCapability> createRepeated() =>
      $pb.PbList<OperationCapability>();
  @$core.pragma('dart2js:noInline')
  static OperationCapability getDefault() => _defaultInstance ??=
      $pb.GeneratedMessage.$_defaultFor<OperationCapability>(create);
  static OperationCapability? _defaultInstance;

  @$pb.TagNumber(1)
  Operation get operation => $_getN(0);
  @$pb.TagNumber(1)
  set operation(Operation v) {
    $_setField(1, v);
  }

  @$pb.TagNumber(1)
  $core.bool hasOperation() => $_has(0);
  @$pb.TagNumber(1)
  void clearOperation() => $_clearField(1);

  @$pb.TagNumber(2)
  OperationOwner get owner => $_getN(1);
  @$pb.TagNumber(2)
  set owner(OperationOwner v) {
    $_setField(2, v);
  }

  @$pb.TagNumber(2)
  $core.bool hasOwner() => $_has(1);
  @$pb.TagNumber(2)
  void clearOwner() => $_clearField(2);

  @$pb.TagNumber(3)
  $core.bool get enabled => $_getBF(2);
  @$pb.TagNumber(3)
  set enabled($core.bool v) {
    $_setBool(2, v);
  }

  @$pb.TagNumber(3)
  $core.bool hasEnabled() => $_has(2);
  @$pb.TagNumber(3)
  void clearEnabled() => $_clearField(3);

  @$pb.TagNumber(4)
  $core.bool get cancellable => $_getBF(3);
  @$pb.TagNumber(4)
  set cancellable($core.bool v) {
    $_setBool(3, v);
  }

  @$pb.TagNumber(4)
  $core.bool hasCancellable() => $_has(3);
  @$pb.TagNumber(4)
  void clearCancellable() => $_clearField(4);

  @$pb.TagNumber(5)
  $core.bool get mutationRefRequired => $_getBF(4);
  @$pb.TagNumber(5)
  set mutationRefRequired($core.bool v) {
    $_setBool(4, v);
  }

  @$pb.TagNumber(5)
  $core.bool hasMutationRefRequired() => $_has(4);
  @$pb.TagNumber(5)
  void clearMutationRefRequired() => $_clearField(5);

  @$pb.TagNumber(6)
  $core.int get maxRequestBytes => $_getIZ(5);
  @$pb.TagNumber(6)
  set maxRequestBytes($core.int v) {
    $_setUnsignedInt32(5, v);
  }

  @$pb.TagNumber(6)
  $core.bool hasMaxRequestBytes() => $_has(5);
  @$pb.TagNumber(6)
  void clearMaxRequestBytes() => $_clearField(6);

  @$pb.TagNumber(7)
  $core.int get maxResponseBytes => $_getIZ(6);
  @$pb.TagNumber(7)
  set maxResponseBytes($core.int v) {
    $_setUnsignedInt32(6, v);
  }

  @$pb.TagNumber(7)
  $core.bool hasMaxResponseBytes() => $_has(6);
  @$pb.TagNumber(7)
  void clearMaxResponseBytes() => $_clearField(7);

  /// Present only for enabled OP109. The request must repeat this exact value;
  /// all other operations must omit it.
  @$pb.TagNumber(8)
  TunnelArtifactHostExecutionCapability
      get tunnelArtifactHostExecutionCapability => $_getN(7);
  @$pb.TagNumber(8)
  set tunnelArtifactHostExecutionCapability(
      TunnelArtifactHostExecutionCapability v) {
    $_setField(8, v);
  }

  @$pb.TagNumber(8)
  $core.bool hasTunnelArtifactHostExecutionCapability() => $_has(7);
  @$pb.TagNumber(8)
  void clearTunnelArtifactHostExecutionCapability() => $_clearField(8);
  @$pb.TagNumber(8)
  TunnelArtifactHostExecutionCapability
      ensureTunnelArtifactHostExecutionCapability() => $_ensure(7);
}

class NegotiateRequest extends $pb.GeneratedMessage {
  factory NegotiateRequest({
    $core.Iterable<$core.int>? supportedProtocolVersions,
    $core.String? schemaFingerprint,
    $core.String? clientName,
    $core.String? clientVersion,
    Platform? platform,
    $core.Iterable<Operation>? requestedOperations,
  }) {
    final $result = create();
    if (supportedProtocolVersions != null) {
      $result.supportedProtocolVersions.addAll(supportedProtocolVersions);
    }
    if (schemaFingerprint != null) {
      $result.schemaFingerprint = schemaFingerprint;
    }
    if (clientName != null) {
      $result.clientName = clientName;
    }
    if (clientVersion != null) {
      $result.clientVersion = clientVersion;
    }
    if (platform != null) {
      $result.platform = platform;
    }
    if (requestedOperations != null) {
      $result.requestedOperations.addAll(requestedOperations);
    }
    return $result;
  }
  NegotiateRequest._() : super();
  factory NegotiateRequest.fromBuffer($core.List<$core.int> i,
          [$pb.ExtensionRegistry r = $pb.ExtensionRegistry.EMPTY]) =>
      create()..mergeFromBuffer(i, r);
  factory NegotiateRequest.fromJson($core.String i,
          [$pb.ExtensionRegistry r = $pb.ExtensionRegistry.EMPTY]) =>
      create()..mergeFromJson(i, r);

  static final $pb.BuilderInfo _i = $pb.BuilderInfo(
      _omitMessageNames ? '' : 'NegotiateRequest',
      package: const $pb.PackageName(_omitMessageNames ? '' : 'netpilot.v1'),
      createEmptyInstance: create)
    ..p<$core.int>(1, _omitFieldNames ? '' : 'supportedProtocolVersions',
        $pb.PbFieldType.KU3)
    ..aOS(2, _omitFieldNames ? '' : 'schemaFingerprint')
    ..aOS(3, _omitFieldNames ? '' : 'clientName')
    ..aOS(4, _omitFieldNames ? '' : 'clientVersion')
    ..e<Platform>(5, _omitFieldNames ? '' : 'platform', $pb.PbFieldType.OE,
        defaultOrMaker: Platform.PLATFORM_UNSPECIFIED,
        valueOf: Platform.valueOf,
        enumValues: Platform.values)
    ..pc<Operation>(
        6, _omitFieldNames ? '' : 'requestedOperations', $pb.PbFieldType.KE,
        valueOf: Operation.valueOf,
        enumValues: Operation.values,
        defaultEnumValue: Operation.OPERATION_UNSPECIFIED)
    ..hasRequiredFields = false;

  @$core.Deprecated('Using this can add significant overhead to your binary. '
      'Use [GeneratedMessageGenericExtensions.deepCopy] instead. '
      'Will be removed in next major version')
  NegotiateRequest clone() => NegotiateRequest()..mergeFromMessage(this);
  @$core.Deprecated('Using this can add significant overhead to your binary. '
      'Use [GeneratedMessageGenericExtensions.rebuild] instead. '
      'Will be removed in next major version')
  NegotiateRequest copyWith(void Function(NegotiateRequest) updates) =>
      super.copyWith((message) => updates(message as NegotiateRequest))
          as NegotiateRequest;

  $pb.BuilderInfo get info_ => _i;

  @$core.pragma('dart2js:noInline')
  static NegotiateRequest create() => NegotiateRequest._();
  NegotiateRequest createEmptyInstance() => create();
  static $pb.PbList<NegotiateRequest> createRepeated() =>
      $pb.PbList<NegotiateRequest>();
  @$core.pragma('dart2js:noInline')
  static NegotiateRequest getDefault() => _defaultInstance ??=
      $pb.GeneratedMessage.$_defaultFor<NegotiateRequest>(create);
  static NegotiateRequest? _defaultInstance;

  @$pb.TagNumber(1)
  $pb.PbList<$core.int> get supportedProtocolVersions => $_getList(0);

  @$pb.TagNumber(2)
  $core.String get schemaFingerprint => $_getSZ(1);
  @$pb.TagNumber(2)
  set schemaFingerprint($core.String v) {
    $_setString(1, v);
  }

  @$pb.TagNumber(2)
  $core.bool hasSchemaFingerprint() => $_has(1);
  @$pb.TagNumber(2)
  void clearSchemaFingerprint() => $_clearField(2);

  @$pb.TagNumber(3)
  $core.String get clientName => $_getSZ(2);
  @$pb.TagNumber(3)
  set clientName($core.String v) {
    $_setString(2, v);
  }

  @$pb.TagNumber(3)
  $core.bool hasClientName() => $_has(2);
  @$pb.TagNumber(3)
  void clearClientName() => $_clearField(3);

  @$pb.TagNumber(4)
  $core.String get clientVersion => $_getSZ(3);
  @$pb.TagNumber(4)
  set clientVersion($core.String v) {
    $_setString(3, v);
  }

  @$pb.TagNumber(4)
  $core.bool hasClientVersion() => $_has(3);
  @$pb.TagNumber(4)
  void clearClientVersion() => $_clearField(4);

  @$pb.TagNumber(5)
  Platform get platform => $_getN(4);
  @$pb.TagNumber(5)
  set platform(Platform v) {
    $_setField(5, v);
  }

  @$pb.TagNumber(5)
  $core.bool hasPlatform() => $_has(4);
  @$pb.TagNumber(5)
  void clearPlatform() => $_clearField(5);

  @$pb.TagNumber(6)
  $pb.PbList<Operation> get requestedOperations => $_getList(5);
}

class NegotiateResponse extends $pb.GeneratedMessage {
  factory NegotiateResponse({
    $core.int? selectedProtocolVersion,
    $core.String? schemaFingerprint,
    Platform? platform,
    $core.String? platformVersion,
    $core.String? coreVersion,
    $core.Iterable<OperationCapability>? operations,
    TransportLimits? limits,
    $core.int? diagnosticSchemaVersion,
    $core.Iterable<$core.String>? features,
  }) {
    final $result = create();
    if (selectedProtocolVersion != null) {
      $result.selectedProtocolVersion = selectedProtocolVersion;
    }
    if (schemaFingerprint != null) {
      $result.schemaFingerprint = schemaFingerprint;
    }
    if (platform != null) {
      $result.platform = platform;
    }
    if (platformVersion != null) {
      $result.platformVersion = platformVersion;
    }
    if (coreVersion != null) {
      $result.coreVersion = coreVersion;
    }
    if (operations != null) {
      $result.operations.addAll(operations);
    }
    if (limits != null) {
      $result.limits = limits;
    }
    if (diagnosticSchemaVersion != null) {
      $result.diagnosticSchemaVersion = diagnosticSchemaVersion;
    }
    if (features != null) {
      $result.features.addAll(features);
    }
    return $result;
  }
  NegotiateResponse._() : super();
  factory NegotiateResponse.fromBuffer($core.List<$core.int> i,
          [$pb.ExtensionRegistry r = $pb.ExtensionRegistry.EMPTY]) =>
      create()..mergeFromBuffer(i, r);
  factory NegotiateResponse.fromJson($core.String i,
          [$pb.ExtensionRegistry r = $pb.ExtensionRegistry.EMPTY]) =>
      create()..mergeFromJson(i, r);

  static final $pb.BuilderInfo _i = $pb.BuilderInfo(
      _omitMessageNames ? '' : 'NegotiateResponse',
      package: const $pb.PackageName(_omitMessageNames ? '' : 'netpilot.v1'),
      createEmptyInstance: create)
    ..a<$core.int>(1, _omitFieldNames ? '' : 'selectedProtocolVersion',
        $pb.PbFieldType.OU3)
    ..aOS(2, _omitFieldNames ? '' : 'schemaFingerprint')
    ..e<Platform>(3, _omitFieldNames ? '' : 'platform', $pb.PbFieldType.OE,
        defaultOrMaker: Platform.PLATFORM_UNSPECIFIED,
        valueOf: Platform.valueOf,
        enumValues: Platform.values)
    ..aOS(4, _omitFieldNames ? '' : 'platformVersion')
    ..aOS(5, _omitFieldNames ? '' : 'coreVersion')
    ..pc<OperationCapability>(
        6, _omitFieldNames ? '' : 'operations', $pb.PbFieldType.PM,
        subBuilder: OperationCapability.create)
    ..aOM<TransportLimits>(7, _omitFieldNames ? '' : 'limits',
        subBuilder: TransportLimits.create)
    ..a<$core.int>(8, _omitFieldNames ? '' : 'diagnosticSchemaVersion',
        $pb.PbFieldType.OU3)
    ..pPS(9, _omitFieldNames ? '' : 'features')
    ..hasRequiredFields = false;

  @$core.Deprecated('Using this can add significant overhead to your binary. '
      'Use [GeneratedMessageGenericExtensions.deepCopy] instead. '
      'Will be removed in next major version')
  NegotiateResponse clone() => NegotiateResponse()..mergeFromMessage(this);
  @$core.Deprecated('Using this can add significant overhead to your binary. '
      'Use [GeneratedMessageGenericExtensions.rebuild] instead. '
      'Will be removed in next major version')
  NegotiateResponse copyWith(void Function(NegotiateResponse) updates) =>
      super.copyWith((message) => updates(message as NegotiateResponse))
          as NegotiateResponse;

  $pb.BuilderInfo get info_ => _i;

  @$core.pragma('dart2js:noInline')
  static NegotiateResponse create() => NegotiateResponse._();
  NegotiateResponse createEmptyInstance() => create();
  static $pb.PbList<NegotiateResponse> createRepeated() =>
      $pb.PbList<NegotiateResponse>();
  @$core.pragma('dart2js:noInline')
  static NegotiateResponse getDefault() => _defaultInstance ??=
      $pb.GeneratedMessage.$_defaultFor<NegotiateResponse>(create);
  static NegotiateResponse? _defaultInstance;

  @$pb.TagNumber(1)
  $core.int get selectedProtocolVersion => $_getIZ(0);
  @$pb.TagNumber(1)
  set selectedProtocolVersion($core.int v) {
    $_setUnsignedInt32(0, v);
  }

  @$pb.TagNumber(1)
  $core.bool hasSelectedProtocolVersion() => $_has(0);
  @$pb.TagNumber(1)
  void clearSelectedProtocolVersion() => $_clearField(1);

  @$pb.TagNumber(2)
  $core.String get schemaFingerprint => $_getSZ(1);
  @$pb.TagNumber(2)
  set schemaFingerprint($core.String v) {
    $_setString(1, v);
  }

  @$pb.TagNumber(2)
  $core.bool hasSchemaFingerprint() => $_has(1);
  @$pb.TagNumber(2)
  void clearSchemaFingerprint() => $_clearField(2);

  @$pb.TagNumber(3)
  Platform get platform => $_getN(2);
  @$pb.TagNumber(3)
  set platform(Platform v) {
    $_setField(3, v);
  }

  @$pb.TagNumber(3)
  $core.bool hasPlatform() => $_has(2);
  @$pb.TagNumber(3)
  void clearPlatform() => $_clearField(3);

  @$pb.TagNumber(4)
  $core.String get platformVersion => $_getSZ(3);
  @$pb.TagNumber(4)
  set platformVersion($core.String v) {
    $_setString(3, v);
  }

  @$pb.TagNumber(4)
  $core.bool hasPlatformVersion() => $_has(3);
  @$pb.TagNumber(4)
  void clearPlatformVersion() => $_clearField(4);

  @$pb.TagNumber(5)
  $core.String get coreVersion => $_getSZ(4);
  @$pb.TagNumber(5)
  set coreVersion($core.String v) {
    $_setString(4, v);
  }

  @$pb.TagNumber(5)
  $core.bool hasCoreVersion() => $_has(4);
  @$pb.TagNumber(5)
  void clearCoreVersion() => $_clearField(5);

  @$pb.TagNumber(6)
  $pb.PbList<OperationCapability> get operations => $_getList(5);

  @$pb.TagNumber(7)
  TransportLimits get limits => $_getN(6);
  @$pb.TagNumber(7)
  set limits(TransportLimits v) {
    $_setField(7, v);
  }

  @$pb.TagNumber(7)
  $core.bool hasLimits() => $_has(6);
  @$pb.TagNumber(7)
  void clearLimits() => $_clearField(7);
  @$pb.TagNumber(7)
  TransportLimits ensureLimits() => $_ensure(6);

  @$pb.TagNumber(8)
  $core.int get diagnosticSchemaVersion => $_getIZ(7);
  @$pb.TagNumber(8)
  set diagnosticSchemaVersion($core.int v) {
    $_setUnsignedInt32(7, v);
  }

  @$pb.TagNumber(8)
  $core.bool hasDiagnosticSchemaVersion() => $_has(7);
  @$pb.TagNumber(8)
  void clearDiagnosticSchemaVersion() => $_clearField(8);

  @$pb.TagNumber(9)
  $pb.PbList<$core.String> get features => $_getList(8);
}

class CancelRequest extends $pb.GeneratedMessage {
  factory CancelRequest({
    $core.String? targetRequestId,
    $core.String? reason,
  }) {
    final $result = create();
    if (targetRequestId != null) {
      $result.targetRequestId = targetRequestId;
    }
    if (reason != null) {
      $result.reason = reason;
    }
    return $result;
  }
  CancelRequest._() : super();
  factory CancelRequest.fromBuffer($core.List<$core.int> i,
          [$pb.ExtensionRegistry r = $pb.ExtensionRegistry.EMPTY]) =>
      create()..mergeFromBuffer(i, r);
  factory CancelRequest.fromJson($core.String i,
          [$pb.ExtensionRegistry r = $pb.ExtensionRegistry.EMPTY]) =>
      create()..mergeFromJson(i, r);

  static final $pb.BuilderInfo _i = $pb.BuilderInfo(
      _omitMessageNames ? '' : 'CancelRequest',
      package: const $pb.PackageName(_omitMessageNames ? '' : 'netpilot.v1'),
      createEmptyInstance: create)
    ..aOS(1, _omitFieldNames ? '' : 'targetRequestId')
    ..aOS(2, _omitFieldNames ? '' : 'reason')
    ..hasRequiredFields = false;

  @$core.Deprecated('Using this can add significant overhead to your binary. '
      'Use [GeneratedMessageGenericExtensions.deepCopy] instead. '
      'Will be removed in next major version')
  CancelRequest clone() => CancelRequest()..mergeFromMessage(this);
  @$core.Deprecated('Using this can add significant overhead to your binary. '
      'Use [GeneratedMessageGenericExtensions.rebuild] instead. '
      'Will be removed in next major version')
  CancelRequest copyWith(void Function(CancelRequest) updates) =>
      super.copyWith((message) => updates(message as CancelRequest))
          as CancelRequest;

  $pb.BuilderInfo get info_ => _i;

  @$core.pragma('dart2js:noInline')
  static CancelRequest create() => CancelRequest._();
  CancelRequest createEmptyInstance() => create();
  static $pb.PbList<CancelRequest> createRepeated() =>
      $pb.PbList<CancelRequest>();
  @$core.pragma('dart2js:noInline')
  static CancelRequest getDefault() => _defaultInstance ??=
      $pb.GeneratedMessage.$_defaultFor<CancelRequest>(create);
  static CancelRequest? _defaultInstance;

  @$pb.TagNumber(1)
  $core.String get targetRequestId => $_getSZ(0);
  @$pb.TagNumber(1)
  set targetRequestId($core.String v) {
    $_setString(0, v);
  }

  @$pb.TagNumber(1)
  $core.bool hasTargetRequestId() => $_has(0);
  @$pb.TagNumber(1)
  void clearTargetRequestId() => $_clearField(1);

  @$pb.TagNumber(2)
  $core.String get reason => $_getSZ(1);
  @$pb.TagNumber(2)
  set reason($core.String v) {
    $_setString(1, v);
  }

  @$pb.TagNumber(2)
  $core.bool hasReason() => $_has(1);
  @$pb.TagNumber(2)
  void clearReason() => $_clearField(2);
}

class CancelResponse extends $pb.GeneratedMessage {
  factory CancelResponse({
    $core.String? targetRequestId,
    CancelDisposition? disposition,
  }) {
    final $result = create();
    if (targetRequestId != null) {
      $result.targetRequestId = targetRequestId;
    }
    if (disposition != null) {
      $result.disposition = disposition;
    }
    return $result;
  }
  CancelResponse._() : super();
  factory CancelResponse.fromBuffer($core.List<$core.int> i,
          [$pb.ExtensionRegistry r = $pb.ExtensionRegistry.EMPTY]) =>
      create()..mergeFromBuffer(i, r);
  factory CancelResponse.fromJson($core.String i,
          [$pb.ExtensionRegistry r = $pb.ExtensionRegistry.EMPTY]) =>
      create()..mergeFromJson(i, r);

  static final $pb.BuilderInfo _i = $pb.BuilderInfo(
      _omitMessageNames ? '' : 'CancelResponse',
      package: const $pb.PackageName(_omitMessageNames ? '' : 'netpilot.v1'),
      createEmptyInstance: create)
    ..aOS(1, _omitFieldNames ? '' : 'targetRequestId')
    ..e<CancelDisposition>(
        2, _omitFieldNames ? '' : 'disposition', $pb.PbFieldType.OE,
        defaultOrMaker: CancelDisposition.CANCEL_DISPOSITION_UNSPECIFIED,
        valueOf: CancelDisposition.valueOf,
        enumValues: CancelDisposition.values)
    ..hasRequiredFields = false;

  @$core.Deprecated('Using this can add significant overhead to your binary. '
      'Use [GeneratedMessageGenericExtensions.deepCopy] instead. '
      'Will be removed in next major version')
  CancelResponse clone() => CancelResponse()..mergeFromMessage(this);
  @$core.Deprecated('Using this can add significant overhead to your binary. '
      'Use [GeneratedMessageGenericExtensions.rebuild] instead. '
      'Will be removed in next major version')
  CancelResponse copyWith(void Function(CancelResponse) updates) =>
      super.copyWith((message) => updates(message as CancelResponse))
          as CancelResponse;

  $pb.BuilderInfo get info_ => _i;

  @$core.pragma('dart2js:noInline')
  static CancelResponse create() => CancelResponse._();
  CancelResponse createEmptyInstance() => create();
  static $pb.PbList<CancelResponse> createRepeated() =>
      $pb.PbList<CancelResponse>();
  @$core.pragma('dart2js:noInline')
  static CancelResponse getDefault() => _defaultInstance ??=
      $pb.GeneratedMessage.$_defaultFor<CancelResponse>(create);
  static CancelResponse? _defaultInstance;

  @$pb.TagNumber(1)
  $core.String get targetRequestId => $_getSZ(0);
  @$pb.TagNumber(1)
  set targetRequestId($core.String v) {
    $_setString(0, v);
  }

  @$pb.TagNumber(1)
  $core.bool hasTargetRequestId() => $_has(0);
  @$pb.TagNumber(1)
  void clearTargetRequestId() => $_clearField(1);

  @$pb.TagNumber(2)
  CancelDisposition get disposition => $_getN(1);
  @$pb.TagNumber(2)
  set disposition(CancelDisposition v) {
    $_setField(2, v);
  }

  @$pb.TagNumber(2)
  $core.bool hasDisposition() => $_has(1);
  @$pb.TagNumber(2)
  void clearDisposition() => $_clearField(2);
}

const _omitFieldNames = $core.bool.fromEnvironment('protobuf.omit_field_names');
const _omitMessageNames =
    $core.bool.fromEnvironment('protobuf.omit_message_names');
