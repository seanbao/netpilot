#!/usr/bin/env python3
"""Bind one current Debug Preview APK/AAR to source and observed runtime inventory.

This is a local, offline collector, not a Release or license-compliance gate.
The output directory must be new and outside the repository. Android SDK tools
and Go must already be installed; this tool never downloads dependencies.
"""
from __future__ import annotations

import argparse
import ctypes
import errno
import gzip
import hashlib
import json
import os
from pathlib import Path, PurePosixPath
import re
import shlex
import shutil
import stat
import subprocess
import sys
import tarfile
import tempfile
from urllib.parse import quote, unquote, urljoin, urlparse
import zipfile

try:
    from scripts import android_debug_build_evidence as evidence
    from scripts.assert_android_aar_contract import verify_android_aar, _validate_zip_entry_names
    from scripts.assert_android_debug_apk import verify_android_debug_apk
    from scripts.assert_android_release import find_apkanalyzer, run_apkanalyzer
    from scripts.assert_android_legal_assets import verify_android_legal_assets
    from scripts.assert_mihomo_geodata_apk import verify_mihomo_geodata_apk
except ModuleNotFoundError:
    import android_debug_build_evidence as evidence
    from assert_android_aar_contract import verify_android_aar, _validate_zip_entry_names
    from assert_android_debug_apk import verify_android_debug_apk
    from assert_android_release import find_apkanalyzer, run_apkanalyzer
    from assert_android_legal_assets import verify_android_legal_assets
    from assert_mihomo_geodata_apk import verify_mihomo_geodata_apk


SCHEMA = "netpilot.debug-preview-bundle.v1"
SOURCE_SCHEMA = "netpilot.preview-full-source.v1"
INVENTORY_SCHEMA = "netpilot.android-runtime-inventory.v1"
MAX_BYTES = 512 * 1024 * 1024
MAX_FILES = 50_000
MAX_JSON = 16 * 1024 * 1024
EXTRA_SOURCE = ("LICENSE", "LEGAL.md", "SOURCE.md", "PRIVACY.md", "THIRD_PARTY_NOTICES.md",
                "CONTRIBUTING.md", "README.md", "README_EN.md", "docs", ".github",
                "ui/flutter/README.md", "ui/flutter/test")
OPTIONAL_SOURCE = (".gitignore", ".gitattributes", ".editorconfig", "ui/flutter/analysis_options.yaml",
                   "ui/flutter/l10n.yaml", "ui/flutter/tool")
EXCLUDED_DIRS = frozenset({".git", "__pycache__", ".gradle", ".dart_tool", "build", "tmp", ".private",
                          ".base", ".aws", "node_modules", ".idea", ".vscode"})
SIGNING_SUFFIXES = frozenset({".jks", ".keystore", ".p12", ".pfx"})
SHA = re.compile(r"[0-9a-f]{64}")


class PackageError(ValueError):
    pass


def need(ok, label):
    if not ok:
        raise PackageError(label)


def canonical(value):
    return (json.dumps(value, ensure_ascii=False, sort_keys=True, separators=(",", ":"), allow_nan=False) + "\n").encode()


def digest(body):
    return hashlib.sha256(body).hexdigest()


def safe_name(value):
    need(isinstance(value, str) and value and "\\" not in value and "\x00" not in value and
         not any(ord(c) < 32 for c in value), "unsafe_public_name")
    path = PurePosixPath(value)
    need(not path.is_absolute() and path.as_posix() == value and all(p not in ("", ".", "..") for p in value.split("/")), "unsafe_public_name")
    return value


def regular(path, limit=MAX_BYTES):
    path = Path(os.path.abspath(path))
    for item in (path, *path.parents):
        need(not item.is_symlink(), "symbolic_input_rejected")
    info = path.stat()
    need(stat.S_ISREG(info.st_mode) and 0 <= info.st_size <= limit, "input_file_size_or_type")
    return path


def hash_file(path, limit=MAX_BYTES):
    path = regular(path, limit)
    before = path.stat()
    h, total = hashlib.sha256(), 0
    with path.open("rb") as stream:
        for chunk in iter(lambda: stream.read(1024 * 1024), b""):
            total += len(chunk)
            need(total <= limit, "input_grew_beyond_bound")
            h.update(chunk)
    after = path.stat()
    need((before.st_dev, before.st_ino, before.st_size, before.st_mtime_ns, before.st_mode) ==
         (after.st_dev, after.st_ino, after.st_size, after.st_mtime_ns, after.st_mode) and total == before.st_size,
         "input_changed_while_reading")
    return {"sha256": h.hexdigest(), "size": total}


def json_file(path):
    path = regular(path, MAX_JSON)
    before = hash_file(path, MAX_JSON)
    with path.open("rb") as stream:
        body = stream.read(MAX_JSON + 1)
    need(len(body) <= MAX_JSON and digest(body) == before["sha256"] and hash_file(path, MAX_JSON) == before, "json_input_changed")
    def pairs(items):
        result = {}
        for key, value in items:
            need(key not in result, "duplicate_json_key")
            result[key] = value
        return result
    return json.loads(body.decode("utf-8"), object_pairs_hook=pairs,
                      parse_constant=lambda _: (_ for _ in ()).throw(PackageError("nonfinite_json")))


def repo_file(root, value):
    safe_name(value)
    path = regular(root / value)
    need(path.is_relative_to(root), "artifact_outside_repository")
    return path


def excluded(relative):
    p = PurePosixPath(relative)
    return (bool(set(p.parts) & EXCLUDED_DIRS) or
            relative.startswith("ui/flutter/test/failures/") or p.suffix in {".pyc", ".pyo"} or
            p.suffix.lower() in SIGNING_SUFFIXES or p.name in {"key.properties", "keystore.properties", "local.properties"})


def source_snapshot(root):
    baseline = evidence._regular_files(root, evidence.SOURCE_INPUTS)
    selected = {p.relative_to(root).as_posix(): p for p in baseline}
    need(not any(excluded(name) for name in selected), "source_v2_contains_excluded_private_or_build_material")
    roots = list(EXTRA_SOURCE) + [name for name in OPTIONAL_SOURCE if (root / name).exists()]
    for name in roots:
        start = root / name
        need(start.exists() and not start.is_symlink(), "required_full_source_missing_or_symbolic")
        if start.is_file():
            selected[safe_name(name)] = start
            continue
        for directory, names, filenames in os.walk(start, followlinks=False):
            parent = Path(directory)
            kept = []
            for child in names:
                rel = (parent / child).relative_to(root).as_posix()
                if excluded(rel + "/placeholder"):
                    continue
                need(not (parent / child).is_symlink(), "symbolic_source_directory")
                kept.append(child)
            names[:] = kept
            for child in filenames:
                path = parent / child
                rel = safe_name(path.relative_to(root).as_posix())
                if not excluded(rel):
                    selected[rel] = path
    need(0 < len(selected) <= MAX_FILES, "full_source_file_count_bound")
    rows, total = [], 0
    for name, path in sorted(selected.items()):
        identity = hash_file(path)
        total += identity["size"]
        need(total <= MAX_BYTES, "full_source_total_size_bound")
        mode = stat.S_IMODE(path.stat().st_mode)
        need(mode <= 0o777, "source_special_mode_rejected")
        rows.append({"path": name, "mode": mode, **identity})
    return rows


def source_identity(rows):
    return digest(SOURCE_SCHEMA.encode() + b"\0" + canonical(rows))


def archive_source(root, rows, target):
    with target.open("xb") as raw, gzip.GzipFile(filename="", mode="wb", fileobj=raw, mtime=0) as gz:
        with tarfile.open(fileobj=gz, mode="w|", format=tarfile.PAX_FORMAT) as archive:
            for row in rows:
                path = regular(root / safe_name(row["path"]))
                need(hash_file(path) == {k: row[k] for k in ("sha256", "size")}, "source_changed_before_archive")
                info = tarfile.TarInfo(row["path"])
                info.size, info.mode, info.mtime = row["size"], row["mode"], 0
                info.uid = info.gid = 0
                info.uname = info.gname = ""
                with path.open("rb") as stream:
                    archive.addfile(info, stream)
                need(hash_file(path) == {k: row[k] for k in ("sha256", "size")}, "source_changed_during_archive")


def verify_build(root, evidence_path):
    recorded = evidence.read_evidence(evidence_path)
    need(recorded["schema"] == evidence.SCHEMA, "build_evidence_v2_required")
    files = {key: repo_file(root, recorded[key + "_path"]) for key in ("aar", "app_apk", "test_apk")}
    need(len(set(files.values())) == 3, "distinct_app_test_aar_required")
    current = evidence.current_manifest(root=root, aar_abi=recorded["aar_abi"], target_platform=recorded["target_platform"],
        split_per_abi=recorded["split_per_abi"] == "1", aar=files["aar"], app_apk=files["app_apk"], test_apk=files["test_apk"])
    try:
        evidence.verify_evidence(evidence_path, current)
    except evidence.BuildEvidenceError as exc:
        raise PackageError("current_build_evidence_mismatch_rebuild_candidate") from exc
    return current, files


def verify_contracts(files, abi):
    verify_android_aar(files["aar"], expected_abi=abi)
    apk = verify_android_debug_apk(files["app_apk"], expected_abi=abi)
    verify_android_legal_assets(files["app_apk"])
    verify_mihomo_geodata_apk(files["app_apk"])
    analyzer = find_apkanalyzer()
    name = run_apkanalyzer(analyzer, files["app_apk"], "manifest", "version-name")
    code = run_apkanalyzer(analyzer, files["app_apk"], "manifest", "version-code")
    need(re.fullmatch(r"[A-Za-z0-9._+-]+", name) and code.isdecimal() and int(code) > 0, "apk_version_identity")
    return {"application_id": apk.application_id, "min_sdk": apk.min_sdk, "version_name": name, "version_code": int(code),
            "debuggable": True, "signed": apk.signed}


def gradle_inventory(path, root, build, native_sources=None):
    data = json_file(path)
    need(data.get("schema") == INVENTORY_SCHEMA and data.get("source_sha256") == build["source_sha256"] and
         data.get("apk_sha256") == build["app_apk_sha256"] and data.get("abi") == build["aar_abi"] and
         data.get("target_platform") == build["target_platform"] and
         data.get("variant") == data.get("build_type") == "debug" and data.get("aar_variant") == "standard", "gradle_inventory_identity")
    components, checks = {}, []
    need(isinstance(data.get("components"), list) and 0 < len(data["components"]) <= 10_000, "gradle_component_count")
    for row in data.get("components", []):
        ref = row.get("id")
        need(isinstance(ref, str) and ref not in components, "gradle_component_id")
        kind = row.get("kind")
        need(kind in {"application", "module", "file", "resolution-metadata"} and isinstance(row.get("name"), str), "gradle_component_kind")
        artifacts = []
        native_abis, payload = set(), False
        for item in row.get("artifacts", []):
            need(isinstance(item.get("path"), str) and SHA.fullmatch(item.get("sha256", "")) and
                 type(item.get("size")) is int and item["size"] > 0, "gradle_artifact_descriptor")
            artifact = Path(item["path"])
            if not artifact.is_absolute():
                artifact = root / artifact
            identity = hash_file(artifact)
            need(identity == {k: item[k] for k in ("sha256", "size")}, "gradle_artifact_changed")
            checks.append((artifact, identity))
            exported = {"name": safe_name(artifact.name), **identity}
            if artifact.suffix.lower() in {".jar", ".aar"}:
                with zipfile.ZipFile(artifact) as archive:
                    entries = _validate_zip_entry_names(archive, archive_label="runtime artifact")
                    native = []
                    for name, member in entries.items():
                        if member.is_dir():
                            continue
                        payload = payload or name.endswith(".class") or name.startswith(("res/", "assets/")) or name == "classes.jar" and member.file_size > 22
                        if match := re.fullmatch(r"(?:jni|lib)/([^/]+)/([^/]+\.so)", name):
                            native_abis.add(match[1])
                            if match[1] == build["aar_abi"]:
                                h, size = hashlib.sha256(), 0
                                with archive.open(member) as stream:
                                    for chunk in iter(lambda: stream.read(1024 * 1024), b""):
                                        size += len(chunk)
                                        need(size <= MAX_BYTES, "native_library_size_bound")
                                        h.update(chunk)
                                native.append({"abi": match[1], "name": match[2], "sha256": h.hexdigest(), "size": size})
                                if native_sources is not None:
                                    native_sources.setdefault(match[2], []).append({"archive": artifact, "member": name,
                                        "sha256": h.hexdigest(), "component": ref, "group": row.get("group"), "name": row["name"]})
                    if native:
                        exported["native_libraries"] = sorted(native, key=lambda v: (v["abi"], v["name"]))
            artifacts.append(exported)
        if ref == "app":
            need(kind == "application" and row["name"] == "NetPilot", "gradle_app_root")
        elif kind == "file":
            need(len(artifacts) == 1 and ref == "file:sha256:" + artifacts[0]["sha256"], "gradle_local_file_identity")
            need(row["name"] == artifacts[0]["name"], "gradle_local_filename_required")
        else:
            need(kind in {"module", "resolution-metadata"}, "gradle_nonroot_component_kind")
            coordinate = ":".join(("maven", row.get("group", ""), row["name"], row.get("version", "")))
            need(ref == coordinate and all(re.fullmatch(r"[A-Za-z0-9_.+\-]+", v) for v in coordinate.split(":")[1:]), "gradle_maven_coordinate")
            need(bool(artifacts) == (kind == "module"), "gradle_runtime_vs_resolution_metadata")
            if row["group"] == "io.flutter" and re.fullmatch(r"(?:arm64_v8a|armeabi_v7a|x86_64|x86)_(?:debug|profile|release)", row["name"]):
                expected = {"arm64-v8a": "arm64_v8a_debug", "x86_64": "x86_64_debug"}[build["aar_abi"]]
                need(row["name"] == expected, "gradle_flutter_engine_wrong_abi_or_build_type")
        components[ref] = {"id": ref, "kind": kind, "name": row["name"], "artifacts": sorted(artifacts, key=lambda x: (x["name"], x["sha256"]))}
        if native_abis and build["aar_abi"] not in native_abis and not payload:
            components[ref]["abi_scope"] = "other-abi-only-not-packaged"
        for key in ("group", "version"):
            if key in row:
                components[ref][key] = row[key]
    local = "file:sha256:" + build["aar_sha256"]
    need("app" in components and local in components, "gradle_app_and_exact_go_aar_required")
    graph = {}
    for row in data.get("dependencies", []):
        ref, deps = row.get("ref"), row.get("dependsOn")
        need(ref in components and ref not in graph and isinstance(deps, list) and len(set(deps)) == len(deps) and
             all(d in components and d != ref for d in deps), "gradle_dependency_graph")
        graph[ref] = sorted(deps)
    need(set(graph) == set(components) and local in graph["app"], "complete_gradle_graph_and_aar_edge_required")
    reached, pending = set(), ["app"]
    while pending:
        ref = pending.pop()
        if ref not in reached:
            reached.add(ref)
            pending.extend(graph[ref])
    need(reached == set(components), "unreachable_gradle_component")
    return [components[k] for k in sorted(components)], graph, checks


def zip_member(path, name):
    with zipfile.ZipFile(regular(path)) as archive:
        entries = _validate_zip_entry_names(archive, archive_label="artifact")
        need(name in entries and not entries[name].is_dir(), "required_artifact_member_missing")
        return archive.read(entries[name])


def native_payload_join(original, packaged, strip_command=None):
    receipt = {"input_sha256": digest(original), "output_sha256": digest(packaged)}
    if original == packaged:
        return {**receipt, "transform": "identity"}
    if strip_command is None:
        ndk = os.environ.get("ANDROID_NDK_HOME")
        need(ndk is not None, "native_strip_tool_required_for_changed_apk_payload")
        strip_command = Path(ndk) / "toolchains/llvm/prebuilt/linux-x86_64/bin/llvm-strip"
    command = Path(strip_command)
    need(command.is_absolute() and command.name == "llvm-strip" and os.access(command, os.X_OK), "controlled_ndk_llvm_strip_required")
    actual_tool = regular(command.resolve())
    tool_identity = hash_file(actual_tool)
    try:
        version_result = subprocess.run([str(command), "--version"], check=True, capture_output=True, text=True, timeout=30)
        versions = re.findall(r"^\s*LLVM version ([A-Za-z0-9.+_\-]+)\s*$", version_result.stdout, re.MULTILINE)
        need(len(versions) == 1 and "llvm-strip" in version_result.stdout.splitlines()[0], "llvm_strip_version_identity")
        with tempfile.TemporaryDirectory(prefix="netpilot-preview-strip-") as tmp:
            source, output = Path(tmp) / "original.so", Path(tmp) / "packaged.so"
            source.write_bytes(original)
            subprocess.run([str(command), "--strip-unneeded", "-o", str(output), str(source)],
                           check=True, capture_output=True, timeout=60)
            need(hash_file(output)["sha256"] == receipt["output_sha256"] and output.read_bytes() == packaged,
                 "native_payload_does_not_match_exact_strip_unneeded")
    except (subprocess.SubprocessError, OSError) as exc:
        raise PackageError("native_strip_transform_failed") from exc
    need(command.resolve() == actual_tool and hash_file(actual_tool) == tool_identity, "native_strip_tool_changed")
    return {**receipt, "transform": "llvm-strip --strip-unneeded", "tool": {"name": "llvm-strip", "version": versions[0], **tool_identity}}


