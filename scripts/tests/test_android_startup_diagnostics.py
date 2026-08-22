import os
from pathlib import Path
import stat
import subprocess
import tempfile
import unittest

from fake_android_subprocess import sanitize_fake_android_subprocess_environment


REPO_ROOT = Path(__file__).resolve().parents[2]
SCRIPT = REPO_ROOT / "scripts" / "android-startup-diagnostics.sh"


class AndroidStartupDiagnosticsTest(unittest.TestCase):
    def run_app_diagnostics(self, diagnostics: str) -> str:
        with tempfile.TemporaryDirectory(dir=REPO_ROOT / "tmp") as temporary:
            root = Path(temporary)
            source = root / "netpilot-diagnostics.plain"
            source.write_text(diagnostics, encoding="utf-8")
            output = root / "output"
            result = subprocess.run(
                [
                    str(SCRIPT),
                    "--app-diagnostics-only",
                    str(source),
                    "--out",
                    str(output),
                ],
                cwd=REPO_ROOT,
                check=False,
                capture_output=True,
                text=True,
            )
            self.assertEqual(result.returncode, 0, result.stderr)
            return (output / "app-diagnostics-summary.txt").read_text(
                encoding="utf-8"
            )

    @staticmethod
    def exact_route_fields() -> dict[str, str]:
        return {
            "android_vpn_exact_route_available": "true",
            "android_vpn_exact_route_running": "true",
            "android_vpn_exact_route_ready": "true",
            "android_vpn_exact_route_cleanup_pending": "false",
            "android_vpn_exact_route_exact_owner_consistent": "true",
            "android_vpn_exact_route_exact_tun_generation_consistent": "true",
            "android_vpn_exact_route_ready_invariants_satisfied": "true",
            "android_vpn_exact_route_route_attempt_count": "4",
            "android_vpn_exact_route_route_success_count": "4",
            "android_vpn_exact_route_protect_rejected_count": "0",
            "android_vpn_exact_route_bind_failure_count": "0",
            "android_vpn_exact_route_stale_lease_rejected_count": "0",
            "android_vpn_exact_route_invalid_fd_rejected_count": "0",
        }

    @staticmethod
    def legacy_data_plane_fields() -> dict[str, str]:
        return {
            "android_vpn_data_plane_available": "true",
            "android_vpn_resource_revision": "4",
            "android_vpn_tun_open": "true",
            "android_vpn_owning_app_routed_inside_vpn": "true",
            "android_vpn_network_monitor_running": "true",
            "android_vpn_network_ready": "true",
            "android_vpn_underlay_applied": "true",
            "android_vpn_system_dns_published": "true",
            "android_vpn_network_revision": "8",
            "android_vpn_system_dns_server_count": "1",
            "android_vpn_socket_protector_attached": "true",
            "android_vpn_socket_protector_generation": "2",
            "android_vpn_protect_attempt_count": "4",
            "android_vpn_protect_success_count": "4",
            "android_vpn_protect_failure_count": "0",
            "android_vpn_protect_without_owner_count": "0",
        }

    def run_running_diagnostics(
        self,
        *,
        diagnostic_state: str = "running_data_plane_unverified",
        include_exact_route: bool = True,
        exact_route_overrides: dict[str, str] | None = None,
        omit_exact_route_fields: tuple[str, ...] = (),
        include_legacy_data_plane: bool = True,
        legacy_overrides: dict[str, str] | None = None,
        extra_lines: tuple[str, ...] = (),
    ) -> str:
        lines = [
            f"diagnostic_state={diagnostic_state}",
            "status=running",
            "service_active=true",
            "tun_active=true",
            "command_server_active=true",
        ]
        if include_legacy_data_plane:
            legacy = self.legacy_data_plane_fields()
            legacy.update(legacy_overrides or {})
            lines.extend(f"{key}={value}" for key, value in legacy.items())
        if include_exact_route:
            exact = self.exact_route_fields()
            exact.update(exact_route_overrides or {})
            omitted = set(omit_exact_route_fields)
            lines.extend(
                f"{key}={value}"
                for key, value in exact.items()
                if key not in omitted
            )
        lines.extend(extra_lines)
        lines.append("")
        return self.run_app_diagnostics("\n".join(lines))

    def test_relative_output_and_read_only_reanalysis_support_starting_state(self):
        diagnostics = "\n".join(
            [
                "diagnostic_state=starting",
                "status=starting",
                "message=VPN starting",
                "service_active=true",
                "tun_active=false",
                "command_server_active=false",
                "",
            ]
        )
        with tempfile.TemporaryDirectory(dir=REPO_ROOT / "tmp") as temporary:
            root = Path(temporary)
            source = root / "netpilot-diagnostics.plain"
            source.write_text(diagnostics, encoding="utf-8")
            output = root / "relative-output"
            relative_output = os.path.relpath(output, REPO_ROOT)
            command = [
                str(SCRIPT),
                "--app-diagnostics-only",
                str(source),
                "--out",
                relative_output,
            ]

            first = subprocess.run(
                command,
                cwd=REPO_ROOT,
                check=False,
                capture_output=True,
                text=True,
            )
            self.assertEqual(first.returncode, 0, first.stderr)
            copied = output / "app-diagnostics.txt"
            copied.chmod(stat.S_IRUSR | stat.S_IRGRP | stat.S_IROTH)

            second = subprocess.run(
                command,
                cwd=REPO_ROOT,
                check=False,
                capture_output=True,
                text=True,
            )
            self.assertEqual(second.returncode, 0, second.stderr)
            summary = (output / "app-diagnostics-summary.txt").read_text(
                encoding="utf-8"
            )
            self.assertIn("diagnostic_state=starting", summary)
            self.assertIn("service accepted startup", summary)
            self.assertNotIn("No known diagnostic_state", summary)

    def test_running_data_plane_unverified_does_not_claim_healthy_runtime(self):
        summary = self.run_running_diagnostics(
            include_exact_route=False,
            include_legacy_data_plane=False,
        )

        self.assertIn("DNS resolution and real traffic have not been verified", summary)
        self.assertIn("Resource readiness alone does not prove", summary)
        self.assertIn(
            "android_vpn_data_plane_breakpoint="
            "exact_route_missing",
            summary,
        )
        self.assertIn(
            "Exact physical-route evidence is missing or malformed.",
            summary,
        )
        self.assertNotIn("healthy VPN runtime", summary)

    def test_running_data_plane_missing_required_exact_route_evidence_fails_closed(
        self,
    ):
        for missing_key in self.exact_route_fields():
            with self.subTest(missing_key=missing_key):
                summary = self.run_running_diagnostics(
                    omit_exact_route_fields=(missing_key,),
                )

                self.assertIn(
                    "android_vpn_data_plane_breakpoint="
                    "exact_route_missing",
                    summary,
                )
                self.assertIn(
                    f"android_vpn_exact_route_missing_fields={missing_key}",
                    summary,
                )
                self.assertNotIn(
                    "android_vpn_data_plane_breakpoint="
                    "exact_route_ready_end_to_end_unverified",
                    summary,
                )

    def test_malformed_exact_route_counter_fails_closed(self):
        summary = self.run_running_diagnostics(
            exact_route_overrides={
                "android_vpn_exact_route_bind_failure_count": "unknown",
            },
        )

        self.assertIn(
            "android_vpn_data_plane_breakpoint="
            "exact_route_missing",
            summary,
        )
        self.assertIn(
            "android_vpn_exact_route_missing_fields="
            "android_vpn_exact_route_bind_failure_count",
            summary,
        )

    def test_complete_exact_route_evidence_remains_end_to_end_unverified(self):
        summary = self.run_running_diagnostics(
            include_legacy_data_plane=False,
        )

        self.assertIn(
            "android_vpn_data_plane_breakpoint="
            "exact_route_ready_end_to_end_unverified",
            summary,
        )
        self.assertNotIn("android_vpn_exact_route_missing_fields=", summary)
        self.assertIn(
            "android_vpn_exact_route_route_success_count=4",
            summary,
        )
        self.assertIn(
            "this still does not prove DNS answers or packet return to an external app",
            summary,
        )

    def test_exact_route_breakpoints_precede_legacy_readiness(self):
        cases = [
            (
                "cleanup_pending",
                {
                    "android_vpn_exact_route_cleanup_pending": "true",
                    "android_vpn_exact_route_ready": "false",
                    "android_vpn_exact_route_ready_invariants_satisfied": "false",
                },
                "still has a cleanup obligation",
            ),
            (
                "owner_mismatch",
                {
                    "android_vpn_exact_route_exact_owner_consistent": "false",
                    "android_vpn_exact_route_ready_invariants_satisfied": "false",
                },
                "session ownership do not agree",
            ),
            (
                "tun_generation_mismatch",
                {
                    "android_vpn_exact_route_exact_tun_generation_consistent": "false",
                    "android_vpn_exact_route_ready_invariants_satisfied": "false",
                },
                "TUN generation does not match",
            ),
            (
                "exact_route_not_running",
                {
                    "android_vpn_exact_route_running": "false",
                    "android_vpn_exact_route_ready": "false",
                    "android_vpn_exact_route_ready_invariants_satisfied": "false",
                },
                "exact physical-route runtime is not running",
            ),
            (
                "exact_route_not_ready",
                {
                    "android_vpn_exact_route_ready": "false",
                    "android_vpn_exact_route_ready_invariants_satisfied": "false",
                },
                "has not committed a ready route",
            ),
            (
                "ready_invariants_failed",
                {
                    "android_vpn_exact_route_ready_invariants_satisfied": "false",
                },
                "invariants are not all satisfied",
            ),
            (
                "route_protect_failed",
                {
                    "android_vpn_exact_route_route_success_count": "3",
                    "android_vpn_exact_route_protect_rejected_count": "1",
                },
                "rejected by VpnService.protect",
            ),
            (
                "route_bind_failed",
                {
                    "android_vpn_exact_route_route_success_count": "3",
                    "android_vpn_exact_route_bind_failure_count": "1",
                },
                "could not be duplicated or bound",
            ),
            (
                "route_stale_lease_rejected",
                {
                    "android_vpn_exact_route_route_success_count": "3",
                    "android_vpn_exact_route_stale_lease_rejected_count": "1",
                },
                "stale committed-route lease",
            ),
            (
                "route_invalid_fd_rejected",
                {
                    "android_vpn_exact_route_route_success_count": "3",
                    "android_vpn_exact_route_invalid_fd_rejected_count": "1",
                },
                "invalid file descriptor",
            ),
            (
                "no_exact_route_socket_observed",
                {
                    "android_vpn_exact_route_route_attempt_count": "0",
                    "android_vpn_exact_route_route_success_count": "0",
                },
                "no Mihomo upstream socket has attempted",
            ),
            (
                "no_exact_route_socket_succeeded",
                {
                    "android_vpn_exact_route_route_attempt_count": "1",
                    "android_vpn_exact_route_route_success_count": "0",
                },
                "none has completed",
            ),
        ]

        for breakpoint, overrides, explanation in cases:
            with self.subTest(breakpoint=breakpoint):
                summary = self.run_running_diagnostics(
                    exact_route_overrides=overrides,
                )
                self.assertIn(
                    f"android_vpn_data_plane_breakpoint={breakpoint}",
                    summary,
                )
                self.assertIn(explanation, summary)

    def test_exact_route_ready_still_checks_system_stack_owner_contract(self):
        summary = self.run_running_diagnostics(
            legacy_overrides={
                "android_vpn_owning_app_routed_inside_vpn": "false",
            },
        )

        self.assertIn(
            "android_vpn_data_plane_breakpoint="
            "mihomo_system_stack_owner_excluded",
            summary,
        )

    def test_legacy_ready_never_becomes_exact_route_proof(self):
        without_probe = self.run_running_diagnostics(
            diagnostic_state="ready",
            include_exact_route=False,
        )
        with_probe = self.run_running_diagnostics(
            diagnostic_state="ready",
            include_exact_route=False,
            extra_lines=("path_probe_results=2", "path_probe_ok=2"),
        )
        inconsistent_probe = self.run_running_diagnostics(
            diagnostic_state="ready",
            include_exact_route=False,
            extra_lines=("path_probe_results=2", "path_probe_ok=1"),
        )

        self.assertIn(
            "Legacy ready state only reports historical resource readiness",
            without_probe,
        )
        self.assertNotIn("healthy VPN runtime", without_probe)
        self.assertIn(
            "android_vpn_data_plane_breakpoint=exact_route_missing",
            without_probe,
        )
        self.assertIn("successful path probe", with_probe)
        self.assertIn("not exact physical-route proof", with_probe)
        self.assertIn(
            "android_vpn_data_plane_breakpoint=exact_route_missing",
            with_probe,
        )
        self.assertNotIn("reports a healthy VPN runtime", with_probe)
        self.assertIn(
            "Legacy ready state only reports historical resource readiness",
            inconsistent_probe,
        )
        self.assertNotIn("healthy VPN runtime", inconsistent_probe)

    def run_fake_adb_diagnostics(
        self,
        before_marker: str,
        after_marker: str,
        *,
        omit_marker: bool = False,
        launch: bool = False,
    ) -> Path:
        temporary = tempfile.TemporaryDirectory()
        self.addCleanup(temporary.cleanup)
        root = Path(temporary.name)
        toolchains = root / "toolchains"
        platform_tools = toolchains / "android-sdk" / "platform-tools"
        flutter_bin = toolchains / "flutter" / "bin"
        platform_tools.mkdir(parents=True)
        flutter_bin.mkdir(parents=True)
        state = root / "state"
        state.mkdir()
        (state / "before.log").write_text(before_marker, encoding="utf-8")
        (state / "after.log").write_text(after_marker, encoding="utf-8")

        adb = platform_tools / "adb"
        adb.write_text(
            """#!/usr/bin/env bash
set -euo pipefail
state="${FAKE_ADB_STATE:?}"
printf '%s\n' "$*" >>"$state/commands.log"
if [[ "${1:-}" == "devices" ]]; then
  printf 'List of devices attached\\nfake-serial device product:fake model:fake\\n'
  exit 0
fi
if [[ "${1:-}" == "-s" ]]; then shift 2; fi
case "${1:-}" in
  logcat)
    if [[ "${2:-}" == "-c" ]]; then exit 0; fi
    cat "$state/before.log"
    if [[ "${FAKE_ADB_OMIT_MARKER:-0}" != "1" ]]; then
      marker="$(cat "$state/marker")"
      printf '07-17 10:00:00.000  4242  4242 I NetpilotDiagnostics: %s\\n' "$marker"
    fi
    cat "$state/after.log"
    ;;
  shell)
    shift
    if [[ "${1:-}" == "log" ]]; then
      printf '%s' "${@: -1}" >"$state/marker"
    elif [[ "${1:-}" == "pidof" ]]; then
      printf '4242\\n'
    fi
    ;;
esac
""",
            encoding="utf-8",
        )
        adb.chmod(adb.stat().st_mode | stat.S_IXUSR)
        flutter = flutter_bin / "flutter"
        flutter.write_text(
            "#!/usr/bin/env bash\nprintf 'Flutter fake\\n'\n", encoding="utf-8"
        )
        flutter.chmod(flutter.stat().st_mode | stat.S_IXUSR)

        output = root / "output"
        environment = os.environ.copy()
        environment.update(
            {
                "NETPILOT_TOOLCHAINS": str(toolchains),
                # The parent verification process sources scripts/env.sh first. Override its
                # resolved paths as well as NETPILOT_TOOLCHAINS so this test cannot accidentally
                # talk to a real SDK adb when no device is attached.
                "ANDROID_HOME": str(toolchains / "android-sdk"),
                "ANDROID_SDK_ROOT": str(toolchains / "android-sdk"),
                "FLUTTER_HOME": str(toolchains / "flutter"),
                "FAKE_ADB_STATE": str(state),
                "FAKE_ADB_OMIT_MARKER": "1" if omit_marker else "0",
            }
        )
        environment = sanitize_fake_android_subprocess_environment(environment)
        command = [
            str(SCRIPT),
            "--duration",
            "1",
            "--no-clear-logcat",
            "--out",
            str(output),
        ]
        if not launch:
            command.append("--no-launch")
        result = subprocess.run(
            command,
            cwd=REPO_ROOT,
            env=environment,
            check=False,
            capture_output=True,
            text=True,
        )
        self.assertEqual(result.returncode, 0, result.stderr)
        return output

    def test_logcat_marker_is_written_before_app_launch(self):
        output = self.run_fake_adb_diagnostics(
            before_marker="",
            after_marker="",
            launch=True,
        )

        commands = (output.parent / "state" / "commands.log").read_text(
            encoding="utf-8"
        )
        marker_index = commands.index("shell log -p i -t NetpilotDiagnostics")
        launch_index = commands.index("shell am start -n app.netpilot.android/.MainActivity")
        self.assertLess(marker_index, launch_index)

    def test_adb_logcat_summary_is_fenced_by_marker_and_package_pid(self):
        output = self.run_fake_adb_diagnostics(
            before_marker=(
                "07-16 09:00:00.000  4242  4242 E NetpilotVpnService: "
                "FATAL EXCEPTION historical\n"
            ),
            after_marker=(
                "07-17 10:00:01.000  4242  4242 I NetpilotVpnService: service created\n"
                "07-17 10:00:02.000  9999  9999 E AndroidRuntime: FATAL EXCEPTION other app\n"
            ),
        )

        signals = (output / "startup-signals.txt").read_text(encoding="utf-8")
        filtered = (output / "logcat-netpilot.txt").read_text(encoding="utf-8")
        window = (output / "logcat-window.txt").read_text(encoding="utf-8")
        self.assertIn("capture_boundary=present", signals)
        self.assertIn("package_pids=4242", signals)
        self.assertIn("service_created=present", signals)
        self.assertIn("native_crash=missing", signals)
        self.assertNotIn("historical", window)
        self.assertNotIn("other app", filtered)

    def test_adb_logcat_summary_fails_closed_when_marker_is_missing(self):
        output = self.run_fake_adb_diagnostics(
            before_marker="",
            after_marker=(
                "07-17 10:00:01.000  4242  4242 E NetpilotVpnService: "
                "FATAL EXCEPTION without marker\n"
            ),
            omit_marker=True,
        )

        signals = (output / "startup-signals.txt").read_text(encoding="utf-8")
        self.assertIn("capture_boundary=missing", signals)
        self.assertIn("service_created=missing", signals)
        self.assertIn("native_crash=missing", signals)


if __name__ == "__main__":
    unittest.main()
