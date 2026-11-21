import os
from pathlib import Path
import re
import shutil
import subprocess
import tempfile
import textwrap
import unittest


ROOT = Path(__file__).resolve().parents[2]
MAKEFILE = ROOT / "Makefile"
ENV_SCRIPT = ROOT / "scripts" / "env.sh"
ENTRYPOINT = ROOT / "scripts" / "verify-local-no-device.sh"
ASSERTION = ROOT / "scripts" / "assert-verify-local-no-device-isolation.sh"
ANDROID_APP_BUILD = ROOT / "ui" / "flutter" / "android" / "app" / "build.gradle.kts"
ACTIVE = os.environ.get("NETPILOT_VERIFY_LOCAL_NO_DEVICE_ACTIVE") == "1"


def expected_gradle_options(project_cache: str) -> str:
    return (
        '-XX:ActiveProcessorCount=2 -Dorg.gradle.jvmargs="-Xmx1536m '
        '-XX:MaxMetaspaceSize=512m -XX:ReservedCodeCacheSize=256m '
        '-XX:ActiveProcessorCount=2" -Dorg.gradle.workers.max=1 '
        '-Dorg.gradle.daemon=false '
        '-Dorg.gradle.project.kotlin.compiler.execution.strategy=in-process '
        f'-Dorg.gradle.projectcachedir={project_cache}'
    )


def clear_isolation_environment(environment: dict[str, str]) -> None:
    for name in (
        "NETPILOT_VERIFY_LOCAL_NO_DEVICE_ACTIVE",
        "NETPILOT_VERIFY_LOCAL_NO_DEVICE_DEPTH",
        "NETPILOT_VERIFY_LOCAL_NO_DEVICE_MARKER_PATH",
        "NETPILOT_VERIFY_LOCAL_NO_DEVICE_MARKER_TOKEN",
        "NETPILOT_VERIFY_LOCAL_NO_DEVICE_COMPLETION_TOKEN",
        "NETPILOT_VERIFY_LOCAL_NO_DEVICE_BLOCKED_BIN",
        "NETPILOT_VERIFY_LOCAL_NO_DEVICE_TOOL_BIN",
        "NETPILOT_VERIFY_LOCAL_NO_DEVICE_GO_BIN",
        "NETPILOT_VERIFY_LOCAL_NO_DEVICE_PROTOC_BIN",
        "NETPILOT_VERIFY_LOCAL_NO_DEVICE_GOMOBILE_BIN",
        "NETPILOT_VERIFY_LOCAL_NO_DEVICE_GOBIND_BIN",
        "NETPILOT_VERIFY_LOCAL_NO_DEVICE_JAVA_BIN",
        "NETPILOT_VERIFY_LOCAL_NO_DEVICE_FLUTTER_BIN",
        "NETPILOT_VERIFY_LOCAL_NO_DEVICE_DART_BIN",
        "NETPILOT_VERIFY_LOCAL_NO_DEVICE_CLANG_BIN",
        "NETPILOT_VERIFY_LOCAL_NO_DEVICE_BUILD_PATH",
        "NETPILOT_VERIFY_LOCAL_NO_DEVICE_GRADLE_HOME",
        "NETPILOT_VERIFY_LOCAL_NO_DEVICE_GRADLE_RO_DEP_CACHE",
        "NETPILOT_VERIFY_LOCAL_NO_DEVICE_GRADLE_PROJECT_CACHE",
        "NETPILOT_VERIFY_LOCAL_NO_DEVICE_GRADLE_WRAPPER_ZIP",
        "NETPILOT_VERIFY_LOCAL_NO_DEVICE_PARENT_NET_NS",
        "NETPILOT_VERIFY_LOCAL_NO_DEVICE_PARENT_PID_NS",
        "NETPILOT_VERIFY_LOCAL_NO_DEVICE_PARENT_IPC_NS",
        "NETPILOT_VERIFY_LOCAL_NO_DEVICE_LOCAL_PROPERTIES",
        "NETPILOT_VERIFY_LOCAL_NO_DEVICE_LOCAL_PROPERTIES_SHA256",
        "NETPILOT_VERIFY_LOCAL_NO_DEVICE_SCRIPT_TEST_CHILD",
        "NETPILOT_VERIFY_LOCAL_BWRAP_BIN",
        "NETPILOT_VERIFY_LOCAL_TEST_HARNESS",
        "ADB",
        "ADB_BIN",
        "ANDROID_SERIAL",
        "ADB_SERVER_SOCKET",
        "ANDROID_ADB_SERVER_PORT",
        "ADB_VENDOR_KEYS",
        "GOENV",
        "GOFLAGS",
        "GOTOOLCHAIN",
        "GOWORK",
        "GOCACHEPROG",
        "GRADLE_RO_DEP_CACHE",
    ):
        environment.pop(name, None)


