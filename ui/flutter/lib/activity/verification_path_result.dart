import 'package:flutter/material.dart';

import '../bridge/gen/netpilot/v1/control.pb.dart' as pb;
import '../bridge/target_verification_models.dart';
import '../app/netpilot_theme.dart';
import '../design/experience_components.dart';
import 'target_evidence_presentation.dart';

/// A description of this check, never of an application's download outcome.
enum VerificationPathConclusion {
  scopeChanged,
  contentVerified,
  contentInterrupted,
  contentFailed,
  contentUnknown,
  identityVerified,
  identityFailed,
  identityUnknown,
  tlsIncomplete,
  tlsTimedOut,
  connectionFailed,
  udpUnsupported,
  quicVerified,
  quicFailed,
  quicUnknown,
  http3Verified,
  http3Failed,
  http3Unknown,
  unconfirmed;

  bool get verified =>
      this == contentVerified ||
      this == identityVerified ||
      this == quicVerified ||
      this == http3Verified;
  bool get failed =>
      this == contentInterrupted ||
      this == contentFailed ||
      this == identityFailed ||
      this == tlsIncomplete ||
      this == connectionFailed ||
      this == udpUnsupported ||
      this == quicFailed ||
      this == http3Failed;
  IconData get icon => verified
      ? Icons.check_circle_outline
      : failed
          ? Icons.error_outline
          : Icons.info_outline;
  ExperienceTone get tone => verified
      ? ExperienceTone.positive
      : failed
          ? ExperienceTone.error
          : ExperienceTone.neutral;

  String label(BuildContext context) {
    String text(String zh, String en) => targetText(context, zh, en);
    return switch (this) {
      scopeChanged => text('网络或规则已变化', 'Network or rules changed'),
      contentVerified => text('指定内容校验通过', 'Specified content verified'),
      contentInterrupted => text('内容传输中断', 'Content transfer interrupted'),
      contentFailed => text('内容检查失败', 'Content check failed'),
      contentUnknown => text('未能验证完整内容', 'Could not verify the full content'),
      identityVerified => text('证书检查通过', 'Certificate identity verified'),
      identityFailed => text('证书检查失败', 'Certificate check failed'),
      identityUnknown =>
        text('没有可用的证书检查结果', 'No usable certificate check result'),
      tlsIncomplete => text('TLS 握手未完成', 'TLS handshake incomplete'),
      tlsTimedOut => text('TLS 握手超时', 'TLS handshake timed out'),
      connectionFailed => text('线路连接失败', 'Path connection failed'),
      udpUnsupported => text('该出口不支持 UDP', 'This path does not support UDP'),
      quicVerified => text('QUIC 握手通过', 'QUIC handshake verified'),
      quicFailed => text('QUIC 握手失败', 'QUIC handshake failed'),
      quicUnknown => text('QUIC 握手待确认', 'QUIC handshake unconfirmed'),
      http3Verified => text('HTTP/3 内容已核验', 'HTTP/3 content verified'),
      http3Failed => text('HTTP/3 内容核验失败', 'HTTP/3 content check failed'),
      http3Unknown => text('HTTP/3 内容待确认', 'HTTP/3 content unconfirmed'),
      unconfirmed => text('这次检查未能判断能否访问', 'This check could not verify access'),
    };
  }

  static VerificationPathConclusion from(
      pb.RuntimeTargetVerificationResult row) {
    if (!row.contextValid) return scopeChanged;
    if (row.target.protocol == 'udp') {
      if (row.layers.any((layer) => layer.failure == 'udp_unsupported')) {
        return udpUnsupported;
      }
      final content =
          row.layers.where((layer) => layer.name == 'http3').singleOrNull;
      if (content != null) {
        if (row.http3Verified) return http3Verified;
        return content.outcome == 'failed' ? http3Failed : http3Unknown;
      }
      if (row.quicHandshakeSucceeded) return quicVerified;
      if (row.layers.any((layer) => layer.outcome == 'failed')) {
        return quicFailed;
      }
      return quicUnknown;
    }
    final http = row.layers.where((layer) => layer.name == 'http');
    if (http.isNotEmpty) {
      if (http.length != 1) return contentUnknown;
      final layer = http.single;
      if (layer.outcome == 'verified' && row.bodyComplete) {
        return contentVerified;
      }
      if (layer.outcome == 'failed') {
        return layer.failure == 'transport_failed' &&
                row.bodyBytes > 0 &&
                !row.bodyComplete
            ? contentInterrupted
            : contentFailed;
      }
      return contentUnknown;
    }
    final tls = row.layers.where((layer) => layer.name == 'tls');
    if (tls.isNotEmpty) {
      if (tls.length != 1) return identityUnknown;
      // A TLS exchange can end before the peer presents any certificate.
      // Only an explicit verification error identifies a certificate problem.
      return switch ((tls.single.outcome, tls.single.failure)) {
        ('verified', '') => identityVerified,
        ('failed', 'certificate_invalid') => identityFailed,
        ('failed', 'transport_failed') => tlsIncomplete,
        ('unknown', 'timeout') => tlsTimedOut,
        _ => identityUnknown,
      };
    }
    return row.layers.any(
            (layer) => layer.name == 'adapter' && layer.outcome == 'failed')
        ? connectionFailed
        : unconfirmed;
  }
}

