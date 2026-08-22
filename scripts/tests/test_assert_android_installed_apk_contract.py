import os
from pathlib import Path
import subprocess
import tempfile
import textwrap
import unittest


ROOT = Path(__file__).resolve().parents[2]
SCRIPT = ROOT / "scripts" / "assert_android_installed_apk_contract.sh"


class AndroidInstalledApkContractTest(unittest.TestCase):
    def test_accepts_exact_installed_bytes_and_writes_evidence(self) -> None:
        with tempfile.TemporaryDirectory() as directory:
            root = Path(directory)
            apk = root / "app-arm64-v8a-debug.apk"
            apk.write_bytes(b"signed-arm64-debug-apk")
            evidence = root / "evidence" / "installed-apk.txt"

            result = self._run(root, apk=apk, installed=apk, out=evidence)

            self.assertEqual(0, result.returncode, result.stdout + result.stderr)
            self.assertIn("android_installed_apk_contract=passed", result.stdout)
            self.assertIn(
                "android_installed_apk_hash_source=device_toybox_sha256sum",
                result.stdout,
            )
            self.assertEqual(result.stdout.strip(), evidence.read_text(encoding="utf-8").strip())

    def test_rejects_mismatched_bytes_offline_device_and_missing_package(self) -> None:
        with tempfile.TemporaryDirectory() as directory:
            root = Path(directory)
            apk = root / "app-arm64-v8a-debug.apk"
            apk.write_bytes(b"expected")
            installed = root / "installed.apk"
            installed.write_bytes(b"different")

            mismatch = self._run(root, apk=apk, installed=installed)
            self.assertNotEqual(0, mismatch.returncode)
            self.assertIn("SHA-256 mismatch", mismatch.stderr)

            offline = self._run(root, apk=apk, installed=apk, state="offline")
            self.assertNotEqual(0, offline.returncode)
            self.assertIn("not online", offline.stderr)

            missing = self._run(root, apk=apk, installed=apk, package_paths="")
            self.assertNotEqual(0, missing.returncode)
            self.assertIn("exactly one base APK", missing.stderr)

            unsafe = self._run(
                root,
                apk=apk,
                installed=apk,
                package_paths="/data/app/netpilot;invalid/base.apk",
            )
            self.assertNotEqual(0, unsafe.returncode)
            self.assertIn("unsafe APK path", unsafe.stderr)

    def test_retries_malformed_hash_and_bounds_a_stalled_device_hash(self) -> None:
        with tempfile.TemporaryDirectory() as directory:
            root = Path(directory)
            apk = root / "app-arm64-v8a-debug.apk"
            apk.write_bytes(b"signed-arm64-debug-apk")

            retried = self._run(root, apk=apk, installed=apk, hash_failures=1)
            self.assertEqual(0, retried.returncode, retried.stdout + retried.stderr)
            self.assertIn("android_installed_apk_hash_attempts=2", retried.stdout)

            stalled = self._run(
                root,
                apk=apk,
                installed=apk,
                hash_failures=1,
                hash_sleep_seconds=5,
                hash_max_attempts=1,
            )
            self.assertNotEqual(0, stalled.returncode)
            self.assertIn("bounded device-side SHA-256", stalled.stderr)
            self.assertIn("last status=124", stalled.stderr)

    @staticmethod
    def _run(
        root: Path,
        *,
        apk: Path,
        installed: Path,
        out: Path | None = None,
        state: str = "device",
        package_paths: str = "/data/app/app.netpilot.android/base.apk",
        hash_failures: int = 0,
        hash_sleep_seconds: int = 0,
        hash_max_attempts: int = 3,
    ) -> subprocess.CompletedProcess[str]:
        adb = root / f"adb-{len(list(root.glob('adb-*')))}"
        hash_counter = root / f"hash-counter-{adb.name}"
        hash_counter.write_text("0\n", encoding="utf-8")
        adb.write_text(
            textwrap.dedent(
                """\
                #!/usr/bin/env bash
                set -euo pipefail
                shift 2
                case "$1 ${2:-} ${3:-}" in
                  "get-state  ") printf '%s\\n' "$FAKE_STATE" ;;
                  "shell pm path")
                    if [[ -n "$FAKE_PACKAGE_PATHS" ]]; then
                      while IFS= read -r path; do printf 'package:%s\\n' "$path"; done <<<"$FAKE_PACKAGE_PATHS"
                    fi
                    ;;
                  "exec-out /system/bin/toybox sha256sum")
                    count="$(cat "$FAKE_HASH_COUNTER")"
                    printf '%s\\n' "$((count + 1))" >"$FAKE_HASH_COUNTER"
                    if ((count < FAKE_HASH_FAILURES)); then
                      if ((FAKE_HASH_SLEEP_SECONDS > 0)); then
                        sleep "$FAKE_HASH_SLEEP_SECONDS"
                      fi
                      printf 'malformed-hash  %s\\n' "$4"
                      exit 0
                    fi
                    hash="$(sha256sum "$FAKE_INSTALLED_APK" | awk '{print $1}')"
                    printf '%s  %s\\n' "$hash" "$4"
                    ;;
                  *) exit 9 ;;
                esac
                """
            ),
            encoding="utf-8",
        )
        adb.chmod(0o755)
        arguments = [
            "bash",
            str(SCRIPT),
            "--serial",
            "device-24",
            "--apk",
            str(apk),
        ]
        if out is not None:
            arguments.extend(("--out", str(out)))
        return subprocess.run(
            arguments,
            cwd=ROOT,
            env={
                **os.environ,
                "ADB_BIN": str(adb),
                "FAKE_STATE": state,
                "FAKE_PACKAGE_PATHS": package_paths,
                "FAKE_INSTALLED_APK": str(installed),
                "FAKE_HASH_COUNTER": str(hash_counter),
                "FAKE_HASH_FAILURES": str(hash_failures),
                "FAKE_HASH_SLEEP_SECONDS": str(hash_sleep_seconds),
                "ANDROID_INSTALLED_APK_HASH_TIMEOUT_SECONDS": "1",
                "ANDROID_INSTALLED_APK_HASH_MAX_ATTEMPTS": str(hash_max_attempts),
            },
            capture_output=True,
            text=True,
            check=False,
        )


if __name__ == "__main__":
    unittest.main()
