#!/usr/bin/env python3
"""Verify the structured cleanup status bundle from the full physical UI gate."""

from __future__ import annotations

import argparse
from dataclasses import dataclass
from pathlib import Path
import re
import sys


STATUS_PREFIX = "INSTRUMENTATION_STATUS: "
STATUS_CODE_PREFIX = "INSTRUMENTATION_STATUS_CODE: "
STATUS_CODE = 2
VERIFICATION_KEY = "netpilot_full_ui_cleanup_verification"
LIFECYCLE_KEY = "netpilot_full_ui_cleanup_lifecycle"
FIXTURE_COUNT_KEY = "netpilot_full_ui_cleanup_fixture_count"
EXPORT_COUNT_KEY = "netpilot_full_ui_cleanup_export_count"
EXPORT_OBLIGATION_COUNT_KEY = "netpilot_full_ui_cleanup_export_obligation_count"
EXPORT_OBLIGATION_BEFORE_KEY = "netpilot_full_ui_cleanup_export_obligation_before"
EXPORT_ATTEMPT_STATE_BEFORE_KEY = (
    "netpilot_full_ui_cleanup_export_attempt_state_before"
)
EXPORT_ATTEMPT_STATE_AFTER_KEY = "netpilot_full_ui_cleanup_export_attempt_state_after"
EXPORT_BINDING_STATE_KEY = "netpilot_full_ui_cleanup_export_binding_state"
EXPORT_MEDIA_DELTA_COUNT_KEY = "netpilot_full_ui_cleanup_export_media_delta_count"
EXPORT_MEDIA_VERIFIED_COUNT_KEY = "netpilot_full_ui_cleanup_export_media_verified_count"
EXPORT_MEDIA_DELETED_COUNT_KEY = "netpilot_full_ui_cleanup_export_media_deleted_count"
EXPORT_MEDIA_ALREADY_ABSENT_COUNT_KEY = (
    "netpilot_full_ui_cleanup_export_media_already_absent_count"
)
CALLBACK_TO_MEDIA_URI_MATCH_KEY = (
    "netpilot_full_ui_cleanup_callback_to_media_uri_match"
)
CALLBACK_URI_UNAVAILABLE_KEY = (
    "netpilot_full_ui_cleanup_callback_uri_unavailable_after_delete"
)
PREEXISTING_DOCUMENT_DELETED_COUNT_KEY = (
    "netpilot_full_ui_cleanup_preexisting_document_deleted_count"
)
DELETED_DOCUMENT_COUNT_KEY = "netpilot_full_ui_cleanup_deleted_document_count"
NONNEGATIVE_INTEGER_PATTERN = re.compile(r"^(0|[1-9][0-9]*)$")
CONTRACT_KEYS = frozenset(
    (
        VERIFICATION_KEY,
        LIFECYCLE_KEY,
        FIXTURE_COUNT_KEY,
        EXPORT_COUNT_KEY,
        EXPORT_OBLIGATION_COUNT_KEY,
        EXPORT_OBLIGATION_BEFORE_KEY,
        EXPORT_ATTEMPT_STATE_BEFORE_KEY,
        EXPORT_ATTEMPT_STATE_AFTER_KEY,
        EXPORT_BINDING_STATE_KEY,
        EXPORT_MEDIA_DELTA_COUNT_KEY,
        EXPORT_MEDIA_VERIFIED_COUNT_KEY,
        EXPORT_MEDIA_DELETED_COUNT_KEY,
        EXPORT_MEDIA_ALREADY_ABSENT_COUNT_KEY,
        CALLBACK_TO_MEDIA_URI_MATCH_KEY,
        CALLBACK_URI_UNAVAILABLE_KEY,
        PREEXISTING_DOCUMENT_DELETED_COUNT_KEY,
        DELETED_DOCUMENT_COUNT_KEY,
    )
)


class FullUiCleanupEvidenceError(RuntimeError):
    """Raised when cleanup output does not prove the exact safe terminal state."""


@dataclass(frozen=True)
class VerifiedFullUiCleanupEvidence:
    lifecycle: str
    fixture_count: str
    export_count: str
    export_obligation_count: str
    export_obligation_before: int
    export_attempt_state_before: str
    export_attempt_state_after: str
    export_binding_state: str
    export_media_delta_count: int
    export_media_verified_count: int
    export_media_deleted_count: int
    export_media_already_absent_count: int
    callback_to_media_uri_match: str
    callback_uri_unavailable_after_delete: str
    preexisting_document_deleted_count: str
    deleted_document_count: int


