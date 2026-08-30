import 'dart:typed_data';

import 'package:flutter_test/flutter_test.dart';
import 'package:netpilot/bridge/control_v1_host_binding.dart';
import 'package:netpilot/bridge/gen/netpilot/v1/common.pb.dart' as common;
import 'package:netpilot/platform/android/android_control_v1_host_binding.dart';

void main() {
  group('AndroidControlV1HostBinding.production', () {
    test('keeps the Android production contract exact', () {
      final binding = AndroidControlV1HostBinding.production();

      expect(binding, isA<ControlV1HostBinding>());
      expect(binding.platform, common.Platform.PLATFORM_ANDROID);
      expect(binding.inlineProfileSourceName, 'android-inline');
      expect(binding.negotiationTimeout, const Duration(seconds: 60));
      expect(binding.requiredOperations, orderedEquals(_androidRequired));
      expect(binding.optionalOperations, orderedEquals(_androidOptional));
      expect(
        binding.requestedOperations,
        orderedEquals(<common.Operation>[
          ..._androidRequired,
          ..._androidOptional,
        ]),
      );

      expect(binding.requiredOperations, hasLength(40));
      expect(binding.optionalOperations, hasLength(44));
      expect(binding.requestedOperations, hasLength(84));
      expect(binding.requestedOperations.toSet(), hasLength(84));
      expect(
        binding.requiredOperations
            .toSet()
            .intersection(binding.optionalOperations.toSet()),
        isEmpty,
      );
    });
  });

  group('ControlV1HostBinding validation', () {
    test('rejects an unspecified platform', () {
      expect(
        () => _binding(platform: common.Platform.PLATFORM_UNSPECIFIED),
        throwsArgumentError,
      );
    });

    test('rejects an empty inline profile source name', () {
      expect(
        () => _binding(inlineProfileSourceName: ''),
        throwsArgumentError,
      );
      expect(
        () => _binding(inlineProfileSourceName: '   '),
        throwsArgumentError,
      );
    });

    test('rejects a non-positive negotiation timeout', () {
      expect(
        () => _binding(negotiationTimeout: Duration.zero),
        throwsArgumentError,
      );
      expect(
        () => _binding(negotiationTimeout: const Duration(milliseconds: -1)),
        throwsArgumentError,
      );
    });

    test('rejects an unspecified operation in either partition', () {
      expect(
        () => _binding(
          requiredOperations: const [
            common.Operation.OPERATION_UNSPECIFIED,
          ],
        ),
        throwsArgumentError,
      );
      expect(
        () => _binding(
          optionalOperations: const [
            common.Operation.OPERATION_UNSPECIFIED,
          ],
        ),
        throwsArgumentError,
      );
    });

    test('rejects duplicate operations within either partition', () {
      expect(
        () => _binding(
          requiredOperations: const [
            common.Operation.OPERATION_IMPORT_PROFILE,
            common.Operation.OPERATION_IMPORT_PROFILE,
          ],
        ),
        throwsArgumentError,
      );
      expect(
        () => _binding(
          optionalOperations: const [
            common.Operation.OPERATION_UPDATE_UI_PREFERENCES,
            common.Operation.OPERATION_UPDATE_UI_PREFERENCES,
          ],
        ),
        throwsArgumentError,
      );
    });

    test('rejects overlap between required and optional operations', () {
      expect(
        () => _binding(
          requiredOperations: const [
            common.Operation.OPERATION_IMPORT_PROFILE,
          ],
          optionalOperations: const [
            common.Operation.OPERATION_IMPORT_PROFILE,
          ],
        ),
        throwsArgumentError,
      );
    });
  });
}

