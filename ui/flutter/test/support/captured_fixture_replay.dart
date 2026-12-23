import 'dart:convert';
import 'dart:io';
import 'dart:typed_data';

import 'package:crypto/crypto.dart';
import 'package:netpilot/bridge/gen/netpilot/v1/control.pb.dart' as pb;
import 'package:netpilot/bridge/gen/netpilot/v1/schema_metadata.dart';

// Reviewed historical chain: ccf9 -> 4d5b profile settings -> d52e status
// counts -> P11 3080 diagnostics -> 6157 8c15 recovery proofs. P11 preserves
// every existing field descriptor and enum. Inside the allowed-body closure (166 messages,
// 20 enums after excluding old settings previews), RuntimeTargetEvent gains
// string fields 58/59/60 and ordinary metadata gains string fields 10/11/12.
// These optional diagnostic facts stay empty/unknown in the old captures;
// current rules/profile metadata never backfill them. The exact descriptor,
// operation closure and all 14 families/225 pairs were machine reviewed in
// tmp/p12-main6147-ordinary-system-trust-20261019/fixture-replay-review-3080.
// The 3080 -> 8c15 review adds only two optional default strings:
// RuntimeNetworkContextSnapshot.stable_underlay_sha256(9) and
// EnhancementGrantRuleBinding.rule_provider_semantic_sha256(10). Removing
// exactly these two field descriptors recovers the complete pinned 3080 bytes;
// all old fields, types, enums and options remain identical. All 14 families /
// 225 pairs still decode identically with the original, prior and current
// descriptors. Missing proofs stay empty: replay cannot prove a current
// underlay, provider semantics or eligibility to restore health/authorization.
// The 8c15 -> acec receipt-only addition preserves every old descriptor.
// Only an optional request flag, response receipt and its two-field message
// are added; stripping these descriptors and the flag's synthetic oneof
// reproduces exact 8c15 bytes. Captured OP117 omits the flag and retains its
// complete legacy RuntimeConfig response; it is never treated as a new receipt.
// Old settings previews stay blocked. Raw PB/JSON/provenance remain historical
// producer bytes; deriving only this outer test-transport header does not
// establish current Core execution, authority or network/effect acceptance.
// The acec -> 5adc change adds RuleDraftMetadata and only OP221's explicit
// all_profiles_metadata query plus metadata response. Exact descriptor stripping
// recovers all acec bytes; the 14 pinned families' allowed body closure excludes
// OP221 and decodes unchanged with both readers. The machine proof is
// scripts/tests/test_draft_metadata_descriptor_compatibility.py. No raw capture,
// provenance, scope or body changes; this still proves no current execution.
// The next hop from
// sha256:5adc43c712acef43c49f40aafd9265576b6b3fb1da39098a4113f4b8b1fb20fa
// adds RuntimeTargetAddressFilter and its four optional fields on the two
// evidence/cache read pairs. Stripping those additions restores the exact
// previous descriptor. The pinned bodies omit address and selected_address;
// their captured bytes remain historical, and replay proves no lookup result.
// The 66d6 -> ed03 hop adds only optional profile_introduction_sha256 field 6
// and its synthetic oneof to UiPreferences and UpdateUiPreferencesRequest.
// Removing those additions recovers the frozen 8239 descriptor byte for byte.
// All 225 pinned pairs retain their original bytes and decoded bodies. The
// allowed operations do not include UI preferences or establish guide state.
// The ed03 -> 75b9 review adds OP228 and its new descriptors plus
// ProfileSubscriptionMetadata.source_id (6). Stripping just those additions
// recovers the exact 8250 descriptor. The unchanged replay allowlist excludes
// OP228, and historical OP134 responses carry no subscription source identity.
// Replay never supplies that identity or establishes background-check consent.
// Wave V2-1 adds OP166, selector projections and UDP diagnostic fields.
// The descriptor compatibility suite recovers the exact previous descriptor
// and compares decoded bodies for every pinned pair. The allowlist excludes OP166.
// Wave V3-1 adds OP167 and QUIC fields. The same pinned pairs retain their
// decoded bodies, and no historical replay can invoke OP167.
const capturedFixtureFingerprint =
    'sha256:ccf9eb9e94212d571dabc615f59f701bb143c59f073ffca820f4e6f87f2e5a46';
// 3677 to d71f adds OP123 batch and display-only route evidence. Stripping
// these fields, message and enum recovers the previous descriptor exactly.
// c938 to f9c3 adds only the direct address-family explanation.
// ca80 to 224c adds only RuntimeSelectionDetail.TCP_CONNECT_RACE (29).
// 224c to cff2 adds only Android host VPN continuity diagnostics.
// No captured request, response or operation closure is rewritten.
const _targetFingerprint =
    'sha256:cff21ae04dc8a11fcb8402e131eb69df189b895635ff34b6869da32096ac4e25';