def go_inventory(aar, abi, root, source_rows, go_command="go", native_body=None):
    body = zip_member(aar, f"jni/{abi}/libgojni.so") if native_body is None else native_body
    with tempfile.TemporaryDirectory(prefix="netpilot-preview-buildinfo-") as tmp:
        library = Path(tmp) / "libgojni.so"
        library.write_bytes(body)
        env = dict(os.environ, GOTOOLCHAIN="local", GONOSUMDB="*", GOPROXY="off")
        try:
            command = shutil.which(str(go_command))
            need(command is not None, "controlled_go_command_unavailable")
            result = subprocess.run([command, "version", "-m", "-json", str(library)], env=env, check=True,
                                    capture_output=True, text=True, timeout=30)
            info = json.loads(result.stdout)
        except (subprocess.SubprocessError, OSError, ValueError) as exc:
            raise PackageError("actual_aar_go_buildinfo_unavailable") from exc
    need(info.get("Path") == "gobind/gobind" and re.fullmatch(r"go1\.\d+\.\d+", info.get("GoVersion", "")) and
         any(v == {"Key": "-buildmode", "Value": "c-shared"} for v in info.get("Settings", [])), "go_c_shared_buildinfo_required")
    settings = {row.get("Key"): row.get("Value") for row in info.get("Settings", [])}
    need(settings.get("GOOS") == "android" and settings.get("GOARCH") == {"arm64-v8a": "arm64", "x86_64": "amd64"}.get(abi), "go_buildinfo_android_abi")
    modules = []
    for row in info.get("Deps", []):
        name, version = row.get("Path"), row.get("Version")
        need(isinstance(name, str) and re.fullmatch(r"[A-Za-z0-9][A-Za-z0-9_./+\-]*", name) and
             ".." not in name.split("/") and isinstance(version, str) and
             (version == "(devel)" or re.fullmatch(r"v[0-9][A-Za-z0-9.+\-]*", version)), "go_module_identity")
        module = {"name": name, "version": version}
        if row.get("Sum"):
            need(re.fullmatch(r"h1:[A-Za-z0-9+/]+={0,2}", row["Sum"]), "go_module_sum_format")
            module["module_sum"] = row["Sum"]
        if replacement := row.get("Replace"):
            location = Path(replacement["Path"])
            need(location.is_absolute() and location.resolve().is_relative_to(root), "unbundled_local_go_replace")
            prefix = location.resolve().relative_to(root).as_posix()
            selected = [r for r in source_rows if prefix == "." or r["path"] == prefix or r["path"].startswith(prefix + "/")]
            need(selected, "local_go_replace_source_missing")
            module["local_source"] = {"path": prefix, "tree_manifest_sha256": source_identity(selected)}
        modules.append(module)
    need(any(m["name"] == "github.com/seanbao/netpilot" and "local_source" in m for m in modules) and
         any(m["name"] == "github.com/metacubex/mihomo" and "local_source" in m for m in modules), "actual_local_core_and_mihomo_buildinfo_required")
    need(len({m["name"] for m in modules}) == len(modules), "duplicate_go_buildinfo_module")
    return {"version": info["GoVersion"], "library_sha256": digest(body), "modules": sorted(modules, key=lambda x: x["name"])}


def lock_packages(path):
    result, current = {}, None
    for line in regular(path, MAX_JSON).read_text().splitlines():
        if match := re.fullmatch(r"  ([A-Za-z0-9_]+):", line):
            current = match[1]
            need(current not in result, "duplicate_flutter_lock_package")
            result[current] = {}
        elif current and (match := re.fullmatch(r"    (dependency|source|version): (.+)", line)):
            key, value = match.groups()
            need(key not in result[current], "duplicate_flutter_lock_field")
            if value.startswith('"'):
                value = json.loads(value)
            elif value.startswith("'"):
                need(value.endswith("'"), "unsupported_flutter_lock_scalar")
                value = value[1:-1].replace("''", "'")
            need(isinstance(value, str) and "\n" not in value and "\r" not in value, "flutter_lock_scalar")
            result[current][key] = value
        elif line and not line.startswith(" ") and not line.startswith("#"):
            current = None
    return result


def uri_path(base, value):
    need(isinstance(value, str), "package_root_uri")
    parsed = urlparse(urljoin(base.as_uri(), value))
    need(parsed.scheme == "file" and not parsed.netloc and not parsed.query and not parsed.fragment, "local_package_uri_required")
    return Path(unquote(parsed.path)).resolve()


def depfile_rule(depfile, root):
    depfile = regular(depfile, MAX_JSON)
    text = depfile.read_text()
    # Flutter writes Make-style escaped filenames; no text is executed.
    split = re.search(r"(?<!\\):\s", text)
    need(split is not None, "flutter_depfile_rule_required")
    outputs = shlex.split(text[:split.start()])
    inputs = shlex.split(text[split.end():].replace("\\\n", ""))
    need(len(outputs) == 1 and len(inputs) <= 20_000 and inputs, "flutter_depfile_bounds")
    target = Path(outputs[0])
    if not target.is_absolute():
        target = root / "ui/flutter" / target
    need(target.name == "app.dill", "flutter_main_kernel_target_required")
    normalized = sorted({os.path.abspath(Path(raw) if Path(raw).is_absolute() else root / "ui/flutter" / raw) for raw in inputs})
    return target, normalized


def choose_depfile(root, apk, explicit=None):
    expected = digest(zip_member(apk, "assets/flutter_assets/kernel_blob.bin"))
    if explicit is not None:
        target, _ = depfile_rule(explicit, root)
        need(hash_file(target)["sha256"] == expected, "flutter_depfile_kernel_apk_mismatch")
        return explicit
    candidates = sorted((root / "ui/flutter/.dart_tool/flutter_build").glob("*/kernel_snapshot_program.d"))
    need(len(candidates) <= 256, "flutter_depfile_candidate_bound")
    matches = []
    for candidate in candidates:
        target, inputs = depfile_rule(candidate, root)
        if target.is_file() and hash_file(target)["sha256"] == expected:
            matches.append((candidate, inputs))
    need(matches, "matching_flutter_main_kernel_depfile_missing")
    need(all(inputs == matches[0][1] for _, inputs in matches), "ambiguous_matching_flutter_depfiles_require_explicit_input")
    return matches[0][0]


def flutter_inventory(depfile, apk, root):
    target, inputs = depfile_rule(depfile, root)
    kernel = hash_file(target)
    need(kernel["sha256"] == digest(zip_member(apk, "assets/flutter_assets/kernel_blob.bin")), "flutter_depfile_kernel_apk_mismatch")
    config_path = root / "ui/flutter/.dart_tool/package_config.json"
    config = json_file(config_path)
    need(config.get("configVersion") == 2, "flutter_package_config_version")
    locked = lock_packages(root / "ui/flutter/pubspec.lock")
    need(re.fullmatch(r"[0-9][A-Za-z0-9.+\-]*", config.get("flutterVersion", "")), "flutter_sdk_version_required")
    packages = []
    for p in config.get("packages", []):
        name = p.get("name")
        need(isinstance(name, str) and re.fullmatch(r"[a-zA-Z0-9_]+", name), "flutter_package_name")
        packages.append((name, uri_path(config_path, p["rootUri"])))
    need(len({name for name, _ in packages}) == len(packages), "duplicate_flutter_package_config")
    packages.sort(key=lambda row: len(str(row[1])), reverse=True)
    used, checks, unattributed = {}, [], 0
    for raw in sorted(set(inputs)):
        path = Path(raw)
        if not path.is_absolute():
            path = root / "ui/flutter" / path
        identity = hash_file(path)
        checks.append((path, identity))
        match = next(((name, location) for name, location in packages if path.is_relative_to(location)), None)
        if match is None:
            unattributed += 1
            continue
        name, location = match
        row = used.setdefault(name, {"name": name, "inputs": []})
        row["inputs"].append({"path": safe_name(path.relative_to(location).as_posix()), **identity})
    need("netpilot" in used, "main_flutter_application_inputs_required")
    for name, row in used.items():
        if name == "netpilot":
            row.update(source="application")
        else:
            need(name in locked and all(k in locked[name] for k in ("version", "source", "dependency")), "compiled_flutter_package_missing_lock_identity")
            need(locked[name]["source"] in {"hosted", "sdk"}, "unsupported_compiled_flutter_source")
            need(re.fullmatch(r"[0-9][A-Za-z0-9.+\-]*", locked[name]["version"]) and
                 locked[name]["dependency"] in {"direct main", "direct dev", "transitive"}, "flutter_locked_version_or_dependency")
            row.update(locked[name])
    for file in (target, config_path, root / "ui/flutter/pubspec.lock", depfile):
        checks.append((file, hash_file(file)))
    return {"kernel_sha256": kernel["sha256"], "input_count": len(inputs), "unattributed_input_count": unattributed,
            "sdk_version": config.get("flutterVersion", "unknown"), "packages": [used[k] for k in sorted(used)]}, checks


def properties(values):
    return [{"name": "netpilot:" + k, "value": str(v)} for k, v in sorted(values.items())]


