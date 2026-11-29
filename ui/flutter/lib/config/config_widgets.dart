import 'dart:async';

import 'package:flutter/material.dart';

import '../app/netpilot_theme.dart';
import '../app_strings.dart';
import '../bridge/daily_use_models.dart';
import '../bridge/models.dart';
import '../design/connection_controls.dart';
import '../design/experience_components.dart';
import '../diagnostics/compiled_rule_presentation.dart';
import '../diagnostics/rule_explanation.dart';
import '../diagnostics/value_formatters.dart';
import '../home/home_network_inspector.dart';
import '../profile/profile_editor_state.dart';
import '../profile/profile_hydration_state.dart';
import '../profile/profile_import_presentation.dart';
import '../profile/profile_import_state.dart';
import '../profile/profile_name_presentation.dart';
import '../profile/profile_setup_card.dart';
import '../profile/profile_widgets.dart';
import '../profile/profile_source_sheet.dart';
import '../widgets/presentation.dart';
import 'config_node_field.dart';

const configPickProfileFileSemanticsIdentifier =
    'netpilot.config.pick_profile_file';
const configSourcesSemanticsIdentifier = 'netpilot.config.sources';
const configMaintainProfileSemanticsIdentifier =
    'netpilot.config.maintain_profile';
const configSaveProfileSemanticsIdentifier = 'netpilot.config.save_profile';
const configDiscardProfileSemanticsIdentifier =
    'netpilot.config.discard_profile_changes';
const configPreviewProfileArtifactSemanticsIdentifier =
    'netpilot.config.preview_profile_artifact';
const configProfileArtifactPreviewSemanticsIdentifier =
    'netpilot.config.profile_artifact_preview';
const configPreviewResultSemanticsIdentifier = 'netpilot.config.preview_result';
const configPageScrollSemanticsIdentifier = 'netpilot.config.scroll';
const configPageScrollKey = ValueKey<String>('netpilot.config.scroll.view');
const configRawYamlSemanticsIdentifier = 'netpilot.config.raw_yaml';
const configRoutingSemanticsIdentifier = 'netpilot.advanced.policy';
const configRulesSemanticsIdentifier = 'netpilot.advanced.rules';
const importProfilePreviewCancelSemanticsIdentifier =
    'netpilot.import_preview.cancel';
const importProfilePreviewConfirmSemanticsIdentifier =
    'netpilot.import_preview.confirm';
const importProfilePreviewAssessmentSemanticsIdentifier =
    'netpilot.import_preview.assessment';
const importProfilePreviewTechnicalDetailsSemanticsIdentifier =
    'netpilot.import_preview.technical_details';
const importProfilePreviewNameSemanticsIdentifier =
    'netpilot.import_preview.profile_name';
const importProfilePreviewUseExistingSemanticsIdentifier =
    'netpilot.import_preview.use_existing';
const importProfilePreviewSaveCopySemanticsIdentifier =
    'netpilot.import_preview.save_copy';

class ConfigPage extends StatelessWidget {
  const ConfigPage({
    super.key,
    required this.profile,
    required this.editorSnapshot,
    this.profileHydration,
    this.hasSavedProfiles = false,
    required this.controller,
    required this.busy,
    required this.profileMutationBlocked,
    required this.compiledHash,
    required this.compiledConfig,
    required this.compiledWarnings,
    required this.compiledRuntimeRules,
    this.compiledExecutionSummary,
    this.runtimeConfig,
    this.onEditRuleSource,
    this.onClearCacheSource,
    required this.onPickFile,
    this.onLoadSample,
    required this.onSave,
    required this.onDiscard,
    required this.onPreview,
    this.onRetryProfileHydration,
    this.profiles = const [],
    this.profileEditorHasUnsavedChanges = false,
    this.profileManagerTunnelStatus,
    this.onSelectProfile,
    this.onSwitchConnectedProfile,
    this.onRenameProfile,
    this.onDeleteProfile,
    this.onMaintainProfile,
    this.profileMaintenanceClient,
    this.onReviewSubscriptionUpdate,
    this.onOpenLocalDrafts,
    this.onImportSubscription,
    this.onRestoreBackup,
    this.onOpenRouting,
    this.onOpenRules,
    this.onOpenAppScope,
    this.policyPresets,
    this.authorizationSummary,
    this.onViewNodeConnections,
  }) : assert(
          profileManagerTunnelStatus == null ||
              (onSelectProfile != null &&
                  onRenameProfile != null &&
                  onDeleteProfile != null),
        );

  final ProfileView? profile;
  final ProfileEditorSnapshot editorSnapshot;
  final ProfileHydrationState? profileHydration;
  final bool hasSavedProfiles;
  final TextEditingController controller;
  final bool busy;
  final bool profileMutationBlocked;
  final String? compiledHash;
  final String? compiledConfig;
  final List<String> compiledWarnings;
  final List<CompiledRuntimeRuleView> compiledRuntimeRules;
  final MihomoExecutionSummaryView? compiledExecutionSummary;
  final RuntimeConfigView? runtimeConfig;
  final ValueChanged<RuleOverlayView>? onEditRuleSource;
  final ValueChanged<DecisionCacheView>? onClearCacheSource;
  final VoidCallback onPickFile;
  final VoidCallback? onLoadSample;
  final VoidCallback onSave;
  final VoidCallback onDiscard;
  final VoidCallback? onPreview;
  final VoidCallback? onRetryProfileHydration;
  final List<ProfileSummaryView> profiles;
  final bool profileEditorHasUnsavedChanges;
  final TunnelStatusView? profileManagerTunnelStatus;
  final ValueChanged<ProfileSummaryView>? onSelectProfile;
  final ValueChanged<ProfileSummaryView>? onSwitchConnectedProfile;
  final ValueChanged<ProfileSummaryView>? onRenameProfile;
  final ValueChanged<ProfileSummaryView>? onDeleteProfile;
  final VoidCallback? onMaintainProfile;
  final DailyUseClientPort? profileMaintenanceClient;
  final ValueChanged<ProfileSubscriptionReview>? onReviewSubscriptionUpdate;
  final VoidCallback? onOpenLocalDrafts;
  final VoidCallback? onImportSubscription;
  final VoidCallback? onRestoreBackup;
  final VoidCallback? onOpenRouting;
  final VoidCallback? onOpenRules;
  final VoidCallback? onOpenAppScope;
  final Widget? policyPresets;
  final Widget? authorizationSummary;
  final ValueChanged<NodeView>? onViewNodeConnections;

  Future<void> _chooseSource(BuildContext context) => showProfileSourceSheet(
        context,
        fileSemanticsIdentifier: configPickProfileFileSemanticsIdentifier,
        profileMutationBlocked: profileMutationBlocked,
        onPickFile: onPickFile,
        onImportSubscription: onImportSubscription,
        onRestoreBackup: onRestoreBackup,
      );

