import os
from pathlib import Path
import re
import subprocess
import textwrap
import unittest
import xml.etree.ElementTree as ET


ROOT = Path(__file__).resolve().parents[2]
WORKFLOW = ROOT / ".github" / "workflows" / "quality.yml"
MAKEFILE = ROOT / "Makefile"
ANDROID_APP_GRADLE = ROOT / "ui" / "flutter" / "android" / "app" / "build.gradle.kts"
ANDROID_VERIFICATION_METADATA = (
    ROOT / "ui" / "flutter" / "android" / "gradle" / "verification-metadata.xml"
)
ANDROID_GRADLE_PROPERTIES = ROOT / "ui" / "flutter" / "android" / "gradle.properties"
FUZZ_SCRIPT = ROOT / "scripts" / "run-go-fuzz.sh"


def workflow_job(workflow: str, name: str, next_name: str | None = None) -> str:
    block = workflow.split(f"  {name}:\n", 1)[1]
    if next_name is not None:
        block = block.split(f"\n  {next_name}:\n", 1)[0]
    return block


def scripted_fuzz_targets(script: str) -> list[tuple[str, str]]:
    return [
        (match.group("package"), match.group("target"))
        for match in re.finditer(
            r'^\s*"(?P<package>\./[^"|]+)\|(?P<target>Fuzz[A-Za-z0-9_]+)"\s*$',
            script,
            re.MULTILINE,
        )
    ]


def repository_fuzz_targets() -> list[tuple[str, str]]:
    targets: list[tuple[str, str]] = []
    # Local upstream forks are independent Go modules with their own fuzz
    # inventory. The root workflow schedules only NetPilot-owned packages.
    ignored_parts = {".dart_tool", ".git", ".gradle", "build", "third_party", "tmp"}
    function_pattern = re.compile(r"^func\s+(Fuzz[A-Za-z0-9_]+)\s*\(", re.MULTILINE)
    for parent, folders, files in os.walk(ROOT):
        directory = Path(parent)
        folders[:] = [name for name in folders if name not in ignored_parts]
        # Match the root module's output exclusion without hiding a real
        # package named output in a source subtree.
        if directory == ROOT:
            folders[:] = [name for name in folders if name not in {"output", ".codex-attachments"}]
        for name in files:
            if not name.endswith("_test.go"):
                continue
            package = f"./{directory.relative_to(ROOT).as_posix()}"
            content = (directory / name).read_text(encoding="utf-8")
            targets.extend((package, target) for target in function_pattern.findall(content))
    return sorted(targets)


