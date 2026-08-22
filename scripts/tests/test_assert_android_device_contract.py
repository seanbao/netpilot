import os
from pathlib import Path
import subprocess
import tempfile
import textwrap
import unittest


ROOT = Path(__file__).resolve().parents[2]
SCRIPT = ROOT / "scripts" / "assert_android_device_contract.sh"


class AndroidDeviceContractTest(unittest.TestCase):
    def test_accepts_only_exact_online_api24_arm64_device(self) -> None:
        with tempfile.TemporaryDirectory() as directory:
            evidence = Path(directory) / "device-contract.txt"
            accepted = self._run(
                api="24",
                abi="arm64-v8a",
                state="device",
                out=evidence,
            )
            self.assertEqual(0, accepted.returncode, accepted.stdout + accepted.stderr)
            self.assertIn("android_device_contract=passed", accepted.stdout)
            self.assertIn("android_device_api=24", accepted.stdout)
            self.assertIn("android_device_primary_abi=arm64-v8a", accepted.stdout)
            self.assertIn("android_device_boot_id=12345678-1234-1234-1234-123456789abc", accepted.stdout)
            self.assertIn("android_device_kind=emulator", accepted.stdout)
            self.assertEqual(accepted.stdout.strip(), evidence.read_text(encoding="utf-8").strip())

        for api, abi, state, error in (
            ("35", "arm64-v8a", "device", "API mismatch"),
            ("24", "x86_64", "device", "primary ABI mismatch"),
            ("24", "arm64-v8a", "offline", "not online"),
        ):
            with self.subTest(api=api, abi=abi, state=state):
                rejected = self._run(api=api, abi=abi, state=state)
                self.assertNotEqual(0, rejected.returncode)
                self.assertIn(error, rejected.stderr)

    def test_requires_explicit_complete_target_contract(self) -> None:
        result = subprocess.run(
            ["bash", str(SCRIPT), "--serial", "device-24"],
            cwd=ROOT,
            capture_output=True,
            text=True,
            check=False,
        )
        self.assertEqual(2, result.returncode)
        self.assertIn("are required", result.stderr)

    def test_requires_the_same_device_and_boot_session_at_the_after_checkpoint(self) -> None:
        with tempfile.TemporaryDirectory() as directory:
            before = Path(directory) / "before.txt"
            after = Path(directory) / "after.txt"
            first = self._run(
                api="24",
                abi="arm64-v8a",
                state="device",
                out=before,
            )
            self.assertEqual(0, first.returncode, first.stdout + first.stderr)
            same = self._run(
                api="24",
                abi="arm64-v8a",
                state="device",
                out=after,
                same_as=before,
            )
            self.assertEqual(0, same.returncode, same.stdout + same.stderr)

            changed = self._run(
                api="24",
                abi="arm64-v8a",
                state="device",
                boot_id="abcdefab-cdef-abcd-efab-cdefabcdefab",
                same_as=before,
            )
            self.assertEqual(1, changed.returncode)
            self.assertIn("continuity mismatch", changed.stderr)

    @staticmethod
    def _run(
        *,
        api: str,
        abi: str,
        state: str,
        out: Path | None = None,
        same_as: Path | None = None,
        boot_id: str = "12345678-1234-1234-1234-123456789abc",
    ) -> subprocess.CompletedProcess[str]:
        with tempfile.TemporaryDirectory() as directory:
            adb = Path(directory) / "adb"
            adb.write_text(
                textwrap.dedent(
                    """\
                    #!/usr/bin/env bash
                    set -euo pipefail
                    shift 2
                    case "$1 ${2:-} ${3:-}" in
                      "get-state  ") printf '%s\\n' "$FAKE_STATE" ;;
                      "shell getprop ro.build.version.sdk") printf '%s\\n' "$FAKE_API" ;;
                      "shell getprop ro.product.cpu.abi") printf '%s\\n' "$FAKE_ABI" ;;
                      "shell getprop ro.build.fingerprint") printf 'netpilot/fake/api24:7.0/test:userdebug/test-keys\\n' ;;
                      "shell cat /proc/sys/kernel/random/boot_id") printf '%s\\n' "$FAKE_BOOT_ID" ;;
                      "shell getprop ro.kernel.qemu") printf '1\\n' ;;
                      "shell getprop ro.boot.qemu") printf '1\\n' ;;
                      "shell getprop ro.hardware") printf 'ranchu\\n' ;;
                      "shell getprop ro.product.device") printf 'generic_x86_64\\n' ;;
                      "shell getprop ro.product.manufacturer") printf 'Google\\n' ;;
                      "shell getprop ro.product.model") printf 'Android SDK built for x86_64\\n' ;;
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
                    "--expected-api",
                    "24",
                    "--expected-abi",
                    "arm64-v8a",
                ]
            if out is not None:
                arguments.extend(("--out", str(out)))
            if same_as is not None:
                arguments.extend(("--same-as", str(same_as)))
            return subprocess.run(
                arguments,
                cwd=ROOT,
                env={
                    **os.environ,
                    "ADB_BIN": str(adb),
                    "FAKE_API": api,
                    "FAKE_ABI": abi,
                    "FAKE_BOOT_ID": boot_id,
                    "FAKE_STATE": state,
                },
                capture_output=True,
                text=True,
                check=False,
            )


if __name__ == "__main__":
    unittest.main()
