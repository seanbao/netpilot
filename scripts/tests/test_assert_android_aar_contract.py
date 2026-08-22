from __future__ import annotations

from io import BytesIO
from pathlib import Path
import struct
import subprocess
import tempfile
import unittest
import warnings
from zipfile import ZipFile

from scripts.assert_android_aar_contract import (
    AarContractError,
    REQUIRED_CLASS_TOKENS,
    verify_android_aar,
)


ROOT = Path(__file__).resolve().parents[2]
SCRIPT = ROOT / "scripts" / "assert_android_aar_contract.py"


class AndroidAarContractTest(unittest.TestCase):
    def test_accepts_exact_arm64_and_x64_gomobile_contracts(self) -> None:
        with tempfile.TemporaryDirectory() as directory:
            root = Path(directory)
            for abi, elf_class, machine in (
                ("arm64-v8a", 2, 183),
                ("x86_64", 2, 62),
            ):
                with self.subTest(abi=abi):
                    aar = self._write_aar(
                        root / f"netpilot-{abi}.aar",
                        abi=abi,
                        elf_class=elf_class,
                        machine=machine,
                    )
                    result = verify_android_aar(aar, expected_abi=abi)
                    self.assertEqual(abi, result["abi"])
                    self.assertEqual(f"jni/{abi}/libgojni.so", result["native_entry"])
                    self.assertRegex(str(result["aar_sha256"]), r"^[0-9a-f]{64}$")

    def test_cli_reports_machine_readable_success(self) -> None:
        with tempfile.TemporaryDirectory() as directory:
            aar = self._write_aar(Path(directory) / "netpilot-x86_64.aar", abi="x86_64")
            result = subprocess.run(
                [
                    "python3",
                    str(SCRIPT),
                    "--aar",
                    str(aar),
                    "--expected-abi",
                    "x86_64",
                ],
                cwd=ROOT,
                check=False,
                capture_output=True,
                text=True,
            )
            self.assertEqual(0, result.returncode, result.stdout + result.stderr)
            self.assertIn("android_aar_contract=passed", result.stdout)
            self.assertIn("abi=x86_64", result.stdout)
            self.assertIn("native_entry=jni/x86_64/libgojni.so", result.stdout)

    def test_rejects_missing_wrong_multiple_and_extra_native_entries(self) -> None:
        with tempfile.TemporaryDirectory() as directory:
            root = Path(directory)
            missing = self._write_aar(root / "missing.aar", abi="arm64-v8a", include_native=False)
            wrong = self._write_aar(root / "wrong.aar", abi="x86_64")
            multiple = self._write_aar(
                root / "multiple.aar",
                abi="arm64-v8a",
                extra_entries={
                    "jni/x86_64/libgojni.so": self._elf(elf_class=2, machine=62),
                },
            )
            extra = self._write_aar(
                root / "extra.aar",
                abi="arm64-v8a",
                extra_entries={"jni/arm64-v8a/libunexpected.so": b"native"},
            )

            for aar, message in (
                (missing, "native entries must be exactly"),
                (wrong, "native entries must be exactly"),
                (multiple, "native entries must be exactly"),
                (extra, "native entries must be exactly"),
            ):
                with self.subTest(aar=aar.name), self.assertRaisesRegex(AarContractError, message):
                    verify_android_aar(aar, expected_abi="arm64-v8a")

    def test_rejects_wrong_elf_magic_class_machine_type_and_version(self) -> None:
        with tempfile.TemporaryDirectory() as directory:
            root = Path(directory)
            cases = (
                ("magic", b"not-elf" + bytes(64), "ELF magic"),
                ("class", self._elf(elf_class=1, machine=183), "ELF class"),
                ("machine", self._elf(elf_class=2, machine=62), "e_machine"),
                ("type", self._elf(elf_class=2, machine=183, elf_type=2), "ELF type"),
                ("version", self._elf(elf_class=2, machine=183, version=0), "header version"),
            )
            for name, elf, message in cases:
                with self.subTest(name=name):
                    aar = self._write_aar(
                        root / f"{name}.aar",
                        abi="arm64-v8a",
                        native_payload=elf,
                    )
                    with self.assertRaisesRegex(AarContractError, message):
                        verify_android_aar(aar, expected_abi="arm64-v8a")

    def test_rejects_duplicate_aar_and_nested_jar_entries(self) -> None:
        with tempfile.TemporaryDirectory() as directory:
            root = Path(directory)
            duplicate_aar = self._write_aar(root / "duplicate-aar.aar", abi="arm64-v8a")
            with warnings.catch_warnings():
                warnings.simplefilter("ignore", UserWarning)
                with ZipFile(duplicate_aar, "a") as archive:
                    archive.writestr("classes.jar", self._classes_jar())
            with self.assertRaisesRegex(AarContractError, "duplicate entry: classes.jar"):
                verify_android_aar(duplicate_aar, expected_abi="arm64-v8a")

            duplicate_jar = self._classes_jar(duplicate="go/Seq.class")
            aar = self._write_aar(
                root / "duplicate-jar.aar",
                abi="arm64-v8a",
                classes_payload=duplicate_jar,
            )
            with self.assertRaisesRegex(AarContractError, "classes.jar contains duplicate entry"):
                verify_android_aar(aar, expected_abi="arm64-v8a")

    def test_rejects_missing_or_counterfeit_gomobile_classes(self) -> None:
        with tempfile.TemporaryDirectory() as directory:
            root = Path(directory)
            missing = self._write_aar(
                root / "missing-class.aar",
                abi="arm64-v8a",
                classes_payload=self._classes_jar(omit="io/nekohasekai/mihomo/Mihomo.class"),
            )
            counterfeit = self._write_aar(
                root / "counterfeit-class.aar",
                abi="arm64-v8a",
                classes_payload=self._classes_jar(
                    override={"io/nekohasekai/mihomo/Platform.class": b"counterfeit"}
                ),
            )
            with self.assertRaisesRegex(AarContractError, "missing required gomobile classes"):
                verify_android_aar(missing, expected_abi="arm64-v8a")
            with self.assertRaisesRegex(AarContractError, "not a valid Java class"):
                verify_android_aar(counterfeit, expected_abi="arm64-v8a")

    def test_rejects_mihomo_class_with_missing_mobile_api(self) -> None:
        with tempfile.TemporaryDirectory() as directory:
            class_name = "io/nekohasekai/mihomo/Mihomo.class"
            aar = self._write_aar(
                Path(directory) / "missing-mihomo-api.aar",
                abi="arm64-v8a",
                classes_payload=self._classes_jar(
                    override={class_name: b"\xca\xfe\xba\xbe\x00\x00\x00\x34"}
                ),
            )
            with self.assertRaisesRegex(AarContractError, "missing required mobile API"):
                verify_android_aar(aar, expected_abi="arm64-v8a")

    def test_rejects_deferred_libbox_mobile_api(self) -> None:
        with tempfile.TemporaryDirectory() as directory:
            aar = self._write_aar(
                Path(directory) / "libbox-contaminated.aar",
                abi="arm64-v8a",
                classes_payload=self._classes_jar(
                    extra={
                        "io/nekohasekai/libbox/Libbox.class": (
                            b"\xca\xfe\xba\xbe\x00\x00\x00\x34"
                        )
                    }
                ),
            )
            with self.assertRaisesRegex(AarContractError, "deferred sing-box/libbox"):
                verify_android_aar(aar, expected_abi="arm64-v8a")

    def test_rejects_old_aar_missing_actual_scoped_status_or_owner_getter(self) -> None:
        # Synthetic structural negative, not proof of generated JNI execution.
        class_name = "io/nekohasekai/mihomo/Mihomo.class"
        for missing in (b"scopedEnhancementExecutionStatusJSON", b"routeAuthorityOwnerJSON"):
            with self.subTest(missing=missing), tempfile.TemporaryDirectory() as directory:
                tokens = REQUIRED_CLASS_TOKENS[class_name] - {missing}
                payload = b"\xca\xfe\xba\xbe\x00\x00\x00\x34" + b"\x00".join(sorted(tokens))
                aar = self._write_aar(Path(directory) / "old-getter.aar", abi="arm64-v8a", classes_payload=self._classes_jar(override={class_name: payload}))
                with self.assertRaisesRegex(AarContractError, missing.decode("ascii")):
                    verify_android_aar(aar, expected_abi="arm64-v8a")

    def test_rejects_non_zip_unsafe_path_and_symlink_artifacts(self) -> None:
        with tempfile.TemporaryDirectory() as directory:
            root = Path(directory)
            non_zip = root / "not-an-aar.aar"
            non_zip.write_bytes(b"not a zip")
            with self.assertRaisesRegex(AarContractError, "not a readable ZIP"):
                verify_android_aar(non_zip, expected_abi="arm64-v8a")

            unsafe = self._write_aar(
                root / "unsafe.aar",
                abi="arm64-v8a",
                extra_entries={"../escaped": b"bad"},
            )
            with self.assertRaisesRegex(AarContractError, "unsafe entry name"):
                verify_android_aar(unsafe, expected_abi="arm64-v8a")

            symlink = root / "symlink.aar"
            symlink.symlink_to(unsafe)
            with self.assertRaisesRegex(AarContractError, "symbolic link"):
                verify_android_aar(symlink, expected_abi="arm64-v8a")

    @classmethod
    def _write_aar(
        cls,
        path: Path,
        *,
        abi: str,
        elf_class: int = 2,
        machine: int | None = None,
        include_native: bool = True,
        native_payload: bytes | None = None,
        classes_payload: bytes | None = None,
        extra_entries: dict[str, bytes] | None = None,
    ) -> Path:
        if machine is None:
            machine = 62 if abi == "x86_64" else 183
        with ZipFile(path, "w") as archive:
            archive.writestr("AndroidManifest.xml", b"<manifest package='app.netpilot.contract'/>")
            archive.writestr("classes.jar", classes_payload or cls._classes_jar())
            if include_native:
                archive.writestr(
                    f"jni/{abi}/libgojni.so",
                    native_payload or cls._elf(elf_class=elf_class, machine=machine),
                )
            for name, payload in (extra_entries or {}).items():
                archive.writestr(name, payload)
        return path

    @staticmethod
    def _classes_jar(
        *,
        omit: str | None = None,
        override: dict[str, bytes] | None = None,
        duplicate: str | None = None,
        extra: dict[str, bytes] | None = None,
    ) -> bytes:
        output = BytesIO()
        classes = (
            "go/Seq.class",
            "io/nekohasekai/mihomo/Mihomo.class",
            "io/nekohasekai/mihomo/Platform.class",
            "io/nekohasekai/mihomo/ConnectionOwner.class",
            "io/nekohasekai/netpilot/Netpilot.class",
        )
        with warnings.catch_warnings():
            warnings.simplefilter("ignore", UserWarning)
            with ZipFile(output, "w") as archive:
                for name in classes:
                    if name == omit:
                        continue
                    default_payload = b"\xca\xfe\xba\xbe\x00\x00\x00\x34" + b"\x00".join(
                        sorted(REQUIRED_CLASS_TOKENS.get(name, frozenset()))
                    )
                    payload = (override or {}).get(name, default_payload)
                    archive.writestr(name, payload)
                if duplicate is not None:
                    archive.writestr(duplicate, b"\xca\xfe\xba\xbe\x00\x00\x00\x34")
                for name, payload in (extra or {}).items():
                    archive.writestr(name, payload)
        return output.getvalue()

    @staticmethod
    def _elf(
        *,
        elf_class: int = 2,
        machine: int = 183,
        elf_type: int = 3,
        version: int = 1,
    ) -> bytes:
        size = 52 if elf_class == 1 else 64
        payload = bytearray(size)
        payload[:7] = b"\x7fELF" + bytes((elf_class, 1, 1))
        struct.pack_into("<HHI", payload, 16, elf_type, machine, version)
        return bytes(payload)