# These are declared local statements, not a compatibility or ownership conclusion.
_NOTICE_IDENTITY = ('47cc0bf79826b939bde780dea58470675984bdfa73bcd08cfbafdcfff16e1378', 52559)
_DECLARED_LICENSES = {
    "netpilot": {"expression": "GPL-3.0-only", "evidence": (
        {"path": "THIRD_PARTY_NOTICES.md", "sha256": _NOTICE_IDENTITY[0], "size": _NOTICE_IDENTITY[1],
         "role": "declaration", "lines": [11, 12]},
        {"path": "LICENSE", "sha256": "3972dc9744f6499f0f9b2dbf76696f2ae7ad8af9b23dde66d6af86c9dfb36986",
         "size": 35149, "role": "license-text"})},
    "okhttp": {"expression": "Apache-2.0", "evidence": (
        {"path": "THIRD_PARTY_NOTICES.md", "sha256": _NOTICE_IDENTITY[0], "size": _NOTICE_IDENTITY[1],
         "role": "declaration", "lines": [53, 59]},
        {"path": "ui/flutter/assets/legal/OKHTTP_LICENSE.txt",
         "sha256": "cfc7749b96f63bd31c3c42b5c471bf756814053e847c10f3eb003417bc523d30",
         "size": 11358, "role": "license-text"})},
    "okio": {"expression": "Apache-2.0", "evidence": (
        {"path": "THIRD_PARTY_NOTICES.md", "sha256": _NOTICE_IDENTITY[0], "size": _NOTICE_IDENTITY[1],
         "role": "declaration", "lines": [66, 72]},
        {"path": "ui/flutter/assets/legal/OKIO_LICENSE.txt",
         "sha256": "cfc7749b96f63bd31c3c42b5c471bf756814053e847c10f3eb003417bc523d30",
         "size": 11358, "role": "license-text"})},
    "go-sqlite3": {"expression": "MIT", "evidence": (
        {"path": "THIRD_PARTY_NOTICES.md", "sha256": _NOTICE_IDENTITY[0], "size": _NOTICE_IDENTITY[1],
         "role": "declaration", "lines": [85, 94]},
        {"path": "ui/flutter/assets/legal/GO_SQLITE3_LICENSE.txt",
         "sha256": "8929c89a593807bf0c042272adc7301376a661050876bd702ebdd36cd7c55d2b", "size": 1068, "role": "license-text"})},
    "julianday": {"expression": "MIT", "evidence": (
        {"path": "THIRD_PARTY_NOTICES.md", "sha256": _NOTICE_IDENTITY[0], "size": _NOTICE_IDENTITY[1],
         "role": "declaration", "lines": [100, 109]},
        {"path": "ui/flutter/assets/legal/JULIANDAY_LICENSE.txt",
         "sha256": "38ae43959daf953a393a585b2988672cb65a5a541aca0d0be5e72595a0a16883", "size": 1068, "role": "license-text"})},
    "gofrs-uuid": {"expression": "MIT", "evidence": (
        {"path": "THIRD_PARTY_NOTICES.md", "sha256": _NOTICE_IDENTITY[0], "size": _NOTICE_IDENTITY[1],
         "role": "declaration", "lines": [115, 124]},
        {"path": "ui/flutter/assets/legal/GOFRS_UUID_LICENSE.txt",
         "sha256": "92a328e1d5f3269b42e2ce32b4494eafdb3132f204a911c5c95cf3d8465490e4", "size": 1082, "role": "license-text"})},
    "androidx-work-runtime": {"expression": "Apache-2.0", "evidence": (
        {"path": "THIRD_PARTY_NOTICES.md", "sha256": _NOTICE_IDENTITY[0], "size": _NOTICE_IDENTITY[1],
         "role": "declaration", "lines": [130, 140]},
        {"path": "ui/flutter/assets/legal/MAVEN_WORK_RUNTIME_2.11.2.pom",
         "sha256": "f0703497ea0c6cf4c3b242ef9baa6d8cc28c194563f95340e57f0eff4ae29ee4", "size": 5195, "role": "publisher-pom-declaration"},
        {"path": "ui/flutter/assets/legal/ANDROIDX_WORK_ROOM_LICENSE.json",
         "sha256": "4ee854ecaf2912094ebec750438ee0d6fe41983394573ed947e1e6dbf7a4a571", "size": 11422, "role": "artifact-license-terms-record",
         "original_text_sha256": "809fa1ed21450f59827d1e9aec720bbc4b687434fa22283c6cb5dd82a47ab9c0", "original_text_size_bytes": 10175},
        {"path": "ui/flutter/assets/legal/OKHTTP_LICENSE.txt",
         "sha256": "cfc7749b96f63bd31c3c42b5c471bf756814053e847c10f3eb003417bc523d30", "size": 11358,
         "role": "standard-license-text"})},
    "androidx-room-runtime-android": {"expression": "Apache-2.0", "evidence": (
        {"path": "THIRD_PARTY_NOTICES.md", "sha256": _NOTICE_IDENTITY[0], "size": _NOTICE_IDENTITY[1],
         "role": "declaration", "lines": [147, 157]},
        {"path": "ui/flutter/assets/legal/MAVEN_ROOM_RUNTIME_ANDROID_2.7.0.pom",
         "sha256": "f592f541a9c19e506ab2b033d589a6124887aff58156ceb747db4cae4f1e83b0", "size": 7516, "role": "publisher-pom-declaration"},
        {"path": "ui/flutter/assets/legal/ANDROIDX_WORK_ROOM_LICENSE.json",
         "sha256": "4ee854ecaf2912094ebec750438ee0d6fe41983394573ed947e1e6dbf7a4a571", "size": 11422, "role": "artifact-license-terms-record",
         "original_text_sha256": "809fa1ed21450f59827d1e9aec720bbc4b687434fa22283c6cb5dd82a47ab9c0", "original_text_size_bytes": 10175},
        {"path": "ui/flutter/assets/legal/OKHTTP_LICENSE.txt",
         "sha256": "cfc7749b96f63bd31c3c42b5c471bf756814053e847c10f3eb003417bc523d30", "size": 11358,
         "role": "standard-license-text"})},
    "go-root-go-krypto": {"expression": "MIT", "evidence": (
        {"path": "THIRD_PARTY_NOTICES.md", "sha256": _NOTICE_IDENTITY[0], "size": _NOTICE_IDENTITY[1],
         "role": "declaration", "lines": [164, 172]},
        {"path": "ui/flutter/assets/legal/GO_KRYPTO_LICENSE.json", "sha256": "4d5f03483a3dd0a7e91b56fee48d05f5a55ff564e6ad3d65cc51f5d1c86b099f", "size": 1986,
         "role": "module-root-original-license-record", "original_text_sha256": "c2d2b9696b1303056e763bf9669bfdb956deb2d30dc5503ae9cdab8ee228e59f",
         "original_text_size_bytes": 1071})},
    "go-root-brotli": {"expression": "MIT", "evidence": (
        {"path": "THIRD_PARTY_NOTICES.md", "sha256": _NOTICE_IDENTITY[0], "size": _NOTICE_IDENTITY[1],
         "role": "declaration", "lines": [181, 189]},
        {"path": "ui/flutter/assets/legal/BROTLI_LICENSE.json", "sha256": "acb88c9503d96187f1ebb574b21b302fa6249942dae6f95a76a4fe520f725edf", "size": 1993,
         "role": "module-root-original-license-record", "original_text_sha256": "3d180008e36922a4e8daec11c34c7af264fed5962d07924aea928c38e8663c94",
         "original_text_size_bytes": 1084})},
    "go-root-ajg-form": {"expression": "BSD-3-Clause", "evidence": (
        {"path": "THIRD_PARTY_NOTICES.md", "sha256": _NOTICE_IDENTITY[0], "size": _NOTICE_IDENTITY[1],
         "role": "declaration", "lines": [198, 206]},
        {"path": "ui/flutter/assets/legal/AJG_FORM_LICENSE.json", "sha256": "645fc6714c73da26dc71720ac5fbd7ddc5b5e40f37ab99f721cc3c1d4653ecdc", "size": 2365,
         "role": "module-root-original-license-record", "original_text_sha256": "a66b5c17a29c5b28713fc55662593eb22fab1332d0060bdae5ff8c890e821c67",
         "original_text_size_bytes": 1481})},
    "go-root-generic-list-go": {"expression": "BSD-3-Clause", "evidence": (
        {"path": "THIRD_PARTY_NOTICES.md", "sha256": _NOTICE_IDENTITY[0], "size": _NOTICE_IDENTITY[1],
         "role": "declaration", "lines": [215, 223]},
        {"path": "ui/flutter/assets/legal/GENERIC_LIST_GO_LICENSE.json", "sha256": "c56f30ac6c7ede4014b50c43b4328c5f50e97b3b53aef1310eb9d6782a2f1bb9", "size": 2415,
         "role": "module-root-original-license-record", "original_text_sha256": "2d36597f7117c38b006835ae7f537487207d8ec407aa9d9980794b2030cbc067",
         "original_text_size_bytes": 1479})},
    "go-root-bodgit-plumbing": {"expression": "BSD-3-Clause", "evidence": (
        {"path": "THIRD_PARTY_NOTICES.md", "sha256": _NOTICE_IDENTITY[0], "size": _NOTICE_IDENTITY[1],
         "role": "declaration", "lines": [232, 240]},
        {"path": "ui/flutter/assets/legal/BODGIT_PLUMBING_LICENSE.json", "sha256": "9fa2a3311c243f382b3c1e49aa5e6fea44ecc5b1fd6bd74c2a64d494a8ca4fdb", "size": 2427,
         "role": "module-root-original-license-record", "original_text_sha256": "5c74848524ad9ff97892be1d05418853eab0ea95e7f59545ba44153ef2017425",
         "original_text_size_bytes": 1512})},
    "go-root-bodgit-windows": {"expression": "BSD-3-Clause", "evidence": (
        {"path": "THIRD_PARTY_NOTICES.md", "sha256": _NOTICE_IDENTITY[0], "size": _NOTICE_IDENTITY[1],
         "role": "declaration", "lines": [249, 257]},
        {"path": "ui/flutter/assets/legal/BODGIT_WINDOWS_LICENSE.json", "sha256": "e7c318151e6599da1792563bfb3af1a09df18c1612250b387ea587696cd5b58c", "size": 2423,
         "role": "module-root-original-license-record", "original_text_sha256": "8e937a4f1e8d29fb77b8433044b21906774513e307153a53c68bd638c87a1b09",
         "original_text_size_bytes": 1512})},
'androidx-five-annotation-jvm': {'expression': 'Apache-2.0',
                                  'evidence': ({'path': 'THIRD_PARTY_NOTICES.md',
                                                'sha256': '47cc0bf79826b939bde780dea58470675984bdfa73bcd08cfbafdcfff16e1378',
                                                'size': 52559,
                                                'role': 'declaration',
                                                'lines': [266, 274]},
                                               {'path': 'ui/flutter/assets/legal/MAVEN_ANNOTATION_JVM_1.9.1.pom',
                                                'sha256': '89b99c218d60019316b50aab79816707bc21696c896a030e1b1ae038961bcb8e',
                                                'size': 1826,
                                                'role': 'publisher-pom-declaration'},
                                               {'path': 'ui/flutter/assets/legal/ANDROIDX_FIVE_ARTIFACT_LICENSES.json',
                                                'sha256': 'ee758c0336e9729bbfd12e2fbf7dcd8d1745c06090fad58b1f8d029b1846f3f6',
                                                'size': 16761,
                                                'role': 'artifact-license-terms-record',
                                                'original_text_sha256': '809fa1ed21450f59827d1e9aec720bbc4b687434fa22283c6cb5dd82a47ab9c0',
                                                'original_text_size_bytes': 10175})},
 'androidx-five-exifinterface': {'expression': 'Apache-2.0',
                                 'evidence': ({'path': 'THIRD_PARTY_NOTICES.md',
                                               'sha256': '47cc0bf79826b939bde780dea58470675984bdfa73bcd08cfbafdcfff16e1378',
                                               'size': 52559,
                                               'role': 'declaration',
                                               'lines': [282, 290]},
                                              {'path': 'ui/flutter/assets/legal/MAVEN_EXIFINTERFACE_1.4.1.pom',
                                               'sha256': '944e867584e20748613cc7610bd5fa10a968cc98cb59fdfdb863e9f0201df289',
                                               'size': 2004,
                                               'role': 'publisher-pom-declaration'},
                                              {'path': 'ui/flutter/assets/legal/ANDROIDX_FIVE_ARTIFACT_LICENSES.json',
                                               'sha256': 'ee758c0336e9729bbfd12e2fbf7dcd8d1745c06090fad58b1f8d029b1846f3f6',
                                               'size': 16761,
                                               'role': 'artifact-license-terms-record',
                                               'original_text_sha256': '809fa1ed21450f59827d1e9aec720bbc4b687434fa22283c6cb5dd82a47ab9c0',
                                               'original_text_size_bytes': 10175})},
 'androidx-five-room-common-jvm': {'expression': 'Apache-2.0',
                                   'evidence': ({'path': 'THIRD_PARTY_NOTICES.md',
                                                 'sha256': '47cc0bf79826b939bde780dea58470675984bdfa73bcd08cfbafdcfff16e1378',
                                                 'size': 52559,
                                                 'role': 'declaration',
                                                 'lines': [298, 306]},
                                                {'path': 'ui/flutter/assets/legal/MAVEN_ROOM_COMMON_JVM_2.7.0.pom',
                                                 'sha256': '8ea01b5d78a7eee5697975ab5d0ef5b8aad1f9566dc915b1807858f6b9270be8',
                                                 'size': 4795,
                                                 'role': 'publisher-pom-declaration'},
                                                {'path': 'ui/flutter/assets/legal/ANDROIDX_FIVE_ARTIFACT_LICENSES.json',
                                                 'sha256': 'ee758c0336e9729bbfd12e2fbf7dcd8d1745c06090fad58b1f8d029b1846f3f6',
                                                 'size': 16761,
                                                 'role': 'artifact-license-terms-record',
                                                 'original_text_sha256': '809fa1ed21450f59827d1e9aec720bbc4b687434fa22283c6cb5dd82a47ab9c0',
                                                 'original_text_size_bytes': 10175})},
 'androidx-five-sqlite-android': {'expression': 'Apache-2.0',
                                  'evidence': ({'path': 'THIRD_PARTY_NOTICES.md',
                                                'sha256': '47cc0bf79826b939bde780dea58470675984bdfa73bcd08cfbafdcfff16e1378',
                                                'size': 52559,
                                                'role': 'declaration',
                                                'lines': [314, 322]},
                                               {'path': 'ui/flutter/assets/legal/MAVEN_SQLITE_ANDROID_2.5.0.pom',
                                                'sha256': 'e5dc07ce1a335bcd127c3d04b594dd2a83f61887a5e933327373866cc4edbf30',
                                                'size': 3184,
                                                'role': 'publisher-pom-declaration'},
                                               {'path': 'ui/flutter/assets/legal/ANDROIDX_FIVE_ARTIFACT_LICENSES.json',
                                                'sha256': 'ee758c0336e9729bbfd12e2fbf7dcd8d1745c06090fad58b1f8d029b1846f3f6',
                                                'size': 16761,
                                                'role': 'artifact-license-terms-record',
                                                'original_text_sha256': '809fa1ed21450f59827d1e9aec720bbc4b687434fa22283c6cb5dd82a47ab9c0',
                                                'original_text_size_bytes': 10175})},
 'androidx-five-sqlite-framework-android': {'expression': 'Apache-2.0',
                                            'evidence': ({'path': 'THIRD_PARTY_NOTICES.md',
                                                          'sha256': '47cc0bf79826b939bde780dea58470675984bdfa73bcd08cfbafdcfff16e1378',
                                                          'size': 52559,
                                                          'role': 'declaration',
                                                          'lines': [330, 338]},
                                                         {'path': 'ui/flutter/assets/legal/MAVEN_SQLITE_FRAMEWORK_ANDROID_2.5.0.pom',
                                                          'sha256': '8d1f2657347e05d7145990bdc84d091a296a2ce1eccc007c25e71ebaef02ceec',
                                                          'size': 3434,
                                                          'role': 'publisher-pom-declaration'},
                                                         {'path': 'ui/flutter/assets/legal/ANDROIDX_FIVE_ARTIFACT_LICENSES.json',
                                                          'sha256': 'ee758c0336e9729bbfd12e2fbf7dcd8d1745c06090fad58b1f8d029b1846f3f6',
                                                          'size': 16761,
                                                          'role': 'artifact-license-terms-record',
                                                          'original_text_sha256': '809fa1ed21450f59827d1e9aec720bbc4b687434fa22283c6cb5dd82a47ab9c0',
                                                          'original_text_size_bytes': 10175})},
 'maven-pom-androidx.activity:activity:1.8.1': {'expression': 'Apache-2.0',
                                                'evidence': ({'path': 'THIRD_PARTY_NOTICES.md',
                                                              'sha256': '47cc0bf79826b939bde780dea58470675984bdfa73bcd08cfbafdcfff16e1378',
                                                              'size': 52559,
                                                              'role': 'declaration',
                                                              'lines': [355, 361]},
                                                             {'path': 'ui/flutter/assets/legal/MAVEN_androidx.activity_activity_1.8.1.pom',
                                                              'sha256': 'c0ccbb0f6bd3f3a4fe338811dd8aee19b4919f4197613ee801bf33dd6dd702d7',
                                                              'size': 4131,
                                                              'role': 'publisher-pom-declaration'},
                                                             {'path': 'ui/flutter/assets/legal/MAVEN_DIRECT_PUBLISHER_DECLARATIONS.json',
                                                              'sha256': 'ef149736ee41474bd8ff79deb763f06946a58d968647c8cdbe8f6d70ba71ca25',
                                                              'size': 39459,
                                                              'role': 'publisher-pom-artifact-source-binding'},
                                                             {'path': 'ui/flutter/assets/legal/OKHTTP_LICENSE.txt',
                                                              'sha256': 'cfc7749b96f63bd31c3c42b5c471bf756814053e847c10f3eb003417bc523d30',
                                                              'size': 11358,
                                                              'role': 'standard-license-text'})},
 'maven-pom-androidx.annotation:annotation-experimental:1.4.1': {'expression': 'Apache-2.0',
                                                                 'evidence': ({'path': 'THIRD_PARTY_NOTICES.md',
                                                                               'sha256': '47cc0bf79826b939bde780dea58470675984bdfa73bcd08cfbafdcfff16e1378',
                                                                               'size': 52559,
                                                                               'role': 'declaration',
                                                                               'lines': [363, 369]},
                                                                              {'path': 'ui/flutter/assets/legal/MAVEN_androidx.annotation_annotation-experimental_1.4.1.pom',
                                                                               'sha256': 'fe57b228417f4d7c677903dc61fb4a7cf993d603499de26d8d8113e477cc4f1b',
                                                                               'size': 2031,
                                                                               'role': 'publisher-pom-declaration'},
                                                                              {'path': 'ui/flutter/assets/legal/MAVEN_DIRECT_PUBLISHER_DECLARATIONS.json',
                                                                               'sha256': 'ef149736ee41474bd8ff79deb763f06946a58d968647c8cdbe8f6d70ba71ca25',
                                                                               'size': 39459,
                                                                               'role': 'publisher-pom-artifact-source-binding'},
                                                                              {'path': 'ui/flutter/assets/legal/OKHTTP_LICENSE.txt',
                                                                               'sha256': 'cfc7749b96f63bd31c3c42b5c471bf756814053e847c10f3eb003417bc523d30',
                                                                               'size': 11358,
                                                                               'role': 'standard-license-text'})},
 'maven-pom-androidx.arch.core:core-common:2.2.0': {'expression': 'Apache-2.0',
                                                    'evidence': ({'path': 'THIRD_PARTY_NOTICES.md',
                                                                  'sha256': '47cc0bf79826b939bde780dea58470675984bdfa73bcd08cfbafdcfff16e1378',
                                                                  'size': 52559,
                                                                  'role': 'declaration',
                                                                  'lines': [371, 377]},
                                                                 {'path': 'ui/flutter/assets/legal/MAVEN_androidx.arch.core_core-common_2.2.0.pom',
                                                                  'sha256': '1e17d4af8d6425be2a69f8af4d654a87e0456259a9eef1542869bcb023547e28',
                                                                  'size': 1704,
                                                                  'role': 'publisher-pom-declaration'},
                                                                 {'path': 'ui/flutter/assets/legal/MAVEN_DIRECT_PUBLISHER_DECLARATIONS.json',
                                                                  'sha256': 'ef149736ee41474bd8ff79deb763f06946a58d968647c8cdbe8f6d70ba71ca25',
                                                                  'size': 39459,
                                                                  'role': 'publisher-pom-artifact-source-binding'},
                                                                 {'path': 'ui/flutter/assets/legal/OKHTTP_LICENSE.txt',
                                                                  'sha256': 'cfc7749b96f63bd31c3c42b5c471bf756814053e847c10f3eb003417bc523d30',
                                                                  'size': 11358,
                                                                  'role': 'standard-license-text'})},
 'maven-pom-androidx.arch.core:core-runtime:2.2.0': {'expression': 'Apache-2.0',
                                                     'evidence': ({'path': 'THIRD_PARTY_NOTICES.md',
                                                                   'sha256': '47cc0bf79826b939bde780dea58470675984bdfa73bcd08cfbafdcfff16e1378',
                                                                   'size': 52559,
                                                                   'role': 'declaration',
                                                                   'lines': [379, 385]},
                                                                  {'path': 'ui/flutter/assets/legal/MAVEN_androidx.arch.core_core-runtime_2.2.0.pom',
                                                                   'sha256': '0f953706598140d9d8735cdd5aeb1fa35933f4e2f31c0bf3eb81a053a4c8c1a5',
                                                                   'size': 1920,
                                                                   'role': 'publisher-pom-declaration'},
                                                                  {'path': 'ui/flutter/assets/legal/MAVEN_DIRECT_PUBLISHER_DECLARATIONS.json',
                                                                   'sha256': 'ef149736ee41474bd8ff79deb763f06946a58d968647c8cdbe8f6d70ba71ca25',
                                                                   'size': 39459,
                                                                   'role': 'publisher-pom-artifact-source-binding'},
                                                                  {'path': 'ui/flutter/assets/legal/OKHTTP_LICENSE.txt',
                                                                   'sha256': 'cfc7749b96f63bd31c3c42b5c471bf756814053e847c10f3eb003417bc523d30',
                                                                   'size': 11358,
                                                                   'role': 'standard-license-text'})},
 'maven-pom-androidx.collection:collection-jvm:1.4.2': {'expression': 'Apache-2.0',
                                                        'evidence': ({'path': 'THIRD_PARTY_NOTICES.md',
                                                                      'sha256': '47cc0bf79826b939bde780dea58470675984bdfa73bcd08cfbafdcfff16e1378',
                                                                      'size': 52559,
                                                                      'role': 'declaration',
                                                                      'lines': [387, 393]},
                                                                     {'path': 'ui/flutter/assets/legal/MAVEN_androidx.collection_collection-jvm_1.4.2.pom',
                                                                      'sha256': 'adbb379e2b160f08e63e341ad04bbcc7033f6d868ec51ac11e4334642a4e39ef',
                                                                      'size': 2414,
                                                                      'role': 'publisher-pom-declaration'},
                                                                     {'path': 'ui/flutter/assets/legal/MAVEN_DIRECT_PUBLISHER_DECLARATIONS.json',
                                                                      'sha256': 'ef149736ee41474bd8ff79deb763f06946a58d968647c8cdbe8f6d70ba71ca25',
                                                                      'size': 39459,
                                                                      'role': 'publisher-pom-artifact-source-binding'},
                                                                     {'path': 'ui/flutter/assets/legal/OKHTTP_LICENSE.txt',
                                                                      'sha256': 'cfc7749b96f63bd31c3c42b5c471bf756814053e847c10f3eb003417bc523d30',
                                                                      'size': 11358,
                                                                      'role': 'standard-license-text'})},
 'maven-pom-androidx.concurrent:concurrent-futures-ktx:1.1.0': {'expression': 'Apache-2.0',
                                                                'evidence': ({'path': 'THIRD_PARTY_NOTICES.md',
                                                                              'sha256': '47cc0bf79826b939bde780dea58470675984bdfa73bcd08cfbafdcfff16e1378',
                                                                              'size': 52559,
                                                                              'role': 'declaration',
                                                                              'lines': [395, 401]},
                                                                             {'path': 'ui/flutter/assets/legal/MAVEN_androidx.concurrent_concurrent-futures-ktx_1.1.0.pom',
                                                                              'sha256': 'c903f8f51e3f4ea5e7e1f0a6fe3be873c357221227d103d08d7fd042f4b7570c',
                                                                              'size': 2143,
                                                                              'role': 'publisher-pom-declaration'},
                                                                             {'path': 'ui/flutter/assets/legal/MAVEN_DIRECT_PUBLISHER_DECLARATIONS.json',
                                                                              'sha256': 'ef149736ee41474bd8ff79deb763f06946a58d968647c8cdbe8f6d70ba71ca25',
                                                                              'size': 39459,
                                                                              'role': 'publisher-pom-artifact-source-binding'},
                                                                             {'path': 'ui/flutter/assets/legal/OKHTTP_LICENSE.txt',
                                                                              'sha256': 'cfc7749b96f63bd31c3c42b5c471bf756814053e847c10f3eb003417bc523d30',
                                                                              'size': 11358,
                                                                              'role': 'standard-license-text'})},
 'maven-pom-androidx.concurrent:concurrent-futures:1.1.0': {'expression': 'Apache-2.0',
                                                            'evidence': ({'path': 'THIRD_PARTY_NOTICES.md',
                                                                          'sha256': '47cc0bf79826b939bde780dea58470675984bdfa73bcd08cfbafdcfff16e1378',
                                                                          'size': 52559,
                                                                          'role': 'declaration',
                                                                          'lines': [403, 409]},
                                                                         {'path': 'ui/flutter/assets/legal/MAVEN_androidx.concurrent_concurrent-futures_1.1.0.pom',
                                                                          'sha256': '748a34eb5d13d19d187adecaea82667fded5f1b0b98a655e13ed2e4a8b3d8ae6',
                                                                          'size': 1888,
                                                                          'role': 'publisher-pom-declaration'},
                                                                         {'path': 'ui/flutter/assets/legal/MAVEN_DIRECT_PUBLISHER_DECLARATIONS.json',
                                                                          'sha256': 'ef149736ee41474bd8ff79deb763f06946a58d968647c8cdbe8f6d70ba71ca25',
                                                                          'size': 39459,
                                                                          'role': 'publisher-pom-artifact-source-binding'},
                                                                         {'path': 'ui/flutter/assets/legal/OKHTTP_LICENSE.txt',
                                                                          'sha256': 'cfc7749b96f63bd31c3c42b5c471bf756814053e847c10f3eb003417bc523d30',
                                                                          'size': 11358,
                                                                          'role': 'standard-license-text'})},
 'maven-pom-androidx.core:core-ktx:1.13.1': {'expression': 'Apache-2.0',
                                             'evidence': ({'path': 'THIRD_PARTY_NOTICES.md',
                                                           'sha256': '47cc0bf79826b939bde780dea58470675984bdfa73bcd08cfbafdcfff16e1378',
                                                           'size': 52559,
                                                           'role': 'declaration',
                                                           'lines': [411, 417]},
                                                          {'path': 'ui/flutter/assets/legal/MAVEN_androidx.core_core-ktx_1.13.1.pom',
                                                           'sha256': '31cc345b8c6cdd2046dcf67872df8a8cb4f44ea0cade4df80002caa7e3b71809',
                                                           'size': 2450,
                                                           'role': 'publisher-pom-declaration'},
                                                          {'path': 'ui/flutter/assets/legal/MAVEN_DIRECT_PUBLISHER_DECLARATIONS.json',
                                                           'sha256': 'ef149736ee41474bd8ff79deb763f06946a58d968647c8cdbe8f6d70ba71ca25',
                                                           'size': 39459,
                                                           'role': 'publisher-pom-artifact-source-binding'},
                                                          {'path': 'ui/flutter/assets/legal/OKHTTP_LICENSE.txt',
                                                           'sha256': 'cfc7749b96f63bd31c3c42b5c471bf756814053e847c10f3eb003417bc523d30',
                                                           'size': 11358,
                                                           'role': 'standard-license-text'})},
 'maven-pom-androidx.core:core:1.13.1': {'expression': 'Apache-2.0',
                                         'evidence': ({'path': 'THIRD_PARTY_NOTICES.md',
                                                       'sha256': '47cc0bf79826b939bde780dea58470675984bdfa73bcd08cfbafdcfff16e1378',
                                                       'size': 52559,
                                                       'role': 'declaration',
                                                       'lines': [419, 426]},
                                                      {'path': 'ui/flutter/assets/legal/MAVEN_androidx.core_core_1.13.1.pom',
                                                       'sha256': '527abfa5a8d6af748b37e1c0162d1633a2d5ea4387b0205a8b436b6214ba1cf6',
                                                       'size': 3654,
                                                       'role': 'publisher-pom-declaration'},
                                                      {'path': 'ui/flutter/assets/legal/MAVEN_DIRECT_PUBLISHER_DECLARATIONS.json',
                                                       'sha256': 'ef149736ee41474bd8ff79deb763f06946a58d968647c8cdbe8f6d70ba71ca25',
                                                       'size': 39459,
                                                       'role': 'publisher-pom-artifact-source-binding'},
                                                      {'path': 'ui/flutter/assets/legal/OKHTTP_LICENSE.txt',
                                                       'sha256': 'cfc7749b96f63bd31c3c42b5c471bf756814053e847c10f3eb003417bc523d30',
                                                       'size': 11358,
                                                       'role': 'standard-license-text'})},
 'maven-pom-androidx.customview:customview:1.0.0': {'expression': 'Apache-2.0',
                                                    'evidence': ({'path': 'THIRD_PARTY_NOTICES.md',
                                                                  'sha256': '47cc0bf79826b939bde780dea58470675984bdfa73bcd08cfbafdcfff16e1378',
                                                                  'size': 52559,
                                                                  'role': 'declaration',
                                                                  'lines': [428, 434]},
                                                                 {'path': 'ui/flutter/assets/legal/MAVEN_androidx.customview_customview_1.0.0.pom',
                                                                  'sha256': 'ce9e47b87184f5bd5e139e9becd5b26476d42d78c31bf2fdedc37acb41b9ad49',
                                                                  'size': 1795,
                                                                  'role': 'publisher-pom-declaration'},
                                                                 {'path': 'ui/flutter/assets/legal/MAVEN_DIRECT_PUBLISHER_DECLARATIONS.json',
                                                                  'sha256': 'ef149736ee41474bd8ff79deb763f06946a58d968647c8cdbe8f6d70ba71ca25',
                                                                  'size': 39459,
                                                                  'role': 'publisher-pom-artifact-source-binding'},
                                                                 {'path': 'ui/flutter/assets/legal/OKHTTP_LICENSE.txt',
                                                                  'sha256': 'cfc7749b96f63bd31c3c42b5c471bf756814053e847c10f3eb003417bc523d30',
                                                                  'size': 11358,
                                                                  'role': 'standard-license-text'})},
 'maven-pom-androidx.fragment:fragment:1.7.1': {'expression': 'Apache-2.0',
                                                'evidence': ({'path': 'THIRD_PARTY_NOTICES.md',
                                                              'sha256': '47cc0bf79826b939bde780dea58470675984bdfa73bcd08cfbafdcfff16e1378',
                                                              'size': 52559,
                                                              'role': 'declaration',
                                                              'lines': [436, 442]},
                                                             {'path': 'ui/flutter/assets/legal/MAVEN_androidx.fragment_fragment_1.7.1.pom',
                                                              'sha256': '18bbbd3a53f8c1f026be496a847d9607ae06da9cb0f85f47f702fd27e2bd3906',
                                                              'size': 5439,
                                                              'role': 'publisher-pom-declaration'},
                                                             {'path': 'ui/flutter/assets/legal/MAVEN_DIRECT_PUBLISHER_DECLARATIONS.json',
                                                              'sha256': 'ef149736ee41474bd8ff79deb763f06946a58d968647c8cdbe8f6d70ba71ca25',
                                                              'size': 39459,
                                                              'role': 'publisher-pom-artifact-source-binding'},
                                                             {'path': 'ui/flutter/assets/legal/OKHTTP_LICENSE.txt',
                                                              'sha256': 'cfc7749b96f63bd31c3c42b5c471bf756814053e847c10f3eb003417bc523d30',
                                                              'size': 11358,
                                                              'role': 'standard-license-text'})},
 'maven-pom-androidx.interpolator:interpolator:1.0.0': {'expression': 'Apache-2.0',
                                                        'evidence': ({'path': 'THIRD_PARTY_NOTICES.md',
                                                                      'sha256': '47cc0bf79826b939bde780dea58470675984bdfa73bcd08cfbafdcfff16e1378',
                                                                      'size': 52559,
                                                                      'role': 'declaration',
                                                                      'lines': [444, 450]},
                                                                     {'path': 'ui/flutter/assets/legal/MAVEN_androidx.interpolator_interpolator_1.0.0.pom',
                                                                      'sha256': '0ddc07cc39699f48ecd9ec894b5830c0f09e22e82959294edf37217224c88b7b',
                                                                      'size': 1608,
                                                                      'role': 'publisher-pom-declaration'},
                                                                     {'path': 'ui/flutter/assets/legal/MAVEN_DIRECT_PUBLISHER_DECLARATIONS.json',
                                                                      'sha256': 'ef149736ee41474bd8ff79deb763f06946a58d968647c8cdbe8f6d70ba71ca25',
                                                                      'size': 39459,
                                                                      'role': 'publisher-pom-artifact-source-binding'},
                                                                     {'path': 'ui/flutter/assets/legal/OKHTTP_LICENSE.txt',
                                                                      'sha256': 'cfc7749b96f63bd31c3c42b5c471bf756814053e847c10f3eb003417bc523d30',
                                                                      'size': 11358,
                                                                      'role': 'standard-license-text'})},
 'maven-pom-androidx.lifecycle:lifecycle-common-java8:2.7.0': {'expression': 'Apache-2.0',
                                                               'evidence': ({'path': 'THIRD_PARTY_NOTICES.md',
                                                                             'sha256': '47cc0bf79826b939bde780dea58470675984bdfa73bcd08cfbafdcfff16e1378',
                                                                             'size': 52559,
                                                                             'role': 'declaration',
                                                                             'lines': [452, 458]},
                                                                            {'path': 'ui/flutter/assets/legal/MAVEN_androidx.lifecycle_lifecycle-common-java8_2.7.0.pom',
                                                                             'sha256': 'c29de269fca03230d0fb5ebf9c9560950b9f9bcd540ed7fcf85c08beca1afddb',
                                                                             'size': 5246,
                                                                             'role': 'publisher-pom-declaration'},
                                                                            {'path': 'ui/flutter/assets/legal/MAVEN_DIRECT_PUBLISHER_DECLARATIONS.json',
                                                                             'sha256': 'ef149736ee41474bd8ff79deb763f06946a58d968647c8cdbe8f6d70ba71ca25',
                                                                             'size': 39459,
                                                                             'role': 'publisher-pom-artifact-source-binding'},
                                                                            {'path': 'ui/flutter/assets/legal/OKHTTP_LICENSE.txt',
                                                                             'sha256': 'cfc7749b96f63bd31c3c42b5c471bf756814053e847c10f3eb003417bc523d30',
                                                                             'size': 11358,
                                                                             'role': 'standard-license-text'})},
 'maven-pom-androidx.lifecycle:lifecycle-common:2.7.0': {'expression': 'Apache-2.0',
                                                         'evidence': ({'path': 'THIRD_PARTY_NOTICES.md',
                                                                       'sha256': '47cc0bf79826b939bde780dea58470675984bdfa73bcd08cfbafdcfff16e1378',
                                                                       'size': 52559,
                                                                       'role': 'declaration',
                                                                       'lines': [460, 466]},
                                                                      {'path': 'ui/flutter/assets/legal/MAVEN_androidx.lifecycle_lifecycle-common_2.7.0.pom',
                                                                       'sha256': '8a7c2448917f84fa6793dfe8563b49c96562d6e86eed19c642ef300d5cd16bc0',
                                                                       'size': 5939,
                                                                       'role': 'publisher-pom-declaration'},
                                                                      {'path': 'ui/flutter/assets/legal/MAVEN_DIRECT_PUBLISHER_DECLARATIONS.json',
                                                                       'sha256': 'ef149736ee41474bd8ff79deb763f06946a58d968647c8cdbe8f6d70ba71ca25',
                                                                       'size': 39459,
                                                                       'role': 'publisher-pom-artifact-source-binding'},
                                                                      {'path': 'ui/flutter/assets/legal/OKHTTP_LICENSE.txt',
                                                                       'sha256': 'cfc7749b96f63bd31c3c42b5c471bf756814053e847c10f3eb003417bc523d30',
                                                                       'size': 11358,
                                                                       'role': 'standard-license-text'})},
 'maven-pom-androidx.lifecycle:lifecycle-livedata-core-ktx:2.7.0': {'expression': 'Apache-2.0',
                                                                    'evidence': ({'path': 'THIRD_PARTY_NOTICES.md',
                                                                                  'sha256': '47cc0bf79826b939bde780dea58470675984bdfa73bcd08cfbafdcfff16e1378',
                                                                                  'size': 52559,
                                                                                  'role': 'declaration',
                                                                                  'lines': [468, 474]},
                                                                                 {'path': 'ui/flutter/assets/legal/MAVEN_androidx.lifecycle_lifecycle-livedata-core-ktx_2.7.0.pom',
                                                                                  'sha256': '67502b56b0695b2c2a1c8ff2b93ebd23b6c3d0c214f1ea3b96211eca98960fc4',
                                                                                  'size': 5316,
                                                                                  'role': 'publisher-pom-declaration'},
                                                                                 {'path': 'ui/flutter/assets/legal/MAVEN_DIRECT_PUBLISHER_DECLARATIONS.json',
                                                                                  'sha256': 'ef149736ee41474bd8ff79deb763f06946a58d968647c8cdbe8f6d70ba71ca25',
                                                                                  'size': 39459,
                                                                                  'role': 'publisher-pom-artifact-source-binding'},
                                                                                 {'path': 'ui/flutter/assets/legal/OKHTTP_LICENSE.txt',
                                                                                  'sha256': 'cfc7749b96f63bd31c3c42b5c471bf756814053e847c10f3eb003417bc523d30',
                                                                                  'size': 11358,
                                                                                  'role': 'standard-license-text'})},
 'maven-pom-androidx.lifecycle:lifecycle-livedata-core:2.7.0': {'expression': 'Apache-2.0',
                                                                'evidence': ({'path': 'THIRD_PARTY_NOTICES.md',
                                                                              'sha256': '47cc0bf79826b939bde780dea58470675984bdfa73bcd08cfbafdcfff16e1378',
                                                                              'size': 52559,
                                                                              'role': 'declaration',
                                                                              'lines': [476, 482]},
                                                                             {'path': 'ui/flutter/assets/legal/MAVEN_androidx.lifecycle_lifecycle-livedata-core_2.7.0.pom',
                                                                              'sha256': 'd8e8a0ccedc798db560c637df432159cb05ec3ad18f9b8f6648f59bd4580acd6',
                                                                              'size': 5651,
                                                                              'role': 'publisher-pom-declaration'},
                                                                             {'path': 'ui/flutter/assets/legal/MAVEN_DIRECT_PUBLISHER_DECLARATIONS.json',
                                                                              'sha256': 'ef149736ee41474bd8ff79deb763f06946a58d968647c8cdbe8f6d70ba71ca25',
                                                                              'size': 39459,
                                                                              'role': 'publisher-pom-artifact-source-binding'},
                                                                             {'path': 'ui/flutter/assets/legal/OKHTTP_LICENSE.txt',
                                                                              'sha256': 'cfc7749b96f63bd31c3c42b5c471bf756814053e847c10f3eb003417bc523d30',
                                                                              'size': 11358,
                                                                              'role': 'standard-license-text'})},
 'maven-pom-androidx.lifecycle:lifecycle-livedata:2.7.0': {'expression': 'Apache-2.0',
                                                           'evidence': ({'path': 'THIRD_PARTY_NOTICES.md',
                                                                         'sha256': '47cc0bf79826b939bde780dea58470675984bdfa73bcd08cfbafdcfff16e1378',
                                                                         'size': 52559,
                                                                         'role': 'declaration',
                                                                         'lines': [484, 491]},
                                                                        {'path': 'ui/flutter/assets/legal/MAVEN_androidx.lifecycle_lifecycle-livedata_2.7.0.pom',
                                                                         'sha256': '69885fd126b6866da760421636cb31cbf0fc5195f9962f45b9775c2d18496fc8',
                                                                         'size': 6091,
                                                                         'role': 'publisher-pom-declaration'},
                                                                        {'path': 'ui/flutter/assets/legal/MAVEN_DIRECT_PUBLISHER_DECLARATIONS.json',
                                                                         'sha256': 'ef149736ee41474bd8ff79deb763f06946a58d968647c8cdbe8f6d70ba71ca25',
                                                                         'size': 39459,
                                                                         'role': 'publisher-pom-artifact-source-binding'},
                                                                        {'path': 'ui/flutter/assets/legal/OKHTTP_LICENSE.txt',
                                                                         'sha256': 'cfc7749b96f63bd31c3c42b5c471bf756814053e847c10f3eb003417bc523d30',
                                                                         'size': 11358,
                                                                         'role': 'standard-license-text'})},
 'maven-pom-androidx.lifecycle:lifecycle-process:2.7.0': {'expression': 'Apache-2.0',
                                                          'evidence': ({'path': 'THIRD_PARTY_NOTICES.md',
                                                                        'sha256': '47cc0bf79826b939bde780dea58470675984bdfa73bcd08cfbafdcfff16e1378',
                                                                        'size': 52559,
                                                                        'role': 'declaration',
                                                                        'lines': [493, 499]},
                                                                       {'path': 'ui/flutter/assets/legal/MAVEN_androidx.lifecycle_lifecycle-process_2.7.0.pom',
                                                                        'sha256': '7b07a80cb709396b69b071ea1a9177846ed699b4b44bebb1f9bad8bbbf21a23d',
                                                                        'size': 5664,
                                                                        'role': 'publisher-pom-declaration'},
                                                                       {'path': 'ui/flutter/assets/legal/MAVEN_DIRECT_PUBLISHER_DECLARATIONS.json',
                                                                        'sha256': 'ef149736ee41474bd8ff79deb763f06946a58d968647c8cdbe8f6d70ba71ca25',
                                                                        'size': 39459,
                                                                        'role': 'publisher-pom-artifact-source-binding'},
                                                                       {'path': 'ui/flutter/assets/legal/OKHTTP_LICENSE.txt',
                                                                        'sha256': 'cfc7749b96f63bd31c3c42b5c471bf756814053e847c10f3eb003417bc523d30',
                                                                        'size': 11358,
                                                                        'role': 'standard-license-text'})},
 'maven-pom-androidx.lifecycle:lifecycle-runtime:2.7.0': {'expression': 'Apache-2.0',
                                                          'evidence': ({'path': 'THIRD_PARTY_NOTICES.md',
                                                                        'sha256': '47cc0bf79826b939bde780dea58470675984bdfa73bcd08cfbafdcfff16e1378',
                                                                        'size': 52559,
                                                                        'role': 'declaration',
                                                                        'lines': [501, 507]},
                                                                       {'path': 'ui/flutter/assets/legal/MAVEN_androidx.lifecycle_lifecycle-runtime_2.7.0.pom',
                                                                        'sha256': 'fec5849eef5069ae19f0c6270d76421485f461f1025c90277b05ddd713c7e365',
                                                                        'size': 6038,
                                                                        'role': 'publisher-pom-declaration'},
                                                                       {'path': 'ui/flutter/assets/legal/MAVEN_DIRECT_PUBLISHER_DECLARATIONS.json',
                                                                        'sha256': 'ef149736ee41474bd8ff79deb763f06946a58d968647c8cdbe8f6d70ba71ca25',
                                                                        'size': 39459,
                                                                        'role': 'publisher-pom-artifact-source-binding'},
                                                                       {'path': 'ui/flutter/assets/legal/OKHTTP_LICENSE.txt',
                                                                        'sha256': 'cfc7749b96f63bd31c3c42b5c471bf756814053e847c10f3eb003417bc523d30',
                                                                        'size': 11358,
                                                                        'role': 'standard-license-text'})},
 'maven-pom-androidx.lifecycle:lifecycle-service:2.7.0': {'expression': 'Apache-2.0',
                                                          'evidence': ({'path': 'THIRD_PARTY_NOTICES.md',
                                                                        'sha256': '47cc0bf79826b939bde780dea58470675984bdfa73bcd08cfbafdcfff16e1378',
                                                                        'size': 52559,
                                                                        'role': 'declaration',
                                                                        'lines': [509, 515]},
                                                                       {'path': 'ui/flutter/assets/legal/MAVEN_androidx.lifecycle_lifecycle-service_2.7.0.pom',
                                                                        'sha256': '0d4b166e5e33ce701ba163347d15538d4306d06d94f437767fb605a8c647df4a',
                                                                        'size': 5275,
                                                                        'role': 'publisher-pom-declaration'},
                                                                       {'path': 'ui/flutter/assets/legal/MAVEN_DIRECT_PUBLISHER_DECLARATIONS.json',
                                                                        'sha256': 'ef149736ee41474bd8ff79deb763f06946a58d968647c8cdbe8f6d70ba71ca25',
                                                                        'size': 39459,
                                                                        'role': 'publisher-pom-artifact-source-binding'},
                                                                       {'path': 'ui/flutter/assets/legal/OKHTTP_LICENSE.txt',
                                                                        'sha256': 'cfc7749b96f63bd31c3c42b5c471bf756814053e847c10f3eb003417bc523d30',
                                                                        'size': 11358,
                                                                        'role': 'standard-license-text'})},
 'maven-pom-androidx.lifecycle:lifecycle-viewmodel-savedstate:2.7.0': {'expression': 'Apache-2.0',
                                                                       'evidence': ({'path': 'THIRD_PARTY_NOTICES.md',
                                                                                     'sha256': '47cc0bf79826b939bde780dea58470675984bdfa73bcd08cfbafdcfff16e1378',
                                                                                     'size': 52559,
                                                                                     'role': 'declaration',
                                                                                     'lines': [517, 523]},
                                                                                    {'path': 'ui/flutter/assets/legal/MAVEN_androidx.lifecycle_lifecycle-viewmodel-savedstate_2.7.0.pom',
                                                                                     'sha256': 'df0107a734b53080a2847bfabbf8e127958b765f6d5a0d5e028281af3964623f',
                                                                                     'size': 6300,
                                                                                     'role': 'publisher-pom-declaration'},
                                                                                    {'path': 'ui/flutter/assets/legal/MAVEN_DIRECT_PUBLISHER_DECLARATIONS.json',
                                                                                     'sha256': 'ef149736ee41474bd8ff79deb763f06946a58d968647c8cdbe8f6d70ba71ca25',
                                                                                     'size': 39459,
                                                                                     'role': 'publisher-pom-artifact-source-binding'},
                                                                                    {'path': 'ui/flutter/assets/legal/OKHTTP_LICENSE.txt',
                                                                                     'sha256': 'cfc7749b96f63bd31c3c42b5c471bf756814053e847c10f3eb003417bc523d30',
                                                                                     'size': 11358,
                                                                                     'role': 'standard-license-text'})},
 'maven-pom-androidx.lifecycle:lifecycle-viewmodel:2.7.0': {'expression': 'Apache-2.0',
                                                            'evidence': ({'path': 'THIRD_PARTY_NOTICES.md',
                                                                          'sha256': '47cc0bf79826b939bde780dea58470675984bdfa73bcd08cfbafdcfff16e1378',
                                                                          'size': 52559,
                                                                          'role': 'declaration',
                                                                          'lines': [525, 532]},
                                                                         {'path': 'ui/flutter/assets/legal/MAVEN_androidx.lifecycle_lifecycle-viewmodel_2.7.0.pom',
                                                                          'sha256': '700f289173adcd0c6144da0c692c4e40b0a83af5a1392c544da982f4aabbd48e',
                                                                          'size': 5248,
                                                                          'role': 'publisher-pom-declaration'},
                                                                         {'path': 'ui/flutter/assets/legal/MAVEN_DIRECT_PUBLISHER_DECLARATIONS.json',
                                                                          'sha256': 'ef149736ee41474bd8ff79deb763f06946a58d968647c8cdbe8f6d70ba71ca25',
                                                                          'size': 39459,
                                                                          'role': 'publisher-pom-artifact-source-binding'},
                                                                         {'path': 'ui/flutter/assets/legal/OKHTTP_LICENSE.txt',
                                                                          'sha256': 'cfc7749b96f63bd31c3c42b5c471bf756814053e847c10f3eb003417bc523d30',
                                                                          'size': 11358,
                                                                          'role': 'standard-license-text'})},
 'maven-pom-androidx.loader:loader:1.0.0': {'expression': 'Apache-2.0',
                                            'evidence': ({'path': 'THIRD_PARTY_NOTICES.md',
                                                          'sha256': '47cc0bf79826b939bde780dea58470675984bdfa73bcd08cfbafdcfff16e1378',
                                                          'size': 52559,
                                                          'role': 'declaration',
                                                          'lines': [534, 540]},
                                                         {'path': 'ui/flutter/assets/legal/MAVEN_androidx.loader_loader_1.0.0.pom',
                                                          'sha256': 'c978d550808b47434aa49a63164110a50b55b0bcc6160a93a2e37d5110df8c5e',
                                                          'size': 2207,
                                                          'role': 'publisher-pom-declaration'},
                                                         {'path': 'ui/flutter/assets/legal/MAVEN_DIRECT_PUBLISHER_DECLARATIONS.json',
                                                          'sha256': 'ef149736ee41474bd8ff79deb763f06946a58d968647c8cdbe8f6d70ba71ca25',
                                                          'size': 39459,
                                                          'role': 'publisher-pom-artifact-source-binding'},
                                                         {'path': 'ui/flutter/assets/legal/OKHTTP_LICENSE.txt',
                                                          'sha256': 'cfc7749b96f63bd31c3c42b5c471bf756814053e847c10f3eb003417bc523d30',
                                                          'size': 11358,
                                                          'role': 'standard-license-text'})},
 'maven-pom-androidx.profileinstaller:profileinstaller:1.3.1': {'expression': 'Apache-2.0',
                                                                'evidence': ({'path': 'THIRD_PARTY_NOTICES.md',
                                                                              'sha256': '47cc0bf79826b939bde780dea58470675984bdfa73bcd08cfbafdcfff16e1378',
                                                                              'size': 52559,
                                                                              'role': 'declaration',
                                                                              'lines': [542, 548]},
                                                                             {'path': 'ui/flutter/assets/legal/MAVEN_androidx.profileinstaller_profileinstaller_1.3.1.pom',
                                                                              'sha256': '08263eb70a814a7cb26d11d3a83825f84c29f3e4b59f9134724e0e02e2bbd768',
                                                                              'size': 2418,
                                                                              'role': 'publisher-pom-declaration'},
                                                                             {'path': 'ui/flutter/assets/legal/MAVEN_DIRECT_PUBLISHER_DECLARATIONS.json',
                                                                              'sha256': 'ef149736ee41474bd8ff79deb763f06946a58d968647c8cdbe8f6d70ba71ca25',
                                                                              'size': 39459,
                                                                              'role': 'publisher-pom-artifact-source-binding'},
                                                                             {'path': 'ui/flutter/assets/legal/OKHTTP_LICENSE.txt',
                                                                              'sha256': 'cfc7749b96f63bd31c3c42b5c471bf756814053e847c10f3eb003417bc523d30',
                                                                              'size': 11358,
                                                                              'role': 'standard-license-text'})},
 'maven-pom-androidx.savedstate:savedstate:1.2.1': {'expression': 'Apache-2.0',
                                                    'evidence': ({'path': 'THIRD_PARTY_NOTICES.md',
                                                                  'sha256': '47cc0bf79826b939bde780dea58470675984bdfa73bcd08cfbafdcfff16e1378',
                                                                  'size': 52559,
                                                                  'role': 'declaration',
                                                                  'lines': [550, 556]},
                                                                 {'path': 'ui/flutter/assets/legal/MAVEN_androidx.savedstate_savedstate_1.2.1.pom',
                                                                  'sha256': '0d33bc285df1e12f22780f1624a6f0b38ea2a6181b0955ec6641caf620c50cbf',
                                                                  'size': 2549,
                                                                  'role': 'publisher-pom-declaration'},
                                                                 {'path': 'ui/flutter/assets/legal/MAVEN_DIRECT_PUBLISHER_DECLARATIONS.json',
                                                                  'sha256': 'ef149736ee41474bd8ff79deb763f06946a58d968647c8cdbe8f6d70ba71ca25',
                                                                  'size': 39459,
                                                                  'role': 'publisher-pom-artifact-source-binding'},
                                                                 {'path': 'ui/flutter/assets/legal/OKHTTP_LICENSE.txt',
                                                                  'sha256': 'cfc7749b96f63bd31c3c42b5c471bf756814053e847c10f3eb003417bc523d30',
                                                                  'size': 11358,
                                                                  'role': 'standard-license-text'})},
 'maven-pom-androidx.startup:startup-runtime:1.1.1': {'expression': 'Apache-2.0',
                                                      'evidence': ({'path': 'THIRD_PARTY_NOTICES.md',
                                                                    'sha256': '47cc0bf79826b939bde780dea58470675984bdfa73bcd08cfbafdcfff16e1378',
                                                                    'size': 52559,
                                                                    'role': 'declaration',
                                                                    'lines': [558, 564]},
                                                                   {'path': 'ui/flutter/assets/legal/MAVEN_androidx.startup_startup-runtime_1.1.1.pom',
                                                                    'sha256': 'f4114b5c6859bb1bc3caf281cb6d6f25998fa7f7292c64ceaea74a93210e746b',
                                                                    'size': 1949,
                                                                    'role': 'publisher-pom-declaration'},
                                                                   {'path': 'ui/flutter/assets/legal/MAVEN_DIRECT_PUBLISHER_DECLARATIONS.json',
                                                                    'sha256': 'ef149736ee41474bd8ff79deb763f06946a58d968647c8cdbe8f6d70ba71ca25',
                                                                    'size': 39459,
                                                                    'role': 'publisher-pom-artifact-source-binding'},
                                                                   {'path': 'ui/flutter/assets/legal/OKHTTP_LICENSE.txt',
                                                                    'sha256': 'cfc7749b96f63bd31c3c42b5c471bf756814053e847c10f3eb003417bc523d30',
                                                                    'size': 11358,
                                                                    'role': 'standard-license-text'})},
 'maven-pom-androidx.tracing:tracing-ktx:1.2.0': {'expression': 'Apache-2.0',
                                                  'evidence': ({'path': 'THIRD_PARTY_NOTICES.md',
                                                                'sha256': '47cc0bf79826b939bde780dea58470675984bdfa73bcd08cfbafdcfff16e1378',
                                                                'size': 52559,
                                                                'role': 'declaration',
                                                                'lines': [566, 572]},
                                                               {'path': 'ui/flutter/assets/legal/MAVEN_androidx.tracing_tracing-ktx_1.2.0.pom',
                                                                'sha256': '8958b5a0153c1a82cb133703d3d11155898738280a354e92ca1817d7ca6f4cb7',
                                                                'size': 2200,
                                                                'role': 'publisher-pom-declaration'},
                                                               {'path': 'ui/flutter/assets/legal/MAVEN_DIRECT_PUBLISHER_DECLARATIONS.json',
                                                                'sha256': 'ef149736ee41474bd8ff79deb763f06946a58d968647c8cdbe8f6d70ba71ca25',
                                                                'size': 39459,
                                                                'role': 'publisher-pom-artifact-source-binding'},
                                                               {'path': 'ui/flutter/assets/legal/OKHTTP_LICENSE.txt',
                                                                'sha256': 'cfc7749b96f63bd31c3c42b5c471bf756814053e847c10f3eb003417bc523d30',
                                                                'size': 11358,
                                                                'role': 'standard-license-text'})},
 'maven-pom-androidx.tracing:tracing:1.2.0': {'expression': 'Apache-2.0',
                                              'evidence': ({'path': 'THIRD_PARTY_NOTICES.md',
                                                            'sha256': '47cc0bf79826b939bde780dea58470675984bdfa73bcd08cfbafdcfff16e1378',
                                                            'size': 52559,
                                                            'role': 'declaration',
                                                            'lines': [574, 580]},
                                                           {'path': 'ui/flutter/assets/legal/MAVEN_androidx.tracing_tracing_1.2.0.pom',
                                                            'sha256': 'f34bec4eb58871d31002901377108aaa1ebfe77fa6d882b8b86200b158e26ea1',
                                                            'size': 1968,
                                                            'role': 'publisher-pom-declaration'},
                                                           {'path': 'ui/flutter/assets/legal/MAVEN_DIRECT_PUBLISHER_DECLARATIONS.json',
                                                            'sha256': 'ef149736ee41474bd8ff79deb763f06946a58d968647c8cdbe8f6d70ba71ca25',
                                                            'size': 39459,
                                                            'role': 'publisher-pom-artifact-source-binding'},
                                                           {'path': 'ui/flutter/assets/legal/OKHTTP_LICENSE.txt',
                                                            'sha256': 'cfc7749b96f63bd31c3c42b5c471bf756814053e847c10f3eb003417bc523d30',
                                                            'size': 11358,
                                                            'role': 'standard-license-text'})},
 'maven-pom-androidx.versionedparcelable:versionedparcelable:1.1.1': {'expression': 'Apache-2.0',
                                                                      'evidence': ({'path': 'THIRD_PARTY_NOTICES.md',
                                                                                    'sha256': '47cc0bf79826b939bde780dea58470675984bdfa73bcd08cfbafdcfff16e1378',
                                                                                    'size': 52559,
                                                                                    'role': 'declaration',
                                                                                    'lines': [582, 588]},
                                                                                   {'path': 'ui/flutter/assets/legal/MAVEN_androidx.versionedparcelable_versionedparcelable_1.1.1.pom',
                                                                                    'sha256': '5f51e65873ca612de3838fa90d2ee95b8d040efd31b9c390a19bf94d615cdb2f',
                                                                                    'size': 1643,
                                                                                    'role': 'publisher-pom-declaration'},
                                                                                   {'path': 'ui/flutter/assets/legal/MAVEN_DIRECT_PUBLISHER_DECLARATIONS.json',
                                                                                    'sha256': 'ef149736ee41474bd8ff79deb763f06946a58d968647c8cdbe8f6d70ba71ca25',
                                                                                    'size': 39459,
                                                                                    'role': 'publisher-pom-artifact-source-binding'},
                                                                                   {'path': 'ui/flutter/assets/legal/OKHTTP_LICENSE.txt',
                                                                                    'sha256': 'cfc7749b96f63bd31c3c42b5c471bf756814053e847c10f3eb003417bc523d30',
                                                                                    'size': 11358,
                                                                                    'role': 'standard-license-text'})},
 'maven-pom-androidx.viewpager:viewpager:1.0.0': {'expression': 'Apache-2.0',
                                                  'evidence': ({'path': 'THIRD_PARTY_NOTICES.md',
                                                                'sha256': '47cc0bf79826b939bde780dea58470675984bdfa73bcd08cfbafdcfff16e1378',
                                                                'size': 52559,
                                                                'role': 'declaration',
                                                                'lines': [590, 596]},
                                                               {'path': 'ui/flutter/assets/legal/MAVEN_androidx.viewpager_viewpager_1.0.0.pom',
                                                                'sha256': '1f72f836339d03c6eb013f65075e76ca87075a577578eb4f95f74a3a5d253128',
                                                                'size': 1997,
                                                                'role': 'publisher-pom-declaration'},
                                                               {'path': 'ui/flutter/assets/legal/MAVEN_DIRECT_PUBLISHER_DECLARATIONS.json',
                                                                'sha256': 'ef149736ee41474bd8ff79deb763f06946a58d968647c8cdbe8f6d70ba71ca25',
                                                                'size': 39459,
                                                                'role': 'publisher-pom-artifact-source-binding'},
                                                               {'path': 'ui/flutter/assets/legal/OKHTTP_LICENSE.txt',
                                                                'sha256': 'cfc7749b96f63bd31c3c42b5c471bf756814053e847c10f3eb003417bc523d30',
                                                                'size': 11358,
                                                                'role': 'standard-license-text'})},
 'maven-pom-androidx.window.extensions.core:core:1.0.0': {'expression': 'Apache-2.0',
                                                          'evidence': ({'path': 'THIRD_PARTY_NOTICES.md',
                                                                        'sha256': '47cc0bf79826b939bde780dea58470675984bdfa73bcd08cfbafdcfff16e1378',
                                                                        'size': 52559,
                                                                        'role': 'declaration',
                                                                        'lines': [598, 604]},
                                                                       {'path': 'ui/flutter/assets/legal/MAVEN_androidx.window.extensions.core_core_1.0.0.pom',
                                                                        'sha256': 'ec7573c61c1f9f510f6e5bcad2683b4dcb401fee75426c0f57b41490836791c8',
                                                                        'size': 1997,
                                                                        'role': 'publisher-pom-declaration'},
                                                                       {'path': 'ui/flutter/assets/legal/MAVEN_DIRECT_PUBLISHER_DECLARATIONS.json',
                                                                        'sha256': 'ef149736ee41474bd8ff79deb763f06946a58d968647c8cdbe8f6d70ba71ca25',
                                                                        'size': 39459,
                                                                        'role': 'publisher-pom-artifact-source-binding'},
                                                                       {'path': 'ui/flutter/assets/legal/OKHTTP_LICENSE.txt',
                                                                        'sha256': 'cfc7749b96f63bd31c3c42b5c471bf756814053e847c10f3eb003417bc523d30',
                                                                        'size': 11358,
                                                                        'role': 'standard-license-text'})},
 'maven-pom-androidx.window:window-java:1.2.0': {'expression': 'Apache-2.0',
                                                 'evidence': ({'path': 'THIRD_PARTY_NOTICES.md',
                                                               'sha256': '47cc0bf79826b939bde780dea58470675984bdfa73bcd08cfbafdcfff16e1378',
                                                               'size': 52559,
                                                               'role': 'declaration',
                                                               'lines': [606, 612]},
                                                              {'path': 'ui/flutter/assets/legal/MAVEN_androidx.window_window-java_1.2.0.pom',
                                                               'sha256': '73570afdc9db596396a92beefe4de5d22afac7eab112c4ab30737bb7f884a1fd',
                                                               'size': 3305,
                                                               'role': 'publisher-pom-declaration'},
                                                              {'path': 'ui/flutter/assets/legal/MAVEN_DIRECT_PUBLISHER_DECLARATIONS.json',
                                                               'sha256': 'ef149736ee41474bd8ff79deb763f06946a58d968647c8cdbe8f6d70ba71ca25',
                                                               'size': 39459,
                                                               'role': 'publisher-pom-artifact-source-binding'},
                                                              {'path': 'ui/flutter/assets/legal/OKHTTP_LICENSE.txt',
                                                               'sha256': 'cfc7749b96f63bd31c3c42b5c471bf756814053e847c10f3eb003417bc523d30',
                                                               'size': 11358,
                                                               'role': 'standard-license-text'})},
 'maven-pom-androidx.window:window:1.2.0': {'expression': 'Apache-2.0',
                                            'evidence': ({'path': 'THIRD_PARTY_NOTICES.md',
                                                          'sha256': '47cc0bf79826b939bde780dea58470675984bdfa73bcd08cfbafdcfff16e1378',
                                                          'size': 52559,
                                                          'role': 'declaration',
                                                          'lines': [614, 620]},
                                                         {'path': 'ui/flutter/assets/legal/MAVEN_androidx.window_window_1.2.0.pom',
                                                          'sha256': '280c00e2495e1d5749b1c0ab59fc728a2964ccb33f5e11880857ee2efe4ec15b',
                                                          'size': 3753,
                                                          'role': 'publisher-pom-declaration'},
                                                         {'path': 'ui/flutter/assets/legal/MAVEN_DIRECT_PUBLISHER_DECLARATIONS.json',
                                                          'sha256': 'ef149736ee41474bd8ff79deb763f06946a58d968647c8cdbe8f6d70ba71ca25',
                                                          'size': 39459,
                                                          'role': 'publisher-pom-artifact-source-binding'},
                                                         {'path': 'ui/flutter/assets/legal/OKHTTP_LICENSE.txt',
                                                          'sha256': 'cfc7749b96f63bd31c3c42b5c471bf756814053e847c10f3eb003417bc523d30',
                                                          'size': 11358,
                                                          'role': 'standard-license-text'})},
 'maven-pom-com.getkeepsafe.relinker:relinker:1.4.5': {'expression': 'Apache-2.0',
                                                       'evidence': ({'path': 'THIRD_PARTY_NOTICES.md',
                                                                     'sha256': '47cc0bf79826b939bde780dea58470675984bdfa73bcd08cfbafdcfff16e1378',
                                                                     'size': 52559,
                                                                     'role': 'declaration',
                                                                     'lines': [622, 628]},
                                                                    {'path': 'ui/flutter/assets/legal/MAVEN_com.getkeepsafe.relinker_relinker_1.4.5.pom',
                                                                     'sha256': '099e4e007b80700c25190b81ac7b256f42b04f1e829dbd0673f0c415e9613426',
                                                                     'size': 1615,
                                                                     'role': 'publisher-pom-declaration'},
                                                                    {'path': 'ui/flutter/assets/legal/MAVEN_DIRECT_PUBLISHER_DECLARATIONS.json',
                                                                     'sha256': 'ef149736ee41474bd8ff79deb763f06946a58d968647c8cdbe8f6d70ba71ca25',
                                                                     'size': 39459,
                                                                     'role': 'publisher-pom-artifact-source-binding'},
                                                                    {'path': 'ui/flutter/assets/legal/OKHTTP_LICENSE.txt',
                                                                     'sha256': 'cfc7749b96f63bd31c3c42b5c471bf756814053e847c10f3eb003417bc523d30',
                                                                     'size': 11358,
                                                                     'role': 'standard-license-text'})},
 'maven-pom-org.jetbrains.kotlin:kotlin-stdlib-jdk7:1.9.10': {'expression': 'Apache-2.0',
                                                              'evidence': ({'path': 'THIRD_PARTY_NOTICES.md',
                                                                            'sha256': '47cc0bf79826b939bde780dea58470675984bdfa73bcd08cfbafdcfff16e1378',
                                                                            'size': 52559,
                                                                            'role': 'declaration',
                                                                            'lines': [630, 636]},
                                                                           {'path': 'ui/flutter/assets/legal/MAVEN_org.jetbrains.kotlin_kotlin-stdlib-jdk7_1.9.10.pom',
                                                                            'sha256': 'c7fa67c7961320b89d85a3ca59a2e18c2c65850845595dcae4b46af6945edcd5',
                                                                            'size': 1389,
                                                                            'role': 'publisher-pom-declaration'},
                                                                           {'path': 'ui/flutter/assets/legal/MAVEN_DIRECT_PUBLISHER_DECLARATIONS.json',
                                                                            'sha256': 'ef149736ee41474bd8ff79deb763f06946a58d968647c8cdbe8f6d70ba71ca25',
                                                                            'size': 39459,
                                                                            'role': 'publisher-pom-artifact-source-binding'},
                                                                           {'path': 'ui/flutter/assets/legal/OKHTTP_LICENSE.txt',
                                                                            'sha256': 'cfc7749b96f63bd31c3c42b5c471bf756814053e847c10f3eb003417bc523d30',
                                                                            'size': 11358,
                                                                            'role': 'standard-license-text'})},
 'maven-pom-org.jetbrains.kotlin:kotlin-stdlib-jdk8:1.9.10': {'expression': 'Apache-2.0',
                                                              'evidence': ({'path': 'THIRD_PARTY_NOTICES.md',
                                                                            'sha256': '47cc0bf79826b939bde780dea58470675984bdfa73bcd08cfbafdcfff16e1378',
                                                                            'size': 52559,
                                                                            'role': 'declaration',
                                                                            'lines': [638, 644]},
                                                                           {'path': 'ui/flutter/assets/legal/MAVEN_org.jetbrains.kotlin_kotlin-stdlib-jdk8_1.9.10.pom',
                                                                            'sha256': '5f4b94dd3065a7764c37fa15de2ad6d81f40d59f8cb33f17d181c6384fb7a72e',
                                                                            'size': 1581,
                                                                            'role': 'publisher-pom-declaration'},
                                                                           {'path': 'ui/flutter/assets/legal/MAVEN_DIRECT_PUBLISHER_DECLARATIONS.json',
                                                                            'sha256': 'ef149736ee41474bd8ff79deb763f06946a58d968647c8cdbe8f6d70ba71ca25',
                                                                            'size': 39459,
                                                                            'role': 'publisher-pom-artifact-source-binding'},
                                                                           {'path': 'ui/flutter/assets/legal/OKHTTP_LICENSE.txt',
                                                                            'sha256': 'cfc7749b96f63bd31c3c42b5c471bf756814053e847c10f3eb003417bc523d30',
                                                                            'size': 11358,
                                                                            'role': 'standard-license-text'})},
 'maven-pom-org.jetbrains.kotlin:kotlin-stdlib:2.3.20': {'expression': 'Apache-2.0',
                                                         'evidence': ({'path': 'THIRD_PARTY_NOTICES.md',
                                                                       'sha256': '47cc0bf79826b939bde780dea58470675984bdfa73bcd08cfbafdcfff16e1378',
                                                                       'size': 52559,
                                                                       'role': 'declaration',
                                                                       'lines': [646, 652]},
                                                                      {'path': 'ui/flutter/assets/legal/MAVEN_org.jetbrains.kotlin_kotlin-stdlib_2.3.20.pom',
                                                                       'sha256': 'c83c02d9a7e2e954730491c33c2f1dc03c27662e27b566ec2b44d2d018639b98',
                                                                       'size': 2301,
                                                                       'role': 'publisher-pom-declaration'},
                                                                      {'path': 'ui/flutter/assets/legal/MAVEN_DIRECT_PUBLISHER_DECLARATIONS.json',
                                                                       'sha256': 'ef149736ee41474bd8ff79deb763f06946a58d968647c8cdbe8f6d70ba71ca25',
                                                                       'size': 39459,
                                                                       'role': 'publisher-pom-artifact-source-binding'},
                                                                      {'path': 'ui/flutter/assets/legal/OKHTTP_LICENSE.txt',
                                                                       'sha256': 'cfc7749b96f63bd31c3c42b5c471bf756814053e847c10f3eb003417bc523d30',
                                                                       'size': 11358,
                                                                       'role': 'standard-license-text'})},
 'maven-pom-org.jetbrains.kotlinx:kotlinx-coroutines-android:1.9.0': {'expression': 'Apache-2.0',
                                                                      'evidence': ({'path': 'THIRD_PARTY_NOTICES.md',
                                                                                    'sha256': '47cc0bf79826b939bde780dea58470675984bdfa73bcd08cfbafdcfff16e1378',
                                                                                    'size': 52559,
                                                                                    'role': 'declaration',
                                                                                    'lines': [654, 660]},
                                                                                   {'path': 'ui/flutter/assets/legal/MAVEN_org.jetbrains.kotlinx_kotlinx-coroutines-android_1.9.0.pom',
                                                                                    'sha256': 'be86020cd5b93b8a68ca43185a049b9b0baa345fd1be1fdaa014fdaef92d6e7c',
                                                                                    'size': 2220,
                                                                                    'role': 'publisher-pom-declaration'},
                                                                                   {'path': 'ui/flutter/assets/legal/MAVEN_DIRECT_PUBLISHER_DECLARATIONS.json',
                                                                                    'sha256': 'ef149736ee41474bd8ff79deb763f06946a58d968647c8cdbe8f6d70ba71ca25',
                                                                                    'size': 39459,
                                                                                    'role': 'publisher-pom-artifact-source-binding'},
                                                                                   {'path': 'ui/flutter/assets/legal/OKHTTP_LICENSE.txt',
                                                                                    'sha256': 'cfc7749b96f63bd31c3c42b5c471bf756814053e847c10f3eb003417bc523d30',
                                                                                    'size': 11358,
                                                                                    'role': 'standard-license-text'})},
 'maven-pom-org.jetbrains.kotlinx:kotlinx-coroutines-core-jvm:1.9.0': {'expression': 'Apache-2.0',
                                                                       'evidence': ({'path': 'THIRD_PARTY_NOTICES.md',
                                                                                     'sha256': '47cc0bf79826b939bde780dea58470675984bdfa73bcd08cfbafdcfff16e1378',
                                                                                     'size': 52559,
                                                                                     'role': 'declaration',
                                                                                     'lines': [662, 668]},
                                                                                    {'path': 'ui/flutter/assets/legal/MAVEN_org.jetbrains.kotlinx_kotlinx-coroutines-core-jvm_1.9.0.pom',
                                                                                     'sha256': '19c4889941b3aa098bd57cc64f02f9adacc654d571a12a956de4b5bb148c6499',
                                                                                     'size': 2195,
                                                                                     'role': 'publisher-pom-declaration'},
                                                                                    {'path': 'ui/flutter/assets/legal/MAVEN_DIRECT_PUBLISHER_DECLARATIONS.json',
                                                                                     'sha256': 'ef149736ee41474bd8ff79deb763f06946a58d968647c8cdbe8f6d70ba71ca25',
                                                                                     'size': 39459,
                                                                                     'role': 'publisher-pom-artifact-source-binding'},
                                                                                    {'path': 'ui/flutter/assets/legal/OKHTTP_LICENSE.txt',
                                                                                     'sha256': 'cfc7749b96f63bd31c3c42b5c471bf756814053e847c10f3eb003417bc523d30',
                                                                                     'size': 11358,
                                                                                     'role': 'standard-license-text'})},
 'maven-pom-org.jetbrains:annotations:23.0.0': {'expression': 'Apache-2.0',
                                                'evidence': ({'path': 'THIRD_PARTY_NOTICES.md',
                                                              'sha256': '47cc0bf79826b939bde780dea58470675984bdfa73bcd08cfbafdcfff16e1378',
                                                              'size': 52559,
                                                              'role': 'declaration',
                                                              'lines': [670, 676]},
                                                             {'path': 'ui/flutter/assets/legal/MAVEN_org.jetbrains_annotations_23.0.0.pom',
                                                              'sha256': 'c9490f655132328df2cfbcfdf743f53fc3916d6c1d10437175a6ca6e3a67771c',
                                                              'size': 1354,
                                                              'role': 'publisher-pom-declaration'},
                                                             {'path': 'ui/flutter/assets/legal/MAVEN_DIRECT_PUBLISHER_DECLARATIONS.json',
                                                              'sha256': 'ef149736ee41474bd8ff79deb763f06946a58d968647c8cdbe8f6d70ba71ca25',
                                                              'size': 39459,
                                                              'role': 'publisher-pom-artifact-source-binding'},
                                                             {'path': 'ui/flutter/assets/legal/OKHTTP_LICENSE.txt',
                                                              'sha256': 'cfc7749b96f63bd31c3c42b5c471bf756814053e847c10f3eb003417bc523d30',
                                                              'size': 11358,
                                                              'role': 'standard-license-text'})},
 'maven-pom-org.jspecify:jspecify:1.0.0': {'expression': 'Apache-2.0',
                                           'evidence': ({'path': 'THIRD_PARTY_NOTICES.md',
                                                         'sha256': '47cc0bf79826b939bde780dea58470675984bdfa73bcd08cfbafdcfff16e1378',
                                                         'size': 52559,
                                                         'role': 'declaration',
                                                         'lines': [678, 684]},
                                                        {'path': 'ui/flutter/assets/legal/MAVEN_org.jspecify_jspecify_1.0.0.pom',
                                                         'sha256': 'cdab929a3b95211f43d2090c5e2d0dfe8465960e378bc32b35841dab324433a6',
                                                         'size': 1511,
                                                         'role': 'publisher-pom-declaration'},
                                                        {'path': 'ui/flutter/assets/legal/MAVEN_DIRECT_PUBLISHER_DECLARATIONS.json',
                                                         'sha256': 'ef149736ee41474bd8ff79deb763f06946a58d968647c8cdbe8f6d70ba71ca25',
                                                         'size': 39459,
                                                         'role': 'publisher-pom-artifact-source-binding'},
                                                        {'path': 'ui/flutter/assets/legal/OKHTTP_LICENSE.txt',
                                                         'sha256': 'cfc7749b96f63bd31c3c42b5c471bf756814053e847c10f3eb003417bc523d30',
                                                         'size': 11358,
                                                         'role': 'standard-license-text'})},
}
_DECLARED_MAVEN_LICENSES = {('com.squareup.okhttp3', 'okhttp', '4.12.0'): 'okhttp',
 ('com.squareup.okio', 'okio-jvm', '3.6.0'): 'okio',
 ('com.squareup.okio', 'okio', '3.6.0'): 'okio',
 ('androidx.work', 'work-runtime', '2.11.2'): 'androidx-work-runtime',
 ('androidx.room', 'room-runtime-android', '2.7.0'): 'androidx-room-runtime-android',
 ('androidx.annotation', 'annotation-jvm', '1.9.1'): 'androidx-five-annotation-jvm',
 ('androidx.exifinterface', 'exifinterface', '1.4.1'): 'androidx-five-exifinterface',
 ('androidx.room', 'room-common-jvm', '2.7.0'): 'androidx-five-room-common-jvm',
 ('androidx.sqlite', 'sqlite-android', '2.5.0'): 'androidx-five-sqlite-android',
 ('androidx.sqlite', 'sqlite-framework-android', '2.5.0'): 'androidx-five-sqlite-framework-android',
 ('androidx.activity', 'activity', '1.8.1'): 'maven-pom-androidx.activity:activity:1.8.1',
 ('androidx.annotation', 'annotation-experimental', '1.4.1'): 'maven-pom-androidx.annotation:annotation-experimental:1.4.1',
 ('androidx.arch.core', 'core-common', '2.2.0'): 'maven-pom-androidx.arch.core:core-common:2.2.0',
 ('androidx.arch.core', 'core-runtime', '2.2.0'): 'maven-pom-androidx.arch.core:core-runtime:2.2.0',
 ('androidx.collection', 'collection-jvm', '1.4.2'): 'maven-pom-androidx.collection:collection-jvm:1.4.2',
 ('androidx.concurrent', 'concurrent-futures-ktx', '1.1.0'): 'maven-pom-androidx.concurrent:concurrent-futures-ktx:1.1.0',
 ('androidx.concurrent', 'concurrent-futures', '1.1.0'): 'maven-pom-androidx.concurrent:concurrent-futures:1.1.0',
 ('androidx.core', 'core-ktx', '1.13.1'): 'maven-pom-androidx.core:core-ktx:1.13.1',
 ('androidx.core', 'core', '1.13.1'): 'maven-pom-androidx.core:core:1.13.1',
 ('androidx.customview', 'customview', '1.0.0'): 'maven-pom-androidx.customview:customview:1.0.0',
 ('androidx.fragment', 'fragment', '1.7.1'): 'maven-pom-androidx.fragment:fragment:1.7.1',
 ('androidx.interpolator', 'interpolator', '1.0.0'): 'maven-pom-androidx.interpolator:interpolator:1.0.0',
 ('androidx.lifecycle', 'lifecycle-common-java8', '2.7.0'): 'maven-pom-androidx.lifecycle:lifecycle-common-java8:2.7.0',
 ('androidx.lifecycle', 'lifecycle-common', '2.7.0'): 'maven-pom-androidx.lifecycle:lifecycle-common:2.7.0',
 ('androidx.lifecycle', 'lifecycle-livedata-core-ktx', '2.7.0'): 'maven-pom-androidx.lifecycle:lifecycle-livedata-core-ktx:2.7.0',
 ('androidx.lifecycle', 'lifecycle-livedata-core', '2.7.0'): 'maven-pom-androidx.lifecycle:lifecycle-livedata-core:2.7.0',
 ('androidx.lifecycle', 'lifecycle-livedata', '2.7.0'): 'maven-pom-androidx.lifecycle:lifecycle-livedata:2.7.0',
 ('androidx.lifecycle', 'lifecycle-process', '2.7.0'): 'maven-pom-androidx.lifecycle:lifecycle-process:2.7.0',
 ('androidx.lifecycle', 'lifecycle-runtime', '2.7.0'): 'maven-pom-androidx.lifecycle:lifecycle-runtime:2.7.0',
 ('androidx.lifecycle', 'lifecycle-service', '2.7.0'): 'maven-pom-androidx.lifecycle:lifecycle-service:2.7.0',
 ('androidx.lifecycle', 'lifecycle-viewmodel-savedstate', '2.7.0'): 'maven-pom-androidx.lifecycle:lifecycle-viewmodel-savedstate:2.7.0',
 ('androidx.lifecycle', 'lifecycle-viewmodel', '2.7.0'): 'maven-pom-androidx.lifecycle:lifecycle-viewmodel:2.7.0',
 ('androidx.loader', 'loader', '1.0.0'): 'maven-pom-androidx.loader:loader:1.0.0',
 ('androidx.profileinstaller', 'profileinstaller', '1.3.1'): 'maven-pom-androidx.profileinstaller:profileinstaller:1.3.1',
 ('androidx.savedstate', 'savedstate', '1.2.1'): 'maven-pom-androidx.savedstate:savedstate:1.2.1',
 ('androidx.startup', 'startup-runtime', '1.1.1'): 'maven-pom-androidx.startup:startup-runtime:1.1.1',
 ('androidx.tracing', 'tracing-ktx', '1.2.0'): 'maven-pom-androidx.tracing:tracing-ktx:1.2.0',
 ('androidx.tracing', 'tracing', '1.2.0'): 'maven-pom-androidx.tracing:tracing:1.2.0',
 ('androidx.versionedparcelable', 'versionedparcelable', '1.1.1'): 'maven-pom-androidx.versionedparcelable:versionedparcelable:1.1.1',
 ('androidx.viewpager', 'viewpager', '1.0.0'): 'maven-pom-androidx.viewpager:viewpager:1.0.0',
 ('androidx.window.extensions.core', 'core', '1.0.0'): 'maven-pom-androidx.window.extensions.core:core:1.0.0',
 ('androidx.window', 'window-java', '1.2.0'): 'maven-pom-androidx.window:window-java:1.2.0',
 ('androidx.window', 'window', '1.2.0'): 'maven-pom-androidx.window:window:1.2.0',
 ('com.getkeepsafe.relinker', 'relinker', '1.4.5'): 'maven-pom-com.getkeepsafe.relinker:relinker:1.4.5',
 ('org.jetbrains.kotlin', 'kotlin-stdlib-jdk7', '1.9.10'): 'maven-pom-org.jetbrains.kotlin:kotlin-stdlib-jdk7:1.9.10',
 ('org.jetbrains.kotlin', 'kotlin-stdlib-jdk8', '1.9.10'): 'maven-pom-org.jetbrains.kotlin:kotlin-stdlib-jdk8:1.9.10',
 ('org.jetbrains.kotlin', 'kotlin-stdlib', '2.3.20'): 'maven-pom-org.jetbrains.kotlin:kotlin-stdlib:2.3.20',
 ('org.jetbrains.kotlinx', 'kotlinx-coroutines-android', '1.9.0'): 'maven-pom-org.jetbrains.kotlinx:kotlinx-coroutines-android:1.9.0',
 ('org.jetbrains.kotlinx', 'kotlinx-coroutines-core-jvm', '1.9.0'): 'maven-pom-org.jetbrains.kotlinx:kotlinx-coroutines-core-jvm:1.9.0',
 ('org.jetbrains', 'annotations', '23.0.0'): 'maven-pom-org.jetbrains:annotations:23.0.0',
 ('org.jspecify', 'jspecify', '1.0.0'): 'maven-pom-org.jspecify:jspecify:1.0.0'}

