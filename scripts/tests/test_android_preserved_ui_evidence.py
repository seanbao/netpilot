import json
from pathlib import Path
import subprocess
import tempfile
import unittest
from unittest.mock import patch

from scripts.android_preserved_ui_evidence import (
    PreservedUiEvidenceError, collect, validate_manifest,
)


RUN = "1" * 32


def manifest():
    return {"schema": "preserved-ui-v1", "run": RUN, "cleanupVerified": True,
            "cleanupFailedSteps": [], "fullNativeResourceGateAccepted": False,
            "originalProfiles": ["private-original-profile"],
            "originalActive": "private-original-active"}


class AndroidPreservedUiEvidenceTest(unittest.TestCase):
    def test_collect_reads_exact_target_no_backup_path_and_writes_private_bytes(self):
        body = json.dumps(manifest()).encode()
        completed = subprocess.CompletedProcess([], 0, stdout=body, stderr=b"")
        with tempfile.TemporaryDirectory() as directory, patch(
                "scripts.android_preserved_ui_evidence.subprocess.run", return_value=completed) as run:
            out = Path(directory) / "owned-manifest.json"
            receipt = collect("mock-adb", "HOST_ONLY_DEVICE", RUN, out)
            self.assertEqual(["mock-adb", "-s", "HOST_ONLY_DEVICE", "exec-out", "run-as",
                              "app.netpilot.android", "cat", f"no_backup/preserved-ui/{RUN}/manifest.json"],
                             run.call_args.args[0])
            self.assertEqual(body, out.read_bytes())
            self.assertEqual(0o600, out.stat().st_mode & 0o777)
            self.assertNotIn("private-original", json.dumps(receipt))
            self.assertEqual(1, receipt["original_profile_count"])

    def test_wrong_run_incomplete_cleanup_and_native_claim_fail_without_public_private_data(self):
        for change in ({"run": "2" * 32}, {"cleanupVerified": False},
                       {"cleanupFailedSteps": [{"step": "owned_delete"}]},
                       {"fullNativeResourceGateAccepted": True}):
            value = {**manifest(), **change}
            with self.subTest(change=change), self.assertRaises(PreservedUiEvidenceError) as raised:
                validate_manifest(value, RUN)
            self.assertNotIn("private-original", str(raised.exception))
        body = json.dumps({**manifest(), "cleanupVerified": False}).encode()
        with tempfile.TemporaryDirectory() as directory, patch(
                "scripts.android_preserved_ui_evidence.subprocess.run",
                return_value=subprocess.CompletedProcess([], 0, stdout=body, stderr=b"")):
            out = Path(directory) / "failed-owned-manifest.json"
            with self.assertRaises(PreservedUiEvidenceError):
                collect("mock-adb", "HOST_ONLY_DEVICE", RUN, out)
            self.assertEqual(body, out.read_bytes(), "failure evidence must remain available privately")

    def test_invalid_identity_or_existing_output_never_reads_device_or_overwrites_evidence(self):
        with tempfile.TemporaryDirectory() as directory, patch(
                "scripts.android_preserved_ui_evidence.subprocess.run") as run:
            out = Path(directory) / "preserved.json"
            for serial, token in (("unsafe serial", RUN), ("HOST_ONLY_DEVICE", "../other")):
                with self.assertRaises(PreservedUiEvidenceError):
                    collect("mock-adb", serial, token, out)
            out.write_bytes(b"existing evidence")
            with self.assertRaises(PreservedUiEvidenceError):
                collect("mock-adb", "HOST_ONLY_DEVICE", RUN, out)
            self.assertEqual(b"existing evidence", out.read_bytes())
            run.assert_not_called()


if __name__ == "__main__":
    unittest.main()
