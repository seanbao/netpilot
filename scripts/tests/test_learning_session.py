import json
import os
from pathlib import Path
import subprocess
import sys
import tempfile
import unittest

from scripts.compare_learning import REQUIRED
from scripts.learning_session import device_script, report


COMPONENT = "app.netpilot.android/.NetpilotVpnService"
START = 1_800_000_000
SCRIPT = Path(__file__).resolve().parents[1] / "learning_session.py"


def dump(pid=17, visits=0):
    return "\n".join([f"SERVICE private.example/.PrivateService abc pid={pid} userId=0", "  unlisted=67890"] +
                     [f"  {k}={visits if k == 'learningTCPVisits' else 0}" for k in sorted(REQUIRED)]) + "\n"


class LearningSessionTest(unittest.TestCase):
    """Exercise the generated shell locally using a simulated clock and service."""

    def setUp(self):
        tmp = tempfile.TemporaryDirectory()
        self.addCleanup(tmp.cleanup)
        self.work = Path(tmp.name) / "private session"
        self.work.mkdir(mode=0o700)
        self.script = self.work / "collect.sh"
        self.data = self.work / "data"
        (self.work / "clock").write_text(str(START))
        self.command("date", 'cat clock')
        self.command("sleep", '''
next=$(($(cat clock) + $1))
if [ -f jump ]; then next=$(cat jump); rm jump; fi
if [ -f stop_early ]; then touch STOP; fi
echo "$next" > clock
''')
        self.command("dumpsys", f'''
[ "$*" = "activity service {COMPONENT} routing-stats" ] || exit 3
offset=$(($(cat clock) - {START}))
cat "dump-$offset"
echo 'private diagnostic text' >&2
if [ -f fail-$offset ]; then exit 2; fi
''')

    def command(self, name, body):
        path = self.work / name
        path.write_text("#!/bin/sh\nset -eu\n" + body + "\n")
        path.chmod(0o700)

    def collect(self, values, interval=1, check=True):
        for i, value in enumerate(values):
            (self.work / f"dump-{i}").write_text(value)
        self.script.write_text(device_script(COMPONENT, len(values) - 1, interval))
        return subprocess.run(["sh", str(self.script)], env={**os.environ, "PATH": f"{self.work}:/usr/bin:/bin"},
                              check=check, capture_output=True, timeout=10)

    def test_cli_and_single_use_private_capture(self):
        subprocess.run([sys.executable, str(SCRIPT), "make-device-script", "--component", COMPONENT,
                        "--output", str(self.script)], check=True)
        self.assertIn("duration=172800", self.script.read_text())
        self.assertIn("interval=900", self.script.read_text())
        rows = [dump(visits=i) for i in range(6)]
        result = self.collect(rows, interval=2)
        self.assertEqual(result.stdout + result.stderr, b"")
        self.assertEqual(self.data.stat().st_mode & 0o777, 0o700)
        for path in self.data.iterdir():
            self.assertEqual(path.stat().st_mode & 0o077, 0)
            self.assertNotIn("private", path.read_text())
            self.assertNotIn("unlisted", path.read_text())
        self.assertNotEqual(self.collect(rows, interval=2, check=False).returncode, 0)
        parsed = json.loads(subprocess.check_output([sys.executable, str(SCRIPT), "report", str(self.data)]))
        self.assertTrue(parsed["completed"])
        self.assertTrue(parsed["coverage_complete"])
        self.assertEqual(parsed["valid_duration_seconds"], 5)
        self.assertEqual(parsed["sample_counts"], {"ok": 4})
        self.assertEqual(parsed["gaps"], [])
        self.assertEqual(len(parsed["segments"]), 1)
        self.assertEqual(parsed["segments"][0]["comparison"]["window"]["visits"]["TCPVisits"], 5)
        self.assertNotIn("pid", json.dumps(parsed))

    def test_plan_publish_crossing_second_keeps_actual_first_counter(self):
        self.command("mv", """
if [ "$1" = data/.plan ]; then
    echo "$(($(cat clock) + 1))" > clock
fi
exec /bin/mv "$@"
""")
        self.collect([dump(visits=i) for i in range(5)], interval=2)
        parsed = report(self.data)
        self.assertTrue(parsed["coverage_complete"])
        self.assertEqual(parsed["gaps"], [])
        self.assertEqual(parsed["valid_duration_seconds"], 4)
        self.assertEqual(parsed["sample_counts"], {"ok": 3})
        self.assertEqual(parsed["segments"][0]["comparison"]["window"]["visits"]["TCPVisits"], 4)

    def test_immediate_stop_keeps_plan_without_inventing_sample(self):
        (self.work / "STOP").touch()
        self.collect([dump(), dump()])
        parsed = report(self.data)
        self.assertEqual(parsed["status"], "stopped")
        self.assertEqual(parsed["sample_counts"], {})
        self.assertIsNone(parsed["last_sample_utc"])
        self.assertFalse(parsed["coverage_complete"])

    def test_process_restart_missing_service_and_counter_reset_split_segments(self):
        self.collect([dump(), dump(visits=4), dump(21), dump(21, 5), dump(21, 1), dump(21, 2),
                      "No services match private.example\n", dump(21, 3), dump(21, 5)])
        parsed = report(self.data)
        self.assertTrue(parsed["completed"])
        self.assertFalse(parsed["coverage_complete"])
        self.assertEqual(parsed["valid_duration_seconds"], 4)
        self.assertEqual([g["reason"] for g in parsed["gaps"]],
                         ["service_restarted", "reset_or_inconsistent_counts", "unavailable"])
        self.assertEqual([s["comparison"]["window"]["visits"]["TCPVisits"] for s in parsed["segments"]],
                         [4, 5, 1, 2])

    def test_bad_dumps_leave_only_fixed_failure_labels_and_times(self):
        (self.work / "fail-5").touch()
        self.collect([dump() + "  learningTCPVisits=1\n", dump() + "SERVICE private pid=30\n",
                      dump().replace("learningTCPVisits=0", "learningTCPVisits=private.example"),
                      dump().replace("learningTCPVisits=0", "learningTCPVisits=9223372036854775808"),
                      "SERVICE private pid=1\n", dump()])
        for path in sorted(self.data.glob("0*.txt")):
            self.assertRegex(path.read_text(), r"\Atime=[0-9]+\nstatus=[a-z_]+\n\Z")
        parsed = report(self.data)
        self.assertEqual(parsed["sample_counts"],
                         {"invalid": 3, "ambiguous_pid": 1, "incomplete": 1, "dump_failed": 1})
        self.assertEqual(parsed["segments"], [])
        self.assertEqual(parsed["valid_duration_seconds"], 0)

    def test_suspend_does_not_backfill_or_bridge_a_gap(self):
        (self.work / "jump").write_text(str(START + 6))
        self.collect([dump(visits=i) for i in range(9)], interval=2)
        parsed = report(self.data)
        self.assertEqual(parsed["sample_counts"], {"ok": 3})
        self.assertEqual(parsed["gaps"][0]["reason"], "sampling_gap")
        self.assertEqual(parsed["valid_duration_seconds"], 2)

    def test_clock_rollback_stops_the_session(self):
        (self.work / "jump").write_text(str(START - 2))
        self.collect([dump(), dump(), dump()])
        parsed = report(self.data)
        self.assertEqual(parsed["status"], "clock_changed")
        self.assertFalse(parsed["completed"])
        self.assertEqual(parsed["sample_counts"], {"ok": 1})

    def test_missing_snapshot_is_never_bridged(self):
        self.collect([dump(visits=i) for i in range(5)])
        (self.data / "000003.txt").unlink()
        parsed = report(self.data)
        self.assertEqual([s["duration_seconds"] for s in parsed["segments"]], [1, 1])
        self.assertEqual(parsed["gaps"][0]["reason"], "missing_sample")
        self.assertEqual(parsed["valid_duration_seconds"], 2)

    def test_suspend_past_deadline_stops_without_an_extra_capture(self):
        (self.work / "jump").write_text(str(START + 99))
        self.collect([dump(), dump()])
        parsed = report(self.data)
        self.assertTrue(parsed["completed"])
        self.assertFalse(parsed["coverage_complete"])
        self.assertEqual(parsed["sample_counts"], {"ok": 1})
        self.assertEqual(parsed["gaps"][0]["reason"], "no_final_sample")

    def test_stop_marker_and_loss_of_completion_marker(self):
        (self.work / "stop_early").touch()
        self.collect([dump(), dump(), dump()])
        parsed = report(self.data)
        self.assertFalse(parsed["completed"])
        self.assertEqual(parsed["status"], "stopped")
        (self.data / "finished.txt").unlink()
        unfinished = report(self.data)
        self.assertFalse(unfinished["completed"])
        self.assertEqual(unfinished["status"], "unfinished")
        self.assertIsNone(unfinished["ended_utc"])

    def test_rejects_injection_invalid_limits_and_tampered_files(self):
        for bad in ("", COMPONENT + "; echo hacked", "app/.foo", "name.package/$(id)", COMPONENT + "\n"):
            with self.assertRaises(ValueError):
                device_script(bad)
        for duration, interval in ((0, 1), (172801, 900), (100, -1)):
            with self.assertRaises(ValueError):
                device_script(COMPONENT, duration, interval)
        self.collect([dump(), dump()])
        with (self.data / "000001.txt").open("a") as f:
            f.write("extra=private.example\n")
        with self.assertRaises(ValueError) as error:
            report(self.data)
        self.assertNotIn("private", str(error.exception))


if __name__ == "__main__":
    unittest.main()
