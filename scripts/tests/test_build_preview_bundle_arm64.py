import os
from pathlib import Path
import subprocess
import tempfile
import unittest
from unittest import mock

from scripts import build_preview_bundle_arm64 as builder


class HostPreviewBuildTest(unittest.TestCase):
    def setUp(self):
        temporary = tempfile.TemporaryDirectory()
        self.addCleanup(temporary.cleanup)
        base = Path(temporary.name)
        self.root = base / "repository"
        self.out = base / "bundle with spaces"
        directory_inputs = {
            "cmd", "contracts", "fixtures", "internal", "mobile", "third_party/mihomo", "scripts",
            "ui/flutter/assets", "ui/flutter/lib", "ui/flutter/android/app/src", "ui/flutter/android/gradle",
            "docs", ".github", "ui/flutter/test",
        }
        for name in (*builder.preview.evidence.SOURCE_INPUTS, *builder.preview.EXTRA_SOURCE):
            target = self.root / name
            if name in directory_inputs:
                target /= "source.txt"
            self.write(target)
        self.write(self.root / ".private/fixture.yaml")
        self.write(self.root / "ui/flutter/build/app/outputs/flutter-apk/stale.apk")
        self.commands = []
        self.fail_build = False
        self.change_source = False
        self.omit_test_apk = False
        self.tools = self.start_patch(builder.subprocess, "run", side_effect=self.run_tool)
        self.verify = self.start_patch(builder.preview, "verify_android_debug_apk")
        self.package = self.start_patch(builder.preview, "package", side_effect=self.check_package)

    def start_patch(self, target, name, **kwargs):
        patch = mock.patch.object(target, name, **kwargs)
        self.addCleanup(patch.stop)
        return patch.start()

    @staticmethod
    def write(path):
        path.parent.mkdir(parents=True, exist_ok=True)
        path.write_text("fixture\n", encoding="utf-8")

    def run_tool(self, command, *, cwd, env, check):
        self.assertTrue(check)
        self.assertNotIn("NETPILOT_PRIVATE_YAML", env)
        self.assertNotIn("MAKEFLAGS", env)
        self.assertEqual(env["GOWORK"], "off")
        self.assertEqual(env["NETPILOT_ANDROID_AAR_ABI"], "arm64-v8a")
        self.assertEqual(env["NETPILOT_ANDROID_AAR_VARIANT"], "standard")
        self.assertFalse(cwd.is_relative_to(self.root))
        self.commands.append(command)
        if "--config-only" in command:
            self.write(cwd.parents[1] / builder.PLUGIN_REGISTRANT)
            if self.change_source:
                (cwd / "pubspec.lock").write_text("changed dependency bytes\n")
        elif command[:1] == ["make"]:
            self.assertFalse((cwd / ".private").exists())
            self.assertFalse((cwd / "ui/flutter/build").exists())
            self.write(cwd / "ui/flutter/android/app/libs/netpilot-standard-arm64-v8a.aar")
        elif ":app:assembleDebug" in command:
            self.assertIn(":app:assembleDebugAndroidTest", command)
            if self.fail_build:
                raise subprocess.CalledProcessError(1, command)
            outputs = cwd.parent / "build/app/outputs"
            self.write(outputs / "flutter-apk/app-arm64-v8a-debug.apk")
            self.write(outputs / "apk/debug/app-arm64-v8a-debug.apk")
            if not self.omit_test_apk:
                self.write(outputs / "apk/androidTest/debug/app-debug-androidTest.apk")
        elif ":app:exportDebugRuntimeInventory" in command:
            self.write(cwd.parent / "build/app/outputs/netpilot/debug-runtime-inventory.json")

    def check_package(self, root, evidence, inventory, depfile, out):
        self.assertEqual(out, self.out)
        self.assertIsNone(depfile)
        self.assertTrue(inventory.is_file())
        self.assertTrue((root / builder.PLUGIN_REGISTRANT).is_file())
        receipt = builder.preview.evidence.read_evidence(evidence)
        self.assertEqual(receipt["source_sha256"], builder.preview.evidence.canonical_source_identity(root).sha256)
        self.assertEqual(receipt["aar_abi"], "arm64-v8a")
        self.assertEqual(receipt["target_platform"], "android-arm64")
        self.assertEqual(receipt["split_per_abi"], "1")
        self.assertTrue(receipt["test_apk_path"].endswith("/app-debug-androidTest.apk"))
        return {"full_source": {"sha256": "test"}}

    def test_assembles_one_app_and_test_candidate_in_the_frozen_source(self):
        with mock.patch.dict(os.environ, {"NETPILOT_PRIVATE_YAML": "/private/test.yaml", "MAKEFLAGS": "--dry-run"}):
            self.assertEqual(builder.build_preview(self.root, self.out)["full_source"]["sha256"], "test")
        self.assertEqual(["flutter", "pub", "get", "--enforce-lockfile"], self.commands[0])
        self.assertEqual(self.commands[2], ["make", "android-aar-arm64"])
        self.assertTrue(all("-Ptarget-platform=android-arm64" in command and "-Psplit-per-abi=true" in command
                            for command in self.commands[3:]))
        self.assertTrue(all("install" not in argument for command in self.commands for argument in command))
        self.verify.assert_called_once()
        self.package.assert_called_once()
        self.assertFalse((self.root / builder.PLUGIN_REGISTRANT).exists())

    def test_failed_assembly_leaves_no_bundle(self):
        self.fail_build = True
        with self.assertRaises(subprocess.CalledProcessError):
            builder.build_preview(self.root, self.out)
        self.verify.assert_not_called()
        self.package.assert_not_called()
        self.assertFalse(self.out.exists())

    def test_missing_test_apk_does_not_package(self):
        self.omit_test_apk = True
        with self.assertRaisesRegex(builder.preview.evidence.BuildEvidenceError, "androidTest APK"):
            builder.build_preview(self.root, self.out)
        self.package.assert_not_called()
        self.assertFalse(self.out.exists())

    def test_fails_closed_on_pubspec_change_or_invalid_output(self):
        with self.assertRaisesRegex(builder.preview.PackageError, "new_absolute_output_outside_repository_required"):
            builder.build_preview(self.root, self.root / "bundle")
        self.tools.assert_not_called()
        self.change_source = True
        with self.assertRaisesRegex(builder.preview.PackageError, "source_changed_during_flutter_configuration"):
            builder.build_preview(self.root, self.out)
        self.assertNotIn(["make", "android-aar-arm64"], self.commands)
        self.package.assert_not_called()


if __name__ == "__main__":
    unittest.main()
