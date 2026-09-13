import 'package:flutter/material.dart';

import 'experience_components.dart';
import '../app_strings.dart';
import '../bridge/control_v1_transport.dart' show writePlatformClipboardText;

/// Shows exact identifiers on demand. Each copy action copies only its value.
class TechnicalDetails extends StatelessWidget {
  const TechnicalDetails({super.key, required this.fields});

  final List<(String, String)> fields;

  @override
  Widget build(BuildContext context) {
    final t = context.t;
    return ExpansionTile(
      title: Text(t.technicalDetails),
      tilePadding: EdgeInsets.zero,
      dense: true,
      minTileHeight: 48,
      expansionAnimationStyle:
          AnimationStyle(duration: ExperienceMotion.inspection(context)),
      children: [
        for (final (label, value) in fields)
          Row(crossAxisAlignment: CrossAxisAlignment.start, children: [
            Expanded(
                child: Column(
                    crossAxisAlignment: CrossAxisAlignment.start,
                    children: [
                  Text(label, style: Theme.of(context).textTheme.labelMedium),
                  SelectableText(value,
                      style: const TextStyle(fontFamily: 'monospace')),
                ])),
            IconButton(
              tooltip: t.isZh ? '复制 $label' : 'Copy $label',
              icon: const Icon(Icons.copy_outlined, size: 18),
              onPressed: () async {
                String message;
                try {
                  await writePlatformClipboardText(value);
                  message = t.isZh ? '已复制 $label' : 'Copied $label';
                } catch (_) {
                  message = t.isZh
                      ? '复制失败，可长按选取内容。'
                      : 'Copy failed. Touch and hold to select the value.';
                }
                if (context.mounted) {
                  ScaffoldMessenger.of(context)
                      .showSnackBar(SnackBar(content: Text(message)));
                }
              },
            ),
          ]),
      ],
    );
  }
}
