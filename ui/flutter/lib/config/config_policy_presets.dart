import 'package:flutter/material.dart';

import '../app_strings.dart';
import '../bridge/models.dart';
import '../design/experience_components.dart';
import '../rules/routing_grant_status.dart';

class ConfigPolicyPresets extends StatefulWidget {
  const ConfigPolicyPresets({
    super.key,
    required this.catalog,
    required this.current,
    required this.busy,
    required this.loading,
    required this.onLoad,
    required this.onSelect,
    required this.onOpen,
    this.onOpenGrants,
  });

  final BuiltInPolicyCatalogView? catalog;
  final BuiltInPolicyRefView? current;
  final bool busy, loading;
  final VoidCallback onLoad, onOpen;
  final VoidCallback? onOpenGrants;
  final ValueChanged<BuiltInPolicyResolutionView> onSelect;

  @override
  State<ConfigPolicyPresets> createState() => _ConfigPolicyPresetsState();
}

class _ConfigPolicyPresetsState extends State<ConfigPolicyPresets> {
  @override
  void initState() {
    super.initState();
    if (widget.catalog == null && !widget.loading) {
      WidgetsBinding.instance.addPostFrameCallback((_) {
        if (mounted && widget.catalog == null && !widget.loading) {
          widget.onLoad();
        }
      });
    }
  }

