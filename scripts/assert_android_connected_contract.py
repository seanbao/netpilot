#!/usr/bin/env python3
"""Fail unless critical Android connected contracts ran and passed exactly once."""

from __future__ import annotations

import argparse
from dataclasses import dataclass
from pathlib import Path
import hashlib
import re
import sys
import xml.etree.ElementTree as ET


EXPECTED_CLASS = "app.netpilot.android.NetpilotVpnInstrumentedTest"
EXPECTED_NAME = "vpnCapturesExternalTrafficWhileSystemStackOwnerStaysInVpn"
RUNTIME_APPLY_CONTRACT = (
    "app.netpilot.android.NetpilotVpnInstrumentedTest",
    "productionControlV1RuntimeMutationAppliesReceiptStateVersionToActiveVpn",
)
EXPECTED_CONTRACTS = (
    (
        "app.netpilot.android.ControlV1MainActivityInstrumentedTest",
        "flutterStartupNegotiatesAndExecutesAllTypedReadsThroughMainActivity",
    ),
    (
        "app.netpilot.android.ControlV1MutationJournalInstrumentedTest",
        "productionNoBackupJournalSurvivesOwnerReloadAcrossAllProfileMutations",
    ),
    (
        "app.netpilot.android.ControlV1CoreRuntimeBinaryInstrumentedTest",
        "productionGoMobileBinaryBoundaryExecutesAllRuntimeOperationsExactlyOnce",
    ),
    (
        "app.netpilot.android.AndroidPlatformStateAuthoritySqliteDataAccessInstrumentedTest",
        "fullArtifactTableAtomicallyReplacesReleasedContentBeforeWritingItsSuccessor",
    ),
    (
        "app.netpilot.android.AndroidSqlitePlatformStateStoreInstrumentedTest",
        "maximumV6HostAggregateReopensAndHydratesWithinRecoveryBudget",
    ),
    (
        "app.netpilot.android.AndroidPlatformNativeServiceIntentCodecInstrumentedTest",
        "explicitVpnServiceIntentRoundTripsOnlyOpaqueTicketFields",
    ),
    (
        "app.netpilot.android.NetpilotVpnInstrumentedTest",
        "compileMihomoConfigStartVpnServiceAndExposeRuntimeStatus",
    ),
    (EXPECTED_CLASS, EXPECTED_NAME),
    RUNTIME_APPLY_CONTRACT,
)
API24_REQUIRED_CONTRACTS = (
    (
        "app.netpilot.android.ControlV1MainActivityInstrumentedTest",
        "flutterStartupNegotiatesAndExecutesAllTypedReadsThroughMainActivity",
    ),
    (
        "app.netpilot.android.AndroidVpnNotificationReceiptInstrumentedTest",
        "durableNotificationPublishesAndSurvivesControllerRecreation",
    ),
    (
        "app.netpilot.android.AndroidVpnNotificationStopIntentInstrumentedTest",
        "notificationStopActionUsesBroadcastBoundary",
    ),
    (
        "app.netpilot.android.NetpilotVpnInstrumentedTest",
        "compileMihomoConfigStartVpnServiceAndExposeRuntimeStatus",
    ),
    (EXPECTED_CLASS, EXPECTED_NAME),
    RUNTIME_APPLY_CONTRACT,
    (
        "app.netpilot.android.AndroidSqlitePlatformStateStoreInstrumentedTest",
        "normalizedStoreUsesWalFullForeignKeysAndDoesNotRewriteSameArtifact",
    ),
)
API24_CONTRACT_LABELS = (
    "app_install_and_launch",
    "notification_framework_receipt",
    "notification_stop_pending_intent_boundary",
    "vpn_start_and_runtime_status",
    "vpn_tun_external_traffic",
    "active_vpn_runtime_apply_and_typed_stop_cleanup",
    "sqlite_wal_reopen",
)
API24_CONDITIONAL_CONTRACTS = (
    (
        "app.netpilot.android.NetpilotVpnInstrumentedTest",
        "vpnServiceManifestUsesSpecialUseForegroundType",
    ),
)
GATE_ONLY_SKIPPED_CONTRACTS = (
    (
        "app.netpilot.android.LiveClashMetaAndroidInstrumentedTest",
        "importedPrivateYamlCompletesTwoDataPlaneCyclesAcrossStopAndRestart",
    ),
    (
        "app.netpilot.android.NativeRuntimeProcessDeathSeedInstrumentedTest",
        "seedPersistedRuntimeAndDurableTunnelRequest",
    ),
    (
        "app.netpilot.android.NotificationStopProcessDeathSeedInstrumentedTest",
        "seedStoppedAuthorityForColdNotificationStop",
    ),
    (
        "app.netpilot.android.VpnPermissionFlutterEndToEndInstrumentedTest",
        "ungrantedConsentFlutterStartStopRestartAndFinalStopRemainUsable",
    ),
)
CONTRACT_PROFILES = ("default", "api24")
FAILURE_TAGS = ("skipped", "failure", "error")


