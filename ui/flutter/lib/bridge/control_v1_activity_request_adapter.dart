import 'dart:convert';

import 'package:crypto/crypto.dart';
import 'package:fixnum/fixnum.dart';
import 'package:netpilot/bridge/gen/netpilot/v1/common.pb.dart' as common;
import 'package:netpilot/bridge/gen/netpilot/v1/read_models.pb.dart' as pb;

import 'models.dart';

const int controlV1ActivityRequestMaxTtlMs = 120000;
const int controlV1ActivityRequestDefaultMaxQueries = 120;
const int controlV1ActivityRequestHardMaxQueries = 120;

const String controlV1EnsureNotificationPermissionPayloadFingerprint =
    'sha256:44136fa355b3678a1146ad16f7e8649e94fb4fc21fe77e8310c060f61caaff8a';

typedef ControlV1ActivityRequestClock = int Function();
typedef ControlV1ActivityRequestNonce = String Function();

enum ControlV1ActivityRequestState {
  pending,
  completed,
  cancelled,
  expired,
  failed,
}

enum ControlV1PlatformSettingsDestination {
  applicationDetails,
  general,
  batteryOptimization,
}

final class ControlV1PlatformSettingsEvidence {
  const ControlV1PlatformSettingsEvidence({
    required this.requestedDestination,
    required this.launchedDestination,
    required this.usedFallback,
    required this.launchFence,
    required this.resumedFence,
  });

  final ControlV1PlatformSettingsDestination requestedDestination;
  final ControlV1PlatformSettingsDestination launchedDestination;
  final bool usedFallback;
  final ControlV1ActivityResumeFenceView launchFence;
  final ControlV1ActivityResumeFenceView resumedFence;
}

pb.SettingsDestination controlV1PlatformSettingsDestinationProto(
  ControlV1PlatformSettingsDestination destination,
) =>
    switch (destination) {
      ControlV1PlatformSettingsDestination.applicationDetails =>
        pb.SettingsDestination.SETTINGS_DESTINATION_APPLICATION_DETAILS,
      ControlV1PlatformSettingsDestination.general =>
        pb.SettingsDestination.SETTINGS_DESTINATION_GENERAL,
      ControlV1PlatformSettingsDestination.batteryOptimization =>
        pb.SettingsDestination.SETTINGS_DESTINATION_BATTERY_OPTIMIZATION,
    };

ControlV1PlatformSettingsDestination _controlV1PlatformSettingsDestination(
  pb.SettingsDestination destination,
) =>
    switch (destination) {
      pb.SettingsDestination.SETTINGS_DESTINATION_APPLICATION_DETAILS =>
        ControlV1PlatformSettingsDestination.applicationDetails,
      pb.SettingsDestination.SETTINGS_DESTINATION_GENERAL =>
        ControlV1PlatformSettingsDestination.general,
      pb.SettingsDestination.SETTINGS_DESTINATION_BATTERY_OPTIMIZATION =>
        ControlV1PlatformSettingsDestination.batteryOptimization,
      _ => throw const FormatException(
          'open settings evidence contains an unspecified destination',
        ),
    };

/// Immutable identity retained across begin retries and later query calls.
///
/// The generated protobuf is cloned on both input and output. An OP208 handle
/// also retains the immutable destination because it is excluded from query
/// payloads but remains necessary for validating Host fallback evidence.
final class ControlV1ActivityRequestHandle {
  ControlV1ActivityRequestHandle._(
    pb.ActivityRequestRef ref, {
    this.settingsDestination,
  }) : _ref = ref.clone();

  factory ControlV1ActivityRequestHandle.ensureNotificationPermission(
    pb.ActivityRequestRef ref,
  ) {
    _validateActivityRequestRef(
      ref,
      operation: common.Operation.OPERATION_ENSURE_NOTIFICATION_PERMISSION,
      payloadFingerprint:
          controlV1EnsureNotificationPermissionPayloadFingerprint,
    );
    return ControlV1ActivityRequestHandle._(ref);
  }

  factory ControlV1ActivityRequestHandle.openSettings(
    pb.ActivityRequestRef ref, {
    required pb.SettingsDestination destination,
  }) {
    _requireSettingsDestination(destination);
    _validateActivityRequestRef(
      ref,
      operation: common.Operation.OPERATION_OPEN_APP_SETTINGS,
      payloadFingerprint: controlV1OpenSettingsPayloadFingerprint(destination),
    );
    return ControlV1ActivityRequestHandle._(
      ref,
      settingsDestination: destination,
    );
  }

