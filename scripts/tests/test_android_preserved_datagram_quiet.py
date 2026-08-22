"""Execute the real preflight coordinator using host-only fake adb processes.

These are command-order tests, not Android framework/device acceptance. The
fake adb records an actual instrumentation invocation separately from parser
results so the old unsafe orchestration produces a behavioral RED.
"""
import json
from pathlib import Path
import subprocess
import sys
import tempfile
import unittest

from scripts.android_preserved_datagram import Device


class DatagramQuietOrchestrationTest(unittest.TestCase):
    def fixture(self, root, *, active):
        calls = root/'actual-fake-adb-calls.jsonl'
        adb = root/'fake-adb'
        adb.write_text('#!'+sys.executable+'\n'+f'''
import json,sys
from pathlib import Path
args=sys.argv[3:]
with Path({str(calls)!r}).open('a') as stream:
    stream.write(json.dumps(args)+'\\n')
if args==['shell','dumpsys','activity','processes']:
    print('ACTIVITY MANAGER RUNNING PROCESSES (dumpsys activity processes)')
elif args==['shell','pidof','app.netpilot.android']:
    if {active!r}:
        print('12345')
    raise SystemExit(0 if {active!r} else 1)
elif args==['shell','ps','-A','-o','PID,NAME']:
    print('PID NAME\\n1 init')
elif args==['shell','dumpsys','activity','services','app.netpilot.android']:
    print('ACTIVITY MANAGER SERVICES (dumpsys activity services)\\n  (nothing)')
elif args==['shell','dumpsys','connectivity']:
    print('Current Networks:\\n  NetworkAgentInfo{{ ni{{WIFI}} network{{101}} nc{{[ Transports: WIFI ]}}}}\\nRestrict background: false')
elif args[:3]==['shell','am','instrument']:
    print('INSTRUMENTATION_STATUS: netpilot_preserved_ui_preflight=passed')
    print('INSTRUMENTATION_STATUS: netpilot_preserved_vpn_permission=granted')
    print('OK (1 test)\\nINSTRUMENTATION_CODE: -1')
else:
    print('unexpected host-only adb operation',file=sys.stderr)
    raise SystemExit(97)
''')
        adb.chmod(0o700)
        return adb, calls

    def test_active_target_blocks_before_actual_instrumentation_command(self):
        with tempfile.TemporaryDirectory() as temporary:
            root = Path(temporary)
            adb, calls = self.fixture(root, active=True)
            device = Device(str(adb), 'HOST_ONLY', root)
            failed = False
            try:
                device.preflight('active-target')
            except Exception:
                failed = True
            actual = [json.loads(line) for line in calls.read_text().splitlines()]
            instrument = [row for row in actual if row[:3] == ['shell', 'am', 'instrument']]
            self.assertFalse(instrument,
                'active target reached real coordinator instrumentation command: '+json.dumps(actual))
            self.assertTrue(failed, 'active target must fail without changing its process')

    def test_quiet_target_reaches_exact_preflight_after_readonly_checks(self):
        with tempfile.TemporaryDirectory() as temporary:
            root = Path(temporary)
            adb, calls = self.fixture(root, active=False)
            Device(str(adb), 'HOST_ONLY', root).preflight('quiet-target')
            actual = [json.loads(line) for line in calls.read_text().splitlines()]
            instruments = [i for i, row in enumerate(actual) if row[:3] == ['shell', 'am', 'instrument']]
            self.assertEqual(1, len(instruments))
            self.assertIn(['shell', 'pidof', 'app.netpilot.android'], actual[:instruments[0]])
            self.assertIn(['shell', 'dumpsys', 'connectivity'], actual[:instruments[0]])
            self.assertFalse(any(row[:3] == ['shell', 'am', 'force-stop'] for row in actual))


if __name__ == '__main__':
    unittest.main()
