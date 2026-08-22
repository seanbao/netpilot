import 'dart:collection';
import 'dart:convert';
import 'dart:typed_data';

import 'package:crypto/crypto.dart';
import 'package:fixnum/fixnum.dart';
import 'package:netpilot/bridge/gen/netpilot/v1/common.pb.dart' as common;
import 'package:netpilot/bridge/gen/netpilot/v1/read_models.pb.dart' as pb;

import 'control_v1_activity_request_adapter.dart'
    show
        ControlV1ActivityRequestClock,
        ControlV1ActivityRequestNonce,
        ControlV1ActivityRequestState;

// Document selection has its own bounded lifetime; permission/settings remain at 120s.
const int controlV1DiagnosticsExportMaxTtlMs = 300000;
const int controlV1DiagnosticsExportDefaultMaxQueries = 300;
const int controlV1DiagnosticsExportHardMaxQueries = 300;

const int controlV1DiagnosticsExportMaxBytes = 4 * 1024 * 1024;
const int controlV1DiagnosticsExportChunkBytes = 48 * 1024;
const int controlV1DiagnosticsExportMaxChunks = 128;
const String controlV1DiagnosticsExportMediaType = 'text/plain; charset=utf-8';

final class ControlV1DiagnosticsExportHandle {
  ControlV1DiagnosticsExportHandle._(
    pb.ActivityRequestRef ref,
    pb.DiagnosticsExportManifest manifest,
  )   : _ref = ref.clone(),
        _manifest = manifest.clone() {
    _validateManifest(_manifest);
    _validateRef(_ref, _manifest);
  }

  final pb.ActivityRequestRef _ref;
  final pb.DiagnosticsExportManifest _manifest;

  String get logicalId => _ref.logicalId;
  int get createdUnixMs => _ref.createdUnixMs.toInt();
  int get expiresUnixMs => _ref.expiresUnixMs.toInt();
  String get payloadFingerprint => _ref.payloadFingerprint;
  String get fileName => _manifest.fileName;
  int get contentSizeBytes => _manifest.contentSizeBytes.toInt();
  String get contentSha256 => _manifest.contentSha256;
  int get chunkCount => _manifest.chunkCount;

  pb.ActivityRequestRef toRefProto() => _ref.clone();
  pb.DiagnosticsExportManifest toManifestProto() => _manifest.clone();
}

final class ControlV1DiagnosticsExportBegin {
  ControlV1DiagnosticsExportBegin._takeOwnership({
    required this.handle,
    required pb.ExportDiagnosticsRequest request,
    required Iterable<pb.ExportDiagnosticsRequest> appendRequests,
  })  : _beginRequest = request,
        _appendRequests = ListQueue.of(appendRequests);

  final ControlV1DiagnosticsExportHandle handle;
  pb.ExportDiagnosticsRequest? _beginRequest;
  final ListQueue<pb.ExportDiagnosticsRequest> _appendRequests;
  pb.ExportDiagnosticsRequest? _inFlight;
  bool _sensitiveBytesReleased = false;

  bool get hasPendingAppendUploads => _appendRequests.isNotEmpty;
  bool get sensitiveBytesReleased => _sensitiveBytesReleased;

  int get retainedSensitiveByteCount => <pb.ExportDiagnosticsRequest?>[
        _beginRequest,
        _inFlight,
        ..._appendRequests,
      ].fold(
        0,
        (total, request) => total + _sensitiveByteCount(request),
      );

  /// Transfers the one begin upload without cloning its sensitive chunk.
  pb.ExportDiagnosticsRequest takeBeginUpload() {
    final request = _beginRequest;
    if (request == null) {
      throw StateError('diagnostics export begin upload is unavailable');
    }
    _beginRequest = null;
    return _takeUpload(request);
  }

  /// Transfers append uploads in deterministic chunk-index order, one at a time.
  pb.ExportDiagnosticsRequest? takeNextAppendUpload() {
    if (_inFlight != null) {
      throw StateError('diagnostics export upload is still in flight');
    }
    if (_appendRequests.isEmpty) return null;
    return _takeUpload(_appendRequests.removeFirst());
  }