_DECLARED_MAVEN_ARTIFACTS = {'androidx-work-runtime': [{'name': 'work-runtime-2.11.2.aar',
                            'sha256': '7ed55d308f72d274bad72b224d568f70ae82b968de40aea31465688fb5c08d5c',
                            'size': 1915957}],
 'androidx-room-runtime-android': [{'name': 'room-runtime-release.aar',
                                    'sha256': '8310b9ba101646bd78f9dd65a5c8ae8c82171bcfa8341fc646893c9e8cc9a850',
                                    'size': 593135}],
 'androidx-five-annotation-jvm': [{'name': 'annotation-jvm-1.9.1.jar',
                                   'sha256': '1e343917ebf27ba96fe4dc52b1cad7fd32b738fbc6355bb6cd5b3b305d7212d0',
                                   'size': 60577}],
 'androidx-five-exifinterface': [{'name': 'exifinterface-1.4.1.aar',
                                  'sha256': '17e17a6b86bb54074d3a7ecfa695ab920eaff4cf667a8371ed82e377580cfcf6',
                                  'size': 75523}],
 'androidx-five-room-common-jvm': [{'name': 'room-common-jvm-2.7.0.jar',
                                    'sha256': 'b2a00b88c8b8d810d07ecbdf92fdff47db7f0ea884efe5c31cda7a526c9b1ae5',
                                    'size': 63047}],
 'androidx-five-sqlite-android': [{'name': 'sqlite-release.aar',
                                   'sha256': '2b02be3aed8d2994021afe072185af94e29422ffe8066df88868efaca1161ef0',
                                   'size': 39449}],
 'androidx-five-sqlite-framework-android': [{'name': 'sqlite-framework-release.aar',
                                             'sha256': '850de703d95b91f504774981a90fa829799cdfc9eab203692d24a0c40d7e71e7',
                                             'size': 50435}],
 'maven-pom-androidx.activity:activity:1.8.1': [{'name': 'activity-1.8.1.aar',
                                                 'sha256': '66bc2c13bd91fb8ea09e445b21f784d3e5d3a9ec9b180cd07e0e9208c2f939c6',
                                                 'size': 169669}],
 'maven-pom-androidx.annotation:annotation-experimental:1.4.1': [{'name': 'annotation-experimental-1.4.1.aar',
                                                                  'sha256': '6bd4c7c7476f8260cd3bdbb81183583e93fc9f790c27dea7dc314181cbf87aa0',
                                                                  'size': 39841}],
 'maven-pom-androidx.arch.core:core-common:2.2.0': [{'name': 'core-common-2.2.0.jar',
                                                     'sha256': '65308a06b1c00ee186cb9e19321383f043b993813f1522c47f4a3e3303bdba41',
                                                     'size': 11657}],
 'maven-pom-androidx.arch.core:core-runtime:2.2.0': [{'name': 'core-runtime-2.2.0.aar',
                                                      'sha256': 'a1be5e0caa2b07623862af6ae21b3ab0718123245184d0e30dea81b53f990a47',
                                                      'size': 7577}],
 'maven-pom-androidx.collection:collection-jvm:1.4.2': [{'name': 'collection-jvm-1.4.2.jar',
                                                         'sha256': '984ce9bd780055eafb8a105aca3f514686bf7b1b6272ec7c645a98ce40fc7db4',
                                                         'size': 775789}],
 'maven-pom-androidx.concurrent:concurrent-futures-ktx:1.1.0': [{'name': 'concurrent-futures-ktx-1.1.0.jar',
                                                                 'sha256': '1968bf52039e38636aa6f114cd17d7256919d1e8997417716fef9d1da1f24d85',
                                                                 'size': 5605}],
 'maven-pom-androidx.concurrent:concurrent-futures:1.1.0': [{'name': 'concurrent-futures-1.1.0.jar',
                                                             'sha256': '0ce067c514a0d1049d1bebdf709e344ed3266fe9744275682937cdcb13334e9e',
                                                             'size': 25987}],
 'maven-pom-androidx.core:core-ktx:1.13.1': [{'name': 'core-ktx-1.13.1.aar',
                                              'sha256': '19ba50d094c7368ede1b4ccf1195ceb83e35970736593f823e5af716f8d05d70',
                                              'size': 171581}],
 'maven-pom-androidx.core:core:1.13.1': [{'name': 'core-1.13.1.aar',
                                          'sha256': '2c27de199535675005553066597a4b20fa1eea7c228ab4ef6b32b5fe39ca1f59',
                                          'size': 1270406},
                                         {'name': 'core-1.13.1.aar',
                                          'sha256': '2c27de199535675005553066597a4b20fa1eea7c228ab4ef6b32b5fe39ca1f59',
                                          'size': 1270406}],
 'maven-pom-androidx.customview:customview:1.0.0': [{'name': 'customview-1.0.0.aar',
                                                     'sha256': '20e5b8f6526a34595a604f56718da81167c0b40a7a94a57daa355663f2594df2',
                                                     'size': 33238}],
 'maven-pom-androidx.fragment:fragment:1.7.1': [{'name': 'fragment-1.7.1.aar',
                                                 'sha256': '7ddebe9d830a04963733dcb340cab4bac1e69dfca797a6d59aa7bc56282150af',
                                                 'size': 381295}],
 'maven-pom-androidx.interpolator:interpolator:1.0.0': [{'name': 'interpolator-1.0.0.aar',
                                                         'sha256': '33193135a64fe21fa2c35eec6688f1a76e512606c0fc83dc1b689e37add7732a',
                                                         'size': 7669}],
 'maven-pom-androidx.lifecycle:lifecycle-common-java8:2.7.0': [{'name': 'lifecycle-common-java8-2.7.0.jar',
                                                                'sha256': 'c6deada2fac53b8ea6523dbda77597b128006674616f140f04df23264c6d1aa3',
                                                                'size': 261}],
 'maven-pom-androidx.lifecycle:lifecycle-common:2.7.0': [{'name': 'lifecycle-common-2.7.0.jar',
                                                          'sha256': '533ded8ee0645a18f6653da53fe1ec5a15430e7f36a737d45e410531f30f3318',
                                                          'size': 56617}],
 'maven-pom-androidx.lifecycle:lifecycle-livedata-core-ktx:2.7.0': [{'name': 'lifecycle-livedata-core-ktx-2.7.0.aar',
                                                                     'sha256': 'a97f4c2191ebdd32f99ac229597bd1a92446b01cd1a088d13494cc05cabf0def',
                                                                     'size': 20190}],
 'maven-pom-androidx.lifecycle:lifecycle-livedata-core:2.7.0': [{'name': 'lifecycle-livedata-core-2.7.0.aar',
                                                                 'sha256': 'af8e11b87e030d6e3107ed39adcf01fa10d6259eb15c43cba6e7b4e3ffaedf27',
                                                                 'size': 11311}],
 'maven-pom-androidx.lifecycle:lifecycle-livedata:2.7.0': [{'name': 'lifecycle-livedata-2.7.0.aar',
                                                            'sha256': '9affa24c6160dc8cadaac9422d4f714e5009537d0243afc4bc74b5b7cf0de4ad',
                                                            'size': 57786},
                                                           {'name': 'lifecycle-livedata-2.7.0.aar',
                                                            'sha256': '9affa24c6160dc8cadaac9422d4f714e5009537d0243afc4bc74b5b7cf0de4ad',
                                                            'size': 57786}],
 'maven-pom-androidx.lifecycle:lifecycle-process:2.7.0': [{'name': 'lifecycle-process-2.7.0.aar',
                                                           'sha256': '6fb33d9473a4933da9d98a0b12b606127e80681bd9b90309ccd2c2230863b939',
                                                           'size': 16079}],
 'maven-pom-androidx.lifecycle:lifecycle-runtime:2.7.0': [{'name': 'lifecycle-runtime-2.7.0.aar',
                                                           'sha256': '81c6fb1dbb6a3cd7dc827d7b08e1c8142ed3a400a3422441108480e22f8937c4',
                                                           'size': 21940}],
 'maven-pom-androidx.lifecycle:lifecycle-service:2.7.0': [{'name': 'lifecycle-service-2.7.0.aar',
                                                           'sha256': 'e31bd0e92bd0b31b360448ca5a5b80fc1f63507bb4ee8e9bd300437449d1789b',
                                                           'size': 6103}],
 'maven-pom-androidx.lifecycle:lifecycle-viewmodel-savedstate:2.7.0': [{'name': 'lifecycle-viewmodel-savedstate-2.7.0.aar',
                                                                        'sha256': '57c578862e219e360c6957ff0bca6f169707b1e5582d4fa593e284f7f63e33f6',
                                                                        'size': 39363}],
 'maven-pom-androidx.lifecycle:lifecycle-viewmodel:2.7.0': [{'name': 'lifecycle-viewmodel-2.7.0.aar',
                                                             'sha256': '4e1d92e289920cd7b50e3671b9191bd413407349cda6f602b0285464f41c1c82',
                                                             'size': 39819},
                                                            {'name': 'lifecycle-viewmodel-2.7.0.aar',
                                                             'sha256': '4e1d92e289920cd7b50e3671b9191bd413407349cda6f602b0285464f41c1c82',
                                                             'size': 39819}],
 'maven-pom-androidx.loader:loader:1.0.0': [{'name': 'loader-1.0.0.aar',
                                             'sha256': '11f735cb3b55c458d470bed9e25254375b518b4b1bad6926783a7026db0f5025',
                                             'size': 33445}],
 'maven-pom-androidx.profileinstaller:profileinstaller:1.3.1': [{'name': 'profileinstaller-1.3.1.aar',
                                                                 'sha256': 'd0e402ec31f24028a1dc7eb6a0a3f9d9635c1459392cd734396343b73d673948',
                                                                 'size': 47619}],
 'maven-pom-androidx.savedstate:savedstate:1.2.1': [{'name': 'savedstate-1.2.1.aar',
                                                     'sha256': '21a7d4bcf6bdb94ad7b9283801529300b4fbb8808ca4f191e0cdce6fd8e4705a',
                                                     'size': 20217}],
 'maven-pom-androidx.startup:startup-runtime:1.1.1': [{'name': 'startup-runtime-1.1.1.aar',
                                                       'sha256': 'e0a6329a371262fe4c450372b70fdaf33b769ef6917094723787cfce896b1dd3',
                                                       'size': 19371}],
 'maven-pom-androidx.tracing:tracing-ktx:1.2.0': [{'name': 'tracing-ktx-1.2.0.aar',
                                                   'sha256': 'c33f9cbd931e6190ca38aa09bf8a7a8a19391d4b0fb7a7605a6b59f2d42580d1',
                                                   'size': 6007}],
 'maven-pom-androidx.tracing:tracing:1.2.0': [{'name': 'tracing-1.2.0.aar',
                                               'sha256': '6faa90390d1fdbf0adb9a99bf99de67b94c6c6f35aea9510593a9d17973736a2',
                                               'size': 6060}],
 'maven-pom-androidx.versionedparcelable:versionedparcelable:1.1.1': [{'name': 'versionedparcelable-1.1.1.aar',
                                                                       'sha256': '57e8d93260d18d5b9007c9eed3c64ad159de90c8609ebfc74a347cbd514535a4',
                                                                       'size': 31061}],
 'maven-pom-androidx.viewpager:viewpager:1.0.0': [{'name': 'viewpager-1.0.0.aar',
                                                   'sha256': '147af4e14a1984010d8f155e5e19d781f03c1d70dfed02a8e0d18428b8fc8682',
                                                   'size': 53513}],
 'maven-pom-androidx.window.extensions.core:core:1.0.0': [{'name': 'core-1.0.0.aar',
                                                           'sha256': '3100854b2dc0de5c4d88b47e1c5db30801770c821dca28189443b7624f4008ae',
                                                           'size': 3737}],
 'maven-pom-androidx.window:window-java:1.2.0': [{'name': 'window-java-1.2.0.aar',
                                                  'sha256': 'e3defb5ee3857757505d7ad66275dc3a0b014169301b89d6e4eec03b0e45bcab',
                                                  'size': 11547}],
 'maven-pom-androidx.window:window:1.2.0': [{'name': 'window-1.2.0.aar',
                                             'sha256': 'a834c217d973112777533daf1281dab33bd778fadd2d66bebc39b5fe81a890ac',
                                             'size': 347924}],
 'maven-pom-com.getkeepsafe.relinker:relinker:1.4.5': [{'name': 'relinker-1.4.5.aar',
                                                        'sha256': 'b03b4d113a9fef79400ae854c17757c2915725e6ffd1d61116eadaeb5613374a',
                                                        'size': 27284}],
 'maven-pom-org.jetbrains.kotlin:kotlin-stdlib-jdk7:1.9.10': [{'name': 'kotlin-stdlib-jdk7-1.9.10.jar',
                                                               'sha256': 'ac6361bf9ad1ed382c2103d9712c47cdec166232b4903ed596e8876b0681c9b7',
                                                               'size': 959}],
 'maven-pom-org.jetbrains.kotlin:kotlin-stdlib-jdk8:1.9.10': [{'name': 'kotlin-stdlib-jdk8-1.9.10.jar',
                                                               'sha256': 'a4c74d94d64ce1abe53760fe0389dd941f6fc558d0dab35e47c085a11ec80f28',
                                                               'size': 965}],
 'maven-pom-org.jetbrains.kotlin:kotlin-stdlib:2.3.20': [{'name': 'kotlin-stdlib-2.3.20.jar',
                                                          'sha256': '0ae12504a5040ebaf37703908483420d1a5624dd1d93f357665f8c77c848a01e',
                                                          'size': 1804720}],
 'maven-pom-org.jetbrains.kotlinx:kotlinx-coroutines-android:1.9.0': [{'name': 'kotlinx-coroutines-android-1.9.0.jar',
                                                                       'sha256': 'bd783acd2f9738845d58380f46f45b5cde95d0cb03027d56725338b26bfc4d72',
                                                                       'size': 19247}],
 'maven-pom-org.jetbrains.kotlinx:kotlinx-coroutines-core-jvm:1.9.0': [{'name': 'kotlinx-coroutines-core-jvm-1.9.0.jar',
                                                                        'sha256': 'ad89c2892235e670f222d819cb3d81188143cb19a05b59df9889ae4269f5c70a',
                                                                        'size': 1463587}],
 'maven-pom-org.jetbrains:annotations:23.0.0': [{'name': 'annotations-23.0.0.jar',
                                                 'sha256': '7b0f19724082cbfcbc66e5abea2b9bc92cf08a1ea11e191933ed43801eb3cd05',
                                                 'size': 29371}],
 'maven-pom-org.jspecify:jspecify:1.0.0': [{'name': 'jspecify-1.0.0.jar',
                                            'sha256': '1fad6e6be7557781e4d33729d49ae1cdc8fdda6fe477bb0cc68ce351eafdfbab',
                                            'size': 3819}]}


