import io
import os
import shutil
import subprocess
import sys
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

    def test_scans_all_executables_and_every_private_elf(self):
        depends = "libc6 (>= 2.34), libgtk-3-0t64 (>= 3.21.4)"
        with patch.object(subprocess, "run", return_value=subprocess.CompletedProcess(
                [], 0, f"shlibs:Depends={depends}\n", "")) as scan:
            self.assertEqual(deb.binary_dependencies(self.work, self.root), f"{depends}, libgl1")
        args = scan.call_args.args[0]
        self.assertIn(f"-l{self.bundle / 'lib'}", args)
        self.assertNotIn("--ignore-missing-info", args)
        inputs = {p.name for p in args if isinstance(p, Path)}
        self.assertEqual(inputs, {"netpilot", "netpilot-desktopd", "netpilot-tun-launch", "libflutter_linux_gtk.so",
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
        (self.root / deb.TUN_LAUNCH).write_bytes(b"\x7fELF")
        (self.bundle / "netpilot-desktopd").write_bytes(b"\x7fELF")
        for hook, content in deb.HOOKS.items():
            (control / hook).write_text(content)
        deb.set_package_modes(self.root)
        archive = self.work / "test.deb"
        subprocess.run(["dpkg-deb", "--root-owner-group", "--build", self.root, archive],
                       capture_output=True, check=True)
        payload = subprocess.check_output(["dpkg-deb", "--fsys-tarfile", archive])
        with tarfile.open(fileobj=io.BytesIO(payload)) as tar:
            for name, mode in ((deb.TUN_HELPER, 0o755), (deb.TUN_POLICY, 0o644), (deb.TUN_LAUNCH, 0o755),
                               ("opt/netpilot/netpilot-desktopd", 0o755)):
                entry = tar.getmember(f"./{name}")
                self.assertTrue(entry.isfile())
                self.assertEqual((entry.uid, entry.gid, entry.mode), (0, 0, mode))
            policy = ET.fromstring(tar.extractfile(f"./{deb.TUN_POLICY}").read())
            self.assertFalse(any("/polkit-1/rules.d/" in name for name in tar.getnames()))
            helper = tar.extractfile(f"./{deb.TUN_HELPER}").read().decode()
            self.assertIn('launcher=/opt/netpilot/netpilot-tun-launch', helper)
            self.assertEqual([line for line in helper.splitlines() if "/setcap " in line],
                             ['/usr/bin/env -i /usr/sbin/setcap cap_net_admin=eip "$launcher"'])
        metadata = self.work / "metadata"
        subprocess.run(["dpkg-deb", "--control", archive, metadata], check=True)
        purge = (metadata / "postrm").read_text()
        self.assertIn('[ "$1" = purge ]', purge)
        self.assertIn('/usr/bin/rm -rf -- /var/lib/netpilot/tun-authorized-uids', purge)
        self.assertIn('/usr/bin/rmdir --ignore-fail-on-non-empty -- /var/lib/netpilot', purge)
        action, = policy.findall("action")
        self.assertEqual(action.attrib["id"], "app.netpilot.desktop.grant-tun")
        annotation, = action.findall("annotate")
        self.assertEqual((annotation.attrib["key"], annotation.text),
                         ("org.freedesktop.policykit.exec.path", "/opt/netpilot/netpilot-grant-tun"))
        self.assertEqual({n.tag: n.text for n in action.find("defaults")},
                         dict(allow_any="no", allow_inactive="no", allow_active="auth_admin_keep"))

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
        self.assertIn('/usr/bin/getent passwd "$uid"', script)
        self.assertIn('-P "$binary" -maxdepth 0 -type f -uid 0 -gid 0 -links 1 -perm 0755', script)
        self.assertIn('/usr/bin/mv -fT -- "$marker" "$auth/$uid"', script)
        for uid in (None, "", "0", "01", "-1", "+1", "1/other", "12 34", "1\n2", "99999999999"):
            with self.subTest(uid=uid):
                env = {} if uid is None else {"PKEXEC_UID": uid}
                self.assertEqual(subprocess.run([helper], env=env).returncode, 2)

    @unittest.skipUnless(sys.platform.startswith("linux"), "Linux grant helper required")
    def test_grant_publishes_exact_uid_and_purge_retires_authorizations(self):
        import pwd
        uid, gid = os.getuid(), os.getgid()
        account = next(entry for entry in pwd.getpwall() if entry.pw_uid > 0)
        tree = self.work / "install"
        bundle = tree / "opt/netpilot"
        bundle.mkdir(parents=True)
        (tree / "var/lib").mkdir(parents=True)
        for directory in (tree, tree / "opt", bundle, tree / "var", tree / "var/lib"):
            directory.chmod(0o755)
        for binary in ("netpilot-desktopd", "netpilot-tun-launch"):
            shutil.copyfile("/bin/true", bundle / binary)
            (bundle / binary).chmod(0o755)

        def in_fixture(script):
            return script.replace("/opt", str(tree / "opt")).replace("/var/lib", str(tree / "var/lib")).replace(
                " /var ", f" {tree}/var ").replace("in / ", f"in {tree} ")

        # Keep the shell checks and atomic publication intact. Map ownership
        # to the test user and record the requested capability operation.
        helper = self.work / "grant"
        script = in_fixture(deb.GRANT_TUN).replace("-uid 0", f"-uid {uid}").replace("-gid 0", f"-gid {gid}")
        script = script.replace("/usr/bin/chown 0:0", f"/usr/bin/chown {uid}:{gid}")
        script = script.replace("/usr/sbin/setcap", "/usr/bin/printf '%s\\n'")
        helper.write_text(script)
        env = {"PKEXEC_UID": str(account.pw_uid), "PATH": "/unused"}
        marker = tree / "var/lib/netpilot/tun-authorized-uids" / str(account.pw_uid)
        result = subprocess.run(["/bin/sh", helper], env=env, text=True, capture_output=True, check=True)
        self.assertEqual(result.stdout.splitlines(), ["cap_net_admin=eip", str(bundle / "netpilot-tun-launch")])
        self.assertEqual((marker.stat().st_mode & 0o7777, marker.stat().st_nlink), (0o644, 1))
        self.assertEqual(marker.parent.stat().st_mode & 0o7777, 0o755)
        inode = marker.stat().st_ino
        subprocess.run(["/bin/sh", helper], env=env, capture_output=True, check=True)
        self.assertNotEqual(inode, marker.stat().st_ino)
        marker.parent.chmod(0o775)
        self.assertNotEqual(subprocess.run(["/bin/sh", helper], env=env, capture_output=True).returncode, 0)
        marker.parent.chmod(0o755)
        postrm = self.work / "postrm"
        postrm.write_text(in_fixture(deb.POSTRM))
        subprocess.run(["/bin/sh", postrm, "remove"], env=env, check=True)
        self.assertTrue(marker.exists())
        subprocess.run(["/bin/sh", postrm, "purge"], env=env, check=True)
        self.assertFalse(marker.parent.parent.exists())


@unittest.skipUnless(shutil.which("cc") and sys.platform.startswith("linux"), "Linux C toolchain required")
class TunLauncherTest(unittest.TestCase):
    @classmethod
    def setUpClass(cls):
        temp = tempfile.TemporaryDirectory()
        cls.addClassCleanup(temp.cleanup)
        cls.launcher = Path(temp.name) / "launcher"
        wrappers = ("openat", "__openat_2", "fstat", "getuid", "geteuid", "syscall", "prctl", "fexecve")
        subprocess.run(["cc", "-O2", "-Wall", "-Wextra", "-Werror", deb.FLUTTER / "linux/tun_launch/netpilot_tun_launch.c",
                        Path(__file__).with_name("tun_launch_fixture.c"),
                        *(f"-Wl,--wrap={name}" for name in wrappers), "-o", cls.launcher], check=True)
        cls.mock = Path(temp.name) / "daemon"
        subprocess.run(["cc", "-x", "c", "-", "-o", cls.mock], input="""
#include <stdio.h>
int main(int argc, char **argv, char **env) {
    for (int i=0; i<argc; i++) puts(argv[i]);
    for (; *env; env++) puts(*env);
    return 0;
}
""", text=True, check=True)

    def setUp(self):
        temp = tempfile.TemporaryDirectory()
        self.addCleanup(temp.cleanup)
        self.root = Path(temp.name)
        self.auth = self.root / "var/lib/netpilot/tun-authorized-uids"
        self.auth.mkdir(parents=True)
        self.marker = self.auth / "1234"
        self.daemon = self.root / "opt/netpilot/netpilot-desktopd"
        self.daemon.parent.mkdir(parents=True)
        shutil.copyfile(self.mock, self.daemon)
        self.daemon.chmod(0o755)
        for folder in self.root.rglob("*"):
            if folder.is_dir():
                folder.chmod(0o755)
        self.env = {"TEST_LAUNCH_ROOT": str(self.root), "HOME": "/example/home", "LANG": "C",
                    "LD_BIND_NOW": "1", "NETPILOT_DESKTOPD_BIN": "/ignored", "GCONV_PATH": "/ignored", "PATH": "/unused"}

    def launch(self, *args):
        return subprocess.run([self.launcher, *args], env=self.env, capture_output=True, text=True)

    def test_unauthorized_user_and_unsafe_markers(self):
        (self.auth / "5678").touch()
        self.assertEqual(self.launch().returncode, 126)
        self.marker.symlink_to("5678")
        self.assertEqual(self.launch().returncode, 126)
        self.marker.unlink()
        os.link(self.auth / "5678", self.marker)
        self.assertEqual(self.launch().returncode, 126)
        self.marker.unlink()
        os.mkfifo(self.marker)
        self.assertEqual(self.launch().returncode, 126)
        self.marker.unlink()
        self.marker.touch(mode=0o644)
        self.marker.chmod(0o666)
        self.assertEqual(self.launch().returncode, 126)

    def test_every_ancestor_and_the_daemon_must_be_protected(self):
        self.marker.touch(mode=0o644)
        for directory in [self.root, *[self.root / rel for rel in
                ("var", "var/lib", "var/lib/netpilot", "var/lib/netpilot/tun-authorized-uids", "opt", "opt/netpilot")]]:
            with self.subTest(directory=directory):
                directory.chmod(0o775)
                self.assertEqual(self.launch().returncode, 126)
                directory.chmod(0o755)
                if directory != self.root:
                    real = directory.with_name(directory.name + "-moved")
                    directory.rename(real)
                    directory.symlink_to(real)
                    self.assertEqual(self.launch().returncode, 126)
                    directory.unlink()
                    real.rename(directory)
        real = self.daemon.with_suffix(".real")
        self.daemon.rename(real)
        self.daemon.symlink_to(real)
        self.assertEqual(self.launch().returncode, 126)
        self.daemon.unlink()
        os.link(real, self.daemon)
        self.assertEqual(self.launch().returncode, 126)
        self.daemon.unlink()
        self.daemon.write_text("invalid ELF")
        self.daemon.chmod(0o755)
        self.assertEqual(self.launch().returncode, 126)

    def test_authorized_mock_exec_with_and_without_launcher_capability(self):
        self.marker.touch(mode=0o644)
        args = ["--print-ready-json", "--gui-executable", "/opt/netpilot/netpilot"]
        for cap in (False, True):
            with self.subTest(cap=cap):
                if cap:
                    self.env["TEST_LAUNCH_CAP"] = "1"
                result = self.launch(*args)
                self.assertEqual(result.returncode, 0, result.stderr)
                self.assertEqual(result.stdout.splitlines(), [
                    "/opt/netpilot/netpilot-desktopd", *args,
                    "PATH=/usr/local/sbin:/usr/local/bin:/usr/sbin:/usr/bin:/sbin:/bin", "HOME=/example/home", "LANG=C"])
        for invalid in (["--unknown"], ["--gui-executable", "/other"], ["--runtime-dir", "relative"]):
            self.assertEqual(self.launch(*invalid).returncode, 126)