def _parse_code_two_bundles(output: str) -> tuple[dict[str, str], ...]:
    pending: list[tuple[str, str]] = []
    bundles: list[dict[str, str]] = []
    for raw_line in output.splitlines():
        line = raw_line.rstrip("\r")
        if line.startswith(STATUS_PREFIX):
            payload = line[len(STATUS_PREFIX) :]
            if "=" in payload:
                key, value = payload.split("=", 1)
            else:
                key, value = "", payload
            pending.append((key, value))
            continue
        if not line.startswith(STATUS_CODE_PREFIX):
            continue
        raw_code = line[len(STATUS_CODE_PREFIX) :].strip()
        try:
            status_code = int(raw_code)
        except ValueError as error:
            raise FullUiCleanupEvidenceError(
                f"malformed instrumentation status code: {raw_code!r}"
            ) from error
        if status_code == STATUS_CODE:
            values: dict[str, str] = {}
            for key, value in pending:
                if not key:
                    raise FullUiCleanupEvidenceError(
                        "code=2 cleanup bundle contains a malformed status line"
                    )
                if key in values:
                    raise FullUiCleanupEvidenceError(
                        f"code=2 cleanup bundle duplicates key: {key}"
                    )
                values[key] = value
            bundles.append(values)
        pending = []
    return tuple(bundles)


def verify_cleanup_evidence(
    output: str,
    *,
    require_completed_export_attempt: bool = False,
) -> VerifiedFullUiCleanupEvidence:
    candidates = tuple(
        bundle
        for bundle in _parse_code_two_bundles(output)
        if CONTRACT_KEYS.intersection(bundle)
    )
    if len(candidates) != 1:
        raise FullUiCleanupEvidenceError(
            "expected exactly one code=2 cleanup verification bundle, "
            f"found {len(candidates)}"
        )
    bundle = candidates[0]
    expected = {
        VERIFICATION_KEY: "passed",
        LIFECYCLE_KEY: "STOPPED",
        FIXTURE_COUNT_KEY: "0",
        EXPORT_COUNT_KEY: "0",
        EXPORT_OBLIGATION_COUNT_KEY: "0",
        PREEXISTING_DOCUMENT_DELETED_COUNT_KEY: "0",
    }
    for key, value in expected.items():
        actual = bundle.get(key)
        if actual != value:
            raise FullUiCleanupEvidenceError(
                f"cleanup bundle has {key}={actual!r}, expected {value!r}"
            )
    numeric_values: dict[str, int] = {}
    for key in (
        EXPORT_OBLIGATION_BEFORE_KEY,
        EXPORT_MEDIA_DELTA_COUNT_KEY,
        EXPORT_MEDIA_VERIFIED_COUNT_KEY,
        EXPORT_MEDIA_DELETED_COUNT_KEY,
        EXPORT_MEDIA_ALREADY_ABSENT_COUNT_KEY,
        DELETED_DOCUMENT_COUNT_KEY,
    ):
        raw = bundle.get(key)
        if raw is None or NONNEGATIVE_INTEGER_PATTERN.fullmatch(raw) is None:
            raise FullUiCleanupEvidenceError(
                f"cleanup bundle has non-canonical non-negative count {key}={raw!r}"
            )
        numeric_values[key] = int(raw)
    before = numeric_values[EXPORT_OBLIGATION_BEFORE_KEY]
    raw_delta = numeric_values[EXPORT_MEDIA_DELTA_COUNT_KEY]
    verified_delta = numeric_values[EXPORT_MEDIA_VERIFIED_COUNT_KEY]
    deleted = numeric_values[EXPORT_MEDIA_DELETED_COUNT_KEY]
    already_absent = numeric_values[EXPORT_MEDIA_ALREADY_ABSENT_COUNT_KEY]
    if before not in (0, 1):
        raise FullUiCleanupEvidenceError(
            "cleanup export obligation-before count must be zero or one"
        )
    if not (raw_delta == verified_delta == deleted):
        raise FullUiCleanupEvidenceError(
            "cleanup export MediaStore raw/verified/deleted counts do not match"
        )
    if numeric_values[DELETED_DOCUMENT_COUNT_KEY] < deleted:
        raise FullUiCleanupEvidenceError(
            "cleanup total deleted-document count is smaller than export deletions"
        )
    callback_match = bundle.get(CALLBACK_TO_MEDIA_URI_MATCH_KEY)
    callback_unavailable = bundle.get(CALLBACK_URI_UNAVAILABLE_KEY)
    binding_state = bundle.get(EXPORT_BINDING_STATE_KEY)
    attempt_state_before = bundle.get(EXPORT_ATTEMPT_STATE_BEFORE_KEY)
    attempt_state_after = bundle.get(EXPORT_ATTEMPT_STATE_AFTER_KEY)
    valid_attempt_state = (
        before == 0
        and attempt_state_before == attempt_state_after
        and attempt_state_after in ("not_attempted", "completed")
    ) or (
        before == 1
        and attempt_state_before == "active"
        and attempt_state_after == "completed"
    )
    if not valid_attempt_state:
        raise FullUiCleanupEvidenceError(
            "cleanup export attempt receipt is inconsistent: "
            f"before={before} state_before={attempt_state_before!r} "
            f"state_after={attempt_state_after!r}"
        )
    if require_completed_export_attempt and attempt_state_after != "completed":
        raise FullUiCleanupEvidenceError(
            "cleanup evidence did not prove the required completed export attempt: "
            f"state_after={attempt_state_after!r}"
        )
    closure = (callback_match, callback_unavailable)
    valid_state = (
        binding_state == "none"
        and before == 0
        and raw_delta == deleted == already_absent == 0
        and closure == ("not_required", "not_required")
    ) or (
        binding_state == "bound_callback_media_uri"
        and before == 1
        and raw_delta == deleted == 1
        and already_absent == 0
        and closure == ("true", "true")
    ) or (
        binding_state == "bound_already_absent"
        and before == 1
        and raw_delta == deleted == 0
        and already_absent == 1
        and closure == ("true", "true")
    )
    if not valid_state:
        raise FullUiCleanupEvidenceError(
            "cleanup export obligation/binding closure evidence is inconsistent: "
            f"before={before} state={binding_state!r} raw={raw_delta} "
            f"verified={verified_delta} deleted={deleted} absent={already_absent} "
            f"callback={closure!r}"
        )
    if output.count("INSTRUMENTATION_STATUS_CODE: 0") != 1:
        raise FullUiCleanupEvidenceError(
            "cleanup JUnit did not report exactly one terminal code=0"
        )
    if output.count("OK (1 test)") != 1:
        raise FullUiCleanupEvidenceError(
            "cleanup JUnit did not report exactly one OK (1 test)"
        )
    for failed_code in ("-1", "-2", "-3", "-4"):
        if f"INSTRUMENTATION_STATUS_CODE: {failed_code}" in output:
            raise FullUiCleanupEvidenceError(
                f"cleanup JUnit reported failing status code {failed_code}"
            )
    return VerifiedFullUiCleanupEvidence(
        lifecycle=bundle[LIFECYCLE_KEY],
        fixture_count=bundle[FIXTURE_COUNT_KEY],
        export_count=bundle[EXPORT_COUNT_KEY],
        export_obligation_count=bundle[EXPORT_OBLIGATION_COUNT_KEY],
        export_obligation_before=before,
        export_attempt_state_before=attempt_state_before,
        export_attempt_state_after=attempt_state_after,
        export_binding_state=binding_state,
        export_media_delta_count=raw_delta,
        export_media_verified_count=verified_delta,
        export_media_deleted_count=deleted,
        export_media_already_absent_count=already_absent,
        callback_to_media_uri_match=callback_match,
        callback_uri_unavailable_after_delete=callback_unavailable,
        preexisting_document_deleted_count=bundle[
            PREEXISTING_DOCUMENT_DELETED_COUNT_KEY
        ],
        deleted_document_count=numeric_values[DELETED_DOCUMENT_COUNT_KEY],
    )


