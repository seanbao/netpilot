from __future__ import annotations

import io
import subprocess
import tempfile
import unittest
from pathlib import Path


REPO_ROOT = Path(__file__).resolve().parents[2]
SCRIPT = REPO_ROOT / "scripts/redact_android_runtime_log.py"


class AndroidRuntimeLogRedactionTest(unittest.TestCase):
    def test_redacts_private_runtime_shapes_without_erasing_event_text(self) -> None:
        namespace: dict[str, object] = {}
        exec(SCRIPT.read_text(encoding="utf-8"), namespace)
        source = io.StringIO(
            'I GoLog: [TCP] 10.0.0.2:40100 --> private.example:443 '
            'using Proxy[My private node] request=https://private.example/path '
            'uuid=123e4567-e89b-12d3-a456-426614174000 password="secret value"\n'
        )
        output = io.StringIO()

        counts = namespace["redact_stream"](source, output)
        rendered = output.getvalue()

        for private in (
            "10.0.0.2",
            "private.example",
            "My private node",
            "123e4567-e89b-12d3-a456-426614174000",
            "secret value",
        ):
            self.assertNotIn(private, rendered)
        self.assertIn("[TCP]", rendered)
        self.assertIn("<redacted-socket-endpoint>", rendered)
        self.assertIn("Proxy[<redacted-proxy>]", rendered)
        self.assertIn("<redacted-url>", rendered)
        self.assertGreaterEqual(counts["redacted_lines"], 1)

    def test_preserves_java_class_names_that_are_not_socket_endpoints(self) -> None:
        namespace: dict[str, object] = {}
        exec(SCRIPT.read_text(encoding="utf-8"), namespace)
        original = "I AndroidRuntime: at android.widget.FrameLayout.layout(FrameLayout.java:270)\n"
        redacted, counts = namespace["redact_line"](original)
        self.assertEqual(original, redacted)
        self.assertEqual(0, counts.total())

    def test_accessibility_dump_line_is_removed_wholesale(self) -> None:
        namespace: dict[str, object] = {}
        exec(SCRIPT.read_text(encoding="utf-8"), namespace)
        redacted, counts = namespace["redact_line"](
            "I AccessibilityNodeInfoDumper: text=private-profile\n"
        )
        self.assertEqual("[redacted sensitive log line]\n", redacted)
        self.assertEqual(1, counts["sensitive_line"])

    def test_file_mode_is_atomic_and_writes_compatible_receipt(self) -> None:
        with tempfile.TemporaryDirectory() as directory:
            root = Path(directory)
            source = root / "runtime.log"
            report = root / "redaction.txt"
            source.write_text(
                "I GoLog: host=private.example Proxy[private node]\n",
                encoding="utf-8",
            )
            completed = subprocess.run(
                [
                    "python3",
                    str(SCRIPT),
                    "--input",
                    str(source),
                    "--report",
                    str(report),
                ],
                text=True,
                capture_output=True,
                check=False,
            )
            self.assertEqual(0, completed.returncode, completed.stderr)
            self.assertNotIn("private.example", source.read_text(encoding="utf-8"))
            self.assertNotIn("private node", source.read_text(encoding="utf-8"))
            receipt = report.read_text(encoding="utf-8")
            self.assertIn("runtime_log_redaction=passed", receipt)
            self.assertIn("log_evidence_redaction=passed", receipt)

    def test_stream_mode_never_writes_raw_values(self) -> None:
        completed = subprocess.run(
            ["python3", str(SCRIPT), "--stream"],
            input="I GoLog: 192.0.2.1:443 using Proxy[private]\n",
            text=True,
            capture_output=True,
            check=False,
        )
        self.assertEqual(0, completed.returncode, completed.stderr)
        self.assertNotIn("192.0.2.1", completed.stdout)
        self.assertNotIn("Proxy[private]", completed.stdout)

    def test_redaction_is_idempotent(self) -> None:
        namespace: dict[str, object] = {}
        exec(SCRIPT.read_text(encoding="utf-8"), namespace)
        original = (
            "I GoLog: server=private.example 192.0.2.1:443 "
            "Proxy[private] password=secret\n"
        )
        first, first_counts = namespace["redact_line"](original)
        second, second_counts = namespace["redact_line"](first)
        self.assertEqual(first, second)
        self.assertGreater(first_counts.total(), 0)
        self.assertEqual(0, second_counts.total())


if __name__ == "__main__":
    unittest.main()