const _root = 'android/app/src/test/resources';
const _bindings = <String, (String, Set<String>)>{
  'ordinary_datagram_six_current': (
    '5828398c849a710f15fa1a09e47e405e42afef87e457b717d78952e0d72fb266',
    {'readRuntimeTargetEvidence', 'clearRuntimeTargetEvidence'}
  ),
  'persistent_repair_core_current': (
    '561bbab9c8fb104c4de347f708d3d75111fa0738ab4089786bb0b78011631c9f',
    {
      'queryMutation',
      'readRuntimePersistentRepairs',
      'previewRuntimePersistentRepair',
      'applyRuntimePersistentRepair',
      'revokeRuntimePersistentRepair'
    }
  ),
  'persistent_repair_toggle_core_current': (
    '5aebc208a95e6eacd470c881a930ff545341be64353588129e25cfe14e8321bc',
    {
      'queryMutation',
      'readRuntimePersistentRepairs',
      'previewRuntimePersistentRepair',
      'applyRuntimePersistentRepair',
      'revokeRuntimePersistentRepair',
      'setRuntimePersistentRepairEnabled'
    }
  ),
  'profile_repair_input_core_current': (
    '1fd7b451756c74c5ec8ab9d3e763c57e08c416f2c4f2d20b811cfbe79cafc21c',
    {
      'queryMutation',
      'getProfileLifecycle',
      'getProfileRevision',
      'previewProfileUpdate',
      'applyProfileUpdate',
      'readProfileRepairInputs',
      'deleteProfileRepairInput'
    }
  ),
  'runtime_transfer_core_current': (
    '666b732ab09982f1dd5c1ff0ba0c5f809760a4d77da6c2c2001e2914840dd0b4',
    {'reportRuntimeObservations'}
  ),
  'scoped_automatic_transfer_core_current': (
    '0db10c6e60327908018a591891706acbfca67eac9c1d7ad8e477f26528284f52',
    {'readRuntimeEnhancementTargetCache'}
  ),
  'scoped_persistent_core_current': (
    '6aaab6a232590d4c84dc7d273c29ff6477b615a9eb2a6f967ef1e24f4c423b5d',
    {
      'readRuntimePersistentRepairs',
      'previewRuntimePersistentRepair',
      'applyRuntimePersistentRepair',
      'revokeRuntimePersistentRepair'
    }
  ),
  'scoped_profile_repair_inputs_core_current': (
    'bc99233ce3f79d82ce01f9f0b28619e0c157bb5dbe99fa0fb239ab5c1793938a',
    {
      'queryMutation',
      'getProfileLifecycle',
      'getProfileRevision',
      'previewProfileUpdate',
      'applyProfileUpdate',
      'readProfileRepairInputs',
      'deleteProfileRepairInput'
    }
  ),
  'scoped_target_transfer_core_current': (
    'b5232fa2003d6dbfd7c5157c60f53c197df9a2d7130a8457853ffb5de93d6fdc',
    {'readRuntimeEnhancementTargetCache'}
  ),
  'scoped_temporary_native_core_current': (
    'bc27b1bd55eca6bb3923320673108d437aa65837e6e94ce104d1f31e153f547b',
    {
      'readRuntimeTemporaryTargetRoute',
      'previewRuntimeTemporaryTargetRoute',
      'applyRuntimeTemporaryTargetRoute',
      'revokeRuntimeTemporaryTargetRoute',
      'previewEnhancementGrant',
      'confirmEnhancementGrant'
    }
  ),
  'scoped_temporary_target_core_current': (
    '520a0713ab419df4cab30400018a7e1a826db725669d41153890e174c1fe498b',
    {
      'queryMutation',
      'readRuntimeTemporaryTargetRoute',
      'previewRuntimeTemporaryTargetRoute',
      'applyRuntimeTemporaryTargetRoute',
      'revokeRuntimeTemporaryTargetRoute',
      'previewEnhancementGrant',
      'confirmEnhancementGrant'
    }
  ),
  'scoped_transfer_direction_stop_current': (
    '3aba1101762e895a42a972a4f1f4dd4f291ef7e88b3bd7df663d441a70574894',
    {'readRuntimeEnhancementTargetCache'}
  ),
  'scoped_transfer_page_final_current': (
    'e556ef85f2879e05d9ab8ac8d0add765e9b731e648d493dec4e48d7e79fe93a2',
    {
      'readRuntimeTargetEvidence',
      'readRuntimeEnhancementTargetCache',
      'clearRuntimeEnhancementTargetCache'
    }
  ),
  'scoped_transfer_repeated_review_current': (
    'cb5249ef168cff06db335e4d6396b2cbe15f9f84add6b872bd31b3414bd21a53',
    {
      'previewEnhancementGrant',
      'confirmEnhancementGrant',
      'readRuntimeEnhancementTargetCache'
    }
  ),
};

void _require(bool value, String message) {
  if (!value) throw StateError(message);
}

