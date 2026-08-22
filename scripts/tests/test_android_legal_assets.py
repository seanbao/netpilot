from pathlib import Path
import tempfile
import unittest
from zipfile import ZipFile

from scripts.assert_android_legal_assets import (
    AndroidLegalAssetVerificationError,
    LEGAL_ASSETS,
    verify_android_legal_assets,
)


class AndroidLegalAssetsTest(unittest.TestCase):
    def test_accepts_exact_legal_assets(self) -> None:
        with tempfile.TemporaryDirectory() as directory:
            root = Path(directory)
            apk = self._fixture(root)
            verify_android_legal_assets(apk, root)

    def test_rejects_missing_or_changed_legal_assets(self) -> None:
        for mutation, message in (
            ("missing", "exactly one"),
            ("changed", "differs from source"),
        ):
            with self.subTest(mutation=mutation), tempfile.TemporaryDirectory() as directory:
                root = Path(directory)
                apk = self._fixture(root, mutation)
                with self.assertRaisesRegex(AndroidLegalAssetVerificationError, message):
                    verify_android_legal_assets(apk, root)

    @staticmethod
    def _fixture(root: Path, mutation: str = "") -> Path:
        payloads = {
            source: f"{source}\n".encode("utf-8")
            for source in LEGAL_ASSETS.values()
        }
        for source, payload in payloads.items():
            path = root / source
            path.parent.mkdir(parents=True, exist_ok=True)
            path.write_bytes(payload)
        apk = root / "fixture.apk"
        with ZipFile(apk, "w") as archive:
            for index, (asset, source) in enumerate(LEGAL_ASSETS.items()):
                if mutation == "missing" and index == 0:
                    continue
                payload = payloads[source]
                if mutation == "changed" and index == 0:
                    payload += b"changed\n"
                archive.writestr(asset, payload)
        return apk


if __name__ == "__main__":
    unittest.main()
