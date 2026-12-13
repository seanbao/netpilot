import 'dart:convert';

import 'package:crypto/crypto.dart';
import 'package:flutter/material.dart';

import '../app/netpilot_theme.dart';
import '../app_strings.dart';
import '../design/experience_components.dart';
import '../bridge/models.dart';
import '../widgets/presentation.dart';
import 'domain_insight.dart';
import 'observation_rule_suggestion.dart';
import 'rule_explanation.dart';
import 'runtime_observation_panel_model.dart';
import 'runtime_session_scope.dart';
import 'runtime_traffic_summary.dart';
import 'value_formatters.dart';

const runtimeObservationsPanelSemanticsIdentifier =
    'netpilot.diagnostics.runtime_connections';
const runtimeObservationsRefreshSemanticsIdentifier =
    'netpilot.diagnostics.refresh_runtime_connections';
const runtimeObservationsFilterSemanticsIdentifier =
    'netpilot.diagnostics.runtime_filter';
const runtimeObservationsFilterResultsSemanticsIdentifier =
    'netpilot.diagnostics.runtime_filter_results';
const runtimeObservationsFilterSummarySemanticsIdentifier =
    'netpilot.diagnostics.runtime_filter_summary';
const runtimeObservationResultSemanticsIdentifier =
    'netpilot.diagnostics.runtime_filter_observation';
const runtimeObservationDetailsSemanticsIdentifier =
    'netpilot.diagnostics.runtime_observation_details';

class RuntimeObservationsPanel extends StatefulWidget {
  const RuntimeObservationsPanel({
    super.key,
    required this.config,
    this.evidenceScope,
    required this.smartRouting,
    required this.pathProbeResult,
    required this.refreshedAt,
    required this.refreshInProgress,
    required this.onRefresh,
    required this.onClear,
    required this.onReviewAndAddRule,
    required this.onReviewAndEditRule,
    required this.onClearCacheEntry,
    this.onBackToOverview,
    this.reviewFailures,
  });

  final RuntimeConfigView config;
  final RuntimeSessionScope? evidenceScope;
  final bool smartRouting;
  final PathProbeResultView? pathProbeResult;
  final DateTime? refreshedAt;
  final bool refreshInProgress;
  final VoidCallback? onBackToOverview;
  final Listenable? reviewFailures;
  final VoidCallback onRefresh;
  final VoidCallback onClear;
  final ValueChanged<RuleOverlayDraft> onReviewAndAddRule;
  final ValueChanged<RuleOverlayView> onReviewAndEditRule;
  final ValueChanged<DecisionCacheView> onClearCacheEntry;

  @override
  State<RuntimeObservationsPanel> createState() =>
      _RuntimeObservationsPanelState();
}

