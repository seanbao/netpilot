import copy
import json
from pathlib import Path
import unittest

from scripts.check_bridge_contract import (
    BridgeContractVerificationError,
    _validate_dns_request,
    _validate_dns_pair,
)


class DNSEvidenceContractTest(unittest.TestCase):
    root = Path(__file__).resolve().parents[2] / 'contracts/netpilot/v1/testdata'

    def pair(self, folder, name, operation):
        path = self.root / folder
        request = json.loads((path / f'{name}.request.json').read_text())['execute'][operation]
        response = json.loads((path / f'{name}.response.json').read_text())['execute'][operation]
        return request, response, path

    def test_report_accepts_exact_fixture_and_rejects_relabeling_and_missing_receipts(self):
        op = 'reportRuntimeDnsEvidence'
        request, response, path = self.pair('report_runtime_dns_evidence', 'minimal', op)
        _validate_dns_request(op, request, path)
        _validate_dns_pair(op, request, response, path)
        for field in ('reportScope', 'provenance', 'bufferSnapshot', 'evidenceBatchId', 'receipts'):
            wrong = copy.deepcopy(response)
            wrong.pop(field)
            with self.subTest(field=field), self.assertRaises(BridgeContractVerificationError):
                _validate_dns_pair(op, request, wrong, path)
        wrong = copy.deepcopy(request)
        wrong['reportScope']['currentCaptureSource']['networkContextId'] = 'dns-network-v1:7:4'
        with self.assertRaisesRegex(BridgeContractVerificationError, 'relabeled'):
            _validate_dns_request(op, wrong, path)

    def test_loss_only_requires_an_empty_native_batch_and_never_becomes_failure(self):
        op = 'reportRuntimeDnsEvidence'
        request, response, path = self.pair('report_runtime_dns_evidence', 'loss', op)
        _validate_dns_request(op, request, path)
        _validate_dns_pair(op, request, response, path)
        wrong = copy.deepcopy(response)
        wrong['rejectedCount'] = 2
        with self.assertRaisesRegex(BridgeContractVerificationError, 'counts'):
            _validate_dns_pair(op, request, wrong, path)
        for field, value in [('retained', 1), ('pendingBatch', True), ('batchToken', 'unacknowledged')]:
            wrong = copy.deepcopy(request)
            wrong['bufferSnapshot'][field] = value
            with self.subTest(field=field), self.assertRaises(BridgeContractVerificationError):
                _validate_dns_request(op, wrong, path)

    def test_page_must_state_historical_scope_and_exact_completion(self):
        op = 'readRuntimeDnsEvidence'
        request, response, path = self.pair('read_runtime_dns_evidence', 'first', op)
        _validate_dns_request(op, request, path)
        _validate_dns_pair(op, request, response, path)
        for field, value in [('historicalScopeOnly', False), ('complete', True), ('totalRetainedRecords', 257)]:
            wrong = copy.deepcopy(response)
            wrong[field] = value
            with self.subTest(field=field), self.assertRaises(BridgeContractVerificationError):
                _validate_dns_pair(op, request, wrong, path)
        wrong = copy.deepcopy(request)
        wrong['firstPage']['pageSize'] = 9
        with self.assertRaises(BridgeContractVerificationError):
            _validate_dns_request(op, wrong, path)

    def test_recovery_cannot_change_ticket_or_claim_cache_from_unknown_result(self):
        op = 'recoverRuntimeDns'
        request, response, path = self.pair('recover_runtime_dns', 'query', op)
        _validate_dns_request(op, request, path)
        _validate_dns_pair(op, request, response, path)
        wrong = copy.deepcopy(response)
        wrong['ticket']['recoveryId'] = 'other:1'
        with self.assertRaises(BridgeContractVerificationError):
            _validate_dns_pair(op, request, wrong, path)
        wrong = copy.deepcopy(response)
        wrong['disposition'] = 'unknown'
        wrong['cacheApplied'] = True
        with self.assertRaises(BridgeContractVerificationError):
            _validate_dns_pair(op, request, wrong, path)
