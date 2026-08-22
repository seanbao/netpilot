from pathlib import Path
import os
import shlex
import subprocess
import tempfile
import unittest
import zipfile

from fake_android_subprocess import sanitize_fake_android_subprocess_environment


REPOSITORY = Path(__file__).resolve().parents[2]


def write_host_valid_apk(root: Path) -> tuple[Path, Path]:
    apk = root / "valid.apk"
    with zipfile.ZipFile(apk, "w") as archive:
        archive.writestr("AndroidManifest.xml", b"manifest")
        archive.writestr(
            "res/xml/network_security_config.xml",
            b"network-security-config",
        )
    fake_aapt = root / "aapt"
    fake_aapt.write_text(
        "#!/usr/bin/env bash\n"
        "set -euo pipefail\n"
        "if [[ \"${4:-}\" == \"res/xml/network_security_config.xml\" ]]; then\n"
        "  echo network-security-config\n"
        "else\n"
        "  cat <<'EOF'\n"
        "NetpilotVpnService\n"
        "android.permission.BIND_VPN_SERVICE\n"
        "android.permission.FOREGROUND_SERVICE\n"
        "android.permission.FOREGROUND_SERVICE_SPECIAL_USE\n"
        "networkSecurityConfig\n"
        "EOF\n"
        "fi\n",
        encoding="utf-8",
    )
    fake_aapt.chmod(0o755)
    return apk, fake_aapt


def write_fake_adb(
    root: Path,
    *,
    install_exit: int = 0,
    launch_exit: int = 0,
    device_apk: Path | None = None,
) -> Path:
    fake_sdk = root / "android-sdk"
    platform_tools = fake_sdk / "platform-tools"
    platform_tools.mkdir(parents=True)
    adb = platform_tools / "adb"
    device_apk_command = ""
    if device_apk is not None:
        device_apk_command = (
            "if [[ \"${1:-}\" == exec-out && "
            "\"${2:-}\" == /system/bin/toybox && "
            "\"${3:-}\" == sha256sum ]]; then\n"
            f"  hash=\"$(sha256sum {shlex.quote(str(device_apk))} | awk '{{print $1}}')\"\n"
            "  printf '%s  %s\\n' \"$hash\" \"${4:-}\"\n"
            "  exit 0\n"
            "fi\n"
        )
    adb.write_text(
        "#!/usr/bin/env bash\n"
        "set -euo pipefail\n"
        "if [[ \"${1:-}\" == devices ]]; then\n"
        "  printf 'List of devices attached\\nserial-1\\tdevice product:test model:test device:test\\n'\n"
        "  exit 0\n"
        "fi\n"
        "if [[ \"${1:-}\" == -s ]]; then shift 2; fi\n"
        "if [[ \"${1:-}\" == get-state ]]; then echo device; exit 0; fi\n"
        f"if [[ \"${{1:-}}\" == install ]]; then exit {install_exit}; fi\n"
        "if [[ \"${1:-}\" == shell && \"${2:-}\" == pm && \"${3:-}\" == path ]]; then\n"
        "  echo package:/data/app/app.netpilot.android/base.apk\n"
        "  exit 0\n"
        "fi\n"
        "if [[ \"${1:-}\" == shell && \"${2:-}\" == cmd ]]; then\n"
        "  echo app.netpilot.android/.MainActivity\n"
        "  exit 0\n"
        "fi\n"
        + device_apk_command
        + f"if [[ \"${{1:-}}\" == shell && \"${{2:-}}\" == am ]]; then exit {launch_exit}; fi\n"
        "exit 0\n",
        encoding="utf-8",
    )
    adb.chmod(0o755)
    return fake_sdk