class _RuntimeObservationsPanelState extends State<RuntimeObservationsPanel>
    with AutomaticKeepAliveClientMixin<RuntimeObservationsPanel> {
  final _filterController = TextEditingController();
  final _filterAnchor = GlobalKey();

  @override
  void initState() {
    super.initState();
    widget.reviewFailures?.addListener(_showFailures);
  }

  void _showFailures() => _applyQuery('', mode: 'suspect');

  void _applyQuery(String query, {String mode = 'all'}) {
    FocusManager.instance.primaryFocus?.unfocus();
    _filterController.text = query;
    setState(() {
      _filterText = query;
      _filterMode = mode;
      _visibleItemLimit = defaultRuntimeObservationPanelLimit;
    });
    WidgetsBinding.instance.addPostFrameCallback((_) {
      final target = _filterAnchor.currentContext;
      if (target == null) return;
      Scrollable.ensureVisible(target,
          alignment: .1,
          duration: MediaQuery.disableAnimationsOf(target)
              ? Duration.zero
              : const Duration(milliseconds: 240),
          curve: Curves.easeOutCubic);
    });
  }

  @override
  void didUpdateWidget(RuntimeObservationsPanel oldWidget) {
    super.didUpdateWidget(oldWidget);
    if (widget.reviewFailures != oldWidget.reviewFailures) {
      oldWidget.reviewFailures?.removeListener(_showFailures);
      widget.reviewFailures?.addListener(_showFailures);
    }
    if (widget.config.profileId != oldWidget.config.profileId) {
      _filterController.clear();
      _filterText = '';
      _filterMode = 'all';
      _visibleItemLimit = defaultRuntimeObservationPanelLimit;
    }
  }

  void _selectFilter(String mode) {
    FocusManager.instance.primaryFocus?.unfocus();
    setState(() {
      _filterMode = mode;
      _visibleItemLimit = defaultRuntimeObservationPanelLimit;
    });
  }

  String _filterMode = 'all';
  String _filterText = '';
  int _visibleItemLimit = defaultRuntimeObservationPanelLimit;
  RuntimeConfigView? _cachedPanelConfig;
  PathProbeResultView? _cachedPanelProbeResult;
  bool? _cachedPanelSmartRouting;
  String _cachedPanelFilterMode = '';
  String _cachedPanelFilterText = '';
  int _cachedPanelItemLimit = 0;
  RuntimeObservationPanelModel? _cachedPanelData;

  @override
  void dispose() {
    widget.reviewFailures?.removeListener(_showFailures);
    _filterController.dispose();
    super.dispose();
  }

  @override
  bool get wantKeepAlive => true;

  @override
  Widget build(BuildContext context) {
    super.build(context);
    final t = context.t;
    final config = widget.config;
    final panelData = _panelData(config);
    final observations = panelData.observations;
    final samples = panelData.samples;
    final problemDomains = panelData.problemDomains;
    final insight = panelData.insight;
    final hasRuntimeData = panelData.hasRuntimeData;
    final partial = observations.length != panelData.matchingObservationCount ||
        samples.length != panelData.matchingMetricSampleCount;
    final colors = Theme.of(context).colorScheme;
    Widget filterChip(String mode, String title) => ChoiceChip(
          selected: _filterMode == mode,
          showCheckmark: false,
          label: Text(title),
          side: BorderSide.none,
          shape: const StadiumBorder(),
          backgroundColor: colors.surfaceContainerLow,
          selectedColor: colors.onSurface,
          labelStyle: Theme.of(context).textTheme.labelMedium?.copyWith(
                color: _filterMode == mode
                    ? colors.surface
                    : colors.onSurfaceVariant,
                fontWeight: FontWeight.w700,
              ),
          onSelected: (_) => _selectFilter(mode),
        );
    final filterResultsSemanticsIdentifier =
        _runtimeFilterResultsSemanticsIdentity(
      filterMode: _filterMode,
      filterText: _filterText,
    );
    final filterResultsHostLabel =
        _runtimeObservationHostsSemanticsLabel(observations);
    return Semantics(
      identifier: runtimeObservationsPanelSemanticsIdentifier,
      child: ExperienceSection(
        child: Padding(
          padding: const EdgeInsets.all(NetPilotSpacing.md),
          child: Column(
            crossAxisAlignment: CrossAxisAlignment.start,
            children: [
              OverflowBar(
                alignment: MainAxisAlignment.spaceBetween,
                overflowAlignment: OverflowBarAlignment.start,
                spacing: 6,
                children: [
                  Row(mainAxisSize: MainAxisSize.min, children: [
                    const ExperienceIconTile(Icons.manage_search_rounded,
                        tone: ExperienceTone.action, size: 30),
                    const SizedBox(width: 8),
                    Flexible(
                        child: Semantics(
                            header: true,
                            child: Text(t.runtimeConnections,
                                style:
                                    Theme.of(context).textTheme.titleMedium))),
                  ]),
                  Wrap(children: [
                    if (widget.onBackToOverview != null)
                      Tooltip(
                          message: t.isZh
                              ? '返回诊断总览'
                              : 'Back to diagnostics overview',
                          child: TextButton.icon(
                            key: const ValueKey(
                                'diagnostics-connections-overview'),
                            icon: const Icon(Icons.vertical_align_top_rounded,
                                size: 18),
                            onPressed: widget.onBackToOverview,
                            label: Text(t.isZh ? '总览' : 'Overview'),
                          )),
                    Semantics(
                      identifier: runtimeObservationsRefreshSemanticsIdentifier,
                      child: Tooltip(
                          message: t.refreshRuntimeData,
                          child: TextButton.icon(
                            onPressed: widget.refreshInProgress
                                ? null
                                : () {
                                    FocusManager.instance.primaryFocus
                                        ?.unfocus();
                                    widget.onRefresh();
                                  },
                            icon: widget.refreshInProgress
                                ? const SizedBox.square(
                                    dimension: 18,
                                    child: CircularProgressIndicator(
                                        strokeWidth: 2))
                                : const Icon(Icons.refresh_rounded, size: 18),
                            label: Text(t.isZh ? '刷新' : 'Refresh'),
                          )),
                    ),
                    Tooltip(
                        message: t.clearRuntimeDiagnostics,
                        child: TextButton.icon(
                          style: TextButton.styleFrom(
                              foregroundColor: colors.onSurfaceVariant),
                          onPressed:
                              widget.refreshInProgress ? null : widget.onClear,
                          icon:
                              const Icon(Icons.delete_sweep_outlined, size: 18),
                          label: Text(t.isZh ? '清除' : 'Clear'),
                        )),
                  ]),
                ],
              ),
              Text(
                widget.refreshedAt == null
                    ? t.runtimeRealtimeHint
                    : t.runtimeLastRefresh(
                        formatUnixTimestampMinute(
                          widget.refreshedAt!.millisecondsSinceEpoch ~/ 1000,
                        ),
                      ),
                style: Theme.of(context).textTheme.bodySmall,
              ),
              if (widget.evidenceScope case final scope?) ...[
                if (scope.sourceObservationsTruncated ||
                    scope.sourceMetricSamplesTruncated ||
                    scope.hasUnscopedRecords ||
                    scope.hasIndependentCoreSnapshots) ...[
                  const SizedBox(height: 6),
                  Text(
                      scope.hasIndependentCoreSnapshots
                          ? (t.isZh
                              ? '记录来自不同时间，暂时无法判断整体网络状态。'
                              : 'Records come from different times. Overall health is unknown.')
                          : (t.isZh
                              ? '部分记录未纳入，结果只包含本次连接。'
                              : 'Only matching records for this session are shown.'),
                      style: Theme.of(context)
                          .textTheme
                          .bodySmall
                          ?.copyWith(color: NetPilotTheme.caution)),
                ],
                ExpansionTile(
                  key:
                      PageStorageKey(('diagnostic-coverage', config.profileId)),
                  title: Text(
                      scope.sourceTrafficSummary.total > 0
                          ? t.diagnosticProtocolDetails
                          : (t.isZh ? '记录范围' : 'Record coverage'),
                      style: Theme.of(context)
                          .textTheme
                          .labelLarge
                          ?.copyWith(color: colors.onSurfaceVariant)),
                  tilePadding: EdgeInsets.zero,
                  collapsedShape: const Border(),
                  shape: const Border(),
                  expandedCrossAxisAlignment: CrossAxisAlignment.start,
                  children: [
                    _coverageSummary(context, scope),
                    if (scope.hasIndependentCoreSnapshots) ...[
                      const SizedBox(height: 4),
                      Text(
                        t.isZh
                            ? '连接记录和测试样本已分别读取，但与配置不是同一快照；综合网络状态暂时未知。'
                            : 'Connections and test samples were read independently from the configuration. Combined network health is currently unknown.',
                        style: Theme.of(context).textTheme.bodySmall,
                      ),
                    ],
                    if (!scope.hasCurrentTunnelOwner ||
                        scope.hasUnscopedRecords) ...[
                      const SizedBox(height: 4),
                      Text(
                        t.runtimeEvidenceExcluded(
                          scope.excludedObservationCount,
                          scope.excludedMetricSampleCount,
                          hasCurrentOwner: scope.hasCurrentTunnelOwner,
                        ),
                        style: Theme.of(context).textTheme.bodySmall,
                      ),
                    ],
                    if (scope.sourceTrafficSummary.total > 0)
                      Text(
                        t.runtimeReturnedTrafficSummary(
                          classified: scope.sourceTrafficSummary.total,
                          sourceTotal: scope.sourceObservationTotalCount,
                          uploadOnly: scope.sourceTrafficSummary.uploadOnly,
                          activeUploadOnly:
                              scope.sourceTrafficSummary.activeUploadOnly,
                          closedUploadOnly:
                              scope.sourceTrafficSummary.closedUploadOnly,
                          downloadOnly: scope.sourceTrafficSummary.downloadOnly,
                          bidirectional:
                              scope.sourceTrafficSummary.bidirectional,
                          noTraffic: scope.sourceTrafficSummary.noTraffic,
                          tcp: scope.sourceTrafficSummary.tcp,
                          udp: scope.sourceTrafficSummary.udp,
                          unknownTransport:
                              scope.sourceTrafficSummary.unknownTransport,
                        ),
                        style: Theme.of(context).textTheme.bodySmall,
                      ),
                  ],
                ),
              ],
              const SizedBox(height: 12),
              Semantics(
                key: _filterAnchor,
                identifier: runtimeObservationsFilterSemanticsIdentifier,
                textField: true,
                value: _filterText,
                onSetText: _setFilterTextFromSemantics,
                child: TextField(
                  controller: _filterController,
                  keyboardType: TextInputType.url,
                  textInputAction: TextInputAction.search,
                  autocorrect: false,
                  enableSuggestions: false,
                  enableIMEPersonalizedLearning: false,
                  onSubmitted: (_) =>
                      FocusManager.instance.primaryFocus?.unfocus(),
                  decoration: InputDecoration(
                    labelText: t.runtimeDataFilter,
                    hintText: t.isZh ? '域名或出口' : 'Host or exit',
                    prefixIcon: const Icon(Icons.search_outlined),
                    suffixIcon: _filterText.isEmpty
                        ? null
                        : IconButton(
                            tooltip: t.clearRuntimeDataFilter,
                            onPressed: () {
                              _filterController.clear();
                              setState(() {
                                _filterText = '';
                                _visibleItemLimit =
                                    defaultRuntimeObservationPanelLimit;
                              });
                            },
                            icon: const Icon(Icons.close_outlined),
                          ),
                    border: const OutlineInputBorder(),
                  ),
                  onChanged: (value) => setState(() {
                    _filterText = value;
                    _visibleItemLimit = defaultRuntimeObservationPanelLimit;
                  }),
                ),
              ),
              Semantics(
                key: ValueKey<String>(filterResultsSemanticsIdentifier),
                identifier: filterResultsSemanticsIdentifier,
                container: true,
                explicitChildNodes: true,
                label: filterResultsHostLabel,
                child: Column(
                  crossAxisAlignment: CrossAxisAlignment.start,
                  children: [
                    if (hasRuntimeData) ...[
                      const SizedBox(height: 8),
                      Wrap(
                        spacing: 8,
                        runSpacing: 8,
                        children: [
                          filterChip('all', t.runtimeFilterAll),
                          filterChip('suspect', t.runtimeFilterSuspect),
                          filterChip('active', t.runtimeFilterActive),
                          filterChip(
                              'observations', t.runtimeFilterObservations),
                          filterChip('samples', t.runtimeFilterSamples),
                        ],
                      ),
                    ],
                    const SizedBox(height: 8),
                    Semantics(
                      identifier:
                          runtimeObservationsFilterSummarySemanticsIdentifier,
                      container: true,
                      excludeSemantics: true,
                      label: t.runtimeFilterSemanticsSummary(
                        _filterText,
                        observations.length,
                        panelData.matchingObservationCount,
                        samples.length,
                        panelData.matchingMetricSampleCount,
                      ),
                      child: hasRuntimeData
                          ? Text(
                              partial
                                  ? t.runtimeFilterCoverage(
                                      observations.length,
                                      panelData.matchingObservationCount,
                                      samples.length,
                                      panelData.matchingMetricSampleCount)
                                  : t.runtimeFilterResult(
                                      panelData.matchingObservationCount,
                                      panelData.matchingMetricSampleCount),
                              style: Theme.of(context)
                                  .textTheme
                                  .bodySmall
                                  ?.copyWith(color: colors.onSurfaceVariant))
                          : Text(widget.evidenceScope?.hasCurrentTunnelOwner ==
                                  true
                              ? (t.isZh
                                  ? '本次连接暂无记录。打开目标应用后刷新。'
                                  : 'No records yet. Open the app you want to check, then refresh.')
                              : t.noRuntimeObservations),
                    ),
                    if (insight != null) ...[
                      const SizedBox(height: 8),
                      _DomainTroubleshootInsightPanel(
                        insight: insight,
                        suggestedRule: _ruleDraftForInsight(config, insight),
                        onReviewAndAddRule: widget.onReviewAndAddRule,
                        onReviewAndEditRule: widget.onReviewAndEditRule,
                        onClearCacheEntry: widget.onClearCacheEntry,
                      ),
                    ],
                    if (hasRuntimeData &&
                        observations.isEmpty &&
                        samples.isEmpty &&
                        (insight == null || insight.caches.isEmpty)) ...[
                      const SizedBox(height: 12),
                      Text(t.noFilteredRuntimeData),
                      if (_filterText.isNotEmpty || _filterMode != 'all')
                        TextButton.icon(
                          key: const ValueKey('diagnostics-reset-filter'),
                          onPressed: () => _applyQuery(''),
                          icon: const Icon(Icons.filter_alt_off_outlined,
                              size: 17),
                          label: Text(t.isZh ? '显示全部' : 'Show all'),
                        ),
                    ],
                    if (panelData.suspectObservations.isNotEmpty) ...[
                      const SizedBox(height: 12),
                      Text(
                        t.suspectConnections,
                        style: Theme.of(context).textTheme.titleSmall,
                      ),
                      const SizedBox(height: 4),
                      for (final observation in panelData.suspectObservations)
                        _RuntimeObservationTile(
                          key: ValueKey<String>(
                            _runtimeObservationElementIdentity(observation),
                          ),
                          observation: observation,
                          draft: ruleDraftForObservation(config, observation),
                          onReviewAndAddRule: widget.onReviewAndAddRule,
                        ),
                    ],
                    if (panelData.normalObservations.isNotEmpty) ...[
                      const SizedBox(height: 12),
                      if (panelData.suspectObservations.isNotEmpty)
                        Text(
                          t.isZh ? '其他连接' : 'Other connections',
                          style: Theme.of(context).textTheme.titleSmall,
                        ),
                      const SizedBox(height: 4),
                      for (final observation in panelData.normalObservations)
                        _RuntimeObservationTile(
                          key: ValueKey<String>(
                            _runtimeObservationElementIdentity(observation),
                          ),
                          observation: observation,
                          draft: ruleDraftForObservation(config, observation),
                          onReviewAndAddRule: widget.onReviewAndAddRule,
                        ),
                    ],
                    if (samples.isNotEmpty) ...[
                      const SizedBox(height: 12),
                      Text(
                        t.recentSamples,
                        style: Theme.of(context).textTheme.titleSmall,
                      ),
                      const SizedBox(height: 4),
                      for (final sample in samples)
                        _MetricSampleTile(sample: sample),
                    ],
                    if (panelData.matchingObservationCount >
                            observations.length ||
                        panelData.matchingMetricSampleCount >
                            samples.length) ...[
                      const SizedBox(height: 12),
                      OutlinedButton.icon(
                        onPressed: () => setState(
                          () => _visibleItemLimit +=
                              defaultRuntimeObservationPanelLimit,
                        ),
                        icon: const Icon(Icons.expand_more),
                        label: Text(
                          t.runtimeShowMore(
                            panelData.matchingObservationCount -
                                observations.length,
                            panelData.matchingMetricSampleCount -
                                samples.length,
                          ),
                        ),
                      ),
                    ],
                  ],
                ),
              ),
              const SizedBox(height: 12),
              ExpansionTile(
                key: PageStorageKey(('diagnostic-metrics', config.profileId)),
                title: Text(
                    t.isZh ? '采样与选路设置' : 'Collection and routing settings',
                    style: Theme.of(context).textTheme.labelLarge),
                tilePadding: EdgeInsets.zero,
                collapsedShape: const Border(),
                shape: const Border(),
                children: [
                  Wrap(
                    spacing: 8,
                    runSpacing: 8,
                    children: [
                      Metric(
                        label: t.runtimeLearning,
                        value: config.runtimePolicy.enabled
                            ? t.enabled
                            : t.disabled,
                      ),
                      Metric(
                        label: t.runtimeLogLevel,
                        wrapValue: true,
                        value: t.runtimeLogLevelLabel(
                            config.runtimePolicy.logLevel),
                      ),
                      Metric(
                        label: t.decisionCache,
                        value: '${config.decisionCache.length}',
                      ),
                      Metric(
                        label: t.runtimeConnections,
                        value: '${config.observations.length}',
                      ),
                      Metric(
                        label: t.activeConnections,
                        value: '${panelData.activeObservationCount}',
                      ),
                      Metric(
                        label: t.suspectConnections,
                        value: '${panelData.suspectObservationCount}',
                      ),
                      Metric(
                        label: t.recentSamples,
                        value: '${config.metricSamples.length}',
                      ),
                      Metric(
                        label: t.suspectThreshold,
                        value: t.suspectThresholdLabel(
                          config.runtimePolicy.suspectThreshold,
                        ),
                      ),
                      Metric(
                        label: t.probeTimeout,
                        value: t.probeTimeoutLabel(
                            config.runtimePolicy.probeTimeoutMs),
                      ),
                    ],
                  ),
                ],
              ),
              if (problemDomains.isNotEmpty) ...[
                const SizedBox(height: 12),
                Text(
                  t.problemDomains,
                  style: Theme.of(context).textTheme.titleSmall,
                ),
                const SizedBox(height: 6),
                Wrap(
                  spacing: 8,
                  runSpacing: 8,
                  children: [
                    for (final summary in problemDomains)
                      ActionChip(
                        avatar: Icon(
                          summary.suspectCount > 0 ||
                                  summary.failedSampleCount > 0
                              ? Icons.warning_amber_outlined
                              : Icons.radio_button_checked,
                          size: 18,
                        ),
                        label: Text(t.problemDomainChip(
                          summary.host,
                          summary.suspectCount,
                          summary.failedSampleCount,
                          summary.activeCount,
                        )),
                        onPressed: () => _applyQuery(summary.host),
                      ),
                  ],
                ),
              ],
            ],
          ),
        ),
      ),
    );
  }

  Widget _coverageSummary(BuildContext context, RuntimeSessionScope scope) =>
      Padding(
          padding: const EdgeInsets.only(bottom: 6),
          child: Semantics(
              container: true,
              child: Text(
                context.t.runtimeEvidenceLoadedCoverage(
                  scope.config.observations.length,
                  scope.sourceObservationReturnedCount,
                  scope.sourceObservationTotalCount,
                  scope.config.metricSamples.length,
                  scope.sourceMetricSampleReturnedCount,
                  scope.sourceMetricSampleTotalCount,
                  exactObservations: scope
                      .observationCoverage.exactOwnerRetainedWindowComplete,
                  exactMetricSamples: scope
                      .metricSampleCoverage.exactOwnerRetainedWindowComplete,
                ),
                style: Theme.of(context).textTheme.bodySmall,
              )));

  RuntimeObservationPanelModel _panelData(RuntimeConfigView config) {
    if (identical(_cachedPanelConfig, config) &&
        identical(_cachedPanelProbeResult, widget.pathProbeResult) &&
        _cachedPanelSmartRouting == widget.smartRouting &&
        _cachedPanelFilterMode == _filterMode &&
        _cachedPanelFilterText == _filterText &&
        _cachedPanelItemLimit == _visibleItemLimit &&
        _cachedPanelData != null) {
      return _cachedPanelData!;
    }

    final data = buildRuntimeObservationPanelModel(
      config: config,
      smartRouting: widget.smartRouting,
      filterMode: _filterMode,
      filterText: _filterText,
      pathProbeResult: widget.pathProbeResult,
      maxItems: _visibleItemLimit,
    );
    _cachedPanelConfig = config;
    _cachedPanelProbeResult = widget.pathProbeResult;
    _cachedPanelSmartRouting = widget.smartRouting;
    _cachedPanelFilterMode = _filterMode;
    _cachedPanelFilterText = _filterText;
    _cachedPanelItemLimit = _visibleItemLimit;
    _cachedPanelData = data;
    return data;
  }

  void _setFilterTextFromSemantics(String value) {
    _filterController.value = TextEditingValue(
      text: value,
      selection: TextSelection.collapsed(offset: value.length),
    );
    setState(() {
      _filterText = value;
      _visibleItemLimit = defaultRuntimeObservationPanelLimit;
    });
  }
}

