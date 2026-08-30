from __future__ import annotations

from pathlib import Path
import subprocess
import sys
import tempfile
import textwrap
import unittest

from scripts.tests.fake_android_subprocess import (
    fake_android_subprocess_environment,
)


ROOT = Path(__file__).resolve().parents[2]
TOOL = ROOT / "scripts/assert_android_device_ui_ready.py"


class AndroidDeviceUiReadinessTest(unittest.TestCase):
    def _fake_adb(self, root: Path) -> tuple[Path, Path]:
        calls = root / "adb-calls.txt"
        adb = root / "fake-adb"
        adb.write_text(
            textwrap.dedent(
                r"""
                #!/usr/bin/env bash
                set -euo pipefail
                printf '%q ' "$@" >>"$FAKE_ADB_CALLS"
                printf '\n' >>"$FAKE_ADB_CALLS"
                if [[ "${FAKE_ADB_FAIL:-0}" == "1" ]]; then
                    printf 'raw-sensitive physical-serial Owner deviceLocked=1\n' >&2
                    exit 19
                fi
                case "$*" in
                    "-s physical-serial get-state")
                        printf '%s\n' "${FAKE_DEVICE_STATE:-device}"
                        ;;
                    "-s physical-serial shell am get-current-user")
                        current_user_calls="$(
                            grep -c 'shell am get-current-user' "$FAKE_ADB_CALLS" || true
                        )"
                        if [[ "$current_user_calls" -ge 2 &&
                            -n "${FAKE_CURRENT_USER_AFTER:-}" ]]; then
                            printf '%s\n' "$FAKE_CURRENT_USER_AFTER"
                        else
                            printf '%s\n' "${FAKE_CURRENT_USER:-0}"
                        fi
                        ;;
                    "-s physical-serial shell dumpsys power")
                        printf '  mWakefulness=%s\n' "${FAKE_WAKEFULNESS:-Awake}"
                        if [[ "${FAKE_DUPLICATE_WAKEFULNESS:-0}" == "1" ]]; then
                            printf '  mWakefulness=Awake\n'
                        fi
                        if [[ -n "${FAKE_VENDOR_WAKEFULNESS:-}" ]]; then
                            printf 'mWakefulness=%s\n' "$FAKE_VENDOR_WAKEFULNESS"
                        fi
                        ;;
                    "-s physical-serial shell dumpsys activity activities")
                        printf '    mKeyguardShowing=%s\n' \
                            "${FAKE_KEYGUARD_SHOWING:-false}"
                        printf '    mAodShowing=%s\n' "${FAKE_AOD_SHOWING:-false}"
                        ;;
                    "-s physical-serial shell dumpsys trust")
                        if [[ "${FAKE_TRUST_OTHER_USER:-0}" == "1" ]]; then
                            printf ' User "Owner" (id=0, flags=0x13): deviceLocked=0\n'
                        fi
                        current_marker=""
                        if [[ "${FAKE_TRUST_CURRENT_MARKER:-1}" == "1" ]]; then
                            current_marker=" (current)"
                        fi
                        printf ' User "%s" (id=%s, flags=%s)%s: deviceLocked=%s\n' \
                            "${FAKE_TRUST_USER_NAME:-Owner}" \
                            "${FAKE_TRUST_USER_ID:-${FAKE_CURRENT_USER:-0}}" \
                            "${FAKE_TRUST_USER_FLAGS:-0x13}" \
                            "$current_marker" \
                            "${FAKE_DEVICE_LOCKED:-0}"
                        ;;
                    *)
                        printf 'unexpected fake adb command\n' >&2
                        exit 97
                        ;;
                esac
                """
            ).lstrip(),
            encoding="utf-8",
        )
        adb.chmod(0o700)
        return adb, calls

    def _run(
        self,
        root: Path,
        output: Path | None = None,
        **overrides: str,
    ) -> tuple[subprocess.CompletedProcess[str], Path, Path]:
        adb, calls = self._fake_adb(root)
        output = root / "ui-readiness.txt" if output is None else output
        environment = fake_android_subprocess_environment(
            {
                "ADB_BIN": str(adb),
                "FAKE_ADB_CALLS": str(calls),
                **overrides,
            }
        )
        completed = subprocess.run(
            [
                sys.executable,
                str(TOOL),
                "--adb",
                str(adb),
                "--serial",
                "physical-serial",
                "--out",
                str(output),
            ],
            cwd=ROOT,
            env=environment,
            text=True,
            stdout=subprocess.PIPE,
            stderr=subprocess.PIPE,
            check=False,
        )
        return completed, output, calls

    def test_awake_unlocked_device_publishes_only_normalized_evidence(self) -> None:
        with tempfile.TemporaryDirectory() as temporary:
            completed, output, calls = self._run(Path(temporary))

            self.assertEqual(0, completed.returncode, completed.stderr)
            evidence = output.read_text(encoding="utf-8")
            self.assertEqual(evidence, completed.stdout)
            self.assertEqual(0o600, output.stat().st_mode & 0o777)
            self.assertIn("android_device_ui_ready=passed\n", evidence)
            self.assertIn("android_device_ui_wakefulness=Awake\n", evidence)
            self.assertIn("android_device_ui_keyguard_showing=false\n", evidence)
            self.assertIn("android_device_ui_aod_showing=false\n", evidence)
            self.assertIn("android_device_ui_device_locked=false\n", evidence)
            self.assertIn("android_device_ui_check_mutated_device=false\n", evidence)
            self.assertNotIn("physical-serial", evidence)
            self.assertNotIn("Owner", evidence)
            commands = calls.read_text(encoding="utf-8").splitlines()
            self.assertEqual(6, len(commands))
            self.assertTrue(all(line.startswith("-s physical-serial ") for line in commands))
            self.assertFalse(
                any(
                    token in f" {line} "
                    for line in commands
                    for token in (
                        " wakeup ",
                        " dismiss-keyguard ",
                        " input ",
                        " am start ",
                        " pm clear ",
                        " install ",
                    )
                )
            )

    def test_offline_sleeping_locked_or_keyguard_device_fails_closed(self) -> None:
        cases = (
            {"FAKE_DEVICE_STATE": "offline"},
            {"FAKE_WAKEFULNESS": "Asleep"},
            {"FAKE_WAKEFULNESS": "Asleep", "FAKE_VENDOR_WAKEFULNESS": "1"},
            {"FAKE_WAKEFULNESS": "1"},
            {"FAKE_KEYGUARD_SHOWING": "true"},
            {"FAKE_AOD_SHOWING": "true"},
            {"FAKE_DEVICE_LOCKED": "1"},
        )
        for overrides in cases:
            with self.subTest(overrides=overrides), tempfile.TemporaryDirectory() as temporary:
                completed, output, _ = self._run(Path(temporary), **overrides)
                self.assertNotEqual(0, completed.returncode)
                self.assertFalse(output.exists())
                self.assertIn("UI readiness failed", completed.stderr)

    def test_missing_or_ambiguous_framework_state_fails_closed(self) -> None:
        cases = (
            {"FAKE_DUPLICATE_WAKEFULNESS": "1"},
            {"FAKE_VENDOR_WAKEFULNESS": "0"},
            {"FAKE_DUPLICATE_WAKEFULNESS": "1", "FAKE_VENDOR_WAKEFULNESS": "1"},
            {"FAKE_CURRENT_USER": "not-a-user"},
            {"FAKE_ADB_FAIL": "1"},
            {"FAKE_TRUST_CURRENT_MARKER": "0"},
            {"FAKE_CURRENT_USER_AFTER": "10"},
        )
        for overrides in cases:
            with self.subTest(overrides=overrides), tempfile.TemporaryDirectory() as temporary:
                completed, output, _ = self._run(Path(temporary), **overrides)
                self.assertNotEqual(0, completed.returncode)
                self.assertFalse(output.exists())

    def test_oppo_numeric_wakefulness_corroborates_framework_awake_state(self) -> None:
        with tempfile.TemporaryDirectory() as temporary:
            completed, output, _ = self._run(Path(temporary), FAKE_VENDOR_WAKEFULNESS="1")

            self.assertEqual(0, completed.returncode, completed.stderr)
            self.assertIn("android_device_ui_wakefulness=Awake\n", output.read_text())

    def test_aosp_and_oppo_current_user_lock_formats_are_supported(self) -> None:
        cases = (
            {
                "FAKE_TRUST_USER_NAME": "Owner",
                "FAKE_TRUST_USER_FLAGS": "0x13",
                "FAKE_DEVICE_LOCKED": "false",
            },
            {
                "FAKE_TRUST_USER_NAME": "机主",
                "FAKE_TRUST_USER_FLAGS": "0x4c13",
                "FAKE_DEVICE_LOCKED": "0",
            },
            {
                "FAKE_CURRENT_USER": "10",
                "FAKE_TRUST_USER_ID": "10",
                "FAKE_TRUST_OTHER_USER": "1",
                "FAKE_DEVICE_LOCKED": "false",
            },
        )
        for overrides in cases:
            with self.subTest(overrides=overrides), tempfile.TemporaryDirectory() as temporary:
                completed, output, _ = self._run(Path(temporary), **overrides)
                self.assertEqual(0, completed.returncode, completed.stderr)
                self.assertTrue(output.is_file())

    def test_current_user_lock_proof_cannot_use_a_noncurrent_record(self) -> None:
        with tempfile.TemporaryDirectory() as temporary:
            completed, output, _ = self._run(
                Path(temporary),
                FAKE_TRUST_CURRENT_MARKER="0",
            )

            self.assertNotEqual(0, completed.returncode)
            self.assertFalse(output.exists())
            self.assertIn("current-user lock evidence", completed.stderr)

    def test_current_user_switch_during_queries_fails_closed(self) -> None:
        with tempfile.TemporaryDirectory() as temporary:
            completed, output, calls = self._run(
                Path(temporary),
                FAKE_CURRENT_USER_AFTER="10",
            )

            self.assertNotEqual(0, completed.returncode)
            self.assertFalse(output.exists())
            self.assertIn("current user changed", completed.stderr)
            self.assertEqual(
                2,
                calls.read_text(encoding="utf-8").count(
                    "shell am get-current-user"
                ),
            )

    def test_evidence_replacement_is_atomic_and_mode_is_always_private(self) -> None:
        with tempfile.TemporaryDirectory() as temporary:
            root = Path(temporary)
            output = root / "ui-readiness.txt"
            output.write_text("stale-pass\n", encoding="utf-8")
            output.chmod(0o644)

            completed, output, _ = self._run(root, output=output)

            self.assertEqual(0, completed.returncode, completed.stderr)
            self.assertNotIn("stale-pass", output.read_text(encoding="utf-8"))
            self.assertEqual(0o600, output.stat().st_mode & 0o777)
            self.assertEqual(
                [],
                list(root.glob(".ui-readiness.txt.*")),
            )

    def test_evidence_output_and_parent_symlinks_fail_closed(self) -> None:
        with tempfile.TemporaryDirectory() as temporary:
            root = Path(temporary)
            target = root / "target.txt"
            target.write_text("must-not-change\n", encoding="utf-8")
            output_link = root / "ui-readiness.txt"
            output_link.symlink_to(target)

            completed, _, _ = self._run(root, output=output_link)

            self.assertNotEqual(0, completed.returncode)
            self.assertEqual(
                "must-not-change\n",
                target.read_text(encoding="utf-8"),
            )
            self.assertIn("must not be a symbolic link", completed.stderr)

        with tempfile.TemporaryDirectory() as temporary:
            root = Path(temporary)
            real_parent = root / "real-evidence"
            real_parent.mkdir()
            linked_parent = root / "linked-evidence"
            linked_parent.symlink_to(real_parent, target_is_directory=True)
            output = linked_parent / "ui-readiness.txt"

            completed, _, _ = self._run(root, output=output)

            self.assertNotEqual(0, completed.returncode)
            self.assertFalse((real_parent / output.name).exists())
            self.assertIn("parent must not be a symbolic link", completed.stderr)

    def test_unsafe_serial_fails_before_adb(self) -> None:
        with tempfile.TemporaryDirectory() as temporary:
            root = Path(temporary)
            adb, calls = self._fake_adb(root)
            output = root / "ui-readiness.txt"
            environment = fake_android_subprocess_environment(
                {
                    "ADB_BIN": str(adb),
                    "FAKE_ADB_CALLS": str(calls),
                }
            )
            completed = subprocess.run(
                [
                    sys.executable,
                    str(TOOL),
                    "--adb",
                    str(adb),
                    "--serial",
                    "bad serial",
                    "--out",
                    str(output),
                ],
                cwd=ROOT,
                env=environment,
                text=True,
                stdout=subprocess.PIPE,
                stderr=subprocess.PIPE,
                check=False,
            )

            self.assertNotEqual(0, completed.returncode)
            self.assertFalse(calls.exists())
            self.assertFalse(output.exists())

    def test_adb_failure_does_not_leak_raw_device_output(self) -> None:
        with tempfile.TemporaryDirectory() as temporary:
            completed, output, _ = self._run(
                Path(temporary),
                FAKE_ADB_FAIL="1",
            )

            self.assertNotEqual(0, completed.returncode)
            self.assertFalse(output.exists())
            self.assertNotIn("raw-sensitive", completed.stderr)
            self.assertNotIn("physical-serial", completed.stderr)
            self.assertNotIn("Owner", completed.stderr)


if __name__ == "__main__":
    unittest.main()
