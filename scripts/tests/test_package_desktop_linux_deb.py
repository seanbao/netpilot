import subprocess
import tempfile
import unittest
from pathlib import Path
from unittest.mock import patch

from scripts import package_desktop_linux_deb as deb


class DesktopPackageTest(unittest.TestCase):
    def setUp(self):
        temp = tempfile.TemporaryDirectory()
        self.addCleanup(temp.cleanup)
        self.work = Path(temp.name)
        self.root = self.work / "debian/netpilot"
        self.bundle = self.root / "opt/netpilot"
        lib = self.bundle / "lib"
        lib.mkdir(parents=True)
        for name in ("libflutter_linux_gtk.so", "libapp.so", "plugin.so.1"):
            (lib / name).write_bytes(b"\x7fELF")
        (lib / "native_assets.json").write_text("{}")

    def test_scans_both_executables_and_every_private_elf(self):
        depends = "libc6 (>= 2.34), libgtk-3-0t64 (>= 3.21.4)"
        with patch.object(subprocess, "run", return_value=subprocess.CompletedProcess(
                [], 0, f"shlibs:Depends={depends}\n", "")) as scan:
            self.assertEqual(deb.binary_dependencies(self.work, self.root), f"{depends}, libgl1")
        args = scan.call_args.args[0]
        self.assertIn(f"-l{self.bundle / 'lib'}", args)
        self.assertNotIn("--ignore-missing-info", args)
        inputs = {p.name for p in args if isinstance(p, Path)}
        self.assertEqual(inputs, {"netpilot", "netpilot-desktopd", "libflutter_linux_gtk.so",
                                  "libapp.so", "plugin.so.1"})

    def test_refuses_failed_scan_missing_library_and_unversioned_abi(self):
        for code, out, err in ((2, "", "scanner failed"), (0, "", "cannot find library plugin.so"),
                               (0, "shlibs:Depends=libc6, libgtk-3-0 (>= 3.0)", ""),
                               (0, "shlibs:Depends=libc6 (>= 2.34), libgtk-3-0", "")):
            with self.subTest(out=out, err=err), patch.object(
                    subprocess, "run", return_value=subprocess.CompletedProcess([], code, out, err)):
                with self.assertRaises((ValueError, RuntimeError)):
                    deb.binary_dependencies(self.work, self.root)

    def test_launcher_filename_matches_gtk_application_and_rejects_old_runner(self):
        self.assertIn("DBusActivatable=true", deb.LAUNCHER.splitlines())
        self.assertIn("Exec=/usr/bin/netpilot %U", deb.LAUNCHER.splitlines())
        runner = self.bundle / "netpilot"
        runner.write_bytes(b"\0app.netpilot.NetPilot\0")
        self.assertEqual(deb.launcher_filename(runner), "app.netpilot.NetPilot.desktop")
        runner.write_bytes(b"\0app.netpilot.desktop\0")
        with self.assertRaises(ValueError):
            deb.launcher_filename(runner)
