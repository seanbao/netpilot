import 'package:flutter/material.dart';

import '../app_strings.dart';

/// Normal strategy selection and a separate entry into the live custom editor.
class RoutingPolicyWorkspace extends StatelessWidget {
  const RoutingPolicyWorkspace({
    super.key,
    required this.overview,
    required this.onOpenCustom,
  });

  final Widget overview;
  final VoidCallback? onOpenCustom;

  @override
  Widget build(BuildContext context) {
    final zh = context.appLanguage == AppLanguage.zh;
    return ListView(
      key: const Key('routing-overview'),
      padding: const EdgeInsets.all(16),
      children: [
        overview,
        const SizedBox(height: 24),
        Card(
          margin: EdgeInsets.zero,
          child: ListTile(
            key: const Key('routing-custom-open'),
            leading: const Icon(Icons.tune),
            title: Text(zh ? '高级自定义' : 'Advanced customization'),
            subtitle: Text(zh
                ? '候选线路、选择顺序与详细参数'
                : 'Candidate paths, ordering and detailed parameters'),
            trailing: const Icon(Icons.chevron_right),
            onTap: onOpenCustom,
          ),
        ),
      ],
    );
  }
}
