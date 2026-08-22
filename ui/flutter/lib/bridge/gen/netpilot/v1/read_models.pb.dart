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

import 'package:fixnum/fixnum.dart' as $fixnum;
import 'package:protobuf/protobuf.dart' as $pb;

import 'common.pb.dart' as $0;
import 'common.pbenum.dart' as $0;
import 'read_models.pbenum.dart';

export 'package:protobuf/protobuf.dart' show GeneratedMessageGenericExtensions;

export 'read_models.pbenum.dart';

class CompileSummary extends $pb.GeneratedMessage {
  factory CompileSummary({
    $core.String? target,
    $core.String? configHash,
    $core.String? configFormat,
    $fixnum.Int64? generatedUnixSeconds,
    $core.int? warningCount,
    $core.String? lastError,
    $fixnum.Int64? updatedUnixSeconds,
  }) {
    final $result = create();
    if (target != null) {
      $result.target = target;
    }
    if (configHash != null) {
      $result.configHash = configHash;
    }
    if (configFormat != null) {
      $result.configFormat = configFormat;
    }
    if (generatedUnixSeconds != null) {
      $result.generatedUnixSeconds = generatedUnixSeconds;
    }
    if (warningCount != null) {
      $result.warningCount = warningCount;
    }
    if (lastError != null) {
      $result.lastError = lastError;
    }
    if (updatedUnixSeconds != null) {
      $result.updatedUnixSeconds = updatedUnixSeconds;
    }
    return $result;
  }
  CompileSummary._() : super();
  factory CompileSummary.fromBuffer($core.List<$core.int> i,
          [$pb.ExtensionRegistry r = $pb.ExtensionRegistry.EMPTY]) =>
      create()..mergeFromBuffer(i, r);
  factory CompileSummary.fromJson($core.String i,
          [$pb.ExtensionRegistry r = $pb.ExtensionRegistry.EMPTY]) =>
      create()..mergeFromJson(i, r);

  static final $pb.BuilderInfo _i = $pb.BuilderInfo(
      _omitMessageNames ? '' : 'CompileSummary',
      package: const $pb.PackageName(_omitMessageNames ? '' : 'netpilot.v1'),
      createEmptyInstance: create)
    ..aOS(1, _omitFieldNames ? '' : 'target')
    ..aOS(2, _omitFieldNames ? '' : 'configHash')
    ..aOS(3, _omitFieldNames ? '' : 'configFormat')
    ..aInt64(4, _omitFieldNames ? '' : 'generatedUnixSeconds')
    ..a<$core.int>(
        5, _omitFieldNames ? '' : 'warningCount', $pb.PbFieldType.OU3)
    ..aOS(6, _omitFieldNames ? '' : 'lastError')
    ..aInt64(7, _omitFieldNames ? '' : 'updatedUnixSeconds')
    ..hasRequiredFields = false;

  @$core.Deprecated('Using this can add significant overhead to your binary. '
      'Use [GeneratedMessageGenericExtensions.deepCopy] instead. '
      'Will be removed in next major version')
  CompileSummary clone() => CompileSummary()..mergeFromMessage(this);
  @$core.Deprecated('Using this can add significant overhead to your binary. '
      'Use [GeneratedMessageGenericExtensions.rebuild] instead. '
      'Will be removed in next major version')
  CompileSummary copyWith(void Function(CompileSummary) updates) =>
      super.copyWith((message) => updates(message as CompileSummary))
          as CompileSummary;

  $pb.BuilderInfo get info_ => _i;

  @$core.pragma('dart2js:noInline')
  static CompileSummary create() => CompileSummary._();
  CompileSummary createEmptyInstance() => create();
  static $pb.PbList<CompileSummary> createRepeated() =>
      $pb.PbList<CompileSummary>();
  @$core.pragma('dart2js:noInline')
  static CompileSummary getDefault() => _defaultInstance ??=
      $pb.GeneratedMessage.$_defaultFor<CompileSummary>(create);
  static CompileSummary? _defaultInstance;

  @$pb.TagNumber(1)
  $core.String get target => $_getSZ(0);
  @$pb.TagNumber(1)
  set target($core.String v) {
    $_setString(0, v);
  }

  @$pb.TagNumber(1)
  $core.bool hasTarget() => $_has(0);
  @$pb.TagNumber(1)
  void clearTarget() => $_clearField(1);

  @$pb.TagNumber(2)
  $core.String get configHash => $_getSZ(1);
  @$pb.TagNumber(2)
  set configHash($core.String v) {
    $_setString(1, v);
  }

  @$pb.TagNumber(2)
  $core.bool hasConfigHash() => $_has(1);
  @$pb.TagNumber(2)
  void clearConfigHash() => $_clearField(2);

  @$pb.TagNumber(3)
  $core.String get configFormat => $_getSZ(2);
  @$pb.TagNumber(3)
  set configFormat($core.String v) {
    $_setString(2, v);
  }

  @$pb.TagNumber(3)
  $core.bool hasConfigFormat() => $_has(2);
  @$pb.TagNumber(3)
  void clearConfigFormat() => $_clearField(3);

  @$pb.TagNumber(4)
  $fixnum.Int64 get generatedUnixSeconds => $_getI64(3);
  @$pb.TagNumber(4)
  set generatedUnixSeconds($fixnum.Int64 v) {
    $_setInt64(3, v);
  }

  @$pb.TagNumber(4)
  $core.bool hasGeneratedUnixSeconds() => $_has(3);
  @$pb.TagNumber(4)
  void clearGeneratedUnixSeconds() => $_clearField(4);

  @$pb.TagNumber(5)
  $core.int get warningCount => $_getIZ(4);
  @$pb.TagNumber(5)
  set warningCount($core.int v) {
    $_setUnsignedInt32(4, v);
  }

  @$pb.TagNumber(5)
  $core.bool hasWarningCount() => $_has(4);
  @$pb.TagNumber(5)
  void clearWarningCount() => $_clearField(5);

  @$pb.TagNumber(6)
  $core.String get lastError => $_getSZ(5);
  @$pb.TagNumber(6)
  set lastError($core.String v) {
    $_setString(5, v);
  }

  @$pb.TagNumber(6)
  $core.bool hasLastError() => $_has(5);
  @$pb.TagNumber(6)
  void clearLastError() => $_clearField(6);

  @$pb.TagNumber(7)
  $fixnum.Int64 get updatedUnixSeconds => $_getI64(6);
  @$pb.TagNumber(7)
  set updatedUnixSeconds($fixnum.Int64 v) {
    $_setInt64(6, v);
  }

  @$pb.TagNumber(7)
  $core.bool hasUpdatedUnixSeconds() => $_has(6);
  @$pb.TagNumber(7)
  void clearUpdatedUnixSeconds() => $_clearField(7);
}

class ProfileSummary extends $pb.GeneratedMessage {
  factory ProfileSummary({
    $core.String? id,
    $core.String? sourceName,
    $core.String? engine,
    $core.String? configHash,
    $fixnum.Int64? importedUnixSeconds,
    $fixnum.Int64? updatedUnixSeconds,
    $core.int? nodeCount,
    $core.int? proxyGroupCount,
    $core.int? ruleCount,
    $core.int? warningCount,
    $core.bool? active,
    $fixnum.Int64? contentSizeBytes,
    $core.String? contentSha256,
  }) {
    final $result = create();
    if (id != null) {
      $result.id = id;
    }
    if (sourceName != null) {
      $result.sourceName = sourceName;
    }
    if (engine != null) {
      $result.engine = engine;
    }
    if (configHash != null) {
      $result.configHash = configHash;
    }
    if (importedUnixSeconds != null) {
      $result.importedUnixSeconds = importedUnixSeconds;
    }
    if (updatedUnixSeconds != null) {
      $result.updatedUnixSeconds = updatedUnixSeconds;
    }
    if (nodeCount != null) {
      $result.nodeCount = nodeCount;
    }
    if (proxyGroupCount != null) {
      $result.proxyGroupCount = proxyGroupCount;
    }
    if (ruleCount != null) {
      $result.ruleCount = ruleCount;
    }
    if (warningCount != null) {
      $result.warningCount = warningCount;
    }
    if (active != null) {
      $result.active = active;
    }
    if (contentSizeBytes != null) {
      $result.contentSizeBytes = contentSizeBytes;
    }
    if (contentSha256 != null) {
      $result.contentSha256 = contentSha256;
    }
    return $result;
  }
  ProfileSummary._() : super();
  factory ProfileSummary.fromBuffer($core.List<$core.int> i,
          [$pb.ExtensionRegistry r = $pb.ExtensionRegistry.EMPTY]) =>
      create()..mergeFromBuffer(i, r);
  factory ProfileSummary.fromJson($core.String i,
          [$pb.ExtensionRegistry r = $pb.ExtensionRegistry.EMPTY]) =>
      create()..mergeFromJson(i, r);

  static final $pb.BuilderInfo _i = $pb.BuilderInfo(
      _omitMessageNames ? '' : 'ProfileSummary',
      package: const $pb.PackageName(_omitMessageNames ? '' : 'netpilot.v1'),
      createEmptyInstance: create)
    ..aOS(1, _omitFieldNames ? '' : 'id')
    ..aOS(2, _omitFieldNames ? '' : 'sourceName')
    ..aOS(3, _omitFieldNames ? '' : 'engine')
    ..aOS(4, _omitFieldNames ? '' : 'configHash')
    ..aInt64(5, _omitFieldNames ? '' : 'importedUnixSeconds')
    ..aInt64(6, _omitFieldNames ? '' : 'updatedUnixSeconds')
    ..a<$core.int>(7, _omitFieldNames ? '' : 'nodeCount', $pb.PbFieldType.OU3)
    ..a<$core.int>(
        8, _omitFieldNames ? '' : 'proxyGroupCount', $pb.PbFieldType.OU3)
    ..a<$core.int>(9, _omitFieldNames ? '' : 'ruleCount', $pb.PbFieldType.OU3)
    ..a<$core.int>(
        10, _omitFieldNames ? '' : 'warningCount', $pb.PbFieldType.OU3)
    ..aOB(11, _omitFieldNames ? '' : 'active')
    ..a<$fixnum.Int64>(
        13, _omitFieldNames ? '' : 'contentSizeBytes', $pb.PbFieldType.OU6,
        defaultOrMaker: $fixnum.Int64.ZERO)
    ..aOS(14, _omitFieldNames ? '' : 'contentSha256')
    ..hasRequiredFields = false;

  @$core.Deprecated('Using this can add significant overhead to your binary. '
      'Use [GeneratedMessageGenericExtensions.deepCopy] instead. '
      'Will be removed in next major version')
  ProfileSummary clone() => ProfileSummary()..mergeFromMessage(this);
  @$core.Deprecated('Using this can add significant overhead to your binary. '
      'Use [GeneratedMessageGenericExtensions.rebuild] instead. '
      'Will be removed in next major version')
  ProfileSummary copyWith(void Function(ProfileSummary) updates) =>
      super.copyWith((message) => updates(message as ProfileSummary))
          as ProfileSummary;

  $pb.BuilderInfo get info_ => _i;

  @$core.pragma('dart2js:noInline')
  static ProfileSummary create() => ProfileSummary._();
  ProfileSummary createEmptyInstance() => create();
  static $pb.PbList<ProfileSummary> createRepeated() =>
      $pb.PbList<ProfileSummary>();
  @$core.pragma('dart2js:noInline')
  static ProfileSummary getDefault() => _defaultInstance ??=
      $pb.GeneratedMessage.$_defaultFor<ProfileSummary>(create);
  static ProfileSummary? _defaultInstance;

  @$pb.TagNumber(1)
  $core.String get id => $_getSZ(0);
  @$pb.TagNumber(1)
  set id($core.String v) {
    $_setString(0, v);
  }

  @$pb.TagNumber(1)
  $core.bool hasId() => $_has(0);
  @$pb.TagNumber(1)
  void clearId() => $_clearField(1);

  @$pb.TagNumber(2)
  $core.String get sourceName => $_getSZ(1);
  @$pb.TagNumber(2)
  set sourceName($core.String v) {
    $_setString(1, v);
  }

  @$pb.TagNumber(2)
  $core.bool hasSourceName() => $_has(1);
  @$pb.TagNumber(2)
  void clearSourceName() => $_clearField(2);

  @$pb.TagNumber(3)
  $core.String get engine => $_getSZ(2);
  @$pb.TagNumber(3)
  set engine($core.String v) {
    $_setString(2, v);
  }

  @$pb.TagNumber(3)
  $core.bool hasEngine() => $_has(2);
  @$pb.TagNumber(3)
  void clearEngine() => $_clearField(3);

  @$pb.TagNumber(4)
  $core.String get configHash => $_getSZ(3);
  @$pb.TagNumber(4)
  set configHash($core.String v) {
    $_setString(3, v);
  }

  @$pb.TagNumber(4)
  $core.bool hasConfigHash() => $_has(3);
  @$pb.TagNumber(4)
  void clearConfigHash() => $_clearField(4);

  @$pb.TagNumber(5)
  $fixnum.Int64 get importedUnixSeconds => $_getI64(4);
  @$pb.TagNumber(5)
  set importedUnixSeconds($fixnum.Int64 v) {
    $_setInt64(4, v);
  }

  @$pb.TagNumber(5)
  $core.bool hasImportedUnixSeconds() => $_has(4);
  @$pb.TagNumber(5)
  void clearImportedUnixSeconds() => $_clearField(5);

  @$pb.TagNumber(6)
  $fixnum.Int64 get updatedUnixSeconds => $_getI64(5);
  @$pb.TagNumber(6)
  set updatedUnixSeconds($fixnum.Int64 v) {
    $_setInt64(5, v);
  }

  @$pb.TagNumber(6)
  $core.bool hasUpdatedUnixSeconds() => $_has(5);
  @$pb.TagNumber(6)
  void clearUpdatedUnixSeconds() => $_clearField(6);

  @$pb.TagNumber(7)
  $core.int get nodeCount => $_getIZ(6);
  @$pb.TagNumber(7)
  set nodeCount($core.int v) {
    $_setUnsignedInt32(6, v);
  }

  @$pb.TagNumber(7)
  $core.bool hasNodeCount() => $_has(6);
  @$pb.TagNumber(7)
  void clearNodeCount() => $_clearField(7);

  @$pb.TagNumber(8)
  $core.int get proxyGroupCount => $_getIZ(7);
  @$pb.TagNumber(8)
  set proxyGroupCount($core.int v) {
    $_setUnsignedInt32(7, v);
  }

  @$pb.TagNumber(8)
  $core.bool hasProxyGroupCount() => $_has(7);
  @$pb.TagNumber(8)
  void clearProxyGroupCount() => $_clearField(8);

  @$pb.TagNumber(9)
  $core.int get ruleCount => $_getIZ(8);
  @$pb.TagNumber(9)
  set ruleCount($core.int v) {
    $_setUnsignedInt32(8, v);
  }

  @$pb.TagNumber(9)
  $core.bool hasRuleCount() => $_has(8);
  @$pb.TagNumber(9)
  void clearRuleCount() => $_clearField(9);

  @$pb.TagNumber(10)
  $core.int get warningCount => $_getIZ(9);
  @$pb.TagNumber(10)
  set warningCount($core.int v) {
    $_setUnsignedInt32(9, v);
  }

  @$pb.TagNumber(10)
  $core.bool hasWarningCount() => $_has(9);
  @$pb.TagNumber(10)
  void clearWarningCount() => $_clearField(10);

  @$pb.TagNumber(11)
  $core.bool get active => $_getBF(10);
  @$pb.TagNumber(11)
  set active($core.bool v) {
    $_setBool(10, v);
  }

  @$pb.TagNumber(11)
  $core.bool hasActive() => $_has(10);
  @$pb.TagNumber(11)
  void clearActive() => $_clearField(11);

  @$pb.TagNumber(13)
  $fixnum.Int64 get contentSizeBytes => $_getI64(11);
  @$pb.TagNumber(13)
  set contentSizeBytes($fixnum.Int64 v) {
    $_setInt64(11, v);
  }

  @$pb.TagNumber(13)
  $core.bool hasContentSizeBytes() => $_has(11);
  @$pb.TagNumber(13)
  void clearContentSizeBytes() => $_clearField(13);

  /// Canonical "sha256:" followed by 64 lowercase hexadecimal characters,
  /// computed over the exact raw UTF-8 profile bytes. OP124 and OP130 copy
  /// this value into their optimistic content fences.
  @$pb.TagNumber(14)
  $core.String get contentSha256 => $_getSZ(12);
  @$pb.TagNumber(14)
  set contentSha256($core.String v) {
    $_setString(12, v);
  }

  @$pb.TagNumber(14)
  $core.bool hasContentSha256() => $_has(12);
  @$pb.TagNumber(14)
  void clearContentSha256() => $_clearField(14);
}

class ProfileNode extends $pb.GeneratedMessage {
  factory ProfileNode({
    $core.String? displayName,
    $core.String? type,
    $core.String? endpointHash,
  }) {
    final $result = create();
    if (displayName != null) {
      $result.displayName = displayName;
    }
    if (type != null) {
      $result.type = type;
    }
    if (endpointHash != null) {
      $result.endpointHash = endpointHash;
    }
    return $result;
  }
  ProfileNode._() : super();
  factory ProfileNode.fromBuffer($core.List<$core.int> i,
          [$pb.ExtensionRegistry r = $pb.ExtensionRegistry.EMPTY]) =>
      create()..mergeFromBuffer(i, r);
  factory ProfileNode.fromJson($core.String i,
          [$pb.ExtensionRegistry r = $pb.ExtensionRegistry.EMPTY]) =>
      create()..mergeFromJson(i, r);

  static final $pb.BuilderInfo _i = $pb.BuilderInfo(
      _omitMessageNames ? '' : 'ProfileNode',
      package: const $pb.PackageName(_omitMessageNames ? '' : 'netpilot.v1'),
      createEmptyInstance: create)
    ..aOS(1, _omitFieldNames ? '' : 'displayName')
    ..aOS(2, _omitFieldNames ? '' : 'type')
    ..aOS(3, _omitFieldNames ? '' : 'endpointHash')
    ..hasRequiredFields = false;

  @$core.Deprecated('Using this can add significant overhead to your binary. '
      'Use [GeneratedMessageGenericExtensions.deepCopy] instead. '
      'Will be removed in next major version')
  ProfileNode clone() => ProfileNode()..mergeFromMessage(this);
  @$core.Deprecated('Using this can add significant overhead to your binary. '
      'Use [GeneratedMessageGenericExtensions.rebuild] instead. '
      'Will be removed in next major version')
  ProfileNode copyWith(void Function(ProfileNode) updates) =>
      super.copyWith((message) => updates(message as ProfileNode))
          as ProfileNode;

  $pb.BuilderInfo get info_ => _i;

  @$core.pragma('dart2js:noInline')
  static ProfileNode create() => ProfileNode._();
  ProfileNode createEmptyInstance() => create();
  static $pb.PbList<ProfileNode> createRepeated() => $pb.PbList<ProfileNode>();
  @$core.pragma('dart2js:noInline')
  static ProfileNode getDefault() => _defaultInstance ??=
      $pb.GeneratedMessage.$_defaultFor<ProfileNode>(create);
  static ProfileNode? _defaultInstance;

  @$pb.TagNumber(1)
  $core.String get displayName => $_getSZ(0);
  @$pb.TagNumber(1)
  set displayName($core.String v) {
    $_setString(0, v);
  }

  @$pb.TagNumber(1)
  $core.bool hasDisplayName() => $_has(0);
  @$pb.TagNumber(1)
  void clearDisplayName() => $_clearField(1);

  @$pb.TagNumber(2)
  $core.String get type => $_getSZ(1);
  @$pb.TagNumber(2)
  set type($core.String v) {
    $_setString(1, v);
  }

  @$pb.TagNumber(2)
  $core.bool hasType() => $_has(1);
  @$pb.TagNumber(2)
  void clearType() => $_clearField(2);

  @$pb.TagNumber(3)
  $core.String get endpointHash => $_getSZ(2);
  @$pb.TagNumber(3)
  set endpointHash($core.String v) {
    $_setString(2, v);
  }

  @$pb.TagNumber(3)
  $core.bool hasEndpointHash() => $_has(2);
  @$pb.TagNumber(3)
  void clearEndpointHash() => $_clearField(3);
}

class ProfileProxyGroup extends $pb.GeneratedMessage {
  factory ProfileProxyGroup({
    $core.String? name,
    $core.String? type,
  }) {
    final $result = create();
    if (name != null) {
      $result.name = name;
    }
    if (type != null) {
      $result.type = type;
    }
    return $result;
  }
  ProfileProxyGroup._() : super();
  factory ProfileProxyGroup.fromBuffer($core.List<$core.int> i,
          [$pb.ExtensionRegistry r = $pb.ExtensionRegistry.EMPTY]) =>
      create()..mergeFromBuffer(i, r);
  factory ProfileProxyGroup.fromJson($core.String i,
          [$pb.ExtensionRegistry r = $pb.ExtensionRegistry.EMPTY]) =>
      create()..mergeFromJson(i, r);

  static final $pb.BuilderInfo _i = $pb.BuilderInfo(
      _omitMessageNames ? '' : 'ProfileProxyGroup',
      package: const $pb.PackageName(_omitMessageNames ? '' : 'netpilot.v1'),
      createEmptyInstance: create)
    ..aOS(1, _omitFieldNames ? '' : 'name')
    ..aOS(2, _omitFieldNames ? '' : 'type')
    ..hasRequiredFields = false;

  @$core.Deprecated('Using this can add significant overhead to your binary. '
      'Use [GeneratedMessageGenericExtensions.deepCopy] instead. '
      'Will be removed in next major version')
  ProfileProxyGroup clone() => ProfileProxyGroup()..mergeFromMessage(this);
  @$core.Deprecated('Using this can add significant overhead to your binary. '
      'Use [GeneratedMessageGenericExtensions.rebuild] instead. '
      'Will be removed in next major version')
  ProfileProxyGroup copyWith(void Function(ProfileProxyGroup) updates) =>
      super.copyWith((message) => updates(message as ProfileProxyGroup))
          as ProfileProxyGroup;

  $pb.BuilderInfo get info_ => _i;

  @$core.pragma('dart2js:noInline')
  static ProfileProxyGroup create() => ProfileProxyGroup._();
  ProfileProxyGroup createEmptyInstance() => create();
  static $pb.PbList<ProfileProxyGroup> createRepeated() =>
      $pb.PbList<ProfileProxyGroup>();
  @$core.pragma('dart2js:noInline')
  static ProfileProxyGroup getDefault() => _defaultInstance ??=
      $pb.GeneratedMessage.$_defaultFor<ProfileProxyGroup>(create);
  static ProfileProxyGroup? _defaultInstance;

  @$pb.TagNumber(1)
  $core.String get name => $_getSZ(0);
  @$pb.TagNumber(1)
  set name($core.String v) {
    $_setString(0, v);
  }

  @$pb.TagNumber(1)
  $core.bool hasName() => $_has(0);
  @$pb.TagNumber(1)
  void clearName() => $_clearField(1);

  @$pb.TagNumber(2)
  $core.String get type => $_getSZ(1);
  @$pb.TagNumber(2)
  set type($core.String v) {
    $_setString(1, v);
  }

  @$pb.TagNumber(2)
  $core.bool hasType() => $_has(1);
  @$pb.TagNumber(2)
  void clearType() => $_clearField(2);
}

class ProfileRouteRule extends $pb.GeneratedMessage {
  factory ProfileRouteRule({
    $core.String? raw,
    $core.String? kind,
    $core.String? target,
    $core.String? policy,
  }) {
    final $result = create();
    if (raw != null) {
      $result.raw = raw;
    }
    if (kind != null) {
      $result.kind = kind;
    }
    if (target != null) {
      $result.target = target;
    }
    if (policy != null) {
      $result.policy = policy;
    }
    return $result;
  }
  ProfileRouteRule._() : super();
  factory ProfileRouteRule.fromBuffer($core.List<$core.int> i,
          [$pb.ExtensionRegistry r = $pb.ExtensionRegistry.EMPTY]) =>
      create()..mergeFromBuffer(i, r);
  factory ProfileRouteRule.fromJson($core.String i,
          [$pb.ExtensionRegistry r = $pb.ExtensionRegistry.EMPTY]) =>
      create()..mergeFromJson(i, r);

  static final $pb.BuilderInfo _i = $pb.BuilderInfo(
      _omitMessageNames ? '' : 'ProfileRouteRule',
      package: const $pb.PackageName(_omitMessageNames ? '' : 'netpilot.v1'),
      createEmptyInstance: create)
    ..aOS(1, _omitFieldNames ? '' : 'raw')
    ..aOS(2, _omitFieldNames ? '' : 'kind')
    ..aOS(3, _omitFieldNames ? '' : 'target')
    ..aOS(4, _omitFieldNames ? '' : 'policy')
    ..hasRequiredFields = false;

  @$core.Deprecated('Using this can add significant overhead to your binary. '
      'Use [GeneratedMessageGenericExtensions.deepCopy] instead. '
      'Will be removed in next major version')
  ProfileRouteRule clone() => ProfileRouteRule()..mergeFromMessage(this);
  @$core.Deprecated('Using this can add significant overhead to your binary. '
      'Use [GeneratedMessageGenericExtensions.rebuild] instead. '
      'Will be removed in next major version')
  ProfileRouteRule copyWith(void Function(ProfileRouteRule) updates) =>
      super.copyWith((message) => updates(message as ProfileRouteRule))
          as ProfileRouteRule;

  $pb.BuilderInfo get info_ => _i;

  @$core.pragma('dart2js:noInline')
  static ProfileRouteRule create() => ProfileRouteRule._();
  ProfileRouteRule createEmptyInstance() => create();
  static $pb.PbList<ProfileRouteRule> createRepeated() =>
      $pb.PbList<ProfileRouteRule>();
  @$core.pragma('dart2js:noInline')
  static ProfileRouteRule getDefault() => _defaultInstance ??=
      $pb.GeneratedMessage.$_defaultFor<ProfileRouteRule>(create);
  static ProfileRouteRule? _defaultInstance;

  @$pb.TagNumber(1)
  $core.String get raw => $_getSZ(0);
  @$pb.TagNumber(1)
  set raw($core.String v) {
    $_setString(0, v);
  }

  @$pb.TagNumber(1)
  $core.bool hasRaw() => $_has(0);
  @$pb.TagNumber(1)
  void clearRaw() => $_clearField(1);

  @$pb.TagNumber(2)
  $core.String get kind => $_getSZ(1);
  @$pb.TagNumber(2)
  set kind($core.String v) {
    $_setString(1, v);
  }

  @$pb.TagNumber(2)
  $core.bool hasKind() => $_has(1);
  @$pb.TagNumber(2)
  void clearKind() => $_clearField(2);

  @$pb.TagNumber(3)
  $core.String get target => $_getSZ(2);
  @$pb.TagNumber(3)
  set target($core.String v) {
    $_setString(2, v);
  }

  @$pb.TagNumber(3)
  $core.bool hasTarget() => $_has(2);
  @$pb.TagNumber(3)
  void clearTarget() => $_clearField(3);

  @$pb.TagNumber(4)
  $core.String get policy => $_getSZ(3);
  @$pb.TagNumber(4)
  set policy($core.String v) {
    $_setString(3, v);
  }

  @$pb.TagNumber(4)
  $core.bool hasPolicy() => $_has(3);
  @$pb.TagNumber(4)
  void clearPolicy() => $_clearField(4);
}

class Profile extends $pb.GeneratedMessage {
  factory Profile({
    $core.String? id,
    $core.String? sourceName,
    $core.String? configHash,
    $core.String? engine,
    $core.Iterable<ProfileNode>? nodes,
    $core.Iterable<ProfileProxyGroup>? proxyGroups,
    $core.Iterable<ProfileRouteRule>? rules,
    $core.Iterable<$core.String>? warnings,
    $fixnum.Int64? contentSizeBytes,
    $core.String? contentSha256,
  }) {
    final $result = create();
    if (id != null) {
      $result.id = id;
    }
    if (sourceName != null) {
      $result.sourceName = sourceName;
    }
    if (configHash != null) {
      $result.configHash = configHash;
    }
    if (engine != null) {
      $result.engine = engine;
    }
    if (nodes != null) {
      $result.nodes.addAll(nodes);
    }
    if (proxyGroups != null) {
      $result.proxyGroups.addAll(proxyGroups);
    }
    if (rules != null) {
      $result.rules.addAll(rules);
    }
    if (warnings != null) {
      $result.warnings.addAll(warnings);
    }
    if (contentSizeBytes != null) {
      $result.contentSizeBytes = contentSizeBytes;
    }
    if (contentSha256 != null) {
      $result.contentSha256 = contentSha256;
    }
    return $result;
  }
  Profile._() : super();
  factory Profile.fromBuffer($core.List<$core.int> i,
          [$pb.ExtensionRegistry r = $pb.ExtensionRegistry.EMPTY]) =>
      create()..mergeFromBuffer(i, r);
  factory Profile.fromJson($core.String i,
          [$pb.ExtensionRegistry r = $pb.ExtensionRegistry.EMPTY]) =>
      create()..mergeFromJson(i, r);

  static final $pb.BuilderInfo _i = $pb.BuilderInfo(
      _omitMessageNames ? '' : 'Profile',
      package: const $pb.PackageName(_omitMessageNames ? '' : 'netpilot.v1'),
      createEmptyInstance: create)
    ..aOS(1, _omitFieldNames ? '' : 'id')
    ..aOS(2, _omitFieldNames ? '' : 'sourceName')
    ..aOS(3, _omitFieldNames ? '' : 'configHash')
    ..aOS(4, _omitFieldNames ? '' : 'engine')
    ..pc<ProfileNode>(5, _omitFieldNames ? '' : 'nodes', $pb.PbFieldType.PM,
        subBuilder: ProfileNode.create)
    ..pc<ProfileProxyGroup>(
        6, _omitFieldNames ? '' : 'proxyGroups', $pb.PbFieldType.PM,
        subBuilder: ProfileProxyGroup.create)
    ..pc<ProfileRouteRule>(
        7, _omitFieldNames ? '' : 'rules', $pb.PbFieldType.PM,
        subBuilder: ProfileRouteRule.create)
    ..pPS(8, _omitFieldNames ? '' : 'warnings')
    ..a<$fixnum.Int64>(
        9, _omitFieldNames ? '' : 'contentSizeBytes', $pb.PbFieldType.OU6,
        defaultOrMaker: $fixnum.Int64.ZERO)
    ..aOS(10, _omitFieldNames ? '' : 'contentSha256')
    ..hasRequiredFields = false;

  @$core.Deprecated('Using this can add significant overhead to your binary. '
      'Use [GeneratedMessageGenericExtensions.deepCopy] instead. '
      'Will be removed in next major version')
  Profile clone() => Profile()..mergeFromMessage(this);
  @$core.Deprecated('Using this can add significant overhead to your binary. '
      'Use [GeneratedMessageGenericExtensions.rebuild] instead. '
      'Will be removed in next major version')
  Profile copyWith(void Function(Profile) updates) =>
      super.copyWith((message) => updates(message as Profile)) as Profile;

  $pb.BuilderInfo get info_ => _i;

  @$core.pragma('dart2js:noInline')
  static Profile create() => Profile._();
  Profile createEmptyInstance() => create();
  static $pb.PbList<Profile> createRepeated() => $pb.PbList<Profile>();
  @$core.pragma('dart2js:noInline')
  static Profile getDefault() =>
      _defaultInstance ??= $pb.GeneratedMessage.$_defaultFor<Profile>(create);
  static Profile? _defaultInstance;

  @$pb.TagNumber(1)
  $core.String get id => $_getSZ(0);
  @$pb.TagNumber(1)
  set id($core.String v) {
    $_setString(0, v);
  }

  @$pb.TagNumber(1)
  $core.bool hasId() => $_has(0);
  @$pb.TagNumber(1)
  void clearId() => $_clearField(1);

  @$pb.TagNumber(2)
  $core.String get sourceName => $_getSZ(1);
  @$pb.TagNumber(2)
  set sourceName($core.String v) {
    $_setString(1, v);
  }

  @$pb.TagNumber(2)
  $core.bool hasSourceName() => $_has(1);
  @$pb.TagNumber(2)
  void clearSourceName() => $_clearField(2);

  @$pb.TagNumber(3)
  $core.String get configHash => $_getSZ(2);
  @$pb.TagNumber(3)
  set configHash($core.String v) {
    $_setString(2, v);
  }

  @$pb.TagNumber(3)
  $core.bool hasConfigHash() => $_has(2);
  @$pb.TagNumber(3)
  void clearConfigHash() => $_clearField(3);

  @$pb.TagNumber(4)
  $core.String get engine => $_getSZ(3);
  @$pb.TagNumber(4)
  set engine($core.String v) {
    $_setString(3, v);
  }

  @$pb.TagNumber(4)
  $core.bool hasEngine() => $_has(3);
  @$pb.TagNumber(4)
  void clearEngine() => $_clearField(4);

  @$pb.TagNumber(5)
  $pb.PbList<ProfileNode> get nodes => $_getList(4);

  @$pb.TagNumber(6)
  $pb.PbList<ProfileProxyGroup> get proxyGroups => $_getList(5);

  @$pb.TagNumber(7)
  $pb.PbList<ProfileRouteRule> get rules => $_getList(6);

  @$pb.TagNumber(8)
  $pb.PbList<$core.String> get warnings => $_getList(7);

  @$pb.TagNumber(9)
  $fixnum.Int64 get contentSizeBytes => $_getI64(8);
  @$pb.TagNumber(9)
  set contentSizeBytes($fixnum.Int64 v) {
    $_setInt64(8, v);
  }

  @$pb.TagNumber(9)
  $core.bool hasContentSizeBytes() => $_has(8);
  @$pb.TagNumber(9)
  void clearContentSizeBytes() => $_clearField(9);

  /// Canonical "sha256:" followed by 64 lowercase hexadecimal characters,
  /// computed over the exact raw UTF-8 profile bytes.
  @$pb.TagNumber(10)
  $core.String get contentSha256 => $_getSZ(9);
  @$pb.TagNumber(10)
  set contentSha256($core.String v) {
    $_setString(9, v);
  }

  @$pb.TagNumber(10)
  $core.bool hasContentSha256() => $_has(9);
  @$pb.TagNumber(10)
  void clearContentSha256() => $_clearField(10);
}

class ProfileRecord extends $pb.GeneratedMessage {
  factory ProfileRecord({
    Profile? profile,
    $fixnum.Int64? updatedUnixSeconds,
    CompileSummary? compileSummary,
    $core.bool? active,
  }) {
    final $result = create();
    if (profile != null) {
      $result.profile = profile;
    }
    if (updatedUnixSeconds != null) {
      $result.updatedUnixSeconds = updatedUnixSeconds;
    }
    if (compileSummary != null) {
      $result.compileSummary = compileSummary;
    }
    if (active != null) {
      $result.active = active;
    }
    return $result;
  }
  ProfileRecord._() : super();
  factory ProfileRecord.fromBuffer($core.List<$core.int> i,
          [$pb.ExtensionRegistry r = $pb.ExtensionRegistry.EMPTY]) =>
      create()..mergeFromBuffer(i, r);
  factory ProfileRecord.fromJson($core.String i,
          [$pb.ExtensionRegistry r = $pb.ExtensionRegistry.EMPTY]) =>
      create()..mergeFromJson(i, r);

  static final $pb.BuilderInfo _i = $pb.BuilderInfo(
      _omitMessageNames ? '' : 'ProfileRecord',
      package: const $pb.PackageName(_omitMessageNames ? '' : 'netpilot.v1'),
      createEmptyInstance: create)
    ..aOM<Profile>(1, _omitFieldNames ? '' : 'profile',
        subBuilder: Profile.create)
    ..aInt64(3, _omitFieldNames ? '' : 'updatedUnixSeconds')
    ..aOM<CompileSummary>(4, _omitFieldNames ? '' : 'compileSummary',
        subBuilder: CompileSummary.create)
    ..aOB(5, _omitFieldNames ? '' : 'active')
    ..hasRequiredFields = false;

  @$core.Deprecated('Using this can add significant overhead to your binary. '
      'Use [GeneratedMessageGenericExtensions.deepCopy] instead. '
      'Will be removed in next major version')
  ProfileRecord clone() => ProfileRecord()..mergeFromMessage(this);
  @$core.Deprecated('Using this can add significant overhead to your binary. '
      'Use [GeneratedMessageGenericExtensions.rebuild] instead. '
      'Will be removed in next major version')
  ProfileRecord copyWith(void Function(ProfileRecord) updates) =>
      super.copyWith((message) => updates(message as ProfileRecord))
          as ProfileRecord;

  $pb.BuilderInfo get info_ => _i;

  @$core.pragma('dart2js:noInline')
  static ProfileRecord create() => ProfileRecord._();
  ProfileRecord createEmptyInstance() => create();
  static $pb.PbList<ProfileRecord> createRepeated() =>
      $pb.PbList<ProfileRecord>();
  @$core.pragma('dart2js:noInline')
  static ProfileRecord getDefault() => _defaultInstance ??=
      $pb.GeneratedMessage.$_defaultFor<ProfileRecord>(create);
  static ProfileRecord? _defaultInstance;

  @$pb.TagNumber(1)
  Profile get profile => $_getN(0);
  @$pb.TagNumber(1)
  set profile(Profile v) {
    $_setField(1, v);
  }

  @$pb.TagNumber(1)
  $core.bool hasProfile() => $_has(0);
  @$pb.TagNumber(1)
  void clearProfile() => $_clearField(1);
  @$pb.TagNumber(1)
  Profile ensureProfile() => $_ensure(0);

  @$pb.TagNumber(3)
  $fixnum.Int64 get updatedUnixSeconds => $_getI64(1);
  @$pb.TagNumber(3)
  set updatedUnixSeconds($fixnum.Int64 v) {
    $_setInt64(1, v);
  }

  @$pb.TagNumber(3)
  $core.bool hasUpdatedUnixSeconds() => $_has(1);
  @$pb.TagNumber(3)
  void clearUpdatedUnixSeconds() => $_clearField(3);

  @$pb.TagNumber(4)
  CompileSummary get compileSummary => $_getN(2);
  @$pb.TagNumber(4)
  set compileSummary(CompileSummary v) {
    $_setField(4, v);
  }

  @$pb.TagNumber(4)
  $core.bool hasCompileSummary() => $_has(2);
  @$pb.TagNumber(4)
  void clearCompileSummary() => $_clearField(4);
  @$pb.TagNumber(4)
  CompileSummary ensureCompileSummary() => $_ensure(2);

  @$pb.TagNumber(5)
  $core.bool get active => $_getBF(3);
  @$pb.TagNumber(5)
  set active($core.bool v) {
    $_setBool(3, v);
  }

  @$pb.TagNumber(5)
  $core.bool hasActive() => $_has(3);
  @$pb.TagNumber(5)
  void clearActive() => $_clearField(5);
}

class ProfileContentDescriptor extends $pb.GeneratedMessage {
  factory ProfileContentDescriptor({
    $fixnum.Int64? contentSizeBytes,
    $core.String? contentSha256,
  }) {
    final $result = create();
    if (contentSizeBytes != null) {
      $result.contentSizeBytes = contentSizeBytes;
    }
    if (contentSha256 != null) {
      $result.contentSha256 = contentSha256;
    }
    return $result;
  }
  ProfileContentDescriptor._() : super();
  factory ProfileContentDescriptor.fromBuffer($core.List<$core.int> i,
          [$pb.ExtensionRegistry r = $pb.ExtensionRegistry.EMPTY]) =>
      create()..mergeFromBuffer(i, r);
  factory ProfileContentDescriptor.fromJson($core.String i,
          [$pb.ExtensionRegistry r = $pb.ExtensionRegistry.EMPTY]) =>
      create()..mergeFromJson(i, r);

  static final $pb.BuilderInfo _i = $pb.BuilderInfo(
      _omitMessageNames ? '' : 'ProfileContentDescriptor',
      package: const $pb.PackageName(_omitMessageNames ? '' : 'netpilot.v1'),
      createEmptyInstance: create)
    ..a<$fixnum.Int64>(
        1, _omitFieldNames ? '' : 'contentSizeBytes', $pb.PbFieldType.OU6,
        defaultOrMaker: $fixnum.Int64.ZERO)
    ..aOS(2, _omitFieldNames ? '' : 'contentSha256')
    ..hasRequiredFields = false;

  @$core.Deprecated('Using this can add significant overhead to your binary. '
      'Use [GeneratedMessageGenericExtensions.deepCopy] instead. '
      'Will be removed in next major version')
  ProfileContentDescriptor clone() =>
      ProfileContentDescriptor()..mergeFromMessage(this);
  @$core.Deprecated('Using this can add significant overhead to your binary. '
      'Use [GeneratedMessageGenericExtensions.rebuild] instead. '
      'Will be removed in next major version')
  ProfileContentDescriptor copyWith(
          void Function(ProfileContentDescriptor) updates) =>
      super.copyWith((message) => updates(message as ProfileContentDescriptor))
          as ProfileContentDescriptor;

  $pb.BuilderInfo get info_ => _i;

  @$core.pragma('dart2js:noInline')
  static ProfileContentDescriptor create() => ProfileContentDescriptor._();
  ProfileContentDescriptor createEmptyInstance() => create();
  static $pb.PbList<ProfileContentDescriptor> createRepeated() =>
      $pb.PbList<ProfileContentDescriptor>();
  @$core.pragma('dart2js:noInline')
  static ProfileContentDescriptor getDefault() => _defaultInstance ??=
      $pb.GeneratedMessage.$_defaultFor<ProfileContentDescriptor>(create);
  static ProfileContentDescriptor? _defaultInstance;

  @$pb.TagNumber(1)
  $fixnum.Int64 get contentSizeBytes => $_getI64(0);
  @$pb.TagNumber(1)
  set contentSizeBytes($fixnum.Int64 v) {
    $_setInt64(0, v);
  }

  @$pb.TagNumber(1)
  $core.bool hasContentSizeBytes() => $_has(0);
  @$pb.TagNumber(1)
  void clearContentSizeBytes() => $_clearField(1);

  /// Canonical "sha256:" followed by 64 lowercase hexadecimal characters.
  @$pb.TagNumber(2)
  $core.String get contentSha256 => $_getSZ(1);
  @$pb.TagNumber(2)
  set contentSha256($core.String v) {
    $_setString(1, v);
  }

  @$pb.TagNumber(2)
  $core.bool hasContentSha256() => $_has(1);
  @$pb.TagNumber(2)
  void clearContentSha256() => $_clearField(2);
}

/// Bearer capability for one immutable Core-owned staged body. The descriptor
/// is business identity; opaque_token and lifetime are transport attachment
/// data and therefore never participate in MutationRef fingerprints.
class ProfileContentLease extends $pb.GeneratedMessage {
  factory ProfileContentLease({
    $core.String? opaqueToken,
    ProfileContentDescriptor? descriptor,
    $fixnum.Int64? createdUnixMs,
    $fixnum.Int64? expiresUnixMs,
  }) {
    final $result = create();
    if (opaqueToken != null) {
      $result.opaqueToken = opaqueToken;
    }
    if (descriptor != null) {
      $result.descriptor = descriptor;
    }
    if (createdUnixMs != null) {
      $result.createdUnixMs = createdUnixMs;
    }
    if (expiresUnixMs != null) {
      $result.expiresUnixMs = expiresUnixMs;
    }
    return $result;
  }
  ProfileContentLease._() : super();
  factory ProfileContentLease.fromBuffer($core.List<$core.int> i,
          [$pb.ExtensionRegistry r = $pb.ExtensionRegistry.EMPTY]) =>
      create()..mergeFromBuffer(i, r);
  factory ProfileContentLease.fromJson($core.String i,
          [$pb.ExtensionRegistry r = $pb.ExtensionRegistry.EMPTY]) =>
      create()..mergeFromJson(i, r);

  static final $pb.BuilderInfo _i = $pb.BuilderInfo(
      _omitMessageNames ? '' : 'ProfileContentLease',
      package: const $pb.PackageName(_omitMessageNames ? '' : 'netpilot.v1'),
      createEmptyInstance: create)
    ..aOS(1, _omitFieldNames ? '' : 'opaqueToken')
    ..aOM<ProfileContentDescriptor>(2, _omitFieldNames ? '' : 'descriptor',
        subBuilder: ProfileContentDescriptor.create)
    ..aInt64(3, _omitFieldNames ? '' : 'createdUnixMs')
    ..aInt64(4, _omitFieldNames ? '' : 'expiresUnixMs')
    ..hasRequiredFields = false;

  @$core.Deprecated('Using this can add significant overhead to your binary. '
      'Use [GeneratedMessageGenericExtensions.deepCopy] instead. '
      'Will be removed in next major version')
  ProfileContentLease clone() => ProfileContentLease()..mergeFromMessage(this);
  @$core.Deprecated('Using this can add significant overhead to your binary. '
      'Use [GeneratedMessageGenericExtensions.rebuild] instead. '
      'Will be removed in next major version')
  ProfileContentLease copyWith(void Function(ProfileContentLease) updates) =>
      super.copyWith((message) => updates(message as ProfileContentLease))
          as ProfileContentLease;

  $pb.BuilderInfo get info_ => _i;

  @$core.pragma('dart2js:noInline')
  static ProfileContentLease create() => ProfileContentLease._();
  ProfileContentLease createEmptyInstance() => create();
  static $pb.PbList<ProfileContentLease> createRepeated() =>
      $pb.PbList<ProfileContentLease>();
  @$core.pragma('dart2js:noInline')
  static ProfileContentLease getDefault() => _defaultInstance ??=
      $pb.GeneratedMessage.$_defaultFor<ProfileContentLease>(create);
  static ProfileContentLease? _defaultInstance;

  @$pb.TagNumber(1)
  $core.String get opaqueToken => $_getSZ(0);
  @$pb.TagNumber(1)
  set opaqueToken($core.String v) {
    $_setString(0, v);
  }

  @$pb.TagNumber(1)
  $core.bool hasOpaqueToken() => $_has(0);
  @$pb.TagNumber(1)
  void clearOpaqueToken() => $_clearField(1);

  @$pb.TagNumber(2)
  ProfileContentDescriptor get descriptor => $_getN(1);
  @$pb.TagNumber(2)
  set descriptor(ProfileContentDescriptor v) {
    $_setField(2, v);
  }

  @$pb.TagNumber(2)
  $core.bool hasDescriptor() => $_has(1);
  @$pb.TagNumber(2)
  void clearDescriptor() => $_clearField(2);
  @$pb.TagNumber(2)
  ProfileContentDescriptor ensureDescriptor() => $_ensure(1);

  @$pb.TagNumber(3)
  $fixnum.Int64 get createdUnixMs => $_getI64(2);
  @$pb.TagNumber(3)
  set createdUnixMs($fixnum.Int64 v) {
    $_setInt64(2, v);
  }

  @$pb.TagNumber(3)
  $core.bool hasCreatedUnixMs() => $_has(2);
  @$pb.TagNumber(3)
  void clearCreatedUnixMs() => $_clearField(3);

  @$pb.TagNumber(4)
  $fixnum.Int64 get expiresUnixMs => $_getI64(3);
  @$pb.TagNumber(4)
  set expiresUnixMs($fixnum.Int64 v) {
    $_setInt64(3, v);
  }

  @$pb.TagNumber(4)
  $core.bool hasExpiresUnixMs() => $_has(3);
  @$pb.TagNumber(4)
  void clearExpiresUnixMs() => $_clearField(4);
}

class ImportProfileRequest extends $pb.GeneratedMessage {
  factory ImportProfileRequest({
    $core.String? sourceName,
    ProfileContentDescriptor? contentDescriptor,
  }) {
    final $result = create();
    if (sourceName != null) {
      $result.sourceName = sourceName;
    }
    if (contentDescriptor != null) {
      $result.contentDescriptor = contentDescriptor;
    }
    return $result;
  }
  ImportProfileRequest._() : super();
  factory ImportProfileRequest.fromBuffer($core.List<$core.int> i,
          [$pb.ExtensionRegistry r = $pb.ExtensionRegistry.EMPTY]) =>
      create()..mergeFromBuffer(i, r);
  factory ImportProfileRequest.fromJson($core.String i,
          [$pb.ExtensionRegistry r = $pb.ExtensionRegistry.EMPTY]) =>
      create()..mergeFromJson(i, r);

  static final $pb.BuilderInfo _i = $pb.BuilderInfo(
      _omitMessageNames ? '' : 'ImportProfileRequest',
      package: const $pb.PackageName(_omitMessageNames ? '' : 'netpilot.v1'),
      createEmptyInstance: create)
    ..aOS(1, _omitFieldNames ? '' : 'sourceName')
    ..aOM<ProfileContentDescriptor>(
        3, _omitFieldNames ? '' : 'contentDescriptor',
        subBuilder: ProfileContentDescriptor.create)
    ..hasRequiredFields = false;

  @$core.Deprecated('Using this can add significant overhead to your binary. '
      'Use [GeneratedMessageGenericExtensions.deepCopy] instead. '
      'Will be removed in next major version')
  ImportProfileRequest clone() =>
      ImportProfileRequest()..mergeFromMessage(this);
  @$core.Deprecated('Using this can add significant overhead to your binary. '
      'Use [GeneratedMessageGenericExtensions.rebuild] instead. '
      'Will be removed in next major version')
  ImportProfileRequest copyWith(void Function(ImportProfileRequest) updates) =>
      super.copyWith((message) => updates(message as ImportProfileRequest))
          as ImportProfileRequest;

  $pb.BuilderInfo get info_ => _i;

  @$core.pragma('dart2js:noInline')
  static ImportProfileRequest create() => ImportProfileRequest._();
  ImportProfileRequest createEmptyInstance() => create();
  static $pb.PbList<ImportProfileRequest> createRepeated() =>
      $pb.PbList<ImportProfileRequest>();
  @$core.pragma('dart2js:noInline')
  static ImportProfileRequest getDefault() => _defaultInstance ??=
      $pb.GeneratedMessage.$_defaultFor<ImportProfileRequest>(create);
  static ImportProfileRequest? _defaultInstance;

  @$pb.TagNumber(1)
  $core.String get sourceName => $_getSZ(0);
  @$pb.TagNumber(1)
  set sourceName($core.String v) {
    $_setString(0, v);
  }

  @$pb.TagNumber(1)
  $core.bool hasSourceName() => $_has(0);
  @$pb.TagNumber(1)
  void clearSourceName() => $_clearField(1);

  @$pb.TagNumber(3)
  ProfileContentDescriptor get contentDescriptor => $_getN(1);
  @$pb.TagNumber(3)
  set contentDescriptor(ProfileContentDescriptor v) {
    $_setField(3, v);
  }

  @$pb.TagNumber(3)
  $core.bool hasContentDescriptor() => $_has(1);
  @$pb.TagNumber(3)
  void clearContentDescriptor() => $_clearField(3);
  @$pb.TagNumber(3)
  ProfileContentDescriptor ensureContentDescriptor() => $_ensure(1);
}

class ImportProfileResponse extends $pb.GeneratedMessage {
  factory ImportProfileResponse({
    Profile? profile,
  }) {
    final $result = create();
    if (profile != null) {
      $result.profile = profile;
    }
    return $result;
  }
  ImportProfileResponse._() : super();
  factory ImportProfileResponse.fromBuffer($core.List<$core.int> i,
          [$pb.ExtensionRegistry r = $pb.ExtensionRegistry.EMPTY]) =>
      create()..mergeFromBuffer(i, r);
  factory ImportProfileResponse.fromJson($core.String i,
          [$pb.ExtensionRegistry r = $pb.ExtensionRegistry.EMPTY]) =>
      create()..mergeFromJson(i, r);

  static final $pb.BuilderInfo _i = $pb.BuilderInfo(
      _omitMessageNames ? '' : 'ImportProfileResponse',
      package: const $pb.PackageName(_omitMessageNames ? '' : 'netpilot.v1'),
      createEmptyInstance: create)
    ..aOM<Profile>(1, _omitFieldNames ? '' : 'profile',
        subBuilder: Profile.create)
    ..hasRequiredFields = false;

  @$core.Deprecated('Using this can add significant overhead to your binary. '
      'Use [GeneratedMessageGenericExtensions.deepCopy] instead. '
      'Will be removed in next major version')
  ImportProfileResponse clone() =>
      ImportProfileResponse()..mergeFromMessage(this);
  @$core.Deprecated('Using this can add significant overhead to your binary. '
      'Use [GeneratedMessageGenericExtensions.rebuild] instead. '
      'Will be removed in next major version')
  ImportProfileResponse copyWith(
          void Function(ImportProfileResponse) updates) =>
      super.copyWith((message) => updates(message as ImportProfileResponse))
          as ImportProfileResponse;

  $pb.BuilderInfo get info_ => _i;

  @$core.pragma('dart2js:noInline')
  static ImportProfileResponse create() => ImportProfileResponse._();
  ImportProfileResponse createEmptyInstance() => create();
  static $pb.PbList<ImportProfileResponse> createRepeated() =>
      $pb.PbList<ImportProfileResponse>();
  @$core.pragma('dart2js:noInline')
  static ImportProfileResponse getDefault() => _defaultInstance ??=
      $pb.GeneratedMessage.$_defaultFor<ImportProfileResponse>(create);
  static ImportProfileResponse? _defaultInstance;

  @$pb.TagNumber(1)
  Profile get profile => $_getN(0);
  @$pb.TagNumber(1)
  set profile(Profile v) {
    $_setField(1, v);
  }

  @$pb.TagNumber(1)
  $core.bool hasProfile() => $_has(0);
  @$pb.TagNumber(1)
  void clearProfile() => $_clearField(1);
  @$pb.TagNumber(1)
  Profile ensureProfile() => $_ensure(0);
}

class SaveProfileRequest extends $pb.GeneratedMessage {
  factory SaveProfileRequest({
    $core.String? sourceName,
    $core.String? profileId,
    ProfileContentDescriptor? contentDescriptor,
    $core.String? expectedProfileContentSha256,
    InitialRoutingPolicySelection? initialRoutingPolicy,
    RoutingPolicyReconcileDecision? routingPolicyReconcile,
  }) {
    final $result = create();
    if (sourceName != null) {
      $result.sourceName = sourceName;
    }
    if (profileId != null) {
      $result.profileId = profileId;
    }
    if (contentDescriptor != null) {
      $result.contentDescriptor = contentDescriptor;
    }
    if (expectedProfileContentSha256 != null) {
      $result.expectedProfileContentSha256 = expectedProfileContentSha256;
    }
    if (initialRoutingPolicy != null) {
      $result.initialRoutingPolicy = initialRoutingPolicy;
    }
    if (routingPolicyReconcile != null) {
      $result.routingPolicyReconcile = routingPolicyReconcile;
    }
    return $result;
  }
  SaveProfileRequest._() : super();
  factory SaveProfileRequest.fromBuffer($core.List<$core.int> i,
          [$pb.ExtensionRegistry r = $pb.ExtensionRegistry.EMPTY]) =>
      create()..mergeFromBuffer(i, r);
  factory SaveProfileRequest.fromJson($core.String i,
          [$pb.ExtensionRegistry r = $pb.ExtensionRegistry.EMPTY]) =>
      create()..mergeFromJson(i, r);

  static final $pb.BuilderInfo _i = $pb.BuilderInfo(
      _omitMessageNames ? '' : 'SaveProfileRequest',
      package: const $pb.PackageName(_omitMessageNames ? '' : 'netpilot.v1'),
      createEmptyInstance: create)
    ..aOS(1, _omitFieldNames ? '' : 'sourceName')
    ..aOS(3, _omitFieldNames ? '' : 'profileId')
    ..aOM<ProfileContentDescriptor>(
        4, _omitFieldNames ? '' : 'contentDescriptor',
        subBuilder: ProfileContentDescriptor.create)
    ..aOS(5, _omitFieldNames ? '' : 'expectedProfileContentSha256')
    ..aOM<InitialRoutingPolicySelection>(
        6, _omitFieldNames ? '' : 'initialRoutingPolicy',
        subBuilder: InitialRoutingPolicySelection.create)
    ..aOM<RoutingPolicyReconcileDecision>(
        7, _omitFieldNames ? '' : 'routingPolicyReconcile',
        subBuilder: RoutingPolicyReconcileDecision.create)
    ..hasRequiredFields = false;

  @$core.Deprecated('Using this can add significant overhead to your binary. '
      'Use [GeneratedMessageGenericExtensions.deepCopy] instead. '
      'Will be removed in next major version')
  SaveProfileRequest clone() => SaveProfileRequest()..mergeFromMessage(this);
  @$core.Deprecated('Using this can add significant overhead to your binary. '
      'Use [GeneratedMessageGenericExtensions.rebuild] instead. '
      'Will be removed in next major version')
  SaveProfileRequest copyWith(void Function(SaveProfileRequest) updates) =>
      super.copyWith((message) => updates(message as SaveProfileRequest))
          as SaveProfileRequest;

  $pb.BuilderInfo get info_ => _i;

  @$core.pragma('dart2js:noInline')
  static SaveProfileRequest create() => SaveProfileRequest._();
  SaveProfileRequest createEmptyInstance() => create();
  static $pb.PbList<SaveProfileRequest> createRepeated() =>
      $pb.PbList<SaveProfileRequest>();
  @$core.pragma('dart2js:noInline')
  static SaveProfileRequest getDefault() => _defaultInstance ??=
      $pb.GeneratedMessage.$_defaultFor<SaveProfileRequest>(create);
  static SaveProfileRequest? _defaultInstance;

  @$pb.TagNumber(1)
  $core.String get sourceName => $_getSZ(0);
  @$pb.TagNumber(1)
  set sourceName($core.String v) {
    $_setString(0, v);
  }

  @$pb.TagNumber(1)
  $core.bool hasSourceName() => $_has(0);
  @$pb.TagNumber(1)
  void clearSourceName() => $_clearField(1);

  /// Absent creates a new stable identity. Present updates exactly this
  /// existing profile and never acts as an upsert.
  @$pb.TagNumber(3)
  $core.String get profileId => $_getSZ(1);
  @$pb.TagNumber(3)
  set profileId($core.String v) {
    $_setString(1, v);
  }

  @$pb.TagNumber(3)
  $core.bool hasProfileId() => $_has(1);
  @$pb.TagNumber(3)
  void clearProfileId() => $_clearField(3);

  @$pb.TagNumber(4)
  ProfileContentDescriptor get contentDescriptor => $_getN(2);
  @$pb.TagNumber(4)
  set contentDescriptor(ProfileContentDescriptor v) {
    $_setField(4, v);
  }

  @$pb.TagNumber(4)
  $core.bool hasContentDescriptor() => $_has(2);
  @$pb.TagNumber(4)
  void clearContentDescriptor() => $_clearField(4);
  @$pb.TagNumber(4)
  ProfileContentDescriptor ensureContentDescriptor() => $_ensure(2);

  /// Required when profile_id is present. This prevents a stale editor from
  /// silently overwriting a newer version of the same stable Profile.
  @$pb.TagNumber(5)
  $core.String get expectedProfileContentSha256 => $_getSZ(3);
  @$pb.TagNumber(5)
  set expectedProfileContentSha256($core.String v) {
    $_setString(3, v);
  }

  @$pb.TagNumber(5)
  $core.bool hasExpectedProfileContentSha256() => $_has(3);
  @$pb.TagNumber(5)
  void clearExpectedProfileContentSha256() => $_clearField(5);

  @$pb.TagNumber(6)
  InitialRoutingPolicySelection get initialRoutingPolicy => $_getN(4);
  @$pb.TagNumber(6)
  set initialRoutingPolicy(InitialRoutingPolicySelection v) {
    $_setField(6, v);
  }

  @$pb.TagNumber(6)
  $core.bool hasInitialRoutingPolicy() => $_has(4);
  @$pb.TagNumber(6)
  void clearInitialRoutingPolicy() => $_clearField(6);
  @$pb.TagNumber(6)
  InitialRoutingPolicySelection ensureInitialRoutingPolicy() => $_ensure(4);

  @$pb.TagNumber(7)
  RoutingPolicyReconcileDecision get routingPolicyReconcile => $_getN(5);
  @$pb.TagNumber(7)
  set routingPolicyReconcile(RoutingPolicyReconcileDecision v) {
    $_setField(7, v);
  }

  @$pb.TagNumber(7)
  $core.bool hasRoutingPolicyReconcile() => $_has(5);
  @$pb.TagNumber(7)
  void clearRoutingPolicyReconcile() => $_clearField(7);
  @$pb.TagNumber(7)
  RoutingPolicyReconcileDecision ensureRoutingPolicyReconcile() => $_ensure(5);
}

class SaveProfileResponse extends $pb.GeneratedMessage {
  factory SaveProfileResponse({
    $core.String? profileId,
    $0.MutationReceipt? mutation,
  }) {
    final $result = create();
    if (profileId != null) {
      $result.profileId = profileId;
    }
    if (mutation != null) {
      $result.mutation = mutation;
    }
    return $result;
  }
  SaveProfileResponse._() : super();
  factory SaveProfileResponse.fromBuffer($core.List<$core.int> i,
          [$pb.ExtensionRegistry r = $pb.ExtensionRegistry.EMPTY]) =>
      create()..mergeFromBuffer(i, r);
  factory SaveProfileResponse.fromJson($core.String i,
          [$pb.ExtensionRegistry r = $pb.ExtensionRegistry.EMPTY]) =>
      create()..mergeFromJson(i, r);

  static final $pb.BuilderInfo _i = $pb.BuilderInfo(
      _omitMessageNames ? '' : 'SaveProfileResponse',
      package: const $pb.PackageName(_omitMessageNames ? '' : 'netpilot.v1'),
      createEmptyInstance: create)
    ..aOS(1, _omitFieldNames ? '' : 'profileId')
    ..aOM<$0.MutationReceipt>(2, _omitFieldNames ? '' : 'mutation',
        subBuilder: $0.MutationReceipt.create)
    ..hasRequiredFields = false;

  @$core.Deprecated('Using this can add significant overhead to your binary. '
      'Use [GeneratedMessageGenericExtensions.deepCopy] instead. '
      'Will be removed in next major version')
  SaveProfileResponse clone() => SaveProfileResponse()..mergeFromMessage(this);
  @$core.Deprecated('Using this can add significant overhead to your binary. '
      'Use [GeneratedMessageGenericExtensions.rebuild] instead. '
      'Will be removed in next major version')
  SaveProfileResponse copyWith(void Function(SaveProfileResponse) updates) =>
      super.copyWith((message) => updates(message as SaveProfileResponse))
          as SaveProfileResponse;

  $pb.BuilderInfo get info_ => _i;

  @$core.pragma('dart2js:noInline')
  static SaveProfileResponse create() => SaveProfileResponse._();
  SaveProfileResponse createEmptyInstance() => create();
  static $pb.PbList<SaveProfileResponse> createRepeated() =>
      $pb.PbList<SaveProfileResponse>();
  @$core.pragma('dart2js:noInline')
  static SaveProfileResponse getDefault() => _defaultInstance ??=
      $pb.GeneratedMessage.$_defaultFor<SaveProfileResponse>(create);
  static SaveProfileResponse? _defaultInstance;

  @$pb.TagNumber(1)
  $core.String get profileId => $_getSZ(0);
  @$pb.TagNumber(1)
  set profileId($core.String v) {
    $_setString(0, v);
  }

  @$pb.TagNumber(1)
  $core.bool hasProfileId() => $_has(0);
  @$pb.TagNumber(1)
  void clearProfileId() => $_clearField(1);

  @$pb.TagNumber(2)
  $0.MutationReceipt get mutation => $_getN(1);
  @$pb.TagNumber(2)
  set mutation($0.MutationReceipt v) {
    $_setField(2, v);
  }

  @$pb.TagNumber(2)
  $core.bool hasMutation() => $_has(1);
  @$pb.TagNumber(2)
  void clearMutation() => $_clearField(2);
  @$pb.TagNumber(2)
  $0.MutationReceipt ensureMutation() => $_ensure(1);
}

class ListProfilesRequest extends $pb.GeneratedMessage {
  factory ListProfilesRequest({
    $core.int? pageSize,
    $core.String? pageToken,
    $0.StateVersion? minimumStateVersion,
  }) {
    final $result = create();
    if (pageSize != null) {
      $result.pageSize = pageSize;
    }
    if (pageToken != null) {
      $result.pageToken = pageToken;
    }
    if (minimumStateVersion != null) {
      $result.minimumStateVersion = minimumStateVersion;
    }
    return $result;
  }
  ListProfilesRequest._() : super();
  factory ListProfilesRequest.fromBuffer($core.List<$core.int> i,
          [$pb.ExtensionRegistry r = $pb.ExtensionRegistry.EMPTY]) =>
      create()..mergeFromBuffer(i, r);
  factory ListProfilesRequest.fromJson($core.String i,
          [$pb.ExtensionRegistry r = $pb.ExtensionRegistry.EMPTY]) =>
      create()..mergeFromJson(i, r);

  static final $pb.BuilderInfo _i = $pb.BuilderInfo(
      _omitMessageNames ? '' : 'ListProfilesRequest',
      package: const $pb.PackageName(_omitMessageNames ? '' : 'netpilot.v1'),
      createEmptyInstance: create)
    ..a<$core.int>(1, _omitFieldNames ? '' : 'pageSize', $pb.PbFieldType.OU3)
    ..aOS(2, _omitFieldNames ? '' : 'pageToken')
    ..aOM<$0.StateVersion>(3, _omitFieldNames ? '' : 'minimumStateVersion',
        subBuilder: $0.StateVersion.create)
    ..hasRequiredFields = false;

  @$core.Deprecated('Using this can add significant overhead to your binary. '
      'Use [GeneratedMessageGenericExtensions.deepCopy] instead. '
      'Will be removed in next major version')
  ListProfilesRequest clone() => ListProfilesRequest()..mergeFromMessage(this);
  @$core.Deprecated('Using this can add significant overhead to your binary. '
      'Use [GeneratedMessageGenericExtensions.rebuild] instead. '
      'Will be removed in next major version')
  ListProfilesRequest copyWith(void Function(ListProfilesRequest) updates) =>
      super.copyWith((message) => updates(message as ListProfilesRequest))
          as ListProfilesRequest;

  $pb.BuilderInfo get info_ => _i;

  @$core.pragma('dart2js:noInline')
  static ListProfilesRequest create() => ListProfilesRequest._();
  ListProfilesRequest createEmptyInstance() => create();
  static $pb.PbList<ListProfilesRequest> createRepeated() =>
      $pb.PbList<ListProfilesRequest>();
  @$core.pragma('dart2js:noInline')
  static ListProfilesRequest getDefault() => _defaultInstance ??=
      $pb.GeneratedMessage.$_defaultFor<ListProfilesRequest>(create);
  static ListProfilesRequest? _defaultInstance;

  @$pb.TagNumber(1)
  $core.int get pageSize => $_getIZ(0);
  @$pb.TagNumber(1)
  set pageSize($core.int v) {
    $_setUnsignedInt32(0, v);
  }

  @$pb.TagNumber(1)
  $core.bool hasPageSize() => $_has(0);
  @$pb.TagNumber(1)
  void clearPageSize() => $_clearField(1);

  @$pb.TagNumber(2)
  $core.String get pageToken => $_getSZ(1);
  @$pb.TagNumber(2)
  set pageToken($core.String v) {
    $_setString(1, v);
  }

  @$pb.TagNumber(2)
  $core.bool hasPageToken() => $_has(1);
  @$pb.TagNumber(2)
  void clearPageToken() => $_clearField(2);

  /// Optional causal fence for the first page. The immutable catalogue
  /// snapshot must cover this exact Core lineage and generation.
  @$pb.TagNumber(3)
  $0.StateVersion get minimumStateVersion => $_getN(2);
  @$pb.TagNumber(3)
  set minimumStateVersion($0.StateVersion v) {
    $_setField(3, v);
  }

  @$pb.TagNumber(3)
  $core.bool hasMinimumStateVersion() => $_has(2);
  @$pb.TagNumber(3)
  void clearMinimumStateVersion() => $_clearField(3);
  @$pb.TagNumber(3)
  $0.StateVersion ensureMinimumStateVersion() => $_ensure(2);
}

class ListProfilesResponse extends $pb.GeneratedMessage {
  factory ListProfilesResponse({
    $core.String? activeProfileId,
    $core.Iterable<ProfileSummary>? profiles,
    $core.String? nextPageToken,
    $0.StateVersion? stateVersion,
  }) {
    final $result = create();
    if (activeProfileId != null) {
      $result.activeProfileId = activeProfileId;
    }
    if (profiles != null) {
      $result.profiles.addAll(profiles);
    }
    if (nextPageToken != null) {
      $result.nextPageToken = nextPageToken;
    }
    if (stateVersion != null) {
      $result.stateVersion = stateVersion;
    }
    return $result;
  }
  ListProfilesResponse._() : super();
  factory ListProfilesResponse.fromBuffer($core.List<$core.int> i,
          [$pb.ExtensionRegistry r = $pb.ExtensionRegistry.EMPTY]) =>
      create()..mergeFromBuffer(i, r);
  factory ListProfilesResponse.fromJson($core.String i,
          [$pb.ExtensionRegistry r = $pb.ExtensionRegistry.EMPTY]) =>
      create()..mergeFromJson(i, r);

  static final $pb.BuilderInfo _i = $pb.BuilderInfo(
      _omitMessageNames ? '' : 'ListProfilesResponse',
      package: const $pb.PackageName(_omitMessageNames ? '' : 'netpilot.v1'),
      createEmptyInstance: create)
    ..aOS(1, _omitFieldNames ? '' : 'activeProfileId')
    ..pc<ProfileSummary>(
        2, _omitFieldNames ? '' : 'profiles', $pb.PbFieldType.PM,
        subBuilder: ProfileSummary.create)
    ..aOS(3, _omitFieldNames ? '' : 'nextPageToken')
    ..aOM<$0.StateVersion>(4, _omitFieldNames ? '' : 'stateVersion',
        subBuilder: $0.StateVersion.create)
    ..hasRequiredFields = false;

  @$core.Deprecated('Using this can add significant overhead to your binary. '
      'Use [GeneratedMessageGenericExtensions.deepCopy] instead. '
      'Will be removed in next major version')
  ListProfilesResponse clone() =>
      ListProfilesResponse()..mergeFromMessage(this);
  @$core.Deprecated('Using this can add significant overhead to your binary. '
      'Use [GeneratedMessageGenericExtensions.rebuild] instead. '
      'Will be removed in next major version')
  ListProfilesResponse copyWith(void Function(ListProfilesResponse) updates) =>
      super.copyWith((message) => updates(message as ListProfilesResponse))
          as ListProfilesResponse;

  $pb.BuilderInfo get info_ => _i;

  @$core.pragma('dart2js:noInline')
  static ListProfilesResponse create() => ListProfilesResponse._();
  ListProfilesResponse createEmptyInstance() => create();
  static $pb.PbList<ListProfilesResponse> createRepeated() =>
      $pb.PbList<ListProfilesResponse>();
  @$core.pragma('dart2js:noInline')
  static ListProfilesResponse getDefault() => _defaultInstance ??=
      $pb.GeneratedMessage.$_defaultFor<ListProfilesResponse>(create);
  static ListProfilesResponse? _defaultInstance;

  @$pb.TagNumber(1)
  $core.String get activeProfileId => $_getSZ(0);
  @$pb.TagNumber(1)
  set activeProfileId($core.String v) {
    $_setString(0, v);
  }

  @$pb.TagNumber(1)
  $core.bool hasActiveProfileId() => $_has(0);
  @$pb.TagNumber(1)
  void clearActiveProfileId() => $_clearField(1);

  @$pb.TagNumber(2)
  $pb.PbList<ProfileSummary> get profiles => $_getList(1);

  @$pb.TagNumber(3)
  $core.String get nextPageToken => $_getSZ(2);
  @$pb.TagNumber(3)
  set nextPageToken($core.String v) {
    $_setString(2, v);
  }

  @$pb.TagNumber(3)
  $core.bool hasNextPageToken() => $_has(2);
  @$pb.TagNumber(3)
  void clearNextPageToken() => $_clearField(3);

  @$pb.TagNumber(4)
  $0.StateVersion get stateVersion => $_getN(3);
  @$pb.TagNumber(4)
  set stateVersion($0.StateVersion v) {
    $_setField(4, v);
  }

  @$pb.TagNumber(4)
  $core.bool hasStateVersion() => $_has(3);
  @$pb.TagNumber(4)
  void clearStateVersion() => $_clearField(4);
  @$pb.TagNumber(4)
  $0.StateVersion ensureStateVersion() => $_ensure(3);
}

class GetProfileContentRequest extends $pb.GeneratedMessage {
  factory GetProfileContentRequest({
    $core.String? profileId,
    $core.String? expectedContentSha256,
  }) {
    final $result = create();
    if (profileId != null) {
      $result.profileId = profileId;
    }
    if (expectedContentSha256 != null) {
      $result.expectedContentSha256 = expectedContentSha256;
    }
    return $result;
  }
  GetProfileContentRequest._() : super();
  factory GetProfileContentRequest.fromBuffer($core.List<$core.int> i,
          [$pb.ExtensionRegistry r = $pb.ExtensionRegistry.EMPTY]) =>
      create()..mergeFromBuffer(i, r);
  factory GetProfileContentRequest.fromJson($core.String i,
          [$pb.ExtensionRegistry r = $pb.ExtensionRegistry.EMPTY]) =>
      create()..mergeFromJson(i, r);

  static final $pb.BuilderInfo _i = $pb.BuilderInfo(
      _omitMessageNames ? '' : 'GetProfileContentRequest',
      package: const $pb.PackageName(_omitMessageNames ? '' : 'netpilot.v1'),
      createEmptyInstance: create)
    ..aOS(1, _omitFieldNames ? '' : 'profileId')
    ..aOS(2, _omitFieldNames ? '' : 'expectedContentSha256')
    ..hasRequiredFields = false;

  @$core.Deprecated('Using this can add significant overhead to your binary. '
      'Use [GeneratedMessageGenericExtensions.deepCopy] instead. '
      'Will be removed in next major version')
  GetProfileContentRequest clone() =>
      GetProfileContentRequest()..mergeFromMessage(this);
  @$core.Deprecated('Using this can add significant overhead to your binary. '
      'Use [GeneratedMessageGenericExtensions.rebuild] instead. '
      'Will be removed in next major version')
  GetProfileContentRequest copyWith(
          void Function(GetProfileContentRequest) updates) =>
      super.copyWith((message) => updates(message as GetProfileContentRequest))
          as GetProfileContentRequest;

  $pb.BuilderInfo get info_ => _i;

  @$core.pragma('dart2js:noInline')
  static GetProfileContentRequest create() => GetProfileContentRequest._();
  GetProfileContentRequest createEmptyInstance() => create();
  static $pb.PbList<GetProfileContentRequest> createRepeated() =>
      $pb.PbList<GetProfileContentRequest>();
  @$core.pragma('dart2js:noInline')
  static GetProfileContentRequest getDefault() => _defaultInstance ??=
      $pb.GeneratedMessage.$_defaultFor<GetProfileContentRequest>(create);
  static GetProfileContentRequest? _defaultInstance;

  @$pb.TagNumber(1)
  $core.String get profileId => $_getSZ(0);
  @$pb.TagNumber(1)
  set profileId($core.String v) {
    $_setString(0, v);
  }

  @$pb.TagNumber(1)
  $core.bool hasProfileId() => $_has(0);
  @$pb.TagNumber(1)
  void clearProfileId() => $_clearField(1);

  /// Required optimistic fence copied from Profile.content_sha256.
  @$pb.TagNumber(2)
  $core.String get expectedContentSha256 => $_getSZ(1);
  @$pb.TagNumber(2)
  set expectedContentSha256($core.String v) {
    $_setString(1, v);
  }

  @$pb.TagNumber(2)
  $core.bool hasExpectedContentSha256() => $_has(1);
  @$pb.TagNumber(2)
  void clearExpectedContentSha256() => $_clearField(2);
}

class GetProfileContentResponse extends $pb.GeneratedMessage {
  factory GetProfileContentResponse({
    $core.String? profileId,
    $core.String? contentSha256,
    $fixnum.Int64? contentSizeBytes,
    $core.String? content,
    $0.StateVersion? stateVersion,
  }) {
    final $result = create();
    if (profileId != null) {
      $result.profileId = profileId;
    }
    if (contentSha256 != null) {
      $result.contentSha256 = contentSha256;
    }
    if (contentSizeBytes != null) {
      $result.contentSizeBytes = contentSizeBytes;
    }
    if (content != null) {
      $result.content = content;
    }
    if (stateVersion != null) {
      $result.stateVersion = stateVersion;
    }
    return $result;
  }
  GetProfileContentResponse._() : super();
  factory GetProfileContentResponse.fromBuffer($core.List<$core.int> i,
          [$pb.ExtensionRegistry r = $pb.ExtensionRegistry.EMPTY]) =>
      create()..mergeFromBuffer(i, r);
  factory GetProfileContentResponse.fromJson($core.String i,
          [$pb.ExtensionRegistry r = $pb.ExtensionRegistry.EMPTY]) =>
      create()..mergeFromJson(i, r);

  static final $pb.BuilderInfo _i = $pb.BuilderInfo(
      _omitMessageNames ? '' : 'GetProfileContentResponse',
      package: const $pb.PackageName(_omitMessageNames ? '' : 'netpilot.v1'),
      createEmptyInstance: create)
    ..aOS(1, _omitFieldNames ? '' : 'profileId')
    ..aOS(2, _omitFieldNames ? '' : 'contentSha256')
    ..a<$fixnum.Int64>(
        3, _omitFieldNames ? '' : 'contentSizeBytes', $pb.PbFieldType.OU6,
        defaultOrMaker: $fixnum.Int64.ZERO)
    ..aOS(4, _omitFieldNames ? '' : 'content')
    ..aOM<$0.StateVersion>(5, _omitFieldNames ? '' : 'stateVersion',
        subBuilder: $0.StateVersion.create)
    ..hasRequiredFields = false;

  @$core.Deprecated('Using this can add significant overhead to your binary. '
      'Use [GeneratedMessageGenericExtensions.deepCopy] instead. '
      'Will be removed in next major version')
  GetProfileContentResponse clone() =>
      GetProfileContentResponse()..mergeFromMessage(this);
  @$core.Deprecated('Using this can add significant overhead to your binary. '
      'Use [GeneratedMessageGenericExtensions.rebuild] instead. '
      'Will be removed in next major version')
  GetProfileContentResponse copyWith(
          void Function(GetProfileContentResponse) updates) =>
      super.copyWith((message) => updates(message as GetProfileContentResponse))
          as GetProfileContentResponse;

  $pb.BuilderInfo get info_ => _i;

  @$core.pragma('dart2js:noInline')
  static GetProfileContentResponse create() => GetProfileContentResponse._();
  GetProfileContentResponse createEmptyInstance() => create();
  static $pb.PbList<GetProfileContentResponse> createRepeated() =>
      $pb.PbList<GetProfileContentResponse>();
  @$core.pragma('dart2js:noInline')
  static GetProfileContentResponse getDefault() => _defaultInstance ??=
      $pb.GeneratedMessage.$_defaultFor<GetProfileContentResponse>(create);
  static GetProfileContentResponse? _defaultInstance;

  @$pb.TagNumber(1)
  $core.String get profileId => $_getSZ(0);
  @$pb.TagNumber(1)
  set profileId($core.String v) {
    $_setString(0, v);
  }

  @$pb.TagNumber(1)
  $core.bool hasProfileId() => $_has(0);
  @$pb.TagNumber(1)
  void clearProfileId() => $_clearField(1);

  @$pb.TagNumber(2)
  $core.String get contentSha256 => $_getSZ(1);
  @$pb.TagNumber(2)
  set contentSha256($core.String v) {
    $_setString(1, v);
  }

  @$pb.TagNumber(2)
  $core.bool hasContentSha256() => $_has(1);
  @$pb.TagNumber(2)
  void clearContentSha256() => $_clearField(2);

  @$pb.TagNumber(3)
  $fixnum.Int64 get contentSizeBytes => $_getI64(2);
  @$pb.TagNumber(3)
  set contentSizeBytes($fixnum.Int64 v) {
    $_setInt64(2, v);
  }

  @$pb.TagNumber(3)
  $core.bool hasContentSizeBytes() => $_has(2);
  @$pb.TagNumber(3)
  void clearContentSizeBytes() => $_clearField(3);

  /// Exact stored bytes decoded as UTF-8; never trimmed or normalized.
  @$pb.TagNumber(4)
  $core.String get content => $_getSZ(3);
  @$pb.TagNumber(4)
  set content($core.String v) {
    $_setString(3, v);
  }

  @$pb.TagNumber(4)
  $core.bool hasContent() => $_has(3);
  @$pb.TagNumber(4)
  void clearContent() => $_clearField(4);

  /// Core snapshot version captured with the content under one store lock.
  @$pb.TagNumber(5)
  $0.StateVersion get stateVersion => $_getN(4);
  @$pb.TagNumber(5)
  set stateVersion($0.StateVersion v) {
    $_setField(5, v);
  }

  @$pb.TagNumber(5)
  $core.bool hasStateVersion() => $_has(4);
  @$pb.TagNumber(5)
  void clearStateVersion() => $_clearField(5);
  @$pb.TagNumber(5)
  $0.StateVersion ensureStateVersion() => $_ensure(4);
}

class GetProfileDetailRequest extends $pb.GeneratedMessage {
  factory GetProfileDetailRequest({
    $core.String? profileId,
    $core.String? expectedContentSha256,
    $0.StateVersion? minimumStateVersion,
  }) {
    final $result = create();
    if (profileId != null) {
      $result.profileId = profileId;
    }
    if (expectedContentSha256 != null) {
      $result.expectedContentSha256 = expectedContentSha256;
    }
    if (minimumStateVersion != null) {
      $result.minimumStateVersion = minimumStateVersion;
    }
    return $result;
  }
  GetProfileDetailRequest._() : super();
  factory GetProfileDetailRequest.fromBuffer($core.List<$core.int> i,
          [$pb.ExtensionRegistry r = $pb.ExtensionRegistry.EMPTY]) =>
      create()..mergeFromBuffer(i, r);
  factory GetProfileDetailRequest.fromJson($core.String i,
          [$pb.ExtensionRegistry r = $pb.ExtensionRegistry.EMPTY]) =>
      create()..mergeFromJson(i, r);

  static final $pb.BuilderInfo _i = $pb.BuilderInfo(
      _omitMessageNames ? '' : 'GetProfileDetailRequest',
      package: const $pb.PackageName(_omitMessageNames ? '' : 'netpilot.v1'),
      createEmptyInstance: create)
    ..aOS(1, _omitFieldNames ? '' : 'profileId')
    ..aOS(2, _omitFieldNames ? '' : 'expectedContentSha256')
    ..aOM<$0.StateVersion>(3, _omitFieldNames ? '' : 'minimumStateVersion',
        subBuilder: $0.StateVersion.create)
    ..hasRequiredFields = false;

  @$core.Deprecated('Using this can add significant overhead to your binary. '
      'Use [GeneratedMessageGenericExtensions.deepCopy] instead. '
      'Will be removed in next major version')
  GetProfileDetailRequest clone() =>
      GetProfileDetailRequest()..mergeFromMessage(this);
  @$core.Deprecated('Using this can add significant overhead to your binary. '
      'Use [GeneratedMessageGenericExtensions.rebuild] instead. '
      'Will be removed in next major version')
  GetProfileDetailRequest copyWith(
          void Function(GetProfileDetailRequest) updates) =>
      super.copyWith((message) => updates(message as GetProfileDetailRequest))
          as GetProfileDetailRequest;

  $pb.BuilderInfo get info_ => _i;

  @$core.pragma('dart2js:noInline')
  static GetProfileDetailRequest create() => GetProfileDetailRequest._();
  GetProfileDetailRequest createEmptyInstance() => create();
  static $pb.PbList<GetProfileDetailRequest> createRepeated() =>
      $pb.PbList<GetProfileDetailRequest>();
  @$core.pragma('dart2js:noInline')
  static GetProfileDetailRequest getDefault() => _defaultInstance ??=
      $pb.GeneratedMessage.$_defaultFor<GetProfileDetailRequest>(create);
  static GetProfileDetailRequest? _defaultInstance;

  @$pb.TagNumber(1)
  $core.String get profileId => $_getSZ(0);
  @$pb.TagNumber(1)
  set profileId($core.String v) {
    $_setString(0, v);
  }

  @$pb.TagNumber(1)
  $core.bool hasProfileId() => $_has(0);
  @$pb.TagNumber(1)
  void clearProfileId() => $_clearField(1);

  @$pb.TagNumber(2)
  $core.String get expectedContentSha256 => $_getSZ(1);
  @$pb.TagNumber(2)
  set expectedContentSha256($core.String v) {
    $_setString(1, v);
  }

  @$pb.TagNumber(2)
  $core.bool hasExpectedContentSha256() => $_has(1);
  @$pb.TagNumber(2)
  void clearExpectedContentSha256() => $_clearField(2);

  @$pb.TagNumber(3)
  $0.StateVersion get minimumStateVersion => $_getN(2);
  @$pb.TagNumber(3)
  set minimumStateVersion($0.StateVersion v) {
    $_setField(3, v);
  }

  @$pb.TagNumber(3)
  $core.bool hasMinimumStateVersion() => $_has(2);
  @$pb.TagNumber(3)
  void clearMinimumStateVersion() => $_clearField(3);
  @$pb.TagNumber(3)
  $0.StateVersion ensureMinimumStateVersion() => $_ensure(2);
}

class GetProfileDetailResponse extends $pb.GeneratedMessage {
  factory GetProfileDetailResponse({
    Profile? profile,
    $fixnum.Int64? updatedUnixSeconds,
    $0.StateVersion? stateVersion,
  }) {
    final $result = create();
    if (profile != null) {
      $result.profile = profile;
    }
    if (updatedUnixSeconds != null) {
      $result.updatedUnixSeconds = updatedUnixSeconds;
    }
    if (stateVersion != null) {
      $result.stateVersion = stateVersion;
    }
    return $result;
  }
  GetProfileDetailResponse._() : super();
  factory GetProfileDetailResponse.fromBuffer($core.List<$core.int> i,
          [$pb.ExtensionRegistry r = $pb.ExtensionRegistry.EMPTY]) =>
      create()..mergeFromBuffer(i, r);
  factory GetProfileDetailResponse.fromJson($core.String i,
          [$pb.ExtensionRegistry r = $pb.ExtensionRegistry.EMPTY]) =>
      create()..mergeFromJson(i, r);

  static final $pb.BuilderInfo _i = $pb.BuilderInfo(
      _omitMessageNames ? '' : 'GetProfileDetailResponse',
      package: const $pb.PackageName(_omitMessageNames ? '' : 'netpilot.v1'),
      createEmptyInstance: create)
    ..aOM<Profile>(1, _omitFieldNames ? '' : 'profile',
        subBuilder: Profile.create)
    ..aInt64(2, _omitFieldNames ? '' : 'updatedUnixSeconds')
    ..aOM<$0.StateVersion>(3, _omitFieldNames ? '' : 'stateVersion',
        subBuilder: $0.StateVersion.create)
    ..hasRequiredFields = false;

  @$core.Deprecated('Using this can add significant overhead to your binary. '
      'Use [GeneratedMessageGenericExtensions.deepCopy] instead. '
      'Will be removed in next major version')
  GetProfileDetailResponse clone() =>
      GetProfileDetailResponse()..mergeFromMessage(this);
  @$core.Deprecated('Using this can add significant overhead to your binary. '
      'Use [GeneratedMessageGenericExtensions.rebuild] instead. '
      'Will be removed in next major version')
  GetProfileDetailResponse copyWith(
          void Function(GetProfileDetailResponse) updates) =>
      super.copyWith((message) => updates(message as GetProfileDetailResponse))
          as GetProfileDetailResponse;

  $pb.BuilderInfo get info_ => _i;

  @$core.pragma('dart2js:noInline')
  static GetProfileDetailResponse create() => GetProfileDetailResponse._();
  GetProfileDetailResponse createEmptyInstance() => create();
  static $pb.PbList<GetProfileDetailResponse> createRepeated() =>
      $pb.PbList<GetProfileDetailResponse>();
  @$core.pragma('dart2js:noInline')
  static GetProfileDetailResponse getDefault() => _defaultInstance ??=
      $pb.GeneratedMessage.$_defaultFor<GetProfileDetailResponse>(create);
  static GetProfileDetailResponse? _defaultInstance;

  @$pb.TagNumber(1)
  Profile get profile => $_getN(0);
  @$pb.TagNumber(1)
  set profile(Profile v) {
    $_setField(1, v);
  }

  @$pb.TagNumber(1)
  $core.bool hasProfile() => $_has(0);
  @$pb.TagNumber(1)
  void clearProfile() => $_clearField(1);
  @$pb.TagNumber(1)
  Profile ensureProfile() => $_ensure(0);

  @$pb.TagNumber(2)
  $fixnum.Int64 get updatedUnixSeconds => $_getI64(1);
  @$pb.TagNumber(2)
  set updatedUnixSeconds($fixnum.Int64 v) {
    $_setInt64(1, v);
  }

  @$pb.TagNumber(2)
  $core.bool hasUpdatedUnixSeconds() => $_has(1);
  @$pb.TagNumber(2)
  void clearUpdatedUnixSeconds() => $_clearField(2);

  @$pb.TagNumber(3)
  $0.StateVersion get stateVersion => $_getN(2);
  @$pb.TagNumber(3)
  set stateVersion($0.StateVersion v) {
    $_setField(3, v);
  }

  @$pb.TagNumber(3)
  $core.bool hasStateVersion() => $_has(2);
  @$pb.TagNumber(3)
  void clearStateVersion() => $_clearField(3);
  @$pb.TagNumber(3)
  $0.StateVersion ensureStateVersion() => $_ensure(2);
}

class BeginPutProfileContentRequest extends $pb.GeneratedMessage {
  factory BeginPutProfileContentRequest({
    ProfileContentLease? lease,
  }) {
    final $result = create();
    if (lease != null) {
      $result.lease = lease;
    }
    return $result;
  }
  BeginPutProfileContentRequest._() : super();
  factory BeginPutProfileContentRequest.fromBuffer($core.List<$core.int> i,
          [$pb.ExtensionRegistry r = $pb.ExtensionRegistry.EMPTY]) =>
      create()..mergeFromBuffer(i, r);
  factory BeginPutProfileContentRequest.fromJson($core.String i,
          [$pb.ExtensionRegistry r = $pb.ExtensionRegistry.EMPTY]) =>
      create()..mergeFromJson(i, r);

  static final $pb.BuilderInfo _i = $pb.BuilderInfo(
      _omitMessageNames ? '' : 'BeginPutProfileContentRequest',
      package: const $pb.PackageName(_omitMessageNames ? '' : 'netpilot.v1'),
      createEmptyInstance: create)
    ..aOM<ProfileContentLease>(1, _omitFieldNames ? '' : 'lease',
        subBuilder: ProfileContentLease.create)
    ..hasRequiredFields = false;

  @$core.Deprecated('Using this can add significant overhead to your binary. '
      'Use [GeneratedMessageGenericExtensions.deepCopy] instead. '
      'Will be removed in next major version')
  BeginPutProfileContentRequest clone() =>
      BeginPutProfileContentRequest()..mergeFromMessage(this);
  @$core.Deprecated('Using this can add significant overhead to your binary. '
      'Use [GeneratedMessageGenericExtensions.rebuild] instead. '
      'Will be removed in next major version')
  BeginPutProfileContentRequest copyWith(
          void Function(BeginPutProfileContentRequest) updates) =>
      super.copyWith(
              (message) => updates(message as BeginPutProfileContentRequest))
          as BeginPutProfileContentRequest;

  $pb.BuilderInfo get info_ => _i;

  @$core.pragma('dart2js:noInline')
  static BeginPutProfileContentRequest create() =>
      BeginPutProfileContentRequest._();
  BeginPutProfileContentRequest createEmptyInstance() => create();
  static $pb.PbList<BeginPutProfileContentRequest> createRepeated() =>
      $pb.PbList<BeginPutProfileContentRequest>();
  @$core.pragma('dart2js:noInline')
  static BeginPutProfileContentRequest getDefault() => _defaultInstance ??=
      $pb.GeneratedMessage.$_defaultFor<BeginPutProfileContentRequest>(create);
  static BeginPutProfileContentRequest? _defaultInstance;

  @$pb.TagNumber(1)
  ProfileContentLease get lease => $_getN(0);
  @$pb.TagNumber(1)
  set lease(ProfileContentLease v) {
    $_setField(1, v);
  }

  @$pb.TagNumber(1)
  $core.bool hasLease() => $_has(0);
  @$pb.TagNumber(1)
  void clearLease() => $_clearField(1);
  @$pb.TagNumber(1)
  ProfileContentLease ensureLease() => $_ensure(0);
}

class AppendPutProfileContentRequest extends $pb.GeneratedMessage {
  factory AppendPutProfileContentRequest({
    ProfileContentLease? lease,
    $fixnum.Int64? offsetBytes,
    $core.List<$core.int>? chunk,
    $core.String? chunkSha256,
  }) {
    final $result = create();
    if (lease != null) {
      $result.lease = lease;
    }
    if (offsetBytes != null) {
      $result.offsetBytes = offsetBytes;
    }
    if (chunk != null) {
      $result.chunk = chunk;
    }
    if (chunkSha256 != null) {
      $result.chunkSha256 = chunkSha256;
    }
    return $result;
  }
  AppendPutProfileContentRequest._() : super();
  factory AppendPutProfileContentRequest.fromBuffer($core.List<$core.int> i,
          [$pb.ExtensionRegistry r = $pb.ExtensionRegistry.EMPTY]) =>
      create()..mergeFromBuffer(i, r);
  factory AppendPutProfileContentRequest.fromJson($core.String i,
          [$pb.ExtensionRegistry r = $pb.ExtensionRegistry.EMPTY]) =>
      create()..mergeFromJson(i, r);

  static final $pb.BuilderInfo _i = $pb.BuilderInfo(
      _omitMessageNames ? '' : 'AppendPutProfileContentRequest',
      package: const $pb.PackageName(_omitMessageNames ? '' : 'netpilot.v1'),
      createEmptyInstance: create)
    ..aOM<ProfileContentLease>(1, _omitFieldNames ? '' : 'lease',
        subBuilder: ProfileContentLease.create)
    ..a<$fixnum.Int64>(
        2, _omitFieldNames ? '' : 'offsetBytes', $pb.PbFieldType.OU6,
        defaultOrMaker: $fixnum.Int64.ZERO)
    ..a<$core.List<$core.int>>(
        3, _omitFieldNames ? '' : 'chunk', $pb.PbFieldType.OY)
    ..aOS(4, _omitFieldNames ? '' : 'chunkSha256')
    ..hasRequiredFields = false;

  @$core.Deprecated('Using this can add significant overhead to your binary. '
      'Use [GeneratedMessageGenericExtensions.deepCopy] instead. '
      'Will be removed in next major version')
  AppendPutProfileContentRequest clone() =>
      AppendPutProfileContentRequest()..mergeFromMessage(this);
  @$core.Deprecated('Using this can add significant overhead to your binary. '
      'Use [GeneratedMessageGenericExtensions.rebuild] instead. '
      'Will be removed in next major version')
  AppendPutProfileContentRequest copyWith(
          void Function(AppendPutProfileContentRequest) updates) =>
      super.copyWith(
              (message) => updates(message as AppendPutProfileContentRequest))
          as AppendPutProfileContentRequest;

  $pb.BuilderInfo get info_ => _i;

  @$core.pragma('dart2js:noInline')
  static AppendPutProfileContentRequest create() =>
      AppendPutProfileContentRequest._();
  AppendPutProfileContentRequest createEmptyInstance() => create();
  static $pb.PbList<AppendPutProfileContentRequest> createRepeated() =>
      $pb.PbList<AppendPutProfileContentRequest>();
  @$core.pragma('dart2js:noInline')
  static AppendPutProfileContentRequest getDefault() => _defaultInstance ??=
      $pb.GeneratedMessage.$_defaultFor<AppendPutProfileContentRequest>(create);
  static AppendPutProfileContentRequest? _defaultInstance;

  @$pb.TagNumber(1)
  ProfileContentLease get lease => $_getN(0);
  @$pb.TagNumber(1)
  set lease(ProfileContentLease v) {
    $_setField(1, v);
  }

  @$pb.TagNumber(1)
  $core.bool hasLease() => $_has(0);
  @$pb.TagNumber(1)
  void clearLease() => $_clearField(1);
  @$pb.TagNumber(1)
  ProfileContentLease ensureLease() => $_ensure(0);

  @$pb.TagNumber(2)
  $fixnum.Int64 get offsetBytes => $_getI64(1);
  @$pb.TagNumber(2)
  set offsetBytes($fixnum.Int64 v) {
    $_setInt64(1, v);
  }

  @$pb.TagNumber(2)
  $core.bool hasOffsetBytes() => $_has(1);
  @$pb.TagNumber(2)
  void clearOffsetBytes() => $_clearField(2);

  @$pb.TagNumber(3)
  $core.List<$core.int> get chunk => $_getN(2);
  @$pb.TagNumber(3)
  set chunk($core.List<$core.int> v) {
    $_setBytes(2, v);
  }

  @$pb.TagNumber(3)
  $core.bool hasChunk() => $_has(2);
  @$pb.TagNumber(3)
  void clearChunk() => $_clearField(3);

  @$pb.TagNumber(4)
  $core.String get chunkSha256 => $_getSZ(3);
  @$pb.TagNumber(4)
  set chunkSha256($core.String v) {
    $_setString(3, v);
  }

  @$pb.TagNumber(4)
  $core.bool hasChunkSha256() => $_has(3);
  @$pb.TagNumber(4)
  void clearChunkSha256() => $_clearField(4);
}

class QueryPutProfileContentRequest extends $pb.GeneratedMessage {
  factory QueryPutProfileContentRequest({
    ProfileContentLease? lease,
  }) {
    final $result = create();
    if (lease != null) {
      $result.lease = lease;
    }
    return $result;
  }
  QueryPutProfileContentRequest._() : super();
  factory QueryPutProfileContentRequest.fromBuffer($core.List<$core.int> i,
          [$pb.ExtensionRegistry r = $pb.ExtensionRegistry.EMPTY]) =>
      create()..mergeFromBuffer(i, r);
  factory QueryPutProfileContentRequest.fromJson($core.String i,
          [$pb.ExtensionRegistry r = $pb.ExtensionRegistry.EMPTY]) =>
      create()..mergeFromJson(i, r);

  static final $pb.BuilderInfo _i = $pb.BuilderInfo(
      _omitMessageNames ? '' : 'QueryPutProfileContentRequest',
      package: const $pb.PackageName(_omitMessageNames ? '' : 'netpilot.v1'),
      createEmptyInstance: create)
    ..aOM<ProfileContentLease>(1, _omitFieldNames ? '' : 'lease',
        subBuilder: ProfileContentLease.create)
    ..hasRequiredFields = false;

  @$core.Deprecated('Using this can add significant overhead to your binary. '
      'Use [GeneratedMessageGenericExtensions.deepCopy] instead. '
      'Will be removed in next major version')
  QueryPutProfileContentRequest clone() =>
      QueryPutProfileContentRequest()..mergeFromMessage(this);
  @$core.Deprecated('Using this can add significant overhead to your binary. '
      'Use [GeneratedMessageGenericExtensions.rebuild] instead. '
      'Will be removed in next major version')
  QueryPutProfileContentRequest copyWith(
          void Function(QueryPutProfileContentRequest) updates) =>
      super.copyWith(
              (message) => updates(message as QueryPutProfileContentRequest))
          as QueryPutProfileContentRequest;

  $pb.BuilderInfo get info_ => _i;

  @$core.pragma('dart2js:noInline')
  static QueryPutProfileContentRequest create() =>
      QueryPutProfileContentRequest._();
  QueryPutProfileContentRequest createEmptyInstance() => create();
  static $pb.PbList<QueryPutProfileContentRequest> createRepeated() =>
      $pb.PbList<QueryPutProfileContentRequest>();
  @$core.pragma('dart2js:noInline')
  static QueryPutProfileContentRequest getDefault() => _defaultInstance ??=
      $pb.GeneratedMessage.$_defaultFor<QueryPutProfileContentRequest>(create);
  static QueryPutProfileContentRequest? _defaultInstance;

  @$pb.TagNumber(1)
  ProfileContentLease get lease => $_getN(0);
  @$pb.TagNumber(1)
  set lease(ProfileContentLease v) {
    $_setField(1, v);
  }

  @$pb.TagNumber(1)
  $core.bool hasLease() => $_has(0);
  @$pb.TagNumber(1)
  void clearLease() => $_clearField(1);
  @$pb.TagNumber(1)
  ProfileContentLease ensureLease() => $_ensure(0);
}

class FinalizePutProfileContentRequest extends $pb.GeneratedMessage {
  factory FinalizePutProfileContentRequest({
    ProfileContentLease? lease,
  }) {
    final $result = create();
    if (lease != null) {
      $result.lease = lease;
    }
    return $result;
  }
  FinalizePutProfileContentRequest._() : super();
  factory FinalizePutProfileContentRequest.fromBuffer($core.List<$core.int> i,
          [$pb.ExtensionRegistry r = $pb.ExtensionRegistry.EMPTY]) =>
      create()..mergeFromBuffer(i, r);
  factory FinalizePutProfileContentRequest.fromJson($core.String i,
          [$pb.ExtensionRegistry r = $pb.ExtensionRegistry.EMPTY]) =>
      create()..mergeFromJson(i, r);

  static final $pb.BuilderInfo _i = $pb.BuilderInfo(
      _omitMessageNames ? '' : 'FinalizePutProfileContentRequest',
      package: const $pb.PackageName(_omitMessageNames ? '' : 'netpilot.v1'),
      createEmptyInstance: create)
    ..aOM<ProfileContentLease>(1, _omitFieldNames ? '' : 'lease',
        subBuilder: ProfileContentLease.create)
    ..hasRequiredFields = false;

  @$core.Deprecated('Using this can add significant overhead to your binary. '
      'Use [GeneratedMessageGenericExtensions.deepCopy] instead. '
      'Will be removed in next major version')
  FinalizePutProfileContentRequest clone() =>
      FinalizePutProfileContentRequest()..mergeFromMessage(this);
  @$core.Deprecated('Using this can add significant overhead to your binary. '
      'Use [GeneratedMessageGenericExtensions.rebuild] instead. '
      'Will be removed in next major version')
  FinalizePutProfileContentRequest copyWith(
          void Function(FinalizePutProfileContentRequest) updates) =>
      super.copyWith(
              (message) => updates(message as FinalizePutProfileContentRequest))
          as FinalizePutProfileContentRequest;

  $pb.BuilderInfo get info_ => _i;

  @$core.pragma('dart2js:noInline')
  static FinalizePutProfileContentRequest create() =>
      FinalizePutProfileContentRequest._();
  FinalizePutProfileContentRequest createEmptyInstance() => create();
  static $pb.PbList<FinalizePutProfileContentRequest> createRepeated() =>
      $pb.PbList<FinalizePutProfileContentRequest>();
  @$core.pragma('dart2js:noInline')
  static FinalizePutProfileContentRequest getDefault() => _defaultInstance ??=
      $pb.GeneratedMessage.$_defaultFor<FinalizePutProfileContentRequest>(
          create);
  static FinalizePutProfileContentRequest? _defaultInstance;

  @$pb.TagNumber(1)
  ProfileContentLease get lease => $_getN(0);
  @$pb.TagNumber(1)
  set lease(ProfileContentLease v) {
    $_setField(1, v);
  }

  @$pb.TagNumber(1)
  $core.bool hasLease() => $_has(0);
  @$pb.TagNumber(1)
  void clearLease() => $_clearField(1);
  @$pb.TagNumber(1)
  ProfileContentLease ensureLease() => $_ensure(0);
}

class ReleasePutProfileContentRequest extends $pb.GeneratedMessage {
  factory ReleasePutProfileContentRequest({
    ProfileContentLease? lease,
  }) {
    final $result = create();
    if (lease != null) {
      $result.lease = lease;
    }
    return $result;
  }
  ReleasePutProfileContentRequest._() : super();
  factory ReleasePutProfileContentRequest.fromBuffer($core.List<$core.int> i,
          [$pb.ExtensionRegistry r = $pb.ExtensionRegistry.EMPTY]) =>
      create()..mergeFromBuffer(i, r);
  factory ReleasePutProfileContentRequest.fromJson($core.String i,
          [$pb.ExtensionRegistry r = $pb.ExtensionRegistry.EMPTY]) =>
      create()..mergeFromJson(i, r);

  static final $pb.BuilderInfo _i = $pb.BuilderInfo(
      _omitMessageNames ? '' : 'ReleasePutProfileContentRequest',
      package: const $pb.PackageName(_omitMessageNames ? '' : 'netpilot.v1'),
      createEmptyInstance: create)
    ..aOM<ProfileContentLease>(1, _omitFieldNames ? '' : 'lease',
        subBuilder: ProfileContentLease.create)
    ..hasRequiredFields = false;

  @$core.Deprecated('Using this can add significant overhead to your binary. '
      'Use [GeneratedMessageGenericExtensions.deepCopy] instead. '
      'Will be removed in next major version')
  ReleasePutProfileContentRequest clone() =>
      ReleasePutProfileContentRequest()..mergeFromMessage(this);
  @$core.Deprecated('Using this can add significant overhead to your binary. '
      'Use [GeneratedMessageGenericExtensions.rebuild] instead. '
      'Will be removed in next major version')
  ReleasePutProfileContentRequest copyWith(
          void Function(ReleasePutProfileContentRequest) updates) =>
      super.copyWith(
              (message) => updates(message as ReleasePutProfileContentRequest))
          as ReleasePutProfileContentRequest;

  $pb.BuilderInfo get info_ => _i;

  @$core.pragma('dart2js:noInline')
  static ReleasePutProfileContentRequest create() =>
      ReleasePutProfileContentRequest._();
  ReleasePutProfileContentRequest createEmptyInstance() => create();
  static $pb.PbList<ReleasePutProfileContentRequest> createRepeated() =>
      $pb.PbList<ReleasePutProfileContentRequest>();
  @$core.pragma('dart2js:noInline')
  static ReleasePutProfileContentRequest getDefault() => _defaultInstance ??=
      $pb.GeneratedMessage.$_defaultFor<ReleasePutProfileContentRequest>(
          create);
  static ReleasePutProfileContentRequest? _defaultInstance;

  @$pb.TagNumber(1)
  ProfileContentLease get lease => $_getN(0);
  @$pb.TagNumber(1)
  set lease(ProfileContentLease v) {
    $_setField(1, v);
  }

  @$pb.TagNumber(1)
  $core.bool hasLease() => $_has(0);
  @$pb.TagNumber(1)
  void clearLease() => $_clearField(1);
  @$pb.TagNumber(1)
  ProfileContentLease ensureLease() => $_ensure(0);
}

enum PutProfileContentRequest_Action {
  begin,
  append,
  query,
  finalize,
  release,
  notSet
}

class PutProfileContentRequest extends $pb.GeneratedMessage {
  factory PutProfileContentRequest({
    BeginPutProfileContentRequest? begin,
    AppendPutProfileContentRequest? append,
    QueryPutProfileContentRequest? query,
    FinalizePutProfileContentRequest? finalize,
    ReleasePutProfileContentRequest? release,
  }) {
    final $result = create();
    if (begin != null) {
      $result.begin = begin;
    }
    if (append != null) {
      $result.append = append;
    }
    if (query != null) {
      $result.query = query;
    }
    if (finalize != null) {
      $result.finalize = finalize;
    }
    if (release != null) {
      $result.release = release;
    }
    return $result;
  }
  PutProfileContentRequest._() : super();
  factory PutProfileContentRequest.fromBuffer($core.List<$core.int> i,
          [$pb.ExtensionRegistry r = $pb.ExtensionRegistry.EMPTY]) =>
      create()..mergeFromBuffer(i, r);
  factory PutProfileContentRequest.fromJson($core.String i,
          [$pb.ExtensionRegistry r = $pb.ExtensionRegistry.EMPTY]) =>
      create()..mergeFromJson(i, r);

  static const $core.Map<$core.int, PutProfileContentRequest_Action>
      _PutProfileContentRequest_ActionByTag = {
    1: PutProfileContentRequest_Action.begin,
    2: PutProfileContentRequest_Action.append,
    3: PutProfileContentRequest_Action.query,
    4: PutProfileContentRequest_Action.finalize,
    5: PutProfileContentRequest_Action.release,
    0: PutProfileContentRequest_Action.notSet
  };
  static final $pb.BuilderInfo _i = $pb.BuilderInfo(
      _omitMessageNames ? '' : 'PutProfileContentRequest',
      package: const $pb.PackageName(_omitMessageNames ? '' : 'netpilot.v1'),
      createEmptyInstance: create)
    ..oo(0, [1, 2, 3, 4, 5])
    ..aOM<BeginPutProfileContentRequest>(1, _omitFieldNames ? '' : 'begin',
        subBuilder: BeginPutProfileContentRequest.create)
    ..aOM<AppendPutProfileContentRequest>(2, _omitFieldNames ? '' : 'append',
        subBuilder: AppendPutProfileContentRequest.create)
    ..aOM<QueryPutProfileContentRequest>(3, _omitFieldNames ? '' : 'query',
        subBuilder: QueryPutProfileContentRequest.create)
    ..aOM<FinalizePutProfileContentRequest>(
        4, _omitFieldNames ? '' : 'finalize',
        subBuilder: FinalizePutProfileContentRequest.create)
    ..aOM<ReleasePutProfileContentRequest>(5, _omitFieldNames ? '' : 'release',
        subBuilder: ReleasePutProfileContentRequest.create)
    ..hasRequiredFields = false;

  @$core.Deprecated('Using this can add significant overhead to your binary. '
      'Use [GeneratedMessageGenericExtensions.deepCopy] instead. '
      'Will be removed in next major version')
  PutProfileContentRequest clone() =>
      PutProfileContentRequest()..mergeFromMessage(this);
  @$core.Deprecated('Using this can add significant overhead to your binary. '
      'Use [GeneratedMessageGenericExtensions.rebuild] instead. '
      'Will be removed in next major version')
  PutProfileContentRequest copyWith(
          void Function(PutProfileContentRequest) updates) =>
      super.copyWith((message) => updates(message as PutProfileContentRequest))
          as PutProfileContentRequest;

  $pb.BuilderInfo get info_ => _i;

  @$core.pragma('dart2js:noInline')
  static PutProfileContentRequest create() => PutProfileContentRequest._();
  PutProfileContentRequest createEmptyInstance() => create();
  static $pb.PbList<PutProfileContentRequest> createRepeated() =>
      $pb.PbList<PutProfileContentRequest>();
  @$core.pragma('dart2js:noInline')
  static PutProfileContentRequest getDefault() => _defaultInstance ??=
      $pb.GeneratedMessage.$_defaultFor<PutProfileContentRequest>(create);
  static PutProfileContentRequest? _defaultInstance;

  PutProfileContentRequest_Action whichAction() =>
      _PutProfileContentRequest_ActionByTag[$_whichOneof(0)]!;
  void clearAction() => $_clearField($_whichOneof(0));

  @$pb.TagNumber(1)
  BeginPutProfileContentRequest get begin => $_getN(0);
  @$pb.TagNumber(1)
  set begin(BeginPutProfileContentRequest v) {
    $_setField(1, v);
  }

  @$pb.TagNumber(1)
  $core.bool hasBegin() => $_has(0);
  @$pb.TagNumber(1)
  void clearBegin() => $_clearField(1);
  @$pb.TagNumber(1)
  BeginPutProfileContentRequest ensureBegin() => $_ensure(0);

  @$pb.TagNumber(2)
  AppendPutProfileContentRequest get append => $_getN(1);
  @$pb.TagNumber(2)
  set append(AppendPutProfileContentRequest v) {
    $_setField(2, v);
  }

  @$pb.TagNumber(2)
  $core.bool hasAppend() => $_has(1);
  @$pb.TagNumber(2)
  void clearAppend() => $_clearField(2);
  @$pb.TagNumber(2)
  AppendPutProfileContentRequest ensureAppend() => $_ensure(1);

  @$pb.TagNumber(3)
  QueryPutProfileContentRequest get query => $_getN(2);
  @$pb.TagNumber(3)
  set query(QueryPutProfileContentRequest v) {
    $_setField(3, v);
  }

  @$pb.TagNumber(3)
  $core.bool hasQuery() => $_has(2);
  @$pb.TagNumber(3)
  void clearQuery() => $_clearField(3);
  @$pb.TagNumber(3)
  QueryPutProfileContentRequest ensureQuery() => $_ensure(2);

  @$pb.TagNumber(4)
  FinalizePutProfileContentRequest get finalize => $_getN(3);
  @$pb.TagNumber(4)
  set finalize(FinalizePutProfileContentRequest v) {
    $_setField(4, v);
  }

  @$pb.TagNumber(4)
  $core.bool hasFinalize() => $_has(3);
  @$pb.TagNumber(4)
  void clearFinalize() => $_clearField(4);
  @$pb.TagNumber(4)
  FinalizePutProfileContentRequest ensureFinalize() => $_ensure(3);

  @$pb.TagNumber(5)
  ReleasePutProfileContentRequest get release => $_getN(4);
  @$pb.TagNumber(5)
  set release(ReleasePutProfileContentRequest v) {
    $_setField(5, v);
  }

  @$pb.TagNumber(5)
  $core.bool hasRelease() => $_has(4);
  @$pb.TagNumber(5)
  void clearRelease() => $_clearField(5);
  @$pb.TagNumber(5)
  ReleasePutProfileContentRequest ensureRelease() => $_ensure(4);
}

class PutProfileContentResponse extends $pb.GeneratedMessage {
  factory PutProfileContentResponse({
    ProfileContentLease? lease,
    PutProfileContentState? state,
    $fixnum.Int64? bytesReceived,
    $core.bool? replayed,
  }) {
    final $result = create();
    if (lease != null) {
      $result.lease = lease;
    }
    if (state != null) {
      $result.state = state;
    }
    if (bytesReceived != null) {
      $result.bytesReceived = bytesReceived;
    }
    if (replayed != null) {
      $result.replayed = replayed;
    }
    return $result;
  }
  PutProfileContentResponse._() : super();
  factory PutProfileContentResponse.fromBuffer($core.List<$core.int> i,
          [$pb.ExtensionRegistry r = $pb.ExtensionRegistry.EMPTY]) =>
      create()..mergeFromBuffer(i, r);
  factory PutProfileContentResponse.fromJson($core.String i,
          [$pb.ExtensionRegistry r = $pb.ExtensionRegistry.EMPTY]) =>
      create()..mergeFromJson(i, r);

  static final $pb.BuilderInfo _i = $pb.BuilderInfo(
      _omitMessageNames ? '' : 'PutProfileContentResponse',
      package: const $pb.PackageName(_omitMessageNames ? '' : 'netpilot.v1'),
      createEmptyInstance: create)
    ..aOM<ProfileContentLease>(1, _omitFieldNames ? '' : 'lease',
        subBuilder: ProfileContentLease.create)
    ..e<PutProfileContentState>(
        2, _omitFieldNames ? '' : 'state', $pb.PbFieldType.OE,
        defaultOrMaker:
            PutProfileContentState.PUT_PROFILE_CONTENT_STATE_UNSPECIFIED,
        valueOf: PutProfileContentState.valueOf,
        enumValues: PutProfileContentState.values)
    ..a<$fixnum.Int64>(
        3, _omitFieldNames ? '' : 'bytesReceived', $pb.PbFieldType.OU6,
        defaultOrMaker: $fixnum.Int64.ZERO)
    ..aOB(4, _omitFieldNames ? '' : 'replayed')
    ..hasRequiredFields = false;

  @$core.Deprecated('Using this can add significant overhead to your binary. '
      'Use [GeneratedMessageGenericExtensions.deepCopy] instead. '
      'Will be removed in next major version')
  PutProfileContentResponse clone() =>
      PutProfileContentResponse()..mergeFromMessage(this);
  @$core.Deprecated('Using this can add significant overhead to your binary. '
      'Use [GeneratedMessageGenericExtensions.rebuild] instead. '
      'Will be removed in next major version')
  PutProfileContentResponse copyWith(
          void Function(PutProfileContentResponse) updates) =>
      super.copyWith((message) => updates(message as PutProfileContentResponse))
          as PutProfileContentResponse;

  $pb.BuilderInfo get info_ => _i;

  @$core.pragma('dart2js:noInline')
  static PutProfileContentResponse create() => PutProfileContentResponse._();
  PutProfileContentResponse createEmptyInstance() => create();
  static $pb.PbList<PutProfileContentResponse> createRepeated() =>
      $pb.PbList<PutProfileContentResponse>();
  @$core.pragma('dart2js:noInline')
  static PutProfileContentResponse getDefault() => _defaultInstance ??=
      $pb.GeneratedMessage.$_defaultFor<PutProfileContentResponse>(create);
  static PutProfileContentResponse? _defaultInstance;

  @$pb.TagNumber(1)
  ProfileContentLease get lease => $_getN(0);
  @$pb.TagNumber(1)
  set lease(ProfileContentLease v) {
    $_setField(1, v);
  }

  @$pb.TagNumber(1)
  $core.bool hasLease() => $_has(0);
  @$pb.TagNumber(1)
  void clearLease() => $_clearField(1);
  @$pb.TagNumber(1)
  ProfileContentLease ensureLease() => $_ensure(0);

  @$pb.TagNumber(2)
  PutProfileContentState get state => $_getN(1);
  @$pb.TagNumber(2)
  set state(PutProfileContentState v) {
    $_setField(2, v);
  }

  @$pb.TagNumber(2)
  $core.bool hasState() => $_has(1);
  @$pb.TagNumber(2)
  void clearState() => $_clearField(2);

  @$pb.TagNumber(3)
  $fixnum.Int64 get bytesReceived => $_getI64(2);
  @$pb.TagNumber(3)
  set bytesReceived($fixnum.Int64 v) {
    $_setInt64(2, v);
  }

  @$pb.TagNumber(3)
  $core.bool hasBytesReceived() => $_has(2);
  @$pb.TagNumber(3)
  void clearBytesReceived() => $_clearField(3);

  @$pb.TagNumber(4)
  $core.bool get replayed => $_getBF(3);
  @$pb.TagNumber(4)
  set replayed($core.bool v) {
    $_setBool(3, v);
  }

  @$pb.TagNumber(4)
  $core.bool hasReplayed() => $_has(3);
  @$pb.TagNumber(4)
  void clearReplayed() => $_clearField(4);
}

class ActivateProfileRequest extends $pb.GeneratedMessage {
  factory ActivateProfileRequest({
    $core.String? profileId,
  }) {
    final $result = create();
    if (profileId != null) {
      $result.profileId = profileId;
    }
    return $result;
  }
  ActivateProfileRequest._() : super();
  factory ActivateProfileRequest.fromBuffer($core.List<$core.int> i,
          [$pb.ExtensionRegistry r = $pb.ExtensionRegistry.EMPTY]) =>
      create()..mergeFromBuffer(i, r);
  factory ActivateProfileRequest.fromJson($core.String i,
          [$pb.ExtensionRegistry r = $pb.ExtensionRegistry.EMPTY]) =>
      create()..mergeFromJson(i, r);

  static final $pb.BuilderInfo _i = $pb.BuilderInfo(
      _omitMessageNames ? '' : 'ActivateProfileRequest',
      package: const $pb.PackageName(_omitMessageNames ? '' : 'netpilot.v1'),
      createEmptyInstance: create)
    ..aOS(1, _omitFieldNames ? '' : 'profileId')
    ..hasRequiredFields = false;

  @$core.Deprecated('Using this can add significant overhead to your binary. '
      'Use [GeneratedMessageGenericExtensions.deepCopy] instead. '
      'Will be removed in next major version')
  ActivateProfileRequest clone() =>
      ActivateProfileRequest()..mergeFromMessage(this);
  @$core.Deprecated('Using this can add significant overhead to your binary. '
      'Use [GeneratedMessageGenericExtensions.rebuild] instead. '
      'Will be removed in next major version')
  ActivateProfileRequest copyWith(
          void Function(ActivateProfileRequest) updates) =>
      super.copyWith((message) => updates(message as ActivateProfileRequest))
          as ActivateProfileRequest;

  $pb.BuilderInfo get info_ => _i;

  @$core.pragma('dart2js:noInline')
  static ActivateProfileRequest create() => ActivateProfileRequest._();
  ActivateProfileRequest createEmptyInstance() => create();
  static $pb.PbList<ActivateProfileRequest> createRepeated() =>
      $pb.PbList<ActivateProfileRequest>();
  @$core.pragma('dart2js:noInline')
  static ActivateProfileRequest getDefault() => _defaultInstance ??=
      $pb.GeneratedMessage.$_defaultFor<ActivateProfileRequest>(create);
  static ActivateProfileRequest? _defaultInstance;

  @$pb.TagNumber(1)
  $core.String get profileId => $_getSZ(0);
  @$pb.TagNumber(1)
  set profileId($core.String v) {
    $_setString(0, v);
  }

  @$pb.TagNumber(1)
  $core.bool hasProfileId() => $_has(0);
  @$pb.TagNumber(1)
  void clearProfileId() => $_clearField(1);
}

class ActivateProfileResponse extends $pb.GeneratedMessage {
  factory ActivateProfileResponse({
    $core.String? profileId,
    $0.MutationReceipt? mutation,
  }) {
    final $result = create();
    if (profileId != null) {
      $result.profileId = profileId;
    }
    if (mutation != null) {
      $result.mutation = mutation;
    }
    return $result;
  }
  ActivateProfileResponse._() : super();
  factory ActivateProfileResponse.fromBuffer($core.List<$core.int> i,
          [$pb.ExtensionRegistry r = $pb.ExtensionRegistry.EMPTY]) =>
      create()..mergeFromBuffer(i, r);
  factory ActivateProfileResponse.fromJson($core.String i,
          [$pb.ExtensionRegistry r = $pb.ExtensionRegistry.EMPTY]) =>
      create()..mergeFromJson(i, r);

  static final $pb.BuilderInfo _i = $pb.BuilderInfo(
      _omitMessageNames ? '' : 'ActivateProfileResponse',
      package: const $pb.PackageName(_omitMessageNames ? '' : 'netpilot.v1'),
      createEmptyInstance: create)
    ..aOS(1, _omitFieldNames ? '' : 'profileId')
    ..aOM<$0.MutationReceipt>(2, _omitFieldNames ? '' : 'mutation',
        subBuilder: $0.MutationReceipt.create)
    ..hasRequiredFields = false;

  @$core.Deprecated('Using this can add significant overhead to your binary. '
      'Use [GeneratedMessageGenericExtensions.deepCopy] instead. '
      'Will be removed in next major version')
  ActivateProfileResponse clone() =>
      ActivateProfileResponse()..mergeFromMessage(this);
  @$core.Deprecated('Using this can add significant overhead to your binary. '
      'Use [GeneratedMessageGenericExtensions.rebuild] instead. '
      'Will be removed in next major version')
  ActivateProfileResponse copyWith(
          void Function(ActivateProfileResponse) updates) =>
      super.copyWith((message) => updates(message as ActivateProfileResponse))
          as ActivateProfileResponse;

  $pb.BuilderInfo get info_ => _i;

  @$core.pragma('dart2js:noInline')
  static ActivateProfileResponse create() => ActivateProfileResponse._();
  ActivateProfileResponse createEmptyInstance() => create();
  static $pb.PbList<ActivateProfileResponse> createRepeated() =>
      $pb.PbList<ActivateProfileResponse>();
  @$core.pragma('dart2js:noInline')
  static ActivateProfileResponse getDefault() => _defaultInstance ??=
      $pb.GeneratedMessage.$_defaultFor<ActivateProfileResponse>(create);
  static ActivateProfileResponse? _defaultInstance;

  @$pb.TagNumber(1)
  $core.String get profileId => $_getSZ(0);
  @$pb.TagNumber(1)
  set profileId($core.String v) {
    $_setString(0, v);
  }

  @$pb.TagNumber(1)
  $core.bool hasProfileId() => $_has(0);
  @$pb.TagNumber(1)
  void clearProfileId() => $_clearField(1);

  @$pb.TagNumber(2)
  $0.MutationReceipt get mutation => $_getN(1);
  @$pb.TagNumber(2)
  set mutation($0.MutationReceipt v) {
    $_setField(2, v);
  }

  @$pb.TagNumber(2)
  $core.bool hasMutation() => $_has(1);
  @$pb.TagNumber(2)
  void clearMutation() => $_clearField(2);
  @$pb.TagNumber(2)
  $0.MutationReceipt ensureMutation() => $_ensure(1);
}

/// ProfileCatalogMutationOwner is the exact OP105 catalogue snapshot which
/// authorized one destructive profile metadata mutation. The Core compares the
/// complete owner after reserving the durable mutation and rejects stale owners
/// terminally instead of applying a blind write.
class ProfileCatalogMutationOwner extends $pb.GeneratedMessage {
  factory ProfileCatalogMutationOwner({
    $0.StateVersion? catalogStateVersion,
    $core.String? catalogActiveProfileId,
    ProfileSummary? summary,
  }) {
    final $result = create();
    if (catalogStateVersion != null) {
      $result.catalogStateVersion = catalogStateVersion;
    }
    if (catalogActiveProfileId != null) {
      $result.catalogActiveProfileId = catalogActiveProfileId;
    }
    if (summary != null) {
      $result.summary = summary;
    }
    return $result;
  }
  ProfileCatalogMutationOwner._() : super();
  factory ProfileCatalogMutationOwner.fromBuffer($core.List<$core.int> i,
          [$pb.ExtensionRegistry r = $pb.ExtensionRegistry.EMPTY]) =>
      create()..mergeFromBuffer(i, r);
  factory ProfileCatalogMutationOwner.fromJson($core.String i,
          [$pb.ExtensionRegistry r = $pb.ExtensionRegistry.EMPTY]) =>
      create()..mergeFromJson(i, r);

  static final $pb.BuilderInfo _i = $pb.BuilderInfo(
      _omitMessageNames ? '' : 'ProfileCatalogMutationOwner',
      package: const $pb.PackageName(_omitMessageNames ? '' : 'netpilot.v1'),
      createEmptyInstance: create)
    ..aOM<$0.StateVersion>(1, _omitFieldNames ? '' : 'catalogStateVersion',
        subBuilder: $0.StateVersion.create)
    ..aOS(2, _omitFieldNames ? '' : 'catalogActiveProfileId')
    ..aOM<ProfileSummary>(3, _omitFieldNames ? '' : 'summary',
        subBuilder: ProfileSummary.create)
    ..hasRequiredFields = false;

  @$core.Deprecated('Using this can add significant overhead to your binary. '
      'Use [GeneratedMessageGenericExtensions.deepCopy] instead. '
      'Will be removed in next major version')
  ProfileCatalogMutationOwner clone() =>
      ProfileCatalogMutationOwner()..mergeFromMessage(this);
  @$core.Deprecated('Using this can add significant overhead to your binary. '
      'Use [GeneratedMessageGenericExtensions.rebuild] instead. '
      'Will be removed in next major version')
  ProfileCatalogMutationOwner copyWith(
          void Function(ProfileCatalogMutationOwner) updates) =>
      super.copyWith(
              (message) => updates(message as ProfileCatalogMutationOwner))
          as ProfileCatalogMutationOwner;

  $pb.BuilderInfo get info_ => _i;

  @$core.pragma('dart2js:noInline')
  static ProfileCatalogMutationOwner create() =>
      ProfileCatalogMutationOwner._();
  ProfileCatalogMutationOwner createEmptyInstance() => create();
  static $pb.PbList<ProfileCatalogMutationOwner> createRepeated() =>
      $pb.PbList<ProfileCatalogMutationOwner>();
  @$core.pragma('dart2js:noInline')
  static ProfileCatalogMutationOwner getDefault() => _defaultInstance ??=
      $pb.GeneratedMessage.$_defaultFor<ProfileCatalogMutationOwner>(create);
  static ProfileCatalogMutationOwner? _defaultInstance;

  @$pb.TagNumber(1)
  $0.StateVersion get catalogStateVersion => $_getN(0);
  @$pb.TagNumber(1)
  set catalogStateVersion($0.StateVersion v) {
    $_setField(1, v);
  }

  @$pb.TagNumber(1)
  $core.bool hasCatalogStateVersion() => $_has(0);
  @$pb.TagNumber(1)
  void clearCatalogStateVersion() => $_clearField(1);
  @$pb.TagNumber(1)
  $0.StateVersion ensureCatalogStateVersion() => $_ensure(0);

  @$pb.TagNumber(2)
  $core.String get catalogActiveProfileId => $_getSZ(1);
  @$pb.TagNumber(2)
  set catalogActiveProfileId($core.String v) {
    $_setString(1, v);
  }

  @$pb.TagNumber(2)
  $core.bool hasCatalogActiveProfileId() => $_has(1);
  @$pb.TagNumber(2)
  void clearCatalogActiveProfileId() => $_clearField(2);

  @$pb.TagNumber(3)
  ProfileSummary get summary => $_getN(2);
  @$pb.TagNumber(3)
  set summary(ProfileSummary v) {
    $_setField(3, v);
  }

  @$pb.TagNumber(3)
  $core.bool hasSummary() => $_has(2);
  @$pb.TagNumber(3)
  void clearSummary() => $_clearField(3);
  @$pb.TagNumber(3)
  ProfileSummary ensureSummary() => $_ensure(2);
}

class RenameProfileRequest extends $pb.GeneratedMessage {
  factory RenameProfileRequest({
    $core.String? profileId,
    $core.String? sourceName,
    ProfileCatalogMutationOwner? owner,
  }) {
    final $result = create();
    if (profileId != null) {
      $result.profileId = profileId;
    }
    if (sourceName != null) {
      $result.sourceName = sourceName;
    }
    if (owner != null) {
      $result.owner = owner;
    }
    return $result;
  }
  RenameProfileRequest._() : super();
  factory RenameProfileRequest.fromBuffer($core.List<$core.int> i,
          [$pb.ExtensionRegistry r = $pb.ExtensionRegistry.EMPTY]) =>
      create()..mergeFromBuffer(i, r);
  factory RenameProfileRequest.fromJson($core.String i,
          [$pb.ExtensionRegistry r = $pb.ExtensionRegistry.EMPTY]) =>
      create()..mergeFromJson(i, r);

  static final $pb.BuilderInfo _i = $pb.BuilderInfo(
      _omitMessageNames ? '' : 'RenameProfileRequest',
      package: const $pb.PackageName(_omitMessageNames ? '' : 'netpilot.v1'),
      createEmptyInstance: create)
    ..aOS(1, _omitFieldNames ? '' : 'profileId')
    ..aOS(2, _omitFieldNames ? '' : 'sourceName')
    ..aOM<ProfileCatalogMutationOwner>(3, _omitFieldNames ? '' : 'owner',
        subBuilder: ProfileCatalogMutationOwner.create)
    ..hasRequiredFields = false;

  @$core.Deprecated('Using this can add significant overhead to your binary. '
      'Use [GeneratedMessageGenericExtensions.deepCopy] instead. '
      'Will be removed in next major version')
  RenameProfileRequest clone() =>
      RenameProfileRequest()..mergeFromMessage(this);
  @$core.Deprecated('Using this can add significant overhead to your binary. '
      'Use [GeneratedMessageGenericExtensions.rebuild] instead. '
      'Will be removed in next major version')
  RenameProfileRequest copyWith(void Function(RenameProfileRequest) updates) =>
      super.copyWith((message) => updates(message as RenameProfileRequest))
          as RenameProfileRequest;

  $pb.BuilderInfo get info_ => _i;

  @$core.pragma('dart2js:noInline')
  static RenameProfileRequest create() => RenameProfileRequest._();
  RenameProfileRequest createEmptyInstance() => create();
  static $pb.PbList<RenameProfileRequest> createRepeated() =>
      $pb.PbList<RenameProfileRequest>();
  @$core.pragma('dart2js:noInline')
  static RenameProfileRequest getDefault() => _defaultInstance ??=
      $pb.GeneratedMessage.$_defaultFor<RenameProfileRequest>(create);
  static RenameProfileRequest? _defaultInstance;

  @$pb.TagNumber(1)
  $core.String get profileId => $_getSZ(0);
  @$pb.TagNumber(1)
  set profileId($core.String v) {
    $_setString(0, v);
  }

  @$pb.TagNumber(1)
  $core.bool hasProfileId() => $_has(0);
  @$pb.TagNumber(1)
  void clearProfileId() => $_clearField(1);

  @$pb.TagNumber(2)
  $core.String get sourceName => $_getSZ(1);
  @$pb.TagNumber(2)
  set sourceName($core.String v) {
    $_setString(1, v);
  }

  @$pb.TagNumber(2)
  $core.bool hasSourceName() => $_has(1);
  @$pb.TagNumber(2)
  void clearSourceName() => $_clearField(2);

  @$pb.TagNumber(3)
  ProfileCatalogMutationOwner get owner => $_getN(2);
  @$pb.TagNumber(3)
  set owner(ProfileCatalogMutationOwner v) {
    $_setField(3, v);
  }

  @$pb.TagNumber(3)
  $core.bool hasOwner() => $_has(2);
  @$pb.TagNumber(3)
  void clearOwner() => $_clearField(3);
  @$pb.TagNumber(3)
  ProfileCatalogMutationOwner ensureOwner() => $_ensure(2);
}

class RenameProfileResponse extends $pb.GeneratedMessage {
  factory RenameProfileResponse({
    $core.String? profileId,
    $0.MutationReceipt? mutation,
  }) {
    final $result = create();
    if (profileId != null) {
      $result.profileId = profileId;
    }
    if (mutation != null) {
      $result.mutation = mutation;
    }
    return $result;
  }
  RenameProfileResponse._() : super();
  factory RenameProfileResponse.fromBuffer($core.List<$core.int> i,
          [$pb.ExtensionRegistry r = $pb.ExtensionRegistry.EMPTY]) =>
      create()..mergeFromBuffer(i, r);
  factory RenameProfileResponse.fromJson($core.String i,
          [$pb.ExtensionRegistry r = $pb.ExtensionRegistry.EMPTY]) =>
      create()..mergeFromJson(i, r);

  static final $pb.BuilderInfo _i = $pb.BuilderInfo(
      _omitMessageNames ? '' : 'RenameProfileResponse',
      package: const $pb.PackageName(_omitMessageNames ? '' : 'netpilot.v1'),
      createEmptyInstance: create)
    ..aOS(1, _omitFieldNames ? '' : 'profileId')
    ..aOM<$0.MutationReceipt>(2, _omitFieldNames ? '' : 'mutation',
        subBuilder: $0.MutationReceipt.create)
    ..hasRequiredFields = false;

  @$core.Deprecated('Using this can add significant overhead to your binary. '
      'Use [GeneratedMessageGenericExtensions.deepCopy] instead. '
      'Will be removed in next major version')
  RenameProfileResponse clone() =>
      RenameProfileResponse()..mergeFromMessage(this);
  @$core.Deprecated('Using this can add significant overhead to your binary. '
      'Use [GeneratedMessageGenericExtensions.rebuild] instead. '
      'Will be removed in next major version')
  RenameProfileResponse copyWith(
          void Function(RenameProfileResponse) updates) =>
      super.copyWith((message) => updates(message as RenameProfileResponse))
          as RenameProfileResponse;

  $pb.BuilderInfo get info_ => _i;

  @$core.pragma('dart2js:noInline')
  static RenameProfileResponse create() => RenameProfileResponse._();
  RenameProfileResponse createEmptyInstance() => create();
  static $pb.PbList<RenameProfileResponse> createRepeated() =>
      $pb.PbList<RenameProfileResponse>();
  @$core.pragma('dart2js:noInline')
  static RenameProfileResponse getDefault() => _defaultInstance ??=
      $pb.GeneratedMessage.$_defaultFor<RenameProfileResponse>(create);
  static RenameProfileResponse? _defaultInstance;

  @$pb.TagNumber(1)
  $core.String get profileId => $_getSZ(0);
  @$pb.TagNumber(1)
  set profileId($core.String v) {
    $_setString(0, v);
  }

  @$pb.TagNumber(1)
  $core.bool hasProfileId() => $_has(0);
  @$pb.TagNumber(1)
  void clearProfileId() => $_clearField(1);

  @$pb.TagNumber(2)
  $0.MutationReceipt get mutation => $_getN(1);
  @$pb.TagNumber(2)
  set mutation($0.MutationReceipt v) {
    $_setField(2, v);
  }

  @$pb.TagNumber(2)
  $core.bool hasMutation() => $_has(1);
  @$pb.TagNumber(2)
  void clearMutation() => $_clearField(2);
  @$pb.TagNumber(2)
  $0.MutationReceipt ensureMutation() => $_ensure(1);
}

class DeleteProfileRequest extends $pb.GeneratedMessage {
  factory DeleteProfileRequest({
    $core.String? profileId,
    ProfileCatalogMutationOwner? owner,
  }) {
    final $result = create();
    if (profileId != null) {
      $result.profileId = profileId;
    }
    if (owner != null) {
      $result.owner = owner;
    }
    return $result;
  }
  DeleteProfileRequest._() : super();
  factory DeleteProfileRequest.fromBuffer($core.List<$core.int> i,
          [$pb.ExtensionRegistry r = $pb.ExtensionRegistry.EMPTY]) =>
      create()..mergeFromBuffer(i, r);
  factory DeleteProfileRequest.fromJson($core.String i,
          [$pb.ExtensionRegistry r = $pb.ExtensionRegistry.EMPTY]) =>
      create()..mergeFromJson(i, r);

  static final $pb.BuilderInfo _i = $pb.BuilderInfo(
      _omitMessageNames ? '' : 'DeleteProfileRequest',
      package: const $pb.PackageName(_omitMessageNames ? '' : 'netpilot.v1'),
      createEmptyInstance: create)
    ..aOS(1, _omitFieldNames ? '' : 'profileId')
    ..aOM<ProfileCatalogMutationOwner>(2, _omitFieldNames ? '' : 'owner',
        subBuilder: ProfileCatalogMutationOwner.create)
    ..hasRequiredFields = false;

  @$core.Deprecated('Using this can add significant overhead to your binary. '
      'Use [GeneratedMessageGenericExtensions.deepCopy] instead. '
      'Will be removed in next major version')
  DeleteProfileRequest clone() =>
      DeleteProfileRequest()..mergeFromMessage(this);
  @$core.Deprecated('Using this can add significant overhead to your binary. '
      'Use [GeneratedMessageGenericExtensions.rebuild] instead. '
      'Will be removed in next major version')
  DeleteProfileRequest copyWith(void Function(DeleteProfileRequest) updates) =>
      super.copyWith((message) => updates(message as DeleteProfileRequest))
          as DeleteProfileRequest;

  $pb.BuilderInfo get info_ => _i;

  @$core.pragma('dart2js:noInline')
  static DeleteProfileRequest create() => DeleteProfileRequest._();
  DeleteProfileRequest createEmptyInstance() => create();
  static $pb.PbList<DeleteProfileRequest> createRepeated() =>
      $pb.PbList<DeleteProfileRequest>();
  @$core.pragma('dart2js:noInline')
  static DeleteProfileRequest getDefault() => _defaultInstance ??=
      $pb.GeneratedMessage.$_defaultFor<DeleteProfileRequest>(create);
  static DeleteProfileRequest? _defaultInstance;

  @$pb.TagNumber(1)
  $core.String get profileId => $_getSZ(0);
  @$pb.TagNumber(1)
  set profileId($core.String v) {
    $_setString(0, v);
  }

  @$pb.TagNumber(1)
  $core.bool hasProfileId() => $_has(0);
  @$pb.TagNumber(1)
  void clearProfileId() => $_clearField(1);

  @$pb.TagNumber(2)
  ProfileCatalogMutationOwner get owner => $_getN(1);
  @$pb.TagNumber(2)
  set owner(ProfileCatalogMutationOwner v) {
    $_setField(2, v);
  }

  @$pb.TagNumber(2)
  $core.bool hasOwner() => $_has(1);
  @$pb.TagNumber(2)
  void clearOwner() => $_clearField(2);
  @$pb.TagNumber(2)
  ProfileCatalogMutationOwner ensureOwner() => $_ensure(1);
}

class DeleteProfileResponse extends $pb.GeneratedMessage {
  factory DeleteProfileResponse({
    $core.String? profileId,
    $0.MutationReceipt? mutation,
  }) {
    final $result = create();
    if (profileId != null) {
      $result.profileId = profileId;
    }
    if (mutation != null) {
      $result.mutation = mutation;
    }
    return $result;
  }
  DeleteProfileResponse._() : super();
  factory DeleteProfileResponse.fromBuffer($core.List<$core.int> i,
          [$pb.ExtensionRegistry r = $pb.ExtensionRegistry.EMPTY]) =>
      create()..mergeFromBuffer(i, r);
  factory DeleteProfileResponse.fromJson($core.String i,
          [$pb.ExtensionRegistry r = $pb.ExtensionRegistry.EMPTY]) =>
      create()..mergeFromJson(i, r);

  static final $pb.BuilderInfo _i = $pb.BuilderInfo(
      _omitMessageNames ? '' : 'DeleteProfileResponse',
      package: const $pb.PackageName(_omitMessageNames ? '' : 'netpilot.v1'),
      createEmptyInstance: create)
    ..aOS(1, _omitFieldNames ? '' : 'profileId')
    ..aOM<$0.MutationReceipt>(2, _omitFieldNames ? '' : 'mutation',
        subBuilder: $0.MutationReceipt.create)
    ..hasRequiredFields = false;

  @$core.Deprecated('Using this can add significant overhead to your binary. '
      'Use [GeneratedMessageGenericExtensions.deepCopy] instead. '
      'Will be removed in next major version')
  DeleteProfileResponse clone() =>
      DeleteProfileResponse()..mergeFromMessage(this);
  @$core.Deprecated('Using this can add significant overhead to your binary. '
      'Use [GeneratedMessageGenericExtensions.rebuild] instead. '
      'Will be removed in next major version')
  DeleteProfileResponse copyWith(
          void Function(DeleteProfileResponse) updates) =>
      super.copyWith((message) => updates(message as DeleteProfileResponse))
          as DeleteProfileResponse;

  $pb.BuilderInfo get info_ => _i;

  @$core.pragma('dart2js:noInline')
  static DeleteProfileResponse create() => DeleteProfileResponse._();
  DeleteProfileResponse createEmptyInstance() => create();
  static $pb.PbList<DeleteProfileResponse> createRepeated() =>
      $pb.PbList<DeleteProfileResponse>();
  @$core.pragma('dart2js:noInline')
  static DeleteProfileResponse getDefault() => _defaultInstance ??=
      $pb.GeneratedMessage.$_defaultFor<DeleteProfileResponse>(create);
  static DeleteProfileResponse? _defaultInstance;

  @$pb.TagNumber(1)
  $core.String get profileId => $_getSZ(0);
  @$pb.TagNumber(1)
  set profileId($core.String v) {
    $_setString(0, v);
  }

  @$pb.TagNumber(1)
  $core.bool hasProfileId() => $_has(0);
  @$pb.TagNumber(1)
  void clearProfileId() => $_clearField(1);

  @$pb.TagNumber(2)
  $0.MutationReceipt get mutation => $_getN(1);
  @$pb.TagNumber(2)
  set mutation($0.MutationReceipt v) {
    $_setField(2, v);
  }

  @$pb.TagNumber(2)
  $core.bool hasMutation() => $_has(1);
  @$pb.TagNumber(2)
  void clearMutation() => $_clearField(2);
  @$pb.TagNumber(2)
  $0.MutationReceipt ensureMutation() => $_ensure(1);
}

class PathRef extends $pb.GeneratedMessage {
  factory PathRef({
    PathType? type,
    $core.String? name,
  }) {
    final $result = create();
    if (type != null) {
      $result.type = type;
    }
    if (name != null) {
      $result.name = name;
    }
    return $result;
  }
  PathRef._() : super();
  factory PathRef.fromBuffer($core.List<$core.int> i,
          [$pb.ExtensionRegistry r = $pb.ExtensionRegistry.EMPTY]) =>
      create()..mergeFromBuffer(i, r);
  factory PathRef.fromJson($core.String i,
          [$pb.ExtensionRegistry r = $pb.ExtensionRegistry.EMPTY]) =>
      create()..mergeFromJson(i, r);

  static final $pb.BuilderInfo _i = $pb.BuilderInfo(
      _omitMessageNames ? '' : 'PathRef',
      package: const $pb.PackageName(_omitMessageNames ? '' : 'netpilot.v1'),
      createEmptyInstance: create)
    ..e<PathType>(1, _omitFieldNames ? '' : 'type', $pb.PbFieldType.OE,
        defaultOrMaker: PathType.PATH_TYPE_UNSPECIFIED,
        valueOf: PathType.valueOf,
        enumValues: PathType.values)
    ..aOS(2, _omitFieldNames ? '' : 'name')
    ..hasRequiredFields = false;

  @$core.Deprecated('Using this can add significant overhead to your binary. '
      'Use [GeneratedMessageGenericExtensions.deepCopy] instead. '
      'Will be removed in next major version')
  PathRef clone() => PathRef()..mergeFromMessage(this);
  @$core.Deprecated('Using this can add significant overhead to your binary. '
      'Use [GeneratedMessageGenericExtensions.rebuild] instead. '
      'Will be removed in next major version')
  PathRef copyWith(void Function(PathRef) updates) =>
      super.copyWith((message) => updates(message as PathRef)) as PathRef;

  $pb.BuilderInfo get info_ => _i;

  @$core.pragma('dart2js:noInline')
  static PathRef create() => PathRef._();
  PathRef createEmptyInstance() => create();
  static $pb.PbList<PathRef> createRepeated() => $pb.PbList<PathRef>();
  @$core.pragma('dart2js:noInline')
  static PathRef getDefault() =>
      _defaultInstance ??= $pb.GeneratedMessage.$_defaultFor<PathRef>(create);
  static PathRef? _defaultInstance;

  @$pb.TagNumber(1)
  PathType get type => $_getN(0);
  @$pb.TagNumber(1)
  set type(PathType v) {
    $_setField(1, v);
  }

  @$pb.TagNumber(1)
  $core.bool hasType() => $_has(0);
  @$pb.TagNumber(1)
  void clearType() => $_clearField(1);

  @$pb.TagNumber(2)
  $core.String get name => $_getSZ(1);
  @$pb.TagNumber(2)
  set name($core.String v) {
    $_setString(1, v);
  }

  @$pb.TagNumber(2)
  $core.bool hasName() => $_has(1);
  @$pb.TagNumber(2)
  void clearName() => $_clearField(2);
}

class RuntimePolicy extends $pb.GeneratedMessage {
  factory RuntimePolicy({
    $core.String? profileId,
    $core.bool? enabled,
    $core.Iterable<PathRef>? candidatePaths,
    RuntimeStrategy? strategy,
    RuntimeLogLevel? logLevel,
    $fixnum.Int64? cacheTtlSeconds,
    $core.int? suspectThreshold,
    $core.int? probeTimeoutMs,
    $core.String? probeExpected,
    $fixnum.Int64? bandwidthBytes,
  }) {
    final $result = create();
    if (profileId != null) {
      $result.profileId = profileId;
    }
    if (enabled != null) {
      $result.enabled = enabled;
    }
    if (candidatePaths != null) {
      $result.candidatePaths.addAll(candidatePaths);
    }
    if (strategy != null) {
      $result.strategy = strategy;
    }
    if (logLevel != null) {
      $result.logLevel = logLevel;
    }
    if (cacheTtlSeconds != null) {
      $result.cacheTtlSeconds = cacheTtlSeconds;
    }
    if (suspectThreshold != null) {
      $result.suspectThreshold = suspectThreshold;
    }
    if (probeTimeoutMs != null) {
      $result.probeTimeoutMs = probeTimeoutMs;
    }
    if (probeExpected != null) {
      $result.probeExpected = probeExpected;
    }
    if (bandwidthBytes != null) {
      $result.bandwidthBytes = bandwidthBytes;
    }
    return $result;
  }
  RuntimePolicy._() : super();
  factory RuntimePolicy.fromBuffer($core.List<$core.int> i,
          [$pb.ExtensionRegistry r = $pb.ExtensionRegistry.EMPTY]) =>
      create()..mergeFromBuffer(i, r);
  factory RuntimePolicy.fromJson($core.String i,
          [$pb.ExtensionRegistry r = $pb.ExtensionRegistry.EMPTY]) =>
      create()..mergeFromJson(i, r);

  static final $pb.BuilderInfo _i = $pb.BuilderInfo(
      _omitMessageNames ? '' : 'RuntimePolicy',
      package: const $pb.PackageName(_omitMessageNames ? '' : 'netpilot.v1'),
      createEmptyInstance: create)
    ..aOS(1, _omitFieldNames ? '' : 'profileId')
    ..aOB(2, _omitFieldNames ? '' : 'enabled')
    ..pc<PathRef>(
        3, _omitFieldNames ? '' : 'candidatePaths', $pb.PbFieldType.PM,
        subBuilder: PathRef.create)
    ..e<RuntimeStrategy>(
        4, _omitFieldNames ? '' : 'strategy', $pb.PbFieldType.OE,
        defaultOrMaker: RuntimeStrategy.RUNTIME_STRATEGY_UNSPECIFIED,
        valueOf: RuntimeStrategy.valueOf,
        enumValues: RuntimeStrategy.values)
    ..e<RuntimeLogLevel>(
        5, _omitFieldNames ? '' : 'logLevel', $pb.PbFieldType.OE,
        defaultOrMaker: RuntimeLogLevel.RUNTIME_LOG_LEVEL_UNSPECIFIED,
        valueOf: RuntimeLogLevel.valueOf,
        enumValues: RuntimeLogLevel.values)
    ..aInt64(6, _omitFieldNames ? '' : 'cacheTtlSeconds')
    ..a<$core.int>(
        7, _omitFieldNames ? '' : 'suspectThreshold', $pb.PbFieldType.OU3)
    ..a<$core.int>(
        8, _omitFieldNames ? '' : 'probeTimeoutMs', $pb.PbFieldType.OU3)
    ..aOS(9, _omitFieldNames ? '' : 'probeExpected')
    ..aInt64(10, _omitFieldNames ? '' : 'bandwidthBytes')
    ..hasRequiredFields = false;

  @$core.Deprecated('Using this can add significant overhead to your binary. '
      'Use [GeneratedMessageGenericExtensions.deepCopy] instead. '
      'Will be removed in next major version')
  RuntimePolicy clone() => RuntimePolicy()..mergeFromMessage(this);
  @$core.Deprecated('Using this can add significant overhead to your binary. '
      'Use [GeneratedMessageGenericExtensions.rebuild] instead. '
      'Will be removed in next major version')
  RuntimePolicy copyWith(void Function(RuntimePolicy) updates) =>
      super.copyWith((message) => updates(message as RuntimePolicy))
          as RuntimePolicy;

  $pb.BuilderInfo get info_ => _i;

  @$core.pragma('dart2js:noInline')
  static RuntimePolicy create() => RuntimePolicy._();
  RuntimePolicy createEmptyInstance() => create();
  static $pb.PbList<RuntimePolicy> createRepeated() =>
      $pb.PbList<RuntimePolicy>();
  @$core.pragma('dart2js:noInline')
  static RuntimePolicy getDefault() => _defaultInstance ??=
      $pb.GeneratedMessage.$_defaultFor<RuntimePolicy>(create);
  static RuntimePolicy? _defaultInstance;

  @$pb.TagNumber(1)
  $core.String get profileId => $_getSZ(0);
  @$pb.TagNumber(1)
  set profileId($core.String v) {
    $_setString(0, v);
  }

  @$pb.TagNumber(1)
  $core.bool hasProfileId() => $_has(0);
  @$pb.TagNumber(1)
  void clearProfileId() => $_clearField(1);

  @$pb.TagNumber(2)
  $core.bool get enabled => $_getBF(1);
  @$pb.TagNumber(2)
  set enabled($core.bool v) {
    $_setBool(1, v);
  }

  @$pb.TagNumber(2)
  $core.bool hasEnabled() => $_has(1);
  @$pb.TagNumber(2)
  void clearEnabled() => $_clearField(2);

  @$pb.TagNumber(3)
  $pb.PbList<PathRef> get candidatePaths => $_getList(2);

  @$pb.TagNumber(4)
  RuntimeStrategy get strategy => $_getN(3);
  @$pb.TagNumber(4)
  set strategy(RuntimeStrategy v) {
    $_setField(4, v);
  }

  @$pb.TagNumber(4)
  $core.bool hasStrategy() => $_has(3);
  @$pb.TagNumber(4)
  void clearStrategy() => $_clearField(4);

  @$pb.TagNumber(5)
  RuntimeLogLevel get logLevel => $_getN(4);
  @$pb.TagNumber(5)
  set logLevel(RuntimeLogLevel v) {
    $_setField(5, v);
  }

  @$pb.TagNumber(5)
  $core.bool hasLogLevel() => $_has(4);
  @$pb.TagNumber(5)
  void clearLogLevel() => $_clearField(5);

  @$pb.TagNumber(6)
  $fixnum.Int64 get cacheTtlSeconds => $_getI64(5);
  @$pb.TagNumber(6)
  set cacheTtlSeconds($fixnum.Int64 v) {
    $_setInt64(5, v);
  }

  @$pb.TagNumber(6)
  $core.bool hasCacheTtlSeconds() => $_has(5);
  @$pb.TagNumber(6)
  void clearCacheTtlSeconds() => $_clearField(6);

  @$pb.TagNumber(7)
  $core.int get suspectThreshold => $_getIZ(6);
  @$pb.TagNumber(7)
  set suspectThreshold($core.int v) {
    $_setUnsignedInt32(6, v);
  }

  @$pb.TagNumber(7)
  $core.bool hasSuspectThreshold() => $_has(6);
  @$pb.TagNumber(7)
  void clearSuspectThreshold() => $_clearField(7);

  @$pb.TagNumber(8)
  $core.int get probeTimeoutMs => $_getIZ(7);
  @$pb.TagNumber(8)
  set probeTimeoutMs($core.int v) {
    $_setUnsignedInt32(7, v);
  }

  @$pb.TagNumber(8)
  $core.bool hasProbeTimeoutMs() => $_has(7);
  @$pb.TagNumber(8)
  void clearProbeTimeoutMs() => $_clearField(8);

  @$pb.TagNumber(9)
  $core.String get probeExpected => $_getSZ(8);
  @$pb.TagNumber(9)
  set probeExpected($core.String v) {
    $_setString(8, v);
  }

  @$pb.TagNumber(9)
  $core.bool hasProbeExpected() => $_has(8);
  @$pb.TagNumber(9)
  void clearProbeExpected() => $_clearField(9);

  @$pb.TagNumber(10)
  $fixnum.Int64 get bandwidthBytes => $_getI64(9);
  @$pb.TagNumber(10)
  set bandwidthBytes($fixnum.Int64 v) {
    $_setInt64(9, v);
  }

  @$pb.TagNumber(10)
  $core.bool hasBandwidthBytes() => $_has(9);
  @$pb.TagNumber(10)
  void clearBandwidthBytes() => $_clearField(10);
}

class BuiltInPolicyRef extends $pb.GeneratedMessage {
  factory BuiltInPolicyRef({
    $core.String? id,
    $core.int? version,
  }) {
    final $result = create();
    if (id != null) {
      $result.id = id;
    }
    if (version != null) {
      $result.version = version;
    }
    return $result;
  }
  BuiltInPolicyRef._() : super();
  factory BuiltInPolicyRef.fromBuffer($core.List<$core.int> i,
          [$pb.ExtensionRegistry r = $pb.ExtensionRegistry.EMPTY]) =>
      create()..mergeFromBuffer(i, r);
  factory BuiltInPolicyRef.fromJson($core.String i,
          [$pb.ExtensionRegistry r = $pb.ExtensionRegistry.EMPTY]) =>
      create()..mergeFromJson(i, r);

  static final $pb.BuilderInfo _i = $pb.BuilderInfo(
      _omitMessageNames ? '' : 'BuiltInPolicyRef',
      package: const $pb.PackageName(_omitMessageNames ? '' : 'netpilot.v1'),
      createEmptyInstance: create)
    ..aOS(1, _omitFieldNames ? '' : 'id')
    ..a<$core.int>(2, _omitFieldNames ? '' : 'version', $pb.PbFieldType.OU3)
    ..hasRequiredFields = false;

  @$core.Deprecated('Using this can add significant overhead to your binary. '
      'Use [GeneratedMessageGenericExtensions.deepCopy] instead. '
      'Will be removed in next major version')
  BuiltInPolicyRef clone() => BuiltInPolicyRef()..mergeFromMessage(this);
  @$core.Deprecated('Using this can add significant overhead to your binary. '
      'Use [GeneratedMessageGenericExtensions.rebuild] instead. '
      'Will be removed in next major version')
  BuiltInPolicyRef copyWith(void Function(BuiltInPolicyRef) updates) =>
      super.copyWith((message) => updates(message as BuiltInPolicyRef))
          as BuiltInPolicyRef;

  $pb.BuilderInfo get info_ => _i;

  @$core.pragma('dart2js:noInline')
  static BuiltInPolicyRef create() => BuiltInPolicyRef._();
  BuiltInPolicyRef createEmptyInstance() => create();
  static $pb.PbList<BuiltInPolicyRef> createRepeated() =>
      $pb.PbList<BuiltInPolicyRef>();
  @$core.pragma('dart2js:noInline')
  static BuiltInPolicyRef getDefault() => _defaultInstance ??=
      $pb.GeneratedMessage.$_defaultFor<BuiltInPolicyRef>(create);
  static BuiltInPolicyRef? _defaultInstance;

  @$pb.TagNumber(1)
  $core.String get id => $_getSZ(0);
  @$pb.TagNumber(1)
  set id($core.String v) {
    $_setString(0, v);
  }

  @$pb.TagNumber(1)
  $core.bool hasId() => $_has(0);
  @$pb.TagNumber(1)
  void clearId() => $_clearField(1);

  @$pb.TagNumber(2)
  $core.int get version => $_getIZ(1);
  @$pb.TagNumber(2)
  set version($core.int v) {
    $_setUnsignedInt32(1, v);
  }

  @$pb.TagNumber(2)
  $core.bool hasVersion() => $_has(1);
  @$pb.TagNumber(2)
  void clearVersion() => $_clearField(2);
}

class RoutingPolicyIssue extends $pb.GeneratedMessage {
  factory RoutingPolicyIssue({
    $core.String? code,
    $core.String? messageKey,
    $core.String? field_3,
    PathRef? path,
  }) {
    final $result = create();
    if (code != null) {
      $result.code = code;
    }
    if (messageKey != null) {
      $result.messageKey = messageKey;
    }
    if (field_3 != null) {
      $result.field_3 = field_3;
    }
    if (path != null) {
      $result.path = path;
    }
    return $result;
  }
  RoutingPolicyIssue._() : super();
  factory RoutingPolicyIssue.fromBuffer($core.List<$core.int> i,
          [$pb.ExtensionRegistry r = $pb.ExtensionRegistry.EMPTY]) =>
      create()..mergeFromBuffer(i, r);
  factory RoutingPolicyIssue.fromJson($core.String i,
          [$pb.ExtensionRegistry r = $pb.ExtensionRegistry.EMPTY]) =>
      create()..mergeFromJson(i, r);

  static final $pb.BuilderInfo _i = $pb.BuilderInfo(
      _omitMessageNames ? '' : 'RoutingPolicyIssue',
      package: const $pb.PackageName(_omitMessageNames ? '' : 'netpilot.v1'),
      createEmptyInstance: create)
    ..aOS(1, _omitFieldNames ? '' : 'code')
    ..aOS(2, _omitFieldNames ? '' : 'messageKey')
    ..aOS(3, _omitFieldNames ? '' : 'field')
    ..aOM<PathRef>(4, _omitFieldNames ? '' : 'path', subBuilder: PathRef.create)
    ..hasRequiredFields = false;

  @$core.Deprecated('Using this can add significant overhead to your binary. '
      'Use [GeneratedMessageGenericExtensions.deepCopy] instead. '
      'Will be removed in next major version')
  RoutingPolicyIssue clone() => RoutingPolicyIssue()..mergeFromMessage(this);
  @$core.Deprecated('Using this can add significant overhead to your binary. '
      'Use [GeneratedMessageGenericExtensions.rebuild] instead. '
      'Will be removed in next major version')
  RoutingPolicyIssue copyWith(void Function(RoutingPolicyIssue) updates) =>
      super.copyWith((message) => updates(message as RoutingPolicyIssue))
          as RoutingPolicyIssue;

  $pb.BuilderInfo get info_ => _i;

  @$core.pragma('dart2js:noInline')
  static RoutingPolicyIssue create() => RoutingPolicyIssue._();
  RoutingPolicyIssue createEmptyInstance() => create();
  static $pb.PbList<RoutingPolicyIssue> createRepeated() =>
      $pb.PbList<RoutingPolicyIssue>();
  @$core.pragma('dart2js:noInline')
  static RoutingPolicyIssue getDefault() => _defaultInstance ??=
      $pb.GeneratedMessage.$_defaultFor<RoutingPolicyIssue>(create);
  static RoutingPolicyIssue? _defaultInstance;

  @$pb.TagNumber(1)
  $core.String get code => $_getSZ(0);
  @$pb.TagNumber(1)
  set code($core.String v) {
    $_setString(0, v);
  }

  @$pb.TagNumber(1)
  $core.bool hasCode() => $_has(0);
  @$pb.TagNumber(1)
  void clearCode() => $_clearField(1);

  @$pb.TagNumber(2)
  $core.String get messageKey => $_getSZ(1);
  @$pb.TagNumber(2)
  set messageKey($core.String v) {
    $_setString(1, v);
  }

  @$pb.TagNumber(2)
  $core.bool hasMessageKey() => $_has(1);
  @$pb.TagNumber(2)
  void clearMessageKey() => $_clearField(2);

  @$pb.TagNumber(3)
  $core.String get field_3 => $_getSZ(2);
  @$pb.TagNumber(3)
  set field_3($core.String v) {
    $_setString(2, v);
  }

  @$pb.TagNumber(3)
  $core.bool hasField_3() => $_has(2);
  @$pb.TagNumber(3)
  void clearField_3() => $_clearField(3);

  @$pb.TagNumber(4)
  PathRef get path => $_getN(3);
  @$pb.TagNumber(4)
  set path(PathRef v) {
    $_setField(4, v);
  }

  @$pb.TagNumber(4)
  $core.bool hasPath() => $_has(3);
  @$pb.TagNumber(4)
  void clearPath() => $_clearField(4);
  @$pb.TagNumber(4)
  PathRef ensurePath() => $_ensure(3);
}

class RoutingPolicyBundle extends $pb.GeneratedMessage {
  factory RoutingPolicyBundle({
    $core.String? profileId,
    RoutingPolicyMode? mode,
    BuiltInPolicyRef? builtIn,
    RuntimePolicy? runtimePolicy,
    $core.bool? dynamicRulesEnabled,
    $core.String? policySha256,
    $core.String? resolvedProfileContentSha256,
    RoutingPolicyCompatibility? compatibility,
    $core.Iterable<RoutingPolicyIssue>? issues,
    RoutingPolicyMigrationState? migrationState,
  }) {
    final $result = create();
    if (profileId != null) {
      $result.profileId = profileId;
    }
    if (mode != null) {
      $result.mode = mode;
    }
    if (builtIn != null) {
      $result.builtIn = builtIn;
    }
    if (runtimePolicy != null) {
      $result.runtimePolicy = runtimePolicy;
    }
    if (dynamicRulesEnabled != null) {
      $result.dynamicRulesEnabled = dynamicRulesEnabled;
    }
    if (policySha256 != null) {
      $result.policySha256 = policySha256;
    }
    if (resolvedProfileContentSha256 != null) {
      $result.resolvedProfileContentSha256 = resolvedProfileContentSha256;
    }
    if (compatibility != null) {
      $result.compatibility = compatibility;
    }
    if (issues != null) {
      $result.issues.addAll(issues);
    }
    if (migrationState != null) {
      $result.migrationState = migrationState;
    }
    return $result;
  }
  RoutingPolicyBundle._() : super();
  factory RoutingPolicyBundle.fromBuffer($core.List<$core.int> i,
          [$pb.ExtensionRegistry r = $pb.ExtensionRegistry.EMPTY]) =>
      create()..mergeFromBuffer(i, r);
  factory RoutingPolicyBundle.fromJson($core.String i,
          [$pb.ExtensionRegistry r = $pb.ExtensionRegistry.EMPTY]) =>
      create()..mergeFromJson(i, r);

  static final $pb.BuilderInfo _i = $pb.BuilderInfo(
      _omitMessageNames ? '' : 'RoutingPolicyBundle',
      package: const $pb.PackageName(_omitMessageNames ? '' : 'netpilot.v1'),
      createEmptyInstance: create)
    ..aOS(1, _omitFieldNames ? '' : 'profileId')
    ..e<RoutingPolicyMode>(2, _omitFieldNames ? '' : 'mode', $pb.PbFieldType.OE,
        defaultOrMaker: RoutingPolicyMode.ROUTING_POLICY_MODE_UNSPECIFIED,
        valueOf: RoutingPolicyMode.valueOf,
        enumValues: RoutingPolicyMode.values)
    ..aOM<BuiltInPolicyRef>(3, _omitFieldNames ? '' : 'builtIn',
        subBuilder: BuiltInPolicyRef.create)
    ..aOM<RuntimePolicy>(4, _omitFieldNames ? '' : 'runtimePolicy',
        subBuilder: RuntimePolicy.create)
    ..aOB(5, _omitFieldNames ? '' : 'dynamicRulesEnabled')
    ..aOS(6, _omitFieldNames ? '' : 'policySha256')
    ..aOS(7, _omitFieldNames ? '' : 'resolvedProfileContentSha256')
    ..e<RoutingPolicyCompatibility>(
        8, _omitFieldNames ? '' : 'compatibility', $pb.PbFieldType.OE,
        defaultOrMaker:
            RoutingPolicyCompatibility.ROUTING_POLICY_COMPATIBILITY_UNSPECIFIED,
        valueOf: RoutingPolicyCompatibility.valueOf,
        enumValues: RoutingPolicyCompatibility.values)
    ..pc<RoutingPolicyIssue>(
        9, _omitFieldNames ? '' : 'issues', $pb.PbFieldType.PM,
        subBuilder: RoutingPolicyIssue.create)
    ..e<RoutingPolicyMigrationState>(
        10, _omitFieldNames ? '' : 'migrationState', $pb.PbFieldType.OE,
        defaultOrMaker: RoutingPolicyMigrationState
            .ROUTING_POLICY_MIGRATION_STATE_UNSPECIFIED,
        valueOf: RoutingPolicyMigrationState.valueOf,
        enumValues: RoutingPolicyMigrationState.values)
    ..hasRequiredFields = false;

  @$core.Deprecated('Using this can add significant overhead to your binary. '
      'Use [GeneratedMessageGenericExtensions.deepCopy] instead. '
      'Will be removed in next major version')
  RoutingPolicyBundle clone() => RoutingPolicyBundle()..mergeFromMessage(this);
  @$core.Deprecated('Using this can add significant overhead to your binary. '
      'Use [GeneratedMessageGenericExtensions.rebuild] instead. '
      'Will be removed in next major version')
  RoutingPolicyBundle copyWith(void Function(RoutingPolicyBundle) updates) =>
      super.copyWith((message) => updates(message as RoutingPolicyBundle))
          as RoutingPolicyBundle;

  $pb.BuilderInfo get info_ => _i;

  @$core.pragma('dart2js:noInline')
  static RoutingPolicyBundle create() => RoutingPolicyBundle._();
  RoutingPolicyBundle createEmptyInstance() => create();
  static $pb.PbList<RoutingPolicyBundle> createRepeated() =>
      $pb.PbList<RoutingPolicyBundle>();
  @$core.pragma('dart2js:noInline')
  static RoutingPolicyBundle getDefault() => _defaultInstance ??=
      $pb.GeneratedMessage.$_defaultFor<RoutingPolicyBundle>(create);
  static RoutingPolicyBundle? _defaultInstance;

  @$pb.TagNumber(1)
  $core.String get profileId => $_getSZ(0);
  @$pb.TagNumber(1)
  set profileId($core.String v) {
    $_setString(0, v);
  }

  @$pb.TagNumber(1)
  $core.bool hasProfileId() => $_has(0);
  @$pb.TagNumber(1)
  void clearProfileId() => $_clearField(1);

  @$pb.TagNumber(2)
  RoutingPolicyMode get mode => $_getN(1);
  @$pb.TagNumber(2)
  set mode(RoutingPolicyMode v) {
    $_setField(2, v);
  }

  @$pb.TagNumber(2)
  $core.bool hasMode() => $_has(1);
  @$pb.TagNumber(2)
  void clearMode() => $_clearField(2);

  @$pb.TagNumber(3)
  BuiltInPolicyRef get builtIn => $_getN(2);
  @$pb.TagNumber(3)
  set builtIn(BuiltInPolicyRef v) {
    $_setField(3, v);
  }

  @$pb.TagNumber(3)
  $core.bool hasBuiltIn() => $_has(2);
  @$pb.TagNumber(3)
  void clearBuiltIn() => $_clearField(3);
  @$pb.TagNumber(3)
  BuiltInPolicyRef ensureBuiltIn() => $_ensure(2);

  @$pb.TagNumber(4)
  RuntimePolicy get runtimePolicy => $_getN(3);
  @$pb.TagNumber(4)
  set runtimePolicy(RuntimePolicy v) {
    $_setField(4, v);
  }

  @$pb.TagNumber(4)
  $core.bool hasRuntimePolicy() => $_has(3);
  @$pb.TagNumber(4)
  void clearRuntimePolicy() => $_clearField(4);
  @$pb.TagNumber(4)
  RuntimePolicy ensureRuntimePolicy() => $_ensure(3);

  @$pb.TagNumber(5)
  $core.bool get dynamicRulesEnabled => $_getBF(4);
  @$pb.TagNumber(5)
  set dynamicRulesEnabled($core.bool v) {
    $_setBool(4, v);
  }

  @$pb.TagNumber(5)
  $core.bool hasDynamicRulesEnabled() => $_has(4);
  @$pb.TagNumber(5)
  void clearDynamicRulesEnabled() => $_clearField(5);

  @$pb.TagNumber(6)
  $core.String get policySha256 => $_getSZ(5);
  @$pb.TagNumber(6)
  set policySha256($core.String v) {
    $_setString(5, v);
  }

  @$pb.TagNumber(6)
  $core.bool hasPolicySha256() => $_has(5);
  @$pb.TagNumber(6)
  void clearPolicySha256() => $_clearField(6);

  @$pb.TagNumber(7)
  $core.String get resolvedProfileContentSha256 => $_getSZ(6);
  @$pb.TagNumber(7)
  set resolvedProfileContentSha256($core.String v) {
    $_setString(6, v);
  }

  @$pb.TagNumber(7)
  $core.bool hasResolvedProfileContentSha256() => $_has(6);
  @$pb.TagNumber(7)
  void clearResolvedProfileContentSha256() => $_clearField(7);

  @$pb.TagNumber(8)
  RoutingPolicyCompatibility get compatibility => $_getN(7);
  @$pb.TagNumber(8)
  set compatibility(RoutingPolicyCompatibility v) {
    $_setField(8, v);
  }

  @$pb.TagNumber(8)
  $core.bool hasCompatibility() => $_has(7);
  @$pb.TagNumber(8)
  void clearCompatibility() => $_clearField(8);

  @$pb.TagNumber(9)
  $pb.PbList<RoutingPolicyIssue> get issues => $_getList(8);

  @$pb.TagNumber(10)
  RoutingPolicyMigrationState get migrationState => $_getN(9);
  @$pb.TagNumber(10)
  set migrationState(RoutingPolicyMigrationState v) {
    $_setField(10, v);
  }

  @$pb.TagNumber(10)
  $core.bool hasMigrationState() => $_has(9);
  @$pb.TagNumber(10)
  void clearMigrationState() => $_clearField(10);
}

/// AdaptiveRoutingPolicySummary is a bounded projection produced by the same
/// Core compiler that creates CanonicalPolicySpec. It intentionally omits raw
/// weights and legacy strategy fields from the ordinary UI contract.
class AdaptiveRoutingPolicySummary extends $pb.GeneratedMessage {
  factory AdaptiveRoutingPolicySummary({
    $core.int? schemaVersion,
    $core.String? canonicalPolicySha256,
    AdaptiveRoutingScope? adaptiveScope,
    AdaptiveRoutingEnforcementMode? enforcementMode,
    $core.bool? optimizationEnabled,
    $core.int? allowedPathCount,
    $core.bool? directAllowed,
    $core.bool? proxyAllowed,
    $core.bool? connectionFallbackEnabled,
    $core.int? maxParallelAttempts,
  }) {
    final $result = create();
    if (schemaVersion != null) {
      $result.schemaVersion = schemaVersion;
    }
    if (canonicalPolicySha256 != null) {
      $result.canonicalPolicySha256 = canonicalPolicySha256;
    }
    if (adaptiveScope != null) {
      $result.adaptiveScope = adaptiveScope;
    }
    if (enforcementMode != null) {
      $result.enforcementMode = enforcementMode;
    }
    if (optimizationEnabled != null) {
      $result.optimizationEnabled = optimizationEnabled;
    }
    if (allowedPathCount != null) {
      $result.allowedPathCount = allowedPathCount;
    }
    if (directAllowed != null) {
      $result.directAllowed = directAllowed;
    }
    if (proxyAllowed != null) {
      $result.proxyAllowed = proxyAllowed;
    }
    if (connectionFallbackEnabled != null) {
      $result.connectionFallbackEnabled = connectionFallbackEnabled;
    }
    if (maxParallelAttempts != null) {
      $result.maxParallelAttempts = maxParallelAttempts;
    }
    return $result;
  }
  AdaptiveRoutingPolicySummary._() : super();
  factory AdaptiveRoutingPolicySummary.fromBuffer($core.List<$core.int> i,
          [$pb.ExtensionRegistry r = $pb.ExtensionRegistry.EMPTY]) =>
      create()..mergeFromBuffer(i, r);
  factory AdaptiveRoutingPolicySummary.fromJson($core.String i,
          [$pb.ExtensionRegistry r = $pb.ExtensionRegistry.EMPTY]) =>
      create()..mergeFromJson(i, r);

  static final $pb.BuilderInfo _i = $pb.BuilderInfo(
      _omitMessageNames ? '' : 'AdaptiveRoutingPolicySummary',
      package: const $pb.PackageName(_omitMessageNames ? '' : 'netpilot.v1'),
      createEmptyInstance: create)
    ..a<$core.int>(
        1, _omitFieldNames ? '' : 'schemaVersion', $pb.PbFieldType.OU3)
    ..aOS(2, _omitFieldNames ? '' : 'canonicalPolicySha256')
    ..e<AdaptiveRoutingScope>(
        3, _omitFieldNames ? '' : 'adaptiveScope', $pb.PbFieldType.OE,
        defaultOrMaker: AdaptiveRoutingScope.ADAPTIVE_ROUTING_SCOPE_UNSPECIFIED,
        valueOf: AdaptiveRoutingScope.valueOf,
        enumValues: AdaptiveRoutingScope.values)
    ..e<AdaptiveRoutingEnforcementMode>(
        4, _omitFieldNames ? '' : 'enforcementMode', $pb.PbFieldType.OE,
        defaultOrMaker: AdaptiveRoutingEnforcementMode
            .ADAPTIVE_ROUTING_ENFORCEMENT_MODE_UNSPECIFIED,
        valueOf: AdaptiveRoutingEnforcementMode.valueOf,
        enumValues: AdaptiveRoutingEnforcementMode.values)
    ..aOB(5, _omitFieldNames ? '' : 'optimizationEnabled')
    ..a<$core.int>(
        6, _omitFieldNames ? '' : 'allowedPathCount', $pb.PbFieldType.OU3)
    ..aOB(7, _omitFieldNames ? '' : 'directAllowed')
    ..aOB(8, _omitFieldNames ? '' : 'proxyAllowed')
    ..aOB(9, _omitFieldNames ? '' : 'connectionFallbackEnabled')
    ..a<$core.int>(
        10, _omitFieldNames ? '' : 'maxParallelAttempts', $pb.PbFieldType.OU3)
    ..hasRequiredFields = false;

  @$core.Deprecated('Using this can add significant overhead to your binary. '
      'Use [GeneratedMessageGenericExtensions.deepCopy] instead. '
      'Will be removed in next major version')
  AdaptiveRoutingPolicySummary clone() =>
      AdaptiveRoutingPolicySummary()..mergeFromMessage(this);
  @$core.Deprecated('Using this can add significant overhead to your binary. '
      'Use [GeneratedMessageGenericExtensions.rebuild] instead. '
      'Will be removed in next major version')
  AdaptiveRoutingPolicySummary copyWith(
          void Function(AdaptiveRoutingPolicySummary) updates) =>
      super.copyWith(
              (message) => updates(message as AdaptiveRoutingPolicySummary))
          as AdaptiveRoutingPolicySummary;

  $pb.BuilderInfo get info_ => _i;

  @$core.pragma('dart2js:noInline')
  static AdaptiveRoutingPolicySummary create() =>
      AdaptiveRoutingPolicySummary._();
  AdaptiveRoutingPolicySummary createEmptyInstance() => create();
  static $pb.PbList<AdaptiveRoutingPolicySummary> createRepeated() =>
      $pb.PbList<AdaptiveRoutingPolicySummary>();
  @$core.pragma('dart2js:noInline')
  static AdaptiveRoutingPolicySummary getDefault() => _defaultInstance ??=
      $pb.GeneratedMessage.$_defaultFor<AdaptiveRoutingPolicySummary>(create);
  static AdaptiveRoutingPolicySummary? _defaultInstance;

  @$pb.TagNumber(1)
  $core.int get schemaVersion => $_getIZ(0);
  @$pb.TagNumber(1)
  set schemaVersion($core.int v) {
    $_setUnsignedInt32(0, v);
  }

  @$pb.TagNumber(1)
  $core.bool hasSchemaVersion() => $_has(0);
  @$pb.TagNumber(1)
  void clearSchemaVersion() => $_clearField(1);

  @$pb.TagNumber(2)
  $core.String get canonicalPolicySha256 => $_getSZ(1);
  @$pb.TagNumber(2)
  set canonicalPolicySha256($core.String v) {
    $_setString(1, v);
  }

  @$pb.TagNumber(2)
  $core.bool hasCanonicalPolicySha256() => $_has(1);
  @$pb.TagNumber(2)
  void clearCanonicalPolicySha256() => $_clearField(2);

  @$pb.TagNumber(3)
  AdaptiveRoutingScope get adaptiveScope => $_getN(2);
  @$pb.TagNumber(3)
  set adaptiveScope(AdaptiveRoutingScope v) {
    $_setField(3, v);
  }

  @$pb.TagNumber(3)
  $core.bool hasAdaptiveScope() => $_has(2);
  @$pb.TagNumber(3)
  void clearAdaptiveScope() => $_clearField(3);

  @$pb.TagNumber(4)
  AdaptiveRoutingEnforcementMode get enforcementMode => $_getN(3);
  @$pb.TagNumber(4)
  set enforcementMode(AdaptiveRoutingEnforcementMode v) {
    $_setField(4, v);
  }

  @$pb.TagNumber(4)
  $core.bool hasEnforcementMode() => $_has(3);
  @$pb.TagNumber(4)
  void clearEnforcementMode() => $_clearField(4);

  @$pb.TagNumber(5)
  $core.bool get optimizationEnabled => $_getBF(4);
  @$pb.TagNumber(5)
  set optimizationEnabled($core.bool v) {
    $_setBool(4, v);
  }

  @$pb.TagNumber(5)
  $core.bool hasOptimizationEnabled() => $_has(4);
  @$pb.TagNumber(5)
  void clearOptimizationEnabled() => $_clearField(5);

  @$pb.TagNumber(6)
  $core.int get allowedPathCount => $_getIZ(5);
  @$pb.TagNumber(6)
  set allowedPathCount($core.int v) {
    $_setUnsignedInt32(5, v);
  }

  @$pb.TagNumber(6)
  $core.bool hasAllowedPathCount() => $_has(5);
  @$pb.TagNumber(6)
  void clearAllowedPathCount() => $_clearField(6);

  @$pb.TagNumber(7)
  $core.bool get directAllowed => $_getBF(6);
  @$pb.TagNumber(7)
  set directAllowed($core.bool v) {
    $_setBool(6, v);
  }

  @$pb.TagNumber(7)
  $core.bool hasDirectAllowed() => $_has(6);
  @$pb.TagNumber(7)
  void clearDirectAllowed() => $_clearField(7);

  @$pb.TagNumber(8)
  $core.bool get proxyAllowed => $_getBF(7);
  @$pb.TagNumber(8)
  set proxyAllowed($core.bool v) {
    $_setBool(7, v);
  }

  @$pb.TagNumber(8)
  $core.bool hasProxyAllowed() => $_has(7);
  @$pb.TagNumber(8)
  void clearProxyAllowed() => $_clearField(8);

  @$pb.TagNumber(9)
  $core.bool get connectionFallbackEnabled => $_getBF(8);
  @$pb.TagNumber(9)
  set connectionFallbackEnabled($core.bool v) {
    $_setBool(8, v);
  }

  @$pb.TagNumber(9)
  $core.bool hasConnectionFallbackEnabled() => $_has(8);
  @$pb.TagNumber(9)
  void clearConnectionFallbackEnabled() => $_clearField(9);

  @$pb.TagNumber(10)
  $core.int get maxParallelAttempts => $_getIZ(9);
  @$pb.TagNumber(10)
  set maxParallelAttempts($core.int v) {
    $_setUnsignedInt32(9, v);
  }

  @$pb.TagNumber(10)
  $core.bool hasMaxParallelAttempts() => $_has(9);
  @$pb.TagNumber(10)
  void clearMaxParallelAttempts() => $_clearField(10);
}

/// A v1 built-in remains active until the user accepts this exact, Core-built
/// target. Selection uses the existing optimistic policy/Profile fences, so a
/// failed commit leaves the current v1 bundle unchanged.
class AdaptiveRoutingMigrationPreview extends $pb.GeneratedMessage {
  factory AdaptiveRoutingMigrationPreview({
    AdaptiveRoutingMigrationState? state,
    $core.int? sourceModelVersion,
    $core.int? targetModelVersion,
    BuiltInPolicyRef? targetBuiltIn,
    $core.String? currentCanonicalPolicySha256,
    $core.String? targetCanonicalPolicySha256,
    $core.bool? behaviorEquivalent,
    PathRef? selectedProxyPath,
  }) {
    final $result = create();
    if (state != null) {
      $result.state = state;
    }
    if (sourceModelVersion != null) {
      $result.sourceModelVersion = sourceModelVersion;
    }
    if (targetModelVersion != null) {
      $result.targetModelVersion = targetModelVersion;
    }
    if (targetBuiltIn != null) {
      $result.targetBuiltIn = targetBuiltIn;
    }
    if (currentCanonicalPolicySha256 != null) {
      $result.currentCanonicalPolicySha256 = currentCanonicalPolicySha256;
    }
    if (targetCanonicalPolicySha256 != null) {
      $result.targetCanonicalPolicySha256 = targetCanonicalPolicySha256;
    }
    if (behaviorEquivalent != null) {
      $result.behaviorEquivalent = behaviorEquivalent;
    }
    if (selectedProxyPath != null) {
      $result.selectedProxyPath = selectedProxyPath;
    }
    return $result;
  }
  AdaptiveRoutingMigrationPreview._() : super();
  factory AdaptiveRoutingMigrationPreview.fromBuffer($core.List<$core.int> i,
          [$pb.ExtensionRegistry r = $pb.ExtensionRegistry.EMPTY]) =>
      create()..mergeFromBuffer(i, r);
  factory AdaptiveRoutingMigrationPreview.fromJson($core.String i,
          [$pb.ExtensionRegistry r = $pb.ExtensionRegistry.EMPTY]) =>
      create()..mergeFromJson(i, r);

  static final $pb.BuilderInfo _i = $pb.BuilderInfo(
      _omitMessageNames ? '' : 'AdaptiveRoutingMigrationPreview',
      package: const $pb.PackageName(_omitMessageNames ? '' : 'netpilot.v1'),
      createEmptyInstance: create)
    ..e<AdaptiveRoutingMigrationState>(
        1, _omitFieldNames ? '' : 'state', $pb.PbFieldType.OE,
        defaultOrMaker: AdaptiveRoutingMigrationState
            .ADAPTIVE_ROUTING_MIGRATION_STATE_UNSPECIFIED,
        valueOf: AdaptiveRoutingMigrationState.valueOf,
        enumValues: AdaptiveRoutingMigrationState.values)
    ..a<$core.int>(
        2, _omitFieldNames ? '' : 'sourceModelVersion', $pb.PbFieldType.OU3)
    ..a<$core.int>(
        3, _omitFieldNames ? '' : 'targetModelVersion', $pb.PbFieldType.OU3)
    ..aOM<BuiltInPolicyRef>(4, _omitFieldNames ? '' : 'targetBuiltIn',
        subBuilder: BuiltInPolicyRef.create)
    ..aOS(5, _omitFieldNames ? '' : 'currentCanonicalPolicySha256')
    ..aOS(6, _omitFieldNames ? '' : 'targetCanonicalPolicySha256')
    ..aOB(7, _omitFieldNames ? '' : 'behaviorEquivalent')
    ..aOM<PathRef>(8, _omitFieldNames ? '' : 'selectedProxyPath',
        subBuilder: PathRef.create)
    ..hasRequiredFields = false;

  @$core.Deprecated('Using this can add significant overhead to your binary. '
      'Use [GeneratedMessageGenericExtensions.deepCopy] instead. '
      'Will be removed in next major version')
  AdaptiveRoutingMigrationPreview clone() =>
      AdaptiveRoutingMigrationPreview()..mergeFromMessage(this);
  @$core.Deprecated('Using this can add significant overhead to your binary. '
      'Use [GeneratedMessageGenericExtensions.rebuild] instead. '
      'Will be removed in next major version')
  AdaptiveRoutingMigrationPreview copyWith(
          void Function(AdaptiveRoutingMigrationPreview) updates) =>
      super.copyWith(
              (message) => updates(message as AdaptiveRoutingMigrationPreview))
          as AdaptiveRoutingMigrationPreview;

  $pb.BuilderInfo get info_ => _i;

  @$core.pragma('dart2js:noInline')
  static AdaptiveRoutingMigrationPreview create() =>
      AdaptiveRoutingMigrationPreview._();
  AdaptiveRoutingMigrationPreview createEmptyInstance() => create();
  static $pb.PbList<AdaptiveRoutingMigrationPreview> createRepeated() =>
      $pb.PbList<AdaptiveRoutingMigrationPreview>();
  @$core.pragma('dart2js:noInline')
  static AdaptiveRoutingMigrationPreview getDefault() => _defaultInstance ??=
      $pb.GeneratedMessage.$_defaultFor<AdaptiveRoutingMigrationPreview>(
          create);
  static AdaptiveRoutingMigrationPreview? _defaultInstance;

  @$pb.TagNumber(1)
  AdaptiveRoutingMigrationState get state => $_getN(0);
  @$pb.TagNumber(1)
  set state(AdaptiveRoutingMigrationState v) {
    $_setField(1, v);
  }

  @$pb.TagNumber(1)
  $core.bool hasState() => $_has(0);
  @$pb.TagNumber(1)
  void clearState() => $_clearField(1);

  @$pb.TagNumber(2)
  $core.int get sourceModelVersion => $_getIZ(1);
  @$pb.TagNumber(2)
  set sourceModelVersion($core.int v) {
    $_setUnsignedInt32(1, v);
  }

  @$pb.TagNumber(2)
  $core.bool hasSourceModelVersion() => $_has(1);
  @$pb.TagNumber(2)
  void clearSourceModelVersion() => $_clearField(2);

  @$pb.TagNumber(3)
  $core.int get targetModelVersion => $_getIZ(2);
  @$pb.TagNumber(3)
  set targetModelVersion($core.int v) {
    $_setUnsignedInt32(2, v);
  }

  @$pb.TagNumber(3)
  $core.bool hasTargetModelVersion() => $_has(2);
  @$pb.TagNumber(3)
  void clearTargetModelVersion() => $_clearField(3);

  @$pb.TagNumber(4)
  BuiltInPolicyRef get targetBuiltIn => $_getN(3);
  @$pb.TagNumber(4)
  set targetBuiltIn(BuiltInPolicyRef v) {
    $_setField(4, v);
  }

  @$pb.TagNumber(4)
  $core.bool hasTargetBuiltIn() => $_has(3);
  @$pb.TagNumber(4)
  void clearTargetBuiltIn() => $_clearField(4);
  @$pb.TagNumber(4)
  BuiltInPolicyRef ensureTargetBuiltIn() => $_ensure(3);

  @$pb.TagNumber(5)
  $core.String get currentCanonicalPolicySha256 => $_getSZ(4);
  @$pb.TagNumber(5)
  set currentCanonicalPolicySha256($core.String v) {
    $_setString(4, v);
  }

  @$pb.TagNumber(5)
  $core.bool hasCurrentCanonicalPolicySha256() => $_has(4);
  @$pb.TagNumber(5)
  void clearCurrentCanonicalPolicySha256() => $_clearField(5);

  @$pb.TagNumber(6)
  $core.String get targetCanonicalPolicySha256 => $_getSZ(5);
  @$pb.TagNumber(6)
  set targetCanonicalPolicySha256($core.String v) {
    $_setString(5, v);
  }

  @$pb.TagNumber(6)
  $core.bool hasTargetCanonicalPolicySha256() => $_has(5);
  @$pb.TagNumber(6)
  void clearTargetCanonicalPolicySha256() => $_clearField(6);

  @$pb.TagNumber(7)
  $core.bool get behaviorEquivalent => $_getBF(6);
  @$pb.TagNumber(7)
  set behaviorEquivalent($core.bool v) {
    $_setBool(6, v);
  }

  @$pb.TagNumber(7)
  $core.bool hasBehaviorEquivalent() => $_has(6);
  @$pb.TagNumber(7)
  void clearBehaviorEquivalent() => $_clearField(7);

  @$pb.TagNumber(8)
  PathRef get selectedProxyPath => $_getN(7);
  @$pb.TagNumber(8)
  set selectedProxyPath(PathRef v) {
    $_setField(8, v);
  }

  @$pb.TagNumber(8)
  $core.bool hasSelectedProxyPath() => $_has(7);
  @$pb.TagNumber(8)
  void clearSelectedProxyPath() => $_clearField(8);
  @$pb.TagNumber(8)
  PathRef ensureSelectedProxyPath() => $_ensure(7);
}

/// Exact native RoutePlanSnapshot status captured by the current Android
/// runtime-monitor owner. An absent message means the Host could not observe
/// the native owner; installed=false is an observed empty snapshot.
class AdaptiveRoutePlanStatus extends $pb.GeneratedMessage {
  factory AdaptiveRoutePlanStatus({
    $core.bool? installed,
    $core.String? profileId,
    $core.String? profileContentSha256,
    $core.String? canonicalPolicySha256,
    $core.String? networkContextId,
    $fixnum.Int64? generation,
    $core.int? planCount,
    $core.int? droppedPlanCount,
    PathRef? primary,
    PathRef? secondary,
    $core.int? confidenceBps,
    $fixnum.Int64? validUntilUnixMs,
    $core.int? hedgeDelayMs,
    $core.int? eligibleCandidateCount,
    AdaptiveRouteConstraintClass? constraintClass,
    AdaptiveRouteConstraintSource? constraintSource,
    AdaptiveRoutingEnforcementMode? enforcementMode,
    AdaptiveRoutePlanReason? reason,
  }) {
    final $result = create();
    if (installed != null) {
      $result.installed = installed;
    }
    if (profileId != null) {
      $result.profileId = profileId;
    }
    if (profileContentSha256 != null) {
      $result.profileContentSha256 = profileContentSha256;
    }
    if (canonicalPolicySha256 != null) {
      $result.canonicalPolicySha256 = canonicalPolicySha256;
    }
    if (networkContextId != null) {
      $result.networkContextId = networkContextId;
    }
    if (generation != null) {
      $result.generation = generation;
    }
    if (planCount != null) {
      $result.planCount = planCount;
    }
    if (droppedPlanCount != null) {
      $result.droppedPlanCount = droppedPlanCount;
    }
    if (primary != null) {
      $result.primary = primary;
    }
    if (secondary != null) {
      $result.secondary = secondary;
    }
    if (confidenceBps != null) {
      $result.confidenceBps = confidenceBps;
    }
    if (validUntilUnixMs != null) {
      $result.validUntilUnixMs = validUntilUnixMs;
    }
    if (hedgeDelayMs != null) {
      $result.hedgeDelayMs = hedgeDelayMs;
    }
    if (eligibleCandidateCount != null) {
      $result.eligibleCandidateCount = eligibleCandidateCount;
    }
    if (constraintClass != null) {
      $result.constraintClass = constraintClass;
    }
    if (constraintSource != null) {
      $result.constraintSource = constraintSource;
    }
    if (enforcementMode != null) {
      $result.enforcementMode = enforcementMode;
    }
    if (reason != null) {
      $result.reason = reason;
    }
    return $result;
  }
  AdaptiveRoutePlanStatus._() : super();
  factory AdaptiveRoutePlanStatus.fromBuffer($core.List<$core.int> i,
          [$pb.ExtensionRegistry r = $pb.ExtensionRegistry.EMPTY]) =>
      create()..mergeFromBuffer(i, r);
  factory AdaptiveRoutePlanStatus.fromJson($core.String i,
          [$pb.ExtensionRegistry r = $pb.ExtensionRegistry.EMPTY]) =>
      create()..mergeFromJson(i, r);

  static final $pb.BuilderInfo _i = $pb.BuilderInfo(
      _omitMessageNames ? '' : 'AdaptiveRoutePlanStatus',
      package: const $pb.PackageName(_omitMessageNames ? '' : 'netpilot.v1'),
      createEmptyInstance: create)
    ..aOB(1, _omitFieldNames ? '' : 'installed')
    ..aOS(2, _omitFieldNames ? '' : 'profileId')
    ..aOS(3, _omitFieldNames ? '' : 'profileContentSha256')
    ..aOS(4, _omitFieldNames ? '' : 'canonicalPolicySha256')
    ..aOS(5, _omitFieldNames ? '' : 'networkContextId')
    ..a<$fixnum.Int64>(
        6, _omitFieldNames ? '' : 'generation', $pb.PbFieldType.OU6,
        defaultOrMaker: $fixnum.Int64.ZERO)
    ..a<$core.int>(7, _omitFieldNames ? '' : 'planCount', $pb.PbFieldType.OU3)
    ..a<$core.int>(
        8, _omitFieldNames ? '' : 'droppedPlanCount', $pb.PbFieldType.OU3)
    ..aOM<PathRef>(9, _omitFieldNames ? '' : 'primary',
        subBuilder: PathRef.create)
    ..aOM<PathRef>(10, _omitFieldNames ? '' : 'secondary',
        subBuilder: PathRef.create)
    ..a<$core.int>(
        11, _omitFieldNames ? '' : 'confidenceBps', $pb.PbFieldType.OU3)
    ..aInt64(12, _omitFieldNames ? '' : 'validUntilUnixMs')
    ..a<$core.int>(
        13, _omitFieldNames ? '' : 'hedgeDelayMs', $pb.PbFieldType.OU3)
    ..a<$core.int>(14, _omitFieldNames ? '' : 'eligibleCandidateCount',
        $pb.PbFieldType.OU3)
    ..e<AdaptiveRouteConstraintClass>(
        15, _omitFieldNames ? '' : 'constraintClass', $pb.PbFieldType.OE,
        defaultOrMaker: AdaptiveRouteConstraintClass
            .ADAPTIVE_ROUTE_CONSTRAINT_CLASS_UNSPECIFIED,
        valueOf: AdaptiveRouteConstraintClass.valueOf,
        enumValues: AdaptiveRouteConstraintClass.values)
    ..e<AdaptiveRouteConstraintSource>(
        16, _omitFieldNames ? '' : 'constraintSource', $pb.PbFieldType.OE,
        defaultOrMaker: AdaptiveRouteConstraintSource
            .ADAPTIVE_ROUTE_CONSTRAINT_SOURCE_UNSPECIFIED,
        valueOf: AdaptiveRouteConstraintSource.valueOf,
        enumValues: AdaptiveRouteConstraintSource.values)
    ..e<AdaptiveRoutingEnforcementMode>(
        17, _omitFieldNames ? '' : 'enforcementMode', $pb.PbFieldType.OE,
        defaultOrMaker: AdaptiveRoutingEnforcementMode
            .ADAPTIVE_ROUTING_ENFORCEMENT_MODE_UNSPECIFIED,
        valueOf: AdaptiveRoutingEnforcementMode.valueOf,
        enumValues: AdaptiveRoutingEnforcementMode.values)
    ..e<AdaptiveRoutePlanReason>(
        18, _omitFieldNames ? '' : 'reason', $pb.PbFieldType.OE,
        defaultOrMaker:
            AdaptiveRoutePlanReason.ADAPTIVE_ROUTE_PLAN_REASON_UNSPECIFIED,
        valueOf: AdaptiveRoutePlanReason.valueOf,
        enumValues: AdaptiveRoutePlanReason.values)
    ..hasRequiredFields = false;

  @$core.Deprecated('Using this can add significant overhead to your binary. '
      'Use [GeneratedMessageGenericExtensions.deepCopy] instead. '
      'Will be removed in next major version')
  AdaptiveRoutePlanStatus clone() =>
      AdaptiveRoutePlanStatus()..mergeFromMessage(this);
  @$core.Deprecated('Using this can add significant overhead to your binary. '
      'Use [GeneratedMessageGenericExtensions.rebuild] instead. '
      'Will be removed in next major version')
  AdaptiveRoutePlanStatus copyWith(
          void Function(AdaptiveRoutePlanStatus) updates) =>
      super.copyWith((message) => updates(message as AdaptiveRoutePlanStatus))
          as AdaptiveRoutePlanStatus;

  $pb.BuilderInfo get info_ => _i;

  @$core.pragma('dart2js:noInline')
  static AdaptiveRoutePlanStatus create() => AdaptiveRoutePlanStatus._();
  AdaptiveRoutePlanStatus createEmptyInstance() => create();
  static $pb.PbList<AdaptiveRoutePlanStatus> createRepeated() =>
      $pb.PbList<AdaptiveRoutePlanStatus>();
  @$core.pragma('dart2js:noInline')
  static AdaptiveRoutePlanStatus getDefault() => _defaultInstance ??=
      $pb.GeneratedMessage.$_defaultFor<AdaptiveRoutePlanStatus>(create);
  static AdaptiveRoutePlanStatus? _defaultInstance;

  @$pb.TagNumber(1)
  $core.bool get installed => $_getBF(0);
  @$pb.TagNumber(1)
  set installed($core.bool v) {
    $_setBool(0, v);
  }

  @$pb.TagNumber(1)
  $core.bool hasInstalled() => $_has(0);
  @$pb.TagNumber(1)
  void clearInstalled() => $_clearField(1);

  @$pb.TagNumber(2)
  $core.String get profileId => $_getSZ(1);
  @$pb.TagNumber(2)
  set profileId($core.String v) {
    $_setString(1, v);
  }

  @$pb.TagNumber(2)
  $core.bool hasProfileId() => $_has(1);
  @$pb.TagNumber(2)
  void clearProfileId() => $_clearField(2);

  @$pb.TagNumber(3)
  $core.String get profileContentSha256 => $_getSZ(2);
  @$pb.TagNumber(3)
  set profileContentSha256($core.String v) {
    $_setString(2, v);
  }

  @$pb.TagNumber(3)
  $core.bool hasProfileContentSha256() => $_has(2);
  @$pb.TagNumber(3)
  void clearProfileContentSha256() => $_clearField(3);

  @$pb.TagNumber(4)
  $core.String get canonicalPolicySha256 => $_getSZ(3);
  @$pb.TagNumber(4)
  set canonicalPolicySha256($core.String v) {
    $_setString(3, v);
  }

  @$pb.TagNumber(4)
  $core.bool hasCanonicalPolicySha256() => $_has(3);
  @$pb.TagNumber(4)
  void clearCanonicalPolicySha256() => $_clearField(4);

  @$pb.TagNumber(5)
  $core.String get networkContextId => $_getSZ(4);
  @$pb.TagNumber(5)
  set networkContextId($core.String v) {
    $_setString(4, v);
  }

  @$pb.TagNumber(5)
  $core.bool hasNetworkContextId() => $_has(4);
  @$pb.TagNumber(5)
  void clearNetworkContextId() => $_clearField(5);

  @$pb.TagNumber(6)
  $fixnum.Int64 get generation => $_getI64(5);
  @$pb.TagNumber(6)
  set generation($fixnum.Int64 v) {
    $_setInt64(5, v);
  }

  @$pb.TagNumber(6)
  $core.bool hasGeneration() => $_has(5);
  @$pb.TagNumber(6)
  void clearGeneration() => $_clearField(6);

  @$pb.TagNumber(7)
  $core.int get planCount => $_getIZ(6);
  @$pb.TagNumber(7)
  set planCount($core.int v) {
    $_setUnsignedInt32(6, v);
  }

  @$pb.TagNumber(7)
  $core.bool hasPlanCount() => $_has(6);
  @$pb.TagNumber(7)
  void clearPlanCount() => $_clearField(7);

  @$pb.TagNumber(8)
  $core.int get droppedPlanCount => $_getIZ(7);
  @$pb.TagNumber(8)
  set droppedPlanCount($core.int v) {
    $_setUnsignedInt32(7, v);
  }

  @$pb.TagNumber(8)
  $core.bool hasDroppedPlanCount() => $_has(7);
  @$pb.TagNumber(8)
  void clearDroppedPlanCount() => $_clearField(8);

  @$pb.TagNumber(9)
  PathRef get primary => $_getN(8);
  @$pb.TagNumber(9)
  set primary(PathRef v) {
    $_setField(9, v);
  }

  @$pb.TagNumber(9)
  $core.bool hasPrimary() => $_has(8);
  @$pb.TagNumber(9)
  void clearPrimary() => $_clearField(9);
  @$pb.TagNumber(9)
  PathRef ensurePrimary() => $_ensure(8);

  @$pb.TagNumber(10)
  PathRef get secondary => $_getN(9);
  @$pb.TagNumber(10)
  set secondary(PathRef v) {
    $_setField(10, v);
  }

  @$pb.TagNumber(10)
  $core.bool hasSecondary() => $_has(9);
  @$pb.TagNumber(10)
  void clearSecondary() => $_clearField(10);
  @$pb.TagNumber(10)
  PathRef ensureSecondary() => $_ensure(9);

  @$pb.TagNumber(11)
  $core.int get confidenceBps => $_getIZ(10);
  @$pb.TagNumber(11)
  set confidenceBps($core.int v) {
    $_setUnsignedInt32(10, v);
  }

  @$pb.TagNumber(11)
  $core.bool hasConfidenceBps() => $_has(10);
  @$pb.TagNumber(11)
  void clearConfidenceBps() => $_clearField(11);

  @$pb.TagNumber(12)
  $fixnum.Int64 get validUntilUnixMs => $_getI64(11);
  @$pb.TagNumber(12)
  set validUntilUnixMs($fixnum.Int64 v) {
    $_setInt64(11, v);
  }

  @$pb.TagNumber(12)
  $core.bool hasValidUntilUnixMs() => $_has(11);
  @$pb.TagNumber(12)
  void clearValidUntilUnixMs() => $_clearField(12);

  @$pb.TagNumber(13)
  $core.int get hedgeDelayMs => $_getIZ(12);
  @$pb.TagNumber(13)
  set hedgeDelayMs($core.int v) {
    $_setUnsignedInt32(12, v);
  }

  @$pb.TagNumber(13)
  $core.bool hasHedgeDelayMs() => $_has(12);
  @$pb.TagNumber(13)
  void clearHedgeDelayMs() => $_clearField(13);

  @$pb.TagNumber(14)
  $core.int get eligibleCandidateCount => $_getIZ(13);
  @$pb.TagNumber(14)
  set eligibleCandidateCount($core.int v) {
    $_setUnsignedInt32(13, v);
  }

  @$pb.TagNumber(14)
  $core.bool hasEligibleCandidateCount() => $_has(13);
  @$pb.TagNumber(14)
  void clearEligibleCandidateCount() => $_clearField(14);

  @$pb.TagNumber(15)
  AdaptiveRouteConstraintClass get constraintClass => $_getN(14);
  @$pb.TagNumber(15)
  set constraintClass(AdaptiveRouteConstraintClass v) {
    $_setField(15, v);
  }

  @$pb.TagNumber(15)
  $core.bool hasConstraintClass() => $_has(14);
  @$pb.TagNumber(15)
  void clearConstraintClass() => $_clearField(15);

  @$pb.TagNumber(16)
  AdaptiveRouteConstraintSource get constraintSource => $_getN(15);
  @$pb.TagNumber(16)
  set constraintSource(AdaptiveRouteConstraintSource v) {
    $_setField(16, v);
  }

  @$pb.TagNumber(16)
  $core.bool hasConstraintSource() => $_has(15);
  @$pb.TagNumber(16)
  void clearConstraintSource() => $_clearField(16);

  @$pb.TagNumber(17)
  AdaptiveRoutingEnforcementMode get enforcementMode => $_getN(16);
  @$pb.TagNumber(17)
  set enforcementMode(AdaptiveRoutingEnforcementMode v) {
    $_setField(17, v);
  }

  @$pb.TagNumber(17)
  $core.bool hasEnforcementMode() => $_has(16);
  @$pb.TagNumber(17)
  void clearEnforcementMode() => $_clearField(17);

  @$pb.TagNumber(18)
  AdaptiveRoutePlanReason get reason => $_getN(17);
  @$pb.TagNumber(18)
  set reason(AdaptiveRoutePlanReason v) {
    $_setField(18, v);
  }

  @$pb.TagNumber(18)
  $core.bool hasReason() => $_has(17);
  @$pb.TagNumber(18)
  void clearReason() => $_clearField(18);
}

/// Last observed data-plane winner for the installed RoutePlan generation. It
/// contains adapter labels only; destinations and request data are excluded.
class AdaptiveRoutePlanOutcome extends $pb.GeneratedMessage {
  factory AdaptiveRoutePlanOutcome({
    $fixnum.Int64? generation,
    $core.String? recommendedAdapter,
    $core.String? winnerAdapter,
    $core.int? failedCandidateCount,
    $core.bool? hedged,
    $fixnum.Int64? observedUnixMs,
  }) {
    final $result = create();
    if (generation != null) {
      $result.generation = generation;
    }
    if (recommendedAdapter != null) {
      $result.recommendedAdapter = recommendedAdapter;
    }
    if (winnerAdapter != null) {
      $result.winnerAdapter = winnerAdapter;
    }
    if (failedCandidateCount != null) {
      $result.failedCandidateCount = failedCandidateCount;
    }
    if (hedged != null) {
      $result.hedged = hedged;
    }
    if (observedUnixMs != null) {
      $result.observedUnixMs = observedUnixMs;
    }
    return $result;
  }
  AdaptiveRoutePlanOutcome._() : super();
  factory AdaptiveRoutePlanOutcome.fromBuffer($core.List<$core.int> i,
          [$pb.ExtensionRegistry r = $pb.ExtensionRegistry.EMPTY]) =>
      create()..mergeFromBuffer(i, r);
  factory AdaptiveRoutePlanOutcome.fromJson($core.String i,
          [$pb.ExtensionRegistry r = $pb.ExtensionRegistry.EMPTY]) =>
      create()..mergeFromJson(i, r);

  static final $pb.BuilderInfo _i = $pb.BuilderInfo(
      _omitMessageNames ? '' : 'AdaptiveRoutePlanOutcome',
      package: const $pb.PackageName(_omitMessageNames ? '' : 'netpilot.v1'),
      createEmptyInstance: create)
    ..a<$fixnum.Int64>(
        1, _omitFieldNames ? '' : 'generation', $pb.PbFieldType.OU6,
        defaultOrMaker: $fixnum.Int64.ZERO)
    ..aOS(2, _omitFieldNames ? '' : 'recommendedAdapter')
    ..aOS(3, _omitFieldNames ? '' : 'winnerAdapter')
    ..a<$core.int>(
        4, _omitFieldNames ? '' : 'failedCandidateCount', $pb.PbFieldType.OU3)
    ..aOB(5, _omitFieldNames ? '' : 'hedged')
    ..aInt64(6, _omitFieldNames ? '' : 'observedUnixMs')
    ..hasRequiredFields = false;

  @$core.Deprecated('Using this can add significant overhead to your binary. '
      'Use [GeneratedMessageGenericExtensions.deepCopy] instead. '
      'Will be removed in next major version')
  AdaptiveRoutePlanOutcome clone() =>
      AdaptiveRoutePlanOutcome()..mergeFromMessage(this);
  @$core.Deprecated('Using this can add significant overhead to your binary. '
      'Use [GeneratedMessageGenericExtensions.rebuild] instead. '
      'Will be removed in next major version')
  AdaptiveRoutePlanOutcome copyWith(
          void Function(AdaptiveRoutePlanOutcome) updates) =>
      super.copyWith((message) => updates(message as AdaptiveRoutePlanOutcome))
          as AdaptiveRoutePlanOutcome;

  $pb.BuilderInfo get info_ => _i;

  @$core.pragma('dart2js:noInline')
  static AdaptiveRoutePlanOutcome create() => AdaptiveRoutePlanOutcome._();
  AdaptiveRoutePlanOutcome createEmptyInstance() => create();
  static $pb.PbList<AdaptiveRoutePlanOutcome> createRepeated() =>
      $pb.PbList<AdaptiveRoutePlanOutcome>();
  @$core.pragma('dart2js:noInline')
  static AdaptiveRoutePlanOutcome getDefault() => _defaultInstance ??=
      $pb.GeneratedMessage.$_defaultFor<AdaptiveRoutePlanOutcome>(create);
  static AdaptiveRoutePlanOutcome? _defaultInstance;

  @$pb.TagNumber(1)
  $fixnum.Int64 get generation => $_getI64(0);
  @$pb.TagNumber(1)
  set generation($fixnum.Int64 v) {
    $_setInt64(0, v);
  }

  @$pb.TagNumber(1)
  $core.bool hasGeneration() => $_has(0);
  @$pb.TagNumber(1)
  void clearGeneration() => $_clearField(1);

  @$pb.TagNumber(2)
  $core.String get recommendedAdapter => $_getSZ(1);
  @$pb.TagNumber(2)
  set recommendedAdapter($core.String v) {
    $_setString(1, v);
  }

  @$pb.TagNumber(2)
  $core.bool hasRecommendedAdapter() => $_has(1);
  @$pb.TagNumber(2)
  void clearRecommendedAdapter() => $_clearField(2);

  @$pb.TagNumber(3)
  $core.String get winnerAdapter => $_getSZ(2);
  @$pb.TagNumber(3)
  set winnerAdapter($core.String v) {
    $_setString(2, v);
  }

  @$pb.TagNumber(3)
  $core.bool hasWinnerAdapter() => $_has(2);
  @$pb.TagNumber(3)
  void clearWinnerAdapter() => $_clearField(3);

  @$pb.TagNumber(4)
  $core.int get failedCandidateCount => $_getIZ(3);
  @$pb.TagNumber(4)
  set failedCandidateCount($core.int v) {
    $_setUnsignedInt32(3, v);
  }

  @$pb.TagNumber(4)
  $core.bool hasFailedCandidateCount() => $_has(3);
  @$pb.TagNumber(4)
  void clearFailedCandidateCount() => $_clearField(4);

  @$pb.TagNumber(5)
  $core.bool get hedged => $_getBF(4);
  @$pb.TagNumber(5)
  set hedged($core.bool v) {
    $_setBool(4, v);
  }

  @$pb.TagNumber(5)
  $core.bool hasHedged() => $_has(4);
  @$pb.TagNumber(5)
  void clearHedged() => $_clearField(5);

  @$pb.TagNumber(6)
  $fixnum.Int64 get observedUnixMs => $_getI64(5);
  @$pb.TagNumber(6)
  set observedUnixMs($fixnum.Int64 v) {
    $_setInt64(5, v);
  }

  @$pb.TagNumber(6)
  $core.bool hasObservedUnixMs() => $_has(5);
  @$pb.TagNumber(6)
  void clearObservedUnixMs() => $_clearField(6);
}

class RoutingPolicyEvidence extends $pb.GeneratedMessage {
  factory RoutingPolicyEvidence({
    $core.String? policySha256,
    RoutingPolicyMode? mode,
    BuiltInPolicyRef? builtIn,
    $core.bool? dynamicRulesEnabled,
    $core.String? profileContentSha256,
  }) {
    final $result = create();
    if (policySha256 != null) {
      $result.policySha256 = policySha256;
    }
    if (mode != null) {
      $result.mode = mode;
    }
    if (builtIn != null) {
      $result.builtIn = builtIn;
    }
    if (dynamicRulesEnabled != null) {
      $result.dynamicRulesEnabled = dynamicRulesEnabled;
    }
    if (profileContentSha256 != null) {
      $result.profileContentSha256 = profileContentSha256;
    }
    return $result;
  }
  RoutingPolicyEvidence._() : super();
  factory RoutingPolicyEvidence.fromBuffer($core.List<$core.int> i,
          [$pb.ExtensionRegistry r = $pb.ExtensionRegistry.EMPTY]) =>
      create()..mergeFromBuffer(i, r);
  factory RoutingPolicyEvidence.fromJson($core.String i,
          [$pb.ExtensionRegistry r = $pb.ExtensionRegistry.EMPTY]) =>
      create()..mergeFromJson(i, r);

  static final $pb.BuilderInfo _i = $pb.BuilderInfo(
      _omitMessageNames ? '' : 'RoutingPolicyEvidence',
      package: const $pb.PackageName(_omitMessageNames ? '' : 'netpilot.v1'),
      createEmptyInstance: create)
    ..aOS(1, _omitFieldNames ? '' : 'policySha256')
    ..e<RoutingPolicyMode>(2, _omitFieldNames ? '' : 'mode', $pb.PbFieldType.OE,
        defaultOrMaker: RoutingPolicyMode.ROUTING_POLICY_MODE_UNSPECIFIED,
        valueOf: RoutingPolicyMode.valueOf,
        enumValues: RoutingPolicyMode.values)
    ..aOM<BuiltInPolicyRef>(3, _omitFieldNames ? '' : 'builtIn',
        subBuilder: BuiltInPolicyRef.create)
    ..aOB(4, _omitFieldNames ? '' : 'dynamicRulesEnabled')
    ..aOS(5, _omitFieldNames ? '' : 'profileContentSha256')
    ..hasRequiredFields = false;

  @$core.Deprecated('Using this can add significant overhead to your binary. '
      'Use [GeneratedMessageGenericExtensions.deepCopy] instead. '
      'Will be removed in next major version')
  RoutingPolicyEvidence clone() =>
      RoutingPolicyEvidence()..mergeFromMessage(this);
  @$core.Deprecated('Using this can add significant overhead to your binary. '
      'Use [GeneratedMessageGenericExtensions.rebuild] instead. '
      'Will be removed in next major version')
  RoutingPolicyEvidence copyWith(
          void Function(RoutingPolicyEvidence) updates) =>
      super.copyWith((message) => updates(message as RoutingPolicyEvidence))
          as RoutingPolicyEvidence;

  $pb.BuilderInfo get info_ => _i;

  @$core.pragma('dart2js:noInline')
  static RoutingPolicyEvidence create() => RoutingPolicyEvidence._();
  RoutingPolicyEvidence createEmptyInstance() => create();
  static $pb.PbList<RoutingPolicyEvidence> createRepeated() =>
      $pb.PbList<RoutingPolicyEvidence>();
  @$core.pragma('dart2js:noInline')
  static RoutingPolicyEvidence getDefault() => _defaultInstance ??=
      $pb.GeneratedMessage.$_defaultFor<RoutingPolicyEvidence>(create);
  static RoutingPolicyEvidence? _defaultInstance;

  @$pb.TagNumber(1)
  $core.String get policySha256 => $_getSZ(0);
  @$pb.TagNumber(1)
  set policySha256($core.String v) {
    $_setString(0, v);
  }

  @$pb.TagNumber(1)
  $core.bool hasPolicySha256() => $_has(0);
  @$pb.TagNumber(1)
  void clearPolicySha256() => $_clearField(1);

  @$pb.TagNumber(2)
  RoutingPolicyMode get mode => $_getN(1);
  @$pb.TagNumber(2)
  set mode(RoutingPolicyMode v) {
    $_setField(2, v);
  }

  @$pb.TagNumber(2)
  $core.bool hasMode() => $_has(1);
  @$pb.TagNumber(2)
  void clearMode() => $_clearField(2);

  @$pb.TagNumber(3)
  BuiltInPolicyRef get builtIn => $_getN(2);
  @$pb.TagNumber(3)
  set builtIn(BuiltInPolicyRef v) {
    $_setField(3, v);
  }

  @$pb.TagNumber(3)
  $core.bool hasBuiltIn() => $_has(2);
  @$pb.TagNumber(3)
  void clearBuiltIn() => $_clearField(3);
  @$pb.TagNumber(3)
  BuiltInPolicyRef ensureBuiltIn() => $_ensure(2);

  @$pb.TagNumber(4)
  $core.bool get dynamicRulesEnabled => $_getBF(3);
  @$pb.TagNumber(4)
  set dynamicRulesEnabled($core.bool v) {
    $_setBool(3, v);
  }

  @$pb.TagNumber(4)
  $core.bool hasDynamicRulesEnabled() => $_has(3);
  @$pb.TagNumber(4)
  void clearDynamicRulesEnabled() => $_clearField(4);

  @$pb.TagNumber(5)
  $core.String get profileContentSha256 => $_getSZ(4);
  @$pb.TagNumber(5)
  set profileContentSha256($core.String v) {
    $_setString(4, v);
  }

  @$pb.TagNumber(5)
  $core.bool hasProfileContentSha256() => $_has(4);
  @$pb.TagNumber(5)
  void clearProfileContentSha256() => $_clearField(5);
}

class RoutingPolicyImpact extends $pb.GeneratedMessage {
  factory RoutingPolicyImpact({
    $core.String? oldProfileContentSha256,
    $core.String? newProfileContentSha256,
    $core.String? oldPolicySha256,
    $core.String? newPolicySha256,
    RoutingPolicyCompatibility? compatibility,
    $core.Iterable<RoutingPolicyIssue>? issues,
    $core.bool? requiresUserDecision,
  }) {
    final $result = create();
    if (oldProfileContentSha256 != null) {
      $result.oldProfileContentSha256 = oldProfileContentSha256;
    }
    if (newProfileContentSha256 != null) {
      $result.newProfileContentSha256 = newProfileContentSha256;
    }
    if (oldPolicySha256 != null) {
      $result.oldPolicySha256 = oldPolicySha256;
    }
    if (newPolicySha256 != null) {
      $result.newPolicySha256 = newPolicySha256;
    }
    if (compatibility != null) {
      $result.compatibility = compatibility;
    }
    if (issues != null) {
      $result.issues.addAll(issues);
    }
    if (requiresUserDecision != null) {
      $result.requiresUserDecision = requiresUserDecision;
    }
    return $result;
  }
  RoutingPolicyImpact._() : super();
  factory RoutingPolicyImpact.fromBuffer($core.List<$core.int> i,
          [$pb.ExtensionRegistry r = $pb.ExtensionRegistry.EMPTY]) =>
      create()..mergeFromBuffer(i, r);
  factory RoutingPolicyImpact.fromJson($core.String i,
          [$pb.ExtensionRegistry r = $pb.ExtensionRegistry.EMPTY]) =>
      create()..mergeFromJson(i, r);

  static final $pb.BuilderInfo _i = $pb.BuilderInfo(
      _omitMessageNames ? '' : 'RoutingPolicyImpact',
      package: const $pb.PackageName(_omitMessageNames ? '' : 'netpilot.v1'),
      createEmptyInstance: create)
    ..aOS(1, _omitFieldNames ? '' : 'oldProfileContentSha256')
    ..aOS(2, _omitFieldNames ? '' : 'newProfileContentSha256')
    ..aOS(3, _omitFieldNames ? '' : 'oldPolicySha256')
    ..aOS(4, _omitFieldNames ? '' : 'newPolicySha256')
    ..e<RoutingPolicyCompatibility>(
        5, _omitFieldNames ? '' : 'compatibility', $pb.PbFieldType.OE,
        defaultOrMaker:
            RoutingPolicyCompatibility.ROUTING_POLICY_COMPATIBILITY_UNSPECIFIED,
        valueOf: RoutingPolicyCompatibility.valueOf,
        enumValues: RoutingPolicyCompatibility.values)
    ..pc<RoutingPolicyIssue>(
        6, _omitFieldNames ? '' : 'issues', $pb.PbFieldType.PM,
        subBuilder: RoutingPolicyIssue.create)
    ..aOB(7, _omitFieldNames ? '' : 'requiresUserDecision')
    ..hasRequiredFields = false;

  @$core.Deprecated('Using this can add significant overhead to your binary. '
      'Use [GeneratedMessageGenericExtensions.deepCopy] instead. '
      'Will be removed in next major version')
  RoutingPolicyImpact clone() => RoutingPolicyImpact()..mergeFromMessage(this);
  @$core.Deprecated('Using this can add significant overhead to your binary. '
      'Use [GeneratedMessageGenericExtensions.rebuild] instead. '
      'Will be removed in next major version')
  RoutingPolicyImpact copyWith(void Function(RoutingPolicyImpact) updates) =>
      super.copyWith((message) => updates(message as RoutingPolicyImpact))
          as RoutingPolicyImpact;

  $pb.BuilderInfo get info_ => _i;

  @$core.pragma('dart2js:noInline')
  static RoutingPolicyImpact create() => RoutingPolicyImpact._();
  RoutingPolicyImpact createEmptyInstance() => create();
  static $pb.PbList<RoutingPolicyImpact> createRepeated() =>
      $pb.PbList<RoutingPolicyImpact>();
  @$core.pragma('dart2js:noInline')
  static RoutingPolicyImpact getDefault() => _defaultInstance ??=
      $pb.GeneratedMessage.$_defaultFor<RoutingPolicyImpact>(create);
  static RoutingPolicyImpact? _defaultInstance;

  @$pb.TagNumber(1)
  $core.String get oldProfileContentSha256 => $_getSZ(0);
  @$pb.TagNumber(1)
  set oldProfileContentSha256($core.String v) {
    $_setString(0, v);
  }

  @$pb.TagNumber(1)
  $core.bool hasOldProfileContentSha256() => $_has(0);
  @$pb.TagNumber(1)
  void clearOldProfileContentSha256() => $_clearField(1);

  @$pb.TagNumber(2)
  $core.String get newProfileContentSha256 => $_getSZ(1);
  @$pb.TagNumber(2)
  set newProfileContentSha256($core.String v) {
    $_setString(1, v);
  }

  @$pb.TagNumber(2)
  $core.bool hasNewProfileContentSha256() => $_has(1);
  @$pb.TagNumber(2)
  void clearNewProfileContentSha256() => $_clearField(2);

  @$pb.TagNumber(3)
  $core.String get oldPolicySha256 => $_getSZ(2);
  @$pb.TagNumber(3)
  set oldPolicySha256($core.String v) {
    $_setString(2, v);
  }

  @$pb.TagNumber(3)
  $core.bool hasOldPolicySha256() => $_has(2);
  @$pb.TagNumber(3)
  void clearOldPolicySha256() => $_clearField(3);

  @$pb.TagNumber(4)
  $core.String get newPolicySha256 => $_getSZ(3);
  @$pb.TagNumber(4)
  set newPolicySha256($core.String v) {
    $_setString(3, v);
  }

  @$pb.TagNumber(4)
  $core.bool hasNewPolicySha256() => $_has(3);
  @$pb.TagNumber(4)
  void clearNewPolicySha256() => $_clearField(4);

  @$pb.TagNumber(5)
  RoutingPolicyCompatibility get compatibility => $_getN(4);
  @$pb.TagNumber(5)
  set compatibility(RoutingPolicyCompatibility v) {
    $_setField(5, v);
  }

  @$pb.TagNumber(5)
  $core.bool hasCompatibility() => $_has(4);
  @$pb.TagNumber(5)
  void clearCompatibility() => $_clearField(5);

  @$pb.TagNumber(6)
  $pb.PbList<RoutingPolicyIssue> get issues => $_getList(5);

  @$pb.TagNumber(7)
  $core.bool get requiresUserDecision => $_getBF(6);
  @$pb.TagNumber(7)
  set requiresUserDecision($core.bool v) {
    $_setBool(6, v);
  }

  @$pb.TagNumber(7)
  $core.bool hasRequiresUserDecision() => $_has(6);
  @$pb.TagNumber(7)
  void clearRequiresUserDecision() => $_clearField(7);
}

class RuleOverlay extends $pb.GeneratedMessage {
  factory RuleOverlay({
    $core.String? id,
    $core.String? profileId,
    $core.String? name,
    $core.bool? enabled,
    $core.String? kind,
    $core.String? value,
    $core.Iterable<PathRef>? candidatePaths,
    RuntimeStrategy? strategy,
    $fixnum.Int64? cacheTtlSeconds,
    PathRef? fixedPath,
    $fixnum.Int64? createdUnixSeconds,
    $fixnum.Int64? updatedUnixSeconds,
  }) {
    final $result = create();
    if (id != null) {
      $result.id = id;
    }
    if (profileId != null) {
      $result.profileId = profileId;
    }
    if (name != null) {
      $result.name = name;
    }
    if (enabled != null) {
      $result.enabled = enabled;
    }
    if (kind != null) {
      $result.kind = kind;
    }
    if (value != null) {
      $result.value = value;
    }
    if (candidatePaths != null) {
      $result.candidatePaths.addAll(candidatePaths);
    }
    if (strategy != null) {
      $result.strategy = strategy;
    }
    if (cacheTtlSeconds != null) {
      $result.cacheTtlSeconds = cacheTtlSeconds;
    }
    if (fixedPath != null) {
      $result.fixedPath = fixedPath;
    }
    if (createdUnixSeconds != null) {
      $result.createdUnixSeconds = createdUnixSeconds;
    }
    if (updatedUnixSeconds != null) {
      $result.updatedUnixSeconds = updatedUnixSeconds;
    }
    return $result;
  }
  RuleOverlay._() : super();
  factory RuleOverlay.fromBuffer($core.List<$core.int> i,
          [$pb.ExtensionRegistry r = $pb.ExtensionRegistry.EMPTY]) =>
      create()..mergeFromBuffer(i, r);
  factory RuleOverlay.fromJson($core.String i,
          [$pb.ExtensionRegistry r = $pb.ExtensionRegistry.EMPTY]) =>
      create()..mergeFromJson(i, r);

  static final $pb.BuilderInfo _i = $pb.BuilderInfo(
      _omitMessageNames ? '' : 'RuleOverlay',
      package: const $pb.PackageName(_omitMessageNames ? '' : 'netpilot.v1'),
      createEmptyInstance: create)
    ..aOS(1, _omitFieldNames ? '' : 'id')
    ..aOS(2, _omitFieldNames ? '' : 'profileId')
    ..aOS(3, _omitFieldNames ? '' : 'name')
    ..aOB(4, _omitFieldNames ? '' : 'enabled')
    ..aOS(5, _omitFieldNames ? '' : 'kind')
    ..aOS(6, _omitFieldNames ? '' : 'value')
    ..pc<PathRef>(
        7, _omitFieldNames ? '' : 'candidatePaths', $pb.PbFieldType.PM,
        subBuilder: PathRef.create)
    ..e<RuntimeStrategy>(
        8, _omitFieldNames ? '' : 'strategy', $pb.PbFieldType.OE,
        defaultOrMaker: RuntimeStrategy.RUNTIME_STRATEGY_UNSPECIFIED,
        valueOf: RuntimeStrategy.valueOf,
        enumValues: RuntimeStrategy.values)
    ..aInt64(9, _omitFieldNames ? '' : 'cacheTtlSeconds')
    ..aOM<PathRef>(10, _omitFieldNames ? '' : 'fixedPath',
        subBuilder: PathRef.create)
    ..aInt64(11, _omitFieldNames ? '' : 'createdUnixSeconds')
    ..aInt64(12, _omitFieldNames ? '' : 'updatedUnixSeconds')
    ..hasRequiredFields = false;

  @$core.Deprecated('Using this can add significant overhead to your binary. '
      'Use [GeneratedMessageGenericExtensions.deepCopy] instead. '
      'Will be removed in next major version')
  RuleOverlay clone() => RuleOverlay()..mergeFromMessage(this);
  @$core.Deprecated('Using this can add significant overhead to your binary. '
      'Use [GeneratedMessageGenericExtensions.rebuild] instead. '
      'Will be removed in next major version')
  RuleOverlay copyWith(void Function(RuleOverlay) updates) =>
      super.copyWith((message) => updates(message as RuleOverlay))
          as RuleOverlay;

  $pb.BuilderInfo get info_ => _i;

  @$core.pragma('dart2js:noInline')
  static RuleOverlay create() => RuleOverlay._();
  RuleOverlay createEmptyInstance() => create();
  static $pb.PbList<RuleOverlay> createRepeated() => $pb.PbList<RuleOverlay>();
  @$core.pragma('dart2js:noInline')
  static RuleOverlay getDefault() => _defaultInstance ??=
      $pb.GeneratedMessage.$_defaultFor<RuleOverlay>(create);
  static RuleOverlay? _defaultInstance;

  @$pb.TagNumber(1)
  $core.String get id => $_getSZ(0);
  @$pb.TagNumber(1)
  set id($core.String v) {
    $_setString(0, v);
  }

  @$pb.TagNumber(1)
  $core.bool hasId() => $_has(0);
  @$pb.TagNumber(1)
  void clearId() => $_clearField(1);

  @$pb.TagNumber(2)
  $core.String get profileId => $_getSZ(1);
  @$pb.TagNumber(2)
  set profileId($core.String v) {
    $_setString(1, v);
  }

  @$pb.TagNumber(2)
  $core.bool hasProfileId() => $_has(1);
  @$pb.TagNumber(2)
  void clearProfileId() => $_clearField(2);

  @$pb.TagNumber(3)
  $core.String get name => $_getSZ(2);
  @$pb.TagNumber(3)
  set name($core.String v) {
    $_setString(2, v);
  }

  @$pb.TagNumber(3)
  $core.bool hasName() => $_has(2);
  @$pb.TagNumber(3)
  void clearName() => $_clearField(3);

  @$pb.TagNumber(4)
  $core.bool get enabled => $_getBF(3);
  @$pb.TagNumber(4)
  set enabled($core.bool v) {
    $_setBool(3, v);
  }

  @$pb.TagNumber(4)
  $core.bool hasEnabled() => $_has(3);
  @$pb.TagNumber(4)
  void clearEnabled() => $_clearField(4);

  @$pb.TagNumber(5)
  $core.String get kind => $_getSZ(4);
  @$pb.TagNumber(5)
  set kind($core.String v) {
    $_setString(4, v);
  }

  @$pb.TagNumber(5)
  $core.bool hasKind() => $_has(4);
  @$pb.TagNumber(5)
  void clearKind() => $_clearField(5);

  @$pb.TagNumber(6)
  $core.String get value => $_getSZ(5);
  @$pb.TagNumber(6)
  set value($core.String v) {
    $_setString(5, v);
  }

  @$pb.TagNumber(6)
  $core.bool hasValue() => $_has(5);
  @$pb.TagNumber(6)
  void clearValue() => $_clearField(6);

  @$pb.TagNumber(7)
  $pb.PbList<PathRef> get candidatePaths => $_getList(6);

  @$pb.TagNumber(8)
  RuntimeStrategy get strategy => $_getN(7);
  @$pb.TagNumber(8)
  set strategy(RuntimeStrategy v) {
    $_setField(8, v);
  }

  @$pb.TagNumber(8)
  $core.bool hasStrategy() => $_has(7);
  @$pb.TagNumber(8)
  void clearStrategy() => $_clearField(8);

  @$pb.TagNumber(9)
  $fixnum.Int64 get cacheTtlSeconds => $_getI64(8);
  @$pb.TagNumber(9)
  set cacheTtlSeconds($fixnum.Int64 v) {
    $_setInt64(8, v);
  }

  @$pb.TagNumber(9)
  $core.bool hasCacheTtlSeconds() => $_has(8);
  @$pb.TagNumber(9)
  void clearCacheTtlSeconds() => $_clearField(9);

  @$pb.TagNumber(10)
  PathRef get fixedPath => $_getN(9);
  @$pb.TagNumber(10)
  set fixedPath(PathRef v) {
    $_setField(10, v);
  }

  @$pb.TagNumber(10)
  $core.bool hasFixedPath() => $_has(9);
  @$pb.TagNumber(10)
  void clearFixedPath() => $_clearField(10);
  @$pb.TagNumber(10)
  PathRef ensureFixedPath() => $_ensure(9);

  @$pb.TagNumber(11)
  $fixnum.Int64 get createdUnixSeconds => $_getI64(10);
  @$pb.TagNumber(11)
  set createdUnixSeconds($fixnum.Int64 v) {
    $_setInt64(10, v);
  }

  @$pb.TagNumber(11)
  $core.bool hasCreatedUnixSeconds() => $_has(10);
  @$pb.TagNumber(11)
  void clearCreatedUnixSeconds() => $_clearField(11);

  @$pb.TagNumber(12)
  $fixnum.Int64 get updatedUnixSeconds => $_getI64(11);
  @$pb.TagNumber(12)
  set updatedUnixSeconds($fixnum.Int64 v) {
    $_setInt64(11, v);
  }

  @$pb.TagNumber(12)
  $core.bool hasUpdatedUnixSeconds() => $_has(11);
  @$pb.TagNumber(12)
  void clearUpdatedUnixSeconds() => $_clearField(12);
}

class DecisionCache extends $pb.GeneratedMessage {
  factory DecisionCache({
    $core.String? id,
    $core.String? profileId,
    $core.String? matchKind,
    $core.String? matchValue,
    PathRef? selectedPath,
    RuntimeStrategy? strategy,
    $core.String? reason,
    $core.double? confidence,
    $fixnum.Int64? latencyMs,
    $fixnum.Int64? throughputBps,
    $core.double? successRate,
    $core.String? source,
    $core.int? sampleCount,
    $fixnum.Int64? lastSampleUnixSeconds,
    $fixnum.Int64? createdUnixSeconds,
    $fixnum.Int64? updatedUnixSeconds,
    $fixnum.Int64? expiresUnixSeconds,
  }) {
    final $result = create();
    if (id != null) {
      $result.id = id;
    }
    if (profileId != null) {
      $result.profileId = profileId;
    }
    if (matchKind != null) {
      $result.matchKind = matchKind;
    }
    if (matchValue != null) {
      $result.matchValue = matchValue;
    }
    if (selectedPath != null) {
      $result.selectedPath = selectedPath;
    }
    if (strategy != null) {
      $result.strategy = strategy;
    }
    if (reason != null) {
      $result.reason = reason;
    }
    if (confidence != null) {
      $result.confidence = confidence;
    }
    if (latencyMs != null) {
      $result.latencyMs = latencyMs;
    }
    if (throughputBps != null) {
      $result.throughputBps = throughputBps;
    }
    if (successRate != null) {
      $result.successRate = successRate;
    }
    if (source != null) {
      $result.source = source;
    }
    if (sampleCount != null) {
      $result.sampleCount = sampleCount;
    }
    if (lastSampleUnixSeconds != null) {
      $result.lastSampleUnixSeconds = lastSampleUnixSeconds;
    }
    if (createdUnixSeconds != null) {
      $result.createdUnixSeconds = createdUnixSeconds;
    }
    if (updatedUnixSeconds != null) {
      $result.updatedUnixSeconds = updatedUnixSeconds;
    }
    if (expiresUnixSeconds != null) {
      $result.expiresUnixSeconds = expiresUnixSeconds;
    }
    return $result;
  }
  DecisionCache._() : super();
  factory DecisionCache.fromBuffer($core.List<$core.int> i,
          [$pb.ExtensionRegistry r = $pb.ExtensionRegistry.EMPTY]) =>
      create()..mergeFromBuffer(i, r);
  factory DecisionCache.fromJson($core.String i,
          [$pb.ExtensionRegistry r = $pb.ExtensionRegistry.EMPTY]) =>
      create()..mergeFromJson(i, r);

  static final $pb.BuilderInfo _i = $pb.BuilderInfo(
      _omitMessageNames ? '' : 'DecisionCache',
      package: const $pb.PackageName(_omitMessageNames ? '' : 'netpilot.v1'),
      createEmptyInstance: create)
    ..aOS(1, _omitFieldNames ? '' : 'id')
    ..aOS(2, _omitFieldNames ? '' : 'profileId')
    ..aOS(3, _omitFieldNames ? '' : 'matchKind')
    ..aOS(4, _omitFieldNames ? '' : 'matchValue')
    ..aOM<PathRef>(5, _omitFieldNames ? '' : 'selectedPath',
        subBuilder: PathRef.create)
    ..e<RuntimeStrategy>(
        6, _omitFieldNames ? '' : 'strategy', $pb.PbFieldType.OE,
        defaultOrMaker: RuntimeStrategy.RUNTIME_STRATEGY_UNSPECIFIED,
        valueOf: RuntimeStrategy.valueOf,
        enumValues: RuntimeStrategy.values)
    ..aOS(7, _omitFieldNames ? '' : 'reason')
    ..a<$core.double>(
        8, _omitFieldNames ? '' : 'confidence', $pb.PbFieldType.OD)
    ..aInt64(9, _omitFieldNames ? '' : 'latencyMs')
    ..aInt64(10, _omitFieldNames ? '' : 'throughputBps')
    ..a<$core.double>(
        11, _omitFieldNames ? '' : 'successRate', $pb.PbFieldType.OD)
    ..aOS(12, _omitFieldNames ? '' : 'source')
    ..a<$core.int>(
        13, _omitFieldNames ? '' : 'sampleCount', $pb.PbFieldType.OU3)
    ..aInt64(14, _omitFieldNames ? '' : 'lastSampleUnixSeconds')
    ..aInt64(15, _omitFieldNames ? '' : 'createdUnixSeconds')
    ..aInt64(16, _omitFieldNames ? '' : 'updatedUnixSeconds')
    ..aInt64(17, _omitFieldNames ? '' : 'expiresUnixSeconds')
    ..hasRequiredFields = false;

  @$core.Deprecated('Using this can add significant overhead to your binary. '
      'Use [GeneratedMessageGenericExtensions.deepCopy] instead. '
      'Will be removed in next major version')
  DecisionCache clone() => DecisionCache()..mergeFromMessage(this);
  @$core.Deprecated('Using this can add significant overhead to your binary. '
      'Use [GeneratedMessageGenericExtensions.rebuild] instead. '
      'Will be removed in next major version')
  DecisionCache copyWith(void Function(DecisionCache) updates) =>
      super.copyWith((message) => updates(message as DecisionCache))
          as DecisionCache;

  $pb.BuilderInfo get info_ => _i;

  @$core.pragma('dart2js:noInline')
  static DecisionCache create() => DecisionCache._();
  DecisionCache createEmptyInstance() => create();
  static $pb.PbList<DecisionCache> createRepeated() =>
      $pb.PbList<DecisionCache>();
  @$core.pragma('dart2js:noInline')
  static DecisionCache getDefault() => _defaultInstance ??=
      $pb.GeneratedMessage.$_defaultFor<DecisionCache>(create);
  static DecisionCache? _defaultInstance;

  @$pb.TagNumber(1)
  $core.String get id => $_getSZ(0);
  @$pb.TagNumber(1)
  set id($core.String v) {
    $_setString(0, v);
  }

  @$pb.TagNumber(1)
  $core.bool hasId() => $_has(0);
  @$pb.TagNumber(1)
  void clearId() => $_clearField(1);

  @$pb.TagNumber(2)
  $core.String get profileId => $_getSZ(1);
  @$pb.TagNumber(2)
  set profileId($core.String v) {
    $_setString(1, v);
  }

  @$pb.TagNumber(2)
  $core.bool hasProfileId() => $_has(1);
  @$pb.TagNumber(2)
  void clearProfileId() => $_clearField(2);

  @$pb.TagNumber(3)
  $core.String get matchKind => $_getSZ(2);
  @$pb.TagNumber(3)
  set matchKind($core.String v) {
    $_setString(2, v);
  }

  @$pb.TagNumber(3)
  $core.bool hasMatchKind() => $_has(2);
  @$pb.TagNumber(3)
  void clearMatchKind() => $_clearField(3);

  @$pb.TagNumber(4)
  $core.String get matchValue => $_getSZ(3);
  @$pb.TagNumber(4)
  set matchValue($core.String v) {
    $_setString(3, v);
  }

  @$pb.TagNumber(4)
  $core.bool hasMatchValue() => $_has(3);
  @$pb.TagNumber(4)
  void clearMatchValue() => $_clearField(4);

  @$pb.TagNumber(5)
  PathRef get selectedPath => $_getN(4);
  @$pb.TagNumber(5)
  set selectedPath(PathRef v) {
    $_setField(5, v);
  }

  @$pb.TagNumber(5)
  $core.bool hasSelectedPath() => $_has(4);
  @$pb.TagNumber(5)
  void clearSelectedPath() => $_clearField(5);
  @$pb.TagNumber(5)
  PathRef ensureSelectedPath() => $_ensure(4);

  @$pb.TagNumber(6)
  RuntimeStrategy get strategy => $_getN(5);
  @$pb.TagNumber(6)
  set strategy(RuntimeStrategy v) {
    $_setField(6, v);
  }

  @$pb.TagNumber(6)
  $core.bool hasStrategy() => $_has(5);
  @$pb.TagNumber(6)
  void clearStrategy() => $_clearField(6);

  @$pb.TagNumber(7)
  $core.String get reason => $_getSZ(6);
  @$pb.TagNumber(7)
  set reason($core.String v) {
    $_setString(6, v);
  }

  @$pb.TagNumber(7)
  $core.bool hasReason() => $_has(6);
  @$pb.TagNumber(7)
  void clearReason() => $_clearField(7);

  @$pb.TagNumber(8)
  $core.double get confidence => $_getN(7);
  @$pb.TagNumber(8)
  set confidence($core.double v) {
    $_setDouble(7, v);
  }

  @$pb.TagNumber(8)
  $core.bool hasConfidence() => $_has(7);
  @$pb.TagNumber(8)
  void clearConfidence() => $_clearField(8);

  @$pb.TagNumber(9)
  $fixnum.Int64 get latencyMs => $_getI64(8);
  @$pb.TagNumber(9)
  set latencyMs($fixnum.Int64 v) {
    $_setInt64(8, v);
  }

  @$pb.TagNumber(9)
  $core.bool hasLatencyMs() => $_has(8);
  @$pb.TagNumber(9)
  void clearLatencyMs() => $_clearField(9);

  @$pb.TagNumber(10)
  $fixnum.Int64 get throughputBps => $_getI64(9);
  @$pb.TagNumber(10)
  set throughputBps($fixnum.Int64 v) {
    $_setInt64(9, v);
  }

  @$pb.TagNumber(10)
  $core.bool hasThroughputBps() => $_has(9);
  @$pb.TagNumber(10)
  void clearThroughputBps() => $_clearField(10);

  @$pb.TagNumber(11)
  $core.double get successRate => $_getN(10);
  @$pb.TagNumber(11)
  set successRate($core.double v) {
    $_setDouble(10, v);
  }

  @$pb.TagNumber(11)
  $core.bool hasSuccessRate() => $_has(10);
  @$pb.TagNumber(11)
  void clearSuccessRate() => $_clearField(11);

  @$pb.TagNumber(12)
  $core.String get source => $_getSZ(11);
  @$pb.TagNumber(12)
  set source($core.String v) {
    $_setString(11, v);
  }

  @$pb.TagNumber(12)
  $core.bool hasSource() => $_has(11);
  @$pb.TagNumber(12)
  void clearSource() => $_clearField(12);

  @$pb.TagNumber(13)
  $core.int get sampleCount => $_getIZ(12);
  @$pb.TagNumber(13)
  set sampleCount($core.int v) {
    $_setUnsignedInt32(12, v);
  }

  @$pb.TagNumber(13)
  $core.bool hasSampleCount() => $_has(12);
  @$pb.TagNumber(13)
  void clearSampleCount() => $_clearField(13);

  @$pb.TagNumber(14)
  $fixnum.Int64 get lastSampleUnixSeconds => $_getI64(13);
  @$pb.TagNumber(14)
  set lastSampleUnixSeconds($fixnum.Int64 v) {
    $_setInt64(13, v);
  }

  @$pb.TagNumber(14)
  $core.bool hasLastSampleUnixSeconds() => $_has(13);
  @$pb.TagNumber(14)
  void clearLastSampleUnixSeconds() => $_clearField(14);

  @$pb.TagNumber(15)
  $fixnum.Int64 get createdUnixSeconds => $_getI64(14);
  @$pb.TagNumber(15)
  set createdUnixSeconds($fixnum.Int64 v) {
    $_setInt64(14, v);
  }

  @$pb.TagNumber(15)
  $core.bool hasCreatedUnixSeconds() => $_has(14);
  @$pb.TagNumber(15)
  void clearCreatedUnixSeconds() => $_clearField(15);

  @$pb.TagNumber(16)
  $fixnum.Int64 get updatedUnixSeconds => $_getI64(15);
  @$pb.TagNumber(16)
  set updatedUnixSeconds($fixnum.Int64 v) {
    $_setInt64(15, v);
  }

  @$pb.TagNumber(16)
  $core.bool hasUpdatedUnixSeconds() => $_has(15);
  @$pb.TagNumber(16)
  void clearUpdatedUnixSeconds() => $_clearField(16);

  @$pb.TagNumber(17)
  $fixnum.Int64 get expiresUnixSeconds => $_getI64(16);
  @$pb.TagNumber(17)
  set expiresUnixSeconds($fixnum.Int64 v) {
    $_setInt64(16, v);
  }

  @$pb.TagNumber(17)
  $core.bool hasExpiresUnixSeconds() => $_has(16);
  @$pb.TagNumber(17)
  void clearExpiresUnixSeconds() => $_clearField(17);
}

class RuntimeObservation extends $pb.GeneratedMessage {
  factory RuntimeObservation({
    $core.String? id,
    $core.String? profileId,
    $core.String? state,
    $core.String? host,
    $core.String? destination,
    $core.String? rule,
    $core.String? outbound,
    $core.String? outboundType,
    $core.Iterable<$core.String>? chain,
    $fixnum.Int64? uploadBytes,
    $fixnum.Int64? downloadBytes,
    $fixnum.Int64? createdUnixSeconds,
    $fixnum.Int64? observedUnixSeconds,
    $fixnum.Int64? closedUnixSeconds,
    $core.bool? suspect,
    $core.String? reason,
    RuntimeEvidenceProvenance? provenance,
    $core.String? network,
  }) {
    final $result = create();
    if (id != null) {
      $result.id = id;
    }
    if (profileId != null) {
      $result.profileId = profileId;
    }
    if (state != null) {
      $result.state = state;
    }
    if (host != null) {
      $result.host = host;
    }
    if (destination != null) {
      $result.destination = destination;
    }
    if (rule != null) {
      $result.rule = rule;
    }
    if (outbound != null) {
      $result.outbound = outbound;
    }
    if (outboundType != null) {
      $result.outboundType = outboundType;
    }
    if (chain != null) {
      $result.chain.addAll(chain);
    }
    if (uploadBytes != null) {
      $result.uploadBytes = uploadBytes;
    }
    if (downloadBytes != null) {
      $result.downloadBytes = downloadBytes;
    }
    if (createdUnixSeconds != null) {
      $result.createdUnixSeconds = createdUnixSeconds;
    }
    if (observedUnixSeconds != null) {
      $result.observedUnixSeconds = observedUnixSeconds;
    }
    if (closedUnixSeconds != null) {
      $result.closedUnixSeconds = closedUnixSeconds;
    }
    if (suspect != null) {
      $result.suspect = suspect;
    }
    if (reason != null) {
      $result.reason = reason;
    }
    if (provenance != null) {
      $result.provenance = provenance;
    }
    if (network != null) {
      $result.network = network;
    }
    return $result;
  }
  RuntimeObservation._() : super();
  factory RuntimeObservation.fromBuffer($core.List<$core.int> i,
          [$pb.ExtensionRegistry r = $pb.ExtensionRegistry.EMPTY]) =>
      create()..mergeFromBuffer(i, r);
  factory RuntimeObservation.fromJson($core.String i,
          [$pb.ExtensionRegistry r = $pb.ExtensionRegistry.EMPTY]) =>
      create()..mergeFromJson(i, r);

  static final $pb.BuilderInfo _i = $pb.BuilderInfo(
      _omitMessageNames ? '' : 'RuntimeObservation',
      package: const $pb.PackageName(_omitMessageNames ? '' : 'netpilot.v1'),
      createEmptyInstance: create)
    ..aOS(1, _omitFieldNames ? '' : 'id')
    ..aOS(2, _omitFieldNames ? '' : 'profileId')
    ..aOS(3, _omitFieldNames ? '' : 'state')
    ..aOS(4, _omitFieldNames ? '' : 'host')
    ..aOS(5, _omitFieldNames ? '' : 'destination')
    ..aOS(6, _omitFieldNames ? '' : 'rule')
    ..aOS(7, _omitFieldNames ? '' : 'outbound')
    ..aOS(8, _omitFieldNames ? '' : 'outboundType')
    ..pPS(9, _omitFieldNames ? '' : 'chain')
    ..aInt64(10, _omitFieldNames ? '' : 'uploadBytes')
    ..aInt64(11, _omitFieldNames ? '' : 'downloadBytes')
    ..aInt64(12, _omitFieldNames ? '' : 'createdUnixSeconds')
    ..aInt64(13, _omitFieldNames ? '' : 'observedUnixSeconds')
    ..aInt64(14, _omitFieldNames ? '' : 'closedUnixSeconds')
    ..aOB(15, _omitFieldNames ? '' : 'suspect')
    ..aOS(16, _omitFieldNames ? '' : 'reason')
    ..aOM<RuntimeEvidenceProvenance>(17, _omitFieldNames ? '' : 'provenance',
        subBuilder: RuntimeEvidenceProvenance.create)
    ..aOS(18, _omitFieldNames ? '' : 'network')
    ..hasRequiredFields = false;

  @$core.Deprecated('Using this can add significant overhead to your binary. '
      'Use [GeneratedMessageGenericExtensions.deepCopy] instead. '
      'Will be removed in next major version')
  RuntimeObservation clone() => RuntimeObservation()..mergeFromMessage(this);
  @$core.Deprecated('Using this can add significant overhead to your binary. '
      'Use [GeneratedMessageGenericExtensions.rebuild] instead. '
      'Will be removed in next major version')
  RuntimeObservation copyWith(void Function(RuntimeObservation) updates) =>
      super.copyWith((message) => updates(message as RuntimeObservation))
          as RuntimeObservation;

  $pb.BuilderInfo get info_ => _i;

  @$core.pragma('dart2js:noInline')
  static RuntimeObservation create() => RuntimeObservation._();
  RuntimeObservation createEmptyInstance() => create();
  static $pb.PbList<RuntimeObservation> createRepeated() =>
      $pb.PbList<RuntimeObservation>();
  @$core.pragma('dart2js:noInline')
  static RuntimeObservation getDefault() => _defaultInstance ??=
      $pb.GeneratedMessage.$_defaultFor<RuntimeObservation>(create);
  static RuntimeObservation? _defaultInstance;

  @$pb.TagNumber(1)
  $core.String get id => $_getSZ(0);
  @$pb.TagNumber(1)
  set id($core.String v) {
    $_setString(0, v);
  }

  @$pb.TagNumber(1)
  $core.bool hasId() => $_has(0);
  @$pb.TagNumber(1)
  void clearId() => $_clearField(1);

  @$pb.TagNumber(2)
  $core.String get profileId => $_getSZ(1);
  @$pb.TagNumber(2)
  set profileId($core.String v) {
    $_setString(1, v);
  }

  @$pb.TagNumber(2)
  $core.bool hasProfileId() => $_has(1);
  @$pb.TagNumber(2)
  void clearProfileId() => $_clearField(2);

  @$pb.TagNumber(3)
  $core.String get state => $_getSZ(2);
  @$pb.TagNumber(3)
  set state($core.String v) {
    $_setString(2, v);
  }

  @$pb.TagNumber(3)
  $core.bool hasState() => $_has(2);
  @$pb.TagNumber(3)
  void clearState() => $_clearField(3);

  @$pb.TagNumber(4)
  $core.String get host => $_getSZ(3);
  @$pb.TagNumber(4)
  set host($core.String v) {
    $_setString(3, v);
  }

  @$pb.TagNumber(4)
  $core.bool hasHost() => $_has(3);
  @$pb.TagNumber(4)
  void clearHost() => $_clearField(4);

  @$pb.TagNumber(5)
  $core.String get destination => $_getSZ(4);
  @$pb.TagNumber(5)
  set destination($core.String v) {
    $_setString(4, v);
  }

  @$pb.TagNumber(5)
  $core.bool hasDestination() => $_has(4);
  @$pb.TagNumber(5)
  void clearDestination() => $_clearField(5);

  @$pb.TagNumber(6)
  $core.String get rule => $_getSZ(5);
  @$pb.TagNumber(6)
  set rule($core.String v) {
    $_setString(5, v);
  }

  @$pb.TagNumber(6)
  $core.bool hasRule() => $_has(5);
  @$pb.TagNumber(6)
  void clearRule() => $_clearField(6);

  @$pb.TagNumber(7)
  $core.String get outbound => $_getSZ(6);
  @$pb.TagNumber(7)
  set outbound($core.String v) {
    $_setString(6, v);
  }

  @$pb.TagNumber(7)
  $core.bool hasOutbound() => $_has(6);
  @$pb.TagNumber(7)
  void clearOutbound() => $_clearField(7);

  @$pb.TagNumber(8)
  $core.String get outboundType => $_getSZ(7);
  @$pb.TagNumber(8)
  set outboundType($core.String v) {
    $_setString(7, v);
  }

  @$pb.TagNumber(8)
  $core.bool hasOutboundType() => $_has(7);
  @$pb.TagNumber(8)
  void clearOutboundType() => $_clearField(8);

  @$pb.TagNumber(9)
  $pb.PbList<$core.String> get chain => $_getList(8);

  @$pb.TagNumber(10)
  $fixnum.Int64 get uploadBytes => $_getI64(9);
  @$pb.TagNumber(10)
  set uploadBytes($fixnum.Int64 v) {
    $_setInt64(9, v);
  }

  @$pb.TagNumber(10)
  $core.bool hasUploadBytes() => $_has(9);
  @$pb.TagNumber(10)
  void clearUploadBytes() => $_clearField(10);

  @$pb.TagNumber(11)
  $fixnum.Int64 get downloadBytes => $_getI64(10);
  @$pb.TagNumber(11)
  set downloadBytes($fixnum.Int64 v) {
    $_setInt64(10, v);
  }

  @$pb.TagNumber(11)
  $core.bool hasDownloadBytes() => $_has(10);
  @$pb.TagNumber(11)
  void clearDownloadBytes() => $_clearField(11);

  @$pb.TagNumber(12)
  $fixnum.Int64 get createdUnixSeconds => $_getI64(11);
  @$pb.TagNumber(12)
  set createdUnixSeconds($fixnum.Int64 v) {
    $_setInt64(11, v);
  }

  @$pb.TagNumber(12)
  $core.bool hasCreatedUnixSeconds() => $_has(11);
  @$pb.TagNumber(12)
  void clearCreatedUnixSeconds() => $_clearField(12);

  @$pb.TagNumber(13)
  $fixnum.Int64 get observedUnixSeconds => $_getI64(12);
  @$pb.TagNumber(13)
  set observedUnixSeconds($fixnum.Int64 v) {
    $_setInt64(12, v);
  }

  @$pb.TagNumber(13)
  $core.bool hasObservedUnixSeconds() => $_has(12);
  @$pb.TagNumber(13)
  void clearObservedUnixSeconds() => $_clearField(13);

  @$pb.TagNumber(14)
  $fixnum.Int64 get closedUnixSeconds => $_getI64(13);
  @$pb.TagNumber(14)
  set closedUnixSeconds($fixnum.Int64 v) {
    $_setInt64(13, v);
  }

  @$pb.TagNumber(14)
  $core.bool hasClosedUnixSeconds() => $_has(13);
  @$pb.TagNumber(14)
  void clearClosedUnixSeconds() => $_clearField(14);

  @$pb.TagNumber(15)
  $core.bool get suspect => $_getBF(14);
  @$pb.TagNumber(15)
  set suspect($core.bool v) {
    $_setBool(14, v);
  }

  @$pb.TagNumber(15)
  $core.bool hasSuspect() => $_has(14);
  @$pb.TagNumber(15)
  void clearSuspect() => $_clearField(15);

  @$pb.TagNumber(16)
  $core.String get reason => $_getSZ(15);
  @$pb.TagNumber(16)
  set reason($core.String v) {
    $_setString(15, v);
  }

  @$pb.TagNumber(16)
  $core.bool hasReason() => $_has(15);
  @$pb.TagNumber(16)
  void clearReason() => $_clearField(16);

  /// Query projection populated by Core. ReportRuntimeObservationsRequest items
  /// must leave this unset: the request-level provenance is the sole ingestion
  /// authority and Core installs it on every accepted live/durable item.
  @$pb.TagNumber(17)
  RuntimeEvidenceProvenance get provenance => $_getN(16);
  @$pb.TagNumber(17)
  set provenance(RuntimeEvidenceProvenance v) {
    $_setField(17, v);
  }

  @$pb.TagNumber(17)
  $core.bool hasProvenance() => $_has(16);
  @$pb.TagNumber(17)
  void clearProvenance() => $_clearField(17);
  @$pb.TagNumber(17)
  RuntimeEvidenceProvenance ensureProvenance() => $_ensure(16);

  /// Transport reported by the connection monitor. Current producers emit
  /// "tcp" or "udp"; empty means the producer did not record the transport.
  @$pb.TagNumber(18)
  $core.String get network => $_getSZ(17);
  @$pb.TagNumber(18)
  set network($core.String v) {
    $_setString(17, v);
  }

  @$pb.TagNumber(18)
  $core.bool hasNetwork() => $_has(17);
  @$pb.TagNumber(18)
  void clearNetwork() => $_clearField(18);
}

class MetricSample extends $pb.GeneratedMessage {
  factory MetricSample({
    $core.String? profileId,
    $core.String? matchKind,
    $core.String? matchValue,
    PathRef? path,
    $core.bool? success,
    $fixnum.Int64? latencyMs,
    $fixnum.Int64? throughputBps,
    $fixnum.Int64? transferBytes,
    $core.String? failureReason,
    $fixnum.Int64? recordedUnixSeconds,
    $core.String? id,
    RuntimeEvidenceProvenance? provenance,
    $core.String? networkContextId,
    $fixnum.Int64? routePlanGeneration,
    FlowAttemptSource? attemptSource,
  }) {
    final $result = create();
    if (profileId != null) {
      $result.profileId = profileId;
    }
    if (matchKind != null) {
      $result.matchKind = matchKind;
    }
    if (matchValue != null) {
      $result.matchValue = matchValue;
    }
    if (path != null) {
      $result.path = path;
    }
    if (success != null) {
      $result.success = success;
    }
    if (latencyMs != null) {
      $result.latencyMs = latencyMs;
    }
    if (throughputBps != null) {
      $result.throughputBps = throughputBps;
    }
    if (transferBytes != null) {
      $result.transferBytes = transferBytes;
    }
    if (failureReason != null) {
      $result.failureReason = failureReason;
    }
    if (recordedUnixSeconds != null) {
      $result.recordedUnixSeconds = recordedUnixSeconds;
    }
    if (id != null) {
      $result.id = id;
    }
    if (provenance != null) {
      $result.provenance = provenance;
    }
    if (networkContextId != null) {
      $result.networkContextId = networkContextId;
    }
    if (routePlanGeneration != null) {
      $result.routePlanGeneration = routePlanGeneration;
    }
    if (attemptSource != null) {
      $result.attemptSource = attemptSource;
    }
    return $result;
  }
  MetricSample._() : super();
  factory MetricSample.fromBuffer($core.List<$core.int> i,
          [$pb.ExtensionRegistry r = $pb.ExtensionRegistry.EMPTY]) =>
      create()..mergeFromBuffer(i, r);
  factory MetricSample.fromJson($core.String i,
          [$pb.ExtensionRegistry r = $pb.ExtensionRegistry.EMPTY]) =>
      create()..mergeFromJson(i, r);

  static final $pb.BuilderInfo _i = $pb.BuilderInfo(
      _omitMessageNames ? '' : 'MetricSample',
      package: const $pb.PackageName(_omitMessageNames ? '' : 'netpilot.v1'),
      createEmptyInstance: create)
    ..aOS(1, _omitFieldNames ? '' : 'profileId')
    ..aOS(2, _omitFieldNames ? '' : 'matchKind')
    ..aOS(3, _omitFieldNames ? '' : 'matchValue')
    ..aOM<PathRef>(4, _omitFieldNames ? '' : 'path', subBuilder: PathRef.create)
    ..aOB(5, _omitFieldNames ? '' : 'success')
    ..aInt64(6, _omitFieldNames ? '' : 'latencyMs')
    ..aInt64(7, _omitFieldNames ? '' : 'throughputBps')
    ..aInt64(8, _omitFieldNames ? '' : 'transferBytes')
    ..aOS(9, _omitFieldNames ? '' : 'failureReason')
    ..aInt64(10, _omitFieldNames ? '' : 'recordedUnixSeconds')
    ..aOS(11, _omitFieldNames ? '' : 'id')
    ..aOM<RuntimeEvidenceProvenance>(12, _omitFieldNames ? '' : 'provenance',
        subBuilder: RuntimeEvidenceProvenance.create)
    ..aOS(13, _omitFieldNames ? '' : 'networkContextId')
    ..a<$fixnum.Int64>(
        14, _omitFieldNames ? '' : 'routePlanGeneration', $pb.PbFieldType.OU6,
        defaultOrMaker: $fixnum.Int64.ZERO)
    ..e<FlowAttemptSource>(
        15, _omitFieldNames ? '' : 'attemptSource', $pb.PbFieldType.OE,
        defaultOrMaker: FlowAttemptSource.FLOW_ATTEMPT_SOURCE_UNSPECIFIED,
        valueOf: FlowAttemptSource.valueOf,
        enumValues: FlowAttemptSource.values)
    ..hasRequiredFields = false;

  @$core.Deprecated('Using this can add significant overhead to your binary. '
      'Use [GeneratedMessageGenericExtensions.deepCopy] instead. '
      'Will be removed in next major version')
  MetricSample clone() => MetricSample()..mergeFromMessage(this);
  @$core.Deprecated('Using this can add significant overhead to your binary. '
      'Use [GeneratedMessageGenericExtensions.rebuild] instead. '
      'Will be removed in next major version')
  MetricSample copyWith(void Function(MetricSample) updates) =>
      super.copyWith((message) => updates(message as MetricSample))
          as MetricSample;

  $pb.BuilderInfo get info_ => _i;

  @$core.pragma('dart2js:noInline')
  static MetricSample create() => MetricSample._();
  MetricSample createEmptyInstance() => create();
  static $pb.PbList<MetricSample> createRepeated() =>
      $pb.PbList<MetricSample>();
  @$core.pragma('dart2js:noInline')
  static MetricSample getDefault() => _defaultInstance ??=
      $pb.GeneratedMessage.$_defaultFor<MetricSample>(create);
  static MetricSample? _defaultInstance;

  @$pb.TagNumber(1)
  $core.String get profileId => $_getSZ(0);
  @$pb.TagNumber(1)
  set profileId($core.String v) {
    $_setString(0, v);
  }

  @$pb.TagNumber(1)
  $core.bool hasProfileId() => $_has(0);
  @$pb.TagNumber(1)
  void clearProfileId() => $_clearField(1);

  @$pb.TagNumber(2)
  $core.String get matchKind => $_getSZ(1);
  @$pb.TagNumber(2)
  set matchKind($core.String v) {
    $_setString(1, v);
  }

  @$pb.TagNumber(2)
  $core.bool hasMatchKind() => $_has(1);
  @$pb.TagNumber(2)
  void clearMatchKind() => $_clearField(2);

  @$pb.TagNumber(3)
  $core.String get matchValue => $_getSZ(2);
  @$pb.TagNumber(3)
  set matchValue($core.String v) {
    $_setString(2, v);
  }

  @$pb.TagNumber(3)
  $core.bool hasMatchValue() => $_has(2);
  @$pb.TagNumber(3)
  void clearMatchValue() => $_clearField(3);

  @$pb.TagNumber(4)
  PathRef get path => $_getN(3);
  @$pb.TagNumber(4)
  set path(PathRef v) {
    $_setField(4, v);
  }

  @$pb.TagNumber(4)
  $core.bool hasPath() => $_has(3);
  @$pb.TagNumber(4)
  void clearPath() => $_clearField(4);
  @$pb.TagNumber(4)
  PathRef ensurePath() => $_ensure(3);

  @$pb.TagNumber(5)
  $core.bool get success => $_getBF(4);
  @$pb.TagNumber(5)
  set success($core.bool v) {
    $_setBool(4, v);
  }

  @$pb.TagNumber(5)
  $core.bool hasSuccess() => $_has(4);
  @$pb.TagNumber(5)
  void clearSuccess() => $_clearField(5);

  @$pb.TagNumber(6)
  $fixnum.Int64 get latencyMs => $_getI64(5);
  @$pb.TagNumber(6)
  set latencyMs($fixnum.Int64 v) {
    $_setInt64(5, v);
  }

  @$pb.TagNumber(6)
  $core.bool hasLatencyMs() => $_has(5);
  @$pb.TagNumber(6)
  void clearLatencyMs() => $_clearField(6);

  @$pb.TagNumber(7)
  $fixnum.Int64 get throughputBps => $_getI64(6);
  @$pb.TagNumber(7)
  set throughputBps($fixnum.Int64 v) {
    $_setInt64(6, v);
  }

  @$pb.TagNumber(7)
  $core.bool hasThroughputBps() => $_has(6);
  @$pb.TagNumber(7)
  void clearThroughputBps() => $_clearField(7);

  @$pb.TagNumber(8)
  $fixnum.Int64 get transferBytes => $_getI64(7);
  @$pb.TagNumber(8)
  set transferBytes($fixnum.Int64 v) {
    $_setInt64(7, v);
  }

  @$pb.TagNumber(8)
  $core.bool hasTransferBytes() => $_has(7);
  @$pb.TagNumber(8)
  void clearTransferBytes() => $_clearField(8);

  @$pb.TagNumber(9)
  $core.String get failureReason => $_getSZ(8);
  @$pb.TagNumber(9)
  set failureReason($core.String v) {
    $_setString(8, v);
  }

  @$pb.TagNumber(9)
  $core.bool hasFailureReason() => $_has(8);
  @$pb.TagNumber(9)
  void clearFailureReason() => $_clearField(9);

  @$pb.TagNumber(10)
  $fixnum.Int64 get recordedUnixSeconds => $_getI64(9);
  @$pb.TagNumber(10)
  set recordedUnixSeconds($fixnum.Int64 v) {
    $_setInt64(9, v);
  }

  @$pb.TagNumber(10)
  $core.bool hasRecordedUnixSeconds() => $_has(9);
  @$pb.TagNumber(10)
  void clearRecordedUnixSeconds() => $_clearField(10);

  /// Stable ingestion identity generated by the platform host. It allows an
  /// uncertain report response to be retried without increasing learning weight.
  @$pb.TagNumber(11)
  $core.String get id => $_getSZ(10);
  @$pb.TagNumber(11)
  set id($core.String v) {
    $_setString(10, v);
  }

  @$pb.TagNumber(11)
  $core.bool hasId() => $_has(10);
  @$pb.TagNumber(11)
  void clearId() => $_clearField(11);

  /// Query and rollback projection populated by Core. ReportMetricSamplesRequest
  /// items must leave this unset; their exact scope comes only from the batch.
  @$pb.TagNumber(12)
  RuntimeEvidenceProvenance get provenance => $_getN(11);
  @$pb.TagNumber(12)
  set provenance(RuntimeEvidenceProvenance v) {
    $_setField(12, v);
  }

  @$pb.TagNumber(12)
  $core.bool hasProvenance() => $_has(11);
  @$pb.TagNumber(12)
  void clearProvenance() => $_clearField(12);
  @$pb.TagNumber(12)
  RuntimeEvidenceProvenance ensureProvenance() => $_ensure(11);

  @$pb.TagNumber(13)
  $core.String get networkContextId => $_getSZ(12);
  @$pb.TagNumber(13)
  set networkContextId($core.String v) {
    $_setString(12, v);
  }

  @$pb.TagNumber(13)
  $core.bool hasNetworkContextId() => $_has(12);
  @$pb.TagNumber(13)
  void clearNetworkContextId() => $_clearField(13);

  @$pb.TagNumber(14)
  $fixnum.Int64 get routePlanGeneration => $_getI64(13);
  @$pb.TagNumber(14)
  set routePlanGeneration($fixnum.Int64 v) {
    $_setInt64(13, v);
  }

  @$pb.TagNumber(14)
  $core.bool hasRoutePlanGeneration() => $_has(13);
  @$pb.TagNumber(14)
  void clearRoutePlanGeneration() => $_clearField(14);

  @$pb.TagNumber(15)
  FlowAttemptSource get attemptSource => $_getN(14);
  @$pb.TagNumber(15)
  set attemptSource(FlowAttemptSource v) {
    $_setField(15, v);
  }

  @$pb.TagNumber(15)
  $core.bool hasAttemptSource() => $_has(14);
  @$pb.TagNumber(15)
  void clearAttemptSource() => $_clearField(15);
}

class RuntimeChange extends $pb.GeneratedMessage {
  factory RuntimeChange({
    $core.String? id,
    $core.String? profileId,
    $core.String? kind,
    $core.String? action,
    $core.String? targetId,
    $core.String? matchKind,
    $core.String? matchValue,
    $core.String? selectedPath,
    $core.String? summary,
    $core.String? rollbackAction,
    RuntimePolicy? previousRuntimePolicy,
    RuleOverlay? previousRuleOverlay,
    DecisionCache? previousDecisionCache,
    $core.Iterable<MetricSample>? previousMetricSamples,
    $fixnum.Int64? createdUnixSeconds,
  }) {
    final $result = create();
    if (id != null) {
      $result.id = id;
    }
    if (profileId != null) {
      $result.profileId = profileId;
    }
    if (kind != null) {
      $result.kind = kind;
    }
    if (action != null) {
      $result.action = action;
    }
    if (targetId != null) {
      $result.targetId = targetId;
    }
    if (matchKind != null) {
      $result.matchKind = matchKind;
    }
    if (matchValue != null) {
      $result.matchValue = matchValue;
    }
    if (selectedPath != null) {
      $result.selectedPath = selectedPath;
    }
    if (summary != null) {
      $result.summary = summary;
    }
    if (rollbackAction != null) {
      $result.rollbackAction = rollbackAction;
    }
    if (previousRuntimePolicy != null) {
      $result.previousRuntimePolicy = previousRuntimePolicy;
    }
    if (previousRuleOverlay != null) {
      $result.previousRuleOverlay = previousRuleOverlay;
    }
    if (previousDecisionCache != null) {
      $result.previousDecisionCache = previousDecisionCache;
    }
    if (previousMetricSamples != null) {
      $result.previousMetricSamples.addAll(previousMetricSamples);
    }
    if (createdUnixSeconds != null) {
      $result.createdUnixSeconds = createdUnixSeconds;
    }
    return $result;
  }
  RuntimeChange._() : super();
  factory RuntimeChange.fromBuffer($core.List<$core.int> i,
          [$pb.ExtensionRegistry r = $pb.ExtensionRegistry.EMPTY]) =>
      create()..mergeFromBuffer(i, r);
  factory RuntimeChange.fromJson($core.String i,
          [$pb.ExtensionRegistry r = $pb.ExtensionRegistry.EMPTY]) =>
      create()..mergeFromJson(i, r);

  static final $pb.BuilderInfo _i = $pb.BuilderInfo(
      _omitMessageNames ? '' : 'RuntimeChange',
      package: const $pb.PackageName(_omitMessageNames ? '' : 'netpilot.v1'),
      createEmptyInstance: create)
    ..aOS(1, _omitFieldNames ? '' : 'id')
    ..aOS(2, _omitFieldNames ? '' : 'profileId')
    ..aOS(3, _omitFieldNames ? '' : 'kind')
    ..aOS(4, _omitFieldNames ? '' : 'action')
    ..aOS(5, _omitFieldNames ? '' : 'targetId')
    ..aOS(6, _omitFieldNames ? '' : 'matchKind')
    ..aOS(7, _omitFieldNames ? '' : 'matchValue')
    ..aOS(8, _omitFieldNames ? '' : 'selectedPath')
    ..aOS(9, _omitFieldNames ? '' : 'summary')
    ..aOS(10, _omitFieldNames ? '' : 'rollbackAction')
    ..aOM<RuntimePolicy>(11, _omitFieldNames ? '' : 'previousRuntimePolicy',
        subBuilder: RuntimePolicy.create)
    ..aOM<RuleOverlay>(12, _omitFieldNames ? '' : 'previousRuleOverlay',
        subBuilder: RuleOverlay.create)
    ..aOM<DecisionCache>(13, _omitFieldNames ? '' : 'previousDecisionCache',
        subBuilder: DecisionCache.create)
    ..pc<MetricSample>(
        14, _omitFieldNames ? '' : 'previousMetricSamples', $pb.PbFieldType.PM,
        subBuilder: MetricSample.create)
    ..aInt64(15, _omitFieldNames ? '' : 'createdUnixSeconds')
    ..hasRequiredFields = false;

  @$core.Deprecated('Using this can add significant overhead to your binary. '
      'Use [GeneratedMessageGenericExtensions.deepCopy] instead. '
      'Will be removed in next major version')
  RuntimeChange clone() => RuntimeChange()..mergeFromMessage(this);
  @$core.Deprecated('Using this can add significant overhead to your binary. '
      'Use [GeneratedMessageGenericExtensions.rebuild] instead. '
      'Will be removed in next major version')
  RuntimeChange copyWith(void Function(RuntimeChange) updates) =>
      super.copyWith((message) => updates(message as RuntimeChange))
          as RuntimeChange;

  $pb.BuilderInfo get info_ => _i;

  @$core.pragma('dart2js:noInline')
  static RuntimeChange create() => RuntimeChange._();
  RuntimeChange createEmptyInstance() => create();
  static $pb.PbList<RuntimeChange> createRepeated() =>
      $pb.PbList<RuntimeChange>();
  @$core.pragma('dart2js:noInline')
  static RuntimeChange getDefault() => _defaultInstance ??=
      $pb.GeneratedMessage.$_defaultFor<RuntimeChange>(create);
  static RuntimeChange? _defaultInstance;

  @$pb.TagNumber(1)
  $core.String get id => $_getSZ(0);
  @$pb.TagNumber(1)
  set id($core.String v) {
    $_setString(0, v);
  }

  @$pb.TagNumber(1)
  $core.bool hasId() => $_has(0);
  @$pb.TagNumber(1)
  void clearId() => $_clearField(1);

  @$pb.TagNumber(2)
  $core.String get profileId => $_getSZ(1);
  @$pb.TagNumber(2)
  set profileId($core.String v) {
    $_setString(1, v);
  }

  @$pb.TagNumber(2)
  $core.bool hasProfileId() => $_has(1);
  @$pb.TagNumber(2)
  void clearProfileId() => $_clearField(2);

  @$pb.TagNumber(3)
  $core.String get kind => $_getSZ(2);
  @$pb.TagNumber(3)
  set kind($core.String v) {
    $_setString(2, v);
  }

  @$pb.TagNumber(3)
  $core.bool hasKind() => $_has(2);
  @$pb.TagNumber(3)
  void clearKind() => $_clearField(3);

  @$pb.TagNumber(4)
  $core.String get action => $_getSZ(3);
  @$pb.TagNumber(4)
  set action($core.String v) {
    $_setString(3, v);
  }

  @$pb.TagNumber(4)
  $core.bool hasAction() => $_has(3);
  @$pb.TagNumber(4)
  void clearAction() => $_clearField(4);

  @$pb.TagNumber(5)
  $core.String get targetId => $_getSZ(4);
  @$pb.TagNumber(5)
  set targetId($core.String v) {
    $_setString(4, v);
  }

  @$pb.TagNumber(5)
  $core.bool hasTargetId() => $_has(4);
  @$pb.TagNumber(5)
  void clearTargetId() => $_clearField(5);

  @$pb.TagNumber(6)
  $core.String get matchKind => $_getSZ(5);
  @$pb.TagNumber(6)
  set matchKind($core.String v) {
    $_setString(5, v);
  }

  @$pb.TagNumber(6)
  $core.bool hasMatchKind() => $_has(5);
  @$pb.TagNumber(6)
  void clearMatchKind() => $_clearField(6);

  @$pb.TagNumber(7)
  $core.String get matchValue => $_getSZ(6);
  @$pb.TagNumber(7)
  set matchValue($core.String v) {
    $_setString(6, v);
  }

  @$pb.TagNumber(7)
  $core.bool hasMatchValue() => $_has(6);
  @$pb.TagNumber(7)
  void clearMatchValue() => $_clearField(7);

  @$pb.TagNumber(8)
  $core.String get selectedPath => $_getSZ(7);
  @$pb.TagNumber(8)
  set selectedPath($core.String v) {
    $_setString(7, v);
  }

  @$pb.TagNumber(8)
  $core.bool hasSelectedPath() => $_has(7);
  @$pb.TagNumber(8)
  void clearSelectedPath() => $_clearField(8);

  @$pb.TagNumber(9)
  $core.String get summary => $_getSZ(8);
  @$pb.TagNumber(9)
  set summary($core.String v) {
    $_setString(8, v);
  }

  @$pb.TagNumber(9)
  $core.bool hasSummary() => $_has(8);
  @$pb.TagNumber(9)
  void clearSummary() => $_clearField(9);

  @$pb.TagNumber(10)
  $core.String get rollbackAction => $_getSZ(9);
  @$pb.TagNumber(10)
  set rollbackAction($core.String v) {
    $_setString(9, v);
  }

  @$pb.TagNumber(10)
  $core.bool hasRollbackAction() => $_has(9);
  @$pb.TagNumber(10)
  void clearRollbackAction() => $_clearField(10);

  @$pb.TagNumber(11)
  RuntimePolicy get previousRuntimePolicy => $_getN(10);
  @$pb.TagNumber(11)
  set previousRuntimePolicy(RuntimePolicy v) {
    $_setField(11, v);
  }

  @$pb.TagNumber(11)
  $core.bool hasPreviousRuntimePolicy() => $_has(10);
  @$pb.TagNumber(11)
  void clearPreviousRuntimePolicy() => $_clearField(11);
  @$pb.TagNumber(11)
  RuntimePolicy ensurePreviousRuntimePolicy() => $_ensure(10);

  @$pb.TagNumber(12)
  RuleOverlay get previousRuleOverlay => $_getN(11);
  @$pb.TagNumber(12)
  set previousRuleOverlay(RuleOverlay v) {
    $_setField(12, v);
  }

  @$pb.TagNumber(12)
  $core.bool hasPreviousRuleOverlay() => $_has(11);
  @$pb.TagNumber(12)
  void clearPreviousRuleOverlay() => $_clearField(12);
  @$pb.TagNumber(12)
  RuleOverlay ensurePreviousRuleOverlay() => $_ensure(11);

  @$pb.TagNumber(13)
  DecisionCache get previousDecisionCache => $_getN(12);
  @$pb.TagNumber(13)
  set previousDecisionCache(DecisionCache v) {
    $_setField(13, v);
  }

  @$pb.TagNumber(13)
  $core.bool hasPreviousDecisionCache() => $_has(12);
  @$pb.TagNumber(13)
  void clearPreviousDecisionCache() => $_clearField(13);
  @$pb.TagNumber(13)
  DecisionCache ensurePreviousDecisionCache() => $_ensure(12);

  @$pb.TagNumber(14)
  $pb.PbList<MetricSample> get previousMetricSamples => $_getList(13);

  @$pb.TagNumber(15)
  $fixnum.Int64 get createdUnixSeconds => $_getI64(14);
  @$pb.TagNumber(15)
  set createdUnixSeconds($fixnum.Int64 v) {
    $_setInt64(14, v);
  }

  @$pb.TagNumber(15)
  $core.bool hasCreatedUnixSeconds() => $_has(14);
  @$pb.TagNumber(15)
  void clearCreatedUnixSeconds() => $_clearField(15);
}

class RuntimeConfigRequest extends $pb.GeneratedMessage {
  factory RuntimeConfigRequest({
    $core.String? profileId,
    $core.int? observationLimit,
    $core.int? metricSampleLimit,
    $core.int? changeHistoryLimit,
  }) {
    final $result = create();
    if (profileId != null) {
      $result.profileId = profileId;
    }
    if (observationLimit != null) {
      $result.observationLimit = observationLimit;
    }
    if (metricSampleLimit != null) {
      $result.metricSampleLimit = metricSampleLimit;
    }
    if (changeHistoryLimit != null) {
      $result.changeHistoryLimit = changeHistoryLimit;
    }
    return $result;
  }
  RuntimeConfigRequest._() : super();
  factory RuntimeConfigRequest.fromBuffer($core.List<$core.int> i,
          [$pb.ExtensionRegistry r = $pb.ExtensionRegistry.EMPTY]) =>
      create()..mergeFromBuffer(i, r);
  factory RuntimeConfigRequest.fromJson($core.String i,
          [$pb.ExtensionRegistry r = $pb.ExtensionRegistry.EMPTY]) =>
      create()..mergeFromJson(i, r);

  static final $pb.BuilderInfo _i = $pb.BuilderInfo(
      _omitMessageNames ? '' : 'RuntimeConfigRequest',
      package: const $pb.PackageName(_omitMessageNames ? '' : 'netpilot.v1'),
      createEmptyInstance: create)
    ..aOS(1, _omitFieldNames ? '' : 'profileId')
    ..a<$core.int>(
        2, _omitFieldNames ? '' : 'observationLimit', $pb.PbFieldType.OU3)
    ..a<$core.int>(
        3, _omitFieldNames ? '' : 'metricSampleLimit', $pb.PbFieldType.OU3)
    ..a<$core.int>(
        4, _omitFieldNames ? '' : 'changeHistoryLimit', $pb.PbFieldType.OU3)
    ..hasRequiredFields = false;

  @$core.Deprecated('Using this can add significant overhead to your binary. '
      'Use [GeneratedMessageGenericExtensions.deepCopy] instead. '
      'Will be removed in next major version')
  RuntimeConfigRequest clone() =>
      RuntimeConfigRequest()..mergeFromMessage(this);
  @$core.Deprecated('Using this can add significant overhead to your binary. '
      'Use [GeneratedMessageGenericExtensions.rebuild] instead. '
      'Will be removed in next major version')
  RuntimeConfigRequest copyWith(void Function(RuntimeConfigRequest) updates) =>
      super.copyWith((message) => updates(message as RuntimeConfigRequest))
          as RuntimeConfigRequest;

  $pb.BuilderInfo get info_ => _i;

  @$core.pragma('dart2js:noInline')
  static RuntimeConfigRequest create() => RuntimeConfigRequest._();
  RuntimeConfigRequest createEmptyInstance() => create();
  static $pb.PbList<RuntimeConfigRequest> createRepeated() =>
      $pb.PbList<RuntimeConfigRequest>();
  @$core.pragma('dart2js:noInline')
  static RuntimeConfigRequest getDefault() => _defaultInstance ??=
      $pb.GeneratedMessage.$_defaultFor<RuntimeConfigRequest>(create);
  static RuntimeConfigRequest? _defaultInstance;

  @$pb.TagNumber(1)
  $core.String get profileId => $_getSZ(0);
  @$pb.TagNumber(1)
  set profileId($core.String v) {
    $_setString(0, v);
  }

  @$pb.TagNumber(1)
  $core.bool hasProfileId() => $_has(0);
  @$pb.TagNumber(1)
  void clearProfileId() => $_clearField(1);

  @$pb.TagNumber(2)
  $core.int get observationLimit => $_getIZ(1);
  @$pb.TagNumber(2)
  set observationLimit($core.int v) {
    $_setUnsignedInt32(1, v);
  }

  @$pb.TagNumber(2)
  $core.bool hasObservationLimit() => $_has(1);
  @$pb.TagNumber(2)
  void clearObservationLimit() => $_clearField(2);

  @$pb.TagNumber(3)
  $core.int get metricSampleLimit => $_getIZ(2);
  @$pb.TagNumber(3)
  set metricSampleLimit($core.int v) {
    $_setUnsignedInt32(2, v);
  }

  @$pb.TagNumber(3)
  $core.bool hasMetricSampleLimit() => $_has(2);
  @$pb.TagNumber(3)
  void clearMetricSampleLimit() => $_clearField(3);

  @$pb.TagNumber(4)
  $core.int get changeHistoryLimit => $_getIZ(3);
  @$pb.TagNumber(4)
  set changeHistoryLimit($core.int v) {
    $_setUnsignedInt32(3, v);
  }

  @$pb.TagNumber(4)
  $core.bool hasChangeHistoryLimit() => $_has(3);
  @$pb.TagNumber(4)
  void clearChangeHistoryLimit() => $_clearField(4);
}

class RuntimeConfigResponse extends $pb.GeneratedMessage {
  factory RuntimeConfigResponse({
    $core.String? profileId,
    RuntimePolicy? runtimePolicy,
    $core.Iterable<PathRef>? availablePaths,
    $core.Iterable<RuleOverlay>? ruleOverlays,
    $core.Iterable<DecisionCache>? decisionCache,
    $core.Iterable<RuntimeObservation>? observations,
    $core.int? observationTotal,
    $core.Iterable<MetricSample>? metricSamples,
    $core.int? metricSampleTotal,
    $core.Iterable<RuntimeChange>? changeHistory,
    $0.StateVersion? stateVersion,
    $core.int? changeHistoryTotal,
    RoutingPolicyBundle? routingPolicy,
    AdaptiveRoutingPolicySummary? adaptiveRoutingPolicy,
    AdaptiveRoutingMigrationPreview? adaptiveRoutingMigration,
  }) {
    final $result = create();
    if (profileId != null) {
      $result.profileId = profileId;
    }
    if (runtimePolicy != null) {
      $result.runtimePolicy = runtimePolicy;
    }
    if (availablePaths != null) {
      $result.availablePaths.addAll(availablePaths);
    }
    if (ruleOverlays != null) {
      $result.ruleOverlays.addAll(ruleOverlays);
    }
    if (decisionCache != null) {
      $result.decisionCache.addAll(decisionCache);
    }
    if (observations != null) {
      $result.observations.addAll(observations);
    }
    if (observationTotal != null) {
      $result.observationTotal = observationTotal;
    }
    if (metricSamples != null) {
      $result.metricSamples.addAll(metricSamples);
    }
    if (metricSampleTotal != null) {
      $result.metricSampleTotal = metricSampleTotal;
    }
    if (changeHistory != null) {
      $result.changeHistory.addAll(changeHistory);
    }
    if (stateVersion != null) {
      $result.stateVersion = stateVersion;
    }
    if (changeHistoryTotal != null) {
      $result.changeHistoryTotal = changeHistoryTotal;
    }
    if (routingPolicy != null) {
      $result.routingPolicy = routingPolicy;
    }
    if (adaptiveRoutingPolicy != null) {
      $result.adaptiveRoutingPolicy = adaptiveRoutingPolicy;
    }
    if (adaptiveRoutingMigration != null) {
      $result.adaptiveRoutingMigration = adaptiveRoutingMigration;
    }
    return $result;
  }
  RuntimeConfigResponse._() : super();
  factory RuntimeConfigResponse.fromBuffer($core.List<$core.int> i,
          [$pb.ExtensionRegistry r = $pb.ExtensionRegistry.EMPTY]) =>
      create()..mergeFromBuffer(i, r);
  factory RuntimeConfigResponse.fromJson($core.String i,
          [$pb.ExtensionRegistry r = $pb.ExtensionRegistry.EMPTY]) =>
      create()..mergeFromJson(i, r);

  static final $pb.BuilderInfo _i = $pb.BuilderInfo(
      _omitMessageNames ? '' : 'RuntimeConfigResponse',
      package: const $pb.PackageName(_omitMessageNames ? '' : 'netpilot.v1'),
      createEmptyInstance: create)
    ..aOS(1, _omitFieldNames ? '' : 'profileId')
    ..aOM<RuntimePolicy>(2, _omitFieldNames ? '' : 'runtimePolicy',
        subBuilder: RuntimePolicy.create)
    ..pc<PathRef>(
        3, _omitFieldNames ? '' : 'availablePaths', $pb.PbFieldType.PM,
        subBuilder: PathRef.create)
    ..pc<RuleOverlay>(
        4, _omitFieldNames ? '' : 'ruleOverlays', $pb.PbFieldType.PM,
        subBuilder: RuleOverlay.create)
    ..pc<DecisionCache>(
        5, _omitFieldNames ? '' : 'decisionCache', $pb.PbFieldType.PM,
        subBuilder: DecisionCache.create)
    ..pc<RuntimeObservation>(
        6, _omitFieldNames ? '' : 'observations', $pb.PbFieldType.PM,
        subBuilder: RuntimeObservation.create)
    ..a<$core.int>(
        7, _omitFieldNames ? '' : 'observationTotal', $pb.PbFieldType.OU3)
    ..pc<MetricSample>(
        8, _omitFieldNames ? '' : 'metricSamples', $pb.PbFieldType.PM,
        subBuilder: MetricSample.create)
    ..a<$core.int>(
        9, _omitFieldNames ? '' : 'metricSampleTotal', $pb.PbFieldType.OU3)
    ..pc<RuntimeChange>(
        10, _omitFieldNames ? '' : 'changeHistory', $pb.PbFieldType.PM,
        subBuilder: RuntimeChange.create)
    ..aOM<$0.StateVersion>(11, _omitFieldNames ? '' : 'stateVersion',
        subBuilder: $0.StateVersion.create)
    ..a<$core.int>(
        12, _omitFieldNames ? '' : 'changeHistoryTotal', $pb.PbFieldType.OU3)
    ..aOM<RoutingPolicyBundle>(13, _omitFieldNames ? '' : 'routingPolicy',
        subBuilder: RoutingPolicyBundle.create)
    ..aOM<AdaptiveRoutingPolicySummary>(
        14, _omitFieldNames ? '' : 'adaptiveRoutingPolicy',
        subBuilder: AdaptiveRoutingPolicySummary.create)
    ..aOM<AdaptiveRoutingMigrationPreview>(
        15, _omitFieldNames ? '' : 'adaptiveRoutingMigration',
        subBuilder: AdaptiveRoutingMigrationPreview.create)
    ..hasRequiredFields = false;

  @$core.Deprecated('Using this can add significant overhead to your binary. '
      'Use [GeneratedMessageGenericExtensions.deepCopy] instead. '
      'Will be removed in next major version')
  RuntimeConfigResponse clone() =>
      RuntimeConfigResponse()..mergeFromMessage(this);
  @$core.Deprecated('Using this can add significant overhead to your binary. '
      'Use [GeneratedMessageGenericExtensions.rebuild] instead. '
      'Will be removed in next major version')
  RuntimeConfigResponse copyWith(
          void Function(RuntimeConfigResponse) updates) =>
      super.copyWith((message) => updates(message as RuntimeConfigResponse))
          as RuntimeConfigResponse;

  $pb.BuilderInfo get info_ => _i;

  @$core.pragma('dart2js:noInline')
  static RuntimeConfigResponse create() => RuntimeConfigResponse._();
  RuntimeConfigResponse createEmptyInstance() => create();
  static $pb.PbList<RuntimeConfigResponse> createRepeated() =>
      $pb.PbList<RuntimeConfigResponse>();
  @$core.pragma('dart2js:noInline')
  static RuntimeConfigResponse getDefault() => _defaultInstance ??=
      $pb.GeneratedMessage.$_defaultFor<RuntimeConfigResponse>(create);
  static RuntimeConfigResponse? _defaultInstance;

  @$pb.TagNumber(1)
  $core.String get profileId => $_getSZ(0);
  @$pb.TagNumber(1)
  set profileId($core.String v) {
    $_setString(0, v);
  }

  @$pb.TagNumber(1)
  $core.bool hasProfileId() => $_has(0);
  @$pb.TagNumber(1)
  void clearProfileId() => $_clearField(1);

  @$pb.TagNumber(2)
  RuntimePolicy get runtimePolicy => $_getN(1);
  @$pb.TagNumber(2)
  set runtimePolicy(RuntimePolicy v) {
    $_setField(2, v);
  }

  @$pb.TagNumber(2)
  $core.bool hasRuntimePolicy() => $_has(1);
  @$pb.TagNumber(2)
  void clearRuntimePolicy() => $_clearField(2);
  @$pb.TagNumber(2)
  RuntimePolicy ensureRuntimePolicy() => $_ensure(1);

  @$pb.TagNumber(3)
  $pb.PbList<PathRef> get availablePaths => $_getList(2);

  @$pb.TagNumber(4)
  $pb.PbList<RuleOverlay> get ruleOverlays => $_getList(3);

  @$pb.TagNumber(5)
  $pb.PbList<DecisionCache> get decisionCache => $_getList(4);

  @$pb.TagNumber(6)
  $pb.PbList<RuntimeObservation> get observations => $_getList(5);

  @$pb.TagNumber(7)
  $core.int get observationTotal => $_getIZ(6);
  @$pb.TagNumber(7)
  set observationTotal($core.int v) {
    $_setUnsignedInt32(6, v);
  }

  @$pb.TagNumber(7)
  $core.bool hasObservationTotal() => $_has(6);
  @$pb.TagNumber(7)
  void clearObservationTotal() => $_clearField(7);

  @$pb.TagNumber(8)
  $pb.PbList<MetricSample> get metricSamples => $_getList(7);

  @$pb.TagNumber(9)
  $core.int get metricSampleTotal => $_getIZ(8);
  @$pb.TagNumber(9)
  set metricSampleTotal($core.int v) {
    $_setUnsignedInt32(8, v);
  }

  @$pb.TagNumber(9)
  $core.bool hasMetricSampleTotal() => $_has(8);
  @$pb.TagNumber(9)
  void clearMetricSampleTotal() => $_clearField(9);

  @$pb.TagNumber(10)
  $pb.PbList<RuntimeChange> get changeHistory => $_getList(9);

  @$pb.TagNumber(11)
  $0.StateVersion get stateVersion => $_getN(10);
  @$pb.TagNumber(11)
  set stateVersion($0.StateVersion v) {
    $_setField(11, v);
  }

  @$pb.TagNumber(11)
  $core.bool hasStateVersion() => $_has(10);
  @$pb.TagNumber(11)
  void clearStateVersion() => $_clearField(11);
  @$pb.TagNumber(11)
  $0.StateVersion ensureStateVersion() => $_ensure(10);

  @$pb.TagNumber(12)
  $core.int get changeHistoryTotal => $_getIZ(11);
  @$pb.TagNumber(12)
  set changeHistoryTotal($core.int v) {
    $_setUnsignedInt32(11, v);
  }

  @$pb.TagNumber(12)
  $core.bool hasChangeHistoryTotal() => $_has(11);
  @$pb.TagNumber(12)
  void clearChangeHistoryTotal() => $_clearField(12);

  @$pb.TagNumber(13)
  RoutingPolicyBundle get routingPolicy => $_getN(12);
  @$pb.TagNumber(13)
  set routingPolicy(RoutingPolicyBundle v) {
    $_setField(13, v);
  }

  @$pb.TagNumber(13)
  $core.bool hasRoutingPolicy() => $_has(12);
  @$pb.TagNumber(13)
  void clearRoutingPolicy() => $_clearField(13);
  @$pb.TagNumber(13)
  RoutingPolicyBundle ensureRoutingPolicy() => $_ensure(12);

  @$pb.TagNumber(14)
  AdaptiveRoutingPolicySummary get adaptiveRoutingPolicy => $_getN(13);
  @$pb.TagNumber(14)
  set adaptiveRoutingPolicy(AdaptiveRoutingPolicySummary v) {
    $_setField(14, v);
  }

  @$pb.TagNumber(14)
  $core.bool hasAdaptiveRoutingPolicy() => $_has(13);
  @$pb.TagNumber(14)
  void clearAdaptiveRoutingPolicy() => $_clearField(14);
  @$pb.TagNumber(14)
  AdaptiveRoutingPolicySummary ensureAdaptiveRoutingPolicy() => $_ensure(13);

  @$pb.TagNumber(15)
  AdaptiveRoutingMigrationPreview get adaptiveRoutingMigration => $_getN(14);
  @$pb.TagNumber(15)
  set adaptiveRoutingMigration(AdaptiveRoutingMigrationPreview v) {
    $_setField(15, v);
  }

  @$pb.TagNumber(15)
  $core.bool hasAdaptiveRoutingMigration() => $_has(14);
  @$pb.TagNumber(15)
  void clearAdaptiveRoutingMigration() => $_clearField(15);
  @$pb.TagNumber(15)
  AdaptiveRoutingMigrationPreview ensureAdaptiveRoutingMigration() =>
      $_ensure(14);
}

/// MihomoExecutionSummary is projected by Core from the exact structured config
/// before YAML encoding. Flutter must render this typed evidence and must never
/// reinterpret config_yaml. config_tun_enabled describes Mihomo's YAML
/// tun.enable only: it is false for Android because VpnService owns the external
/// TUN and mobile/mihomo attaches to a duplicate of the borrowed descriptor.
class MihomoExecutionSummary extends $pb.GeneratedMessage {
  factory MihomoExecutionSummary({
    TunnelArtifactTunExecutionMode? tunExecutionMode,
    $core.bool? hostAutoRouteEnabled,
    $core.bool? hostStrictRouteEnabled,
    $core.bool? configTunEnabled,
    $core.bool? configAutoRouteEnabled,
    $core.bool? configStrictRouteEnabled,
    $core.bool? configRouteAutoDetectInterfaceEnabled,
    $core.bool? dnsHijackEnabled,
    $core.String? tunStack,
    $core.int? tunMtu,
    $core.int? routeRuleCount,
    $core.int? proxyCount,
    $core.int? proxyGroupCount,
    $core.String? firstMatchRuleTarget,
  }) {
    final $result = create();
    if (tunExecutionMode != null) {
      $result.tunExecutionMode = tunExecutionMode;
    }
    if (hostAutoRouteEnabled != null) {
      $result.hostAutoRouteEnabled = hostAutoRouteEnabled;
    }
    if (hostStrictRouteEnabled != null) {
      $result.hostStrictRouteEnabled = hostStrictRouteEnabled;
    }
    if (configTunEnabled != null) {
      $result.configTunEnabled = configTunEnabled;
    }
    if (configAutoRouteEnabled != null) {
      $result.configAutoRouteEnabled = configAutoRouteEnabled;
    }
    if (configStrictRouteEnabled != null) {
      $result.configStrictRouteEnabled = configStrictRouteEnabled;
    }
    if (configRouteAutoDetectInterfaceEnabled != null) {
      $result.configRouteAutoDetectInterfaceEnabled =
          configRouteAutoDetectInterfaceEnabled;
    }
    if (dnsHijackEnabled != null) {
      $result.dnsHijackEnabled = dnsHijackEnabled;
    }
    if (tunStack != null) {
      $result.tunStack = tunStack;
    }
    if (tunMtu != null) {
      $result.tunMtu = tunMtu;
    }
    if (routeRuleCount != null) {
      $result.routeRuleCount = routeRuleCount;
    }
    if (proxyCount != null) {
      $result.proxyCount = proxyCount;
    }
    if (proxyGroupCount != null) {
      $result.proxyGroupCount = proxyGroupCount;
    }
    if (firstMatchRuleTarget != null) {
      $result.firstMatchRuleTarget = firstMatchRuleTarget;
    }
    return $result;
  }
  MihomoExecutionSummary._() : super();
  factory MihomoExecutionSummary.fromBuffer($core.List<$core.int> i,
          [$pb.ExtensionRegistry r = $pb.ExtensionRegistry.EMPTY]) =>
      create()..mergeFromBuffer(i, r);
  factory MihomoExecutionSummary.fromJson($core.String i,
          [$pb.ExtensionRegistry r = $pb.ExtensionRegistry.EMPTY]) =>
      create()..mergeFromJson(i, r);

  static final $pb.BuilderInfo _i = $pb.BuilderInfo(
      _omitMessageNames ? '' : 'MihomoExecutionSummary',
      package: const $pb.PackageName(_omitMessageNames ? '' : 'netpilot.v1'),
      createEmptyInstance: create)
    ..e<TunnelArtifactTunExecutionMode>(
        1, _omitFieldNames ? '' : 'tunExecutionMode', $pb.PbFieldType.OE,
        defaultOrMaker: TunnelArtifactTunExecutionMode
            .TUNNEL_ARTIFACT_TUN_EXECUTION_MODE_UNSPECIFIED,
        valueOf: TunnelArtifactTunExecutionMode.valueOf,
        enumValues: TunnelArtifactTunExecutionMode.values)
    ..aOB(2, _omitFieldNames ? '' : 'hostAutoRouteEnabled')
    ..aOB(3, _omitFieldNames ? '' : 'hostStrictRouteEnabled')
    ..aOB(4, _omitFieldNames ? '' : 'configTunEnabled')
    ..aOB(5, _omitFieldNames ? '' : 'configAutoRouteEnabled')
    ..aOB(6, _omitFieldNames ? '' : 'configStrictRouteEnabled')
    ..aOB(7, _omitFieldNames ? '' : 'configRouteAutoDetectInterfaceEnabled')
    ..aOB(8, _omitFieldNames ? '' : 'dnsHijackEnabled')
    ..aOS(9, _omitFieldNames ? '' : 'tunStack')
    ..a<$core.int>(10, _omitFieldNames ? '' : 'tunMtu', $pb.PbFieldType.OU3)
    ..a<$core.int>(
        11, _omitFieldNames ? '' : 'routeRuleCount', $pb.PbFieldType.OU3)
    ..a<$core.int>(12, _omitFieldNames ? '' : 'proxyCount', $pb.PbFieldType.OU3)
    ..a<$core.int>(
        13, _omitFieldNames ? '' : 'proxyGroupCount', $pb.PbFieldType.OU3)
    ..aOS(14, _omitFieldNames ? '' : 'firstMatchRuleTarget')
    ..hasRequiredFields = false;

  @$core.Deprecated('Using this can add significant overhead to your binary. '
      'Use [GeneratedMessageGenericExtensions.deepCopy] instead. '
      'Will be removed in next major version')
  MihomoExecutionSummary clone() =>
      MihomoExecutionSummary()..mergeFromMessage(this);
  @$core.Deprecated('Using this can add significant overhead to your binary. '
      'Use [GeneratedMessageGenericExtensions.rebuild] instead. '
      'Will be removed in next major version')
  MihomoExecutionSummary copyWith(
          void Function(MihomoExecutionSummary) updates) =>
      super.copyWith((message) => updates(message as MihomoExecutionSummary))
          as MihomoExecutionSummary;

  $pb.BuilderInfo get info_ => _i;

  @$core.pragma('dart2js:noInline')
  static MihomoExecutionSummary create() => MihomoExecutionSummary._();
  MihomoExecutionSummary createEmptyInstance() => create();
  static $pb.PbList<MihomoExecutionSummary> createRepeated() =>
      $pb.PbList<MihomoExecutionSummary>();
  @$core.pragma('dart2js:noInline')
  static MihomoExecutionSummary getDefault() => _defaultInstance ??=
      $pb.GeneratedMessage.$_defaultFor<MihomoExecutionSummary>(create);
  static MihomoExecutionSummary? _defaultInstance;

  @$pb.TagNumber(1)
  TunnelArtifactTunExecutionMode get tunExecutionMode => $_getN(0);
  @$pb.TagNumber(1)
  set tunExecutionMode(TunnelArtifactTunExecutionMode v) {
    $_setField(1, v);
  }

  @$pb.TagNumber(1)
  $core.bool hasTunExecutionMode() => $_has(0);
  @$pb.TagNumber(1)
  void clearTunExecutionMode() => $_clearField(1);

  @$pb.TagNumber(2)
  $core.bool get hostAutoRouteEnabled => $_getBF(1);
  @$pb.TagNumber(2)
  set hostAutoRouteEnabled($core.bool v) {
    $_setBool(1, v);
  }

  @$pb.TagNumber(2)
  $core.bool hasHostAutoRouteEnabled() => $_has(1);
  @$pb.TagNumber(2)
  void clearHostAutoRouteEnabled() => $_clearField(2);

  @$pb.TagNumber(3)
  $core.bool get hostStrictRouteEnabled => $_getBF(2);
  @$pb.TagNumber(3)
  set hostStrictRouteEnabled($core.bool v) {
    $_setBool(2, v);
  }

  @$pb.TagNumber(3)
  $core.bool hasHostStrictRouteEnabled() => $_has(2);
  @$pb.TagNumber(3)
  void clearHostStrictRouteEnabled() => $_clearField(3);

  @$pb.TagNumber(4)
  $core.bool get configTunEnabled => $_getBF(3);
  @$pb.TagNumber(4)
  set configTunEnabled($core.bool v) {
    $_setBool(3, v);
  }

  @$pb.TagNumber(4)
  $core.bool hasConfigTunEnabled() => $_has(3);
  @$pb.TagNumber(4)
  void clearConfigTunEnabled() => $_clearField(4);

  @$pb.TagNumber(5)
  $core.bool get configAutoRouteEnabled => $_getBF(4);
  @$pb.TagNumber(5)
  set configAutoRouteEnabled($core.bool v) {
    $_setBool(4, v);
  }

  @$pb.TagNumber(5)
  $core.bool hasConfigAutoRouteEnabled() => $_has(4);
  @$pb.TagNumber(5)
  void clearConfigAutoRouteEnabled() => $_clearField(5);

  @$pb.TagNumber(6)
  $core.bool get configStrictRouteEnabled => $_getBF(5);
  @$pb.TagNumber(6)
  set configStrictRouteEnabled($core.bool v) {
    $_setBool(5, v);
  }

  @$pb.TagNumber(6)
  $core.bool hasConfigStrictRouteEnabled() => $_has(5);
  @$pb.TagNumber(6)
  void clearConfigStrictRouteEnabled() => $_clearField(6);

  @$pb.TagNumber(7)
  $core.bool get configRouteAutoDetectInterfaceEnabled => $_getBF(6);
  @$pb.TagNumber(7)
  set configRouteAutoDetectInterfaceEnabled($core.bool v) {
    $_setBool(6, v);
  }

  @$pb.TagNumber(7)
  $core.bool hasConfigRouteAutoDetectInterfaceEnabled() => $_has(6);
  @$pb.TagNumber(7)
  void clearConfigRouteAutoDetectInterfaceEnabled() => $_clearField(7);

  @$pb.TagNumber(8)
  $core.bool get dnsHijackEnabled => $_getBF(7);
  @$pb.TagNumber(8)
  set dnsHijackEnabled($core.bool v) {
    $_setBool(7, v);
  }

  @$pb.TagNumber(8)
  $core.bool hasDnsHijackEnabled() => $_has(7);
  @$pb.TagNumber(8)
  void clearDnsHijackEnabled() => $_clearField(8);

  @$pb.TagNumber(9)
  $core.String get tunStack => $_getSZ(8);
  @$pb.TagNumber(9)
  set tunStack($core.String v) {
    $_setString(8, v);
  }

  @$pb.TagNumber(9)
  $core.bool hasTunStack() => $_has(8);
  @$pb.TagNumber(9)
  void clearTunStack() => $_clearField(9);

  @$pb.TagNumber(10)
  $core.int get tunMtu => $_getIZ(9);
  @$pb.TagNumber(10)
  set tunMtu($core.int v) {
    $_setUnsignedInt32(9, v);
  }

  @$pb.TagNumber(10)
  $core.bool hasTunMtu() => $_has(9);
  @$pb.TagNumber(10)
  void clearTunMtu() => $_clearField(10);

  @$pb.TagNumber(11)
  $core.int get routeRuleCount => $_getIZ(10);
  @$pb.TagNumber(11)
  set routeRuleCount($core.int v) {
    $_setUnsignedInt32(10, v);
  }

  @$pb.TagNumber(11)
  $core.bool hasRouteRuleCount() => $_has(10);
  @$pb.TagNumber(11)
  void clearRouteRuleCount() => $_clearField(11);

  @$pb.TagNumber(12)
  $core.int get proxyCount => $_getIZ(11);
  @$pb.TagNumber(12)
  set proxyCount($core.int v) {
    $_setUnsignedInt32(11, v);
  }

  @$pb.TagNumber(12)
  $core.bool hasProxyCount() => $_has(11);
  @$pb.TagNumber(12)
  void clearProxyCount() => $_clearField(12);

  @$pb.TagNumber(13)
  $core.int get proxyGroupCount => $_getIZ(12);
  @$pb.TagNumber(13)
  set proxyGroupCount($core.int v) {
    $_setUnsignedInt32(12, v);
  }

  @$pb.TagNumber(13)
  $core.bool hasProxyGroupCount() => $_has(12);
  @$pb.TagNumber(13)
  void clearProxyGroupCount() => $_clearField(13);

  @$pb.TagNumber(14)
  $core.String get firstMatchRuleTarget => $_getSZ(13);
  @$pb.TagNumber(14)
  set firstMatchRuleTarget($core.String v) {
    $_setString(13, v);
  }

  @$pb.TagNumber(14)
  $core.bool hasFirstMatchRuleTarget() => $_has(13);
  @$pb.TagNumber(14)
  void clearFirstMatchRuleTarget() => $_clearField(14);
}

enum TunnelArtifactExecutionSummary_Engine { mihomo, notSet }

/// The oneof keeps future engine-specific execution evidence typed without
/// flattening incompatible routing models into generic fields.
class TunnelArtifactExecutionSummary extends $pb.GeneratedMessage {
  factory TunnelArtifactExecutionSummary({
    MihomoExecutionSummary? mihomo,
  }) {
    final $result = create();
    if (mihomo != null) {
      $result.mihomo = mihomo;
    }
    return $result;
  }
  TunnelArtifactExecutionSummary._() : super();
  factory TunnelArtifactExecutionSummary.fromBuffer($core.List<$core.int> i,
          [$pb.ExtensionRegistry r = $pb.ExtensionRegistry.EMPTY]) =>
      create()..mergeFromBuffer(i, r);
  factory TunnelArtifactExecutionSummary.fromJson($core.String i,
          [$pb.ExtensionRegistry r = $pb.ExtensionRegistry.EMPTY]) =>
      create()..mergeFromJson(i, r);

  static const $core.Map<$core.int, TunnelArtifactExecutionSummary_Engine>
      _TunnelArtifactExecutionSummary_EngineByTag = {
    1: TunnelArtifactExecutionSummary_Engine.mihomo,
    0: TunnelArtifactExecutionSummary_Engine.notSet
  };
  static final $pb.BuilderInfo _i = $pb.BuilderInfo(
      _omitMessageNames ? '' : 'TunnelArtifactExecutionSummary',
      package: const $pb.PackageName(_omitMessageNames ? '' : 'netpilot.v1'),
      createEmptyInstance: create)
    ..oo(0, [1])
    ..aOM<MihomoExecutionSummary>(1, _omitFieldNames ? '' : 'mihomo',
        subBuilder: MihomoExecutionSummary.create)
    ..hasRequiredFields = false;

  @$core.Deprecated('Using this can add significant overhead to your binary. '
      'Use [GeneratedMessageGenericExtensions.deepCopy] instead. '
      'Will be removed in next major version')
  TunnelArtifactExecutionSummary clone() =>
      TunnelArtifactExecutionSummary()..mergeFromMessage(this);
  @$core.Deprecated('Using this can add significant overhead to your binary. '
      'Use [GeneratedMessageGenericExtensions.rebuild] instead. '
      'Will be removed in next major version')
  TunnelArtifactExecutionSummary copyWith(
          void Function(TunnelArtifactExecutionSummary) updates) =>
      super.copyWith(
              (message) => updates(message as TunnelArtifactExecutionSummary))
          as TunnelArtifactExecutionSummary;

  $pb.BuilderInfo get info_ => _i;

  @$core.pragma('dart2js:noInline')
  static TunnelArtifactExecutionSummary create() =>
      TunnelArtifactExecutionSummary._();
  TunnelArtifactExecutionSummary createEmptyInstance() => create();
  static $pb.PbList<TunnelArtifactExecutionSummary> createRepeated() =>
      $pb.PbList<TunnelArtifactExecutionSummary>();
  @$core.pragma('dart2js:noInline')
  static TunnelArtifactExecutionSummary getDefault() => _defaultInstance ??=
      $pb.GeneratedMessage.$_defaultFor<TunnelArtifactExecutionSummary>(create);
  static TunnelArtifactExecutionSummary? _defaultInstance;

  TunnelArtifactExecutionSummary_Engine whichEngine() =>
      _TunnelArtifactExecutionSummary_EngineByTag[$_whichOneof(0)]!;
  void clearEngine() => $_clearField($_whichOneof(0));

  @$pb.TagNumber(1)
  MihomoExecutionSummary get mihomo => $_getN(0);
  @$pb.TagNumber(1)
  set mihomo(MihomoExecutionSummary v) {
    $_setField(1, v);
  }

  @$pb.TagNumber(1)
  $core.bool hasMihomo() => $_has(0);
  @$pb.TagNumber(1)
  void clearMihomo() => $_clearField(1);
  @$pb.TagNumber(1)
  MihomoExecutionSummary ensureMihomo() => $_ensure(0);
}

class TunnelArtifactClashAPI extends $pb.GeneratedMessage {
  factory TunnelArtifactClashAPI({
    $core.bool? enabled,
    $core.String? externalController,
    $core.String? secret,
  }) {
    final $result = create();
    if (enabled != null) {
      $result.enabled = enabled;
    }
    if (externalController != null) {
      $result.externalController = externalController;
    }
    if (secret != null) {
      $result.secret = secret;
    }
    return $result;
  }
  TunnelArtifactClashAPI._() : super();
  factory TunnelArtifactClashAPI.fromBuffer($core.List<$core.int> i,
          [$pb.ExtensionRegistry r = $pb.ExtensionRegistry.EMPTY]) =>
      create()..mergeFromBuffer(i, r);
  factory TunnelArtifactClashAPI.fromJson($core.String i,
          [$pb.ExtensionRegistry r = $pb.ExtensionRegistry.EMPTY]) =>
      create()..mergeFromJson(i, r);

  static final $pb.BuilderInfo _i = $pb.BuilderInfo(
      _omitMessageNames ? '' : 'TunnelArtifactClashAPI',
      package: const $pb.PackageName(_omitMessageNames ? '' : 'netpilot.v1'),
      createEmptyInstance: create)
    ..aOB(1, _omitFieldNames ? '' : 'enabled')
    ..aOS(2, _omitFieldNames ? '' : 'externalController')
    ..aOS(3, _omitFieldNames ? '' : 'secret')
    ..hasRequiredFields = false;

  @$core.Deprecated('Using this can add significant overhead to your binary. '
      'Use [GeneratedMessageGenericExtensions.deepCopy] instead. '
      'Will be removed in next major version')
  TunnelArtifactClashAPI clone() =>
      TunnelArtifactClashAPI()..mergeFromMessage(this);
  @$core.Deprecated('Using this can add significant overhead to your binary. '
      'Use [GeneratedMessageGenericExtensions.rebuild] instead. '
      'Will be removed in next major version')
  TunnelArtifactClashAPI copyWith(
          void Function(TunnelArtifactClashAPI) updates) =>
      super.copyWith((message) => updates(message as TunnelArtifactClashAPI))
          as TunnelArtifactClashAPI;

  $pb.BuilderInfo get info_ => _i;

  @$core.pragma('dart2js:noInline')
  static TunnelArtifactClashAPI create() => TunnelArtifactClashAPI._();
  TunnelArtifactClashAPI createEmptyInstance() => create();
  static $pb.PbList<TunnelArtifactClashAPI> createRepeated() =>
      $pb.PbList<TunnelArtifactClashAPI>();
  @$core.pragma('dart2js:noInline')
  static TunnelArtifactClashAPI getDefault() => _defaultInstance ??=
      $pb.GeneratedMessage.$_defaultFor<TunnelArtifactClashAPI>(create);
  static TunnelArtifactClashAPI? _defaultInstance;

  @$pb.TagNumber(1)
  $core.bool get enabled => $_getBF(0);
  @$pb.TagNumber(1)
  set enabled($core.bool v) {
    $_setBool(0, v);
  }

  @$pb.TagNumber(1)
  $core.bool hasEnabled() => $_has(0);
  @$pb.TagNumber(1)
  void clearEnabled() => $_clearField(1);

  @$pb.TagNumber(2)
  $core.String get externalController => $_getSZ(1);
  @$pb.TagNumber(2)
  set externalController($core.String v) {
    $_setString(1, v);
  }

  @$pb.TagNumber(2)
  $core.bool hasExternalController() => $_has(1);
  @$pb.TagNumber(2)
  void clearExternalController() => $_clearField(2);

  @$pb.TagNumber(3)
  $core.String get secret => $_getSZ(2);
  @$pb.TagNumber(3)
  set secret($core.String v) {
    $_setString(2, v);
  }

  @$pb.TagNumber(3)
  $core.bool hasSecret() => $_has(2);
  @$pb.TagNumber(3)
  void clearSecret() => $_clearField(3);
}

/// PrepareTunnelArtifact is a pure snapshot projection. It never records a
/// compile summary or normalizes live state. The returned source version is the
/// exact Core snapshot cloned before compilation.
class PrepareTunnelArtifactRequest extends $pb.GeneratedMessage {
  factory PrepareTunnelArtifactRequest({
    $core.String? profileId,
    $0.StateVersion? minimumStateVersion,
    TunnelArtifactTarget? target,
    $core.bool? smartRouting,
    TunnelArtifactClashAPI? clashApi,
    $0.TunnelArtifactHostExecutionCapability? hostExecutionCapability,
    $core.String? expectedPolicySha256,
  }) {
    final $result = create();
    if (profileId != null) {
      $result.profileId = profileId;
    }
    if (minimumStateVersion != null) {
      $result.minimumStateVersion = minimumStateVersion;
    }
    if (target != null) {
      $result.target = target;
    }
    if (smartRouting != null) {
      $result.smartRouting = smartRouting;
    }
    if (clashApi != null) {
      $result.clashApi = clashApi;
    }
    if (hostExecutionCapability != null) {
      $result.hostExecutionCapability = hostExecutionCapability;
    }
    if (expectedPolicySha256 != null) {
      $result.expectedPolicySha256 = expectedPolicySha256;
    }
    return $result;
  }
  PrepareTunnelArtifactRequest._() : super();
  factory PrepareTunnelArtifactRequest.fromBuffer($core.List<$core.int> i,
          [$pb.ExtensionRegistry r = $pb.ExtensionRegistry.EMPTY]) =>
      create()..mergeFromBuffer(i, r);
  factory PrepareTunnelArtifactRequest.fromJson($core.String i,
          [$pb.ExtensionRegistry r = $pb.ExtensionRegistry.EMPTY]) =>
      create()..mergeFromJson(i, r);

  static final $pb.BuilderInfo _i = $pb.BuilderInfo(
      _omitMessageNames ? '' : 'PrepareTunnelArtifactRequest',
      package: const $pb.PackageName(_omitMessageNames ? '' : 'netpilot.v1'),
      createEmptyInstance: create)
    ..aOS(1, _omitFieldNames ? '' : 'profileId')
    ..aOM<$0.StateVersion>(2, _omitFieldNames ? '' : 'minimumStateVersion',
        subBuilder: $0.StateVersion.create)
    ..e<TunnelArtifactTarget>(
        3, _omitFieldNames ? '' : 'target', $pb.PbFieldType.OE,
        defaultOrMaker: TunnelArtifactTarget.TUNNEL_ARTIFACT_TARGET_UNSPECIFIED,
        valueOf: TunnelArtifactTarget.valueOf,
        enumValues: TunnelArtifactTarget.values)
    ..aOB(4, _omitFieldNames ? '' : 'smartRouting')
    ..aOM<TunnelArtifactClashAPI>(5, _omitFieldNames ? '' : 'clashApi',
        subBuilder: TunnelArtifactClashAPI.create)
    ..aOM<$0.TunnelArtifactHostExecutionCapability>(
        6, _omitFieldNames ? '' : 'hostExecutionCapability',
        subBuilder: $0.TunnelArtifactHostExecutionCapability.create)
    ..aOS(7, _omitFieldNames ? '' : 'expectedPolicySha256')
    ..hasRequiredFields = false;

  @$core.Deprecated('Using this can add significant overhead to your binary. '
      'Use [GeneratedMessageGenericExtensions.deepCopy] instead. '
      'Will be removed in next major version')
  PrepareTunnelArtifactRequest clone() =>
      PrepareTunnelArtifactRequest()..mergeFromMessage(this);
  @$core.Deprecated('Using this can add significant overhead to your binary. '
      'Use [GeneratedMessageGenericExtensions.rebuild] instead. '
      'Will be removed in next major version')
  PrepareTunnelArtifactRequest copyWith(
          void Function(PrepareTunnelArtifactRequest) updates) =>
      super.copyWith(
              (message) => updates(message as PrepareTunnelArtifactRequest))
          as PrepareTunnelArtifactRequest;

  $pb.BuilderInfo get info_ => _i;

  @$core.pragma('dart2js:noInline')
  static PrepareTunnelArtifactRequest create() =>
      PrepareTunnelArtifactRequest._();
  PrepareTunnelArtifactRequest createEmptyInstance() => create();
  static $pb.PbList<PrepareTunnelArtifactRequest> createRepeated() =>
      $pb.PbList<PrepareTunnelArtifactRequest>();
  @$core.pragma('dart2js:noInline')
  static PrepareTunnelArtifactRequest getDefault() => _defaultInstance ??=
      $pb.GeneratedMessage.$_defaultFor<PrepareTunnelArtifactRequest>(create);
  static PrepareTunnelArtifactRequest? _defaultInstance;

  @$pb.TagNumber(1)
  $core.String get profileId => $_getSZ(0);
  @$pb.TagNumber(1)
  set profileId($core.String v) {
    $_setString(0, v);
  }

  @$pb.TagNumber(1)
  $core.bool hasProfileId() => $_has(0);
  @$pb.TagNumber(1)
  void clearProfileId() => $_clearField(1);

  @$pb.TagNumber(2)
  $0.StateVersion get minimumStateVersion => $_getN(1);
  @$pb.TagNumber(2)
  set minimumStateVersion($0.StateVersion v) {
    $_setField(2, v);
  }

  @$pb.TagNumber(2)
  $core.bool hasMinimumStateVersion() => $_has(1);
  @$pb.TagNumber(2)
  void clearMinimumStateVersion() => $_clearField(2);
  @$pb.TagNumber(2)
  $0.StateVersion ensureMinimumStateVersion() => $_ensure(1);

  @$pb.TagNumber(3)
  TunnelArtifactTarget get target => $_getN(2);
  @$pb.TagNumber(3)
  set target(TunnelArtifactTarget v) {
    $_setField(3, v);
  }

  @$pb.TagNumber(3)
  $core.bool hasTarget() => $_has(2);
  @$pb.TagNumber(3)
  void clearTarget() => $_clearField(3);

  @$pb.TagNumber(4)
  $core.bool get smartRouting => $_getBF(3);
  @$pb.TagNumber(4)
  set smartRouting($core.bool v) {
    $_setBool(3, v);
  }

  @$pb.TagNumber(4)
  $core.bool hasSmartRouting() => $_has(3);
  @$pb.TagNumber(4)
  void clearSmartRouting() => $_clearField(4);

  @$pb.TagNumber(5)
  TunnelArtifactClashAPI get clashApi => $_getN(4);
  @$pb.TagNumber(5)
  set clashApi(TunnelArtifactClashAPI v) {
    $_setField(5, v);
  }

  @$pb.TagNumber(5)
  $core.bool hasClashApi() => $_has(4);
  @$pb.TagNumber(5)
  void clearClashApi() => $_clearField(5);
  @$pb.TagNumber(5)
  TunnelArtifactClashAPI ensureClashApi() => $_ensure(4);

  /// Exact capability advertised by the platform Host. Missing or unspecified
  /// fields are invalid; Core never supplies platform defaults.
  @$pb.TagNumber(6)
  $0.TunnelArtifactHostExecutionCapability get hostExecutionCapability =>
      $_getN(5);
  @$pb.TagNumber(6)
  set hostExecutionCapability($0.TunnelArtifactHostExecutionCapability v) {
    $_setField(6, v);
  }

  @$pb.TagNumber(6)
  $core.bool hasHostExecutionCapability() => $_has(5);
  @$pb.TagNumber(6)
  void clearHostExecutionCapability() => $_clearField(6);
  @$pb.TagNumber(6)
  $0.TunnelArtifactHostExecutionCapability ensureHostExecutionCapability() =>
      $_ensure(5);

  @$pb.TagNumber(7)
  $core.String get expectedPolicySha256 => $_getSZ(6);
  @$pb.TagNumber(7)
  set expectedPolicySha256($core.String v) {
    $_setString(6, v);
  }

  @$pb.TagNumber(7)
  $core.bool hasExpectedPolicySha256() => $_has(6);
  @$pb.TagNumber(7)
  void clearExpectedPolicySha256() => $_clearField(7);
}

class PrepareTunnelArtifactResponse extends $pb.GeneratedMessage {
  factory PrepareTunnelArtifactResponse({
    $core.String? profileId,
    $0.StateVersion? sourceStateVersion,
    TunnelArtifactTarget? target,
    $core.String? configYaml,
    $core.String? configHash,
    $core.Iterable<$core.String>? warnings,
    $core.Iterable<CompiledRuntimeRule>? runtimeRulesApplied,
    $fixnum.Int64? validUntilUnixSeconds,
    $0.TunnelArtifactHostExecutionCapability? hostExecutionCapability,
    TunnelArtifactExecutionSummary? executionSummary,
    RoutingPolicyEvidence? routingPolicyEvidence,
  }) {
    final $result = create();
    if (profileId != null) {
      $result.profileId = profileId;
    }
    if (sourceStateVersion != null) {
      $result.sourceStateVersion = sourceStateVersion;
    }
    if (target != null) {
      $result.target = target;
    }
    if (configYaml != null) {
      $result.configYaml = configYaml;
    }
    if (configHash != null) {
      $result.configHash = configHash;
    }
    if (warnings != null) {
      $result.warnings.addAll(warnings);
    }
    if (runtimeRulesApplied != null) {
      $result.runtimeRulesApplied.addAll(runtimeRulesApplied);
    }
    if (validUntilUnixSeconds != null) {
      $result.validUntilUnixSeconds = validUntilUnixSeconds;
    }
    if (hostExecutionCapability != null) {
      $result.hostExecutionCapability = hostExecutionCapability;
    }
    if (executionSummary != null) {
      $result.executionSummary = executionSummary;
    }
    if (routingPolicyEvidence != null) {
      $result.routingPolicyEvidence = routingPolicyEvidence;
    }
    return $result;
  }
  PrepareTunnelArtifactResponse._() : super();
  factory PrepareTunnelArtifactResponse.fromBuffer($core.List<$core.int> i,
          [$pb.ExtensionRegistry r = $pb.ExtensionRegistry.EMPTY]) =>
      create()..mergeFromBuffer(i, r);
  factory PrepareTunnelArtifactResponse.fromJson($core.String i,
          [$pb.ExtensionRegistry r = $pb.ExtensionRegistry.EMPTY]) =>
      create()..mergeFromJson(i, r);

  static final $pb.BuilderInfo _i = $pb.BuilderInfo(
      _omitMessageNames ? '' : 'PrepareTunnelArtifactResponse',
      package: const $pb.PackageName(_omitMessageNames ? '' : 'netpilot.v1'),
      createEmptyInstance: create)
    ..aOS(1, _omitFieldNames ? '' : 'profileId')
    ..aOM<$0.StateVersion>(2, _omitFieldNames ? '' : 'sourceStateVersion',
        subBuilder: $0.StateVersion.create)
    ..e<TunnelArtifactTarget>(
        3, _omitFieldNames ? '' : 'target', $pb.PbFieldType.OE,
        defaultOrMaker: TunnelArtifactTarget.TUNNEL_ARTIFACT_TARGET_UNSPECIFIED,
        valueOf: TunnelArtifactTarget.valueOf,
        enumValues: TunnelArtifactTarget.values)
    ..aOS(4, _omitFieldNames ? '' : 'configYaml')
    ..aOS(5, _omitFieldNames ? '' : 'configHash')
    ..pPS(6, _omitFieldNames ? '' : 'warnings')
    ..pc<CompiledRuntimeRule>(
        7, _omitFieldNames ? '' : 'runtimeRulesApplied', $pb.PbFieldType.PM,
        subBuilder: CompiledRuntimeRule.create)
    ..aInt64(8, _omitFieldNames ? '' : 'validUntilUnixSeconds')
    ..aOM<$0.TunnelArtifactHostExecutionCapability>(
        9, _omitFieldNames ? '' : 'hostExecutionCapability',
        subBuilder: $0.TunnelArtifactHostExecutionCapability.create)
    ..aOM<TunnelArtifactExecutionSummary>(
        10, _omitFieldNames ? '' : 'executionSummary',
        subBuilder: TunnelArtifactExecutionSummary.create)
    ..aOM<RoutingPolicyEvidence>(
        11, _omitFieldNames ? '' : 'routingPolicyEvidence',
        subBuilder: RoutingPolicyEvidence.create)
    ..hasRequiredFields = false;

  @$core.Deprecated('Using this can add significant overhead to your binary. '
      'Use [GeneratedMessageGenericExtensions.deepCopy] instead. '
      'Will be removed in next major version')
  PrepareTunnelArtifactResponse clone() =>
      PrepareTunnelArtifactResponse()..mergeFromMessage(this);
  @$core.Deprecated('Using this can add significant overhead to your binary. '
      'Use [GeneratedMessageGenericExtensions.rebuild] instead. '
      'Will be removed in next major version')
  PrepareTunnelArtifactResponse copyWith(
          void Function(PrepareTunnelArtifactResponse) updates) =>
      super.copyWith(
              (message) => updates(message as PrepareTunnelArtifactResponse))
          as PrepareTunnelArtifactResponse;

  $pb.BuilderInfo get info_ => _i;

  @$core.pragma('dart2js:noInline')
  static PrepareTunnelArtifactResponse create() =>
      PrepareTunnelArtifactResponse._();
  PrepareTunnelArtifactResponse createEmptyInstance() => create();
  static $pb.PbList<PrepareTunnelArtifactResponse> createRepeated() =>
      $pb.PbList<PrepareTunnelArtifactResponse>();
  @$core.pragma('dart2js:noInline')
  static PrepareTunnelArtifactResponse getDefault() => _defaultInstance ??=
      $pb.GeneratedMessage.$_defaultFor<PrepareTunnelArtifactResponse>(create);
  static PrepareTunnelArtifactResponse? _defaultInstance;

  @$pb.TagNumber(1)
  $core.String get profileId => $_getSZ(0);
  @$pb.TagNumber(1)
  set profileId($core.String v) {
    $_setString(0, v);
  }

  @$pb.TagNumber(1)
  $core.bool hasProfileId() => $_has(0);
  @$pb.TagNumber(1)
  void clearProfileId() => $_clearField(1);

  @$pb.TagNumber(2)
  $0.StateVersion get sourceStateVersion => $_getN(1);
  @$pb.TagNumber(2)
  set sourceStateVersion($0.StateVersion v) {
    $_setField(2, v);
  }

  @$pb.TagNumber(2)
  $core.bool hasSourceStateVersion() => $_has(1);
  @$pb.TagNumber(2)
  void clearSourceStateVersion() => $_clearField(2);
  @$pb.TagNumber(2)
  $0.StateVersion ensureSourceStateVersion() => $_ensure(1);

  @$pb.TagNumber(3)
  TunnelArtifactTarget get target => $_getN(2);
  @$pb.TagNumber(3)
  set target(TunnelArtifactTarget v) {
    $_setField(3, v);
  }

  @$pb.TagNumber(3)
  $core.bool hasTarget() => $_has(2);
  @$pb.TagNumber(3)
  void clearTarget() => $_clearField(3);

  @$pb.TagNumber(4)
  $core.String get configYaml => $_getSZ(3);
  @$pb.TagNumber(4)
  set configYaml($core.String v) {
    $_setString(3, v);
  }

  @$pb.TagNumber(4)
  $core.bool hasConfigYaml() => $_has(3);
  @$pb.TagNumber(4)
  void clearConfigYaml() => $_clearField(4);

  @$pb.TagNumber(5)
  $core.String get configHash => $_getSZ(4);
  @$pb.TagNumber(5)
  set configHash($core.String v) {
    $_setString(4, v);
  }

  @$pb.TagNumber(5)
  $core.bool hasConfigHash() => $_has(4);
  @$pb.TagNumber(5)
  void clearConfigHash() => $_clearField(5);

  @$pb.TagNumber(6)
  $pb.PbList<$core.String> get warnings => $_getList(5);

  @$pb.TagNumber(7)
  $pb.PbList<CompiledRuntimeRule> get runtimeRulesApplied => $_getList(6);

  /// Earliest expiry of a decision-cache rule compiled into config_yaml.
  /// Zero means the artifact has no decision-cache TTL known to Core.
  @$pb.TagNumber(8)
  $fixnum.Int64 get validUntilUnixSeconds => $_getI64(7);
  @$pb.TagNumber(8)
  set validUntilUnixSeconds($fixnum.Int64 v) {
    $_setInt64(7, v);
  }

  @$pb.TagNumber(8)
  $core.bool hasValidUntilUnixSeconds() => $_has(7);
  @$pb.TagNumber(8)
  void clearValidUntilUnixSeconds() => $_clearField(8);

  /// Exact capability used to compile config_yaml. It must equal the request.
  @$pb.TagNumber(9)
  $0.TunnelArtifactHostExecutionCapability get hostExecutionCapability =>
      $_getN(8);
  @$pb.TagNumber(9)
  set hostExecutionCapability($0.TunnelArtifactHostExecutionCapability v) {
    $_setField(9, v);
  }

  @$pb.TagNumber(9)
  $core.bool hasHostExecutionCapability() => $_has(8);
  @$pb.TagNumber(9)
  void clearHostExecutionCapability() => $_clearField(9);
  @$pb.TagNumber(9)
  $0.TunnelArtifactHostExecutionCapability ensureHostExecutionCapability() =>
      $_ensure(8);

  /// Exact engine-specific execution projection from the same immutable
  /// structured artifact used to encode config_yaml.
  @$pb.TagNumber(10)
  TunnelArtifactExecutionSummary get executionSummary => $_getN(9);
  @$pb.TagNumber(10)
  set executionSummary(TunnelArtifactExecutionSummary v) {
    $_setField(10, v);
  }

  @$pb.TagNumber(10)
  $core.bool hasExecutionSummary() => $_has(9);
  @$pb.TagNumber(10)
  void clearExecutionSummary() => $_clearField(10);
  @$pb.TagNumber(10)
  TunnelArtifactExecutionSummary ensureExecutionSummary() => $_ensure(9);

  @$pb.TagNumber(11)
  RoutingPolicyEvidence get routingPolicyEvidence => $_getN(10);
  @$pb.TagNumber(11)
  set routingPolicyEvidence(RoutingPolicyEvidence v) {
    $_setField(11, v);
  }

  @$pb.TagNumber(11)
  $core.bool hasRoutingPolicyEvidence() => $_has(10);
  @$pb.TagNumber(11)
  void clearRoutingPolicyEvidence() => $_clearField(11);
  @$pb.TagNumber(11)
  RoutingPolicyEvidence ensureRoutingPolicyEvidence() => $_ensure(10);
}

/// PreviewProfileArtifact is a pure staged-draft projection. A new draft uses
/// the default runtime state for its parsed paths. A bound draft must provide
/// both base fields and inherits policy, overlays, and decision cache from the
/// exact base-profile snapshot fenced by expected_base_profile_content_sha256.
/// It never stores the draft, records compile metadata, emits telemetry, or
/// advances StateVersion.
class PreviewProfileArtifactRequest extends $pb.GeneratedMessage {
  factory PreviewProfileArtifactRequest({
    $core.String? sourceName,
    ProfileContentDescriptor? contentDescriptor,
    $core.String? baseProfileId,
    $core.String? expectedBaseProfileContentSha256,
    $0.StateVersion? minimumStateVersion,
    TunnelArtifactTarget? target,
    $core.bool? smartRouting,
    TunnelArtifactClashAPI? clashApi,
    $0.TunnelArtifactHostExecutionCapability? hostExecutionCapability,
    $core.String? expectedPolicySha256,
  }) {
    final $result = create();
    if (sourceName != null) {
      $result.sourceName = sourceName;
    }
    if (contentDescriptor != null) {
      $result.contentDescriptor = contentDescriptor;
    }
    if (baseProfileId != null) {
      $result.baseProfileId = baseProfileId;
    }
    if (expectedBaseProfileContentSha256 != null) {
      $result.expectedBaseProfileContentSha256 =
          expectedBaseProfileContentSha256;
    }
    if (minimumStateVersion != null) {
      $result.minimumStateVersion = minimumStateVersion;
    }
    if (target != null) {
      $result.target = target;
    }
    if (smartRouting != null) {
      $result.smartRouting = smartRouting;
    }
    if (clashApi != null) {
      $result.clashApi = clashApi;
    }
    if (hostExecutionCapability != null) {
      $result.hostExecutionCapability = hostExecutionCapability;
    }
    if (expectedPolicySha256 != null) {
      $result.expectedPolicySha256 = expectedPolicySha256;
    }
    return $result;
  }
  PreviewProfileArtifactRequest._() : super();
  factory PreviewProfileArtifactRequest.fromBuffer($core.List<$core.int> i,
          [$pb.ExtensionRegistry r = $pb.ExtensionRegistry.EMPTY]) =>
      create()..mergeFromBuffer(i, r);
  factory PreviewProfileArtifactRequest.fromJson($core.String i,
          [$pb.ExtensionRegistry r = $pb.ExtensionRegistry.EMPTY]) =>
      create()..mergeFromJson(i, r);

  static final $pb.BuilderInfo _i = $pb.BuilderInfo(
      _omitMessageNames ? '' : 'PreviewProfileArtifactRequest',
      package: const $pb.PackageName(_omitMessageNames ? '' : 'netpilot.v1'),
      createEmptyInstance: create)
    ..aOS(1, _omitFieldNames ? '' : 'sourceName')
    ..aOM<ProfileContentDescriptor>(
        2, _omitFieldNames ? '' : 'contentDescriptor',
        subBuilder: ProfileContentDescriptor.create)
    ..aOS(3, _omitFieldNames ? '' : 'baseProfileId')
    ..aOS(4, _omitFieldNames ? '' : 'expectedBaseProfileContentSha256')
    ..aOM<$0.StateVersion>(5, _omitFieldNames ? '' : 'minimumStateVersion',
        subBuilder: $0.StateVersion.create)
    ..e<TunnelArtifactTarget>(
        6, _omitFieldNames ? '' : 'target', $pb.PbFieldType.OE,
        defaultOrMaker: TunnelArtifactTarget.TUNNEL_ARTIFACT_TARGET_UNSPECIFIED,
        valueOf: TunnelArtifactTarget.valueOf,
        enumValues: TunnelArtifactTarget.values)
    ..aOB(7, _omitFieldNames ? '' : 'smartRouting')
    ..aOM<TunnelArtifactClashAPI>(8, _omitFieldNames ? '' : 'clashApi',
        subBuilder: TunnelArtifactClashAPI.create)
    ..aOM<$0.TunnelArtifactHostExecutionCapability>(
        9, _omitFieldNames ? '' : 'hostExecutionCapability',
        subBuilder: $0.TunnelArtifactHostExecutionCapability.create)
    ..aOS(10, _omitFieldNames ? '' : 'expectedPolicySha256')
    ..hasRequiredFields = false;

  @$core.Deprecated('Using this can add significant overhead to your binary. '
      'Use [GeneratedMessageGenericExtensions.deepCopy] instead. '
      'Will be removed in next major version')
  PreviewProfileArtifactRequest clone() =>
      PreviewProfileArtifactRequest()..mergeFromMessage(this);
  @$core.Deprecated('Using this can add significant overhead to your binary. '
      'Use [GeneratedMessageGenericExtensions.rebuild] instead. '
      'Will be removed in next major version')
  PreviewProfileArtifactRequest copyWith(
          void Function(PreviewProfileArtifactRequest) updates) =>
      super.copyWith(
              (message) => updates(message as PreviewProfileArtifactRequest))
          as PreviewProfileArtifactRequest;

  $pb.BuilderInfo get info_ => _i;

  @$core.pragma('dart2js:noInline')
  static PreviewProfileArtifactRequest create() =>
      PreviewProfileArtifactRequest._();
  PreviewProfileArtifactRequest createEmptyInstance() => create();
  static $pb.PbList<PreviewProfileArtifactRequest> createRepeated() =>
      $pb.PbList<PreviewProfileArtifactRequest>();
  @$core.pragma('dart2js:noInline')
  static PreviewProfileArtifactRequest getDefault() => _defaultInstance ??=
      $pb.GeneratedMessage.$_defaultFor<PreviewProfileArtifactRequest>(create);
  static PreviewProfileArtifactRequest? _defaultInstance;

  @$pb.TagNumber(1)
  $core.String get sourceName => $_getSZ(0);
  @$pb.TagNumber(1)
  set sourceName($core.String v) {
    $_setString(0, v);
  }

  @$pb.TagNumber(1)
  $core.bool hasSourceName() => $_has(0);
  @$pb.TagNumber(1)
  void clearSourceName() => $_clearField(1);

  @$pb.TagNumber(2)
  ProfileContentDescriptor get contentDescriptor => $_getN(1);
  @$pb.TagNumber(2)
  set contentDescriptor(ProfileContentDescriptor v) {
    $_setField(2, v);
  }

  @$pb.TagNumber(2)
  $core.bool hasContentDescriptor() => $_has(1);
  @$pb.TagNumber(2)
  void clearContentDescriptor() => $_clearField(2);
  @$pb.TagNumber(2)
  ProfileContentDescriptor ensureContentDescriptor() => $_ensure(1);

  @$pb.TagNumber(3)
  $core.String get baseProfileId => $_getSZ(2);
  @$pb.TagNumber(3)
  set baseProfileId($core.String v) {
    $_setString(2, v);
  }

  @$pb.TagNumber(3)
  $core.bool hasBaseProfileId() => $_has(2);
  @$pb.TagNumber(3)
  void clearBaseProfileId() => $_clearField(3);

  @$pb.TagNumber(4)
  $core.String get expectedBaseProfileContentSha256 => $_getSZ(3);
  @$pb.TagNumber(4)
  set expectedBaseProfileContentSha256($core.String v) {
    $_setString(3, v);
  }

  @$pb.TagNumber(4)
  $core.bool hasExpectedBaseProfileContentSha256() => $_has(3);
  @$pb.TagNumber(4)
  void clearExpectedBaseProfileContentSha256() => $_clearField(4);

  @$pb.TagNumber(5)
  $0.StateVersion get minimumStateVersion => $_getN(4);
  @$pb.TagNumber(5)
  set minimumStateVersion($0.StateVersion v) {
    $_setField(5, v);
  }

  @$pb.TagNumber(5)
  $core.bool hasMinimumStateVersion() => $_has(4);
  @$pb.TagNumber(5)
  void clearMinimumStateVersion() => $_clearField(5);
  @$pb.TagNumber(5)
  $0.StateVersion ensureMinimumStateVersion() => $_ensure(4);

  @$pb.TagNumber(6)
  TunnelArtifactTarget get target => $_getN(5);
  @$pb.TagNumber(6)
  set target(TunnelArtifactTarget v) {
    $_setField(6, v);
  }

  @$pb.TagNumber(6)
  $core.bool hasTarget() => $_has(5);
  @$pb.TagNumber(6)
  void clearTarget() => $_clearField(6);

  /// Presence is required so preview bytes never depend on an implicit Core
  /// default. Both explicit true and explicit false are valid.
  @$pb.TagNumber(7)
  $core.bool get smartRouting => $_getBF(6);
  @$pb.TagNumber(7)
  set smartRouting($core.bool v) {
    $_setBool(6, v);
  }

  @$pb.TagNumber(7)
  $core.bool hasSmartRouting() => $_has(6);
  @$pb.TagNumber(7)
  void clearSmartRouting() => $_clearField(7);

  @$pb.TagNumber(8)
  TunnelArtifactClashAPI get clashApi => $_getN(7);
  @$pb.TagNumber(8)
  set clashApi(TunnelArtifactClashAPI v) {
    $_setField(8, v);
  }

  @$pb.TagNumber(8)
  $core.bool hasClashApi() => $_has(7);
  @$pb.TagNumber(8)
  void clearClashApi() => $_clearField(8);
  @$pb.TagNumber(8)
  TunnelArtifactClashAPI ensureClashApi() => $_ensure(7);

  /// Exact capability advertised by the platform Host. Missing or unspecified
  /// fields are invalid; Core never supplies platform defaults.
  @$pb.TagNumber(9)
  $0.TunnelArtifactHostExecutionCapability get hostExecutionCapability =>
      $_getN(8);
  @$pb.TagNumber(9)
  set hostExecutionCapability($0.TunnelArtifactHostExecutionCapability v) {
    $_setField(9, v);
  }

  @$pb.TagNumber(9)
  $core.bool hasHostExecutionCapability() => $_has(8);
  @$pb.TagNumber(9)
  void clearHostExecutionCapability() => $_clearField(9);
  @$pb.TagNumber(9)
  $0.TunnelArtifactHostExecutionCapability ensureHostExecutionCapability() =>
      $_ensure(8);

  @$pb.TagNumber(10)
  $core.String get expectedPolicySha256 => $_getSZ(9);
  @$pb.TagNumber(10)
  set expectedPolicySha256($core.String v) {
    $_setString(9, v);
  }

  @$pb.TagNumber(10)
  $core.bool hasExpectedPolicySha256() => $_has(9);
  @$pb.TagNumber(10)
  void clearExpectedPolicySha256() => $_clearField(10);
}

class PreviewProfileArtifactResponse extends $pb.GeneratedMessage {
  factory PreviewProfileArtifactResponse({
    ProfileContentDescriptor? contentDescriptor,
    $core.String? baseProfileId,
    $0.StateVersion? sourceStateVersion,
    TunnelArtifactTarget? target,
    $core.String? configYaml,
    $core.String? configHash,
    $core.Iterable<$core.String>? warnings,
    $core.Iterable<CompiledRuntimeRule>? runtimeRulesApplied,
    $fixnum.Int64? validUntilUnixSeconds,
    $0.TunnelArtifactHostExecutionCapability? hostExecutionCapability,
    TunnelArtifactExecutionSummary? executionSummary,
    RoutingPolicyEvidence? routingPolicyEvidence,
    RoutingPolicyImpact? routingPolicyImpact,
  }) {
    final $result = create();
    if (contentDescriptor != null) {
      $result.contentDescriptor = contentDescriptor;
    }
    if (baseProfileId != null) {
      $result.baseProfileId = baseProfileId;
    }
    if (sourceStateVersion != null) {
      $result.sourceStateVersion = sourceStateVersion;
    }
    if (target != null) {
      $result.target = target;
    }
    if (configYaml != null) {
      $result.configYaml = configYaml;
    }
    if (configHash != null) {
      $result.configHash = configHash;
    }
    if (warnings != null) {
      $result.warnings.addAll(warnings);
    }
    if (runtimeRulesApplied != null) {
      $result.runtimeRulesApplied.addAll(runtimeRulesApplied);
    }
    if (validUntilUnixSeconds != null) {
      $result.validUntilUnixSeconds = validUntilUnixSeconds;
    }
    if (hostExecutionCapability != null) {
      $result.hostExecutionCapability = hostExecutionCapability;
    }
    if (executionSummary != null) {
      $result.executionSummary = executionSummary;
    }
    if (routingPolicyEvidence != null) {
      $result.routingPolicyEvidence = routingPolicyEvidence;
    }
    if (routingPolicyImpact != null) {
      $result.routingPolicyImpact = routingPolicyImpact;
    }
    return $result;
  }
  PreviewProfileArtifactResponse._() : super();
  factory PreviewProfileArtifactResponse.fromBuffer($core.List<$core.int> i,
          [$pb.ExtensionRegistry r = $pb.ExtensionRegistry.EMPTY]) =>
      create()..mergeFromBuffer(i, r);
  factory PreviewProfileArtifactResponse.fromJson($core.String i,
          [$pb.ExtensionRegistry r = $pb.ExtensionRegistry.EMPTY]) =>
      create()..mergeFromJson(i, r);

  static final $pb.BuilderInfo _i = $pb.BuilderInfo(
      _omitMessageNames ? '' : 'PreviewProfileArtifactResponse',
      package: const $pb.PackageName(_omitMessageNames ? '' : 'netpilot.v1'),
      createEmptyInstance: create)
    ..aOM<ProfileContentDescriptor>(
        1, _omitFieldNames ? '' : 'contentDescriptor',
        subBuilder: ProfileContentDescriptor.create)
    ..aOS(2, _omitFieldNames ? '' : 'baseProfileId')
    ..aOM<$0.StateVersion>(3, _omitFieldNames ? '' : 'sourceStateVersion',
        subBuilder: $0.StateVersion.create)
    ..e<TunnelArtifactTarget>(
        4, _omitFieldNames ? '' : 'target', $pb.PbFieldType.OE,
        defaultOrMaker: TunnelArtifactTarget.TUNNEL_ARTIFACT_TARGET_UNSPECIFIED,
        valueOf: TunnelArtifactTarget.valueOf,
        enumValues: TunnelArtifactTarget.values)
    ..aOS(5, _omitFieldNames ? '' : 'configYaml')
    ..aOS(6, _omitFieldNames ? '' : 'configHash')
    ..pPS(7, _omitFieldNames ? '' : 'warnings')
    ..pc<CompiledRuntimeRule>(
        8, _omitFieldNames ? '' : 'runtimeRulesApplied', $pb.PbFieldType.PM,
        subBuilder: CompiledRuntimeRule.create)
    ..aInt64(9, _omitFieldNames ? '' : 'validUntilUnixSeconds')
    ..aOM<$0.TunnelArtifactHostExecutionCapability>(
        10, _omitFieldNames ? '' : 'hostExecutionCapability',
        subBuilder: $0.TunnelArtifactHostExecutionCapability.create)
    ..aOM<TunnelArtifactExecutionSummary>(
        11, _omitFieldNames ? '' : 'executionSummary',
        subBuilder: TunnelArtifactExecutionSummary.create)
    ..aOM<RoutingPolicyEvidence>(
        12, _omitFieldNames ? '' : 'routingPolicyEvidence',
        subBuilder: RoutingPolicyEvidence.create)
    ..aOM<RoutingPolicyImpact>(13, _omitFieldNames ? '' : 'routingPolicyImpact',
        subBuilder: RoutingPolicyImpact.create)
    ..hasRequiredFields = false;

  @$core.Deprecated('Using this can add significant overhead to your binary. '
      'Use [GeneratedMessageGenericExtensions.deepCopy] instead. '
      'Will be removed in next major version')
  PreviewProfileArtifactResponse clone() =>
      PreviewProfileArtifactResponse()..mergeFromMessage(this);
  @$core.Deprecated('Using this can add significant overhead to your binary. '
      'Use [GeneratedMessageGenericExtensions.rebuild] instead. '
      'Will be removed in next major version')
  PreviewProfileArtifactResponse copyWith(
          void Function(PreviewProfileArtifactResponse) updates) =>
      super.copyWith(
              (message) => updates(message as PreviewProfileArtifactResponse))
          as PreviewProfileArtifactResponse;

  $pb.BuilderInfo get info_ => _i;

  @$core.pragma('dart2js:noInline')
  static PreviewProfileArtifactResponse create() =>
      PreviewProfileArtifactResponse._();
  PreviewProfileArtifactResponse createEmptyInstance() => create();
  static $pb.PbList<PreviewProfileArtifactResponse> createRepeated() =>
      $pb.PbList<PreviewProfileArtifactResponse>();
  @$core.pragma('dart2js:noInline')
  static PreviewProfileArtifactResponse getDefault() => _defaultInstance ??=
      $pb.GeneratedMessage.$_defaultFor<PreviewProfileArtifactResponse>(create);
  static PreviewProfileArtifactResponse? _defaultInstance;

  @$pb.TagNumber(1)
  ProfileContentDescriptor get contentDescriptor => $_getN(0);
  @$pb.TagNumber(1)
  set contentDescriptor(ProfileContentDescriptor v) {
    $_setField(1, v);
  }

  @$pb.TagNumber(1)
  $core.bool hasContentDescriptor() => $_has(0);
  @$pb.TagNumber(1)
  void clearContentDescriptor() => $_clearField(1);
  @$pb.TagNumber(1)
  ProfileContentDescriptor ensureContentDescriptor() => $_ensure(0);

  @$pb.TagNumber(2)
  $core.String get baseProfileId => $_getSZ(1);
  @$pb.TagNumber(2)
  set baseProfileId($core.String v) {
    $_setString(1, v);
  }

  @$pb.TagNumber(2)
  $core.bool hasBaseProfileId() => $_has(1);
  @$pb.TagNumber(2)
  void clearBaseProfileId() => $_clearField(2);

  @$pb.TagNumber(3)
  $0.StateVersion get sourceStateVersion => $_getN(2);
  @$pb.TagNumber(3)
  set sourceStateVersion($0.StateVersion v) {
    $_setField(3, v);
  }

  @$pb.TagNumber(3)
  $core.bool hasSourceStateVersion() => $_has(2);
  @$pb.TagNumber(3)
  void clearSourceStateVersion() => $_clearField(3);
  @$pb.TagNumber(3)
  $0.StateVersion ensureSourceStateVersion() => $_ensure(2);

  @$pb.TagNumber(4)
  TunnelArtifactTarget get target => $_getN(3);
  @$pb.TagNumber(4)
  set target(TunnelArtifactTarget v) {
    $_setField(4, v);
  }

  @$pb.TagNumber(4)
  $core.bool hasTarget() => $_has(3);
  @$pb.TagNumber(4)
  void clearTarget() => $_clearField(4);

  @$pb.TagNumber(5)
  $core.String get configYaml => $_getSZ(4);
  @$pb.TagNumber(5)
  set configYaml($core.String v) {
    $_setString(4, v);
  }

  @$pb.TagNumber(5)
  $core.bool hasConfigYaml() => $_has(4);
  @$pb.TagNumber(5)
  void clearConfigYaml() => $_clearField(5);

  @$pb.TagNumber(6)
  $core.String get configHash => $_getSZ(5);
  @$pb.TagNumber(6)
  set configHash($core.String v) {
    $_setString(5, v);
  }

  @$pb.TagNumber(6)
  $core.bool hasConfigHash() => $_has(5);
  @$pb.TagNumber(6)
  void clearConfigHash() => $_clearField(6);

  @$pb.TagNumber(7)
  $pb.PbList<$core.String> get warnings => $_getList(6);

  @$pb.TagNumber(8)
  $pb.PbList<CompiledRuntimeRule> get runtimeRulesApplied => $_getList(7);

  /// Earliest expiry of an inherited decision-cache rule compiled into
  /// config_yaml. Zero means no inherited cache rule has a known deadline.
  @$pb.TagNumber(9)
  $fixnum.Int64 get validUntilUnixSeconds => $_getI64(8);
  @$pb.TagNumber(9)
  set validUntilUnixSeconds($fixnum.Int64 v) {
    $_setInt64(8, v);
  }

  @$pb.TagNumber(9)
  $core.bool hasValidUntilUnixSeconds() => $_has(8);
  @$pb.TagNumber(9)
  void clearValidUntilUnixSeconds() => $_clearField(9);

  /// Exact capability used to compile config_yaml. It must equal the request.
  @$pb.TagNumber(10)
  $0.TunnelArtifactHostExecutionCapability get hostExecutionCapability =>
      $_getN(9);
  @$pb.TagNumber(10)
  set hostExecutionCapability($0.TunnelArtifactHostExecutionCapability v) {
    $_setField(10, v);
  }

  @$pb.TagNumber(10)
  $core.bool hasHostExecutionCapability() => $_has(9);
  @$pb.TagNumber(10)
  void clearHostExecutionCapability() => $_clearField(10);
  @$pb.TagNumber(10)
  $0.TunnelArtifactHostExecutionCapability ensureHostExecutionCapability() =>
      $_ensure(9);

  @$pb.TagNumber(11)
  TunnelArtifactExecutionSummary get executionSummary => $_getN(10);
  @$pb.TagNumber(11)
  set executionSummary(TunnelArtifactExecutionSummary v) {
    $_setField(11, v);
  }

  @$pb.TagNumber(11)
  $core.bool hasExecutionSummary() => $_has(10);
  @$pb.TagNumber(11)
  void clearExecutionSummary() => $_clearField(11);
  @$pb.TagNumber(11)
  TunnelArtifactExecutionSummary ensureExecutionSummary() => $_ensure(10);

  @$pb.TagNumber(12)
  RoutingPolicyEvidence get routingPolicyEvidence => $_getN(11);
  @$pb.TagNumber(12)
  set routingPolicyEvidence(RoutingPolicyEvidence v) {
    $_setField(12, v);
  }

  @$pb.TagNumber(12)
  $core.bool hasRoutingPolicyEvidence() => $_has(11);
  @$pb.TagNumber(12)
  void clearRoutingPolicyEvidence() => $_clearField(12);
  @$pb.TagNumber(12)
  RoutingPolicyEvidence ensureRoutingPolicyEvidence() => $_ensure(11);

  @$pb.TagNumber(13)
  RoutingPolicyImpact get routingPolicyImpact => $_getN(12);
  @$pb.TagNumber(13)
  set routingPolicyImpact(RoutingPolicyImpact v) {
    $_setField(13, v);
  }

  @$pb.TagNumber(13)
  $core.bool hasRoutingPolicyImpact() => $_has(12);
  @$pb.TagNumber(13)
  void clearRoutingPolicyImpact() => $_clearField(13);
  @$pb.TagNumber(13)
  RoutingPolicyImpact ensureRoutingPolicyImpact() => $_ensure(12);
}

/// Compile metadata projected from the same immutable profile/runtime snapshot
/// as PrepareTunnelArtifactResponse. It is evidence only and never a mutation.
class CompiledRuntimeRule extends $pb.GeneratedMessage {
  factory CompiledRuntimeRule({
    $core.String? source,
    $core.String? sourceId,
    $core.String? matchKind,
    $core.String? matchValue,
    PathRef? path,
    $core.String? reason,
  }) {
    final $result = create();
    if (source != null) {
      $result.source = source;
    }
    if (sourceId != null) {
      $result.sourceId = sourceId;
    }
    if (matchKind != null) {
      $result.matchKind = matchKind;
    }
    if (matchValue != null) {
      $result.matchValue = matchValue;
    }
    if (path != null) {
      $result.path = path;
    }
    if (reason != null) {
      $result.reason = reason;
    }
    return $result;
  }
  CompiledRuntimeRule._() : super();
  factory CompiledRuntimeRule.fromBuffer($core.List<$core.int> i,
          [$pb.ExtensionRegistry r = $pb.ExtensionRegistry.EMPTY]) =>
      create()..mergeFromBuffer(i, r);
  factory CompiledRuntimeRule.fromJson($core.String i,
          [$pb.ExtensionRegistry r = $pb.ExtensionRegistry.EMPTY]) =>
      create()..mergeFromJson(i, r);

  static final $pb.BuilderInfo _i = $pb.BuilderInfo(
      _omitMessageNames ? '' : 'CompiledRuntimeRule',
      package: const $pb.PackageName(_omitMessageNames ? '' : 'netpilot.v1'),
      createEmptyInstance: create)
    ..aOS(1, _omitFieldNames ? '' : 'source')
    ..aOS(2, _omitFieldNames ? '' : 'sourceId')
    ..aOS(3, _omitFieldNames ? '' : 'matchKind')
    ..aOS(4, _omitFieldNames ? '' : 'matchValue')
    ..aOM<PathRef>(5, _omitFieldNames ? '' : 'path', subBuilder: PathRef.create)
    ..aOS(6, _omitFieldNames ? '' : 'reason')
    ..hasRequiredFields = false;

  @$core.Deprecated('Using this can add significant overhead to your binary. '
      'Use [GeneratedMessageGenericExtensions.deepCopy] instead. '
      'Will be removed in next major version')
  CompiledRuntimeRule clone() => CompiledRuntimeRule()..mergeFromMessage(this);
  @$core.Deprecated('Using this can add significant overhead to your binary. '
      'Use [GeneratedMessageGenericExtensions.rebuild] instead. '
      'Will be removed in next major version')
  CompiledRuntimeRule copyWith(void Function(CompiledRuntimeRule) updates) =>
      super.copyWith((message) => updates(message as CompiledRuntimeRule))
          as CompiledRuntimeRule;

  $pb.BuilderInfo get info_ => _i;

  @$core.pragma('dart2js:noInline')
  static CompiledRuntimeRule create() => CompiledRuntimeRule._();
  CompiledRuntimeRule createEmptyInstance() => create();
  static $pb.PbList<CompiledRuntimeRule> createRepeated() =>
      $pb.PbList<CompiledRuntimeRule>();
  @$core.pragma('dart2js:noInline')
  static CompiledRuntimeRule getDefault() => _defaultInstance ??=
      $pb.GeneratedMessage.$_defaultFor<CompiledRuntimeRule>(create);
  static CompiledRuntimeRule? _defaultInstance;

  @$pb.TagNumber(1)
  $core.String get source => $_getSZ(0);
  @$pb.TagNumber(1)
  set source($core.String v) {
    $_setString(0, v);
  }

  @$pb.TagNumber(1)
  $core.bool hasSource() => $_has(0);
  @$pb.TagNumber(1)
  void clearSource() => $_clearField(1);

  @$pb.TagNumber(2)
  $core.String get sourceId => $_getSZ(1);
  @$pb.TagNumber(2)
  set sourceId($core.String v) {
    $_setString(1, v);
  }

  @$pb.TagNumber(2)
  $core.bool hasSourceId() => $_has(1);
  @$pb.TagNumber(2)
  void clearSourceId() => $_clearField(2);

  @$pb.TagNumber(3)
  $core.String get matchKind => $_getSZ(2);
  @$pb.TagNumber(3)
  set matchKind($core.String v) {
    $_setString(2, v);
  }

  @$pb.TagNumber(3)
  $core.bool hasMatchKind() => $_has(2);
  @$pb.TagNumber(3)
  void clearMatchKind() => $_clearField(3);

  @$pb.TagNumber(4)
  $core.String get matchValue => $_getSZ(3);
  @$pb.TagNumber(4)
  set matchValue($core.String v) {
    $_setString(3, v);
  }

  @$pb.TagNumber(4)
  $core.bool hasMatchValue() => $_has(3);
  @$pb.TagNumber(4)
  void clearMatchValue() => $_clearField(4);

  @$pb.TagNumber(5)
  PathRef get path => $_getN(4);
  @$pb.TagNumber(5)
  set path(PathRef v) {
    $_setField(5, v);
  }

  @$pb.TagNumber(5)
  $core.bool hasPath() => $_has(4);
  @$pb.TagNumber(5)
  void clearPath() => $_clearField(5);
  @$pb.TagNumber(5)
  PathRef ensurePath() => $_ensure(4);

  @$pb.TagNumber(6)
  $core.String get reason => $_getSZ(5);
  @$pb.TagNumber(6)
  set reason($core.String v) {
    $_setString(5, v);
  }

  @$pb.TagNumber(6)
  $core.bool hasReason() => $_has(5);
  @$pb.TagNumber(6)
  void clearReason() => $_clearField(6);
}

/// RuntimePolicyCommand is the caller-owned policy state. Server-owned profile
/// identity and timestamps are intentionally carried outside this message.
class RuntimePolicyCommand extends $pb.GeneratedMessage {
  factory RuntimePolicyCommand({
    $core.bool? enabled,
    $core.Iterable<PathRef>? candidatePaths,
    RuntimeStrategy? strategy,
    RuntimeLogLevel? logLevel,
    $fixnum.Int64? cacheTtlSeconds,
    $core.int? suspectThreshold,
    $core.int? probeTimeoutMs,
    $core.String? probeExpected,
    $fixnum.Int64? bandwidthBytes,
  }) {
    final $result = create();
    if (enabled != null) {
      $result.enabled = enabled;
    }
    if (candidatePaths != null) {
      $result.candidatePaths.addAll(candidatePaths);
    }
    if (strategy != null) {
      $result.strategy = strategy;
    }
    if (logLevel != null) {
      $result.logLevel = logLevel;
    }
    if (cacheTtlSeconds != null) {
      $result.cacheTtlSeconds = cacheTtlSeconds;
    }
    if (suspectThreshold != null) {
      $result.suspectThreshold = suspectThreshold;
    }
    if (probeTimeoutMs != null) {
      $result.probeTimeoutMs = probeTimeoutMs;
    }
    if (probeExpected != null) {
      $result.probeExpected = probeExpected;
    }
    if (bandwidthBytes != null) {
      $result.bandwidthBytes = bandwidthBytes;
    }
    return $result;
  }
  RuntimePolicyCommand._() : super();
  factory RuntimePolicyCommand.fromBuffer($core.List<$core.int> i,
          [$pb.ExtensionRegistry r = $pb.ExtensionRegistry.EMPTY]) =>
      create()..mergeFromBuffer(i, r);
  factory RuntimePolicyCommand.fromJson($core.String i,
          [$pb.ExtensionRegistry r = $pb.ExtensionRegistry.EMPTY]) =>
      create()..mergeFromJson(i, r);

  static final $pb.BuilderInfo _i = $pb.BuilderInfo(
      _omitMessageNames ? '' : 'RuntimePolicyCommand',
      package: const $pb.PackageName(_omitMessageNames ? '' : 'netpilot.v1'),
      createEmptyInstance: create)
    ..aOB(1, _omitFieldNames ? '' : 'enabled')
    ..pc<PathRef>(
        2, _omitFieldNames ? '' : 'candidatePaths', $pb.PbFieldType.PM,
        subBuilder: PathRef.create)
    ..e<RuntimeStrategy>(
        3, _omitFieldNames ? '' : 'strategy', $pb.PbFieldType.OE,
        defaultOrMaker: RuntimeStrategy.RUNTIME_STRATEGY_UNSPECIFIED,
        valueOf: RuntimeStrategy.valueOf,
        enumValues: RuntimeStrategy.values)
    ..e<RuntimeLogLevel>(
        4, _omitFieldNames ? '' : 'logLevel', $pb.PbFieldType.OE,
        defaultOrMaker: RuntimeLogLevel.RUNTIME_LOG_LEVEL_UNSPECIFIED,
        valueOf: RuntimeLogLevel.valueOf,
        enumValues: RuntimeLogLevel.values)
    ..a<$fixnum.Int64>(
        5, _omitFieldNames ? '' : 'cacheTtlSeconds', $pb.PbFieldType.OU6,
        defaultOrMaker: $fixnum.Int64.ZERO)
    ..a<$core.int>(
        6, _omitFieldNames ? '' : 'suspectThreshold', $pb.PbFieldType.OU3)
    ..a<$core.int>(
        7, _omitFieldNames ? '' : 'probeTimeoutMs', $pb.PbFieldType.OU3)
    ..aOS(8, _omitFieldNames ? '' : 'probeExpected')
    ..a<$fixnum.Int64>(
        9, _omitFieldNames ? '' : 'bandwidthBytes', $pb.PbFieldType.OU6,
        defaultOrMaker: $fixnum.Int64.ZERO)
    ..hasRequiredFields = false;

  @$core.Deprecated('Using this can add significant overhead to your binary. '
      'Use [GeneratedMessageGenericExtensions.deepCopy] instead. '
      'Will be removed in next major version')
  RuntimePolicyCommand clone() =>
      RuntimePolicyCommand()..mergeFromMessage(this);
  @$core.Deprecated('Using this can add significant overhead to your binary. '
      'Use [GeneratedMessageGenericExtensions.rebuild] instead. '
      'Will be removed in next major version')
  RuntimePolicyCommand copyWith(void Function(RuntimePolicyCommand) updates) =>
      super.copyWith((message) => updates(message as RuntimePolicyCommand))
          as RuntimePolicyCommand;

  $pb.BuilderInfo get info_ => _i;

  @$core.pragma('dart2js:noInline')
  static RuntimePolicyCommand create() => RuntimePolicyCommand._();
  RuntimePolicyCommand createEmptyInstance() => create();
  static $pb.PbList<RuntimePolicyCommand> createRepeated() =>
      $pb.PbList<RuntimePolicyCommand>();
  @$core.pragma('dart2js:noInline')
  static RuntimePolicyCommand getDefault() => _defaultInstance ??=
      $pb.GeneratedMessage.$_defaultFor<RuntimePolicyCommand>(create);
  static RuntimePolicyCommand? _defaultInstance;

  @$pb.TagNumber(1)
  $core.bool get enabled => $_getBF(0);
  @$pb.TagNumber(1)
  set enabled($core.bool v) {
    $_setBool(0, v);
  }

  @$pb.TagNumber(1)
  $core.bool hasEnabled() => $_has(0);
  @$pb.TagNumber(1)
  void clearEnabled() => $_clearField(1);

  @$pb.TagNumber(2)
  $pb.PbList<PathRef> get candidatePaths => $_getList(1);

  @$pb.TagNumber(3)
  RuntimeStrategy get strategy => $_getN(2);
  @$pb.TagNumber(3)
  set strategy(RuntimeStrategy v) {
    $_setField(3, v);
  }

  @$pb.TagNumber(3)
  $core.bool hasStrategy() => $_has(2);
  @$pb.TagNumber(3)
  void clearStrategy() => $_clearField(3);

  @$pb.TagNumber(4)
  RuntimeLogLevel get logLevel => $_getN(3);
  @$pb.TagNumber(4)
  set logLevel(RuntimeLogLevel v) {
    $_setField(4, v);
  }

  @$pb.TagNumber(4)
  $core.bool hasLogLevel() => $_has(3);
  @$pb.TagNumber(4)
  void clearLogLevel() => $_clearField(4);

  @$pb.TagNumber(5)
  $fixnum.Int64 get cacheTtlSeconds => $_getI64(4);
  @$pb.TagNumber(5)
  set cacheTtlSeconds($fixnum.Int64 v) {
    $_setInt64(4, v);
  }

  @$pb.TagNumber(5)
  $core.bool hasCacheTtlSeconds() => $_has(4);
  @$pb.TagNumber(5)
  void clearCacheTtlSeconds() => $_clearField(5);

  @$pb.TagNumber(6)
  $core.int get suspectThreshold => $_getIZ(5);
  @$pb.TagNumber(6)
  set suspectThreshold($core.int v) {
    $_setUnsignedInt32(5, v);
  }

  @$pb.TagNumber(6)
  $core.bool hasSuspectThreshold() => $_has(5);
  @$pb.TagNumber(6)
  void clearSuspectThreshold() => $_clearField(6);

  @$pb.TagNumber(7)
  $core.int get probeTimeoutMs => $_getIZ(6);
  @$pb.TagNumber(7)
  set probeTimeoutMs($core.int v) {
    $_setUnsignedInt32(6, v);
  }

  @$pb.TagNumber(7)
  $core.bool hasProbeTimeoutMs() => $_has(6);
  @$pb.TagNumber(7)
  void clearProbeTimeoutMs() => $_clearField(7);

  @$pb.TagNumber(8)
  $core.String get probeExpected => $_getSZ(7);
  @$pb.TagNumber(8)
  set probeExpected($core.String v) {
    $_setString(7, v);
  }

  @$pb.TagNumber(8)
  $core.bool hasProbeExpected() => $_has(7);
  @$pb.TagNumber(8)
  void clearProbeExpected() => $_clearField(8);

  @$pb.TagNumber(9)
  $fixnum.Int64 get bandwidthBytes => $_getI64(8);
  @$pb.TagNumber(9)
  set bandwidthBytes($fixnum.Int64 v) {
    $_setInt64(8, v);
  }

  @$pb.TagNumber(9)
  $core.bool hasBandwidthBytes() => $_has(8);
  @$pb.TagNumber(9)
  void clearBandwidthBytes() => $_clearField(9);
}

class SelectBuiltInPolicyCommand extends $pb.GeneratedMessage {
  factory SelectBuiltInPolicyCommand({
    BuiltInPolicyRef? ref,
    PathRef? selectedProxyPath,
    $core.String? expectedProfileContentSha256,
    $core.String? expectedCurrentPolicySha256,
  }) {
    final $result = create();
    if (ref != null) {
      $result.ref = ref;
    }
    if (selectedProxyPath != null) {
      $result.selectedProxyPath = selectedProxyPath;
    }
    if (expectedProfileContentSha256 != null) {
      $result.expectedProfileContentSha256 = expectedProfileContentSha256;
    }
    if (expectedCurrentPolicySha256 != null) {
      $result.expectedCurrentPolicySha256 = expectedCurrentPolicySha256;
    }
    return $result;
  }
  SelectBuiltInPolicyCommand._() : super();
  factory SelectBuiltInPolicyCommand.fromBuffer($core.List<$core.int> i,
          [$pb.ExtensionRegistry r = $pb.ExtensionRegistry.EMPTY]) =>
      create()..mergeFromBuffer(i, r);
  factory SelectBuiltInPolicyCommand.fromJson($core.String i,
          [$pb.ExtensionRegistry r = $pb.ExtensionRegistry.EMPTY]) =>
      create()..mergeFromJson(i, r);

  static final $pb.BuilderInfo _i = $pb.BuilderInfo(
      _omitMessageNames ? '' : 'SelectBuiltInPolicyCommand',
      package: const $pb.PackageName(_omitMessageNames ? '' : 'netpilot.v1'),
      createEmptyInstance: create)
    ..aOM<BuiltInPolicyRef>(1, _omitFieldNames ? '' : 'ref',
        subBuilder: BuiltInPolicyRef.create)
    ..aOM<PathRef>(2, _omitFieldNames ? '' : 'selectedProxyPath',
        subBuilder: PathRef.create)
    ..aOS(3, _omitFieldNames ? '' : 'expectedProfileContentSha256')
    ..aOS(4, _omitFieldNames ? '' : 'expectedCurrentPolicySha256')
    ..hasRequiredFields = false;

  @$core.Deprecated('Using this can add significant overhead to your binary. '
      'Use [GeneratedMessageGenericExtensions.deepCopy] instead. '
      'Will be removed in next major version')
  SelectBuiltInPolicyCommand clone() =>
      SelectBuiltInPolicyCommand()..mergeFromMessage(this);
  @$core.Deprecated('Using this can add significant overhead to your binary. '
      'Use [GeneratedMessageGenericExtensions.rebuild] instead. '
      'Will be removed in next major version')
  SelectBuiltInPolicyCommand copyWith(
          void Function(SelectBuiltInPolicyCommand) updates) =>
      super.copyWith(
              (message) => updates(message as SelectBuiltInPolicyCommand))
          as SelectBuiltInPolicyCommand;

  $pb.BuilderInfo get info_ => _i;

  @$core.pragma('dart2js:noInline')
  static SelectBuiltInPolicyCommand create() => SelectBuiltInPolicyCommand._();
  SelectBuiltInPolicyCommand createEmptyInstance() => create();
  static $pb.PbList<SelectBuiltInPolicyCommand> createRepeated() =>
      $pb.PbList<SelectBuiltInPolicyCommand>();
  @$core.pragma('dart2js:noInline')
  static SelectBuiltInPolicyCommand getDefault() => _defaultInstance ??=
      $pb.GeneratedMessage.$_defaultFor<SelectBuiltInPolicyCommand>(create);
  static SelectBuiltInPolicyCommand? _defaultInstance;

  @$pb.TagNumber(1)
  BuiltInPolicyRef get ref => $_getN(0);
  @$pb.TagNumber(1)
  set ref(BuiltInPolicyRef v) {
    $_setField(1, v);
  }

  @$pb.TagNumber(1)
  $core.bool hasRef() => $_has(0);
  @$pb.TagNumber(1)
  void clearRef() => $_clearField(1);
  @$pb.TagNumber(1)
  BuiltInPolicyRef ensureRef() => $_ensure(0);

  @$pb.TagNumber(2)
  PathRef get selectedProxyPath => $_getN(1);
  @$pb.TagNumber(2)
  set selectedProxyPath(PathRef v) {
    $_setField(2, v);
  }

  @$pb.TagNumber(2)
  $core.bool hasSelectedProxyPath() => $_has(1);
  @$pb.TagNumber(2)
  void clearSelectedProxyPath() => $_clearField(2);
  @$pb.TagNumber(2)
  PathRef ensureSelectedProxyPath() => $_ensure(1);

  @$pb.TagNumber(3)
  $core.String get expectedProfileContentSha256 => $_getSZ(2);
  @$pb.TagNumber(3)
  set expectedProfileContentSha256($core.String v) {
    $_setString(2, v);
  }

  @$pb.TagNumber(3)
  $core.bool hasExpectedProfileContentSha256() => $_has(2);
  @$pb.TagNumber(3)
  void clearExpectedProfileContentSha256() => $_clearField(3);

  @$pb.TagNumber(4)
  $core.String get expectedCurrentPolicySha256 => $_getSZ(3);
  @$pb.TagNumber(4)
  set expectedCurrentPolicySha256($core.String v) {
    $_setString(3, v);
  }

  @$pb.TagNumber(4)
  $core.bool hasExpectedCurrentPolicySha256() => $_has(3);
  @$pb.TagNumber(4)
  void clearExpectedCurrentPolicySha256() => $_clearField(4);
}

class UpsertCustomRoutingPolicyCommand extends $pb.GeneratedMessage {
  factory UpsertCustomRoutingPolicyCommand({
    RuntimePolicyCommand? runtimePolicy,
    $core.bool? dynamicRulesEnabled,
    $core.String? expectedProfileContentSha256,
    $core.String? expectedCurrentPolicySha256,
  }) {
    final $result = create();
    if (runtimePolicy != null) {
      $result.runtimePolicy = runtimePolicy;
    }
    if (dynamicRulesEnabled != null) {
      $result.dynamicRulesEnabled = dynamicRulesEnabled;
    }
    if (expectedProfileContentSha256 != null) {
      $result.expectedProfileContentSha256 = expectedProfileContentSha256;
    }
    if (expectedCurrentPolicySha256 != null) {
      $result.expectedCurrentPolicySha256 = expectedCurrentPolicySha256;
    }
    return $result;
  }
  UpsertCustomRoutingPolicyCommand._() : super();
  factory UpsertCustomRoutingPolicyCommand.fromBuffer($core.List<$core.int> i,
          [$pb.ExtensionRegistry r = $pb.ExtensionRegistry.EMPTY]) =>
      create()..mergeFromBuffer(i, r);
  factory UpsertCustomRoutingPolicyCommand.fromJson($core.String i,
          [$pb.ExtensionRegistry r = $pb.ExtensionRegistry.EMPTY]) =>
      create()..mergeFromJson(i, r);

  static final $pb.BuilderInfo _i = $pb.BuilderInfo(
      _omitMessageNames ? '' : 'UpsertCustomRoutingPolicyCommand',
      package: const $pb.PackageName(_omitMessageNames ? '' : 'netpilot.v1'),
      createEmptyInstance: create)
    ..aOM<RuntimePolicyCommand>(1, _omitFieldNames ? '' : 'runtimePolicy',
        subBuilder: RuntimePolicyCommand.create)
    ..aOB(2, _omitFieldNames ? '' : 'dynamicRulesEnabled')
    ..aOS(3, _omitFieldNames ? '' : 'expectedProfileContentSha256')
    ..aOS(4, _omitFieldNames ? '' : 'expectedCurrentPolicySha256')
    ..hasRequiredFields = false;

  @$core.Deprecated('Using this can add significant overhead to your binary. '
      'Use [GeneratedMessageGenericExtensions.deepCopy] instead. '
      'Will be removed in next major version')
  UpsertCustomRoutingPolicyCommand clone() =>
      UpsertCustomRoutingPolicyCommand()..mergeFromMessage(this);
  @$core.Deprecated('Using this can add significant overhead to your binary. '
      'Use [GeneratedMessageGenericExtensions.rebuild] instead. '
      'Will be removed in next major version')
  UpsertCustomRoutingPolicyCommand copyWith(
          void Function(UpsertCustomRoutingPolicyCommand) updates) =>
      super.copyWith(
              (message) => updates(message as UpsertCustomRoutingPolicyCommand))
          as UpsertCustomRoutingPolicyCommand;

  $pb.BuilderInfo get info_ => _i;

  @$core.pragma('dart2js:noInline')
  static UpsertCustomRoutingPolicyCommand create() =>
      UpsertCustomRoutingPolicyCommand._();
  UpsertCustomRoutingPolicyCommand createEmptyInstance() => create();
  static $pb.PbList<UpsertCustomRoutingPolicyCommand> createRepeated() =>
      $pb.PbList<UpsertCustomRoutingPolicyCommand>();
  @$core.pragma('dart2js:noInline')
  static UpsertCustomRoutingPolicyCommand getDefault() => _defaultInstance ??=
      $pb.GeneratedMessage.$_defaultFor<UpsertCustomRoutingPolicyCommand>(
          create);
  static UpsertCustomRoutingPolicyCommand? _defaultInstance;

  @$pb.TagNumber(1)
  RuntimePolicyCommand get runtimePolicy => $_getN(0);
  @$pb.TagNumber(1)
  set runtimePolicy(RuntimePolicyCommand v) {
    $_setField(1, v);
  }

  @$pb.TagNumber(1)
  $core.bool hasRuntimePolicy() => $_has(0);
  @$pb.TagNumber(1)
  void clearRuntimePolicy() => $_clearField(1);
  @$pb.TagNumber(1)
  RuntimePolicyCommand ensureRuntimePolicy() => $_ensure(0);

  @$pb.TagNumber(2)
  $core.bool get dynamicRulesEnabled => $_getBF(1);
  @$pb.TagNumber(2)
  set dynamicRulesEnabled($core.bool v) {
    $_setBool(1, v);
  }

  @$pb.TagNumber(2)
  $core.bool hasDynamicRulesEnabled() => $_has(1);
  @$pb.TagNumber(2)
  void clearDynamicRulesEnabled() => $_clearField(2);

  @$pb.TagNumber(3)
  $core.String get expectedProfileContentSha256 => $_getSZ(2);
  @$pb.TagNumber(3)
  set expectedProfileContentSha256($core.String v) {
    $_setString(2, v);
  }

  @$pb.TagNumber(3)
  $core.bool hasExpectedProfileContentSha256() => $_has(2);
  @$pb.TagNumber(3)
  void clearExpectedProfileContentSha256() => $_clearField(3);

  @$pb.TagNumber(4)
  $core.String get expectedCurrentPolicySha256 => $_getSZ(3);
  @$pb.TagNumber(4)
  set expectedCurrentPolicySha256($core.String v) {
    $_setString(3, v);
  }

  @$pb.TagNumber(4)
  $core.bool hasExpectedCurrentPolicySha256() => $_has(3);
  @$pb.TagNumber(4)
  void clearExpectedCurrentPolicySha256() => $_clearField(4);
}

enum InitialRoutingPolicySelection_Selection { builtIn, custom, notSet }

class InitialRoutingPolicySelection extends $pb.GeneratedMessage {
  factory InitialRoutingPolicySelection({
    SelectBuiltInPolicyCommand? builtIn,
    UpsertCustomRoutingPolicyCommand? custom,
  }) {
    final $result = create();
    if (builtIn != null) {
      $result.builtIn = builtIn;
    }
    if (custom != null) {
      $result.custom = custom;
    }
    return $result;
  }
  InitialRoutingPolicySelection._() : super();
  factory InitialRoutingPolicySelection.fromBuffer($core.List<$core.int> i,
          [$pb.ExtensionRegistry r = $pb.ExtensionRegistry.EMPTY]) =>
      create()..mergeFromBuffer(i, r);
  factory InitialRoutingPolicySelection.fromJson($core.String i,
          [$pb.ExtensionRegistry r = $pb.ExtensionRegistry.EMPTY]) =>
      create()..mergeFromJson(i, r);

  static const $core.Map<$core.int, InitialRoutingPolicySelection_Selection>
      _InitialRoutingPolicySelection_SelectionByTag = {
    1: InitialRoutingPolicySelection_Selection.builtIn,
    2: InitialRoutingPolicySelection_Selection.custom,
    0: InitialRoutingPolicySelection_Selection.notSet
  };
  static final $pb.BuilderInfo _i = $pb.BuilderInfo(
      _omitMessageNames ? '' : 'InitialRoutingPolicySelection',
      package: const $pb.PackageName(_omitMessageNames ? '' : 'netpilot.v1'),
      createEmptyInstance: create)
    ..oo(0, [1, 2])
    ..aOM<SelectBuiltInPolicyCommand>(1, _omitFieldNames ? '' : 'builtIn',
        subBuilder: SelectBuiltInPolicyCommand.create)
    ..aOM<UpsertCustomRoutingPolicyCommand>(2, _omitFieldNames ? '' : 'custom',
        subBuilder: UpsertCustomRoutingPolicyCommand.create)
    ..hasRequiredFields = false;

  @$core.Deprecated('Using this can add significant overhead to your binary. '
      'Use [GeneratedMessageGenericExtensions.deepCopy] instead. '
      'Will be removed in next major version')
  InitialRoutingPolicySelection clone() =>
      InitialRoutingPolicySelection()..mergeFromMessage(this);
  @$core.Deprecated('Using this can add significant overhead to your binary. '
      'Use [GeneratedMessageGenericExtensions.rebuild] instead. '
      'Will be removed in next major version')
  InitialRoutingPolicySelection copyWith(
          void Function(InitialRoutingPolicySelection) updates) =>
      super.copyWith(
              (message) => updates(message as InitialRoutingPolicySelection))
          as InitialRoutingPolicySelection;

  $pb.BuilderInfo get info_ => _i;

  @$core.pragma('dart2js:noInline')
  static InitialRoutingPolicySelection create() =>
      InitialRoutingPolicySelection._();
  InitialRoutingPolicySelection createEmptyInstance() => create();
  static $pb.PbList<InitialRoutingPolicySelection> createRepeated() =>
      $pb.PbList<InitialRoutingPolicySelection>();
  @$core.pragma('dart2js:noInline')
  static InitialRoutingPolicySelection getDefault() => _defaultInstance ??=
      $pb.GeneratedMessage.$_defaultFor<InitialRoutingPolicySelection>(create);
  static InitialRoutingPolicySelection? _defaultInstance;

  InitialRoutingPolicySelection_Selection whichSelection() =>
      _InitialRoutingPolicySelection_SelectionByTag[$_whichOneof(0)]!;
  void clearSelection() => $_clearField($_whichOneof(0));

  @$pb.TagNumber(1)
  SelectBuiltInPolicyCommand get builtIn => $_getN(0);
  @$pb.TagNumber(1)
  set builtIn(SelectBuiltInPolicyCommand v) {
    $_setField(1, v);
  }

  @$pb.TagNumber(1)
  $core.bool hasBuiltIn() => $_has(0);
  @$pb.TagNumber(1)
  void clearBuiltIn() => $_clearField(1);
  @$pb.TagNumber(1)
  SelectBuiltInPolicyCommand ensureBuiltIn() => $_ensure(0);

  @$pb.TagNumber(2)
  UpsertCustomRoutingPolicyCommand get custom => $_getN(1);
  @$pb.TagNumber(2)
  set custom(UpsertCustomRoutingPolicyCommand v) {
    $_setField(2, v);
  }

  @$pb.TagNumber(2)
  $core.bool hasCustom() => $_has(1);
  @$pb.TagNumber(2)
  void clearCustom() => $_clearField(2);
  @$pb.TagNumber(2)
  UpsertCustomRoutingPolicyCommand ensureCustom() => $_ensure(1);
}

enum RoutingPolicyReconcileDecision_Decision {
  acceptBuiltinResolution,
  acknowledgeCustomNeedsAttention,
  notSet
}

class RoutingPolicyReconcileDecision extends $pb.GeneratedMessage {
  factory RoutingPolicyReconcileDecision({
    $core.String? expectedCurrentPolicySha256,
    SelectBuiltInPolicyCommand? acceptBuiltinResolution,
    $core.bool? acknowledgeCustomNeedsAttention,
  }) {
    final $result = create();
    if (expectedCurrentPolicySha256 != null) {
      $result.expectedCurrentPolicySha256 = expectedCurrentPolicySha256;
    }
    if (acceptBuiltinResolution != null) {
      $result.acceptBuiltinResolution = acceptBuiltinResolution;
    }
    if (acknowledgeCustomNeedsAttention != null) {
      $result.acknowledgeCustomNeedsAttention = acknowledgeCustomNeedsAttention;
    }
    return $result;
  }
  RoutingPolicyReconcileDecision._() : super();
  factory RoutingPolicyReconcileDecision.fromBuffer($core.List<$core.int> i,
          [$pb.ExtensionRegistry r = $pb.ExtensionRegistry.EMPTY]) =>
      create()..mergeFromBuffer(i, r);
  factory RoutingPolicyReconcileDecision.fromJson($core.String i,
          [$pb.ExtensionRegistry r = $pb.ExtensionRegistry.EMPTY]) =>
      create()..mergeFromJson(i, r);

  static const $core.Map<$core.int, RoutingPolicyReconcileDecision_Decision>
      _RoutingPolicyReconcileDecision_DecisionByTag = {
    2: RoutingPolicyReconcileDecision_Decision.acceptBuiltinResolution,
    3: RoutingPolicyReconcileDecision_Decision.acknowledgeCustomNeedsAttention,
    0: RoutingPolicyReconcileDecision_Decision.notSet
  };
  static final $pb.BuilderInfo _i = $pb.BuilderInfo(
      _omitMessageNames ? '' : 'RoutingPolicyReconcileDecision',
      package: const $pb.PackageName(_omitMessageNames ? '' : 'netpilot.v1'),
      createEmptyInstance: create)
    ..oo(0, [2, 3])
    ..aOS(1, _omitFieldNames ? '' : 'expectedCurrentPolicySha256')
    ..aOM<SelectBuiltInPolicyCommand>(
        2, _omitFieldNames ? '' : 'acceptBuiltinResolution',
        subBuilder: SelectBuiltInPolicyCommand.create)
    ..aOB(3, _omitFieldNames ? '' : 'acknowledgeCustomNeedsAttention')
    ..hasRequiredFields = false;

  @$core.Deprecated('Using this can add significant overhead to your binary. '
      'Use [GeneratedMessageGenericExtensions.deepCopy] instead. '
      'Will be removed in next major version')
  RoutingPolicyReconcileDecision clone() =>
      RoutingPolicyReconcileDecision()..mergeFromMessage(this);
  @$core.Deprecated('Using this can add significant overhead to your binary. '
      'Use [GeneratedMessageGenericExtensions.rebuild] instead. '
      'Will be removed in next major version')
  RoutingPolicyReconcileDecision copyWith(
          void Function(RoutingPolicyReconcileDecision) updates) =>
      super.copyWith(
              (message) => updates(message as RoutingPolicyReconcileDecision))
          as RoutingPolicyReconcileDecision;

  $pb.BuilderInfo get info_ => _i;

  @$core.pragma('dart2js:noInline')
  static RoutingPolicyReconcileDecision create() =>
      RoutingPolicyReconcileDecision._();
  RoutingPolicyReconcileDecision createEmptyInstance() => create();
  static $pb.PbList<RoutingPolicyReconcileDecision> createRepeated() =>
      $pb.PbList<RoutingPolicyReconcileDecision>();
  @$core.pragma('dart2js:noInline')
  static RoutingPolicyReconcileDecision getDefault() => _defaultInstance ??=
      $pb.GeneratedMessage.$_defaultFor<RoutingPolicyReconcileDecision>(create);
  static RoutingPolicyReconcileDecision? _defaultInstance;

  RoutingPolicyReconcileDecision_Decision whichDecision() =>
      _RoutingPolicyReconcileDecision_DecisionByTag[$_whichOneof(0)]!;
  void clearDecision() => $_clearField($_whichOneof(0));

  @$pb.TagNumber(1)
  $core.String get expectedCurrentPolicySha256 => $_getSZ(0);
  @$pb.TagNumber(1)
  set expectedCurrentPolicySha256($core.String v) {
    $_setString(0, v);
  }

  @$pb.TagNumber(1)
  $core.bool hasExpectedCurrentPolicySha256() => $_has(0);
  @$pb.TagNumber(1)
  void clearExpectedCurrentPolicySha256() => $_clearField(1);

  @$pb.TagNumber(2)
  SelectBuiltInPolicyCommand get acceptBuiltinResolution => $_getN(1);
  @$pb.TagNumber(2)
  set acceptBuiltinResolution(SelectBuiltInPolicyCommand v) {
    $_setField(2, v);
  }

  @$pb.TagNumber(2)
  $core.bool hasAcceptBuiltinResolution() => $_has(1);
  @$pb.TagNumber(2)
  void clearAcceptBuiltinResolution() => $_clearField(2);
  @$pb.TagNumber(2)
  SelectBuiltInPolicyCommand ensureAcceptBuiltinResolution() => $_ensure(1);

  @$pb.TagNumber(3)
  $core.bool get acknowledgeCustomNeedsAttention => $_getBF(2);
  @$pb.TagNumber(3)
  set acknowledgeCustomNeedsAttention($core.bool v) {
    $_setBool(2, v);
  }

  @$pb.TagNumber(3)
  $core.bool hasAcknowledgeCustomNeedsAttention() => $_has(2);
  @$pb.TagNumber(3)
  void clearAcknowledgeCustomNeedsAttention() => $_clearField(3);
}

class UpsertRuntimePolicyRequest extends $pb.GeneratedMessage {
  factory UpsertRuntimePolicyRequest({
    $core.String? profileId,
    RuntimePolicyCommand? policy,
    SelectBuiltInPolicyCommand? builtIn,
    UpsertCustomRoutingPolicyCommand? custom,
  }) {
    final $result = create();
    if (profileId != null) {
      $result.profileId = profileId;
    }
    if (policy != null) {
      $result.policy = policy;
    }
    if (builtIn != null) {
      $result.builtIn = builtIn;
    }
    if (custom != null) {
      $result.custom = custom;
    }
    return $result;
  }
  UpsertRuntimePolicyRequest._() : super();
  factory UpsertRuntimePolicyRequest.fromBuffer($core.List<$core.int> i,
          [$pb.ExtensionRegistry r = $pb.ExtensionRegistry.EMPTY]) =>
      create()..mergeFromBuffer(i, r);
  factory UpsertRuntimePolicyRequest.fromJson($core.String i,
          [$pb.ExtensionRegistry r = $pb.ExtensionRegistry.EMPTY]) =>
      create()..mergeFromJson(i, r);

  static final $pb.BuilderInfo _i = $pb.BuilderInfo(
      _omitMessageNames ? '' : 'UpsertRuntimePolicyRequest',
      package: const $pb.PackageName(_omitMessageNames ? '' : 'netpilot.v1'),
      createEmptyInstance: create)
    ..aOS(1, _omitFieldNames ? '' : 'profileId')
    ..aOM<RuntimePolicyCommand>(2, _omitFieldNames ? '' : 'policy',
        subBuilder: RuntimePolicyCommand.create)
    ..aOM<SelectBuiltInPolicyCommand>(3, _omitFieldNames ? '' : 'builtIn',
        subBuilder: SelectBuiltInPolicyCommand.create)
    ..aOM<UpsertCustomRoutingPolicyCommand>(4, _omitFieldNames ? '' : 'custom',
        subBuilder: UpsertCustomRoutingPolicyCommand.create)
    ..hasRequiredFields = false;

  @$core.Deprecated('Using this can add significant overhead to your binary. '
      'Use [GeneratedMessageGenericExtensions.deepCopy] instead. '
      'Will be removed in next major version')
  UpsertRuntimePolicyRequest clone() =>
      UpsertRuntimePolicyRequest()..mergeFromMessage(this);
  @$core.Deprecated('Using this can add significant overhead to your binary. '
      'Use [GeneratedMessageGenericExtensions.rebuild] instead. '
      'Will be removed in next major version')
  UpsertRuntimePolicyRequest copyWith(
          void Function(UpsertRuntimePolicyRequest) updates) =>
      super.copyWith(
              (message) => updates(message as UpsertRuntimePolicyRequest))
          as UpsertRuntimePolicyRequest;

  $pb.BuilderInfo get info_ => _i;

  @$core.pragma('dart2js:noInline')
  static UpsertRuntimePolicyRequest create() => UpsertRuntimePolicyRequest._();
  UpsertRuntimePolicyRequest createEmptyInstance() => create();
  static $pb.PbList<UpsertRuntimePolicyRequest> createRepeated() =>
      $pb.PbList<UpsertRuntimePolicyRequest>();
  @$core.pragma('dart2js:noInline')
  static UpsertRuntimePolicyRequest getDefault() => _defaultInstance ??=
      $pb.GeneratedMessage.$_defaultFor<UpsertRuntimePolicyRequest>(create);
  static UpsertRuntimePolicyRequest? _defaultInstance;

  @$pb.TagNumber(1)
  $core.String get profileId => $_getSZ(0);
  @$pb.TagNumber(1)
  set profileId($core.String v) {
    $_setString(0, v);
  }

  @$pb.TagNumber(1)
  $core.bool hasProfileId() => $_has(0);
  @$pb.TagNumber(1)
  void clearProfileId() => $_clearField(1);

  /// Deprecated legacy shape. New clients select exactly one of built_in or
  /// custom; Core accepts policy only during the bounded migration epoch.
  @$pb.TagNumber(2)
  RuntimePolicyCommand get policy => $_getN(1);
  @$pb.TagNumber(2)
  set policy(RuntimePolicyCommand v) {
    $_setField(2, v);
  }

  @$pb.TagNumber(2)
  $core.bool hasPolicy() => $_has(1);
  @$pb.TagNumber(2)
  void clearPolicy() => $_clearField(2);
  @$pb.TagNumber(2)
  RuntimePolicyCommand ensurePolicy() => $_ensure(1);

  @$pb.TagNumber(3)
  SelectBuiltInPolicyCommand get builtIn => $_getN(2);
  @$pb.TagNumber(3)
  set builtIn(SelectBuiltInPolicyCommand v) {
    $_setField(3, v);
  }

  @$pb.TagNumber(3)
  $core.bool hasBuiltIn() => $_has(2);
  @$pb.TagNumber(3)
  void clearBuiltIn() => $_clearField(3);
  @$pb.TagNumber(3)
  SelectBuiltInPolicyCommand ensureBuiltIn() => $_ensure(2);

  @$pb.TagNumber(4)
  UpsertCustomRoutingPolicyCommand get custom => $_getN(3);
  @$pb.TagNumber(4)
  set custom(UpsertCustomRoutingPolicyCommand v) {
    $_setField(4, v);
  }

  @$pb.TagNumber(4)
  $core.bool hasCustom() => $_has(3);
  @$pb.TagNumber(4)
  void clearCustom() => $_clearField(4);
  @$pb.TagNumber(4)
  UpsertCustomRoutingPolicyCommand ensureCustom() => $_ensure(3);
}

class ListBuiltInPoliciesRequest extends $pb.GeneratedMessage {
  factory ListBuiltInPoliciesRequest({
    $core.String? profileId,
    $core.String? expectedProfileContentSha256,
    $0.StateVersion? minimumStateVersion,
  }) {
    final $result = create();
    if (profileId != null) {
      $result.profileId = profileId;
    }
    if (expectedProfileContentSha256 != null) {
      $result.expectedProfileContentSha256 = expectedProfileContentSha256;
    }
    if (minimumStateVersion != null) {
      $result.minimumStateVersion = minimumStateVersion;
    }
    return $result;
  }
  ListBuiltInPoliciesRequest._() : super();
  factory ListBuiltInPoliciesRequest.fromBuffer($core.List<$core.int> i,
          [$pb.ExtensionRegistry r = $pb.ExtensionRegistry.EMPTY]) =>
      create()..mergeFromBuffer(i, r);
  factory ListBuiltInPoliciesRequest.fromJson($core.String i,
          [$pb.ExtensionRegistry r = $pb.ExtensionRegistry.EMPTY]) =>
      create()..mergeFromJson(i, r);

  static final $pb.BuilderInfo _i = $pb.BuilderInfo(
      _omitMessageNames ? '' : 'ListBuiltInPoliciesRequest',
      package: const $pb.PackageName(_omitMessageNames ? '' : 'netpilot.v1'),
      createEmptyInstance: create)
    ..aOS(1, _omitFieldNames ? '' : 'profileId')
    ..aOS(2, _omitFieldNames ? '' : 'expectedProfileContentSha256')
    ..aOM<$0.StateVersion>(3, _omitFieldNames ? '' : 'minimumStateVersion',
        subBuilder: $0.StateVersion.create)
    ..hasRequiredFields = false;

  @$core.Deprecated('Using this can add significant overhead to your binary. '
      'Use [GeneratedMessageGenericExtensions.deepCopy] instead. '
      'Will be removed in next major version')
  ListBuiltInPoliciesRequest clone() =>
      ListBuiltInPoliciesRequest()..mergeFromMessage(this);
  @$core.Deprecated('Using this can add significant overhead to your binary. '
      'Use [GeneratedMessageGenericExtensions.rebuild] instead. '
      'Will be removed in next major version')
  ListBuiltInPoliciesRequest copyWith(
          void Function(ListBuiltInPoliciesRequest) updates) =>
      super.copyWith(
              (message) => updates(message as ListBuiltInPoliciesRequest))
          as ListBuiltInPoliciesRequest;

  $pb.BuilderInfo get info_ => _i;

  @$core.pragma('dart2js:noInline')
  static ListBuiltInPoliciesRequest create() => ListBuiltInPoliciesRequest._();
  ListBuiltInPoliciesRequest createEmptyInstance() => create();
  static $pb.PbList<ListBuiltInPoliciesRequest> createRepeated() =>
      $pb.PbList<ListBuiltInPoliciesRequest>();
  @$core.pragma('dart2js:noInline')
  static ListBuiltInPoliciesRequest getDefault() => _defaultInstance ??=
      $pb.GeneratedMessage.$_defaultFor<ListBuiltInPoliciesRequest>(create);
  static ListBuiltInPoliciesRequest? _defaultInstance;

  @$pb.TagNumber(1)
  $core.String get profileId => $_getSZ(0);
  @$pb.TagNumber(1)
  set profileId($core.String v) {
    $_setString(0, v);
  }

  @$pb.TagNumber(1)
  $core.bool hasProfileId() => $_has(0);
  @$pb.TagNumber(1)
  void clearProfileId() => $_clearField(1);

  @$pb.TagNumber(2)
  $core.String get expectedProfileContentSha256 => $_getSZ(1);
  @$pb.TagNumber(2)
  set expectedProfileContentSha256($core.String v) {
    $_setString(1, v);
  }

  @$pb.TagNumber(2)
  $core.bool hasExpectedProfileContentSha256() => $_has(1);
  @$pb.TagNumber(2)
  void clearExpectedProfileContentSha256() => $_clearField(2);

  @$pb.TagNumber(3)
  $0.StateVersion get minimumStateVersion => $_getN(2);
  @$pb.TagNumber(3)
  set minimumStateVersion($0.StateVersion v) {
    $_setField(3, v);
  }

  @$pb.TagNumber(3)
  $core.bool hasMinimumStateVersion() => $_has(2);
  @$pb.TagNumber(3)
  void clearMinimumStateVersion() => $_clearField(3);
  @$pb.TagNumber(3)
  $0.StateVersion ensureMinimumStateVersion() => $_ensure(2);
}

class BuiltInPolicyResolution extends $pb.GeneratedMessage {
  factory BuiltInPolicyResolution({
    BuiltInPolicyRef? ref,
    $core.String? displayNameKey,
    $core.String? descriptionKey,
    $core.String? iconKey,
    $core.int? displayOrder,
    RoutingPolicyCompatibility? compatibility,
    RoutingPolicyBundle? resolved,
    $core.Iterable<RoutingPolicyIssue>? issues,
    $core.bool? requiresProxyPathSelection,
  }) {
    final $result = create();
    if (ref != null) {
      $result.ref = ref;
    }
    if (displayNameKey != null) {
      $result.displayNameKey = displayNameKey;
    }
    if (descriptionKey != null) {
      $result.descriptionKey = descriptionKey;
    }
    if (iconKey != null) {
      $result.iconKey = iconKey;
    }
    if (displayOrder != null) {
      $result.displayOrder = displayOrder;
    }
    if (compatibility != null) {
      $result.compatibility = compatibility;
    }
    if (resolved != null) {
      $result.resolved = resolved;
    }
    if (issues != null) {
      $result.issues.addAll(issues);
    }
    if (requiresProxyPathSelection != null) {
      $result.requiresProxyPathSelection = requiresProxyPathSelection;
    }
    return $result;
  }
  BuiltInPolicyResolution._() : super();
  factory BuiltInPolicyResolution.fromBuffer($core.List<$core.int> i,
          [$pb.ExtensionRegistry r = $pb.ExtensionRegistry.EMPTY]) =>
      create()..mergeFromBuffer(i, r);
  factory BuiltInPolicyResolution.fromJson($core.String i,
          [$pb.ExtensionRegistry r = $pb.ExtensionRegistry.EMPTY]) =>
      create()..mergeFromJson(i, r);

  static final $pb.BuilderInfo _i = $pb.BuilderInfo(
      _omitMessageNames ? '' : 'BuiltInPolicyResolution',
      package: const $pb.PackageName(_omitMessageNames ? '' : 'netpilot.v1'),
      createEmptyInstance: create)
    ..aOM<BuiltInPolicyRef>(1, _omitFieldNames ? '' : 'ref',
        subBuilder: BuiltInPolicyRef.create)
    ..aOS(2, _omitFieldNames ? '' : 'displayNameKey')
    ..aOS(3, _omitFieldNames ? '' : 'descriptionKey')
    ..aOS(4, _omitFieldNames ? '' : 'iconKey')
    ..a<$core.int>(
        5, _omitFieldNames ? '' : 'displayOrder', $pb.PbFieldType.OU3)
    ..e<RoutingPolicyCompatibility>(
        6, _omitFieldNames ? '' : 'compatibility', $pb.PbFieldType.OE,
        defaultOrMaker:
            RoutingPolicyCompatibility.ROUTING_POLICY_COMPATIBILITY_UNSPECIFIED,
        valueOf: RoutingPolicyCompatibility.valueOf,
        enumValues: RoutingPolicyCompatibility.values)
    ..aOM<RoutingPolicyBundle>(7, _omitFieldNames ? '' : 'resolved',
        subBuilder: RoutingPolicyBundle.create)
    ..pc<RoutingPolicyIssue>(
        8, _omitFieldNames ? '' : 'issues', $pb.PbFieldType.PM,
        subBuilder: RoutingPolicyIssue.create)
    ..aOB(9, _omitFieldNames ? '' : 'requiresProxyPathSelection')
    ..hasRequiredFields = false;

  @$core.Deprecated('Using this can add significant overhead to your binary. '
      'Use [GeneratedMessageGenericExtensions.deepCopy] instead. '
      'Will be removed in next major version')
  BuiltInPolicyResolution clone() =>
      BuiltInPolicyResolution()..mergeFromMessage(this);
  @$core.Deprecated('Using this can add significant overhead to your binary. '
      'Use [GeneratedMessageGenericExtensions.rebuild] instead. '
      'Will be removed in next major version')
  BuiltInPolicyResolution copyWith(
          void Function(BuiltInPolicyResolution) updates) =>
      super.copyWith((message) => updates(message as BuiltInPolicyResolution))
          as BuiltInPolicyResolution;

  $pb.BuilderInfo get info_ => _i;

  @$core.pragma('dart2js:noInline')
  static BuiltInPolicyResolution create() => BuiltInPolicyResolution._();
  BuiltInPolicyResolution createEmptyInstance() => create();
  static $pb.PbList<BuiltInPolicyResolution> createRepeated() =>
      $pb.PbList<BuiltInPolicyResolution>();
  @$core.pragma('dart2js:noInline')
  static BuiltInPolicyResolution getDefault() => _defaultInstance ??=
      $pb.GeneratedMessage.$_defaultFor<BuiltInPolicyResolution>(create);
  static BuiltInPolicyResolution? _defaultInstance;

  @$pb.TagNumber(1)
  BuiltInPolicyRef get ref => $_getN(0);
  @$pb.TagNumber(1)
  set ref(BuiltInPolicyRef v) {
    $_setField(1, v);
  }

  @$pb.TagNumber(1)
  $core.bool hasRef() => $_has(0);
  @$pb.TagNumber(1)
  void clearRef() => $_clearField(1);
  @$pb.TagNumber(1)
  BuiltInPolicyRef ensureRef() => $_ensure(0);

  @$pb.TagNumber(2)
  $core.String get displayNameKey => $_getSZ(1);
  @$pb.TagNumber(2)
  set displayNameKey($core.String v) {
    $_setString(1, v);
  }

  @$pb.TagNumber(2)
  $core.bool hasDisplayNameKey() => $_has(1);
  @$pb.TagNumber(2)
  void clearDisplayNameKey() => $_clearField(2);

  @$pb.TagNumber(3)
  $core.String get descriptionKey => $_getSZ(2);
  @$pb.TagNumber(3)
  set descriptionKey($core.String v) {
    $_setString(2, v);
  }

  @$pb.TagNumber(3)
  $core.bool hasDescriptionKey() => $_has(2);
  @$pb.TagNumber(3)
  void clearDescriptionKey() => $_clearField(3);

  @$pb.TagNumber(4)
  $core.String get iconKey => $_getSZ(3);
  @$pb.TagNumber(4)
  set iconKey($core.String v) {
    $_setString(3, v);
  }

  @$pb.TagNumber(4)
  $core.bool hasIconKey() => $_has(3);
  @$pb.TagNumber(4)
  void clearIconKey() => $_clearField(4);

  @$pb.TagNumber(5)
  $core.int get displayOrder => $_getIZ(4);
  @$pb.TagNumber(5)
  set displayOrder($core.int v) {
    $_setUnsignedInt32(4, v);
  }

  @$pb.TagNumber(5)
  $core.bool hasDisplayOrder() => $_has(4);
  @$pb.TagNumber(5)
  void clearDisplayOrder() => $_clearField(5);

  @$pb.TagNumber(6)
  RoutingPolicyCompatibility get compatibility => $_getN(5);
  @$pb.TagNumber(6)
  set compatibility(RoutingPolicyCompatibility v) {
    $_setField(6, v);
  }

  @$pb.TagNumber(6)
  $core.bool hasCompatibility() => $_has(5);
  @$pb.TagNumber(6)
  void clearCompatibility() => $_clearField(6);

  @$pb.TagNumber(7)
  RoutingPolicyBundle get resolved => $_getN(6);
  @$pb.TagNumber(7)
  set resolved(RoutingPolicyBundle v) {
    $_setField(7, v);
  }

  @$pb.TagNumber(7)
  $core.bool hasResolved() => $_has(6);
  @$pb.TagNumber(7)
  void clearResolved() => $_clearField(7);
  @$pb.TagNumber(7)
  RoutingPolicyBundle ensureResolved() => $_ensure(6);

  @$pb.TagNumber(8)
  $pb.PbList<RoutingPolicyIssue> get issues => $_getList(7);

  @$pb.TagNumber(9)
  $core.bool get requiresProxyPathSelection => $_getBF(8);
  @$pb.TagNumber(9)
  set requiresProxyPathSelection($core.bool v) {
    $_setBool(8, v);
  }

  @$pb.TagNumber(9)
  $core.bool hasRequiresProxyPathSelection() => $_has(8);
  @$pb.TagNumber(9)
  void clearRequiresProxyPathSelection() => $_clearField(9);
}

class ListBuiltInPoliciesResponse extends $pb.GeneratedMessage {
  factory ListBuiltInPoliciesResponse({
    $core.String? profileId,
    $core.String? profileContentSha256,
    $core.Iterable<BuiltInPolicyResolution>? policies,
    $0.StateVersion? stateVersion,
    $core.String? catalogSha256,
  }) {
    final $result = create();
    if (profileId != null) {
      $result.profileId = profileId;
    }
    if (profileContentSha256 != null) {
      $result.profileContentSha256 = profileContentSha256;
    }
    if (policies != null) {
      $result.policies.addAll(policies);
    }
    if (stateVersion != null) {
      $result.stateVersion = stateVersion;
    }
    if (catalogSha256 != null) {
      $result.catalogSha256 = catalogSha256;
    }
    return $result;
  }
  ListBuiltInPoliciesResponse._() : super();
  factory ListBuiltInPoliciesResponse.fromBuffer($core.List<$core.int> i,
          [$pb.ExtensionRegistry r = $pb.ExtensionRegistry.EMPTY]) =>
      create()..mergeFromBuffer(i, r);
  factory ListBuiltInPoliciesResponse.fromJson($core.String i,
          [$pb.ExtensionRegistry r = $pb.ExtensionRegistry.EMPTY]) =>
      create()..mergeFromJson(i, r);

  static final $pb.BuilderInfo _i = $pb.BuilderInfo(
      _omitMessageNames ? '' : 'ListBuiltInPoliciesResponse',
      package: const $pb.PackageName(_omitMessageNames ? '' : 'netpilot.v1'),
      createEmptyInstance: create)
    ..aOS(1, _omitFieldNames ? '' : 'profileId')
    ..aOS(2, _omitFieldNames ? '' : 'profileContentSha256')
    ..pc<BuiltInPolicyResolution>(
        3, _omitFieldNames ? '' : 'policies', $pb.PbFieldType.PM,
        subBuilder: BuiltInPolicyResolution.create)
    ..aOM<$0.StateVersion>(4, _omitFieldNames ? '' : 'stateVersion',
        subBuilder: $0.StateVersion.create)
    ..aOS(5, _omitFieldNames ? '' : 'catalogSha256')
    ..hasRequiredFields = false;

  @$core.Deprecated('Using this can add significant overhead to your binary. '
      'Use [GeneratedMessageGenericExtensions.deepCopy] instead. '
      'Will be removed in next major version')
  ListBuiltInPoliciesResponse clone() =>
      ListBuiltInPoliciesResponse()..mergeFromMessage(this);
  @$core.Deprecated('Using this can add significant overhead to your binary. '
      'Use [GeneratedMessageGenericExtensions.rebuild] instead. '
      'Will be removed in next major version')
  ListBuiltInPoliciesResponse copyWith(
          void Function(ListBuiltInPoliciesResponse) updates) =>
      super.copyWith(
              (message) => updates(message as ListBuiltInPoliciesResponse))
          as ListBuiltInPoliciesResponse;

  $pb.BuilderInfo get info_ => _i;

  @$core.pragma('dart2js:noInline')
  static ListBuiltInPoliciesResponse create() =>
      ListBuiltInPoliciesResponse._();
  ListBuiltInPoliciesResponse createEmptyInstance() => create();
  static $pb.PbList<ListBuiltInPoliciesResponse> createRepeated() =>
      $pb.PbList<ListBuiltInPoliciesResponse>();
  @$core.pragma('dart2js:noInline')
  static ListBuiltInPoliciesResponse getDefault() => _defaultInstance ??=
      $pb.GeneratedMessage.$_defaultFor<ListBuiltInPoliciesResponse>(create);
  static ListBuiltInPoliciesResponse? _defaultInstance;

  @$pb.TagNumber(1)
  $core.String get profileId => $_getSZ(0);
  @$pb.TagNumber(1)
  set profileId($core.String v) {
    $_setString(0, v);
  }

  @$pb.TagNumber(1)
  $core.bool hasProfileId() => $_has(0);
  @$pb.TagNumber(1)
  void clearProfileId() => $_clearField(1);

  @$pb.TagNumber(2)
  $core.String get profileContentSha256 => $_getSZ(1);
  @$pb.TagNumber(2)
  set profileContentSha256($core.String v) {
    $_setString(1, v);
  }

  @$pb.TagNumber(2)
  $core.bool hasProfileContentSha256() => $_has(1);
  @$pb.TagNumber(2)
  void clearProfileContentSha256() => $_clearField(2);

  @$pb.TagNumber(3)
  $pb.PbList<BuiltInPolicyResolution> get policies => $_getList(2);

  @$pb.TagNumber(4)
  $0.StateVersion get stateVersion => $_getN(3);
  @$pb.TagNumber(4)
  set stateVersion($0.StateVersion v) {
    $_setField(4, v);
  }

  @$pb.TagNumber(4)
  $core.bool hasStateVersion() => $_has(3);
  @$pb.TagNumber(4)
  void clearStateVersion() => $_clearField(4);
  @$pb.TagNumber(4)
  $0.StateVersion ensureStateVersion() => $_ensure(3);

  @$pb.TagNumber(5)
  $core.String get catalogSha256 => $_getSZ(4);
  @$pb.TagNumber(5)
  set catalogSha256($core.String v) {
    $_setString(4, v);
  }

  @$pb.TagNumber(5)
  $core.bool hasCatalogSha256() => $_has(4);
  @$pb.TagNumber(5)
  void clearCatalogSha256() => $_clearField(5);
}

class AdoptLegacyRoutingPolicyAuthorityRequest extends $pb.GeneratedMessage {
  factory AdoptLegacyRoutingPolicyAuthorityRequest({
    $0.StateVersion? expectedCatalogStateVersion,
    $core.bool? legacySmartRouting,
    $fixnum.Int64? legacyPreferencesGeneration,
    HostStateVersion? legacyHostStateVersion,
  }) {
    final $result = create();
    if (expectedCatalogStateVersion != null) {
      $result.expectedCatalogStateVersion = expectedCatalogStateVersion;
    }
    if (legacySmartRouting != null) {
      $result.legacySmartRouting = legacySmartRouting;
    }
    if (legacyPreferencesGeneration != null) {
      $result.legacyPreferencesGeneration = legacyPreferencesGeneration;
    }
    if (legacyHostStateVersion != null) {
      $result.legacyHostStateVersion = legacyHostStateVersion;
    }
    return $result;
  }
  AdoptLegacyRoutingPolicyAuthorityRequest._() : super();
  factory AdoptLegacyRoutingPolicyAuthorityRequest.fromBuffer(
          $core.List<$core.int> i,
          [$pb.ExtensionRegistry r = $pb.ExtensionRegistry.EMPTY]) =>
      create()..mergeFromBuffer(i, r);
  factory AdoptLegacyRoutingPolicyAuthorityRequest.fromJson($core.String i,
          [$pb.ExtensionRegistry r = $pb.ExtensionRegistry.EMPTY]) =>
      create()..mergeFromJson(i, r);

  static final $pb.BuilderInfo _i = $pb.BuilderInfo(
      _omitMessageNames ? '' : 'AdoptLegacyRoutingPolicyAuthorityRequest',
      package: const $pb.PackageName(_omitMessageNames ? '' : 'netpilot.v1'),
      createEmptyInstance: create)
    ..aOM<$0.StateVersion>(
        1, _omitFieldNames ? '' : 'expectedCatalogStateVersion',
        subBuilder: $0.StateVersion.create)
    ..aOB(2, _omitFieldNames ? '' : 'legacySmartRouting')
    ..a<$fixnum.Int64>(3, _omitFieldNames ? '' : 'legacyPreferencesGeneration',
        $pb.PbFieldType.OU6,
        defaultOrMaker: $fixnum.Int64.ZERO)
    ..aOM<HostStateVersion>(4, _omitFieldNames ? '' : 'legacyHostStateVersion',
        subBuilder: HostStateVersion.create)
    ..hasRequiredFields = false;

  @$core.Deprecated('Using this can add significant overhead to your binary. '
      'Use [GeneratedMessageGenericExtensions.deepCopy] instead. '
      'Will be removed in next major version')
  AdoptLegacyRoutingPolicyAuthorityRequest clone() =>
      AdoptLegacyRoutingPolicyAuthorityRequest()..mergeFromMessage(this);
  @$core.Deprecated('Using this can add significant overhead to your binary. '
      'Use [GeneratedMessageGenericExtensions.rebuild] instead. '
      'Will be removed in next major version')
  AdoptLegacyRoutingPolicyAuthorityRequest copyWith(
          void Function(AdoptLegacyRoutingPolicyAuthorityRequest) updates) =>
      super.copyWith((message) =>
              updates(message as AdoptLegacyRoutingPolicyAuthorityRequest))
          as AdoptLegacyRoutingPolicyAuthorityRequest;

  $pb.BuilderInfo get info_ => _i;

  @$core.pragma('dart2js:noInline')
  static AdoptLegacyRoutingPolicyAuthorityRequest create() =>
      AdoptLegacyRoutingPolicyAuthorityRequest._();
  AdoptLegacyRoutingPolicyAuthorityRequest createEmptyInstance() => create();
  static $pb.PbList<AdoptLegacyRoutingPolicyAuthorityRequest>
      createRepeated() =>
          $pb.PbList<AdoptLegacyRoutingPolicyAuthorityRequest>();
  @$core.pragma('dart2js:noInline')
  static AdoptLegacyRoutingPolicyAuthorityRequest getDefault() =>
      _defaultInstance ??= $pb.GeneratedMessage.$_defaultFor<
          AdoptLegacyRoutingPolicyAuthorityRequest>(create);
  static AdoptLegacyRoutingPolicyAuthorityRequest? _defaultInstance;

  @$pb.TagNumber(1)
  $0.StateVersion get expectedCatalogStateVersion => $_getN(0);
  @$pb.TagNumber(1)
  set expectedCatalogStateVersion($0.StateVersion v) {
    $_setField(1, v);
  }

  @$pb.TagNumber(1)
  $core.bool hasExpectedCatalogStateVersion() => $_has(0);
  @$pb.TagNumber(1)
  void clearExpectedCatalogStateVersion() => $_clearField(1);
  @$pb.TagNumber(1)
  $0.StateVersion ensureExpectedCatalogStateVersion() => $_ensure(0);

  @$pb.TagNumber(2)
  $core.bool get legacySmartRouting => $_getBF(1);
  @$pb.TagNumber(2)
  set legacySmartRouting($core.bool v) {
    $_setBool(1, v);
  }

  @$pb.TagNumber(2)
  $core.bool hasLegacySmartRouting() => $_has(1);
  @$pb.TagNumber(2)
  void clearLegacySmartRouting() => $_clearField(2);

  @$pb.TagNumber(3)
  $fixnum.Int64 get legacyPreferencesGeneration => $_getI64(2);
  @$pb.TagNumber(3)
  set legacyPreferencesGeneration($fixnum.Int64 v) {
    $_setInt64(2, v);
  }

  @$pb.TagNumber(3)
  $core.bool hasLegacyPreferencesGeneration() => $_has(2);
  @$pb.TagNumber(3)
  void clearLegacyPreferencesGeneration() => $_clearField(3);

  @$pb.TagNumber(4)
  HostStateVersion get legacyHostStateVersion => $_getN(3);
  @$pb.TagNumber(4)
  set legacyHostStateVersion(HostStateVersion v) {
    $_setField(4, v);
  }

  @$pb.TagNumber(4)
  $core.bool hasLegacyHostStateVersion() => $_has(3);
  @$pb.TagNumber(4)
  void clearLegacyHostStateVersion() => $_clearField(4);
  @$pb.TagNumber(4)
  HostStateVersion ensureLegacyHostStateVersion() => $_ensure(3);
}

class AdoptLegacyRoutingPolicyAuthorityResponse extends $pb.GeneratedMessage {
  factory AdoptLegacyRoutingPolicyAuthorityResponse({
    $0.MutationReceipt? mutation,
    $core.String? adoptionWitnessSha256,
  }) {
    final $result = create();
    if (mutation != null) {
      $result.mutation = mutation;
    }
    if (adoptionWitnessSha256 != null) {
      $result.adoptionWitnessSha256 = adoptionWitnessSha256;
    }
    return $result;
  }
  AdoptLegacyRoutingPolicyAuthorityResponse._() : super();
  factory AdoptLegacyRoutingPolicyAuthorityResponse.fromBuffer(
          $core.List<$core.int> i,
          [$pb.ExtensionRegistry r = $pb.ExtensionRegistry.EMPTY]) =>
      create()..mergeFromBuffer(i, r);
  factory AdoptLegacyRoutingPolicyAuthorityResponse.fromJson($core.String i,
          [$pb.ExtensionRegistry r = $pb.ExtensionRegistry.EMPTY]) =>
      create()..mergeFromJson(i, r);

  static final $pb.BuilderInfo _i = $pb.BuilderInfo(
      _omitMessageNames ? '' : 'AdoptLegacyRoutingPolicyAuthorityResponse',
      package: const $pb.PackageName(_omitMessageNames ? '' : 'netpilot.v1'),
      createEmptyInstance: create)
    ..aOM<$0.MutationReceipt>(1, _omitFieldNames ? '' : 'mutation',
        subBuilder: $0.MutationReceipt.create)
    ..aOS(2, _omitFieldNames ? '' : 'adoptionWitnessSha256')
    ..hasRequiredFields = false;

  @$core.Deprecated('Using this can add significant overhead to your binary. '
      'Use [GeneratedMessageGenericExtensions.deepCopy] instead. '
      'Will be removed in next major version')
  AdoptLegacyRoutingPolicyAuthorityResponse clone() =>
      AdoptLegacyRoutingPolicyAuthorityResponse()..mergeFromMessage(this);
  @$core.Deprecated('Using this can add significant overhead to your binary. '
      'Use [GeneratedMessageGenericExtensions.rebuild] instead. '
      'Will be removed in next major version')
  AdoptLegacyRoutingPolicyAuthorityResponse copyWith(
          void Function(AdoptLegacyRoutingPolicyAuthorityResponse) updates) =>
      super.copyWith((message) =>
              updates(message as AdoptLegacyRoutingPolicyAuthorityResponse))
          as AdoptLegacyRoutingPolicyAuthorityResponse;

  $pb.BuilderInfo get info_ => _i;

  @$core.pragma('dart2js:noInline')
  static AdoptLegacyRoutingPolicyAuthorityResponse create() =>
      AdoptLegacyRoutingPolicyAuthorityResponse._();
  AdoptLegacyRoutingPolicyAuthorityResponse createEmptyInstance() => create();
  static $pb.PbList<AdoptLegacyRoutingPolicyAuthorityResponse>
      createRepeated() =>
          $pb.PbList<AdoptLegacyRoutingPolicyAuthorityResponse>();
  @$core.pragma('dart2js:noInline')
  static AdoptLegacyRoutingPolicyAuthorityResponse getDefault() =>
      _defaultInstance ??= $pb.GeneratedMessage.$_defaultFor<
          AdoptLegacyRoutingPolicyAuthorityResponse>(create);
  static AdoptLegacyRoutingPolicyAuthorityResponse? _defaultInstance;

  @$pb.TagNumber(1)
  $0.MutationReceipt get mutation => $_getN(0);
  @$pb.TagNumber(1)
  set mutation($0.MutationReceipt v) {
    $_setField(1, v);
  }

  @$pb.TagNumber(1)
  $core.bool hasMutation() => $_has(0);
  @$pb.TagNumber(1)
  void clearMutation() => $_clearField(1);
  @$pb.TagNumber(1)
  $0.MutationReceipt ensureMutation() => $_ensure(0);

  @$pb.TagNumber(2)
  $core.String get adoptionWitnessSha256 => $_getSZ(1);
  @$pb.TagNumber(2)
  set adoptionWitnessSha256($core.String v) {
    $_setString(1, v);
  }

  @$pb.TagNumber(2)
  $core.bool hasAdoptionWitnessSha256() => $_has(1);
  @$pb.TagNumber(2)
  void clearAdoptionWitnessSha256() => $_clearField(2);
}

/// RuleOverlayCommand excludes server-owned rule identity and timestamps. A
/// create receives its deterministic identity from MutationRef.logical_id.
class RuleOverlayCommand extends $pb.GeneratedMessage {
  factory RuleOverlayCommand({
    $core.String? name,
    $core.bool? enabled,
    RuntimeMatchKind? kind,
    $core.String? value,
    $core.Iterable<PathRef>? candidatePaths,
    RuntimeStrategy? strategy,
    $fixnum.Int64? cacheTtlSeconds,
    PathRef? fixedPath,
  }) {
    final $result = create();
    if (name != null) {
      $result.name = name;
    }
    if (enabled != null) {
      $result.enabled = enabled;
    }
    if (kind != null) {
      $result.kind = kind;
    }
    if (value != null) {
      $result.value = value;
    }
    if (candidatePaths != null) {
      $result.candidatePaths.addAll(candidatePaths);
    }
    if (strategy != null) {
      $result.strategy = strategy;
    }
    if (cacheTtlSeconds != null) {
      $result.cacheTtlSeconds = cacheTtlSeconds;
    }
    if (fixedPath != null) {
      $result.fixedPath = fixedPath;
    }
    return $result;
  }
  RuleOverlayCommand._() : super();
  factory RuleOverlayCommand.fromBuffer($core.List<$core.int> i,
          [$pb.ExtensionRegistry r = $pb.ExtensionRegistry.EMPTY]) =>
      create()..mergeFromBuffer(i, r);
  factory RuleOverlayCommand.fromJson($core.String i,
          [$pb.ExtensionRegistry r = $pb.ExtensionRegistry.EMPTY]) =>
      create()..mergeFromJson(i, r);

  static final $pb.BuilderInfo _i = $pb.BuilderInfo(
      _omitMessageNames ? '' : 'RuleOverlayCommand',
      package: const $pb.PackageName(_omitMessageNames ? '' : 'netpilot.v1'),
      createEmptyInstance: create)
    ..aOS(1, _omitFieldNames ? '' : 'name')
    ..aOB(2, _omitFieldNames ? '' : 'enabled')
    ..e<RuntimeMatchKind>(3, _omitFieldNames ? '' : 'kind', $pb.PbFieldType.OE,
        defaultOrMaker: RuntimeMatchKind.RUNTIME_MATCH_KIND_UNSPECIFIED,
        valueOf: RuntimeMatchKind.valueOf,
        enumValues: RuntimeMatchKind.values)
    ..aOS(4, _omitFieldNames ? '' : 'value')
    ..pc<PathRef>(
        5, _omitFieldNames ? '' : 'candidatePaths', $pb.PbFieldType.PM,
        subBuilder: PathRef.create)
    ..e<RuntimeStrategy>(
        6, _omitFieldNames ? '' : 'strategy', $pb.PbFieldType.OE,
        defaultOrMaker: RuntimeStrategy.RUNTIME_STRATEGY_UNSPECIFIED,
        valueOf: RuntimeStrategy.valueOf,
        enumValues: RuntimeStrategy.values)
    ..a<$fixnum.Int64>(
        7, _omitFieldNames ? '' : 'cacheTtlSeconds', $pb.PbFieldType.OU6,
        defaultOrMaker: $fixnum.Int64.ZERO)
    ..aOM<PathRef>(8, _omitFieldNames ? '' : 'fixedPath',
        subBuilder: PathRef.create)
    ..hasRequiredFields = false;

  @$core.Deprecated('Using this can add significant overhead to your binary. '
      'Use [GeneratedMessageGenericExtensions.deepCopy] instead. '
      'Will be removed in next major version')
  RuleOverlayCommand clone() => RuleOverlayCommand()..mergeFromMessage(this);
  @$core.Deprecated('Using this can add significant overhead to your binary. '
      'Use [GeneratedMessageGenericExtensions.rebuild] instead. '
      'Will be removed in next major version')
  RuleOverlayCommand copyWith(void Function(RuleOverlayCommand) updates) =>
      super.copyWith((message) => updates(message as RuleOverlayCommand))
          as RuleOverlayCommand;

  $pb.BuilderInfo get info_ => _i;

  @$core.pragma('dart2js:noInline')
  static RuleOverlayCommand create() => RuleOverlayCommand._();
  RuleOverlayCommand createEmptyInstance() => create();
  static $pb.PbList<RuleOverlayCommand> createRepeated() =>
      $pb.PbList<RuleOverlayCommand>();
  @$core.pragma('dart2js:noInline')
  static RuleOverlayCommand getDefault() => _defaultInstance ??=
      $pb.GeneratedMessage.$_defaultFor<RuleOverlayCommand>(create);
  static RuleOverlayCommand? _defaultInstance;

  @$pb.TagNumber(1)
  $core.String get name => $_getSZ(0);
  @$pb.TagNumber(1)
  set name($core.String v) {
    $_setString(0, v);
  }

  @$pb.TagNumber(1)
  $core.bool hasName() => $_has(0);
  @$pb.TagNumber(1)
  void clearName() => $_clearField(1);

  @$pb.TagNumber(2)
  $core.bool get enabled => $_getBF(1);
  @$pb.TagNumber(2)
  set enabled($core.bool v) {
    $_setBool(1, v);
  }

  @$pb.TagNumber(2)
  $core.bool hasEnabled() => $_has(1);
  @$pb.TagNumber(2)
  void clearEnabled() => $_clearField(2);

  @$pb.TagNumber(3)
  RuntimeMatchKind get kind => $_getN(2);
  @$pb.TagNumber(3)
  set kind(RuntimeMatchKind v) {
    $_setField(3, v);
  }

  @$pb.TagNumber(3)
  $core.bool hasKind() => $_has(2);
  @$pb.TagNumber(3)
  void clearKind() => $_clearField(3);

  @$pb.TagNumber(4)
  $core.String get value => $_getSZ(3);
  @$pb.TagNumber(4)
  set value($core.String v) {
    $_setString(3, v);
  }

  @$pb.TagNumber(4)
  $core.bool hasValue() => $_has(3);
  @$pb.TagNumber(4)
  void clearValue() => $_clearField(4);

  @$pb.TagNumber(5)
  $pb.PbList<PathRef> get candidatePaths => $_getList(4);

  @$pb.TagNumber(6)
  RuntimeStrategy get strategy => $_getN(5);
  @$pb.TagNumber(6)
  set strategy(RuntimeStrategy v) {
    $_setField(6, v);
  }

  @$pb.TagNumber(6)
  $core.bool hasStrategy() => $_has(5);
  @$pb.TagNumber(6)
  void clearStrategy() => $_clearField(6);

  @$pb.TagNumber(7)
  $fixnum.Int64 get cacheTtlSeconds => $_getI64(6);
  @$pb.TagNumber(7)
  set cacheTtlSeconds($fixnum.Int64 v) {
    $_setInt64(6, v);
  }

  @$pb.TagNumber(7)
  $core.bool hasCacheTtlSeconds() => $_has(6);
  @$pb.TagNumber(7)
  void clearCacheTtlSeconds() => $_clearField(7);

  @$pb.TagNumber(8)
  PathRef get fixedPath => $_getN(7);
  @$pb.TagNumber(8)
  set fixedPath(PathRef v) {
    $_setField(8, v);
  }

  @$pb.TagNumber(8)
  $core.bool hasFixedPath() => $_has(7);
  @$pb.TagNumber(8)
  void clearFixedPath() => $_clearField(8);
  @$pb.TagNumber(8)
  PathRef ensureFixedPath() => $_ensure(7);
}

class UpdateRuleOverlayCommand extends $pb.GeneratedMessage {
  factory UpdateRuleOverlayCommand({
    $core.String? ruleId,
    RuleOverlayCommand? rule,
  }) {
    final $result = create();
    if (ruleId != null) {
      $result.ruleId = ruleId;
    }
    if (rule != null) {
      $result.rule = rule;
    }
    return $result;
  }
  UpdateRuleOverlayCommand._() : super();
  factory UpdateRuleOverlayCommand.fromBuffer($core.List<$core.int> i,
          [$pb.ExtensionRegistry r = $pb.ExtensionRegistry.EMPTY]) =>
      create()..mergeFromBuffer(i, r);
  factory UpdateRuleOverlayCommand.fromJson($core.String i,
          [$pb.ExtensionRegistry r = $pb.ExtensionRegistry.EMPTY]) =>
      create()..mergeFromJson(i, r);

  static final $pb.BuilderInfo _i = $pb.BuilderInfo(
      _omitMessageNames ? '' : 'UpdateRuleOverlayCommand',
      package: const $pb.PackageName(_omitMessageNames ? '' : 'netpilot.v1'),
      createEmptyInstance: create)
    ..aOS(1, _omitFieldNames ? '' : 'ruleId')
    ..aOM<RuleOverlayCommand>(2, _omitFieldNames ? '' : 'rule',
        subBuilder: RuleOverlayCommand.create)
    ..hasRequiredFields = false;

  @$core.Deprecated('Using this can add significant overhead to your binary. '
      'Use [GeneratedMessageGenericExtensions.deepCopy] instead. '
      'Will be removed in next major version')
  UpdateRuleOverlayCommand clone() =>
      UpdateRuleOverlayCommand()..mergeFromMessage(this);
  @$core.Deprecated('Using this can add significant overhead to your binary. '
      'Use [GeneratedMessageGenericExtensions.rebuild] instead. '
      'Will be removed in next major version')
  UpdateRuleOverlayCommand copyWith(
          void Function(UpdateRuleOverlayCommand) updates) =>
      super.copyWith((message) => updates(message as UpdateRuleOverlayCommand))
          as UpdateRuleOverlayCommand;

  $pb.BuilderInfo get info_ => _i;

  @$core.pragma('dart2js:noInline')
  static UpdateRuleOverlayCommand create() => UpdateRuleOverlayCommand._();
  UpdateRuleOverlayCommand createEmptyInstance() => create();
  static $pb.PbList<UpdateRuleOverlayCommand> createRepeated() =>
      $pb.PbList<UpdateRuleOverlayCommand>();
  @$core.pragma('dart2js:noInline')
  static UpdateRuleOverlayCommand getDefault() => _defaultInstance ??=
      $pb.GeneratedMessage.$_defaultFor<UpdateRuleOverlayCommand>(create);
  static UpdateRuleOverlayCommand? _defaultInstance;

  @$pb.TagNumber(1)
  $core.String get ruleId => $_getSZ(0);
  @$pb.TagNumber(1)
  set ruleId($core.String v) {
    $_setString(0, v);
  }

  @$pb.TagNumber(1)
  $core.bool hasRuleId() => $_has(0);
  @$pb.TagNumber(1)
  void clearRuleId() => $_clearField(1);

  @$pb.TagNumber(2)
  RuleOverlayCommand get rule => $_getN(1);
  @$pb.TagNumber(2)
  set rule(RuleOverlayCommand v) {
    $_setField(2, v);
  }

  @$pb.TagNumber(2)
  $core.bool hasRule() => $_has(1);
  @$pb.TagNumber(2)
  void clearRule() => $_clearField(2);
  @$pb.TagNumber(2)
  RuleOverlayCommand ensureRule() => $_ensure(1);
}

enum UpsertRuleOverlayRequest_Action { create_2, update, notSet }

class UpsertRuleOverlayRequest extends $pb.GeneratedMessage {
  factory UpsertRuleOverlayRequest({
    $core.String? profileId,
    RuleOverlayCommand? create_2,
    UpdateRuleOverlayCommand? update,
  }) {
    final $result = create();
    if (profileId != null) {
      $result.profileId = profileId;
    }
    if (create_2 != null) {
      $result.create_2 = create_2;
    }
    if (update != null) {
      $result.update = update;
    }
    return $result;
  }
  UpsertRuleOverlayRequest._() : super();
  factory UpsertRuleOverlayRequest.fromBuffer($core.List<$core.int> i,
          [$pb.ExtensionRegistry r = $pb.ExtensionRegistry.EMPTY]) =>
      create()..mergeFromBuffer(i, r);
  factory UpsertRuleOverlayRequest.fromJson($core.String i,
          [$pb.ExtensionRegistry r = $pb.ExtensionRegistry.EMPTY]) =>
      create()..mergeFromJson(i, r);

  static const $core.Map<$core.int, UpsertRuleOverlayRequest_Action>
      _UpsertRuleOverlayRequest_ActionByTag = {
    2: UpsertRuleOverlayRequest_Action.create_2,
    3: UpsertRuleOverlayRequest_Action.update,
    0: UpsertRuleOverlayRequest_Action.notSet
  };
  static final $pb.BuilderInfo _i = $pb.BuilderInfo(
      _omitMessageNames ? '' : 'UpsertRuleOverlayRequest',
      package: const $pb.PackageName(_omitMessageNames ? '' : 'netpilot.v1'),
      createEmptyInstance: create)
    ..oo(0, [2, 3])
    ..aOS(1, _omitFieldNames ? '' : 'profileId')
    ..aOM<RuleOverlayCommand>(2, _omitFieldNames ? '' : 'create',
        subBuilder: RuleOverlayCommand.create)
    ..aOM<UpdateRuleOverlayCommand>(3, _omitFieldNames ? '' : 'update',
        subBuilder: UpdateRuleOverlayCommand.create)
    ..hasRequiredFields = false;

  @$core.Deprecated('Using this can add significant overhead to your binary. '
      'Use [GeneratedMessageGenericExtensions.deepCopy] instead. '
      'Will be removed in next major version')
  UpsertRuleOverlayRequest clone() =>
      UpsertRuleOverlayRequest()..mergeFromMessage(this);
  @$core.Deprecated('Using this can add significant overhead to your binary. '
      'Use [GeneratedMessageGenericExtensions.rebuild] instead. '
      'Will be removed in next major version')
  UpsertRuleOverlayRequest copyWith(
          void Function(UpsertRuleOverlayRequest) updates) =>
      super.copyWith((message) => updates(message as UpsertRuleOverlayRequest))
          as UpsertRuleOverlayRequest;

  $pb.BuilderInfo get info_ => _i;

  @$core.pragma('dart2js:noInline')
  static UpsertRuleOverlayRequest create() => UpsertRuleOverlayRequest._();
  UpsertRuleOverlayRequest createEmptyInstance() => create();
  static $pb.PbList<UpsertRuleOverlayRequest> createRepeated() =>
      $pb.PbList<UpsertRuleOverlayRequest>();
  @$core.pragma('dart2js:noInline')
  static UpsertRuleOverlayRequest getDefault() => _defaultInstance ??=
      $pb.GeneratedMessage.$_defaultFor<UpsertRuleOverlayRequest>(create);
  static UpsertRuleOverlayRequest? _defaultInstance;

  UpsertRuleOverlayRequest_Action whichAction() =>
      _UpsertRuleOverlayRequest_ActionByTag[$_whichOneof(0)]!;
  void clearAction() => $_clearField($_whichOneof(0));

  @$pb.TagNumber(1)
  $core.String get profileId => $_getSZ(0);
  @$pb.TagNumber(1)
  set profileId($core.String v) {
    $_setString(0, v);
  }

  @$pb.TagNumber(1)
  $core.bool hasProfileId() => $_has(0);
  @$pb.TagNumber(1)
  void clearProfileId() => $_clearField(1);

  @$pb.TagNumber(2)
  RuleOverlayCommand get create_2 => $_getN(1);
  @$pb.TagNumber(2)
  set create_2(RuleOverlayCommand v) {
    $_setField(2, v);
  }

  @$pb.TagNumber(2)
  $core.bool hasCreate_2() => $_has(1);
  @$pb.TagNumber(2)
  void clearCreate_2() => $_clearField(2);
  @$pb.TagNumber(2)
  RuleOverlayCommand ensureCreate_2() => $_ensure(1);

  @$pb.TagNumber(3)
  UpdateRuleOverlayCommand get update => $_getN(2);
  @$pb.TagNumber(3)
  set update(UpdateRuleOverlayCommand v) {
    $_setField(3, v);
  }

  @$pb.TagNumber(3)
  $core.bool hasUpdate() => $_has(2);
  @$pb.TagNumber(3)
  void clearUpdate() => $_clearField(3);
  @$pb.TagNumber(3)
  UpdateRuleOverlayCommand ensureUpdate() => $_ensure(2);
}

class DeleteRuleOverlayRequest extends $pb.GeneratedMessage {
  factory DeleteRuleOverlayRequest({
    $core.String? profileId,
    $core.String? ruleId,
  }) {
    final $result = create();
    if (profileId != null) {
      $result.profileId = profileId;
    }
    if (ruleId != null) {
      $result.ruleId = ruleId;
    }
    return $result;
  }
  DeleteRuleOverlayRequest._() : super();
  factory DeleteRuleOverlayRequest.fromBuffer($core.List<$core.int> i,
          [$pb.ExtensionRegistry r = $pb.ExtensionRegistry.EMPTY]) =>
      create()..mergeFromBuffer(i, r);
  factory DeleteRuleOverlayRequest.fromJson($core.String i,
          [$pb.ExtensionRegistry r = $pb.ExtensionRegistry.EMPTY]) =>
      create()..mergeFromJson(i, r);

  static final $pb.BuilderInfo _i = $pb.BuilderInfo(
      _omitMessageNames ? '' : 'DeleteRuleOverlayRequest',
      package: const $pb.PackageName(_omitMessageNames ? '' : 'netpilot.v1'),
      createEmptyInstance: create)
    ..aOS(1, _omitFieldNames ? '' : 'profileId')
    ..aOS(2, _omitFieldNames ? '' : 'ruleId')
    ..hasRequiredFields = false;

  @$core.Deprecated('Using this can add significant overhead to your binary. '
      'Use [GeneratedMessageGenericExtensions.deepCopy] instead. '
      'Will be removed in next major version')
  DeleteRuleOverlayRequest clone() =>
      DeleteRuleOverlayRequest()..mergeFromMessage(this);
  @$core.Deprecated('Using this can add significant overhead to your binary. '
      'Use [GeneratedMessageGenericExtensions.rebuild] instead. '
      'Will be removed in next major version')
  DeleteRuleOverlayRequest copyWith(
          void Function(DeleteRuleOverlayRequest) updates) =>
      super.copyWith((message) => updates(message as DeleteRuleOverlayRequest))
          as DeleteRuleOverlayRequest;

  $pb.BuilderInfo get info_ => _i;

  @$core.pragma('dart2js:noInline')
  static DeleteRuleOverlayRequest create() => DeleteRuleOverlayRequest._();
  DeleteRuleOverlayRequest createEmptyInstance() => create();
  static $pb.PbList<DeleteRuleOverlayRequest> createRepeated() =>
      $pb.PbList<DeleteRuleOverlayRequest>();
  @$core.pragma('dart2js:noInline')
  static DeleteRuleOverlayRequest getDefault() => _defaultInstance ??=
      $pb.GeneratedMessage.$_defaultFor<DeleteRuleOverlayRequest>(create);
  static DeleteRuleOverlayRequest? _defaultInstance;

  @$pb.TagNumber(1)
  $core.String get profileId => $_getSZ(0);
  @$pb.TagNumber(1)
  set profileId($core.String v) {
    $_setString(0, v);
  }

  @$pb.TagNumber(1)
  $core.bool hasProfileId() => $_has(0);
  @$pb.TagNumber(1)
  void clearProfileId() => $_clearField(1);

  @$pb.TagNumber(2)
  $core.String get ruleId => $_getSZ(1);
  @$pb.TagNumber(2)
  set ruleId($core.String v) {
    $_setString(1, v);
  }

  @$pb.TagNumber(2)
  $core.bool hasRuleId() => $_has(1);
  @$pb.TagNumber(2)
  void clearRuleId() => $_clearField(2);
}

/// ClearAllDecisionCache is deliberately empty: its presence is the explicit
/// destructive all-scope selector. An omitted scope must be rejected.
class ClearAllDecisionCache extends $pb.GeneratedMessage {
  factory ClearAllDecisionCache() => create();
  ClearAllDecisionCache._() : super();
  factory ClearAllDecisionCache.fromBuffer($core.List<$core.int> i,
          [$pb.ExtensionRegistry r = $pb.ExtensionRegistry.EMPTY]) =>
      create()..mergeFromBuffer(i, r);
  factory ClearAllDecisionCache.fromJson($core.String i,
          [$pb.ExtensionRegistry r = $pb.ExtensionRegistry.EMPTY]) =>
      create()..mergeFromJson(i, r);

  static final $pb.BuilderInfo _i = $pb.BuilderInfo(
      _omitMessageNames ? '' : 'ClearAllDecisionCache',
      package: const $pb.PackageName(_omitMessageNames ? '' : 'netpilot.v1'),
      createEmptyInstance: create)
    ..hasRequiredFields = false;

  @$core.Deprecated('Using this can add significant overhead to your binary. '
      'Use [GeneratedMessageGenericExtensions.deepCopy] instead. '
      'Will be removed in next major version')
  ClearAllDecisionCache clone() =>
      ClearAllDecisionCache()..mergeFromMessage(this);
  @$core.Deprecated('Using this can add significant overhead to your binary. '
      'Use [GeneratedMessageGenericExtensions.rebuild] instead. '
      'Will be removed in next major version')
  ClearAllDecisionCache copyWith(
          void Function(ClearAllDecisionCache) updates) =>
      super.copyWith((message) => updates(message as ClearAllDecisionCache))
          as ClearAllDecisionCache;

  $pb.BuilderInfo get info_ => _i;

  @$core.pragma('dart2js:noInline')
  static ClearAllDecisionCache create() => ClearAllDecisionCache._();
  ClearAllDecisionCache createEmptyInstance() => create();
  static $pb.PbList<ClearAllDecisionCache> createRepeated() =>
      $pb.PbList<ClearAllDecisionCache>();
  @$core.pragma('dart2js:noInline')
  static ClearAllDecisionCache getDefault() => _defaultInstance ??=
      $pb.GeneratedMessage.$_defaultFor<ClearAllDecisionCache>(create);
  static ClearAllDecisionCache? _defaultInstance;
}

class DecisionCacheMatch extends $pb.GeneratedMessage {
  factory DecisionCacheMatch({
    RuntimeMatchKind? matchKind,
    $core.String? matchValue,
  }) {
    final $result = create();
    if (matchKind != null) {
      $result.matchKind = matchKind;
    }
    if (matchValue != null) {
      $result.matchValue = matchValue;
    }
    return $result;
  }
  DecisionCacheMatch._() : super();
  factory DecisionCacheMatch.fromBuffer($core.List<$core.int> i,
          [$pb.ExtensionRegistry r = $pb.ExtensionRegistry.EMPTY]) =>
      create()..mergeFromBuffer(i, r);
  factory DecisionCacheMatch.fromJson($core.String i,
          [$pb.ExtensionRegistry r = $pb.ExtensionRegistry.EMPTY]) =>
      create()..mergeFromJson(i, r);

  static final $pb.BuilderInfo _i = $pb.BuilderInfo(
      _omitMessageNames ? '' : 'DecisionCacheMatch',
      package: const $pb.PackageName(_omitMessageNames ? '' : 'netpilot.v1'),
      createEmptyInstance: create)
    ..e<RuntimeMatchKind>(
        1, _omitFieldNames ? '' : 'matchKind', $pb.PbFieldType.OE,
        defaultOrMaker: RuntimeMatchKind.RUNTIME_MATCH_KIND_UNSPECIFIED,
        valueOf: RuntimeMatchKind.valueOf,
        enumValues: RuntimeMatchKind.values)
    ..aOS(2, _omitFieldNames ? '' : 'matchValue')
    ..hasRequiredFields = false;

  @$core.Deprecated('Using this can add significant overhead to your binary. '
      'Use [GeneratedMessageGenericExtensions.deepCopy] instead. '
      'Will be removed in next major version')
  DecisionCacheMatch clone() => DecisionCacheMatch()..mergeFromMessage(this);
  @$core.Deprecated('Using this can add significant overhead to your binary. '
      'Use [GeneratedMessageGenericExtensions.rebuild] instead. '
      'Will be removed in next major version')
  DecisionCacheMatch copyWith(void Function(DecisionCacheMatch) updates) =>
      super.copyWith((message) => updates(message as DecisionCacheMatch))
          as DecisionCacheMatch;

  $pb.BuilderInfo get info_ => _i;

  @$core.pragma('dart2js:noInline')
  static DecisionCacheMatch create() => DecisionCacheMatch._();
  DecisionCacheMatch createEmptyInstance() => create();
  static $pb.PbList<DecisionCacheMatch> createRepeated() =>
      $pb.PbList<DecisionCacheMatch>();
  @$core.pragma('dart2js:noInline')
  static DecisionCacheMatch getDefault() => _defaultInstance ??=
      $pb.GeneratedMessage.$_defaultFor<DecisionCacheMatch>(create);
  static DecisionCacheMatch? _defaultInstance;

  @$pb.TagNumber(1)
  RuntimeMatchKind get matchKind => $_getN(0);
  @$pb.TagNumber(1)
  set matchKind(RuntimeMatchKind v) {
    $_setField(1, v);
  }

  @$pb.TagNumber(1)
  $core.bool hasMatchKind() => $_has(0);
  @$pb.TagNumber(1)
  void clearMatchKind() => $_clearField(1);

  @$pb.TagNumber(2)
  $core.String get matchValue => $_getSZ(1);
  @$pb.TagNumber(2)
  set matchValue($core.String v) {
    $_setString(1, v);
  }

  @$pb.TagNumber(2)
  $core.bool hasMatchValue() => $_has(1);
  @$pb.TagNumber(2)
  void clearMatchValue() => $_clearField(2);
}

enum ClearDecisionCacheRequest_Scope { all, match, notSet }

class ClearDecisionCacheRequest extends $pb.GeneratedMessage {
  factory ClearDecisionCacheRequest({
    $core.String? profileId,
    ClearAllDecisionCache? all,
    DecisionCacheMatch? match,
  }) {
    final $result = create();
    if (profileId != null) {
      $result.profileId = profileId;
    }
    if (all != null) {
      $result.all = all;
    }
    if (match != null) {
      $result.match = match;
    }
    return $result;
  }
  ClearDecisionCacheRequest._() : super();
  factory ClearDecisionCacheRequest.fromBuffer($core.List<$core.int> i,
          [$pb.ExtensionRegistry r = $pb.ExtensionRegistry.EMPTY]) =>
      create()..mergeFromBuffer(i, r);
  factory ClearDecisionCacheRequest.fromJson($core.String i,
          [$pb.ExtensionRegistry r = $pb.ExtensionRegistry.EMPTY]) =>
      create()..mergeFromJson(i, r);

  static const $core.Map<$core.int, ClearDecisionCacheRequest_Scope>
      _ClearDecisionCacheRequest_ScopeByTag = {
    2: ClearDecisionCacheRequest_Scope.all,
    3: ClearDecisionCacheRequest_Scope.match,
    0: ClearDecisionCacheRequest_Scope.notSet
  };
  static final $pb.BuilderInfo _i = $pb.BuilderInfo(
      _omitMessageNames ? '' : 'ClearDecisionCacheRequest',
      package: const $pb.PackageName(_omitMessageNames ? '' : 'netpilot.v1'),
      createEmptyInstance: create)
    ..oo(0, [2, 3])
    ..aOS(1, _omitFieldNames ? '' : 'profileId')
    ..aOM<ClearAllDecisionCache>(2, _omitFieldNames ? '' : 'all',
        subBuilder: ClearAllDecisionCache.create)
    ..aOM<DecisionCacheMatch>(3, _omitFieldNames ? '' : 'match',
        subBuilder: DecisionCacheMatch.create)
    ..hasRequiredFields = false;

  @$core.Deprecated('Using this can add significant overhead to your binary. '
      'Use [GeneratedMessageGenericExtensions.deepCopy] instead. '
      'Will be removed in next major version')
  ClearDecisionCacheRequest clone() =>
      ClearDecisionCacheRequest()..mergeFromMessage(this);
  @$core.Deprecated('Using this can add significant overhead to your binary. '
      'Use [GeneratedMessageGenericExtensions.rebuild] instead. '
      'Will be removed in next major version')
  ClearDecisionCacheRequest copyWith(
          void Function(ClearDecisionCacheRequest) updates) =>
      super.copyWith((message) => updates(message as ClearDecisionCacheRequest))
          as ClearDecisionCacheRequest;

  $pb.BuilderInfo get info_ => _i;

  @$core.pragma('dart2js:noInline')
  static ClearDecisionCacheRequest create() => ClearDecisionCacheRequest._();
  ClearDecisionCacheRequest createEmptyInstance() => create();
  static $pb.PbList<ClearDecisionCacheRequest> createRepeated() =>
      $pb.PbList<ClearDecisionCacheRequest>();
  @$core.pragma('dart2js:noInline')
  static ClearDecisionCacheRequest getDefault() => _defaultInstance ??=
      $pb.GeneratedMessage.$_defaultFor<ClearDecisionCacheRequest>(create);
  static ClearDecisionCacheRequest? _defaultInstance;

  ClearDecisionCacheRequest_Scope whichScope() =>
      _ClearDecisionCacheRequest_ScopeByTag[$_whichOneof(0)]!;
  void clearScope() => $_clearField($_whichOneof(0));

  @$pb.TagNumber(1)
  $core.String get profileId => $_getSZ(0);
  @$pb.TagNumber(1)
  set profileId($core.String v) {
    $_setString(0, v);
  }

  @$pb.TagNumber(1)
  $core.bool hasProfileId() => $_has(0);
  @$pb.TagNumber(1)
  void clearProfileId() => $_clearField(1);

  @$pb.TagNumber(2)
  ClearAllDecisionCache get all => $_getN(1);
  @$pb.TagNumber(2)
  set all(ClearAllDecisionCache v) {
    $_setField(2, v);
  }

  @$pb.TagNumber(2)
  $core.bool hasAll() => $_has(1);
  @$pb.TagNumber(2)
  void clearAll() => $_clearField(2);
  @$pb.TagNumber(2)
  ClearAllDecisionCache ensureAll() => $_ensure(1);

  @$pb.TagNumber(3)
  DecisionCacheMatch get match => $_getN(2);
  @$pb.TagNumber(3)
  set match(DecisionCacheMatch v) {
    $_setField(3, v);
  }

  @$pb.TagNumber(3)
  $core.bool hasMatch() => $_has(2);
  @$pb.TagNumber(3)
  void clearMatch() => $_clearField(3);
  @$pb.TagNumber(3)
  DecisionCacheMatch ensureMatch() => $_ensure(2);
}

/// Core owns rollback snapshots. Callers select a recorded change instead of
/// sending cache or metric data that could be stale or injected.
class RestoreDecisionCacheRequest extends $pb.GeneratedMessage {
  factory RestoreDecisionCacheRequest({
    $core.String? profileId,
    $core.String? runtimeChangeId,
  }) {
    final $result = create();
    if (profileId != null) {
      $result.profileId = profileId;
    }
    if (runtimeChangeId != null) {
      $result.runtimeChangeId = runtimeChangeId;
    }
    return $result;
  }
  RestoreDecisionCacheRequest._() : super();
  factory RestoreDecisionCacheRequest.fromBuffer($core.List<$core.int> i,
          [$pb.ExtensionRegistry r = $pb.ExtensionRegistry.EMPTY]) =>
      create()..mergeFromBuffer(i, r);
  factory RestoreDecisionCacheRequest.fromJson($core.String i,
          [$pb.ExtensionRegistry r = $pb.ExtensionRegistry.EMPTY]) =>
      create()..mergeFromJson(i, r);

  static final $pb.BuilderInfo _i = $pb.BuilderInfo(
      _omitMessageNames ? '' : 'RestoreDecisionCacheRequest',
      package: const $pb.PackageName(_omitMessageNames ? '' : 'netpilot.v1'),
      createEmptyInstance: create)
    ..aOS(1, _omitFieldNames ? '' : 'profileId')
    ..aOS(2, _omitFieldNames ? '' : 'runtimeChangeId')
    ..hasRequiredFields = false;

  @$core.Deprecated('Using this can add significant overhead to your binary. '
      'Use [GeneratedMessageGenericExtensions.deepCopy] instead. '
      'Will be removed in next major version')
  RestoreDecisionCacheRequest clone() =>
      RestoreDecisionCacheRequest()..mergeFromMessage(this);
  @$core.Deprecated('Using this can add significant overhead to your binary. '
      'Use [GeneratedMessageGenericExtensions.rebuild] instead. '
      'Will be removed in next major version')
  RestoreDecisionCacheRequest copyWith(
          void Function(RestoreDecisionCacheRequest) updates) =>
      super.copyWith(
              (message) => updates(message as RestoreDecisionCacheRequest))
          as RestoreDecisionCacheRequest;

  $pb.BuilderInfo get info_ => _i;

  @$core.pragma('dart2js:noInline')
  static RestoreDecisionCacheRequest create() =>
      RestoreDecisionCacheRequest._();
  RestoreDecisionCacheRequest createEmptyInstance() => create();
  static $pb.PbList<RestoreDecisionCacheRequest> createRepeated() =>
      $pb.PbList<RestoreDecisionCacheRequest>();
  @$core.pragma('dart2js:noInline')
  static RestoreDecisionCacheRequest getDefault() => _defaultInstance ??=
      $pb.GeneratedMessage.$_defaultFor<RestoreDecisionCacheRequest>(create);
  static RestoreDecisionCacheRequest? _defaultInstance;

  @$pb.TagNumber(1)
  $core.String get profileId => $_getSZ(0);
  @$pb.TagNumber(1)
  set profileId($core.String v) {
    $_setString(0, v);
  }

  @$pb.TagNumber(1)
  $core.bool hasProfileId() => $_has(0);
  @$pb.TagNumber(1)
  void clearProfileId() => $_clearField(1);

  @$pb.TagNumber(2)
  $core.String get runtimeChangeId => $_getSZ(1);
  @$pb.TagNumber(2)
  set runtimeChangeId($core.String v) {
    $_setString(1, v);
  }

  @$pb.TagNumber(2)
  $core.bool hasRuntimeChangeId() => $_has(1);
  @$pb.TagNumber(2)
  void clearRuntimeChangeId() => $_clearField(2);
}

class ClearRuntimeDiagnosticsRequest extends $pb.GeneratedMessage {
  factory ClearRuntimeDiagnosticsRequest({
    $core.String? profileId,
  }) {
    final $result = create();
    if (profileId != null) {
      $result.profileId = profileId;
    }
    return $result;
  }
  ClearRuntimeDiagnosticsRequest._() : super();
  factory ClearRuntimeDiagnosticsRequest.fromBuffer($core.List<$core.int> i,
          [$pb.ExtensionRegistry r = $pb.ExtensionRegistry.EMPTY]) =>
      create()..mergeFromBuffer(i, r);
  factory ClearRuntimeDiagnosticsRequest.fromJson($core.String i,
          [$pb.ExtensionRegistry r = $pb.ExtensionRegistry.EMPTY]) =>
      create()..mergeFromJson(i, r);

  static final $pb.BuilderInfo _i = $pb.BuilderInfo(
      _omitMessageNames ? '' : 'ClearRuntimeDiagnosticsRequest',
      package: const $pb.PackageName(_omitMessageNames ? '' : 'netpilot.v1'),
      createEmptyInstance: create)
    ..aOS(1, _omitFieldNames ? '' : 'profileId')
    ..hasRequiredFields = false;

  @$core.Deprecated('Using this can add significant overhead to your binary. '
      'Use [GeneratedMessageGenericExtensions.deepCopy] instead. '
      'Will be removed in next major version')
  ClearRuntimeDiagnosticsRequest clone() =>
      ClearRuntimeDiagnosticsRequest()..mergeFromMessage(this);
  @$core.Deprecated('Using this can add significant overhead to your binary. '
      'Use [GeneratedMessageGenericExtensions.rebuild] instead. '
      'Will be removed in next major version')
  ClearRuntimeDiagnosticsRequest copyWith(
          void Function(ClearRuntimeDiagnosticsRequest) updates) =>
      super.copyWith(
              (message) => updates(message as ClearRuntimeDiagnosticsRequest))
          as ClearRuntimeDiagnosticsRequest;

  $pb.BuilderInfo get info_ => _i;

  @$core.pragma('dart2js:noInline')
  static ClearRuntimeDiagnosticsRequest create() =>
      ClearRuntimeDiagnosticsRequest._();
  ClearRuntimeDiagnosticsRequest createEmptyInstance() => create();
  static $pb.PbList<ClearRuntimeDiagnosticsRequest> createRepeated() =>
      $pb.PbList<ClearRuntimeDiagnosticsRequest>();
  @$core.pragma('dart2js:noInline')
  static ClearRuntimeDiagnosticsRequest getDefault() => _defaultInstance ??=
      $pb.GeneratedMessage.$_defaultFor<ClearRuntimeDiagnosticsRequest>(create);
  static ClearRuntimeDiagnosticsRequest? _defaultInstance;

  @$pb.TagNumber(1)
  $core.String get profileId => $_getSZ(0);
  @$pb.TagNumber(1)
  set profileId($core.String v) {
    $_setString(0, v);
  }

  @$pb.TagNumber(1)
  $core.bool hasProfileId() => $_has(0);
  @$pb.TagNumber(1)
  void clearProfileId() => $_clearField(1);
}

/// Runtime mutations commit only identity plus a durable receipt. Callers read
/// RuntimeConfig after COMMITTED instead of treating command output as a fresh
/// authoritative snapshot.
class RuntimeMutationResponse extends $pb.GeneratedMessage {
  factory RuntimeMutationResponse({
    $core.String? profileId,
    $0.MutationReceipt? mutation,
  }) {
    final $result = create();
    if (profileId != null) {
      $result.profileId = profileId;
    }
    if (mutation != null) {
      $result.mutation = mutation;
    }
    return $result;
  }
  RuntimeMutationResponse._() : super();
  factory RuntimeMutationResponse.fromBuffer($core.List<$core.int> i,
          [$pb.ExtensionRegistry r = $pb.ExtensionRegistry.EMPTY]) =>
      create()..mergeFromBuffer(i, r);
  factory RuntimeMutationResponse.fromJson($core.String i,
          [$pb.ExtensionRegistry r = $pb.ExtensionRegistry.EMPTY]) =>
      create()..mergeFromJson(i, r);

  static final $pb.BuilderInfo _i = $pb.BuilderInfo(
      _omitMessageNames ? '' : 'RuntimeMutationResponse',
      package: const $pb.PackageName(_omitMessageNames ? '' : 'netpilot.v1'),
      createEmptyInstance: create)
    ..aOS(1, _omitFieldNames ? '' : 'profileId')
    ..aOM<$0.MutationReceipt>(2, _omitFieldNames ? '' : 'mutation',
        subBuilder: $0.MutationReceipt.create)
    ..hasRequiredFields = false;

  @$core.Deprecated('Using this can add significant overhead to your binary. '
      'Use [GeneratedMessageGenericExtensions.deepCopy] instead. '
      'Will be removed in next major version')
  RuntimeMutationResponse clone() =>
      RuntimeMutationResponse()..mergeFromMessage(this);
  @$core.Deprecated('Using this can add significant overhead to your binary. '
      'Use [GeneratedMessageGenericExtensions.rebuild] instead. '
      'Will be removed in next major version')
  RuntimeMutationResponse copyWith(
          void Function(RuntimeMutationResponse) updates) =>
      super.copyWith((message) => updates(message as RuntimeMutationResponse))
          as RuntimeMutationResponse;

  $pb.BuilderInfo get info_ => _i;

  @$core.pragma('dart2js:noInline')
  static RuntimeMutationResponse create() => RuntimeMutationResponse._();
  RuntimeMutationResponse createEmptyInstance() => create();
  static $pb.PbList<RuntimeMutationResponse> createRepeated() =>
      $pb.PbList<RuntimeMutationResponse>();
  @$core.pragma('dart2js:noInline')
  static RuntimeMutationResponse getDefault() => _defaultInstance ??=
      $pb.GeneratedMessage.$_defaultFor<RuntimeMutationResponse>(create);
  static RuntimeMutationResponse? _defaultInstance;

  @$pb.TagNumber(1)
  $core.String get profileId => $_getSZ(0);
  @$pb.TagNumber(1)
  set profileId($core.String v) {
    $_setString(0, v);
  }

  @$pb.TagNumber(1)
  $core.bool hasProfileId() => $_has(0);
  @$pb.TagNumber(1)
  void clearProfileId() => $_clearField(1);

  @$pb.TagNumber(2)
  $0.MutationReceipt get mutation => $_getN(1);
  @$pb.TagNumber(2)
  set mutation($0.MutationReceipt v) {
    $_setField(2, v);
  }

  @$pb.TagNumber(2)
  $core.bool hasMutation() => $_has(1);
  @$pb.TagNumber(2)
  void clearMutation() => $_clearField(2);
  @$pb.TagNumber(2)
  $0.MutationReceipt ensureMutation() => $_ensure(1);
}

/// ReconcileExpiredDecisionCaches is a Core-clocked maintenance transaction,
/// not a caller-authored mutation. It therefore never carries MutationRef and
/// never accepts an evaluation time from the platform Host.
class ReconcileExpiredDecisionCachesRequest extends $pb.GeneratedMessage {
  factory ReconcileExpiredDecisionCachesRequest({
    $core.String? profileId,
  }) {
    final $result = create();
    if (profileId != null) {
      $result.profileId = profileId;
    }
    return $result;
  }
  ReconcileExpiredDecisionCachesRequest._() : super();
  factory ReconcileExpiredDecisionCachesRequest.fromBuffer(
          $core.List<$core.int> i,
          [$pb.ExtensionRegistry r = $pb.ExtensionRegistry.EMPTY]) =>
      create()..mergeFromBuffer(i, r);
  factory ReconcileExpiredDecisionCachesRequest.fromJson($core.String i,
          [$pb.ExtensionRegistry r = $pb.ExtensionRegistry.EMPTY]) =>
      create()..mergeFromJson(i, r);

  static final $pb.BuilderInfo _i = $pb.BuilderInfo(
      _omitMessageNames ? '' : 'ReconcileExpiredDecisionCachesRequest',
      package: const $pb.PackageName(_omitMessageNames ? '' : 'netpilot.v1'),
      createEmptyInstance: create)
    ..aOS(1, _omitFieldNames ? '' : 'profileId')
    ..hasRequiredFields = false;

  @$core.Deprecated('Using this can add significant overhead to your binary. '
      'Use [GeneratedMessageGenericExtensions.deepCopy] instead. '
      'Will be removed in next major version')
  ReconcileExpiredDecisionCachesRequest clone() =>
      ReconcileExpiredDecisionCachesRequest()..mergeFromMessage(this);
  @$core.Deprecated('Using this can add significant overhead to your binary. '
      'Use [GeneratedMessageGenericExtensions.rebuild] instead. '
      'Will be removed in next major version')
  ReconcileExpiredDecisionCachesRequest copyWith(
          void Function(ReconcileExpiredDecisionCachesRequest) updates) =>
      super.copyWith((message) =>
              updates(message as ReconcileExpiredDecisionCachesRequest))
          as ReconcileExpiredDecisionCachesRequest;

  $pb.BuilderInfo get info_ => _i;

  @$core.pragma('dart2js:noInline')
  static ReconcileExpiredDecisionCachesRequest create() =>
      ReconcileExpiredDecisionCachesRequest._();
  ReconcileExpiredDecisionCachesRequest createEmptyInstance() => create();
  static $pb.PbList<ReconcileExpiredDecisionCachesRequest> createRepeated() =>
      $pb.PbList<ReconcileExpiredDecisionCachesRequest>();
  @$core.pragma('dart2js:noInline')
  static ReconcileExpiredDecisionCachesRequest getDefault() =>
      _defaultInstance ??= $pb.GeneratedMessage.$_defaultFor<
          ReconcileExpiredDecisionCachesRequest>(create);
  static ReconcileExpiredDecisionCachesRequest? _defaultInstance;

  @$pb.TagNumber(1)
  $core.String get profileId => $_getSZ(0);
  @$pb.TagNumber(1)
  set profileId($core.String v) {
    $_setString(0, v);
  }

  @$pb.TagNumber(1)
  $core.bool hasProfileId() => $_has(0);
  @$pb.TagNumber(1)
  void clearProfileId() => $_clearField(1);
}

/// state_version always identifies the authoritative Core snapshot after the
/// maintenance attempt. This remains true for a no-op replay after an earlier
/// response was lost. committed_unix_seconds is present exactly when changed is
/// true; next_decision_expiry_unix_seconds is absent when no future deadline is
/// known for the profile.
class ReconcileExpiredDecisionCachesResponse extends $pb.GeneratedMessage {
  factory ReconcileExpiredDecisionCachesResponse({
    $core.String? profileId,
    $core.bool? changed,
    $core.int? expiredDecisionCount,
    $0.StateVersion? stateVersion,
    $fixnum.Int64? committedUnixSeconds,
    $fixnum.Int64? nextDecisionExpiryUnixSeconds,
  }) {
    final $result = create();
    if (profileId != null) {
      $result.profileId = profileId;
    }
    if (changed != null) {
      $result.changed = changed;
    }
    if (expiredDecisionCount != null) {
      $result.expiredDecisionCount = expiredDecisionCount;
    }
    if (stateVersion != null) {
      $result.stateVersion = stateVersion;
    }
    if (committedUnixSeconds != null) {
      $result.committedUnixSeconds = committedUnixSeconds;
    }
    if (nextDecisionExpiryUnixSeconds != null) {
      $result.nextDecisionExpiryUnixSeconds = nextDecisionExpiryUnixSeconds;
    }
    return $result;
  }
  ReconcileExpiredDecisionCachesResponse._() : super();
  factory ReconcileExpiredDecisionCachesResponse.fromBuffer(
          $core.List<$core.int> i,
          [$pb.ExtensionRegistry r = $pb.ExtensionRegistry.EMPTY]) =>
      create()..mergeFromBuffer(i, r);
  factory ReconcileExpiredDecisionCachesResponse.fromJson($core.String i,
          [$pb.ExtensionRegistry r = $pb.ExtensionRegistry.EMPTY]) =>
      create()..mergeFromJson(i, r);

  static final $pb.BuilderInfo _i = $pb.BuilderInfo(
      _omitMessageNames ? '' : 'ReconcileExpiredDecisionCachesResponse',
      package: const $pb.PackageName(_omitMessageNames ? '' : 'netpilot.v1'),
      createEmptyInstance: create)
    ..aOS(1, _omitFieldNames ? '' : 'profileId')
    ..aOB(2, _omitFieldNames ? '' : 'changed')
    ..a<$core.int>(
        3, _omitFieldNames ? '' : 'expiredDecisionCount', $pb.PbFieldType.OU3)
    ..aOM<$0.StateVersion>(4, _omitFieldNames ? '' : 'stateVersion',
        subBuilder: $0.StateVersion.create)
    ..aInt64(5, _omitFieldNames ? '' : 'committedUnixSeconds')
    ..aInt64(6, _omitFieldNames ? '' : 'nextDecisionExpiryUnixSeconds')
    ..hasRequiredFields = false;

  @$core.Deprecated('Using this can add significant overhead to your binary. '
      'Use [GeneratedMessageGenericExtensions.deepCopy] instead. '
      'Will be removed in next major version')
  ReconcileExpiredDecisionCachesResponse clone() =>
      ReconcileExpiredDecisionCachesResponse()..mergeFromMessage(this);
  @$core.Deprecated('Using this can add significant overhead to your binary. '
      'Use [GeneratedMessageGenericExtensions.rebuild] instead. '
      'Will be removed in next major version')
  ReconcileExpiredDecisionCachesResponse copyWith(
          void Function(ReconcileExpiredDecisionCachesResponse) updates) =>
      super.copyWith((message) =>
              updates(message as ReconcileExpiredDecisionCachesResponse))
          as ReconcileExpiredDecisionCachesResponse;

  $pb.BuilderInfo get info_ => _i;

  @$core.pragma('dart2js:noInline')
  static ReconcileExpiredDecisionCachesResponse create() =>
      ReconcileExpiredDecisionCachesResponse._();
  ReconcileExpiredDecisionCachesResponse createEmptyInstance() => create();
  static $pb.PbList<ReconcileExpiredDecisionCachesResponse> createRepeated() =>
      $pb.PbList<ReconcileExpiredDecisionCachesResponse>();
  @$core.pragma('dart2js:noInline')
  static ReconcileExpiredDecisionCachesResponse getDefault() =>
      _defaultInstance ??= $pb.GeneratedMessage.$_defaultFor<
          ReconcileExpiredDecisionCachesResponse>(create);
  static ReconcileExpiredDecisionCachesResponse? _defaultInstance;

  @$pb.TagNumber(1)
  $core.String get profileId => $_getSZ(0);
  @$pb.TagNumber(1)
  set profileId($core.String v) {
    $_setString(0, v);
  }

  @$pb.TagNumber(1)
  $core.bool hasProfileId() => $_has(0);
  @$pb.TagNumber(1)
  void clearProfileId() => $_clearField(1);

  @$pb.TagNumber(2)
  $core.bool get changed => $_getBF(1);
  @$pb.TagNumber(2)
  set changed($core.bool v) {
    $_setBool(1, v);
  }

  @$pb.TagNumber(2)
  $core.bool hasChanged() => $_has(1);
  @$pb.TagNumber(2)
  void clearChanged() => $_clearField(2);

  @$pb.TagNumber(3)
  $core.int get expiredDecisionCount => $_getIZ(2);
  @$pb.TagNumber(3)
  set expiredDecisionCount($core.int v) {
    $_setUnsignedInt32(2, v);
  }

  @$pb.TagNumber(3)
  $core.bool hasExpiredDecisionCount() => $_has(2);
  @$pb.TagNumber(3)
  void clearExpiredDecisionCount() => $_clearField(3);

  @$pb.TagNumber(4)
  $0.StateVersion get stateVersion => $_getN(3);
  @$pb.TagNumber(4)
  set stateVersion($0.StateVersion v) {
    $_setField(4, v);
  }

  @$pb.TagNumber(4)
  $core.bool hasStateVersion() => $_has(3);
  @$pb.TagNumber(4)
  void clearStateVersion() => $_clearField(4);
  @$pb.TagNumber(4)
  $0.StateVersion ensureStateVersion() => $_ensure(3);

  @$pb.TagNumber(5)
  $fixnum.Int64 get committedUnixSeconds => $_getI64(4);
  @$pb.TagNumber(5)
  set committedUnixSeconds($fixnum.Int64 v) {
    $_setInt64(4, v);
  }

  @$pb.TagNumber(5)
  $core.bool hasCommittedUnixSeconds() => $_has(4);
  @$pb.TagNumber(5)
  void clearCommittedUnixSeconds() => $_clearField(5);

  @$pb.TagNumber(6)
  $fixnum.Int64 get nextDecisionExpiryUnixSeconds => $_getI64(5);
  @$pb.TagNumber(6)
  set nextDecisionExpiryUnixSeconds($fixnum.Int64 v) {
    $_setInt64(5, v);
  }

  @$pb.TagNumber(6)
  $core.bool hasNextDecisionExpiryUnixSeconds() => $_has(5);
  @$pb.TagNumber(6)
  void clearNextDecisionExpiryUnixSeconds() => $_clearField(6);
}

class RuntimeMonitorStatus extends $pb.GeneratedMessage {
  factory RuntimeMonitorStatus({
    $fixnum.Int64? eventCount,
    $fixnum.Int64? observationReports,
    $fixnum.Int64? observationsReported,
    $fixnum.Int64? metricReports,
    $fixnum.Int64? metricSamplesReported,
    $fixnum.Int64? successfulMetricSamplesSkipped,
    $fixnum.Int64? skippedEventCount,
    $fixnum.Int64? probeQueued,
    $fixnum.Int64? probeRun,
    $fixnum.Int64? reportFailures,
    $core.String? lastError,
    $fixnum.Int64? pendingEventBatches,
    $fixnum.Int64? droppedEventBatches,
    RuntimeMonitorConnectionState? connectionState,
    AdaptiveRoutePlanStatus? adaptiveRoutePlan,
    AdaptiveRoutePlanOutcome? adaptiveRoutePlanOutcome,
    AdaptiveRoutePlanRefreshState? adaptiveRoutePlanRefreshState,
  }) {
    final $result = create();
    if (eventCount != null) {
      $result.eventCount = eventCount;
    }
    if (observationReports != null) {
      $result.observationReports = observationReports;
    }
    if (observationsReported != null) {
      $result.observationsReported = observationsReported;
    }
    if (metricReports != null) {
      $result.metricReports = metricReports;
    }
    if (metricSamplesReported != null) {
      $result.metricSamplesReported = metricSamplesReported;
    }
    if (successfulMetricSamplesSkipped != null) {
      $result.successfulMetricSamplesSkipped = successfulMetricSamplesSkipped;
    }
    if (skippedEventCount != null) {
      $result.skippedEventCount = skippedEventCount;
    }
    if (probeQueued != null) {
      $result.probeQueued = probeQueued;
    }
    if (probeRun != null) {
      $result.probeRun = probeRun;
    }
    if (reportFailures != null) {
      $result.reportFailures = reportFailures;
    }
    if (lastError != null) {
      $result.lastError = lastError;
    }
    if (pendingEventBatches != null) {
      $result.pendingEventBatches = pendingEventBatches;
    }
    if (droppedEventBatches != null) {
      $result.droppedEventBatches = droppedEventBatches;
    }
    if (connectionState != null) {
      $result.connectionState = connectionState;
    }
    if (adaptiveRoutePlan != null) {
      $result.adaptiveRoutePlan = adaptiveRoutePlan;
    }
    if (adaptiveRoutePlanOutcome != null) {
      $result.adaptiveRoutePlanOutcome = adaptiveRoutePlanOutcome;
    }
    if (adaptiveRoutePlanRefreshState != null) {
      $result.adaptiveRoutePlanRefreshState = adaptiveRoutePlanRefreshState;
    }
    return $result;
  }
  RuntimeMonitorStatus._() : super();
  factory RuntimeMonitorStatus.fromBuffer($core.List<$core.int> i,
          [$pb.ExtensionRegistry r = $pb.ExtensionRegistry.EMPTY]) =>
      create()..mergeFromBuffer(i, r);
  factory RuntimeMonitorStatus.fromJson($core.String i,
          [$pb.ExtensionRegistry r = $pb.ExtensionRegistry.EMPTY]) =>
      create()..mergeFromJson(i, r);

  static final $pb.BuilderInfo _i = $pb.BuilderInfo(
      _omitMessageNames ? '' : 'RuntimeMonitorStatus',
      package: const $pb.PackageName(_omitMessageNames ? '' : 'netpilot.v1'),
      createEmptyInstance: create)
    ..a<$fixnum.Int64>(
        1, _omitFieldNames ? '' : 'eventCount', $pb.PbFieldType.OU6,
        defaultOrMaker: $fixnum.Int64.ZERO)
    ..a<$fixnum.Int64>(
        2, _omitFieldNames ? '' : 'observationReports', $pb.PbFieldType.OU6,
        defaultOrMaker: $fixnum.Int64.ZERO)
    ..a<$fixnum.Int64>(
        3, _omitFieldNames ? '' : 'observationsReported', $pb.PbFieldType.OU6,
        defaultOrMaker: $fixnum.Int64.ZERO)
    ..a<$fixnum.Int64>(
        4, _omitFieldNames ? '' : 'metricReports', $pb.PbFieldType.OU6,
        defaultOrMaker: $fixnum.Int64.ZERO)
    ..a<$fixnum.Int64>(
        5, _omitFieldNames ? '' : 'metricSamplesReported', $pb.PbFieldType.OU6,
        defaultOrMaker: $fixnum.Int64.ZERO)
    ..a<$fixnum.Int64>(
        6,
        _omitFieldNames ? '' : 'successfulMetricSamplesSkipped',
        $pb.PbFieldType.OU6,
        defaultOrMaker: $fixnum.Int64.ZERO)
    ..a<$fixnum.Int64>(
        7, _omitFieldNames ? '' : 'skippedEventCount', $pb.PbFieldType.OU6,
        defaultOrMaker: $fixnum.Int64.ZERO)
    ..a<$fixnum.Int64>(
        8, _omitFieldNames ? '' : 'probeQueued', $pb.PbFieldType.OU6,
        defaultOrMaker: $fixnum.Int64.ZERO)
    ..a<$fixnum.Int64>(
        9, _omitFieldNames ? '' : 'probeRun', $pb.PbFieldType.OU6,
        defaultOrMaker: $fixnum.Int64.ZERO)
    ..a<$fixnum.Int64>(
        11, _omitFieldNames ? '' : 'reportFailures', $pb.PbFieldType.OU6,
        defaultOrMaker: $fixnum.Int64.ZERO)
    ..aOS(12, _omitFieldNames ? '' : 'lastError')
    ..a<$fixnum.Int64>(
        13, _omitFieldNames ? '' : 'pendingEventBatches', $pb.PbFieldType.OU6,
        defaultOrMaker: $fixnum.Int64.ZERO)
    ..a<$fixnum.Int64>(
        14, _omitFieldNames ? '' : 'droppedEventBatches', $pb.PbFieldType.OU6,
        defaultOrMaker: $fixnum.Int64.ZERO)
    ..e<RuntimeMonitorConnectionState>(
        16, _omitFieldNames ? '' : 'connectionState', $pb.PbFieldType.OE,
        defaultOrMaker: RuntimeMonitorConnectionState
            .RUNTIME_MONITOR_CONNECTION_STATE_UNSPECIFIED,
        valueOf: RuntimeMonitorConnectionState.valueOf,
        enumValues: RuntimeMonitorConnectionState.values)
    ..aOM<AdaptiveRoutePlanStatus>(
        17, _omitFieldNames ? '' : 'adaptiveRoutePlan',
        subBuilder: AdaptiveRoutePlanStatus.create)
    ..aOM<AdaptiveRoutePlanOutcome>(
        18, _omitFieldNames ? '' : 'adaptiveRoutePlanOutcome',
        subBuilder: AdaptiveRoutePlanOutcome.create)
    ..e<AdaptiveRoutePlanRefreshState>(
        19,
        _omitFieldNames ? '' : 'adaptiveRoutePlanRefreshState',
        $pb.PbFieldType.OE,
        defaultOrMaker: AdaptiveRoutePlanRefreshState
            .ADAPTIVE_ROUTE_PLAN_REFRESH_STATE_UNSPECIFIED,
        valueOf: AdaptiveRoutePlanRefreshState.valueOf,
        enumValues: AdaptiveRoutePlanRefreshState.values)
    ..hasRequiredFields = false;

  @$core.Deprecated('Using this can add significant overhead to your binary. '
      'Use [GeneratedMessageGenericExtensions.deepCopy] instead. '
      'Will be removed in next major version')
  RuntimeMonitorStatus clone() =>
      RuntimeMonitorStatus()..mergeFromMessage(this);
  @$core.Deprecated('Using this can add significant overhead to your binary. '
      'Use [GeneratedMessageGenericExtensions.rebuild] instead. '
      'Will be removed in next major version')
  RuntimeMonitorStatus copyWith(void Function(RuntimeMonitorStatus) updates) =>
      super.copyWith((message) => updates(message as RuntimeMonitorStatus))
          as RuntimeMonitorStatus;

  $pb.BuilderInfo get info_ => _i;

  @$core.pragma('dart2js:noInline')
  static RuntimeMonitorStatus create() => RuntimeMonitorStatus._();
  RuntimeMonitorStatus createEmptyInstance() => create();
  static $pb.PbList<RuntimeMonitorStatus> createRepeated() =>
      $pb.PbList<RuntimeMonitorStatus>();
  @$core.pragma('dart2js:noInline')
  static RuntimeMonitorStatus getDefault() => _defaultInstance ??=
      $pb.GeneratedMessage.$_defaultFor<RuntimeMonitorStatus>(create);
  static RuntimeMonitorStatus? _defaultInstance;

  @$pb.TagNumber(1)
  $fixnum.Int64 get eventCount => $_getI64(0);
  @$pb.TagNumber(1)
  set eventCount($fixnum.Int64 v) {
    $_setInt64(0, v);
  }

  @$pb.TagNumber(1)
  $core.bool hasEventCount() => $_has(0);
  @$pb.TagNumber(1)
  void clearEventCount() => $_clearField(1);

  @$pb.TagNumber(2)
  $fixnum.Int64 get observationReports => $_getI64(1);
  @$pb.TagNumber(2)
  set observationReports($fixnum.Int64 v) {
    $_setInt64(1, v);
  }

  @$pb.TagNumber(2)
  $core.bool hasObservationReports() => $_has(1);
  @$pb.TagNumber(2)
  void clearObservationReports() => $_clearField(2);

  @$pb.TagNumber(3)
  $fixnum.Int64 get observationsReported => $_getI64(2);
  @$pb.TagNumber(3)
  set observationsReported($fixnum.Int64 v) {
    $_setInt64(2, v);
  }

  @$pb.TagNumber(3)
  $core.bool hasObservationsReported() => $_has(2);
  @$pb.TagNumber(3)
  void clearObservationsReported() => $_clearField(3);

  @$pb.TagNumber(4)
  $fixnum.Int64 get metricReports => $_getI64(3);
  @$pb.TagNumber(4)
  set metricReports($fixnum.Int64 v) {
    $_setInt64(3, v);
  }

  @$pb.TagNumber(4)
  $core.bool hasMetricReports() => $_has(3);
  @$pb.TagNumber(4)
  void clearMetricReports() => $_clearField(4);

  @$pb.TagNumber(5)
  $fixnum.Int64 get metricSamplesReported => $_getI64(4);
  @$pb.TagNumber(5)
  set metricSamplesReported($fixnum.Int64 v) {
    $_setInt64(4, v);
  }

  @$pb.TagNumber(5)
  $core.bool hasMetricSamplesReported() => $_has(4);
  @$pb.TagNumber(5)
  void clearMetricSamplesReported() => $_clearField(5);

  @$pb.TagNumber(6)
  $fixnum.Int64 get successfulMetricSamplesSkipped => $_getI64(5);
  @$pb.TagNumber(6)
  set successfulMetricSamplesSkipped($fixnum.Int64 v) {
    $_setInt64(5, v);
  }

  @$pb.TagNumber(6)
  $core.bool hasSuccessfulMetricSamplesSkipped() => $_has(5);
  @$pb.TagNumber(6)
  void clearSuccessfulMetricSamplesSkipped() => $_clearField(6);

  @$pb.TagNumber(7)
  $fixnum.Int64 get skippedEventCount => $_getI64(6);
  @$pb.TagNumber(7)
  set skippedEventCount($fixnum.Int64 v) {
    $_setInt64(6, v);
  }

  @$pb.TagNumber(7)
  $core.bool hasSkippedEventCount() => $_has(6);
  @$pb.TagNumber(7)
  void clearSkippedEventCount() => $_clearField(7);

  @$pb.TagNumber(8)
  $fixnum.Int64 get probeQueued => $_getI64(7);
  @$pb.TagNumber(8)
  set probeQueued($fixnum.Int64 v) {
    $_setInt64(7, v);
  }

  @$pb.TagNumber(8)
  $core.bool hasProbeQueued() => $_has(7);
  @$pb.TagNumber(8)
  void clearProbeQueued() => $_clearField(8);

  @$pb.TagNumber(9)
  $fixnum.Int64 get probeRun => $_getI64(8);
  @$pb.TagNumber(9)
  set probeRun($fixnum.Int64 v) {
    $_setInt64(8, v);
  }

  @$pb.TagNumber(9)
  $core.bool hasProbeRun() => $_has(8);
  @$pb.TagNumber(9)
  void clearProbeRun() => $_clearField(9);

  @$pb.TagNumber(11)
  $fixnum.Int64 get reportFailures => $_getI64(9);
  @$pb.TagNumber(11)
  set reportFailures($fixnum.Int64 v) {
    $_setInt64(9, v);
  }

  @$pb.TagNumber(11)
  $core.bool hasReportFailures() => $_has(9);
  @$pb.TagNumber(11)
  void clearReportFailures() => $_clearField(11);

  @$pb.TagNumber(12)
  $core.String get lastError => $_getSZ(10);
  @$pb.TagNumber(12)
  set lastError($core.String v) {
    $_setString(10, v);
  }

  @$pb.TagNumber(12)
  $core.bool hasLastError() => $_has(10);
  @$pb.TagNumber(12)
  void clearLastError() => $_clearField(12);

  @$pb.TagNumber(13)
  $fixnum.Int64 get pendingEventBatches => $_getI64(11);
  @$pb.TagNumber(13)
  set pendingEventBatches($fixnum.Int64 v) {
    $_setInt64(11, v);
  }

  @$pb.TagNumber(13)
  $core.bool hasPendingEventBatches() => $_has(11);
  @$pb.TagNumber(13)
  void clearPendingEventBatches() => $_clearField(13);

  @$pb.TagNumber(14)
  $fixnum.Int64 get droppedEventBatches => $_getI64(12);
  @$pb.TagNumber(14)
  set droppedEventBatches($fixnum.Int64 v) {
    $_setInt64(12, v);
  }

  @$pb.TagNumber(14)
  $core.bool hasDroppedEventBatches() => $_has(12);
  @$pb.TagNumber(14)
  void clearDroppedEventBatches() => $_clearField(14);

  @$pb.TagNumber(16)
  RuntimeMonitorConnectionState get connectionState => $_getN(13);
  @$pb.TagNumber(16)
  set connectionState(RuntimeMonitorConnectionState v) {
    $_setField(16, v);
  }

  @$pb.TagNumber(16)
  $core.bool hasConnectionState() => $_has(13);
  @$pb.TagNumber(16)
  void clearConnectionState() => $_clearField(16);

  @$pb.TagNumber(17)
  AdaptiveRoutePlanStatus get adaptiveRoutePlan => $_getN(14);
  @$pb.TagNumber(17)
  set adaptiveRoutePlan(AdaptiveRoutePlanStatus v) {
    $_setField(17, v);
  }

  @$pb.TagNumber(17)
  $core.bool hasAdaptiveRoutePlan() => $_has(14);
  @$pb.TagNumber(17)
  void clearAdaptiveRoutePlan() => $_clearField(17);
  @$pb.TagNumber(17)
  AdaptiveRoutePlanStatus ensureAdaptiveRoutePlan() => $_ensure(14);

  @$pb.TagNumber(18)
  AdaptiveRoutePlanOutcome get adaptiveRoutePlanOutcome => $_getN(15);
  @$pb.TagNumber(18)
  set adaptiveRoutePlanOutcome(AdaptiveRoutePlanOutcome v) {
    $_setField(18, v);
  }

  @$pb.TagNumber(18)
  $core.bool hasAdaptiveRoutePlanOutcome() => $_has(15);
  @$pb.TagNumber(18)
  void clearAdaptiveRoutePlanOutcome() => $_clearField(18);
  @$pb.TagNumber(18)
  AdaptiveRoutePlanOutcome ensureAdaptiveRoutePlanOutcome() => $_ensure(15);

  @$pb.TagNumber(19)
  AdaptiveRoutePlanRefreshState get adaptiveRoutePlanRefreshState => $_getN(16);
  @$pb.TagNumber(19)
  set adaptiveRoutePlanRefreshState(AdaptiveRoutePlanRefreshState v) {
    $_setField(19, v);
  }

  @$pb.TagNumber(19)
  $core.bool hasAdaptiveRoutePlanRefreshState() => $_has(16);
  @$pb.TagNumber(19)
  void clearAdaptiveRoutePlanRefreshState() => $_clearField(19);
}

/// TunnelSessionRef is a platform-neutral capability reference. Android maps
/// opaque_id to its internal random token; callers must treat it as opaque.
class TunnelSessionRef extends $pb.GeneratedMessage {
  factory TunnelSessionRef({
    $core.String? opaqueId,
    $fixnum.Int64? generation,
  }) {
    final $result = create();
    if (opaqueId != null) {
      $result.opaqueId = opaqueId;
    }
    if (generation != null) {
      $result.generation = generation;
    }
    return $result;
  }
  TunnelSessionRef._() : super();
  factory TunnelSessionRef.fromBuffer($core.List<$core.int> i,
          [$pb.ExtensionRegistry r = $pb.ExtensionRegistry.EMPTY]) =>
      create()..mergeFromBuffer(i, r);
  factory TunnelSessionRef.fromJson($core.String i,
          [$pb.ExtensionRegistry r = $pb.ExtensionRegistry.EMPTY]) =>
      create()..mergeFromJson(i, r);

  static final $pb.BuilderInfo _i = $pb.BuilderInfo(
      _omitMessageNames ? '' : 'TunnelSessionRef',
      package: const $pb.PackageName(_omitMessageNames ? '' : 'netpilot.v1'),
      createEmptyInstance: create)
    ..aOS(1, _omitFieldNames ? '' : 'opaqueId')
    ..a<$fixnum.Int64>(
        2, _omitFieldNames ? '' : 'generation', $pb.PbFieldType.OU6,
        defaultOrMaker: $fixnum.Int64.ZERO)
    ..hasRequiredFields = false;

  @$core.Deprecated('Using this can add significant overhead to your binary. '
      'Use [GeneratedMessageGenericExtensions.deepCopy] instead. '
      'Will be removed in next major version')
  TunnelSessionRef clone() => TunnelSessionRef()..mergeFromMessage(this);
  @$core.Deprecated('Using this can add significant overhead to your binary. '
      'Use [GeneratedMessageGenericExtensions.rebuild] instead. '
      'Will be removed in next major version')
  TunnelSessionRef copyWith(void Function(TunnelSessionRef) updates) =>
      super.copyWith((message) => updates(message as TunnelSessionRef))
          as TunnelSessionRef;

  $pb.BuilderInfo get info_ => _i;

  @$core.pragma('dart2js:noInline')
  static TunnelSessionRef create() => TunnelSessionRef._();
  TunnelSessionRef createEmptyInstance() => create();
  static $pb.PbList<TunnelSessionRef> createRepeated() =>
      $pb.PbList<TunnelSessionRef>();
  @$core.pragma('dart2js:noInline')
  static TunnelSessionRef getDefault() => _defaultInstance ??=
      $pb.GeneratedMessage.$_defaultFor<TunnelSessionRef>(create);
  static TunnelSessionRef? _defaultInstance;

  @$pb.TagNumber(1)
  $core.String get opaqueId => $_getSZ(0);
  @$pb.TagNumber(1)
  set opaqueId($core.String v) {
    $_setString(0, v);
  }

  @$pb.TagNumber(1)
  $core.bool hasOpaqueId() => $_has(0);
  @$pb.TagNumber(1)
  void clearOpaqueId() => $_clearField(1);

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

/// TunnelSessionCursor is the compare-and-swap identity used by every host
/// lifecycle command. updated_unix_ms is part of the durable session snapshot,
/// not the process-local status tracker.
class TunnelSessionCursor extends $pb.GeneratedMessage {
  factory TunnelSessionCursor({
    TunnelSessionRef? ref,
    $fixnum.Int64? revision,
    $fixnum.Int64? updatedUnixMs,
  }) {
    final $result = create();
    if (ref != null) {
      $result.ref = ref;
    }
    if (revision != null) {
      $result.revision = revision;
    }
    if (updatedUnixMs != null) {
      $result.updatedUnixMs = updatedUnixMs;
    }
    return $result;
  }
  TunnelSessionCursor._() : super();
  factory TunnelSessionCursor.fromBuffer($core.List<$core.int> i,
          [$pb.ExtensionRegistry r = $pb.ExtensionRegistry.EMPTY]) =>
      create()..mergeFromBuffer(i, r);
  factory TunnelSessionCursor.fromJson($core.String i,
          [$pb.ExtensionRegistry r = $pb.ExtensionRegistry.EMPTY]) =>
      create()..mergeFromJson(i, r);

  static final $pb.BuilderInfo _i = $pb.BuilderInfo(
      _omitMessageNames ? '' : 'TunnelSessionCursor',
      package: const $pb.PackageName(_omitMessageNames ? '' : 'netpilot.v1'),
      createEmptyInstance: create)
    ..aOM<TunnelSessionRef>(1, _omitFieldNames ? '' : 'ref',
        subBuilder: TunnelSessionRef.create)
    ..a<$fixnum.Int64>(
        2, _omitFieldNames ? '' : 'revision', $pb.PbFieldType.OU6,
        defaultOrMaker: $fixnum.Int64.ZERO)
    ..aInt64(3, _omitFieldNames ? '' : 'updatedUnixMs')
    ..hasRequiredFields = false;

  @$core.Deprecated('Using this can add significant overhead to your binary. '
      'Use [GeneratedMessageGenericExtensions.deepCopy] instead. '
      'Will be removed in next major version')
  TunnelSessionCursor clone() => TunnelSessionCursor()..mergeFromMessage(this);
  @$core.Deprecated('Using this can add significant overhead to your binary. '
      'Use [GeneratedMessageGenericExtensions.rebuild] instead. '
      'Will be removed in next major version')
  TunnelSessionCursor copyWith(void Function(TunnelSessionCursor) updates) =>
      super.copyWith((message) => updates(message as TunnelSessionCursor))
          as TunnelSessionCursor;

  $pb.BuilderInfo get info_ => _i;

  @$core.pragma('dart2js:noInline')
  static TunnelSessionCursor create() => TunnelSessionCursor._();
  TunnelSessionCursor createEmptyInstance() => create();
  static $pb.PbList<TunnelSessionCursor> createRepeated() =>
      $pb.PbList<TunnelSessionCursor>();
  @$core.pragma('dart2js:noInline')
  static TunnelSessionCursor getDefault() => _defaultInstance ??=
      $pb.GeneratedMessage.$_defaultFor<TunnelSessionCursor>(create);
  static TunnelSessionCursor? _defaultInstance;

  @$pb.TagNumber(1)
  TunnelSessionRef get ref => $_getN(0);
  @$pb.TagNumber(1)
  set ref(TunnelSessionRef v) {
    $_setField(1, v);
  }

  @$pb.TagNumber(1)
  $core.bool hasRef() => $_has(0);
  @$pb.TagNumber(1)
  void clearRef() => $_clearField(1);
  @$pb.TagNumber(1)
  TunnelSessionRef ensureRef() => $_ensure(0);

  @$pb.TagNumber(2)
  $fixnum.Int64 get revision => $_getI64(1);
  @$pb.TagNumber(2)
  set revision($fixnum.Int64 v) {
    $_setInt64(1, v);
  }

  @$pb.TagNumber(2)
  $core.bool hasRevision() => $_has(1);
  @$pb.TagNumber(2)
  void clearRevision() => $_clearField(2);

  @$pb.TagNumber(3)
  $fixnum.Int64 get updatedUnixMs => $_getI64(2);
  @$pb.TagNumber(3)
  set updatedUnixMs($fixnum.Int64 v) {
    $_setInt64(2, v);
  }

  @$pb.TagNumber(3)
  $core.bool hasUpdatedUnixMs() => $_has(2);
  @$pb.TagNumber(3)
  void clearUpdatedUnixMs() => $_clearField(3);
}

enum TunnelSessionExpectation_Current { absent, session, corrupt, notSet }

class TunnelSessionExpectation extends $pb.GeneratedMessage {
  factory TunnelSessionExpectation({
    $core.bool? absent,
    TunnelSessionCursor? session,
    CorruptTunnelSnapshot? corrupt,
  }) {
    final $result = create();
    if (absent != null) {
      $result.absent = absent;
    }
    if (session != null) {
      $result.session = session;
    }
    if (corrupt != null) {
      $result.corrupt = corrupt;
    }
    return $result;
  }
  TunnelSessionExpectation._() : super();
  factory TunnelSessionExpectation.fromBuffer($core.List<$core.int> i,
          [$pb.ExtensionRegistry r = $pb.ExtensionRegistry.EMPTY]) =>
      create()..mergeFromBuffer(i, r);
  factory TunnelSessionExpectation.fromJson($core.String i,
          [$pb.ExtensionRegistry r = $pb.ExtensionRegistry.EMPTY]) =>
      create()..mergeFromJson(i, r);

  static const $core.Map<$core.int, TunnelSessionExpectation_Current>
      _TunnelSessionExpectation_CurrentByTag = {
    1: TunnelSessionExpectation_Current.absent,
    2: TunnelSessionExpectation_Current.session,
    3: TunnelSessionExpectation_Current.corrupt,
    0: TunnelSessionExpectation_Current.notSet
  };
  static final $pb.BuilderInfo _i = $pb.BuilderInfo(
      _omitMessageNames ? '' : 'TunnelSessionExpectation',
      package: const $pb.PackageName(_omitMessageNames ? '' : 'netpilot.v1'),
      createEmptyInstance: create)
    ..oo(0, [1, 2, 3])
    ..aOB(1, _omitFieldNames ? '' : 'absent')
    ..aOM<TunnelSessionCursor>(2, _omitFieldNames ? '' : 'session',
        subBuilder: TunnelSessionCursor.create)
    ..aOM<CorruptTunnelSnapshot>(3, _omitFieldNames ? '' : 'corrupt',
        subBuilder: CorruptTunnelSnapshot.create)
    ..hasRequiredFields = false;

  @$core.Deprecated('Using this can add significant overhead to your binary. '
      'Use [GeneratedMessageGenericExtensions.deepCopy] instead. '
      'Will be removed in next major version')
  TunnelSessionExpectation clone() =>
      TunnelSessionExpectation()..mergeFromMessage(this);
  @$core.Deprecated('Using this can add significant overhead to your binary. '
      'Use [GeneratedMessageGenericExtensions.rebuild] instead. '
      'Will be removed in next major version')
  TunnelSessionExpectation copyWith(
          void Function(TunnelSessionExpectation) updates) =>
      super.copyWith((message) => updates(message as TunnelSessionExpectation))
          as TunnelSessionExpectation;

  $pb.BuilderInfo get info_ => _i;

  @$core.pragma('dart2js:noInline')
  static TunnelSessionExpectation create() => TunnelSessionExpectation._();
  TunnelSessionExpectation createEmptyInstance() => create();
  static $pb.PbList<TunnelSessionExpectation> createRepeated() =>
      $pb.PbList<TunnelSessionExpectation>();
  @$core.pragma('dart2js:noInline')
  static TunnelSessionExpectation getDefault() => _defaultInstance ??=
      $pb.GeneratedMessage.$_defaultFor<TunnelSessionExpectation>(create);
  static TunnelSessionExpectation? _defaultInstance;

  TunnelSessionExpectation_Current whichCurrent() =>
      _TunnelSessionExpectation_CurrentByTag[$_whichOneof(0)]!;
  void clearCurrent() => $_clearField($_whichOneof(0));

  @$pb.TagNumber(1)
  $core.bool get absent => $_getBF(0);
  @$pb.TagNumber(1)
  set absent($core.bool v) {
    $_setBool(0, v);
  }

  @$pb.TagNumber(1)
  $core.bool hasAbsent() => $_has(0);
  @$pb.TagNumber(1)
  void clearAbsent() => $_clearField(1);

  @$pb.TagNumber(2)
  TunnelSessionCursor get session => $_getN(1);
  @$pb.TagNumber(2)
  set session(TunnelSessionCursor v) {
    $_setField(2, v);
  }

  @$pb.TagNumber(2)
  $core.bool hasSession() => $_has(1);
  @$pb.TagNumber(2)
  void clearSession() => $_clearField(2);
  @$pb.TagNumber(2)
  TunnelSessionCursor ensureSession() => $_ensure(1);

  @$pb.TagNumber(3)
  CorruptTunnelSnapshot get corrupt => $_getN(2);
  @$pb.TagNumber(3)
  set corrupt(CorruptTunnelSnapshot v) {
    $_setField(3, v);
  }

  @$pb.TagNumber(3)
  $core.bool hasCorrupt() => $_has(2);
  @$pb.TagNumber(3)
  void clearCorrupt() => $_clearField(3);
  @$pb.TagNumber(3)
  CorruptTunnelSnapshot ensureCorrupt() => $_ensure(2);
}

class TunnelArtifactIdentity extends $pb.GeneratedMessage {
  factory TunnelArtifactIdentity({
    $core.String? configSha256,
    $0.StateVersion? sourceStateVersion,
    $core.bool? smartRouting,
    $core.String? routingPolicySha256,
  }) {
    final $result = create();
    if (configSha256 != null) {
      $result.configSha256 = configSha256;
    }
    if (sourceStateVersion != null) {
      $result.sourceStateVersion = sourceStateVersion;
    }
    if (smartRouting != null) {
      $result.smartRouting = smartRouting;
    }
    if (routingPolicySha256 != null) {
      $result.routingPolicySha256 = routingPolicySha256;
    }
    return $result;
  }
  TunnelArtifactIdentity._() : super();
  factory TunnelArtifactIdentity.fromBuffer($core.List<$core.int> i,
          [$pb.ExtensionRegistry r = $pb.ExtensionRegistry.EMPTY]) =>
      create()..mergeFromBuffer(i, r);
  factory TunnelArtifactIdentity.fromJson($core.String i,
          [$pb.ExtensionRegistry r = $pb.ExtensionRegistry.EMPTY]) =>
      create()..mergeFromJson(i, r);

  static final $pb.BuilderInfo _i = $pb.BuilderInfo(
      _omitMessageNames ? '' : 'TunnelArtifactIdentity',
      package: const $pb.PackageName(_omitMessageNames ? '' : 'netpilot.v1'),
      createEmptyInstance: create)
    ..aOS(1, _omitFieldNames ? '' : 'configSha256')
    ..aOM<$0.StateVersion>(2, _omitFieldNames ? '' : 'sourceStateVersion',
        subBuilder: $0.StateVersion.create)
    ..aOB(3, _omitFieldNames ? '' : 'smartRouting')
    ..aOS(4, _omitFieldNames ? '' : 'routingPolicySha256')
    ..hasRequiredFields = false;

  @$core.Deprecated('Using this can add significant overhead to your binary. '
      'Use [GeneratedMessageGenericExtensions.deepCopy] instead. '
      'Will be removed in next major version')
  TunnelArtifactIdentity clone() =>
      TunnelArtifactIdentity()..mergeFromMessage(this);
  @$core.Deprecated('Using this can add significant overhead to your binary. '
      'Use [GeneratedMessageGenericExtensions.rebuild] instead. '
      'Will be removed in next major version')
  TunnelArtifactIdentity copyWith(
          void Function(TunnelArtifactIdentity) updates) =>
      super.copyWith((message) => updates(message as TunnelArtifactIdentity))
          as TunnelArtifactIdentity;

  $pb.BuilderInfo get info_ => _i;

  @$core.pragma('dart2js:noInline')
  static TunnelArtifactIdentity create() => TunnelArtifactIdentity._();
  TunnelArtifactIdentity createEmptyInstance() => create();
  static $pb.PbList<TunnelArtifactIdentity> createRepeated() =>
      $pb.PbList<TunnelArtifactIdentity>();
  @$core.pragma('dart2js:noInline')
  static TunnelArtifactIdentity getDefault() => _defaultInstance ??=
      $pb.GeneratedMessage.$_defaultFor<TunnelArtifactIdentity>(create);
  static TunnelArtifactIdentity? _defaultInstance;

  @$pb.TagNumber(1)
  $core.String get configSha256 => $_getSZ(0);
  @$pb.TagNumber(1)
  set configSha256($core.String v) {
    $_setString(0, v);
  }

  @$pb.TagNumber(1)
  $core.bool hasConfigSha256() => $_has(0);
  @$pb.TagNumber(1)
  void clearConfigSha256() => $_clearField(1);

  @$pb.TagNumber(2)
  $0.StateVersion get sourceStateVersion => $_getN(1);
  @$pb.TagNumber(2)
  set sourceStateVersion($0.StateVersion v) {
    $_setField(2, v);
  }

  @$pb.TagNumber(2)
  $core.bool hasSourceStateVersion() => $_has(1);
  @$pb.TagNumber(2)
  void clearSourceStateVersion() => $_clearField(2);
  @$pb.TagNumber(2)
  $0.StateVersion ensureSourceStateVersion() => $_ensure(1);

  @$pb.TagNumber(3)
  $core.bool get smartRouting => $_getBF(2);
  @$pb.TagNumber(3)
  set smartRouting($core.bool v) {
    $_setBool(2, v);
  }

  @$pb.TagNumber(3)
  $core.bool hasSmartRouting() => $_has(2);
  @$pb.TagNumber(3)
  void clearSmartRouting() => $_clearField(3);

  @$pb.TagNumber(4)
  $core.String get routingPolicySha256 => $_getSZ(3);
  @$pb.TagNumber(4)
  set routingPolicySha256($core.String v) {
    $_setString(3, v);
  }

  @$pb.TagNumber(4)
  $core.bool hasRoutingPolicySha256() => $_has(3);
  @$pb.TagNumber(4)
  void clearRoutingPolicySha256() => $_clearField(4);
}

class RuntimeEvidenceProducerRef extends $pb.GeneratedMessage {
  factory RuntimeEvidenceProducerRef({
    $core.String? opaqueId,
    $fixnum.Int64? generation,
    RuntimeEvidenceProducerKind? kind,
  }) {
    final $result = create();
    if (opaqueId != null) {
      $result.opaqueId = opaqueId;
    }
    if (generation != null) {
      $result.generation = generation;
    }
    if (kind != null) {
      $result.kind = kind;
    }
    return $result;
  }
  RuntimeEvidenceProducerRef._() : super();
  factory RuntimeEvidenceProducerRef.fromBuffer($core.List<$core.int> i,
          [$pb.ExtensionRegistry r = $pb.ExtensionRegistry.EMPTY]) =>
      create()..mergeFromBuffer(i, r);
  factory RuntimeEvidenceProducerRef.fromJson($core.String i,
          [$pb.ExtensionRegistry r = $pb.ExtensionRegistry.EMPTY]) =>
      create()..mergeFromJson(i, r);

  static final $pb.BuilderInfo _i = $pb.BuilderInfo(
      _omitMessageNames ? '' : 'RuntimeEvidenceProducerRef',
      package: const $pb.PackageName(_omitMessageNames ? '' : 'netpilot.v1'),
      createEmptyInstance: create)
    ..aOS(1, _omitFieldNames ? '' : 'opaqueId')
    ..a<$fixnum.Int64>(
        2, _omitFieldNames ? '' : 'generation', $pb.PbFieldType.OU6,
        defaultOrMaker: $fixnum.Int64.ZERO)
    ..e<RuntimeEvidenceProducerKind>(
        3, _omitFieldNames ? '' : 'kind', $pb.PbFieldType.OE,
        defaultOrMaker: RuntimeEvidenceProducerKind
            .RUNTIME_EVIDENCE_PRODUCER_KIND_UNSPECIFIED,
        valueOf: RuntimeEvidenceProducerKind.valueOf,
        enumValues: RuntimeEvidenceProducerKind.values)
    ..hasRequiredFields = false;

  @$core.Deprecated('Using this can add significant overhead to your binary. '
      'Use [GeneratedMessageGenericExtensions.deepCopy] instead. '
      'Will be removed in next major version')
  RuntimeEvidenceProducerRef clone() =>
      RuntimeEvidenceProducerRef()..mergeFromMessage(this);
  @$core.Deprecated('Using this can add significant overhead to your binary. '
      'Use [GeneratedMessageGenericExtensions.rebuild] instead. '
      'Will be removed in next major version')
  RuntimeEvidenceProducerRef copyWith(
          void Function(RuntimeEvidenceProducerRef) updates) =>
      super.copyWith(
              (message) => updates(message as RuntimeEvidenceProducerRef))
          as RuntimeEvidenceProducerRef;

  $pb.BuilderInfo get info_ => _i;

  @$core.pragma('dart2js:noInline')
  static RuntimeEvidenceProducerRef create() => RuntimeEvidenceProducerRef._();
  RuntimeEvidenceProducerRef createEmptyInstance() => create();
  static $pb.PbList<RuntimeEvidenceProducerRef> createRepeated() =>
      $pb.PbList<RuntimeEvidenceProducerRef>();
  @$core.pragma('dart2js:noInline')
  static RuntimeEvidenceProducerRef getDefault() => _defaultInstance ??=
      $pb.GeneratedMessage.$_defaultFor<RuntimeEvidenceProducerRef>(create);
  static RuntimeEvidenceProducerRef? _defaultInstance;

  @$pb.TagNumber(1)
  $core.String get opaqueId => $_getSZ(0);
  @$pb.TagNumber(1)
  set opaqueId($core.String v) {
    $_setString(0, v);
  }

  @$pb.TagNumber(1)
  $core.bool hasOpaqueId() => $_has(0);
  @$pb.TagNumber(1)
  void clearOpaqueId() => $_clearField(1);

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

  @$pb.TagNumber(3)
  RuntimeEvidenceProducerKind get kind => $_getN(2);
  @$pb.TagNumber(3)
  set kind(RuntimeEvidenceProducerKind v) {
    $_setField(3, v);
  }

  @$pb.TagNumber(3)
  $core.bool hasKind() => $_has(2);
  @$pb.TagNumber(3)
  void clearKind() => $_clearField(3);
}

/// RuntimeEvidenceProvenance is a complete, platform-neutral proof that one
/// observation, metric batch, or path-probe result belongs to an exact native
/// tunnel owner. tunnel_session identifies the exact Host cursor, while
/// tunnel_artifact identifies the exact immutable bytes and Core snapshot.
class RuntimeEvidenceProvenance extends $pb.GeneratedMessage {
  factory RuntimeEvidenceProvenance({
    $core.String? profileId,
    TunnelSessionCursor? tunnelSession,
    TunnelArtifactIdentity? tunnelArtifact,
    RuntimeEvidenceProducerRef? producer,
  }) {
    final $result = create();
    if (profileId != null) {
      $result.profileId = profileId;
    }
    if (tunnelSession != null) {
      $result.tunnelSession = tunnelSession;
    }
    if (tunnelArtifact != null) {
      $result.tunnelArtifact = tunnelArtifact;
    }
    if (producer != null) {
      $result.producer = producer;
    }
    return $result;
  }
  RuntimeEvidenceProvenance._() : super();
  factory RuntimeEvidenceProvenance.fromBuffer($core.List<$core.int> i,
          [$pb.ExtensionRegistry r = $pb.ExtensionRegistry.EMPTY]) =>
      create()..mergeFromBuffer(i, r);
  factory RuntimeEvidenceProvenance.fromJson($core.String i,
          [$pb.ExtensionRegistry r = $pb.ExtensionRegistry.EMPTY]) =>
      create()..mergeFromJson(i, r);

  static final $pb.BuilderInfo _i = $pb.BuilderInfo(
      _omitMessageNames ? '' : 'RuntimeEvidenceProvenance',
      package: const $pb.PackageName(_omitMessageNames ? '' : 'netpilot.v1'),
      createEmptyInstance: create)
    ..aOS(1, _omitFieldNames ? '' : 'profileId')
    ..aOM<TunnelSessionCursor>(2, _omitFieldNames ? '' : 'tunnelSession',
        subBuilder: TunnelSessionCursor.create)
    ..aOM<TunnelArtifactIdentity>(3, _omitFieldNames ? '' : 'tunnelArtifact',
        subBuilder: TunnelArtifactIdentity.create)
    ..aOM<RuntimeEvidenceProducerRef>(4, _omitFieldNames ? '' : 'producer',
        subBuilder: RuntimeEvidenceProducerRef.create)
    ..hasRequiredFields = false;

  @$core.Deprecated('Using this can add significant overhead to your binary. '
      'Use [GeneratedMessageGenericExtensions.deepCopy] instead. '
      'Will be removed in next major version')
  RuntimeEvidenceProvenance clone() =>
      RuntimeEvidenceProvenance()..mergeFromMessage(this);
  @$core.Deprecated('Using this can add significant overhead to your binary. '
      'Use [GeneratedMessageGenericExtensions.rebuild] instead. '
      'Will be removed in next major version')
  RuntimeEvidenceProvenance copyWith(
          void Function(RuntimeEvidenceProvenance) updates) =>
      super.copyWith((message) => updates(message as RuntimeEvidenceProvenance))
          as RuntimeEvidenceProvenance;

  $pb.BuilderInfo get info_ => _i;

  @$core.pragma('dart2js:noInline')
  static RuntimeEvidenceProvenance create() => RuntimeEvidenceProvenance._();
  RuntimeEvidenceProvenance createEmptyInstance() => create();
  static $pb.PbList<RuntimeEvidenceProvenance> createRepeated() =>
      $pb.PbList<RuntimeEvidenceProvenance>();
  @$core.pragma('dart2js:noInline')
  static RuntimeEvidenceProvenance getDefault() => _defaultInstance ??=
      $pb.GeneratedMessage.$_defaultFor<RuntimeEvidenceProvenance>(create);
  static RuntimeEvidenceProvenance? _defaultInstance;

  @$pb.TagNumber(1)
  $core.String get profileId => $_getSZ(0);
  @$pb.TagNumber(1)
  set profileId($core.String v) {
    $_setString(0, v);
  }

  @$pb.TagNumber(1)
  $core.bool hasProfileId() => $_has(0);
  @$pb.TagNumber(1)
  void clearProfileId() => $_clearField(1);

  @$pb.TagNumber(2)
  TunnelSessionCursor get tunnelSession => $_getN(1);
  @$pb.TagNumber(2)
  set tunnelSession(TunnelSessionCursor v) {
    $_setField(2, v);
  }

  @$pb.TagNumber(2)
  $core.bool hasTunnelSession() => $_has(1);
  @$pb.TagNumber(2)
  void clearTunnelSession() => $_clearField(2);
  @$pb.TagNumber(2)
  TunnelSessionCursor ensureTunnelSession() => $_ensure(1);

  @$pb.TagNumber(3)
  TunnelArtifactIdentity get tunnelArtifact => $_getN(2);
  @$pb.TagNumber(3)
  set tunnelArtifact(TunnelArtifactIdentity v) {
    $_setField(3, v);
  }

  @$pb.TagNumber(3)
  $core.bool hasTunnelArtifact() => $_has(2);
  @$pb.TagNumber(3)
  void clearTunnelArtifact() => $_clearField(3);
  @$pb.TagNumber(3)
  TunnelArtifactIdentity ensureTunnelArtifact() => $_ensure(2);

  @$pb.TagNumber(4)
  RuntimeEvidenceProducerRef get producer => $_getN(3);
  @$pb.TagNumber(4)
  set producer(RuntimeEvidenceProducerRef v) {
    $_setField(4, v);
  }

  @$pb.TagNumber(4)
  $core.bool hasProducer() => $_has(3);
  @$pb.TagNumber(4)
  void clearProducer() => $_clearField(4);
  @$pb.TagNumber(4)
  RuntimeEvidenceProducerRef ensureProducer() => $_ensure(3);
}

/// RuntimeEvidenceOwner intentionally omits producer: one tunnel owner may emit
/// connection records across multiple monitor generations. Exact-owner equality
/// requires every field below, including smart_routing presence and value.
class RuntimeEvidenceOwner extends $pb.GeneratedMessage {
  factory RuntimeEvidenceOwner({
    $core.String? profileId,
    TunnelSessionCursor? tunnelSession,
    TunnelArtifactIdentity? tunnelArtifact,
  }) {
    final $result = create();
    if (profileId != null) {
      $result.profileId = profileId;
    }
    if (tunnelSession != null) {
      $result.tunnelSession = tunnelSession;
    }
    if (tunnelArtifact != null) {
      $result.tunnelArtifact = tunnelArtifact;
    }
    return $result;
  }
  RuntimeEvidenceOwner._() : super();
  factory RuntimeEvidenceOwner.fromBuffer($core.List<$core.int> i,
          [$pb.ExtensionRegistry r = $pb.ExtensionRegistry.EMPTY]) =>
      create()..mergeFromBuffer(i, r);
  factory RuntimeEvidenceOwner.fromJson($core.String i,
          [$pb.ExtensionRegistry r = $pb.ExtensionRegistry.EMPTY]) =>
      create()..mergeFromJson(i, r);

  static final $pb.BuilderInfo _i = $pb.BuilderInfo(
      _omitMessageNames ? '' : 'RuntimeEvidenceOwner',
      package: const $pb.PackageName(_omitMessageNames ? '' : 'netpilot.v1'),
      createEmptyInstance: create)
    ..aOS(1, _omitFieldNames ? '' : 'profileId')
    ..aOM<TunnelSessionCursor>(2, _omitFieldNames ? '' : 'tunnelSession',
        subBuilder: TunnelSessionCursor.create)
    ..aOM<TunnelArtifactIdentity>(3, _omitFieldNames ? '' : 'tunnelArtifact',
        subBuilder: TunnelArtifactIdentity.create)
    ..hasRequiredFields = false;

  @$core.Deprecated('Using this can add significant overhead to your binary. '
      'Use [GeneratedMessageGenericExtensions.deepCopy] instead. '
      'Will be removed in next major version')
  RuntimeEvidenceOwner clone() =>
      RuntimeEvidenceOwner()..mergeFromMessage(this);
  @$core.Deprecated('Using this can add significant overhead to your binary. '
      'Use [GeneratedMessageGenericExtensions.rebuild] instead. '
      'Will be removed in next major version')
  RuntimeEvidenceOwner copyWith(void Function(RuntimeEvidenceOwner) updates) =>
      super.copyWith((message) => updates(message as RuntimeEvidenceOwner))
          as RuntimeEvidenceOwner;

  $pb.BuilderInfo get info_ => _i;

  @$core.pragma('dart2js:noInline')
  static RuntimeEvidenceOwner create() => RuntimeEvidenceOwner._();
  RuntimeEvidenceOwner createEmptyInstance() => create();
  static $pb.PbList<RuntimeEvidenceOwner> createRepeated() =>
      $pb.PbList<RuntimeEvidenceOwner>();
  @$core.pragma('dart2js:noInline')
  static RuntimeEvidenceOwner getDefault() => _defaultInstance ??=
      $pb.GeneratedMessage.$_defaultFor<RuntimeEvidenceOwner>(create);
  static RuntimeEvidenceOwner? _defaultInstance;

  @$pb.TagNumber(1)
  $core.String get profileId => $_getSZ(0);
  @$pb.TagNumber(1)
  set profileId($core.String v) {
    $_setString(0, v);
  }

  @$pb.TagNumber(1)
  $core.bool hasProfileId() => $_has(0);
  @$pb.TagNumber(1)
  void clearProfileId() => $_clearField(1);

  @$pb.TagNumber(2)
  TunnelSessionCursor get tunnelSession => $_getN(1);
  @$pb.TagNumber(2)
  set tunnelSession(TunnelSessionCursor v) {
    $_setField(2, v);
  }

  @$pb.TagNumber(2)
  $core.bool hasTunnelSession() => $_has(1);
  @$pb.TagNumber(2)
  void clearTunnelSession() => $_clearField(2);
  @$pb.TagNumber(2)
  TunnelSessionCursor ensureTunnelSession() => $_ensure(1);

  @$pb.TagNumber(3)
  TunnelArtifactIdentity get tunnelArtifact => $_getN(2);
  @$pb.TagNumber(3)
  set tunnelArtifact(TunnelArtifactIdentity v) {
    $_setField(3, v);
  }

  @$pb.TagNumber(3)
  $core.bool hasTunnelArtifact() => $_has(2);
  @$pb.TagNumber(3)
  void clearTunnelArtifact() => $_clearField(3);
  @$pb.TagNumber(3)
  TunnelArtifactIdentity ensureTunnelArtifact() => $_ensure(2);
}

class CorruptTunnelSnapshot extends $pb.GeneratedMessage {
  factory CorruptTunnelSnapshot({
    $core.String? sha256,
    $fixnum.Int64? sizeBytes,
  }) {
    final $result = create();
    if (sha256 != null) {
      $result.sha256 = sha256;
    }
    if (sizeBytes != null) {
      $result.sizeBytes = sizeBytes;
    }
    return $result;
  }
  CorruptTunnelSnapshot._() : super();
  factory CorruptTunnelSnapshot.fromBuffer($core.List<$core.int> i,
          [$pb.ExtensionRegistry r = $pb.ExtensionRegistry.EMPTY]) =>
      create()..mergeFromBuffer(i, r);
  factory CorruptTunnelSnapshot.fromJson($core.String i,
          [$pb.ExtensionRegistry r = $pb.ExtensionRegistry.EMPTY]) =>
      create()..mergeFromJson(i, r);

  static final $pb.BuilderInfo _i = $pb.BuilderInfo(
      _omitMessageNames ? '' : 'CorruptTunnelSnapshot',
      package: const $pb.PackageName(_omitMessageNames ? '' : 'netpilot.v1'),
      createEmptyInstance: create)
    ..aOS(1, _omitFieldNames ? '' : 'sha256')
    ..a<$fixnum.Int64>(
        2, _omitFieldNames ? '' : 'sizeBytes', $pb.PbFieldType.OU6,
        defaultOrMaker: $fixnum.Int64.ZERO)
    ..hasRequiredFields = false;

  @$core.Deprecated('Using this can add significant overhead to your binary. '
      'Use [GeneratedMessageGenericExtensions.deepCopy] instead. '
      'Will be removed in next major version')
  CorruptTunnelSnapshot clone() =>
      CorruptTunnelSnapshot()..mergeFromMessage(this);
  @$core.Deprecated('Using this can add significant overhead to your binary. '
      'Use [GeneratedMessageGenericExtensions.rebuild] instead. '
      'Will be removed in next major version')
  CorruptTunnelSnapshot copyWith(
          void Function(CorruptTunnelSnapshot) updates) =>
      super.copyWith((message) => updates(message as CorruptTunnelSnapshot))
          as CorruptTunnelSnapshot;

  $pb.BuilderInfo get info_ => _i;

  @$core.pragma('dart2js:noInline')
  static CorruptTunnelSnapshot create() => CorruptTunnelSnapshot._();
  CorruptTunnelSnapshot createEmptyInstance() => create();
  static $pb.PbList<CorruptTunnelSnapshot> createRepeated() =>
      $pb.PbList<CorruptTunnelSnapshot>();
  @$core.pragma('dart2js:noInline')
  static CorruptTunnelSnapshot getDefault() => _defaultInstance ??=
      $pb.GeneratedMessage.$_defaultFor<CorruptTunnelSnapshot>(create);
  static CorruptTunnelSnapshot? _defaultInstance;

  @$pb.TagNumber(1)
  $core.String get sha256 => $_getSZ(0);
  @$pb.TagNumber(1)
  set sha256($core.String v) {
    $_setString(0, v);
  }

  @$pb.TagNumber(1)
  $core.bool hasSha256() => $_has(0);
  @$pb.TagNumber(1)
  void clearSha256() => $_clearField(1);

  @$pb.TagNumber(2)
  $fixnum.Int64 get sizeBytes => $_getI64(1);
  @$pb.TagNumber(2)
  set sizeBytes($fixnum.Int64 v) {
    $_setInt64(1, v);
  }

  @$pb.TagNumber(2)
  $core.bool hasSizeBytes() => $_has(1);
  @$pb.TagNumber(2)
  void clearSizeBytes() => $_clearField(2);
}

/// HostStateVersion identifies one durable platform-state envelope. It is
/// intentionally distinct from Core StateVersion; neither authority may claim
/// that its generation orders the other.
class HostStateVersion extends $pb.GeneratedMessage {
  factory HostStateVersion({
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
  HostStateVersion._() : super();
  factory HostStateVersion.fromBuffer($core.List<$core.int> i,
          [$pb.ExtensionRegistry r = $pb.ExtensionRegistry.EMPTY]) =>
      create()..mergeFromBuffer(i, r);
  factory HostStateVersion.fromJson($core.String i,
          [$pb.ExtensionRegistry r = $pb.ExtensionRegistry.EMPTY]) =>
      create()..mergeFromJson(i, r);

  static final $pb.BuilderInfo _i = $pb.BuilderInfo(
      _omitMessageNames ? '' : 'HostStateVersion',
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
  HostStateVersion clone() => HostStateVersion()..mergeFromMessage(this);
  @$core.Deprecated('Using this can add significant overhead to your binary. '
      'Use [GeneratedMessageGenericExtensions.rebuild] instead. '
      'Will be removed in next major version')
  HostStateVersion copyWith(void Function(HostStateVersion) updates) =>
      super.copyWith((message) => updates(message as HostStateVersion))
          as HostStateVersion;

  $pb.BuilderInfo get info_ => _i;

  @$core.pragma('dart2js:noInline')
  static HostStateVersion create() => HostStateVersion._();
  HostStateVersion createEmptyInstance() => create();
  static $pb.PbList<HostStateVersion> createRepeated() =>
      $pb.PbList<HostStateVersion>();
  @$core.pragma('dart2js:noInline')
  static HostStateVersion getDefault() => _defaultInstance ??=
      $pb.GeneratedMessage.$_defaultFor<HostStateVersion>(create);
  static HostStateVersion? _defaultInstance;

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

/// TunnelArtifactApplySnapshot is the single authority for desired and applied
/// artifact provenance. target_core_state_version may exist before compilation
/// has produced desired_artifact. recovery_required is not duplicated elsewhere
/// in the lifecycle snapshot.
class TunnelArtifactApplySnapshot extends $pb.GeneratedMessage {
  factory TunnelArtifactApplySnapshot({
    TunnelArtifactApplyState? state,
    $0.StateVersion? targetCoreStateVersion,
    $0.StateVersion? appliedCoreStateVersion,
    TunnelArtifactIdentity? desiredArtifact,
    TunnelArtifactIdentity? appliedArtifact,
    $0.StructuredError? failure,
    $core.bool? recoveryRequired,
  }) {
    final $result = create();
    if (state != null) {
      $result.state = state;
    }
    if (targetCoreStateVersion != null) {
      $result.targetCoreStateVersion = targetCoreStateVersion;
    }
    if (appliedCoreStateVersion != null) {
      $result.appliedCoreStateVersion = appliedCoreStateVersion;
    }
    if (desiredArtifact != null) {
      $result.desiredArtifact = desiredArtifact;
    }
    if (appliedArtifact != null) {
      $result.appliedArtifact = appliedArtifact;
    }
    if (failure != null) {
      $result.failure = failure;
    }
    if (recoveryRequired != null) {
      $result.recoveryRequired = recoveryRequired;
    }
    return $result;
  }
  TunnelArtifactApplySnapshot._() : super();
  factory TunnelArtifactApplySnapshot.fromBuffer($core.List<$core.int> i,
          [$pb.ExtensionRegistry r = $pb.ExtensionRegistry.EMPTY]) =>
      create()..mergeFromBuffer(i, r);
  factory TunnelArtifactApplySnapshot.fromJson($core.String i,
          [$pb.ExtensionRegistry r = $pb.ExtensionRegistry.EMPTY]) =>
      create()..mergeFromJson(i, r);

  static final $pb.BuilderInfo _i = $pb.BuilderInfo(
      _omitMessageNames ? '' : 'TunnelArtifactApplySnapshot',
      package: const $pb.PackageName(_omitMessageNames ? '' : 'netpilot.v1'),
      createEmptyInstance: create)
    ..e<TunnelArtifactApplyState>(
        1, _omitFieldNames ? '' : 'state', $pb.PbFieldType.OE,
        defaultOrMaker:
            TunnelArtifactApplyState.TUNNEL_ARTIFACT_APPLY_STATE_UNSPECIFIED,
        valueOf: TunnelArtifactApplyState.valueOf,
        enumValues: TunnelArtifactApplyState.values)
    ..aOM<$0.StateVersion>(2, _omitFieldNames ? '' : 'targetCoreStateVersion',
        subBuilder: $0.StateVersion.create)
    ..aOM<$0.StateVersion>(3, _omitFieldNames ? '' : 'appliedCoreStateVersion',
        subBuilder: $0.StateVersion.create)
    ..aOM<TunnelArtifactIdentity>(4, _omitFieldNames ? '' : 'desiredArtifact',
        subBuilder: TunnelArtifactIdentity.create)
    ..aOM<TunnelArtifactIdentity>(5, _omitFieldNames ? '' : 'appliedArtifact',
        subBuilder: TunnelArtifactIdentity.create)
    ..aOM<$0.StructuredError>(6, _omitFieldNames ? '' : 'failure',
        subBuilder: $0.StructuredError.create)
    ..aOB(7, _omitFieldNames ? '' : 'recoveryRequired')
    ..hasRequiredFields = false;

  @$core.Deprecated('Using this can add significant overhead to your binary. '
      'Use [GeneratedMessageGenericExtensions.deepCopy] instead. '
      'Will be removed in next major version')
  TunnelArtifactApplySnapshot clone() =>
      TunnelArtifactApplySnapshot()..mergeFromMessage(this);
  @$core.Deprecated('Using this can add significant overhead to your binary. '
      'Use [GeneratedMessageGenericExtensions.rebuild] instead. '
      'Will be removed in next major version')
  TunnelArtifactApplySnapshot copyWith(
          void Function(TunnelArtifactApplySnapshot) updates) =>
      super.copyWith(
              (message) => updates(message as TunnelArtifactApplySnapshot))
          as TunnelArtifactApplySnapshot;

  $pb.BuilderInfo get info_ => _i;

  @$core.pragma('dart2js:noInline')
  static TunnelArtifactApplySnapshot create() =>
      TunnelArtifactApplySnapshot._();
  TunnelArtifactApplySnapshot createEmptyInstance() => create();
  static $pb.PbList<TunnelArtifactApplySnapshot> createRepeated() =>
      $pb.PbList<TunnelArtifactApplySnapshot>();
  @$core.pragma('dart2js:noInline')
  static TunnelArtifactApplySnapshot getDefault() => _defaultInstance ??=
      $pb.GeneratedMessage.$_defaultFor<TunnelArtifactApplySnapshot>(create);
  static TunnelArtifactApplySnapshot? _defaultInstance;

  @$pb.TagNumber(1)
  TunnelArtifactApplyState get state => $_getN(0);
  @$pb.TagNumber(1)
  set state(TunnelArtifactApplyState v) {
    $_setField(1, v);
  }

  @$pb.TagNumber(1)
  $core.bool hasState() => $_has(0);
  @$pb.TagNumber(1)
  void clearState() => $_clearField(1);

  @$pb.TagNumber(2)
  $0.StateVersion get targetCoreStateVersion => $_getN(1);
  @$pb.TagNumber(2)
  set targetCoreStateVersion($0.StateVersion v) {
    $_setField(2, v);
  }

  @$pb.TagNumber(2)
  $core.bool hasTargetCoreStateVersion() => $_has(1);
  @$pb.TagNumber(2)
  void clearTargetCoreStateVersion() => $_clearField(2);
  @$pb.TagNumber(2)
  $0.StateVersion ensureTargetCoreStateVersion() => $_ensure(1);

  @$pb.TagNumber(3)
  $0.StateVersion get appliedCoreStateVersion => $_getN(2);
  @$pb.TagNumber(3)
  set appliedCoreStateVersion($0.StateVersion v) {
    $_setField(3, v);
  }

  @$pb.TagNumber(3)
  $core.bool hasAppliedCoreStateVersion() => $_has(2);
  @$pb.TagNumber(3)
  void clearAppliedCoreStateVersion() => $_clearField(3);
  @$pb.TagNumber(3)
  $0.StateVersion ensureAppliedCoreStateVersion() => $_ensure(2);

  @$pb.TagNumber(4)
  TunnelArtifactIdentity get desiredArtifact => $_getN(3);
  @$pb.TagNumber(4)
  set desiredArtifact(TunnelArtifactIdentity v) {
    $_setField(4, v);
  }

  @$pb.TagNumber(4)
  $core.bool hasDesiredArtifact() => $_has(3);
  @$pb.TagNumber(4)
  void clearDesiredArtifact() => $_clearField(4);
  @$pb.TagNumber(4)
  TunnelArtifactIdentity ensureDesiredArtifact() => $_ensure(3);

  @$pb.TagNumber(5)
  TunnelArtifactIdentity get appliedArtifact => $_getN(4);
  @$pb.TagNumber(5)
  set appliedArtifact(TunnelArtifactIdentity v) {
    $_setField(5, v);
  }

  @$pb.TagNumber(5)
  $core.bool hasAppliedArtifact() => $_has(4);
  @$pb.TagNumber(5)
  void clearAppliedArtifact() => $_clearField(5);
  @$pb.TagNumber(5)
  TunnelArtifactIdentity ensureAppliedArtifact() => $_ensure(4);

  @$pb.TagNumber(6)
  $0.StructuredError get failure => $_getN(5);
  @$pb.TagNumber(6)
  set failure($0.StructuredError v) {
    $_setField(6, v);
  }

  @$pb.TagNumber(6)
  $core.bool hasFailure() => $_has(5);
  @$pb.TagNumber(6)
  void clearFailure() => $_clearField(6);
  @$pb.TagNumber(6)
  $0.StructuredError ensureFailure() => $_ensure(5);

  @$pb.TagNumber(7)
  $core.bool get recoveryRequired => $_getBF(6);
  @$pb.TagNumber(7)
  set recoveryRequired($core.bool v) {
    $_setBool(6, v);
  }

  @$pb.TagNumber(7)
  $core.bool hasRecoveryRequired() => $_has(6);
  @$pb.TagNumber(7)
  void clearRecoveryRequired() => $_clearField(7);
}

/// TunnelLifecycleSnapshot contains only Host-durable intent and its derived
/// platform-independent lifecycle. session must select exactly one of absent,
/// session, or corrupt; a corrupt identity is the sole corruption authority.
class TunnelLifecycleSnapshot extends $pb.GeneratedMessage {
  factory TunnelLifecycleSnapshot({
    TunnelLifecycleState? state,
    TunnelSessionExpectation? session,
    HostStateVersion? hostStateVersion,
    $core.String? profileId,
    TunnelArtifactApplySnapshot? artifactApply,
    $0.StructuredError? failure,
  }) {
    final $result = create();
    if (state != null) {
      $result.state = state;
    }
    if (session != null) {
      $result.session = session;
    }
    if (hostStateVersion != null) {
      $result.hostStateVersion = hostStateVersion;
    }
    if (profileId != null) {
      $result.profileId = profileId;
    }
    if (artifactApply != null) {
      $result.artifactApply = artifactApply;
    }
    if (failure != null) {
      $result.failure = failure;
    }
    return $result;
  }
  TunnelLifecycleSnapshot._() : super();
  factory TunnelLifecycleSnapshot.fromBuffer($core.List<$core.int> i,
          [$pb.ExtensionRegistry r = $pb.ExtensionRegistry.EMPTY]) =>
      create()..mergeFromBuffer(i, r);
  factory TunnelLifecycleSnapshot.fromJson($core.String i,
          [$pb.ExtensionRegistry r = $pb.ExtensionRegistry.EMPTY]) =>
      create()..mergeFromJson(i, r);

  static final $pb.BuilderInfo _i = $pb.BuilderInfo(
      _omitMessageNames ? '' : 'TunnelLifecycleSnapshot',
      package: const $pb.PackageName(_omitMessageNames ? '' : 'netpilot.v1'),
      createEmptyInstance: create)
    ..e<TunnelLifecycleState>(
        1, _omitFieldNames ? '' : 'state', $pb.PbFieldType.OE,
        defaultOrMaker: TunnelLifecycleState.TUNNEL_LIFECYCLE_STATE_UNSPECIFIED,
        valueOf: TunnelLifecycleState.valueOf,
        enumValues: TunnelLifecycleState.values)
    ..aOM<TunnelSessionExpectation>(2, _omitFieldNames ? '' : 'session',
        subBuilder: TunnelSessionExpectation.create)
    ..aOM<HostStateVersion>(3, _omitFieldNames ? '' : 'hostStateVersion',
        subBuilder: HostStateVersion.create)
    ..aOS(4, _omitFieldNames ? '' : 'profileId')
    ..aOM<TunnelArtifactApplySnapshot>(
        5, _omitFieldNames ? '' : 'artifactApply',
        subBuilder: TunnelArtifactApplySnapshot.create)
    ..aOM<$0.StructuredError>(6, _omitFieldNames ? '' : 'failure',
        subBuilder: $0.StructuredError.create)
    ..hasRequiredFields = false;

  @$core.Deprecated('Using this can add significant overhead to your binary. '
      'Use [GeneratedMessageGenericExtensions.deepCopy] instead. '
      'Will be removed in next major version')
  TunnelLifecycleSnapshot clone() =>
      TunnelLifecycleSnapshot()..mergeFromMessage(this);
  @$core.Deprecated('Using this can add significant overhead to your binary. '
      'Use [GeneratedMessageGenericExtensions.rebuild] instead. '
      'Will be removed in next major version')
  TunnelLifecycleSnapshot copyWith(
          void Function(TunnelLifecycleSnapshot) updates) =>
      super.copyWith((message) => updates(message as TunnelLifecycleSnapshot))
          as TunnelLifecycleSnapshot;

  $pb.BuilderInfo get info_ => _i;

  @$core.pragma('dart2js:noInline')
  static TunnelLifecycleSnapshot create() => TunnelLifecycleSnapshot._();
  TunnelLifecycleSnapshot createEmptyInstance() => create();
  static $pb.PbList<TunnelLifecycleSnapshot> createRepeated() =>
      $pb.PbList<TunnelLifecycleSnapshot>();
  @$core.pragma('dart2js:noInline')
  static TunnelLifecycleSnapshot getDefault() => _defaultInstance ??=
      $pb.GeneratedMessage.$_defaultFor<TunnelLifecycleSnapshot>(create);
  static TunnelLifecycleSnapshot? _defaultInstance;

  @$pb.TagNumber(1)
  TunnelLifecycleState get state => $_getN(0);
  @$pb.TagNumber(1)
  set state(TunnelLifecycleState v) {
    $_setField(1, v);
  }

  @$pb.TagNumber(1)
  $core.bool hasState() => $_has(0);
  @$pb.TagNumber(1)
  void clearState() => $_clearField(1);

  @$pb.TagNumber(2)
  TunnelSessionExpectation get session => $_getN(1);
  @$pb.TagNumber(2)
  set session(TunnelSessionExpectation v) {
    $_setField(2, v);
  }

  @$pb.TagNumber(2)
  $core.bool hasSession() => $_has(1);
  @$pb.TagNumber(2)
  void clearSession() => $_clearField(2);
  @$pb.TagNumber(2)
  TunnelSessionExpectation ensureSession() => $_ensure(1);

  @$pb.TagNumber(3)
  HostStateVersion get hostStateVersion => $_getN(2);
  @$pb.TagNumber(3)
  set hostStateVersion(HostStateVersion v) {
    $_setField(3, v);
  }

  @$pb.TagNumber(3)
  $core.bool hasHostStateVersion() => $_has(2);
  @$pb.TagNumber(3)
  void clearHostStateVersion() => $_clearField(3);
  @$pb.TagNumber(3)
  HostStateVersion ensureHostStateVersion() => $_ensure(2);

  @$pb.TagNumber(4)
  $core.String get profileId => $_getSZ(3);
  @$pb.TagNumber(4)
  set profileId($core.String v) {
    $_setString(3, v);
  }

  @$pb.TagNumber(4)
  $core.bool hasProfileId() => $_has(3);
  @$pb.TagNumber(4)
  void clearProfileId() => $_clearField(4);

  @$pb.TagNumber(5)
  TunnelArtifactApplySnapshot get artifactApply => $_getN(4);
  @$pb.TagNumber(5)
  set artifactApply(TunnelArtifactApplySnapshot v) {
    $_setField(5, v);
  }

  @$pb.TagNumber(5)
  $core.bool hasArtifactApply() => $_has(4);
  @$pb.TagNumber(5)
  void clearArtifactApply() => $_clearField(5);
  @$pb.TagNumber(5)
  TunnelArtifactApplySnapshot ensureArtifactApply() => $_ensure(4);

  @$pb.TagNumber(6)
  $0.StructuredError get failure => $_getN(5);
  @$pb.TagNumber(6)
  set failure($0.StructuredError v) {
    $_setField(6, v);
  }

  @$pb.TagNumber(6)
  $core.bool hasFailure() => $_has(5);
  @$pb.TagNumber(6)
  void clearFailure() => $_clearField(6);
  @$pb.TagNumber(6)
  $0.StructuredError ensureFailure() => $_ensure(5);
}

class TunnelControlEndpoint extends $pb.GeneratedMessage {
  factory TunnelControlEndpoint({
    $core.String? host,
    $core.int? port,
  }) {
    final $result = create();
    if (host != null) {
      $result.host = host;
    }
    if (port != null) {
      $result.port = port;
    }
    return $result;
  }
  TunnelControlEndpoint._() : super();
  factory TunnelControlEndpoint.fromBuffer($core.List<$core.int> i,
          [$pb.ExtensionRegistry r = $pb.ExtensionRegistry.EMPTY]) =>
      create()..mergeFromBuffer(i, r);
  factory TunnelControlEndpoint.fromJson($core.String i,
          [$pb.ExtensionRegistry r = $pb.ExtensionRegistry.EMPTY]) =>
      create()..mergeFromJson(i, r);

  static final $pb.BuilderInfo _i = $pb.BuilderInfo(
      _omitMessageNames ? '' : 'TunnelControlEndpoint',
      package: const $pb.PackageName(_omitMessageNames ? '' : 'netpilot.v1'),
      createEmptyInstance: create)
    ..aOS(1, _omitFieldNames ? '' : 'host')
    ..a<$core.int>(2, _omitFieldNames ? '' : 'port', $pb.PbFieldType.OU3)
    ..hasRequiredFields = false;

  @$core.Deprecated('Using this can add significant overhead to your binary. '
      'Use [GeneratedMessageGenericExtensions.deepCopy] instead. '
      'Will be removed in next major version')
  TunnelControlEndpoint clone() =>
      TunnelControlEndpoint()..mergeFromMessage(this);
  @$core.Deprecated('Using this can add significant overhead to your binary. '
      'Use [GeneratedMessageGenericExtensions.rebuild] instead. '
      'Will be removed in next major version')
  TunnelControlEndpoint copyWith(
          void Function(TunnelControlEndpoint) updates) =>
      super.copyWith((message) => updates(message as TunnelControlEndpoint))
          as TunnelControlEndpoint;

  $pb.BuilderInfo get info_ => _i;

  @$core.pragma('dart2js:noInline')
  static TunnelControlEndpoint create() => TunnelControlEndpoint._();
  TunnelControlEndpoint createEmptyInstance() => create();
  static $pb.PbList<TunnelControlEndpoint> createRepeated() =>
      $pb.PbList<TunnelControlEndpoint>();
  @$core.pragma('dart2js:noInline')
  static TunnelControlEndpoint getDefault() => _defaultInstance ??=
      $pb.GeneratedMessage.$_defaultFor<TunnelControlEndpoint>(create);
  static TunnelControlEndpoint? _defaultInstance;

  @$pb.TagNumber(1)
  $core.String get host => $_getSZ(0);
  @$pb.TagNumber(1)
  set host($core.String v) {
    $_setString(0, v);
  }

  @$pb.TagNumber(1)
  $core.bool hasHost() => $_has(0);
  @$pb.TagNumber(1)
  void clearHost() => $_clearField(1);

  @$pb.TagNumber(2)
  $core.int get port => $_getIZ(1);
  @$pb.TagNumber(2)
  set port($core.int v) {
    $_setUnsignedInt32(1, v);
  }

  @$pb.TagNumber(2)
  $core.bool hasPort() => $_has(1);
  @$pb.TagNumber(2)
  void clearPort() => $_clearField(2);
}

class TunnelTransitionSnapshot extends $pb.GeneratedMessage {
  factory TunnelTransitionSnapshot({
    TunnelTransitionPhase? phase,
    $fixnum.Int64? startedUnixMs,
    $fixnum.Int64? elapsedMs,
    $fixnum.Int64? timeoutMs,
  }) {
    final $result = create();
    if (phase != null) {
      $result.phase = phase;
    }
    if (startedUnixMs != null) {
      $result.startedUnixMs = startedUnixMs;
    }
    if (elapsedMs != null) {
      $result.elapsedMs = elapsedMs;
    }
    if (timeoutMs != null) {
      $result.timeoutMs = timeoutMs;
    }
    return $result;
  }
  TunnelTransitionSnapshot._() : super();
  factory TunnelTransitionSnapshot.fromBuffer($core.List<$core.int> i,
          [$pb.ExtensionRegistry r = $pb.ExtensionRegistry.EMPTY]) =>
      create()..mergeFromBuffer(i, r);
  factory TunnelTransitionSnapshot.fromJson($core.String i,
          [$pb.ExtensionRegistry r = $pb.ExtensionRegistry.EMPTY]) =>
      create()..mergeFromJson(i, r);

  static final $pb.BuilderInfo _i = $pb.BuilderInfo(
      _omitMessageNames ? '' : 'TunnelTransitionSnapshot',
      package: const $pb.PackageName(_omitMessageNames ? '' : 'netpilot.v1'),
      createEmptyInstance: create)
    ..e<TunnelTransitionPhase>(
        1, _omitFieldNames ? '' : 'phase', $pb.PbFieldType.OE,
        defaultOrMaker:
            TunnelTransitionPhase.TUNNEL_TRANSITION_PHASE_UNSPECIFIED,
        valueOf: TunnelTransitionPhase.valueOf,
        enumValues: TunnelTransitionPhase.values)
    ..aInt64(2, _omitFieldNames ? '' : 'startedUnixMs')
    ..a<$fixnum.Int64>(
        3, _omitFieldNames ? '' : 'elapsedMs', $pb.PbFieldType.OU6,
        defaultOrMaker: $fixnum.Int64.ZERO)
    ..a<$fixnum.Int64>(
        4, _omitFieldNames ? '' : 'timeoutMs', $pb.PbFieldType.OU6,
        defaultOrMaker: $fixnum.Int64.ZERO)
    ..hasRequiredFields = false;

  @$core.Deprecated('Using this can add significant overhead to your binary. '
      'Use [GeneratedMessageGenericExtensions.deepCopy] instead. '
      'Will be removed in next major version')
  TunnelTransitionSnapshot clone() =>
      TunnelTransitionSnapshot()..mergeFromMessage(this);
  @$core.Deprecated('Using this can add significant overhead to your binary. '
      'Use [GeneratedMessageGenericExtensions.rebuild] instead. '
      'Will be removed in next major version')
  TunnelTransitionSnapshot copyWith(
          void Function(TunnelTransitionSnapshot) updates) =>
      super.copyWith((message) => updates(message as TunnelTransitionSnapshot))
          as TunnelTransitionSnapshot;

  $pb.BuilderInfo get info_ => _i;

  @$core.pragma('dart2js:noInline')
  static TunnelTransitionSnapshot create() => TunnelTransitionSnapshot._();
  TunnelTransitionSnapshot createEmptyInstance() => create();
  static $pb.PbList<TunnelTransitionSnapshot> createRepeated() =>
      $pb.PbList<TunnelTransitionSnapshot>();
  @$core.pragma('dart2js:noInline')
  static TunnelTransitionSnapshot getDefault() => _defaultInstance ??=
      $pb.GeneratedMessage.$_defaultFor<TunnelTransitionSnapshot>(create);
  static TunnelTransitionSnapshot? _defaultInstance;

  @$pb.TagNumber(1)
  TunnelTransitionPhase get phase => $_getN(0);
  @$pb.TagNumber(1)
  set phase(TunnelTransitionPhase v) {
    $_setField(1, v);
  }

  @$pb.TagNumber(1)
  $core.bool hasPhase() => $_has(0);
  @$pb.TagNumber(1)
  void clearPhase() => $_clearField(1);

  @$pb.TagNumber(2)
  $fixnum.Int64 get startedUnixMs => $_getI64(1);
  @$pb.TagNumber(2)
  set startedUnixMs($fixnum.Int64 v) {
    $_setInt64(1, v);
  }

  @$pb.TagNumber(2)
  $core.bool hasStartedUnixMs() => $_has(1);
  @$pb.TagNumber(2)
  void clearStartedUnixMs() => $_clearField(2);

  @$pb.TagNumber(3)
  $fixnum.Int64 get elapsedMs => $_getI64(2);
  @$pb.TagNumber(3)
  set elapsedMs($fixnum.Int64 v) {
    $_setInt64(2, v);
  }

  @$pb.TagNumber(3)
  $core.bool hasElapsedMs() => $_has(2);
  @$pb.TagNumber(3)
  void clearElapsedMs() => $_clearField(3);

  @$pb.TagNumber(4)
  $fixnum.Int64 get timeoutMs => $_getI64(3);
  @$pb.TagNumber(4)
  set timeoutMs($fixnum.Int64 v) {
    $_setInt64(3, v);
  }

  @$pb.TagNumber(4)
  $core.bool hasTimeoutMs() => $_has(3);
  @$pb.TagNumber(4)
  void clearTimeoutMs() => $_clearField(4);
}

class TunnelRuntimeEvent extends $pb.GeneratedMessage {
  factory TunnelRuntimeEvent({
    TunnelRuntimeEventKind? kind,
    $fixnum.Int64? observedUnixMs,
    TunnelLifecycleState? lifecycleState,
    $core.String? detail,
  }) {
    final $result = create();
    if (kind != null) {
      $result.kind = kind;
    }
    if (observedUnixMs != null) {
      $result.observedUnixMs = observedUnixMs;
    }
    if (lifecycleState != null) {
      $result.lifecycleState = lifecycleState;
    }
    if (detail != null) {
      $result.detail = detail;
    }
    return $result;
  }
  TunnelRuntimeEvent._() : super();
  factory TunnelRuntimeEvent.fromBuffer($core.List<$core.int> i,
          [$pb.ExtensionRegistry r = $pb.ExtensionRegistry.EMPTY]) =>
      create()..mergeFromBuffer(i, r);
  factory TunnelRuntimeEvent.fromJson($core.String i,
          [$pb.ExtensionRegistry r = $pb.ExtensionRegistry.EMPTY]) =>
      create()..mergeFromJson(i, r);

  static final $pb.BuilderInfo _i = $pb.BuilderInfo(
      _omitMessageNames ? '' : 'TunnelRuntimeEvent',
      package: const $pb.PackageName(_omitMessageNames ? '' : 'netpilot.v1'),
      createEmptyInstance: create)
    ..e<TunnelRuntimeEventKind>(
        1, _omitFieldNames ? '' : 'kind', $pb.PbFieldType.OE,
        defaultOrMaker:
            TunnelRuntimeEventKind.TUNNEL_RUNTIME_EVENT_KIND_UNSPECIFIED,
        valueOf: TunnelRuntimeEventKind.valueOf,
        enumValues: TunnelRuntimeEventKind.values)
    ..aInt64(2, _omitFieldNames ? '' : 'observedUnixMs')
    ..e<TunnelLifecycleState>(
        3, _omitFieldNames ? '' : 'lifecycleState', $pb.PbFieldType.OE,
        defaultOrMaker: TunnelLifecycleState.TUNNEL_LIFECYCLE_STATE_UNSPECIFIED,
        valueOf: TunnelLifecycleState.valueOf,
        enumValues: TunnelLifecycleState.values)
    ..aOS(4, _omitFieldNames ? '' : 'detail')
    ..hasRequiredFields = false;

  @$core.Deprecated('Using this can add significant overhead to your binary. '
      'Use [GeneratedMessageGenericExtensions.deepCopy] instead. '
      'Will be removed in next major version')
  TunnelRuntimeEvent clone() => TunnelRuntimeEvent()..mergeFromMessage(this);
  @$core.Deprecated('Using this can add significant overhead to your binary. '
      'Use [GeneratedMessageGenericExtensions.rebuild] instead. '
      'Will be removed in next major version')
  TunnelRuntimeEvent copyWith(void Function(TunnelRuntimeEvent) updates) =>
      super.copyWith((message) => updates(message as TunnelRuntimeEvent))
          as TunnelRuntimeEvent;

  $pb.BuilderInfo get info_ => _i;

  @$core.pragma('dart2js:noInline')
  static TunnelRuntimeEvent create() => TunnelRuntimeEvent._();
  TunnelRuntimeEvent createEmptyInstance() => create();
  static $pb.PbList<TunnelRuntimeEvent> createRepeated() =>
      $pb.PbList<TunnelRuntimeEvent>();
  @$core.pragma('dart2js:noInline')
  static TunnelRuntimeEvent getDefault() => _defaultInstance ??=
      $pb.GeneratedMessage.$_defaultFor<TunnelRuntimeEvent>(create);
  static TunnelRuntimeEvent? _defaultInstance;

  @$pb.TagNumber(1)
  TunnelRuntimeEventKind get kind => $_getN(0);
  @$pb.TagNumber(1)
  set kind(TunnelRuntimeEventKind v) {
    $_setField(1, v);
  }

  @$pb.TagNumber(1)
  $core.bool hasKind() => $_has(0);
  @$pb.TagNumber(1)
  void clearKind() => $_clearField(1);

  @$pb.TagNumber(2)
  $fixnum.Int64 get observedUnixMs => $_getI64(1);
  @$pb.TagNumber(2)
  set observedUnixMs($fixnum.Int64 v) {
    $_setInt64(1, v);
  }

  @$pb.TagNumber(2)
  $core.bool hasObservedUnixMs() => $_has(1);
  @$pb.TagNumber(2)
  void clearObservedUnixMs() => $_clearField(2);

  @$pb.TagNumber(3)
  TunnelLifecycleState get lifecycleState => $_getN(2);
  @$pb.TagNumber(3)
  set lifecycleState(TunnelLifecycleState v) {
    $_setField(3, v);
  }

  @$pb.TagNumber(3)
  $core.bool hasLifecycleState() => $_has(2);
  @$pb.TagNumber(3)
  void clearLifecycleState() => $_clearField(3);

  @$pb.TagNumber(4)
  $core.String get detail => $_getSZ(3);
  @$pb.TagNumber(4)
  set detail($core.String v) {
    $_setString(3, v);
  }

  @$pb.TagNumber(4)
  $core.bool hasDetail() => $_has(3);
  @$pb.TagNumber(4)
  void clearDetail() => $_clearField(4);
}

/// TunnelRuntimeSnapshot is one process-local observation. observed_unix_ms is
/// the observation clock and must never be compared with or substituted for the
/// durable TunnelSessionCursor.updated_unix_ms value.
class TunnelRuntimeSnapshot extends $pb.GeneratedMessage {
  factory TunnelRuntimeSnapshot({
    $core.bool? hostRuntimeActive,
    $core.bool? ingressActive,
    $core.bool? controlEndpointActive,
    $core.bool? nativeOwnerConfirmed,
    TunnelControlEndpoint? controlEndpoint,
    RuntimeMonitorStatus? monitor,
    $core.Iterable<TunnelRuntimeEvent>? events,
    $fixnum.Int64? observedUnixMs,
    $fixnum.Int64? activeSinceUnixMs,
    $fixnum.Int64? activeElapsedMs,
    TunnelTransitionSnapshot? transition,
  }) {
    final $result = create();
    if (hostRuntimeActive != null) {
      $result.hostRuntimeActive = hostRuntimeActive;
    }
    if (ingressActive != null) {
      $result.ingressActive = ingressActive;
    }
    if (controlEndpointActive != null) {
      $result.controlEndpointActive = controlEndpointActive;
    }
    if (nativeOwnerConfirmed != null) {
      $result.nativeOwnerConfirmed = nativeOwnerConfirmed;
    }
    if (controlEndpoint != null) {
      $result.controlEndpoint = controlEndpoint;
    }
    if (monitor != null) {
      $result.monitor = monitor;
    }
    if (events != null) {
      $result.events.addAll(events);
    }
    if (observedUnixMs != null) {
      $result.observedUnixMs = observedUnixMs;
    }
    if (activeSinceUnixMs != null) {
      $result.activeSinceUnixMs = activeSinceUnixMs;
    }
    if (activeElapsedMs != null) {
      $result.activeElapsedMs = activeElapsedMs;
    }
    if (transition != null) {
      $result.transition = transition;
    }
    return $result;
  }
  TunnelRuntimeSnapshot._() : super();
  factory TunnelRuntimeSnapshot.fromBuffer($core.List<$core.int> i,
          [$pb.ExtensionRegistry r = $pb.ExtensionRegistry.EMPTY]) =>
      create()..mergeFromBuffer(i, r);
  factory TunnelRuntimeSnapshot.fromJson($core.String i,
          [$pb.ExtensionRegistry r = $pb.ExtensionRegistry.EMPTY]) =>
      create()..mergeFromJson(i, r);

  static final $pb.BuilderInfo _i = $pb.BuilderInfo(
      _omitMessageNames ? '' : 'TunnelRuntimeSnapshot',
      package: const $pb.PackageName(_omitMessageNames ? '' : 'netpilot.v1'),
      createEmptyInstance: create)
    ..aOB(1, _omitFieldNames ? '' : 'hostRuntimeActive')
    ..aOB(2, _omitFieldNames ? '' : 'ingressActive')
    ..aOB(3, _omitFieldNames ? '' : 'controlEndpointActive')
    ..aOB(4, _omitFieldNames ? '' : 'nativeOwnerConfirmed')
    ..aOM<TunnelControlEndpoint>(5, _omitFieldNames ? '' : 'controlEndpoint',
        subBuilder: TunnelControlEndpoint.create)
    ..aOM<RuntimeMonitorStatus>(6, _omitFieldNames ? '' : 'monitor',
        subBuilder: RuntimeMonitorStatus.create)
    ..pc<TunnelRuntimeEvent>(
        7, _omitFieldNames ? '' : 'events', $pb.PbFieldType.PM,
        subBuilder: TunnelRuntimeEvent.create)
    ..aInt64(8, _omitFieldNames ? '' : 'observedUnixMs')
    ..aInt64(9, _omitFieldNames ? '' : 'activeSinceUnixMs')
    ..a<$fixnum.Int64>(
        10, _omitFieldNames ? '' : 'activeElapsedMs', $pb.PbFieldType.OU6,
        defaultOrMaker: $fixnum.Int64.ZERO)
    ..aOM<TunnelTransitionSnapshot>(11, _omitFieldNames ? '' : 'transition',
        subBuilder: TunnelTransitionSnapshot.create)
    ..hasRequiredFields = false;

  @$core.Deprecated('Using this can add significant overhead to your binary. '
      'Use [GeneratedMessageGenericExtensions.deepCopy] instead. '
      'Will be removed in next major version')
  TunnelRuntimeSnapshot clone() =>
      TunnelRuntimeSnapshot()..mergeFromMessage(this);
  @$core.Deprecated('Using this can add significant overhead to your binary. '
      'Use [GeneratedMessageGenericExtensions.rebuild] instead. '
      'Will be removed in next major version')
  TunnelRuntimeSnapshot copyWith(
          void Function(TunnelRuntimeSnapshot) updates) =>
      super.copyWith((message) => updates(message as TunnelRuntimeSnapshot))
          as TunnelRuntimeSnapshot;

  $pb.BuilderInfo get info_ => _i;

  @$core.pragma('dart2js:noInline')
  static TunnelRuntimeSnapshot create() => TunnelRuntimeSnapshot._();
  TunnelRuntimeSnapshot createEmptyInstance() => create();
  static $pb.PbList<TunnelRuntimeSnapshot> createRepeated() =>
      $pb.PbList<TunnelRuntimeSnapshot>();
  @$core.pragma('dart2js:noInline')
  static TunnelRuntimeSnapshot getDefault() => _defaultInstance ??=
      $pb.GeneratedMessage.$_defaultFor<TunnelRuntimeSnapshot>(create);
  static TunnelRuntimeSnapshot? _defaultInstance;

  @$pb.TagNumber(1)
  $core.bool get hostRuntimeActive => $_getBF(0);
  @$pb.TagNumber(1)
  set hostRuntimeActive($core.bool v) {
    $_setBool(0, v);
  }

  @$pb.TagNumber(1)
  $core.bool hasHostRuntimeActive() => $_has(0);
  @$pb.TagNumber(1)
  void clearHostRuntimeActive() => $_clearField(1);

  @$pb.TagNumber(2)
  $core.bool get ingressActive => $_getBF(1);
  @$pb.TagNumber(2)
  set ingressActive($core.bool v) {
    $_setBool(1, v);
  }

  @$pb.TagNumber(2)
  $core.bool hasIngressActive() => $_has(1);
  @$pb.TagNumber(2)
  void clearIngressActive() => $_clearField(2);

  @$pb.TagNumber(3)
  $core.bool get controlEndpointActive => $_getBF(2);
  @$pb.TagNumber(3)
  set controlEndpointActive($core.bool v) {
    $_setBool(2, v);
  }

  @$pb.TagNumber(3)
  $core.bool hasControlEndpointActive() => $_has(2);
  @$pb.TagNumber(3)
  void clearControlEndpointActive() => $_clearField(3);

  @$pb.TagNumber(4)
  $core.bool get nativeOwnerConfirmed => $_getBF(3);
  @$pb.TagNumber(4)
  set nativeOwnerConfirmed($core.bool v) {
    $_setBool(3, v);
  }

  @$pb.TagNumber(4)
  $core.bool hasNativeOwnerConfirmed() => $_has(3);
  @$pb.TagNumber(4)
  void clearNativeOwnerConfirmed() => $_clearField(4);

  @$pb.TagNumber(5)
  TunnelControlEndpoint get controlEndpoint => $_getN(4);
  @$pb.TagNumber(5)
  set controlEndpoint(TunnelControlEndpoint v) {
    $_setField(5, v);
  }

  @$pb.TagNumber(5)
  $core.bool hasControlEndpoint() => $_has(4);
  @$pb.TagNumber(5)
  void clearControlEndpoint() => $_clearField(5);
  @$pb.TagNumber(5)
  TunnelControlEndpoint ensureControlEndpoint() => $_ensure(4);

  @$pb.TagNumber(6)
  RuntimeMonitorStatus get monitor => $_getN(5);
  @$pb.TagNumber(6)
  set monitor(RuntimeMonitorStatus v) {
    $_setField(6, v);
  }

  @$pb.TagNumber(6)
  $core.bool hasMonitor() => $_has(5);
  @$pb.TagNumber(6)
  void clearMonitor() => $_clearField(6);
  @$pb.TagNumber(6)
  RuntimeMonitorStatus ensureMonitor() => $_ensure(5);

  @$pb.TagNumber(7)
  $pb.PbList<TunnelRuntimeEvent> get events => $_getList(6);

  @$pb.TagNumber(8)
  $fixnum.Int64 get observedUnixMs => $_getI64(7);
  @$pb.TagNumber(8)
  set observedUnixMs($fixnum.Int64 v) {
    $_setInt64(7, v);
  }

  @$pb.TagNumber(8)
  $core.bool hasObservedUnixMs() => $_has(7);
  @$pb.TagNumber(8)
  void clearObservedUnixMs() => $_clearField(8);

  @$pb.TagNumber(9)
  $fixnum.Int64 get activeSinceUnixMs => $_getI64(8);
  @$pb.TagNumber(9)
  set activeSinceUnixMs($fixnum.Int64 v) {
    $_setInt64(8, v);
  }

  @$pb.TagNumber(9)
  $core.bool hasActiveSinceUnixMs() => $_has(8);
  @$pb.TagNumber(9)
  void clearActiveSinceUnixMs() => $_clearField(9);

  @$pb.TagNumber(10)
  $fixnum.Int64 get activeElapsedMs => $_getI64(9);
  @$pb.TagNumber(10)
  set activeElapsedMs($fixnum.Int64 v) {
    $_setInt64(9, v);
  }

  @$pb.TagNumber(10)
  $core.bool hasActiveElapsedMs() => $_has(9);
  @$pb.TagNumber(10)
  void clearActiveElapsedMs() => $_clearField(10);

  @$pb.TagNumber(11)
  TunnelTransitionSnapshot get transition => $_getN(10);
  @$pb.TagNumber(11)
  set transition(TunnelTransitionSnapshot v) {
    $_setField(11, v);
  }

  @$pb.TagNumber(11)
  $core.bool hasTransition() => $_has(10);
  @$pb.TagNumber(11)
  void clearTransition() => $_clearField(11);
  @$pb.TagNumber(11)
  TunnelTransitionSnapshot ensureTransition() => $_ensure(10);
}

class TunnelStatusRequest extends $pb.GeneratedMessage {
  factory TunnelStatusRequest() => create();
  TunnelStatusRequest._() : super();
  factory TunnelStatusRequest.fromBuffer($core.List<$core.int> i,
          [$pb.ExtensionRegistry r = $pb.ExtensionRegistry.EMPTY]) =>
      create()..mergeFromBuffer(i, r);
  factory TunnelStatusRequest.fromJson($core.String i,
          [$pb.ExtensionRegistry r = $pb.ExtensionRegistry.EMPTY]) =>
      create()..mergeFromJson(i, r);

  static final $pb.BuilderInfo _i = $pb.BuilderInfo(
      _omitMessageNames ? '' : 'TunnelStatusRequest',
      package: const $pb.PackageName(_omitMessageNames ? '' : 'netpilot.v1'),
      createEmptyInstance: create)
    ..hasRequiredFields = false;

  @$core.Deprecated('Using this can add significant overhead to your binary. '
      'Use [GeneratedMessageGenericExtensions.deepCopy] instead. '
      'Will be removed in next major version')
  TunnelStatusRequest clone() => TunnelStatusRequest()..mergeFromMessage(this);
  @$core.Deprecated('Using this can add significant overhead to your binary. '
      'Use [GeneratedMessageGenericExtensions.rebuild] instead. '
      'Will be removed in next major version')
  TunnelStatusRequest copyWith(void Function(TunnelStatusRequest) updates) =>
      super.copyWith((message) => updates(message as TunnelStatusRequest))
          as TunnelStatusRequest;

  $pb.BuilderInfo get info_ => _i;

  @$core.pragma('dart2js:noInline')
  static TunnelStatusRequest create() => TunnelStatusRequest._();
  TunnelStatusRequest createEmptyInstance() => create();
  static $pb.PbList<TunnelStatusRequest> createRepeated() =>
      $pb.PbList<TunnelStatusRequest>();
  @$core.pragma('dart2js:noInline')
  static TunnelStatusRequest getDefault() => _defaultInstance ??=
      $pb.GeneratedMessage.$_defaultFor<TunnelStatusRequest>(create);
  static TunnelStatusRequest? _defaultInstance;
}

/// OP214 intentionally contains no platform diagnostics. Durable lifecycle and
/// volatile runtime evidence remain separate typed sections with explicit owners.
class TunnelStatusResponse extends $pb.GeneratedMessage {
  factory TunnelStatusResponse({
    TunnelLifecycleSnapshot? lifecycle,
    TunnelRuntimeSnapshot? runtime,
  }) {
    final $result = create();
    if (lifecycle != null) {
      $result.lifecycle = lifecycle;
    }
    if (runtime != null) {
      $result.runtime = runtime;
    }
    return $result;
  }
  TunnelStatusResponse._() : super();
  factory TunnelStatusResponse.fromBuffer($core.List<$core.int> i,
          [$pb.ExtensionRegistry r = $pb.ExtensionRegistry.EMPTY]) =>
      create()..mergeFromBuffer(i, r);
  factory TunnelStatusResponse.fromJson($core.String i,
          [$pb.ExtensionRegistry r = $pb.ExtensionRegistry.EMPTY]) =>
      create()..mergeFromJson(i, r);

  static final $pb.BuilderInfo _i = $pb.BuilderInfo(
      _omitMessageNames ? '' : 'TunnelStatusResponse',
      package: const $pb.PackageName(_omitMessageNames ? '' : 'netpilot.v1'),
      createEmptyInstance: create)
    ..aOM<TunnelLifecycleSnapshot>(1, _omitFieldNames ? '' : 'lifecycle',
        subBuilder: TunnelLifecycleSnapshot.create)
    ..aOM<TunnelRuntimeSnapshot>(2, _omitFieldNames ? '' : 'runtime',
        subBuilder: TunnelRuntimeSnapshot.create)
    ..hasRequiredFields = false;

  @$core.Deprecated('Using this can add significant overhead to your binary. '
      'Use [GeneratedMessageGenericExtensions.deepCopy] instead. '
      'Will be removed in next major version')
  TunnelStatusResponse clone() =>
      TunnelStatusResponse()..mergeFromMessage(this);
  @$core.Deprecated('Using this can add significant overhead to your binary. '
      'Use [GeneratedMessageGenericExtensions.rebuild] instead. '
      'Will be removed in next major version')
  TunnelStatusResponse copyWith(void Function(TunnelStatusResponse) updates) =>
      super.copyWith((message) => updates(message as TunnelStatusResponse))
          as TunnelStatusResponse;

  $pb.BuilderInfo get info_ => _i;

  @$core.pragma('dart2js:noInline')
  static TunnelStatusResponse create() => TunnelStatusResponse._();
  TunnelStatusResponse createEmptyInstance() => create();
  static $pb.PbList<TunnelStatusResponse> createRepeated() =>
      $pb.PbList<TunnelStatusResponse>();
  @$core.pragma('dart2js:noInline')
  static TunnelStatusResponse getDefault() => _defaultInstance ??=
      $pb.GeneratedMessage.$_defaultFor<TunnelStatusResponse>(create);
  static TunnelStatusResponse? _defaultInstance;

  @$pb.TagNumber(1)
  TunnelLifecycleSnapshot get lifecycle => $_getN(0);
  @$pb.TagNumber(1)
  set lifecycle(TunnelLifecycleSnapshot v) {
    $_setField(1, v);
  }

  @$pb.TagNumber(1)
  $core.bool hasLifecycle() => $_has(0);
  @$pb.TagNumber(1)
  void clearLifecycle() => $_clearField(1);
  @$pb.TagNumber(1)
  TunnelLifecycleSnapshot ensureLifecycle() => $_ensure(0);

  @$pb.TagNumber(2)
  TunnelRuntimeSnapshot get runtime => $_getN(1);
  @$pb.TagNumber(2)
  set runtime(TunnelRuntimeSnapshot v) {
    $_setField(2, v);
  }

  @$pb.TagNumber(2)
  $core.bool hasRuntime() => $_has(1);
  @$pb.TagNumber(2)
  void clearRuntime() => $_clearField(2);
  @$pb.TagNumber(2)
  TunnelRuntimeSnapshot ensureRuntime() => $_ensure(1);
}

class HostApplicationDiagnostics extends $pb.GeneratedMessage {
  factory HostApplicationDiagnostics({
    $core.String? applicationId,
    $core.String? versionName,
    $fixnum.Int64? versionCode,
  }) {
    final $result = create();
    if (applicationId != null) {
      $result.applicationId = applicationId;
    }
    if (versionName != null) {
      $result.versionName = versionName;
    }
    if (versionCode != null) {
      $result.versionCode = versionCode;
    }
    return $result;
  }
  HostApplicationDiagnostics._() : super();
  factory HostApplicationDiagnostics.fromBuffer($core.List<$core.int> i,
          [$pb.ExtensionRegistry r = $pb.ExtensionRegistry.EMPTY]) =>
      create()..mergeFromBuffer(i, r);
  factory HostApplicationDiagnostics.fromJson($core.String i,
          [$pb.ExtensionRegistry r = $pb.ExtensionRegistry.EMPTY]) =>
      create()..mergeFromJson(i, r);

  static final $pb.BuilderInfo _i = $pb.BuilderInfo(
      _omitMessageNames ? '' : 'HostApplicationDiagnostics',
      package: const $pb.PackageName(_omitMessageNames ? '' : 'netpilot.v1'),
      createEmptyInstance: create)
    ..aOS(1, _omitFieldNames ? '' : 'applicationId')
    ..aOS(2, _omitFieldNames ? '' : 'versionName')
    ..a<$fixnum.Int64>(
        3, _omitFieldNames ? '' : 'versionCode', $pb.PbFieldType.OU6,
        defaultOrMaker: $fixnum.Int64.ZERO)
    ..hasRequiredFields = false;

  @$core.Deprecated('Using this can add significant overhead to your binary. '
      'Use [GeneratedMessageGenericExtensions.deepCopy] instead. '
      'Will be removed in next major version')
  HostApplicationDiagnostics clone() =>
      HostApplicationDiagnostics()..mergeFromMessage(this);
  @$core.Deprecated('Using this can add significant overhead to your binary. '
      'Use [GeneratedMessageGenericExtensions.rebuild] instead. '
      'Will be removed in next major version')
  HostApplicationDiagnostics copyWith(
          void Function(HostApplicationDiagnostics) updates) =>
      super.copyWith(
              (message) => updates(message as HostApplicationDiagnostics))
          as HostApplicationDiagnostics;

  $pb.BuilderInfo get info_ => _i;

  @$core.pragma('dart2js:noInline')
  static HostApplicationDiagnostics create() => HostApplicationDiagnostics._();
  HostApplicationDiagnostics createEmptyInstance() => create();
  static $pb.PbList<HostApplicationDiagnostics> createRepeated() =>
      $pb.PbList<HostApplicationDiagnostics>();
  @$core.pragma('dart2js:noInline')
  static HostApplicationDiagnostics getDefault() => _defaultInstance ??=
      $pb.GeneratedMessage.$_defaultFor<HostApplicationDiagnostics>(create);
  static HostApplicationDiagnostics? _defaultInstance;

  @$pb.TagNumber(1)
  $core.String get applicationId => $_getSZ(0);
  @$pb.TagNumber(1)
  set applicationId($core.String v) {
    $_setString(0, v);
  }

  @$pb.TagNumber(1)
  $core.bool hasApplicationId() => $_has(0);
  @$pb.TagNumber(1)
  void clearApplicationId() => $_clearField(1);

  @$pb.TagNumber(2)
  $core.String get versionName => $_getSZ(1);
  @$pb.TagNumber(2)
  set versionName($core.String v) {
    $_setString(1, v);
  }

  @$pb.TagNumber(2)
  $core.bool hasVersionName() => $_has(1);
  @$pb.TagNumber(2)
  void clearVersionName() => $_clearField(2);

  @$pb.TagNumber(3)
  $fixnum.Int64 get versionCode => $_getI64(2);
  @$pb.TagNumber(3)
  set versionCode($fixnum.Int64 v) {
    $_setInt64(2, v);
  }

  @$pb.TagNumber(3)
  $core.bool hasVersionCode() => $_has(2);
  @$pb.TagNumber(3)
  void clearVersionCode() => $_clearField(3);
}

class UiSessionDiagnostics extends $pb.GeneratedMessage {
  factory UiSessionDiagnostics({
    $core.String? sessionId,
    $fixnum.Int64? sequence,
    $fixnum.Int64? startedUnixMs,
    $fixnum.Int64? lastHeartbeatUnixMs,
    $fixnum.Int64? lastForegroundUnixMs,
    $fixnum.Int64? heartbeatCount,
    $fixnum.Int64? lastHeartbeatGapMs,
    $fixnum.Int64? maxHeartbeatGapMs,
    $fixnum.Int64? lastEventLoopLagMs,
    $fixnum.Int64? maxEventLoopLagMs,
    $fixnum.Int64? maxForegroundGapMs,
    $core.int? tabIndex,
    $core.bool? busy,
    $core.String? busyPhase,
    $core.bool? runtimeRefreshInProgress,
    $core.bool? startupSelfTestInProgress,
    $core.bool? exportDiagnosticsInProgress,
    UiLifecycleState? lifecycle,
    TunnelLifecycleState? tunnelState,
    $core.bool? cleanShutdown,
    $fixnum.Int64? endedUnixMs,
    $core.String? endReason,
    $fixnum.Int64? restartGapMs,
    $fixnum.Int64? sinceLastForegroundMs,
  }) {
    final $result = create();
    if (sessionId != null) {
      $result.sessionId = sessionId;
    }
    if (sequence != null) {
      $result.sequence = sequence;
    }
    if (startedUnixMs != null) {
      $result.startedUnixMs = startedUnixMs;
    }
    if (lastHeartbeatUnixMs != null) {
      $result.lastHeartbeatUnixMs = lastHeartbeatUnixMs;
    }
    if (lastForegroundUnixMs != null) {
      $result.lastForegroundUnixMs = lastForegroundUnixMs;
    }
    if (heartbeatCount != null) {
      $result.heartbeatCount = heartbeatCount;
    }
    if (lastHeartbeatGapMs != null) {
      $result.lastHeartbeatGapMs = lastHeartbeatGapMs;
    }
    if (maxHeartbeatGapMs != null) {
      $result.maxHeartbeatGapMs = maxHeartbeatGapMs;
    }
    if (lastEventLoopLagMs != null) {
      $result.lastEventLoopLagMs = lastEventLoopLagMs;
    }
    if (maxEventLoopLagMs != null) {
      $result.maxEventLoopLagMs = maxEventLoopLagMs;
    }
    if (maxForegroundGapMs != null) {
      $result.maxForegroundGapMs = maxForegroundGapMs;
    }
    if (tabIndex != null) {
      $result.tabIndex = tabIndex;
    }
    if (busy != null) {
      $result.busy = busy;
    }
    if (busyPhase != null) {
      $result.busyPhase = busyPhase;
    }
    if (runtimeRefreshInProgress != null) {
      $result.runtimeRefreshInProgress = runtimeRefreshInProgress;
    }
    if (startupSelfTestInProgress != null) {
      $result.startupSelfTestInProgress = startupSelfTestInProgress;
    }
    if (exportDiagnosticsInProgress != null) {
      $result.exportDiagnosticsInProgress = exportDiagnosticsInProgress;
    }
    if (lifecycle != null) {
      $result.lifecycle = lifecycle;
    }
    if (tunnelState != null) {
      $result.tunnelState = tunnelState;
    }
    if (cleanShutdown != null) {
      $result.cleanShutdown = cleanShutdown;
    }
    if (endedUnixMs != null) {
      $result.endedUnixMs = endedUnixMs;
    }
    if (endReason != null) {
      $result.endReason = endReason;
    }
    if (restartGapMs != null) {
      $result.restartGapMs = restartGapMs;
    }
    if (sinceLastForegroundMs != null) {
      $result.sinceLastForegroundMs = sinceLastForegroundMs;
    }
    return $result;
  }
  UiSessionDiagnostics._() : super();
  factory UiSessionDiagnostics.fromBuffer($core.List<$core.int> i,
          [$pb.ExtensionRegistry r = $pb.ExtensionRegistry.EMPTY]) =>
      create()..mergeFromBuffer(i, r);
  factory UiSessionDiagnostics.fromJson($core.String i,
          [$pb.ExtensionRegistry r = $pb.ExtensionRegistry.EMPTY]) =>
      create()..mergeFromJson(i, r);

  static final $pb.BuilderInfo _i = $pb.BuilderInfo(
      _omitMessageNames ? '' : 'UiSessionDiagnostics',
      package: const $pb.PackageName(_omitMessageNames ? '' : 'netpilot.v1'),
      createEmptyInstance: create)
    ..aOS(1, _omitFieldNames ? '' : 'sessionId')
    ..a<$fixnum.Int64>(
        2, _omitFieldNames ? '' : 'sequence', $pb.PbFieldType.OU6,
        defaultOrMaker: $fixnum.Int64.ZERO)
    ..aInt64(3, _omitFieldNames ? '' : 'startedUnixMs')
    ..aInt64(4, _omitFieldNames ? '' : 'lastHeartbeatUnixMs')
    ..aInt64(5, _omitFieldNames ? '' : 'lastForegroundUnixMs')
    ..a<$fixnum.Int64>(
        6, _omitFieldNames ? '' : 'heartbeatCount', $pb.PbFieldType.OU6,
        defaultOrMaker: $fixnum.Int64.ZERO)
    ..a<$fixnum.Int64>(
        7, _omitFieldNames ? '' : 'lastHeartbeatGapMs', $pb.PbFieldType.OU6,
        defaultOrMaker: $fixnum.Int64.ZERO)
    ..a<$fixnum.Int64>(
        8, _omitFieldNames ? '' : 'maxHeartbeatGapMs', $pb.PbFieldType.OU6,
        defaultOrMaker: $fixnum.Int64.ZERO)
    ..a<$fixnum.Int64>(
        9, _omitFieldNames ? '' : 'lastEventLoopLagMs', $pb.PbFieldType.OU6,
        defaultOrMaker: $fixnum.Int64.ZERO)
    ..a<$fixnum.Int64>(
        10, _omitFieldNames ? '' : 'maxEventLoopLagMs', $pb.PbFieldType.OU6,
        defaultOrMaker: $fixnum.Int64.ZERO)
    ..a<$fixnum.Int64>(
        11, _omitFieldNames ? '' : 'maxForegroundGapMs', $pb.PbFieldType.OU6,
        defaultOrMaker: $fixnum.Int64.ZERO)
    ..a<$core.int>(12, _omitFieldNames ? '' : 'tabIndex', $pb.PbFieldType.O3)
    ..aOB(13, _omitFieldNames ? '' : 'busy')
    ..aOS(14, _omitFieldNames ? '' : 'busyPhase')
    ..aOB(15, _omitFieldNames ? '' : 'runtimeRefreshInProgress')
    ..aOB(16, _omitFieldNames ? '' : 'startupSelfTestInProgress')
    ..aOB(17, _omitFieldNames ? '' : 'exportDiagnosticsInProgress')
    ..e<UiLifecycleState>(
        18, _omitFieldNames ? '' : 'lifecycle', $pb.PbFieldType.OE,
        defaultOrMaker: UiLifecycleState.UI_LIFECYCLE_STATE_UNSPECIFIED,
        valueOf: UiLifecycleState.valueOf,
        enumValues: UiLifecycleState.values)
    ..e<TunnelLifecycleState>(
        19, _omitFieldNames ? '' : 'tunnelState', $pb.PbFieldType.OE,
        defaultOrMaker: TunnelLifecycleState.TUNNEL_LIFECYCLE_STATE_UNSPECIFIED,
        valueOf: TunnelLifecycleState.valueOf,
        enumValues: TunnelLifecycleState.values)
    ..aOB(20, _omitFieldNames ? '' : 'cleanShutdown')
    ..aInt64(21, _omitFieldNames ? '' : 'endedUnixMs')
    ..aOS(22, _omitFieldNames ? '' : 'endReason')
    ..a<$fixnum.Int64>(
        23, _omitFieldNames ? '' : 'restartGapMs', $pb.PbFieldType.OU6,
        defaultOrMaker: $fixnum.Int64.ZERO)
    ..a<$fixnum.Int64>(
        24, _omitFieldNames ? '' : 'sinceLastForegroundMs', $pb.PbFieldType.OU6,
        defaultOrMaker: $fixnum.Int64.ZERO)
    ..hasRequiredFields = false;

  @$core.Deprecated('Using this can add significant overhead to your binary. '
      'Use [GeneratedMessageGenericExtensions.deepCopy] instead. '
      'Will be removed in next major version')
  UiSessionDiagnostics clone() =>
      UiSessionDiagnostics()..mergeFromMessage(this);
  @$core.Deprecated('Using this can add significant overhead to your binary. '
      'Use [GeneratedMessageGenericExtensions.rebuild] instead. '
      'Will be removed in next major version')
  UiSessionDiagnostics copyWith(void Function(UiSessionDiagnostics) updates) =>
      super.copyWith((message) => updates(message as UiSessionDiagnostics))
          as UiSessionDiagnostics;

  $pb.BuilderInfo get info_ => _i;

  @$core.pragma('dart2js:noInline')
  static UiSessionDiagnostics create() => UiSessionDiagnostics._();
  UiSessionDiagnostics createEmptyInstance() => create();
  static $pb.PbList<UiSessionDiagnostics> createRepeated() =>
      $pb.PbList<UiSessionDiagnostics>();
  @$core.pragma('dart2js:noInline')
  static UiSessionDiagnostics getDefault() => _defaultInstance ??=
      $pb.GeneratedMessage.$_defaultFor<UiSessionDiagnostics>(create);
  static UiSessionDiagnostics? _defaultInstance;

  @$pb.TagNumber(1)
  $core.String get sessionId => $_getSZ(0);
  @$pb.TagNumber(1)
  set sessionId($core.String v) {
    $_setString(0, v);
  }

  @$pb.TagNumber(1)
  $core.bool hasSessionId() => $_has(0);
  @$pb.TagNumber(1)
  void clearSessionId() => $_clearField(1);

  @$pb.TagNumber(2)
  $fixnum.Int64 get sequence => $_getI64(1);
  @$pb.TagNumber(2)
  set sequence($fixnum.Int64 v) {
    $_setInt64(1, v);
  }

  @$pb.TagNumber(2)
  $core.bool hasSequence() => $_has(1);
  @$pb.TagNumber(2)
  void clearSequence() => $_clearField(2);

  @$pb.TagNumber(3)
  $fixnum.Int64 get startedUnixMs => $_getI64(2);
  @$pb.TagNumber(3)
  set startedUnixMs($fixnum.Int64 v) {
    $_setInt64(2, v);
  }

  @$pb.TagNumber(3)
  $core.bool hasStartedUnixMs() => $_has(2);
  @$pb.TagNumber(3)
  void clearStartedUnixMs() => $_clearField(3);

  @$pb.TagNumber(4)
  $fixnum.Int64 get lastHeartbeatUnixMs => $_getI64(3);
  @$pb.TagNumber(4)
  set lastHeartbeatUnixMs($fixnum.Int64 v) {
    $_setInt64(3, v);
  }

  @$pb.TagNumber(4)
  $core.bool hasLastHeartbeatUnixMs() => $_has(3);
  @$pb.TagNumber(4)
  void clearLastHeartbeatUnixMs() => $_clearField(4);

  @$pb.TagNumber(5)
  $fixnum.Int64 get lastForegroundUnixMs => $_getI64(4);
  @$pb.TagNumber(5)
  set lastForegroundUnixMs($fixnum.Int64 v) {
    $_setInt64(4, v);
  }

  @$pb.TagNumber(5)
  $core.bool hasLastForegroundUnixMs() => $_has(4);
  @$pb.TagNumber(5)
  void clearLastForegroundUnixMs() => $_clearField(5);

  @$pb.TagNumber(6)
  $fixnum.Int64 get heartbeatCount => $_getI64(5);
  @$pb.TagNumber(6)
  set heartbeatCount($fixnum.Int64 v) {
    $_setInt64(5, v);
  }

  @$pb.TagNumber(6)
  $core.bool hasHeartbeatCount() => $_has(5);
  @$pb.TagNumber(6)
  void clearHeartbeatCount() => $_clearField(6);

  @$pb.TagNumber(7)
  $fixnum.Int64 get lastHeartbeatGapMs => $_getI64(6);
  @$pb.TagNumber(7)
  set lastHeartbeatGapMs($fixnum.Int64 v) {
    $_setInt64(6, v);
  }

  @$pb.TagNumber(7)
  $core.bool hasLastHeartbeatGapMs() => $_has(6);
  @$pb.TagNumber(7)
  void clearLastHeartbeatGapMs() => $_clearField(7);

  @$pb.TagNumber(8)
  $fixnum.Int64 get maxHeartbeatGapMs => $_getI64(7);
  @$pb.TagNumber(8)
  set maxHeartbeatGapMs($fixnum.Int64 v) {
    $_setInt64(7, v);
  }

  @$pb.TagNumber(8)
  $core.bool hasMaxHeartbeatGapMs() => $_has(7);
  @$pb.TagNumber(8)
  void clearMaxHeartbeatGapMs() => $_clearField(8);

  @$pb.TagNumber(9)
  $fixnum.Int64 get lastEventLoopLagMs => $_getI64(8);
  @$pb.TagNumber(9)
  set lastEventLoopLagMs($fixnum.Int64 v) {
    $_setInt64(8, v);
  }

  @$pb.TagNumber(9)
  $core.bool hasLastEventLoopLagMs() => $_has(8);
  @$pb.TagNumber(9)
  void clearLastEventLoopLagMs() => $_clearField(9);

  @$pb.TagNumber(10)
  $fixnum.Int64 get maxEventLoopLagMs => $_getI64(9);
  @$pb.TagNumber(10)
  set maxEventLoopLagMs($fixnum.Int64 v) {
    $_setInt64(9, v);
  }

  @$pb.TagNumber(10)
  $core.bool hasMaxEventLoopLagMs() => $_has(9);
  @$pb.TagNumber(10)
  void clearMaxEventLoopLagMs() => $_clearField(10);

  @$pb.TagNumber(11)
  $fixnum.Int64 get maxForegroundGapMs => $_getI64(10);
  @$pb.TagNumber(11)
  set maxForegroundGapMs($fixnum.Int64 v) {
    $_setInt64(10, v);
  }

  @$pb.TagNumber(11)
  $core.bool hasMaxForegroundGapMs() => $_has(10);
  @$pb.TagNumber(11)
  void clearMaxForegroundGapMs() => $_clearField(11);

  @$pb.TagNumber(12)
  $core.int get tabIndex => $_getIZ(11);
  @$pb.TagNumber(12)
  set tabIndex($core.int v) {
    $_setSignedInt32(11, v);
  }

  @$pb.TagNumber(12)
  $core.bool hasTabIndex() => $_has(11);
  @$pb.TagNumber(12)
  void clearTabIndex() => $_clearField(12);

  @$pb.TagNumber(13)
  $core.bool get busy => $_getBF(12);
  @$pb.TagNumber(13)
  set busy($core.bool v) {
    $_setBool(12, v);
  }

  @$pb.TagNumber(13)
  $core.bool hasBusy() => $_has(12);
  @$pb.TagNumber(13)
  void clearBusy() => $_clearField(13);

  @$pb.TagNumber(14)
  $core.String get busyPhase => $_getSZ(13);
  @$pb.TagNumber(14)
  set busyPhase($core.String v) {
    $_setString(13, v);
  }

  @$pb.TagNumber(14)
  $core.bool hasBusyPhase() => $_has(13);
  @$pb.TagNumber(14)
  void clearBusyPhase() => $_clearField(14);

  @$pb.TagNumber(15)
  $core.bool get runtimeRefreshInProgress => $_getBF(14);
  @$pb.TagNumber(15)
  set runtimeRefreshInProgress($core.bool v) {
    $_setBool(14, v);
  }

  @$pb.TagNumber(15)
  $core.bool hasRuntimeRefreshInProgress() => $_has(14);
  @$pb.TagNumber(15)
  void clearRuntimeRefreshInProgress() => $_clearField(15);

  @$pb.TagNumber(16)
  $core.bool get startupSelfTestInProgress => $_getBF(15);
  @$pb.TagNumber(16)
  set startupSelfTestInProgress($core.bool v) {
    $_setBool(15, v);
  }

  @$pb.TagNumber(16)
  $core.bool hasStartupSelfTestInProgress() => $_has(15);
  @$pb.TagNumber(16)
  void clearStartupSelfTestInProgress() => $_clearField(16);

  @$pb.TagNumber(17)
  $core.bool get exportDiagnosticsInProgress => $_getBF(16);
  @$pb.TagNumber(17)
  set exportDiagnosticsInProgress($core.bool v) {
    $_setBool(16, v);
  }

  @$pb.TagNumber(17)
  $core.bool hasExportDiagnosticsInProgress() => $_has(16);
  @$pb.TagNumber(17)
  void clearExportDiagnosticsInProgress() => $_clearField(17);

  @$pb.TagNumber(18)
  UiLifecycleState get lifecycle => $_getN(17);
  @$pb.TagNumber(18)
  set lifecycle(UiLifecycleState v) {
    $_setField(18, v);
  }

  @$pb.TagNumber(18)
  $core.bool hasLifecycle() => $_has(17);
  @$pb.TagNumber(18)
  void clearLifecycle() => $_clearField(18);

  @$pb.TagNumber(19)
  TunnelLifecycleState get tunnelState => $_getN(18);
  @$pb.TagNumber(19)
  set tunnelState(TunnelLifecycleState v) {
    $_setField(19, v);
  }

  @$pb.TagNumber(19)
  $core.bool hasTunnelState() => $_has(18);
  @$pb.TagNumber(19)
  void clearTunnelState() => $_clearField(19);

  @$pb.TagNumber(20)
  $core.bool get cleanShutdown => $_getBF(19);
  @$pb.TagNumber(20)
  set cleanShutdown($core.bool v) {
    $_setBool(19, v);
  }

  @$pb.TagNumber(20)
  $core.bool hasCleanShutdown() => $_has(19);
  @$pb.TagNumber(20)
  void clearCleanShutdown() => $_clearField(20);

  @$pb.TagNumber(21)
  $fixnum.Int64 get endedUnixMs => $_getI64(20);
  @$pb.TagNumber(21)
  set endedUnixMs($fixnum.Int64 v) {
    $_setInt64(20, v);
  }

  @$pb.TagNumber(21)
  $core.bool hasEndedUnixMs() => $_has(20);
  @$pb.TagNumber(21)
  void clearEndedUnixMs() => $_clearField(21);

  @$pb.TagNumber(22)
  $core.String get endReason => $_getSZ(21);
  @$pb.TagNumber(22)
  set endReason($core.String v) {
    $_setString(21, v);
  }

  @$pb.TagNumber(22)
  $core.bool hasEndReason() => $_has(21);
  @$pb.TagNumber(22)
  void clearEndReason() => $_clearField(22);

  @$pb.TagNumber(23)
  $fixnum.Int64 get restartGapMs => $_getI64(22);
  @$pb.TagNumber(23)
  set restartGapMs($fixnum.Int64 v) {
    $_setInt64(22, v);
  }

  @$pb.TagNumber(23)
  $core.bool hasRestartGapMs() => $_has(22);
  @$pb.TagNumber(23)
  void clearRestartGapMs() => $_clearField(23);

  @$pb.TagNumber(24)
  $fixnum.Int64 get sinceLastForegroundMs => $_getI64(23);
  @$pb.TagNumber(24)
  set sinceLastForegroundMs($fixnum.Int64 v) {
    $_setInt64(23, v);
  }

  @$pb.TagNumber(24)
  $core.bool hasSinceLastForegroundMs() => $_has(23);
  @$pb.TagNumber(24)
  void clearSinceLastForegroundMs() => $_clearField(24);
}

class UiFrameDiagnostics extends $pb.GeneratedMessage {
  factory UiFrameDiagnostics({
    $fixnum.Int64? frameCount,
    $fixnum.Int64? slowFrameCount,
    $fixnum.Int64? frozenFrameCount,
    $fixnum.Int64? maxBuildMs,
    $fixnum.Int64? maxRasterMs,
    $fixnum.Int64? maxTotalMs,
    $fixnum.Int64? lastSlowFrameUnixMs,
  }) {
    final $result = create();
    if (frameCount != null) {
      $result.frameCount = frameCount;
    }
    if (slowFrameCount != null) {
      $result.slowFrameCount = slowFrameCount;
    }
    if (frozenFrameCount != null) {
      $result.frozenFrameCount = frozenFrameCount;
    }
    if (maxBuildMs != null) {
      $result.maxBuildMs = maxBuildMs;
    }
    if (maxRasterMs != null) {
      $result.maxRasterMs = maxRasterMs;
    }
    if (maxTotalMs != null) {
      $result.maxTotalMs = maxTotalMs;
    }
    if (lastSlowFrameUnixMs != null) {
      $result.lastSlowFrameUnixMs = lastSlowFrameUnixMs;
    }
    return $result;
  }
  UiFrameDiagnostics._() : super();
  factory UiFrameDiagnostics.fromBuffer($core.List<$core.int> i,
          [$pb.ExtensionRegistry r = $pb.ExtensionRegistry.EMPTY]) =>
      create()..mergeFromBuffer(i, r);
  factory UiFrameDiagnostics.fromJson($core.String i,
          [$pb.ExtensionRegistry r = $pb.ExtensionRegistry.EMPTY]) =>
      create()..mergeFromJson(i, r);

  static final $pb.BuilderInfo _i = $pb.BuilderInfo(
      _omitMessageNames ? '' : 'UiFrameDiagnostics',
      package: const $pb.PackageName(_omitMessageNames ? '' : 'netpilot.v1'),
      createEmptyInstance: create)
    ..a<$fixnum.Int64>(
        1, _omitFieldNames ? '' : 'frameCount', $pb.PbFieldType.OU6,
        defaultOrMaker: $fixnum.Int64.ZERO)
    ..a<$fixnum.Int64>(
        2, _omitFieldNames ? '' : 'slowFrameCount', $pb.PbFieldType.OU6,
        defaultOrMaker: $fixnum.Int64.ZERO)
    ..a<$fixnum.Int64>(
        3, _omitFieldNames ? '' : 'frozenFrameCount', $pb.PbFieldType.OU6,
        defaultOrMaker: $fixnum.Int64.ZERO)
    ..a<$fixnum.Int64>(
        4, _omitFieldNames ? '' : 'maxBuildMs', $pb.PbFieldType.OU6,
        defaultOrMaker: $fixnum.Int64.ZERO)
    ..a<$fixnum.Int64>(
        5, _omitFieldNames ? '' : 'maxRasterMs', $pb.PbFieldType.OU6,
        defaultOrMaker: $fixnum.Int64.ZERO)
    ..a<$fixnum.Int64>(
        6, _omitFieldNames ? '' : 'maxTotalMs', $pb.PbFieldType.OU6,
        defaultOrMaker: $fixnum.Int64.ZERO)
    ..aInt64(7, _omitFieldNames ? '' : 'lastSlowFrameUnixMs')
    ..hasRequiredFields = false;

  @$core.Deprecated('Using this can add significant overhead to your binary. '
      'Use [GeneratedMessageGenericExtensions.deepCopy] instead. '
      'Will be removed in next major version')
  UiFrameDiagnostics clone() => UiFrameDiagnostics()..mergeFromMessage(this);
  @$core.Deprecated('Using this can add significant overhead to your binary. '
      'Use [GeneratedMessageGenericExtensions.rebuild] instead. '
      'Will be removed in next major version')
  UiFrameDiagnostics copyWith(void Function(UiFrameDiagnostics) updates) =>
      super.copyWith((message) => updates(message as UiFrameDiagnostics))
          as UiFrameDiagnostics;

  $pb.BuilderInfo get info_ => _i;

  @$core.pragma('dart2js:noInline')
  static UiFrameDiagnostics create() => UiFrameDiagnostics._();
  UiFrameDiagnostics createEmptyInstance() => create();
  static $pb.PbList<UiFrameDiagnostics> createRepeated() =>
      $pb.PbList<UiFrameDiagnostics>();
  @$core.pragma('dart2js:noInline')
  static UiFrameDiagnostics getDefault() => _defaultInstance ??=
      $pb.GeneratedMessage.$_defaultFor<UiFrameDiagnostics>(create);
  static UiFrameDiagnostics? _defaultInstance;

  @$pb.TagNumber(1)
  $fixnum.Int64 get frameCount => $_getI64(0);
  @$pb.TagNumber(1)
  set frameCount($fixnum.Int64 v) {
    $_setInt64(0, v);
  }

  @$pb.TagNumber(1)
  $core.bool hasFrameCount() => $_has(0);
  @$pb.TagNumber(1)
  void clearFrameCount() => $_clearField(1);

  @$pb.TagNumber(2)
  $fixnum.Int64 get slowFrameCount => $_getI64(1);
  @$pb.TagNumber(2)
  set slowFrameCount($fixnum.Int64 v) {
    $_setInt64(1, v);
  }

  @$pb.TagNumber(2)
  $core.bool hasSlowFrameCount() => $_has(1);
  @$pb.TagNumber(2)
  void clearSlowFrameCount() => $_clearField(2);

  @$pb.TagNumber(3)
  $fixnum.Int64 get frozenFrameCount => $_getI64(2);
  @$pb.TagNumber(3)
  set frozenFrameCount($fixnum.Int64 v) {
    $_setInt64(2, v);
  }

  @$pb.TagNumber(3)
  $core.bool hasFrozenFrameCount() => $_has(2);
  @$pb.TagNumber(3)
  void clearFrozenFrameCount() => $_clearField(3);

  @$pb.TagNumber(4)
  $fixnum.Int64 get maxBuildMs => $_getI64(3);
  @$pb.TagNumber(4)
  set maxBuildMs($fixnum.Int64 v) {
    $_setInt64(3, v);
  }

  @$pb.TagNumber(4)
  $core.bool hasMaxBuildMs() => $_has(3);
  @$pb.TagNumber(4)
  void clearMaxBuildMs() => $_clearField(4);

  @$pb.TagNumber(5)
  $fixnum.Int64 get maxRasterMs => $_getI64(4);
  @$pb.TagNumber(5)
  set maxRasterMs($fixnum.Int64 v) {
    $_setInt64(4, v);
  }

  @$pb.TagNumber(5)
  $core.bool hasMaxRasterMs() => $_has(4);
  @$pb.TagNumber(5)
  void clearMaxRasterMs() => $_clearField(5);

  @$pb.TagNumber(6)
  $fixnum.Int64 get maxTotalMs => $_getI64(5);
  @$pb.TagNumber(6)
  set maxTotalMs($fixnum.Int64 v) {
    $_setInt64(5, v);
  }

  @$pb.TagNumber(6)
  $core.bool hasMaxTotalMs() => $_has(5);
  @$pb.TagNumber(6)
  void clearMaxTotalMs() => $_clearField(6);

  @$pb.TagNumber(7)
  $fixnum.Int64 get lastSlowFrameUnixMs => $_getI64(6);
  @$pb.TagNumber(7)
  set lastSlowFrameUnixMs($fixnum.Int64 v) {
    $_setInt64(6, v);
  }

  @$pb.TagNumber(7)
  $core.bool hasLastSlowFrameUnixMs() => $_has(6);
  @$pb.TagNumber(7)
  void clearLastSlowFrameUnixMs() => $_clearField(7);
}

class PointerInputDiagnostics extends $pb.GeneratedMessage {
  factory PointerInputDiagnostics({
    $fixnum.Int64? pointerDownCount,
    $fixnum.Int64? pointerUpCount,
    $fixnum.Int64? pointerCancelCount,
    $fixnum.Int64? lastPointerDownUnixMs,
    $fixnum.Int64? lastPointerUpUnixMs,
    $fixnum.Int64? lastPointerCancelUnixMs,
    $fixnum.Int64? lastPointerUnixMs,
    UiPointerEventKind? lastPointerKind,
    $fixnum.Int64? lastPointerAgeMs,
  }) {
    final $result = create();
    if (pointerDownCount != null) {
      $result.pointerDownCount = pointerDownCount;
    }
    if (pointerUpCount != null) {
      $result.pointerUpCount = pointerUpCount;
    }
    if (pointerCancelCount != null) {
      $result.pointerCancelCount = pointerCancelCount;
    }
    if (lastPointerDownUnixMs != null) {
      $result.lastPointerDownUnixMs = lastPointerDownUnixMs;
    }
    if (lastPointerUpUnixMs != null) {
      $result.lastPointerUpUnixMs = lastPointerUpUnixMs;
    }
    if (lastPointerCancelUnixMs != null) {
      $result.lastPointerCancelUnixMs = lastPointerCancelUnixMs;
    }
    if (lastPointerUnixMs != null) {
      $result.lastPointerUnixMs = lastPointerUnixMs;
    }
    if (lastPointerKind != null) {
      $result.lastPointerKind = lastPointerKind;
    }
    if (lastPointerAgeMs != null) {
      $result.lastPointerAgeMs = lastPointerAgeMs;
    }
    return $result;
  }
  PointerInputDiagnostics._() : super();
  factory PointerInputDiagnostics.fromBuffer($core.List<$core.int> i,
          [$pb.ExtensionRegistry r = $pb.ExtensionRegistry.EMPTY]) =>
      create()..mergeFromBuffer(i, r);
  factory PointerInputDiagnostics.fromJson($core.String i,
          [$pb.ExtensionRegistry r = $pb.ExtensionRegistry.EMPTY]) =>
      create()..mergeFromJson(i, r);

  static final $pb.BuilderInfo _i = $pb.BuilderInfo(
      _omitMessageNames ? '' : 'PointerInputDiagnostics',
      package: const $pb.PackageName(_omitMessageNames ? '' : 'netpilot.v1'),
      createEmptyInstance: create)
    ..a<$fixnum.Int64>(
        1, _omitFieldNames ? '' : 'pointerDownCount', $pb.PbFieldType.OU6,
        defaultOrMaker: $fixnum.Int64.ZERO)
    ..a<$fixnum.Int64>(
        2, _omitFieldNames ? '' : 'pointerUpCount', $pb.PbFieldType.OU6,
        defaultOrMaker: $fixnum.Int64.ZERO)
    ..a<$fixnum.Int64>(
        3, _omitFieldNames ? '' : 'pointerCancelCount', $pb.PbFieldType.OU6,
        defaultOrMaker: $fixnum.Int64.ZERO)
    ..aInt64(4, _omitFieldNames ? '' : 'lastPointerDownUnixMs')
    ..aInt64(5, _omitFieldNames ? '' : 'lastPointerUpUnixMs')
    ..aInt64(6, _omitFieldNames ? '' : 'lastPointerCancelUnixMs')
    ..aInt64(7, _omitFieldNames ? '' : 'lastPointerUnixMs')
    ..e<UiPointerEventKind>(
        8, _omitFieldNames ? '' : 'lastPointerKind', $pb.PbFieldType.OE,
        defaultOrMaker: UiPointerEventKind.UI_POINTER_EVENT_KIND_UNSPECIFIED,
        valueOf: UiPointerEventKind.valueOf,
        enumValues: UiPointerEventKind.values)
    ..a<$fixnum.Int64>(
        9, _omitFieldNames ? '' : 'lastPointerAgeMs', $pb.PbFieldType.OU6,
        defaultOrMaker: $fixnum.Int64.ZERO)
    ..hasRequiredFields = false;

  @$core.Deprecated('Using this can add significant overhead to your binary. '
      'Use [GeneratedMessageGenericExtensions.deepCopy] instead. '
      'Will be removed in next major version')
  PointerInputDiagnostics clone() =>
      PointerInputDiagnostics()..mergeFromMessage(this);
  @$core.Deprecated('Using this can add significant overhead to your binary. '
      'Use [GeneratedMessageGenericExtensions.rebuild] instead. '
      'Will be removed in next major version')
  PointerInputDiagnostics copyWith(
          void Function(PointerInputDiagnostics) updates) =>
      super.copyWith((message) => updates(message as PointerInputDiagnostics))
          as PointerInputDiagnostics;

  $pb.BuilderInfo get info_ => _i;

  @$core.pragma('dart2js:noInline')
  static PointerInputDiagnostics create() => PointerInputDiagnostics._();
  PointerInputDiagnostics createEmptyInstance() => create();
  static $pb.PbList<PointerInputDiagnostics> createRepeated() =>
      $pb.PbList<PointerInputDiagnostics>();
  @$core.pragma('dart2js:noInline')
  static PointerInputDiagnostics getDefault() => _defaultInstance ??=
      $pb.GeneratedMessage.$_defaultFor<PointerInputDiagnostics>(create);
  static PointerInputDiagnostics? _defaultInstance;

  @$pb.TagNumber(1)
  $fixnum.Int64 get pointerDownCount => $_getI64(0);
  @$pb.TagNumber(1)
  set pointerDownCount($fixnum.Int64 v) {
    $_setInt64(0, v);
  }

  @$pb.TagNumber(1)
  $core.bool hasPointerDownCount() => $_has(0);
  @$pb.TagNumber(1)
  void clearPointerDownCount() => $_clearField(1);

  @$pb.TagNumber(2)
  $fixnum.Int64 get pointerUpCount => $_getI64(1);
  @$pb.TagNumber(2)
  set pointerUpCount($fixnum.Int64 v) {
    $_setInt64(1, v);
  }

  @$pb.TagNumber(2)
  $core.bool hasPointerUpCount() => $_has(1);
  @$pb.TagNumber(2)
  void clearPointerUpCount() => $_clearField(2);

  @$pb.TagNumber(3)
  $fixnum.Int64 get pointerCancelCount => $_getI64(2);
  @$pb.TagNumber(3)
  set pointerCancelCount($fixnum.Int64 v) {
    $_setInt64(2, v);
  }

  @$pb.TagNumber(3)
  $core.bool hasPointerCancelCount() => $_has(2);
  @$pb.TagNumber(3)
  void clearPointerCancelCount() => $_clearField(3);

  @$pb.TagNumber(4)
  $fixnum.Int64 get lastPointerDownUnixMs => $_getI64(3);
  @$pb.TagNumber(4)
  set lastPointerDownUnixMs($fixnum.Int64 v) {
    $_setInt64(3, v);
  }

  @$pb.TagNumber(4)
  $core.bool hasLastPointerDownUnixMs() => $_has(3);
  @$pb.TagNumber(4)
  void clearLastPointerDownUnixMs() => $_clearField(4);

  @$pb.TagNumber(5)
  $fixnum.Int64 get lastPointerUpUnixMs => $_getI64(4);
  @$pb.TagNumber(5)
  set lastPointerUpUnixMs($fixnum.Int64 v) {
    $_setInt64(4, v);
  }

  @$pb.TagNumber(5)
  $core.bool hasLastPointerUpUnixMs() => $_has(4);
  @$pb.TagNumber(5)
  void clearLastPointerUpUnixMs() => $_clearField(5);

  @$pb.TagNumber(6)
  $fixnum.Int64 get lastPointerCancelUnixMs => $_getI64(5);
  @$pb.TagNumber(6)
  set lastPointerCancelUnixMs($fixnum.Int64 v) {
    $_setInt64(5, v);
  }

  @$pb.TagNumber(6)
  $core.bool hasLastPointerCancelUnixMs() => $_has(5);
  @$pb.TagNumber(6)
  void clearLastPointerCancelUnixMs() => $_clearField(6);

  @$pb.TagNumber(7)
  $fixnum.Int64 get lastPointerUnixMs => $_getI64(6);
  @$pb.TagNumber(7)
  set lastPointerUnixMs($fixnum.Int64 v) {
    $_setInt64(6, v);
  }

  @$pb.TagNumber(7)
  $core.bool hasLastPointerUnixMs() => $_has(6);
  @$pb.TagNumber(7)
  void clearLastPointerUnixMs() => $_clearField(7);

  @$pb.TagNumber(8)
  UiPointerEventKind get lastPointerKind => $_getN(7);
  @$pb.TagNumber(8)
  set lastPointerKind(UiPointerEventKind v) {
    $_setField(8, v);
  }

  @$pb.TagNumber(8)
  $core.bool hasLastPointerKind() => $_has(7);
  @$pb.TagNumber(8)
  void clearLastPointerKind() => $_clearField(8);

  @$pb.TagNumber(9)
  $fixnum.Int64 get lastPointerAgeMs => $_getI64(8);
  @$pb.TagNumber(9)
  set lastPointerAgeMs($fixnum.Int64 v) {
    $_setInt64(8, v);
  }

  @$pb.TagNumber(9)
  $core.bool hasLastPointerAgeMs() => $_has(8);
  @$pb.TagNumber(9)
  void clearLastPointerAgeMs() => $_clearField(9);
}

class UiWatchdogDiagnostics extends $pb.GeneratedMessage {
  factory UiWatchdogDiagnostics({
    $fixnum.Int64? stallCount,
    $fixnum.Int64? lastStallUnixMs,
    $fixnum.Int64? lastStallAgeMs,
    $fixnum.Int64? maxStallAgeMs,
    $core.String? lastStallSessionId,
    UiLifecycleState? lastStallLifecycle,
    TunnelLifecycleState? lastStallTunnelState,
    $core.String? lastStallBusyPhase,
  }) {
    final $result = create();
    if (stallCount != null) {
      $result.stallCount = stallCount;
    }
    if (lastStallUnixMs != null) {
      $result.lastStallUnixMs = lastStallUnixMs;
    }
    if (lastStallAgeMs != null) {
      $result.lastStallAgeMs = lastStallAgeMs;
    }
    if (maxStallAgeMs != null) {
      $result.maxStallAgeMs = maxStallAgeMs;
    }
    if (lastStallSessionId != null) {
      $result.lastStallSessionId = lastStallSessionId;
    }
    if (lastStallLifecycle != null) {
      $result.lastStallLifecycle = lastStallLifecycle;
    }
    if (lastStallTunnelState != null) {
      $result.lastStallTunnelState = lastStallTunnelState;
    }
    if (lastStallBusyPhase != null) {
      $result.lastStallBusyPhase = lastStallBusyPhase;
    }
    return $result;
  }
  UiWatchdogDiagnostics._() : super();
  factory UiWatchdogDiagnostics.fromBuffer($core.List<$core.int> i,
          [$pb.ExtensionRegistry r = $pb.ExtensionRegistry.EMPTY]) =>
      create()..mergeFromBuffer(i, r);
  factory UiWatchdogDiagnostics.fromJson($core.String i,
          [$pb.ExtensionRegistry r = $pb.ExtensionRegistry.EMPTY]) =>
      create()..mergeFromJson(i, r);

  static final $pb.BuilderInfo _i = $pb.BuilderInfo(
      _omitMessageNames ? '' : 'UiWatchdogDiagnostics',
      package: const $pb.PackageName(_omitMessageNames ? '' : 'netpilot.v1'),
      createEmptyInstance: create)
    ..a<$fixnum.Int64>(
        1, _omitFieldNames ? '' : 'stallCount', $pb.PbFieldType.OU6,
        defaultOrMaker: $fixnum.Int64.ZERO)
    ..aInt64(2, _omitFieldNames ? '' : 'lastStallUnixMs')
    ..a<$fixnum.Int64>(
        3, _omitFieldNames ? '' : 'lastStallAgeMs', $pb.PbFieldType.OU6,
        defaultOrMaker: $fixnum.Int64.ZERO)
    ..a<$fixnum.Int64>(
        4, _omitFieldNames ? '' : 'maxStallAgeMs', $pb.PbFieldType.OU6,
        defaultOrMaker: $fixnum.Int64.ZERO)
    ..aOS(5, _omitFieldNames ? '' : 'lastStallSessionId')
    ..e<UiLifecycleState>(
        6, _omitFieldNames ? '' : 'lastStallLifecycle', $pb.PbFieldType.OE,
        defaultOrMaker: UiLifecycleState.UI_LIFECYCLE_STATE_UNSPECIFIED,
        valueOf: UiLifecycleState.valueOf,
        enumValues: UiLifecycleState.values)
    ..e<TunnelLifecycleState>(
        7, _omitFieldNames ? '' : 'lastStallTunnelState', $pb.PbFieldType.OE,
        defaultOrMaker: TunnelLifecycleState.TUNNEL_LIFECYCLE_STATE_UNSPECIFIED,
        valueOf: TunnelLifecycleState.valueOf,
        enumValues: TunnelLifecycleState.values)
    ..aOS(8, _omitFieldNames ? '' : 'lastStallBusyPhase')
    ..hasRequiredFields = false;

  @$core.Deprecated('Using this can add significant overhead to your binary. '
      'Use [GeneratedMessageGenericExtensions.deepCopy] instead. '
      'Will be removed in next major version')
  UiWatchdogDiagnostics clone() =>
      UiWatchdogDiagnostics()..mergeFromMessage(this);
  @$core.Deprecated('Using this can add significant overhead to your binary. '
      'Use [GeneratedMessageGenericExtensions.rebuild] instead. '
      'Will be removed in next major version')
  UiWatchdogDiagnostics copyWith(
          void Function(UiWatchdogDiagnostics) updates) =>
      super.copyWith((message) => updates(message as UiWatchdogDiagnostics))
          as UiWatchdogDiagnostics;

  $pb.BuilderInfo get info_ => _i;

  @$core.pragma('dart2js:noInline')
  static UiWatchdogDiagnostics create() => UiWatchdogDiagnostics._();
  UiWatchdogDiagnostics createEmptyInstance() => create();
  static $pb.PbList<UiWatchdogDiagnostics> createRepeated() =>
      $pb.PbList<UiWatchdogDiagnostics>();
  @$core.pragma('dart2js:noInline')
  static UiWatchdogDiagnostics getDefault() => _defaultInstance ??=
      $pb.GeneratedMessage.$_defaultFor<UiWatchdogDiagnostics>(create);
  static UiWatchdogDiagnostics? _defaultInstance;

  @$pb.TagNumber(1)
  $fixnum.Int64 get stallCount => $_getI64(0);
  @$pb.TagNumber(1)
  set stallCount($fixnum.Int64 v) {
    $_setInt64(0, v);
  }

  @$pb.TagNumber(1)
  $core.bool hasStallCount() => $_has(0);
  @$pb.TagNumber(1)
  void clearStallCount() => $_clearField(1);

  @$pb.TagNumber(2)
  $fixnum.Int64 get lastStallUnixMs => $_getI64(1);
  @$pb.TagNumber(2)
  set lastStallUnixMs($fixnum.Int64 v) {
    $_setInt64(1, v);
  }

  @$pb.TagNumber(2)
  $core.bool hasLastStallUnixMs() => $_has(1);
  @$pb.TagNumber(2)
  void clearLastStallUnixMs() => $_clearField(2);

  @$pb.TagNumber(3)
  $fixnum.Int64 get lastStallAgeMs => $_getI64(2);
  @$pb.TagNumber(3)
  set lastStallAgeMs($fixnum.Int64 v) {
    $_setInt64(2, v);
  }

  @$pb.TagNumber(3)
  $core.bool hasLastStallAgeMs() => $_has(2);
  @$pb.TagNumber(3)
  void clearLastStallAgeMs() => $_clearField(3);

  @$pb.TagNumber(4)
  $fixnum.Int64 get maxStallAgeMs => $_getI64(3);
  @$pb.TagNumber(4)
  set maxStallAgeMs($fixnum.Int64 v) {
    $_setInt64(3, v);
  }

  @$pb.TagNumber(4)
  $core.bool hasMaxStallAgeMs() => $_has(3);
  @$pb.TagNumber(4)
  void clearMaxStallAgeMs() => $_clearField(4);

  @$pb.TagNumber(5)
  $core.String get lastStallSessionId => $_getSZ(4);
  @$pb.TagNumber(5)
  set lastStallSessionId($core.String v) {
    $_setString(4, v);
  }

  @$pb.TagNumber(5)
  $core.bool hasLastStallSessionId() => $_has(4);
  @$pb.TagNumber(5)
  void clearLastStallSessionId() => $_clearField(5);

  @$pb.TagNumber(6)
  UiLifecycleState get lastStallLifecycle => $_getN(5);
  @$pb.TagNumber(6)
  set lastStallLifecycle(UiLifecycleState v) {
    $_setField(6, v);
  }

  @$pb.TagNumber(6)
  $core.bool hasLastStallLifecycle() => $_has(5);
  @$pb.TagNumber(6)
  void clearLastStallLifecycle() => $_clearField(6);

  @$pb.TagNumber(7)
  TunnelLifecycleState get lastStallTunnelState => $_getN(6);
  @$pb.TagNumber(7)
  set lastStallTunnelState(TunnelLifecycleState v) {
    $_setField(7, v);
  }

  @$pb.TagNumber(7)
  $core.bool hasLastStallTunnelState() => $_has(6);
  @$pb.TagNumber(7)
  void clearLastStallTunnelState() => $_clearField(7);

  @$pb.TagNumber(8)
  $core.String get lastStallBusyPhase => $_getSZ(7);
  @$pb.TagNumber(8)
  set lastStallBusyPhase($core.String v) {
    $_setString(7, v);
  }

  @$pb.TagNumber(8)
  $core.bool hasLastStallBusyPhase() => $_has(7);
  @$pb.TagNumber(8)
  void clearLastStallBusyPhase() => $_clearField(8);
}

/// These counters are process-local diagnostics, never durable UI-session
/// authority. active_claim_id is meaningful only with owner_generation.
class UiTelemetryOwnerDiagnostics extends $pb.GeneratedMessage {
  factory UiTelemetryOwnerDiagnostics({
    UiTelemetryOwnerState? state,
    $fixnum.Int64? ownerGeneration,
    $fixnum.Int64? activeClaimId,
    UiTelemetryTerminalKind? lastTerminal,
    $fixnum.Int64? acceptedCount,
    $fixnum.Int64? rejectedCount,
    $fixnum.Int64? startTimeoutCount,
    $fixnum.Int64? runningTimeoutCount,
    $fixnum.Int64? lateCompletionCount,
    $fixnum.Int64? laneRotationCount,
    $fixnum.Int64? laneExhaustionCount,
    $fixnum.Int64? terminalCallbackErrorCount,
  }) {
    final $result = create();
    if (state != null) {
      $result.state = state;
    }
    if (ownerGeneration != null) {
      $result.ownerGeneration = ownerGeneration;
    }
    if (activeClaimId != null) {
      $result.activeClaimId = activeClaimId;
    }
    if (lastTerminal != null) {
      $result.lastTerminal = lastTerminal;
    }
    if (acceptedCount != null) {
      $result.acceptedCount = acceptedCount;
    }
    if (rejectedCount != null) {
      $result.rejectedCount = rejectedCount;
    }
    if (startTimeoutCount != null) {
      $result.startTimeoutCount = startTimeoutCount;
    }
    if (runningTimeoutCount != null) {
      $result.runningTimeoutCount = runningTimeoutCount;
    }
    if (lateCompletionCount != null) {
      $result.lateCompletionCount = lateCompletionCount;
    }
    if (laneRotationCount != null) {
      $result.laneRotationCount = laneRotationCount;
    }
    if (laneExhaustionCount != null) {
      $result.laneExhaustionCount = laneExhaustionCount;
    }
    if (terminalCallbackErrorCount != null) {
      $result.terminalCallbackErrorCount = terminalCallbackErrorCount;
    }
    return $result;
  }
  UiTelemetryOwnerDiagnostics._() : super();
  factory UiTelemetryOwnerDiagnostics.fromBuffer($core.List<$core.int> i,
          [$pb.ExtensionRegistry r = $pb.ExtensionRegistry.EMPTY]) =>
      create()..mergeFromBuffer(i, r);
  factory UiTelemetryOwnerDiagnostics.fromJson($core.String i,
          [$pb.ExtensionRegistry r = $pb.ExtensionRegistry.EMPTY]) =>
      create()..mergeFromJson(i, r);

  static final $pb.BuilderInfo _i = $pb.BuilderInfo(
      _omitMessageNames ? '' : 'UiTelemetryOwnerDiagnostics',
      package: const $pb.PackageName(_omitMessageNames ? '' : 'netpilot.v1'),
      createEmptyInstance: create)
    ..e<UiTelemetryOwnerState>(
        1, _omitFieldNames ? '' : 'state', $pb.PbFieldType.OE,
        defaultOrMaker:
            UiTelemetryOwnerState.UI_TELEMETRY_OWNER_STATE_UNSPECIFIED,
        valueOf: UiTelemetryOwnerState.valueOf,
        enumValues: UiTelemetryOwnerState.values)
    ..a<$fixnum.Int64>(
        2, _omitFieldNames ? '' : 'ownerGeneration', $pb.PbFieldType.OU6,
        defaultOrMaker: $fixnum.Int64.ZERO)
    ..a<$fixnum.Int64>(
        3, _omitFieldNames ? '' : 'activeClaimId', $pb.PbFieldType.OU6,
        defaultOrMaker: $fixnum.Int64.ZERO)
    ..e<UiTelemetryTerminalKind>(
        4, _omitFieldNames ? '' : 'lastTerminal', $pb.PbFieldType.OE,
        defaultOrMaker:
            UiTelemetryTerminalKind.UI_TELEMETRY_TERMINAL_KIND_UNSPECIFIED,
        valueOf: UiTelemetryTerminalKind.valueOf,
        enumValues: UiTelemetryTerminalKind.values)
    ..a<$fixnum.Int64>(
        5, _omitFieldNames ? '' : 'acceptedCount', $pb.PbFieldType.OU6,
        defaultOrMaker: $fixnum.Int64.ZERO)
    ..a<$fixnum.Int64>(
        6, _omitFieldNames ? '' : 'rejectedCount', $pb.PbFieldType.OU6,
        defaultOrMaker: $fixnum.Int64.ZERO)
    ..a<$fixnum.Int64>(
        7, _omitFieldNames ? '' : 'startTimeoutCount', $pb.PbFieldType.OU6,
        defaultOrMaker: $fixnum.Int64.ZERO)
    ..a<$fixnum.Int64>(
        8, _omitFieldNames ? '' : 'runningTimeoutCount', $pb.PbFieldType.OU6,
        defaultOrMaker: $fixnum.Int64.ZERO)
    ..a<$fixnum.Int64>(
        9, _omitFieldNames ? '' : 'lateCompletionCount', $pb.PbFieldType.OU6,
        defaultOrMaker: $fixnum.Int64.ZERO)
    ..a<$fixnum.Int64>(
        10, _omitFieldNames ? '' : 'laneRotationCount', $pb.PbFieldType.OU6,
        defaultOrMaker: $fixnum.Int64.ZERO)
    ..a<$fixnum.Int64>(
        11, _omitFieldNames ? '' : 'laneExhaustionCount', $pb.PbFieldType.OU6,
        defaultOrMaker: $fixnum.Int64.ZERO)
    ..a<$fixnum.Int64>(12, _omitFieldNames ? '' : 'terminalCallbackErrorCount',
        $pb.PbFieldType.OU6,
        defaultOrMaker: $fixnum.Int64.ZERO)
    ..hasRequiredFields = false;

  @$core.Deprecated('Using this can add significant overhead to your binary. '
      'Use [GeneratedMessageGenericExtensions.deepCopy] instead. '
      'Will be removed in next major version')
  UiTelemetryOwnerDiagnostics clone() =>
      UiTelemetryOwnerDiagnostics()..mergeFromMessage(this);
  @$core.Deprecated('Using this can add significant overhead to your binary. '
      'Use [GeneratedMessageGenericExtensions.rebuild] instead. '
      'Will be removed in next major version')
  UiTelemetryOwnerDiagnostics copyWith(
          void Function(UiTelemetryOwnerDiagnostics) updates) =>
      super.copyWith(
              (message) => updates(message as UiTelemetryOwnerDiagnostics))
          as UiTelemetryOwnerDiagnostics;

  $pb.BuilderInfo get info_ => _i;

  @$core.pragma('dart2js:noInline')
  static UiTelemetryOwnerDiagnostics create() =>
      UiTelemetryOwnerDiagnostics._();
  UiTelemetryOwnerDiagnostics createEmptyInstance() => create();
  static $pb.PbList<UiTelemetryOwnerDiagnostics> createRepeated() =>
      $pb.PbList<UiTelemetryOwnerDiagnostics>();
  @$core.pragma('dart2js:noInline')
  static UiTelemetryOwnerDiagnostics getDefault() => _defaultInstance ??=
      $pb.GeneratedMessage.$_defaultFor<UiTelemetryOwnerDiagnostics>(create);
  static UiTelemetryOwnerDiagnostics? _defaultInstance;

  @$pb.TagNumber(1)
  UiTelemetryOwnerState get state => $_getN(0);
  @$pb.TagNumber(1)
  set state(UiTelemetryOwnerState v) {
    $_setField(1, v);
  }

  @$pb.TagNumber(1)
  $core.bool hasState() => $_has(0);
  @$pb.TagNumber(1)
  void clearState() => $_clearField(1);

  @$pb.TagNumber(2)
  $fixnum.Int64 get ownerGeneration => $_getI64(1);
  @$pb.TagNumber(2)
  set ownerGeneration($fixnum.Int64 v) {
    $_setInt64(1, v);
  }

  @$pb.TagNumber(2)
  $core.bool hasOwnerGeneration() => $_has(1);
  @$pb.TagNumber(2)
  void clearOwnerGeneration() => $_clearField(2);

  @$pb.TagNumber(3)
  $fixnum.Int64 get activeClaimId => $_getI64(2);
  @$pb.TagNumber(3)
  set activeClaimId($fixnum.Int64 v) {
    $_setInt64(2, v);
  }

  @$pb.TagNumber(3)
  $core.bool hasActiveClaimId() => $_has(2);
  @$pb.TagNumber(3)
  void clearActiveClaimId() => $_clearField(3);

  @$pb.TagNumber(4)
  UiTelemetryTerminalKind get lastTerminal => $_getN(3);
  @$pb.TagNumber(4)
  set lastTerminal(UiTelemetryTerminalKind v) {
    $_setField(4, v);
  }

  @$pb.TagNumber(4)
  $core.bool hasLastTerminal() => $_has(3);
  @$pb.TagNumber(4)
  void clearLastTerminal() => $_clearField(4);

  @$pb.TagNumber(5)
  $fixnum.Int64 get acceptedCount => $_getI64(4);
  @$pb.TagNumber(5)
  set acceptedCount($fixnum.Int64 v) {
    $_setInt64(4, v);
  }

  @$pb.TagNumber(5)
  $core.bool hasAcceptedCount() => $_has(4);
  @$pb.TagNumber(5)
  void clearAcceptedCount() => $_clearField(5);

  @$pb.TagNumber(6)
  $fixnum.Int64 get rejectedCount => $_getI64(5);
  @$pb.TagNumber(6)
  set rejectedCount($fixnum.Int64 v) {
    $_setInt64(5, v);
  }

  @$pb.TagNumber(6)
  $core.bool hasRejectedCount() => $_has(5);
  @$pb.TagNumber(6)
  void clearRejectedCount() => $_clearField(6);

  @$pb.TagNumber(7)
  $fixnum.Int64 get startTimeoutCount => $_getI64(6);
  @$pb.TagNumber(7)
  set startTimeoutCount($fixnum.Int64 v) {
    $_setInt64(6, v);
  }

  @$pb.TagNumber(7)
  $core.bool hasStartTimeoutCount() => $_has(6);
  @$pb.TagNumber(7)
  void clearStartTimeoutCount() => $_clearField(7);

  @$pb.TagNumber(8)
  $fixnum.Int64 get runningTimeoutCount => $_getI64(7);
  @$pb.TagNumber(8)
  set runningTimeoutCount($fixnum.Int64 v) {
    $_setInt64(7, v);
  }

  @$pb.TagNumber(8)
  $core.bool hasRunningTimeoutCount() => $_has(7);
  @$pb.TagNumber(8)
  void clearRunningTimeoutCount() => $_clearField(8);

  @$pb.TagNumber(9)
  $fixnum.Int64 get lateCompletionCount => $_getI64(8);
  @$pb.TagNumber(9)
  set lateCompletionCount($fixnum.Int64 v) {
    $_setInt64(8, v);
  }

  @$pb.TagNumber(9)
  $core.bool hasLateCompletionCount() => $_has(8);
  @$pb.TagNumber(9)
  void clearLateCompletionCount() => $_clearField(9);

  @$pb.TagNumber(10)
  $fixnum.Int64 get laneRotationCount => $_getI64(9);
  @$pb.TagNumber(10)
  set laneRotationCount($fixnum.Int64 v) {
    $_setInt64(9, v);
  }

  @$pb.TagNumber(10)
  $core.bool hasLaneRotationCount() => $_has(9);
  @$pb.TagNumber(10)
  void clearLaneRotationCount() => $_clearField(10);

  @$pb.TagNumber(11)
  $fixnum.Int64 get laneExhaustionCount => $_getI64(10);
  @$pb.TagNumber(11)
  set laneExhaustionCount($fixnum.Int64 v) {
    $_setInt64(10, v);
  }

  @$pb.TagNumber(11)
  $core.bool hasLaneExhaustionCount() => $_has(10);
  @$pb.TagNumber(11)
  void clearLaneExhaustionCount() => $_clearField(11);

  @$pb.TagNumber(12)
  $fixnum.Int64 get terminalCallbackErrorCount => $_getI64(11);
  @$pb.TagNumber(12)
  set terminalCallbackErrorCount($fixnum.Int64 v) {
    $_setInt64(11, v);
  }

  @$pb.TagNumber(12)
  $core.bool hasTerminalCallbackErrorCount() => $_has(11);
  @$pb.TagNumber(12)
  void clearTerminalCallbackErrorCount() => $_clearField(12);
}

class UiHostDiagnostics extends $pb.GeneratedMessage {
  factory UiHostDiagnostics({
    UiSessionDiagnostics? currentSession,
    UiFrameDiagnostics? currentFrames,
    PointerInputDiagnostics? currentInput,
    UiSessionDiagnostics? previousSession,
    UiFrameDiagnostics? previousFrames,
    PointerInputDiagnostics? previousInput,
    UiWatchdogDiagnostics? watchdog,
    UiTelemetryOwnerDiagnostics? telemetryOwner,
  }) {
    final $result = create();
    if (currentSession != null) {
      $result.currentSession = currentSession;
    }
    if (currentFrames != null) {
      $result.currentFrames = currentFrames;
    }
    if (currentInput != null) {
      $result.currentInput = currentInput;
    }
    if (previousSession != null) {
      $result.previousSession = previousSession;
    }
    if (previousFrames != null) {
      $result.previousFrames = previousFrames;
    }
    if (previousInput != null) {
      $result.previousInput = previousInput;
    }
    if (watchdog != null) {
      $result.watchdog = watchdog;
    }
    if (telemetryOwner != null) {
      $result.telemetryOwner = telemetryOwner;
    }
    return $result;
  }
  UiHostDiagnostics._() : super();
  factory UiHostDiagnostics.fromBuffer($core.List<$core.int> i,
          [$pb.ExtensionRegistry r = $pb.ExtensionRegistry.EMPTY]) =>
      create()..mergeFromBuffer(i, r);
  factory UiHostDiagnostics.fromJson($core.String i,
          [$pb.ExtensionRegistry r = $pb.ExtensionRegistry.EMPTY]) =>
      create()..mergeFromJson(i, r);

  static final $pb.BuilderInfo _i = $pb.BuilderInfo(
      _omitMessageNames ? '' : 'UiHostDiagnostics',
      package: const $pb.PackageName(_omitMessageNames ? '' : 'netpilot.v1'),
      createEmptyInstance: create)
    ..aOM<UiSessionDiagnostics>(1, _omitFieldNames ? '' : 'currentSession',
        subBuilder: UiSessionDiagnostics.create)
    ..aOM<UiFrameDiagnostics>(2, _omitFieldNames ? '' : 'currentFrames',
        subBuilder: UiFrameDiagnostics.create)
    ..aOM<PointerInputDiagnostics>(3, _omitFieldNames ? '' : 'currentInput',
        subBuilder: PointerInputDiagnostics.create)
    ..aOM<UiSessionDiagnostics>(4, _omitFieldNames ? '' : 'previousSession',
        subBuilder: UiSessionDiagnostics.create)
    ..aOM<UiFrameDiagnostics>(5, _omitFieldNames ? '' : 'previousFrames',
        subBuilder: UiFrameDiagnostics.create)
    ..aOM<PointerInputDiagnostics>(6, _omitFieldNames ? '' : 'previousInput',
        subBuilder: PointerInputDiagnostics.create)
    ..aOM<UiWatchdogDiagnostics>(7, _omitFieldNames ? '' : 'watchdog',
        subBuilder: UiWatchdogDiagnostics.create)
    ..aOM<UiTelemetryOwnerDiagnostics>(
        8, _omitFieldNames ? '' : 'telemetryOwner',
        subBuilder: UiTelemetryOwnerDiagnostics.create)
    ..hasRequiredFields = false;

  @$core.Deprecated('Using this can add significant overhead to your binary. '
      'Use [GeneratedMessageGenericExtensions.deepCopy] instead. '
      'Will be removed in next major version')
  UiHostDiagnostics clone() => UiHostDiagnostics()..mergeFromMessage(this);
  @$core.Deprecated('Using this can add significant overhead to your binary. '
      'Use [GeneratedMessageGenericExtensions.rebuild] instead. '
      'Will be removed in next major version')
  UiHostDiagnostics copyWith(void Function(UiHostDiagnostics) updates) =>
      super.copyWith((message) => updates(message as UiHostDiagnostics))
          as UiHostDiagnostics;

  $pb.BuilderInfo get info_ => _i;

  @$core.pragma('dart2js:noInline')
  static UiHostDiagnostics create() => UiHostDiagnostics._();
  UiHostDiagnostics createEmptyInstance() => create();
  static $pb.PbList<UiHostDiagnostics> createRepeated() =>
      $pb.PbList<UiHostDiagnostics>();
  @$core.pragma('dart2js:noInline')
  static UiHostDiagnostics getDefault() => _defaultInstance ??=
      $pb.GeneratedMessage.$_defaultFor<UiHostDiagnostics>(create);
  static UiHostDiagnostics? _defaultInstance;

  @$pb.TagNumber(1)
  UiSessionDiagnostics get currentSession => $_getN(0);
  @$pb.TagNumber(1)
  set currentSession(UiSessionDiagnostics v) {
    $_setField(1, v);
  }

  @$pb.TagNumber(1)
  $core.bool hasCurrentSession() => $_has(0);
  @$pb.TagNumber(1)
  void clearCurrentSession() => $_clearField(1);
  @$pb.TagNumber(1)
  UiSessionDiagnostics ensureCurrentSession() => $_ensure(0);

  @$pb.TagNumber(2)
  UiFrameDiagnostics get currentFrames => $_getN(1);
  @$pb.TagNumber(2)
  set currentFrames(UiFrameDiagnostics v) {
    $_setField(2, v);
  }

  @$pb.TagNumber(2)
  $core.bool hasCurrentFrames() => $_has(1);
  @$pb.TagNumber(2)
  void clearCurrentFrames() => $_clearField(2);
  @$pb.TagNumber(2)
  UiFrameDiagnostics ensureCurrentFrames() => $_ensure(1);

  @$pb.TagNumber(3)
  PointerInputDiagnostics get currentInput => $_getN(2);
  @$pb.TagNumber(3)
  set currentInput(PointerInputDiagnostics v) {
    $_setField(3, v);
  }

  @$pb.TagNumber(3)
  $core.bool hasCurrentInput() => $_has(2);
  @$pb.TagNumber(3)
  void clearCurrentInput() => $_clearField(3);
  @$pb.TagNumber(3)
  PointerInputDiagnostics ensureCurrentInput() => $_ensure(2);

  @$pb.TagNumber(4)
  UiSessionDiagnostics get previousSession => $_getN(3);
  @$pb.TagNumber(4)
  set previousSession(UiSessionDiagnostics v) {
    $_setField(4, v);
  }

  @$pb.TagNumber(4)
  $core.bool hasPreviousSession() => $_has(3);
  @$pb.TagNumber(4)
  void clearPreviousSession() => $_clearField(4);
  @$pb.TagNumber(4)
  UiSessionDiagnostics ensurePreviousSession() => $_ensure(3);

  @$pb.TagNumber(5)
  UiFrameDiagnostics get previousFrames => $_getN(4);
  @$pb.TagNumber(5)
  set previousFrames(UiFrameDiagnostics v) {
    $_setField(5, v);
  }

  @$pb.TagNumber(5)
  $core.bool hasPreviousFrames() => $_has(4);
  @$pb.TagNumber(5)
  void clearPreviousFrames() => $_clearField(5);
  @$pb.TagNumber(5)
  UiFrameDiagnostics ensurePreviousFrames() => $_ensure(4);

  @$pb.TagNumber(6)
  PointerInputDiagnostics get previousInput => $_getN(5);
  @$pb.TagNumber(6)
  set previousInput(PointerInputDiagnostics v) {
    $_setField(6, v);
  }

  @$pb.TagNumber(6)
  $core.bool hasPreviousInput() => $_has(5);
  @$pb.TagNumber(6)
  void clearPreviousInput() => $_clearField(6);
  @$pb.TagNumber(6)
  PointerInputDiagnostics ensurePreviousInput() => $_ensure(5);

  @$pb.TagNumber(7)
  UiWatchdogDiagnostics get watchdog => $_getN(6);
  @$pb.TagNumber(7)
  set watchdog(UiWatchdogDiagnostics v) {
    $_setField(7, v);
  }

  @$pb.TagNumber(7)
  $core.bool hasWatchdog() => $_has(6);
  @$pb.TagNumber(7)
  void clearWatchdog() => $_clearField(7);
  @$pb.TagNumber(7)
  UiWatchdogDiagnostics ensureWatchdog() => $_ensure(6);

  @$pb.TagNumber(8)
  UiTelemetryOwnerDiagnostics get telemetryOwner => $_getN(7);
  @$pb.TagNumber(8)
  set telemetryOwner(UiTelemetryOwnerDiagnostics v) {
    $_setField(8, v);
  }

  @$pb.TagNumber(8)
  $core.bool hasTelemetryOwner() => $_has(7);
  @$pb.TagNumber(8)
  void clearTelemetryOwner() => $_clearField(8);
  @$pb.TagNumber(8)
  UiTelemetryOwnerDiagnostics ensureTelemetryOwner() => $_ensure(7);
}

class AndroidOsDiagnostics extends $pb.GeneratedMessage {
  factory AndroidOsDiagnostics({
    $core.int? sdkInt,
    $core.String? release,
  }) {
    final $result = create();
    if (sdkInt != null) {
      $result.sdkInt = sdkInt;
    }
    if (release != null) {
      $result.release = release;
    }
    return $result;
  }
  AndroidOsDiagnostics._() : super();
  factory AndroidOsDiagnostics.fromBuffer($core.List<$core.int> i,
          [$pb.ExtensionRegistry r = $pb.ExtensionRegistry.EMPTY]) =>
      create()..mergeFromBuffer(i, r);
  factory AndroidOsDiagnostics.fromJson($core.String i,
          [$pb.ExtensionRegistry r = $pb.ExtensionRegistry.EMPTY]) =>
      create()..mergeFromJson(i, r);

  static final $pb.BuilderInfo _i = $pb.BuilderInfo(
      _omitMessageNames ? '' : 'AndroidOsDiagnostics',
      package: const $pb.PackageName(_omitMessageNames ? '' : 'netpilot.v1'),
      createEmptyInstance: create)
    ..a<$core.int>(1, _omitFieldNames ? '' : 'sdkInt', $pb.PbFieldType.OU3)
    ..aOS(2, _omitFieldNames ? '' : 'release')
    ..hasRequiredFields = false;

  @$core.Deprecated('Using this can add significant overhead to your binary. '
      'Use [GeneratedMessageGenericExtensions.deepCopy] instead. '
      'Will be removed in next major version')
  AndroidOsDiagnostics clone() =>
      AndroidOsDiagnostics()..mergeFromMessage(this);
  @$core.Deprecated('Using this can add significant overhead to your binary. '
      'Use [GeneratedMessageGenericExtensions.rebuild] instead. '
      'Will be removed in next major version')
  AndroidOsDiagnostics copyWith(void Function(AndroidOsDiagnostics) updates) =>
      super.copyWith((message) => updates(message as AndroidOsDiagnostics))
          as AndroidOsDiagnostics;

  $pb.BuilderInfo get info_ => _i;

  @$core.pragma('dart2js:noInline')
  static AndroidOsDiagnostics create() => AndroidOsDiagnostics._();
  AndroidOsDiagnostics createEmptyInstance() => create();
  static $pb.PbList<AndroidOsDiagnostics> createRepeated() =>
      $pb.PbList<AndroidOsDiagnostics>();
  @$core.pragma('dart2js:noInline')
  static AndroidOsDiagnostics getDefault() => _defaultInstance ??=
      $pb.GeneratedMessage.$_defaultFor<AndroidOsDiagnostics>(create);
  static AndroidOsDiagnostics? _defaultInstance;

  @$pb.TagNumber(1)
  $core.int get sdkInt => $_getIZ(0);
  @$pb.TagNumber(1)
  set sdkInt($core.int v) {
    $_setUnsignedInt32(0, v);
  }

  @$pb.TagNumber(1)
  $core.bool hasSdkInt() => $_has(0);
  @$pb.TagNumber(1)
  void clearSdkInt() => $_clearField(1);

  @$pb.TagNumber(2)
  $core.String get release => $_getSZ(1);
  @$pb.TagNumber(2)
  set release($core.String v) {
    $_setString(1, v);
  }

  @$pb.TagNumber(2)
  $core.bool hasRelease() => $_has(1);
  @$pb.TagNumber(2)
  void clearRelease() => $_clearField(2);
}

class AndroidDeviceDiagnostics extends $pb.GeneratedMessage {
  factory AndroidDeviceDiagnostics({
    $core.String? manufacturer,
    $core.String? model,
    $core.String? brand,
    $core.Iterable<$core.String>? supportedAbis,
  }) {
    final $result = create();
    if (manufacturer != null) {
      $result.manufacturer = manufacturer;
    }
    if (model != null) {
      $result.model = model;
    }
    if (brand != null) {
      $result.brand = brand;
    }
    if (supportedAbis != null) {
      $result.supportedAbis.addAll(supportedAbis);
    }
    return $result;
  }
  AndroidDeviceDiagnostics._() : super();
  factory AndroidDeviceDiagnostics.fromBuffer($core.List<$core.int> i,
          [$pb.ExtensionRegistry r = $pb.ExtensionRegistry.EMPTY]) =>
      create()..mergeFromBuffer(i, r);
  factory AndroidDeviceDiagnostics.fromJson($core.String i,
          [$pb.ExtensionRegistry r = $pb.ExtensionRegistry.EMPTY]) =>
      create()..mergeFromJson(i, r);

  static final $pb.BuilderInfo _i = $pb.BuilderInfo(
      _omitMessageNames ? '' : 'AndroidDeviceDiagnostics',
      package: const $pb.PackageName(_omitMessageNames ? '' : 'netpilot.v1'),
      createEmptyInstance: create)
    ..aOS(1, _omitFieldNames ? '' : 'manufacturer')
    ..aOS(2, _omitFieldNames ? '' : 'model')
    ..aOS(3, _omitFieldNames ? '' : 'brand')
    ..pPS(4, _omitFieldNames ? '' : 'supportedAbis')
    ..hasRequiredFields = false;

  @$core.Deprecated('Using this can add significant overhead to your binary. '
      'Use [GeneratedMessageGenericExtensions.deepCopy] instead. '
      'Will be removed in next major version')
  AndroidDeviceDiagnostics clone() =>
      AndroidDeviceDiagnostics()..mergeFromMessage(this);
  @$core.Deprecated('Using this can add significant overhead to your binary. '
      'Use [GeneratedMessageGenericExtensions.rebuild] instead. '
      'Will be removed in next major version')
  AndroidDeviceDiagnostics copyWith(
          void Function(AndroidDeviceDiagnostics) updates) =>
      super.copyWith((message) => updates(message as AndroidDeviceDiagnostics))
          as AndroidDeviceDiagnostics;

  $pb.BuilderInfo get info_ => _i;

  @$core.pragma('dart2js:noInline')
  static AndroidDeviceDiagnostics create() => AndroidDeviceDiagnostics._();
  AndroidDeviceDiagnostics createEmptyInstance() => create();
  static $pb.PbList<AndroidDeviceDiagnostics> createRepeated() =>
      $pb.PbList<AndroidDeviceDiagnostics>();
  @$core.pragma('dart2js:noInline')
  static AndroidDeviceDiagnostics getDefault() => _defaultInstance ??=
      $pb.GeneratedMessage.$_defaultFor<AndroidDeviceDiagnostics>(create);
  static AndroidDeviceDiagnostics? _defaultInstance;

  @$pb.TagNumber(1)
  $core.String get manufacturer => $_getSZ(0);
  @$pb.TagNumber(1)
  set manufacturer($core.String v) {
    $_setString(0, v);
  }

  @$pb.TagNumber(1)
  $core.bool hasManufacturer() => $_has(0);
  @$pb.TagNumber(1)
  void clearManufacturer() => $_clearField(1);

  @$pb.TagNumber(2)
  $core.String get model => $_getSZ(1);
  @$pb.TagNumber(2)
  set model($core.String v) {
    $_setString(1, v);
  }

  @$pb.TagNumber(2)
  $core.bool hasModel() => $_has(1);
  @$pb.TagNumber(2)
  void clearModel() => $_clearField(2);

  @$pb.TagNumber(3)
  $core.String get brand => $_getSZ(2);
  @$pb.TagNumber(3)
  set brand($core.String v) {
    $_setString(2, v);
  }

  @$pb.TagNumber(3)
  $core.bool hasBrand() => $_has(2);
  @$pb.TagNumber(3)
  void clearBrand() => $_clearField(3);

  @$pb.TagNumber(4)
  $pb.PbList<$core.String> get supportedAbis => $_getList(3);
}

class AndroidMainLooperDiagnostics extends $pb.GeneratedMessage {
  factory AndroidMainLooperDiagnostics({
    $fixnum.Int64? sessionStartedUnixMs,
    $fixnum.Int64? lastPingUnixMs,
    $fixnum.Int64? lastAckUnixMs,
    $core.bool? pending,
    $fixnum.Int64? pendingLagMs,
    $fixnum.Int64? lastLagMs,
    $fixnum.Int64? maxLagMs,
    $fixnum.Int64? stallCount,
    $fixnum.Int64? lastStallUnixMs,
    $fixnum.Int64? lastStallLagMs,
    $core.String? lastStallStack,
  }) {
    final $result = create();
    if (sessionStartedUnixMs != null) {
      $result.sessionStartedUnixMs = sessionStartedUnixMs;
    }
    if (lastPingUnixMs != null) {
      $result.lastPingUnixMs = lastPingUnixMs;
    }
    if (lastAckUnixMs != null) {
      $result.lastAckUnixMs = lastAckUnixMs;
    }
    if (pending != null) {
      $result.pending = pending;
    }
    if (pendingLagMs != null) {
      $result.pendingLagMs = pendingLagMs;
    }
    if (lastLagMs != null) {
      $result.lastLagMs = lastLagMs;
    }
    if (maxLagMs != null) {
      $result.maxLagMs = maxLagMs;
    }
    if (stallCount != null) {
      $result.stallCount = stallCount;
    }
    if (lastStallUnixMs != null) {
      $result.lastStallUnixMs = lastStallUnixMs;
    }
    if (lastStallLagMs != null) {
      $result.lastStallLagMs = lastStallLagMs;
    }
    if (lastStallStack != null) {
      $result.lastStallStack = lastStallStack;
    }
    return $result;
  }
  AndroidMainLooperDiagnostics._() : super();
  factory AndroidMainLooperDiagnostics.fromBuffer($core.List<$core.int> i,
          [$pb.ExtensionRegistry r = $pb.ExtensionRegistry.EMPTY]) =>
      create()..mergeFromBuffer(i, r);
  factory AndroidMainLooperDiagnostics.fromJson($core.String i,
          [$pb.ExtensionRegistry r = $pb.ExtensionRegistry.EMPTY]) =>
      create()..mergeFromJson(i, r);

  static final $pb.BuilderInfo _i = $pb.BuilderInfo(
      _omitMessageNames ? '' : 'AndroidMainLooperDiagnostics',
      package: const $pb.PackageName(_omitMessageNames ? '' : 'netpilot.v1'),
      createEmptyInstance: create)
    ..aInt64(1, _omitFieldNames ? '' : 'sessionStartedUnixMs')
    ..aInt64(2, _omitFieldNames ? '' : 'lastPingUnixMs')
    ..aInt64(3, _omitFieldNames ? '' : 'lastAckUnixMs')
    ..aOB(4, _omitFieldNames ? '' : 'pending')
    ..a<$fixnum.Int64>(
        5, _omitFieldNames ? '' : 'pendingLagMs', $pb.PbFieldType.OU6,
        defaultOrMaker: $fixnum.Int64.ZERO)
    ..a<$fixnum.Int64>(
        6, _omitFieldNames ? '' : 'lastLagMs', $pb.PbFieldType.OU6,
        defaultOrMaker: $fixnum.Int64.ZERO)
    ..a<$fixnum.Int64>(
        7, _omitFieldNames ? '' : 'maxLagMs', $pb.PbFieldType.OU6,
        defaultOrMaker: $fixnum.Int64.ZERO)
    ..a<$fixnum.Int64>(
        8, _omitFieldNames ? '' : 'stallCount', $pb.PbFieldType.OU6,
        defaultOrMaker: $fixnum.Int64.ZERO)
    ..aInt64(9, _omitFieldNames ? '' : 'lastStallUnixMs')
    ..a<$fixnum.Int64>(
        10, _omitFieldNames ? '' : 'lastStallLagMs', $pb.PbFieldType.OU6,
        defaultOrMaker: $fixnum.Int64.ZERO)
    ..aOS(11, _omitFieldNames ? '' : 'lastStallStack')
    ..hasRequiredFields = false;

  @$core.Deprecated('Using this can add significant overhead to your binary. '
      'Use [GeneratedMessageGenericExtensions.deepCopy] instead. '
      'Will be removed in next major version')
  AndroidMainLooperDiagnostics clone() =>
      AndroidMainLooperDiagnostics()..mergeFromMessage(this);
  @$core.Deprecated('Using this can add significant overhead to your binary. '
      'Use [GeneratedMessageGenericExtensions.rebuild] instead. '
      'Will be removed in next major version')
  AndroidMainLooperDiagnostics copyWith(
          void Function(AndroidMainLooperDiagnostics) updates) =>
      super.copyWith(
              (message) => updates(message as AndroidMainLooperDiagnostics))
          as AndroidMainLooperDiagnostics;

  $pb.BuilderInfo get info_ => _i;

  @$core.pragma('dart2js:noInline')
  static AndroidMainLooperDiagnostics create() =>
      AndroidMainLooperDiagnostics._();
  AndroidMainLooperDiagnostics createEmptyInstance() => create();
  static $pb.PbList<AndroidMainLooperDiagnostics> createRepeated() =>
      $pb.PbList<AndroidMainLooperDiagnostics>();
  @$core.pragma('dart2js:noInline')
  static AndroidMainLooperDiagnostics getDefault() => _defaultInstance ??=
      $pb.GeneratedMessage.$_defaultFor<AndroidMainLooperDiagnostics>(create);
  static AndroidMainLooperDiagnostics? _defaultInstance;

  @$pb.TagNumber(1)
  $fixnum.Int64 get sessionStartedUnixMs => $_getI64(0);
  @$pb.TagNumber(1)
  set sessionStartedUnixMs($fixnum.Int64 v) {
    $_setInt64(0, v);
  }

  @$pb.TagNumber(1)
  $core.bool hasSessionStartedUnixMs() => $_has(0);
  @$pb.TagNumber(1)
  void clearSessionStartedUnixMs() => $_clearField(1);

  @$pb.TagNumber(2)
  $fixnum.Int64 get lastPingUnixMs => $_getI64(1);
  @$pb.TagNumber(2)
  set lastPingUnixMs($fixnum.Int64 v) {
    $_setInt64(1, v);
  }

  @$pb.TagNumber(2)
  $core.bool hasLastPingUnixMs() => $_has(1);
  @$pb.TagNumber(2)
  void clearLastPingUnixMs() => $_clearField(2);

  @$pb.TagNumber(3)
  $fixnum.Int64 get lastAckUnixMs => $_getI64(2);
  @$pb.TagNumber(3)
  set lastAckUnixMs($fixnum.Int64 v) {
    $_setInt64(2, v);
  }

  @$pb.TagNumber(3)
  $core.bool hasLastAckUnixMs() => $_has(2);
  @$pb.TagNumber(3)
  void clearLastAckUnixMs() => $_clearField(3);

  @$pb.TagNumber(4)
  $core.bool get pending => $_getBF(3);
  @$pb.TagNumber(4)
  set pending($core.bool v) {
    $_setBool(3, v);
  }

  @$pb.TagNumber(4)
  $core.bool hasPending() => $_has(3);
  @$pb.TagNumber(4)
  void clearPending() => $_clearField(4);

  @$pb.TagNumber(5)
  $fixnum.Int64 get pendingLagMs => $_getI64(4);
  @$pb.TagNumber(5)
  set pendingLagMs($fixnum.Int64 v) {
    $_setInt64(4, v);
  }

  @$pb.TagNumber(5)
  $core.bool hasPendingLagMs() => $_has(4);
  @$pb.TagNumber(5)
  void clearPendingLagMs() => $_clearField(5);

  @$pb.TagNumber(6)
  $fixnum.Int64 get lastLagMs => $_getI64(5);
  @$pb.TagNumber(6)
  set lastLagMs($fixnum.Int64 v) {
    $_setInt64(5, v);
  }

  @$pb.TagNumber(6)
  $core.bool hasLastLagMs() => $_has(5);
  @$pb.TagNumber(6)
  void clearLastLagMs() => $_clearField(6);

  @$pb.TagNumber(7)
  $fixnum.Int64 get maxLagMs => $_getI64(6);
  @$pb.TagNumber(7)
  set maxLagMs($fixnum.Int64 v) {
    $_setInt64(6, v);
  }

  @$pb.TagNumber(7)
  $core.bool hasMaxLagMs() => $_has(6);
  @$pb.TagNumber(7)
  void clearMaxLagMs() => $_clearField(7);

  @$pb.TagNumber(8)
  $fixnum.Int64 get stallCount => $_getI64(7);
  @$pb.TagNumber(8)
  set stallCount($fixnum.Int64 v) {
    $_setInt64(7, v);
  }

  @$pb.TagNumber(8)
  $core.bool hasStallCount() => $_has(7);
  @$pb.TagNumber(8)
  void clearStallCount() => $_clearField(8);

  @$pb.TagNumber(9)
  $fixnum.Int64 get lastStallUnixMs => $_getI64(8);
  @$pb.TagNumber(9)
  set lastStallUnixMs($fixnum.Int64 v) {
    $_setInt64(8, v);
  }

  @$pb.TagNumber(9)
  $core.bool hasLastStallUnixMs() => $_has(8);
  @$pb.TagNumber(9)
  void clearLastStallUnixMs() => $_clearField(9);

  @$pb.TagNumber(10)
  $fixnum.Int64 get lastStallLagMs => $_getI64(9);
  @$pb.TagNumber(10)
  set lastStallLagMs($fixnum.Int64 v) {
    $_setInt64(9, v);
  }

  @$pb.TagNumber(10)
  $core.bool hasLastStallLagMs() => $_has(9);
  @$pb.TagNumber(10)
  void clearLastStallLagMs() => $_clearField(10);

  @$pb.TagNumber(11)
  $core.String get lastStallStack => $_getSZ(10);
  @$pb.TagNumber(11)
  set lastStallStack($core.String v) {
    $_setString(10, v);
  }

  @$pb.TagNumber(11)
  $core.bool hasLastStallStack() => $_has(10);
  @$pb.TagNumber(11)
  void clearLastStallStack() => $_clearField(11);
}

/// AndroidApplicationExitInfo is the typed platform extension for Android's
/// ApplicationExitInfo evidence. Raw numeric values are preserved so future OS
/// reason and importance values remain lossless.
class AndroidApplicationExitInfo extends $pb.GeneratedMessage {
  factory AndroidApplicationExitInfo({
    $core.String? reason,
    $core.int? reasonCode,
    $fixnum.Int64? timestampUnixMs,
    $core.int? importance,
    $core.int? status,
    $fixnum.Int64? pssKb,
    $fixnum.Int64? rssKb,
    $core.String? description,
  }) {
    final $result = create();
    if (reason != null) {
      $result.reason = reason;
    }
    if (reasonCode != null) {
      $result.reasonCode = reasonCode;
    }
    if (timestampUnixMs != null) {
      $result.timestampUnixMs = timestampUnixMs;
    }
    if (importance != null) {
      $result.importance = importance;
    }
    if (status != null) {
      $result.status = status;
    }
    if (pssKb != null) {
      $result.pssKb = pssKb;
    }
    if (rssKb != null) {
      $result.rssKb = rssKb;
    }
    if (description != null) {
      $result.description = description;
    }
    return $result;
  }
  AndroidApplicationExitInfo._() : super();
  factory AndroidApplicationExitInfo.fromBuffer($core.List<$core.int> i,
          [$pb.ExtensionRegistry r = $pb.ExtensionRegistry.EMPTY]) =>
      create()..mergeFromBuffer(i, r);
  factory AndroidApplicationExitInfo.fromJson($core.String i,
          [$pb.ExtensionRegistry r = $pb.ExtensionRegistry.EMPTY]) =>
      create()..mergeFromJson(i, r);

  static final $pb.BuilderInfo _i = $pb.BuilderInfo(
      _omitMessageNames ? '' : 'AndroidApplicationExitInfo',
      package: const $pb.PackageName(_omitMessageNames ? '' : 'netpilot.v1'),
      createEmptyInstance: create)
    ..aOS(1, _omitFieldNames ? '' : 'reason')
    ..a<$core.int>(2, _omitFieldNames ? '' : 'reasonCode', $pb.PbFieldType.O3)
    ..aInt64(3, _omitFieldNames ? '' : 'timestampUnixMs')
    ..a<$core.int>(4, _omitFieldNames ? '' : 'importance', $pb.PbFieldType.O3)
    ..a<$core.int>(5, _omitFieldNames ? '' : 'status', $pb.PbFieldType.O3)
    ..a<$fixnum.Int64>(6, _omitFieldNames ? '' : 'pssKb', $pb.PbFieldType.OU6,
        defaultOrMaker: $fixnum.Int64.ZERO)
    ..a<$fixnum.Int64>(7, _omitFieldNames ? '' : 'rssKb', $pb.PbFieldType.OU6,
        defaultOrMaker: $fixnum.Int64.ZERO)
    ..aOS(8, _omitFieldNames ? '' : 'description')
    ..hasRequiredFields = false;

  @$core.Deprecated('Using this can add significant overhead to your binary. '
      'Use [GeneratedMessageGenericExtensions.deepCopy] instead. '
      'Will be removed in next major version')
  AndroidApplicationExitInfo clone() =>
      AndroidApplicationExitInfo()..mergeFromMessage(this);
  @$core.Deprecated('Using this can add significant overhead to your binary. '
      'Use [GeneratedMessageGenericExtensions.rebuild] instead. '
      'Will be removed in next major version')
  AndroidApplicationExitInfo copyWith(
          void Function(AndroidApplicationExitInfo) updates) =>
      super.copyWith(
              (message) => updates(message as AndroidApplicationExitInfo))
          as AndroidApplicationExitInfo;

  $pb.BuilderInfo get info_ => _i;

  @$core.pragma('dart2js:noInline')
  static AndroidApplicationExitInfo create() => AndroidApplicationExitInfo._();
  AndroidApplicationExitInfo createEmptyInstance() => create();
  static $pb.PbList<AndroidApplicationExitInfo> createRepeated() =>
      $pb.PbList<AndroidApplicationExitInfo>();
  @$core.pragma('dart2js:noInline')
  static AndroidApplicationExitInfo getDefault() => _defaultInstance ??=
      $pb.GeneratedMessage.$_defaultFor<AndroidApplicationExitInfo>(create);
  static AndroidApplicationExitInfo? _defaultInstance;

  @$pb.TagNumber(1)
  $core.String get reason => $_getSZ(0);
  @$pb.TagNumber(1)
  set reason($core.String v) {
    $_setString(0, v);
  }

  @$pb.TagNumber(1)
  $core.bool hasReason() => $_has(0);
  @$pb.TagNumber(1)
  void clearReason() => $_clearField(1);

  @$pb.TagNumber(2)
  $core.int get reasonCode => $_getIZ(1);
  @$pb.TagNumber(2)
  set reasonCode($core.int v) {
    $_setSignedInt32(1, v);
  }

  @$pb.TagNumber(2)
  $core.bool hasReasonCode() => $_has(1);
  @$pb.TagNumber(2)
  void clearReasonCode() => $_clearField(2);

  @$pb.TagNumber(3)
  $fixnum.Int64 get timestampUnixMs => $_getI64(2);
  @$pb.TagNumber(3)
  set timestampUnixMs($fixnum.Int64 v) {
    $_setInt64(2, v);
  }

  @$pb.TagNumber(3)
  $core.bool hasTimestampUnixMs() => $_has(2);
  @$pb.TagNumber(3)
  void clearTimestampUnixMs() => $_clearField(3);

  @$pb.TagNumber(4)
  $core.int get importance => $_getIZ(3);
  @$pb.TagNumber(4)
  set importance($core.int v) {
    $_setSignedInt32(3, v);
  }

  @$pb.TagNumber(4)
  $core.bool hasImportance() => $_has(3);
  @$pb.TagNumber(4)
  void clearImportance() => $_clearField(4);

  @$pb.TagNumber(5)
  $core.int get status => $_getIZ(4);
  @$pb.TagNumber(5)
  set status($core.int v) {
    $_setSignedInt32(4, v);
  }

  @$pb.TagNumber(5)
  $core.bool hasStatus() => $_has(4);
  @$pb.TagNumber(5)
  void clearStatus() => $_clearField(5);

  @$pb.TagNumber(6)
  $fixnum.Int64 get pssKb => $_getI64(5);
  @$pb.TagNumber(6)
  set pssKb($fixnum.Int64 v) {
    $_setInt64(5, v);
  }

  @$pb.TagNumber(6)
  $core.bool hasPssKb() => $_has(5);
  @$pb.TagNumber(6)
  void clearPssKb() => $_clearField(6);

  @$pb.TagNumber(7)
  $fixnum.Int64 get rssKb => $_getI64(6);
  @$pb.TagNumber(7)
  set rssKb($fixnum.Int64 v) {
    $_setInt64(6, v);
  }

  @$pb.TagNumber(7)
  $core.bool hasRssKb() => $_has(6);
  @$pb.TagNumber(7)
  void clearRssKb() => $_clearField(7);

  @$pb.TagNumber(8)
  $core.String get description => $_getSZ(7);
  @$pb.TagNumber(8)
  set description($core.String v) {
    $_setString(7, v);
  }

  @$pb.TagNumber(8)
  $core.bool hasDescription() => $_has(7);
  @$pb.TagNumber(8)
  void clearDescription() => $_clearField(8);
}

/// AndroidVpnExactRouteDiagnostics is a redacted, generation-fenced observation of one physical
/// route handoff. Session tokens are deliberately excluded.
class AndroidVpnExactRouteDiagnostics extends $pb.GeneratedMessage {
  factory AndroidVpnExactRouteDiagnostics({
    $fixnum.Int64? serviceGeneration,
    $fixnum.Int64? tunGeneration,
    $fixnum.Int64? monitorGeneration,
    $fixnum.Int64? transactionStateRevision,
    $fixnum.Int64? networkRevision,
    $fixnum.Int64? commitRevision,
    $fixnum.Int64? routeGateGeneration,
    $fixnum.Int64? networkHandle,
    $core.Iterable<$core.String>? dnsServers,
    $core.bool? running,
    $core.bool? ready,
    $core.bool? cleanupPending,
    $core.String? coordinatorPhase,
    $core.String? failureStage,
    $core.String? failureKind,
    $core.String? failureDetail,
    $fixnum.Int64? sessionGeneration,
    $fixnum.Int64? sessionRevision,
    $core.bool? exactOwnerConsistent,
    $core.bool? exactTunGenerationConsistent,
    $core.bool? readyInvariantsSatisfied,
    $fixnum.Int64? routeAttemptCount,
    $fixnum.Int64? routeSuccessCount,
    $fixnum.Int64? protectRejectedCount,
    $fixnum.Int64? bindFailureCount,
    $fixnum.Int64? staleLeaseRejectedCount,
    $fixnum.Int64? invalidFdRejectedCount,
  }) {
    final $result = create();
    if (serviceGeneration != null) {
      $result.serviceGeneration = serviceGeneration;
    }
    if (tunGeneration != null) {
      $result.tunGeneration = tunGeneration;
    }
    if (monitorGeneration != null) {
      $result.monitorGeneration = monitorGeneration;
    }
    if (transactionStateRevision != null) {
      $result.transactionStateRevision = transactionStateRevision;
    }
    if (networkRevision != null) {
      $result.networkRevision = networkRevision;
    }
    if (commitRevision != null) {
      $result.commitRevision = commitRevision;
    }
    if (routeGateGeneration != null) {
      $result.routeGateGeneration = routeGateGeneration;
    }
    if (networkHandle != null) {
      $result.networkHandle = networkHandle;
    }
    if (dnsServers != null) {
      $result.dnsServers.addAll(dnsServers);
    }
    if (running != null) {
      $result.running = running;
    }
    if (ready != null) {
      $result.ready = ready;
    }
    if (cleanupPending != null) {
      $result.cleanupPending = cleanupPending;
    }
    if (coordinatorPhase != null) {
      $result.coordinatorPhase = coordinatorPhase;
    }
    if (failureStage != null) {
      $result.failureStage = failureStage;
    }
    if (failureKind != null) {
      $result.failureKind = failureKind;
    }
    if (failureDetail != null) {
      $result.failureDetail = failureDetail;
    }
    if (sessionGeneration != null) {
      $result.sessionGeneration = sessionGeneration;
    }
    if (sessionRevision != null) {
      $result.sessionRevision = sessionRevision;
    }
    if (exactOwnerConsistent != null) {
      $result.exactOwnerConsistent = exactOwnerConsistent;
    }
    if (exactTunGenerationConsistent != null) {
      $result.exactTunGenerationConsistent = exactTunGenerationConsistent;
    }
    if (readyInvariantsSatisfied != null) {
      $result.readyInvariantsSatisfied = readyInvariantsSatisfied;
    }
    if (routeAttemptCount != null) {
      $result.routeAttemptCount = routeAttemptCount;
    }
    if (routeSuccessCount != null) {
      $result.routeSuccessCount = routeSuccessCount;
    }
    if (protectRejectedCount != null) {
      $result.protectRejectedCount = protectRejectedCount;
    }
    if (bindFailureCount != null) {
      $result.bindFailureCount = bindFailureCount;
    }
    if (staleLeaseRejectedCount != null) {
      $result.staleLeaseRejectedCount = staleLeaseRejectedCount;
    }
    if (invalidFdRejectedCount != null) {
      $result.invalidFdRejectedCount = invalidFdRejectedCount;
    }
    return $result;
  }
  AndroidVpnExactRouteDiagnostics._() : super();
  factory AndroidVpnExactRouteDiagnostics.fromBuffer($core.List<$core.int> i,
          [$pb.ExtensionRegistry r = $pb.ExtensionRegistry.EMPTY]) =>
      create()..mergeFromBuffer(i, r);
  factory AndroidVpnExactRouteDiagnostics.fromJson($core.String i,
          [$pb.ExtensionRegistry r = $pb.ExtensionRegistry.EMPTY]) =>
      create()..mergeFromJson(i, r);

  static final $pb.BuilderInfo _i = $pb.BuilderInfo(
      _omitMessageNames ? '' : 'AndroidVpnExactRouteDiagnostics',
      package: const $pb.PackageName(_omitMessageNames ? '' : 'netpilot.v1'),
      createEmptyInstance: create)
    ..a<$fixnum.Int64>(
        1, _omitFieldNames ? '' : 'serviceGeneration', $pb.PbFieldType.OU6,
        defaultOrMaker: $fixnum.Int64.ZERO)
    ..a<$fixnum.Int64>(
        2, _omitFieldNames ? '' : 'tunGeneration', $pb.PbFieldType.OU6,
        defaultOrMaker: $fixnum.Int64.ZERO)
    ..a<$fixnum.Int64>(
        3, _omitFieldNames ? '' : 'monitorGeneration', $pb.PbFieldType.OU6,
        defaultOrMaker: $fixnum.Int64.ZERO)
    ..a<$fixnum.Int64>(4, _omitFieldNames ? '' : 'transactionStateRevision',
        $pb.PbFieldType.OU6,
        defaultOrMaker: $fixnum.Int64.ZERO)
    ..a<$fixnum.Int64>(
        5, _omitFieldNames ? '' : 'networkRevision', $pb.PbFieldType.OU6,
        defaultOrMaker: $fixnum.Int64.ZERO)
    ..a<$fixnum.Int64>(
        6, _omitFieldNames ? '' : 'commitRevision', $pb.PbFieldType.OU6,
        defaultOrMaker: $fixnum.Int64.ZERO)
    ..a<$fixnum.Int64>(
        7, _omitFieldNames ? '' : 'routeGateGeneration', $pb.PbFieldType.OU6,
        defaultOrMaker: $fixnum.Int64.ZERO)
    ..a<$fixnum.Int64>(
        8, _omitFieldNames ? '' : 'networkHandle', $pb.PbFieldType.OU6,
        defaultOrMaker: $fixnum.Int64.ZERO)
    ..pPS(9, _omitFieldNames ? '' : 'dnsServers')
    ..aOB(10, _omitFieldNames ? '' : 'running')
    ..aOB(11, _omitFieldNames ? '' : 'ready')
    ..aOB(12, _omitFieldNames ? '' : 'cleanupPending')
    ..aOS(13, _omitFieldNames ? '' : 'coordinatorPhase')
    ..aOS(14, _omitFieldNames ? '' : 'failureStage')
    ..aOS(15, _omitFieldNames ? '' : 'failureKind')
    ..aOS(16, _omitFieldNames ? '' : 'failureDetail')
    ..a<$fixnum.Int64>(
        17, _omitFieldNames ? '' : 'sessionGeneration', $pb.PbFieldType.OU6,
        defaultOrMaker: $fixnum.Int64.ZERO)
    ..a<$fixnum.Int64>(
        18, _omitFieldNames ? '' : 'sessionRevision', $pb.PbFieldType.OU6,
        defaultOrMaker: $fixnum.Int64.ZERO)
    ..aOB(19, _omitFieldNames ? '' : 'exactOwnerConsistent')
    ..aOB(20, _omitFieldNames ? '' : 'exactTunGenerationConsistent')
    ..aOB(21, _omitFieldNames ? '' : 'readyInvariantsSatisfied')
    ..a<$fixnum.Int64>(
        22, _omitFieldNames ? '' : 'routeAttemptCount', $pb.PbFieldType.OU6,
        defaultOrMaker: $fixnum.Int64.ZERO)
    ..a<$fixnum.Int64>(
        23, _omitFieldNames ? '' : 'routeSuccessCount', $pb.PbFieldType.OU6,
        defaultOrMaker: $fixnum.Int64.ZERO)
    ..a<$fixnum.Int64>(
        24, _omitFieldNames ? '' : 'protectRejectedCount', $pb.PbFieldType.OU6,
        defaultOrMaker: $fixnum.Int64.ZERO)
    ..a<$fixnum.Int64>(
        25, _omitFieldNames ? '' : 'bindFailureCount', $pb.PbFieldType.OU6,
        defaultOrMaker: $fixnum.Int64.ZERO)
    ..a<$fixnum.Int64>(26, _omitFieldNames ? '' : 'staleLeaseRejectedCount',
        $pb.PbFieldType.OU6,
        defaultOrMaker: $fixnum.Int64.ZERO)
    ..a<$fixnum.Int64>(27, _omitFieldNames ? '' : 'invalidFdRejectedCount',
        $pb.PbFieldType.OU6,
        defaultOrMaker: $fixnum.Int64.ZERO)
    ..hasRequiredFields = false;

  @$core.Deprecated('Using this can add significant overhead to your binary. '
      'Use [GeneratedMessageGenericExtensions.deepCopy] instead. '
      'Will be removed in next major version')
  AndroidVpnExactRouteDiagnostics clone() =>
      AndroidVpnExactRouteDiagnostics()..mergeFromMessage(this);
  @$core.Deprecated('Using this can add significant overhead to your binary. '
      'Use [GeneratedMessageGenericExtensions.rebuild] instead. '
      'Will be removed in next major version')
  AndroidVpnExactRouteDiagnostics copyWith(
          void Function(AndroidVpnExactRouteDiagnostics) updates) =>
      super.copyWith(
              (message) => updates(message as AndroidVpnExactRouteDiagnostics))
          as AndroidVpnExactRouteDiagnostics;

  $pb.BuilderInfo get info_ => _i;

  @$core.pragma('dart2js:noInline')
  static AndroidVpnExactRouteDiagnostics create() =>
      AndroidVpnExactRouteDiagnostics._();
  AndroidVpnExactRouteDiagnostics createEmptyInstance() => create();
  static $pb.PbList<AndroidVpnExactRouteDiagnostics> createRepeated() =>
      $pb.PbList<AndroidVpnExactRouteDiagnostics>();
  @$core.pragma('dart2js:noInline')
  static AndroidVpnExactRouteDiagnostics getDefault() => _defaultInstance ??=
      $pb.GeneratedMessage.$_defaultFor<AndroidVpnExactRouteDiagnostics>(
          create);
  static AndroidVpnExactRouteDiagnostics? _defaultInstance;

  @$pb.TagNumber(1)
  $fixnum.Int64 get serviceGeneration => $_getI64(0);
  @$pb.TagNumber(1)
  set serviceGeneration($fixnum.Int64 v) {
    $_setInt64(0, v);
  }

  @$pb.TagNumber(1)
  $core.bool hasServiceGeneration() => $_has(0);
  @$pb.TagNumber(1)
  void clearServiceGeneration() => $_clearField(1);

  @$pb.TagNumber(2)
  $fixnum.Int64 get tunGeneration => $_getI64(1);
  @$pb.TagNumber(2)
  set tunGeneration($fixnum.Int64 v) {
    $_setInt64(1, v);
  }

  @$pb.TagNumber(2)
  $core.bool hasTunGeneration() => $_has(1);
  @$pb.TagNumber(2)
  void clearTunGeneration() => $_clearField(2);

  @$pb.TagNumber(3)
  $fixnum.Int64 get monitorGeneration => $_getI64(2);
  @$pb.TagNumber(3)
  set monitorGeneration($fixnum.Int64 v) {
    $_setInt64(2, v);
  }

  @$pb.TagNumber(3)
  $core.bool hasMonitorGeneration() => $_has(2);
  @$pb.TagNumber(3)
  void clearMonitorGeneration() => $_clearField(3);

  @$pb.TagNumber(4)
  $fixnum.Int64 get transactionStateRevision => $_getI64(3);
  @$pb.TagNumber(4)
  set transactionStateRevision($fixnum.Int64 v) {
    $_setInt64(3, v);
  }

  @$pb.TagNumber(4)
  $core.bool hasTransactionStateRevision() => $_has(3);
  @$pb.TagNumber(4)
  void clearTransactionStateRevision() => $_clearField(4);

  @$pb.TagNumber(5)
  $fixnum.Int64 get networkRevision => $_getI64(4);
  @$pb.TagNumber(5)
  set networkRevision($fixnum.Int64 v) {
    $_setInt64(4, v);
  }

  @$pb.TagNumber(5)
  $core.bool hasNetworkRevision() => $_has(4);
  @$pb.TagNumber(5)
  void clearNetworkRevision() => $_clearField(5);

  @$pb.TagNumber(6)
  $fixnum.Int64 get commitRevision => $_getI64(5);
  @$pb.TagNumber(6)
  set commitRevision($fixnum.Int64 v) {
    $_setInt64(5, v);
  }

  @$pb.TagNumber(6)
  $core.bool hasCommitRevision() => $_has(5);
  @$pb.TagNumber(6)
  void clearCommitRevision() => $_clearField(6);

  @$pb.TagNumber(7)
  $fixnum.Int64 get routeGateGeneration => $_getI64(6);
  @$pb.TagNumber(7)
  set routeGateGeneration($fixnum.Int64 v) {
    $_setInt64(6, v);
  }

  @$pb.TagNumber(7)
  $core.bool hasRouteGateGeneration() => $_has(6);
  @$pb.TagNumber(7)
  void clearRouteGateGeneration() => $_clearField(7);

  @$pb.TagNumber(8)
  $fixnum.Int64 get networkHandle => $_getI64(7);
  @$pb.TagNumber(8)
  set networkHandle($fixnum.Int64 v) {
    $_setInt64(7, v);
  }

  @$pb.TagNumber(8)
  $core.bool hasNetworkHandle() => $_has(7);
  @$pb.TagNumber(8)
  void clearNetworkHandle() => $_clearField(8);

  @$pb.TagNumber(9)
  $pb.PbList<$core.String> get dnsServers => $_getList(8);

  @$pb.TagNumber(10)
  $core.bool get running => $_getBF(9);
  @$pb.TagNumber(10)
  set running($core.bool v) {
    $_setBool(9, v);
  }

  @$pb.TagNumber(10)
  $core.bool hasRunning() => $_has(9);
  @$pb.TagNumber(10)
  void clearRunning() => $_clearField(10);

  @$pb.TagNumber(11)
  $core.bool get ready => $_getBF(10);
  @$pb.TagNumber(11)
  set ready($core.bool v) {
    $_setBool(10, v);
  }

  @$pb.TagNumber(11)
  $core.bool hasReady() => $_has(10);
  @$pb.TagNumber(11)
  void clearReady() => $_clearField(11);

  @$pb.TagNumber(12)
  $core.bool get cleanupPending => $_getBF(11);
  @$pb.TagNumber(12)
  set cleanupPending($core.bool v) {
    $_setBool(11, v);
  }

  @$pb.TagNumber(12)
  $core.bool hasCleanupPending() => $_has(11);
  @$pb.TagNumber(12)
  void clearCleanupPending() => $_clearField(12);

  @$pb.TagNumber(13)
  $core.String get coordinatorPhase => $_getSZ(12);
  @$pb.TagNumber(13)
  set coordinatorPhase($core.String v) {
    $_setString(12, v);
  }

  @$pb.TagNumber(13)
  $core.bool hasCoordinatorPhase() => $_has(12);
  @$pb.TagNumber(13)
  void clearCoordinatorPhase() => $_clearField(13);

  @$pb.TagNumber(14)
  $core.String get failureStage => $_getSZ(13);
  @$pb.TagNumber(14)
  set failureStage($core.String v) {
    $_setString(13, v);
  }

  @$pb.TagNumber(14)
  $core.bool hasFailureStage() => $_has(13);
  @$pb.TagNumber(14)
  void clearFailureStage() => $_clearField(14);

  @$pb.TagNumber(15)
  $core.String get failureKind => $_getSZ(14);
  @$pb.TagNumber(15)
  set failureKind($core.String v) {
    $_setString(14, v);
  }

  @$pb.TagNumber(15)
  $core.bool hasFailureKind() => $_has(14);
  @$pb.TagNumber(15)
  void clearFailureKind() => $_clearField(15);

  @$pb.TagNumber(16)
  $core.String get failureDetail => $_getSZ(15);
  @$pb.TagNumber(16)
  set failureDetail($core.String v) {
    $_setString(15, v);
  }

  @$pb.TagNumber(16)
  $core.bool hasFailureDetail() => $_has(15);
  @$pb.TagNumber(16)
  void clearFailureDetail() => $_clearField(16);

  @$pb.TagNumber(17)
  $fixnum.Int64 get sessionGeneration => $_getI64(16);
  @$pb.TagNumber(17)
  set sessionGeneration($fixnum.Int64 v) {
    $_setInt64(16, v);
  }

  @$pb.TagNumber(17)
  $core.bool hasSessionGeneration() => $_has(16);
  @$pb.TagNumber(17)
  void clearSessionGeneration() => $_clearField(17);

  @$pb.TagNumber(18)
  $fixnum.Int64 get sessionRevision => $_getI64(17);
  @$pb.TagNumber(18)
  set sessionRevision($fixnum.Int64 v) {
    $_setInt64(17, v);
  }

  @$pb.TagNumber(18)
  $core.bool hasSessionRevision() => $_has(17);
  @$pb.TagNumber(18)
  void clearSessionRevision() => $_clearField(18);

  @$pb.TagNumber(19)
  $core.bool get exactOwnerConsistent => $_getBF(18);
  @$pb.TagNumber(19)
  set exactOwnerConsistent($core.bool v) {
    $_setBool(18, v);
  }

  @$pb.TagNumber(19)
  $core.bool hasExactOwnerConsistent() => $_has(18);
  @$pb.TagNumber(19)
  void clearExactOwnerConsistent() => $_clearField(19);

  @$pb.TagNumber(20)
  $core.bool get exactTunGenerationConsistent => $_getBF(19);
  @$pb.TagNumber(20)
  set exactTunGenerationConsistent($core.bool v) {
    $_setBool(19, v);
  }

  @$pb.TagNumber(20)
  $core.bool hasExactTunGenerationConsistent() => $_has(19);
  @$pb.TagNumber(20)
  void clearExactTunGenerationConsistent() => $_clearField(20);

  @$pb.TagNumber(21)
  $core.bool get readyInvariantsSatisfied => $_getBF(20);
  @$pb.TagNumber(21)
  set readyInvariantsSatisfied($core.bool v) {
    $_setBool(20, v);
  }

  @$pb.TagNumber(21)
  $core.bool hasReadyInvariantsSatisfied() => $_has(20);
  @$pb.TagNumber(21)
  void clearReadyInvariantsSatisfied() => $_clearField(21);

  /// Exact route-lease telemetry is populated only by the lease-scoped binder. Process-global
  /// Mihomo bridge counters must never be copied into these fields.
  @$pb.TagNumber(22)
  $fixnum.Int64 get routeAttemptCount => $_getI64(21);
  @$pb.TagNumber(22)
  set routeAttemptCount($fixnum.Int64 v) {
    $_setInt64(21, v);
  }

  @$pb.TagNumber(22)
  $core.bool hasRouteAttemptCount() => $_has(21);
  @$pb.TagNumber(22)
  void clearRouteAttemptCount() => $_clearField(22);

  @$pb.TagNumber(23)
  $fixnum.Int64 get routeSuccessCount => $_getI64(22);
  @$pb.TagNumber(23)
  set routeSuccessCount($fixnum.Int64 v) {
    $_setInt64(22, v);
  }

  @$pb.TagNumber(23)
  $core.bool hasRouteSuccessCount() => $_has(22);
  @$pb.TagNumber(23)
  void clearRouteSuccessCount() => $_clearField(23);

  @$pb.TagNumber(24)
  $fixnum.Int64 get protectRejectedCount => $_getI64(23);
  @$pb.TagNumber(24)
  set protectRejectedCount($fixnum.Int64 v) {
    $_setInt64(23, v);
  }

  @$pb.TagNumber(24)
  $core.bool hasProtectRejectedCount() => $_has(23);
  @$pb.TagNumber(24)
  void clearProtectRejectedCount() => $_clearField(24);

  @$pb.TagNumber(25)
  $fixnum.Int64 get bindFailureCount => $_getI64(24);
  @$pb.TagNumber(25)
  set bindFailureCount($fixnum.Int64 v) {
    $_setInt64(24, v);
  }

  @$pb.TagNumber(25)
  $core.bool hasBindFailureCount() => $_has(24);
  @$pb.TagNumber(25)
  void clearBindFailureCount() => $_clearField(25);

  @$pb.TagNumber(26)
  $fixnum.Int64 get staleLeaseRejectedCount => $_getI64(25);
  @$pb.TagNumber(26)
  set staleLeaseRejectedCount($fixnum.Int64 v) {
    $_setInt64(25, v);
  }

  @$pb.TagNumber(26)
  $core.bool hasStaleLeaseRejectedCount() => $_has(25);
  @$pb.TagNumber(26)
  void clearStaleLeaseRejectedCount() => $_clearField(26);

  @$pb.TagNumber(27)
  $fixnum.Int64 get invalidFdRejectedCount => $_getI64(26);
  @$pb.TagNumber(27)
  set invalidFdRejectedCount($fixnum.Int64 v) {
    $_setInt64(26, v);
  }

  @$pb.TagNumber(27)
  $core.bool hasInvalidFdRejectedCount() => $_has(26);
  @$pb.TagNumber(27)
  void clearInvalidFdRejectedCount() => $_clearField(27);
}

///  AndroidVpnServiceDiagnosticsBinding proves which exact process Service and
///  TunnelSessionCursor owned one OP218 resource/route capture. The opaque ID is
///  already exposed by OP214 as a platform-neutral capability; diagnostic text
///  exporters must redact it rather than weakening this typed equality contract.
///
///  Semantics:
///  - service_present=false + resource_route_atomic=true proves owner-fenced no-Service absence;
///  - a published Service before capability binding carries only generation/time and atomic=false;
///  - a bound capability always carries an atomic resource/route pair, including revision-zero
///    empty resources plus an EMPTY route before the first native operation.
class AndroidVpnServiceDiagnosticsBinding extends $pb.GeneratedMessage {
  factory AndroidVpnServiceDiagnosticsBinding({
    $core.bool? servicePresent,
    $fixnum.Int64? serviceGeneration,
    TunnelSessionCursor? tunnelSession,
    $fixnum.Int64? resourceRevision,
    $core.bool? resourceRouteAtomic,
    $fixnum.Int64? capturedUnixMs,
  }) {
    final $result = create();
    if (servicePresent != null) {
      $result.servicePresent = servicePresent;
    }
    if (serviceGeneration != null) {
      $result.serviceGeneration = serviceGeneration;
    }
    if (tunnelSession != null) {
      $result.tunnelSession = tunnelSession;
    }
    if (resourceRevision != null) {
      $result.resourceRevision = resourceRevision;
    }
    if (resourceRouteAtomic != null) {
      $result.resourceRouteAtomic = resourceRouteAtomic;
    }
    if (capturedUnixMs != null) {
      $result.capturedUnixMs = capturedUnixMs;
    }
    return $result;
  }
  AndroidVpnServiceDiagnosticsBinding._() : super();
  factory AndroidVpnServiceDiagnosticsBinding.fromBuffer(
          $core.List<$core.int> i,
          [$pb.ExtensionRegistry r = $pb.ExtensionRegistry.EMPTY]) =>
      create()..mergeFromBuffer(i, r);
  factory AndroidVpnServiceDiagnosticsBinding.fromJson($core.String i,
          [$pb.ExtensionRegistry r = $pb.ExtensionRegistry.EMPTY]) =>
      create()..mergeFromJson(i, r);

  static final $pb.BuilderInfo _i = $pb.BuilderInfo(
      _omitMessageNames ? '' : 'AndroidVpnServiceDiagnosticsBinding',
      package: const $pb.PackageName(_omitMessageNames ? '' : 'netpilot.v1'),
      createEmptyInstance: create)
    ..aOB(1, _omitFieldNames ? '' : 'servicePresent')
    ..a<$fixnum.Int64>(
        2, _omitFieldNames ? '' : 'serviceGeneration', $pb.PbFieldType.OU6,
        defaultOrMaker: $fixnum.Int64.ZERO)
    ..aOM<TunnelSessionCursor>(3, _omitFieldNames ? '' : 'tunnelSession',
        subBuilder: TunnelSessionCursor.create)
    ..a<$fixnum.Int64>(
        4, _omitFieldNames ? '' : 'resourceRevision', $pb.PbFieldType.OU6,
        defaultOrMaker: $fixnum.Int64.ZERO)
    ..aOB(5, _omitFieldNames ? '' : 'resourceRouteAtomic')
    ..aInt64(6, _omitFieldNames ? '' : 'capturedUnixMs')
    ..hasRequiredFields = false;

  @$core.Deprecated('Using this can add significant overhead to your binary. '
      'Use [GeneratedMessageGenericExtensions.deepCopy] instead. '
      'Will be removed in next major version')
  AndroidVpnServiceDiagnosticsBinding clone() =>
      AndroidVpnServiceDiagnosticsBinding()..mergeFromMessage(this);
  @$core.Deprecated('Using this can add significant overhead to your binary. '
      'Use [GeneratedMessageGenericExtensions.rebuild] instead. '
      'Will be removed in next major version')
  AndroidVpnServiceDiagnosticsBinding copyWith(
          void Function(AndroidVpnServiceDiagnosticsBinding) updates) =>
      super.copyWith((message) =>
              updates(message as AndroidVpnServiceDiagnosticsBinding))
          as AndroidVpnServiceDiagnosticsBinding;

  $pb.BuilderInfo get info_ => _i;

  @$core.pragma('dart2js:noInline')
  static AndroidVpnServiceDiagnosticsBinding create() =>
      AndroidVpnServiceDiagnosticsBinding._();
  AndroidVpnServiceDiagnosticsBinding createEmptyInstance() => create();
  static $pb.PbList<AndroidVpnServiceDiagnosticsBinding> createRepeated() =>
      $pb.PbList<AndroidVpnServiceDiagnosticsBinding>();
  @$core.pragma('dart2js:noInline')
  static AndroidVpnServiceDiagnosticsBinding getDefault() =>
      _defaultInstance ??= $pb.GeneratedMessage.$_defaultFor<
          AndroidVpnServiceDiagnosticsBinding>(create);
  static AndroidVpnServiceDiagnosticsBinding? _defaultInstance;

  @$pb.TagNumber(1)
  $core.bool get servicePresent => $_getBF(0);
  @$pb.TagNumber(1)
  set servicePresent($core.bool v) {
    $_setBool(0, v);
  }

  @$pb.TagNumber(1)
  $core.bool hasServicePresent() => $_has(0);
  @$pb.TagNumber(1)
  void clearServicePresent() => $_clearField(1);

  @$pb.TagNumber(2)
  $fixnum.Int64 get serviceGeneration => $_getI64(1);
  @$pb.TagNumber(2)
  set serviceGeneration($fixnum.Int64 v) {
    $_setInt64(1, v);
  }

  @$pb.TagNumber(2)
  $core.bool hasServiceGeneration() => $_has(1);
  @$pb.TagNumber(2)
  void clearServiceGeneration() => $_clearField(2);

  @$pb.TagNumber(3)
  TunnelSessionCursor get tunnelSession => $_getN(2);
  @$pb.TagNumber(3)
  set tunnelSession(TunnelSessionCursor v) {
    $_setField(3, v);
  }

  @$pb.TagNumber(3)
  $core.bool hasTunnelSession() => $_has(2);
  @$pb.TagNumber(3)
  void clearTunnelSession() => $_clearField(3);
  @$pb.TagNumber(3)
  TunnelSessionCursor ensureTunnelSession() => $_ensure(2);

  @$pb.TagNumber(4)
  $fixnum.Int64 get resourceRevision => $_getI64(3);
  @$pb.TagNumber(4)
  set resourceRevision($fixnum.Int64 v) {
    $_setInt64(3, v);
  }

  @$pb.TagNumber(4)
  $core.bool hasResourceRevision() => $_has(3);
  @$pb.TagNumber(4)
  void clearResourceRevision() => $_clearField(4);

  @$pb.TagNumber(5)
  $core.bool get resourceRouteAtomic => $_getBF(4);
  @$pb.TagNumber(5)
  set resourceRouteAtomic($core.bool v) {
    $_setBool(4, v);
  }

  @$pb.TagNumber(5)
  $core.bool hasResourceRouteAtomic() => $_has(4);
  @$pb.TagNumber(5)
  void clearResourceRouteAtomic() => $_clearField(5);

  @$pb.TagNumber(6)
  $fixnum.Int64 get capturedUnixMs => $_getI64(5);
  @$pb.TagNumber(6)
  set capturedUnixMs($fixnum.Int64 v) {
    $_setInt64(5, v);
  }

  @$pb.TagNumber(6)
  $core.bool hasCapturedUnixMs() => $_has(5);
  @$pb.TagNumber(6)
  void clearCapturedUnixMs() => $_clearField(6);
}

/// AndroidVpnDataPlaneDiagnostics is volatile process-local evidence for the
/// Android VPN ingress and underlay boundary. A true control-plane lifecycle
/// state is deliberately insufficient: these fields show whether an established
/// TUN has a selected underlay, usable system DNS and a working Mihomo socket
/// protector in the process that owns the current runtime.
class AndroidVpnDataPlaneDiagnostics extends $pb.GeneratedMessage {
  factory AndroidVpnDataPlaneDiagnostics({
    $fixnum.Int64? resourceRevision,
    $core.bool? tunOpen,
    $core.bool? networkMonitorRunning,
    $core.bool? networkReady,
    $core.bool? establishedVpnUnderlayApplied,
    $core.bool? systemDnsPublished,
    $fixnum.Int64? lastAcceptedNetworkRevision,
    $core.Iterable<$core.String>? publishedSystemDnsServers,
    $core.bool? socketProtectorAttached,
    $fixnum.Int64? socketProtectorGeneration,
    $fixnum.Int64? protectAttemptCount,
    $fixnum.Int64? protectSuccessCount,
    $fixnum.Int64? protectFailureCount,
    $fixnum.Int64? protectWithoutOwnerCount,
    $core.bool? owningAppRoutedInsideVpn,
    AndroidVpnExactRouteDiagnostics? exactPhysicalRoute,
    AndroidVpnServiceDiagnosticsBinding? serviceBinding,
  }) {
    final $result = create();
    if (resourceRevision != null) {
      $result.resourceRevision = resourceRevision;
    }
    if (tunOpen != null) {
      $result.tunOpen = tunOpen;
    }
    if (networkMonitorRunning != null) {
      $result.networkMonitorRunning = networkMonitorRunning;
    }
    if (networkReady != null) {
      $result.networkReady = networkReady;
    }
    if (establishedVpnUnderlayApplied != null) {
      $result.establishedVpnUnderlayApplied = establishedVpnUnderlayApplied;
    }
    if (systemDnsPublished != null) {
      $result.systemDnsPublished = systemDnsPublished;
    }
    if (lastAcceptedNetworkRevision != null) {
      $result.lastAcceptedNetworkRevision = lastAcceptedNetworkRevision;
    }
    if (publishedSystemDnsServers != null) {
      $result.publishedSystemDnsServers.addAll(publishedSystemDnsServers);
    }
    if (socketProtectorAttached != null) {
      $result.socketProtectorAttached = socketProtectorAttached;
    }
    if (socketProtectorGeneration != null) {
      $result.socketProtectorGeneration = socketProtectorGeneration;
    }
    if (protectAttemptCount != null) {
      $result.protectAttemptCount = protectAttemptCount;
    }
    if (protectSuccessCount != null) {
      $result.protectSuccessCount = protectSuccessCount;
    }
    if (protectFailureCount != null) {
      $result.protectFailureCount = protectFailureCount;
    }
    if (protectWithoutOwnerCount != null) {
      $result.protectWithoutOwnerCount = protectWithoutOwnerCount;
    }
    if (owningAppRoutedInsideVpn != null) {
      $result.owningAppRoutedInsideVpn = owningAppRoutedInsideVpn;
    }
    if (exactPhysicalRoute != null) {
      $result.exactPhysicalRoute = exactPhysicalRoute;
    }
    if (serviceBinding != null) {
      $result.serviceBinding = serviceBinding;
    }
    return $result;
  }
  AndroidVpnDataPlaneDiagnostics._() : super();
  factory AndroidVpnDataPlaneDiagnostics.fromBuffer($core.List<$core.int> i,
          [$pb.ExtensionRegistry r = $pb.ExtensionRegistry.EMPTY]) =>
      create()..mergeFromBuffer(i, r);
  factory AndroidVpnDataPlaneDiagnostics.fromJson($core.String i,
          [$pb.ExtensionRegistry r = $pb.ExtensionRegistry.EMPTY]) =>
      create()..mergeFromJson(i, r);

  static final $pb.BuilderInfo _i = $pb.BuilderInfo(
      _omitMessageNames ? '' : 'AndroidVpnDataPlaneDiagnostics',
      package: const $pb.PackageName(_omitMessageNames ? '' : 'netpilot.v1'),
      createEmptyInstance: create)
    ..a<$fixnum.Int64>(
        1, _omitFieldNames ? '' : 'resourceRevision', $pb.PbFieldType.OU6,
        defaultOrMaker: $fixnum.Int64.ZERO)
    ..aOB(2, _omitFieldNames ? '' : 'tunOpen')
    ..aOB(3, _omitFieldNames ? '' : 'networkMonitorRunning')
    ..aOB(4, _omitFieldNames ? '' : 'networkReady')
    ..aOB(5, _omitFieldNames ? '' : 'establishedVpnUnderlayApplied')
    ..aOB(6, _omitFieldNames ? '' : 'systemDnsPublished')
    ..a<$fixnum.Int64>(7, _omitFieldNames ? '' : 'lastAcceptedNetworkRevision',
        $pb.PbFieldType.OU6,
        defaultOrMaker: $fixnum.Int64.ZERO)
    ..pPS(8, _omitFieldNames ? '' : 'publishedSystemDnsServers')
    ..aOB(9, _omitFieldNames ? '' : 'socketProtectorAttached')
    ..a<$fixnum.Int64>(10, _omitFieldNames ? '' : 'socketProtectorGeneration',
        $pb.PbFieldType.OU6,
        defaultOrMaker: $fixnum.Int64.ZERO)
    ..a<$fixnum.Int64>(
        11, _omitFieldNames ? '' : 'protectAttemptCount', $pb.PbFieldType.OU6,
        defaultOrMaker: $fixnum.Int64.ZERO)
    ..a<$fixnum.Int64>(
        12, _omitFieldNames ? '' : 'protectSuccessCount', $pb.PbFieldType.OU6,
        defaultOrMaker: $fixnum.Int64.ZERO)
    ..a<$fixnum.Int64>(
        13, _omitFieldNames ? '' : 'protectFailureCount', $pb.PbFieldType.OU6,
        defaultOrMaker: $fixnum.Int64.ZERO)
    ..a<$fixnum.Int64>(14, _omitFieldNames ? '' : 'protectWithoutOwnerCount',
        $pb.PbFieldType.OU6,
        defaultOrMaker: $fixnum.Int64.ZERO)
    ..aOB(15, _omitFieldNames ? '' : 'owningAppRoutedInsideVpn')
    ..aOM<AndroidVpnExactRouteDiagnostics>(
        16, _omitFieldNames ? '' : 'exactPhysicalRoute',
        subBuilder: AndroidVpnExactRouteDiagnostics.create)
    ..aOM<AndroidVpnServiceDiagnosticsBinding>(
        17, _omitFieldNames ? '' : 'serviceBinding',
        subBuilder: AndroidVpnServiceDiagnosticsBinding.create)
    ..hasRequiredFields = false;

  @$core.Deprecated('Using this can add significant overhead to your binary. '
      'Use [GeneratedMessageGenericExtensions.deepCopy] instead. '
      'Will be removed in next major version')
  AndroidVpnDataPlaneDiagnostics clone() =>
      AndroidVpnDataPlaneDiagnostics()..mergeFromMessage(this);
  @$core.Deprecated('Using this can add significant overhead to your binary. '
      'Use [GeneratedMessageGenericExtensions.rebuild] instead. '
      'Will be removed in next major version')
  AndroidVpnDataPlaneDiagnostics copyWith(
          void Function(AndroidVpnDataPlaneDiagnostics) updates) =>
      super.copyWith(
              (message) => updates(message as AndroidVpnDataPlaneDiagnostics))
          as AndroidVpnDataPlaneDiagnostics;

  $pb.BuilderInfo get info_ => _i;

  @$core.pragma('dart2js:noInline')
  static AndroidVpnDataPlaneDiagnostics create() =>
      AndroidVpnDataPlaneDiagnostics._();
  AndroidVpnDataPlaneDiagnostics createEmptyInstance() => create();
  static $pb.PbList<AndroidVpnDataPlaneDiagnostics> createRepeated() =>
      $pb.PbList<AndroidVpnDataPlaneDiagnostics>();
  @$core.pragma('dart2js:noInline')
  static AndroidVpnDataPlaneDiagnostics getDefault() => _defaultInstance ??=
      $pb.GeneratedMessage.$_defaultFor<AndroidVpnDataPlaneDiagnostics>(create);
  static AndroidVpnDataPlaneDiagnostics? _defaultInstance;

  @$pb.TagNumber(1)
  $fixnum.Int64 get resourceRevision => $_getI64(0);
  @$pb.TagNumber(1)
  set resourceRevision($fixnum.Int64 v) {
    $_setInt64(0, v);
  }

  @$pb.TagNumber(1)
  $core.bool hasResourceRevision() => $_has(0);
  @$pb.TagNumber(1)
  void clearResourceRevision() => $_clearField(1);

  @$pb.TagNumber(2)
  $core.bool get tunOpen => $_getBF(1);
  @$pb.TagNumber(2)
  set tunOpen($core.bool v) {
    $_setBool(1, v);
  }

  @$pb.TagNumber(2)
  $core.bool hasTunOpen() => $_has(1);
  @$pb.TagNumber(2)
  void clearTunOpen() => $_clearField(2);

  @$pb.TagNumber(3)
  $core.bool get networkMonitorRunning => $_getBF(2);
  @$pb.TagNumber(3)
  set networkMonitorRunning($core.bool v) {
    $_setBool(2, v);
  }

  @$pb.TagNumber(3)
  $core.bool hasNetworkMonitorRunning() => $_has(2);
  @$pb.TagNumber(3)
  void clearNetworkMonitorRunning() => $_clearField(3);

  @$pb.TagNumber(4)
  $core.bool get networkReady => $_getBF(3);
  @$pb.TagNumber(4)
  set networkReady($core.bool v) {
    $_setBool(3, v);
  }

  @$pb.TagNumber(4)
  $core.bool hasNetworkReady() => $_has(3);
  @$pb.TagNumber(4)
  void clearNetworkReady() => $_clearField(4);

  @$pb.TagNumber(5)
  $core.bool get establishedVpnUnderlayApplied => $_getBF(4);
  @$pb.TagNumber(5)
  set establishedVpnUnderlayApplied($core.bool v) {
    $_setBool(4, v);
  }

  @$pb.TagNumber(5)
  $core.bool hasEstablishedVpnUnderlayApplied() => $_has(4);
  @$pb.TagNumber(5)
  void clearEstablishedVpnUnderlayApplied() => $_clearField(5);

  @$pb.TagNumber(6)
  $core.bool get systemDnsPublished => $_getBF(5);
  @$pb.TagNumber(6)
  set systemDnsPublished($core.bool v) {
    $_setBool(5, v);
  }

  @$pb.TagNumber(6)
  $core.bool hasSystemDnsPublished() => $_has(5);
  @$pb.TagNumber(6)
  void clearSystemDnsPublished() => $_clearField(6);

  @$pb.TagNumber(7)
  $fixnum.Int64 get lastAcceptedNetworkRevision => $_getI64(6);
  @$pb.TagNumber(7)
  set lastAcceptedNetworkRevision($fixnum.Int64 v) {
    $_setInt64(6, v);
  }

  @$pb.TagNumber(7)
  $core.bool hasLastAcceptedNetworkRevision() => $_has(6);
  @$pb.TagNumber(7)
  void clearLastAcceptedNetworkRevision() => $_clearField(7);

  @$pb.TagNumber(8)
  $pb.PbList<$core.String> get publishedSystemDnsServers => $_getList(7);

  @$pb.TagNumber(9)
  $core.bool get socketProtectorAttached => $_getBF(8);
  @$pb.TagNumber(9)
  set socketProtectorAttached($core.bool v) {
    $_setBool(8, v);
  }

  @$pb.TagNumber(9)
  $core.bool hasSocketProtectorAttached() => $_has(8);
  @$pb.TagNumber(9)
  void clearSocketProtectorAttached() => $_clearField(9);

  @$pb.TagNumber(10)
  $fixnum.Int64 get socketProtectorGeneration => $_getI64(9);
  @$pb.TagNumber(10)
  set socketProtectorGeneration($fixnum.Int64 v) {
    $_setInt64(9, v);
  }

  @$pb.TagNumber(10)
  $core.bool hasSocketProtectorGeneration() => $_has(9);
  @$pb.TagNumber(10)
  void clearSocketProtectorGeneration() => $_clearField(10);

  @$pb.TagNumber(11)
  $fixnum.Int64 get protectAttemptCount => $_getI64(10);
  @$pb.TagNumber(11)
  set protectAttemptCount($fixnum.Int64 v) {
    $_setInt64(10, v);
  }

  @$pb.TagNumber(11)
  $core.bool hasProtectAttemptCount() => $_has(10);
  @$pb.TagNumber(11)
  void clearProtectAttemptCount() => $_clearField(11);

  @$pb.TagNumber(12)
  $fixnum.Int64 get protectSuccessCount => $_getI64(11);
  @$pb.TagNumber(12)
  set protectSuccessCount($fixnum.Int64 v) {
    $_setInt64(11, v);
  }

  @$pb.TagNumber(12)
  $core.bool hasProtectSuccessCount() => $_has(11);
  @$pb.TagNumber(12)
  void clearProtectSuccessCount() => $_clearField(12);

  @$pb.TagNumber(13)
  $fixnum.Int64 get protectFailureCount => $_getI64(12);
  @$pb.TagNumber(13)
  set protectFailureCount($fixnum.Int64 v) {
    $_setInt64(12, v);
  }

  @$pb.TagNumber(13)
  $core.bool hasProtectFailureCount() => $_has(12);
  @$pb.TagNumber(13)
  void clearProtectFailureCount() => $_clearField(13);

  @$pb.TagNumber(14)
  $fixnum.Int64 get protectWithoutOwnerCount => $_getI64(13);
  @$pb.TagNumber(14)
  set protectWithoutOwnerCount($fixnum.Int64 v) {
    $_setInt64(13, v);
  }

  @$pb.TagNumber(14)
  $core.bool hasProtectWithoutOwnerCount() => $_has(13);
  @$pb.TagNumber(14)
  void clearProtectWithoutOwnerCount() => $_clearField(14);

  /// True only while the established TUN keeps Mihomo's system-stack owner UID routed inside the
  /// VPN. Real upstream sockets bypass the VPN individually through VpnService.protect().
  @$pb.TagNumber(15)
  $core.bool get owningAppRoutedInsideVpn => $_getBF(14);
  @$pb.TagNumber(15)
  set owningAppRoutedInsideVpn($core.bool v) {
    $_setBool(14, v);
  }

  @$pb.TagNumber(15)
  $core.bool hasOwningAppRoutedInsideVpn() => $_has(14);
  @$pb.TagNumber(15)
  void clearOwningAppRoutedInsideVpn() => $_clearField(15);

  @$pb.TagNumber(16)
  AndroidVpnExactRouteDiagnostics get exactPhysicalRoute => $_getN(15);
  @$pb.TagNumber(16)
  set exactPhysicalRoute(AndroidVpnExactRouteDiagnostics v) {
    $_setField(16, v);
  }

  @$pb.TagNumber(16)
  $core.bool hasExactPhysicalRoute() => $_has(15);
  @$pb.TagNumber(16)
  void clearExactPhysicalRoute() => $_clearField(16);
  @$pb.TagNumber(16)
  AndroidVpnExactRouteDiagnostics ensureExactPhysicalRoute() => $_ensure(15);

  @$pb.TagNumber(17)
  AndroidVpnServiceDiagnosticsBinding get serviceBinding => $_getN(16);
  @$pb.TagNumber(17)
  set serviceBinding(AndroidVpnServiceDiagnosticsBinding v) {
    $_setField(17, v);
  }

  @$pb.TagNumber(17)
  $core.bool hasServiceBinding() => $_has(16);
  @$pb.TagNumber(17)
  void clearServiceBinding() => $_clearField(17);
  @$pb.TagNumber(17)
  AndroidVpnServiceDiagnosticsBinding ensureServiceBinding() => $_ensure(16);
}

class AndroidHostDiagnostics extends $pb.GeneratedMessage {
  factory AndroidHostDiagnostics({
    AndroidOsDiagnostics? os,
    AndroidDeviceDiagnostics? device,
    AndroidBatteryOptimizationState? batteryOptimization,
    AndroidMainLooperDiagnostics? mainLooper,
    PointerInputDiagnostics? nativeInput,
    PointerInputDiagnostics? previousNativeInput,
    $core.Iterable<AndroidApplicationExitInfo>? recentApplicationExits,
    AndroidVpnDataPlaneDiagnostics? vpnDataPlane,
  }) {
    final $result = create();
    if (os != null) {
      $result.os = os;
    }
    if (device != null) {
      $result.device = device;
    }
    if (batteryOptimization != null) {
      $result.batteryOptimization = batteryOptimization;
    }
    if (mainLooper != null) {
      $result.mainLooper = mainLooper;
    }
    if (nativeInput != null) {
      $result.nativeInput = nativeInput;
    }
    if (previousNativeInput != null) {
      $result.previousNativeInput = previousNativeInput;
    }
    if (recentApplicationExits != null) {
      $result.recentApplicationExits.addAll(recentApplicationExits);
    }
    if (vpnDataPlane != null) {
      $result.vpnDataPlane = vpnDataPlane;
    }
    return $result;
  }
  AndroidHostDiagnostics._() : super();
  factory AndroidHostDiagnostics.fromBuffer($core.List<$core.int> i,
          [$pb.ExtensionRegistry r = $pb.ExtensionRegistry.EMPTY]) =>
      create()..mergeFromBuffer(i, r);
  factory AndroidHostDiagnostics.fromJson($core.String i,
          [$pb.ExtensionRegistry r = $pb.ExtensionRegistry.EMPTY]) =>
      create()..mergeFromJson(i, r);

  static final $pb.BuilderInfo _i = $pb.BuilderInfo(
      _omitMessageNames ? '' : 'AndroidHostDiagnostics',
      package: const $pb.PackageName(_omitMessageNames ? '' : 'netpilot.v1'),
      createEmptyInstance: create)
    ..aOM<AndroidOsDiagnostics>(1, _omitFieldNames ? '' : 'os',
        subBuilder: AndroidOsDiagnostics.create)
    ..aOM<AndroidDeviceDiagnostics>(2, _omitFieldNames ? '' : 'device',
        subBuilder: AndroidDeviceDiagnostics.create)
    ..e<AndroidBatteryOptimizationState>(
        3, _omitFieldNames ? '' : 'batteryOptimization', $pb.PbFieldType.OE,
        defaultOrMaker: AndroidBatteryOptimizationState
            .ANDROID_BATTERY_OPTIMIZATION_STATE_UNSPECIFIED,
        valueOf: AndroidBatteryOptimizationState.valueOf,
        enumValues: AndroidBatteryOptimizationState.values)
    ..aOM<AndroidMainLooperDiagnostics>(4, _omitFieldNames ? '' : 'mainLooper',
        subBuilder: AndroidMainLooperDiagnostics.create)
    ..aOM<PointerInputDiagnostics>(5, _omitFieldNames ? '' : 'nativeInput',
        subBuilder: PointerInputDiagnostics.create)
    ..aOM<PointerInputDiagnostics>(
        6, _omitFieldNames ? '' : 'previousNativeInput',
        subBuilder: PointerInputDiagnostics.create)
    ..pc<AndroidApplicationExitInfo>(
        7, _omitFieldNames ? '' : 'recentApplicationExits', $pb.PbFieldType.PM,
        subBuilder: AndroidApplicationExitInfo.create)
    ..aOM<AndroidVpnDataPlaneDiagnostics>(
        8, _omitFieldNames ? '' : 'vpnDataPlane',
        subBuilder: AndroidVpnDataPlaneDiagnostics.create)
    ..hasRequiredFields = false;

  @$core.Deprecated('Using this can add significant overhead to your binary. '
      'Use [GeneratedMessageGenericExtensions.deepCopy] instead. '
      'Will be removed in next major version')
  AndroidHostDiagnostics clone() =>
      AndroidHostDiagnostics()..mergeFromMessage(this);
  @$core.Deprecated('Using this can add significant overhead to your binary. '
      'Use [GeneratedMessageGenericExtensions.rebuild] instead. '
      'Will be removed in next major version')
  AndroidHostDiagnostics copyWith(
          void Function(AndroidHostDiagnostics) updates) =>
      super.copyWith((message) => updates(message as AndroidHostDiagnostics))
          as AndroidHostDiagnostics;

  $pb.BuilderInfo get info_ => _i;

  @$core.pragma('dart2js:noInline')
  static AndroidHostDiagnostics create() => AndroidHostDiagnostics._();
  AndroidHostDiagnostics createEmptyInstance() => create();
  static $pb.PbList<AndroidHostDiagnostics> createRepeated() =>
      $pb.PbList<AndroidHostDiagnostics>();
  @$core.pragma('dart2js:noInline')
  static AndroidHostDiagnostics getDefault() => _defaultInstance ??=
      $pb.GeneratedMessage.$_defaultFor<AndroidHostDiagnostics>(create);
  static AndroidHostDiagnostics? _defaultInstance;

  @$pb.TagNumber(1)
  AndroidOsDiagnostics get os => $_getN(0);
  @$pb.TagNumber(1)
  set os(AndroidOsDiagnostics v) {
    $_setField(1, v);
  }

  @$pb.TagNumber(1)
  $core.bool hasOs() => $_has(0);
  @$pb.TagNumber(1)
  void clearOs() => $_clearField(1);
  @$pb.TagNumber(1)
  AndroidOsDiagnostics ensureOs() => $_ensure(0);

  @$pb.TagNumber(2)
  AndroidDeviceDiagnostics get device => $_getN(1);
  @$pb.TagNumber(2)
  set device(AndroidDeviceDiagnostics v) {
    $_setField(2, v);
  }

  @$pb.TagNumber(2)
  $core.bool hasDevice() => $_has(1);
  @$pb.TagNumber(2)
  void clearDevice() => $_clearField(2);
  @$pb.TagNumber(2)
  AndroidDeviceDiagnostics ensureDevice() => $_ensure(1);

  @$pb.TagNumber(3)
  AndroidBatteryOptimizationState get batteryOptimization => $_getN(2);
  @$pb.TagNumber(3)
  set batteryOptimization(AndroidBatteryOptimizationState v) {
    $_setField(3, v);
  }

  @$pb.TagNumber(3)
  $core.bool hasBatteryOptimization() => $_has(2);
  @$pb.TagNumber(3)
  void clearBatteryOptimization() => $_clearField(3);

  @$pb.TagNumber(4)
  AndroidMainLooperDiagnostics get mainLooper => $_getN(3);
  @$pb.TagNumber(4)
  set mainLooper(AndroidMainLooperDiagnostics v) {
    $_setField(4, v);
  }

  @$pb.TagNumber(4)
  $core.bool hasMainLooper() => $_has(3);
  @$pb.TagNumber(4)
  void clearMainLooper() => $_clearField(4);
  @$pb.TagNumber(4)
  AndroidMainLooperDiagnostics ensureMainLooper() => $_ensure(3);

  @$pb.TagNumber(5)
  PointerInputDiagnostics get nativeInput => $_getN(4);
  @$pb.TagNumber(5)
  set nativeInput(PointerInputDiagnostics v) {
    $_setField(5, v);
  }

  @$pb.TagNumber(5)
  $core.bool hasNativeInput() => $_has(4);
  @$pb.TagNumber(5)
  void clearNativeInput() => $_clearField(5);
  @$pb.TagNumber(5)
  PointerInputDiagnostics ensureNativeInput() => $_ensure(4);

  @$pb.TagNumber(6)
  PointerInputDiagnostics get previousNativeInput => $_getN(5);
  @$pb.TagNumber(6)
  set previousNativeInput(PointerInputDiagnostics v) {
    $_setField(6, v);
  }

  @$pb.TagNumber(6)
  $core.bool hasPreviousNativeInput() => $_has(5);
  @$pb.TagNumber(6)
  void clearPreviousNativeInput() => $_clearField(6);
  @$pb.TagNumber(6)
  PointerInputDiagnostics ensurePreviousNativeInput() => $_ensure(5);

  @$pb.TagNumber(7)
  $pb.PbList<AndroidApplicationExitInfo> get recentApplicationExits =>
      $_getList(6);

  @$pb.TagNumber(8)
  AndroidVpnDataPlaneDiagnostics get vpnDataPlane => $_getN(7);
  @$pb.TagNumber(8)
  set vpnDataPlane(AndroidVpnDataPlaneDiagnostics v) {
    $_setField(8, v);
  }

  @$pb.TagNumber(8)
  $core.bool hasVpnDataPlane() => $_has(7);
  @$pb.TagNumber(8)
  void clearVpnDataPlane() => $_clearField(8);
  @$pb.TagNumber(8)
  AndroidVpnDataPlaneDiagnostics ensureVpnDataPlane() => $_ensure(7);
}

class HostDiagnosticCollectionIssue extends $pb.GeneratedMessage {
  factory HostDiagnosticCollectionIssue({
    HostDiagnosticSection? section,
    $0.ErrorCode? code,
    $core.String? message,
    $core.bool? retryable,
  }) {
    final $result = create();
    if (section != null) {
      $result.section = section;
    }
    if (code != null) {
      $result.code = code;
    }
    if (message != null) {
      $result.message = message;
    }
    if (retryable != null) {
      $result.retryable = retryable;
    }
    return $result;
  }
  HostDiagnosticCollectionIssue._() : super();
  factory HostDiagnosticCollectionIssue.fromBuffer($core.List<$core.int> i,
          [$pb.ExtensionRegistry r = $pb.ExtensionRegistry.EMPTY]) =>
      create()..mergeFromBuffer(i, r);
  factory HostDiagnosticCollectionIssue.fromJson($core.String i,
          [$pb.ExtensionRegistry r = $pb.ExtensionRegistry.EMPTY]) =>
      create()..mergeFromJson(i, r);

  static final $pb.BuilderInfo _i = $pb.BuilderInfo(
      _omitMessageNames ? '' : 'HostDiagnosticCollectionIssue',
      package: const $pb.PackageName(_omitMessageNames ? '' : 'netpilot.v1'),
      createEmptyInstance: create)
    ..e<HostDiagnosticSection>(
        1, _omitFieldNames ? '' : 'section', $pb.PbFieldType.OE,
        defaultOrMaker:
            HostDiagnosticSection.HOST_DIAGNOSTIC_SECTION_UNSPECIFIED,
        valueOf: HostDiagnosticSection.valueOf,
        enumValues: HostDiagnosticSection.values)
    ..e<$0.ErrorCode>(2, _omitFieldNames ? '' : 'code', $pb.PbFieldType.OE,
        defaultOrMaker: $0.ErrorCode.ERROR_CODE_UNSPECIFIED,
        valueOf: $0.ErrorCode.valueOf,
        enumValues: $0.ErrorCode.values)
    ..aOS(3, _omitFieldNames ? '' : 'message')
    ..aOB(4, _omitFieldNames ? '' : 'retryable')
    ..hasRequiredFields = false;

  @$core.Deprecated('Using this can add significant overhead to your binary. '
      'Use [GeneratedMessageGenericExtensions.deepCopy] instead. '
      'Will be removed in next major version')
  HostDiagnosticCollectionIssue clone() =>
      HostDiagnosticCollectionIssue()..mergeFromMessage(this);
  @$core.Deprecated('Using this can add significant overhead to your binary. '
      'Use [GeneratedMessageGenericExtensions.rebuild] instead. '
      'Will be removed in next major version')
  HostDiagnosticCollectionIssue copyWith(
          void Function(HostDiagnosticCollectionIssue) updates) =>
      super.copyWith(
              (message) => updates(message as HostDiagnosticCollectionIssue))
          as HostDiagnosticCollectionIssue;

  $pb.BuilderInfo get info_ => _i;

  @$core.pragma('dart2js:noInline')
  static HostDiagnosticCollectionIssue create() =>
      HostDiagnosticCollectionIssue._();
  HostDiagnosticCollectionIssue createEmptyInstance() => create();
  static $pb.PbList<HostDiagnosticCollectionIssue> createRepeated() =>
      $pb.PbList<HostDiagnosticCollectionIssue>();
  @$core.pragma('dart2js:noInline')
  static HostDiagnosticCollectionIssue getDefault() => _defaultInstance ??=
      $pb.GeneratedMessage.$_defaultFor<HostDiagnosticCollectionIssue>(create);
  static HostDiagnosticCollectionIssue? _defaultInstance;

  @$pb.TagNumber(1)
  HostDiagnosticSection get section => $_getN(0);
  @$pb.TagNumber(1)
  set section(HostDiagnosticSection v) {
    $_setField(1, v);
  }

  @$pb.TagNumber(1)
  $core.bool hasSection() => $_has(0);
  @$pb.TagNumber(1)
  void clearSection() => $_clearField(1);

  @$pb.TagNumber(2)
  $0.ErrorCode get code => $_getN(1);
  @$pb.TagNumber(2)
  set code($0.ErrorCode v) {
    $_setField(2, v);
  }

  @$pb.TagNumber(2)
  $core.bool hasCode() => $_has(1);
  @$pb.TagNumber(2)
  void clearCode() => $_clearField(2);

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
}

enum HostDiagnosticsSnapshot_Platform { android, notSet }

class HostDiagnosticsSnapshot extends $pb.GeneratedMessage {
  factory HostDiagnosticsSnapshot({
    HostApplicationDiagnostics? app,
    UiHostDiagnostics? ui,
    $fixnum.Int64? observedUnixMs,
    $core.Iterable<HostDiagnosticCollectionIssue>? collectionIssues,
    AndroidHostDiagnostics? android,
  }) {
    final $result = create();
    if (app != null) {
      $result.app = app;
    }
    if (ui != null) {
      $result.ui = ui;
    }
    if (observedUnixMs != null) {
      $result.observedUnixMs = observedUnixMs;
    }
    if (collectionIssues != null) {
      $result.collectionIssues.addAll(collectionIssues);
    }
    if (android != null) {
      $result.android = android;
    }
    return $result;
  }
  HostDiagnosticsSnapshot._() : super();
  factory HostDiagnosticsSnapshot.fromBuffer($core.List<$core.int> i,
          [$pb.ExtensionRegistry r = $pb.ExtensionRegistry.EMPTY]) =>
      create()..mergeFromBuffer(i, r);
  factory HostDiagnosticsSnapshot.fromJson($core.String i,
          [$pb.ExtensionRegistry r = $pb.ExtensionRegistry.EMPTY]) =>
      create()..mergeFromJson(i, r);

  static const $core.Map<$core.int, HostDiagnosticsSnapshot_Platform>
      _HostDiagnosticsSnapshot_PlatformByTag = {
    10: HostDiagnosticsSnapshot_Platform.android,
    0: HostDiagnosticsSnapshot_Platform.notSet
  };
  static final $pb.BuilderInfo _i = $pb.BuilderInfo(
      _omitMessageNames ? '' : 'HostDiagnosticsSnapshot',
      package: const $pb.PackageName(_omitMessageNames ? '' : 'netpilot.v1'),
      createEmptyInstance: create)
    ..oo(0, [10])
    ..aOM<HostApplicationDiagnostics>(1, _omitFieldNames ? '' : 'app',
        subBuilder: HostApplicationDiagnostics.create)
    ..aOM<UiHostDiagnostics>(2, _omitFieldNames ? '' : 'ui',
        subBuilder: UiHostDiagnostics.create)
    ..aInt64(3, _omitFieldNames ? '' : 'observedUnixMs')
    ..pc<HostDiagnosticCollectionIssue>(
        4, _omitFieldNames ? '' : 'collectionIssues', $pb.PbFieldType.PM,
        subBuilder: HostDiagnosticCollectionIssue.create)
    ..aOM<AndroidHostDiagnostics>(10, _omitFieldNames ? '' : 'android',
        subBuilder: AndroidHostDiagnostics.create)
    ..hasRequiredFields = false;

  @$core.Deprecated('Using this can add significant overhead to your binary. '
      'Use [GeneratedMessageGenericExtensions.deepCopy] instead. '
      'Will be removed in next major version')
  HostDiagnosticsSnapshot clone() =>
      HostDiagnosticsSnapshot()..mergeFromMessage(this);
  @$core.Deprecated('Using this can add significant overhead to your binary. '
      'Use [GeneratedMessageGenericExtensions.rebuild] instead. '
      'Will be removed in next major version')
  HostDiagnosticsSnapshot copyWith(
          void Function(HostDiagnosticsSnapshot) updates) =>
      super.copyWith((message) => updates(message as HostDiagnosticsSnapshot))
          as HostDiagnosticsSnapshot;

  $pb.BuilderInfo get info_ => _i;

  @$core.pragma('dart2js:noInline')
  static HostDiagnosticsSnapshot create() => HostDiagnosticsSnapshot._();
  HostDiagnosticsSnapshot createEmptyInstance() => create();
  static $pb.PbList<HostDiagnosticsSnapshot> createRepeated() =>
      $pb.PbList<HostDiagnosticsSnapshot>();
  @$core.pragma('dart2js:noInline')
  static HostDiagnosticsSnapshot getDefault() => _defaultInstance ??=
      $pb.GeneratedMessage.$_defaultFor<HostDiagnosticsSnapshot>(create);
  static HostDiagnosticsSnapshot? _defaultInstance;

  HostDiagnosticsSnapshot_Platform whichPlatform() =>
      _HostDiagnosticsSnapshot_PlatformByTag[$_whichOneof(0)]!;
  void clearPlatform() => $_clearField($_whichOneof(0));

  @$pb.TagNumber(1)
  HostApplicationDiagnostics get app => $_getN(0);
  @$pb.TagNumber(1)
  set app(HostApplicationDiagnostics v) {
    $_setField(1, v);
  }

  @$pb.TagNumber(1)
  $core.bool hasApp() => $_has(0);
  @$pb.TagNumber(1)
  void clearApp() => $_clearField(1);
  @$pb.TagNumber(1)
  HostApplicationDiagnostics ensureApp() => $_ensure(0);

  @$pb.TagNumber(2)
  UiHostDiagnostics get ui => $_getN(1);
  @$pb.TagNumber(2)
  set ui(UiHostDiagnostics v) {
    $_setField(2, v);
  }

  @$pb.TagNumber(2)
  $core.bool hasUi() => $_has(1);
  @$pb.TagNumber(2)
  void clearUi() => $_clearField(2);
  @$pb.TagNumber(2)
  UiHostDiagnostics ensureUi() => $_ensure(1);

  @$pb.TagNumber(3)
  $fixnum.Int64 get observedUnixMs => $_getI64(2);
  @$pb.TagNumber(3)
  set observedUnixMs($fixnum.Int64 v) {
    $_setInt64(2, v);
  }

  @$pb.TagNumber(3)
  $core.bool hasObservedUnixMs() => $_has(2);
  @$pb.TagNumber(3)
  void clearObservedUnixMs() => $_clearField(3);

  @$pb.TagNumber(4)
  $pb.PbList<HostDiagnosticCollectionIssue> get collectionIssues =>
      $_getList(3);

  @$pb.TagNumber(10)
  AndroidHostDiagnostics get android => $_getN(4);
  @$pb.TagNumber(10)
  set android(AndroidHostDiagnostics v) {
    $_setField(10, v);
  }

  @$pb.TagNumber(10)
  $core.bool hasAndroid() => $_has(4);
  @$pb.TagNumber(10)
  void clearAndroid() => $_clearField(10);
  @$pb.TagNumber(10)
  AndroidHostDiagnostics ensureAndroid() => $_ensure(4);
}

class HostDiagnosticsRequest extends $pb.GeneratedMessage {
  factory HostDiagnosticsRequest() => create();
  HostDiagnosticsRequest._() : super();
  factory HostDiagnosticsRequest.fromBuffer($core.List<$core.int> i,
          [$pb.ExtensionRegistry r = $pb.ExtensionRegistry.EMPTY]) =>
      create()..mergeFromBuffer(i, r);
  factory HostDiagnosticsRequest.fromJson($core.String i,
          [$pb.ExtensionRegistry r = $pb.ExtensionRegistry.EMPTY]) =>
      create()..mergeFromJson(i, r);

  static final $pb.BuilderInfo _i = $pb.BuilderInfo(
      _omitMessageNames ? '' : 'HostDiagnosticsRequest',
      package: const $pb.PackageName(_omitMessageNames ? '' : 'netpilot.v1'),
      createEmptyInstance: create)
    ..hasRequiredFields = false;

  @$core.Deprecated('Using this can add significant overhead to your binary. '
      'Use [GeneratedMessageGenericExtensions.deepCopy] instead. '
      'Will be removed in next major version')
  HostDiagnosticsRequest clone() =>
      HostDiagnosticsRequest()..mergeFromMessage(this);
  @$core.Deprecated('Using this can add significant overhead to your binary. '
      'Use [GeneratedMessageGenericExtensions.rebuild] instead. '
      'Will be removed in next major version')
  HostDiagnosticsRequest copyWith(
          void Function(HostDiagnosticsRequest) updates) =>
      super.copyWith((message) => updates(message as HostDiagnosticsRequest))
          as HostDiagnosticsRequest;

  $pb.BuilderInfo get info_ => _i;

  @$core.pragma('dart2js:noInline')
  static HostDiagnosticsRequest create() => HostDiagnosticsRequest._();
  HostDiagnosticsRequest createEmptyInstance() => create();
  static $pb.PbList<HostDiagnosticsRequest> createRepeated() =>
      $pb.PbList<HostDiagnosticsRequest>();
  @$core.pragma('dart2js:noInline')
  static HostDiagnosticsRequest getDefault() => _defaultInstance ??=
      $pb.GeneratedMessage.$_defaultFor<HostDiagnosticsRequest>(create);
  static HostDiagnosticsRequest? _defaultInstance;
}

class HostDiagnosticsResponse extends $pb.GeneratedMessage {
  factory HostDiagnosticsResponse({
    HostDiagnosticsSnapshot? diagnostics,
  }) {
    final $result = create();
    if (diagnostics != null) {
      $result.diagnostics = diagnostics;
    }
    return $result;
  }
  HostDiagnosticsResponse._() : super();
  factory HostDiagnosticsResponse.fromBuffer($core.List<$core.int> i,
          [$pb.ExtensionRegistry r = $pb.ExtensionRegistry.EMPTY]) =>
      create()..mergeFromBuffer(i, r);
  factory HostDiagnosticsResponse.fromJson($core.String i,
          [$pb.ExtensionRegistry r = $pb.ExtensionRegistry.EMPTY]) =>
      create()..mergeFromJson(i, r);

  static final $pb.BuilderInfo _i = $pb.BuilderInfo(
      _omitMessageNames ? '' : 'HostDiagnosticsResponse',
      package: const $pb.PackageName(_omitMessageNames ? '' : 'netpilot.v1'),
      createEmptyInstance: create)
    ..aOM<HostDiagnosticsSnapshot>(1, _omitFieldNames ? '' : 'diagnostics',
        subBuilder: HostDiagnosticsSnapshot.create)
    ..hasRequiredFields = false;

  @$core.Deprecated('Using this can add significant overhead to your binary. '
      'Use [GeneratedMessageGenericExtensions.deepCopy] instead. '
      'Will be removed in next major version')
  HostDiagnosticsResponse clone() =>
      HostDiagnosticsResponse()..mergeFromMessage(this);
  @$core.Deprecated('Using this can add significant overhead to your binary. '
      'Use [GeneratedMessageGenericExtensions.rebuild] instead. '
      'Will be removed in next major version')
  HostDiagnosticsResponse copyWith(
          void Function(HostDiagnosticsResponse) updates) =>
      super.copyWith((message) => updates(message as HostDiagnosticsResponse))
          as HostDiagnosticsResponse;

  $pb.BuilderInfo get info_ => _i;

  @$core.pragma('dart2js:noInline')
  static HostDiagnosticsResponse create() => HostDiagnosticsResponse._();
  HostDiagnosticsResponse createEmptyInstance() => create();
  static $pb.PbList<HostDiagnosticsResponse> createRepeated() =>
      $pb.PbList<HostDiagnosticsResponse>();
  @$core.pragma('dart2js:noInline')
  static HostDiagnosticsResponse getDefault() => _defaultInstance ??=
      $pb.GeneratedMessage.$_defaultFor<HostDiagnosticsResponse>(create);
  static HostDiagnosticsResponse? _defaultInstance;

  @$pb.TagNumber(1)
  HostDiagnosticsSnapshot get diagnostics => $_getN(0);
  @$pb.TagNumber(1)
  set diagnostics(HostDiagnosticsSnapshot v) {
    $_setField(1, v);
  }

  @$pb.TagNumber(1)
  $core.bool hasDiagnostics() => $_has(0);
  @$pb.TagNumber(1)
  void clearDiagnostics() => $_clearField(1);
  @$pb.TagNumber(1)
  HostDiagnosticsSnapshot ensureDiagnostics() => $_ensure(0);
}

class LoadUiPreferencesRequest extends $pb.GeneratedMessage {
  factory LoadUiPreferencesRequest() => create();
  LoadUiPreferencesRequest._() : super();
  factory LoadUiPreferencesRequest.fromBuffer($core.List<$core.int> i,
          [$pb.ExtensionRegistry r = $pb.ExtensionRegistry.EMPTY]) =>
      create()..mergeFromBuffer(i, r);
  factory LoadUiPreferencesRequest.fromJson($core.String i,
          [$pb.ExtensionRegistry r = $pb.ExtensionRegistry.EMPTY]) =>
      create()..mergeFromJson(i, r);

  static final $pb.BuilderInfo _i = $pb.BuilderInfo(
      _omitMessageNames ? '' : 'LoadUiPreferencesRequest',
      package: const $pb.PackageName(_omitMessageNames ? '' : 'netpilot.v1'),
      createEmptyInstance: create)
    ..hasRequiredFields = false;

  @$core.Deprecated('Using this can add significant overhead to your binary. '
      'Use [GeneratedMessageGenericExtensions.deepCopy] instead. '
      'Will be removed in next major version')
  LoadUiPreferencesRequest clone() =>
      LoadUiPreferencesRequest()..mergeFromMessage(this);
  @$core.Deprecated('Using this can add significant overhead to your binary. '
      'Use [GeneratedMessageGenericExtensions.rebuild] instead. '
      'Will be removed in next major version')
  LoadUiPreferencesRequest copyWith(
          void Function(LoadUiPreferencesRequest) updates) =>
      super.copyWith((message) => updates(message as LoadUiPreferencesRequest))
          as LoadUiPreferencesRequest;

  $pb.BuilderInfo get info_ => _i;

  @$core.pragma('dart2js:noInline')
  static LoadUiPreferencesRequest create() => LoadUiPreferencesRequest._();
  LoadUiPreferencesRequest createEmptyInstance() => create();
  static $pb.PbList<LoadUiPreferencesRequest> createRepeated() =>
      $pb.PbList<LoadUiPreferencesRequest>();
  @$core.pragma('dart2js:noInline')
  static LoadUiPreferencesRequest getDefault() => _defaultInstance ??=
      $pb.GeneratedMessage.$_defaultFor<LoadUiPreferencesRequest>(create);
  static LoadUiPreferencesRequest? _defaultInstance;
}

class UiPreferences extends $pb.GeneratedMessage {
  factory UiPreferences({
    $core.String? languageTag,
    $core.bool? smartRouting,
    $fixnum.Int64? generation,
    ExperienceMode? experienceMode,
    $core.bool? quickSettingsHintAcknowledged,
  }) {
    final $result = create();
    if (languageTag != null) {
      $result.languageTag = languageTag;
    }
    if (smartRouting != null) {
      $result.smartRouting = smartRouting;
    }
    if (generation != null) {
      $result.generation = generation;
    }
    if (experienceMode != null) {
      $result.experienceMode = experienceMode;
    }
    if (quickSettingsHintAcknowledged != null) {
      $result.quickSettingsHintAcknowledged = quickSettingsHintAcknowledged;
    }
    return $result;
  }
  UiPreferences._() : super();
  factory UiPreferences.fromBuffer($core.List<$core.int> i,
          [$pb.ExtensionRegistry r = $pb.ExtensionRegistry.EMPTY]) =>
      create()..mergeFromBuffer(i, r);
  factory UiPreferences.fromJson($core.String i,
          [$pb.ExtensionRegistry r = $pb.ExtensionRegistry.EMPTY]) =>
      create()..mergeFromJson(i, r);

  static final $pb.BuilderInfo _i = $pb.BuilderInfo(
      _omitMessageNames ? '' : 'UiPreferences',
      package: const $pb.PackageName(_omitMessageNames ? '' : 'netpilot.v1'),
      createEmptyInstance: create)
    ..aOS(1, _omitFieldNames ? '' : 'languageTag')
    ..aOB(2, _omitFieldNames ? '' : 'smartRouting')
    ..a<$fixnum.Int64>(
        3, _omitFieldNames ? '' : 'generation', $pb.PbFieldType.OU6,
        defaultOrMaker: $fixnum.Int64.ZERO)
    ..e<ExperienceMode>(
        4, _omitFieldNames ? '' : 'experienceMode', $pb.PbFieldType.OE,
        defaultOrMaker: ExperienceMode.EXPERIENCE_MODE_UNSPECIFIED,
        valueOf: ExperienceMode.valueOf,
        enumValues: ExperienceMode.values)
    ..aOB(5, _omitFieldNames ? '' : 'quickSettingsHintAcknowledged')
    ..hasRequiredFields = false;

  @$core.Deprecated('Using this can add significant overhead to your binary. '
      'Use [GeneratedMessageGenericExtensions.deepCopy] instead. '
      'Will be removed in next major version')
  UiPreferences clone() => UiPreferences()..mergeFromMessage(this);
  @$core.Deprecated('Using this can add significant overhead to your binary. '
      'Use [GeneratedMessageGenericExtensions.rebuild] instead. '
      'Will be removed in next major version')
  UiPreferences copyWith(void Function(UiPreferences) updates) =>
      super.copyWith((message) => updates(message as UiPreferences))
          as UiPreferences;

  $pb.BuilderInfo get info_ => _i;

  @$core.pragma('dart2js:noInline')
  static UiPreferences create() => UiPreferences._();
  UiPreferences createEmptyInstance() => create();
  static $pb.PbList<UiPreferences> createRepeated() =>
      $pb.PbList<UiPreferences>();
  @$core.pragma('dart2js:noInline')
  static UiPreferences getDefault() => _defaultInstance ??=
      $pb.GeneratedMessage.$_defaultFor<UiPreferences>(create);
  static UiPreferences? _defaultInstance;

  @$pb.TagNumber(1)
  $core.String get languageTag => $_getSZ(0);
  @$pb.TagNumber(1)
  set languageTag($core.String v) {
    $_setString(0, v);
  }

  @$pb.TagNumber(1)
  $core.bool hasLanguageTag() => $_has(0);
  @$pb.TagNumber(1)
  void clearLanguageTag() => $_clearField(1);

  @$pb.TagNumber(2)
  $core.bool get smartRouting => $_getBF(1);
  @$pb.TagNumber(2)
  set smartRouting($core.bool v) {
    $_setBool(1, v);
  }

  @$pb.TagNumber(2)
  $core.bool hasSmartRouting() => $_has(1);
  @$pb.TagNumber(2)
  void clearSmartRouting() => $_clearField(2);

  @$pb.TagNumber(3)
  $fixnum.Int64 get generation => $_getI64(2);
  @$pb.TagNumber(3)
  set generation($fixnum.Int64 v) {
    $_setInt64(2, v);
  }

  @$pb.TagNumber(3)
  $core.bool hasGeneration() => $_has(2);
  @$pb.TagNumber(3)
  void clearGeneration() => $_clearField(3);

  @$pb.TagNumber(4)
  ExperienceMode get experienceMode => $_getN(3);
  @$pb.TagNumber(4)
  set experienceMode(ExperienceMode v) {
    $_setField(4, v);
  }

  @$pb.TagNumber(4)
  $core.bool hasExperienceMode() => $_has(3);
  @$pb.TagNumber(4)
  void clearExperienceMode() => $_clearField(4);

  /// Device-local onboarding acknowledgement. This records that the user has
  /// seen the Quick Settings instructions; it is not evidence that SystemUI
  /// currently contains the NetPilot tile.
  @$pb.TagNumber(5)
  $core.bool get quickSettingsHintAcknowledged => $_getBF(4);
  @$pb.TagNumber(5)
  set quickSettingsHintAcknowledged($core.bool v) {
    $_setBool(4, v);
  }

  @$pb.TagNumber(5)
  $core.bool hasQuickSettingsHintAcknowledged() => $_has(4);
  @$pb.TagNumber(5)
  void clearQuickSettingsHintAcknowledged() => $_clearField(5);
}

class LoadUiPreferencesResponse extends $pb.GeneratedMessage {
  factory LoadUiPreferencesResponse({
    UiPreferences? preferences,
  }) {
    final $result = create();
    if (preferences != null) {
      $result.preferences = preferences;
    }
    return $result;
  }
  LoadUiPreferencesResponse._() : super();
  factory LoadUiPreferencesResponse.fromBuffer($core.List<$core.int> i,
          [$pb.ExtensionRegistry r = $pb.ExtensionRegistry.EMPTY]) =>
      create()..mergeFromBuffer(i, r);
  factory LoadUiPreferencesResponse.fromJson($core.String i,
          [$pb.ExtensionRegistry r = $pb.ExtensionRegistry.EMPTY]) =>
      create()..mergeFromJson(i, r);

  static final $pb.BuilderInfo _i = $pb.BuilderInfo(
      _omitMessageNames ? '' : 'LoadUiPreferencesResponse',
      package: const $pb.PackageName(_omitMessageNames ? '' : 'netpilot.v1'),
      createEmptyInstance: create)
    ..aOM<UiPreferences>(1, _omitFieldNames ? '' : 'preferences',
        subBuilder: UiPreferences.create)
    ..hasRequiredFields = false;

  @$core.Deprecated('Using this can add significant overhead to your binary. '
      'Use [GeneratedMessageGenericExtensions.deepCopy] instead. '
      'Will be removed in next major version')
  LoadUiPreferencesResponse clone() =>
      LoadUiPreferencesResponse()..mergeFromMessage(this);
  @$core.Deprecated('Using this can add significant overhead to your binary. '
      'Use [GeneratedMessageGenericExtensions.rebuild] instead. '
      'Will be removed in next major version')
  LoadUiPreferencesResponse copyWith(
          void Function(LoadUiPreferencesResponse) updates) =>
      super.copyWith((message) => updates(message as LoadUiPreferencesResponse))
          as LoadUiPreferencesResponse;

  $pb.BuilderInfo get info_ => _i;

  @$core.pragma('dart2js:noInline')
  static LoadUiPreferencesResponse create() => LoadUiPreferencesResponse._();
  LoadUiPreferencesResponse createEmptyInstance() => create();
  static $pb.PbList<LoadUiPreferencesResponse> createRepeated() =>
      $pb.PbList<LoadUiPreferencesResponse>();
  @$core.pragma('dart2js:noInline')
  static LoadUiPreferencesResponse getDefault() => _defaultInstance ??=
      $pb.GeneratedMessage.$_defaultFor<LoadUiPreferencesResponse>(create);
  static LoadUiPreferencesResponse? _defaultInstance;

  @$pb.TagNumber(1)
  UiPreferences get preferences => $_getN(0);
  @$pb.TagNumber(1)
  set preferences(UiPreferences v) {
    $_setField(1, v);
  }

  @$pb.TagNumber(1)
  $core.bool hasPreferences() => $_has(0);
  @$pb.TagNumber(1)
  void clearPreferences() => $_clearField(1);
  @$pb.TagNumber(1)
  UiPreferences ensurePreferences() => $_ensure(0);
}

class HostCommandReceipt extends $pb.GeneratedMessage {
  factory HostCommandReceipt({
    $0.MutationRef? ref,
    $0.MutationState? state,
    HostCommandPhase? phase,
    $core.bool? replayed,
    TunnelSessionCursor? tunnelSession,
    $fixnum.Int64? updatedUnixMs,
    $fixnum.Int64? terminalUnixMs,
    $0.StructuredError? terminalError,
    HostStateVersion? hostStateVersion,
  }) {
    final $result = create();
    if (ref != null) {
      $result.ref = ref;
    }
    if (state != null) {
      $result.state = state;
    }
    if (phase != null) {
      $result.phase = phase;
    }
    if (replayed != null) {
      $result.replayed = replayed;
    }
    if (tunnelSession != null) {
      $result.tunnelSession = tunnelSession;
    }
    if (updatedUnixMs != null) {
      $result.updatedUnixMs = updatedUnixMs;
    }
    if (terminalUnixMs != null) {
      $result.terminalUnixMs = terminalUnixMs;
    }
    if (terminalError != null) {
      $result.terminalError = terminalError;
    }
    if (hostStateVersion != null) {
      $result.hostStateVersion = hostStateVersion;
    }
    return $result;
  }
  HostCommandReceipt._() : super();
  factory HostCommandReceipt.fromBuffer($core.List<$core.int> i,
          [$pb.ExtensionRegistry r = $pb.ExtensionRegistry.EMPTY]) =>
      create()..mergeFromBuffer(i, r);
  factory HostCommandReceipt.fromJson($core.String i,
          [$pb.ExtensionRegistry r = $pb.ExtensionRegistry.EMPTY]) =>
      create()..mergeFromJson(i, r);

  static final $pb.BuilderInfo _i = $pb.BuilderInfo(
      _omitMessageNames ? '' : 'HostCommandReceipt',
      package: const $pb.PackageName(_omitMessageNames ? '' : 'netpilot.v1'),
      createEmptyInstance: create)
    ..aOM<$0.MutationRef>(1, _omitFieldNames ? '' : 'ref',
        subBuilder: $0.MutationRef.create)
    ..e<$0.MutationState>(2, _omitFieldNames ? '' : 'state', $pb.PbFieldType.OE,
        defaultOrMaker: $0.MutationState.MUTATION_STATE_UNSPECIFIED,
        valueOf: $0.MutationState.valueOf,
        enumValues: $0.MutationState.values)
    ..e<HostCommandPhase>(3, _omitFieldNames ? '' : 'phase', $pb.PbFieldType.OE,
        defaultOrMaker: HostCommandPhase.HOST_COMMAND_PHASE_UNSPECIFIED,
        valueOf: HostCommandPhase.valueOf,
        enumValues: HostCommandPhase.values)
    ..aOB(4, _omitFieldNames ? '' : 'replayed')
    ..aOM<TunnelSessionCursor>(5, _omitFieldNames ? '' : 'tunnelSession',
        subBuilder: TunnelSessionCursor.create)
    ..aInt64(6, _omitFieldNames ? '' : 'updatedUnixMs')
    ..aInt64(7, _omitFieldNames ? '' : 'terminalUnixMs')
    ..aOM<$0.StructuredError>(8, _omitFieldNames ? '' : 'terminalError',
        subBuilder: $0.StructuredError.create)
    ..aOM<HostStateVersion>(9, _omitFieldNames ? '' : 'hostStateVersion',
        subBuilder: HostStateVersion.create)
    ..hasRequiredFields = false;

  @$core.Deprecated('Using this can add significant overhead to your binary. '
      'Use [GeneratedMessageGenericExtensions.deepCopy] instead. '
      'Will be removed in next major version')
  HostCommandReceipt clone() => HostCommandReceipt()..mergeFromMessage(this);
  @$core.Deprecated('Using this can add significant overhead to your binary. '
      'Use [GeneratedMessageGenericExtensions.rebuild] instead. '
      'Will be removed in next major version')
  HostCommandReceipt copyWith(void Function(HostCommandReceipt) updates) =>
      super.copyWith((message) => updates(message as HostCommandReceipt))
          as HostCommandReceipt;

  $pb.BuilderInfo get info_ => _i;

  @$core.pragma('dart2js:noInline')
  static HostCommandReceipt create() => HostCommandReceipt._();
  HostCommandReceipt createEmptyInstance() => create();
  static $pb.PbList<HostCommandReceipt> createRepeated() =>
      $pb.PbList<HostCommandReceipt>();
  @$core.pragma('dart2js:noInline')
  static HostCommandReceipt getDefault() => _defaultInstance ??=
      $pb.GeneratedMessage.$_defaultFor<HostCommandReceipt>(create);
  static HostCommandReceipt? _defaultInstance;

  @$pb.TagNumber(1)
  $0.MutationRef get ref => $_getN(0);
  @$pb.TagNumber(1)
  set ref($0.MutationRef v) {
    $_setField(1, v);
  }

  @$pb.TagNumber(1)
  $core.bool hasRef() => $_has(0);
  @$pb.TagNumber(1)
  void clearRef() => $_clearField(1);
  @$pb.TagNumber(1)
  $0.MutationRef ensureRef() => $_ensure(0);

  @$pb.TagNumber(2)
  $0.MutationState get state => $_getN(1);
  @$pb.TagNumber(2)
  set state($0.MutationState v) {
    $_setField(2, v);
  }

  @$pb.TagNumber(2)
  $core.bool hasState() => $_has(1);
  @$pb.TagNumber(2)
  void clearState() => $_clearField(2);

  @$pb.TagNumber(3)
  HostCommandPhase get phase => $_getN(2);
  @$pb.TagNumber(3)
  set phase(HostCommandPhase v) {
    $_setField(3, v);
  }

  @$pb.TagNumber(3)
  $core.bool hasPhase() => $_has(2);
  @$pb.TagNumber(3)
  void clearPhase() => $_clearField(3);

  @$pb.TagNumber(4)
  $core.bool get replayed => $_getBF(3);
  @$pb.TagNumber(4)
  set replayed($core.bool v) {
    $_setBool(3, v);
  }

  @$pb.TagNumber(4)
  $core.bool hasReplayed() => $_has(3);
  @$pb.TagNumber(4)
  void clearReplayed() => $_clearField(4);

  /// Operation-specific lifecycle binding. StartTunnel first records the
  /// request's compare-and-set baseline, then may advance exactly once to the
  /// newly allocated next generation at revision 1 in a newer HostStateVersion.
  /// Every other operation keeps this cursor immutable. Receipts observed at
  /// the same HostStateVersion are immutable except replayed, canonical expiry,
  /// and the monotonic observation time of a synthetic OUTCOME_EVICTED result.
  /// This field may be absent for a Store-missing OUTCOME_EVICTED or EXPIRED
  /// QueryHostCommand result, which preserves command identity but no target.
  @$pb.TagNumber(5)
  TunnelSessionCursor get tunnelSession => $_getN(4);
  @$pb.TagNumber(5)
  set tunnelSession(TunnelSessionCursor v) {
    $_setField(5, v);
  }

  @$pb.TagNumber(5)
  $core.bool hasTunnelSession() => $_has(4);
  @$pb.TagNumber(5)
  void clearTunnelSession() => $_clearField(5);
  @$pb.TagNumber(5)
  TunnelSessionCursor ensureTunnelSession() => $_ensure(4);

  @$pb.TagNumber(6)
  $fixnum.Int64 get updatedUnixMs => $_getI64(5);
  @$pb.TagNumber(6)
  set updatedUnixMs($fixnum.Int64 v) {
    $_setInt64(5, v);
  }

  @$pb.TagNumber(6)
  $core.bool hasUpdatedUnixMs() => $_has(5);
  @$pb.TagNumber(6)
  void clearUpdatedUnixMs() => $_clearField(6);

  @$pb.TagNumber(7)
  $fixnum.Int64 get terminalUnixMs => $_getI64(6);
  @$pb.TagNumber(7)
  set terminalUnixMs($fixnum.Int64 v) {
    $_setInt64(6, v);
  }

  @$pb.TagNumber(7)
  $core.bool hasTerminalUnixMs() => $_has(6);
  @$pb.TagNumber(7)
  void clearTerminalUnixMs() => $_clearField(7);

  @$pb.TagNumber(8)
  $0.StructuredError get terminalError => $_getN(7);
  @$pb.TagNumber(8)
  set terminalError($0.StructuredError v) {
    $_setField(8, v);
  }

  @$pb.TagNumber(8)
  $core.bool hasTerminalError() => $_has(7);
  @$pb.TagNumber(8)
  void clearTerminalError() => $_clearField(8);
  @$pb.TagNumber(8)
  $0.StructuredError ensureTerminalError() => $_ensure(7);

  @$pb.TagNumber(9)
  HostStateVersion get hostStateVersion => $_getN(8);
  @$pb.TagNumber(9)
  set hostStateVersion(HostStateVersion v) {
    $_setField(9, v);
  }

  @$pb.TagNumber(9)
  $core.bool hasHostStateVersion() => $_has(8);
  @$pb.TagNumber(9)
  void clearHostStateVersion() => $_clearField(9);
  @$pb.TagNumber(9)
  HostStateVersion ensureHostStateVersion() => $_ensure(8);
}

/// Language is a simple UI preference. smart_routing is intentionally changed
/// only through ApplyTunnelPreferences so preference and native desired state
/// share one durable command.
class UpdateUiPreferencesRequest extends $pb.GeneratedMessage {
  factory UpdateUiPreferencesRequest({
    $fixnum.Int64? expectedGeneration,
    $core.String? languageTag,
    HostStateVersion? expectedHostStateVersion,
    ExperienceMode? experienceMode,
    $core.bool? quickSettingsHintAcknowledged,
  }) {
    final $result = create();
    if (expectedGeneration != null) {
      $result.expectedGeneration = expectedGeneration;
    }
    if (languageTag != null) {
      $result.languageTag = languageTag;
    }
    if (expectedHostStateVersion != null) {
      $result.expectedHostStateVersion = expectedHostStateVersion;
    }
    if (experienceMode != null) {
      $result.experienceMode = experienceMode;
    }
    if (quickSettingsHintAcknowledged != null) {
      $result.quickSettingsHintAcknowledged = quickSettingsHintAcknowledged;
    }
    return $result;
  }
  UpdateUiPreferencesRequest._() : super();
  factory UpdateUiPreferencesRequest.fromBuffer($core.List<$core.int> i,
          [$pb.ExtensionRegistry r = $pb.ExtensionRegistry.EMPTY]) =>
      create()..mergeFromBuffer(i, r);
  factory UpdateUiPreferencesRequest.fromJson($core.String i,
          [$pb.ExtensionRegistry r = $pb.ExtensionRegistry.EMPTY]) =>
      create()..mergeFromJson(i, r);

  static final $pb.BuilderInfo _i = $pb.BuilderInfo(
      _omitMessageNames ? '' : 'UpdateUiPreferencesRequest',
      package: const $pb.PackageName(_omitMessageNames ? '' : 'netpilot.v1'),
      createEmptyInstance: create)
    ..a<$fixnum.Int64>(
        1, _omitFieldNames ? '' : 'expectedGeneration', $pb.PbFieldType.OU6,
        defaultOrMaker: $fixnum.Int64.ZERO)
    ..aOS(2, _omitFieldNames ? '' : 'languageTag')
    ..aOM<HostStateVersion>(
        3, _omitFieldNames ? '' : 'expectedHostStateVersion',
        subBuilder: HostStateVersion.create)
    ..e<ExperienceMode>(
        4, _omitFieldNames ? '' : 'experienceMode', $pb.PbFieldType.OE,
        defaultOrMaker: ExperienceMode.EXPERIENCE_MODE_UNSPECIFIED,
        valueOf: ExperienceMode.valueOf,
        enumValues: ExperienceMode.values)
    ..aOB(5, _omitFieldNames ? '' : 'quickSettingsHintAcknowledged')
    ..hasRequiredFields = false;

  @$core.Deprecated('Using this can add significant overhead to your binary. '
      'Use [GeneratedMessageGenericExtensions.deepCopy] instead. '
      'Will be removed in next major version')
  UpdateUiPreferencesRequest clone() =>
      UpdateUiPreferencesRequest()..mergeFromMessage(this);
  @$core.Deprecated('Using this can add significant overhead to your binary. '
      'Use [GeneratedMessageGenericExtensions.rebuild] instead. '
      'Will be removed in next major version')
  UpdateUiPreferencesRequest copyWith(
          void Function(UpdateUiPreferencesRequest) updates) =>
      super.copyWith(
              (message) => updates(message as UpdateUiPreferencesRequest))
          as UpdateUiPreferencesRequest;

  $pb.BuilderInfo get info_ => _i;

  @$core.pragma('dart2js:noInline')
  static UpdateUiPreferencesRequest create() => UpdateUiPreferencesRequest._();
  UpdateUiPreferencesRequest createEmptyInstance() => create();
  static $pb.PbList<UpdateUiPreferencesRequest> createRepeated() =>
      $pb.PbList<UpdateUiPreferencesRequest>();
  @$core.pragma('dart2js:noInline')
  static UpdateUiPreferencesRequest getDefault() => _defaultInstance ??=
      $pb.GeneratedMessage.$_defaultFor<UpdateUiPreferencesRequest>(create);
  static UpdateUiPreferencesRequest? _defaultInstance;

  @$pb.TagNumber(1)
  $fixnum.Int64 get expectedGeneration => $_getI64(0);
  @$pb.TagNumber(1)
  set expectedGeneration($fixnum.Int64 v) {
    $_setInt64(0, v);
  }

  @$pb.TagNumber(1)
  $core.bool hasExpectedGeneration() => $_has(0);
  @$pb.TagNumber(1)
  void clearExpectedGeneration() => $_clearField(1);

  @$pb.TagNumber(2)
  $core.String get languageTag => $_getSZ(1);
  @$pb.TagNumber(2)
  set languageTag($core.String v) {
    $_setString(1, v);
  }

  @$pb.TagNumber(2)
  $core.bool hasLanguageTag() => $_has(1);
  @$pb.TagNumber(2)
  void clearLanguageTag() => $_clearField(2);

  @$pb.TagNumber(3)
  HostStateVersion get expectedHostStateVersion => $_getN(2);
  @$pb.TagNumber(3)
  set expectedHostStateVersion(HostStateVersion v) {
    $_setField(3, v);
  }

  @$pb.TagNumber(3)
  $core.bool hasExpectedHostStateVersion() => $_has(2);
  @$pb.TagNumber(3)
  void clearExpectedHostStateVersion() => $_clearField(3);
  @$pb.TagNumber(3)
  HostStateVersion ensureExpectedHostStateVersion() => $_ensure(2);

  @$pb.TagNumber(4)
  ExperienceMode get experienceMode => $_getN(3);
  @$pb.TagNumber(4)
  set experienceMode(ExperienceMode v) {
    $_setField(4, v);
  }

  @$pb.TagNumber(4)
  $core.bool hasExperienceMode() => $_has(3);
  @$pb.TagNumber(4)
  void clearExperienceMode() => $_clearField(4);

  @$pb.TagNumber(5)
  $core.bool get quickSettingsHintAcknowledged => $_getBF(4);
  @$pb.TagNumber(5)
  set quickSettingsHintAcknowledged($core.bool v) {
    $_setBool(4, v);
  }

  @$pb.TagNumber(5)
  $core.bool hasQuickSettingsHintAcknowledged() => $_has(4);
  @$pb.TagNumber(5)
  void clearQuickSettingsHintAcknowledged() => $_clearField(5);
}

class UpdateUiPreferencesResponse extends $pb.GeneratedMessage {
  factory UpdateUiPreferencesResponse({
    UiPreferences? preferences,
    HostCommandReceipt? command,
  }) {
    final $result = create();
    if (preferences != null) {
      $result.preferences = preferences;
    }
    if (command != null) {
      $result.command = command;
    }
    return $result;
  }
  UpdateUiPreferencesResponse._() : super();
  factory UpdateUiPreferencesResponse.fromBuffer($core.List<$core.int> i,
          [$pb.ExtensionRegistry r = $pb.ExtensionRegistry.EMPTY]) =>
      create()..mergeFromBuffer(i, r);
  factory UpdateUiPreferencesResponse.fromJson($core.String i,
          [$pb.ExtensionRegistry r = $pb.ExtensionRegistry.EMPTY]) =>
      create()..mergeFromJson(i, r);

  static final $pb.BuilderInfo _i = $pb.BuilderInfo(
      _omitMessageNames ? '' : 'UpdateUiPreferencesResponse',
      package: const $pb.PackageName(_omitMessageNames ? '' : 'netpilot.v1'),
      createEmptyInstance: create)
    ..aOM<UiPreferences>(1, _omitFieldNames ? '' : 'preferences',
        subBuilder: UiPreferences.create)
    ..aOM<HostCommandReceipt>(2, _omitFieldNames ? '' : 'command',
        subBuilder: HostCommandReceipt.create)
    ..hasRequiredFields = false;

  @$core.Deprecated('Using this can add significant overhead to your binary. '
      'Use [GeneratedMessageGenericExtensions.deepCopy] instead. '
      'Will be removed in next major version')
  UpdateUiPreferencesResponse clone() =>
      UpdateUiPreferencesResponse()..mergeFromMessage(this);
  @$core.Deprecated('Using this can add significant overhead to your binary. '
      'Use [GeneratedMessageGenericExtensions.rebuild] instead. '
      'Will be removed in next major version')
  UpdateUiPreferencesResponse copyWith(
          void Function(UpdateUiPreferencesResponse) updates) =>
      super.copyWith(
              (message) => updates(message as UpdateUiPreferencesResponse))
          as UpdateUiPreferencesResponse;

  $pb.BuilderInfo get info_ => _i;

  @$core.pragma('dart2js:noInline')
  static UpdateUiPreferencesResponse create() =>
      UpdateUiPreferencesResponse._();
  UpdateUiPreferencesResponse createEmptyInstance() => create();
  static $pb.PbList<UpdateUiPreferencesResponse> createRepeated() =>
      $pb.PbList<UpdateUiPreferencesResponse>();
  @$core.pragma('dart2js:noInline')
  static UpdateUiPreferencesResponse getDefault() => _defaultInstance ??=
      $pb.GeneratedMessage.$_defaultFor<UpdateUiPreferencesResponse>(create);
  static UpdateUiPreferencesResponse? _defaultInstance;

  @$pb.TagNumber(1)
  UiPreferences get preferences => $_getN(0);
  @$pb.TagNumber(1)
  set preferences(UiPreferences v) {
    $_setField(1, v);
  }

  @$pb.TagNumber(1)
  $core.bool hasPreferences() => $_has(0);
  @$pb.TagNumber(1)
  void clearPreferences() => $_clearField(1);
  @$pb.TagNumber(1)
  UiPreferences ensurePreferences() => $_ensure(0);

  @$pb.TagNumber(2)
  HostCommandReceipt get command => $_getN(1);
  @$pb.TagNumber(2)
  set command(HostCommandReceipt v) {
    $_setField(2, v);
  }

  @$pb.TagNumber(2)
  $core.bool hasCommand() => $_has(1);
  @$pb.TagNumber(2)
  void clearCommand() => $_clearField(2);
  @$pb.TagNumber(2)
  HostCommandReceipt ensureCommand() => $_ensure(1);
}

class ApplyTunnelPreferencesRequest extends $pb.GeneratedMessage {
  factory ApplyTunnelPreferencesRequest({
    $fixnum.Int64? expectedPreferencesGeneration,
    $core.bool? smartRouting,
    TunnelSessionExpectation? expectedTunnel,
    HostStateVersion? expectedHostStateVersion,
  }) {
    final $result = create();
    if (expectedPreferencesGeneration != null) {
      $result.expectedPreferencesGeneration = expectedPreferencesGeneration;
    }
    if (smartRouting != null) {
      $result.smartRouting = smartRouting;
    }
    if (expectedTunnel != null) {
      $result.expectedTunnel = expectedTunnel;
    }
    if (expectedHostStateVersion != null) {
      $result.expectedHostStateVersion = expectedHostStateVersion;
    }
    return $result;
  }
  ApplyTunnelPreferencesRequest._() : super();
  factory ApplyTunnelPreferencesRequest.fromBuffer($core.List<$core.int> i,
          [$pb.ExtensionRegistry r = $pb.ExtensionRegistry.EMPTY]) =>
      create()..mergeFromBuffer(i, r);
  factory ApplyTunnelPreferencesRequest.fromJson($core.String i,
          [$pb.ExtensionRegistry r = $pb.ExtensionRegistry.EMPTY]) =>
      create()..mergeFromJson(i, r);

  static final $pb.BuilderInfo _i = $pb.BuilderInfo(
      _omitMessageNames ? '' : 'ApplyTunnelPreferencesRequest',
      package: const $pb.PackageName(_omitMessageNames ? '' : 'netpilot.v1'),
      createEmptyInstance: create)
    ..a<$fixnum.Int64>(
        1,
        _omitFieldNames ? '' : 'expectedPreferencesGeneration',
        $pb.PbFieldType.OU6,
        defaultOrMaker: $fixnum.Int64.ZERO)
    ..aOB(2, _omitFieldNames ? '' : 'smartRouting')
    ..aOM<TunnelSessionExpectation>(3, _omitFieldNames ? '' : 'expectedTunnel',
        subBuilder: TunnelSessionExpectation.create)
    ..aOM<HostStateVersion>(
        4, _omitFieldNames ? '' : 'expectedHostStateVersion',
        subBuilder: HostStateVersion.create)
    ..hasRequiredFields = false;

  @$core.Deprecated('Using this can add significant overhead to your binary. '
      'Use [GeneratedMessageGenericExtensions.deepCopy] instead. '
      'Will be removed in next major version')
  ApplyTunnelPreferencesRequest clone() =>
      ApplyTunnelPreferencesRequest()..mergeFromMessage(this);
  @$core.Deprecated('Using this can add significant overhead to your binary. '
      'Use [GeneratedMessageGenericExtensions.rebuild] instead. '
      'Will be removed in next major version')
  ApplyTunnelPreferencesRequest copyWith(
          void Function(ApplyTunnelPreferencesRequest) updates) =>
      super.copyWith(
              (message) => updates(message as ApplyTunnelPreferencesRequest))
          as ApplyTunnelPreferencesRequest;

  $pb.BuilderInfo get info_ => _i;

  @$core.pragma('dart2js:noInline')
  static ApplyTunnelPreferencesRequest create() =>
      ApplyTunnelPreferencesRequest._();
  ApplyTunnelPreferencesRequest createEmptyInstance() => create();
  static $pb.PbList<ApplyTunnelPreferencesRequest> createRepeated() =>
      $pb.PbList<ApplyTunnelPreferencesRequest>();
  @$core.pragma('dart2js:noInline')
  static ApplyTunnelPreferencesRequest getDefault() => _defaultInstance ??=
      $pb.GeneratedMessage.$_defaultFor<ApplyTunnelPreferencesRequest>(create);
  static ApplyTunnelPreferencesRequest? _defaultInstance;

  @$pb.TagNumber(1)
  $fixnum.Int64 get expectedPreferencesGeneration => $_getI64(0);
  @$pb.TagNumber(1)
  set expectedPreferencesGeneration($fixnum.Int64 v) {
    $_setInt64(0, v);
  }

  @$pb.TagNumber(1)
  $core.bool hasExpectedPreferencesGeneration() => $_has(0);
  @$pb.TagNumber(1)
  void clearExpectedPreferencesGeneration() => $_clearField(1);

  @$pb.TagNumber(2)
  $core.bool get smartRouting => $_getBF(1);
  @$pb.TagNumber(2)
  set smartRouting($core.bool v) {
    $_setBool(1, v);
  }

  @$pb.TagNumber(2)
  $core.bool hasSmartRouting() => $_has(1);
  @$pb.TagNumber(2)
  void clearSmartRouting() => $_clearField(2);

  @$pb.TagNumber(3)
  TunnelSessionExpectation get expectedTunnel => $_getN(2);
  @$pb.TagNumber(3)
  set expectedTunnel(TunnelSessionExpectation v) {
    $_setField(3, v);
  }

  @$pb.TagNumber(3)
  $core.bool hasExpectedTunnel() => $_has(2);
  @$pb.TagNumber(3)
  void clearExpectedTunnel() => $_clearField(3);
  @$pb.TagNumber(3)
  TunnelSessionExpectation ensureExpectedTunnel() => $_ensure(2);

  @$pb.TagNumber(4)
  HostStateVersion get expectedHostStateVersion => $_getN(3);
  @$pb.TagNumber(4)
  set expectedHostStateVersion(HostStateVersion v) {
    $_setField(4, v);
  }

  @$pb.TagNumber(4)
  $core.bool hasExpectedHostStateVersion() => $_has(3);
  @$pb.TagNumber(4)
  void clearExpectedHostStateVersion() => $_clearField(4);
  @$pb.TagNumber(4)
  HostStateVersion ensureExpectedHostStateVersion() => $_ensure(3);
}

class ApplyTunnelPreferencesResponse extends $pb.GeneratedMessage {
  factory ApplyTunnelPreferencesResponse({
    UiPreferences? preferences,
    HostCommandReceipt? command,
    TunnelStatusResponse? tunnel,
  }) {
    final $result = create();
    if (preferences != null) {
      $result.preferences = preferences;
    }
    if (command != null) {
      $result.command = command;
    }
    if (tunnel != null) {
      $result.tunnel = tunnel;
    }
    return $result;
  }
  ApplyTunnelPreferencesResponse._() : super();
  factory ApplyTunnelPreferencesResponse.fromBuffer($core.List<$core.int> i,
          [$pb.ExtensionRegistry r = $pb.ExtensionRegistry.EMPTY]) =>
      create()..mergeFromBuffer(i, r);
  factory ApplyTunnelPreferencesResponse.fromJson($core.String i,
          [$pb.ExtensionRegistry r = $pb.ExtensionRegistry.EMPTY]) =>
      create()..mergeFromJson(i, r);

  static final $pb.BuilderInfo _i = $pb.BuilderInfo(
      _omitMessageNames ? '' : 'ApplyTunnelPreferencesResponse',
      package: const $pb.PackageName(_omitMessageNames ? '' : 'netpilot.v1'),
      createEmptyInstance: create)
    ..aOM<UiPreferences>(1, _omitFieldNames ? '' : 'preferences',
        subBuilder: UiPreferences.create)
    ..aOM<HostCommandReceipt>(2, _omitFieldNames ? '' : 'command',
        subBuilder: HostCommandReceipt.create)
    ..aOM<TunnelStatusResponse>(3, _omitFieldNames ? '' : 'tunnel',
        subBuilder: TunnelStatusResponse.create)
    ..hasRequiredFields = false;

  @$core.Deprecated('Using this can add significant overhead to your binary. '
      'Use [GeneratedMessageGenericExtensions.deepCopy] instead. '
      'Will be removed in next major version')
  ApplyTunnelPreferencesResponse clone() =>
      ApplyTunnelPreferencesResponse()..mergeFromMessage(this);
  @$core.Deprecated('Using this can add significant overhead to your binary. '
      'Use [GeneratedMessageGenericExtensions.rebuild] instead. '
      'Will be removed in next major version')
  ApplyTunnelPreferencesResponse copyWith(
          void Function(ApplyTunnelPreferencesResponse) updates) =>
      super.copyWith(
              (message) => updates(message as ApplyTunnelPreferencesResponse))
          as ApplyTunnelPreferencesResponse;

  $pb.BuilderInfo get info_ => _i;

  @$core.pragma('dart2js:noInline')
  static ApplyTunnelPreferencesResponse create() =>
      ApplyTunnelPreferencesResponse._();
  ApplyTunnelPreferencesResponse createEmptyInstance() => create();
  static $pb.PbList<ApplyTunnelPreferencesResponse> createRepeated() =>
      $pb.PbList<ApplyTunnelPreferencesResponse>();
  @$core.pragma('dart2js:noInline')
  static ApplyTunnelPreferencesResponse getDefault() => _defaultInstance ??=
      $pb.GeneratedMessage.$_defaultFor<ApplyTunnelPreferencesResponse>(create);
  static ApplyTunnelPreferencesResponse? _defaultInstance;

  @$pb.TagNumber(1)
  UiPreferences get preferences => $_getN(0);
  @$pb.TagNumber(1)
  set preferences(UiPreferences v) {
    $_setField(1, v);
  }

  @$pb.TagNumber(1)
  $core.bool hasPreferences() => $_has(0);
  @$pb.TagNumber(1)
  void clearPreferences() => $_clearField(1);
  @$pb.TagNumber(1)
  UiPreferences ensurePreferences() => $_ensure(0);

  @$pb.TagNumber(2)
  HostCommandReceipt get command => $_getN(1);
  @$pb.TagNumber(2)
  set command(HostCommandReceipt v) {
    $_setField(2, v);
  }

  @$pb.TagNumber(2)
  $core.bool hasCommand() => $_has(1);
  @$pb.TagNumber(2)
  void clearCommand() => $_clearField(2);
  @$pb.TagNumber(2)
  HostCommandReceipt ensureCommand() => $_ensure(1);

  @$pb.TagNumber(3)
  TunnelStatusResponse get tunnel => $_getN(2);
  @$pb.TagNumber(3)
  set tunnel(TunnelStatusResponse v) {
    $_setField(3, v);
  }

  @$pb.TagNumber(3)
  $core.bool hasTunnel() => $_has(2);
  @$pb.TagNumber(3)
  void clearTunnel() => $_clearField(3);
  @$pb.TagNumber(3)
  TunnelStatusResponse ensureTunnel() => $_ensure(2);
}

class StartTunnelRequest extends $pb.GeneratedMessage {
  factory StartTunnelRequest({
    $core.String? profileId,
    $core.bool? smartRouting,
    TunnelSessionExpectation? expectedTunnel,
    HostStateVersion? expectedHostStateVersion,
    $core.String? expectedRoutingPolicySha256,
  }) {
    final $result = create();
    if (profileId != null) {
      $result.profileId = profileId;
    }
    if (smartRouting != null) {
      $result.smartRouting = smartRouting;
    }
    if (expectedTunnel != null) {
      $result.expectedTunnel = expectedTunnel;
    }
    if (expectedHostStateVersion != null) {
      $result.expectedHostStateVersion = expectedHostStateVersion;
    }
    if (expectedRoutingPolicySha256 != null) {
      $result.expectedRoutingPolicySha256 = expectedRoutingPolicySha256;
    }
    return $result;
  }
  StartTunnelRequest._() : super();
  factory StartTunnelRequest.fromBuffer($core.List<$core.int> i,
          [$pb.ExtensionRegistry r = $pb.ExtensionRegistry.EMPTY]) =>
      create()..mergeFromBuffer(i, r);
  factory StartTunnelRequest.fromJson($core.String i,
          [$pb.ExtensionRegistry r = $pb.ExtensionRegistry.EMPTY]) =>
      create()..mergeFromJson(i, r);

  static final $pb.BuilderInfo _i = $pb.BuilderInfo(
      _omitMessageNames ? '' : 'StartTunnelRequest',
      package: const $pb.PackageName(_omitMessageNames ? '' : 'netpilot.v1'),
      createEmptyInstance: create)
    ..aOS(1, _omitFieldNames ? '' : 'profileId')
    ..aOB(2, _omitFieldNames ? '' : 'smartRouting')
    ..aOM<TunnelSessionExpectation>(3, _omitFieldNames ? '' : 'expectedTunnel',
        subBuilder: TunnelSessionExpectation.create)
    ..aOM<HostStateVersion>(
        4, _omitFieldNames ? '' : 'expectedHostStateVersion',
        subBuilder: HostStateVersion.create)
    ..aOS(5, _omitFieldNames ? '' : 'expectedRoutingPolicySha256')
    ..hasRequiredFields = false;

  @$core.Deprecated('Using this can add significant overhead to your binary. '
      'Use [GeneratedMessageGenericExtensions.deepCopy] instead. '
      'Will be removed in next major version')
  StartTunnelRequest clone() => StartTunnelRequest()..mergeFromMessage(this);
  @$core.Deprecated('Using this can add significant overhead to your binary. '
      'Use [GeneratedMessageGenericExtensions.rebuild] instead. '
      'Will be removed in next major version')
  StartTunnelRequest copyWith(void Function(StartTunnelRequest) updates) =>
      super.copyWith((message) => updates(message as StartTunnelRequest))
          as StartTunnelRequest;

  $pb.BuilderInfo get info_ => _i;

  @$core.pragma('dart2js:noInline')
  static StartTunnelRequest create() => StartTunnelRequest._();
  StartTunnelRequest createEmptyInstance() => create();
  static $pb.PbList<StartTunnelRequest> createRepeated() =>
      $pb.PbList<StartTunnelRequest>();
  @$core.pragma('dart2js:noInline')
  static StartTunnelRequest getDefault() => _defaultInstance ??=
      $pb.GeneratedMessage.$_defaultFor<StartTunnelRequest>(create);
  static StartTunnelRequest? _defaultInstance;

  @$pb.TagNumber(1)
  $core.String get profileId => $_getSZ(0);
  @$pb.TagNumber(1)
  set profileId($core.String v) {
    $_setString(0, v);
  }

  @$pb.TagNumber(1)
  $core.bool hasProfileId() => $_has(0);
  @$pb.TagNumber(1)
  void clearProfileId() => $_clearField(1);

  @$pb.TagNumber(2)
  $core.bool get smartRouting => $_getBF(1);
  @$pb.TagNumber(2)
  set smartRouting($core.bool v) {
    $_setBool(1, v);
  }

  @$pb.TagNumber(2)
  $core.bool hasSmartRouting() => $_has(1);
  @$pb.TagNumber(2)
  void clearSmartRouting() => $_clearField(2);

  @$pb.TagNumber(3)
  TunnelSessionExpectation get expectedTunnel => $_getN(2);
  @$pb.TagNumber(3)
  set expectedTunnel(TunnelSessionExpectation v) {
    $_setField(3, v);
  }

  @$pb.TagNumber(3)
  $core.bool hasExpectedTunnel() => $_has(2);
  @$pb.TagNumber(3)
  void clearExpectedTunnel() => $_clearField(3);
  @$pb.TagNumber(3)
  TunnelSessionExpectation ensureExpectedTunnel() => $_ensure(2);

  @$pb.TagNumber(4)
  HostStateVersion get expectedHostStateVersion => $_getN(3);
  @$pb.TagNumber(4)
  set expectedHostStateVersion(HostStateVersion v) {
    $_setField(4, v);
  }

  @$pb.TagNumber(4)
  $core.bool hasExpectedHostStateVersion() => $_has(3);
  @$pb.TagNumber(4)
  void clearExpectedHostStateVersion() => $_clearField(4);
  @$pb.TagNumber(4)
  HostStateVersion ensureExpectedHostStateVersion() => $_ensure(3);

  @$pb.TagNumber(5)
  $core.String get expectedRoutingPolicySha256 => $_getSZ(4);
  @$pb.TagNumber(5)
  set expectedRoutingPolicySha256($core.String v) {
    $_setString(4, v);
  }

  @$pb.TagNumber(5)
  $core.bool hasExpectedRoutingPolicySha256() => $_has(4);
  @$pb.TagNumber(5)
  void clearExpectedRoutingPolicySha256() => $_clearField(5);
}

class StartTunnelResponse extends $pb.GeneratedMessage {
  factory StartTunnelResponse({
    HostCommandReceipt? command,
    TunnelStatusResponse? tunnel,
  }) {
    final $result = create();
    if (command != null) {
      $result.command = command;
    }
    if (tunnel != null) {
      $result.tunnel = tunnel;
    }
    return $result;
  }
  StartTunnelResponse._() : super();
  factory StartTunnelResponse.fromBuffer($core.List<$core.int> i,
          [$pb.ExtensionRegistry r = $pb.ExtensionRegistry.EMPTY]) =>
      create()..mergeFromBuffer(i, r);
  factory StartTunnelResponse.fromJson($core.String i,
          [$pb.ExtensionRegistry r = $pb.ExtensionRegistry.EMPTY]) =>
      create()..mergeFromJson(i, r);

  static final $pb.BuilderInfo _i = $pb.BuilderInfo(
      _omitMessageNames ? '' : 'StartTunnelResponse',
      package: const $pb.PackageName(_omitMessageNames ? '' : 'netpilot.v1'),
      createEmptyInstance: create)
    ..aOM<HostCommandReceipt>(1, _omitFieldNames ? '' : 'command',
        subBuilder: HostCommandReceipt.create)
    ..aOM<TunnelStatusResponse>(2, _omitFieldNames ? '' : 'tunnel',
        subBuilder: TunnelStatusResponse.create)
    ..hasRequiredFields = false;

  @$core.Deprecated('Using this can add significant overhead to your binary. '
      'Use [GeneratedMessageGenericExtensions.deepCopy] instead. '
      'Will be removed in next major version')
  StartTunnelResponse clone() => StartTunnelResponse()..mergeFromMessage(this);
  @$core.Deprecated('Using this can add significant overhead to your binary. '
      'Use [GeneratedMessageGenericExtensions.rebuild] instead. '
      'Will be removed in next major version')
  StartTunnelResponse copyWith(void Function(StartTunnelResponse) updates) =>
      super.copyWith((message) => updates(message as StartTunnelResponse))
          as StartTunnelResponse;

  $pb.BuilderInfo get info_ => _i;

  @$core.pragma('dart2js:noInline')
  static StartTunnelResponse create() => StartTunnelResponse._();
  StartTunnelResponse createEmptyInstance() => create();
  static $pb.PbList<StartTunnelResponse> createRepeated() =>
      $pb.PbList<StartTunnelResponse>();
  @$core.pragma('dart2js:noInline')
  static StartTunnelResponse getDefault() => _defaultInstance ??=
      $pb.GeneratedMessage.$_defaultFor<StartTunnelResponse>(create);
  static StartTunnelResponse? _defaultInstance;

  @$pb.TagNumber(1)
  HostCommandReceipt get command => $_getN(0);
  @$pb.TagNumber(1)
  set command(HostCommandReceipt v) {
    $_setField(1, v);
  }

  @$pb.TagNumber(1)
  $core.bool hasCommand() => $_has(0);
  @$pb.TagNumber(1)
  void clearCommand() => $_clearField(1);
  @$pb.TagNumber(1)
  HostCommandReceipt ensureCommand() => $_ensure(0);

  @$pb.TagNumber(2)
  TunnelStatusResponse get tunnel => $_getN(1);
  @$pb.TagNumber(2)
  set tunnel(TunnelStatusResponse v) {
    $_setField(2, v);
  }

  @$pb.TagNumber(2)
  $core.bool hasTunnel() => $_has(1);
  @$pb.TagNumber(2)
  void clearTunnel() => $_clearField(2);
  @$pb.TagNumber(2)
  TunnelStatusResponse ensureTunnel() => $_ensure(1);
}

class StopTunnelRequest extends $pb.GeneratedMessage {
  factory StopTunnelRequest({
    TunnelSessionCursor? expectedTunnel,
    TunnelStopReason? reason,
    HostStateVersion? expectedHostStateVersion,
  }) {
    final $result = create();
    if (expectedTunnel != null) {
      $result.expectedTunnel = expectedTunnel;
    }
    if (reason != null) {
      $result.reason = reason;
    }
    if (expectedHostStateVersion != null) {
      $result.expectedHostStateVersion = expectedHostStateVersion;
    }
    return $result;
  }
  StopTunnelRequest._() : super();
  factory StopTunnelRequest.fromBuffer($core.List<$core.int> i,
          [$pb.ExtensionRegistry r = $pb.ExtensionRegistry.EMPTY]) =>
      create()..mergeFromBuffer(i, r);
  factory StopTunnelRequest.fromJson($core.String i,
          [$pb.ExtensionRegistry r = $pb.ExtensionRegistry.EMPTY]) =>
      create()..mergeFromJson(i, r);

  static final $pb.BuilderInfo _i = $pb.BuilderInfo(
      _omitMessageNames ? '' : 'StopTunnelRequest',
      package: const $pb.PackageName(_omitMessageNames ? '' : 'netpilot.v1'),
      createEmptyInstance: create)
    ..aOM<TunnelSessionCursor>(1, _omitFieldNames ? '' : 'expectedTunnel',
        subBuilder: TunnelSessionCursor.create)
    ..e<TunnelStopReason>(
        2, _omitFieldNames ? '' : 'reason', $pb.PbFieldType.OE,
        defaultOrMaker: TunnelStopReason.TUNNEL_STOP_REASON_UNSPECIFIED,
        valueOf: TunnelStopReason.valueOf,
        enumValues: TunnelStopReason.values)
    ..aOM<HostStateVersion>(
        3, _omitFieldNames ? '' : 'expectedHostStateVersion',
        subBuilder: HostStateVersion.create)
    ..hasRequiredFields = false;

  @$core.Deprecated('Using this can add significant overhead to your binary. '
      'Use [GeneratedMessageGenericExtensions.deepCopy] instead. '
      'Will be removed in next major version')
  StopTunnelRequest clone() => StopTunnelRequest()..mergeFromMessage(this);
  @$core.Deprecated('Using this can add significant overhead to your binary. '
      'Use [GeneratedMessageGenericExtensions.rebuild] instead. '
      'Will be removed in next major version')
  StopTunnelRequest copyWith(void Function(StopTunnelRequest) updates) =>
      super.copyWith((message) => updates(message as StopTunnelRequest))
          as StopTunnelRequest;

  $pb.BuilderInfo get info_ => _i;

  @$core.pragma('dart2js:noInline')
  static StopTunnelRequest create() => StopTunnelRequest._();
  StopTunnelRequest createEmptyInstance() => create();
  static $pb.PbList<StopTunnelRequest> createRepeated() =>
      $pb.PbList<StopTunnelRequest>();
  @$core.pragma('dart2js:noInline')
  static StopTunnelRequest getDefault() => _defaultInstance ??=
      $pb.GeneratedMessage.$_defaultFor<StopTunnelRequest>(create);
  static StopTunnelRequest? _defaultInstance;

  @$pb.TagNumber(1)
  TunnelSessionCursor get expectedTunnel => $_getN(0);
  @$pb.TagNumber(1)
  set expectedTunnel(TunnelSessionCursor v) {
    $_setField(1, v);
  }

  @$pb.TagNumber(1)
  $core.bool hasExpectedTunnel() => $_has(0);
  @$pb.TagNumber(1)
  void clearExpectedTunnel() => $_clearField(1);
  @$pb.TagNumber(1)
  TunnelSessionCursor ensureExpectedTunnel() => $_ensure(0);

  @$pb.TagNumber(2)
  TunnelStopReason get reason => $_getN(1);
  @$pb.TagNumber(2)
  set reason(TunnelStopReason v) {
    $_setField(2, v);
  }

  @$pb.TagNumber(2)
  $core.bool hasReason() => $_has(1);
  @$pb.TagNumber(2)
  void clearReason() => $_clearField(2);

  @$pb.TagNumber(3)
  HostStateVersion get expectedHostStateVersion => $_getN(2);
  @$pb.TagNumber(3)
  set expectedHostStateVersion(HostStateVersion v) {
    $_setField(3, v);
  }

  @$pb.TagNumber(3)
  $core.bool hasExpectedHostStateVersion() => $_has(2);
  @$pb.TagNumber(3)
  void clearExpectedHostStateVersion() => $_clearField(3);
  @$pb.TagNumber(3)
  HostStateVersion ensureExpectedHostStateVersion() => $_ensure(2);
}

class StopTunnelResponse extends $pb.GeneratedMessage {
  factory StopTunnelResponse({
    HostCommandReceipt? command,
    TunnelStatusResponse? tunnel,
  }) {
    final $result = create();
    if (command != null) {
      $result.command = command;
    }
    if (tunnel != null) {
      $result.tunnel = tunnel;
    }
    return $result;
  }
  StopTunnelResponse._() : super();
  factory StopTunnelResponse.fromBuffer($core.List<$core.int> i,
          [$pb.ExtensionRegistry r = $pb.ExtensionRegistry.EMPTY]) =>
      create()..mergeFromBuffer(i, r);
  factory StopTunnelResponse.fromJson($core.String i,
          [$pb.ExtensionRegistry r = $pb.ExtensionRegistry.EMPTY]) =>
      create()..mergeFromJson(i, r);

  static final $pb.BuilderInfo _i = $pb.BuilderInfo(
      _omitMessageNames ? '' : 'StopTunnelResponse',
      package: const $pb.PackageName(_omitMessageNames ? '' : 'netpilot.v1'),
      createEmptyInstance: create)
    ..aOM<HostCommandReceipt>(1, _omitFieldNames ? '' : 'command',
        subBuilder: HostCommandReceipt.create)
    ..aOM<TunnelStatusResponse>(2, _omitFieldNames ? '' : 'tunnel',
        subBuilder: TunnelStatusResponse.create)
    ..hasRequiredFields = false;

  @$core.Deprecated('Using this can add significant overhead to your binary. '
      'Use [GeneratedMessageGenericExtensions.deepCopy] instead. '
      'Will be removed in next major version')
  StopTunnelResponse clone() => StopTunnelResponse()..mergeFromMessage(this);
  @$core.Deprecated('Using this can add significant overhead to your binary. '
      'Use [GeneratedMessageGenericExtensions.rebuild] instead. '
      'Will be removed in next major version')
  StopTunnelResponse copyWith(void Function(StopTunnelResponse) updates) =>
      super.copyWith((message) => updates(message as StopTunnelResponse))
          as StopTunnelResponse;

  $pb.BuilderInfo get info_ => _i;

  @$core.pragma('dart2js:noInline')
  static StopTunnelResponse create() => StopTunnelResponse._();
  StopTunnelResponse createEmptyInstance() => create();
  static $pb.PbList<StopTunnelResponse> createRepeated() =>
      $pb.PbList<StopTunnelResponse>();
  @$core.pragma('dart2js:noInline')
  static StopTunnelResponse getDefault() => _defaultInstance ??=
      $pb.GeneratedMessage.$_defaultFor<StopTunnelResponse>(create);
  static StopTunnelResponse? _defaultInstance;

  @$pb.TagNumber(1)
  HostCommandReceipt get command => $_getN(0);
  @$pb.TagNumber(1)
  set command(HostCommandReceipt v) {
    $_setField(1, v);
  }

  @$pb.TagNumber(1)
  $core.bool hasCommand() => $_has(0);
  @$pb.TagNumber(1)
  void clearCommand() => $_clearField(1);
  @$pb.TagNumber(1)
  HostCommandReceipt ensureCommand() => $_ensure(0);

  @$pb.TagNumber(2)
  TunnelStatusResponse get tunnel => $_getN(1);
  @$pb.TagNumber(2)
  set tunnel(TunnelStatusResponse v) {
    $_setField(2, v);
  }

  @$pb.TagNumber(2)
  $core.bool hasTunnel() => $_has(1);
  @$pb.TagNumber(2)
  void clearTunnel() => $_clearField(2);
  @$pb.TagNumber(2)
  TunnelStatusResponse ensureTunnel() => $_ensure(1);
}

class RecoverTunnelSessionRequest extends $pb.GeneratedMessage {
  factory RecoverTunnelSessionRequest({
    CorruptTunnelSnapshot? expectedCorruptSnapshot,
  }) {
    final $result = create();
    if (expectedCorruptSnapshot != null) {
      $result.expectedCorruptSnapshot = expectedCorruptSnapshot;
    }
    return $result;
  }
  RecoverTunnelSessionRequest._() : super();
  factory RecoverTunnelSessionRequest.fromBuffer($core.List<$core.int> i,
          [$pb.ExtensionRegistry r = $pb.ExtensionRegistry.EMPTY]) =>
      create()..mergeFromBuffer(i, r);
  factory RecoverTunnelSessionRequest.fromJson($core.String i,
          [$pb.ExtensionRegistry r = $pb.ExtensionRegistry.EMPTY]) =>
      create()..mergeFromJson(i, r);

  static final $pb.BuilderInfo _i = $pb.BuilderInfo(
      _omitMessageNames ? '' : 'RecoverTunnelSessionRequest',
      package: const $pb.PackageName(_omitMessageNames ? '' : 'netpilot.v1'),
      createEmptyInstance: create)
    ..aOM<CorruptTunnelSnapshot>(
        1, _omitFieldNames ? '' : 'expectedCorruptSnapshot',
        subBuilder: CorruptTunnelSnapshot.create)
    ..hasRequiredFields = false;

  @$core.Deprecated('Using this can add significant overhead to your binary. '
      'Use [GeneratedMessageGenericExtensions.deepCopy] instead. '
      'Will be removed in next major version')
  RecoverTunnelSessionRequest clone() =>
      RecoverTunnelSessionRequest()..mergeFromMessage(this);
  @$core.Deprecated('Using this can add significant overhead to your binary. '
      'Use [GeneratedMessageGenericExtensions.rebuild] instead. '
      'Will be removed in next major version')
  RecoverTunnelSessionRequest copyWith(
          void Function(RecoverTunnelSessionRequest) updates) =>
      super.copyWith(
              (message) => updates(message as RecoverTunnelSessionRequest))
          as RecoverTunnelSessionRequest;

  $pb.BuilderInfo get info_ => _i;

  @$core.pragma('dart2js:noInline')
  static RecoverTunnelSessionRequest create() =>
      RecoverTunnelSessionRequest._();
  RecoverTunnelSessionRequest createEmptyInstance() => create();
  static $pb.PbList<RecoverTunnelSessionRequest> createRepeated() =>
      $pb.PbList<RecoverTunnelSessionRequest>();
  @$core.pragma('dart2js:noInline')
  static RecoverTunnelSessionRequest getDefault() => _defaultInstance ??=
      $pb.GeneratedMessage.$_defaultFor<RecoverTunnelSessionRequest>(create);
  static RecoverTunnelSessionRequest? _defaultInstance;

  @$pb.TagNumber(1)
  CorruptTunnelSnapshot get expectedCorruptSnapshot => $_getN(0);
  @$pb.TagNumber(1)
  set expectedCorruptSnapshot(CorruptTunnelSnapshot v) {
    $_setField(1, v);
  }

  @$pb.TagNumber(1)
  $core.bool hasExpectedCorruptSnapshot() => $_has(0);
  @$pb.TagNumber(1)
  void clearExpectedCorruptSnapshot() => $_clearField(1);
  @$pb.TagNumber(1)
  CorruptTunnelSnapshot ensureExpectedCorruptSnapshot() => $_ensure(0);
}

class TunnelSessionRecoveryEvidence extends $pb.GeneratedMessage {
  factory TunnelSessionRecoveryEvidence({
    $core.String? evidenceId,
    CorruptTunnelSnapshot? snapshot,
  }) {
    final $result = create();
    if (evidenceId != null) {
      $result.evidenceId = evidenceId;
    }
    if (snapshot != null) {
      $result.snapshot = snapshot;
    }
    return $result;
  }
  TunnelSessionRecoveryEvidence._() : super();
  factory TunnelSessionRecoveryEvidence.fromBuffer($core.List<$core.int> i,
          [$pb.ExtensionRegistry r = $pb.ExtensionRegistry.EMPTY]) =>
      create()..mergeFromBuffer(i, r);
  factory TunnelSessionRecoveryEvidence.fromJson($core.String i,
          [$pb.ExtensionRegistry r = $pb.ExtensionRegistry.EMPTY]) =>
      create()..mergeFromJson(i, r);

  static final $pb.BuilderInfo _i = $pb.BuilderInfo(
      _omitMessageNames ? '' : 'TunnelSessionRecoveryEvidence',
      package: const $pb.PackageName(_omitMessageNames ? '' : 'netpilot.v1'),
      createEmptyInstance: create)
    ..aOS(1, _omitFieldNames ? '' : 'evidenceId')
    ..aOM<CorruptTunnelSnapshot>(2, _omitFieldNames ? '' : 'snapshot',
        subBuilder: CorruptTunnelSnapshot.create)
    ..hasRequiredFields = false;

  @$core.Deprecated('Using this can add significant overhead to your binary. '
      'Use [GeneratedMessageGenericExtensions.deepCopy] instead. '
      'Will be removed in next major version')
  TunnelSessionRecoveryEvidence clone() =>
      TunnelSessionRecoveryEvidence()..mergeFromMessage(this);
  @$core.Deprecated('Using this can add significant overhead to your binary. '
      'Use [GeneratedMessageGenericExtensions.rebuild] instead. '
      'Will be removed in next major version')
  TunnelSessionRecoveryEvidence copyWith(
          void Function(TunnelSessionRecoveryEvidence) updates) =>
      super.copyWith(
              (message) => updates(message as TunnelSessionRecoveryEvidence))
          as TunnelSessionRecoveryEvidence;

  $pb.BuilderInfo get info_ => _i;

  @$core.pragma('dart2js:noInline')
  static TunnelSessionRecoveryEvidence create() =>
      TunnelSessionRecoveryEvidence._();
  TunnelSessionRecoveryEvidence createEmptyInstance() => create();
  static $pb.PbList<TunnelSessionRecoveryEvidence> createRepeated() =>
      $pb.PbList<TunnelSessionRecoveryEvidence>();
  @$core.pragma('dart2js:noInline')
  static TunnelSessionRecoveryEvidence getDefault() => _defaultInstance ??=
      $pb.GeneratedMessage.$_defaultFor<TunnelSessionRecoveryEvidence>(create);
  static TunnelSessionRecoveryEvidence? _defaultInstance;

  @$pb.TagNumber(1)
  $core.String get evidenceId => $_getSZ(0);
  @$pb.TagNumber(1)
  set evidenceId($core.String v) {
    $_setString(0, v);
  }

  @$pb.TagNumber(1)
  $core.bool hasEvidenceId() => $_has(0);
  @$pb.TagNumber(1)
  void clearEvidenceId() => $_clearField(1);

  @$pb.TagNumber(2)
  CorruptTunnelSnapshot get snapshot => $_getN(1);
  @$pb.TagNumber(2)
  set snapshot(CorruptTunnelSnapshot v) {
    $_setField(2, v);
  }

  @$pb.TagNumber(2)
  $core.bool hasSnapshot() => $_has(1);
  @$pb.TagNumber(2)
  void clearSnapshot() => $_clearField(2);
  @$pb.TagNumber(2)
  CorruptTunnelSnapshot ensureSnapshot() => $_ensure(1);
}

class RecoverTunnelSessionResponse extends $pb.GeneratedMessage {
  factory RecoverTunnelSessionResponse({
    HostCommandReceipt? command,
    TunnelStatusResponse? tunnel,
    TunnelSessionRecoveryEvidence? evidence,
  }) {
    final $result = create();
    if (command != null) {
      $result.command = command;
    }
    if (tunnel != null) {
      $result.tunnel = tunnel;
    }
    if (evidence != null) {
      $result.evidence = evidence;
    }
    return $result;
  }
  RecoverTunnelSessionResponse._() : super();
  factory RecoverTunnelSessionResponse.fromBuffer($core.List<$core.int> i,
          [$pb.ExtensionRegistry r = $pb.ExtensionRegistry.EMPTY]) =>
      create()..mergeFromBuffer(i, r);
  factory RecoverTunnelSessionResponse.fromJson($core.String i,
          [$pb.ExtensionRegistry r = $pb.ExtensionRegistry.EMPTY]) =>
      create()..mergeFromJson(i, r);

  static final $pb.BuilderInfo _i = $pb.BuilderInfo(
      _omitMessageNames ? '' : 'RecoverTunnelSessionResponse',
      package: const $pb.PackageName(_omitMessageNames ? '' : 'netpilot.v1'),
      createEmptyInstance: create)
    ..aOM<HostCommandReceipt>(1, _omitFieldNames ? '' : 'command',
        subBuilder: HostCommandReceipt.create)
    ..aOM<TunnelStatusResponse>(2, _omitFieldNames ? '' : 'tunnel',
        subBuilder: TunnelStatusResponse.create)
    ..aOM<TunnelSessionRecoveryEvidence>(3, _omitFieldNames ? '' : 'evidence',
        subBuilder: TunnelSessionRecoveryEvidence.create)
    ..hasRequiredFields = false;

  @$core.Deprecated('Using this can add significant overhead to your binary. '
      'Use [GeneratedMessageGenericExtensions.deepCopy] instead. '
      'Will be removed in next major version')
  RecoverTunnelSessionResponse clone() =>
      RecoverTunnelSessionResponse()..mergeFromMessage(this);
  @$core.Deprecated('Using this can add significant overhead to your binary. '
      'Use [GeneratedMessageGenericExtensions.rebuild] instead. '
      'Will be removed in next major version')
  RecoverTunnelSessionResponse copyWith(
          void Function(RecoverTunnelSessionResponse) updates) =>
      super.copyWith(
              (message) => updates(message as RecoverTunnelSessionResponse))
          as RecoverTunnelSessionResponse;

  $pb.BuilderInfo get info_ => _i;

  @$core.pragma('dart2js:noInline')
  static RecoverTunnelSessionResponse create() =>
      RecoverTunnelSessionResponse._();
  RecoverTunnelSessionResponse createEmptyInstance() => create();
  static $pb.PbList<RecoverTunnelSessionResponse> createRepeated() =>
      $pb.PbList<RecoverTunnelSessionResponse>();
  @$core.pragma('dart2js:noInline')
  static RecoverTunnelSessionResponse getDefault() => _defaultInstance ??=
      $pb.GeneratedMessage.$_defaultFor<RecoverTunnelSessionResponse>(create);
  static RecoverTunnelSessionResponse? _defaultInstance;

  @$pb.TagNumber(1)
  HostCommandReceipt get command => $_getN(0);
  @$pb.TagNumber(1)
  set command(HostCommandReceipt v) {
    $_setField(1, v);
  }

  @$pb.TagNumber(1)
  $core.bool hasCommand() => $_has(0);
  @$pb.TagNumber(1)
  void clearCommand() => $_clearField(1);
  @$pb.TagNumber(1)
  HostCommandReceipt ensureCommand() => $_ensure(0);

  @$pb.TagNumber(2)
  TunnelStatusResponse get tunnel => $_getN(1);
  @$pb.TagNumber(2)
  set tunnel(TunnelStatusResponse v) {
    $_setField(2, v);
  }

  @$pb.TagNumber(2)
  $core.bool hasTunnel() => $_has(1);
  @$pb.TagNumber(2)
  void clearTunnel() => $_clearField(2);
  @$pb.TagNumber(2)
  TunnelStatusResponse ensureTunnel() => $_ensure(1);

  @$pb.TagNumber(3)
  TunnelSessionRecoveryEvidence get evidence => $_getN(2);
  @$pb.TagNumber(3)
  set evidence(TunnelSessionRecoveryEvidence v) {
    $_setField(3, v);
  }

  @$pb.TagNumber(3)
  $core.bool hasEvidence() => $_has(2);
  @$pb.TagNumber(3)
  void clearEvidence() => $_clearField(3);
  @$pb.TagNumber(3)
  TunnelSessionRecoveryEvidence ensureEvidence() => $_ensure(2);
}

class QueryHostCommandRequest extends $pb.GeneratedMessage {
  factory QueryHostCommandRequest({
    $0.MutationRef? ref,
  }) {
    final $result = create();
    if (ref != null) {
      $result.ref = ref;
    }
    return $result;
  }
  QueryHostCommandRequest._() : super();
  factory QueryHostCommandRequest.fromBuffer($core.List<$core.int> i,
          [$pb.ExtensionRegistry r = $pb.ExtensionRegistry.EMPTY]) =>
      create()..mergeFromBuffer(i, r);
  factory QueryHostCommandRequest.fromJson($core.String i,
          [$pb.ExtensionRegistry r = $pb.ExtensionRegistry.EMPTY]) =>
      create()..mergeFromJson(i, r);

  static final $pb.BuilderInfo _i = $pb.BuilderInfo(
      _omitMessageNames ? '' : 'QueryHostCommandRequest',
      package: const $pb.PackageName(_omitMessageNames ? '' : 'netpilot.v1'),
      createEmptyInstance: create)
    ..aOM<$0.MutationRef>(1, _omitFieldNames ? '' : 'ref',
        subBuilder: $0.MutationRef.create)
    ..hasRequiredFields = false;

  @$core.Deprecated('Using this can add significant overhead to your binary. '
      'Use [GeneratedMessageGenericExtensions.deepCopy] instead. '
      'Will be removed in next major version')
  QueryHostCommandRequest clone() =>
      QueryHostCommandRequest()..mergeFromMessage(this);
  @$core.Deprecated('Using this can add significant overhead to your binary. '
      'Use [GeneratedMessageGenericExtensions.rebuild] instead. '
      'Will be removed in next major version')
  QueryHostCommandRequest copyWith(
          void Function(QueryHostCommandRequest) updates) =>
      super.copyWith((message) => updates(message as QueryHostCommandRequest))
          as QueryHostCommandRequest;

  $pb.BuilderInfo get info_ => _i;

  @$core.pragma('dart2js:noInline')
  static QueryHostCommandRequest create() => QueryHostCommandRequest._();
  QueryHostCommandRequest createEmptyInstance() => create();
  static $pb.PbList<QueryHostCommandRequest> createRepeated() =>
      $pb.PbList<QueryHostCommandRequest>();
  @$core.pragma('dart2js:noInline')
  static QueryHostCommandRequest getDefault() => _defaultInstance ??=
      $pb.GeneratedMessage.$_defaultFor<QueryHostCommandRequest>(create);
  static QueryHostCommandRequest? _defaultInstance;

  @$pb.TagNumber(1)
  $0.MutationRef get ref => $_getN(0);
  @$pb.TagNumber(1)
  set ref($0.MutationRef v) {
    $_setField(1, v);
  }

  @$pb.TagNumber(1)
  $core.bool hasRef() => $_has(0);
  @$pb.TagNumber(1)
  void clearRef() => $_clearField(1);
  @$pb.TagNumber(1)
  $0.MutationRef ensureRef() => $_ensure(0);
}

class QueryHostCommandResponse extends $pb.GeneratedMessage {
  factory QueryHostCommandResponse({
    HostCommandReceipt? command,
  }) {
    final $result = create();
    if (command != null) {
      $result.command = command;
    }
    return $result;
  }
  QueryHostCommandResponse._() : super();
  factory QueryHostCommandResponse.fromBuffer($core.List<$core.int> i,
          [$pb.ExtensionRegistry r = $pb.ExtensionRegistry.EMPTY]) =>
      create()..mergeFromBuffer(i, r);
  factory QueryHostCommandResponse.fromJson($core.String i,
          [$pb.ExtensionRegistry r = $pb.ExtensionRegistry.EMPTY]) =>
      create()..mergeFromJson(i, r);

  static final $pb.BuilderInfo _i = $pb.BuilderInfo(
      _omitMessageNames ? '' : 'QueryHostCommandResponse',
      package: const $pb.PackageName(_omitMessageNames ? '' : 'netpilot.v1'),
      createEmptyInstance: create)
    ..aOM<HostCommandReceipt>(1, _omitFieldNames ? '' : 'command',
        subBuilder: HostCommandReceipt.create)
    ..hasRequiredFields = false;

  @$core.Deprecated('Using this can add significant overhead to your binary. '
      'Use [GeneratedMessageGenericExtensions.deepCopy] instead. '
      'Will be removed in next major version')
  QueryHostCommandResponse clone() =>
      QueryHostCommandResponse()..mergeFromMessage(this);
  @$core.Deprecated('Using this can add significant overhead to your binary. '
      'Use [GeneratedMessageGenericExtensions.rebuild] instead. '
      'Will be removed in next major version')
  QueryHostCommandResponse copyWith(
          void Function(QueryHostCommandResponse) updates) =>
      super.copyWith((message) => updates(message as QueryHostCommandResponse))
          as QueryHostCommandResponse;

  $pb.BuilderInfo get info_ => _i;

  @$core.pragma('dart2js:noInline')
  static QueryHostCommandResponse create() => QueryHostCommandResponse._();
  QueryHostCommandResponse createEmptyInstance() => create();
  static $pb.PbList<QueryHostCommandResponse> createRepeated() =>
      $pb.PbList<QueryHostCommandResponse>();
  @$core.pragma('dart2js:noInline')
  static QueryHostCommandResponse getDefault() => _defaultInstance ??=
      $pb.GeneratedMessage.$_defaultFor<QueryHostCommandResponse>(create);
  static QueryHostCommandResponse? _defaultInstance;

  @$pb.TagNumber(1)
  HostCommandReceipt get command => $_getN(0);
  @$pb.TagNumber(1)
  set command(HostCommandReceipt v) {
    $_setField(1, v);
  }

  @$pb.TagNumber(1)
  $core.bool hasCommand() => $_has(0);
  @$pb.TagNumber(1)
  void clearCommand() => $_clearField(1);
  @$pb.TagNumber(1)
  HostCommandReceipt ensureCommand() => $_ensure(0);
}

class ListHostCommandsRequest extends $pb.GeneratedMessage {
  factory ListHostCommandsRequest({
    $core.Iterable<$0.MutationState>? states,
    $core.int? pageSize,
    $core.String? pageToken,
  }) {
    final $result = create();
    if (states != null) {
      $result.states.addAll(states);
    }
    if (pageSize != null) {
      $result.pageSize = pageSize;
    }
    if (pageToken != null) {
      $result.pageToken = pageToken;
    }
    return $result;
  }
  ListHostCommandsRequest._() : super();
  factory ListHostCommandsRequest.fromBuffer($core.List<$core.int> i,
          [$pb.ExtensionRegistry r = $pb.ExtensionRegistry.EMPTY]) =>
      create()..mergeFromBuffer(i, r);
  factory ListHostCommandsRequest.fromJson($core.String i,
          [$pb.ExtensionRegistry r = $pb.ExtensionRegistry.EMPTY]) =>
      create()..mergeFromJson(i, r);

  static final $pb.BuilderInfo _i = $pb.BuilderInfo(
      _omitMessageNames ? '' : 'ListHostCommandsRequest',
      package: const $pb.PackageName(_omitMessageNames ? '' : 'netpilot.v1'),
      createEmptyInstance: create)
    ..pc<$0.MutationState>(
        1, _omitFieldNames ? '' : 'states', $pb.PbFieldType.KE,
        valueOf: $0.MutationState.valueOf,
        enumValues: $0.MutationState.values,
        defaultEnumValue: $0.MutationState.MUTATION_STATE_UNSPECIFIED)
    ..a<$core.int>(2, _omitFieldNames ? '' : 'pageSize', $pb.PbFieldType.OU3)
    ..aOS(3, _omitFieldNames ? '' : 'pageToken')
    ..hasRequiredFields = false;

  @$core.Deprecated('Using this can add significant overhead to your binary. '
      'Use [GeneratedMessageGenericExtensions.deepCopy] instead. '
      'Will be removed in next major version')
  ListHostCommandsRequest clone() =>
      ListHostCommandsRequest()..mergeFromMessage(this);
  @$core.Deprecated('Using this can add significant overhead to your binary. '
      'Use [GeneratedMessageGenericExtensions.rebuild] instead. '
      'Will be removed in next major version')
  ListHostCommandsRequest copyWith(
          void Function(ListHostCommandsRequest) updates) =>
      super.copyWith((message) => updates(message as ListHostCommandsRequest))
          as ListHostCommandsRequest;

  $pb.BuilderInfo get info_ => _i;

  @$core.pragma('dart2js:noInline')
  static ListHostCommandsRequest create() => ListHostCommandsRequest._();
  ListHostCommandsRequest createEmptyInstance() => create();
  static $pb.PbList<ListHostCommandsRequest> createRepeated() =>
      $pb.PbList<ListHostCommandsRequest>();
  @$core.pragma('dart2js:noInline')
  static ListHostCommandsRequest getDefault() => _defaultInstance ??=
      $pb.GeneratedMessage.$_defaultFor<ListHostCommandsRequest>(create);
  static ListHostCommandsRequest? _defaultInstance;

  @$pb.TagNumber(1)
  $pb.PbList<$0.MutationState> get states => $_getList(0);

  @$pb.TagNumber(2)
  $core.int get pageSize => $_getIZ(1);
  @$pb.TagNumber(2)
  set pageSize($core.int v) {
    $_setUnsignedInt32(1, v);
  }

  @$pb.TagNumber(2)
  $core.bool hasPageSize() => $_has(1);
  @$pb.TagNumber(2)
  void clearPageSize() => $_clearField(2);

  @$pb.TagNumber(3)
  $core.String get pageToken => $_getSZ(2);
  @$pb.TagNumber(3)
  set pageToken($core.String v) {
    $_setString(2, v);
  }

  @$pb.TagNumber(3)
  $core.bool hasPageToken() => $_has(2);
  @$pb.TagNumber(3)
  void clearPageToken() => $_clearField(3);
}

class ListHostCommandsResponse extends $pb.GeneratedMessage {
  factory ListHostCommandsResponse({
    $core.Iterable<HostCommandReceipt>? commands,
    $core.String? nextPageToken,
    $fixnum.Int64? dedupeFloorUnixMs,
    HostStateVersion? snapshotVersion,
    $fixnum.Int64? snapshotUnixMs,
  }) {
    final $result = create();
    if (commands != null) {
      $result.commands.addAll(commands);
    }
    if (nextPageToken != null) {
      $result.nextPageToken = nextPageToken;
    }
    if (dedupeFloorUnixMs != null) {
      $result.dedupeFloorUnixMs = dedupeFloorUnixMs;
    }
    if (snapshotVersion != null) {
      $result.snapshotVersion = snapshotVersion;
    }
    if (snapshotUnixMs != null) {
      $result.snapshotUnixMs = snapshotUnixMs;
    }
    return $result;
  }
  ListHostCommandsResponse._() : super();
  factory ListHostCommandsResponse.fromBuffer($core.List<$core.int> i,
          [$pb.ExtensionRegistry r = $pb.ExtensionRegistry.EMPTY]) =>
      create()..mergeFromBuffer(i, r);
  factory ListHostCommandsResponse.fromJson($core.String i,
          [$pb.ExtensionRegistry r = $pb.ExtensionRegistry.EMPTY]) =>
      create()..mergeFromJson(i, r);

  static final $pb.BuilderInfo _i = $pb.BuilderInfo(
      _omitMessageNames ? '' : 'ListHostCommandsResponse',
      package: const $pb.PackageName(_omitMessageNames ? '' : 'netpilot.v1'),
      createEmptyInstance: create)
    ..pc<HostCommandReceipt>(
        1, _omitFieldNames ? '' : 'commands', $pb.PbFieldType.PM,
        subBuilder: HostCommandReceipt.create)
    ..aOS(2, _omitFieldNames ? '' : 'nextPageToken')
    ..aInt64(3, _omitFieldNames ? '' : 'dedupeFloorUnixMs')
    ..aOM<HostStateVersion>(4, _omitFieldNames ? '' : 'snapshotVersion',
        subBuilder: HostStateVersion.create)
    ..aInt64(5, _omitFieldNames ? '' : 'snapshotUnixMs')
    ..hasRequiredFields = false;

  @$core.Deprecated('Using this can add significant overhead to your binary. '
      'Use [GeneratedMessageGenericExtensions.deepCopy] instead. '
      'Will be removed in next major version')
  ListHostCommandsResponse clone() =>
      ListHostCommandsResponse()..mergeFromMessage(this);
  @$core.Deprecated('Using this can add significant overhead to your binary. '
      'Use [GeneratedMessageGenericExtensions.rebuild] instead. '
      'Will be removed in next major version')
  ListHostCommandsResponse copyWith(
          void Function(ListHostCommandsResponse) updates) =>
      super.copyWith((message) => updates(message as ListHostCommandsResponse))
          as ListHostCommandsResponse;

  $pb.BuilderInfo get info_ => _i;

  @$core.pragma('dart2js:noInline')
  static ListHostCommandsResponse create() => ListHostCommandsResponse._();
  ListHostCommandsResponse createEmptyInstance() => create();
  static $pb.PbList<ListHostCommandsResponse> createRepeated() =>
      $pb.PbList<ListHostCommandsResponse>();
  @$core.pragma('dart2js:noInline')
  static ListHostCommandsResponse getDefault() => _defaultInstance ??=
      $pb.GeneratedMessage.$_defaultFor<ListHostCommandsResponse>(create);
  static ListHostCommandsResponse? _defaultInstance;

  @$pb.TagNumber(1)
  $pb.PbList<HostCommandReceipt> get commands => $_getList(0);

  @$pb.TagNumber(2)
  $core.String get nextPageToken => $_getSZ(1);
  @$pb.TagNumber(2)
  set nextPageToken($core.String v) {
    $_setString(1, v);
  }

  @$pb.TagNumber(2)
  $core.bool hasNextPageToken() => $_has(1);
  @$pb.TagNumber(2)
  void clearNextPageToken() => $_clearField(2);

  @$pb.TagNumber(3)
  $fixnum.Int64 get dedupeFloorUnixMs => $_getI64(2);
  @$pb.TagNumber(3)
  set dedupeFloorUnixMs($fixnum.Int64 v) {
    $_setInt64(2, v);
  }

  @$pb.TagNumber(3)
  $core.bool hasDedupeFloorUnixMs() => $_has(2);
  @$pb.TagNumber(3)
  void clearDedupeFloorUnixMs() => $_clearField(3);

  @$pb.TagNumber(4)
  HostStateVersion get snapshotVersion => $_getN(3);
  @$pb.TagNumber(4)
  set snapshotVersion(HostStateVersion v) {
    $_setField(4, v);
  }

  @$pb.TagNumber(4)
  $core.bool hasSnapshotVersion() => $_has(3);
  @$pb.TagNumber(4)
  void clearSnapshotVersion() => $_clearField(4);
  @$pb.TagNumber(4)
  HostStateVersion ensureSnapshotVersion() => $_ensure(3);

  /// Frozen wall-clock observation used for retention and stable pagination.
  /// Host command timestamps use a monotonic logical clock and may legitimately
  /// be greater than this value after multiple same-millisecond state changes.
  @$pb.TagNumber(5)
  $fixnum.Int64 get snapshotUnixMs => $_getI64(4);
  @$pb.TagNumber(5)
  set snapshotUnixMs($fixnum.Int64 v) {
    $_setInt64(4, v);
  }

  @$pb.TagNumber(5)
  $core.bool hasSnapshotUnixMs() => $_has(4);
  @$pb.TagNumber(5)
  void clearSnapshotUnixMs() => $_clearField(5);
}

class HostSnapshotRequest extends $pb.GeneratedMessage {
  factory HostSnapshotRequest() => create();
  HostSnapshotRequest._() : super();
  factory HostSnapshotRequest.fromBuffer($core.List<$core.int> i,
          [$pb.ExtensionRegistry r = $pb.ExtensionRegistry.EMPTY]) =>
      create()..mergeFromBuffer(i, r);
  factory HostSnapshotRequest.fromJson($core.String i,
          [$pb.ExtensionRegistry r = $pb.ExtensionRegistry.EMPTY]) =>
      create()..mergeFromJson(i, r);

  static final $pb.BuilderInfo _i = $pb.BuilderInfo(
      _omitMessageNames ? '' : 'HostSnapshotRequest',
      package: const $pb.PackageName(_omitMessageNames ? '' : 'netpilot.v1'),
      createEmptyInstance: create)
    ..hasRequiredFields = false;

  @$core.Deprecated('Using this can add significant overhead to your binary. '
      'Use [GeneratedMessageGenericExtensions.deepCopy] instead. '
      'Will be removed in next major version')
  HostSnapshotRequest clone() => HostSnapshotRequest()..mergeFromMessage(this);
  @$core.Deprecated('Using this can add significant overhead to your binary. '
      'Use [GeneratedMessageGenericExtensions.rebuild] instead. '
      'Will be removed in next major version')
  HostSnapshotRequest copyWith(void Function(HostSnapshotRequest) updates) =>
      super.copyWith((message) => updates(message as HostSnapshotRequest))
          as HostSnapshotRequest;

  $pb.BuilderInfo get info_ => _i;

  @$core.pragma('dart2js:noInline')
  static HostSnapshotRequest create() => HostSnapshotRequest._();
  HostSnapshotRequest createEmptyInstance() => create();
  static $pb.PbList<HostSnapshotRequest> createRepeated() =>
      $pb.PbList<HostSnapshotRequest>();
  @$core.pragma('dart2js:noInline')
  static HostSnapshotRequest getDefault() => _defaultInstance ??=
      $pb.GeneratedMessage.$_defaultFor<HostSnapshotRequest>(create);
  static HostSnapshotRequest? _defaultInstance;
}

/// HostDurableSnapshot is one all-or-nothing read of the Android platform
/// authority. Every nested Host version must equal host_state_version. The
/// command inventory contains only non-terminal public commands, is sorted by
/// created time descending and logical ID ascending, and is never truncated.
class HostDurableSnapshot extends $pb.GeneratedMessage {
  factory HostDurableSnapshot({
    HostStateVersion? hostStateVersion,
    UiPreferences? preferences,
    TunnelLifecycleSnapshot? tunnelLifecycle,
    $core.Iterable<HostCommandReceipt>? nonterminalPublicCommands,
    $fixnum.Int64? dedupeFloorUnixMs,
    $fixnum.Int64? capturedUnixMs,
  }) {
    final $result = create();
    if (hostStateVersion != null) {
      $result.hostStateVersion = hostStateVersion;
    }
    if (preferences != null) {
      $result.preferences = preferences;
    }
    if (tunnelLifecycle != null) {
      $result.tunnelLifecycle = tunnelLifecycle;
    }
    if (nonterminalPublicCommands != null) {
      $result.nonterminalPublicCommands.addAll(nonterminalPublicCommands);
    }
    if (dedupeFloorUnixMs != null) {
      $result.dedupeFloorUnixMs = dedupeFloorUnixMs;
    }
    if (capturedUnixMs != null) {
      $result.capturedUnixMs = capturedUnixMs;
    }
    return $result;
  }
  HostDurableSnapshot._() : super();
  factory HostDurableSnapshot.fromBuffer($core.List<$core.int> i,
          [$pb.ExtensionRegistry r = $pb.ExtensionRegistry.EMPTY]) =>
      create()..mergeFromBuffer(i, r);
  factory HostDurableSnapshot.fromJson($core.String i,
          [$pb.ExtensionRegistry r = $pb.ExtensionRegistry.EMPTY]) =>
      create()..mergeFromJson(i, r);

  static final $pb.BuilderInfo _i = $pb.BuilderInfo(
      _omitMessageNames ? '' : 'HostDurableSnapshot',
      package: const $pb.PackageName(_omitMessageNames ? '' : 'netpilot.v1'),
      createEmptyInstance: create)
    ..aOM<HostStateVersion>(1, _omitFieldNames ? '' : 'hostStateVersion',
        subBuilder: HostStateVersion.create)
    ..aOM<UiPreferences>(2, _omitFieldNames ? '' : 'preferences',
        subBuilder: UiPreferences.create)
    ..aOM<TunnelLifecycleSnapshot>(3, _omitFieldNames ? '' : 'tunnelLifecycle',
        subBuilder: TunnelLifecycleSnapshot.create)
    ..pc<HostCommandReceipt>(4,
        _omitFieldNames ? '' : 'nonterminalPublicCommands', $pb.PbFieldType.PM,
        subBuilder: HostCommandReceipt.create)
    ..aInt64(5, _omitFieldNames ? '' : 'dedupeFloorUnixMs')
    ..aInt64(6, _omitFieldNames ? '' : 'capturedUnixMs')
    ..hasRequiredFields = false;

  @$core.Deprecated('Using this can add significant overhead to your binary. '
      'Use [GeneratedMessageGenericExtensions.deepCopy] instead. '
      'Will be removed in next major version')
  HostDurableSnapshot clone() => HostDurableSnapshot()..mergeFromMessage(this);
  @$core.Deprecated('Using this can add significant overhead to your binary. '
      'Use [GeneratedMessageGenericExtensions.rebuild] instead. '
      'Will be removed in next major version')
  HostDurableSnapshot copyWith(void Function(HostDurableSnapshot) updates) =>
      super.copyWith((message) => updates(message as HostDurableSnapshot))
          as HostDurableSnapshot;

  $pb.BuilderInfo get info_ => _i;

  @$core.pragma('dart2js:noInline')
  static HostDurableSnapshot create() => HostDurableSnapshot._();
  HostDurableSnapshot createEmptyInstance() => create();
  static $pb.PbList<HostDurableSnapshot> createRepeated() =>
      $pb.PbList<HostDurableSnapshot>();
  @$core.pragma('dart2js:noInline')
  static HostDurableSnapshot getDefault() => _defaultInstance ??=
      $pb.GeneratedMessage.$_defaultFor<HostDurableSnapshot>(create);
  static HostDurableSnapshot? _defaultInstance;

  @$pb.TagNumber(1)
  HostStateVersion get hostStateVersion => $_getN(0);
  @$pb.TagNumber(1)
  set hostStateVersion(HostStateVersion v) {
    $_setField(1, v);
  }

  @$pb.TagNumber(1)
  $core.bool hasHostStateVersion() => $_has(0);
  @$pb.TagNumber(1)
  void clearHostStateVersion() => $_clearField(1);
  @$pb.TagNumber(1)
  HostStateVersion ensureHostStateVersion() => $_ensure(0);

  @$pb.TagNumber(2)
  UiPreferences get preferences => $_getN(1);
  @$pb.TagNumber(2)
  set preferences(UiPreferences v) {
    $_setField(2, v);
  }

  @$pb.TagNumber(2)
  $core.bool hasPreferences() => $_has(1);
  @$pb.TagNumber(2)
  void clearPreferences() => $_clearField(2);
  @$pb.TagNumber(2)
  UiPreferences ensurePreferences() => $_ensure(1);

  @$pb.TagNumber(3)
  TunnelLifecycleSnapshot get tunnelLifecycle => $_getN(2);
  @$pb.TagNumber(3)
  set tunnelLifecycle(TunnelLifecycleSnapshot v) {
    $_setField(3, v);
  }

  @$pb.TagNumber(3)
  $core.bool hasTunnelLifecycle() => $_has(2);
  @$pb.TagNumber(3)
  void clearTunnelLifecycle() => $_clearField(3);
  @$pb.TagNumber(3)
  TunnelLifecycleSnapshot ensureTunnelLifecycle() => $_ensure(2);

  @$pb.TagNumber(4)
  $pb.PbList<HostCommandReceipt> get nonterminalPublicCommands => $_getList(3);

  @$pb.TagNumber(5)
  $fixnum.Int64 get dedupeFloorUnixMs => $_getI64(4);
  @$pb.TagNumber(5)
  set dedupeFloorUnixMs($fixnum.Int64 v) {
    $_setInt64(4, v);
  }

  @$pb.TagNumber(5)
  $core.bool hasDedupeFloorUnixMs() => $_has(4);
  @$pb.TagNumber(5)
  void clearDedupeFloorUnixMs() => $_clearField(5);

  @$pb.TagNumber(6)
  $fixnum.Int64 get capturedUnixMs => $_getI64(5);
  @$pb.TagNumber(6)
  set capturedUnixMs($fixnum.Int64 v) {
    $_setInt64(5, v);
  }

  @$pb.TagNumber(6)
  $core.bool hasCapturedUnixMs() => $_has(5);
  @$pb.TagNumber(6)
  void clearCapturedUnixMs() => $_clearField(6);
}

/// runtime is sampled only after durable has been captured. It is volatile
/// observation evidence and deliberately carries no HostStateVersion.
class HostSnapshotResponse extends $pb.GeneratedMessage {
  factory HostSnapshotResponse({
    HostDurableSnapshot? durable,
    TunnelRuntimeSnapshot? runtime,
  }) {
    final $result = create();
    if (durable != null) {
      $result.durable = durable;
    }
    if (runtime != null) {
      $result.runtime = runtime;
    }
    return $result;
  }
  HostSnapshotResponse._() : super();
  factory HostSnapshotResponse.fromBuffer($core.List<$core.int> i,
          [$pb.ExtensionRegistry r = $pb.ExtensionRegistry.EMPTY]) =>
      create()..mergeFromBuffer(i, r);
  factory HostSnapshotResponse.fromJson($core.String i,
          [$pb.ExtensionRegistry r = $pb.ExtensionRegistry.EMPTY]) =>
      create()..mergeFromJson(i, r);

  static final $pb.BuilderInfo _i = $pb.BuilderInfo(
      _omitMessageNames ? '' : 'HostSnapshotResponse',
      package: const $pb.PackageName(_omitMessageNames ? '' : 'netpilot.v1'),
      createEmptyInstance: create)
    ..aOM<HostDurableSnapshot>(1, _omitFieldNames ? '' : 'durable',
        subBuilder: HostDurableSnapshot.create)
    ..aOM<TunnelRuntimeSnapshot>(2, _omitFieldNames ? '' : 'runtime',
        subBuilder: TunnelRuntimeSnapshot.create)
    ..hasRequiredFields = false;

  @$core.Deprecated('Using this can add significant overhead to your binary. '
      'Use [GeneratedMessageGenericExtensions.deepCopy] instead. '
      'Will be removed in next major version')
  HostSnapshotResponse clone() =>
      HostSnapshotResponse()..mergeFromMessage(this);
  @$core.Deprecated('Using this can add significant overhead to your binary. '
      'Use [GeneratedMessageGenericExtensions.rebuild] instead. '
      'Will be removed in next major version')
  HostSnapshotResponse copyWith(void Function(HostSnapshotResponse) updates) =>
      super.copyWith((message) => updates(message as HostSnapshotResponse))
          as HostSnapshotResponse;

  $pb.BuilderInfo get info_ => _i;

  @$core.pragma('dart2js:noInline')
  static HostSnapshotResponse create() => HostSnapshotResponse._();
  HostSnapshotResponse createEmptyInstance() => create();
  static $pb.PbList<HostSnapshotResponse> createRepeated() =>
      $pb.PbList<HostSnapshotResponse>();
  @$core.pragma('dart2js:noInline')
  static HostSnapshotResponse getDefault() => _defaultInstance ??=
      $pb.GeneratedMessage.$_defaultFor<HostSnapshotResponse>(create);
  static HostSnapshotResponse? _defaultInstance;

  @$pb.TagNumber(1)
  HostDurableSnapshot get durable => $_getN(0);
  @$pb.TagNumber(1)
  set durable(HostDurableSnapshot v) {
    $_setField(1, v);
  }

  @$pb.TagNumber(1)
  $core.bool hasDurable() => $_has(0);
  @$pb.TagNumber(1)
  void clearDurable() => $_clearField(1);
  @$pb.TagNumber(1)
  HostDurableSnapshot ensureDurable() => $_ensure(0);

  @$pb.TagNumber(2)
  TunnelRuntimeSnapshot get runtime => $_getN(1);
  @$pb.TagNumber(2)
  set runtime(TunnelRuntimeSnapshot v) {
    $_setField(2, v);
  }

  @$pb.TagNumber(2)
  $core.bool hasRuntime() => $_has(1);
  @$pb.TagNumber(2)
  void clearRuntime() => $_clearField(2);
  @$pb.TagNumber(2)
  TunnelRuntimeSnapshot ensureRuntime() => $_ensure(1);
}

class NotificationPermissionStatusRequest extends $pb.GeneratedMessage {
  factory NotificationPermissionStatusRequest() => create();
  NotificationPermissionStatusRequest._() : super();
  factory NotificationPermissionStatusRequest.fromBuffer(
          $core.List<$core.int> i,
          [$pb.ExtensionRegistry r = $pb.ExtensionRegistry.EMPTY]) =>
      create()..mergeFromBuffer(i, r);
  factory NotificationPermissionStatusRequest.fromJson($core.String i,
          [$pb.ExtensionRegistry r = $pb.ExtensionRegistry.EMPTY]) =>
      create()..mergeFromJson(i, r);

  static final $pb.BuilderInfo _i = $pb.BuilderInfo(
      _omitMessageNames ? '' : 'NotificationPermissionStatusRequest',
      package: const $pb.PackageName(_omitMessageNames ? '' : 'netpilot.v1'),
      createEmptyInstance: create)
    ..hasRequiredFields = false;

  @$core.Deprecated('Using this can add significant overhead to your binary. '
      'Use [GeneratedMessageGenericExtensions.deepCopy] instead. '
      'Will be removed in next major version')
  NotificationPermissionStatusRequest clone() =>
      NotificationPermissionStatusRequest()..mergeFromMessage(this);
  @$core.Deprecated('Using this can add significant overhead to your binary. '
      'Use [GeneratedMessageGenericExtensions.rebuild] instead. '
      'Will be removed in next major version')
  NotificationPermissionStatusRequest copyWith(
          void Function(NotificationPermissionStatusRequest) updates) =>
      super.copyWith((message) =>
              updates(message as NotificationPermissionStatusRequest))
          as NotificationPermissionStatusRequest;

  $pb.BuilderInfo get info_ => _i;

  @$core.pragma('dart2js:noInline')
  static NotificationPermissionStatusRequest create() =>
      NotificationPermissionStatusRequest._();
  NotificationPermissionStatusRequest createEmptyInstance() => create();
  static $pb.PbList<NotificationPermissionStatusRequest> createRepeated() =>
      $pb.PbList<NotificationPermissionStatusRequest>();
  @$core.pragma('dart2js:noInline')
  static NotificationPermissionStatusRequest getDefault() =>
      _defaultInstance ??= $pb.GeneratedMessage.$_defaultFor<
          NotificationPermissionStatusRequest>(create);
  static NotificationPermissionStatusRequest? _defaultInstance;
}

class NotificationPermissionStatusResponse extends $pb.GeneratedMessage {
  factory NotificationPermissionStatusResponse({
    $core.bool? granted,
    $core.bool? required,
    $core.bool? requested,
    $core.bool? permanentlyDenied,
  }) {
    final $result = create();
    if (granted != null) {
      $result.granted = granted;
    }
    if (required != null) {
      $result.required = required;
    }
    if (requested != null) {
      $result.requested = requested;
    }
    if (permanentlyDenied != null) {
      $result.permanentlyDenied = permanentlyDenied;
    }
    return $result;
  }
  NotificationPermissionStatusResponse._() : super();
  factory NotificationPermissionStatusResponse.fromBuffer(
          $core.List<$core.int> i,
          [$pb.ExtensionRegistry r = $pb.ExtensionRegistry.EMPTY]) =>
      create()..mergeFromBuffer(i, r);
  factory NotificationPermissionStatusResponse.fromJson($core.String i,
          [$pb.ExtensionRegistry r = $pb.ExtensionRegistry.EMPTY]) =>
      create()..mergeFromJson(i, r);

  static final $pb.BuilderInfo _i = $pb.BuilderInfo(
      _omitMessageNames ? '' : 'NotificationPermissionStatusResponse',
      package: const $pb.PackageName(_omitMessageNames ? '' : 'netpilot.v1'),
      createEmptyInstance: create)
    ..aOB(1, _omitFieldNames ? '' : 'granted')
    ..aOB(2, _omitFieldNames ? '' : 'required')
    ..aOB(3, _omitFieldNames ? '' : 'requested')
    ..aOB(4, _omitFieldNames ? '' : 'permanentlyDenied')
    ..hasRequiredFields = false;

  @$core.Deprecated('Using this can add significant overhead to your binary. '
      'Use [GeneratedMessageGenericExtensions.deepCopy] instead. '
      'Will be removed in next major version')
  NotificationPermissionStatusResponse clone() =>
      NotificationPermissionStatusResponse()..mergeFromMessage(this);
  @$core.Deprecated('Using this can add significant overhead to your binary. '
      'Use [GeneratedMessageGenericExtensions.rebuild] instead. '
      'Will be removed in next major version')
  NotificationPermissionStatusResponse copyWith(
          void Function(NotificationPermissionStatusResponse) updates) =>
      super.copyWith((message) =>
              updates(message as NotificationPermissionStatusResponse))
          as NotificationPermissionStatusResponse;

  $pb.BuilderInfo get info_ => _i;

  @$core.pragma('dart2js:noInline')
  static NotificationPermissionStatusResponse create() =>
      NotificationPermissionStatusResponse._();
  NotificationPermissionStatusResponse createEmptyInstance() => create();
  static $pb.PbList<NotificationPermissionStatusResponse> createRepeated() =>
      $pb.PbList<NotificationPermissionStatusResponse>();
  @$core.pragma('dart2js:noInline')
  static NotificationPermissionStatusResponse getDefault() =>
      _defaultInstance ??= $pb.GeneratedMessage.$_defaultFor<
          NotificationPermissionStatusResponse>(create);
  static NotificationPermissionStatusResponse? _defaultInstance;

  @$pb.TagNumber(1)
  $core.bool get granted => $_getBF(0);
  @$pb.TagNumber(1)
  set granted($core.bool v) {
    $_setBool(0, v);
  }

  @$pb.TagNumber(1)
  $core.bool hasGranted() => $_has(0);
  @$pb.TagNumber(1)
  void clearGranted() => $_clearField(1);

  @$pb.TagNumber(2)
  $core.bool get required => $_getBF(1);
  @$pb.TagNumber(2)
  set required($core.bool v) {
    $_setBool(1, v);
  }

  @$pb.TagNumber(2)
  $core.bool hasRequired() => $_has(1);
  @$pb.TagNumber(2)
  void clearRequired() => $_clearField(2);

  @$pb.TagNumber(3)
  $core.bool get requested => $_getBF(2);
  @$pb.TagNumber(3)
  set requested($core.bool v) {
    $_setBool(2, v);
  }

  @$pb.TagNumber(3)
  $core.bool hasRequested() => $_has(2);
  @$pb.TagNumber(3)
  void clearRequested() => $_clearField(3);

  @$pb.TagNumber(4)
  $core.bool get permanentlyDenied => $_getBF(3);
  @$pb.TagNumber(4)
  set permanentlyDenied($core.bool v) {
    $_setBool(3, v);
  }

  @$pb.TagNumber(4)
  $core.bool hasPermanentlyDenied() => $_has(3);
  @$pb.TagNumber(4)
  void clearPermanentlyDenied() => $_clearField(4);
}

/// ReportUiHeartbeatRequest preserves every field of the current Flutter
/// diagnostics heartbeat. session_id and sequence identify a totally ordered
/// stream. Every accepted request must have a sequence strictly greater than
/// the durable high-water mark; stale or post-end requests never mutate it.
class ReportUiHeartbeatRequest extends $pb.GeneratedMessage {
  factory ReportUiHeartbeatRequest({
    $core.String? sessionId,
    $fixnum.Int64? sequence,
    $fixnum.Int64? clientUnixMs,
    $core.int? tabIndex,
    $core.bool? busy,
    $core.String? busyPhase,
    $core.bool? runtimeRefreshInProgress,
    $core.bool? startupSelfTestInProgress,
    $core.bool? exportDiagnosticsInProgress,
    UiLifecycleState? lifecycle,
    TunnelLifecycleState? tunnelState,
    $fixnum.Int64? eventLoopLagMs,
    $fixnum.Int64? maxEventLoopLagMs,
    $fixnum.Int64? skippedCount,
    $fixnum.Int64? frameCount,
    $fixnum.Int64? frameSlowCount,
    $fixnum.Int64? frameFrozenCount,
    $fixnum.Int64? frameMaxBuildMs,
    $fixnum.Int64? frameMaxRasterMs,
    $fixnum.Int64? frameMaxTotalMs,
    $fixnum.Int64? frameLastSlowUnixMs,
    $fixnum.Int64? inputPointerDownCount,
    $fixnum.Int64? inputPointerUpCount,
    $fixnum.Int64? inputPointerCancelCount,
    $fixnum.Int64? inputLastPointerDownUnixMs,
    $fixnum.Int64? inputLastPointerUpUnixMs,
    $fixnum.Int64? inputLastPointerCancelUnixMs,
    $fixnum.Int64? inputLastPointerUnixMs,
    UiPointerEventKind? inputLastPointerKind,
    $core.String? reason,
  }) {
    final $result = create();
    if (sessionId != null) {
      $result.sessionId = sessionId;
    }
    if (sequence != null) {
      $result.sequence = sequence;
    }
    if (clientUnixMs != null) {
      $result.clientUnixMs = clientUnixMs;
    }
    if (tabIndex != null) {
      $result.tabIndex = tabIndex;
    }
    if (busy != null) {
      $result.busy = busy;
    }
    if (busyPhase != null) {
      $result.busyPhase = busyPhase;
    }
    if (runtimeRefreshInProgress != null) {
      $result.runtimeRefreshInProgress = runtimeRefreshInProgress;
    }
    if (startupSelfTestInProgress != null) {
      $result.startupSelfTestInProgress = startupSelfTestInProgress;
    }
    if (exportDiagnosticsInProgress != null) {
      $result.exportDiagnosticsInProgress = exportDiagnosticsInProgress;
    }
    if (lifecycle != null) {
      $result.lifecycle = lifecycle;
    }
    if (tunnelState != null) {
      $result.tunnelState = tunnelState;
    }
    if (eventLoopLagMs != null) {
      $result.eventLoopLagMs = eventLoopLagMs;
    }
    if (maxEventLoopLagMs != null) {
      $result.maxEventLoopLagMs = maxEventLoopLagMs;
    }
    if (skippedCount != null) {
      $result.skippedCount = skippedCount;
    }
    if (frameCount != null) {
      $result.frameCount = frameCount;
    }
    if (frameSlowCount != null) {
      $result.frameSlowCount = frameSlowCount;
    }
    if (frameFrozenCount != null) {
      $result.frameFrozenCount = frameFrozenCount;
    }
    if (frameMaxBuildMs != null) {
      $result.frameMaxBuildMs = frameMaxBuildMs;
    }
    if (frameMaxRasterMs != null) {
      $result.frameMaxRasterMs = frameMaxRasterMs;
    }
    if (frameMaxTotalMs != null) {
      $result.frameMaxTotalMs = frameMaxTotalMs;
    }
    if (frameLastSlowUnixMs != null) {
      $result.frameLastSlowUnixMs = frameLastSlowUnixMs;
    }
    if (inputPointerDownCount != null) {
      $result.inputPointerDownCount = inputPointerDownCount;
    }
    if (inputPointerUpCount != null) {
      $result.inputPointerUpCount = inputPointerUpCount;
    }
    if (inputPointerCancelCount != null) {
      $result.inputPointerCancelCount = inputPointerCancelCount;
    }
    if (inputLastPointerDownUnixMs != null) {
      $result.inputLastPointerDownUnixMs = inputLastPointerDownUnixMs;
    }
    if (inputLastPointerUpUnixMs != null) {
      $result.inputLastPointerUpUnixMs = inputLastPointerUpUnixMs;
    }
    if (inputLastPointerCancelUnixMs != null) {
      $result.inputLastPointerCancelUnixMs = inputLastPointerCancelUnixMs;
    }
    if (inputLastPointerUnixMs != null) {
      $result.inputLastPointerUnixMs = inputLastPointerUnixMs;
    }
    if (inputLastPointerKind != null) {
      $result.inputLastPointerKind = inputLastPointerKind;
    }
    if (reason != null) {
      $result.reason = reason;
    }
    return $result;
  }
  ReportUiHeartbeatRequest._() : super();
  factory ReportUiHeartbeatRequest.fromBuffer($core.List<$core.int> i,
          [$pb.ExtensionRegistry r = $pb.ExtensionRegistry.EMPTY]) =>
      create()..mergeFromBuffer(i, r);
  factory ReportUiHeartbeatRequest.fromJson($core.String i,
          [$pb.ExtensionRegistry r = $pb.ExtensionRegistry.EMPTY]) =>
      create()..mergeFromJson(i, r);

  static final $pb.BuilderInfo _i = $pb.BuilderInfo(
      _omitMessageNames ? '' : 'ReportUiHeartbeatRequest',
      package: const $pb.PackageName(_omitMessageNames ? '' : 'netpilot.v1'),
      createEmptyInstance: create)
    ..aOS(1, _omitFieldNames ? '' : 'sessionId')
    ..a<$fixnum.Int64>(
        2, _omitFieldNames ? '' : 'sequence', $pb.PbFieldType.OU6,
        defaultOrMaker: $fixnum.Int64.ZERO)
    ..aInt64(3, _omitFieldNames ? '' : 'clientUnixMs')
    ..a<$core.int>(4, _omitFieldNames ? '' : 'tabIndex', $pb.PbFieldType.O3)
    ..aOB(5, _omitFieldNames ? '' : 'busy')
    ..aOS(6, _omitFieldNames ? '' : 'busyPhase')
    ..aOB(7, _omitFieldNames ? '' : 'runtimeRefreshInProgress')
    ..aOB(8, _omitFieldNames ? '' : 'startupSelfTestInProgress')
    ..aOB(9, _omitFieldNames ? '' : 'exportDiagnosticsInProgress')
    ..e<UiLifecycleState>(
        10, _omitFieldNames ? '' : 'lifecycle', $pb.PbFieldType.OE,
        defaultOrMaker: UiLifecycleState.UI_LIFECYCLE_STATE_UNSPECIFIED,
        valueOf: UiLifecycleState.valueOf,
        enumValues: UiLifecycleState.values)
    ..e<TunnelLifecycleState>(
        11, _omitFieldNames ? '' : 'tunnelState', $pb.PbFieldType.OE,
        defaultOrMaker: TunnelLifecycleState.TUNNEL_LIFECYCLE_STATE_UNSPECIFIED,
        valueOf: TunnelLifecycleState.valueOf,
        enumValues: TunnelLifecycleState.values)
    ..a<$fixnum.Int64>(
        12, _omitFieldNames ? '' : 'eventLoopLagMs', $pb.PbFieldType.OU6,
        defaultOrMaker: $fixnum.Int64.ZERO)
    ..a<$fixnum.Int64>(
        13, _omitFieldNames ? '' : 'maxEventLoopLagMs', $pb.PbFieldType.OU6,
        defaultOrMaker: $fixnum.Int64.ZERO)
    ..a<$fixnum.Int64>(
        14, _omitFieldNames ? '' : 'skippedCount', $pb.PbFieldType.OU6,
        defaultOrMaker: $fixnum.Int64.ZERO)
    ..a<$fixnum.Int64>(
        15, _omitFieldNames ? '' : 'frameCount', $pb.PbFieldType.OU6,
        defaultOrMaker: $fixnum.Int64.ZERO)
    ..a<$fixnum.Int64>(
        16, _omitFieldNames ? '' : 'frameSlowCount', $pb.PbFieldType.OU6,
        defaultOrMaker: $fixnum.Int64.ZERO)
    ..a<$fixnum.Int64>(
        17, _omitFieldNames ? '' : 'frameFrozenCount', $pb.PbFieldType.OU6,
        defaultOrMaker: $fixnum.Int64.ZERO)
    ..a<$fixnum.Int64>(
        18, _omitFieldNames ? '' : 'frameMaxBuildMs', $pb.PbFieldType.OU6,
        defaultOrMaker: $fixnum.Int64.ZERO)
    ..a<$fixnum.Int64>(
        19, _omitFieldNames ? '' : 'frameMaxRasterMs', $pb.PbFieldType.OU6,
        defaultOrMaker: $fixnum.Int64.ZERO)
    ..a<$fixnum.Int64>(
        20, _omitFieldNames ? '' : 'frameMaxTotalMs', $pb.PbFieldType.OU6,
        defaultOrMaker: $fixnum.Int64.ZERO)
    ..aInt64(21, _omitFieldNames ? '' : 'frameLastSlowUnixMs')
    ..a<$fixnum.Int64>(
        22, _omitFieldNames ? '' : 'inputPointerDownCount', $pb.PbFieldType.OU6,
        defaultOrMaker: $fixnum.Int64.ZERO)
    ..a<$fixnum.Int64>(
        23, _omitFieldNames ? '' : 'inputPointerUpCount', $pb.PbFieldType.OU6,
        defaultOrMaker: $fixnum.Int64.ZERO)
    ..a<$fixnum.Int64>(24, _omitFieldNames ? '' : 'inputPointerCancelCount',
        $pb.PbFieldType.OU6,
        defaultOrMaker: $fixnum.Int64.ZERO)
    ..aInt64(25, _omitFieldNames ? '' : 'inputLastPointerDownUnixMs')
    ..aInt64(26, _omitFieldNames ? '' : 'inputLastPointerUpUnixMs')
    ..aInt64(27, _omitFieldNames ? '' : 'inputLastPointerCancelUnixMs')
    ..aInt64(28, _omitFieldNames ? '' : 'inputLastPointerUnixMs')
    ..e<UiPointerEventKind>(
        29, _omitFieldNames ? '' : 'inputLastPointerKind', $pb.PbFieldType.OE,
        defaultOrMaker: UiPointerEventKind.UI_POINTER_EVENT_KIND_UNSPECIFIED,
        valueOf: UiPointerEventKind.valueOf,
        enumValues: UiPointerEventKind.values)
    ..aOS(30, _omitFieldNames ? '' : 'reason')
    ..hasRequiredFields = false;

  @$core.Deprecated('Using this can add significant overhead to your binary. '
      'Use [GeneratedMessageGenericExtensions.deepCopy] instead. '
      'Will be removed in next major version')
  ReportUiHeartbeatRequest clone() =>
      ReportUiHeartbeatRequest()..mergeFromMessage(this);
  @$core.Deprecated('Using this can add significant overhead to your binary. '
      'Use [GeneratedMessageGenericExtensions.rebuild] instead. '
      'Will be removed in next major version')
  ReportUiHeartbeatRequest copyWith(
          void Function(ReportUiHeartbeatRequest) updates) =>
      super.copyWith((message) => updates(message as ReportUiHeartbeatRequest))
          as ReportUiHeartbeatRequest;

  $pb.BuilderInfo get info_ => _i;

  @$core.pragma('dart2js:noInline')
  static ReportUiHeartbeatRequest create() => ReportUiHeartbeatRequest._();
  ReportUiHeartbeatRequest createEmptyInstance() => create();
  static $pb.PbList<ReportUiHeartbeatRequest> createRepeated() =>
      $pb.PbList<ReportUiHeartbeatRequest>();
  @$core.pragma('dart2js:noInline')
  static ReportUiHeartbeatRequest getDefault() => _defaultInstance ??=
      $pb.GeneratedMessage.$_defaultFor<ReportUiHeartbeatRequest>(create);
  static ReportUiHeartbeatRequest? _defaultInstance;

  @$pb.TagNumber(1)
  $core.String get sessionId => $_getSZ(0);
  @$pb.TagNumber(1)
  set sessionId($core.String v) {
    $_setString(0, v);
  }

  @$pb.TagNumber(1)
  $core.bool hasSessionId() => $_has(0);
  @$pb.TagNumber(1)
  void clearSessionId() => $_clearField(1);

  @$pb.TagNumber(2)
  $fixnum.Int64 get sequence => $_getI64(1);
  @$pb.TagNumber(2)
  set sequence($fixnum.Int64 v) {
    $_setInt64(1, v);
  }

  @$pb.TagNumber(2)
  $core.bool hasSequence() => $_has(1);
  @$pb.TagNumber(2)
  void clearSequence() => $_clearField(2);

  @$pb.TagNumber(3)
  $fixnum.Int64 get clientUnixMs => $_getI64(2);
  @$pb.TagNumber(3)
  set clientUnixMs($fixnum.Int64 v) {
    $_setInt64(2, v);
  }

  @$pb.TagNumber(3)
  $core.bool hasClientUnixMs() => $_has(2);
  @$pb.TagNumber(3)
  void clearClientUnixMs() => $_clearField(3);

  @$pb.TagNumber(4)
  $core.int get tabIndex => $_getIZ(3);
  @$pb.TagNumber(4)
  set tabIndex($core.int v) {
    $_setSignedInt32(3, v);
  }

  @$pb.TagNumber(4)
  $core.bool hasTabIndex() => $_has(3);
  @$pb.TagNumber(4)
  void clearTabIndex() => $_clearField(4);

  @$pb.TagNumber(5)
  $core.bool get busy => $_getBF(4);
  @$pb.TagNumber(5)
  set busy($core.bool v) {
    $_setBool(4, v);
  }

  @$pb.TagNumber(5)
  $core.bool hasBusy() => $_has(4);
  @$pb.TagNumber(5)
  void clearBusy() => $_clearField(5);

  @$pb.TagNumber(6)
  $core.String get busyPhase => $_getSZ(5);
  @$pb.TagNumber(6)
  set busyPhase($core.String v) {
    $_setString(5, v);
  }

  @$pb.TagNumber(6)
  $core.bool hasBusyPhase() => $_has(5);
  @$pb.TagNumber(6)
  void clearBusyPhase() => $_clearField(6);

  @$pb.TagNumber(7)
  $core.bool get runtimeRefreshInProgress => $_getBF(6);
  @$pb.TagNumber(7)
  set runtimeRefreshInProgress($core.bool v) {
    $_setBool(6, v);
  }

  @$pb.TagNumber(7)
  $core.bool hasRuntimeRefreshInProgress() => $_has(6);
  @$pb.TagNumber(7)
  void clearRuntimeRefreshInProgress() => $_clearField(7);

  @$pb.TagNumber(8)
  $core.bool get startupSelfTestInProgress => $_getBF(7);
  @$pb.TagNumber(8)
  set startupSelfTestInProgress($core.bool v) {
    $_setBool(7, v);
  }

  @$pb.TagNumber(8)
  $core.bool hasStartupSelfTestInProgress() => $_has(7);
  @$pb.TagNumber(8)
  void clearStartupSelfTestInProgress() => $_clearField(8);

  @$pb.TagNumber(9)
  $core.bool get exportDiagnosticsInProgress => $_getBF(8);
  @$pb.TagNumber(9)
  set exportDiagnosticsInProgress($core.bool v) {
    $_setBool(8, v);
  }

  @$pb.TagNumber(9)
  $core.bool hasExportDiagnosticsInProgress() => $_has(8);
  @$pb.TagNumber(9)
  void clearExportDiagnosticsInProgress() => $_clearField(9);

  @$pb.TagNumber(10)
  UiLifecycleState get lifecycle => $_getN(9);
  @$pb.TagNumber(10)
  set lifecycle(UiLifecycleState v) {
    $_setField(10, v);
  }

  @$pb.TagNumber(10)
  $core.bool hasLifecycle() => $_has(9);
  @$pb.TagNumber(10)
  void clearLifecycle() => $_clearField(10);

  @$pb.TagNumber(11)
  TunnelLifecycleState get tunnelState => $_getN(10);
  @$pb.TagNumber(11)
  set tunnelState(TunnelLifecycleState v) {
    $_setField(11, v);
  }

  @$pb.TagNumber(11)
  $core.bool hasTunnelState() => $_has(10);
  @$pb.TagNumber(11)
  void clearTunnelState() => $_clearField(11);

  @$pb.TagNumber(12)
  $fixnum.Int64 get eventLoopLagMs => $_getI64(11);
  @$pb.TagNumber(12)
  set eventLoopLagMs($fixnum.Int64 v) {
    $_setInt64(11, v);
  }

  @$pb.TagNumber(12)
  $core.bool hasEventLoopLagMs() => $_has(11);
  @$pb.TagNumber(12)
  void clearEventLoopLagMs() => $_clearField(12);

  @$pb.TagNumber(13)
  $fixnum.Int64 get maxEventLoopLagMs => $_getI64(12);
  @$pb.TagNumber(13)
  set maxEventLoopLagMs($fixnum.Int64 v) {
    $_setInt64(12, v);
  }

  @$pb.TagNumber(13)
  $core.bool hasMaxEventLoopLagMs() => $_has(12);
  @$pb.TagNumber(13)
  void clearMaxEventLoopLagMs() => $_clearField(13);

  @$pb.TagNumber(14)
  $fixnum.Int64 get skippedCount => $_getI64(13);
  @$pb.TagNumber(14)
  set skippedCount($fixnum.Int64 v) {
    $_setInt64(13, v);
  }

  @$pb.TagNumber(14)
  $core.bool hasSkippedCount() => $_has(13);
  @$pb.TagNumber(14)
  void clearSkippedCount() => $_clearField(14);

  @$pb.TagNumber(15)
  $fixnum.Int64 get frameCount => $_getI64(14);
  @$pb.TagNumber(15)
  set frameCount($fixnum.Int64 v) {
    $_setInt64(14, v);
  }

  @$pb.TagNumber(15)
  $core.bool hasFrameCount() => $_has(14);
  @$pb.TagNumber(15)
  void clearFrameCount() => $_clearField(15);

  @$pb.TagNumber(16)
  $fixnum.Int64 get frameSlowCount => $_getI64(15);
  @$pb.TagNumber(16)
  set frameSlowCount($fixnum.Int64 v) {
    $_setInt64(15, v);
  }

  @$pb.TagNumber(16)
  $core.bool hasFrameSlowCount() => $_has(15);
  @$pb.TagNumber(16)
  void clearFrameSlowCount() => $_clearField(16);

  @$pb.TagNumber(17)
  $fixnum.Int64 get frameFrozenCount => $_getI64(16);
  @$pb.TagNumber(17)
  set frameFrozenCount($fixnum.Int64 v) {
    $_setInt64(16, v);
  }

  @$pb.TagNumber(17)
  $core.bool hasFrameFrozenCount() => $_has(16);
  @$pb.TagNumber(17)
  void clearFrameFrozenCount() => $_clearField(17);

  @$pb.TagNumber(18)
  $fixnum.Int64 get frameMaxBuildMs => $_getI64(17);
  @$pb.TagNumber(18)
  set frameMaxBuildMs($fixnum.Int64 v) {
    $_setInt64(17, v);
  }

  @$pb.TagNumber(18)
  $core.bool hasFrameMaxBuildMs() => $_has(17);
  @$pb.TagNumber(18)
  void clearFrameMaxBuildMs() => $_clearField(18);

  @$pb.TagNumber(19)
  $fixnum.Int64 get frameMaxRasterMs => $_getI64(18);
  @$pb.TagNumber(19)
  set frameMaxRasterMs($fixnum.Int64 v) {
    $_setInt64(18, v);
  }

  @$pb.TagNumber(19)
  $core.bool hasFrameMaxRasterMs() => $_has(18);
  @$pb.TagNumber(19)
  void clearFrameMaxRasterMs() => $_clearField(19);

  @$pb.TagNumber(20)
  $fixnum.Int64 get frameMaxTotalMs => $_getI64(19);
  @$pb.TagNumber(20)
  set frameMaxTotalMs($fixnum.Int64 v) {
    $_setInt64(19, v);
  }

  @$pb.TagNumber(20)
  $core.bool hasFrameMaxTotalMs() => $_has(19);
  @$pb.TagNumber(20)
  void clearFrameMaxTotalMs() => $_clearField(20);

  @$pb.TagNumber(21)
  $fixnum.Int64 get frameLastSlowUnixMs => $_getI64(20);
  @$pb.TagNumber(21)
  set frameLastSlowUnixMs($fixnum.Int64 v) {
    $_setInt64(20, v);
  }

  @$pb.TagNumber(21)
  $core.bool hasFrameLastSlowUnixMs() => $_has(20);
  @$pb.TagNumber(21)
  void clearFrameLastSlowUnixMs() => $_clearField(21);

  @$pb.TagNumber(22)
  $fixnum.Int64 get inputPointerDownCount => $_getI64(21);
  @$pb.TagNumber(22)
  set inputPointerDownCount($fixnum.Int64 v) {
    $_setInt64(21, v);
  }

  @$pb.TagNumber(22)
  $core.bool hasInputPointerDownCount() => $_has(21);
  @$pb.TagNumber(22)
  void clearInputPointerDownCount() => $_clearField(22);

  @$pb.TagNumber(23)
  $fixnum.Int64 get inputPointerUpCount => $_getI64(22);
  @$pb.TagNumber(23)
  set inputPointerUpCount($fixnum.Int64 v) {
    $_setInt64(22, v);
  }

  @$pb.TagNumber(23)
  $core.bool hasInputPointerUpCount() => $_has(22);
  @$pb.TagNumber(23)
  void clearInputPointerUpCount() => $_clearField(23);

  @$pb.TagNumber(24)
  $fixnum.Int64 get inputPointerCancelCount => $_getI64(23);
  @$pb.TagNumber(24)
  set inputPointerCancelCount($fixnum.Int64 v) {
    $_setInt64(23, v);
  }

  @$pb.TagNumber(24)
  $core.bool hasInputPointerCancelCount() => $_has(23);
  @$pb.TagNumber(24)
  void clearInputPointerCancelCount() => $_clearField(24);

  @$pb.TagNumber(25)
  $fixnum.Int64 get inputLastPointerDownUnixMs => $_getI64(24);
  @$pb.TagNumber(25)
  set inputLastPointerDownUnixMs($fixnum.Int64 v) {
    $_setInt64(24, v);
  }

  @$pb.TagNumber(25)
  $core.bool hasInputLastPointerDownUnixMs() => $_has(24);
  @$pb.TagNumber(25)
  void clearInputLastPointerDownUnixMs() => $_clearField(25);

  @$pb.TagNumber(26)
  $fixnum.Int64 get inputLastPointerUpUnixMs => $_getI64(25);
  @$pb.TagNumber(26)
  set inputLastPointerUpUnixMs($fixnum.Int64 v) {
    $_setInt64(25, v);
  }

  @$pb.TagNumber(26)
  $core.bool hasInputLastPointerUpUnixMs() => $_has(25);
  @$pb.TagNumber(26)
  void clearInputLastPointerUpUnixMs() => $_clearField(26);

  @$pb.TagNumber(27)
  $fixnum.Int64 get inputLastPointerCancelUnixMs => $_getI64(26);
  @$pb.TagNumber(27)
  set inputLastPointerCancelUnixMs($fixnum.Int64 v) {
    $_setInt64(26, v);
  }

  @$pb.TagNumber(27)
  $core.bool hasInputLastPointerCancelUnixMs() => $_has(26);
  @$pb.TagNumber(27)
  void clearInputLastPointerCancelUnixMs() => $_clearField(27);

  @$pb.TagNumber(28)
  $fixnum.Int64 get inputLastPointerUnixMs => $_getI64(27);
  @$pb.TagNumber(28)
  set inputLastPointerUnixMs($fixnum.Int64 v) {
    $_setInt64(27, v);
  }

  @$pb.TagNumber(28)
  $core.bool hasInputLastPointerUnixMs() => $_has(27);
  @$pb.TagNumber(28)
  void clearInputLastPointerUnixMs() => $_clearField(28);

  @$pb.TagNumber(29)
  UiPointerEventKind get inputLastPointerKind => $_getN(28);
  @$pb.TagNumber(29)
  set inputLastPointerKind(UiPointerEventKind v) {
    $_setField(29, v);
  }

  @$pb.TagNumber(29)
  $core.bool hasInputLastPointerKind() => $_has(28);
  @$pb.TagNumber(29)
  void clearInputLastPointerKind() => $_clearField(29);

  @$pb.TagNumber(30)
  $core.String get reason => $_getSZ(29);
  @$pb.TagNumber(30)
  set reason($core.String v) {
    $_setString(29, v);
  }

  @$pb.TagNumber(30)
  $core.bool hasReason() => $_has(29);
  @$pb.TagNumber(30)
  void clearReason() => $_clearField(30);
}

class ReportUiSessionEndRequest extends $pb.GeneratedMessage {
  factory ReportUiSessionEndRequest({
    $core.String? sessionId,
    $fixnum.Int64? sequence,
    $fixnum.Int64? clientUnixMs,
    UiLifecycleState? lifecycle,
    TunnelLifecycleState? tunnelState,
    $core.String? reason,
  }) {
    final $result = create();
    if (sessionId != null) {
      $result.sessionId = sessionId;
    }
    if (sequence != null) {
      $result.sequence = sequence;
    }
    if (clientUnixMs != null) {
      $result.clientUnixMs = clientUnixMs;
    }
    if (lifecycle != null) {
      $result.lifecycle = lifecycle;
    }
    if (tunnelState != null) {
      $result.tunnelState = tunnelState;
    }
    if (reason != null) {
      $result.reason = reason;
    }
    return $result;
  }
  ReportUiSessionEndRequest._() : super();
  factory ReportUiSessionEndRequest.fromBuffer($core.List<$core.int> i,
          [$pb.ExtensionRegistry r = $pb.ExtensionRegistry.EMPTY]) =>
      create()..mergeFromBuffer(i, r);
  factory ReportUiSessionEndRequest.fromJson($core.String i,
          [$pb.ExtensionRegistry r = $pb.ExtensionRegistry.EMPTY]) =>
      create()..mergeFromJson(i, r);

  static final $pb.BuilderInfo _i = $pb.BuilderInfo(
      _omitMessageNames ? '' : 'ReportUiSessionEndRequest',
      package: const $pb.PackageName(_omitMessageNames ? '' : 'netpilot.v1'),
      createEmptyInstance: create)
    ..aOS(1, _omitFieldNames ? '' : 'sessionId')
    ..a<$fixnum.Int64>(
        2, _omitFieldNames ? '' : 'sequence', $pb.PbFieldType.OU6,
        defaultOrMaker: $fixnum.Int64.ZERO)
    ..aInt64(3, _omitFieldNames ? '' : 'clientUnixMs')
    ..e<UiLifecycleState>(
        4, _omitFieldNames ? '' : 'lifecycle', $pb.PbFieldType.OE,
        defaultOrMaker: UiLifecycleState.UI_LIFECYCLE_STATE_UNSPECIFIED,
        valueOf: UiLifecycleState.valueOf,
        enumValues: UiLifecycleState.values)
    ..e<TunnelLifecycleState>(
        5, _omitFieldNames ? '' : 'tunnelState', $pb.PbFieldType.OE,
        defaultOrMaker: TunnelLifecycleState.TUNNEL_LIFECYCLE_STATE_UNSPECIFIED,
        valueOf: TunnelLifecycleState.valueOf,
        enumValues: TunnelLifecycleState.values)
    ..aOS(6, _omitFieldNames ? '' : 'reason')
    ..hasRequiredFields = false;

  @$core.Deprecated('Using this can add significant overhead to your binary. '
      'Use [GeneratedMessageGenericExtensions.deepCopy] instead. '
      'Will be removed in next major version')
  ReportUiSessionEndRequest clone() =>
      ReportUiSessionEndRequest()..mergeFromMessage(this);
  @$core.Deprecated('Using this can add significant overhead to your binary. '
      'Use [GeneratedMessageGenericExtensions.rebuild] instead. '
      'Will be removed in next major version')
  ReportUiSessionEndRequest copyWith(
          void Function(ReportUiSessionEndRequest) updates) =>
      super.copyWith((message) => updates(message as ReportUiSessionEndRequest))
          as ReportUiSessionEndRequest;

  $pb.BuilderInfo get info_ => _i;

  @$core.pragma('dart2js:noInline')
  static ReportUiSessionEndRequest create() => ReportUiSessionEndRequest._();
  ReportUiSessionEndRequest createEmptyInstance() => create();
  static $pb.PbList<ReportUiSessionEndRequest> createRepeated() =>
      $pb.PbList<ReportUiSessionEndRequest>();
  @$core.pragma('dart2js:noInline')
  static ReportUiSessionEndRequest getDefault() => _defaultInstance ??=
      $pb.GeneratedMessage.$_defaultFor<ReportUiSessionEndRequest>(create);
  static ReportUiSessionEndRequest? _defaultInstance;

  @$pb.TagNumber(1)
  $core.String get sessionId => $_getSZ(0);
  @$pb.TagNumber(1)
  set sessionId($core.String v) {
    $_setString(0, v);
  }

  @$pb.TagNumber(1)
  $core.bool hasSessionId() => $_has(0);
  @$pb.TagNumber(1)
  void clearSessionId() => $_clearField(1);

  @$pb.TagNumber(2)
  $fixnum.Int64 get sequence => $_getI64(1);
  @$pb.TagNumber(2)
  set sequence($fixnum.Int64 v) {
    $_setInt64(1, v);
  }

  @$pb.TagNumber(2)
  $core.bool hasSequence() => $_has(1);
  @$pb.TagNumber(2)
  void clearSequence() => $_clearField(2);

  @$pb.TagNumber(3)
  $fixnum.Int64 get clientUnixMs => $_getI64(2);
  @$pb.TagNumber(3)
  set clientUnixMs($fixnum.Int64 v) {
    $_setInt64(2, v);
  }

  @$pb.TagNumber(3)
  $core.bool hasClientUnixMs() => $_has(2);
  @$pb.TagNumber(3)
  void clearClientUnixMs() => $_clearField(3);

  @$pb.TagNumber(4)
  UiLifecycleState get lifecycle => $_getN(3);
  @$pb.TagNumber(4)
  set lifecycle(UiLifecycleState v) {
    $_setField(4, v);
  }

  @$pb.TagNumber(4)
  $core.bool hasLifecycle() => $_has(3);
  @$pb.TagNumber(4)
  void clearLifecycle() => $_clearField(4);

  @$pb.TagNumber(5)
  TunnelLifecycleState get tunnelState => $_getN(4);
  @$pb.TagNumber(5)
  set tunnelState(TunnelLifecycleState v) {
    $_setField(5, v);
  }

  @$pb.TagNumber(5)
  $core.bool hasTunnelState() => $_has(4);
  @$pb.TagNumber(5)
  void clearTunnelState() => $_clearField(5);

  @$pb.TagNumber(6)
  $core.String get reason => $_getSZ(5);
  @$pb.TagNumber(6)
  set reason($core.String v) {
    $_setString(5, v);
  }

  @$pb.TagNumber(6)
  $core.bool hasReason() => $_has(5);
  @$pb.TagNumber(6)
  void clearReason() => $_clearField(6);
}

/// UiTelemetryReceipt is returned synchronously. accepted_sequence is the lane
/// admission high-water mark. durable_sequence is present only for PERSISTED,
/// ENDED, and ALREADY_ENDED. ended_sequence is the durable fence that rejects
/// later heartbeats. disposition is the sole authority for the call outcome.
class UiTelemetryReceipt extends $pb.GeneratedMessage {
  factory UiTelemetryReceipt({
    $core.String? sessionId,
    $fixnum.Int64? acceptedSequence,
    UiTelemetryDisposition? disposition,
    $fixnum.Int64? durableSequence,
    $fixnum.Int64? endedSequence,
    $fixnum.Int64? acceptedUnixMs,
  }) {
    final $result = create();
    if (sessionId != null) {
      $result.sessionId = sessionId;
    }
    if (acceptedSequence != null) {
      $result.acceptedSequence = acceptedSequence;
    }
    if (disposition != null) {
      $result.disposition = disposition;
    }
    if (durableSequence != null) {
      $result.durableSequence = durableSequence;
    }
    if (endedSequence != null) {
      $result.endedSequence = endedSequence;
    }
    if (acceptedUnixMs != null) {
      $result.acceptedUnixMs = acceptedUnixMs;
    }
    return $result;
  }
  UiTelemetryReceipt._() : super();
  factory UiTelemetryReceipt.fromBuffer($core.List<$core.int> i,
          [$pb.ExtensionRegistry r = $pb.ExtensionRegistry.EMPTY]) =>
      create()..mergeFromBuffer(i, r);
  factory UiTelemetryReceipt.fromJson($core.String i,
          [$pb.ExtensionRegistry r = $pb.ExtensionRegistry.EMPTY]) =>
      create()..mergeFromJson(i, r);

  static final $pb.BuilderInfo _i = $pb.BuilderInfo(
      _omitMessageNames ? '' : 'UiTelemetryReceipt',
      package: const $pb.PackageName(_omitMessageNames ? '' : 'netpilot.v1'),
      createEmptyInstance: create)
    ..aOS(1, _omitFieldNames ? '' : 'sessionId')
    ..a<$fixnum.Int64>(
        2, _omitFieldNames ? '' : 'acceptedSequence', $pb.PbFieldType.OU6,
        defaultOrMaker: $fixnum.Int64.ZERO)
    ..e<UiTelemetryDisposition>(
        3, _omitFieldNames ? '' : 'disposition', $pb.PbFieldType.OE,
        defaultOrMaker:
            UiTelemetryDisposition.UI_TELEMETRY_DISPOSITION_UNSPECIFIED,
        valueOf: UiTelemetryDisposition.valueOf,
        enumValues: UiTelemetryDisposition.values)
    ..a<$fixnum.Int64>(
        4, _omitFieldNames ? '' : 'durableSequence', $pb.PbFieldType.OU6,
        defaultOrMaker: $fixnum.Int64.ZERO)
    ..a<$fixnum.Int64>(
        5, _omitFieldNames ? '' : 'endedSequence', $pb.PbFieldType.OU6,
        defaultOrMaker: $fixnum.Int64.ZERO)
    ..aInt64(6, _omitFieldNames ? '' : 'acceptedUnixMs')
    ..hasRequiredFields = false;

  @$core.Deprecated('Using this can add significant overhead to your binary. '
      'Use [GeneratedMessageGenericExtensions.deepCopy] instead. '
      'Will be removed in next major version')
  UiTelemetryReceipt clone() => UiTelemetryReceipt()..mergeFromMessage(this);
  @$core.Deprecated('Using this can add significant overhead to your binary. '
      'Use [GeneratedMessageGenericExtensions.rebuild] instead. '
      'Will be removed in next major version')
  UiTelemetryReceipt copyWith(void Function(UiTelemetryReceipt) updates) =>
      super.copyWith((message) => updates(message as UiTelemetryReceipt))
          as UiTelemetryReceipt;

  $pb.BuilderInfo get info_ => _i;

  @$core.pragma('dart2js:noInline')
  static UiTelemetryReceipt create() => UiTelemetryReceipt._();
  UiTelemetryReceipt createEmptyInstance() => create();
  static $pb.PbList<UiTelemetryReceipt> createRepeated() =>
      $pb.PbList<UiTelemetryReceipt>();
  @$core.pragma('dart2js:noInline')
  static UiTelemetryReceipt getDefault() => _defaultInstance ??=
      $pb.GeneratedMessage.$_defaultFor<UiTelemetryReceipt>(create);
  static UiTelemetryReceipt? _defaultInstance;

  @$pb.TagNumber(1)
  $core.String get sessionId => $_getSZ(0);
  @$pb.TagNumber(1)
  set sessionId($core.String v) {
    $_setString(0, v);
  }

  @$pb.TagNumber(1)
  $core.bool hasSessionId() => $_has(0);
  @$pb.TagNumber(1)
  void clearSessionId() => $_clearField(1);

  @$pb.TagNumber(2)
  $fixnum.Int64 get acceptedSequence => $_getI64(1);
  @$pb.TagNumber(2)
  set acceptedSequence($fixnum.Int64 v) {
    $_setInt64(1, v);
  }

  @$pb.TagNumber(2)
  $core.bool hasAcceptedSequence() => $_has(1);
  @$pb.TagNumber(2)
  void clearAcceptedSequence() => $_clearField(2);

  @$pb.TagNumber(3)
  UiTelemetryDisposition get disposition => $_getN(2);
  @$pb.TagNumber(3)
  set disposition(UiTelemetryDisposition v) {
    $_setField(3, v);
  }

  @$pb.TagNumber(3)
  $core.bool hasDisposition() => $_has(2);
  @$pb.TagNumber(3)
  void clearDisposition() => $_clearField(3);

  @$pb.TagNumber(4)
  $fixnum.Int64 get durableSequence => $_getI64(3);
  @$pb.TagNumber(4)
  set durableSequence($fixnum.Int64 v) {
    $_setInt64(3, v);
  }

  @$pb.TagNumber(4)
  $core.bool hasDurableSequence() => $_has(3);
  @$pb.TagNumber(4)
  void clearDurableSequence() => $_clearField(4);

  @$pb.TagNumber(5)
  $fixnum.Int64 get endedSequence => $_getI64(4);
  @$pb.TagNumber(5)
  set endedSequence($fixnum.Int64 v) {
    $_setInt64(4, v);
  }

  @$pb.TagNumber(5)
  $core.bool hasEndedSequence() => $_has(4);
  @$pb.TagNumber(5)
  void clearEndedSequence() => $_clearField(5);

  @$pb.TagNumber(6)
  $fixnum.Int64 get acceptedUnixMs => $_getI64(5);
  @$pb.TagNumber(6)
  set acceptedUnixMs($fixnum.Int64 v) {
    $_setInt64(5, v);
  }

  @$pb.TagNumber(6)
  $core.bool hasAcceptedUnixMs() => $_has(5);
  @$pb.TagNumber(6)
  void clearAcceptedUnixMs() => $_clearField(6);
}

class ReportUiHeartbeatResponse extends $pb.GeneratedMessage {
  factory ReportUiHeartbeatResponse({
    UiTelemetryReceipt? receipt,
  }) {
    final $result = create();
    if (receipt != null) {
      $result.receipt = receipt;
    }
    return $result;
  }
  ReportUiHeartbeatResponse._() : super();
  factory ReportUiHeartbeatResponse.fromBuffer($core.List<$core.int> i,
          [$pb.ExtensionRegistry r = $pb.ExtensionRegistry.EMPTY]) =>
      create()..mergeFromBuffer(i, r);
  factory ReportUiHeartbeatResponse.fromJson($core.String i,
          [$pb.ExtensionRegistry r = $pb.ExtensionRegistry.EMPTY]) =>
      create()..mergeFromJson(i, r);

  static final $pb.BuilderInfo _i = $pb.BuilderInfo(
      _omitMessageNames ? '' : 'ReportUiHeartbeatResponse',
      package: const $pb.PackageName(_omitMessageNames ? '' : 'netpilot.v1'),
      createEmptyInstance: create)
    ..aOM<UiTelemetryReceipt>(1, _omitFieldNames ? '' : 'receipt',
        subBuilder: UiTelemetryReceipt.create)
    ..hasRequiredFields = false;

  @$core.Deprecated('Using this can add significant overhead to your binary. '
      'Use [GeneratedMessageGenericExtensions.deepCopy] instead. '
      'Will be removed in next major version')
  ReportUiHeartbeatResponse clone() =>
      ReportUiHeartbeatResponse()..mergeFromMessage(this);
  @$core.Deprecated('Using this can add significant overhead to your binary. '
      'Use [GeneratedMessageGenericExtensions.rebuild] instead. '
      'Will be removed in next major version')
  ReportUiHeartbeatResponse copyWith(
          void Function(ReportUiHeartbeatResponse) updates) =>
      super.copyWith((message) => updates(message as ReportUiHeartbeatResponse))
          as ReportUiHeartbeatResponse;

  $pb.BuilderInfo get info_ => _i;

  @$core.pragma('dart2js:noInline')
  static ReportUiHeartbeatResponse create() => ReportUiHeartbeatResponse._();
  ReportUiHeartbeatResponse createEmptyInstance() => create();
  static $pb.PbList<ReportUiHeartbeatResponse> createRepeated() =>
      $pb.PbList<ReportUiHeartbeatResponse>();
  @$core.pragma('dart2js:noInline')
  static ReportUiHeartbeatResponse getDefault() => _defaultInstance ??=
      $pb.GeneratedMessage.$_defaultFor<ReportUiHeartbeatResponse>(create);
  static ReportUiHeartbeatResponse? _defaultInstance;

  @$pb.TagNumber(1)
  UiTelemetryReceipt get receipt => $_getN(0);
  @$pb.TagNumber(1)
  set receipt(UiTelemetryReceipt v) {
    $_setField(1, v);
  }

  @$pb.TagNumber(1)
  $core.bool hasReceipt() => $_has(0);
  @$pb.TagNumber(1)
  void clearReceipt() => $_clearField(1);
  @$pb.TagNumber(1)
  UiTelemetryReceipt ensureReceipt() => $_ensure(0);
}

class ReportUiSessionEndResponse extends $pb.GeneratedMessage {
  factory ReportUiSessionEndResponse({
    UiTelemetryReceipt? receipt,
  }) {
    final $result = create();
    if (receipt != null) {
      $result.receipt = receipt;
    }
    return $result;
  }
  ReportUiSessionEndResponse._() : super();
  factory ReportUiSessionEndResponse.fromBuffer($core.List<$core.int> i,
          [$pb.ExtensionRegistry r = $pb.ExtensionRegistry.EMPTY]) =>
      create()..mergeFromBuffer(i, r);
  factory ReportUiSessionEndResponse.fromJson($core.String i,
          [$pb.ExtensionRegistry r = $pb.ExtensionRegistry.EMPTY]) =>
      create()..mergeFromJson(i, r);

  static final $pb.BuilderInfo _i = $pb.BuilderInfo(
      _omitMessageNames ? '' : 'ReportUiSessionEndResponse',
      package: const $pb.PackageName(_omitMessageNames ? '' : 'netpilot.v1'),
      createEmptyInstance: create)
    ..aOM<UiTelemetryReceipt>(1, _omitFieldNames ? '' : 'receipt',
        subBuilder: UiTelemetryReceipt.create)
    ..hasRequiredFields = false;

  @$core.Deprecated('Using this can add significant overhead to your binary. '
      'Use [GeneratedMessageGenericExtensions.deepCopy] instead. '
      'Will be removed in next major version')
  ReportUiSessionEndResponse clone() =>
      ReportUiSessionEndResponse()..mergeFromMessage(this);
  @$core.Deprecated('Using this can add significant overhead to your binary. '
      'Use [GeneratedMessageGenericExtensions.rebuild] instead. '
      'Will be removed in next major version')
  ReportUiSessionEndResponse copyWith(
          void Function(ReportUiSessionEndResponse) updates) =>
      super.copyWith(
              (message) => updates(message as ReportUiSessionEndResponse))
          as ReportUiSessionEndResponse;

  $pb.BuilderInfo get info_ => _i;

  @$core.pragma('dart2js:noInline')
  static ReportUiSessionEndResponse create() => ReportUiSessionEndResponse._();
  ReportUiSessionEndResponse createEmptyInstance() => create();
  static $pb.PbList<ReportUiSessionEndResponse> createRepeated() =>
      $pb.PbList<ReportUiSessionEndResponse>();
  @$core.pragma('dart2js:noInline')
  static ReportUiSessionEndResponse getDefault() => _defaultInstance ??=
      $pb.GeneratedMessage.$_defaultFor<ReportUiSessionEndResponse>(create);
  static ReportUiSessionEndResponse? _defaultInstance;

  @$pb.TagNumber(1)
  UiTelemetryReceipt get receipt => $_getN(0);
  @$pb.TagNumber(1)
  set receipt(UiTelemetryReceipt v) {
    $_setField(1, v);
  }

  @$pb.TagNumber(1)
  $core.bool hasReceipt() => $_has(0);
  @$pb.TagNumber(1)
  void clearReceipt() => $_clearField(1);
  @$pb.TagNumber(1)
  UiTelemetryReceipt ensureReceipt() => $_ensure(0);
}

/// The host derives candidates from the authoritative runtime plan. max_paths is
/// mandatory and must be within 1..64; callers use 16 as the normal UI budget.
class ProbePathsRequest extends $pb.GeneratedMessage {
  factory ProbePathsRequest({
    $core.String? profileId,
    $core.String? url,
    $core.int? timeoutMs,
    $core.String? expected,
    $core.bool? recordSamples,
    $core.int? maxPaths,
  }) {
    final $result = create();
    if (profileId != null) {
      $result.profileId = profileId;
    }
    if (url != null) {
      $result.url = url;
    }
    if (timeoutMs != null) {
      $result.timeoutMs = timeoutMs;
    }
    if (expected != null) {
      $result.expected = expected;
    }
    if (recordSamples != null) {
      $result.recordSamples = recordSamples;
    }
    if (maxPaths != null) {
      $result.maxPaths = maxPaths;
    }
    return $result;
  }
  ProbePathsRequest._() : super();
  factory ProbePathsRequest.fromBuffer($core.List<$core.int> i,
          [$pb.ExtensionRegistry r = $pb.ExtensionRegistry.EMPTY]) =>
      create()..mergeFromBuffer(i, r);
  factory ProbePathsRequest.fromJson($core.String i,
          [$pb.ExtensionRegistry r = $pb.ExtensionRegistry.EMPTY]) =>
      create()..mergeFromJson(i, r);

  static final $pb.BuilderInfo _i = $pb.BuilderInfo(
      _omitMessageNames ? '' : 'ProbePathsRequest',
      package: const $pb.PackageName(_omitMessageNames ? '' : 'netpilot.v1'),
      createEmptyInstance: create)
    ..aOS(1, _omitFieldNames ? '' : 'profileId')
    ..aOS(2, _omitFieldNames ? '' : 'url')
    ..a<$core.int>(3, _omitFieldNames ? '' : 'timeoutMs', $pb.PbFieldType.OU3)
    ..aOS(4, _omitFieldNames ? '' : 'expected')
    ..aOB(6, _omitFieldNames ? '' : 'recordSamples')
    ..a<$core.int>(7, _omitFieldNames ? '' : 'maxPaths', $pb.PbFieldType.OU3)
    ..hasRequiredFields = false;

  @$core.Deprecated('Using this can add significant overhead to your binary. '
      'Use [GeneratedMessageGenericExtensions.deepCopy] instead. '
      'Will be removed in next major version')
  ProbePathsRequest clone() => ProbePathsRequest()..mergeFromMessage(this);
  @$core.Deprecated('Using this can add significant overhead to your binary. '
      'Use [GeneratedMessageGenericExtensions.rebuild] instead. '
      'Will be removed in next major version')
  ProbePathsRequest copyWith(void Function(ProbePathsRequest) updates) =>
      super.copyWith((message) => updates(message as ProbePathsRequest))
          as ProbePathsRequest;

  $pb.BuilderInfo get info_ => _i;

  @$core.pragma('dart2js:noInline')
  static ProbePathsRequest create() => ProbePathsRequest._();
  ProbePathsRequest createEmptyInstance() => create();
  static $pb.PbList<ProbePathsRequest> createRepeated() =>
      $pb.PbList<ProbePathsRequest>();
  @$core.pragma('dart2js:noInline')
  static ProbePathsRequest getDefault() => _defaultInstance ??=
      $pb.GeneratedMessage.$_defaultFor<ProbePathsRequest>(create);
  static ProbePathsRequest? _defaultInstance;

  @$pb.TagNumber(1)
  $core.String get profileId => $_getSZ(0);
  @$pb.TagNumber(1)
  set profileId($core.String v) {
    $_setString(0, v);
  }

  @$pb.TagNumber(1)
  $core.bool hasProfileId() => $_has(0);
  @$pb.TagNumber(1)
  void clearProfileId() => $_clearField(1);

  @$pb.TagNumber(2)
  $core.String get url => $_getSZ(1);
  @$pb.TagNumber(2)
  set url($core.String v) {
    $_setString(1, v);
  }

  @$pb.TagNumber(2)
  $core.bool hasUrl() => $_has(1);
  @$pb.TagNumber(2)
  void clearUrl() => $_clearField(2);

  @$pb.TagNumber(3)
  $core.int get timeoutMs => $_getIZ(2);
  @$pb.TagNumber(3)
  set timeoutMs($core.int v) {
    $_setUnsignedInt32(2, v);
  }

  @$pb.TagNumber(3)
  $core.bool hasTimeoutMs() => $_has(2);
  @$pb.TagNumber(3)
  void clearTimeoutMs() => $_clearField(3);

  @$pb.TagNumber(4)
  $core.String get expected => $_getSZ(3);
  @$pb.TagNumber(4)
  set expected($core.String v) {
    $_setString(3, v);
  }

  @$pb.TagNumber(4)
  $core.bool hasExpected() => $_has(3);
  @$pb.TagNumber(4)
  void clearExpected() => $_clearField(4);

  @$pb.TagNumber(6)
  $core.bool get recordSamples => $_getBF(4);
  @$pb.TagNumber(6)
  set recordSamples($core.bool v) {
    $_setBool(4, v);
  }

  @$pb.TagNumber(6)
  $core.bool hasRecordSamples() => $_has(4);
  @$pb.TagNumber(6)
  void clearRecordSamples() => $_clearField(6);

  @$pb.TagNumber(7)
  $core.int get maxPaths => $_getIZ(5);
  @$pb.TagNumber(7)
  set maxPaths($core.int v) {
    $_setUnsignedInt32(5, v);
  }

  @$pb.TagNumber(7)
  $core.bool hasMaxPaths() => $_has(5);
  @$pb.TagNumber(7)
  void clearMaxPaths() => $_clearField(7);
}

class PathProbeResult extends $pb.GeneratedMessage {
  factory PathProbeResult({
    PathRef? path,
    $core.String? tag,
    $fixnum.Int64? elapsedMs,
    $core.bool? ok,
    $core.String? expected,
    $core.int? statusCode,
    $fixnum.Int64? delayMs,
    $core.String? error,
  }) {
    final $result = create();
    if (path != null) {
      $result.path = path;
    }
    if (tag != null) {
      $result.tag = tag;
    }
    if (elapsedMs != null) {
      $result.elapsedMs = elapsedMs;
    }
    if (ok != null) {
      $result.ok = ok;
    }
    if (expected != null) {
      $result.expected = expected;
    }
    if (statusCode != null) {
      $result.statusCode = statusCode;
    }
    if (delayMs != null) {
      $result.delayMs = delayMs;
    }
    if (error != null) {
      $result.error = error;
    }
    return $result;
  }
  PathProbeResult._() : super();
  factory PathProbeResult.fromBuffer($core.List<$core.int> i,
          [$pb.ExtensionRegistry r = $pb.ExtensionRegistry.EMPTY]) =>
      create()..mergeFromBuffer(i, r);
  factory PathProbeResult.fromJson($core.String i,
          [$pb.ExtensionRegistry r = $pb.ExtensionRegistry.EMPTY]) =>
      create()..mergeFromJson(i, r);

  static final $pb.BuilderInfo _i = $pb.BuilderInfo(
      _omitMessageNames ? '' : 'PathProbeResult',
      package: const $pb.PackageName(_omitMessageNames ? '' : 'netpilot.v1'),
      createEmptyInstance: create)
    ..aOM<PathRef>(1, _omitFieldNames ? '' : 'path', subBuilder: PathRef.create)
    ..aOS(2, _omitFieldNames ? '' : 'tag')
    ..a<$fixnum.Int64>(
        3, _omitFieldNames ? '' : 'elapsedMs', $pb.PbFieldType.OU6,
        defaultOrMaker: $fixnum.Int64.ZERO)
    ..aOB(4, _omitFieldNames ? '' : 'ok')
    ..aOS(5, _omitFieldNames ? '' : 'expected')
    ..a<$core.int>(6, _omitFieldNames ? '' : 'statusCode', $pb.PbFieldType.OU3)
    ..a<$fixnum.Int64>(7, _omitFieldNames ? '' : 'delayMs', $pb.PbFieldType.OU6,
        defaultOrMaker: $fixnum.Int64.ZERO)
    ..aOS(8, _omitFieldNames ? '' : 'error')
    ..hasRequiredFields = false;

  @$core.Deprecated('Using this can add significant overhead to your binary. '
      'Use [GeneratedMessageGenericExtensions.deepCopy] instead. '
      'Will be removed in next major version')
  PathProbeResult clone() => PathProbeResult()..mergeFromMessage(this);
  @$core.Deprecated('Using this can add significant overhead to your binary. '
      'Use [GeneratedMessageGenericExtensions.rebuild] instead. '
      'Will be removed in next major version')
  PathProbeResult copyWith(void Function(PathProbeResult) updates) =>
      super.copyWith((message) => updates(message as PathProbeResult))
          as PathProbeResult;

  $pb.BuilderInfo get info_ => _i;

  @$core.pragma('dart2js:noInline')
  static PathProbeResult create() => PathProbeResult._();
  PathProbeResult createEmptyInstance() => create();
  static $pb.PbList<PathProbeResult> createRepeated() =>
      $pb.PbList<PathProbeResult>();
  @$core.pragma('dart2js:noInline')
  static PathProbeResult getDefault() => _defaultInstance ??=
      $pb.GeneratedMessage.$_defaultFor<PathProbeResult>(create);
  static PathProbeResult? _defaultInstance;

  @$pb.TagNumber(1)
  PathRef get path => $_getN(0);
  @$pb.TagNumber(1)
  set path(PathRef v) {
    $_setField(1, v);
  }

  @$pb.TagNumber(1)
  $core.bool hasPath() => $_has(0);
  @$pb.TagNumber(1)
  void clearPath() => $_clearField(1);
  @$pb.TagNumber(1)
  PathRef ensurePath() => $_ensure(0);

  @$pb.TagNumber(2)
  $core.String get tag => $_getSZ(1);
  @$pb.TagNumber(2)
  set tag($core.String v) {
    $_setString(1, v);
  }

  @$pb.TagNumber(2)
  $core.bool hasTag() => $_has(1);
  @$pb.TagNumber(2)
  void clearTag() => $_clearField(2);

  @$pb.TagNumber(3)
  $fixnum.Int64 get elapsedMs => $_getI64(2);
  @$pb.TagNumber(3)
  set elapsedMs($fixnum.Int64 v) {
    $_setInt64(2, v);
  }

  @$pb.TagNumber(3)
  $core.bool hasElapsedMs() => $_has(2);
  @$pb.TagNumber(3)
  void clearElapsedMs() => $_clearField(3);

  @$pb.TagNumber(4)
  $core.bool get ok => $_getBF(3);
  @$pb.TagNumber(4)
  set ok($core.bool v) {
    $_setBool(3, v);
  }

  @$pb.TagNumber(4)
  $core.bool hasOk() => $_has(3);
  @$pb.TagNumber(4)
  void clearOk() => $_clearField(4);

  @$pb.TagNumber(5)
  $core.String get expected => $_getSZ(4);
  @$pb.TagNumber(5)
  set expected($core.String v) {
    $_setString(4, v);
  }

  @$pb.TagNumber(5)
  $core.bool hasExpected() => $_has(4);
  @$pb.TagNumber(5)
  void clearExpected() => $_clearField(5);

  @$pb.TagNumber(6)
  $core.int get statusCode => $_getIZ(5);
  @$pb.TagNumber(6)
  set statusCode($core.int v) {
    $_setUnsignedInt32(5, v);
  }

  @$pb.TagNumber(6)
  $core.bool hasStatusCode() => $_has(5);
  @$pb.TagNumber(6)
  void clearStatusCode() => $_clearField(6);

  @$pb.TagNumber(7)
  $fixnum.Int64 get delayMs => $_getI64(6);
  @$pb.TagNumber(7)
  set delayMs($fixnum.Int64 v) {
    $_setInt64(6, v);
  }

  @$pb.TagNumber(7)
  $core.bool hasDelayMs() => $_has(6);
  @$pb.TagNumber(7)
  void clearDelayMs() => $_clearField(7);

  @$pb.TagNumber(8)
  $core.String get error => $_getSZ(7);
  @$pb.TagNumber(8)
  set error($core.String v) {
    $_setString(7, v);
  }

  @$pb.TagNumber(8)
  $core.bool hasError() => $_has(7);
  @$pb.TagNumber(8)
  void clearError() => $_clearField(8);
}

class ProbePathsResponse extends $pb.GeneratedMessage {
  factory ProbePathsResponse({
    $core.String? profileId,
    $core.String? url,
    $core.int? timeoutMs,
    $core.String? expected,
    PathProbeSource? pathSource,
    $core.int? pathCount,
    $core.int? pathCountTotal,
    $core.int? maxPaths,
    $core.bool? pathsTruncated,
    $core.bool? recordSamples,
    PathProbeSampleMode? sampleMode,
    $core.bool? samplesRecorded,
    $core.int? sampleCount,
    $core.String? sampleError,
    $core.bool? cacheUpdated,
    $core.bool? reloadRequested,
    $core.Iterable<PathProbeResult>? results,
    RuntimeEvidenceProvenance? provenance,
  }) {
    final $result = create();
    if (profileId != null) {
      $result.profileId = profileId;
    }
    if (url != null) {
      $result.url = url;
    }
    if (timeoutMs != null) {
      $result.timeoutMs = timeoutMs;
    }
    if (expected != null) {
      $result.expected = expected;
    }
    if (pathSource != null) {
      $result.pathSource = pathSource;
    }
    if (pathCount != null) {
      $result.pathCount = pathCount;
    }
    if (pathCountTotal != null) {
      $result.pathCountTotal = pathCountTotal;
    }
    if (maxPaths != null) {
      $result.maxPaths = maxPaths;
    }
    if (pathsTruncated != null) {
      $result.pathsTruncated = pathsTruncated;
    }
    if (recordSamples != null) {
      $result.recordSamples = recordSamples;
    }
    if (sampleMode != null) {
      $result.sampleMode = sampleMode;
    }
    if (samplesRecorded != null) {
      $result.samplesRecorded = samplesRecorded;
    }
    if (sampleCount != null) {
      $result.sampleCount = sampleCount;
    }
    if (sampleError != null) {
      $result.sampleError = sampleError;
    }
    if (cacheUpdated != null) {
      $result.cacheUpdated = cacheUpdated;
    }
    if (reloadRequested != null) {
      $result.reloadRequested = reloadRequested;
    }
    if (results != null) {
      $result.results.addAll(results);
    }
    if (provenance != null) {
      $result.provenance = provenance;
    }
    return $result;
  }
  ProbePathsResponse._() : super();
  factory ProbePathsResponse.fromBuffer($core.List<$core.int> i,
          [$pb.ExtensionRegistry r = $pb.ExtensionRegistry.EMPTY]) =>
      create()..mergeFromBuffer(i, r);
  factory ProbePathsResponse.fromJson($core.String i,
          [$pb.ExtensionRegistry r = $pb.ExtensionRegistry.EMPTY]) =>
      create()..mergeFromJson(i, r);

  static final $pb.BuilderInfo _i = $pb.BuilderInfo(
      _omitMessageNames ? '' : 'ProbePathsResponse',
      package: const $pb.PackageName(_omitMessageNames ? '' : 'netpilot.v1'),
      createEmptyInstance: create)
    ..aOS(1, _omitFieldNames ? '' : 'profileId')
    ..aOS(2, _omitFieldNames ? '' : 'url')
    ..a<$core.int>(3, _omitFieldNames ? '' : 'timeoutMs', $pb.PbFieldType.OU3)
    ..aOS(4, _omitFieldNames ? '' : 'expected')
    ..e<PathProbeSource>(
        5, _omitFieldNames ? '' : 'pathSource', $pb.PbFieldType.OE,
        defaultOrMaker: PathProbeSource.PATH_PROBE_SOURCE_UNSPECIFIED,
        valueOf: PathProbeSource.valueOf,
        enumValues: PathProbeSource.values)
    ..a<$core.int>(6, _omitFieldNames ? '' : 'pathCount', $pb.PbFieldType.OU3)
    ..a<$core.int>(
        7, _omitFieldNames ? '' : 'pathCountTotal', $pb.PbFieldType.OU3)
    ..a<$core.int>(8, _omitFieldNames ? '' : 'maxPaths', $pb.PbFieldType.OU3)
    ..aOB(9, _omitFieldNames ? '' : 'pathsTruncated')
    ..aOB(10, _omitFieldNames ? '' : 'recordSamples')
    ..e<PathProbeSampleMode>(
        11, _omitFieldNames ? '' : 'sampleMode', $pb.PbFieldType.OE,
        defaultOrMaker: PathProbeSampleMode.PATH_PROBE_SAMPLE_MODE_UNSPECIFIED,
        valueOf: PathProbeSampleMode.valueOf,
        enumValues: PathProbeSampleMode.values)
    ..aOB(12, _omitFieldNames ? '' : 'samplesRecorded')
    ..a<$core.int>(
        13, _omitFieldNames ? '' : 'sampleCount', $pb.PbFieldType.OU3)
    ..aOS(14, _omitFieldNames ? '' : 'sampleError')
    ..aOB(15, _omitFieldNames ? '' : 'cacheUpdated')
    ..aOB(16, _omitFieldNames ? '' : 'reloadRequested')
    ..pc<PathProbeResult>(
        17, _omitFieldNames ? '' : 'results', $pb.PbFieldType.PM,
        subBuilder: PathProbeResult.create)
    ..aOM<RuntimeEvidenceProvenance>(18, _omitFieldNames ? '' : 'provenance',
        subBuilder: RuntimeEvidenceProvenance.create)
    ..hasRequiredFields = false;

  @$core.Deprecated('Using this can add significant overhead to your binary. '
      'Use [GeneratedMessageGenericExtensions.deepCopy] instead. '
      'Will be removed in next major version')
  ProbePathsResponse clone() => ProbePathsResponse()..mergeFromMessage(this);
  @$core.Deprecated('Using this can add significant overhead to your binary. '
      'Use [GeneratedMessageGenericExtensions.rebuild] instead. '
      'Will be removed in next major version')
  ProbePathsResponse copyWith(void Function(ProbePathsResponse) updates) =>
      super.copyWith((message) => updates(message as ProbePathsResponse))
          as ProbePathsResponse;

  $pb.BuilderInfo get info_ => _i;

  @$core.pragma('dart2js:noInline')
  static ProbePathsResponse create() => ProbePathsResponse._();
  ProbePathsResponse createEmptyInstance() => create();
  static $pb.PbList<ProbePathsResponse> createRepeated() =>
      $pb.PbList<ProbePathsResponse>();
  @$core.pragma('dart2js:noInline')
  static ProbePathsResponse getDefault() => _defaultInstance ??=
      $pb.GeneratedMessage.$_defaultFor<ProbePathsResponse>(create);
  static ProbePathsResponse? _defaultInstance;

  @$pb.TagNumber(1)
  $core.String get profileId => $_getSZ(0);
  @$pb.TagNumber(1)
  set profileId($core.String v) {
    $_setString(0, v);
  }

  @$pb.TagNumber(1)
  $core.bool hasProfileId() => $_has(0);
  @$pb.TagNumber(1)
  void clearProfileId() => $_clearField(1);

  @$pb.TagNumber(2)
  $core.String get url => $_getSZ(1);
  @$pb.TagNumber(2)
  set url($core.String v) {
    $_setString(1, v);
  }

  @$pb.TagNumber(2)
  $core.bool hasUrl() => $_has(1);
  @$pb.TagNumber(2)
  void clearUrl() => $_clearField(2);

  @$pb.TagNumber(3)
  $core.int get timeoutMs => $_getIZ(2);
  @$pb.TagNumber(3)
  set timeoutMs($core.int v) {
    $_setUnsignedInt32(2, v);
  }

  @$pb.TagNumber(3)
  $core.bool hasTimeoutMs() => $_has(2);
  @$pb.TagNumber(3)
  void clearTimeoutMs() => $_clearField(3);

  @$pb.TagNumber(4)
  $core.String get expected => $_getSZ(3);
  @$pb.TagNumber(4)
  set expected($core.String v) {
    $_setString(3, v);
  }

  @$pb.TagNumber(4)
  $core.bool hasExpected() => $_has(3);
  @$pb.TagNumber(4)
  void clearExpected() => $_clearField(4);

  @$pb.TagNumber(5)
  PathProbeSource get pathSource => $_getN(4);
  @$pb.TagNumber(5)
  set pathSource(PathProbeSource v) {
    $_setField(5, v);
  }

  @$pb.TagNumber(5)
  $core.bool hasPathSource() => $_has(4);
  @$pb.TagNumber(5)
  void clearPathSource() => $_clearField(5);

  @$pb.TagNumber(6)
  $core.int get pathCount => $_getIZ(5);
  @$pb.TagNumber(6)
  set pathCount($core.int v) {
    $_setUnsignedInt32(5, v);
  }

  @$pb.TagNumber(6)
  $core.bool hasPathCount() => $_has(5);
  @$pb.TagNumber(6)
  void clearPathCount() => $_clearField(6);

  @$pb.TagNumber(7)
  $core.int get pathCountTotal => $_getIZ(6);
  @$pb.TagNumber(7)
  set pathCountTotal($core.int v) {
    $_setUnsignedInt32(6, v);
  }

  @$pb.TagNumber(7)
  $core.bool hasPathCountTotal() => $_has(6);
  @$pb.TagNumber(7)
  void clearPathCountTotal() => $_clearField(7);

  @$pb.TagNumber(8)
  $core.int get maxPaths => $_getIZ(7);
  @$pb.TagNumber(8)
  set maxPaths($core.int v) {
    $_setUnsignedInt32(7, v);
  }

  @$pb.TagNumber(8)
  $core.bool hasMaxPaths() => $_has(7);
  @$pb.TagNumber(8)
  void clearMaxPaths() => $_clearField(8);

  @$pb.TagNumber(9)
  $core.bool get pathsTruncated => $_getBF(8);
  @$pb.TagNumber(9)
  set pathsTruncated($core.bool v) {
    $_setBool(8, v);
  }

  @$pb.TagNumber(9)
  $core.bool hasPathsTruncated() => $_has(8);
  @$pb.TagNumber(9)
  void clearPathsTruncated() => $_clearField(9);

  @$pb.TagNumber(10)
  $core.bool get recordSamples => $_getBF(9);
  @$pb.TagNumber(10)
  set recordSamples($core.bool v) {
    $_setBool(9, v);
  }

  @$pb.TagNumber(10)
  $core.bool hasRecordSamples() => $_has(9);
  @$pb.TagNumber(10)
  void clearRecordSamples() => $_clearField(10);

  @$pb.TagNumber(11)
  PathProbeSampleMode get sampleMode => $_getN(10);
  @$pb.TagNumber(11)
  set sampleMode(PathProbeSampleMode v) {
    $_setField(11, v);
  }

  @$pb.TagNumber(11)
  $core.bool hasSampleMode() => $_has(10);
  @$pb.TagNumber(11)
  void clearSampleMode() => $_clearField(11);

  @$pb.TagNumber(12)
  $core.bool get samplesRecorded => $_getBF(11);
  @$pb.TagNumber(12)
  set samplesRecorded($core.bool v) {
    $_setBool(11, v);
  }

  @$pb.TagNumber(12)
  $core.bool hasSamplesRecorded() => $_has(11);
  @$pb.TagNumber(12)
  void clearSamplesRecorded() => $_clearField(12);

  @$pb.TagNumber(13)
  $core.int get sampleCount => $_getIZ(12);
  @$pb.TagNumber(13)
  set sampleCount($core.int v) {
    $_setUnsignedInt32(12, v);
  }

  @$pb.TagNumber(13)
  $core.bool hasSampleCount() => $_has(12);
  @$pb.TagNumber(13)
  void clearSampleCount() => $_clearField(13);

  @$pb.TagNumber(14)
  $core.String get sampleError => $_getSZ(13);
  @$pb.TagNumber(14)
  set sampleError($core.String v) {
    $_setString(13, v);
  }

  @$pb.TagNumber(14)
  $core.bool hasSampleError() => $_has(13);
  @$pb.TagNumber(14)
  void clearSampleError() => $_clearField(14);

  @$pb.TagNumber(15)
  $core.bool get cacheUpdated => $_getBF(14);
  @$pb.TagNumber(15)
  set cacheUpdated($core.bool v) {
    $_setBool(14, v);
  }

  @$pb.TagNumber(15)
  $core.bool hasCacheUpdated() => $_has(14);
  @$pb.TagNumber(15)
  void clearCacheUpdated() => $_clearField(15);

  @$pb.TagNumber(16)
  $core.bool get reloadRequested => $_getBF(15);
  @$pb.TagNumber(16)
  set reloadRequested($core.bool v) {
    $_setBool(15, v);
  }

  @$pb.TagNumber(16)
  $core.bool hasReloadRequested() => $_has(15);
  @$pb.TagNumber(16)
  void clearReloadRequested() => $_clearField(16);

  @$pb.TagNumber(17)
  $pb.PbList<PathProbeResult> get results => $_getList(16);

  /// Required even when record_samples is false. This binds every result to the
  /// exact tunnel session, applied artifact, and manual/startup probe generation.
  @$pb.TagNumber(18)
  RuntimeEvidenceProvenance get provenance => $_getN(17);
  @$pb.TagNumber(18)
  set provenance(RuntimeEvidenceProvenance v) {
    $_setField(18, v);
  }

  @$pb.TagNumber(18)
  $core.bool hasProvenance() => $_has(17);
  @$pb.TagNumber(18)
  void clearProvenance() => $_clearField(18);
  @$pb.TagNumber(18)
  RuntimeEvidenceProvenance ensureProvenance() => $_ensure(17);
}

/// ActivityRequestRef is a stable idempotency identity for one user-facing
/// Android Activity broker intent. logical_id is exactly
/// "a1:<operation-number>:<created-unix-ms>:<expires-unix-ms>:<32-lower-hex>";
/// its non-zero random suffix, operation number, and timestamps must equal the
/// other ref fields. Lifetimes for operations 207, 208, and 210 are at most 120
/// seconds; operation 211 is at most 300 seconds.
/// payload_fingerprint uses the MutationRef canonical JSON algorithm over the
/// immutable operation intent, excluding this ref and transport/chunk bytes. A
/// begin replay must carry the same intent.
class ActivityRequestRef extends $pb.GeneratedMessage {
  factory ActivityRequestRef({
    $core.String? logicalId,
    $0.Operation? operation,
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
  ActivityRequestRef._() : super();
  factory ActivityRequestRef.fromBuffer($core.List<$core.int> i,
          [$pb.ExtensionRegistry r = $pb.ExtensionRegistry.EMPTY]) =>
      create()..mergeFromBuffer(i, r);
  factory ActivityRequestRef.fromJson($core.String i,
          [$pb.ExtensionRegistry r = $pb.ExtensionRegistry.EMPTY]) =>
      create()..mergeFromJson(i, r);

  static final $pb.BuilderInfo _i = $pb.BuilderInfo(
      _omitMessageNames ? '' : 'ActivityRequestRef',
      package: const $pb.PackageName(_omitMessageNames ? '' : 'netpilot.v1'),
      createEmptyInstance: create)
    ..aOS(1, _omitFieldNames ? '' : 'logicalId')
    ..e<$0.Operation>(2, _omitFieldNames ? '' : 'operation', $pb.PbFieldType.OE,
        defaultOrMaker: $0.Operation.OPERATION_UNSPECIFIED,
        valueOf: $0.Operation.valueOf,
        enumValues: $0.Operation.values)
    ..aOS(3, _omitFieldNames ? '' : 'payloadFingerprint')
    ..aInt64(4, _omitFieldNames ? '' : 'createdUnixMs')
    ..aInt64(5, _omitFieldNames ? '' : 'expiresUnixMs')
    ..hasRequiredFields = false;

  @$core.Deprecated('Using this can add significant overhead to your binary. '
      'Use [GeneratedMessageGenericExtensions.deepCopy] instead. '
      'Will be removed in next major version')
  ActivityRequestRef clone() => ActivityRequestRef()..mergeFromMessage(this);
  @$core.Deprecated('Using this can add significant overhead to your binary. '
      'Use [GeneratedMessageGenericExtensions.rebuild] instead. '
      'Will be removed in next major version')
  ActivityRequestRef copyWith(void Function(ActivityRequestRef) updates) =>
      super.copyWith((message) => updates(message as ActivityRequestRef))
          as ActivityRequestRef;

  $pb.BuilderInfo get info_ => _i;

  @$core.pragma('dart2js:noInline')
  static ActivityRequestRef create() => ActivityRequestRef._();
  ActivityRequestRef createEmptyInstance() => create();
  static $pb.PbList<ActivityRequestRef> createRepeated() =>
      $pb.PbList<ActivityRequestRef>();
  @$core.pragma('dart2js:noInline')
  static ActivityRequestRef getDefault() => _defaultInstance ??=
      $pb.GeneratedMessage.$_defaultFor<ActivityRequestRef>(create);
  static ActivityRequestRef? _defaultInstance;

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
  $0.Operation get operation => $_getN(1);
  @$pb.TagNumber(2)
  set operation($0.Operation v) {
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

class ActivityResumeFence extends $pb.GeneratedMessage {
  factory ActivityResumeFence({
    $fixnum.Int64? activityGeneration,
    $fixnum.Int64? resumeSequence,
  }) {
    final $result = create();
    if (activityGeneration != null) {
      $result.activityGeneration = activityGeneration;
    }
    if (resumeSequence != null) {
      $result.resumeSequence = resumeSequence;
    }
    return $result;
  }
  ActivityResumeFence._() : super();
  factory ActivityResumeFence.fromBuffer($core.List<$core.int> i,
          [$pb.ExtensionRegistry r = $pb.ExtensionRegistry.EMPTY]) =>
      create()..mergeFromBuffer(i, r);
  factory ActivityResumeFence.fromJson($core.String i,
          [$pb.ExtensionRegistry r = $pb.ExtensionRegistry.EMPTY]) =>
      create()..mergeFromJson(i, r);

  static final $pb.BuilderInfo _i = $pb.BuilderInfo(
      _omitMessageNames ? '' : 'ActivityResumeFence',
      package: const $pb.PackageName(_omitMessageNames ? '' : 'netpilot.v1'),
      createEmptyInstance: create)
    ..a<$fixnum.Int64>(
        1, _omitFieldNames ? '' : 'activityGeneration', $pb.PbFieldType.OU6,
        defaultOrMaker: $fixnum.Int64.ZERO)
    ..a<$fixnum.Int64>(
        2, _omitFieldNames ? '' : 'resumeSequence', $pb.PbFieldType.OU6,
        defaultOrMaker: $fixnum.Int64.ZERO)
    ..hasRequiredFields = false;

  @$core.Deprecated('Using this can add significant overhead to your binary. '
      'Use [GeneratedMessageGenericExtensions.deepCopy] instead. '
      'Will be removed in next major version')
  ActivityResumeFence clone() => ActivityResumeFence()..mergeFromMessage(this);
  @$core.Deprecated('Using this can add significant overhead to your binary. '
      'Use [GeneratedMessageGenericExtensions.rebuild] instead. '
      'Will be removed in next major version')
  ActivityResumeFence copyWith(void Function(ActivityResumeFence) updates) =>
      super.copyWith((message) => updates(message as ActivityResumeFence))
          as ActivityResumeFence;

  $pb.BuilderInfo get info_ => _i;

  @$core.pragma('dart2js:noInline')
  static ActivityResumeFence create() => ActivityResumeFence._();
  ActivityResumeFence createEmptyInstance() => create();
  static $pb.PbList<ActivityResumeFence> createRepeated() =>
      $pb.PbList<ActivityResumeFence>();
  @$core.pragma('dart2js:noInline')
  static ActivityResumeFence getDefault() => _defaultInstance ??=
      $pb.GeneratedMessage.$_defaultFor<ActivityResumeFence>(create);
  static ActivityResumeFence? _defaultInstance;

  /// activity_generation changes whenever the owning Activity is recreated.
  @$pb.TagNumber(1)
  $fixnum.Int64 get activityGeneration => $_getI64(0);
  @$pb.TagNumber(1)
  set activityGeneration($fixnum.Int64 v) {
    $_setInt64(0, v);
  }

  @$pb.TagNumber(1)
  $core.bool hasActivityGeneration() => $_has(0);
  @$pb.TagNumber(1)
  void clearActivityGeneration() => $_clearField(1);

  /// resume_sequence is monotonic within one activity_generation.
  @$pb.TagNumber(2)
  $fixnum.Int64 get resumeSequence => $_getI64(1);
  @$pb.TagNumber(2)
  set resumeSequence($fixnum.Int64 v) {
    $_setInt64(1, v);
  }

  @$pb.TagNumber(2)
  $core.bool hasResumeSequence() => $_has(1);
  @$pb.TagNumber(2)
  void clearResumeSequence() => $_clearField(2);
}

class ActivityRequestReceipt extends $pb.GeneratedMessage {
  factory ActivityRequestReceipt({
    ActivityRequestRef? ref,
    ActivityRequestState? state,
    $core.bool? replayed,
    $fixnum.Int64? updatedUnixMs,
    $fixnum.Int64? terminalUnixMs,
    $0.StructuredError? terminalError,
  }) {
    final $result = create();
    if (ref != null) {
      $result.ref = ref;
    }
    if (state != null) {
      $result.state = state;
    }
    if (replayed != null) {
      $result.replayed = replayed;
    }
    if (updatedUnixMs != null) {
      $result.updatedUnixMs = updatedUnixMs;
    }
    if (terminalUnixMs != null) {
      $result.terminalUnixMs = terminalUnixMs;
    }
    if (terminalError != null) {
      $result.terminalError = terminalError;
    }
    return $result;
  }
  ActivityRequestReceipt._() : super();
  factory ActivityRequestReceipt.fromBuffer($core.List<$core.int> i,
          [$pb.ExtensionRegistry r = $pb.ExtensionRegistry.EMPTY]) =>
      create()..mergeFromBuffer(i, r);
  factory ActivityRequestReceipt.fromJson($core.String i,
          [$pb.ExtensionRegistry r = $pb.ExtensionRegistry.EMPTY]) =>
      create()..mergeFromJson(i, r);

  static final $pb.BuilderInfo _i = $pb.BuilderInfo(
      _omitMessageNames ? '' : 'ActivityRequestReceipt',
      package: const $pb.PackageName(_omitMessageNames ? '' : 'netpilot.v1'),
      createEmptyInstance: create)
    ..aOM<ActivityRequestRef>(1, _omitFieldNames ? '' : 'ref',
        subBuilder: ActivityRequestRef.create)
    ..e<ActivityRequestState>(
        2, _omitFieldNames ? '' : 'state', $pb.PbFieldType.OE,
        defaultOrMaker: ActivityRequestState.ACTIVITY_REQUEST_STATE_UNSPECIFIED,
        valueOf: ActivityRequestState.valueOf,
        enumValues: ActivityRequestState.values)
    ..aOB(3, _omitFieldNames ? '' : 'replayed')
    ..aInt64(4, _omitFieldNames ? '' : 'updatedUnixMs')
    ..aInt64(5, _omitFieldNames ? '' : 'terminalUnixMs')
    ..aOM<$0.StructuredError>(6, _omitFieldNames ? '' : 'terminalError',
        subBuilder: $0.StructuredError.create)
    ..hasRequiredFields = false;

  @$core.Deprecated('Using this can add significant overhead to your binary. '
      'Use [GeneratedMessageGenericExtensions.deepCopy] instead. '
      'Will be removed in next major version')
  ActivityRequestReceipt clone() =>
      ActivityRequestReceipt()..mergeFromMessage(this);
  @$core.Deprecated('Using this can add significant overhead to your binary. '
      'Use [GeneratedMessageGenericExtensions.rebuild] instead. '
      'Will be removed in next major version')
  ActivityRequestReceipt copyWith(
          void Function(ActivityRequestReceipt) updates) =>
      super.copyWith((message) => updates(message as ActivityRequestReceipt))
          as ActivityRequestReceipt;

  $pb.BuilderInfo get info_ => _i;

  @$core.pragma('dart2js:noInline')
  static ActivityRequestReceipt create() => ActivityRequestReceipt._();
  ActivityRequestReceipt createEmptyInstance() => create();
  static $pb.PbList<ActivityRequestReceipt> createRepeated() =>
      $pb.PbList<ActivityRequestReceipt>();
  @$core.pragma('dart2js:noInline')
  static ActivityRequestReceipt getDefault() => _defaultInstance ??=
      $pb.GeneratedMessage.$_defaultFor<ActivityRequestReceipt>(create);
  static ActivityRequestReceipt? _defaultInstance;

  @$pb.TagNumber(1)
  ActivityRequestRef get ref => $_getN(0);
  @$pb.TagNumber(1)
  set ref(ActivityRequestRef v) {
    $_setField(1, v);
  }

  @$pb.TagNumber(1)
  $core.bool hasRef() => $_has(0);
  @$pb.TagNumber(1)
  void clearRef() => $_clearField(1);
  @$pb.TagNumber(1)
  ActivityRequestRef ensureRef() => $_ensure(0);

  @$pb.TagNumber(2)
  ActivityRequestState get state => $_getN(1);
  @$pb.TagNumber(2)
  set state(ActivityRequestState v) {
    $_setField(2, v);
  }

  @$pb.TagNumber(2)
  $core.bool hasState() => $_has(1);
  @$pb.TagNumber(2)
  void clearState() => $_clearField(2);

  @$pb.TagNumber(3)
  $core.bool get replayed => $_getBF(2);
  @$pb.TagNumber(3)
  set replayed($core.bool v) {
    $_setBool(2, v);
  }

  @$pb.TagNumber(3)
  $core.bool hasReplayed() => $_has(2);
  @$pb.TagNumber(3)
  void clearReplayed() => $_clearField(3);

  @$pb.TagNumber(4)
  $fixnum.Int64 get updatedUnixMs => $_getI64(3);
  @$pb.TagNumber(4)
  set updatedUnixMs($fixnum.Int64 v) {
    $_setInt64(3, v);
  }

  @$pb.TagNumber(4)
  $core.bool hasUpdatedUnixMs() => $_has(3);
  @$pb.TagNumber(4)
  void clearUpdatedUnixMs() => $_clearField(4);

  @$pb.TagNumber(5)
  $fixnum.Int64 get terminalUnixMs => $_getI64(4);
  @$pb.TagNumber(5)
  set terminalUnixMs($fixnum.Int64 v) {
    $_setInt64(4, v);
  }

  @$pb.TagNumber(5)
  $core.bool hasTerminalUnixMs() => $_has(4);
  @$pb.TagNumber(5)
  void clearTerminalUnixMs() => $_clearField(5);

  /// Required only for ACTIVITY_REQUEST_STATE_FAILED.
  @$pb.TagNumber(6)
  $0.StructuredError get terminalError => $_getN(5);
  @$pb.TagNumber(6)
  set terminalError($0.StructuredError v) {
    $_setField(6, v);
  }

  @$pb.TagNumber(6)
  $core.bool hasTerminalError() => $_has(5);
  @$pb.TagNumber(6)
  void clearTerminalError() => $_clearField(6);
  @$pb.TagNumber(6)
  $0.StructuredError ensureTerminalError() => $_ensure(5);
}

class QueryActivityRequest extends $pb.GeneratedMessage {
  factory QueryActivityRequest({
    ActivityRequestRef? ref,
  }) {
    final $result = create();
    if (ref != null) {
      $result.ref = ref;
    }
    return $result;
  }
  QueryActivityRequest._() : super();
  factory QueryActivityRequest.fromBuffer($core.List<$core.int> i,
          [$pb.ExtensionRegistry r = $pb.ExtensionRegistry.EMPTY]) =>
      create()..mergeFromBuffer(i, r);
  factory QueryActivityRequest.fromJson($core.String i,
          [$pb.ExtensionRegistry r = $pb.ExtensionRegistry.EMPTY]) =>
      create()..mergeFromJson(i, r);

  static final $pb.BuilderInfo _i = $pb.BuilderInfo(
      _omitMessageNames ? '' : 'QueryActivityRequest',
      package: const $pb.PackageName(_omitMessageNames ? '' : 'netpilot.v1'),
      createEmptyInstance: create)
    ..aOM<ActivityRequestRef>(1, _omitFieldNames ? '' : 'ref',
        subBuilder: ActivityRequestRef.create)
    ..hasRequiredFields = false;

  @$core.Deprecated('Using this can add significant overhead to your binary. '
      'Use [GeneratedMessageGenericExtensions.deepCopy] instead. '
      'Will be removed in next major version')
  QueryActivityRequest clone() =>
      QueryActivityRequest()..mergeFromMessage(this);
  @$core.Deprecated('Using this can add significant overhead to your binary. '
      'Use [GeneratedMessageGenericExtensions.rebuild] instead. '
      'Will be removed in next major version')
  QueryActivityRequest copyWith(void Function(QueryActivityRequest) updates) =>
      super.copyWith((message) => updates(message as QueryActivityRequest))
          as QueryActivityRequest;

  $pb.BuilderInfo get info_ => _i;

  @$core.pragma('dart2js:noInline')
  static QueryActivityRequest create() => QueryActivityRequest._();
  QueryActivityRequest createEmptyInstance() => create();
  static $pb.PbList<QueryActivityRequest> createRepeated() =>
      $pb.PbList<QueryActivityRequest>();
  @$core.pragma('dart2js:noInline')
  static QueryActivityRequest getDefault() => _defaultInstance ??=
      $pb.GeneratedMessage.$_defaultFor<QueryActivityRequest>(create);
  static QueryActivityRequest? _defaultInstance;

  @$pb.TagNumber(1)
  ActivityRequestRef get ref => $_getN(0);
  @$pb.TagNumber(1)
  set ref(ActivityRequestRef v) {
    $_setField(1, v);
  }

  @$pb.TagNumber(1)
  $core.bool hasRef() => $_has(0);
  @$pb.TagNumber(1)
  void clearRef() => $_clearField(1);
  @$pb.TagNumber(1)
  ActivityRequestRef ensureRef() => $_ensure(0);
}

class ActivityRequestCancelled extends $pb.GeneratedMessage {
  factory ActivityRequestCancelled({
    $core.String? reason,
  }) {
    final $result = create();
    if (reason != null) {
      $result.reason = reason;
    }
    return $result;
  }
  ActivityRequestCancelled._() : super();
  factory ActivityRequestCancelled.fromBuffer($core.List<$core.int> i,
          [$pb.ExtensionRegistry r = $pb.ExtensionRegistry.EMPTY]) =>
      create()..mergeFromBuffer(i, r);
  factory ActivityRequestCancelled.fromJson($core.String i,
          [$pb.ExtensionRegistry r = $pb.ExtensionRegistry.EMPTY]) =>
      create()..mergeFromJson(i, r);

  static final $pb.BuilderInfo _i = $pb.BuilderInfo(
      _omitMessageNames ? '' : 'ActivityRequestCancelled',
      package: const $pb.PackageName(_omitMessageNames ? '' : 'netpilot.v1'),
      createEmptyInstance: create)
    ..aOS(1, _omitFieldNames ? '' : 'reason')
    ..hasRequiredFields = false;

  @$core.Deprecated('Using this can add significant overhead to your binary. '
      'Use [GeneratedMessageGenericExtensions.deepCopy] instead. '
      'Will be removed in next major version')
  ActivityRequestCancelled clone() =>
      ActivityRequestCancelled()..mergeFromMessage(this);
  @$core.Deprecated('Using this can add significant overhead to your binary. '
      'Use [GeneratedMessageGenericExtensions.rebuild] instead. '
      'Will be removed in next major version')
  ActivityRequestCancelled copyWith(
          void Function(ActivityRequestCancelled) updates) =>
      super.copyWith((message) => updates(message as ActivityRequestCancelled))
          as ActivityRequestCancelled;

  $pb.BuilderInfo get info_ => _i;

  @$core.pragma('dart2js:noInline')
  static ActivityRequestCancelled create() => ActivityRequestCancelled._();
  ActivityRequestCancelled createEmptyInstance() => create();
  static $pb.PbList<ActivityRequestCancelled> createRepeated() =>
      $pb.PbList<ActivityRequestCancelled>();
  @$core.pragma('dart2js:noInline')
  static ActivityRequestCancelled getDefault() => _defaultInstance ??=
      $pb.GeneratedMessage.$_defaultFor<ActivityRequestCancelled>(create);
  static ActivityRequestCancelled? _defaultInstance;

  @$pb.TagNumber(1)
  $core.String get reason => $_getSZ(0);
  @$pb.TagNumber(1)
  set reason($core.String v) {
    $_setString(0, v);
  }

  @$pb.TagNumber(1)
  $core.bool hasReason() => $_has(0);
  @$pb.TagNumber(1)
  void clearReason() => $_clearField(1);
}

class ActivityRequestExpired extends $pb.GeneratedMessage {
  factory ActivityRequestExpired({
    $fixnum.Int64? expiredUnixMs,
  }) {
    final $result = create();
    if (expiredUnixMs != null) {
      $result.expiredUnixMs = expiredUnixMs;
    }
    return $result;
  }
  ActivityRequestExpired._() : super();
  factory ActivityRequestExpired.fromBuffer($core.List<$core.int> i,
          [$pb.ExtensionRegistry r = $pb.ExtensionRegistry.EMPTY]) =>
      create()..mergeFromBuffer(i, r);
  factory ActivityRequestExpired.fromJson($core.String i,
          [$pb.ExtensionRegistry r = $pb.ExtensionRegistry.EMPTY]) =>
      create()..mergeFromJson(i, r);

  static final $pb.BuilderInfo _i = $pb.BuilderInfo(
      _omitMessageNames ? '' : 'ActivityRequestExpired',
      package: const $pb.PackageName(_omitMessageNames ? '' : 'netpilot.v1'),
      createEmptyInstance: create)
    ..aInt64(1, _omitFieldNames ? '' : 'expiredUnixMs')
    ..hasRequiredFields = false;

  @$core.Deprecated('Using this can add significant overhead to your binary. '
      'Use [GeneratedMessageGenericExtensions.deepCopy] instead. '
      'Will be removed in next major version')
  ActivityRequestExpired clone() =>
      ActivityRequestExpired()..mergeFromMessage(this);
  @$core.Deprecated('Using this can add significant overhead to your binary. '
      'Use [GeneratedMessageGenericExtensions.rebuild] instead. '
      'Will be removed in next major version')
  ActivityRequestExpired copyWith(
          void Function(ActivityRequestExpired) updates) =>
      super.copyWith((message) => updates(message as ActivityRequestExpired))
          as ActivityRequestExpired;

  $pb.BuilderInfo get info_ => _i;

  @$core.pragma('dart2js:noInline')
  static ActivityRequestExpired create() => ActivityRequestExpired._();
  ActivityRequestExpired createEmptyInstance() => create();
  static $pb.PbList<ActivityRequestExpired> createRepeated() =>
      $pb.PbList<ActivityRequestExpired>();
  @$core.pragma('dart2js:noInline')
  static ActivityRequestExpired getDefault() => _defaultInstance ??=
      $pb.GeneratedMessage.$_defaultFor<ActivityRequestExpired>(create);
  static ActivityRequestExpired? _defaultInstance;

  @$pb.TagNumber(1)
  $fixnum.Int64 get expiredUnixMs => $_getI64(0);
  @$pb.TagNumber(1)
  set expiredUnixMs($fixnum.Int64 v) {
    $_setInt64(0, v);
  }

  @$pb.TagNumber(1)
  $core.bool hasExpiredUnixMs() => $_has(0);
  @$pb.TagNumber(1)
  void clearExpiredUnixMs() => $_clearField(1);
}

class BeginEnsureNotificationPermissionRequest extends $pb.GeneratedMessage {
  factory BeginEnsureNotificationPermissionRequest({
    ActivityRequestRef? ref,
  }) {
    final $result = create();
    if (ref != null) {
      $result.ref = ref;
    }
    return $result;
  }
  BeginEnsureNotificationPermissionRequest._() : super();
  factory BeginEnsureNotificationPermissionRequest.fromBuffer(
          $core.List<$core.int> i,
          [$pb.ExtensionRegistry r = $pb.ExtensionRegistry.EMPTY]) =>
      create()..mergeFromBuffer(i, r);
  factory BeginEnsureNotificationPermissionRequest.fromJson($core.String i,
          [$pb.ExtensionRegistry r = $pb.ExtensionRegistry.EMPTY]) =>
      create()..mergeFromJson(i, r);

  static final $pb.BuilderInfo _i = $pb.BuilderInfo(
      _omitMessageNames ? '' : 'BeginEnsureNotificationPermissionRequest',
      package: const $pb.PackageName(_omitMessageNames ? '' : 'netpilot.v1'),
      createEmptyInstance: create)
    ..aOM<ActivityRequestRef>(1, _omitFieldNames ? '' : 'ref',
        subBuilder: ActivityRequestRef.create)
    ..hasRequiredFields = false;

  @$core.Deprecated('Using this can add significant overhead to your binary. '
      'Use [GeneratedMessageGenericExtensions.deepCopy] instead. '
      'Will be removed in next major version')
  BeginEnsureNotificationPermissionRequest clone() =>
      BeginEnsureNotificationPermissionRequest()..mergeFromMessage(this);
  @$core.Deprecated('Using this can add significant overhead to your binary. '
      'Use [GeneratedMessageGenericExtensions.rebuild] instead. '
      'Will be removed in next major version')
  BeginEnsureNotificationPermissionRequest copyWith(
          void Function(BeginEnsureNotificationPermissionRequest) updates) =>
      super.copyWith((message) =>
              updates(message as BeginEnsureNotificationPermissionRequest))
          as BeginEnsureNotificationPermissionRequest;

  $pb.BuilderInfo get info_ => _i;

  @$core.pragma('dart2js:noInline')
  static BeginEnsureNotificationPermissionRequest create() =>
      BeginEnsureNotificationPermissionRequest._();
  BeginEnsureNotificationPermissionRequest createEmptyInstance() => create();
  static $pb.PbList<BeginEnsureNotificationPermissionRequest>
      createRepeated() =>
          $pb.PbList<BeginEnsureNotificationPermissionRequest>();
  @$core.pragma('dart2js:noInline')
  static BeginEnsureNotificationPermissionRequest getDefault() =>
      _defaultInstance ??= $pb.GeneratedMessage.$_defaultFor<
          BeginEnsureNotificationPermissionRequest>(create);
  static BeginEnsureNotificationPermissionRequest? _defaultInstance;

  @$pb.TagNumber(1)
  ActivityRequestRef get ref => $_getN(0);
  @$pb.TagNumber(1)
  set ref(ActivityRequestRef v) {
    $_setField(1, v);
  }

  @$pb.TagNumber(1)
  $core.bool hasRef() => $_has(0);
  @$pb.TagNumber(1)
  void clearRef() => $_clearField(1);
  @$pb.TagNumber(1)
  ActivityRequestRef ensureRef() => $_ensure(0);
}

enum EnsureNotificationPermissionRequest_Action { begin, query, notSet }

class EnsureNotificationPermissionRequest extends $pb.GeneratedMessage {
  factory EnsureNotificationPermissionRequest({
    BeginEnsureNotificationPermissionRequest? begin,
    QueryActivityRequest? query,
  }) {
    final $result = create();
    if (begin != null) {
      $result.begin = begin;
    }
    if (query != null) {
      $result.query = query;
    }
    return $result;
  }
  EnsureNotificationPermissionRequest._() : super();
  factory EnsureNotificationPermissionRequest.fromBuffer(
          $core.List<$core.int> i,
          [$pb.ExtensionRegistry r = $pb.ExtensionRegistry.EMPTY]) =>
      create()..mergeFromBuffer(i, r);
  factory EnsureNotificationPermissionRequest.fromJson($core.String i,
          [$pb.ExtensionRegistry r = $pb.ExtensionRegistry.EMPTY]) =>
      create()..mergeFromJson(i, r);

  static const $core.Map<$core.int, EnsureNotificationPermissionRequest_Action>
      _EnsureNotificationPermissionRequest_ActionByTag = {
    1: EnsureNotificationPermissionRequest_Action.begin,
    2: EnsureNotificationPermissionRequest_Action.query,
    0: EnsureNotificationPermissionRequest_Action.notSet
  };
  static final $pb.BuilderInfo _i = $pb.BuilderInfo(
      _omitMessageNames ? '' : 'EnsureNotificationPermissionRequest',
      package: const $pb.PackageName(_omitMessageNames ? '' : 'netpilot.v1'),
      createEmptyInstance: create)
    ..oo(0, [1, 2])
    ..aOM<BeginEnsureNotificationPermissionRequest>(
        1, _omitFieldNames ? '' : 'begin',
        subBuilder: BeginEnsureNotificationPermissionRequest.create)
    ..aOM<QueryActivityRequest>(2, _omitFieldNames ? '' : 'query',
        subBuilder: QueryActivityRequest.create)
    ..hasRequiredFields = false;

  @$core.Deprecated('Using this can add significant overhead to your binary. '
      'Use [GeneratedMessageGenericExtensions.deepCopy] instead. '
      'Will be removed in next major version')
  EnsureNotificationPermissionRequest clone() =>
      EnsureNotificationPermissionRequest()..mergeFromMessage(this);
  @$core.Deprecated('Using this can add significant overhead to your binary. '
      'Use [GeneratedMessageGenericExtensions.rebuild] instead. '
      'Will be removed in next major version')
  EnsureNotificationPermissionRequest copyWith(
          void Function(EnsureNotificationPermissionRequest) updates) =>
      super.copyWith((message) =>
              updates(message as EnsureNotificationPermissionRequest))
          as EnsureNotificationPermissionRequest;

  $pb.BuilderInfo get info_ => _i;

  @$core.pragma('dart2js:noInline')
  static EnsureNotificationPermissionRequest create() =>
      EnsureNotificationPermissionRequest._();
  EnsureNotificationPermissionRequest createEmptyInstance() => create();
  static $pb.PbList<EnsureNotificationPermissionRequest> createRepeated() =>
      $pb.PbList<EnsureNotificationPermissionRequest>();
  @$core.pragma('dart2js:noInline')
  static EnsureNotificationPermissionRequest getDefault() =>
      _defaultInstance ??= $pb.GeneratedMessage.$_defaultFor<
          EnsureNotificationPermissionRequest>(create);
  static EnsureNotificationPermissionRequest? _defaultInstance;

  EnsureNotificationPermissionRequest_Action whichAction() =>
      _EnsureNotificationPermissionRequest_ActionByTag[$_whichOneof(0)]!;
  void clearAction() => $_clearField($_whichOneof(0));

  @$pb.TagNumber(1)
  BeginEnsureNotificationPermissionRequest get begin => $_getN(0);
  @$pb.TagNumber(1)
  set begin(BeginEnsureNotificationPermissionRequest v) {
    $_setField(1, v);
  }

  @$pb.TagNumber(1)
  $core.bool hasBegin() => $_has(0);
  @$pb.TagNumber(1)
  void clearBegin() => $_clearField(1);
  @$pb.TagNumber(1)
  BeginEnsureNotificationPermissionRequest ensureBegin() => $_ensure(0);

  @$pb.TagNumber(2)
  QueryActivityRequest get query => $_getN(1);
  @$pb.TagNumber(2)
  set query(QueryActivityRequest v) {
    $_setField(2, v);
  }

  @$pb.TagNumber(2)
  $core.bool hasQuery() => $_has(1);
  @$pb.TagNumber(2)
  void clearQuery() => $_clearField(2);
  @$pb.TagNumber(2)
  QueryActivityRequest ensureQuery() => $_ensure(1);
}

enum EnsureNotificationPermissionResponse_Outcome {
  completed,
  cancelled,
  expired,
  notSet
}

class EnsureNotificationPermissionResponse extends $pb.GeneratedMessage {
  factory EnsureNotificationPermissionResponse({
    ActivityRequestReceipt? receipt,
    NotificationPermissionStatusResponse? completed,
    ActivityRequestCancelled? cancelled,
    ActivityRequestExpired? expired,
  }) {
    final $result = create();
    if (receipt != null) {
      $result.receipt = receipt;
    }
    if (completed != null) {
      $result.completed = completed;
    }
    if (cancelled != null) {
      $result.cancelled = cancelled;
    }
    if (expired != null) {
      $result.expired = expired;
    }
    return $result;
  }
  EnsureNotificationPermissionResponse._() : super();
  factory EnsureNotificationPermissionResponse.fromBuffer(
          $core.List<$core.int> i,
          [$pb.ExtensionRegistry r = $pb.ExtensionRegistry.EMPTY]) =>
      create()..mergeFromBuffer(i, r);
  factory EnsureNotificationPermissionResponse.fromJson($core.String i,
          [$pb.ExtensionRegistry r = $pb.ExtensionRegistry.EMPTY]) =>
      create()..mergeFromJson(i, r);

  static const $core
      .Map<$core.int, EnsureNotificationPermissionResponse_Outcome>
      _EnsureNotificationPermissionResponse_OutcomeByTag = {
    2: EnsureNotificationPermissionResponse_Outcome.completed,
    3: EnsureNotificationPermissionResponse_Outcome.cancelled,
    4: EnsureNotificationPermissionResponse_Outcome.expired,
    0: EnsureNotificationPermissionResponse_Outcome.notSet
  };
  static final $pb.BuilderInfo _i = $pb.BuilderInfo(
      _omitMessageNames ? '' : 'EnsureNotificationPermissionResponse',
      package: const $pb.PackageName(_omitMessageNames ? '' : 'netpilot.v1'),
      createEmptyInstance: create)
    ..oo(0, [2, 3, 4])
    ..aOM<ActivityRequestReceipt>(1, _omitFieldNames ? '' : 'receipt',
        subBuilder: ActivityRequestReceipt.create)
    ..aOM<NotificationPermissionStatusResponse>(
        2, _omitFieldNames ? '' : 'completed',
        subBuilder: NotificationPermissionStatusResponse.create)
    ..aOM<ActivityRequestCancelled>(3, _omitFieldNames ? '' : 'cancelled',
        subBuilder: ActivityRequestCancelled.create)
    ..aOM<ActivityRequestExpired>(4, _omitFieldNames ? '' : 'expired',
        subBuilder: ActivityRequestExpired.create)
    ..hasRequiredFields = false;

  @$core.Deprecated('Using this can add significant overhead to your binary. '
      'Use [GeneratedMessageGenericExtensions.deepCopy] instead. '
      'Will be removed in next major version')
  EnsureNotificationPermissionResponse clone() =>
      EnsureNotificationPermissionResponse()..mergeFromMessage(this);
  @$core.Deprecated('Using this can add significant overhead to your binary. '
      'Use [GeneratedMessageGenericExtensions.rebuild] instead. '
      'Will be removed in next major version')
  EnsureNotificationPermissionResponse copyWith(
          void Function(EnsureNotificationPermissionResponse) updates) =>
      super.copyWith((message) =>
              updates(message as EnsureNotificationPermissionResponse))
          as EnsureNotificationPermissionResponse;

  $pb.BuilderInfo get info_ => _i;

  @$core.pragma('dart2js:noInline')
  static EnsureNotificationPermissionResponse create() =>
      EnsureNotificationPermissionResponse._();
  EnsureNotificationPermissionResponse createEmptyInstance() => create();
  static $pb.PbList<EnsureNotificationPermissionResponse> createRepeated() =>
      $pb.PbList<EnsureNotificationPermissionResponse>();
  @$core.pragma('dart2js:noInline')
  static EnsureNotificationPermissionResponse getDefault() =>
      _defaultInstance ??= $pb.GeneratedMessage.$_defaultFor<
          EnsureNotificationPermissionResponse>(create);
  static EnsureNotificationPermissionResponse? _defaultInstance;

  EnsureNotificationPermissionResponse_Outcome whichOutcome() =>
      _EnsureNotificationPermissionResponse_OutcomeByTag[$_whichOneof(0)]!;
  void clearOutcome() => $_clearField($_whichOneof(0));

  @$pb.TagNumber(1)
  ActivityRequestReceipt get receipt => $_getN(0);
  @$pb.TagNumber(1)
  set receipt(ActivityRequestReceipt v) {
    $_setField(1, v);
  }

  @$pb.TagNumber(1)
  $core.bool hasReceipt() => $_has(0);
  @$pb.TagNumber(1)
  void clearReceipt() => $_clearField(1);
  @$pb.TagNumber(1)
  ActivityRequestReceipt ensureReceipt() => $_ensure(0);

  @$pb.TagNumber(2)
  NotificationPermissionStatusResponse get completed => $_getN(1);
  @$pb.TagNumber(2)
  set completed(NotificationPermissionStatusResponse v) {
    $_setField(2, v);
  }

  @$pb.TagNumber(2)
  $core.bool hasCompleted() => $_has(1);
  @$pb.TagNumber(2)
  void clearCompleted() => $_clearField(2);
  @$pb.TagNumber(2)
  NotificationPermissionStatusResponse ensureCompleted() => $_ensure(1);

  @$pb.TagNumber(3)
  ActivityRequestCancelled get cancelled => $_getN(2);
  @$pb.TagNumber(3)
  set cancelled(ActivityRequestCancelled v) {
    $_setField(3, v);
  }

  @$pb.TagNumber(3)
  $core.bool hasCancelled() => $_has(2);
  @$pb.TagNumber(3)
  void clearCancelled() => $_clearField(3);
  @$pb.TagNumber(3)
  ActivityRequestCancelled ensureCancelled() => $_ensure(2);

  @$pb.TagNumber(4)
  ActivityRequestExpired get expired => $_getN(3);
  @$pb.TagNumber(4)
  set expired(ActivityRequestExpired v) {
    $_setField(4, v);
  }

  @$pb.TagNumber(4)
  $core.bool hasExpired() => $_has(3);
  @$pb.TagNumber(4)
  void clearExpired() => $_clearField(4);
  @$pb.TagNumber(4)
  ActivityRequestExpired ensureExpired() => $_ensure(3);
}

class BeginOpenSettingsRequest extends $pb.GeneratedMessage {
  factory BeginOpenSettingsRequest({
    ActivityRequestRef? ref,
    SettingsDestination? destination,
  }) {
    final $result = create();
    if (ref != null) {
      $result.ref = ref;
    }
    if (destination != null) {
      $result.destination = destination;
    }
    return $result;
  }
  BeginOpenSettingsRequest._() : super();
  factory BeginOpenSettingsRequest.fromBuffer($core.List<$core.int> i,
          [$pb.ExtensionRegistry r = $pb.ExtensionRegistry.EMPTY]) =>
      create()..mergeFromBuffer(i, r);
  factory BeginOpenSettingsRequest.fromJson($core.String i,
          [$pb.ExtensionRegistry r = $pb.ExtensionRegistry.EMPTY]) =>
      create()..mergeFromJson(i, r);

  static final $pb.BuilderInfo _i = $pb.BuilderInfo(
      _omitMessageNames ? '' : 'BeginOpenSettingsRequest',
      package: const $pb.PackageName(_omitMessageNames ? '' : 'netpilot.v1'),
      createEmptyInstance: create)
    ..aOM<ActivityRequestRef>(1, _omitFieldNames ? '' : 'ref',
        subBuilder: ActivityRequestRef.create)
    ..e<SettingsDestination>(
        2, _omitFieldNames ? '' : 'destination', $pb.PbFieldType.OE,
        defaultOrMaker: SettingsDestination.SETTINGS_DESTINATION_UNSPECIFIED,
        valueOf: SettingsDestination.valueOf,
        enumValues: SettingsDestination.values)
    ..hasRequiredFields = false;

  @$core.Deprecated('Using this can add significant overhead to your binary. '
      'Use [GeneratedMessageGenericExtensions.deepCopy] instead. '
      'Will be removed in next major version')
  BeginOpenSettingsRequest clone() =>
      BeginOpenSettingsRequest()..mergeFromMessage(this);
  @$core.Deprecated('Using this can add significant overhead to your binary. '
      'Use [GeneratedMessageGenericExtensions.rebuild] instead. '
      'Will be removed in next major version')
  BeginOpenSettingsRequest copyWith(
          void Function(BeginOpenSettingsRequest) updates) =>
      super.copyWith((message) => updates(message as BeginOpenSettingsRequest))
          as BeginOpenSettingsRequest;

  $pb.BuilderInfo get info_ => _i;

  @$core.pragma('dart2js:noInline')
  static BeginOpenSettingsRequest create() => BeginOpenSettingsRequest._();
  BeginOpenSettingsRequest createEmptyInstance() => create();
  static $pb.PbList<BeginOpenSettingsRequest> createRepeated() =>
      $pb.PbList<BeginOpenSettingsRequest>();
  @$core.pragma('dart2js:noInline')
  static BeginOpenSettingsRequest getDefault() => _defaultInstance ??=
      $pb.GeneratedMessage.$_defaultFor<BeginOpenSettingsRequest>(create);
  static BeginOpenSettingsRequest? _defaultInstance;

  @$pb.TagNumber(1)
  ActivityRequestRef get ref => $_getN(0);
  @$pb.TagNumber(1)
  set ref(ActivityRequestRef v) {
    $_setField(1, v);
  }

  @$pb.TagNumber(1)
  $core.bool hasRef() => $_has(0);
  @$pb.TagNumber(1)
  void clearRef() => $_clearField(1);
  @$pb.TagNumber(1)
  ActivityRequestRef ensureRef() => $_ensure(0);

  @$pb.TagNumber(2)
  SettingsDestination get destination => $_getN(1);
  @$pb.TagNumber(2)
  set destination(SettingsDestination v) {
    $_setField(2, v);
  }

  @$pb.TagNumber(2)
  $core.bool hasDestination() => $_has(1);
  @$pb.TagNumber(2)
  void clearDestination() => $_clearField(2);
}

enum OpenSettingsRequest_Action { begin, query, notSet }

class OpenSettingsRequest extends $pb.GeneratedMessage {
  factory OpenSettingsRequest({
    BeginOpenSettingsRequest? begin,
    QueryActivityRequest? query,
  }) {
    final $result = create();
    if (begin != null) {
      $result.begin = begin;
    }
    if (query != null) {
      $result.query = query;
    }
    return $result;
  }
  OpenSettingsRequest._() : super();
  factory OpenSettingsRequest.fromBuffer($core.List<$core.int> i,
          [$pb.ExtensionRegistry r = $pb.ExtensionRegistry.EMPTY]) =>
      create()..mergeFromBuffer(i, r);
  factory OpenSettingsRequest.fromJson($core.String i,
          [$pb.ExtensionRegistry r = $pb.ExtensionRegistry.EMPTY]) =>
      create()..mergeFromJson(i, r);

  static const $core.Map<$core.int, OpenSettingsRequest_Action>
      _OpenSettingsRequest_ActionByTag = {
    1: OpenSettingsRequest_Action.begin,
    2: OpenSettingsRequest_Action.query,
    0: OpenSettingsRequest_Action.notSet
  };
  static final $pb.BuilderInfo _i = $pb.BuilderInfo(
      _omitMessageNames ? '' : 'OpenSettingsRequest',
      package: const $pb.PackageName(_omitMessageNames ? '' : 'netpilot.v1'),
      createEmptyInstance: create)
    ..oo(0, [1, 2])
    ..aOM<BeginOpenSettingsRequest>(1, _omitFieldNames ? '' : 'begin',
        subBuilder: BeginOpenSettingsRequest.create)
    ..aOM<QueryActivityRequest>(2, _omitFieldNames ? '' : 'query',
        subBuilder: QueryActivityRequest.create)
    ..hasRequiredFields = false;

  @$core.Deprecated('Using this can add significant overhead to your binary. '
      'Use [GeneratedMessageGenericExtensions.deepCopy] instead. '
      'Will be removed in next major version')
  OpenSettingsRequest clone() => OpenSettingsRequest()..mergeFromMessage(this);
  @$core.Deprecated('Using this can add significant overhead to your binary. '
      'Use [GeneratedMessageGenericExtensions.rebuild] instead. '
      'Will be removed in next major version')
  OpenSettingsRequest copyWith(void Function(OpenSettingsRequest) updates) =>
      super.copyWith((message) => updates(message as OpenSettingsRequest))
          as OpenSettingsRequest;

  $pb.BuilderInfo get info_ => _i;

  @$core.pragma('dart2js:noInline')
  static OpenSettingsRequest create() => OpenSettingsRequest._();
  OpenSettingsRequest createEmptyInstance() => create();
  static $pb.PbList<OpenSettingsRequest> createRepeated() =>
      $pb.PbList<OpenSettingsRequest>();
  @$core.pragma('dart2js:noInline')
  static OpenSettingsRequest getDefault() => _defaultInstance ??=
      $pb.GeneratedMessage.$_defaultFor<OpenSettingsRequest>(create);
  static OpenSettingsRequest? _defaultInstance;

  OpenSettingsRequest_Action whichAction() =>
      _OpenSettingsRequest_ActionByTag[$_whichOneof(0)]!;
  void clearAction() => $_clearField($_whichOneof(0));

  @$pb.TagNumber(1)
  BeginOpenSettingsRequest get begin => $_getN(0);
  @$pb.TagNumber(1)
  set begin(BeginOpenSettingsRequest v) {
    $_setField(1, v);
  }

  @$pb.TagNumber(1)
  $core.bool hasBegin() => $_has(0);
  @$pb.TagNumber(1)
  void clearBegin() => $_clearField(1);
  @$pb.TagNumber(1)
  BeginOpenSettingsRequest ensureBegin() => $_ensure(0);

  @$pb.TagNumber(2)
  QueryActivityRequest get query => $_getN(1);
  @$pb.TagNumber(2)
  set query(QueryActivityRequest v) {
    $_setField(2, v);
  }

  @$pb.TagNumber(2)
  $core.bool hasQuery() => $_has(1);
  @$pb.TagNumber(2)
  void clearQuery() => $_clearField(2);
  @$pb.TagNumber(2)
  QueryActivityRequest ensureQuery() => $_ensure(1);
}

/// SettingsActivityStatus proves both the attempted launch and the later
/// Activity resume that completes the broker request. A completed response must
/// have requested=true, launched=true, and resumed_fence strictly newer than
/// launch_fence. launched_destination records an explicit host fallback.
class SettingsActivityStatus extends $pb.GeneratedMessage {
  factory SettingsActivityStatus({
    SettingsDestination? requestedDestination,
    SettingsDestination? launchedDestination,
    $core.bool? requested,
    $core.bool? launched,
    ActivityResumeFence? launchFence,
    ActivityResumeFence? resumedFence,
  }) {
    final $result = create();
    if (requestedDestination != null) {
      $result.requestedDestination = requestedDestination;
    }
    if (launchedDestination != null) {
      $result.launchedDestination = launchedDestination;
    }
    if (requested != null) {
      $result.requested = requested;
    }
    if (launched != null) {
      $result.launched = launched;
    }
    if (launchFence != null) {
      $result.launchFence = launchFence;
    }
    if (resumedFence != null) {
      $result.resumedFence = resumedFence;
    }
    return $result;
  }
  SettingsActivityStatus._() : super();
  factory SettingsActivityStatus.fromBuffer($core.List<$core.int> i,
          [$pb.ExtensionRegistry r = $pb.ExtensionRegistry.EMPTY]) =>
      create()..mergeFromBuffer(i, r);
  factory SettingsActivityStatus.fromJson($core.String i,
          [$pb.ExtensionRegistry r = $pb.ExtensionRegistry.EMPTY]) =>
      create()..mergeFromJson(i, r);

  static final $pb.BuilderInfo _i = $pb.BuilderInfo(
      _omitMessageNames ? '' : 'SettingsActivityStatus',
      package: const $pb.PackageName(_omitMessageNames ? '' : 'netpilot.v1'),
      createEmptyInstance: create)
    ..e<SettingsDestination>(
        1, _omitFieldNames ? '' : 'requestedDestination', $pb.PbFieldType.OE,
        defaultOrMaker: SettingsDestination.SETTINGS_DESTINATION_UNSPECIFIED,
        valueOf: SettingsDestination.valueOf,
        enumValues: SettingsDestination.values)
    ..e<SettingsDestination>(
        2, _omitFieldNames ? '' : 'launchedDestination', $pb.PbFieldType.OE,
        defaultOrMaker: SettingsDestination.SETTINGS_DESTINATION_UNSPECIFIED,
        valueOf: SettingsDestination.valueOf,
        enumValues: SettingsDestination.values)
    ..aOB(3, _omitFieldNames ? '' : 'requested')
    ..aOB(4, _omitFieldNames ? '' : 'launched')
    ..aOM<ActivityResumeFence>(5, _omitFieldNames ? '' : 'launchFence',
        subBuilder: ActivityResumeFence.create)
    ..aOM<ActivityResumeFence>(6, _omitFieldNames ? '' : 'resumedFence',
        subBuilder: ActivityResumeFence.create)
    ..hasRequiredFields = false;

  @$core.Deprecated('Using this can add significant overhead to your binary. '
      'Use [GeneratedMessageGenericExtensions.deepCopy] instead. '
      'Will be removed in next major version')
  SettingsActivityStatus clone() =>
      SettingsActivityStatus()..mergeFromMessage(this);
  @$core.Deprecated('Using this can add significant overhead to your binary. '
      'Use [GeneratedMessageGenericExtensions.rebuild] instead. '
      'Will be removed in next major version')
  SettingsActivityStatus copyWith(
          void Function(SettingsActivityStatus) updates) =>
      super.copyWith((message) => updates(message as SettingsActivityStatus))
          as SettingsActivityStatus;

  $pb.BuilderInfo get info_ => _i;

  @$core.pragma('dart2js:noInline')
  static SettingsActivityStatus create() => SettingsActivityStatus._();
  SettingsActivityStatus createEmptyInstance() => create();
  static $pb.PbList<SettingsActivityStatus> createRepeated() =>
      $pb.PbList<SettingsActivityStatus>();
  @$core.pragma('dart2js:noInline')
  static SettingsActivityStatus getDefault() => _defaultInstance ??=
      $pb.GeneratedMessage.$_defaultFor<SettingsActivityStatus>(create);
  static SettingsActivityStatus? _defaultInstance;

  @$pb.TagNumber(1)
  SettingsDestination get requestedDestination => $_getN(0);
  @$pb.TagNumber(1)
  set requestedDestination(SettingsDestination v) {
    $_setField(1, v);
  }

  @$pb.TagNumber(1)
  $core.bool hasRequestedDestination() => $_has(0);
  @$pb.TagNumber(1)
  void clearRequestedDestination() => $_clearField(1);

  @$pb.TagNumber(2)
  SettingsDestination get launchedDestination => $_getN(1);
  @$pb.TagNumber(2)
  set launchedDestination(SettingsDestination v) {
    $_setField(2, v);
  }

  @$pb.TagNumber(2)
  $core.bool hasLaunchedDestination() => $_has(1);
  @$pb.TagNumber(2)
  void clearLaunchedDestination() => $_clearField(2);

  @$pb.TagNumber(3)
  $core.bool get requested => $_getBF(2);
  @$pb.TagNumber(3)
  set requested($core.bool v) {
    $_setBool(2, v);
  }

  @$pb.TagNumber(3)
  $core.bool hasRequested() => $_has(2);
  @$pb.TagNumber(3)
  void clearRequested() => $_clearField(3);

  @$pb.TagNumber(4)
  $core.bool get launched => $_getBF(3);
  @$pb.TagNumber(4)
  set launched($core.bool v) {
    $_setBool(3, v);
  }

  @$pb.TagNumber(4)
  $core.bool hasLaunched() => $_has(3);
  @$pb.TagNumber(4)
  void clearLaunched() => $_clearField(4);

  @$pb.TagNumber(5)
  ActivityResumeFence get launchFence => $_getN(4);
  @$pb.TagNumber(5)
  set launchFence(ActivityResumeFence v) {
    $_setField(5, v);
  }

  @$pb.TagNumber(5)
  $core.bool hasLaunchFence() => $_has(4);
  @$pb.TagNumber(5)
  void clearLaunchFence() => $_clearField(5);
  @$pb.TagNumber(5)
  ActivityResumeFence ensureLaunchFence() => $_ensure(4);

  @$pb.TagNumber(6)
  ActivityResumeFence get resumedFence => $_getN(5);
  @$pb.TagNumber(6)
  set resumedFence(ActivityResumeFence v) {
    $_setField(6, v);
  }

  @$pb.TagNumber(6)
  $core.bool hasResumedFence() => $_has(5);
  @$pb.TagNumber(6)
  void clearResumedFence() => $_clearField(6);
  @$pb.TagNumber(6)
  ActivityResumeFence ensureResumedFence() => $_ensure(5);
}

class SettingsActivityCompleted extends $pb.GeneratedMessage {
  factory SettingsActivityCompleted() => create();
  SettingsActivityCompleted._() : super();
  factory SettingsActivityCompleted.fromBuffer($core.List<$core.int> i,
          [$pb.ExtensionRegistry r = $pb.ExtensionRegistry.EMPTY]) =>
      create()..mergeFromBuffer(i, r);
  factory SettingsActivityCompleted.fromJson($core.String i,
          [$pb.ExtensionRegistry r = $pb.ExtensionRegistry.EMPTY]) =>
      create()..mergeFromJson(i, r);

  static final $pb.BuilderInfo _i = $pb.BuilderInfo(
      _omitMessageNames ? '' : 'SettingsActivityCompleted',
      package: const $pb.PackageName(_omitMessageNames ? '' : 'netpilot.v1'),
      createEmptyInstance: create)
    ..hasRequiredFields = false;

  @$core.Deprecated('Using this can add significant overhead to your binary. '
      'Use [GeneratedMessageGenericExtensions.deepCopy] instead. '
      'Will be removed in next major version')
  SettingsActivityCompleted clone() =>
      SettingsActivityCompleted()..mergeFromMessage(this);
  @$core.Deprecated('Using this can add significant overhead to your binary. '
      'Use [GeneratedMessageGenericExtensions.rebuild] instead. '
      'Will be removed in next major version')
  SettingsActivityCompleted copyWith(
          void Function(SettingsActivityCompleted) updates) =>
      super.copyWith((message) => updates(message as SettingsActivityCompleted))
          as SettingsActivityCompleted;

  $pb.BuilderInfo get info_ => _i;

  @$core.pragma('dart2js:noInline')
  static SettingsActivityCompleted create() => SettingsActivityCompleted._();
  SettingsActivityCompleted createEmptyInstance() => create();
  static $pb.PbList<SettingsActivityCompleted> createRepeated() =>
      $pb.PbList<SettingsActivityCompleted>();
  @$core.pragma('dart2js:noInline')
  static SettingsActivityCompleted getDefault() => _defaultInstance ??=
      $pb.GeneratedMessage.$_defaultFor<SettingsActivityCompleted>(create);
  static SettingsActivityCompleted? _defaultInstance;
}

enum OpenSettingsResponse_Outcome { completed, cancelled, expired, notSet }

class OpenSettingsResponse extends $pb.GeneratedMessage {
  factory OpenSettingsResponse({
    ActivityRequestReceipt? receipt,
    SettingsActivityStatus? activity,
    SettingsActivityCompleted? completed,
    ActivityRequestCancelled? cancelled,
    ActivityRequestExpired? expired,
  }) {
    final $result = create();
    if (receipt != null) {
      $result.receipt = receipt;
    }
    if (activity != null) {
      $result.activity = activity;
    }
    if (completed != null) {
      $result.completed = completed;
    }
    if (cancelled != null) {
      $result.cancelled = cancelled;
    }
    if (expired != null) {
      $result.expired = expired;
    }
    return $result;
  }
  OpenSettingsResponse._() : super();
  factory OpenSettingsResponse.fromBuffer($core.List<$core.int> i,
          [$pb.ExtensionRegistry r = $pb.ExtensionRegistry.EMPTY]) =>
      create()..mergeFromBuffer(i, r);
  factory OpenSettingsResponse.fromJson($core.String i,
          [$pb.ExtensionRegistry r = $pb.ExtensionRegistry.EMPTY]) =>
      create()..mergeFromJson(i, r);

  static const $core.Map<$core.int, OpenSettingsResponse_Outcome>
      _OpenSettingsResponse_OutcomeByTag = {
    3: OpenSettingsResponse_Outcome.completed,
    4: OpenSettingsResponse_Outcome.cancelled,
    5: OpenSettingsResponse_Outcome.expired,
    0: OpenSettingsResponse_Outcome.notSet
  };
  static final $pb.BuilderInfo _i = $pb.BuilderInfo(
      _omitMessageNames ? '' : 'OpenSettingsResponse',
      package: const $pb.PackageName(_omitMessageNames ? '' : 'netpilot.v1'),
      createEmptyInstance: create)
    ..oo(0, [3, 4, 5])
    ..aOM<ActivityRequestReceipt>(1, _omitFieldNames ? '' : 'receipt',
        subBuilder: ActivityRequestReceipt.create)
    ..aOM<SettingsActivityStatus>(2, _omitFieldNames ? '' : 'activity',
        subBuilder: SettingsActivityStatus.create)
    ..aOM<SettingsActivityCompleted>(3, _omitFieldNames ? '' : 'completed',
        subBuilder: SettingsActivityCompleted.create)
    ..aOM<ActivityRequestCancelled>(4, _omitFieldNames ? '' : 'cancelled',
        subBuilder: ActivityRequestCancelled.create)
    ..aOM<ActivityRequestExpired>(5, _omitFieldNames ? '' : 'expired',
        subBuilder: ActivityRequestExpired.create)
    ..hasRequiredFields = false;

  @$core.Deprecated('Using this can add significant overhead to your binary. '
      'Use [GeneratedMessageGenericExtensions.deepCopy] instead. '
      'Will be removed in next major version')
  OpenSettingsResponse clone() =>
      OpenSettingsResponse()..mergeFromMessage(this);
  @$core.Deprecated('Using this can add significant overhead to your binary. '
      'Use [GeneratedMessageGenericExtensions.rebuild] instead. '
      'Will be removed in next major version')
  OpenSettingsResponse copyWith(void Function(OpenSettingsResponse) updates) =>
      super.copyWith((message) => updates(message as OpenSettingsResponse))
          as OpenSettingsResponse;

  $pb.BuilderInfo get info_ => _i;

  @$core.pragma('dart2js:noInline')
  static OpenSettingsResponse create() => OpenSettingsResponse._();
  OpenSettingsResponse createEmptyInstance() => create();
  static $pb.PbList<OpenSettingsResponse> createRepeated() =>
      $pb.PbList<OpenSettingsResponse>();
  @$core.pragma('dart2js:noInline')
  static OpenSettingsResponse getDefault() => _defaultInstance ??=
      $pb.GeneratedMessage.$_defaultFor<OpenSettingsResponse>(create);
  static OpenSettingsResponse? _defaultInstance;

  OpenSettingsResponse_Outcome whichOutcome() =>
      _OpenSettingsResponse_OutcomeByTag[$_whichOneof(0)]!;
  void clearOutcome() => $_clearField($_whichOneof(0));

  @$pb.TagNumber(1)
  ActivityRequestReceipt get receipt => $_getN(0);
  @$pb.TagNumber(1)
  set receipt(ActivityRequestReceipt v) {
    $_setField(1, v);
  }

  @$pb.TagNumber(1)
  $core.bool hasReceipt() => $_has(0);
  @$pb.TagNumber(1)
  void clearReceipt() => $_clearField(1);
  @$pb.TagNumber(1)
  ActivityRequestReceipt ensureReceipt() => $_ensure(0);

  @$pb.TagNumber(2)
  SettingsActivityStatus get activity => $_getN(1);
  @$pb.TagNumber(2)
  set activity(SettingsActivityStatus v) {
    $_setField(2, v);
  }

  @$pb.TagNumber(2)
  $core.bool hasActivity() => $_has(1);
  @$pb.TagNumber(2)
  void clearActivity() => $_clearField(2);
  @$pb.TagNumber(2)
  SettingsActivityStatus ensureActivity() => $_ensure(1);

  @$pb.TagNumber(3)
  SettingsActivityCompleted get completed => $_getN(2);
  @$pb.TagNumber(3)
  set completed(SettingsActivityCompleted v) {
    $_setField(3, v);
  }

  @$pb.TagNumber(3)
  $core.bool hasCompleted() => $_has(2);
  @$pb.TagNumber(3)
  void clearCompleted() => $_clearField(3);
  @$pb.TagNumber(3)
  SettingsActivityCompleted ensureCompleted() => $_ensure(2);

  @$pb.TagNumber(4)
  ActivityRequestCancelled get cancelled => $_getN(3);
  @$pb.TagNumber(4)
  set cancelled(ActivityRequestCancelled v) {
    $_setField(4, v);
  }

  @$pb.TagNumber(4)
  $core.bool hasCancelled() => $_has(3);
  @$pb.TagNumber(4)
  void clearCancelled() => $_clearField(4);
  @$pb.TagNumber(4)
  ActivityRequestCancelled ensureCancelled() => $_ensure(3);

  @$pb.TagNumber(5)
  ActivityRequestExpired get expired => $_getN(4);
  @$pb.TagNumber(5)
  set expired(ActivityRequestExpired v) {
    $_setField(5, v);
  }

  @$pb.TagNumber(5)
  $core.bool hasExpired() => $_has(4);
  @$pb.TagNumber(5)
  void clearExpired() => $_clearField(5);
  @$pb.TagNumber(5)
  ActivityRequestExpired ensureExpired() => $_ensure(4);
}

/// Diagnostics export remains below the negotiated 64 KiB request ceiling.
/// content_size_bytes is limited to 4 MiB and each chunk.data to 48 KiB. Chunks
/// are zero-indexed, immutable, replayable, and accepted in any order. The host
/// launches CREATE_DOCUMENT only after all chunk hashes and the aggregate hash
/// match this manifest. file_name is the requested/suggested document basename;
/// a provider may canonicalize or let the user rename it before completion.
class DiagnosticsExportManifest extends $pb.GeneratedMessage {
  factory DiagnosticsExportManifest({
    $core.String? fileName,
    $core.String? mediaType,
    $fixnum.Int64? contentSizeBytes,
    $core.String? contentSha256,
    $core.int? chunkCount,
  }) {
    final $result = create();
    if (fileName != null) {
      $result.fileName = fileName;
    }
    if (mediaType != null) {
      $result.mediaType = mediaType;
    }
    if (contentSizeBytes != null) {
      $result.contentSizeBytes = contentSizeBytes;
    }
    if (contentSha256 != null) {
      $result.contentSha256 = contentSha256;
    }
    if (chunkCount != null) {
      $result.chunkCount = chunkCount;
    }
    return $result;
  }
  DiagnosticsExportManifest._() : super();
  factory DiagnosticsExportManifest.fromBuffer($core.List<$core.int> i,
          [$pb.ExtensionRegistry r = $pb.ExtensionRegistry.EMPTY]) =>
      create()..mergeFromBuffer(i, r);
  factory DiagnosticsExportManifest.fromJson($core.String i,
          [$pb.ExtensionRegistry r = $pb.ExtensionRegistry.EMPTY]) =>
      create()..mergeFromJson(i, r);

  static final $pb.BuilderInfo _i = $pb.BuilderInfo(
      _omitMessageNames ? '' : 'DiagnosticsExportManifest',
      package: const $pb.PackageName(_omitMessageNames ? '' : 'netpilot.v1'),
      createEmptyInstance: create)
    ..aOS(1, _omitFieldNames ? '' : 'fileName')
    ..aOS(2, _omitFieldNames ? '' : 'mediaType')
    ..a<$fixnum.Int64>(
        3, _omitFieldNames ? '' : 'contentSizeBytes', $pb.PbFieldType.OU6,
        defaultOrMaker: $fixnum.Int64.ZERO)
    ..aOS(4, _omitFieldNames ? '' : 'contentSha256')
    ..a<$core.int>(5, _omitFieldNames ? '' : 'chunkCount', $pb.PbFieldType.OU3)
    ..hasRequiredFields = false;

  @$core.Deprecated('Using this can add significant overhead to your binary. '
      'Use [GeneratedMessageGenericExtensions.deepCopy] instead. '
      'Will be removed in next major version')
  DiagnosticsExportManifest clone() =>
      DiagnosticsExportManifest()..mergeFromMessage(this);
  @$core.Deprecated('Using this can add significant overhead to your binary. '
      'Use [GeneratedMessageGenericExtensions.rebuild] instead. '
      'Will be removed in next major version')
  DiagnosticsExportManifest copyWith(
          void Function(DiagnosticsExportManifest) updates) =>
      super.copyWith((message) => updates(message as DiagnosticsExportManifest))
          as DiagnosticsExportManifest;

  $pb.BuilderInfo get info_ => _i;

  @$core.pragma('dart2js:noInline')
  static DiagnosticsExportManifest create() => DiagnosticsExportManifest._();
  DiagnosticsExportManifest createEmptyInstance() => create();
  static $pb.PbList<DiagnosticsExportManifest> createRepeated() =>
      $pb.PbList<DiagnosticsExportManifest>();
  @$core.pragma('dart2js:noInline')
  static DiagnosticsExportManifest getDefault() => _defaultInstance ??=
      $pb.GeneratedMessage.$_defaultFor<DiagnosticsExportManifest>(create);
  static DiagnosticsExportManifest? _defaultInstance;

  @$pb.TagNumber(1)
  $core.String get fileName => $_getSZ(0);
  @$pb.TagNumber(1)
  set fileName($core.String v) {
    $_setString(0, v);
  }

  @$pb.TagNumber(1)
  $core.bool hasFileName() => $_has(0);
  @$pb.TagNumber(1)
  void clearFileName() => $_clearField(1);

  @$pb.TagNumber(2)
  $core.String get mediaType => $_getSZ(1);
  @$pb.TagNumber(2)
  set mediaType($core.String v) {
    $_setString(1, v);
  }

  @$pb.TagNumber(2)
  $core.bool hasMediaType() => $_has(1);
  @$pb.TagNumber(2)
  void clearMediaType() => $_clearField(2);

  @$pb.TagNumber(3)
  $fixnum.Int64 get contentSizeBytes => $_getI64(2);
  @$pb.TagNumber(3)
  set contentSizeBytes($fixnum.Int64 v) {
    $_setInt64(2, v);
  }

  @$pb.TagNumber(3)
  $core.bool hasContentSizeBytes() => $_has(2);
  @$pb.TagNumber(3)
  void clearContentSizeBytes() => $_clearField(3);

  @$pb.TagNumber(4)
  $core.String get contentSha256 => $_getSZ(3);
  @$pb.TagNumber(4)
  set contentSha256($core.String v) {
    $_setString(3, v);
  }

  @$pb.TagNumber(4)
  $core.bool hasContentSha256() => $_has(3);
  @$pb.TagNumber(4)
  void clearContentSha256() => $_clearField(4);

  @$pb.TagNumber(5)
  $core.int get chunkCount => $_getIZ(4);
  @$pb.TagNumber(5)
  set chunkCount($core.int v) {
    $_setUnsignedInt32(4, v);
  }

  @$pb.TagNumber(5)
  $core.bool hasChunkCount() => $_has(4);
  @$pb.TagNumber(5)
  void clearChunkCount() => $_clearField(5);
}

class DiagnosticsExportChunk extends $pb.GeneratedMessage {
  factory DiagnosticsExportChunk({
    $core.int? index,
    $core.List<$core.int>? data,
    $core.String? dataSha256,
  }) {
    final $result = create();
    if (index != null) {
      $result.index = index;
    }
    if (data != null) {
      $result.data = data;
    }
    if (dataSha256 != null) {
      $result.dataSha256 = dataSha256;
    }
    return $result;
  }
  DiagnosticsExportChunk._() : super();
  factory DiagnosticsExportChunk.fromBuffer($core.List<$core.int> i,
          [$pb.ExtensionRegistry r = $pb.ExtensionRegistry.EMPTY]) =>
      create()..mergeFromBuffer(i, r);
  factory DiagnosticsExportChunk.fromJson($core.String i,
          [$pb.ExtensionRegistry r = $pb.ExtensionRegistry.EMPTY]) =>
      create()..mergeFromJson(i, r);

  static final $pb.BuilderInfo _i = $pb.BuilderInfo(
      _omitMessageNames ? '' : 'DiagnosticsExportChunk',
      package: const $pb.PackageName(_omitMessageNames ? '' : 'netpilot.v1'),
      createEmptyInstance: create)
    ..a<$core.int>(1, _omitFieldNames ? '' : 'index', $pb.PbFieldType.OU3)
    ..a<$core.List<$core.int>>(
        2, _omitFieldNames ? '' : 'data', $pb.PbFieldType.OY)
    ..aOS(3, _omitFieldNames ? '' : 'dataSha256')
    ..hasRequiredFields = false;

  @$core.Deprecated('Using this can add significant overhead to your binary. '
      'Use [GeneratedMessageGenericExtensions.deepCopy] instead. '
      'Will be removed in next major version')
  DiagnosticsExportChunk clone() =>
      DiagnosticsExportChunk()..mergeFromMessage(this);
  @$core.Deprecated('Using this can add significant overhead to your binary. '
      'Use [GeneratedMessageGenericExtensions.rebuild] instead. '
      'Will be removed in next major version')
  DiagnosticsExportChunk copyWith(
          void Function(DiagnosticsExportChunk) updates) =>
      super.copyWith((message) => updates(message as DiagnosticsExportChunk))
          as DiagnosticsExportChunk;

  $pb.BuilderInfo get info_ => _i;

  @$core.pragma('dart2js:noInline')
  static DiagnosticsExportChunk create() => DiagnosticsExportChunk._();
  DiagnosticsExportChunk createEmptyInstance() => create();
  static $pb.PbList<DiagnosticsExportChunk> createRepeated() =>
      $pb.PbList<DiagnosticsExportChunk>();
  @$core.pragma('dart2js:noInline')
  static DiagnosticsExportChunk getDefault() => _defaultInstance ??=
      $pb.GeneratedMessage.$_defaultFor<DiagnosticsExportChunk>(create);
  static DiagnosticsExportChunk? _defaultInstance;

  @$pb.TagNumber(1)
  $core.int get index => $_getIZ(0);
  @$pb.TagNumber(1)
  set index($core.int v) {
    $_setUnsignedInt32(0, v);
  }

  @$pb.TagNumber(1)
  $core.bool hasIndex() => $_has(0);
  @$pb.TagNumber(1)
  void clearIndex() => $_clearField(1);

  @$pb.TagNumber(2)
  $core.List<$core.int> get data => $_getN(1);
  @$pb.TagNumber(2)
  set data($core.List<$core.int> v) {
    $_setBytes(1, v);
  }

  @$pb.TagNumber(2)
  $core.bool hasData() => $_has(1);
  @$pb.TagNumber(2)
  void clearData() => $_clearField(2);

  @$pb.TagNumber(3)
  $core.String get dataSha256 => $_getSZ(2);
  @$pb.TagNumber(3)
  set dataSha256($core.String v) {
    $_setString(2, v);
  }

  @$pb.TagNumber(3)
  $core.bool hasDataSha256() => $_has(2);
  @$pb.TagNumber(3)
  void clearDataSha256() => $_clearField(3);
}

class BeginExportDiagnosticsRequest extends $pb.GeneratedMessage {
  factory BeginExportDiagnosticsRequest({
    ActivityRequestRef? ref,
    DiagnosticsExportManifest? manifest,
    DiagnosticsExportChunk? firstChunk,
  }) {
    final $result = create();
    if (ref != null) {
      $result.ref = ref;
    }
    if (manifest != null) {
      $result.manifest = manifest;
    }
    if (firstChunk != null) {
      $result.firstChunk = firstChunk;
    }
    return $result;
  }
  BeginExportDiagnosticsRequest._() : super();
  factory BeginExportDiagnosticsRequest.fromBuffer($core.List<$core.int> i,
          [$pb.ExtensionRegistry r = $pb.ExtensionRegistry.EMPTY]) =>
      create()..mergeFromBuffer(i, r);
  factory BeginExportDiagnosticsRequest.fromJson($core.String i,
          [$pb.ExtensionRegistry r = $pb.ExtensionRegistry.EMPTY]) =>
      create()..mergeFromJson(i, r);

  static final $pb.BuilderInfo _i = $pb.BuilderInfo(
      _omitMessageNames ? '' : 'BeginExportDiagnosticsRequest',
      package: const $pb.PackageName(_omitMessageNames ? '' : 'netpilot.v1'),
      createEmptyInstance: create)
    ..aOM<ActivityRequestRef>(1, _omitFieldNames ? '' : 'ref',
        subBuilder: ActivityRequestRef.create)
    ..aOM<DiagnosticsExportManifest>(2, _omitFieldNames ? '' : 'manifest',
        subBuilder: DiagnosticsExportManifest.create)
    ..aOM<DiagnosticsExportChunk>(3, _omitFieldNames ? '' : 'firstChunk',
        subBuilder: DiagnosticsExportChunk.create)
    ..hasRequiredFields = false;

  @$core.Deprecated('Using this can add significant overhead to your binary. '
      'Use [GeneratedMessageGenericExtensions.deepCopy] instead. '
      'Will be removed in next major version')
  BeginExportDiagnosticsRequest clone() =>
      BeginExportDiagnosticsRequest()..mergeFromMessage(this);
  @$core.Deprecated('Using this can add significant overhead to your binary. '
      'Use [GeneratedMessageGenericExtensions.rebuild] instead. '
      'Will be removed in next major version')
  BeginExportDiagnosticsRequest copyWith(
          void Function(BeginExportDiagnosticsRequest) updates) =>
      super.copyWith(
              (message) => updates(message as BeginExportDiagnosticsRequest))
          as BeginExportDiagnosticsRequest;

  $pb.BuilderInfo get info_ => _i;

  @$core.pragma('dart2js:noInline')
  static BeginExportDiagnosticsRequest create() =>
      BeginExportDiagnosticsRequest._();
  BeginExportDiagnosticsRequest createEmptyInstance() => create();
  static $pb.PbList<BeginExportDiagnosticsRequest> createRepeated() =>
      $pb.PbList<BeginExportDiagnosticsRequest>();
  @$core.pragma('dart2js:noInline')
  static BeginExportDiagnosticsRequest getDefault() => _defaultInstance ??=
      $pb.GeneratedMessage.$_defaultFor<BeginExportDiagnosticsRequest>(create);
  static BeginExportDiagnosticsRequest? _defaultInstance;

  @$pb.TagNumber(1)
  ActivityRequestRef get ref => $_getN(0);
  @$pb.TagNumber(1)
  set ref(ActivityRequestRef v) {
    $_setField(1, v);
  }

  @$pb.TagNumber(1)
  $core.bool hasRef() => $_has(0);
  @$pb.TagNumber(1)
  void clearRef() => $_clearField(1);
  @$pb.TagNumber(1)
  ActivityRequestRef ensureRef() => $_ensure(0);

  @$pb.TagNumber(2)
  DiagnosticsExportManifest get manifest => $_getN(1);
  @$pb.TagNumber(2)
  set manifest(DiagnosticsExportManifest v) {
    $_setField(2, v);
  }

  @$pb.TagNumber(2)
  $core.bool hasManifest() => $_has(1);
  @$pb.TagNumber(2)
  void clearManifest() => $_clearField(2);
  @$pb.TagNumber(2)
  DiagnosticsExportManifest ensureManifest() => $_ensure(1);

  @$pb.TagNumber(3)
  DiagnosticsExportChunk get firstChunk => $_getN(2);
  @$pb.TagNumber(3)
  set firstChunk(DiagnosticsExportChunk v) {
    $_setField(3, v);
  }

  @$pb.TagNumber(3)
  $core.bool hasFirstChunk() => $_has(2);
  @$pb.TagNumber(3)
  void clearFirstChunk() => $_clearField(3);
  @$pb.TagNumber(3)
  DiagnosticsExportChunk ensureFirstChunk() => $_ensure(2);
}

class AppendDiagnosticsExportChunkRequest extends $pb.GeneratedMessage {
  factory AppendDiagnosticsExportChunkRequest({
    ActivityRequestRef? ref,
    DiagnosticsExportChunk? chunk,
  }) {
    final $result = create();
    if (ref != null) {
      $result.ref = ref;
    }
    if (chunk != null) {
      $result.chunk = chunk;
    }
    return $result;
  }
  AppendDiagnosticsExportChunkRequest._() : super();
  factory AppendDiagnosticsExportChunkRequest.fromBuffer(
          $core.List<$core.int> i,
          [$pb.ExtensionRegistry r = $pb.ExtensionRegistry.EMPTY]) =>
      create()..mergeFromBuffer(i, r);
  factory AppendDiagnosticsExportChunkRequest.fromJson($core.String i,
          [$pb.ExtensionRegistry r = $pb.ExtensionRegistry.EMPTY]) =>
      create()..mergeFromJson(i, r);

  static final $pb.BuilderInfo _i = $pb.BuilderInfo(
      _omitMessageNames ? '' : 'AppendDiagnosticsExportChunkRequest',
      package: const $pb.PackageName(_omitMessageNames ? '' : 'netpilot.v1'),
      createEmptyInstance: create)
    ..aOM<ActivityRequestRef>(1, _omitFieldNames ? '' : 'ref',
        subBuilder: ActivityRequestRef.create)
    ..aOM<DiagnosticsExportChunk>(2, _omitFieldNames ? '' : 'chunk',
        subBuilder: DiagnosticsExportChunk.create)
    ..hasRequiredFields = false;

  @$core.Deprecated('Using this can add significant overhead to your binary. '
      'Use [GeneratedMessageGenericExtensions.deepCopy] instead. '
      'Will be removed in next major version')
  AppendDiagnosticsExportChunkRequest clone() =>
      AppendDiagnosticsExportChunkRequest()..mergeFromMessage(this);
  @$core.Deprecated('Using this can add significant overhead to your binary. '
      'Use [GeneratedMessageGenericExtensions.rebuild] instead. '
      'Will be removed in next major version')
  AppendDiagnosticsExportChunkRequest copyWith(
          void Function(AppendDiagnosticsExportChunkRequest) updates) =>
      super.copyWith((message) =>
              updates(message as AppendDiagnosticsExportChunkRequest))
          as AppendDiagnosticsExportChunkRequest;

  $pb.BuilderInfo get info_ => _i;

  @$core.pragma('dart2js:noInline')
  static AppendDiagnosticsExportChunkRequest create() =>
      AppendDiagnosticsExportChunkRequest._();
  AppendDiagnosticsExportChunkRequest createEmptyInstance() => create();
  static $pb.PbList<AppendDiagnosticsExportChunkRequest> createRepeated() =>
      $pb.PbList<AppendDiagnosticsExportChunkRequest>();
  @$core.pragma('dart2js:noInline')
  static AppendDiagnosticsExportChunkRequest getDefault() =>
      _defaultInstance ??= $pb.GeneratedMessage.$_defaultFor<
          AppendDiagnosticsExportChunkRequest>(create);
  static AppendDiagnosticsExportChunkRequest? _defaultInstance;

  @$pb.TagNumber(1)
  ActivityRequestRef get ref => $_getN(0);
  @$pb.TagNumber(1)
  set ref(ActivityRequestRef v) {
    $_setField(1, v);
  }

  @$pb.TagNumber(1)
  $core.bool hasRef() => $_has(0);
  @$pb.TagNumber(1)
  void clearRef() => $_clearField(1);
  @$pb.TagNumber(1)
  ActivityRequestRef ensureRef() => $_ensure(0);

  @$pb.TagNumber(2)
  DiagnosticsExportChunk get chunk => $_getN(1);
  @$pb.TagNumber(2)
  set chunk(DiagnosticsExportChunk v) {
    $_setField(2, v);
  }

  @$pb.TagNumber(2)
  $core.bool hasChunk() => $_has(1);
  @$pb.TagNumber(2)
  void clearChunk() => $_clearField(2);
  @$pb.TagNumber(2)
  DiagnosticsExportChunk ensureChunk() => $_ensure(1);
}

enum ExportDiagnosticsRequest_Action { begin, appendChunk, query, notSet }

class ExportDiagnosticsRequest extends $pb.GeneratedMessage {
  factory ExportDiagnosticsRequest({
    BeginExportDiagnosticsRequest? begin,
    AppendDiagnosticsExportChunkRequest? appendChunk,
    QueryActivityRequest? query,
  }) {
    final $result = create();
    if (begin != null) {
      $result.begin = begin;
    }
    if (appendChunk != null) {
      $result.appendChunk = appendChunk;
    }
    if (query != null) {
      $result.query = query;
    }
    return $result;
  }
  ExportDiagnosticsRequest._() : super();
  factory ExportDiagnosticsRequest.fromBuffer($core.List<$core.int> i,
          [$pb.ExtensionRegistry r = $pb.ExtensionRegistry.EMPTY]) =>
      create()..mergeFromBuffer(i, r);
  factory ExportDiagnosticsRequest.fromJson($core.String i,
          [$pb.ExtensionRegistry r = $pb.ExtensionRegistry.EMPTY]) =>
      create()..mergeFromJson(i, r);

  static const $core.Map<$core.int, ExportDiagnosticsRequest_Action>
      _ExportDiagnosticsRequest_ActionByTag = {
    1: ExportDiagnosticsRequest_Action.begin,
    2: ExportDiagnosticsRequest_Action.appendChunk,
    3: ExportDiagnosticsRequest_Action.query,
    0: ExportDiagnosticsRequest_Action.notSet
  };
  static final $pb.BuilderInfo _i = $pb.BuilderInfo(
      _omitMessageNames ? '' : 'ExportDiagnosticsRequest',
      package: const $pb.PackageName(_omitMessageNames ? '' : 'netpilot.v1'),
      createEmptyInstance: create)
    ..oo(0, [1, 2, 3])
    ..aOM<BeginExportDiagnosticsRequest>(1, _omitFieldNames ? '' : 'begin',
        subBuilder: BeginExportDiagnosticsRequest.create)
    ..aOM<AppendDiagnosticsExportChunkRequest>(
        2, _omitFieldNames ? '' : 'appendChunk',
        subBuilder: AppendDiagnosticsExportChunkRequest.create)
    ..aOM<QueryActivityRequest>(3, _omitFieldNames ? '' : 'query',
        subBuilder: QueryActivityRequest.create)
    ..hasRequiredFields = false;

  @$core.Deprecated('Using this can add significant overhead to your binary. '
      'Use [GeneratedMessageGenericExtensions.deepCopy] instead. '
      'Will be removed in next major version')
  ExportDiagnosticsRequest clone() =>
      ExportDiagnosticsRequest()..mergeFromMessage(this);
  @$core.Deprecated('Using this can add significant overhead to your binary. '
      'Use [GeneratedMessageGenericExtensions.rebuild] instead. '
      'Will be removed in next major version')
  ExportDiagnosticsRequest copyWith(
          void Function(ExportDiagnosticsRequest) updates) =>
      super.copyWith((message) => updates(message as ExportDiagnosticsRequest))
          as ExportDiagnosticsRequest;

  $pb.BuilderInfo get info_ => _i;

  @$core.pragma('dart2js:noInline')
  static ExportDiagnosticsRequest create() => ExportDiagnosticsRequest._();
  ExportDiagnosticsRequest createEmptyInstance() => create();
  static $pb.PbList<ExportDiagnosticsRequest> createRepeated() =>
      $pb.PbList<ExportDiagnosticsRequest>();
  @$core.pragma('dart2js:noInline')
  static ExportDiagnosticsRequest getDefault() => _defaultInstance ??=
      $pb.GeneratedMessage.$_defaultFor<ExportDiagnosticsRequest>(create);
  static ExportDiagnosticsRequest? _defaultInstance;

  ExportDiagnosticsRequest_Action whichAction() =>
      _ExportDiagnosticsRequest_ActionByTag[$_whichOneof(0)]!;
  void clearAction() => $_clearField($_whichOneof(0));

  @$pb.TagNumber(1)
  BeginExportDiagnosticsRequest get begin => $_getN(0);
  @$pb.TagNumber(1)
  set begin(BeginExportDiagnosticsRequest v) {
    $_setField(1, v);
  }

  @$pb.TagNumber(1)
  $core.bool hasBegin() => $_has(0);
  @$pb.TagNumber(1)
  void clearBegin() => $_clearField(1);
  @$pb.TagNumber(1)
  BeginExportDiagnosticsRequest ensureBegin() => $_ensure(0);

  @$pb.TagNumber(2)
  AppendDiagnosticsExportChunkRequest get appendChunk => $_getN(1);
  @$pb.TagNumber(2)
  set appendChunk(AppendDiagnosticsExportChunkRequest v) {
    $_setField(2, v);
  }

  @$pb.TagNumber(2)
  $core.bool hasAppendChunk() => $_has(1);
  @$pb.TagNumber(2)
  void clearAppendChunk() => $_clearField(2);
  @$pb.TagNumber(2)
  AppendDiagnosticsExportChunkRequest ensureAppendChunk() => $_ensure(1);

  @$pb.TagNumber(3)
  QueryActivityRequest get query => $_getN(2);
  @$pb.TagNumber(3)
  set query(QueryActivityRequest v) {
    $_setField(3, v);
  }

  @$pb.TagNumber(3)
  $core.bool hasQuery() => $_has(2);
  @$pb.TagNumber(3)
  void clearQuery() => $_clearField(3);
  @$pb.TagNumber(3)
  QueryActivityRequest ensureQuery() => $_ensure(2);
}

class DiagnosticsExportProgress extends $pb.GeneratedMessage {
  factory DiagnosticsExportProgress({
    DiagnosticsExportManifest? manifest,
    $core.int? chunksReceived,
    $fixnum.Int64? bytesReceived,
  }) {
    final $result = create();
    if (manifest != null) {
      $result.manifest = manifest;
    }
    if (chunksReceived != null) {
      $result.chunksReceived = chunksReceived;
    }
    if (bytesReceived != null) {
      $result.bytesReceived = bytesReceived;
    }
    return $result;
  }
  DiagnosticsExportProgress._() : super();
  factory DiagnosticsExportProgress.fromBuffer($core.List<$core.int> i,
          [$pb.ExtensionRegistry r = $pb.ExtensionRegistry.EMPTY]) =>
      create()..mergeFromBuffer(i, r);
  factory DiagnosticsExportProgress.fromJson($core.String i,
          [$pb.ExtensionRegistry r = $pb.ExtensionRegistry.EMPTY]) =>
      create()..mergeFromJson(i, r);

  static final $pb.BuilderInfo _i = $pb.BuilderInfo(
      _omitMessageNames ? '' : 'DiagnosticsExportProgress',
      package: const $pb.PackageName(_omitMessageNames ? '' : 'netpilot.v1'),
      createEmptyInstance: create)
    ..aOM<DiagnosticsExportManifest>(1, _omitFieldNames ? '' : 'manifest',
        subBuilder: DiagnosticsExportManifest.create)
    ..a<$core.int>(
        2, _omitFieldNames ? '' : 'chunksReceived', $pb.PbFieldType.OU3)
    ..a<$fixnum.Int64>(
        3, _omitFieldNames ? '' : 'bytesReceived', $pb.PbFieldType.OU6,
        defaultOrMaker: $fixnum.Int64.ZERO)
    ..hasRequiredFields = false;

  @$core.Deprecated('Using this can add significant overhead to your binary. '
      'Use [GeneratedMessageGenericExtensions.deepCopy] instead. '
      'Will be removed in next major version')
  DiagnosticsExportProgress clone() =>
      DiagnosticsExportProgress()..mergeFromMessage(this);
  @$core.Deprecated('Using this can add significant overhead to your binary. '
      'Use [GeneratedMessageGenericExtensions.rebuild] instead. '
      'Will be removed in next major version')
  DiagnosticsExportProgress copyWith(
          void Function(DiagnosticsExportProgress) updates) =>
      super.copyWith((message) => updates(message as DiagnosticsExportProgress))
          as DiagnosticsExportProgress;

  $pb.BuilderInfo get info_ => _i;

  @$core.pragma('dart2js:noInline')
  static DiagnosticsExportProgress create() => DiagnosticsExportProgress._();
  DiagnosticsExportProgress createEmptyInstance() => create();
  static $pb.PbList<DiagnosticsExportProgress> createRepeated() =>
      $pb.PbList<DiagnosticsExportProgress>();
  @$core.pragma('dart2js:noInline')
  static DiagnosticsExportProgress getDefault() => _defaultInstance ??=
      $pb.GeneratedMessage.$_defaultFor<DiagnosticsExportProgress>(create);
  static DiagnosticsExportProgress? _defaultInstance;

  @$pb.TagNumber(1)
  DiagnosticsExportManifest get manifest => $_getN(0);
  @$pb.TagNumber(1)
  set manifest(DiagnosticsExportManifest v) {
    $_setField(1, v);
  }

  @$pb.TagNumber(1)
  $core.bool hasManifest() => $_has(0);
  @$pb.TagNumber(1)
  void clearManifest() => $_clearField(1);
  @$pb.TagNumber(1)
  DiagnosticsExportManifest ensureManifest() => $_ensure(0);

  @$pb.TagNumber(2)
  $core.int get chunksReceived => $_getIZ(1);
  @$pb.TagNumber(2)
  set chunksReceived($core.int v) {
    $_setUnsignedInt32(1, v);
  }

  @$pb.TagNumber(2)
  $core.bool hasChunksReceived() => $_has(1);
  @$pb.TagNumber(2)
  void clearChunksReceived() => $_clearField(2);

  @$pb.TagNumber(3)
  $fixnum.Int64 get bytesReceived => $_getI64(2);
  @$pb.TagNumber(3)
  set bytesReceived($fixnum.Int64 v) {
    $_setInt64(2, v);
  }

  @$pb.TagNumber(3)
  $core.bool hasBytesReceived() => $_has(2);
  @$pb.TagNumber(3)
  void clearBytesReceived() => $_clearField(3);
}

class DiagnosticsExportCompleted extends $pb.GeneratedMessage {
  factory DiagnosticsExportCompleted({
    $core.String? fileName,
    $core.String? destinationUri,
    $fixnum.Int64? bytesWritten,
    $core.String? contentSha256,
  }) {
    final $result = create();
    if (fileName != null) {
      $result.fileName = fileName;
    }
    if (destinationUri != null) {
      $result.destinationUri = destinationUri;
    }
    if (bytesWritten != null) {
      $result.bytesWritten = bytesWritten;
    }
    if (contentSha256 != null) {
      $result.contentSha256 = contentSha256;
    }
    return $result;
  }
  DiagnosticsExportCompleted._() : super();
  factory DiagnosticsExportCompleted.fromBuffer($core.List<$core.int> i,
          [$pb.ExtensionRegistry r = $pb.ExtensionRegistry.EMPTY]) =>
      create()..mergeFromBuffer(i, r);
  factory DiagnosticsExportCompleted.fromJson($core.String i,
          [$pb.ExtensionRegistry r = $pb.ExtensionRegistry.EMPTY]) =>
      create()..mergeFromJson(i, r);

  static final $pb.BuilderInfo _i = $pb.BuilderInfo(
      _omitMessageNames ? '' : 'DiagnosticsExportCompleted',
      package: const $pb.PackageName(_omitMessageNames ? '' : 'netpilot.v1'),
      createEmptyInstance: create)
    ..aOS(1, _omitFieldNames ? '' : 'fileName')
    ..aOS(2, _omitFieldNames ? '' : 'destinationUri')
    ..a<$fixnum.Int64>(
        3, _omitFieldNames ? '' : 'bytesWritten', $pb.PbFieldType.OU6,
        defaultOrMaker: $fixnum.Int64.ZERO)
    ..aOS(4, _omitFieldNames ? '' : 'contentSha256')
    ..hasRequiredFields = false;

  @$core.Deprecated('Using this can add significant overhead to your binary. '
      'Use [GeneratedMessageGenericExtensions.deepCopy] instead. '
      'Will be removed in next major version')
  DiagnosticsExportCompleted clone() =>
      DiagnosticsExportCompleted()..mergeFromMessage(this);
  @$core.Deprecated('Using this can add significant overhead to your binary. '
      'Use [GeneratedMessageGenericExtensions.rebuild] instead. '
      'Will be removed in next major version')
  DiagnosticsExportCompleted copyWith(
          void Function(DiagnosticsExportCompleted) updates) =>
      super.copyWith(
              (message) => updates(message as DiagnosticsExportCompleted))
          as DiagnosticsExportCompleted;

  $pb.BuilderInfo get info_ => _i;

  @$core.pragma('dart2js:noInline')
  static DiagnosticsExportCompleted create() => DiagnosticsExportCompleted._();
  DiagnosticsExportCompleted createEmptyInstance() => create();
  static $pb.PbList<DiagnosticsExportCompleted> createRepeated() =>
      $pb.PbList<DiagnosticsExportCompleted>();
  @$core.pragma('dart2js:noInline')
  static DiagnosticsExportCompleted getDefault() => _defaultInstance ??=
      $pb.GeneratedMessage.$_defaultFor<DiagnosticsExportCompleted>(create);
  static DiagnosticsExportCompleted? _defaultInstance;

  /// The actual safe basename reported by the document provider. It may differ
  /// from DiagnosticsExportManifest.file_name.
  @$pb.TagNumber(1)
  $core.String get fileName => $_getSZ(0);
  @$pb.TagNumber(1)
  set fileName($core.String v) {
    $_setString(0, v);
  }

  @$pb.TagNumber(1)
  $core.bool hasFileName() => $_has(0);
  @$pb.TagNumber(1)
  void clearFileName() => $_clearField(1);

  @$pb.TagNumber(2)
  $core.String get destinationUri => $_getSZ(1);
  @$pb.TagNumber(2)
  set destinationUri($core.String v) {
    $_setString(1, v);
  }

  @$pb.TagNumber(2)
  $core.bool hasDestinationUri() => $_has(1);
  @$pb.TagNumber(2)
  void clearDestinationUri() => $_clearField(2);

  @$pb.TagNumber(3)
  $fixnum.Int64 get bytesWritten => $_getI64(2);
  @$pb.TagNumber(3)
  set bytesWritten($fixnum.Int64 v) {
    $_setInt64(2, v);
  }

  @$pb.TagNumber(3)
  $core.bool hasBytesWritten() => $_has(2);
  @$pb.TagNumber(3)
  void clearBytesWritten() => $_clearField(3);

  @$pb.TagNumber(4)
  $core.String get contentSha256 => $_getSZ(3);
  @$pb.TagNumber(4)
  set contentSha256($core.String v) {
    $_setString(3, v);
  }

  @$pb.TagNumber(4)
  $core.bool hasContentSha256() => $_has(3);
  @$pb.TagNumber(4)
  void clearContentSha256() => $_clearField(4);
}

enum ExportDiagnosticsResponse_Outcome { completed, cancelled, expired, notSet }

class ExportDiagnosticsResponse extends $pb.GeneratedMessage {
  factory ExportDiagnosticsResponse({
    ActivityRequestReceipt? receipt,
    DiagnosticsExportProgress? progress,
    DiagnosticsExportCompleted? completed,
    ActivityRequestCancelled? cancelled,
    ActivityRequestExpired? expired,
  }) {
    final $result = create();
    if (receipt != null) {
      $result.receipt = receipt;
    }
    if (progress != null) {
      $result.progress = progress;
    }
    if (completed != null) {
      $result.completed = completed;
    }
    if (cancelled != null) {
      $result.cancelled = cancelled;
    }
    if (expired != null) {
      $result.expired = expired;
    }
    return $result;
  }
  ExportDiagnosticsResponse._() : super();
  factory ExportDiagnosticsResponse.fromBuffer($core.List<$core.int> i,
          [$pb.ExtensionRegistry r = $pb.ExtensionRegistry.EMPTY]) =>
      create()..mergeFromBuffer(i, r);
  factory ExportDiagnosticsResponse.fromJson($core.String i,
          [$pb.ExtensionRegistry r = $pb.ExtensionRegistry.EMPTY]) =>
      create()..mergeFromJson(i, r);

  static const $core.Map<$core.int, ExportDiagnosticsResponse_Outcome>
      _ExportDiagnosticsResponse_OutcomeByTag = {
    3: ExportDiagnosticsResponse_Outcome.completed,
    4: ExportDiagnosticsResponse_Outcome.cancelled,
    5: ExportDiagnosticsResponse_Outcome.expired,
    0: ExportDiagnosticsResponse_Outcome.notSet
  };
  static final $pb.BuilderInfo _i = $pb.BuilderInfo(
      _omitMessageNames ? '' : 'ExportDiagnosticsResponse',
      package: const $pb.PackageName(_omitMessageNames ? '' : 'netpilot.v1'),
      createEmptyInstance: create)
    ..oo(0, [3, 4, 5])
    ..aOM<ActivityRequestReceipt>(1, _omitFieldNames ? '' : 'receipt',
        subBuilder: ActivityRequestReceipt.create)
    ..aOM<DiagnosticsExportProgress>(2, _omitFieldNames ? '' : 'progress',
        subBuilder: DiagnosticsExportProgress.create)
    ..aOM<DiagnosticsExportCompleted>(3, _omitFieldNames ? '' : 'completed',
        subBuilder: DiagnosticsExportCompleted.create)
    ..aOM<ActivityRequestCancelled>(4, _omitFieldNames ? '' : 'cancelled',
        subBuilder: ActivityRequestCancelled.create)
    ..aOM<ActivityRequestExpired>(5, _omitFieldNames ? '' : 'expired',
        subBuilder: ActivityRequestExpired.create)
    ..hasRequiredFields = false;

  @$core.Deprecated('Using this can add significant overhead to your binary. '
      'Use [GeneratedMessageGenericExtensions.deepCopy] instead. '
      'Will be removed in next major version')
  ExportDiagnosticsResponse clone() =>
      ExportDiagnosticsResponse()..mergeFromMessage(this);
  @$core.Deprecated('Using this can add significant overhead to your binary. '
      'Use [GeneratedMessageGenericExtensions.rebuild] instead. '
      'Will be removed in next major version')
  ExportDiagnosticsResponse copyWith(
          void Function(ExportDiagnosticsResponse) updates) =>
      super.copyWith((message) => updates(message as ExportDiagnosticsResponse))
          as ExportDiagnosticsResponse;

  $pb.BuilderInfo get info_ => _i;

  @$core.pragma('dart2js:noInline')
  static ExportDiagnosticsResponse create() => ExportDiagnosticsResponse._();
  ExportDiagnosticsResponse createEmptyInstance() => create();
  static $pb.PbList<ExportDiagnosticsResponse> createRepeated() =>
      $pb.PbList<ExportDiagnosticsResponse>();
  @$core.pragma('dart2js:noInline')
  static ExportDiagnosticsResponse getDefault() => _defaultInstance ??=
      $pb.GeneratedMessage.$_defaultFor<ExportDiagnosticsResponse>(create);
  static ExportDiagnosticsResponse? _defaultInstance;

  ExportDiagnosticsResponse_Outcome whichOutcome() =>
      _ExportDiagnosticsResponse_OutcomeByTag[$_whichOneof(0)]!;
  void clearOutcome() => $_clearField($_whichOneof(0));

  @$pb.TagNumber(1)
  ActivityRequestReceipt get receipt => $_getN(0);
  @$pb.TagNumber(1)
  set receipt(ActivityRequestReceipt v) {
    $_setField(1, v);
  }

  @$pb.TagNumber(1)
  $core.bool hasReceipt() => $_has(0);
  @$pb.TagNumber(1)
  void clearReceipt() => $_clearField(1);
  @$pb.TagNumber(1)
  ActivityRequestReceipt ensureReceipt() => $_ensure(0);

  @$pb.TagNumber(2)
  DiagnosticsExportProgress get progress => $_getN(1);
  @$pb.TagNumber(2)
  set progress(DiagnosticsExportProgress v) {
    $_setField(2, v);
  }

  @$pb.TagNumber(2)
  $core.bool hasProgress() => $_has(1);
  @$pb.TagNumber(2)
  void clearProgress() => $_clearField(2);
  @$pb.TagNumber(2)
  DiagnosticsExportProgress ensureProgress() => $_ensure(1);

  @$pb.TagNumber(3)
  DiagnosticsExportCompleted get completed => $_getN(2);
  @$pb.TagNumber(3)
  set completed(DiagnosticsExportCompleted v) {
    $_setField(3, v);
  }

  @$pb.TagNumber(3)
  $core.bool hasCompleted() => $_has(2);
  @$pb.TagNumber(3)
  void clearCompleted() => $_clearField(3);
  @$pb.TagNumber(3)
  DiagnosticsExportCompleted ensureCompleted() => $_ensure(2);

  @$pb.TagNumber(4)
  ActivityRequestCancelled get cancelled => $_getN(3);
  @$pb.TagNumber(4)
  set cancelled(ActivityRequestCancelled v) {
    $_setField(4, v);
  }

  @$pb.TagNumber(4)
  $core.bool hasCancelled() => $_has(3);
  @$pb.TagNumber(4)
  void clearCancelled() => $_clearField(4);
  @$pb.TagNumber(4)
  ActivityRequestCancelled ensureCancelled() => $_ensure(3);

  @$pb.TagNumber(5)
  ActivityRequestExpired get expired => $_getN(4);
  @$pb.TagNumber(5)
  set expired(ActivityRequestExpired v) {
    $_setField(5, v);
  }

  @$pb.TagNumber(5)
  $core.bool hasExpired() => $_has(4);
  @$pb.TagNumber(5)
  void clearExpired() => $_clearField(5);
  @$pb.TagNumber(5)
  ActivityRequestExpired ensureExpired() => $_ensure(4);
}

class BeginPickProfileFileRequest extends $pb.GeneratedMessage {
  factory BeginPickProfileFileRequest({
    ActivityRequestRef? ref,
  }) {
    final $result = create();
    if (ref != null) {
      $result.ref = ref;
    }
    return $result;
  }
  BeginPickProfileFileRequest._() : super();
  factory BeginPickProfileFileRequest.fromBuffer($core.List<$core.int> i,
          [$pb.ExtensionRegistry r = $pb.ExtensionRegistry.EMPTY]) =>
      create()..mergeFromBuffer(i, r);
  factory BeginPickProfileFileRequest.fromJson($core.String i,
          [$pb.ExtensionRegistry r = $pb.ExtensionRegistry.EMPTY]) =>
      create()..mergeFromJson(i, r);

  static final $pb.BuilderInfo _i = $pb.BuilderInfo(
      _omitMessageNames ? '' : 'BeginPickProfileFileRequest',
      package: const $pb.PackageName(_omitMessageNames ? '' : 'netpilot.v1'),
      createEmptyInstance: create)
    ..aOM<ActivityRequestRef>(1, _omitFieldNames ? '' : 'ref',
        subBuilder: ActivityRequestRef.create)
    ..hasRequiredFields = false;

  @$core.Deprecated('Using this can add significant overhead to your binary. '
      'Use [GeneratedMessageGenericExtensions.deepCopy] instead. '
      'Will be removed in next major version')
  BeginPickProfileFileRequest clone() =>
      BeginPickProfileFileRequest()..mergeFromMessage(this);
  @$core.Deprecated('Using this can add significant overhead to your binary. '
      'Use [GeneratedMessageGenericExtensions.rebuild] instead. '
      'Will be removed in next major version')
  BeginPickProfileFileRequest copyWith(
          void Function(BeginPickProfileFileRequest) updates) =>
      super.copyWith(
              (message) => updates(message as BeginPickProfileFileRequest))
          as BeginPickProfileFileRequest;

  $pb.BuilderInfo get info_ => _i;

  @$core.pragma('dart2js:noInline')
  static BeginPickProfileFileRequest create() =>
      BeginPickProfileFileRequest._();
  BeginPickProfileFileRequest createEmptyInstance() => create();
  static $pb.PbList<BeginPickProfileFileRequest> createRepeated() =>
      $pb.PbList<BeginPickProfileFileRequest>();
  @$core.pragma('dart2js:noInline')
  static BeginPickProfileFileRequest getDefault() => _defaultInstance ??=
      $pb.GeneratedMessage.$_defaultFor<BeginPickProfileFileRequest>(create);
  static BeginPickProfileFileRequest? _defaultInstance;

  @$pb.TagNumber(1)
  ActivityRequestRef get ref => $_getN(0);
  @$pb.TagNumber(1)
  set ref(ActivityRequestRef v) {
    $_setField(1, v);
  }

  @$pb.TagNumber(1)
  $core.bool hasRef() => $_has(0);
  @$pb.TagNumber(1)
  void clearRef() => $_clearField(1);
  @$pb.TagNumber(1)
  ActivityRequestRef ensureRef() => $_ensure(0);
}

enum PickProfileFileRequest_Action { begin, query, notSet }

class PickProfileFileRequest extends $pb.GeneratedMessage {
  factory PickProfileFileRequest({
    BeginPickProfileFileRequest? begin,
    QueryActivityRequest? query,
  }) {
    final $result = create();
    if (begin != null) {
      $result.begin = begin;
    }
    if (query != null) {
      $result.query = query;
    }
    return $result;
  }
  PickProfileFileRequest._() : super();
  factory PickProfileFileRequest.fromBuffer($core.List<$core.int> i,
          [$pb.ExtensionRegistry r = $pb.ExtensionRegistry.EMPTY]) =>
      create()..mergeFromBuffer(i, r);
  factory PickProfileFileRequest.fromJson($core.String i,
          [$pb.ExtensionRegistry r = $pb.ExtensionRegistry.EMPTY]) =>
      create()..mergeFromJson(i, r);

  static const $core.Map<$core.int, PickProfileFileRequest_Action>
      _PickProfileFileRequest_ActionByTag = {
    1: PickProfileFileRequest_Action.begin,
    2: PickProfileFileRequest_Action.query,
    0: PickProfileFileRequest_Action.notSet
  };
  static final $pb.BuilderInfo _i = $pb.BuilderInfo(
      _omitMessageNames ? '' : 'PickProfileFileRequest',
      package: const $pb.PackageName(_omitMessageNames ? '' : 'netpilot.v1'),
      createEmptyInstance: create)
    ..oo(0, [1, 2])
    ..aOM<BeginPickProfileFileRequest>(1, _omitFieldNames ? '' : 'begin',
        subBuilder: BeginPickProfileFileRequest.create)
    ..aOM<QueryActivityRequest>(2, _omitFieldNames ? '' : 'query',
        subBuilder: QueryActivityRequest.create)
    ..hasRequiredFields = false;

  @$core.Deprecated('Using this can add significant overhead to your binary. '
      'Use [GeneratedMessageGenericExtensions.deepCopy] instead. '
      'Will be removed in next major version')
  PickProfileFileRequest clone() =>
      PickProfileFileRequest()..mergeFromMessage(this);
  @$core.Deprecated('Using this can add significant overhead to your binary. '
      'Use [GeneratedMessageGenericExtensions.rebuild] instead. '
      'Will be removed in next major version')
  PickProfileFileRequest copyWith(
          void Function(PickProfileFileRequest) updates) =>
      super.copyWith((message) => updates(message as PickProfileFileRequest))
          as PickProfileFileRequest;

  $pb.BuilderInfo get info_ => _i;

  @$core.pragma('dart2js:noInline')
  static PickProfileFileRequest create() => PickProfileFileRequest._();
  PickProfileFileRequest createEmptyInstance() => create();
  static $pb.PbList<PickProfileFileRequest> createRepeated() =>
      $pb.PbList<PickProfileFileRequest>();
  @$core.pragma('dart2js:noInline')
  static PickProfileFileRequest getDefault() => _defaultInstance ??=
      $pb.GeneratedMessage.$_defaultFor<PickProfileFileRequest>(create);
  static PickProfileFileRequest? _defaultInstance;

  PickProfileFileRequest_Action whichAction() =>
      _PickProfileFileRequest_ActionByTag[$_whichOneof(0)]!;
  void clearAction() => $_clearField($_whichOneof(0));

  @$pb.TagNumber(1)
  BeginPickProfileFileRequest get begin => $_getN(0);
  @$pb.TagNumber(1)
  set begin(BeginPickProfileFileRequest v) {
    $_setField(1, v);
  }

  @$pb.TagNumber(1)
  $core.bool hasBegin() => $_has(0);
  @$pb.TagNumber(1)
  void clearBegin() => $_clearField(1);
  @$pb.TagNumber(1)
  BeginPickProfileFileRequest ensureBegin() => $_ensure(0);

  @$pb.TagNumber(2)
  QueryActivityRequest get query => $_getN(1);
  @$pb.TagNumber(2)
  set query(QueryActivityRequest v) {
    $_setField(2, v);
  }

  @$pb.TagNumber(2)
  $core.bool hasQuery() => $_has(1);
  @$pb.TagNumber(2)
  void clearQuery() => $_clearField(2);
  @$pb.TagNumber(2)
  QueryActivityRequest ensureQuery() => $_ensure(1);
}

class PickedProfileFile extends $pb.GeneratedMessage {
  factory PickedProfileFile({
    $core.String? sourceName,
    ProfileContentLease? contentLease,
  }) {
    final $result = create();
    if (sourceName != null) {
      $result.sourceName = sourceName;
    }
    if (contentLease != null) {
      $result.contentLease = contentLease;
    }
    return $result;
  }
  PickedProfileFile._() : super();
  factory PickedProfileFile.fromBuffer($core.List<$core.int> i,
          [$pb.ExtensionRegistry r = $pb.ExtensionRegistry.EMPTY]) =>
      create()..mergeFromBuffer(i, r);
  factory PickedProfileFile.fromJson($core.String i,
          [$pb.ExtensionRegistry r = $pb.ExtensionRegistry.EMPTY]) =>
      create()..mergeFromJson(i, r);

  static final $pb.BuilderInfo _i = $pb.BuilderInfo(
      _omitMessageNames ? '' : 'PickedProfileFile',
      package: const $pb.PackageName(_omitMessageNames ? '' : 'netpilot.v1'),
      createEmptyInstance: create)
    ..aOS(1, _omitFieldNames ? '' : 'sourceName')
    ..aOM<ProfileContentLease>(5, _omitFieldNames ? '' : 'contentLease',
        subBuilder: ProfileContentLease.create)
    ..hasRequiredFields = false;

  @$core.Deprecated('Using this can add significant overhead to your binary. '
      'Use [GeneratedMessageGenericExtensions.deepCopy] instead. '
      'Will be removed in next major version')
  PickedProfileFile clone() => PickedProfileFile()..mergeFromMessage(this);
  @$core.Deprecated('Using this can add significant overhead to your binary. '
      'Use [GeneratedMessageGenericExtensions.rebuild] instead. '
      'Will be removed in next major version')
  PickedProfileFile copyWith(void Function(PickedProfileFile) updates) =>
      super.copyWith((message) => updates(message as PickedProfileFile))
          as PickedProfileFile;

  $pb.BuilderInfo get info_ => _i;

  @$core.pragma('dart2js:noInline')
  static PickedProfileFile create() => PickedProfileFile._();
  PickedProfileFile createEmptyInstance() => create();
  static $pb.PbList<PickedProfileFile> createRepeated() =>
      $pb.PbList<PickedProfileFile>();
  @$core.pragma('dart2js:noInline')
  static PickedProfileFile getDefault() => _defaultInstance ??=
      $pb.GeneratedMessage.$_defaultFor<PickedProfileFile>(create);
  static PickedProfileFile? _defaultInstance;

  @$pb.TagNumber(1)
  $core.String get sourceName => $_getSZ(0);
  @$pb.TagNumber(1)
  set sourceName($core.String v) {
    $_setString(0, v);
  }

  @$pb.TagNumber(1)
  $core.bool hasSourceName() => $_has(0);
  @$pb.TagNumber(1)
  void clearSourceName() => $_clearField(1);

  /// OP211 streams the selected document through OP125 before publishing this
  /// terminal result. Flutter never receives or re-uploads the raw file body.
  @$pb.TagNumber(5)
  ProfileContentLease get contentLease => $_getN(1);
  @$pb.TagNumber(5)
  set contentLease(ProfileContentLease v) {
    $_setField(5, v);
  }

  @$pb.TagNumber(5)
  $core.bool hasContentLease() => $_has(1);
  @$pb.TagNumber(5)
  void clearContentLease() => $_clearField(5);
  @$pb.TagNumber(5)
  ProfileContentLease ensureContentLease() => $_ensure(1);
}

enum PickProfileFileResponse_Outcome { completed, cancelled, expired, notSet }

class PickProfileFileResponse extends $pb.GeneratedMessage {
  factory PickProfileFileResponse({
    ActivityRequestReceipt? receipt,
    PickedProfileFile? completed,
    ActivityRequestCancelled? cancelled,
    ActivityRequestExpired? expired,
  }) {
    final $result = create();
    if (receipt != null) {
      $result.receipt = receipt;
    }
    if (completed != null) {
      $result.completed = completed;
    }
    if (cancelled != null) {
      $result.cancelled = cancelled;
    }
    if (expired != null) {
      $result.expired = expired;
    }
    return $result;
  }
  PickProfileFileResponse._() : super();
  factory PickProfileFileResponse.fromBuffer($core.List<$core.int> i,
          [$pb.ExtensionRegistry r = $pb.ExtensionRegistry.EMPTY]) =>
      create()..mergeFromBuffer(i, r);
  factory PickProfileFileResponse.fromJson($core.String i,
          [$pb.ExtensionRegistry r = $pb.ExtensionRegistry.EMPTY]) =>
      create()..mergeFromJson(i, r);

  static const $core.Map<$core.int, PickProfileFileResponse_Outcome>
      _PickProfileFileResponse_OutcomeByTag = {
    2: PickProfileFileResponse_Outcome.completed,
    3: PickProfileFileResponse_Outcome.cancelled,
    4: PickProfileFileResponse_Outcome.expired,
    0: PickProfileFileResponse_Outcome.notSet
  };
  static final $pb.BuilderInfo _i = $pb.BuilderInfo(
      _omitMessageNames ? '' : 'PickProfileFileResponse',
      package: const $pb.PackageName(_omitMessageNames ? '' : 'netpilot.v1'),
      createEmptyInstance: create)
    ..oo(0, [2, 3, 4])
    ..aOM<ActivityRequestReceipt>(1, _omitFieldNames ? '' : 'receipt',
        subBuilder: ActivityRequestReceipt.create)
    ..aOM<PickedProfileFile>(2, _omitFieldNames ? '' : 'completed',
        subBuilder: PickedProfileFile.create)
    ..aOM<ActivityRequestCancelled>(3, _omitFieldNames ? '' : 'cancelled',
        subBuilder: ActivityRequestCancelled.create)
    ..aOM<ActivityRequestExpired>(4, _omitFieldNames ? '' : 'expired',
        subBuilder: ActivityRequestExpired.create)
    ..hasRequiredFields = false;

  @$core.Deprecated('Using this can add significant overhead to your binary. '
      'Use [GeneratedMessageGenericExtensions.deepCopy] instead. '
      'Will be removed in next major version')
  PickProfileFileResponse clone() =>
      PickProfileFileResponse()..mergeFromMessage(this);
  @$core.Deprecated('Using this can add significant overhead to your binary. '
      'Use [GeneratedMessageGenericExtensions.rebuild] instead. '
      'Will be removed in next major version')
  PickProfileFileResponse copyWith(
          void Function(PickProfileFileResponse) updates) =>
      super.copyWith((message) => updates(message as PickProfileFileResponse))
          as PickProfileFileResponse;

  $pb.BuilderInfo get info_ => _i;

  @$core.pragma('dart2js:noInline')
  static PickProfileFileResponse create() => PickProfileFileResponse._();
  PickProfileFileResponse createEmptyInstance() => create();
  static $pb.PbList<PickProfileFileResponse> createRepeated() =>
      $pb.PbList<PickProfileFileResponse>();
  @$core.pragma('dart2js:noInline')
  static PickProfileFileResponse getDefault() => _defaultInstance ??=
      $pb.GeneratedMessage.$_defaultFor<PickProfileFileResponse>(create);
  static PickProfileFileResponse? _defaultInstance;

  PickProfileFileResponse_Outcome whichOutcome() =>
      _PickProfileFileResponse_OutcomeByTag[$_whichOneof(0)]!;
  void clearOutcome() => $_clearField($_whichOneof(0));

  @$pb.TagNumber(1)
  ActivityRequestReceipt get receipt => $_getN(0);
  @$pb.TagNumber(1)
  set receipt(ActivityRequestReceipt v) {
    $_setField(1, v);
  }

  @$pb.TagNumber(1)
  $core.bool hasReceipt() => $_has(0);
  @$pb.TagNumber(1)
  void clearReceipt() => $_clearField(1);
  @$pb.TagNumber(1)
  ActivityRequestReceipt ensureReceipt() => $_ensure(0);

  @$pb.TagNumber(2)
  PickedProfileFile get completed => $_getN(1);
  @$pb.TagNumber(2)
  set completed(PickedProfileFile v) {
    $_setField(2, v);
  }

  @$pb.TagNumber(2)
  $core.bool hasCompleted() => $_has(1);
  @$pb.TagNumber(2)
  void clearCompleted() => $_clearField(2);
  @$pb.TagNumber(2)
  PickedProfileFile ensureCompleted() => $_ensure(1);

  @$pb.TagNumber(3)
  ActivityRequestCancelled get cancelled => $_getN(2);
  @$pb.TagNumber(3)
  set cancelled(ActivityRequestCancelled v) {
    $_setField(3, v);
  }

  @$pb.TagNumber(3)
  $core.bool hasCancelled() => $_has(2);
  @$pb.TagNumber(3)
  void clearCancelled() => $_clearField(3);
  @$pb.TagNumber(3)
  ActivityRequestCancelled ensureCancelled() => $_ensure(2);

  @$pb.TagNumber(4)
  ActivityRequestExpired get expired => $_getN(3);
  @$pb.TagNumber(4)
  set expired(ActivityRequestExpired v) {
    $_setField(4, v);
  }

  @$pb.TagNumber(4)
  $core.bool hasExpired() => $_has(3);
  @$pb.TagNumber(4)
  void clearExpired() => $_clearField(4);
  @$pb.TagNumber(4)
  ActivityRequestExpired ensureExpired() => $_ensure(3);
}

const _omitFieldNames = $core.bool.fromEnvironment('protobuf.omit_field_names');
const _omitMessageNames =
    $core.bool.fromEnvironment('protobuf.omit_message_names');