  @override
  Widget build(BuildContext context) {
    final t = context.t;
    final actionsBlocked = busy || profileMutationBlocked;
    final sourceReplacementBlocked =
        actionsBlocked || editorSnapshot.hasUnsavedChanges;
    final sourceChooserBlocked = sourceReplacementBlocked ||
        profileHydration?.status == ProfileHydrationStatus.catalogLoading ||
        profileHydration?.status == ProfileHydrationStatus.hydrating;
    final canSave = !actionsBlocked &&
        (editorSnapshot.canImportAsNew || editorSnapshot.canSaveBoundProfile);
    final canDiscard = !actionsBlocked && editorSnapshot.hasUnsavedChanges;
    final canPreview = !busy &&
        (!profileMutationBlocked || editorSnapshot.isSaved) &&
        editorSnapshot.canPreview &&
        onPreview != null;
    final showPickFile = !editorSnapshot.hasUnsavedChanges;
    final showDraftActions = editorSnapshot.hasUnsavedChanges;
    final showPreview = editorSnapshot.canPreview;
    final sourcesNeedDisconnect = showPickFile &&
        !busy &&
        profileMutationBlocked &&
        profileManagerTunnelStatus?.lifecycle.state ==
            TunnelLifecycleStateView.running;
    final firstProfile = profile == null &&
        profiles.isEmpty &&
        !hasSavedProfiles &&
        (profileHydration == null ||
            profileHydration!.status ==
                ProfileHydrationStatus.noActiveProfile) &&
        editorSnapshot.status == ProfileEditorStatus.empty;
    final addProfile = Semantics(
      identifier: configSourcesSemanticsIdentifier,
      child: FilledButton.icon(
        onPressed: sourceChooserBlocked ? null : () => _chooseSource(context),
        icon: const Icon(Icons.add_rounded),
        label: Text(t.isZh ? '添加配置' : 'Add profile'),
      ),
    );
    final previewProfile = Semantics(
      identifier: configPreviewProfileArtifactSemanticsIdentifier,
      child: OutlinedButton.icon(
        onPressed: canPreview ? onPreview : null,
        icon: const Icon(Icons.preview_outlined),
        label: Text(t.previewProfileConfig),
      ),
    );
    final showCatalog =
        profileManagerTunnelStatus != null && profiles.isNotEmpty;
    final maintenanceInCatalog = showCatalog &&
        profile != null &&
        profiles.any((item) => item.id == profile!.id);
    final nodes = profile?.nodes ?? const <NodeView>[];
    final showNodesInWorkspace = maintenanceInCatalog && nodes.isNotEmpty;
    final nodeField = ConfiguredNodeField(
      nodes: nodes,
      onViewNodeConnections: onViewNodeConnections,
    );
    final overrides = runtimeConfig?.ruleOverlays;
    final ruleStack = overrides == null
        ? null
        : ExperienceSection(
            child: Padding(
              padding: const EdgeInsets.all(8),
              child: Column(
                crossAxisAlignment: CrossAxisAlignment.stretch,
                children: [
                  ExperienceSectionHeading(
                    t.isZh ? '前置覆盖规则' : 'Rule overrides',
                    compact: true,
                    trailing: IconButton(
                      onPressed: onOpenRules,
                      tooltip: t.netpilotRules,
                      icon: const Icon(Icons.rule_outlined, size: 18),
                    ),
                  ),
                  if (overrides.isEmpty)
                    Padding(
                      padding: const EdgeInsets.fromLTRB(4, 2, 4, 6),
                      child: Text(t.isZh ? '尚无覆盖规则' : 'No rule overrides',
                          style: Theme.of(context)
                              .textTheme
                              .bodySmall
                              ?.copyWith(
                                  color: Theme.of(context)
                                      .colorScheme
                                      .onSurfaceVariant)),
                    ),
                  for (final rule in overrides.take(8)) ...[
                    const Divider(height: 1),
                    ListTile(
                      dense: true,
                      minTileHeight: NetPilotLayout.minimumTouchTarget,
                      contentPadding: const EdgeInsets.symmetric(horizontal: 4),
                      leading: ExperienceStatusPill(
                        label: rule.fixedPath != null ? 'FIXED' : 'CANDIDATE',
                        tone: rule.enabled
                            ? ExperienceTone.action
                            : ExperienceTone.neutral,
                      ),
                      title: Text(
                        '${rule.kind} · ${rule.value}',
                        maxLines: 1,
                        overflow: TextOverflow.ellipsis,
                        style: Theme.of(context).textTheme.labelLarge,
                      ),
                      trailing: Icon(
                          rule.enabled
                              ? Icons.check_rounded
                              : Icons.pause_rounded,
                          size: 16),
                      onTap: busy || onEditRuleSource == null
                          ? null
                          : () => onEditRuleSource!(rule),
                    ),
                  ],
                ],
              ),
            ),
          );
    final previewInCatalog =
        maintenanceInCatalog && showPreview && !showDraftActions;
    final maintenance = profile != null && onMaintainProfile != null
        ? _ProfileMaintenanceEntry(
            profile: profile!,
            profileName: maintenanceInCatalog ? null : profile!.sourceName,
            configurationRevision: runtimeConfig?.configurationRevision,
            client: profileMaintenanceClient,
            onReviewUpdate: busy || editorSnapshot.hasUnsavedChanges
                ? null
                : onReviewSubscriptionUpdate,
            onTap: busy || editorSnapshot.hasUnsavedChanges
                ? null
                : onMaintainProfile,
          )
        : null;
    final previewResults = _previewDetails(context);
    final shortcutStyle = TextButton.styleFrom(
      backgroundColor: Theme.of(context).colorScheme.surfaceContainerLowest,
      foregroundColor: Theme.of(context).colorScheme.onSurface,
      side: BorderSide(color: Theme.of(context).colorScheme.outlineVariant),
      shape: RoundedRectangleBorder(
        borderRadius: BorderRadius.circular(NetPilotRadii.control),
      ),
      minimumSize: const Size(48, 40),
      padding: const EdgeInsets.symmetric(horizontal: 11, vertical: 7),
      textStyle: Theme.of(context).textTheme.labelMedium?.copyWith(
            fontWeight: FontWeight.w700,
          ),
    );
    final profileActions =
        maintenanceInCatalog && (maintenance != null || previewInCatalog)
            ? Column(crossAxisAlignment: CrossAxisAlignment.stretch, children: [
                const SizedBox(height: 6),
                if (previewInCatalog)
                  Align(
                      alignment: AlignmentDirectional.centerStart,
                      child: previewProfile),
                if (maintenance != null) maintenance,
                if (previewInCatalog) ...previewResults,
              ])
            : null;
    final viewportWidth = MediaQuery.sizeOf(context).width;
    final splitCatalogAndNodes = showCatalog &&
        showNodesInWorkspace &&
        viewportWidth >= 760 &&
        MediaQuery.textScalerOf(context).scale(1) <= 1.25;
    return Semantics(
      identifier: configPageScrollSemanticsIdentifier,
      child: Align(
        alignment: Alignment.topCenter,
        child: ConstrainedBox(
          constraints: const BoxConstraints(
            maxWidth: NetPilotLayout.maximumContentWidth,
          ),
          child: ListView(
            key: configPageScrollKey,
            restorationId: configPageScrollSemanticsIdentifier,
            keyboardDismissBehavior: ScrollViewKeyboardDismissBehavior.onDrag,
            padding: NetPilotLayout.pagePadding,
            children: [
              OverflowBar(
                alignment: MainAxisAlignment.spaceBetween,
                overflowAlignment: OverflowBarAlignment.start,
                overflowSpacing: NetPilotSpacing.xs,
                spacing: NetPilotSpacing.xs,
                children: [
                  Semantics(
                    header: true,
                    child: Text(t.isZh ? '连接配置' : 'Profiles',
                        style: Theme.of(context).textTheme.headlineSmall),
                  ),
                  if (showPickFile && !firstProfile)
                    Wrap(
                      spacing: NetPilotSpacing.xs,
                      runSpacing: NetPilotSpacing.xs,
                      children: [
                        if (showPreview && !previewInCatalog) previewProfile,
                        addProfile
                      ],
                    ),
                ],
              ),
              if (sourcesNeedDisconnect && !firstProfile)
                Padding(
                  padding: const EdgeInsets.only(top: NetPilotSpacing.xxs),
                  child: Text(
                    canPreview
                        ? t.isZh
                            ? '断开 VPN 后可添加或修改配置。当前仍可预览配置。'
                            : 'Disconnect the VPN to add or edit profiles. You can preview the current profile now.'
                        : t.isZh
                            ? '断开 VPN 后可添加或修改配置。'
                            : 'Disconnect the VPN to add or edit profiles.',
                    style: Theme.of(context).textTheme.bodySmall?.copyWith(
                        color: Theme.of(context).colorScheme.onSurfaceVariant),
                  ),
                ),
              const SizedBox(height: NetPilotSpacing.xs),
              if (firstProfile)
                ProfileSetupCard(
                  title: t.isZh ? '还没有配置' : 'No profiles yet',
                  body: [
                    t.isZh ? 'YAML 文件' : 'YAML file',
                    if (onImportSubscription != null)
                      t.isZh ? 'HTTPS 订阅' : 'HTTPS subscription',
                    if (onRestoreBackup != null)
                      t.isZh ? 'NetPilot 备份' : 'NetPilot backup',
                  ].join(' · '),
                  action: addProfile,
                ),
              if (onOpenRouting != null ||
                  onOpenRules != null ||
                  onOpenAppScope != null ||
                  onOpenLocalDrafts != null)
                Padding(
                  padding: const EdgeInsets.only(bottom: NetPilotSpacing.xs),
                  child: Wrap(
                    spacing: 6,
                    runSpacing: 6,
                    children: [
                      if (onOpenRouting != null)
                        Semantics(
                          identifier: configRoutingSemanticsIdentifier,
                          child: TextButton.icon(
                            style: shortcutStyle,
                            onPressed: onOpenRouting,
                            icon: const Icon(Icons.alt_route_rounded, size: 16),
                            label: Text(t.routingWorkspaceTitle),
                          ),
                        ),
                      if (onOpenRules != null)
                        Semantics(
                          identifier: configRulesSemanticsIdentifier,
                          child: TextButton.icon(
                            style: shortcutStyle,
                            onPressed: onOpenRules,
                            icon: const Icon(Icons.rule_outlined, size: 16),
                            label: Text(t.rulesWorkspaceTitle),
                          ),
                        ),
                      if (onOpenAppScope != null && !t.isDesktop)
                        TextButton.icon(
                          key: const Key('config-app-scope'),
                          style: shortcutStyle,
                          onPressed: busy ||
                                  editorSnapshot.hasUnsavedChanges ||
                                  profile == null
                              ? null
                              : onOpenAppScope,
                          icon: const Icon(Icons.apps_outlined, size: 16),
                          label: Text(t.appScopeTitle),
                        ),
                      if (onOpenLocalDrafts != null)
                        TextButton.icon(
                          key: const Key('config-local-drafts'),
                          style: shortcutStyle,
                          onPressed: onOpenLocalDrafts,
                          icon: const Icon(Icons.drafts_outlined, size: 16),
                          label: Text(t.isZh ? '本机草稿' : 'Local drafts'),
                        ),
                    ],
                  ),
                ),
              if (profile == null &&
                  profileHydration != null &&
                  (hasSavedProfiles ||
                      profileHydration!.status !=
                          ProfileHydrationStatus.noActiveProfile)) ...[
                ProfileHydrationCard(
                  state: profileHydration!,
                  hasSavedProfiles: hasSavedProfiles,
                  onRetry: onRetryProfileHydration,
                ),
                const SizedBox(height: 10),
              ],
              if (editorSnapshot.status != ProfileEditorStatus.saved &&
                  editorSnapshot.status != ProfileEditorStatus.empty)
                StatusBanner(
                  message: _editorStatusLabel(t, editorSnapshot.status),
                  isError:
                      editorSnapshot.status == ProfileEditorStatus.inconsistent,
                ),
              if (maintenance != null && !maintenanceInCatalog)
                ExperienceSection(child: maintenance),
              if (maintenance != null && !maintenanceInCatalog && showCatalog)
                const SizedBox(height: NetPilotSpacing.xs),
              if (splitCatalogAndNodes)
                Row(
                  crossAxisAlignment: CrossAxisAlignment.start,
                  children: [
                    Expanded(
                      flex: NetPilotLayout.postureOf(
                                  MediaQuery.sizeOf(context)) ==
                              NetPilotPosture.wideFold
                          ? 4
                          : 5,
                      child: Column(
                        crossAxisAlignment: CrossAxisAlignment.stretch,
                        children: [
                          ProfileManagerCard(
                            profiles: profiles,
                            currentProfile: profile,
                            currentProfileActions: profileActions,
                            busy: busy,
                            tunnelStatus: profileManagerTunnelStatus!,
                            editorHasUnsavedChanges:
                                profileEditorHasUnsavedChanges,
                            onSelectProfile: onSelectProfile!,
                            onSwitchConnectedProfile: onSwitchConnectedProfile,
                            onRenameProfile: onRenameProfile!,
                            onDeleteProfile: onDeleteProfile!,
                          ),
                          if (policyPresets case final presets?) ...[
                            const SizedBox(height: 8),
                            presets,
                          ],
                        ],
                      ),
                    ),
                    const SizedBox(width: 10),
                    Expanded(
                      flex: NetPilotLayout.postureOf(
                                  MediaQuery.sizeOf(context)) ==
                              NetPilotPosture.wideFold
                          ? 8
                          : 7,
                      child: Column(
                        crossAxisAlignment: CrossAxisAlignment.stretch,
                        children: [
                          if (ruleStack != null) ...[
                            ruleStack,
                            const SizedBox(height: 8),
                          ],
                          if (authorizationSummary case final summary?) ...[
                            summary,
                            const SizedBox(height: 8),
                          ],
                          nodeField,
                          if (profile != null && profile!.rules.isNotEmpty) ...[
                            const SizedBox(height: 10),
                            _RuleDistributionCard(profile: profile!),
                          ],
                        ],
                      ),
                    ),
                  ],
                )
              else ...[
                if (showCatalog)
                  ProfileManagerCard(
                    profiles: profiles,
                    currentProfile: profile,
                    currentProfileActions: profileActions,
                    busy: busy,
                    tunnelStatus: profileManagerTunnelStatus!,
                    editorHasUnsavedChanges: profileEditorHasUnsavedChanges,
                    onSelectProfile: onSelectProfile!,
                    onSwitchConnectedProfile: onSwitchConnectedProfile,
                    onRenameProfile: onRenameProfile!,
                    onDeleteProfile: onDeleteProfile!,
                  ),
                if (!previewInCatalog && !showDraftActions) ...previewResults,
                if (policyPresets case final presets?) ...[
                  const SizedBox(height: 8),
                  presets,
                ],
                if (ruleStack != null) ...[
                  const SizedBox(height: 8),
                  ruleStack,
                ],
                if (authorizationSummary case final summary?) ...[
                  const SizedBox(height: 8),
                  summary,
                ],
                if (showNodesInWorkspace) ...[
                  const SizedBox(height: 10),
                  nodeField,
                ],
              ],
              if (splitCatalogAndNodes &&
                  !previewInCatalog &&
                  !showDraftActions)
                ...previewResults,
              const SizedBox(height: NetPilotSpacing.xs),
              Semantics(
                key: const ValueKey('netpilot.config.raw_yaml.card'),
                identifier: configRawYamlSemanticsIdentifier,
                container: true,
                child: ExperienceSection(
                  child: ExpansionTile(
                    key: const PageStorageKey(configRawYamlSemanticsIdentifier),
                    leading: const ExperienceIconTile(Icons.code_outlined),
                    title: Text(t.rawProfileYaml),
                    subtitle: Text(showDraftActions
                        ? t.isZh
                            ? '展开继续编辑或保存草稿'
                            : 'Expand to continue editing or save the draft'
                        : t.isZh
                            ? '手动编辑连接与规则'
                            : 'Edit connections and rules manually'),
                    childrenPadding: const EdgeInsets.fromLTRB(12, 0, 12, 12),
                    expandedCrossAxisAlignment: CrossAxisAlignment.stretch,
                    children: [
                      Text(t.rawProfileYamlBody,
                          style: Theme.of(context).textTheme.bodySmall),
                      const SizedBox(height: 12),
                      TextField(
                        key: const PageStorageKey(
                            'netpilot.config.raw_yaml.editor'),
                        controller: controller,
                        enableIMEPersonalizedLearning: false,
                        autocorrect: false,
                        enableSuggestions: false,
                        smartQuotesType: SmartQuotesType.disabled,
                        smartDashesType: SmartDashesType.disabled,
                        enabled: true,
                        readOnly: profileMutationBlocked,
                        minLines: 10,
                        maxLines: 18,
                        style: const TextStyle(
                          fontFamily: 'monospace',
                          fontSize: 12,
                        ),
                        decoration: InputDecoration(
                          border: const OutlineInputBorder(),
                          labelText: t.profileYaml,
                          helperText: profileMutationBlocked
                              ? t.isZh
                                  ? '连接期间只读，可滚动或复制。断开后可编辑。'
                                  : 'Read-only while connected. Scroll or copy the YAML, or disconnect to edit.'
                              : t.profileYamlHint,
                          helperMaxLines: profileMutationBlocked ? 3 : null,
                        ),
                      ),
                      if (showDraftActions) ...[
                        const SizedBox(height: NetPilotSpacing.sm),
                        Wrap(
                          spacing: NetPilotSpacing.xs,
                          runSpacing: NetPilotSpacing.xs,
                          children: [
                            Semantics(
                              identifier: configSaveProfileSemanticsIdentifier,
                              child: FilledButton.icon(
                                onPressed: canSave ? onSave : null,
                                icon: const Icon(Icons.save_outlined),
                                label: Text(
                                    _saveActionLabel(t, editorSnapshot.status)),
                              ),
                            ),
                            if (showPreview) previewProfile,
                            Semantics(
                              identifier:
                                  configDiscardProfileSemanticsIdentifier,
                              child: OutlinedButton.icon(
                                onPressed: canDiscard ? onDiscard : null,
                                icon: const Icon(Icons.undo_outlined),
                                label: Text(t.discardProfileChanges),
                              ),
                            ),
                          ],
                        ),
                      ],
                      if (onLoadSample != null) ...[
                        const SizedBox(height: 8),
                        Align(
                          alignment: Alignment.centerLeft,
                          child: OutlinedButton.icon(
                            onPressed:
                                sourceReplacementBlocked ? null : onLoadSample,
                            icon: const Icon(Icons.science_outlined),
                            label: Text(t.loadSampleProfile),
                          ),
                        ),
                      ],
                    ],
                  ),
                ),
              ),
              if (showDraftActions) ...previewResults,
              if (profile != null) ...[
                if (profile!.warnings.isNotEmpty) ...[
                  const SizedBox(height: 10),
                  WarningList(
                    title: t.profileWarnings,
                    warnings: profile!.warnings,
                  ),
                ],
                const SizedBox(height: 10),
                ExperienceSection(
                  child: ExpansionTile(
                    key: const PageStorageKey('netpilot.config.saved_content'),
                    leading:
                        const ExperienceIconTile(Icons.account_tree_outlined),
                    title: Text(context.appLanguage == AppLanguage.zh
                        ? '配置内容'
                        : 'Profile contents'),
                    subtitle: Text(
                      [
                        if (!showNodesInWorkspace) '${nodes.length} ${t.nodes}',
                        '${profile!.rules.length} ${t.staticRules}',
                      ].join(' · '),
                    ),
                    childrenPadding: const EdgeInsets.fromLTRB(12, 0, 12, 12),
                    children: [
                      if (!showNodesInWorkspace && nodes.isNotEmpty) ...[
                        nodeField,
                        const SizedBox(height: 10),
                      ],
                      StaticRuleList(rules: profile!.rules),
                    ],
                  ),
                ),
              ],
            ],
          ),
        ),
      ),
    );
  }

