import 'package:flutter/material.dart';

import '../app/netpilot_theme.dart';
import '../app_strings.dart';
import '../design/relief_background.dart';

/// The initial read has no route or connection result yet. Avoid displaying
/// a retry action or a diagram of traffic that has not been observed.
class HomeInitialRead extends StatelessWidget {
  const HomeInitialRead({
    super.key,
    required this.checkingTunnel,
    required this.readingProfiles,
  });

  final bool checkingTunnel;
  final bool readingProfiles;

  @override
  Widget build(BuildContext context) {
    final t = context.t;
    final message = checkingTunnel
        ? readingProfiles
            ? t.initialConfigurationAndStatus
            : t.initialTunnelStatus
        : t.profileCatalogLoading;
    final reduceMotion = MediaQuery.disableAnimationsOf(context);
    final icon = Icon(
        checkingTunnel ? Icons.route_rounded : Icons.description_outlined,
        size: 18,
        color: NetPilotTheme.brand);
    return ReliefBackground(
      child: Align(
        alignment: const Alignment(0, -.24),
        child: SingleChildScrollView(
          primary: false,
          padding: const EdgeInsets.all(16),
          child: Semantics(
            liveRegion: true,
            label: message,
            identifier: 'netpilot.connection.preparing',
            excludeSemantics: true,
            child: DecoratedBox(
              decoration: BoxDecoration(
                color: const Color(0xf7ffffff),
                borderRadius: BorderRadius.circular(NetPilotRadii.hero),
                border: Border.all(color: Colors.white),
                boxShadow: const [
                  BoxShadow(
                      color: Color(0x10173971),
                      blurRadius: 24,
                      offset: Offset(0, 6))
                ],
              ),
              child: Padding(
                padding: const EdgeInsets.fromLTRB(14, 12, 20, 12),
                child: Row(mainAxisSize: MainAxisSize.min, children: [
                  SizedBox.square(
                      dimension: 36,
                      child: Stack(
                        fit: StackFit.expand,
                        children: [
                          const DecoratedBox(
                              decoration: BoxDecoration(
                                  shape: BoxShape.circle,
                                  color: NetPilotTheme.graphBlue)),
                          if (!reduceMotion)
                            const CircularProgressIndicator(
                              strokeWidth: 2,
                              color: NetPilotTheme.brand,
                              strokeCap: StrokeCap.round,
                            ),
                          Center(child: icon)
                        ],
                      )),
                  const SizedBox(width: 12),
                  Flexible(
                      child: Text(message,
                          style: Theme.of(context)
                              .textTheme
                              .titleSmall
                              ?.copyWith(
                                  color: NetPilotTheme.graphInk,
                                  fontWeight: FontWeight.w600))),
                ]),
              ),
            ),
          ),
        ),
      ),
    );
  }
}
