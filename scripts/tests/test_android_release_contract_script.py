import os
from pathlib import Path
import shutil
import subprocess
import tempfile
import unittest


class AndroidReleaseContractScriptTest(unittest.TestCase):
    def setUp(self) -> None:
        temporary = tempfile.TemporaryDirectory()
        self.addCleanup(temporary.cleanup)
        self.root = Path(temporary.name)
        self.script = self.root / "scripts" / "android-release-contract-test.sh"
        self.script.parent.mkdir()
        shutil.copyfile(Path(__file__).resolve().parents[1] / self.script.name, self.script)
        self.script.with_name("env.sh").touch()
        self.output = self.root / "result"
        self.apks = self.root / "ui/flutter/build/app/outputs/flutter-apk"
        self.apks.mkdir(parents=True)

    def run_contract(self, abi: str) -> subprocess.CompletedProcess:
        return subprocess.run(
            ["bash", str(self.script)], cwd=self.root, capture_output=True, text=True, timeout=15,
            env={
                "PATH": str(self.script.parent) + os.pathsep + os.environ["PATH"],
                "OUT_DIR": str(self.output),
                "ANDROID_RELEASE_CONTRACT_ABI": abi,
            },
        )

    def test_preflight_failure_preserves_both_original_artifacts(self) -> None:
        self.output.touch()  # Force mkdir failure before the APK backup starts.
        for abi, name in (
            ("x86_64", "app-release.apk"),
            ("arm64-v8a", "app-arm64-v8a-release.apk"),
        ):
            with self.subTest(abi=abi):
                apk = self.apks / name
                checksum = self.apks / (name + ".sha1")
                apk.write_bytes(b"original")
                checksum.write_bytes(b"original hash")
                result = self.run_contract(abi)
                self.assertNotEqual(0, result.returncode)
                self.assertIn(str(self.output), result.stderr)
                self.assertEqual(b"original", apk.read_bytes())
                self.assertEqual(b"original hash", checksum.read_bytes())

    def test_replaced_output_is_not_published_and_originals_are_restored(self) -> None:
        apk = self.apks / "app-release.apk"
        checksum = self.apks / "app-release.apk.sha1"
        apk.write_bytes(b"original")
        checksum.write_bytes(b"original hash")
        aar = self.root / "ui/flutter/android/app/libs/netpilot-standard-x86_64.aar"
        aar.parent.mkdir(parents=True)
        aar.write_bytes(b"fixture")
        self.script.with_name("assert_android_aar_contract.py").touch()
        for name, body in (
            ("keytool", 'while [ "$#" -gt 1 ]; do\n'
             '    case "$1" in -keystore|-file) touch "$2" ;; esac\n'
             '    shift\ndone\n'),
            ("flutter", 'echo built > build/app/outputs/flutter-apk/app-release.apk\n'
             'echo hash > build/app/outputs/flutter-apk/app-release.apk.sha1\n'),
        ):
            stub = self.script.with_name(name)
            stub.write_text("#!/bin/sh\nset -eu\n" + body)
            stub.chmod(0o700)
        self.script.with_name("assert_android_release.py").write_text(
            "import hashlib, pathlib, sys\n"
            "apk = pathlib.Path(sys.argv[sys.argv.index('--apk') + 1])\n"
            "print('android_release_apk_sha256=' + hashlib.sha256(apk.read_bytes()).hexdigest())\n"
        )
        self.script.with_name("verify_apk_elf_alignment.py").write_text(
            "import pathlib, sys\npathlib.Path(sys.argv[1]).write_bytes(b'replaced')\n"
        )

        result = self.run_contract("x86_64")
        self.assertNotEqual(0, result.returncode)
        self.assertIn("changed after release verification", result.stderr)
        self.assertFalse((self.output / "app-x64-ephemeral-release.apk").exists())
        self.assertFalse((self.output / "summary.txt").exists())
        self.assertEqual(b"original", apk.read_bytes())
        self.assertEqual(b"original hash", checksum.read_bytes())


if __name__ == "__main__":
    unittest.main()
