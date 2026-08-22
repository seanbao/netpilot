"""Actual SQLite rows and real descriptor typed fixed-source census fixtures."""
import base64
import copy
import hashlib
import json
from pathlib import Path
import sqlite3
import tempfile
import unittest

from scripts.android_preserved_target_repair_core import CoreCensusError, canonical, validate_core_census
from scripts.tests.test_android_preserved_target_repair_intent_chain import PROTOCOL, PROFILE, encode, fixture
from scripts.tests.test_android_upgrade_retention import create_snapshot


def identity(name, raw, origin):
    return {'name': name, 'sha256': hashlib.sha256(raw).hexdigest(), 'bytes': len(raw), 'origin': origin}


def state(generation):
    return {'lineage': 'core-lineage', 'generation': generation}


def ref(operation, command, tick):
    raw = canonical(PROTOCOL, operation, command)
    return {'logical_id': f'm1:{tick}:{tick+100}:'+f'{tick:032x}', 'operation': PROTOCOL.operation_number(operation),
            'payload_fingerprint': 'sha256:'+hashlib.sha256(raw).hexdigest(), 'created_unix_ms': tick, 'expires_unix_ms': tick+100}


def receipt(reference, generation):
    return {'ref': reference, 'state': 3, 'state_version': state(generation), 'terminal_unix_ms': reference['created_unix_ms']+1}


def insert(root, operation, command, reference, result, generation):
    payload = canonical(PROTOCOL, operation, command); answer = json.dumps(result, separators=(',', ':')).encode()
    values = {'logical_id': reference['logical_id'], 'operation': operation, 'fingerprint': reference['payload_fingerprint'],
              'payload_sha256': hashlib.sha256(payload).hexdigest(), 'payload': payload, 'state': 'committed',
              'created_unix_ms': reference['created_unix_ms'], 'expires_unix_ms': reference['expires_unix_ms'],
              'dedupe_until_unix_ms': reference['expires_unix_ms']+1000, 'reservation_lineage': 'core-lineage',
              'reservation_generation': generation-1, 'terminal_lineage': 'core-lineage', 'terminal_generation': generation,
              'completed_unix_ms': reference['created_unix_ms']+1, 'error_code': '', 'error_message': '',
              'result': answer, 'result_sha256': hashlib.sha256(answer).hexdigest(), 'migrated_profile_source_name': '',
              'installed_generation': generation}
    with sqlite3.connect(root/'no_backup/netpilot/netpilot-runtime-history.sqlite3') as db:
        db.execute('INSERT INTO core_mutation_journal ('+','.join(values)+') VALUES('+','.join('?' for _ in values)+')', tuple(values.values()))


