import 'dart:convert';
import 'dart:typed_data';

import 'package:fixnum/fixnum.dart';
import 'package:netpilot/bridge/gen/netpilot/v1/common.pb.dart' as common;
import 'package:netpilot/bridge/gen/netpilot/v1/read_models.pb.dart' as pb;

import 'control_v1_activity_request_adapter.dart'
    show
        ControlV1ActivityRequestClock,
        ControlV1ActivityRequestNonce,
        ControlV1ActivityRequestState;
import 'models.dart';

const int controlV1ProfileContentMaxBytes = 1024 * 1024;
// The file picker also stages portable backups; Core YAML parsing retains its
// separate 1 MiB input limit.
const int controlV1ProfileTransferMaxBytes = 4 * 1024 * 1024;
const int controlV1ProfileFileMaxTtlMs = 300000;
const int controlV1ProfileFileDefaultMaxQueries = 300;
const int controlV1ProfileFileHardMaxQueries = 300;
const String controlV1ProfileFilePayloadFingerprint =
    'sha256:44136fa355b3678a1146ad16f7e8649e94fb4fc21fe77e8310c060f61caaff8a';

/// Immutable OP211 identity retained across begin retries and bounded queries.
final class ControlV1ProfileFileHandle {
  ControlV1ProfileFileHandle._(pb.ActivityRequestRef ref) : _ref = ref.clone() {
    _validateRef(_ref);
  }

  factory ControlV1ProfileFileHandle.fromRef(pb.ActivityRequestRef ref) =>
      ControlV1ProfileFileHandle._(ref);

  final pb.ActivityRequestRef _ref;

  String get logicalId => _ref.logicalId;
  String get payloadFingerprint => _ref.payloadFingerprint;
  int get createdUnixMs => _ref.createdUnixMs.toInt();
  int get expiresUnixMs => _ref.expiresUnixMs.toInt();

  pb.ActivityRequestRef toProto() => _ref.clone();
}

final class ControlV1ProfileFileBegin {
  const ControlV1ProfileFileBegin({
    required this.handle,
    required this.request,
  });

  final ControlV1ProfileFileHandle handle;
  final pb.PickProfileFileRequest request;
}

final class ControlV1ProfileFileReceiptView {
  ControlV1ProfileFileReceiptView._({
    required this.handle,
    required this.state,
    required this.replayed,
    required this.updatedUnixMs,
    required this.terminalUnixMs,
    common.StructuredError? terminalError,
  }) : _terminalError = terminalError?.clone();

  final ControlV1ProfileFileHandle handle;
  final ControlV1ActivityRequestState state;
  final bool replayed;
  final int updatedUnixMs;
  final int? terminalUnixMs;
  final common.StructuredError? _terminalError;

  common.StructuredError? get terminalError => _terminalError?.clone();
  bool get isTerminal => state != ControlV1ActivityRequestState.pending;
}

final class ControlV1PickedProfileFile {
  const ControlV1PickedProfileFile({
    required this.sourceName,
    required this.contentLease,
  });

  final String sourceName;
  final ProfileContentLeaseView contentLease;
}

final class ControlV1ProfileFileResult {
  const ControlV1ProfileFileResult({
    required this.receipt,
    this.completed,
    this.cancellationReason,
    this.expiredUnixMs,
  });

  final ControlV1ProfileFileReceiptView receipt;
  final ControlV1PickedProfileFile? completed;
  final String? cancellationReason;
  final int? expiredUnixMs;
}

/// Immutable bounded polling state that rejects stale or rebound OP211 results.
final class ControlV1ProfileFilePollingState {
  ControlV1ProfileFilePollingState({
    required ControlV1ProfileFileResult initial,
    this.maxQueries = controlV1ProfileFileDefaultMaxQueries,
  })  : _last = initial,
        queries = 0 {
    _requireQueryLimit(maxQueries);
  }

