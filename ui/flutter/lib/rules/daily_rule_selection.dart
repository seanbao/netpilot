part of 'enhancement_grants_page.dart';

enum _DailySavePhase { editing, saving, reviewChanged, outcomeUnconfirmed }

enum _DailyMenu { reload, permissions, keepYaml }

class _DailyRuleCatalog {
  _DailyRuleCatalog(this.rules, this.fallback, this.groupPage) {
    for (final rule in rules) {
      if (selectableDailyRule(rule, fallback)) {
        options.add(rule);
      } else if (rule.bindingOrdinal != fallback.bindingOrdinal) {
        retained.add(rule);
      }
    }
  }

  final List<pb.EnhancementGrantRuleChoice> rules;
  final pb.EnhancementGrantRuleChoice fallback;
  final pb.ReadEnhancementGrantChoicesResponse? groupPage;
  late final _failoverGroups = {
    for (final group
        in groupPage?.groups ?? const <pb.EnhancementGrantGroupChoice>[])
      if (_dailyFailoverGroup(group)) group.name: group,
  };
  pb.EnhancementGrantGroupChoice? failoverGroup(
      pb.EnhancementGrantRuleChoice rule) {
    final group = _failoverGroups[rule.originalAdapter];
    return rule.adapterIsGroup && group?.kind == rule.adapterKind
        ? group
        : null;
  }

  final options = <pb.EnhancementGrantRuleChoice>[];
  final retained = <pb.EnhancementGrantRuleChoice>[];
}

class _DailyRuleSelection extends StatefulWidget {
  const _DailyRuleSelection(
      {super.key,
      required this.owner,
      required this.desired,
      required this.choices,
      required this.catalog,
      required this.groups});
  final _EnhancementGrantsPageState owner;
  final pb.ReadEnhancementGrantsResponse desired;
  final pb.ReadEnhancementGrantChoicesResponse choices;
  final _DailyRuleCatalog catalog;
  pb.EnhancementGrantRuleChoice get fallback => catalog.fallback;
  List<pb.EnhancementGrantRuleChoice> get options => catalog.options;
  final List<String> groups;
  @override
  State<_DailyRuleSelection> createState() => _DailyRuleSelectionState();
}

class _DailyRuleSelectionState extends State<_DailyRuleSelection> {
  static const _initialRuleCount = 5;

  late final Map<int, pb.EnhancementGrantRuleChoice> rows;
  late final Map<int, pb.EnhancementGrantSlot> slots;
  late DailyRuleDraft draft;
  // An edit to an existing grant lives only for this exact read. A reread
  // always shows Core's current mode, without carrying an old edit forward.
  bool? _updatedDirectRace;
  int visible = _initialRuleCount;
  int retainedVisible = 6;
  _DailySavePhase phase = _DailySavePhase.editing;
  String? feedback;
  int _confirmed = 0;
  int _savingTotal = 0;
  ({int kept, int conflicts})? restoredDraft;
  final _ruleSearch = TextEditingController();
  final _searchAnchor = GlobalKey();
  final _ruleList = ScrollController();
  bool _selectedOnly = false;
  bool _retainedExpanded = false;
  Object? _ruleFilterKey;
  Set<int>? _filteredSelection;
  List<pb.EnhancementGrantRuleChoice> _filtered = const [];
  _EnhancementGrantsPageState get owner => widget.owner;
  EnhancementGrantsPage get host => owner.widget;
  String msg(String zh, String en) =>
      context.appLanguage == AppLanguage.zh ? zh : en;
  bool get writing => phase == _DailySavePhase.saving;
  bool get needsReadback =>
      phase == _DailySavePhase.reviewChanged ||
      phase == _DailySavePhase.outcomeUnconfirmed;
  bool get sourceCurrent =>
      mounted && owner._sourceCurrent && !owner._snapshotStale;
  bool get current =>
      sourceCurrent && ModalRoute.of(context)?.isCurrent != false;
  bool get draftMutable =>
      sourceCurrent &&
      !owner._ordinaryPaused &&
      !writing &&
      phase != _DailySavePhase.outcomeUnconfirmed &&
      owner._mayReview;
  bool get mutable => draftMutable && current;
  bool get hintMissing =>
      host.suggestedRule != null &&
      !rows.values.any(host.suggestedRule!.matches);
  bool get showRuleTools => widget.options.length > _initialRuleCount;

  Map<int, pb.EnhancementGrantSlot> slotsFor(
      pb.ReadEnhancementGrantsResponse desired) {
    final result = <int, pb.EnhancementGrantSlot>{};
    for (final s in desired.slots) {
      if (!s.record.scope.hasRule()) continue;
      final binding = s.record.scope.rule;
      final row = rows[binding.bindingOrdinal];
      if (row != null && dailyBindingMatches(binding, row)) {
        // A changed group can leave history and the new slot beside each other.
        final old = result[row.bindingOrdinal];
        if (old == null ||
            _terminal(old) && !_terminal(s) ||
            _terminal(old) == _terminal(s) &&
                old.record.revision < s.record.revision) {
          result[row.bindingOrdinal] = s;
        }
      }
    }
    return result;
  }