  /// Zeroes and removes the data field of the exact upload returned by a take method.
  void releaseUpload(pb.ExportDiagnosticsRequest request) {
    if (!identical(_inFlight, request)) {
      throw StateError('diagnostics export upload ownership changed');
    }
    _zeroizeRequestChunk(request);
    _inFlight = null;
    _markReleasedIfEmpty();
  }

  /// Idempotently releases in-flight and unsent chunks after any terminal path.
  void releaseSensitiveBytes() {
    _zeroizeRequestChunk(_beginRequest);
    _zeroizeRequestChunk(_inFlight);
    for (final request in _appendRequests) {
      _zeroizeRequestChunk(request);
    }
    _beginRequest = null;
    _inFlight = null;
    _appendRequests.clear();
    _sensitiveBytesReleased = true;
  }

  pb.ExportDiagnosticsRequest _takeUpload(
    pb.ExportDiagnosticsRequest request,
  ) {
    if (_sensitiveBytesReleased || _inFlight != null) {
      throw StateError('diagnostics export upload plan is not available');
    }
    _inFlight = request;
    return request;
  }

  void _markReleasedIfEmpty() {
    if (_beginRequest == null && _inFlight == null && _appendRequests.isEmpty) {
      _sensitiveBytesReleased = true;
    }
  }
}

int _sensitiveByteCount(pb.ExportDiagnosticsRequest? request) {
  final chunk = _requestChunk(request);
  return chunk != null && chunk.hasData() ? chunk.data.length : 0;
}

void _zeroizeRequestChunk(pb.ExportDiagnosticsRequest? request) {
  final chunk = _requestChunk(request);
  if (chunk != null) _zeroizeChunk(chunk);
}

pb.DiagnosticsExportChunk? _requestChunk(
  pb.ExportDiagnosticsRequest? request,
) {
  if (request == null) return null;
  return switch (request.whichAction()) {
    pb.ExportDiagnosticsRequest_Action.begin
        when request.begin.hasFirstChunk() =>
      request.begin.firstChunk,
    pb.ExportDiagnosticsRequest_Action.appendChunk
        when request.appendChunk.hasChunk() =>
      request.appendChunk.chunk,
    _ => null,
  };
}

void _zeroizeChunk(pb.DiagnosticsExportChunk chunk) {
  if (!chunk.hasData()) return;
  final bytes = chunk.data;
  bytes.fillRange(0, bytes.length, 0);
  chunk.clearData();
}

final class ControlV1DiagnosticsExportReceiptView {
  ControlV1DiagnosticsExportReceiptView._({
    required this.handle,
    required this.state,
    required this.replayed,
    required this.updatedUnixMs,
    required this.terminalUnixMs,
    common.StructuredError? terminalError,
  }) : _terminalError = terminalError?.clone();

  final ControlV1DiagnosticsExportHandle handle;
  final ControlV1ActivityRequestState state;
  final bool replayed;
  final int updatedUnixMs;
  final int? terminalUnixMs;
  final common.StructuredError? _terminalError;

  common.StructuredError? get terminalError => _terminalError?.clone();
  bool get isTerminal => state != ControlV1ActivityRequestState.pending;
}

final class ControlV1DiagnosticsExportProgressView {
  const ControlV1DiagnosticsExportProgressView({
    required this.chunksReceived,
    required this.bytesReceived,
    required this.chunkCount,
    required this.contentSizeBytes,
  });

  final int chunksReceived;
  final int bytesReceived;
  final int chunkCount;
  final int contentSizeBytes;

  bool get ready =>
      chunksReceived == chunkCount && bytesReceived == contentSizeBytes;
}

final class ControlV1DiagnosticsExportCompletedEvidence {
  const ControlV1DiagnosticsExportCompletedEvidence({
    required this.fileName,
    required this.destinationUri,
    required this.bytesWritten,
    required this.contentSha256,
  });

  /// Authoritative provider display name; the manifest name was only a suggestion.
  final String fileName;
  final String destinationUri;
  final int bytesWritten;
  final String contentSha256;
}

