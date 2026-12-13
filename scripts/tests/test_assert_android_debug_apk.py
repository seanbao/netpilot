from contextlib import redirect_stderr
import io
import os
from pathlib import Path
import shlex
import stat
import sys
import tempfile
import unittest
from unittest.mock import patch
from zipfile import ZipFile

from scripts.assert_android_debug_apk import (
    AndroidDebugApkVerificationError,
    main,
    verify_android_debug_apk,
)


class AndroidDebugApkContractTest(unittest.TestCase):
    def test_rejects_apk_replaced_during_signature_inspection(self) -> None:
        with tempfile.TemporaryDirectory() as directory:
            root = Path(directory)
            apk = self._write_apk(root / "app-debug.apk", "arm64-v8a")
            analyzer = self._write_analyzer(root, debuggable="true", expected_apk=apk)
            with patch(
                "scripts.assert_android_debug_apk.verify_apk_signature",
                side_effect=lambda *_: apk.write_bytes(b"concurrent build"),
            ), self.assertRaisesRegex(AndroidDebugApkVerificationError, "changed during verification"):
                verify_android_debug_apk(
                    apk, expected_abi="arm64-v8a", apkanalyzer=analyzer, apksigner=Path("fixture")
                )

    def test_accepts_only_debuggable_single_abi_arm64_with_all_native_libraries(self) -> None:
        with tempfile.TemporaryDirectory() as directory:
            root = Path(directory)
            apk = self._write_apk(root / "app-arm64-v8a-debug.apk", "arm64-v8a")
            analyzer = self._write_analyzer(root, debuggable="true", expected_apk=apk)
            signer = self._write_signer(root, expected_apk=apk)
            matching = root / "gradle-app-arm64-v8a-debug.apk"
            matching.write_bytes(apk.read_bytes())

            result = verify_android_debug_apk(
                apk,
                expected_abi="arm64-v8a",
                apkanalyzer=analyzer,
                apksigner=signer,
                matching_apk_path=matching,
            )

            self.assertEqual("arm64-v8a", result.abi)
            self.assertEqual("app.netpilot.android", result.application_id)
            self.assertEqual(24, result.min_sdk)
            self.assertTrue(result.signed)
            self.assertEqual(matching, result.matching_apk)
            self.assertEqual(apk.stat().st_size, result.apk_size_bytes)

    def test_accepts_only_debuggable_single_abi_x64_with_all_native_libraries(self) -> None:
        with tempfile.TemporaryDirectory() as directory:
            root = Path(directory)
            apk = self._write_apk(
                root / "app-debug.apk",
                "x86_64",
                machine=62,
            )
            analyzer = self._write_analyzer(root, debuggable="true", expected_apk=apk)
            signer = self._write_signer(root, expected_apk=apk)
            matching = root / "gradle-app-debug.apk"
            matching.write_bytes(apk.read_bytes())

            result = verify_android_debug_apk(
                apk,
                expected_abi="x86_64",
                apkanalyzer=analyzer,
                apksigner=signer,
                matching_apk_path=matching,
            )

            self.assertEqual("x86_64", result.abi)
            self.assertEqual("app.netpilot.android", result.application_id)
            self.assertEqual(24, result.min_sdk)
            self.assertTrue(result.signed)
            self.assertEqual(matching, result.matching_apk)
            self.assertEqual(apk.stat().st_size, result.apk_size_bytes)

    def test_rejects_large_unreferenced_zip_gaps_from_incremental_packaging(self) -> None:
        with tempfile.TemporaryDirectory() as directory:
            root = Path(directory)
            apk = self._write_apk(root / "app-arm64-v8a-debug.apk", "arm64-v8a")
            self._insert_unreferenced_gap_before_central_directory(
                apk,
                size_bytes=(1024 * 1024) + 1,
            )
            analyzer = self._write_analyzer(root, debuggable="true", expected_apk=apk)
            signer = self._write_signer(root, expected_apk=apk)

            with self.assertRaisesRegex(
                AndroidDebugApkVerificationError,
                "unreferenced ZIP bytes",
            ):
                verify_android_debug_apk(
                    apk,
                    expected_abi="arm64-v8a",
                    apkanalyzer=analyzer,
                    apksigner=signer,
                )

    def test_rejects_matching_path_that_aliases_the_primary_inode(self) -> None:
        with tempfile.TemporaryDirectory() as directory:
            root = Path(directory)
            apk = self._write_apk(root / "app-debug.apk", "x86_64", machine=62)
            analyzer = self._write_analyzer(root, debuggable="true", expected_apk=apk)
            signer = self._write_signer(root, expected_apk=apk)
            hardlink = root / "gradle-app-debug.apk"
            os.link(apk, hardlink)

            for matching in (apk, hardlink):
                with self.subTest(matching=matching):
                    with self.assertRaisesRegex(
                        AndroidDebugApkVerificationError,
                        "must be distinct files",
                    ):
                        verify_android_debug_apk(
                            apk,
                            expected_abi="x86_64",
                            apkanalyzer=analyzer,
                            apksigner=signer,
                            matching_apk_path=matching,
                        )

    def test_cli_requires_a_supported_expected_abi(self) -> None:
        cases = (
            ["assert_android_debug_apk.py", "--apk", "missing.apk"],
            [
                "assert_android_debug_apk.py",
                "--apk",
                "missing.apk",
                "--expected-abi",
                "mips",
            ],
        )
        for argv in cases:
            with self.subTest(argv=argv):
                with patch.object(sys, "argv", argv), redirect_stderr(io.StringIO()):
                    with self.assertRaises(SystemExit) as raised:
                        main()
                self.assertEqual(2, raised.exception.code)

    def test_rejects_release_wrong_abi_multi_abi_and_missing_native_library_artifacts(
        self,
    ) -> None:
        with tempfile.TemporaryDirectory() as directory:
            root = Path(directory)
            release = self._write_apk(root / "old-release.apk", "arm64-v8a")
            release_analyzer = self._write_analyzer(root, debuggable="false")
            signer = self._write_signer(root)
            with self.assertRaisesRegex(AndroidDebugApkVerificationError, "debuggable=true"):
                verify_android_debug_apk(
                    release,
                    expected_abi="arm64-v8a",
                    apkanalyzer=release_analyzer,
                    apksigner=signer,
                )

            debug_analyzer = self._write_analyzer(root, debuggable="true")
            x64 = self._write_apk(root / "old-x64.apk", "x86_64")
            with self.assertRaisesRegex(AndroidDebugApkVerificationError, "ABI mismatch"):
                verify_android_debug_apk(
                    x64,
                    expected_abi="arm64-v8a",
                    apkanalyzer=debug_analyzer,
                    apksigner=signer,
                )

            multi = self._write_apk(root / "multi.apk", "arm64-v8a", extra_abi="x86_64")
            with self.assertRaisesRegex(AndroidDebugApkVerificationError, "exactly one ABI"):
                verify_android_debug_apk(
                    multi,
                    expected_abi="arm64-v8a",
                    apkanalyzer=debug_analyzer,
                    apksigner=signer,
                )

            missing = root / "missing.apk"
            with ZipFile(missing, "w") as archive:
                archive.writestr("lib/arm64-v8a/libflutter.so", self._elf(machine=183))
            with self.assertRaisesRegex(AndroidDebugApkVerificationError, "missing required"):
                verify_android_debug_apk(
                    missing,
                    expected_abi="arm64-v8a",
                    apkanalyzer=debug_analyzer,
                    apksigner=signer,
                )

    def test_rejects_wrong_application_id_and_missing_artifact(self) -> None:
        with tempfile.TemporaryDirectory() as directory:
            root = Path(directory)
            analyzer = self._write_analyzer(
                root,
                debuggable="true",
                application_id="app.example.counterfeit",
            )
            signer = self._write_signer(root)
            apk = self._write_apk(root / "counterfeit.apk", "arm64-v8a")
            with self.assertRaisesRegex(AndroidDebugApkVerificationError, "application ID mismatch"):
                verify_android_debug_apk(
                    apk,
                    expected_abi="arm64-v8a",
                    apkanalyzer=analyzer,
                    apksigner=signer,
                )
            with self.assertRaisesRegex(AndroidDebugApkVerificationError, "does not exist"):
                verify_android_debug_apk(
                    root / "absent.apk",
                    expected_abi="arm64-v8a",
                    apkanalyzer=analyzer,
                    apksigner=signer,
                )

    def test_rejects_wrong_min_sdk_invalid_signature_non_aarch64_and_mismatched_install_apk(
        self,
    ) -> None:
        with tempfile.TemporaryDirectory() as directory:
            root = Path(directory)
            apk = self._write_apk(root / "app-arm64-v8a-debug.apk", "arm64-v8a")
            signer = self._write_signer(root)

            wrong_min_sdk = self._write_analyzer(root, debuggable="true", min_sdk="25")
            with self.assertRaisesRegex(AndroidDebugApkVerificationError, "min SDK mismatch"):
                verify_android_debug_apk(
                    apk,
                    expected_abi="arm64-v8a",
                    apkanalyzer=wrong_min_sdk,
                    apksigner=signer,
                )

            analyzer = self._write_analyzer(root, debuggable="true")
            invalid_signer = self._write_signer(root, valid=False)
            with self.assertRaisesRegex(AndroidDebugApkVerificationError, "signature verification"):
                verify_android_debug_apk(
                    apk,
                    expected_abi="arm64-v8a",
                    apkanalyzer=analyzer,
                    apksigner=invalid_signer,
                )

            wrong_elf = self._write_apk(
                root / "wrong-elf.apk",
                "arm64-v8a",
                machine=62,
            )
            with self.assertRaisesRegex(AndroidDebugApkVerificationError, "e_machine"):
                verify_android_debug_apk(
                    wrong_elf,
                    expected_abi="arm64-v8a",
                    apkanalyzer=analyzer,
                    apksigner=signer,
                )

            wrong_optional_elf = self._write_apk(
                root / "wrong-optional-elf.apk",
                "arm64-v8a",
            )
            with ZipFile(wrong_optional_elf, "a") as archive:
                archive.writestr(
                    "lib/arm64-v8a/liboptional.so",
                    self._elf(machine=62),
                )
            with self.assertRaisesRegex(AndroidDebugApkVerificationError, "e_machine.*liboptional.so"):
                verify_android_debug_apk(
                    wrong_optional_elf,
                    expected_abi="arm64-v8a",
                    apkanalyzer=analyzer,
                    apksigner=signer,
                )

            matching = root / "gradle-app-arm64-v8a-debug.apk"
            matching.write_bytes(apk.read_bytes() + b"different")
            with self.assertRaisesRegex(AndroidDebugApkVerificationError, "differ"):
                verify_android_debug_apk(
                    apk,
                    expected_abi="arm64-v8a",
                    apkanalyzer=analyzer,
                    apksigner=signer,
                    matching_apk_path=matching,
                )

    @staticmethod
    def _write_apk(
        path: Path,
        abi: str,
        *,
        extra_abi: str | None = None,
        machine: int = 183,
    ) -> Path:
        with ZipFile(path, "w") as archive:
            for library in ("libflutter.so", "libgojni.so"):
                archive.writestr(f"lib/{abi}/{library}", AndroidDebugApkContractTest._elf(machine))
            if extra_abi is not None:
                archive.writestr(
                    f"lib/{extra_abi}/libflutter.so",
                    AndroidDebugApkContractTest._elf(machine),
                )
        return path

    @staticmethod
    def _elf(machine: int) -> bytes:
        header = bytearray(64)
        header[:4] = b"\x7fELF"
        header[4] = 2
        header[5] = 1
        header[6] = 1
        header[16:18] = (3).to_bytes(2, byteorder="little")
        header[18:20] = machine.to_bytes(2, byteorder="little")
        header[20:24] = (1).to_bytes(4, byteorder="little")
        return bytes(header)

    @staticmethod
    def _insert_unreferenced_gap_before_central_directory(
        path: Path,
        *,
        size_bytes: int,
    ) -> None:
        data = bytearray(path.read_bytes())
        end_of_central_directory = data.rfind(b"PK\x05\x06")
        if end_of_central_directory < 0:
            raise AssertionError("fixture ZIP has no end-of-central-directory record")
        central_directory_offset = int.from_bytes(
            data[end_of_central_directory + 16 : end_of_central_directory + 20],
            byteorder="little",
        )
        data[central_directory_offset:central_directory_offset] = b"\0" * size_bytes
        moved_end_of_central_directory = end_of_central_directory + size_bytes
        data[
            moved_end_of_central_directory + 16 : moved_end_of_central_directory + 20
        ] = (central_directory_offset + size_bytes).to_bytes(
            4,
            byteorder="little",
        )
        path.write_bytes(data)

    @staticmethod
    def _write_analyzer(
        root: Path,
        *,
        debuggable: str,
        application_id: str = "app.netpilot.android",
        min_sdk: str = "24",
        expected_apk: Path | None = None,
    ) -> Path:
        analyzer = root / (
            f"apkanalyzer-{debuggable}-{application_id.replace('.', '-')}-{min_sdk}"
        )
        target_guard = ""
        if expected_apk is not None:
            target_guard = (
                f"expected_apk={shlex.quote(str(expected_apk))}\n"
                'if [[ "$3" != "$expected_apk" ]]; then\n'
                '  echo "unexpected APK: $3" >&2\n'
                "  exit 8\n"
                "fi\n"
            )
        analyzer.write_text(
            "#!/usr/bin/env bash\n"
            'if [[ "$#" -ne 3 || "$1" != "manifest" ]]; then\n'
            '  echo "unexpected apkanalyzer argv: $*" >&2\n'
            "  exit 8\n"
            "fi\n"
            + target_guard
            + "case \"$2\" in\n"
            + f"  debuggable) echo {debuggable} ;;\n"
            + f"  application-id) echo {application_id} ;;\n"
            + f"  min-sdk) echo {min_sdk} ;;\n"
            + "  *) exit 9 ;;\n"
            + "esac\n",
            encoding="utf-8",
        )
        analyzer.chmod(analyzer.stat().st_mode | stat.S_IXUSR)
        return analyzer

    @staticmethod
    def _write_signer(
        root: Path,
        *,
        valid: bool = True,
        expected_apk: Path | None = None,
    ) -> Path:
        signer = root / ("apksigner-valid" if valid else "apksigner-invalid")
        target_guard = ""
        if expected_apk is not None:
            target_guard = (
                f"expected_apk={shlex.quote(str(expected_apk))}\n"
                'if [[ "$4" != "$expected_apk" ]]; then\n'
                '  echo "unexpected APK: $4" >&2\n'
                "  exit 8\n"
                "fi\n"
            )
        signer.write_text(
            "#!/usr/bin/env bash\n"
            'if [[ "$#" -ne 4 || "$1" != "verify" || "$2" != "--verbose" || '
            '"$3" != "--print-certs" ]]; then\n'
            '  echo "unexpected apksigner argv: $*" >&2\n'
            "  exit 8\n"
            "fi\n"
            + target_guard
            + ("exit 0\n" if valid else "echo invalid signature >&2\nexit 1\n"),
            encoding="utf-8",
        )
        signer.chmod(signer.stat().st_mode | stat.S_IXUSR)
        return signer


if __name__ == "__main__":
    unittest.main()