  ControlV1ProfileFilePollingState._({
    required ControlV1ProfileFileResult last,
    required this.maxQueries,
    required this.queries,
  }) : _last = last;

  final ControlV1ProfileFileResult _last;
  final int maxQueries;
  final int queries;

  ControlV1ProfileFileResult get last => _last;
  bool get canQuery => !_last.receipt.isTerminal && queries < maxQueries;
  bool get exhausted => !_last.receipt.isTerminal && queries >= maxQueries;

  ControlV1ProfileFilePollingState afterQuery(
    ControlV1ProfileFileResult result,
  ) {
    if (!canQuery) {
      throw StateError('profile file polling is terminal or exhausted');
    }
    if (!_sameRef(
      _last.receipt.handle.toProto(),
      result.receipt.handle.toProto(),
    )) {
      throw const FormatException(
        'profile file query returned a different strong ref',
      );
    }
    if (result.receipt.updatedUnixMs < _last.receipt.updatedUnixMs) {
      throw const FormatException(
          'profile file query returned a stale receipt');
    }
    return ControlV1ProfileFilePollingState._(
      last: result,
      maxQueries: maxQueries,
      queries: queries + 1,
    );
  }
}

/// Pure OP211 generated-protobuf builder/parser. It performs no transport or I/O.
final class ControlV1ProfileFileAdapter {
  ControlV1ProfileFileAdapter({
    required ControlV1ActivityRequestClock clock,
    required ControlV1ActivityRequestNonce nonce,
    this.defaultTtlMs = controlV1ProfileFileMaxTtlMs,
  })  : _clock = clock,
        _nonce = nonce {
    _requireTtl(defaultTtlMs);
  }

  final ControlV1ActivityRequestClock _clock;
  final ControlV1ActivityRequestNonce _nonce;
  final int defaultTtlMs;

  ControlV1ProfileFileBegin begin({int? ttlMs}) {
    final ref = _newRef(ttlMs ?? defaultTtlMs);
    final handle = ControlV1ProfileFileHandle._(ref);
    return ControlV1ProfileFileBegin(
      handle: handle,
      request: pb.PickProfileFileRequest(
        begin: pb.BeginPickProfileFileRequest(ref: ref.clone()),
      ),
    );
  }

  pb.PickProfileFileRequest query(ControlV1ProfileFileHandle handle) =>
      pb.PickProfileFileRequest(
        query: pb.QueryActivityRequest(ref: handle.toProto()),
      );

  ControlV1ProfileFileResult parseResponse(
    pb.PickProfileFileResponse response, {
    required ControlV1ProfileFileHandle expected,
  }) {
    final receipt = _parseReceipt(response, expected);
    ControlV1PickedProfileFile? completed;
    String? cancellationReason;
    int? expiredUnixMs;

    switch (receipt.state) {
      case ControlV1ActivityRequestState.pending:
      case ControlV1ActivityRequestState.failed:
        if (response.whichOutcome() !=
            pb.PickProfileFileResponse_Outcome.notSet) {
          throw const FormatException(
            'pending or failed profile file response contains an outcome',
          );
        }
      case ControlV1ActivityRequestState.completed:
        if (response.whichOutcome() !=
            pb.PickProfileFileResponse_Outcome.completed) {
          throw const FormatException(
            'completed profile file response omitted its outcome',
          );
        }
        completed = _parseCompleted(
          response.completed,
          nowUnixMs: _clock(),
        );
      case ControlV1ActivityRequestState.cancelled:
        if (response.whichOutcome() !=
            pb.PickProfileFileResponse_Outcome.cancelled) {
          throw const FormatException(
            'cancelled profile file response omitted its outcome',
          );
        }
        cancellationReason = _parseCancellation(response.cancelled);
      case ControlV1ActivityRequestState.expired:
        if (response.whichOutcome() !=
            pb.PickProfileFileResponse_Outcome.expired) {
          throw const FormatException(
            'expired profile file response omitted its outcome',
          );
        }
        expiredUnixMs = _parseExpiry(response.expired, expected);
    }
    return ControlV1ProfileFileResult(
      receipt: receipt,
      completed: completed,
      cancellationReason: cancellationReason,
      expiredUnixMs: expiredUnixMs,
    );
  }

