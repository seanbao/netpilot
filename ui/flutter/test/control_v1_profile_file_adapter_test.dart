import 'package:fixnum/fixnum.dart';
import 'package:flutter_test/flutter_test.dart';
import 'package:netpilot/bridge/control_v1_activity_request_adapter.dart';
import 'package:netpilot/bridge/control_v1_profile_file_adapter.dart';
import 'package:netpilot/bridge/gen/netpilot/v1/common.pb.dart' as common;
import 'package:netpilot/bridge/gen/netpilot/v1/read_models.pb.dart' as pb;

void main() {
  test('begin and query preserve the canonical 300 second strong ref', () {
    final adapter = _adapter();
    final begin = adapter.begin();
    final originalRef = begin.handle.toProto();

    expect(begin.request.whichAction(), pb.PickProfileFileRequest_Action.begin);
    expect(originalRef.operation, common.Operation.OPERATION_PICK_PROFILE_FILE);
    expect(
      originalRef.payloadFingerprint,
      controlV1ProfileFilePayloadFingerprint,
    );
    expect(originalRef.createdUnixMs, Int64(_now));
    expect(
      originalRef.expiresUnixMs,
      Int64(_now + controlV1ProfileFileMaxTtlMs),
    );
    expect(
      originalRef.logicalId,
      'a1:211:$_now:${_now + controlV1ProfileFileMaxTtlMs}:$_nonce',
    );

    begin.request.begin.ref.logicalId = 'mutated';
    final query = adapter.query(begin.handle);
    expect(query.whichAction(), pb.PickProfileFileRequest_Action.query);
    expect(query.query.ref.writeToBuffer(), originalRef.writeToBuffer());
  });

  test('ref, nonce, TTL and polling bounds fail closed', () {
    expect(
      () => ControlV1ProfileFileAdapter(
        clock: () => _now,
        nonce: () => _nonce,
        defaultTtlMs: controlV1ProfileFileMaxTtlMs + 1,
      ),
      throwsRangeError,
    );
    expect(
      () => ControlV1ProfileFileAdapter(
        clock: () => _now,
        nonce: () => '0' * 32,
      ).begin(),
      throwsStateError,
    );

    final ref = _adapter().begin().handle.toProto()
      ..operation = common.Operation.OPERATION_EXPORT_DIAGNOSTICS;
    expect(
      () => ControlV1ProfileFileHandle.fromRef(ref),
      throwsFormatException,
    );
    final boundedAdapter = _adapter();
    final boundedHandle = boundedAdapter.begin().handle;
    final initial = boundedAdapter.parseResponse(
      _pending(boundedHandle, _now + 1),
      expected: boundedHandle,
    );
    expect(
      () => ControlV1ProfileFilePollingState(
        initial: initial,
        maxQueries: controlV1ProfileFileHardMaxQueries + 1,
      ),
      throwsRangeError,
    );
  });

  test('parser accepts exact UTF-8 completion and all terminal families', () {
    final adapter = _adapter();
    final handle = adapter.begin().handle;
    final completed = adapter.parseResponse(
      _terminal(
        handle,
        state: pb.ActivityRequestState.ACTIVITY_REQUEST_STATE_COMPLETED,
        at: _now + 2,
        completed: pb.PickedProfileFile(
          sourceName: '配置.yaml',
          contentLease: _lease(),
        ),
      ),
      expected: handle,
    );

    expect(completed.receipt.state, ControlV1ActivityRequestState.completed);
    expect(completed.completed?.sourceName, '配置.yaml');
    expect(completed.completed?.contentLease.opaqueToken, _leaseToken);
    expect(completed.completed?.contentLease.descriptor.contentSizeBytes, 23);
    expect(
      completed.completed?.contentLease.descriptor.contentSha256,
      _contentSha256,
    );

    final cancelled = adapter.parseResponse(
      _terminal(
        handle,
        state: pb.ActivityRequestState.ACTIVITY_REQUEST_STATE_CANCELLED,
        at: _now + 3,
        cancelled: pb.ActivityRequestCancelled(reason: 'user_cancelled'),
      ),
      expected: handle,
    );
    expect(cancelled.cancellationReason, 'user_cancelled');

    final expired = adapter.parseResponse(
      _terminal(
        handle,
        state: pb.ActivityRequestState.ACTIVITY_REQUEST_STATE_EXPIRED,
        at: handle.expiresUnixMs,
        expired: pb.ActivityRequestExpired(
          expiredUnixMs: Int64(handle.expiresUnixMs),
        ),
      ),
      expected: handle,
    );
    expect(expired.expiredUnixMs, handle.expiresUnixMs);

    final failedResponse = _terminal(
      handle,
      state: pb.ActivityRequestState.ACTIVITY_REQUEST_STATE_FAILED,
      at: _now + 4,
      error: common.StructuredError(
        code: common.ErrorCode.ERROR_CODE_INVALID_ARGUMENT,
        origin: common.ErrorOrigin.ERROR_ORIGIN_PLATFORM_HOST,
        message: 'selected profile is invalid',
        retryable: false,
      ),
    );
    failedResponse.receipt.terminalError.clearRetryable();
    final falseRoundTrip = pb.PickProfileFileResponse.fromBuffer(
      failedResponse.writeToBuffer(),
    );
    expect(falseRoundTrip.receipt.terminalError.retryable, isFalse);
    expect(falseRoundTrip.receipt.terminalError.hasRetryable(), isFalse);
    final failed = adapter.parseResponse(
      falseRoundTrip,
      expected: handle,
    );
    expect(
        failed.receipt.terminalError?.message, 'selected profile is invalid');
  });

  test('completed payload requires a bounded exact staged-content lease', () {
    final adapter = _adapter();
    final handle = adapter.begin().handle;

    pb.PickProfileFileResponse response(pb.PickedProfileFile completed) =>
        _terminal(
          handle,
          state: pb.ActivityRequestState.ACTIVITY_REQUEST_STATE_COMPLETED,
          at: _now + 2,
          completed: completed,
        );

    expect(
      () => adapter.parseResponse(
        response(pb.PickedProfileFile(
          sourceName: 'profile.yaml',
        )),
        expected: handle,
      ),
      throwsFormatException,
    );

    expect(
      () => adapter.parseResponse(
        response(pb.PickedProfileFile(
          sourceName: 'profile.yaml',
          contentLease: _lease(contentSha256: ''),
        )),
        expected: handle,
      ),
      throwsFormatException,
    );

    expect(
      () => adapter.parseResponse(
        response(pb.PickedProfileFile(
          sourceName: 'profile.yaml',
          contentLease: _lease(
            contentSizeBytes: controlV1ProfileTransferMaxBytes + 1,
          ),
        )),
        expected: handle,
      ),
      throwsFormatException,
    );

    final backup = adapter.parseResponse(
      response(pb.PickedProfileFile(
        sourceName: 'backup.txt',
        contentLease: _lease(contentSizeBytes: 2 * 1024 * 1024),
      )),
      expected: handle,
    );
    expect(backup.completed!.contentLease.descriptor.contentSizeBytes,
        2 * 1024 * 1024);

    expect(
      () => adapter.parseResponse(
        response(pb.PickedProfileFile(
          sourceName: ' profile.yaml',
          contentLease: _lease(),
        )),
        expected: handle,
      ),
      throwsFormatException,
    );

    expect(
      () => adapter.parseResponse(
        response(pb.PickedProfileFile(
          sourceName: '../profile.yaml',
          contentLease: _lease(),
        )),
        expected: handle,
      ),
      throwsFormatException,
    );

    expect(
      () => adapter.parseResponse(
        response(pb.PickedProfileFile(
          sourceName: 'profile.yaml',
          contentLease: _lease(opaqueToken: ' bad-token'),
        )),
        expected: handle,
      ),
      throwsFormatException,
    );

    final maximumToken = List<String>.filled(256, 'a').join();
    expect(
      adapter
          .parseResponse(
            response(pb.PickedProfileFile(
              sourceName: 'profile.yaml',
              contentLease: _lease(opaqueToken: maximumToken),
            )),
            expected: handle,
          )
          .completed
          ?.contentLease
          .opaqueToken,
      maximumToken,
    );
    expect(
      () => adapter.parseResponse(
        response(pb.PickedProfileFile(
          sourceName: 'profile.yaml',
          contentLease: _lease(
            opaqueToken: List<String>.filled(257, 'a').join(),
          ),
        )),
        expected: handle,
      ),
      throwsFormatException,
    );

    expect(
      () => adapter.parseResponse(
        response(pb.PickedProfileFile(
          sourceName: 'profile.yaml',
          contentLease: _lease(
            createdUnixMs: _now + 10,
            expiresUnixMs: _now + 10,
          ),
        )),
        expected: handle,
      ),
      throwsFormatException,
    );

    expect(
      () => adapter.parseResponse(
        response(pb.PickedProfileFile(
          sourceName: 'profile.yaml',
          contentLease: _lease(
            createdUnixMs: _now - 60000,
            expiresUnixMs: _now,
          ),
        )),
        expected: handle,
      ),
      throwsFormatException,
    );
    expect(
      () => adapter.parseResponse(
        response(pb.PickedProfileFile(
          sourceName: 'profile.yaml',
          contentLease: _lease(
            expiresUnixMs: _now + 30 * 60 * 1000 + 1,
          ),
        )),
        expected: handle,
      ),
      throwsFormatException,
    );
  });

  test('receipt enforces expiry priority and bounded monotonic polling', () {
    final adapter = _adapter();
    final handle = adapter.begin().handle;
    final first = adapter.parseResponse(
      _pending(handle, _now + 2),
      expected: handle,
    );
    final next = adapter.parseResponse(
      _pending(handle, _now + 3),
      expected: handle,
    );
    final polling = ControlV1ProfileFilePollingState(
      initial: first,
      maxQueries: 1,
    ).afterQuery(next);
    expect(polling.queries, 1);
    expect(polling.exhausted, isTrue);
    expect(() => polling.afterQuery(next), throwsStateError);

    final stale = adapter.parseResponse(
      _pending(handle, _now + 1),
      expected: handle,
    );
    expect(
      () => ControlV1ProfileFilePollingState(initial: first).afterQuery(stale),
      throwsFormatException,
    );

    final otherAdapter = ControlV1ProfileFileAdapter(
      clock: () => _now,
      nonce: () => '22222222222222222222222222222222',
    );
    final otherHandle = otherAdapter.begin().handle;
    final rebound = otherAdapter.parseResponse(
      _pending(otherHandle, _now + 3),
      expected: otherHandle,
    );
    expect(
      () =>
          ControlV1ProfileFilePollingState(initial: first).afterQuery(rebound),
      throwsFormatException,
    );

    expect(
      () => adapter.parseResponse(
        _terminal(
          handle,
          state: pb.ActivityRequestState.ACTIVITY_REQUEST_STATE_CANCELLED,
          at: handle.expiresUnixMs,
          cancelled: pb.ActivityRequestCancelled(reason: 'late_cancel'),
        ),
        expected: handle,
      ),
      throwsFormatException,
    );
  });
}