ControlV1HostBinding _binding({
  common.Platform platform = common.Platform.PLATFORM_ANDROID,
  String inlineProfileSourceName = 'test-inline',
  Duration negotiationTimeout = const Duration(seconds: 5),
  List<common.Operation> requiredOperations = const [
    common.Operation.OPERATION_IMPORT_PROFILE,
  ],
  List<common.Operation> optionalOperations = const [
    common.Operation.OPERATION_UPDATE_UI_PREFERENCES,
  ],
}) {
  return ControlV1HostBinding(
    platform: platform,
    exchange: _unusedExchange,
    inlineProfileSourceName: inlineProfileSourceName,
    negotiationTimeout: negotiationTimeout,
    requiredOperations: requiredOperations,
    optionalOperations: optionalOperations,
  );
}

Future<Uint8List> _unusedExchange(Uint8List request, Duration timeout) async {
  throw UnsupportedError('The binding validation tests do not exchange data');
}

const _androidRequired = <common.Operation>[
  common.Operation.OPERATION_IMPORT_PROFILE,
  common.Operation.OPERATION_SAVE_PROFILE,
  common.Operation.OPERATION_LIST_PROFILES,
  common.Operation.OPERATION_GET_PROFILE_CONTENT,
  common.Operation.OPERATION_GET_PROFILE_DETAIL,
  common.Operation.OPERATION_LIST_BUILT_IN_POLICIES,
  common.Operation.OPERATION_PUT_PROFILE_CONTENT,
  common.Operation.OPERATION_ACTIVATE_PROFILE,
  common.Operation.OPERATION_RENAME_PROFILE,
  common.Operation.OPERATION_DELETE_PROFILE,
  common.Operation.OPERATION_QUERY_MUTATION,
  common.Operation.OPERATION_LIST_MUTATIONS,
  common.Operation.OPERATION_LOAD_UI_PREFERENCES,
  common.Operation.OPERATION_GET_NOTIFICATION_PERMISSION_STATUS,
  common.Operation.OPERATION_ENSURE_NOTIFICATION_PERMISSION,
  common.Operation.OPERATION_OPEN_APP_SETTINGS,
  common.Operation.OPERATION_EXPORT_DIAGNOSTICS,
  common.Operation.OPERATION_PICK_PROFILE_FILE,
  common.Operation.OPERATION_GET_TUNNEL_STATUS,
  common.Operation.OPERATION_GET_HOST_DIAGNOSTICS,
  common.Operation.OPERATION_GET_RUNTIME_CONFIG,
  common.Operation.OPERATION_LIST_RUNTIME_OBSERVATIONS,
  common.Operation.OPERATION_LIST_RUNTIME_METRIC_SAMPLES,
  common.Operation.OPERATION_LIST_RUNTIME_CHANGES,
  common.Operation.OPERATION_PROBE_PATHS,
  common.Operation.OPERATION_PREPARE_TUNNEL_ARTIFACT,
  common.Operation.OPERATION_PREVIEW_PROFILE_ARTIFACT,
  common.Operation.OPERATION_UPSERT_RUNTIME_POLICY,
  common.Operation.OPERATION_UPSERT_RULE_OVERLAY,
  common.Operation.OPERATION_DELETE_RULE_OVERLAY,
  common.Operation.OPERATION_CLEAR_DECISION_CACHE,
  common.Operation.OPERATION_RESTORE_DECISION_CACHE,
  common.Operation.OPERATION_CLEAR_RUNTIME_DIAGNOSTICS,
  common.Operation.OPERATION_REPORT_UI_HEARTBEAT,
  common.Operation.OPERATION_REPORT_UI_SESSION_END,
  common.Operation.OPERATION_START_TUNNEL,
  common.Operation.OPERATION_STOP_TUNNEL,
  common.Operation.OPERATION_RECOVER_TUNNEL_SESSION,
  common.Operation.OPERATION_QUERY_HOST_COMMAND,
  common.Operation.OPERATION_GET_HOST_SNAPSHOT,
];

