import copy
import json
import hashlib
from pathlib import Path
import unittest
from scripts.check_bridge_contract import (BridgeContractVerificationError,
    _validate_target_intent_request, _validate_target_intent_pair)


class TargetIntentContractTest(unittest.TestCase):
    root = Path(__file__).resolve().parents[2] / 'contracts/netpilot/v1/testdata/target_operation_intent'

    def pair(self, action):
        def read(role):
            return json.loads((self.root / f'{action}.{role}.json').read_text())['execute']['targetOperationIntent']
        return read('request'), read('response')

    def test_every_action_preserves_typed_cas_and_command(self):
        for action in ('read', 'create-clear', 'create-verification', 'delete'):
            request, response = self.pair(action)
            _validate_target_intent_request(request, self.root)
            _validate_target_intent_pair(request, response, self.root)

    def test_real_scoped_pending_intents_preserve_original_command_without_current_authority(self):
        # Real historical Core/journal output, used only as frozen Host display.
        resource = Path(__file__).resolve().parents[2] / 'ui/flutter/android/app/src/test/resources/scoped_temporary_target_core'
        selected = json.loads((resource / 'selected-preview.response.json').read_text())['execute']['previewRuntimeTemporaryTargetRoute']['scoped']
        stored = json.loads((resource / 'saved-native-unavailable.response.json').read_text())['execute']['readRuntimeTemporaryTargetRoute']['records'][0]['scoped']['source']
        for label, action, operation, display in (
            ('apply', 'temporaryRouteApply', 'applyRuntimeTemporaryTargetRoute', selected),
            ('offline-revoke', 'temporaryRouteRevoke', 'revokeRuntimeTemporaryTargetRoute', stored),
        ):
            original = json.loads((resource / f'{label}.request.json').read_text())
            ref = original['mutationRef']
            pending = {'command': original['execute'][operation], 'mutationRef': ref, 'reviewedScopedContext': display}
            if action == 'temporaryRouteApply':
                pending['reviewedDurationSeconds'] = 900
            request = {'create': {'expectedRevision': 'pti1_empty', 'intent': {
                'intentId': 'toi1_' + 'a' * 32, 'createdUnixMs': ref['createdUnixMs'],
                'profileDisplayName': 'Scoped historical display', action: pending}}}
            _validate_target_intent_request(request, resource)
            if action == 'temporaryRouteApply':
                compact = copy.deepcopy(request)
                compact_display = compact['create']['intent'][action]['reviewedScopedContext']
                compact_display['candidates'] = [compact_display['selectedCandidate']]
                _validate_target_intent_request(compact, resource)
                self.assertEqual(display['originalCandidateReference'], compact_display['originalCandidateReference'])
                self.assertEqual(display['observationValidUntilUnixMs'], compact_display['observationValidUntilUnixMs'])
            for change in (
                lambda p: p.update(reviewedPath={'type': 'PATH_TYPE_DIRECT'}),
                lambda p: p['command'].update(profileId='another-profile'),
                lambda p: p['mutationRef'].update(operation='OPERATION_CLEAR_RUNTIME_DIAGNOSTICS'),
                lambda p: p['reviewedScopedContext']['grant'].update(profileId='another-profile'),
                lambda p: p['reviewedScopedContext'].pop('selectedCandidate'),
            ):
                bad = copy.deepcopy(request)
                change(bad['create']['intent'][action])
                with self.assertRaises(BridgeContractVerificationError):
                    _validate_target_intent_request(bad, resource)
            # Revoke keeps the actual narrowed record source; it does not add
            # an original branch or use its expired timestamp to issue a lease.
            if action == 'temporaryRouteRevoke':
                self.assertEqual(1, len(display['candidates']))

    def test_clear_intent_binds_original_fingerprint_not_current_scope(self):
        request, _ = self.pair('create-clear')
        for mutate in (
            lambda x: x['create']['intent']['clear']['command'].update(expectedTargetEpoch='99'),
            lambda x: x['create']['intent']['clear']['mutationRef'].update(operation='OPERATION_CLEAR_RUNTIME_DIAGNOSTICS'),
            lambda x: x['create']['intent'].update(createdUnixMs='1'),
            lambda x: x['create']['intent'].update(verification={}),
            lambda x: x['create'].update(expectedRevision=''),
        ):
            changed = copy.deepcopy(request); mutate(changed)
            with self.assertRaises(BridgeContractVerificationError):
                _validate_target_intent_request(changed, self.root)

    def test_empty_read_is_not_missing_or_corrupt_snapshot(self):
        request, response = self.pair('read')
        for wrong in ({}, {'snapshot': {}}, {'snapshot': {'revision': ''}}, {'snapshot': {'revision': 'pti1_empty', 'intent': {}}}):
            with self.assertRaises(BridgeContractVerificationError):
                _validate_target_intent_pair(request, wrong, self.root)
        with self.assertRaises(BridgeContractVerificationError):
            _validate_target_intent_request({'read': False}, self.root)

    def test_create_response_cannot_relabel_or_omit_saved_command(self):
        request, response = self.pair('create-clear')
        for mutate in (lambda x: x['snapshot'].pop('intent'),
                       lambda x: x['snapshot'].update(revision='pti1_empty'),
                       lambda x: x['snapshot']['intent'].update(profileDisplayName='another')):
            changed = copy.deepcopy(response); mutate(changed)
            with self.assertRaises(BridgeContractVerificationError):
                _validate_target_intent_pair(request, changed, self.root)

    def test_delete_requires_exact_revision_identity_and_digest(self):
        request, response = self.pair('delete')
        for field in ('expectedRevision', 'expectedIntentId', 'expectedIntentSha256'):
            changed = copy.deepcopy(request); changed['delete'].pop(field)
            with self.assertRaises(BridgeContractVerificationError):
                _validate_target_intent_request(changed, self.root)
        response['snapshot']['revision'] = request['delete']['expectedRevision']
        with self.assertRaises(BridgeContractVerificationError):
            _validate_target_intent_pair(request, response, self.root)

    def test_cache_pending_intents_bind_original_scope_cas_snapshot_and_ref(self):
        base, _ = self.pair('create-clear')
        for action, operation, command in (
            ('enhancementCacheClear', 'OPERATION_CLEAR_RUNTIME_ENHANCEMENT_TARGET_CACHE', {
                'profileId': 'profile-one', 'expectedCacheRevision': 'sha256:' + 'a' * 64,
                'target': {'kind': 'domain', 'value': 'example.com', 'port': 443, 'protocol': 'tcp', 'family': 'any'}}),
            ('enhancementCacheRestore', 'OPERATION_RESTORE_RUNTIME_ENHANCEMENT_TARGET_CACHE', {
                'profileId': 'profile-one', 'expectedCacheRevision': 'sha256:' + 'a' * 64, 'snapshotId': 'sha256:' + 'b' * 64}),
        ):
            request = copy.deepcopy(base)
            intent = request['create']['intent']
            ref = intent.pop('clear')['mutationRef']
            canonical = {'profile_id': command['profileId'], 'expected_cache_revision': command['expectedCacheRevision']}
            canonical.update({'target': command['target']} if action.endswith('Clear') else {'snapshot_id': command['snapshotId']})
            ref['operation'] = operation
            ref['payloadFingerprint'] = 'sha256:' + hashlib.sha256(json.dumps(canonical, sort_keys=True, separators=(',', ':')).encode()).hexdigest()
            intent[action] = {'command': command, 'mutationRef': ref}
            _validate_target_intent_request(request, self.root)
            for field, new in (('expectedCacheRevision', 'sha256:' + 'c' * 64), ('profileId', 'another-profile')):
                changed = copy.deepcopy(request)
                changed['create']['intent'][action]['command'][field] = new
                with self.assertRaises(BridgeContractVerificationError):
                    _validate_target_intent_request(changed, self.root)

    def test_grant_confirmation_metadata_is_frozen_and_never_new_permissions(self):
        root = self.root.parent / 'current-enhancement'
        command_envelope = json.loads((root / '159-confirm-enhancement-grant.request.json').read_text())
        review_envelope = json.loads((root / '158-preview-enhancement-grant.response.json').read_text())
        command = command_envelope['execute']['confirmEnhancementGrant']
        ref = command_envelope['mutationRef']
        review = review_envelope['execute']['previewEnhancementGrant']['review']
        review.update(profileId=command['profileId'], reviewId=command['reviewId'], reviewSha256=command['reviewSha256'],
                      slotRevision=command['expectedSlotRevision'], collectionRevision=command['expectedCollectionRevision'])
        request, _ = self.pair('create-clear')
        intent = request['create']['intent']
        intent.pop('clear')
        intent['createdUnixMs'] = ref['createdUnixMs']
        intent['enhancementGrantConfirm'] = {'command': command, 'mutationRef': ref, 'reviewed': review}
        _validate_target_intent_request(request, self.root)
        for change in (
            lambda x: x['create']['intent']['enhancementGrantConfirm']['reviewed'].update(slotRevision='sha256:'+'0123456789abcdef'*4),
            lambda x: x['create']['intent']['enhancementGrantConfirm']['reviewed'].update(nativeHandle={}),
            lambda x: x['create']['intent']['enhancementGrantConfirm']['mutationRef'].update(operation='OPERATION_REVOKE_ENHANCEMENT_GRANT'),
            lambda x: x['create']['intent']['enhancementGrantConfirm']['reviewed']['permissions'].pop('hedge'),
        ):
            bad = copy.deepcopy(request); change(bad)
            with self.assertRaises(BridgeContractVerificationError):
                _validate_target_intent_request(bad, self.root)
        # Expired review remains historical pending metadata. It can be queried,
        # not used to generate a fresh Preview or Confirm.
        review['validUntilUnixMs'] = '1'
        _validate_target_intent_request(request, self.root)