  bool _terminal(pb.EnhancementGrantSlot s) =>
      s.desiredState == 'revoked' || s.desiredState == 'expired';
  bool _renewable(pb.EnhancementGrantSlot s) =>
      s.desiredState == 'needs_review' &&
      s.reason == 'configuration_changed' &&
      s.record.source.profileId == widget.desired.profileId &&
      ordinaryPermissionShape(s);
  bool managed(pb.EnhancementGrantSlot s) =>
      currentOrdinaryPermission(s, widget.desired, owner._nowMs);
  bool locked(int n) =>
      slots[n] != null &&
      !_terminal(slots[n]!) &&
      !_renewable(slots[n]!) &&
      !managed(slots[n]!);
  Set<int> get active => {
        for (final e in slots.entries)
          if (managed(e.value)) e.key
      };
  bool backupUnavailable(int ordinal, Set<int> saved) =>
      rows[ordinal]!.originalAdapter == 'DIRECT' &&
      widget.groups.isEmpty &&
      !saved.contains(ordinal);
  String? get backup {
    if (widget.fallback.originalAdapter != 'DIRECT') return null;
    final slot = slots[widget.fallback.bindingOrdinal];
    return slot != null && managed(slot)
        ? slot.record.permissions.otherGroups.singleOrNull?.name
        : draft.backup;
  }

  pb.EnhancementGrantSlot? get editableDefault {
    final slot = slots[widget.fallback.bindingOrdinal];
    return slot != null &&
            managed(slot) &&
            editableDirectRace(slot, widget.groups) &&
            ordinaryTrafficSlots(widget.desired).length == 1
        ? slot
        : null;
  }

  DailyRuleChanges changesFrom(Set<int> saved) => DailyRuleChanges(
      saved: saved,
      selected: draft.selection(saved),
      defaultRule: widget.fallback,
      updatedDirectRace: _updatedDirectRace,
      groups: widget.groups,
      backup: backup);

  bool canSubmit(DailyRuleChanges changes) =>
      mutable && !hintMissing && !needsReadback && !changes.isEmpty;

  @override
  void initState() {
    super.initState();
    rows = {
      for (final r in [widget.fallback, ...widget.options]) r.bindingOrdinal: r
    };
    slots = slotsFor(widget.desired);
    final source = (
      profileId: widget.desired.profileId,
      configurationRevision: widget.desired.configurationRevision,
      catalogIdentity: widget.choices.catalogIdentitySha256,
    );
    final saved = active;
    final primary = widget.fallback.bindingOrdinal;
    final editable = {
      for (final n in rows.keys)
        if (!locked(n) && !backupUnavailable(n, saved)) n,
    };
    final remembered = owner._dailyDraft;
    if (remembered != null) {
      final restored = remembered.reconcile(
        currentSource: source,
        slots: slots,
        saved: saved,
        editable: editable,
        directDefault:
            widget.fallback.originalAdapter == 'DIRECT' ? primary : null,
        groups: widget.groups,
      );
      remember(restored.draft);
      restoredDraft = (kept: draft.editCount, conflicts: restored.conflicts);
      return;
    }
    remember(DailyRuleDraft(source, backup: widget.groups.singleOrNull));

    final hint = host.suggestedRule;
    if (hint != null) {
      final row = rows.values.where(hint.matches).singleOrNull;
      if (row != null &&
          row.bindingOrdinal != primary &&
          editable.contains(row.bindingOrdinal)) {
        remember(draft.chooseRule(row.bindingOrdinal,
            selected: true,
            saved: saved.contains(row.bindingOrdinal),
            slot: slots[row.bindingOrdinal]));
      }
    }
  }

  void remember(DailyRuleDraft value) {
    draft = value;
    owner._dailyDraft = value;
  }

  @override
  void dispose() {
    _ruleSearch.dispose();
    _ruleList.dispose();
    super.dispose();
  }

  void _showSelectedRules(bool selectedOnly) {
    FocusScope.of(context).unfocus();
    setState(() {
      _selectedOnly = selectedOnly;
      visible = _initialRuleCount;
    });
    if (selectedOnly || _ruleSearch.text.isEmpty) {
      scrollToStart(context, _ruleList);
      return;
    }
    // When the backup controls are tall, the retained filter may otherwise
    // be below the fold. Show the query again without reopening the keyboard.
    if (_ruleList.hasClients) _ruleList.jumpTo(0);
    WidgetsBinding.instance.addPostFrameCallback((_) {
      if (!mounted || _selectedOnly) return;
      final anchor = _searchAnchor.currentContext;
      if (anchor != null) {
        Scrollable.ensureVisible(anchor,
            alignmentPolicy: ScrollPositionAlignmentPolicy.keepVisibleAtEnd);
      }
    });
  }

