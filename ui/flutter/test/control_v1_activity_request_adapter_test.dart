import 'dart:convert';
import 'dart:io';

import 'package:fixnum/fixnum.dart';
import 'package:flutter_test/flutter_test.dart';
import 'package:netpilot/bridge/control_v1_activity_request_adapter.dart';
import 'package:netpilot/bridge/gen/netpilot/v1/common.pb.dart' as common;
import 'package:netpilot/bridge/gen/netpilot/v1/read_models.pb.dart' as pb;

void main() {
  test('OP207 and OP208 begin refs match the canonical contract fixtures', () {
    final permissionFixture = _fixture(
      'ensure_notification_permission/begin.request.json',
    );
    final permissionRef = _fixtureRef(
      permissionFixture,
      'ensureNotificationPermission',
    );
    final permission = ControlV1ActivityRequestAdapter(
      clock: () => _createdUnixMs,
      nonce: () => '20711111111111111111111111111111',
    ).beginEnsureNotificationPermission(ttlMs: 90000);

    expect(permission.request.whichAction(),
        pb.EnsureNotificationPermissionRequest_Action.begin);
    expect(permission.handle.logicalId, permissionRef['logicalId']);
    expect(
      permission.handle.payloadFingerprint,
      permissionRef['payloadFingerprint'],
    );
    expect(
      permission.handle.payloadFingerprint,
      controlV1EnsureNotificationPermissionPayloadFingerprint,
    );
    expect(permission.request.begin.ref.writeToBuffer(),
        permission.handle.toProto().writeToBuffer());

    final settingsFixture = _fixture('open_app_settings/begin.request.json');
    final settingsRef = _fixtureRef(settingsFixture, 'openAppSettings');
    final settings = ControlV1ActivityRequestAdapter(
      clock: () => _createdUnixMs,
      nonce: () => '20811111111111111111111111111111',
    ).beginOpenSettings(
      pb.SettingsDestination.SETTINGS_DESTINATION_BATTERY_OPTIMIZATION,
    );

    expect(settings.request.whichAction(), pb.OpenSettingsRequest_Action.begin);
    expect(settings.handle.logicalId, settingsRef['logicalId']);
    expect(
        settings.handle.payloadFingerprint, settingsRef['payloadFingerprint']);
    expect(
      controlV1OpenSettingsPayloadFingerprint(
        pb.SettingsDestination.SETTINGS_DESTINATION_BATTERY_OPTIMIZATION,
      ),
      'sha256:5547219034f761a9042f8a3c7ca6f665ab1224a2263b9bef3bef9315bf5a397a',
    );
    expect(
      settings.request.begin.destination.name,
      settingsFixture['execute']['openAppSettings']['begin']['destination'],
    );
  });

  test('query builders preserve the strong ref and operation metadata', () {
    final adapter = _adapter();
    final permission = adapter.beginEnsureNotificationPermission();
    final settings = adapter.beginOpenSettings(
      pb.SettingsDestination.SETTINGS_DESTINATION_GENERAL,
    );

    final permissionQuery =
        adapter.queryEnsureNotificationPermission(permission.handle);
    final settingsQuery = adapter.queryOpenSettings(settings.handle);

    expect(permissionQuery.whichAction(),
        pb.EnsureNotificationPermissionRequest_Action.query);
    expect(permissionQuery.query.ref.writeToBuffer(),
        permission.handle.toProto().writeToBuffer());
    expect(settingsQuery.whichAction(), pb.OpenSettingsRequest_Action.query);
    expect(settingsQuery.query.ref.writeToBuffer(),
        settings.handle.toProto().writeToBuffer());
    expect(
      () => adapter.queryEnsureNotificationPermission(settings.handle),
      throwsArgumentError,
    );
  });

  test('ref creation and reconstruction reject weak nonce TTL and binding', () {
    expect(
      () => ControlV1ActivityRequestAdapter(
        clock: () => _createdUnixMs,
        nonce: () => '1' * 32,
        defaultTtlMs: controlV1ActivityRequestMaxTtlMs + 1,
      ),
      throwsRangeError,
    );
    expect(
      () => ControlV1ActivityRequestAdapter(
        clock: () => 0,
        nonce: () => '1' * 32,
      ).beginEnsureNotificationPermission(),
      throwsStateError,
    );
    expect(
      () => ControlV1ActivityRequestAdapter(
        clock: () => _createdUnixMs,
        nonce: () => '0' * 32,
      ).beginEnsureNotificationPermission(),
      throwsStateError,
    );
    expect(
      () => ControlV1ActivityRequestAdapter(
        clock: () => _createdUnixMs,
        nonce: () => 'A' * 32,
      ).beginEnsureNotificationPermission(),
      throwsStateError,
    );

    final valid = _adapter().beginEnsureNotificationPermission().handle;
    final zeroNonce = valid.toProto()
      ..logicalId =
          'a1:207:${valid.createdUnixMs}:${valid.expiresUnixMs}:${'0' * 32}';
    expect(
      () => ControlV1ActivityRequestHandle.ensureNotificationPermission(
        zeroNonce,
      ),
      throwsFormatException,
    );

    final overlong = valid.toProto()
      ..expiresUnixMs = Int64(
        valid.createdUnixMs + controlV1ActivityRequestMaxTtlMs + 1,
      )
      ..logicalId =
          'a1:207:${valid.createdUnixMs}:${valid.createdUnixMs + controlV1ActivityRequestMaxTtlMs + 1}:${'1' * 32}';
    expect(
      () => ControlV1ActivityRequestHandle.ensureNotificationPermission(
        overlong,
      ),
      throwsFormatException,
    );
  });

  test('OP207 preserves pending replay and rejects a mismatched valid ref', () {
    final adapter = _adapter();
    final begin = adapter.beginEnsureNotificationPermission();
    final pending = _permissionResponse(
      begin.handle,
      state: pb.ActivityRequestState.ACTIVITY_REQUEST_STATE_PENDING,
      replayed: true,
      updatedUnixMs: _createdUnixMs + 9,
    );

    final result = adapter.parseEnsureNotificationPermissionResponse(
      pending,
      expected: begin.handle,
    );

    expect(result.receipt.state, ControlV1ActivityRequestState.pending);
    expect(result.receipt.replayed, isTrue);
    expect(result.receipt.isTerminal, isFalse);
    expect(result.permission, isNull);

    final other =
        _adapter(nonce: '2' * 32).beginEnsureNotificationPermission().handle;
    pending.receipt.ref = other.toProto();
    expect(
      () => adapter.parseEnsureNotificationPermissionResponse(
        pending,
        expected: begin.handle,
      ),
      throwsFormatException,
    );
  });

  test('OP207 completed permission validates all flags and permanent denial',
      () {
    final adapter = _adapter();
    final handle = adapter.beginEnsureNotificationPermission().handle;
    final completed = _permissionResponse(
      handle,
      state: pb.ActivityRequestState.ACTIVITY_REQUEST_STATE_COMPLETED,
      updatedUnixMs: _createdUnixMs + 100,
      permission: pb.NotificationPermissionStatusResponse(
        granted: false,
        required: true,
        requested: true,
        permanentlyDenied: true,
      ),
    );

    final result = adapter.parseEnsureNotificationPermissionResponse(
      completed,
      expected: handle,
    );

    expect(result.receipt.isTerminal, isTrue);
    expect(result.permission?.permanentlyDenied, isTrue);
    expect(result.permission?.toNotificationPermissionView().granted, isFalse);

    completed.completed.clearPermanentlyDenied();
    expect(
      () => adapter.parseEnsureNotificationPermissionResponse(
        completed,
        expected: handle,
      ),
      throwsFormatException,
    );
    completed.completed = pb.NotificationPermissionStatusResponse(
      granted: true,
      required: true,
      requested: true,
      permanentlyDenied: true,
    );
    expect(
      () => adapter.parseEnsureNotificationPermissionResponse(
        completed,
        expected: handle,
      ),
      throwsFormatException,
    );
  });

  test('OP207 maps cancelled expired and failed terminal evidence', () {
    final adapter = _adapter();
    final handle = adapter.beginEnsureNotificationPermission().handle;

    final cancelled = adapter.parseEnsureNotificationPermissionResponse(
      _permissionResponse(
        handle,
        state: pb.ActivityRequestState.ACTIVITY_REQUEST_STATE_CANCELLED,
        updatedUnixMs: _createdUnixMs + 200,
        cancelledReason: 'user_cancelled',
      ),
      expected: handle,
    );
    expect(cancelled.receipt.state, ControlV1ActivityRequestState.cancelled);
    expect(cancelled.cancellationReason, 'user_cancelled');

    final expired = adapter.parseEnsureNotificationPermissionResponse(
      _permissionResponse(
        handle,
        state: pb.ActivityRequestState.ACTIVITY_REQUEST_STATE_EXPIRED,
        updatedUnixMs: handle.expiresUnixMs,
        expiredUnixMs: handle.expiresUnixMs,
      ),
      expected: handle,
    );
    expect(expired.receipt.state, ControlV1ActivityRequestState.expired);
    expect(expired.expiredUnixMs, handle.expiresUnixMs);

    final failedResponse = _permissionResponse(
      handle,
      state: pb.ActivityRequestState.ACTIVITY_REQUEST_STATE_FAILED,
      updatedUnixMs: _createdUnixMs + 300,
      terminalError: _terminalError(),
    );
    final failed = adapter.parseEnsureNotificationPermissionResponse(
      failedResponse,
      expected: handle,
    );
    expect(failed.receipt.state, ControlV1ActivityRequestState.failed);
    expect(failed.receipt.terminalError?.message, 'Activity launch failed');

    failedResponse.receipt.terminalError.clearRetryable();
    final falseRoundTrip = pb.EnsureNotificationPermissionResponse.fromBuffer(
      failedResponse.writeToBuffer(),
    );
    expect(falseRoundTrip.receipt.terminalError.retryable, isFalse);
    expect(falseRoundTrip.receipt.terminalError.hasRetryable(), isFalse);
    expect(
      adapter
          .parseEnsureNotificationPermissionResponse(
            falseRoundTrip,
            expected: handle,
          )
          .receipt
          .state,
      ControlV1ActivityRequestState.failed,
    );
  });

  test('receipt and outcome mismatches fail closed', () {
    final adapter = _adapter();
    final handle = adapter.beginEnsureNotificationPermission().handle;

    final missingOutcome = _permissionResponse(
      handle,
      state: pb.ActivityRequestState.ACTIVITY_REQUEST_STATE_COMPLETED,
      updatedUnixMs: _createdUnixMs + 100,
    );
    expect(
      () => adapter.parseEnsureNotificationPermissionResponse(
        missingOutcome,
        expected: handle,
      ),
      throwsFormatException,
    );

    final malformed = _permissionResponse(
      handle,
      state: pb.ActivityRequestState.ACTIVITY_REQUEST_STATE_CANCELLED,
      updatedUnixMs: _createdUnixMs + 100,
      cancelledReason: 'cancelled',
    )..receipt.terminalUnixMs = Int64(_createdUnixMs + 99);
    expect(
      () => adapter.parseEnsureNotificationPermissionResponse(
        malformed,
        expected: handle,
      ),
      throwsFormatException,
    );

    final pendingWithOutcome = _permissionResponse(
      handle,
      state: pb.ActivityRequestState.ACTIVITY_REQUEST_STATE_PENDING,
      updatedUnixMs: _createdUnixMs + 10,
    )..completed = pb.NotificationPermissionStatusResponse(
        granted: true,
        required: true,
        requested: true,
        permanentlyDenied: false,
      );
    expect(
      () => adapter.parseEnsureNotificationPermissionResponse(
        pendingWithOutcome,
        expected: handle,
      ),
      throwsFormatException,
    );
  });

  test('OP208 accepts explicit pending fallback and fresh completion fence',
      () {
    final adapter = _adapter();
    final handle = adapter
        .beginOpenSettings(
          pb.SettingsDestination.SETTINGS_DESTINATION_BATTERY_OPTIMIZATION,
        )
        .handle;
    final pendingResponse = _settingsResponse(
      handle,
      state: pb.ActivityRequestState.ACTIVITY_REQUEST_STATE_PENDING,
      activity: _settingsActivity(
        requested:
            pb.SettingsDestination.SETTINGS_DESTINATION_BATTERY_OPTIMIZATION,
        launched:
            pb.SettingsDestination.SETTINGS_DESTINATION_APPLICATION_DETAILS,
      ),
      updatedUnixMs: _createdUnixMs + 9,
    );

    final pending = adapter.parseOpenSettingsResponse(
      pendingResponse,
      expected: handle,
    );

    expect(pending.receipt.state, ControlV1ActivityRequestState.pending);
    expect(pending.activity.usedFallback, isTrue);
    expect(pending.activity.launchFence.activityGeneration, 7);
    expect(pending.activity.resumedFence, isNull);

    final completed = adapter.parseOpenSettingsResponse(
      _settingsResponse(
        handle,
        state: pb.ActivityRequestState.ACTIVITY_REQUEST_STATE_COMPLETED,
        activity: _settingsActivity(
          requested:
              pb.SettingsDestination.SETTINGS_DESTINATION_BATTERY_OPTIMIZATION,
          launched:
              pb.SettingsDestination.SETTINGS_DESTINATION_APPLICATION_DETAILS,
          resumedGeneration: 7,
          resumedSequence: 4,
        ),
        updatedUnixMs: _createdUnixMs + 100,
        completed: true,
      ),
      expected: handle,
    );
    expect(completed.receipt.state, ControlV1ActivityRequestState.completed);
    expect(completed.activity.resumedFence?.resumeSequence, 4);
  });

  test('OP208 accepts newer generation and rejects stale lexicographic fences',
      () {
    final adapter = _adapter();
    final general = adapter
        .beginOpenSettings(
          pb.SettingsDestination.SETTINGS_DESTINATION_GENERAL,
        )
        .handle;

    expect(
      () => adapter.parseOpenSettingsResponse(
        _settingsResponse(
          general,
          state: pb.ActivityRequestState.ACTIVITY_REQUEST_STATE_PENDING,
          activity: _settingsActivity(
            requested: pb.SettingsDestination.SETTINGS_DESTINATION_GENERAL,
            launched: pb
                .SettingsDestination.SETTINGS_DESTINATION_BATTERY_OPTIMIZATION,
          ),
          updatedUnixMs: _createdUnixMs + 9,
        ),
        expected: general,
      ),
      throwsFormatException,
    );

    final recreated = adapter.parseOpenSettingsResponse(
      _settingsResponse(
        general,
        state: pb.ActivityRequestState.ACTIVITY_REQUEST_STATE_COMPLETED,
        activity: _settingsActivity(
          requested: pb.SettingsDestination.SETTINGS_DESTINATION_GENERAL,
          launched: pb.SettingsDestination.SETTINGS_DESTINATION_GENERAL,
          resumedGeneration: 8,
          resumedSequence: 1,
        ),
        updatedUnixMs: _createdUnixMs + 100,
        completed: true,
      ),
      expected: general,
    );
    expect(recreated.activity.resumedFence?.activityGeneration, 8);

    for (final resumed in [(6, 99), (7, 3), (7, 2)]) {
      expect(
        () => adapter.parseOpenSettingsResponse(
          _settingsResponse(
            general,
            state: pb.ActivityRequestState.ACTIVITY_REQUEST_STATE_COMPLETED,
            activity: _settingsActivity(
              requested: pb.SettingsDestination.SETTINGS_DESTINATION_GENERAL,
              launched: pb.SettingsDestination.SETTINGS_DESTINATION_GENERAL,
              resumedGeneration: resumed.$1,
              resumedSequence: resumed.$2,
            ),
            updatedUnixMs: _createdUnixMs + 100,
            completed: true,
          ),
          expected: general,
        ),
        throwsFormatException,
      );
    }
  });

  test('polling state is bounded and rejects stale or rebound query results',
      () {
    final adapter = _adapter();
    final handle = adapter.beginEnsureNotificationPermission().handle;
    ControlV1EnsureNotificationPermissionResult parsePending(
      int updated, {
      ControlV1ActivityRequestHandle? responseHandle,
    }) {
      return adapter.parseEnsureNotificationPermissionResponse(
        _permissionResponse(
          responseHandle ?? handle,
          state: pb.ActivityRequestState.ACTIVITY_REQUEST_STATE_PENDING,
          updatedUnixMs: updated,
        ),
        expected: responseHandle ?? handle,
      );
    }

    var polling = ControlV1ActivityRequestPollingState(
      initial: parsePending(_createdUnixMs + 10),
      maxQueries: 2,
    );
    expect(polling.canQuery, isTrue);
    expect(
      () => polling.afterQuery(parsePending(_createdUnixMs + 9)),
      throwsFormatException,
    );

    final other =
        _adapter(nonce: '3' * 32).beginEnsureNotificationPermission().handle;
    expect(
      () => polling.afterQuery(parsePending(
        _createdUnixMs + 11,
        responseHandle: other,
      )),
      throwsFormatException,
    );

    polling = polling.afterQuery(parsePending(_createdUnixMs + 11));
    polling = polling.afterQuery(parsePending(_createdUnixMs + 12));
    expect(polling.queries, 2);
    expect(polling.canQuery, isFalse);
    expect(polling.exhausted, isTrue);
    expect(
      () => polling.afterQuery(parsePending(_createdUnixMs + 13)),
      throwsStateError,
    );
    expect(
      () => ControlV1ActivityRequestPollingState(
        initial: parsePending(_createdUnixMs + 10),
        maxQueries: controlV1ActivityRequestHardMaxQueries + 1,
      ),
      throwsRangeError,
    );
  });

  test('polling freezes OP208 launch and fallback evidence for one ref', () {
    final adapter = _adapter();
    final handle = adapter
        .beginOpenSettings(
          pb.SettingsDestination.SETTINGS_DESTINATION_BATTERY_OPTIMIZATION,
        )
        .handle;
    ControlV1OpenSettingsResult pending({
      required int updated,
      int launchGeneration = 7,
      pb.SettingsDestination launched =
          pb.SettingsDestination.SETTINGS_DESTINATION_APPLICATION_DETAILS,
    }) =>
        adapter.parseOpenSettingsResponse(
          _settingsResponse(
            handle,
            state: pb.ActivityRequestState.ACTIVITY_REQUEST_STATE_PENDING,
            activity: _settingsActivity(
              requested: pb.SettingsDestination
                  .SETTINGS_DESTINATION_BATTERY_OPTIMIZATION,
              launched: launched,
              launchGeneration: launchGeneration,
            ),
            updatedUnixMs: updated,
          ),
          expected: handle,
        );

    final polling = ControlV1ActivityRequestPollingState(
      initial: pending(updated: _createdUnixMs + 10),
    );
    expect(
      () => polling.afterQuery(
        pending(updated: _createdUnixMs + 11, launchGeneration: 8),
      ),
      throwsFormatException,
    );
    expect(
      () => polling.afterQuery(
        pending(
          updated: _createdUnixMs + 11,
          launched: pb.SettingsDestination.SETTINGS_DESTINATION_GENERAL,
        ),
      ),
      throwsFormatException,
    );
  });

  test('receipt states enforce expiry-priority timestamps', () {
    final adapter = _adapter();
    final handle = adapter.beginEnsureNotificationPermission().handle;
    final pendingAtExpiry = _permissionResponse(
      handle,
      state: pb.ActivityRequestState.ACTIVITY_REQUEST_STATE_PENDING,
      updatedUnixMs: handle.expiresUnixMs,
    );
    final completedAtExpiry = _permissionResponse(
      handle,
      state: pb.ActivityRequestState.ACTIVITY_REQUEST_STATE_COMPLETED,
      updatedUnixMs: handle.expiresUnixMs,
      permission: pb.NotificationPermissionStatusResponse(
        granted: true,
        required: true,
        requested: false,
        permanentlyDenied: false,
      ),
    );
    final earlyExpiry = _permissionResponse(
      handle,
      state: pb.ActivityRequestState.ACTIVITY_REQUEST_STATE_EXPIRED,
      updatedUnixMs: handle.expiresUnixMs - 1,
      expiredUnixMs: handle.expiresUnixMs,
    );

    for (final malformed in [pendingAtExpiry, completedAtExpiry, earlyExpiry]) {
      expect(
        () => adapter.parseEnsureNotificationPermissionResponse(
          malformed,
          expected: handle,
        ),
        throwsFormatException,
      );
    }
  });
}

