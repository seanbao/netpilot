import unittest

from scripts.android_confirm_miui_usb_install import confirmation_tap


def hierarchy(*nodes: str) -> str:
    return "<hierarchy>" + "".join(nodes) + "</hierarchy>"


TITLE = '<node text="USB安装提示" />'
QUESTION = '<node text="正在通过USB安装此应用，是否继续?" />'
BUTTON = (
    '<node text="继续安装" resource-id="android:id/button2" '
    'package="com.miui.securitycenter" clickable="true" enabled="true" '
    'bounds="[80,2120][520,2210]" />'
)


class MiuiUsbInstallConfirmationTest(unittest.TestCase):
    def test_accepts_only_the_exact_enabled_security_center_button(self) -> None:
        self.assertEqual((300, 2165), confirmation_tap(hierarchy(TITLE, QUESTION, BUTTON)))

    def test_rejects_ambiguous_or_untrusted_dialogs(self) -> None:
        cases = (
            "not xml",
            hierarchy(QUESTION, BUTTON),
            hierarchy(TITLE, BUTTON),
            hierarchy(TITLE, QUESTION, BUTTON, BUTTON),
            hierarchy(TITLE, QUESTION, BUTTON.replace('clickable="true"', 'clickable="false"')),
            hierarchy(TITLE, QUESTION, BUTTON.replace("com.miui.securitycenter", "example.other")),
            hierarchy(TITLE, QUESTION, BUTTON.replace("[80,2120][520,2210]", "invalid")),
        )
        for value in cases:
            with self.subTest(value=value):
                self.assertIsNone(confirmation_tap(value))


if __name__ == "__main__":
    unittest.main()