  final pb.ActivityRequestRef _ref;
  final pb.SettingsDestination? settingsDestination;

  String get logicalId => _ref.logicalId;
  common.Operation get operation => _ref.operation;
  String get payloadFingerprint => _ref.payloadFingerprint;
  int get createdUnixMs => _ref.createdUnixMs.toInt();
  int get expiresUnixMs => _ref.expiresUnixMs.toInt();

  pb.ActivityRequestRef toProto() => _ref.clone();
}

final class ControlV1ActivityRequestBegin<T> {
  const ControlV1ActivityRequestBegin({
    required this.handle,
    required this.request,
  });

  final ControlV1ActivityRequestHandle handle;
  final T request;
}

final class ControlV1ActivityRequestReceiptView {
  ControlV1ActivityRequestReceiptView._({
    required this.handle,
    required this.state,
    required this.replayed,
    required this.updatedUnixMs,
    required this.terminalUnixMs,
    common.StructuredError? terminalError,
  }) : _terminalError = terminalError?.clone();

  final ControlV1ActivityRequestHandle handle;
  final ControlV1ActivityRequestState state;
  final bool replayed;
  final int updatedUnixMs;
  final int? terminalUnixMs;
  final common.StructuredError? _terminalError;

  common.StructuredError? get terminalError => _terminalError?.clone();
  bool get isTerminal => state != ControlV1ActivityRequestState.pending;
}

abstract interface class ControlV1ActivityRequestResult {
  ControlV1ActivityRequestReceiptView get receipt;
}

final class ControlV1NotificationPermissionActivityView {
  const ControlV1NotificationPermissionActivityView({
    required this.granted,
    required this.required,
    required this.requested,
    required this.permanentlyDenied,
  });

  final bool granted;
  final bool required;
  final bool requested;
  final bool permanentlyDenied;

  NotificationPermissionView toNotificationPermissionView() =>
      NotificationPermissionView(
        granted: granted,
        required: required,
        requested: requested,
      );
}

final class ControlV1EnsureNotificationPermissionResult
    implements ControlV1ActivityRequestResult {
  const ControlV1EnsureNotificationPermissionResult({
    required this.receipt,
    this.permission,
    this.cancellationReason,
    this.expiredUnixMs,
  });

  @override
  final ControlV1ActivityRequestReceiptView receipt;
  final ControlV1NotificationPermissionActivityView? permission;
  final String? cancellationReason;
  final int? expiredUnixMs;
}

final class ControlV1ActivityResumeFenceView {
  const ControlV1ActivityResumeFenceView({
    required this.activityGeneration,
    required this.resumeSequence,
  });

  final int activityGeneration;
  final int resumeSequence;
}

final class ControlV1SettingsActivityView {
  const ControlV1SettingsActivityView({
    required this.requestedDestination,
    required this.launchedDestination,
    required this.requested,
    required this.launched,
    required this.launchFence,
    required this.resumedFence,
  });

  final pb.SettingsDestination requestedDestination;
  final pb.SettingsDestination? launchedDestination;
  final bool requested;
  final bool launched;
  final ControlV1ActivityResumeFenceView launchFence;
  final ControlV1ActivityResumeFenceView? resumedFence;

  bool get usedFallback =>
      launchedDestination != null &&
      launchedDestination != requestedDestination;

  ControlV1PlatformSettingsEvidence toPlatformEvidence() {
    final launched = launchedDestination;
    final resumed = resumedFence;
    if (!this.launched || launched == null || resumed == null) {
      throw const FormatException(
        'open settings completion omitted immutable launch evidence',
      );
    }
    return ControlV1PlatformSettingsEvidence(
      requestedDestination:
          _controlV1PlatformSettingsDestination(requestedDestination),
      launchedDestination: _controlV1PlatformSettingsDestination(launched),
      usedFallback: usedFallback,
      launchFence: launchFence,
      resumedFence: resumed,
    );
  }
}

