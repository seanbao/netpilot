#!/usr/bin/env python3
"""System-only stopped-target checks before instrumentation or private capture.

Android instrumentation can restart its target on entry and exit. Its own test
body cannot prove the target was idle before that restart. These bounded system
snapshots must precede it in a controlled period without other lifecycle writes;
they are not an atomic lock against a human or a later process/owner.

`assert` also requires no active instrumentation and no current VPN. The narrower
capture helper checks only this package's process, services and instrumentation;
an unrelated VPN/instrumentation does not by itself prevent private capture.
`diagnostic` sends only run-as tar: it never stops a process and never establishes
a coherent retained-data snapshot. Failed/partial output is preserved.
"""
from __future__ import annotations

import argparse
import hashlib
import json
import os
from pathlib import Path
import re
import subprocess
import tempfile
import time

PACKAGE = 'app.netpilot.android'
MAX_REPLY = 16 * 1024 * 1024
MAX_ARCHIVE = 512 * 1024 * 1024


class QuietError(RuntimeError):
    pass


def need(ok, label):
    if not ok:
        raise QuietError(label)


def encoded(value):
    return (json.dumps(value, sort_keys=True, indent=2)+'\n').encode()


def write(path, body):
    fd = os.open(path, os.O_WRONLY|os.O_CREAT|os.O_EXCL|os.O_NOFOLLOW, 0o600)
    with os.fdopen(fd, 'wb') as stream:
        stream.write(body); stream.flush(); os.fsync(stream.fileno())


def directory(path):
    path = Path(path).absolute()
    need(path == path.resolve() and path.parent.is_dir() and not path.exists(),
         'fresh_canonical_private_evidence_directory_required')
    path.mkdir(mode=0o700)
    return path


def sync_directory(path):
    fd = os.open(path, os.O_RDONLY|os.O_DIRECTORY)
    try:
        os.fsync(fd)
    finally:
        os.close(fd)


def process_instrumentation(raw):
    text = raw.decode('utf-8')
    need(len(re.findall(r'(?m)^ACTIVITY MANAGER RUNNING PROCESSES \(dumpsys activity processes\)\r?$', text)) == 1,
         'unknown_process_dump_format')
    starts = list(re.finditer(r'(?m)^  Active instrumentation:[ \t]*\r?$', text))
    need(len(starts) <= 1 and len(starts) == len(re.findall(
        r'(?m)^\s*Active instrumentation:[ \t]*\r?$', text)),
        'ambiguous_or_unknown_active_instrumentation_section')
    if not starts:
        need(not re.search(r'(?m)^\s*Instrumentation #[0-9]+:', text),
             'unframed_active_instrumentation_record')
        return []
    # API29's ActiveInstrumentation.dump has one unindented boolean line.
    # Do not mistake it for the end of the section and miss a later target.
    body = text[starts[0].end():]
    records = list(re.finditer(r'(?m)^    Instrumentation #[0-9]+: ActiveInstrumentation\{[^\r\n]+\}[ \t]*$', body))
    need(records and len(records) == len(re.findall(r'(?m)^\s*Instrumentation #[0-9]+:', body)),
         'unknown_active_instrumentation_record')
    result = []
    for index, match in enumerate(records):
        end = records[index+1].start() if index+1 < len(records) else len(body)
        block = body[match.start():end]
        targets = re.findall(r'(?m)^\s*mTargetInfo=ApplicationInfo\{[0-9a-fA-F]+ ([A-Za-z0-9_.]+)\}[ \t]*$', block)
        need(len(targets) == 1, 'unknown_instrumentation_target_package')
        result.append(targets[0])
    return result


def services_absent(raw):
    text = raw.decode('utf-8')
    if (len(re.findall(r'(?m)^ACTIVITY MANAGER SERVICES \(dumpsys activity services\)\r?$', text)) == 1 and
         text.rstrip().endswith('(nothing)') and not re.search(
             r'(?m)^\s*(?:User [0-9]+ (?:active services|delayed start services|starting in background)|'
             r'Pending services|Restarting services|Destroying services|Connection bindings to services):', text)):
        return
    # A stopped QSTile can leave SystemUI's DEAD connection after its service is gone.
    # Accept only complete known API29 records; live/other/unknown frames fail closed.
    rows = text.splitlines()
    need(rows[:2] == ['ACTIVITY MANAGER SERVICES (dumpsys activity services)',
                      '  Connection bindings to services:'] and
         len(rows) > 2 and (len(rows)-2) % 3 == 0,
         'target_services_not_absent_or_unknown_service_dump')
    component = re.escape(PACKAGE + '/.NetpilotQuickSettingsTileService')
    seen = [set(), set(), set()]
    for index in range(2, len(rows), 3):
        connection = re.fullmatch(
            r'  \* ConnectionRecord\{([0-9a-f]+) u0 CR FGSA DEAD ' + component +
            r':@([0-9a-f]+)\}', rows[index])
        binding = re.fullmatch(
            r'    binding=AppBindRecord\{([0-9a-f]+) ' + component +
            r':com\.android\.systemui\}', rows[index+1])
        proxy = re.fullmatch(
            r'    conn=android\.os\.BinderProxy@([0-9a-f]+) flags=0x2100001',
            rows[index+2])
        need(connection and binding and proxy and connection[2] == proxy[1],
             'target_services_not_absent_or_unknown_service_dump')
        identities = (connection[1], binding[1], proxy[1])
        need(all(value not in previous for value, previous in zip(identities, seen)),
             'ambiguous_dead_tile_connection')
        for value, previous in zip(identities, seen):
            previous.add(value)