class _DomainTroubleshootInsightPanel extends StatelessWidget {
  const _DomainTroubleshootInsightPanel({
    required this.insight,
    required this.suggestedRule,
    required this.onReviewAndAddRule,
    required this.onReviewAndEditRule,
    required this.onClearCacheEntry,
  });

  final DomainTroubleshootInsight insight;
  final RuleOverlayDraft? suggestedRule;
  final ValueChanged<RuleOverlayDraft> onReviewAndAddRule;
  final ValueChanged<RuleOverlayView> onReviewAndEditRule;
  final ValueChanged<DecisionCacheView> onClearCacheEntry;

  @override
  Widget build(BuildContext context) {
    final t = context.t;
    final colors = Theme.of(context).colorScheme;
    final severityColor = switch (insight.severity) {
      DomainTroubleshootSeverity.error => colors.error,
      DomainTroubleshootSeverity.warning => colors.tertiary,
      DomainTroubleshootSeverity.success => colors.primary,
      DomainTroubleshootSeverity.neutral => colors.outline,
    };
    final background = switch (insight.severity) {
      DomainTroubleshootSeverity.error => colors.errorContainer,
      DomainTroubleshootSeverity.warning => colors.tertiaryContainer,
      DomainTroubleshootSeverity.success => colors.secondaryContainer,
      DomainTroubleshootSeverity.neutral => colors.surfaceContainerHighest,
    };
    final evidence = [
      ..._ruleExplanationEvidence(context, insight.ruleExplanation),
      ..._domainInsightEvidence(t, insight),
    ];
    return Container(
      width: double.infinity,
      padding: const EdgeInsets.all(NetPilotSpacing.md),
      decoration: BoxDecoration(
        color: background,
        border: Border.all(color: severityColor),
        borderRadius: BorderRadius.circular(NetPilotRadii.control),
      ),
      child: Column(
        crossAxisAlignment: CrossAxisAlignment.start,
        children: [
          Row(
            children: [
              Icon(_domainInsightIcon(insight.severity), color: severityColor),
              const SizedBox(width: 8),
              Expanded(
                child: Text(
                  insight.severity == DomainTroubleshootSeverity.neutral ||
                          insight.severity == DomainTroubleshootSeverity.success
                      ? t.domainActivityTitle
                      : t.domainInsightTitle,
                  style: Theme.of(context).textTheme.titleSmall,
                ),
              ),
            ],
          ),
          const SizedBox(height: 6),
          Text(
            t.domainInsightFor(insight.host),
            maxLines: 1,
            overflow: TextOverflow.ellipsis,
          ),
          const SizedBox(height: 4),
          Text(_domainInsightReason(t, insight)),
          const SizedBox(height: 8),
          Row(
            crossAxisAlignment: CrossAxisAlignment.start,
            children: [
              const Icon(Icons.fact_check_outlined, size: 18),
              const SizedBox(width: 6),
              Expanded(child: Text(t.routingExplanationEvidenceBoundary)),
            ],
          ),
          const SizedBox(height: 8),
          Wrap(
            spacing: 8,
            runSpacing: 8,
            children: [
              Metric(
                label: t.runtimeFilterAll,
                wrapValue: true,
                value: t.domainInsightCounts(
                  insight.observations.length,
                  insight.samples.length,
                  insight.caches.length,
                ),
              ),
              if (insight.pathProbeMatches)
                Metric(
                  label: t.pathDiagnostics,
                  value: t.domainInsightProbeEvidence(
                    insight.pathProbeOkCount,
                    insight.pathProbeFailedCount,
                  ),
                ),
            ],
          ),
          if (evidence.isNotEmpty) ...[
            const SizedBox(height: 8),
            for (final item in evidence)
              Padding(
                padding: const EdgeInsets.only(top: 4),
                child: Row(
                  crossAxisAlignment: CrossAxisAlignment.start,
                  children: [
                    const Icon(Icons.chevron_right, size: 18),
                    const SizedBox(width: 4),
                    Expanded(child: Text(item)),
                  ],
                ),
              ),
          ],
          if (_hasExplanationAction(
              insight.ruleExplanation, suggestedRule)) ...[
            const SizedBox(height: 8),
            _RuleExplanationActionButton(
              explanation: insight.ruleExplanation,
              suggestedRule: suggestedRule,
              onReviewAndAddRule: onReviewAndAddRule,
              onReviewAndEditRule: onReviewAndEditRule,
              onClearCacheEntry: onClearCacheEntry,
            ),
          ],
        ],
      ),
    );
  }
}