  pb.ActivityRequestRef _newRef(int ttlMs) {
    _requireTtl(ttlMs);
    final createdUnixMs = _clock();
    if (createdUnixMs <= 0 || createdUnixMs > _maxInt64 - ttlMs) {
      throw StateError('system clock cannot create a profile file reference');
    }
    final nonce = _nonce();
    if (!_noncePattern.hasMatch(nonce) || nonce == _zeroNonce) {
      throw StateError(
        'profile file nonce must be non-zero lowercase 32-hex',
      );
    }
    final expiresUnixMs = createdUnixMs + ttlMs;
    return pb.ActivityRequestRef(
      logicalId: 'a1:211:$createdUnixMs:$expiresUnixMs:$nonce',
      operation: common.Operation.OPERATION_PICK_PROFILE_FILE,
      payloadFingerprint: controlV1ProfileFilePayloadFingerprint,
      createdUnixMs: Int64(createdUnixMs),
      expiresUnixMs: Int64(expiresUnixMs),
    );
  }
}

ControlV1ProfileFileReceiptView _parseReceipt(
  pb.PickProfileFileResponse response,
  ControlV1ProfileFileHandle expected,
) {
  if (!response.hasReceipt()) {
    throw const FormatException('profile file response omitted its receipt');
  }
  final receipt = response.receipt;
  if (!receipt.hasRef() ||
      !receipt.hasState() ||
      !receipt.hasReplayed() ||
      !receipt.hasUpdatedUnixMs()) {
    throw const FormatException(
      'profile file receipt omitted required field presence',
    );
  }
  _validateRef(receipt.ref);
  if (!_sameRef(receipt.ref, expected.toProto())) {
    throw const FormatException(
      'profile file receipt returned a different strong ref',
    );
  }
  final state = _state(receipt.state);
  final updatedUnixMs = receipt.updatedUnixMs.toInt();
  final terminalUnixMs =
      receipt.hasTerminalUnixMs() ? receipt.terminalUnixMs.toInt() : null;
  if (updatedUnixMs < expected.createdUnixMs) {
    throw const FormatException('profile file receipt predates its ref');
  }
  if (state == ControlV1ActivityRequestState.pending) {
    if (terminalUnixMs != null ||
        receipt.hasTerminalError() ||
        updatedUnixMs >= expected.expiresUnixMs) {
      throw const FormatException(
        'pending profile file receipt contains terminal or expired evidence',
      );
    }
  } else {
    if (terminalUnixMs == null || terminalUnixMs != updatedUnixMs) {
      throw const FormatException(
        'terminal profile file receipt has inconsistent timestamps',
      );
    }
    if (state == ControlV1ActivityRequestState.failed) {
      if (!receipt.hasTerminalError()) {
        throw const FormatException(
          'failed profile file receipt omitted its structured error',
        );
      }
      _validateTerminalError(receipt.terminalError);
    } else if (receipt.hasTerminalError()) {
      throw const FormatException(
        'non-failed profile file receipt contains a terminal error',
      );
    }
    if (state == ControlV1ActivityRequestState.expired) {
      if (terminalUnixMs < expected.expiresUnixMs) {
        throw const FormatException(
          'expired profile file receipt predates its expiry',
        );
      }
    } else if (terminalUnixMs >= expected.expiresUnixMs) {
      throw const FormatException(
        'non-expired profile file receipt reached its expiry',
      );
    }
  }
  return ControlV1ProfileFileReceiptView._(
    handle: expected,
    state: state,
    replayed: receipt.replayed,
    updatedUnixMs: updatedUnixMs,
    terminalUnixMs: terminalUnixMs,
    terminalError: receipt.hasTerminalError() ? receipt.terminalError : null,
  );
}

