from pathlib import Path
import shutil
import tempfile
import unittest

from scripts.check_repository_hygiene import check, check_android_navigation_theme


REPOSITORY = Path(__file__).resolve().parents[2]


class RepositoryHygieneTest(unittest.TestCase):
    def test_current_repository_is_distributable_preview_source(self) -> None:
        self.assertEqual([], check(REPOSITORY))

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