final class ControlV1OpenSettingsResult
    implements ControlV1ActivityRequestResult {
  const ControlV1OpenSettingsResult({
    required this.receipt,
    required this.activity,
    this.cancellationReason,
    this.expiredUnixMs,
  });

  @override
  final ControlV1ActivityRequestReceiptView receipt;
  final ControlV1SettingsActivityView activity;
  final String? cancellationReason;
  final int? expiredUnixMs;
}

/// Immutable query budget for one Activity request.
///
/// Transport and delay policy remain outside this model. A caller must replace
/// the state with [afterQuery] after each query, which prevents an accidental
/// unbounded loop and rejects stale Host snapshots.
final class ControlV1ActivityRequestPollingState<
    T extends ControlV1ActivityRequestResult> {
  ControlV1ActivityRequestPollingState({
    required T initial,
    this.maxQueries = controlV1ActivityRequestDefaultMaxQueries,
  })  : _last = initial,
        queries = 0 {
    _requirePollLimit(maxQueries);
  }

  ControlV1ActivityRequestPollingState._({
    required T last,
    required this.maxQueries,
    required this.queries,
  }) : _last = last;

  final T _last;
  final int maxQueries;
  final int queries;

  T get last => _last;
  ControlV1ActivityRequestHandle get handle => _last.receipt.handle;
  bool get canQuery =>
      _last.receipt.state == ControlV1ActivityRequestState.pending &&
      queries < maxQueries;
  bool get exhausted =>
      _last.receipt.state == ControlV1ActivityRequestState.pending &&
      queries >= maxQueries;

  ControlV1ActivityRequestPollingState<T> afterQuery(T result) {
    if (!canQuery) {
      throw StateError('Activity request polling is terminal or exhausted');
    }
    if (!_sameActivityRequestHandle(handle, result.receipt.handle)) {
      throw const FormatException(
        'Activity request query returned a different strong ref',
      );
    }
    if (result.receipt.updatedUnixMs < _last.receipt.updatedUnixMs) {
      throw const FormatException(
        'Activity request query returned a stale receipt',
      );
    }
    _validateActivityRequestPollingProgress(_last, result);
    return ControlV1ActivityRequestPollingState._(
      last: result,
      maxQueries: maxQueries,
      queries: queries + 1,
    );
  }
}

/// Pure OP207/OP208 generated-proto adapter. It performs no transport calls.
final class ControlV1ActivityRequestAdapter {
  ControlV1ActivityRequestAdapter({
    required ControlV1ActivityRequestClock clock,
    required ControlV1ActivityRequestNonce nonce,
    this.defaultTtlMs = controlV1ActivityRequestMaxTtlMs,
  })  : _clock = clock,
        _nonce = nonce {
    _requireTtl(defaultTtlMs);
  }

  final ControlV1ActivityRequestClock _clock;
  final ControlV1ActivityRequestNonce _nonce;
  final int defaultTtlMs;

  ControlV1ActivityRequestBegin<pb.EnsureNotificationPermissionRequest>
      beginEnsureNotificationPermission({int? ttlMs}) {
    final ref = _newRef(
      operation: common.Operation.OPERATION_ENSURE_NOTIFICATION_PERMISSION,
      payloadFingerprint:
          controlV1EnsureNotificationPermissionPayloadFingerprint,
      ttlMs: ttlMs ?? defaultTtlMs,
    );
    final handle =
        ControlV1ActivityRequestHandle.ensureNotificationPermission(ref);
    return ControlV1ActivityRequestBegin(
      handle: handle,
      request: pb.EnsureNotificationPermissionRequest(
        begin: pb.BeginEnsureNotificationPermissionRequest(ref: ref.clone()),
      ),
    );
  }

  pb.EnsureNotificationPermissionRequest queryEnsureNotificationPermission(
    ControlV1ActivityRequestHandle handle,
  ) {
    _requireHandleOperation(
      handle,
      common.Operation.OPERATION_ENSURE_NOTIFICATION_PERMISSION,
    );
    return pb.EnsureNotificationPermissionRequest(
      query: pb.QueryActivityRequest(ref: handle.toProto()),
    );
  }

