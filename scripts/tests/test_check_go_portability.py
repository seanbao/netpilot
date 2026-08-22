import os
from pathlib import Path
import subprocess
import tempfile
import textwrap
import unittest


ROOT = Path(__file__).resolve().parents[2]
SCRIPT = ROOT / "scripts" / "check-go-portability.sh"


class GoPortabilityCheckTest(unittest.TestCase):
    def test_cross_compiles_controlv1_for_linux_macos_and_windows_and_removes_binaries(self) -> None:
        with tempfile.TemporaryDirectory() as directory:
            root = Path(directory)
            result, record = self._run(root)

            self.assertEqual(0, result.returncode, result.stderr)
            calls = self._calls(record)
            expected = (
                ("linux", "386", "./internal/routing", "routing-linux-386.test"),
                ("linux", "386", "./internal/appservice", "appservice-linux-386.test"),
                ("linux", "386", "./internal/controlv1", "controlv1-linux-386.test"),
                ("linux", "386", "./mobile/netpilot", "mobile-netpilot-linux-386.test"),
                ("linux", "386", "./cmd/netpilot", "cmd-netpilot-linux-386.test"),
                ("darwin", "arm64", "./internal/routing", "routing-darwin-arm64.test"),
                ("darwin", "arm64", "./internal/appservice", "appservice-darwin-arm64.test"),
                ("darwin", "arm64", "./internal/controlv1", "controlv1-darwin-arm64.test"),
                ("darwin", "arm64", "./mobile/netpilot", "mobile-netpilot-darwin-arm64.test"),
                ("darwin", "arm64", "./cmd/netpilot", "cmd-netpilot-darwin-arm64.test"),
                ("windows", "amd64", "./internal/routing", "routing-windows-amd64.test.exe"),
                ("windows", "amd64", "./internal/appservice", "appservice-windows-amd64.test.exe"),
                ("windows", "amd64", "./internal/controlv1", "controlv1-windows-amd64.test.exe"),
                ("windows", "amd64", "./mobile/netpilot", "mobile-netpilot-windows-amd64.test.exe"),
                ("windows", "amd64", "./cmd/netpilot", "cmd-netpilot-windows-amd64.test.exe"),
            )
            self.assertEqual(len(expected), len(calls))
            for call, (goos, goarch, package, expected_output) in zip(
                calls,
                expected,
                strict=True,
            ):
                self.assertEqual(goos, call["GOOS"])
                self.assertEqual(goarch, call["GOARCH"])
                self.assertEqual("0", call["CGO_ENABLED"])
                arguments = call["ARG"]
                assert isinstance(arguments, list)
                self.assertEqual("test", arguments[0])
                self.assertIn("-c", arguments)
                self.assertEqual(package, arguments[-1])
                output = Path(arguments[arguments.index("-o") + 1])
                self.assertEqual(expected_output, output.name)
                self.assertFalse(output.parent.exists(), "temporary build directory leaked")

    def test_propagates_compile_failure_and_still_removes_build_directory(self) -> None:
        with tempfile.TemporaryDirectory() as directory:
            root = Path(directory)
            result, record = self._run(root, exit_code=23)

            self.assertEqual(23, result.returncode)
            calls = self._calls(record)
            self.assertEqual(1, len(calls))
            arguments = calls[0]["ARG"]
            assert isinstance(arguments, list)
            output = Path(arguments[arguments.index("-o") + 1])
            self.assertFalse(output.parent.exists(), "failed build directory leaked")

    @staticmethod
    def _calls(record: str) -> list[dict[str, str | list[str]]]:
        calls: list[dict[str, str | list[str]]] = []
        current: dict[str, str | list[str]] | None = None
        for line in record.splitlines():
            if line == "CALL":
                current = {"ARG": []}
                calls.append(current)
                continue
            if current is None:
                raise AssertionError(f"record entry appeared before CALL: {line}")
            key, value = line.split("=", 1)
            if key == "ARG":
                arguments = current[key]
                assert isinstance(arguments, list)
                arguments.append(value)
            else:
                current[key] = value
        return calls

    @staticmethod
    def _run(root: Path, *, exit_code: int = 0) -> tuple[subprocess.CompletedProcess[str], str]:
        fake_go = root / "fake-go"
        fake_go.write_text(
            textwrap.dedent(
                """\
                #!/usr/bin/env bash
                set -euo pipefail
                {
                    printf 'CALL\\n'
                    printf 'GOOS=%s\\n' "${GOOS:-}"
                    printf 'GOARCH=%s\\n' "${GOARCH:-}"
                    printf 'CGO_ENABLED=%s\\n' "${CGO_ENABLED:-}"
                    for argument in "$@"; do
                        printf 'ARG=%s\\n' "$argument"
                    done
                } >> "$FAKE_GO_RECORD"
                if [ "$FAKE_GO_EXIT_CODE" -ne 0 ]; then
                    exit "$FAKE_GO_EXIT_CODE"
                fi
                output=''
                previous=''
                for argument in "$@"; do
                    if [ "$previous" = '-o' ]; then
                        output="$argument"
                    fi
                    previous="$argument"
                done
                test -n "$output"
                printf 'fake test binary' > "$output"
                """
            ),
            encoding="utf-8",
        )
        fake_go.chmod(0o755)
        record_path = root / "go-record.txt"
        record_path.touch()
        environment = os.environ.copy()
        environment.update(
            {
                "GO_BINARY": str(fake_go),
                "TMPDIR": str(root),
                "FAKE_GO_RECORD": str(record_path),
                "FAKE_GO_EXIT_CODE": str(exit_code),
            }
        )
        result = subprocess.run(
            [str(SCRIPT)],
            cwd=root,
            env=environment,
            text=True,
            capture_output=True,
            check=False,
        )
        return result, record_path.read_text(encoding="utf-8")


if __name__ == "__main__":
    unittest.main()
