"""SSH transport for the existing owned fair20 peer; no business request retries.

The SSH process and remote producer retain separate actual identities. All
remote operations are restricted to one fresh run root; producer files are
archived verbatim before an owned deletion can release the next pair.
"""
from __future__ import annotations

import base64
import json
import os
from pathlib import Path, PurePosixPath
import re
import select
import shlex
import shutil
import subprocess
import time

import android_scoped_authority_fair20 as A
import verify_scoped_authority_fair20_report as V

FLAGS = ("peer_ssh_host", "peer_remote_root", "peer_known_hosts", "remote_peer_binary", "remote_peer_build_provenance")


def configured(args):
    values = [getattr(args, name, None) for name in FLAGS]
    V.need(not any(values) or all(values), "complete_remote_peer_options")
    return all(values)


def stat_identity(raw):
    text = raw.decode(); end = text.rfind(")"); fields = text[end+1:].split()
    V.need(end > 0 and len(fields) >= 20 and text.split("(", 1)[0].strip().isdigit(), "actual_process_stat_shape")
    result = {"pid": int(text.split("(", 1)[0]), "start_ticks": int(fields[19])}
    V.need(result["pid"] > 0 and result["start_ticks"] > 0, "actual_process_stat_identity")
    return result


def identity(witness, expected_sha):
    before = stat_identity(V.b64(witness["stat_before_base64"]))
    after = stat_identity(V.b64(witness["stat_after_base64"]))
    V.need(before == after and witness["executable_sha256"] == expected_sha and
           re.fullmatch(r"[0-9a-f-]{36}", witness["boot_id"]) and witness["executable"].startswith("/"), "actual_process_executable_boot_identity")
    return {**before, "boot_id": witness["boot_id"]}


def local_witness(pid):
    base = Path("/proc")/str(pid)
    first = (base/"stat").read_bytes(); executable = os.readlink(base/"exe")
    sha = V.sha((base/"exe").read_bytes())
    return {"stat_before_base64": A.ENCODE(first), "stat_after_base64": A.ENCODE((base/"stat").read_bytes()),
            "boot_id": Path("/proc/sys/kernel/random/boot_id").read_text().strip(),
            "executable": executable, "executable_sha256": sha}