_DECLARED_GO_LICENSES = {
    ("github.com/ncruces/go-sqlite3", "v0.34.3", "go-directory-checksum-not-file-sha256", "h1:DYN5fylZd9C28Rgmo6ie8vbv1SB9/Ddy0kVBTEzM9nk="): "go-sqlite3",
    ("github.com/ncruces/julianday", "v1.0.0", "go-directory-checksum-not-file-sha256", "h1:fH0OKwa7NWvniGQtxdJRxAgkBMolni2BjDHaWTxqt7M="): "julianday",
    ("github.com/gofrs/uuid/v5", "v5.4.0", "go-directory-checksum-not-file-sha256", "h1:EfbpCTjqMuGyq5ZJwxqzn3Cbr2d0rUZU7v5ycAk/e/0="): "gofrs-uuid",
    ('github.com/RyuaNerin/go-krypto', 'v1.3.0', 'go-directory-checksum-not-file-sha256', 'h1:smavTzSMAx8iuVlGb4pEwl9MD2qicqMzuXR2QWp2/Pg='): 'go-root-go-krypto',
    ('github.com/andybalholm/brotli', 'v1.1.1', 'go-directory-checksum-not-file-sha256', 'h1:PR2pgnyFznKEugtsUo0xLdDop5SKXd5Qf5ysW+7XdTA='): 'go-root-brotli',
    ('github.com/ajg/form', 'v1.7.1', 'go-directory-checksum-not-file-sha256', 'h1:OsnBDzTkrWdrxvEnO68I72ZVGJGNaMwPhoAm0V+llgc='): 'go-root-ajg-form',
    ('github.com/bahlo/generic-list-go', 'v0.2.0', 'go-directory-checksum-not-file-sha256', 'h1:5sz/EEAK+ls5wF+NeqDpk5+iNdMDXrh3z3nPnH1Wvgk='): 'go-root-generic-list-go',
    ('github.com/bodgit/plumbing', 'v1.3.0', 'go-directory-checksum-not-file-sha256', 'h1:pf9Itz1JOQgn7vEOE7v7nlEfBykYqvUYioC61TwWCFU='): 'go-root-bodgit-plumbing',
    ('github.com/bodgit/windows', 'v1.0.1', 'go-directory-checksum-not-file-sha256', 'h1:tF7K6KOluPYygXa3Z2594zxlkbKPAOvqr97etrGNIz4='): 'go-root-bodgit-windows',
}


