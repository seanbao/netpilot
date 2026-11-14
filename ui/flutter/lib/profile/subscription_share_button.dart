import 'package:flutter/material.dart';

import '../app_strings.dart';
import '../bridge/control_v1_transport.dart'
    show setSubscriptionWindowSecure, writePlatformClipboardText;
import '../bridge/subscription_url_prefill.dart';
import '../design/connection_controls.dart';
import '../design/netpilot_qr_code.dart';

class SubscriptionShareButton extends StatelessWidget {
  const SubscriptionShareButton({
    super.key,
    required this.url,
    this.enabled = true,
    this.connectionControlsBuilder,
  });

  final String url;
  final bool enabled;
  final ConnectionControlsBuilder? connectionControlsBuilder;

  Future<void> _show(BuildContext context) async {
    FocusScope.of(context).unfocus();
    final zh = context.t.isZh;
    final matrix = NetPilotQrMatrix.tryEncode(url, maxVersion: 20);
    final navigator = Navigator.of(context, rootNavigator: true);
    final route = DialogRoute<bool>(
      context: context,
      themes: InheritedTheme.capture(from: context, to: navigator.context),
      builder: (context) => connectionAwareDialog(
        context,
        controlsBuilder: connectionControlsBuilder,
        scrollableContent: true,
        child: AlertDialog(
          scrollable: true,
          insetPadding:
              const EdgeInsets.symmetric(horizontal: 16, vertical: 24),
          title: Text(zh ? '订阅二维码' : 'Subscription QR code'),
          content: SizedBox(
            width: 320,
            child: Column(
              mainAxisSize: MainAxisSize.min,
              spacing: 12,
              children: [
                if (matrix != null) ...[
                  Text(zh
                      ? '二维码包含完整订阅链接，请仅在可信设备扫码'
                      : 'This QR code contains the full subscription URL. Only scan it on a trusted device.'),
                  AspectRatio(
                    aspectRatio: 1,
                    child: NetPilotQrCode(
                      matrix: matrix,
                      semanticLabel:
                          zh ? '订阅链接二维码' : 'Subscription link QR code',
                    ),
                  ),
                ] else
                  Text(zh
                      ? '链接过长，无法生成单个二维码。可复制完整订阅链接，请仅粘贴到可信设备。'
                      : 'This link is too long for a single QR code. Copy the full subscription URL and paste it only on a trusted device.'),
              ],
            ),
          ),
          actions: [
            TextButton(
              onPressed: () => Navigator.pop(context),
              child: Text(zh ? '关闭' : 'Close'),
            ),
            FilledButton.icon(
              onPressed: () => Navigator.pop(context, true),
              icon: const Icon(Icons.copy_rounded),
              label: Text(zh ? '复制链接' : 'Copy URL'),
            ),
          ],
        ),
      ),
    );
    final bool? copy;
    await setSubscriptionWindowSecure(true);
    try {
      if (!context.mounted) return;
      copy = await navigator.push(route);
      // The QR remains visible during the route's reverse animation.
      await route.completed;
    } finally {
      await setSubscriptionWindowSecure(false);
    }
    if (copy != true || !context.mounted) return;
    var copied = false;
    try {
      await writePlatformClipboardText(url, sensitive: true);
      copied = true;
    } catch (_) {
      // A denied clipboard write must not expose the URL in an error message.
    }
    if (!context.mounted) return;
    ScaffoldMessenger.of(context).showSnackBar(SnackBar(
      content: Text(copied
          ? (zh ? '已复制订阅链接' : 'Subscription URL copied')
          : (zh ? '未能复制订阅链接' : 'Could not copy subscription URL')),
    ));
  }

  @override
  Widget build(BuildContext context) {
    final uri = subscriptionPrefillUri(url);
    if (uri == null || uri.scheme != 'https' || uri.port != 443) {
      return const SizedBox.shrink();
    }
    return Align(
      alignment: AlignmentDirectional.centerStart,
      child: TextButton.icon(
        key: const Key('subscription-show-qr'),
        onPressed: enabled ? () => _show(context) : null,
        style: TextButton.styleFrom(minimumSize: const Size(48, 48)),
        icon: const Icon(Icons.qr_code),
        label: Text(context.t.isZh ? '显示二维码' : 'Show QR'),
      ),
    );
  }
}
