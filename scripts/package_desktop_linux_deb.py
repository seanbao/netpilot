#!/usr/bin/env python3
"""Build, verify, and publish the Ubuntu amd64 release package."""

from pathlib import Path
import os
import re
import shutil
import subprocess
import tempfile

ROOT = Path(__file__).resolve().parents[1]
FLUTTER = ROOT / "ui/flutter"
OUTPUT = ROOT / "build"
LAUNCHER = """[Desktop Entry]
Type=Application
Name=NetPilot
Exec=/usr/bin/netpilot
Icon=netpilot
Terminal=false
Categories=Network;
"""


def main() -> None:
    version = re.search(r"^version: (\S+)$", (FLUTTER / "pubspec.yaml").read_text(), re.M)[1]
    subprocess.run(["dpkg", "--validate-version", version], check=True)
    subprocess.run(["make", "desktop-linux"], cwd=ROOT, check=True)
    bundle = FLUTTER / "build/linux/x64/release/bundle"
    for name in ("netpilot", "netpilot-desktopd", "lib/libapp.so", "lib/libflutter_linux_gtk.so"):
        with (bundle / name).open("rb") as f:
            header = f.read(20)
        if header[:6] != b"\x7fELF\x02\x01" or header[18:20] != b"\x3e\x00":
            raise ValueError(f"Expected an x86-64 ELF in {name}")
    OUTPUT.mkdir(exist_ok=True)
    with tempfile.TemporaryDirectory(prefix="desktop-deb-", dir=OUTPUT) as temp:
        root = Path(temp) / "package"
        shutil.copytree(bundle, root / "opt/netpilot", symlinks=True)
        binaries = root / "usr/bin"
        binaries.mkdir(parents=True)
        (binaries / "netpilot").symlink_to("/opt/netpilot/netpilot")
        desktop = root / "usr/share/applications/netpilot.desktop"
        desktop.parent.mkdir(parents=True)
        desktop.write_text(LAUNCHER)
        icon = root / "usr/share/icons/hicolor/192x192/apps/netpilot.png"
        icon.parent.mkdir(parents=True)
        shutil.copyfile(bundle / "data/netpilot.png", icon)
        control = root / "DEBIAN/control"
        control.parent.mkdir()
        control.write_text(
            f"Package: netpilot\nVersion: {version}\nArchitecture: amd64\n"
            "Section: net\nPriority: optional\nMaintainer: NetPilot contributors\n"
            "Depends: libgtk-3-0, libstdc++6, libc6, libgl1\n"
            "Recommends: zenity | kdialog\n"
            "Description: NetPilot desktop proxy and routing diagnostics\n"
        )
        package = Path(temp) / f"netpilot_{version}_amd64.deb"
        subprocess.run(["dpkg-deb", "--root-owner-group", "-Zxz", "-z3", "--build", root, package], check=True)
        subprocess.run(["dpkg-deb", "--info", package], check=True)
        listing = subprocess.check_output(["dpkg-deb", "--contents", package], text=True)
        for path in ("opt/netpilot/netpilot", "opt/netpilot/netpilot-desktopd", "usr/bin/netpilot -> /opt/netpilot/netpilot",
                     str(desktop.relative_to(root)), str(icon.relative_to(root))):
            if f"./{path}\n" not in listing:
                raise ValueError(f"Missing package entry: {path}")
        os.replace(package, OUTPUT / package.name)
        print(f"Verified {OUTPUT / package.name}")


if __name__ == "__main__":
    main()