# A fixed, non-network helper invoked by SSH, never a remote control listener.
# stdout contains transport metadata/base64 only; decoded producer bytes remain
# untouched. Private upload input is not echoed or included in receipts.
REMOTE = r'''
import base64, hashlib, json, os, pathlib, stat, sys
action, root_text, argument = sys.argv[1:]
p = json.loads(argument); root = pathlib.Path(root_text)
assert root.is_absolute() and str(root) == root_text and root.name == 'netpilot-fair20-' + p['global_run_id']
assert all(x not in ('..', '.') for x in root.parts)
assert root.parent.resolve() == root.parent
def directory(path):
 s = path.lstat(); assert stat.S_ISDIR(s.st_mode) and s.st_uid == os.getuid() and s.st_mode & 0o077 == 0
 return s
def owned(relative):
 parts = pathlib.PurePosixPath(relative).parts
 assert parts and not relative.startswith('/') and all(x not in ('.','..') for x in parts)
 path = root
 for part in parts[:-1]: path = path / part; directory(path)
 return path / parts[-1]
def read(path, maximum):
 fd=os.open(path, os.O_RDONLY|os.O_NOFOLLOW)
 try:
  s=os.fstat(fd); assert stat.S_ISREG(s.st_mode) and s.st_uid == os.getuid() and not(s.st_mode & 0o077) and 0 < s.st_size <= maximum
  with os.fdopen(os.dup(fd),'rb') as f: body=f.read(maximum+1)
  assert len(body)==s.st_size
  return body, s
 finally: os.close(fd)
def file_info(body,s): return {'sha256':hashlib.sha256(body).hexdigest(),'bytes':len(body),'mode':stat.S_IMODE(s.st_mode)}
def emit(value): print(json.dumps(value, separators=(',',':')))
if action == 'init':
 root.mkdir(mode=0o700); directory(root)
 (root/'inputs').mkdir(mode=0o700); (root/'runtime').mkdir(mode=0o700)
 for pair in p['pairs']:
  assert len(pair)==16 and all(c in '0123456789abcdef' for c in pair)
  (root/'inputs'/pair).mkdir(mode=0o700)
 s=directory(root); emit({'event':'initialized','root':root_text,'root_device':s.st_dev,'root_inode':s.st_ino,'boot_id':pathlib.Path('/proc/sys/kernel/random/boot_id').read_text().strip()})
 sys.exit(0)
s=directory(root); assert [s.st_dev,s.st_ino]==p['root_identity']
if action == 'put':
 path=owned(p['path']); maximum=p['bytes']; assert 0 < maximum <= 512*1024*1024
 body=sys.stdin.buffer.read(maximum+1); assert len(body)==maximum and hashlib.sha256(body).hexdigest()==p['sha256']
 fd=os.open(path,os.O_WRONLY|os.O_CREAT|os.O_EXCL|os.O_NOFOLLOW,p['mode'])
 with os.fdopen(fd,'wb') as f: f.write(body); f.flush(); os.fsync(f.fileno())
 actual,s=read(path,maximum); emit({'event':'uploaded','path':p['path'],**file_info(actual,s)})
elif action == 'fetch':
 body,s=read(owned(p['path']),4*1024*1024)
 emit({'event':'fetched','path':p['path'],**file_info(body,s),'body_base64':base64.b64encode(body).decode()})
elif action == 'process':
 pid=p['pid']; assert type(pid)==int and pid>0
 base=pathlib.Path('/proc')/str(pid); first=(base/'stat').read_bytes()
 executable=os.readlink(base/'exe'); sha=hashlib.sha256((base/'exe').read_bytes()).hexdigest(); last=(base/'stat').read_bytes()
 emit({'event':'process','stat_before_base64':base64.b64encode(first).decode(),'stat_after_base64':base64.b64encode(last).decode(),'boot_id':pathlib.Path('/proc/sys/kernel/random/boot_id').read_text().strip(),'executable':executable,'executable_sha256':sha})
elif action == 'gone':
 base=pathlib.Path('/proc')/str(p['pid']); raw=(base/'stat').read_bytes() if base.exists() else None
 emit({'event':'process_observed','stat_base64':base64.b64encode(raw).decode() if raw is not None else None,'boot_id':pathlib.Path('/proc/sys/kernel/random/boot_id').read_text().strip()})
elif action == 'delete':
 pair=p['pair']; assert len(pair)==16 and all(c in '0123456789abcdef' for c in pair)
 expected=p['files']; allowed={'inputs/'+pair+'/'+n for n in ('plan.json','owned-leaf-key.pem','manifest.json')}
 allowed.update('runtime/'+pair+'/'+n for n in p['runtime_names'])
 assert set(expected)==allowed
 for rel, meta in expected.items():
  body,s=read(owned(rel),4*1024*1024); assert file_info(body,s)==meta
 for folder in ('inputs/'+pair,'runtime/'+pair):
  path=owned(folder); directory(path); assert {str(x.relative_to(root)) for x in path.iterdir()}=={x for x in expected if x.startswith(folder+'/')}
 for rel in expected: owned(rel).unlink()
 for folder in ('inputs/'+pair,'runtime/'+pair): owned(folder).rmdir()
 emit({'event':'deleted','pair':pair,'files':expected,'paths_absent':all(not os.path.lexists(root/x) for x in expected) and not os.path.lexists(root/'inputs'/pair) and not os.path.lexists(root/'runtime'/pair)})
elif action == 'absence':
 pair=p['pair']; assert len(pair)==16 and all(c in '0123456789abcdef' for c in pair)
 emit({'event':'absence_observed','pair':pair,'paths_absent':not os.path.lexists(root/'inputs'/pair) and not os.path.lexists(root/'runtime'/pair)})
elif action == 'finish':
 for name in ('inputs','runtime'): directory(root/name); assert not list((root/name).iterdir())
 body,s=read(root/'peer',512*1024*1024); assert hashlib.sha256(body).hexdigest()==p['binary_sha256']
 (root/'peer').unlink(); (root/'inputs').rmdir(); (root/'runtime').rmdir(); root.rmdir()
 emit({'event':'finished','root':root_text,'paths_absent':not os.path.lexists(root)})
else: raise AssertionError('unknown fixed remote operation')
'''


