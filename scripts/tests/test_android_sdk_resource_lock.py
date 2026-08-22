import fcntl
import os
from pathlib import Path
import select
import signal
import subprocess
import sys
import tempfile
import time
import unittest


ROOT = Path(__file__).resolve().parents[2]
WRAPPER = ROOT / "scripts/with-android-sdk-resource-lock.sh"


class AndroidSDKResourceLockTest(unittest.TestCase):
    def launch_command(self, root, command):
        env = os.environ.copy()
        env["NETPILOT_TOOLCHAINS"] = str(root)
        return subprocess.Popen(
            ["/usr/bin/bash", "-p", str(WRAPPER), *command],
            env=env, stdout=subprocess.PIPE, stderr=subprocess.PIPE, text=True,
        )

    def launch(self, root, marker, code=0):
        return self.launch_command(
            root, [sys.executable, "-c",
             "import pathlib,sys; pathlib.Path(sys.argv[1]).write_text('ran'); sys.exit(int(sys.argv[2]))",
             str(marker), str(code)],
        )

    def wait_for_path(self, path):
        deadline = time.monotonic() + 5
        while not path.exists() and time.monotonic() < deadline:
            time.sleep(0.01)
        self.assertTrue(path.exists(), f"child did not create {path.name}")

    def test_foreground_command_holds_resource_until_exit(self):
        with tempfile.TemporaryDirectory() as directory:
            root = Path(directory).resolve()
            ready = root / "foreground-ready"
            release = root / "release-foreground"
            marker = root / "next-ran"
            foreground = self.launch_command(root, [
                sys.executable, "-c",
                "import pathlib,sys,time; "
                "pathlib.Path(sys.argv[1]).write_text('ready'); "
                "release=pathlib.Path(sys.argv[2]); "
                "deadline=time.monotonic()+10\n"
                "while not release.exists() and time.monotonic()<deadline: time.sleep(0.01)",
                str(ready), str(release),
            ])
            following = None
            try:
                self.wait_for_path(ready)
                probe = subprocess.run(
                    ["/usr/bin/flock", "--nonblock", "--",
                     str(root / ".android-sdk-resource.lock"), "/usr/bin/true"],
                    capture_output=True, text=True, timeout=5,
                )
                self.assertEqual(1, probe.returncode, probe.stdout + probe.stderr)
                following = self.launch(root, marker)
                self.assertEqual("verify_local_android_sdk_resource=waiting\n",
                                 following.stdout.readline())
                with self.assertRaises(subprocess.TimeoutExpired):
                    following.wait(timeout=0.2)
                self.assertFalse(marker.exists())
                release.touch()
                output, error = foreground.communicate(timeout=5)
                self.assertEqual(0, foreground.returncode, output + error)
                output, error = following.communicate(timeout=5)
                self.assertEqual(0, following.returncode, output + error)
                self.assertEqual("ran", marker.read_text())
            finally:
                release.touch()
                for child in (foreground, following):
                    if child is None:
                        continue
                    try:
                        child.communicate(timeout=5)
                    except subprocess.TimeoutExpired:
                        child.kill()
                        child.communicate()

    def test_background_daemon_does_not_keep_resource_after_launcher_exits(self):
        with tempfile.TemporaryDirectory() as directory:
            root = Path(directory).resolve()
            pid_path = root / "daemon-pid"
            ready = root / "daemon-ready"
            launcher = self.launch_command(root, [
                sys.executable, "-c",
                "import pathlib,subprocess,sys; "
                "daemon=subprocess.Popen([sys.executable,'-c',"
                "'import pathlib,signal,sys; pathlib.Path(sys.argv[1]).write_text(\"ready\"); signal.pause()',"
                "sys.argv[2]], stdin=subprocess.DEVNULL, stdout=subprocess.DEVNULL, "
                "stderr=subprocess.DEVNULL, close_fds=False); "
                "pathlib.Path(sys.argv[1]).write_text(str(daemon.pid))",
                str(pid_path), str(ready),
            ])
            daemon_pidfd = None
            try:
                output, error = launcher.communicate(timeout=5)
                self.assertEqual(0, launcher.returncode, output + error)
                self.wait_for_path(ready)
                # Keep a handle to precisely this test's live daemon, including
                # when cleaning up the expected failure against the old wrapper.
                daemon_pidfd = os.pidfd_open(int(pid_path.read_text()))
                self.assertFalse(select.select([daemon_pidfd], [], [], 0)[0],
                                 "daemon exited before the lock was probed")
                probe = subprocess.run(
                    ["/usr/bin/flock", "--nonblock", "--",
                     str(root / ".android-sdk-resource.lock"), "/usr/bin/true"],
                    capture_output=True, text=True, timeout=5,
                )
                self.assertEqual(
                    0, probe.returncode,
                    "background daemon inherited the Android SDK lock after its launcher exited\n"
                    + probe.stdout + probe.stderr,
                )
                self.assertFalse(select.select([daemon_pidfd], [], [], 0)[0],
                                 "daemon must remain alive while the resource is released")
            finally:
                if launcher.poll() is None:
                    launcher.kill()
                launcher.communicate()
                if daemon_pidfd is None and pid_path.exists():
                    try:
                        daemon_pidfd = os.pidfd_open(int(pid_path.read_text()))
                    except ProcessLookupError:
                        pass
                if daemon_pidfd is not None:
                    try:
                        if not select.select([daemon_pidfd], [], [], 0)[0]:
                            signal.pidfd_send_signal(daemon_pidfd, signal.SIGTERM)
                            if not select.select([daemon_pidfd], [], [], 5)[0]:
                                signal.pidfd_send_signal(daemon_pidfd, signal.SIGKILL)
                                self.assertTrue(select.select([daemon_pidfd], [], [], 5)[0],
                                                "test daemon did not terminate")
                    finally:
                        os.close(daemon_pidfd)

    def test_held_resource_prevents_child_execution_until_release(self):
        with tempfile.TemporaryDirectory() as directory:
            root = Path(directory).resolve()
            marker = root / "child-ran"
            with (root / ".android-sdk-resource.lock").open("w") as held:
                fcntl.flock(held, fcntl.LOCK_EX)
                child = self.launch(root, marker)
                try:
                    self.assertEqual("verify_local_android_sdk_resource=waiting\n",
                                     child.stdout.readline())
                    with self.assertRaises(subprocess.TimeoutExpired):
                        child.wait(timeout=0.2)
                    self.assertFalse(marker.exists())
                    fcntl.flock(held, fcntl.LOCK_UN)
                    output, error = child.communicate(timeout=10)
                    self.assertEqual(0, child.returncode, output + error)
                    self.assertEqual("ran", marker.read_text())
                finally:
                    if child.poll() is None:
                        child.kill()
                    child.communicate()

    def test_child_failure_propagates_and_releases_resource(self):
        with tempfile.TemporaryDirectory() as directory:
            root = Path(directory).resolve()
            failed = self.launch(root, root / "failed", code=7)
            output, error = failed.communicate(timeout=10)
            self.assertEqual(7, failed.returncode, output + error)
            next_child = self.launch(root, root / "next")
            output, error = next_child.communicate(timeout=10)
            self.assertEqual(0, next_child.returncode, output + error)
            self.assertTrue((root / "next").exists())

    def test_symlink_lock_is_rejected_without_running_child(self):
        with tempfile.TemporaryDirectory() as directory:
            root = Path(directory).resolve()
            (root / ".android-sdk-resource.lock").symlink_to(root / "target")
            marker = root / "child-ran"
            child = self.launch(root, marker)
            output, error = child.communicate(timeout=10)
            self.assertEqual(64, child.returncode, output + error)
            self.assertFalse(marker.exists())
            self.assertFalse((root / "target").exists())
