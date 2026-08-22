"""Real shell entry tests with a temporary SDK-env tripwire; no SDK/ADB/device."""
from pathlib import Path
import os
import shutil
import subprocess
import tempfile
import unittest

SCRIPTS = Path(os.environ.get("NETPILOT_DESTRUCTIVE_GATES_UNDER_TEST", str(Path(__file__).resolve().parents[1])))
MAKEFILE = Path(__file__).resolve().parents[2] / "Makefile"
NAMES = (
    "android-notification-stop-process-death-gate.sh",
    "android-native-runtime-process-death-gate.sh",
    "android-vpn-takeover-e2e-gate.sh",
    "android-vpn-permission-e2e-gate.sh",
)


class AndroidDestructiveDeviceOptInTest(unittest.TestCase):
    def invoke(self, name, args, extra=None):
        with tempfile.TemporaryDirectory() as temporary:
            root = Path(temporary); scripts = root/"scripts"; scripts.mkdir()
            script = scripts/name; shutil.copyfile(SCRIPTS/name, script)
            marker = root/"sdk-boundary"
            # Loading this fake env terminates the child before any original
            # build/ADB/reset/trap code can run. Reaching it is observed behavior.
            (scripts/"env.sh").write_text('printf sdk-boundary >"$NP_OPT_IN_TRIPWIRE"\nexit 91\n')
            env = dict(os.environ)
            for key in ("BASH_ENV", "ENV", "SHELLOPTS", "BASHOPTS", "CDPATH"):
                env.pop(key, None)
            env.update(NP_OPT_IN_TRIPWIRE=str(marker))
            if extra: env.update(extra)
            done = subprocess.run(["bash", str(script), *args], env=env, text=True, capture_output=True, timeout=5)
            return done.returncode, done.stdout, done.stderr, marker.exists()

    def test_missing_mismatched_duplicate_or_environment_only_scope_stops_before_SDK(self):
        cases = (
            ([], {}),
            (["--serial", "disposable-1", "--skip-build"], {}),
            (["--serial", "disposable-1", "--already-installed"], {}),
            (["--serial", "disposable-1", "--destructive-test-device", "other-2"], {}),
            (["--destructive-test-device", "disposable-1"], {"ANDROID_SERIAL": "disposable-1", "ADB_SERIAL": "disposable-1"}),
            (["--out", "--serial", "disposable-1", "--destructive-test-device", "disposable-1"], {}),
            (["--serial", "disposable-1", "--serial", "disposable-1", "--destructive-test-device", "disposable-1"], {}),
            (["--serial", "disposable-1", "--destructive-test-device", "disposable-1", "--destructive-test-device", "disposable-1"], {}),
        )
        for name in NAMES:
            for args, env in cases:
                with self.subTest(name=name, args=args):
                    code, _, _, entered = self.invoke(name, args, env)
                    self.assertEqual(2, code); self.assertFalse(entered)

    def test_help_is_read_only_before_SDK_setup(self):
        for name in NAMES:
            with self.subTest(name=name):
                code, output, _, entered = self.invoke(name, ["--help"])
                self.assertEqual(0, code); self.assertFalse(entered)
                self.assertIn("--destructive-test-device SERIAL", output)
                serial_line = next(line for line in output.splitlines() if line.lstrip().startswith("--serial SERIAL"))
                self.assertIn("Required explicit dedicated-device serial", serial_line)
                self.assertNotIn("Auto-select", serial_line)

    def test_exact_explicit_device_scope_reaches_original_SDK_boundary_once(self):
        for name in NAMES:
            with self.subTest(name=name):
                code, _, _, entered = self.invoke(name, ["--serial", "disposable-1", "--destructive-test-device", "disposable-1", "--skip-build"])
                self.assertEqual(91, code); self.assertTrue(entered)

    def test_guard_is_before_original_environment_and_EXIT_trap(self):
        for name in NAMES:
            with self.subTest(name=name):
                text = (SCRIPTS/name).read_text()
                guard = text.index("_np_reset_args=(\"$@\")")
                self.assertLess(guard, text.index('source "$REPO_ROOT/scripts/env.sh"'))
                if "trap " in text:self.assertLess(guard, text.index("trap "))
                self.assertIn("        --destructive-test-device)\n            shift 2", text)

    def test_make_reset_targets_refuse_unsafe_scope_before_tools(self):
        targets = (
            "android-connected-reset",
            "android-connected-test",
            "android-connected-test-x64",
            "android-connected-test-api24-arm64",
            "android-notification-stop-process-death-gate",
            "android-vpn-permission-e2e-x64",
            "android-vpn-permission-e2e-arm64",
            "android-vpn-takeover-e2e-arm64",
            "android-live-yaml-smoke-x64",
        )
        matching = {
            "ANDROID_SERIAL": "emulator-5554",
            "ANDROID_DESTRUCTIVE_TEST_DEVICE": "emulator-5554",
        }
        mismatched = ("ANDROID_SERIAL=emulator-5554", "ANDROID_DESTRUCTIVE_TEST_DEVICE=emulator-5556")
        cases = (([], {}), ([], matching), (mismatched, {}))
        with tempfile.TemporaryDirectory() as temporary:
            root = Path(temporary)
            shutil.copyfile(MAKEFILE, root / "Makefile")
            scripts = root / "scripts"
            scripts.mkdir()
            (scripts / "env.sh").write_text("echo SDK_BOUNDARY >&2\nexit 91\n")
            env = {"PATH": "/usr/bin:/bin", "LC_ALL": "C"}
            for target in targets:
                for args, variables in cases:
                    with self.subTest(target=target, args=args, variables=variables):
                        done = subprocess.run(
                            ["/usr/bin/make", target, *args],
                            cwd=root, env=dict(env, **variables),
                            text=True, capture_output=True, timeout=5,
                        )
                        self.assertEqual(2, done.returncode, done.stdout + done.stderr)
                        self.assertIn("Pass matching ANDROID_SERIAL", done.stderr)
                        self.assertNotIn("SDK_BOUNDARY", done.stderr)
            for ignore in ("-i", "--ignore-errors"):
                with self.subTest(ignore=ignore):
                    done = subprocess.run(
                        ["/usr/bin/make", ignore, "android-connected-reset", *mismatched],
                        cwd=root, env=env, text=True, capture_output=True, timeout=5,
                    )
                    self.assertEqual(2, done.returncode, done.stdout + done.stderr)
                    self.assertIn("forbid Make ignore-errors mode", done.stderr)
                    self.assertNotIn("SDK_BOUNDARY", done.stderr)

    def test_make_authorized_reset_targets_only_the_named_serial(self):
        with tempfile.TemporaryDirectory() as temporary:
            root = Path(temporary)
            shutil.copyfile(MAKEFILE, root / "Makefile")
            scripts = root / "scripts"
            scripts.mkdir()
            (scripts / "env.sh").write_text('export PATH="$FAKE_TOOLS:/usr/bin:/bin"\n')
            adb = root / "adb"
            adb.write_text('#!/bin/bash\necho "$*" >> "$FAKE_ADB_CALLS"\n')
            adb.chmod(0o755)
            calls = root / "adb-calls"
            done = subprocess.run(
                ["/usr/bin/make", "android-connected-reset", "ANDROID_SERIAL=emulator-5554",
                 "ANDROID_DESTRUCTIVE_TEST_DEVICE=emulator-5554"],
                cwd=root, env={"PATH": "/usr/bin:/bin", "FAKE_TOOLS": str(root), "FAKE_ADB_CALLS": str(calls)},
                text=True, capture_output=True, timeout=5,
            )
            self.assertEqual(0, done.returncode, done.stdout + done.stderr)
            self.assertEqual(
                [
                    "-s emulator-5554 shell pm clear app.netpilot.android",
                    "-s emulator-5554 shell pm clear app.netpilot.android.test",
                ],
                calls.read_text().splitlines(),
            )


if __name__ == "__main__": unittest.main()
