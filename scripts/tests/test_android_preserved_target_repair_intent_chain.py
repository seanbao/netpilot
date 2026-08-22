"""Synthetic component fixtures encoded with the real frozen descriptor, no protoc."""
import copy
import hashlib
from pathlib import Path
import struct
import unittest

from scripts.android_preserved_target_repair_retention import (
    MODES, TargetRepairIntentError, validate_raw_intent_chain,
)
from scripts.targetlab.verify_scoped_authority_fair20_report import Protocol, go_json, wire

ROOT = Path(__file__).resolve().parents[2]
PROTOCOL = Protocol((ROOT/'contracts/netpilot/v1/schema.pb').read_bytes())
PROFILE = 'synthetic-new-owned-profile'
TARGET = {'kind': 'domain', 'value': 'repair.example', 'port': 443, 'protocol': 'tcp', 'family': 'any'}


def vi(value):
    out = bytearray()
    while value > 127:
        out.append(value & 127 | 128)
        value >>= 7
    out.append(value)
    return bytes(out)


def field(number, value):
    if isinstance(value, int):
        return vi(number << 3)+vi(value)
    if isinstance(value, str):
        value = value.encode()
    return vi(number << 3 | 2)+vi(len(value))+value


def encode(name, value):
    fields = PROTOCOL.messages['netpilot.v1.'+name]
    result = b''
    for number, definition in sorted(fields.items()):
        if definition['name'] not in value:
            continue
        item = value[definition['name']]
        for entry in item if definition['label'] == 3 else [item]:
            if definition['type'] == 11:
                entry = encode(definition['target'].removeprefix('netpilot.v1.'), entry)
            result += field(number, entry)
    return result


def envelope_payload(payload):
    return struct.pack('>II', 0x4e505431, len(payload))+hashlib.sha256(payload).digest()+payload


def envelope(record, semantic=None):
    if semantic is None:
        return envelope_payload(encode('TargetOperationIntentDiskRecord', record))
    snapshot = field(1, record['snapshot']['revision'])+field(2, semantic)
    return envelope_payload(field(1, 1)+field(2, snapshot)+field(3, record['previous_revision']))


def tombstone(revision, previous, intent_id='toi1_'+'e'*32, sha='sha256:'+'f'*64):
    return {'schema_version': 1, 'snapshot': {'revision': revision}, 'previous_revision': previous,
            'deleted_intent_id': intent_id, 'deleted_intent_sha256': sha}


def fixture(mode, present=False):
    previous = 'pti1_'+'a'*32 if present else 'pti1_empty'
    before = envelope(tombstone(previous, 'pti1_'+'b'*32)) if present else None
    baseline = encode('TargetOperationIntentSnapshot', {'revision': previous})
    verification = {'ticket': {'verification_id': 'synthetic-original-native-ticket'}, 'profile_id': PROFILE,
                    'target': copy.deepcopy(TARGET), 'scoped_capture_reference': 'synthetic-capture',
                    'scoped_selected_candidate_reference': 'synthetic-selected'}
    command_apply = {'profile_id': PROFILE, 'preview_id': 'synthetic-preview', 'preview_sha256': 'sha256:'+'1'*64}
    command_revoke = {'profile_id': PROFILE, 'record_id': 'synthetic-owned-record',
                      'expected_record_revision': 1, 'expected_record_sha256': 'sha256:'+'2'*64}
    if mode == 'temporary_ui':
        command_apply['expected_slot_revision'] = 'sha256:'+'3'*64
        command_revoke['expected_slot_revision'] = 'sha256:'+'4'*64
        context = {'grant': {'profile_id': PROFILE}, 'target': copy.deepcopy(TARGET), 'capture_reference': 'synthetic-capture'}
        contexts = [{'reviewed_scoped_context': copy.deepcopy(context)} for _ in range(2)]
    else:
        command_apply.update(expected_collection_revision='sha256:'+'3'*64,
                             acknowledge_expanded_scope=False, acknowledge_priority=False, acknowledge_persistent=True)
        command_revoke['expected_collection_revision'] = 'sha256:'+'4'*64
        context = {'profile_id': PROFILE, 'scope': {'domains': ['repair.example']},
                   'evidence': {'comparison_reference': 'synthetic-original-native-ticket', 'target': copy.deepcopy(TARGET)}}
        contexts = [{'scoped': copy.deepcopy(context)} for _ in range(2)]
    pending = [verification]
    for index, (command, context, definition) in enumerate(zip((command_apply, command_revoke), contexts, MODES[mode][1:]), 1):
        payload = go_json(PROTOCOL.canonical_mutation(definition[2], command), sort=True)
        ref = {'logical_id': f'm1:{1000+index}:{2000+index}:'+'0'*31+str(index), 'operation': definition[3],
               'payload_fingerprint': 'sha256:'+hashlib.sha256(payload).hexdigest(),
               'created_unix_ms': 1000+index, 'expires_unix_ms': 2000+index}
        pending.append({'command': command, 'mutation_ref': ref, **context})
    records = []
    for phase, (definition, value) in enumerate(zip(MODES[mode], pending)):
        intent = {'intent_id': 'toi1_'+str(phase+1)*32, 'created_unix_ms': 1000+phase,
                  'profile_display_name': 'Synthetic fixture, not production evidence', definition[0]: value}
        create_revision, delete_revision = ('pti1_'+f'{phase*2+i:032x}' for i in (1, 2))
        create = {'schema_version': 1, 'snapshot': {'revision': create_revision, 'intent': intent}, 'previous_revision': previous}
        semantic = encode('TargetOperationIntent', intent)
        records += [create, tombstone(delete_revision, create_revision, intent['intent_id'], 'sha256:'+hashlib.sha256(semantic).hexdigest())]
        previous = delete_revision
    return {'mode': mode, 'profile_id': PROFILE, 'target': copy.deepcopy(TARGET), 'before_snapshot': baseline,
            'before_file': before, 'captures': [envelope(r) for r in records], 'after_file': envelope(records[-1]),
            'expected_intents': tuple(encode('TargetOperationIntent', row['snapshot']['intent']) for row in records[::2]),
            '_records': records, '_pending': pending}