class CapturedFixturePair {
  CapturedFixturePair._(pb.RequestEnvelope request,
      pb.ResponseEnvelope response, this._requestBytes, this._responseBytes)
      : _request = (request.deepCopy()..freeze()),
        _response = (response.deepCopy()..freeze());
  final pb.RequestEnvelope _request;
  final pb.ResponseEnvelope _response;
  pb.RequestEnvelope get request => _request.deepCopy();
  pb.ResponseEnvelope get response => _response.deepCopy();
  final Uint8List _requestBytes, _responseBytes;
  Uint8List get requestBytes => Uint8List.fromList(_requestBytes);
  Uint8List get responseBytes => Uint8List.fromList(_responseBytes);

  // Explicit current test-stub transport, not a relabelled raw capture.
  (pb.RequestEnvelope, pb.ResponseEnvelope) currentTransport() {
    _require(netPilotSchemaFingerprint == _targetFingerprint,
        'historical descriptor compatibility review expired');
    _require(!request.execute.hasPreviewProfileUpdate(),
        'old profile preview lacks current settings; historical body only');
    _require(
        response.hasExecute(), 'captured errors remain raw negative controls');
    final q = request.deepCopy()..schemaFingerprint = _targetFingerprint;
    final r = response.deepCopy()..schemaFingerprint = _targetFingerprint;
    _require(
        (q.deepCopy()..schemaFingerprint = capturedFixtureFingerprint) ==
                request &&
            (r.deepCopy()..schemaFingerprint = capturedFixtureFingerprint) ==
                response,
        'transport derivation changed more than the outer fingerprint');
    _require(
        base64Encode(q.execute.writeToBuffer()) ==
                base64Encode(request.execute.writeToBuffer()) &&
            base64Encode(r.execute.writeToBuffer()) ==
                base64Encode(response.execute.writeToBuffer()),
        'historical ExecuteBody changed');
    return (q, r);
  }
}

CapturedFixturePair loadCapturedFixture(String family, String stem) {
  _require(netPilotSchemaFingerprint == _targetFingerprint,
      'historical descriptor compatibility review expired');
  final binding = _bindings[family];
  _require(binding != null, 'unreviewed captured fixture family');
  _require(
      stem.isNotEmpty &&
          stem.length <= 256 &&
          stem.split('/').every((p) =>
              p != '.' &&
              p != '..' &&
              RegExp(r'^[A-Za-z0-9._-]+$').hasMatch(p)),
      'captured fixture member is invalid');
  Uint8List read(String name) {
    final f = File('$_root/$family/$name');
    _require(
        f.lengthSync() <= 4 * 1024 * 1024, 'captured fixture exceeds limit');
    return f.readAsBytesSync();
  }

  final actualBinding = binding!;
  final provenance = read('provenance.json');
  _require(sha256.convert(provenance).toString() == actualBinding.$1,
      'captured provenance changed');
  final proof = jsonDecode(utf8.decode(provenance)) as Map<String, dynamic>;
  final declared = ['schema', 'schema_fingerprint']
      .where(proof.containsKey)
      .map((k) => proof[k])
      .toList();
  _require(
      declared.isNotEmpty &&
          declared.every((fp) => fp == capturedFixtureFingerprint),
      'captured provenance fingerprint changed');
  Uint8List member(String side) {
    final name = '$stem.$side.pb';
    final pins = (proof['files'] as List)
        .cast<Map<String, dynamic>>()
        .where((p) => p['name'] == name)
        .toList();
    _require(pins.length == 1, 'captured member has no unique provenance pin');
    final bytes = read(name);
    _require(
        pins.single['bytes'] == bytes.length &&
            pins.single['sha256'] == sha256.convert(bytes).toString(),
        'captured member bytes changed');
    return bytes;
  }

  final qb = member('request'), rb = member('response');
  final q = pb.RequestEnvelope.fromBuffer(qb),
      r = pb.ResponseEnvelope.fromBuffer(rb);
  _require(
      q.hasProtocolVersion() &&
          r.hasProtocolVersion() &&
          q.protocolVersion == 1 &&
          r.protocolVersion == 1 &&
          q.hasSchemaFingerprint() &&
          r.hasSchemaFingerprint() &&
          q.schemaFingerprint == capturedFixtureFingerprint &&
          r.schemaFingerprint == q.schemaFingerprint &&
          q.hasRequestId() &&
          q.requestId.isNotEmpty &&
          r.requestId == q.requestId &&
          r.hasCompletedUnixMs() &&
          r.completedUnixMs.toInt() > 0,
      'mixed or invalid captured envelope headers');
  _require(
      q.hasExecute() &&
          actualBinding.$2.contains(q.execute.whichOperation().name) &&
          (r.hasExecute() || r.hasError()) &&
          (!r.hasExecute() ||
              q.execute.whichOperation().name == r.execute.whichResult().name),
      'unreviewed captured operation/result');
  _require(
      q.hasTraceContext() == r.hasTraceContext() &&
          (!q.hasTraceContext() || q.traceContext == r.traceContext),
      'captured trace mismatch');
  return CapturedFixturePair._(q, r, qb, rb);
}

void verifyCapturedFixture(
    String family, String stem, pb.RequestEnvelope q, pb.ResponseEnvelope r) {
  final original = loadCapturedFixture(family, stem);
  _require(q == original.request && r == original.response,
      'parsed fixture does not match its captured members');
}