ControlV1PickedProfileFile _parseCompleted(
  pb.PickedProfileFile value, {
  required int nowUnixMs,
}) {
  if (!value.hasSourceName() || !value.hasContentLease()) {
    throw const FormatException(
      'picked profile file omitted required field presence',
    );
  }
  validateProfileSourceName(value.sourceName);
  return ControlV1PickedProfileFile(
    sourceName: value.sourceName,
    contentLease: controlV1ProfileContentLease(
      value.contentLease,
      nowUnixMs: nowUnixMs,
    ),
  );
}

ProfileContentLeaseView controlV1ProfileContentLease(
  pb.ProfileContentLease value, {
  required int nowUnixMs,
  int maxContentBytes = controlV1ProfileTransferMaxBytes,
}) {
  if (!value.hasOpaqueToken() ||
      !value.hasDescriptor() ||
      !value.hasCreatedUnixMs() ||
      !value.hasExpiresUnixMs()) {
    throw const FormatException(
      'picked profile content lease omitted required field presence',
    );
  }
  final descriptor = value.descriptor;
  if (!descriptor.hasContentSizeBytes() || !descriptor.hasContentSha256()) {
    throw const FormatException(
      'picked profile content descriptor omitted required field presence',
    );
  }
  _requireWellFormedUtf16(
    value.opaqueToken,
    'picked profile content lease token',
  );
  final tokenBytes = Uint8List.fromList(utf8.encode(value.opaqueToken));
  try {
    final contentSizeBytes = descriptor.contentSizeBytes.toInt();
    final createdUnixMs = value.createdUnixMs.toInt();
    final expiresUnixMs = value.expiresUnixMs.toInt();
    if (value.opaqueToken.isEmpty ||
        value.opaqueToken != value.opaqueToken.trim() ||
        tokenBytes.length > _maximumLeaseTokenBytes ||
        _controlCharacters.hasMatch(value.opaqueToken) ||
        contentSizeBytes <= 0 ||
        contentSizeBytes > maxContentBytes ||
        !_fingerprintPattern.hasMatch(descriptor.contentSha256) ||
        createdUnixMs <= 0 ||
        expiresUnixMs <= nowUnixMs ||
        expiresUnixMs <= createdUnixMs ||
        expiresUnixMs - createdUnixMs > _maximumProfileContentLeaseLifetimeMs) {
      throw const FormatException(
        'picked profile content lease is invalid',
      );
    }
    return ProfileContentLeaseView(
      opaqueToken: value.opaqueToken,
      descriptor: ProfileContentDescriptorView(
        contentSizeBytes: contentSizeBytes,
        contentSha256: descriptor.contentSha256,
      ),
      createdUnixMs: createdUnixMs,
      expiresUnixMs: expiresUnixMs,
    );
  } finally {
    tokenBytes.fillRange(0, tokenBytes.length, 0);
  }
}

String _parseCancellation(pb.ActivityRequestCancelled value) {
  if (!value.hasReason() ||
      value.reason.isEmpty ||
      value.reason != value.reason.trim() ||
      value.reason.length > 256) {
    throw const FormatException(
      'profile file cancellation reason is not canonical',
    );
  }
  return value.reason;
}

int _parseExpiry(
  pb.ActivityRequestExpired value,
  ControlV1ProfileFileHandle expected,
) {
  if (!value.hasExpiredUnixMs() ||
      value.expiredUnixMs.toInt() != expected.expiresUnixMs) {
    throw const FormatException(
      'profile file expiration differs from its request ref',
    );
  }
  return value.expiredUnixMs.toInt();
}

