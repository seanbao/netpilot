#!/usr/bin/env python3
"""File-only entry point for a complete preserved target-case verification.

No device commands are issued here. Only the complete whole-verifier API may
produce verified.json; component receipts cannot satisfy this entry point.
"""
from __future__ import annotations

import argparse
import hashlib
import importlib
import json
import os
from pathlib import Path
import re
import stat
import sys

ROOT = Path(__file__).resolve().parents[1]
CASES = ("temporary_ui", "persistent_ui", "temporary_api_expiry")
SHA = re.compile(r"[0-9a-f]{64}\Z")


class VerificationEntryError(ValueError):
    pass


def need(value, label):
    if not value:
        raise VerificationEntryError(label)


def regular(path: Path, maximum: int) -> bytes:
    info = path.lstat()
    need(stat.S_ISREG(info.st_mode) and not path.is_symlink() and
         path == path.resolve() and 0 <= info.st_size <= maximum,
         "bounded_regular_input_required")
    raw = path.read_bytes()
    after = path.lstat()
    need((info.st_dev, info.st_ino, info.st_size, info.st_mtime_ns) ==
         (after.st_dev, after.st_ino, after.st_size, after.st_mtime_ns) and
         len(raw) == info.st_size, "input_changed_while_reading")
    return raw


def binding_document(raw):
    def pairs(items):
        result = {}
        for key, value in items:
            need(key not in result, "duplicate_binding_key")
            result[key] = value
        return result
    value = json.loads(raw, object_pairs_hook=pairs,
                       parse_constant=lambda _: (_ for _ in ()).throw(
                           VerificationEntryError("nonfinite_binding_value")))
    need(isinstance(value, dict), "binding_object_required")
    return value


def load_whole_verifier():
    sys.path.insert(0, str(ROOT))
    return importlib.import_module("scripts.android_preserved_target_repair_retention")


def parser():
    value = argparse.ArgumentParser(description=__doc__)
    value.add_argument("--case", required=True, choices=CASES)
    value.add_argument("--repo-root", required=True, type=Path)
    value.add_argument("--binding", required=True, type=Path)
    value.add_argument("--binding-sha256", required=True)
    value.add_argument("--out-dir", required=True, type=Path)
    for name in ("before-projection", "after-projection", "before-archive", "after-archive",
                 "workload-log", "actual-report", "peer-directory"):
        value.add_argument("--"+name, required=True, type=Path)
    return value


def verify(args):
    need(args.repo_root.absolute() == ROOT and args.repo_root.resolve() == ROOT,
         "exact_repository_root_required")
    need(SHA.fullmatch(args.binding_sha256), "explicit_binding_sha256_required")
    args.binding = args.binding.absolute()
    raw = regular(args.binding, 16*1024*1024)
    need(hashlib.sha256(raw).hexdigest() == args.binding_sha256, "binding_sha256_differs")
    binding = binding_document(raw)
    module = load_whole_verifier()
    function = getattr(module, "verify_preserved_target_case", None)
    need(callable(function) and set(getattr(module, "SUPPORTED_PRESERVED_TARGET_CASES", ())) == set(CASES),
         "complete_whole_verifier_not_implemented")
    output = args.out_dir.absolute()
    need(output.is_dir() and not output.is_symlink() and output == output.resolve(),
         "existing_owned_case_output_required")
    destination = output/"verified.json"
    need(not destination.exists() and not destination.is_symlink(), "verified_output_already_exists")
    for key in ("before_projection", "after_projection", "before_archive", "after_archive",
                "workload_log", "actual_report"):
        path = getattr(args, key).absolute()
        info = path.lstat()
        need(stat.S_ISREG(info.st_mode) and not path.is_symlink() and path == path.resolve(),
             "regular_explicit_case_input_required")
        setattr(args, key, path)
    peer = args.peer_directory.absolute()
    need(peer.is_dir() and not peer.is_symlink() and peer == peer.resolve(),
         "explicit_peer_directory_required")
    result = function(case=args.case, repo_root=ROOT, binding=binding, out_dir=output,
                      before_projection=args.before_projection, after_projection=args.after_projection,
                      before_archive=args.before_archive, after_archive=args.after_archive,
                      workload_log=args.workload_log, actual_report=args.actual_report,
                      peer_directory=peer)
    need(isinstance(result, dict) and result.get("schema") == "netpilot.preserved-target-whole-case.v1" and
         result.get("whole_retention_pass") is True and result.get("case") == args.case and
         isinstance(binding.get("run"), str) and re.fullmatch(r"[0-9a-f]{32}", binding["run"]) and
         result.get("run") == binding["run"] and
         isinstance(result.get("original_strict_runtime_retention"), dict),
         "complete_case_verdict_required")
    candidate = binding.get("candidate")
    need(isinstance(candidate, dict) and isinstance(candidate.get("app"), dict) and
         isinstance(candidate.get("sourceV2"), str) and SHA.fullmatch(candidate["sourceV2"]) and
         SHA.fullmatch(candidate["app"].get("sha256", "")) and
         result.get("sourceV2") == candidate["sourceV2"] and
         result.get("appApkSha256") == candidate["app"]["sha256"], "verdict_candidate_identity_differs")
    need(regular(args.binding, 16*1024*1024) == raw, "binding_changed_during_verification")
    encoded = (json.dumps(result, sort_keys=True, indent=2, allow_nan=False)+"\n").encode()
    fd = os.open(destination, os.O_WRONLY|os.O_CREAT|os.O_EXCL|os.O_NOFOLLOW, 0o600)
    with os.fdopen(fd, "wb") as stream:
        stream.write(encoded)
        stream.flush()
        os.fsync(stream.fileno())
    fd = os.open(output, os.O_RDONLY|os.O_DIRECTORY)
    try:
        os.fsync(fd)
    finally:
        os.close(fd)
    return result


def main(argv=None):
    args = parser().parse_args(argv)
    os.umask(0o077)
    try:
        verify(args)
    except Exception:
        # Inputs can contain private labels or URLs. Detailed source/leaf
        # evidence belongs in the private case directory, not stderr.
        print("preserved_target_case_verification=failed", file=sys.stderr)
        return 1
    print("preserved_target_case_verification=verified")
    return 0


if __name__ == "__main__":
    raise SystemExit(main())
