import copy
import unittest
from android_fixture import build
from verify_android_report import sha256, verify


class AndroidHarnessTest(unittest.TestCase):
    def manifest(self):
        run = 'a' * 16
        return {'schema_version': 2, 'run_id': run, 'proxy_address': '10.101.4.134:34567', 'dns_address': '10.101.4.134:34568',
                'targets': [{'name': name, 'scope': 'business', 'condition': condition,
                             'url': f'https://{name}.business.{run}.targetlab.test:443'}
                            for name, condition in [('alpha', 'direct_only'), ('beta', 'proxy_only'), ('gamma', 'both'), ('delta', 'both')]]}

    def test_manifest_builds_two_independent_concrete_controls(self):
        fixture = build(self.manifest())
        self.assertEqual([{'target_name': 'gamma', 'expected_egress': 'DIRECT'},
                          {'target_name': 'delta', 'expected_egress': 'CONTROLLED_PROXY'}], fixture['rule_controls'])

    def test_loopback_refused_for_real_device_fixture(self):
        value = self.manifest(); value['proxy_address'] = '127.0.0.1:34567'
        with self.assertRaises(AssertionError): build(value)

    def test_partial_control_set_and_calibration_target_are_rejected(self):
        value = self.manifest(); value['targets'].pop()
        with self.assertRaises(AssertionError): build(value)
        value = self.manifest(); value['targets'][0]['url'] = value['targets'][0]['url'].replace('.business.', '.calibration.')
        with self.assertRaises(AssertionError): build(value)

    def evidence(self):
        run, owner, scope = 'a' * 16, 'rm1:' + 'b' * 32 + ':1', 'sha256:' + 'c' * 64
        android = {'passed': True, 'original_configuration_preserved': True, 'original_running_state_restored': True,
                   'temporary_profile_deleted': True, 'g7_complete': False, 'native_fallback_matrix': 'not_run',
                   'twenty_sample_matrix': 'not_run', 'run_id': run, 'owner_epoch': owner,
                   'optimization_scope': 'all_rules', 'initial_native_snapshot': {'catalog_identity_sha256': scope},
                   'configuration_revision': 'sha256:' + 'd' * 64, 'baseline_control_controls': 'not_run', 'rows': []}
        sources, proxies = [], []
        for index, (name, hot) in enumerate([('alpha', False), ('beta', False), ('alpha', True), ('beta', True)]):
            direct = name == 'alpha'; expected = 'DIRECT' if direct else 'CONTROLLED_PROXY'
            adapter = 'DIRECT' if direct else 'TargetLabProxy'
            request_id = f'req-{index:032x}'
            host = f'{name}.business.{run}.targetlab.test'
            payload = f'netpilot-targetlab-v1:{run}:{name}:{request_id}\n' * 64
            response = {'run_id': run, 'request_id': request_id, 'scope': 'business', 'target': name,
                        'egress': expected, 'payload': payload, 'payload_sha256': sha256(payload.encode()),
                        'observed_peer': f'10.101.4.20:{45000 + index}' if direct else f'127.0.0.1:{45000 + index}',
                        'observed_local': '10.101.4.134:443' if direct else '127.0.0.1:443'}
            if not direct:
                response['connection_id'] = f'proxy-{index}'
                proxies.append({'connection_id': response['connection_id'], 'scope': 'business', 'outcome': 'connected',
                                'authority': f'{host}:443', 'outbound_local': response['observed_peer'], 'outbound_remote': response['observed_local']})
            metadata = {'sourcePort': 45000 + index, 'destinationPort': 443, 'host': host, 'routeOwnerEpoch': owner,
                        'routeOriginalAdapter': 'TargetLabProxy', 'routeResolutionMode': 'rule',
                        'routeCatalogIdentitySha256': scope, 'routeTemplateIdentitySha256': scope,
                        'routeRuleSpace': 'main', 'routeRuleIndexKnown': True, 'routeRuleIndex': 0 if direct else 3,
                        'routeResolutionKind': 'concrete_rule' if direct else 'profile_fallback',
                        'routeTargetScopeIdentity': scope, 'routeTargetScopeEpoch': '1', 'routeTargetEpoch': '1' if hot else '0'}
            row = {'request_id': request_id, 'target': name, 'label': 'hot-1' if hot else 'cold', 'expected_egress': expected,
                   'hostname': host, 'port': 443, 'application_local_port': 45000 + index, 'baseline_control': False,
                   'success': True, 'http_status': 200, 'tls_identity_verified': True, 'complete_response_bytes': 123,
                   'response_body_sha256': 'f' * 64, 'server_response': response, 'started_unix_ms': 1000, 'ended_unix_ms': 1010,
                   'native_flow': {'rule': 'Domain' if direct else 'Match', 'rulePayload': host if direct else '', 'id': f'flow-{index}', 'chains': [adapter], 'metadata': metadata},
                   'core_target_evidence': {'configuration_revision': android['configuration_revision'], 'current_network_verified': True,
                       'scope_identity': scope, 'scope_epoch': '1', 'correlated_events': [{'disposition': 'winner', 'dial_outcome': 'returned_connection',
                           'catalog_identity_sha256': scope, 'template_identity_sha256': scope,
                           'rule_space': 'main', 'rule_index_known': True, 'rule_index': 0 if direct else 3, 'native_epoch': '9',
                           'actual_adapter': adapter, 'owner_epoch': owner, 'started_unix_ns': '1000000000', 'producer_target_epoch': '1' if hot else '0'}]}}
            android['rows'].append(row)
            sources.append({'response': response, 'method': 'GET', 'body_sha256': 'f' * 64, 'body_bytes': 123})
        return android, sources, proxies

    def test_server_proxy_and_native_flow_receipts_join(self):
        proof = verify(*self.evidence())
        self.assertEqual(4, len(proof['rows']))
        self.assertFalse(proof['g7_complete'])

    def test_forged_proxy_tuple_and_body_hash_fail(self):
        android, sources, proxies = self.evidence()
        proxies[0]['outbound_local'] = '127.0.0.1:9'
        with self.assertRaises(AssertionError): verify(android, sources, proxies)
        android, sources, proxies = self.evidence()
        sources[0]['body_sha256'] = '0' * 64
        with self.assertRaises(AssertionError): verify(android, sources, proxies)

    def test_wrong_capture_owner_and_no_target_plan_fail(self):
        android, sources, proxies = self.evidence()
        android['rows'][0]['native_flow']['metadata']['routeOwnerEpoch'] = 'other'
        with self.assertRaises(AssertionError): verify(android, sources, proxies)
        android, sources, proxies = self.evidence()
        android['rows'][2]['native_flow']['metadata']['routeTargetEpoch'] = '0'
        with self.assertRaises(AssertionError): verify(android, sources, proxies)


if __name__ == '__main__':
    unittest.main()
