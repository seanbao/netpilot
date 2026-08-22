"""Run the real public UI shell with host-only prerequisites and recorded fake ADB.

The shell is copied byte-for-byte into a temporary synthetic repo. Artifact,
host-gate and private-projection prerequisites are doubles; quiet orchestration
and every emitted ADB argv execute for real against the host fake. This is not
device acceptance and is deliberately separate from quiet-parser unit tests.
"""
import json
import os
from pathlib import Path
import subprocess
import sys
import tempfile
import unittest
from unittest.mock import patch


ROOT = Path(__file__).resolve().parents[2]


class AndroidPreservedUiQuietOrchestrationTest(unittest.TestCase):
    def scenario(self, directory, mode):
        root = Path(directory); repo = root/'repo'; scripts = repo/'scripts'; scripts.mkdir(parents=True)
        tools = root/'bin'; tools.mkdir()
        (scripts/'android-preserved-ui-authorization.sh').write_bytes(
            (ROOT/'scripts/android-preserved-ui-authorization.sh').read_bytes())
        (scripts/'env.sh').write_text('export PATH="$TEST_BIN:/usr/bin:/bin"\n')
        installed = scripts/'assert_android_installed_apk_contract.sh'
        installed.write_text('#!/bin/bash\nexit 0\n'); installed.chmod(0o755)
        inputs = []
        for name in ('app.apk', 'helper.apk', 'core.aar', 'build.txt', 'before.json', 'after.json', 'host.json'):
            p = root/name; p.write_bytes(b'{}'); inputs.append(p)
        wrapper = tools/'python3'
        wrapper.write_text(f'#!{sys.executable}\n'+'''import json, os, sys
from pathlib import Path
import subprocess
args = sys.argv[1:]
if args and args[0] in ('scripts/android_host_gate_evidence.py', 'scripts/android_debug_build_evidence.py',
                        'scripts/assert_android_device_ui_ready.py', 'scripts/android_preserved_ui_retention.py'):
    raise SystemExit(0)
if args and args[0] == 'scripts/android_upgrade_retention.py':
    output = Path(args[args.index('--out')+1]); output.write_text('{"profile_count":2}')
    if '--private-archive-out' in args:
        Path(args[args.index('--private-archive-out')+1]).write_bytes(b'HOST_ONLY_CAPTURE_DOUBLE')
    raise SystemExit(0)
if args and args[0] in ('scripts/android_instrumentation_quiet.py', 'scripts/android_preserved_ui_evidence.py'):
    args[0] = str(Path(os.environ['TEST_REAL_REPO'])/args[0])
    os.execv(sys.executable, [sys.executable]+args)
if args and args[0] == '-':
    body = sys.stdin.buffer.read()
    if b'from scripts.android_upgrade_retention import verify_retention' in body:
        raise SystemExit(0)
    done = subprocess.run([sys.executable]+args, input=body, check=False)
    raise SystemExit(done.returncode)
os.execv(sys.executable, [sys.executable]+args)
'''); wrapper.chmod(0o755)
        adb = tools/'adb'
        adb.write_text(f'#!{sys.executable}\n'+'''import io, json, os, sys, tarfile
from pathlib import Path
args = sys.argv[1:]
with Path(os.environ['TEST_ADB_CALLS']).open('a') as f: f.write(json.dumps(args)+'\\n')
mode = os.environ['TEST_MODE']; state_path = Path(os.environ['TEST_STATE'])
state = json.loads(state_path.read_text()) if state_path.exists() else {}
command = args[2:] if args[:1] == ['-s'] else args
active = mode == 'active-target' or (mode == 'cleanup-active' and state.get('journey'))
if command == ['shell', 'settings', 'get', 'system', 'font_scale']:
    print('1.0')
elif command == ['shell', 'dumpsys', 'activity', 'processes']:
    print('ACTIVITY MANAGER RUNNING PROCESSES (dumpsys activity processes)')
elif command == ['shell', 'pidof', 'app.netpilot.android']:
    if active: print('321'); raise SystemExit(0)
    raise SystemExit(1)
elif command == ['shell', 'ps', '-A', '-o', 'PID,NAME']:
    print('PID NAME\\n1 init')
    if mode == 'aux-target': print('322 app.netpilot.android:host-only-aux')
elif command == ['shell', 'dumpsys', 'activity', 'services', 'app.netpilot.android']:
    print('ACTIVITY MANAGER SERVICES (dumpsys activity services)\\n  (nothing)')
elif command == ['shell', 'dumpsys', 'connectivity']:
    print('Current Networks:\\n  NetworkAgentInfo{ ni{WIFI} network{101} nc{[ Transports: WIFI ]} }\\nRestrict background: false')
elif command[:3] == ['shell', 'am', 'instrument']:
    if active:
        print('HOST_ONLY: instrumentation would restart an existing target owner', file=sys.stderr)
        raise SystemExit(73)
    if 'netpilotPreservedUiPreflight' in command:
        print('INSTRUMENTATION_STATUS: netpilot_preserved_ui_preflight=passed')
        print('INSTRUMENTATION_STATUS: netpilot_preserved_vpn_permission=' +
              ('required' if mode == 'permission-required' else 'granted'))
        if mode == 'preflight-aborted': print('INSTRUMENTATION_ABORTED')
    elif 'netpilotPreservedUiScenario' in command:
        state['journey'] = True
        state['run'] = command[command.index('netpilotPreservedUiRun')+1]
        state['verified'] = mode not in ('workload-fail', 'incomplete-manifest') and not mode.startswith('workload-process-fail')
        state_path.write_text(json.dumps(state))
        if mode.startswith('workload-process-fail'):
            print('HOST_ONLY_PRIMARY_PROCESS_FAILURE', file=sys.stderr)
            raise SystemExit(73)
        if mode == 'workload-fail':
            print('INSTRUMENTATION_STATUS: stack=HOST_ONLY_PRIMARY_FAILURE\\n\\tSuppressed: HOST_ONLY_CLEANUP_FAILURE')
            print('FAILURES!!!\\nTests run: 1, Failures: 1\\nINSTRUMENTATION_CODE: -1')
            raise SystemExit(0)
        print('INSTRUMENTATION_STATUS: netpilot_preserved_ui_safe_slice=passed')
        print('INSTRUMENTATION_STATUS: netpilot_j3_cold_hot=open')
        if mode == 'journey-aborted': print('INSTRUMENTATION_ABORTED')
    elif 'netpilotPreservedUiVerifyCleaned' in command:
        if mode == 'readonly-fail':
            print('FAILURES!!!\\nTests run: 1, Failures: 1\\nINSTRUMENTATION_CODE: -1')
            raise SystemExit(0)
        print('INSTRUMENTATION_STATUS: netpilot_preserved_ui_cleaned_read_only=passed')
    elif 'netpilotPreservedUiCleanup' in command:
        state['verified'] = True; state_path.write_text(json.dumps(state))
    else:
        raise SystemExit('unexpected host-only instrumentation selector')
    print('OK (1 test)')
    if not (mode == 'missing-journey-terminal' and 'netpilotPreservedUiScenario' in command):
        print('INSTRUMENTATION_CODE: -1')
elif command[:4] == ['exec-out', 'run-as', 'app.netpilot.android', 'cat']:
    if not state.get('run'):
        raise SystemExit(1)
    print(json.dumps({'schema':'preserved-ui-v1', 'run':state['run'],
        'originalProfiles':['HOST_ONLY_PRIVATE_PROFILE'], 'cleanupVerified':state['verified'],
        'cleanupFailedSteps':[] if state['verified'] else [{'step':'HOST_ONLY_INCOMPLETE'}],
        'fullNativeResourceGateAccepted':False}))
elif command[:4] == ['exec-out', 'run-as', 'app.netpilot.android', 'tar']:
    if mode.endswith('diagnostic-fail'):
        print('HOST_ONLY_SECONDARY_TAR_FAILURE', file=sys.stderr)
        raise SystemExit(9)
    output = io.BytesIO()
    with tarfile.open(fileobj=output,mode='w') as archive:
        body=b'HOST_ONLY_UNSTABLE_DIAGNOSTIC'; member=tarfile.TarInfo('no_backup/host-only')
        member.size=len(body); archive.addfile(member,io.BytesIO(body))
    sys.stdout.buffer.write(output.getvalue())
else:
    raise SystemExit('unexpected host-only ADB arguments: '+repr(command))
'''); adb.chmod(0o755)
        calls = root/'adb-calls.jsonl'; out = root/'evidence'
        env = dict(os.environ, TEST_BIN=str(tools), TEST_REAL_REPO=str(ROOT), TEST_MODE=mode,
                   TEST_ADB_CALLS=str(calls), TEST_STATE=str(root/'device-state.json'),
                   PYTHONPATH=str(ROOT), PYTHONDONTWRITEBYTECODE='1', ADB_BIN=str(adb), ADB=str(adb))
        command = ['bash', str(scripts/'android-preserved-ui-authorization.sh'), '--serial', 'HOST_ONLY',
                   '--app-apk', str(inputs[0]), '--test-apk', str(inputs[1]), '--aar', str(inputs[2]),
                   '--build-evidence', str(inputs[3]), '--before-upgrade', str(inputs[4]),
                   '--after-upgrade', str(inputs[5]), '--host-gate-evidence', str(inputs[6]), '--out', str(out)]
        result = subprocess.run(command, cwd=repo, env=env, capture_output=True, text=True, timeout=30)
        recorded = [json.loads(line) for line in calls.read_text().splitlines()] if calls.exists() else []
        self.assertNotIn('HOST_ONLY_PRIVATE_PROFILE', result.stdout+result.stderr)
        return result, recorded, out

    @staticmethod
    def instruments(calls):
        return [row for row in calls if row[2:5] == ['shell', 'am', 'instrument']]

    def test_active_target_is_rejected_before_public_UI_launches_instrumentation(self):
        with tempfile.TemporaryDirectory() as directory:
            result, calls, _ = self.scenario(directory, 'active-target')
            self.assertNotEqual(0, result.returncode)
            self.assertEqual([], self.instruments(calls),
                             'public UI wrapper must reject the active target before am instrument')

    def test_auxiliary_target_process_is_rejected_before_public_UI_instrumentation(self):
        with tempfile.TemporaryDirectory() as directory:
            result, calls, _ = self.scenario(directory, 'aux-target')
            self.assertNotEqual(0, result.returncode)
            self.assertEqual([], self.instruments(calls))

    def test_missing_existing_VPN_permission_stops_before_capture_or_journey(self):
        with tempfile.TemporaryDirectory() as directory:
            result, calls, out = self.scenario(directory, 'permission-required')
            self.assertNotEqual(0, result.returncode)
            self.assertEqual(1, len(self.instruments(calls)))
            self.assertFalse((out/'before-ui-retention.json').exists())
            self.assertFalse(any('netpilotPreservedUiScenario' in row for row in calls))

    def test_failed_workload_never_launches_cleanup_or_verification_instrumentation(self):
        with tempfile.TemporaryDirectory() as directory:
            result, calls, out = self.scenario(directory, 'workload-fail')
            self.assertNotEqual(0, result.returncode)
            self.assertEqual(2, len(self.instruments(calls)))
            self.assertFalse(any('netpilotPreservedUiCleanup' in row or 'netpilotPreservedUiVerifyCleaned' in row for row in calls))
            self.assertTrue((out/'.private/failure-owned-manifest.json').is_file())
            self.assertTrue((out/'.private/failure-diagnostic/result.json').is_file())

    def test_active_later_owner_blocks_success_path_verification_before_restart(self):
        with tempfile.TemporaryDirectory() as directory:
            result, calls, _ = self.scenario(directory, 'cleanup-active')
            self.assertNotEqual(0, result.returncode)
            self.assertEqual(2, len(self.instruments(calls)))

    def test_incomplete_manifest_does_not_authorize_another_cleanup_mutation(self):
        with tempfile.TemporaryDirectory() as directory:
            result, calls, _ = self.scenario(directory, 'incomplete-manifest')
            self.assertNotEqual(0, result.returncode)
            self.assertEqual(2, len(self.instruments(calls)))
            self.assertFalse(any('netpilotPreservedUiCleanup' in row for row in calls))

    def test_failed_readonly_verification_is_not_replayed_by_EXIT_trap(self):
        with tempfile.TemporaryDirectory() as directory:
            result, calls, out = self.scenario(directory, 'readonly-fail')
            self.assertNotEqual(0, result.returncode)
            self.assertEqual(3, len(self.instruments(calls)))
            self.assertFalse((out/'after-ui-retention.json').exists())

    def test_quiet_completed_journey_keeps_three_guarded_instrumentations(self):
        with tempfile.TemporaryDirectory() as directory:
            result, calls, _ = self.scenario(directory, 'pass')
            self.assertEqual(0, result.returncode, result.stderr)
            self.assertEqual(3, len(self.instruments(calls)))
            self.assertFalse(any('netpilotPreservedUiCleanup' in row for row in calls))
            expected = [['shell', 'pidof', 'app.netpilot.android'],
                        ['shell', 'dumpsys', 'activity', 'processes'],
                        ['shell', 'ps', '-A', '-o', 'PID,NAME'],
                        ['shell', 'dumpsys', 'activity', 'services', 'app.netpilot.android'],
                        ['shell', 'dumpsys', 'connectivity']]
            for index, call in enumerate(calls):
                if call[2:5] == ['shell', 'am', 'instrument']:
                    self.assertEqual(expected, [item[2:] for item in calls[index-5:index]],
                                     'each actual instrumentation needs its own fresh five-read quiet guard')

    def test_inherited_adb_override_cannot_escape_the_host_fake(self):
        with tempfile.TemporaryDirectory() as directory, patch.dict(os.environ,
                {'ADB_BIN': '/HOST_ONLY_FORBIDDEN_ADB', 'ADB': '/HOST_ONLY_FORBIDDEN_ADB'}):
            result, calls, _ = self.scenario(directory, 'pass')
            self.assertEqual(0, result.returncode, result.stderr)
            self.assertEqual(3, len(self.instruments(calls)))

    def test_contradictory_failure_markers_and_unknown_terminal_do_not_reach_next_instrumentation(self):
        for mode, expected_calls in (('preflight-aborted', 1), ('journey-aborted', 2), ('missing-journey-terminal', 2)):
            with self.subTest(mode=mode), tempfile.TemporaryDirectory() as directory:
                result, calls, out = self.scenario(directory, mode)
                self.assertNotEqual(0, result.returncode)
                self.assertEqual(expected_calls, len(self.instruments(calls)))
                self.assertFalse((out/'after-ui-retention.json').exists())
                self.assertTrue((out/'.private/failure-diagnostic/result.json').is_file())

    def test_primary_process_exit_is_preserved_when_readonly_diagnostic_also_fails(self):
        with tempfile.TemporaryDirectory() as directory:
            result, calls, out = self.scenario(directory, 'workload-process-fail-diagnostic-fail')
            self.assertEqual(73, result.returncode)
            self.assertEqual(2, len(self.instruments(calls)))
            primary = json.loads((out/'.private/failure-primary.json').read_text())
            secondary = json.loads((out/'.private/failure-secondary.json').read_text())
            diagnostic = json.loads((out/'.private/failure-diagnostic/result.json').read_text())
            self.assertEqual(73, primary['original_exit_code'])
            self.assertNotEqual(0, secondary['readonly_unstable_TAR_exit_code'])
            self.assertEqual(9, diagnostic['exit_code'])
            self.assertFalse((out/'after-ui-retention.json').exists())


if __name__ == '__main__':
    unittest.main()