class _RuleExplanationActionButton extends StatelessWidget {
  const _RuleExplanationActionButton({
    required this.explanation,
    required this.suggestedRule,
    required this.onReviewAndAddRule,
    required this.onReviewAndEditRule,
    required this.onClearCacheEntry,
  });

  final RuleExplanation explanation;
  final RuleOverlayDraft? suggestedRule;
  final ValueChanged<RuleOverlayDraft> onReviewAndAddRule;
  final ValueChanged<RuleOverlayView> onReviewAndEditRule;
  final ValueChanged<DecisionCacheView> onClearCacheEntry;

  @override
  Widget build(BuildContext context) {
    final t = context.t;
    return Wrap(
      spacing: 8,
      runSpacing: 8,
      children: [
        if (explanation.rollback == RuleExplanationRollback.clearCache &&
            explanation.decisionCache != null)
          OutlinedButton.icon(
            onPressed: () => onClearCacheEntry(explanation.decisionCache!),
            icon: const Icon(Icons.delete_sweep_outlined),
            label: Text(t.clearCacheEntry),
          ),
        if (explanation.rollback == RuleExplanationRollback.editRule &&
            explanation.ruleOverlay != null)
          OutlinedButton.icon(
            onPressed: () => onReviewAndEditRule(explanation.ruleOverlay!),
            icon: const Icon(Icons.edit_outlined),
            label: Text(t.editRule),
          ),
        if (explanation.rollback == RuleExplanationRollback.addRule &&
            suggestedRule != null)
          OutlinedButton.icon(
            onPressed: () => onReviewAndAddRule(suggestedRule!),
            icon: const Icon(Icons.add_road_outlined),
            label: Text(t.createRuleFromObservation),
          ),
      ],
    );
  }
}

