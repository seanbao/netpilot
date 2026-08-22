#!/usr/bin/env python3
"""Confirm only the exact MIUI USB-install dialog on one selected device."""

from __future__ import annotations

import argparse
import os
import re
import subprocess
import time
import xml.etree.ElementTree as ET


MIUI_PACKAGE = "com.miui.securitycenter"
TITLE = "USB安装提示"
BUTTON_TEXT = "继续安装"
BUTTON_RESOURCE_ID = "android:id/button2"
BOUNDS = re.compile(r"^\[(\d+),(\d+)\]\[(\d+),(\d+)\]$")


def confirmation_tap(xml_text: str) -> tuple[int, int] | None:
    try:
        root = ET.fromstring(xml_text)
    except ET.ParseError:
        return None
    nodes = list(root.iter("node"))
    if sum(node.get("text") == TITLE for node in nodes) != 1:
        return None
    questions = [
        node
        for node in nodes
        if "正在通过USB安装此应用" in node.get("text", "")
        and "是否继续" in node.get("text", "")
    ]
    if len(questions) != 1:
        return None
    buttons = [
        node
        for node in nodes
        if node.get("package") == MIUI_PACKAGE
        and node.get("resource-id") == BUTTON_RESOURCE_ID
        and node.get("text") == BUTTON_TEXT
        and node.get("clickable") == "true"
        and node.get("enabled") == "true"
    ]
    if len(buttons) != 1:
        return None
    match = BOUNDS.fullmatch(buttons[0].get("bounds", ""))
    if match is None:
        return None
    left, top, right, bottom = map(int, match.groups())
    if not (0 <= left < right <= 10_000 and 0 <= top < bottom <= 10_000):
        return None
    return (left + right) // 2, (top + bottom) // 2


def adb(adb_bin: str, serial: str, *arguments: str, timeout: float = 5.0) -> subprocess.CompletedProcess[str]:
    return subprocess.run(
        [adb_bin, "-s", serial, *arguments],
        stdout=subprocess.PIPE,
        stderr=subprocess.PIPE,
        text=True,
        timeout=timeout,
        check=False,
    )


def main() -> int:
    parser = argparse.ArgumentParser()
    parser.add_argument("--adb", default="adb")
    parser.add_argument("--serial", required=True)
    parser.add_argument("--timeout-seconds", type=int, default=180)
    args = parser.parse_args()
    if not args.serial or any(character.isspace() for character in args.serial):
        parser.error("--serial must be non-empty and contain no whitespace")
    if args.timeout_seconds not in range(1, 301):
        parser.error("--timeout-seconds must be between 1 and 300")

    device_xml = f"/data/local/tmp/netpilot-miui-usb-install-{os.getpid()}.xml"
    deadline = time.monotonic() + args.timeout_seconds
    try:
        while time.monotonic() < deadline:
            focus = adb(args.adb, args.serial, "shell", "dumpsys", "window")
            if focus.returncode != 0 or MIUI_PACKAGE not in focus.stdout:
                time.sleep(0.1)
                continue
            dumped = adb(
                args.adb,
                args.serial,
                "shell",
                "uiautomator",
                "dump",
                device_xml,
            )
            if dumped.returncode != 0:
                time.sleep(0.1)
                continue
            captured = adb(args.adb, args.serial, "exec-out", "cat", device_xml)
            if captured.returncode != 0:
                time.sleep(0.1)
                continue
            tap = confirmation_tap(captured.stdout)
            if tap is None:
                time.sleep(0.1)
                continue
            clicked = adb(
                args.adb,
                args.serial,
                "shell",
                "input",
                "tap",
                str(tap[0]),
                str(tap[1]),
            )
            if clicked.returncode != 0:
                return 1
            print("miui_usb_install_confirmation=clicked")
            print(f"miui_usb_install_confirmation_package={MIUI_PACKAGE}")
            return 0
        print("miui_usb_install_confirmation=not_seen")
        return 75
    finally:
        try:
            adb(args.adb, args.serial, "shell", "rm", "-f", device_xml)
        except (OSError, subprocess.SubprocessError):
            pass


if __name__ == "__main__":
    raise SystemExit(main())
