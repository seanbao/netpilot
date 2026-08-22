#!/usr/bin/env python3
"""Require reset acknowledgement on this Make process's real Linux argv."""
import argparse
import os
from pathlib import Path
import sys

ACKNOWLEDGEMENTS = (
    "ANDROID_LIVE_YAML_ARM64_ALLOW_APP_DATA_RESET",
    "ANDROID_PHYSICAL_ARM64_RUNTIME_SUITE_ALLOW_APP_DATA_RESET",
)


def current_make_argv() -> list[bytes]:
    """Allow the recipe shell or its exec optimization; reject other ancestry."""
    make_exe = Path("/usr/bin/make").resolve(strict=True)
    shell_exe = Path("/usr/bin/bash").resolve(strict=True)
    pid = os.getppid()
    for depth in range(2):
        process = Path("/proc") / str(pid)
        executable = (process / "exe").resolve(strict=True)
        if executable == make_exe:
            return (process / "cmdline").read_bytes().split(b"\0")
        if depth != 0 or executable != shell_exe:
            break
        status = (process / "status").read_text(encoding="ascii")
        pid = int(next(line.split()[1] for line in status.splitlines() if line.startswith("PPid:")))
    raise ValueError("current parent is not the Make recipe process")


def main() -> int:
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument("acknowledgement", choices=ACKNOWLEDGEMENTS)
    argument = parser.parse_args().acknowledgement
    try:
        if f"{argument}=1".encode("ascii") in current_make_argv():
            return 0
    except (OSError, ValueError, StopIteration):
        pass
    print(
        f"Require the exact {argument}=1 argument on the current Make argv; "
        "inherited MAKEFLAGS/MAKEOVERRIDES do not authorize this invocation. "
        "If Linux /proc cannot prove it, use the direct script's explicit "
        "--allow-app-data-reset option on a disposable test device.",
        file=sys.stderr,
    )
    return 2


if __name__ == "__main__":
    raise SystemExit(main())