/// The full lane is a target for tapping. The painted endpoints reinforce the
/// action without creating three competing accessibility or focus stops.
class VerificationRouteLane extends StatelessWidget {
  const VerificationRouteLane({
    super.key,
    required this.role,
    required this.path,
    required this.status,
    this.tone = ExperienceTone.neutral,
    this.recorded = false,
    this.viaNode = false,
    this.selected,
    this.actionLabel,
    this.onTap,
    this.comparison = false,
  });

  final String role, path, status;
  final ExperienceTone tone;
  final bool recorded, viaNode;
  final bool? selected;
  final String? actionLabel;
  final VoidCallback? onTap;
  final bool comparison;

  @override
  Widget build(BuildContext context) {
    final theme = Theme.of(context);
    final colors = theme.colorScheme;
    final active = selected == true;
    final radius = BorderRadius.circular(NetPilotRadii.card);
    return Semantics(
      button: onTap == null ? null : true,
      selected: selected,
      child: Material(
        color: active ? colors.primaryContainer : colors.surfaceContainerLow,
        shape: RoundedRectangleBorder(
          borderRadius: radius,
          side: BorderSide(
              color: active ? colors.primary : colors.outlineVariant),
        ),
        clipBehavior: Clip.antiAlias,
        child: InkWell(
          onTap: onTap,
          child: Padding(
            padding: const EdgeInsets.symmetric(horizontal: 14, vertical: 11),
            child: Column(
              mainAxisSize: MainAxisSize.min,
              crossAxisAlignment: CrossAxisAlignment.stretch,
              children: [
                if (comparison)
                  Align(
                    alignment: AlignmentDirectional.centerStart,
                    child: ExperienceStatusPill(
                      label: role,
                      tone: tone,
                      maxLines: 3,
                    ),
                  )
                else
                  Row(children: [
                    Expanded(
                      child: Text(role,
                          maxLines: 2,
                          overflow: TextOverflow.ellipsis,
                          style: theme.textTheme.labelMedium),
                    ),
                    if (active)
                      Icon(Icons.check_circle_outline,
                          color: colors.primary, size: 17),
                  ]),
                const SizedBox(height: 4),
                Tooltip(
                  message: path,
                  child: Text(path,
                      maxLines: actionLabel == null ? 2 : 1,
                      overflow: TextOverflow.ellipsis,
                      style: theme.textTheme.titleMedium?.copyWith(
                        fontFamily: comparison ? 'monospace' : null,
                      )),
                ),
                if (comparison)
                  const SizedBox(height: 4)
                else
                  VerificationRouteStroke(
                      tone: tone, recorded: recorded, viaNode: viaNode),
                Text(status,
                    maxLines: actionLabel == null ? null : 2,
                    overflow:
                        actionLabel == null ? null : TextOverflow.ellipsis,
                    style: theme.textTheme.labelMedium
                        ?.copyWith(color: _routeColor(context, tone))),
                if (actionLabel case final label?)
                  Padding(
                    padding: const EdgeInsets.only(top: 7),
                    child: Row(children: [
                      Expanded(
                          child: Text(label,
                              maxLines: 1,
                              overflow: TextOverflow.ellipsis,
                              style: theme.textTheme.labelMedium
                                  ?.copyWith(color: colors.primary))),
                      Icon(Icons.arrow_forward_rounded,
                          size: 16, color: colors.primary),
                    ]),
                  ),
              ],
            ),
          ),
        ),
      ),
    );
  }
}