def parse_args() -> argparse.Namespace:
    parser = argparse.ArgumentParser()
    parser.add_argument("--input", type=Path, required=True)
    parser.add_argument("--out", type=Path)
    parser.add_argument(
        "--require-completed-export-attempt",
        action="store_true",
    )
    return parser.parse_args()


def main() -> int:
    args = parse_args()
    try:
        output = args.input.read_text(encoding="utf-8")
        verified = verify_cleanup_evidence(
            output,
            require_completed_export_attempt=(
                args.require_completed_export_attempt
            ),
        )
    except (OSError, UnicodeDecodeError, FullUiCleanupEvidenceError) as error:
        print(f"android full UI cleanup evidence contract: {error}", file=sys.stderr)
        return 1
    rendered = "\n".join(
        (
            "schema=netpilot.android-full-ui-cleanup-evidence.v3",
            "android_full_ui_cleanup_evidence_contract=passed",
            "cleanup_verification=passed",
            f"lifecycle={verified.lifecycle}",
            f"fixture_count={verified.fixture_count}",
            f"export_count={verified.export_count}",
            f"export_obligation_count={verified.export_obligation_count}",
            f"export_obligation_before={verified.export_obligation_before}",
            "export_attempt_state_before="
            f"{verified.export_attempt_state_before}",
            "export_attempt_state_after="
            f"{verified.export_attempt_state_after}",
            f"export_binding_state={verified.export_binding_state}",
            f"export_media_delta_count={verified.export_media_delta_count}",
            f"export_media_verified_count={verified.export_media_verified_count}",
            f"export_media_deleted_count={verified.export_media_deleted_count}",
            "export_media_already_absent_count="
            f"{verified.export_media_already_absent_count}",
            "callback_to_media_uri_match="
            f"{verified.callback_to_media_uri_match}",
            "callback_uri_unavailable_after_delete="
            f"{verified.callback_uri_unavailable_after_delete}",
            "preexisting_document_deleted_count="
            f"{verified.preexisting_document_deleted_count}",
            f"deleted_document_count={verified.deleted_document_count}",
            "",
        )
    )
    if args.out is not None:
        try:
            args.out.parent.mkdir(parents=True, exist_ok=True)
            args.out.write_text(rendered, encoding="utf-8")
        except OSError as error:
            print(
                f"android full UI cleanup evidence contract: cannot write {args.out}: "
                f"{error}",
                file=sys.stderr,
            )
            return 1
    print(rendered, end="")
    return 0


if __name__ == "__main__":
    raise SystemExit(main())