def _declared_license_key(component, full_source_sha256):
    values = {p["name"]: p["value"] for p in component.get("properties", [])}
    ref = component.get("bom-ref", "")
    if (ref == "app" and component.get("type") == "application" and component.get("name") == "NetPilot" and
            values.get("netpilot:full_source_sha256") == full_source_sha256):
        return "netpilot"
    if (component.get("type") == "library" and component.get("name") == "github.com/seanbao/netpilot" and
            ref == "go:github.com/seanbao/netpilot@" + component.get("version", "") and
            values.get("netpilot:go:local_source") == "." and
            values.get("netpilot:go:source_tree_manifest_sha256") == full_source_sha256):
        return "netpilot"
    name, version = component.get("name"), component.get("version")
    go_key = _DECLARED_GO_LICENSES.get((name, version, values.get("netpilot:go:module_sum_kind"),
                                      values.get("netpilot:go:module_sum")))
    if (go_key and component.get("type") == "library" and ref == "go:" + name + "@" + version and
            component.get("purl") == "pkg:golang/" + name + "@" + version and
            values.get("netpilot:evidence") == "actual-aar-libgojni-buildinfo"):
        return go_key
    identity = tuple(component.get(k) for k in ("group", "name", "version"))
    key = _DECLARED_MAVEN_LICENSES.get(identity)
    if (key and ref == "maven:" + ":".join(identity) and component.get("type") == "library" and
            component.get("purl") == "pkg:maven/" + quote(identity[0], safe="") + "/" + identity[1] + "@" + identity[2]):
        if key in _DECLARED_MAVEN_ARTIFACTS:
            artifacts = _DECLARED_MAVEN_ARTIFACTS[key]
            expected_hashes = [{"alg": "SHA-256", "content": artifacts[0]["sha256"]}] if len(artifacts) == 1 else []
            if (values.get("netpilot:gradle:kind") != "module" or
                    values.get("netpilot:gradle:artifacts") != canonical(artifacts).decode().strip() or
                    component.get("hashes", []) != expected_hashes):
                return None
        return key
    return None


