import hashlib
from pathlib import Path
import tempfile
import unittest
import zipfile

from scripts.android_private_yaml_device_source import render_evidence
from scripts.assert_android_live_yaml_test_asset import (
    ASSET_PATH,
    LiveYamlAssetVerificationError,
    verify_live_yaml_asset,
)


def write_apk(path: Path, entries: dict[str, bytes]) -> None:
    with zipfile.ZipFile(path, "w") as archive:
        for name, content in entries.items():
            archive.writestr(name, content)


def write_source_evidence(path: Path, content: bytes) -> None:
    digest = hashlib.sha256(content).hexdigest()
    path.write_text(
        render_evidence(
            device_path="/sdcard/Documents/clash/clash-meta-android.yaml",
            device_bytes=len(content),
            device_sha256=digest,
            fixture_bytes=len(content),
            fixture_sha256=digest,
        ),
        encoding="utf-8",
    )


class AndroidLiveYamlTestAssetVerifierTest(unittest.TestCase):
    def test_accepts_exact_fixture_only_in_android_test_apk(self) -> None:
        with tempfile.TemporaryDirectory() as directory:
            root = Path(directory)
            fixture = root / "clash-meta-android.yaml"
            test_apk = root / "test.apk"
            app_apk = root / "app.apk"
            source_evidence = root / "private-yaml-device-source.txt"
            content = b"proxies: []\nrules: []\n"
            fixture.write_bytes(content)
            write_source_evidence(source_evidence, content)
            write_apk(test_apk, {ASSET_PATH: content})
            write_apk(app_apk, {"assets/public.txt": b"public"})

            result = verify_live_yaml_asset(
                fixture_path=fixture,
                private_yaml_source_evidence_path=source_evidence,
                test_apk_path=test_apk,
                app_apk_path=app_apk,
            )

            self.assertEqual(len(content), result.fixture_bytes)
            self.assertEqual(64, len(result.fixture_sha256))

    def test_rejects_missing_stale_or_production_packaged_fixture(self) -> None:
        variants = ("missing", "stale", "production")
        for variant in variants:
            with self.subTest(variant=variant), tempfile.TemporaryDirectory() as directory:
                root = Path(directory)
                fixture = root / "clash-meta-android.yaml"
                test_apk = root / "test.apk"
                app_apk = root / "app.apk"
                source_evidence = root / "private-yaml-device-source.txt"
                fixture.write_bytes(b"exact fixture")
                write_source_evidence(source_evidence, b"exact fixture")
                test_entries = (
                    {}
                    if variant == "missing"
                    else {ASSET_PATH: b"stale" if variant == "stale" else b"exact fixture"}
                )
                app_entries = (
                    {ASSET_PATH: b"exact fixture"}
                    if variant == "production"
                    else {"assets/public.txt": b"public"}
                )
                write_apk(test_apk, test_entries)
                write_apk(app_apk, app_entries)

                with self.assertRaises(LiveYamlAssetVerificationError):
                    verify_live_yaml_asset(
                        fixture_path=fixture,
                        private_yaml_source_evidence_path=source_evidence,
                        test_apk_path=test_apk,
                        app_apk_path=app_apk,
                    )

    def test_rejects_current_fixture_and_packaged_asset_that_drift_together(self) -> None:
        with tempfile.TemporaryDirectory() as directory:
            root = Path(directory)
            fixture = root / "clash-meta-android.yaml"
            test_apk = root / "test.apk"
            app_apk = root / "app.apk"
            source_evidence = root / "private-yaml-device-source.txt"
            frozen = b"proxies: []\nrules: []\n"
            drifted = b"proxies: [changed]\nrules: []\n"
            write_source_evidence(source_evidence, frozen)
            fixture.write_bytes(drifted)
            write_apk(test_apk, {ASSET_PATH: drifted})
            write_apk(app_apk, {"assets/public.txt": b"public"})

            with self.assertRaisesRegex(
                LiveYamlAssetVerificationError,
                "frozen device-source evidence",
            ):
                verify_live_yaml_asset(
                    fixture_path=fixture,
                    private_yaml_source_evidence_path=source_evidence,
                    test_apk_path=test_apk,
                    app_apk_path=app_apk,
                )


if __name__ == "__main__":
    unittest.main()
