import 'dart:async';
import 'dart:math';
import 'package:flutter/material.dart';
import '../app/netpilot_theme.dart';
import '../bridge/control_v1_transport.dart' show writePlatformClipboardText;
import '../bridge/models.dart';
import '../bridge/runtime_dns_models.dart';
import '../design/connection_controls.dart';
import '../design/experience_components.dart';
import 'target_evidence_presentation.dart';

/// Retained DNS facts and one explicitly confirmed bounded recovery. Reading,
/// navigation, and receipt queries never start or replay a DNS recovery.
class RuntimeDnsDiagnosticsPage extends StatefulWidget {
  const RuntimeDnsDiagnosticsPage({
    super.key,
    required this.client,
    required this.profile,
    required this.configurationRevision,
    required this.isCurrentOwner,
    required this.connectionControlsBuilder,
    this.authority,
    this.nowMs,
  });
  final DnsDiagnosticsClientPort client;
  final ProfileView profile;
  final String configurationRevision;
  final bool Function() isCurrentOwner;
  final ConnectionControlsBuilder connectionControlsBuilder;
  final Listenable? authority;
  final int Function()? nowMs;

  @override
  State<RuntimeDnsDiagnosticsPage> createState() =>
      _RuntimeDnsDiagnosticsPageState();
}

