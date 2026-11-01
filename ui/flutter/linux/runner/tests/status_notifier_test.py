"""Run against the release bundle on a private X server: xvfb-run -a /usr/bin/python3 <this file>."""

import json
import os
from pathlib import Path
import shutil
import signal
import socket
import struct
import subprocess
import tempfile
import time
import unittest

from gi.repository import Gio, GLib
from Xlib import X, Xutil, display, protocol


APP = "app.netpilot.NetPilot"
ITEM = "org.kde.StatusNotifierItem"
MENU = "com.canonical.dbusmenu"
WATCHER = "org.kde.StatusNotifierWatcher"
DBUS = "org.freedesktop.DBus"
WATCHER_XML = f"""<node><interface name="{WATCHER}"><method name="RegisterStatusNotifierItem">
    <arg type="s" direction="in"/></method></interface></node>"""
PROFILE = Path(__file__).resolve().parents[5] / "fixtures/mihomo/basic.yaml"
BUNDLE = Path(__file__).resolve().parents[3] / "build/linux/x64/release/bundle/netpilot"


def wait_for(probe, description):
    deadline = time.monotonic() + 15
    context = GLib.MainContext.default()
    while time.monotonic() < deadline:
        while context.iteration(False):
            pass
        result = probe()
        if result:
            return result
        time.sleep(0.02)
    raise AssertionError(f"Timed out waiting for {description}")


def stop(process):
    if process.poll() is None:
        process.terminate()
        process.wait(timeout=10)


class StatusNotifierLifetimeTest(unittest.TestCase):
    def test_stop_does_not_dispatch_the_ui_during_teardown(self):
        tests = Path(__file__).resolve().parent
        flags = subprocess.check_output(["pkg-config", "--cflags", "--libs", "gio-2.0"], text=True).split()
        with tempfile.TemporaryDirectory(prefix="np-tray-lifetime-") as tmp:
            binary = Path(tmp) / "lifetime-test"
            subprocess.run(["c++", "-std=c++14", f'-DAPPLICATION_ID="{APP}"',
                            tests / "status_notifier_lifetime_test.cc", tests.parent / "status_notifier_item.cc",
                            *flags, "-o", binary], check=True)
            subprocess.run(["dbus-run-session", "--", binary], cwd=tmp, check=True, timeout=10,
                           env=dict(os.environ, G_DEBUG="fatal-criticals"))


