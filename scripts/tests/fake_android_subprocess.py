"""Build a narrow subprocess environment for generated fake Android tools.

The full host gate runs these tests inside a bubblewrap namespace with no host
USB bus, no host/network ADB server, and the fixed SDK adb/emulator bind-mounted
to /bin/false.  scripts/env.sh additionally pins ADB/ADB_BIN and PATH while the
active marker is present.  Device-script unit tests need to execute their own
temporary shell fakes, so only those subprocesses remove the active marker.

Inside the full gate every selected fake executable and every newly injected
PATH/SDK directory must belong to the invocation-private TMPDIR.  The blocked
ADB server endpoint and the physical namespace isolation remain inherited.
"""

from __future__ import annotations

from collections.abc import Mapping
import os
from pathlib import Path


ACTIVE = "NETPILOT_VERIFY_LOCAL_NO_DEVICE_ACTIVE"
SCRIPT_TEST_CHILD = "NETPILOT_VERIFY_LOCAL_NO_DEVICE_SCRIPT_TEST_CHILD"


def _is_beneath(path: Path, root: Path) -> bool:
    try:
        path.relative_to(root)
    except ValueError:
        return False
    return path != root


def _require_private_directory(value: str, root: Path, label: str) -> Path:
    candidate = Path(value)
    if not candidate.is_absolute() or candidate.is_symlink():
        raise ValueError(f"{label} must be one absolute non-symlink directory")
    resolved = candidate.resolve(strict=True)
    if resolved != candidate or not resolved.is_dir() or not _is_beneath(resolved, root):
        raise ValueError(f"{label} must be inside the no-device test TMPDIR")
    metadata = resolved.stat()
    if metadata.st_uid != os.getuid():
        raise ValueError(f"{label} must be owned by the current user")
    return resolved


def _require_generated_executable(value: str, root: Path, label: str) -> Path:
    if value == "/bin/false":
        return Path(value)
    candidate = Path(value)
    if not candidate.is_absolute() or candidate.is_symlink():
        raise ValueError(f"{label} must be one absolute non-symlink executable")
    resolved = candidate.resolve(strict=True)
    metadata = resolved.stat()
    if (
        resolved != candidate
        or not resolved.is_file()
        or not _is_beneath(resolved, root)
        or metadata.st_uid != os.getuid()
        or metadata.st_nlink != 1
        or not os.access(resolved, os.X_OK)
    ):
        raise ValueError(
            f"{label} must be a private generated executable inside "
            "the no-device test TMPDIR"
        )
    with resolved.open("rb") as executable:
        header = executable.read(4)
    if header == b"\x7fELF" or b"\0" in header:
        raise ValueError(f"{label} must be a generated script, not a native binary")
    return resolved


def _validate_active_overrides(
    inherited: Mapping[str, str],
    overrides: Mapping[str, str],
) -> None:
    gradle_home = Path(
        inherited.get("NETPILOT_VERIFY_LOCAL_NO_DEVICE_GRADLE_HOME", "")
    )
    temporary = Path(inherited.get("TMPDIR", ""))
    if (
        not gradle_home.is_absolute()
        or not temporary.is_absolute()
        or temporary != gradle_home / "tmp"
        or temporary.is_symlink()
        or temporary.resolve(strict=True) != temporary
        or not temporary.is_dir()
        or temporary.stat().st_uid != os.getuid()
    ):
        raise RuntimeError(
            "the active no-device gate has no valid invocation-private TMPDIR"
        )

    android_home = overrides.get("ANDROID_HOME")
    android_sdk_root = overrides.get("ANDROID_SDK_ROOT")
    if android_home is not None or android_sdk_root is not None:
        if android_home is None or android_sdk_root != android_home:
            raise ValueError(
                "fake ANDROID_HOME and ANDROID_SDK_ROOT must be the same directory"
            )
        sdk = _require_private_directory(android_home, temporary, "ANDROID_HOME")
        for relative, label in (
            ("platform-tools/adb", "fake SDK adb"),
            ("emulator/emulator", "fake SDK emulator"),
        ):
            executable = sdk / relative
            if executable.exists() or executable.is_symlink():
                _require_generated_executable(str(executable), temporary, label)

    flutter_home = overrides.get("FLUTTER_HOME")
    if flutter_home is not None:
        _require_private_directory(flutter_home, temporary, "FLUTTER_HOME")

    for variable in ("ADB", "ADB_BIN"):
        selected = overrides.get(variable)
        if selected is not None:
            _require_generated_executable(selected, temporary, variable)

    selected_path = overrides.get("PATH")
    if selected_path is not None:
        inherited_components = set(inherited.get("PATH", "").split(os.pathsep))
        for component in selected_path.split(os.pathsep):
            if component in inherited_components:
                continue
            _require_private_directory(component, temporary, "injected PATH entry")


def fake_android_subprocess_environment(
    overrides: Mapping[str, str] | None = None,
    *,
    inherited_environment: Mapping[str, str] | None = None,
) -> dict[str, str]:
    """Return an environment that may execute only generated Android fakes.

    Outside the full no-device gate this is equivalent to ``os.environ.copy()``
    plus the supplied overrides.  Inside the gate, fake paths are validated
    before the active marker and inherited ADB blockers are removed from this
    one child environment.
    """

    inherited = dict(
        os.environ if inherited_environment is None else inherited_environment
    )
    selected = dict(overrides or {})
    if inherited.get(ACTIVE) == "1":
        _validate_active_overrides(inherited, selected)
        inherited.pop(ACTIVE, None)
        inherited.pop("ADB", None)
        inherited.pop("ADB_BIN", None)
        inherited[SCRIPT_TEST_CHILD] = "1"
    inherited.update(selected)
    return inherited


def sanitize_fake_android_subprocess_environment(
    candidate_environment: Mapping[str, str],
    *,
    inherited_environment: Mapping[str, str] | None = None,
) -> dict[str, str]:
    """Validate and sanitize an already assembled fake-tool environment."""

    inherited = dict(
        os.environ if inherited_environment is None else inherited_environment
    )
    candidate = dict(candidate_environment)
    overrides = {
        name: value
        for name, value in candidate.items()
        if inherited.get(name) != value
    }
    environment = fake_android_subprocess_environment(
        overrides,
        inherited_environment=inherited,
    )
    for name in inherited.keys() - candidate.keys():
        environment.pop(name, None)
    return environment
