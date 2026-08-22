from pathlib import Path
import subprocess
import tempfile
import unittest


ROOT = Path(__file__).resolve().parents[2]
CHECKER = ROOT / "scripts/assert_android_full_ui_cleanup_evidence.py"


def cleanup_output(
    *,
    status_code: int = 2,
    verification: str | None = "passed",
    lifecycle: str | None = "STOPPED",
    fixture_count: str | None = "0",
    export_count: str | None = "0",
    export_obligation_count: str | None = "0",
    export_obligation_before: str | None = "0",
    export_attempt_state_before: str | None = "not_attempted",
    export_attempt_state_after: str | None = "not_attempted",
    export_binding_state: str | None = "none",
    export_media_delta_count: str | None = "0",
    export_media_verified_count: str | None = "0",
    export_media_deleted_count: str | None = "0",
    export_media_already_absent_count: str | None = "0",
    callback_to_media_uri_match: str | None = "not_required",
    callback_uri_unavailable: str | None = "not_required",
    preexisting_document_deleted_count: str | None = "0",
    deleted_document_count: str | None = "0",
    duplicate_lifecycle: bool = False,
    repeat_bundle: bool = False,
) -> str:
    lines = [
        "INSTRUMENTATION_STATUS: class=app.netpilot.android.Cleanup",
        "INSTRUMENTATION_STATUS_CODE: 1",
    ]

    def append_bundle() -> None:
        if verification is not None:
            lines.append(
                "INSTRUMENTATION_STATUS: "
                f"netpilot_full_ui_cleanup_verification={verification}"
            )
        if lifecycle is not None:
            lines.append(
                "INSTRUMENTATION_STATUS: "
                f"netpilot_full_ui_cleanup_lifecycle={lifecycle}"
            )
            if duplicate_lifecycle:
                lines.append(
                    "INSTRUMENTATION_STATUS: "
                    f"netpilot_full_ui_cleanup_lifecycle={lifecycle}"
                )
        if fixture_count is not None:
            lines.append(
                "INSTRUMENTATION_STATUS: "
                f"netpilot_full_ui_cleanup_fixture_count={fixture_count}"
            )
        if export_count is not None:
            lines.append(
                "INSTRUMENTATION_STATUS: "
                f"netpilot_full_ui_cleanup_export_count={export_count}"
            )
        if export_obligation_count is not None:
            lines.append(
                "INSTRUMENTATION_STATUS: "
                "netpilot_full_ui_cleanup_export_obligation_count="
                f"{export_obligation_count}"
            )
        if export_obligation_before is not None:
            lines.append(
                "INSTRUMENTATION_STATUS: "
                "netpilot_full_ui_cleanup_export_obligation_before="
                f"{export_obligation_before}"
            )
        if export_attempt_state_before is not None:
            lines.append(
                "INSTRUMENTATION_STATUS: "
                "netpilot_full_ui_cleanup_export_attempt_state_before="
                f"{export_attempt_state_before}"
            )
        if export_attempt_state_after is not None:
            lines.append(
                "INSTRUMENTATION_STATUS: "
                "netpilot_full_ui_cleanup_export_attempt_state_after="
                f"{export_attempt_state_after}"
            )
        if export_binding_state is not None:
            lines.append(
                "INSTRUMENTATION_STATUS: "
                "netpilot_full_ui_cleanup_export_binding_state="
                f"{export_binding_state}"
            )
        if export_media_delta_count is not None:
            lines.append(
                "INSTRUMENTATION_STATUS: "
                "netpilot_full_ui_cleanup_export_media_delta_count="
                f"{export_media_delta_count}"
            )
        if export_media_verified_count is not None:
            lines.append(
                "INSTRUMENTATION_STATUS: "
                "netpilot_full_ui_cleanup_export_media_verified_count="
                f"{export_media_verified_count}"
            )
        if export_media_deleted_count is not None:
            lines.append(
                "INSTRUMENTATION_STATUS: "
                "netpilot_full_ui_cleanup_export_media_deleted_count="
                f"{export_media_deleted_count}"
            )
        if export_media_already_absent_count is not None:
            lines.append(
                "INSTRUMENTATION_STATUS: "
                "netpilot_full_ui_cleanup_export_media_already_absent_count="
                f"{export_media_already_absent_count}"
            )
        if callback_to_media_uri_match is not None:
            lines.append(
                "INSTRUMENTATION_STATUS: "
                "netpilot_full_ui_cleanup_callback_to_media_uri_match="
                f"{callback_to_media_uri_match}"
            )
        if callback_uri_unavailable is not None:
            lines.append(
                "INSTRUMENTATION_STATUS: "
                "netpilot_full_ui_cleanup_callback_uri_unavailable_after_delete="
                f"{callback_uri_unavailable}"
            )
        if preexisting_document_deleted_count is not None:
            lines.append(
                "INSTRUMENTATION_STATUS: "
                "netpilot_full_ui_cleanup_preexisting_document_deleted_count="
                f"{preexisting_document_deleted_count}"
            )
        if deleted_document_count is not None:
            lines.append(
                "INSTRUMENTATION_STATUS: "
                "netpilot_full_ui_cleanup_deleted_document_count="
                f"{deleted_document_count}"
            )
        lines.append(f"INSTRUMENTATION_STATUS_CODE: {status_code}")

    append_bundle()
    if repeat_bundle:
        append_bundle()
    lines.extend(("INSTRUMENTATION_STATUS_CODE: 0", "OK (1 test)"))
    return "\n".join(lines) + "\n"


