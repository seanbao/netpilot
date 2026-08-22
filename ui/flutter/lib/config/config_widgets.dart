import 'package:flutter/material.dart';

import '../app/netpilot_theme.dart';
import '../app_strings.dart';
import '../bridge/models.dart';
import '../diagnostics/compiled_rule_presentation.dart';
import '../diagnostics/rule_explanation.dart';
import '../diagnostics/value_formatters.dart';
import '../profile/profile_editor_state.dart';
import '../profile/profile_hydration_state.dart';
import '../profile/profile_import_presentation.dart';
import '../profile/profile_import_state.dart';
import '../profile/profile_name_presentation.dart';
import '../profile/profile_widgets.dart';
import '../widgets/presentation.dart';

const configPickProfileFileSemanticsIdentifier =
    'netpilot.config.pick_profile_file';
const configSaveProfileSemanticsIdentifier = 'netpilot.config.save_profile';
const configDiscardProfileSemanticsIdentifier =
    'netpilot.config.discard_profile_changes';
const configPreviewProfileArtifactSemanticsIdentifier =
    'netpilot.config.preview_profile_artifact';
const configProfileArtifactPreviewSemanticsIdentifier =
    'netpilot.config.profile_artifact_preview';
const configPageScrollSemanticsIdentifier = 'netpilot.config.scroll';
const configPageScrollKey = ValueKey<String>('netpilot.config.scroll.view');
const configRawYamlSemanticsIdentifier = 'netpilot.config.raw_yaml';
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
    this.onRenameProfile,
    this.onDeleteProfile,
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
  final ValueChanged<ProfileSummaryView>? onRenameProfile;
  final ValueChanged<ProfileSummaryView>? onDeleteProfile;

  @override
  Widget build(BuildContext context) {
    final t = context.t;
    final actionsBlocked = busy || profileMutationBlocked;
    final sourceReplacementBlocked =
        actionsBlocked || editorSnapshot.hasUnsavedChanges;
    final canSave = !actionsBlocked &&
        (editorSnapshot.canImportAsNew || editorSnapshot.canSaveBoundProfile);
    final canDiscard = !actionsBlocked && editorSnapshot.hasUnsavedChanges;
    final canPreview = !actionsBlocked && editorSnapshot.canPreview;
    final showPickFile = !editorSnapshot.hasUnsavedChanges;
    final showDraftActions = editorSnapshot.hasUnsavedChanges;
    final showPreview = editorSnapshot.canPreview;
    return Semantics(
      identifier: configPageScrollSemanticsIdentifier,
      child: ListView(
        key: configPageScrollKey,
        restorationId: configPageScrollSemanticsIdentifier,
        padding: const EdgeInsets.all(NetPilotSpacing.md),
        children: [
          if (profileManagerTunnelStatus != null && profiles.isNotEmpty) ...[
            ProfileManagerCard(
              profiles: profiles,
              currentProfile: profile,
              busy: busy,
              tunnelStatus: profileManagerTunnelStatus!,
              editorHasUnsavedChanges: profileEditorHasUnsavedChanges,
              onSelectProfile: onSelectProfile!,
              onRenameProfile: onRenameProfile!,
              onDeleteProfile: onDeleteProfile!,
            ),
            const SizedBox(height: 12),
          ],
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
          editorSnapshot.status == ProfileEditorStatus.saved
              ? const SizedBox.shrink()
              : StatusBanner(
                  message: _editorStatusLabel(t, editorSnapshot.status),
                  isError:
                      editorSnapshot.status == ProfileEditorStatus.inconsistent,
                ),
          Wrap(
            spacing: 8,
            runSpacing: 8,
            children: [
              if (showPickFile)
                Semantics(
                  identifier: configPickProfileFileSemanticsIdentifier,
                  child: FilledButton.icon(
                    onPressed: sourceReplacementBlocked ? null : onPickFile,
                    icon: const Icon(Icons.file_open_outlined),
                    label: Text(t.chooseProfileFile),
                  ),
                ),
              if (showDraftActions)
                Semantics(
                  identifier: configSaveProfileSemanticsIdentifier,
                  child: FilledButton.icon(
                    onPressed: canSave ? onSave : null,
                    icon: const Icon(Icons.save_outlined),
                    label: Text(_saveActionLabel(t, editorSnapshot.status)),
                  ),
                ),
              if (showDraftActions)
                Semantics(
                  identifier: configDiscardProfileSemanticsIdentifier,
                  child: OutlinedButton.icon(
                    onPressed: canDiscard ? onDiscard : null,
                    icon: const Icon(Icons.undo_outlined),
                    label: Text(t.discardProfileChanges),
                  ),
                ),
              if (showPreview)
                Semantics(
                  identifier: configPreviewProfileArtifactSemanticsIdentifier,
                  child: OutlinedButton.icon(
                    onPressed: canPreview ? onPreview : null,
                    icon: const Icon(Icons.preview_outlined),
                    label: Text(t.previewProfileConfig),
                  ),
                ),
            ],
          ),
          const SizedBox(height: 12),
          Semantics(
            identifier: configRawYamlSemanticsIdentifier,
            container: true,
            child: Card(
              margin: EdgeInsets.zero,
              child: ExpansionTile(
                leading: const Icon(Icons.code_outlined),
                title: Text(t.rawProfileYaml),
                subtitle: Text(t.rawProfileYamlBody),
                childrenPadding: const EdgeInsets.fromLTRB(12, 0, 12, 12),
                children: [
                  TextField(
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
          if (profile != null) ...[
            if (profile!.warnings.isNotEmpty) ...[
              const SizedBox(height: 12),
              WarningList(
                title: t.profileWarnings,
                warnings: profile!.warnings,
              ),
            ],
            const SizedBox(height: 12),
            NodeList(nodes: profile!.nodes),
            const SizedBox(height: 12),
            StaticRuleList(rules: profile!.rules),
          ],
          if (compiledHash != null) ...[
            const SizedBox(height: 12),
            StatusBanner(message: '${t.previewArtifactHash}: $compiledHash'),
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
            CompiledRuntimeRuleList(
              rules: compiledRuntimeRules,
              runtimeConfig: runtimeConfig,
              busy: busy,
              onEditRuleSource: onEditRuleSource,
              onClearCacheSource: onClearCacheSource,
            ),
          ],
          if (compiledConfig != null) ...[
            const SizedBox(height: 12),
            if (compiledExecutionSummary case final summary?) ...[
              CompiledExecutionSummaryPanel(summary: summary),
              const SizedBox(height: 12),
            ],
            Semantics(
              identifier: configProfileArtifactPreviewSemanticsIdentifier,
              child: ProfileArtifactPreviewPanel(config: compiledConfig!),
            ),
          ],
        ],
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
  });

  final ProfileView profile;
  final List<ProfileSummaryView> exactDuplicateProfiles;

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
    final profile = widget.profile;
    final isExactDuplicate = widget.exactDuplicateProfiles.isNotEmpty;
    final presentation = profileImportPresentation(profile);
    return AlertDialog(
      title: Text(t.importPreview),
      content: SingleChildScrollView(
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
                style: Theme.of(context).textTheme.bodySmall,
              ),
              const SizedBox(height: 12),
              Semantics(
                identifier: importProfilePreviewAssessmentSemanticsIdentifier,
                container: true,
                child: _ImportAssessmentCard(presentation: presentation),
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
              Wrap(
                spacing: 8,
                runSpacing: 8,
                children: [
                  Metric(label: t.engine, value: profile.engine),
                  if (profile.configHash.isNotEmpty)
                    Metric(
                      label: t.configHash,
                      value: shortHash(profile.configHash),
                    ),
                  Metric(label: t.nodes, value: '${profile.nodes.length}'),
                  Metric(
                    label: t.groups,
                    value: '${profile.proxyGroups.length}',
                  ),
                  Metric(
                    label: t.staticRules,
                    value: '${profile.rules.length}',
                  ),
                ],
              ),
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
              if (presentation.technicalWarningCount > 0) ...[
                const SizedBox(height: 4),
                Semantics(
                  identifier:
                      importProfilePreviewTechnicalDetailsSemanticsIdentifier,
                  container: true,
                  child: ExpansionTile(
                    tilePadding: EdgeInsets.zero,
                    title: Text(
                      t.importTechnicalDetails(
                        presentation.technicalWarningCount,
                      ),
                    ),
                    children: [
                      WarningList(
                        title: t.profileWarnings,
                        warnings: profile.warnings,
                      ),
                    ],
                  ),
                ),
              ],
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

class _ImportAssessmentCard extends StatelessWidget {
  const _ImportAssessmentCard({required this.presentation});

  final ProfileImportPresentation presentation;

  @override
  Widget build(BuildContext context) {
    final t = context.t;
    final ready = presentation.readiness == ProfileImportReadiness.ready;
    final colors = Theme.of(context).colorScheme;
    return DecoratedBox(
      decoration: BoxDecoration(
        color: ready ? colors.secondaryContainer : colors.tertiaryContainer,
        borderRadius: BorderRadius.circular(NetPilotRadii.control),
      ),
      child: Padding(
        padding: const EdgeInsets.all(NetPilotSpacing.md),
        child: Row(
          crossAxisAlignment: CrossAxisAlignment.start,
          children: [
            Icon(
              ready ? Icons.check_circle_outline : Icons.warning_amber_outlined,
              size: 22,
            ),
            const SizedBox(width: 10),
            Expanded(
              child: Column(
                crossAxisAlignment: CrossAxisAlignment.start,
                children: [
                  Text(
                    ready
                        ? t.importReadyTitle
                        : t.importAttentionTitle(presentation.issues.length),
                    style: Theme.of(context).textTheme.titleSmall,
                  ),
                  const SizedBox(height: 4),
                  Text(ready ? t.importReadyBody : t.importAttentionBody),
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
