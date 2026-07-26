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

import 'package:fixnum/fixnum.dart' as $fixnum;
import 'package:protobuf/protobuf.dart' as $pb;

import 'common.pb.dart' as $0;
import 'common.pbenum.dart' as $0;
import 'control.pbenum.dart';
import 'read_models.pb.dart' as $1;
import 'read_models.pbenum.dart' as $1;

export 'package:protobuf/protobuf.dart' show GeneratedMessageGenericExtensions;

export 'control.pbenum.dart';

/// DeferredOperationRequest is a Phase-0 inventory marker. An operation using
/// this message must not be advertised as enabled until it receives a typed
/// request and response schema in a later migration phase.
class DeferredOperationRequest extends $pb.GeneratedMessage {
  factory DeferredOperationRequest() => create();
  DeferredOperationRequest._() : super();
  factory DeferredOperationRequest.fromBuffer($core.List<$core.int> i,
          [$pb.ExtensionRegistry r = $pb.ExtensionRegistry.EMPTY]) =>
      create()..mergeFromBuffer(i, r);
  factory DeferredOperationRequest.fromJson($core.String i,
          [$pb.ExtensionRegistry r = $pb.ExtensionRegistry.EMPTY]) =>
      create()..mergeFromJson(i, r);

  static final $pb.BuilderInfo _i = $pb.BuilderInfo(
      _omitMessageNames ? '' : 'DeferredOperationRequest',
      package: const $pb.PackageName(_omitMessageNames ? '' : 'netpilot.v1'),
      createEmptyInstance: create)
    ..hasRequiredFields = false;

  @$core.Deprecated('Using this can add significant overhead to your binary. '
      'Use [GeneratedMessageGenericExtensions.deepCopy] instead. '
      'Will be removed in next major version')
  DeferredOperationRequest clone() =>
      DeferredOperationRequest()..mergeFromMessage(this);
  @$core.Deprecated('Using this can add significant overhead to your binary. '
      'Use [GeneratedMessageGenericExtensions.rebuild] instead. '
      'Will be removed in next major version')
  DeferredOperationRequest copyWith(
          void Function(DeferredOperationRequest) updates) =>
      super.copyWith((message) => updates(message as DeferredOperationRequest))
          as DeferredOperationRequest;

  $pb.BuilderInfo get info_ => _i;

  @$core.pragma('dart2js:noInline')
  static DeferredOperationRequest create() => DeferredOperationRequest._();
  DeferredOperationRequest createEmptyInstance() => create();
  static $pb.PbList<DeferredOperationRequest> createRepeated() =>
      $pb.PbList<DeferredOperationRequest>();
  @$core.pragma('dart2js:noInline')
  static DeferredOperationRequest getDefault() => _defaultInstance ??=
      $pb.GeneratedMessage.$_defaultFor<DeferredOperationRequest>(create);
  static DeferredOperationRequest? _defaultInstance;
}

class DeferredOperationResponse extends $pb.GeneratedMessage {
  factory DeferredOperationResponse() => create();
  DeferredOperationResponse._() : super();
  factory DeferredOperationResponse.fromBuffer($core.List<$core.int> i,
          [$pb.ExtensionRegistry r = $pb.ExtensionRegistry.EMPTY]) =>
      create()..mergeFromBuffer(i, r);
  factory DeferredOperationResponse.fromJson($core.String i,
          [$pb.ExtensionRegistry r = $pb.ExtensionRegistry.EMPTY]) =>
      create()..mergeFromJson(i, r);

  static final $pb.BuilderInfo _i = $pb.BuilderInfo(
      _omitMessageNames ? '' : 'DeferredOperationResponse',
      package: const $pb.PackageName(_omitMessageNames ? '' : 'netpilot.v1'),
      createEmptyInstance: create)
    ..hasRequiredFields = false;

  @$core.Deprecated('Using this can add significant overhead to your binary. '
      'Use [GeneratedMessageGenericExtensions.deepCopy] instead. '
      'Will be removed in next major version')
  DeferredOperationResponse clone() =>
      DeferredOperationResponse()..mergeFromMessage(this);
  @$core.Deprecated('Using this can add significant overhead to your binary. '
      'Use [GeneratedMessageGenericExtensions.rebuild] instead. '
      'Will be removed in next major version')
  DeferredOperationResponse copyWith(
          void Function(DeferredOperationResponse) updates) =>
      super.copyWith((message) => updates(message as DeferredOperationResponse))
          as DeferredOperationResponse;

  $pb.BuilderInfo get info_ => _i;

  @$core.pragma('dart2js:noInline')
  static DeferredOperationResponse create() => DeferredOperationResponse._();
  DeferredOperationResponse createEmptyInstance() => create();
  static $pb.PbList<DeferredOperationResponse> createRepeated() =>
      $pb.PbList<DeferredOperationResponse>();
  @$core.pragma('dart2js:noInline')
  static DeferredOperationResponse getDefault() => _defaultInstance ??=
      $pb.GeneratedMessage.$_defaultFor<DeferredOperationResponse>(create);
  static DeferredOperationResponse? _defaultInstance;
}

class InitializeCoreRequest extends $pb.GeneratedMessage {
  factory InitializeCoreRequest({
    $core.String? dataDir,
  }) {
    final $result = create();
    if (dataDir != null) {
      $result.dataDir = dataDir;
    }
    return $result;
  }
  InitializeCoreRequest._() : super();
  factory InitializeCoreRequest.fromBuffer($core.List<$core.int> i,
          [$pb.ExtensionRegistry r = $pb.ExtensionRegistry.EMPTY]) =>
      create()..mergeFromBuffer(i, r);
  factory InitializeCoreRequest.fromJson($core.String i,
          [$pb.ExtensionRegistry r = $pb.ExtensionRegistry.EMPTY]) =>
      create()..mergeFromJson(i, r);

  static final $pb.BuilderInfo _i = $pb.BuilderInfo(
      _omitMessageNames ? '' : 'InitializeCoreRequest',
      package: const $pb.PackageName(_omitMessageNames ? '' : 'netpilot.v1'),
      createEmptyInstance: create)
    ..aOS(1, _omitFieldNames ? '' : 'dataDir')
    ..hasRequiredFields = false;

  @$core.Deprecated('Using this can add significant overhead to your binary. '
      'Use [GeneratedMessageGenericExtensions.deepCopy] instead. '
      'Will be removed in next major version')
  InitializeCoreRequest clone() =>
      InitializeCoreRequest()..mergeFromMessage(this);
  @$core.Deprecated('Using this can add significant overhead to your binary. '
      'Use [GeneratedMessageGenericExtensions.rebuild] instead. '
      'Will be removed in next major version')
  InitializeCoreRequest copyWith(
          void Function(InitializeCoreRequest) updates) =>
      super.copyWith((message) => updates(message as InitializeCoreRequest))
          as InitializeCoreRequest;

  $pb.BuilderInfo get info_ => _i;

  @$core.pragma('dart2js:noInline')
  static InitializeCoreRequest create() => InitializeCoreRequest._();
  InitializeCoreRequest createEmptyInstance() => create();
  static $pb.PbList<InitializeCoreRequest> createRepeated() =>
      $pb.PbList<InitializeCoreRequest>();
  @$core.pragma('dart2js:noInline')
  static InitializeCoreRequest getDefault() => _defaultInstance ??=
      $pb.GeneratedMessage.$_defaultFor<InitializeCoreRequest>(create);
  static InitializeCoreRequest? _defaultInstance;

  @$pb.TagNumber(1)
  $core.String get dataDir => $_getSZ(0);
  @$pb.TagNumber(1)
  set dataDir($core.String v) {
    $_setString(0, v);
  }

  @$pb.TagNumber(1)
  $core.bool hasDataDir() => $_has(0);
  @$pb.TagNumber(1)
  void clearDataDir() => $_clearField(1);
}

class FlushCoreRequest extends $pb.GeneratedMessage {
  factory FlushCoreRequest() => create();
  FlushCoreRequest._() : super();
  factory FlushCoreRequest.fromBuffer($core.List<$core.int> i,
          [$pb.ExtensionRegistry r = $pb.ExtensionRegistry.EMPTY]) =>
      create()..mergeFromBuffer(i, r);
  factory FlushCoreRequest.fromJson($core.String i,
          [$pb.ExtensionRegistry r = $pb.ExtensionRegistry.EMPTY]) =>
      create()..mergeFromJson(i, r);

  static final $pb.BuilderInfo _i = $pb.BuilderInfo(
      _omitMessageNames ? '' : 'FlushCoreRequest',
      package: const $pb.PackageName(_omitMessageNames ? '' : 'netpilot.v1'),
      createEmptyInstance: create)
    ..hasRequiredFields = false;

  @$core.Deprecated('Using this can add significant overhead to your binary. '
      'Use [GeneratedMessageGenericExtensions.deepCopy] instead. '
      'Will be removed in next major version')
  FlushCoreRequest clone() => FlushCoreRequest()..mergeFromMessage(this);
  @$core.Deprecated('Using this can add significant overhead to your binary. '
      'Use [GeneratedMessageGenericExtensions.rebuild] instead. '
      'Will be removed in next major version')
  FlushCoreRequest copyWith(void Function(FlushCoreRequest) updates) =>
      super.copyWith((message) => updates(message as FlushCoreRequest))
          as FlushCoreRequest;

  $pb.BuilderInfo get info_ => _i;

  @$core.pragma('dart2js:noInline')
  static FlushCoreRequest create() => FlushCoreRequest._();
  FlushCoreRequest createEmptyInstance() => create();
  static $pb.PbList<FlushCoreRequest> createRepeated() =>
      $pb.PbList<FlushCoreRequest>();
  @$core.pragma('dart2js:noInline')
  static FlushCoreRequest getDefault() => _defaultInstance ??=
      $pb.GeneratedMessage.$_defaultFor<FlushCoreRequest>(create);
  static FlushCoreRequest? _defaultInstance;
}

class CloseCoreRequest extends $pb.GeneratedMessage {
  factory CloseCoreRequest() => create();
  CloseCoreRequest._() : super();
  factory CloseCoreRequest.fromBuffer($core.List<$core.int> i,
          [$pb.ExtensionRegistry r = $pb.ExtensionRegistry.EMPTY]) =>
      create()..mergeFromBuffer(i, r);
  factory CloseCoreRequest.fromJson($core.String i,
          [$pb.ExtensionRegistry r = $pb.ExtensionRegistry.EMPTY]) =>
      create()..mergeFromJson(i, r);

  static final $pb.BuilderInfo _i = $pb.BuilderInfo(
      _omitMessageNames ? '' : 'CloseCoreRequest',
      package: const $pb.PackageName(_omitMessageNames ? '' : 'netpilot.v1'),
      createEmptyInstance: create)
    ..hasRequiredFields = false;

  @$core.Deprecated('Using this can add significant overhead to your binary. '
      'Use [GeneratedMessageGenericExtensions.deepCopy] instead. '
      'Will be removed in next major version')
  CloseCoreRequest clone() => CloseCoreRequest()..mergeFromMessage(this);
  @$core.Deprecated('Using this can add significant overhead to your binary. '
      'Use [GeneratedMessageGenericExtensions.rebuild] instead. '
      'Will be removed in next major version')
  CloseCoreRequest copyWith(void Function(CloseCoreRequest) updates) =>
      super.copyWith((message) => updates(message as CloseCoreRequest))
          as CloseCoreRequest;

  $pb.BuilderInfo get info_ => _i;

  @$core.pragma('dart2js:noInline')
  static CloseCoreRequest create() => CloseCoreRequest._();
  CloseCoreRequest createEmptyInstance() => create();
  static $pb.PbList<CloseCoreRequest> createRepeated() =>
      $pb.PbList<CloseCoreRequest>();
  @$core.pragma('dart2js:noInline')
  static CloseCoreRequest getDefault() => _defaultInstance ??=
      $pb.GeneratedMessage.$_defaultFor<CloseCoreRequest>(create);
  static CloseCoreRequest? _defaultInstance;
}

class CoreLifecycleResponse extends $pb.GeneratedMessage {
  factory CoreLifecycleResponse({
    CoreLifecycleState? state,
  }) {
    final $result = create();
    if (state != null) {
      $result.state = state;
    }
    return $result;
  }
  CoreLifecycleResponse._() : super();
  factory CoreLifecycleResponse.fromBuffer($core.List<$core.int> i,
          [$pb.ExtensionRegistry r = $pb.ExtensionRegistry.EMPTY]) =>
      create()..mergeFromBuffer(i, r);
  factory CoreLifecycleResponse.fromJson($core.String i,
          [$pb.ExtensionRegistry r = $pb.ExtensionRegistry.EMPTY]) =>
      create()..mergeFromJson(i, r);

  static final $pb.BuilderInfo _i = $pb.BuilderInfo(
      _omitMessageNames ? '' : 'CoreLifecycleResponse',
      package: const $pb.PackageName(_omitMessageNames ? '' : 'netpilot.v1'),
      createEmptyInstance: create)
    ..e<CoreLifecycleState>(
        1, _omitFieldNames ? '' : 'state', $pb.PbFieldType.OE,
        defaultOrMaker: CoreLifecycleState.CORE_LIFECYCLE_STATE_UNSPECIFIED,
        valueOf: CoreLifecycleState.valueOf,
        enumValues: CoreLifecycleState.values)
    ..hasRequiredFields = false;

  @$core.Deprecated('Using this can add significant overhead to your binary. '
      'Use [GeneratedMessageGenericExtensions.deepCopy] instead. '
      'Will be removed in next major version')
  CoreLifecycleResponse clone() =>
      CoreLifecycleResponse()..mergeFromMessage(this);
  @$core.Deprecated('Using this can add significant overhead to your binary. '
      'Use [GeneratedMessageGenericExtensions.rebuild] instead. '
      'Will be removed in next major version')
  CoreLifecycleResponse copyWith(
          void Function(CoreLifecycleResponse) updates) =>
      super.copyWith((message) => updates(message as CoreLifecycleResponse))
          as CoreLifecycleResponse;

  $pb.BuilderInfo get info_ => _i;

  @$core.pragma('dart2js:noInline')
  static CoreLifecycleResponse create() => CoreLifecycleResponse._();
  CoreLifecycleResponse createEmptyInstance() => create();
  static $pb.PbList<CoreLifecycleResponse> createRepeated() =>
      $pb.PbList<CoreLifecycleResponse>();
  @$core.pragma('dart2js:noInline')
  static CoreLifecycleResponse getDefault() => _defaultInstance ??=
      $pb.GeneratedMessage.$_defaultFor<CoreLifecycleResponse>(create);
  static CoreLifecycleResponse? _defaultInstance;

  @$pb.TagNumber(1)
  CoreLifecycleState get state => $_getN(0);
  @$pb.TagNumber(1)
  set state(CoreLifecycleState v) {
    $_setField(1, v);
  }

  @$pb.TagNumber(1)
  $core.bool hasState() => $_has(0);
  @$pb.TagNumber(1)
  void clearState() => $_clearField(1);
}

class RedactTextRequest extends $pb.GeneratedMessage {
  factory RedactTextRequest({
    $core.String? text,
  }) {
    final $result = create();
    if (text != null) {
      $result.text = text;
    }
    return $result;
  }
  RedactTextRequest._() : super();
  factory RedactTextRequest.fromBuffer($core.List<$core.int> i,
          [$pb.ExtensionRegistry r = $pb.ExtensionRegistry.EMPTY]) =>
      create()..mergeFromBuffer(i, r);
  factory RedactTextRequest.fromJson($core.String i,
          [$pb.ExtensionRegistry r = $pb.ExtensionRegistry.EMPTY]) =>
      create()..mergeFromJson(i, r);

  static final $pb.BuilderInfo _i = $pb.BuilderInfo(
      _omitMessageNames ? '' : 'RedactTextRequest',
      package: const $pb.PackageName(_omitMessageNames ? '' : 'netpilot.v1'),
      createEmptyInstance: create)
    ..aOS(1, _omitFieldNames ? '' : 'text')
    ..hasRequiredFields = false;

  @$core.Deprecated('Using this can add significant overhead to your binary. '
      'Use [GeneratedMessageGenericExtensions.deepCopy] instead. '
      'Will be removed in next major version')
  RedactTextRequest clone() => RedactTextRequest()..mergeFromMessage(this);
  @$core.Deprecated('Using this can add significant overhead to your binary. '
      'Use [GeneratedMessageGenericExtensions.rebuild] instead. '
      'Will be removed in next major version')
  RedactTextRequest copyWith(void Function(RedactTextRequest) updates) =>
      super.copyWith((message) => updates(message as RedactTextRequest))
          as RedactTextRequest;

  $pb.BuilderInfo get info_ => _i;

  @$core.pragma('dart2js:noInline')
  static RedactTextRequest create() => RedactTextRequest._();
  RedactTextRequest createEmptyInstance() => create();
  static $pb.PbList<RedactTextRequest> createRepeated() =>
      $pb.PbList<RedactTextRequest>();
  @$core.pragma('dart2js:noInline')
  static RedactTextRequest getDefault() => _defaultInstance ??=
      $pb.GeneratedMessage.$_defaultFor<RedactTextRequest>(create);
  static RedactTextRequest? _defaultInstance;

  @$pb.TagNumber(1)
  $core.String get text => $_getSZ(0);
  @$pb.TagNumber(1)
  set text($core.String v) {
    $_setString(0, v);
  }

  @$pb.TagNumber(1)
  $core.bool hasText() => $_has(0);
  @$pb.TagNumber(1)
  void clearText() => $_clearField(1);
}

class RedactTextResponse extends $pb.GeneratedMessage {
  factory RedactTextResponse({
    $core.String? text,
  }) {
    final $result = create();
    if (text != null) {
      $result.text = text;
    }
    return $result;
  }
  RedactTextResponse._() : super();
  factory RedactTextResponse.fromBuffer($core.List<$core.int> i,
          [$pb.ExtensionRegistry r = $pb.ExtensionRegistry.EMPTY]) =>
      create()..mergeFromBuffer(i, r);
  factory RedactTextResponse.fromJson($core.String i,
          [$pb.ExtensionRegistry r = $pb.ExtensionRegistry.EMPTY]) =>
      create()..mergeFromJson(i, r);

  static final $pb.BuilderInfo _i = $pb.BuilderInfo(
      _omitMessageNames ? '' : 'RedactTextResponse',
      package: const $pb.PackageName(_omitMessageNames ? '' : 'netpilot.v1'),
      createEmptyInstance: create)
    ..aOS(1, _omitFieldNames ? '' : 'text')
    ..hasRequiredFields = false;

  @$core.Deprecated('Using this can add significant overhead to your binary. '
      'Use [GeneratedMessageGenericExtensions.deepCopy] instead. '
      'Will be removed in next major version')
  RedactTextResponse clone() => RedactTextResponse()..mergeFromMessage(this);
  @$core.Deprecated('Using this can add significant overhead to your binary. '
      'Use [GeneratedMessageGenericExtensions.rebuild] instead. '
      'Will be removed in next major version')
  RedactTextResponse copyWith(void Function(RedactTextResponse) updates) =>
      super.copyWith((message) => updates(message as RedactTextResponse))
          as RedactTextResponse;

  $pb.BuilderInfo get info_ => _i;

  @$core.pragma('dart2js:noInline')
  static RedactTextResponse create() => RedactTextResponse._();
  RedactTextResponse createEmptyInstance() => create();
  static $pb.PbList<RedactTextResponse> createRepeated() =>
      $pb.PbList<RedactTextResponse>();
  @$core.pragma('dart2js:noInline')
  static RedactTextResponse getDefault() => _defaultInstance ??=
      $pb.GeneratedMessage.$_defaultFor<RedactTextResponse>(create);
  static RedactTextResponse? _defaultInstance;

  @$pb.TagNumber(1)
  $core.String get text => $_getSZ(0);
  @$pb.TagNumber(1)
  set text($core.String v) {
    $_setString(0, v);
  }

  @$pb.TagNumber(1)
  $core.bool hasText() => $_has(0);
  @$pb.TagNumber(1)
  void clearText() => $_clearField(1);
}

class QueryMutationRequest extends $pb.GeneratedMessage {
  factory QueryMutationRequest({
    $0.MutationRef? ref,
  }) {
    final $result = create();
    if (ref != null) {
      $result.ref = ref;
    }
    return $result;
  }
  QueryMutationRequest._() : super();
  factory QueryMutationRequest.fromBuffer($core.List<$core.int> i,
          [$pb.ExtensionRegistry r = $pb.ExtensionRegistry.EMPTY]) =>
      create()..mergeFromBuffer(i, r);
  factory QueryMutationRequest.fromJson($core.String i,
          [$pb.ExtensionRegistry r = $pb.ExtensionRegistry.EMPTY]) =>
      create()..mergeFromJson(i, r);

  static final $pb.BuilderInfo _i = $pb.BuilderInfo(
      _omitMessageNames ? '' : 'QueryMutationRequest',
      package: const $pb.PackageName(_omitMessageNames ? '' : 'netpilot.v1'),
      createEmptyInstance: create)
    ..aOM<$0.MutationRef>(1, _omitFieldNames ? '' : 'ref',
        subBuilder: $0.MutationRef.create)
    ..hasRequiredFields = false;

  @$core.Deprecated('Using this can add significant overhead to your binary. '
      'Use [GeneratedMessageGenericExtensions.deepCopy] instead. '
      'Will be removed in next major version')
  QueryMutationRequest clone() =>
      QueryMutationRequest()..mergeFromMessage(this);
  @$core.Deprecated('Using this can add significant overhead to your binary. '
      'Use [GeneratedMessageGenericExtensions.rebuild] instead. '
      'Will be removed in next major version')
  QueryMutationRequest copyWith(void Function(QueryMutationRequest) updates) =>
      super.copyWith((message) => updates(message as QueryMutationRequest))
          as QueryMutationRequest;

  $pb.BuilderInfo get info_ => _i;

  @$core.pragma('dart2js:noInline')
  static QueryMutationRequest create() => QueryMutationRequest._();
  QueryMutationRequest createEmptyInstance() => create();
  static $pb.PbList<QueryMutationRequest> createRepeated() =>
      $pb.PbList<QueryMutationRequest>();
  @$core.pragma('dart2js:noInline')
  static QueryMutationRequest getDefault() => _defaultInstance ??=
      $pb.GeneratedMessage.$_defaultFor<QueryMutationRequest>(create);
  static QueryMutationRequest? _defaultInstance;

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

/// QueryMutationResponse reports durable state only. Command callers refresh
/// authoritative profile data through read operations after observing COMMITTED.
/// A terminal error is replayable only when Core recorded it as a deterministic
/// no-side-effect rejection.
class QueryMutationResponse extends $pb.GeneratedMessage {
  factory QueryMutationResponse({
    $0.MutationReceipt? receipt,
    $core.String? committedProfileId,
    $0.StructuredError? terminalError,
  }) {
    final $result = create();
    if (receipt != null) {
      $result.receipt = receipt;
    }
    if (committedProfileId != null) {
      $result.committedProfileId = committedProfileId;
    }
    if (terminalError != null) {
      $result.terminalError = terminalError;
    }
    return $result;
  }
  QueryMutationResponse._() : super();
  factory QueryMutationResponse.fromBuffer($core.List<$core.int> i,
          [$pb.ExtensionRegistry r = $pb.ExtensionRegistry.EMPTY]) =>
      create()..mergeFromBuffer(i, r);
  factory QueryMutationResponse.fromJson($core.String i,
          [$pb.ExtensionRegistry r = $pb.ExtensionRegistry.EMPTY]) =>
      create()..mergeFromJson(i, r);

  static final $pb.BuilderInfo _i = $pb.BuilderInfo(
      _omitMessageNames ? '' : 'QueryMutationResponse',
      package: const $pb.PackageName(_omitMessageNames ? '' : 'netpilot.v1'),
      createEmptyInstance: create)
    ..aOM<$0.MutationReceipt>(1, _omitFieldNames ? '' : 'receipt',
        subBuilder: $0.MutationReceipt.create)
    ..aOS(2, _omitFieldNames ? '' : 'committedProfileId')
    ..aOM<$0.StructuredError>(13, _omitFieldNames ? '' : 'terminalError',
        subBuilder: $0.StructuredError.create)
    ..hasRequiredFields = false;

  @$core.Deprecated('Using this can add significant overhead to your binary. '
      'Use [GeneratedMessageGenericExtensions.deepCopy] instead. '
      'Will be removed in next major version')
  QueryMutationResponse clone() =>
      QueryMutationResponse()..mergeFromMessage(this);
  @$core.Deprecated('Using this can add significant overhead to your binary. '
      'Use [GeneratedMessageGenericExtensions.rebuild] instead. '
      'Will be removed in next major version')
  QueryMutationResponse copyWith(
          void Function(QueryMutationResponse) updates) =>
      super.copyWith((message) => updates(message as QueryMutationResponse))
          as QueryMutationResponse;

  $pb.BuilderInfo get info_ => _i;

  @$core.pragma('dart2js:noInline')
  static QueryMutationResponse create() => QueryMutationResponse._();
  QueryMutationResponse createEmptyInstance() => create();
  static $pb.PbList<QueryMutationResponse> createRepeated() =>
      $pb.PbList<QueryMutationResponse>();
  @$core.pragma('dart2js:noInline')
  static QueryMutationResponse getDefault() => _defaultInstance ??=
      $pb.GeneratedMessage.$_defaultFor<QueryMutationResponse>(create);
  static QueryMutationResponse? _defaultInstance;

  @$pb.TagNumber(1)
  $0.MutationReceipt get receipt => $_getN(0);
  @$pb.TagNumber(1)
  set receipt($0.MutationReceipt v) {
    $_setField(1, v);
  }

  @$pb.TagNumber(1)
  $core.bool hasReceipt() => $_has(0);
  @$pb.TagNumber(1)
  void clearReceipt() => $_clearField(1);
  @$pb.TagNumber(1)
  $0.MutationReceipt ensureReceipt() => $_ensure(0);

  /// Present only for COMMITTED journal outcomes. Android needs this compact
  /// Core-owned identity to durably stage a recovered runtime mutation before
  /// releasing the replayed receipt; it is not a business-state snapshot.
  @$pb.TagNumber(2)
  $core.String get committedProfileId => $_getSZ(1);
  @$pb.TagNumber(2)
  set committedProfileId($core.String v) {
    $_setString(1, v);
  }

  @$pb.TagNumber(2)
  $core.bool hasCommittedProfileId() => $_has(1);
  @$pb.TagNumber(2)
  void clearCommittedProfileId() => $_clearField(2);

  @$pb.TagNumber(13)
  $0.StructuredError get terminalError => $_getN(2);
  @$pb.TagNumber(13)
  set terminalError($0.StructuredError v) {
    $_setField(13, v);
  }

