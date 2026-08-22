"""Execute the real shell cleanup function against host-only adb/collector doubles."""
import json
import os
from pathlib import Path
import subprocess
import sys
import tempfile
import unittest


ROOT = Path(__file__).resolve().parents[2]
RUN = "1" * 32


class AndroidPreservedUiCleanupTest(unittest.TestCase):
    def scenario(self, directory, *, verified=True, mode="pass", wrong_run=False, trap_failure=False):
        directory = Path(directory)
        out = directory / "evidence"; out.mkdir(); (out / ".private").mkdir()
        tools = directory / "bin"; tools.mkdir()
        device = directory / "device-manifest.json"
        device.write_text(json.dumps({"schema": "preserved-ui-v1", "run": "2" * 32 if wrong_run else RUN,
            "originalProfiles": ["HOST_ONLY_PRIVATE_PROFILE"], "cleanupVerified": verified,
            "cleanupFailedSteps": [] if verified else [{"step": "HOST_ONLY_INCOMPLETE"}],
            "fullNativeResourceGateAccepted": False}))
        collector = tools / "python3"
        collector.write_text(f"#!{sys.executable}\n" + '''import json, os, sys
from pathlib import Path
if len(sys.argv) > 1 and sys.argv[1] == 'scripts/android_instrumentation_quiet.py':
    args = sys.argv[2:]
    output = Path(args[args.index('--out') + 1])
    output.mkdir()
    (output / 'result.json').write_text(json.dumps({'host_only_quiet_double': True}))
    if args[0] == 'assert' and os.environ['TEST_MODE'] == 'quiet-active':
        raise SystemExit(2)
    if args[0] == 'diagnostic' and os.environ['TEST_MODE'].endswith('diagnostic-fail'):
        raise SystemExit(9)
    raise SystemExit(0)
elif len(sys.argv) > 1 and sys.argv[1] == 'scripts/android_preserved_ui_evidence.py':
    sys.path.insert(0, os.environ['TEST_REPO'])
    from scripts.android_preserved_ui_evidence import validate_manifest
    args = sys.argv[2:]
    output = Path(args[args.index('--out') + 1])
    raw = Path(os.environ['TEST_DEVICE_MANIFEST']).read_bytes()
    fd = os.open(output, os.O_WRONLY | os.O_CREAT | os.O_EXCL, 0o600)
    with os.fdopen(fd, 'wb') as stream:
        stream.write(raw)
    try:
        receipt = validate_manifest(json.loads(raw), args[args.index('--run') + 1])
    except Exception:
        print('host-only incomplete manifest', file=sys.stderr)
        raise SystemExit(1)
    print(json.dumps(receipt))
else:
    os.execv(sys.executable, [sys.executable] + sys.argv[1:])
''')
        collector.chmod(0o755)
        adb = tools / "adb"
        adb.write_text(f"#!{sys.executable}\n" + '''import json, os, sys
from pathlib import Path
args = sys.argv[1:]
with Path(os.environ['TEST_ADB_CALLS']).open('a') as stream:
    stream.write(json.dumps(args) + '\\n')
mode = os.environ['TEST_MODE']
path = Path(os.environ['TEST_DEVICE_MANIFEST'])
if 'netpilotPreservedUiVerifyCleaned' in args:
    if mode.startswith('readonly-fail'):
        print('FAILURES!!!\\nTests run: 1, Failures: 1')
        raise SystemExit(0)  # Real adb can return zero for a failing test.
    if mode == 'readonly-tamper':
        value = json.loads(path.read_text()); value['stage'] = 'HOST_ONLY_CHANGED'
        path.write_text(json.dumps(value))
    print('INSTRUMENTATION_STATUS: netpilot_preserved_ui_cleaned_read_only=passed')
elif 'netpilotPreservedUiCleanup' in args:
    if mode == 'mutation-fail':
        print('FAILURES!!!\\nTests run: 1, Failures: 1')
        raise SystemExit(0)
    value = json.loads(path.read_text()); value['cleanupVerified'] = True; value['cleanupFailedSteps'] = []
    value['host_only_mutation_attempt'] = 1
    path.write_text(json.dumps(value))
else:
    raise SystemExit('unexpected host-only instrumentation method')
print('OK (1 test)')
print('INSTRUMENTATION_CODE: -1')
''')
        adb.chmod(0o755)
        source = (ROOT / "scripts/android-preserved-ui-authorization.sh").read_text()
        start = source.index("cleanup_attempted=0\n")
        end = source.index("trap cleanup_on_exit EXIT\n", start)
        functions = source[start:end]
        script = directory / "scenario.sh"
        body = '''
set +e
cleanup
first=$?
cleanup
second=$?
printf '%s %s\\n' "$first" "$second" >"$out/statuses.txt"
exit 0
'''
        if trap_failure:
            body = '''
trap cleanup_on_exit EXIT
cleanup
trap - EXIT
printf 'ready\\n' >"$out/capture-would-run.txt"
'''
        script.write_text('set -euo pipefail\numask 077\n' + functions + body)
        calls = directory / "adb-calls.jsonl"
        env = {**os.environ, "PATH": str(tools) + os.pathsep + os.environ["PATH"],
               "TEST_REPO": str(ROOT), "TEST_DEVICE_MANIFEST": str(device), "TEST_ADB_CALLS": str(calls), "TEST_MODE": mode,
               "out": str(out), "serial": "HOST_ONLY_DEVICE", "run": RUN,
               "target": "app.netpilot.android.PreservedPhysicalUiAuthorizationInstrumentedTest",
               "runner": "app.netpilot.android.test/androidx.test.runner.AndroidJUnitRunner"}
        result = subprocess.run(["bash", str(script)], cwd=ROOT, env=env, capture_output=True, text=True, timeout=15)
        issued = [json.loads(line) for line in calls.read_text().splitlines()] if calls.exists() else []
        self.assertNotIn("HOST_ONLY_PRIVATE_PROFILE", result.stdout + result.stderr)
        for path in (out / ".private").glob("*.json"):
            self.assertEqual(0o600, path.stat().st_mode & 0o777)
        return result, issued, out, device

    def test_completed_manifest_only_verifies_once_and_keeps_original_bytes(self):
        with tempfile.TemporaryDirectory() as directory:
            result, calls, out, device = self.scenario(directory)
            self.assertEqual(0, result.returncode, result.stderr)
            self.assertEqual("0 0\n", (out / "statuses.txt").read_text())
            self.assertEqual(1, len(calls))
            self.assertIn("netpilotPreservedUiVerifyCleaned", calls[0])
            self.assertNotIn("netpilotPreservedUiCleanup", calls[0])
            self.assertEqual(device.read_bytes(), (out / ".private/pre-cleanup-owned-manifest.json").read_bytes())
            self.assertEqual(device.read_bytes(), (out / ".private/post-cleanup-owned-manifest.json").read_bytes())
            self.assertFalse((out / "cleanup-mutation.txt").exists())

    def test_incomplete_manifest_fails_without_any_cleanup_mutation_or_verification(self):
        with tempfile.TemporaryDirectory() as directory:
            result, calls, out, device = self.scenario(directory, verified=False, trap_failure=True)
            self.assertNotEqual(0, result.returncode)
            self.assertEqual([], calls)
            first = (out / ".private/pre-cleanup-owned-manifest.json").read_bytes()
            self.assertEqual(first, device.read_bytes())
            self.assertFalse(json.loads(first)["cleanupVerified"])
            self.assertFalse((out / ".private/post-cleanup-owned-manifest.json").exists())
            self.assertTrue((out / ".private/failure-owned-manifest.json").is_file())
            self.assertTrue((out / ".private/failure-diagnostic/result.json").is_file())
            self.assertFalse((out / "capture-would-run.txt").exists())

    def test_readonly_failure_tamper_and_later_active_owner_never_retry_or_reach_capture(self):
        for mode, expected_calls in (("readonly-fail", 1), ("readonly-tamper", 1), ("quiet-active", 0)):
            with self.subTest(mode=mode), tempfile.TemporaryDirectory() as directory:
                result, calls, out, _ = self.scenario(directory, mode=mode, trap_failure=True)
                self.assertNotEqual(0, result.returncode)
                self.assertEqual(expected_calls, len(calls))
                self.assertFalse((out / "capture-would-run.txt").exists())
                self.assertTrue((out / ".private/pre-cleanup-owned-manifest.json").is_file())
                self.assertEqual(mode != "quiet-active", (out / ".private/post-cleanup-owned-manifest.json").is_file())
                self.assertTrue((out / ".private/failure-owned-manifest.json").is_file())
                self.assertTrue((out / ".private/failure-diagnostic/result.json").is_file())

    def test_secondary_diagnostic_failure_does_not_replace_original_exit(self):
        with tempfile.TemporaryDirectory() as directory:
            result, calls, out, _ = self.scenario(directory, mode="readonly-fail-diagnostic-fail", trap_failure=True)
            self.assertEqual(1, result.returncode)
            self.assertEqual(1, len(calls))
            primary = json.loads((out / ".private/failure-primary.json").read_text())
            secondary = json.loads((out / ".private/failure-secondary.json").read_text())
            self.assertEqual(1, primary["original_exit_code"])
            self.assertEqual(9, secondary["readonly_unstable_TAR_exit_code"])
            self.assertFalse((out / "capture-would-run.txt").exists())

    def test_wrong_run_fails_before_any_instrumentation_and_preserves_raw_manifest(self):
        with tempfile.TemporaryDirectory() as directory:
            result, calls, out, _ = self.scenario(directory, wrong_run=True, trap_failure=True)
            self.assertNotEqual(0, result.returncode)
            self.assertEqual([], calls)
            self.assertFalse((out / "capture-would-run.txt").exists())
            self.assertTrue((out / ".private/pre-cleanup-owned-manifest.json").is_file())


if __name__ == "__main__":
    unittest.main()
