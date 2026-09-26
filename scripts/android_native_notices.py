"""Verify the shipped notices against the Go modules linked into an Android binary."""
import argparse
import base64
from collections import defaultdict
import hashlib
import json
from pathlib import Path
import re
import subprocess
import tempfile
from zipfile import ZipFile

if __package__:
    from .android_go_toolchain import base_path, manifest
else:
    from android_go_toolchain import base_path, manifest

ROOT = Path(__file__).resolve().parents[1]
ASSET = ROOT / "ui/flutter/assets/legal/ANDROID_GO_NOTICES.json"
LOCAL_MODULES = {
    "github.com/metacubex/mihomo": "third_party/mihomo",
    "github.com/metacubex/sing-tun": "third_party/mihomo/third_party/sing-tun",
    "github.com/seanbao/netpilot": ".",
}


def binary_components(artifact, abi):
    prefix = "lib" if artifact.suffix == ".apk" else "jni"
    with ZipFile(artifact) as archive, tempfile.TemporaryDirectory() as temp:
        library = Path(temp) / "libgojni.so"
        library.write_bytes(archive.read(f"{prefix}/{abi}/libgojni.so"))
        info = json.loads(subprocess.check_output(["go", "version", "-m", "-json", library]))
    components = []
    for module in sorted(info["Deps"], key=lambda m: m["Path"]):
        name = module["Path"]
        row = {"path": name, "version": module["Version"]}
        if "Replace" in module:
            # Embedded build paths can refer to a different checkout. Only the
            # known repository replacements can supply corresponding source.
            source = LOCAL_MODULES[name]
            built_source = Path(module["Replace"]["Path"])
            known_path = source == "." or built_source.parts[-len(Path(source).parts):] == Path(source).parts
            if module["Replace"].get("Version") not in (None, "", "(devel)") or not known_path:
                raise ValueError(f"unexpected replacement for {name}")
            row["local_source"] = source
        else:
            row["sum"] = module["Sum"]
        components.append(row)
    return {"go_version": info["GoVersion"], "components": components}


def is_notice(name):
    p = Path(name)
    if p.suffix.lower() in {".go", ".py", ".sh", ".c", ".h"}:
        return False
    return (re.fullmatch(r"(?:licen[cs]es?|copying|notices?|copyright|unlicense)(?:[.-][\w.-]+)?",
                         p.name, re.IGNORECASE) is not None or
            "licenses" in p.parts[:-1] and p.suffix.lower() in {".txt", ".md"})


def remote_notices(module, cache):
    name, version = module["path"], module["version"]
    escaped = re.sub(r"[A-Z]", lambda match: "!" + match[0].lower(), name)
    archive = cache / "cache/download" / escaped / "@v" / (version + ".zip")
    prefix = f"{name}@{version}/"
    checksum = hashlib.sha256()
    files = {}
    with ZipFile(archive) as z:
        for member in sorted(z.namelist()):
            if not member.startswith(prefix) or "\n" in member:
                raise ValueError(f"invalid module archive member in {name}")
            raw = z.read(member)
            # Go's dirhash.Hash1 authenticates the names and contents of all entries.
            checksum.update(f"{hashlib.sha256(raw).hexdigest()}  {member}\n".encode())
            relative = member[len(prefix):]
            if not member.endswith("/") and is_notice(relative):
                files[relative] = raw
    if module["sum"] != "h1:" + base64.b64encode(checksum.digest()).decode():
        raise ValueError(f"source archive differs from linked module {name}@{version}")
    return files


def build_notices(inventory):
    cache = Path(subprocess.check_output(["go", "env", "GOMODCACHE"], text=True).strip())
    version = inventory["go_version"]
    if version != manifest()["version"]:
        raise ValueError("native Go version differs from the pinned Android toolchain")
    texts = defaultdict(list)
    texts[(base_path() / version / "LICENSE").read_bytes()].append(f"Go {version} / LICENSE")
    for module in inventory["components"]:
        if "local_source" in module:
            root = ROOT / module["local_source"]
            files = {"LICENSE": (root / "LICENSE").read_bytes()}
            if module["local_source"] != ".":
                for file in root.rglob("*"):
                    relative = file.relative_to(root)
                    if relative.parts[0] != "third_party" and file.is_file() and is_notice(relative):
                        files[relative.as_posix()] = file.read_bytes()
        else:
            files = remote_notices(module, cache)
        if not files:
            raise ValueError(f"no source notice found for {module['path']}")
        for path, raw in sorted(files.items()):
            texts[raw].append(f"{module['path']}@{module['version']} / {path}")
    return {**inventory, "notices": [
        {"sha256": hashlib.sha256(raw).hexdigest(), "sources": sorted(sources), "text": raw.decode("utf-8")}
        for raw, sources in sorted(texts.items(), key=lambda item: min(item[1]))
    ]}


def check_inventory(inventory, bundled):
    if any(bundled[key] != value for key, value in inventory.items()):
        raise ValueError("packaged Go notice inventory differs from the linked Android binary")


def main():
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument("artifact", type=Path)
    parser.add_argument("--abi", default="arm64-v8a", choices=["arm64-v8a", "x86_64"])
    mode = parser.add_mutually_exclusive_group()
    mode.add_argument("--write", action="store_true", help="regenerate from matching local source archives")
    mode.add_argument("--check-sources", action="store_true", help="compare all original notice texts")
    args = parser.parse_args()
    inventory = binary_components(args.artifact, args.abi)
    if args.write or args.check_sources:
        expected = json.dumps(build_notices(inventory), ensure_ascii=False, indent=2) + "\n"
        if args.write:
            ASSET.write_bytes(expected.encode())
        elif ASSET.read_bytes() != expected.encode():
            raise SystemExit("packaged Go notices differ from the pinned source archives")
    bundled = json.loads(ASSET.read_bytes())
    check_inventory(inventory, bundled)
    print(f"{inventory['go_version']} · {len(inventory['components'])} modules · {len(bundled['notices'])} distinct notices")


if __name__ == "__main__":
    main()
