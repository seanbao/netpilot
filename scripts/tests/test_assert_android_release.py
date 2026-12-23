import hashlib
from pathlib import Path
import shlex
import stat
import tempfile
import unittest
from unittest.mock import patch
from zipfile import ZIP_DEFLATED, ZIP_STORED, ZipFile

from scripts.assert_android_release import (
    AndroidReleaseVerificationError,
    assert_control_v1_protobuf_fields,
    check_arm64_upgrade_version,
    expected_flutter_version,
    flutter_split_version_code,
    normalize_sha256,
    parse_apksigner_output,
    verify_android_release,
    verify_native_libraries,
    verify_not_debuggable,
)


CERTIFICATE_SHA256 = "0123456789abcdef" * 4
VERSION_NAME, VERSION_CODE = expected_flutter_version(
    Path(__file__).resolve().parents[2] / "ui/flutter/pubspec.yaml"
)
ABI_MACHINE = {
    "armeabi-v7a": (1, 40),
    "arm64-v8a": (2, 183),
    "x86_64": (2, 62),
}


def elf_for_abi(
    abi: str,
    *,
    machine: int | None = None,
    elf_type: int = 3,
) -> bytes:
    elf_class, expected_machine = ABI_MACHINE[abi]
    header = bytearray(52 if elf_class == 1 else 64)
    header[:4] = b"\x7fELF"
    header[4] = elf_class
    header[5] = 1
    header[6] = 1
    header[16:18] = elf_type.to_bytes(2, byteorder="little")
    header[18:20] = (expected_machine if machine is None else machine).to_bytes(
        2,
        byteorder="little",
    )
    header[20:24] = (1).to_bytes(4, byteorder="little")
    return bytes(header)


def apksigner_output(
    *,
    digest: str = CERTIFICATE_SHA256,
    dn: str = "CN=NetPilot Release, O=NetPilot",
    scheme: str = "Verified using v2 scheme (APK Signature Scheme v2): true",
    extra_signer: bool = False,
) -> str:
    output = f"""Verifies
Verified using v1 scheme (JAR signing): false
{scheme}
Verified using v3 scheme (APK Signature Scheme v3): false
Signer #1 certificate DN: {dn}
Signer #1 certificate SHA-256 digest: {digest}
"""
    if extra_signer:
        output += f"""Signer #2 certificate DN: CN=Unexpected
Signer #2 certificate SHA-256 digest: {digest}
"""
    return output


def dexdump_class(
    descriptor: str,
    instance_fields: tuple[str, ...],
    static_fields: tuple[str, ...] = (),
) -> str:
    return (
        f"  Class descriptor  : '{descriptor}'\n"
        "  Static fields     -\n"
        + "".join(f"      name          : '{field}'\n" for field in static_fields)
        + "  Instance fields   -\n"
        + "".join(f"      name          : '{field}'\n" for field in instance_fields)
        + "  Direct methods    -\n"
    )


