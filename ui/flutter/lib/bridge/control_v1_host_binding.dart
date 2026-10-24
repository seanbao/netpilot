import 'package:netpilot/bridge/gen/netpilot/v1/common.pb.dart' as common;

import 'control_v1_transport.dart';

common.OperationOwner controlV1OperationOwner(common.Operation operation) =>
    operation.value >= 100 &&
            operation.value < 200 &&
            operation != common.Operation.OPERATION_READ_LIVE_SELECTOR_GROUPS
        ? common.OperationOwner.OPERATION_OWNER_CORE
        : common.OperationOwner.OPERATION_OWNER_PLATFORM_HOST;

/// Immutable description of the platform Host connected to control.v1.
///
/// Shared application code consumes this value without knowing which platform
/// owns the transport or which capabilities that platform can truthfully
/// provide. Platform composition roots are responsible for constructing it.
final class ControlV1HostBinding {
  ControlV1HostBinding({
    required this.platform,
    required this.exchange,
    required String inlineProfileSourceName,
    required this.negotiationTimeout,
    required Iterable<common.Operation> requiredOperations,
    required Iterable<common.Operation> optionalOperations,
    this.androidInspections,
    NetPilotRuntimeInspections? runtimeInspections,
  })  : runtimeInspections = runtimeInspections ?? androidInspections,
        inlineProfileSourceName = inlineProfileSourceName.trim(),
        requiredOperations = List<common.Operation>.unmodifiable(
          requiredOperations,
        ),
        optionalOperations = List<common.Operation>.unmodifiable(
          optionalOperations,
        ) {
    if (platform == common.Platform.PLATFORM_UNSPECIFIED ||
        !common.Platform.values.contains(platform)) {
      throw ArgumentError.value(platform, 'platform', 'must be specified');
    }
    if (this.inlineProfileSourceName.isEmpty) {
      throw ArgumentError.value(
        inlineProfileSourceName,
        'inlineProfileSourceName',
        'must not be blank',
      );
    }
    if (negotiationTimeout <= Duration.zero ||
        negotiationTimeout > maxControlV1NegotiationTimeout) {
      throw ArgumentError.value(
        negotiationTimeout,
        'negotiationTimeout',
        'must be positive and at most 120 seconds',
      );
    }
    _validateOperationPartition(
      name: 'requiredOperations',
      operations: this.requiredOperations,
    );
    _validateOperationPartition(
      name: 'optionalOperations',
      operations: this.optionalOperations,
    );
    final overlap = this
        .requiredOperations
        .toSet()
        .intersection(this.optionalOperations.toSet());
    if (overlap.isNotEmpty) {
      throw ArgumentError.value(
        overlap,
        'optionalOperations',
        'must not overlap requiredOperations',
      );
    }
    requestedOperations = List<common.Operation>.unmodifiable(
      <common.Operation>[
        ...this.requiredOperations,
        ...this.optionalOperations,
      ],
    );
  }

  final common.Platform platform;
  final NetPilotControlV1Exchange exchange;
  final NetPilotRuntimeInspections? runtimeInspections;
  final NetPilotAndroidInspections? androidInspections;
  final String inlineProfileSourceName;
  final Duration negotiationTimeout;
  final List<common.Operation> requiredOperations;
  final List<common.Operation> optionalOperations;
  late final List<common.Operation> requestedOperations;

  /// Reuses platform identity and capability policy with another transport.
  ///
  /// This is used by the in-process development Host and transport decorators;
  /// it does not change the negotiated platform contract.
  ControlV1HostBinding withExchange(NetPilotControlV1Exchange exchange) {
    return ControlV1HostBinding(
      platform: platform,
      exchange: exchange,
      inlineProfileSourceName: inlineProfileSourceName,
      negotiationTimeout: negotiationTimeout,
      requiredOperations: requiredOperations,
      optionalOperations: optionalOperations,
    );
  }

  static void _validateOperationPartition({
    required String name,
    required List<common.Operation> operations,
  }) {
    if (operations.any(
      (operation) =>
          operation == common.Operation.OPERATION_UNSPECIFIED ||
          !common.Operation.values.contains(operation),
    )) {
      throw ArgumentError.value(
        operations,
        name,
        'must contain only specified control.v1 operations',
      );
    }
    if (operations.toSet().length != operations.length) {
      throw ArgumentError.value(
          operations, name, 'must not contain duplicates');
    }
  }
}

const maxControlV1NegotiationTimeout = Duration(seconds: 120);
