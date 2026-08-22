import copy
import json
from pathlib import Path
import unittest
from scripts.check_bridge_contract import (BridgeContractVerificationError,
    _validate_target_verification_request, _validate_target_verification_pair)


class TargetVerificationContractTest(unittest.TestCase):
    root = Path(__file__).resolve().parents[2] / 'contracts/netpilot/v1/testdata/verify_runtime_target'
    def pair(self, action):
        def read(role):
            return json.loads((self.root / f'{action}.{role}.json').read_text())['execute']['verifyRuntimeTarget']
        return read('request'), read('response')

    def test_all_actions_are_typed_and_context_is_read_only(self):
        for action in ('context', 'begin', 'query', 'cancel'):
            request, response = self.pair(action)
            _validate_target_verification_request(request, self.root)
            _validate_target_verification_pair(request, response, self.root)
        request, response = self.pair('context')
        request['context']['target'] = 'example.com'
        with self.assertRaises(BridgeContractVerificationError):
            _validate_target_verification_request(request, self.root)

    def test_query_cannot_relabel_ticket_or_promote_adapter_to_success(self):
        request, response = self.pair('query')
        for mutate in (lambda x: x['ticket'].update(routeSnapshotGeneration='99'),
                lambda x: x['results'][0]['layers'][0].update(outcome='verified'),
                lambda x: x['results'][0].update(certificateSha256=''),
                lambda x: x.update(nativeCallsPending=True),
                lambda x: x['results'][0].update(readBytes=131073)):
            changed = copy.deepcopy(response); mutate(changed)
            with self.assertRaises(BridgeContractVerificationError):
                _validate_target_verification_pair(request, changed, self.root)

    def test_begin_rejects_credentials_unbounded_paths_and_non_get_contracts(self):
        request, _ = self.pair('begin')
        for change in ({'cookies': 'secret'}, {'candidateTags': ['DIRECT'] * 9}, {'timeoutMs': 15001},
                {'httpContract': {'method':'POST', 'path':'/', 'bodySha256':'a'*64, 'statusCode':200}}):
            changed = copy.deepcopy(request); changed['begin'].update(change)
            with self.assertRaises(BridgeContractVerificationError):
                _validate_target_verification_request(changed, self.root)

    def test_cancel_before_admission_is_terminal_without_inventing_target(self):
        request, response = self.pair('cancel')
        _validate_target_verification_pair(request, response, self.root)
        self.assertNotIn('target', response)
        self.assertNotIn('results', response)

    def test_rule_selection_rejects_mixed_consent_and_expanded_receipts(self):
        request, _ = self.pair('begin')
        request['begin']['useRulePaths'] = True
        request['begin']['candidateTags'] = []
        _validate_target_verification_request(request, self.root)
        mixed = copy.deepcopy(request); mixed['begin']['candidateTags'] = ['DIRECT']
        with self.assertRaises(BridgeContractVerificationError):
            _validate_target_verification_request(mixed, self.root)
        _, response = self.pair('query')
        response['originalAdapter'] = 'DIRECT'
        response['planIdentitySha256'] = 'sha256:' + 'a' * 64
        _validate_target_verification_pair(request, response, self.root)
        response['originalAdapter'] = 'OTHER'
        with self.assertRaises(BridgeContractVerificationError):
            _validate_target_verification_pair(request, response, self.root)

    def scoped(self):
        request, response = self.pair('begin')
        begin = request['begin']
        begin['ticket'].pop('routeSnapshotSha256')
        begin['ticket'].pop('routeSnapshotGeneration')
        begin['candidateTags'] = []
        begin['scopedCaptureReference'] = 'native-prepared:fixture'
        begin['scopedSelectedCandidateReference'] = 'native-branch:selected'
        response['ticket'] = copy.deepcopy(begin['ticket'])
        response['manualScope'] = 'manual_target_observed_native_context'
        return request, response

    def test_scoped_paired_refs_do_not_borrow_legacy_authority(self):
        request, response = self.scoped()
        _validate_target_verification_request(request, self.root)
        _validate_target_verification_pair(request, response, self.root)
        for change in ({'scopedCaptureReference': ''}, {'scopedSelectedCandidateReference': ''},
                       {'candidateTags': ['DIRECT']}, {'useRulePaths': True}, {'fixedDestinationIp': '8.8.8.8'}):
            bad = copy.deepcopy(request); bad['begin'].update(change)
            with self.assertRaises(BridgeContractVerificationError):
                _validate_target_verification_request(bad, self.root)
        bad = copy.deepcopy(request)
        bad['begin']['ticket'].update(routeSnapshotGeneration='1')
        with self.assertRaises(BridgeContractVerificationError):
            _validate_target_verification_request(bad, self.root)
        for action in ('query', 'cancel'):
            _validate_target_verification_request({action: request['begin']['ticket']}, self.root)

    def test_scoped_branch_result_is_not_a_named_adapter_and_requires_actual_chain(self):
        request, response = self.scoped()
        _, reference = self.pair('query')
        row = copy.deepcopy(reference['results'][0])
        row['path'] = 'native-branch:selected'
        row['actualAdapter'] = 'Review'
        row['actualChain'] = ['leaf', 'Review']
        response['results'] = [row]
        response['fixedDestinationIp'] = '8.8.8.8'
        _validate_target_verification_pair(request, response, self.root)
        for change in ({'actualChain': []}, {'actualChain': ['leaf', 'Foreign']}):
            bad = copy.deepcopy(response); bad['results'][0].update(change)
            with self.assertRaises(BridgeContractVerificationError):
                _validate_target_verification_pair(request, bad, self.root)
        bad = copy.deepcopy(response); bad['manualScope'] = 'manual_target_no_app_identity'
        with self.assertRaises(BridgeContractVerificationError):
            _validate_target_verification_pair(request, bad, self.root)

    def test_scoped_pre_admission_rejection_does_not_claim_observed_metadata(self):
        request, response = self.scoped()
        response.update(disposition='rejected', reasonCode='source_revoked', startedUnixNs='0', endedUnixNs='0',
                        results=[], manualScope='manual_target_no_app_identity')
        _validate_target_verification_pair(request, response, self.root)
        bad = copy.deepcopy(response); bad['manualScope'] = 'manual_target_observed_native_context'
        with self.assertRaises(BridgeContractVerificationError):
            _validate_target_verification_pair(request, bad, self.root)