class AndroidReleaseContractTest(unittest.TestCase):
    def test_accepts_single_expected_non_debug_signer(self) -> None:
        digest, dn = parse_apksigner_output(
            apksigner_output(digest=":".join(CERTIFICATE_SHA256[index : index + 2] for index in range(0, 64, 2))),
            CERTIFICATE_SHA256.upper(),
        )
        self.assertEqual(CERTIFICATE_SHA256, digest)
        self.assertEqual("CN=NetPilot Release, O=NetPilot", dn)

    def test_rejects_mismatch_debug_multiple_and_legacy_only_signers(self) -> None:
        cases = (
            (apksigner_output(digest="f" * 64), "mismatch"),
            (apksigner_output(dn="CN=Android Debug, O=Android"), "debug certificate"),
            (apksigner_output(extra_signer=True), "exactly one"),
            (apksigner_output(scheme="Verified using v2 scheme (APK Signature Scheme v2): false"), "v2 or newer"),
        )
        for output, message in cases:
            with self.subTest(message=message), self.assertRaisesRegex(
                AndroidReleaseVerificationError, message
            ):
                parse_apksigner_output(output, CERTIFICATE_SHA256)

    def test_rejects_invalid_expected_digest(self) -> None:
        for value in ("", "abc", "z" * 64, "0" * 65, "0x" + "0" * 64, "0-" * 32):
            with self.subTest(value=value), self.assertRaises(
                AndroidReleaseVerificationError
            ):
                normalize_sha256(value)

    def test_arm64_upgrade_uses_app_version_and_rejects_equal_or_lower_codes(self) -> None:
        with tempfile.TemporaryDirectory() as root:
            spec = Path(root) / "pubspec.yaml"
            spec.write_text("version: 0.1.3-rc.41+6364\n", encoding="utf-8")
            for previous in (8323, 8363):
                self.assertEqual(("0.1.3-rc.41", 8364), check_arm64_upgrade_version(spec, previous))
            for previous in (0, 8364, 8365, 2_100_000_001):
                with self.assertRaises(AndroidReleaseVerificationError):
                    check_arm64_upgrade_version(spec, previous)
            spec.write_text("version: 0.1.3+2100000000\n", encoding="utf-8")
            with self.assertRaises(AndroidReleaseVerificationError):
                check_arm64_upgrade_version(spec, 8363)

    def test_standard_and_full_arm64_builds_use_the_same_source_and_floor(self) -> None:
        make = (Path(__file__).resolve().parents[2] / "Makefile").read_text(encoding="utf-8")
        for target in ("release-apk-arm64", "release-apk-full", "verify-release-apk"):
            rule = make.split("\n" + target + ":", 1)[1].split("\n\n", 1)[0]
            self.assertNotIn("--build-number", rule)
            self.assertNotIn("--expected-build-number", rule)
            if target != "verify-release-apk":
                self.assertIn("check-release-version", rule.splitlines()[0])
                self.assertIn("--split-per-abi --target-platform android-arm64", rule)

    def test_flutter_split_version_code_matches_abi_override_contract(self) -> None:
        self.assertEqual(1001, flutter_split_version_code(1, "armeabi-v7a"))
        self.assertEqual(2001, flutter_split_version_code(1, "arm64-v8a"))
        self.assertEqual(4042, flutter_split_version_code(42, "x86_64"))
        with self.assertRaisesRegex(AndroidReleaseVerificationError, "does not support"):
            flutter_split_version_code(1, "x86")

    def test_arm64_download_requires_compression_and_explicit_split_version(self) -> None:
        with tempfile.TemporaryDirectory() as directory:
            apk = Path(directory) / "candidate.apk"
            for compression in (ZIP_STORED, ZIP_DEFLATED):
                with ZipFile(apk, "w", compression=compression) as archive:
                    for library in ("libapp.so", "libflutter.so", "libgojni.so"):
                        archive.writestr(f"lib/arm64-v8a/{library}", elf_for_abi("arm64-v8a"))
                self.assertEqual("arm64-v8a", verify_native_libraries(apk, "arm64-v8a"))
                if compression == ZIP_STORED:
                    with self.assertRaisesRegex(AndroidReleaseVerificationError, "compressed native"):
                        verify_native_libraries(apk, "arm64-v8a", require_compressed=True)

            with patch(
                "scripts.assert_android_release.verify_apk_release_signer",
                return_value=(CERTIFICATE_SHA256, "CN=NetPilot Release"),
            ), patch(
                "scripts.assert_android_release.read_release_manifest_identity",
                return_value=("app.netpilot.android", VERSION_NAME, 8010),
            ), patch("scripts.assert_android_release.verify_not_debuggable"):
                def verify(build_number: int) -> None:
                    verify_android_release(
                        apk, CERTIFICATE_SHA256, apkanalyzer=Path("unused"),
                        expected_abi="arm64-v8a", flutter_split_per_abi=True,
                        expected_version_code=build_number, require_compressed_native=True,
                    )

                verify(6010)
                with self.assertRaisesRegex(AndroidReleaseVerificationError, "version mismatch"):
                    verify(6009)

    def test_accepts_protobuf_fields_with_obfuscated_class_names(self) -> None:
        common = ("protocolVersion_", "schemaFingerprint_", "requestId_")
        output = dexdump_class("Lc1/sa;", common + ("requestCase_", "request_"))
        output += dexdump_class("Lc1/ua;", common + ("responseCase_", "response_"))
        assert_control_v1_protobuf_fields(output)

    def test_rejects_renamed_or_misplaced_protobuf_fields(self) -> None:
        common = ("protocolVersion_", "schemaFingerprint_", "requestId_")
        response = dexdump_class("Lc1/ua;", common + ("responseCase_", "response_"))
        cases = {
            "renamed": dexdump_class("Lc1/sa;", ("e", "f", "g", "h", "i", "j")),
            "static": dexdump_class("Lc1/sa;", common + ("requestCase_",), ("request_",)),
            "different class": (
                dexdump_class("Lc1/sa;", common + ("requestCase_",))
                + dexdump_class("Lc1/ta;", ("request_",))
            ),
        }
        for scenario, request in cases.items():
            with self.subTest(scenario=scenario), self.assertRaisesRegex(
                AndroidReleaseVerificationError, "Protobuf Lite fields for RequestEnvelope$"
            ):
                assert_control_v1_protobuf_fields(request + response)

    def test_verifies_apk_with_external_tool_and_reports_artifact_hash(self) -> None:
        with tempfile.TemporaryDirectory() as directory:
            root = Path(directory)
            apk = root / "app-release.apk"
            with ZipFile(apk, "w") as archive:
                for library in ("libapp.so", "libflutter.so", "libgojni.so"):
                    archive.writestr(f"lib/x86_64/{library}", elf_for_abi("x86_64"))
            apksigner = root / "apksigner"
            apksigner.write_text(
                "#!/usr/bin/env bash\n" +
                "test \"$1\" = verify\n" +
                "cat <<'EOF'\n" +
                apksigner_output() +
                "EOF\n",
                encoding="utf-8",
            )
            apksigner.chmod(apksigner.stat().st_mode | stat.S_IXUSR)
            apkanalyzer = root / "apkanalyzer"
            apkanalyzer.write_text(
                "#!/usr/bin/env bash\n"
                "case \"$2\" in\n"
                "  debuggable) echo false ;;\n"
                "  application-id) echo app.netpilot.android ;;\n"
                f"  version-name) echo {shlex.quote(VERSION_NAME)} ;;\n"
                f"  version-code) echo {VERSION_CODE} ;;\n"
                "  *) exit 9 ;;\n"
                "esac\n",
                encoding="utf-8",
            )
            apkanalyzer.chmod(apkanalyzer.stat().st_mode | stat.S_IXUSR)

            result = verify_android_release(
                apk,
                CERTIFICATE_SHA256,
                apksigner,
                apkanalyzer,
                expected_abi="x86_64",
            )

            self.assertEqual(CERTIFICATE_SHA256, result.certificate_sha256)
            self.assertEqual(hashlib.sha256(apk.read_bytes()).hexdigest(), result.apk_sha256)
            self.assertEqual(apk.stat().st_size, result.apk_size_bytes)
            self.assertFalse(result.debuggable)
            self.assertEqual("app.netpilot.android", result.application_id)
            self.assertEqual(VERSION_NAME, result.version_name)
            self.assertEqual(VERSION_CODE, result.version_code)
            self.assertEqual("x86_64", result.abi)

    def test_rejects_apk_replaced_during_manifest_inspection(self) -> None:
        with tempfile.TemporaryDirectory() as directory:
            apk = Path(directory) / "app-release.apk"
            with ZipFile(apk, "w") as archive:
                for library in ("libapp.so", "libflutter.so", "libgojni.so"):
                    archive.writestr(f"lib/x86_64/{library}", elf_for_abi("x86_64"))

            def inspect_manifest(*args):
                apk.write_bytes(b"concurrent build")
                return "app.netpilot.android", VERSION_NAME, VERSION_CODE

            with patch(
                "scripts.assert_android_release.verify_apk_release_signer",
                return_value=(CERTIFICATE_SHA256, "CN=NetPilot Release"),
            ), patch(
                "scripts.assert_android_release.verify_manifest_contract", side_effect=inspect_manifest
            ), self.assertRaisesRegex(AndroidReleaseVerificationError, "changed during verification"):
                verify_android_release(apk, CERTIFICATE_SHA256, apkanalyzer=Path("fixture"))

    def test_rejects_debuggable_or_uninspectable_apk(self) -> None:
        with tempfile.TemporaryDirectory() as directory:
            root = Path(directory)
            apk = root / "app-release.apk"
            apk.write_bytes(b"fixture")
            apkanalyzer = root / "apkanalyzer"
            apkanalyzer.write_text("#!/usr/bin/env bash\necho true\n", encoding="utf-8")
            apkanalyzer.chmod(apkanalyzer.stat().st_mode | stat.S_IXUSR)

            with self.assertRaisesRegex(AndroidReleaseVerificationError, "must not be debuggable"):
                verify_not_debuggable(apk, apkanalyzer)

            apkanalyzer.write_text("#!/usr/bin/env bash\necho broken >&2\nexit 4\n", encoding="utf-8")
            with self.assertRaisesRegex(AndroidReleaseVerificationError, "exit code 4"):
                verify_not_debuggable(apk, apkanalyzer)

    def test_rejects_missing_or_wrong_native_abi_contract(self) -> None:
        with tempfile.TemporaryDirectory() as directory:
            root = Path(directory)
            missing = root / "missing.apk"
            with ZipFile(missing, "w") as archive:
                archive.writestr("lib/x86_64/libapp.so", b"app")
            with self.assertRaisesRegex(AndroidReleaseVerificationError, "missing required"):
                verify_native_libraries(missing, "x86_64")

            wrong = root / "wrong.apk"
            with ZipFile(wrong, "w") as archive:
                for library in ("libapp.so", "libflutter.so", "libgojni.so"):
                    archive.writestr(f"lib/arm64-v8a/{library}", b"fixture")
            with self.assertRaisesRegex(AndroidReleaseVerificationError, "ABI mismatch"):
                verify_native_libraries(wrong, "x86_64")

            extra = root / "extra.apk"
            with ZipFile(extra, "w") as archive:
                for library in ("libapp.so", "libflutter.so", "libgojni.so"):
                    archive.writestr(f"lib/x86_64/{library}", b"fixture")
                archive.writestr("lib/x86/libunexpected.so", b"unexpected")
            with self.assertRaisesRegex(AndroidReleaseVerificationError, "exactly one ABI"):
                verify_native_libraries(extra, "x86_64")

    def test_rejects_non_elf_wrong_machine_and_non_shared_native_libraries(self) -> None:
        with tempfile.TemporaryDirectory() as directory:
            root = Path(directory)
            cases = (
                ("non-elf", b"not an ELF library", "ELF"),
                ("wrong-machine", elf_for_abi("x86_64", machine=183), "e_machine"),
                ("not-shared", elf_for_abi("x86_64", elf_type=2), "shared object"),
            )
            for name, invalid_payload, message in cases:
                with self.subTest(name=name):
                    apk = root / f"{name}.apk"
                    with ZipFile(apk, "w") as archive:
                        for library in ("libapp.so", "libflutter.so", "libgojni.so"):
                            payload = (
                                invalid_payload
                                if library == "libflutter.so"
                                else elf_for_abi("x86_64")
                            )
                            archive.writestr(f"lib/x86_64/{library}", payload)
                    with self.assertRaisesRegex(AndroidReleaseVerificationError, message):
                        verify_native_libraries(apk, "x86_64")

    def test_rejects_wrong_architecture_in_optional_native_library(self) -> None:
        with tempfile.TemporaryDirectory() as directory:
            apk = Path(directory) / "wrong-optional.apk"
            with ZipFile(apk, "w") as archive:
                for library in ("libapp.so", "libflutter.so", "libgojni.so"):
                    archive.writestr(f"lib/arm64-v8a/{library}", elf_for_abi("arm64-v8a"))
                archive.writestr(
                    "lib/arm64-v8a/liboptional.so",
                    elf_for_abi("arm64-v8a", machine=62),
                )
            with self.assertRaisesRegex(
                AndroidReleaseVerificationError,
                "e_machine.*liboptional.so",
            ):
                verify_native_libraries(apk, "arm64-v8a")

    def test_rejects_missing_apk_missing_expected_cert_and_tool_failure(self) -> None:
        with tempfile.TemporaryDirectory() as directory:
            root = Path(directory)
            missing = root / "missing.apk"
            with self.assertRaisesRegex(AndroidReleaseVerificationError, "does not exist"):
                verify_android_release(missing, CERTIFICATE_SHA256, root / "apksigner")

            apk = root / "app-release.apk"
            apk.write_bytes(b"fixture")
            with self.assertRaisesRegex(AndroidReleaseVerificationError, "expected release certificate"):
                verify_android_release(apk, "", root / "apksigner")

            failing = root / "apksigner"
            failing.write_text("#!/usr/bin/env bash\necho rejected >&2\nexit 3\n", encoding="utf-8")
            failing.chmod(failing.stat().st_mode | stat.S_IXUSR)
            with self.assertRaisesRegex(AndroidReleaseVerificationError, "exit code 3"):
                verify_android_release(apk, CERTIFICATE_SHA256, failing)


if __name__ == "__main__":
    unittest.main()