  List<pb.EnhancementGrantRuleChoice> _visibleRules(Set<int> selected) {
    final query = _selectedOnly ? '' : _ruleSearch.text.trim().toLowerCase();
    final hint = host.suggestedRule;
    final key = (
      widget.choices.catalogIdentitySha256,
      widget.options,
      query,
      _selectedOnly,
      hint?.space,
      hint?.index,
      hint?.fingerprint,
      hint?.adapter,
    );
    final selection = _selectedOnly ? selected : null;
    if (key != _ruleFilterKey || !setEquals(selection, _filteredSelection)) {
      _ruleFilterKey = key;
      _filteredSelection = selection;
      _filtered = widget.options.where((rule) {
        if (selection != null) return selection.contains(rule.bindingOrdinal);
        return query.isEmpty ||
            rule.value.toLowerCase().contains(query) ||
            rule.originalAdapter.toLowerCase().contains(query);
      }).toList();
      if (hint != null) {
        _filtered.sort(
            (a, b) => (hint.matches(b) ? 1 : 0) - (hint.matches(a) ? 1 : 0));
      }
    }
    return _filtered;
  }

  void selectRule(int ordinal, bool selected) {
    setState(() {
      if (ordinal == widget.fallback.bindingOrdinal) _updatedDirectRace = null;
      remember(draft.chooseRule(ordinal,
          selected: selected,
          saved: active.contains(ordinal),
          slot: slots[ordinal]));
      restoredDraft = null;
      if (!needsReadback) feedback = null;
    });
  }

  Future<pb.EnhancementGrantReview> review(
      int n,
      pb.ReadEnhancementGrantsResponse desired,
      DailyRuleChanges changes) async {
    final rule = rows[n]!;
    final group = changes.backupGroup;
    final update =
        n == widget.fallback.bindingOrdinal ? changes.updatedDirectRace : null;
    final direct = rule.originalAdapter == 'DIRECT';
    final adapterType = rule.adapterIsGroup
        ? 'group'
        : direct
            ? 'direct'
            : 'node';
    final originalGroup = widget.catalog.failoverGroup(rule);
    final failover = originalGroup != null;
    final hedge = update ?? (failover || direct && draft.racingDefault == n);
    if (direct && (group == null || !widget.groups.contains(group))) {
      throw StateError('choose a backup');
    }
    for (var attempt = 0;; attempt++) {
      final source = await host.loadSource();
      if (!current ||
          source.config.profileId != desired.profileId ||
          source.config.configurationRevision !=
              widget.choices.configurationRevision ||
          source.config.stateVersion.lineage !=
              widget.choices.sourceStateVersion.lineage ||
          source.tunnel.lifecycle.state != TunnelLifecycleStateView.running ||
          source.tunnel.runtime.monitor?.routeAuthoritySource?.ownerEpoch !=
              owner
                  ._tunnel?.runtime.monitor?.routeAuthoritySource?.ownerEpoch ||
          source.tunnel.runtime.monitor?.routeAuthoritySource?.artifactSha256 !=
              owner._tunnel?.runtime.monitor?.routeAuthoritySource
                  ?.artifactSha256 ||
          source.config.adaptiveRoutingPolicy?.optimizationEnabled == false ||
          source.config.routingPolicy?.dynamicRulesEnabled == false) {
        throw StateError('source changed');
      }
      try {
        final r = await host.client.preview(pb.PreviewEnhancementGrantRequest(
            profileId: desired.profileId,
            expectedConfigurationRevision: desired.configurationRevision,
            expectedStateVersion: common.StateVersion(
                lineage: source.config.stateVersion.lineage,
                generation: Int64(source.config.stateVersion.generation)),
            catalogIdentitySha256: widget.choices.catalogIdentitySha256,
            rule: pb.EnhancementGrantRuleReference(bindingOrdinal: n),
            permissions: pb.EnhancementGrantPermissionIntent(
                withinOriginalGroup: failover,
                directToProxy: direct,
                proxyToDirect: !direct,
                otherGroupNames: direct ? [group!] : [],
                activeProbe: false,
                hedge: hedge)));
        final p = r.permissions;
        if (!current ||
            r.profileId != desired.profileId ||
            r.configurationRevision != desired.configurationRevision ||
            r.collectionRevision != desired.collectionRevision ||
            !r.scope.hasRule() ||
            !dailyBindingMatches(r.scope.rule, rule) ||
            r.scope.rule.originalAdapterType != adapterType ||
            !p.hasProxyToDirect() ||
            !p.hasDirectToProxy() ||
            !p.hasWithinOriginalGroup() ||
            !p.hasHedge() ||
            !p.hasActiveProbe() ||
            p.proxyToDirect == direct ||
            p.directToProxy != direct ||
            p.withinOriginalGroup != failover ||
            p.hedge != hedge ||
            (failover &&
                (r.originalGroup != originalGroup ||
                    r.scope.rule.originalGroup.name != rule.originalAdapter)) ||
            p.activeProbe ||
            (direct
                ? p.otherGroups.length != 1 ||
                    p.otherGroups.single.name != group
                : p.otherGroups.isNotEmpty) ||
            dailyRuleKind(rule.kind) == 'RULESET' &&
                r.scope.rule.ruleProviderSemanticSha256.isEmpty ||
            r.validUntilUnixMs.toInt() <= owner._nowMs) {
          throw StateError('review changed');
        }
        final found = desired.slots
            .where((s) => s.scopeSha256 == r.scopeSha256)
            .singleOrNull;
        if (update != null) {
          // Compare the entire binding, including each group's semantic and
          // member-set hashes. Only the explicitly requested bit may differ.
          if (found == null ||
              found != editableDefault ||
              r.slotRevision != found.slotRevision ||
              r.scope != found.record.scope ||
              update == found.record.permissions.hedge ||
              p != (found.record.permissions.deepCopy()..hedge = update)) {
            throw StateError('changed default permission');
          }
        } else if (found != null && !_terminal(found) && !_renewable(found)) {
          throw StateError('existing permission');
        }
        if (found == null
            ? r.replacesRecordId.isNotEmpty || r.replacesState.isNotEmpty
            : r.replacesState != found.desiredState ||
                r.replacesRecordId != found.record.recordId ||
                r.replacesRecordRevision != found.record.revision) {
          throw StateError('replacement changed');
        }
        return r.deepCopy()..freeze();
      } on NetPilotControlV1Exception catch (e) {
        if (attempt != 0 || e.code != common.ErrorCode.ERROR_CODE_CONFLICT) {
          rethrow;
        }
      }
    }
  }

