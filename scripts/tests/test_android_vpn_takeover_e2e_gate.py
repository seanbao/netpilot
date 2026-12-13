import os
from pathlib import Path
import subprocess
import tempfile
import unittest

from scripts.assert_android_vpn_takeover_evidence import (
    TakeoverEvidenceError,
    verify_takeover_evidence,
)


REPO_ROOT = Path(__file__).resolve().parents[2]
NONCE = "takeover-0123456789abcdef0123456789abcdef"


def passing_logcat() -> str:
    return "".join(
        (
            f"I NetpilotCompetingVpn: NETPILOT_COMPETING_VPN_CONSENT_REQUIRED nonce={NONCE}\n",
            "I Vpn: Switched from app.netpilot.android to app.netpilot.android.test\n",
            f"I NetpilotCompetingVpn: NETPILOT_COMPETING_VPN_LAUNCHER_STARTED nonce={NONCE}\n",
            "I Vpn: Established by app.netpilot.android.test on tun0\n",
            f"I NetpilotCompetingVpn: NETPILOT_COMPETING_VPN_ESTABLISHED nonce={NONCE} "
            "uid=10138 fd=56\n",
            "I System.out: NETPILOT_VPN_TAKEOVER_CONVERGENCE_MS=1175\n",
            "I System.out: NETPILOT_VPN_TAKEOVER_COMPETING_UID=10138\n",
            "I System.out: NETPILOT_VPN_TAKEOVER=passed\n",
        )
    )


class TakeoverFixture:
    def __init__(self, root: Path) -> None:
        self.logcat = root / "logcat.txt"
        self.services = root / "services.txt"
        self.tun = root / "tun0.txt"
        self.connectivity = root / "connectivity.txt"
        self.uids = root / "package-uids.txt"
        self.logcat.write_text(passing_logcat(), encoding="utf-8")
        self.services.write_text(
            "ServiceRecord app.netpilot.android.test/"
            "app.netpilot.android.CompetingTestVpnService\n"
            "processName=app.netpilot.android.test:competing_vpn\n",
            encoding="utf-8",
        )
        self.tun.write_text(
            "50: tun0: <POINTOPOINT,UP,LOWER_UP> state UNKNOWN\n"
            "    inet 198.18.0.1/32 scope global tun0\n",
            encoding="utf-8",
        )
        self.connectivity.write_text(
            "NetworkAgentInfo{ ni{[type: VPN[], state: CONNECTED/CONNECTED]} "
            "lp{{InterfaceName: tun0 LinkAddresses: [ 198.18.0.1/32 ]}} "
            "nc{[ EstablishingAppUid: 10138]}}\n",
            encoding="utf-8",
        )
        self.uids.write_text(
            "production_package=app.netpilot.android\n"
            "production_uid=10135\n"
            "competitor_package=app.netpilot.android.test\n"
            "competitor_uid=10138\n",
            encoding="utf-8",
        )

    def verify(self):
        return verify_takeover_evidence(
            logcat_path=self.logcat,
            services_path=self.services,
            tun_path=self.tun,
            connectivity_path=self.connectivity,
            package_uids_path=self.uids,
        )