  ControlV1EnsureNotificationPermissionResult
      parseEnsureNotificationPermissionResponse(
    pb.EnsureNotificationPermissionResponse response, {
    required ControlV1ActivityRequestHandle expected,
  }) {
    _requireHandleOperation(
      expected,
      common.Operation.OPERATION_ENSURE_NOTIFICATION_PERMISSION,
    );
    final receipt =
        _parseReceipt(response.receipt, response.hasReceipt(), expected);
    ControlV1NotificationPermissionActivityView? permission;
    String? cancellationReason;
    int? expiredUnixMs;

    switch (receipt.state) {
      case ControlV1ActivityRequestState.pending:
      case ControlV1ActivityRequestState.failed:
        if (response.whichOutcome() !=
            pb.EnsureNotificationPermissionResponse_Outcome.notSet) {
          throw const FormatException(
            'notification permission response has an outcome for its state',
          );
        }
      case ControlV1ActivityRequestState.completed:
        if (response.whichOutcome() !=
            pb.EnsureNotificationPermissionResponse_Outcome.completed) {
          throw const FormatException(
            'completed notification permission response omitted its outcome',
          );
        }
        permission = _permissionView(response.completed);
      case ControlV1ActivityRequestState.cancelled:
        if (response.whichOutcome() !=
            pb.EnsureNotificationPermissionResponse_Outcome.cancelled) {
          throw const FormatException(
            'cancelled notification permission response omitted its outcome',
          );
        }
        cancellationReason = _cancellationReason(response.cancelled);
      case ControlV1ActivityRequestState.expired:
        if (response.whichOutcome() !=
            pb.EnsureNotificationPermissionResponse_Outcome.expired) {
          throw const FormatException(
            'expired notification permission response omitted its outcome',
          );
        }
        expiredUnixMs = _expiredUnixMs(response.expired, expected);
    }
    return ControlV1EnsureNotificationPermissionResult(
      receipt: receipt,
      permission: permission,
      cancellationReason: cancellationReason,
      expiredUnixMs: expiredUnixMs,
    );
  }

  ControlV1ActivityRequestBegin<pb.OpenSettingsRequest> beginOpenSettings(
    pb.SettingsDestination destination, {
    int? ttlMs,
  }) {
    _requireSettingsDestination(destination);
    final ref = _newRef(
      operation: common.Operation.OPERATION_OPEN_APP_SETTINGS,
      payloadFingerprint: controlV1OpenSettingsPayloadFingerprint(destination),
      ttlMs: ttlMs ?? defaultTtlMs,
    );
    final handle = ControlV1ActivityRequestHandle.openSettings(
      ref,
      destination: destination,
    );
    return ControlV1ActivityRequestBegin(
      handle: handle,
      request: pb.OpenSettingsRequest(
        begin: pb.BeginOpenSettingsRequest(
          ref: ref.clone(),
          destination: destination,
        ),
      ),
    );
  }

  pb.OpenSettingsRequest queryOpenSettings(
    ControlV1ActivityRequestHandle handle,
  ) {
    _requireHandleOperation(
      handle,
      common.Operation.OPERATION_OPEN_APP_SETTINGS,
    );
    if (handle.settingsDestination == null) {
      throw ArgumentError(
        'OP208 Activity request handle omitted its destination',
      );
    }
    return pb.OpenSettingsRequest(
      query: pb.QueryActivityRequest(ref: handle.toProto()),
    );
  }