class AndroidAarPipelineContractTest(unittest.TestCase):
    def test_make_requires_an_exact_coordinate_and_publishes_atomically(self) -> None:
        makefile = (ROOT / "Makefile").read_text(encoding="utf-8")
        aar_target = makefile.split("android-aar:\n", 1)[1].split(
            "\nverify-android-aar:", 1
        )[0]

        self.assertIn("netpilot-$(ANDROID_AAR_VARIANT)-$(ANDROID_AAR_ABI).aar", makefile)
        self.assertIn("android-aar-arm64:", makefile)
        self.assertIn("android-aar-x64:", makefile)
        self.assertIn("ANDROID_AAR_ABI=arm64-v8a ANDROID_AAR_VARIANT=standard", makefile)
        self.assertIn("ANDROID_AAR_ABI=x86_64 ANDROID_AAR_VARIANT=standard", makefile)
        self.assertNotIn("ANDROID_BIND_TARGET", makefile)
        self.assertIn('tmp_dir="$$(mktemp -d', aar_target)
        self.assertIn("scripts/assert_android_aar_contract.py", aar_target)
        self.assertIn("./mobile/netpilot ./mobile/mihomo", aar_target)
        self.assertNotIn("sing-box/experimental/libbox", aar_target)
        self.assertIn('mv -f "$$tmp_aar" "$(ANDROID_AAR_PATH)"', aar_target)
        self.assertLess(
            aar_target.index("scripts/assert_android_aar_contract.py"),
            aar_target.index('mv -f "$$tmp_aar"'),
        )

        missing = subprocess.run(
            ["make", "android-aar"],
            cwd=ROOT,
            check=False,
            capture_output=True,
            text=True,
        )
        self.assertEqual(2, missing.returncode)
        self.assertIn("ANDROID_AAR_ABI must be exactly", missing.stderr)

    def test_arm64_and_x64_dry_runs_never_share_an_aar_path(self) -> None:
        commands: dict[str, str] = {}
        for target in ("android-aar-arm64", "android-aar-x64"):
            result = subprocess.run(
                ["make", "-n", target],
                cwd=ROOT,
                check=False,
                capture_output=True,
                text=True,
            )
            self.assertEqual(0, result.returncode, result.stdout + result.stderr)
            commands[target] = result.stdout
        self.assertIn("netpilot-standard-arm64-v8a.aar", commands["android-aar-arm64"])
        self.assertNotIn("netpilot-standard-x86_64.aar", commands["android-aar-arm64"])
        self.assertIn("netpilot-standard-x86_64.aar", commands["android-aar-x64"])
        self.assertNotIn("netpilot-standard-arm64-v8a.aar", commands["android-aar-x64"])

    def test_gradle_selection_is_explicit_conflict_checked_and_contract_gated(self) -> None:
        gradle = (ROOT / "ui/flutter/android/app/build.gradle.kts").read_text(
            encoding="utf-8"
        )

        self.assertIn('propertyName = "netpilotAarAbi"', gradle)
        self.assertIn('environmentName = "NETPILOT_ANDROID_AAR_ABI"', gradle)
        self.assertIn('propertyName = "netpilotAarVariant"', gradle)
        self.assertIn('environmentName = "NETPILOT_ANDROID_AAR_VARIANT"', gradle)
        self.assertIn("Conflicting NetPilot AAR", gradle)
        self.assertIn("NetPilot AAR $label is required", gradle)
        self.assertIn('file("libs/netpilot-$netpilotAarVariant-$netpilotAarAbi.aar")', gradle)
        self.assertIn("implementation(files(netpilotAarFile))", gradle)
        self.assertIn('tasks.register<Exec>("verifyNetpilotAarContract")', gradle)
        self.assertIn('dependsOn(verifyNetpilotAarContract)', gradle)
        self.assertNotIn('implementation(files("libs/netpilot.aar"))', gradle)

    def test_ci_release_and_process_death_use_the_same_explicit_coordinate(self) -> None:
        workflow = (ROOT / ".github/workflows/quality.yml").read_text(encoding="utf-8")
        release = (ROOT / "scripts/android-release-contract-test.sh").read_text(
            encoding="utf-8"
        )
        process_death = (
            ROOT / "scripts/android-native-runtime-process-death-gate.sh"
        ).read_text(encoding="utf-8")
        installer = (ROOT / "scripts/android-install-debug-test.sh").read_text(
            encoding="utf-8"
        )

        for source in (workflow, release, process_death, installer):
            self.assertNotIn("app/libs/netpilot.aar", source)
            self.assertNotIn("ANDROID_BIND_TARGET", source)
        self.assertIn("make android-aar-x64", workflow)
        self.assertIn("make android-aar-arm64", workflow)
        self.assertIn("NETPILOT_ANDROID_AAR_ABI: x86_64", workflow)
        self.assertIn("NETPILOT_ANDROID_AAR_ABI: arm64-v8a", workflow)
        self.assertIn("ANDROID_RELEASE_CONTRACT_ABI: arm64-v8a", workflow)
        self.assertIn("NETPILOT_ANDROID_AAR_VARIANT: standard", workflow)
        self.assertIn("netpilot-$AAR_VARIANT-$AAR_ABI.aar", release)
        self.assertIn('AAR_ABI="${ANDROID_RELEASE_CONTRACT_ABI:-x86_64}"', release)
        self.assertIn('export NETPILOT_ANDROID_AAR_ABI="$AAR_ABI"', release)
        self.assertIn('export NETPILOT_ANDROID_AAR_VARIANT="$AAR_VARIANT"', release)
        self.assertIn('aar_make_target="android-aar-x64"', process_death)
        self.assertIn('aar_make_target="android-aar-arm64"', process_death)
        self.assertIn('--aar-abi "$aar_abi"', process_death)
        self.assertIn('--target-platform "$flutter_target"', process_death)
        self.assertIn('AAR_VARIANT="standard"', installer)
        self.assertIn('"-PnetpilotAarAbi=$AAR_ABI"', installer)
        self.assertIn('"-PnetpilotAarVariant=$AAR_VARIANT"', installer)


if __name__ == "__main__":
    unittest.main()
