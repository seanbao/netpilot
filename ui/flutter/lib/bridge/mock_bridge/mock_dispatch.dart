part of 'mock_bridge.dart';

Map<String, dynamic> _executeOperation(
  common.Operation operation,
  Map<String, dynamic> request,
) {
  final operationError = _operationErrors[operation];
  if (operationError != null) {
    return {'ok': false, 'error': operationError};
  }
  final requestContent = request['content'] as String? ?? '';
  final savedContent =
      _savedProfiles[_activeProfileID]?['content'] as String? ?? '';
  final content = requestContent.isEmpty ? savedContent : requestContent;

  if (operation == common.Operation.OPERATION_SAVE_PROFILE) {
    final sourceName = (request['source_name'] as String? ?? '').trim();
    final requestedProfileID = request['profile_id'] as String? ?? '';
    if (sourceName.isEmpty) {
      return {'ok': false, 'error': 'source_name is required'};
    }
    if (requestedProfileID != requestedProfileID.trim()) {
      return {'ok': false, 'error': 'profile_id is invalid'};
    }
    final profile = _mockProfile(
      sourceName,
      content.isEmpty ? sampleConfig : content,
    );
    if (requestedProfileID.isNotEmpty &&
        !_savedProfiles.containsKey(requestedProfileID)) {
      return {
        'ok': false,
        'error': 'profile "$requestedProfileID" not found',
      };
    }
    final profileID = requestedProfileID.isEmpty
        ? 'profile_${(++_mockProfileSequence).toRadixString(16).padLeft(32, '0')}'
        : requestedProfileID;
    profile['id'] = profileID;
    final existing = _savedProfiles[profileID];
    final updatedAt = ++_mockUpdatedAt;
    _savedProfiles[profileID] = {
      'profile': profile,
      'content': content.isEmpty ? sampleConfig : content,
      'imported_at': jsonInt(existing?['imported_at']) == 0
          ? updatedAt
          : jsonInt(existing?['imported_at']),
      'updated_at': updatedAt,
    };
    _activeProfileID = profileID;
    return {'ok': true, 'data': profile};
  }

  if (operation == common.Operation.OPERATION_LIST_PROFILES) {
    return {'ok': true, 'data': MockBridge._mockProfileList()};
  }

  if (operation == common.Operation.OPERATION_GET_PROFILE_CONTENT) {
    final profileID = request['profile_id'] as String? ?? '';
    final expectedContentSha256 =
        request['expected_content_sha256'] as String? ?? '';
    final record = _savedProfiles[profileID];
    if (record == null) {
      return {
        'ok': false,
        'error': 'profile "$profileID" not found',
      };
    }
    final profile =
        (record['profile'] as Map?)?.cast<String, dynamic>() ?? const {};
    final content = record['content'] as String? ?? '';
    final contentBytes = utf8.encode(content);
    final contentSha256 = profile['content_sha256'] as String? ?? '';
    if (expectedContentSha256 != contentSha256) {
      return {
        'ok': false,
        'error': 'profile content changed since the metadata snapshot',
      };
    }
    if (contentBytes.length > 1024 * 1024) {
      return {
        'ok': false,
        'error': 'profile content exceeds the readable limit',
      };
    }
    return {
      'ok': true,
      'data': {
        'profile_id': profileID,
        'content_sha256': contentSha256,
        'content_size_bytes': contentBytes.length,
        'content': content,
        'state_version': {
          'lineage': _mockCoreStateLineage,
          'generation': 1,
        },
      },
    };
  }

  if (operation == common.Operation.OPERATION_GET_PROFILE_DETAIL) {
    final profileID = request['profile_id'] as String? ?? '';
    final expectedContentSha256 =
        request['expected_content_sha256'] as String? ?? '';
    final record = _savedProfiles[profileID];
    if (record == null) {
      return {
        'ok': false,
        'error': 'profile "$profileID" not found',
      };
    }
    final profile = (record['profile'] as Map?)?.cast<String, dynamic>();
    if (profile == null || profile['content_sha256'] != expectedContentSha256) {
      return {
        'ok': false,
        'error': 'profile detail changed since the metadata snapshot',
      };
    }
    final minimum =
        (request['minimum_state_version'] as Map?)?.cast<String, dynamic>();
    if (minimum != null &&
        (minimum['lineage'] != _mockCoreStateLineage ||
            jsonInt(minimum['generation']) > 1)) {
      return {
        'ok': false,
        'error': 'profile detail has not reached the minimum state version',
      };
    }
    return {
      'ok': true,
      'data': {
        // Read the independent full record store directly. This must never be
        // reconstructed from the bounded OP105 summary projection.
        'profile': Map<String, dynamic>.from(profile),
        'updated_unix_seconds': jsonInt(record['updated_at']),
        'state_version': {
          'lineage': _mockCoreStateLineage,
          'generation': 1,
        },
      },
    };
  }

  if (operation == common.Operation.OPERATION_ACTIVATE_PROFILE) {
    final profileID = request['profile_id'] as String? ?? '';
    final record = _savedProfiles[profileID];
    if (record == null) {
      return {
        'ok': false,
        'error': 'profile "$profileID" not found',
      };
    }
    _activeProfileID = profileID;
    return {
      'ok': true,
      'data': {...record, 'active': true},
    };
  }

  if (operation == common.Operation.OPERATION_RENAME_PROFILE) {
    final profileID = request['profile_id'] as String? ?? '';
    final sourceName = (request['source_name'] as String? ?? '').trim();
    if (sourceName.isEmpty) {
      return {'ok': false, 'error': 'source_name is required'};
    }
    final record = _savedProfiles[profileID];
    if (record == null) {
      return {
        'ok': false,
        'error': 'profile "$profileID" not found',
      };
    }
    final profile = Map<String, dynamic>.from(
      (record['profile'] as Map).cast<String, dynamic>(),
    );
    profile['source_name'] = sourceName;
    final updated = {
      ...record,
      'profile': profile,
      'updated_at': ++_mockUpdatedAt,
    };
    _savedProfiles[profileID] = updated;
    return {
      'ok': true,
      'data': {
        ...updated,
        'active': _activeProfileID == profileID,
      },
    };
  }

  if (operation == common.Operation.OPERATION_DELETE_PROFILE) {
    final profileID = request['profile_id'] as String? ?? '';
    _savedProfiles.remove(profileID);
    if (_activeProfileID == profileID) {
      final next = MockBridge._latestMockProfileRecord();
      final nextProfile = (next?['profile'] as Map?)?.cast<String, dynamic>();
      _activeProfileID = nextProfile?['id'] as String? ?? '';
    }
    return {'ok': true, 'data': MockBridge._mockProfileList()};
  }

  if (operation ==
      common.Operation.OPERATION_GET_NOTIFICATION_PERMISSION_STATUS) {
    return {
      'ok': true,
      'data': {
        'granted': _notificationPermissionGranted,
        'required': true,
        'requested': false,
      },
    };
  }

  if (operation == common.Operation.OPERATION_LOAD_UI_PREFERENCES) {
    return {'ok': true, 'data': Map<String, dynamic>.from(_uiPreferences)};
  }

  if (operation == common.Operation.OPERATION_UPDATE_UI_PREFERENCES) {
    final language = request['language'] as String? ??
        _uiPreferences['language'] as String? ??
        'zh';
    _uiPreferences = {
      ..._uiPreferences,
      'language': language,
      if (request.containsKey('startup_self_test_disabled'))
        'startup_self_test_disabled': request['startup_self_test_disabled'],
      if (request.containsKey('profile_introduction_sha256'))
        'profile_introduction_sha256': request['profile_introduction_sha256'],
    };
    return {'ok': true, 'data': Map<String, dynamic>.from(_uiPreferences)};
  }

  if (operation == common.Operation.OPERATION_APPLY_TUNNEL_PREFERENCES) {
    final smartRouting = request['smart_routing'] as bool? ?? true;
    _uiPreferences = {..._uiPreferences, 'smart_routing': smartRouting};
    if (_tunnelRunning) {
      MockBridge._appendTunnelEvent(
        const TunnelRuntimeEventView(
          kind: TunnelRuntimeEventKindView.lifecycleChanged,
          observedAt: 400,
          detail: 'reload applied: applyImportedRules',
        ),
      );
      MockBridge._replaceAppliedTunnelArtifact(
        smartRouting: smartRouting,
      );
    }
    return {
      'ok': true,
      'data': {
        'smart_routing': smartRouting,
        'reload_attempted': _tunnelRunning,
        'reload_applied': _tunnelRunning,
        'reload_reason': 'imported rules changed',
      },
    };
  }

  if (_runtimeOperations.contains(operation)) {
    final runtimeConfig = MockBridge._mockRuntimeConfig(operation, request);
    if (operation != common.Operation.OPERATION_GET_RUNTIME_CONFIG &&
        _tunnelRunning) {
      runtimeConfig['reload_attempted'] = true;
      runtimeConfig['reload_applied'] = true;
      final label = _runtimeOperationLabel(operation);
      runtimeConfig['reload_reason'] = label;
      MockBridge._appendTunnelEvent(
        TunnelRuntimeEventView(
          kind: TunnelRuntimeEventKindView.lifecycleChanged,
          observedAt: 400,
          detail: 'reload applied: $label',
        ),
      );
    }
    return {'ok': true, 'data': runtimeConfig};
  }

  if (operation != common.Operation.OPERATION_IMPORT_PROFILE) {
    throw UnsupportedError('mock operation is not implemented: $operation');
  }
  final sourceName = (request['source_name'] as String? ?? '').trim();
  if (sourceName.isEmpty) {
    return {'ok': false, 'error': 'source_name is required'};
  }
  return {
    'ok': true,
    'data': _mockProfile(
      sourceName,
      content.isEmpty ? sampleConfig : content,
    ),
  };
}