ControlV1ActivityRequestAdapter _adapter({String? nonce}) {
  return ControlV1ActivityRequestAdapter(
    clock: () => _createdUnixMs,
    nonce: () => nonce ?? '1' * 32,
  );
}

pb.EnsureNotificationPermissionResponse _permissionResponse(
  ControlV1ActivityRequestHandle handle, {
  required pb.ActivityRequestState state,
  required int updatedUnixMs,
  bool replayed = false,
  pb.NotificationPermissionStatusResponse? permission,
  String? cancelledReason,
  int? expiredUnixMs,
  common.StructuredError? terminalError,
}) {
  final response = pb.EnsureNotificationPermissionResponse(
    receipt: _receipt(
      handle,
      state: state,
      replayed: replayed,
      updatedUnixMs: updatedUnixMs,
      terminalError: terminalError,
    ),
  );
  if (permission != null) response.completed = permission;
  if (cancelledReason != null) {
    response.cancelled = pb.ActivityRequestCancelled(reason: cancelledReason);
  }
  if (expiredUnixMs != null) {
    response.expired =
        pb.ActivityRequestExpired(expiredUnixMs: Int64(expiredUnixMs));
  }
  return response;
}

pb.OpenSettingsResponse _settingsResponse(
  ControlV1ActivityRequestHandle handle, {
  required pb.ActivityRequestState state,
  required pb.SettingsActivityStatus activity,
  required int updatedUnixMs,
  bool replayed = false,
  bool completed = false,
  String? cancelledReason,
  int? expiredUnixMs,
  common.StructuredError? terminalError,
}) {
  final response = pb.OpenSettingsResponse(
    receipt: _receipt(
      handle,
      state: state,
      replayed: replayed,
      updatedUnixMs: updatedUnixMs,
      terminalError: terminalError,
    ),
    activity: activity,
  );
  if (completed) response.completed = pb.SettingsActivityCompleted();
  if (cancelledReason != null) {
    response.cancelled = pb.ActivityRequestCancelled(reason: cancelledReason);
  }
  if (expiredUnixMs != null) {
    response.expired =
        pb.ActivityRequestExpired(expiredUnixMs: Int64(expiredUnixMs));
  }
  return response;
}