class ContractVerificationError(RuntimeError):
    """Raised when connected-test XML cannot prove the required contract."""


@dataclass(frozen=True)
class AndroidDeviceEvidence:
    path: Path
    serial: str
    api: int
    primary_abi: str
    build_fingerprint: str
    boot_id: str
    device_kind: str
    sha256: str


@dataclass(frozen=True)
class VerifiedContract:
    label: str
    class_name: str
    test_name: str
    result_file: Path
    elapsed_seconds: str
    status: str = "passed"


@dataclass(frozen=True)
class ContractVerification:
    contracts: tuple[VerifiedContract, ...]
    device_evidence: AndroidDeviceEvidence | None = None
    run_marker_path: Path | None = None
    run_marker_mtime_ns: int = 0

    @property
    def result_file(self) -> Path:
        return self.contracts[-1].result_file

    @property
    def elapsed_seconds(self) -> str:
        return self.contracts[-1].elapsed_seconds


def read_device_evidence(path: Path) -> AndroidDeviceEvidence:
    try:
        raw = path.read_bytes()
    except OSError as error:
        raise ContractVerificationError(f"cannot read Android device evidence {path}: {error}") from error
    values: dict[str, str] = {}
    try:
        lines = raw.decode("utf-8").splitlines()
    except UnicodeDecodeError as error:
        raise ContractVerificationError(f"Android device evidence is not UTF-8: {path}") from error
    for line in lines:
        if not line:
            continue
        key, separator, value = line.partition("=")
        if not separator or not key or key in values:
            raise ContractVerificationError(
                f"Android device evidence has a malformed or duplicate field: {line!r}"
            )
        values[key] = value
    if values.get("android_device_contract") != "passed":
        raise ContractVerificationError("Android device evidence is not a passed device contract")
    serial = values.get("android_device_serial", "")
    api_text = values.get("android_device_api", "")
    primary_abi = values.get("android_device_primary_abi", "")
    build_fingerprint = values.get("android_device_build_fingerprint", "")
    boot_id = values.get("android_device_boot_id", "")
    device_kind = values.get("android_device_kind", "")
    if not serial:
        raise ContractVerificationError("Android device evidence is missing the serial")
    try:
        api = int(api_text)
    except ValueError as error:
        raise ContractVerificationError(
            f"Android device evidence has an invalid API: {api_text!r}"
        ) from error
    if api != 24 or primary_abi != "arm64-v8a":
        raise ContractVerificationError(
            "api24 profile requires real API 24 arm64-v8a device evidence, got "
            f"API {api} and ABI {primary_abi!r}"
        )
    if not build_fingerprint:
        raise ContractVerificationError("Android device evidence is missing the build fingerprint")
    if re.fullmatch(
        r"[0-9a-f]{8}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{12}",
        boot_id,
    ) is None:
        raise ContractVerificationError("Android device evidence has a missing or invalid boot ID")
    if device_kind not in {"emulator", "physical"}:
        raise ContractVerificationError(
            f"Android device evidence has an invalid device kind: {device_kind!r}"
        )
    return AndroidDeviceEvidence(
        path=path,
        serial=serial,
        api=api,
        primary_abi=primary_abi,
        build_fingerprint=build_fingerprint,
        boot_id=boot_id,
        device_kind=device_kind,
        sha256=hashlib.sha256(raw).hexdigest(),
    )


def verify_zero_global_failures(result_file: Path, root: ET.Element) -> None:
    if root.tag != "testsuite":
        raise ContractVerificationError(f"expected testsuite root in {result_file}, got {root.tag!r}")
    for attribute in ("failures", "errors"):
        raw_count = root.get(attribute)
        try:
            count = int(raw_count) if raw_count is not None else None
        except ValueError as error:
            raise ContractVerificationError(
                f"{result_file} has an invalid global {attribute} count: {raw_count!r}"
            ) from error
        if count is None:
            raise ContractVerificationError(f"{result_file} is missing the global {attribute} count")
        if count != 0:
            raise ContractVerificationError(
                f"{result_file} reports {count} global {attribute}"
            )
    for case in root.iter("testcase"):
        for tag in ("failure", "error"):
            if case.find(tag) is not None:
                raise ContractVerificationError(
                    f"{result_file} contains global {tag}: "
                    f"{case.get('classname', '')}#{case.get('name', '')}"
                )


