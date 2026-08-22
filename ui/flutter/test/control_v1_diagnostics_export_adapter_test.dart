import 'dart:collection';
import 'dart:convert';
import 'dart:typed_data';

import 'package:crypto/crypto.dart';
import 'package:fixnum/fixnum.dart';
import 'package:flutter_test/flutter_test.dart';
import 'package:netpilot/bridge/control_v1_diagnostics_export_adapter.dart';
import 'package:netpilot/bridge/control_v1_activity_request_adapter.dart'
    show ControlV1ActivityRequestState;
import 'package:netpilot/bridge/gen/netpilot/v1/common.pb.dart' as common;
import 'package:netpilot/bridge/gen/netpilot/v1/read_models.pb.dart' as pb;

void main() {
  test('document lifetime admits 300s and rejects overlong or rewritten fences',
      () {
    final adapter = _adapter();
    final begin = adapter.begin(
        utf8Bytes: Uint8List.fromList([1]), fileName: 'bounded.txt');
    addTearDown(begin.releaseSensitiveBytes);
    expect(begin.handle.expiresUnixMs - begin.handle.createdUnixMs, 300000);
    expect(adapter.query(begin.handle).query.ref, begin.handle.toRefProto());
    expect(
        () => adapter.begin(
            utf8Bytes: Uint8List.fromList([1]),
            fileName: 'overlong.txt',
            ttlMs: 300001),
        throwsRangeError);
    final response = _response(begin.handle,
        state: pb.ActivityRequestState.ACTIVITY_REQUEST_STATE_PENDING,
        chunks: 1,
        bytes: 1,
        updated: _now + 180000);
    expect(
        adapter.parseResponse(response, expected: begin.handle).receipt.state,
        ControlV1ActivityRequestState.pending);
    response.receipt.ref.expiresUnixMs += Int64(1);
    expect(() => adapter.parseResponse(response, expected: begin.handle),
        throwsFormatException);
  });

  test('streams exact 48 KiB chunks without retaining released copies', () {
    final content = Uint8List.fromList(
      List<int>.generate(
        controlV1DiagnosticsExportChunkBytes + 1,
        (index) => index % 251,
      ),
    );
    final begin = _adapter().begin(
      utf8Bytes: content,
      fileName: 'netpilot-diagnostics.txt',
      ttlMs: 90000,
    );

    expect(begin.retainedSensitiveByteCount, content.length);
    expect(begin.sensitiveBytesReleased, isFalse);

    final beginUpload = begin.takeBeginUpload();
    expect(beginUpload.whichAction(), pb.ExportDiagnosticsRequest_Action.begin);
    expect(beginUpload.begin.firstChunk.index, 0);
    expect(beginUpload.begin.firstChunk.data.length,
        controlV1DiagnosticsExportChunkBytes);
    final firstChunkBytes = beginUpload.begin.firstChunk.data;
    expect(firstChunkBytes.any((value) => value != 0), isTrue);
    expect(begin.takeNextAppendUpload, throwsStateError);
    begin.releaseUpload(beginUpload);
    expect(firstChunkBytes, everyElement(0));
    expect(beginUpload.begin.firstChunk.hasData(), isFalse);

    final appendUpload = begin.takeNextAppendUpload()!;
    expect(appendUpload.whichAction(),
        pb.ExportDiagnosticsRequest_Action.appendChunk);
    expect(appendUpload.appendChunk.chunk.index, 1);
    expect(appendUpload.appendChunk.chunk.data, hasLength(1));
    expect(
      appendUpload.appendChunk.ref.writeToBuffer(),
      begin.handle.toRefProto().writeToBuffer(),
    );
    final appendChunkBytes = appendUpload.appendChunk.chunk.data;
    begin.releaseUpload(appendUpload);
    expect(appendChunkBytes, everyElement(0));
    expect(appendUpload.appendChunk.chunk.hasData(), isFalse);
    expect(begin.retainedSensitiveByteCount, 0);
    expect(begin.sensitiveBytesReleased, isTrue);
    expect(begin.hasPendingAppendUploads, isFalse);

    expect(begin.handle.logicalId,
        'a1:210:$_now:${_now + 90000}:21011111111111111111111111111111');
    expect(begin.handle.contentSizeBytes, content.length);
    expect(begin.handle.contentSha256, 'sha256:${sha256.convert(content)}');
    expect(begin.handle.chunkCount, 2);
    expect(
      begin.handle.payloadFingerprint,
      _manifestFingerprint(begin.handle.toManifestProto()),
    );
    final mutableManifest = begin.handle.toManifestProto()
      ..fileName = 'rewritten.txt';
    expect(mutableManifest.fileName, 'rewritten.txt');
    expect(begin.handle.fileName, 'netpilot-diagnostics.txt');
  });

  test('terminal release clears in-flight and every unsent chunk', () {
    final content = Uint8List.fromList(
      List<int>.generate(
        controlV1DiagnosticsExportChunkBytes * 2 + 1,
        (index) => (index % 250) + 1,
      ),
    );
    final begin = _adapter().begin(
      utf8Bytes: content,
      fileName: 'netpilot-diagnostics.txt',
    );
    final first = begin.takeBeginUpload();
    begin.releaseUpload(first);
    final inFlightAppend = begin.takeNextAppendUpload()!;
    final inFlightBytes = inFlightAppend.appendChunk.chunk.data;

    expect(begin.hasPendingAppendUploads, isTrue);
    expect(begin.retainedSensitiveByteCount,
        controlV1DiagnosticsExportChunkBytes + 1);
    begin.releaseSensitiveBytes();

    expect(inFlightBytes, everyElement(0));
    expect(inFlightAppend.appendChunk.chunk.hasData(), isFalse);
    expect(begin.retainedSensitiveByteCount, 0);
    expect(begin.hasPendingAppendUploads, isFalse);
    expect(begin.sensitiveBytesReleased, isTrue);
    begin.releaseSensitiveBytes();
    expect(begin.takeBeginUpload, throwsStateError);
  });

  test('rejects empty oversized and unsafe export inputs', () {
    final adapter = _adapter();
    expect(
      () => adapter.begin(
        utf8Bytes: Uint8List(0),
        fileName: 'netpilot-diagnostics.txt',
      ),
      throwsRangeError,
    );
    expect(
      () => adapter.begin(
        utf8Bytes: Uint8List(controlV1DiagnosticsExportMaxBytes + 1),
        fileName: 'netpilot-diagnostics.txt',
      ),
      throwsRangeError,
    );
    for (final fileName in [
      '',
      ' report.txt',
      '../report.txt',
      'a\nb.txt',
      'a\u0001b.txt',
      'a\u007fb.txt',
      'a\u0085b.txt',
      '.',
      '..',
      'x' * 256,
    ]) {
      expect(
        () => adapter.begin(
          utf8Bytes: Uint8List.fromList([1]),
          fileName: fileName,
        ),
        throwsFormatException,
      );
    }
  });

  test('parses exact completion and rejects manifest or progress rewrites', () {
    final begin = _smallBegin();
    addTearDown(begin.releaseSensitiveBytes);
    final adapter = _adapter();
    final first = adapter.parseResponse(
      _response(
        begin.handle,
        state: pb.ActivityRequestState.ACTIVITY_REQUEST_STATE_PENDING,
        chunks: 1,
        bytes: 3,
        updated: _now + 1,
      ),
      expected: begin.handle,
    );
    var tracker = ControlV1DiagnosticsExportProgressTracker(first);
    final ready = adapter.parseResponse(
      _response(
        begin.handle,
        state: pb.ActivityRequestState.ACTIVITY_REQUEST_STATE_PENDING,
        chunks: begin.handle.chunkCount,
        bytes: begin.handle.contentSizeBytes,
        updated: _now + 2,
      ),
      expected: begin.handle,
    );
    tracker = tracker.after(ready);
    expect(tracker.last.progress.ready, isTrue);

    final regressed = adapter.parseResponse(
      _response(
        begin.handle,
        state: pb.ActivityRequestState.ACTIVITY_REQUEST_STATE_PENDING,
        chunks: 1,
        bytes: 2,
        updated: _now + 3,
      ),
      expected: begin.handle,
    );
    expect(() => tracker.after(regressed), throwsFormatException);

    final rewritten = _response(
      begin.handle,
      state: pb.ActivityRequestState.ACTIVITY_REQUEST_STATE_PENDING,
      chunks: 1,
      bytes: 3,
      updated: _now + 2,
    )..progress.manifest.fileName = 'other.txt';
    expect(
      () => adapter.parseResponse(rewritten, expected: begin.handle),
      throwsFormatException,
    );

    final completed = adapter.parseResponse(
      _response(
        begin.handle,
        state: pb.ActivityRequestState.ACTIVITY_REQUEST_STATE_COMPLETED,
        chunks: begin.handle.chunkCount,
        bytes: begin.handle.contentSizeBytes,
        updated: _now + 4,
        completed: true,
      ),
      expected: begin.handle,
    );
    expect(completed.completed?.destinationUri, 'content://documents/report');
    expect(completed.completed?.bytesWritten, begin.handle.contentSizeBytes);
  });

  test('returns safe provider actual names and rejects unsafe basenames', () {
    final begin = _smallBegin();
    addTearDown(begin.releaseSensitiveBytes);
    final adapter = _adapter();

    for (final actualFileName in [
      'netpilot-diagnostics.txt',
      'netpilot-diagnostics.plain',
      'my-report.txt',
      'netpilot-diagnostics (1).txt',
      '${'x' * 251}.txt',
    ]) {
      final completed = adapter.parseResponse(
        _response(
          begin.handle,
          state: pb.ActivityRequestState.ACTIVITY_REQUEST_STATE_COMPLETED,
          chunks: begin.handle.chunkCount,
          bytes: begin.handle.contentSizeBytes,
          updated: _now + 4,
          completed: true,
          completedFileName: actualFileName,
        ),
        expected: begin.handle,
      );
      expect(completed.completed?.fileName, actualFileName);
    }

    for (final unsafeFileName in [
      '',
      ' report.txt',
      '../report.txt',
      'a\nb.txt',
      'a\u0001b.txt',
      'a\u007fb.txt',
      'a\u0085b.txt',
      '.',
      '..',
      'x' * 256,
    ]) {
      expect(
        () => adapter.parseResponse(
          _response(
            begin.handle,
            state: pb.ActivityRequestState.ACTIVITY_REQUEST_STATE_COMPLETED,
            chunks: begin.handle.chunkCount,
            bytes: begin.handle.contentSizeBytes,
            updated: _now + 4,
            completed: true,
            completedFileName: unsafeFileName,
          ),
          expected: begin.handle,
        ),
        throwsFormatException,
      );
    }
  });

  test('enforces expiry priority and accepts absent-false retryable', () {
    final begin = _smallBegin();
    addTearDown(begin.releaseSensitiveBytes);
    final adapter = _adapter();
    final expired = adapter.parseResponse(
      _response(
        begin.handle,
        state: pb.ActivityRequestState.ACTIVITY_REQUEST_STATE_EXPIRED,
        chunks: 1,
        bytes: 3,
        updated: begin.handle.expiresUnixMs,
        expired: true,
      ),
      expected: begin.handle,
    );
    expect(expired.expiredUnixMs, begin.handle.expiresUnixMs);

    final badExpiry = _response(
      begin.handle,
      state: pb.ActivityRequestState.ACTIVITY_REQUEST_STATE_EXPIRED,
      chunks: 1,
      bytes: 3,
      updated: begin.handle.expiresUnixMs,
      expired: true,
    )..expired.expiredUnixMs = Int64(begin.handle.expiresUnixMs - 1);
    expect(
      () => adapter.parseResponse(badExpiry, expected: begin.handle),
      throwsFormatException,
    );

    expect(
      () => adapter.parseResponse(
        _response(
          begin.handle,
          state: pb.ActivityRequestState.ACTIVITY_REQUEST_STATE_COMPLETED,
          chunks: begin.handle.chunkCount,
          bytes: begin.handle.contentSizeBytes,
          updated: begin.handle.expiresUnixMs,
          completed: true,
        ),
        expected: begin.handle,
      ),
      throwsFormatException,
    );

    final failed = adapter.parseResponse(
      _response(
        begin.handle,
        state: pb.ActivityRequestState.ACTIVITY_REQUEST_STATE_FAILED,
        chunks: 1,
        bytes: 3,
        updated: _now + 5,
        failure: common.StructuredError(
          code: common.ErrorCode.ERROR_CODE_UNAVAILABLE,
          origin: common.ErrorOrigin.ERROR_ORIGIN_PLATFORM_HOST,
          message: 'document writer unavailable',
          retryable: false,
        ),
      ),
      expected: begin.handle,
    );
    expect(failed.receipt.terminalError?.retryable, isFalse);
  });
}