  List<Widget> _previewDetails(BuildContext context) {
    final t = context.t;
    return [
      if (compiledHash != null) ...[
        const SizedBox(height: 24),
        Semantics(
          identifier: configPreviewResultSemanticsIdentifier,
          header: true,
          child: Text(
            context.appLanguage == AppLanguage.zh ? '本次预览' : 'Preview',
            style: Theme.of(context).textTheme.titleLarge,
          ),
        ),
        const SizedBox(height: 4),
        Text(
          context.appLanguage == AppLanguage.zh
              ? '预览不会更改正在运行的连接。'
              : 'Previewing does not change the running connection.',
          style: Theme.of(context).textTheme.bodySmall,
        ),
        ExpansionTile(
          tilePadding: EdgeInsets.zero,
          title: Text(context.appLanguage == AppLanguage.zh
              ? '预览标识'
              : 'Preview identity'),
          children: [
            SelectableText('${t.previewArtifactHash}: $compiledHash'),
          ],
        ),
      ],
      if (compiledWarnings.isNotEmpty) ...[
        const SizedBox(height: 12),
        WarningList(
          title: t.previewWarnings,
          warnings: compiledWarnings,
        ),
      ],
      if (compiledRuntimeRules.isNotEmpty) ...[
        const SizedBox(height: 12),
        ExperienceSection(
          child: ExpansionTile(
            key: const PageStorageKey('netpilot.config.preview_rules'),
            leading: const ExperienceIconTile(Icons.alt_route_rounded),
            title: Text(t.isZh
                ? '路径规则（${compiledRuntimeRules.length}）'
                : 'Path rules (${compiledRuntimeRules.length})'),
            childrenPadding: const EdgeInsets.all(12),
            children: [
              CompiledRuntimeRuleList(
                rules: compiledRuntimeRules,
                runtimeConfig: runtimeConfig,
                busy: busy,
                onEditRuleSource: onEditRuleSource,
                onClearCacheSource: onClearCacheSource,
              ),
            ],
          ),
        ),
      ],
      if (compiledConfig != null) ...[
        const SizedBox(height: 12),
        if (compiledExecutionSummary case final summary?) ...[
          ExperienceSection(
            child: ExpansionTile(
              key: const PageStorageKey('netpilot.config.preview_runtime'),
              leading: const ExperienceIconTile(Icons.tune_outlined),
              title: Text(t.isZh ? '运行参数' : 'Runtime settings'),
              childrenPadding: const EdgeInsets.all(12),
              children: [CompiledExecutionSummaryPanel(summary: summary)],
            ),
          ),
          const SizedBox(height: 12),
        ],
        Semantics(
          identifier: configProfileArtifactPreviewSemanticsIdentifier,
          child: ExperienceSection(
            child: ExpansionTile(
              key: const PageStorageKey('netpilot.config.preview_content'),
              leading: const ExperienceIconTile(Icons.data_object_outlined),
              title: Text(t.isZh ? '查看运行配置' : 'View runtime configuration'),
              childrenPadding: const EdgeInsets.all(12),
              children: [ProfileArtifactPreviewPanel(config: compiledConfig!)],
            ),
          ),
        ),
      ],
    ];
  }
}

