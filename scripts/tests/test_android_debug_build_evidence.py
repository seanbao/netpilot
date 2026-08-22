from pathlib import Path
import hashlib
import io
import tarfile
import tempfile
import unittest
from unittest.mock import patch

from scripts.android_debug_build_evidence import (
    BuildEvidenceError,
    SOURCE_INPUTS,
    archived_manifest,
    archived_source_identity,
    canonical_source_identity,
    current_manifest,
    read_evidence,
    verify_evidence,
    write_evidence,
    parse_args,
)


class AndroidDebugBuildEvidenceTest(unittest.TestCase):
    def archive(self, root: Path, names: list[str], filename: str = "source.tar.gz") -> tuple[Path, str]:
        path = root / filename
        with tarfile.open(path, "w:gz") as archive:
            for name in names:
                archive.add(root / name, arcname=name, recursive=False)
        return path, hashlib.sha256(path.read_bytes()).hexdigest()

    def test_archived_identity_matches_original_bytes_modes_and_never_executes_source(self) -> None:
        with tempfile.TemporaryDirectory() as directory:
            root = Path(directory)
            source_inputs, _, _, _ = self.make_inputs(root)
            script = root / "source/never_execute.py"
            marker = root / "executed"
            script.write_text(f"open({str(marker)!r}, 'w').write('unexpected')\n")
            script.chmod(0o755)
            original = canonical_source_identity(root, source_inputs + ("source/never_execute.py",))
            archive, pinned = self.archive(root, ["source/nested/beta.bin", "source/never_execute.py", "source/alpha.txt"])
            self.assertEqual(original, archived_source_identity(archive, pinned))
            self.assertFalse(marker.exists())
            with self.assertRaisesRegex(BuildEvidenceError, "differs from the pinned"):
                archived_source_identity(archive, "0" * 64)

    def test_archived_verification_preserves_artifact_identity_after_tool_checkout_changes(self) -> None:
        with tempfile.TemporaryDirectory() as directory:
            root = Path(directory)
            source_inputs, aar, app, test = self.make_inputs(root)
            evidence = root / "evidence.txt"
            write_evidence(evidence, self.manifest(root, source_inputs, aar, app, test))
            original_bytes = evidence.read_bytes()
            archive, pinned = self.archive(root, ["source/alpha.txt", "source/nested/beta.bin"])
            (root / "source/alpha.txt").write_text("new validation tool source\n")
            with self.assertRaisesRegex(BuildEvidenceError, "does not match current"):
                verify_evidence(evidence, self.manifest(root, source_inputs, aar, app, test))
            def original_artifacts():
                return archived_manifest(root=root, source_archive=archive, source_archive_sha256=pinned,
                    aar_abi="x86_64", target_platform="android-x64", split_per_abi=False,
                    aar=aar, app_apk=app, test_apk=test)
            verify_evidence(evidence, original_artifacts())
            self.assertEqual(original_bytes, evidence.read_bytes())
            for artifact in (aar, app, test):
                with self.subTest(artifact=artifact.name):
                    before = artifact.read_bytes()
                    artifact.write_bytes(before + b"changed")
                    with self.assertRaises(BuildEvidenceError):
                        verify_evidence(evidence, original_artifacts())
                    artifact.write_bytes(before)

    def test_archived_verification_rejects_changed_source_content_and_modes(self) -> None:
        for mutation in ("content", "mode"):
            with self.subTest(mutation=mutation), tempfile.TemporaryDirectory() as directory:
                root = Path(directory)
                source_inputs, aar, app, test = self.make_inputs(root)
                evidence = root / "evidence.txt"
                write_evidence(evidence, self.manifest(root, source_inputs, aar, app, test))
                source = root / "source/alpha.txt"
                if mutation == "content":
                    source.write_text("different original source\n")
                else:
                    source.chmod(source.stat().st_mode ^ 0o111)
                archive, pinned = self.archive(root, ["source/alpha.txt", "source/nested/beta.bin"])
                changed = archived_manifest(root=root, source_archive=archive, source_archive_sha256=pinned,
                    aar_abi="x86_64", target_platform="android-x64", split_per_abi=False,
                    aar=aar, app_apk=app, test_apk=test)
                with self.assertRaises(BuildEvidenceError):
                    verify_evidence(evidence, changed)

    def test_archived_source_rejects_duplicates_unsafe_paths_and_links(self) -> None:
        for variant in ("duplicate", "parent", "absolute", "noncanonical", "symlink", "hardlink", "directory"):
            with self.subTest(variant=variant), tempfile.TemporaryDirectory() as directory:
                archive_path = Path(directory) / "bad.tar"
                with tarfile.open(archive_path, "w") as archive:
                    item = tarfile.TarInfo({"parent": "../outside", "absolute": "/outside",
                        "noncanonical": "a/../outside"}.get(variant, "source/a"))
                    item.size = 1
                    if variant in ("symlink", "hardlink", "directory"):
                        item.type = {"symlink": tarfile.SYMTYPE, "hardlink": tarfile.LNKTYPE, "directory": tarfile.DIRTYPE}[variant]
                        item.linkname = "/outside"
                        item.size = 0
                    archive.addfile(item, io.BytesIO(b"x") if item.isfile() else None)
                    if variant == "duplicate":
                        archive.addfile(item, io.BytesIO(b"x"))
                with self.assertRaises(BuildEvidenceError):
                    archived_source_identity(archive_path, hashlib.sha256(archive_path.read_bytes()).hexdigest())

    def test_archive_mode_is_explicit_and_cannot_write_or_substitute_current_source_check(self) -> None:
        common = ["--repo-root", ".", "--evidence", "evidence", "--aar-abi", "x86_64",
            "--target-platform", "android-x64", "--aar", "core.aar", "--app-apk", "app.apk", "--test-apk", "test.apk"]
        archive_args = ["--source-archive", "snapshot.tar", "--source-archive-sha256", "0" * 64]
        for action in ("write", "verify"):
            with self.subTest(action=action), patch("sys.argv", ["evidence.py", action, *common, *archive_args]), patch("sys.stderr", new=io.StringIO()):
                with self.assertRaises(SystemExit):
                    parse_args()
        with patch("sys.argv", ["evidence.py", "verify-archived", *common]), patch("sys.stderr", new=io.StringIO()):
            with self.assertRaises(SystemExit):
                parse_args()
        with patch("sys.argv", ["evidence.py", "verify-archived", *common, *archive_args]):
            self.assertEqual("verify-archived", parse_args().action)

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
