import os
from pathlib import Path
import subprocess
import tempfile
import textwrap
import unittest


ROOT = Path(__file__).resolve().parents[2]
SCRIPT = ROOT / "scripts" / "run-go-fuzz.sh"


class RunGoFuzzTest(unittest.TestCase):
    def test_writes_atomic_complete_manifest_only_after_every_target_passes(self) -> None:
        with tempfile.TemporaryDirectory() as directory:
            root = Path(directory)
            summary = root / "evidence" / "summary.txt"
            result, invocations = self._run(root, summary=summary)

            self.assertEqual(0, result.returncode, result.stdout + result.stderr)
            self.assertEqual(15, len(invocations))
            evidence = summary.read_text(encoding="utf-8")
            self.assertIn("go_fuzz_contract=passed\n", evidence)
            self.assertIn("go_fuzz_duration_per_target=1x\n", evidence)
            self.assertIn("go_fuzz_target_count=15\n", evidence)
            self.assertIn("go_fuzz_completed_count=15\n", evidence)
            target_lines = [
                line
                for line in evidence.splitlines()
                if line.startswith("go_fuzz_target_")
                and line.split("=", 1)[0].removeprefix("go_fuzz_target_").isdigit()
            ]
            self.assertEqual(15, len(target_lines))
            self.assertEqual([], list(summary.parent.glob(".go-fuzz-summary.*")))

    def test_failed_target_leaves_no_passing_manifest(self) -> None:
        with tempfile.TemporaryDirectory() as directory:
            root = Path(directory)
            summary = root / "evidence" / "summary.txt"
            result, invocations = self._run(root, summary=summary, fail_at=4)

            self.assertEqual(7, result.returncode, result.stdout + result.stderr)
            self.assertEqual(4, len(invocations))
            self.assertFalse(summary.exists())

    @staticmethod
    def _run(
        root: Path,
        *,
        summary: Path,
        fail_at: int = 0,
    ) -> tuple[subprocess.CompletedProcess[str], list[str]]:
        fake_bin = root / "bin"
        fake_bin.mkdir()
        state = root / "count.txt"
        log = root / "go.log"
        go = fake_bin / "go"
        go.write_text(
            textwrap.dedent(
                """\
                #!/usr/bin/env bash
                set -euo pipefail
                count=0
                if [[ -f "$FAKE_GO_STATE" ]]; then
                    count="$(cat "$FAKE_GO_STATE")"
                fi
                count=$((count + 1))
                printf '%s\n' "$count" > "$FAKE_GO_STATE"
                printf '%q ' "$@" >> "$FAKE_GO_LOG"
                printf '\n' >> "$FAKE_GO_LOG"
                if [[ "$FAKE_GO_FAIL_AT" != "0" && "$count" == "$FAKE_GO_FAIL_AT" ]]; then
                    exit 7
                fi
                """
            ),
            encoding="utf-8",
        )
        go.chmod(0o755)
        result = subprocess.run(
            ["bash", str(SCRIPT)],
            cwd=ROOT,
            env={
                **os.environ,
                "PATH": f"{fake_bin}:{os.environ['PATH']}",
                "FUZZ_TIME": "1x",
                "FUZZ_SUMMARY": str(summary),
                "FAKE_GO_STATE": str(state),
                "FAKE_GO_LOG": str(log),
                "FAKE_GO_FAIL_AT": str(fail_at),
            },
            capture_output=True,
            text=True,
            check=False,
        )
        invocations = log.read_text(encoding="utf-8").splitlines()
        return result, invocations


if __name__ == "__main__":
    unittest.main()
