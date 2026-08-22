"""Deterministic SSH transport custody controls; no SSH, SDK, ADB or network."""
from copy import deepcopy
import io
import json
from pathlib import Path
import shlex
import subprocess
import sys
import tempfile
from types import SimpleNamespace
import unittest
from unittest import mock

ROOT = Path(__file__).resolve().parents[2]
sys.path.insert(0, str(ROOT/"scripts/targetlab"))
import android_scoped_authority_fair20 as A
import android_scoped_authority_fair20_remote_peer as R
import verify_scoped_authority_fair20_report as V


BOOT = "11111111-2222-3333-4444-555555555555"


def stat(pid, ticks=987):
    # Linux comm may contain both spaces and closing parentheses.
    return (str(pid)+" (owned peer ) with space) "+" ".join(["S"]+["0"]*18+[str(ticks)]+["0"]*5)).encode()


def witness(pid, sha, ticks=987):
    return {"stat_before_base64": A.ENCODE(stat(pid,ticks)), "stat_after_base64": A.ENCODE(stat(pid,ticks)),
            "boot_id": BOOT, "executable": "/owned/peer", "executable_sha256": sha}


class FakeRemote:
    """Models only producer bytes and SSH replies, never opens a socket/process."""
    def __init__(self):
        self.files = {}; self.commands = []; self.processes = []; self.fail_fetch = None
        self.peer_sha = None; self.local_sha = None

    def run(self, argv, input=None, **kwargs):
        parts = shlex.split(argv[-1]); action, root, data = parts[3:]
        args = json.loads(data); self.commands.append((action,deepcopy(args)))
        if action == "init":
            result = {"event":"initialized","root":root,"root_device":12,"root_inode":34,"boot_id":BOOT}
        elif action == "put":
            assert args["path"] not in self.files
            assert V.sha(input) == args["sha256"] and len(input)==args["bytes"]
            self.files[args["path"]]=(input,args["mode"])
            result={"event":"uploaded","path":args["path"],**{k:args[k] for k in ("sha256","bytes","mode")}}
        elif action == "fetch":
            raw,mode=self.files[args["path"]]
            result={"event":"fetched","path":args["path"],"body_base64":A.ENCODE(raw),"sha256":V.sha(raw),"bytes":len(raw),"mode":mode}
            if self.fail_fetch:
                self.fail_fetch(result)
        elif action == "process": result={"event":"process",**witness(args["pid"],self.peer_sha)}
        elif action == "gone": result={"event":"process_observed","boot_id":BOOT,"stat_base64":None}
        elif action == "delete":
            for path,meta in args["files"].items():
                raw,mode=self.files[path]; assert meta=={"sha256":V.sha(raw),"bytes":len(raw),"mode":mode}
            actual={path for path in self.files if path.startswith(("inputs/"+args["pair"]+"/","runtime/"+args["pair"]+"/"))}
            assert actual == set(args["files"])
            for path in actual: del self.files[path]
            result={"event":"deleted","pair":args["pair"],"files":args["files"],"paths_absent":True}
        elif action == "finish":
            assert set(self.files)=={"peer"}; assert V.sha(self.files["peer"][0])==args["binary_sha256"]
            self.files.clear(); result={"event":"finished","root":root,"paths_absent":True}
        elif action == "absence":
            result={"event":"absence_observed","pair":args["pair"],"paths_absent":not any(path.startswith(("inputs/"+args["pair"]+"/","runtime/"+args["pair"]+"/")) for path in self.files)}
        else: raise AssertionError(action)
        return SimpleNamespace(returncode=0,stdout=V.go_json(result),stderr=b"")

    def popen(self, argv, **kwargs):
        process=mock.Mock(); process.pid=100; process.args=argv; process.stdin=io.BytesIO()
        process.wait.return_value=0; process.poll.return_value=None
        self.processes.append(process)
        return process

    def line(self, peer, timeout):
        pair=peer.pair["pair_id"]; prefix="runtime/"+pair+"/"
        if peer.ready is None:
            process={"pid":200,"start_ticks":987,"boot_id":BOOT}
            value={"event":"ready","pair_id":pair,"manifest_sha256":peer.pair["manifest_sha256"],"process":process}
            public={"pair_id":pair,"manifest_sha256":peer.pair["manifest_sha256"],"process":process}
            self.files[prefix+"peer.json"]=(V.go_json(public),0o600)
            self.files[prefix+"manifest.json"]=self.files["inputs/"+pair+"/manifest.json"]
        else:
            command=json.loads(peer.process.stdin.getvalue().splitlines()[-1])
            if command["command"]=="snapshot":
                name="snapshot-"+command["name"]+".json"
                raw=V.go_json({"pair_id":pair,"manifest_sha256":peer.pair["manifest_sha256"],"snapshot_name":command["name"],
                               "source_receipts":[],"proxy_receipts":[]})
                self.files[prefix+name]=(raw,0o600)
                value={"event":"snapshot","pair_id":pair,"file":name,"request_id":command["request_id"],"request_sequence":peer.sequence}
            else:
                resources={"close_requested":True,"close_completed":True,"active_connections":0}
                final={"pair_id":pair,"manifest_sha256":peer.pair["manifest_sha256"],"snapshot_name":"final","resources":resources,
                       "source_receipts":[],"proxy_receipts":[]}
                cleanup={"pair_id":pair,"manifest_sha256":peer.pair["manifest_sha256"],"cleanup_known":True,"stdin_reader_terminated":True,
                         "elapsed_ms":12,"resources":resources}
                self.files[prefix+"final-receipts.json"]=(V.go_json(final),0o600)
                self.files[prefix+"cleanup.json"]=(V.go_json(cleanup),0o600)
                value={"event":"closed","pair_id":pair,"request_id":"owned-close","request_sequence":peer.sequence,"cleanup_known":True}
        with (peer.directory/"control-stdout.jsonl").open("ab") as output: output.write(V.go_json(value)+b"\n")
        return value


