import 'package:flutter/widgets.dart';

import '../bridge/gen/netpilot/v1/control.pb.dart' as pb;
import '../bridge/scoped_target_transfer_models.dart';
import '../bridge/target_evidence_models.dart';
import 'target_evidence_presentation.dart';

String targetRouteName(BuildContext context, String name) =>
    name == 'DIRECT' ? targetText(context, '直连', 'Direct') : name;

// Native chains start with the physical exit. Match the connection map's
// group → node order when showing the route, without rewriting evidence.
String targetRouteChain(BuildContext context, List<String> chain) =>
    chain.reversed.map((name) => targetRouteName(context, name)).join(' → ');

// A fallback retains the first candidate's rank basis. Describe a route as a
// sample only when we observed traffic on the selected connection itself.
bool sampledNewConnection(pb.RuntimeEnhancementTargetCacheEntry entry,
        pb.RuntimeEnhancementTargetTransferAdoption attempt) =>
    entry.target.protocol == 'tcp' &&
    attempt.selection.rankBasis == 'short_connection_exploration' &&
    attempt.selection.actualAttemptLane == 'rank_selected' &&
    attempt.selection.selectedCandidateIdentity == attempt.candidateIdentity &&
    attempt.attemptId != entry.lastTlsHelloRace.winnerAttemptId &&
    hasObservedRoute(attempt);

// An adapter may return an object and still lose the attempt or be cancelled.
// The native settlement links the selected TCP connection or matched UDP pair.
bool targetVisitUsedExit(TargetRawEventView event) =>
    event.actualAdapter.isNotEmpty &&
    !event.cancelled &&
    (event.dialOutcome == 'returned_connection' &&
            event.disposition == 'winner' ||
        event.ordinaryObservation?.matchedDatagram == true);