const _androidOptional = <common.Operation>[
  common.Operation.OPERATION_READ_RUNTIME_DNS_EVIDENCE,
  common.Operation.OPERATION_RECOVER_RUNTIME_DNS,
  common.Operation.OPERATION_READ_RUNTIME_ENHANCEMENT_TARGET_CACHE,
  common.Operation.OPERATION_CLEAR_RUNTIME_ENHANCEMENT_TARGET_CACHE,
  common.Operation.OPERATION_RESTORE_RUNTIME_ENHANCEMENT_TARGET_CACHE,
  common.Operation.OPERATION_SET_RUNTIME_TARGET_TRANSFER_PAUSED,
  common.Operation.OPERATION_SET_SELECTOR_GROUP_SELECTION,
  common.Operation.OPERATION_READ_LIVE_SELECTOR_GROUPS,
  common.Operation.OPERATION_READ_ENHANCEMENT_GRANT_CHOICES,
  common.Operation.OPERATION_PREVIEW_ENHANCEMENT_GRANT,
  common.Operation.OPERATION_CONFIRM_ENHANCEMENT_GRANT,
  common.Operation.OPERATION_REVOKE_ENHANCEMENT_GRANT,
  common.Operation.OPERATION_READ_ENHANCEMENT_GRANTS,
  common.Operation.OPERATION_READ_RUNTIME_TARGET_EVIDENCE,
  common.Operation.OPERATION_CLEAR_RUNTIME_TARGET_EVIDENCE,
  common.Operation.OPERATION_READ_RUNTIME_TEMPORARY_TARGET_ROUTE,
  common.Operation.OPERATION_PREVIEW_RUNTIME_TEMPORARY_TARGET_ROUTE,
  common.Operation.OPERATION_APPLY_RUNTIME_TEMPORARY_TARGET_ROUTE,
  common.Operation.OPERATION_REVOKE_RUNTIME_TEMPORARY_TARGET_ROUTE,
  common.Operation.OPERATION_READ_RUNTIME_PERSISTENT_REPAIRS,
  common.Operation.OPERATION_PREVIEW_RUNTIME_PERSISTENT_REPAIR,
  common.Operation.OPERATION_APPLY_RUNTIME_PERSISTENT_REPAIR,
  common.Operation.OPERATION_REVOKE_RUNTIME_PERSISTENT_REPAIR,
  common.Operation.OPERATION_SET_RUNTIME_PERSISTENT_REPAIR_ENABLED,
  common.Operation.OPERATION_READ_PROFILE_REPAIR_INPUTS,
  common.Operation.OPERATION_DELETE_PROFILE_REPAIR_INPUT,
  common.Operation.OPERATION_VERIFY_RUNTIME_TARGET,
  common.Operation.OPERATION_TARGET_OPERATION_INTENT,
  common.Operation.OPERATION_GET_PROFILE_LIFECYCLE,
  common.Operation.OPERATION_GET_PROFILE_REVISION,
  common.Operation.OPERATION_PREVIEW_PROFILE_UPDATE,
  common.Operation.OPERATION_APPLY_PROFILE_UPDATE,
  common.Operation.OPERATION_UPDATE_PROFILE_SUBSCRIPTION,
  common.Operation.OPERATION_GET_APP_VPN_SCOPE,
  common.Operation.OPERATION_UPDATE_APP_VPN_SCOPE,
  common.Operation.OPERATION_LIST_INSTALLED_APPS,
  common.Operation.OPERATION_READ_RULE_DRAFT,
  common.Operation.OPERATION_WRITE_RULE_DRAFT,
  common.Operation.OPERATION_DELETE_RULE_DRAFT,
  common.Operation.OPERATION_FETCH_PROFILE_SUBSCRIPTION,
  common.Operation.OPERATION_PROFILE_SUBSCRIPTION_CHECK_SETTINGS,
  common.Operation.OPERATION_UPDATE_UI_PREFERENCES,
  common.Operation.OPERATION_APPLY_TUNNEL_PREFERENCES,
  common.Operation.OPERATION_LIST_HOST_COMMANDS,
];
