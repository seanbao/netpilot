#!/usr/bin/env python3
"""Join Android HTTPS rows to actual targetlab source and proxy socket receipts."""
import argparse
import hashlib
import json
from pathlib import Path

if __package__:
    from .proxy_receipts import index_proxy_connections
else:
    from proxy_receipts import index_proxy_connections


def sha256(value):
    return hashlib.sha256(value).hexdigest()


def verify(android, sources, proxies):
    assert android['passed'] is True
    assert android['original_configuration_preserved'] is True
    assert android['original_running_state_restored'] is True
    assert android['temporary_profile_deleted'] is True
    assert android['g7_complete'] is False
    assert android['native_fallback_matrix'] == android['twenty_sample_matrix'] == 'not_run'
    assert android['optimization_scope'] == 'all_rules'
    run = android['run_id']
    receipts = {}
    for receipt in sources:
        response = receipt['response']
        if response['run_id'] == run and response['scope'] == 'business':
            key = response['request_id']
            assert key not in receipts, 'one business request ID reached source more than once'
            receipts[key] = receipt
    proxy_by_id = index_proxy_connections(proxies)
    rows = android['rows']
    assert 4 <= len(rows) <= 14
    assert len({row['request_id'] for row in rows}) == len(rows)
    verified = []
    for row in rows:
        assert row['success'] is True and row['http_status'] == 200 and row['tls_identity_verified'] is True
        receipt = receipts[row['request_id']]
        response = receipt['response']
        assert receipt['method'] == 'GET' and response == row['server_response']
        assert receipt['body_sha256'] == row['response_body_sha256']
        assert receipt['body_bytes'] == row['complete_response_bytes']
        expected = (f"netpilot-targetlab-v1:{run}:{row['target']}:{row['request_id']}\n" * 64).encode()
        assert response['payload'].encode() == expected
        assert response['payload_sha256'] == sha256(expected)
        assert response['target'] == row['target'] and response['egress'] == row['expected_egress']
        flow = row['native_flow']
        metadata = flow['metadata']
        assert int(metadata['sourcePort']) == row['application_local_port']
        assert int(metadata['destinationPort']) == row['port'] and metadata['host'] == row['hostname']
        expected_adapter = 'DIRECT' if row['expected_egress'] == 'DIRECT' else 'TargetLabProxy'
        assert flow['chains'][0] == expected_adapter
        if expected_adapter == 'DIRECT':
            assert not response.get('connection_id')
        else:
            proxy = proxy_by_id[response['connection_id']]
            assert proxy['scope'] == 'business' and proxy['outcome'] == 'connected'
            assert proxy['authority'] == f"{row['hostname']}:{row['port']}"
            assert proxy['outbound_local'] == response['observed_peer']
            assert proxy['outbound_remote'] == response['observed_local']
        assert metadata['routeResolutionMode'] == 'rule'
        assert metadata['routeOwnerEpoch'] == android['owner_epoch']
        assert metadata['routeCatalogIdentitySha256'] == android['initial_native_snapshot']['catalog_identity_sha256']
        assert metadata['routeRuleIndexKnown'] is True and metadata['routeRuleSpace'] == 'main'
        if row['baseline_control']:
            assert flow['rule'].lower() == 'domain' and flow['rulePayload'] == row['hostname']
            assert metadata['routeResolutionKind'] == 'concrete_rule'
            assert metadata['routeOriginalAdapter'] == expected_adapter and not metadata.get('routePlanApplied', False)
        else:
            assert metadata['routeOwnerEpoch'] == android['owner_epoch']
            assert metadata['routeOriginalAdapter'] == 'TargetLabProxy'
            assert metadata['routeResolutionKind'] == ('concrete_rule' if row['target'] == 'alpha' else 'profile_fallback')
            if row['target'] == 'alpha':
                assert flow['rule'].lower() == 'domain' and flow['rulePayload'] == row['hostname'] and metadata.get('routeRuleIndex', 0) == 0
            evidence = row['core_target_evidence']
            assert evidence['configuration_revision'] == android['configuration_revision']
            assert evidence['current_network_verified'] is True
            assert metadata['routeTargetScopeIdentity'] == evidence['scope_identity']
            assert int(metadata['routeTargetScopeEpoch']) == int(evidence['scope_epoch'])
            winners = [event for event in evidence['correlated_events'] if event['disposition'] == 'winner' and event['dial_outcome'] == 'returned_connection']
            assert all(e['catalog_identity_sha256'] == metadata['routeCatalogIdentitySha256'] and
                       e['template_identity_sha256'] == metadata['routeTemplateIdentitySha256'] and
                       e['rule_index_known'] is True and e['rule_index'] == metadata.get('routeRuleIndex', 0) and
                       e['rule_space'] == metadata['routeRuleSpace'] and int(e['native_epoch']) > 0 for e in winners)
            assert winners and all(event['actual_adapter'] == expected_adapter and event['owner_epoch'] == android['owner_epoch'] for event in winners)
            assert all(row['started_unix_ms'] - 250 <= int(e['started_unix_ns']) // 1000000 <= row['ended_unix_ms'] + 250 for e in winners)
            if row['label'].startswith('hot-'):
                assert int(metadata['routeTargetEpoch']) > 0 and all(int(e['producer_target_epoch']) > 0 for e in winners)
        verified.append({'request_id': row['request_id'], 'target': row['target'], 'label': row['label'],
                         'egress': response['egress'], 'native_flow_id': flow['id'],
                         'proxy_connection_id': response.get('connection_id'), 'body_sha256': receipt['body_sha256']})
    assert {'alpha', 'beta'}.issubset({r['target'] for r in rows})
    if android['baseline_control_controls'] == 'passed':
        assert {'gamma', 'delta'}.issubset({r['target'] for r in rows})
    return {'status': 'verified_controlled_android_tcp_subset', 'run_id': run, 'rows': verified,
            'native_fallback_matrix': 'not_run', 'twenty_sample_matrix': 'not_run',
            'ipv6_udp_quic_device': 'not_run', 'g7_complete': False,
            'attempt_identity_limit': 'Core attempt IDs are correlated by target, captured owner and interval; HTTP is tied to live TUN flow by application local TCP port.'}


def main():
    p = argparse.ArgumentParser(description=__doc__)
    p.add_argument('--android-report', required=True, type=Path)
    p.add_argument('--server-receipts', required=True, type=Path)
    p.add_argument('--proxy-receipts', required=True, type=Path)
    p.add_argument('--out', required=True, type=Path)
    args = p.parse_args()
    paths = [args.android_report, args.server_receipts, args.proxy_receipts]
    for path in paths:
        assert 0 < path.stat().st_size <= 16 * 1024 * 1024
    result = verify(*(json.loads(path.read_text()) for path in paths))
    result['inputs_sha256'] = {str(path): sha256(path.read_bytes()) for path in paths}
    with args.out.open('x') as output:
        json.dump(result, output, ensure_ascii=False, indent=2)
        output.write('\n')
    print(json.dumps({'status': result['status'], 'rows': len(result['rows']), 'proof': str(args.out)}))


if __name__ == '__main__':
    main()
