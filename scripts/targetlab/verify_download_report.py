#!/usr/bin/env python3
"""Join bounded Android full/partial downloads to independent source and proxy sockets; no speed claim."""
import argparse
import base64
import hashlib
import json
from pathlib import Path
import re
import subprocess
from urllib.parse import urlsplit

if __package__:
    from .proxy_receipts import index_proxy_connections
else:
    from proxy_receipts import index_proxy_connections

ROOT = Path(__file__).resolve().parents[2]
if not __debug__:
    raise RuntimeError('receipt validation requires Python assertions enabled')


def sha(value):
    return hashlib.sha256(value).hexdigest()


def default_policy(report):
    raw = base64.b64decode(report['initial_routing_policy_protobuf_base64'], validate=True)
    assert 0 < len(raw) <= 65536
    # Use the repository's actual wire descriptor, not a duplicate protobuf parser or report labels.
    result = subprocess.run(['protoc', '--decode=netpilot.v1.RoutingPolicyBundle',
                             f'--descriptor_set_in={ROOT / "contracts/netpilot/v1/schema.pb"}'],
                            input=raw, capture_output=True, timeout=10, check=True)
    text = result.stdout.decode('utf-8')
    assert re.search(r'^mode: ROUTING_POLICY_MODE_BUILT_IN$', text, re.M)
    assert re.search(r'^built_in \{\n  id: "smart-balanced-v1"\n  version: 2\n\}$', text, re.M)
    assert re.search(r'^dynamic_rules_enabled: true$', text, re.M)
    for key, expected in [('profile_id', report['temporary_profile_id']),
                          ('policy_sha256', report['saved_routing_policy_sha256']),
                          ('resolved_profile_content_sha256', 'sha256:' + report['profile_yaml_sha256'])]:
        assert re.search(r'^' + re.escape(key + ': ' + json.dumps(expected)) + '$', text, re.M)
    return sha(raw)


