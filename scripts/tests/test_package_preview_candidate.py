"""Synthetic packaging controls; never Android, signing or legal acceptance."""
import copy
import json
import os
from pathlib import Path
import subprocess
import tarfile
import tempfile
import unittest
from unittest import mock
import zipfile

from scripts import package_preview_candidate as P


class PreviewCandidateTest(unittest.TestCase):
    def setUp(self):
        self.tmp = tempfile.TemporaryDirectory()
        self.addCleanup(self.tmp.cleanup)
        self.base = Path(self.tmp.name)
        self.root = self.base / "repository"
        self.root.mkdir()
        directory_inputs = {"cmd", "contracts", "fixtures", "internal", "mobile", "third_party/mihomo", "scripts",
                            "ui/flutter/assets", "ui/flutter/lib", "ui/flutter/android/app/src", "ui/flutter/android/gradle",
                            "docs", ".github", "ui/flutter/test"}
        for name in set(P.evidence.SOURCE_INPUTS) | set(P.EXTRA_SOURCE):
            path = self.root / name
            if name in directory_inputs:
                path.mkdir(parents=True, exist_ok=True)
                (path / "source.txt").write_text("public source\n")
            else:
                path.parent.mkdir(parents=True, exist_ok=True)
                path.write_text("public source\n")
        (self.root / "ui/flutter/test/goldens").mkdir()
        (self.root / "ui/flutter/test/goldens/screen.png").write_bytes(b"public golden")
        (self.root / "ui/flutter/test/failures").mkdir()
        (self.root / "ui/flutter/test/failures/screen.png").write_bytes(b"private failure screen")
        self.aar = self.root / "ui/flutter/android/app/libs/netpilot-standard-arm64-v8a.aar"
        self.apk = self.root / "ui/flutter/build/app/outputs/flutter-apk/app-arm64-v8a-debug.apk"
        self.test = self.root / "ui/flutter/build/app/outputs/apk/androidTest/debug/app-debug-androidTest.apk"
        self.kernel, self.library = b"exact compiled main kernel", b"actual linked Go JNI test bytes"
        self.zip(self.aar, {"jni/arm64-v8a/libgojni.so": self.library})
        self.engine = b"actual selected Flutter engine bytes"
        self.zip(self.apk, {"lib/arm64-v8a/libgojni.so": self.library, "lib/arm64-v8a/libflutter.so": self.engine,
                            "assets/flutter_assets/kernel_blob.bin": self.kernel})
        self.zip(self.test, {"private_fixture.yaml": b"MUST NEVER BE COPIED INTO THE BUNDLE"})
        self.package_cache = self.base / "private-home-cache"
        runtime = self.package_cache / "runtime_package"
        dev = self.package_cache / "dev_only"
        for path in (runtime / "lib/a.dart", dev / "lib/test.dart", self.root / "ui/flutter/lib/main.dart"):
            path.parent.mkdir(parents=True, exist_ok=True)
            path.write_text("void main() {}\n")
        self.config = self.root / "ui/flutter/.dart_tool/package_config.json"
        self.config.parent.mkdir(parents=True, exist_ok=True)
        self.config.write_bytes(P.canonical({"configVersion": 2, "flutterVersion": "3.44.4", "packages": [
            {"name": "netpilot", "rootUri": "../", "packageUri": "lib/"},
            {"name": "runtime_package", "rootUri": runtime.as_uri(), "packageUri": "lib/"},
            {"name": "dev_only", "rootUri": dev.as_uri(), "packageUri": "lib/"}]}))
        (self.root / "ui/flutter/pubspec.lock").write_text('''packages:
  runtime_package:
    dependency: "direct main"
    description:
      name: runtime_package
      sha256: aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa
    source: hosted
    version: "1.2.3"
  dev_only:
    dependency: "direct dev"
    source: hosted
    version: "9.9.9"
sdks:
  dart: ">=3.0.0"
''')
        self.inputs = [self.root / "ui/flutter/lib/main.dart", runtime / "lib/a.dart"]
        self.depfile = self.dep("one", self.inputs)
        self.maven = self.package_cache / "library-1.0.jar"
        self.zip(self.maven, {"Example.class": b"runtime java", "lib/arm64-v8a/libflutter.so": self.engine})
        self.evidence = self.root / "build-evidence.txt"
        self.build = P.evidence.current_manifest(root=self.root, aar_abi="arm64-v8a", target_platform="android-arm64",
            split_per_abi=True, aar=self.aar, app_apk=self.apk, test_apk=self.test)
        P.evidence.write_evidence(self.evidence, self.build)
        local = "file:sha256:" + self.build["aar_sha256"]
        self.inventory = {"schema": P.INVENTORY_SCHEMA, "source_sha256": self.build["source_sha256"],
            "apk_sha256": self.build["app_apk_sha256"], "abi": "arm64-v8a", "target_platform": "android-arm64", "aar_variant": "standard", "variant": "debug", "build_type": "debug",
            "components": [{"id": "app", "kind": "application", "name": "NetPilot", "artifacts": []},
                {"id": local, "kind": "file", "name": self.aar.name, "artifacts": [self.artifact(self.aar)]},
                {"id": "maven:io.flutter:arm64_v8a_debug:1.0", "kind": "module", "group": "io.flutter", "name": "arm64_v8a_debug", "version": "1.0", "artifacts": [self.artifact(self.maven)]},
                {"id": "maven:example:platform:1.0", "kind": "resolution-metadata", "group": "example", "name": "platform", "version": "1.0", "artifacts": []}],
            "dependencies": [{"ref": "app", "dependsOn": [local, "maven:io.flutter:arm64_v8a_debug:1.0", "maven:example:platform:1.0"]},
                {"ref": local, "dependsOn": []}, {"ref": "maven:io.flutter:arm64_v8a_debug:1.0", "dependsOn": []}, {"ref": "maven:example:platform:1.0", "dependsOn": []}]}
        self.inventory_path = self.base / "gradle-inventory.json"
        self.inventory_path.write_bytes(P.canonical(self.inventory))
        self.info = {"GoVersion": "go1.26.8", "Path": "gobind/gobind", "Main": {"Path": "gobind", "Version": "(devel)"},
            "Settings": [{"Key": "-buildmode", "Value": "c-shared"}, {"Key": "GOOS", "Value": "android"}, {"Key": "GOARCH", "Value": "arm64"}],
            "Deps": [{"Path": "github.com/seanbao/netpilot", "Version": "v0.0.0-00010101000000-000000000000", "Replace": {"Path": str(self.root), "Version": "(devel)"}},
                     {"Path": "github.com/metacubex/mihomo", "Version": "v1.19.28", "Replace": {"Path": str(self.root / "third_party/mihomo"), "Version": "(devel)"}},
                     {"Path": "example.org/module", "Version": "v1.2.3", "Sum": "h1:YWJjZA=="}]}
        self.contracts = mock.patch.object(P, "verify_contracts", return_value={"application_id": "app.netpilot.android", "min_sdk": 24,
            "version_name": "0.1.1", "version_code": 6165, "signed": True, "debuggable": True}).start()
        self.addCleanup(mock.patch.stopall)
        mock.patch.object(P.shutil, "which", return_value="/controlled/go").start()
        self.strip = self.base / "llvm-strip"
        self.strip.write_bytes(b"test-owned fake NDK executable, never executed")
        self.strip.chmod(0o755)
        def run(command, **kwargs):
            if command[1] == "--version":
                return subprocess.CompletedProcess(command, 0, "llvm-strip, compatible with GNU strip\nLLVM version 21.0.0git\n", "")
            if command[1] == "--strip-unneeded":
                body = Path(command[-1]).read_bytes()
                Path(command[3]).write_bytes(body.removeprefix(b"unstripped:"))
                return subprocess.CompletedProcess(command, 0, b"", b"")
            return subprocess.CompletedProcess(command, 0, json.dumps(self.info), "")
        self.go = mock.patch.object(P.subprocess, "run", side_effect=run).start()

    def zip(self, path, members):
        path.parent.mkdir(parents=True, exist_ok=True)
        with zipfile.ZipFile(path, "w") as archive:
            for name, body in members.items():
                archive.writestr(name, body)

    def artifact(self, path):
        return {"path": str(path), **P.hash_file(path)}

    def dep(self, name, inputs):
        directory = self.root / "ui/flutter/.dart_tool/flutter_build" / name
        directory.mkdir(parents=True, exist_ok=True)
        target = directory / "app.dill"
        target.write_bytes(self.kernel)
        escape = lambda p: str(p).replace("\\", "\\\\").replace(" ", "\\ ")
        path = directory / "kernel_snapshot_program.d"
        path.write_text(escape(target) + ": " + " ".join(escape(p) for p in inputs) + "\n")
        return path

    def package(self, name="bundle", depfile=None):
        return P.package(self.root, self.evidence, self.inventory_path, depfile, self.base / name, strip_command=self.strip)

    def reject(self, label, action):
        with self.assertRaisesRegex(P.PackageError, label):
            action()

    def test_bundle_is_deterministic_and_has_no_test_apk_or_private_paths(self):
        first = self.package("one-bundle")
        for p in self.root.rglob("*.txt"):
            os.utime(p, (123456, 123456))
        second = self.package("two-bundle")
        self.assertEqual(first, second)
        expected = {self.apk.name, self.aar.name, "source.tar.gz", "manifest.json", "sbom.cdx.json"}
        self.assertEqual({p.name for p in (self.base / "one-bundle").iterdir()}, expected)
        for name in expected:
            self.assertEqual((self.base / "one-bundle" / name).read_bytes(), (self.base / "two-bundle" / name).read_bytes())
        self.assertFalse(first["test_apk"]["included"])
        for name in ("manifest.json", "sbom.cdx.json"):
            text = (self.base / "one-bundle" / name).read_text()
            self.assertNotIn(str(self.base), text)
            self.assertNotIn("/home/", text)
            self.assertNotIn("private_fixture.yaml", text)
        with tarfile.open(self.base / "one-bundle/source.tar.gz") as archive:
            names = archive.getnames()
            self.assertEqual(names, sorted(names))
            self.assertIn("ui/flutter/test/goldens/screen.png", names)
            self.assertNotIn("ui/flutter/test/failures/screen.png", names)
            self.assertTrue(all(m.mtime == m.uid == m.gid == 0 and m.isfile() for m in archive))
        sbom = json.loads((self.base / "one-bundle/sbom.cdx.json").read_text())
        self.assertEqual(sbom["specVersion"], "1.6")
        self.assertEqual(sbom["compositions"][0]["aggregate"], "incomplete")
        self.assertFalse(any(c["name"] == "dev_only" for c in sbom["components"]))
        module = next(c for c in sbom["components"] if c["name"] == "example.org/module")
        self.assertNotIn("hashes", module)
        self.assertTrue(any(p["value"] == "h1:YWJjZA==" for p in module["properties"]))
        platform = next(c for c in sbom["components"] if c["name"] == "platform")
        self.assertEqual(platform["scope"], "excluded")

    def test_changed_source_or_artifact_evidence_is_not_refreshed(self):
        before = self.evidence.read_bytes()
        (self.root / "ui/flutter/lib/main.dart").write_text("changed\n")
        self.reject("current_build_evidence_mismatch_rebuild_candidate", lambda: self.package())
        self.assertEqual(self.evidence.read_bytes(), before)
        self.assertFalse((self.base / "bundle").exists())

    def test_inventory_artifact_hash_graph_and_version_are_required(self):
        for mutation in ("artifact", "graph", "source", "release", "target_platform", "wrong_engine"):
            inventory = copy.deepcopy(self.inventory)
            if mutation == "artifact": inventory["components"][2]["artifacts"][0]["sha256"] = "0" * 64
            if mutation == "graph": inventory["dependencies"][0]["dependsOn"] = []
            if mutation == "source": inventory["source_sha256"] = "0" * 64
            if mutation == "release": inventory["build_type"] = "release"
            if mutation == "target_platform": inventory["target_platform"] = "android-x64"
            if mutation == "wrong_engine":
                inventory["components"].append({"id": "maven:io.flutter:x86_64_debug:1.0", "kind": "resolution-metadata", "name": "x86_64_debug",
                                                "group": "io.flutter", "version": "1.0", "artifacts": []})
            self.inventory_path.write_bytes(P.canonical(inventory))
            with self.assertRaises(P.PackageError): self.package(mutation)
            self.assertFalse((self.base / mutation).exists())

    def test_kernel_matching_never_uses_mtime_and_ambiguous_inputs_fail(self):
        self.assertEqual(P.choose_depfile(self.root, self.apk), self.depfile)
        same = self.dep("same", self.inputs)
        self.assertIn(P.choose_depfile(self.root, self.apk), (self.depfile, same))
        extra = self.package_cache / "runtime_package/lib/extra.dart"
        extra.write_text("extra\n")
        other = self.dep("other", self.inputs + [extra])
        self.reject("ambiguous_matching", lambda: P.choose_depfile(self.root, self.apk))
        self.assertEqual(P.choose_depfile(self.root, self.apk, self.depfile), self.depfile)
        (other.parent / "app.dill").write_bytes(b"unmatched")
        self.reject("kernel_apk_mismatch", lambda: P.choose_depfile(self.root, self.apk, other))

    def test_source_links_signing_material_and_unsafe_names_are_rejected(self):
        for bad in ("../escape", "/absolute", "a/../b", "a//b", "a\\b", "./relative"):
            self.reject("unsafe_public_name", lambda: P.safe_name(bad))
        link = self.root / "scripts/symbolic"
        link.symlink_to(self.root / "go.mod")
        with self.assertRaises(P.evidence.BuildEvidenceError): self.package("symbolic")
        link.unlink()
        (self.root / "scripts/release.jks").write_bytes(b"signing material")
        self.reject("excluded_private", lambda: self.package("signing"))

    def test_output_is_new_outside_source_and_atomic_race_cannot_overwrite(self):
        self.reject("outside_repository", lambda: P.package(self.root, self.evidence, self.inventory_path, None, self.root / "tmp/bundle"))
        existing = self.base / "existing"
        existing.mkdir(); (existing / "user.txt").write_text("keep")
        self.reject("outside_repository", lambda: self.package("existing"))
        original = P.publish_no_replace
        def collision(stage, out):
            out.mkdir(); (out / "user.txt").write_text("keep")
            original(stage, out)
        with mock.patch.object(P, "publish_no_replace", side_effect=collision):
            self.reject("output_already_exists", lambda: self.package("raced"))
        self.assertEqual((self.base / "raced/user.txt").read_text(), "keep")

    def test_mutation_during_archive_or_unbundled_go_replace_fails_without_output(self):
        original = P.archive_source
        def mutate(root, rows, target):
            original(root, rows, target)
            (root / "README.md").write_text("changed while archiving")
        with mock.patch.object(P, "archive_source", side_effect=mutate):
            self.reject("source_changed", lambda: self.package("changed"))
        self.assertFalse((self.base / "changed").exists())
        self.info["Deps"][0]["Replace"]["Path"] = str(self.base / "unbundled")
        self.reject("unbundled_local_go_replace", lambda: P.go_inventory(self.aar, "arm64-v8a", self.root, P.source_snapshot(self.root)))

    def test_missing_lock_or_wrong_native_buildinfo_fails_closed(self):
        self.info["Settings"][1]["Value"] = "linux"
        self.reject("go_buildinfo_android_abi", lambda: self.package("wrong-go"))
        self.info["Settings"][1]["Value"] = "android"
        (self.root / "ui/flutter/pubspec.lock").write_text("packages: {}\n")
        self.reject("missing_lock_identity", lambda: P.flutter_inventory(self.depfile, self.apk, self.root))

    def refresh_evidence(self):
        self.build = P.evidence.current_manifest(root=self.root, aar_abi="arm64-v8a", target_platform="android-arm64",
            split_per_abi=True, aar=self.aar, app_apk=self.apk, test_apk=self.test)
        P.evidence.write_evidence(self.evidence, self.build)
        self.inventory["apk_sha256"] = self.build["app_apk_sha256"]
        self.inventory["source_sha256"] = self.build["source_sha256"]
        self.inventory_path.write_bytes(P.canonical(self.inventory))

    def test_binary_hash_joins_reject_stale_embedded_go_or_flutter_engine(self):
        self.zip(self.apk, {"lib/arm64-v8a/libgojni.so": b"stale Go library", "lib/arm64-v8a/libflutter.so": self.engine,
                            "assets/flutter_assets/kernel_blob.bin": self.kernel})
        self.refresh_evidence()
        self.reject("native_payload_does_not_match_exact_strip_unneeded", lambda: self.package("stale-go"))
        self.zip(self.apk, {"lib/arm64-v8a/libgojni.so": self.library, "lib/arm64-v8a/libflutter.so": b"stale Flutter engine",
                            "assets/flutter_assets/kernel_blob.bin": self.kernel})
        self.refresh_evidence()
        self.reject("native_payload_does_not_match_exact_strip_unneeded", lambda: self.package("stale-engine"))

    def test_only_exact_controlled_strip_transform_can_join_changed_payloads(self):
        receipt = P.native_payload_join(b"unstripped:actual runtime", b"actual runtime", self.strip)
        self.assertEqual(receipt["transform"], "llvm-strip --strip-unneeded")
        self.assertEqual(receipt["tool"]["sha256"], P.hash_file(self.strip)["sha256"])
        self.assertEqual(receipt["tool"]["version"], "21.0.0git")
        self.assertEqual(receipt["input_sha256"], P.digest(b"unstripped:actual runtime"))
        self.assertEqual(receipt["output_sha256"], P.digest(b"actual runtime"))
        self.reject("exact_strip_unneeded", lambda: P.native_payload_join(b"unstripped:actual runtime", b"tampered", self.strip))
        with mock.patch.dict(os.environ, {}, clear=True):
            self.reject("strip_tool_required", lambda: P.native_payload_join(b"unstripped:actual runtime", b"actual runtime"))
        with mock.patch.object(P.subprocess, "run", side_effect=subprocess.CalledProcessError(1, "controlled-strip")):
            self.reject("native_strip_transform_failed", lambda: P.native_payload_join(b"unstripped:a", b"a", self.strip))
        self.assertEqual(P.native_payload_join(b"same", b"same")["transform"], "identity")

    def test_actual_compiled_dev_package_is_observed_without_claiming_unused_dev_runtime(self):
        depfile = self.dep("dev-compiled", self.inputs + [self.package_cache / "dev_only/lib/test.dart"])
        inventory, _ = P.flutter_inventory(depfile, self.apk, self.root)
        dev = next(row for row in inventory["packages"] if row["name"] == "dev_only")
        self.assertEqual(dev["dependency"], "direct dev")
        self.assertEqual(len(dev["inputs"]), 1)


if __name__ == "__main__":
    unittest.main()
