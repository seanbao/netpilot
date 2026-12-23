from pathlib import Path
import shutil
import subprocess
import tempfile
import unittest

from scripts.check_repository_hygiene import (
    check,
    check_android_navigation_theme,
    check_document_links,
    contains_local_home_path,
)


REPOSITORY = Path(__file__).resolve().parents[2]


class RepositoryHygieneTest(unittest.TestCase):
    def test_current_repository_is_distributable_preview_source(self) -> None:
        self.assertEqual([], check(REPOSITORY))

    def test_documentation_distinguishes_home_module_from_private_paths(self) -> None:
        self.assertFalse(contains_local_home_path("[Map](lib/home/home_route_atlas.dart)"))
        for example in ("/home/test/project", "cd /home/test", "file:///home/test", "路径/home/test"):
            self.assertTrue(contains_local_home_path(example), example)

    def test_document_links_follow_pages_images_and_translated_sections(self) -> None:
        with tempfile.TemporaryDirectory() as folder:
            root = Path(folder)
            docs = root / "docs"
            docs.mkdir()
            page = docs / "guide.md"
            page.write_text("## 4.3 复测条件？\n## First steps\n", encoding="utf-8")
            image = docs / "map zh.webp"
            image.touch()
            readme = root / "README.md"
            readme.write_text(
                "# Quick start\n[Intro](#quick-start)\n"
                "[授权](docs/guide.md#43-复测条件)\n"
                "[English](docs/guide.md#first-steps)\n"
                "[![地图](docs/map%20zh.webp)](docs/guide.md)\n"
                "<img src='docs/map%20zh.webp' />\n"
                "[Release](https://example.org/app)\n"
                "```md\n[not a link](example-only)\n```\n",
                encoding="utf-8",
            )
            self.assertEqual([], check_document_links(root, [readme]))
            image.unlink()
            page.write_text("## Other section\n", encoding="utf-8")
            problems = check_document_links(root, [readme])
            self.assertEqual(2, sum("invalid local link" in p.detail for p in problems))
            self.assertEqual(2, sum("unknown section" in p.detail for p in problems))
            self.assertTrue(all(p.path == "README.md" for p in problems))
            page.write_text("[outside](../../)\n[home](../README.md)\n", encoding="utf-8")
            self.assertEqual(1, len(check_document_links(root, [page])))

    @unittest.skipUnless(shutil.which("git"), "Git is required to evaluate ignore rules")
    def test_git_ignores_local_files_without_hiding_build_inputs(self) -> None:
        private = {
            "release-env.sh", "signing/release.jks.bak", "key.properties",
            "ui/flutter/android/key.properties", "ui/flutter/android/local.properties",
            "ui/flutter/.private/profile.yaml", "phone.local.yaml.txt", "compiled.yaml",
            "netpilot-backup-1700000000000.txt", "data/netpilot-state.json.prev",
            "data/netpilot-runtime-history.sqlite3-wal", "NetPilot.apk.idsig",
            "ui/flutter/android/app/libs/.netpilot-aar.123456/netpilot-sources.jar",
        }
        public = {
            ".env.example", ".env.sample", "fixtures/mihomo/basic.yaml",
            "ui/flutter/pubspec.lock", "ui/flutter/android/gradle.properties",
            "ui/flutter/android/gradle/wrapper/gradle-wrapper.jar",
            "ui/flutter/test/goldens/aerogrid_live_wide.png",
        }
        with tempfile.TemporaryDirectory() as directory:
            root = Path(directory)
            subprocess.run(["git", "init", "--quiet", "--template="], cwd=root, check=True)
            for folder in (".", "ui/flutter", "ui/flutter/android"):
                (root / folder).mkdir(parents=True, exist_ok=True)
                shutil.copyfile(REPOSITORY / folder / ".gitignore", root / folder / ".gitignore")
            result = subprocess.run(
                ["git", "-c", "core.excludesFile=/dev/null", "check-ignore", "--no-index", "--stdin"],
                cwd=root, input="\n".join(sorted(private | public)) + "\n",
                text=True, capture_output=True, check=True,
            )
            self.assertEqual(private, set(result.stdout.splitlines()))

    def test_navigation_theme_rejects_version_contrast_and_inheritance_drift(self) -> None:
        mutations = (
            ("values/styles.xml", '<style name="LaunchTheme" parent="@style/BaseLaunchTheme" />',
             '<style name="LaunchTheme" parent="@style/BaseLaunchTheme"><item name="android:windowLightNavigationBar">true</item></style>'),
            ("values/styles.xml", 'android:navigationBarColor">@color/netpilot_brand_deep',
             'android:navigationBarColor">@color/netpilot_canvas'),
            ("values/styles.xml", 'android:windowLightStatusBar">true', 'android:windowLightStatusBar">false'),
            ("values-v27/styles.xml", '<item name="android:windowLightNavigationBar">true</item>',
             '<item name="android:windowLightNavigationBar">false</item>'),
            ("values-v27/styles.xml", 'parent="@style/BaseLaunchTheme"',
             'parent="@android:style/Theme.Light.NoTitleBar"'),
            ("values-v27/styles.xml", "@color/netpilot_canvas", "@color/netpilot_brand_deep"),
            ("values/colors.xml", "#FFF7F8FB", "#FF203149"),
        )
        for filename, old, new in mutations:
            with self.subTest(filename=filename, old=old), tempfile.TemporaryDirectory() as directory:
                root = Path(directory)
                resources = root / "ui/flutter/android/app/src/main/res"
                for resource in ("values/styles.xml", "values/colors.xml", "values-v27/styles.xml"):
                    target = resources / resource
                    target.parent.mkdir(parents=True, exist_ok=True)
                    shutil.copyfile(REPOSITORY / "ui/flutter/android/app/src/main/res" / resource, target)
                self.assertEqual([], check_android_navigation_theme(root))
                target = resources / filename
                source = target.read_text(encoding="utf-8")
                self.assertIn(old, source)
                target.write_text(source.replace(old, new, 1), encoding="utf-8")
                self.assertNotEqual([], check_android_navigation_theme(root))

    def test_navigation_theme_requires_api_27_resource_override(self) -> None:
        with tempfile.TemporaryDirectory() as directory:
            self.assertNotEqual([], check_android_navigation_theme(Path(directory)))


if __name__ == "__main__":
    unittest.main()