def write_device_listing_adb(
    root: Path,
    listing: str,
    *,
    selected_state: str | None = None,
) -> tuple[Path, Path]:
    fake_sdk = root / "android-sdk"
    platform_tools = fake_sdk / "platform-tools"
    platform_tools.mkdir(parents=True)
    adb = platform_tools / "adb"
    call_log = root / "adb-calls.log"
    selected_state_probe = ""
    if selected_state is not None:
        selected_state_probe = (
            "if [[ \"${1:-}\" == -s ]]; then shift 2; fi\n"
            "if [[ \"${1:-}\" == get-state ]]; then\n"
            f"  echo {shlex.quote(selected_state)}\n"
            "  exit 0\n"
            "fi\n"
        )
    adb.write_text(
        "#!/usr/bin/env bash\n"
        "set -euo pipefail\n"
        f"printf '%s\\n' \"$*\" >> {shlex.quote(str(call_log))}\n"
        "if [[ \"${1:-}\" == devices ]]; then\n"
        "  cat <<'EOF'\n"
        f"{listing.rstrip()}\n"
        "EOF\n"
        "  exit 0\n"
        "fi\n"
        + selected_state_probe
        + "exit 97\n",
        encoding="utf-8",
    )
    adb.chmod(0o755)
    return fake_sdk, call_log


