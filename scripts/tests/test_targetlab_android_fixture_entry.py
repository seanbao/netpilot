"""Execute fixture-generator CLI boundaries; synthetic inputs are not device proof."""
import hashlib
import json
import os
from pathlib import Path
import subprocess
import sys
import tempfile
import unittest

ENTRY = Path(os.environ.get("NETPILOT_ANDROID_FIXTURE_ENTRY", Path(__file__).resolve().parents[1] / "targetlab/android_fixture.py"))

class AndroidFixtureEntryTest(unittest.TestCase):
    def manifest(self):
        run = "a" * 16
        result = {"schema_version": 2, "run_id": run, "proxy_address": "10.0.0.2:34567", "dns_address": "10.0.0.2:34568",
            "targets": [{"name": name, "scope": "business", "condition": condition,
                "url": f"https://{name}.business.{run}.targetlab.test:443"} for name, condition in
                [("alpha", "direct_only"), ("beta", "proxy_only"), ("gamma", "both"), ("delta", "both")]], "download_targets": []}
        for name in ("download", "download-control"):
            result["download_targets"].append({"name": name, "scope": "business",
                "condition": "proxy_stalls_body" if name == "download" else "both",
                "url": f"https://{name}.business.{run}.targetlab.test:443", "body_bytes": 1024 * 1024,
                "body_sha256": "b" * 64, "stall_after_bytes": 65536 if name == "download" else 0})
        return result

    def invoke(self, manifest=None, case=None, optimized=False):
        with tempfile.TemporaryDirectory() as folder:
            source, output = Path(folder) / "manifest.json", Path(folder) / "fixture.json"
            source.write_text(json.dumps(self.manifest() if manifest is None else manifest))
            command = [sys.executable] + (["-O"] if optimized else []) + [str(ENTRY), "--manifest", str(source), "--out", str(output)]
            if case is not None: command += ["--case", case]
            result = subprocess.run(command, capture_output=True, text=True, timeout=10)
            return result, output.read_bytes() if output.exists() else None

    def test_no_case_is_rejected_before_fixture_is_written(self):
        result, body = self.invoke()
        self.assertEqual(2, result.returncode)
        self.assertIsNone(body)
        self.assertIn("--case", result.stderr)

    def test_fixture_only_does_not_recommend_any_instrumentation(self):
        result, body = self.invoke(case="fixture-only")
        self.assertEqual(0, result.returncode, result.stderr)
        metadata = json.loads(result.stdout)
        self.assertEqual("fixture-only", metadata["selected_case"])
        self.assertNotIn("test_class", metadata)
        self.assertNotIn("instrumentation_arguments", metadata)
        self.assertEqual("not_selected", metadata["device_validation"])
        self.assertEqual(1, json.loads(body)["schema_version"])

    def test_download_case_emits_both_flags_and_binds_exact_fixture_bytes(self):
        result, body = self.invoke(case="download-controls")
        self.assertEqual(0, result.returncode, result.stderr)
        metadata = json.loads(result.stdout)
        self.assertEqual("download-controls", metadata["selected_case"])
        self.assertEqual("original_rules_no_grant", metadata["authorization_basis"])
        self.assertEqual("original_rules", metadata["optimization_scope"])
        self.assertEqual("app.netpilot.android.AndroidTargetLearningInstrumentedTest#controlledTargetsLearnThroughSystemVpn", metadata["test_class"])
        args = metadata["instrumentation_arguments"]
        self.assertEqual("true", args["netpilotTargetLearning"])
        self.assertEqual("true", args["netpilotTargetDownloadControls"])
        self.assertNotIn("netpilotScopedPublicLearning", args)
        self.assertEqual(hashlib.sha256(body).hexdigest(), metadata["sha256"])
        self.assertEqual(metadata["sha256"], args["netpilotTargetLabFixtureSha256"])
        self.assertEqual("not_run", metadata["device_validation"])

    def test_download_case_without_pair_is_rejected_without_artifact(self):
        value = self.manifest(); value.pop("download_targets")
        result, body = self.invoke(value, "download-controls")
        self.assertNotEqual(0, result.returncode)
        self.assertIsNone(body)

    def test_wrong_download_target_hash_size_stall_or_port_cannot_emit_runnable_plan(self):
        mutations = [lambda v: v["download_targets"].append(dict(v["download_targets"][0])),
            lambda v: v["download_targets"][0].update(body_bytes=65536),
            lambda v: v["download_targets"][0].update(body_sha256="not-a-hash"),
            lambda v: v["download_targets"][0].update(stall_after_bytes=0),
            lambda v: v["download_targets"][1].update(url=v["download_targets"][1]["url"].replace(":443", ":444")),
            lambda v: v["download_targets"][0].update(url=v["download_targets"][0]["url"] + "/foreign"),
            lambda v: v["download_targets"][0].update(url=v["download_targets"][0]["url"].replace("business", "calibration")),
            lambda v: v["download_targets"][0].update(url=v["download_targets"][0]["url"].replace("https://", "https://@")),
            lambda v: v["download_targets"][0].update(url=v["download_targets"][0]["url"] + "?"),
            lambda v: v["download_targets"][0].update(url=v["download_targets"][0]["url"] + "#")]
        for mutate in mutations:
            with self.subTest(mutate=mutate):
                value = self.manifest(); mutate(value)
                result, body = self.invoke(value, "download-controls")
                self.assertNotEqual(0, result.returncode)
                self.assertIsNone(body)

    def test_explicit_download_validation_survives_python_optimized_mode(self):
        value = self.manifest(); value["download_targets"][0]["body_bytes"] = 1
        result, body = self.invoke(value, "download-controls", optimized=True)
        self.assertNotEqual(0, result.returncode)
        self.assertIsNone(body)

    def test_retired_plain_case_cannot_be_requested(self):
        result, body = self.invoke(case="plain-learning")
        self.assertEqual(2, result.returncode)
        self.assertIsNone(body)

if __name__ == "__main__": unittest.main()