def make(root, case='temporary_ui'):
    before, after = root/'before', root/'after'
    for path in (before, after):
        create_snapshot(path)
    files = {}; yaml = b'mode: rule\nrules: [MATCH,DIRECT]\n'; content = 'sha256:'+hashlib.sha256(yaml).hexdigest()
    def store(name, type_name, value, origin):
        raw = value if type_name is None else encode(type_name, value)
        files[name] = raw
        return identity(name, raw, origin)
    source = 'targetlab-'+'1'*16+'-00000000-0000-0000-0000-000000000001.yaml'
    fixture_data = {'profileId': PROFILE, 'sourceName': source, 'sourceSha256': content, 'sourceBytes': len(yaml)}
    save = {'source_name': source, 'content_descriptor': {'content_sha256': content, 'content_size_bytes': len(yaml)},
            'initial_routing_policy': {'built_in': {'ref': {'id': 'smart-balanced-v1', 'version': 2}, 'expected_profile_content_sha256': content}}}
    custom = {'dynamic_rules_enabled': True, 'expected_profile_content_sha256': content,
              'expected_current_policy_sha256': 'sha256:'+'2'*64, 'runtime_policy': {'enabled': True}}
    policy_command = {'profile_id': PROFILE, 'custom': custom}
    delete = {'profile_id': PROFILE, 'owner': {'catalog_state_version': state(9), 'catalog_active_profile_id': PROFILE,
              'summary': {'id': PROFILE, 'source_name': source, 'content_sha256': content, 'content_size_bytes': len(yaml)}}}
    fixed = {}; fixed_refs = {}
    for role, operation, command, type_name, tick, generation in (
            ('fixture_save', 'save_profile', save, 'SaveProfileResponse', 100, 4),
            ('fixture_policy', 'upsert_runtime_policy', policy_command, 'RuntimeMutationResponse', 200, 5),
            ('fixture_delete', 'delete_profile', delete, 'DeleteProfileResponse', 3000, 10)):
        reference = ref(operation, command, tick); observed = receipt(reference, generation); fixed_refs[role] = reference
        item = {'origin': 'actual-test-client-call-arguments', 'responseType': type_name,
                'response': store(role+'-response.pb', type_name, {'profile_id': PROFILE, 'mutation': observed}, 'actual-test-client-typed-response-not-wire-envelope'),
                'mutation': store(role+'-mutation.pb', 'MutationReceipt', observed, 'actual-test-client-typed-mutation-receipt')}
        if role == 'fixture_save':
            item.update(clientMethod='saveProfile', sourceName=source, yaml=store('save.yaml', None, yaml, 'actual-test-client-call-argument'))
        elif role == 'fixture_policy':
            item.update(clientMethod='upsertCustomRoutingPolicy', profileId=PROFILE, argumentType='UpsertCustomRoutingPolicyCommand',
                        argument=store('policy.pb', 'UpsertCustomRoutingPolicyCommand', custom, 'actual-test-client-call-argument'))
        else:
            request = {'protocol_version': 1, 'schema_fingerprint': PROTOCOL.fingerprint, 'request_id': 'delete-original',
                       'mutation_ref': reference, 'execute': {'delete_profile': command}}
            item.update(origin='actual-retained-test-client-request', requestType='RequestEnvelope',
                        request=store('delete-request.pb', 'RequestEnvelope', request, 'actual-retained-test-client-request-envelope'))
        fixed[role] = item
        insert(after, operation, command, reference, {'profile_id': PROFILE}, generation)
    policy_mode = next(n for n, name in PROTOCOL.enums['netpilot.v1.RoutingPolicyMode'].items() if name.endswith('_CUSTOM'))
    policy = {'profile_id': PROFILE, 'mode': policy_mode, 'policy_sha256': 'sha256:'+'3'*64, 'resolved_profile_content_sha256': content}
    config = {'profile_id': PROFILE, 'profile_content_sha256': content, 'configuration_revision': 'synthetic-config-ref',
              'state_version': state(5), 'routing_policy': policy}
    fixture_data['runtimeConfigSnapshot'] = store('runtime.pb', 'RuntimeConfigResponse', config, 'production-typed-runtime-config-read')
    fixture_data['policySnapshot'] = store('snapshot.pb', 'RoutingPolicyBundle', policy, 'production-typed-policy-read')
    ui = fixture('persistent_ui' if case == 'persistent_ui' else 'temporary_ui')
    typed = [row['snapshot']['intent'] for row in ui['_records'][::2]]
    exchanges = {'exchanges': [], 'scoped_preparation_exchanges': []}
    for i, pending in enumerate(ui['_pending'][1:]):
        operation = 'apply_runtime_'+('persistent_repair' if case == 'persistent_ui' else 'temporary_target_route') if i == 0 else 'revoke_runtime_'+('persistent_repair' if case == 'persistent_ui' else 'temporary_target_route')
        command, reference = pending['command'], pending['mutation_ref']
        result = {'profile_id': PROFILE, 'record_id': 'synthetic-owned-record', 'record_sha256': 'sha256:'+'2'*64, 'record_revision': i+1}
        insert(after, operation, command, reference, result, 6+i)
        if case == 'temporary_api_expiry':
            q = {'protocol_version': 1, 'schema_fingerprint': PROTOCOL.fingerprint, 'request_id': 'api-'+str(i),
                 'mutation_ref': reference, 'execute': {operation: command}}
            response_type = next(f['target'].removeprefix('netpilot.v1.') for f in PROTOCOL.messages['netpilot.v1.ExecuteResponse'].values() if f['name'] == operation)
            body = {'mutation': receipt(reference, 6+i), 'result': result}
            a = {'protocol_version': 1, 'schema_fingerprint': PROTOCOL.fingerprint, 'request_id': q['request_id'],
                 'execute': {operation: body}}
            exchanges['exchanges'].append({'label': 'actual-original-'+str(i),
                'request_base64': base64.b64encode(encode('RequestEnvelope', q)).decode(),
                'response_base64': base64.b64encode(encode('ResponseEnvelope', a)).decode()})
    def read_file(reference, origin):
        raw = files[reference['name']]
        assert reference == identity(reference['name'], raw, origin)
        return raw
    args = {'protocol': PROTOCOL, 'before_root': before, 'after_root': after,
            'manifest': {'fixedCoreCalls': fixed, 'ownedFixture': fixture_data}, 'read_file': read_file,
            'profile_id': PROFILE, 'yaml_bytes': yaml, 'typed_intents': [] if case == 'temporary_api_expiry' else typed,
            'retained_exchanges': exchanges}
    return args, files, fixed_refs