const _runtimeOperations = <common.Operation>{
  common.Operation.OPERATION_GET_RUNTIME_CONFIG,
  common.Operation.OPERATION_UPSERT_RUNTIME_POLICY,
  common.Operation.OPERATION_UPSERT_RULE_OVERLAY,
  common.Operation.OPERATION_DELETE_RULE_OVERLAY,
  common.Operation.OPERATION_CLEAR_DECISION_CACHE,
  common.Operation.OPERATION_RESTORE_DECISION_CACHE,
  common.Operation.OPERATION_CLEAR_RUNTIME_DIAGNOSTICS,
};

String _runtimeOperationLabel(common.Operation operation) =>
    switch (operation) {
      common.Operation.OPERATION_GET_RUNTIME_CONFIG => 'runtimeConfig',
      common.Operation.OPERATION_UPSERT_RUNTIME_POLICY => 'upsertRuntimePolicy',
      common.Operation.OPERATION_UPSERT_RULE_OVERLAY => 'upsertRuleOverlay',
      common.Operation.OPERATION_DELETE_RULE_OVERLAY => 'deleteRuleOverlay',
      common.Operation.OPERATION_CLEAR_DECISION_CACHE => 'clearDecisionCache',
      common.Operation.OPERATION_RESTORE_DECISION_CACHE =>
        'restoreDecisionCache',
      common.Operation.OPERATION_CLEAR_RUNTIME_DIAGNOSTICS =>
        'clearRuntimeDiagnostics',
      _ => throw UnsupportedError('not a runtime mock operation: $operation'),
    };
