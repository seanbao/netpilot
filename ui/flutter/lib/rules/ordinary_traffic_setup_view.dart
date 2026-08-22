part of 'enhancement_grants_page.dart';

pb.EnhancementGrantRuleChoice? _ordinaryChoice(
        pb.ReadEnhancementGrantChoicesResponse? page) =>
    page?.rules
        .where((r) => r.ruleSpace == 'main' && r.kind.toUpperCase() == 'MATCH')
        .singleOrNull;

extension _OrdinaryTrafficSetup on _EnhancementGrantsPageState {
  void _returnFromOrdinarySetup() {
    final finish = widget.onOrdinarySetupFinished;
    if (finish != null &&
        (_busy ||
            _pending ||
            !_current ||
            ModalRoute.isCurrentOf(context) == false)) {
      return;
    }
    if (!_ordinarySetupSaved) finish?.call();
    Navigator.of(context).maybePop();
  }

  Widget _savedOrdinarySetupPage() {
    final t = context.t;
    final zh = t.isZh;
    return Scaffold(
      appBar: AppBar(title: Text(t.automaticRerouting)),
      body: Column(children: [
        if (widget.connectionControlsBuilder case final controls?)
          controls(context, localOperationInProgress: _busy, compact: true),
        Expanded(
          child: Align(
            alignment: Alignment.topCenter,
            child: ConstrainedBox(
              constraints: const BoxConstraints(maxWidth: 680),
              child: ListView(
                padding: const EdgeInsets.all(20),
                children: [
                  ExperienceMessage(
                    icon: Icons.check_circle_outline,
                    tone: ExperienceTone.positive,
                    title: zh ? '已保存自动换线规则' : 'Automatic rerouting rules saved',
                    body: zh
                        ? '符合已授权规则的新 TCP 连接可以尝试备用线路。回到线路图，可以查看实际走过的线路。'
                        : 'New TCP connections matching the approved rules may try another path. The map shows the paths your connections actually used.',
                    action: FilledButton(
                      key: const Key('ordinary-guide-finish'),
                      onPressed: _busy || _pending || !_current
                          ? null
                          : _returnFromOrdinarySetup,
                      child: Text(zh ? '返回线路图' : 'Back to the map'),
                    ),
                  ),
                ],
              ),
            ),
          ),
        ),
      ]),
    );
  }

  List<String> get _ordinaryGroupNames => [
        for (final group
            in _groups?.groups ?? <pb.EnhancementGrantGroupChoice>[])
          if (group.effectiveMemberCount > 0 &&
              !const {'GLOBAL', 'DIRECT', 'REJECT', 'PASS', 'COMPATIBLE'}
                  .contains(group.name.toUpperCase()))
            group.name
      ];

  bool _usesDailyRuleSelection(pb.EnhancementGrantRuleChoice fallback,
          {required bool hasOptions, required bool hasDefaultPermissions}) =>
      hasOptions ||
      widget.suggestedRule != null ||
      (widget.onOrdinarySetupFinished != null &&
          !hasDefaultPermissions &&
          (fallback.originalAdapter != 'DIRECT' ||
              _ordinaryGroupNames.isNotEmpty));

  Future<void> _chooseOrdinaryBackup() async {
    final epoch = _readEpoch;
    final choice = await _pickOrdinaryBackup(context,
        groups: _ordinaryGroupNames, selected: _otherGroups.singleOrNull);
    final name = choice?.group;
    if (!mounted ||
        epoch != _readEpoch ||
        _busy ||
        !_sourceCurrent ||
        _snapshotStale ||
        !_mayReview ||
        _ordinaryPaused ||
        name == null ||
        !_ordinaryGroupNames.contains(name) ||
        _selectedRule == null) {
      return;
    }
    _changePermission(() {
      _otherGroups
        ..clear()
        ..add(name);
      _directToProxy = true;
    });
    await _preview();
  }