final class ControlV1DiagnosticsExportResult {
  const ControlV1DiagnosticsExportResult({
    required this.receipt,
    required this.progress,
    this.completed,
    this.cancellationReason,
    this.expiredUnixMs,
  });

  final ControlV1DiagnosticsExportReceiptView receipt;
  final ControlV1DiagnosticsExportProgressView progress;
  final ControlV1DiagnosticsExportCompletedEvidence? completed;
  final String? cancellationReason;
  final int? expiredUnixMs;
}

/// Rejects Host progress rewrites while retaining a bounded immutable snapshot.
final class ControlV1DiagnosticsExportProgressTracker {
  ControlV1DiagnosticsExportProgressTracker(
      ControlV1DiagnosticsExportResult initial)
      : _last = initial;

  final ControlV1DiagnosticsExportResult _last;

  ControlV1DiagnosticsExportResult get last => _last;

  ControlV1DiagnosticsExportProgressTracker after(
    ControlV1DiagnosticsExportResult next,
  ) {
    if (!_sameHandle(_last.receipt.handle, next.receipt.handle)) {
      throw const FormatException(
        'diagnostics export response changed its strong request ref',
      );
    }
    if (next.receipt.updatedUnixMs < _last.receipt.updatedUnixMs ||
        next.progress.chunksReceived < _last.progress.chunksReceived ||
        next.progress.bytesReceived < _last.progress.bytesReceived) {
      throw const FormatException(
        'diagnostics export response rewrote monotonic progress',
      );
    }
    if (_last.receipt.isTerminal) {
      throw const FormatException(
        'diagnostics export response advanced after a terminal receipt',
      );
    }
    return ControlV1DiagnosticsExportProgressTracker(next);
  }
}

/// Pure OP210 protobuf builder/parser. It performs no transport or file I/O.
final class ControlV1DiagnosticsExportAdapter {
  ControlV1DiagnosticsExportAdapter({
    required ControlV1ActivityRequestClock clock,
    required ControlV1ActivityRequestNonce nonce,
    this.defaultTtlMs = controlV1DiagnosticsExportMaxTtlMs,
  })  : _clock = clock,
        _nonce = nonce {
    _requireTtl(defaultTtlMs);
  }

  final ControlV1ActivityRequestClock _clock;
  final ControlV1ActivityRequestNonce _nonce;
  final int defaultTtlMs;

  ControlV1DiagnosticsExportBegin begin({
    required Uint8List utf8Bytes,
    required String fileName,
    int? ttlMs,
  }) {
    final content = Uint8List.fromList(utf8Bytes);
    final chunks = <pb.DiagnosticsExportChunk>[];
    try {
      if (content.isEmpty ||
          content.length > controlV1DiagnosticsExportMaxBytes) {
        throw RangeError.range(
          content.length,
          1,
          controlV1DiagnosticsExportMaxBytes,
          'utf8Bytes.length',
        );
      }
      _requireFileName(fileName);
      for (var offset = 0, index = 0;
          offset < content.length;
          offset += controlV1DiagnosticsExportChunkBytes, index += 1) {
        final candidateEnd = offset + controlV1DiagnosticsExportChunkBytes;
        final end =
            candidateEnd < content.length ? candidateEnd : content.length;
        final bytes = Uint8List(end - offset)
          ..setRange(0, end - offset, content, offset);
        chunks.add(
          pb.DiagnosticsExportChunk(
            index: index,
            data: bytes,
            dataSha256: _fingerprint(bytes),
          ),
        );
      }
      if (chunks.length > controlV1DiagnosticsExportMaxChunks) {
        throw StateError('diagnostics export chunk plan exceeded its limit');
      }
      final manifest = pb.DiagnosticsExportManifest(
        fileName: fileName,
        mediaType: controlV1DiagnosticsExportMediaType,
        contentSizeBytes: Int64(content.length),
        contentSha256: _fingerprint(content),
        chunkCount: chunks.length,
      );
      final ref = _newRef(manifest, ttlMs ?? defaultTtlMs);
      final handle = ControlV1DiagnosticsExportHandle._(ref, manifest);
      final begin = pb.ExportDiagnosticsRequest(
        begin: pb.BeginExportDiagnosticsRequest(
          ref: ref,
          manifest: manifest,
          firstChunk: chunks.first,
        ),
      );
      final appends = <pb.ExportDiagnosticsRequest>[
        for (final chunk in chunks.skip(1))
          pb.ExportDiagnosticsRequest(
            appendChunk: pb.AppendDiagnosticsExportChunkRequest(
              ref: ref.clone(),
              chunk: chunk,
            ),
          ),
      ];
      return ControlV1DiagnosticsExportBegin._takeOwnership(
        handle: handle,
        request: begin,
        appendRequests: appends,
      );
    } catch (_) {
      for (final chunk in chunks) {
        _zeroizeChunk(chunk);
      }
      rethrow;
    } finally {
      content.fillRange(0, content.length, 0);
    }
  }

