"""Real observed failures guard against false success and truncated workloads."""
import copy
import hashlib
import json
from pathlib import Path
import unittest

from scripts.targetlab.public_transfer_observation import validate_resource_observation

FIXTURES = Path(__file__).resolve().parents[2] / 'ui/flutter/android/app/src/test/resources/public_transfer_observation'


def load(name):
    return json.loads((FIXTURES / name).read_text())


def inputs(name):
    client = load(name + '.json')
    manifest = load('partial-manifest.json' if name == 'partial' else 'response-manifest.json')
    body = ((b'NetPilot synthetic complete public transfer\n' + manifest['resource_nonce'].encode() + b'\n') * 18000)[:1024 * 1024]
    assert hashlib.sha256(body).hexdigest() == manifest['body_sha256']
    return client, client['request_path'].split('/')[-1], body


class PublicTransferObservationTest(unittest.TestCase):
    def test_real_missing_response_stays_unknown_and_later_success_is_still_observed(self):
        observations = [validate_resource_observation(*inputs(n)) for n in ('complete', 'no-response', 'complete')]
        self.assertEqual([True, False, True], [o['complete'] for o in observations])
        self.assertEqual('request_sent_no_valid_http_response', observations[1]['stage'])
        self.assertIsNone(observations[1]['observed_bytes'])
        self.assertIsNone(observations[1]['body_seconds'])
        self.assertFalse(observations[1]['content_prefix_verified'])
        self.assertFalse(all(o['complete'] for o in observations))

    def test_actual_partial_body_retains_independently_verified_prefix(self):
        observation = validate_resource_observation(*inputs('partial'))
        self.assertEqual('partial_body', observation['stage'])
        self.assertEqual(579584, observation['observed_bytes'])
        self.assertTrue(observation['content_prefix_verified'])
        self.assertFalse(observation['complete'])

    def test_missing_response_cannot_gain_success_or_body_fields(self):
        for field, value in [('passed', True), ('status', None), ('content_length', 0),
                             ('receipt_header', ''), ('observed_bytes', 0), ('observed_sha256', '0' * 64),
                             ('body_complete_unix_ns', 1), ('error', ''), ('error', None)]:
            with self.subTest(field=field):
                client, rid, body = inputs('no-response')
                client[field] = value
                with self.assertRaises(AssertionError):
                    validate_resource_observation(client, rid, body)

    def test_unbound_tls_unsent_or_duplicate_requests_are_not_outcomes(self):
        for name in ('complete', 'partial', 'no-response'):
            for field, value in [('verified_tls', False), ('verified_tls', 'true'), ('request_count', 2),
                                 ('request_count', True), ('http_request_state', 'not_started'),
                                 ('native_flow_ack', 'invalid'), ('passed', 'false')]:
                with self.subTest(name=name, field=field):
                    client, rid, body = inputs(name); client[field] = value
                    with self.assertRaises(AssertionError):
                        validate_resource_observation(client, rid, body)

    def test_partial_cannot_be_promoted_and_wrong_body_or_receipt_is_rejected(self):
        for field, value in [('passed', True), ('observed_bytes', True), ('receipt_header', 'other'),
                             ('observed_sha256', '0' * 64), ('status', 302), ('content_length', 0)]:
            with self.subTest(field=field):
                client, rid, body = inputs('partial'); client[field] = value
                with self.assertRaises(AssertionError):
                    validate_resource_observation(client, rid, body)

    def test_validation_does_not_rewrite_original_observation(self):
        for name in ('complete', 'partial', 'no-response'):
            client, rid, body = inputs(name); before = copy.deepcopy(client)
            validate_resource_observation(client, rid, body)
            self.assertEqual(before, client)


if __name__ == '__main__':
    unittest.main()