  Widget _ordinaryPage() {
    final t = context.t;
    final zh = t.isZh;
    String s(String cn, String en) => zh ? cn : en;
    final guided = widget.onOrdinarySetupFinished != null;
    if (guided && _ordinarySetupSaved && _current) {
      return _savedOrdinarySetupPage();
    }
    final desired = _desired;
    final slots = desired == null
        ? <pb.EnhancementGrantSlot>[]
        : ordinaryTrafficSlots(desired);
    final rule = _ordinaryChoice(_choices);
    final readLabel = _snapshotStale
        ? s('重新读取线路', 'Read paths again')
        : s('读取可用线路', 'Read available paths');
    final slot = slots.singleOrNull;
    final managed = slot != null &&
        desired != null &&
        currentOrdinaryPermission(slot, desired, _nowMs) &&
        (rule == null || ordinaryBindingMatches(slot.record.scope.rule, rule));
    final direct = rule?.originalAdapter == 'DIRECT';
    final names = _ordinaryGroupNames;
    final review = _review;
    final snapshot = _reviewSnapshot;
    final canConfirm = review != null &&
        snapshot != null &&
        _choices != null &&
        slots.isEmpty &&
        !_ordinaryPaused &&
        _sourceCurrent &&
        !_snapshotStale &&
        !_deadlineElapsed &&
        _sameKnownReviewDraft(snapshot, _previewDraft(_choices!)) &&
        !_busy &&
        _mayReview;
    final options = rule == null
        ? <pb.EnhancementGrantRuleChoice>[]
        : _dailyRules.where((r) => selectableDailyRule(r, rule)).toList();
    if (desired != null &&
        rule != null &&
        _choices != null &&
        !_snapshotStale &&
        _usesDailyRuleSelection(rule,
            hasOptions: options.isNotEmpty,
            hasDefaultPermissions: slots.isNotEmpty)) {
      return _DailyRuleSelection(
          key: ValueKey((_readEpoch, _sourceAuthority, rule.ruleFingerprint)),
          owner: this,
          desired: desired,
          choices: _choices!,
          fallback: rule,
          groups: names,
          options: options,
          retained: _dailyRules
              .where((r) =>
                  r.bindingOrdinal != rule.bindingOrdinal &&
                  !selectableDailyRule(r, rule))
              .toList());
    }
    final title = guided
        ? s('第 3 步 · 确认选择', 'Step 3 · Confirm your choices')
        : t.automaticRerouting;
    return Scaffold(
        appBar: AppBar(title: Text(title)),
        body: Column(children: [
          if (widget.connectionControlsBuilder case final controls?)
            controls(context, localOperationInProgress: _busy, compact: true),
          Expanded(
              child: Align(
                  alignment: Alignment.topCenter,
                  child: ConstrainedBox(
                      constraints: const BoxConstraints(maxWidth: 680),
                      child: ListView(
                          padding: const EdgeInsets.all(20),
                          children: [
                            ExperienceMessage(
                              icon: Icons.alt_route_rounded,
                              tone: ExperienceTone.action,
                              title: widget.profileName,
                              body: guided
                                  ? s('核对默认规则可以使用的线路。授权后，未命中前面 YAML 规则的新 TCP 连接才可换线。',
                                      'Review the paths for the default rule. Approval lets new TCP connections that miss the earlier YAML rules switch paths.')
                                  : s('此处授权适用于命中默认规则的新 TCP 连接。专用出口、内网和拒绝规则按原有优先级执行。',
                                      'This permission covers new TCP connections reaching the default rule. Specific exits, local traffic and blocks follow the original priorities.'),
                            ),
                            const SizedBox(height: 16),
                            if (_pending)
                              TargetOperationPendingCard(
                                  coordinator: widget.operations,
                                  connectionControlsBuilder:
                                      widget.connectionControlsBuilder),
                            if (_busy) const LinearProgressIndicator(),
                            if (_error != null)
                              _errorFeedback('ordinary-routing-error'),
                            if (_outcome != null)
                              Text(_outcome!,
                                  key: const Key('ordinary-routing-outcome')),
                            if (managed) ...[
                              Text(
                                  s('自动选路授权已保存',
                                      'Automatic routing permission saved'),
                                  style:
                                      Theme.of(context).textTheme.titleMedium),
                              Text(slot.record.permissions.proxyToDirect
                                  ? s('可用出口：${slot.record.scope.rule.originalAdapter}、直连。',
                                      'Allowed paths: ${slot.record.scope.rule.originalAdapter} and direct.')
                                  : s('可用出口：直连、${slot.record.permissions.otherGroups.single.name}。',
                                      'Allowed paths: direct and ${slot.record.permissions.otherGroups.single.name}.')),
                              const SizedBox(height: 8),
                              if (_ordinaryPaused && !_snapshotStale)
                                Text(s('当前选路策略已暂停自动调整。可在选路设置中恢复。',
                                    'Automatic adjustments are paused in routing settings.')),
                              if (!_ordinaryCatalogRead || _snapshotStale)
                                Text(s('点“$readLabel”核对这条授权现在允许使用的线路。',
                                    'Choose “$readLabel” to check the paths this permission covers.')),
                              Text(s('关闭后撤销这条默认规则的授权。其他单独保存的设置仍按各自范围执行。',
                                  'Turning this off revokes this default-rule permission. Separate settings retain their own scopes.')),
                              Align(
                                alignment: AlignmentDirectional.centerStart,
                                child: OutlinedButton(
                                  key: const Key('ordinary-routing-disable'),
                                  onPressed: !_busy && _current && _mayReview
                                      ? () => _revokeSavedSlot(slot)
                                      : null,
                                  child: Text(s('关闭普通流量自动选路',
                                      'Turn off for default traffic')),
                                ),
                              ),
                            ] else if (slots.isNotEmpty)
                              Text(s('此配置已有默认规则授权需要单独管理。请在授权详情中查看或重新审阅。',
                                  'This profile has an existing default-rule permission. Open its details to inspect or review it.'))
                            else if (!_busy &&
                                _error == null &&
                                (!_ordinaryCatalogRead || _snapshotStale))
                              Text(_snapshotStale
                                  ? s('线路信息需要更新。点“重新读取线路”，再核对可以使用的线路。',
                                      'The path information needs an update. Read the paths again before confirming.')
                                  : s('点“读取可用线路”开始核对。如果 VPN 还没连接这份配置，请先连接。',
                                      'Read the available paths to get started. If the VPN is using another profile or is disconnected, connect with this profile first.'))
                            else if (!_busy && _error == null && rule == null)
                              Text(s('当前配置没有可确认的普通兜底出口，继续按原规则连接。',
                                  'No eligible default route was found. Connections follow the original rules.'))
                            else if (rule != null) ...[
                              Text(
                                  s('配置中的默认出口：${rule.originalAdapter}',
                                      'Default route in this profile: ${rule.originalAdapter}'),
                                  style:
                                      Theme.of(context).textTheme.titleMedium),
                              const SizedBox(height: 12),
                              if (direct) ...[
                                Text(s('选择直连表现不佳时允许使用的代理组。经代理连接时，该代理能看到连接目标。',
                                    'Choose the proxy group allowed when direct access performs poorly. The proxy can see the destination of those connections.')),
                                if (names.isNotEmpty)
                                  _OrdinaryBackupButton(
                                      key: const Key('ordinary-routing-backup'),
                                      group: _otherGroups.singleOrNull,
                                      onPressed: !_busy &&
                                              _mayReview &&
                                              !_snapshotStale &&
                                              !_ordinaryPaused
                                          ? _chooseOrdinaryBackup
                                          : null)
                                else
                                  Text(s('没有可用的备用代理组。',
                                      'No eligible backup group is available.')),
                              ] else
                                Text(s(
                                    '可选线路：${rule.originalAdapter} 和直连。直连时，网站可能看到当前网络的公网 IP。',
                                    'Available paths: ${rule.originalAdapter} and direct. A direct connection may expose your network’s public IP to the site.')),
                              const SizedBox(height: 8),
                              Text(s(
                                  'NetPilot 根据当前网络上同一目标的连接和传输表现，为后续新 TCP 连接选择线路。已有连接继续原路。',
                                  'NetPilot uses connection and transfer evidence for the same destination and network to select paths for new TCP connections. Existing connections stay on their path.')),
                              if (_ordinaryPaused)
                                Text(s('当前选路策略已关闭。请先在选路设置中开启。',
                                    'Routing is switched off in the current policy. Enable it in routing settings first.')),
                              const SizedBox(height: 12),
                              Align(
                                alignment: AlignmentDirectional.centerStart,
                                child: FilledButton(
                                  key: const Key('ordinary-routing-enable'),
                                  onPressed: canConfirm
                                      ? () {
                                          if (!identical(_review, review) ||
                                              _deadlineElapsed ||
                                              !_sourceCurrent ||
                                              !_sameKnownReviewDraft(snapshot,
                                                  _previewDraft(_choices!))) {
                                            return;
                                          }
                                          _submit(pb.ExecuteRequest(
                                              confirmEnhancementGrant: pb
                                                  .ConfirmEnhancementGrantRequest(
                                                      profileId:
                                                          widget.profileId,
                                                      reviewId: review.reviewId,
                                                      reviewSha256:
                                                          review.reviewSha256,
                                                      expectedCollectionRevision:
                                                          review
                                                              .collectionRevision,
                                                      expectedSlotRevision:
                                                          review
                                                              .slotRevision)));
                                        }
                                      : null,
                                  child: Text(s('允许并开启', 'Allow and enable')),
                                ),
                              ),
                            ],
                            const SizedBox(height: 8),
                            if (guided && slots.isEmpty)
                              Text(t.reopenAutomaticRerouting),
                            Wrap(
                              spacing: 8,
                              runSpacing: 4,
                              children: [
                                TextButton(
                                    key: const Key('ordinary-routing-refresh'),
                                    onPressed:
                                        !_busy && _current ? _load : null,
                                    child: Text(readLabel)),
                                if (slots.isEmpty && (rule != null || guided))
                                  TextButton(
                                      onPressed: _busy || (guided && _pending)
                                          ? null
                                          : _returnFromOrdinarySetup,
                                      child: Text(guided
                                          ? t.keepYamlForNow
                                          : s('按原配置使用',
                                              'Use original routing'))),
                                if (widget.openAdvanced != null)
                                  TextButton(
                                      onPressed: _busy || !_current
                                          ? null
                                          : () async {
                                              await widget.openAdvanced!();
                                              if (_current) await _load();
                                            },
                                      child: Text(s('管理其他授权',
                                          'Manage other permissions'))),
                              ],
                            ),
                          ])))),
        ]));
  }
}
