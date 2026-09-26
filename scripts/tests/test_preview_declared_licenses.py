"""Pure SBOM declaration controls; never signing, device or legal acceptance."""
import json
import copy
import hashlib
from pathlib import Path
import xml.etree.ElementTree as ET
import unittest
from unittest import mock

from scripts import package_preview_candidate as P


class PreviewDeclaredLicensesTest(unittest.TestCase):
    full_source = "a" * 64

    def evidence_rows(self):
        # Independent literal fixture transcribed from the independently recorded license text identities plus the staged notice,
        # not copied from P._DECLARED_LICENSES at test runtime.
        return [
            {"path": "LICENSE", "sha256": "3972dc9744f6499f0f9b2dbf76696f2ae7ad8af9b23dde66d6af86c9dfb36986", "size": 35149},
            {"path": "THIRD_PARTY_NOTICES.md", "sha256": "4231e1e7e59ccdafcdcd6825686fc88c3d890e3c1936da61930209c20cdb0bcb", "size": 53764},
            {"path": "ui/flutter/assets/legal/OKHTTP_LICENSE.txt", "sha256": "cfc7749b96f63bd31c3c42b5c471bf756814053e847c10f3eb003417bc523d30", "size": 11358},
            {"path": "ui/flutter/assets/legal/OKIO_LICENSE.txt", "sha256": "cfc7749b96f63bd31c3c42b5c471bf756814053e847c10f3eb003417bc523d30", "size": 11358},
            {"path": "ui/flutter/assets/legal/QUIC_GO_LICENSE.txt", "sha256": "77d0b7b53e8abb84cf4dd3f9945a7fdf27044240d2e8023966a721a9a46fe96e", "size": 1091},
            {"path": "ui/flutter/assets/legal/GO_SQLITE3_LICENSE.txt", "sha256": "8929c89a593807bf0c042272adc7301376a661050876bd702ebdd36cd7c55d2b", "size": 1068},
            {"path": "ui/flutter/assets/legal/JULIANDAY_LICENSE.txt", "sha256": "38ae43959daf953a393a585b2988672cb65a5a541aca0d0be5e72595a0a16883", "size": 1068},
            {"path": "ui/flutter/assets/legal/GOFRS_UUID_LICENSE.txt", "sha256": "92a328e1d5f3269b42e2ce32b4494eafdb3132f204a911c5c95cf3d8465490e4", "size": 1082},
            {"path": "ui/flutter/assets/legal/MAVEN_WORK_RUNTIME_2.11.2.pom", "sha256": "f0703497ea0c6cf4c3b242ef9baa6d8cc28c194563f95340e57f0eff4ae29ee4", "size": 5195},
            {"path": "ui/flutter/assets/legal/MAVEN_ROOM_RUNTIME_ANDROID_2.7.0.pom", "sha256": "f592f541a9c19e506ab2b033d589a6124887aff58156ceb747db4cae4f1e83b0", "size": 7516},
            {"path": "ui/flutter/assets/legal/ANDROIDX_WORK_ROOM_LICENSE.json", "sha256": "4ee854ecaf2912094ebec750438ee0d6fe41983394573ed947e1e6dbf7a4a571", "size": 11422},
            {"path": "ui/flutter/assets/legal/GO_KRYPTO_LICENSE.json", "sha256": "4d5f03483a3dd0a7e91b56fee48d05f5a55ff564e6ad3d65cc51f5d1c86b099f", "size": 1986},
            {"path": "ui/flutter/assets/legal/BROTLI_LICENSE.json", "sha256": "acb88c9503d96187f1ebb574b21b302fa6249942dae6f95a76a4fe520f725edf", "size": 1993},
            {"path": "ui/flutter/assets/legal/AJG_FORM_LICENSE.json", "sha256": "645fc6714c73da26dc71720ac5fbd7ddc5b5e40f37ab99f721cc3c1d4653ecdc", "size": 2365},
            {"path": "ui/flutter/assets/legal/GENERIC_LIST_GO_LICENSE.json", "sha256": "c56f30ac6c7ede4014b50c43b4328c5f50e97b3b53aef1310eb9d6782a2f1bb9", "size": 2415},
            {"path": "ui/flutter/assets/legal/BODGIT_PLUMBING_LICENSE.json", "sha256": "9fa2a3311c243f382b3c1e49aa5e6fea44ecc5b1fd6bd74c2a64d494a8ca4fdb", "size": 2427},
            {"path": "ui/flutter/assets/legal/BODGIT_WINDOWS_LICENSE.json", "sha256": "e7c318151e6599da1792563bfb3af1a09df18c1612250b387ea587696cd5b58c", "size": 2423},
            {'path': 'ui/flutter/assets/legal/MAVEN_ANNOTATION_JVM_1.9.1.pom', 'sha256': '89b99c218d60019316b50aab79816707bc21696c896a030e1b1ae038961bcb8e', 'size': 1826},
            {'path': 'ui/flutter/assets/legal/MAVEN_EXIFINTERFACE_1.4.1.pom', 'sha256': '944e867584e20748613cc7610bd5fa10a968cc98cb59fdfdb863e9f0201df289', 'size': 2004},
            {'path': 'ui/flutter/assets/legal/MAVEN_ROOM_COMMON_JVM_2.7.0.pom', 'sha256': '8ea01b5d78a7eee5697975ab5d0ef5b8aad1f9566dc915b1807858f6b9270be8', 'size': 4795},
            {'path': 'ui/flutter/assets/legal/MAVEN_SQLITE_ANDROID_2.5.0.pom', 'sha256': 'e5dc07ce1a335bcd127c3d04b594dd2a83f61887a5e933327373866cc4edbf30', 'size': 3184},
            {'path': 'ui/flutter/assets/legal/MAVEN_SQLITE_FRAMEWORK_ANDROID_2.5.0.pom', 'sha256': '8d1f2657347e05d7145990bdc84d091a296a2ce1eccc007c25e71ebaef02ceec', 'size': 3434},
            {'path': 'ui/flutter/assets/legal/ANDROIDX_FIVE_ARTIFACT_LICENSES.json', 'sha256': 'ee758c0336e9729bbfd12e2fbf7dcd8d1745c06090fad58b1f8d029b1846f3f6', 'size': 16761},
        {'path': 'ui/flutter/assets/legal/MAVEN_androidx.activity_activity_1.8.1.pom',
  'sha256': 'c0ccbb0f6bd3f3a4fe338811dd8aee19b4919f4197613ee801bf33dd6dd702d7',
  'size': 4131},
 {'path': 'ui/flutter/assets/legal/MAVEN_androidx.annotation_annotation-experimental_1.4.1.pom',
  'sha256': 'fe57b228417f4d7c677903dc61fb4a7cf993d603499de26d8d8113e477cc4f1b',
  'size': 2031},
 {'path': 'ui/flutter/assets/legal/MAVEN_androidx.arch.core_core-common_2.2.0.pom',
  'sha256': '1e17d4af8d6425be2a69f8af4d654a87e0456259a9eef1542869bcb023547e28',
  'size': 1704},
 {'path': 'ui/flutter/assets/legal/MAVEN_androidx.arch.core_core-runtime_2.2.0.pom',
  'sha256': '0f953706598140d9d8735cdd5aeb1fa35933f4e2f31c0bf3eb81a053a4c8c1a5',
  'size': 1920},
 {'path': 'ui/flutter/assets/legal/MAVEN_androidx.collection_collection-jvm_1.4.2.pom',
  'sha256': 'adbb379e2b160f08e63e341ad04bbcc7033f6d868ec51ac11e4334642a4e39ef',
  'size': 2414},
 {'path': 'ui/flutter/assets/legal/MAVEN_androidx.concurrent_concurrent-futures-ktx_1.1.0.pom',
  'sha256': 'c903f8f51e3f4ea5e7e1f0a6fe3be873c357221227d103d08d7fd042f4b7570c',
  'size': 2143},
 {'path': 'ui/flutter/assets/legal/MAVEN_androidx.concurrent_concurrent-futures_1.1.0.pom',
  'sha256': '748a34eb5d13d19d187adecaea82667fded5f1b0b98a655e13ed2e4a8b3d8ae6',
  'size': 1888},
 {'path': 'ui/flutter/assets/legal/MAVEN_androidx.core_core-ktx_1.13.1.pom',
  'sha256': '31cc345b8c6cdd2046dcf67872df8a8cb4f44ea0cade4df80002caa7e3b71809',
  'size': 2450},
 {'path': 'ui/flutter/assets/legal/MAVEN_androidx.core_core_1.13.1.pom',
  'sha256': '527abfa5a8d6af748b37e1c0162d1633a2d5ea4387b0205a8b436b6214ba1cf6',
  'size': 3654},
 {'path': 'ui/flutter/assets/legal/MAVEN_androidx.customview_customview_1.0.0.pom',
  'sha256': 'ce9e47b87184f5bd5e139e9becd5b26476d42d78c31bf2fdedc37acb41b9ad49',
  'size': 1795},
 {'path': 'ui/flutter/assets/legal/MAVEN_androidx.fragment_fragment_1.7.1.pom',
  'sha256': '18bbbd3a53f8c1f026be496a847d9607ae06da9cb0f85f47f702fd27e2bd3906',
  'size': 5439},
 {'path': 'ui/flutter/assets/legal/MAVEN_androidx.interpolator_interpolator_1.0.0.pom',
  'sha256': '0ddc07cc39699f48ecd9ec894b5830c0f09e22e82959294edf37217224c88b7b',
  'size': 1608},
 {'path': 'ui/flutter/assets/legal/MAVEN_androidx.lifecycle_lifecycle-common-java8_2.7.0.pom',
  'sha256': 'c29de269fca03230d0fb5ebf9c9560950b9f9bcd540ed7fcf85c08beca1afddb',
  'size': 5246},
 {'path': 'ui/flutter/assets/legal/MAVEN_androidx.lifecycle_lifecycle-common_2.7.0.pom',
  'sha256': '8a7c2448917f84fa6793dfe8563b49c96562d6e86eed19c642ef300d5cd16bc0',
  'size': 5939},
 {'path': 'ui/flutter/assets/legal/MAVEN_androidx.lifecycle_lifecycle-livedata-core-ktx_2.7.0.pom',
  'sha256': '67502b56b0695b2c2a1c8ff2b93ebd23b6c3d0c214f1ea3b96211eca98960fc4',
  'size': 5316},
 {'path': 'ui/flutter/assets/legal/MAVEN_androidx.lifecycle_lifecycle-livedata-core_2.7.0.pom',
  'sha256': 'd8e8a0ccedc798db560c637df432159cb05ec3ad18f9b8f6648f59bd4580acd6',
  'size': 5651},
 {'path': 'ui/flutter/assets/legal/MAVEN_androidx.lifecycle_lifecycle-livedata_2.7.0.pom',
  'sha256': '69885fd126b6866da760421636cb31cbf0fc5195f9962f45b9775c2d18496fc8',
  'size': 6091},
 {'path': 'ui/flutter/assets/legal/MAVEN_androidx.lifecycle_lifecycle-process_2.7.0.pom',
  'sha256': '7b07a80cb709396b69b071ea1a9177846ed699b4b44bebb1f9bad8bbbf21a23d',
  'size': 5664},
 {'path': 'ui/flutter/assets/legal/MAVEN_androidx.lifecycle_lifecycle-runtime_2.7.0.pom',
  'sha256': 'fec5849eef5069ae19f0c6270d76421485f461f1025c90277b05ddd713c7e365',
  'size': 6038},
 {'path': 'ui/flutter/assets/legal/MAVEN_androidx.lifecycle_lifecycle-service_2.7.0.pom',
  'sha256': '0d4b166e5e33ce701ba163347d15538d4306d06d94f437767fb605a8c647df4a',
  'size': 5275},
 {'path': 'ui/flutter/assets/legal/MAVEN_androidx.lifecycle_lifecycle-viewmodel-savedstate_2.7.0.pom',
  'sha256': 'df0107a734b53080a2847bfabbf8e127958b765f6d5a0d5e028281af3964623f',
  'size': 6300},
 {'path': 'ui/flutter/assets/legal/MAVEN_androidx.lifecycle_lifecycle-viewmodel_2.7.0.pom',
  'sha256': '700f289173adcd0c6144da0c692c4e40b0a83af5a1392c544da982f4aabbd48e',
  'size': 5248},
 {'path': 'ui/flutter/assets/legal/MAVEN_androidx.loader_loader_1.0.0.pom',
  'sha256': 'c978d550808b47434aa49a63164110a50b55b0bcc6160a93a2e37d5110df8c5e',
  'size': 2207},
 {'path': 'ui/flutter/assets/legal/MAVEN_androidx.profileinstaller_profileinstaller_1.3.1.pom',
  'sha256': '08263eb70a814a7cb26d11d3a83825f84c29f3e4b59f9134724e0e02e2bbd768',
  'size': 2418},
 {'path': 'ui/flutter/assets/legal/MAVEN_androidx.savedstate_savedstate_1.2.1.pom',
  'sha256': '0d33bc285df1e12f22780f1624a6f0b38ea2a6181b0955ec6641caf620c50cbf',
  'size': 2549},
 {'path': 'ui/flutter/assets/legal/MAVEN_androidx.startup_startup-runtime_1.1.1.pom',
  'sha256': 'f4114b5c6859bb1bc3caf281cb6d6f25998fa7f7292c64ceaea74a93210e746b',
  'size': 1949},
 {'path': 'ui/flutter/assets/legal/MAVEN_androidx.tracing_tracing-ktx_1.2.0.pom',
  'sha256': '8958b5a0153c1a82cb133703d3d11155898738280a354e92ca1817d7ca6f4cb7',
  'size': 2200},
 {'path': 'ui/flutter/assets/legal/MAVEN_androidx.tracing_tracing_1.2.0.pom',
  'sha256': 'f34bec4eb58871d31002901377108aaa1ebfe77fa6d882b8b86200b158e26ea1',
  'size': 1968},
 {'path': 'ui/flutter/assets/legal/MAVEN_androidx.versionedparcelable_versionedparcelable_1.1.1.pom',
  'sha256': '5f51e65873ca612de3838fa90d2ee95b8d040efd31b9c390a19bf94d615cdb2f',
  'size': 1643},
 {'path': 'ui/flutter/assets/legal/MAVEN_androidx.viewpager_viewpager_1.0.0.pom',
  'sha256': '1f72f836339d03c6eb013f65075e76ca87075a577578eb4f95f74a3a5d253128',
  'size': 1997},
 {'path': 'ui/flutter/assets/legal/MAVEN_androidx.window.extensions.core_core_1.0.0.pom',
  'sha256': 'ec7573c61c1f9f510f6e5bcad2683b4dcb401fee75426c0f57b41490836791c8',
  'size': 1997},
 {'path': 'ui/flutter/assets/legal/MAVEN_androidx.window_window-java_1.2.0.pom',
  'sha256': '73570afdc9db596396a92beefe4de5d22afac7eab112c4ab30737bb7f884a1fd',
  'size': 3305},
 {'path': 'ui/flutter/assets/legal/MAVEN_androidx.window_window_1.2.0.pom',
  'sha256': '280c00e2495e1d5749b1c0ab59fc728a2964ccb33f5e11880857ee2efe4ec15b',
  'size': 3753},
 {'path': 'ui/flutter/assets/legal/MAVEN_com.getkeepsafe.relinker_relinker_1.4.5.pom',
  'sha256': '099e4e007b80700c25190b81ac7b256f42b04f1e829dbd0673f0c415e9613426',
  'size': 1615},
 {'path': 'ui/flutter/assets/legal/MAVEN_org.jetbrains.kotlin_kotlin-stdlib-jdk7_1.9.10.pom',
  'sha256': 'c7fa67c7961320b89d85a3ca59a2e18c2c65850845595dcae4b46af6945edcd5',
  'size': 1389},
 {'path': 'ui/flutter/assets/legal/MAVEN_org.jetbrains.kotlin_kotlin-stdlib-jdk8_1.9.10.pom',
  'sha256': '5f4b94dd3065a7764c37fa15de2ad6d81f40d59f8cb33f17d181c6384fb7a72e',
  'size': 1581},
 {'path': 'ui/flutter/assets/legal/MAVEN_org.jetbrains.kotlin_kotlin-stdlib_2.3.20.pom',
  'sha256': 'c83c02d9a7e2e954730491c33c2f1dc03c27662e27b566ec2b44d2d018639b98',
  'size': 2301},
 {'path': 'ui/flutter/assets/legal/MAVEN_org.jetbrains.kotlinx_kotlinx-coroutines-android_1.9.0.pom',
  'sha256': 'be86020cd5b93b8a68ca43185a049b9b0baa345fd1be1fdaa014fdaef92d6e7c',
  'size': 2220},
 {'path': 'ui/flutter/assets/legal/MAVEN_org.jetbrains.kotlinx_kotlinx-coroutines-core-jvm_1.9.0.pom',
  'sha256': '19c4889941b3aa098bd57cc64f02f9adacc654d571a12a956de4b5bb148c6499',
  'size': 2195},
 {'path': 'ui/flutter/assets/legal/MAVEN_org.jetbrains_annotations_23.0.0.pom',
  'sha256': 'c9490f655132328df2cfbcfdf743f53fc3916d6c1d10437175a6ca6e3a67771c',
  'size': 1354},
 {'path': 'ui/flutter/assets/legal/MAVEN_org.jspecify_jspecify_1.0.0.pom',
  'sha256': 'cdab929a3b95211f43d2090c5e2d0dfe8465960e378bc32b35841dab324433a6',
  'size': 1511},
 {'path': 'ui/flutter/assets/legal/MAVEN_DIRECT_PUBLISHER_DECLARATIONS.json',
  'sha256': 'ef149736ee41474bd8ff79deb763f06946a58d968647c8cdbe8f6d70ba71ca25',
  'size': 39459},
        ]

    def app(self):
        return {"type": "application", "bom-ref": "app", "name": "NetPilot", "version": "0.1.1",
                "properties": P.properties({"full_source_sha256": self.full_source, "legal_review": "incomplete"})}

    def core(self):
        return {"type": "library", "bom-ref": "go:github.com/seanbao/netpilot@v0.0.0-00010101000000-000000000000",
                "name": "github.com/seanbao/netpilot", "version": "v0.0.0-00010101000000-000000000000", "scope": "required",
                "properties": P.properties({"go:local_source": ".", "go:source_tree_manifest_sha256": self.full_source})}

    def maven(self, group="com.squareup.okio", name="okio-jvm", version="3.6.0", scope="required"):
        return {"type": "library", "bom-ref": "maven:" + ":".join((group, name, version)), "group": group,
                "name": name, "version": version, "purl": "pkg:maven/" + group + "/" + name + "@" + version,
                "scope": scope, "properties": P.properties({"gradle:kind": "resolution-metadata" if scope == "excluded" else "module"})}

    def values(self, component):
        return {p["name"]: p["value"] for p in component["properties"]}

    def apply(self, component, rows=None):
        P.apply_local_declared_licenses(self.app(), [component], self.evidence_rows() if rows is None else rows, self.full_source)
        return component

    # Independent exact current artifact facts, not copied from the registry at runtime.
    published_maven = (
        ("androidx.work", "work-runtime", "2.11.2", "work-runtime-2.11.2.aar",
         "7ed55d308f72d274bad72b224d568f70ae82b968de40aea31465688fb5c08d5c", 1915957,
         "ui/flutter/assets/legal/MAVEN_WORK_RUNTIME_2.11.2.pom"),
        ("androidx.room", "room-runtime-android", "2.7.0", "room-runtime-release.aar",
         "8310b9ba101646bd78f9dd65a5c8ae8c82171bcfa8341fc646893c9e8cc9a850", 593135,
         "ui/flutter/assets/legal/MAVEN_ROOM_RUNTIME_ANDROID_2.7.0.pom"),
    )

    def published_component(self, row):
        group, name, version, filename, sha256, size, _ = row
        component = self.maven(group, name, version)
        component["hashes"] = [{"alg": "SHA-256", "content": sha256}]
        component["properties"] = P.properties({"gradle:kind": "module", "gradle:artifacts": json.dumps(
            [{"name": filename, "sha256": sha256, "size": size}], sort_keys=True, separators=(",", ":"))})
        return component

    def test_two_publisher_POM_and_artifact_declarations_use_only_complete_frozen_evidence(self):
        for row in self.published_maven:
            with self.subTest(component=row[1]), \
                 mock.patch.object(P, "hash_file", side_effect=AssertionError("unexpected new cache/file I/O")), \
                 mock.patch.object(P.subprocess, "run", side_effect=AssertionError("unexpected tool invocation")):
                component = self.apply(self.published_component(row))
                self.assertEqual(component["licenses"], [{"expression": "Apache-2.0", "acknowledgement": "declared"}])
                values = self.values(component)
                self.assertEqual(values["netpilot:license_review"], "unknown")
                self.assertEqual(values["netpilot:license:review_unknown_reason"], "legal_review_not_completed")
                self.assertIn("embedded/transitive", values["netpilot:license:declaration_scope"])
                self.assertEqual({record["path"] for record in json.loads(values["netpilot:license:evidence"])},
                    {"THIRD_PARTY_NOTICES.md", row[6], "ui/flutter/assets/legal/ANDROIDX_WORK_ROOM_LICENSE.json", "ui/flutter/assets/legal/OKHTTP_LICENSE.txt"})
                binding = json.loads(values["netpilot:license:maven_artifact_binding"])
                self.assertEqual(binding["purl"], component["purl"])
                self.assertEqual(binding["artifacts"], [{"name": row[3], "sha256": row[4], "size": row[5]}])
                self.assertEqual(binding["full_source_sha256"], self.full_source)

    def test_published_Maven_identity_or_actual_artifact_drift_stays_unknown(self):
        for row in self.published_maven:
            for field in ("group", "name", "version", "type", "bom-ref", "purl", "hash", "artifact_name", "artifact_size", "artifact_sha", "extra_artifact", "kind", "missing_artifacts"):
                component = self.published_component(row)
                if field in ("group", "name", "version", "type", "bom-ref", "purl"):
                    component[field] = "wrong"
                elif field == "hash":
                    component["hashes"][0]["content"] = "0" * 64
                else:
                    values = self.values(component)
                    artifacts = json.loads(values["netpilot:gradle:artifacts"])
                    if field == "kind":
                        values["netpilot:gradle:kind"] = "resolution-metadata"
                    elif field == "missing_artifacts":
                        del values["netpilot:gradle:artifacts"]
                    else:
                        if field == "extra_artifact":
                            artifacts.append(dict(artifacts[0]))
                        else:
                            key = {"artifact_name": "name", "artifact_size": "size", "artifact_sha": "sha256"}[field]
                            artifacts[0][key] = 1 if key == "size" else "wrong"
                        values["netpilot:gradle:artifacts"] = json.dumps(artifacts, sort_keys=True, separators=(",", ":"))
                    component["properties"] = [{"name": key, "value": value} for key, value in values.items()]
                with self.subTest(component=row[1], field=field):
                    self.apply(component)
                    self.assertNotIn("licenses", component)
                    self.assertEqual(self.values(component)["netpilot:license_review"], "unknown")
        # An adjacent exact AndroidX component is not licensed by a namespace rule.
        component = self.apply(self.maven("androidx.activity", "activity", "1.8.2"))
        self.assertNotIn("licenses", component)

    def test_each_published_statement_terms_and_notice_must_match_original_source_bytes(self):
        for row in self.published_maven:
            for path in (row[6], "ui/flutter/assets/legal/ANDROIDX_WORK_ROOM_LICENSE.json", "ui/flutter/assets/legal/OKHTTP_LICENSE.txt", "THIRD_PARTY_NOTICES.md"):
                for field in ("missing", "sha256", "size"):
                    rows = self.evidence_rows()
                    record = next(value for value in rows if value["path"] == path)
                    if field == "missing":
                        rows.remove(record)
                    else:
                        record[field] = "0" * 64 if field == "sha256" else 1
                    with self.subTest(component=row[1], path=path, field=field):
                        component = self.apply(self.published_component(row), rows)
                        self.assertNotIn("licenses", component)
                        self.assertEqual(self.values(component)["netpilot:license_review"], "unknown")

    additional_exact_go_roots = (
        ('github.com/RyuaNerin/go-krypto', 'v1.3.0', 'h1:smavTzSMAx8iuVlGb4pEwl9MD2qicqMzuXR2QWp2/Pg=', 'ui/flutter/assets/legal/GO_KRYPTO_LICENSE.json', 'MIT'),
        ('github.com/andybalholm/brotli', 'v1.1.1', 'h1:PR2pgnyFznKEugtsUo0xLdDop5SKXd5Qf5ysW+7XdTA=', 'ui/flutter/assets/legal/BROTLI_LICENSE.json', 'MIT'),
        ('github.com/ajg/form', 'v1.7.1', 'h1:OsnBDzTkrWdrxvEnO68I72ZVGJGNaMwPhoAm0V+llgc=', 'ui/flutter/assets/legal/AJG_FORM_LICENSE.json', 'BSD-3-Clause'),
        ('github.com/bahlo/generic-list-go', 'v0.2.0', 'h1:5sz/EEAK+ls5wF+NeqDpk5+iNdMDXrh3z3nPnH1Wvgk=', 'ui/flutter/assets/legal/GENERIC_LIST_GO_LICENSE.json', 'BSD-3-Clause'),
        ('github.com/bodgit/plumbing', 'v1.3.0', 'h1:pf9Itz1JOQgn7vEOE7v7nlEfBykYqvUYioC61TwWCFU=', 'ui/flutter/assets/legal/BODGIT_PLUMBING_LICENSE.json', 'BSD-3-Clause'),
        ('github.com/bodgit/windows', 'v1.0.1', 'h1:tF7K6KOluPYygXa3Z2594zxlkbKPAOvqr97etrGNIz4=', 'ui/flutter/assets/legal/BODGIT_WINDOWS_LICENSE.json', 'BSD-3-Clause'),
    )

    def test_six_additional_exact_root_declarations_keep_review_unknown_without_IO(self):
        for identity in self.additional_exact_go_roots:
            with self.subTest(module=identity[0]), \
                 mock.patch.object(P, "hash_file", side_effect=AssertionError("unexpected cache/file I/O")), \
                 mock.patch.object(P.subprocess, "run", side_effect=AssertionError("unexpected tool invocation")):
                component=self.apply(self.go_module(identity[:4]))
                self.assertEqual(component["licenses"],[{"expression":identity[4],"acknowledgement":"declared"}])
                values=self.values(component)
                self.assertEqual(values["netpilot:license_review"],"unknown")
                self.assertEqual(values["netpilot:license:review_unknown_reason"],"legal_review_not_completed")
                self.assertEqual({row["path"] for row in json.loads(values["netpilot:license:evidence"])},
                                 {"THIRD_PARTY_NOTICES.md",identity[3]})
                self.assertEqual(json.loads(values["netpilot:license:go_module_binding"])["module_sum"],identity[2])

    def test_additional_roots_need_exact_case_version_PURL_native_h1_and_type(self):
        for identity in self.additional_exact_go_roots:
            for field in ("name","version","bom-ref","purl","type","sum","kind","native","missing_sum"):
                component=self.go_module(identity[:4])
                if field in ("sum","kind","native","missing_sum"):
                    values=self.values(component)
                    key={"sum":"netpilot:go:module_sum","kind":"netpilot:go:module_sum_kind",
                         "native":"netpilot:evidence","missing_sum":"netpilot:go:module_sum"}[field]
                    if field=="missing_sum":del values[key]
                    else:values[key]="wrong"
                    component["properties"]=[{"name":key,"value":value} for key,value in values.items()]
                else:component[field]="wrong"
                with self.subTest(module=identity[0],field=field):
                    self.apply(component);self.assertNotIn("licenses",component)
                    self.assertEqual(self.values(component)["netpilot:license_review"],"unknown")

    def test_additional_original_record_and_notice_bytes_are_mandatory(self):
        for identity in self.additional_exact_go_roots:
            for path in (identity[3],"THIRD_PARTY_NOTICES.md"):
                for field in ("missing","sha256","size"):
                    rows=self.evidence_rows();record=next(row for row in rows if row["path"]==path)
                    if field=="missing":rows.remove(record)
                    else:record[field]="0"*64 if field=="sha256" else 1
                    with self.subTest(module=identity[0],path=path,field=field):
                        component=self.apply(self.go_module(identity[:4]),rows)
                        self.assertNotIn("licenses",component)
                        self.assertEqual(self.values(component)["netpilot:license_review"],"unknown")

    go_modules = (
        ("github.com/metacubex/quic-go", "v0.59.1-0.20260606115121-0662b57ad5bf", "h1:WvIp5pF+LLZwg0I6555eMVlKFrLrqQqPKob6XW6niyo=", "ui/flutter/assets/legal/QUIC_GO_LICENSE.txt"),
        ("github.com/ncruces/go-sqlite3", "v0.34.3", "h1:DYN5fylZd9C28Rgmo6ie8vbv1SB9/Ddy0kVBTEzM9nk=", "ui/flutter/assets/legal/GO_SQLITE3_LICENSE.txt"),
        ("github.com/ncruces/julianday", "v1.0.0", "h1:fH0OKwa7NWvniGQtxdJRxAgkBMolni2BjDHaWTxqt7M=", "ui/flutter/assets/legal/JULIANDAY_LICENSE.txt"),
        ("github.com/gofrs/uuid/v5", "v5.4.0", "h1:EfbpCTjqMuGyq5ZJwxqzn3Cbr2d0rUZU7v5ycAk/e/0=", "ui/flutter/assets/legal/GOFRS_UUID_LICENSE.txt"),
    )

    def go_module(self, identity):
        name, version, module_sum, _ = identity
        return {"type": "library", "bom-ref": "go:"+name+"@"+version, "name": name, "version": version,
                "purl": "pkg:golang/"+name+"@"+version, "scope": "required",
                "properties": P.properties({"evidence": "actual-aar-libgojni-buildinfo",
                    "go:module_sum_kind": "go-directory-checksum-not-file-sha256", "go:module_sum": module_sum})}

    def test_exact_go_module_declarations_use_frozen_rows_only(self):
        for identity in self.go_modules:
            with self.subTest(module=identity[0]), \
                 mock.patch.object(P, "hash_file", side_effect=AssertionError("unexpected new file I/O")), \
                 mock.patch.object(P.subprocess, "run", side_effect=AssertionError("unexpected tool invocation")):
                component = self.apply(self.go_module(identity))
                self.assertEqual(component["licenses"], [{"expression": "MIT", "acknowledgement": "declared"}])
                values = self.values(component)
                self.assertEqual(values["netpilot:license_review"], "unknown")
                self.assertEqual(values["netpilot:license:review_unknown_reason"], "legal_review_not_completed")
                binding = json.loads(values["netpilot:license:go_module_binding"])
                self.assertEqual(binding["module_sum"], identity[2])
                self.assertEqual(binding["full_source_sha256"], self.full_source)
                evidence = json.loads(values["netpilot:license:evidence"])
                self.assertEqual({r["path"] for r in evidence}, {"THIRD_PARTY_NOTICES.md", identity[3]})

    def test_go_identity_mismatch_or_missing_native_sum_stays_unknown(self):
        for identity in self.go_modules:
            for field in ("name", "version", "bom-ref", "purl", "type", "sum", "kind", "native", "missing_sum"):
                with self.subTest(module=identity[0], field=field):
                    component = self.go_module(identity)
                    if field in ("sum", "kind", "native", "missing_sum"):
                        values = {p["name"]: p["value"] for p in component["properties"]}
                        key = {"sum": "netpilot:go:module_sum", "kind": "netpilot:go:module_sum_kind",
                               "native": "netpilot:evidence", "missing_sum": "netpilot:go:module_sum"}[field]
                        if field == "missing_sum":
                            del values[key]
                        else:
                            values[key] = "wrong"
                        component["properties"] = [{"name": k, "value": v} for k, v in values.items()]
                    else:
                        component[field] = "wrong"
                    self.apply(component)
                    self.assertNotIn("licenses", component)
                    self.assertEqual(self.values(component)["netpilot:license:declaration_status"], "unknown")

    def test_go_missing_or_changed_frozen_license_text_stays_unknown(self):
        for identity in self.go_modules:
            for field in ("missing", "sha256", "size"):
                with self.subTest(module=identity[0], field=field):
                    rows = self.evidence_rows()
                    row = next(r for r in rows if r["path"] == identity[3])
                    if field == "missing":
                        rows.remove(row)
                    else:
                        row[field] = "0"*64 if field == "sha256" else 1
                    component = self.apply(self.go_module(identity), rows)
                    self.assertNotIn("licenses", component)
                    self.assertEqual(self.values(component)["netpilot:license_review"], "unknown")

    def test_existing_three_declarations_include_pinned_evidence(self):
        app = self.app()
        components = [self.core(), self.maven("com.squareup.okhttp3", "okhttp", "4.12.0"), self.maven(),
                      self.maven(name="okio", scope="excluded")]
        P.apply_local_declared_licenses(app, components, self.evidence_rows(), self.full_source)
        expected_evidence = {row["path"]: row for row in self.evidence_rows()}
        for component, expression in zip([app, *components], ["GPL-3.0-only", "GPL-3.0-only", "Apache-2.0", "Apache-2.0", "Apache-2.0"]):
            self.assertEqual(component["licenses"], [{"expression": expression, "acknowledgement": "declared"}])
            values = self.values(component)
            self.assertEqual(values["netpilot:license_review"], "unknown")
            self.assertEqual(values["netpilot:license:review_unknown_reason"], "legal_review_not_completed")
            records = json.loads(values["netpilot:license:evidence"])
            self.assertTrue(all(record["sha256"] and record["path"] and record["size"] > 0 for record in records))
            self.assertFalse(any(record["path"].startswith("/") for record in records))
            for record in records:
                self.assertEqual({key: record[key] for key in ("path", "sha256", "size")}, expected_evidence[record["path"]])
        self.assertEqual(components[-1]["scope"], "excluded")

    def test_mismatched_version_group_name_or_purl_does_not_inherit_license(self):
        different_purl = self.maven()
        different_purl["purl"] = "pkg:maven/org.example/okio-jvm@3.6.0"
        cases = (("version", self.maven(version="3.6.1")), ("group", self.maven(group="org.example")),
                 ("name", self.maven(name="okio-copy")), ("purl", different_purl))
        for key, component in cases:
            with self.subTest(key=key):
                self.apply(component)
                self.assertNotIn("licenses", component)
                self.assertEqual(self.values(component)["netpilot:license:unknown_reason"], "no_exact_component_declaration_in_reviewed_local_registry")

    def test_missing_or_changed_evidence_stays_unknown(self):
        for field in ("missing", "sha256", "size"):
            with self.subTest(field=field):
                rows = self.evidence_rows()
                row = next(r for r in rows if r["path"] == "ui/flutter/assets/legal/OKIO_LICENSE.txt")
                if field == "missing":
                    rows.remove(row)
                else:
                    row[field] = "0" * 64 if field == "sha256" else 1
                component = self.apply(self.maven(), rows)
                self.assertNotIn("licenses", component)
                self.assertEqual(self.values(component)["netpilot:license:unknown_reason"],
                                 "registered_evidence_missing_from_source_snapshot" if field == "missing" else "registered_evidence_identity_changed")

    def test_external_or_different_local_core_does_not_inherit_project_license(self):
        for field, value in (("go:local_source", "external"), ("go:source_tree_manifest_sha256", "b" * 64)):
            with self.subTest(field=field):
                component = self.core()
                component["properties"] = P.properties({"go:local_source": ".", "go:source_tree_manifest_sha256": self.full_source, field: value})
                self.apply(component)
                self.assertNotIn("licenses", component)

    def test_runtime_and_unreviewed_component_have_truthful_scoped_reasons_without_io(self):
        runtime = {"type": "framework", "bom-ref": "go:runtime", "name": "Go runtime", "version": "go1.26.8"}
        other = {"type": "library", "bom-ref": "go:example.org/unknown@v1.0.0", "name": "example.org/unknown", "version": "v1.0.0"}
        with mock.patch.object(P, "hash_file", side_effect=AssertionError("unexpected new file I/O")), \
             mock.patch.object(P.subprocess, "run", side_effect=AssertionError("unexpected tool invocation")):
            P.apply_local_declared_licenses(self.app(), [runtime, other], self.evidence_rows(), self.full_source)
        self.assertNotIn("licenses", runtime)
        self.assertEqual(self.values(runtime)["netpilot:license:unknown_reason"], "matching_go_runtime_license_evidence_not_registered")
        self.assertNotIn("licenses", other)
        self.assertEqual(self.values(other)["netpilot:license:unknown_reason"], "no_exact_component_declaration_in_reviewed_local_registry")

    def test_make_sbom_keeps_global_release_states_incomplete(self):
        build = {"app_apk_sha256": "1" * 64, "aar_sha256": "2" * 64, "aar_abi": "arm64-v8a",
                 "target_platform": "android-arm64", "source_sha256": "3" * 64}
        apk = {"version_name": "0.1.1", "version_code": 8185, "application_id": "app.netpilot.android"}
        go = {"version": "go1.26.8", "library_sha256": "4" * 64, "modules": []}
        flutter = {"packages": [], "unattributed_input_count": 0}
        native = {"go_jni": {"output_sha256": "5" * 64}}
        aar_ref = "file:sha256:" + build["aar_sha256"]
        gradle = [{"id": aar_ref, "kind": "file", "name": "netpilot-standard-arm64-v8a.aar",
                   "artifacts": [{"name": "netpilot-standard-arm64-v8a.aar", "sha256": build["aar_sha256"], "size": 1}]}]
        graph = {"app": [aar_ref], aar_ref: []}
        sbom = P.make_sbom(build, apk, gradle, graph, go, flutter, self.full_source, native, source_rows=self.evidence_rows())
        self.assertEqual(sbom["metadata"]["component"]["licenses"], [{"expression": "GPL-3.0-only", "acknowledgement": "declared"}])
        self.assertEqual(self.values(sbom)["netpilot:legal_review"], "incomplete")
        self.assertEqual(self.values(sbom)["netpilot:release_ready"], "false")
        self.assertEqual(sbom["compositions"][0]["aggregate"], "incomplete")

    def test_order_is_deterministic_and_preexisting_declaration_is_not_overwritten(self):
        a, b = self.maven(), self.maven()
        rows = self.evidence_rows()
        self.apply(a, rows)
        self.apply(b, list(reversed(rows)))
        self.assertEqual(P.canonical(a), P.canonical(b))
        b["licenses"] = [{"expression": "MIT", "acknowledgement": "declared"}]
        with self.assertRaisesRegex(P.PackageError, "unexpected_preexisting_license_declaration"):
            self.apply(b)

    exact_five_maven = (('androidx.annotation',
  'annotation-jvm',
  '1.9.1',
  'annotation-jvm-1.9.1.jar',
  '1e343917ebf27ba96fe4dc52b1cad7fd32b738fbc6355bb6cd5b3b305d7212d0',
  60577,
  'ui/flutter/assets/legal/MAVEN_ANNOTATION_JVM_1.9.1.pom'),
 ('androidx.exifinterface',
  'exifinterface',
  '1.4.1',
  'exifinterface-1.4.1.aar',
  '17e17a6b86bb54074d3a7ecfa695ab920eaff4cf667a8371ed82e377580cfcf6',
  75523,
  'ui/flutter/assets/legal/MAVEN_EXIFINTERFACE_1.4.1.pom'),
 ('androidx.room',
  'room-common-jvm',
  '2.7.0',
  'room-common-jvm-2.7.0.jar',
  'b2a00b88c8b8d810d07ecbdf92fdff47db7f0ea884efe5c31cda7a526c9b1ae5',
  63047,
  'ui/flutter/assets/legal/MAVEN_ROOM_COMMON_JVM_2.7.0.pom'),
 ('androidx.sqlite',
  'sqlite-android',
  '2.5.0',
  'sqlite-release.aar',
  '2b02be3aed8d2994021afe072185af94e29422ffe8066df88868efaca1161ef0',
  39449,
  'ui/flutter/assets/legal/MAVEN_SQLITE_ANDROID_2.5.0.pom'),
 ('androidx.sqlite',
  'sqlite-framework-android',
  '2.5.0',
  'sqlite-framework-release.aar',
  '850de703d95b91f504774981a90fa829799cdfc9eab203692d24a0c40d7e71e7',
  50435,
  'ui/flutter/assets/legal/MAVEN_SQLITE_FRAMEWORK_ANDROID_2.5.0.pom'))

    def test_five_new_exact_POM_and_artifact_terms_declarations_remain_review_unknown(self):
        for row in self.exact_five_maven:
            with self.subTest(component=row[1]), mock.patch.object(P, "hash_file", side_effect=AssertionError("no cache IO")), mock.patch.object(P.subprocess, "run", side_effect=AssertionError("no tool")):
                component=self.apply(self.published_component(row)); values=self.values(component)
                self.assertEqual(component["licenses"],[{"expression":"Apache-2.0","acknowledgement":"declared"}])
                self.assertEqual(values["netpilot:license_review"],"unknown")
                self.assertIn("embedded/transitive",values["netpilot:license:declaration_scope"])
                self.assertEqual({r["path"] for r in json.loads(values["netpilot:license:evidence"])},{"THIRD_PARTY_NOTICES.md",row[6],"ui/flutter/assets/legal/ANDROIDX_FIVE_ARTIFACT_LICENSES.json"})
                self.assertEqual(json.loads(values["netpilot:license:maven_artifact_binding"])["artifacts"],[{"name":row[3],"sha256":row[4],"size":row[5]}])

    def test_five_new_require_exact_GAV_PURL_actual_artifact_and_no_adjacent_inheritance(self):
        for row in self.exact_five_maven:
            for field in ("group","name","version","purl","bom-ref","type","artifact_name","artifact_sha","artifact_size","extra_artifact","missing_artifacts","hash","kind"):
                component=self.published_component(row)
                if field in ("group","name","version","purl","bom-ref","type"): component[field]="adjacent"
                elif field=="hash": component["hashes"][0]["content"]="0"*64
                else:
                    values=self.values(component);artifacts=json.loads(values["netpilot:gradle:artifacts"])
                    if field=="missing_artifacts":del values["netpilot:gradle:artifacts"]
                    elif field=="kind":values["netpilot:gradle:kind"]="resolution-metadata"
                    else:
                        if field=="extra_artifact":artifacts.append(dict(artifacts[0]))
                        else:artifacts[0][{"artifact_name":"name","artifact_sha":"sha256","artifact_size":"size"}[field]]=1 if field=="artifact_size" else "wrong"
                        values["netpilot:gradle:artifacts"]=json.dumps(artifacts,sort_keys=True,separators=(",",":"))
                    component["properties"]=[{"name":k,"value":v} for k,v in values.items()]
                with self.subTest(module=row[1],field=field):
                    self.apply(component);self.assertNotIn("licenses",component);self.assertEqual(self.values(component)["netpilot:license_review"],"unknown")
        for gav in (("androidx.annotation","annotation","1.9.1"),("androidx.sqlite","sqlite-framework","2.5.0"),("androidx.room","room-common-jvm","2.7.1")):
            self.assertNotIn("licenses",self.apply(self.maven(*gav)))

    def test_five_new_POM_terms_and_notice_missing_or_changed_never_declare(self):
        for row in self.exact_five_maven:
            for path in (row[6],"ui/flutter/assets/legal/ANDROIDX_FIVE_ARTIFACT_LICENSES.json","THIRD_PARTY_NOTICES.md"):
                for field in ("missing","sha256","size"):
                    source=self.evidence_rows();record=next(r for r in source if r["path"]==path)
                    if field=="missing":source.remove(record)
                    else:record[field]="0"*64 if field=="sha256" else 1
                    with self.subTest(module=row[1],path=path,field=field):
                        self.assertNotIn("licenses",self.apply(self.published_component(row),source))


