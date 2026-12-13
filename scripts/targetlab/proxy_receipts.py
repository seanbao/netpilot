"""Index targetlab CONNECT receipts without assigning a socket to pre-dial rejections."""
import re


def index_proxy_connections(receipts):
    by_id = {}
    for item in receipts:
        key = item['connection_id']
        if key == '':
            # recordRejectedConnect runs before the server assigns an ID.
            # These records can repeat but can never witness an upstream flow.
            assert item['scope'] == 'unattributed' and item['outcome'] == 'denied_before_connect'
            assert item.get('http_status') == 403 and item.get('upstream_connect_state') == 'not_started'
            assert item.get('rejection_reason') in ('unknown_authority', 'invalid_connect_request', 'owned_host_wrong_port')
            assert re.fullmatch(r'[0-9a-f]{64}', item.get('authority_sha256', ''))
            assert not item.get('outbound_local') and not item.get('outbound_remote')
            continue
        assert isinstance(key, str) and key not in by_id, 'proxy receipt identities must be unique'
        by_id[key] = item
    return by_id