def package_processes(raw):
    lines = [line.strip() for line in raw.decode('utf-8').splitlines() if line.strip()]
    need(len(lines) >= 2 and re.fullmatch(r'PID\s+NAME', lines[0]) is not None, 'unknown_process_list_format')
    targets = []
    for line in lines[1:]:
        fields = line.split(None, 1)
        need(len(fields) == 2 and re.fullmatch(r'[1-9][0-9]*', fields[0]), 'unknown_process_list_record')
        name = fields[1]
        if name == PACKAGE or name.startswith(PACKAGE+':'):
            targets.append({'pid': int(fields[0]), 'name': name})
    return targets


def current_networks_without_vpn(raw):
    text = raw.decode('utf-8')
    starts = list(re.finditer(r'(?m)^Current Networks:[ \t]*\r?$', text))
    need(len(starts) == 1, 'complete_current_networks_frame_required')
    remainder = text[starts[0].end():]
    # API 37 starts per-UID status immediately after the live network records.
    # Require a known next heading so a truncated or unfamiliar dump cannot prove idle.
    next_heading = re.search(r'(?m)^\S[^\r\n]*', remainder)
    need(next_heading and re.fullmatch(r'(?:Restrict background: (?:true|false)|Status for known UIDs:)[ \t]*',
                                       next_heading.group()), 'complete_current_networks_frame_required')
    section = remainder[:next_heading.start()]
    lines = [line for line in section.splitlines() if line.strip()]
    # Empty, completely framed current networks is also stopped (e.g. offline).
    # Transport reachability is a separate workload/peer precondition.
    if not lines:
        return []
    need(all('\t' not in line[:len(line)-len(line.lstrip())] for line in lines),
         'unknown_current_network_indentation')
    indentation = min(len(line)-len(line.lstrip(' ')) for line in lines)
    rows = [line.strip() for line in lines if len(line)-len(line.lstrip(' ')) == indentation]
    need(all('NetworkAgentInfo' not in line or line.strip() in rows for line in lines),
         'unexpected_nested_current_network_record')
    result = []
    for row in rows:
        need(row.startswith(('NetworkAgentInfo{', 'NetworkAgentInfo [')) and
             re.search(r'network\{[0-9]+\}', row), 'unknown_current_network_record')
        transports = re.findall(r'Transports: ([A-Z_|]+)', row)
        need(len(transports) == 1 and 'VPN' not in transports[0].split('|'),
             'active_VPN_or_unknown_current_network_transport')
        result.append(transports[0])
    return result


class Observer:
    def __init__(self, adb, serial, out):
        need(re.fullmatch(r'[A-Za-z0-9][A-Za-z0-9._:-]{0,127}', serial) is not None,
             'explicit_safe_serial_required')
        self.prefix = [str(adb), '-s', serial]
        self.out = directory(out); self.calls = []

    def call(self, arguments, label):
        command = self.prefix+arguments
        result = {'command': command, 'started_unix_ns': time.time_ns(),
                  'exit_code': None, 'timed_out': False}
        stdout = stderr = b''
        try:
            completed = subprocess.run(command, stdout=subprocess.PIPE, stderr=subprocess.PIPE,
                                       timeout=15, check=False)
            stdout, stderr = completed.stdout, completed.stderr
            result['exit_code'] = completed.returncode
        except subprocess.TimeoutExpired as error:
            result['timed_out'] = True
            stdout, stderr = error.stdout or b'', error.stderr or b''
        result['finished_unix_ns'] = time.time_ns()
        # Preserve the actual outcome before parsing, including known errors.
        write(self.out/(label+'.stdout'), stdout)
        write(self.out/(label+'.stderr'), stderr)
        write(self.out/(label+'.command.json'), encoded(result))
        self.calls.append(result)
        need(len(stdout) <= MAX_REPLY and len(stderr) <= MAX_REPLY, 'bounded_system_reply_required')
        need(not result['timed_out'] and not stderr.strip(), 'system_observation_failed:'+label)
        return result['exit_code'], stdout

    def target(self, *, no_other_instrumentation):
        code, raw = self.call(['shell', 'pidof', PACKAGE], 'target-process')
        need(code == 1 and not raw.strip(), 'target_process_not_already_absent')
        code, raw = self.call(['shell', 'dumpsys', 'activity', 'processes'], 'instrumentation')
        need(code == 0, 'process_dump_failed')
        targets = process_instrumentation(raw)
        need(PACKAGE not in targets, 'target_instrumentation_already_active')
        if no_other_instrumentation:
            need(not targets, 'active_instrumentation_requires_controlled_quiet_period')
        code, raw = self.call(['shell', 'ps', '-A', '-o', 'PID,NAME'], 'target-all-processes')
        need(code == 0 and not package_processes(raw), 'target_main_or_auxiliary_process_not_already_absent')
        code, raw = self.call(['shell', 'dumpsys', 'activity', 'services', PACKAGE], 'target-services')
        need(code == 0, 'target_service_dump_failed')
        services_absent(raw)
        return targets