  pb.ExportDiagnosticsRequest query(ControlV1DiagnosticsExportHandle handle) =>
      pb.ExportDiagnosticsRequest(
        query: pb.QueryActivityRequest(ref: handle.toRefProto()),
      );

  ControlV1DiagnosticsExportResult parseResponse(
    pb.ExportDiagnosticsResponse response, {
    required ControlV1DiagnosticsExportHandle expected,
  }) {
    final receipt = _parseReceipt(response, expected);
    final progress = _parseProgress(response, expected);
    ControlV1DiagnosticsExportCompletedEvidence? completed;
    String? cancellationReason;
    int? expiredUnixMs;

    switch (receipt.state) {
      case ControlV1ActivityRequestState.pending:
      case ControlV1ActivityRequestState.failed:
        if (response.whichOutcome() !=
            pb.ExportDiagnosticsResponse_Outcome.notSet) {
          throw const FormatException(
            'pending or failed diagnostics export contains an outcome',
          );
        }
      case ControlV1ActivityRequestState.completed:
        if (response.whichOutcome() !=
                pb.ExportDiagnosticsResponse_Outcome.completed ||
            !progress.ready) {
          throw const FormatException(
            'completed diagnostics export omitted verified completion evidence',
          );
        }
        completed = _parseCompleted(response.completed, expected);
      case ControlV1ActivityRequestState.cancelled:
        if (response.whichOutcome() !=
            pb.ExportDiagnosticsResponse_Outcome.cancelled) {
          throw const FormatException(
            'cancelled diagnostics export omitted its outcome',
          );
        }
        cancellationReason = _cancellationReason(response.cancelled);
      case ControlV1ActivityRequestState.expired:
        if (response.whichOutcome() !=
            pb.ExportDiagnosticsResponse_Outcome.expired) {
          throw const FormatException(
            'expired diagnostics export omitted its outcome',
          );
        }
        expiredUnixMs = _expiredUnixMs(response.expired, expected);
    }
    return ControlV1DiagnosticsExportResult(
      receipt: receipt,
      progress: progress,
      completed: completed,
      cancellationReason: cancellationReason,
      expiredUnixMs: expiredUnixMs,
    );
  }

  pb.ActivityRequestRef _newRef(
    pb.DiagnosticsExportManifest manifest,
    int ttlMs,
  ) {
    _requireTtl(ttlMs);
    final createdUnixMs = _clock();
    if (createdUnixMs <= 0 || createdUnixMs > _maxInt64 - ttlMs) {
      throw StateError(
        'system clock cannot create a diagnostics export reference',
      );
    }
    final nonce = _nonce();
    if (!_noncePattern.hasMatch(nonce) || nonce == _zeroNonce) {
      throw StateError(
        'diagnostics export nonce must be non-zero lowercase 32-hex',
      );
    }
    final expiresUnixMs = createdUnixMs + ttlMs;
    return pb.ActivityRequestRef(
      logicalId: 'a1:210:$createdUnixMs:$expiresUnixMs:$nonce',
      operation: common.Operation.OPERATION_EXPORT_DIAGNOSTICS,
      payloadFingerprint: _manifestFingerprint(manifest),
      createdUnixMs: Int64(createdUnixMs),
      expiresUnixMs: Int64(expiresUnixMs),
    );
  }
}

