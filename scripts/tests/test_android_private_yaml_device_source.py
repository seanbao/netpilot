from __future__ import annotations

import hashlib
from pathlib import Path
import subprocess
import sys
import tempfile
import textwrap
import unittest

from scripts.tests.fake_android_subprocess import (
    fake_android_subprocess_environment,
)


ROOT = Path(__file__).resolve().parents[2]
TOOL = ROOT / "scripts/android_private_yaml_device_source.py"
DEVICE_PATH = "/sdcard/Documents/clash/clash-meta-android.yaml"


class AndroidPrivateYamlDeviceSourceTest(unittest.TestCase):
    def _fixture(self, root: Path) -> tuple[Path, int, str]:
        fixture = root / "clash-meta-android.yaml"
        body = b"secret-private-yaml-content\nproxies: []\n"
        fixture.write_bytes(body)
        return fixture, len(body), hashlib.sha256(body).hexdigest()

    def _fake_adb(self, root: Path) -> tuple[Path, Path]:
        calls = root / "adb-calls.txt"
        adb = root / "fake-adb"
        adb.write_text(
            textwrap.dedent(
                r"""
                #!/usr/bin/env bash
                set -euo pipefail
                printf '%s\n' "$*" >"$FAKE_ADB_CALLS"
                if [[ "${FAKE_ADB_FAIL:-0}" == "1" ]]; then
                    printf 'synthetic adb failure\n' >&2
                    exit 19
                fi
                if [[ "${FAKE_ADB_MALFORMED:-0}" == "1" ]]; then
                    printf 'unexpected metadata\n'
                    exit 0
                fi
                printf 'private_yaml_device_bytes=%s\n' "$FAKE_DEVICE_BYTES"
                printf 'private_yaml_device_sha256=%s\n' "$FAKE_DEVICE_SHA256"
                """
            ).lstrip(),
            encoding="utf-8",
        )
        adb.chmod(0o700)
        return adb, calls

    def _run(
        self,
        root: Path,
        *,
        device_path: str = DEVICE_PATH,
        device_bytes: int | None = None,
        device_sha256: str | None = None,
        fail: bool = False,
        malformed: bool = False,
    ) -> tuple[subprocess.CompletedProcess[str], Path, Path, int, str]:
        fixture, fixture_bytes, fixture_sha256 = self._fixture(root)
        adb, calls = self._fake_adb(root)
        output = root / "source-evidence.txt"
        environment = fake_android_subprocess_environment(
            {
                "ADB_BIN": str(adb),
                "FAKE_ADB_CALLS": str(calls),
                "FAKE_DEVICE_BYTES": str(
                    fixture_bytes if device_bytes is None else device_bytes
                ),
                "FAKE_DEVICE_SHA256": (
                    fixture_sha256 if device_sha256 is None else device_sha256
                ),
                "FAKE_ADB_FAIL": "1" if fail else "0",
                "FAKE_ADB_MALFORMED": "1" if malformed else "0",
            }
        )
        completed = subprocess.run(
            [
                sys.executable,
                str(TOOL),
                "--adb",
                str(adb),
                "--serial",
                "physical-serial",
                "--device-path",
                device_path,
                "--fixture",
                str(fixture),
                "--out",
                str(output),
            ],
            cwd=ROOT,
            env=environment,
            text=True,
            stdout=subprocess.PIPE,
            stderr=subprocess.PIPE,
            check=False,
        )
        return completed, output, calls, fixture_bytes, fixture_sha256

    def test_matching_source_writes_only_safe_metadata_with_explicit_serial(self) -> None:
        with tempfile.TemporaryDirectory() as temporary:
            completed, output, calls, fixture_bytes, fixture_sha256 = self._run(
                Path(temporary)
            )

            self.assertEqual(0, completed.returncode, completed.stderr)
            evidence = output.read_text(encoding="utf-8")
            self.assertEqual(0o600, output.stat().st_mode & 0o777)
            self.assertIn(f"private_yaml_device_path={DEVICE_PATH}\n", evidence)
            self.assertIn(f"private_yaml_device_bytes={fixture_bytes}\n", evidence)
            self.assertIn(
                f"private_yaml_device_sha256={fixture_sha256}\n",
                evidence,
            )
            self.assertIn("private_yaml_source_chain_match=true\n", evidence)
            self.assertNotIn("secret-private-yaml-content", evidence)
            self.assertNotIn("secret-private-yaml-content", completed.stdout)
            call = calls.read_text(encoding="utf-8")
            self.assertTrue(call.startswith("-s physical-serial shell "))
            self.assertIn("toybox stat -c %s", call)
            self.assertIn("toybox sha256sum", call)
            self.assertNotIn(" pull ", f" {call} ")
            self.assertNotIn(" cat ", f" {call} ")

    def test_mismatch_is_fail_closed_and_records_nonmatching_metadata(self) -> None:
        with tempfile.TemporaryDirectory() as temporary:
            completed, output, _, fixture_bytes, _ = self._run(
                Path(temporary),
                device_bytes=1,
                device_sha256="f" * 64,
            )

            self.assertNotEqual(0, completed.returncode)
            self.assertTrue(output.is_file())
            evidence = output.read_text(encoding="utf-8")
            self.assertIn(
                "private_yaml_device_bytes=1\n",
                evidence,
            )
            self.assertIn(f"private_yaml_fixture_bytes={fixture_bytes}\n", evidence)
            self.assertIn("private_yaml_source_chain_match=false\n", evidence)
            self.assertIn("does not match", completed.stderr)

    def test_yml_suffix_is_accepted(self) -> None:
        with tempfile.TemporaryDirectory() as temporary:
            completed, output, _, _, _ = self._run(
                Path(temporary),
                device_path="/sdcard/Documents/clash/profile.yml",
            )

            self.assertEqual(0, completed.returncode, completed.stderr)
            self.assertIn(
                "private_yaml_device_path=/sdcard/Documents/clash/profile.yml\n",
                output.read_text(encoding="utf-8"),
            )

    def test_reference_download_path_is_accepted(self) -> None:
        with tempfile.TemporaryDirectory() as temporary:
            completed, output, _, _, _ = self._run(
                Path(temporary),
                device_path="/sdcard/Download/netpilot-reference.yaml.txt",
            )

            self.assertEqual(0, completed.returncode, completed.stderr)
            self.assertIn(
                "private_yaml_device_path=/sdcard/Download/netpilot-reference.yaml.txt\n",
                output.read_text(encoding="utf-8"),
            )

    def test_unsafe_paths_fail_before_adb_is_invoked(self) -> None:
        unsafe_paths = (
            "/sdcard/Documents/clash/archive.zip",
            "/sdcard/Documents/clash/profile.YAML",
            "/sdcard/Documents/clash/sub/profile.yaml",
            "/sdcard/Documents/clash/../profile.yaml",
            "/sdcard/Documents/clash/profile.yaml;id",
            "/sdcard/Download/sub/profile.yaml",
            "/sdcard/Download/profile.YAML",
            "/sdcard/Download/profile.txt",
            "sdcard/Documents/clash/profile.yaml",
        )
        for index, unsafe_path in enumerate(unsafe_paths):
            with self.subTest(path=unsafe_path), tempfile.TemporaryDirectory() as temporary:
                root = Path(temporary)
                completed, output, calls, _, _ = self._run(
                    root,
                    device_path=unsafe_path,
                )
                self.assertNotEqual(0, completed.returncode, index)
                self.assertFalse(output.exists())
                self.assertFalse(calls.exists())

    def test_adb_failure_and_malformed_metadata_do_not_publish_evidence(self) -> None:
        for mode in ("failure", "malformed"):
            with self.subTest(mode=mode), tempfile.TemporaryDirectory() as temporary:
                completed, output, _, _, _ = self._run(
                    Path(temporary),
                    fail=mode == "failure",
                    malformed=mode == "malformed",
                )
                self.assertNotEqual(0, completed.returncode)
                self.assertFalse(output.exists())
                self.assertNotIn("secret-private-yaml-content", completed.stderr)

    def test_local_verification_reuses_frozen_fixture_identity_and_rejects_drift(
        self,
    ) -> None:
        with tempfile.TemporaryDirectory() as temporary:
            root = Path(temporary)
            completed, output, _, fixture_bytes, fixture_sha256 = self._run(root)
            self.assertEqual(0, completed.returncode, completed.stderr)
            fixture = root / "clash-meta-android.yaml"

            verified = subprocess.run(
                [
                    sys.executable,
                    str(TOOL),
                    "--fixture",
                    str(fixture),
                    "--verify-local-evidence",
                    str(output),
                ],
                cwd=ROOT,
                text=True,
                stdout=subprocess.PIPE,
                stderr=subprocess.PIPE,
                check=False,
            )
            self.assertEqual(0, verified.returncode, verified.stderr)
            self.assertIn(
                "android_private_yaml_local_fixture=verified\n",
                verified.stdout,
            )
            self.assertIn(
                f"private_yaml_fixture_bytes={fixture_bytes}\n",
                verified.stdout,
            )
            self.assertIn(
                f"private_yaml_fixture_sha256={fixture_sha256}\n",
                verified.stdout,
            )

            fixture.write_bytes(b"drifted fixture with different bytes\n")
            drifted = subprocess.run(
                [
                    sys.executable,
                    str(TOOL),
                    "--fixture",
                    str(fixture),
                    "--verify-local-evidence",
                    str(output),
                ],
                cwd=ROOT,
                text=True,
                stdout=subprocess.PIPE,
                stderr=subprocess.PIPE,
                check=False,
            )
            self.assertNotEqual(0, drifted.returncode)
            self.assertIn("drifted from frozen", drifted.stderr)

    def test_local_verification_rejects_tampered_or_symbolic_evidence(self) -> None:
        for mode in ("duplicate", "symlink"):
            with self.subTest(mode=mode), tempfile.TemporaryDirectory() as temporary:
                root = Path(temporary)
                completed, output, _, _, _ = self._run(root)
                self.assertEqual(0, completed.returncode, completed.stderr)
                fixture = root / "clash-meta-android.yaml"
                if mode == "duplicate":
                    with output.open("a", encoding="utf-8") as evidence:
                        evidence.write("private_yaml_fixture_bytes=1\n")
                    evidence_path = output
                else:
                    evidence_path = root / "source-evidence-link.txt"
                    evidence_path.symlink_to(output)

                verified = subprocess.run(
                    [
                        sys.executable,
                        str(TOOL),
                        "--fixture",
                        str(fixture),
                        "--verify-local-evidence",
                        str(evidence_path),
                    ],
                    cwd=ROOT,
                    text=True,
                    stdout=subprocess.PIPE,
                    stderr=subprocess.PIPE,
                    check=False,
                )
                self.assertNotEqual(0, verified.returncode)
                self.assertNotIn("secret-private-yaml-content", verified.stderr)

    def test_device_verification_requeries_frozen_path_and_rejects_drift(
        self,
    ) -> None:
        with tempfile.TemporaryDirectory() as temporary:
            root = Path(temporary)
            completed, output, calls, fixture_bytes, fixture_sha256 = self._run(root)
            self.assertEqual(0, completed.returncode, completed.stderr)
            fixture = root / "clash-meta-android.yaml"
            adb = root / "fake-adb"

            def verify(device_sha256: str) -> subprocess.CompletedProcess[str]:
                environment = fake_android_subprocess_environment(
                    {
                        "ADB_BIN": str(adb),
                        "FAKE_ADB_CALLS": str(calls),
                        "FAKE_DEVICE_BYTES": str(fixture_bytes),
                        "FAKE_DEVICE_SHA256": device_sha256,
                        "FAKE_ADB_FAIL": "0",
                        "FAKE_ADB_MALFORMED": "0",
                    }
                )
                return subprocess.run(
                    [
                        sys.executable,
                        str(TOOL),
                        "--adb",
                        str(adb),
                        "--serial",
                        "physical-serial",
                        "--device-path",
                        DEVICE_PATH,
                        "--fixture",
                        str(fixture),
                        "--verify-device-evidence",
                        str(output),
                    ],
                    cwd=ROOT,
                    env=environment,
                    text=True,
                    stdout=subprocess.PIPE,
                    stderr=subprocess.PIPE,
                    check=False,
                )

            verified = verify(fixture_sha256)
            self.assertEqual(0, verified.returncode, verified.stderr)
            self.assertIn(
                "android_private_yaml_device_source=verified\n",
                verified.stdout,
            )
            self.assertIn("toybox stat -c %s", calls.read_text(encoding="utf-8"))

            drifted = verify("0" * 64)
            self.assertNotEqual(0, drifted.returncode)
            self.assertIn("device private YAML drifted from frozen", drifted.stderr)


if __name__ == "__main__":
    unittest.main()