  Future<bool> _chooseBackup({DailyRuleChanges? saveChanges}) async {
    if (!mutable || !changesFrom(active).addsDirectDefault) return false;
    final choice = await _pickOrdinaryBackup(context,
        groups: widget.groups, selected: backup, saveChanges: saveChanges);
    if (choice == null ||
        !mounted ||
        !mutable ||
        needsReadback ||
        !changesFrom(active).addsDirectDefault) {
      return false;
    }
    final group = choice.group;
    if (group == null) {
      if (saveChanges?.hasChangesWithoutDirectDefault != true) return false;
      selectRule(widget.fallback.bindingOrdinal, false);
    } else {
      if (!widget.groups.contains(group)) return false;
      if (group != backup || saveChanges != null) {
        setState(() => remember(draft.chooseBackup(group,
            racingDefault:
                choice.race ? widget.fallback.bindingOrdinal : null)));
      }
    }
    return true;
  }

  Future<void> apply() async {
    final saved = active;
    var changes = changesFrom(saved);
    if (!canSubmit(changes)) return;
    if (changes.needsBackup) {
      if (!await _chooseBackup(saveChanges: changes)) {
        return;
      }
      if (!setEquals(saved, active)) {
        setState(() {
          phase = _DailySavePhase.reviewChanged;
          feedback = msg('已保存的范围已变化。请重新读取后确认。',
              'Saved scopes changed. Read them again before confirming.');
        });
        return;
      }
      changes = changesFrom(saved);
      if (!canSubmit(changes) || changes.needsBackup) return;
    }
    final add = [
          ...changes.additions,
          if (changes.updatedDirectRace != null) widget.fallback.bindingOrdinal
        ],
        remove = changes.removals;
    setState(() {
      phase = _DailySavePhase.saving;
      _confirmed = 0;
      _savingTotal = add.length + remove.length;
      feedback = null;
      restoredDraft = null;
    });
    var desired = widget.desired, completed = 0;
    var verifyingSelection = false;
    bool usable() => current && !owner._ordinaryPaused;
    try {
      for (final n in [...remove, ...add]) {
        if (!usable()) throw StateError('source changed');
        pb.EnhancementGrantReview? r;
        pb.EnhancementGrantRecord? record;
        final command = pb.ExecuteRequest();
        if (remove.contains(n)) {
          final initial = slots[n]!;
          final exact = desired.slots.where((s) => s == initial).singleOrNull;
          if (exact == null || !managed(exact)) {
            throw StateError('changed record');
          }
          record = exact.record;
          command.revokeEnhancementGrant = pb.RevokeEnhancementGrantRequest(
              profileId: desired.profileId,
              recordId: record.recordId,
              expectedRecordRevision: record.revision,
              expectedRecordSha256: record.identitySha256,
              expectedCollectionRevision: desired.collectionRevision,
              expectedSlotRevision: exact.slotRevision);
        } else {
          verifyingSelection = true;
          // Preview is pinned to the catalog the user selected from. Core
          // verifies its live publication, including rule-provider changes.
          // Confirm consumes that review before we request the next one.
          r = await review(n, desired, changes);
          verifyingSelection = false;
          command.confirmEnhancementGrant = pb.ConfirmEnhancementGrantRequest(
              profileId: desired.profileId,
              reviewId: r.reviewId,
              reviewSha256: r.reviewSha256,
              expectedCollectionRevision: desired.collectionRevision,
              expectedSlotRevision: r.slotRevision);
        }
        final ops = host.operations;
        final result = await ops.changeEnhancementGrant(command,
            reviewed: r,
            reviewedRecord: record,
            profileDisplayName: host.profileName,
            canSendReviewed: () =>
                usable() &&
                (r == null || r.validUntilUnixMs.toInt() > owner._nowMs));
        if (result.mutation.state !=
                common.MutationState.MUTATION_STATE_COMMITTED ||
            !result.hasResult() ||
            ops.snapshot == null) {
          throw StateError('unconfirmed');
        }
        await ops.dismissReviewed(ops.snapshot!);
        if (!usable()) throw StateError('source changed');
        final next = await host.client.read(host.profileId);
        final hash = r?.scopeSha256 ?? slots[n]!.scopeSha256;
        if (!usable() ||
            !confirmsDailyScopeChange(desired, next, hash, result.result,
                review: r)) {
          throw StateError('readback changed');
        }
        completed++;
        if (completed < add.length + remove.length) {
          setState(() => _confirmed = completed);
        }
        desired = next;
      }
      if (mounted) {
        owner._outcome = msg('已保存选路范围。', 'Routing scope saved.');
        if (add.isNotEmpty) owner._markOrdinarySetupSaved();
        await owner._load();
      }
    } catch (_) {
      if (mounted) {
        setState(() {
          phase = verifyingSelection && completed == 0 && !owner._pending
              ? _DailySavePhase.reviewChanged
              : _DailySavePhase.outcomeUnconfirmed;
          feedback = phase == _DailySavePhase.reviewChanged
              ? msg('暂时无法确认所选规则。未保存更改，请点「读取当前范围」后核对。',
                  'Your rules could not be verified. No changes were saved. Read the current scope to check your selection.')
              : msg('已确认完成 $completed 项。请核对当前范围后继续；结果待确认的操作可查询原记录。',
                  'Confirmed $completed changes. Read the scope before continuing or check the pending operation.');
        });
      }
    } finally {
      if (mounted && writing) setState(() => phase = _DailySavePhase.editing);
    }
  }

