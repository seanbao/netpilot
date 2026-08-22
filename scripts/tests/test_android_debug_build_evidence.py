from pathlib import Path
import tempfile
import unittest

from scripts.android_debug_build_evidence import (
    BuildEvidenceError,
    SOURCE_INPUTS,
    canonical_source_identity,
    current_manifest,
    read_evidence,
    verify_evidence,
    write_evidence,
)


class AndroidDebugBuildEvidenceTest(unittest.TestCase):
    def test_production_source_inputs_exclude_private_fixture_and_cover_android_sources(self) -> None:
        self.assertNotIn(".base/clash-meta-android.yaml", SOURCE_INPUTS)
        self.assertFalse(any(value.startswith(".private") for value in SOURCE_INPUTS))
        self.assertIn("fixtures", SOURCE_INPUTS)
        self.assertIn("ui/flutter/assets", SOURCE_INPUTS)
        self.assertIn("ui/flutter/lib", SOURCE_INPUTS)
        self.assertIn("ui/flutter/android/app/src", SOURCE_INPUTS)
        self.assertIn("mobile", SOURCE_INPUTS)
        self.assertIn("third_party/mihomo", SOURCE_INPUTS)
        self.assertIn("scripts", SOURCE_INPUTS)
        for provenance_source in (
            "scripts/assert_android_device_ui_ready.py",
            "scripts/android_private_yaml_device_source.py",
            "scripts/android-physical-arm64-runtime-suite.sh",
            "scripts/android-physical-arm64-full-ui-journey.sh",
            "scripts/assert_android_live_yaml_test_asset.py",
            "scripts/assert_android_full_ui_journey_source_contract.py",
            "scripts/assert_android_full_ui_journey_evidence.py",
            "scripts/assert_android_full_ui_cleanup_evidence.py",
        ):
            self.assertTrue(
                any(
                    Path(provenance_source) == Path(source_input)
                    or Path(source_input) in Path(provenance_source).parents
                    for source_input in SOURCE_INPUTS
                ),
                provenance_source,
            )

    def make_inputs(self, root: Path) -> tuple[tuple[str, ...], Path, Path, Path]:
        source = root / "source"
        source.mkdir()
        (source / "alpha.txt").write_text("alpha\n", encoding="utf-8")
        nested = source / "nested"
        nested.mkdir()
        (nested / "beta.bin").write_bytes(b"\x00beta")
        aar = root / "artifacts/netpilot.aar"
        app = root / "artifacts/app.apk"
        test = root / "artifacts/test.apk"
        aar.parent.mkdir()
        aar.write_bytes(b"aar-v1")
        app.write_bytes(b"app-v1")
        test.write_bytes(b"test-v1")
        return ("source/alpha.txt", "source/nested"), aar, app, test

    def manifest(
        self,
        root: Path,
        source_inputs: tuple[str, ...],
        aar: Path,
        app: Path,
        test: Path,
    ) -> dict[str, str]:
        return current_manifest(
            root=root,
            aar_abi="x86_64",
            target_platform="android-x64",
            split_per_abi=False,
            aar=aar,
            app_apk=app,
            test_apk=test,
            source_inputs=source_inputs,
        )

    def test_source_identity_is_order_independent_and_content_sensitive(self) -> None:
        with tempfile.TemporaryDirectory() as directory:
            root = Path(directory)
            source_inputs, _, _, _ = self.make_inputs(root)

            first = canonical_source_identity(root, source_inputs)
            reversed_inputs = canonical_source_identity(root, tuple(reversed(source_inputs)))
            self.assertEqual(first, reversed_inputs)

            (root / "source/nested/beta.bin").write_bytes(b"\x00changed")
            changed = canonical_source_identity(root, source_inputs)
            self.assertNotEqual(first.sha256, changed.sha256)
            self.assertEqual(first.file_count, changed.file_count)

    def test_source_identity_ignores_python_bytecode_caches(self) -> None:
        with tempfile.TemporaryDirectory() as directory:
            root = Path(directory)
            source_inputs, _, _, _ = self.make_inputs(root)
            first = canonical_source_identity(root, source_inputs)

            cache = root / "source/nested/__pycache__"
            cache.mkdir()
            (cache / "beta.cpython-312.pyc").write_bytes(b"transient")
            (root / "source/nested/legacy.pyo").write_bytes(b"transient")

            unchanged = canonical_source_identity(root, source_inputs)
            self.assertEqual(first, unchanged)

    def test_written_evidence_verifies_only_unchanged_source_and_artifacts(self) -> None:
        mutations = {
            "source": lambda root, aar, app, test: (
                root / "source/alpha.txt"
            ).write_text("changed\n", encoding="utf-8"),
            "aar": lambda root, aar, app, test: aar.write_bytes(b"aar-v2"),
            "app": lambda root, aar, app, test: app.write_bytes(b"app-v2"),
            "test": lambda root, aar, app, test: test.write_bytes(b"test-v2"),
        }
        for label, mutate in mutations.items():
            with self.subTest(label=label), tempfile.TemporaryDirectory() as directory:
                root = Path(directory)
                source_inputs, aar, app, test = self.make_inputs(root)
                evidence = root / "evidence/build.txt"
                original = self.manifest(root, source_inputs, aar, app, test)
                write_evidence(evidence, original)
                verify_evidence(
                    evidence,
                    self.manifest(root, source_inputs, aar, app, test),
                )

                mutate(root, aar, app, test)
                with self.assertRaisesRegex(
                    BuildEvidenceError,
                    "does not match current source/artifacts",
                ):
                    verify_evidence(
                        evidence,
                        self.manifest(root, source_inputs, aar, app, test),
                    )

    def test_manifest_parser_rejects_unknown_duplicate_and_missing_keys(self) -> None:
        variants = {
            "unknown": "unknown=value\n",
            "duplicate": "schema=one\nschema=two\n",
            "missing": "schema=netpilot.android-debug-build-evidence.v1\n",
        }
        for label, content in variants.items():
            with self.subTest(label=label), tempfile.TemporaryDirectory() as directory:
                evidence = Path(directory) / "evidence.txt"
                evidence.write_text(content, encoding="utf-8")
                with self.assertRaises(BuildEvidenceError):
                    read_evidence(evidence)

    def test_rejects_wrong_split_mode_and_external_or_empty_artifacts(self) -> None:
        with tempfile.TemporaryDirectory() as directory:
            root = Path(directory)
            source_inputs, aar, app, test = self.make_inputs(root)
            with self.assertRaisesRegex(BuildEvidenceError, "supported exact build tuple"):
                current_manifest(
                    root=root,
                    aar_abi="x86_64",
                    target_platform="android-x64",
                    split_per_abi=True,
                    aar=aar,
                    app_apk=app,
                    test_apk=test,
                    source_inputs=source_inputs,
                )

            app.write_bytes(b"")
            with self.assertRaisesRegex(BuildEvidenceError, "application APK is empty"):
                self.manifest(root, source_inputs, aar, app, test)


if __name__ == "__main__":
    unittest.main()