class StatusNotifierTest(unittest.TestCase):
    def setUp(self):
        tmp = tempfile.TemporaryDirectory(prefix="np-tray-")
        self.addCleanup(tmp.cleanup)
        self.root = Path(tmp.name)
        self.display = display.Display()
        self.addCleanup(self.display.close)
        self.xroot = self.display.screen().root
        self.address = f"unix:path={self.root}/bus"
        # Flutter's GTK accessibility plug needs AT-SPI even when the desktop
        # session bus is absent. Give it a separate, private accessibility bus.
        self.a11y = self.start_daemon("/usr/share/defaults/at-spi2/accessibility.conf", "a11y")

    def start_daemon(self, config, name):
        address = f"unix:path={self.root}/{name}"
        daemon = subprocess.Popen(
            ["dbus-daemon", f"--config-file={config}", "--nofork", f"--address={address}", "--print-address=1"],
            stdout=subprocess.PIPE, text=True, env=dict(os.environ, XDG_RUNTIME_DIR=str(self.root),
                                                        AT_SPI_BUS_ADDRESS=f"unix:path={self.root}/a11y"),
        )
        self.addCleanup(stop, daemon)
        with daemon.stdout:
            self.assertTrue(daemon.stdout.readline().startswith(address))
        return address

    def start_bus(self):
        config = self.root / "session.conf"
        # Only the test and the runner can offer services on this bus.
        config.write_text("""<busconfig><type>session</type><auth>EXTERNAL</auth><listen>unix:dir=/tmp</listen>
            <policy context="default"><allow own="*"/><allow send_destination="*"/>
            <allow receive_sender="*"/></policy></busconfig>""")
        self.start_daemon(config, "bus")
        self.connect_bus()

    def connect_bus(self):
        flags = Gio.DBusConnectionFlags.AUTHENTICATION_CLIENT | Gio.DBusConnectionFlags.MESSAGE_BUS_CONNECTION
        self.bus = Gio.DBusConnection.new_for_address_sync(self.address, flags, None, None)
        self.addCleanup(self.bus.close_sync, None)

    def call(self, name, path, interface, method, arguments):
        return self.bus.call_sync(name, path, interface, method, arguments, None,
                                  Gio.DBusCallFlags.NO_AUTO_START, 3000, None).unpack()

    def bus_call(self, method, signature, values):
        return self.call(DBUS, "/org/freedesktop/DBus", DBUS, method, GLib.Variant(signature, values))[0]

    def start_app(self, *args, stage_bundle=False):
        run = self.root / "run"
        run.mkdir(mode=0o700)
        env = dict(os.environ, DBUS_SESSION_BUS_ADDRESS=self.address, GDK_BACKEND="x11",
                   XDG_CONFIG_HOME=str(self.root / "config"), XDG_DATA_HOME=str(self.root / "data"),
                   XDG_CACHE_HOME=str(self.root / "cache"), XDG_RUNTIME_DIR=str(run),
                   AT_SPI_BUS_ADDRESS=self.a11y, GSETTINGS_BACKEND="memory", GIO_USE_VFS="local",
                   GTK_USE_PORTAL="0", GTK_IM_MODULE="gtk-im-context-simple",
                   G_DEBUG="fatal-criticals", LIBGL_ALWAYS_SOFTWARE="1")
        for key in ("NETPILOT_DATA_DIR", "NETPILOT_RUNTIME_DIR", "NETPILOT_DESKTOPD_BIN", "NO_AT_BRIDGE"):
            env.pop(key, None)
        self.log = (self.root / "runner.log").open("w+")
        self.addCleanup(self.log.close)
        self.env = env
        self.runner = Path(os.environ.get("NETPILOT_LINUX_RUNNER", BUNDLE)).resolve()
        if stage_bundle:
            # An XDG login executable must have protected ancestors. A developer
            # checkout can be group-writable; stage these same release bytes privately.
            bundle = shutil.copytree(self.runner.parent, self.root / "bundle")
            self.runner = bundle / self.runner.name
        self.app = subprocess.Popen([self.runner, *args], cwd=self.root, env=env, stdout=self.log, stderr=self.log)
        self.addCleanup(stop, self.app)

        def window():
            if self.app.poll() is not None:
                self.fail(f"Runner exited during launch with code {self.app.returncode}")
            for child in self.xroot.query_tree().children:
                if child.get_wm_name() == "NetPilot" and child.get_attributes().map_state == X.IsViewable:
                    return child

        try:
            self.window = wait_for(window, "mapped NetPilot window")
        except AssertionError as error:
            self.log.seek(0)
            self.fail(f"{error}\n{self.log.read()}")
        self.socket = run / "netpilot/control.sock"
        wait_for(self.socket.is_socket, "bundled daemon socket")

    def launch_again(self, *args, cwd=None):
        subprocess.run([self.runner, *args], cwd=cwd or self.root, env=self.env, check=True, timeout=10)

    def menu_click(self, item):
        self.call(APP, "/StatusNotifierMenu", MENU, "Event",
                  GLib.Variant("(isvu)", (item, "clicked", GLib.Variant("i", 0), 0)))

    def activate(self):
        props, = self.call(APP, "/StatusNotifierItem", "org.freedesktop.DBus.Properties",
                           "GetAll", GLib.Variant("(s)", (ITEM,)))
        expected = dict(Id=APP, Category="Communications", Status="Active", Title="NetPilot",
                        IconName="netpilot", ItemIsMenu=False, Menu="/StatusNotifierMenu")
        self.assertEqual(props["ToolTip"][:3], ("netpilot", [], "NetPilot"))
        self.assertTrue((Path(props["IconThemePath"]) / "netpilot.png").is_file())
        self.assertEqual({key: props.get(key) for key in expected}, expected)
        self.check_window_raised(lambda: self.call(APP, "/StatusNotifierItem", ITEM, "Activate",
                                                  GLib.Variant("(ii)", (0, 0))))

    def check_window_raised(self, activate):
        cover = self.xroot.create_window(0, 0, 100, 100, 0, X.CopyFromParent, override_redirect=True)
        self.addCleanup(cover.destroy)
        cover.map()
        cover.configure(stack_mode=X.Above)
        self.display.sync()

        def raised():
            stack = [w.id for w in self.xroot.query_tree().children]
            return stack.index(self.window.id) > stack.index(cover.id)

        self.assertFalse(raised())
        activate()
        wait_for(raised, "activation to raise the original window")

    def request_close(self):
        event = protocol.event.ClientMessage(
            window=self.window, client_type=self.display.intern_atom("WM_PROTOCOLS"),
            data=(32, [self.display.intern_atom("WM_DELETE_WINDOW"), X.CurrentTime, 0, 0, 0]))
        self.window.send_event(event)
        self.display.flush()

    def close_app(self):
        self.request_close()
        self.assert_clean_exit()

    def assert_clean_exit(self):
        self.assertEqual(self.app.wait(timeout=15), 0)
        wait_for(lambda: not self.socket.exists(), "daemon cleanup")
        self.log.seek(0)
        self.assertNotIn("CRITICAL", self.log.read())

    def own_watcher(self, registrations):
        def register(connection, sender, path, interface, method, args, invocation):
            registrations.append((connection.get_unique_name(), sender, args.unpack()[0]))
            invocation.return_value(None)

        info = Gio.DBusNodeInfo.new_for_xml(WATCHER_XML)
        obj = self.bus.register_object("/StatusNotifierWatcher", info.interfaces[0], register, None, None)
        self.addCleanup(self.bus.unregister_object, obj)
        self.assertEqual(self.bus_call("RequestName", "(su)", (WATCHER, 0)), 1)
        return self.bus.get_unique_name()

    def test_mock_watcher_and_watcher_restart(self):
        self.start_bus()
        registrations = []
        original = self.own_watcher(registrations)
        self.start_app()
        owner = self.bus_call("GetNameOwner", "(s)", (APP,))
        wait_for(lambda: registrations == [(original, owner, APP)], "initial watcher registration")
        self.request_close()
        wait_for(lambda: self.window.get_attributes().map_state == X.IsUnmapped, "close to original tray")
        self.assertEqual(self.bus_call("ReleaseName", "(s)", (WATCHER,)), 1)
        wait_for(lambda: self.window.get_attributes().map_state == X.IsViewable, "watcher loss to restore the window")
        self.connect_bus()
        replacement = self.own_watcher(registrations)
        self.assertNotEqual(replacement, original)
        wait_for(lambda: registrations == [(original, owner, APP), (replacement, owner, APP)],
                 "registration with replacement watcher")
        self.activate()
        def layout():
            return self.call(APP, "/StatusNotifierMenu", MENU, "GetLayout",
                             GLib.Variant("(iias)", (0, -1, [])))
        wait_for(lambda: layout()[0] > 1, "Flutter tray state")
        items = {i: props for i, props, children in layout()[1][2]}
        self.assertEqual(list(items), list(range(1, 8)))
        self.assertFalse(items[1]["enabled"])
        self.assertEqual(items[5]["toggle-type"], "checkmark")
        self.request_close()
        wait_for(lambda: self.window.get_attributes().map_state == X.IsUnmapped, "close to tray")
        self.launch_again("--minimized")
        self.assertEqual(self.window.get_attributes().map_state, X.IsUnmapped)
        self.menu_click(3)
        wait_for(lambda: self.window.get_attributes().map_state == X.IsViewable, "Show NetPilot")
        self.menu_click(7)
        self.assert_clean_exit()
        for name in (APP, owner):
            self.assertFalse(self.bus_call("NameHasOwner", "(s)", (name,)))

    def test_without_watcher(self):
        self.start_bus()
        self.start_app()
        self.assertFalse(self.bus_call("NameHasOwner", "(s)", (WATCHER,)))
        self.activate()
        self.close_app()
        self.assertFalse(self.bus_call("NameHasOwner", "(s)", (APP,)))

    def test_minimized_startup_and_second_launch(self):
        self.start_bus()
        self.start_app("--minimized")
        # Xvfb has no window manager. Inspect the ICCCM request that a WM
        # consumes when mapping the window, then raise this same instance.
        self.assertEqual(self.window.get_wm_hints().initial_state, Xutil.IconicState)
        self.check_window_raised(self.launch_again)
        self.close_app()

    def test_without_session_bus(self):
        self.start_app()
        self.close_app()

    def test_close_after_watcher_disappears(self):
        self.start_bus()
        registrations = []
        self.own_watcher(registrations)
        self.start_app()
        wait_for(lambda: registrations, "watcher registration")
        self.assertEqual(self.bus_call("ReleaseName", "(s)", (WATCHER,)), 1)
        self.close_app()

    def check_signal_exit(self, sig, maximized=None):
        self.start_bus()
        path = self.root / "config/netpilot/window-state.json"
        path.parent.mkdir(parents=True)
        geometry = {"width": 860, "height": 620}
        if maximized is not None:
            geometry["maximized"] = maximized
        path.write_text(json.dumps(geometry))
        self.start_app()
        self.app.send_signal(sig)
        self.assert_clean_exit()
        self.assertEqual(json.loads(path.read_text()), {**geometry, "maximized": bool(maximized)})

    def test_sigterm_saves_legacy_geometry(self):
        self.check_signal_exit(signal.SIGTERM)

    def test_sigint_preserves_maximized_geometry(self):
        self.check_signal_exit(signal.SIGINT, maximized=True)

    def wait_for_review(self, text):
        flags = Gio.DBusConnectionFlags.AUTHENTICATION_CLIENT | Gio.DBusConnectionFlags.MESSAGE_BUS_CONNECTION
        a11y = Gio.DBusConnection.new_for_address_sync(self.a11y, flags, None, None)
        self.addCleanup(a11y.close_sync, None)
        accessible = "org.a11y.atspi.Accessible"

        def visit(service, path):
            def read(interface, method, args=None):
                return a11y.call_sync(service, path, interface, method, args, None,
                                      Gio.DBusCallFlags.NONE, 1000, None).unpack()[0]
            if service != "org.a11y.atspi.Registry":
                name = read("org.freedesktop.DBus.Properties", "Get",
                            GLib.Variant("(ss)", (accessible, "Name")))
                if text in name:
                    return True
                if "org.a11y.atspi.Text" in read(accessible, "GetInterfaces"):
                    value = read("org.a11y.atspi.Text", "GetText", GLib.Variant("(ii)", (0, -1)))
                    if text in value:
                        return True
            return any(visit(*child) for child in read(accessible, "GetChildren"))

        def visible():
            try:
                return visit("org.a11y.atspi.Registry", "/org/a11y/atspi/accessible/root")
            except GLib.Error:
                return False  # A route can dispose its accessibility nodes during traversal.

        wait_for(visible, f"review containing {text}")

    def test_cold_subscription_and_remote_relative_yaml(self):
        self.start_bus()
        url = "https://example.invalid/cold-feed"
        self.start_app("--minimized", f"clash://install-config?url={url}")
        self.wait_for_review(url)
        sender = self.root / "sender"
        sender.mkdir()
        shutil.copyfile(PROFILE, sender / "WarmProfile.yml")
        self.launch_again("WarmProfile.yml", cwd=sender)
        self.wait_for_review("WarmProfile")
        self.close_app()

    def test_cold_yaml_and_remote_subscription(self):
        self.start_bus()
        profile = self.root / "Cold Profile.yaml"
        shutil.copyfile(PROFILE, profile)
        self.start_app(profile.as_uri())
        self.wait_for_review("Cold Profile")
        url = "https://example.invalid/warm-feed"
        self.launch_again("netpilot://install-config?url=" + url)
        self.wait_for_review(url)
        self.close_app()

    def test_xdg_login_launches_the_packaged_gui(self):
        self.start_bus()
        self.start_app(stage_bundle=True)

        def login(request):
            with socket.socket(socket.AF_UNIX, socket.SOCK_STREAM) as peer:
                peer.settimeout(5)
                peer.connect(str(self.socket))
                body = json.dumps(request).encode()
                peer.sendall(b"A" + struct.pack(">I", len(body)) + body)
                with peer.makefile("rb") as reply:
                    length, = struct.unpack(">I", reply.read(4))
                    return json.loads(reply.read(length))

        entry = self.root / "config/autostart" / f"{APP}.desktop"
        self.assertIs(login({}), False)
        self.assertFalse(entry.exists())
        self.assertIs(login({"enabled": True}), True)
        self.assertIs(login({}), True)
        self.check_window_raised(lambda: subprocess.run(["gio", "launch", entry], env=self.env,
                                                        check=True, timeout=10))
        self.assertIs(login({"enabled": False}), False)
        self.assertFalse(entry.exists())
        self.close_app()


if __name__ == "__main__":
    unittest.main(verbosity=2)