pb.ActivityRequestReceipt _receipt(
  ControlV1ActivityRequestHandle handle, {
  required pb.ActivityRequestState state,
  required bool replayed,
  required int updatedUnixMs,
  common.StructuredError? terminalError,
}) {
  final terminal =
      state != pb.ActivityRequestState.ACTIVITY_REQUEST_STATE_PENDING;
  return pb.ActivityRequestReceipt(
    ref: handle.toProto(),
    state: state,
    replayed: replayed,
    updatedUnixMs: Int64(updatedUnixMs),
    terminalUnixMs: terminal ? Int64(updatedUnixMs) : null,
    terminalError: terminalError,
  );
}

pb.SettingsActivityStatus _settingsActivity({
  required pb.SettingsDestination requested,
  required pb.SettingsDestination? launched,
  int launchGeneration = 7,
  int launchSequence = 3,
  int? resumedGeneration,
  int? resumedSequence,
}) {
  return pb.SettingsActivityStatus(
    requestedDestination: requested,
    launchedDestination: launched,
    requested: true,
    launched: launched != null,
    launchFence: pb.ActivityResumeFence(
      activityGeneration: Int64(launchGeneration),
      resumeSequence: Int64(launchSequence),
    ),
    resumedFence: resumedGeneration == null || resumedSequence == null
        ? null
        : pb.ActivityResumeFence(
            activityGeneration: Int64(resumedGeneration),
            resumeSequence: Int64(resumedSequence),
          ),
  );
}

common.StructuredError _terminalError() {
  return common.StructuredError(
    code: common.ErrorCode.ERROR_CODE_UNAVAILABLE,
    origin: common.ErrorOrigin.ERROR_ORIGIN_PLATFORM_HOST,
    message: 'Activity launch failed',
    retryable: false,
    metadata: const [MapEntry('broker_code', 'ACTIVITY_LAUNCH_FAILED')],
  );
}

Map<String, dynamic> _fixture(String relativePath) {
  return (jsonDecode(
    File('../../contracts/netpilot/v1/testdata/$relativePath')
        .readAsStringSync(),
  ) as Map)
      .cast<String, dynamic>();
}

Map<String, dynamic> _fixtureRef(
  Map<String, dynamic> fixture,
  String operation,
) {
  return ((fixture['execute'] as Map)[operation] as Map)['begin']['ref']
      .cast<String, dynamic>();
}

const int _createdUnixMs = 1735689600000;