class _ProfileMaintenanceEntry extends StatefulWidget {
  const _ProfileMaintenanceEntry({
    required this.profile,
    required this.profileName,
    required this.configurationRevision,
    required this.client,
    required this.onTap,
    required this.onReviewUpdate,
  });

  final ProfileView profile;
  final String? profileName;
  final String? configurationRevision;
  final DailyUseClientPort? client;
  final VoidCallback? onTap;
  final ValueChanged<ProfileSubscriptionReview>? onReviewUpdate;

  (String, String, String?) get _owner =>
      (profile.id, profile.contentSha256, configurationRevision);

  @override
  State<_ProfileMaintenanceEntry> createState() =>
      _ProfileMaintenanceEntryState();
}

class _ProfileMaintenanceEntryState extends State<_ProfileMaintenanceEntry>
    with WidgetsBindingObserver, AutomaticKeepAliveClientMixin {
  bool _visible = false;
  int _readGeneration = 0;
  ({ProfileSubscriptionSource source, bool hasUpdate})? _subscription;

  @override
  bool get wantKeepAlive => true;

  @override
  void initState() {
    super.initState();
    WidgetsBinding.instance.addObserver(this);
  }

  @override
  void dispose() {
    WidgetsBinding.instance.removeObserver(this);
    super.dispose();
  }

  @override
  void didChangeDependencies() {
    super.didChangeDependencies();
    final visible = ModalRoute.isCurrentOf(context) != false;
    if (_visible == visible) return;
    _visible = visible;
    _subscription = null;
    if (visible) unawaited(_readUpdateStatus());
  }

  @override
  void didUpdateWidget(_ProfileMaintenanceEntry oldWidget) {
    super.didUpdateWidget(oldWidget);
    if (oldWidget.client != widget.client ||
        oldWidget._owner != widget._owner) {
      _readGeneration++;
      _subscription = null;
      if (_visible) unawaited(_readUpdateStatus());
    }
  }

  @override
  void didChangeAppLifecycleState(AppLifecycleState state) {
    if (state == AppLifecycleState.resumed && _visible) {
      if (_subscription != null) setState(() => _subscription = null);
      unawaited(_readUpdateStatus());
    }
  }

  Future<void> _readUpdateStatus() async {
    final client = widget.client;
    if (client == null) return;
    final (profileId, _, revision) = widget._owner;
    final generation = ++_readGeneration;
    bool current() => mounted && _visible && generation == _readGeneration;
    ProfileSubscriptionSource? source;
    bool hasUpdate = false;
    try {
      final lifecycle = await client.profileLifecycle(profileId);
      if (!current()) return;
      if (lifecycle.profileId == profileId &&
          (revision == null ||
              revision.isEmpty ||
              lifecycle.configurationRevision == revision)) {
        source = lifecycle.httpsSubscriptionSource;
        if (source != null &&
            lifecycle.subscription?.trustedLanHttps == false &&
            client is ProfileSubscriptionCheckClientPort) {
          final settings = await (client as ProfileSubscriptionCheckClientPort)
              .subscriptionCheckSettings(
                  profileId, source.urlSha256, source.sourceId);
          hasUpdate = settings != null &&
              settings.source == source &&
              settings.hasAvailableUpdate;
        }
      }
    } catch (_) {
      // The maintenance page can still open and report its own read outcome.
    }
    final summary =
        source == null ? null : (source: source, hasUpdate: hasUpdate);
    if (current()) setState(() => _subscription = summary);
  }

  @override
  Widget build(BuildContext context) {
    super.build(context);
    final chinese = context.appLanguage == AppLanguage.zh;
    final subscription = _subscription;
    final review = widget.onReviewUpdate;
    final colors = Theme.of(context).colorScheme;
    final (fill, ink) = ExperienceTone.caution.palette(colors);
    return Semantics(
      identifier: configMaintainProfileSemanticsIdentifier,
      child: ListTile(
        enabled: widget.onTap != null,
        onTap: widget.onTap,
        leading: const ExperienceIconTile(Icons.folder_copy_outlined),
        title: Text(chinese ? '更新、备份与历史版本' : 'Updates, backups and history'),
        subtitle: subscription == null
            ? (widget.profileName == null ? null : Text(widget.profileName!))
            : Column(
                crossAxisAlignment: CrossAxisAlignment.start,
                children: [
                  if (widget.profileName case final name?) Text(name),
                  Wrap(spacing: 8, children: [
                    ActionChip(
                      key: const Key('config-subscription-refresh'),
                      avatar: const Icon(Icons.sync_rounded, size: 18),
                      label: Text(chinese ? '更新订阅' : 'Check update'),
                      onPressed: review == null
                          ? null
                          : () => review((
                                source: subscription.source,
                                requireAvailableUpdate: false
                              )),
                    ),
                    if (subscription.hasUpdate)
                      ActionChip(
                        key: const Key('config-subscription-update'),
                        tooltip:
                            chinese ? '查看订阅更新' : 'Review subscription update',
                        label: Text(chinese ? '发现更新' : 'Update available'),
                        backgroundColor: fill,
                        disabledColor: fill,
                        labelStyle:
                            TextStyle(color: ink, fontWeight: FontWeight.w700),
                        side: BorderSide(
                            color: ExperienceTone.caution.border(colors)),
                        onPressed: review == null
                            ? null
                            : () => review((
                                  source: subscription.source,
                                  requireAvailableUpdate: true
                                )),
                      ),
                  ]),
                ],
              ),
        trailing: const Icon(Icons.chevron_right),
      ),
    );
  }
}

String _editorStatusLabel(
  AppStrings strings,
  ProfileEditorStatus status,
) =>
    switch (status) {
      ProfileEditorStatus.empty => strings.profileEditorEmpty,
      ProfileEditorStatus.newDraft => strings.profileEditorNewDraft,
      ProfileEditorStatus.saved => strings.profileEditorSaved,
      ProfileEditorStatus.modified => strings.profileEditorModified,
      ProfileEditorStatus.inconsistent => strings.profileEditorInconsistent,
    };

String _saveActionLabel(
  AppStrings strings,
  ProfileEditorStatus status,
) =>
    switch (status) {
      ProfileEditorStatus.empty ||
      ProfileEditorStatus.newDraft =>
        strings.previewAndImportProfile,
      ProfileEditorStatus.saved => strings.profileAlreadySaved,
      ProfileEditorStatus.modified => strings.saveProfileChanges,
      ProfileEditorStatus.inconsistent => strings.profileSaveUnavailable,
    };

class ImportProfilePreviewDialog extends StatefulWidget {
  const ImportProfilePreviewDialog({
    super.key,
    required this.profile,
    this.exactDuplicateProfiles = const [],
    this.canConfirm = true,
    this.remainingFiles = 0,
    this.cancelRemaining,
    this.androidConnectionOwnerRulesAvailable = false,
  });

  final ProfileView profile;
  final List<ProfileSummaryView> exactDuplicateProfiles;
  final bool canConfirm;
  final int remainingFiles;
  final VoidCallback? cancelRemaining;
  final bool androidConnectionOwnerRulesAvailable;

  @override
  State<ImportProfilePreviewDialog> createState() =>
      _ImportProfilePreviewDialogState();
}

