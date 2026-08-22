"""Validate a measured resource outcome without turning missing data into success.

This only classifies the client's observation. Native/socket/source joins, workload
completion, path recovery and product acceptance remain separate checks.
"""
from hashlib import sha256


def validate_resource_observation(client, request_id, body):
    assert client['verified_tls'] is True
    assert type(client['request_count']) is int and client['request_count'] == 1
    assert client['native_flow_ack'] == 'accepted'
    assert client['http_request_state'] == 'sent'
    assert type(client['passed']) is bool
    if 'status' not in client:
        assert client['passed'] is False and isinstance(client.get('error'), str) and client['error']
        assert not any(key in client for key in (
            'content_length', 'receipt_header', 'observed_bytes', 'observed_sha256',
            'body_complete_unix_ns',
        )), 'Absent HTTP response cannot carry invented body evidence'
        return {'stage': 'request_sent_no_valid_http_response', 'complete': False,
                'observed_bytes': None, 'content_prefix_verified': False,
                'body_seconds': None}

    assert type(client['status']) is int and client['status'] == 200
    assert type(client['content_length']) is int and client['content_length'] == len(body)
    assert client['receipt_header'] == request_id
    count = client['observed_bytes']
    assert type(count) is int and 0 <= count <= len(body)
    assert client['observed_sha256'] == sha256(body[:count]).hexdigest(), 'Unmatched resource prefix'
    if client['passed']:
        assert count == len(body) and 'error' not in client
    else:
        assert count < len(body) and isinstance(client.get('error'), str) and client['error']
    # The v1 client assigns first_response even when ReadResponse fails, and
    # body_complete even when body reading fails. Neither is a completion proof.
    start, end = client['first_response_unix_ns'], client['body_complete_unix_ns']
    assert type(start) is int and type(end) is int and 0 < start <= end
    return {'stage': 'complete' if client['passed'] else 'partial_body',
            'complete': client['passed'], 'observed_bytes': count,
            'content_prefix_verified': True, 'body_seconds': (end - start) / 1e9}