  @$pb.TagNumber(13)
  $core.bool hasTerminalError() => $_has(2);
  @$pb.TagNumber(13)
  void clearTerminalError() => $_clearField(13);
  @$pb.TagNumber(13)
  $0.StructuredError ensureTerminalError() => $_ensure(2);
}

class ListMutationsRequest extends $pb.GeneratedMessage {
  factory ListMutationsRequest({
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
  ListMutationsRequest._() : super();
  factory ListMutationsRequest.fromBuffer($core.List<$core.int> i,
          [$pb.ExtensionRegistry r = $pb.ExtensionRegistry.EMPTY]) =>
      create()..mergeFromBuffer(i, r);
  factory ListMutationsRequest.fromJson($core.String i,
          [$pb.ExtensionRegistry r = $pb.ExtensionRegistry.EMPTY]) =>
      create()..mergeFromJson(i, r);

  static final $pb.BuilderInfo _i = $pb.BuilderInfo(
      _omitMessageNames ? '' : 'ListMutationsRequest',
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
  ListMutationsRequest clone() =>
      ListMutationsRequest()..mergeFromMessage(this);
  @$core.Deprecated('Using this can add significant overhead to your binary. '
      'Use [GeneratedMessageGenericExtensions.rebuild] instead. '
      'Will be removed in next major version')
  ListMutationsRequest copyWith(void Function(ListMutationsRequest) updates) =>
      super.copyWith((message) => updates(message as ListMutationsRequest))
          as ListMutationsRequest;

  $pb.BuilderInfo get info_ => _i;

  @$core.pragma('dart2js:noInline')
  static ListMutationsRequest create() => ListMutationsRequest._();
  ListMutationsRequest createEmptyInstance() => create();
  static $pb.PbList<ListMutationsRequest> createRepeated() =>
      $pb.PbList<ListMutationsRequest>();
  @$core.pragma('dart2js:noInline')
  static ListMutationsRequest getDefault() => _defaultInstance ??=
      $pb.GeneratedMessage.$_defaultFor<ListMutationsRequest>(create);
  static ListMutationsRequest? _defaultInstance;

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

class ListMutationsResponse extends $pb.GeneratedMessage {
  factory ListMutationsResponse({
    $core.Iterable<$0.MutationReceipt>? mutations,
    $core.String? nextPageToken,
    $fixnum.Int64? dedupeFloorUnixMs,
    $0.StateVersion? snapshotVersion,
    $fixnum.Int64? snapshotUnixMs,
  }) {
    final $result = create();
    if (mutations != null) {
      $result.mutations.addAll(mutations);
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
  ListMutationsResponse._() : super();
  factory ListMutationsResponse.fromBuffer($core.List<$core.int> i,
          [$pb.ExtensionRegistry r = $pb.ExtensionRegistry.EMPTY]) =>
      create()..mergeFromBuffer(i, r);
  factory ListMutationsResponse.fromJson($core.String i,
          [$pb.ExtensionRegistry r = $pb.ExtensionRegistry.EMPTY]) =>
      create()..mergeFromJson(i, r);

  static final $pb.BuilderInfo _i = $pb.BuilderInfo(
      _omitMessageNames ? '' : 'ListMutationsResponse',
      package: const $pb.PackageName(_omitMessageNames ? '' : 'netpilot.v1'),
      createEmptyInstance: create)
    ..pc<$0.MutationReceipt>(
        1, _omitFieldNames ? '' : 'mutations', $pb.PbFieldType.PM,
        subBuilder: $0.MutationReceipt.create)
    ..aOS(2, _omitFieldNames ? '' : 'nextPageToken')
    ..aInt64(3, _omitFieldNames ? '' : 'dedupeFloorUnixMs')
    ..aOM<$0.StateVersion>(4, _omitFieldNames ? '' : 'snapshotVersion',
        subBuilder: $0.StateVersion.create)
    ..aInt64(5, _omitFieldNames ? '' : 'snapshotUnixMs')
    ..hasRequiredFields = false;

  @$core.Deprecated('Using this can add significant overhead to your binary. '
      'Use [GeneratedMessageGenericExtensions.deepCopy] instead. '
      'Will be removed in next major version')
  ListMutationsResponse clone() =>
      ListMutationsResponse()..mergeFromMessage(this);
  @$core.Deprecated('Using this can add significant overhead to your binary. '
      'Use [GeneratedMessageGenericExtensions.rebuild] instead. '
      'Will be removed in next major version')
  ListMutationsResponse copyWith(
          void Function(ListMutationsResponse) updates) =>
      super.copyWith((message) => updates(message as ListMutationsResponse))
          as ListMutationsResponse;

  $pb.BuilderInfo get info_ => _i;

  @$core.pragma('dart2js:noInline')
  static ListMutationsResponse create() => ListMutationsResponse._();
  ListMutationsResponse createEmptyInstance() => create();
  static $pb.PbList<ListMutationsResponse> createRepeated() =>
      $pb.PbList<ListMutationsResponse>();
  @$core.pragma('dart2js:noInline')
  static ListMutationsResponse getDefault() => _defaultInstance ??=
      $pb.GeneratedMessage.$_defaultFor<ListMutationsResponse>(create);
  static ListMutationsResponse? _defaultInstance;

  @$pb.TagNumber(1)
  $pb.PbList<$0.MutationReceipt> get mutations => $_getList(0);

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
  $0.StateVersion get snapshotVersion => $_getN(3);
  @$pb.TagNumber(4)
  set snapshotVersion($0.StateVersion v) {
    $_setField(4, v);
  }

  @$pb.TagNumber(4)
  $core.bool hasSnapshotVersion() => $_has(3);
  @$pb.TagNumber(4)
  void clearSnapshotVersion() => $_clearField(4);
  @$pb.TagNumber(4)
  $0.StateVersion ensureSnapshotVersion() => $_ensure(3);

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

/// Runtime evidence is Host-internal telemetry, not a user mutation. A stable
/// batch ID correlates one bounded retry sequence; each item also carries its
/// own durable ID so Core can ignore duplicates after an uncertain response.
class ReportMetricSamplesRequest extends $pb.GeneratedMessage {
  factory ReportMetricSamplesRequest({
    $core.String? profileId,
    $core.String? evidenceBatchId,
    $core.Iterable<$1.MetricSample>? samples,
    $core.int? observationLimit,
    $core.int? metricSampleLimit,
    $1.RuntimeEvidenceProvenance? provenance,
  }) {
    final $result = create();
    if (profileId != null) {
      $result.profileId = profileId;
    }
    if (evidenceBatchId != null) {
      $result.evidenceBatchId = evidenceBatchId;
    }
    if (samples != null) {
      $result.samples.addAll(samples);
    }
    if (observationLimit != null) {
      $result.observationLimit = observationLimit;
    }
    if (metricSampleLimit != null) {
      $result.metricSampleLimit = metricSampleLimit;
    }
    if (provenance != null) {
      $result.provenance = provenance;
    }
    return $result;
  }
  ReportMetricSamplesRequest._() : super();
  factory ReportMetricSamplesRequest.fromBuffer($core.List<$core.int> i,
          [$pb.ExtensionRegistry r = $pb.ExtensionRegistry.EMPTY]) =>
      create()..mergeFromBuffer(i, r);
  factory ReportMetricSamplesRequest.fromJson($core.String i,
          [$pb.ExtensionRegistry r = $pb.ExtensionRegistry.EMPTY]) =>
      create()..mergeFromJson(i, r);

  static final $pb.BuilderInfo _i = $pb.BuilderInfo(
      _omitMessageNames ? '' : 'ReportMetricSamplesRequest',
      package: const $pb.PackageName(_omitMessageNames ? '' : 'netpilot.v1'),
      createEmptyInstance: create)
    ..aOS(1, _omitFieldNames ? '' : 'profileId')
    ..aOS(2, _omitFieldNames ? '' : 'evidenceBatchId')
    ..pc<$1.MetricSample>(
        3, _omitFieldNames ? '' : 'samples', $pb.PbFieldType.PM,
        subBuilder: $1.MetricSample.create)
    ..a<$core.int>(
        4, _omitFieldNames ? '' : 'observationLimit', $pb.PbFieldType.OU3)
    ..a<$core.int>(
        5, _omitFieldNames ? '' : 'metricSampleLimit', $pb.PbFieldType.OU3)
    ..aOM<$1.RuntimeEvidenceProvenance>(6, _omitFieldNames ? '' : 'provenance',
        subBuilder: $1.RuntimeEvidenceProvenance.create)
    ..hasRequiredFields = false;

  @$core.Deprecated('Using this can add significant overhead to your binary. '
      'Use [GeneratedMessageGenericExtensions.deepCopy] instead. '
      'Will be removed in next major version')
  ReportMetricSamplesRequest clone() =>
      ReportMetricSamplesRequest()..mergeFromMessage(this);
  @$core.Deprecated('Using this can add significant overhead to your binary. '
      'Use [GeneratedMessageGenericExtensions.rebuild] instead. '
      'Will be removed in next major version')
  ReportMetricSamplesRequest copyWith(
          void Function(ReportMetricSamplesRequest) updates) =>
      super.copyWith(
              (message) => updates(message as ReportMetricSamplesRequest))
          as ReportMetricSamplesRequest;

  $pb.BuilderInfo get info_ => _i;

  @$core.pragma('dart2js:noInline')
  static ReportMetricSamplesRequest create() => ReportMetricSamplesRequest._();
  ReportMetricSamplesRequest createEmptyInstance() => create();
  static $pb.PbList<ReportMetricSamplesRequest> createRepeated() =>
      $pb.PbList<ReportMetricSamplesRequest>();
  @$core.pragma('dart2js:noInline')
  static ReportMetricSamplesRequest getDefault() => _defaultInstance ??=
      $pb.GeneratedMessage.$_defaultFor<ReportMetricSamplesRequest>(create);
  static ReportMetricSamplesRequest? _defaultInstance;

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
  $core.String get evidenceBatchId => $_getSZ(1);
  @$pb.TagNumber(2)
  set evidenceBatchId($core.String v) {
    $_setString(1, v);
  }

  @$pb.TagNumber(2)
  $core.bool hasEvidenceBatchId() => $_has(1);
  @$pb.TagNumber(2)
  void clearEvidenceBatchId() => $_clearField(2);

  /// Items must not carry provenance. This batch-level value is the sole
  /// authority Core validates and installs on every accepted item.
  @$pb.TagNumber(3)
  $pb.PbList<$1.MetricSample> get samples => $_getList(2);

  @$pb.TagNumber(4)
  $core.int get observationLimit => $_getIZ(3);
  @$pb.TagNumber(4)
  set observationLimit($core.int v) {
    $_setUnsignedInt32(3, v);
  }

  @$pb.TagNumber(4)
  $core.bool hasObservationLimit() => $_has(3);
  @$pb.TagNumber(4)
  void clearObservationLimit() => $_clearField(4);

  @$pb.TagNumber(5)
  $core.int get metricSampleLimit => $_getIZ(4);
  @$pb.TagNumber(5)
  set metricSampleLimit($core.int v) {
    $_setUnsignedInt32(4, v);
  }

  @$pb.TagNumber(5)
  $core.bool hasMetricSampleLimit() => $_has(4);
  @$pb.TagNumber(5)
  void clearMetricSampleLimit() => $_clearField(5);

  @$pb.TagNumber(6)
  $1.RuntimeEvidenceProvenance get provenance => $_getN(5);
  @$pb.TagNumber(6)
  set provenance($1.RuntimeEvidenceProvenance v) {
    $_setField(6, v);
  }

  @$pb.TagNumber(6)
  $core.bool hasProvenance() => $_has(5);
  @$pb.TagNumber(6)
  void clearProvenance() => $_clearField(6);
  @$pb.TagNumber(6)
  $1.RuntimeEvidenceProvenance ensureProvenance() => $_ensure(5);
}

class ReportMetricSamplesResponse extends $pb.GeneratedMessage {
  factory ReportMetricSamplesResponse({
    $core.String? evidenceBatchId,
    $1.RuntimeConfigResponse? runtimeConfig,
    $core.bool? executableRouteChanged,
    $0.StateVersion? committedStateVersion,
    $fixnum.Int64? committedUnixSeconds,
    $fixnum.Int64? nextDecisionExpiryUnixSeconds,
    $core.int? acceptedCount,
    $core.int? ignoredCount,
    $core.int? duplicateCount,
    $1.RuntimeEvidenceProvenance? provenance,
  }) {
    final $result = create();
    if (evidenceBatchId != null) {
      $result.evidenceBatchId = evidenceBatchId;
    }
    if (runtimeConfig != null) {
      $result.runtimeConfig = runtimeConfig;
    }
    if (executableRouteChanged != null) {
      $result.executableRouteChanged = executableRouteChanged;
    }
    if (committedStateVersion != null) {
      $result.committedStateVersion = committedStateVersion;
    }
    if (committedUnixSeconds != null) {
      $result.committedUnixSeconds = committedUnixSeconds;
    }
    if (nextDecisionExpiryUnixSeconds != null) {
      $result.nextDecisionExpiryUnixSeconds = nextDecisionExpiryUnixSeconds;
    }
    if (acceptedCount != null) {
      $result.acceptedCount = acceptedCount;
    }
    if (ignoredCount != null) {
      $result.ignoredCount = ignoredCount;
    }
    if (duplicateCount != null) {
      $result.duplicateCount = duplicateCount;
    }
    if (provenance != null) {
      $result.provenance = provenance;
    }
    return $result;
  }
  ReportMetricSamplesResponse._() : super();
  factory ReportMetricSamplesResponse.fromBuffer($core.List<$core.int> i,
          [$pb.ExtensionRegistry r = $pb.ExtensionRegistry.EMPTY]) =>
      create()..mergeFromBuffer(i, r);
  factory ReportMetricSamplesResponse.fromJson($core.String i,
          [$pb.ExtensionRegistry r = $pb.ExtensionRegistry.EMPTY]) =>
      create()..mergeFromJson(i, r);

  static final $pb.BuilderInfo _i = $pb.BuilderInfo(
      _omitMessageNames ? '' : 'ReportMetricSamplesResponse',
      package: const $pb.PackageName(_omitMessageNames ? '' : 'netpilot.v1'),
      createEmptyInstance: create)
    ..aOS(1, _omitFieldNames ? '' : 'evidenceBatchId')
    ..aOM<$1.RuntimeConfigResponse>(2, _omitFieldNames ? '' : 'runtimeConfig',
        subBuilder: $1.RuntimeConfigResponse.create)
    ..aOB(3, _omitFieldNames ? '' : 'executableRouteChanged')
    ..aOM<$0.StateVersion>(4, _omitFieldNames ? '' : 'committedStateVersion',
        subBuilder: $0.StateVersion.create)
    ..aInt64(5, _omitFieldNames ? '' : 'committedUnixSeconds')
    ..aInt64(6, _omitFieldNames ? '' : 'nextDecisionExpiryUnixSeconds')
    ..a<$core.int>(
        7, _omitFieldNames ? '' : 'acceptedCount', $pb.PbFieldType.OU3)
    ..a<$core.int>(
        8, _omitFieldNames ? '' : 'ignoredCount', $pb.PbFieldType.OU3)
    ..a<$core.int>(
        9, _omitFieldNames ? '' : 'duplicateCount', $pb.PbFieldType.OU3)
    ..aOM<$1.RuntimeEvidenceProvenance>(10, _omitFieldNames ? '' : 'provenance',
        subBuilder: $1.RuntimeEvidenceProvenance.create)
    ..hasRequiredFields = false;

  @$core.Deprecated('Using this can add significant overhead to your binary. '
      'Use [GeneratedMessageGenericExtensions.deepCopy] instead. '
      'Will be removed in next major version')
  ReportMetricSamplesResponse clone() =>
      ReportMetricSamplesResponse()..mergeFromMessage(this);
  @$core.Deprecated('Using this can add significant overhead to your binary. '
      'Use [GeneratedMessageGenericExtensions.rebuild] instead. '
      'Will be removed in next major version')
  ReportMetricSamplesResponse copyWith(
          void Function(ReportMetricSamplesResponse) updates) =>
      super.copyWith(
              (message) => updates(message as ReportMetricSamplesResponse))
          as ReportMetricSamplesResponse;

  $pb.BuilderInfo get info_ => _i;

  @$core.pragma('dart2js:noInline')
  static ReportMetricSamplesResponse create() =>
      ReportMetricSamplesResponse._();
  ReportMetricSamplesResponse createEmptyInstance() => create();
  static $pb.PbList<ReportMetricSamplesResponse> createRepeated() =>
      $pb.PbList<ReportMetricSamplesResponse>();
  @$core.pragma('dart2js:noInline')
  static ReportMetricSamplesResponse getDefault() => _defaultInstance ??=
      $pb.GeneratedMessage.$_defaultFor<ReportMetricSamplesResponse>(create);
  static ReportMetricSamplesResponse? _defaultInstance;

  @$pb.TagNumber(1)
  $core.String get evidenceBatchId => $_getSZ(0);
  @$pb.TagNumber(1)
  set evidenceBatchId($core.String v) {
    $_setString(0, v);
  }

  @$pb.TagNumber(1)
  $core.bool hasEvidenceBatchId() => $_has(0);
  @$pb.TagNumber(1)
  void clearEvidenceBatchId() => $_clearField(1);

  @$pb.TagNumber(2)
  $1.RuntimeConfigResponse get runtimeConfig => $_getN(1);
  @$pb.TagNumber(2)
  set runtimeConfig($1.RuntimeConfigResponse v) {
    $_setField(2, v);
  }

  @$pb.TagNumber(2)
  $core.bool hasRuntimeConfig() => $_has(1);
  @$pb.TagNumber(2)
  void clearRuntimeConfig() => $_clearField(2);
  @$pb.TagNumber(2)
  $1.RuntimeConfigResponse ensureRuntimeConfig() => $_ensure(1);

  @$pb.TagNumber(3)
  $core.bool get executableRouteChanged => $_getBF(2);
  @$pb.TagNumber(3)
  set executableRouteChanged($core.bool v) {
    $_setBool(2, v);
  }

  @$pb.TagNumber(3)
  $core.bool hasExecutableRouteChanged() => $_has(2);
  @$pb.TagNumber(3)
  void clearExecutableRouteChanged() => $_clearField(3);

  @$pb.TagNumber(4)
  $0.StateVersion get committedStateVersion => $_getN(3);
  @$pb.TagNumber(4)
  set committedStateVersion($0.StateVersion v) {
    $_setField(4, v);
  }

  @$pb.TagNumber(4)
  $core.bool hasCommittedStateVersion() => $_has(3);
  @$pb.TagNumber(4)
  void clearCommittedStateVersion() => $_clearField(4);
  @$pb.TagNumber(4)
  $0.StateVersion ensureCommittedStateVersion() => $_ensure(3);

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

  @$pb.TagNumber(7)
  $core.int get acceptedCount => $_getIZ(6);
  @$pb.TagNumber(7)
  set acceptedCount($core.int v) {
    $_setUnsignedInt32(6, v);
  }

  @$pb.TagNumber(7)
  $core.bool hasAcceptedCount() => $_has(6);
  @$pb.TagNumber(7)
  void clearAcceptedCount() => $_clearField(7);

  @$pb.TagNumber(8)
  $core.int get ignoredCount => $_getIZ(7);
  @$pb.TagNumber(8)
  set ignoredCount($core.int v) {
    $_setUnsignedInt32(7, v);
  }

  @$pb.TagNumber(8)
  $core.bool hasIgnoredCount() => $_has(7);
  @$pb.TagNumber(8)
  void clearIgnoredCount() => $_clearField(8);

  @$pb.TagNumber(9)
  $core.int get duplicateCount => $_getIZ(8);
  @$pb.TagNumber(9)
  set duplicateCount($core.int v) {
    $_setUnsignedInt32(8, v);
  }

  @$pb.TagNumber(9)
  $core.bool hasDuplicateCount() => $_has(8);
  @$pb.TagNumber(9)
  void clearDuplicateCount() => $_clearField(9);

  /// Exact echo of the accepted batch authority.
  @$pb.TagNumber(10)
  $1.RuntimeEvidenceProvenance get provenance => $_getN(9);
  @$pb.TagNumber(10)
  set provenance($1.RuntimeEvidenceProvenance v) {
    $_setField(10, v);
  }

  @$pb.TagNumber(10)
  $core.bool hasProvenance() => $_has(9);
  @$pb.TagNumber(10)
  void clearProvenance() => $_clearField(10);
  @$pb.TagNumber(10)
  $1.RuntimeEvidenceProvenance ensureProvenance() => $_ensure(9);
}

class ReportRuntimeObservationsRequest extends $pb.GeneratedMessage {
  factory ReportRuntimeObservationsRequest({
    $core.String? profileId,
    $core.String? evidenceBatchId,
    $core.Iterable<$1.RuntimeObservation>? observations,
    $core.int? observationLimit,
    $core.int? metricSampleLimit,
    $1.RuntimeEvidenceProvenance? provenance,
  }) {
    final $result = create();
    if (profileId != null) {
      $result.profileId = profileId;
    }
    if (evidenceBatchId != null) {
      $result.evidenceBatchId = evidenceBatchId;
    }
    if (observations != null) {
      $result.observations.addAll(observations);
    }
    if (observationLimit != null) {
      $result.observationLimit = observationLimit;
    }
    if (metricSampleLimit != null) {
      $result.metricSampleLimit = metricSampleLimit;
    }
    if (provenance != null) {
      $result.provenance = provenance;
    }
    return $result;
  }
  ReportRuntimeObservationsRequest._() : super();
  factory ReportRuntimeObservationsRequest.fromBuffer($core.List<$core.int> i,
          [$pb.ExtensionRegistry r = $pb.ExtensionRegistry.EMPTY]) =>
      create()..mergeFromBuffer(i, r);
  factory ReportRuntimeObservationsRequest.fromJson($core.String i,
          [$pb.ExtensionRegistry r = $pb.ExtensionRegistry.EMPTY]) =>
      create()..mergeFromJson(i, r);

  static final $pb.BuilderInfo _i = $pb.BuilderInfo(
      _omitMessageNames ? '' : 'ReportRuntimeObservationsRequest',
      package: const $pb.PackageName(_omitMessageNames ? '' : 'netpilot.v1'),
      createEmptyInstance: create)
    ..aOS(1, _omitFieldNames ? '' : 'profileId')
    ..aOS(2, _omitFieldNames ? '' : 'evidenceBatchId')
    ..pc<$1.RuntimeObservation>(
        3, _omitFieldNames ? '' : 'observations', $pb.PbFieldType.PM,
        subBuilder: $1.RuntimeObservation.create)
    ..a<$core.int>(
        4, _omitFieldNames ? '' : 'observationLimit', $pb.PbFieldType.OU3)
    ..a<$core.int>(
        5, _omitFieldNames ? '' : 'metricSampleLimit', $pb.PbFieldType.OU3)
    ..aOM<$1.RuntimeEvidenceProvenance>(6, _omitFieldNames ? '' : 'provenance',
        subBuilder: $1.RuntimeEvidenceProvenance.create)
    ..hasRequiredFields = false;

  @$core.Deprecated('Using this can add significant overhead to your binary. '
      'Use [GeneratedMessageGenericExtensions.deepCopy] instead. '
      'Will be removed in next major version')
  ReportRuntimeObservationsRequest clone() =>
      ReportRuntimeObservationsRequest()..mergeFromMessage(this);
  @$core.Deprecated('Using this can add significant overhead to your binary. '
      'Use [GeneratedMessageGenericExtensions.rebuild] instead. '
      'Will be removed in next major version')
  ReportRuntimeObservationsRequest copyWith(
          void Function(ReportRuntimeObservationsRequest) updates) =>
      super.copyWith(
              (message) => updates(message as ReportRuntimeObservationsRequest))
          as ReportRuntimeObservationsRequest;

  $pb.BuilderInfo get info_ => _i;

  @$core.pragma('dart2js:noInline')
  static ReportRuntimeObservationsRequest create() =>
      ReportRuntimeObservationsRequest._();
  ReportRuntimeObservationsRequest createEmptyInstance() => create();
  static $pb.PbList<ReportRuntimeObservationsRequest> createRepeated() =>
      $pb.PbList<ReportRuntimeObservationsRequest>();
  @$core.pragma('dart2js:noInline')
  static ReportRuntimeObservationsRequest getDefault() => _defaultInstance ??=
      $pb.GeneratedMessage.$_defaultFor<ReportRuntimeObservationsRequest>(
          create);
  static ReportRuntimeObservationsRequest? _defaultInstance;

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
  $core.String get evidenceBatchId => $_getSZ(1);
  @$pb.TagNumber(2)
  set evidenceBatchId($core.String v) {
    $_setString(1, v);
  }

  @$pb.TagNumber(2)
  $core.bool hasEvidenceBatchId() => $_has(1);
  @$pb.TagNumber(2)
  void clearEvidenceBatchId() => $_clearField(2);

  /// Items must not carry provenance. Core installs this single batch authority
  /// on every accepted process-local or durable observation.
  @$pb.TagNumber(3)
  $pb.PbList<$1.RuntimeObservation> get observations => $_getList(2);

  @$pb.TagNumber(4)
  $core.int get observationLimit => $_getIZ(3);
  @$pb.TagNumber(4)
  set observationLimit($core.int v) {
    $_setUnsignedInt32(3, v);
  }

  @$pb.TagNumber(4)
  $core.bool hasObservationLimit() => $_has(3);
  @$pb.TagNumber(4)
  void clearObservationLimit() => $_clearField(4);

  @$pb.TagNumber(5)
  $core.int get metricSampleLimit => $_getIZ(4);
  @$pb.TagNumber(5)
  set metricSampleLimit($core.int v) {
    $_setUnsignedInt32(4, v);
  }

  @$pb.TagNumber(5)
  $core.bool hasMetricSampleLimit() => $_has(4);
  @$pb.TagNumber(5)
  void clearMetricSampleLimit() => $_clearField(5);

  @$pb.TagNumber(6)
  $1.RuntimeEvidenceProvenance get provenance => $_getN(5);
  @$pb.TagNumber(6)
  set provenance($1.RuntimeEvidenceProvenance v) {
    $_setField(6, v);
  }

  @$pb.TagNumber(6)
  $core.bool hasProvenance() => $_has(5);
  @$pb.TagNumber(6)
  void clearProvenance() => $_clearField(6);
  @$pb.TagNumber(6)
  $1.RuntimeEvidenceProvenance ensureProvenance() => $_ensure(5);
}

class ReportRuntimeObservationsResponse extends $pb.GeneratedMessage {
  factory ReportRuntimeObservationsResponse({
    $core.String? evidenceBatchId,
    $1.RuntimeConfigResponse? runtimeConfig,
    $core.int? acceptedCount,
    $core.int? ignoredCount,
    $core.int? duplicateCount,
    $1.RuntimeEvidenceProvenance? provenance,
  }) {
    final $result = create();
    if (evidenceBatchId != null) {
      $result.evidenceBatchId = evidenceBatchId;
    }
    if (runtimeConfig != null) {
      $result.runtimeConfig = runtimeConfig;
    }
    if (acceptedCount != null) {
      $result.acceptedCount = acceptedCount;
    }
    if (ignoredCount != null) {
      $result.ignoredCount = ignoredCount;
    }
    if (duplicateCount != null) {
      $result.duplicateCount = duplicateCount;
    }
    if (provenance != null) {
      $result.provenance = provenance;
    }
    return $result;
  }
  ReportRuntimeObservationsResponse._() : super();
  factory ReportRuntimeObservationsResponse.fromBuffer($core.List<$core.int> i,
          [$pb.ExtensionRegistry r = $pb.ExtensionRegistry.EMPTY]) =>
      create()..mergeFromBuffer(i, r);
  factory ReportRuntimeObservationsResponse.fromJson($core.String i,
          [$pb.ExtensionRegistry r = $pb.ExtensionRegistry.EMPTY]) =>
      create()..mergeFromJson(i, r);

  static final $pb.BuilderInfo _i = $pb.BuilderInfo(
      _omitMessageNames ? '' : 'ReportRuntimeObservationsResponse',
      package: const $pb.PackageName(_omitMessageNames ? '' : 'netpilot.v1'),
      createEmptyInstance: create)
    ..aOS(1, _omitFieldNames ? '' : 'evidenceBatchId')
    ..aOM<$1.RuntimeConfigResponse>(2, _omitFieldNames ? '' : 'runtimeConfig',
        subBuilder: $1.RuntimeConfigResponse.create)
    ..a<$core.int>(
        3, _omitFieldNames ? '' : 'acceptedCount', $pb.PbFieldType.OU3)
    ..a<$core.int>(
        4, _omitFieldNames ? '' : 'ignoredCount', $pb.PbFieldType.OU3)
    ..a<$core.int>(
        5, _omitFieldNames ? '' : 'duplicateCount', $pb.PbFieldType.OU3)
    ..aOM<$1.RuntimeEvidenceProvenance>(6, _omitFieldNames ? '' : 'provenance',
        subBuilder: $1.RuntimeEvidenceProvenance.create)
    ..hasRequiredFields = false;

  @$core.Deprecated('Using this can add significant overhead to your binary. '
      'Use [GeneratedMessageGenericExtensions.deepCopy] instead. '
      'Will be removed in next major version')
  ReportRuntimeObservationsResponse clone() =>
      ReportRuntimeObservationsResponse()..mergeFromMessage(this);
  @$core.Deprecated('Using this can add significant overhead to your binary. '
      'Use [GeneratedMessageGenericExtensions.rebuild] instead. '
      'Will be removed in next major version')
  ReportRuntimeObservationsResponse copyWith(
          void Function(ReportRuntimeObservationsResponse) updates) =>
      super.copyWith((message) =>
              updates(message as ReportRuntimeObservationsResponse))
          as ReportRuntimeObservationsResponse;

  $pb.BuilderInfo get info_ => _i;

  @$core.pragma('dart2js:noInline')
  static ReportRuntimeObservationsResponse create() =>
      ReportRuntimeObservationsResponse._();
  ReportRuntimeObservationsResponse createEmptyInstance() => create();
  static $pb.PbList<ReportRuntimeObservationsResponse> createRepeated() =>
      $pb.PbList<ReportRuntimeObservationsResponse>();
  @$core.pragma('dart2js:noInline')
  static ReportRuntimeObservationsResponse getDefault() => _defaultInstance ??=
      $pb.GeneratedMessage.$_defaultFor<ReportRuntimeObservationsResponse>(
          create);
  static ReportRuntimeObservationsResponse? _defaultInstance;

  @$pb.TagNumber(1)
  $core.String get evidenceBatchId => $_getSZ(0);
  @$pb.TagNumber(1)
  set evidenceBatchId($core.String v) {
    $_setString(0, v);
  }

  @$pb.TagNumber(1)
  $core.bool hasEvidenceBatchId() => $_has(0);
  @$pb.TagNumber(1)
  void clearEvidenceBatchId() => $_clearField(1);

  @$pb.TagNumber(2)
  $1.RuntimeConfigResponse get runtimeConfig => $_getN(1);
  @$pb.TagNumber(2)
  set runtimeConfig($1.RuntimeConfigResponse v) {
    $_setField(2, v);
  }

  @$pb.TagNumber(2)
  $core.bool hasRuntimeConfig() => $_has(1);
  @$pb.TagNumber(2)
  void clearRuntimeConfig() => $_clearField(2);
  @$pb.TagNumber(2)
  $1.RuntimeConfigResponse ensureRuntimeConfig() => $_ensure(1);

  @$pb.TagNumber(3)
  $core.int get acceptedCount => $_getIZ(2);
  @$pb.TagNumber(3)
  set acceptedCount($core.int v) {
    $_setUnsignedInt32(2, v);
  }

  @$pb.TagNumber(3)
  $core.bool hasAcceptedCount() => $_has(2);
  @$pb.TagNumber(3)
  void clearAcceptedCount() => $_clearField(3);

  @$pb.TagNumber(4)
  $core.int get ignoredCount => $_getIZ(3);
  @$pb.TagNumber(4)
  set ignoredCount($core.int v) {
    $_setUnsignedInt32(3, v);
  }

  @$pb.TagNumber(4)
  $core.bool hasIgnoredCount() => $_has(3);
  @$pb.TagNumber(4)
  void clearIgnoredCount() => $_clearField(4);

  @$pb.TagNumber(5)
  $core.int get duplicateCount => $_getIZ(4);
  @$pb.TagNumber(5)
  set duplicateCount($core.int v) {
    $_setUnsignedInt32(4, v);
  }

  @$pb.TagNumber(5)
  $core.bool hasDuplicateCount() => $_has(4);
  @$pb.TagNumber(5)
  void clearDuplicateCount() => $_clearField(5);

  /// Exact echo of the accepted batch authority.
  @$pb.TagNumber(6)
  $1.RuntimeEvidenceProvenance get provenance => $_getN(5);
  @$pb.TagNumber(6)
  set provenance($1.RuntimeEvidenceProvenance v) {
    $_setField(6, v);
  }

  @$pb.TagNumber(6)
  $core.bool hasProvenance() => $_has(5);
  @$pb.TagNumber(6)
  void clearProvenance() => $_clearField(6);
  @$pb.TagNumber(6)
  $1.RuntimeEvidenceProvenance ensureProvenance() => $_ensure(5);
}

/// The first page carries every selector. A continuation carries only the opaque
/// process-local capability, preventing owner, page-size, and version drift.
class ListRuntimeObservationsStart extends $pb.GeneratedMessage {
  factory ListRuntimeObservationsStart({
    $1.RuntimeEvidenceOwner? owner,
    $core.int? pageSize,
    $0.StateVersion? minimumStateVersion,
  }) {
    final $result = create();
    if (owner != null) {
      $result.owner = owner;
    }
    if (pageSize != null) {
      $result.pageSize = pageSize;
    }
    if (minimumStateVersion != null) {
      $result.minimumStateVersion = minimumStateVersion;
    }
    return $result;
  }
  ListRuntimeObservationsStart._() : super();
  factory ListRuntimeObservationsStart.fromBuffer($core.List<$core.int> i,
          [$pb.ExtensionRegistry r = $pb.ExtensionRegistry.EMPTY]) =>
      create()..mergeFromBuffer(i, r);
  factory ListRuntimeObservationsStart.fromJson($core.String i,
          [$pb.ExtensionRegistry r = $pb.ExtensionRegistry.EMPTY]) =>
      create()..mergeFromJson(i, r);

  static final $pb.BuilderInfo _i = $pb.BuilderInfo(
      _omitMessageNames ? '' : 'ListRuntimeObservationsStart',
      package: const $pb.PackageName(_omitMessageNames ? '' : 'netpilot.v1'),
      createEmptyInstance: create)
    ..aOM<$1.RuntimeEvidenceOwner>(1, _omitFieldNames ? '' : 'owner',
        subBuilder: $1.RuntimeEvidenceOwner.create)
    ..a<$core.int>(2, _omitFieldNames ? '' : 'pageSize', $pb.PbFieldType.OU3)
    ..aOM<$0.StateVersion>(3, _omitFieldNames ? '' : 'minimumStateVersion',
        subBuilder: $0.StateVersion.create)
    ..hasRequiredFields = false;

  @$core.Deprecated('Using this can add significant overhead to your binary. '
      'Use [GeneratedMessageGenericExtensions.deepCopy] instead. '
      'Will be removed in next major version')
  ListRuntimeObservationsStart clone() =>
      ListRuntimeObservationsStart()..mergeFromMessage(this);
  @$core.Deprecated('Using this can add significant overhead to your binary. '
      'Use [GeneratedMessageGenericExtensions.rebuild] instead. '
      'Will be removed in next major version')
  ListRuntimeObservationsStart copyWith(
          void Function(ListRuntimeObservationsStart) updates) =>
      super.copyWith(
              (message) => updates(message as ListRuntimeObservationsStart))
          as ListRuntimeObservationsStart;

  $pb.BuilderInfo get info_ => _i;

  @$core.pragma('dart2js:noInline')
  static ListRuntimeObservationsStart create() =>
      ListRuntimeObservationsStart._();
  ListRuntimeObservationsStart createEmptyInstance() => create();
  static $pb.PbList<ListRuntimeObservationsStart> createRepeated() =>
      $pb.PbList<ListRuntimeObservationsStart>();
  @$core.pragma('dart2js:noInline')
  static ListRuntimeObservationsStart getDefault() => _defaultInstance ??=
      $pb.GeneratedMessage.$_defaultFor<ListRuntimeObservationsStart>(create);
  static ListRuntimeObservationsStart? _defaultInstance;

  @$pb.TagNumber(1)
  $1.RuntimeEvidenceOwner get owner => $_getN(0);
  @$pb.TagNumber(1)
  set owner($1.RuntimeEvidenceOwner v) {
    $_setField(1, v);
  }

  @$pb.TagNumber(1)
  $core.bool hasOwner() => $_has(0);
  @$pb.TagNumber(1)
  void clearOwner() => $_clearField(1);
  @$pb.TagNumber(1)
  $1.RuntimeEvidenceOwner ensureOwner() => $_ensure(0);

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

enum ListRuntimeObservationsRequest_Page { start, pageToken, notSet }

class ListRuntimeObservationsRequest extends $pb.GeneratedMessage {
  factory ListRuntimeObservationsRequest({
    ListRuntimeObservationsStart? start,
    $core.String? pageToken,
  }) {
    final $result = create();
    if (start != null) {
      $result.start = start;
    }
    if (pageToken != null) {
      $result.pageToken = pageToken;
    }
    return $result;
  }
  ListRuntimeObservationsRequest._() : super();
  factory ListRuntimeObservationsRequest.fromBuffer($core.List<$core.int> i,
          [$pb.ExtensionRegistry r = $pb.ExtensionRegistry.EMPTY]) =>
      create()..mergeFromBuffer(i, r);
  factory ListRuntimeObservationsRequest.fromJson($core.String i,
          [$pb.ExtensionRegistry r = $pb.ExtensionRegistry.EMPTY]) =>
      create()..mergeFromJson(i, r);

  static const $core.Map<$core.int, ListRuntimeObservationsRequest_Page>
      _ListRuntimeObservationsRequest_PageByTag = {
    1: ListRuntimeObservationsRequest_Page.start,
    2: ListRuntimeObservationsRequest_Page.pageToken,
    0: ListRuntimeObservationsRequest_Page.notSet
  };
  static final $pb.BuilderInfo _i = $pb.BuilderInfo(
      _omitMessageNames ? '' : 'ListRuntimeObservationsRequest',
      package: const $pb.PackageName(_omitMessageNames ? '' : 'netpilot.v1'),
      createEmptyInstance: create)
    ..oo(0, [1, 2])
    ..aOM<ListRuntimeObservationsStart>(1, _omitFieldNames ? '' : 'start',
        subBuilder: ListRuntimeObservationsStart.create)
    ..aOS(2, _omitFieldNames ? '' : 'pageToken')
    ..hasRequiredFields = false;

  @$core.Deprecated('Using this can add significant overhead to your binary. '
      'Use [GeneratedMessageGenericExtensions.deepCopy] instead. '
      'Will be removed in next major version')
  ListRuntimeObservationsRequest clone() =>
      ListRuntimeObservationsRequest()..mergeFromMessage(this);
  @$core.Deprecated('Using this can add significant overhead to your binary. '
      'Use [GeneratedMessageGenericExtensions.rebuild] instead. '
      'Will be removed in next major version')
  ListRuntimeObservationsRequest copyWith(
          void Function(ListRuntimeObservationsRequest) updates) =>
      super.copyWith(
              (message) => updates(message as ListRuntimeObservationsRequest))
          as ListRuntimeObservationsRequest;

  $pb.BuilderInfo get info_ => _i;

  @$core.pragma('dart2js:noInline')
  static ListRuntimeObservationsRequest create() =>
      ListRuntimeObservationsRequest._();
  ListRuntimeObservationsRequest createEmptyInstance() => create();
  static $pb.PbList<ListRuntimeObservationsRequest> createRepeated() =>
      $pb.PbList<ListRuntimeObservationsRequest>();
  @$core.pragma('dart2js:noInline')
  static ListRuntimeObservationsRequest getDefault() => _defaultInstance ??=
      $pb.GeneratedMessage.$_defaultFor<ListRuntimeObservationsRequest>(create);
  static ListRuntimeObservationsRequest? _defaultInstance;

  ListRuntimeObservationsRequest_Page whichPage() =>
      _ListRuntimeObservationsRequest_PageByTag[$_whichOneof(0)]!;
  void clearPage() => $_clearField($_whichOneof(0));

  @$pb.TagNumber(1)
  ListRuntimeObservationsStart get start => $_getN(0);
  @$pb.TagNumber(1)
  set start(ListRuntimeObservationsStart v) {
    $_setField(1, v);
  }

  @$pb.TagNumber(1)
  $core.bool hasStart() => $_has(0);
  @$pb.TagNumber(1)
  void clearStart() => $_clearField(1);
  @$pb.TagNumber(1)
  ListRuntimeObservationsStart ensureStart() => $_ensure(0);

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
}

/// StateVersion identifies the durable Core configuration captured alongside the
/// observation window. snapshot_id separately identifies the frozen live/durable
/// projection because process-local live records are not content-addressed by
/// StateVersion. source_retention_saturated distinguishes a complete drain of
/// the retained window from a claim of complete historical retention.
class ListRuntimeObservationsResponse extends $pb.GeneratedMessage {
  factory ListRuntimeObservationsResponse({
    $1.RuntimeEvidenceOwner? owner,
    $core.Iterable<$1.RuntimeObservation>? observations,
    $core.int? sourceTotal,
    $core.int? matchedTotal,
    $core.String? nextPageToken,
    $0.StateVersion? stateVersion,
    $core.String? snapshotId,
    $fixnum.Int64? snapshotUnixMs,
    $core.bool? sourceRetentionSaturated,
  }) {
    final $result = create();
    if (owner != null) {
      $result.owner = owner;
    }
    if (observations != null) {
      $result.observations.addAll(observations);
    }
    if (sourceTotal != null) {
      $result.sourceTotal = sourceTotal;
    }
    if (matchedTotal != null) {
      $result.matchedTotal = matchedTotal;
    }
    if (nextPageToken != null) {
      $result.nextPageToken = nextPageToken;
    }
    if (stateVersion != null) {
      $result.stateVersion = stateVersion;
    }
    if (snapshotId != null) {
      $result.snapshotId = snapshotId;
    }
    if (snapshotUnixMs != null) {
      $result.snapshotUnixMs = snapshotUnixMs;
    }
    if (sourceRetentionSaturated != null) {
      $result.sourceRetentionSaturated = sourceRetentionSaturated;
    }
    return $result;
  }
  ListRuntimeObservationsResponse._() : super();
  factory ListRuntimeObservationsResponse.fromBuffer($core.List<$core.int> i,
          [$pb.ExtensionRegistry r = $pb.ExtensionRegistry.EMPTY]) =>
      create()..mergeFromBuffer(i, r);
  factory ListRuntimeObservationsResponse.fromJson($core.String i,
          [$pb.ExtensionRegistry r = $pb.ExtensionRegistry.EMPTY]) =>
      create()..mergeFromJson(i, r);

  static final $pb.BuilderInfo _i = $pb.BuilderInfo(
      _omitMessageNames ? '' : 'ListRuntimeObservationsResponse',
      package: const $pb.PackageName(_omitMessageNames ? '' : 'netpilot.v1'),
      createEmptyInstance: create)
    ..aOM<$1.RuntimeEvidenceOwner>(1, _omitFieldNames ? '' : 'owner',
        subBuilder: $1.RuntimeEvidenceOwner.create)
    ..pc<$1.RuntimeObservation>(
        2, _omitFieldNames ? '' : 'observations', $pb.PbFieldType.PM,
        subBuilder: $1.RuntimeObservation.create)
    ..a<$core.int>(3, _omitFieldNames ? '' : 'sourceTotal', $pb.PbFieldType.OU3)
    ..a<$core.int>(
        4, _omitFieldNames ? '' : 'matchedTotal', $pb.PbFieldType.OU3)
    ..aOS(5, _omitFieldNames ? '' : 'nextPageToken')
    ..aOM<$0.StateVersion>(6, _omitFieldNames ? '' : 'stateVersion',
        subBuilder: $0.StateVersion.create)
    ..aOS(7, _omitFieldNames ? '' : 'snapshotId')
    ..aInt64(8, _omitFieldNames ? '' : 'snapshotUnixMs')
    ..aOB(9, _omitFieldNames ? '' : 'sourceRetentionSaturated')
    ..hasRequiredFields = false;

  @$core.Deprecated('Using this can add significant overhead to your binary. '
      'Use [GeneratedMessageGenericExtensions.deepCopy] instead. '
      'Will be removed in next major version')
  ListRuntimeObservationsResponse clone() =>
      ListRuntimeObservationsResponse()..mergeFromMessage(this);
  @$core.Deprecated('Using this can add significant overhead to your binary. '
      'Use [GeneratedMessageGenericExtensions.rebuild] instead. '
      'Will be removed in next major version')
  ListRuntimeObservationsResponse copyWith(
          void Function(ListRuntimeObservationsResponse) updates) =>
      super.copyWith(
              (message) => updates(message as ListRuntimeObservationsResponse))
          as ListRuntimeObservationsResponse;

  $pb.BuilderInfo get info_ => _i;

  @$core.pragma('dart2js:noInline')
  static ListRuntimeObservationsResponse create() =>
      ListRuntimeObservationsResponse._();
  ListRuntimeObservationsResponse createEmptyInstance() => create();
  static $pb.PbList<ListRuntimeObservationsResponse> createRepeated() =>
      $pb.PbList<ListRuntimeObservationsResponse>();
  @$core.pragma('dart2js:noInline')
  static ListRuntimeObservationsResponse getDefault() => _defaultInstance ??=
      $pb.GeneratedMessage.$_defaultFor<ListRuntimeObservationsResponse>(
          create);
  static ListRuntimeObservationsResponse? _defaultInstance;

  @$pb.TagNumber(1)
  $1.RuntimeEvidenceOwner get owner => $_getN(0);
  @$pb.TagNumber(1)
  set owner($1.RuntimeEvidenceOwner v) {
    $_setField(1, v);
  }

  @$pb.TagNumber(1)
  $core.bool hasOwner() => $_has(0);
  @$pb.TagNumber(1)
  void clearOwner() => $_clearField(1);
  @$pb.TagNumber(1)
  $1.RuntimeEvidenceOwner ensureOwner() => $_ensure(0);

  @$pb.TagNumber(2)
  $pb.PbList<$1.RuntimeObservation> get observations => $_getList(1);

  @$pb.TagNumber(3)
  $core.int get sourceTotal => $_getIZ(2);
  @$pb.TagNumber(3)
  set sourceTotal($core.int v) {
    $_setUnsignedInt32(2, v);
  }

  @$pb.TagNumber(3)
  $core.bool hasSourceTotal() => $_has(2);
  @$pb.TagNumber(3)
  void clearSourceTotal() => $_clearField(3);

  @$pb.TagNumber(4)
  $core.int get matchedTotal => $_getIZ(3);
  @$pb.TagNumber(4)
  set matchedTotal($core.int v) {
    $_setUnsignedInt32(3, v);
  }

  @$pb.TagNumber(4)
  $core.bool hasMatchedTotal() => $_has(3);
  @$pb.TagNumber(4)
  void clearMatchedTotal() => $_clearField(4);

  @$pb.TagNumber(5)
  $core.String get nextPageToken => $_getSZ(4);
  @$pb.TagNumber(5)
  set nextPageToken($core.String v) {
    $_setString(4, v);
  }

  @$pb.TagNumber(5)
  $core.bool hasNextPageToken() => $_has(4);
  @$pb.TagNumber(5)
  void clearNextPageToken() => $_clearField(5);

  @$pb.TagNumber(6)
  $0.StateVersion get stateVersion => $_getN(5);
  @$pb.TagNumber(6)
  set stateVersion($0.StateVersion v) {
    $_setField(6, v);
  }

  @$pb.TagNumber(6)
  $core.bool hasStateVersion() => $_has(5);
  @$pb.TagNumber(6)
  void clearStateVersion() => $_clearField(6);
  @$pb.TagNumber(6)
  $0.StateVersion ensureStateVersion() => $_ensure(5);

  @$pb.TagNumber(7)
  $core.String get snapshotId => $_getSZ(6);
  @$pb.TagNumber(7)
  set snapshotId($core.String v) {
    $_setString(6, v);
  }

  @$pb.TagNumber(7)
  $core.bool hasSnapshotId() => $_has(6);
  @$pb.TagNumber(7)
  void clearSnapshotId() => $_clearField(7);

  @$pb.TagNumber(8)
  $fixnum.Int64 get snapshotUnixMs => $_getI64(7);
  @$pb.TagNumber(8)
  set snapshotUnixMs($fixnum.Int64 v) {
    $_setInt64(7, v);
  }

  @$pb.TagNumber(8)
  $core.bool hasSnapshotUnixMs() => $_has(7);
  @$pb.TagNumber(8)
  void clearSnapshotUnixMs() => $_clearField(8);

  @$pb.TagNumber(9)
  $core.bool get sourceRetentionSaturated => $_getBF(8);
  @$pb.TagNumber(9)
  set sourceRetentionSaturated($core.bool v) {
    $_setBool(8, v);
  }

  @$pb.TagNumber(9)
  $core.bool hasSourceRetentionSaturated() => $_has(8);
  @$pb.TagNumber(9)
  void clearSourceRetentionSaturated() => $_clearField(9);
}

/// Runtime metric samples are Host evidence and therefore use the same exact
/// tunnel-owner selector and continuation discipline as runtime observations.
class ListRuntimeMetricSamplesStart extends $pb.GeneratedMessage {
  factory ListRuntimeMetricSamplesStart({
    $1.RuntimeEvidenceOwner? owner,
    $core.int? pageSize,
    $0.StateVersion? minimumStateVersion,
  }) {
    final $result = create();
    if (owner != null) {
      $result.owner = owner;
    }
    if (pageSize != null) {
      $result.pageSize = pageSize;
    }
    if (minimumStateVersion != null) {
      $result.minimumStateVersion = minimumStateVersion;
    }
    return $result;
  }
  ListRuntimeMetricSamplesStart._() : super();
  factory ListRuntimeMetricSamplesStart.fromBuffer($core.List<$core.int> i,
          [$pb.ExtensionRegistry r = $pb.ExtensionRegistry.EMPTY]) =>
      create()..mergeFromBuffer(i, r);
  factory ListRuntimeMetricSamplesStart.fromJson($core.String i,
          [$pb.ExtensionRegistry r = $pb.ExtensionRegistry.EMPTY]) =>
      create()..mergeFromJson(i, r);

  static final $pb.BuilderInfo _i = $pb.BuilderInfo(
      _omitMessageNames ? '' : 'ListRuntimeMetricSamplesStart',
      package: const $pb.PackageName(_omitMessageNames ? '' : 'netpilot.v1'),
      createEmptyInstance: create)
    ..aOM<$1.RuntimeEvidenceOwner>(1, _omitFieldNames ? '' : 'owner',
        subBuilder: $1.RuntimeEvidenceOwner.create)
    ..a<$core.int>(2, _omitFieldNames ? '' : 'pageSize', $pb.PbFieldType.OU3)
    ..aOM<$0.StateVersion>(3, _omitFieldNames ? '' : 'minimumStateVersion',
        subBuilder: $0.StateVersion.create)
    ..hasRequiredFields = false;

  @$core.Deprecated('Using this can add significant overhead to your binary. '
      'Use [GeneratedMessageGenericExtensions.deepCopy] instead. '
      'Will be removed in next major version')
  ListRuntimeMetricSamplesStart clone() =>
      ListRuntimeMetricSamplesStart()..mergeFromMessage(this);
  @$core.Deprecated('Using this can add significant overhead to your binary. '
      'Use [GeneratedMessageGenericExtensions.rebuild] instead. '
      'Will be removed in next major version')
  ListRuntimeMetricSamplesStart copyWith(
          void Function(ListRuntimeMetricSamplesStart) updates) =>
      super.copyWith(
              (message) => updates(message as ListRuntimeMetricSamplesStart))
          as ListRuntimeMetricSamplesStart;

  $pb.BuilderInfo get info_ => _i;

  @$core.pragma('dart2js:noInline')
  static ListRuntimeMetricSamplesStart create() =>
      ListRuntimeMetricSamplesStart._();
  ListRuntimeMetricSamplesStart createEmptyInstance() => create();
  static $pb.PbList<ListRuntimeMetricSamplesStart> createRepeated() =>
      $pb.PbList<ListRuntimeMetricSamplesStart>();
  @$core.pragma('dart2js:noInline')
  static ListRuntimeMetricSamplesStart getDefault() => _defaultInstance ??=
      $pb.GeneratedMessage.$_defaultFor<ListRuntimeMetricSamplesStart>(create);
  static ListRuntimeMetricSamplesStart? _defaultInstance;

  @$pb.TagNumber(1)
  $1.RuntimeEvidenceOwner get owner => $_getN(0);
  @$pb.TagNumber(1)
  set owner($1.RuntimeEvidenceOwner v) {
    $_setField(1, v);
  }

  @$pb.TagNumber(1)
  $core.bool hasOwner() => $_has(0);
  @$pb.TagNumber(1)
  void clearOwner() => $_clearField(1);
  @$pb.TagNumber(1)
  $1.RuntimeEvidenceOwner ensureOwner() => $_ensure(0);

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

enum ListRuntimeMetricSamplesRequest_Page { start, pageToken, notSet }

class ListRuntimeMetricSamplesRequest extends $pb.GeneratedMessage {
  factory ListRuntimeMetricSamplesRequest({
    ListRuntimeMetricSamplesStart? start,
    $core.String? pageToken,
  }) {
    final $result = create();
    if (start != null) {
      $result.start = start;
    }
    if (pageToken != null) {
      $result.pageToken = pageToken;
    }
    return $result;
  }
  ListRuntimeMetricSamplesRequest._() : super();
  factory ListRuntimeMetricSamplesRequest.fromBuffer($core.List<$core.int> i,
          [$pb.ExtensionRegistry r = $pb.ExtensionRegistry.EMPTY]) =>
      create()..mergeFromBuffer(i, r);
  factory ListRuntimeMetricSamplesRequest.fromJson($core.String i,
          [$pb.ExtensionRegistry r = $pb.ExtensionRegistry.EMPTY]) =>
      create()..mergeFromJson(i, r);

  static const $core.Map<$core.int, ListRuntimeMetricSamplesRequest_Page>
      _ListRuntimeMetricSamplesRequest_PageByTag = {
    1: ListRuntimeMetricSamplesRequest_Page.start,
    2: ListRuntimeMetricSamplesRequest_Page.pageToken,
    0: ListRuntimeMetricSamplesRequest_Page.notSet
  };
  static final $pb.BuilderInfo _i = $pb.BuilderInfo(
      _omitMessageNames ? '' : 'ListRuntimeMetricSamplesRequest',
      package: const $pb.PackageName(_omitMessageNames ? '' : 'netpilot.v1'),
      createEmptyInstance: create)
    ..oo(0, [1, 2])
    ..aOM<ListRuntimeMetricSamplesStart>(1, _omitFieldNames ? '' : 'start',
        subBuilder: ListRuntimeMetricSamplesStart.create)
    ..aOS(2, _omitFieldNames ? '' : 'pageToken')
    ..hasRequiredFields = false;

  @$core.Deprecated('Using this can add significant overhead to your binary. '
      'Use [GeneratedMessageGenericExtensions.deepCopy] instead. '
      'Will be removed in next major version')
  ListRuntimeMetricSamplesRequest clone() =>
      ListRuntimeMetricSamplesRequest()..mergeFromMessage(this);
  @$core.Deprecated('Using this can add significant overhead to your binary. '
      'Use [GeneratedMessageGenericExtensions.rebuild] instead. '
      'Will be removed in next major version')
  ListRuntimeMetricSamplesRequest copyWith(
          void Function(ListRuntimeMetricSamplesRequest) updates) =>
      super.copyWith(
              (message) => updates(message as ListRuntimeMetricSamplesRequest))
          as ListRuntimeMetricSamplesRequest;

  $pb.BuilderInfo get info_ => _i;

  @$core.pragma('dart2js:noInline')
  static ListRuntimeMetricSamplesRequest create() =>
      ListRuntimeMetricSamplesRequest._();
  ListRuntimeMetricSamplesRequest createEmptyInstance() => create();
  static $pb.PbList<ListRuntimeMetricSamplesRequest> createRepeated() =>
      $pb.PbList<ListRuntimeMetricSamplesRequest>();
  @$core.pragma('dart2js:noInline')
  static ListRuntimeMetricSamplesRequest getDefault() => _defaultInstance ??=
      $pb.GeneratedMessage.$_defaultFor<ListRuntimeMetricSamplesRequest>(
          create);
  static ListRuntimeMetricSamplesRequest? _defaultInstance;

  ListRuntimeMetricSamplesRequest_Page whichPage() =>
      _ListRuntimeMetricSamplesRequest_PageByTag[$_whichOneof(0)]!;
  void clearPage() => $_clearField($_whichOneof(0));

  @$pb.TagNumber(1)
  ListRuntimeMetricSamplesStart get start => $_getN(0);
  @$pb.TagNumber(1)
  set start(ListRuntimeMetricSamplesStart v) {
    $_setField(1, v);
  }

  @$pb.TagNumber(1)
  $core.bool hasStart() => $_has(0);
  @$pb.TagNumber(1)
  void clearStart() => $_clearField(1);
  @$pb.TagNumber(1)
  ListRuntimeMetricSamplesStart ensureStart() => $_ensure(0);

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
}

class ListRuntimeMetricSamplesResponse extends $pb.GeneratedMessage {
  factory ListRuntimeMetricSamplesResponse({
    $1.RuntimeEvidenceOwner? owner,
    $core.Iterable<$1.MetricSample>? samples,
    $core.int? sourceTotal,
    $core.int? matchedTotal,
    $core.String? nextPageToken,
    $0.StateVersion? stateVersion,
    $core.String? snapshotId,
    $fixnum.Int64? snapshotUnixMs,
    $core.bool? sourceRetentionSaturated,
  }) {
    final $result = create();
    if (owner != null) {
      $result.owner = owner;
    }
    if (samples != null) {
      $result.samples.addAll(samples);
    }
    if (sourceTotal != null) {
      $result.sourceTotal = sourceTotal;
    }
    if (matchedTotal != null) {
      $result.matchedTotal = matchedTotal;
    }
    if (nextPageToken != null) {
      $result.nextPageToken = nextPageToken;
    }
    if (stateVersion != null) {
      $result.stateVersion = stateVersion;
    }
    if (snapshotId != null) {
      $result.snapshotId = snapshotId;
    }
    if (snapshotUnixMs != null) {
      $result.snapshotUnixMs = snapshotUnixMs;
    }
    if (sourceRetentionSaturated != null) {
      $result.sourceRetentionSaturated = sourceRetentionSaturated;
    }
    return $result;
  }
  ListRuntimeMetricSamplesResponse._() : super();
  factory ListRuntimeMetricSamplesResponse.fromBuffer($core.List<$core.int> i,
          [$pb.ExtensionRegistry r = $pb.ExtensionRegistry.EMPTY]) =>
      create()..mergeFromBuffer(i, r);
  factory ListRuntimeMetricSamplesResponse.fromJson($core.String i,
          [$pb.ExtensionRegistry r = $pb.ExtensionRegistry.EMPTY]) =>
      create()..mergeFromJson(i, r);

  static final $pb.BuilderInfo _i = $pb.BuilderInfo(
      _omitMessageNames ? '' : 'ListRuntimeMetricSamplesResponse',
      package: const $pb.PackageName(_omitMessageNames ? '' : 'netpilot.v1'),
      createEmptyInstance: create)
    ..aOM<$1.RuntimeEvidenceOwner>(1, _omitFieldNames ? '' : 'owner',
        subBuilder: $1.RuntimeEvidenceOwner.create)
    ..pc<$1.MetricSample>(
        2, _omitFieldNames ? '' : 'samples', $pb.PbFieldType.PM,
        subBuilder: $1.MetricSample.create)
    ..a<$core.int>(3, _omitFieldNames ? '' : 'sourceTotal', $pb.PbFieldType.OU3)
    ..a<$core.int>(
        4, _omitFieldNames ? '' : 'matchedTotal', $pb.PbFieldType.OU3)
    ..aOS(5, _omitFieldNames ? '' : 'nextPageToken')
    ..aOM<$0.StateVersion>(6, _omitFieldNames ? '' : 'stateVersion',
        subBuilder: $0.StateVersion.create)
    ..aOS(7, _omitFieldNames ? '' : 'snapshotId')
    ..aInt64(8, _omitFieldNames ? '' : 'snapshotUnixMs')
    ..aOB(9, _omitFieldNames ? '' : 'sourceRetentionSaturated')
    ..hasRequiredFields = false;

  @$core.Deprecated('Using this can add significant overhead to your binary. '
      'Use [GeneratedMessageGenericExtensions.deepCopy] instead. '
      'Will be removed in next major version')
  ListRuntimeMetricSamplesResponse clone() =>
      ListRuntimeMetricSamplesResponse()..mergeFromMessage(this);
  @$core.Deprecated('Using this can add significant overhead to your binary. '
      'Use [GeneratedMessageGenericExtensions.rebuild] instead. '
      'Will be removed in next major version')
  ListRuntimeMetricSamplesResponse copyWith(
          void Function(ListRuntimeMetricSamplesResponse) updates) =>
      super.copyWith(
              (message) => updates(message as ListRuntimeMetricSamplesResponse))
          as ListRuntimeMetricSamplesResponse;

  $pb.BuilderInfo get info_ => _i;

  @$core.pragma('dart2js:noInline')
  static ListRuntimeMetricSamplesResponse create() =>
      ListRuntimeMetricSamplesResponse._();
  ListRuntimeMetricSamplesResponse createEmptyInstance() => create();
  static $pb.PbList<ListRuntimeMetricSamplesResponse> createRepeated() =>
      $pb.PbList<ListRuntimeMetricSamplesResponse>();
  @$core.pragma('dart2js:noInline')
  static ListRuntimeMetricSamplesResponse getDefault() => _defaultInstance ??=
      $pb.GeneratedMessage.$_defaultFor<ListRuntimeMetricSamplesResponse>(
          create);
  static ListRuntimeMetricSamplesResponse? _defaultInstance;

  @$pb.TagNumber(1)
  $1.RuntimeEvidenceOwner get owner => $_getN(0);
  @$pb.TagNumber(1)
  set owner($1.RuntimeEvidenceOwner v) {
    $_setField(1, v);
  }

  @$pb.TagNumber(1)
  $core.bool hasOwner() => $_has(0);
  @$pb.TagNumber(1)
  void clearOwner() => $_clearField(1);
  @$pb.TagNumber(1)
  $1.RuntimeEvidenceOwner ensureOwner() => $_ensure(0);

  @$pb.TagNumber(2)
  $pb.PbList<$1.MetricSample> get samples => $_getList(1);

  @$pb.TagNumber(3)
  $core.int get sourceTotal => $_getIZ(2);
  @$pb.TagNumber(3)
  set sourceTotal($core.int v) {
    $_setUnsignedInt32(2, v);
  }

  @$pb.TagNumber(3)
  $core.bool hasSourceTotal() => $_has(2);
  @$pb.TagNumber(3)
  void clearSourceTotal() => $_clearField(3);

  @$pb.TagNumber(4)
  $core.int get matchedTotal => $_getIZ(3);
  @$pb.TagNumber(4)
  set matchedTotal($core.int v) {
    $_setUnsignedInt32(3, v);
  }

  @$pb.TagNumber(4)
  $core.bool hasMatchedTotal() => $_has(3);
  @$pb.TagNumber(4)
  void clearMatchedTotal() => $_clearField(4);

  @$pb.TagNumber(5)
  $core.String get nextPageToken => $_getSZ(4);
  @$pb.TagNumber(5)
  set nextPageToken($core.String v) {
    $_setString(4, v);
  }

  @$pb.TagNumber(5)
  $core.bool hasNextPageToken() => $_has(4);
  @$pb.TagNumber(5)
  void clearNextPageToken() => $_clearField(5);

  @$pb.TagNumber(6)
  $0.StateVersion get stateVersion => $_getN(5);
  @$pb.TagNumber(6)
  set stateVersion($0.StateVersion v) {
    $_setField(6, v);
  }

  @$pb.TagNumber(6)
  $core.bool hasStateVersion() => $_has(5);
  @$pb.TagNumber(6)
  void clearStateVersion() => $_clearField(6);
  @$pb.TagNumber(6)
  $0.StateVersion ensureStateVersion() => $_ensure(5);

  @$pb.TagNumber(7)
  $core.String get snapshotId => $_getSZ(6);
  @$pb.TagNumber(7)
  set snapshotId($core.String v) {
    $_setString(6, v);
  }

  @$pb.TagNumber(7)
  $core.bool hasSnapshotId() => $_has(6);
  @$pb.TagNumber(7)
  void clearSnapshotId() => $_clearField(7);

  @$pb.TagNumber(8)
  $fixnum.Int64 get snapshotUnixMs => $_getI64(7);
  @$pb.TagNumber(8)
  set snapshotUnixMs($fixnum.Int64 v) {
    $_setInt64(7, v);
  }

  @$pb.TagNumber(8)
  $core.bool hasSnapshotUnixMs() => $_has(7);
  @$pb.TagNumber(8)
  void clearSnapshotUnixMs() => $_clearField(8);

  @$pb.TagNumber(9)
  $core.bool get sourceRetentionSaturated => $_getBF(8);
  @$pb.TagNumber(9)
  set sourceRetentionSaturated($core.bool v) {
    $_setBool(8, v);
  }

  @$pb.TagNumber(9)
  $core.bool hasSourceRetentionSaturated() => $_has(8);
  @$pb.TagNumber(9)
  void clearSourceRetentionSaturated() => $_clearField(9);
}

/// Runtime changes are Core-authored profile history rather than Host evidence.
/// The continuation binds profile_id, page_size, and minimum_state_version.
class ListRuntimeChangesStart extends $pb.GeneratedMessage {
  factory ListRuntimeChangesStart({
    $core.String? profileId,
    $core.int? pageSize,
    $0.StateVersion? minimumStateVersion,
  }) {
    final $result = create();
    if (profileId != null) {
      $result.profileId = profileId;
    }
    if (pageSize != null) {
      $result.pageSize = pageSize;
    }
    if (minimumStateVersion != null) {
      $result.minimumStateVersion = minimumStateVersion;
    }
    return $result;
  }
  ListRuntimeChangesStart._() : super();
  factory ListRuntimeChangesStart.fromBuffer($core.List<$core.int> i,
          [$pb.ExtensionRegistry r = $pb.ExtensionRegistry.EMPTY]) =>
      create()..mergeFromBuffer(i, r);
  factory ListRuntimeChangesStart.fromJson($core.String i,
          [$pb.ExtensionRegistry r = $pb.ExtensionRegistry.EMPTY]) =>
      create()..mergeFromJson(i, r);

  static final $pb.BuilderInfo _i = $pb.BuilderInfo(
      _omitMessageNames ? '' : 'ListRuntimeChangesStart',
      package: const $pb.PackageName(_omitMessageNames ? '' : 'netpilot.v1'),
      createEmptyInstance: create)
    ..aOS(1, _omitFieldNames ? '' : 'profileId')
    ..a<$core.int>(2, _omitFieldNames ? '' : 'pageSize', $pb.PbFieldType.OU3)
    ..aOM<$0.StateVersion>(3, _omitFieldNames ? '' : 'minimumStateVersion',
        subBuilder: $0.StateVersion.create)
    ..hasRequiredFields = false;

  @$core.Deprecated('Using this can add significant overhead to your binary. '
      'Use [GeneratedMessageGenericExtensions.deepCopy] instead. '
      'Will be removed in next major version')
  ListRuntimeChangesStart clone() =>
      ListRuntimeChangesStart()..mergeFromMessage(this);
  @$core.Deprecated('Using this can add significant overhead to your binary. '
      'Use [GeneratedMessageGenericExtensions.rebuild] instead. '
      'Will be removed in next major version')
  ListRuntimeChangesStart copyWith(
          void Function(ListRuntimeChangesStart) updates) =>
      super.copyWith((message) => updates(message as ListRuntimeChangesStart))
          as ListRuntimeChangesStart;

  $pb.BuilderInfo get info_ => _i;

  @$core.pragma('dart2js:noInline')
  static ListRuntimeChangesStart create() => ListRuntimeChangesStart._();
  ListRuntimeChangesStart createEmptyInstance() => create();
  static $pb.PbList<ListRuntimeChangesStart> createRepeated() =>
      $pb.PbList<ListRuntimeChangesStart>();
  @$core.pragma('dart2js:noInline')
  static ListRuntimeChangesStart getDefault() => _defaultInstance ??=
      $pb.GeneratedMessage.$_defaultFor<ListRuntimeChangesStart>(create);
  static ListRuntimeChangesStart? _defaultInstance;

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

enum ListRuntimeChangesRequest_Page { start, pageToken, notSet }

class ListRuntimeChangesRequest extends $pb.GeneratedMessage {
  factory ListRuntimeChangesRequest({
    ListRuntimeChangesStart? start,
    $core.String? pageToken,
  }) {
    final $result = create();
    if (start != null) {
      $result.start = start;
    }
    if (pageToken != null) {
      $result.pageToken = pageToken;
    }
    return $result;
  }
  ListRuntimeChangesRequest._() : super();
  factory ListRuntimeChangesRequest.fromBuffer($core.List<$core.int> i,
          [$pb.ExtensionRegistry r = $pb.ExtensionRegistry.EMPTY]) =>
      create()..mergeFromBuffer(i, r);
  factory ListRuntimeChangesRequest.fromJson($core.String i,
          [$pb.ExtensionRegistry r = $pb.ExtensionRegistry.EMPTY]) =>
      create()..mergeFromJson(i, r);

  static const $core.Map<$core.int, ListRuntimeChangesRequest_Page>
      _ListRuntimeChangesRequest_PageByTag = {
    1: ListRuntimeChangesRequest_Page.start,
    2: ListRuntimeChangesRequest_Page.pageToken,
    0: ListRuntimeChangesRequest_Page.notSet
  };
  static final $pb.BuilderInfo _i = $pb.BuilderInfo(
      _omitMessageNames ? '' : 'ListRuntimeChangesRequest',
      package: const $pb.PackageName(_omitMessageNames ? '' : 'netpilot.v1'),
      createEmptyInstance: create)
    ..oo(0, [1, 2])
    ..aOM<ListRuntimeChangesStart>(1, _omitFieldNames ? '' : 'start',
        subBuilder: ListRuntimeChangesStart.create)
    ..aOS(2, _omitFieldNames ? '' : 'pageToken')
    ..hasRequiredFields = false;

  @$core.Deprecated('Using this can add significant overhead to your binary. '
      'Use [GeneratedMessageGenericExtensions.deepCopy] instead. '
      'Will be removed in next major version')
  ListRuntimeChangesRequest clone() =>
      ListRuntimeChangesRequest()..mergeFromMessage(this);
  @$core.Deprecated('Using this can add significant overhead to your binary. '
      'Use [GeneratedMessageGenericExtensions.rebuild] instead. '
      'Will be removed in next major version')
  ListRuntimeChangesRequest copyWith(
          void Function(ListRuntimeChangesRequest) updates) =>
      super.copyWith((message) => updates(message as ListRuntimeChangesRequest))
          as ListRuntimeChangesRequest;

  $pb.BuilderInfo get info_ => _i;

  @$core.pragma('dart2js:noInline')
  static ListRuntimeChangesRequest create() => ListRuntimeChangesRequest._();
  ListRuntimeChangesRequest createEmptyInstance() => create();
  static $pb.PbList<ListRuntimeChangesRequest> createRepeated() =>
      $pb.PbList<ListRuntimeChangesRequest>();
  @$core.pragma('dart2js:noInline')
  static ListRuntimeChangesRequest getDefault() => _defaultInstance ??=
      $pb.GeneratedMessage.$_defaultFor<ListRuntimeChangesRequest>(create);
  static ListRuntimeChangesRequest? _defaultInstance;

  ListRuntimeChangesRequest_Page whichPage() =>
      _ListRuntimeChangesRequest_PageByTag[$_whichOneof(0)]!;
  void clearPage() => $_clearField($_whichOneof(0));

  @$pb.TagNumber(1)
  ListRuntimeChangesStart get start => $_getN(0);
  @$pb.TagNumber(1)
  set start(ListRuntimeChangesStart v) {
    $_setField(1, v);
  }

  @$pb.TagNumber(1)
  $core.bool hasStart() => $_has(0);
  @$pb.TagNumber(1)
  void clearStart() => $_clearField(1);
  @$pb.TagNumber(1)
  ListRuntimeChangesStart ensureStart() => $_ensure(0);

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
}

class ListRuntimeChangesResponse extends $pb.GeneratedMessage {
  factory ListRuntimeChangesResponse({
    $core.String? profileId,
    $core.Iterable<$1.RuntimeChange>? changes,
    $core.int? sourceTotal,
    $core.String? nextPageToken,
    $0.StateVersion? stateVersion,
    $core.String? snapshotId,
    $fixnum.Int64? snapshotUnixMs,
    $core.bool? sourceRetentionSaturated,
  }) {
    final $result = create();
    if (profileId != null) {
      $result.profileId = profileId;
    }
    if (changes != null) {
      $result.changes.addAll(changes);
    }
    if (sourceTotal != null) {
      $result.sourceTotal = sourceTotal;
    }
    if (nextPageToken != null) {
      $result.nextPageToken = nextPageToken;
    }
    if (stateVersion != null) {
      $result.stateVersion = stateVersion;
    }
    if (snapshotId != null) {
      $result.snapshotId = snapshotId;
    }
    if (snapshotUnixMs != null) {
      $result.snapshotUnixMs = snapshotUnixMs;
    }
    if (sourceRetentionSaturated != null) {
      $result.sourceRetentionSaturated = sourceRetentionSaturated;
    }
    return $result;
  }
  ListRuntimeChangesResponse._() : super();
  factory ListRuntimeChangesResponse.fromBuffer($core.List<$core.int> i,
          [$pb.ExtensionRegistry r = $pb.ExtensionRegistry.EMPTY]) =>
      create()..mergeFromBuffer(i, r);
  factory ListRuntimeChangesResponse.fromJson($core.String i,
          [$pb.ExtensionRegistry r = $pb.ExtensionRegistry.EMPTY]) =>
      create()..mergeFromJson(i, r);

  static final $pb.BuilderInfo _i = $pb.BuilderInfo(
      _omitMessageNames ? '' : 'ListRuntimeChangesResponse',
      package: const $pb.PackageName(_omitMessageNames ? '' : 'netpilot.v1'),
      createEmptyInstance: create)
    ..aOS(1, _omitFieldNames ? '' : 'profileId')
    ..pc<$1.RuntimeChange>(
        2, _omitFieldNames ? '' : 'changes', $pb.PbFieldType.PM,
        subBuilder: $1.RuntimeChange.create)
    ..a<$core.int>(3, _omitFieldNames ? '' : 'sourceTotal', $pb.PbFieldType.OU3)
    ..aOS(4, _omitFieldNames ? '' : 'nextPageToken')
    ..aOM<$0.StateVersion>(5, _omitFieldNames ? '' : 'stateVersion',
        subBuilder: $0.StateVersion.create)
    ..aOS(6, _omitFieldNames ? '' : 'snapshotId')
    ..aInt64(7, _omitFieldNames ? '' : 'snapshotUnixMs')
    ..aOB(8, _omitFieldNames ? '' : 'sourceRetentionSaturated')
    ..hasRequiredFields = false;

  @$core.Deprecated('Using this can add significant overhead to your binary. '
      'Use [GeneratedMessageGenericExtensions.deepCopy] instead. '
      'Will be removed in next major version')
  ListRuntimeChangesResponse clone() =>
      ListRuntimeChangesResponse()..mergeFromMessage(this);
  @$core.Deprecated('Using this can add significant overhead to your binary. '
      'Use [GeneratedMessageGenericExtensions.rebuild] instead. '
      'Will be removed in next major version')
  ListRuntimeChangesResponse copyWith(
          void Function(ListRuntimeChangesResponse) updates) =>
      super.copyWith(
              (message) => updates(message as ListRuntimeChangesResponse))
          as ListRuntimeChangesResponse;

  $pb.BuilderInfo get info_ => _i;

  @$core.pragma('dart2js:noInline')
  static ListRuntimeChangesResponse create() => ListRuntimeChangesResponse._();
  ListRuntimeChangesResponse createEmptyInstance() => create();
  static $pb.PbList<ListRuntimeChangesResponse> createRepeated() =>
      $pb.PbList<ListRuntimeChangesResponse>();
  @$core.pragma('dart2js:noInline')
  static ListRuntimeChangesResponse getDefault() => _defaultInstance ??=
      $pb.GeneratedMessage.$_defaultFor<ListRuntimeChangesResponse>(create);
  static ListRuntimeChangesResponse? _defaultInstance;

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
  $pb.PbList<$1.RuntimeChange> get changes => $_getList(1);

  @$pb.TagNumber(3)
  $core.int get sourceTotal => $_getIZ(2);
  @$pb.TagNumber(3)
  set sourceTotal($core.int v) {
    $_setUnsignedInt32(2, v);
  }

  @$pb.TagNumber(3)
  $core.bool hasSourceTotal() => $_has(2);
  @$pb.TagNumber(3)
  void clearSourceTotal() => $_clearField(3);

  @$pb.TagNumber(4)
  $core.String get nextPageToken => $_getSZ(3);
  @$pb.TagNumber(4)
  set nextPageToken($core.String v) {
    $_setString(3, v);
  }

  @$pb.TagNumber(4)
  $core.bool hasNextPageToken() => $_has(3);
  @$pb.TagNumber(4)
  void clearNextPageToken() => $_clearField(4);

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

  @$pb.TagNumber(6)
  $core.String get snapshotId => $_getSZ(5);
  @$pb.TagNumber(6)
  set snapshotId($core.String v) {
    $_setString(5, v);
  }

  @$pb.TagNumber(6)
  $core.bool hasSnapshotId() => $_has(5);
  @$pb.TagNumber(6)
  void clearSnapshotId() => $_clearField(6);

  @$pb.TagNumber(7)
  $fixnum.Int64 get snapshotUnixMs => $_getI64(6);
  @$pb.TagNumber(7)
  set snapshotUnixMs($fixnum.Int64 v) {
    $_setInt64(6, v);
  }

  @$pb.TagNumber(7)
  $core.bool hasSnapshotUnixMs() => $_has(6);
  @$pb.TagNumber(7)
  void clearSnapshotUnixMs() => $_clearField(7);

  @$pb.TagNumber(8)
  $core.bool get sourceRetentionSaturated => $_getBF(7);
  @$pb.TagNumber(8)
  set sourceRetentionSaturated($core.bool v) {
    $_setBool(7, v);
  }

  @$pb.TagNumber(8)
  $core.bool hasSourceRetentionSaturated() => $_has(7);
  @$pb.TagNumber(8)
  void clearSourceRetentionSaturated() => $_clearField(8);
}

/// Deprecated AR0 shape. OP123 no longer accepts Host-projected policy fields;
/// Core reads the exact authoritative snapshot named by RuntimePathPlanningContext.
class RuntimePathPlanningSnapshot extends $pb.GeneratedMessage {
  factory RuntimePathPlanningSnapshot({
    $core.String? profileId,
    $0.StateVersion? stateVersion,
    $1.RuntimePolicy? runtimePolicy,
    $core.Iterable<$1.PathRef>? availablePaths,
    $core.Iterable<$1.RuleOverlay>? ruleOverlays,
  }) {
    final $result = create();
    if (profileId != null) {
      $result.profileId = profileId;
    }
    if (stateVersion != null) {
      $result.stateVersion = stateVersion;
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
    return $result;
  }
  RuntimePathPlanningSnapshot._() : super();
  factory RuntimePathPlanningSnapshot.fromBuffer($core.List<$core.int> i,
          [$pb.ExtensionRegistry r = $pb.ExtensionRegistry.EMPTY]) =>
      create()..mergeFromBuffer(i, r);
  factory RuntimePathPlanningSnapshot.fromJson($core.String i,
          [$pb.ExtensionRegistry r = $pb.ExtensionRegistry.EMPTY]) =>
      create()..mergeFromJson(i, r);

  static final $pb.BuilderInfo _i = $pb.BuilderInfo(
      _omitMessageNames ? '' : 'RuntimePathPlanningSnapshot',
      package: const $pb.PackageName(_omitMessageNames ? '' : 'netpilot.v1'),
      createEmptyInstance: create)
    ..aOS(1, _omitFieldNames ? '' : 'profileId')
    ..aOM<$0.StateVersion>(2, _omitFieldNames ? '' : 'stateVersion',
        subBuilder: $0.StateVersion.create)
    ..aOM<$1.RuntimePolicy>(3, _omitFieldNames ? '' : 'runtimePolicy',
        subBuilder: $1.RuntimePolicy.create)
    ..pc<$1.PathRef>(
        4, _omitFieldNames ? '' : 'availablePaths', $pb.PbFieldType.PM,
        subBuilder: $1.PathRef.create)
    ..pc<$1.RuleOverlay>(
        5, _omitFieldNames ? '' : 'ruleOverlays', $pb.PbFieldType.PM,
        subBuilder: $1.RuleOverlay.create)
    ..hasRequiredFields = false;

  @$core.Deprecated('Using this can add significant overhead to your binary. '
      'Use [GeneratedMessageGenericExtensions.deepCopy] instead. '
      'Will be removed in next major version')
  RuntimePathPlanningSnapshot clone() =>
      RuntimePathPlanningSnapshot()..mergeFromMessage(this);
  @$core.Deprecated('Using this can add significant overhead to your binary. '
      'Use [GeneratedMessageGenericExtensions.rebuild] instead. '
      'Will be removed in next major version')
  RuntimePathPlanningSnapshot copyWith(
          void Function(RuntimePathPlanningSnapshot) updates) =>
      super.copyWith(
              (message) => updates(message as RuntimePathPlanningSnapshot))
          as RuntimePathPlanningSnapshot;

  $pb.BuilderInfo get info_ => _i;

  @$core.pragma('dart2js:noInline')
  static RuntimePathPlanningSnapshot create() =>
      RuntimePathPlanningSnapshot._();
  RuntimePathPlanningSnapshot createEmptyInstance() => create();
  static $pb.PbList<RuntimePathPlanningSnapshot> createRepeated() =>
      $pb.PbList<RuntimePathPlanningSnapshot>();
  @$core.pragma('dart2js:noInline')
  static RuntimePathPlanningSnapshot getDefault() => _defaultInstance ??=
      $pb.GeneratedMessage.$_defaultFor<RuntimePathPlanningSnapshot>(create);
  static RuntimePathPlanningSnapshot? _defaultInstance;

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
  $0.StateVersion get stateVersion => $_getN(1);
  @$pb.TagNumber(2)
  set stateVersion($0.StateVersion v) {
    $_setField(2, v);
  }

  @$pb.TagNumber(2)
  $core.bool hasStateVersion() => $_has(1);
  @$pb.TagNumber(2)
  void clearStateVersion() => $_clearField(2);
  @$pb.TagNumber(2)
  $0.StateVersion ensureStateVersion() => $_ensure(1);

  @$pb.TagNumber(3)
  $1.RuntimePolicy get runtimePolicy => $_getN(2);
  @$pb.TagNumber(3)
  set runtimePolicy($1.RuntimePolicy v) {
    $_setField(3, v);
  }

  @$pb.TagNumber(3)
  $core.bool hasRuntimePolicy() => $_has(2);
  @$pb.TagNumber(3)
  void clearRuntimePolicy() => $_clearField(3);
  @$pb.TagNumber(3)
  $1.RuntimePolicy ensureRuntimePolicy() => $_ensure(2);

  @$pb.TagNumber(4)
  $pb.PbList<$1.PathRef> get availablePaths => $_getList(3);

  @$pb.TagNumber(5)
  $pb.PbList<$1.RuleOverlay> get ruleOverlays => $_getList(4);
}

class RuntimePathPlanningContext extends $pb.GeneratedMessage {
  factory RuntimePathPlanningContext({
    $core.String? profileId,
    $0.StateVersion? expectedStateVersion,
    RuntimeNetworkContextSnapshot? networkContext,
  }) {
    final $result = create();
    if (profileId != null) {
      $result.profileId = profileId;
    }
    if (expectedStateVersion != null) {
      $result.expectedStateVersion = expectedStateVersion;
    }
    if (networkContext != null) {
      $result.networkContext = networkContext;
    }
    return $result;
  }
  RuntimePathPlanningContext._() : super();
  factory RuntimePathPlanningContext.fromBuffer($core.List<$core.int> i,
          [$pb.ExtensionRegistry r = $pb.ExtensionRegistry.EMPTY]) =>
      create()..mergeFromBuffer(i, r);
  factory RuntimePathPlanningContext.fromJson($core.String i,
          [$pb.ExtensionRegistry r = $pb.ExtensionRegistry.EMPTY]) =>
      create()..mergeFromJson(i, r);

  static final $pb.BuilderInfo _i = $pb.BuilderInfo(
      _omitMessageNames ? '' : 'RuntimePathPlanningContext',
      package: const $pb.PackageName(_omitMessageNames ? '' : 'netpilot.v1'),
      createEmptyInstance: create)
    ..aOS(1, _omitFieldNames ? '' : 'profileId')
    ..aOM<$0.StateVersion>(2, _omitFieldNames ? '' : 'expectedStateVersion',
        subBuilder: $0.StateVersion.create)
    ..aOM<RuntimeNetworkContextSnapshot>(
        3, _omitFieldNames ? '' : 'networkContext',
        subBuilder: RuntimeNetworkContextSnapshot.create)
    ..hasRequiredFields = false;

  @$core.Deprecated('Using this can add significant overhead to your binary. '
      'Use [GeneratedMessageGenericExtensions.deepCopy] instead. '
      'Will be removed in next major version')
  RuntimePathPlanningContext clone() =>
      RuntimePathPlanningContext()..mergeFromMessage(this);
  @$core.Deprecated('Using this can add significant overhead to your binary. '
      'Use [GeneratedMessageGenericExtensions.rebuild] instead. '
      'Will be removed in next major version')
  RuntimePathPlanningContext copyWith(
          void Function(RuntimePathPlanningContext) updates) =>
      super.copyWith(
              (message) => updates(message as RuntimePathPlanningContext))
          as RuntimePathPlanningContext;

  $pb.BuilderInfo get info_ => _i;

  @$core.pragma('dart2js:noInline')
  static RuntimePathPlanningContext create() => RuntimePathPlanningContext._();
  RuntimePathPlanningContext createEmptyInstance() => create();
  static $pb.PbList<RuntimePathPlanningContext> createRepeated() =>
      $pb.PbList<RuntimePathPlanningContext>();
  @$core.pragma('dart2js:noInline')
  static RuntimePathPlanningContext getDefault() => _defaultInstance ??=
      $pb.GeneratedMessage.$_defaultFor<RuntimePathPlanningContext>(create);
  static RuntimePathPlanningContext? _defaultInstance;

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
  $0.StateVersion get expectedStateVersion => $_getN(1);
  @$pb.TagNumber(2)
  set expectedStateVersion($0.StateVersion v) {
    $_setField(2, v);
  }

  @$pb.TagNumber(2)
  $core.bool hasExpectedStateVersion() => $_has(1);
  @$pb.TagNumber(2)
  void clearExpectedStateVersion() => $_clearField(2);
  @$pb.TagNumber(2)
  $0.StateVersion ensureExpectedStateVersion() => $_ensure(1);

  @$pb.TagNumber(3)
  RuntimeNetworkContextSnapshot get networkContext => $_getN(2);
  @$pb.TagNumber(3)
  set networkContext(RuntimeNetworkContextSnapshot v) {
    $_setField(3, v);
  }

  @$pb.TagNumber(3)
  $core.bool hasNetworkContext() => $_has(2);
  @$pb.TagNumber(3)
  void clearNetworkContext() => $_clearField(3);
  @$pb.TagNumber(3)
  RuntimeNetworkContextSnapshot ensureNetworkContext() => $_ensure(2);
}

/// Contains no Android Network handle, SSID/BSSID, carrier identity, interface
/// name, or DNS address. Core derives the opaque context identity.
class RuntimeNetworkContextSnapshot extends $pb.GeneratedMessage {
  factory RuntimeNetworkContextSnapshot({
    $fixnum.Int64? androidNetworkGeneration,
    $fixnum.Int64? revision,
    RuntimeNetworkTransport? transport,
    $core.bool? metered,
    $core.bool? ipv4Available,
    $core.bool? ipv6Available,
    $fixnum.Int64? dnsEpoch,
    $fixnum.Int64? routeEpoch,
  }) {
    final $result = create();
    if (androidNetworkGeneration != null) {
      $result.androidNetworkGeneration = androidNetworkGeneration;
    }
    if (revision != null) {
      $result.revision = revision;
    }
    if (transport != null) {
      $result.transport = transport;
    }
    if (metered != null) {
      $result.metered = metered;
    }
    if (ipv4Available != null) {
      $result.ipv4Available = ipv4Available;
    }
    if (ipv6Available != null) {
      $result.ipv6Available = ipv6Available;
    }
    if (dnsEpoch != null) {
      $result.dnsEpoch = dnsEpoch;
    }
    if (routeEpoch != null) {
      $result.routeEpoch = routeEpoch;
    }
    return $result;
  }
  RuntimeNetworkContextSnapshot._() : super();
  factory RuntimeNetworkContextSnapshot.fromBuffer($core.List<$core.int> i,
          [$pb.ExtensionRegistry r = $pb.ExtensionRegistry.EMPTY]) =>
      create()..mergeFromBuffer(i, r);
  factory RuntimeNetworkContextSnapshot.fromJson($core.String i,
          [$pb.ExtensionRegistry r = $pb.ExtensionRegistry.EMPTY]) =>
      create()..mergeFromJson(i, r);

  static final $pb.BuilderInfo _i = $pb.BuilderInfo(
      _omitMessageNames ? '' : 'RuntimeNetworkContextSnapshot',
      package: const $pb.PackageName(_omitMessageNames ? '' : 'netpilot.v1'),
      createEmptyInstance: create)
    ..a<$fixnum.Int64>(1, _omitFieldNames ? '' : 'androidNetworkGeneration',
        $pb.PbFieldType.OU6,
        defaultOrMaker: $fixnum.Int64.ZERO)
    ..a<$fixnum.Int64>(
        2, _omitFieldNames ? '' : 'revision', $pb.PbFieldType.OU6,
        defaultOrMaker: $fixnum.Int64.ZERO)
    ..e<RuntimeNetworkTransport>(
        3, _omitFieldNames ? '' : 'transport', $pb.PbFieldType.OE,
        defaultOrMaker:
            RuntimeNetworkTransport.RUNTIME_NETWORK_TRANSPORT_UNSPECIFIED,
        valueOf: RuntimeNetworkTransport.valueOf,
        enumValues: RuntimeNetworkTransport.values)
    ..aOB(4, _omitFieldNames ? '' : 'metered')
    ..aOB(5, _omitFieldNames ? '' : 'ipv4Available')
    ..aOB(6, _omitFieldNames ? '' : 'ipv6Available')
    ..a<$fixnum.Int64>(
        7, _omitFieldNames ? '' : 'dnsEpoch', $pb.PbFieldType.OU6,
        defaultOrMaker: $fixnum.Int64.ZERO)
    ..a<$fixnum.Int64>(
        8, _omitFieldNames ? '' : 'routeEpoch', $pb.PbFieldType.OU6,
        defaultOrMaker: $fixnum.Int64.ZERO)
    ..hasRequiredFields = false;

  @$core.Deprecated('Using this can add significant overhead to your binary. '
      'Use [GeneratedMessageGenericExtensions.deepCopy] instead. '
      'Will be removed in next major version')
  RuntimeNetworkContextSnapshot clone() =>
      RuntimeNetworkContextSnapshot()..mergeFromMessage(this);
  @$core.Deprecated('Using this can add significant overhead to your binary. '
      'Use [GeneratedMessageGenericExtensions.rebuild] instead. '
      'Will be removed in next major version')
  RuntimeNetworkContextSnapshot copyWith(
          void Function(RuntimeNetworkContextSnapshot) updates) =>
      super.copyWith(
              (message) => updates(message as RuntimeNetworkContextSnapshot))
          as RuntimeNetworkContextSnapshot;

  $pb.BuilderInfo get info_ => _i;

  @$core.pragma('dart2js:noInline')
  static RuntimeNetworkContextSnapshot create() =>
      RuntimeNetworkContextSnapshot._();
  RuntimeNetworkContextSnapshot createEmptyInstance() => create();
  static $pb.PbList<RuntimeNetworkContextSnapshot> createRepeated() =>
      $pb.PbList<RuntimeNetworkContextSnapshot>();
  @$core.pragma('dart2js:noInline')
  static RuntimeNetworkContextSnapshot getDefault() => _defaultInstance ??=
      $pb.GeneratedMessage.$_defaultFor<RuntimeNetworkContextSnapshot>(create);
  static RuntimeNetworkContextSnapshot? _defaultInstance;

  @$pb.TagNumber(1)
  $fixnum.Int64 get androidNetworkGeneration => $_getI64(0);
  @$pb.TagNumber(1)
  set androidNetworkGeneration($fixnum.Int64 v) {
    $_setInt64(0, v);
  }

  @$pb.TagNumber(1)
  $core.bool hasAndroidNetworkGeneration() => $_has(0);
  @$pb.TagNumber(1)
  void clearAndroidNetworkGeneration() => $_clearField(1);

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
  RuntimeNetworkTransport get transport => $_getN(2);
  @$pb.TagNumber(3)
  set transport(RuntimeNetworkTransport v) {
    $_setField(3, v);
  }

  @$pb.TagNumber(3)
  $core.bool hasTransport() => $_has(2);
  @$pb.TagNumber(3)
  void clearTransport() => $_clearField(3);

  @$pb.TagNumber(4)
  $core.bool get metered => $_getBF(3);
  @$pb.TagNumber(4)
  set metered($core.bool v) {
    $_setBool(3, v);
  }

  @$pb.TagNumber(4)
  $core.bool hasMetered() => $_has(3);
  @$pb.TagNumber(4)
  void clearMetered() => $_clearField(4);

  @$pb.TagNumber(5)
  $core.bool get ipv4Available => $_getBF(4);
  @$pb.TagNumber(5)
  set ipv4Available($core.bool v) {
    $_setBool(4, v);
  }

  @$pb.TagNumber(5)
  $core.bool hasIpv4Available() => $_has(4);
  @$pb.TagNumber(5)
  void clearIpv4Available() => $_clearField(5);

  @$pb.TagNumber(6)
  $core.bool get ipv6Available => $_getBF(5);
  @$pb.TagNumber(6)
  set ipv6Available($core.bool v) {
    $_setBool(5, v);
  }

  @$pb.TagNumber(6)
  $core.bool hasIpv6Available() => $_has(5);
  @$pb.TagNumber(6)
  void clearIpv6Available() => $_clearField(6);

  @$pb.TagNumber(7)
  $fixnum.Int64 get dnsEpoch => $_getI64(6);
  @$pb.TagNumber(7)
  set dnsEpoch($fixnum.Int64 v) {
    $_setInt64(6, v);
  }

  @$pb.TagNumber(7)
  $core.bool hasDnsEpoch() => $_has(6);
  @$pb.TagNumber(7)
  void clearDnsEpoch() => $_clearField(7);

  @$pb.TagNumber(8)
  $fixnum.Int64 get routeEpoch => $_getI64(7);
  @$pb.TagNumber(8)
  set routeEpoch($fixnum.Int64 v) {
    $_setInt64(7, v);
  }

  @$pb.TagNumber(8)
  $core.bool hasRouteEpoch() => $_has(7);
  @$pb.TagNumber(8)
  void clearRouteEpoch() => $_clearField(8);
}

class PlanRuntimePathsRequest extends $pb.GeneratedMessage {
  factory PlanRuntimePathsRequest({
    @$core.Deprecated('This field is deprecated.')
    RuntimePathPlanningSnapshot? snapshot,
    $core.String? host,
    RuntimePathPlanningContext? context,
  }) {
    final $result = create();
    if (snapshot != null) {
      // ignore: deprecated_member_use_from_same_package
      $result.snapshot = snapshot;
    }
    if (host != null) {
      $result.host = host;
    }
    if (context != null) {
      $result.context = context;
    }
    return $result;
  }
  PlanRuntimePathsRequest._() : super();
  factory PlanRuntimePathsRequest.fromBuffer($core.List<$core.int> i,
          [$pb.ExtensionRegistry r = $pb.ExtensionRegistry.EMPTY]) =>
      create()..mergeFromBuffer(i, r);
  factory PlanRuntimePathsRequest.fromJson($core.String i,
          [$pb.ExtensionRegistry r = $pb.ExtensionRegistry.EMPTY]) =>
      create()..mergeFromJson(i, r);

  static final $pb.BuilderInfo _i = $pb.BuilderInfo(
      _omitMessageNames ? '' : 'PlanRuntimePathsRequest',
      package: const $pb.PackageName(_omitMessageNames ? '' : 'netpilot.v1'),
      createEmptyInstance: create)
    ..aOM<RuntimePathPlanningSnapshot>(1, _omitFieldNames ? '' : 'snapshot',
        subBuilder: RuntimePathPlanningSnapshot.create)
    ..aOS(2, _omitFieldNames ? '' : 'host')
    ..aOM<RuntimePathPlanningContext>(3, _omitFieldNames ? '' : 'context',
        subBuilder: RuntimePathPlanningContext.create)
    ..hasRequiredFields = false;

  @$core.Deprecated('Using this can add significant overhead to your binary. '
      'Use [GeneratedMessageGenericExtensions.deepCopy] instead. '
      'Will be removed in next major version')
  PlanRuntimePathsRequest clone() =>
      PlanRuntimePathsRequest()..mergeFromMessage(this);
  @$core.Deprecated('Using this can add significant overhead to your binary. '
      'Use [GeneratedMessageGenericExtensions.rebuild] instead. '
      'Will be removed in next major version')
  PlanRuntimePathsRequest copyWith(
          void Function(PlanRuntimePathsRequest) updates) =>
      super.copyWith((message) => updates(message as PlanRuntimePathsRequest))
          as PlanRuntimePathsRequest;

  $pb.BuilderInfo get info_ => _i;

  @$core.pragma('dart2js:noInline')
  static PlanRuntimePathsRequest create() => PlanRuntimePathsRequest._();
  PlanRuntimePathsRequest createEmptyInstance() => create();
  static $pb.PbList<PlanRuntimePathsRequest> createRepeated() =>
      $pb.PbList<PlanRuntimePathsRequest>();
  @$core.pragma('dart2js:noInline')
  static PlanRuntimePathsRequest getDefault() => _defaultInstance ??=
      $pb.GeneratedMessage.$_defaultFor<PlanRuntimePathsRequest>(create);
  static PlanRuntimePathsRequest? _defaultInstance;

  @$core.Deprecated('This field is deprecated.')
  @$pb.TagNumber(1)
  RuntimePathPlanningSnapshot get snapshot => $_getN(0);
  @$core.Deprecated('This field is deprecated.')
  @$pb.TagNumber(1)
  set snapshot(RuntimePathPlanningSnapshot v) {
    $_setField(1, v);
  }

  @$core.Deprecated('This field is deprecated.')
  @$pb.TagNumber(1)
  $core.bool hasSnapshot() => $_has(0);
  @$core.Deprecated('This field is deprecated.')
  @$pb.TagNumber(1)
  void clearSnapshot() => $_clearField(1);
  @$core.Deprecated('This field is deprecated.')
  @$pb.TagNumber(1)
  RuntimePathPlanningSnapshot ensureSnapshot() => $_ensure(0);

  @$pb.TagNumber(2)
  $core.String get host => $_getSZ(1);
  @$pb.TagNumber(2)
  set host($core.String v) {
    $_setString(1, v);
  }

  @$pb.TagNumber(2)
  $core.bool hasHost() => $_has(1);
  @$pb.TagNumber(2)
  void clearHost() => $_clearField(2);

  @$pb.TagNumber(3)
  RuntimePathPlanningContext get context => $_getN(2);
  @$pb.TagNumber(3)
  set context(RuntimePathPlanningContext v) {
    $_setField(3, v);
  }

  @$pb.TagNumber(3)
  $core.bool hasContext() => $_has(2);
  @$pb.TagNumber(3)
  void clearContext() => $_clearField(3);
  @$pb.TagNumber(3)
  RuntimePathPlanningContext ensureContext() => $_ensure(2);
}

class RuntimePathMatchKey extends $pb.GeneratedMessage {
  factory RuntimePathMatchKey({
    $1.RuntimeMatchKind? kind,
    $core.String? value,
  }) {
    final $result = create();
    if (kind != null) {
      $result.kind = kind;
    }
    if (value != null) {
      $result.value = value;
    }
    return $result;
  }
  RuntimePathMatchKey._() : super();
  factory RuntimePathMatchKey.fromBuffer($core.List<$core.int> i,
          [$pb.ExtensionRegistry r = $pb.ExtensionRegistry.EMPTY]) =>
      create()..mergeFromBuffer(i, r);
  factory RuntimePathMatchKey.fromJson($core.String i,
          [$pb.ExtensionRegistry r = $pb.ExtensionRegistry.EMPTY]) =>
      create()..mergeFromJson(i, r);

  static final $pb.BuilderInfo _i = $pb.BuilderInfo(
      _omitMessageNames ? '' : 'RuntimePathMatchKey',
      package: const $pb.PackageName(_omitMessageNames ? '' : 'netpilot.v1'),
      createEmptyInstance: create)
    ..e<$1.RuntimeMatchKind>(
        1, _omitFieldNames ? '' : 'kind', $pb.PbFieldType.OE,
        defaultOrMaker: $1.RuntimeMatchKind.RUNTIME_MATCH_KIND_UNSPECIFIED,
        valueOf: $1.RuntimeMatchKind.valueOf,
        enumValues: $1.RuntimeMatchKind.values)
    ..aOS(2, _omitFieldNames ? '' : 'value')
    ..hasRequiredFields = false;

  @$core.Deprecated('Using this can add significant overhead to your binary. '
      'Use [GeneratedMessageGenericExtensions.deepCopy] instead. '
      'Will be removed in next major version')
  RuntimePathMatchKey clone() => RuntimePathMatchKey()..mergeFromMessage(this);
  @$core.Deprecated('Using this can add significant overhead to your binary. '
      'Use [GeneratedMessageGenericExtensions.rebuild] instead. '
      'Will be removed in next major version')
  RuntimePathMatchKey copyWith(void Function(RuntimePathMatchKey) updates) =>
      super.copyWith((message) => updates(message as RuntimePathMatchKey))
          as RuntimePathMatchKey;

  $pb.BuilderInfo get info_ => _i;

  @$core.pragma('dart2js:noInline')
  static RuntimePathMatchKey create() => RuntimePathMatchKey._();
  RuntimePathMatchKey createEmptyInstance() => create();
  static $pb.PbList<RuntimePathMatchKey> createRepeated() =>
      $pb.PbList<RuntimePathMatchKey>();
  @$core.pragma('dart2js:noInline')
  static RuntimePathMatchKey getDefault() => _defaultInstance ??=
      $pb.GeneratedMessage.$_defaultFor<RuntimePathMatchKey>(create);
  static RuntimePathMatchKey? _defaultInstance;

  @$pb.TagNumber(1)
  $1.RuntimeMatchKind get kind => $_getN(0);
  @$pb.TagNumber(1)
  set kind($1.RuntimeMatchKind v) {
    $_setField(1, v);
  }

  @$pb.TagNumber(1)
  $core.bool hasKind() => $_has(0);
  @$pb.TagNumber(1)
  void clearKind() => $_clearField(1);

  @$pb.TagNumber(2)
  $core.String get value => $_getSZ(1);
  @$pb.TagNumber(2)
  set value($core.String v) {
    $_setString(1, v);
  }

  @$pb.TagNumber(2)
  $core.bool hasValue() => $_has(1);
  @$pb.TagNumber(2)
  void clearValue() => $_clearField(2);
}

class RuntimeProbePolicySnapshot extends $pb.GeneratedMessage {
  factory RuntimeProbePolicySnapshot({
    $core.bool? enabled,
    $1.RuntimeLogLevel? logLevel,
    $core.int? suspectThreshold,
    $core.int? probeTimeoutMs,
    $core.String? probeExpected,
  }) {
    final $result = create();
    if (enabled != null) {
      $result.enabled = enabled;
    }
    if (logLevel != null) {
      $result.logLevel = logLevel;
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
    return $result;
  }
  RuntimeProbePolicySnapshot._() : super();
  factory RuntimeProbePolicySnapshot.fromBuffer($core.List<$core.int> i,
          [$pb.ExtensionRegistry r = $pb.ExtensionRegistry.EMPTY]) =>
      create()..mergeFromBuffer(i, r);
  factory RuntimeProbePolicySnapshot.fromJson($core.String i,
          [$pb.ExtensionRegistry r = $pb.ExtensionRegistry.EMPTY]) =>
      create()..mergeFromJson(i, r);

  static final $pb.BuilderInfo _i = $pb.BuilderInfo(
      _omitMessageNames ? '' : 'RuntimeProbePolicySnapshot',
      package: const $pb.PackageName(_omitMessageNames ? '' : 'netpilot.v1'),
      createEmptyInstance: create)
    ..aOB(1, _omitFieldNames ? '' : 'enabled')
    ..e<$1.RuntimeLogLevel>(
        2, _omitFieldNames ? '' : 'logLevel', $pb.PbFieldType.OE,
        defaultOrMaker: $1.RuntimeLogLevel.RUNTIME_LOG_LEVEL_UNSPECIFIED,
        valueOf: $1.RuntimeLogLevel.valueOf,
        enumValues: $1.RuntimeLogLevel.values)
    ..a<$core.int>(
        3, _omitFieldNames ? '' : 'suspectThreshold', $pb.PbFieldType.OU3)
    ..a<$core.int>(
        4, _omitFieldNames ? '' : 'probeTimeoutMs', $pb.PbFieldType.OU3)
    ..aOS(5, _omitFieldNames ? '' : 'probeExpected')
    ..hasRequiredFields = false;

  @$core.Deprecated('Using this can add significant overhead to your binary. '
      'Use [GeneratedMessageGenericExtensions.deepCopy] instead. '
      'Will be removed in next major version')
  RuntimeProbePolicySnapshot clone() =>
      RuntimeProbePolicySnapshot()..mergeFromMessage(this);
  @$core.Deprecated('Using this can add significant overhead to your binary. '
      'Use [GeneratedMessageGenericExtensions.rebuild] instead. '
      'Will be removed in next major version')
  RuntimeProbePolicySnapshot copyWith(
          void Function(RuntimeProbePolicySnapshot) updates) =>
      super.copyWith(
              (message) => updates(message as RuntimeProbePolicySnapshot))
          as RuntimeProbePolicySnapshot;

  $pb.BuilderInfo get info_ => _i;

  @$core.pragma('dart2js:noInline')
  static RuntimeProbePolicySnapshot create() => RuntimeProbePolicySnapshot._();
  RuntimeProbePolicySnapshot createEmptyInstance() => create();
  static $pb.PbList<RuntimeProbePolicySnapshot> createRepeated() =>
      $pb.PbList<RuntimeProbePolicySnapshot>();
  @$core.pragma('dart2js:noInline')
  static RuntimeProbePolicySnapshot getDefault() => _defaultInstance ??=
      $pb.GeneratedMessage.$_defaultFor<RuntimeProbePolicySnapshot>(create);
  static RuntimeProbePolicySnapshot? _defaultInstance;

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
  $1.RuntimeLogLevel get logLevel => $_getN(1);
  @$pb.TagNumber(2)
  set logLevel($1.RuntimeLogLevel v) {
    $_setField(2, v);
  }

  @$pb.TagNumber(2)
  $core.bool hasLogLevel() => $_has(1);
  @$pb.TagNumber(2)
  void clearLogLevel() => $_clearField(2);

  @$pb.TagNumber(3)
  $core.int get suspectThreshold => $_getIZ(2);
  @$pb.TagNumber(3)
  set suspectThreshold($core.int v) {
    $_setUnsignedInt32(2, v);
  }

  @$pb.TagNumber(3)
  $core.bool hasSuspectThreshold() => $_has(2);
  @$pb.TagNumber(3)
  void clearSuspectThreshold() => $_clearField(3);

  @$pb.TagNumber(4)
  $core.int get probeTimeoutMs => $_getIZ(3);
  @$pb.TagNumber(4)
  set probeTimeoutMs($core.int v) {
    $_setUnsignedInt32(3, v);
  }

  @$pb.TagNumber(4)
  $core.bool hasProbeTimeoutMs() => $_has(3);
  @$pb.TagNumber(4)
  void clearProbeTimeoutMs() => $_clearField(4);

  @$pb.TagNumber(5)
  $core.String get probeExpected => $_getSZ(4);
  @$pb.TagNumber(5)
  set probeExpected($core.String v) {
    $_setString(4, v);
  }

  @$pb.TagNumber(5)
  $core.bool hasProbeExpected() => $_has(4);
  @$pb.TagNumber(5)
  void clearProbeExpected() => $_clearField(5);
}

class PlanRuntimePathsResponse extends $pb.GeneratedMessage {
  factory PlanRuntimePathsResponse({
    $core.String? profileId,
    $0.StateVersion? sourceStateVersion,
    $core.Iterable<$1.PathRef>? paths,
    RuntimePathPlanSource? source,
    RuntimePathMatchKey? matchKey,
    RuntimeProbePolicySnapshot? probePolicy,
    $1.PathRef? primary,
    $1.PathRef? secondary,
    $core.int? hedgeDelayMs,
    $core.int? confidenceBps,
    RoutePlanReasonCode? reasonCode,
    $fixnum.Int64? validUntilUnixMs,
    $fixnum.Int64? routePlanGeneration,
    $fixnum.Int64? graphGeneration,
    $core.String? graphSha256,
    $core.String? policySha256,
    $core.int? eligibleCandidateCount,
    $core.String? networkContextId,
  }) {
    final $result = create();
    if (profileId != null) {
      $result.profileId = profileId;
    }
    if (sourceStateVersion != null) {
      $result.sourceStateVersion = sourceStateVersion;
    }
    if (paths != null) {
      $result.paths.addAll(paths);
    }
    if (source != null) {
      $result.source = source;
    }
    if (matchKey != null) {
      $result.matchKey = matchKey;
    }
    if (probePolicy != null) {
      $result.probePolicy = probePolicy;
    }
    if (primary != null) {
      $result.primary = primary;
    }
    if (secondary != null) {
      $result.secondary = secondary;
    }
    if (hedgeDelayMs != null) {
      $result.hedgeDelayMs = hedgeDelayMs;
    }
    if (confidenceBps != null) {
      $result.confidenceBps = confidenceBps;
    }
    if (reasonCode != null) {
      $result.reasonCode = reasonCode;
    }
    if (validUntilUnixMs != null) {
      $result.validUntilUnixMs = validUntilUnixMs;
    }
    if (routePlanGeneration != null) {
      $result.routePlanGeneration = routePlanGeneration;
    }
    if (graphGeneration != null) {
      $result.graphGeneration = graphGeneration;
    }
    if (graphSha256 != null) {
      $result.graphSha256 = graphSha256;
    }
    if (policySha256 != null) {
      $result.policySha256 = policySha256;
    }
    if (eligibleCandidateCount != null) {
      $result.eligibleCandidateCount = eligibleCandidateCount;
    }
    if (networkContextId != null) {
      $result.networkContextId = networkContextId;
    }
    return $result;
  }
  PlanRuntimePathsResponse._() : super();
  factory PlanRuntimePathsResponse.fromBuffer($core.List<$core.int> i,
          [$pb.ExtensionRegistry r = $pb.ExtensionRegistry.EMPTY]) =>
      create()..mergeFromBuffer(i, r);
  factory PlanRuntimePathsResponse.fromJson($core.String i,
          [$pb.ExtensionRegistry r = $pb.ExtensionRegistry.EMPTY]) =>
      create()..mergeFromJson(i, r);

  static final $pb.BuilderInfo _i = $pb.BuilderInfo(
      _omitMessageNames ? '' : 'PlanRuntimePathsResponse',
      package: const $pb.PackageName(_omitMessageNames ? '' : 'netpilot.v1'),
      createEmptyInstance: create)
    ..aOS(1, _omitFieldNames ? '' : 'profileId')
    ..aOM<$0.StateVersion>(2, _omitFieldNames ? '' : 'sourceStateVersion',
        subBuilder: $0.StateVersion.create)
    ..pc<$1.PathRef>(3, _omitFieldNames ? '' : 'paths', $pb.PbFieldType.PM,
        subBuilder: $1.PathRef.create)
    ..e<RuntimePathPlanSource>(
        4, _omitFieldNames ? '' : 'source', $pb.PbFieldType.OE,
        defaultOrMaker:
            RuntimePathPlanSource.RUNTIME_PATH_PLAN_SOURCE_UNSPECIFIED,
        valueOf: RuntimePathPlanSource.valueOf,
        enumValues: RuntimePathPlanSource.values)
    ..aOM<RuntimePathMatchKey>(5, _omitFieldNames ? '' : 'matchKey',
        subBuilder: RuntimePathMatchKey.create)
    ..aOM<RuntimeProbePolicySnapshot>(6, _omitFieldNames ? '' : 'probePolicy',
        subBuilder: RuntimeProbePolicySnapshot.create)
    ..aOM<$1.PathRef>(7, _omitFieldNames ? '' : 'primary',
        subBuilder: $1.PathRef.create)
    ..aOM<$1.PathRef>(8, _omitFieldNames ? '' : 'secondary',
        subBuilder: $1.PathRef.create)
    ..a<$core.int>(
        9, _omitFieldNames ? '' : 'hedgeDelayMs', $pb.PbFieldType.OU3)
    ..a<$core.int>(
        10, _omitFieldNames ? '' : 'confidenceBps', $pb.PbFieldType.OU3)
    ..e<RoutePlanReasonCode>(
        11, _omitFieldNames ? '' : 'reasonCode', $pb.PbFieldType.OE,
        defaultOrMaker: RoutePlanReasonCode.ROUTE_PLAN_REASON_CODE_UNSPECIFIED,
        valueOf: RoutePlanReasonCode.valueOf,
        enumValues: RoutePlanReasonCode.values)
    ..aInt64(12, _omitFieldNames ? '' : 'validUntilUnixMs')
    ..a<$fixnum.Int64>(
        13, _omitFieldNames ? '' : 'routePlanGeneration', $pb.PbFieldType.OU6,
        defaultOrMaker: $fixnum.Int64.ZERO)
    ..a<$fixnum.Int64>(
        14, _omitFieldNames ? '' : 'graphGeneration', $pb.PbFieldType.OU6,
        defaultOrMaker: $fixnum.Int64.ZERO)
    ..aOS(15, _omitFieldNames ? '' : 'graphSha256')
    ..aOS(16, _omitFieldNames ? '' : 'policySha256')
    ..a<$core.int>(17, _omitFieldNames ? '' : 'eligibleCandidateCount',
        $pb.PbFieldType.OU3)
    ..aOS(18, _omitFieldNames ? '' : 'networkContextId')
    ..hasRequiredFields = false;

  @$core.Deprecated('Using this can add significant overhead to your binary. '
      'Use [GeneratedMessageGenericExtensions.deepCopy] instead. '
      'Will be removed in next major version')
  PlanRuntimePathsResponse clone() =>
      PlanRuntimePathsResponse()..mergeFromMessage(this);
  @$core.Deprecated('Using this can add significant overhead to your binary. '
      'Use [GeneratedMessageGenericExtensions.rebuild] instead. '
      'Will be removed in next major version')
  PlanRuntimePathsResponse copyWith(
          void Function(PlanRuntimePathsResponse) updates) =>
      super.copyWith((message) => updates(message as PlanRuntimePathsResponse))
          as PlanRuntimePathsResponse;

  $pb.BuilderInfo get info_ => _i;

  @$core.pragma('dart2js:noInline')
  static PlanRuntimePathsResponse create() => PlanRuntimePathsResponse._();
  PlanRuntimePathsResponse createEmptyInstance() => create();
  static $pb.PbList<PlanRuntimePathsResponse> createRepeated() =>
      $pb.PbList<PlanRuntimePathsResponse>();
  @$core.pragma('dart2js:noInline')
  static PlanRuntimePathsResponse getDefault() => _defaultInstance ??=
      $pb.GeneratedMessage.$_defaultFor<PlanRuntimePathsResponse>(create);
  static PlanRuntimePathsResponse? _defaultInstance;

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
  $pb.PbList<$1.PathRef> get paths => $_getList(2);

  @$pb.TagNumber(4)
  RuntimePathPlanSource get source => $_getN(3);
  @$pb.TagNumber(4)
  set source(RuntimePathPlanSource v) {
    $_setField(4, v);
  }

  @$pb.TagNumber(4)
  $core.bool hasSource() => $_has(3);
  @$pb.TagNumber(4)
  void clearSource() => $_clearField(4);

  @$pb.TagNumber(5)
  RuntimePathMatchKey get matchKey => $_getN(4);
  @$pb.TagNumber(5)
  set matchKey(RuntimePathMatchKey v) {
    $_setField(5, v);
  }

  @$pb.TagNumber(5)
  $core.bool hasMatchKey() => $_has(4);
  @$pb.TagNumber(5)
  void clearMatchKey() => $_clearField(5);
  @$pb.TagNumber(5)
  RuntimePathMatchKey ensureMatchKey() => $_ensure(4);

  @$pb.TagNumber(6)
  RuntimeProbePolicySnapshot get probePolicy => $_getN(5);
  @$pb.TagNumber(6)
  set probePolicy(RuntimeProbePolicySnapshot v) {
    $_setField(6, v);
  }

  @$pb.TagNumber(6)
  $core.bool hasProbePolicy() => $_has(5);
  @$pb.TagNumber(6)
  void clearProbePolicy() => $_clearField(6);
  @$pb.TagNumber(6)
  RuntimeProbePolicySnapshot ensureProbePolicy() => $_ensure(5);

  @$pb.TagNumber(7)
  $1.PathRef get primary => $_getN(6);
  @$pb.TagNumber(7)
  set primary($1.PathRef v) {
    $_setField(7, v);
  }

  @$pb.TagNumber(7)
  $core.bool hasPrimary() => $_has(6);
  @$pb.TagNumber(7)
  void clearPrimary() => $_clearField(7);
  @$pb.TagNumber(7)
  $1.PathRef ensurePrimary() => $_ensure(6);

  @$pb.TagNumber(8)
  $1.PathRef get secondary => $_getN(7);
  @$pb.TagNumber(8)
  set secondary($1.PathRef v) {
    $_setField(8, v);
  }

  @$pb.TagNumber(8)
  $core.bool hasSecondary() => $_has(7);
  @$pb.TagNumber(8)
  void clearSecondary() => $_clearField(8);
  @$pb.TagNumber(8)
  $1.PathRef ensureSecondary() => $_ensure(7);

  @$pb.TagNumber(9)
  $core.int get hedgeDelayMs => $_getIZ(8);
  @$pb.TagNumber(9)
  set hedgeDelayMs($core.int v) {
    $_setUnsignedInt32(8, v);
  }

  @$pb.TagNumber(9)
  $core.bool hasHedgeDelayMs() => $_has(8);
  @$pb.TagNumber(9)
  void clearHedgeDelayMs() => $_clearField(9);

  @$pb.TagNumber(10)
  $core.int get confidenceBps => $_getIZ(9);
  @$pb.TagNumber(10)
  set confidenceBps($core.int v) {
    $_setUnsignedInt32(9, v);
  }

  @$pb.TagNumber(10)
  $core.bool hasConfidenceBps() => $_has(9);
  @$pb.TagNumber(10)
  void clearConfidenceBps() => $_clearField(10);

  @$pb.TagNumber(11)
  RoutePlanReasonCode get reasonCode => $_getN(10);
  @$pb.TagNumber(11)
  set reasonCode(RoutePlanReasonCode v) {
    $_setField(11, v);
  }

  @$pb.TagNumber(11)
  $core.bool hasReasonCode() => $_has(10);
  @$pb.TagNumber(11)
  void clearReasonCode() => $_clearField(11);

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
  $fixnum.Int64 get routePlanGeneration => $_getI64(12);
  @$pb.TagNumber(13)
  set routePlanGeneration($fixnum.Int64 v) {
    $_setInt64(12, v);
  }

  @$pb.TagNumber(13)
  $core.bool hasRoutePlanGeneration() => $_has(12);
  @$pb.TagNumber(13)
  void clearRoutePlanGeneration() => $_clearField(13);

  @$pb.TagNumber(14)
  $fixnum.Int64 get graphGeneration => $_getI64(13);
  @$pb.TagNumber(14)
  set graphGeneration($fixnum.Int64 v) {
    $_setInt64(13, v);
  }

  @$pb.TagNumber(14)
  $core.bool hasGraphGeneration() => $_has(13);
  @$pb.TagNumber(14)
  void clearGraphGeneration() => $_clearField(14);

  @$pb.TagNumber(15)
  $core.String get graphSha256 => $_getSZ(14);
  @$pb.TagNumber(15)
  set graphSha256($core.String v) {
    $_setString(14, v);
  }

  @$pb.TagNumber(15)
  $core.bool hasGraphSha256() => $_has(14);
  @$pb.TagNumber(15)
  void clearGraphSha256() => $_clearField(15);

  @$pb.TagNumber(16)
  $core.String get policySha256 => $_getSZ(15);
  @$pb.TagNumber(16)
  set policySha256($core.String v) {
    $_setString(15, v);
  }

  @$pb.TagNumber(16)
  $core.bool hasPolicySha256() => $_has(15);
  @$pb.TagNumber(16)
  void clearPolicySha256() => $_clearField(16);

  @$pb.TagNumber(17)
  $core.int get eligibleCandidateCount => $_getIZ(16);
  @$pb.TagNumber(17)
  set eligibleCandidateCount($core.int v) {
    $_setUnsignedInt32(16, v);
  }

  @$pb.TagNumber(17)
  $core.bool hasEligibleCandidateCount() => $_has(16);
  @$pb.TagNumber(17)
  void clearEligibleCandidateCount() => $_clearField(17);

  @$pb.TagNumber(18)
  $core.String get networkContextId => $_getSZ(17);
  @$pb.TagNumber(18)
  set networkContextId($core.String v) {
    $_setString(17, v);
  }

  @$pb.TagNumber(18)
  $core.bool hasNetworkContextId() => $_has(17);
  @$pb.TagNumber(18)
  void clearNetworkContextId() => $_clearField(18);
}

class BuildRoutePlanSnapshotRequest extends $pb.GeneratedMessage {
  factory BuildRoutePlanSnapshotRequest({
    RuntimePathPlanningContext? context,
  }) {
    final $result = create();
    if (context != null) {
      $result.context = context;
    }
    return $result;
  }
  BuildRoutePlanSnapshotRequest._() : super();
  factory BuildRoutePlanSnapshotRequest.fromBuffer($core.List<$core.int> i,
          [$pb.ExtensionRegistry r = $pb.ExtensionRegistry.EMPTY]) =>
      create()..mergeFromBuffer(i, r);
  factory BuildRoutePlanSnapshotRequest.fromJson($core.String i,
          [$pb.ExtensionRegistry r = $pb.ExtensionRegistry.EMPTY]) =>
      create()..mergeFromJson(i, r);

  static final $pb.BuilderInfo _i = $pb.BuilderInfo(
      _omitMessageNames ? '' : 'BuildRoutePlanSnapshotRequest',
      package: const $pb.PackageName(_omitMessageNames ? '' : 'netpilot.v1'),
      createEmptyInstance: create)
    ..aOM<RuntimePathPlanningContext>(1, _omitFieldNames ? '' : 'context',
        subBuilder: RuntimePathPlanningContext.create)
    ..hasRequiredFields = false;

  @$core.Deprecated('Using this can add significant overhead to your binary. '
      'Use [GeneratedMessageGenericExtensions.deepCopy] instead. '
      'Will be removed in next major version')
  BuildRoutePlanSnapshotRequest clone() =>
      BuildRoutePlanSnapshotRequest()..mergeFromMessage(this);
  @$core.Deprecated('Using this can add significant overhead to your binary. '
      'Use [GeneratedMessageGenericExtensions.rebuild] instead. '
      'Will be removed in next major version')
  BuildRoutePlanSnapshotRequest copyWith(
          void Function(BuildRoutePlanSnapshotRequest) updates) =>
      super.copyWith(
              (message) => updates(message as BuildRoutePlanSnapshotRequest))
          as BuildRoutePlanSnapshotRequest;

  $pb.BuilderInfo get info_ => _i;

  @$core.pragma('dart2js:noInline')
  static BuildRoutePlanSnapshotRequest create() =>
      BuildRoutePlanSnapshotRequest._();
  BuildRoutePlanSnapshotRequest createEmptyInstance() => create();
  static $pb.PbList<BuildRoutePlanSnapshotRequest> createRepeated() =>
      $pb.PbList<BuildRoutePlanSnapshotRequest>();
  @$core.pragma('dart2js:noInline')
  static BuildRoutePlanSnapshotRequest getDefault() => _defaultInstance ??=
      $pb.GeneratedMessage.$_defaultFor<BuildRoutePlanSnapshotRequest>(create);
  static BuildRoutePlanSnapshotRequest? _defaultInstance;

  @$pb.TagNumber(1)
  RuntimePathPlanningContext get context => $_getN(0);
  @$pb.TagNumber(1)
  set context(RuntimePathPlanningContext v) {
    $_setField(1, v);
  }

  @$pb.TagNumber(1)
  $core.bool hasContext() => $_has(0);
  @$pb.TagNumber(1)
  void clearContext() => $_clearField(1);
  @$pb.TagNumber(1)
  RuntimePathPlanningContext ensureContext() => $_ensure(0);
}

class BuildRoutePlanSnapshotResponse extends $pb.GeneratedMessage {
  factory BuildRoutePlanSnapshotResponse({
    $core.String? profileId,
    $0.StateVersion? sourceStateVersion,
    $core.List<$core.int>? canonicalSnapshotJson,
    $fixnum.Int64? generation,
    $core.String? contentSha256,
    $core.String? graphSha256,
    $core.String? policySha256,
    $core.String? networkContextId,
    $core.int? planCount,
    $core.int? sourcePlanCount,
    $core.int? droppedPlanCount,
    $core.int? schemaVersion,
    $fixnum.Int64? graphGeneration,
    $fixnum.Int64? androidNetworkGeneration,
    $fixnum.Int64? networkGeneration,
  }) {
    final $result = create();
    if (profileId != null) {
      $result.profileId = profileId;
    }
    if (sourceStateVersion != null) {
      $result.sourceStateVersion = sourceStateVersion;
    }
    if (canonicalSnapshotJson != null) {
      $result.canonicalSnapshotJson = canonicalSnapshotJson;
    }
    if (generation != null) {
      $result.generation = generation;
    }
    if (contentSha256 != null) {
      $result.contentSha256 = contentSha256;
    }
    if (graphSha256 != null) {
      $result.graphSha256 = graphSha256;
    }
    if (policySha256 != null) {
      $result.policySha256 = policySha256;
    }
    if (networkContextId != null) {
      $result.networkContextId = networkContextId;
    }
    if (planCount != null) {
      $result.planCount = planCount;
    }
    if (sourcePlanCount != null) {
      $result.sourcePlanCount = sourcePlanCount;
    }
    if (droppedPlanCount != null) {
      $result.droppedPlanCount = droppedPlanCount;
    }
    if (schemaVersion != null) {
      $result.schemaVersion = schemaVersion;
    }
    if (graphGeneration != null) {
      $result.graphGeneration = graphGeneration;
    }
    if (androidNetworkGeneration != null) {
      $result.androidNetworkGeneration = androidNetworkGeneration;
    }
    if (networkGeneration != null) {
      $result.networkGeneration = networkGeneration;
    }
    return $result;
  }
  BuildRoutePlanSnapshotResponse._() : super();
  factory BuildRoutePlanSnapshotResponse.fromBuffer($core.List<$core.int> i,
          [$pb.ExtensionRegistry r = $pb.ExtensionRegistry.EMPTY]) =>
      create()..mergeFromBuffer(i, r);
  factory BuildRoutePlanSnapshotResponse.fromJson($core.String i,
          [$pb.ExtensionRegistry r = $pb.ExtensionRegistry.EMPTY]) =>
      create()..mergeFromJson(i, r);

  static final $pb.BuilderInfo _i = $pb.BuilderInfo(
      _omitMessageNames ? '' : 'BuildRoutePlanSnapshotResponse',
      package: const $pb.PackageName(_omitMessageNames ? '' : 'netpilot.v1'),
      createEmptyInstance: create)
    ..aOS(1, _omitFieldNames ? '' : 'profileId')
    ..aOM<$0.StateVersion>(2, _omitFieldNames ? '' : 'sourceStateVersion',
        subBuilder: $0.StateVersion.create)
    ..a<$core.List<$core.int>>(
        3, _omitFieldNames ? '' : 'canonicalSnapshotJson', $pb.PbFieldType.OY)
    ..a<$fixnum.Int64>(
        4, _omitFieldNames ? '' : 'generation', $pb.PbFieldType.OU6,
        defaultOrMaker: $fixnum.Int64.ZERO)
    ..aOS(5, _omitFieldNames ? '' : 'contentSha256')
    ..aOS(6, _omitFieldNames ? '' : 'graphSha256')
    ..aOS(7, _omitFieldNames ? '' : 'policySha256')
    ..aOS(8, _omitFieldNames ? '' : 'networkContextId')
    ..a<$core.int>(9, _omitFieldNames ? '' : 'planCount', $pb.PbFieldType.OU3)
    ..a<$core.int>(
        10, _omitFieldNames ? '' : 'sourcePlanCount', $pb.PbFieldType.OU3)
    ..a<$core.int>(
        11, _omitFieldNames ? '' : 'droppedPlanCount', $pb.PbFieldType.OU3)
    ..a<$core.int>(
        12, _omitFieldNames ? '' : 'schemaVersion', $pb.PbFieldType.OU3)
    ..a<$fixnum.Int64>(
        13, _omitFieldNames ? '' : 'graphGeneration', $pb.PbFieldType.OU6,
        defaultOrMaker: $fixnum.Int64.ZERO)
    ..a<$fixnum.Int64>(14, _omitFieldNames ? '' : 'androidNetworkGeneration',
        $pb.PbFieldType.OU6,
        defaultOrMaker: $fixnum.Int64.ZERO)
    ..a<$fixnum.Int64>(
        15, _omitFieldNames ? '' : 'networkGeneration', $pb.PbFieldType.OU6,
        defaultOrMaker: $fixnum.Int64.ZERO)
    ..hasRequiredFields = false;

  @$core.Deprecated('Using this can add significant overhead to your binary. '
      'Use [GeneratedMessageGenericExtensions.deepCopy] instead. '
      'Will be removed in next major version')
  BuildRoutePlanSnapshotResponse clone() =>
      BuildRoutePlanSnapshotResponse()..mergeFromMessage(this);
  @$core.Deprecated('Using this can add significant overhead to your binary. '
      'Use [GeneratedMessageGenericExtensions.rebuild] instead. '
      'Will be removed in next major version')
  BuildRoutePlanSnapshotResponse copyWith(
          void Function(BuildRoutePlanSnapshotResponse) updates) =>
      super.copyWith(
              (message) => updates(message as BuildRoutePlanSnapshotResponse))
          as BuildRoutePlanSnapshotResponse;

  $pb.BuilderInfo get info_ => _i;

  @$core.pragma('dart2js:noInline')
  static BuildRoutePlanSnapshotResponse create() =>
      BuildRoutePlanSnapshotResponse._();
  BuildRoutePlanSnapshotResponse createEmptyInstance() => create();
  static $pb.PbList<BuildRoutePlanSnapshotResponse> createRepeated() =>
      $pb.PbList<BuildRoutePlanSnapshotResponse>();
  @$core.pragma('dart2js:noInline')
  static BuildRoutePlanSnapshotResponse getDefault() => _defaultInstance ??=
      $pb.GeneratedMessage.$_defaultFor<BuildRoutePlanSnapshotResponse>(create);
  static BuildRoutePlanSnapshotResponse? _defaultInstance;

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
  $core.List<$core.int> get canonicalSnapshotJson => $_getN(2);
  @$pb.TagNumber(3)
  set canonicalSnapshotJson($core.List<$core.int> v) {
    $_setBytes(2, v);
  }

  @$pb.TagNumber(3)
  $core.bool hasCanonicalSnapshotJson() => $_has(2);
  @$pb.TagNumber(3)
  void clearCanonicalSnapshotJson() => $_clearField(3);

  @$pb.TagNumber(4)
  $fixnum.Int64 get generation => $_getI64(3);
  @$pb.TagNumber(4)
  set generation($fixnum.Int64 v) {
    $_setInt64(3, v);
  }

  @$pb.TagNumber(4)
  $core.bool hasGeneration() => $_has(3);
  @$pb.TagNumber(4)
  void clearGeneration() => $_clearField(4);

  @$pb.TagNumber(5)
  $core.String get contentSha256 => $_getSZ(4);
  @$pb.TagNumber(5)
  set contentSha256($core.String v) {
    $_setString(4, v);
  }

  @$pb.TagNumber(5)
  $core.bool hasContentSha256() => $_has(4);
  @$pb.TagNumber(5)
  void clearContentSha256() => $_clearField(5);

  @$pb.TagNumber(6)
  $core.String get graphSha256 => $_getSZ(5);
  @$pb.TagNumber(6)
  set graphSha256($core.String v) {
    $_setString(5, v);
  }

  @$pb.TagNumber(6)
  $core.bool hasGraphSha256() => $_has(5);
  @$pb.TagNumber(6)
  void clearGraphSha256() => $_clearField(6);

  @$pb.TagNumber(7)
  $core.String get policySha256 => $_getSZ(6);
  @$pb.TagNumber(7)
  set policySha256($core.String v) {
    $_setString(6, v);
  }

  @$pb.TagNumber(7)
  $core.bool hasPolicySha256() => $_has(6);
  @$pb.TagNumber(7)
  void clearPolicySha256() => $_clearField(7);

  @$pb.TagNumber(8)
  $core.String get networkContextId => $_getSZ(7);
  @$pb.TagNumber(8)
  set networkContextId($core.String v) {
    $_setString(7, v);
  }

  @$pb.TagNumber(8)
  $core.bool hasNetworkContextId() => $_has(7);
  @$pb.TagNumber(8)
  void clearNetworkContextId() => $_clearField(8);

  @$pb.TagNumber(9)
  $core.int get planCount => $_getIZ(8);
  @$pb.TagNumber(9)
  set planCount($core.int v) {
    $_setUnsignedInt32(8, v);
  }

  @$pb.TagNumber(9)
  $core.bool hasPlanCount() => $_has(8);
  @$pb.TagNumber(9)
  void clearPlanCount() => $_clearField(9);

  @$pb.TagNumber(10)
  $core.int get sourcePlanCount => $_getIZ(9);
  @$pb.TagNumber(10)
  set sourcePlanCount($core.int v) {
    $_setUnsignedInt32(9, v);
  }

  @$pb.TagNumber(10)
  $core.bool hasSourcePlanCount() => $_has(9);
  @$pb.TagNumber(10)
  void clearSourcePlanCount() => $_clearField(10);

  @$pb.TagNumber(11)
  $core.int get droppedPlanCount => $_getIZ(10);
  @$pb.TagNumber(11)
  set droppedPlanCount($core.int v) {
    $_setUnsignedInt32(10, v);
  }

  @$pb.TagNumber(11)
  $core.bool hasDroppedPlanCount() => $_has(10);
  @$pb.TagNumber(11)
  void clearDroppedPlanCount() => $_clearField(11);

  @$pb.TagNumber(12)
  $core.int get schemaVersion => $_getIZ(11);
  @$pb.TagNumber(12)
  set schemaVersion($core.int v) {
    $_setUnsignedInt32(11, v);
  }

  @$pb.TagNumber(12)
  $core.bool hasSchemaVersion() => $_has(11);
  @$pb.TagNumber(12)
  void clearSchemaVersion() => $_clearField(12);

  @$pb.TagNumber(13)
  $fixnum.Int64 get graphGeneration => $_getI64(12);
  @$pb.TagNumber(13)
  set graphGeneration($fixnum.Int64 v) {
    $_setInt64(12, v);
  }

  @$pb.TagNumber(13)
  $core.bool hasGraphGeneration() => $_has(12);
  @$pb.TagNumber(13)
  void clearGraphGeneration() => $_clearField(13);

  @$pb.TagNumber(14)
  $fixnum.Int64 get androidNetworkGeneration => $_getI64(13);
  @$pb.TagNumber(14)
  set androidNetworkGeneration($fixnum.Int64 v) {
    $_setInt64(13, v);
  }

  @$pb.TagNumber(14)
  $core.bool hasAndroidNetworkGeneration() => $_has(13);
  @$pb.TagNumber(14)
  void clearAndroidNetworkGeneration() => $_clearField(14);

  @$pb.TagNumber(15)
  $fixnum.Int64 get networkGeneration => $_getI64(14);
  @$pb.TagNumber(15)
  set networkGeneration($fixnum.Int64 v) {
    $_setInt64(14, v);
  }

  @$pb.TagNumber(15)
  $core.bool hasNetworkGeneration() => $_has(14);
  @$pb.TagNumber(15)
  void clearNetworkGeneration() => $_clearField(15);
}

enum ExecuteRequest_Operation {
  initializeCore,
  flushCore,
  closeCore,
  importProfile,
  saveProfile,
  listProfiles,
  activateProfile,
  renameProfile,
  deleteProfile,
  prepareTunnelArtifact,
  getRuntimeConfig,
  upsertRuntimePolicy,
  upsertRuleOverlay,
  deleteRuleOverlay,
  clearDecisionCache,
  restoreDecisionCache,
  clearRuntimeDiagnostics,
  reportMetricSamples,
  reportRuntimeObservations,
  redactText,
  queryMutation,
  listMutations,
  reconcileExpiredDecisionCaches,
  planRuntimePaths,
  getProfileContent,
  putProfileContent,
  previewProfileArtifact,
  listRuntimeObservations,
  listRuntimeMetricSamples,
  listRuntimeChanges,
  getProfileDetail,
  listBuiltInPolicies,
  adoptLegacyRoutingPolicyAuthority,
  buildRoutePlanSnapshot,
  reportUiHeartbeat,
  reportUiSessionEnd,
  probePaths,
  loadUiPreferences,
  updateUiPreferences,
  applyTunnelPreferences,
  getNotificationPermissionStatus,
  ensureNotificationPermission,
  openAppSettings,
  openBatteryOptimizationSettings,
  exportDiagnostics,
  pickProfileFile,
  startTunnel,
  stopTunnel,
  getTunnelStatus,
  recoverTunnelSession,
  queryHostCommand,
  listHostCommands,
  getHostDiagnostics,
  getHostSnapshot,
  notSet
}

class ExecuteRequest extends $pb.GeneratedMessage {
  factory ExecuteRequest({
    InitializeCoreRequest? initializeCore,
    FlushCoreRequest? flushCore,
    CloseCoreRequest? closeCore,
    $1.ImportProfileRequest? importProfile,
    $1.SaveProfileRequest? saveProfile,
    $1.ListProfilesRequest? listProfiles,
    $1.ActivateProfileRequest? activateProfile,
    $1.RenameProfileRequest? renameProfile,
    $1.DeleteProfileRequest? deleteProfile,
    $1.PrepareTunnelArtifactRequest? prepareTunnelArtifact,
    $1.RuntimeConfigRequest? getRuntimeConfig,
    $1.UpsertRuntimePolicyRequest? upsertRuntimePolicy,
    $1.UpsertRuleOverlayRequest? upsertRuleOverlay,
    $1.DeleteRuleOverlayRequest? deleteRuleOverlay,
    $1.ClearDecisionCacheRequest? clearDecisionCache,
    $1.RestoreDecisionCacheRequest? restoreDecisionCache,
    $1.ClearRuntimeDiagnosticsRequest? clearRuntimeDiagnostics,
    ReportMetricSamplesRequest? reportMetricSamples,
    ReportRuntimeObservationsRequest? reportRuntimeObservations,
    RedactTextRequest? redactText,
    QueryMutationRequest? queryMutation,
    ListMutationsRequest? listMutations,
    $1.ReconcileExpiredDecisionCachesRequest? reconcileExpiredDecisionCaches,
    PlanRuntimePathsRequest? planRuntimePaths,
    $1.GetProfileContentRequest? getProfileContent,
    $1.PutProfileContentRequest? putProfileContent,
    $1.PreviewProfileArtifactRequest? previewProfileArtifact,
    ListRuntimeObservationsRequest? listRuntimeObservations,
    ListRuntimeMetricSamplesRequest? listRuntimeMetricSamples,
    ListRuntimeChangesRequest? listRuntimeChanges,
    $1.GetProfileDetailRequest? getProfileDetail,
    $1.ListBuiltInPoliciesRequest? listBuiltInPolicies,
    $1.AdoptLegacyRoutingPolicyAuthorityRequest?
        adoptLegacyRoutingPolicyAuthority,
    BuildRoutePlanSnapshotRequest? buildRoutePlanSnapshot,
    $1.ReportUiHeartbeatRequest? reportUiHeartbeat,
    $1.ReportUiSessionEndRequest? reportUiSessionEnd,
    $1.ProbePathsRequest? probePaths,
    $1.LoadUiPreferencesRequest? loadUiPreferences,
    $1.UpdateUiPreferencesRequest? updateUiPreferences,
    $1.ApplyTunnelPreferencesRequest? applyTunnelPreferences,
    $1.NotificationPermissionStatusRequest? getNotificationPermissionStatus,
    $1.EnsureNotificationPermissionRequest? ensureNotificationPermission,
    $1.OpenSettingsRequest? openAppSettings,
    DeferredOperationRequest? openBatteryOptimizationSettings,
    $1.ExportDiagnosticsRequest? exportDiagnostics,
    $1.PickProfileFileRequest? pickProfileFile,
    $1.StartTunnelRequest? startTunnel,
    $1.StopTunnelRequest? stopTunnel,
    $1.TunnelStatusRequest? getTunnelStatus,
    $1.RecoverTunnelSessionRequest? recoverTunnelSession,
    $1.QueryHostCommandRequest? queryHostCommand,
    $1.ListHostCommandsRequest? listHostCommands,
    $1.HostDiagnosticsRequest? getHostDiagnostics,
    $1.HostSnapshotRequest? getHostSnapshot,
  }) {
    final $result = create();
    if (initializeCore != null) {
      $result.initializeCore = initializeCore;
    }
    if (flushCore != null) {
      $result.flushCore = flushCore;
    }
    if (closeCore != null) {
      $result.closeCore = closeCore;
    }
    if (importProfile != null) {
      $result.importProfile = importProfile;
    }
    if (saveProfile != null) {
      $result.saveProfile = saveProfile;
    }
    if (listProfiles != null) {
      $result.listProfiles = listProfiles;
    }
    if (activateProfile != null) {
      $result.activateProfile = activateProfile;
    }
    if (renameProfile != null) {
      $result.renameProfile = renameProfile;
    }
    if (deleteProfile != null) {
      $result.deleteProfile = deleteProfile;
    }
    if (prepareTunnelArtifact != null) {
      $result.prepareTunnelArtifact = prepareTunnelArtifact;
    }
    if (getRuntimeConfig != null) {
      $result.getRuntimeConfig = getRuntimeConfig;
    }
    if (upsertRuntimePolicy != null) {
      $result.upsertRuntimePolicy = upsertRuntimePolicy;
    }
    if (upsertRuleOverlay != null) {
      $result.upsertRuleOverlay = upsertRuleOverlay;
    }
    if (deleteRuleOverlay != null) {
      $result.deleteRuleOverlay = deleteRuleOverlay;
    }
    if (clearDecisionCache != null) {
      $result.clearDecisionCache = clearDecisionCache;
    }
    if (restoreDecisionCache != null) {
      $result.restoreDecisionCache = restoreDecisionCache;
    }
    if (clearRuntimeDiagnostics != null) {
      $result.clearRuntimeDiagnostics = clearRuntimeDiagnostics;
    }
    if (reportMetricSamples != null) {
      $result.reportMetricSamples = reportMetricSamples;
    }
    if (reportRuntimeObservations != null) {
      $result.reportRuntimeObservations = reportRuntimeObservations;
    }
    if (redactText != null) {
      $result.redactText = redactText;
    }
    if (queryMutation != null) {
      $result.queryMutation = queryMutation;
    }
    if (listMutations != null) {
      $result.listMutations = listMutations;
    }
    if (reconcileExpiredDecisionCaches != null) {
      $result.reconcileExpiredDecisionCaches = reconcileExpiredDecisionCaches;
    }
    if (planRuntimePaths != null) {
      $result.planRuntimePaths = planRuntimePaths;
    }
    if (getProfileContent != null) {
      $result.getProfileContent = getProfileContent;
    }
    if (putProfileContent != null) {
      $result.putProfileContent = putProfileContent;
    }
    if (previewProfileArtifact != null) {
      $result.previewProfileArtifact = previewProfileArtifact;
    }
    if (listRuntimeObservations != null) {
      $result.listRuntimeObservations = listRuntimeObservations;
    }
    if (listRuntimeMetricSamples != null) {
      $result.listRuntimeMetricSamples = listRuntimeMetricSamples;
    }
    if (listRuntimeChanges != null) {
      $result.listRuntimeChanges = listRuntimeChanges;
    }
    if (getProfileDetail != null) {
      $result.getProfileDetail = getProfileDetail;
    }
    if (listBuiltInPolicies != null) {
      $result.listBuiltInPolicies = listBuiltInPolicies;
    }
    if (adoptLegacyRoutingPolicyAuthority != null) {
      $result.adoptLegacyRoutingPolicyAuthority =
          adoptLegacyRoutingPolicyAuthority;
    }
    if (buildRoutePlanSnapshot != null) {
      $result.buildRoutePlanSnapshot = buildRoutePlanSnapshot;
    }
    if (reportUiHeartbeat != null) {
      $result.reportUiHeartbeat = reportUiHeartbeat;
    }
    if (reportUiSessionEnd != null) {
      $result.reportUiSessionEnd = reportUiSessionEnd;
    }
    if (probePaths != null) {
      $result.probePaths = probePaths;
    }
    if (loadUiPreferences != null) {
      $result.loadUiPreferences = loadUiPreferences;
    }
    if (updateUiPreferences != null) {
      $result.updateUiPreferences = updateUiPreferences;
    }
    if (applyTunnelPreferences != null) {
      $result.applyTunnelPreferences = applyTunnelPreferences;
    }
    if (getNotificationPermissionStatus != null) {
      $result.getNotificationPermissionStatus = getNotificationPermissionStatus;
    }
    if (ensureNotificationPermission != null) {
      $result.ensureNotificationPermission = ensureNotificationPermission;
    }
    if (openAppSettings != null) {
      $result.openAppSettings = openAppSettings;
    }
    if (openBatteryOptimizationSettings != null) {
      $result.openBatteryOptimizationSettings = openBatteryOptimizationSettings;
    }
    if (exportDiagnostics != null) {
      $result.exportDiagnostics = exportDiagnostics;
    }
    if (pickProfileFile != null) {
      $result.pickProfileFile = pickProfileFile;
    }
    if (startTunnel != null) {
      $result.startTunnel = startTunnel;
    }
    if (stopTunnel != null) {
      $result.stopTunnel = stopTunnel;
    }
    if (getTunnelStatus != null) {
      $result.getTunnelStatus = getTunnelStatus;
    }
    if (recoverTunnelSession != null) {
      $result.recoverTunnelSession = recoverTunnelSession;
    }
    if (queryHostCommand != null) {
      $result.queryHostCommand = queryHostCommand;
    }
    if (listHostCommands != null) {
      $result.listHostCommands = listHostCommands;
    }
    if (getHostDiagnostics != null) {
      $result.getHostDiagnostics = getHostDiagnostics;
    }
    if (getHostSnapshot != null) {
      $result.getHostSnapshot = getHostSnapshot;
    }
    return $result;
  }
  ExecuteRequest._() : super();
  factory ExecuteRequest.fromBuffer($core.List<$core.int> i,
          [$pb.ExtensionRegistry r = $pb.ExtensionRegistry.EMPTY]) =>
      create()..mergeFromBuffer(i, r);
  factory ExecuteRequest.fromJson($core.String i,
          [$pb.ExtensionRegistry r = $pb.ExtensionRegistry.EMPTY]) =>
      create()..mergeFromJson(i, r);

  static const $core.Map<$core.int, ExecuteRequest_Operation>
      _ExecuteRequest_OperationByTag = {
    100: ExecuteRequest_Operation.initializeCore,
    101: ExecuteRequest_Operation.flushCore,
    102: ExecuteRequest_Operation.closeCore,
    103: ExecuteRequest_Operation.importProfile,
    104: ExecuteRequest_Operation.saveProfile,
    105: ExecuteRequest_Operation.listProfiles,
    106: ExecuteRequest_Operation.activateProfile,
    107: ExecuteRequest_Operation.renameProfile,
    108: ExecuteRequest_Operation.deleteProfile,
    109: ExecuteRequest_Operation.prepareTunnelArtifact,
    110: ExecuteRequest_Operation.getRuntimeConfig,
    111: ExecuteRequest_Operation.upsertRuntimePolicy,
    112: ExecuteRequest_Operation.upsertRuleOverlay,
    113: ExecuteRequest_Operation.deleteRuleOverlay,
    114: ExecuteRequest_Operation.clearDecisionCache,
    115: ExecuteRequest_Operation.restoreDecisionCache,
    116: ExecuteRequest_Operation.clearRuntimeDiagnostics,
    117: ExecuteRequest_Operation.reportMetricSamples,
    118: ExecuteRequest_Operation.reportRuntimeObservations,
    119: ExecuteRequest_Operation.redactText,
    120: ExecuteRequest_Operation.queryMutation,
    121: ExecuteRequest_Operation.listMutations,
    122: ExecuteRequest_Operation.reconcileExpiredDecisionCaches,
    123: ExecuteRequest_Operation.planRuntimePaths,
    124: ExecuteRequest_Operation.getProfileContent,
    125: ExecuteRequest_Operation.putProfileContent,
    126: ExecuteRequest_Operation.previewProfileArtifact,
    127: ExecuteRequest_Operation.listRuntimeObservations,
    128: ExecuteRequest_Operation.listRuntimeMetricSamples,
    129: ExecuteRequest_Operation.listRuntimeChanges,
    130: ExecuteRequest_Operation.getProfileDetail,
    131: ExecuteRequest_Operation.listBuiltInPolicies,
    132: ExecuteRequest_Operation.adoptLegacyRoutingPolicyAuthority,
    133: ExecuteRequest_Operation.buildRoutePlanSnapshot,
    200: ExecuteRequest_Operation.reportUiHeartbeat,
    201: ExecuteRequest_Operation.reportUiSessionEnd,
    202: ExecuteRequest_Operation.probePaths,
    203: ExecuteRequest_Operation.loadUiPreferences,
    204: ExecuteRequest_Operation.updateUiPreferences,
    205: ExecuteRequest_Operation.applyTunnelPreferences,
    206: ExecuteRequest_Operation.getNotificationPermissionStatus,
    207: ExecuteRequest_Operation.ensureNotificationPermission,
    208: ExecuteRequest_Operation.openAppSettings,
    209: ExecuteRequest_Operation.openBatteryOptimizationSettings,
    210: ExecuteRequest_Operation.exportDiagnostics,
    211: ExecuteRequest_Operation.pickProfileFile,
    212: ExecuteRequest_Operation.startTunnel,
    213: ExecuteRequest_Operation.stopTunnel,
    214: ExecuteRequest_Operation.getTunnelStatus,
    215: ExecuteRequest_Operation.recoverTunnelSession,
    216: ExecuteRequest_Operation.queryHostCommand,
    217: ExecuteRequest_Operation.listHostCommands,
    218: ExecuteRequest_Operation.getHostDiagnostics,
    219: ExecuteRequest_Operation.getHostSnapshot,
    0: ExecuteRequest_Operation.notSet
  };
  static final $pb.BuilderInfo _i = $pb.BuilderInfo(
      _omitMessageNames ? '' : 'ExecuteRequest',
      package: const $pb.PackageName(_omitMessageNames ? '' : 'netpilot.v1'),
      createEmptyInstance: create)
    ..oo(0, [
      100,
      101,
      102,
      103,
      104,
      105,
      106,
      107,
      108,
      109,
      110,
      111,
      112,
      113,
      114,
      115,
      116,
      117,
      118,
      119,
      120,
      121,
      122,
      123,
      124,
      125,
      126,
      127,
      128,
      129,
      130,
      131,
      132,
      133,
      200,
      201,
      202,
      203,
      204,
      205,
      206,
      207,
      208,
      209,
      210,
      211,
      212,
      213,
      214,
      215,
      216,
      217,
      218,
      219
    ])
    ..aOM<InitializeCoreRequest>(100, _omitFieldNames ? '' : 'initializeCore',
        subBuilder: InitializeCoreRequest.create)
    ..aOM<FlushCoreRequest>(101, _omitFieldNames ? '' : 'flushCore',
        subBuilder: FlushCoreRequest.create)
    ..aOM<CloseCoreRequest>(102, _omitFieldNames ? '' : 'closeCore',
        subBuilder: CloseCoreRequest.create)
    ..aOM<$1.ImportProfileRequest>(103, _omitFieldNames ? '' : 'importProfile',
        subBuilder: $1.ImportProfileRequest.create)
    ..aOM<$1.SaveProfileRequest>(104, _omitFieldNames ? '' : 'saveProfile',
        subBuilder: $1.SaveProfileRequest.create)
    ..aOM<$1.ListProfilesRequest>(105, _omitFieldNames ? '' : 'listProfiles',
        subBuilder: $1.ListProfilesRequest.create)
    ..aOM<$1.ActivateProfileRequest>(
        106, _omitFieldNames ? '' : 'activateProfile',
        subBuilder: $1.ActivateProfileRequest.create)
    ..aOM<$1.RenameProfileRequest>(107, _omitFieldNames ? '' : 'renameProfile',
        subBuilder: $1.RenameProfileRequest.create)
    ..aOM<$1.DeleteProfileRequest>(108, _omitFieldNames ? '' : 'deleteProfile',
        subBuilder: $1.DeleteProfileRequest.create)
    ..aOM<$1.PrepareTunnelArtifactRequest>(
        109, _omitFieldNames ? '' : 'prepareTunnelArtifact',
        subBuilder: $1.PrepareTunnelArtifactRequest.create)
    ..aOM<$1.RuntimeConfigRequest>(
        110, _omitFieldNames ? '' : 'getRuntimeConfig',
        subBuilder: $1.RuntimeConfigRequest.create)
    ..aOM<$1.UpsertRuntimePolicyRequest>(
        111, _omitFieldNames ? '' : 'upsertRuntimePolicy',
        subBuilder: $1.UpsertRuntimePolicyRequest.create)
    ..aOM<$1.UpsertRuleOverlayRequest>(
        112, _omitFieldNames ? '' : 'upsertRuleOverlay',
        subBuilder: $1.UpsertRuleOverlayRequest.create)
    ..aOM<$1.DeleteRuleOverlayRequest>(
        113, _omitFieldNames ? '' : 'deleteRuleOverlay',
        subBuilder: $1.DeleteRuleOverlayRequest.create)
    ..aOM<$1.ClearDecisionCacheRequest>(
        114, _omitFieldNames ? '' : 'clearDecisionCache',
        subBuilder: $1.ClearDecisionCacheRequest.create)
    ..aOM<$1.RestoreDecisionCacheRequest>(
        115, _omitFieldNames ? '' : 'restoreDecisionCache',
        subBuilder: $1.RestoreDecisionCacheRequest.create)
    ..aOM<$1.ClearRuntimeDiagnosticsRequest>(
        116, _omitFieldNames ? '' : 'clearRuntimeDiagnostics',
        subBuilder: $1.ClearRuntimeDiagnosticsRequest.create)
    ..aOM<ReportMetricSamplesRequest>(
        117, _omitFieldNames ? '' : 'reportMetricSamples',
        subBuilder: ReportMetricSamplesRequest.create)
    ..aOM<ReportRuntimeObservationsRequest>(
        118, _omitFieldNames ? '' : 'reportRuntimeObservations',
        subBuilder: ReportRuntimeObservationsRequest.create)
    ..aOM<RedactTextRequest>(119, _omitFieldNames ? '' : 'redactText',
        subBuilder: RedactTextRequest.create)
    ..aOM<QueryMutationRequest>(120, _omitFieldNames ? '' : 'queryMutation',
        subBuilder: QueryMutationRequest.create)
    ..aOM<ListMutationsRequest>(121, _omitFieldNames ? '' : 'listMutations',
        subBuilder: ListMutationsRequest.create)
    ..aOM<$1.ReconcileExpiredDecisionCachesRequest>(
        122, _omitFieldNames ? '' : 'reconcileExpiredDecisionCaches',
        subBuilder: $1.ReconcileExpiredDecisionCachesRequest.create)
    ..aOM<PlanRuntimePathsRequest>(
        123, _omitFieldNames ? '' : 'planRuntimePaths',
        subBuilder: PlanRuntimePathsRequest.create)
    ..aOM<$1.GetProfileContentRequest>(
        124, _omitFieldNames ? '' : 'getProfileContent',
        subBuilder: $1.GetProfileContentRequest.create)
    ..aOM<$1.PutProfileContentRequest>(
        125, _omitFieldNames ? '' : 'putProfileContent',
        subBuilder: $1.PutProfileContentRequest.create)
    ..aOM<$1.PreviewProfileArtifactRequest>(
        126, _omitFieldNames ? '' : 'previewProfileArtifact',
        subBuilder: $1.PreviewProfileArtifactRequest.create)
    ..aOM<ListRuntimeObservationsRequest>(
        127, _omitFieldNames ? '' : 'listRuntimeObservations',
        subBuilder: ListRuntimeObservationsRequest.create)
    ..aOM<ListRuntimeMetricSamplesRequest>(
        128, _omitFieldNames ? '' : 'listRuntimeMetricSamples',
        subBuilder: ListRuntimeMetricSamplesRequest.create)
    ..aOM<ListRuntimeChangesRequest>(
        129, _omitFieldNames ? '' : 'listRuntimeChanges',
        subBuilder: ListRuntimeChangesRequest.create)
    ..aOM<$1.GetProfileDetailRequest>(
        130, _omitFieldNames ? '' : 'getProfileDetail',
        subBuilder: $1.GetProfileDetailRequest.create)
    ..aOM<$1.ListBuiltInPoliciesRequest>(
        131, _omitFieldNames ? '' : 'listBuiltInPolicies',
        subBuilder: $1.ListBuiltInPoliciesRequest.create)
    ..aOM<$1.AdoptLegacyRoutingPolicyAuthorityRequest>(
        132, _omitFieldNames ? '' : 'adoptLegacyRoutingPolicyAuthority',
        subBuilder: $1.AdoptLegacyRoutingPolicyAuthorityRequest.create)
    ..aOM<BuildRoutePlanSnapshotRequest>(
        133, _omitFieldNames ? '' : 'buildRoutePlanSnapshot',
        subBuilder: BuildRoutePlanSnapshotRequest.create)
    ..aOM<$1.ReportUiHeartbeatRequest>(
        200, _omitFieldNames ? '' : 'reportUiHeartbeat',
        subBuilder: $1.ReportUiHeartbeatRequest.create)
    ..aOM<$1.ReportUiSessionEndRequest>(
        201, _omitFieldNames ? '' : 'reportUiSessionEnd',
        subBuilder: $1.ReportUiSessionEndRequest.create)
    ..aOM<$1.ProbePathsRequest>(202, _omitFieldNames ? '' : 'probePaths',
        subBuilder: $1.ProbePathsRequest.create)
    ..aOM<$1.LoadUiPreferencesRequest>(
        203, _omitFieldNames ? '' : 'loadUiPreferences',
        subBuilder: $1.LoadUiPreferencesRequest.create)
    ..aOM<$1.UpdateUiPreferencesRequest>(
        204, _omitFieldNames ? '' : 'updateUiPreferences',
        subBuilder: $1.UpdateUiPreferencesRequest.create)
    ..aOM<$1.ApplyTunnelPreferencesRequest>(
        205, _omitFieldNames ? '' : 'applyTunnelPreferences',
        subBuilder: $1.ApplyTunnelPreferencesRequest.create)
    ..aOM<$1.NotificationPermissionStatusRequest>(
        206, _omitFieldNames ? '' : 'getNotificationPermissionStatus',
        subBuilder: $1.NotificationPermissionStatusRequest.create)
    ..aOM<$1.EnsureNotificationPermissionRequest>(
        207, _omitFieldNames ? '' : 'ensureNotificationPermission',
        subBuilder: $1.EnsureNotificationPermissionRequest.create)
    ..aOM<$1.OpenSettingsRequest>(208, _omitFieldNames ? '' : 'openAppSettings',
        subBuilder: $1.OpenSettingsRequest.create)
    ..aOM<DeferredOperationRequest>(
        209, _omitFieldNames ? '' : 'openBatteryOptimizationSettings',
        subBuilder: DeferredOperationRequest.create)
    ..aOM<$1.ExportDiagnosticsRequest>(
        210, _omitFieldNames ? '' : 'exportDiagnostics',
        subBuilder: $1.ExportDiagnosticsRequest.create)
    ..aOM<$1.PickProfileFileRequest>(
        211, _omitFieldNames ? '' : 'pickProfileFile',
        subBuilder: $1.PickProfileFileRequest.create)
    ..aOM<$1.StartTunnelRequest>(212, _omitFieldNames ? '' : 'startTunnel',
        subBuilder: $1.StartTunnelRequest.create)
    ..aOM<$1.StopTunnelRequest>(213, _omitFieldNames ? '' : 'stopTunnel',
        subBuilder: $1.StopTunnelRequest.create)
    ..aOM<$1.TunnelStatusRequest>(214, _omitFieldNames ? '' : 'getTunnelStatus',
        subBuilder: $1.TunnelStatusRequest.create)
    ..aOM<$1.RecoverTunnelSessionRequest>(
        215, _omitFieldNames ? '' : 'recoverTunnelSession',
        subBuilder: $1.RecoverTunnelSessionRequest.create)
    ..aOM<$1.QueryHostCommandRequest>(
        216, _omitFieldNames ? '' : 'queryHostCommand',
        subBuilder: $1.QueryHostCommandRequest.create)
    ..aOM<$1.ListHostCommandsRequest>(
        217, _omitFieldNames ? '' : 'listHostCommands',
        subBuilder: $1.ListHostCommandsRequest.create)
    ..aOM<$1.HostDiagnosticsRequest>(
        218, _omitFieldNames ? '' : 'getHostDiagnostics',
        subBuilder: $1.HostDiagnosticsRequest.create)
    ..aOM<$1.HostSnapshotRequest>(219, _omitFieldNames ? '' : 'getHostSnapshot',
        subBuilder: $1.HostSnapshotRequest.create)
    ..hasRequiredFields = false;

  @$core.Deprecated('Using this can add significant overhead to your binary. '
      'Use [GeneratedMessageGenericExtensions.deepCopy] instead. '
      'Will be removed in next major version')
  ExecuteRequest clone() => ExecuteRequest()..mergeFromMessage(this);
  @$core.Deprecated('Using this can add significant overhead to your binary. '
      'Use [GeneratedMessageGenericExtensions.rebuild] instead. '
      'Will be removed in next major version')
  ExecuteRequest copyWith(void Function(ExecuteRequest) updates) =>
      super.copyWith((message) => updates(message as ExecuteRequest))
          as ExecuteRequest;

  $pb.BuilderInfo get info_ => _i;

  @$core.pragma('dart2js:noInline')
  static ExecuteRequest create() => ExecuteRequest._();
  ExecuteRequest createEmptyInstance() => create();
  static $pb.PbList<ExecuteRequest> createRepeated() =>
      $pb.PbList<ExecuteRequest>();
  @$core.pragma('dart2js:noInline')
  static ExecuteRequest getDefault() => _defaultInstance ??=
      $pb.GeneratedMessage.$_defaultFor<ExecuteRequest>(create);
  static ExecuteRequest? _defaultInstance;

  ExecuteRequest_Operation whichOperation() =>
      _ExecuteRequest_OperationByTag[$_whichOneof(0)]!;
  void clearOperation() => $_clearField($_whichOneof(0));

  @$pb.TagNumber(100)
  InitializeCoreRequest get initializeCore => $_getN(0);
  @$pb.TagNumber(100)
  set initializeCore(InitializeCoreRequest v) {
    $_setField(100, v);
  }

  @$pb.TagNumber(100)
  $core.bool hasInitializeCore() => $_has(0);
  @$pb.TagNumber(100)
  void clearInitializeCore() => $_clearField(100);
  @$pb.TagNumber(100)
  InitializeCoreRequest ensureInitializeCore() => $_ensure(0);

  @$pb.TagNumber(101)
  FlushCoreRequest get flushCore => $_getN(1);
  @$pb.TagNumber(101)
  set flushCore(FlushCoreRequest v) {
    $_setField(101, v);
  }

  @$pb.TagNumber(101)
  $core.bool hasFlushCore() => $_has(1);
  @$pb.TagNumber(101)
  void clearFlushCore() => $_clearField(101);
  @$pb.TagNumber(101)
  FlushCoreRequest ensureFlushCore() => $_ensure(1);

  @$pb.TagNumber(102)
  CloseCoreRequest get closeCore => $_getN(2);
  @$pb.TagNumber(102)
  set closeCore(CloseCoreRequest v) {
    $_setField(102, v);
  }

  @$pb.TagNumber(102)
  $core.bool hasCloseCore() => $_has(2);
  @$pb.TagNumber(102)
  void clearCloseCore() => $_clearField(102);
  @$pb.TagNumber(102)
  CloseCoreRequest ensureCloseCore() => $_ensure(2);

  @$pb.TagNumber(103)
  $1.ImportProfileRequest get importProfile => $_getN(3);
  @$pb.TagNumber(103)
  set importProfile($1.ImportProfileRequest v) {
    $_setField(103, v);
  }

  @$pb.TagNumber(103)
  $core.bool hasImportProfile() => $_has(3);
  @$pb.TagNumber(103)
  void clearImportProfile() => $_clearField(103);
  @$pb.TagNumber(103)
  $1.ImportProfileRequest ensureImportProfile() => $_ensure(3);

  @$pb.TagNumber(104)
  $1.SaveProfileRequest get saveProfile => $_getN(4);
  @$pb.TagNumber(104)
  set saveProfile($1.SaveProfileRequest v) {
    $_setField(104, v);
  }

  @$pb.TagNumber(104)
  $core.bool hasSaveProfile() => $_has(4);
  @$pb.TagNumber(104)
  void clearSaveProfile() => $_clearField(104);
  @$pb.TagNumber(104)
  $1.SaveProfileRequest ensureSaveProfile() => $_ensure(4);

  @$pb.TagNumber(105)
  $1.ListProfilesRequest get listProfiles => $_getN(5);
  @$pb.TagNumber(105)
  set listProfiles($1.ListProfilesRequest v) {
    $_setField(105, v);
  }

  @$pb.TagNumber(105)
  $core.bool hasListProfiles() => $_has(5);
  @$pb.TagNumber(105)
  void clearListProfiles() => $_clearField(105);
  @$pb.TagNumber(105)
  $1.ListProfilesRequest ensureListProfiles() => $_ensure(5);

  @$pb.TagNumber(106)
  $1.ActivateProfileRequest get activateProfile => $_getN(6);
  @$pb.TagNumber(106)
  set activateProfile($1.ActivateProfileRequest v) {
    $_setField(106, v);
  }

  @$pb.TagNumber(106)
  $core.bool hasActivateProfile() => $_has(6);
  @$pb.TagNumber(106)
  void clearActivateProfile() => $_clearField(106);
  @$pb.TagNumber(106)
  $1.ActivateProfileRequest ensureActivateProfile() => $_ensure(6);

  @$pb.TagNumber(107)
  $1.RenameProfileRequest get renameProfile => $_getN(7);
  @$pb.TagNumber(107)
  set renameProfile($1.RenameProfileRequest v) {
    $_setField(107, v);
  }

  @$pb.TagNumber(107)
  $core.bool hasRenameProfile() => $_has(7);
  @$pb.TagNumber(107)
  void clearRenameProfile() => $_clearField(107);
  @$pb.TagNumber(107)
  $1.RenameProfileRequest ensureRenameProfile() => $_ensure(7);

  @$pb.TagNumber(108)
  $1.DeleteProfileRequest get deleteProfile => $_getN(8);
  @$pb.TagNumber(108)
  set deleteProfile($1.DeleteProfileRequest v) {
    $_setField(108, v);
  }

  @$pb.TagNumber(108)
  $core.bool hasDeleteProfile() => $_has(8);
  @$pb.TagNumber(108)
  void clearDeleteProfile() => $_clearField(108);
  @$pb.TagNumber(108)
  $1.DeleteProfileRequest ensureDeleteProfile() => $_ensure(8);

  @$pb.TagNumber(109)
  $1.PrepareTunnelArtifactRequest get prepareTunnelArtifact => $_getN(9);
  @$pb.TagNumber(109)
  set prepareTunnelArtifact($1.PrepareTunnelArtifactRequest v) {
    $_setField(109, v);
  }

  @$pb.TagNumber(109)
  $core.bool hasPrepareTunnelArtifact() => $_has(9);
  @$pb.TagNumber(109)
  void clearPrepareTunnelArtifact() => $_clearField(109);
  @$pb.TagNumber(109)
  $1.PrepareTunnelArtifactRequest ensurePrepareTunnelArtifact() => $_ensure(9);

  @$pb.TagNumber(110)
  $1.RuntimeConfigRequest get getRuntimeConfig => $_getN(10);
  @$pb.TagNumber(110)
  set getRuntimeConfig($1.RuntimeConfigRequest v) {
    $_setField(110, v);
  }

  @$pb.TagNumber(110)
  $core.bool hasGetRuntimeConfig() => $_has(10);
  @$pb.TagNumber(110)
  void clearGetRuntimeConfig() => $_clearField(110);
  @$pb.TagNumber(110)
  $1.RuntimeConfigRequest ensureGetRuntimeConfig() => $_ensure(10);

  @$pb.TagNumber(111)
  $1.UpsertRuntimePolicyRequest get upsertRuntimePolicy => $_getN(11);
  @$pb.TagNumber(111)
  set upsertRuntimePolicy($1.UpsertRuntimePolicyRequest v) {
    $_setField(111, v);
  }

  @$pb.TagNumber(111)
  $core.bool hasUpsertRuntimePolicy() => $_has(11);
  @$pb.TagNumber(111)
  void clearUpsertRuntimePolicy() => $_clearField(111);
  @$pb.TagNumber(111)
  $1.UpsertRuntimePolicyRequest ensureUpsertRuntimePolicy() => $_ensure(11);

  @$pb.TagNumber(112)
  $1.UpsertRuleOverlayRequest get upsertRuleOverlay => $_getN(12);
  @$pb.TagNumber(112)
  set upsertRuleOverlay($1.UpsertRuleOverlayRequest v) {
    $_setField(112, v);
  }

  @$pb.TagNumber(112)
  $core.bool hasUpsertRuleOverlay() => $_has(12);
  @$pb.TagNumber(112)
  void clearUpsertRuleOverlay() => $_clearField(112);
  @$pb.TagNumber(112)
  $1.UpsertRuleOverlayRequest ensureUpsertRuleOverlay() => $_ensure(12);

  @$pb.TagNumber(113)
  $1.DeleteRuleOverlayRequest get deleteRuleOverlay => $_getN(13);
  @$pb.TagNumber(113)
  set deleteRuleOverlay($1.DeleteRuleOverlayRequest v) {
    $_setField(113, v);
  }

  @$pb.TagNumber(113)
  $core.bool hasDeleteRuleOverlay() => $_has(13);
  @$pb.TagNumber(113)
  void clearDeleteRuleOverlay() => $_clearField(113);
  @$pb.TagNumber(113)
  $1.DeleteRuleOverlayRequest ensureDeleteRuleOverlay() => $_ensure(13);

  @$pb.TagNumber(114)
  $1.ClearDecisionCacheRequest get clearDecisionCache => $_getN(14);
  @$pb.TagNumber(114)
  set clearDecisionCache($1.ClearDecisionCacheRequest v) {
    $_setField(114, v);
  }

  @$pb.TagNumber(114)
  $core.bool hasClearDecisionCache() => $_has(14);
  @$pb.TagNumber(114)
  void clearClearDecisionCache() => $_clearField(114);
  @$pb.TagNumber(114)
  $1.ClearDecisionCacheRequest ensureClearDecisionCache() => $_ensure(14);

  @$pb.TagNumber(115)
  $1.RestoreDecisionCacheRequest get restoreDecisionCache => $_getN(15);
  @$pb.TagNumber(115)
  set restoreDecisionCache($1.RestoreDecisionCacheRequest v) {
    $_setField(115, v);
  }

  @$pb.TagNumber(115)
  $core.bool hasRestoreDecisionCache() => $_has(15);
  @$pb.TagNumber(115)
  void clearRestoreDecisionCache() => $_clearField(115);
  @$pb.TagNumber(115)
  $1.RestoreDecisionCacheRequest ensureRestoreDecisionCache() => $_ensure(15);

  @$pb.TagNumber(116)
  $1.ClearRuntimeDiagnosticsRequest get clearRuntimeDiagnostics => $_getN(16);
  @$pb.TagNumber(116)
  set clearRuntimeDiagnostics($1.ClearRuntimeDiagnosticsRequest v) {
    $_setField(116, v);
  }

  @$pb.TagNumber(116)
  $core.bool hasClearRuntimeDiagnostics() => $_has(16);
  @$pb.TagNumber(116)
  void clearClearRuntimeDiagnostics() => $_clearField(116);
  @$pb.TagNumber(116)
  $1.ClearRuntimeDiagnosticsRequest ensureClearRuntimeDiagnostics() =>
      $_ensure(16);

  @$pb.TagNumber(117)
  ReportMetricSamplesRequest get reportMetricSamples => $_getN(17);
  @$pb.TagNumber(117)
  set reportMetricSamples(ReportMetricSamplesRequest v) {
    $_setField(117, v);
  }

  @$pb.TagNumber(117)
  $core.bool hasReportMetricSamples() => $_has(17);
  @$pb.TagNumber(117)
  void clearReportMetricSamples() => $_clearField(117);
  @$pb.TagNumber(117)
  ReportMetricSamplesRequest ensureReportMetricSamples() => $_ensure(17);

  @$pb.TagNumber(118)
  ReportRuntimeObservationsRequest get reportRuntimeObservations => $_getN(18);
  @$pb.TagNumber(118)
  set reportRuntimeObservations(ReportRuntimeObservationsRequest v) {
    $_setField(118, v);
  }

  @$pb.TagNumber(118)
  $core.bool hasReportRuntimeObservations() => $_has(18);
  @$pb.TagNumber(118)
  void clearReportRuntimeObservations() => $_clearField(118);
  @$pb.TagNumber(118)
  ReportRuntimeObservationsRequest ensureReportRuntimeObservations() =>
      $_ensure(18);

  @$pb.TagNumber(119)
  RedactTextRequest get redactText => $_getN(19);
  @$pb.TagNumber(119)
  set redactText(RedactTextRequest v) {
    $_setField(119, v);
  }

  @$pb.TagNumber(119)
  $core.bool hasRedactText() => $_has(19);
  @$pb.TagNumber(119)
  void clearRedactText() => $_clearField(119);
  @$pb.TagNumber(119)
  RedactTextRequest ensureRedactText() => $_ensure(19);

  @$pb.TagNumber(120)
  QueryMutationRequest get queryMutation => $_getN(20);
  @$pb.TagNumber(120)
  set queryMutation(QueryMutationRequest v) {
    $_setField(120, v);
  }

  @$pb.TagNumber(120)
  $core.bool hasQueryMutation() => $_has(20);
  @$pb.TagNumber(120)
  void clearQueryMutation() => $_clearField(120);
  @$pb.TagNumber(120)
  QueryMutationRequest ensureQueryMutation() => $_ensure(20);

  @$pb.TagNumber(121)
  ListMutationsRequest get listMutations => $_getN(21);
  @$pb.TagNumber(121)
  set listMutations(ListMutationsRequest v) {
    $_setField(121, v);
  }

  @$pb.TagNumber(121)
  $core.bool hasListMutations() => $_has(21);
  @$pb.TagNumber(121)
  void clearListMutations() => $_clearField(121);
  @$pb.TagNumber(121)
  ListMutationsRequest ensureListMutations() => $_ensure(21);

  @$pb.TagNumber(122)
  $1.ReconcileExpiredDecisionCachesRequest get reconcileExpiredDecisionCaches =>
      $_getN(22);
  @$pb.TagNumber(122)
  set reconcileExpiredDecisionCaches(
      $1.ReconcileExpiredDecisionCachesRequest v) {
    $_setField(122, v);
  }

  @$pb.TagNumber(122)
  $core.bool hasReconcileExpiredDecisionCaches() => $_has(22);
  @$pb.TagNumber(122)
  void clearReconcileExpiredDecisionCaches() => $_clearField(122);
  @$pb.TagNumber(122)
  $1.ReconcileExpiredDecisionCachesRequest
      ensureReconcileExpiredDecisionCaches() => $_ensure(22);

  @$pb.TagNumber(123)
  PlanRuntimePathsRequest get planRuntimePaths => $_getN(23);
  @$pb.TagNumber(123)
  set planRuntimePaths(PlanRuntimePathsRequest v) {
    $_setField(123, v);
  }

  @$pb.TagNumber(123)
  $core.bool hasPlanRuntimePaths() => $_has(23);
  @$pb.TagNumber(123)
  void clearPlanRuntimePaths() => $_clearField(123);
  @$pb.TagNumber(123)
  PlanRuntimePathsRequest ensurePlanRuntimePaths() => $_ensure(23);

  @$pb.TagNumber(124)
  $1.GetProfileContentRequest get getProfileContent => $_getN(24);
  @$pb.TagNumber(124)
  set getProfileContent($1.GetProfileContentRequest v) {
    $_setField(124, v);
  }

  @$pb.TagNumber(124)
  $core.bool hasGetProfileContent() => $_has(24);
  @$pb.TagNumber(124)
  void clearGetProfileContent() => $_clearField(124);
  @$pb.TagNumber(124)
  $1.GetProfileContentRequest ensureGetProfileContent() => $_ensure(24);

  @$pb.TagNumber(125)
  $1.PutProfileContentRequest get putProfileContent => $_getN(25);
  @$pb.TagNumber(125)
  set putProfileContent($1.PutProfileContentRequest v) {
    $_setField(125, v);
  }

  @$pb.TagNumber(125)
  $core.bool hasPutProfileContent() => $_has(25);
  @$pb.TagNumber(125)
  void clearPutProfileContent() => $_clearField(125);
  @$pb.TagNumber(125)
  $1.PutProfileContentRequest ensurePutProfileContent() => $_ensure(25);

  @$pb.TagNumber(126)
  $1.PreviewProfileArtifactRequest get previewProfileArtifact => $_getN(26);
  @$pb.TagNumber(126)
  set previewProfileArtifact($1.PreviewProfileArtifactRequest v) {
    $_setField(126, v);
  }

  @$pb.TagNumber(126)
  $core.bool hasPreviewProfileArtifact() => $_has(26);
  @$pb.TagNumber(126)
  void clearPreviewProfileArtifact() => $_clearField(126);
  @$pb.TagNumber(126)
  $1.PreviewProfileArtifactRequest ensurePreviewProfileArtifact() =>
      $_ensure(26);

  @$pb.TagNumber(127)
  ListRuntimeObservationsRequest get listRuntimeObservations => $_getN(27);
  @$pb.TagNumber(127)
  set listRuntimeObservations(ListRuntimeObservationsRequest v) {
    $_setField(127, v);
  }

  @$pb.TagNumber(127)
  $core.bool hasListRuntimeObservations() => $_has(27);
  @$pb.TagNumber(127)
  void clearListRuntimeObservations() => $_clearField(127);
  @$pb.TagNumber(127)
  ListRuntimeObservationsRequest ensureListRuntimeObservations() =>
      $_ensure(27);

  @$pb.TagNumber(128)
  ListRuntimeMetricSamplesRequest get listRuntimeMetricSamples => $_getN(28);
  @$pb.TagNumber(128)
  set listRuntimeMetricSamples(ListRuntimeMetricSamplesRequest v) {
    $_setField(128, v);
  }

  @$pb.TagNumber(128)
  $core.bool hasListRuntimeMetricSamples() => $_has(28);
  @$pb.TagNumber(128)
  void clearListRuntimeMetricSamples() => $_clearField(128);
  @$pb.TagNumber(128)
  ListRuntimeMetricSamplesRequest ensureListRuntimeMetricSamples() =>
      $_ensure(28);

  @$pb.TagNumber(129)
  ListRuntimeChangesRequest get listRuntimeChanges => $_getN(29);
  @$pb.TagNumber(129)
  set listRuntimeChanges(ListRuntimeChangesRequest v) {
    $_setField(129, v);
  }

  @$pb.TagNumber(129)
  $core.bool hasListRuntimeChanges() => $_has(29);
  @$pb.TagNumber(129)
  void clearListRuntimeChanges() => $_clearField(129);
  @$pb.TagNumber(129)
  ListRuntimeChangesRequest ensureListRuntimeChanges() => $_ensure(29);

  @$pb.TagNumber(130)
  $1.GetProfileDetailRequest get getProfileDetail => $_getN(30);
  @$pb.TagNumber(130)
  set getProfileDetail($1.GetProfileDetailRequest v) {
    $_setField(130, v);
  }

  @$pb.TagNumber(130)
  $core.bool hasGetProfileDetail() => $_has(30);
  @$pb.TagNumber(130)
  void clearGetProfileDetail() => $_clearField(130);
  @$pb.TagNumber(130)
  $1.GetProfileDetailRequest ensureGetProfileDetail() => $_ensure(30);

  @$pb.TagNumber(131)
  $1.ListBuiltInPoliciesRequest get listBuiltInPolicies => $_getN(31);
  @$pb.TagNumber(131)
  set listBuiltInPolicies($1.ListBuiltInPoliciesRequest v) {
    $_setField(131, v);
  }

  @$pb.TagNumber(131)
  $core.bool hasListBuiltInPolicies() => $_has(31);
  @$pb.TagNumber(131)
  void clearListBuiltInPolicies() => $_clearField(131);
  @$pb.TagNumber(131)
  $1.ListBuiltInPoliciesRequest ensureListBuiltInPolicies() => $_ensure(31);

  @$pb.TagNumber(132)
  $1.AdoptLegacyRoutingPolicyAuthorityRequest
      get adoptLegacyRoutingPolicyAuthority => $_getN(32);
  @$pb.TagNumber(132)
  set adoptLegacyRoutingPolicyAuthority(
      $1.AdoptLegacyRoutingPolicyAuthorityRequest v) {
    $_setField(132, v);
  }

  @$pb.TagNumber(132)
  $core.bool hasAdoptLegacyRoutingPolicyAuthority() => $_has(32);
  @$pb.TagNumber(132)
  void clearAdoptLegacyRoutingPolicyAuthority() => $_clearField(132);
  @$pb.TagNumber(132)
  $1.AdoptLegacyRoutingPolicyAuthorityRequest
      ensureAdoptLegacyRoutingPolicyAuthority() => $_ensure(32);

  @$pb.TagNumber(133)
  BuildRoutePlanSnapshotRequest get buildRoutePlanSnapshot => $_getN(33);
  @$pb.TagNumber(133)
  set buildRoutePlanSnapshot(BuildRoutePlanSnapshotRequest v) {
    $_setField(133, v);
  }

  @$pb.TagNumber(133)
  $core.bool hasBuildRoutePlanSnapshot() => $_has(33);
  @$pb.TagNumber(133)
  void clearBuildRoutePlanSnapshot() => $_clearField(133);
  @$pb.TagNumber(133)
  BuildRoutePlanSnapshotRequest ensureBuildRoutePlanSnapshot() => $_ensure(33);

  @$pb.TagNumber(200)
  $1.ReportUiHeartbeatRequest get reportUiHeartbeat => $_getN(34);
  @$pb.TagNumber(200)
  set reportUiHeartbeat($1.ReportUiHeartbeatRequest v) {
    $_setField(200, v);
  }

  @$pb.TagNumber(200)
  $core.bool hasReportUiHeartbeat() => $_has(34);
  @$pb.TagNumber(200)
  void clearReportUiHeartbeat() => $_clearField(200);
  @$pb.TagNumber(200)
  $1.ReportUiHeartbeatRequest ensureReportUiHeartbeat() => $_ensure(34);

  @$pb.TagNumber(201)
  $1.ReportUiSessionEndRequest get reportUiSessionEnd => $_getN(35);
  @$pb.TagNumber(201)
  set reportUiSessionEnd($1.ReportUiSessionEndRequest v) {
    $_setField(201, v);
  }

  @$pb.TagNumber(201)
  $core.bool hasReportUiSessionEnd() => $_has(35);
  @$pb.TagNumber(201)
  void clearReportUiSessionEnd() => $_clearField(201);
  @$pb.TagNumber(201)
  $1.ReportUiSessionEndRequest ensureReportUiSessionEnd() => $_ensure(35);

  @$pb.TagNumber(202)
  $1.ProbePathsRequest get probePaths => $_getN(36);
  @$pb.TagNumber(202)
  set probePaths($1.ProbePathsRequest v) {
    $_setField(202, v);
  }

  @$pb.TagNumber(202)
  $core.bool hasProbePaths() => $_has(36);
  @$pb.TagNumber(202)
  void clearProbePaths() => $_clearField(202);
  @$pb.TagNumber(202)
  $1.ProbePathsRequest ensureProbePaths() => $_ensure(36);

  @$pb.TagNumber(203)
  $1.LoadUiPreferencesRequest get loadUiPreferences => $_getN(37);
  @$pb.TagNumber(203)
  set loadUiPreferences($1.LoadUiPreferencesRequest v) {
    $_setField(203, v);
  }

  @$pb.TagNumber(203)
  $core.bool hasLoadUiPreferences() => $_has(37);
  @$pb.TagNumber(203)
  void clearLoadUiPreferences() => $_clearField(203);
  @$pb.TagNumber(203)
  $1.LoadUiPreferencesRequest ensureLoadUiPreferences() => $_ensure(37);

  @$pb.TagNumber(204)
  $1.UpdateUiPreferencesRequest get updateUiPreferences => $_getN(38);
  @$pb.TagNumber(204)
  set updateUiPreferences($1.UpdateUiPreferencesRequest v) {
    $_setField(204, v);
  }

  @$pb.TagNumber(204)
  $core.bool hasUpdateUiPreferences() => $_has(38);
  @$pb.TagNumber(204)
  void clearUpdateUiPreferences() => $_clearField(204);
  @$pb.TagNumber(204)
  $1.UpdateUiPreferencesRequest ensureUpdateUiPreferences() => $_ensure(38);

  @$pb.TagNumber(205)
  $1.ApplyTunnelPreferencesRequest get applyTunnelPreferences => $_getN(39);
  @$pb.TagNumber(205)
  set applyTunnelPreferences($1.ApplyTunnelPreferencesRequest v) {
    $_setField(205, v);
  }

  @$pb.TagNumber(205)
  $core.bool hasApplyTunnelPreferences() => $_has(39);
  @$pb.TagNumber(205)
  void clearApplyTunnelPreferences() => $_clearField(205);
  @$pb.TagNumber(205)
  $1.ApplyTunnelPreferencesRequest ensureApplyTunnelPreferences() =>
      $_ensure(39);

  @$pb.TagNumber(206)
  $1.NotificationPermissionStatusRequest get getNotificationPermissionStatus =>
      $_getN(40);
  @$pb.TagNumber(206)
  set getNotificationPermissionStatus(
      $1.NotificationPermissionStatusRequest v) {
    $_setField(206, v);
  }

  @$pb.TagNumber(206)
  $core.bool hasGetNotificationPermissionStatus() => $_has(40);
  @$pb.TagNumber(206)
  void clearGetNotificationPermissionStatus() => $_clearField(206);
  @$pb.TagNumber(206)
  $1.NotificationPermissionStatusRequest
      ensureGetNotificationPermissionStatus() => $_ensure(40);

  @$pb.TagNumber(207)
  $1.EnsureNotificationPermissionRequest get ensureNotificationPermission =>
      $_getN(41);
  @$pb.TagNumber(207)
  set ensureNotificationPermission($1.EnsureNotificationPermissionRequest v) {
    $_setField(207, v);
  }

  @$pb.TagNumber(207)
  $core.bool hasEnsureNotificationPermission() => $_has(41);
  @$pb.TagNumber(207)
  void clearEnsureNotificationPermission() => $_clearField(207);
  @$pb.TagNumber(207)
  $1.EnsureNotificationPermissionRequest ensureEnsureNotificationPermission() =>
      $_ensure(41);

  @$pb.TagNumber(208)
  $1.OpenSettingsRequest get openAppSettings => $_getN(42);
  @$pb.TagNumber(208)
  set openAppSettings($1.OpenSettingsRequest v) {
    $_setField(208, v);
  }

  @$pb.TagNumber(208)
  $core.bool hasOpenAppSettings() => $_has(42);
  @$pb.TagNumber(208)
  void clearOpenAppSettings() => $_clearField(208);
  @$pb.TagNumber(208)
  $1.OpenSettingsRequest ensureOpenAppSettings() => $_ensure(42);

  @$pb.TagNumber(209)
  DeferredOperationRequest get openBatteryOptimizationSettings => $_getN(43);
  @$pb.TagNumber(209)
  set openBatteryOptimizationSettings(DeferredOperationRequest v) {
    $_setField(209, v);
  }

  @$pb.TagNumber(209)
  $core.bool hasOpenBatteryOptimizationSettings() => $_has(43);
  @$pb.TagNumber(209)
  void clearOpenBatteryOptimizationSettings() => $_clearField(209);
  @$pb.TagNumber(209)
  DeferredOperationRequest ensureOpenBatteryOptimizationSettings() =>
      $_ensure(43);

  @$pb.TagNumber(210)
  $1.ExportDiagnosticsRequest get exportDiagnostics => $_getN(44);
  @$pb.TagNumber(210)
  set exportDiagnostics($1.ExportDiagnosticsRequest v) {
    $_setField(210, v);
  }

  @$pb.TagNumber(210)
  $core.bool hasExportDiagnostics() => $_has(44);
  @$pb.TagNumber(210)
  void clearExportDiagnostics() => $_clearField(210);
  @$pb.TagNumber(210)
  $1.ExportDiagnosticsRequest ensureExportDiagnostics() => $_ensure(44);

  @$pb.TagNumber(211)
  $1.PickProfileFileRequest get pickProfileFile => $_getN(45);
  @$pb.TagNumber(211)
  set pickProfileFile($1.PickProfileFileRequest v) {
    $_setField(211, v);
  }

  @$pb.TagNumber(211)
  $core.bool hasPickProfileFile() => $_has(45);
  @$pb.TagNumber(211)
  void clearPickProfileFile() => $_clearField(211);
  @$pb.TagNumber(211)
  $1.PickProfileFileRequest ensurePickProfileFile() => $_ensure(45);

  @$pb.TagNumber(212)
  $1.StartTunnelRequest get startTunnel => $_getN(46);
  @$pb.TagNumber(212)
  set startTunnel($1.StartTunnelRequest v) {
    $_setField(212, v);
  }

  @$pb.TagNumber(212)
  $core.bool hasStartTunnel() => $_has(46);
  @$pb.TagNumber(212)
  void clearStartTunnel() => $_clearField(212);
  @$pb.TagNumber(212)
  $1.StartTunnelRequest ensureStartTunnel() => $_ensure(46);

  @$pb.TagNumber(213)
  $1.StopTunnelRequest get stopTunnel => $_getN(47);
  @$pb.TagNumber(213)
  set stopTunnel($1.StopTunnelRequest v) {
    $_setField(213, v);
  }

  @$pb.TagNumber(213)
  $core.bool hasStopTunnel() => $_has(47);
  @$pb.TagNumber(213)
  void clearStopTunnel() => $_clearField(213);
  @$pb.TagNumber(213)
  $1.StopTunnelRequest ensureStopTunnel() => $_ensure(47);

  @$pb.TagNumber(214)
  $1.TunnelStatusRequest get getTunnelStatus => $_getN(48);
  @$pb.TagNumber(214)
  set getTunnelStatus($1.TunnelStatusRequest v) {
    $_setField(214, v);
  }

  @$pb.TagNumber(214)
  $core.bool hasGetTunnelStatus() => $_has(48);
  @$pb.TagNumber(214)
  void clearGetTunnelStatus() => $_clearField(214);
  @$pb.TagNumber(214)
  $1.TunnelStatusRequest ensureGetTunnelStatus() => $_ensure(48);

  @$pb.TagNumber(215)
  $1.RecoverTunnelSessionRequest get recoverTunnelSession => $_getN(49);
  @$pb.TagNumber(215)
  set recoverTunnelSession($1.RecoverTunnelSessionRequest v) {
    $_setField(215, v);
  }

  @$pb.TagNumber(215)
  $core.bool hasRecoverTunnelSession() => $_has(49);
  @$pb.TagNumber(215)
  void clearRecoverTunnelSession() => $_clearField(215);
  @$pb.TagNumber(215)
  $1.RecoverTunnelSessionRequest ensureRecoverTunnelSession() => $_ensure(49);

  @$pb.TagNumber(216)
  $1.QueryHostCommandRequest get queryHostCommand => $_getN(50);
  @$pb.TagNumber(216)
  set queryHostCommand($1.QueryHostCommandRequest v) {
    $_setField(216, v);
  }

  @$pb.TagNumber(216)
  $core.bool hasQueryHostCommand() => $_has(50);
  @$pb.TagNumber(216)
  void clearQueryHostCommand() => $_clearField(216);
  @$pb.TagNumber(216)
  $1.QueryHostCommandRequest ensureQueryHostCommand() => $_ensure(50);

  @$pb.TagNumber(217)
  $1.ListHostCommandsRequest get listHostCommands => $_getN(51);
  @$pb.TagNumber(217)
  set listHostCommands($1.ListHostCommandsRequest v) {
    $_setField(217, v);
  }

  @$pb.TagNumber(217)
  $core.bool hasListHostCommands() => $_has(51);
  @$pb.TagNumber(217)
  void clearListHostCommands() => $_clearField(217);
  @$pb.TagNumber(217)
  $1.ListHostCommandsRequest ensureListHostCommands() => $_ensure(51);

  @$pb.TagNumber(218)
  $1.HostDiagnosticsRequest get getHostDiagnostics => $_getN(52);
  @$pb.TagNumber(218)
  set getHostDiagnostics($1.HostDiagnosticsRequest v) {
    $_setField(218, v);
  }

  @$pb.TagNumber(218)
  $core.bool hasGetHostDiagnostics() => $_has(52);
  @$pb.TagNumber(218)
  void clearGetHostDiagnostics() => $_clearField(218);
  @$pb.TagNumber(218)
  $1.HostDiagnosticsRequest ensureGetHostDiagnostics() => $_ensure(52);

  @$pb.TagNumber(219)
  $1.HostSnapshotRequest get getHostSnapshot => $_getN(53);
  @$pb.TagNumber(219)
  set getHostSnapshot($1.HostSnapshotRequest v) {
    $_setField(219, v);
  }

  @$pb.TagNumber(219)
  $core.bool hasGetHostSnapshot() => $_has(53);
  @$pb.TagNumber(219)
  void clearGetHostSnapshot() => $_clearField(219);
  @$pb.TagNumber(219)
  $1.HostSnapshotRequest ensureGetHostSnapshot() => $_ensure(53);
}

enum ExecuteResponse_Result {
  initializeCore,
  flushCore,
  closeCore,
  importProfile,
  saveProfile,
  listProfiles,
  activateProfile,
  renameProfile,
  deleteProfile,
  prepareTunnelArtifact,
  getRuntimeConfig,
  upsertRuntimePolicy,
  upsertRuleOverlay,
  deleteRuleOverlay,
  clearDecisionCache,
  restoreDecisionCache,
  clearRuntimeDiagnostics,
  reportMetricSamples,
  reportRuntimeObservations,
  redactText,
  queryMutation,
  listMutations,
  reconcileExpiredDecisionCaches,
  planRuntimePaths,
  getProfileContent,
  putProfileContent,
  previewProfileArtifact,
  listRuntimeObservations,
  listRuntimeMetricSamples,
  listRuntimeChanges,
  getProfileDetail,
  listBuiltInPolicies,
  adoptLegacyRoutingPolicyAuthority,
  buildRoutePlanSnapshot,
  reportUiHeartbeat,
  reportUiSessionEnd,
  probePaths,
  loadUiPreferences,
  updateUiPreferences,
  applyTunnelPreferences,
  getNotificationPermissionStatus,
  ensureNotificationPermission,
  openAppSettings,
  openBatteryOptimizationSettings,
  exportDiagnostics,
  pickProfileFile,
  startTunnel,
  stopTunnel,
  getTunnelStatus,
  recoverTunnelSession,
  queryHostCommand,
  listHostCommands,
  getHostDiagnostics,
  getHostSnapshot,
  notSet
}

class ExecuteResponse extends $pb.GeneratedMessage {
  factory ExecuteResponse({
    CoreLifecycleResponse? initializeCore,
    CoreLifecycleResponse? flushCore,
    CoreLifecycleResponse? closeCore,
    $1.ImportProfileResponse? importProfile,
    $1.SaveProfileResponse? saveProfile,
    $1.ListProfilesResponse? listProfiles,
    $1.ActivateProfileResponse? activateProfile,
    $1.RenameProfileResponse? renameProfile,
    $1.DeleteProfileResponse? deleteProfile,
    $1.PrepareTunnelArtifactResponse? prepareTunnelArtifact,
    $1.RuntimeConfigResponse? getRuntimeConfig,
    $1.RuntimeMutationResponse? upsertRuntimePolicy,
    $1.RuntimeMutationResponse? upsertRuleOverlay,
    $1.RuntimeMutationResponse? deleteRuleOverlay,
    $1.RuntimeMutationResponse? clearDecisionCache,
    $1.RuntimeMutationResponse? restoreDecisionCache,
    $1.RuntimeMutationResponse? clearRuntimeDiagnostics,
    ReportMetricSamplesResponse? reportMetricSamples,
    ReportRuntimeObservationsResponse? reportRuntimeObservations,
    RedactTextResponse? redactText,
    QueryMutationResponse? queryMutation,
    ListMutationsResponse? listMutations,
    $1.ReconcileExpiredDecisionCachesResponse? reconcileExpiredDecisionCaches,
    PlanRuntimePathsResponse? planRuntimePaths,
    $1.GetProfileContentResponse? getProfileContent,
    $1.PutProfileContentResponse? putProfileContent,
    $1.PreviewProfileArtifactResponse? previewProfileArtifact,
    ListRuntimeObservationsResponse? listRuntimeObservations,
    ListRuntimeMetricSamplesResponse? listRuntimeMetricSamples,
    ListRuntimeChangesResponse? listRuntimeChanges,
    $1.GetProfileDetailResponse? getProfileDetail,
    $1.ListBuiltInPoliciesResponse? listBuiltInPolicies,
    $1.AdoptLegacyRoutingPolicyAuthorityResponse?
        adoptLegacyRoutingPolicyAuthority,
    BuildRoutePlanSnapshotResponse? buildRoutePlanSnapshot,
    $1.ReportUiHeartbeatResponse? reportUiHeartbeat,
    $1.ReportUiSessionEndResponse? reportUiSessionEnd,
    $1.ProbePathsResponse? probePaths,
    $1.LoadUiPreferencesResponse? loadUiPreferences,
    $1.UpdateUiPreferencesResponse? updateUiPreferences,
    $1.ApplyTunnelPreferencesResponse? applyTunnelPreferences,
    $1.NotificationPermissionStatusResponse? getNotificationPermissionStatus,
    $1.EnsureNotificationPermissionResponse? ensureNotificationPermission,
    $1.OpenSettingsResponse? openAppSettings,
    DeferredOperationResponse? openBatteryOptimizationSettings,
    $1.ExportDiagnosticsResponse? exportDiagnostics,
    $1.PickProfileFileResponse? pickProfileFile,
    $1.StartTunnelResponse? startTunnel,
    $1.StopTunnelResponse? stopTunnel,
    $1.TunnelStatusResponse? getTunnelStatus,
    $1.RecoverTunnelSessionResponse? recoverTunnelSession,
    $1.QueryHostCommandResponse? queryHostCommand,
    $1.ListHostCommandsResponse? listHostCommands,
    $1.HostDiagnosticsResponse? getHostDiagnostics,
    $1.HostSnapshotResponse? getHostSnapshot,
  }) {
    final $result = create();
    if (initializeCore != null) {
      $result.initializeCore = initializeCore;
    }
    if (flushCore != null) {
      $result.flushCore = flushCore;
    }
    if (closeCore != null) {
      $result.closeCore = closeCore;
    }
    if (importProfile != null) {
      $result.importProfile = importProfile;
    }
    if (saveProfile != null) {
      $result.saveProfile = saveProfile;
    }
    if (listProfiles != null) {
      $result.listProfiles = listProfiles;
    }
    if (activateProfile != null) {
      $result.activateProfile = activateProfile;
    }
    if (renameProfile != null) {
      $result.renameProfile = renameProfile;
    }
    if (deleteProfile != null) {
      $result.deleteProfile = deleteProfile;
    }
    if (prepareTunnelArtifact != null) {
      $result.prepareTunnelArtifact = prepareTunnelArtifact;
    }
    if (getRuntimeConfig != null) {
      $result.getRuntimeConfig = getRuntimeConfig;
    }
    if (upsertRuntimePolicy != null) {
      $result.upsertRuntimePolicy = upsertRuntimePolicy;
    }
    if (upsertRuleOverlay != null) {
      $result.upsertRuleOverlay = upsertRuleOverlay;
    }
    if (deleteRuleOverlay != null) {
      $result.deleteRuleOverlay = deleteRuleOverlay;
    }
    if (clearDecisionCache != null) {
      $result.clearDecisionCache = clearDecisionCache;
    }
    if (restoreDecisionCache != null) {
      $result.restoreDecisionCache = restoreDecisionCache;
    }
    if (clearRuntimeDiagnostics != null) {
      $result.clearRuntimeDiagnostics = clearRuntimeDiagnostics;
    }
    if (reportMetricSamples != null) {
      $result.reportMetricSamples = reportMetricSamples;
    }
    if (reportRuntimeObservations != null) {
      $result.reportRuntimeObservations = reportRuntimeObservations;
    }
    if (redactText != null) {
      $result.redactText = redactText;
    }
    if (queryMutation != null) {
      $result.queryMutation = queryMutation;
    }
    if (listMutations != null) {
      $result.listMutations = listMutations;
    }
    if (reconcileExpiredDecisionCaches != null) {
      $result.reconcileExpiredDecisionCaches = reconcileExpiredDecisionCaches;
    }
    if (planRuntimePaths != null) {
      $result.planRuntimePaths = planRuntimePaths;
    }
    if (getProfileContent != null) {
      $result.getProfileContent = getProfileContent;
    }
    if (putProfileContent != null) {
      $result.putProfileContent = putProfileContent;
    }
    if (previewProfileArtifact != null) {
      $result.previewProfileArtifact = previewProfileArtifact;
    }
    if (listRuntimeObservations != null) {
      $result.listRuntimeObservations = listRuntimeObservations;
    }
    if (listRuntimeMetricSamples != null) {
      $result.listRuntimeMetricSamples = listRuntimeMetricSamples;
    }
    if (listRuntimeChanges != null) {
      $result.listRuntimeChanges = listRuntimeChanges;
    }
    if (getProfileDetail != null) {
      $result.getProfileDetail = getProfileDetail;
    }
    if (listBuiltInPolicies != null) {
      $result.listBuiltInPolicies = listBuiltInPolicies;
    }
    if (adoptLegacyRoutingPolicyAuthority != null) {
      $result.adoptLegacyRoutingPolicyAuthority =
          adoptLegacyRoutingPolicyAuthority;
    }
    if (buildRoutePlanSnapshot != null) {
      $result.buildRoutePlanSnapshot = buildRoutePlanSnapshot;
    }
    if (reportUiHeartbeat != null) {
      $result.reportUiHeartbeat = reportUiHeartbeat;
    }
    if (reportUiSessionEnd != null) {
      $result.reportUiSessionEnd = reportUiSessionEnd;
    }
    if (probePaths != null) {
      $result.probePaths = probePaths;
    }
    if (loadUiPreferences != null) {
      $result.loadUiPreferences = loadUiPreferences;
    }
    if (updateUiPreferences != null) {
      $result.updateUiPreferences = updateUiPreferences;
    }
    if (applyTunnelPreferences != null) {
      $result.applyTunnelPreferences = applyTunnelPreferences;
    }
    if (getNotificationPermissionStatus != null) {
      $result.getNotificationPermissionStatus = getNotificationPermissionStatus;
    }
    if (ensureNotificationPermission != null) {
      $result.ensureNotificationPermission = ensureNotificationPermission;
    }
    if (openAppSettings != null) {
      $result.openAppSettings = openAppSettings;
    }
    if (openBatteryOptimizationSettings != null) {
      $result.openBatteryOptimizationSettings = openBatteryOptimizationSettings;
    }
    if (exportDiagnostics != null) {
      $result.exportDiagnostics = exportDiagnostics;
    }
    if (pickProfileFile != null) {
      $result.pickProfileFile = pickProfileFile;
    }
    if (startTunnel != null) {
      $result.startTunnel = startTunnel;
    }
    if (stopTunnel != null) {
      $result.stopTunnel = stopTunnel;
    }
    if (getTunnelStatus != null) {
      $result.getTunnelStatus = getTunnelStatus;
    }
    if (recoverTunnelSession != null) {
      $result.recoverTunnelSession = recoverTunnelSession;
    }
    if (queryHostCommand != null) {
      $result.queryHostCommand = queryHostCommand;
    }
    if (listHostCommands != null) {
      $result.listHostCommands = listHostCommands;
    }
    if (getHostDiagnostics != null) {
      $result.getHostDiagnostics = getHostDiagnostics;
    }
    if (getHostSnapshot != null) {
      $result.getHostSnapshot = getHostSnapshot;
    }
    return $result;
  }
  ExecuteResponse._() : super();
  factory ExecuteResponse.fromBuffer($core.List<$core.int> i,
          [$pb.ExtensionRegistry r = $pb.ExtensionRegistry.EMPTY]) =>
      create()..mergeFromBuffer(i, r);
  factory ExecuteResponse.fromJson($core.String i,
          [$pb.ExtensionRegistry r = $pb.ExtensionRegistry.EMPTY]) =>
      create()..mergeFromJson(i, r);

  static const $core.Map<$core.int, ExecuteResponse_Result>
      _ExecuteResponse_ResultByTag = {
    100: ExecuteResponse_Result.initializeCore,
    101: ExecuteResponse_Result.flushCore,
    102: ExecuteResponse_Result.closeCore,
    103: ExecuteResponse_Result.importProfile,
    104: ExecuteResponse_Result.saveProfile,
    105: ExecuteResponse_Result.listProfiles,
    106: ExecuteResponse_Result.activateProfile,
    107: ExecuteResponse_Result.renameProfile,
    108: ExecuteResponse_Result.deleteProfile,
    109: ExecuteResponse_Result.prepareTunnelArtifact,
    110: ExecuteResponse_Result.getRuntimeConfig,
    111: ExecuteResponse_Result.upsertRuntimePolicy,
    112: ExecuteResponse_Result.upsertRuleOverlay,
    113: ExecuteResponse_Result.deleteRuleOverlay,
    114: ExecuteResponse_Result.clearDecisionCache,
    115: ExecuteResponse_Result.restoreDecisionCache,
    116: ExecuteResponse_Result.clearRuntimeDiagnostics,
    117: ExecuteResponse_Result.reportMetricSamples,
    118: ExecuteResponse_Result.reportRuntimeObservations,
    119: ExecuteResponse_Result.redactText,
    120: ExecuteResponse_Result.queryMutation,
    121: ExecuteResponse_Result.listMutations,
    122: ExecuteResponse_Result.reconcileExpiredDecisionCaches,
    123: ExecuteResponse_Result.planRuntimePaths,
    124: ExecuteResponse_Result.getProfileContent,
    125: ExecuteResponse_Result.putProfileContent,
    126: ExecuteResponse_Result.previewProfileArtifact,
    127: ExecuteResponse_Result.listRuntimeObservations,
    128: ExecuteResponse_Result.listRuntimeMetricSamples,
    129: ExecuteResponse_Result.listRuntimeChanges,
    130: ExecuteResponse_Result.getProfileDetail,
    131: ExecuteResponse_Result.listBuiltInPolicies,
    132: ExecuteResponse_Result.adoptLegacyRoutingPolicyAuthority,
    133: ExecuteResponse_Result.buildRoutePlanSnapshot,
    200: ExecuteResponse_Result.reportUiHeartbeat,
    201: ExecuteResponse_Result.reportUiSessionEnd,
    202: ExecuteResponse_Result.probePaths,
    203: ExecuteResponse_Result.loadUiPreferences,
    204: ExecuteResponse_Result.updateUiPreferences,
    205: ExecuteResponse_Result.applyTunnelPreferences,
    206: ExecuteResponse_Result.getNotificationPermissionStatus,
    207: ExecuteResponse_Result.ensureNotificationPermission,
    208: ExecuteResponse_Result.openAppSettings,
    209: ExecuteResponse_Result.openBatteryOptimizationSettings,
    210: ExecuteResponse_Result.exportDiagnostics,
    211: ExecuteResponse_Result.pickProfileFile,
    212: ExecuteResponse_Result.startTunnel,
    213: ExecuteResponse_Result.stopTunnel,
    214: ExecuteResponse_Result.getTunnelStatus,
    215: ExecuteResponse_Result.recoverTunnelSession,
    216: ExecuteResponse_Result.queryHostCommand,
    217: ExecuteResponse_Result.listHostCommands,
    218: ExecuteResponse_Result.getHostDiagnostics,
    219: ExecuteResponse_Result.getHostSnapshot,
    0: ExecuteResponse_Result.notSet
  };
  static final $pb.BuilderInfo _i = $pb.BuilderInfo(
      _omitMessageNames ? '' : 'ExecuteResponse',
      package: const $pb.PackageName(_omitMessageNames ? '' : 'netpilot.v1'),
      createEmptyInstance: create)
    ..oo(0, [
      100,
      101,
      102,
      103,
      104,
      105,
      106,
      107,
      108,
      109,
      110,
      111,
      112,
      113,
      114,
      115,
      116,
      117,
      118,
      119,
      120,
      121,
      122,
      123,
      124,
      125,
      126,
      127,
      128,
      129,
      130,
      131,
      132,
      133,
      200,
      201,
      202,
      203,
      204,
      205,
      206,
      207,
      208,
      209,
      210,
      211,
      212,
      213,
      214,
      215,
      216,
      217,
      218,
      219
    ])
    ..aOM<CoreLifecycleResponse>(100, _omitFieldNames ? '' : 'initializeCore',
        subBuilder: CoreLifecycleResponse.create)
    ..aOM<CoreLifecycleResponse>(101, _omitFieldNames ? '' : 'flushCore',
        subBuilder: CoreLifecycleResponse.create)
    ..aOM<CoreLifecycleResponse>(102, _omitFieldNames ? '' : 'closeCore',
        subBuilder: CoreLifecycleResponse.create)
    ..aOM<$1.ImportProfileResponse>(103, _omitFieldNames ? '' : 'importProfile',
        subBuilder: $1.ImportProfileResponse.create)
    ..aOM<$1.SaveProfileResponse>(104, _omitFieldNames ? '' : 'saveProfile',
        subBuilder: $1.SaveProfileResponse.create)
    ..aOM<$1.ListProfilesResponse>(105, _omitFieldNames ? '' : 'listProfiles',
        subBuilder: $1.ListProfilesResponse.create)
    ..aOM<$1.ActivateProfileResponse>(
        106, _omitFieldNames ? '' : 'activateProfile',
        subBuilder: $1.ActivateProfileResponse.create)
    ..aOM<$1.RenameProfileResponse>(107, _omitFieldNames ? '' : 'renameProfile',
        subBuilder: $1.RenameProfileResponse.create)
    ..aOM<$1.DeleteProfileResponse>(108, _omitFieldNames ? '' : 'deleteProfile',
        subBuilder: $1.DeleteProfileResponse.create)
    ..aOM<$1.PrepareTunnelArtifactResponse>(
        109, _omitFieldNames ? '' : 'prepareTunnelArtifact',
        subBuilder: $1.PrepareTunnelArtifactResponse.create)
    ..aOM<$1.RuntimeConfigResponse>(
        110, _omitFieldNames ? '' : 'getRuntimeConfig',
        subBuilder: $1.RuntimeConfigResponse.create)
    ..aOM<$1.RuntimeMutationResponse>(
        111, _omitFieldNames ? '' : 'upsertRuntimePolicy',
        subBuilder: $1.RuntimeMutationResponse.create)
    ..aOM<$1.RuntimeMutationResponse>(
        112, _omitFieldNames ? '' : 'upsertRuleOverlay',
        subBuilder: $1.RuntimeMutationResponse.create)
    ..aOM<$1.RuntimeMutationResponse>(
        113, _omitFieldNames ? '' : 'deleteRuleOverlay',
        subBuilder: $1.RuntimeMutationResponse.create)
    ..aOM<$1.RuntimeMutationResponse>(
        114, _omitFieldNames ? '' : 'clearDecisionCache',
        subBuilder: $1.RuntimeMutationResponse.create)
    ..aOM<$1.RuntimeMutationResponse>(
        115, _omitFieldNames ? '' : 'restoreDecisionCache',
        subBuilder: $1.RuntimeMutationResponse.create)
    ..aOM<$1.RuntimeMutationResponse>(
        116, _omitFieldNames ? '' : 'clearRuntimeDiagnostics',
        subBuilder: $1.RuntimeMutationResponse.create)
    ..aOM<ReportMetricSamplesResponse>(
        117, _omitFieldNames ? '' : 'reportMetricSamples',
        subBuilder: ReportMetricSamplesResponse.create)
    ..aOM<ReportRuntimeObservationsResponse>(
        118, _omitFieldNames ? '' : 'reportRuntimeObservations',
        subBuilder: ReportRuntimeObservationsResponse.create)
    ..aOM<RedactTextResponse>(119, _omitFieldNames ? '' : 'redactText',
        subBuilder: RedactTextResponse.create)
    ..aOM<QueryMutationResponse>(120, _omitFieldNames ? '' : 'queryMutation',
        subBuilder: QueryMutationResponse.create)
    ..aOM<ListMutationsResponse>(121, _omitFieldNames ? '' : 'listMutations',
        subBuilder: ListMutationsResponse.create)
    ..aOM<$1.ReconcileExpiredDecisionCachesResponse>(
        122, _omitFieldNames ? '' : 'reconcileExpiredDecisionCaches',
        subBuilder: $1.ReconcileExpiredDecisionCachesResponse.create)
    ..aOM<PlanRuntimePathsResponse>(
        123, _omitFieldNames ? '' : 'planRuntimePaths',
        subBuilder: PlanRuntimePathsResponse.create)
    ..aOM<$1.GetProfileContentResponse>(
        124, _omitFieldNames ? '' : 'getProfileContent',
        subBuilder: $1.GetProfileContentResponse.create)
    ..aOM<$1.PutProfileContentResponse>(
        125, _omitFieldNames ? '' : 'putProfileContent',
        subBuilder: $1.PutProfileContentResponse.create)
    ..aOM<$1.PreviewProfileArtifactResponse>(
        126, _omitFieldNames ? '' : 'previewProfileArtifact',
        subBuilder: $1.PreviewProfileArtifactResponse.create)
    ..aOM<ListRuntimeObservationsResponse>(
        127, _omitFieldNames ? '' : 'listRuntimeObservations',
        subBuilder: ListRuntimeObservationsResponse.create)
    ..aOM<ListRuntimeMetricSamplesResponse>(
        128, _omitFieldNames ? '' : 'listRuntimeMetricSamples',
        subBuilder: ListRuntimeMetricSamplesResponse.create)
    ..aOM<ListRuntimeChangesResponse>(
        129, _omitFieldNames ? '' : 'listRuntimeChanges',
        subBuilder: ListRuntimeChangesResponse.create)
    ..aOM<$1.GetProfileDetailResponse>(
        130, _omitFieldNames ? '' : 'getProfileDetail',
        subBuilder: $1.GetProfileDetailResponse.create)
    ..aOM<$1.ListBuiltInPoliciesResponse>(
        131, _omitFieldNames ? '' : 'listBuiltInPolicies',
        subBuilder: $1.ListBuiltInPoliciesResponse.create)
    ..aOM<$1.AdoptLegacyRoutingPolicyAuthorityResponse>(
        132, _omitFieldNames ? '' : 'adoptLegacyRoutingPolicyAuthority',
        subBuilder: $1.AdoptLegacyRoutingPolicyAuthorityResponse.create)
    ..aOM<BuildRoutePlanSnapshotResponse>(
        133, _omitFieldNames ? '' : 'buildRoutePlanSnapshot',
        subBuilder: BuildRoutePlanSnapshotResponse.create)
    ..aOM<$1.ReportUiHeartbeatResponse>(
        200, _omitFieldNames ? '' : 'reportUiHeartbeat',
        subBuilder: $1.ReportUiHeartbeatResponse.create)
    ..aOM<$1.ReportUiSessionEndResponse>(
        201, _omitFieldNames ? '' : 'reportUiSessionEnd',
        subBuilder: $1.ReportUiSessionEndResponse.create)
    ..aOM<$1.ProbePathsResponse>(202, _omitFieldNames ? '' : 'probePaths',
        subBuilder: $1.ProbePathsResponse.create)
    ..aOM<$1.LoadUiPreferencesResponse>(
        203, _omitFieldNames ? '' : 'loadUiPreferences',
        subBuilder: $1.LoadUiPreferencesResponse.create)
    ..aOM<$1.UpdateUiPreferencesResponse>(
        204, _omitFieldNames ? '' : 'updateUiPreferences',
        subBuilder: $1.UpdateUiPreferencesResponse.create)
    ..aOM<$1.ApplyTunnelPreferencesResponse>(
        205, _omitFieldNames ? '' : 'applyTunnelPreferences',
        subBuilder: $1.ApplyTunnelPreferencesResponse.create)
    ..aOM<$1.NotificationPermissionStatusResponse>(
        206, _omitFieldNames ? '' : 'getNotificationPermissionStatus',
        subBuilder: $1.NotificationPermissionStatusResponse.create)
    ..aOM<$1.EnsureNotificationPermissionResponse>(
        207, _omitFieldNames ? '' : 'ensureNotificationPermission',
        subBuilder: $1.EnsureNotificationPermissionResponse.create)
    ..aOM<$1.OpenSettingsResponse>(
        208, _omitFieldNames ? '' : 'openAppSettings',
        subBuilder: $1.OpenSettingsResponse.create)
    ..aOM<DeferredOperationResponse>(
        209, _omitFieldNames ? '' : 'openBatteryOptimizationSettings',
        subBuilder: DeferredOperationResponse.create)
    ..aOM<$1.ExportDiagnosticsResponse>(
        210, _omitFieldNames ? '' : 'exportDiagnostics',
        subBuilder: $1.ExportDiagnosticsResponse.create)
    ..aOM<$1.PickProfileFileResponse>(
        211, _omitFieldNames ? '' : 'pickProfileFile',
        subBuilder: $1.PickProfileFileResponse.create)
    ..aOM<$1.StartTunnelResponse>(212, _omitFieldNames ? '' : 'startTunnel',
        subBuilder: $1.StartTunnelResponse.create)
    ..aOM<$1.StopTunnelResponse>(213, _omitFieldNames ? '' : 'stopTunnel',
        subBuilder: $1.StopTunnelResponse.create)
    ..aOM<$1.TunnelStatusResponse>(
        214, _omitFieldNames ? '' : 'getTunnelStatus',
        subBuilder: $1.TunnelStatusResponse.create)
    ..aOM<$1.RecoverTunnelSessionResponse>(
        215, _omitFieldNames ? '' : 'recoverTunnelSession',
        subBuilder: $1.RecoverTunnelSessionResponse.create)
    ..aOM<$1.QueryHostCommandResponse>(
        216, _omitFieldNames ? '' : 'queryHostCommand',
        subBuilder: $1.QueryHostCommandResponse.create)
    ..aOM<$1.ListHostCommandsResponse>(
        217, _omitFieldNames ? '' : 'listHostCommands',
        subBuilder: $1.ListHostCommandsResponse.create)
    ..aOM<$1.HostDiagnosticsResponse>(
        218, _omitFieldNames ? '' : 'getHostDiagnostics',
        subBuilder: $1.HostDiagnosticsResponse.create)
    ..aOM<$1.HostSnapshotResponse>(
        219, _omitFieldNames ? '' : 'getHostSnapshot',
        subBuilder: $1.HostSnapshotResponse.create)
    ..hasRequiredFields = false;

  @$core.Deprecated('Using this can add significant overhead to your binary. '
      'Use [GeneratedMessageGenericExtensions.deepCopy] instead. '
      'Will be removed in next major version')
  ExecuteResponse clone() => ExecuteResponse()..mergeFromMessage(this);
  @$core.Deprecated('Using this can add significant overhead to your binary. '
      'Use [GeneratedMessageGenericExtensions.rebuild] instead. '
      'Will be removed in next major version')
  ExecuteResponse copyWith(void Function(ExecuteResponse) updates) =>
      super.copyWith((message) => updates(message as ExecuteResponse))
          as ExecuteResponse;

  $pb.BuilderInfo get info_ => _i;

  @$core.pragma('dart2js:noInline')
  static ExecuteResponse create() => ExecuteResponse._();
  ExecuteResponse createEmptyInstance() => create();
  static $pb.PbList<ExecuteResponse> createRepeated() =>
      $pb.PbList<ExecuteResponse>();
  @$core.pragma('dart2js:noInline')
  static ExecuteResponse getDefault() => _defaultInstance ??=
      $pb.GeneratedMessage.$_defaultFor<ExecuteResponse>(create);
  static ExecuteResponse? _defaultInstance;

  ExecuteResponse_Result whichResult() =>
      _ExecuteResponse_ResultByTag[$_whichOneof(0)]!;
  void clearResult() => $_clearField($_whichOneof(0));

  @$pb.TagNumber(100)
  CoreLifecycleResponse get initializeCore => $_getN(0);
  @$pb.TagNumber(100)
  set initializeCore(CoreLifecycleResponse v) {
    $_setField(100, v);
  }

  @$pb.TagNumber(100)
  $core.bool hasInitializeCore() => $_has(0);
  @$pb.TagNumber(100)
  void clearInitializeCore() => $_clearField(100);
  @$pb.TagNumber(100)
  CoreLifecycleResponse ensureInitializeCore() => $_ensure(0);

  @$pb.TagNumber(101)
  CoreLifecycleResponse get flushCore => $_getN(1);
  @$pb.TagNumber(101)
  set flushCore(CoreLifecycleResponse v) {
    $_setField(101, v);
  }

  @$pb.TagNumber(101)
  $core.bool hasFlushCore() => $_has(1);
  @$pb.TagNumber(101)
  void clearFlushCore() => $_clearField(101);
  @$pb.TagNumber(101)
  CoreLifecycleResponse ensureFlushCore() => $_ensure(1);

  @$pb.TagNumber(102)
  CoreLifecycleResponse get closeCore => $_getN(2);
  @$pb.TagNumber(102)
  set closeCore(CoreLifecycleResponse v) {
    $_setField(102, v);
  }

  @$pb.TagNumber(102)
  $core.bool hasCloseCore() => $_has(2);
  @$pb.TagNumber(102)
  void clearCloseCore() => $_clearField(102);
  @$pb.TagNumber(102)
  CoreLifecycleResponse ensureCloseCore() => $_ensure(2);

  @$pb.TagNumber(103)
  $1.ImportProfileResponse get importProfile => $_getN(3);
  @$pb.TagNumber(103)
  set importProfile($1.ImportProfileResponse v) {
    $_setField(103, v);
  }

  @$pb.TagNumber(103)
  $core.bool hasImportProfile() => $_has(3);
  @$pb.TagNumber(103)
  void clearImportProfile() => $_clearField(103);
  @$pb.TagNumber(103)
  $1.ImportProfileResponse ensureImportProfile() => $_ensure(3);

  @$pb.TagNumber(104)
  $1.SaveProfileResponse get saveProfile => $_getN(4);
  @$pb.TagNumber(104)
  set saveProfile($1.SaveProfileResponse v) {
    $_setField(104, v);
  }

  @$pb.TagNumber(104)
  $core.bool hasSaveProfile() => $_has(4);
  @$pb.TagNumber(104)
  void clearSaveProfile() => $_clearField(104);
  @$pb.TagNumber(104)
  $1.SaveProfileResponse ensureSaveProfile() => $_ensure(4);

  @$pb.TagNumber(105)
  $1.ListProfilesResponse get listProfiles => $_getN(5);
  @$pb.TagNumber(105)
  set listProfiles($1.ListProfilesResponse v) {
    $_setField(105, v);
  }

  @$pb.TagNumber(105)
  $core.bool hasListProfiles() => $_has(5);
  @$pb.TagNumber(105)
  void clearListProfiles() => $_clearField(105);
  @$pb.TagNumber(105)
  $1.ListProfilesResponse ensureListProfiles() => $_ensure(5);

  @$pb.TagNumber(106)
  $1.ActivateProfileResponse get activateProfile => $_getN(6);
  @$pb.TagNumber(106)
  set activateProfile($1.ActivateProfileResponse v) {
    $_setField(106, v);
  }

  @$pb.TagNumber(106)
  $core.bool hasActivateProfile() => $_has(6);
  @$pb.TagNumber(106)
  void clearActivateProfile() => $_clearField(106);
  @$pb.TagNumber(106)
  $1.ActivateProfileResponse ensureActivateProfile() => $_ensure(6);

  @$pb.TagNumber(107)
  $1.RenameProfileResponse get renameProfile => $_getN(7);
  @$pb.TagNumber(107)
  set renameProfile($1.RenameProfileResponse v) {
    $_setField(107, v);
  }

  @$pb.TagNumber(107)
  $core.bool hasRenameProfile() => $_has(7);
  @$pb.TagNumber(107)
  void clearRenameProfile() => $_clearField(107);
  @$pb.TagNumber(107)
  $1.RenameProfileResponse ensureRenameProfile() => $_ensure(7);

  @$pb.TagNumber(108)
  $1.DeleteProfileResponse get deleteProfile => $_getN(8);
  @$pb.TagNumber(108)
  set deleteProfile($1.DeleteProfileResponse v) {
    $_setField(108, v);
  }

  @$pb.TagNumber(108)
  $core.bool hasDeleteProfile() => $_has(8);
  @$pb.TagNumber(108)
  void clearDeleteProfile() => $_clearField(108);
  @$pb.TagNumber(108)
  $1.DeleteProfileResponse ensureDeleteProfile() => $_ensure(8);

  @$pb.TagNumber(109)
  $1.PrepareTunnelArtifactResponse get prepareTunnelArtifact => $_getN(9);
  @$pb.TagNumber(109)
  set prepareTunnelArtifact($1.PrepareTunnelArtifactResponse v) {
    $_setField(109, v);
  }

  @$pb.TagNumber(109)
  $core.bool hasPrepareTunnelArtifact() => $_has(9);
  @$pb.TagNumber(109)
  void clearPrepareTunnelArtifact() => $_clearField(109);
  @$pb.TagNumber(109)
  $1.PrepareTunnelArtifactResponse ensurePrepareTunnelArtifact() => $_ensure(9);

  @$pb.TagNumber(110)
  $1.RuntimeConfigResponse get getRuntimeConfig => $_getN(10);
  @$pb.TagNumber(110)
  set getRuntimeConfig($1.RuntimeConfigResponse v) {
    $_setField(110, v);
  }

  @$pb.TagNumber(110)
  $core.bool hasGetRuntimeConfig() => $_has(10);
  @$pb.TagNumber(110)
  void clearGetRuntimeConfig() => $_clearField(110);
  @$pb.TagNumber(110)
  $1.RuntimeConfigResponse ensureGetRuntimeConfig() => $_ensure(10);

  @$pb.TagNumber(111)
  $1.RuntimeMutationResponse get upsertRuntimePolicy => $_getN(11);
  @$pb.TagNumber(111)
  set upsertRuntimePolicy($1.RuntimeMutationResponse v) {
    $_setField(111, v);
  }

  @$pb.TagNumber(111)
  $core.bool hasUpsertRuntimePolicy() => $_has(11);
  @$pb.TagNumber(111)
  void clearUpsertRuntimePolicy() => $_clearField(111);
  @$pb.TagNumber(111)
  $1.RuntimeMutationResponse ensureUpsertRuntimePolicy() => $_ensure(11);

  @$pb.TagNumber(112)
  $1.RuntimeMutationResponse get upsertRuleOverlay => $_getN(12);
  @$pb.TagNumber(112)
  set upsertRuleOverlay($1.RuntimeMutationResponse v) {
    $_setField(112, v);
  }

  @$pb.TagNumber(112)
  $core.bool hasUpsertRuleOverlay() => $_has(12);
  @$pb.TagNumber(112)
  void clearUpsertRuleOverlay() => $_clearField(112);
  @$pb.TagNumber(112)
  $1.RuntimeMutationResponse ensureUpsertRuleOverlay() => $_ensure(12);

  @$pb.TagNumber(113)
  $1.RuntimeMutationResponse get deleteRuleOverlay => $_getN(13);
  @$pb.TagNumber(113)
  set deleteRuleOverlay($1.RuntimeMutationResponse v) {
    $_setField(113, v);
  }

  @$pb.TagNumber(113)
  $core.bool hasDeleteRuleOverlay() => $_has(13);
  @$pb.TagNumber(113)
  void clearDeleteRuleOverlay() => $_clearField(113);
  @$pb.TagNumber(113)
  $1.RuntimeMutationResponse ensureDeleteRuleOverlay() => $_ensure(13);

  @$pb.TagNumber(114)
  $1.RuntimeMutationResponse get clearDecisionCache => $_getN(14);
  @$pb.TagNumber(114)
  set clearDecisionCache($1.RuntimeMutationResponse v) {
    $_setField(114, v);
  }

  @$pb.TagNumber(114)
  $core.bool hasClearDecisionCache() => $_has(14);
  @$pb.TagNumber(114)
  void clearClearDecisionCache() => $_clearField(114);
  @$pb.TagNumber(114)
  $1.RuntimeMutationResponse ensureClearDecisionCache() => $_ensure(14);

  @$pb.TagNumber(115)
  $1.RuntimeMutationResponse get restoreDecisionCache => $_getN(15);
  @$pb.TagNumber(115)
  set restoreDecisionCache($1.RuntimeMutationResponse v) {
    $_setField(115, v);
  }

  @$pb.TagNumber(115)
  $core.bool hasRestoreDecisionCache() => $_has(15);
  @$pb.TagNumber(115)
  void clearRestoreDecisionCache() => $_clearField(115);
  @$pb.TagNumber(115)
  $1.RuntimeMutationResponse ensureRestoreDecisionCache() => $_ensure(15);

  @$pb.TagNumber(116)
  $1.RuntimeMutationResponse get clearRuntimeDiagnostics => $_getN(16);
  @$pb.TagNumber(116)
  set clearRuntimeDiagnostics($1.RuntimeMutationResponse v) {
    $_setField(116, v);
  }

  @$pb.TagNumber(116)
  $core.bool hasClearRuntimeDiagnostics() => $_has(16);
  @$pb.TagNumber(116)
  void clearClearRuntimeDiagnostics() => $_clearField(116);
  @$pb.TagNumber(116)
  $1.RuntimeMutationResponse ensureClearRuntimeDiagnostics() => $_ensure(16);

  @$pb.TagNumber(117)
  ReportMetricSamplesResponse get reportMetricSamples => $_getN(17);
  @$pb.TagNumber(117)
  set reportMetricSamples(ReportMetricSamplesResponse v) {
    $_setField(117, v);
  }

  @$pb.TagNumber(117)
  $core.bool hasReportMetricSamples() => $_has(17);
  @$pb.TagNumber(117)
  void clearReportMetricSamples() => $_clearField(117);
  @$pb.TagNumber(117)
  ReportMetricSamplesResponse ensureReportMetricSamples() => $_ensure(17);

  @$pb.TagNumber(118)
  ReportRuntimeObservationsResponse get reportRuntimeObservations => $_getN(18);
  @$pb.TagNumber(118)
  set reportRuntimeObservations(ReportRuntimeObservationsResponse v) {
    $_setField(118, v);
  }

  @$pb.TagNumber(118)
  $core.bool hasReportRuntimeObservations() => $_has(18);
  @$pb.TagNumber(118)
  void clearReportRuntimeObservations() => $_clearField(118);
  @$pb.TagNumber(118)
  ReportRuntimeObservationsResponse ensureReportRuntimeObservations() =>
      $_ensure(18);

  @$pb.TagNumber(119)
  RedactTextResponse get redactText => $_getN(19);
  @$pb.TagNumber(119)
  set redactText(RedactTextResponse v) {
    $_setField(119, v);
  }

  @$pb.TagNumber(119)
  $core.bool hasRedactText() => $_has(19);
  @$pb.TagNumber(119)
  void clearRedactText() => $_clearField(119);
  @$pb.TagNumber(119)
  RedactTextResponse ensureRedactText() => $_ensure(19);

  @$pb.TagNumber(120)
  QueryMutationResponse get queryMutation => $_getN(20);
  @$pb.TagNumber(120)
  set queryMutation(QueryMutationResponse v) {
    $_setField(120, v);
  }

  @$pb.TagNumber(120)
  $core.bool hasQueryMutation() => $_has(20);
  @$pb.TagNumber(120)
  void clearQueryMutation() => $_clearField(120);
  @$pb.TagNumber(120)
  QueryMutationResponse ensureQueryMutation() => $_ensure(20);

  @$pb.TagNumber(121)
  ListMutationsResponse get listMutations => $_getN(21);
  @$pb.TagNumber(121)
  set listMutations(ListMutationsResponse v) {
    $_setField(121, v);
  }

  @$pb.TagNumber(121)
  $core.bool hasListMutations() => $_has(21);
  @$pb.TagNumber(121)
  void clearListMutations() => $_clearField(121);
  @$pb.TagNumber(121)
  ListMutationsResponse ensureListMutations() => $_ensure(21);

  @$pb.TagNumber(122)
  $1.ReconcileExpiredDecisionCachesResponse
      get reconcileExpiredDecisionCaches => $_getN(22);
  @$pb.TagNumber(122)
  set reconcileExpiredDecisionCaches(
      $1.ReconcileExpiredDecisionCachesResponse v) {
    $_setField(122, v);
  }

  @$pb.TagNumber(122)
  $core.bool hasReconcileExpiredDecisionCaches() => $_has(22);
  @$pb.TagNumber(122)
  void clearReconcileExpiredDecisionCaches() => $_clearField(122);
  @$pb.TagNumber(122)
  $1.ReconcileExpiredDecisionCachesResponse
      ensureReconcileExpiredDecisionCaches() => $_ensure(22);

  @$pb.TagNumber(123)
  PlanRuntimePathsResponse get planRuntimePaths => $_getN(23);
  @$pb.TagNumber(123)
  set planRuntimePaths(PlanRuntimePathsResponse v) {
    $_setField(123, v);
  }

  @$pb.TagNumber(123)
  $core.bool hasPlanRuntimePaths() => $_has(23);
  @$pb.TagNumber(123)
  void clearPlanRuntimePaths() => $_clearField(123);
  @$pb.TagNumber(123)
  PlanRuntimePathsResponse ensurePlanRuntimePaths() => $_ensure(23);

  @$pb.TagNumber(124)
  $1.GetProfileContentResponse get getProfileContent => $_getN(24);
  @$pb.TagNumber(124)
  set getProfileContent($1.GetProfileContentResponse v) {
    $_setField(124, v);
  }

  @$pb.TagNumber(124)
  $core.bool hasGetProfileContent() => $_has(24);
  @$pb.TagNumber(124)
  void clearGetProfileContent() => $_clearField(124);
  @$pb.TagNumber(124)
  $1.GetProfileContentResponse ensureGetProfileContent() => $_ensure(24);

  @$pb.TagNumber(125)
  $1.PutProfileContentResponse get putProfileContent => $_getN(25);
  @$pb.TagNumber(125)
  set putProfileContent($1.PutProfileContentResponse v) {
    $_setField(125, v);
  }

  @$pb.TagNumber(125)
  $core.bool hasPutProfileContent() => $_has(25);
  @$pb.TagNumber(125)
  void clearPutProfileContent() => $_clearField(125);
  @$pb.TagNumber(125)
  $1.PutProfileContentResponse ensurePutProfileContent() => $_ensure(25);

  @$pb.TagNumber(126)
  $1.PreviewProfileArtifactResponse get previewProfileArtifact => $_getN(26);
  @$pb.TagNumber(126)
  set previewProfileArtifact($1.PreviewProfileArtifactResponse v) {
    $_setField(126, v);
  }

  @$pb.TagNumber(126)
  $core.bool hasPreviewProfileArtifact() => $_has(26);
  @$pb.TagNumber(126)
  void clearPreviewProfileArtifact() => $_clearField(126);
  @$pb.TagNumber(126)
  $1.PreviewProfileArtifactResponse ensurePreviewProfileArtifact() =>
      $_ensure(26);

  @$pb.TagNumber(127)
  ListRuntimeObservationsResponse get listRuntimeObservations => $_getN(27);
  @$pb.TagNumber(127)
  set listRuntimeObservations(ListRuntimeObservationsResponse v) {
    $_setField(127, v);
  }

  @$pb.TagNumber(127)
  $core.bool hasListRuntimeObservations() => $_has(27);
  @$pb.TagNumber(127)
  void clearListRuntimeObservations() => $_clearField(127);
  @$pb.TagNumber(127)
  ListRuntimeObservationsResponse ensureListRuntimeObservations() =>
      $_ensure(27);

  @$pb.TagNumber(128)
  ListRuntimeMetricSamplesResponse get listRuntimeMetricSamples => $_getN(28);
  @$pb.TagNumber(128)
  set listRuntimeMetricSamples(ListRuntimeMetricSamplesResponse v) {
    $_setField(128, v);
  }

  @$pb.TagNumber(128)
  $core.bool hasListRuntimeMetricSamples() => $_has(28);
  @$pb.TagNumber(128)
  void clearListRuntimeMetricSamples() => $_clearField(128);
  @$pb.TagNumber(128)
  ListRuntimeMetricSamplesResponse ensureListRuntimeMetricSamples() =>
      $_ensure(28);

  @$pb.TagNumber(129)
  ListRuntimeChangesResponse get listRuntimeChanges => $_getN(29);
  @$pb.TagNumber(129)
  set listRuntimeChanges(ListRuntimeChangesResponse v) {
    $_setField(129, v);
  }

  @$pb.TagNumber(129)
  $core.bool hasListRuntimeChanges() => $_has(29);
  @$pb.TagNumber(129)
  void clearListRuntimeChanges() => $_clearField(129);
  @$pb.TagNumber(129)
  ListRuntimeChangesResponse ensureListRuntimeChanges() => $_ensure(29);

  @$pb.TagNumber(130)
  $1.GetProfileDetailResponse get getProfileDetail => $_getN(30);
  @$pb.TagNumber(130)
  set getProfileDetail($1.GetProfileDetailResponse v) {
    $_setField(130, v);
  }

  @$pb.TagNumber(130)
  $core.bool hasGetProfileDetail() => $_has(30);
  @$pb.TagNumber(130)
  void clearGetProfileDetail() => $_clearField(130);
  @$pb.TagNumber(130)
  $1.GetProfileDetailResponse ensureGetProfileDetail() => $_ensure(30);

  @$pb.TagNumber(131)
  $1.ListBuiltInPoliciesResponse get listBuiltInPolicies => $_getN(31);
  @$pb.TagNumber(131)
  set listBuiltInPolicies($1.ListBuiltInPoliciesResponse v) {
    $_setField(131, v);
  }

  @$pb.TagNumber(131)
  $core.bool hasListBuiltInPolicies() => $_has(31);
  @$pb.TagNumber(131)
  void clearListBuiltInPolicies() => $_clearField(131);
  @$pb.TagNumber(131)
  $1.ListBuiltInPoliciesResponse ensureListBuiltInPolicies() => $_ensure(31);

  @$pb.TagNumber(132)
  $1.AdoptLegacyRoutingPolicyAuthorityResponse
      get adoptLegacyRoutingPolicyAuthority => $_getN(32);
  @$pb.TagNumber(132)
  set adoptLegacyRoutingPolicyAuthority(
      $1.AdoptLegacyRoutingPolicyAuthorityResponse v) {
    $_setField(132, v);
  }

  @$pb.TagNumber(132)
  $core.bool hasAdoptLegacyRoutingPolicyAuthority() => $_has(32);
  @$pb.TagNumber(132)
  void clearAdoptLegacyRoutingPolicyAuthority() => $_clearField(132);
  @$pb.TagNumber(132)
  $1.AdoptLegacyRoutingPolicyAuthorityResponse
      ensureAdoptLegacyRoutingPolicyAuthority() => $_ensure(32);

  @$pb.TagNumber(133)
  BuildRoutePlanSnapshotResponse get buildRoutePlanSnapshot => $_getN(33);
  @$pb.TagNumber(133)
  set buildRoutePlanSnapshot(BuildRoutePlanSnapshotResponse v) {
    $_setField(133, v);
  }

  @$pb.TagNumber(133)
  $core.bool hasBuildRoutePlanSnapshot() => $_has(33);
  @$pb.TagNumber(133)
  void clearBuildRoutePlanSnapshot() => $_clearField(133);
  @$pb.TagNumber(133)
  BuildRoutePlanSnapshotResponse ensureBuildRoutePlanSnapshot() => $_ensure(33);

  @$pb.TagNumber(200)
  $1.ReportUiHeartbeatResponse get reportUiHeartbeat => $_getN(34);
  @$pb.TagNumber(200)
  set reportUiHeartbeat($1.ReportUiHeartbeatResponse v) {
    $_setField(200, v);
  }

  @$pb.TagNumber(200)
  $core.bool hasReportUiHeartbeat() => $_has(34);
  @$pb.TagNumber(200)
  void clearReportUiHeartbeat() => $_clearField(200);
  @$pb.TagNumber(200)
  $1.ReportUiHeartbeatResponse ensureReportUiHeartbeat() => $_ensure(34);

  @$pb.TagNumber(201)
  $1.ReportUiSessionEndResponse get reportUiSessionEnd => $_getN(35);
  @$pb.TagNumber(201)
  set reportUiSessionEnd($1.ReportUiSessionEndResponse v) {
    $_setField(201, v);
  }

  @$pb.TagNumber(201)
  $core.bool hasReportUiSessionEnd() => $_has(35);
  @$pb.TagNumber(201)
  void clearReportUiSessionEnd() => $_clearField(201);
  @$pb.TagNumber(201)
  $1.ReportUiSessionEndResponse ensureReportUiSessionEnd() => $_ensure(35);

  @$pb.TagNumber(202)
  $1.ProbePathsResponse get probePaths => $_getN(36);
  @$pb.TagNumber(202)
  set probePaths($1.ProbePathsResponse v) {
    $_setField(202, v);
  }

  @$pb.TagNumber(202)
  $core.bool hasProbePaths() => $_has(36);
  @$pb.TagNumber(202)
  void clearProbePaths() => $_clearField(202);
  @$pb.TagNumber(202)
  $1.ProbePathsResponse ensureProbePaths() => $_ensure(36);

  @$pb.TagNumber(203)
  $1.LoadUiPreferencesResponse get loadUiPreferences => $_getN(37);
  @$pb.TagNumber(203)
  set loadUiPreferences($1.LoadUiPreferencesResponse v) {
    $_setField(203, v);
  }

  @$pb.TagNumber(203)
  $core.bool hasLoadUiPreferences() => $_has(37);
  @$pb.TagNumber(203)
  void clearLoadUiPreferences() => $_clearField(203);
  @$pb.TagNumber(203)
  $1.LoadUiPreferencesResponse ensureLoadUiPreferences() => $_ensure(37);

  @$pb.TagNumber(204)
  $1.UpdateUiPreferencesResponse get updateUiPreferences => $_getN(38);
  @$pb.TagNumber(204)
  set updateUiPreferences($1.UpdateUiPreferencesResponse v) {
    $_setField(204, v);
  }

  @$pb.TagNumber(204)
  $core.bool hasUpdateUiPreferences() => $_has(38);
  @$pb.TagNumber(204)
  void clearUpdateUiPreferences() => $_clearField(204);
  @$pb.TagNumber(204)
  $1.UpdateUiPreferencesResponse ensureUpdateUiPreferences() => $_ensure(38);

  @$pb.TagNumber(205)
  $1.ApplyTunnelPreferencesResponse get applyTunnelPreferences => $_getN(39);
  @$pb.TagNumber(205)
  set applyTunnelPreferences($1.ApplyTunnelPreferencesResponse v) {
    $_setField(205, v);
  }

  @$pb.TagNumber(205)
  $core.bool hasApplyTunnelPreferences() => $_has(39);
  @$pb.TagNumber(205)
  void clearApplyTunnelPreferences() => $_clearField(205);
  @$pb.TagNumber(205)
  $1.ApplyTunnelPreferencesResponse ensureApplyTunnelPreferences() =>
      $_ensure(39);

  @$pb.TagNumber(206)
  $1.NotificationPermissionStatusResponse get getNotificationPermissionStatus =>
      $_getN(40);
  @$pb.TagNumber(206)
  set getNotificationPermissionStatus(
      $1.NotificationPermissionStatusResponse v) {
    $_setField(206, v);
  }

  @$pb.TagNumber(206)
  $core.bool hasGetNotificationPermissionStatus() => $_has(40);
  @$pb.TagNumber(206)
  void clearGetNotificationPermissionStatus() => $_clearField(206);
  @$pb.TagNumber(206)
  $1.NotificationPermissionStatusResponse
      ensureGetNotificationPermissionStatus() => $_ensure(40);

  @$pb.TagNumber(207)
  $1.EnsureNotificationPermissionResponse get ensureNotificationPermission =>
      $_getN(41);
  @$pb.TagNumber(207)
  set ensureNotificationPermission($1.EnsureNotificationPermissionResponse v) {
    $_setField(207, v);
  }

  @$pb.TagNumber(207)
  $core.bool hasEnsureNotificationPermission() => $_has(41);
  @$pb.TagNumber(207)
  void clearEnsureNotificationPermission() => $_clearField(207);
  @$pb.TagNumber(207)
  $1.EnsureNotificationPermissionResponse
      ensureEnsureNotificationPermission() => $_ensure(41);

  @$pb.TagNumber(208)
  $1.OpenSettingsResponse get openAppSettings => $_getN(42);
  @$pb.TagNumber(208)
  set openAppSettings($1.OpenSettingsResponse v) {
    $_setField(208, v);
  }

  @$pb.TagNumber(208)
  $core.bool hasOpenAppSettings() => $_has(42);
  @$pb.TagNumber(208)
  void clearOpenAppSettings() => $_clearField(208);
  @$pb.TagNumber(208)
  $1.OpenSettingsResponse ensureOpenAppSettings() => $_ensure(42);

  @$pb.TagNumber(209)
  DeferredOperationResponse get openBatteryOptimizationSettings => $_getN(43);
  @$pb.TagNumber(209)
  set openBatteryOptimizationSettings(DeferredOperationResponse v) {
    $_setField(209, v);
  }

  @$pb.TagNumber(209)
  $core.bool hasOpenBatteryOptimizationSettings() => $_has(43);
  @$pb.TagNumber(209)
  void clearOpenBatteryOptimizationSettings() => $_clearField(209);
  @$pb.TagNumber(209)
  DeferredOperationResponse ensureOpenBatteryOptimizationSettings() =>
      $_ensure(43);

  @$pb.TagNumber(210)
  $1.ExportDiagnosticsResponse get exportDiagnostics => $_getN(44);
  @$pb.TagNumber(210)
  set exportDiagnostics($1.ExportDiagnosticsResponse v) {
    $_setField(210, v);
  }

  @$pb.TagNumber(210)
  $core.bool hasExportDiagnostics() => $_has(44);
  @$pb.TagNumber(210)
  void clearExportDiagnostics() => $_clearField(210);
  @$pb.TagNumber(210)
  $1.ExportDiagnosticsResponse ensureExportDiagnostics() => $_ensure(44);

  @$pb.TagNumber(211)
  $1.PickProfileFileResponse get pickProfileFile => $_getN(45);
  @$pb.TagNumber(211)
  set pickProfileFile($1.PickProfileFileResponse v) {
    $_setField(211, v);
  }

  @$pb.TagNumber(211)
  $core.bool hasPickProfileFile() => $_has(45);
  @$pb.TagNumber(211)
  void clearPickProfileFile() => $_clearField(211);
  @$pb.TagNumber(211)
  $1.PickProfileFileResponse ensurePickProfileFile() => $_ensure(45);

  @$pb.TagNumber(212)
  $1.StartTunnelResponse get startTunnel => $_getN(46);
  @$pb.TagNumber(212)
  set startTunnel($1.StartTunnelResponse v) {
    $_setField(212, v);
  }

  @$pb.TagNumber(212)
  $core.bool hasStartTunnel() => $_has(46);
  @$pb.TagNumber(212)
  void clearStartTunnel() => $_clearField(212);
  @$pb.TagNumber(212)
  $1.StartTunnelResponse ensureStartTunnel() => $_ensure(46);

  @$pb.TagNumber(213)
  $1.StopTunnelResponse get stopTunnel => $_getN(47);
  @$pb.TagNumber(213)
  set stopTunnel($1.StopTunnelResponse v) {
    $_setField(213, v);
  }

  @$pb.TagNumber(213)
  $core.bool hasStopTunnel() => $_has(47);
  @$pb.TagNumber(213)
  void clearStopTunnel() => $_clearField(213);
  @$pb.TagNumber(213)
  $1.StopTunnelResponse ensureStopTunnel() => $_ensure(47);

  @$pb.TagNumber(214)
  $1.TunnelStatusResponse get getTunnelStatus => $_getN(48);
  @$pb.TagNumber(214)
  set getTunnelStatus($1.TunnelStatusResponse v) {
    $_setField(214, v);
  }

  @$pb.TagNumber(214)
  $core.bool hasGetTunnelStatus() => $_has(48);
  @$pb.TagNumber(214)
  void clearGetTunnelStatus() => $_clearField(214);
  @$pb.TagNumber(214)
  $1.TunnelStatusResponse ensureGetTunnelStatus() => $_ensure(48);

  @$pb.TagNumber(215)
  $1.RecoverTunnelSessionResponse get recoverTunnelSession => $_getN(49);
  @$pb.TagNumber(215)
  set recoverTunnelSession($1.RecoverTunnelSessionResponse v) {
    $_setField(215, v);
  }

  @$pb.TagNumber(215)
  $core.bool hasRecoverTunnelSession() => $_has(49);
  @$pb.TagNumber(215)
  void clearRecoverTunnelSession() => $_clearField(215);
  @$pb.TagNumber(215)
  $1.RecoverTunnelSessionResponse ensureRecoverTunnelSession() => $_ensure(49);

  @$pb.TagNumber(216)
  $1.QueryHostCommandResponse get queryHostCommand => $_getN(50);
  @$pb.TagNumber(216)
  set queryHostCommand($1.QueryHostCommandResponse v) {
    $_setField(216, v);
  }

  @$pb.TagNumber(216)
  $core.bool hasQueryHostCommand() => $_has(50);
  @$pb.TagNumber(216)
  void clearQueryHostCommand() => $_clearField(216);
  @$pb.TagNumber(216)
  $1.QueryHostCommandResponse ensureQueryHostCommand() => $_ensure(50);

  @$pb.TagNumber(217)
  $1.ListHostCommandsResponse get listHostCommands => $_getN(51);
  @$pb.TagNumber(217)
  set listHostCommands($1.ListHostCommandsResponse v) {
    $_setField(217, v);
  }

  @$pb.TagNumber(217)
  $core.bool hasListHostCommands() => $_has(51);
  @$pb.TagNumber(217)
  void clearListHostCommands() => $_clearField(217);
  @$pb.TagNumber(217)
  $1.ListHostCommandsResponse ensureListHostCommands() => $_ensure(51);

  @$pb.TagNumber(218)
  $1.HostDiagnosticsResponse get getHostDiagnostics => $_getN(52);
  @$pb.TagNumber(218)
  set getHostDiagnostics($1.HostDiagnosticsResponse v) {
    $_setField(218, v);
  }

  @$pb.TagNumber(218)
  $core.bool hasGetHostDiagnostics() => $_has(52);
  @$pb.TagNumber(218)
  void clearGetHostDiagnostics() => $_clearField(218);
  @$pb.TagNumber(218)
  $1.HostDiagnosticsResponse ensureGetHostDiagnostics() => $_ensure(52);

  @$pb.TagNumber(219)
  $1.HostSnapshotResponse get getHostSnapshot => $_getN(53);
  @$pb.TagNumber(219)
  set getHostSnapshot($1.HostSnapshotResponse v) {
    $_setField(219, v);
  }

  @$pb.TagNumber(219)
  $core.bool hasGetHostSnapshot() => $_has(53);
  @$pb.TagNumber(219)
  void clearGetHostSnapshot() => $_clearField(219);
  @$pb.TagNumber(219)
  $1.HostSnapshotResponse ensureGetHostSnapshot() => $_ensure(53);
}

enum RequestEnvelope_Request { negotiate, execute, cancel, notSet }

/// Every transport request must use this envelope, including negotiation and
/// cancellation. Validation is fail-closed: protocol_version, fingerprint and
/// request_id are mandatory; non-negotiate calls additionally require a future
/// deadline, and mutation calls require a durable MutationRef.
class RequestEnvelope extends $pb.GeneratedMessage {
  factory RequestEnvelope({
    $core.int? protocolVersion,
    $core.String? schemaFingerprint,
    $core.String? requestId,
    $fixnum.Int64? deadlineUnixMs,
    $0.MutationRef? mutationRef,
    $0.TraceContext? traceContext,
    $1.ProfileContentLease? profileContentLease,
    $0.NegotiateRequest? negotiate,
    ExecuteRequest? execute,
    $0.CancelRequest? cancel,
  }) {
    final $result = create();
    if (protocolVersion != null) {
      $result.protocolVersion = protocolVersion;
    }
    if (schemaFingerprint != null) {
      $result.schemaFingerprint = schemaFingerprint;
    }
    if (requestId != null) {
      $result.requestId = requestId;
    }
    if (deadlineUnixMs != null) {
      $result.deadlineUnixMs = deadlineUnixMs;
    }
    if (mutationRef != null) {
      $result.mutationRef = mutationRef;
    }
    if (traceContext != null) {
      $result.traceContext = traceContext;
    }
    if (profileContentLease != null) {
      $result.profileContentLease = profileContentLease;
    }
    if (negotiate != null) {
      $result.negotiate = negotiate;
    }
    if (execute != null) {
      $result.execute = execute;
    }
    if (cancel != null) {
      $result.cancel = cancel;
    }
    return $result;
  }
  RequestEnvelope._() : super();
  factory RequestEnvelope.fromBuffer($core.List<$core.int> i,
          [$pb.ExtensionRegistry r = $pb.ExtensionRegistry.EMPTY]) =>
      create()..mergeFromBuffer(i, r);
  factory RequestEnvelope.fromJson($core.String i,
          [$pb.ExtensionRegistry r = $pb.ExtensionRegistry.EMPTY]) =>
      create()..mergeFromJson(i, r);

  static const $core.Map<$core.int, RequestEnvelope_Request>
      _RequestEnvelope_RequestByTag = {
    10: RequestEnvelope_Request.negotiate,
    11: RequestEnvelope_Request.execute,
    12: RequestEnvelope_Request.cancel,
    0: RequestEnvelope_Request.notSet
  };
  static final $pb.BuilderInfo _i = $pb.BuilderInfo(
      _omitMessageNames ? '' : 'RequestEnvelope',
      package: const $pb.PackageName(_omitMessageNames ? '' : 'netpilot.v1'),
      createEmptyInstance: create)
    ..oo(0, [10, 11, 12])
    ..a<$core.int>(
        1, _omitFieldNames ? '' : 'protocolVersion', $pb.PbFieldType.OU3)
    ..aOS(2, _omitFieldNames ? '' : 'schemaFingerprint')
    ..aOS(3, _omitFieldNames ? '' : 'requestId')
    ..aInt64(4, _omitFieldNames ? '' : 'deadlineUnixMs')
    ..aOM<$0.MutationRef>(5, _omitFieldNames ? '' : 'mutationRef',
        subBuilder: $0.MutationRef.create)
    ..aOM<$0.TraceContext>(6, _omitFieldNames ? '' : 'traceContext',
        subBuilder: $0.TraceContext.create)
    ..aOM<$1.ProfileContentLease>(
        7, _omitFieldNames ? '' : 'profileContentLease',
        subBuilder: $1.ProfileContentLease.create)
    ..aOM<$0.NegotiateRequest>(10, _omitFieldNames ? '' : 'negotiate',
        subBuilder: $0.NegotiateRequest.create)
    ..aOM<ExecuteRequest>(11, _omitFieldNames ? '' : 'execute',
        subBuilder: ExecuteRequest.create)
    ..aOM<$0.CancelRequest>(12, _omitFieldNames ? '' : 'cancel',
        subBuilder: $0.CancelRequest.create)
    ..hasRequiredFields = false;

  @$core.Deprecated('Using this can add significant overhead to your binary. '
      'Use [GeneratedMessageGenericExtensions.deepCopy] instead. '
      'Will be removed in next major version')
  RequestEnvelope clone() => RequestEnvelope()..mergeFromMessage(this);
  @$core.Deprecated('Using this can add significant overhead to your binary. '
      'Use [GeneratedMessageGenericExtensions.rebuild] instead. '
      'Will be removed in next major version')
  RequestEnvelope copyWith(void Function(RequestEnvelope) updates) =>
      super.copyWith((message) => updates(message as RequestEnvelope))
          as RequestEnvelope;

  $pb.BuilderInfo get info_ => _i;

  @$core.pragma('dart2js:noInline')
  static RequestEnvelope create() => RequestEnvelope._();
  RequestEnvelope createEmptyInstance() => create();
  static $pb.PbList<RequestEnvelope> createRepeated() =>
      $pb.PbList<RequestEnvelope>();
  @$core.pragma('dart2js:noInline')
  static RequestEnvelope getDefault() => _defaultInstance ??=
      $pb.GeneratedMessage.$_defaultFor<RequestEnvelope>(create);
  static RequestEnvelope? _defaultInstance;

  RequestEnvelope_Request whichRequest() =>
      _RequestEnvelope_RequestByTag[$_whichOneof(0)]!;
  void clearRequest() => $_clearField($_whichOneof(0));

  @$pb.TagNumber(1)
  $core.int get protocolVersion => $_getIZ(0);
  @$pb.TagNumber(1)
  set protocolVersion($core.int v) {
    $_setUnsignedInt32(0, v);
  }

  @$pb.TagNumber(1)
  $core.bool hasProtocolVersion() => $_has(0);
  @$pb.TagNumber(1)
  void clearProtocolVersion() => $_clearField(1);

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
  $core.String get requestId => $_getSZ(2);
  @$pb.TagNumber(3)
  set requestId($core.String v) {
    $_setString(2, v);
  }

  @$pb.TagNumber(3)
  $core.bool hasRequestId() => $_has(2);
  @$pb.TagNumber(3)
  void clearRequestId() => $_clearField(3);

  @$pb.TagNumber(4)
  $fixnum.Int64 get deadlineUnixMs => $_getI64(3);
  @$pb.TagNumber(4)
  set deadlineUnixMs($fixnum.Int64 v) {
    $_setInt64(3, v);
  }

  @$pb.TagNumber(4)
  $core.bool hasDeadlineUnixMs() => $_has(3);
  @$pb.TagNumber(4)
  void clearDeadlineUnixMs() => $_clearField(4);

  @$pb.TagNumber(5)
  $0.MutationRef get mutationRef => $_getN(4);
  @$pb.TagNumber(5)
  set mutationRef($0.MutationRef v) {
    $_setField(5, v);
  }

  @$pb.TagNumber(5)
  $core.bool hasMutationRef() => $_has(4);
  @$pb.TagNumber(5)
  void clearMutationRef() => $_clearField(5);
  @$pb.TagNumber(5)
  $0.MutationRef ensureMutationRef() => $_ensure(4);

  /// Optional for compatibility. If present it is validated fail-closed.
  @$pb.TagNumber(6)
  $0.TraceContext get traceContext => $_getN(5);
  @$pb.TagNumber(6)
  set traceContext($0.TraceContext v) {
    $_setField(6, v);
  }

  @$pb.TagNumber(6)
  $core.bool hasTraceContext() => $_has(5);
  @$pb.TagNumber(6)
  void clearTraceContext() => $_clearField(6);
  @$pb.TagNumber(6)
  $0.TraceContext ensureTraceContext() => $_ensure(5);

  /// Transport-only bearer capability for OP103/104/126. Business fingerprints
  /// use only the matching descriptor inside the typed operation.
  @$pb.TagNumber(7)
  $1.ProfileContentLease get profileContentLease => $_getN(6);
  @$pb.TagNumber(7)
  set profileContentLease($1.ProfileContentLease v) {
    $_setField(7, v);
  }

  @$pb.TagNumber(7)
  $core.bool hasProfileContentLease() => $_has(6);
  @$pb.TagNumber(7)
  void clearProfileContentLease() => $_clearField(7);
  @$pb.TagNumber(7)
  $1.ProfileContentLease ensureProfileContentLease() => $_ensure(6);

  @$pb.TagNumber(10)
  $0.NegotiateRequest get negotiate => $_getN(7);
  @$pb.TagNumber(10)
  set negotiate($0.NegotiateRequest v) {
    $_setField(10, v);
  }

  @$pb.TagNumber(10)
  $core.bool hasNegotiate() => $_has(7);
  @$pb.TagNumber(10)
  void clearNegotiate() => $_clearField(10);
  @$pb.TagNumber(10)
  $0.NegotiateRequest ensureNegotiate() => $_ensure(7);

  @$pb.TagNumber(11)
  ExecuteRequest get execute => $_getN(8);
  @$pb.TagNumber(11)
  set execute(ExecuteRequest v) {
    $_setField(11, v);
  }

  @$pb.TagNumber(11)
  $core.bool hasExecute() => $_has(8);
  @$pb.TagNumber(11)
  void clearExecute() => $_clearField(11);
  @$pb.TagNumber(11)
  ExecuteRequest ensureExecute() => $_ensure(8);

  @$pb.TagNumber(12)
  $0.CancelRequest get cancel => $_getN(9);
  @$pb.TagNumber(12)
  set cancel($0.CancelRequest v) {
    $_setField(12, v);
  }

  @$pb.TagNumber(12)
  $core.bool hasCancel() => $_has(9);
  @$pb.TagNumber(12)
  void clearCancel() => $_clearField(12);
  @$pb.TagNumber(12)
  $0.CancelRequest ensureCancel() => $_ensure(9);
}

enum ResponseEnvelope_Response { negotiate, execute, cancel, error, notSet }

class ResponseEnvelope extends $pb.GeneratedMessage {
  factory ResponseEnvelope({
    $core.int? protocolVersion,
    $core.String? schemaFingerprint,
    $core.String? requestId,
    $fixnum.Int64? completedUnixMs,
    $0.TraceContext? traceContext,
    $0.NegotiateResponse? negotiate,
    ExecuteResponse? execute,
    $0.CancelResponse? cancel,
    $0.StructuredError? error,
  }) {
    final $result = create();
    if (protocolVersion != null) {
      $result.protocolVersion = protocolVersion;
    }
    if (schemaFingerprint != null) {
      $result.schemaFingerprint = schemaFingerprint;
    }
    if (requestId != null) {
      $result.requestId = requestId;
    }
    if (completedUnixMs != null) {
      $result.completedUnixMs = completedUnixMs;
    }
    if (traceContext != null) {
      $result.traceContext = traceContext;
    }
    if (negotiate != null) {
      $result.negotiate = negotiate;
    }
    if (execute != null) {
      $result.execute = execute;
    }
    if (cancel != null) {
      $result.cancel = cancel;
    }
    if (error != null) {
      $result.error = error;
    }
    return $result;
  }
  ResponseEnvelope._() : super();
  factory ResponseEnvelope.fromBuffer($core.List<$core.int> i,
          [$pb.ExtensionRegistry r = $pb.ExtensionRegistry.EMPTY]) =>
      create()..mergeFromBuffer(i, r);
  factory ResponseEnvelope.fromJson($core.String i,
          [$pb.ExtensionRegistry r = $pb.ExtensionRegistry.EMPTY]) =>
      create()..mergeFromJson(i, r);

  static const $core.Map<$core.int, ResponseEnvelope_Response>
      _ResponseEnvelope_ResponseByTag = {
    10: ResponseEnvelope_Response.negotiate,
    11: ResponseEnvelope_Response.execute,
    12: ResponseEnvelope_Response.cancel,
    13: ResponseEnvelope_Response.error,
    0: ResponseEnvelope_Response.notSet
  };
  static final $pb.BuilderInfo _i = $pb.BuilderInfo(
      _omitMessageNames ? '' : 'ResponseEnvelope',
      package: const $pb.PackageName(_omitMessageNames ? '' : 'netpilot.v1'),
      createEmptyInstance: create)
    ..oo(0, [10, 11, 12, 13])
    ..a<$core.int>(
        1, _omitFieldNames ? '' : 'protocolVersion', $pb.PbFieldType.OU3)
    ..aOS(2, _omitFieldNames ? '' : 'schemaFingerprint')
    ..aOS(3, _omitFieldNames ? '' : 'requestId')
    ..aInt64(4, _omitFieldNames ? '' : 'completedUnixMs')
    ..aOM<$0.TraceContext>(5, _omitFieldNames ? '' : 'traceContext',
        subBuilder: $0.TraceContext.create)
    ..aOM<$0.NegotiateResponse>(10, _omitFieldNames ? '' : 'negotiate',
        subBuilder: $0.NegotiateResponse.create)
    ..aOM<ExecuteResponse>(11, _omitFieldNames ? '' : 'execute',
        subBuilder: ExecuteResponse.create)
    ..aOM<$0.CancelResponse>(12, _omitFieldNames ? '' : 'cancel',
        subBuilder: $0.CancelResponse.create)
    ..aOM<$0.StructuredError>(13, _omitFieldNames ? '' : 'error',
        subBuilder: $0.StructuredError.create)
    ..hasRequiredFields = false;

  @$core.Deprecated('Using this can add significant overhead to your binary. '
      'Use [GeneratedMessageGenericExtensions.deepCopy] instead. '
      'Will be removed in next major version')
  ResponseEnvelope clone() => ResponseEnvelope()..mergeFromMessage(this);
  @$core.Deprecated('Using this can add significant overhead to your binary. '
      'Use [GeneratedMessageGenericExtensions.rebuild] instead. '
      'Will be removed in next major version')
  ResponseEnvelope copyWith(void Function(ResponseEnvelope) updates) =>
      super.copyWith((message) => updates(message as ResponseEnvelope))
          as ResponseEnvelope;

  $pb.BuilderInfo get info_ => _i;

  @$core.pragma('dart2js:noInline')
  static ResponseEnvelope create() => ResponseEnvelope._();
  ResponseEnvelope createEmptyInstance() => create();
  static $pb.PbList<ResponseEnvelope> createRepeated() =>
      $pb.PbList<ResponseEnvelope>();
  @$core.pragma('dart2js:noInline')
  static ResponseEnvelope getDefault() => _defaultInstance ??=
      $pb.GeneratedMessage.$_defaultFor<ResponseEnvelope>(create);
  static ResponseEnvelope? _defaultInstance;

  ResponseEnvelope_Response whichResponse() =>
      _ResponseEnvelope_ResponseByTag[$_whichOneof(0)]!;
  void clearResponse() => $_clearField($_whichOneof(0));

  @$pb.TagNumber(1)
  $core.int get protocolVersion => $_getIZ(0);
  @$pb.TagNumber(1)
  set protocolVersion($core.int v) {
    $_setUnsignedInt32(0, v);
  }

  @$pb.TagNumber(1)
  $core.bool hasProtocolVersion() => $_has(0);
  @$pb.TagNumber(1)
  void clearProtocolVersion() => $_clearField(1);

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
  $core.String get requestId => $_getSZ(2);
  @$pb.TagNumber(3)
  set requestId($core.String v) {
    $_setString(2, v);
  }

  @$pb.TagNumber(3)
  $core.bool hasRequestId() => $_has(2);
  @$pb.TagNumber(3)
  void clearRequestId() => $_clearField(3);

  @$pb.TagNumber(4)
  $fixnum.Int64 get completedUnixMs => $_getI64(3);
  @$pb.TagNumber(4)
  set completedUnixMs($fixnum.Int64 v) {
    $_setInt64(3, v);
  }

  @$pb.TagNumber(4)
  $core.bool hasCompletedUnixMs() => $_has(3);
  @$pb.TagNumber(4)
  void clearCompletedUnixMs() => $_clearField(4);

  /// Absent when the request had no trace context. Otherwise this preserves the
  /// request trace identifier; a host may create a new response parent span.
  @$pb.TagNumber(5)
  $0.TraceContext get traceContext => $_getN(4);
  @$pb.TagNumber(5)
  set traceContext($0.TraceContext v) {
    $_setField(5, v);
  }

  @$pb.TagNumber(5)
  $core.bool hasTraceContext() => $_has(4);
  @$pb.TagNumber(5)
  void clearTraceContext() => $_clearField(5);
  @$pb.TagNumber(5)
  $0.TraceContext ensureTraceContext() => $_ensure(4);

  @$pb.TagNumber(10)
  $0.NegotiateResponse get negotiate => $_getN(5);
  @$pb.TagNumber(10)
  set negotiate($0.NegotiateResponse v) {
    $_setField(10, v);
  }

  @$pb.TagNumber(10)
  $core.bool hasNegotiate() => $_has(5);
  @$pb.TagNumber(10)
  void clearNegotiate() => $_clearField(10);
  @$pb.TagNumber(10)
  $0.NegotiateResponse ensureNegotiate() => $_ensure(5);

  @$pb.TagNumber(11)
  ExecuteResponse get execute => $_getN(6);
  @$pb.TagNumber(11)
  set execute(ExecuteResponse v) {
    $_setField(11, v);
  }

  @$pb.TagNumber(11)
  $core.bool hasExecute() => $_has(6);
  @$pb.TagNumber(11)
  void clearExecute() => $_clearField(11);
  @$pb.TagNumber(11)
  ExecuteResponse ensureExecute() => $_ensure(6);

  @$pb.TagNumber(12)
  $0.CancelResponse get cancel => $_getN(7);
  @$pb.TagNumber(12)
  set cancel($0.CancelResponse v) {
    $_setField(12, v);
  }

  @$pb.TagNumber(12)
  $core.bool hasCancel() => $_has(7);
  @$pb.TagNumber(12)
  void clearCancel() => $_clearField(12);
  @$pb.TagNumber(12)
  $0.CancelResponse ensureCancel() => $_ensure(7);

  @$pb.TagNumber(13)
  $0.StructuredError get error => $_getN(8);
  @$pb.TagNumber(13)
  set error($0.StructuredError v) {
    $_setField(13, v);
  }

  @$pb.TagNumber(13)
  $core.bool hasError() => $_has(8);
  @$pb.TagNumber(13)
  void clearError() => $_clearField(13);
  @$pb.TagNumber(13)
  $0.StructuredError ensureError() => $_ensure(8);
}

const _omitFieldNames = $core.bool.fromEnvironment('protobuf.omit_field_names');
const _omitMessageNames =
    $core.bool.fromEnvironment('protobuf.omit_message_names');
