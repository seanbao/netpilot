"""Actual unmodified CLI subprocess + complete data verifier, not stubwhole."""
import hashlib
import json
from pathlib import Path
import subprocess
import sys
import tempfile
import unittest

from scripts.tests.target_whole_fixture import create, js

ROOT=Path(__file__).resolve().parents[2]


def command(args):
    binding=Path(args['out_dir']).parent/'binding.json';binding.write_bytes(js(args['binding']))
    result=[sys.executable,'-I',str(ROOT/'scripts/android_preserved_target_case_verify.py'),
            '--case',args['case'],'--repo-root',str(ROOT),'--binding',str(binding),
            '--binding-sha256',hashlib.sha256(binding.read_bytes()).hexdigest()]
    for key in ('out_dir','before_projection','after_projection','before_archive','after_archive','workload_log','actual_report','peer_directory'):
        result += ['--'+key.replace('_','-'),str(args[key])]
    return result


class ActualWholeCliTest(unittest.TestCase):
    def test_three_complete_case_inputs_run_the_real_CLI_and_write_once(self):
        for case in ('temporary_ui','persistent_ui','temporary_api_expiry'):
            with self.subTest(case=case),tempfile.TemporaryDirectory() as directory:
                args=create(Path(directory),case);cmd=command(args)
                result=subprocess.run(cmd,cwd=ROOT,stdout=subprocess.PIPE,stderr=subprocess.PIPE,timeout=30)
                self.assertEqual(result.returncode,0,(result.stdout,result.stderr))
                path=args['out_dir']/'verified.json';original=path.read_bytes();receipt=json.loads(original)
                self.assertTrue(receipt['whole_retention_pass']);self.assertEqual(receipt['case'],case)
                self.assertIsInstance(receipt['original_strict_runtime_retention'],dict)
                again=subprocess.run(cmd,cwd=ROOT,stdout=subprocess.PIPE,stderr=subprocess.PIPE,timeout=30)
                self.assertEqual(again.returncode,1);self.assertEqual(path.read_bytes(),original)

    def test_missing_actual_original_data_never_writes_verified(self):
        with tempfile.TemporaryDirectory() as directory:
            args=create(Path(directory),'temporary_ui');cmd=command(args)
            (args['out_dir']/'.private/before-capture-index.json').unlink()
            result=subprocess.run(cmd,cwd=ROOT,stdout=subprocess.PIPE,stderr=subprocess.PIPE,timeout=30)
            self.assertEqual(result.returncode,1);self.assertFalse((args['out_dir']/'verified.json').exists())


if __name__=='__main__':unittest.main()
