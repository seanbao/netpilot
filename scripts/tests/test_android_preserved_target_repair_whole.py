"""Synthetic whole data integrations; real SQLite/wire/leaves, no actual device/H0."""
from pathlib import Path
import json
import sqlite3
from unittest import mock
import tempfile
import unittest

from scripts import android_preserved_target_repair_retention as W
from scripts.tests.target_whole_fixture import create, after_tree, rebind_after_fixture, mutate_bound_flow


class WholeTargetRepairTest(unittest.TestCase):
    def test_complete_temporary_UI_actual_SQLite_raw_and_native_leaf_join(self):
        with tempfile.TemporaryDirectory() as directory:
            args=create(Path(directory),'temporary_ui')
            result=W.verify_preserved_target_case(**args)
            self.assertTrue(result['whole_retention_pass'])
            self.assertEqual(result['case'],'temporary_ui')

    def test_complete_persistent_UI_actual_SQLite_raw_and_native_leaf_join(self):
        with tempfile.TemporaryDirectory() as directory:
            result=W.verify_preserved_target_case(**create(Path(directory),'persistent_ui'))
            self.assertTrue(result['whole_retention_pass'])
            self.assertEqual(result['case'],'persistent_ui')
            json.dumps(result,allow_nan=False)

    def test_complete_API_expiry_uses_unchanged_pending_and_real_native_timing_join(self):
        with tempfile.TemporaryDirectory() as directory:
            result=W.verify_preserved_target_case(**create(Path(directory),'temporary_api_expiry'))
            self.assertTrue(result['whole_retention_pass'])
            self.assertEqual(result['original_strict_runtime_retention']['status'],'passed')
            self.assertTrue(result['rawIntent']['API_original_pending_bytes_and_typed_revision_unchanged'])
            json.dumps(result,allow_nan=False)

    def test_missing_original_capture_index_rejects_before_any_whole_verdict(self):
        with tempfile.TemporaryDirectory() as directory:
            args=create(Path(directory),'temporary_ui');(args['out_dir']/'.private/before-capture-index.json').unlink()
            with self.assertRaises(FileNotFoundError):W.verify_preserved_target_case(**args)

    def test_missing_raw_original_cannot_be_replaced_by_producer_pass_flags(self):
        with tempfile.TemporaryDirectory() as directory:
            args=create(Path(directory),'temporary_ui');folder=after_tree(args)/'no_backup/preserved-target-repair'/args['binding']['run']
            manifest=json.loads((folder/'manifest.json').read_bytes());(folder/manifest['intentCaptureRecords'][2]['name']).unlink()
            manifest.update(rawIntentCaptureValidated=True,wholeRetentionPassed=True);(folder/'manifest.json').write_text(json.dumps(manifest));rebind_after_fixture(args)
            with self.assertRaises(FileNotFoundError):W.verify_preserved_target_case(**args)

    def test_same_count_foreign_Core_ID_rejected_in_complete_join(self):
        with tempfile.TemporaryDirectory() as directory:
            args=create(Path(directory),'temporary_ui')
            with sqlite3.connect(after_tree(args)/'no_backup/netpilot/netpilot-runtime-history.sqlite3') as db:
                db.execute("UPDATE core_mutation_journal SET logical_id='foreign-same-count' WHERE operation='upsert_runtime_policy'")
            rebind_after_fixture(args)
            with self.assertRaisesRegex(ValueError,'Core_census'):W.verify_preserved_target_case(**args)

    def test_original_UpdatedAt_loss_is_not_hidden_behind_owned_intent_delta(self):
        with tempfile.TemporaryDirectory() as directory:
            args=create(Path(directory),'persistent_ui')
            with sqlite3.connect(after_tree(args)/'no_backup/netpilot/netpilot-runtime-history.sqlite3') as db:
                business=json.loads(db.execute('SELECT payload FROM core_business_state').fetchone()[0]);business['profiles']['p']['updated_at']+=1
                db.execute('UPDATE core_business_state SET payload=?',(json.dumps(business).encode(),))
            rebind_after_fixture(args)
            with self.assertRaisesRegex(ValueError,'original_userdata_protection'):W.verify_preserved_target_case(**args)

    def test_later_stopped_owner_in_actual_SQL_cannot_be_adopted(self):
        with tempfile.TemporaryDirectory() as directory:
            args=create(Path(directory),'temporary_ui')
            with sqlite3.connect(after_tree(args)/'no_backup/netpilot-platform-state-v1.db') as db:
                db.execute("UPDATE tunnel_session SET token=?",('f'*64,))
            rebind_after_fixture(args)
            with self.assertRaises(ValueError):W.verify_preserved_target_case(**args)

    def test_original_after_TAR_report_is_required_not_only_external_hashed_copy(self):
        with tempfile.TemporaryDirectory() as directory:
            args=create(Path(directory),'temporary_ui');folder=after_tree(args)/'no_backup/preserved-target-repair'/args['binding']['run']
            manifest=json.loads((folder/'manifest.json').read_bytes());(folder/manifest['finalOuterReport']['name']).write_bytes(b'{}');rebind_after_fixture(args)
            with self.assertRaisesRegex(ValueError,'file_identity'):W.verify_preserved_target_case(**args)

    def test_missing_actual_API_monotonic_timing_does_not_borrow_UI_or_pass_label(self):
        with tempfile.TemporaryDirectory() as directory:
            args=create(Path(directory),'temporary_api_expiry');mutate_bound_flow(args,lambda flow:flow.pop('expiry_timing'))
            with self.assertRaises(ValueError):W.verify_preserved_target_case(**args)

    def test_original_inputs_are_rechecked_after_computed_native_join(self):
        from scripts import android_preserved_target_repair_native as native
        with tempfile.TemporaryDirectory() as directory:
            args=create(Path(directory),'temporary_ui');real=native.validate_target_repair_native
            def changed(**kwargs):
                result=real(**kwargs);args['actual_report'].write_bytes(b'changed-after-original-join');return result
            with mock.patch.object(native,'validate_target_repair_native',side_effect=changed),self.assertRaisesRegex(ValueError,'whole_input_changed'):
                W.verify_preserved_target_case(**args)

    def test_failed_readonly_verification_can_retry_without_overwriting_original_attempt(self):
        with tempfile.TemporaryDirectory() as directory:
            args=create(Path(directory),'temporary_ui');W.verify_preserved_target_case(**args);W.verify_preserved_target_case(**args)
            self.assertEqual(len(list((args['out_dir']/'.private').glob('target-whole-attempt-*'))),2)


if __name__=='__main__':unittest.main()