class AndroidFullUiCleanupEvidenceTest(unittest.TestCase):
    def _run(
        self,
        output: str,
        *,
        require_completed_export_attempt: bool = False,
    ) -> subprocess.CompletedProcess[str]:
        with tempfile.TemporaryDirectory() as temporary:
            source = Path(temporary) / "instrumentation.txt"
            result = Path(temporary) / "contract.txt"
            source.write_text(output, encoding="utf-8")
            command = [
                "python3",
                str(CHECKER),
                "--input",
                str(source),
                "--out",
                str(result),
            ]
            if require_completed_export_attempt:
                command.append("--require-completed-export-attempt")
            completed = subprocess.run(
                command,
                cwd=ROOT,
                text=True,
                stdout=subprocess.PIPE,
                stderr=subprocess.PIPE,
                check=False,
            )
            if result.exists():
                self.assertEqual(completed.stdout, result.read_text(encoding="utf-8"))
            return completed

    def test_accepts_exact_code_two_cleanup_bundle(self) -> None:
        completed = self._run(cleanup_output())

        self.assertEqual(0, completed.returncode, completed.stderr)
        self.assertIn(
            "schema=netpilot.android-full-ui-cleanup-evidence.v3",
            completed.stdout,
        )
        self.assertIn("android_full_ui_cleanup_evidence_contract=passed", completed.stdout)
        self.assertIn("lifecycle=STOPPED", completed.stdout)
        self.assertIn("fixture_count=0", completed.stdout)
        self.assertIn("export_count=0", completed.stdout)
        self.assertIn("export_obligation_count=0", completed.stdout)
        self.assertIn("export_obligation_before=0", completed.stdout)
        self.assertIn("export_attempt_state_before=not_attempted", completed.stdout)
        self.assertIn("export_attempt_state_after=not_attempted", completed.stdout)
        self.assertIn("export_binding_state=none", completed.stdout)
        self.assertIn("export_media_delta_count=0", completed.stdout)
        self.assertIn("export_media_verified_count=0", completed.stdout)
        self.assertIn("export_media_deleted_count=0", completed.stdout)
        self.assertIn("export_media_already_absent_count=0", completed.stdout)
        self.assertIn("callback_to_media_uri_match=not_required", completed.stdout)
        self.assertIn(
            "callback_uri_unavailable_after_delete=not_required",
            completed.stdout,
        )
        self.assertIn("deleted_document_count=0", completed.stdout)

    def test_accepts_completed_export_receipt_with_no_active_obligation(self) -> None:
        completed = self._run(
            cleanup_output(
                export_attempt_state_before="completed",
                export_attempt_state_after="completed",
            ),
            require_completed_export_attempt=True,
        )

        self.assertEqual(0, completed.returncode, completed.stderr)
        self.assertIn("export_obligation_before=0", completed.stdout)
        self.assertIn("export_attempt_state_before=completed", completed.stdout)
        self.assertIn("export_attempt_state_after=completed", completed.stdout)

    def test_final_success_rejects_not_attempted_cleanup_receipt(self) -> None:
        completed = self._run(
            cleanup_output(),
            require_completed_export_attempt=True,
        )

        self.assertEqual(1, completed.returncode)
        self.assertIn("required completed export attempt", completed.stderr)

    def test_rejects_active_attempt_without_cleanup_obligation(self) -> None:
        completed = self._run(
            cleanup_output(
                export_attempt_state_before="active",
                export_attempt_state_after="active",
            )
        )

        self.assertEqual(1, completed.returncode)
        self.assertIn("attempt receipt is inconsistent", completed.stderr)

    def test_plain_println_marker_is_not_evidence(self) -> None:
        completed = self._run(
            "NETPILOT_FULL_UI_CLEANUP_VERIFICATION=passed "
            "lifecycle=STOPPED fixture_count=0\nOK (1 test)\n"
        )

        self.assertEqual(1, completed.returncode)
        self.assertIn("found 0", completed.stderr)

    def test_rejects_cleanup_fields_on_non_two_status_code(self) -> None:
        completed = self._run(cleanup_output(status_code=0))

        self.assertEqual(1, completed.returncode)
        self.assertIn("found 0", completed.stderr)

    def test_rejects_missing_verification_field(self) -> None:
        completed = self._run(cleanup_output(verification=None))

        self.assertEqual(1, completed.returncode)
        self.assertIn("cleanup_verification=None", completed.stderr)

    def test_rejects_running_lifecycle(self) -> None:
        completed = self._run(cleanup_output(lifecycle="RUNNING"))

        self.assertEqual(1, completed.returncode)
        self.assertIn("expected 'STOPPED'", completed.stderr)

    def test_rejects_remaining_fixture(self) -> None:
        completed = self._run(cleanup_output(fixture_count="1"))

        self.assertEqual(1, completed.returncode)
        self.assertIn("expected '0'", completed.stderr)

    def test_rejects_remaining_export(self) -> None:
        completed = self._run(cleanup_output(export_count="1"))

        self.assertEqual(1, completed.returncode)
        self.assertIn("expected '0'", completed.stderr)

    def test_rejects_remaining_export_cleanup_obligation(self) -> None:
        completed = self._run(cleanup_output(export_obligation_count="1"))

        self.assertEqual(1, completed.returncode)
        self.assertIn("expected '0'", completed.stderr)

    def test_rejects_export_media_delta_delete_mismatch(self) -> None:
        completed = self._run(
            cleanup_output(
                export_media_delta_count="1",
                export_media_deleted_count="0",
            )
        )

        self.assertEqual(1, completed.returncode)
        self.assertIn("raw/verified/deleted counts do not match", completed.stderr)

    def test_rejects_false_callback_media_closure(self) -> None:
        completed = self._run(
            cleanup_output(
                callback_to_media_uri_match="true",
                callback_uri_unavailable="false",
            )
        )

        self.assertEqual(1, completed.returncode)
        self.assertIn("closure evidence is inconsistent", completed.stderr)

    def test_accepts_bound_callback_media_closure(self) -> None:
        completed = self._run(
            cleanup_output(
                export_obligation_before="1",
                export_attempt_state_before="active",
                export_attempt_state_after="completed",
                export_binding_state="bound_callback_media_uri",
                export_media_delta_count="1",
                export_media_verified_count="1",
                export_media_deleted_count="1",
                callback_to_media_uri_match="true",
                callback_uri_unavailable="true",
                deleted_document_count="1",
            )
        )

        self.assertEqual(0, completed.returncode, completed.stderr)
        self.assertIn("export_obligation_before=1", completed.stdout)
        self.assertIn(
            "export_binding_state=bound_callback_media_uri",
            completed.stdout,
        )
        self.assertIn("export_media_delta_count=1", completed.stdout)
        self.assertIn("export_media_verified_count=1", completed.stdout)
        self.assertIn("export_media_deleted_count=1", completed.stdout)
        self.assertIn("export_media_already_absent_count=0", completed.stdout)
        self.assertIn("callback_to_media_uri_match=true", completed.stdout)
        self.assertIn(
            "callback_uri_unavailable_after_delete=true",
            completed.stdout,
        )
        self.assertIn("deleted_document_count=1", completed.stdout)

    def test_rejects_unbound_generation_hash_fallback_cleanup(self) -> None:
        completed = self._run(
            cleanup_output(
                export_obligation_before="1",
                export_attempt_state_before="active",
                export_attempt_state_after="completed",
                export_binding_state="unbound_generation_hash_fallback",
                export_media_delta_count="1",
                export_media_verified_count="1",
                export_media_deleted_count="1",
                callback_to_media_uri_match="not_available",
                callback_uri_unavailable="not_available",
                deleted_document_count="1",
            )
        )

        self.assertEqual(1, completed.returncode)
        self.assertIn("closure evidence is inconsistent", completed.stderr)

    def test_rejects_zero_delta_unbound_cleanup_and_retained_lease(self) -> None:
        completed = self._run(
            cleanup_output(
                export_obligation_before="1",
                export_attempt_state_before="active",
                export_attempt_state_after="completed",
                export_binding_state="unbound_generation_hash_fallback",
                callback_to_media_uri_match="not_available",
                callback_uri_unavailable="not_available",
            )
        )

        self.assertEqual(1, completed.returncode)
        self.assertIn("closure evidence is inconsistent", completed.stderr)

    def test_rejects_callback_only_checkpoint_recovery(self) -> None:
        completed = self._run(
            cleanup_output(
                export_obligation_before="1",
                export_attempt_state_before="active",
                export_attempt_state_after="completed",
                export_binding_state="callback_recorded_media_uri_recovered",
                export_media_delta_count="1",
                export_media_verified_count="1",
                export_media_deleted_count="1",
                callback_to_media_uri_match="true",
                callback_uri_unavailable="true",
                deleted_document_count="1",
            )
        )

        self.assertEqual(1, completed.returncode)
        self.assertIn("closure evidence is inconsistent", completed.stderr)

    def test_rejects_unbound_target_recorded_retry(self) -> None:
        completed = self._run(
            cleanup_output(
                export_obligation_before="1",
                export_attempt_state_before="active",
                export_attempt_state_after="completed",
                export_binding_state="unbound_target_recorded",
                export_media_delta_count="1",
                export_media_verified_count="1",
                export_media_deleted_count="1",
                callback_to_media_uri_match="not_available",
                callback_uri_unavailable="not_available",
                deleted_document_count="1",
            )
        )

        self.assertEqual(1, completed.returncode)
        self.assertIn("closure evidence is inconsistent", completed.stderr)

    def test_rejects_unbound_target_already_absent_retry(self) -> None:
        completed = self._run(
            cleanup_output(
                export_obligation_before="1",
                export_attempt_state_before="active",
                export_attempt_state_after="completed",
                export_binding_state="unbound_target_already_absent",
                export_media_already_absent_count="1",
                callback_to_media_uri_match="not_available",
                callback_uri_unavailable="not_available",
            )
        )

        self.assertEqual(1, completed.returncode)
        self.assertIn("closure evidence is inconsistent", completed.stderr)

    def test_accepts_bound_already_absent_cleanup(self) -> None:
        completed = self._run(
            cleanup_output(
                export_obligation_before="1",
                export_attempt_state_before="active",
                export_attempt_state_after="completed",
                export_binding_state="bound_already_absent",
                export_media_already_absent_count="1",
                callback_to_media_uri_match="true",
                callback_uri_unavailable="true",
            )
        )

        self.assertEqual(0, completed.returncode, completed.stderr)
        self.assertIn("export_binding_state=bound_already_absent", completed.stdout)
        self.assertIn("export_media_already_absent_count=1", completed.stdout)
        self.assertIn("callback_to_media_uri_match=true", completed.stdout)

    def test_rejects_missing_junit_ok_marker(self) -> None:
        completed = self._run(cleanup_output().replace("OK (1 test)\n", ""))

        self.assertEqual(1, completed.returncode)
        self.assertIn("exactly one OK (1 test)", completed.stderr)

    def test_rejects_failed_junit_status(self) -> None:
        completed = self._run(
            cleanup_output().replace(
                "INSTRUMENTATION_STATUS_CODE: 0\n",
                "INSTRUMENTATION_STATUS_CODE: -2\n",
            )
        )

        self.assertEqual(1, completed.returncode)
        self.assertIn("terminal code=0", completed.stderr)

    def test_rejects_duplicate_key_in_bundle(self) -> None:
        completed = self._run(cleanup_output(duplicate_lifecycle=True))

        self.assertEqual(1, completed.returncode)
        self.assertIn("duplicates key", completed.stderr)

    def test_rejects_multiple_cleanup_bundles(self) -> None:
        completed = self._run(cleanup_output(repeat_bundle=True))

        self.assertEqual(1, completed.returncode)
        self.assertIn("found 2", completed.stderr)


if __name__ == "__main__":
    unittest.main()
