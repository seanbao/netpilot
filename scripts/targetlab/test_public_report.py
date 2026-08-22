"""Synthetic verifier counterexamples; these are not public-network evidence."""
import hashlib
import json
from pathlib import Path
import subprocess
import sys
import tempfile
import unittest

from verify_public_report import verify


def digest(value):
    return hashlib.sha256(json.dumps(value, sort_keys=True).encode()).hexdigest()


class PublicReportTest(unittest.TestCase):
    def evidence(self):
        sha = lambda n: 'sha256:' + str(n) * 64
        fixture = {'schema_version': 1, 'manifest': {'run_id': 'a' * 16},
                   'proxy_name': 'TargetLabProxy', 'hot_rounds': 2,
                   'public_probe': {'host': 'www.baidu.com', 'address': '183.2.172.177',
                                    'path': '/favicon.ico', 'body_bytes': 16958,
                                    'body_sha256': 'c70088079fe9441a726c66ce0e73ae38315ec80051d3dd542c41b82fa0a1993a'}}
        owner = 'rm1:' + 'b' * 32 + ':1'
        report = {'schema_version': 1, 'run_id': 'a' * 16, 'fixture_sha256': digest(fixture),
                  'passed': True, 'optimization_scope': 'all_rules', 'g7_complete': False,
                  'original_configuration_preserved': True, 'original_running_state_restored': True,
                  'temporary_profile_deleted': True, 'configuration_revision': sha(9), 'owner_epoch': owner,
                  'native_fallback_matrix': 'not_run', 'twenty_sample_matrix': 'not_run',
                  'ipv6_lan': 'not_run', 'udp_quic_device': 'not_run', 'baseline_control_controls': 'not_run',
                  'network_scope': 'single_public_resource; no_source_socket_receipts_or_general_availability_claim',
                  'temporary_profile_id': 'profile-public-test', 'profile_yaml_sha256': 'e' * 64,
                  'policy_sha256': sha(8), 'rows': [],
                  'initial_native_snapshot': {'installed': True, 'enforcement_mode': 'enforce',
                      'default_entry_absent': True, 'default_plan': None, 'owner_epoch': owner,
                      'catalog_identity_sha256': sha(1), 'profile_id': 'profile-public-test',
                      'profile_content_sha256': 'sha256:' + 'e' * 64, 'policy_sha256': sha(8)}}
        for index in range(3):
            start = (index + 1) * 1000
            epoch = 0 if index == 0 else 1
            plan = sha(2) if epoch == 0 else sha(3)
            metadata = {'sourcePort': 40000 + index, 'host': 'www.baidu.com', 'destinationPort': 443,
                        'destinationIP': '183.2.172.177', 'routeTargetDestinationIsFakeIP': True,
                        'routeResolutionKind': 'concrete_rule', 'routeOriginalAdapter': 'TargetLabProxy',
                        'routeResolutionMode': 'rule', 'routeOwnerEpoch': owner,
                        'routeCatalogIdentitySha256': sha(1), 'routeTemplateIdentitySha256': sha(2),
                        'routeRuleIndexKnown': True, 'routeRuleIndex': 0, 'routeRuleSpace': 'main',
                        'routeRuleFingerprint': sha(4), 'routePlanIdentity': plan, 'routePlanGeneration': index + 1,
                        'routeAuthorityEpoch': 4, 'routeAuthorityRuleRevision': sha(5),
                        'routeAuthorityProxyRevision': sha(6), 'routeTargetScopeIdentity': sha(7),
                        'routeTargetScopeEpoch': 1, 'routeTargetEpoch': epoch,
                        'routePlanRecommendedAdapter': 'TargetLabProxy' if index == 0 else 'DIRECT'}
            event = {'attempt_id': f'attempt-{index}', 'stage': 'settled', 'owner_epoch': owner,
                     'catalog_identity_sha256': sha(1), 'template_identity_sha256': sha(2),
                     'rule_space': 'main', 'rule_index': 0, 'rule_index_known': True,
                     'rule_fingerprint': sha(4), 'original_adapter': 'TargetLabProxy',
                     'resolution_kind': 'concrete_rule', 'native_epoch': 4,
                     'rule_revision': sha(5), 'proxy_revision': sha(6), 'plan_identity': plan,
                     'plan_generation': index + 1, 'producer_target_epoch': epoch,
                     'core_target_epoch': 1 if index == 0 else 0,
                     'candidate_adapter': 'DIRECT', 'actual_adapter': 'DIRECT', 'adapter_chain': ['DIRECT'],
                     'started_unix_ns': str(start * 1000000), 'ended_unix_ns': str((start + 10) * 1000000),
                     'disposition': 'winner', 'dial_outcome': 'returned_connection', 'failure_kind': '',
                     'context_state': '', 'connection_close_requested': False}
            events = [event]
            if index == 0:
                events.append(dict(event, attempt_id='original-failed', candidate_adapter='TargetLabProxy',
                                   actual_adapter='', adapter_chain=[], disposition='failed', dial_outcome='failed',
                                   failure_kind='proxy_connect_rejected'))
            report['rows'].append({'request_id': f'req-{index}', 'label': 'cold' if index == 0 else f'hot-{index}',
                'hostname': 'www.baidu.com', 'port': 443, 'target': 'alpha', 'baseline_control': False,
                'protocol': 'tcp', 'expected_egress': 'DIRECT', 'success': True, 'http_status': 200,
                'tls_identity_verified': True, 'tls_identity_status': 'verified',
                'tls_trust': 'platform_default_trust_store_and_https_hostname', 'tls_leaf_sha256': 'f' * 64,
                'http_request_state': 'sent', 'application_tcp_connected': True,
                'application_local_port': 40000 + index, 'started_unix_ms': start,
                'ended_unix_ms': start + 50, 'elapsed_ms': 50,
                'expected_body_sha256': fixture['public_probe']['body_sha256'],
                'expected_body_bytes': 16958, 'complete_response_bytes': 16958,
                'response_body_sha256': fixture['public_probe']['body_sha256'],
                'native_flow': {'id': f'flow-{index}', 'state': 'active',
                    'start': f'1970-01-01T00:00:0{index + 1}.005Z', 'chains': ['DIRECT'],
                    'rule': 'Domain', 'rulePayload': 'www.baidu.com', 'metadata': metadata},
                'core_target_evidence': {'current_network_verified': True, 'configuration_revision': sha(9),
                    'scope_identity': sha(7), 'scope_epoch': '1', 'raw_event_retention_saturated': False,
                    'history_trimmed': False, 'correlated_events': events}})
        return report, fixture

    def check(self, report, fixture):
        return verify(report, fixture, fixture_sha256=digest(fixture))

    def reject(self, report, fixture):
        with self.assertRaises((AssertionError, ValueError)):
            self.check(report, fixture)

    def test_complete_cold_recovery_and_two_independent_hot_requests(self):
        result = self.check(*self.evidence())
        self.assertEqual('verified_single_public_resource_recovery', result['status'])
        self.assertEqual([1, 0, 0], [r['original_failed_attempts'] for r in result['rows']])
        self.assertFalse(result['g7_complete'])
        self.assertIn('not HTTP request IDs', result['attempt_identity_limit'])
        self.assertNotIn('Wi-Fi', result['scope'])

    def test_counterfactual_failure_from_other_authority_or_time_is_rejected(self):
        mutations = {'owner_epoch': 'another-owner', 'catalog_identity_sha256': 'sha256:' + '0' * 64,
                     'template_identity_sha256': 'sha256:' + '0' * 64, 'rule_index': 1,
                     'rule_index_known': False, 'rule_space': 'other', 'native_epoch': 0,
                     'rule_revision': 'other', 'proxy_revision': 'other', 'rule_fingerprint': 'other',
                     'plan_identity': 'other', 'plan_generation': 40, 'producer_target_epoch': 1,
                     'original_adapter': 'DIRECT', 'resolution_kind': 'profile_fallback',
                     'started_unix_ns': '1', 'ended_unix_ns': '9000000000'}
        for key, value in mutations.items():
            with self.subTest(field=key):
                report, fixture = self.evidence()
                report['rows'][0]['core_target_evidence']['correlated_events'][1][key] = value
                self.reject(report, fixture)

    def test_no_original_failure_or_warm_cold_sample_cannot_prove_recovery(self):
        report, fixture = self.evidence()
        report['rows'][0]['core_target_evidence']['correlated_events'].pop()
        self.reject(report, fixture)
        report, fixture = self.evidence()
        row = report['rows'][0]
        row['native_flow']['metadata']['routeTargetEpoch'] = 1
        for event in row['core_target_evidence']['correlated_events']:
            event['producer_target_epoch'] = 1
        self.reject(report, fixture)

    def test_cold_recovery_requires_settled_proxy_rejection_without_cancellation(self):
        for field, value in [('failure_kind', 'unknown'), ('failure_kind', 'deadline'),
                             ('stage', 'completed'), ('disposition', 'cancelled'),
                             ('context_state', 'deadline'), ('connection_close_requested', True)]:
            with self.subTest(field=field, value=value):
                report, fixture = self.evidence()
                report['rows'][0]['core_target_evidence']['correlated_events'][1][field] = value
                self.reject(report, fixture)

    def test_cold_admission_epoch_is_distinct_from_hot_producer_epoch(self):
        report, fixture = self.evidence()
        cold = report['rows'][0]['core_target_evidence']['correlated_events']
        hot = report['rows'][1]['core_target_evidence']['correlated_events']
        self.assertTrue(all(e['producer_target_epoch'] == 0 and e['core_target_epoch'] == 1 for e in cold))
        self.assertTrue(all(e['producer_target_epoch'] == 1 and e['core_target_epoch'] == 0 for e in hot))
        self.check(report, fixture)

    def test_cold_winner_and_failed_original_both_require_core_cold_admission(self):
        for event_index in (0, 1):
            for field, value in [('core_target_epoch', 0), ('core_target_epoch', -1),
                                 ('producer_target_epoch', 1)]:
                with self.subTest(event=event_index, field=field, value=value):
                    report, fixture = self.evidence()
                    report['rows'][0]['core_target_evidence']['correlated_events'][event_index][field] = value
                    self.reject(report, fixture)

    def test_hot_reuses_native_producer_epoch_without_a_cold_admission_ticket(self):
        for field, value in [('producer_target_epoch', 0), ('producer_target_epoch', 2),
                             ('core_target_epoch', 1), ('core_target_epoch', -1)]:
            with self.subTest(field=field, value=value):
                report, fixture = self.evidence()
                report['rows'][1]['core_target_evidence']['correlated_events'][0][field] = value
                self.reject(report, fixture)
        # Matching a forged native epoch must not turn a cold ticket into hot evidence.
        report, fixture = self.evidence()
        report['rows'][1]['native_flow']['metadata']['routeTargetEpoch'] = 0
        event = report['rows'][1]['core_target_evidence']['correlated_events'][0]
        event['producer_target_epoch'], event['core_target_epoch'] = 0, 1
        self.reject(report, fixture)
        report, fixture = self.evidence()
        report['rows'][1]['native_flow']['metadata']['routeTargetEpoch'] = 2
        self.reject(report, fixture)

    def test_hot_native_and_core_scope_must_agree(self):
        for field, value in [('scope_identity', 'another-network'), ('scope_epoch', 2),
                             ('configuration_revision', 'another-config'), ('current_network_verified', False)]:
            report, fixture = self.evidence()
            report['rows'][1]['core_target_evidence'][field] = value
            self.reject(report, fixture)

    def test_failed_or_trimmed_hot_evidence_cannot_prove_reuse(self):
        for field in ('raw_event_retention_saturated', 'history_trimmed'):
            report, fixture = self.evidence()
            report['rows'][2]['core_target_evidence'][field] = True
            self.reject(report, fixture)
        report, fixture = self.evidence()
        events = report['rows'][2]['core_target_evidence']['correlated_events']
        events.append(dict(events[0], attempt_id='hot-original-failed', candidate_adapter='TargetLabProxy',
                           actual_adapter='', disposition='failed', dial_outcome='failed'))
        self.reject(report, fixture)
        report, fixture = self.evidence()
        report['rows'][2]['native_flow']['metadata']['routePlanRecommendedAdapter'] = 'TargetLabProxy'
        self.reject(report, fixture)

    def test_private_fake_ip_and_cgn_addresses_cannot_be_public_evidence(self):
        for ip in ('127.0.0.1', '10.101.4.134', '192.168.0.1', '198.18.0.2', '100.64.0.1', '203.0.113.1', '224.1.2.3'):
            with self.subTest(ip=ip):
                report, fixture = self.evidence()
                fixture['public_probe']['address'] = ip
                report['fixture_sha256'] = digest(fixture)
                for row in report['rows']:
                    row['native_flow']['metadata']['destinationIP'] = ip
                self.reject(report, fixture)
        report, fixture = self.evidence()
        report['rows'][0]['native_flow']['metadata']['destinationIP'] = '10.101.4.134'
        self.reject(report, fixture)  # original fake-IP marker remains true in this fixture.

    def test_http_body_tls_and_application_socket_proof_are_required(self):
        for field, value in [('complete_response_bytes', 16957), ('response_body_sha256', '0' * 64),
                             ('tls_identity_verified', False), ('tls_trust', 'fixture_private_ca'),
                             ('http_status', 302), ('http_request_state', 'not_started'),
                             ('application_local_port', 39999)]:
            with self.subTest(field=field):
                report, fixture = self.evidence()
                report['rows'][0][field] = value
                self.reject(report, fixture)

    def test_actual_domain_rule_cannot_be_replaced_with_match_or_direct_baseline(self):
        for key, value in [('routeResolutionKind', 'profile_fallback'), ('routeOriginalAdapter', 'DIRECT'),
                           ('routeRuleIndexKnown', False), ('routeRuleIndex', 1), ('routeOwnerEpoch', 'another')]:
            report, fixture = self.evidence()
            report['rows'][0]['native_flow']['metadata'][key] = value
            self.reject(report, fixture)

    def test_replayed_flows_attempts_labels_or_fixture_identity_are_rejected(self):
        report, fixture = self.evidence()
        report['rows'][2]['native_flow']['id'] = report['rows'][1]['native_flow']['id']
        self.reject(report, fixture)
        report, fixture = self.evidence()
        report['rows'][2]['core_target_evidence']['correlated_events'][0]['attempt_id'] = 'attempt-1'
        self.reject(report, fixture)
        report, fixture = self.evidence()
        report['rows'][2]['label'] = 'hot-1'
        self.reject(report, fixture)
        for key in ('fixture_sha256', 'run_id'):
            report, fixture = self.evidence()
            report[key] = '0' * (64 if key == 'fixture_sha256' else 16)
            self.reject(report, fixture)

    def test_initial_snapshot_is_installed_for_exact_profile_owner_and_policy(self):
        for field, value in [('installed', False), ('enforcement_mode', 'observe'),
                             ('profile_id', 'unrelated-profile'), ('policy_sha256', 'other-policy'),
                             ('owner_epoch', 'other-owner'), ('default_entry_absent', False)]:
            report, fixture = self.evidence()
            report['initial_native_snapshot'][field] = value
            self.reject(report, fixture)

    def test_cleanup_and_unrun_matrices_cannot_be_claimed_complete(self):
        for field in ('original_configuration_preserved', 'original_running_state_restored', 'temporary_profile_deleted'):
            report, fixture = self.evidence()
            report[field] = False
            self.reject(report, fixture)
        for field in ('native_fallback_matrix', 'twenty_sample_matrix', 'ipv6_lan', 'udp_quic_device'):
            report, fixture = self.evidence()
            report[field] = 'passed'
            self.reject(report, fixture)
        report, fixture = self.evidence()
        report['g7_complete'] = True
        self.reject(report, fixture)

    def test_cli_binds_exact_fixture_bytes_and_refuses_optimized_python(self):
        with tempfile.TemporaryDirectory() as directory:
            path = Path(directory)
            report, fixture = self.evidence()
            fixture_bytes = json.dumps(fixture, indent=2).encode()
            report['fixture_sha256'] = hashlib.sha256(fixture_bytes).hexdigest()
            (path / 'fixture.json').write_bytes(fixture_bytes)
            (path / 'report.json').write_text(json.dumps(report))
            command = [sys.executable, str(Path(__file__).with_name('verify_public_report.py')),
                       '--report', str(path / 'report.json'), '--fixture', str(path / 'fixture.json'),
                       '--out', str(path / 'proof.json')]
            result = subprocess.run(command, capture_output=True)
            self.assertEqual(0, result.returncode, result.stderr.decode())
            proof = json.loads((path / 'proof.json').read_text())
            self.assertEqual(report['fixture_sha256'], proof['inputs_sha256'][str(path / 'fixture.json')])
            (path / 'proof.json').unlink()
            # A semantically identical but different fixture file is not the instrumented input.
            (path / 'fixture.json').write_bytes(fixture_bytes + b'\n')
            self.assertNotEqual(0, subprocess.run(command, capture_output=True).returncode)
            self.assertFalse((path / 'proof.json').exists())
            self.assertNotEqual(0, subprocess.run([command[0], '-O', *command[1:]], capture_output=True).returncode)
            self.assertFalse((path / 'proof.json').exists())


if __name__ == '__main__':
    unittest.main()