  @override
  Widget build(BuildContext context) {
    final t = context.t;
    final theme = Theme.of(context);
    final colors = theme.colorScheme;
    final a = active, extras = widget.options;
    final selected = draft.selection(a);
    final changes = changesFrom(a);
    final guided = host.onOrdinarySetupFinished != null;
    final primary = widget.fallback;
    final filtered = _visibleRules(selected);
    final missingHint = hintMissing;
    final retained = widget.catalog.retained;
    final canKeepYaml =
        a.isEmpty && phase != _DailySavePhase.outcomeUnconfirmed;
    String exitLabel(String adapter) =>
        adapter == 'DIRECT' ? msg('直连', 'Direct') : adapter;

    Widget choice(pb.EnhancementGrantRuleChoice rule) =>
        _choice(rule, a, selected, changes, missingHint);
    final intro = _SelectionIntro(
      profile: host.profileName,
      title: msg('为哪些连接智能选线？', 'Which connections can switch?'),
      notice: msg('直连时网站可能看到公网 IP，代理可见连接目标。',
          'Direct access may expose your public IP. A proxy can see the destination.'),
      summary: owner._scopedUDPActive
          ? msg('只对勾选规则的新 TCP 连接和符合条件的新 UDP/QUIC 会话选线。已有连接保持原路。',
              'Only matching new TCP connections and eligible new UDP/QUIC sessions can switch. Existing connections stay on their path.')
          : msg('按当前网络和目标表现，为勾选范围内的新 TCP 连接选线。已有连接保持原路。',
              'Compare paths for each destination on this network. Only new TCP connections matching your selection can switch.'),
    );
    final canEditBackup = mutable && !needsReadback && !missingHint;
    final savedRace = selected.contains(primary.bindingOrdinal)
        ? editableDefault?.record.permissions.hedge
        : null;
    final mainChoice = ExperienceSection(
      borderColor: selected.contains(primary.bindingOrdinal)
          ? NetPilotTheme.selectedRoute.withValues(alpha: .45)
          : null,
      child: Column(
        crossAxisAlignment: CrossAxisAlignment.stretch,
        children: [
          choice(primary),
          if (savedRace != null)
            Padding(
              padding: const EdgeInsets.symmetric(horizontal: 14, vertical: 6),
              child: _DirectRaceSwitch(
                value: _updatedDirectRace ?? savedRace,
                onChanged: canEditBackup
                    ? (v) => setState(
                        () => _updatedDirectRace = v == savedRace ? null : v)
                    : null,
              ),
            ),
          ExperienceAnimatedSize(
              child: changes.addsDirectDefault
                  ? Padding(
                      padding: const EdgeInsets.fromLTRB(12, 8, 12, 12),
                      child: Column(
                          crossAxisAlignment: CrossAxisAlignment.stretch,
                          children: [
                            _OrdinaryBackupButton(
                              key: const Key('daily-backup'),
                              group: changes.backupGroup,
                              onPressed: canEditBackup ? _chooseBackup : null,
                            ),
                            if (changes.backupGroup case final group?)
                              _DirectRaceSwitch(
                                value: draft.racingDefault ==
                                    primary.bindingOrdinal,
                                onChanged: canEditBackup
                                    ? (v) => setState(() => remember(
                                        draft.chooseBackup(group,
                                            racingDefault: v
                                                ? primary.bindingOrdinal
                                                : null)))
                                    : null,
                              ),
                          ]),
                    )
                  : const SizedBox.shrink()),
        ],
      ),
    );
    final header = SliverList.list(children: [
      if (missingHint)
        _SelectionNotice(
            msg('刚才访问的规则已变更，或属于固定出口。请返回访问记录核对。',
                'The observed rule changed or uses a protected exit. Check the access record.'),
            icon: Icons.info_outline,
            warning: true),
      if (owner._outcome != null) Text(owner._outcome!),
      if (a.isNotEmpty)
        Padding(
          padding: const EdgeInsets.only(bottom: 8),
          child: Text(
            msg('已保存 ${a.length} 个范围', '${a.length} saved scopes'),
            style: theme.textTheme.bodySmall,
          ),
        ),
      if (!_selectedOnly || selected.contains(primary.bindingOrdinal))
        RoutingColumns(primary: intro, secondary: mainChoice)
      else
        intro,
      if (extras.isNotEmpty) ...[
        const SizedBox(height: 16),
        ExperienceSectionHeading(
          _selectedOnly
              ? msg('已选的其他规则', 'Other selected rules')
              : msg('其他可选规则', 'Other eligible rules'),
          compact: true,
        ),
        const SizedBox(height: 8),
        if (showRuleTools && !_selectedOnly) ...[
          TextField(
            key: const Key('daily-rule-search'),
            controller: _ruleSearch,
            textInputAction: TextInputAction.search,
            decoration: InputDecoration(
              hintText: msg('搜索规则或原出口', 'Search rules or YAML exits'),
              prefixIcon: const Icon(Icons.search),
              suffixIcon: _ruleSearch.text.isEmpty
                  ? null
                  : IconButton(
                      key: const Key('daily-clear-search'),
                      tooltip: msg('清除搜索', 'Clear search'),
                      onPressed: () => setState(() {
                        _ruleSearch.clear();
                        visible = _initialRuleCount;
                      }),
                      icon: const Icon(Icons.close),
                    ),
            ),
            onChanged: (_) => setState(() => visible = _initialRuleCount),
          ),
          SizedBox(key: _searchAnchor, height: 8),
        ],
        if (filtered.isEmpty)
          Padding(
            padding: const EdgeInsets.symmetric(horizontal: 4, vertical: 12),
            child: Text(
              _selectedOnly
                  ? msg('尚未选择其他规则', 'No other rules selected')
                  : msg('没有匹配的可选规则', 'No eligible rules match'),
              style: theme.textTheme.bodyMedium
                  ?.copyWith(color: colors.onSurfaceVariant),
            ),
          ),
      ],
    ]);
    final footer = SliverList.list(children: [
      // Each daily rule explicitly permits crossing between DIRECT and a proxy.
      const SizedBox(height: 12),
      owner._rankingContext(
          crossesOrRaces: selected.isNotEmpty, canNavigate: !writing),
      const SizedBox(height: 8),
      if (guided && canKeepYaml && changes.isEmpty)
        Padding(
          padding: const EdgeInsets.only(top: 4),
          child: Text(t.reopenAutomaticRerouting,
              style: theme.textTheme.bodySmall),
        ),
      if (canKeepYaml && !guided)
        Align(
            alignment: AlignmentDirectional.centerStart,
            child: TextButton(
                onPressed: writing ? null : owner._returnFromOrdinarySetup,
                child: Text(msg('按原配置使用', 'Use original routing')))),
    ]);
    final ruleList = CustomScrollView(
        key: const Key('daily-rule-list'),
        controller: _ruleList,
        keyboardDismissBehavior: ScrollViewKeyboardDismissBehavior.onDrag,
        slivers: [
          SliverPadding(
            padding: const EdgeInsets.fromLTRB(14, 12, 14, 20),
            sliver: SliverMainAxisGroup(slivers: [
              header,
              if (filtered.isNotEmpty)
                ExperienceSliverSection(
                  sliver: SliverMainAxisGroup(slivers: [
                    SliverList.builder(
                      itemCount:
                          filtered.length < visible ? filtered.length : visible,
                      itemBuilder: (context, index) => Material(
                        type: MaterialType.transparency,
                        child: Column(children: [
                          if (index > 0)
                            const Divider(height: 1, indent: 56, endIndent: 16),
                          choice(filtered[index]),
                        ]),
                      ),
                    ),
                    if (filtered.length > visible)
                      SliverToBoxAdapter(
                        child: TextButton.icon(
                          onPressed: () => setState(() => visible += 10),
                          icon: const Icon(Icons.expand_more),
                          label: Text(msg('显示更多规则', 'Show more rules')),
                        ),
                      ),
                  ]),
                ),
              if (retained.isNotEmpty && !_selectedOnly)
                SliverPadding(
                  padding: const EdgeInsets.only(top: 12),
                  sliver: ExperienceSliverSection(
                    sliver: SliverMainAxisGroup(slivers: [
                      SliverToBoxAdapter(
                        child: Material(
                          type: MaterialType.transparency,
                          child: ExpansionTile(
                            shape: const Border(),
                            collapsedShape: const Border(),
                            initiallyExpanded: _retainedExpanded,
                            expansionAnimationStyle:
                                ExperienceMotion.transition(context) ==
                                        Duration.zero
                                    ? AnimationStyle.noAnimation
                                    : null,
                            onExpansionChanged: (expanded) =>
                                setState(() => _retainedExpanded = expanded),
                            title: Text(msg('继续按 YAML · ${retained.length} 条规则',
                                'Follow YAML · ${retained.length} rules')),
                          ),
                        ),
                      ),
                      if (_retainedExpanded) ...[
                        SliverList.builder(
                          itemCount: retained.length < retainedVisible
                              ? retained.length
                              : retainedVisible,
                          itemBuilder: (context, index) {
                            final rule = retained[index];
                            return Material(
                              type: MaterialType.transparency,
                              child: ListTile(
                                dense: true,
                                leading: const ExperienceIconTile(
                                    Icons.rule_outlined),
                                title: Text('${rule.kind} ${rule.value}',
                                    style: const TextStyle(
                                        fontFamily: 'monospace')),
                                subtitle: Text(exitLabel(rule.originalAdapter)),
                              ),
                            );
                          },
                        ),
                        if (retained.length > retainedVisible)
                          SliverToBoxAdapter(
                            child: TextButton(
                              key: const Key('daily-show-more-retained'),
                              onPressed: () =>
                                  setState(() => retainedVisible += 10),
                              child: Text(msg('显示更多保留规则',
                                  'Show more rules that follow YAML')),
                            ),
                          ),
                      ],
                    ]),
                  ),
                ),
              footer,
            ]),
          ),
        ]);

    return Scaffold(
        appBar: AppBar(
            title: Text(guided
                ? msg('第 3 步 · 选择并确认', 'Step 3 · Review rules')
                : t.automaticRerouting),
            actions: [
              PopupMenuButton<_DailyMenu>(
                key: const Key('daily-actions'),
                tooltip: msg('更多规则操作', 'Rule actions'),
                enabled: !writing,
                onSelected: (item) async {
                  if (!current || writing) return;
                  if (item == _DailyMenu.keepYaml) {
                    owner._returnFromOrdinarySetup();
                    return;
                  }
                  if (item == _DailyMenu.permissions) {
                    await host.openAdvanced?.call();
                    if (!current) return;
                  }
                  await owner._load();
                },
                itemBuilder: (_) => [
                  PopupMenuItem(
                      value: _DailyMenu.reload,
                      child: Text(msg('读取当前范围', 'Read current scope'))),
                  if (host.openAdvanced != null)
                    PopupMenuItem(
                        value: _DailyMenu.permissions,
                        child: Text(msg('管理其他授权', 'Manage other permissions'))),
                  if (guided && canKeepYaml && !changes.isEmpty)
                    PopupMenuItem(
                        value: _DailyMenu.keepYaml,
                        enabled: !owner._pending,
                        child: Text(t.keepYamlForNow)),
                ],
              ),
            ]),
        body: Column(children: [
          if (host.connectionControlsBuilder case final controls?)
            controls(context, localOperationInProgress: writing, compact: true),
          Expanded(
              child: Align(
                  alignment: Alignment.topCenter,
                  child: ConstrainedBox(
                      constraints: const BoxConstraints(
                          maxWidth: NetPilotLayout.maximumContentWidth),
                      child: ruleList)))
        ]),
        bottomNavigationBar: _saveBar(changes,
            selected: selected,
            canKeepYaml: guided && canKeepYaml && changes.isEmpty));
  }