ControlV1DiagnosticsExportReceiptView _parseReceipt(
  pb.ExportDiagnosticsResponse response,
  ControlV1DiagnosticsExportHandle expected,
) {
  if (!response.hasReceipt()) {
    throw const FormatException('diagnostics export omitted its receipt');
  }
  final receipt = response.receipt;
  if (!receipt.hasRef() ||
      !receipt.hasState() ||
      !receipt.hasReplayed() ||
      !receipt.hasUpdatedUnixMs()) {
    throw const FormatException(
      'diagnostics export receipt omitted required field presence',
    );
  }
  _validateRef(receipt.ref, expected.toManifestProto());
  if (!_sameRef(receipt.ref, expected.toRefProto())) {
    throw const FormatException(
      'diagnostics export receipt returned a different strong ref',
    );
  }
  final state = _state(receipt.state);
  final updatedUnixMs = receipt.updatedUnixMs.toInt();
  final terminalUnixMs =
      receipt.hasTerminalUnixMs() ? receipt.terminalUnixMs.toInt() : null;
  if (updatedUnixMs < expected.createdUnixMs) {
    throw const FormatException('diagnostics export receipt predates its ref');
  }
  if (state == ControlV1ActivityRequestState.pending) {
    if (terminalUnixMs != null ||
        receipt.hasTerminalError() ||
        updatedUnixMs >= expected.expiresUnixMs) {
      throw const FormatException(
        'pending diagnostics export contains terminal or expired evidence',
      );
    }
  } else {
    if (terminalUnixMs == null || terminalUnixMs != updatedUnixMs) {
      throw const FormatException(
        'terminal diagnostics export has inconsistent timestamps',
      );
    }
    if (state == ControlV1ActivityRequestState.failed) {
      if (!receipt.hasTerminalError()) {
        throw const FormatException(
          'failed diagnostics export omitted its structured error',
        );
      }
      _validateTerminalError(receipt.terminalError);
    } else if (receipt.hasTerminalError()) {
      throw const FormatException(
        'non-failed diagnostics export contains a terminal error',
      );
    }
    if (state == ControlV1ActivityRequestState.expired) {
      if (terminalUnixMs < expected.expiresUnixMs) {
        throw const FormatException(
          'expired diagnostics export predates its expiry',
        );
      }
    } else if (terminalUnixMs >= expected.expiresUnixMs) {
      throw const FormatException(
        'non-expired diagnostics export reached its expiry',
      );
    }
  }
  return ControlV1DiagnosticsExportReceiptView._(
    handle: expected,
    state: state,
    replayed: receipt.replayed,
    updatedUnixMs: updatedUnixMs,
    terminalUnixMs: terminalUnixMs,
    terminalError: receipt.hasTerminalError() ? receipt.terminalError : null,
  );
}

ControlV1DiagnosticsExportProgressView _parseProgress(
  pb.ExportDiagnosticsResponse response,
  ControlV1DiagnosticsExportHandle expected,
) {
  if (!response.hasProgress() ||
      !response.progress.hasManifest() ||
      !response.progress.hasChunksReceived() ||
      !response.progress.hasBytesReceived()) {
    throw const FormatException(
      'diagnostics export response omitted required progress presence',
    );
  }
  final progress = response.progress;
  _validateManifest(progress.manifest);
  if (!_sameManifest(progress.manifest, expected.toManifestProto())) {
    throw const FormatException(
      'diagnostics export response rewrote its immutable manifest',
    );
  }
  final chunks = progress.chunksReceived;
  final bytes = progress.bytesReceived.toInt();
  if (chunks < 0 ||
      chunks > expected.chunkCount ||
      bytes < 0 ||
      bytes > expected.contentSizeBytes ||
      ((chunks == 0) != (bytes == 0))) {
    throw const FormatException(
      'diagnostics export response contains invalid upload progress',
    );
  }
  return ControlV1DiagnosticsExportProgressView(
    chunksReceived: chunks,
    bytesReceived: bytes,
    chunkCount: expected.chunkCount,
    contentSizeBytes: expected.contentSizeBytes,
  );
}

