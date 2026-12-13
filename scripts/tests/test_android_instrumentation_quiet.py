"""Pure parsers and command boundaries; no Android SDK/device is involved."""
import hashlib
import json
from pathlib import Path
import subprocess
import tempfile
import unittest
from unittest.mock import patch

from scripts.android_instrumentation_quiet import (
    PACKAGE, QuietError, assert_quiet, assert_target_absent, diagnostic_tar,
    current_networks_without_vpn, process_instrumentation, services_absent,
    package_processes,
)

PROCESSES = b'ACTIVITY MANAGER RUNNING PROCESSES (dumpsys activity processes)\n'
SERVICES = b'ACTIVITY MANAGER SERVICES (dumpsys activity services)\n  (nothing)\n'
NETWORK = (b'Current Networks:\n'
           b'  NetworkAgentInfo{ ni{WIFI} network{101} nc{[ Transports: WIFI ]}}\n'
           b'    Requests: SYNTHETIC\nRestrict background: false\n')


# Exact actual API29 capture; SHA binds this fixture, not a live service claim.
DEAD_TILE = b'ACTIVITY MANAGER SERVICES (dumpsys activity services)\n  Connection bindings to services:\n  * ConnectionRecord{f7e0ff6 u0 CR FGSA DEAD app.netpilot.android/.NetpilotQuickSettingsTileService:@ea0c491}\n    binding=AppBindRecord{85a9289 app.netpilot.android/.NetpilotQuickSettingsTileService:com.android.systemui}\n    conn=android.os.BinderProxy@ea0c491 flags=0x2100001\n'

def instrumentation(targets):
    body = PROCESSES
    if targets:
        body += b'  Active instrumentation:\n'
    for index, target in enumerate(targets):
        body += (f'    Instrumentation #{index}: ActiveInstrumentation{{abc test.runner/.Runner 1 procs}}\n'
                 f'      mClass=test.runner/.Runner mFinished=false\n'
                 f'      mTargetInfo=ApplicationInfo{{abc {target}}}\n'
                 # API29 really emits this field without the dump indentation.
                 f'mHasBackgroundActivityStartsPermission=false\n').encode()
    return body+b'  Process LRU list:\n'


