"""Tiny local SQLite/archive identity and strict-leaf diagnostics, no device proof."""
import copy
import hashlib
import json
from pathlib import Path
import shutil
import sqlite3
import tarfile
import tempfile
import unittest

from scripts.android_preserved_target_repair_retention import (
    TargetRepairArchiveError, checked_target_repair_archives, original_strict_leaf_diagnostics,
)
from scripts.android_upgrade_retention import RetentionError, archive_identity
from scripts.tests.test_android_upgrade_retention import create_snapshot, evidence

APK = 'a'*64
RUN = '1'*32


def encoded(value):
    return json.dumps(value, sort_keys=True, separators=(',', ':')).encode()


def identity(raw):
    return {'sha256': hashlib.sha256(raw).hexdigest(), 'size_bytes': len(raw)}


class ArchiveStrictComponentTest(unittest.TestCase):
    def test_missing_projection_keys_are_never_None_equals_None_protection_success(self):
        result=original_strict_leaf_diagnostics({}, {}, APK)
        self.assertFalse(result['exact_configuration_and_selection'])
        self.assertFalse(result['exact_final_profile_rule_cardinality'])
        self.assertEqual(result['original_strict_runtime_retention']['status'],'failed')

    def make(self, root, mutate=None):
        roots = [root/'before-root', root/'after-root']
        for item in roots:
            create_snapshot(item)
        if mutate:
            mutate(*roots)
        archives, snapshots, raw = [], [], []
        for name, item in zip(('before', 'after'), roots):
            path = root/(name+'.tar')
            with tarfile.open(path, 'w') as output:
                output.add(item/'no_backup', arcname='no_backup')
            self.assertLess(path.stat().st_size, 1024*1024, 'only tiny synthetic archives are permitted in this unit')
            snapshot = evidence(item, APK)
            snapshot['private_archive'] = archive_identity(path)
            archives.append(path); snapshots.append(snapshot); raw.append(encoded(snapshot))
        producer = encoded({'schema': 'netpilot.preserved-target-repair.manifest.v1',
                            'run': RUN, 'mode': 'temporary_ui', 'synthetic_fixture_only': True})
        index = {'schema': 'netpilot.target-repair-archive-index.v1', 'run': RUN,
                 'mode': 'temporary_ui', 'serial': 'mock-device', 'appApkSha256': APK,
                 'producerManifest': identity(producer), 'beforeProjection': identity(raw[0]),
                 'afterProjection': identity(raw[1]), 'beforeArchive': archive_identity(archives[0]),
                 'afterArchive': archive_identity(archives[1])}
        args = {'index_raw': encoded(index), 'producer_raw': producer, 'before_json_raw': raw[0],
                'after_json_raw': raw[1], 'before_archive': archives[0], 'after_archive': archives[1],
                'run': RUN, 'mode': 'temporary_ui', 'apk_sha256': APK, 'serial': 'mock-device'}
        return args, index, roots, snapshots

    def test_actual_sqlite_projection_roundtrip_and_caller_input_immutability(self):
        with tempfile.TemporaryDirectory() as directory:
            args, _, _, snapshots = self.make(Path(directory))
            original = copy.deepcopy(snapshots)
            with checked_target_repair_archives(**args) as pair:
                self.assertEqual(pair.before, snapshots[0])
                self.assertEqual(pair.after, snapshots[1])
                result = original_strict_leaf_diagnostics(pair.before, pair.after, APK)
                self.assertEqual(result['original_strict_runtime_retention']['status'], 'passed')
                self.assertEqual(result['diagnostic_non_intent_original_strict']['status'], 'passed')
                self.assertTrue(result['exact_configuration_and_selection'])
                self.assertFalse(result['private_intent_transition_authorized'])
                self.assertFalse(result['whole_retention_pass'])
                self.assertFalse(pair.identity_receipt['capture_coherence_proved'])
            self.assertEqual(original, snapshots)

    def test_wrong_run_mode_artifact_device_or_original_manifest_bytes_rejected(self):
        for key, value in (('run', '2'*32), ('mode', 'persistent_ui'), ('apk_sha256', 'b'*64),
                           ('serial', 'other-device'), ('producer_raw', b'{}')):
            with self.subTest(key=key), tempfile.TemporaryDirectory() as directory:
                args, _, _, _ = self.make(Path(directory)); args[key] = value
                with self.assertRaises(TargetRepairArchiveError):
                    with checked_target_repair_archives(**args):
                        self.fail('wrong source entered archive context')

    def test_changed_archive_or_projection_bytes_rejected(self):
        for part in ('archive', 'projection'):
            with self.subTest(part=part), tempfile.TemporaryDirectory() as directory:
                args, _, _, _ = self.make(Path(directory))
                if part == 'archive':
                    with args['after_archive'].open('ab') as stream:
                        stream.write(b'changed-original-TAR')
                else:
                    args['after_json_raw'] += b' '
                with self.assertRaises(TargetRepairArchiveError):
                    with checked_target_repair_archives(**args):
                        self.fail('changed source entered context')

    def test_recomputed_index_cannot_hide_changed_JSON_or_missing_projection_fields(self):
        for part in ('field', 'missing', 'extra'):
            with self.subTest(part=part), tempfile.TemporaryDirectory() as directory:
                args, index, _, _ = self.make(Path(directory)); saved = json.loads(args['after_json_raw'])
                if part == 'field':
                    saved['preferences_sha256'] = 'forged'
                elif part == 'missing':
                    del saved['protected_authority']
                else:
                    saved['producer_says_passed'] = True
                args['after_json_raw'] = encoded(saved); index['afterProjection'] = identity(args['after_json_raw'])
                args['index_raw'] = encoded(index)
                with self.assertRaises(TargetRepairArchiveError):
                    with checked_target_repair_archives(**args):
                        self.fail('fake JSON projected data entered context')

    def test_old_archive_with_rebound_top_level_identity_still_fails_real_projection(self):
        def change(before, after):
            (after/'no_backup/netpilot-target-intent/intent.pb').write_bytes(b'new-owned-slot-artifact-not-a-raw6-proof')
        with tempfile.TemporaryDirectory() as directory:
            args, index, _, _ = self.make(Path(directory), change)
            shutil.copyfile(args['before_archive'], args['after_archive'])
            saved = json.loads(args['after_json_raw']); saved['private_archive'] = archive_identity(args['after_archive'])
            args['after_json_raw'] = encoded(saved); index['afterArchive'] = saved['private_archive']
            index['afterProjection'] = identity(args['after_json_raw']); args['index_raw'] = encoded(index)
            with self.assertRaisesRegex(TargetRepairArchiveError, 'original_archive_projection'):
                with checked_target_repair_archives(**args):
                    self.fail('old archive replaced actual after data')

    def test_index_unknown_claim_and_duplicate_JSON_keys_are_rejected(self):
        for part in ('claim', 'duplicate'):
            with self.subTest(part=part), tempfile.TemporaryDirectory() as directory:
                args, index, _, _ = self.make(Path(directory))
                if part == 'claim':
                    index['coherent_because_producer_says_so'] = True; args['index_raw'] = encoded(index)
                else:
                    args['index_raw'] = args['index_raw'][:-1]+b',"run":"'+RUN.encode()+b'"}'
                with self.assertRaises(TargetRepairArchiveError):
                    with checked_target_repair_archives(**args):
                        self.fail('self report or duplicate key accepted')

    def test_strict_private_document_failure_is_preserved_and_never_authorizes_transition(self):
        def change(before, after):
            (after/'no_backup/netpilot-target-intent/intent.pb').write_bytes(b'owned-slot-change-not-a-full-proof')
        with tempfile.TemporaryDirectory() as directory:
            args, _, _, _ = self.make(Path(directory), change)
            with checked_target_repair_archives(**args) as pair:
                original = copy.deepcopy((pair.before, pair.after))
                result = original_strict_leaf_diagnostics(pair.before, pair.after, APK)
                self.assertEqual(result['original_strict_runtime_retention'],
                                 {'status': 'failed', 'failure': 'upgrade did not retain private_documents'})
                self.assertEqual(result['diagnostic_non_intent_original_strict']['status'], 'passed')
                self.assertFalse(result['private_intent_transition_authorized'])
                self.assertFalse(result['whole_retention_pass'])
                self.assertEqual(original, (pair.before, pair.after))

    def test_private_intent_error_does_not_mask_real_SQLite_original_data_losses(self):
        for part in ('updated_at', 'preference', 'history', 'authority'):
            def change(before, after):
                (after/'no_backup/netpilot-target-intent/intent.pb').write_bytes(b'changed-intent')
                if part == 'preference':
                    with sqlite3.connect(after/'no_backup/netpilot-platform-state-v1.db') as db:
                        db.execute("UPDATE platform_preferences SET language_tag='en'")
                elif part == 'history':
                    with sqlite3.connect(after/'no_backup/netpilot/netpilot-runtime-history.sqlite3') as db:
                        db.execute('DELETE FROM runtime_history_changes')
                else:
                    with sqlite3.connect(after/'no_backup/netpilot/netpilot-runtime-history.sqlite3') as db:
                        business = json.loads(db.execute('SELECT payload FROM core_business_state').fetchone()[0])
                        if part == 'updated_at':
                            business['profiles']['p']['updated_at'] += 1
                        else:
                            business['enhancement_grants']['slots'][0]['record']['permissions']['direct_to_proxy'] = True
                        db.execute('UPDATE core_business_state SET payload=?', (encoded(business),))
            with self.subTest(loss=part), tempfile.TemporaryDirectory() as directory:
                args, _, _, _ = self.make(Path(directory), change)
                with checked_target_repair_archives(**args) as pair:
                    result = original_strict_leaf_diagnostics(pair.before, pair.after, APK)
                    self.assertEqual(result['original_strict_runtime_retention']['failure'],
                                     'upgrade did not retain preferences_sha256' if part == 'preference' else
                                     'upgrade did not retain private_documents')
                    self.assertEqual(result['diagnostic_non_intent_original_strict']['status'], 'failed')
                    self.assertFalse(result['whole_retention_pass'])
                    if part == 'updated_at':
                        self.assertFalse(result['exact_configuration_and_selection'])

    def test_draft_absent_to_zero_is_not_waived_and_present_zero_can_stay_identical(self):
        for absent in (True, False):
            def change(before, after):
                draft = 'no_backup/netpilot-rule-drafts/documents.pb'
                if absent:
                    (before/draft).unlink()
                else:
                    (before/draft).write_bytes(b'')
                (after/draft).write_bytes(b'')
                (after/'no_backup/netpilot-target-intent/intent.pb').write_bytes(b'changed-intent')
            with self.subTest(before_absent=absent), tempfile.TemporaryDirectory() as directory:
                args, _, _, _ = self.make(Path(directory), change)
                with checked_target_repair_archives(**args) as pair:
                    result = original_strict_leaf_diagnostics(pair.before, pair.after, APK)
                    self.assertEqual(result['diagnostic_non_intent_original_strict']['status'], 'failed' if absent else 'passed')
                    self.assertFalse(result['whole_retention_pass'])


if __name__ == '__main__':
    unittest.main()