class _ImportProfilePreviewDialogState
    extends State<ImportProfilePreviewDialog> {
  late var _structure = _ImportYamlStructureXRay(profile: widget.profile);
  late var _assessment = _assessProfile();

  ProfileImportPresentation _assessProfile() =>
      profileImportPresentation(widget.profile,
          androidConnectionOwnerRulesAvailable:
              widget.androidConnectionOwnerRulesAvailable);

  @override
  void didUpdateWidget(ImportProfilePreviewDialog oldWidget) {
    super.didUpdateWidget(oldWidget);
    if (widget.profile != oldWidget.profile) {
      _structure = _ImportYamlStructureXRay(profile: widget.profile);
    }
    if (widget.profile != oldWidget.profile ||
        widget.androidConnectionOwnerRulesAvailable !=
            oldWidget.androidConnectionOwnerRulesAvailable) {
      _assessment = _assessProfile();
    }
  }

  late final TextEditingController _nameController;
  bool _showNameValidation = false;
  bool _showCopyNameConflict = false;
  String? _selectedExistingProfileId;

  @override
  void initState() {
    super.initState();
    _nameController = TextEditingController(
      text: profilePresentationName(widget.profile.sourceName),
    );
    final duplicates = widget.exactDuplicateProfiles;
    if (duplicates.isNotEmpty) {
      _selectedExistingProfileId = duplicates
          .firstWhere(
            (summary) => summary.active,
            orElse: () => duplicates.first,
          )
          .id;
    }
  }

  @override
  void dispose() {
    _nameController.dispose();
    super.dispose();
  }

  void _save() {
    final sourceName = _nameController.text.trim();
    if (sourceName.isEmpty) {
      setState(() {
        _showNameValidation = true;
        _showCopyNameConflict = false;
      });
      return;
    }
    if (profileImportCopyNameConflicts(
      sourceName: sourceName,
      exactContentMatches: widget.exactDuplicateProfiles,
    )) {
      setState(() {
        _showNameValidation = false;
        _showCopyNameConflict = true;
      });
      return;
    }
    Navigator.of(context).pop(ProfileImportSaveDecision(sourceName));
  }

  void _useExisting() {
    final profileId = _selectedExistingProfileId;
    if (profileId == null) return;
    Navigator.of(context).pop(ProfileImportUseExistingDecision(profileId));
  }

  @override
  Widget build(BuildContext context) {
    final t = context.t;
    final theme = Theme.of(context);
    final profile = widget.profile;
    final isExactDuplicate = widget.exactDuplicateProfiles.isNotEmpty;
    final presentation = _assessment;
    final window = MediaQuery.sizeOf(context);
    final textScale = MediaQuery.textScalerOf(context).scale(1);
    final posture = NetPilotLayout.postureOf(window);
    final threeColumns =
        posture == NetPilotPosture.wideFold && textScale <= 1.25;
    final twoColumns =
        !threeColumns && posture != NetPilotPosture.slab && textScale <= 1.3;
    final hasStructure = profile.nodes.isNotEmpty ||
        profile.proxyGroups.isNotEmpty ||
        profile.rules.isNotEmpty;
    const panelSpacing = 12.0;

    final identityPane = Column(
      crossAxisAlignment: CrossAxisAlignment.stretch,
      children: [
        Semantics(
          identifier: importProfilePreviewNameSemanticsIdentifier,
          textField: true,
          child: TextField(
            controller: _nameController,
            decoration: InputDecoration(
              constraints:
                  const BoxConstraints(minHeight: kMinInteractiveDimension),
              labelText: isExactDuplicate ? t.profileCopyName : t.profileName,
              errorText: _showNameValidation
                  ? t.profileNameRequired
                  : _showCopyNameConflict
                      ? t.profileCopyNameMustDiffer
                      : null,
            ),
            onChanged: (_) {
              if (_showNameValidation || _showCopyNameConflict) {
                setState(() {
                  _showNameValidation = false;
                  _showCopyNameConflict = false;
                });
              }
            },
          ),
        ),
        const SizedBox(height: 4),
        Text(
          t.profileImportSource(profile.sourceName),
          style: theme.textTheme.bodySmall?.copyWith(
            color: theme.colorScheme.onSurfaceVariant,
          ),
        ),
        const SizedBox(height: 10),
        _ImportPreviewCounts(
          profile: profile,
          warnings: presentation.technicalWarningCount,
        ),
        const SizedBox(height: 8),
        Text(
          t.importPreviewBody,
          style: theme.textTheme.bodySmall?.copyWith(
            color: theme.colorScheme.onSurfaceVariant,
          ),
        ),
        if (isExactDuplicate) ...[
          const SizedBox(height: 10),
          Text(
            t.exactDuplicateProfileFound,
            style: theme.textTheme.titleSmall,
          ),
          const SizedBox(height: 4),
          for (final summary in widget.exactDuplicateProfiles)
            Semantics(
              button: true,
              selected: _selectedExistingProfileId == summary.id,
              child: ListTile(
                key: ValueKey(
                  'netpilot.import_preview.existing.${summary.id}',
                ),
                dense: true,
                contentPadding: EdgeInsets.zero,
                selected: _selectedExistingProfileId == summary.id,
                onTap: () => setState(
                  () => _selectedExistingProfileId = summary.id,
                ),
                leading: Icon(
                  _selectedExistingProfileId == summary.id
                      ? Icons.radio_button_checked
                      : Icons.radio_button_unchecked,
                ),
                title: Text(summary.sourceName),
                subtitle: summary.active ? Text(t.activeProfile) : null,
              ),
            ),
          const SizedBox(height: 6),
          Text(t.exactDuplicateImportBody),
        ],
      ],
    );

    final structurePane = hasStructure && textScale <= 1.35 ? _structure : null;

    final assessmentPane = Column(
      crossAxisAlignment: CrossAxisAlignment.stretch,
      children: [
        if (profile.rules.isNotEmpty && textScale <= 1.3) ...[
          ExperienceSectionHeading(t.isZh ? '规则分布' : 'Rule breakdown'),
          _RuleWaterfallStrip(profile: profile),
          const SizedBox(height: 8),
        ],
        Semantics(
          identifier: importProfilePreviewAssessmentSemanticsIdentifier,
          container: true,
          child: ProfileImportAssessmentCard(presentation: presentation),
        ),
        if (presentation.issues.isNotEmpty) ...[
          const SizedBox(height: 8),
          for (final issue in presentation.issues)
            ListTile(
              dense: true,
              contentPadding: EdgeInsets.zero,
              leading: const Icon(Icons.info_outline, size: 18),
              title: Text(_importIssueText(t, presentation, issue)),
            ),
        ],
        Semantics(
          identifier: importProfilePreviewTechnicalDetailsSemanticsIdentifier,
          container: true,
          child: ExpansionTile(
            tilePadding: EdgeInsets.zero,
            expandedCrossAxisAlignment: CrossAxisAlignment.start,
            childrenPadding: const EdgeInsets.only(bottom: NetPilotSpacing.xs),
            title: Text(
              t.importTechnicalDetails(
                presentation.technicalWarningCount,
              ),
            ),
            children: [
              Wrap(
                spacing: NetPilotSpacing.lg,
                runSpacing: NetPilotSpacing.xs,
                children: [
                  for (final (label, value) in [
                    (t.engine, profile.engine),
                    if (profile.configHash.isNotEmpty)
                      (t.configHash, shortHash(profile.configHash)),
                  ])
                    Column(
                      crossAxisAlignment: CrossAxisAlignment.start,
                      children: [
                        Text(
                          label,
                          style: theme.textTheme.labelSmall?.copyWith(
                            color: theme.colorScheme.onSurfaceVariant,
                          ),
                        ),
                        Text(value, style: theme.textTheme.bodyMedium),
                      ],
                    ),
                ],
              ),
              if (presentation.technicalWarningCount > 0) ...[
                const SizedBox(height: NetPilotSpacing.xs),
                Text(
                  t.profileWarnings,
                  style: theme.textTheme.titleSmall,
                ),
                for (final warning
                    in presentation.knownTechnicalWarnings.take(6))
                  Padding(
                    padding: const EdgeInsets.only(top: NetPilotSpacing.xxs),
                    child: Text(t.profileWarning(warning)),
                  ),
                if (presentation.compatibilityWarningCount > 0)
                  Padding(
                    padding: const EdgeInsets.only(top: NetPilotSpacing.xxs),
                    child: Text(t.importOtherTechnicalWarnings(
                      presentation.compatibilityWarningCount,
                    )),
                  ),
              ],
            ],
          ),
        ),
      ],
    );

    final dialogWidth = threeColumns && structurePane != null
        ? 884.0
        : twoColumns
            ? 684.0
            : 430.0;

    return AlertDialog(
      scrollable: true,
      insetPadding: const EdgeInsets.symmetric(horizontal: 14, vertical: 16),
      titlePadding: const EdgeInsets.fromLTRB(18, 14, 18, 10),
      contentPadding: const EdgeInsets.fromLTRB(18, 0, 18, 10),
      actionsPadding: const EdgeInsets.fromLTRB(14, 4, 14, 12),
      title: Row(
        crossAxisAlignment: CrossAxisAlignment.center,
        children: [
          Expanded(
            child: Column(
              crossAxisAlignment: CrossAxisAlignment.start,
              children: [
                Text(t.importPreview),
                const SizedBox(height: 6),
                const ProfileImportProgress(review: true),
              ],
            ),
          ),
          if (textScale <= 1.3)
            ExperienceStatusPill(
              label: t.isZh ? '原文件只读' : 'Read-only YAML',
              tone: ExperienceTone.action,
              dot: true,
            ),
        ],
      ),
      content: SizedBox(
        width: dialogWidth,
        child: threeColumns && structurePane != null
            ? Row(
                crossAxisAlignment: CrossAxisAlignment.start,
                children: [
                  Expanded(flex: 4, child: identityPane),
                  const SizedBox(width: panelSpacing),
                  Expanded(flex: 5, child: structurePane),
                  const SizedBox(width: panelSpacing),
                  Expanded(flex: 3, child: assessmentPane),
                ],
              )
            : twoColumns
                ? Row(
                    crossAxisAlignment: CrossAxisAlignment.start,
                    children: [
                      Expanded(
                        flex: 5,
                        child: Column(
                          crossAxisAlignment: CrossAxisAlignment.stretch,
                          children: [
                            identityPane,
                            if (structurePane != null) ...[
                              const SizedBox(height: 10),
                              structurePane,
                            ],
                          ],
                        ),
                      ),
                      const SizedBox(width: panelSpacing),
                      Expanded(flex: 7, child: assessmentPane),
                    ],
                  )
                : Column(
                    crossAxisAlignment: CrossAxisAlignment.stretch,
                    children: [
                      identityPane,
                      if (structurePane != null) ...[
                        const SizedBox(height: 10),
                        structurePane,
                      ],
                      const SizedBox(height: 10),
                      assessmentPane,
                    ],
                  ),
      ),
      actions: [
        if (widget.remainingFiles > 0 && widget.cancelRemaining != null)
          TextButton(
            onPressed: () {
              widget.cancelRemaining!();
              Navigator.of(context).pop();
            },
            child: Text(t.isZh
                ? '取消剩余 ${widget.remainingFiles} 个'
                : 'Cancel remaining (${widget.remainingFiles})'),
          ),
        Semantics(
          identifier: importProfilePreviewCancelSemanticsIdentifier,
          child: TextButton(
            onPressed: () => Navigator.of(context).pop(),
            child: Text(t.cancel),
          ),
        ),
        if (isExactDuplicate)
          Semantics(
            identifier: importProfilePreviewSaveCopySemanticsIdentifier,
            child: OutlinedButton(
              onPressed: widget.canConfirm ? _save : null,
              child: Text(t.importAsCopy),
            ),
          ),
        if (isExactDuplicate)
          Semantics(
            identifier: importProfilePreviewUseExistingSemanticsIdentifier,
            child: FilledButton(
              onPressed: widget.canConfirm ? _useExisting : null,
              child: Text(t.useExistingProfile),
            ),
          )
        else
          Semantics(
            identifier: importProfilePreviewConfirmSemanticsIdentifier,
            child: FilledButton(
              onPressed: widget.canConfirm ? _save : null,
              child: Text(t.confirmImport),
            ),
          ),
      ],
    );
  }
}