class RemoteBatch:
    def __init__(self, args, directory, batch, plans):
        V.need(configured(args), "explicit_remote_peer_configuration")
        self.directory = directory; self.batch = batch; self.plans = plans; self.active = None
        self.events = []; self.calls = 0; self.root_identity = None
        self.host = args.peer_ssh_host; self.root = str(args.peer_remote_root)
        V.need(re.fullmatch(r"[a-z_][a-z0-9_-]*@[A-Za-z0-9.-]+", self.host), "explicit_safe_SSH_destination")
        remote = PurePosixPath(self.root)
        V.need(remote.is_absolute() and str(remote) == self.root and ".." not in remote.parts and
               remote.name == "netpilot-fair20-"+batch["global_run_id"], "fresh_exact_remote_run_root")
        self.ssh = Path(shutil.which("ssh") or "")
        V.need(self.ssh.is_absolute(), "SSH_executable_available")
        self.ssh_sha = V.sha(A.bounded_file(self.ssh, 16*1024*1024))
        A.write_new(directory/"remote/known-hosts", A.bounded_file(args.peer_known_hosts, 1024*1024))
        self.prefix = [str(self.ssh), "-T", "-o", "BatchMode=yes", "-o", "StrictHostKeyChecking=yes",
                       "-o", "ConnectTimeout=5", "-o", "ConnectionAttempts=1", "-o", "LogLevel=ERROR",
                       "-o", "ControlMaster=no", "-o", "ControlPath=none",
                       "-o", "UserKnownHostsFile="+str(directory/"remote/known-hosts"), self.host]
        self.binary = A.bounded_file(args.remote_peer_binary, 512*1024*1024); self.binary_sha = V.sha(self.binary)
        A.write_new(directory/"remote/peer-binary", self.binary)
        build = A.bounded_file(args.remote_peer_build_provenance)
        validate_build(V.json_bytes(build), self.binary)
        A.write_new(directory/"remote/build-provenance.json", build)
        A.write_new(directory/"remote/controller-source.py", A.bounded_file(Path(__file__)))
        entries = {}
        for pair in batch["pairs"]:
            pair_id = pair["pair_id"]; plan = plans[pair_id]
            for name in ("plan.json", "owned-leaf-key.pem", "manifest.json"):
                raw = A.bounded_file(plan/name, 256*1024)
                entries[f"inputs/{pair_id}/{name}"] = {"sha256": V.sha(raw), "bytes": len(raw), "mode": 0o600}
        V.need(len(plans) == len(A.planned(batch["global_run_id"], batch["mode"])) and
               set(plans) == {p["pair_id"] for p in batch["pairs"]}, "all_remote_plans_frozen_before_dispatch")
        self.inputs = {"schema_version": 1, "transport_kind": "ssh-exec-v1", "global_run_id": batch["global_run_id"],
                       "mode": batch["mode"], "host": self.host, "root": self.root, "binary_sha256": self.binary_sha,
                       "ssh_sha256": self.ssh_sha, "known_hosts_sha256": V.sha(A.bounded_file(directory/"remote/known-hosts")),
                       "build_provenance_sha256": V.sha(build), "controller_sha256": V.sha(A.bounded_file(Path(__file__))),
                       "input_sha256": V.sha(A.bounded_file(directory/"batch.json")), "files": entries}
        A.write_new(directory/"remote/inputs.json", V.go_json(self.inputs, sort=True))
        # Constructor is transport-side-effect free. The runner retains this
        # recovery handle before the first possibly mutating SSH operation.
        self.prepared = False

    def prepare(self):
        V.need(not self.prepared and self.calls == 0, "remote_preparation_once_no_restart")
        result = self.rpc("init", {"pairs": list(self.plans)})
        V.need(result["event"] == "initialized" and result["root"] == self.root, "owned_remote_fresh_root")
        self.root_identity = [result["root_device"], result["root_inode"]]; self.boot = result["boot_id"]
        self.upload("peer", self.binary, 0o700)
        for rel, meta in self.inputs["files"].items():
            _, pair, name = rel.split("/"); self.upload(rel, A.bounded_file(self.plans[pair]/name), meta["mode"])
        self.prepared = True
        self.event("all_inputs_uploaded")

    def rpc(self, action, arguments, body=None):
        self.calls += 1; name = f"rpc-{self.calls:04d}"
        value = {"global_run_id": self.batch["global_run_id"], **arguments}
        if self.root_identity is not None: value["root_identity"] = self.root_identity
        argv = self.prefix+[shlex.join(["python3", "-c", REMOTE, action, self.root, json.dumps(value, separators=(",", ":"))])]
        # Keep private upload bodies out of the retained command/receipts.
        A.write_new(self.directory/f"remote/{name}-request.json", V.go_json({"action": action, "arguments": value}, sort=True))
        self.last_rpc = name
        try:
            result = subprocess.run(argv, input=body, stdout=subprocess.PIPE, stderr=subprocess.PIPE,
                                    timeout=60 if action == "put" else 10, check=False)
        except subprocess.TimeoutExpired as error:
            A.write_new(self.directory/f"remote/{name}-stdout.json", error.stdout or b"")
            A.write_new(self.directory/f"remote/{name}-stderr", error.stderr or b"")
            A.write_new(self.directory/f"remote/{name}-exit.json", V.go_json({"exit": None, "status": "observation_timeout"}))
            # Unknown side effects stay inspectable; no automatic mutation retry.
            raise
        A.write_new(self.directory/f"remote/{name}-stdout.json", result.stdout)
        A.write_new(self.directory/f"remote/{name}-stderr", result.stderr)
        A.write_new(self.directory/f"remote/{name}-exit.json", V.go_json({"exit": result.returncode}))
        V.need(result.returncode == 0 and 0 < len(result.stdout) <= 6*1024*1024, "original_remote_operation_exit_and_bound")
        self.last_rpc = name
        return V.json_bytes(result.stdout)

    def event(self, kind, pair=None, **fields):
        value = {"sequence": len(self.events)+1, "kind": kind, "pair_id": pair,
                 "monotonic_ns": time.monotonic_ns(), **fields}
        with (self.directory/"remote/events.jsonl").open("ab") as output:
            output.write(V.go_json(value, sort=True)+b"\n"); output.flush(); os.fsync(output.fileno())
        self.events.append(value)

    def upload(self, path, raw, mode):
        expected = {"sha256": V.sha(raw), "bytes": len(raw), "mode": mode}
        result = self.rpc("put", {"path": path, **expected}, raw)
        V.need(result == {"event": "uploaded", "path": path, **expected}, "exact_uploaded_frozen_peer_bytes")

    def open(self, pair, directory):
        V.need(self.prepared and (self.active is None or self.active.closed), "previous_remote_peer_closed_and_removed")
        return RemotePeer(self, pair, directory)

    def finish(self):
        V.need(self.active is None or self.active.closed, "no_unknown_remote_peer_on_finish")
        result = self.rpc("finish", {"binary_sha256": self.binary_sha})
        V.need(result == {"event": "finished", "root": self.root, "paths_absent": True}, "owned_remote_batch_removed")
        self.event("batch_removed", rpc=self.last_rpc)