class QualityWorkflowContractTest(unittest.TestCase):
    def test_go_job_runs_the_canonical_routing_benchmark_gate(self) -> None:
        workflow = WORKFLOW.read_text(encoding="utf-8")
        makefile = MAKEFILE.read_text(encoding="utf-8")
        go_job = workflow_job(workflow, "go-coverage", "go")

        self.assertIn("run: make benchmark-routing", go_job)
        self.assertIn("needs: [go-tests, go-race, go-coverage]", workflow_job(workflow, "go", "fuzz"))
        self.assertIn("benchmark-routing:", makefile)
        self.assertIn("NETPILOT_ROUTING_PERFORMANCE_GATE=1", makefile)
        self.assertIn("$(MAKE) benchmark-routing", makefile)
        self.assertIn("^TestRankMaxCandidatesP99Budget$$", makefile)
        self.assertIn("^BenchmarkRankMaxPolicyCandidates$$", makefile)

    def test_gradle_dependencies_are_checksum_verified_in_strict_mode(self) -> None:
        workflow = WORKFLOW.read_text(encoding="utf-8")
        makefile = MAKEFILE.read_text(encoding="utf-8")
        gradle_properties = ANDROID_GRADLE_PROPERTIES.read_text(encoding="utf-8")
        shell_scripts = "\n".join(
            path.read_text(encoding="utf-8") for path in sorted((ROOT / "scripts").glob("*.sh"))
        )
        root = ET.parse(ANDROID_VERIFICATION_METADATA).getroot()
        namespace = {"v": "https://schema.gradle.org/dependency-verification"}
        configuration = root.find("v:configuration", namespace)
        components = root.findall(".//v:component", namespace)
        artifacts = root.findall(".//v:artifact", namespace)

        self.assertIsNotNone(configuration)
        assert configuration is not None
        self.assertEqual("true", configuration.findtext("v:verify-metadata", namespaces=namespace))
        self.assertEqual("false", configuration.findtext("v:verify-signatures", namespaces=namespace))
        self.assertIsNone(configuration.find("v:trusted-artifacts", namespace))
        self.assertIsNone(configuration.find("v:trusted-keys", namespace))
        self.assertIsNone(configuration.find("v:ignored-keys", namespace))
        self.assertGreater(len(artifacts), 0)
        for artifact in artifacts:
            with self.subTest(artifact=artifact.attrib.get("name")):
                checksums = artifact.findall("v:sha256", namespace)
                self.assertGreater(len(checksums), 0)
                for checksum in checksums:
                    self.assertRegex(checksum.attrib.get("value", ""), r"^[0-9a-f]{64}$")

        component_coordinates = {
            (
                component.attrib.get("group"),
                component.attrib.get("name"),
                component.attrib.get("version"),
            )
            for component in components
        }
        expected_components = {
            ("androidx.test", "runner", "1.7.0"),
            ("androidx.test.ext", "junit", "1.3.0"),
            ("androidx.work", "work-runtime", "2.11.2"),
            ("com.android.tools.build", "gradle", "9.0.1"),
            ("com.google.protobuf", "protobuf-javalite", "4.35.1"),
            ("junit", "junit", "4.13.2"),
            ("org.jetbrains.kotlin", "kotlin-gradle-plugin", "2.3.20"),
            ("org.json", "json", "20260522"),
        }
        self.assertTrue(expected_components.issubset(component_coordinates))

        self.assertIn("org.gradle.dependency.verification=strict", gradle_properties)
        quality_sources = "\n".join((workflow, makefile, gradle_properties, shell_scripts))
        self.assertNotRegex(
            quality_sources,
            r"--dependency-verification(?:=|\s+)(?:off|lenient)\b",
        )
        self.assertNotRegex(
            quality_sources,
            r"org\.gradle\.dependency\.verification\s*=\s*(?:off|lenient)\b",
        )
        self.assertNotIn("--write-verification-metadata", quality_sources)
        self.assertIn(
            "ui/flutter/android/gradle/verification-metadata.xml",
            workflow,
        )

    def test_third_party_actions_are_pinned_to_full_commit_shas(self) -> None:
        workflow = WORKFLOW.read_text(encoding="utf-8")
        action_lines = [line.strip() for line in workflow.splitlines() if "uses:" in line]

        self.assertGreater(len(action_lines), 0)
        for line in action_lines:
            with self.subTest(line=line):
                match = re.fullmatch(
                    r"uses:\s+[A-Za-z0-9_.-]+/[A-Za-z0-9_.-]+@([0-9a-f]{40})\s+#\s+v\d+(?:\.\d+){0,2}",
                    line,
                )
                self.assertIsNotNone(match, f"Action is not pinned to a reviewed full SHA: {line}")

    def test_schedule_and_concurrency_isolate_every_event_without_cancelling_cron(self) -> None:
        workflow = WORKFLOW.read_text(encoding="utf-8")
        concurrency = workflow.split("concurrency:\n", 1)[1].split("\nenv:\n", 1)[0]

        self.assertIn('schedule:\n    - cron: "17 3 * * 1"', workflow)
        self.assertIn(
            "group: quality-${{ github.workflow }}-${{ github.event_name }}-"
            "${{ github.event.pull_request.number || github.ref }}",
            concurrency,
        )
        self.assertIn(
            "cancel-in-progress: ${{ github.event_name != 'schedule' }}",
            concurrency,
        )
        self.assertNotIn(
            "group: quality-${{ github.workflow }}-"
            "${{ github.event.pull_request.number || github.ref }}",
            concurrency,
        )

    def test_scheduled_fuzz_duration_and_target_inventory_are_exact(self) -> None:
        workflow = WORKFLOW.read_text(encoding="utf-8")
        fuzz_job = workflow_job(workflow, "fuzz", "scripts")
        fuzz_script = FUZZ_SCRIPT.read_text(encoding="utf-8")
        scripted = scripted_fuzz_targets(fuzz_script)
        actual = repository_fuzz_targets()

        self.assertIn("FUZZ_TIME: 60s", fuzz_job)
        self.assertIn("FUZZ_SUMMARY: ${{ runner.temp }}/netpilot-go-fuzz-summary.txt", fuzz_job)
        self.assertIn('FUZZ_TIME="${FUZZ_TIME:-60s}"', fuzz_script)
        self.assertIn('FUZZ_SUMMARY="${FUZZ_SUMMARY:-}"', fuzz_script)
        self.assertEqual(15, len(scripted))
        self.assertEqual(15, len(actual))
        self.assertEqual(len(scripted), len(set(scripted)))
        self.assertEqual(actual, sorted(scripted))
        self.assertIn("go_fuzz_contract=passed", fuzz_script)
        self.assertIn('go_fuzz_completed_count=$completed', fuzz_script)
        self.assertIn("Verify complete fuzz evidence", fuzz_job)
        self.assertIn("go_fuzz_completed_count=15", fuzz_job)
        self.assertIn("Upload successful fuzz evidence", fuzz_job)
        self.assertIn("if-no-files-found: error", fuzz_job)

    def test_fuzz_failure_uploads_repository_corpus_and_go_cache(self) -> None:
        workflow = WORKFLOW.read_text(encoding="utf-8")
        fuzz_job = workflow_job(workflow, "fuzz", "scripts")

        failure_guard = "if: failure() && steps.fuzz.outcome == 'failure'"
        self.assertIn("id: fuzz", fuzz_job)
        self.assertEqual(2, fuzz_job.count(failure_guard))
        self.assertIn("find . -type d -path '*/testdata/fuzz' -print0", fuzz_job)
        self.assertIn('go_cache="$(go env GOCACHE)"', fuzz_job)
        self.assertIn('"$go_cache/fuzz/."', fuzz_job)
        self.assertRegex(
            fuzz_job,
            r"uses: actions/upload-artifact@[0-9a-f]{40} # v4\.6\.2",
        )
        self.assertIn("path: ${{ runner.temp }}/netpilot-go-fuzz-failure", fuzz_job)
        self.assertIn("if-no-files-found: error", fuzz_job)
        self.assertLess(
            fuzz_job.index("run: scripts/run-go-fuzz.sh"),
            fuzz_job.index("Stage failing fuzz corpus and cache"),
        )
        self.assertLess(
            fuzz_job.index("Stage failing fuzz corpus and cache"),
            fuzz_job.index("Upload failing fuzz corpus and cache"),
        )

    def test_quality_gate_requires_fuzz_only_for_scheduled_and_manual_runs(self) -> None:
        workflow = WORKFLOW.read_text(encoding="utf-8")
        quality_gate = workflow_job(workflow, "quality-gate")
        shell = textwrap.dedent(quality_gate.split("        run: |\n", 1)[1])
        base_environment = {
            **os.environ,
            "GO_RESULT": "success",
            "SCRIPTS_RESULT": "success",
            "FLUTTER_RESULT": "success",
            "DESKTOP_RESULT": "success",
            "ANDROID_RESULT": "success",
        }

        self.assertIn("      - fuzz", quality_gate)
        self.assertIn("FUZZ_RESULT: ${{ needs.fuzz.result }}", quality_gate)
        self.assertIn("EVENT_NAME: ${{ github.event_name }}", quality_gate)
        desktop = workflow_job(workflow, "desktop", "android")
        self.assertIn("os: [ubuntu-24.04, windows-2022]", desktop)
        self.assertIn("make desktop-deb-linux", desktop)
        self.assertIn("package_desktop_windows.ps1 -BuildInstaller", desktop)
        self.assertIn("TestDaemonDNSPermit", desktop)
        self.assertIn("-DBUILD_TESTING=ON", desktop)
        self.assertIn("--no-tests=error", desktop)
        self.assertIn("DESKTOP_RESULT: ${{ needs.desktop.result }}", quality_gate)
        self.assertIn("      - desktop\n", quality_gate)
        for status in ("failure", "cancelled", "skipped", ""):
            with self.subTest(desktop=status):
                env = {**base_environment, "DESKTOP_RESULT": status, "EVENT_NAME": "push",
                       "FUZZ_RESULT": "skipped", "ANDROID_DEVICE_RESULT": "skipped"}
                result = subprocess.run(["bash", "-c", shell], env=env, capture_output=True)
                self.assertNotEqual(result.returncode, 0)

        for event_name, fuzz_result in (
            ("push", "skipped"),
            ("pull_request", "skipped"),
            ("schedule", "success"),
            ("workflow_dispatch", "success"),
        ):
            with self.subTest(event_name=event_name, fuzz_result=fuzz_result):
                result = subprocess.run(
                    ["bash", "-c", shell],
                    check=False,
                    capture_output=True,
                    text=True,
                    env={
                        **base_environment,
                        "EVENT_NAME": event_name,
                        "FUZZ_RESULT": fuzz_result,
                        "ANDROID_DEVICE_RESULT": (
                            "skipped" if event_name in {"push", "pull_request"} else "success"
                        ),
                    },
                )
                self.assertEqual(0, result.returncode, result.stdout + result.stderr)

        for event_name, fuzz_result in (
            ("push", "failure"),
            ("pull_request", "success"),
            ("schedule", "skipped"),
            ("workflow_dispatch", "failure"),
            ("unknown", "success"),
        ):
            with self.subTest(rejected_event=event_name, fuzz_result=fuzz_result):
                result = subprocess.run(
                    ["bash", "-c", shell],
                    check=False,
                    capture_output=True,
                    text=True,
                    env={
                        **base_environment,
                        "EVENT_NAME": event_name,
                        "FUZZ_RESULT": fuzz_result,
                        "ANDROID_DEVICE_RESULT": "success",
                    },
                )
                self.assertNotEqual(0, result.returncode)

    def test_local_gate_includes_vet_and_instrumentation_compilation(self) -> None:
        makefile = MAKEFILE.read_text(encoding="utf-8")
        verify_local = makefile.split("verify-local:\n", 1)[1].split("\nbuild:", 1)[0]

        self.assertIn("go vet ./...", verify_local)
        self.assertIn(":app:testDebugUnitTest :app:compileDebugAndroidTestKotlin", verify_local)

    def test_local_and_hosted_go_gates_share_cross_platform_portability_check(self) -> None:
        makefile = MAKEFILE.read_text(encoding="utf-8")
        workflow = WORKFLOW.read_text(encoding="utf-8")
        verify_local = makefile.split("verify-local:\n", 1)[1].split("\nbuild:", 1)[0]

        self.assertIn("test-go-portability:", makefile)
        self.assertIn("scripts/check-go-portability.sh", makefile)
        self.assertIn("$(MAKE) test-go-portability", verify_local)
        self.assertIn("scripts/check-go-portability.sh", workflow)

    def test_local_and_hosted_go_gates_cover_every_patched_mihomo_package(self) -> None:
        makefile = MAKEFILE.read_text(encoding="utf-8")
        workflow = WORKFLOW.read_text(encoding="utf-8")
        patch_gate = makefile.split("test-mihomo-patch:\n", 1)[1].split(
            "\ntest-mihomo-patch-race:",
            1,
        )[0]
        patch_race_gate = makefile.split("test-mihomo-patch-race:\n", 1)[1].split(
            "\ntest-go-portability:",
            1,
        )[0]

        for package in (
            "./adapter/provider",
            "./component/resource",
            "./component/mmdb",
            "./hub",
            "./hub/executor",
            "./tunnel",
        ):
            with self.subTest(package=package):
                self.assertIn(package, patch_gate)
                self.assertIn(package, patch_race_gate)
        for gate, command in (
            (patch_gate, "go test -count=1"),
            (patch_race_gate, "CGO_ENABLED=1 go test -race -count=1"),
        ):
            for packages in (
                "./common/queue ./common/singledo ./component/fakeip ./component/profile/cachefile",
                "./common/transportstats ./transport/tuic/v4 ./transport/tuic/v5",
                "./dns ./component/resolver",
                "./component/http ./component/proxydialer",
                "./listener/sing_tun",
            ):
                self.assertIn(f"\tcd third_party/mihomo && {command} {packages}\n", gate)
            self.assertIn(
                f"\t{command} github.com/metacubex/sing-tun/ping -run '^TestNetpilotEcho'\n",
                gate,
            )
        # This must be the patched leaf package, not only outboundgroup.
        self.assertRegex(patch_gate, r"(?m)\./adapter/outbound(?:[ \t]|$)")
        self.assertRegex(patch_race_gate, r"(?m)\./adapter/outbound(?:[ \t]|$)")
        self.assertIn(
            "\tgo test -count=1 github.com/metacubex/sing-tun -run '^TestNetpilot(SystemAccept|TCPNat)'\n",
            patch_gate,
        )
        self.assertIn(
            "\tCGO_ENABLED=1 go test -race -count=1 github.com/metacubex/sing-tun -run '^TestNetpilot(SystemAccept|TCPNat)'\n",
            patch_race_gate,
        )
        self.assertIn("make test-mihomo-patch", workflow)
        self.assertIn("make test-mihomo-patch-race", workflow)

    def test_hosted_android_gate_compiles_instrumentation_sources(self) -> None:
        workflow = WORKFLOW.read_text(encoding="utf-8")

        self.assertIn("./gradlew --no-daemon --stacktrace", workflow)
        self.assertIn("-PnetpilotAarAbi=x86_64", workflow)
        self.assertIn("-PnetpilotAarVariant=standard", workflow)
        self.assertIn(":app:testDebugUnitTest :app:compileDebugAndroidTestKotlin", workflow)

    def test_local_and_hosted_android_gates_run_lint(self) -> None:
        makefile = MAKEFILE.read_text(encoding="utf-8")
        workflow = WORKFLOW.read_text(encoding="utf-8")
        verify_local = makefile.split("verify-local:\n", 1)[1].split("\nbuild:", 1)[0]

        self.assertIn("$(MAKE) android-lint", verify_local)
        self.assertIn("android-lint:\n", makefile)
        self.assertIn(":app:lintDebug", makefile)
        self.assertIn(":app:lintDebug", workflow)
        self.assertIn("-PnetpilotAarAbi=x86_64", makefile)
        self.assertIn("-PnetpilotAarVariant=standard", makefile)

    def test_release_signing_gate_exempts_only_cleanup_tasks(self) -> None:
        gradle = ANDROID_APP_GRADLE.read_text(encoding="utf-8")
        task_guard = gradle.split("tasks.configureEach {\n", 1)[1].split("\n}\n\nkotlin {", 1)[0]

        self.assertIn('name.contains("release", ignoreCase = true)', task_guard)
        self.assertIn('name.contains("clean", ignoreCase = true)', task_guard)
        self.assertIn("isReleaseTask && !isReleaseCleanup", task_guard)
        self.assertIn("dependsOn(validateReleaseSigning)", task_guard)

    def test_hosted_android_gate_builds_and_verifies_x64_and_arm64_artifacts(self) -> None:
        workflow = WORKFLOW.read_text(encoding="utf-8")
        android_job = workflow_job(workflow, "android", "quality-gate")
        x64_debug = android_job.split("- name: Build and verify x64 debug APK", 1)[1].split(
            "- name: Build and verify arm64 debug APK",
            1,
        )[0]
        arm64_debug = android_job.split(
            "- name: Build and verify arm64 debug APK",
            1,
        )[1].split(
            "- name: Exercise the arm64 release contract",
            1,
        )[0]

        self.assertIn("make android-aar-x64", android_job)
        self.assertIn("make android-aar-arm64", android_job)
        self.assertIn("scripts/assert_android_aar_contract.py", android_job)
        self.assertIn("netpilot-standard-x86_64.aar", android_job)
        self.assertIn("netpilot-standard-arm64-v8a.aar", android_job)
        self.assertIn("--expected-abi x86_64", android_job)
        self.assertIn("--expected-abi arm64-v8a", android_job)
        self.assertIn("NETPILOT_ANDROID_AAR_ABI: x86_64", android_job)
        self.assertIn("NETPILOT_ANDROID_AAR_ABI: arm64-v8a", android_job)
        self.assertIn("NETPILOT_ANDROID_AAR_VARIANT: standard", android_job)
        self.assertIn("ANDROID_RELEASE_CONTRACT_ABI: arm64-v8a", android_job)
        self.assertIn("--target-platform android-arm64", android_job)
        self.assertEqual(2, android_job.count("scripts/assert_android_debug_apk.py"))
        self.assertIn("--target-platform android-x64", x64_debug)
        self.assertIn("scripts/assert_android_debug_apk.py", x64_debug)
        self.assertIn("--apk build/app/outputs/flutter-apk/app-debug.apk", x64_debug)
        self.assertIn("--expected-abi x86_64", x64_debug)
        self.assertIn(
            "--matching-apk build/app/outputs/apk/debug/app-debug.apk",
            x64_debug,
        )
        self.assertIn("scripts/assert_android_debug_apk.py", arm64_debug)
        self.assertIn(
            "--apk build/app/outputs/flutter-apk/app-arm64-v8a-debug.apk",
            arm64_debug,
        )
        self.assertIn("--expected-abi arm64-v8a", arm64_debug)
        self.assertIn(
            "--matching-apk build/app/outputs/apk/debug/app-arm64-v8a-debug.apk",
            arm64_debug,
        )
        self.assertNotIn("app/libs/netpilot.aar", android_job)
        self.assertNotIn("ANDROID_BIND_TARGET", android_job)

    def test_local_and_hosted_gates_enforce_architecture_boundaries(self) -> None:
        makefile = MAKEFILE.read_text(encoding="utf-8")
        workflow = WORKFLOW.read_text(encoding="utf-8")

        self.assertIn("python3 scripts/assert_architecture_boundaries.py", makefile)
        self.assertIn("python scripts/assert_architecture_boundaries.py", workflow)
        self.assertIn("python3 scripts/assert_adaptive_routing_architecture.py", makefile)
        self.assertIn("python scripts/assert_adaptive_routing_architecture.py", workflow)

    def test_scheduled_and_manual_runs_execute_real_device_contracts(self) -> None:
        workflow = WORKFLOW.read_text(encoding="utf-8")
        android_job = workflow_job(workflow, "android", "quality-gate")
        quality_gate = workflow_job(workflow, "quality-gate")

        self.assertIn('"system-images;android-35;aosp_atd;x86_64"', workflow)
        self.assertIn("scripts/android-verify.sh", workflow)
        self.assertIn("--skip-local", workflow)
        self.assertNotIn("--skip-connected", workflow)
        self.assertIn("EMULATOR_ACCEL=on scripts/android-verify.sh", android_job)
        self.assertIn("--keep-emulator", android_job)
        self.assertIn("android-native-runtime-process-death-gate.sh", android_job)
        connected = android_job.split("EMULATOR_ACCEL=on scripts/android-verify.sh", 1)[1].split(
            "android-native-runtime-process-death-gate.sh", 1
        )[0]
        forced = android_job.split("android-native-runtime-process-death-gate.sh", 1)[1]
        self.assertIn("strict_serial=emulator-5554", android_job)
        self.assertIn('--start-disposable-emulator "$strict_serial"', connected)
        self.assertIn('--destructive-test-device "$strict_serial"', connected)
        self.assertIn('--serial "$strict_serial"', forced)
        self.assertIn('--destructive-test-device "$strict_serial"', forced)
        cleanup = android_job.split("cleanup_emulator()", 1)[1].split("trap cleanup_emulator", 1)[0]
        self.assertIn('adb -s "$strict_serial" emu kill', cleanup)
        self.assertNotIn("adb devices", cleanup)
        self.assertIn("--force-deadline-watchdog", android_job)
        self.assertIn("android_strict_failure_class=hardware_acceleration_unavailable", android_job)
        self.assertNotIn("emulator_acceleration+=(--no-accel)", android_job)
        self.assertIn("device-contract-result: ${{ steps.device-contract.outcome }}", android_job)
        self.assertIn("id: device-contract", android_job)
        self.assertIn("Upload scheduled Android device evidence", android_job)
        self.assertIn("${{ runner.temp }}/netpilot-android-connected", android_job)
        self.assertIn("${{ runner.temp }}/netpilot-android-forced-strict", android_job)
        self.assertIn("${{ runner.temp }}/netpilot-android-hosted-summary.txt", android_job)
        self.assertIn("if-no-files-found: error", android_job)
        self.assertIn(
            "ANDROID_DEVICE_RESULT: ${{ needs.android.outputs.device-contract-result }}",
            quality_gate,
        )
        self.assertIn("name: Required source quality gate", quality_gate)
        self.assertIn('test "$ANDROID_DEVICE_RESULT" = skipped', quality_gate)
        self.assertIn('test "$ANDROID_DEVICE_RESULT" = success', quality_gate)
        self.assertIn(
            "android_device_acceptance=not_run_not_required_for_source_gate",
            quality_gate,
        )
        self.assertIn(
            "android_device_acceptance=scheduled_device_contract_passed",
            quality_gate,
        )


if __name__ == "__main__":
    unittest.main()