class AndroidVpnTakeoverEvidenceTest(unittest.TestCase):
    def test_api_35_connectivity_requires_matching_uid_on_the_same_live_vpn(self) -> None:
        row = (
            "NetworkAgentInfo{network{103} ni{VPN CONNECTED extra: VPN:app.netpilot.android.test} "
            "lp{{InterfaceName: tun0 LinkAddresses: [ 198.18.0.1/32 ]}} "
            "nc{[ Transports: WIFI|VPN OwnerUid: 10138 AdminUids: [10138] ]}}"
        )
        with tempfile.TemporaryDirectory() as directory:
            fixture = TakeoverFixture(Path(directory))
            fixture.connectivity.write_text(row)
            self.assertEqual(10138, fixture.verify().competitor_uid)
            for wrong in (
                row.replace("OwnerUid: 10138", "OwnerUid: 101380"),
                row.replace("OwnerUid: 10138", "OwnerUid: 10135") + "\nOwnerUid: 10138",
                row.replace("OwnerUid: 10138", "EstablishingAppUid: 10135 OwnerUid: 10138"),
                row.replace("ni{VPN CONNECTED", "ni{VPN DISCONNECTED"),
            ):
                with self.subTest(wrong=wrong):
                    fixture.connectivity.write_text(wrong)
                    with self.assertRaises(TakeoverEvidenceError):
                        fixture.verify()

    def test_accepts_distinct_owner_and_live_competing_vpn(self) -> None:
        with tempfile.TemporaryDirectory() as directory:
            result = TakeoverFixture(Path(directory)).verify()

        self.assertEqual(NONCE, result.nonce)
        self.assertEqual(10135, result.production_uid)
        self.assertEqual(10138, result.competitor_uid)
        self.assertEqual(1175, result.convergence_ms)

    def test_rejects_revoke_or_establishment_failure_after_takeover(self) -> None:
        suffixes = (
            f"I NetpilotCompetingVpn: NETPILOT_COMPETING_VPN_REVOKED nonce={NONCE} uid=10138\n",
            f"I NetpilotCompetingVpn: NETPILOT_COMPETING_VPN_ESTABLISH_FAILED nonce={NONCE}\n",
        )
        for suffix in suffixes:
            with self.subTest(suffix=suffix), tempfile.TemporaryDirectory() as directory:
                fixture = TakeoverFixture(Path(directory))
                fixture.logcat.write_text(passing_logcat() + suffix, encoding="utf-8")
                with self.assertRaises(TakeoverEvidenceError):
                    fixture.verify()

    def test_rejects_same_or_disagreeing_package_uids(self) -> None:
        variants = (
            (
                "production_package=app.netpilot.android\n"
                "production_uid=10138\n"
                "competitor_package=app.netpilot.android.test\n"
                "competitor_uid=10138\n"
            ),
            (
                "production_package=app.netpilot.android\n"
                "production_uid=10135\n"
                "competitor_package=app.netpilot.android.test\n"
                "competitor_uid=10139\n"
            ),
        )
        for content in variants:
            with self.subTest(content=content), tempfile.TemporaryDirectory() as directory:
                fixture = TakeoverFixture(Path(directory))
                fixture.uids.write_text(content, encoding="utf-8")
                with self.assertRaises(TakeoverEvidenceError):
                    fixture.verify()

    def test_rejects_out_of_order_or_mismatched_nonce_markers(self) -> None:
        wrong_nonce = "takeover-ffffffffffffffffffffffffffffffff"
        variants = (
            passing_logcat().replace(
                "I Vpn: Switched from app.netpilot.android to app.netpilot.android.test\n",
                "",
            )
            + "I Vpn: Switched from app.netpilot.android to app.netpilot.android.test\n",
            passing_logcat().replace(
                f"NETPILOT_COMPETING_VPN_LAUNCHER_STARTED nonce={NONCE}",
                f"NETPILOT_COMPETING_VPN_LAUNCHER_STARTED nonce={wrong_nonce}",
            ),
        )
        for content in variants:
            with self.subTest(content=content), tempfile.TemporaryDirectory() as directory:
                fixture = TakeoverFixture(Path(directory))
                fixture.logcat.write_text(content, encoding="utf-8")
                with self.assertRaises(TakeoverEvidenceError):
                    fixture.verify()

    def test_rejects_missing_live_service_tun_or_connectivity_owner(self) -> None:
        with tempfile.TemporaryDirectory() as directory:
            fixture = TakeoverFixture(Path(directory))
            paths = (fixture.services, fixture.tun, fixture.connectivity)
            originals = {path: path.read_text(encoding="utf-8") for path in paths}
            for path in paths:
                with self.subTest(path=path.name):
                    path.write_text("missing\n", encoding="utf-8")
                    with self.assertRaises(TakeoverEvidenceError):
                        fixture.verify()
                    path.write_text(originals[path], encoding="utf-8")


