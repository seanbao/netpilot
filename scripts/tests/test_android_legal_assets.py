from pathlib import Path
import tempfile
import unittest
from unittest import mock
from zipfile import ZipFile
import gzip
import hashlib
import json
import re
import ast
import scripts.assert_android_legal_assets as source_guard

from scripts.assert_android_legal_assets import (
    AndroidLegalAssetVerificationError,
    LEGAL_ASSETS,
    verify_android_legal_assets,
)


class AndroidLegalAssetsTest(unittest.TestCase):
    additional_go_assets = (
        'GO_KRYPTO_LICENSE.json', 'BROTLI_LICENSE.json', 'AJG_FORM_LICENSE.json',
        'GENERIC_LIST_GO_LICENSE.json', 'BODGIT_PLUMBING_LICENSE.json', 'BODGIT_WINDOWS_LICENSE.json',
    )

    def test_checks_package_headings_in_compressed_flutter_notices(self):
        with tempfile.TemporaryDirectory() as temp:
            root = Path(temp)
            apk = self._fixture(root, mutation="missing_flutter_package")
            with self.assertRaisesRegex(AndroidLegalAssetVerificationError, "missing Flutter package notices: protobuf"):
                verify_android_legal_assets(apk, root)

    def test_native_inventory_rejects_another_version_even_when_notice_text_is_present(self):
        inventory = {"go_version": "go1.26.8", "components": [{"path": "example.org/module", "version": "v1.0.0", "sum": "hash-a"}]}
        with tempfile.TemporaryDirectory() as directory:
            apk = Path(directory) / "example.apk"
            with ZipFile(apk, "w") as archive:
                archive.writestr("assets/flutter_assets/assets/legal/ANDROID_GO_NOTICES.json", json.dumps(inventory))
            with mock.patch.object(source_guard, "binary_components", return_value=inventory):
                source_guard.verify_android_native_notices(apk, "arm64-v8a")
            changed = {"version": "v1.0.1", "path": "example.org/module", "sum": "hash-b"}
            with mock.patch.object(source_guard, "binary_components", return_value={**inventory, "components": [changed]}):
                with self.assertRaisesRegex(AndroidLegalAssetVerificationError, "differs from the linked Android binary"):
                    source_guard.verify_android_native_notices(apk, "arm64-v8a")

    def test_all_six_original_records_are_real_assets_and_help_stream_is_consumed(self):
        repository=Path(source_guard.__file__).resolve().parents[1]
        entry_source=(repository/'ui/flutter/lib/app/module_root_license_entries.dart').read_text()
        app_source=(repository/'ui/flutter/lib/app/netpilot_app.dart').read_text()
        self.assertIn('LicenseRegistry.addLicense(() => netPilotBundledLicenseEntries(loadString));',app_source)
        self.assertNotIn('LicenseEntryWithLineBreaks(',app_source)
        for name in self.additional_go_assets:
            asset='assets/flutter_assets/assets/legal/'+name
            source='ui/flutter/assets/legal/'+name
            self.assertEqual(LEGAL_ASSETS[asset],source)
            self.assertIn("'assets/legal/"+name+"'",entry_source)
            record=json.loads((repository/source).read_bytes())
            original=record['original_text_utf8'].encode('utf-8')
            self.assertEqual(len(original),record['original_text_size_bytes'])
            self.assertEqual(hashlib.sha256(original).hexdigest(),record['original_text_sha256'])
            self.assertEqual(record['legal_review'],'unknown')
            self.assertFalse(record['rights_or_compatibility_approval'])

    def test_old_known_terms_and_both_publisher_records_are_exact_required_assets(self):
        repository=Path(source_guard.__file__).resolve().parents[1]
        entry_source=(repository/'ui/flutter/lib/app/module_root_license_entries.dart').read_text()
        expected={
            'QUIC_GO_LICENSE.txt':('77d0b7b53e8abb84cf4dd3f9945a7fdf27044240d2e8023966a721a9a46fe96e',1091),
            'GO_SQLITE3_LICENSE.txt':('8929c89a593807bf0c042272adc7301376a661050876bd702ebdd36cd7c55d2b',1068),
            'JULIANDAY_LICENSE.txt':('38ae43959daf953a393a585b2988672cb65a5a541aca0d0be5e72595a0a16883',1068),
            'GOFRS_UUID_LICENSE.txt':('92a328e1d5f3269b42e2ce32b4494eafdb3132f204a911c5c95cf3d8465490e4',1082),
            'OKHTTP_LICENSE.txt':('cfc7749b96f63bd31c3c42b5c471bf756814053e847c10f3eb003417bc523d30',11358),
            'OKIO_LICENSE.txt':('cfc7749b96f63bd31c3c42b5c471bf756814053e847c10f3eb003417bc523d30',11358),
            'ANDROIDX_WORK_ROOM_LICENSE.json':('4ee854ecaf2912094ebec750438ee0d6fe41983394573ed947e1e6dbf7a4a571',11422),
        }
        self.assertEqual(len(LEGAL_ASSETS),70)
        for name,(digest,size) in expected.items():
            source='ui/flutter/assets/legal/'+name
            self.assertEqual(LEGAL_ASSETS['assets/flutter_assets/assets/legal/'+name],source)
            original=(repository/source).read_bytes()
            self.assertEqual((hashlib.sha256(original).hexdigest(),len(original)),(digest,size))
            if name!='OKIO_LICENSE.txt':
                self.assertIn("'assets/legal/"+name+"'",entry_source)
                self.assertIn(digest,entry_source)
        for name in ('MAVEN_WORK_RUNTIME_2.11.2.pom','MAVEN_ROOM_RUNTIME_ANDROID_2.7.0.pom'):
            self.assertIn('assets/flutter_assets/assets/legal/'+name,LEGAL_ASSETS)
        record=json.loads((repository/'ui/flutter/assets/legal/ANDROIDX_WORK_ROOM_LICENSE.json').read_bytes())
        original=record['original_text_utf8'].encode('utf-8')
        self.assertEqual((hashlib.sha256(original).hexdigest(),len(original)),('809fa1ed21450f59827d1e9aec720bbc4b687434fa22283c6cb5dd82a47ab9c0',10175))
        self.assertEqual([x['purl'] for x in record['artifact_bindings']],['pkg:maven/androidx.work/work-runtime@2.11.2','pkg:maven/androidx.room/room-runtime-android@2.7.0'])
        for binding in record['artifact_bindings']:
            for key in ('purl','artifact_sha256','original_archive_member'):
                self.assertIn(binding[key],entry_source)

    def test_single_shared_stream_specs_pin_every_readable_original_asset(self):
        repository=Path(source_guard.__file__).resolve().parents[1]
        source=(repository/'ui/flutter/lib/app/module_root_license_entries.dart').read_text()
        rows=re.findall(r"BundledLicenseAsset\(\s*'([^']+)'\s*,\s*<String>\[(.*?)\]\s*,\s*'([0-9a-f]{64})'\s*,\s*([0-9]+)",source,re.S)
        self.assertEqual(len(rows),18)
        self.assertEqual(len({row[0] for row in rows}),18)
        packages=[]
        for asset,labels,digest,size in rows:
            original=(repository/'ui/flutter'/asset).read_bytes()
            self.assertEqual((hashlib.sha256(original).hexdigest(),len(original)),(digest,int(size)))
            self.assertIn('assets/flutter_assets/'+asset,LEGAL_ASSETS)
            packages.extend(re.findall(r"'([^']+)'",labels))
        self.assertEqual(len(packages),66)
        self.assertEqual(len(set(packages)),66)
        self.assertEqual(len([name for name in packages if name.startswith('com.squareup.')]),3)
        self.assertEqual(len([name for name in packages if name.startswith('androidx.')]),40)
        collector=ast.parse((repository/'scripts/package_preview_candidate.py').read_bytes())
        literals={node.targets[0].id:ast.literal_eval(node.value) for node in collector.body
                  if isinstance(node,ast.Assign) and len(node.targets)==1 and isinstance(node.targets[0],ast.Name)
                  and node.targets[0].id in ('_DECLARED_GO_LICENSES','_DECLARED_MAVEN_LICENSES')}
        go_names={name+'@'+version for name,version,kind,checksum in literals['_DECLARED_GO_LICENSES']}
        maven_names={':'.join(identity) for identity in literals['_DECLARED_MAVEN_LICENSES']}
        self.assertEqual({name.split(' (')[0] for name in packages if name.startswith('github.com/')},go_names)
        self.assertEqual({name.split(' (')[0] for name in packages if ':' in name.split(' (')[0]},maven_names)
        self.assertIn('for (final entry in netPilotBundledLicenseAssets)',source)
        self.assertIn('decodeBundledLicenseAsset(entry.path, encoded)',source)
        self.assertIn('_sameJson(metadata, expected)',source)

    def test_five_new_Maven_chains_share_reversible_terms_without_changing_old_AndroidX_record(self):
        repository=Path(source_guard.__file__).resolve().parents[1]
        record=json.loads((repository/"ui/flutter/assets/legal/ANDROIDX_FIVE_ARTIFACT_LICENSES.json").read_bytes())
        raw=record["original_text_utf8"].encode()
        self.assertEqual((hashlib.sha256(raw).hexdigest(),len(raw)),("809fa1ed21450f59827d1e9aec720bbc4b687434fa22283c6cb5dd82a47ab9c0",10175))
        self.assertEqual(len(record["artifact_bindings"]),5);self.assertEqual(record["legal_review"],"unknown");self.assertFalse(record["rights_or_compatibility_approval"])
        for b in record["artifact_bindings"]:
            p=repository/b["direct_publisher_pom"]["path"];pom=p.read_bytes()
            self.assertEqual((hashlib.sha256(pom).hexdigest(),len(pom)),(b["direct_publisher_pom"]["sha256"],b["direct_publisher_pom"]["size_bytes"]))
            self.assertIn("assets/flutter_assets/"+b["direct_publisher_pom"]["path"].removeprefix("ui/flutter/"),LEGAL_ASSETS)
        self.assertEqual(hashlib.sha256((repository/"ui/flutter/assets/legal/ANDROIDX_WORK_ROOM_LICENSE.json").read_bytes()).hexdigest(),"4ee854ecaf2912094ebec750438ee0d6fe41983394573ed947e1e6dbf7a4a571")

    def test_every_original_or_new_legal_asset_missing_changed_or_duplicate_is_rejected(self):
        for asset in LEGAL_ASSETS:
            for mutation in ('missing','changed','duplicate'):
                with self.subTest(asset=asset,mutation=mutation),tempfile.TemporaryDirectory() as directory:
                    root=Path(directory);apk=self._fixture(root)
                    with ZipFile(apk) as original:
                        contents={name:original.read(name) for name in original.namelist()}
                    if mutation=='missing':del contents[asset]
                    elif mutation=='changed':contents[asset]+=b'changed'
                    with ZipFile(apk,'w') as altered:
                        for name,payload in contents.items():altered.writestr(name,payload)
                        if mutation=='duplicate':
                            import warnings
                            with warnings.catch_warnings():
                                warnings.simplefilter('ignore',UserWarning)
                                altered.writestr(asset,contents[asset])
                    with self.assertRaises(AndroidLegalAssetVerificationError):
                        verify_android_legal_assets(apk,root)

    def test_each_new_module_asset_missing_or_changed_fails_the_actual_APK_guard(self):
        for name in self.additional_go_assets:
            asset='assets/flutter_assets/assets/legal/'+name
            for mutation in ('missing','changed'):
                with self.subTest(asset=name,mutation=mutation),tempfile.TemporaryDirectory() as directory:
                    root=Path(directory);apk=self._fixture(root)
                    with ZipFile(apk) as original:
                        contents={name:original.read(name) for name in original.namelist()}
                    if mutation=='missing':del contents[asset]
                    else:contents[asset]+=b'changed'
                    with ZipFile(apk,'w') as altered:
                        for entry,payload in contents.items():altered.writestr(entry,payload)
                    with self.assertRaises(AndroidLegalAssetVerificationError):
                        verify_android_legal_assets(apk,root)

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
            labels = set(source_guard.FLUTTER_NOTICE_PACKAGES)
            if mutation == "missing_flutter_package":
                labels.remove("protobuf")
            notices = "\n".join(sorted(labels)) + "\n\nOriginal license terms.\n"
            archive.writestr(source_guard.FLUTTER_NOTICES, gzip.compress(notices.encode()))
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