class RemotePeer:
    def __init__(self, batch, pair, directory):
        self.batch = batch; self.pair = pair; self.directory = directory; self.directory.mkdir(mode=0o700)
        self.closed = False; self.close_sent = False; self.close_reply = None; self.exit_code = None
        self.pending = bytearray(); self.sequence = 0; self.files = {}; self.archived = False
        self.gone = None; self.delete_sent = False; self.deletion = None; self.absence = None
        self.pending_snapshots = {}; self.snapshot_replies = {}
        self.ready = None; self.remote_identity_proven = False
        self.batch.active = self
        self.log = (directory.parent/(directory.name+"-stderr.log")).open("xb")
        command = [batch.root+"/peer", "-plan", batch.root+f"/inputs/{pair['pair_id']}/plan.json",
                   "-private-key", batch.root+f"/inputs/{pair['pair_id']}/owned-leaf-key.pem",
                   "-expected-manifest-sha256", pair["manifest_sha256"], "-out", batch.root+f"/runtime/{pair['pair_id']}", "-lifetime", "4h5m"]
        self.process = subprocess.Popen(batch.prefix+["exec "+shlex.join(command)], stdin=subprocess.PIPE,
                                        stdout=subprocess.PIPE, stderr=self.log, bufsize=0)
        witness = local_witness(self.process.pid)
        V.need(identity(witness, batch.ssh_sha)["pid"] == self.process.pid, "actual_local_SSH_process_identity")
        A.write_new(directory.parent/(directory.name+"-process.json"), V.go_json({"transport_kind": "ssh-exec-v1",
            "pid": self.process.pid, "argv": self.process.args, "witness": witness}, sort=True))
        self.ready = self.line(10)
        V.need(self.ready.get("event") == "ready" and self.ready.get("pair_id") == pair["pair_id"] and
               self.ready.get("manifest_sha256") == pair["manifest_sha256"], "actual_remote_peer_ready")
        self.peer = V.json_bytes(self.fetch("peer.json")); manifest = self.fetch("manifest.json")
        V.need(manifest == A.bounded_file(batch.plans[pair["pair_id"]]/"manifest.json") and
               self.peer["process"] == self.ready["process"], "remote_original_READY_manifest_and_process")
        witness = batch.rpc("process", {"pid": self.ready["process"]["pid"]})
        V.need(identity(witness, batch.binary_sha) == self.ready["process"] and witness["boot_id"] == batch.boot,
               "independent_remote_peer_process_executable")
        A.write_new(directory/"remote-process-witness.json", V.go_json(witness, sort=True))
        self.remote_identity_proven = True
        batch.event("ready", pair["pair_id"], witness_rpc=batch.last_rpc)

    def line(self, timeout):
        until = time.monotonic()+timeout
        while b"\n" not in self.pending:
            V.need(time.monotonic() < until, "owned_peer_control_timeout_or_exit")
            if select.select([self.process.stdout], [], [], max(0, until-time.monotonic()))[0]:
                piece = os.read(self.process.stdout.fileno(), 4096)
                V.need(piece and len(self.pending)+len(piece) <= 65536, "bounded_peer_control_line")
                self.pending.extend(piece)
        line, _, rest = self.pending.partition(b"\n"); self.pending = bytearray(rest)
        with (self.directory/"control-stdout.jsonl").open("ab") as output:
            output.write(line+b"\n"); output.flush(); os.fsync(output.fileno())
        return V.json_bytes(line)

    def send(self, value):
        raw = V.go_json(value)+b"\n"
        with (self.directory/"control-stdin.jsonl").open("ab") as output:
            output.write(raw); output.flush(); os.fsync(output.fileno())
        self.process.stdin.write(raw); self.process.stdin.flush()

    def fetch(self, name):
        V.need(re.fullmatch(r"(?:peer|manifest|final-receipts|cleanup|snapshot-[a-z][a-z0-9-]{0,95})\.json", name), "exact_remote_producer_filename")
        if name in self.files: return A.bounded_file(self.directory/name)
        rel = f"runtime/{self.pair['pair_id']}/{name}"; result = self.batch.rpc("fetch", {"path": rel})
        raw = V.b64(result["body_base64"], 4*1024*1024)
        meta = {key: result[key] for key in ("sha256", "bytes", "mode")}
        V.need(result["event"] == "fetched" and result["path"] == rel and meta ==
               {"sha256": V.sha(raw), "bytes": len(raw), "mode": 0o600}, "original_remote_producer_file_hash_mode_size")
        A.write_new(self.directory/name, raw); self.files[name] = meta
        self.batch.event("file_archived", self.pair["pair_id"], name=name, **meta, rpc=self.batch.last_rpc)
        return raw

    def snapshot(self, name):
        V.need(re.fullmatch(r"[a-z][a-z0-9-]{0,95}", name), "bounded_remote_snapshot_name")
        self.sequence += 1; self.pending_snapshots[self.sequence] = name
        self.send({"command": "snapshot", "name": name, "request_id": name})
        response = self.line(3)
        self.snapshot_replies[self.sequence] = response
        return self.archive_snapshot(response, name, self.sequence)

    def archive_snapshot(self, response, name, sequence):
        V.need(response.get("event") == "snapshot" and response.get("pair_id") == self.pair["pair_id"] and
               response.get("request_id") == name and response.get("request_sequence") == sequence and
               response.get("file") == "snapshot-"+name+".json", "exact_remote_snapshot_response")
        raw = self.fetch(response["file"]); value = V.json_bytes(raw)
        V.need(value["pair_id"] == self.pair["pair_id"] and value["manifest_sha256"] == self.pair["manifest_sha256"] and
               value["snapshot_name"] == name, "original_remote_snapshot_pair_name_manifest")
        self.batch.event("snapshot_archived", self.pair["pair_id"], name=name, sha256=V.sha(raw))
        del self.pending_snapshots[sequence]
        return raw

    def close(self):
        if self.closed: return
        if not self.close_sent:
            self.close_sent = True; self.sequence += 1
            self.batch.event("close_sent", self.pair["pair_id"])
            self.send({"command": "close", "request_id": "owned-close"})
        if self.close_reply is None:
            for sequence, response in list(self.snapshot_replies.items()):
                if sequence in self.pending_snapshots:
                    self.archive_snapshot(response, self.pending_snapshots[sequence], sequence)
            until = time.monotonic()+5
            while self.close_reply is None:
                response = self.line(max(0, until-time.monotonic()))
                if response.get("event") == "ready" and self.ready is None:
                    V.need(response.get("pair_id") == self.pair["pair_id"] and response.get("manifest_sha256") == self.pair["manifest_sha256"],
                           "late_original_READY_exact_pair_manifest")
                    self.ready = response
                elif response.get("event") == "snapshot":
                    sequence = response.get("request_sequence")
                    V.need(sequence in self.pending_snapshots, "only_exact_pending_snapshot_before_close")
                    self.snapshot_replies[sequence] = response
                    self.archive_snapshot(response, self.pending_snapshots[sequence], sequence)
                else:
                    V.need(response.get("event") == "closed", "expected_remote_closed_not_unrelated_reply")
                    self.close_reply = response
        V.need(self.close_reply.get("event") == "closed" and self.close_reply.get("request_id") == "owned-close" and
               self.close_reply.get("request_sequence") == self.sequence and self.close_reply.get("pair_id") == self.pair["pair_id"] and
               self.close_reply.get("cleanup_known") is True, "actual_remote_close_reply")
        if self.exit_code is None:
            self.exit_code = self.process.wait(timeout=5)
            A.write_new(self.directory/"original-SSH-exit.json", V.go_json({"exit": self.exit_code}))
        V.need(self.exit_code == 0, "original_remote_SSH_exit_zero_required")
        final = V.json_bytes(self.fetch("final-receipts.json")); cleanup = V.json_bytes(self.fetch("cleanup.json"))
        for value in (final, cleanup):
            V.need(value["pair_id"] == self.pair["pair_id"] and value["manifest_sha256"] == self.pair["manifest_sha256"], "original_remote_close_pair_manifest")
        r = cleanup["resources"]
        V.need(cleanup["cleanup_known"] is True and cleanup["stdin_reader_terminated"] is True and
               0 <= cleanup["elapsed_ms"] <= 5000 and r["close_requested"] is True and r["close_completed"] is True and
               r["active_connections"] == 0 and final["resources"]["close_completed"] is True and
               final["resources"]["active_connections"] == 0 and final["snapshot_name"] == "final", "remote_known_zero_original_close")
        self.log.close()
        if not self.remote_identity_proven:
            # A late READY may arrive after the process has already exited, so
            # a live /proc executable witness can no longer be honestly minted.
            # Preserve its original final cleanup, prohibit further dispatch,
            # and leave exact file cleanup to the operator's bounded recovery.
            self.fetch("peer.json"); self.fetch("manifest.json")
            if not (self.directory/"startup-identity-unproven.json").exists():
                A.write_new(self.directory/"startup-identity-unproven.json", V.go_json({"original_SSH_exit":self.exit_code,
                    "remote_identity_proven":False,"files":self.files}, sort=True))
            V.need(False, "startup_remote_identity_unproven_no_deletion_or_next_peer")
        if self.gone is None:
            self.gone = self.batch.rpc("gone", {"pid": self.ready["process"]["pid"]})
        V.need(self.gone["boot_id"] == self.ready["process"]["boot_id"] and
               (self.gone["stat_base64"] is None or stat_identity(V.b64(self.gone["stat_base64"])) !=
                {k: self.ready["process"][k] for k in ("pid", "start_ticks")}), "original_remote_process_no_longer_live")
        if not self.archived:
            A.write_new(self.directory/"process-gone.json", V.go_json(self.gone, sort=True))
            self.batch.event("final_archived", self.pair["pair_id"], files=self.files, gone_rpc=self.batch.last_rpc)
            self.archived = True
        expected = {f"runtime/{self.pair['pair_id']}/{name}": meta for name, meta in self.files.items()}
        expected.update({rel: meta for rel, meta in self.batch.inputs["files"].items() if rel.startswith(f"inputs/{self.pair['pair_id']}/")})
        if self.delete_sent and self.deletion is None:
            if self.absence is None:
                self.absence = self.batch.rpc("absence", {"pair": self.pair["pair_id"]})
                A.write_new(self.directory/"unknown-delete-absence.json", V.go_json(self.absence, sort=True))
            V.need(False, "original_remote_delete_unknown_no_next_peer_inspect_only")
        if not self.delete_sent:
            self.delete_sent = True
            self.deletion = self.batch.rpc("delete", {"pair": self.pair["pair_id"], "files": expected, "runtime_names": list(self.files)})
        V.need(self.deletion == {"event": "deleted", "pair": self.pair["pair_id"], "files": expected, "paths_absent": True}, "exact_archived_owned_remote_pair_removed")
        A.write_new(self.directory/"remote-delete.json", V.go_json(self.deletion, sort=True))
        self.batch.event("pair_removed", self.pair["pair_id"], rpc=self.batch.last_rpc)
        self.closed = True


