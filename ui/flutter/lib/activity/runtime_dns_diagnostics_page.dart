import 'dart:async';
import 'dart:math';
import 'package:flutter/material.dart';
import '../app/netpilot_theme.dart';
import 'activity_review_layout.dart';
import '../bridge/control_v1_transport.dart' show writePlatformClipboardText;
import '../bridge/models.dart';
import '../bridge/runtime_dns_models.dart';
import '../design/connection_controls.dart';
import '../design/experience_components.dart';
import 'target_evidence_presentation.dart';

enum _Lookup { all, failed, resolved, other }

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
    this.initialSearch = '',
    this.nowMs,
  });
  final DnsDiagnosticsClientPort client;
  final ProfileView profile;
  final String configurationRevision;
  final bool Function() isCurrentOwner;
  final ConnectionControlsBuilder connectionControlsBuilder;
  final Listenable? authority;

  /// A domain selected on Access is an exact, local filter, never a query.
  final String initialSearch;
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
  late final String _initialHost = widget.initialSearch
      .trim()
      .toLowerCase()
      .replaceFirst(RegExp(r'\.$'), '');
  late final _search = TextEditingController(text: _initialHost);
  final _scroll = ScrollController();
  final _detailPanel = GlobalKey();
  _Lookup _filter = _Lookup.all;
  DnsRetainedRecordView? _expanded;
  Timer? _resultCheck;
  int _checksRemaining = 0;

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
    _withdrawn = !_owned;
    _command = _client.retainedCommand;
    _receipt = _client.retainedReceipt;
    _cancelInitialRead = runAfterRouteTransition(context, () {
      setState(() => _waitingForEntrance = false);
      unawaited(_read());
      if (_command != null && _receipt?.terminal != true) {
        unawaited(_readTicket());
      }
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
    if (!_owned && !_withdrawn) {
      setState(() => _withdrawn = true);
    }
    _scheduleBoundary();
  }

  @override
  void didChangeAppLifecycleState(AppLifecycleState state) {
    _foreground = state == AppLifecycleState.resumed;
    if (mounted) setState(() {});
    _scheduleBoundary();
    _scheduleResultCheck();
  }

  @override
  void dispose() {
    _cancelInitialRead();
    _readEpoch++;
    _boundary?.cancel();
    _resultCheck?.cancel();
    _search.dispose();
    _scroll.dispose();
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

  void _showStart() {
    FocusManager.instance.primaryFocus?.unfocus();
    if (_scroll.hasClients && _scroll.offset > 0) _scroll.jumpTo(0);
  }

  Future<void> _read({bool more = false}) async {
    if (_reading) return;
    final previous = _page;
    final token = more ? previous?.nextPageToken : null;
    if (more && (token == null || token.isEmpty)) return;
    if (!more) _showStart();
    final epoch = ++_readEpoch;
    setState(() {
      _reading = true;
      _readError = null;
      if (_operationError == 'review_expired') _operationError = null;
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
        if (!more) {
          _records.clear();
          _expanded = null;
          if (value.totalRetainedRecords == 0) _filter = _Lookup.all;
        }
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
        5 => 'CNAME',
        15 => 'MX',
        16 => 'TXT',
        65 => 'HTTPS',
        0 => text('类型未知', 'Unknown type'),
        _ => 'TYPE$value',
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
                    title:
                        Text(text('重新解析这个域名？', 'Look up this domain again?')),
                    scrollable: true,
                    content: Column(
                        crossAxisAlignment: CrossAxisAlignment.start,
                        mainAxisSize: MainAxisSize.min,
                        children: [
                          Text(_profile.sourceName),
                          Text('${record.host} · ${_query(record.queryType)}'),
                          const SizedBox(height: 12),
                          Text(text('沿用当前配置，最多 4 次查询，最长 5 秒。成功后会更新 DNS 缓存。',
                              'Use this configuration for at most 4 exchanges and 5 seconds. Success updates the DNS cache.')),
                          const SizedBox(height: 8),
                          Text(text('记录过期或网络改变时将停止。完成后请回原应用重试。',
                              'The lookup stops if the record expires or the network changes. Retry in the original app afterwards.')),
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
                          child: Text(text('重新解析', 'Look up again'))),
                    ],
                  ))) ??
          false;
    } finally {
      if (mounted) setState(() => _reviewing = false);
    }
    if (!mounted || !accepted) return;
    // The reviewed row may have been many pages down. Bring the result
    // and its cancellation control into view before awaiting the host.
    _showStart();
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
        _checksRemaining = 2;
        _receipt = null;
        _beginning = true;
        _localTrackingClosed = false;
        _cancelRequested = false;
        _operationError = null;
      });
      _scheduleBoundary();
      final epoch = ++_ticketEpoch;
      try {
        final receipt = await _client.begin(command);
        if (mounted && identical(_command, command)) {
          _acceptReceipt(receipt, epoch);
        }
      } catch (_) {
        if (mounted && identical(_command, command)) {
          if (epoch == _ticketEpoch && _receipt?.terminal != true) {
            setState(() => _operationError = 'unknown');
          }
        }
      } finally {
        if (mounted && identical(_command, command)) {
          setState(() => _beginning = false);
          _scheduleBoundary();
          _scheduleResultCheck();
        }
      }
    } catch (_) {
      if (mounted) setState(() => _operationError = 'review_expired');
    }
  }

  // Poll only a previously accepted job, never send Begin twice. A lost
  // receipt needs the user's explicit check. Bound reads even if time stalls.
  void _scheduleResultCheck() {
    _resultCheck?.cancel();
    final command = _command;
    if (command == null ||
        _receipt?.disposition != 'running' ||
        _operationError != null ||
        _checksRemaining == 0 ||
        !_foreground ||
        _acting ||
        _beginning) {
      return;
    }
    final remaining = command.deadlineUnixMs - _now;
    final delay =
        _checksRemaining == 2 ? min(900, remaining + 100) : remaining + 100;
    _resultCheck = Timer(Duration(milliseconds: delay.clamp(100, 5100)), () {
      if (!mounted ||
          !identical(_command, command) ||
          !_foreground ||
          ModalRoute.of(context)?.isCurrent != true) {
        return;
      }
      _checksRemaining =
          command.deadlineUnixMs <= _now ? 0 : _checksRemaining - 1;
      unawaited(_readTicket());
    });
  }

  void _acceptReceipt(DnsRecoveryReceiptView receipt, int epoch) {
    // A delayed final Begin reply can arrive after a non-final status check.
    // Once terminal, even a failed or stale status read must not erase it.
    if (_receipt?.terminal == true ||
        (epoch != _ticketEpoch && !receipt.terminal)) {
      return;
    }
    setState(() {
      _receipt = receipt;
      _operationError = null;
    });
  }

  Future<void> _readTicket({bool cancel = false}) async {
    final command = _command;
    if (command == null ||
        _receipt?.terminal == true ||
        _acting ||
        cancel && _cancelRequested) {
      return;
    }
    _resultCheck?.cancel();
    final epoch = ++_ticketEpoch;
    setState(() {
      _acting = true;
      _operationError = null;
      if (cancel) _cancelRequested = true;
    });
    try {
      final receipt =
          cancel ? await _client.cancel(command) : await _client.query(command);
      if (mounted && identical(_command, command)) {
        _acceptReceipt(receipt, epoch);
      }
    } catch (_) {
      if (mounted &&
          identical(_command, command) &&
          _receipt?.terminal != true) {
        setState(() => _operationError = 'unknown');
      }
    } finally {
      if (mounted && identical(_command, command)) {
        setState(() => _acting = false);
        _scheduleBoundary();
        _scheduleResultCheck();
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
      setState(() => _operationError = 'finish_failed');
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
    _resultCheck?.cancel();
    final allowed = await showDialog<bool>(
            context: context,
            builder: (context) => connectionAwareDialog(context,
                controlsBuilder: widget.connectionControlsBuilder,
                child: AlertDialog(
                    scrollable: true,
                    title:
                        Text(text('停止跟踪这次解析？', 'Stop tracking this lookup?')),
                    content: Text(
                        '${command.host} · ${_query(command.queryType)}\n\n${text('仅移除本机记录。不会取消或重发查询，结果仍未知。这条记录无法再次重查。', 'Only the local entry is removed. The lookup is neither cancelled nor resent. Its outcome stays unknown and this record cannot be retried.')}'),
                    actions: [
                      TextButton(
                          onPressed: () => Navigator.pop(context, false),
                          child: Text(text('保留记录', 'Keep record'))),
                      FilledButton(
                          key: const Key('dns-close-local-confirm'),
                          onPressed: () => Navigator.pop(context, true),
                          child: Text(text('停止跟踪', 'Stop tracking')))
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

  _Lookup _category(DnsRetainedRecordView record) {
    final e = record.facts.event;
    if (e.contextState.isNotEmpty ||
        e.identityOmitted ||
        e.stage != 'completed') {
      return _Lookup.other;
    }
    return switch (e.outcome) {
      'resolved' => _Lookup.resolved,
      'response' when !e.addressesOmitted && e.addresses.isNotEmpty =>
        _Lookup.resolved,
      'failed' || 'no_address' => _Lookup.failed,
      _ => _Lookup.other,
    };
  }

  String _eventTitle(DnsRetainedRecordView record) {
    final e = record.facts.event;
    if (e.contextState.isNotEmpty) {
      return switch (e.contextState) {
        'network_changed' ||
        'source_changed' ||
        'source_revoked' ||
        'context_changed' =>
          text('网络或来源已变化', 'Source changed'),
        'cancelled' => text('查询已取消', 'Cancelled'),
        'deadline_exceeded' || 'timeout' => text('查询超时', 'Timed out'),
        _ => text('来源待确认', 'Source unconfirmed'),
      };
    }
    if (e.identityOmitted) return text('域名待确认', 'Unverified domain');
    if (e.stage != 'completed') return text('未记录结果', 'No result recorded');
    // Resolver exchanges emit "response". A successful address query and a
    // reply for another record type tell different stories.
    return switch (e.outcome) {
      'resolved' => text('已解析', 'Resolved'),
      'response' => _category(record) == _Lookup.resolved
          ? text('已解析', 'Resolved')
          : text('收到应答', 'Reply received'),
      'no_address' => text('无可用地址', 'No address'),
      'identity_unverified' => text('域名待确认', 'Unverified domain'),
      'host_recovered' => text('已识别域名', 'Domain identified'),
      'prepared' => text('地址已映射', 'Mapped'),
      'unresolved' => text('未识别域名', 'Unidentified domain'),
      'applied' => text('缓存已更新', 'Cache updated'),
      'not_applied' => text('缓存未更新', 'Cache unchanged'),
      'rejected' => text('未采用', 'Not applied'),
      'cancelled' => text('查询已取消', 'Cancelled'),
      'failed' => switch (e.failureKind) {
          'fake_ip_mapping_missing' =>
            text('虚拟地址无映射', 'Missing virtual IP mapping'),
          'timeout' || 'deadline_exceeded' => text('解析超时', 'Timed out'),
          'rcode_name_error' ||
          'name_not_found' ||
          'nxdomain' =>
            text('域名不存在', 'Name not found'),
          'rcode_refused' ||
          'connection_refused' =>
            text('请求被拒绝', 'Request refused'),
          'rcode_server_failure' => text('解析服务出错', 'DNS server failure'),
          'network_unreachable' => text('网络不可达', 'Network unreachable'),
          'no_address' => text('无可用地址', 'No address'),
          'ipv6_disabled' => text('IPv6 已停用', 'IPv6 disabled'),
          _ => text('解析失败', 'Lookup failed'),
        },
      _ => text('结果未知', 'Unknown outcome'),
    };
  }

  String _cache(String value) => switch (value) {
        'fresh' => text('缓存命中', 'Cache hit'),
        'stale' => text('缓存已过期', 'Cache expired'),
        'miss' => text('未命中缓存', 'Cache miss'),
        'not_checked' => text('未检查缓存', 'Cache not checked'),
        _ => text('未记录', 'Not recorded'),
      };

  String _phase(String value) => switch (value) {
        'dns_exchange' => text('配置的解析器', 'Configured resolver'),
        'dns_upstream' => text('上游查询', 'Upstream lookup'),
        'pre_match_mapping' => text('虚拟地址映射', 'Virtual IP mapping'),
        'pre_match_resolve' => text('匹配规则前解析', 'Before rule matching'),
        'pre_match_sniff' => text('域名识别', 'Domain detection'),
        'dns_recovery' => text('重新解析', 'DNS recheck'),
        _ => text('其他', 'Other'),
      };

  bool _matchesSearch(DnsRetainedRecordView record, String query) {
    final event = record.facts.event;
    if (query == _initialHost) {
      return !event.identityOmitted && record.host.toLowerCase() == query;
    }
    if (query == 'a') return record.queryType == 1;
    if (query == 'aaaa') return record.queryType == 28;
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
      _phase(record.phase),
      _eventTitle(record),
    ].any((field) => field.toLowerCase().contains(query));
  }

  void _clearSearch() {
    _showStart();
    setState(() {
      _search.clear();
      _filter = _Lookup.all;
      _expanded = null;
    });
  }

  String _operationHint(DnsRecoveryReceiptView? receipt) {
    if (_operationError == 'finish_failed') {
      return text('未能关闭记录，请重试。', 'Could not dismiss. Try again.');
    }
    if (_cancelRequested && receipt?.terminal != true) {
      return text(
          '已请求取消，等待确认。', 'Cancellation requested. Awaiting confirmation.');
    }
    if (_operationError == 'unknown' || receipt?.outcomeUnknown == true) {
      return text('未收到结果。可查看进度，查询不会重发。',
          'No confirmed result. Check the status without resending the lookup.');
    }
    if (receipt?.disposition == 'applied') {
      return text(
          '请回到原应用重试，确认能否访问。', 'Retry in the original app to check access.');
    }
    if (receipt?.terminal != true) {
      return _now >= _command!.deadlineUnixMs
          ? text('已到截止时间，请查看结果。', 'The deadline passed. Check the result.')
          : text('正在使用原配置的解析器。', 'Using the original configured resolver.');
    }
    return switch (receipt!.reasonCode) {
      'timeout' ||
      'deadline_exceeded' =>
        text('查询超时，未更新缓存。', 'Timed out. Cache unchanged.'),
      'source_revoked' || 'source_changed' || 'context_changed' => text(
          '网络或配置已变化，请刷新记录。',
          'Network or configuration changed. Refresh records.'),
      'unsupported_configuration' =>
        text('当前解析器不支持重查。', 'This resolver does not support rechecks.'),
      'budget_exhausted' => text('达到查询次数上限。', 'Query limit reached.'),
      'cache_changed' => text('已保留较新的缓存。', 'Newer cache entry preserved.'),
      'answer_not_applicable' =>
        text('应答无法用于更新缓存。', 'Reply unsuitable for caching.'),
      _ => text('DNS 缓存未变化。', 'DNS cache unchanged.'),
    };
  }

  Widget _operation() {
    final command = _command!;
    final receipt = _receipt;
    final done = receipt?.terminal == true;
    final expired = _now >= command.deadlineUnixMs;
    final title = switch (receipt?.disposition) {
      'applied' => text('DNS 缓存已更新', 'DNS cache updated'),
      'cancelled' => text('重查已结束', 'Recheck ended'),
      'not_applied' || 'rejected' => text('未更新 DNS 缓存', 'DNS cache unchanged'),
      _
          when _operationError == 'unknown' ||
              receipt?.outcomeUnknown == true ||
              expired =>
        text('重查结果待确认', 'Recheck outcome unconfirmed'),
      _ => text('正在重新解析', 'Looking up domain'),
    };
    final theme = Theme.of(context);
    final tone = receipt?.cacheApplied == true
        ? ExperienceTone.positive
        : done
            ? ExperienceTone.neutral
            : ExperienceTone.action;
    return Padding(
      padding: const EdgeInsets.only(bottom: 12),
      child: ExperienceSection(
        padding: const EdgeInsets.fromLTRB(16, 14, 16, 12),
        borderColor: tone.border(theme.colorScheme),
        child: Column(crossAxisAlignment: CrossAxisAlignment.start, children: [
          Row(children: [
            ExperienceIconTile(
                receipt?.cacheApplied == true
                    ? Icons.check_rounded
                    : Icons.dns_outlined,
                tone: tone),
            const SizedBox(width: 10),
            Expanded(
                child: Semantics(
                    liveRegion: true,
                    child: Text(title, style: theme.textTheme.titleMedium))),
            if (done) ...[
              const SizedBox(width: 8),
              FilledButton(
                  key: const Key('dns-recovery-finish'),
                  onPressed: _acting ? null : _finish,
                  child: Text(text('完成', 'Done'))),
            ],
          ]),
          const SizedBox(height: 10),
          Text('${command.host} · ${_query(command.queryType)}',
              style: theme.textTheme.titleSmall),
          if (command.profileId != _profile.id)
            Text(text('此次重查来自其他配置。',
                'This lookup belongs to another configuration.')),
          Text(_operationHint(receipt)),
          Padding(
            padding: const EdgeInsets.symmetric(vertical: 6),
            child: Text(
                [
                  if (receipt != null)
                    text(
                        '已查询 ${receipt.facts.exchangeAttempts} / ${command.facts.maxExchanges} 次',
                        '${receipt.facts.exchangeAttempts} of ${command.facts.maxExchanges} queries'),
                  if (!done)
                    text('截止 ${_time(command.deadlineUnixMs)}',
                        'Until ${_time(command.deadlineUnixMs)}'),
                  if (!done) text('应用重启后可能丢失记录', 'May be lost on app restart'),
                ].join(' · '),
                style: theme.textTheme.bodySmall
                    ?.copyWith(color: NetPilotTheme.graphMuted)),
          ),
          if (!done)
            Wrap(spacing: 8, runSpacing: 4, children: [
              FilledButton(
                  key: const Key('dns-recovery-query'),
                  onPressed: _acting ? null : _readTicket,
                  child: Text(_acting
                      ? text('正在确认', 'Checking')
                      : text('查看结果', 'Check result'))),
              if (!_cancelRequested)
                TextButton(
                    key: const Key('dns-recovery-cancel'),
                    onPressed: _acting ? null : () => _readTicket(cancel: true),
                    child: Text(text('取消重查', 'Cancel recheck'))),
              if (expired)
                TextButton(
                    key: const Key('dns-recovery-close-local'),
                    onPressed: _acting ? null : _closeLocalTracking,
                    child: Text(text('停止跟踪', 'Stop tracking'))),
            ]),
        ]),
      ),
    );
  }

  String _time(int unixMs) {
    final timestamp = targetTimestamp(context, unixMs);
    final snapshot = _page?.snapshotUnixMs;
    if (snapshot != null &&
        unixMs > 0 &&
        timestamp.split(' ').first ==
            targetTimestamp(context, snapshot).split(' ').first) {
      return timestamp.split(' ').last;
    }
    return timestamp;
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

  Widget _recordList(List<int> indices) =>
      SliverLayoutBuilder(builder: (context, constraints) {
        final paired = indices.length > 1 &&
            constraints.crossAxisExtent >= 664 &&
            MediaQuery.textScalerOf(context).scale(1) <= 1.3;
        return SliverList.builder(
          itemCount: paired ? (indices.length + 1) ~/ 2 : indices.length,
          itemBuilder: (context, position) {
            final first = paired ? position * 2 : position;
            final second = paired && first + 1 < indices.length
                ? indices[first + 1]
                : null;
            final index = indices[first];
            final expanded = _expanded;
            return Column(children: [
              if (second == null)
                _record(index)
              else
                Row(crossAxisAlignment: CrossAxisAlignment.start, children: [
                  Expanded(child: _record(index)),
                  const SizedBox(width: 12),
                  Expanded(child: _record(second)),
                ]),
              // Anchor to the original retained record, never the list position.
              if (expanded != null &&
                  (identical(expanded, _records[index]) ||
                      second != null && identical(expanded, _records[second])))
                _details(expanded),
            ]);
          },
        );
      });

  String _host(DnsRetainedRecordView r) =>
      r.facts.event.identityOmitted || r.host.isEmpty
          ? text('未记录域名', 'Domain not recorded')
          : r.host;

  Widget _record(int index) {
    final record = _records[index];
    final e = record.facts.event;
    final theme = Theme.of(context);
    final category = _category(record);
    final tone = switch (category) {
      _Lookup.resolved => ExperienceTone.positive,
      _Lookup.failed => ExperienceTone.error,
      _ => ExperienceTone.neutral,
    };
    final open = identical(_expanded, record);
    final hasAddress = !e.addressesOmitted && e.addresses.isNotEmpty;
    final showCopy = record.host.isNotEmpty && !e.identityOmitted;
    final canReview = _reviewEligible(record);
    final action = TextButton.icon(
      key: ValueKey('dns-review-$index'),
      onPressed: canReview && !_busy ? () => _review(record) : null,
      style: TextButton.styleFrom(
        minimumSize: const Size(48, 40),
        foregroundColor: NetPilotTheme.navigation,
        backgroundColor: NetPilotTheme.graphBlue,
        shape: const StadiumBorder(),
        padding: const EdgeInsets.symmetric(horizontal: 14),
      ),
      icon: const Icon(Icons.replay_rounded, size: 17),
      label: Text(text('重新解析', 'Recheck')),
    );
    final meta = Wrap(
        spacing: 7,
        runSpacing: 5,
        crossAxisAlignment: WrapCrossAlignment.center,
        children: [
          ExperienceStatusPill(
              label: _eventTitle(record), tone: tone, maxLines: 2),
          Text(
              [
                if (record.queryType != 0) _query(record.queryType),
                _time(record.endedUnixMs)
              ].join('  ·  '),
              style: theme.textTheme.bodySmall
                  ?.copyWith(color: NetPilotTheme.graphMuted)),
        ]);
    return Padding(
      key: ValueKey('dns-record-$index'),
      padding: const EdgeInsets.only(top: 9),
      child: ExperienceSection(
        radius: 20,
        borderColor: open ? NetPilotTheme.brandHighlight : Colors.transparent,
        child: Semantics(
          expanded: open,
          child: InkWell(
            key: ValueKey('dns-record-details-$index'),
            borderRadius: BorderRadius.circular(20),
            onTap: () {
              FocusManager.instance.primaryFocus?.unfocus();
              setState(() => _expanded = open ? null : record);
              if (!open) {
                WidgetsBinding.instance.addPostFrameCallback((_) {
                  final panel = _detailPanel.currentContext;
                  if (mounted &&
                      panel != null &&
                      identical(_expanded, record)) {
                    unawaited(Scrollable.ensureVisible(panel,
                        alignmentPolicy:
                            ScrollPositionAlignmentPolicy.keepVisibleAtEnd,
                        duration: ExperienceMotion.transition(context),
                        curve: ExperienceMotion.curve));
                  }
                });
              }
            },
            child: Padding(
              padding: const EdgeInsets.fromLTRB(14, 5, 12, 12),
              child: Column(
                  crossAxisAlignment: CrossAxisAlignment.stretch,
                  children: [
                    ConstrainedBox(
                      constraints: const BoxConstraints(minHeight: 46),
                      child: Row(children: [
                        const ExperienceIconTile(Icons.language_rounded,
                            tone: ExperienceTone.action, size: 29),
                        const SizedBox(width: 10),
                        Expanded(
                            child: Text(_host(record),
                                style: theme.textTheme.titleMedium?.copyWith(
                                    fontSize: 14.5,
                                    height: 1.3,
                                    fontWeight: FontWeight.w700))),
                        if (showCopy)
                          IconButton(
                            tooltip: text('复制域名', 'Copy hostname'),
                            constraints: const BoxConstraints(
                                minWidth: 48, minHeight: 48),
                            onPressed: () => _copyHost(record.host),
                            icon: const Icon(Icons.copy_rounded,
                                color: NetPilotTheme.graphMuted, size: 17),
                          ),
                        Icon(
                            open
                                ? Icons.expand_less_rounded
                                : Icons.expand_more_rounded,
                            color: NetPilotTheme.graphMuted,
                            size: 20),
                      ]),
                    ),
                    if (hasAddress) ...[
                      Row(children: [
                        const SizedBox(width: 5),
                        Icon(Icons.subdirectory_arrow_right_rounded,
                            size: 18,
                            color: category == _Lookup.resolved
                                ? NetPilotTheme.healthy
                                : NetPilotTheme.graphMuted),
                        const SizedBox(width: 9),
                        Expanded(
                            child: Text(e.addresses.first,
                                style: theme.textTheme.bodyMedium?.copyWith(
                                    fontWeight: FontWeight.w600,
                                    color: category == _Lookup.resolved
                                        ? NetPilotTheme.healthy
                                        : NetPilotTheme.graphInk))),
                        if (e.addresses.length > 1)
                          Text(' +${e.addresses.length - 1}',
                              style: theme.textTheme.labelMedium
                                  ?.copyWith(color: NetPilotTheme.navigation)),
                      ]),
                      const SizedBox(height: 10),
                    ],
                    if (!canReview)
                      meta
                    else
                      LayoutBuilder(
                          builder: (context, c) => c.maxWidth >= 344 &&
                                  MediaQuery.textScalerOf(context).scale(1) <=
                                      1.1
                              ? Row(children: [
                                  Expanded(child: meta),
                                  const SizedBox(width: 8),
                                  action
                                ])
                              : Wrap(
                                  alignment: WrapAlignment.spaceBetween,
                                  runSpacing: 5,
                                  spacing: 8,
                                  crossAxisAlignment: WrapCrossAlignment.center,
                                  children: [meta, action])),
                  ]),
            ),
          ),
        ),
      ),
    );
  }

  Widget _details(DnsRetainedRecordView record) {
    final e = record.facts.event;
    final theme = Theme.of(context);
    Widget pair(String label, String value) => Padding(
          padding: const EdgeInsets.symmetric(vertical: 4),
          child: Row(crossAxisAlignment: CrossAxisAlignment.start, children: [
            Expanded(
                flex: 3,
                child: Text(label,
                    style: theme.textTheme.bodySmall
                        ?.copyWith(color: NetPilotTheme.graphMuted))),
            const SizedBox(width: 12),
            Expanded(
                flex: 7, child: Text(value, style: theme.textTheme.bodyMedium)),
          ]),
        );
    return Padding(
      key: _detailPanel,
      padding: const EdgeInsets.only(top: 5),
      child: ExperienceSection(
        borderColor: Colors.transparent,
        padding: const EdgeInsets.fromLTRB(16, 12, 16, 4),
        child: Column(crossAxisAlignment: CrossAxisAlignment.start, children: [
          Text(_host(record), style: theme.textTheme.titleSmall),
          const SizedBox(height: 6),
          if (e.addressesOmitted)
            pair(text('地址', 'Address'), text('未完整记录', 'Incomplete record'))
          else if (e.addresses.isNotEmpty)
            pair(text('返回地址', 'Addresses'), e.addresses.join('\n')),
          pair(text('解析阶段', 'Stage'), _phase(record.phase)),
          if (record.queryType > 0)
            pair(text('类型', 'Type'), _query(record.queryType)),
          pair(text('记录时间', 'Recorded'),
              targetTimestamp(context, record.endedUnixMs)),
          if (e.elapsedNs.toInt() > 0)
            pair(text('耗时', 'Duration'),
                '${(e.elapsedNs.toInt() / 1000000).toStringAsFixed(1)} ms'),
          pair(text('当时缓存', 'Cache at capture'), _cache(e.cacheState)),
          if (e.cacheValidUntilUnixMs.toInt() > 0)
            pair(text('有效至', 'Valid until'),
                targetTimestamp(context, e.cacheValidUntilUnixMs.toInt())),
          if (e.responseTtlKnown)
            pair(text('最短 TTL', 'Min TTL'), '${e.responseMinTtlSeconds} s'),
          if (_category(record) == _Lookup.failed && !_reviewEligible(record))
            Padding(
                padding: const EdgeInsets.symmetric(vertical: 5),
                child: Text(
                    text('仅同一配置和网络下，部分失败记录可在 30 秒内重查。',
                        'Only eligible failures on the same network and configuration can be rechecked within 30 seconds.'),
                    style: theme.textTheme.bodySmall
                        ?.copyWith(color: NetPilotTheme.graphMuted))),
          ExpansionTile(
            key: ObjectKey(record),
            shape: const Border(),
            collapsedShape: const Border(),
            tilePadding: EdgeInsets.zero,
            title: Text(text('技术详情', 'Technical details'),
                style: theme.textTheme.titleSmall
                    ?.copyWith(color: NetPilotTheme.navigation)),
            children: [
              pair(text('采集阶段', 'Phase'), record.phase),
              if (record.failureKind.isNotEmpty)
                pair(text('原因代码', 'Reason'), record.failureKind),
              if (e.contextState.isNotEmpty)
                pair(text('来源状态', 'Context'), e.contextState),
              pair(text('配置版本', 'Revision'),
                  record.facts.reportScope.configurationRevision),
              pair(text('来源网络', 'Network'), e.source.networkContextId),
              pair(text('解析来源', 'Resolver ID'), e.source.dnsContextId),
              pair(text('操作编号', 'Operation ID'), record.operationId),
            ],
          ),
        ]),
      ),
    );
  }

  Widget _filters(Map<_Lookup, int> counts) {
    final theme = Theme.of(context);
    final field = Material(
      color: Colors.white,
      borderRadius: BorderRadius.circular(18),
      child: TextField(
        key: const Key('dns-diagnostics-search'),
        controller: _search,
        onChanged: (_) => setState(() => _expanded = null),
        onSubmitted: (_) => _showStart(),
        textInputAction: TextInputAction.search,
        autocorrect: false,
        enableSuggestions: false,
        enableIMEPersonalizedLearning: false,
        style: theme.textTheme.bodyMedium?.copyWith(fontSize: 14),
        decoration: InputDecoration(
          filled: false,
          hintText: text('搜索域名、IP 或类型', 'Search domain, IP or type'),
          hintMaxLines: 1,
          isDense: true,
          prefixIcon: const Icon(Icons.search_rounded, size: 20),
          enabledBorder: OutlineInputBorder(
              borderRadius: BorderRadius.circular(18),
              borderSide: BorderSide.none),
          focusedBorder: OutlineInputBorder(
              borderRadius: BorderRadius.circular(18),
              borderSide: const BorderSide(color: NetPilotTheme.brand)),
          suffixIcon: _search.text.isEmpty
              ? null
              : IconButton(
                  tooltip: text('清除筛选', 'Clear filter'),
                  onPressed: _clearSearch,
                  icon: const Icon(Icons.close_rounded, size: 18)),
        ),
      ),
    );
    Widget chip(_Lookup group) {
      final label = switch (group) {
        _Lookup.all => text('全部', 'All'),
        _Lookup.failed => text('未解析', 'Failed'),
        _Lookup.resolved => text('已解析', 'Resolved'),
        _Lookup.other => text('其他', 'Other'),
      };
      final selected = group == _filter;
      return Semantics(
        selected: selected,
        child: TextButton(
          key: ValueKey('dns-filter-${group.name}'),
          onPressed: () {
            FocusManager.instance.primaryFocus?.unfocus();
            setState(() {
              _filter = selected ? _Lookup.all : group;
              _expanded = null;
            });
          },
          style: TextButton.styleFrom(
            padding: const EdgeInsets.symmetric(horizontal: 12, vertical: 6),
            minimumSize: const Size(48, 34),
            backgroundColor: selected ? NetPilotTheme.engineNavy : Colors.white,
            foregroundColor: selected ? Colors.white : NetPilotTheme.graphMuted,
            textStyle: theme.textTheme.labelMedium
                ?.copyWith(fontWeight: FontWeight.w700),
            shape: const StadiumBorder(),
          ),
          child: Text('$label ${counts[group] ?? 0}'),
        ),
      );
    }

    final chips = Wrap(spacing: 6, children: [
      for (final group in _Lookup.values)
        if (group == _Lookup.all ||
            group == _filter ||
            counts.containsKey(group))
          chip(group),
    ]);
    final hasChoices = counts.length > 2 || _filter != _Lookup.all;
    if (!hasChoices) return field;
    return LayoutBuilder(
        builder: (context, c) => c.maxWidth >= 744 &&
                MediaQuery.textScalerOf(context).scale(1) <= 1.15
            ? Row(children: [
                Expanded(child: field),
                const SizedBox(width: 16),
                Flexible(
                    child:
                        Align(alignment: Alignment.centerRight, child: chips))
              ])
            : Column(
                crossAxisAlignment: CrossAxisAlignment.start,
                children: [field, const SizedBox(height: 4), chips]));
  }

  Widget _overview(DnsEvidencePageView? page) {
    final theme = Theme.of(context);
    return Padding(
      padding: const EdgeInsets.only(bottom: 10),
      child: Row(children: [
        const Icon(Icons.description_outlined,
            color: NetPilotTheme.graphMuted, size: 16),
        const SizedBox(width: 6),
        Expanded(
            child: Text(_profile.sourceName,
                overflow: TextOverflow.ellipsis,
                maxLines: 1,
                style: theme.textTheme.labelLarge
                    ?.copyWith(color: NetPilotTheme.graphMuted))),
        if (page != null)
          Expanded(
              child: Text(targetTimestamp(context, page.snapshotUnixMs),
                  textAlign: TextAlign.end,
                  style: theme.textTheme.bodySmall
                      ?.copyWith(color: NetPilotTheme.graphMuted))),
      ]),
    );
  }

  Widget _refreshFailure({bool more = false}) => Padding(
        padding: const EdgeInsets.symmetric(vertical: 8),
        child: ActivityEmptyState(
          icon: Icons.sync_problem_rounded,
          title: more
              ? text('无法加载更多记录', 'Could not load more records')
              : text('无法刷新解析记录', 'Could not refresh records'),
          body: _page == null
              ? text(
                  '请检查 VPN 和当前配置。', 'Check the VPN and selected configuration.')
              : text(
                  '已保留上次读取的记录。', 'Previously loaded records are still shown.'),
          action: FilledButton.tonal(
              key: const Key('dns-records-retry'),
              onPressed: _busy ? null : () => _read(more: more),
              child: Text(text('重试', 'Try again'))),
        ),
      );

  @override
  Widget build(BuildContext context) {
    final page = _page;
    final query = _search.text.trim().toLowerCase();
    final reviewable = <int>[], others = <int>[];
    final counts = <_Lookup, int>{};
    for (final (i, record) in _records.indexed) {
      if (query.isNotEmpty && !_matchesSearch(record, query)) continue;
      final kind = _category(record);
      counts[_Lookup.all] = (counts[_Lookup.all] ?? 0) + 1;
      counts[kind] = (counts[kind] ?? 0) + 1;
      if (_filter != _Lookup.all && kind != _filter) continue;
      (_reviewEligible(record) ? reviewable : others).add(i);
    }
    final matchCount = reviewable.length + others.length;
    final more = page != null && page.nextPageToken.isNotEmpty;
    final empty = page != null &&
        page.totalRetainedRecords == 0 &&
        !_reading &&
        _readError == null;
    final slivers = <Widget>[
      SliverList.list(children: [
        if (_command != null) _operation(),
        if (_operationError == 'review_expired') ...[
          ExperienceMessage(
              icon: Icons.info_outline,
              title: text('此记录已不可重查', 'Recheck no longer available'),
              body: text('记录已过期或配置已变化。请刷新记录。',
                  'Record expired or configuration changed. Refresh records.')),
          const SizedBox(height: 10),
        ],
        if (_localTrackingClosed) ...[
          Text(text('已停止跟踪，未取消或重发查询，结果仍未知。',
              'Tracking stopped. No cancellation or retry was sent. The result remains unknown.')),
          const SizedBox(height: 10),
        ],
        _overview(page),
        if (!_owned && !empty) ...[
          ExperienceMessage(
              icon: Icons.history,
              title: text('仅显示历史记录', 'History only'),
              body: _command == null
                  ? text('确认 VPN 和配置后重新打开本页。',
                      'Check the VPN and profile, then reopen this page.')
                  : text('仍可查看原重查结果。请确认 VPN 和配置后重新打开本页。',
                      'You can still check the existing result. Check the VPN and profile, then reopen this page.')),
          const SizedBox(height: 10),
        ],
        if ((_waitingForEntrance || _reading) && page == null)
          ExperienceLoadFeedback(
              label: text('正在读取 DNS 记录', 'Reading DNS records')),
        if (_readError == 'first') _refreshFailure(),
        if (page != null) ...[
          if (_records.isNotEmpty || query.isNotEmpty) _filters(counts),
          if (!empty) ...[
            const SizedBox(height: 7),
            Wrap(
                spacing: 8,
                runSpacing: 4,
                crossAxisAlignment: WrapCrossAlignment.center,
                children: [
                  if (query.isNotEmpty && query == _initialHost)
                    Text(text('完整域名匹配', 'Exact match'),
                        style: Theme.of(context)
                            .textTheme
                            .labelMedium
                            ?.copyWith(color: NetPilotTheme.navigation)),
                  Text(
                      text('显示 $matchCount / 共 ${page.totalRetainedRecords} 条',
                          'Showing $matchCount of ${page.totalRetainedRecords} records'),
                      style: Theme.of(context)
                          .textTheme
                          .bodySmall
                          ?.copyWith(color: NetPilotTheme.graphMuted)),
                  if (!page.complete)
                    Text(
                        text('已加载 ${_records.length} 条',
                            '${_records.length} loaded'),
                        style: Theme.of(context)
                            .textTheme
                            .bodySmall
                            ?.copyWith(color: NetPilotTheme.graphMuted)),
                ]),
          ],
          if (page.facts.retentionSaturated ||
              page.facts.bufferSnapshotsPartial)
            Text(text('受采集或容量限制，部分记录可能缺失。',
                'Capture or storage limits may leave gaps.')),
          if (_reading && _readError == null)
            ExperienceProgressSlot(
                busy: true, label: text('正在读取记录', 'Loading records')),
          if (empty || matchCount == 0) const SizedBox(height: 12),
          if (empty)
            ActivityEmptyState(
              icon: Icons.manage_search_rounded,
              title: text('暂无 DNS 记录', 'No DNS records yet'),
              body: _owned
                  ? text('在原应用打开网站后，刷新这里的记录。',
                      'Open a site in the original app, then refresh here.')
                  : text('请先连接 VPN，再打开网站查看解析记录。',
                      'Connect the VPN and open a site to capture lookups.'),
              action: !_owned && Navigator.canPop(context)
                  ? TextButton(
                      key: const Key('dns-back-when-inactive'),
                      onPressed: () => Navigator.maybePop(context),
                      child: Text(text('返回', 'Go back')))
                  : FilledButton.tonal(
                      onPressed: () => _read(),
                      child: Text(text('刷新记录', 'Refresh records'))),
            )
          else if (!_reading && matchCount == 0 && _readError != 'more')
            ActivityEmptyState(
                icon: Icons.search_off,
                title: more
                    ? text('已加载的记录中没有匹配项', 'No matches in loaded records')
                    : text('没有匹配的 DNS 记录', 'No matching DNS records'),
                action: TextButton(
                    onPressed: _clearSearch,
                    child: Text(text('清除筛选', 'Clear filter')))),
        ],
      ]),
      if (matchCount > 0) _recordList([...reviewable, ...others]),
      if (_readError == 'more')
        SliverToBoxAdapter(child: _refreshFailure(more: true))
      else if (more)
        SliverToBoxAdapter(
            child: Padding(
                padding: const EdgeInsets.symmetric(vertical: 8),
                child: TextButton(
                    key: const Key('dns-records-more'),
                    onPressed: _busy
                        ? null
                        : (() => _read(more: true)).withKeyboardDismissed,
                    child: Text(_reading
                        ? text('加载中…', 'Loading…')
                        : text('加载更多记录', 'Load more records'))))),
    ];
    return Scaffold(
      appBar:
          activityReviewBar(context, text('DNS 解析', 'DNS lookups'), actions: [
        IconButton(
            key: const Key('dns-records-reload'),
            tooltip: text('刷新记录', 'Refresh records'),
            onPressed: _busy ? null : _read.withKeyboardDismissed,
            icon: const Icon(Icons.refresh_rounded)),
      ]),
      body: SafeArea(
          child: ConnectionPageBody(
        controlsBuilder: widget.connectionControlsBuilder,
        localOperationInProgress: _acting || _reviewing || _beginning,
        child: ExperiencePageContent(
            child: CustomScrollView(
          controller: _scroll,
          key: const Key('dns-records-scroll'),
          keyboardDismissBehavior: ScrollViewKeyboardDismissBehavior.onDrag,
          slivers: [
            SliverPadding(
                padding: activityReviewPadding(context),
                sliver: SliverMainAxisGroup(slivers: slivers)),
          ],
        )),
      )),
    );
  }
}
