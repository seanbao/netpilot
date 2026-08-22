from contextlib import ExitStack
from pathlib import Path
import subprocess
import tempfile
import unittest
from unittest.mock import call, patch

from scripts import assert_android_release_upgrade as upgrade


CERTIFICATE = "a" * 64
SERIAL = "device-serial"


class AndroidReleaseUpgradeTest(unittest.TestCase):
    def setUp(self):
        stack = self.enterContext(ExitStack())
        root = Path(stack.enter_context(tempfile.TemporaryDirectory()))
        self.base = root / "base.apk"
        self.base.write_bytes(b"base APK bytes")
        self.candidate = root / "candidate.apk"
        self.candidate.write_bytes(b"candidate APK bytes")
        self.base_sha = upgrade.sha256_file(self.base)
        self.candidate_sha = upgrade.sha256_file(self.candidate)

        self.signer = stack.enter_context(patch.object(upgrade, "verify_apk_release_signer"))
        stack.enter_context(patch.object(upgrade, "find_apkanalyzer", return_value=Path("apkanalyzer")))
        self.manifest = stack.enter_context(patch.object(upgrade, "read_release_manifest_identity"))
        self.manifest.side_effect = [(upgrade.PACKAGE, "0.1.1", 8249), (upgrade.PACKAGE, "0.1.1", 8250)]
        self.device_check = stack.enter_context(patch.object(upgrade.subprocess, "run"))
        self.device_check.return_value = subprocess.CompletedProcess(
            [], 0, self.receipt(self.base_sha), ""
        )

    def receipt(self, digest):
        return f"android_installed_apk_contract=passed\nandroid_installed_apk_sha256={digest}\n"

    def verify(self):
        return upgrade.verify_release_upgrade(self.base, self.candidate, SERIAL, CERTIFICATE, "/sdk/adb")

    def test_accepts_increasing_same_signer_pair_with_exact_installed_base(self):
        evidence = self.verify()
        self.assertEqual(evidence["android_release_upgrade_preflight"], "passed")
        self.assertEqual(evidence["android_release_upgrade_candidate_version_code"], "8250")
        self.assertEqual(evidence["android_release_upgrade_candidate_sha256"], self.candidate_sha)
        self.assertEqual(self.signer.call_args_list, [call(self.base, CERTIFICATE), call(self.candidate, CERTIFICATE)])
        self.device_check.assert_called_once()
        self.assertEqual(
            self.device_check.call_args.args[0],
            [str(upgrade.INSTALLED_APK_CHECK), "--serial", SERIAL, "--apk", str(self.base), "--package", upgrade.PACKAGE],
        )
        self.assertEqual(self.device_check.call_args.kwargs["env"]["ADB_BIN"], "/sdk/adb")

    def test_rejects_bad_serial_or_pin_without_contacting_device(self):
        for serial, pin in (("", CERTIFICATE), ("bad\nserial", CERTIFICATE), (SERIAL, "wrong")):
            with self.subTest(serial=serial, pin=pin), self.assertRaises(upgrade.AndroidReleaseVerificationError):
                upgrade.verify_release_upgrade(self.base, self.candidate, serial, pin)
        self.device_check.assert_not_called()

    def test_rejects_signature_mismatch_without_contacting_device(self):
        self.signer.side_effect = [None, upgrade.AndroidReleaseVerificationError("release certificate SHA-256 mismatch")]
        with self.assertRaisesRegex(upgrade.AndroidReleaseVerificationError, "certificate SHA-256 mismatch"):
            self.verify()
        self.device_check.assert_not_called()

    def test_rejects_unchanged_or_decreasing_version_and_wrong_package(self):
        for package, code, message in (
            (upgrade.PACKAGE, 8249, "versionCode must increase"),
            (upgrade.PACKAGE, 8248, "versionCode must increase"),
            ("app.netpilot.android.test", 8250, "application ID"),
        ):
            with self.subTest(package=package, code=code):
                self.manifest.side_effect = [(upgrade.PACKAGE, "0.1.1", 8249), (package, "0.1.1", code)]
                with self.assertRaisesRegex(upgrade.AndroidReleaseVerificationError, message):
                    self.verify()
        self.device_check.assert_not_called()

    def test_rejects_missing_or_mismatched_installed_base(self):
        for result in (
            subprocess.CompletedProcess([], 1, "", "not an installed package"),
            subprocess.CompletedProcess([], 0, self.receipt(self.candidate_sha), ""),
        ):
            with self.subTest(returncode=result.returncode):
                self.manifest.side_effect = [(upgrade.PACKAGE, "0.1.1", 8249), (upgrade.PACKAGE, "0.1.1", 8250)]
                self.device_check.return_value = result
                with self.assertRaisesRegex(upgrade.AndroidReleaseVerificationError, "installed"):
                    self.verify()

    def test_rejects_candidate_bytes_changing_after_signature_inspection(self):
        def replace_candidate(*args, **kwargs):
            self.candidate.write_bytes(b"different contents")
            return self.device_check.return_value

        self.device_check.side_effect = replace_candidate
        with self.assertRaisesRegex(upgrade.AndroidReleaseVerificationError, "changed during upgrade preflight"):
            self.verify()