class CoreCensusTest(unittest.TestCase):
    def historical(self, args, logical, state_name):
        with sqlite3.connect(args['after_root']/'no_backup/netpilot/netpilot-runtime-history.sqlite3') as db:
            db.row_factory = sqlite3.Row
            row = dict(db.execute('SELECT * FROM core_mutation_journal WHERE logical_id=?', (logical,)).fetchone())
            row['superseded_generation'] = row['installed_generation']
            row['installed_generation'] -= 1
            row['state'] = state_name
            if state_name == 'running':
                row.update(terminal_lineage='', terminal_generation=0, completed_unix_ms=0,
                           result=None, result_sha256='', error_code='', error_message='')
            db.execute('INSERT INTO core_mutation_journal_history ('+','.join(row)+') VALUES('+','.join('?' for _ in row)+')', tuple(row.values()))

    def test_older_nonterminal_MVCC_history_can_precede_exact_current_committed_terminal(self):
        with tempfile.TemporaryDirectory() as directory:
            args, _, refs = make(Path(directory)); self.historical(args, refs['fixture_policy']['logical_id'], 'running')
            self.assertTrue(validate_core_census(**args)['Core_census_validated'])

    def test_historical_committed_cannot_mask_current_running_or_rejected_state(self):
        for state_name in ('running', 'rejected_terminal', 'outcome_evicted'):
            with self.subTest(current=state_name), tempfile.TemporaryDirectory() as directory:
                args, _, refs = make(Path(directory)); logical = refs['fixture_policy']['logical_id']
                self.historical(args, logical, 'committed')
                with sqlite3.connect(args['after_root']/'no_backup/netpilot/netpilot-runtime-history.sqlite3') as db:
                    db.execute('UPDATE core_mutation_journal SET state=? WHERE logical_id=?', (state_name, logical))
                with self.assertRaisesRegex(CoreCensusError, 'current_terminal'):
                    validate_core_census(**args)

    def test_inconsistent_or_unversioned_history_is_rejected(self):
        for column, value in (('result', b'foreign-terminal'), ('state', 'rejected_terminal'), ('superseded_generation', 999)):
            with self.subTest(column=column), tempfile.TemporaryDirectory() as directory:
                args, _, refs = make(Path(directory)); self.historical(args, refs['fixture_policy']['logical_id'], 'committed')
                with sqlite3.connect(args['after_root']/'no_backup/netpilot/netpilot-runtime-history.sqlite3') as db:
                    db.execute('UPDATE core_mutation_journal_history SET '+column+'=?', (value,))
                with self.assertRaises(CoreCensusError):
                    validate_core_census(**args)

    def test_three_source_modes_actual_sqlite_join_without_fixed_total_counts(self):
        for case in ('temporary_ui', 'persistent_ui', 'temporary_api_expiry'):
            with self.subTest(case=case), tempfile.TemporaryDirectory() as directory:
                args, _, _ = make(Path(directory), case)
                result = validate_core_census(**args)
                self.assertTrue(result['Core_census_validated'])
                self.assertEqual(len(result['mutations']), 5)
                self.assertFalse(result['whole_retention_pass'])

    def test_same_count_foreign_logical_identity_is_rejected(self):
        with tempfile.TemporaryDirectory() as directory:
            args, _, refs = make(Path(directory))
            with sqlite3.connect(args['after_root']/'no_backup/netpilot/netpilot-runtime-history.sqlite3') as db:
                db.execute('UPDATE core_mutation_journal SET logical_id=? WHERE logical_id=?', ('foreign-but-same-count', refs['fixture_policy']['logical_id']))
            with self.assertRaisesRegex(CoreCensusError, 'Core_census'):
                validate_core_census(**args)

    def test_extra_or_missing_actual_admission_is_rejected(self):
        for extra in (False, True):
            with self.subTest(extra=extra), tempfile.TemporaryDirectory() as directory:
                args, _, refs = make(Path(directory))
                if extra:
                    cmd = {'profile_id': PROFILE, 'custom': {'dynamic_rules_enabled': True}}
                    insert(args['after_root'], 'upsert_runtime_policy', cmd, ref('upsert_runtime_policy', cmd, 4000), {'profile_id': PROFILE}, 11)
                else:
                    with sqlite3.connect(args['after_root']/'no_backup/netpilot/netpilot-runtime-history.sqlite3') as db:
                        db.execute('DELETE FROM core_mutation_journal WHERE logical_id=?', (refs['fixture_save']['logical_id'],))
                with self.assertRaisesRegex(CoreCensusError, 'Core_census'):
                    validate_core_census(**args)

    def test_original_payload_ref_and_terminal_byte_mutations_are_rejected(self):
        for column, value in (('payload', b'{}'), ('fingerprint', 'sha256:'+'f'*64), ('result', b'{}'), ('terminal_generation', 999)):
            with self.subTest(column=column), tempfile.TemporaryDirectory() as directory:
                args, _, refs = make(Path(directory))
                with sqlite3.connect(args['after_root']/'no_backup/netpilot/netpilot-runtime-history.sqlite3') as db:
                    db.execute('UPDATE core_mutation_journal SET '+column+'=? WHERE logical_id=?', (value, refs['fixture_save']['logical_id']))
                with self.assertRaises(CoreCensusError):
                    validate_core_census(**args)

    def test_source_metadata_cannot_replace_fixed_response_or_request(self):
        for role in ('fixture_save', 'fixture_policy', 'fixture_delete'):
            with self.subTest(role=role), tempfile.TemporaryDirectory() as directory:
                args, _, _ = make(Path(directory)); del args['manifest']['fixedCoreCalls'][role]
                with self.assertRaisesRegex(CoreCensusError, 'three_actual_fixed'):
                    validate_core_census(**args)


if __name__ == '__main__':
    unittest.main()