def _assert(adb, serial, out, *, full):
    observer = Observer(adb, serial, out)
    result = {'schema': 'netpilot.android-system-quiet.v1', 'serial': serial,
              'mode': 'instrumentation' if full else 'target-capture', 'status': 'failed',
              'system_reads_only': True, 'controlled_quiet_period_required': True,
              'atomic_concurrent_owner_protection_proven': False}
    try:
        targets = observer.target(no_other_instrumentation=full)
        result['unrelated_instrumentation_targets'] = targets
        if full:
            code, raw = observer.call(['shell', 'dumpsys', 'connectivity'], 'current-networks')
            need(code == 0, 'connectivity_dump_failed')
            result['current_network_transports'] = current_networks_without_vpn(raw)
        result['status'] = 'passed'
        return result
    except Exception as error:
        result['failure'] = {'type': type(error).__name__, 'message': str(error)[:1024]}
        raise
    finally:
        result['calls'] = observer.calls; result['finished_unix_ns'] = time.time_ns()
        write(observer.out/'result.json', encoded(result)); sync_directory(observer.out)
        sync_directory(observer.out.parent)


def assert_quiet(adb, serial, out):
    return _assert(adb, serial, out, full=True)


def assert_target_absent(adb, serial, out=None):
    if out is not None:
        return _assert(adb, serial, out, full=False)
    with tempfile.TemporaryDirectory(prefix='netpilot-target-quiet-') as temporary:
        return _assert(adb, serial, Path(temporary)/'evidence', full=False)


def diagnostic_tar(adb, serial, out):
    observer = Observer(adb, serial, out)
    path = observer.out/'private-data.tar'; stderr_path = observer.out/'tar.stderr'
    command = observer.prefix+['exec-out', 'run-as', PACKAGE, 'tar', '-cf', '-', 'no_backup']
    result = {'schema': 'netpilot.android-live-private-diagnostic.v1', 'status': 'failed',
              'command': command, 'started_unix_ns': time.time_ns(), 'exit_code': None,
              'timed_out': False, 'coherent_snapshot': False, 'eligible_for_retention_acceptance': False,
              'force_stop_or_instrumentation_issued': False}
    try:
        with path.open('xb') as stdout, stderr_path.open('xb') as stderr:
            try:
                completed = subprocess.run(command, stdout=stdout, stderr=stderr, timeout=60, check=False)
                result['exit_code'] = completed.returncode
            except subprocess.TimeoutExpired:
                result['timed_out'] = True
            finally:
                stdout.flush(); stderr.flush(); os.fsync(stdout.fileno()); os.fsync(stderr.fileno())
        size = path.stat().st_size; result['raw_bytes_written'] = size
        need(size <= MAX_ARCHIVE, 'diagnostic_archive_exceeded_bound')
        digest = hashlib.sha256()
        with path.open('rb') as stream:
            for block in iter(lambda: stream.read(1024*1024), b''):
                digest.update(block)
        result['raw_archive_sha256'] = digest.hexdigest()
        need(not result['timed_out'] and result['exit_code'] == 0 and size > 0,
             'readonly_diagnostic_tar_failed_or_partial')
        result['status'] = 'captured_unstable_diagnostic_only'
        return result
    except Exception as error:
        result['failure'] = {'type': type(error).__name__, 'message': str(error)[:1024]}
        raise
    finally:
        result['finished_unix_ns'] = time.time_ns()
        write(observer.out/'result.json', encoded(result)); sync_directory(observer.out)
        sync_directory(observer.out.parent)


def main():
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument('mode', choices=('assert', 'target', 'diagnostic'))
    parser.add_argument('--adb', default='adb')
    parser.add_argument('--serial', required=True)
    parser.add_argument('--out', type=Path, required=True)
    args = parser.parse_args()
    os.umask(0o077)
    try:
        function = {'assert': assert_quiet, 'target': assert_target_absent, 'diagnostic': diagnostic_tar}[args.mode]
        result = function(args.adb, args.serial, args.out)
        print('android_system_quiet='+result['status'])
        return 0
    except (QuietError, OSError, ValueError, subprocess.SubprocessError) as error:
        label = str(error) if isinstance(error, QuietError) else type(error).__name__
        print('android_system_quiet=failed:'+label)
        return 1


if __name__ == '__main__':
    raise SystemExit(main())
