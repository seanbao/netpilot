from pathlib import Path
import tempfile
import unittest

from scripts.generate_bridge_bindings import (
    BindingGenerationError,
    compare_trees,
    locked_pub_package,
)


class GenerateBridgeBindingsTest(unittest.TestCase):
    def test_reads_exact_hosted_version_and_archive_hash(self) -> None:
        path = self._file(
            "pubspec.lock",
            '''packages:
  protobuf:
    dependency: "direct main"
    description:
      name: protobuf
      sha256: "aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa"
      url: "https://pub.dev"
    source: hosted
    version: "6.0.0"
  unrelated:
    dependency: transitive
    description:
      sha256: bbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbb
    version: "1.0.0"
''',
        )
        package = locked_pub_package(path, "protobuf")
        self.assertEqual("6.0.0", package.version)
        self.assertEqual("a" * 64, package.sha256)

    def test_rejects_missing_or_unhashed_dart_generator(self) -> None:
        path = self._file("pubspec.lock", "packages:\n")
        with self.assertRaisesRegex(BindingGenerationError, "no 'protoc_plugin'"):
            locked_pub_package(path, "protoc_plugin")

        path.write_text(
            '''packages:
  protoc_plugin:
    description:
      sha256: untrusted
    version: "25.0.0"
''',
            encoding="utf-8",
        )
        with self.assertRaisesRegex(BindingGenerationError, "invalid archive SHA-256"):
            locked_pub_package(path, "protoc_plugin")

    def test_tree_comparison_is_exact_and_rejects_extra_files(self) -> None:
        directory = tempfile.TemporaryDirectory()
        self.addCleanup(directory.cleanup)
        expected = Path(directory.name) / "expected"
        actual = Path(directory.name) / "actual"
        expected.mkdir()
        actual.mkdir()
        (expected / "same.pb.go").write_bytes(b"same")
        (actual / "same.pb.go").write_bytes(b"same")
        self.assertEqual((), compare_trees(expected, actual))

        (actual / "same.pb.go").write_bytes(b"stale")
        (actual / "extra.pb.go").write_bytes(b"extra")
        self.assertEqual(
            (
                "unexpected committed file: extra.pb.go",
                "stale committed file: same.pb.go",
            ),
            compare_trees(expected, actual),
        )

    def _file(self, name: str, content: str) -> Path:
        directory = tempfile.TemporaryDirectory()
        self.addCleanup(directory.cleanup)
        path = Path(directory.name) / name
        path.write_text(content, encoding="utf-8")
        return path


if __name__ == "__main__":
    unittest.main()