ControlV1DiagnosticsExportCompletedEvidence _parseCompleted(
  pb.DiagnosticsExportCompleted value,
  ControlV1DiagnosticsExportHandle expected,
) {
  if (!value.hasFileName() ||
      !value.hasDestinationUri() ||
      !value.hasBytesWritten() ||
      !value.hasContentSha256() ||
      !_isSafeDocumentFileName(value.fileName) ||
      value.bytesWritten.toInt() != expected.contentSizeBytes ||
      value.contentSha256 != expected.contentSha256 ||
      value.destinationUri.isEmpty ||
      value.destinationUri != value.destinationUri.trim() ||
      value.destinationUri.codeUnits.any((unit) => unit < 0x20)) {
    throw const FormatException(
      'diagnostics export completion contains unsafe or inconsistent evidence',
    );
  }
  return ControlV1DiagnosticsExportCompletedEvidence(
    fileName: value.fileName,
    destinationUri: value.destinationUri,
    bytesWritten: value.bytesWritten.toInt(),
    contentSha256: value.contentSha256,
  );
}

void _validateManifest(pb.DiagnosticsExportManifest manifest) {
  if (!manifest.hasFileName() ||
      !manifest.hasMediaType() ||
      !manifest.hasContentSizeBytes() ||
      !manifest.hasContentSha256() ||
      !manifest.hasChunkCount()) {
    throw const FormatException(
      'diagnostics export manifest omitted required field presence',
    );
  }
  _requireFileName(manifest.fileName);
  final size = manifest.contentSizeBytes.toInt();
  if (manifest.mediaType != controlV1DiagnosticsExportMediaType ||
      size < 1 ||
      size > controlV1DiagnosticsExportMaxBytes ||
      !_fingerprintPattern.hasMatch(manifest.contentSha256) ||
      manifest.chunkCount < 1 ||
      manifest.chunkCount > controlV1DiagnosticsExportMaxChunks ||
      manifest.chunkCount > size) {
    throw const FormatException('diagnostics export manifest is invalid');
  }
}

void _validateRef(
  pb.ActivityRequestRef ref,
  pb.DiagnosticsExportManifest manifest,
) {
  if (!ref.hasLogicalId() ||
      !ref.hasOperation() ||
      !ref.hasPayloadFingerprint() ||
      !ref.hasCreatedUnixMs() ||
      !ref.hasExpiresUnixMs()) {
    throw const FormatException(
      'diagnostics export ref omitted required field presence',
    );
  }
  final created = ref.createdUnixMs.toInt();
  final expires = ref.expiresUnixMs.toInt();
  final match = _logicalIdPattern.firstMatch(ref.logicalId);
  if (ref.operation != common.Operation.OPERATION_EXPORT_DIAGNOSTICS ||
      ref.payloadFingerprint != _manifestFingerprint(manifest) ||
      created <= 0 ||
      expires <= created ||
      expires - created > controlV1DiagnosticsExportMaxTtlMs ||
      match == null ||
      int.tryParse(match.group(1)!) != created ||
      int.tryParse(match.group(2)!) != expires ||
      match.group(3) == _zeroNonce) {
    throw const FormatException(
      'diagnostics export ref is not bound to its immutable manifest',
    );
  }
}

String _manifestFingerprint(pb.DiagnosticsExportManifest manifest) {
  _validateManifest(manifest);
  final canonical = jsonEncode(SplayTreeMap<String, Object>.of({
    'chunk_count': manifest.chunkCount,
    'content_sha256': manifest.contentSha256,
    'content_size_bytes': manifest.contentSizeBytes.toInt(),
    'file_name': manifest.fileName,
    'media_type': manifest.mediaType,
  }));
  return _fingerprint(utf8.encode(canonical));
}

String _fingerprint(List<int> bytes) => 'sha256:${sha256.convert(bytes)}';

