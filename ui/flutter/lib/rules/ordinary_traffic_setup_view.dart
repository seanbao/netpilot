part of 'enhancement_grants_page.dart';

pb.EnhancementGrantRuleChoice? _ordinaryChoice(
        pb.ReadEnhancementGrantChoicesResponse? page) =>
    page?.rules
        .where((r) => r.ruleSpace == 'main' && r.kind.toUpperCase() == 'MATCH')
        .singleOrNull;

extension _OrdinaryTrafficSetup on _EnhancementGrantsPageState {
  bool get _scopedUDPActive {
    final status = _runtimeStatus;
    return status != null &&
        status.installed &&
        status.current &&
        status.validUntilUnixMs > _nowMs &&
        status.udpEnabled;
  }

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

  // Show grants only after a current readback. A local checkbox or a draft
  // does not prove that an authorization was stored.
  List<pb.EnhancementGrantRecord> _savedOrdinaryRules() {
    final desired = _desired;
    if (desired == null ||
        desired.profileId != widget.profileId ||
        !_ordinaryCatalogRead ||
        !_sourceCurrent ||
        _snapshotStale ||
        _busy ||
        _error != null) {
      return const [];
    }
    final byOrdinal = {
      for (final rule in _dailyRules) rule.bindingOrdinal: rule
    };
    final now = _nowMs;
    return [
      for (final slot in desired.slots)
        if (slot.profileId == desired.profileId &&
            currentOrdinaryPermission(slot, desired, now))
          if (byOrdinal[slot.record.scope.rule.bindingOrdinal] case final rule?
              when dailyBindingMatches(slot.record.scope.rule, rule))
            slot.record,
    ];
  }

  Widget _savedOrdinarySetupPage() {
    final t = context.t;
    final zh = t.isZh;
    final policy = widget.currentPolicyName?.trim();
    final rules = _savedOrdinaryRules();
    final saved = _SelectionIntro(
      saved: true,
      profile: widget.profileName,
      title: zh ? '换线授权已保存' : 'Rerouting permission saved',
      summary: _scopedUDPActive
          ? zh
              ? '符合所选规则的新 TCP 连接和符合条件的新 UDP/QUIC 会话可尝试备用线路。实际换线会显示在线路图。'
              : 'Matching new TCP connections and eligible new UDP/QUIC sessions may try other paths. Look for switches on the map.'
          : zh
              ? '符合所选规则的新 TCP 连接可尝试备用线路。实际换线会显示在线路图。'
              : 'New TCP connections matching these rules may try other paths. Look for switches on the map.',
    );
    final options = [
      if (policy != null && policy.isNotEmpty)
        AtlasEntry(
          buttonKey: const Key('ordinary-guide-open-policy'),
          icon: Icons.tune_rounded,
          accent: NetPilotTheme.selectedRoute,
          title: zh ? '排序偏好 · $policy' : 'Ranking · $policy',
          description: zh ? '调整线路的优先顺序' : 'Adjust how paths are ranked',
          onPressed: _busy || _pending ? null : widget.onOpenRoutingPolicy,
        ),
      if (widget.onOpenAppScope != null)
        AtlasEntry(
          buttonKey: const Key('ordinary-guide-open-app-scope'),
          icon: Icons.apps_outlined,
          title: t.appScopeTitle,
          description: zh ? '选择哪些应用使用 VPN' : 'Choose which apps use the VPN',
          onPressed: _busy || _pending ? null : widget.onOpenAppScope,
        ),
    ];
    return Scaffold(
      appBar: AppBar(title: Text(t.automaticRerouting)),
      body: Column(children: [
        if (widget.connectionControlsBuilder case final controls?)
          controls(context, localOperationInProgress: _busy, compact: true),
        Expanded(
          child: ExperiencePageContent(
            child: ListView.builder(
              padding: NetPilotLayout.pagePadding,
              itemCount: rules.length + 1,
              itemBuilder: (context, index) {
                if (index > 0) return _SavedOrdinaryRule(rules[index - 1]);
                return Column(
                  crossAxisAlignment: CrossAxisAlignment.stretch,
                  children: [
                    if (options.isEmpty)
                      saved
                    else
                      RoutingColumns(
                        primary: saved,
                        secondary: LayoutBuilder(
                            builder: (context, constraints) =>
                                AtlasPageLayout(constraints.maxWidth)
                                    .group(context, options)),
                      ),
                    if (rules.isNotEmpty) ...[
                      const SizedBox(height: 16),
                      ExperienceSectionHeading(
                        zh
                            ? '已授权规则 · ${rules.length}'
                            : 'Authorized rules · ${rules.length}',
                        compact: true,
                      ),
                      const SizedBox(height: 8),
                    ],
                  ],
                );
              },
            ),
          ),
        ),
      ]),
      bottomNavigationBar: ConnectionActionDock(
        contentWidth: NetPilotLayout.maximumContentWidth,
        controls: Padding(
          padding: NetPilotLayout.pagePadding,
          child: Align(
              alignment: AlignmentDirectional.centerEnd,
              heightFactor: 1,
              child: ConstrainedBox(
                constraints: BoxConstraints(
                    maxWidth: MediaQuery.sizeOf(context).width >= 660
                        ? 300
                        : double.infinity),
                child: SizedBox(
                    width: double.infinity,
                    child: FilledButton.icon(
                      key: const Key('ordinary-guide-finish'),
                      onPressed: _busy || _pending || !_current
                          ? null
                          : _returnFromOrdinarySetup,
                      icon: const Icon(Icons.route_outlined),
                      label: Text(zh ? '返回线路图' : 'Back to the map'),
                    )),
              )),
        ),
      ),
    );
  }