  ControlV1OpenSettingsResult parseOpenSettingsResponse(
    pb.OpenSettingsResponse response, {
    required ControlV1ActivityRequestHandle expected,
  }) {
    _requireHandleOperation(
      expected,
      common.Operation.OPERATION_OPEN_APP_SETTINGS,
    );
    final expectedDestination = expected.settingsDestination;
    if (expectedDestination == null) {
      throw ArgumentError(
        'OP208 Activity request handle omitted its destination',
      );
    }
    final receipt =
        _parseReceipt(response.receipt, response.hasReceipt(), expected);
    if (!response.hasActivity()) {
      throw const FormatException(
        'open settings response omitted Activity launch evidence',
      );
    }
    final activity = _settingsActivityView(
      response.activity,
      expectedDestination,
    );
    String? cancellationReason;
    int? expiredUnixMs;

    switch (receipt.state) {
      case ControlV1ActivityRequestState.pending:
        if (response.whichOutcome() != pb.OpenSettingsResponse_Outcome.notSet ||
            !activity.launched ||
            activity.resumedFence != null) {
          throw const FormatException(
            'pending open settings response has invalid launch evidence',
          );
        }
      case ControlV1ActivityRequestState.failed:
        if (response.whichOutcome() != pb.OpenSettingsResponse_Outcome.notSet ||
            activity.resumedFence != null) {
          throw const FormatException(
            'failed open settings response has completion evidence',
          );
        }
      case ControlV1ActivityRequestState.completed:
        if (response.whichOutcome() !=
                pb.OpenSettingsResponse_Outcome.completed ||
            !activity.launched ||
            activity.resumedFence == null) {
          throw const FormatException(
            'completed open settings response lacks fresh resume evidence',
          );
        }
      case ControlV1ActivityRequestState.cancelled:
        if (response.whichOutcome() !=
                pb.OpenSettingsResponse_Outcome.cancelled ||
            activity.resumedFence != null) {
          throw const FormatException(
            'cancelled open settings response has invalid outcome evidence',
          );
        }
        cancellationReason = _cancellationReason(response.cancelled);
      case ControlV1ActivityRequestState.expired:
        if (response.whichOutcome() !=
                pb.OpenSettingsResponse_Outcome.expired ||
            activity.resumedFence != null) {
          throw const FormatException(
            'expired open settings response has invalid outcome evidence',
          );
        }
        expiredUnixMs = _expiredUnixMs(response.expired, expected);
    }
    return ControlV1OpenSettingsResult(
      receipt: receipt,
      activity: activity,
      cancellationReason: cancellationReason,
      expiredUnixMs: expiredUnixMs,
    );
  }

  pb.ActivityRequestRef _newRef({
    required common.Operation operation,
    required String payloadFingerprint,
    required int ttlMs,
  }) {
    _requireTtl(ttlMs);
    final createdUnixMs = _clock();
    if (createdUnixMs <= 0 || createdUnixMs > _maxInt64 - ttlMs) {
      throw StateError(
        'system clock cannot create an Activity request reference',
      );
    }
    final nonce = _nonce();
    if (!_noncePattern.hasMatch(nonce) || nonce == _zeroNonce) {
      throw StateError(
        'Activity request nonce must be non-zero lowercase 32-hex',
      );
    }
    final expiresUnixMs = createdUnixMs + ttlMs;
    final operationNumber = operation.value;
    return pb.ActivityRequestRef(
      logicalId: 'a1:$operationNumber:$createdUnixMs:$expiresUnixMs:$nonce',
      operation: operation,
      payloadFingerprint: payloadFingerprint,
      createdUnixMs: Int64(createdUnixMs),
      expiresUnixMs: Int64(expiresUnixMs),
    );
  }
}

String controlV1OpenSettingsPayloadFingerprint(
  pb.SettingsDestination destination,
) {
  _requireSettingsDestination(destination);
  final canonical = '{"destination":${jsonEncode(destination.name)}}';
  return 'sha256:${sha256.convert(utf8.encode(canonical))}';
}

ControlV1ActivityRequestReceiptView _parseReceipt(
  pb.ActivityRequestReceipt receipt,
  bool hasReceipt,
  ControlV1ActivityRequestHandle expected,
) {
  if (!hasReceipt ||
      !receipt.hasRef() ||
      !receipt.hasState() ||
      !receipt.hasReplayed() ||
      !receipt.hasUpdatedUnixMs()) {
    throw const FormatException(
      'Activity request receipt omitted required field presence',
    );
  }
  _validateActivityRequestRef(
    receipt.ref,
    operation: expected.operation,
    payloadFingerprint: expected.payloadFingerprint,
  );
  if (!_sameActivityRequestRef(receipt.ref, expected.toProto())) {
    throw const FormatException(
      'Activity request receipt returned a different strong ref',
    );
  }
  final state = _activityRequestState(receipt.state);
  final updatedUnixMs = receipt.updatedUnixMs.toInt();
  if (updatedUnixMs < expected.createdUnixMs) {
    throw const FormatException('Activity request receipt predates its ref');
  }
  final terminalUnixMs =
      receipt.hasTerminalUnixMs() ? receipt.terminalUnixMs.toInt() : null;
  if (state == ControlV1ActivityRequestState.pending) {
    if (terminalUnixMs != null ||
        receipt.hasTerminalError() ||
        updatedUnixMs >= expected.expiresUnixMs) {
      throw const FormatException(
        'pending Activity request receipt contains terminal or expired evidence',
      );
    }
  } else {
    if (terminalUnixMs == null || terminalUnixMs != updatedUnixMs) {
      throw const FormatException(
        'terminal Activity request receipt has inconsistent timestamps',
      );
    }
    if (state == ControlV1ActivityRequestState.failed) {
      if (!receipt.hasTerminalError()) {
        throw const FormatException(
          'failed Activity request receipt omitted its structured error',
        );
      }
      _validateTerminalError(receipt.terminalError);
    } else if (receipt.hasTerminalError()) {
      throw const FormatException(
        'non-failed Activity request receipt contains a terminal error',
      );
    }
    if (state == ControlV1ActivityRequestState.expired) {
      if (terminalUnixMs < expected.expiresUnixMs) {
        throw const FormatException(
          'expired Activity request receipt predates its expiry',
        );
      }
    } else if (terminalUnixMs >= expected.expiresUnixMs) {
      throw const FormatException(
        'non-expired Activity request receipt reached its expiry',
      );
    }
  }
  return ControlV1ActivityRequestReceiptView._(
    handle: expected,
    state: state,
    replayed: receipt.replayed,
    updatedUnixMs: updatedUnixMs,
    terminalUnixMs: terminalUnixMs,
    terminalError: receipt.hasTerminalError() ? receipt.terminalError : null,
  );
}