def _unknown_license_reason(component):
    if component.get("bom-ref") == "go:runtime":
        return "matching_go_runtime_license_evidence_not_registered"
    if component.get("type") == "file":
        return "aggregate_file_has_no_single_declared_license_in_registry"
    if component.get("name") == "github.com/metacubex/mihomo":
        return "existing_notice_has_no_pinned_specific_spdx_expression_in_registry"
    return "no_exact_component_declaration_in_reviewed_local_registry"


def apply_local_declared_licenses(app, components, source_rows, full_source_sha256):
    # All evidence identities come from the existing frozen source snapshot. No new I/O,
    # toolchain probing, dependency-cache scan or package-name license inference occurs.
    source = {row["path"]: row for row in source_rows}
    need(len(source) == len(source_rows), "duplicate_license_evidence_source_path")
    for component in [app, *components]:
        need("licenses" not in component, "unexpected_preexisting_license_declaration")
        key = _declared_license_key(component, full_source_sha256)
        values = {p["name"]: p["value"] for p in component.get("properties", [])}
        values.update({"netpilot:license_review": "unknown",
                       "netpilot:license:review_unknown_reason": "legal_review_not_completed",
                       "netpilot:license:lookup_scope": "reviewed-local-exact-component-declarations-only"})
        reason = _unknown_license_reason(component)
        if key:
            declaration = _DECLARED_LICENSES[key]
            records = declaration["evidence"]
            if any(record["path"] not in source for record in records):
                reason = "registered_evidence_missing_from_source_snapshot"
            elif any(any(source[record["path"]].get(field) != record[field] for field in ("sha256", "size")) for record in records):
                reason = "registered_evidence_identity_changed"
            else:
                component["licenses"] = [{"expression": declaration["expression"], "acknowledgement": "declared"}]
                values.update({"netpilot:license:declaration_status": "declared",
                               "netpilot:license:evidence": canonical(list(records)).decode().strip(),
                               "netpilot:license:evidence_scope": "frozen-full-source-snapshot",
                               "netpilot:license:binding": canonical({"bom-ref": component["bom-ref"],
                                   "purl": component.get("purl"), "hashes": component.get("hashes", []),
                                   "full_source_sha256": full_source_sha256}).decode().strip()})
                if key in _DECLARED_GO_LICENSES.values():
                    values["netpilot:license:declaration_scope"] = "Exact module root LICENSE only; dependencies and legal review remain separate"
                    values["netpilot:license:go_module_binding"] = canonical({
                        "name": component["name"], "version": component["version"],
                        "bom-ref": component["bom-ref"], "purl": component["purl"],
                        "module_sum_kind": values["netpilot:go:module_sum_kind"],
                        "module_sum": values["netpilot:go:module_sum"],
                        "full_source_sha256": full_source_sha256}).decode().strip()
                if key in _DECLARED_MAVEN_ARTIFACTS:
                    values["netpilot:license:declaration_scope"] = "Exact direct publisher POM declaration and separately retained license terms only; embedded/transitive components and legal review remain separate"
                    values["netpilot:license:maven_artifact_binding"] = canonical({
                        "group": component["group"], "name": component["name"], "version": component["version"],
                        "bom-ref": component["bom-ref"], "purl": component["purl"],
                        "artifacts": _DECLARED_MAVEN_ARTIFACTS[key], "full_source_sha256": full_source_sha256}).decode().strip()
                if key == "netpilot":
                    values["netpilot:license:declaration_scope"] = "NetPilot-owned code; dependencies declared separately"
        if "licenses" not in component:
            values.update({"netpilot:license:declaration_status": "unknown", "netpilot:license:unknown_reason": reason})
        component["properties"] = [{"name": name, "value": value} for name, value in sorted(values.items())]


