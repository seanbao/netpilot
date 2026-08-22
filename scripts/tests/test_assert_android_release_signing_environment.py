import os
from pathlib import Path
import subprocess
import tempfile
import unittest


ROOT = Path(__file__).resolve().parents[2]
SCRIPT = ROOT / "scripts" / "assert_android_release_signing_environment.py"


class AndroidReleaseSigningEnvironmentTest(unittest.TestCase):
    def test_reports_every_missing_input_without_echoing_secret_values(self) -> None:
        environment = {
            key: value
            for key, value in os.environ.items()
            if not key.startswith("NETPILOT_ANDROID_")
        }
        result = subprocess.run(
            ["python3", str(SCRIPT)],
            cwd=ROOT,
            env=environment,
            capture_output=True,
            text=True,
            check=False,
        )

        self.assertEqual(2, result.returncode)
        for name in (
            "NETPILOT_ANDROID_KEYSTORE",
            "NETPILOT_ANDROID_STORE_PASSWORD",
            "NETPILOT_ANDROID_KEY_ALIAS",
            "NETPILOT_ANDROID_KEY_PASSWORD",
            "NETPILOT_ANDROID_CERT_SHA256",
        ):
            self.assertIn(name, result.stderr)
        self.assertEqual("", result.stdout)

    def test_accepts_private_regular_keystore_and_well_formed_pin(self) -> None:
        with tempfile.TemporaryDirectory() as directory:
            keystore = Path(directory) / "release.jks"
            keystore.write_bytes(b"contract-shape-only")
            keystore.chmod(0o600)
            result = self._run(keystore)

            self.assertEqual(0, result.returncode, result.stdout + result.stderr)
            self.assertIn("android_release_signing_environment=passed", result.stdout)
            self.assertNotIn("store-secret", result.stdout + result.stderr)
            self.assertNotIn("key-secret", result.stdout + result.stderr)

    def test_rejects_symlink_insecure_mode_and_malformed_pin(self) -> None:
        with tempfile.TemporaryDirectory() as directory:
            root = Path(directory)
            keystore = root / "release.jks"
            keystore.write_bytes(b"contract-shape-only")
            keystore.chmod(0o644)
            insecure = self._run(keystore)
            self.assertEqual(2, insecure.returncode)
            self.assertIn("group or other", insecure.stderr)

            keystore.chmod(0o600)
            link = root / "release-link.jks"
            link.symlink_to(keystore)
            symlink = self._run(link)
            self.assertEqual(2, symlink.returncode)
            self.assertIn("symbolic link", symlink.stderr)

            malformed = self._run(keystore, certificate="not-a-sha256")
            self.assertEqual(2, malformed.returncode)
            self.assertIn("64 hexadecimal", malformed.stderr)

    @staticmethod
    def _run(
        keystore: Path,
        *,
        certificate: str = "ab:" * 31 + "ab",
    ) -> subprocess.CompletedProcess[str]:
        return subprocess.run(
            ["python3", str(SCRIPT)],
            cwd=ROOT,
            env={
                **os.environ,
                "NETPILOT_ANDROID_KEYSTORE": str(keystore),
                "NETPILOT_ANDROID_STORE_PASSWORD": "store-secret",
                "NETPILOT_ANDROID_KEY_ALIAS": "release",
                "NETPILOT_ANDROID_KEY_PASSWORD": "key-secret",
                "NETPILOT_ANDROID_CERT_SHA256": certificate,
                "NETPILOT_ANDROID_KEYSTORE_TYPE": "JKS",
            },
            capture_output=True,
            text=True,
            check=False,
        )


if __name__ == "__main__":
    unittest.main()