class RouteComparisonStrip extends StatelessWidget {
  const RouteComparisonStrip({
    super.key,
    required this.original,
    required this.selected,
  });

  final Widget original, selected;

  @override
  Widget build(BuildContext context) {
    return LayoutBuilder(builder: (context, constraints) {
      final sideBySide = constraints.maxWidth >= 520 &&
          MediaQuery.textScalerOf(context).scale(1) <= 1.3;
      final arrow = ExcludeSemantics(
        child: Icon(
          sideBySide
              ? Icons.arrow_forward_rounded
              : Icons.arrow_downward_rounded,
          size: 18,
          color: Theme.of(context).colorScheme.onSurfaceVariant,
          textDirection: Directionality.of(context),
        ),
      );
      return sideBySide
          ? IntrinsicHeight(
              child: Row(
                spacing: 8,
                crossAxisAlignment: CrossAxisAlignment.stretch,
                children: [
                  Expanded(child: original),
                  Center(child: arrow),
                  Expanded(child: selected),
                ],
              ),
            )
          : Column(
              spacing: 4,
              crossAxisAlignment: CrossAxisAlignment.stretch,
              children: [original, arrow, selected],
            );
    });
  }
}

Color _routeColor(BuildContext context, ExperienceTone tone) {
  final colors = Theme.of(context).colorScheme;
  return switch (tone) {
    ExperienceTone.positive => ExperienceColors.positive,
    ExperienceTone.error => colors.error,
    ExperienceTone.caution => ExperienceColors.caution,
    ExperienceTone.action => colors.primary,
    _ => colors.onSurfaceVariant,
  };
}

class VerificationRouteStroke extends StatelessWidget {
  const VerificationRouteStroke(
      {super.key,
      required this.tone,
      required this.recorded,
      required this.viaNode});

  final ExperienceTone tone;
  final bool recorded, viaNode;

  @override
  Widget build(BuildContext context) => ExcludeSemantics(
        child: CustomPaint(
          size: const Size(double.infinity, 40),
          painter: _VerificationRoutePainter(
              _routeColor(context, tone), recorded, viaNode),
        ),
      );
}

class _VerificationRoutePainter extends CustomPainter {
  const _VerificationRoutePainter(this.color, this.recorded, this.viaNode);

  final Color color;
  final bool recorded, viaNode;

  @override
  void paint(Canvas canvas, Size size) {
    if (size.width < 28) return;
    final start = Offset(12, size.height * .78);
    final target = Offset(size.width - 12, size.height * .22);
    final relay = Offset.lerp(start, target, .5)!;
    final turn = (target.dx - start.dx) * .57;
    final line = Path()
      ..moveTo(start.dx, start.dy)
      ..cubicTo(start.dx + turn, start.dy, target.dx - turn, target.dy,
          target.dx, target.dy);
    final paint = Paint()
      ..style = PaintingStyle.stroke
      ..strokeCap = StrokeCap.round
      ..strokeWidth = 2.5
      ..color = color;
    if (recorded) {
      canvas.drawPath(
          line,
          Paint()
            ..style = PaintingStyle.stroke
            ..strokeWidth = 8
            ..color = color.withValues(alpha: .14));
      canvas.drawPath(line, paint);
    } else {
      final metric = line.computeMetrics().first;
      for (var distance = 0.0; distance < metric.length; distance += 10) {
        canvas.drawPath(metric.extractPath(distance, distance + 5), paint);
      }
    }
    canvas.drawRRect(
        RRect.fromRectAndRadius(
            Rect.fromCenter(center: start, width: 12, height: 8),
            const Radius.circular(2)),
        paint);
    if (viaNode) {
      canvas.drawPath(
          Path()
            ..moveTo(relay.dx, relay.dy - 7)
            ..lineTo(relay.dx + 7, relay.dy)
            ..lineTo(relay.dx, relay.dy + 7)
            ..lineTo(relay.dx - 7, relay.dy)
            ..close(),
          Paint()..color = color);
    }
    canvas.drawCircle(target, 5, paint);
  }

  @override
  bool shouldRepaint(covariant _VerificationRoutePainter oldDelegate) =>
      color != oldDelegate.color ||
      recorded != oldDelegate.recorded ||
      viaNode != oldDelegate.viaNode;
}

bool verificationChainUsesNode(Iterable<String> chain) =>
    chain.any((hop) => hop.isNotEmpty && hop.toUpperCase() != 'DIRECT');