  List<String> get _ordinaryGroupNames =>
      _groups?.groups.where(_eligibleMatchBackup).map((g) => g.name).toList() ??
      const [];

  bool _usesDailyRuleSelection(_DailyRuleCatalog catalog,
          {required bool hasDefaultPermissions}) =>
      catalog.options.isNotEmpty ||
      catalog.failoverGroup(catalog.fallback) != null ||
      widget.suggestedRule != null ||
      (widget.onOrdinarySetupFinished != null &&
          !hasDefaultPermissions &&
          (catalog.fallback.originalAdapter != 'DIRECT' ||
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
      if (_otherGroups.singleOrNull != name) _hedge = false;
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
    if (_waitingForEntrance ||
        _activity == _GrantActivity.loading && _lastSourceReadUnixMs == null) {
      return Scaffold(
        appBar: AppBar(title: Text(t.automaticRerouting)),
        body: Column(children: [
          if (widget.connectionControlsBuilder case final controls?)
            controls(context, localOperationInProgress: true, compact: true),
          Expanded(
              child: ExperiencePageContent(
                  child: Padding(
            padding: NetPilotLayout.pagePadding,
            child: Align(
                alignment: AlignmentDirectional.topStart,
                child: ExperienceLoadFeedback(
                    label: s('正在读取授权范围…', 'Reading permission scope…'))),
          ))),
        ]),
      );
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
    final catalog = rule == null ? null : _dailyCatalog(rule);
    if (desired != null &&
        rule != null &&
        _choices != null &&
        !_snapshotStale &&
        catalog != null &&
        (_usesDailyRuleSelection(catalog,
                hasDefaultPermissions: slots.isNotEmpty) ||
            managed && editableDirectRace(slot, names))) {
      return _DailyRuleSelection(
          key: ValueKey((_readEpoch, _sourceAuthority, rule.ruleFingerprint)),
          owner: this,
          desired: desired,
          choices: _choices!,
          catalog: catalog,
          groups: names);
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
              child: ExperiencePageContent(
                  child:
                      ListView(padding: NetPilotLayout.pagePadding, children: [
            _SelectionIntro(
              profile: widget.profileName,
              title: s('其余流量', 'Remaining traffic'),
              summary: _scopedUDPActive
                  ? s('仅覆盖未命中前面规则的新 TCP 连接和符合条件的新 UDP/QUIC 会话。内网与拦截规则仍按原顺序执行。',
                      'Only new TCP connections and eligible new UDP/QUIC sessions unmatched by earlier rules are covered. Local and block rules keep their priority.')
                  : s('仅覆盖未命中前面规则的新 TCP 连接。内网与拦截规则仍按原顺序执行。',
                      'Only new TCP connections unmatched by earlier rules are covered. Local and block rules keep their priority.'),
            ),
            const SizedBox(height: 12),
            if (_pending)
              TargetOperationPendingCard(
                  coordinator: widget.operations,
                  connectionControlsBuilder: widget.connectionControlsBuilder),
            ExperienceProgressSlot(busy: _busy, label: t.operationInProgress),
            if (_error != null) _errorFeedback('ordinary-routing-error'),
            if (_outcome != null)
              Text(_outcome!, key: const Key('ordinary-routing-outcome')),
            ExperienceSection(
                padding: const EdgeInsets.all(14),
                child: Column(
                  mainAxisSize: MainAxisSize.min,
                  crossAxisAlignment: CrossAxisAlignment.stretch,
                  children: [
                    if (managed) ...[
                      Text(s('自动选路授权已保存', 'Automatic routing permission saved'),
                          style: Theme.of(context).textTheme.titleMedium),
                      const SizedBox(height: 8),
                      _AvailablePaths.saved(slot.record),
                      const SizedBox(height: 8),
                      if (_ordinaryPaused && !_snapshotStale)
                        Text(s('当前选路策略已暂停自动调整。可在选路设置中恢复。',
                            'Automatic adjustments are paused in routing settings.')),
                      if (!_ordinaryCatalogRead || _snapshotStale)
                        Text(s('点“$readLabel”核对这条授权现在允许使用的线路。',
                            'Choose “$readLabel” to check the paths this permission covers.')),
                      _SelectionNotice(
                        rulesWithSavedGroup(desired, _nowMs)
                                .contains(slot.record.recordId)
                            ? _groupAfterRevoke(
                                slot.record.scope.rule.originalAdapter)
                            : s('只撤销「其余流量」的规则授权，其他授权不变。',
                                'Only the Remaining traffic rule permission will be revoked.'),
                        icon: Icons.info_outline_rounded,
                      ),
                    ] else if (slots.isNotEmpty)
                      Text(s('此配置已有“其余流量”授权需要单独管理。请在授权详情中查看或重新审阅。',
                          'This profile already has a separate permission for remaining traffic. Open its details to inspect or review it.'))
                    else if (!_busy &&
                        _error == null &&
                        (!_ordinaryCatalogRead || _snapshotStale))
                      Text(_snapshotStale
                          ? s('线路信息需要更新。点“重新读取线路”，再核对可以使用的线路。',
                              'The path information needs an update. Read the paths again before confirming.')
                          : s('点“读取可用线路”开始核对。如果 VPN 还没连接这份配置，请先连接。',
                              'Read the available paths to get started. If the VPN is using another profile or is disconnected, connect with this profile first.'))
                    else if (!_busy && _error == null && rule == null)
                      Text(s('当前配置没有可确认的其余流量出口，继续按原规则连接。',
                          'No eligible exit was found for remaining traffic. Connections follow the original rules.'))
                    else if (rule != null) ...[
                      _AvailablePaths(
                        original: rule.originalAdapter,
                        alternate:
                            direct ? _otherGroups.singleOrNull : 'DIRECT',
                      ),
                      const SizedBox(height: 8),
                      if (direct) ...[
                        ExperienceAnimatedSize(
                            child: names.isNotEmpty
                                ? _OrdinaryBackupButton(
                                    key: const Key('ordinary-routing-backup'),
                                    group: _otherGroups.singleOrNull,
                                    onPressed: !_busy &&
                                            _mayReview &&
                                            !_snapshotStale &&
                                            !_ordinaryPaused
                                        ? _chooseOrdinaryBackup
                                        : null)
                                : Text(s('没有可用的备用代理组。',
                                    'No eligible backup group is available.'))),
                        if (_directToProxy && _otherGroups.length == 1)
                          _DirectRaceSwitch(
                            value: _hedge,
                            onChanged: !_busy &&
                                    _mayReview &&
                                    !_snapshotStale &&
                                    !_ordinaryPaused
                                ? (v) {
                                    _changePermission(() => _hedge = v);
                                    _preview();
                                  }
                                : null,
                          ),
                      ],
                      _SelectionNotice(
                        direct && names.isNotEmpty
                            ? s('按目标逐步比较直连和组内所有可用节点。组内默认选择不变。',
                                'Compare direct access with all eligible group nodes over time for each destination. The group default stays unchanged.')
                            : s('根据同一目标在当前网络的表现选线。已有连接保持原路。',
                                'Paths are compared for this destination on this network. Existing connections keep their path.'),
                        icon: Icons.insights_rounded,
                      ),
                      if (!direct || names.isNotEmpty)
                        _SelectionNotice(direct
                            ? s('代理在握手时即可看到连接目标。',
                                'The proxy can see the destination during the handshake.')
                            : s('直连时网站可能看到你的公网 IP。',
                                'Direct access may expose your public IP to the site.')),
                      if (_ordinaryPaused)
                        Text(s('当前选路策略已关闭。请先在选路设置中开启。',
                            'Routing is switched off in the current policy. Enable it in routing settings first.')),
                    ],
                  ],
                )),
            const SizedBox(height: 12),
            _rankingContext(
                crossesOrRaces: _hedge || _proxyToDirect || _directToProxy),
            if (guided && slots.isEmpty) Text(t.reopenAutomaticRerouting),
          ]))),
        ]),
        bottomNavigationBar: ConnectionActionDock(
          contentWidth: NetPilotLayout.maximumContentWidth,
          controls: Padding(
            padding: NetPilotLayout.pagePadding,
            child: Align(
              alignment: AlignmentDirectional.centerEnd,
              heightFactor: 1,
              child: Wrap(
                spacing: 8,
                runSpacing: 4,
                children: [
                  if (managed)
                    OutlinedButton(
                      key: const Key('ordinary-routing-disable'),
                      onPressed: !_busy && _current && _mayReview
                          ? () => _revokeSavedSlot(slot)
                          : null,
                      child: Text(
                          s('撤销其余流量授权', 'Revoke Remaining traffic permission')),
                    ),
                  if (!managed &&
                      slots.isEmpty &&
                      rule != null &&
                      _reviewNeedsRefresh)
                    FilledButton(
                      key: const Key('ordinary-routing-review-again'),
                      onPressed: !_busy &&
                              _sourceCurrent &&
                              _mayReview &&
                              !_ordinaryPaused
                          ? _load
                          : null,
                      child: Text(s('重新预览', 'Review again')),
                    )
                  else if (!managed && slots.isEmpty && rule != null)
                    FilledButton(
                      key: const Key('ordinary-routing-enable'),
                      onPressed: canConfirm
                          ? () {
                              if (!identical(_review, review) ||
                                  _deadlineElapsed ||
                                  !_sourceCurrent ||
                                  !_sameKnownReviewDraft(
                                      snapshot, _previewDraft(_choices!))) {
                                return;
                              }
                              _submit(pb.ExecuteRequest(
                                  confirmEnhancementGrant:
                                      pb.ConfirmEnhancementGrantRequest(
                                          profileId: widget.profileId,
                                          reviewId: review.reviewId,
                                          reviewSha256: review.reviewSha256,
                                          expectedCollectionRevision:
                                              review.collectionRevision,
                                          expectedSlotRevision:
                                              review.slotRevision)));
                            }
                          : null,
                      child: Text(s('允许并开启', 'Allow and enable')),
                    ),
                  if (!_reviewNeedsRefresh ||
                      managed ||
                      slots.isNotEmpty ||
                      rule == null)
                    TextButton(
                        key: const Key('ordinary-routing-refresh'),
                        onPressed: !_busy && _current ? _load : null,
                        child: Text(readLabel)),
                  if (slots.isEmpty && (rule != null || guided))
                    TextButton(
                        onPressed: _busy || (guided && _pending)
                            ? null
                            : _returnFromOrdinarySetup,
                        child: Text(guided
                            ? t.keepYamlForNow
                            : s('按原配置使用', 'Use original routing'))),
                  if (widget.openAdvanced != null)
                    TextButton(
                        onPressed: _busy || !_current
                            ? null
                            : () async {
                                await widget.openAdvanced!();
                                if (_current) await _load();
                              },
                        child: Text(s('管理其他授权', 'Manage other permissions'))),
                ],
              ),
            ),
          ),
        ));
  }

  _DailyRuleCatalog _dailyCatalog(pb.EnhancementGrantRuleChoice fallback) {
    final cached = _dailyRuleCatalog;
    if (cached != null &&
        identical(cached.rules, _dailyRules) &&
        identical(cached.fallback, fallback) &&
        identical(cached.groupPage, _groups)) {
      return cached;
    }
    return _dailyRuleCatalog =
        _DailyRuleCatalog(_dailyRules, fallback, _groups);
  }
}
