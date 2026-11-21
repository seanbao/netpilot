import io
import re
import shutil
import subprocess
import tarfile
import tempfile
import unittest
import xml.etree.ElementTree as ET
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

    @unittest.skipUnless(shutil.which("dpkg-deb"), "Debian packaging tools required")
    def test_packaged_tun_permissions(self):
        deb.install_tun_permissions(self.root)
        control = self.root / "DEBIAN"
        control.mkdir()
        (control / "control").write_text("Package: netpilot\nVersion: 1\nArchitecture: all\n"
                                        "Maintainer: NetPilot contributors\nDescription: Test fixture\n")
        archive = self.work / "test.deb"
        subprocess.run(["dpkg-deb", "--root-owner-group", "--build", self.root, archive],
                       capture_output=True, check=True)
        payload = subprocess.check_output(["dpkg-deb", "--fsys-tarfile", archive])
        with tarfile.open(fileobj=io.BytesIO(payload)) as tar:
            for name, mode in ((deb.TUN_HELPER, 0o755), (deb.TUN_POLICY, 0o644), (deb.RESOLVED_RULE, 0o644)):
                entry = tar.getmember(f"./{name}")
                self.assertTrue(entry.isfile())
                self.assertEqual((entry.uid, entry.gid, entry.mode), (0, 0, mode))
            policy = ET.fromstring(tar.extractfile(f"./{deb.TUN_POLICY}").read())
            rules = tar.extractfile(f"./{deb.RESOLVED_RULE}").read().decode()
        action, = policy.findall("action")
        self.assertEqual(action.attrib["id"], "app.netpilot.desktop.grant-tun")
        annotation, = action.findall("annotate")
        self.assertEqual((annotation.attrib["key"], annotation.text),
                         ("org.freedesktop.policykit.exec.path", "/opt/netpilot/netpilot-grant-tun"))
        self.assertEqual({n.tag: n.text for n in action.find("defaults")},
                         dict(allow_any="no", allow_inactive="no", allow_active="auth_admin_keep"))
        self.assertIn("if (subject.local && subject.active)", rules)
        self.assertIn("switch (action.id)", rules)
        self.assertEqual(re.findall(r'case "(.*?)":', rules), [
            "org.freedesktop.resolve1.set-dns-servers", "org.freedesktop.resolve1.set-domains",
            "org.freedesktop.resolve1.set-default-route", "org.freedesktop.resolve1.revert"])
        self.assertNotIn("default:", rules)
        self.assertEqual(rules.count("polkit.Result.YES"), 1)

    @unittest.skipUnless(Path("/bin/sh").is_file(), "POSIX shell required")
    def test_helper_accepts_no_arguments_or_environment_target(self):
        deb.install_tun_permissions(self.root)
        helper = self.root / deb.TUN_HELPER
        subprocess.run(["/bin/sh", "-n", helper], check=True)
        marker = self.work / "unexpected-execution"
        for args in (["--help"], ["/tmp/other-daemon"], ["cap_sys_admin=ep", str(marker)]):
            result = subprocess.run([helper, *args], env={"PATH": str(self.work),
                                    "NETPILOT_DESKTOPD_BIN": str(marker)}, capture_output=True)
            self.assertEqual(result.returncode, 2)
        self.assertFalse(marker.exists())
        script = helper.read_text()
        self.assertIn("daemon=/opt/netpilot/netpilot-desktopd\n", script)
        self.assertIn('-P "$daemon" -maxdepth 0 -type f -uid 0 -links 1 -perm 0755', script)
        self.assertEqual(script.splitlines()[-1], 'exec /usr/bin/env -i /usr/sbin/setcap cap_net_admin=ep "$daemon"')
        self.assertNotRegex(script, r'\$[1-9@*]|\$\{|\beval\b')
