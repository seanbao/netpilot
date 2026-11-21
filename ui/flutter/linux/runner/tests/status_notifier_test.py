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
from Xlib import X, XK, Xutil, display, error, protocol
from Xlib.ext import xtest


APP = "app.netpilot.NetPilot"
ITEM = "org.kde.StatusNotifierItem"
MENU = "com.canonical.dbusmenu"
WATCHER = "org.kde.StatusNotifierWatcher"
DBUS = "org.freedesktop.DBus"
WATCHER_XML = f"""<node><interface name="{WATCHER}"><method name="RegisterStatusNotifierItem">
    <arg type="s" direction="in"/></method>
    <property name="IsStatusNotifierHostRegistered" type="b" access="read"/>
    <signal name="StatusNotifierHostRegistered"/><signal name="StatusNotifierHostUnregistered"/>
    </interface></node>"""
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
    def test_gtk_light_settings_and_wayland_decoration_selection(self):
        source = Path(__file__).with_name("desktop_appearance_test.cc")
        flags = subprocess.check_output(["pkg-config", "--cflags", "--libs", "gtk+-3.0"], text=True).split()
        with tempfile.TemporaryDirectory(prefix="np-gtk-appearance-") as tmp:
            binary = Path(tmp) / "appearance-test"
            subprocess.run(["c++", "-std=c++14", source, *flags, "-o", binary], check=True)
            subprocess.run([binary], check=True, timeout=10, env=dict(os.environ, GDK_BACKEND="x11"))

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

    def start_app(self, *args, stage_bundle=False, open_uris=None, use_portal=False):
        run = self.root / "run"
        run.mkdir(mode=0o700)
        env = dict(os.environ, DBUS_SESSION_BUS_ADDRESS=self.address, GDK_BACKEND="x11",
                   XDG_CONFIG_HOME=str(self.root / "config"), XDG_DATA_HOME=str(self.root / "data"),
                   XDG_CACHE_HOME=str(self.root / "cache"), XDG_RUNTIME_DIR=str(run),
                   AT_SPI_BUS_ADDRESS=self.a11y, GSETTINGS_BACKEND="memory", GIO_USE_VFS="local",
                   GTK_USE_PORTAL="1" if use_portal else "0", GTK_IM_MODULE="gtk-im-context-simple",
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
        if open_uris:
            wait_for(lambda: self.bus_call("NameHasOwner", "(s)", (APP,)), "D-Bus service")
            self.call(APP, "/app/netpilot/NetPilot", "org.freedesktop.Application", "Open",
                      GLib.Variant("(asa{sv})", (open_uris, {})))
            argv = Path(f"/proc/{self.app.pid}/cmdline").read_bytes().split(b"\0")
            self.assertEqual(argv, [os.fsencode(self.runner), b"--gapplication-service", b""])

        def window():
            if self.app.poll() is not None:
                self.fail(f"Runner exited during launch with code {self.app.returncode}")
            for child in self.xroot.query_tree().children:
                try:
                    if child.get_wm_name() == "NetPilot" and child.get_attributes().map_state == X.IsViewable:
                        return child
                except error.BadWindow:
                    continue  # A transient X11 window disappeared after enumeration.

        try:
            self.window = wait_for(window, "mapped NetPilot window")
        except AssertionError as failure:
            self.log.seek(0)
            self.fail(f"{failure}\n{self.log.read()}")
        self.socket = run / "netpilot/control.sock"
        wait_for(self.socket.is_socket, "bundled daemon socket")

    def launch_again(self, *args, cwd=None):
        subprocess.run([self.runner, *args], cwd=cwd or self.root, env=self.env, check=True, timeout=10)

    def press(self, window, key, *, control=False):
        window.set_input_focus(X.RevertToParent, X.CurrentTime)
        def key_event(name, event):
            code = self.display.keysym_to_keycode(XK.string_to_keysym(name))
            xtest.fake_input(self.display, event, code)
        if control:
            key_event("Control_L", X.KeyPress)
        key_event(key, X.KeyPress)
        key_event(key, X.KeyRelease)
        if control:
            key_event("Control_L", X.KeyRelease)
        self.display.sync()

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

    def own_watcher(self, registrations, *, hosted=True, registration="accept"):
        self.hosted = hosted
        self.host_reads = 0
        self.next_host_delay = 0

        def register(connection, sender, path, interface, method, args, invocation):
            registrations.append((connection.get_unique_name(), sender, args.unpack()[0]))
            if registration == "accept":
                invocation.return_value(None)
            elif registration == "reject":
                invocation.return_dbus_error("org.kde.Error.Rejected", "Registration rejected")
            else:
                self.addCleanup(invocation.return_value, None)

        def get_property(connection, sender, path, interface, name):
            self.assertEqual(name, "IsStatusNotifierHostRegistered")
            self.host_reads += 1
            if self.next_host_delay:
                delay, self.next_host_delay = self.next_host_delay, 0
                time.sleep(delay)
            return GLib.Variant("b", self.hosted)

        info = Gio.DBusNodeInfo.new_for_xml(WATCHER_XML)
        obj = self.bus.register_object("/StatusNotifierWatcher", info.interfaces[0], register, get_property, None)
        self.addCleanup(self.bus.unregister_object, obj)
        self.assertEqual(self.bus_call("RequestName", "(su)", (WATCHER, 0)), 1)
        return self.bus.get_unique_name()

    def host_signal(self, signal, hosted):
        self.hosted = hosted
        reads = self.host_reads
        self.bus.emit_signal(None, "/StatusNotifierWatcher", WATCHER, signal, None)
        wait_for(lambda: self.host_reads > reads, "host property refresh")

    def test_mock_watcher_and_watcher_restart(self):
        self.start_bus()
        registrations = []
        original = self.own_watcher(registrations)
        self.start_app()
        owner = self.bus_call("GetNameOwner", "(s)", (APP,))
        wait_for(lambda: registrations == [(original, owner, APP)], "initial watcher registration")
        wait_for(lambda: self.host_reads, "registered host")
        self.request_close()
        wait_for(lambda: self.window.get_attributes().map_state == X.IsUnmapped, "close to original tray")
        self.host_signal("StatusNotifierHostUnregistered", True)
        self.assertEqual(self.window.get_attributes().map_state, X.IsUnmapped)
        self.host_signal("StatusNotifierHostUnregistered", False)
        wait_for(lambda: self.window.get_attributes().map_state == X.IsViewable, "last host loss to restore window")
        self.host_signal("StatusNotifierHostRegistered", True)
        self.request_close()
        wait_for(lambda: self.window.get_attributes().map_state == X.IsUnmapped, "close to restored host")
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

    def check_unusable_tray(self, registration, hosted=True):
        self.start_bus()
        registrations = []
        self.own_watcher(registrations, hosted=hosted, registration=registration)
        self.start_app()
        wait_for(lambda: registrations, "registration request")
        if registration == "accept":
            wait_for(lambda: self.host_reads, "absent registered host")
        self.close_app()

    def test_registration_rejected(self):
        self.check_unusable_tray("reject")

    def test_registration_pending(self):
        self.start_bus()
        registrations = []
        self.own_watcher(registrations, registration="pending")
        self.start_app()
        wait_for(lambda: registrations, "pending registration")
        self.request_close()
        self.wait_for_review(("The system tray did not respond", "托盘未响应"))
        self.assertIsNone(self.app.poll())
        self.assertEqual(self.window.get_attributes().map_state, X.IsViewable)
        self.menu_click(7)
        self.assert_clean_exit()

    def test_slow_host_close_keeps_window_then_retries(self):
        self.start_bus()
        self.own_watcher([])
        self.start_app()
        wait_for(lambda: self.host_reads, "initial host property")
        reads = self.host_reads
        self.request_close()
        # Withhold the test watcher's GLib dispatch beyond the old 250 ms
        # deadline while the real GTK runner continues to process X events.
        time.sleep(0.5)
        self.assertIsNone(self.app.poll())
        self.assertEqual(self.window.get_attributes().map_state, X.IsViewable)
        wait_for(lambda: self.host_reads > reads, "asynchronous close probe")
        wait_for(lambda: self.window.get_attributes().map_state == X.IsUnmapped, "confirmed tray hide")
        self.menu_click(3)
        wait_for(lambda: self.window.get_attributes().map_state == X.IsViewable, "tray activation")
        reads = self.host_reads
        self.next_host_delay = 3.3
        self.request_close()
        self.wait_for_review(("The system tray did not respond", "托盘未响应"))
        wait_for(lambda: self.host_reads >= reads + 2, "retry after the host property timed out")
        self.assertIsNone(self.app.poll())
        self.assertEqual(self.window.get_attributes().map_state, X.IsViewable)
        self.request_close()
        wait_for(lambda: self.window.get_attributes().map_state == X.IsUnmapped, "close after host recovery")
        self.menu_click(7)
        self.assert_clean_exit()

    def test_window_close_reviews_and_preserves_a_cancelled_yaml_draft(self):
        self.start_bus()
        self.start_app()
        self.press(self.window, "3", control=True)
        self.wait_for_review(("Raw YAML (sensitive)", "原始 YAML（敏感）"), click=True)
        self.wait_for_review(("Clash/mihomo YAML",), click=True)
        self.press(self.window, "a")
        draft = ("Expand to continue editing or save the draft", "展开继续编辑或保存草稿")
        self.wait_for_review(draft)
        self.request_close()
        prompt = ("Save profile draft before quitting?", "退出前保存配置草稿？")
        self.wait_for_review(prompt)
        self.request_close()
        self.wait_for_review(("Cancel", "取消"), click=True)
        self.wait_for_review(draft)
        self.assertTrue(self.socket.is_socket())
        self.request_close()
        self.wait_for_review(prompt)
        self.wait_for_review(("Discard", "丢弃"), click=True)
        self.assert_clean_exit()

    def test_registered_item_without_host(self):
        self.check_unusable_tray("accept", hosted=False)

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

    def wait_for_review(self, text, *, click=False, role=None):
        flags = Gio.DBusConnectionFlags.AUTHENTICATION_CLIENT | Gio.DBusConnectionFlags.MESSAGE_BUS_CONNECTION
        a11y = Gio.DBusConnection.new_for_address_sync(self.a11y, flags, None, None)
        self.addCleanup(a11y.close_sync, None)
        accessible = "org.a11y.atspi.Accessible"
        labels = (text,) if isinstance(text, str) else text

        def visit(service, path):
            def read(interface, method, args=None):
                return a11y.call_sync(service, path, interface, method, args, None,
                                      Gio.DBusCallFlags.NONE, 1000, None).unpack()[0]
            if service != "org.a11y.atspi.Registry":
                name = read("org.freedesktop.DBus.Properties", "Get",
                            GLib.Variant("(ss)", (accessible, "Name")))
                interfaces = read(accessible, "GetInterfaces")
                if click:
                    label = name.partition("\n")[0]
                    if (label in labels and (role is None or read(accessible, "GetRoleName") == role)
                            and "org.a11y.atspi.Action" in interfaces):
                        # A busy Flutter tile can still offer ShowOnScreen or
                        # Focus while the actual Tap action is unavailable.
                        iface = "org.a11y.atspi.Action"
                        count = read("org.freedesktop.DBus.Properties", "Get",
                                     GLib.Variant("(ss)", (iface, "NActions")))
                        for index in range(count):
                            arg = GLib.Variant("(i)", (index,))
                            if read(iface, "GetName", arg).lower() in ("tap", "click", "press", "activate"):
                                return read(iface, "DoAction", arg)
                elif any(label in name for label in labels):
                    return True
                elif "org.a11y.atspi.Text" in interfaces:
                    value = read("org.a11y.atspi.Text", "GetText", GLib.Variant("(ii)", (0, -1)))
                    if any(label in value for label in labels):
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
        self.start_app("--gapplication-service", open_uris=[f"clash://install-config?url={url}"])
        self.wait_for_review(url)
        sender = self.root / "sender"
        sender.mkdir()
        shutil.copyfile(PROFILE, sender / "WarmProfile.yml")
        self.launch_again("WarmProfile.yml", cwd=sender)
        self.wait_for_review(url)
        # The GTK accessibility bridge exposes the AppBar's icon-only Back
        # action as the first button on this route, with an empty name.
        self.wait_for_review(("Back", "返回", ""), click=True, role="push button")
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
        self.wait_for_review("Cold Profile")
        self.wait_for_review(("Cancel", "取消"), click=True)
        self.wait_for_review(url)
        self.close_app()

    def mapped_dialog(self):
        for child in self.xroot.query_tree().children:
            try:
                parent = child.get_wm_transient_for()
                if parent and parent.id == self.window.id and child.get_attributes().map_state == X.IsViewable:
                    return child
            except error.BadWindow:
                continue  # A dialog can be destroyed after query_tree.

    def test_parented_file_chooser_cancel_and_reopen(self):
        self.start_bus()
        self.start_app()

        for _ in range(2):
            # The shortcut becomes available after startup recovery or the
            # previous cancel has finished releasing its picker operation.
            next_attempt = 0
            def open_dialog():
                nonlocal next_attempt
                dialog = self.mapped_dialog()
                if not dialog and time.monotonic() >= next_attempt:
                    self.press(self.window, "o", control=True)
                    next_attempt = time.monotonic() + 0.5
                return dialog
            dialog = wait_for(open_dialog, "GTK file chooser parented to the main window")
            self.assertEqual(dialog.get_wm_name(), "NetPilot")
            self.press(dialog, "Escape")
            wait_for(lambda: not self.mapped_dialog(), "cancelled file chooser")
        self.close_app()

    def test_runner_uses_light_window_with_dark_gtk_preferences(self):
        self.start_bus()
        config = self.root / "config/gtk-3.0"
        config.mkdir(parents=True)
        (config / "settings.ini").write_text(
            "[Settings]\ngtk-theme-name=Yaru-dark\ngtk-application-prefer-dark-theme=true\n")
        self.start_app()
        # Check that a separate GTK process on this very display reads the
        # injected preference, then inspect the release runner's X11 window.
        subprocess.run(["/usr/bin/python3", "-c",
                        "import gi; gi.require_version('Gtk', '3.0'); from gi.repository import Gtk; "
                        "assert Gtk.Settings.get_default().get_property('gtk-application-prefer-dark-theme')"],
                       env=self.env, check=True, timeout=10)
        variant = self.window.get_full_property(self.display.intern_atom("_GTK_THEME_VARIANT"), X.AnyPropertyType)
        self.assertNotEqual(bytes(variant.value) if variant else b"", b"dark")
        self.close_app()

    def register_file_portal(self, method, chosen, retry=None):
        portal = "org.freedesktop.portal.Desktop"
        chooser = "org.freedesktop.portal.FileChooser"
        interface = Gio.DBusNodeInfo.new_for_xml(f"""<node><interface name="{chooser}">
            <method name="{method}"><arg type="s" direction="in"/><arg type="s" direction="in"/>
            <arg type="a{{sv}}" direction="in"/><arg type="o" direction="out"/></method>
            <property name="version" type="u" access="read"/></interface></node>""")
        requests = []

        def open_file(bus, sender, path, iface, method, args, invocation):
            parent, title, options = args.unpack()
            requests.append((parent, title, options))
            sender_id = sender.lstrip(":").replace(".", "_")
            handle = f"/org/freedesktop/portal/desktop/request/{sender_id}/{options['handle_token']}"
            invocation.return_value(GLib.Variant("(o)", (handle,)))
            grant = retry if retry is not None and len(requests) > 1 else chosen
            bus.emit_signal(sender, handle, "org.freedesktop.portal.Request", "Response",
                            GLib.Variant("(ua{sv})", (0, {"uris": GLib.Variant("as", [grant.as_uri()])})))

        obj = self.bus.register_object("/org/freedesktop/portal/desktop", interface.interfaces[0], open_file,
                                       lambda *args: GLib.Variant("u", 3), None)
        self.addCleanup(self.bus.unregister_object, obj)
        self.assertEqual(self.bus_call("RequestName", "(su)", (portal, 0)), 1)
        return requests

    def test_portal_file_chooser_returns_a_file_for_review(self):
        self.start_bus()
        chosen = self.root / "Portal Selection.yaml"
        shutil.copyfile(PROFILE, chosen)
        requests = self.register_file_portal("OpenFile", chosen)
        self.start_app(use_portal=True)
        next_attempt = 0

        def open_picker():
            nonlocal next_attempt
            if not requests and time.monotonic() >= next_attempt:
                self.press(self.window, "o", control=True)
                next_attempt = time.monotonic() + 0.5
            return requests

        wait_for(open_picker, "XDG FileChooser.OpenFile")
        parent, title, options = requests[0]
        self.assertEqual(parent, f"x11:{self.window.id:x}")
        self.assertEqual(title, "NetPilot")
        self.assertEqual([patterns for _, patterns in options["filters"]],
                         [[(0, "*.yaml"), (0, "*.yml")], [(0, "*")]])
        self.wait_for_review("Portal Selection")
        self.close_app()

    def choose_portal_export(self, chosen, original=None, restricted=False, retry=None):
        self.start_bus()
        requests = self.register_file_portal("SaveFile", chosen, retry)
        self.start_app(str(PROFILE), use_portal=True)
        chosen.parent.mkdir(parents=True)
        if original is not None:
            chosen.write_bytes(original)
        if restricted:
            chosen.parent.chmod(0o500)
            self.addCleanup(chosen.parent.chmod, 0o700)
        self.wait_for_review(("Import", "确认导入"), click=True)
        self.wait_for_review(("Updates, backups and history", "更新、备份与历史版本"), click=True)
        self.wait_for_review(("Backups", "备份"), click=True)
        self.wait_for_review(("Export raw YAML", "导出原 YAML"), click=True)
        self.wait_for_review(("Choose location", "选择保存位置"), click=True)
        wait_for(lambda: requests, "XDG FileChooser.SaveFile")
        self.assertEqual(requests[0][0], f"x11:{self.window.id:x}")
        return requests

    def test_portal_save_replaces_only_the_confirmed_document(self):
        chosen = self.root / "run/doc/a11ce/saved.yaml"
        original = b"old" * 4096
        self.choose_portal_export(chosen, original)
        with chosen.open("rb") as prior:
            self.wait_for_review(("Replace", "替换"), click=True)
            wait_for(lambda: chosen.read_bytes() == PROFILE.read_bytes(), "complete replacement")
            self.assertNotEqual(chosen.stat().st_ino, os.fstat(prior.fileno()).st_ino)
            self.assertEqual(prior.read(), original)
        self.assertEqual(list(chosen.parent.iterdir()), [chosen])
        self.close_app()

    def test_portal_save_creates_the_selected_name(self):
        chosen = self.root / "run/doc/a11ce/new.yaml"
        self.choose_portal_export(chosen)
        wait_for(chosen.exists, "new document")
        wait_for(lambda: chosen.read_bytes() == PROFILE.read_bytes(), "complete YAML export")
        self.assertEqual(list(chosen.parent.iterdir()), [chosen])
        self.close_app()

    def test_portal_save_preserves_a_document_when_replacement_is_denied(self):
        chosen = self.root / "run/doc/a11ce/saved.yaml"
        copy = self.root / "run/doc/beef/authorized.yaml"
        original = b"old" * 4096
        requests = self.choose_portal_export(chosen, original, restricted=True, retry=copy)
        copy.parent.mkdir()
        self.wait_for_review(("Replace", "替换"), click=True)
        self.wait_for_review(("This location cannot replace the original safely.", "此位置无法安全替换原文件"))
        self.wait_for_review(("Save as…", "另存为…"), click=True)
        wait_for(lambda: copy.exists() and copy.read_bytes() == PROFILE.read_bytes(), "saved to fresh grant")
        self.assertEqual(len(requests), 2)
        self.assertEqual(requests[1][2]["current_name"], "saved-copy.yaml")
        self.assertEqual(chosen.read_bytes(), original)
        self.assertEqual(list(chosen.parent.iterdir()), [chosen])
        self.close_app()

    def test_portal_save_cancelled_replacement_preserves_the_document(self):
        chosen = self.root / "run/doc/a11ce/claimed.yaml"
        self.choose_portal_export(chosen, b"another writer")
        dialog = wait_for(self.mapped_dialog, "replacement confirmation")
        self.press(dialog, "Escape")
        wait_for(lambda: not self.mapped_dialog(), "cancelled replacement confirmation")
        self.wait_for_review(("YAML export cancelled.", "已取消导出原 YAML。"))
        self.close_app()
        self.assertEqual(chosen.read_bytes(), b"another writer")

    def drop_uris(self, uris, *, accepted=True):
        atom = self.display.intern_atom
        mime = atom("text/uri-list")
        source = self.xroot.create_window(0, 0, 1, 1, 0, X.CopyFromParent)
        self.addCleanup(source.destroy)
        source.set_selection_owner(atom("XdndSelection"), X.CurrentTime)

        def send(kind, *fields):
            self.window.send_event(protocol.event.ClientMessage(
                window=self.window, client_type=atom(kind), data=(32, [source.id, *fields])))
            self.display.flush()

        center = self.xroot.translate_coords(self.window, 160, 160)
        send("XdndEnter", 5 << 24, mime, 0, 0)
        send("XdndPosition", 0, (center.x << 16) | center.y, X.CurrentTime, atom("XdndActionCopy"))

        def exchange():
            while self.display.pending_events():
                event = self.display.next_event()
                if event.type == X.ClientMessage and event.client_type == atom("XdndStatus"):
                    self.assertTrue(event.data[1][1] & 1)
                    send("XdndDrop", 0, X.CurrentTime, 0, 0)
                elif event.type == X.SelectionRequest:
                    self.assertEqual(event.target, mime)
                    event.requestor.change_property(event.property, mime, 8, "\r\n".join(uris).encode())
                    event.requestor.send_event(protocol.event.SelectionNotify(
                        time=event.time, requestor=event.requestor, selection=event.selection,
                        target=mime, property=event.property))
                    self.display.flush()
                elif event.type == X.ClientMessage and event.client_type == atom("XdndFinished"):
                    self.assertEqual(bool(event.data[1][1] & 1), accepted)
                    return True
            return False

        wait_for(exchange, "GTK URI-list drop")

    def test_uri_list_drop_reviews_each_local_yaml(self):
        self.start_bus()
        self.start_app()
        first = self.root / "First Drop.yaml"
        second = self.root / "Second Drop.YML"
        rejected = self.root / "Remote.yaml"
        for path in (first, second, rejected):
            shutil.copyfile(PROFILE, path)
        self.drop_uris([f"file://remote.invalid{rejected}", first.as_uri(),
                        (self.root / "ignored.txt").as_uri(), second.as_uri()])
        self.wait_for_review("First Drop")
        self.wait_for_review(("Cancel", "取消"), click=True)
        self.wait_for_review("Second Drop")
        self.close_app()

    def test_drop_limits_and_cancel_remaining(self):
        self.start_bus()
        self.start_app()
        paths = [self.root / f"Batch {i}.yaml" for i in range(17)]
        for path in paths:
            shutil.copyfile(PROFILE, path)
        uris = [path.as_uri() for path in paths]
        self.drop_uris(uris, accepted=False)
        self.drop_uris([uris[0], "file:///" + "x" * (64 * 1024)], accepted=False)
        self.drop_uris(uris[:16])
        self.wait_for_review("Batch 0")
        self.wait_for_review(("Cancel remaining (15)", "取消剩余 15 个"), click=True)
        self.drop_uris(uris[16:])
        self.wait_for_review("Batch 16")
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