String _cancellationReason(pb.ActivityRequestCancelled value) {
  if (!value.hasReason() ||
      value.reason.isEmpty ||
      value.reason != value.reason.trim() ||
      value.reason.length > 256) {
    throw const FormatException(
      'diagnostics export cancellation reason is not canonical',
    );
  }
  return value.reason;
}

int _expiredUnixMs(
  pb.ActivityRequestExpired value,
  ControlV1DiagnosticsExportHandle expected,
) {
  if (!value.hasExpiredUnixMs() ||
      value.expiredUnixMs.toInt() != expected.expiresUnixMs) {
    throw const FormatException(
      'diagnostics export expiration differs from its request ref',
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
      'diagnostics export terminal error is incomplete or non-canonical',
    );
  }
}

ControlV1ActivityRequestState _state(pb.ActivityRequestState state) =>
    switch (state) {
      pb.ActivityRequestState.ACTIVITY_REQUEST_STATE_PENDING =>
        ControlV1ActivityRequestState.pending,
      pb.ActivityRequestState.ACTIVITY_REQUEST_STATE_COMPLETED =>
        ControlV1ActivityRequestState.completed,
      pb.ActivityRequestState.ACTIVITY_REQUEST_STATE_CANCELLED =>
        ControlV1ActivityRequestState.cancelled,
      pb.ActivityRequestState.ACTIVITY_REQUEST_STATE_EXPIRED =>
        ControlV1ActivityRequestState.expired,
      pb.ActivityRequestState.ACTIVITY_REQUEST_STATE_FAILED =>
        ControlV1ActivityRequestState.failed,
      _ => throw const FormatException(
          'diagnostics export receipt has an invalid state',
        ),
    };

void _requireFileName(String value) {
  if (!_isSafeDocumentFileName(value)) {
    throw const FormatException(
      'diagnostics export file name is not a safe document name',
    );
  }
}

bool _isSafeDocumentFileName(String value) =>
    value.isNotEmpty &&
    value == value.trim() &&
    value != '.' &&
    value != '..' &&
    utf8.encode(value).length <= 255 &&
    !_unsafeFileName.hasMatch(value);

void _requireTtl(int ttlMs) {
  if (ttlMs < 1 || ttlMs > controlV1DiagnosticsExportMaxTtlMs) {
    throw RangeError.range(
      ttlMs,
      1,
      controlV1DiagnosticsExportMaxTtlMs,
      'ttlMs',
    );
  }
}

bool _sameHandle(
  ControlV1DiagnosticsExportHandle left,
  ControlV1DiagnosticsExportHandle right,
) =>
    _sameRef(left.toRefProto(), right.toRefProto()) &&
    _sameManifest(left.toManifestProto(), right.toManifestProto());

bool _sameRef(pb.ActivityRequestRef left, pb.ActivityRequestRef right) =>
    left.logicalId == right.logicalId &&
    left.operation == right.operation &&
    left.payloadFingerprint == right.payloadFingerprint &&
    left.createdUnixMs == right.createdUnixMs &&
    left.expiresUnixMs == right.expiresUnixMs;

bool _sameManifest(
  pb.DiagnosticsExportManifest left,
  pb.DiagnosticsExportManifest right,
) =>
    left.fileName == right.fileName &&
    left.mediaType == right.mediaType &&
    left.contentSizeBytes == right.contentSizeBytes &&
    left.contentSha256 == right.contentSha256 &&
    left.chunkCount == right.chunkCount;

const int _maxInt64 = 9223372036854775807;
const String _zeroNonce = '00000000000000000000000000000000';
final RegExp _noncePattern = RegExp(r'^[0-9a-f]{32}$');
final RegExp _logicalIdPattern = RegExp(
  r'^a1:210:([1-9][0-9]*):([1-9][0-9]*):([0-9a-f]{32})$',
);
final RegExp _fingerprintPattern = RegExp(r'^sha256:[0-9a-f]{64}$');
final RegExp _unsafeFileName = RegExp(r'''[\\/:*?"<>|\x00-\x1f\x7f-\x9f]''');