def make_sbom(build, apk, gradle, graph, go, flutter, full_source_sha256, native_payloads, source_rows=()):
    app = {"type": "application", "bom-ref": "app", "name": "NetPilot", "version": apk["version_name"],
           "hashes": [{"alg": "SHA-256", "content": build["app_apk_sha256"]}],
           "properties": properties({"channel": "debug-preview", "version_code": apk["version_code"], "legal_review": "incomplete",
               "application_id": apk["application_id"], "abi": build["aar_abi"], "target_platform": build["target_platform"],
               "source_v2_sha256": build["source_sha256"], "full_source_schema": SOURCE_SCHEMA, "full_source_sha256": full_source_sha256})}
    components, edges = [], {k: set(v) for k, v in graph.items()}
    aar_ref = "file:sha256:" + build["aar_sha256"]
    for row in gradle:
        if row["id"] == "app":
            continue
        c = {"type": "file" if row["kind"] == "file" else "library", "bom-ref": row["id"], "name": row["name"],
             "scope": "excluded" if row["kind"] == "resolution-metadata" or row.get("abi_scope") else "required",
             "properties": properties({"gradle:kind": row["kind"], "license_review": "unknown"})}
        if "abi_scope" in row:
            c["properties"] += properties({"gradle:abi_scope": row["abi_scope"]})
        for key in ("group", "version"):
            if key in row:
                c[key] = row[key]
        if row["id"].startswith("maven:"):
            c["purl"] = "pkg:maven/" + quote(row["group"], safe="") + "/" + quote(row["name"], safe="") + "@" + quote(row["version"], safe="")
        artifacts = row["artifacts"]
        if len(artifacts) == 1:
            c["hashes"] = [{"alg": "SHA-256", "content": artifacts[0]["sha256"]}]
        if artifacts:
            c["properties"] += properties({"gradle:artifacts": canonical(artifacts).decode().strip()})
        components.append(c)
    runtime = {"type": "framework", "bom-ref": "go:runtime", "name": "Go runtime", "version": go["version"],
               "properties": properties({"evidence": "actual-aar-libgojni-buildinfo", "aar_libgojni_sha256": go["library_sha256"],
                   "apk_libgojni_sha256": native_payloads["go_jni"]["output_sha256"]})}
    components.append(runtime)
    edges.setdefault(aar_ref, set()).add("go:runtime")
    edges["go:runtime"] = set()
    for row in go["modules"]:
        ref = "go:" + row["name"] + "@" + row["version"]
        c = {"type": "library", "bom-ref": ref, "name": row["name"], "version": row["version"], "scope": "required",
             "properties": properties({"evidence": "actual-aar-libgojni-buildinfo", "license_review": "unknown"})}
        if "module_sum" in row:
            c["properties"] += properties({"go:module_sum": row["module_sum"], "go:module_sum_kind": "go-directory-checksum-not-file-sha256"})
        if "local_source" in row:
            c["properties"] += properties({"go:local_source": row["local_source"]["path"], "go:source_tree_manifest_sha256": row["local_source"]["tree_manifest_sha256"]})
        else:
            c["purl"] = "pkg:golang/" + quote(row["name"], safe="/") + "@" + quote(row["version"], safe="")
        components.append(c)
        edges[aar_ref].add(ref)
        edges[ref] = set()
    for row in flutter["packages"]:
        if row["name"] == "netpilot":
            continue
        ref = "pub:" + row["name"] + "@" + row["version"]
        c = {"type": "library", "bom-ref": ref, "name": row["name"], "version": row["version"], "scope": "required",
             "properties": properties({"evidence": "matching-main-kernel-depfile", "flutter:source": row["source"],
                 "flutter:declared_dependency": row["dependency"], "flutter:compiled_inputs": len(row["inputs"]),
                 "flutter:input_manifest_sha256": digest(canonical(row["inputs"])), "license_review": "unknown"})}
        if row["source"] == "hosted":
            c["purl"] = "pkg:pub/" + row["name"] + "@" + quote(row["version"], safe="")
        else:
            c["properties"] += properties({"flutter:sdk_version": flutter["sdk_version"]})
        components.append(c)
        edges["app"].add(ref)
        edges[ref] = set()
    apply_local_declared_licenses(app, components, source_rows, full_source_sha256)
    return {"$schema": "http://cyclonedx.org/schema/bom-1.6.schema.json", "bomFormat": "CycloneDX", "specVersion": "1.6", "version": 1,
            "metadata": {"component": app}, "components": sorted(components, key=lambda c: c["bom-ref"]),
            "dependencies": [{"ref": k, "dependsOn": sorted(v)} for k, v in sorted(edges.items())],
            "compositions": [{"aggregate": "incomplete", "assemblies": ["app"]}],
            "properties": properties({"channel": "debug-preview", "legal_review": "incomplete", "release_ready": "false",
                "inventory_scope": "observed-gradle-runtime-graph-and-linked-go-buildinfo-and-main-flutter-kernel-inputs",
                "go_dependency_edges": "artifact-membership-only-not-complete-module-graph", "flutter_dependency_edges": "compiled-artifact-membership-only",
                "native_payload_transforms": canonical(native_payloads).decode().strip(),
                "flutter:unattributed_inputs": flutter["unattributed_input_count"]})}


def publish_no_replace(stage, out):
    # Python's rename/replace can replace an existing empty directory on Unix.
    # Linux NOREPLACE provides the required atomic non-overwrite guarantee.
    libc = ctypes.CDLL(None, use_errno=True)
    rename = getattr(libc, "renameat2", None)
    need(rename is not None, "atomic_no_replace_publication_unavailable")
    rename.argtypes = [ctypes.c_int, ctypes.c_char_p, ctypes.c_int, ctypes.c_char_p, ctypes.c_uint]
    rename.restype = ctypes.c_int
    if rename(-100, os.fsencode(stage), -100, os.fsencode(out), 1) != 0:
        error = ctypes.get_errno()
        raise PackageError("output_already_exists" if error in (errno.EEXIST, errno.ENOTEMPTY) else "atomic_bundle_publication_failed")


def package(root, evidence_path, inventory_path, depfile, out, go_command="go", strip_command=None):
    root = root.resolve()
    out = Path(os.path.abspath(out))
    need(root.is_dir() and not out.is_relative_to(root) and not out.exists() and not out.is_symlink(), "new_output_outside_repository_required")
    need(out.parent.is_dir() and not out.parent.is_symlink(), "existing_output_parent_required")
    need(all(not p.is_symlink() for p in out.parents), "symbolic_output_parent_rejected")
    initial_checks = [(p, hash_file(p, MAX_JSON)) for p in (evidence_path, inventory_path)]
    rows = source_snapshot(root)
    build, files = verify_build(root, evidence_path)
    apk = verify_contracts(files, build["aar_abi"])
    native_sources = {}
    gradle, graph, checks = gradle_inventory(inventory_path, root, build, native_sources)
    selected_engine = {"arm64-v8a": "arm64_v8a_debug", "x86_64": "x86_64_debug"}[build["aar_abi"]]
    engines = {(v["component"], v["sha256"]): v for v in native_sources.get("libflutter.so", [])
               if v["group"] == "io.flutter" and v["name"] == selected_engine}
    need(len(engines) == 1, "exact_selected_gradle_flutter_engine_required")
    engine = next(iter(engines.values()))
    native_payloads = {"flutter_engine": native_payload_join(zip_member(engine["archive"], engine["member"]),
        zip_member(files["app_apk"], f"lib/{build['aar_abi']}/libflutter.so"), strip_command)}
    native_payloads["flutter_engine"]["source_component"] = engine["component"]
    go = go_inventory(files["aar"], build["aar_abi"], root, rows, go_command)
    packaged_go = zip_member(files["app_apk"], f"lib/{build['aar_abi']}/libgojni.so")
    native_payloads["go_jni"] = native_payload_join(zip_member(files["aar"], f"jni/{build['aar_abi']}/libgojni.so"), packaged_go, strip_command)
    apk_go = go_inventory(files["aar"], build["aar_abi"], root, rows, go_command, native_body=packaged_go)
    need({k: v for k, v in go.items() if k != "library_sha256"} == {k: v for k, v in apk_go.items() if k != "library_sha256"}, "apk_aar_go_buildinfo_mismatch")
    depfile = choose_depfile(root, files["app_apk"], depfile)
    flutter, flutter_checks = flutter_inventory(depfile, files["app_apk"], root)
    checks += flutter_checks
    checks += initial_checks + [(p, hash_file(p)) for p in files.values()]
    sbom = make_sbom(build, apk, gradle, graph, go, flutter, source_identity(rows), native_payloads, source_rows=rows)
    names = {"app_apk": safe_name(files["app_apk"].name), "aar": safe_name(files["aar"].name)}
    need(len(set(names.values()) | {"manifest.json", "sbom.cdx.json", "source.tar.gz"}) == 5, "bundle_filename_collision")
    with tempfile.TemporaryDirectory(prefix="." + out.name + ".stage-", dir=out.parent) as temporary:
        stage = Path(temporary)
        for key, name in names.items():
            shutil.copyfile(files[key], stage / name)
            need(hash_file(stage / name)["sha256"] == build[key + "_sha256"], "artifact_changed_during_copy")
        archive_source(root, rows, stage / "source.tar.gz")
        (stage / "sbom.cdx.json").write_bytes(canonical(sbom))
        manifest = {"schema": SCHEMA, "channel": "debug-preview", "release_ready": False, "legal_review": "incomplete",
            "apk": apk, "source_v2": {"sha256": build["source_sha256"], "file_count": int(build["source_file_count"]), "scope": list(evidence.SOURCE_INPUTS)},
            "full_source": {"schema": SOURCE_SCHEMA, "sha256": source_identity(rows), "file_count": len(rows), "files": rows},
            "artifacts": {name: hash_file(stage / name) for name in sorted([*names.values(), "source.tar.gz", "sbom.cdx.json"])},
            "test_apk": {"name": safe_name(files["test_apk"].name), **hash_file(files["test_apk"]), "included": False},
            "native_payloads": native_payloads,
            "inventory": {"gradle": gradle, "gradle_dependencies": graph, "go": go,
                "flutter": {k: v for k, v in flutter.items() if k != "packages"},
                "flutter_packages": [{k: v for k, v in r.items() if k != "inputs"} for r in flutter["packages"]]}}
        (stage / "manifest.json").write_bytes(canonical(manifest))
        need(source_snapshot(root) == rows, "source_changed_during_packaging")
        final_build, _ = verify_build(root, evidence_path)
        need(final_build == build, "build_identity_changed_during_packaging")
        for path, identity in checks:
            need(hash_file(path) == identity, "inventory_or_compiled_input_changed_during_packaging")
        for path in stage.iterdir():
            with path.open("rb") as stream:
                os.fsync(stream.fileno())
        fd = os.open(stage, os.O_RDONLY | os.O_DIRECTORY)
        try:
            os.fsync(fd)
        finally:
            os.close(fd)
        publish_no_replace(stage, out)
        fd = os.open(out.parent, os.O_RDONLY | os.O_DIRECTORY)
        try:
            os.fsync(fd)
        finally:
            os.close(fd)
    return manifest


def main(argv=None):
    parser = argparse.ArgumentParser(description=__doc__)
    for name in ("repo-root", "evidence", "gradle-inventory", "out"):
        parser.add_argument("--" + name, type=Path, required=True)
    parser.add_argument("--flutter-depfile", type=Path)
    parser.add_argument("--go-command", default="go", help="Already installed Go command; never downloads a toolchain")
    parser.add_argument("--strip-command", type=Path, help="Explicit existing NDK llvm-strip; otherwise use ANDROID_NDK_HOME")
    args = parser.parse_args(argv)
    try:
        result = package(args.repo_root, args.evidence, args.gradle_inventory, args.flutter_depfile, args.out, args.go_command, args.strip_command)
    except (PackageError, evidence.BuildEvidenceError, OSError, ValueError, RuntimeError, KeyError, TypeError, zipfile.BadZipFile) as exc:
        # Tool errors can contain local cache roots or private source names.
        label = str(exc) if isinstance(exc, PackageError) else "required_build_inventory_or_contract_unavailable"
        print("preview_candidate=failed:" + label, file=sys.stderr)
        return 1
    print("preview_candidate=packaged")
    print("source_v2_sha256=" + result["source_v2"]["sha256"])
    print("full_source_sha256=" + result["full_source"]["sha256"])
    print("channel=debug-preview")
    print("legal_review=incomplete")
    return 0


if __name__ == "__main__":
    raise SystemExit(main())