class _RuntimeObservationTile extends StatefulWidget {
  const _RuntimeObservationTile({
    super.key,
    required this.observation,
    required this.draft,
    required this.onReviewAndAddRule,
  });

  final RuntimeObservationView observation;
  final RuleOverlayDraft? draft;
  final ValueChanged<RuleOverlayDraft> onReviewAndAddRule;

  @override
  State<_RuntimeObservationTile> createState() =>
      _RuntimeObservationTileState();
}

class _RuntimeObservationTileState extends State<_RuntimeObservationTile> {
  bool _expanded = false;

  void _toggle() => setState(() => _expanded = !_expanded);

  @override
  Widget build(BuildContext context) =>
      ExperienceAnimatedSize(child: _row(context));

  Widget _row(BuildContext context) {
    final t = context.t;
    final observation = widget.observation;
    final ruleDraft = widget.draft;
    final identifier = _runtimeObservationSemanticsIdentifier(observation);
    final detailsIdentifier = identifier.replaceFirst(
      runtimeObservationResultSemanticsIdentifier,
      runtimeObservationDetailsSemanticsIdentifier,
    );
    final localizations = MaterialLocalizations.of(context);
    final trafficShape = runtimeTrafficShape(observation);
    final resolvedPathHops = runtimeResolvedPathHops(observation);
    final title = observation.host.isNotEmpty
        ? observation.host
        : observation.destination.isNotEmpty
            ? observation.destination
            : t.destination;
    final details = <String>[
      '${t.connectionState}: ${t.runtimeConnectionState(observation.state)}',
      '${t.transportProtocol}: '
          '${t.runtimeTransportProtocol(observation.network)}',
      if (observation.host.isNotEmpty) '${t.runtimeHost}: ${observation.host}',
      if (observation.destination.isNotEmpty)
        '${t.destination}: ${observation.destination}',
      if (observation.rule.isNotEmpty) '${t.matchedRule}: ${observation.rule}',
      if (observation.outbound.isNotEmpty)
        '${t.outbound}: ${observation.outbound}',
      if (observation.outboundType.isNotEmpty)
        '${t.outboundType}: ${observation.outboundType}',
      if (resolvedPathHops.isNotEmpty)
        '${t.connectionChain}: ${resolvedPathHops.join(' → ')}',
      '${t.traffic}: ${t.uploadTraffic} ${formatByteCount(observation.uploadBytes)} · '
          '${t.downloadTraffic} ${formatByteCount(observation.downloadBytes)}',
      if (trafficShape == RuntimeTrafficShape.uploadOnly)
        '${t.trafficAssessment}: '
            '${t.runtimeUploadOnlyAssessment(
          active: observation.active,
          suspect: observation.actionableFailure,
          network: observation.network,
        )}',
      if (observation.recoveredReply)
        t.runtimeReplyObserved
      else if (observation.reason.isNotEmpty && !observation.noReplySignal)
        '${t.reason}: ${t.runtimeFailureReason(observation.reason)}',
      if (observation.lastEventAt > 0)
        '${t.observedAt}: ${formatUnixTimestampMinute(observation.lastEventAt)}',
    ];
    final stateAndProtocol = [
      t.runtimeConnectionState(observation.state),
      if (observation.network.isNotEmpty)
        t.runtimeTransportProtocol(observation.network),
    ].join(' · ');
    final upload = formatByteCount(observation.uploadBytes);
    final download = formatByteCount(observation.downloadBytes);
    final summary = [
      '$stateAndProtocol · ↑ $upload · ↓ $download',
      if (observation.outbound.isNotEmpty)
        '${t.outbound}: ${observation.outbound}',
    ].join('\n');
    final summarySemantics = [
      '$stateAndProtocol · ${t.uploadTraffic} $upload · '
          '${t.downloadTraffic} $download',
      if (observation.outbound.isNotEmpty)
        '${t.outbound}: ${observation.outbound}',
    ].join('\n');
    return Column(
      crossAxisAlignment: CrossAxisAlignment.stretch,
      children: [
        Semantics(
          identifier: identifier,
          container: true,
          button: true,
          expanded: _expanded,
          label: [
            title,
            summarySemantics,
            if (observation.actionableFailure) t.suspectConnections,
          ].join('\n'),
          onTap: _toggle,
          onTapHint: _expanded
              ? localizations.expansionTileExpandedTapHint
              : localizations.expansionTileCollapsedTapHint,
          child: ExcludeSemantics(
            child: ListTile(
              contentPadding:
                  const EdgeInsets.symmetric(vertical: NetPilotSpacing.xxs),
              minTileHeight: NetPilotLayout.minimumTouchTarget,
              onTap: _toggle,
              leading: Icon(
                observation.actionableFailure
                    ? Icons.warning_amber_outlined
                    : observation.active
                        ? Icons.radio_button_checked
                        : observation.downloadBytes == 0
                            ? Icons.info_outline
                            : Icons.check_circle_outline,
                color: observation.actionableFailure
                    ? Theme.of(context).colorScheme.error
                    : Theme.of(context).colorScheme.onSurfaceVariant,
              ),
              title: Text(title, maxLines: 1, overflow: TextOverflow.ellipsis),
              subtitle:
                  Text(summary, maxLines: 2, overflow: TextOverflow.ellipsis),
              trailing: Icon(_expanded ? Icons.expand_less : Icons.expand_more),
            ),
          ),
        ),
        if (_expanded)
          Semantics(
            identifier: detailsIdentifier,
            container: true,
            explicitChildNodes: true,
            child: Padding(
              padding: const EdgeInsets.only(bottom: NetPilotSpacing.sm),
              child: Column(
                crossAxisAlignment: CrossAxisAlignment.stretch,
                children: [
                  Text(
                    t.diagnosticConnectionDetails,
                    style: Theme.of(context).textTheme.titleSmall,
                  ),
                  const SizedBox(height: NetPilotSpacing.xs),
                  SelectableText(details.join('\n')),
                  if (ruleDraft != null)
                    Padding(
                      padding: const EdgeInsets.only(top: NetPilotSpacing.sm),
                      child: Align(
                        alignment: Alignment.centerRight,
                        child: OutlinedButton.icon(
                          onPressed: () => widget.onReviewAndAddRule(ruleDraft),
                          icon: const Icon(Icons.add_road_outlined),
                          label: Text(t.createRuleFromObservation),
                        ),
                      ),
                    ),
                ],
              ),
            ),
          ),
      ],
    );
  }
}

