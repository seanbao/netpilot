#!/usr/bin/env python3
"""Verify a narrow public HTTPS recovery experiment, without source-side receipt claims."""
import argparse
import hashlib
import ipaddress
import json
import math
import re
from datetime import datetime
from pathlib import Path


def verify(report, fixture, *, fixture_sha256):
    # Assertions are intentional rejection gates. Never issue proof with them disabled.
    if not __debug__:
        raise RuntimeError('public report verification requires Python assertions enabled')
    probe = fixture['public_probe']
    assert probe['host'] == 'www.baidu.com' and probe['path'] == '/favicon.ico'
    address = ipaddress.ip_address(probe['address'])
    assert address.version == 4 and address.is_global and not address.is_multicast
    assert re.fullmatch('[0-9a-f]{64}', probe['body_sha256']) and 1 <= probe['body_bytes'] <= 64 * 1024
    assert fixture['schema_version'] == report['schema_version'] == 1
    assert re.fullmatch('[0-9a-f]{16}', report['run_id']) and report['run_id'] == fixture['manifest']['run_id']
    assert re.fullmatch('[0-9a-f]{64}', fixture_sha256) and report['fixture_sha256'] == fixture_sha256
    assert fixture['proxy_name'] == 'TargetLabProxy' and 2 <= fixture['hot_rounds'] <= 4
    assert report['passed'] is True and report['optimization_scope'] == 'all_rules'
    assert report['original_configuration_preserved'] is True
    assert report['original_running_state_restored'] is True and report['temporary_profile_deleted'] is True
    assert report['g7_complete'] is False
    assert report['network_scope'] == 'single_public_resource; no_source_socket_receipts_or_general_availability_claim'
    assert report['native_fallback_matrix'] == report['twenty_sample_matrix'] == report['ipv6_lan'] == report['udp_quic_device'] == 'not_run'
    assert report['baseline_control_controls'] == 'not_run'
    rows = report['rows']
    assert len(rows) == 1 + fixture['hot_rounds'] and len(rows) >= 3
    assert len({r['request_id'] for r in rows}) == len(rows)
    native = report['initial_native_snapshot']
    catalog = native['catalog_identity_sha256']
    assert re.fullmatch('sha256:[0-9a-f]{64}', catalog)
    assert native['installed'] is True and native['enforcement_mode'] == 'enforce'
    assert native['default_entry_absent'] is True and native['default_plan'] is None
    assert native['owner_epoch'] == report['owner_epoch'] and re.fullmatch('rm1:[0-9a-f]{32}:[1-9][0-9]*', report['owner_epoch'])
    assert native['profile_id'] == report['temporary_profile_id'] and native['profile_content_sha256'] == 'sha256:' + report['profile_yaml_sha256']
    assert native['policy_sha256'] == report['policy_sha256']
    results = []
    seen_attempts, seen_flows = set(), set()
    previous_end = 0
    for index, row in enumerate(rows):
        assert row['success'] is True and row['http_status'] == 200 and row['tls_identity_verified'] is True
        assert row['tls_trust'] == 'platform_default_trust_store_and_https_hostname'
        assert row['tls_identity_status'] == 'verified' and re.fullmatch('[0-9a-f]{64}', row['tls_leaf_sha256'])
        assert row['http_request_state'] == 'sent' and row['application_tcp_connected'] is True
        assert row['target'] == 'alpha' and row['baseline_control'] is False and row['expected_egress'] == 'DIRECT' and row['protocol'] == 'tcp'
        assert row['hostname'] == probe['host'] and row['port'] == 443
        assert row['expected_body_sha256'] == probe['body_sha256'] and row['expected_body_bytes'] == probe['body_bytes']
        assert row['response_body_sha256'] == probe['body_sha256']
        assert row['complete_response_bytes'] == probe['body_bytes']
        assert previous_end <= row['started_unix_ms'] <= row['ended_unix_ms']
        assert math.isfinite(row['elapsed_ms']) and row['elapsed_ms'] >= 0
        previous_end = row['ended_unix_ms']
        flow = row['native_flow']; metadata = flow['metadata']
        assert flow['id'] and flow['id'] not in seen_flows
        seen_flows.add(flow['id'])
        assert flow['state'] in ('active', 'recently_closed')
        flow_start = datetime.fromisoformat(flow['start'].replace('Z', '+00:00'))
        assert flow_start.utcoffset() is not None
        assert row['started_unix_ms'] - 250 <= flow_start.timestamp() * 1000 <= row['ended_unix_ms'] + 250
        assert flow['chains'][0] == 'DIRECT' and flow['rule'].lower() == 'domain' and flow['rulePayload'] == probe['host']
        assert 1 <= row['application_local_port'] <= 65535 and int(metadata['sourcePort']) == row['application_local_port']
        assert metadata['host'] == probe['host'] and int(metadata['destinationPort']) == 443
        assert ipaddress.ip_address(metadata['destinationIP']) == address, 'real resolved destination must match the public fixture address'
        assert metadata['routeResolutionKind'] == 'concrete_rule' and metadata['routeOriginalAdapter'] == 'TargetLabProxy'
        assert metadata['routeResolutionMode'] == 'rule' and metadata['routeOwnerEpoch'] == report['owner_epoch']
        assert metadata['routeCatalogIdentitySha256'] == catalog and metadata['routeRuleIndexKnown'] is True
        assert metadata['routeRuleSpace'] == 'main' and metadata.get('routeRuleIndex', 0) == 0
        assert re.fullmatch('sha256:[0-9a-f]{64}', metadata['routeTemplateIdentitySha256'])
        assert re.fullmatch('sha256:[0-9a-f]{64}', metadata['routePlanIdentity'])
        assert int(metadata['routePlanGeneration']) > 0 and int(metadata['routeAuthorityEpoch']) > 0
        evidence = row['core_target_evidence']
        assert evidence['current_network_verified'] is True and evidence['configuration_revision'] == report['configuration_revision']
        assert evidence['raw_event_retention_saturated'] is False and evidence['history_trimmed'] is False, 'trimmed evidence cannot prove absence of failed hot attempts'
        assert metadata['routeTargetScopeIdentity'] == evidence['scope_identity']
        assert int(metadata['routeTargetScopeEpoch']) == int(evidence['scope_epoch']) > 0
        events = evidence['correlated_events']
        assert events
        attempt_ids = {event['attempt_id'] for event in events}
        assert all(attempt_ids) and not (attempt_ids & seen_attempts), 'one attempt cannot support multiple public requests'
        seen_attempts.update(attempt_ids)
        assert len({(event['attempt_id'], event['stage']) for event in events}) == len(events)
        for event in events:
            # Failed original attempts require the same fences as winners. Otherwise an old or
            # unrelated failure could manufacture the cold counterfactual in an intact report.
            assert event['owner_epoch'] == report['owner_epoch']
            assert event['catalog_identity_sha256'] == catalog and event['template_identity_sha256'] == metadata['routeTemplateIdentitySha256']
            assert event['rule_index_known'] is True and event['rule_index'] == 0 and event['rule_space'] == 'main'
            assert event['rule_fingerprint'] == metadata['routeRuleFingerprint']
            assert event['original_adapter'] == 'TargetLabProxy' and event['resolution_kind'] == 'concrete_rule'
            assert int(event['native_epoch']) == int(metadata['routeAuthorityEpoch'])
            assert event['rule_revision'] == metadata['routeAuthorityRuleRevision'] and event['proxy_revision'] == metadata['routeAuthorityProxyRevision']
            assert event['plan_identity'] == metadata['routePlanIdentity'] and int(event['plan_generation']) == int(metadata['routePlanGeneration'])
            producer_epoch = int(event['producer_target_epoch'])
            assert producer_epoch == int(metadata.get('routeTargetEpoch', 0))
            # The report's legacy core_target_epoch name means CoreAdmittedTargetEpoch:
            # a separate cold-admission ticket, not the epoch of every accepted observation.
            # Hot facts retain their issued producer epoch and have no cold ticket.
            core_admitted_epoch = int(event['core_target_epoch'])
            if index == 0:
                assert producer_epoch == 0 and core_admitted_epoch > 0, 'cold event lacks separate Core admission'
            else:
                assert producer_epoch > 0 and core_admitted_epoch == 0, 'hot event must reuse its native epoch without a cold admission ticket'
            assert row['started_unix_ms'] - 250 <= int(event['started_unix_ns']) // 1000000 <= row['ended_unix_ms'] + 250
            if event['stage'] in ('completed', 'settled'):
                assert int(event['started_unix_ns']) <= int(event['ended_unix_ns']) <= (row['ended_unix_ms'] + 250) * 1000000
        winners = [e for e in events if e['disposition'] == 'winner' and e['dial_outcome'] == 'returned_connection']
        assert winners
        for event in winners:
            assert event['stage'] == 'settled' and event['candidate_adapter'] == event['actual_adapter'] == 'DIRECT'
            assert event['adapter_chain'][0] == 'DIRECT'
        failures = {e['attempt_id'] for e in events if e['candidate_adapter'] == 'TargetLabProxy' and e['dial_outcome'] == 'failed'}
        settled_rejections = {e['attempt_id'] for e in events if e['candidate_adapter'] == 'TargetLabProxy'
                              and e['stage'] == 'settled' and e['disposition'] == 'failed'
                              and e['dial_outcome'] == 'failed' and e['failure_kind'] == 'proxy_connect_rejected'
                              and e['context_state'] == '' and e['connection_close_requested'] is False}
        if index == 0:
            assert row['label'] == 'cold' and int(metadata.get('routeTargetEpoch', 0)) == 0 and settled_rejections, 'cold original proxy CONNECT rejection was not observed'
        else:
            assert int(metadata['routeTargetEpoch']) > 0 and row['label'] == f'hot-{index}'
        results.append({'request_id': row['request_id'], 'label': row['label'], 'original_failed_attempts': len(failures),
                        'recommended_adapter': metadata['routePlanRecommendedAdapter'], 'actual_adapter': flow['chains'][0],
                        'complete_body_sha256': row['response_body_sha256'], 'elapsed_ms': row['elapsed_ms']})
    assert all(r['recommended_adapter'] == 'DIRECT' and r['original_failed_attempts'] == 0 for r in results[-2:]), 'latest hot requests did not reuse a better path'
    return {'status': 'verified_single_public_resource_recovery', 'rows': results, 'g7_complete': False,
            'scope': 'One ordinary DOMAIN rule, captured unchanged underlay and public resource. Actual TLS/HTTP body and native/Core route evidence; no source-side sockets, broad availability, MATCH matrix, UDP/QUIC, or speedup claim.',
            'attempt_identity_limit': 'Core attempt IDs are associated by target, captured owner, exact rule/plan authority and interval. They are not HTTP request IDs; the application socket is matched to the native flow by local port.'}


def main():
    p = argparse.ArgumentParser(description=__doc__)
    p.add_argument('--report', required=True, type=Path)
    p.add_argument('--fixture', required=True, type=Path)
    p.add_argument('--out', required=True, type=Path)
    args = p.parse_args()
    inputs = [args.report, args.fixture]
    assert all(0 < f.stat().st_size <= 2 * 1024 * 1024 for f in inputs)
    encoded = [f.read_bytes() for f in inputs]
    hashes = {str(f): hashlib.sha256(body).hexdigest() for f, body in zip(inputs, encoded)}
    result = verify(*(json.loads(body) for body in encoded), fixture_sha256=hashes[str(args.fixture)])
    result['inputs_sha256'] = hashes
    with args.out.open('x') as output:
        json.dump(result, output, indent=2); output.write('\n')
    print(json.dumps({'status': result['status'], 'rows': len(result['rows']), 'proof': str(args.out)}))


if __name__ == '__main__':
    main()