class RemoteControls(unittest.TestCase):
    def setUp(self):
        temp=tempfile.TemporaryDirectory(prefix="netpilot-remote-offline-"); self.addCleanup(temp.cleanup)
        self.root=Path(temp.name); self.directory=self.root/"receipt"; self.directory.mkdir(); (self.directory/"peer").mkdir()
        self.fake=FakeRemote(); self.global_id="0123456789abcdef"
        self.binary=bytearray(32); self.binary[:6]=b"\x7fELF\x02\x01"; self.binary[18:20]=(62).to_bytes(2,"little")
        (self.root/"peer").write_bytes(self.binary); (self.root/"ssh").write_bytes(b"offline-SSH-executable")
        self.fake.peer_sha=V.sha(self.binary); self.fake.local_sha=V.sha((self.root/"ssh").read_bytes())
        (self.root/"known-hosts").write_bytes(b"offline pinned host public key\n")
        build={"schema":"netpilot.fair20-peer-build.v1","artifact_sha256":self.fake.peer_sha,"source_before_sha256":"a"*64,
               "source_after_sha256":"a"*64,"goos":"linux","goarch":"amd64","go_version":"offline-synthetic","argv":["offline-build"],"exit_code":0}
        (self.root/"build.json").write_bytes(V.go_json(build))
        self.args=SimpleNamespace(peer_ssh_host="tester@peer.example.test",peer_remote_root="/root/netpilot-fair20-"+self.global_id,
                                  peer_known_hosts=self.root/"known-hosts",remote_peer_binary=self.root/"peer",remote_peer_build_provenance=self.root/"build.json")
        self.plans={}; entries=[]
        for pair in A.planned(self.global_id,"smoke"):
            identifier=pair["pair_id"]; out=self.directory/"plans"/identifier; out.mkdir(parents=True)
            for name,raw in (("plan.json",V.go_json({"pair_id":identifier})),("owned-leaf-key.pem",b"offline-private-key-"+identifier.encode()),
                             ("manifest.json",V.go_json({"run_id":identifier}))): A.write_new(out/name,raw)
            self.plans[identifier]=out; entries.append({"pair_id":identifier,"manifest_sha256":V.sha(A.bounded_file(out/"manifest.json"))})
        self.batch={"global_run_id":self.global_id,"mode":"smoke","pairs":entries}
        A.write_new(self.directory/"batch.json",V.go_json(self.batch))
        for patch in (mock.patch.object(R.subprocess,"run",side_effect=self.fake.run),
                      mock.patch.object(R.subprocess,"Popen",side_effect=self.fake.popen),
                      mock.patch.object(R.shutil,"which",return_value=str(self.root/"ssh")),
                      mock.patch.object(R,"local_witness",side_effect=lambda pid:witness(pid,self.fake.local_sha)),
                      mock.patch.object(R.RemotePeer,"line",autospec=True,side_effect=self.fake.line)):
            patch.start(); self.addCleanup(patch.stop)

    def start_batch(self):
        batch=R.RemoteBatch(self.args,self.directory,self.batch,self.plans); batch.prepare(); return batch

    def complete(self):
        batch=self.start_batch(); previous=None
        for entry in self.batch["pairs"]:
            peer=batch.open(entry,self.directory/"peer"/entry["pair_id"])
            self.addCleanup(peer.log.close)
            if previous: batch.event("receipts_staged",previous)
            arm=A.arm_id(self.global_id,entry["pair_id"],"native_fallback")
            raw=peer.snapshot("health-"+arm+"-1")
            envelope={"source_receipts":[],"proxy_receipts":[]}
            A.write_new(self.directory/f"staged/health-{arm}.json",V.go_json(envelope))
            batch.event("health_staged",entry["pair_id"],arm_run_id=arm,snapshot_sha256=V.sha(raw))
            peer.close(); previous=entry["pair_id"]
        batch.event("receipts_staged",previous); batch.finish()
        return batch

    def test_complete_raw_remote_proof_has_separate_identities_and_ordered_cleanup(self):
        batch=self.complete(); self.assertEqual({},self.fake.files)
        result=R.verify(self.directory,self.batch)
        self.assertEqual("ssh-exec-v1",result["transport_kind"])
        for entry in self.batch["pairs"]:
            pair=entry["pair_id"]; local=V.read_json(self.directory/f"peer/{pair}-process.json")
            remote=V.read_json(self.directory/f"peer/{pair}/peer.json")
            self.assertEqual(100,local["pid"]); self.assertEqual(200,remote["process"]["pid"])
        self.assertEqual(3,len([e for e in batch.events if e["kind"]=="close_sent"]))

    def test_unknown_close_observes_same_handle_and_does_not_resend(self):
        batch=self.start_batch(); peer=batch.open(self.batch["pairs"][0],self.directory/"peer"/self.batch["pairs"][0]["pair_id"])
        self.addCleanup(peer.log.close); original=peer.process
        with mock.patch.object(peer,"line",side_effect=V.Rejected("observation timeout")):
            with self.assertRaises(V.Rejected): peer.close()
        self.assertTrue(peer.close_sent); self.assertFalse(peer.closed); self.assertIs(original,peer.process)
        peer.close()
        self.assertEqual(1,len(peer.process.stdin.getvalue().splitlines()))

    def test_exit255_never_fetches_final_or_deletes_owned_files(self):
        batch=self.start_batch(); peer=batch.open(self.batch["pairs"][0],self.directory/"peer"/self.batch["pairs"][0]["pair_id"])
        self.addCleanup(peer.log.close); peer.process.wait.return_value=255
        with self.assertRaisesRegex(V.Rejected,"original_remote_SSH_exit_zero"): peer.close()
        self.assertFalse(peer.closed); self.assertFalse(any(a=="delete" for a,_ in self.fake.commands))

    def test_truncated_or_symlink_like_fetch_cannot_be_archived_or_acknowledged(self):
        batch=self.start_batch()
        for mutate in (lambda v:v.update(bytes=v["bytes"]+1),lambda v:v.update(sha256="f"*64),lambda v:v.update(mode=0o777)):
            self.fake.fail_fetch=mutate
            holder=R.RemotePeer.__new__(R.RemotePeer); holder.batch=batch
            holder.pair=self.batch["pairs"][0]; holder.directory=self.directory/"missing"; holder.files={}
            self.fake.files["runtime/"+holder.pair["pair_id"]+"/manifest.json"]=(b"original",0o600)
            with self.assertRaises(V.Rejected): holder.fetch("manifest.json")
            self.assertFalse((holder.directory/"manifest.json").exists())

    def test_raw_PID_boot_exe_snapshot_or_exit_tampering_rejected_offline(self):
        self.complete(); pair=self.batch["pairs"][0]["pair_id"]; base=self.directory/f"peer/{pair}"
        cases=[(base/"peer.json",lambda v:v["process"].update(pid=100)),
               (base/"remote-process-witness.json",lambda v:v.update(boot_id="aaaaaaaa-bbbb-cccc-dddd-eeeeeeeeeeee")),
               (base/"remote-process-witness.json",lambda v:v.update(executable_sha256="f"*64)),
               (base/"original-SSH-exit.json",lambda v:v.update(exit=255)),
               (base/"remote-delete.json",lambda v:v.update(paths_absent=False))]
        for path,change in cases:
            with self.subTest(path=path.name):
                raw=path.read_bytes(); value=json.loads(raw); change(value); path.write_bytes(V.go_json(value))
                with self.assertRaises(V.Rejected): R.verify(self.directory,self.batch)
                path.write_bytes(raw)
        snapshot=next(base.glob("snapshot-*.json")); original=snapshot.read_bytes(); snapshot.write_bytes(original+b" ")
        with self.assertRaises(V.Rejected): R.verify(self.directory,self.batch)

    def test_cleanup_or_ack_order_tampering_rejected(self):
        batch=self.complete(); path=self.directory/"remote/events.jsonl"; original=path.read_bytes()
        for kinds in (("final_archived","pair_removed"),("snapshot_archived","health_staged"),("ready","receipts_staged")):
            with self.subTest(kinds=kinds):
                events=deepcopy(batch.events)
                if kinds[0]=="ready":
                    left=next(i for i,e in enumerate(events) if e["kind"]=="ready" and e["pair_id"]==self.batch["pairs"][1]["pair_id"])
                    right=next(i for i,e in enumerate(events) if e["kind"]=="receipts_staged" and e["pair_id"]==self.batch["pairs"][0]["pair_id"])
                else:
                    pair=self.batch["pairs"][0]["pair_id"]
                    left=next(i for i,e in enumerate(events) if e["kind"]==kinds[0] and e["pair_id"]==pair)
                    right=next(i for i,e in enumerate(events) if e["kind"]==kinds[1] and e["pair_id"]==pair)
                events[left],events[right]=events[right],events[left]
                for n,e in enumerate(events,1): e["sequence"]=n; e["monotonic_ns"]=n
                path.write_bytes(b"\n".join(V.go_json(e) for e in events)+b"\n")
                with self.assertRaises(V.Rejected): R.verify(self.directory,self.batch)
                path.write_bytes(original)

    def test_partial_flags_changed_build_and_unsafe_root_refused_before_SSH(self):
        with mock.patch.object(R.subprocess,"run",side_effect=AssertionError("no external operation")):
            self.args.peer_known_hosts=None
            with self.assertRaises(V.Rejected): self.start_batch()
            self.args.peer_known_hosts=self.root/"known-hosts"; self.args.peer_remote_root="/root"
            with self.assertRaises(V.Rejected): self.start_batch()
        value=V.read_json(self.root/"build.json"); value["source_after_sha256"]="b"*64
        with self.assertRaises(V.Rejected): R.validate_build(value,bytes(self.binary))

    def test_remote_helper_syntax_and_stat_identity_with_ambiguous_comm(self):
        compile(R.REMOTE,"bounded-remote-helper","exec")
        self.assertEqual({"pid":123,"start_ticks":987},R.stat_identity(stat(123)))
        value=witness(123,"a"*64); value["stat_after_base64"]=A.ENCODE(stat(123,988))
        with self.assertRaises(V.Rejected): R.identity(value,"a"*64)

    def test_constructor_retained_before_preparation_and_timeout_keeps_raw_unknown(self):
        batch=R.RemoteBatch(self.args,self.directory,self.batch,self.plans)
        self.assertEqual([],self.fake.commands)
        with mock.patch.object(R.subprocess,"run",side_effect=subprocess.TimeoutExpired("offline-SSH",10,output=b"partial",stderr=b"observation")):
            with self.assertRaises(subprocess.TimeoutExpired): batch.prepare()
        self.assertEqual(1,batch.calls); self.assertFalse(batch.prepared)
        self.assertEqual(b"partial",(self.directory/"remote/rpc-0001-stdout.json").read_bytes())
        self.assertEqual({"exit":None,"status":"observation_timeout"},V.read_json(self.directory/"remote/rpc-0001-exit.json"))

    def test_delete_observation_loss_is_readonly_reconciled_without_restart_or_resend(self):
        batch=self.start_batch(); peer=batch.open(self.batch["pairs"][0],self.directory/"peer"/self.batch["pairs"][0]["pair_id"])
        self.addCleanup(peer.log.close)
        def lost(argv,**kwargs):
            result=self.fake.run(argv,**kwargs)
            if shlex.split(argv[-1])[3]=="delete": raise subprocess.TimeoutExpired("offline-SSH",10,output=result.stdout)
            return result
        with mock.patch.object(R.subprocess,"run",side_effect=lost):
            with self.assertRaises(subprocess.TimeoutExpired): peer.close()
        with self.assertRaisesRegex(V.Rejected,"delete_unknown"): peer.close()
        self.assertTrue(peer.archived); self.assertFalse(peer.closed)
        self.assertTrue(V.read_json(peer.directory/"unknown-delete-absence.json")["paths_absent"])
        self.assertEqual(1,len([a for a,_ in self.fake.commands if a=="delete"]))
        self.assertEqual(1,len(peer.process.stdin.getvalue().splitlines()))
        with self.assertRaises(V.Rejected): batch.open(self.batch["pairs"][1],self.directory/"peer"/self.batch["pairs"][1]["pair_id"])

    def test_late_snapshot_reply_is_archived_before_one_close_is_accepted(self):
        batch=self.start_batch(); peer=batch.open(self.batch["pairs"][0],self.directory/"peer"/self.batch["pairs"][0]["pair_id"])
        self.addCleanup(peer.log.close)
        with mock.patch.object(peer,"line",side_effect=V.Rejected("snapshot observation timeout")):
            with self.assertRaises(V.Rejected): peer.snapshot("health-late-1")
        pair=peer.pair["pair_id"]; name="snapshot-health-late-1.json"
        self.fake.files[f"runtime/{pair}/{name}"]=(V.go_json({"pair_id":pair,"manifest_sha256":peer.pair["manifest_sha256"],
            "snapshot_name":"health-late-1","source_receipts":[],"proxy_receipts":[]}),0o600)
        delayed={"event":"snapshot","pair_id":pair,"file":name,"request_id":"health-late-1","request_sequence":1}
        replies=[delayed]
        def late(timeout):
            if replies:
                value=replies.pop()
                with (peer.directory/"control-stdout.jsonl").open("ab") as out: out.write(V.go_json(value)+b"\n")
                return value
            return self.fake.line(peer,timeout)
        with mock.patch.object(peer,"line",side_effect=late): peer.close()
        self.assertTrue(peer.closed); self.assertTrue((peer.directory/name).is_file())
        self.assertEqual(["snapshot","close"],[json.loads(x)["command"] for x in peer.process.stdin.getvalue().splitlines()])

    def test_health_stage_cannot_be_omitted_or_file_archive_delayed_past_ACK(self):
        batch=self.complete(); path=self.directory/"remote/events.jsonl"; original=path.read_bytes()
        events=[e for e in deepcopy(batch.events) if e["kind"]!="health_staged"]
        for n,e in enumerate(events,1): e["sequence"]=n; e["monotonic_ns"]=n
        path.write_bytes(b"\n".join(V.go_json(e) for e in events)+b"\n")
        with self.assertRaises(V.Rejected): R.verify(self.directory,self.batch)
        path.write_bytes(original)
        events=deepcopy(batch.events); pair=self.batch["pairs"][0]["pair_id"]
        left=next(i for i,e in enumerate(events) if e["kind"]=="file_archived" and e["pair_id"]==pair and e["name"].startswith("snapshot-"))
        right=next(i for i,e in enumerate(events) if e["kind"]=="health_staged" and e["pair_id"]==pair)
        events.insert(right+1,events.pop(left))
        for n,e in enumerate(events,1): e["sequence"]=n; e["monotonic_ns"]=n
        path.write_bytes(b"\n".join(V.go_json(e) for e in events)+b"\n")
        with self.assertRaises(V.Rejected): R.verify(self.directory,self.batch)

    def test_startup_READY_timeout_closes_once_and_archives_without_minting_identity(self):
        batch=self.start_batch(); entry=self.batch["pairs"][0]
        with mock.patch.object(R.RemotePeer,"line",side_effect=V.Rejected("initial READY observation timeout")):
            with self.assertRaises(V.Rejected): batch.open(entry,self.directory/"peer"/entry["pair_id"])
        peer=batch.active; self.addCleanup(peer.log.close)
        with self.assertRaisesRegex(V.Rejected,"startup_remote_identity_unproven"): peer.close()
        self.assertEqual(1,len(peer.process.stdin.getvalue().splitlines()))
        self.assertEqual(0,V.read_json(peer.directory/"original-SSH-exit.json")["exit"])
        self.assertTrue((peer.directory/"cleanup.json").is_file())
        self.assertFalse(peer.closed); self.assertFalse(any(a=="delete" for a,_ in self.fake.commands))

    def test_independent_hosts_may_have_equal_numeric_PIDs(self):
        original=self.fake.popen
        def same_pid(argv,**kwargs):
            process=original(argv,**kwargs); process.pid=200; return process
        with mock.patch.object(R.subprocess,"Popen",side_effect=same_pid): self.complete()
        R.verify(self.directory,self.batch)

    def test_all60_frozen_material_uploads_finish_before_first_live_peer(self):
        self.global_id="fedcba9876543210"; self.plans={}; entries=[]
        for pair in A.planned(self.global_id,"full"):
            identifier=pair["pair_id"]; out=self.directory/"plans"/identifier; out.mkdir(parents=True)
            for name in ("plan.json","owned-leaf-key.pem","manifest.json"):
                A.write_new(out/name,V.go_json({"pair":identifier,"role":name}))
            self.plans[identifier]=out; entries.append({"pair_id":identifier,"manifest_sha256":V.sha(A.bounded_file(out/"manifest.json"))})
        self.batch={"global_run_id":self.global_id,"mode":"full","pairs":entries}
        (self.directory/"batch.json").write_bytes(V.go_json(self.batch))
        self.args.peer_remote_root="/root/netpilot-fair20-"+self.global_id
        batch=self.start_batch()
        self.assertEqual(181,len([a for a,_ in self.fake.commands if a=="put"]))
        self.assertEqual(180,len(batch.inputs["files"])); self.assertEqual([],self.fake.processes)

    def test_RPC_delete_cannot_precede_original_final_fetch_even_with_ordered_events(self):
        batch=self.complete(); pair=self.batch["pairs"][0]["pair_id"]
        final_fetch=next(e["rpc"] for e in batch.events if e["kind"]=="file_archived" and e["pair_id"]==pair and e["name"]=="final-receipts.json")
        deletion=next(e["rpc"] for e in batch.events if e["kind"]=="pair_removed" and e["pair_id"]==pair)
        for suffix in ("-request.json","-stdout.json","-stderr","-exit.json"):
            a=self.directory/"remote"/(final_fetch+suffix); b=self.directory/"remote"/(deletion+suffix)
            first,last=a.read_bytes(),b.read_bytes(); a.write_bytes(last); b.write_bytes(first)
        events=deepcopy(batch.events)
        for event in events:
            if event.get("rpc")==final_fetch: event["rpc"]=deletion
            elif event.get("rpc")==deletion: event["rpc"]=final_fetch
        (self.directory/"remote/events.jsonl").write_bytes(b"\n".join(V.go_json(e) for e in events)+b"\n")
        with self.assertRaisesRegex(V.Rejected,"RPC_order"): R.verify(self.directory,self.batch)


if __name__=="__main__": unittest.main()