ControlV1NotificationPermissionActivityView _permissionView(
  pb.NotificationPermissionStatusResponse value,
) {
  if (!value.hasGranted() ||
      !value.hasRequired() ||
      !value.hasRequested() ||
      !value.hasPermanentlyDenied()) {
    throw const FormatException(
      'notification permission outcome omitted required flag presence',
    );
  }
  if (value.permanentlyDenied &&
      (value.granted || !value.required || !value.requested)) {
    throw const FormatException(
      'notification permission permanent denial is inconsistent',
    );
  }
  return ControlV1NotificationPermissionActivityView(
    granted: value.granted,
    required: value.required,
    requested: value.requested,
    permanentlyDenied: value.permanentlyDenied,
  );
}

ControlV1SettingsActivityView _settingsActivityView(
  pb.SettingsActivityStatus value,
  pb.SettingsDestination expectedDestination,
) {
  if (!value.hasRequestedDestination() ||
      !value.hasRequested() ||
      !value.hasLaunched() ||
      !value.hasLaunchFence()) {
    throw const FormatException(
      'open settings response omitted required Activity status presence',
    );
  }
  _requireSettingsDestinationValue(value.requestedDestination);
  if (value.requestedDestination != expectedDestination || !value.requested) {
    throw const FormatException(
      'open settings response changed its requested destination',
    );
  }
  final launchFence = _resumeFence(value.launchFence, 'launch');
  final launchedDestination =
      value.hasLaunchedDestination() ? value.launchedDestination : null;
  if (value.launched != (launchedDestination != null)) {
    throw const FormatException(
      'open settings launch flag differs from its actual destination',
    );
  }
  if (launchedDestination != null) {
    _requireSettingsDestinationValue(launchedDestination);
    if (!_allowedSettingsFallback(expectedDestination, launchedDestination)) {
      throw const FormatException(
        'open settings response reported an invalid destination fallback',
      );
    }
  }
  final resumedFence = value.hasResumedFence()
      ? _resumeFence(value.resumedFence, 'resumed')
      : null;
  if (resumedFence != null &&
      !_isStrictlyNewerResumeFence(resumedFence, launchFence)) {
    throw const FormatException(
      'open settings response contains a stale Activity resume fence',
    );
  }
  return ControlV1SettingsActivityView(
    requestedDestination: value.requestedDestination,
    launchedDestination: launchedDestination,
    requested: value.requested,
    launched: value.launched,
    launchFence: launchFence,
    resumedFence: resumedFence,
  );
}

ControlV1ActivityResumeFenceView _resumeFence(
  pb.ActivityResumeFence value,
  String kind,
) {
  if (!value.hasActivityGeneration() ||
      !value.hasResumeSequence() ||
      value.activityGeneration <= Int64.ZERO ||
      value.resumeSequence <= Int64.ZERO) {
    throw FormatException(
      'open settings $kind fence is incomplete or non-positive',
    );
  }
  return ControlV1ActivityResumeFenceView(
    activityGeneration: value.activityGeneration.toInt(),
    resumeSequence: value.resumeSequence.toInt(),
  );
}

