import os
from pathlib import Path
import re
import subprocess
import tempfile
import textwrap
import unittest

from fake_android_subprocess import sanitize_fake_android_subprocess_environment


ROOT = Path(__file__).resolve().parents[2]
SCRIPT = ROOT / "scripts/android-install-debug-test.sh"


class AndroidInstallDebugTestScriptTest(unittest.TestCase):
    def make_fake_gradle(self, directory: Path) -> tuple[Path, Path]:
        invocation_log = directory / "gradle-invocations.txt"
        gradle = directory / "gradlew"
        gradle.write_text(
            textwrap.dedent(
                """\
                #!/usr/bin/env bash
                set -euo pipefail
                printf '%s\\n' "$*" >> "$GRADLE_INVOCATION_LOG"
                if [[ -n "${GRADLE_SERIAL_LOG:-}" ]]; then
                    printf '%s\\n' "${ANDROID_SERIAL:-missing}" >> "$GRADLE_SERIAL_LOG"
                fi
                last="${*: -1}"
                if [[ "$last" == "installDebug" && "${FAIL_MAIN_INSTALL:-0}" == "1" ]]; then
                    exit 19
                fi
                if [[ "$last" == "installDebugAndroidTest" && "${SLOW_TEST_INSTALL:-0}" == "1" ]]; then
                    sleep 1
                fi
                """
            ),
            encoding="utf-8",
        )
        gradle.chmod(0o755)
        return gradle, invocation_log

    def make_fake_adb(self, directory: Path) -> tuple[Path, Path]:
        invocation_log = directory / "adb-invocations.txt"
        adb = directory / "adb"
        adb.write_text(
            textwrap.dedent(
                """\
                #!/usr/bin/env bash
                set -euo pipefail
                printf '%s\\n' "$*" >> "$ADB_INVOCATION_LOG"
                if [[ "${FAIL_ADB_MAIN_INSTALL:-0}" == "1" && "$*" != *" -t "* ]]; then
                    exit 23
                fi
                """
            ),
            encoding="utf-8",
        )
        adb.chmod(0o755)
        return adb, invocation_log

    def make_fake_evidence_tool(self, directory: Path) -> tuple[Path, Path]:
        invocation_log = directory / "evidence-invocations.txt"
        tool = directory / "android_debug_build_evidence.py"
        tool.write_text(
            textwrap.dedent(
                """\
                import os
                from pathlib import Path
                import sys

                Path(os.environ["BUILD_EVIDENCE_INVOCATION_LOG"]).open(
                    "a",
                    encoding="utf-8",
                ).write(" ".join(sys.argv[1:]) + "\\n")
                raise SystemExit(int(os.environ.get("FAIL_BUILD_EVIDENCE", "0")))
                """
            ),
            encoding="utf-8",
        )
        return tool, invocation_log

    def make_fake_confirmation_tool(self, directory: Path) -> tuple[Path, Path]:
        invocation_log = directory / "confirmation-invocations.txt"
        tool = directory / "android_confirm_miui_usb_install.py"
        tool.write_text(
            textwrap.dedent(
                """\
                import os
                from pathlib import Path
                import sys

                Path(os.environ["CONFIRMATION_INVOCATION_LOG"]).write_text(
                    " ".join(sys.argv[1:]) + "\\n",
                    encoding="utf-8",
                )
                """
            ),
            encoding="utf-8",
        )
        return tool, invocation_log

    def run_script(
        self,
        gradle: Path,
        invocation_log: Path,
        *arguments: str,
        fail_main: bool = False,
        extra_env: dict[str, str] | None = None,
    ) -> subprocess.CompletedProcess[str]:
        evidence_tool, evidence_log = self.make_fake_evidence_tool(gradle.parent)
        return subprocess.run(
            ["bash", str(SCRIPT), *arguments],
            cwd=ROOT,
            env=sanitize_fake_android_subprocess_environment(
                {
                    **os.environ,
                    "GRADLEW": str(gradle),
                    "GRADLE_INVOCATION_LOG": str(invocation_log),
                    "FAIL_MAIN_INSTALL": "1" if fail_main else "0",
                    "BUILD_EVIDENCE_TOOL": str(evidence_tool),
                    "BUILD_EVIDENCE_INVOCATION_LOG": str(evidence_log),
                    "BUILD_EVIDENCE_DIR": str(gradle.parent / "build-evidence"),
                    **(extra_env or {}),
                }
            ),
            capture_output=True,
            text=True,
            check=False,
        )

    def test_installs_main_then_test_in_separate_gradle_invocations(self) -> None:
        with tempfile.TemporaryDirectory() as directory:
            gradle, invocation_log = self.make_fake_gradle(Path(directory))

            result = self.run_script(
                gradle,
                invocation_log,
                "--aar-abi",
                "arm64-v8a",
                "--target-platform",
                "android-arm64",
                "--split-per-abi",
            )

            self.assertEqual(0, result.returncode, result.stdout + result.stderr)
            invocations = invocation_log.read_text(encoding="utf-8").splitlines()
            self.assertEqual(2, len(invocations))
            expected_properties = (
                "-PnetpilotAarAbi=arm64-v8a "
                "-PnetpilotAarVariant=standard "
                "-Ptarget-platform=android-arm64 "
                "-Psplit-per-abi=true"
            )
            self.assertEqual(f"{expected_properties} installDebug", invocations[0])
            self.assertEqual(
                f"{expected_properties} installDebugAndroidTest",
                invocations[1],
            )
            self.assertIn("Application installation succeeded", result.stdout)
            evidence = (
                Path(directory) / "evidence-invocations.txt"
            ).read_text(encoding="utf-8")
            self.assertTrue(evidence.startswith("write "))
            self.assertIn("--aar-abi arm64-v8a", evidence)
            self.assertIn("--split-per-abi", evidence)

    def test_main_install_failure_prevents_test_install(self) -> None:
        with tempfile.TemporaryDirectory() as directory:
            gradle, invocation_log = self.make_fake_gradle(Path(directory))

            result = self.run_script(
                gradle,
                invocation_log,
                "--aar-abi",
                "x86_64",
                "--target-platform",
                "android-x64",
                fail_main=True,
            )

            self.assertEqual(19, result.returncode, result.stdout + result.stderr)
            invocations = invocation_log.read_text(encoding="utf-8").splitlines()
            self.assertEqual(1, len(invocations))
            self.assertTrue(invocations[0].endswith(" installDebug"))
            self.assertNotIn("installDebugAndroidTest", invocations[0])
            self.assertFalse((Path(directory) / "evidence-invocations.txt").exists())

    def test_rejects_mismatched_abi_and_flutter_target(self) -> None:
        with tempfile.TemporaryDirectory() as directory:
            gradle, invocation_log = self.make_fake_gradle(Path(directory))

            result = self.run_script(
                gradle,
                invocation_log,
                "--aar-abi",
                "x86_64",
                "--target-platform",
                "android-arm64",
            )

            self.assertEqual(2, result.returncode, result.stdout + result.stderr)
            self.assertIn("supported matching pair", result.stderr)
            self.assertFalse(invocation_log.exists())

    def test_reuses_existing_apks_with_main_installed_before_test(self) -> None:
        with tempfile.TemporaryDirectory() as directory:
            root = Path(directory)
            gradle, gradle_log = self.make_fake_gradle(root)
            adb, adb_log = self.make_fake_adb(root)
            main_apk = root / "app-debug.apk"
            test_apk = root / "app-debug-androidTest.apk"
            main_apk.touch()
            test_apk.touch()

            result = self.run_script(
                gradle,
                gradle_log,
                "--aar-abi",
                "x86_64",
                "--target-platform",
                "android-x64",
                "--serial",
                "selected-device",
                "--reuse-built-apks",
                extra_env={
                    "ADB": str(adb),
                    "ADB_INVOCATION_LOG": str(adb_log),
                    "DEBUG_X64_APK": str(main_apk),
                    "DEBUG_ANDROID_TEST_APK": str(test_apk),
                },
            )

            self.assertEqual(0, result.returncode, result.stdout + result.stderr)
            self.assertEqual(
                [
                    f"-s selected-device install -r {main_apk}",
                    f"-s selected-device install -r -t {test_apk}",
                ],
                adb_log.read_text(encoding="utf-8").splitlines(),
            )
            self.assertFalse(gradle_log.exists())
            evidence = (root / "evidence-invocations.txt").read_text(encoding="utf-8")
            self.assertTrue(evidence.startswith("verify "))
            self.assertIn("--aar-abi x86_64", evidence)

    def test_reused_main_apk_install_failure_prevents_test_apk_install(self) -> None:
        with tempfile.TemporaryDirectory() as directory:
            root = Path(directory)
            gradle, gradle_log = self.make_fake_gradle(root)
            adb, adb_log = self.make_fake_adb(root)
            main_apk = root / "app-debug.apk"
            test_apk = root / "app-debug-androidTest.apk"
            main_apk.touch()
            test_apk.touch()

            result = self.run_script(
                gradle,
                gradle_log,
                "--aar-abi",
                "x86_64",
                "--target-platform",
                "android-x64",
                "--serial",
                "selected-device",
                "--reuse-built-apks",
                extra_env={
                    "ADB": str(adb),
                    "ADB_INVOCATION_LOG": str(adb_log),
                    "FAIL_ADB_MAIN_INSTALL": "1",
                    "DEBUG_X64_APK": str(main_apk),
                    "DEBUG_ANDROID_TEST_APK": str(test_apk),
                },
            )

            self.assertEqual(23, result.returncode, result.stdout + result.stderr)
            self.assertEqual(
                [f"-s selected-device install -r {main_apk}"],
                adb_log.read_text(encoding="utf-8").splitlines(),
            )
            self.assertFalse(gradle_log.exists())

    def test_reuse_evidence_failure_prevents_any_adb_install(self) -> None:
        with tempfile.TemporaryDirectory() as directory:
            root = Path(directory)
            gradle, gradle_log = self.make_fake_gradle(root)
            adb, adb_log = self.make_fake_adb(root)
            main_apk = root / "app-debug.apk"
            test_apk = root / "app-debug-androidTest.apk"
            main_apk.write_bytes(b"main")
            test_apk.write_bytes(b"test")

            result = self.run_script(
                gradle,
                gradle_log,
                "--aar-abi",
                "x86_64",
                "--target-platform",
                "android-x64",
                "--reuse-built-apks",
                extra_env={
                    "ADB": str(adb),
                    "ADB_INVOCATION_LOG": str(adb_log),
                    "FAIL_BUILD_EVIDENCE": "17",
                    "DEBUG_X64_APK": str(main_apk),
                    "DEBUG_ANDROID_TEST_APK": str(test_apk),
                },
            )

            self.assertEqual(17, result.returncode, result.stdout + result.stderr)
            self.assertFalse(adb_log.exists())
            self.assertFalse(gradle_log.exists())

    def test_explicit_serial_is_exported_to_both_gradle_install_tasks(self) -> None:
        with tempfile.TemporaryDirectory() as directory:
            root = Path(directory)
            gradle, gradle_log = self.make_fake_gradle(root)
            serial_log = root / "gradle-serials.txt"

            result = self.run_script(
                gradle,
                gradle_log,
                "--aar-abi",
                "x86_64",
                "--target-platform",
                "android-x64",
                "--serial",
                "serial-42",
                extra_env={"GRADLE_SERIAL_LOG": str(serial_log)},
            )

            self.assertEqual(0, result.returncode, result.stdout + result.stderr)
            self.assertEqual(
                ["serial-42", "serial-42"],
                serial_log.read_text(encoding="utf-8").splitlines(),
            )

    def test_opt_in_miui_confirmation_runs_only_for_test_install(self) -> None:
        with tempfile.TemporaryDirectory() as directory:
            root = Path(directory)
            gradle, gradle_log = self.make_fake_gradle(root)
            confirmation, confirmation_log = self.make_fake_confirmation_tool(root)

            result = self.run_script(
                gradle,
                gradle_log,
                "--aar-abi",
                "arm64-v8a",
                "--target-platform",
                "android-arm64",
                "--serial",
                "xiaomi-api29",
                "--confirm-device-install-ui",
                extra_env={
                    "CONFIRM_DEVICE_INSTALL_TOOL": str(confirmation),
                    "CONFIRMATION_INVOCATION_LOG": str(confirmation_log),
                    "SLOW_TEST_INSTALL": "1",
                },
            )

            self.assertEqual(0, result.returncode, result.stdout + result.stderr)
            self.assertEqual(2, len(gradle_log.read_text(encoding="utf-8").splitlines()))
            invocation = confirmation_log.read_text(encoding="utf-8")
            self.assertIn("--serial xiaomi-api29", invocation)
            self.assertIn("--timeout-seconds 180", invocation)

    def test_miui_confirmation_requires_explicit_serial(self) -> None:
        with tempfile.TemporaryDirectory() as directory:
            gradle, gradle_log = self.make_fake_gradle(Path(directory))
            result = self.run_script(
                gradle,
                gradle_log,
                "--aar-abi",
                "arm64-v8a",
                "--target-platform",
                "android-arm64",
                "--confirm-device-install-ui",
                extra_env={"ANDROID_SERIAL": "", "ADB_SERIAL": ""},
            )

            self.assertEqual(2, result.returncode)
            self.assertIn("requires one explicit", result.stderr)
            self.assertFalse(gradle_log.exists())

    def test_all_app_test_install_entrypoints_use_the_ordered_helper(self) -> None:
        makefile = (ROOT / "Makefile").read_text(encoding="utf-8")
        notification_gate = (
            ROOT / "scripts/android-notification-stop-process-death-gate.sh"
        ).read_text(encoding="utf-8")
        native_gate = (
            ROOT / "scripts/android-native-runtime-process-death-gate.sh"
        ).read_text(encoding="utf-8")

        self.assertEqual(5, makefile.count("scripts/android-install-debug-test.sh"))
        for source in (notification_gate, native_gate):
            self.assertIn(
                'INSTALL_DEBUG_TEST="$REPO_ROOT/scripts/android-install-debug-test.sh"',
                source,
            )
            self.assertIn('run_logged install-debug-test "$INSTALL_DEBUG_TEST"', source)

        combined_install = re.compile(r"\binstallDebug\s+installDebugAndroidTest\b")
        for source in (
            makefile,
            notification_gate,
            native_gate,
            SCRIPT.read_text(encoding="utf-8"),
        ):
            self.assertIsNone(combined_install.search(source))


if __name__ == "__main__":
    unittest.main()
