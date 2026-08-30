part of 'enhancement_grants_page.dart';

extension _RestoreRoutingView on _EnhancementGrantsPageState {
  Widget _restoreRoutingPage(BuildContext context) {
    final zh = context.appLanguage == AppLanguage.zh;
    String text(String cn, String en) => zh ? cn : en;
    final slot = _restorableSlot;
    final scope = slot?.record.scope;
    final canRead = !_busy && _current && _mayRead;
    String? affected;
    if (scope?.hasTarget() == true) {
      final binding = scope!.target;
      final target = targetEndpoint(TargetIdentityView(
          kind: binding.kind,
          value: binding.value,
          port: binding.port,
          protocol: binding.protocol,
          family: binding.family));
      affected = text('目标 $target · ${binding.protocol.toUpperCase()}',
          'Destination $target · ${binding.protocol.toUpperCase()}');
    } else if (scope?.hasRule() == true) {
      final rule = scope!.rule;
      final name = '${rule.kind} ${rule.value}'.trim();
      affected = text('规则 $name', 'Rule $name');
    } else if (scope?.hasGroup() == true) {
      final group = scope!.group.name;
      affected = text('代理组 $group', 'Proxy group $group');
    }
    final canConfirm = affected != null && slot != null && _error == null;
    final showRead = canRead && !_outcomeSucceeded;
    return Scaffold(
      appBar: AppBar(title: Text(text('恢复按原配置', 'Restore original routing'))),
      body: Column(children: [
        if (widget.connectionControlsBuilder case final controls?)
          controls(context, localOperationInProgress: _busy, compact: true),
        Expanded(
          child: ExperiencePageContent(
              child: ListView(padding: NetPilotLayout.pagePadding, children: [
            TargetOperationPendingCard(
              coordinator: widget.operations,
              connectionControlsBuilder: widget.connectionControlsBuilder,
            ),
            if (widget.initialTarget case final target?)
              Text(targetEndpoint(target),
                  style: Theme.of(context)
                      .textTheme
                      .titleMedium
                      ?.copyWith(fontFamily: 'monospace')),
            if (_busy) const LinearProgressIndicator(),
            if (_error case final error?) Text(error),
            if (_outcome case final outcome?) Text(outcome),
            if (canConfirm)
              ExperienceMessage(
                icon: Icons.undo_rounded,
                tone: ExperienceTone.action,
                title: affected,
                body: text('撤销这条换线许可会影响此范围内的后续新连接。其他有效许可仍可能适用。',
                    'Revoking this permission affects future connections in this scope. Other valid permissions may still apply.'),
              )
            else if (!_busy && _outcome == null && _error == null)
              Text(_current && !_snapshotStale
                  ? text('本次连接使用的许可已失效或已变更。',
                      'The permission used by this connection has expired or changed.')
                  : text('请返回线路图，重新核对当前连接。',
                      'Return to the map and review the current connection.')),
          ])),
        ),
      ]),
      bottomNavigationBar: canConfirm || showRead
          ? ConnectionActionDock(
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
                      if (showRead)
                        TextButton(
                          onPressed: _load,
                          child: Text(text('重新读取授权', 'Reload permission')),
                        ),
                      if (canConfirm)
                        FilledButton(
                          key: const Key('restore-routing-confirm'),
                          onPressed: canRead && _mayReview
                              ? () => _revokeSavedSlot(slot)
                              : null,
                          child:
                              Text(text('撤销这条换线许可', 'Revoke this permission')),
                        ),
                    ],
                  ),
                ),
              ),
            )
          : null,
    );
  }
}
