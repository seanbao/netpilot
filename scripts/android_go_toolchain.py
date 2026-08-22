#!/usr/bin/env python3
"""Install/validate the dedicated Android Go compiler; never change system Go.

Go 1.25 cgo can put a pointer-bearing callback result at SP+12 on arm64.
The pinned official compiler contains golang/go#46893's frame alignment fix.
Installation is explicit; normal builds only resolve and validate local files.
"""

from __future__ import annotations

import argparse
import fcntl
import hashlib
import json
import os
from pathlib import Path, PurePosixPath
import platform
import re
import shutil
import subprocess
import sys
import tarfile
import tempfile
import urllib.request
import zipfile


MANIFEST = Path(__file__).resolve().parent / "toolchains/android-go.json"
RECEIPT = ".netpilot-verified-toolchain.json"


class ToolchainError(ValueError):
    pass


def sha256(path: Path) -> str:
    with path.open("rb") as stream:
        return hashlib.file_digest(stream, "sha256").hexdigest()


def manifest() -> dict:
    data = json.loads(MANIFEST.read_text())
    if data.get("schema_version") != 1 or not re.fullmatch(r"go1\.\d+\.\d+", data["version"]):
        raise ToolchainError("invalid Android Go manifest")
    for host, entry in data["archives"].items():
        if entry["filename"] != f'{data["version"]}.{host}.tar.gz':
            raise ToolchainError("unexpected official Go archive name")
        if not re.fullmatch(r"[0-9a-f]{64}", entry["sha256"]) or not 0 < entry["size"] < 200_000_000:
            raise ToolchainError("invalid official Go archive digest/size")
    return data


def host_key() -> str:
    machine = {"x86_64": "amd64", "aarch64": "arm64", "arm64": "arm64"}.get(platform.machine())
    if machine is None:
        raise ToolchainError("unsupported Android build host architecture")
    return f"{platform.system().lower()}-{machine}"


def base_path() -> Path:
    path = Path(os.environ.get("NETPILOT_TOOLCHAINS", str(Path.home() / ".local/share/netpilot-toolchains")))
    if not path.is_absolute() or any(ord(c) < 32 for c in str(path)):
        raise ToolchainError("NETPILOT_TOOLCHAINS must be an absolute path without control characters")
    return path


def pinned_env(root: Path) -> dict[str, str]:
    env = dict(os.environ)
    env.update(GOROOT=str(root), GOTOOLCHAIN="local", PATH=str(root / "bin") + os.pathsep + env.get("PATH", ""))
    return env


def critical_paths(host: str) -> tuple[str, ...]:
    return ("bin/go", f"pkg/tool/{host.replace('-', '_')}/cgo", "src/cmd/cgo/out.go")


def verify_install(root: Path, data: dict, host: str) -> Path:
    entry = data["archives"][host]
    try:
        receipt = json.loads((root / RECEIPT).read_text())
        if receipt["version"] != data["version"] or receipt["archive_sha256"] != entry["sha256"] or receipt["host"] != host:
            raise ToolchainError("installed Android Go provenance differs from the project pin")
        for name in critical_paths(host):
            if sha256(root / name) != receipt["files"][name]:
                raise ToolchainError(f"installed Android Go file changed: {name}")
        got = subprocess.run([str(root / "bin/go"), "env", "GOVERSION"], env=pinned_env(root), check=True, capture_output=True, text=True).stdout.strip()
        if got != data["version"]:
            raise ToolchainError(f"Android Go compiler must be {data['version']}, got {got}")
        source = (root / "src/cmd/cgo/out.go").read_text()
        if "__attribute__((aligned(%d))) _cgo_argtype" not in source or "maxAlign" not in source:
            raise ToolchainError("Android Go compiler source lacks the callback frame alignment fix")
        return root.resolve()
    except (OSError, KeyError, json.JSONDecodeError, subprocess.CalledProcessError) as error:
        raise ToolchainError(f"Android Go installation unavailable or invalid: {error}; run make android-go-toolchain") from error