ControlV1DiagnosticsExportAdapter _adapter() =>
    ControlV1DiagnosticsExportAdapter(
      clock: () => _now,
      nonce: () => '21011111111111111111111111111111',
    );

ControlV1DiagnosticsExportBegin _smallBegin() => _adapter().begin(
      utf8Bytes: Uint8List.fromList(utf8.encode('abcdef')),
      fileName: 'netpilot-diagnostics.txt',
    );

pb.ExportDiagnosticsResponse _response(
  ControlV1DiagnosticsExportHandle handle, {
  required pb.ActivityRequestState state,
  required int chunks,
  required int bytes,
  required int updated,
  bool completed = false,
  String? completedFileName,
  bool expired = false,
  common.StructuredError? failure,
}) {
  final terminal =
      state != pb.ActivityRequestState.ACTIVITY_REQUEST_STATE_PENDING;
  return pb.ExportDiagnosticsResponse(
    receipt: pb.ActivityRequestReceipt(
      ref: handle.toRefProto(),
      state: state,
      replayed: false,
      updatedUnixMs: Int64(updated),
      terminalUnixMs: terminal ? Int64(updated) : null,
      terminalError: failure,
    ),
    progress: pb.DiagnosticsExportProgress(
      manifest: handle.toManifestProto(),
      chunksReceived: chunks,
      bytesReceived: Int64(bytes),
    ),
    completed: completed
        ? pb.DiagnosticsExportCompleted(
            fileName: completedFileName ?? handle.fileName,
            destinationUri: 'content://documents/report',
            bytesWritten: Int64(handle.contentSizeBytes),
            contentSha256: handle.contentSha256,
          )
        : null,
    expired: expired
        ? pb.ActivityRequestExpired(
            expiredUnixMs: Int64(handle.expiresUnixMs),
          )
        : null,
  );
}

String _manifestFingerprint(pb.DiagnosticsExportManifest manifest) {
  final canonical = jsonEncode(SplayTreeMap<String, Object>.of({
    'chunk_count': manifest.chunkCount,
    'content_sha256': manifest.contentSha256,
    'content_size_bytes': manifest.contentSizeBytes.toInt(),
    'file_name': manifest.fileName,
    'media_type': manifest.mediaType,
  }));
  return 'sha256:${sha256.convert(utf8.encode(canonical))}';
}

const int _now = 1735689600000;
