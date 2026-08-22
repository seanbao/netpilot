import 'package:flutter/material.dart';
import '../activity/target_operation_coordinator.dart';
import '../bridge/models.dart';
import '../design/connection_controls.dart';
import 'persistent_repair_draft_store.dart';
import 'rule_drafts_card.dart';
import 'rule_draft_store.dart';
import 'restored_repair_inputs_panel.dart';

/// Keeps the list current when an editor is opened from a restored input.
/// A refresh only reads private drafts; it never grants route authority.
class RepairDraftsSection extends StatefulWidget {
  const RepairDraftsSection({
    super.key,
    required this.profileId,
    required this.profile,
    required this.configurationRevision,
    required this.operations,
    required this.connectionControlsBuilder,
    required this.onContinue,
    this.ruleDraftStore,
    this.onResumeRule,
    this.busy = false,
    this.hideEmptyDrafts = false,
  });
  final RuleDraftStore? ruleDraftStore;
  final Future<void> Function(RuleOverlayDraft)? onResumeRule;
  final bool busy;
  final bool hideEmptyDrafts;
  final String profileId, configurationRevision;
  final ProfileView? profile;
  final TargetOperationCoordinator operations;
  final ConnectionControlsBuilder connectionControlsBuilder;
  final ValueChanged<PersistentRepairDraft> onContinue;

  @override
  State<RepairDraftsSection> createState() => _RepairDraftsSectionState();
}

class _RepairDraftsSectionState extends State<RepairDraftsSection> {
  int _draftsRevision = 0;

  @override
  Widget build(BuildContext context) => Column(children: [
        RuleDraftsCard(
          hideWhenEmpty: widget.hideEmptyDrafts,
          key: ValueKey('repair-drafts:${widget.profileId}'),
          store: widget.ruleDraftStore,
          onResume: widget.onResumeRule,
          busy: widget.busy,
          configurationRevision: widget.configurationRevision,
          repairStore: widget.operations.persistentDrafts!,
          profileId: widget.profileId,
          refreshRevision: _draftsRevision,
          connectionControlsBuilder: widget.connectionControlsBuilder,
          onContinue: widget.onContinue,
        ),
        if (widget.profile?.id == widget.profileId &&
            widget.operations.repairInputs != null)
          RestoredRepairInputsPanel(
            key: ValueKey('restored-repairs:${widget.profileId}'),
            profile: widget.profile!,
            configurationRevision: widget.configurationRevision,
            client: widget.operations.repairInputs!,
            operations: widget.operations,
            drafts: widget.operations.persistentDrafts!,
            connectionControlsBuilder: widget.connectionControlsBuilder,
            onContinue: widget.onContinue,
            onDraftsChanged: () => setState(() => _draftsRevision++),
          ),
      ]);
}
