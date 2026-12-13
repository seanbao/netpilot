"""Synthetic verifier tests only; fixtures here are never device acceptance evidence."""
import base64
import copy
from pathlib import Path
import subprocess
import unittest

from scripts.targetlab import verify_download_report as AUDIT

ROOT = Path(__file__).resolve().parents[2]


class DownloadReceiptsTest(unittest.TestCase):
    def evidence(self):
        run = 'a' * 16
        content_sha = 'b' * 64
        policy_sha = 'sha256:' + 'c' * 64
        policy = ('profile_id: "profile-test"\nmode: ROUTING_POLICY_MODE_BUILT_IN\n'
                  'built_in { id: "smart-balanced-v1" version: 2 }\n'
                  'runtime_policy { enabled: true }\ndynamic_rules_enabled: true\n'
                  f'policy_sha256: "{policy_sha}"\nresolved_profile_content_sha256: "sha256:{content_sha}"\n')
        raw = subprocess.run(['protoc', '--encode=netpilot.v1.RoutingPolicyBundle',
                              f'--descriptor_set_in={ROOT / "contracts/netpilot/v1/schema.pb"}'],
                             input=policy.encode(), capture_output=True, check=True, timeout=10).stdout
        fixture = {'hot_rounds': 1, 'request_timeout_ms': 15000, 'manifest': {'run_id': run, 'download_targets': []}}
        report = {'run_id': run, 'engine_condition': 'netpilot_builtin_default_download_controls',
                  'passed': True, 'g7_complete': False, 'native_fallback_matrix': 'not_run', 'twenty_sample_matrix': 'not_run',
                  'original_configuration_preserved': True, 'original_running_state_restored': True, 'temporary_profile_deleted': True,
                  'initial_builtin_policy_id': 'smart-balanced-v1', 'initial_builtin_policy_version': 2,
                  'initial_routing_policy_protobuf_base64': base64.b64encode(raw).decode(),
                  'temporary_profile_id': 'profile-test', 'saved_routing_policy_sha256': policy_sha,
                  'profile_yaml_sha256': content_sha, 'configuration_revision': 'config-1', 'applied_artifact_sha256': 'd' * 64,
                  'session_generation': 1, 'session_revision': 1, 'owner_epoch': 'owner-1', 'underlay_network_handle': 100,
                  'initial_native_snapshot': {'installed': True, 'owner_epoch': 'owner-1',
                                              'catalog_identity_sha256': 'sha256:' + 'e' * 64},
                  'download_route_source': {'native_epoch': 9, 'rule_revision': 'sha256:' + 'a' * 64,
                                            'proxy_revision': 'sha256:' + 'b' * 64,
                                            'loaded_artifact_sha256': 'sha256:' + 'd' * 64}, 'rows': []}
        bodies = {}
        for name in ['download', 'download-control']:
            seed = f'netpilot-controlled-download-v1:{run}:{name}\n'.encode()
            size = 1024 * 1024
            body = (seed * ((size + len(seed) - 1) // len(seed)))[:size]
            bodies[name] = body
            fixture['manifest']['download_targets'].append({'name': name, 'scope': 'business',
                'condition': 'proxy_stalls_body' if name == 'download' else 'both',
                'url': f'https://{name}.business.{run}.targetlab.test:443', 'body_bytes': size,
                'body_sha256': AUDIT.sha(body), 'stall_after_bytes': 65536 if name == 'download' else 0})
        sources, proxies = [], []
        for index, (name, label) in enumerate([('download-control', 'before-partial'), ('download', 'partial-1'), ('download-control', 'after-partial-1')]):
            body = bodies[name]
            partial = name == 'download'
            actual = body[:65536] if partial else body
            host = f'{name}.business.{run}.targetlab.test'
            request_id, connection_id = f'req-{index:032x}', f'proxy-{index}'
            flow = {'id': f'flow-{index}', 'chains': ['TargetLabProxy'], 'rule': 'Domain', 'rulePayload': host,
                    'metadata': {'type': 'Tun', 'network': 'tcp', 'host': host, 'sourcePort': 41000 + index, 'destinationPort': 443,
                                 'routeAuthorityEpoch': 9, 'routeAuthorityRuleRevision': 'sha256:' + 'a' * 64,
                                 'routeAuthorityProxyRevision': 'sha256:' + 'b' * 64, 'routeOriginalAdapter': 'TargetLabProxy',
                                 'routeResolutionMode': 'rule', 'routeResolutionKind': 'concrete_rule', 'routeRuleIndexKnown': True, 'routeRuleSpace': 'main'}}
            row = {'request_id': request_id, 'target': name, 'label': label, 'hostname': host, 'port': 443,
                   'tls_identity_verified': True, 'configured_sni': host, 'endpoint_identification_algorithm': 'HTTPS',
                   'observed_http_status': 200, 'http_request_state': 'sent', 'elapsed_ms': 3100 if partial else 100,
                   'routing_policy_sha256': policy_sha, 'configuration_revision': 'config-1', 'applied_artifact_sha256': 'd' * 64,
                   'session_generation': 1, 'session_revision': 1, 'expected_egress': 'CONTROLLED_PROXY',
                   'dns_network_selection': 'current_application_vpn', 'dns_network_is_vpn': True,
                   'process_network_bound': False, 'dns_response_code': 0, 'dns_network_handle': 101,
                   'dns_addresses': ['198.18.0.2'], 'resolved_address': '198.18.0.2',
                   'native_flow': flow, 'application_local_port': 41000 + index, 'expected_body_bytes': len(body),
                   'expected_body_sha256': AUDIT.sha(body), 'observed_body_bytes': len(actual), 'observed_body_sha256': AUDIT.sha(actual),
                   'success': not partial}
            if partial:
                row['failure_phase'] = 'complete_http_body'
            else:
                row.update(response_eof=True, complete_response_bytes=len(body), response_body_sha256=AUDIT.sha(body))
            report['rows'].append(row)
            sources.append({'run_id': run, 'scope': 'business', 'request_id': request_id, 'target': name,
                'authority': f'{host}:443', 'method': 'GET', 'egress': 'CONTROLLED_PROXY', 'connection_id': connection_id,
                'observed_peer': f'10.0.0.2:{42000 + index}', 'observed_local': '10.0.0.2:443',
                'declared_body_bytes': len(body), 'declared_body_sha256': AUDIT.sha(body),
                'written_body_bytes': len(actual), 'written_body_sha256': AUDIT.sha(actual),
                'outcome': 'controlled_stall_deadline' if partial else 'complete_body_written'})
            proxies.append({'connection_id': connection_id, 'scope': 'business', 'outcome': 'connected',
                            'authority': f'{host}:443', 'outbound_local': f'10.0.0.2:{42000 + index}', 'outbound_remote': '10.0.0.2:443'})
        return fixture, report, sources, proxies

    def test_complete_and_partial_socket_joins_have_no_speed_acceptance(self):
        result = AUDIT.verify(*self.evidence())
        self.assertEqual(3, len(result['rows']))
        self.assertFalse(result['speed_improvement_accepted'])
        self.assertFalse(result['e4e_accepted'])

    def test_only_unconnected_rejections_can_repeat_without_connection_ids(self):
        fixture, report, sources, proxies = self.evidence()
        rejected = dict(connection_id='', scope='unattributed', outcome='denied_before_connect',
                        http_status=403, upstream_connect_state='not_started',
                        rejection_reason='unknown_authority', authority_sha256='a' * 64)
        result = AUDIT.verify(fixture, report, sources, proxies + [rejected, rejected])
        self.assertEqual(3, len(result['rows']))
        for invalid in (proxies[0], dict(rejected, scope='business'), dict(rejected, outcome='connected'),
                        dict(rejected, outbound_remote='10.0.0.2:443'), dict(rejected, upstream_connect_state='started')):
            with self.assertRaises(AssertionError):
                AUDIT.verify(fixture, report, sources, proxies + [invalid])

    def test_truncated_duplicate_unaccounted_and_cross_target_source_data_fail(self):
        baseline = self.evidence()
        mutations = [
            lambda f, a, s, p: s[0].update(written_body_bytes=65536),
            lambda f, a, s, p: s.append(copy.deepcopy(s[0])),
            lambda f, a, s, p: s.append(dict(s[0], request_id='req-unaccounted')),
            lambda f, a, s, p: s[0].update(target='download'),
            lambda f, a, s, p: a['rows'][1].update(success=True, complete_response_bytes=65536),
            lambda f, a, s, p: p[0].update(outbound_local='10.0.0.2:9'),
            lambda f, a, s, p: a['initial_native_snapshot'].update(owner_epoch='other'),
            lambda f, a, s, p: a['download_route_source'].update(loaded_artifact_sha256='sha256:' + '0' * 64),
            lambda f, a, s, p: a['rows'][0]['native_flow']['metadata'].update(routeAuthorityEpoch=10),
            lambda f, a, s, p: a['rows'][1]['native_flow']['metadata'].update(routeAuthorityRuleRevision='sha256:' + '0' * 64),
            lambda f, a, s, p: a['rows'][2]['native_flow']['metadata'].update(routeAuthorityProxyRevision='sha256:' + '0' * 64),
            lambda f, a, s, p: a['rows'][0]['native_flow']['metadata'].update(routeOwnerEpoch=a['owner_epoch']),
            lambda f, a, s, p: a['rows'][0]['native_flow']['metadata'].update(routeCatalogIdentitySha256=a['initial_native_snapshot']['catalog_identity_sha256']),
            lambda f, a, s, p: a['rows'][1]['native_flow']['metadata'].update(routePlanApplied=True),
            lambda f, a, s, p: a['rows'][1]['native_flow']['metadata'].update(routeTargetEpoch=1),
            lambda f, a, s, p: a['rows'][0].update(response_eof=False),
            lambda f, a, s, p: a['rows'][0].update(session_generation=2),
            lambda f, a, s, p: a['rows'][0].update(dns_network_handle=a['underlay_network_handle']),
            lambda f, a, s, p: a['rows'][0].update(dns_network_handle=102),
            lambda f, a, s, p: a['rows'][0].update(process_network_bound=True),
            lambda f, a, s, p: a['rows'][0].update(dns_network_is_vpn=False),
            lambda f, a, s, p: a['rows'][0].update(resolved_address='10.0.0.2'),
            lambda f, a, s, p: a['rows'][0]['native_flow']['metadata'].update(type='Mixed'),
        ]
        for mutate in mutations:
            evidence = copy.deepcopy(baseline)
            mutate(*evidence)
            with self.assertRaises(AssertionError): AUDIT.verify(*evidence)

    def test_current_default_is_read_from_wire_not_self_reported_labels(self):
        fixture, report, sources, proxies = self.evidence()
        raw = base64.b64decode(report['initial_routing_policy_protobuf_base64'])
        # Modify the version field inside the actual BuiltInPolicyRef while leaving labels at v2.
        raw = raw.replace(b'smart-balanced-v1\x10\x02', b'smart-balanced-v1\x10\x01')
        report['initial_routing_policy_protobuf_base64'] = base64.b64encode(raw).decode()
        with self.assertRaises(AssertionError): AUDIT.verify(fixture, report, sources, proxies)


if __name__ == '__main__':
    unittest.main()