def validate_build(value, binary):
    machine = int.from_bytes(binary[18:20], "little") if len(binary) >= 20 else 0
    V.need(value["schema"] == "netpilot.fair20-peer-build.v1" and value["exit_code"] == 0 and
           value["goos"] == "linux" and value["goarch"] in ("amd64", "arm64") and
           binary[:6] == b"\x7fELF\x02\x01" and machine == {"amd64": 62, "arm64": 183}[value["goarch"]] and
           value["artifact_sha256"] == V.sha(binary) and re.fullmatch(r"[0-9a-f]{64}", value["source_before_sha256"]) and
           value["source_before_sha256"] == value["source_after_sha256"] and value["go_version"] and
           isinstance(value["argv"], list) and value["argv"], "original_remote_binary_build_tuple")


def verify(directory, batch):
    """Reparse retained original transport evidence; never contact remote host."""
    directory = Path(directory); inputs = V.read_json(directory/"remote/inputs.json")
    V.need(inputs["transport_kind"] == "ssh-exec-v1" and inputs["global_run_id"] == batch["global_run_id"] and
           inputs["mode"] == batch["mode"] and inputs["input_sha256"] == V.sha(A.bounded_file(directory/"batch.json")), "remote_frozen_batch_identity")
    binary = A.bounded_file(directory/"remote/peer-binary", 512*1024*1024)
    build = A.bounded_file(directory/"remote/build-provenance.json")
    validate_build(V.json_bytes(build), binary)
    V.need(V.sha(binary) == inputs["binary_sha256"] and V.sha(build) == inputs["build_provenance_sha256"] and
           V.sha(A.bounded_file(directory/"remote/known-hosts")) == inputs["known_hosts_sha256"] and
           V.sha(A.bounded_file(directory/"remote/controller-source.py")) == inputs["controller_sha256"], "original_remote_tools_and_host_identity")
    pairs = A.planned(batch["global_run_id"], batch["mode"]); pair_ids = [p["pair_id"] for p in pairs]
    expected_inputs = {}
    for pair in pair_ids:
        for name in ("plan.json", "owned-leaf-key.pem", "manifest.json"):
            raw = A.bounded_file(directory/f"plans/{pair}/{name}")
            expected_inputs[f"inputs/{pair}/{name}"] = {"sha256": V.sha(raw), "bytes": len(raw), "mode": 0o600}
    V.need(inputs["files"] == expected_inputs, "all_frozen_remote_plan_key_manifest_bytes")
    events = [V.json_bytes(line) for line in A.bounded_file(directory/"remote/events.jsonl").splitlines()]
    V.need([e["sequence"] for e in events] == list(range(1, len(events)+1)) and
           all(a["monotonic_ns"] <= b["monotonic_ns"] for a, b in zip(events, events[1:])), "original_controller_event_order")
    def rpc(name, action):
        V.need(re.fullmatch(r"rpc-[0-9]{4}", name), "exact_retained_remote_operation")
        request = V.read_json(directory/f"remote/{name}-request.json")
        V.need(request["action"] == action and request["arguments"]["global_run_id"] == batch["global_run_id"] and
               V.read_json(directory/f"remote/{name}-exit.json")["exit"] == 0, "original_remote_operation_identity_exit")
        return request["arguments"], V.read_json(directory/f"remote/{name}-stdout.json")
    operation_paths = sorted((directory/"remote").glob("rpc-*-request.json"))
    V.need([p.name for p in operation_paths] == [f"rpc-{n:04d}-request.json" for n in range(1,len(operation_paths)+1)], "all_original_remote_operations_retained")
    _, initialized = rpc("rpc-0001", "init")
    V.need(initialized["event"] == "initialized" and initialized["root"] == inputs["root"], "original_fresh_remote_root")
    uploaded_files = {}; upload_operations = []
    for path in operation_paths[1:]:
        request = V.read_json(path); name = path.name.removesuffix("-request.json")
        args, response = rpc(name, request["action"])
        V.need(args["root_identity"] == [initialized["root_device"],initialized["root_inode"]], "same_owned_remote_root_inode")
        if request["action"] == "put":
            rel = args["path"]; meta = {k: args[k] for k in ("sha256","bytes","mode")}
            V.need(rel not in uploaded_files and response == {"event":"uploaded","path":rel,**meta}, "original_unique_remote_upload")
            uploaded_files[rel] = meta
            upload_operations.append(int(name[4:]))
        elif request["action"] == "fetch":
            V.need(re.fullmatch(r"runtime/[0-9a-f]{16}/(?:peer|manifest|final-receipts|cleanup|snapshot-[a-z][a-z0-9-]{0,95})\.json", args["path"]), "no_private_key_public_export")
        else: V.need(request["action"] in ("process","gone","delete","finish"), "only_fixed_owned_remote_operations")
    V.need(uploaded_files == {"peer":{"sha256":inputs["binary_sha256"],"bytes":len(binary),"mode":0o700},**expected_inputs}, "all_exact_remote_material_uploaded_once")
    def one(kind, pair=None):
        values = [e for e in events if e["kind"] == kind and e["pair_id"] == pair]
        V.need(len(values) == 1, "one_original_remote_"+kind)
        return values[0]
    uploaded = one("all_inputs_uploaded"); previous = None; previous_delete_rpc = 0
    for index, pair in enumerate(pair_ids):
        base = directory/f"peer/{pair}"; ready_event = one("ready", pair)
        V.need(uploaded["sequence"] < ready_event["sequence"], "all_material_before_remote_dispatch")
        if previous: V.need(previous["sequence"] < ready_event["sequence"], "previous_owned_remote_cleanup_before_next_peer")
        V.need(max(upload_operations) < int(ready_event["witness_rpc"][4:]) and
               previous_delete_rpc < int(ready_event["witness_rpc"][4:]), "original_upload_delete_before_next_remote_READY_RPC")
        process = V.read_json(directory/f"peer/{pair}-process.json")
        V.need(process["transport_kind"] == "ssh-exec-v1" and identity(process["witness"], inputs["ssh_sha256"])["pid"] == process["pid"] and
               process["argv"][-2] == inputs["host"] and process["argv"][-1].startswith("exec "), "actual_local_SSH_transport_not_remote_PID")
        replies = [V.json_bytes(line) for line in A.bounded_file(base/"control-stdout.jsonl").splitlines()]
        commands = [V.json_bytes(line) for line in A.bounded_file(base/"control-stdin.jsonl").splitlines()]
        peer = V.read_json(base/"peer.json"); witness = V.read_json(base/"remote-process-witness.json")
        args, raw_witness = rpc(ready_event["witness_rpc"], "process")
        V.need(raw_witness.get("event") == "process" and witness == raw_witness and args["pid"] == peer["process"]["pid"] and
               replies[0]["event"] == "ready" and replies[0]["pair_id"] == pair and replies[0]["process"] == peer["process"] == identity(witness, inputs["binary_sha256"]) and
               replies[0]["manifest_sha256"] == peer["manifest_sha256"], "raw_remote_READY_proc_executable_join")
        V.need(witness["boot_id"] == initialized["boot_id"], "same_actual_remote_host_boot")
        V.need(len(replies) == len(commands)+1 and commands[-1] == {"command": "close", "request_id": "owned-close"} and
               sum(c["command"] == "close" for c in commands) == 1 and V.read_json(base/"original-SSH-exit.json")["exit"] == 0,
               "original_remote_close_once_exit_zero")
        for n, (command, reply) in enumerate(zip(commands, replies[1:]), 1):
            V.need(reply["pair_id"] == pair and reply["request_sequence"] == n and reply["request_id"] == command["request_id"], "original_remote_control_correlation")
            if command["command"] == "snapshot":
                V.need(reply["event"] == "snapshot" and reply["file"] == "snapshot-"+command["name"]+".json", "original_remote_snapshot_control")
            else: V.need(n == len(commands) and reply["event"] == "closed" and reply["cleanup_known"] is True, "original_remote_closed_control")
        files = {}; archive_events = {}
        for event in [e for e in events if e["kind"] == "file_archived" and e["pair_id"] == pair]:
            name = event["name"]; raw = A.bounded_file(base/name); meta = {"sha256": V.sha(raw), "bytes": len(raw), "mode": 0o600}
            args, fetch = rpc(event["rpc"], "fetch")
            V.need(name not in files and args["path"] == f"runtime/{pair}/{name}" and fetch["event"] == "fetched" and
                   fetch["path"] == args["path"] and V.b64(fetch["body_base64"]) == raw and all(fetch[k] == event[k] == v for k,v in meta.items()), "raw_remote_file_hash_archive")
            files[name] = meta
            archive_events[name] = event
        V.need({"peer.json", "manifest.json", "final-receipts.json", "cleanup.json"} <= set(files), "complete_remote_original_archive")
        V.need(max(archive_events[n]["sequence"] for n in ("peer.json","manifest.json")) < ready_event["sequence"],
               "actual_remote_manifest_archived_before_READY")
        for command in commands[:-1]:
            name = "snapshot-"+command["name"]+".json"
            V.need(name in files, "every_remote_snapshot_archived")
            snapshots = [e for e in events if e["kind"] == "snapshot_archived" and e["pair_id"] == pair and e["name"] == command["name"]]
            V.need(len(snapshots) == 1 and snapshots[0]["sha256"] == files[name]["sha256"] and
                   archive_events[name]["sequence"] < snapshots[0]["sequence"], "original_snapshot_file_then_snapshot_archive")
        V.need({e["name"] for e in events if e["kind"] == "snapshot_archived" and e["pair_id"] == pair} ==
               {c["name"] for c in commands[:-1]}, "no_unrequested_snapshot_archive_event")
        final = one("final_archived", pair); removed = one("pair_removed", pair); staged = one("receipts_staged", pair)
        V.need(one("close_sent", pair)["sequence"] < final["sequence"] < removed["sequence"] < staged["sequence"] and
               final["files"] == files and all(e["sequence"] < final["sequence"] for e in events if e["kind"] == "file_archived" and e["pair_id"] == pair), "durable_final_archive_before_owned_deletion_ACK")
        args, gone = rpc(final["gone_rpc"], "gone")
        V.need(gone.get("event") == "process_observed" and gone == V.read_json(base/"process-gone.json") and args["pid"] == peer["process"]["pid"] and
               gone["boot_id"] == peer["process"]["boot_id"] and (gone["stat_base64"] is None or stat_identity(V.b64(gone["stat_base64"])) !=
               {k: peer["process"][k] for k in ("pid", "start_ticks")}), "original_remote_process_terminated_not_PID_reused")
        expected = {f"runtime/{pair}/{name}": meta for name,meta in files.items()}
        expected.update({rel: meta for rel,meta in expected_inputs.items() if rel.startswith(f"inputs/{pair}/")})
        args, deletion = rpc(removed["rpc"], "delete")
        V.need(deletion == V.read_json(base/"remote-delete.json") == {"event": "deleted", "pair": pair, "files": expected, "paths_absent": True} and
               args["pair"] == pair and args["files"] == expected and set(args["runtime_names"]) == set(files), "exact_owned_remote_deletion_after_archive")
        V.need(max(int(e["rpc"][4:]) for e in archive_events.values()) < int(final["gone_rpc"][4:]) < int(removed["rpc"][4:]),
               "original_remote_fetch_gone_delete_RPC_order")
        health = one("health_staged", pair)
        V.need(health["arm_run_id"] == A.arm_id(batch["global_run_id"], pair, "native_fallback"), "one_exact_remote_native_health_arm")
        V.need(ready_event["sequence"] < health["sequence"] < one("close_sent", pair)["sequence"], "remote_health_ACK_during_original_live_peer")
        if health:
            snapshots = [e for e in events if e["kind"] == "snapshot_archived" and e["pair_id"] == pair and e["sha256"] == health["snapshot_sha256"]]
            V.need(len(snapshots) == 1 and snapshots[0]["sequence"] < health["sequence"], "raw_remote_health_snapshot_before_ACK")
            snapshot = V.read_json(base/("snapshot-"+snapshots[0]["name"]+".json"))
            name = "snapshot-"+snapshots[0]["name"]+".json"
            V.need(name in files and V.sha(A.bounded_file(base/name)) == snapshots[0]["sha256"] == health["snapshot_sha256"] and
                   len([c for c in commands[:-1] if c["name"] == snapshots[0]["name"]]) == 1, "health_original_requested_snapshot_bytes")
            envelope = V.read_json(directory/f"staged/health-{health['arm_run_id']}.json")
            V.need(envelope["source_receipts"] == snapshot["source_receipts"] and envelope["proxy_receipts"] == snapshot["proxy_receipts"], "remote_health_rows_unmodified")
        if index+1 < len(pair_ids):
            V.need(one("ready", pair_ids[index+1])["sequence"] < staged["sequence"], "next_remote_READY_before_previous_Android_ACK")
        previous = removed
        previous_delete_rpc = int(removed["rpc"][4:])
    finished = one("batch_removed")
    V.need(finished["sequence"] > max(e["sequence"] for e in events if e["kind"] == "receipts_staged"), "remote_batch_removed_after_all_pair_ACKs")
    args, result = rpc(finished["rpc"], "finish")
    V.need(result == {"event": "finished", "root": inputs["root"], "paths_absent": True} and
           args["binary_sha256"] == inputs["binary_sha256"] and int(finished["rpc"][4:]) > previous_delete_rpc, "original_owned_remote_batch_absent")
    return inputs
