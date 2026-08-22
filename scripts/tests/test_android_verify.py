import os
from pathlib import Path
import subprocess
import tempfile
import textwrap
import unittest

from fake_android_subprocess import sanitize_fake_android_subprocess_environment


ROOT = Path(__file__).resolve().parents[2]
SCRIPT = ROOT / "scripts/android-verify.sh"


class AndroidVerifyScriptTest(unittest.TestCase):
    def test_rejects_an_empty_verification_plan_before_boot(self) -> None:
        with tempfile.TemporaryDirectory() as directory:
            root = Path(directory)
            sdk = root / "android-sdk"
            emulator = sdk / "emulator/emulator"
            adb = sdk / "platform-tools/adb"
            fake_bin = root / "bin"
            ps = fake_bin / "ps"
            state = root / "software-emulator-running"
            output = root / "verification"
            emulator.parent.mkdir(parents=True)
            adb.parent.mkdir(parents=True)
            fake_bin.mkdir(parents=True)
            emulator.write_text(
                textwrap.dedent(
                    """\
                    #!/usr/bin/env bash
                    set -euo pipefail
                    if [[ "${1:-}" == "-list-avds" ]]; then
                        printf 'netpilot_atd_api35\\n'
                        exit 0
                    fi
                    if [[ "${1:-}" == "-accel-check" ]]; then
                        printf 'accel:\\n0\\nKVM is installed and usable.\\n'
                        exit 0
                    fi
                    if [[ " $* " == *" -accel auto "* ]]; then
                        exit 42
                    fi
                    touch "$FAKE_EMULATOR_STATE"
                    trap 'rm -f "$FAKE_EMULATOR_STATE"' EXIT
                    while :; do sleep 1; done
                    """
                ),
                encoding="utf-8",
            )
            adb.write_text(
                textwrap.dedent(
                    """\
                    #!/usr/bin/env bash
                    set -euo pipefail
                    if [[ "${1:-}" == "devices" ]]; then
                        printf 'List of devices attached\\n'
                        if [[ -f "$FAKE_EMULATOR_STATE" ]]; then
                            printf 'emulator-5554\\tdevice product:fake\\n'
                        fi
                        exit 0
                    fi
                    if [[ "${1:-}" == "-s" ]]; then
                        shift 2
                    fi
                    if [[ "${1:-}" == "shell" && "${2:-}" == "getprop" && "${3:-}" == "sys.boot_completed" ]]; then
                        printf '1\\n'
                        exit 0
                    fi
                    if [[ "${1:-}" == "emu" && "${2:-}" == "kill" ]]; then
                        rm -f "$FAKE_EMULATOR_STATE"
                        exit 1
                    fi
                    exit 0
                    """
                ),
                encoding="utf-8",
            )
            emulator.chmod(0o755)
            adb.chmod(0o755)
            ps.write_text("#!/usr/bin/env bash\nexit 0\n", encoding="utf-8")
            ps.chmod(0o755)
            environment = os.environ.copy()
            environment.update(
                {
                    "ANDROID_HOME": str(sdk),
                    "ANDROID_SDK_ROOT": str(sdk),
                    "NETPILOT_TOOLCHAINS": str(root / "toolchains"),
                    "FAKE_EMULATOR_STATE": str(state),
                    "OUT_DIR": str(output),
                    "EMULATOR_BOOT_TIMEOUT_SECONDS": "5",
                    "PATH": f"{fake_bin}:{os.environ['PATH']}",
                }
            )
            environment = sanitize_fake_android_subprocess_environment(environment)

            result = subprocess.run(
                [
                    "bash",
                    str(SCRIPT),
                    "--skip-local",
                    "--skip-connected",
                    "--skip-preflight",
                ],
                cwd=ROOT,
                env=environment,
                capture_output=True,
                text=True,
                timeout=20,
                check=False,
            )

            self.assertEqual(result.returncode, 2, result.stdout + result.stderr)
            self.assertIn("empty Android verification plan", result.stderr)
            self.assertFalse(output.exists())
            self.assertFalse(state.exists())

    def test_implicit_device_selection_rejects_an_unrelated_physical_device(self) -> None:
        with tempfile.TemporaryDirectory() as directory:
            root = Path(directory)
            sdk = root / "android-sdk"
            adb = sdk / "platform-tools/adb"
            adb.parent.mkdir(parents=True)
            adb.write_text(
                textwrap.dedent(
                    """\
                    #!/usr/bin/env bash
                    set -euo pipefail
                    if [[ "${1:-}" == devices ]]; then
                        printf 'List of devices attached\\nphone-1\\tdevice product:real model:real\\n'
                        exit 0
                    fi
                    if [[ "${1:-}" == -s ]]; then shift 2; fi
                    if [[ "${1:-}" == shell && "${2:-}" == cmd ]]; then exit 0; fi
                    if [[ "${1:-}" == shell && "${2:-}" == getprop && "${3:-}" == ro.build.version.sdk ]]; then
                        printf '36\\n'
                        exit 0
                    fi
                    if [[ "${1:-}" == shell && "${2:-}" == getprop && "${3:-}" == ro.product.cpu.abi ]]; then
                        printf 'x86_64\\n'
                        exit 0
                    fi
                    exit 0
                    """
                ),
                encoding="utf-8",
            )
            adb.chmod(0o755)
            output = root / "verification"
            environment = sanitize_fake_android_subprocess_environment(
                {
                    **os.environ,
                    "ANDROID_HOME": str(sdk),
                    "ANDROID_SDK_ROOT": str(sdk),
                    "NETPILOT_TOOLCHAINS": str(root / "toolchains"),
                }
            )

            result = subprocess.run(
                [
                    "bash",
                    str(SCRIPT),
                    "--no-emulator",
                    "--skip-connected",
                    "--skip-preflight",
                    "--out",
                    str(output),
                ],
                cwd=ROOT,
                env=environment,
                capture_output=True,
                text=True,
                timeout=20,
                check=False,
            )

            self.assertEqual(2, result.returncode, result.stdout + result.stderr)
            self.assertIn(
                "Implicit Android verification may only use the configured AVD",
                result.stderr,
            )
            self.assertFalse((output / "go-test.log").exists())

    def test_requested_preflight_cannot_succeed_without_a_debug_apk(self) -> None:
        with tempfile.TemporaryDirectory() as directory:
            root = Path(directory)
            sdk = root / "android-sdk"
            adb = sdk / "platform-tools/adb"
            adb.parent.mkdir(parents=True)
            adb.write_text(
                textwrap.dedent(
                    """\
                    #!/usr/bin/env bash
                    set -euo pipefail
                    if [[ "${1:-}" == "-s" ]]; then
                        shift 2
                    fi
                    if [[ "${1:-}" == "shell" && "${2:-}" == "cmd" ]]; then
                        exit 0
                    fi
                    if [[ "${1:-}" == "shell" && "${2:-}" == "getprop" && "${3:-}" == "ro.build.version.sdk" ]]; then
                        printf '35\n'
                        exit 0
                    fi
                    if [[ "${1:-}" == "shell" && "${2:-}" == "getprop" && "${3:-}" == "ro.product.cpu.abi" ]]; then
                        printf 'x86_64\n'
                        exit 0
                    fi
                    exit 0
                    """
                ),
                encoding="utf-8",
            )
            adb.chmod(0o755)
            output = root / "verification"
            missing_primary = root / "missing-gradle.apk"
            missing_fallback = root / "missing-flutter.apk"
            environment = sanitize_fake_android_subprocess_environment(
                {
                    **os.environ,
                    "ANDROID_HOME": str(sdk),
                    "ANDROID_SDK_ROOT": str(sdk),
                    "NETPILOT_TOOLCHAINS": str(root / "toolchains"),
                    "DEBUG_APK": str(missing_primary),
                    "FALLBACK_DEBUG_APK": str(missing_fallback),
                    "OUT_DIR": str(output),
                }
            )

            result = subprocess.run(
                [
                    "bash",
                    str(SCRIPT),
                    "--serial",
                    "device-24",
                    "--skip-local",
                    "--skip-connected",
                ],
                cwd=ROOT,
                env=environment,
                capture_output=True,
                text=True,
                timeout=20,
                check=False,
            )

            self.assertEqual(2, result.returncode, result.stdout + result.stderr)
            self.assertIn("preflight was requested", result.stderr)
            self.assertFalse((output / "summary.txt").exists())


if __name__ == "__main__":
    unittest.main()