class VerificationPathResultCard extends StatelessWidget {
  const VerificationPathResultCard({
    super.key,
    required this.result,
    required this.layerLabel,
    required this.outcomeLabel,
    required this.reasonLabel,
    this.pathRole,
    this.pathLabel,
    this.grouped = false,
    this.showRoute = true,
  });

  final pb.RuntimeTargetVerificationResult result;
  final String? pathRole;
  final String? pathLabel;
  final bool grouped;
  final bool showRoute;
  final String Function(String) layerLabel, outcomeLabel, reasonLabel;

  @override
  Widget build(BuildContext context) {
    String text(String zh, String en) => targetText(context, zh, en);
    final conclusion = VerificationPathConclusion.from(result);
    final quic = result.target.protocol == 'udp';
    final showHandshake = quic && result.quicHandshakeSucceeded;
    final showElapsed = quic ? conclusion.failed : result.elapsedMs > 0;
    final title = conclusion.label(context);
    final colors = Theme.of(context).colorScheme;
    final color = conclusion.verified
        ? ExperienceColors.positive
        : conclusion.failed
            ? colors.error
            : colors.onSurfaceVariant;
    const telemetry = TextStyle(fontFamily: 'monospace');
    final metrics = [
      if (showElapsed)
        TextSpan(children: [
          TextSpan(text: text('本次检查耗时 ', 'This check took ')),
          TextSpan(text: '${result.elapsedMs} ms', style: telemetry),
        ]),
      if (result.readBytes > 0 || result.writtenBytes > 0) ...[
        if (showElapsed) const TextSpan(text: ' · '),
        TextSpan(text: text('本次检查流量 ', 'Traffic from this check ')),
        TextSpan(
            text: '↓ ${result.readBytes} B · ↑ ${result.writtenBytes} B',
            style: telemetry),
      ],
    ];
    final recordedPath = result.actualChain.isEmpty
        ? null
        : '${text('本次检查记录的路径', 'Path recorded by this check')}\n${result.actualChain.join(' → ')}';

    final content = Padding(
      padding: const EdgeInsets.fromLTRB(14, 12, 14, 2),
      child: Column(
        crossAxisAlignment: CrossAxisAlignment.stretch,
        children: [
          Row(crossAxisAlignment: CrossAxisAlignment.start, children: [
            ExperienceIconTile(conclusion.icon,
                tone: conclusion.tone, size: 32),
            const SizedBox(width: 10),
            Expanded(
              child: Column(
                crossAxisAlignment: CrossAxisAlignment.start,
                children: [
                  Text(
                      pathRole == null
                          ? pathLabel ?? result.path
                          : '$pathRole · ${pathLabel ?? result.path}',
                      style: Theme.of(context).textTheme.titleSmall),
                  const SizedBox(height: 2),
                  ExperienceStatusPill(
                    label: title,
                    tone: conclusion.tone,
                    maxLines: 2,
                  ),
                ],
              ),
            ),
            if (!quic && result.elapsedMs > 0)
              ExcludeSemantics(
                child: ExperienceStatusPill(
                  label: '${result.elapsedMs} ms',
                  tone: conclusion.tone,
                  monospace: true,
                ),
              ),
          ]),
          if (showHandshake) ...[
            const SizedBox(height: 8),
            Wrap(
              spacing: 6,
              runSpacing: 6,
              children: [
                if (conclusion != VerificationPathConclusion.quicVerified)
                  ExperienceStatusPill(
                    label:
                        VerificationPathConclusion.quicVerified.label(context),
                    tone: ExperienceTone.positive,
                  ),
                ExperienceStatusPill(
                  label: 'ALPN ${result.negotiatedAlpn}',
                  tone: ExperienceTone.action,
                  monospace: true,
                ),
              ],
            ),
            const SizedBox(height: 8),
            Text.rich(
                TextSpan(children: [
                  TextSpan(text: text('QUIC 握手耗时 ', 'QUIC handshake took ')),
                  TextSpan(
                      text: '${result.quicHandshakeMs} ms', style: telemetry),
                ]),
                style: Theme.of(context).textTheme.labelMedium),
          ],
          if (showHandshake || showElapsed || conclusion.failed) ...[
            SizedBox(height: showHandshake ? 4 : 8),
            ExcludeSemantics(
              child: _ProbeLatencyBar(
                elapsedMs: showHandshake && !conclusion.failed
                    ? result.quicHandshakeMs
                    : result.elapsedMs.toInt(),
                failed: conclusion.failed,
                color: color,
              ),
            ),
          ],
          if (showRoute)
            VerificationRouteStroke(
                tone: conclusion.tone,
                recorded: result.actualChain.isNotEmpty,
                viaNode: verificationChainUsesNode(result.actualChain)),
          if (metrics.isNotEmpty)
            Padding(
              padding: const EdgeInsets.only(top: 3),
              child: Text.rich(
                TextSpan(children: metrics),
                style: Theme.of(context).textTheme.bodySmall,
              ),
            ),
          if (!showRoute && recordedPath != null)
            Padding(
              padding: const EdgeInsets.only(top: 6),
              child: SelectableText(recordedPath,
                  style: Theme.of(context).textTheme.bodySmall),
            ),
          if (conclusion == VerificationPathConclusion.identityVerified ||
              conclusion == VerificationPathConclusion.quicVerified)
            Padding(
              padding: const EdgeInsets.only(top: 6),
              child: Text(
                text('本次未验证页面或下载内容。',
                    'Page or download content was not checked.'),
                style: Theme.of(context).textTheme.bodySmall,
              ),
            ),
          ExpansionTile(
            key: ValueKey('verification-evidence-${result.path}'),
            expansionAnimationStyle: AnimationStyle(
              duration: ExperienceMotion.transition(context),
            ),
            tilePadding: EdgeInsets.zero,
            title: Text(text('检查详情', 'Check details'),
                style: Theme.of(context).textTheme.labelLarge),
            childrenPadding: const EdgeInsets.only(bottom: 10),
            expandedCrossAxisAlignment: CrossAxisAlignment.stretch,
            children: [
              for (final layer in result.layers)
                Padding(
                  padding: const EdgeInsets.only(bottom: 6),
                  child: Text(
                      '${layerLabel(layer.name)} · ${outcomeLabel(layer.outcome)}${layer.failure.isEmpty ? '' : '\n${reasonLabel(layer.failure)}'}'),
                ),
              if (!result.contextValid)
                Text(text('此结果的网络或规则范围已变化。',
                    'The network or routing scope for this result changed.')),
              const Divider(),
              if (showRoute && recordedPath != null)
                SelectableText(recordedPath),
              if (result.certificateSha256.isNotEmpty)
                SelectableText(
                    '${quic ? text('证书 SHA-256', 'Certificate SHA-256') : 'TLS SHA-256'}: ${result.certificateSha256}',
                    style: telemetry),
              if (result.httpContractId.isNotEmpty)
                SelectableText(
                    '${quic ? 'HTTP/3' : 'HTTP'} ${result.httpStatus} · ${result.bodyBytes} B\n'
                    '${result.bodyComplete ? text('已读取完整内容', 'Body fully read') : text('未读完', 'Body incomplete')}\n'
                    'SHA-256: ${result.bodySha256}'),
            ],
          ),
        ],
      ),
    );
    return grouped
        ? content
        : ExperienceSection(radius: NetPilotRadii.hero, child: content);
  }
}