  Widget _saveBar(DailyRuleChanges changes,
      {required Set<int> selected, required bool canKeepYaml}) {
    final t = context.t;
    final theme = Theme.of(context);
    final colors = theme.colorScheme;
    final pending = owner._pending && !writing;
    final restored = restoredDraft;
    final String? draftNotice = switch (restored) {
      (conflicts: final count, kept: _) when count > 0 => msg(
          '$count 项授权已变化。已显示最新状态，请核对后继续。',
          '$count scope edits conflict with the latest settings. Review the current selections.'),
      (kept: final count, conflicts: _) when count > 0 =>
        msg('已保留 $count 项未保存的变更。', 'Kept $count unsaved changes.'),
      _ => null,
    };
    final String? notice = feedback ??
        (owner._ordinaryPaused
            ? msg('选路策略已暂停，可在配置中恢复。',
                'Routing is paused in configuration settings.')
            : draftNotice);
    final count = selected.length;
    final total = _savingTotal;
    final rulesWithGroup = changes.removals.isEmpty
        ? const <String>{}
        : rulesWithSavedGroup(widget.desired, owner._nowMs);
    final covered = changes.removals
        .where((n) => rulesWithGroup.contains(slots[n]?.record.recordId))
        .length;
    final countLabel = msg('已选 $count 条', '$count selected');
    return ConnectionActionDock(
      contentWidth: NetPilotLayout.maximumContentWidth,
      controls: Padding(
        padding: const EdgeInsets.fromLTRB(20, 8, 20, 12),
        child: Column(
          mainAxisSize: MainAxisSize.min,
          crossAxisAlignment: CrossAxisAlignment.stretch,
          children: [
            if (writing) ...[
              LinearProgressIndicator(
                key: const Key('daily-saving-progress'),
                value: total > 1 ? _confirmed / total : null,
              ),
              if (total > 1)
                Semantics(
                  liveRegion: true,
                  child: Text(
                      msg('已核对并保存 $_confirmed / $total 项',
                          'Verified and saved $_confirmed of $total'),
                      style: theme.textTheme.bodySmall),
                ),
            ],
            if (changes.updatedDirectRace == true ||
                changes.addsDirectDefault &&
                    draft.racingDefault == widget.fallback.bindingOrdinal)
              Text(
                  msg('其余流量可竞速 TLS 握手，支持时也可并行建连。',
                      'Remaining traffic can race TLS handshakes or TCP setup where supported.'),
                  key: const Key('daily-direct-race-disclosure'),
                  style: theme.textTheme.bodySmall
                      ?.copyWith(color: NetPilotTheme.selectedRoute)),
            if (changes.updatedDirectRace == false)
              Text(
                  msg('其余流量将改为按顺序尝试，备用组不变。',
                      'Remaining traffic will try paths sequentially with the same backup group.'),
                  style: theme.textTheme.bodySmall),
            if (changes.additions
                .any((n) => widget.catalog.failoverGroup(rows[n]!) != null))
              Text(
                  msg('允许组内换线、改走直连和并发尝试。',
                      'Allow group switching, direct access and parallel attempts.'),
                  key: const Key('daily-failover-disclosure'),
                  style: theme.textTheme.bodySmall
                      ?.copyWith(color: NetPilotTheme.selectedRoute)),
            if (notice case final message?)
              Semantics(
                liveRegion: true,
                child: Text(message, key: const Key('daily-feedback')),
              ),
            if (!pending &&
                !writing &&
                changes.removals.isNotEmpty &&
                (notice == null || covered > 0))
              Text(
                covered > 0
                    ? msg(
                        '将撤销 ${changes.removals.length} 条规则授权，其中 $covered 条仍有组授权，可能继续选路。',
                        'Rule permissions to revoke · ${changes.removals.length}. Group permissions may still apply to $covered.')
                    : msg('将撤销 ${changes.removals.length} 条规则的自动换线授权',
                        'Rerouting permissions to revoke · ${changes.removals.length}'),
                key: const Key('daily-revoke-notice'),
                style: theme.textTheme.bodySmall
                    ?.copyWith(color: colors.onSurfaceVariant),
              ),
            Wrap(
              alignment: WrapAlignment.spaceBetween,
              crossAxisAlignment: WrapCrossAlignment.center,
              spacing: 8,
              runSpacing: 4,
              children: [
                if (!canKeepYaml || _selectedOnly)
                  Semantics(
                    liveRegion: true,
                    child: showRuleTools
                        ? FilterChip(
                            key: const Key('daily-selected-only'),
                            label: Text(countLabel),
                            avatar: _selectedOnly
                                ? null
                                : const Icon(Icons.checklist_rounded, size: 18),
                            tooltip: _selectedOnly
                                ? msg('返回规则列表', 'Back to rule list')
                                : msg('查看已选规则', 'Review selected rules'),
                            selected: _selectedOnly,
                            onSelected: _showSelectedRules,
                          )
                        : Text(countLabel, style: theme.textTheme.labelLarge),
                  ),
                if (!pending) ...[
                  if (canKeepYaml)
                    TextButton(
                      onPressed:
                          writing ? null : owner._returnFromOrdinarySetup,
                      child: Text(t.keepYamlForNow),
                    ),
                  if (needsReadback)
                    FilledButton(
                        key: const Key('daily-read-current-scope'),
                        onPressed: owner._load,
                        child: Text(msg('读取当前范围', 'Read current scope')))
                  else if (host.onOrdinarySetupFinished != null &&
                      !writing &&
                      changes.isEmpty &&
                      selected.isNotEmpty)
                    FilledButton(
                      key: const Key('daily-finish-saved'),
                      onPressed: mutable && !hintMissing
                          ? owner._returnFromOrdinarySetup
                          : null,
                      child: Text(msg('使用已保存范围', 'Use saved scopes')),
                    )
                  else
                    FilledButton(
                      key: const Key('daily-save'),
                      onPressed: canSubmit(changes) ? apply : null,
                      child: Text(_saveLabel(changes, count)),
                    ),
                ],
              ],
            ),
            if (pending)
              TargetOperationPendingCard(
                coordinator: host.operations,
                connectionControlsBuilder: host.connectionControlsBuilder,
                inlineDetails: true,
              ),
          ],
        ),
      ),
    );
  }

  String _saveLabel(DailyRuleChanges changes, int selectedCount) {
    if (writing) return msg('正在核对并保存…', 'Checking and saving…');
    if (changes.needsBackup) {
      return msg('选择备用组并保存', 'Choose backup and save');
    }
    if (changes.removals.isNotEmpty || changes.updatedDirectRace != null) {
      return msg('保存更改', 'Save changes');
    }
    if (changes.isEmpty) {
      return selectedCount > 0
          ? msg('已保存', 'Saved')
          : msg('先选择规则', 'Select a rule first');
    }
    return msg('保存所选范围', 'Save selected scopes');
  }
}