void _validateRef(pb.ActivityRequestRef ref) {
  if (!ref.hasLogicalId() ||
      !ref.hasOperation() ||
      !ref.hasPayloadFingerprint() ||
      !ref.hasCreatedUnixMs() ||
      !ref.hasExpiresUnixMs()) {
    throw const FormatException(
      'profile file ref omitted required field presence',
    );
  }
  final created = ref.createdUnixMs.toInt();
  final expires = ref.expiresUnixMs.toInt();
  final match = _logicalIdPattern.firstMatch(ref.logicalId);
  if (ref.operation != common.Operation.OPERATION_PICK_PROFILE_FILE ||
      ref.payloadFingerprint != controlV1ProfileFilePayloadFingerprint ||
      created <= 0 ||
      expires <= created ||
      expires - created > controlV1ProfileFileMaxTtlMs ||
      match == null ||
      int.tryParse(match.group(1)!) != created ||
      int.tryParse(match.group(2)!) != expires ||
      match.group(3) == _zeroNonce) {
    throw const FormatException(
      'profile file ref is not bound to its canonical empty intent',
    );
  }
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
      'profile file terminal error is incomplete or non-canonical',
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
          'profile file receipt has an invalid state',
        ),
    };

void validateProfileSourceName(String value) {
  _requireWellFormedUtf16(value, 'picked profile source name');
  final bytes = Uint8List.fromList(utf8.encode(value));
  try {
    if (value.isEmpty ||
        value != value.trim() ||
        bytes.length > 255 ||
        _controlCharacters.hasMatch(value) ||
        _unsafeSourceNameCharacters.hasMatch(value)) {
      throw const FormatException(
        'picked profile source name is not canonical',
      );
    }
  } finally {
    bytes.fillRange(0, bytes.length, 0);
  }
}

void _requireWellFormedUtf16(String value, String field) {
  final units = value.codeUnits;
  for (var index = 0; index < units.length; index += 1) {
    final unit = units[index];
    if (unit >= 0xd800 && unit <= 0xdbff) {
      if (index + 1 >= units.length ||
          units[index + 1] < 0xdc00 ||
          units[index + 1] > 0xdfff) {
        throw FormatException('$field is not well-formed UTF-8 text');
      }
      index += 1;
    } else if (unit >= 0xdc00 && unit <= 0xdfff) {
      throw FormatException('$field is not well-formed UTF-8 text');
    }
  }
}

bool _sameRef(pb.ActivityRequestRef left, pb.ActivityRequestRef right) =>
    left.logicalId == right.logicalId &&
    left.operation == right.operation &&
    left.payloadFingerprint == right.payloadFingerprint &&
    left.createdUnixMs == right.createdUnixMs &&
    left.expiresUnixMs == right.expiresUnixMs;

void _requireTtl(int ttlMs) {
  if (ttlMs < 1 || ttlMs > controlV1ProfileFileMaxTtlMs) {
    throw RangeError.range(
      ttlMs,
      1,
      controlV1ProfileFileMaxTtlMs,
      'ttlMs',
    );
  }
}

void _requireQueryLimit(int maxQueries) {
  if (maxQueries < 1 || maxQueries > controlV1ProfileFileHardMaxQueries) {
    throw RangeError.range(
      maxQueries,
      1,
      controlV1ProfileFileHardMaxQueries,
      'maxQueries',
    );
  }
}

const int _maxInt64 = 9223372036854775807;
const int _maximumLeaseTokenBytes = 256;
const int _maximumProfileContentLeaseLifetimeMs = 30 * 60 * 1000;
const String _zeroNonce = '00000000000000000000000000000000';
final RegExp _noncePattern = RegExp(r'^[0-9a-f]{32}$');
final RegExp _logicalIdPattern = RegExp(
  r'^a1:211:([1-9][0-9]*):([1-9][0-9]*):([0-9a-f]{32})$',
);
final RegExp _fingerprintPattern = RegExp(r'^sha256:[0-9a-f]{64}$');
final RegExp _controlCharacters = RegExp(r'[\u0000-\u001f\u007f-\u009f]');
final RegExp _unsafeSourceNameCharacters = RegExp(r'''[\\/:*?"<>|]''');