String _runtimeObservationElementIdentity(
  RuntimeObservationView observation,
) {
  if (observation.id.isNotEmpty) {
    return observation.id;
  }
  return '${observation.profileId}\u001f${observation.host}\u001f'
      '${observation.destination}\u001f${observation.createdAt}\u001f'
      '${observation.observedAt}';
}

String _runtimeFilterResultsSemanticsIdentity({
  required String filterMode,
  required String filterText,
}) {
  final digest = sha256.convert(
    utf8.encode('$filterMode\u001f${filterText.trim().toLowerCase()}'),
  );
  return '$runtimeObservationsFilterResultsSemanticsIdentifier.$digest';
}

String _runtimeObservationHostsSemanticsLabel(
  Iterable<RuntimeObservationView> observations,
) {
  final normalizedHosts = <String>{};
  final hosts = <String>[];
  for (final observation in observations) {
    final host = observation.host.trim();
    if (host.isEmpty || !normalizedHosts.add(host.toLowerCase())) {
      continue;
    }
    hosts.add(host);
  }
  return hosts.join('\n');
}

String _runtimeObservationSemanticsIdentifier(
  RuntimeObservationView observation,
) {
  final digest = sha256.convert(
    utf8.encode(_runtimeObservationElementIdentity(observation)),
  );
  return '$runtimeObservationResultSemanticsIdentifier.$digest';
}

