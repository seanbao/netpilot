"""Pure fake-tool tests: physical reset consent must precede all gate side effects."""
import os
from pathlib import Path
import shutil
import subprocess
import tempfile
import unittest

ROOT = Path(__file__).resolve().parents[2]
FLAG = "--allow-app-data-reset"
SMOKE = "android-live-yaml-smoke-arm64"
SUITE = "android-physical-arm64-runtime-suite"
ACKS = {
    SMOKE: "ANDROID_LIVE_YAML_ARM64_ALLOW_APP_DATA_RESET",
    SUITE: "ANDROID_PHYSICAL_ARM64_RUNTIME_SUITE_ALLOW_APP_DATA_RESET",
}


class AndroidPhysicalAppDataResetConsentTest(unittest.TestCase):
    def setUp(self):
        temporary = tempfile.TemporaryDirectory()
        self.addCleanup(temporary.cleanup)
        self.repo = Path(temporary.name)
        self.scripts = self.repo / "scripts"
        self.scripts.mkdir()
        self.bin = self.repo / "fake-bin"
        self.bin.mkdir()
        self.calls = self.repo / "calls.log"
        self.out = self.repo / "evidence-must-not-exist"
        self.fixture = self.repo / "fixture.yaml"
        self.fixture.write_text("proxies: []\n", encoding="utf-8")
        for name in ACKS:
            shutil.copy2(ROOT / "scripts" / f"{name}.sh", self.scripts / f"{name}.sh")
        shutil.copy2(ROOT / "Makefile", self.repo / "Makefile")
        shutil.copy2(ROOT / "scripts/assert_make_app_data_reset_ack.py", self.scripts / "assert_make_app_data_reset_ack.py")
        self.write_executable(self.scripts / "env.sh", 'printf "env:sourced\\n" >>"$CALL_LOG"\n')
        self.write_executable(
            self.bin / "controlled-adb",
            '#!/usr/bin/bash\nprintf "fake-adb:%s\\n" "$*" >>"$CALL_LOG"\nexit 91\n',
        )
        for name in ("adb", "make", "flutter", "gradle", "java", "go"):
            self.write_executable(
                self.bin / name,
                '#!/usr/bin/bash\nprintf "forbidden-fallback:%s:%s\\n" "$0" "$*" >>"$CALL_LOG"\nexit 92\n',
            )
        self.write_executable(
            self.scripts / "android-install-debug-test.sh",
            '#!/usr/bin/bash\nprintf "forbidden-installer:%s\\n" "$*" >>"$CALL_LOG"\nexit 93\n',
        )
        self.env = {
            key: value for key, value in os.environ.items()
            if key not in ("MAKEFLAGS", "MAKEOVERRIDES", "MFLAGS", "BASH_ENV", "ENV", *ACKS.values())
        }
        self.env.update({
            "PATH": f"{self.bin}:/usr/bin:/bin",
            "CALL_LOG": str(self.calls),
            "ADB_BIN": str(self.bin / "controlled-adb"),
            "ADB": str(self.bin / "controlled-adb"),
            "ANDROID_SERIAL": "fake-device-no-real-transport",
            "NETPILOT_PRIVATE_YAML": str(self.fixture),
            "ALLOW_APP_DATA_RESET": "1",  # Environment never authorizes a run.
            "ANDROID_PHYSICAL_ARM64_FULL_UI_ACK_APP_DATA_CLEAR": "1",
        })

    @staticmethod
    def write_executable(path, source):
        path.write_text(source, encoding="utf-8")
        path.chmod(0o700)

    def log(self):
        return self.calls.read_text(encoding="utf-8") if self.calls.exists() else ""

    def run_gate(self, name, options=()):
        args = ["/usr/bin/bash", str(self.scripts / f"{name}.sh"), "--serial", "fake-device-no-real-transport", "--out", str(self.out)]
        if name == SUITE:
            args += ["--private-yaml-device-path", "/sdcard/Documents/clash/test.yaml"]
        return subprocess.run(args + list(options), cwd=self.repo, env=self.env, capture_output=True, text=True, timeout=5)

    def assert_refused_without_effects(self, result):
        self.assertEqual(2, result.returncode, result.stdout + result.stderr)
        self.assertIn(FLAG, result.stderr)
        self.assertIn("history", result.stderr)
        self.assertEqual("", self.log(), "even env/toolchain loading must follow explicit consent")
        self.assertFalse(self.out.exists(), "refusal must not create evidence directories")

    def test_smoke_without_flag_refuses_all_reuse_modes_before_any_effect(self):
        for options in ((), ("--skip-build",), ("--skip-build", "--already-reinstalled"), ("--skip-build", "--already-reinstalled", "--keep-test-package")):
            with self.subTest(options=options):
                self.assert_refused_without_effects(self.run_gate(SMOKE, options))

    def test_suite_without_flag_refuses_before_any_effect(self):
        self.assert_refused_without_effects(self.run_gate(SUITE))

    def test_help_is_side_effect_free_and_names_irrecoverable_app_data(self):
        for name in ACKS:
            with self.subTest(name=name):
                result = subprocess.run(["/usr/bin/bash", str(self.scripts / f"{name}.sh"), "--help"], cwd=self.repo, env=self.env, capture_output=True, text=True, timeout=5)
                self.assertEqual(0, result.returncode, result.stderr)
                for marker in (FLAG, "disposable test device", "profiles", "settings", "history", "androidTest" if name == SMOKE else "app.netpilot.android.test"):
                    self.assertIn(marker, result.stdout)
                self.assertEqual("", self.log())
                self.assertFalse(self.out.exists())

    def test_explicit_flag_reaches_original_adb_preflight_without_clearing(self):
        for name in ACKS:
            with self.subTest(name=name):
                self.calls.unlink(missing_ok=True)
                # Both modes stop on fake getprop; no reset/instrumentation is performed.
                result = self.run_gate(name, (FLAG,))
                self.assertNotEqual(0, result.returncode)
                calls = self.log()
                self.assertTrue(calls.startswith("env:sourced\n"), calls)
                self.assertIn("fake-adb:-s fake-device-no-real-transport shell getprop ro.build.version.sdk", calls)
                for forbidden in (" pm clear ", " pm grant ", " appops set ", "forbidden-fallback", "forbidden-installer"):
                    self.assertNotIn(forbidden, calls)
                if self.out.exists():
                    shutil.rmtree(self.out)

    def run_make(self, name, arguments=()):
        return subprocess.run(["/usr/bin/make", "--no-print-directory", name, f"ANDROID_LIVE_YAML_ARM64_EVIDENCE={self.out}", f"ANDROID_PHYSICAL_ARM64_RUNTIME_SUITE_EVIDENCE={self.out}", "ANDROID_PHYSICAL_ARM64_PRIVATE_YAML_DEVICE_PATH=/sdcard/Documents/clash/test.yaml", *arguments], cwd=self.repo, env=self.env, capture_output=True, text=True, timeout=5)

    def test_make_without_explicit_command_line_ack_rejects_env_and_old_ack(self):
        for name, variable in ACKS.items():
            for inherited in ("", "1"):
                with self.subTest(name=name, inherited=inherited):
                    self.env[variable] = inherited
                    result = self.run_make(name)
                    self.assert_refused_without_effects(result)
                    self.assertIn(f"{variable}=1", result.stderr)
                    self.env.pop(variable)

    def test_make_ignore_errors_cannot_turn_a_refusal_into_reset_permission(self):
        for name in ACKS:
            with self.subTest(name=name):
                result = self.run_make(name, ("--ignore-errors",))
                self.assertIn(FLAG, result.stderr)
                self.assertEqual("", self.log())
                self.assertFalse(self.out.exists())

    def test_make_inherited_makeflags_and_makeoverrides_do_not_authorize_reset(self):
        for name, variable in ACKS.items():
            cases = (
                {"MAKEFLAGS": f"-- {variable}=1"},
                {"MAKEFLAGS": f"-- {variable}=1", "MAKEOVERRIDES": f"{variable}=1"},
                {"MAKEFLAGS": "-- $(MAKEOVERRIDES)", "MAKEOVERRIDES": f"{variable}=1"},
            )
            for inherited in cases:
                for options in ((), ("--ignore-errors",)):
                    with self.subTest(name=name, inherited=inherited, options=options):
                        self.env.update(inherited)
                        result = self.run_make(name, options)
                        if not options:
                            self.assertEqual(2, result.returncode, result.stderr)
                        self.assertIn("current Make argv", result.stderr)
                        self.assertEqual("", self.log())
                        self.assertFalse(self.out.exists())
                        for key in inherited:
                            self.env.pop(key)

    def test_recursive_make_requires_a_new_explicit_child_assignment(self):
        relay = self.repo / "relay.mk"
        for name, variable in ACKS.items():
            with self.subTest(name=name):
                relay.write_text(f"relay:\n\t/usr/bin/make --no-print-directory -f Makefile {name}\n", encoding="utf-8")
                args = ["/usr/bin/make", "--no-print-directory", "-f", str(relay), "relay", f"{variable}=1", f"ANDROID_LIVE_YAML_ARM64_EVIDENCE={self.out}", f"ANDROID_PHYSICAL_ARM64_RUNTIME_SUITE_EVIDENCE={self.out}", "ANDROID_PHYSICAL_ARM64_PRIVATE_YAML_DEVICE_PATH=/sdcard/Documents/clash/test.yaml"]
                result = subprocess.run(args, cwd=self.repo, env=self.env, capture_output=True, text=True, timeout=5)
                self.assertEqual(2, result.returncode, result.stderr)
                self.assertIn("current Make argv", result.stderr)
                self.assertEqual("", self.log())
                self.assertFalse(self.out.exists())

    def test_ack_helper_fails_closed_outside_a_make_recipe(self):
        for variable in ACKS.values():
            with self.subTest(variable=variable):
                result = subprocess.run(["/usr/bin/python3", str(self.scripts / "assert_make_app_data_reset_ack.py"), variable], cwd=self.repo, env=self.env, capture_output=True, text=True, timeout=5)
                self.assertEqual(2, result.returncode, result.stderr)
                self.assertIn("current Make argv", result.stderr)
                self.assertEqual("", self.log())
                self.assertFalse(self.out.exists())

    def test_make_explicit_ack_passes_flag_to_guarded_gate(self):
        for name, variable in ACKS.items():
            for options in ((), ("--ignore-errors",)):
                with self.subTest(name=name, options=options):
                    self.calls.unlink(missing_ok=True)
                    # An actual argv assignment remains valid with inherited Make
                    # flags and with -i; only the fake preflight can run here.
                    self.env.update({"MAKEFLAGS": f"-- {variable}=1", "MAKEOVERRIDES": f"{variable}=1"})
                    result = self.run_make(name, (f"{variable}=1", *options))
                    if not options:
                        self.assertNotEqual(0, result.returncode)
                    self.assertNotIn("current Make argv", result.stderr)
                    self.assertIn("fake-adb:-s fake-device-no-real-transport shell getprop ro.build.version.sdk", self.log())
                    self.assertNotIn("forbidden-fallback", self.log())
                    self.assertNotIn(" pm clear ", self.log())
                    for key in ("MAKEFLAGS", "MAKEOVERRIDES"):
                        self.env.pop(key)
                    if self.out.exists():
                        shutil.rmtree(self.out)

    def test_suite_child_invocation_explicitly_propagates_consent(self):
        source = (self.scripts / f"{SUITE}.sh").read_text(encoding="utf-8")
        # Execute the actual child command, with only run_stage's surrounding
        # evidence machinery stubbed; the child is the real staged smoke script.
        block = "run_stage \\\n    live_yaml \\\n" + source.split("run_stage \\\n    live_yaml \\\n", 1)[1].split('CURRENT_STAGE="final_cleanup"', 1)[0]
        harness = 'set -euo pipefail\nrun_stage() { shift 4; "$@"; }\n' + block
        env = {**self.env, "OUT_DIR": str(self.out), "ADB_SERIAL": "fake-device-no-real-transport", "LIVE_YAML_GATE": str(self.scripts / f"{SMOKE}.sh")}
        result = subprocess.run(["/usr/bin/bash", "-c", harness], cwd=self.repo, env=env, capture_output=True, text=True, timeout=5)
        self.assertNotEqual(0, result.returncode)
        self.assertIn("fake-adb:-s fake-device-no-real-transport shell getprop ro.build.version.sdk", self.log())
        self.assertNotIn(" pm clear ", self.log())
        self.assertNotIn("forbidden-fallback", self.log())


if __name__ == "__main__":
    unittest.main()
