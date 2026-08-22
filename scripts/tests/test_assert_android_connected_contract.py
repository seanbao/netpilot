from pathlib import Path
import tempfile
import unittest
import xml.etree.ElementTree as ET

from scripts.assert_android_connected_contract import (
    API24_CONDITIONAL_CONTRACTS,
    API24_CONTRACT_LABELS,
    API24_REQUIRED_CONTRACTS,
    ContractVerificationError,
    EXPECTED_CONTRACTS,
    EXPECTED_CLASS,
    EXPECTED_NAME,
    GATE_ONLY_SKIPPED_CONTRACTS,
    RUNTIME_APPLY_CONTRACT,
    verify_contract,
)

RUN_MARKER_NAME = "netpilot-connected-run.marker"


class AndroidConnectedContractTest(unittest.TestCase):
    def test_accepts_one_successful_contract(self) -> None:
        with tempfile.TemporaryDirectory() as directory:
            results_dir = Path(directory)
            self._write_result(results_dir / "TEST-device.xml")

            result = self._verify_contract(results_dir)

            self.assertEqual("1.25", result.elapsed_seconds)
            self.assertEqual(results_dir / "TEST-device.xml", result.result_file)
            self.assertEqual(len(EXPECTED_CONTRACTS), len(result.contracts))

    def test_api24_profile_requires_exact_device_and_complete_capability_matrix(self) -> None:
        with tempfile.TemporaryDirectory() as directory:
            results_dir = Path(directory)
            evidence = self._write_device_evidence(results_dir)
            self._write_result(
                results_dir / "TEST-api24.xml",
                contracts=(
                    API24_REQUIRED_CONTRACTS +
                    GATE_ONLY_SKIPPED_CONTRACTS +
                    API24_CONDITIONAL_CONTRACTS
                ),
                skipped_contracts=set(
                    GATE_ONLY_SKIPPED_CONTRACTS + API24_CONDITIONAL_CONTRACTS,
                ),
            )

            result = self._verify_contract(
                results_dir,
                profile="api24",
                device_evidence_path=evidence,
            )

            self.assertEqual(len(API24_REQUIRED_CONTRACTS) + 1, len(result.contracts))
            self.assertEqual(API24_CONTRACT_LABELS, tuple(item.label for item in result.contracts[:-1]))
            self.assertEqual("skipped_api24", result.contracts[-1].status)
            self.assertEqual("device-24", result.device_evidence.serial)
            self.assertEqual("emulator", result.device_evidence.device_kind)
            self.assertEqual(
                "12345678-1234-1234-1234-123456789abc",
                result.device_evidence.boot_id,
            )

    def test_api24_labels_describe_only_the_concrete_required_test_identities(self) -> None:
        self.assertEqual(
            (
                "app_install_and_launch",
                "notification_framework_receipt",
                "notification_stop_pending_intent_boundary",
                "vpn_start_and_runtime_status",
                "vpn_tun_external_traffic",
                "active_vpn_runtime_apply_and_typed_stop_cleanup",
                "sqlite_wal_reopen",
            ),
            API24_CONTRACT_LABELS,
        )
        self.assertFalse(any("workmanager" in label or "process_death" in label for label in API24_CONTRACT_LABELS))

    def test_api24_profile_rejects_newer_device_missing_required_and_skipped_required(self) -> None:
        with tempfile.TemporaryDirectory() as directory:
            results_dir = Path(directory)
            self._write_result(results_dir / "TEST-api24.xml")
            with self.assertRaisesRegex(ContractVerificationError, "device-evidence"):
                self._verify_contract(results_dir, profile="api24")

        for device_api, abi in ((23, "arm64-v8a"), (25, "arm64-v8a"), (35, "arm64-v8a"), (24, "x86_64")):
            with self.subTest(device_api=device_api, abi=abi), tempfile.TemporaryDirectory() as directory:
                results_dir = Path(directory)
                evidence = self._write_device_evidence(results_dir, api=device_api, abi=abi)
                self._write_result(results_dir / "TEST-api24.xml")
                with self.assertRaisesRegex(ContractVerificationError, "API 24 arm64-v8a"):
                    self._verify_contract(
                        results_dir,
                        profile="api24",
                        device_evidence_path=evidence,
                    )

        with tempfile.TemporaryDirectory() as directory:
            results_dir = Path(directory)
            evidence = self._write_device_evidence(results_dir)
            incomplete = (
                API24_REQUIRED_CONTRACTS[1:] +
                GATE_ONLY_SKIPPED_CONTRACTS +
                API24_CONDITIONAL_CONTRACTS
            )
            self._write_result(
                results_dir / "TEST-api24.xml",
                contracts=incomplete,
                skipped_contracts=set(
                    GATE_ONLY_SKIPPED_CONTRACTS + API24_CONDITIONAL_CONTRACTS,
                ),
            )
            with self.assertRaisesRegex(ContractVerificationError, "found 0"):
                self._verify_contract(
                    results_dir,
                    profile="api24",
                    device_evidence_path=evidence,
                )

        with tempfile.TemporaryDirectory() as directory:
            results_dir = Path(directory)
            evidence = self._write_device_evidence(results_dir)
            required = API24_REQUIRED_CONTRACTS[0]
            self._write_result(
                results_dir / "TEST-api24.xml",
                contracts=(
                    API24_REQUIRED_CONTRACTS +
                    GATE_ONLY_SKIPPED_CONTRACTS +
                    API24_CONDITIONAL_CONTRACTS
                ),
                skipped_contracts={
                    required,
                    *GATE_ONLY_SKIPPED_CONTRACTS,
                    *API24_CONDITIONAL_CONTRACTS,
                },
            )
            with self.assertRaisesRegex(ContractVerificationError, "skipped"):
                self._verify_contract(
                    results_dir,
                    profile="api24",
                    device_evidence_path=evidence,
                )

    def test_api24_only_allows_exact_high_version_conditional_skip(self) -> None:
        with tempfile.TemporaryDirectory() as directory:
            results_dir = Path(directory)
            evidence = self._write_device_evidence(results_dir)
            self._write_result(
                results_dir / "TEST-api24.xml",
                contracts=(
                    API24_REQUIRED_CONTRACTS +
                    GATE_ONLY_SKIPPED_CONTRACTS +
                    API24_CONDITIONAL_CONTRACTS
                ),
                skipped_contracts=set(
                    GATE_ONLY_SKIPPED_CONTRACTS + API24_CONDITIONAL_CONTRACTS,
                ),
            )
            self._verify_contract(
                results_dir,
                profile="api24",
                device_evidence_path=evidence,
            )

        with tempfile.TemporaryDirectory() as directory:
            results_dir = Path(directory)
            evidence = self._write_device_evidence(results_dir)
            self._write_result(
                results_dir / "TEST-api24.xml",
                contracts=(
                    API24_REQUIRED_CONTRACTS +
                    GATE_ONLY_SKIPPED_CONTRACTS +
                    API24_CONDITIONAL_CONTRACTS
                ),
                skipped_contracts=set(GATE_ONLY_SKIPPED_CONTRACTS),
            )
            with self.assertRaisesRegex(ContractVerificationError, "must be skipped"):
                self._verify_contract(
                    results_dir,
                    profile="api24",
                    device_evidence_path=evidence,
                )

    def test_rejects_global_failure_or_error_even_when_required_contracts_pass(self) -> None:
        for attribute in ("failures", "errors"):
            with self.subTest(attribute=attribute), tempfile.TemporaryDirectory() as directory:
                results_dir = Path(directory)
                result_file = results_dir / "TEST-device.xml"
                self._write_result(result_file)
                tree = ET.parse(result_file)
                tree.getroot().set(attribute, "1")
                tree.write(result_file, encoding="utf-8", xml_declaration=True)

                with self.assertRaisesRegex(ContractVerificationError, f"global {attribute}"):
                    self._verify_contract(results_dir)

    def test_rejects_missing_contract(self) -> None:
        with tempfile.TemporaryDirectory() as directory:
            results_dir = Path(directory)
            self._write_result(
                results_dir / "TEST-device.xml",
                class_name="app.netpilot.android.UnrelatedTest",
            )

            with self.assertRaisesRegex(ContractVerificationError, "found 0"):
                self._verify_contract(results_dir)

    def test_rejects_partial_critical_contract_suite(self) -> None:
        with tempfile.TemporaryDirectory() as directory:
            results_dir = Path(directory)
            result_file = results_dir / "TEST-device.xml"
            self._write_result(result_file)
            tree = ET.parse(result_file)
            root = tree.getroot()
            missing_class, missing_name = EXPECTED_CONTRACTS[1]
            for case in list(root.findall("testcase")):
                if case.get("classname") == missing_class and case.get("name") == missing_name:
                    root.remove(case)
            tree.write(result_file, encoding="utf-8", xml_declaration=True)

            with self.assertRaisesRegex(ContractVerificationError, missing_name):
                self._verify_contract(results_dir)

    def test_requires_real_main_activity_control_v1_startup_contract(self) -> None:
        self.assertIn(
            (
                "app.netpilot.android.ControlV1MainActivityInstrumentedTest",
                "flutterStartupNegotiatesAndExecutesAllTypedReadsThroughMainActivity",
            ),
            EXPECTED_CONTRACTS,
        )

    def test_allows_only_the_exact_gate_only_skips(self) -> None:
        self.assertIn(
            (
                "app.netpilot.android.VpnPermissionFlutterEndToEndInstrumentedTest",
                "ungrantedConsentFlutterStartStopRestartAndFinalStopRemainUsable",
            ),
            GATE_ONLY_SKIPPED_CONTRACTS,
        )
        with tempfile.TemporaryDirectory() as directory:
            results_dir = Path(directory)
            unexpected = ("app.netpilot.android.UnrelatedTest", "silentlySkipped")
            self._write_result(
                results_dir / "TEST-device.xml",
                contracts=EXPECTED_CONTRACTS + GATE_ONLY_SKIPPED_CONTRACTS + (unexpected,),
                skipped_contracts={*GATE_ONLY_SKIPPED_CONTRACTS, unexpected},
            )
            with self.assertRaisesRegex(ContractVerificationError, "unexpected skipped"):
                self._verify_contract(results_dir)

    def test_requires_every_gate_only_case_to_be_present_and_skipped(self) -> None:
        gate = GATE_ONLY_SKIPPED_CONTRACTS[-1]
        with tempfile.TemporaryDirectory() as directory:
            results_dir = Path(directory)
            self._write_result(
                results_dir / "TEST-device.xml",
                contracts=EXPECTED_CONTRACTS + GATE_ONLY_SKIPPED_CONTRACTS[:-1],
                skipped_contracts=set(GATE_ONLY_SKIPPED_CONTRACTS[:-1]),
            )
            with self.assertRaisesRegex(ContractVerificationError, "gate-only.*found 0"):
                self._verify_contract(results_dir)

        with tempfile.TemporaryDirectory() as directory:
            results_dir = Path(directory)
            self._write_result(
                results_dir / "TEST-device.xml",
                contracts=EXPECTED_CONTRACTS + GATE_ONLY_SKIPPED_CONTRACTS,
                skipped_contracts=set(GATE_ONLY_SKIPPED_CONTRACTS[:-1]),
            )
            with self.assertRaisesRegex(ContractVerificationError, "must be skipped"):
                self._verify_contract(results_dir)

    def test_requires_real_gomobile_mutation_journal_contract(self) -> None:
        self.assertIn(
            (
                "app.netpilot.android.ControlV1MutationJournalInstrumentedTest",
                "productionNoBackupJournalSurvivesOwnerReloadAcrossAllProfileMutations",
            ),
            EXPECTED_CONTRACTS,
        )

    def test_requires_real_gomobile_runtime_binary_contract(self) -> None:
        self.assertIn(
            (
                "app.netpilot.android.ControlV1CoreRuntimeBinaryInstrumentedTest",
                "productionGoMobileBinaryBoundaryExecutesAllRuntimeOperationsExactlyOnce",
            ),
            EXPECTED_CONTRACTS,
        )

    def test_requires_sqlite_authority_artifact_atomicity_contract(self) -> None:
        self.assertEqual(
            (
                "app.netpilot.android.AndroidPlatformStateAuthoritySqliteDataAccessInstrumentedTest",
                "fullArtifactTableAtomicallyReplacesReleasedContentBeforeWritingItsSuccessor",
            ),
            EXPECTED_CONTRACTS[3],
        )

    def test_requires_durable_native_service_ticket_intent_contract(self) -> None:
        self.assertEqual(
            (
                "app.netpilot.android.AndroidPlatformNativeServiceIntentCodecInstrumentedTest",
                "explicitVpnServiceIntentRoundTripsOnlyOpaqueTicketFields",
            ),
            EXPECTED_CONTRACTS[5],
        )
        retired = {
            (
                "app.netpilot.android.NetpilotVpnInstrumentedTest",
                "atomicTunnelSessionRoundTripsLargeConfigAndPublishesSecretFreeTombstone",
            ),
            (
                "app.netpilot.android.TunnelSessionIntentInstrumentedTest",
                "explicitStartIntentIsSmallAndContainsOnlyOpaqueSessionIdentity",
            ),
        }
        self.assertTrue(retired.isdisjoint(EXPECTED_CONTRACTS))

    def test_requires_maximum_v6_host_recovery_contract(self) -> None:
        self.assertEqual(
            (
                "app.netpilot.android.AndroidSqlitePlatformStateStoreInstrumentedTest",
                "maximumV6HostAggregateReopensAndHydratesWithinRecoveryBudget",
            ),
            EXPECTED_CONTRACTS[4],
        )

    def test_requires_active_vpn_runtime_apply_contract_as_ninth(self) -> None:
        self.assertEqual(9, len(EXPECTED_CONTRACTS))
        self.assertEqual(RUNTIME_APPLY_CONTRACT, EXPECTED_CONTRACTS[-1])
        self.assertEqual(
            "productionControlV1RuntimeMutationAppliesReceiptStateVersionToActiveVpn",
            RUNTIME_APPLY_CONTRACT[1],
        )

    def test_requires_current_mihomo_start_contract_and_forbids_retired_singbox_name(self) -> None:
        current = (
            "app.netpilot.android.NetpilotVpnInstrumentedTest",
            "compileMihomoConfigStartVpnServiceAndExposeRuntimeStatus",
        )
        self.assertIn(current, EXPECTED_CONTRACTS)
        self.assertIn(current, API24_REQUIRED_CONTRACTS)
        tracked_names = tuple(
            name for _, name in (*EXPECTED_CONTRACTS, *API24_REQUIRED_CONTRACTS)
        )
        self.assertFalse(any("SingBox" in name for name in tracked_names))

    def test_rejects_connected_results_that_do_not_postdate_this_run_marker(self) -> None:
        with tempfile.TemporaryDirectory() as directory:
            results_dir = Path(directory)
            result_file = results_dir / "TEST-device.xml"
            self._write_result(result_file)
            marker = self._run_marker(results_dir)
            marker.touch()

            with self.assertRaisesRegex(
                ContractVerificationError,
                "does not postdate connected run marker",
            ):
                verify_contract(results_dir, run_marker_path=marker)

    def test_rejects_missing_connected_run_marker(self) -> None:
        with tempfile.TemporaryDirectory() as directory:
            results_dir = Path(directory)
            self._write_result(results_dir / "TEST-device.xml")
            marker = self._run_marker(results_dir)
            marker.unlink()

            with self.assertRaisesRegex(
                ContractVerificationError,
                "connected run marker",
            ):
                verify_contract(results_dir, run_marker_path=marker)

    def test_make_connected_targets_create_and_verify_the_same_run_marker(self) -> None:
        makefile = (
            Path(__file__).resolve().parents[2] / "Makefile"
        ).read_text(encoding="utf-8")
        self.assertIn(
            "ANDROID_CONNECTED_RUN_MARKER ?= tmp/android-connected/run-start.marker",
            makefile,
        )
        x64 = makefile.split("android-connected-test-x64:\n", 1)[1].split(
            "\nandroid-connected-test-api24-arm64:", 1
        )[0]
        api24 = makefile.split("android-connected-test-api24-arm64:\n", 1)[1].split(
            "\nandroid-connected-contract:", 1
        )[0]
        for target in (x64, api24):
            marker = 'touch "$(ANDROID_CONNECTED_RUN_MARKER)"'
            self.assertIn(marker, target)
            self.assertLess(target.index(marker), target.index("connectedDebugAndroidTest"))
        default_contract = makefile.split("android-connected-contract:\n", 1)[1].split(
            "\nandroid-connected-contract-api24:", 1
        )[0]
        api24_contract = makefile.split(
            "android-connected-contract-api24:\n", 1
        )[1].split("\nandroid-notification-stop-process-death-gate:", 1)[0]
        for target in (default_contract, api24_contract):
            self.assertIn('--run-marker "$(ANDROID_CONNECTED_RUN_MARKER)"', target)

    def test_rejects_duplicate_contract(self) -> None:
        with tempfile.TemporaryDirectory() as directory:
            results_dir = Path(directory)
            self._write_result(results_dir / "TEST-device-a.xml")
            self._write_result(results_dir / "TEST-device-b.xml")

            with self.assertRaisesRegex(ContractVerificationError, "found 2"):
                self._verify_contract(results_dir)

    def test_rejects_non_passing_contract_states(self) -> None:
        for failure_tag in ("skipped", "failure", "error"):
            with self.subTest(failure_tag=failure_tag), tempfile.TemporaryDirectory() as directory:
                results_dir = Path(directory)
                self._write_result(results_dir / "TEST-device.xml", child_tag=failure_tag)

                with self.assertRaisesRegex(ContractVerificationError, failure_tag):
                    self._verify_contract(results_dir)

    def test_rejects_malformed_xml(self) -> None:
        with tempfile.TemporaryDirectory() as directory:
            results_dir = Path(directory)
            self._run_marker(results_dir).touch()
            (results_dir / "TEST-device.xml").write_text("<testsuite>", encoding="utf-8")

            with self.assertRaisesRegex(ContractVerificationError, "cannot parse"):
                self._verify_contract(results_dir)

    @classmethod
    def _verify_contract(cls, results_dir: Path, **kwargs):
        return verify_contract(
            results_dir,
            run_marker_path=cls._run_marker(results_dir),
            **kwargs,
        )

    @staticmethod
    def _run_marker(results_dir: Path) -> Path:
        return results_dir / RUN_MARKER_NAME

    @staticmethod
    def _write_result(
        path: Path,
        *,
        class_name: str = EXPECTED_CLASS,
        child_tag: str | None = None,
        contracts: tuple[tuple[str, str], ...] | None = None,
        skipped_contracts: set[tuple[str, str]] | None = None,
        failure_contracts: set[tuple[str, str]] | None = None,
    ) -> None:
        marker = path.parent / RUN_MARKER_NAME
        if not marker.exists():
            marker.touch()
        selected_contracts = contracts or (
            EXPECTED_CONTRACTS + GATE_ONLY_SKIPPED_CONTRACTS
            if class_name == EXPECTED_CLASS
            else ((class_name, EXPECTED_NAME),)
        )
        if skipped_contracts is None and contracts is None and class_name == EXPECTED_CLASS:
            skipped_contracts = set(GATE_ONLY_SKIPPED_CONTRACTS)
        suite = ET.Element(
            "testsuite",
            {
                "tests": str(len(selected_contracts)),
                "failures": "0",
                "errors": "0",
                "skipped": "0",
            },
        )
        failures = 0
        errors = 0
        skipped = 0
        for contract_class, contract_name in selected_contracts:
            case = ET.SubElement(
                suite,
                "testcase",
                {"classname": contract_class, "name": contract_name, "time": "1.25"},
            )
            if (contract_class, contract_name) in (skipped_contracts or set()):
                ET.SubElement(case, "skipped")
                skipped += 1
            elif (contract_class, contract_name) in (failure_contracts or set()):
                ET.SubElement(case, "failure")
                failures += 1
            elif child_tag is not None:
                ET.SubElement(case, child_tag)
                if child_tag == "failure":
                    failures += 1
                elif child_tag == "error":
                    errors += 1
                elif child_tag == "skipped":
                    skipped += 1
        suite.set("failures", str(failures))
        suite.set("errors", str(errors))
        suite.set("skipped", str(skipped))
        ET.ElementTree(suite).write(path, encoding="utf-8", xml_declaration=True)

    @staticmethod
    def _write_device_evidence(
        directory: Path,
        *,
        api: int = 24,
        abi: str = "arm64-v8a",
    ) -> Path:
        evidence = directory / "device-contract.txt"
        evidence.write_text(
            "android_device_contract=passed\n"
            "android_device_serial=device-24\n"
            f"android_device_api={api}\n"
            f"android_device_primary_abi={abi}\n"
            "android_device_build_fingerprint=netpilot/fake/api24:7.0/test:userdebug/test-keys\n"
            "android_device_boot_id=12345678-1234-1234-1234-123456789abc\n"
            "android_device_kind=emulator\n",
            encoding="utf-8",
        )
        return evidence


if __name__ == "__main__":
    unittest.main()