class _ImportPreviewCounts extends StatelessWidget {
  const _ImportPreviewCounts({required this.profile, required this.warnings});

  final ProfileView profile;
  final int warnings;

  @override
  Widget build(BuildContext context) {
    final t = context.t;
    final theme = Theme.of(context);
    final colors = theme.colorScheme;
    final counts = [
      (t.nodes, profile.nodes.length),
      (t.groups, profile.proxyGroups.length),
      (t.staticRules, profile.rules.length),
      (t.isZh ? '告警' : 'Warnings', warnings),
    ];
    return DecoratedBox(
      decoration: BoxDecoration(
        color: colors.surfaceContainerLow,
        borderRadius: BorderRadius.circular(NetPilotRadii.control),
        border: Border.all(color: colors.outlineVariant),
      ),
      child: IntrinsicHeight(
        child: Row(
          crossAxisAlignment: CrossAxisAlignment.stretch,
          children: [
            for (final (index, (label, count)) in counts.indexed) ...[
              if (index > 0)
                VerticalDivider(width: 1, color: colors.outlineVariant),
              Expanded(
                child: Padding(
                  padding:
                      const EdgeInsets.symmetric(horizontal: 6, vertical: 8),
                  child: Semantics(
                    label: label,
                    value: '$count',
                    excludeSemantics: true,
                    child: Column(
                      mainAxisAlignment: MainAxisAlignment.center,
                      children: [
                        Text(
                          '$count',
                          style: theme.textTheme.titleMedium?.copyWith(
                            fontWeight: FontWeight.w800,
                          ),
                        ),
                        const SizedBox(height: 1),
                        Text(
                          label,
                          style: theme.textTheme.labelSmall?.copyWith(
                            color: colors.onSurfaceVariant,
                          ),
                          textAlign: TextAlign.center,
                        ),
                      ],
                    ),
                  ),
                ),
              ),
            ],
          ],
        ),
      ),
    );
  }
}

/// High-density structural X-Ray of parsed proxy groups, node protocols, and rule ratios.
class _ImportYamlStructureXRay extends StatelessWidget {
  const _ImportYamlStructureXRay({required this.profile});

  final ProfileView profile;