  @override
  Widget build(BuildContext context) {
    final t = context.t;
    final policies = widget.catalog?.policies.take(4).toList() ?? [];
    final theme = Theme.of(context);
    final linkStyle = TextButton.styleFrom(
      visualDensity: VisualDensity.standard,
      tapTargetSize: MaterialTapTargetSize.padded,
      foregroundColor: const Color(0xff1456f0),
      minimumSize: const Size(48, 28),
      padding: const EdgeInsets.symmetric(horizontal: 6, vertical: 2),
      textStyle: theme.textTheme.labelSmall?.copyWith(
        fontWeight: FontWeight.w700,
      ),
    );
    Widget tile(BuiltInPolicyResolutionView policy) {
      final selected = policy.ref.id == widget.current?.id &&
          policy.ref.version == widget.current?.version;
      final description = t.policyDescription(policy.ref.id);
      final brief = policy.ref.id == 'stable-v1'
          ? (t.isZh ? '减少频繁切换' : 'Fewer path changes')
          : description;
      final enabled = !widget.busy && !selected;
      return Semantics(
        selected: selected,
        button: true,
        enabled: enabled,
        child: ExperienceTactile(
          enabled: enabled,
          pressedScale: 0.975,
          child: AnimatedContainer(
            duration: ExperienceMotion.transition(context),
            curve: ExperienceMotion.curve,
            decoration: BoxDecoration(
              borderRadius: BorderRadius.circular(8),
              boxShadow: selected
                  ? [
                      BoxShadow(
                        color: const Color(0xff1456f0).withValues(alpha: .14),
                        blurRadius: 8,
                        offset: const Offset(0, 2),
                      ),
                    ]
                  : null,
            ),
            child: Material(
              color: selected ? const Color(0xffeff4ff) : Colors.white,
              animateColor: true,
              animationDuration: ExperienceMotion.transition(context),
              shape: RoundedRectangleBorder(
                borderRadius: BorderRadius.circular(8),
                side: BorderSide(
                  width: selected ? 1.5 : 1,
                  color: selected
                      ? const Color(0xff1456f0)
                      : const Color(0xffe2e7f0),
                ),
              ),
              clipBehavior: Clip.antiAlias,
              child: InkWell(
                onTap: !enabled
                    ? null
                    : policy.compatibility ==
                            RoutingPolicyCompatibilityView.applicable
                        ? () => widget.onSelect(policy)
                        : widget.onOpen,
                hoverColor: const Color(0xfff8fafc),
                child: Tooltip(
                  message: description.isEmpty
                      ? t.policyName(policy.ref.id)
                      : description,
                  child: ConstrainedBox(
                    constraints: const BoxConstraints(minHeight: 52),
                    child: Padding(
                      padding: const EdgeInsets.all(9),
                      child: Column(
                        crossAxisAlignment: CrossAxisAlignment.start,
                        children: [
                          Row(children: [
                            Expanded(
                                child: Text(t.policyName(policy.ref.id),
                                    maxLines: 1,
                                    overflow: TextOverflow.ellipsis,
                                    style: theme.textTheme.labelLarge?.copyWith(
                                      fontSize: 12.5,
                                      fontWeight: FontWeight.w700,
                                      color: selected
                                          ? const Color(0xff1456f0)
                                          : const Color(0xff0b1324),
                                    ))),
                            AnimatedScale(
                              duration: ExperienceMotion.transition(context),
                              curve: ExperienceMotion.springCurve,
                              scale: selected ? 1 : 0,
                              child: selected
                                  ? const DecoratedBox(
                                      decoration: BoxDecoration(
                                          color: Color(0xff1456f0),
                                          shape: BoxShape.circle),
                                      child: SizedBox.square(
                                        dimension: 15,
                                        child: Icon(Icons.check_rounded,
                                            size: 11, color: Colors.white),
                                      ),
                                    )
                                  : const SizedBox.shrink(),
                            ),
                          ]),
                          if (brief.isNotEmpty) ...[
                            const SizedBox(height: 3),
                            Text(brief,
                                style: theme.textTheme.labelSmall?.copyWith(
                                    fontSize: 10.5,
                                    color: const Color(0xff64748b))),
                          ],
                        ],
                      ),
                    ),
                  ),
                ),
              ),
            ),
          ),
        ),
      );
    }

    return ExperienceSection(
      child: ExperienceAnimatedSize(
          child: Padding(
        padding: const EdgeInsets.all(8),
        child: Column(
            mainAxisSize: MainAxisSize.min,
            crossAxisAlignment: CrossAxisAlignment.stretch,
            children: [
              ExperienceSectionHeading(
                t.isZh ? '选路偏好' : 'Routing presets',
                compact: true,
                trailing: TextButton(
                  onPressed: widget.busy ? null : widget.onOpen,
                  style: linkStyle,
                  child: Text(t.routingWorkspaceTitle),
                ),
              ),
              const SizedBox(height: 2),
              if (policies.isEmpty)
                Align(
                  alignment: AlignmentDirectional.centerStart,
                  child: TextButton(
                    onPressed: widget.loading ? null : widget.onLoad,
                    child: Text(widget.loading
                        ? t.strategyLoading
                        : t.isZh
                            ? '读取选路预设'
                            : 'Read routing presets'),
                  ),
                )
              else
                LayoutBuilder(builder: (context, box) {
                  final columns = box.maxWidth >= 180 &&
                          MediaQuery.textScalerOf(context).scale(1) <= 1.3
                      ? 2
                      : 1;
                  return Column(
                    crossAxisAlignment: CrossAxisAlignment.stretch,
                    children: [
                      for (var i = 0; i < policies.length; i += columns) ...[
                        if (i > 0) const SizedBox(height: 6),
                        if (columns == 1)
                          tile(policies[i])
                        else
                          IntrinsicHeight(
                            child: Row(
                              crossAxisAlignment: CrossAxisAlignment.stretch,
                              children: [
                                Expanded(child: tile(policies[i])),
                                const SizedBox(width: 6),
                                Expanded(
                                    child: i + 1 < policies.length
                                        ? tile(policies[i + 1])
                                        : const SizedBox.shrink()),
                              ],
                            ),
                          ),
                      ],
                    ],
                  );
                }),
              if (widget.onOpenGrants != null &&
                  RoutingGrantStatus.maybeOf(context)?.active?.isEmpty == true)
                Row(children: [
                  Expanded(
                      child: Text(
                          t.isZh
                              ? '尚未授权换线范围，授权后生效'
                              : 'No rerouting scope authorized yet · Applies after approval',
                          style: theme.textTheme.bodySmall)),
                  const SizedBox(width: 4),
                  TextButton(
                      key: const Key('config-policy-zero-grant-cta'),
                      style: linkStyle,
                      onPressed: widget.busy ? null : widget.onOpenGrants,
                      child: Text(t.isZh ? '去授权' : 'Authorize')),
                ]),
            ]),
      )),
    );
  }
}