class AndroidVpnTakeoverSourceBoundaryTest(unittest.TestCase):
    def test_log_capture_requires_one_current_run_boundary(self) -> None:
        gate = (REPO_ROOT / "scripts/android-vpn-takeover-e2e-gate.sh").read_text()
        capture = "capture_logcat() {" + gate.split("capture_logcat() {", 1)[1].split("\n}", 1)[0] + "\n}"
        marker = "04-01 00:00:00.001  123  123 I NetpilotTakeover: start-test"
        current = "04-01 00:00:01.000  123  123 I Netpilot: current-event"
        old = current.replace("current-event", "old-event")
        with tempfile.TemporaryDirectory() as tmp:
            folder = Path(tmp)
            adb = folder / "adb"
            adb.write_text('#!/bin/sh\ncat "$CAPTURE_INPUT"\n')
            adb.chmod(0o700)
            fixture, output = folder / "fixture", folder / "out.txt"
            for markers, expected in (([], False), ([marker], True), ([marker, marker], False)):
                with self.subTest(boundaries=len(markers)):
                    fixture.write_text("\n".join([old, *markers, current]) + "\n")
                    result = subprocess.run(
                        ["bash", "-c", 'set -o pipefail\n' + capture + '\ncapture_logcat "$1"', "bash", str(output)],
                        env=dict(
                            os.environ, ADB_BIN=str(adb), ADB_SERIAL="fixture", CAPTURE_INPUT=str(fixture),
                            DIAGNOSTIC_ADB_TIMEOUT_SECONDS="5", LOGCAT_START_MARKER="start-test",
                            RUNTIME_LOG_REDACTOR=str(REPO_ROOT / "scripts/redact_android_runtime_log.py"),
                        ),
                        capture_output=True,
                    )
                    self.assertEqual(result.returncode == 0, expected, result.stderr)
                    self.assertNotIn("old-event", output.read_text())
                    self.assertEqual("current-event" in output.read_text(), expected)

    def test_gate_reads_exact_current_user_package_uid_with_legacy_fallback(self) -> None:
        gate = (REPO_ROOT / "scripts/android-vpn-takeover-e2e-gate.sh").read_text()
        function = "package_uid() {" + gate.split("package_uid() {", 1)[1].split("\n}", 1)[0] + "\n}"
        android = """
adb_shell() {
    if [[ "$*" == "cmd package list packages -U --user current app.netpilot.android" ]]; then
        printf '%s\\n' "$listing_fixture"
    elif [[ "$*" == "dumpsys package app.netpilot.android" ]]; then
        printf '%s\\n' '    userId=10135 gids=[]'
    else
        return 1
    fi
}
"""
        for listing, expected in (
            ("package:app.netpilot.android.test uid:110138\r\npackage:app.netpilot.android uid:110135\r", "110135"),
            ("package:app.netpilot.android.test uid:110138", ""),
            ("Unknown option: -U", "10135"),
        ):
            with self.subTest(listing=listing):
                result = subprocess.run(
                    ["bash", "-c", android + function + '\nlisting_fixture="$1"; package_uid app.netpilot.android', "bash", listing],
                    capture_output=True, check=True, text=True,
                )
                self.assertEqual(expected, result.stdout.strip())

    def test_gate_binds_current_artifacts_real_consent_evidence_and_cleanup(self) -> None:
        gate = (
            REPO_ROOT / "scripts/android-vpn-takeover-e2e-gate.sh"
        ).read_text(encoding="utf-8")
        cleanup = gate.split("cleanup() {", 1)[1].split("\n}\n", 1)[0]
        run = gate.split('log "Running NetPilot ->', 1)[1]

        self.assertIn('TEST_ARGUMENT="netpilotVpnTakeoverE2E"', gate)
        self.assertIn("--require-physical", gate)
        self.assertIn('adb_shell appops set "$PACKAGE_NAME" ACTIVATE_VPN allow', gate)
        self.assertIn(
            'adb_shell appops set "$TEST_PACKAGE_NAME" ACTIVATE_VPN default',
            gate,
        )
        self.assertNotIn("logcat -c", gate)
        self.assertIn('adb_shell log -p i -t NetpilotTakeover "$LOGCAT_START_MARKER"', gate)
        self.assertIn('-e "$TEST_ARGUMENT" true', run)
        self.assertIn('-e class "$TEST_CLASS#$TEST_NAME"', run)
        self.assertIn('python3 "$INSTRUMENTATION_CONTRACT"', run)
        self.assertIn('python3 "$TAKEOVER_EVIDENCE_CONTRACT"', run)
        self.assertIn('capture_takeover_evidence', run)
        self.assertIn('trap on_exit EXIT', gate)
        self.assertLess(
            cleanup.index('am force-stop "$TEST_PACKAGE_NAME"'),
            cleanup.index('am force-stop "$PACKAGE_NAME"'),
        )
        self.assertIn("wait_for_tun0_absent", cleanup)
        self.assertIn("restore_vpn_appop app", cleanup)
        self.assertIn("restore_vpn_appop test", cleanup)
        self.assertNotIn("10021", gate)
        self.assertNotIn("RUN_ANY_IN_BACKGROUND", gate)
        self.assertNotIn("persist.sys.miui", gate)
        self.assertNotIn("settings put secure miui", gate)

    def test_competing_vpn_exists_only_in_android_test_and_is_shell_protected(self) -> None:
        test_manifest = (
            REPO_ROOT / "ui/flutter/android/app/src/androidTest/AndroidManifest.xml"
        ).read_text(encoding="utf-8")
        production_manifests = "\n".join(
            path.read_text(encoding="utf-8")
            for path in (REPO_ROOT / "ui/flutter/android/app/src").glob(
                "*/AndroidManifest.xml"
            )
            if path.parent.name != "androidTest"
        )

        self.assertIn("app.netpilot.android.CompetingTestVpnLauncherActivity", test_manifest)
        self.assertIn('android:permission="android.permission.DUMP"', test_manifest)
        self.assertIn("app.netpilot.android.CompetingTestVpnService", test_manifest)
        self.assertIn('android:exported="false"', test_manifest)
        self.assertIn(
            'android:permission="android.permission.BIND_VPN_SERVICE"',
            test_manifest,
        )
        self.assertIn('android:process=":competing_vpn"', test_manifest)
        self.assertNotIn("CompetingTestVpn", production_manifests)
        self.assertTrue(
            (
                REPO_ROOT
                / "ui/flutter/android/app/src/androidTest/java/app/netpilot/android/"
                "CompetingTestVpnService.java"
            ).is_file()
        )
        self.assertFalse(
            (
                REPO_ROOT
                / "ui/flutter/android/app/src/androidTest/kotlin/app/netpilot/android/"
                "CompetingTestVpnService.kt"
            ).exists()
        )

    def test_takeover_test_never_calls_prepare_after_competitor_launch(self) -> None:
        source = (
            REPO_ROOT
            / "ui/flutter/android/app/src/androidTest/kotlin/app/netpilot/android/"
            "VpnTakeoverConvergenceInstrumentedTest.kt"
        ).read_text(encoding="utf-8")
        before_launch, after_launch = source.split("val launchOutput =", 1)

        self.assertNotIn("logcat -c", source)
        self.assertEqual(1, before_launch.count("VpnService.prepare(context)"))
        self.assertNotIn("VpnService.prepare", after_launch)
        self.assertIn("competing_vpn_established_distinct_uid", source)
        self.assertIn("netpilot_stopped_stable_5s", source)
        self.assertIn("STABLE_STOPPED_WINDOW_MS = 5_000L", source)
        self.assertIn("MAX_TAKEOVER_CONVERGENCE_MS = 30_000L", source)

    def test_test_service_logs_nonce_scoped_revoke_and_keeps_descriptor_open(self) -> None:
        service = (
            REPO_ROOT
            / "ui/flutter/android/app/src/androidTest/java/app/netpilot/android/"
            "CompetingTestVpnService.java"
        ).read_text(encoding="utf-8")
        test = (
            REPO_ROOT
            / "ui/flutter/android/app/src/androidTest/kotlin/app/netpilot/android/"
            "VpnTakeoverConvergenceInstrumentedTest.kt"
        ).read_text(encoding="utf-8")

        self.assertIn("private ParcelFileDescriptor tunnel;", service)
        self.assertIn("private String takeoverNonce;", service)
        self.assertIn('REVOKED_MARKER + " nonce="', service)
        self.assertIn("tunnel = established;", service)
        self.assertIn(
            'REVOKED_MARKER} nonce=$nonce',
            test,
        )


if __name__ == "__main__":
    unittest.main()
