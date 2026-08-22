from pathlib import Path
import unittest


ROOT = Path(__file__).resolve().parents[2]
MAKEFILE = ROOT / "Makefile"


class AndroidApi24Arm64MatrixTest(unittest.TestCase):
    def test_debug_x64_gate_builds_and_verifies_matching_single_abi_artifacts(self) -> None:
        makefile = MAKEFILE.read_text(encoding="utf-8")
        debug_target = makefile.split("apk-x64:\n", 1)[1].split(
            "\nverify-debug-apk-x64:",
            1,
        )[0]
        verify_target = makefile.split("verify-debug-apk-x64:\n", 1)[1].split(
            "\nverify-debug-gradle-apk-x64:",
            1,
        )[0]
        gradle_verify_target = makefile.split("verify-debug-gradle-apk-x64:\n", 1)[
            1
        ].split(
            "\ndebug-apk-arm64:",
            1,
        )[0]

        self.assertIn("$(MAKE) android-aar-x64", debug_target)
        self.assertIn("NETPILOT_ANDROID_AAR_ABI=x86_64", debug_target)
        self.assertIn("NETPILOT_ANDROID_AAR_VARIANT=standard", debug_target)
        self.assertIn("--debug --target-platform android-x64", debug_target)
        self.assertNotIn("--split-per-abi", debug_target)
        self.assertIn("$(MAKE) verify-debug-apk-x64", debug_target)
        self.assertIn("scripts/assert_android_debug_apk.py", verify_target)
        self.assertIn("$(ANDROID_DEBUG_X64_APK)", verify_target)
        self.assertIn("--expected-abi x86_64", verify_target)
        self.assertIn("--matching-apk", verify_target)
        self.assertIn("$(ANDROID_DEBUG_X64_GRADLE_APK)", verify_target)
        self.assertIn("scripts/assert_android_debug_apk.py", gradle_verify_target)
        self.assertIn("$(ANDROID_DEBUG_X64_GRADLE_APK)", gradle_verify_target)
        self.assertIn("--expected-abi x86_64", gradle_verify_target)
        self.assertNotIn("--matching-apk", gradle_verify_target)
        self.assertNotIn("$(ANDROID_DEBUG_X64_APK)", gradle_verify_target)
        variables = makefile.split("ANDROID_CONNECTED_RESULTS", 1)[0]
        self.assertIn("flutter-apk/app-debug.apk", variables)
        self.assertIn("outputs/apk/debug/app-debug.apk", variables)

    def test_debug_arm64_gate_builds_distinct_artifact_and_verifies_binary_contract(self) -> None:
        makefile = MAKEFILE.read_text(encoding="utf-8")
        debug_target = makefile.split("debug-apk-arm64:\n", 1)[1].split(
            "\nverify-debug-apk-arm64:",
            1,
        )[0]
        verify_target = makefile.split("verify-debug-apk-arm64:\n", 1)[1].split(
            "\nrelease-signing-env:",
            1,
        )[0]

        self.assertIn("$(MAKE) android-aar-arm64", debug_target)
        self.assertIn("NETPILOT_ANDROID_AAR_ABI=arm64-v8a", debug_target)
        self.assertIn("NETPILOT_ANDROID_AAR_VARIANT=standard", debug_target)
        self.assertIn("--debug --split-per-abi --target-platform android-arm64", debug_target)
        self.assertNotIn("release-apk", debug_target)
        self.assertNotIn("android/amd64", debug_target)
        self.assertNotIn("android-x64", debug_target)
        self.assertIn("scripts/assert_android_debug_apk.py", verify_target)
        self.assertIn("$(ANDROID_DEBUG_ARM64_APK)", verify_target)
        self.assertIn("--expected-abi arm64-v8a", verify_target)
        self.assertIn("--matching-apk", verify_target)
        self.assertIn("$(ANDROID_DEBUG_ARM64_GRADLE_APK)", verify_target)
        self.assertIn(
            "app-arm64-v8a-debug.apk",
            makefile.split("ANDROID_CONNECTED_RESULTS", 1)[0],
        )

    def test_debug_builds_prune_only_fixed_apk_outputs_before_packaging(self) -> None:
        makefile = MAKEFILE.read_text(encoding="utf-8")
        variables = makefile.split("ANDROID_CONNECTED_RESULTS", 1)[0]
        x64_target = makefile.split("apk-x64:\n", 1)[1].split(
            "\nverify-debug-apk-x64:",
            1,
        )[0]
        arm64_target = makefile.split("debug-apk-arm64:\n", 1)[1].split(
            "\nverify-debug-apk-arm64:",
            1,
        )[0]

        expected_variables = {
            "ANDROID_DEBUG_X64_BUILD_OUTPUTS": (
                "ui/flutter/build/app/outputs/flutter-apk/app-debug.apk",
                "ui/flutter/build/app/outputs/flutter-apk/app-debug.apk.sha1",
                "ui/flutter/build/app/outputs/apk/debug/app-debug.apk",
            ),
            "ANDROID_DEBUG_ARM64_BUILD_OUTPUTS": (
                "ui/flutter/build/app/outputs/flutter-apk/app-arm64-v8a-debug.apk",
                "ui/flutter/build/app/outputs/flutter-apk/app-arm64-v8a-debug.apk.sha1",
                "ui/flutter/build/app/outputs/apk/debug/app-arm64-v8a-debug.apk",
            ),
        }
        for variable, paths in expected_variables.items():
            self.assertIn(f"override {variable} :=", variables)
            for path in paths:
                self.assertIn(path, variables)

        for target, variable in (
            (x64_target, "ANDROID_DEBUG_X64_BUILD_OUTPUTS"),
            (arm64_target, "ANDROID_DEBUG_ARM64_BUILD_OUTPUTS"),
        ):
            cleanup = f"rm -f -- $({variable})"
            self.assertEqual(1, target.count(cleanup))
            self.assertLess(target.index(cleanup), target.index("flutter build apk"))

    def test_api24_connected_gate_rejects_implicit_device_and_x64_paths(self) -> None:
        makefile = MAKEFILE.read_text(encoding="utf-8")
        target = makefile.split("android-connected-test-api24-arm64:\n", 1)[1].split(
            "\nandroid-connected-contract:",
            1,
        )[0]

        self.assertIn("$(require-android-reset-scope)", target)
        self.assertIn("assert_android_device_contract.sh", target)
        self.assertIn("--expected-api 24", target)
        self.assertIn("--expected-abi arm64-v8a", target)
        self.assertIn("--out", target)
        self.assertIn("$(MAKE) debug-apk-arm64", target)
        apk_verifier = target.split("python3 scripts/assert_android_debug_apk.py", 1)[1].split(
            "| tee",
            1,
        )[0]
        self.assertIn("--expected-abi arm64-v8a", apk_verifier)
        self.assertIn("--matching-apk", apk_verifier)
        self.assertEqual(2, target.count("scripts/android-install-debug-test.sh"))
        self.assertIn("--aar-abi arm64-v8a", target)
        self.assertIn("--target-platform android-arm64", target)
        self.assertIn("--split-per-abi", target)
        self.assertIn("$(MAKE) android-connected-reset", target)
        self.assertLess(
            target.index("scripts/android-install-debug-test.sh"),
            target.index("$(MAKE) android-connected-reset"),
        )
        self.assertLess(
            target.index("$(MAKE) android-connected-reset"),
            target.index("connectedDebugAndroidTest"),
        )
        self.assertIn("assert_android_installed_apk_contract.sh", target)
        self.assertIn("installed-before.txt", target)
        self.assertIn("installed-after.txt", target)
        self.assertIn("--same-as", target)
        self.assertIn("$(ANDROID_API24_ARM64_DEVICE_EVIDENCE)", target)
        self.assertIn("connected-results", target)
        self.assertIn("android-connected-contract-api24", target)
        self.assertNotIn("android/amd64", target)
        self.assertNotIn("android-x64", target)
        self.assertNotIn("android-connected-test-x64", target)

    def test_x64_device_flows_verify_the_gradle_apk_before_reset_or_tests(self) -> None:
        makefile = MAKEFILE.read_text(encoding="utf-8")
        connected = makefile.split("android-connected-test-x64:\n", 1)[1].split(
            "\nandroid-connected-test-api24-arm64:",
            1,
        )[0]
        live_smoke = makefile.split("android-live-yaml-smoke-x64:\n", 1)[1].split(
            "\nandroid-verify-x64:",
            1,
        )[0]

        for target in (connected, live_smoke):
            self.assertEqual(1, target.count("$(MAKE) verify-debug-gradle-apk-x64"))
            self.assertIn("--aar-abi x86_64", target)
            self.assertIn("--target-platform android-x64", target)
        self.assertEqual(2, connected.count("scripts/android-install-debug-test.sh"))
        self.assertEqual(1, live_smoke.count("scripts/android-install-debug-test.sh"))

        self.assertLess(
            connected.index("scripts/android-install-debug-test.sh"),
            connected.index("$(MAKE) verify-debug-gradle-apk-x64"),
        )
        self.assertLess(
            connected.index("$(MAKE) verify-debug-gradle-apk-x64"),
            connected.index("$(MAKE) android-connected-reset"),
        )
        self.assertLess(
            connected.index("$(MAKE) verify-debug-gradle-apk-x64"),
            connected.index("connectedDebugAndroidTest"),
        )
        adb = 'adb -s "$$ANDROID_SERIAL"'
        self.assertLess(
            live_smoke.index("$(MAKE) verify-debug-gradle-apk-x64"),
            live_smoke.index(f"{adb} shell am instrument"),
        )
        self.assertIn(f"{adb} shell pm clear app.netpilot.android", live_smoke)
        self.assertIn(f"{adb} shell pm clear app.netpilot.android.test", live_smoke)
        self.assertLess(
            live_smoke.index(f"{adb} shell pm clear app.netpilot.android"),
            live_smoke.index(f"{adb} shell am instrument"),
        )

    def test_all_connected_profiles_clear_target_and_runner_state_after_install(self) -> None:
        makefile = MAKEFILE.read_text(encoding="utf-8")
        reset = makefile.split("android-connected-reset:\n", 1)[1].split(
            "\nandroid-connected-test:",
            1,
        )[0]
        self.assertIn('adb -s "$$ANDROID_SERIAL" shell pm clear app.netpilot.android', reset)
        self.assertIn('adb -s "$$ANDROID_SERIAL" shell pm clear app.netpilot.android.test', reset)

        self.assertIn("android-connected-test: android-connected-test-x64", makefile)
        x64 = makefile.split("android-connected-test-x64:\n", 1)[1].split(
            "\nandroid-connected-test-api24-arm64:",
            1,
        )[0]
        api24 = makefile.split("android-connected-test-api24-arm64:\n", 1)[1].split(
            "\nandroid-connected-contract:",
            1,
        )[0]
        for target in (x64, api24):
            self.assertEqual(1, target.count("$(MAKE) android-connected-reset"))
            self.assertLess(
                target.index("scripts/android-install-debug-test.sh"),
                target.index("$(MAKE) android-connected-reset"),
            )
            self.assertLess(
                target.index("$(MAKE) android-connected-reset"),
                target.index("connectedDebugAndroidTest"),
            )

    def test_api24_contract_target_selects_exact_profile(self) -> None:
        makefile = MAKEFILE.read_text(encoding="utf-8")
        target = makefile.split("android-connected-contract-api24:\n", 1)[1].split(
            "\nandroid-live-yaml-smoke-x64:",
            1,
        )[0]

        self.assertIn("assert_android_connected_contract.py", target)
        self.assertIn("--profile api24", target)
        self.assertIn("--device-evidence", target)
        self.assertNotIn("--device-api", target)


if __name__ == "__main__":
    unittest.main()
