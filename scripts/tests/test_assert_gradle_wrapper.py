import hashlib
from pathlib import Path
import re
import tempfile
import unittest

from scripts.assert_gradle_wrapper import (
    GradleWrapperVerificationError,
    TrustedGradleRelease,
    verify_gradle_wrapper,
)


class GradleWrapperContractTest(unittest.TestCase):
    def test_accepts_exact_official_contract(self) -> None:
        with tempfile.TemporaryDirectory() as directory:
            root, trusted = self._fixture(Path(directory))
            self.assertEqual("9.1.0", verify_gradle_wrapper(root, trusted))

    def test_rejects_mirror_or_unversioned_distribution(self) -> None:
        cases = (
            "https\\://mirrors.example/gradle-9.1.0-all.zip",
            "https\\://services.gradle.org/distributions/gradle-current-all.zip",
            "http\\://services.gradle.org/distributions/gradle-9.1.0-all.zip",
        )
        for distribution_url in cases:
            with self.subTest(distribution_url=distribution_url), tempfile.TemporaryDirectory() as directory:
                root, trusted = self._fixture(Path(directory), distribution_url=distribution_url)
                with self.assertRaisesRegex(GradleWrapperVerificationError, "distributionUrl"):
                    verify_gradle_wrapper(root, trusted)

    def test_rejects_missing_or_wrong_distribution_checksum(self) -> None:
        for checksum in ("", "0" * 64):
            with self.subTest(checksum=checksum), tempfile.TemporaryDirectory() as directory:
                root, trusted = self._fixture(Path(directory), distribution_sha=checksum)
                with self.assertRaisesRegex(GradleWrapperVerificationError, "distributionSha256Sum"):
                    verify_gradle_wrapper(root, trusted)

    def test_rejects_tampered_wrapper_jar(self) -> None:
        with tempfile.TemporaryDirectory() as directory:
            root, trusted = self._fixture(Path(directory))
            (root / "gradle" / "wrapper" / "gradle-wrapper.jar").write_bytes(b"tampered")
            with self.assertRaisesRegex(GradleWrapperVerificationError, "checksum"):
                verify_gradle_wrapper(root, trusted)

    def test_rejects_disabled_url_validation_and_short_timeout(self) -> None:
        cases = (
            ("false", "60000", "validateDistributionUrl"),
            ("true", "10000", "networkTimeout"),
            ("true", "invalid", "networkTimeout"),
        )
        for validate, timeout, message in cases:
            with self.subTest(validate=validate, timeout=timeout), tempfile.TemporaryDirectory() as directory:
                root, trusted = self._fixture(
                    Path(directory), validate=validate, timeout=timeout
                )
                with self.assertRaisesRegex(GradleWrapperVerificationError, message):
                    verify_gradle_wrapper(root, trusted)

    def test_rejects_non_local_wrapper_storage_layout(self) -> None:
        cases = (
            ("distributionBase", "PROJECT"),
            ("distributionPath", "../shared"),
            ("zipStoreBase", "PROJECT"),
            ("zipStorePath", "../shared"),
        )
        for key, value in cases:
            with self.subTest(key=key), tempfile.TemporaryDirectory() as directory:
                root, trusted = self._fixture(Path(directory))
                properties = root / "gradle" / "wrapper" / "gradle-wrapper.properties"
                content = properties.read_text(encoding="utf-8")
                content = re.sub(
                    rf"(?m)^{re.escape(key)}=.*$",
                    f"{key}={value}",
                    content,
                )
                properties.write_text(content, encoding="utf-8")
                with self.assertRaisesRegex(GradleWrapperVerificationError, key):
                    verify_gradle_wrapper(root, trusted)

    def test_rejects_unexpected_wrapper_property(self) -> None:
        with tempfile.TemporaryDirectory() as directory:
            root, trusted = self._fixture(Path(directory))
            properties = root / "gradle" / "wrapper" / "gradle-wrapper.properties"
            properties.write_text(
                properties.read_text(encoding="utf-8") + "distributionFoo=bar\n",
                encoding="utf-8",
            )
            with self.assertRaisesRegex(
                GradleWrapperVerificationError,
                "exact supported key set",
            ):
                verify_gradle_wrapper(root, trusted)

    @staticmethod
    def _fixture(
        root: Path,
        *,
        distribution_url: str = "https\\://services.gradle.org/distributions/gradle-9.1.0-all.zip",
        distribution_sha: str | None = None,
        validate: str = "true",
        timeout: str = "60000",
    ) -> tuple[Path, dict[str, TrustedGradleRelease]]:
        wrapper = root / "gradle" / "wrapper"
        wrapper.mkdir(parents=True)
        jar = b"trusted wrapper bytes"
        jar_sha = hashlib.sha256(jar).hexdigest()
        if distribution_sha is None:
            distribution_sha = "a" * 64
        (wrapper / "gradle-wrapper.jar").write_bytes(jar)
        (wrapper / "gradle-wrapper.properties").write_text(
            "\n".join(
                (
                    "distributionBase=GRADLE_USER_HOME",
                    "distributionPath=wrapper/dists",
                    f"distributionSha256Sum={distribution_sha}",
                    f"distributionUrl={distribution_url}",
                    f"networkTimeout={timeout}",
                    f"validateDistributionUrl={validate}",
                    "zipStoreBase=GRADLE_USER_HOME",
                    "zipStorePath=wrapper/dists",
                )
            )
            + "\n",
            encoding="utf-8",
        )
        trusted = {
            "9.1.0": TrustedGradleRelease(
                distribution_sha256="a" * 64,
                wrapper_jar_sha256=jar_sha,
            )
        }
        return root, trusted


if __name__ == "__main__":
    unittest.main()
