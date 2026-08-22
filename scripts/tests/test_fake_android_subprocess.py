from pathlib import Path
import tempfile
import unittest

from fake_android_subprocess import (
    ACTIVE,
    SCRIPT_TEST_CHILD,
    fake_android_subprocess_environment,
    sanitize_fake_android_subprocess_environment,
)


class FakeAndroidSubprocessEnvironmentTest(unittest.TestCase):
    def active_environment(self, root: Path) -> dict[str, str]:
        gradle_home = root / "gradle-user-home"
        temporary = gradle_home / "tmp"
        temporary.mkdir(parents=True)
        return {
            ACTIVE: "1",
            "NETPILOT_VERIFY_LOCAL_NO_DEVICE_GRADLE_HOME": str(gradle_home),
            "TMPDIR": str(temporary),
            "ADB": str(root / "blocked-bin/adb"),
            "ADB_BIN": str(root / "blocked-bin/adb"),
            "ADB_SERVER_SOCKET": (
                "localfilesystem:/dev/null/netpilot-verify-local-adb-server"
            ),
            "ANDROID_ADB_SERVER_PORT": "0",
            "PATH": f"{root}/blocked-bin:{root}/tool-bin:/usr/bin:/bin",
        }

    def write_fake(self, path: Path) -> None:
        path.parent.mkdir(parents=True, exist_ok=True)
        path.write_text("#!/usr/bin/env bash\nexit 0\n", encoding="utf-8")
        path.chmod(0o755)

    def test_active_gate_allows_only_private_generated_fake(self) -> None:
        with tempfile.TemporaryDirectory() as directory:
            root = Path(directory).resolve()
            inherited = self.active_environment(root)
            sdk = root / "gradle-user-home/tmp/android-sdk"
            adb = sdk / "platform-tools/adb"
            self.write_fake(adb)

            environment = fake_android_subprocess_environment(
                {
                    "ANDROID_HOME": str(sdk),
                    "ANDROID_SDK_ROOT": str(sdk),
                    "ADB_BIN": str(adb),
                },
                inherited_environment=inherited,
            )

            self.assertNotIn(ACTIVE, environment)
            self.assertEqual("1", environment[SCRIPT_TEST_CHILD])
            self.assertEqual(str(adb), environment["ADB_BIN"])
            self.assertNotIn("ADB", environment)
            self.assertEqual(
                inherited["ADB_SERVER_SOCKET"],
                environment["ADB_SERVER_SOCKET"],
            )
            self.assertEqual("0", environment["ANDROID_ADB_SERVER_PORT"])

    def test_active_gate_rejects_executable_outside_private_tmpdir(self) -> None:
        with tempfile.TemporaryDirectory() as directory:
            root = Path(directory).resolve()
            inherited = self.active_environment(root)
            adb = root / "outside-private-tmp/adb"
            self.write_fake(adb)

            with self.assertRaisesRegex(ValueError, "no-device test TMPDIR"):
                fake_android_subprocess_environment(
                    {"ADB_BIN": str(adb)},
                    inherited_environment=inherited,
                )

    def test_active_gate_rejects_native_binary_as_a_fake(self) -> None:
        with tempfile.TemporaryDirectory() as directory:
            root = Path(directory).resolve()
            inherited = self.active_environment(root)
            adb = root / "gradle-user-home/tmp/adb"
            adb.write_bytes(b"\x7fELFfake")
            adb.chmod(0o755)

            with self.assertRaisesRegex(ValueError, "generated script"):
                fake_android_subprocess_environment(
                    {"ADB_BIN": str(adb)},
                    inherited_environment=inherited,
                )

    def test_inactive_environment_does_not_apply_gate_only_restrictions(self) -> None:
        environment = fake_android_subprocess_environment(
            {"ADB_BIN": "/outside/unit-test/fake"},
            inherited_environment={"PATH": "/usr/bin:/bin"},
        )

        self.assertEqual("/outside/unit-test/fake", environment["ADB_BIN"])
        self.assertNotIn(SCRIPT_TEST_CHILD, environment)

    def test_preassembled_environment_is_validated_before_marker_removal(self) -> None:
        with tempfile.TemporaryDirectory() as directory:
            root = Path(directory).resolve()
            inherited = self.active_environment(root)
            adb = root / "gradle-user-home/tmp/adb"
            self.write_fake(adb)
            candidate = dict(inherited)
            candidate["ADB_BIN"] = str(adb)

            environment = sanitize_fake_android_subprocess_environment(
                candidate,
                inherited_environment=inherited,
            )

            self.assertNotIn(ACTIVE, environment)
            self.assertEqual(str(adb), environment["ADB_BIN"])
            self.assertNotIn("ADB", environment)


if __name__ == "__main__":
    unittest.main()