class _RuntimeDnsDiagnosticsPageState extends State<RuntimeDnsDiagnosticsPage>
    with WidgetsBindingObserver {
  late final DnsDiagnosticsClientPort _client = widget.client;
  late final ProfileView _profile = widget.profile;
  late final String _revision = widget.configurationRevision;
  DnsEvidencePageView? _page;
  final _records = <DnsRetainedRecordView>[];
  final _search = TextEditingController();
  DnsRecoveryCommandView? _command;
  DnsRecoveryReceiptView? _receipt;
  bool _reading = false,
      _acting = false,
      _reviewing = false,
      _beginning = false;
  bool _withdrawn = false, _foreground = true, _cancelRequested = false;
  bool _localTrackingClosed = false;
  String? _readError, _operationError;
  int _readEpoch = 0, _ticketEpoch = 0;
  Timer? _boundary;
  int get _now => widget.nowMs?.call() ?? DateTime.now().millisecondsSinceEpoch;
  String text(String zh, String en) => targetText(context, zh, en);
  bool get _owned =>
      !_withdrawn &&
      widget.client == _client &&
      widget.profile.id == _profile.id &&
      widget.profile.contentSha256 == _profile.contentSha256 &&
      widget.configurationRevision == _revision &&
      widget.isCurrentOwner();
  bool _waitingForEntrance = true;
  bool get _busy =>
      _waitingForEntrance || _reading || _acting || _reviewing || _beginning;
  late final VoidCallback _cancelInitialRead;

  @override
  void initState() {
    super.initState();
    WidgetsBinding.instance.addObserver(this);
    widget.authority?.addListener(_authorityChanged);
    _command = _client.retainedCommand;
    _receipt = _client.retainedReceipt;
    _cancelInitialRead = runAfterRouteTransition(context, () {
      setState(() => _waitingForEntrance = false);
      unawaited(_read());
      if (_command != null) unawaited(_readTicket());
    });
  }

  @override
  void didUpdateWidget(RuntimeDnsDiagnosticsPage oldWidget) {
    super.didUpdateWidget(oldWidget);
    if (oldWidget.authority != widget.authority) {
      oldWidget.authority?.removeListener(_authorityChanged);
      widget.authority?.addListener(_authorityChanged);
    }
    _authorityChanged();
  }

  void _authorityChanged() {
    if (!mounted) return;
    setState(() {
      if (!_owned) _withdrawn = true;
    });
    _scheduleBoundary();
  }

  @override
  void didChangeAppLifecycleState(AppLifecycleState state) {
    _foreground = state == AppLifecycleState.resumed;
    if (mounted) setState(() {});
    _scheduleBoundary();
  }

  @override
  void dispose() {
    _cancelInitialRead();
    _readEpoch++;
    _boundary?.cancel();
    _search.dispose();
    widget.authority?.removeListener(_authorityChanged);
    WidgetsBinding.instance.removeObserver(this);
    super.dispose();
  }

  void _scheduleBoundary() {
    _boundary?.cancel();
    if (!mounted || !_foreground) return;
    final now = _now;
    final boundaries = <int>[
      for (final record in _records)
        if (record.endedUnixMs + 30000 > now) record.endedUnixMs + 30000,
      if (_command != null && _command!.deadlineUnixMs > now)
        _command!.deadlineUnixMs,
    ];
    if (boundaries.isEmpty) return;
    final next = boundaries.reduce((a, b) => a < b ? a : b);
    _boundary = Timer(Duration(milliseconds: next - now + 1), () {
      if (mounted) setState(() {});
      _scheduleBoundary();
    });
  }

  Future<void> _read({bool more = false}) async {
    if (_reading) return;
    final previous = _page;
    final token = more ? previous?.nextPageToken : null;
    if (more && (token == null || token.isEmpty)) return;
    final epoch = ++_readEpoch;
    setState(() {
      _reading = true;
      _readError = null;
    });
    try {
      final value = await _client.read(_profile.id, pageToken: token);
      if (!mounted || epoch != _readEpoch) return;
      if (value.profileId != _profile.id ||
          more &&
              (value.facts.snapshotId != previous!.facts.snapshotId ||
                  value.configurationRevision !=
                      previous.configurationRevision ||
                  value.facts.offset != _records.length)) {
        throw const FormatException('DNS page belongs to another snapshot');
      }
      setState(() {
        _page = value;
        if (!more) _records.clear();
        _records.addAll(value.records);
      });
    } catch (_) {
      if (mounted && epoch == _readEpoch) {
        setState(() => _readError = more ? 'more' : 'first');
      }
    } finally {
      if (mounted && epoch == _readEpoch) {
        setState(() => _reading = false);
        _scheduleBoundary();
      }
    }
  }

  bool _reviewEligible(DnsRetainedRecordView record) =>
      _foreground &&
      _owned &&
      _command == null &&
      record.profileId == _profile.id &&
      _revision.isNotEmpty &&
      record.configurationRevision == _revision &&
      record.eligibleTriggerAt(_now) &&
      _client.canPrepare(record);

  bool _canReview(DnsRetainedRecordView record) =>
      !_busy && _reviewEligible(record);

  String _query(int value) => switch (value) {
        1 => 'A · IPv4',
        28 => 'AAAA · IPv6',
        _ => text('查询类型未记录', 'Query type not recorded'),
      };

  Future<void> _review(DnsRetainedRecordView record) async {
    FocusManager.instance.primaryFocus?.unfocus();
    if (!_canReview(record)) return;
    setState(() => _reviewing = true);
    bool accepted = false;
    var decided = false;
    try {
      accepted = await showDialog<bool>(
              context: context,
              builder: (context) => connectionAwareDialog(context,
                  controlsBuilder: widget.connectionControlsBuilder,
                  child: AlertDialog(
                    title: Text(text('有限重查这个目标？', 'Recheck this target?')),
                    scrollable: true,
                    content: Column(
                        crossAxisAlignment: CrossAxisAlignment.start,
                        mainAxisSize: MainAxisSize.min,
                        children: [
                          Text(_profile.sourceName),
                          Text('${record.host} · ${_query(record.queryType)}'),
                          const SizedBox(height: 12),
                          Text(text(
                              '使用当前配置的解析路径，最多 4 次查询，最长 5 秒。完成后，请回到原应用发起新请求验证访问结果。',
                              'Use the current configuration’s resolver path: at most 4 exchanges and 5 seconds. Afterwards, return to the original app and verify access with a new request.')),
                          const SizedBox(height: 8),
                          Text(text('只重查这条记录的原目标。原来源或有效期不匹配时，重查不会开始。',
                              'Recheck only this record’s original target. A changed source or expired trigger prevents a new recheck.')),
                        ]),
                    actions: [
                      TextButton(
                          onPressed: () {
                            if (decided) return;
                            decided = true;
                            Navigator.pop(context, false);
                          },
                          child: Text(text('取消', 'Cancel'))),
                      FilledButton(
                          key: const Key('dns-recovery-confirm'),
                          onPressed: () {
                            if (decided) return;
                            decided = true;
                            Navigator.pop(context, true);
                          },
                          child:
                              Text(text('确认有限重查', 'Confirm bounded recheck'))),
                    ],
                  ))) ??
          false;
    } finally {
      if (mounted) setState(() => _reviewing = false);
    }
    if (!mounted || !accepted) return;
    if (!_canReview(record)) {
      setState(() => _operationError = 'review_expired');
      return;
    }
    try {
      final random = Random.secure();
      final id =
          'dns-ui:${List.generate(16, (_) => random.nextInt(256).toRadixString(16).padLeft(2, '0')).join()}';
      final command = _client.prepare(trigger: record, recoveryId: id);
      setState(() {
        _command = command;
        _receipt = null;
        _beginning = true;
        _localTrackingClosed = false;
        _cancelRequested = false;
        _operationError = null;
      });
      _scheduleBoundary();
      try {
        final epoch = ++_ticketEpoch;
        final receipt = await _client.begin(command);
        if (mounted && identical(_command, command)) {
          if (epoch == _ticketEpoch) setState(() => _receipt = receipt);
        }
      } catch (_) {
        if (mounted && identical(_command, command)) {
          if (!_acting && _receipt?.terminal != true) {
            setState(() => _operationError = 'unknown');
          }
        }
      } finally {
        if (mounted && identical(_command, command)) {
          setState(() => _beginning = false);
          _scheduleBoundary();
        }
      }
    } catch (_) {
      if (mounted) setState(() => _operationError = 'review_expired');
    }
  }

  Future<void> _readTicket({bool cancel = false}) async {
    final command = _command;
    if (command == null || _acting || cancel && _cancelRequested) return;
    final epoch = ++_ticketEpoch;
    setState(() {
      _acting = true;
      _operationError = null;
      if (cancel) _cancelRequested = true;
    });
    try {
      final receipt =
          cancel ? await _client.cancel(command) : await _client.query(command);
      if (mounted && identical(_command, command) && epoch == _ticketEpoch) {
        setState(() => _receipt = receipt);
      }
    } catch (_) {
      if (mounted && identical(_command, command)) {
        setState(() => _operationError = 'unknown');
      }
    } finally {
      if (mounted && identical(_command, command)) {
        setState(() => _acting = false);
        _scheduleBoundary();
      }
    }
  }

  void _finish() {
    final command = _command;
    if (command == null || _acting || _receipt?.terminal != true) return;
    try {
      _client.finish(command);
      setState(() {
        _command = null;
        _receipt = null;
        _beginning = false;
        _ticketEpoch++;
        _cancelRequested = false;
        _operationError = null;
      });
      _scheduleBoundary();
    } catch (_) {
      setState(() => _operationError = 'unknown');
    }
  }

  Future<void> _closeLocalTracking() async {
    final command = _command;
    if (command == null ||
        _acting ||
        _now < command.deadlineUnixMs ||
        _receipt?.terminal == true) {
      return;
    }
    final allowed = await showDialog<bool>(
            context: context,
            builder: (context) => connectionAwareDialog(context,
                controlsBuilder: widget.connectionControlsBuilder,
                child: AlertDialog(
                    scrollable: true,
                    title:
                        Text(text('仅关闭本机跟踪记录？', 'Close local tracking only?')),
                    content: Text(
                        '${command.host} · ${_query(command.queryType)}\n\n${text('仅腾出本机的跟踪位置。不会撤销或重发原解析，也不说明它是否执行或成功。这条原始触发记录不会再次开始重查。', 'Release only this device’s tracking slot. The original lookup is neither cancelled nor resent, and its execution or success remains unknown. This original trigger cannot start another recheck.')}'),
                    actions: [
                      TextButton(
                          onPressed: () => Navigator.pop(context, false),
                          child: Text(text('保留记录', 'Keep record'))),
                      FilledButton(
                          key: const Key('dns-close-local-confirm'),
                          onPressed: () => Navigator.pop(context, true),
                          child:
                              Text(text('仅关闭本机记录', 'Close local record only')))
                    ]))) ??
        false;
    if (!mounted ||
        !allowed ||
        !identical(command, _command) ||
        _acting ||
        _now < command.deadlineUnixMs ||
        _receipt?.terminal == true) {
      return;
    }
    try {
      _client.closeLocalTracking(command);
      setState(() {
        _command = null;
        _receipt = null;
        _beginning = false;
        _cancelRequested = false;
        _operationError = null;
        _localTrackingClosed = true;
        _ticketEpoch++;
      });
      _scheduleBoundary();
    } catch (_) {
      setState(() => _operationError = 'unknown');
    }
  }

  String _eventTitle(DnsRetainedRecordView record) {
    final e = record.facts.event;
    if (const {
      'network_changed',
      'source_changed',
      'source_revoked',
      'context_changed'
    }.contains(e.contextState)) {
      return text('采集时来源已变化', 'Captured context changed');
    }
    if (e.contextState.isNotEmpty) {
      return text('采集时上下文未确认', 'Captured context unconfirmed');
    }
    if (e.failureKind == 'fake_ip_mapping_missing') {
      return text(
          '虚拟地址没有有效域名映射', 'Synthetic address has no valid domain mapping');
    }
    if (e.identityOmitted || e.outcome == 'identity_unverified') {
      return text('域名身份未确认', 'Domain identity unconfirmed');
    }
    if (const {'timeout', 'deadline_exceeded'}.contains(e.failureKind)) {
      return text(
          '这次解析未在期限内完成', 'This lookup did not finish within its deadline');
    }
    if (const {'no_address', 'name_not_found', 'nxdomain'}
            .contains(e.failureKind) ||
        e.outcome == 'no_address') {
      return text('这次解析没有可用地址', 'This lookup supplied no usable address');
    }
    if (e.stage == 'started') {
      return text('只记录了查询开始', 'Only the lookup start was recorded');
    }
    if (e.outcome == 'failed') return text('这次解析失败', 'This lookup failed');
    if (e.outcome == 'resolved') {
      return text('这次解析得到地址', 'This lookup returned an address');
    }
    return text('保留的 DNS 观察', 'Retained DNS observation');
  }

  String _cache(String value) => switch (value) {
        'fresh' => text('采集时缓存有效', 'Cache valid at capture'),
        'stale' => text('采集时缓存已过期', 'Cache expired at capture'),
        'miss' => text('采集时未命中缓存', 'Cache miss at capture'),
        'not_checked' => text('采集时未检查缓存', 'Cache not checked at capture'),
        _ => text('缓存状态未记录', 'Cache state not recorded'),
      };

  bool _matchesSearch(DnsRetainedRecordView record, String query) {
    if (query == 'a') return record.queryType == 1;
    if (query == 'aaaa') return record.queryType == 28;
    final event = record.facts.event;
    return [
      if (!event.identityOmitted) record.host,
      _query(record.queryType),
      record.queryType.toString(),
      if (!event.addressesOmitted) ...event.addresses,
      record.failureKind,
      record.outcome,
      event.stage,
      event.contextState,
      event.cacheState,
      _cache(event.cacheState),
      _eventTitle(record),
    ].any((field) => field.toLowerCase().contains(query));
  }

  void _clearSearch() => setState(_search.clear);

  String _reason(String value) => switch (value) {
        'native_cache_cas' => text('已更新原配置缓存；后续真实请求仍待验证。',
            'The original configuration cache was updated; later real requests still need verification.'),
        'timeout' ||
        'deadline_exceeded' =>
          text('原重查期限已结束。', 'The original recheck deadline ended.'),
        'source_revoked' || 'source_changed' || 'context_changed' => text(
            '原解析来源已不适用；本次结果仅供回读。',
            'The original resolver source no longer applies; this result is retained for review.'),
        'unsupported_configuration' => text('原配置解析器不支持这项有限重查。',
            'The configured resolver does not support this bounded recheck.'),
        'budget_exhausted' =>
          text('原查询预算已用尽。', 'The original exchange budget was exhausted.'),
        'cancelled' ||
        'canceled' =>
          text('运行时已确认本次重查结束。', 'Runtime confirmed this recheck ended.'),
        'host_receipt_unavailable' || 'not_found' => text(
            '未取得原回执，不能据此判断未执行，也不能重新提交。',
            'The original receipt is unavailable. This does not establish that nothing ran and does not permit resubmission.'),
        'admitted' => text('已受理有限重查，结果尚未确认。',
            'The bounded recheck was admitted; its result is unconfirmed.'),
        _ => text('保留原回执状态；缺少结果不代表未执行。',
            'The original receipt state is retained. A missing result does not mean nothing ran.'),
      };

  Widget _operation() {
    final command = _command!;
    final receipt = _receipt;
    final title = _operationError == 'unknown' ||
            receipt == null ||
            receipt.outcomeUnknown
        ? text('重查结果尚未确认', 'Recheck outcome unconfirmed')
        : switch (receipt.disposition) {
            'applied' => text('这次重查曾更新缓存', 'This recheck updated the cache'),
            'cancelled' => text('这次有限重查已结束', 'This bounded recheck ended'),
            'not_applied' =>
              text('这次重查未应用缓存', 'This recheck did not update the cache'),
            'rejected' => text('重查结果未被采用', 'Recheck result was not adopted'),
            _ => text('正在有限重查', 'Bounded recheck in progress'),
          };
    return ExperienceSection(
        child: Padding(
            padding: const EdgeInsets.all(16),
            child: Column(
                crossAxisAlignment: CrossAxisAlignment.stretch,
                children: [
                  ExperienceSectionHeading(title, compact: true),
                  const SizedBox(height: 8),
                  Text('${command.host} · ${_query(command.queryType)}',
                      style: const TextStyle(fontFamily: 'monospace')),
                  if (command.profileId != _profile.id)
                    Text(text('这是另一份配置的原重查记录。',
                        'This original recheck belongs to another configuration.')),
                  Text(text('解析器：原配置解析器；最多 4 次查询。',
                      'Resolver: original configured resolver; at most 4 exchanges.')),
                  Text(
                      '${text('原截止时间', 'Original deadline')}: ${targetTimestamp(context, command.deadlineUnixMs)}',
                      style: const TextStyle(fontFamily: 'monospace')),
                  if (_now >= command.deadlineUnixMs &&
                      receipt?.terminal != true)
                    Text(text('原期限已到，最终结果仍需查询；不会重新开始。',
                        'The original deadline passed. Query its final result; it will not restart.')),
                  Text(receipt == null
                      ? _reason('host_receipt_unavailable')
                      : _reason(receipt.reasonCode)),
                  if (receipt != null)
                    Text(
                        '${text('已执行的解析查询', 'Exchanges reported')}: ${receipt.facts.exchangeAttempts} / 4'),
                  if (_cancelRequested && receipt?.terminal != true)
                    Text(text('已请求结束，尚未确认已取消；请查询原回执。',
                        'Cancellation was requested but is not confirmed. Query the original receipt.')),
                  Text(text('访问恢复仍需原应用的新请求验证。返回保留本进程的原记录；重新进入可继续查询，进程重启后不保证恢复。',
                      'Verify restored access with a new request in the original app. Back retains this process’s record so it can be queried on return; recovery after process restart is not guaranteed.')),
                  Wrap(spacing: 8, children: [
                    OutlinedButton(
                        key: const Key('dns-recovery-query'),
                        onPressed: _acting ? null : _readTicket,
                        child: Text(text('查询这次结果', 'Query this result'))),
                    if (receipt?.terminal != true)
                      TextButton(
                          key: const Key('dns-recovery-cancel'),
                          onPressed: _acting || _cancelRequested
                              ? null
                              : () => _readTicket(cancel: true),
                          child: Text(text('结束这次重查', 'End this recheck'))),
                    if (_now >= command.deadlineUnixMs &&
                        receipt?.terminal != true)
                      TextButton(
                          key: const Key('dns-recovery-close-local'),
                          onPressed: _acting ? null : _closeLocalTracking,
                          child: Text(
                              text('仅关闭本机跟踪记录', 'Close local tracking only'))),
                    if (receipt?.terminal == true)
                      TextButton(
                          key: const Key('dns-recovery-finish'),
                          onPressed: _acting ? null : _finish,
                          child: Text(text('完成查看', 'Finish viewing'))),
                  ]),
                ])));
  }

  Future<void> _copyHost(String host) async {
    var copied = false;
    try {
      await writePlatformClipboardText(host);
      copied = true;
    } catch (_) {
      // The platform can refuse a clipboard write after losing focus.
    }
    if (!mounted) return;
    final message = copied
        ? text('已复制域名', 'Hostname copied')
        : text('未能复制域名', 'Could not copy hostname');
    ScaffoldMessenger.of(context)
      ..hideCurrentSnackBar()
      ..showSnackBar(SnackBar(content: Text(message)));
  }

  Widget _recordList(List<int> indices, {bool compact = false}) =>
      SliverList.builder(
        itemCount: indices.length,
        itemBuilder: (context, position) {
          final index = indices[position];
          return _record(_records[index], index, compact: compact);
        },
      );

  Widget _record(DnsRetainedRecordView record, int index,
      {bool compact = false}) {
    final e = record.facts.event;
    final tone = switch (e.outcome) {
      _ when e.contextState.isNotEmpty || e.identityOmitted =>
        ExperienceTone.caution,
      'resolved' => ExperienceTone.positive,
      'failed' || 'no_address' => ExperienceTone.error,
      _ => ExperienceTone.neutral,
    };
    const mono = TextStyle(fontFamily: 'monospace');
    final capturedContext = <Widget>[
      Text(text('采集时的记录；当前网络与访问结果待新请求验证。',
          'A captured observation; current network and access results need a new request.')),
      Align(
        alignment: AlignmentDirectional.centerStart,
        child: ExperienceStatusPill(
          label: _cache(e.cacheState),
          tone: switch (e.cacheState) {
            'fresh' => ExperienceTone.positive,
            'stale' => ExperienceTone.caution,
            _ => ExperienceTone.neutral,
          },
          maxLines: 3,
        ),
      ),
      if (e.cacheValidUntilUnixMs.toInt() > 0)
        Text(
            '${text('记录中缓存有效至', 'Recorded cache valid until')}: ${targetTimestamp(context, e.cacheValidUntilUnixMs.toInt())}',
            style: mono),
    ];
    return Padding(
        key: ValueKey('dns-record-$index'),
        padding: const EdgeInsets.only(top: 12),
        child: ExperienceSection(
            child: Padding(
                padding: const EdgeInsets.all(16),
                child: Column(
                    crossAxisAlignment: CrossAxisAlignment.stretch,
                    children: [
                      Text(
                          record.host.isEmpty
                              ? text('域名未记录', 'Domain not recorded')
                              : record.host,
                          style: Theme.of(context)
                              .textTheme
                              .titleMedium
                              ?.merge(mono)),
                      const SizedBox(height: 6),
                      Wrap(
                        spacing: 6,
                        runSpacing: 4,
                        children: [
                          ExperienceStatusPill(
                            label: _query(record.queryType),
                            monospace: true,
                          ),
                          ExperienceStatusPill(
                            label: _eventTitle(record),
                            tone: tone,
                            maxLines: 3,
                          ),
                        ],
                      ),
                      const SizedBox(height: 6),
                      Text(
                          '${text('发生时间', 'Occurred')}: ${targetTimestamp(context, record.endedUnixMs)}',
                          style: mono),
                      if (!compact) ...capturedContext,
                      if (!record.eligibleTriggerAt(_now))
                        Text(text('本条不满足当前有限重查的原始触发条件。',
                            'This record does not meet the original bounded-recheck trigger conditions.')),
                      Row(children: [
                        Expanded(
                            child: Align(
                                alignment: Alignment.centerLeft,
                                child: TextButton.icon(
                                    key: ValueKey('dns-review-$index'),
                                    onPressed: _canReview(record)
                                        ? () => _review(record)
                                        : null,
                                    icon: const Icon(Icons.refresh),
                                    label: Text(text(
                                        '复查此 DNS 记录', 'Review DNS recheck'))))),
                        if (record.host.isNotEmpty && !e.identityOmitted)
                          IconButton(
                            tooltip: text('复制域名', 'Copy hostname'),
                            constraints: const BoxConstraints(
                                minWidth: 48, minHeight: 48),
                            onPressed: () => _copyHost(record.host),
                            icon: const Icon(Icons.copy_outlined, size: 20),
                          ),
                      ]),
                      ExpansionTile(
                          key: ValueKey('dns-record-details-$index'),
                          onExpansionChanged: (_) =>
                              FocusManager.instance.primaryFocus?.unfocus(),
                          tilePadding: EdgeInsets.zero,
                          title: Text(text('这条记录的依据', 'Record evidence')),
                          expandedCrossAxisAlignment:
                              CrossAxisAlignment.stretch,
                          children: [
                            if (compact) ...capturedContext,
                            Text(
                                '${text('采集阶段', 'Captured phase')}: ${record.phase}'),
                            Text(
                                '${text('记录的原因', 'Recorded reason')}: ${record.failureKind.isEmpty ? text('未记录', 'Not recorded') : record.failureKind}'),
                            Text(
                                '${text('配置修订', 'Configuration revision')}: ${record.configurationRevision}'),
                            Text(
                                '${text('来源网络', 'Source network')}: ${e.source.networkContextId}'),
                            Text(
                                '${text('解析来源', 'Resolver source')}: ${e.source.dnsContextId}'),
                            Text(
                                '${text('原操作', 'Original operation')}: ${record.operationId}'),
                            if (!e.addressesOmitted && e.addresses.isNotEmpty)
                              Text(
                                  '${text('记录的地址', 'Recorded addresses')}: ${e.addresses.join(', ')}',
                                  style: mono),
                            if (e.responseTtlKnown)
                              Text(
                                  text(
                                      '记录的最短 TTL · ${e.responseMinTtlSeconds} 秒',
                                      'Recorded minimum TTL · ${e.responseMinTtlSeconds} s'),
                                  style: mono),
                            Text(text('读取或展开不会发出 DNS 请求，不会自动选择其他解析器。',
                                'Reading or expanding sends no DNS request and does not select another resolver.')),
                          ]),
                    ]))));
  }

  @override
  Widget build(BuildContext context) {
    final page = _page;
    final empty =
        page != null && _records.isEmpty && !_reading && _readError == null;
    final query = _search.text.trim().toLowerCase();
    final reviewable = <int>[];
    final others = <int>[];
    for (final (i, record) in _records.indexed) {
      if (query.isNotEmpty && !_matchesSearch(record, query)) continue;
      (_reviewEligible(record) ? reviewable : others).add(i);
    }
    final matchCount = reviewable.length + others.length;
    final slivers = <Widget>[
      SliverList.list(children: [
        ExperienceMessage(
          icon: Icons.dns_outlined,
          tone: ExperienceTone.action,
          title: _profile.sourceName,
          body: text('最近的解析结果。符合条件的失败可以审阅后重查。',
              'Recent lookups. Review eligible failures before rechecking.'),
        ),
        if (!_owned && (!empty || _command != null)) ...[
          const SizedBox(height: 12),
          ExperienceMessage(
              icon: Icons.history,
              title: text('当前连接未确认', 'Current connection not confirmed'),
              body: _command == null
                  ? text('这里显示保留的历史。核对连接后重新打开本页，再审阅新的重查。',
                      'Retained history is shown. Check the connection and reopen this page before reviewing a new recheck.')
                  : text('原重查仍可查询或结束。核对连接后重新打开本页，再审阅新的重查。',
                      'You can query or end the existing recheck. Check the connection and reopen this page before reviewing a new one.')),
        ],
        if (_localTrackingClosed) ...[
          const SizedBox(height: 12),
          Text(text('本机跟踪位置已关闭；原重查结果仍未确认，没有取消或重发。',
              'Local tracking was closed; the original recheck outcome remains unconfirmed. It was not cancelled or resent.')),
        ],
        if (_command != null) ...[const SizedBox(height: 12), _operation()],
        if (_operationError == 'review_expired') ...[
          const SizedBox(height: 12),
          ExperienceMessage(
              icon: Icons.info_outline,
              title: text('这份审阅已失效', 'This review is no longer valid'),
              body: text('原失败期限、配置或来源已变化。没有开始新的重查；可重新读取真实记录。',
                  'The original failure window, configuration or source changed. No new recheck began. You may reload actual records.')),
        ],
        ExperienceProgressSlot(
            busy: _reading, label: text('正在读取 DNS 记录', 'Reading DNS records')),
        if ((_waitingForEntrance || _reading) && page == null)
          ExperienceLoadFeedback(
              label: text('正在读取 DNS 记录', 'Reading DNS records')),
        if (_readError != null) ...[
          const SizedBox(height: 12),
          ExperienceMessage(
              icon: Icons.info_outline,
              tone: ExperienceTone.caution,
              title:
                  text('未能完整读取 DNS 记录', 'DNS records could not be fully read'),
              body: text('已显示的内容仍来自原快照，不代表没有失败。重新读取只读取记录，不重发重查。',
                  'Displayed content still belongs to the original snapshot and does not establish an absence of failures. Reloading reads records and does not resend a recheck.')),
        ],
        if (page != null) ...[
          const SizedBox(height: 12),
          if (_records.isNotEmpty)
            TextField(
              key: const Key('dns-diagnostics-search'),
              controller: _search,
              onChanged: (_) => setState(() {}),
              textInputAction: TextInputAction.search,
              autocorrect: false,
              enableSuggestions: false,
              enableIMEPersonalizedLearning: false,
              decoration: InputDecoration(
                isDense: true,
                labelText: text('筛选 DNS 记录', 'Filter DNS records'),
                prefixIcon: const Icon(Icons.search),
                suffixIcon: _search.text.isEmpty
                    ? null
                    : IconButton(
                        tooltip: text('清除筛选', 'Clear filter'),
                        onPressed: _clearSearch,
                        icon: const Icon(Icons.clear)),
              ),
            ),
          if (!empty || page.totalRetainedRecords > 0) ...[
            const SizedBox(height: 6),
            Text(text('显示 $matchCount / 共 ${page.totalRetainedRecords} 条',
                'Showing $matchCount of ${page.totalRetainedRecords} records')),
            Text(
                [
                  if (!page.complete)
                    text('已读取 ${_records.length} 条',
                        '${_records.length} loaded'),
                  targetTimestamp(context, page.snapshotUnixMs),
                ].join(' · '),
                style: Theme.of(context).textTheme.bodySmall),
          ],
          if (page.facts.retentionSaturated ||
              page.facts.bufferSnapshotsPartial)
            Text(text('记录可能因容量或采集范围而不完整，缺失不代表没有问题。',
                'Capacity or capture limits may leave records incomplete. Missing records do not establish an absence of problems.')),
          if (empty)
            ExperienceMessage(
                icon: Icons.manage_search,
                title: text('尚无保留的 DNS 记录', 'No retained DNS records'),
                body: _owned
                    ? text('在原应用访问后刷新这里的记录。',
                        'Use the original app, then reload the records.')
                    : text('核对 VPN 连接并在原应用访问后，再打开本页。',
                        'Check the VPN, use the original app, then reopen this page.')),
          if (_records.isNotEmpty && matchCount == 0)
            ExperienceMessage(
              icon: Icons.search_off,
              title: text('没有匹配的 DNS 记录', 'No matching DNS records'),
              action: TextButton(
                onPressed: _clearSearch,
                child: Text(text('清除筛选', 'Clear filter')),
              ),
            ),
        ],
        if (reviewable.isNotEmpty) ...[
          const SizedBox(height: 12),
          ExperienceSectionHeading(
              text('可审阅的近期失败', 'Recent failures available for review')),
        ],
      ]),
      if (reviewable.isNotEmpty) _recordList(reviewable, compact: true),
      if (reviewable.isNotEmpty && others.isNotEmpty)
        SliverList.list(children: [
          const SizedBox(height: 12),
          ExperienceSectionHeading(text('其他保留记录', 'Other retained records')),
        ]),
      if (others.isNotEmpty) _recordList(others),
      SliverList.list(children: [
        if (page != null && page.nextPageToken.isNotEmpty)
          TextButton(
              key: const Key('dns-records-more'),
              onPressed: _reading
                  ? null
                  : (() => _read(more: true)).withKeyboardDismissed,
              child: Text(text('读取更多历史', 'Read more history'))),
        const SizedBox(height: 24),
      ]),
    ];
    return Scaffold(
        appBar: AppBar(title: Text(text('DNS 解析记录', 'DNS records')), actions: [
          IconButton(
              key: const Key('dns-records-reload'),
              tooltip: text('重新读取记录', 'Reload records'),
              onPressed: _busy ? null : _read.withKeyboardDismissed,
              icon: const Icon(Icons.refresh))
        ]),
        body: SafeArea(
            child: ConnectionPageBody(
                controlsBuilder: widget.connectionControlsBuilder,
                localOperationInProgress: _acting || _reviewing || _beginning,
                child: ExperiencePageContent(
                    child: CustomScrollView(
                  key: const Key('dns-records-scroll'),
                  keyboardDismissBehavior:
                      ScrollViewKeyboardDismissBehavior.onDrag,
                  slivers: [
                    SliverPadding(
                      padding: NetPilotLayout.pagePadding,
                      sliver: SliverMainAxisGroup(slivers: slivers),
                    )
                  ],
                )))));
  }
}