ControlV1ProfileFileAdapter _adapter() => ControlV1ProfileFileAdapter(
      clock: () => _now,
      nonce: () => _nonce,
    );

pb.PickProfileFileResponse _pending(
  ControlV1ProfileFileHandle handle,
  int updated,
) =>
    pb.PickProfileFileResponse(
      receipt: pb.ActivityRequestReceipt(
        ref: handle.toProto(),
        state: pb.ActivityRequestState.ACTIVITY_REQUEST_STATE_PENDING,
        replayed: false,
        updatedUnixMs: Int64(updated),
      ),
    );

pb.PickProfileFileResponse _terminal(
  ControlV1ProfileFileHandle handle, {
  required pb.ActivityRequestState state,
  required int at,
  pb.PickedProfileFile? completed,
  pb.ActivityRequestCancelled? cancelled,
  pb.ActivityRequestExpired? expired,
  common.StructuredError? error,
}) =>
    pb.PickProfileFileResponse(
      receipt: pb.ActivityRequestReceipt(
        ref: handle.toProto(),
        state: state,
        replayed: false,
        updatedUnixMs: Int64(at),
        terminalUnixMs: Int64(at),
        terminalError: error,
      ),
      completed: completed,
      cancelled: cancelled,
      expired: expired,
    );

pb.ProfileContentLease _lease({
  String opaqueToken = _leaseToken,
  int contentSizeBytes = 23,
  String contentSha256 = _contentSha256,
  int createdUnixMs = _now,
  int expiresUnixMs = _now + 60000,
}) =>
    pb.ProfileContentLease(
      opaqueToken: opaqueToken,
      descriptor: pb.ProfileContentDescriptor(
        contentSizeBytes: Int64(contentSizeBytes),
        contentSha256: contentSha256,
      ),
      createdUnixMs: Int64(createdUnixMs),
      expiresUnixMs: Int64(expiresUnixMs),
    );

const int _now = 1735689600000;
const String _nonce = '21111111111111111111111111111111';
const String _leaseToken = 'picked-profile-lease';
const String _contentSha256 =
    'sha256:0123456789abcdef0123456789abcdef0123456789abcdef0123456789abcdef';
