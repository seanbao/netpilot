import hashlib
from pathlib import Path
import tempfile
import unittest
from zipfile import ZipFile

from scripts.assert_mihomo_geodata_apk import (
    MihomoGeodataApkVerificationError,
    verify_mihomo_geodata_apk,
)


class MihomoGeodataApkContractTest(unittest.TestCase):
    def test_accepts_exact_locked_assets_and_license(self) -> None:
        with tempfile.TemporaryDirectory() as directory:
            root = Path(directory)
            apk, lock = self._fixture(root)
            verify_mihomo_geodata_apk(apk, lock)

    def test_rejects_missing_corrupt_and_legacy_assets(self) -> None:
        for mutation, message in (
            ("missing", "missing Mihomo geodata asset"),
            ("corrupt", "size/SHA-256 mismatch"),
            ("legacy", "retired Country.mmdb"),
            ("lock", "lock is missing or differs"),
        ):
            with self.subTest(mutation=mutation), tempfile.TemporaryDirectory() as directory:
                root = Path(directory)
                apk, lock = self._fixture(root, mutation=mutation)
                with self.assertRaisesRegex(MihomoGeodataApkVerificationError, message):
                    verify_mihomo_geodata_apk(apk, lock)

    @staticmethod
    def _fixture(root: Path, mutation: str = "") -> tuple[Path, Path]:
        payloads = {
            "GeoSite.dat": b"site",
            "GeoIP.dat": b"ip",
            "geoip.metadb": b"meta",
            "meta-rules-dat-LICENSE.txt": b"license",
        }
        lock_text = "\n".join(
            [
                "format=1",
                "artifacts=GeoSite.dat,geoip.metadb,GeoIP.dat",
                *[
                    line
                    for name in ("GeoSite.dat", "GeoIP.dat", "geoip.metadb")
                    for line in (
                        f"{name}.size={len(payloads[name])}",
                        f"{name}.sha256={hashlib.sha256(payloads[name]).hexdigest()}",
                    )
                ],
                f"license_size={len(payloads['meta-rules-dat-LICENSE.txt'])}",
                "license_sha256="
                + hashlib.sha256(payloads["meta-rules-dat-LICENSE.txt"]).hexdigest(),
                "",
            ]
        )
        lock = root / "geodata-lock.properties"
        lock.write_text(lock_text, encoding="utf-8")
        apk = root / "fixture.apk"
        with ZipFile(apk, "w") as archive:
            packaged_lock = lock_text if mutation != "lock" else lock_text + "# changed\n"
            archive.writestr("assets/mihomo/geodata-lock.properties", packaged_lock)
            for name, payload in payloads.items():
                if mutation == "missing" and name == "GeoIP.dat":
                    continue
                if mutation == "corrupt" and name == "GeoSite.dat":
                    payload += b"corrupt"
                archive.writestr(f"assets/mihomo/{name}", payload)
            if mutation == "legacy":
                archive.writestr("assets/mihomo/Country.mmdb", b"legacy")
        return apk, lock


if __name__ == "__main__":
    unittest.main()