class _ProbeLatencyBar extends StatelessWidget {
  const _ProbeLatencyBar({
    required this.elapsedMs,
    required this.failed,
    required this.color,
  });

  final int elapsedMs;
  final bool failed;
  final Color color;

  @override
  Widget build(BuildContext context) {
    final colors = Theme.of(context).colorScheme;
    final targetFactor =
        failed ? 1.0 : (1.0 - (elapsedMs / 1600.0)).clamp(0.18, 0.94);
    final duration = ExperienceMotion.inspection(context);
    Widget bar(double factor) => ClipRRect(
          borderRadius: BorderRadius.circular(4),
          child: SizedBox(
            height: 6,
            child: ColoredBox(
              color: colors.surfaceContainerHighest,
              child: Align(
                alignment: AlignmentDirectional.centerStart,
                child: FractionallySizedBox(
                  widthFactor: factor,
                  heightFactor: 1,
                  child: ColoredBox(color: color),
                ),
              ),
            ),
          ),
        );
    if (duration == Duration.zero) return bar(targetFactor);
    return TweenAnimationBuilder<double>(
      tween: Tween(begin: 0.08, end: targetFactor),
      duration: duration,
      curve: ExperienceMotion.curve,
      builder: (context, value, _) => bar(value),
    );
  }
}