String _cancellationReason(pb.ActivityRequestCancelled value) {
  if (!value.hasReason() ||
      value.reason.isEmpty ||
      value.reason != value.reason.trim() ||
      value.reason.length > 256) {
    throw const FormatException(
      'Activity request cancellation reason is not canonical',
    );
  }
  return value.reason;
}

int _expiredUnixMs(
  pb.ActivityRequestExpired value,
  ControlV1ActivityRequestHandle expected,
) {
  if (!value.hasExpiredUnixMs() ||
      value.expiredUnixMs.toInt() != expected.expiresUnixMs) {
    throw const FormatException(
      'Activity request expiration outcome differs from its ref',
    );
  }
  return value.expiredUnixMs.toInt();
}

void _validateTerminalError(common.StructuredError error) {
  if (!error.hasCode() ||
      error.code == common.ErrorCode.ERROR_CODE_UNSPECIFIED ||
      !error.hasOrigin() ||
      error.origin != common.ErrorOrigin.ERROR_ORIGIN_PLATFORM_HOST ||
      !error.hasMessage() ||
      error.message.isEmpty ||
      error.message != error.message.trim()) {
    throw const FormatException(
      'Activity request terminal error is incomplete or non-canonical',
    );
  }
}

void _validateActivityRequestPollingProgress(
  ControlV1ActivityRequestResult previous,
  ControlV1ActivityRequestResult next,
) {
  if (previous.runtimeType != next.runtimeType) {
    throw const FormatException(
      'Activity request query changed its typed result family',
    );
  }
  if (previous is! ControlV1OpenSettingsResult ||
      next is! ControlV1OpenSettingsResult) {
    return;
  }
  final before = previous.activity;
  final after = next.activity;
  if (before.requestedDestination != after.requestedDestination ||
      before.requested != after.requested ||
      before.launched != after.launched ||
      before.launchedDestination != after.launchedDestination ||
      !_sameResumeFence(before.launchFence, after.launchFence) ||
      (before.resumedFence != null &&
          (after.resumedFence == null ||
              !_sameResumeFence(before.resumedFence!, after.resumedFence!)))) {
    throw const FormatException(
      'open settings query rewrote immutable Activity launch evidence',
    );
  }
}

bool _sameResumeFence(
  ControlV1ActivityResumeFenceView left,
  ControlV1ActivityResumeFenceView right,
) =>
    left.activityGeneration == right.activityGeneration &&
    left.resumeSequence == right.resumeSequence;

bool _isStrictlyNewerResumeFence(
  ControlV1ActivityResumeFenceView candidate,
  ControlV1ActivityResumeFenceView previous,
) =>
    candidate.activityGeneration > previous.activityGeneration ||
    candidate.activityGeneration == previous.activityGeneration &&
        candidate.resumeSequence > previous.resumeSequence;

ControlV1ActivityRequestState _activityRequestState(
  pb.ActivityRequestState state,
) {
  if (state == pb.ActivityRequestState.ACTIVITY_REQUEST_STATE_PENDING) {
    return ControlV1ActivityRequestState.pending;
  }
  if (state == pb.ActivityRequestState.ACTIVITY_REQUEST_STATE_COMPLETED) {
    return ControlV1ActivityRequestState.completed;
  }
  if (state == pb.ActivityRequestState.ACTIVITY_REQUEST_STATE_CANCELLED) {
    return ControlV1ActivityRequestState.cancelled;
  }
  if (state == pb.ActivityRequestState.ACTIVITY_REQUEST_STATE_EXPIRED) {
    return ControlV1ActivityRequestState.expired;
  }
  if (state == pb.ActivityRequestState.ACTIVITY_REQUEST_STATE_FAILED) {
    return ControlV1ActivityRequestState.failed;
  }
  throw const FormatException('Activity request receipt has an invalid state');
}