  @override
  Widget build(BuildContext context) {
    final t = context.t;
    final theme = Theme.of(context);
    final colors = theme.colorScheme;
    final protocolCounts = <String, int>{};
    for (final node in profile.nodes) {
      final proto =
          node.type.trim().isEmpty ? 'PROXY' : node.type.trim().toUpperCase();
      protocolCounts[proto] = (protocolCounts[proto] ?? 0) + 1;
    }
    final topProtocols = protocolCounts.entries.toList()
      ..sort((a, b) => b.value.compareTo(a.value));
    final visibleGroups = profile.proxyGroups.take(6).toList(growable: false);

    return ExcludeSemantics(
      child: DecoratedBox(
        decoration: BoxDecoration(
          color: colors.surfaceContainerLow,
          borderRadius: BorderRadius.circular(NetPilotRadii.control),
          border: Border.all(color: colors.outlineVariant),
        ),
        child: Padding(
          padding: const EdgeInsets.all(10),
          child: Column(
            crossAxisAlignment: CrossAxisAlignment.start,
            children: [
              Text(
                t.isZh ? 'YAML 结构透视' : 'YAML structure X-Ray',
                style: theme.textTheme.labelMedium?.copyWith(
                  fontWeight: FontWeight.w800,
                  color: colors.onSurface,
                ),
              ),
              if (topProtocols.isNotEmpty) ...[
                const SizedBox(height: 6),
                Wrap(
                  spacing: 5,
                  runSpacing: 5,
                  children: [
                    for (final entry in topProtocols.take(5))
                      DecoratedBox(
                        decoration: BoxDecoration(
                          color: Colors.white,
                          borderRadius: BorderRadius.circular(5),
                          border: Border.all(color: colors.outlineVariant),
                        ),
                        child: Padding(
                          padding: const EdgeInsets.symmetric(
                              horizontal: 6, vertical: 2),
                          child: Text(
                            '${entry.key} × ${entry.value}',
                            style: theme.textTheme.labelSmall?.copyWith(
                              color: colors.primary,
                              fontWeight: FontWeight.w700,
                            ),
                          ),
                        ),
                      ),
                  ],
                ),
              ],
              if (visibleGroups.isNotEmpty) ...[
                const SizedBox(height: 8),
                Wrap(
                  spacing: 6,
                  runSpacing: 5,
                  children: [
                    for (final g in visibleGroups)
                      DecoratedBox(
                        decoration: BoxDecoration(
                          color: Colors.white,
                          borderRadius: BorderRadius.circular(6),
                          border: Border.all(color: colors.outlineVariant),
                        ),
                        child: Padding(
                          padding: const EdgeInsets.symmetric(
                              horizontal: 7, vertical: 3),
                          child: Text(
                            g.type.trim().isEmpty
                                ? g.name
                                : '${g.name} [${g.type}]',
                            maxLines: 1,
                            overflow: TextOverflow.ellipsis,
                            style: theme.textTheme.labelSmall?.copyWith(
                              color: colors.onSurface,
                            ),
                          ),
                        ),
                      ),
                    if (profile.proxyGroups.length > visibleGroups.length)
                      Padding(
                        padding: const EdgeInsets.symmetric(
                            horizontal: 4, vertical: 3),
                        child: Text(
                          '+${profile.proxyGroups.length - visibleGroups.length}',
                          style: theme.textTheme.labelSmall?.copyWith(
                            color: colors.onSurfaceVariant,
                          ),
                        ),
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
}

class _RuleDistributionCard extends StatelessWidget {
  const _RuleDistributionCard({required this.profile});

  final ProfileView profile;

  @override
  Widget build(BuildContext context) {
    final t = context.t;
    final theme = Theme.of(context);
    return ExperienceSection(
      child: Padding(
        padding: const EdgeInsets.fromLTRB(14, 12, 14, 12),
        child: Column(
          crossAxisAlignment: CrossAxisAlignment.start,
          children: [
            Row(
              children: [
                Expanded(
                  child: Text(
                    t.isZh ? '分流规则分布' : 'Rule distribution',
                    style: theme.textTheme.titleMedium,
                  ),
                ),
                ExperienceStatusPill(
                  label: '${profile.rules.length}',
                  tone: ExperienceTone.neutral,
                ),
              ],
            ),
            const SizedBox(height: 8),
            _RuleWaterfallStrip(profile: profile),
          ],
        ),
      ),
    );
  }
}

class _RuleWaterfallStrip extends StatefulWidget {
  const _RuleWaterfallStrip({required this.profile});

  final ProfileView profile;

  @override
  State<_RuleWaterfallStrip> createState() => _RuleWaterfallStripState();
}

class _RuleWaterfallStripState extends State<_RuleWaterfallStrip> {
  (String, String, int, List<RouteRuleView>?)? _distributionKey;
  List<MapEntry<String, int>> _segments = const [];

  void _updateDistribution() {
    final profile = widget.profile;
    final rules = profile.rules;
    final key = (
      profile.id,
      profile.contentSha256,
      rules.length,
      profile.contentSha256.isEmpty ? rules : null,
    );
    if (key == _distributionKey) return;
    final counts = <String, int>{};
    for (final rule in rules) {
      final rawKind = rule.kind.trim().toUpperCase();
      final bucket = switch (rawKind) {
        'GEOIP' || 'GEOSITE' => 'GEOIP/SITE',
        'IP-CIDR6' => 'IP-CIDR',
        'MATCH' || 'FINAL' => 'FINAL',
        '' => 'RULE',
        _ => rawKind,
      };
      counts[bucket] = (counts[bucket] ?? 0) + 1;
    }
    final sorted = counts.entries.toList()
      ..sort((a, b) {
        final byCount = b.value.compareTo(a.value);
        return byCount != 0 ? byCount : a.key.compareTo(b.key);
      });
    final top = sorted.take(4).toList();
    final remaining =
        rules.length - top.fold<int>(0, (sum, item) => sum + item.value);
    _segments = [...top, if (remaining > 0) MapEntry('', remaining)];
    _distributionKey = key;
  }

  @override
  Widget build(BuildContext context) {
    _updateDistribution();
    final zh = context.t.isZh;
    final total = widget.profile.rules.length;
    String label(String kind) => switch (kind) {
          '' => zh ? '其他' : 'Other',
          'DOMAIN' => zh ? '精确域名' : 'Exact domain',
          'DOMAIN-SUFFIX' => zh ? '域名后缀' : 'Domain suffix',
          'DOMAIN-KEYWORD' => zh ? '域名关键词' : 'Domain keyword',
          'DOMAIN-REGEX' => zh ? '域名正则' : 'Domain regex',
          'DOMAIN-WILDCARD' => zh ? '通配域名' : 'Wildcard domain',
          'IP-CIDR' => zh ? 'IP 网段' : 'IP range',
          'IP-SUFFIX' => zh ? 'IP 后缀' : 'IP suffix',
          'IP-ASN' => zh ? '自治系统' : 'Autonomous system',
          'GEOIP/SITE' => zh ? '地理规则' : 'Geographic rules',
          'SRC-GEOIP' => zh ? '来源 IP 地区' : 'Source IP region',
          'SRC-IP-ASN' => zh ? '来源自治系统' : 'Source autonomous system',
          'SRC-IP-SUFFIX' => zh ? '来源 IP 后缀' : 'Source IP suffix',
          'FINAL' => zh ? '其余流量' : 'Remaining traffic',
          'PROCESS-NAME' => zh ? '进程名称' : 'Process name',
          'PROCESS-PATH' => zh ? '进程路径' : 'Process path',
          'PROCESS-NAME-REGEX' => zh ? '进程名称正则' : 'Process name regex',
          'PROCESS-PATH-REGEX' => zh ? '进程路径正则' : 'Process path regex',
          'PROCESS-NAME-WILDCARD' => zh ? '通配进程名称' : 'Wildcard process name',
          'PROCESS-PATH-WILDCARD' => zh ? '通配进程路径' : 'Wildcard process path',
          'SRC-IP-CIDR' => zh ? '来源 IP 网段' : 'Source IP range',
          'DST-PORT' => zh ? '目标端口' : 'Destination port',
          'SRC-PORT' => zh ? '来源端口' : 'Source port',
          'NETWORK' => zh ? '网络协议' : 'Network protocol',
          'DSCP' => zh ? '差分服务代码点' : 'Differentiated services code point',
          'UID' => zh ? '用户标识' : 'User ID',
          'IN-PORT' => zh ? '入站端口' : 'Inbound port',
          'IN-TYPE' => zh ? '入站类型' : 'Inbound type',
          'IN-USER' => zh ? '入站用户' : 'Inbound user',
          'IN-NAME' => zh ? '入站名称' : 'Inbound name',
          'REMATCH-NAME' => zh ? '重新匹配名称' : 'Rematch name',
          'AND' => zh ? '全部条件匹配' : 'All conditions',
          'OR' => zh ? '任一条件匹配' : 'Any condition',
          'NOT' => zh ? '反向匹配' : 'Negated condition',
          'SUB-RULE' => zh ? '子规则' : 'Subrule',
          'RULE-SET' => zh ? '规则集' : 'Rule set',
          'RULE' => zh ? '未标明类型' : 'Unspecified type',
          _ => zh ? '规则类型（$kind）' : kind,
        };
    final summary = [
      zh ? '共 $total 条规则' : '$total rules in total',
      for (final entry in _segments)
        zh
            ? '${label(entry.key)} ${entry.value} 条'
            : '${label(entry.key)} ${entry.value}',
    ].join(zh ? '，' : ', ');
    final theme = Theme.of(context);
    const palette = [
      Color(0xff1456f0),
      Color(0xff0099b8),
      Color(0xff059669),
      Color(0xff64748b),
      Color(0xff946326),
    ];
    return Semantics(
      label: summary,
      container: true,
      excludeSemantics: true,
      child: _segments.isEmpty
          ? const SizedBox.shrink()
          : Column(
              crossAxisAlignment: CrossAxisAlignment.stretch,
              children: [
                ClipRRect(
                  borderRadius: BorderRadius.circular(4),
                  child: SizedBox(
                    height: 6,
                    child: Row(
                      crossAxisAlignment: CrossAxisAlignment.stretch,
                      children: [
                        for (final (i, item) in _segments.indexed)
                          Expanded(
                            flex: item.value,
                            child: ColoredBox(color: palette[i]),
                          ),
                      ],
                    ),
                  ),
                ),
                const SizedBox(height: 6),
                Wrap(
                  spacing: 8,
                  runSpacing: 4,
                  children: [
                    for (final (i, item) in _segments.indexed)
                      Row(
                        mainAxisSize: MainAxisSize.min,
                        children: [
                          Container(
                            width: 7,
                            height: 7,
                            decoration: BoxDecoration(
                              color: palette[i],
                              borderRadius: BorderRadius.circular(2),
                            ),
                          ),
                          const SizedBox(width: 4),
                          Flexible(
                              child: Text(
                            '${label(item.key)} (${item.value})',
                            style: theme.textTheme.labelSmall?.copyWith(
                              color: theme.colorScheme.onSurfaceVariant,
                            ),
                          )),
                        ],
                      ),
                  ],
                ),
              ],
            ),
    );
  }
}

class ProfileImportAssessmentCard extends StatelessWidget {
  const ProfileImportAssessmentCard({super.key, required this.presentation});

  final ProfileImportPresentation presentation;

  @override
  Widget build(BuildContext context) {
    final t = context.t;
    final theme = Theme.of(context);
    final colors = theme.colorScheme;
    final ownerRules = presentation.ownerRules;
    final (icon, signal, surface, title, body) =
        switch (presentation.readiness) {
      ProfileImportReadiness.androidVpnBlocked => (
          Icons.error_outline,
          colors.error,
          colors.errorContainer,
          t.importVpnBlockedTitle,
          t.importVpnBlockedBody,
        ),
      ProfileImportReadiness.attention => (
          Icons.warning_amber_outlined,
          ExperienceColors.caution,
          ExperienceColors.cautionSurface,
          ownerRules == null
              ? t.importAttentionTitle(presentation.issues.length)
              : t.importOwnerRulesReviewTitle,
          ownerRules == null
              ? t.importAttentionBody
              : t.importOwnerRulesReviewBody,
        ),
      ProfileImportReadiness.ready => (
          Icons.check_circle_outline,
          ExperienceColors.positive,
          ExperienceColors.positiveSurface,
          t.importReadyTitle,
          t.importReadyBody,
        ),
    };
    return DecoratedBox(
      decoration: BoxDecoration(
        color: surface,
        borderRadius: BorderRadius.circular(NetPilotRadii.control),
      ),
      child: Padding(
        padding: const EdgeInsets.all(NetPilotSpacing.md),
        child: Row(
          crossAxisAlignment: CrossAxisAlignment.start,
          children: [
            Icon(icon, color: signal, size: 22),
            const SizedBox(width: 10),
            Expanded(
              child: Column(
                crossAxisAlignment: CrossAxisAlignment.start,
                children: [
                  Text(
                    title,
                    style: theme.textTheme.titleSmall?.copyWith(color: signal),
                  ),
                  const SizedBox(height: 4),
                  Text(presentation.localDirectDefault &&
                          presentation.readiness !=
                              ProfileImportReadiness.androidVpnBlocked
                      ? (t.isZh
                          ? '这份配置没有分流规则。默认使用直连，首次连接后可选择一个备用出口。源文件会按原样保存。'
                          : 'This profile has no routing rules. Direct access is the default. You can choose one backup after connecting. The source is saved as supplied.')
                      : body),
                  if (ownerRules != null) ...[
                    for (final finding in ownerRules.locations)
                      Padding(
                        padding: const EdgeInsets.only(top: NetPilotSpacing.xs),
                        child: Text(t.importOwnerRuleLocation(
                          finding.externalClassical
                              ? t.importExternalClassicalRuleSet
                              : finding.kind,
                          finding.location,
                          finding.isReferenced ? finding.rootRuleIndex : null,
                        )),
                      ),
                    if (ownerRules.count > ownerRules.locations.length)
                      Padding(
                        padding: const EdgeInsets.only(top: NetPilotSpacing.xs),
                        child: Text(t.importMoreOwnerRuleLocations(
                          ownerRules.count - ownerRules.locations.length,
                        )),
                      ),
                  ],
                ],
              ),
            ),
          ],
        ),
      ),
    );
  }
}

String _importIssueText(
  AppStrings t,
  ProfileImportPresentation presentation,
  ProfileImportIssue issue,
) =>
    switch (issue) {
      ProfileImportIssue.noProxyNodes => t.importIssueNoProxyNodes,
      ProfileImportIssue.noProxyGroups => t.importIssueNoProxyGroups,
      ProfileImportIssue.noStaticRules => t.importIssueNoStaticRules,
      ProfileImportIssue.compatibilityReview =>
        t.importIssueCompatibilityReview(
          presentation.compatibilityWarningCount,
        ),
    };

class StaticRuleList extends StatelessWidget {
  const StaticRuleList({
    super.key,
    required this.rules,
  });

  final List<RouteRuleView> rules;

  @override
  Widget build(BuildContext context) {
    final t = context.t;
    return Column(
      crossAxisAlignment: CrossAxisAlignment.start,
      children: [
        ExperienceSectionHeading(t.staticRuleList, compact: true),
        const SizedBox(height: 8),
        for (final rule in rules.take(6)) _StaticRuleTile(rule),
        if (rules.length > 6)
          TextButton.icon(
            key: const Key('static-rule-list-view-all'),
            onPressed: () => showHomeNetworkInspectionSheet<void>(
              context,
              constraints: const BoxConstraints(maxWidth: 680),
              builder: (_) => _StaticRuleSheet(rules: rules),
            ),
            icon: const Icon(Icons.chevron_right_rounded),
            iconAlignment: IconAlignment.end,
            label: Text(t.isZh
                ? '查看全部 ${rules.length} 条规则'
                : 'View all ${rules.length} rules'),
          ),
      ],
    );
  }
}

class _StaticRuleTile extends StatelessWidget {
  const _StaticRuleTile(this.rule);
  final RouteRuleView rule;

  @override
  Widget build(BuildContext context) {
    final t = context.t;
    final matchOutbound = rule.policy.isNotEmpty ? rule.policy : rule.target;
    return ListTile(
      contentPadding: EdgeInsets.zero,
      leading: const ExperienceIconTile(Icons.route_outlined),
      title: Text(
          rule.kind.isEmpty ? rule.raw : matchTitle(context, rule.kind, '')),
      subtitle:
          Text(rule.kind.toUpperCase() == 'MATCH' && matchOutbound.isNotEmpty
              ? t.staticRuleFallbackSummary(matchOutbound)
              : rule.target.isNotEmpty && rule.policy.isNotEmpty
                  ? t.staticRuleMatchSummary(rule.target, rule.policy)
                  : rule.raw),
    );
  }
}

class _StaticRuleSheet extends StatefulWidget {
  const _StaticRuleSheet({required this.rules});
  final List<RouteRuleView> rules;

  @override
  State<_StaticRuleSheet> createState() => _StaticRuleSheetState();
}

class _StaticRuleSheetState extends State<_StaticRuleSheet> {
  final _results = ScrollController();
  final _search = TextEditingController();
  String _query = '';
  late List<RouteRuleView> _matches = widget.rules;

  List<RouteRuleView> _matchingRules() => _query.isEmpty
      ? widget.rules
      : widget.rules
          .where((rule) =>
              rule.raw.toLowerCase().contains(_query) ||
              rule.kind.toLowerCase().contains(_query) ||
              rule.target.toLowerCase().contains(_query) ||
              rule.policy.toLowerCase().contains(_query))
          .toList();

  @override
  void didUpdateWidget(_StaticRuleSheet oldWidget) {
    super.didUpdateWidget(oldWidget);
    if (oldWidget.rules != widget.rules) _matches = _matchingRules();
  }

  @override
  void dispose() {
    _search.dispose();
    _results.dispose();
    super.dispose();
  }

  void _filter(String value) {
    final query = value.trim().toLowerCase();
    if (query != _query && _results.hasClients) _results.jumpTo(0);
    setState(() {
      if (query == _query) return;
      _query = query;
      _matches = _matchingRules();
    });
  }

  @override
  Widget build(BuildContext context) {
    final t = context.t;
    final matches = _matches;
    final keyboardInset = ConnectionControlsScope.maybeOf(context) == null
        ? MediaQuery.viewInsetsOf(context).bottom
        : 0.0;
    return SafeArea(
      top: false,
      child: Padding(
        padding: EdgeInsets.only(bottom: keyboardInset),
        child: SizedBox(
          height: MediaQuery.sizeOf(context).height * .75,
          child: SheetListLayout(
            header: Padding(
              padding: const EdgeInsets.fromLTRB(16, 0, 16, 8),
              child: Column(
                crossAxisAlignment: CrossAxisAlignment.stretch,
                children: [
                  HomeNetworkInspectionHeader(
                    icon: Icons.route_outlined,
                    title: t.staticRuleList,
                    closeLabel:
                        MaterialLocalizations.of(context).closeButtonTooltip,
                  ),
                  const SizedBox(height: 8),
                  TextField(
                    controller: _search,
                    enableIMEPersonalizedLearning: false,
                    autocorrect: false,
                    enableSuggestions: false,
                    decoration: InputDecoration(
                      prefixIcon: const Icon(Icons.search),
                      labelText: t.isZh ? '搜索规则' : 'Search rules',
                      suffixIcon: _search.text.isEmpty
                          ? null
                          : IconButton(
                              tooltip: t.isZh ? '清空搜索' : 'Clear search',
                              icon: const Icon(Icons.close),
                              onPressed: () {
                                _search.clear();
                                _filter('');
                              }),
                    ),
                    onChanged: _filter,
                  ),
                  const SizedBox(height: 8),
                  Text(
                      t.isZh
                          ? '匹配 ${matches.length} 条规则'
                          : '${matches.length} matching ${matches.length == 1 ? 'rule' : 'rules'}',
                      style: Theme.of(context).textTheme.labelMedium),
                ],
              ),
            ),
            builder: (shrinkWrap) => ListView.builder(
              controller: _results,
              keyboardDismissBehavior: ScrollViewKeyboardDismissBehavior.onDrag,
              shrinkWrap: shrinkWrap,
              padding: const EdgeInsets.fromLTRB(16, 0, 16, 16),
              itemCount: matches.length,
              itemBuilder: (context, index) => _StaticRuleTile(matches[index]),
            ),
          ),
        ),
      ),
    );
  }
}

class CompiledRuntimeRuleList extends StatelessWidget {
  const CompiledRuntimeRuleList({
    super.key,
    required this.rules,
    this.runtimeConfig,
    this.busy = false,
    this.onEditRuleSource,
    this.onClearCacheSource,
  });

  final List<CompiledRuntimeRuleView> rules;
  final RuntimeConfigView? runtimeConfig;
  final bool busy;
  final ValueChanged<RuleOverlayView>? onEditRuleSource;
  final ValueChanged<DecisionCacheView>? onClearCacheSource;

  @override
  Widget build(BuildContext context) {
    final t = context.t;
    return Column(
      crossAxisAlignment: CrossAxisAlignment.start,
      children: [
        Text(
          t.runtimeRulesApplied,
          style: Theme.of(context).textTheme.titleMedium,
        ),
        const SizedBox(height: 8),
        for (final rule in rules.take(8))
          _CompiledRuntimeRuleTile(
            rule: rule,
            runtimeConfig: runtimeConfig,
            busy: busy,
            onEditRuleSource: onEditRuleSource,
            onClearCacheSource: onClearCacheSource,
          ),
      ],
    );
  }
}

class _CompiledRuntimeRuleTile extends StatelessWidget {
  const _CompiledRuntimeRuleTile({
    required this.rule,
    required this.runtimeConfig,
    required this.busy,
    required this.onEditRuleSource,
    required this.onClearCacheSource,
  });

  final CompiledRuntimeRuleView rule;
  final RuntimeConfigView? runtimeConfig;
  final bool busy;
  final ValueChanged<RuleOverlayView>? onEditRuleSource;
  final ValueChanged<DecisionCacheView>? onClearCacheSource;

  @override
  Widget build(BuildContext context) {
    final t = context.t;
    final presentation = compiledRuntimeRulePresentation(
      rule: rule,
      runtimeConfig: runtimeConfig,
    );
    final rollback = presentation.rollback;
    final sourceOverlay = presentation.sourceOverlay;
    final sourceCache = presentation.sourceCache;
    final subtitle = [
      '${t.selectedPath}: ${rule.path.label}',
      '${t.cacheSource}: ${t.runtimeRuleSourceValue(rule.source)}',
      if (rule.reason.isNotEmpty) '${t.reason}: ${t.cacheReason(rule.reason)}',
    ].join(' · ');
    return Padding(
      padding: const EdgeInsets.only(top: 8),
      child: ExperienceSection(
        padding: const EdgeInsets.all(NetPilotSpacing.md),
        child: Column(
          crossAxisAlignment: CrossAxisAlignment.start,
          children: [
            Row(
              crossAxisAlignment: CrossAxisAlignment.start,
              children: [
                const ExperienceIconTile(Icons.rule_folder_outlined,
                    tone: ExperienceTone.action),
                const SizedBox(width: 8),
                Expanded(
                  child: Column(
                    crossAxisAlignment: CrossAxisAlignment.start,
                    children: [
                      Text(
                        matchTitle(context, rule.matchKind, rule.matchValue),
                        style: Theme.of(context)
                            .textTheme
                            .titleSmall
                            ?.copyWith(fontFamily: 'monospace'),
                      ),
                      const SizedBox(height: 2),
                      Text(subtitle),
                    ],
                  ),
                ),
              ],
            ),
            const SizedBox(height: 8),
            Wrap(
              spacing: 8,
              runSpacing: 8,
              children: [
                Metric(
                  label: t.pathSource,
                  value: t.runtimeRuleSourceValue(rule.source),
                ),
                Metric(label: t.selectedPath, value: rule.path.label),
                if (rule.reason.isNotEmpty)
                  Metric(
                    label: t.decisionReason,
                    value: t.cacheReason(rule.reason),
                  ),
                if (rollback != RuleExplanationRollback.none)
                  Metric(
                    label: t.needsAction,
                    value: _compiledRuleActionLabel(t, rollback),
                  ),
              ],
            ),
            if (presentation.sourceIsStale) ...[
              const SizedBox(height: 8),
              StatusBanner(message: t.compiledRuleSourceStale),
            ],
            if (presentation.hasSourceAction) ...[
              const SizedBox(height: 8),
              Wrap(
                spacing: 8,
                runSpacing: 8,
                children: [
                  if (sourceOverlay != null)
                    OutlinedButton.icon(
                      onPressed: busy || onEditRuleSource == null
                          ? null
                          : () => onEditRuleSource!(sourceOverlay),
                      icon: const Icon(Icons.edit_outlined),
                      label: Text(t.editRule),
                    ),
                  if (sourceCache != null)
                    OutlinedButton.icon(
                      onPressed: busy || onClearCacheSource == null
                          ? null
                          : () => onClearCacheSource!(sourceCache),
                      icon: const Icon(Icons.delete_sweep_outlined),
                      label: Text(t.clearCacheEntry),
                    ),
                ],
              ),
            ],
          ],
        ),
      ),
    );
  }
}

String _compiledRuleActionLabel(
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