def verify_contract(
    results_dir: Path,
    *,
    profile: str = "default",
    device_evidence_path: Path | None = None,
    run_marker_path: Path | None = None,
) -> ContractVerification:
    if profile not in CONTRACT_PROFILES:
        raise ContractVerificationError(f"unknown connected contract profile: {profile}")
    if profile == "api24":
        if device_evidence_path is None:
            raise ContractVerificationError("api24 profile requires --device-evidence")
        device_evidence = read_device_evidence(device_evidence_path)
    else:
        if device_evidence_path is not None:
            raise ContractVerificationError("--device-evidence is only valid with the api24 profile")
        device_evidence = None
    if run_marker_path is None:
        raise ContractVerificationError("connected run marker is required")
    try:
        if not run_marker_path.is_file():
            raise ContractVerificationError(
                f"connected run marker is missing or not a file: {run_marker_path}"
            )
        run_marker_mtime_ns = run_marker_path.stat().st_mtime_ns
    except OSError as error:
        raise ContractVerificationError(
            f"cannot read connected run marker {run_marker_path}: {error}"
        ) from error

    expected_contracts = (
        API24_REQUIRED_CONTRACTS if profile == "api24" else EXPECTED_CONTRACTS
    )
    labels = (
        API24_CONTRACT_LABELS
        if profile == "api24"
        else tuple(f"required_{index}" for index in range(1, len(expected_contracts) + 1))
    )
    conditional_contracts = API24_CONDITIONAL_CONTRACTS if profile == "api24" else ()
    result_files = sorted(results_dir.glob("TEST-*.xml"))
    if not result_files:
        raise ContractVerificationError(f"no TEST-*.xml under {results_dir}")
    for result_file in result_files:
        try:
            result_mtime_ns = result_file.stat().st_mtime_ns
        except OSError as error:
            raise ContractVerificationError(
                f"cannot inspect connected result time {result_file}: {error}"
            ) from error
        if result_mtime_ns <= run_marker_mtime_ns:
            raise ContractVerificationError(
                "connected result does not postdate connected run marker: "
                f"{result_file}"
            )

    tracked_contracts = (
        *expected_contracts,
        *GATE_ONLY_SKIPPED_CONTRACTS,
        *conditional_contracts,
    )
    matches: dict[tuple[str, str], list[tuple[Path, ET.Element]]] = {
        contract: [] for contract in tracked_contracts
    }
    allowed_skips = set((*GATE_ONLY_SKIPPED_CONTRACTS, *conditional_contracts))
    for result_file in result_files:
        try:
            root = ET.parse(result_file).getroot()
        except (ET.ParseError, OSError) as error:
            raise ContractVerificationError(f"cannot parse {result_file}: {error}") from error
        verify_zero_global_failures(result_file, root)
        if device_evidence is not None:
            try:
                evidence_mtime = device_evidence.path.stat().st_mtime_ns
                result_mtime = result_file.stat().st_mtime_ns
            except OSError as error:
                raise ContractVerificationError(
                    f"cannot compare device evidence and connected result times: {error}"
                ) from error
            if result_mtime < evidence_mtime:
                raise ContractVerificationError(
                    f"connected result predates Android device evidence: {result_file}"
                )
        for case in root.iter("testcase"):
            identity = (case.get("classname", ""), case.get("name", ""))
            if case.find("skipped") is not None and identity not in allowed_skips:
                raise ContractVerificationError(
                    "unexpected skipped connected test: "
                    f"{identity[0]}#{identity[1]} in {result_file}"
                )
            if identity in matches:
                matches[identity].append((result_file, case))

    verified: list[VerifiedContract] = []
    for label, (class_name, test_name) in zip(labels, expected_contracts, strict=True):
        contract_matches = matches[(class_name, test_name)]
        if len(contract_matches) != 1:
            raise ContractVerificationError(
                f"expected exactly one {class_name}#{test_name}, found {len(contract_matches)}"
            )
        result_file, case = contract_matches[0]
        failed_tags = [tag for tag in FAILURE_TAGS if case.find(tag) is not None]
        if failed_tags:
            raise ContractVerificationError(
                f"{class_name}#{test_name} ended with {','.join(failed_tags)}"
            )
        verified.append(
            VerifiedContract(
                label=label,
                class_name=class_name,
                test_name=test_name,
                result_file=result_file,
                elapsed_seconds=case.get("time", ""),
            )
        )

    for class_name, test_name in GATE_ONLY_SKIPPED_CONTRACTS:
        contract_matches = matches[(class_name, test_name)]
        if len(contract_matches) != 1:
            raise ContractVerificationError(
                f"expected exactly one gate-only {class_name}#{test_name}, "
                f"found {len(contract_matches)}"
            )
        _, case = contract_matches[0]
        failed_tags = [tag for tag in FAILURE_TAGS if case.find(tag) is not None]
        if failed_tags != ["skipped"]:
            raise ContractVerificationError(
                "gate-only contract must be skipped exactly once in the ordinary suite: "
                f"{class_name}#{test_name} ended with {failed_tags or ['passed']}"
            )

    for class_name, test_name in conditional_contracts:
        contract_matches = matches[(class_name, test_name)]
        if len(contract_matches) != 1:
            raise ContractVerificationError(
                f"expected exactly one conditional {class_name}#{test_name}, "
                f"found {len(contract_matches)}"
            )
        result_file, case = contract_matches[0]
        failed_tags = [tag for tag in FAILURE_TAGS if case.find(tag) is not None]
        if failed_tags != ["skipped"]:
            raise ContractVerificationError(
                "API 24 conditional contract must be skipped exactly once: "
                f"{class_name}#{test_name} ended with {failed_tags or ['passed']}"
            )
        verified.append(
            VerifiedContract(
                label="android_14_plus_manifest_capability",
                class_name=class_name,
                test_name=test_name,
                result_file=result_file,
                elapsed_seconds=case.get("time", ""),
                status="skipped_api24",
            )
        )
    return ContractVerification(
        tuple(verified),
        device_evidence=device_evidence,
        run_marker_path=run_marker_path,
        run_marker_mtime_ns=run_marker_mtime_ns,
    )