bool _hasExplanationAction(
  RuleExplanation explanation,
  RuleOverlayDraft? suggestedRule,
) {
  return switch (explanation.rollback) {
    RuleExplanationRollback.clearCache => explanation.decisionCache != null,
    RuleExplanationRollback.editRule => explanation.ruleOverlay != null,
    RuleExplanationRollback.addRule => suggestedRule != null,
    RuleExplanationRollback.none => false,
  };
}

RuleOverlayDraft? _ruleDraftForInsight(
  RuntimeConfigView config,
  DomainTroubleshootInsight insight,
) {
  for (final observation in insight.observations) {
    final draft = ruleDraftForObservation(config, observation);
    if (draft != null) {
      return draft;
    }
  }
  return null;
}

class _MetricSampleTile extends StatelessWidget {
  const _MetricSampleTile({required this.sample});

  final MetricSampleView sample;

  @override
  Widget build(BuildContext context) {
    final t = context.t;
    final status = sample.inconclusive
        ? t.diagnosticUnknown
        : sample.confirmedSuccess
            ? t.succeeded
            : t.failed;
    final details = <String>[
      sample.path.label,
      status,
      if (sample.latencyMs > 0) '${t.latency}: ${sample.latencyMs} ms',
      if (sample.throughputBps > 0)
        '${t.throughput}: ${formatThroughputBps(sample.throughputBps)}',
      if (sample.transferBytes > 0)
        '${t.traffic}: ${formatByteCount(sample.transferBytes)}',
      if (sample.failureReason.isNotEmpty)
        '${t.reason}: ${t.runtimeFailureReason(sample.failureReason)}',
      if (sample.recordedAt > 0)
        '${t.observedAt}: ${formatUnixTimestampMinute(sample.recordedAt)}',
    ];
    return ListTile(
      contentPadding: EdgeInsets.zero,
      leading: Icon(
        sample.inconclusive
            ? Icons.info_outline
            : sample.confirmedSuccess
                ? Icons.check_circle_outline
                : Icons.error_outline,
      ),
      title: Text(matchTitle(context, sample.matchKind, sample.matchValue)),
      subtitle: Text(details.join(' · ')),
    );
  }
}

IconData _domainInsightIcon(DomainTroubleshootSeverity severity) {
  return switch (severity) {
    DomainTroubleshootSeverity.error => Icons.error_outline,
    DomainTroubleshootSeverity.warning => Icons.warning_amber_outlined,
    DomainTroubleshootSeverity.success => Icons.check_circle_outline,
    DomainTroubleshootSeverity.neutral => Icons.info_outline,
  };
}