def rebuild(f, refresh_delete_hashes=True):
    if refresh_delete_hashes:
        for i in (0, 2, 4):
            intent = f['_records'][i]['snapshot']['intent']
            f['_records'][i+1]['deleted_intent_sha256'] = 'sha256:'+hashlib.sha256(encode('TargetOperationIntent', intent)).hexdigest()
    f['captures'] = [envelope(row) for row in f['_records']]
    f['after_file'] = f['captures'][-1]


def verify(f):
    return validate_raw_intent_chain(protocol=PROTOCOL, **{k: v for k, v in f.items() if not k.startswith('_')})


class RawTargetRepairChainTest(unittest.TestCase):
    def test_current_real_descriptor_is_required(self):
        changed = copy.copy(PROTOCOL)
        changed.fingerprint = 'sha256:'+'0'*64
        f = fixture('temporary_ui')
        with self.assertRaisesRegex(TargetRepairIntentError, 'exact_current_descriptor'):
            validate_raw_intent_chain(protocol=changed, **{k: v for k, v in f.items() if not k.startswith('_')})

    def test_both_modes_absent_and_present_original_empty_slot(self):
        for mode in MODES:
            for present in (False, True):
                with self.subTest(mode=mode, present=present):
                    receipt = verify(fixture(mode, present))
                    self.assertTrue(receipt['raw_chain_validated'])
                    self.assertEqual(receipt['capture_count'], 6)
                    self.assertFalse(receipt['whole_retention_pass'])
                    self.assertFalse(receipt['native_terminal_checked'])
                    self.assertFalse(receipt['SQLite_census_checked'])
                    self.assertNotIn('ref', receipt['operations'][0])

    def test_every_missing_record_and_extra_record_rejected(self):
        for mode in MODES:
            for i in range(6):
                f = fixture(mode); del f['captures'][i]
                with self.subTest(mode=mode, missing=i), self.assertRaisesRegex(TargetRepairIntentError, 'exact_six'):
                    verify(f)
            f = fixture(mode); f['captures'].append(f['captures'][-1])
            with self.assertRaises(TargetRepairIntentError):
                verify(f)

    def test_reordered_operations_and_same_counts_wrong_mode_rejected(self):
        for mode in MODES:
            f = fixture(mode); f['captures'][2:6] = f['captures'][4:6]+f['captures'][2:4]; f['after_file'] = f['captures'][-1]
            with self.assertRaises(TargetRepairIntentError):
                verify(f)
        f = fixture('temporary_ui'); f['mode'] = 'persistent_ui'
        with self.assertRaises(TargetRepairIntentError):
            verify(f)

    def test_magic_length_payload_SHA_and_truncation_rejected(self):
        f = fixture('temporary_ui'); original = f['captures'][0]
        for changed in (b'bad!'+original[4:], original[:4]+struct.pack('>I', 1)+original[8:],
                        original[:8]+b'0'*32+original[40:], original[:39]):
            f['captures'][0] = changed
            with self.assertRaises(TargetRepairIntentError):
                verify(f)

    def test_unknown_and_duplicate_fields_at_envelope_and_nested_intent_rejected(self):
        for nested in (False, True):
            for duplicate in (False, True):
                f = fixture('temporary_ui')
                if nested:
                    semantic = encode('TargetOperationIntent', f['_records'][0]['snapshot']['intent'])
                    semantic += field(1 if duplicate else 99, 'unreviewed')
                    f['captures'][0] = envelope(f['_records'][0], semantic)
                else:
                    f['captures'][0] = envelope_payload(f['captures'][0][40:]+field(1 if duplicate else 99, 1))
                with self.subTest(nested=nested, duplicate=duplicate), self.assertRaisesRegex(TargetRepairIntentError, 'invalid_current_protobuf'):
                    verify(f)

    def test_conflicting_oneof_is_rejected(self):
        f = fixture('temporary_ui'); intent = f['_records'][0]['snapshot']['intent']
        semantic = encode('TargetOperationIntent', intent)+field(12, encode('PendingTemporaryTargetRouteApplyIntent', f['_pending'][1]))
        f['captures'][0] = envelope(f['_records'][0], semantic)
        with self.assertRaisesRegex(TargetRepairIntentError, 'invalid_current_protobuf'):
            verify(f)

    def test_previous_revision_gap_and_ABA_rejected(self):
        for index in range(6):
            f = fixture('persistent_ui'); f['_records'][index]['previous_revision'] = 'pti1_'+'e'*32; rebuild(f)
            with self.assertRaises(TargetRepairIntentError):
                verify(f)
        f = fixture('persistent_ui'); f['_records'][3]['snapshot']['revision'] = f['_records'][0]['snapshot']['revision']; rebuild(f)
        with self.assertRaises(TargetRepairIntentError):
            verify(f)

    def test_duplicate_intent_ID_and_wrong_Delete_ID_or_hash_rejected(self):
        for part in ('duplicate', 'delete_id', 'delete_hash'):
            f = fixture('temporary_ui')
            if part == 'duplicate':
                f['_records'][2]['snapshot']['intent']['intent_id'] = f['_records'][0]['snapshot']['intent']['intent_id']
                f['_records'][3]['deleted_intent_id'] = f['_records'][0]['snapshot']['intent']['intent_id']
            elif part == 'delete_id':
                f['_records'][1]['deleted_intent_id'] = 'toi1_'+'e'*32
            else:
                f['_records'][1]['deleted_intent_sha256'] = 'sha256:'+'e'*64
            rebuild(f, refresh_delete_hashes=part != 'delete_hash')
            with self.assertRaises(TargetRepairIntentError):
                verify(f)

    def test_foreign_profile_and_same_profile_foreign_target_rejected(self):
        for mode in MODES:
            for part in ('profile', 'target'):
                f = fixture(mode); pending = f['_pending'][1]
                if part == 'profile':
                    pending['command']['profile_id'] = 'foreign-profile'
                elif mode == 'temporary_ui':
                    pending['reviewed_scoped_context']['target']['value'] = 'foreign.example'
                else:
                    pending['scoped']['evidence']['target']['value'] = 'foreign.example'
                # Match expected observations too: explicit profile/target binding must still reject.
                f['expected_intents'] = tuple(encode('TargetOperationIntent', row['snapshot']['intent']) for row in f['_records'][::2])
                rebuild(f)
                with self.subTest(mode=mode, part=part), self.assertRaises(TargetRepairIntentError):
                    verify(f)

    def test_changed_original_ticket_or_mutation_ref_rejected(self):
        for part in ('ticket', 'ref'):
            f = fixture('persistent_ui')
            if part == 'ticket':
                f['_pending'][0]['ticket']['verification_id'] = 'later-ticket'
            else:
                f['_pending'][1]['mutation_ref']['logical_id'] = 'later-ref'
            rebuild(f)
            with self.assertRaisesRegex(TargetRepairIntentError, 'original_typed_intent'):
                verify(f)

    def test_all_target_dimensions_are_bound_even_when_original_observation_is_changed(self):
        for mode in MODES:
            for key, value in (('kind', 'address'), ('value', 'foreign.example'), ('port', 444),
                               ('protocol', 'udp'), ('family', 'ipv6')):
                f = fixture(mode)
                pending = f['_pending'][1]
                target = pending['reviewed_scoped_context']['target'] if mode == 'temporary_ui' else pending['scoped']['evidence']['target']
                target[key] = value
                f['expected_intents'] = tuple(encode('TargetOperationIntent', row['snapshot']['intent']) for row in f['_records'][::2])
                rebuild(f)
                with self.subTest(mode=mode, dimension=key), self.assertRaisesRegex(TargetRepairIntentError, 'mutation_reviewed_target'):
                    verify(f)

    def test_wrong_operation_fingerprint_and_optional_false_presence_rejected(self):
        for part in ('operation', 'fingerprint', 'optional_false'):
            f = fixture('persistent_ui'); pending = f['_pending'][1]
            if part == 'operation':
                pending['mutation_ref']['operation'] = 153
            elif part == 'fingerprint':
                pending['mutation_ref']['payload_fingerprint'] = 'sha256:'+'e'*64
            else:
                del pending['command']['acknowledge_priority']
            f['expected_intents'] = tuple(encode('TargetOperationIntent', row['snapshot']['intent']) for row in f['_records'][::2])
            rebuild(f)
            with self.assertRaises(TargetRepairIntentError):
                verify(f)

    def test_noncanonical_inner_intent_cannot_be_authorized_by_either_delete_hash(self):
        for mode in MODES:
            for use_raw_hash in (False, True):
                f = fixture(mode); intent = f['_records'][0]['snapshot']['intent']
                canonical = encode('TargetOperationIntent', intent)
                reordered = b''.join(field(n, value) for n, kind, value in reversed(list(wire(canonical))))
                self.assertNotEqual(canonical, reordered)
                self.assertEqual(PROTOCOL.decode('TargetOperationIntent', canonical), PROTOCOL.decode('TargetOperationIntent', reordered))
                f['captures'][0] = envelope(f['_records'][0], reordered)
                if use_raw_hash:
                    f['_records'][1]['deleted_intent_sha256'] = 'sha256:'+hashlib.sha256(reordered).hexdigest()
                    f['captures'][1] = envelope(f['_records'][1])
                with self.subTest(mode=mode, raw_hash=use_raw_hash), self.assertRaisesRegex(TargetRepairIntentError, 'original_typed_intent_bytes'):
                    verify(f)

    def test_original_full_intent_ID_and_creation_time_are_bound(self):
        for key, value in (('intent_id', 'toi1_'+'d'*32), ('created_unix_ms', 123456)):
            f = fixture('temporary_ui'); f['_records'][2]['snapshot']['intent'][key] = value
            if key == 'intent_id':
                f['_records'][3]['deleted_intent_id'] = value
            rebuild(f)
            with self.assertRaisesRegex(TargetRepairIntentError, 'original_typed_intent_bytes'):
                verify(f)

    def test_disk_envelope_over_40KiB_is_rejected(self):
        f = fixture('persistent_ui')
        f['captures'][0] += b'x'*(40*1024+1-len(f['captures'][0]))
        with self.assertRaisesRegex(TargetRepairIntentError, 'disk_record_bound'):
            verify(f)

    def test_final_raw_file_must_equal_last_original_capture(self):
        f = fixture('temporary_ui'); f['after_file'] = f['captures'][3]
        with self.assertRaisesRegex(TargetRepairIntentError, 'final_raw_file'):
            verify(f)

    def test_before_nonempty_absence_revision_mismatch_and_corrupt_file_rejected(self):
        f = fixture('persistent_ui'); f['before_snapshot'] = encode('TargetOperationIntentSnapshot', {'revision': 'pti1_'+'a'*32})
        with self.assertRaises(TargetRepairIntentError):
            verify(f)
        f = fixture('temporary_ui', True); f['before_file'] = f['captures'][0]
        with self.assertRaises(TargetRepairIntentError):
            verify(f)


if __name__ == '__main__':
    unittest.main()