def parse_args() -> argparse.Namespace:
    parser = argparse.ArgumentParser()
    parser.add_argument(
        "--results-dir",
        type=Path,
        required=True,
        help="Gradle connected-test XML result directory",
    )
    parser.add_argument(
        "--profile",
        choices=CONTRACT_PROFILES,
        default="default",
        help="Required connected contract matrix. api24 requires --device-evidence.",
    )
    parser.add_argument("--device-evidence", type=Path)
    parser.add_argument(
        "--run-marker",
        type=Path,
        required=True,
        help="Marker created immediately before this connected-test invocation",
    )
    return parser.parse_args()


def main() -> int:
    args = parse_args()
    try:
        verification = verify_contract(
            args.results_dir,
            profile=args.profile,
            device_evidence_path=args.device_evidence,
            run_marker_path=args.run_marker,
        )
    except ContractVerificationError as error:
        print(f"android connected contract: {error}", file=sys.stderr)
        return 1

    print("android_connected_contract=passed")
    print("android_connected_contract_scope=required_contracts_only")
    print(
        "android_connected_gate_only_status="
        "skipped_in_suite_requires_separate_gate_evidence"
    )
    print(
        f"android_connected_gate_only_skipped_count={len(GATE_ONLY_SKIPPED_CONTRACTS)}"
    )
    for index, (class_name, test_name) in enumerate(
        GATE_ONLY_SKIPPED_CONTRACTS,
        start=1,
    ):
        print(
            f"android_connected_gate_only_{index}="
            f"{class_name}#{test_name}"
        )
        print(
            f"android_connected_gate_only_{index}_status="
            "skipped_requires_separate_gate"
        )
    print(f"android_connected_contract_profile={args.profile}")
    print(f"android_connected_contract_run_marker={verification.run_marker_path}")
    print(
        "android_connected_contract_run_marker_mtime_ns="
        f"{verification.run_marker_mtime_ns}"
    )
    if verification.device_evidence is not None:
        print(
            "android_connected_contract_device_evidence="
            f"{verification.device_evidence.path}"
        )
        print(f"android_connected_contract_device_serial={verification.device_evidence.serial}")
        print(f"android_connected_contract_device_api={verification.device_evidence.api}")
        print(
            "android_connected_contract_device_abi="
            f"{verification.device_evidence.primary_abi}"
        )
        print(
            "android_connected_contract_device_boot_id="
            f"{verification.device_evidence.boot_id}"
        )
        print(
            "android_connected_contract_device_kind="
            f"{verification.device_evidence.device_kind}"
        )
        print(
            "android_connected_contract_device_evidence_sha256="
            f"{verification.device_evidence.sha256}"
        )
    for index, contract in enumerate(verification.contracts, start=1):
        print(f"android_connected_contract_{index}_requirement={contract.label}")
        print(
            f"android_connected_contract_{index}="
            f"{contract.class_name}#{contract.test_name}"
        )
        print(f"android_connected_contract_{index}_status={contract.status}")
        print(
            f"android_connected_contract_{index}_time_seconds="
            f"{contract.elapsed_seconds}"
        )
        print(f"android_connected_contract_{index}_results={contract.result_file}")
    return 0


if __name__ == "__main__":
    raise SystemExit(main())