class InstrumentationQuietTest(unittest.TestCase):
    def transport(self, *, pid=False, services=SERVICES, targets=(), network=NETWORK, processes=b'PID NAME\n1 init\n'):
        calls = []
        def run(command, **unused):
            arguments = command[3:]; calls.append(arguments)
            if arguments == ['shell', 'pidof', PACKAGE]:
                return subprocess.CompletedProcess(command, 0 if pid else 1, b'12345\n' if pid else b'', b'')
            if arguments == ['shell', 'dumpsys', 'activity', 'processes']:
                body = instrumentation(targets)
            elif arguments == ['shell', 'ps', '-A', '-o', 'PID,NAME']:
                body = processes
            elif arguments == ['shell', 'dumpsys', 'activity', 'services', PACKAGE]:
                body = services
            elif arguments == ['shell', 'dumpsys', 'connectivity']:
                body = network
            else:
                raise AssertionError('non-observation command:'+repr(arguments))
            return subprocess.CompletedProcess(command, 0, body, b'')
        return run, calls

    def test_active_target_aborts_before_instrumentation_stop_or_capture(self):
        with tempfile.TemporaryDirectory() as directory:
            run, calls = self.transport(pid=True)
            out = Path(directory)/'evidence'
            with patch('scripts.android_instrumentation_quiet.subprocess.run', side_effect=run), self.assertRaises(QuietError):
                assert_quiet('HOST_ONLY_ADB', 'HOST_ONLY', out)
            self.assertEqual([['shell', 'pidof', PACKAGE]], calls)
            self.assertEqual('failed', json.loads((out/'result.json').read_bytes())['status'])

    def test_active_tile_service_is_not_exempted(self):
        active = (b'ACTIVITY MANAGER SERVICES (dumpsys activity services)\n'
                  b'  User 0 active services:\n'
                  b'  * ServiceRecord{abc u0 app.netpilot.android/.NetpilotQuickSettingsTileService}\n')
        with self.assertRaises(QuietError):
            services_absent(active)

    def test_pending_restarting_and_connection_services_block(self):
        for section in ('Pending services:', 'Restarting services:', 'Connection bindings to services:'):
            with self.subTest(section=section), self.assertRaises(QuietError):
                services_absent(SERVICES.replace(b'  (nothing)', ('  '+section+'\n  (nothing)').encode()))

    def test_historical_ANR_record_does_not_replace_current_empty_marker(self):
        services_absent(SERVICES.replace(b'  (nothing)',
            b'  Last ANR service:\n    ServiceRecord{historical only}\n  (nothing)'))
        with self.assertRaises(QuietError):
            services_absent(b'permission denied\n')

    def test_process_dump_requires_known_header_and_all_target_records(self):
        self.assertEqual([], process_instrumentation(PROCESSES))
        self.assertEqual(['example.other', PACKAGE], process_instrumentation(instrumentation(['example.other', PACKAGE])))
        with self.assertRaises(QuietError):
            process_instrumentation(b'ACTIVITY MANAGER INSTRUMENTATION\n')
        with self.assertRaises(QuietError):
            process_instrumentation(PROCESSES+b'  Active instrumentation:\n unknown record\n')
        with self.assertRaises(QuietError):
            process_instrumentation(instrumentation([PACKAGE]).replace(b'mTargetInfo=', b'unknown='))

    def test_capture_target_guard_allows_unrelated_VPN_and_instrumentation(self):
        with tempfile.TemporaryDirectory() as directory:
            run, calls = self.transport(targets=('example.other',), network=NETWORK.replace(b'WIFI ]', b'VPN ]'))
            with patch('scripts.android_instrumentation_quiet.subprocess.run', side_effect=run):
                result = assert_target_absent('HOST_ONLY_ADB', 'HOST_ONLY', Path(directory)/'target')
            self.assertEqual('passed', result['status'])
            self.assertEqual(['example.other'], result['unrelated_instrumentation_targets'])
            self.assertNotIn(['shell', 'dumpsys', 'connectivity'], calls)

    def test_target_pending_instrumentation_blocks_even_with_no_PID(self):
        with tempfile.TemporaryDirectory() as directory:
            run, calls = self.transport(targets=('example.other', PACKAGE))
            with patch('scripts.android_instrumentation_quiet.subprocess.run', side_effect=run), self.assertRaises(QuietError):
                assert_target_absent('HOST_ONLY_ADB', 'HOST_ONLY', Path(directory)/'target')
            self.assertNotIn(['shell', 'am', 'force-stop', PACKAGE], calls)

    def test_target_auxiliary_process_blocks_without_main_PID_or_service(self):
        process = b'PID NAME\n1 init\n12345 app.netpilot.android:notification_stop_probe\n'
        self.assertEqual(1, len(package_processes(process)))
        with tempfile.TemporaryDirectory() as directory:
            run, calls = self.transport(processes=process)
            with patch('scripts.android_instrumentation_quiet.subprocess.run', side_effect=run), self.assertRaises(QuietError):
                assert_target_absent('HOST_ONLY_ADB', 'HOST_ONLY', Path(directory)/'target')
            self.assertNotIn(['shell', 'dumpsys', 'connectivity'], calls)

    def test_full_instrumentation_guard_requires_global_quiet_and_no_VPN(self):
        for targets, network in [(('example.other',), NETWORK), ((), NETWORK.replace(b'WIFI ]', b'VPN ]'))]:
            with self.subTest(targets=targets), tempfile.TemporaryDirectory() as directory:
                run, calls = self.transport(targets=targets, network=network)
                with patch('scripts.android_instrumentation_quiet.subprocess.run', side_effect=run), self.assertRaises(QuietError):
                    assert_quiet('HOST_ONLY_ADB', 'HOST_ONLY', Path(directory)/'full')
                self.assertFalse(any(row[:3] == ['shell', 'am', 'instrument'] for row in calls))

    def test_current_network_frame_ignores_history_but_rejects_unknown_rows(self):
        self.assertEqual(['WIFI'], current_networks_without_vpn(NETWORK+b'Historical Transports: VPN\n'))
        self.assertEqual([], current_networks_without_vpn(b'Current Networks:\nRestrict background: false\n'))
        for changed in (NETWORK.replace(b'Restrict background: false', b''),
                        NETWORK.replace(b'Transports: WIFI', b'Unknown: WIFI'),
                        NETWORK.replace(b'Restrict background:', b'  UnknownOemVpn{live}\nRestrict background:')):
            with self.assertRaises(QuietError):
                current_networks_without_vpn(changed)

    def test_current_networks_end_before_api37_uid_status(self):
        network = NETWORK.replace(b'Restrict background: false', b'Status for known UIDs:')
        self.assertEqual(['WIFI'], current_networks_without_vpn(network+b'  Historical Transports: VPN\n'))
        for invalid in (network.replace(b'Transports: WIFI', b'Transports: VPN'),
                        network.replace(b'Status for known UIDs:', b'Unknown OEM section:\nStatus for known UIDs:')):
            with self.assertRaises(QuietError):
                current_networks_without_vpn(invalid)

    def test_transport_error_or_unframed_missing_pid_never_proves_idle(self):
        for code, stdout, stderr in [(1, b'not found', b''), (127, b'', b'pidof missing'), (0, b'', b'')]:
            with self.subTest(code=code), tempfile.TemporaryDirectory() as directory:
                result = subprocess.CompletedProcess([], code, stdout, stderr)
                with patch('scripts.android_instrumentation_quiet.subprocess.run', return_value=result), self.assertRaises(QuietError):
                    assert_target_absent('HOST_ONLY_ADB', 'HOST_ONLY', Path(directory)/'target')

    def test_quiet_command_order_contains_only_system_reads(self):
        with tempfile.TemporaryDirectory() as directory:
            run, calls = self.transport()
            with patch('scripts.android_instrumentation_quiet.subprocess.run', side_effect=run):
                proof = assert_quiet('HOST_ONLY_ADB', 'HOST_ONLY', Path(directory)/'full')
            self.assertEqual('passed', proof['status'])
            self.assertEqual(5, len(calls))
            self.assertFalse(proof['atomic_concurrent_owner_protection_proven'])
            self.assertTrue(all(row[:2] in (['shell', 'pidof'], ['shell', 'dumpsys'], ['shell', 'ps']) for row in calls))

    def test_failed_live_tar_keeps_partial_bytes_and_never_becomes_retention_proof(self):
        with tempfile.TemporaryDirectory() as directory:
            out = Path(directory)/'diagnostic'; calls = []
            def partial(command, **kwargs):
                calls.append(command[3:]); kwargs['stdout'].write(b'partial-live-tar')
                return subprocess.CompletedProcess(command, 1)
            with patch('scripts.android_instrumentation_quiet.subprocess.run', side_effect=partial), self.assertRaises(QuietError):
                diagnostic_tar('HOST_ONLY_ADB', 'HOST_ONLY', out)
            self.assertEqual(b'partial-live-tar', (out/'private-data.tar').read_bytes())
            report = json.loads((out/'result.json').read_bytes())
            self.assertFalse(report['coherent_snapshot']); self.assertFalse(report['eligible_for_retention_acceptance'])
            self.assertEqual([['exec-out', 'run-as', PACKAGE, 'tar', '-cf', '-', 'no_backup']], calls)


    def test_actual_dead_SystemUI_tile_binding_is_not_a_live_service(self):
        self.assertEqual(hashlib.sha256(DEAD_TILE).hexdigest(),
                         '78b58e811cf50e326a8ade52a78852346a3673f7cb363b700e3024c101222fb3')
        services_absent(DEAD_TILE)
        services_absent(SERVICES)

    def test_every_dead_record_must_be_complete_known_and_unique(self):
        second = DEAD_TILE.splitlines(keepends=True)[2:]
        second = b''.join(second).replace(b'f7e0ff6', b'f7e0ff7').replace(
            b'85a9289', b'85a928a').replace(b'ea0c491', b'ea0c492')
        services_absent(DEAD_TILE + second)
        with self.assertRaises(QuietError):
            services_absent(DEAD_TILE + b''.join(DEAD_TILE.splitlines(keepends=True)[2:]))
        with self.assertRaises(QuietError):
            services_absent(DEAD_TILE + second.replace(b' DEAD ', b' '))

    def test_dead_tile_frame_rejects_live_other_and_unknown_fields(self):
        mutations = [
            DEAD_TILE.replace(b' DEAD ', b' '),
            DEAD_TILE.replace(b' DEAD ', b' LIVE '),
            DEAD_TILE.replace(b'app.netpilot.android', b'app.other.android'),
            DEAD_TILE.replace(b'NetpilotQuickSettingsTileService', b'OtherService'),
            DEAD_TILE.replace(b':com.android.systemui}', b':com.other.client}'),
            DEAD_TILE.replace(b'flags=0x2100001', b'flags=0x2100002'),
            DEAD_TILE.replace(b'flags=0x2100001', b'flags=0x2100001 unknown=true'),
            DEAD_TILE.replace(b'BinderProxy@ea0c491', b'BinderProxy@ea0c492'),
            DEAD_TILE.replace(b' u0 ', b' u1 '),
            DEAD_TILE.replace(b'  Connection bindings to services:', b'  Unknown bindings:'),
            DEAD_TILE.replace(b'    binding=', b'    unknown='),
            DEAD_TILE.replace(b'    conn=', b'    unknown=true conn='),
            DEAD_TILE + b'  unknown=true\n',
            b'\n'.join(DEAD_TILE.splitlines()[1:]) + b'\n',
            DEAD_TILE + b'ACTIVITY MANAGER SERVICES (dumpsys activity services)\n',
            b'\n'.join(DEAD_TILE.splitlines()[:-1]) + b'\n',
        ]
        for raw in mutations:
            with self.subTest(raw=raw), self.assertRaises(QuietError):
                services_absent(raw)
        for section in ('User 0 active services:', 'User 0 delayed start services:',
                        'User 0 starting in background:', 'Pending services:',
                        'Restarting services:', 'Destroying services:',
                        '* ServiceRecord{abc u0 app.netpilot.android/.NetpilotQuickSettingsTileService}'):
            raw = DEAD_TILE.replace(b'  Connection bindings to services:',
                                   ('  '+section+'\n  Connection bindings to services:').encode())
            with self.subTest(section=section), self.assertRaises(QuietError):
                services_absent(raw)

    def test_full_and_target_quiet_keep_all_original_checks_with_dead_binding(self):
        for full in (True, False):
            with tempfile.TemporaryDirectory() as directory:
                run, calls = self.transport(services=DEAD_TILE)
                operation = assert_quiet if full else assert_target_absent
                with patch('scripts.android_instrumentation_quiet.subprocess.run', side_effect=run):
                    proof = operation('HOST_ONLY_ADB', 'HOST_ONLY', Path(directory)/'quiet')
                self.assertEqual(proof['status'], 'passed')
                self.assertEqual(len(calls), 5 if full else 4)
                self.assertTrue(all(row[:2] in (['shell', 'pidof'], ['shell', 'dumpsys'], ['shell', 'ps']) for row in calls))
        for kwargs in ({'pid': True}, {'targets': (PACKAGE,)},
                       {'processes': b'PID NAME\n1 init\n123 app.netpilot.android:worker\n'},
                       {'network': NETWORK.replace(b'WIFI ]', b'VPN ]')}):
            with self.subTest(kwargs=kwargs), tempfile.TemporaryDirectory() as directory:
                run, calls = self.transport(services=DEAD_TILE, **kwargs)
                with patch('scripts.android_instrumentation_quiet.subprocess.run', side_effect=run), self.assertRaises(QuietError):
                    assert_quiet('HOST_ONLY_ADB', 'HOST_ONLY', Path(directory)/'quiet')


if __name__ == '__main__':
    unittest.main()
