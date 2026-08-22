import 'package:flutter/material.dart';

import '../app/netpilot_theme.dart';
import '../app_strings.dart';
import '../bridge/models.dart';
import '../design/experience_components.dart';
import '../diagnostics/compiled_rule_presentation.dart';
import '../diagnostics/rule_explanation.dart';
import '../diagnostics/value_formatters.dart';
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
    this.onOpenLocalDrafts,
    this.onImportSubscription,
    this.onRestoreBackup,
    this.onOpenRouting,
    this.onOpenRules,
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
  final VoidCallback onPreview;
  final VoidCallback? onRetryProfileHydration;
  final List<ProfileSummaryView> profiles;
  final bool profileEditorHasUnsavedChanges;
  final TunnelStatusView? profileManagerTunnelStatus;
  final ValueChanged<ProfileSummaryView>? onSelectProfile;
  final ValueChanged<ProfileSummaryView>? onSwitchConnectedProfile;
  final ValueChanged<ProfileSummaryView>? onRenameProfile;
  final ValueChanged<ProfileSummaryView>? onDeleteProfile;
  final VoidCallback? onMaintainProfile;
  final VoidCallback? onOpenLocalDrafts;
  final VoidCallback? onImportSubscription;
  final VoidCallback? onRestoreBackup;
  final VoidCallback? onOpenRouting;
  final VoidCallback? onOpenRules;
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
    final canPreview = !actionsBlocked && editorSnapshot.canPreview;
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
    final previewInCatalog =
        maintenanceInCatalog && showPreview && !showDraftActions;
    final maintenance = profile != null && onMaintainProfile != null
        ? _ProfileMaintenanceEntry(
            profileName: maintenanceInCatalog ? null : profile!.sourceName,
            onTap: busy || editorSnapshot.hasUnsavedChanges
                ? null
                : onMaintainProfile,
          )
        : null;
    final previewResults = _previewDetails(context);
    final profileActions =
        maintenanceInCatalog && (maintenance != null || previewInCatalog)
            ? Column(crossAxisAlignment: CrossAxisAlignment.stretch, children: [
                const SizedBox(height: 8),
                if (previewInCatalog)
                  Align(
                      alignment: AlignmentDirectional.centerStart,
                      child: previewProfile),
                if (maintenance != null) maintenance,
                if (previewInCatalog) ...previewResults,
              ])
            : null;
    return Semantics(
      identifier: configPageScrollSemanticsIdentifier,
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
            spacing: NetPilotSpacing.sm,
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
              padding: const EdgeInsets.only(top: NetPilotSpacing.xs),
              child: Text(
                showPreview
                    ? t.isZh
                        ? '断开 VPN 后可添加或预览配置。'
                        : 'Disconnect the VPN to add or preview profiles.'
                    : t.isZh
                        ? '断开 VPN 后可添加配置。'
                        : 'Disconnect the VPN to add a profile.',
                style: Theme.of(context).textTheme.bodySmall?.copyWith(
                    color: Theme.of(context).colorScheme.onSurfaceVariant),
              ),
            ),
          const SizedBox(height: 16),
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
            const SizedBox(height: 12),
          ],
          if (editorSnapshot.status != ProfileEditorStatus.saved &&
              editorSnapshot.status != ProfileEditorStatus.empty)
            StatusBanner(
              message: _editorStatusLabel(t, editorSnapshot.status),
              isError:
                  editorSnapshot.status == ProfileEditorStatus.inconsistent,
            ),
          if (maintenance != null && !maintenanceInCatalog)
            Card(child: maintenance),
          if (maintenance != null && !maintenanceInCatalog && showCatalog)
            const SizedBox(height: NetPilotSpacing.sm),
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
          if (showNodesInWorkspace) ...[
            const SizedBox(height: 12),
            nodeField,
          ],
          const SizedBox(height: 20),
          if (onOpenLocalDrafts != null) ...[
            Card(
              margin: EdgeInsets.zero,
              child: ListTile(
                key: const Key('config-local-drafts'),
                leading: const ExperienceIconTile(Icons.drafts_outlined),
                title: Text(t.isZh ? '本机草稿' : 'Local drafts'),
                subtitle: Text(t.isZh
                    ? '查看、复制或丢弃草稿；原配置不可用时仍可管理'
                    : 'Read, copy or discard drafts, including unavailable profiles'),
                trailing: const Icon(Icons.chevron_right),
                onTap: onOpenLocalDrafts,
              ),
            ),
            const SizedBox(height: 12),
          ],
          if (onOpenRouting != null || onOpenRules != null) ...[
            Card(
              margin: EdgeInsets.zero,
              child: Column(
                children: [
                  if (onOpenRouting != null)
                    Semantics(
                      identifier: configRoutingSemanticsIdentifier,
                      child: ListTile(
                        leading:
                            const ExperienceIconTile(Icons.alt_route_rounded),
                        title: Text(
                            t.isZh ? '策略参数与应用范围' : 'Strategy and app scope'),
                        subtitle: Text(t.isZh
                            ? '性能偏好与 VPN 应用范围，不授予改路权限'
                            : 'Performance preferences and VPN app scope; no rerouting permission'),
                        trailing: const Icon(Icons.chevron_right),
                        onTap: onOpenRouting,
                      ),
                    ),
                  if (onOpenRouting != null && onOpenRules != null)
                    const Divider(indent: 56, endIndent: 16),
                  if (onOpenRules != null)
                    Semantics(
                      identifier: configRulesSemanticsIdentifier,
                      child: ListTile(
                        leading: const ExperienceIconTile(Icons.rule_outlined),
                        title:
                            Text(t.isZh ? '规则与增强授权' : 'Rules and enhancement'),
                        subtitle: Text(t.isZh
                            ? '原规则授权、附加规则与访问修复'
                            : 'Original-rule permissions, extra rules and access repairs'),
                        trailing: const Icon(Icons.chevron_right),
                        onTap: onOpenRules,
                      ),
                    ),
                ],
              ),
            ),
            const SizedBox(height: 12),
          ],
          Semantics(
            key: const ValueKey('netpilot.config.raw_yaml.card'),
            identifier: configRawYamlSemanticsIdentifier,
            container: true,
            child: Card(
              margin: EdgeInsets.zero,
              child: ExpansionTile(
                key: const PageStorageKey(configRawYamlSemanticsIdentifier),
                leading: const Icon(Icons.code_outlined),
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
                    key:
                        const PageStorageKey('netpilot.config.raw_yaml.editor'),
                    controller: controller,
                    enabled: !profileMutationBlocked,
                    minLines: 10,
                    maxLines: 18,
                    style: const TextStyle(
                      fontFamily: 'monospace',
                      fontSize: 12,
                    ),
                    decoration: InputDecoration(
                      border: const OutlineInputBorder(),
                      labelText: t.profileYaml,
                      helperText: t.profileYamlHint,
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
                          identifier: configDiscardProfileSemanticsIdentifier,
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
              const SizedBox(height: 12),
              WarningList(
                title: t.profileWarnings,
                warnings: profile!.warnings,
              ),
            ],
            const SizedBox(height: 12),
            Card(
              child: ExpansionTile(
                key: const PageStorageKey('netpilot.config.saved_content'),
                leading: const Icon(Icons.account_tree_outlined),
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
                    const SizedBox(height: 12),
                  ],
                  StaticRuleList(rules: profile!.rules),
                ],
              ),
            ),
          ],
        ],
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
        Card(
          child: ExpansionTile(
            key: const PageStorageKey('netpilot.config.preview_rules'),
            leading: const Icon(Icons.alt_route_rounded),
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
          Card(
            child: ExpansionTile(
              key: const PageStorageKey('netpilot.config.preview_runtime'),
              leading: const Icon(Icons.tune_outlined),
              title: Text(t.isZh ? '运行参数' : 'Runtime settings'),
              childrenPadding: const EdgeInsets.all(12),
              children: [CompiledExecutionSummaryPanel(summary: summary)],
            ),
          ),
          const SizedBox(height: 12),
        ],
        Semantics(
          identifier: configProfileArtifactPreviewSemanticsIdentifier,
          child: Card(
            child: ExpansionTile(
              key: const PageStorageKey('netpilot.config.preview_content'),
              leading: const Icon(Icons.data_object_outlined),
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

class _ProfileMaintenanceEntry extends StatelessWidget {
  const _ProfileMaintenanceEntry({this.profileName, required this.onTap});

  final String? profileName;
  final VoidCallback? onTap;

  @override
  Widget build(BuildContext context) {
    final chinese = context.appLanguage == AppLanguage.zh;
    return Semantics(
      identifier: configMaintainProfileSemanticsIdentifier,
      child: ListTile(
        enabled: onTap != null,
        onTap: onTap,
        leading: const ExperienceIconTile(Icons.folder_copy_outlined),
        title: Text(chinese ? '更新、备份与历史版本' : 'Updates, backups and history'),
        subtitle: profileName == null ? null : Text(profileName!),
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
    this.androidConnectionOwnerRulesAvailable = false,
  });

  final ProfileView profile;
  final List<ProfileSummaryView> exactDuplicateProfiles;
  final bool androidConnectionOwnerRulesAvailable;

  @override
  State<ImportProfilePreviewDialog> createState() =>
      _ImportProfilePreviewDialogState();
}

class _ImportProfilePreviewDialogState
    extends State<ImportProfilePreviewDialog> {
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
    final presentation = profileImportPresentation(profile,
        androidConnectionOwnerRulesAvailable:
            widget.androidConnectionOwnerRulesAvailable);
    return AlertDialog(
      title: Text(t.importPreview),
      content: SingleChildScrollView(
        padding:
            EdgeInsets.only(top: MediaQuery.textScalerOf(context).scale(8)),
        child: ConstrainedBox(
          constraints: const BoxConstraints(maxWidth: 420),
          child: Column(
            mainAxisSize: MainAxisSize.min,
            crossAxisAlignment: CrossAxisAlignment.start,
            children: [
              Semantics(
                identifier: importProfilePreviewNameSemanticsIdentifier,
                textField: true,
                child: TextField(
                  controller: _nameController,
                  decoration: InputDecoration(
                    labelText:
                        isExactDuplicate ? t.profileCopyName : t.profileName,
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
              const SizedBox(height: 12),
              Semantics(
                identifier: importProfilePreviewAssessmentSemanticsIdentifier,
                container: true,
                child: ProfileImportAssessmentCard(presentation: presentation),
              ),
              const SizedBox(height: 12),
              if (isExactDuplicate) ...[
                Text(
                  t.exactDuplicateProfileFound,
                  style: Theme.of(context).textTheme.titleSmall,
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
                const SizedBox(height: 8),
                Text(t.exactDuplicateImportBody),
              ] else
                Text(t.importPreviewBody),
              const SizedBox(height: 12),
              _ImportPreviewCounts(profile: profile),
              if (presentation.issues.isNotEmpty) ...[
                const SizedBox(height: 12),
                for (final issue in presentation.issues)
                  ListTile(
                    dense: true,
                    contentPadding: EdgeInsets.zero,
                    leading: const Icon(Icons.info_outline, size: 20),
                    title: Text(_importIssueText(t, presentation, issue)),
                  ),
              ],
              Semantics(
                identifier:
                    importProfilePreviewTechnicalDetailsSemanticsIdentifier,
                container: true,
                child: ExpansionTile(
                  tilePadding: EdgeInsets.zero,
                  expandedCrossAxisAlignment: CrossAxisAlignment.start,
                  childrenPadding:
                      const EdgeInsets.only(bottom: NetPilotSpacing.sm),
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
                      const SizedBox(height: NetPilotSpacing.sm),
                      Text(
                        t.profileWarnings,
                        style: theme.textTheme.titleSmall,
                      ),
                      for (final warning
                          in presentation.knownTechnicalWarnings.take(6))
                        Padding(
                          padding:
                              const EdgeInsets.only(top: NetPilotSpacing.xxs),
                          child: Text(t.profileWarning(warning)),
                        ),
                      if (presentation.compatibilityWarningCount > 0)
                        Padding(
                          padding:
                              const EdgeInsets.only(top: NetPilotSpacing.xxs),
                          child: Text(t.importOtherTechnicalWarnings(
                            presentation.compatibilityWarningCount,
                          )),
                        ),
                    ],
                  ],
                ),
              ),
            ],
          ),
        ),
      ),
      actions: [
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
              onPressed: _save,
              child: Text(t.importAsCopy),
            ),
          ),
        if (isExactDuplicate)
          Semantics(
            identifier: importProfilePreviewUseExistingSemanticsIdentifier,
            child: FilledButton(
              onPressed: _useExisting,
              child: Text(t.useExistingProfile),
            ),
          )
        else
          Semantics(
            identifier: importProfilePreviewConfirmSemanticsIdentifier,
            child: FilledButton(
              onPressed: _save,
              child: Text(t.confirmImport),
            ),
          ),
      ],
    );
  }
}

class _ImportPreviewCounts extends StatelessWidget {
  const _ImportPreviewCounts({required this.profile});

  final ProfileView profile;

  @override
  Widget build(BuildContext context) {
    final t = context.t;
    final theme = Theme.of(context);
    final colors = theme.colorScheme;
    return DecoratedBox(
      decoration: BoxDecoration(
        color: colors.surfaceContainerLow,
        borderRadius: BorderRadius.circular(NetPilotRadii.control),
      ),
      child: Padding(
        padding: const EdgeInsets.symmetric(
          horizontal: NetPilotSpacing.xs,
          vertical: NetPilotSpacing.sm,
        ),
        child: Row(
          crossAxisAlignment: CrossAxisAlignment.start,
          children: [
            for (final (label, count) in [
              (t.nodes, profile.nodes.length),
              (t.groups, profile.proxyGroups.length),
              (t.staticRules, profile.rules.length),
            ])
              Expanded(
                child: Padding(
                  padding: const EdgeInsets.symmetric(
                    horizontal: NetPilotSpacing.xxs,
                  ),
                  child: Semantics(
                    label: label,
                    value: '$count',
                    excludeSemantics: true,
                    child: Column(
                      children: [
                        Text('$count', style: theme.textTheme.titleMedium),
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
        ),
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
    final visible = rules.take(6).toList();
    return Column(
      crossAxisAlignment: CrossAxisAlignment.start,
      children: [
        Text(t.staticRuleList, style: Theme.of(context).textTheme.titleMedium),
        const SizedBox(height: 8),
        for (final rule in visible)
          ListTile(
            contentPadding: EdgeInsets.zero,
            leading: const Icon(Icons.route_outlined),
            title: Text(
              rule.kind.isEmpty ? rule.raw : matchTitle(context, rule.kind, ''),
            ),
            subtitle: Text(
              rule.kind.toUpperCase() == 'MATCH' && rule.target.isNotEmpty
                  ? t.staticRuleFallbackSummary(rule.target)
                  : rule.target.isNotEmpty && rule.policy.isNotEmpty
                      ? t.staticRuleMatchSummary(rule.target, rule.policy)
                      : rule.raw,
            ),
          ),
      ],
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
    final colors = Theme.of(context).colorScheme;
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
    return Container(
      width: double.infinity,
      margin: const EdgeInsets.only(top: 8),
      padding: const EdgeInsets.all(NetPilotSpacing.md),
      decoration: BoxDecoration(
        border: Border.all(color: colors.outlineVariant),
        borderRadius: BorderRadius.circular(NetPilotRadii.control),
      ),
      child: Column(
        crossAxisAlignment: CrossAxisAlignment.start,
        children: [
          Row(
            crossAxisAlignment: CrossAxisAlignment.start,
            children: [
              const Icon(Icons.rule_folder_outlined, size: 20),
              const SizedBox(width: 8),
              Expanded(
                child: Column(
                  crossAxisAlignment: CrossAxisAlignment.start,
                  children: [
                    Text(
                      matchTitle(context, rule.matchKind, rule.matchValue),
                      style: Theme.of(context).textTheme.titleSmall,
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