def write_tripwire_sdk(root: Path) -> tuple[Path, Path]:
    sdk = root / "android-sdk"
    adb = sdk / "platform-tools" / "adb"
    emulator = sdk / "emulator" / "emulator"
    adb.parent.mkdir(parents=True)
    emulator.parent.mkdir(parents=True)
    tripwire = root / "android-tool-was-executed"
    body = textwrap.dedent(
        """\
        #!/usr/bin/env bash
        set -euo pipefail
        printf 'unexpected:%s\\n' "$0" >> "${NETPILOT_FAKE_ANDROID_TRIPWIRE:?}"
        exit 97
        """
    )
    for executable in (adb, emulator):
        executable.write_text(body, encoding="utf-8")
        executable.chmod(0o755)
    return sdk, tripwire


def probe_environment(sdk: Path, tripwire: Path) -> dict[str, str]:
    environment = os.environ.copy()
    clear_isolation_environment(environment)
    environment.update(
        {
            "ANDROID_HOME": str(sdk),
            "ANDROID_SDK_ROOT": str(sdk),
            "NETPILOT_FAKE_ANDROID_TRIPWIRE": str(tripwire),
        }
    )
    return environment


class VerifyLocalNoDeviceContractTest(unittest.TestCase):
    def test_interrupted_work_directory_is_not_a_go_package(self) -> None:
        template = re.search(
            r'work_dir="\$\(mktemp -d "([^"]+)"\)"',
            ENTRYPOINT.read_text(encoding="utf-8"),
        )
        self.assertIsNotNone(template)
        with tempfile.TemporaryDirectory() as temporary:
            root = Path(temporary)
            (root / "tmp").mkdir()
            (root / "go.mod").write_text("module example.test/verifyfixture\n\ngo 1.23\n")
            (root / "main.go").write_text("package verifyfixture\n")
            work = Path(subprocess.check_output(
                ["mktemp", "-d", template.group(1).replace("$REPO_ROOT", str(root))],
                text=True,
            ).strip())
            generated = work / "gradle-user-home/tmp/go/go-build123/b155"
            generated.mkdir(parents=True)
            (generated / "cgo.go").write_text("package leftover\n")
            environment = os.environ.copy()
            environment.update(GOWORK="off", GOFLAGS="", GOPROXY="off", GOTOOLCHAIN="local")
            packages = subprocess.check_output(
                ["go", "list", "./..."], cwd=root, env=environment, text=True,
            ).splitlines()
            self.assertEqual(["example.test/verifyfixture"], packages)

    def test_source_identity_excludes_python_bytecode_caches(self) -> None:
        entrypoint = ENTRYPOINT.read_text(encoding="utf-8")

        self.assertIn("! -path '*/__pycache__/*'", entrypoint)
        self.assertIn("! -name '*.pyc'", entrypoint)
        self.assertIn("! -name '*.pyo'", entrypoint)

    def test_makefile_exposes_only_the_isolated_public_entrypoint(self) -> None:
        makefile = MAKEFILE.read_text(encoding="utf-8")
        public = makefile.split("verify-local:\n", 1)[1].split(
            "\nverify-local-inner:",
            1,
        )[0]
        inner = makefile.split("verify-local-inner:\n", 1)[1].split(
            "\nbuild:",
            1,
        )[0]

        self.assertIn("scripts/verify-local-no-device.sh", public)
        self.assertNotIn("go test", public)
        self.assertTrue(
            inner.lstrip().startswith("@scripts/assert-verify-local-no-device-isolation.sh")
        )
        self.assertIn("go test -timeout=30m ./...", inner)
        self.assertIn("CGO_ENABLED=1 go test -race -count=1 -timeout=30m ./...", inner)
        self.assertNotIn("-short", inner)
        self.assertNotRegex(inner, r"go test[^\n]*(?:-run(?:=|\s)|-skip(?:=|\s))")
        self.assertIn(
            "assert-verify-local-no-device-isolation.sh --complete gate",
            inner,
        )
        self.assertIn("./gradlew --no-daemon", makefile)
        self.assertIn("override MAKE := /usr/bin/make", makefile)
        self.assertIsNone(
            re.search(r"(?m)^verify-local-[^:\n]*unsafe[^:\n]*:", makefile)
        )

    def test_bridge_binding_dependency_resolution_keeps_local_properties_frozen(
        self,
    ) -> None:
        makefile = MAKEFILE.read_text(encoding="utf-8")
        bridge_targets = makefile.split("bridge-bindings:\n", 1)[1].split(
            "\nverify-local:",
            1,
        )[0]

        self.assertIn("dart pub get --enforce-lockfile", bridge_targets)
        self.assertNotIn("flutter pub get", bridge_targets)

    def test_flutter_storage_mirror_is_opt_in(self) -> None:
        environment = os.environ.copy()
        environment.pop("FLUTTER_STORAGE_BASE_URL", None)
        environment.pop("NETPILOT_USE_CN_MIRROR", None)
        custom_mirror = "https://mirror.example.invalid/flutter"
        for settings, expected in [
            ({}, ""),
            ({"NETPILOT_USE_CN_MIRROR": "1"}, "https://storage.flutter-io.cn"),
            ({"FLUTTER_STORAGE_BASE_URL": custom_mirror, "NETPILOT_USE_CN_MIRROR": "1"}, custom_mirror),
        ]:
            with self.subTest(settings=settings):
                value = subprocess.check_output(
                    ["bash", "-c", 'source "$1" && printf %s "${FLUTTER_STORAGE_BASE_URL:-}"', "bash", str(ENV_SCRIPT)],
                    env=environment | settings, text=True,
                )
                self.assertEqual(value, expected)

    def test_environment_keeps_blockers_ahead_of_sdk_paths(self) -> None:
        source = ENV_SCRIPT.read_text(encoding="utf-8")

        self.assertIn('NETPILOT_VERIFY_LOCAL_NO_DEVICE_ACTIVE:-}" == "1"', source)
        self.assertIn('export PATH="$blocked_bin:$build_path"', source)
        self.assertIn('export ADB_BIN="$blocked_bin/adb"', source)
        self.assertIn('export ADB="$blocked_bin/adb"', source)

        with tempfile.TemporaryDirectory() as directory:
            root = Path(directory)
            blocked = root / "blocked-bin"
            tools = root / "tool-bin"
            blocked.mkdir()
            tools.mkdir()
            for name in ("adb", "emulator"):
                (blocked / name).symlink_to("/bin/false")
            environment = os.environ.copy()
            environment.update(
                {
                    "NETPILOT_VERIFY_LOCAL_NO_DEVICE_ACTIVE": "1",
                    "NETPILOT_VERIFY_LOCAL_NO_DEVICE_BLOCKED_BIN": str(blocked),
                    "NETPILOT_VERIFY_LOCAL_NO_DEVICE_TOOL_BIN": str(tools),
                    "NETPILOT_VERIFY_LOCAL_NO_DEVICE_BUILD_PATH": f"{tools}:/usr/bin:/bin",
                    "GOMAXPROCS": "2",
                    "GOMEMLIMIT": "4GiB",
                    "GOFLAGS": "-p=1",
                }
            )
            completed = subprocess.run(
                [
                    "/usr/bin/bash", "-p", "-c",
                    'source "$1"; printf "%s\\n" "$GOMAXPROCS" "$GOMEMLIMIT" "$GOFLAGS"',
                    "resource-environment", str(ENV_SCRIPT),
                ],
                cwd=ROOT, env=environment, text=True, capture_output=True, check=False,
            )
            self.assertEqual(0, completed.returncode, completed.stdout + completed.stderr)
            self.assertEqual(["2", "4GiB", "-p=1"], completed.stdout.splitlines())

    def test_gradle_cache_contract_separates_mutable_and_read_only_state(self) -> None:
        entrypoint = ENTRYPOINT.read_text(encoding="utf-8")
        assertion = ASSERTION.read_text(encoding="utf-8")

        self.assertIn('--setenv GRADLE_USER_HOME "$gradle_home"', entrypoint)
        self.assertIn(
            '--setenv GRADLE_RO_DEP_CACHE "$gradle_ro_dep_cache"',
            entrypoint,
        )
        self.assertIn(
            "-Dorg.gradle.projectcachedir=$gradle_project_cache",
            entrypoint,
        )
        self.assertIn(
            "-Dorg.gradle.project.kotlin.compiler.execution.strategy=in-process",
            entrypoint,
        )
        self.assertNotIn(
            "-Dkotlin.compiler.execution.strategy=in-process",
            entrypoint,
        )
        self.assertIn(
            '"$gradle_home/caches" \\\n'
            '    "$gradle_home/daemon" \\\n'
            '    "$gradle_home/kotlin-daemon"',
            entrypoint,
        )
        self.assertIn('"$gradle_home/workers"', entrypoint)
        self.assertIn(
            'cp -al -- \\\n'
            '        "$shared_dependency_files/."',
            entrypoint,
        )
        self.assertIn(
            'cp -a --reflink=auto -- \\\n'
            '        "$shared_netpilot_cache"',
            entrypoint,
        )
        self.assertNotIn(
            'ln -s "$(realpath -e -- "$shared_cache")" '
            '"$gradle_home/$cache_name"',
            entrypoint,
        )
        self.assertIn(
            "verify_local_no_device_gradle_mutable_state=invocation_local",
            assertion,
        )
        self.assertIn(
            "verify_local_no_device_gradle_project_cache=invocation_local",
            assertion,
        )
        self.assertIn(
            "verify_local_no_device_gradle_dependency_cache=readonly_snapshot",
            assertion,
        )

    def test_probe_bwrap_arguments_keep_gradle_shared_cache_read_only(self) -> None:
        with tempfile.TemporaryDirectory() as directory:
            root = Path(directory)
            sdk, tripwire = write_tripwire_sdk(root)
            argument_log = root / "bwrap-arguments.bin"
            fake_bwrap = root / "bwrap"
            fake_bwrap.write_text(
                textwrap.dedent(
                    """\
                    #!/usr/bin/bash -p
                    set -euo pipefail
                    printf '%s\\0' "$@" > "${NETPILOT_BWRAP_ARGUMENT_LOG:?}"
                    exit 73
                    """
                ),
                encoding="utf-8",
            )
            fake_bwrap.chmod(0o755)
            environment = probe_environment(sdk, tripwire)
            environment.update(
                {
                    "NETPILOT_VERIFY_LOCAL_BWRAP_BIN": str(fake_bwrap),
                    "NETPILOT_VERIFY_LOCAL_TEST_HARNESS": "1",
                    "NETPILOT_BWRAP_ARGUMENT_LOG": str(argument_log),
                    "FLUTTER_STORAGE_BASE_URL": "https://mirror.example.invalid/flutter",
                    "GRADLE_OPTS": "-Xmx8G -Dorg.gradle.workers.max=99",
                    "JAVA_TOOL_OPTIONS": "-javaagent:/must/not/load.jar",
                    "JDK_JAVA_OPTIONS": "-XX:ActiveProcessorCount=99",
                    "_JAVA_OPTIONS": "-Xmx8G",
                }
            )

            completed = subprocess.run(
                [str(ENTRYPOINT), "--probe-only"],
                cwd=ROOT,
                env=environment,
                text=True,
                capture_output=True,
                check=False,
            )

            self.assertEqual(73, completed.returncode, completed.stdout + completed.stderr)
            raw_arguments = argument_log.read_bytes().split(b"\0")
            self.assertEqual(b"", raw_arguments[-1])
            arguments = [value.decode("utf-8") for value in raw_arguments[:-1]]
            setenv_values = {
                arguments[index + 1]: arguments[index + 2]
                for index, value in enumerate(arguments[:-2])
                if value == "--setenv"
            }
            self.assertEqual(environment["FLUTTER_STORAGE_BASE_URL"], setenv_values["FLUTTER_STORAGE_BASE_URL"])
            gradle_home = setenv_values["GRADLE_USER_HOME"]
            read_only_cache = setenv_values["GRADLE_RO_DEP_CACHE"]
            project_cache = setenv_values[
                "NETPILOT_VERIFY_LOCAL_NO_DEVICE_GRADLE_PROJECT_CACHE"
            ]
            self.assertNotEqual(str(Path.home() / ".gradle"), gradle_home)
            self.assertNotEqual(str(Path.home() / ".gradle" / "caches"), read_only_cache)
            self.assertEqual(str(Path(gradle_home) / "project-cache"), project_cache)
            self.assertIn(
                f"-Dorg.gradle.projectcachedir={project_cache}",
                setenv_values["GRADLE_OPTS"],
            )
            self.assertEqual(
                expected_gradle_options(project_cache), setenv_values["GRADLE_OPTS"]
            )
            self.assertIn("--clearenv", arguments)
            for injection in ("JAVA_TOOL_OPTIONS", "JDK_JAVA_OPTIONS", "_JAVA_OPTIONS"):
                self.assertNotIn(injection, setenv_values)
            self.assertIn(
                ["--ro-bind", read_only_cache, read_only_cache],
                [arguments[index : index + 3] for index in range(len(arguments) - 2)],
            )
            self.assertNotIn(
                ["--bind", str(Path.home() / ".gradle" / "caches")],
                [arguments[index : index + 2] for index in range(len(arguments) - 1)],
            )
            wrapper_zip = setenv_values[
                "NETPILOT_VERIFY_LOCAL_NO_DEVICE_GRADLE_WRAPPER_ZIP"
            ]
            self.assertEqual(
                "",
                wrapper_zip,
                "the explicit probe harness must not scan the real Wrapper cache",
            )
            self.assertFalse(tripwire.exists(), "an Android tripwire binary was executed")

    def test_gradle_budget_guard_rejects_missing_or_injected_options(self) -> None:
        guard = re.search(
            r'(\[\[ "\$\{GRADLE_OPTS:-\}" == .*?\]\] \|\|\s+fail "[^"]+")',
            ASSERTION.read_text(encoding="utf-8"),
            re.DOTALL,
        )
        self.assertIsNotNone(guard)
        project_cache = "/tmp/netpilot-invocation/project-cache"
        expected = expected_gradle_options(project_cache)
        candidates = [
            (expected, 0),
            (None, 23),
            (expected.replace("-Xmx1536m", "-Xmx8G"), 23),
            (expected.replace("MaxMetaspaceSize=512m", "MaxMetaspaceSize=4G"), 23),
            (expected.replace("org.gradle.workers.max=1", "org.gradle.workers.max=8"), 23),
            (expected.replace("ActiveProcessorCount=2", "ActiveProcessorCount=99"), 23),
            (expected + " -Dorg.gradle.projectcachedir=/tmp/escape", 23),
            (expected + " -javaagent:/must/not/load.jar", 23),
        ]
        script = 'fail() { exit 23; }\ngradle_project_cache="$1"\n' + guard.group(1)
        for options, code in candidates:
            with self.subTest(options=options):
                environment = {"PATH": "/usr/bin:/bin"}
                if options is not None:
                    environment["GRADLE_OPTS"] = options
                completed = subprocess.run(
                    ["/usr/bin/bash", "-p", "-c", script, "gradle-budget", project_cache],
                    cwd=ROOT,
                    env=environment,
                    text=True,
                    capture_output=True,
                    check=False,
                )
                self.assertEqual(code, completed.returncode, completed.stderr)

    def test_android_test_workers_have_fixed_process_budget(self) -> None:
        source = ANDROID_APP_BUILD.read_text(encoding="utf-8")
        block = re.search(
            r"tasks\.withType<Test>\(\)\.configureEach \{(.*?)\n\}",
            source,
            re.DOTALL,
        )
        self.assertIsNotNone(block)
        body = block.group(1)
        self.assertRegex(body, r"(?m)^\s*maxParallelForks = 1$")
        self.assertRegex(body, r'(?m)^\s*maxHeapSize = "512m"$')
        self.assertEqual(
            [
                "-XX:MaxMetaspaceSize=512m",
                "-XX:ReservedCodeCacheSize=256m",
                "-XX:ActiveProcessorCount=2",
            ],
            re.findall(r'"(-XX:[^"]+)"', body),
        )
        self.assertNotIn("environmentVariable", body)
        self.assertNotIn("System.getenv", body)

    def test_direct_assertion_without_namespace_marker_fails_closed(self) -> None:
        environment = os.environ.copy()
        clear_isolation_environment(environment)
        completed = subprocess.run(
            [str(ASSERTION)],
            cwd=ROOT,
            env=environment,
            text=True,
            capture_output=True,
            check=False,
        )

        self.assertNotEqual(0, completed.returncode)
        self.assertIn("missing active marker", completed.stderr)

    def test_recursive_public_entry_is_rejected_before_bubblewrap(self) -> None:
        environment = os.environ.copy()
        environment["NETPILOT_VERIFY_LOCAL_NO_DEVICE_ACTIVE"] = "1"
        environment["NETPILOT_VERIFY_LOCAL_BWRAP_BIN"] = "/path/must/not/run"
        completed = subprocess.run(
            [str(ENTRYPOINT), "--probe-only"],
            cwd=ROOT,
            env=environment,
            text=True,
            capture_output=True,
            check=False,
        )

        self.assertNotEqual(0, completed.returncode)
        self.assertIn("recursive entry is forbidden", completed.stderr)

    def test_fake_tool_child_cannot_reenter_public_gate(self) -> None:
        environment = os.environ.copy()
        clear_isolation_environment(environment)
        environment["NETPILOT_VERIFY_LOCAL_NO_DEVICE_SCRIPT_TEST_CHILD"] = "1"
        environment["NETPILOT_VERIFY_LOCAL_BWRAP_BIN"] = "/path/must/not/run"
        completed = subprocess.run(
            [str(ENTRYPOINT), "--probe-only"],
            cwd=ROOT,
            env=environment,
            text=True,
            capture_output=True,
            check=False,
        )

        self.assertNotEqual(0, completed.returncode)
        self.assertIn("fake-tool script-test child cannot re-enter", completed.stderr)

    def test_bubblewrap_setup_failure_is_propagated_with_end_evidence(self) -> None:
        with tempfile.TemporaryDirectory() as directory:
            root = Path(directory)
            sdk, tripwire = write_tripwire_sdk(root)
            fake_bwrap = root / "bwrap"
            fake_bwrap.write_text("#!/usr/bin/env bash\nexit 73\n", encoding="utf-8")
            fake_bwrap.chmod(0o755)
            environment = probe_environment(sdk, tripwire)
            environment["NETPILOT_VERIFY_LOCAL_BWRAP_BIN"] = str(fake_bwrap)
            environment["NETPILOT_VERIFY_LOCAL_TEST_HARNESS"] = "1"

            completed = subprocess.run(
                [str(ENTRYPOINT), "--probe-only"],
                cwd=ROOT,
                env=environment,
                text=True,
                capture_output=True,
                check=False,
            )

            self.assertEqual(73, completed.returncode, completed.stdout + completed.stderr)
            self.assertIn("verify_local_no_device_gate_start=1", completed.stdout)
            self.assertIn("verify_local_no_device_gate_end=1", completed.stdout)
            self.assertIn("verify_local_no_device_gate_exit=73", completed.stdout)
            self.assertFalse(tripwire.exists(), "an Android tripwire binary was executed")

    def test_successful_fake_bubblewrap_without_handshake_is_rejected(self) -> None:
        with tempfile.TemporaryDirectory() as directory:
            root = Path(directory)
            sdk, tripwire = write_tripwire_sdk(root)
            environment = probe_environment(sdk, tripwire)
            environment["NETPILOT_VERIFY_LOCAL_BWRAP_BIN"] = "/bin/true"
            environment["NETPILOT_VERIFY_LOCAL_TEST_HARNESS"] = "1"

            completed = subprocess.run(
                [str(ENTRYPOINT), "--probe-only"],
                cwd=ROOT,
                env=environment,
                text=True,
                capture_output=True,
                check=False,
            )

            self.assertEqual(70, completed.returncode, completed.stdout + completed.stderr)
            self.assertIn("isolation validation handshake is missing", completed.stderr)
            self.assertIn("verify_local_no_device_gate_exit=70", completed.stdout)
            self.assertFalse(tripwire.exists(), "an Android tripwire binary was executed")

    def test_unsafe_make_execution_modes_are_rejected_at_parse_time(self) -> None:
        for goal in ("verify-local", "test"):
            for option in ("-n", "-t", "-i", "-q"):
                with self.subTest(goal=goal, option=option):
                    completed = subprocess.run(
                        ["make", option, goal],
                        cwd=ROOT,
                        env=os.environ.copy(),
                        text=True,
                        capture_output=True,
                        check=False,
                    )
                    self.assertNotEqual(0, completed.returncode)
                    self.assertIn("verify-local forbids", completed.stderr)
                    self.assertNotIn(
                        "verify_local_no_device_gate_start=1",
                        completed.stdout,
                    )
        default_dry_run = subprocess.run(
            ["make", "-n"],
            cwd=ROOT,
            env=os.environ.copy(),
            text=True,
            capture_output=True,
            check=False,
        )
        self.assertNotEqual(0, default_dry_run.returncode)
        self.assertIn("verify-local forbids", default_dry_run.stderr)

    def test_safe_make_output_flag_is_not_misclassified(self) -> None:
        with tempfile.TemporaryDirectory() as directory:
            probe_makefile = Path(directory) / "safe-flags.mk"
            probe_makefile.write_text(
                textwrap.dedent(
                    f"""\
                    include {MAKEFILE}
                    verify-local-inner:
                    \t@printf 'verify_local_safe_make_flags=executed\\n'
                    """
                ),
                encoding="utf-8",
            )
            completed = subprocess.run(
                [
                    "make",
                    "-Otarget",
                    "-f",
                    str(probe_makefile),
                    "verify-local-inner",
                ],
                cwd=ROOT,
                env=os.environ.copy(),
                text=True,
                capture_output=True,
                check=False,
            )

            self.assertEqual(0, completed.returncode, completed.stdout + completed.stderr)
            self.assertIn("verify_local_safe_make_flags=executed", completed.stdout)

    def test_make_shell_and_shellflags_cannot_be_overridden(self) -> None:
        with tempfile.TemporaryDirectory() as directory:
            root = Path(directory)
            probe_makefile = root / "probe.mk"
            bash_tripwire = root / "fake-bash-ran"
            fake_bin = root / "bin"
            fake_bin.mkdir()
            fake_bash = fake_bin / "bash"
            fake_bash.write_text(
                f"#!/usr/bin/bash -p\nprintf ran > {bash_tripwire}\nexit 0\n",
                encoding="utf-8",
            )
            fake_bash.chmod(0o755)
            bash_env = root / "bash-env"
            bash_env.write_text("exit 0\n", encoding="utf-8")
            probe_makefile.write_text(
                textwrap.dedent(
                    f"""\
                    include {MAKEFILE}
                    .PHONY: verify-local-shell-contract-probe
                    verify-local-shell-contract-probe:
                    \t@printf 'verify_local_shell_contract=executed:%s\\n' "$$BASH_VERSION"
                    """
                ),
                encoding="utf-8",
            )
            environment = os.environ.copy()
            environment["PATH"] = f"{fake_bin}:/usr/bin:/bin"
            environment["BASH_ENV"] = str(bash_env)
            completed = subprocess.run(
                [
                    "/usr/bin/make",
                    "-f",
                    str(probe_makefile),
                    "SHELL=/bin/true",
                    ".SHELLFLAGS=-n",
                    "verify-local-shell-contract-probe",
                ],
                cwd=ROOT,
                env=environment,
                text=True,
                capture_output=True,
                check=False,
            )

            self.assertEqual(0, completed.returncode, completed.stdout + completed.stderr)
            self.assertRegex(
                completed.stdout,
                r"verify_local_shell_contract=executed:[1-9][0-9.]+",
            )
            self.assertFalse(bash_tripwire.exists())

    def test_recursive_make_command_cannot_be_replaced_by_environment(self) -> None:
        with tempfile.TemporaryDirectory() as directory:
            probe_makefile = Path(directory) / "recursive.mk"
            probe_makefile.write_text(
                textwrap.dedent(
                    f"""\
                    include {MAKEFILE}
                    .PHONY: verify-local-recursive-parent verify-local-recursive-child
                    verify-local-recursive-parent:
                    \t@$(MAKE) --no-print-directory -f {Path(directory) / "recursive.mk"} verify-local-recursive-child
                    verify-local-recursive-child:
                    \t@printf 'verify_local_recursive_make=executed\\n'
                    """
                ),
                encoding="utf-8",
            )
            environment = os.environ.copy()
            environment["MAKE"] = "/bin/true"
            completed = subprocess.run(
                [
                    "/usr/bin/make",
                    "-f",
                    str(probe_makefile),
                    "MAKE=/bin/true",
                    "verify-local-recursive-parent",
                ],
                cwd=ROOT,
                env=environment,
                text=True,
                capture_output=True,
                check=False,
            )

            self.assertEqual(0, completed.returncode, completed.stdout + completed.stderr)
            self.assertIn("verify_local_recursive_make=executed", completed.stdout)

    def test_entrypoint_ignores_path_bash_and_bash_env_startup_hooks(self) -> None:
        with tempfile.TemporaryDirectory() as directory:
            root = Path(directory)
            tripwire = root / "startup-hook-ran"
            fake_bin = root / "bin"
            fake_bin.mkdir()
            fake_bash = fake_bin / "bash"
            fake_bash.write_text(
                f"#!/usr/bin/bash -p\nprintf ran > {tripwire}\nexit 0\n",
                encoding="utf-8",
            )
            fake_bash.chmod(0o755)
            bash_env = root / "bash-env"
            bash_env.write_text(f"printf ran > {tripwire}; exit 0\n", encoding="utf-8")
            environment = os.environ.copy()
            environment["PATH"] = f"{fake_bin}:/usr/bin:/bin"
            environment["BASH_ENV"] = str(bash_env)

            completed = subprocess.run(
                [str(ENTRYPOINT), "--help"],
                cwd=ROOT,
                env=environment,
                text=True,
                capture_output=True,
                check=False,
            )

            self.assertEqual(0, completed.returncode, completed.stdout + completed.stderr)
            self.assertIn("Usage: scripts/verify-local-no-device.sh", completed.stdout)
            self.assertFalse(tripwire.exists())

    def test_outer_wrapper_preflight_ignores_python_injection_environment(self) -> None:
        with tempfile.TemporaryDirectory() as directory:
            root = Path(directory)
            sdk, tripwire = write_tripwire_sdk(root)
            fake_bwrap = root / "bwrap"
            fake_bwrap.write_text("#!/usr/bin/bash -p\nexit 73\n", encoding="utf-8")
            fake_bwrap.chmod(0o755)
            python_tripwire = root / "python-startup-ran"
            injected_modules = root / "python-injection"
            injected_modules.mkdir()
            (injected_modules / "sitecustomize.py").write_text(
                f"from pathlib import Path\nPath({str(python_tripwire)!r}).write_text('ran')\n",
                encoding="utf-8",
            )
            environment = probe_environment(sdk, tripwire)
            environment.update(
                {
                    "NETPILOT_VERIFY_LOCAL_BWRAP_BIN": str(fake_bwrap),
                    "NETPILOT_VERIFY_LOCAL_TEST_HARNESS": "1",
                    "PYTHONHOME": "/must/not/be-used",
                    "PYTHONPATH": str(injected_modules),
                    "PYTHONINSPECT": "1",
                    "PYTHONOPTIMIZE": "2",
                }
            )

            completed = subprocess.run(
                [str(ENTRYPOINT), "--probe-only"],
                cwd=ROOT,
                env=environment,
                text=True,
                capture_output=True,
                check=False,
            )

            self.assertEqual(73, completed.returncode, completed.stdout + completed.stderr)
            self.assertFalse(python_tripwire.exists())
            self.assertFalse(tripwire.exists(), "an Android tripwire binary was executed")

    @unittest.skipIf(ACTIVE, "the public entrypoint must not recurse from the active gate")
    def test_real_namespace_masks_fake_adb_emulator_and_usb_view(self) -> None:
        bwrap = shutil.which("bwrap")
        if bwrap is None:
            self.skipTest("bubblewrap is unavailable on this host")

        with tempfile.TemporaryDirectory() as directory:
            root = Path(directory)
            sdk, tripwire = write_tripwire_sdk(root)
            environment = probe_environment(sdk, tripwire)
            environment.update(
                {
                    "GOFLAGS": "-run=^$",
                    "GOMAXPROCS": "99",
                    "GOMEMLIMIT": "100MiB",
                    "GOENV": str(root / "host-go-env"),
                    "GOTOOLCHAIN": "auto",
                    "GOWORK": str(root / "host-go.work"),
                    "MAKE": "/bin/true",
                    "PYTHONOPTIMIZE": "2",
                    "JAVA_TOOL_OPTIONS": "-javaagent:/must/not/load.jar",
                }
            )

            completed = subprocess.run(
                [str(ENTRYPOINT), "--probe-only"],
                cwd=ROOT,
                env=environment,
                text=True,
                capture_output=True,
                check=False,
            )

            self.assertEqual(0, completed.returncode, completed.stdout + completed.stderr)
            self.assertIn("verify_local_no_device_isolation=validated", completed.stdout)
            self.assertIn("verify_local_no_device_usb_device_nodes=empty", completed.stdout)
            self.assertIn("verify_local_no_device_usb_sys_bus_view=empty", completed.stdout)
            self.assertIn("verify_local_no_device_network_namespace=isolated", completed.stdout)
            self.assertIn("verify_local_no_device_environment=allowlisted", completed.stdout)
            self.assertIn("verify_local_no_device_go_flags=-p=1", completed.stdout)
            self.assertIn("verify_local_no_device_go_max_procs=2", completed.stdout)
            self.assertIn("verify_local_no_device_go_memory_limit=4GiB", completed.stdout)
            self.assertIn("verify_local_no_device_gradle_home=invocation_local", completed.stdout)
            self.assertIn(
                "verify_local_no_device_gradle_project_cache=invocation_local",
                completed.stdout,
            )
            self.assertIn("verify_local_no_device_adb_blocked=true", completed.stdout)
            self.assertIn("verify_local_no_device_emulator_blocked=true", completed.stdout)
            self.assertIn(
                "verify_local_no_device_adb_server_socket_blocked=true",
                completed.stdout,
            )
            self.assertIn("verify_local_no_device_gate_exit=0", completed.stdout)
            self.assertFalse(tripwire.exists(), "an Android tripwire binary was executed")

    @unittest.skipUnless(ACTIVE, "requires the already active no-device namespace")
    def test_active_full_gate_namespace_revalidates_before_tests(self) -> None:
        completed = subprocess.run(
            [str(ASSERTION)],
            cwd=ROOT,
            env=os.environ.copy(),
            text=True,
            capture_output=True,
            check=False,
        )

        self.assertEqual(0, completed.returncode, completed.stdout + completed.stderr)
        self.assertIn("verify_local_no_device_isolation=validated", completed.stdout)


if __name__ == "__main__":
    unittest.main()