def unpack_verified(archive: Path, entry: dict, destination: Path) -> None:
    if archive.stat().st_size != entry["size"] or sha256(archive) != entry["sha256"]:
        raise ToolchainError("official Go archive SHA256 or size mismatch")
    with tarfile.open(archive, "r:gz") as tar:
        seen: set[str] = set()
        for member in tar.getmembers():
            name = PurePosixPath(member.name)
            if name.is_absolute() or ".." in name.parts or name.parts[0] != "go" or member.name in seen:
                raise ToolchainError("unsafe or duplicate Go archive member")
            if not (member.isfile() or member.isdir()):
                raise ToolchainError("Go archive must contain only regular files/directories")
            seen.add(member.name)
        tar.extractall(destination, filter="data")


def install(base: Path, data: dict, host: str) -> Path:
    entry = data["archives"][host]
    base.mkdir(parents=True, exist_ok=True)
    root = base / data["version"]
    with (base / ".android-go-install.lock").open("a+b") as lock:
        fcntl.flock(lock, fcntl.LOCK_EX)
        if root.exists():
            return verify_install(root, data, host)
        with tempfile.TemporaryDirectory(prefix=".android-go-", dir=base) as temporary:
            stage = Path(temporary)
            archive = stage / entry["filename"]
            url = "https://go.dev/dl/" + entry["filename"]
            print(f"Downloading {url}", file=sys.stderr)
            with urllib.request.urlopen(url, timeout=60) as response, archive.open("wb") as output:
                remaining = entry["size"] + 1
                while remaining:
                    chunk = response.read(min(1024 * 1024, remaining))
                    if not chunk:
                        break
                    output.write(chunk)
                    remaining -= len(chunk)
            unpack_verified(archive, entry, stage)
            staged_root = stage / "go"
            receipt = {"version": data["version"], "host": host, "archive_sha256": entry["sha256"], "files": {name: sha256(staged_root / name) for name in critical_paths(host)}}
            (staged_root / RECEIPT).write_text(json.dumps(receipt, indent=2) + "\n")
            verify_install(staged_root, data, host)
            staged_root.rename(root)
    return verify_install(root, data, host)


def verify_aar(aar: Path, root: Path, data: dict) -> dict:
    with tempfile.TemporaryDirectory(prefix="netpilot-aar-go-") as temporary, zipfile.ZipFile(aar) as archive:
        libraries = [n for n in archive.namelist() if n.endswith("/libgojni.so")]
        if len(libraries) != 1 or libraries[0] not in {"jni/arm64-v8a/libgojni.so", "jni/x86_64/libgojni.so"}:
            raise ToolchainError("AAR must contain exactly one supported Go JNI library")
        target = Path(temporary) / "libgojni.so"
        with archive.open(libraries[0]) as source, target.open("wb") as output:
            shutil.copyfileobj(source, output)
        output = subprocess.run([str(root / "bin/go"), "version", "-m", str(target)], env=pinned_env(root), check=True, capture_output=True, text=True).stdout
        first = output.splitlines()[0] if output else ""
        if not first.endswith(": " + data["version"]) or "\tpath\tgobind/gobind" not in output or "\tbuild\t-buildmode=c-shared" not in output:
            raise ToolchainError("AAR was not built with the pinned Android Go c-shared compiler")
        return {"android_go_toolchain": data["version"], "cgo_alignment_fix": data["cgo_alignment_fix"], "library": libraries[0], "library_sha256": sha256(target)}


def main() -> int:
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument("--install", action="store_true")
    parser.add_argument("--verify-aar", type=Path)
    args = parser.parse_args()
    try:
        data, host, base = manifest(), host_key(), base_path()
        if host not in data["archives"]:
            raise ToolchainError(f"unsupported Android build host: {host}")
        root = install(base, data, host) if args.install else verify_install(base / data["version"], data, host)
        if args.verify_aar:
            print(json.dumps(verify_aar(args.verify_aar, root, data), sort_keys=True))
        else:
            print(root)
        return 0
    except (ToolchainError, OSError, ValueError, subprocess.CalledProcessError, zipfile.BadZipFile) as error:
        print(f"android_go_toolchain=failed: {error}", file=sys.stderr)
        return 1


if __name__ == "__main__":
    raise SystemExit(main())