String _domainInsightReason(
  AppStrings t,
  DomainTroubleshootInsight insight,
) {
  if (insight.keywordQuery) {
    return t.domainInsightKeywordQuery(insight.host);
  }
  if (insight.observations.isEmpty &&
      insight.samples.isEmpty &&
      insight.caches.isEmpty &&
      !insight.pathProbeMatches) {
    return t.domainInsightNoData;
  }
  if (insight.pathProbeAllFailed) {
    if (insight.pathProbeCoverageIncomplete) {
      return t.domainInsightIncompleteAllProbeFailed;
    }
    return t.domainInsightAllProbeFailed;
  }
  if (insight.cachedPathHasRecentFailure && insight.caches.isNotEmpty) {
    return t.domainInsightCachedFailedPath(
      insight.caches.first.selectedPath.label,
    );
  }
  if (insight.suspectCount > 0) {
    return t.domainInsightSuspectTraffic;
  }
  if (insight.failedSampleCount > 0 && insight.successSampleCount == 0) {
    return t.domainInsightFailedSamples;
  }
  if (insight.pathProbeCoverageIncomplete) {
    return t.domainInsightIncompleteProbe;
  }
  if (insight.pathProbePartiallyFailed) {
    return t.domainInsightPartialProbeFailed;
  }
  if (insight.activeCount > 0) {
    return t.domainInsightActiveConnections;
  }
  if (insight.successSampleCount > 0 || insight.pathProbeOkCount > 0) {
    return t.domainInsightReachableElsewhere;
  }
  if (insight.observations
          .any((row) => row.uploadBytes > 0 && row.downloadBytes == 0) ||
      insight.samples.any((sample) => sample.inconclusive)) {
    return t.diagnosticRuntimeInconclusive;
  }
  return t.domainInsightNoClearFailure;
}

List<String> _domainInsightEvidence(
  AppStrings t,
  DomainTroubleshootInsight insight,
) {
  final out = <String>[];
  if (!insight.smartRouting) {
    out.add(t.domainInsightOverrideDisabled);
  }
  if (insight.keywordQuery && insight.matchedHosts.isNotEmpty) {
    out.add(t.domainInsightMatchedHosts(
      insight.matchedHosts.take(5).join(', '),
    ));
  }
  if (insight.pathProbeMatches) {
    if (insight.pathProbeCoverageIncomplete) {
      out.add(t.diagnosticPathTruncated(
        insight.pathProbeOkCount,
        insight.pathProbeReturnedCount,
        insight.pathProbeTotalCount,
      ));
    } else {
      out.add(t.domainInsightProbeEvidence(
        insight.pathProbeOkCount,
        insight.pathProbeFailedCount,
      ));
    }
  }
  if (insight.activeCount > 0) {
    out.add(t.domainInsightActiveEvidence(insight.activeCount));
  }
  final latestObservation =
      insight.observations.isEmpty ? null : insight.observations.first;
  if (latestObservation != null &&
      (latestObservation.rule.isNotEmpty ||
          latestObservation.outbound.isNotEmpty ||
          latestObservation.chain.isNotEmpty)) {
    out.add(t.domainInsightActualRoute(
      runtimeActualRouteEvidence(latestObservation),
    ));
  }
  final failedSample = _firstFailedSample(insight.samples);
  if (failedSample != null) {
    out.add(t.domainInsightFailedSample(
      failedSample.path.label,
      t.runtimeFailureReason(failedSample.failureReason),
    ));
  }
  if (insight.caches.isNotEmpty) {
    out.add(t.domainInsightCachePath(
      insight.caches.first.selectedPath.label,
      t.cacheReason(insight.caches.first.reason),
    ));
  }
  return out;
}

List<String> _ruleExplanationEvidence(
  BuildContext context,
  RuleExplanation explanation,
) {
  final t = context.t;
  final out = <String>[
    '${t.pathSource}: ${_ruleExplanationLayerLabel(t, explanation.layer)}',
  ];
  if (explanation.matchKind.isNotEmpty) {
    out.add(
      '${t.rules}: ${matchTitle(
        context,
        explanation.matchKind,
        explanation.matchValue,
      )}',
    );
  }
  final selectedPath = explanation.selectedPath;
  if (selectedPath != null) {
    out.add('${t.selectedPath}: ${selectedPath.label}');
    if (explanation.layer == RuleExplanationLayer.fixedOverlay) {
      out.add(t.domainInsightFixedPathBoundary(selectedPath.label));
    }
  }
  if (explanation.candidatePaths.length > 1) {
    out.add(
      '${t.candidatePaths}: ${explanation.candidatePaths.map((path) => path.label).join(' -> ')}',
    );
  }
  if (explanation.strategy.isNotEmpty) {
    out.add('${t.ruleStrategy}: ${t.strategy(explanation.strategy)}');
  }
  if (explanation.reason.isNotEmpty) {
    out.add('${t.reason}: ${_ruleExplanationReason(t, explanation)}');
  }
  final rollback = _ruleExplanationRollbackLabel(t, explanation.rollback);
  if (rollback.isNotEmpty) {
    out.add('${t.needsAction}: $rollback');
  }
  return out;
}

String _ruleExplanationLayerLabel(
  AppStrings t,
  RuleExplanationLayer layer,
) {
  return switch (layer) {
    RuleExplanationLayer.decisionCache => t.decisionCache,
    RuleExplanationLayer.fixedOverlay => t.fixedPath,
    RuleExplanationLayer.ruleOverlay => t.pathSourceLabel('rule_overlay'),
    RuleExplanationLayer.importedStaticRule => t.staticRules,
    RuleExplanationLayer.runtimePolicy => t.pathSourceLabel('runtime_policy'),
    RuleExplanationLayer.availablePaths => t.pathSourceLabel('available_paths'),
    RuleExplanationLayer.disabled => t.smartRouting,
    RuleExplanationLayer.unknown => t.unknown,
  };
}

String _ruleExplanationReason(
  AppStrings t,
  RuleExplanation explanation,
) {
  if (explanation.layer == RuleExplanationLayer.decisionCache) {
    return t.cacheReason(explanation.reason);
  }
  if (explanation.reason == 'netpilot override disabled') {
    return t.domainInsightOverrideDisabled;
  }
  return t.cacheReason(explanation.reason);
}

String _ruleExplanationRollbackLabel(
  AppStrings t,
  RuleExplanationRollback rollback,
) {
  return switch (rollback) {
    RuleExplanationRollback.clearCache => t.clearCacheEntry,
    RuleExplanationRollback.editRule => t.editRule,
    RuleExplanationRollback.addRule => t.createRuleFromObservation,
    RuleExplanationRollback.none => '',
  };
}

MetricSampleView? _firstFailedSample(List<MetricSampleView> samples) {
  for (final sample in samples) {
    if (sample.actionableFailure) {
      return sample;
    }
  }
  return null;
}