class AndroidPreflightExitContractTest(unittest.TestCase):
    def test_unknown_device_status_is_fail_closed(self) -> None:
        source = (
            REPOSITORY / "scripts" / "android-preflight.sh"
        ).read_text(encoding="utf-8")
        self.assertIn(
            '*) overall_status="blocked_unknown_device_status" ;;',
            source,
        )
        self.assertNotIn(
            '*) overall_status="host_ready" ;;',
            source,
        )

    def test_missing_apk_is_a_failed_preflight(self) -> None:
        with tempfile.TemporaryDirectory() as directory:
            root = Path(directory)
            output = root / "report"
            environment = os.environ.copy()
            environment["ADB_BIN"] = "/bin/false"
            environment = sanitize_fake_android_subprocess_environment(environment)
            completed = subprocess.run(
                [
                    str(REPOSITORY / "scripts" / "android-preflight.sh"),
                    "--apk",
                    str(root / "missing.apk"),
                    "--out",
                    str(output),
                ],
                cwd=REPOSITORY,
                env=environment,
                check=False,
                capture_output=True,
                text=True,
            )

            self.assertEqual(completed.returncode, 1, completed.stdout + completed.stderr)
            self.assertIn(
                "overall_status=apk_missing",
                (output / "preflight-summary.txt").read_text(encoding="utf-8"),
            )

    def test_invalid_zip_is_a_failed_preflight(self) -> None:
        with tempfile.TemporaryDirectory() as directory:
            root = Path(directory)
            apk = root / "invalid.apk"
            apk.write_text("not an apk", encoding="utf-8")
            output = root / "report"
            environment = os.environ.copy()
            environment["ADB_BIN"] = "/bin/false"
            environment = sanitize_fake_android_subprocess_environment(environment)

            completed = subprocess.run(
                [
                    str(REPOSITORY / "scripts" / "android-preflight.sh"),
                    "--apk",
                    str(apk),
                    "--out",
                    str(output),
                ],
                cwd=REPOSITORY,
                env=environment,
                check=False,
                capture_output=True,
                text=True,
            )

            self.assertEqual(completed.returncode, 1, completed.stdout + completed.stderr)
            self.assertIn(
                "overall_status=apk_zip_invalid",
                (output / "preflight-summary.txt").read_text(encoding="utf-8"),
            )

    def test_missing_required_manifest_signal_is_a_failed_preflight(self) -> None:
        with tempfile.TemporaryDirectory() as directory:
            root = Path(directory)
            apk = root / "valid-zip.apk"
            with zipfile.ZipFile(apk, "w") as archive:
                archive.writestr("AndroidManifest.xml", b"manifest")
                archive.writestr("res/xml/network_security_config.xml", b"network-security-config")
            fake_aapt = root / "aapt"
            fake_aapt.write_text(
                "#!/usr/bin/env bash\n"
                "set -euo pipefail\n"
                "if [[ \"${4:-}\" == \"res/xml/network_security_config.xml\" ]]; then\n"
                "  echo network-security-config\n"
                "else\n"
                "  echo 'android.permission.FOREGROUND_SERVICE'\n"
                "fi\n",
                encoding="utf-8",
            )
            fake_aapt.chmod(0o755)
            output = root / "report"
            environment = os.environ.copy()
            environment["NETPILOT_AAPT_BIN"] = str(fake_aapt)
            environment["ADB_BIN"] = "/bin/false"
            environment = sanitize_fake_android_subprocess_environment(environment)

            completed = subprocess.run(
                [
                    str(REPOSITORY / "scripts" / "android-preflight.sh"),
                    "--apk",
                    str(apk),
                    "--out",
                    str(output),
                ],
                cwd=REPOSITORY,
                env=environment,
                check=False,
                capture_output=True,
                text=True,
            )

            self.assertEqual(completed.returncode, 1, completed.stdout + completed.stderr)
            self.assertIn(
                "overall_status=apk_manifest_invalid",
                (output / "preflight-summary.txt").read_text(encoding="utf-8"),
            )

    def test_explicit_adb_bin_is_used_without_falling_back_to_path(self) -> None:
        with tempfile.TemporaryDirectory() as directory:
            root = Path(directory)
            apk, fake_aapt = write_host_valid_apk(root)
            hostile_sdk = root / "hostile-sdk"
            hostile_adb = hostile_sdk / "platform-tools" / "adb"
            hostile_adb.parent.mkdir(parents=True)
            hostile_log = root / "hostile-adb.log"
            hostile_adb.write_text(
                "#!/usr/bin/env bash\n"
                "set -euo pipefail\n"
                f"printf '%s\\n' \"$*\" >> {shlex.quote(str(hostile_log))}\n"
                "exit 91\n",
                encoding="utf-8",
            )
            hostile_adb.chmod(0o755)

            selected_adb = root / "selected-adb"
            selected_log = root / "selected-adb.log"
            selected_adb.write_text(
                "#!/usr/bin/env bash\n"
                "set -euo pipefail\n"
                f"printf '%s\\n' \"$*\" >> {shlex.quote(str(selected_log))}\n"
                "if [[ \"${1:-}\" == devices ]]; then\n"
                "  printf 'List of devices attached\\n'\n"
                "fi\n",
                encoding="utf-8",
            )
            selected_adb.chmod(0o755)

            output = root / "report"
            environment = os.environ.copy()
            environment["NETPILOT_AAPT_BIN"] = str(fake_aapt)
            environment["ANDROID_HOME"] = str(hostile_sdk)
            environment["ANDROID_SDK_ROOT"] = str(hostile_sdk)
            environment["ADB_BIN"] = str(selected_adb)
            environment = sanitize_fake_android_subprocess_environment(environment)

            completed = subprocess.run(
                [
                    str(REPOSITORY / "scripts" / "android-preflight.sh"),
                    "--apk",
                    str(apk),
                    "--out",
                    str(output),
                ],
                cwd=REPOSITORY,
                env=environment,
                check=False,
                capture_output=True,
                text=True,
            )

            self.assertEqual(completed.returncode, 0, completed.stdout + completed.stderr)
            self.assertTrue(selected_log.is_file())
            self.assertFalse(hostile_log.exists())
            self.assertIn(
                "overall_status=host_ready_no_device",
                (output / "preflight-summary.txt").read_text(encoding="utf-8"),
            )

    def test_explicit_missing_serial_fails_before_targeted_adb_calls(self) -> None:
        with tempfile.TemporaryDirectory() as directory:
            root = Path(directory)
            apk, fake_aapt = write_host_valid_apk(root)
            fake_sdk, call_log = write_device_listing_adb(
                root,
                "List of devices attached\n",
            )
            output = root / "report"
            environment = os.environ.copy()
            environment["NETPILOT_AAPT_BIN"] = str(fake_aapt)
            environment["ANDROID_HOME"] = str(fake_sdk)
            environment["ANDROID_SDK_ROOT"] = str(fake_sdk)
            environment["ADB_BIN"] = str(fake_sdk / "platform-tools" / "adb")
            environment = sanitize_fake_android_subprocess_environment(environment)

            completed = subprocess.run(
                [
                    str(REPOSITORY / "scripts" / "android-preflight.sh"),
                    "--apk",
                    str(apk),
                    "--serial",
                    "serial-missing",
                    "--require-device",
                    "--out",
                    str(output),
                ],
                cwd=REPOSITORY,
                env=environment,
                check=False,
                capture_output=True,
                text=True,
            )

            self.assertEqual(completed.returncode, 1, completed.stdout + completed.stderr)
            summary = (output / "preflight-summary.txt").read_text(encoding="utf-8")
            device = (output / "device-report.txt").read_text(encoding="utf-8")
            self.assertIn(
                "overall_status=blocked_selected_device_not_online",
                summary,
            )
            self.assertIn("device_status=selected_device_not_online", device)
            self.assertIn("selected_device_adb_state=missing", device)
            self.assertEqual(
                call_log.read_text(encoding="utf-8").splitlines(),
                ["devices -l"],
            )

    def test_explicit_unauthorized_serial_is_classified_without_targeted_calls(
        self,
    ) -> None:
        with tempfile.TemporaryDirectory() as directory:
            root = Path(directory)
            apk, fake_aapt = write_host_valid_apk(root)
            fake_sdk, call_log = write_device_listing_adb(
                root,
                (
                    "List of devices attached\n"
                    "serial-locked\tunauthorized usb:1-2 transport_id:7\n"
                ),
            )
            output = root / "report"
            environment = os.environ.copy()
            environment["NETPILOT_AAPT_BIN"] = str(fake_aapt)
            environment["ANDROID_HOME"] = str(fake_sdk)
            environment["ANDROID_SDK_ROOT"] = str(fake_sdk)
            environment["ADB_BIN"] = str(fake_sdk / "platform-tools" / "adb")
            environment = sanitize_fake_android_subprocess_environment(environment)

            completed = subprocess.run(
                [
                    str(REPOSITORY / "scripts" / "android-preflight.sh"),
                    "--apk",
                    str(apk),
                    "--serial",
                    "serial-locked",
                    "--require-device",
                    "--out",
                    str(output),
                ],
                cwd=REPOSITORY,
                env=environment,
                check=False,
                capture_output=True,
                text=True,
            )

            self.assertEqual(completed.returncode, 1, completed.stdout + completed.stderr)
            device = (output / "device-report.txt").read_text(encoding="utf-8")
            self.assertIn("device_status=selected_device_not_online", device)
            self.assertIn("selected_device_adb_state=unauthorized", device)
            self.assertIn("Unlock the selected device", device)
            self.assertEqual(
                call_log.read_text(encoding="utf-8").splitlines(),
                ["devices -l"],
            )

    def test_invalid_explicit_serial_is_rejected_before_adb_access(self) -> None:
        with tempfile.TemporaryDirectory() as directory:
            root = Path(directory)
            apk, fake_aapt = write_host_valid_apk(root)
            fake_sdk, call_log = write_device_listing_adb(
                root,
                "List of devices attached\n",
            )
            output = root / "report"
            environment = os.environ.copy()
            environment["NETPILOT_AAPT_BIN"] = str(fake_aapt)
            environment["ANDROID_HOME"] = str(fake_sdk)
            environment["ANDROID_SDK_ROOT"] = str(fake_sdk)
            environment["ADB_BIN"] = str(fake_sdk / "platform-tools" / "adb")
            environment = sanitize_fake_android_subprocess_environment(environment)

            completed = subprocess.run(
                [
                    str(REPOSITORY / "scripts" / "android-preflight.sh"),
                    "--apk",
                    str(apk),
                    "--serial",
                    "serial\ninjected",
                    "--out",
                    str(output),
                ],
                cwd=REPOSITORY,
                env=environment,
                check=False,
                capture_output=True,
                text=True,
            )

            self.assertEqual(completed.returncode, 2, completed.stdout + completed.stderr)
            self.assertIn(
                "--serial must be one safe adb serial",
                completed.stderr,
            )
            self.assertFalse(call_log.exists())
            self.assertFalse(output.exists())

    def test_selected_device_probe_drift_blocks_before_install(self) -> None:
        with tempfile.TemporaryDirectory() as directory:
            root = Path(directory)
            apk, fake_aapt = write_host_valid_apk(root)
            fake_sdk, call_log = write_device_listing_adb(
                root,
                (
                    "List of devices attached\n"
                    "serial-drift\tdevice product:test model:test device:test\n"
                ),
                selected_state="offline",
            )
            output = root / "report"
            environment = os.environ.copy()
            environment["NETPILOT_AAPT_BIN"] = str(fake_aapt)
            environment["ANDROID_HOME"] = str(fake_sdk)
            environment["ANDROID_SDK_ROOT"] = str(fake_sdk)
            environment["ADB_BIN"] = str(fake_sdk / "platform-tools" / "adb")
            environment = sanitize_fake_android_subprocess_environment(environment)

            completed = subprocess.run(
                [
                    str(REPOSITORY / "scripts" / "android-preflight.sh"),
                    "--apk",
                    str(apk),
                    "--serial",
                    "serial-drift",
                    "--install",
                    "--out",
                    str(output),
                ],
                cwd=REPOSITORY,
                env=environment,
                check=False,
                capture_output=True,
                text=True,
            )

            self.assertEqual(completed.returncode, 1, completed.stdout + completed.stderr)
            summary = (output / "preflight-summary.txt").read_text(encoding="utf-8")
            device = (output / "device-report.txt").read_text(encoding="utf-8")
            self.assertIn(
                "overall_status=blocked_selected_device_unreachable",
                summary,
            )
            self.assertIn("device_status=selected_device_unreachable", device)
            self.assertIn("selected_device_probe_state=offline", device)
            self.assertEqual(
                call_log.read_text(encoding="utf-8").splitlines(),
                [
                    "devices -l",
                    "-s serial-drift get-state",
                ],
            )

    def test_failed_install_cannot_be_masked_by_an_existing_package(self) -> None:
        with tempfile.TemporaryDirectory() as directory:
            root = Path(directory)
            apk, fake_aapt = write_host_valid_apk(root)
            fake_sdk = write_fake_adb(root, install_exit=41)
            output = root / "report"
            environment = os.environ.copy()
            environment["NETPILOT_AAPT_BIN"] = str(fake_aapt)
            environment["ANDROID_HOME"] = str(fake_sdk)
            environment["ANDROID_SDK_ROOT"] = str(fake_sdk)
            environment["ADB_BIN"] = str(fake_sdk / "platform-tools" / "adb")
            environment = sanitize_fake_android_subprocess_environment(environment)

            completed = subprocess.run(
                [
                    str(REPOSITORY / "scripts" / "android-preflight.sh"),
                    "--apk",
                    str(apk),
                    "--install",
                    "--out",
                    str(output),
                ],
                cwd=REPOSITORY,
                env=environment,
                check=False,
                capture_output=True,
                text=True,
            )

            self.assertEqual(completed.returncode, 1, completed.stdout + completed.stderr)
            self.assertIn(
                "overall_status=device_install_failed",
                (output / "preflight-summary.txt").read_text(encoding="utf-8"),
            )

    def test_failed_launch_cannot_be_reported_as_device_ready(self) -> None:
        with tempfile.TemporaryDirectory() as directory:
            root = Path(directory)
            apk, fake_aapt = write_host_valid_apk(root)
            fake_sdk = write_fake_adb(root, launch_exit=42)
            output = root / "report"
            environment = os.environ.copy()
            environment["NETPILOT_AAPT_BIN"] = str(fake_aapt)
            environment["ANDROID_HOME"] = str(fake_sdk)
            environment["ANDROID_SDK_ROOT"] = str(fake_sdk)
            environment["ADB_BIN"] = str(fake_sdk / "platform-tools" / "adb")
            environment = sanitize_fake_android_subprocess_environment(environment)

            completed = subprocess.run(
                [
                    str(REPOSITORY / "scripts" / "android-preflight.sh"),
                    "--apk",
                    str(apk),
                    "--launch",
                    "--out",
                    str(output),
                ],
                cwd=REPOSITORY,
                env=environment,
                check=False,
                capture_output=True,
                text=True,
            )

            self.assertEqual(completed.returncode, 1, completed.stdout + completed.stderr)
            self.assertIn(
                "overall_status=device_launch_failed",
                (output / "preflight-summary.txt").read_text(encoding="utf-8"),
            )

    def test_install_requires_the_device_apk_to_match_the_local_artifact(self) -> None:
        with tempfile.TemporaryDirectory() as directory:
            root = Path(directory)
            apk, fake_aapt = write_host_valid_apk(root)
            stale_apk = root / "stale.apk"
            stale_apk.write_bytes(b"stale installed package")
            fake_sdk = write_fake_adb(root, device_apk=stale_apk)
            output = root / "report"
            environment = os.environ.copy()
            environment["NETPILOT_AAPT_BIN"] = str(fake_aapt)
            environment["ANDROID_HOME"] = str(fake_sdk)
            environment["ANDROID_SDK_ROOT"] = str(fake_sdk)
            environment["ADB_BIN"] = str(fake_sdk / "platform-tools" / "adb")
            environment = sanitize_fake_android_subprocess_environment(environment)

            completed = subprocess.run(
                [
                    str(REPOSITORY / "scripts" / "android-preflight.sh"),
                    "--apk",
                    str(apk),
                    "--install",
                    "--out",
                    str(output),
                ],
                cwd=REPOSITORY,
                env=environment,
                check=False,
                capture_output=True,
                text=True,
            )

            self.assertEqual(completed.returncode, 1, completed.stdout + completed.stderr)
            self.assertIn(
                "overall_status=device_installed_apk_unverified",
                (output / "preflight-summary.txt").read_text(encoding="utf-8"),
            )

    def test_require_device_rejects_a_host_only_success(self) -> None:
        with tempfile.TemporaryDirectory() as directory:
            root = Path(directory)
            apk, fake_aapt = write_host_valid_apk(root)
            fake_sdk = root / "android-sdk"
            adb = fake_sdk / "platform-tools/adb"
            adb.parent.mkdir(parents=True)
            adb.write_text(
                "#!/usr/bin/env bash\n"
                "set -euo pipefail\n"
                "if [[ \"${1:-}\" == devices ]]; then\n"
                "  printf 'List of devices attached\\n'\n"
                "  exit 0\n"
                "fi\n"
                "exit 1\n",
                encoding="utf-8",
            )
            adb.chmod(0o755)
            output = root / "report"
            environment = os.environ.copy()
            environment["NETPILOT_AAPT_BIN"] = str(fake_aapt)
            environment["ANDROID_HOME"] = str(fake_sdk)
            environment["ANDROID_SDK_ROOT"] = str(fake_sdk)
            environment["ADB_BIN"] = str(adb)
            environment = sanitize_fake_android_subprocess_environment(environment)

            completed = subprocess.run(
                [
                    str(REPOSITORY / "scripts" / "android-preflight.sh"),
                    "--apk",
                    str(apk),
                    "--require-device",
                    "--out",
                    str(output),
                ],
                cwd=REPOSITORY,
                env=environment,
                check=False,
                capture_output=True,
                text=True,
            )

            self.assertEqual(completed.returncode, 1, completed.stdout + completed.stderr)
            summary = (output / "preflight-summary.txt").read_text(encoding="utf-8")
            self.assertIn("overall_status=blocked_no_online_device", summary)
            self.assertIn("require_device=1", summary)

    def test_require_device_without_install_rejects_a_stale_installed_apk(self) -> None:
        with tempfile.TemporaryDirectory() as directory:
            root = Path(directory)
            apk, fake_aapt = write_host_valid_apk(root)
            stale_apk = root / "stale.apk"
            stale_apk.write_bytes(b"stale installed package")
            fake_sdk = write_fake_adb(root, device_apk=stale_apk)
            output = root / "report"
            environment = os.environ.copy()
            environment["NETPILOT_AAPT_BIN"] = str(fake_aapt)
            environment["ANDROID_HOME"] = str(fake_sdk)
            environment["ANDROID_SDK_ROOT"] = str(fake_sdk)
            environment["ADB_BIN"] = str(fake_sdk / "platform-tools" / "adb")
            environment = sanitize_fake_android_subprocess_environment(environment)

            completed = subprocess.run(
                [
                    str(REPOSITORY / "scripts" / "android-preflight.sh"),
                    "--apk",
                    str(apk),
                    "--require-device",
                    "--out",
                    str(output),
                ],
                cwd=REPOSITORY,
                env=environment,
                check=False,
                capture_output=True,
                text=True,
            )

            self.assertEqual(completed.returncode, 1, completed.stdout + completed.stderr)
            summary = (output / "preflight-summary.txt").read_text(encoding="utf-8")
            self.assertIn("overall_status=device_installed_apk_unverified", summary)
            self.assertIn("install_requested=false", summary)
            self.assertIn("installed_apk_contract=failed", summary)

    def test_require_device_without_install_verifies_the_exact_installed_apk(self) -> None:
        with tempfile.TemporaryDirectory() as directory:
            root = Path(directory)
            apk, fake_aapt = write_host_valid_apk(root)
            fake_sdk = write_fake_adb(root, device_apk=apk)
            output = root / "report"
            environment = os.environ.copy()
            environment["NETPILOT_AAPT_BIN"] = str(fake_aapt)
            environment["ANDROID_HOME"] = str(fake_sdk)
            environment["ANDROID_SDK_ROOT"] = str(fake_sdk)
            environment["ADB_BIN"] = str(fake_sdk / "platform-tools" / "adb")
            environment = sanitize_fake_android_subprocess_environment(environment)

            completed = subprocess.run(
                [
                    str(REPOSITORY / "scripts" / "android-preflight.sh"),
                    "--apk",
                    str(apk),
                    "--require-device",
                    "--out",
                    str(output),
                ],
                cwd=REPOSITORY,
                env=environment,
                check=False,
                capture_output=True,
                text=True,
            )

            self.assertEqual(completed.returncode, 0, completed.stdout + completed.stderr)
            summary = (output / "preflight-summary.txt").read_text(encoding="utf-8")
            self.assertIn("overall_status=device_preflight_ready", summary)
            self.assertIn("install_requested=false", summary)
            self.assertIn("installed_apk_contract=verified", summary)

    def test_successful_install_launch_and_exact_artifact_are_ready(self) -> None:
        with tempfile.TemporaryDirectory() as directory:
            root = Path(directory)
            apk, fake_aapt = write_host_valid_apk(root)
            fake_sdk = write_fake_adb(root, device_apk=apk)
            output = root / "report"
            environment = os.environ.copy()
            environment["NETPILOT_AAPT_BIN"] = str(fake_aapt)
            environment["ANDROID_HOME"] = str(fake_sdk)
            environment["ANDROID_SDK_ROOT"] = str(fake_sdk)
            environment["ADB_BIN"] = str(fake_sdk / "platform-tools" / "adb")
            environment = sanitize_fake_android_subprocess_environment(environment)

            completed = subprocess.run(
                [
                    str(REPOSITORY / "scripts" / "android-preflight.sh"),
                    "--apk",
                    str(apk),
                    "--install",
                    "--launch",
                    "--out",
                    str(output),
                ],
                cwd=REPOSITORY,
                env=environment,
                check=False,
                capture_output=True,
                text=True,
            )

            self.assertEqual(completed.returncode, 0, completed.stdout + completed.stderr)
            summary = (output / "preflight-summary.txt").read_text(encoding="utf-8")
            self.assertIn("overall_status=device_preflight_ready", summary)
            self.assertIn("installed_apk_contract=verified", summary)
            self.assertIn("launch_status=succeeded", summary)


if __name__ == "__main__":
    unittest.main()
