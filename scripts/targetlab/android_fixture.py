#!/usr/bin/env python3
"""Build fixture bytes for an explicitly selected Android experiment."""
import argparse
import hashlib
import ipaddress
import json
import re
from pathlib import Path
from urllib.parse import urlsplit


def build(manifest, rounds=2, timeout=15000):
    assert manifest['schema_version'] in (1, 2)
    run = manifest['run_id']
    assert len(run) == 16 and all(c in '0123456789abcdef' for c in run)
    assert 1 <= rounds <= 4 and 3000 <= timeout <= 30000
    for key in ('proxy_address', 'dns_address'):
        host, port = manifest[key].rsplit(':', 1)
        address = ipaddress.ip_address(host)
        assert address.version == 4 and not address.is_loopback and not address.is_unspecified
        assert 1 <= int(port) <= 65535
    targets = {t['name']: t for t in manifest['targets'] if t['scope'] == 'business'}
    for name, condition in [('alpha', 'direct_only'), ('beta', 'proxy_only')]:
        target = targets[name]
        url = urlsplit(target['url'])
        assert target['condition'] == condition
        assert url.scheme == 'https' and url.hostname == f'{name}.business.{run}.targetlab.test'
        assert url.port and not url.username and not url.password and not url.query and not url.fragment
    controls = []
    for name, egress in [('gamma', 'DIRECT'), ('delta', 'CONTROLLED_PROXY')]:
        if name in targets:
            assert targets[name]['condition'] == 'both'
            controls.append({'target_name': name, 'expected_egress': egress})
    assert len(controls) in (0, 2), 'provide both independent rule controls or neither'
    return {'schema_version': 1, 'manifest': manifest, 'proxy_name': 'TargetLabProxy',
            'request_timeout_ms': timeout, 'hot_rounds': rounds, 'rule_controls': controls}


def download_controls(manifest):
    """A runnable recipe requires the actual complete/partial pair, not a label."""
    entries = [row for row in manifest.get('download_targets', []) if row.get('scope') == 'business']
    if len(entries) != 2 or {row.get('name') for row in entries} != {'download', 'download-control'}:
        raise ValueError('download-controls requires the two business download targets')
    ports = set()
    for row in entries:
        name = row['name']
        url = urlsplit(row.get('url', ''))
        if (url.scheme != 'https' or url.hostname != f"{name}.business.{manifest['run_id']}.targetlab.test"
                or not url.port or not 1 <= url.port <= 65535 or url.username is not None or url.password is not None
                or url.path or '?' in row['url'] or '#' in row['url']):
            raise ValueError('download target must bind its exact business authority')
        if (type(row.get('body_bytes')) is not int or row['body_bytes'] != 1024 * 1024
                or not isinstance(row.get('body_sha256'), str) or not re.fullmatch('[0-9a-f]{64}', row['body_sha256'])
                or type(row.get('stall_after_bytes')) is not int
                or row['stall_after_bytes'] != (65536 if name == 'download' else 0)):
            raise ValueError('download target body/hash/stall contract differs')
        ports.add(url.port)
    if len(ports) != 1:
        raise ValueError('download controls must share their source port')


def main():
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument('--manifest', required=True, type=Path)
    parser.add_argument('--out', required=True, type=Path)
    parser.add_argument('--case', required=True, choices=('fixture-only', 'download-controls'),
                        help='Choose fixture bytes only, or the original-rule full/partial download controls; no implicit learning case.')
    parser.add_argument('--hot-rounds', type=int, default=2)
    parser.add_argument('--request-timeout-ms', type=int, default=15000)
    args = parser.parse_args()
    if not __debug__:
        parser.error('fixture generation requires Python assertions enabled')
    try:
        fixture = build(json.loads(args.manifest.read_text()), args.hot_rounds, args.request_timeout_ms)
        if args.case == 'download-controls':
            download_controls(fixture['manifest'])
    except (AssertionError, KeyError, TypeError, ValueError) as error:
        parser.error('invalid fixture for selected case: ' + str(error))
    body = (json.dumps(fixture, ensure_ascii=True, separators=(',', ':')) + '\n').encode()
    assert len(body) <= 256 * 1024
    with args.out.open('xb') as output:
        output.write(body)
    digest = hashlib.sha256(body).hexdigest()
    path = f"targetlab/{fixture['manifest']['run_id']}/fixture.json"
    result = {'fixture': str(args.out), 'sha256': digest, 'private_relative_path': path,
              'selected_case': args.case, 'native_fallback_matrix': 'not_run',
              'device_validation': 'not_selected' if args.case == 'fixture-only' else 'not_run'}
    if args.case == 'download-controls':
        result.update(test_class='app.netpilot.android.AndroidTargetLearningInstrumentedTest#controlledTargetsLearnThroughSystemVpn',
                      instrumentation_arguments={'netpilotTargetLearning': 'true', 'netpilotTargetDownloadControls': 'true',
                          'netpilotTargetLabFixture': path, 'netpilotTargetLabFixtureSha256': digest},
                      optimization_scope='original_rules', authorization_basis='original_rules_no_grant')
    else:
        result['next_step'] = 'Select a reviewed current scoped or explicit-repair case and supply its complete identity/lease/opt-in arguments independently.'
    print(json.dumps(result, indent=2))


if __name__ == '__main__':
    main()
