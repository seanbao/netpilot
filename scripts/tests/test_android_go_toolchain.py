from __future__ import annotations

import io
import json
import os
from pathlib import Path
import subprocess
import tarfile
import tempfile
import unittest
from unittest.mock import patch
import zipfile

from scripts import android_go_toolchain as tool


class AndroidGoToolchainTest(unittest.TestCase):
    def test_project_pin_has_official_digest_and_alignment_fix(self):
        data = tool.manifest()
        self.assertEqual("go1.26.8", data["version"])
        self.assertEqual("d0f743b33e8d8945e6b1f432edd15785c70507121d6e2a723b21285eddf8b57b", data["archives"]["linux-amd64"]["sha256"])
        self.assertTrue(data["cgo_alignment_fix"].endswith("d5b950399de01a0e28eeb48d2c8474db4aad0e8a"))

    def test_environment_prevents_system_compiler_fallback(self):
        with patch.dict(os.environ, {"GOROOT": "/bad", "GOTOOLCHAIN": "auto", "PATH": "/system"}):
            env = tool.pinned_env(Path("/dedicated/go"))
        self.assertEqual("local", env["GOTOOLCHAIN"])
        self.assertEqual("/dedicated/go", env["GOROOT"])
        self.assertTrue(env["PATH"].startswith("/dedicated/go/bin:"))

    def test_fresh_ci_installs_pinned_compiler_before_building_aar(self):
        root = Path(__file__).resolve().parents[2]
        workflow = (root / ".github/workflows/quality.yml").read_text()
        self.assertLess(workflow.index("run: make android-go-toolchain"), workflow.index("make android-aar-x64"))
        makefile = (root / "Makefile").read_text()
        self.assertIn('export GOROOT="$$android_go_root" GOTOOLCHAIN=local', makefile)
        self.assertIn('--verify-aar "$$tmp_aar"', makefile)

    def test_resolve_missing_install_never_downloads(self):
        with tempfile.TemporaryDirectory() as directory, patch.object(tool.urllib.request, "urlopen") as network:
            with self.assertRaisesRegex(tool.ToolchainError, "make android-go-toolchain"):
                tool.verify_install(Path(directory), tool.manifest(), "linux-amd64")
            network.assert_not_called()

    def test_archive_digest_mismatch_is_not_extracted(self):
        with tempfile.TemporaryDirectory() as directory:
            path = Path(directory) / "archive"
            path.write_bytes(b"truncated")
            with self.assertRaisesRegex(tool.ToolchainError, "SHA256 or size"):
                tool.unpack_verified(path, {"size": 9, "sha256": "0" * 64}, Path(directory) / "output")
            self.assertFalse((Path(directory) / "output").exists())

    def test_archive_cannot_escape_or_create_links(self):
        for name, link in (("go/../../escape", False), ("go/link", True)):
            with self.subTest(name=name), tempfile.TemporaryDirectory() as directory:
                path = Path(directory) / "archive"
                with tarfile.open(path, "w:gz") as archive:
                    member = tarfile.TarInfo(name)
                    if link:
                        member.type, member.linkname = tarfile.SYMTYPE, "/tmp/outside"
                        archive.addfile(member)
                    else:
                        member.size = 1
                        archive.addfile(member, io.BytesIO(b"x"))
                with self.assertRaises(tool.ToolchainError):
                    tool.unpack_verified(path, {"size": path.stat().st_size, "sha256": tool.sha256(path)}, Path(directory) / "output")

    def test_changed_cgo_is_rejected_before_execution(self):
        with tempfile.TemporaryDirectory() as directory, patch.object(tool.subprocess, "run") as run:
            root, data, files = Path(directory), tool.manifest(), {}
            for name in tool.critical_paths("linux-amd64"):
                path = root / name
                path.parent.mkdir(parents=True, exist_ok=True)
                path.write_bytes(b"verified")
                files[name] = tool.sha256(path)
            (root / tool.RECEIPT).write_text(json.dumps({"version": data["version"], "host": "linux-amd64", "archive_sha256": data["archives"]["linux-amd64"]["sha256"], "files": files}))
            (root / "pkg/tool/linux_amd64/cgo").write_bytes(b"changed")
            with self.assertRaisesRegex(tool.ToolchainError, "file changed"):
                tool.verify_install(root, data, "linux-amd64")
            run.assert_not_called()

    def test_aar_rejects_old_compiler_and_non_go_library(self):
        for version, mode in (("go1.25.5", "c-shared"), ("go1.26.8", "exe"), ("not-go", "c-shared")):
            with self.subTest(version=version, mode=mode), tempfile.TemporaryDirectory() as directory:
                path = Path(directory) / "test.aar"
                with zipfile.ZipFile(path, "w") as archive:
                    archive.writestr("jni/arm64-v8a/libgojni.so", b"library")
                output = f"libgojni.so: {version}\n\tpath\tgobind/gobind\n\tbuild\t-buildmode={mode}\n"
                with patch.object(tool.subprocess, "run", return_value=subprocess.CompletedProcess([], 0, output, "")):
                    with self.assertRaisesRegex(tool.ToolchainError, "pinned Android Go"):
                        tool.verify_aar(path, Path(directory), tool.manifest())

    def test_aar_rejects_multiple_go_runtimes(self):
        with tempfile.TemporaryDirectory() as directory, patch.object(tool.subprocess, "run") as run:
            path = Path(directory) / "test.aar"
            with zipfile.ZipFile(path, "w") as archive:
                for abi in ("arm64-v8a", "x86_64"):
                    archive.writestr(f"jni/{abi}/libgojni.so", b"library")
            with self.assertRaisesRegex(tool.ToolchainError, "exactly one"):
                tool.verify_aar(path, Path(directory), tool.manifest())
            run.assert_not_called()


if __name__ == "__main__":
    unittest.main()