class DirectMavenPublisherDeclarationsTest(unittest.TestCase):
    full_source = PreviewDeclaredLicensesTest.full_source
    evidence_rows = PreviewDeclaredLicensesTest.evidence_rows
    app = PreviewDeclaredLicensesTest.app
    maven = PreviewDeclaredLicensesTest.maven
    values = PreviewDeclaredLicensesTest.values
    apply = PreviewDeclaredLicensesTest.apply
    # These fixtures come from retained publisher POM bytes and the independently
    # frozen actual8198 SBOM, not P._DECLARED_* or generated registry metadata.
    fixture_path = Path(__file__).with_name("maven_direct_pom_facts.json")
    direct_facts = json.loads(fixture_path.read_bytes())
    unknown_facts = json.loads(fixture_path.with_name("maven_direct_pom_unknown_facts.json").read_bytes())

    def test_all_41_direct_publisher_declarations_use_exact_artifacts_without_new_IO(self):
        self.assertEqual(len(self.direct_facts), 41)
        for fact in self.direct_facts:
            component = copy.deepcopy(fact["component"])
            with self.subTest(component=component["bom-ref"]), \
                 mock.patch("builtins.open", side_effect=AssertionError("no new file IO")), \
                 mock.patch.object(Path, "read_bytes", side_effect=AssertionError("no new file IO")), \
                 mock.patch.object(Path, "read_text", side_effect=AssertionError("no new file IO")), \
                 mock.patch.object(P, "hash_file", side_effect=AssertionError("no new cache IO")), \
                 mock.patch.object(P.subprocess, "run", side_effect=AssertionError("no tools")):
                self.apply(component)
            self.assertEqual(component["licenses"], [{"expression": "Apache-2.0", "acknowledgement": "declared"}])
            values = self.values(component)
            self.assertEqual(values["netpilot:license_review"], "unknown")
            self.assertEqual(values["netpilot:license:review_unknown_reason"], "legal_review_not_completed")
            self.assertNotIn("artifact license terms", values["netpilot:license:declaration_scope"])
            self.assertIn("separately retained", values["netpilot:license:declaration_scope"])
            records = json.loads(values["netpilot:license:evidence"])
            self.assertEqual({r["path"] for r in records}, {"THIRD_PARTY_NOTICES.md", fact["pom_path"],
                "ui/flutter/assets/legal/MAVEN_DIRECT_PUBLISHER_DECLARATIONS.json", "ui/flutter/assets/legal/OKHTTP_LICENSE.txt"})
            binding = json.loads(values["netpilot:license:maven_artifact_binding"])
            self.assertEqual(binding["purl"], fact["component"]["purl"])
            self.assertEqual(binding["bom-ref"], fact["component"]["bom-ref"])
            self.assertEqual(binding["artifacts"], fact["artifacts"])
            self.assertEqual(binding["full_source_sha256"], self.full_source)

    def test_direct_publisher_declarations_reject_foreign_component_and_artifact_identity(self):
        for fact in self.direct_facts:
            for mutation in ("group", "name", "version", "type", "bom-ref", "purl", "kind", "missing_artifacts",
                             "artifact_name", "artifact_sha256", "artifact_size", "artifact_count", "hashes"):
                component = copy.deepcopy(fact["component"])
                if mutation in ("group", "name", "version", "type", "bom-ref", "purl"):
                    component[mutation] = "adjacent-or-foreign"
                elif mutation == "hashes":
                    component["hashes"] = [{"alg": "SHA-256", "content": "0" * 64}]
                else:
                    values = self.values(component)
                    if mutation == "kind":
                        values["netpilot:gradle:kind"] = "resolution-metadata"
                    elif mutation == "missing_artifacts":
                        del values["netpilot:gradle:artifacts"]
                    else:
                        artifacts = json.loads(values["netpilot:gradle:artifacts"])
                        if mutation == "artifact_count":
                            # Removing duplicate descriptors is also a different selected binding.
                            if len(artifacts) == 2: artifacts.pop()
                            else: artifacts.append(dict(artifacts[0]))
                        else:
                            key = mutation.removeprefix("artifact_")
                            artifacts[0][key] = 1 if key == "size" else "foreign"
                        values["netpilot:gradle:artifacts"] = json.dumps(artifacts, sort_keys=True, separators=(",", ":"))
                    component["properties"] = [{"name": key, "value": value} for key, value in values.items()]
                with self.subTest(component=fact["component"]["bom-ref"], mutation=mutation):
                    self.apply(component)
                    self.assertNotIn("licenses", component)
                    self.assertEqual(self.values(component)["netpilot:license_review"], "unknown")

    def test_every_direct_POM_shared_binding_notice_and_terms_identity_is_required(self):
        for fact in self.direct_facts:
            for path in (fact["pom_path"], "THIRD_PARTY_NOTICES.md", "ui/flutter/assets/legal/OKHTTP_LICENSE.txt",
                         "ui/flutter/assets/legal/MAVEN_DIRECT_PUBLISHER_DECLARATIONS.json"):
                for mutation in ("missing", "sha256", "size"):
                    rows = self.evidence_rows()
                    record = next(row for row in rows if row["path"] == path)
                    if mutation == "missing": rows.remove(record)
                    else: record[mutation] = "0" * 64 if mutation == "sha256" else 1
                    with self.subTest(component=fact["component"]["bom-ref"], path=path, mutation=mutation):
                        component = self.apply(copy.deepcopy(fact["component"]), rows)
                        self.assertNotIn("licenses", component)
                        self.assertEqual(self.values(component)["netpilot:license:unknown_reason"],
                            "registered_evidence_missing_from_source_snapshot" if mutation == "missing" else "registered_evidence_identity_changed")
                        self.assertEqual(self.values(component)["netpilot:license_review"], "unknown")

    def test_nine_metadata_only_and_four_non_direct_Maven_nodes_remain_unknown(self):
        self.assertEqual(len(self.unknown_facts), 13)
        self.assertEqual(sum(self.values(c)["netpilot:gradle:kind"] == "resolution-metadata" for c in self.unknown_facts), 9)
        for original in self.unknown_facts:
            with self.subTest(component=original["bom-ref"]):
                component = self.apply(copy.deepcopy(original))
                self.assertNotIn("licenses", component)
                self.assertEqual(self.values(component)["netpilot:license:declaration_status"], "unknown")
                self.assertEqual(self.values(component)["netpilot:license_review"], "unknown")

    def test_retained_source_binding_matches_independent_POM_GAV_and_selected_artifact_facts(self):
        repository = Path(P.__file__).resolve().parents[1]
        record = json.loads((repository / "ui/flutter/assets/legal/MAVEN_DIRECT_PUBLISHER_DECLARATIONS.json").read_bytes())
        self.assertEqual(record["declared_expression"], "Apache-2.0")
        self.assertEqual(record["legal_review"], "unknown")
        self.assertFalse(record["rights_or_compatibility_approval"])
        self.assertFalse(record["embedded_or_transitive_coverage_claimed"])
        self.assertEqual(len(record["artifact_bindings"]), 41)
        source_bindings = {b["bom-ref"]: b for b in record["artifact_bindings"]}
        ns = {"m": "http://maven.apache.org/POM/4.0.0"}
        for fact in self.direct_facts:
            component = fact["component"]
            binding = source_bindings[component["bom-ref"]]
            self.assertEqual(binding["purl"], component["purl"])
            self.assertEqual(binding["artifacts"], fact["artifacts"])
            pom = binding["direct_publisher_pom"]
            self.assertEqual((pom["path"], pom["sha256"], pom["size"]),
                             (fact["pom_path"], fact["pom_sha256"], fact["pom_size"]))
            raw = (repository / fact["pom_path"]).read_bytes()
            self.assertEqual((hashlib.sha256(raw).hexdigest(), len(raw)), (fact["pom_sha256"], fact["pom_size"]))
            root = ET.fromstring(raw)
            self.assertEqual(tuple(root.findtext("m:" + tag, namespaces=ns) for tag in ("groupId", "artifactId", "version")),
                             tuple(component[k] for k in ("group", "name", "version")))
            statements = [{child.tag.split("}")[-1]: (child.text or "").strip() for child in license_node}
                          for license_node in root.findall("m:licenses/m:license", ns)]
            self.assertEqual(statements, fact["direct_statements"])
            self.assertEqual(pom["direct_license_statements"], fact["direct_statements"])
            self.assertEqual(len(statements), 1)
            self.assertIn(statements[0]["url"], ("http://www.apache.org/licenses/LICENSE-2.0.txt", "https://www.apache.org/licenses/LICENSE-2.0.txt"))
        terms = record["standard_license_text"]
        raw = (repository / terms["path"]).read_bytes()
        self.assertEqual((hashlib.sha256(raw).hexdigest(), len(raw)),
                         ("cfc7749b96f63bd31c3c42b5c471bf756814053e847c10f3eb003417bc523d30", 11358))


if __name__ == "__main__":
    unittest.main()
