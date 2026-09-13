import 'dart:convert';
import 'dart:io';
import 'package:crypto/crypto.dart';
import 'package:fixnum/fixnum.dart';
import 'gen/netpilot/v1/common.pb.dart' as common;
import 'gen/netpilot/v1/control.pb.dart' as pb;
import 'control_v1_daily_use.dart' show DailyUseExecute;
import 'control_v1_adapters.dart';
import 'control_v1_errors.dart';
import 'models.dart';
import 'target_evidence_models.dart';
import 'control_v1_transfer_continuation.dart';

pb.RuntimeTargetAddressFilter controlV1TargetAddress(
        TargetAddressFilterView address) =>
    pb.RuntimeTargetAddressFilter(
        kind: address.kind,
        value: address.value,
        port: address.port == 0 ? null : address.port);

TargetAddressFilterView controlV1TargetAddressView(
        pb.RuntimeTargetAddressFilter address) =>
    (kind: address.kind, value: address.value, port: address.port);

class ControlV1TargetEvidenceClient
    implements
        TargetEvidenceClientPort,
        TargetEvidenceAddressClientPort,
        PreparedTargetClearClientPort {
  ControlV1TargetEvidenceClient(this._execute,
      {NetPilotMutationHandle Function(String fingerprint)? prepareClearHandle})
      : _prepareClearHandle = prepareClearHandle;
  final DailyUseExecute _execute;
  final NetPilotMutationHandle Function(String fingerprint)?
      _prepareClearHandle;
  static final _hash = RegExp(r'^sha256:[0-9a-f]{64}$');
  static const _nativeRuleTypes = {
    'Domain',
    'DomainSuffix',
    'DomainKeyword',
    'DomainRegex',
    'DomainWildcard',
    'GeoSite',
    'GeoIP',
    'SrcGeoIP',
    'IPASN',
    'SrcIPASN',
    'IPCIDR',
    'SrcIPCIDR',
    'IPSuffix',
    'SrcIPSuffix',
    'SrcPort',
    'DstPort',
    'InPort',
    'DSCP',
    'InUser',
    'InName',
    'InType',
    'ProcessName',
    'ProcessPath',
    'ProcessNameRegex',
    'ProcessPathRegex',
    'ProcessNameWildcard',
    'ProcessPathWildcard',
    'RematchName',
    'RuleSet',
    'Network',
    'Uid',
    'SubRules',
    'Match',
    'AND',
    'OR',
    'NOT',
    'Unknown',
  };
  // Fixed display-label alphabet, independent of each platform's Unicode
  // version. Core omits unsupported names while preserving the observation.
  static final _sourceLabel =
      RegExp(r'^[A-Za-z0-9 ._\u3400-\u4dbf\u4e00-\u9fff-]+$');
  // Go strings.TrimSpace uses Unicode White_Space. Dart's trim additionally
  // strips U+FEFF, which is not whitespace in the producer's label contract.
  static final _historyEdgeSpace = RegExp(
      r'^[\u0009-\u000d\u0020\u0085\u00a0\u1680\u2000-\u200a\u2028\u2029\u202f\u205f\u3000]|[\u0009-\u000d\u0020\u0085\u00a0\u1680\u2000-\u200a\u2028\u2029\u202f\u205f\u3000]$');
  static bool _safeHistoricalName(String value, int bytes) =>
      value.isNotEmpty &&
      !_historyEdgeSpace.hasMatch(value) &&
      utf8.encode(value).length <= bytes &&
      value != '.' &&
      value != '..' &&
      !RegExp(r'[\x00-\x1f\x7f-\x9f:/\\@?#%&=]').hasMatch(value);
  static bool _safeFileLabel(String value) =>
      _safeHistoricalName(value, 128) &&
      _sourceLabel.hasMatch(value) &&
      !['token', 'secret', 'password', 'apikey']
          .any(value.toLowerCase().contains);
  static const _statuses = {
    'uninitialized',
    'disabled',
    'stale_configuration',
    'retained',
    'current',
    'network_changed',
    'native_observation'
  };
  void _check(bool valid, String field) {
    if (!valid) {
      throw NetPilotControlV1Exception.withFieldViolations(
          'Target evidence response or identity is invalid',
          code: common.ErrorCode.ERROR_CODE_FAILED_PRECONDITION,
          origin: common.ErrorOrigin.ERROR_ORIGIN_TRANSPORT,
          fieldViolations: {
            field: 'Refresh the target evidence before continuing'
          });
    }
  }

  pb.RuntimeTargetIdentity _identity(TargetIdentityView value) {
    _check(
        {'domain', 'ipv4', 'ipv6'}.contains(value.kind) &&
            value.value.isNotEmpty &&
            value.value.length <= 253 &&
            value.port > 0 &&
            value.port <= 65535 &&
            {'tcp', 'udp'}.contains(value.protocol) &&
            {'any', 'ipv4', 'ipv6'}.contains(value.family),
        'target.identity');
    return pb.RuntimeTargetIdentity(
        kind: value.kind,
        value: value.value,
        port: value.port,
        protocol: value.protocol,
        family: value.family);
  }

  TargetIdentityView _target(pb.RuntimeTargetIdentity value) {
    final result = TargetIdentityView(
        kind: value.kind,
        value: value.value,
        port: value.port,
        protocol: value.protocol,
        family: value.family);
    _identity(result);
    return result;
  }

  @override
  Future<TargetEvidencePageView> listTargets(String profileId,
          {int pageSize = 8, CoreStateVersionView? minimumStateVersion}) =>
      _first(profileId, null, pageSize, minimumStateVersion);
  @override
  Future<TargetEvidencePageView> listAddress(
          String profileId, TargetAddressFilterView address,
          {CoreStateVersionView? minimumStateVersion}) =>
      _first(profileId, null, 8, minimumStateVersion, address: address);
  @override
  Future<TargetEvidencePageView> targetDetails(
          String profileId, TargetIdentityView target,
          {int pageSize = 2, CoreStateVersionView? minimumStateVersion}) =>
      _first(profileId, target, pageSize, minimumStateVersion);
  Future<TargetEvidencePageView> _first(String profileId,
      TargetIdentityView? target, int size, CoreStateVersionView? minimum,
      {TargetAddressFilterView? address}) async {
    _check(profileId.isNotEmpty && size > 0 && size <= (target == null ? 8 : 2),
        'target.first_page');
    _check(
        address == null || target == null && validTargetAddressFilter(address),
        'target.address_filter');
    final page = await _read(pb.ReadRuntimeTargetEvidenceRequest(
        firstPage: pb.RuntimeTargetEvidenceFirstPage(
            profileId: profileId,
            target: target == null ? null : _identity(target),
            address: address == null ? null : controlV1TargetAddress(address),
            pageSize: size,
            minimumStateVersion: minimum == null
                ? null
                : common.StateVersion(
                    lineage: minimum.lineage,
                    generation: Int64(minimum.generation)))));
    _check(
        page.profileId == profileId &&
            page.selectedTarget == target &&
            page.selectedAddress == address &&
            page.offset == 0 &&
            page.items.length <= size &&
            (minimum == null || page.sourceStateVersion.covers(minimum)),
        'target.first_page');
    return page;
  }

  @override
  Future<TargetEvidencePageView> nextPage(
      TargetEvidencePageView previousPage) async {
    _check(!previousPage.complete && previousPage.nextPageToken.isNotEmpty,
        'target.page_token');
    final page = await _read(pb.ReadRuntimeTargetEvidenceRequest(
        pageToken: previousPage.nextPageToken));
    _check(
        page.snapshotId == previousPage.snapshotId &&
            page.snapshotUnixMs == previousPage.snapshotUnixMs &&
            page.sourceStateVersion == previousPage.sourceStateVersion &&
            page.configurationRevision == previousPage.configurationRevision &&
            page.profileId == previousPage.profileId &&
            page.selectedTarget == previousPage.selectedTarget &&
            page.selectedAddress == previousPage.selectedAddress &&
            page.transferControl == previousPage.transferControl &&
            page.scope?.identitySha256 == previousPage.scope?.identitySha256 &&
            page.scope?.epoch == previousPage.scope?.epoch &&
            page.scopeStatus == previousPage.scopeStatus &&
            page.observationOnly == previousPage.observationOnly &&
            page.currentNetworkVerified ==
                previousPage.currentNetworkVerified &&
            page.totalRetainedItems == previousPage.totalRetainedItems &&
            page.offset == previousPage.offset + previousPage.items.length,
        'target.frozen_page');
    return page;
  }

  Future<TargetEvidencePageView> _read(
      pb.ReadRuntimeTargetEvidenceRequest request) async {
    final raw = (await _execute(
            common.Operation.OPERATION_READ_RUNTIME_TARGET_EVIDENCE,
            pb.ExecuteRequest(readRuntimeTargetEvidence: request),
            pb.ExecuteResponse_Result.readRuntimeTargetEvidence))
        .readRuntimeTargetEvidence;
    _check(
        raw.hasSourceStateVersion() &&
            _hash.hasMatch(raw.configurationRevision) &&
            raw.profileId.isNotEmpty &&
            _statuses.contains(raw.scopeStatus) &&
            (raw.observationOnly
                ? !raw.hasScope() &&
                    raw.scopeStatus == 'native_observation' &&
                    !raw.currentNetworkVerified
                : raw.currentNetworkVerified ==
                    (raw.scopeStatus == 'current')) &&
            raw.snapshotId.startsWith('rts1_') &&
            raw.snapshotUnixMs > Int64.ZERO &&
            raw.offset >= 0 &&
            raw.totalRetainedItems <= 4096 &&
            raw.items.length <= (raw.hasSelectedTarget() ? 2 : 8) &&
            raw.offset + raw.items.length <= raw.totalRetainedItems &&
            raw.complete == raw.nextPageToken.isEmpty &&
            raw.complete ==
                (raw.offset + raw.items.length == raw.totalRetainedItems) &&
            (raw.complete || raw.items.isNotEmpty) &&
            raw.hasRetention() &&
            raw.retention.retainedScopeOnly,
        'target.page');
    final scope = raw.hasScope() ? _scope(raw.scope) : null;
    _check(scope == null || scope.profileId == raw.profileId, 'target.scope');
    final selected =
        raw.hasSelectedTarget() ? _target(raw.selectedTarget) : null;
    final address = raw.hasSelectedAddress()
        ? controlV1TargetAddressView(raw.selectedAddress)
        : null;
    _check(
        address == null ||
            selected == null && validTargetAddressFilter(address),
        'target.address_filter');
    _check(
        (!raw.hasTransferControl() || selected != null) &&
            (selected?.protocol != 'udp' ||
                raw.hasTransferControl() ||
                raw.observationOnly &&
                    raw.scopeStatus == 'native_observation') &&
            (!raw.hasTransferControl() ||
                selected != null &&
                    {'tcp', 'udp'}.contains(selected.protocol) &&
                    raw.transferControl.hasPaused()),
        'target.transfer_control');
    final transferControl = raw.hasTransferControl()
        ? TargetTransferControlView(
            revision: raw.transferControl.revision,
            paused: raw.transferControl.paused)
        : null;
    final items = raw.items.map((item) {
      if (item.observationOnly) {
        _check(
            item.hasTarget() &&
                item.target.hasTarget() &&
                item.target.epoch == Int64.ZERO &&
                item.target.issuedAtUnixMs == Int64.ZERO &&
                item.target.lastUsedUnixMs == Int64.ZERO &&
                item.target.retainedRecordCount == 0 &&
                item.target.retainedEventCount > 0 &&
                !item.target.hasRecentResult() &&
                !item.hasTransfer() &&
                _hash.hasMatch(item.observationSourceSha256) &&
                (selected == null ? !item.hasDetail() : item.hasDetail()),
            'target.ordinary.item');
        final identity = _target(item.target.target);
        _check(selected == null || identity == selected,
            'target.ordinary.identity');
        _check(address == null || targetMatchesAddress(identity, address),
            'target.address_item');
        final detail = item.hasDetail()
            ? _ordinaryDetail(
                item.detail, raw.profileId, identity, raw.snapshotUnixMs)
            : null;
        return TargetEvidenceItemView(
            target: TargetSummaryView(
                target: identity,
                epoch: 0,
                issuedAtUnixMs: 0,
                lastUsedUnixMs: 0,
                retainedRecordCount: 0,
                retainedEventCount: item.target.retainedEventCount,
                observationOnly: true),
            ordinaryEvent: detail,
            observationOnly: true,
            observationSourceSha256: item.observationSourceSha256);
      }
      _check(
          item.hasTarget() &&
              !raw.observationOnly &&
              item.observationSourceSha256.isEmpty &&
              item.target.epoch > Int64.ZERO &&
              (selected == null
                  ? !item.hasDetail() && !item.hasTransfer()
                  : item.hasDetail() != item.hasTransfer()),
          'target.item');
      final summary = _summary(item.target, raw.snapshotUnixMs);
      _check(selected == null || summary.target == selected,
          'target.item.identity');
      _check(address == null || targetMatchesAddress(summary.target, address),
          'target.address_item');
      return TargetEvidenceItemView(
          target: summary,
          detail: item.hasDetail() ? _detail(item.detail) : null,
          transfer: item.hasTransfer()
              ? _transfer(item.transfer, summary.target)
              : null);
    }).toList(growable: false);
    return TargetEvidencePageView(
        profileId: raw.profileId,
        sourceStateVersion: controlV1StateVersionView(raw.sourceStateVersion),
        configurationRevision: raw.configurationRevision,
        scope: scope,
        scopeStatus: raw.scopeStatus,
        currentNetworkVerified: raw.currentNetworkVerified,
        retention: _retention(raw.retention),
        selectedTarget: selected,
        selectedAddress: address,
        transferControl: transferControl,
        targetFound: raw.targetFound,
        items: items,
        snapshotId: raw.snapshotId,
        snapshotUnixMs: raw.snapshotUnixMs.toInt(),
        offset: raw.offset,
        totalRetainedItems: raw.totalRetainedItems,
        nextPageToken: raw.nextPageToken,
        complete: raw.complete,
        observationOnly: raw.observationOnly);
  }

  TargetTransferEvidenceView _transfer(
      pb.RuntimeTargetTransferEvidence v, TargetIdentityView target) {
    int time(Int64 value) {
      _check(value > Int64.ZERO && value <= Int64(9007199254740991),
          'target.transfer.time');
      return value.toInt();
    }

    TargetTransferPathView path(pb.RuntimeTargetPath p) {
      _check(
          {'direct', 'proxy_group', 'node'}.contains(p.type) &&
              (p.type == 'direct'
                  ? p.name.isEmpty
                  : p.name.isNotEmpty && p.name.length <= 1024) &&
              p.graphGeneration != Int64.ZERO,
          'target.transfer.path');
      return TargetTransferPathView(
          p.type, p.name, p.graphGeneration.toStringUnsigned());
    }

    _check(
        target.protocol == 'tcp' &&
            _hash.hasMatch(v.ruleFingerprint) &&
            v.ruleSpace.isNotEmpty &&
            v.ruleSpace.length <= 1024 &&
            v.hasOriginalPath() &&
            {
              'collecting',
              'trial_stopped',
              'incomparable',
              'comparison_ready',
              'preference_retired',
              'expired'
            }.contains(v.state) &&
            v.paths.isNotEmpty &&
            v.paths.length <= 8,
        'target.transfer');
    final created = time(v.createdAtUnixMs), until = time(v.validUntilUnixMs);
    _check(until > created && until - created <= 300000,
        'target.transfer.lifetime');
    TargetTransferPathSummaryView summary(
        pb.RuntimeTargetTransferPathSummary p) {
      _check(
          p.hasPath() &&
              p.sampleCount > 0 &&
              p.sampleCount <= 3 &&
              p.trialSampleCount <= p.sampleCount &&
              p.lowerBytesPerSecond > Int64.ZERO &&
              p.upperBytesPerSecond >= p.lowerBytesPerSecond &&
              p.upperBytesPerSecond <= Int64(1 << 50) &&
              (p.consistentIdentity
                  ? p.adapterChain.isNotEmpty &&
                      p.adapterChain.length <= 8 &&
                      p.adapterChain
                          .every((n) => n.isNotEmpty && n.length <= 1024)
                  : p.adapterChain.isEmpty &&
                      p.requestedAddress.isEmpty &&
                      !p.destinationIsFakeIp) &&
              p.requestedAddress.length <= 45,
          'target.transfer.samples');
      final first = time(p.firstObservedUnixMs),
          last = time(p.lastObservedUnixMs);
      final minDuration = time(p.minSampleDurationMs),
          maxDuration = time(p.maxSampleDurationMs);
      _check(minDuration >= 3000 && maxDuration >= minDuration,
          'target.transfer.sample_duration');
      _check(first <= last && last < until, 'target.transfer.sample_time');
      return TargetTransferPathSummaryView(
          path: path(p.path),
          sampleCount: p.sampleCount,
          trialSampleCount: p.trialSampleCount,
          lowerBytesPerSecond: p.lowerBytesPerSecond.toInt(),
          upperBytesPerSecond: p.upperBytesPerSecond.toInt(),
          firstObservedUnixMs: first,
          lastObservedUnixMs: last,
          minSampleDurationMs: minDuration,
          maxSampleDurationMs: maxDuration,
          consistentIdentity: p.consistentIdentity,
          adapterChain: p.adapterChain,
          requestedAddress: p.requestedAddress,
          destinationIsFakeIp: p.destinationIsFakeIp);
    }

    final paths = v.paths.map(summary).toList(growable: false);
    final reviews = v.reviewPaths.map(summary).toList(growable: false);
    _check(
        reviews.length <= 2 &&
            reviews.map((p) => p.path).toSet().length == reviews.length,
        'target.transfer.review_bound');
    _check(paths.map((p) => p.path).toSet().length == paths.length,
        'target.transfer.duplicate_path');
    TargetTransferTrialView? trial;
    if (v.hasTrial()) {
      final t = v.trial;
      _check(
          t.hasBaseline() &&
              t.hasCandidate() &&
              _hash.hasMatch(t.identitySha256) &&
              t.maxNewConnections > 0 &&
              t.maxNewConnections <= 8,
          'target.transfer.trial');
      trial = TargetTransferTrialView(
          baseline: path(t.baseline),
          candidate: path(t.candidate),
          identitySha256: t.identitySha256,
          issuedAtUnixMs: time(t.issuedAtUnixMs),
          validUntilUnixMs: time(t.validUntilUnixMs),
          maxNewConnections: t.maxNewConnections);
      _check(
          trial.baseline != trial.candidate &&
              trial.issuedAtUnixMs >= created &&
              trial.validUntilUnixMs > trial.issuedAtUnixMs &&
              trial.validUntilUnixMs <= until,
          'target.transfer.trial_lifetime');
    }
    if (reviews.isNotEmpty) {
      _check(
          trial != null &&
              {
                'comparison_ready',
                'preference_retired',
                'incomparable',
                'expired'
              }.contains(v.state),
          'target.transfer.review_state');
      final baseline = paths.where((p) => p.path == trial!.baseline).toList();
      final candidate = paths.where((p) => p.path == trial!.candidate).toList();
      _check(
          baseline.length == 1 &&
              candidate.length == 1 &&
              baseline.single.sampleCount == 3 &&
              baseline.single.trialSampleCount == 0 &&
              candidate.single.trialSampleCount == 3 &&
              baseline.single.consistentIdentity &&
              candidate.single.consistentIdentity &&
              candidate.single.lowerBytesPerSecond >
                  baseline.single.upperBytesPerSecond,
          'target.transfer.review_cohort');
      for (final r in reviews) {
        final original = paths.where((p) => p.path == r.path).toList();
        _check(
            original.length == 1 &&
                r.consistentIdentity &&
                r.trialSampleCount == 0 &&
                r.firstObservedUnixMs >
                    paths
                        .map((p) => p.lastObservedUnixMs)
                        .reduce((a, b) => a > b ? a : b) &&
                jsonEncode(r.adapterChain) ==
                    jsonEncode(original.single.adapterChain) &&
                r.requestedAddress == original.single.requestedAddress &&
                r.destinationIsFakeIp == original.single.destinationIsFakeIp &&
                (r.path == trial!.candidate &&
                        r.upperBytesPerSecond <=
                            baseline.single.upperBytesPerSecond ||
                    r.path == trial.baseline &&
                        r.lowerBytesPerSecond >=
                            candidate.single.lowerBytesPerSecond),
            'target.transfer.review_samples');
      }
    }
    _check(
        v.state != 'trial_stopped' ||
            trial != null &&
                reviews.isEmpty &&
                !v.hasReviewContinuation() &&
                paths.any((p) =>
                    p.path == trial!.baseline &&
                    p.sampleCount == 3 &&
                    p.trialSampleCount == 0) &&
                !paths.any((p) =>
                    p.path == trial!.candidate && p.trialSampleCount == 3),
        'target.transfer.trial_stop');
    _check(
        v.state != 'preference_retired' ||
            reviews.any((p) => p.sampleCount == 3),
        'target.transfer.retirement');
    _check(
        v.state != 'comparison_ready' ||
            reviews.every((p) => p.sampleCount < 3),
        'target.transfer.active_review');
    if (v.state == 'comparison_ready') {
      _check(
          trial != null &&
              {'same', 'changed', 'unobserved'}
                  .contains(v.requestedDestinationRelation) &&
              (target.kind == 'domain' ||
                  v.requestedDestinationRelation == 'same') &&
              paths.any((p) =>
                  p.path == trial!.baseline &&
                  p.consistentIdentity &&
                  p.sampleCount == 3 &&
                  p.trialSampleCount == 0) &&
              paths.any((p) =>
                  p.path == trial!.candidate &&
                  p.consistentIdentity &&
                  p.trialSampleCount == 3),
          'target.transfer.comparison');
    } else {
      _check(
          v.requestedDestinationRelation.isEmpty, 'target.transfer.relation');
    }
    _check(
        paths.every((p) =>
            p.trialSampleCount == 0 ||
            trial != null && p.path == trial.candidate),
        'target.transfer.trial_samples');
    return TargetTransferEvidenceView(
        ruleFingerprint: v.ruleFingerprint,
        ruleSpace: v.ruleSpace,
        ruleIndex: v.ruleIndex,
        originalPath: path(v.originalPath),
        createdAtUnixMs: created,
        validUntilUnixMs: until,
        state: v.state,
        requestedDestinationRelation: v.requestedDestinationRelation,
        paths: paths,
        reviewPaths: reviews,
        reviewContinuation: v.hasReviewContinuation()
            ? decodeTransferContinuation(v.reviewContinuation,
                check: _check,
                time: time,
                summary: summary,
                paths: paths,
                reviews: reviews,
                trial: trial,
                state: v.state,
                targetKind: target.kind,
                created: created,
                until: until)
            : null,
        trial: trial);
  }

  pb.ClearRuntimeTargetEvidenceRequest _command(TargetClearCommandView value) {
    if (value.observationOnly) {
      _check(
          value.profileId.isNotEmpty &&
              _hash.hasMatch(value.configurationRevision) &&
              _hash.hasMatch(value.observationSourceSha256) &&
              value.expectedStateVersion != null &&
              value.scopeIdentitySha256.isEmpty &&
              value.scopeEpoch == 0 &&
              value.targetEpoch == 0,
          'target.clear_ordinary_cas');
      final version = value.expectedStateVersion!;
      return pb.ClearRuntimeTargetEvidenceRequest(
          profileId: value.profileId,
          expectedConfigurationRevision: value.configurationRevision,
          observationOnly: true,
          expectedObservationSourceSha256: value.observationSourceSha256,
          expectedStateVersion: common.StateVersion(
              lineage: version.lineage, generation: Int64(version.generation)),
          target: _identity(value.target));
    }
    _check(
        value.profileId.isNotEmpty &&
            _hash.hasMatch(value.configurationRevision) &&
            _hash.hasMatch(value.scopeIdentitySha256) &&
            value.scopeEpoch > 0 &&
            value.targetEpoch > 0 &&
            value.observationSourceSha256.isEmpty &&
            value.expectedStateVersion == null,
        'target.clear_cas');
    return pb.ClearRuntimeTargetEvidenceRequest(
        profileId: value.profileId,
        expectedConfigurationRevision: value.configurationRevision,
        expectedScopeIdentitySha256: value.scopeIdentitySha256,
        expectedScopeEpoch: Int64(value.scopeEpoch),
        target: _identity(value.target),
        expectedTargetEpoch: Int64(value.targetEpoch));
  }

  String _fingerprint(TargetClearCommandView c) =>
      'sha256:${sha256.convert(utf8.encode(jsonEncode({
            'expected_configuration_revision': c.configurationRevision,
            if (c.observationOnly) ...{
              'expected_observation_source_sha256': c.observationSourceSha256,
              'expected_state_version': {
                'generation': c.expectedStateVersion!.generation,
                'lineage': c.expectedStateVersion!.lineage
              },
              'observation_only': true,
            } else ...{
              'expected_scope_epoch': c.scopeEpoch,
              'expected_scope_identity_sha256': c.scopeIdentitySha256,
              'expected_target_epoch': c.targetEpoch,
            },
            'profile_id': c.profileId,
            'target': {
              'family': c.target.family,
              'kind': c.target.kind,
              'port': c.target.port,
              'protocol': c.target.protocol,
              'value': c.target.value
            }
          })))}';
  void _handle(TargetClearCommandView command, NetPilotMutationHandle handle) {
    _command(command);
    _check(
        handle.operation ==
                common.Operation.OPERATION_CLEAR_RUNTIME_TARGET_EVIDENCE &&
            handle.payloadFingerprint == _fingerprint(command),
        'target.clear_handle');
  }

  TargetClearResultView _result(
      TargetClearCommandView c, pb.RuntimeTargetClearResult r) {
    if (c.observationOnly) {
      _check(
          r.observationOnly &&
              r.configurationRevision == c.configurationRevision &&
              r.scopeIdentitySha256.isEmpty &&
              r.scopeEpoch == Int64.ZERO &&
              r.previousTargetEpoch == Int64.ZERO &&
              r.targetEpoch == Int64.ZERO &&
              !r.appliesToNewConnections &&
              r.hasTarget() &&
              _target(r.target) == c.target &&
              _hash.hasMatch(r.observationSourceSha256),
          'target.clear_ordinary_result');
      return TargetClearResultView(
          configurationRevision: r.configurationRevision,
          scopeIdentitySha256: '',
          scopeEpoch: 0,
          target: c.target,
          previousTargetEpoch: 0,
          targetEpoch: 0,
          appliesToNewConnections: false,
          observationOnly: true,
          observationSourceSha256: r.observationSourceSha256);
    }
    _check(
        !r.observationOnly &&
            r.observationSourceSha256.isEmpty &&
            r.configurationRevision == c.configurationRevision &&
            r.scopeIdentitySha256 == c.scopeIdentitySha256 &&
            r.scopeEpoch.toInt() == c.scopeEpoch &&
            r.hasTarget() &&
            _target(r.target) == c.target &&
            r.previousTargetEpoch.toInt() == c.targetEpoch &&
            r.targetEpoch > r.previousTargetEpoch &&
            r.appliesToNewConnections,
        'target.clear_result');
    return TargetClearResultView(
        configurationRevision: r.configurationRevision,
        scopeIdentitySha256: r.scopeIdentitySha256,
        scopeEpoch: r.scopeEpoch.toInt(),
        target: _target(r.target),
        previousTargetEpoch: r.previousTargetEpoch.toInt(),
        targetEpoch: r.targetEpoch.toInt(),
        appliesToNewConnections: r.appliesToNewConnections);
  }

  @override
  NetPilotMutationHandle prepareClear(TargetClearCommandView command) {
    _command(command);
    final factory = _prepareClearHandle;
    if (factory == null) {
      throw const NetPilotControlV1Exception(
          'durable target clear preparation is unavailable');
    }
    final handle = factory(_fingerprint(command));
    _handle(command, handle);
    return handle;
  }

  @override
  Future<TargetClearCommitView> sendPreparedClear(
      TargetClearCommandView command, NetPilotMutationHandle handle,
      {required Future<void> Function(
              TargetClearCommandView, NetPilotMutationHandle)
          persistBeforeSend}) async {
    _handle(command, handle);
    await persistBeforeSend(command, handle);
    return clearTarget(command, resumeHandle: handle);
  }

  @override
  Future<TargetClearCommitView> clearTarget(TargetClearCommandView command,
      {NetPilotMutationHandle? resumeHandle}) async {
    if (resumeHandle != null) _handle(command, resumeHandle);
    final raw = (await _execute(
            common.Operation.OPERATION_CLEAR_RUNTIME_TARGET_EVIDENCE,
            pb.ExecuteRequest(clearRuntimeTargetEvidence: _command(command)),
            pb.ExecuteResponse_Result.clearRuntimeTargetEvidence,
            mutation: true,
            resumeHandle: resumeHandle, validateMutationResult: (response) {
      final clear = response.clearRuntimeTargetEvidence;
      _check(clear.profileId == command.profileId && clear.hasResult(),
          'target.clear_profile');
      _result(command, clear.result);
    }))
        .clearRuntimeTargetEvidence;
    _check(
        raw.profileId == command.profileId &&
            raw.hasMutation() &&
            raw.mutation.hasRef() &&
            raw.hasResult() &&
            raw.mutation.state ==
                common.MutationState.MUTATION_STATE_COMMITTED &&
            raw.mutation.hasStateVersion() &&
            raw.mutation.terminalUnixMs > Int64.ZERO &&
            (!command.observationOnly ||
                controlV1StateVersionView(raw.mutation.stateVersion)
                    .covers(command.expectedStateVersion!)) &&
            (resumeHandle == null ||
                raw.mutation.ref == resumeHandle.toProto()),
        'target.clear_receipt');
    final handle = NetPilotMutationHandle(raw.mutation.ref);
    _handle(command, handle);
    return TargetClearCommitView(
        commit: RuntimeMutationCommit(
            profileId: raw.profileId,
            handle: handle,
            stateVersion: controlV1StateVersionView(raw.mutation.stateVersion)),
        result: _result(command, raw.result));
  }

  @override
  Future<TargetClearStatusView> queryClear(
      TargetClearCommandView command, NetPilotMutationHandle handle) async {
    _handle(command, handle);
    final raw = (await _execute(
            common.Operation.OPERATION_QUERY_MUTATION,
            pb.ExecuteRequest(
                queryMutation: pb.QueryMutationRequest(ref: handle.toProto())),
            pb.ExecuteResponse_Result.queryMutation))
        .queryMutation;
    _check(
        raw.hasReceipt() &&
            raw.receipt.hasRef() &&
            raw.receipt.ref == handle.toProto() &&
            raw.receipt.state !=
                common.MutationState.MUTATION_STATE_UNSPECIFIED,
        'target.query_receipt');
    final committed =
        raw.receipt.state == common.MutationState.MUTATION_STATE_COMMITTED;
    final rejected = raw.receipt.state ==
        common.MutationState.MUTATION_STATE_REJECTED_TERMINAL;
    _check(
        raw.hasTargetClear() == committed &&
            raw.hasTerminalError() == rejected &&
            (!committed ||
                raw.committedProfileId == command.profileId &&
                    raw.receipt.hasStateVersion() &&
                    raw.receipt.terminalUnixMs > Int64.ZERO &&
                    (!command.observationOnly ||
                        controlV1StateVersionView(raw.receipt.stateVersion)
                            .covers(command.expectedStateVersion!))),
        'target.query_result');
    if (rejected) {
      final error = raw.terminalError;
      _check(
          raw.receipt.hasStateVersion() &&
              raw.receipt.terminalUnixMs > Int64.ZERO &&
              error.code != common.ErrorCode.ERROR_CODE_UNSPECIFIED &&
              error.origin != common.ErrorOrigin.ERROR_ORIGIN_UNSPECIFIED &&
              error.message.trim().isNotEmpty &&
              !error.retryable,
          'target.query_terminal_error');
      throw TargetClearRejectedException(error.message,
          code: error.code,
          origin: error.origin,
          fieldViolations: {
            for (final field in error.fieldViolations)
              field.field_1: field.description
          });
    }
    return TargetClearStatusView(
        status: NetPilotMutationStatus(
            handle: handle,
            state: raw.receipt.state,
            stateVersion: raw.receipt.hasStateVersion()
                ? controlV1StateVersionView(raw.receipt.stateVersion)
                : null,
            terminalUnixMs: raw.receipt.terminalUnixMs.toInt()),
        result: committed ? _result(command, raw.targetClear) : null);
  }

  TargetLearningScopeView _scope(pb.RuntimeTargetLearningScope v) {
    _check(
        _hash.hasMatch(v.identitySha256) &&
            v.epoch > Int64.ZERO &&
            _hash.hasMatch(v.configurationRevision),
        'target.scope');
    return TargetLearningScopeView(
        profileId: v.profileId,
        profileContentSha256: v.profileContentSha256,
        configurationRevision: v.configurationRevision,
        policySha256: v.policySha256,
        pathGraphSha256: v.pathGraphSha256,
        networkContextId: v.networkContextId,
        dnsContextId: v.dnsContextId,
        identitySha256: v.identitySha256,
        epoch: v.epoch.toInt(),
        observedAtUnixMs: v.observedAtUnixMs.toInt());
  }

  TargetRetentionView _retention(pb.RuntimeTargetRetention v) {
    return TargetRetentionView(
        targetLimit: v.targetLimit,
        targetPathLimit: v.targetPathLimit,
        eventsPerTargetPathLimit: v.eventsPerTargetPathLimit,
        rawEventLimit: v.rawEventLimit,
        capacitySaturated: v.capacitySaturated,
        historyTrimmed: v.historyTrimmed,
        rawRetentionSaturated: v.rawRetentionSaturated,
        retainedScopeOnly: v.retainedScopeOnly);
  }

  TargetSummaryView _summary(pb.RuntimeTargetSummary v, Int64 snapshotUnixMs) {
    return TargetSummaryView(
        target: _target(v.target),
        epoch: v.epoch.toInt(),
        issuedAtUnixMs: v.issuedAtUnixMs.toInt(),
        lastUsedUnixMs: v.lastUsedUnixMs.toInt(),
        retainedRecordCount: v.retainedRecordCount,
        retainedEventCount: v.retainedEventCount,
        recentResult: v.hasRecentResult()
            ? _recent(v.recentResult, snapshotUnixMs, v.retainedEventCount)
            : null);
  }

  TargetRecentResultView _recent(
      pb.RuntimeTargetRecentResult v, Int64 snapshotUnixMs, int eventCount) {
    _check(
        v.hasPath() &&
            {'direct', 'proxy_group', 'node'}.contains(v.path.type) &&
            (v.path.type == 'direct'
                ? v.path.name.isEmpty
                : v.path.name.isNotEmpty && v.path.name.length <= 1024) &&
            v.path.graphGeneration != Int64.ZERO &&
            {'dns', 'dial', 'bidirectional', 'tls', 'http', 'application'}
                .contains(v.level) &&
            {'passive', 'active_probe', 'application_feedback'}
                .contains(v.source) &&
            (v.source != 'passive' ||
                {'dns', 'dial', 'bidirectional'}.contains(v.level)) &&
            (v.source != 'active_probe' || v.level != 'application') &&
            {'success', 'failure', 'unknown', 'cancelled'}
                .contains(v.outcome) &&
            (v.outcome == 'failure'
                ? RegExp(r'^[a-z][a-z0-9_]{0,255}$').hasMatch(v.failureCode)
                : v.failureCode.isEmpty) &&
            v.observedAtUnixMs > Int64.ZERO &&
            v.observedAtUnixMs <= snapshotUnixMs &&
            v.validUntilUnixMs > snapshotUnixMs &&
            v.validUntilUnixMs <= Int64(9007199254740991) &&
            v.sameTimeCount > 0 &&
            v.sameTimeCount <= eventCount &&
            v.sameTimeCount <= 4096 &&
            ({'dial', 'bidirectional'}.contains(v.level)
                ? v.verificationId.isEmpty
                : RegExp(r'^[A-Za-z0-9:_.-]{1,256}$')
                    .hasMatch(v.verificationId)),
        'target.recent_result');
    return TargetRecentResultView(
        pathType: v.path.type,
        pathName: v.path.name,
        pathGraphGeneration: v.path.graphGeneration.toStringUnsigned(),
        level: v.level,
        verificationId: v.verificationId,
        source: v.source,
        outcome: v.outcome,
        failureCode: v.failureCode,
        observedAtUnixMs: v.observedAtUnixMs.toInt(),
        validUntilUnixMs: v.validUntilUnixMs.toInt(),
        sameTimeCount: v.sameTimeCount);
  }

  TargetLayerSummaryView _layer(pb.RuntimeTargetLayerSummary v) {
    return TargetLayerSummaryView(
        state: v.state,
        successCount: v.successCount,
        failureCount: v.failureCount,
        unknownCount: v.unknownCount,
        cancelledCount: v.cancelledCount,
        consecutiveFailures: v.consecutiveFailures,
        confidenceBps: v.confidenceBps,
        latencyP50Ms: v.latencyP50Ms,
        lastObservedUnixMs: v.lastObservedUnixMs.toInt(),
        cooldownUntilUnixMs: v.cooldownUntilUnixMs.toInt(),
        validUntilUnixMs: v.validUntilUnixMs.toInt());
  }

  TargetObservationView _observation(pb.RuntimeTargetObservationFact v) {
    return TargetObservationView(
        hostSource: v.hostSource,
        hostConfidence: v.hostConfidence,
        dnsValidUntilUnixMs: v.dnsValidUntilUnixMs.toInt(),
        producerTargetEpoch: v.producerTargetEpoch.toInt(),
        planGeneration: v.planGeneration.toInt(),
        planIdentitySha256: v.planIdentitySha256,
        requestId: v.requestId,
        attemptId: v.attemptId,
        artifactSha256: v.artifactSha256,
        source: v.source,
        outcome: v.outcome,
        failureCode: v.failureCode,
        confidenceBps: v.confidenceBps,
        startedAtUnixMs: v.startedAtUnixMs.toInt(),
        observedAtUnixMs: v.observedAtUnixMs.toInt(),
        validUntilUnixMs: v.validUntilUnixMs.toInt(),
        latencyMs: v.latencyMs,
        coreAdmittedTargetEpoch: v.coreAdmittedTargetEpoch.toInt(),
        coreAdmittedAtUnixMs: v.coreAdmittedAtUnixMs.toInt());
  }

  TargetEvidenceDetailView _detail(pb.RuntimeTargetEvidenceDetail v) {
    _check(
        v.hasPath() &&
            v.hasSummary() &&
            {'dns', 'dial', 'bidirectional', 'tls', 'http', 'application'}
                .contains(v.level) &&
            v.summary.confidenceBps <= 10000 &&
            (!v.hasRawEvent() ||
                !v.hasObservation() ||
                v.rawEvent.attemptId == v.observation.attemptId),
        'target.detail');
    return TargetEvidenceDetailView(
        pathType: v.path.type,
        pathName: v.path.name,
        pathGraphGeneration: v.path.graphGeneration.toInt(),
        level: v.level,
        verificationId: v.verificationId,
        summary: _layer(v.summary),
        discardedThroughUnixMs: v.discardedThroughUnixMs.toInt(),
        observation: v.hasObservation() ? _observation(v.observation) : null,
        rawEvent: v.hasRawEvent() ? _raw(v.rawEvent) : null);
  }

  TargetRawEventView _ordinaryDetail(pb.RuntimeTargetEvidenceDetail d,
      String profile, TargetIdentityView target, Int64 snapshot) {
    _check(
        d.hasRawEvent() &&
            !d.hasPath() &&
            !d.hasSummary() &&
            !d.hasObservation() &&
            d.level.isEmpty &&
            d.verificationId.isEmpty &&
            d.discardedThroughUnixMs == Int64.ZERO,
        'target.ordinary.detail');
    final e = d.rawEvent;
    _check(
        e.hasOrdinaryObservation() &&
            e.schemaVersion == 1 &&
            e.attemptId.isNotEmpty &&
            e.attemptId.length <= 128 &&
            {'started', 'completed', 'settled', 'cancel_requested'}
                .contains(e.stage) &&
            e.transport == target.protocol &&
            e.destinationPort == target.port &&
            e.resolutionMode == 'rule' &&
            !e.identityOmitted &&
            e.originalAdapter.isNotEmpty &&
            e.candidateAdapter.isNotEmpty &&
            e.planIdentity.isEmpty &&
            e.planGeneration == Int64.ZERO &&
            e.targetScopeIdentity.isEmpty &&
            e.targetScopeEpoch == Int64.ZERO &&
            e.targetEpoch == Int64.ZERO &&
            e.routeSelectionKind.isEmpty &&
            e.transferTrialIdentitySha256.isEmpty &&
            e.temporaryRecordId.isEmpty &&
            e.persistentRecordId.isEmpty &&
            e.temporaryRecordRevision == Int64.ZERO &&
            e.persistentRecordRevision == Int64.ZERO &&
            e.temporaryRoutesEpoch == Int64.ZERO &&
            e.persistentRoutesEpoch == Int64.ZERO &&
            e.temporaryExecutionIdentitySha256.isEmpty &&
            e.persistentExecutionIdentitySha256.isEmpty &&
            e.startedUnixNs > Int64.ZERO &&
            e.observedUnixNs >= e.startedUnixNs &&
            e.observedUnixNs ~/ Int64(1000000) <= snapshot &&
            e.adapterChain.length <= 8 &&
            e.adapterChain.every(
                (v) => v.isNotEmpty && v.length <= 512 && !v.contains('://')),
        'target.ordinary.event');
    final m = e.ordinaryObservation, s = m.source;
    _check(
        (e.ruleType.isEmpty ||
                utf8.encode(e.ruleType).length <= 128 &&
                    _nativeRuleTypes.contains(e.ruleType)) &&
            (e.ruleProviderName.isEmpty ||
                e.ruleType == 'RuleSet' &&
                    _safeHistoricalName(e.ruleProviderName, 256)) &&
            (e.ruleProviderRevision.isEmpty ||
                e.ruleProviderName.isNotEmpty &&
                    _hash.hasMatch(e.ruleProviderRevision)),
        'target.ordinary.rule_metadata');
    _check(
        switch (m.configurationSourceKind) {
          '' || 'unknown' => m.configurationSourceName.isEmpty &&
              m.subscriptionUrlSha256.isEmpty,
          'file' => m.subscriptionUrlSha256.isEmpty &&
              (m.configurationSourceName.isEmpty ||
                  _safeFileLabel(m.configurationSourceName)),
          'subscription' => m.configurationSourceName.isEmpty &&
              _hash.hasMatch(m.subscriptionUrlSha256),
          _ => false,
        },
        'target.ordinary.configuration_source');
    _check(
        m.hasSource() &&
            s.profileId == profile &&
            _hash.hasMatch(s.profileContentSha256) &&
            _hash.hasMatch(s.configurationRevision) &&
            _hash.hasMatch(s.identitySha256) &&
            s.hasPublication() &&
            s.hasNetworkContext() &&
            s.dnsContextId.isNotEmpty &&
            s.dnsContextId.length <= 256 &&
            s.issuedAtUnixMs > Int64.ZERO &&
            s.validUntilUnixMs > s.issuedAtUnixMs &&
            s.validUntilUnixMs - s.issuedAtUnixMs <= Int64(30000) &&
            e.startedUnixNs ~/ Int64(1000000) >= s.issuedAtUnixMs &&
            e.observedUnixNs ~/ Int64(1000000) < s.validUntilUnixMs &&
            m.diagnosticUntilUnixMs ==
                e.observedUnixNs ~/ Int64(1000000) + Int64(300000) &&
            m.diagnosticUntilUnixMs > snapshot &&
            m.diagnosticUntilUnixMs <= Int64(9007199254740991) &&
            m.inboundId.isNotEmpty &&
            m.inboundId.length <= 256,
        'target.ordinary.source');
    final p = s.publication, n = s.networkContext;
    _check(
        p.ownerEpoch == e.ownerEpoch &&
            _hash.hasMatch(p.artifactSha256) &&
            p.nativeEpoch != Int64.ZERO &&
            p.nativeEpoch == e.nativeEpoch &&
            p.ruleRevision == e.ruleRevision &&
            p.proxyRevision == e.proxyRevision &&
            _hash.hasMatch(p.ruleRevision) &&
            _hash.hasMatch(p.proxyRevision) &&
            n.androidNetworkGeneration != Int64.ZERO &&
            n.revision != Int64.ZERO &&
            n.transport !=
                pb.RuntimeNetworkTransport
                    .RUNTIME_NETWORK_TRANSPORT_UNSPECIFIED,
        'target.ordinary.publication');
    if (e.transport == 'udp' && m.matchedDatagram) {
      final peer = InternetAddress.tryParse(m.peerIp);
      _check(
          peer != null &&
              !m.peerIp.contains('%') &&
              peer.address == m.peerIp &&
              peer.address != '0.0.0.0' &&
              peer.address != '::' &&
              !(peer.type == InternetAddressType.IPv4 &&
                  peer.rawAddress[0] >= 224) &&
              !(peer.type == InternetAddressType.IPv6 &&
                  peer.rawAddress[0] == 255) &&
              m.peerPort == target.port &&
              m.peerPort > 0 &&
              m.peerPort <= 65535 &&
              m.sentBytes != Int64.ZERO &&
              m.receivedBytes != Int64.ZERO &&
              e.disposition == 'bidirectional_datagram' &&
              e.stage == 'settled' &&
              e.dialOutcome == 'returned_packet_connection' &&
              (target.kind == 'domain' || target.value == m.peerIp) &&
              (target.family == 'any' ||
                  target.family == 'ipv4' &&
                      peer.type == InternetAddressType.IPv4 ||
                  target.family == 'ipv6' &&
                      peer.type == InternetAddressType.IPv6),
          'target.ordinary.datagram');
    } else {
      _check(
          !m.matchedDatagram &&
              m.peerIp.isEmpty &&
              m.peerPort == 0 &&
              (e.transport == 'tcp' ||
                  m.sentBytes == Int64.ZERO && m.receivedBytes == Int64.ZERO) &&
              e.disposition != 'bidirectional_datagram',
          'target.ordinary.unmatched');
    }
    final metadata = OrdinaryTargetObservationView(
        profileId: s.profileId,
        profileContentSha256: s.profileContentSha256,
        configurationRevision: s.configurationRevision,
        sourceSha256: s.identitySha256,
        ownerEpoch: p.ownerEpoch,
        artifactSha256: p.artifactSha256,
        dnsContextId: s.dnsContextId,
        issuedAtUnixMs: s.issuedAtUnixMs.toInt(),
        validUntilUnixMs: s.validUntilUnixMs.toInt(),
        diagnosticUntilUnixMs: m.diagnosticUntilUnixMs.toInt(),
        inboundId: m.inboundId,
        peerIp: m.peerIp,
        peerPort: m.peerPort,
        sentBytes: m.sentBytes.toStringUnsigned(),
        receivedBytes: m.receivedBytes.toStringUnsigned(),
        matchedDatagram: m.matchedDatagram,
        configurationSourceKind: m.configurationSourceKind,
        configurationSourceName: m.configurationSourceName,
        subscriptionUrlSha256: m.subscriptionUrlSha256,
        uid: m.hasUid() ? m.uid : null);
    return _raw(e, ordinary: metadata);
  }

  TargetRawEventView _raw(pb.RuntimeTargetEvent v,
          {OrdinaryTargetObservationView? ordinary}) =>
      TargetRawEventView(
          attemptId: v.attemptId,
          stage: v.stage,
          ownerEpoch: v.ownerEpoch,
          scopeEpoch: v.targetScopeEpoch.toInt(),
          targetEpoch: v.targetEpoch.toInt(),
          planId: v.planIdentity,
          planGeneration: v.planGeneration.toInt(),
          ruleFingerprint: v.ruleFingerprint,
          ruleSpace: v.ruleSpace,
          ruleIndex: v.ruleIndexKnown ? v.ruleIndex : null,
          ruleIndexKnown: v.ruleIndexKnown,
          ruleType: v.ruleType,
          ruleProviderName: v.ruleProviderName,
          ruleProviderRevision: v.ruleProviderRevision,
          resolutionKind: v.resolutionKind,
          originalAdapter: v.originalAdapter,
          candidateAdapter: v.candidateAdapter,
          actualAdapter: v.actualAdapter,
          chain: v.adapterChain,
          disposition: v.disposition,
          errorClass: v.failureKind,
          startedUnixNs: v.startedUnixNs.toString(),
          observedUnixNs: v.observedUnixNs.toString(),
          settledUnixNs:
              v.stage == 'settled' ? v.observedUnixNs.toString() : '0',
          endedUnixNs: v.endedUnixNs.toString(),
          dialOutcome: v.dialOutcome,
          destinationIp: v.destinationIp,
          scopeIdentitySha256: v.targetScopeIdentity,
          hostnameSource: v.hostSource,
          hostnameConfidence: v.hostConfidence,
          cancelled:
              v.cancellationReason.isNotEmpty || v.contextState == 'cancelled',
          ordinaryObservation: ordinary);
}