def verify(fixture, report, sources, proxies):
    manifest = fixture['manifest']
    run = manifest['run_id']
    assert re.fullmatch('[0-9a-f]{16}', run) and report['run_id'] == run
    assert report['engine_condition'] == 'netpilot_builtin_default_download_controls'
    # The owner belongs to the installed plan. An ungranted original-rule
    # connection carries the match source, without an execution grant.
    initial = report['initial_native_snapshot']
    assert initial['installed'] is True and initial['owner_epoch'] == report['owner_epoch'] != ''
    assert re.fullmatch(r'sha256:[0-9a-f]{64}', initial['catalog_identity_sha256'])
    publication = report['download_route_source']
    assert publication['loaded_artifact_sha256'] == 'sha256:' + report['applied_artifact_sha256']
    assert type(publication['native_epoch']) is int and 0 < publication['native_epoch'] < 2**64
    for revision in ('rule_revision', 'proxy_revision'):
        assert re.fullmatch(r'sha256:[0-9a-f]{64}', publication[revision])
    assert report['passed'] is True and report['g7_complete'] is False
    assert report['native_fallback_matrix'] == report['twenty_sample_matrix'] == 'not_run'
    assert all(report[key] is True for key in ('original_configuration_preserved', 'original_running_state_restored', 'temporary_profile_deleted'))
    assert report['initial_builtin_policy_id'] == 'smart-balanced-v1' and report['initial_builtin_policy_version'] == 2
    policy_sha = default_policy(report)
    targets = {item['name']: item for item in manifest['download_targets'] if item['scope'] == 'business'}
    assert set(targets) == {'download', 'download-control'}
    rounds = fixture['hot_rounds']
    assert 1 <= rounds <= 4 and 3000 <= fixture['request_timeout_ms'] <= 30000
    expected_order = [('download-control', 'before-partial')]
    for index in range(1, rounds + 1):
        expected_order.extend([('download', f'partial-{index}'), ('download-control', f'after-partial-{index}')])
    rows = report['rows']
    assert [(row['target'], row['label']) for row in rows] == expected_order
    assert len({row['request_id'] for row in rows}) == len(rows)
    assert len({row['native_flow']['id'] for row in rows}) == len(rows)
    receipts = {}
    for item in sources:
        if item['scope'] != 'business':
            continue
        assert item['run_id'] == run
        key = item['request_id']
        assert key not in receipts, 'replayed or duplicated source request'
        receipts[key] = item
    assert set(receipts) == {row['request_id'] for row in rows}, 'missing or unaccounted business download'
    proxy_by_id = index_proxy_connections(proxies)
    actual_source_endpoints = set()
    dns_networks = set()
    joined = []
    for row in rows:
        target = targets[row['target']]
        url = urlsplit(target['url'])
        assert url.scheme == 'https' and url.hostname == f"{row['target']}.business.{run}.targetlab.test"
        assert not (url.username or url.password or url.query or url.fragment or url.path)
        assert row['hostname'] == url.hostname and row['port'] == url.port
        assert row['tls_identity_verified'] is True and row['configured_sni'] == url.hostname
        assert row['endpoint_identification_algorithm'] == 'HTTPS'
        assert row['dns_network_selection'] == 'current_application_vpn' and row['dns_network_is_vpn'] is True
        assert row['process_network_bound'] is False and row['dns_response_code'] == 0
        dns_network = row['dns_network_handle']
        assert isinstance(dns_network, int) and dns_network > 0 and dns_network != report['underlay_network_handle']
        dns_networks.add(dns_network)
        assert row['resolved_address'] in row['dns_addresses']
        assert row['observed_http_status'] == 200 and row['http_request_state'] == 'sent'
        assert 0 <= row['elapsed_ms'] <= fixture['request_timeout_ms'] + 250
        assert row['routing_policy_sha256'] == report['saved_routing_policy_sha256']
        for key in ('configuration_revision', 'applied_artifact_sha256', 'session_generation', 'session_revision'):
            assert row[key] == report[key]
        source = receipts[row['request_id']]
        assert source['target'] == row['target'] and source['authority'] == url.netloc and source['method'] == 'GET'
        assert source['egress'] == row['expected_egress'] == 'CONTROLLED_PROXY'
        proxy = proxy_by_id[source['connection_id']]
        assert proxy['scope'] == 'business' and proxy['outcome'] == 'connected' and proxy['authority'] == url.netloc
        assert proxy['outbound_local'] == source['observed_peer'] and proxy['outbound_remote'] == source['observed_local']
        actual_source_endpoints.add(source['observed_local'])
        flow = row['native_flow']
        metadata = flow['metadata']
        assert metadata['type'] == 'Tun' and metadata['network'] == 'tcp'
        assert flow['chains'][0] == 'TargetLabProxy' and flow['rule'].lower() == 'domain' and flow['rulePayload'] == url.hostname
        assert metadata['host'] == url.hostname and int(metadata['destinationPort']) == url.port
        assert int(metadata['sourcePort']) == row['application_local_port']
        assert type(metadata['routeAuthorityEpoch']) is int and metadata['routeAuthorityEpoch'] == publication['native_epoch']
        assert metadata['routeAuthorityRuleRevision'] == publication['rule_revision']
        assert metadata['routeAuthorityProxyRevision'] == publication['proxy_revision']
        assert not metadata.keys() & {
            'routeOwnerEpoch', 'routeCatalogIdentitySha256', 'routePlanIdentity', 'routePlanGeneration',
            'routePlanEnforced', 'routePlanApplied', 'routePlanHedged', 'routePlanSourceBound',
            'routeTargetScopeIdentity', 'routeTargetScopeEpoch', 'routeTargetEpoch',
        }, 'ungranted download acquired execution authority'
        assert metadata['routeOriginalAdapter'] == 'TargetLabProxy'
        assert metadata['routeResolutionMode'] == 'rule' and metadata['routeResolutionKind'] == 'concrete_rule'
        assert metadata['routeRuleIndexKnown'] is True and metadata['routeRuleSpace'] == 'main'
        size = target['body_bytes']
        assert size == 1024 * 1024 and row['expected_body_bytes'] == source['declared_body_bytes'] == size
        seed = f"netpilot-controlled-download-v1:{run}:{row['target']}\n".encode()
        body = (seed * ((size + len(seed) - 1) // len(seed)))[:size]
        assert target['body_sha256'] == row['expected_body_sha256'] == source['declared_body_sha256'] == sha(body)
        partial = row['target'] == 'download'
        assert target['condition'] == ('proxy_stalls_body' if partial else 'both')
        expected_bytes = 64 * 1024 if partial else size
        assert target['stall_after_bytes'] == (expected_bytes if partial else 0)
        assert row['observed_body_bytes'] == source['written_body_bytes'] == expected_bytes
        assert row['observed_body_sha256'] == source['written_body_sha256'] == sha(body[:expected_bytes])
        if partial:
            assert row['success'] is False and 'complete_response_bytes' not in row
            assert row['failure_phase'] == 'complete_http_body'
            assert source['outcome'] in ('controlled_stall_deadline', 'controlled_stall_client_closed')
        else:
            assert row['success'] is True and row['response_eof'] is True
            assert row['complete_response_bytes'] == size and row['response_body_sha256'] == sha(body)
            assert source['outcome'] == 'complete_body_written'
        joined.append({'request_id': row['request_id'], 'target': row['target'], 'complete': not partial,
                       'bytes': expected_bytes, 'native_flow_id': flow['id'], 'proxy_connection_id': source['connection_id']})
    assert len(actual_source_endpoints) == 1, 'same-address control reached different source endpoints'
    assert len(dns_networks) == 1, 'application VPN changed between download samples'
    return {'status': 'verified_android_download_controls', 'run_id': run, 'rows': joined,
            'raw_default_policy_sha256': policy_sha, 'same_source_endpoint': next(iter(actual_source_endpoints)),
            'vpn_dns_network_handle': next(iter(dns_networks)),
            'g7_complete': False, 'e4e_accepted': False, 'speed_improvement_accepted': False,
            'scope': 'controlled complete1MiB/partial64KiB and distinct-host original-proxy boundaries; no default speed or public-network claim'}


def main():
    parser = argparse.ArgumentParser(description=__doc__)
    for name in ('fixture', 'android-report', 'download-receipts', 'proxy-receipts', 'out'):
        parser.add_argument('--' + name, type=Path, required=True)
    args = parser.parse_args()
    paths = [args.fixture, args.android_report, args.download_receipts, args.proxy_receipts]
    for path in paths:
        assert 0 < path.stat().st_size <= 16 * 1024 * 1024
    fixture, report, sources, proxies = [json.loads(path.read_bytes()) for path in paths]
    assert report['fixture_sha256'] == sha(args.fixture.read_bytes())
    result = verify(fixture, report, sources, proxies)
    result['inputs_sha256'] = {str(path): sha(path.read_bytes()) for path in paths}
    with args.out.open('x') as output:
        json.dump(result, output, ensure_ascii=False, indent=2)
        output.write('\n')
    print(json.dumps({'status': result['status'], 'receipt_pairs': len(result['rows']), 'proof': str(args.out)}))


if __name__ == '__main__':
    main()