void _validateActivityRequestRef(
  pb.ActivityRequestRef ref, {
  required common.Operation operation,
  required String payloadFingerprint,
}) {
  if (!ref.hasLogicalId() ||
      !ref.hasOperation() ||
      !ref.hasPayloadFingerprint() ||
      !ref.hasCreatedUnixMs() ||
      !ref.hasExpiresUnixMs()) {
    throw const FormatException(
      'Activity request ref omitted required field presence',
    );
  }
  final created = ref.createdUnixMs.toInt();
  final expires = ref.expiresUnixMs.toInt();
  if (ref.operation != operation ||
      ref.payloadFingerprint != payloadFingerprint ||
      created <= 0 ||
      expires <= created ||
      expires - created > controlV1ActivityRequestMaxTtlMs) {
    throw const FormatException(
      'Activity request ref operation, fingerprint, or lifetime is invalid',
    );
  }
  final match = _logicalIdPattern.firstMatch(ref.logicalId);
  if (match == null ||
      int.tryParse(match.group(1)!) != operation.value ||
      int.tryParse(match.group(2)!) != created ||
      int.tryParse(match.group(3)!) != expires ||
      match.group(4) == _zeroNonce) {
    throw const FormatException(
      'Activity request logical ID is not bound to its strong ref',
    );
  }
}

void _requireHandleOperation(
  ControlV1ActivityRequestHandle handle,
  common.Operation operation,
) {
  if (handle.operation != operation) {
    throw ArgumentError('Activity request handle has the wrong operation');
  }
}

void _requireSettingsDestination(pb.SettingsDestination destination) {
  if (!_supportedSettingsDestinations.contains(destination)) {
    throw ArgumentError.value(
      destination,
      'destination',
      'must be a recognized non-unspecified settings destination',
    );
  }
}

void _requireSettingsDestinationValue(pb.SettingsDestination destination) {
  if (!_supportedSettingsDestinations.contains(destination)) {
    throw const FormatException(
      'open settings response has an invalid destination',
    );
  }
}

bool _allowedSettingsFallback(
  pb.SettingsDestination requested,
  pb.SettingsDestination launched,
) {
  if (requested ==
      pb.SettingsDestination.SETTINGS_DESTINATION_APPLICATION_DETAILS) {
    return launched == requested ||
        launched == pb.SettingsDestination.SETTINGS_DESTINATION_GENERAL;
  }
  if (requested == pb.SettingsDestination.SETTINGS_DESTINATION_GENERAL) {
    return launched == requested;
  }
  return launched == requested ||
      launched ==
          pb.SettingsDestination.SETTINGS_DESTINATION_APPLICATION_DETAILS ||
      launched == pb.SettingsDestination.SETTINGS_DESTINATION_GENERAL;
}

bool _sameActivityRequestHandle(
  ControlV1ActivityRequestHandle left,
  ControlV1ActivityRequestHandle right,
) =>
    _sameActivityRequestRef(left.toProto(), right.toProto()) &&
    left.settingsDestination == right.settingsDestination;

bool _sameActivityRequestRef(
  pb.ActivityRequestRef left,
  pb.ActivityRequestRef right,
) =>
    left.logicalId == right.logicalId &&
    left.operation == right.operation &&
    left.payloadFingerprint == right.payloadFingerprint &&
    left.createdUnixMs == right.createdUnixMs &&
    left.expiresUnixMs == right.expiresUnixMs;

void _requireTtl(int ttlMs) {
  if (ttlMs < 1 || ttlMs > controlV1ActivityRequestMaxTtlMs) {
    throw RangeError.range(
      ttlMs,
      1,
      controlV1ActivityRequestMaxTtlMs,
      'ttlMs',
    );
  }
}

void _requirePollLimit(int maxQueries) {
  if (maxQueries < 1 || maxQueries > controlV1ActivityRequestHardMaxQueries) {
    throw RangeError.range(
      maxQueries,
      1,
      controlV1ActivityRequestHardMaxQueries,
      'maxQueries',
    );
  }
}

const int _maxInt64 = 9223372036854775807;
const String _zeroNonce = '00000000000000000000000000000000';
final RegExp _noncePattern = RegExp(r'^[0-9a-f]{32}$');
final RegExp _logicalIdPattern = RegExp(
  r'^a1:(207|208):([1-9][0-9]*):([1-9][0-9]*):([0-9a-f]{32})$',
);
const Set<pb.SettingsDestination> _supportedSettingsDestinations = {
  pb.SettingsDestination.SETTINGS_DESTINATION_APPLICATION_DETAILS,
  pb.SettingsDestination.SETTINGS_DESTINATION_GENERAL,
  pb.SettingsDestination.SETTINGS_DESTINATION_BATTERY_OPTIMIZATION,
};
