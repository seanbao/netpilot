#!/usr/bin/env python3
"""Fail when NetPilot's distributable repository includes non-source content."""

from __future__ import annotations

from dataclasses import dataclass
from pathlib import Path
import sys
import xml.etree.ElementTree as ET


REPOSITORY = Path(__file__).resolve().parents[1]

EXPECTED_DOCS = frozenset(
    {
        "README.md",
        "architecture.md",
        "current-capability-audit.md",
        "current-design.md",
        "daily-navigation-design.md",
        "document-authority.md",
        "experience-layout.md",
        "product-capabilities.md",
        "product-daily-use-implementation.md",
        "product-feedback-debugging.md",
        "product-v2-prd.md",
        "roadmap.md",
        "third-party-release-gate.md",
        "verification-contract.md",
    }
)

FORBIDDEN_PATHS = (
    ".base/clash-meta-android.yaml",
    "log",
    "routing.test",
)

FORBIDDEN_DOCUMENT_REFERENCES = (
    ".base/clash-meta-android.yaml",
    "tmp/goal/",
)

REQUIRED_IGNORE_RULES = frozenset(
    {
        "/.base/",
        "/.private/",
        "/.github/modernize/",
        "/bin/",
        "/log/",
        "/output/",
        "/tmp/",
        "/*.test",
        "*.apk",
        "*.aar",
        "*.jks",
        "*.log",
        "*.sqlite",
        "/ui/flutter/android/key.properties",
        "/ui/flutter/android/local.properties",
    }
)


@dataclass(frozen=True)
class Violation:
    path: str
    detail: str

    def render(self) -> str:
        return f"{self.path}: {self.detail}"


def _read(repository: Path, relative: str) -> str:
    return (repository / relative).read_text(encoding="utf-8")


def check_android_navigation_theme(repository: Path) -> list[Violation]:
    """Resolve the launch/normal resource styles on both sides of API 27."""
    relative = "ui/flutter/android/app/src/main/res"
    resource_root = repository / relative
    try:
        default = ET.parse(resource_root / "values/styles.xml").getroot()
        modern = ET.parse(resource_root / "values-v27/styles.xml").getroot()
        colors = {
            item.attrib["name"]: (item.text or "").strip().upper()
            for item in ET.parse(resource_root / "values/colors.xml").getroot()
        }
    except (OSError, ET.ParseError, KeyError) as error:
        return [Violation(relative, f"Android navigation theme resources are invalid: {error}")]

    violations: list[Violation] = []
    if default.findall(".//item[@name='android:windowLightNavigationBar']"):
        violations.append(Violation(relative, "API 27 navigation icon attribute leaked into the API 24 theme"))
    for color, expected in (("netpilot_canvas", "#FFF7F8FB"), ("netpilot_brand_deep", "#FF264871")):
        if colors.get(color) != expected:
            violations.append(Violation(relative, f"Android navigation brand color drifted: {color}"))

    default_styles = {style.attrib["name"]: style for style in default.findall("style")}
    modern_styles = {**default_styles, **{style.attrib["name"]: style for style in modern.findall("style")}}

    def resolve(styles: dict[str, ET.Element], name: str, seen: frozenset[str] = frozenset()) -> dict[str, str]:
        if name in seen or name not in styles:
            raise ValueError(f"missing or cyclic style parent: {name}")
        style = styles[name]
        parent = style.get("parent", "")
        items = {} if parent.startswith("@android:style/") else resolve(
            styles, parent.removeprefix("@style/"), seen | {name}
        )
        items.update({item.attrib["name"]: (item.text or "").strip() for item in style.findall("item")})
        return items

    for api, styles in ((24, default_styles), (26, default_styles), (27, modern_styles)):
        for name, background in (("LaunchTheme", "@drawable/launch_background"), ("NormalTheme", "@color/netpilot_canvas")):
            try:
                items = resolve(styles, name)
            except (KeyError, ValueError) as error:
                violations.append(Violation(relative, f"Android API {api} {name}: {error}"))
                continue
            expected = {
                "android:windowBackground": background,
                "android:statusBarColor": "@color/netpilot_canvas",
                "android:windowLightStatusBar": "true",
                "android:navigationBarColor": "@color/netpilot_canvas" if api >= 27 else "@color/netpilot_brand_deep",
            }
            if api >= 27:
                expected["android:windowLightNavigationBar"] = "true"
            for item, value in expected.items():
                if items.get(item) != value:
                    violations.append(Violation(relative, f"Android API {api} {name} must retain {item}={value}"))
    return violations


def check(repository: Path = REPOSITORY) -> list[Violation]:
    violations: list[Violation] = []
    violations.extend(check_android_navigation_theme(repository))

    actual_docs = {
        path.relative_to(repository / "docs").as_posix()
        for path in (repository / "docs").rglob("*.md")
    }
    if actual_docs != EXPECTED_DOCS:
        missing = sorted(EXPECTED_DOCS - actual_docs)
        extra = sorted(actual_docs - EXPECTED_DOCS)
        violations.append(
            Violation("docs", f"documentation inventory drifted; missing={missing}, extra={extra}")
        )

    for relative in FORBIDDEN_PATHS:
        if (repository / relative).exists():
            violations.append(Violation(relative, "local or generated content is distributable"))

    compiler_packages = {
        path.name
        for path in (repository / "internal/compiler").iterdir()
        if path.is_dir()
    }
    if compiler_packages != {"mihomo"}:
        violations.append(
            Violation(
                "internal/compiler",
                f"unexpected compiler package inventory: {sorted(compiler_packages)}",
            )
        )

    github_entries = {path.name for path in (repository / ".github").iterdir()}
    unexpected_github_entries = github_entries - {"workflows", "modernize"}
    if "workflows" not in github_entries or unexpected_github_entries:
        violations.append(
            Violation(
                ".github",
                f"unexpected GitHub metadata: {sorted(unexpected_github_entries)}",
            )
        )

    if (repository / "prototype").exists():
        violations.append(Violation("prototype", "prototype source is outside the product repository boundary"))

    mihomo = repository / "third_party/mihomo"
    required_mihomo_files = (
        "LICENSE",
        "README.md",
        "NETPILOT_PATCH.md",
        "go.mod",
        "go.sum",
        "tunnel/route_dial.go",
        "tunnel/route_resolution.go",
    )
    for relative in required_mihomo_files:
        if not (mihomo / relative).is_file():
            violations.append(
                Violation(
                    f"third_party/mihomo/{relative}",
                    "required embedded fork source is missing",
                )
            )
    forbidden_mihomo_auxiliary = (
        ".github",
        ".gitignore",
        ".golangci.yaml",
        "Dockerfile",
        "Makefile",
        "Meta.png",
        "check_amd64.sh",
        "docker",
        "docs",
        "flake.lock",
        "flake.nix",
    )
    for relative in forbidden_mihomo_auxiliary:
        if (mihomo / relative).exists():
            violations.append(
                Violation(
                    f"third_party/mihomo/{relative}",
                    "upstream project tooling is outside the embedded fork boundary",
                )
            )
    patch_contract = (mihomo / "NETPILOT_PATCH.md").read_text(encoding="utf-8")
    for required in (
        "v1.19.28",
        "RoutePlan data-plane seam",
        "Provider lifecycle and atomic apply",
        "Android DNS publication",
        "Runtime observation",
        "Sensitive URL handling",
    ):
        if required not in patch_contract:
            violations.append(
                Violation(
                    "third_party/mihomo/NETPILOT_PATCH.md",
                    f"missing fork contract: {required}",
                )
            )
    faketcp_license = (
        mihomo / "transport/hysteria/conns/faketcp/LICENSE"
    ).read_text(encoding="utf-8")
    for required in (
        "MIT License",
        "Copyright (c) 2019 xtaci",
        "Permission is hereby granted",
    ):
        if required not in faketcp_license:
            violations.append(
                Violation(
                    "third_party/mihomo/transport/hysteria/conns/faketcp/LICENSE",
                    f"incomplete upstream MIT notice: {required}",
                )
            )

    root_markdown = {path.name for path in repository.glob("*.md")}
    expected_root_markdown = {
        "CONTRIBUTING.md",
        "LEGAL.md",
        "PRIVACY.md",
        "README.md",
        "README_EN.md",
        "SOURCE.md",
        "THIRD_PARTY_NOTICES.md",
    }
    if root_markdown != expected_root_markdown:
        violations.append(
            Violation(".", f"unexpected root Markdown inventory: {sorted(root_markdown)}")
        )

    current_markdown = [
        repository / "README.md",
        repository / "README_EN.md",
        repository / "LEGAL.md",
        repository / "PRIVACY.md",
        repository / "SOURCE.md",
        repository / "THIRD_PARTY_NOTICES.md",
        repository / "CONTRIBUTING.md",
        repository / "ui/flutter/README.md",
    ]
    current_markdown.extend((repository / "docs" / relative) for relative in EXPECTED_DOCS)
    for path in current_markdown:
        relative = path.relative_to(repository).as_posix()
        if not path.is_file():
            violations.append(Violation(relative, "required current document is missing"))
            continue
        if path.stat().st_size > 120_000:
            violations.append(Violation(relative, "current document exceeds 120 KB and risks becoming a ledger"))
        text = path.read_text(encoding="utf-8")
        if "Preview" not in text:
            violations.append(Violation(relative, "Preview release status is not explicit"))
        if "/home/" in text:
            violations.append(Violation(relative, "contains a machine-specific absolute path"))
        for token in FORBIDDEN_DOCUMENT_REFERENCES:
            if token in text:
                violations.append(Violation(relative, f"references non-source content: {token}"))

    ignore_rules = {
        line.strip()
        for line in _read(repository, ".gitignore").splitlines()
        if line.strip() and not line.lstrip().startswith("#")
    }
    for rule in sorted(REQUIRED_IGNORE_RULES - ignore_rules):
        violations.append(Violation(".gitignore", f"required ignore rule is missing: {rule}"))

    license_path = repository / "LICENSE"
    if not license_path.is_file() or license_path.read_text(encoding="utf-8") != (
        repository / "third_party/mihomo/LICENSE"
    ).read_text(encoding="utf-8"):
        violations.append(
            Violation("LICENSE", "project GPL-3.0-only text is missing or differs from the canonical copy")
        )
    legal_asset_sources = {
        "LICENSE.txt": "LICENSE",
        "THIRD_PARTY_NOTICES.md": "THIRD_PARTY_NOTICES.md",
        "SOURCE.md": "SOURCE.md",
        "PRIVACY.md": "PRIVACY.md",
    }
    for asset_name, source_name in legal_asset_sources.items():
        asset = repository / "ui/flutter/assets/legal" / asset_name
        source = repository / source_name
        if not asset.is_file() or not source.is_file() or asset.read_bytes() != source.read_bytes():
            violations.append(
                Violation(
                    f"ui/flutter/assets/legal/{asset_name}",
                    f"Flutter legal asset differs from {source_name}",
                )
            )

    build_evidence = _read(repository, "scripts/android_debug_build_evidence.py")
    if '.base/clash-meta-android.yaml' in build_evidence or '".private' in build_evidence:
        violations.append(
            Violation(
                "scripts/android_debug_build_evidence.py",
                "private YAML must not be part of canonical source identity",
            )
        )

    gradle = _read(repository, "ui/flutter/android/app/build.gradle.kts")
    for required in ("NETPILOT_PRIVATE_YAML", "generatedPrivateYamlTestAssets", "preparePrivateYamlTestAsset"):
        if required not in gradle:
            violations.append(Violation("ui/flutter/android/app/build.gradle.kts", f"missing private-fixture boundary: {required}"))
    if 'assets.srcDir("../../../../.base")' in gradle:
        violations.append(Violation("ui/flutter/android/app/build.gradle.kts", "legacy private source directory is packaged"))

    readme = _read(repository, "README.md")
    for required in (
        "[English](README_EN.md)",
        "## 核心优势",
        "## 典型场景",
        "## 功能概览",
        "## 产品体验",
        "## Preview 状态与测试边界",
        "## 架构",
        "## 仓库结构",
        "## 常用命令",
        "## 真机测试与私有 YAML",
        "## 数据与隐私",
        "## 正式发布与法律状态",
        "[GPL-3.0-only 正文](LICENSE)",
        "测试覆盖尚不全面",
        "不是正式 Release",
    ):
        if required not in readme:
            violations.append(Violation("README.md", f"missing product/Preview truth: {required}"))

    readme_en = _read(repository, "README_EN.md")
    for required in (
        "[中文](README.md)",
        "## Core advantages",
        "## Typical scenarios",
        "## Capability overview",
        "## Product experience",
        "## Preview status and test boundaries",
        "## Architecture",
        "## Repository layout",
        "## Common commands",
        "## Physical testing and private YAML",
        "## Data and privacy",
        "## Formal release and legal status",
        "[GPL-3.0-only license text](LICENSE)",
        "test coverage is not yet",
        "not a formal Release",
    ):
        if required not in readme_en:
            violations.append(Violation("README_EN.md", f"missing product/Preview truth: {required}"))

    strings = _read(repository, "ui/flutter/lib/app_strings.dart")
    shell = _read(repository, "ui/flutter/lib/home/home_shell.dart")
    app = _read(repository, "ui/flutter/lib/app/netpilot_app.dart")
    theme = _read(repository, "ui/flutter/lib/app/netpilot_theme.dart")
    main = _read(repository, "ui/flutter/lib/main.dart")
    presenter = _read(repository, "ui/flutter/lib/home/home_page_presenter.dart")
    if "测试覆盖仍不全面" not in strings or "previewStageNotice" not in strings:
        violations.append(Violation("ui/flutter/lib/app_strings.dart", "in-app Preview warning is missing"))
    if "homePreviewBadgeSemanticsIdentifier" not in shell or "previewLabel" not in shell:
        violations.append(Violation("ui/flutter/lib/home/home_shell.dart", "visible Preview badge is missing"))
    if "openSourceLicenses" not in strings or "GPL-3.0-only" not in strings:
        violations.append(Violation("ui/flutter/lib/app_strings.dart", "in-app license disclosure is missing"))
    for required in (
        "theme: NetPilotTheme.data()",
        "themeMode: ThemeMode.light",
    ):
        if required not in app:
            violations.append(
                Violation(
                    "ui/flutter/lib/app/netpilot_app.dart",
                    f"single product theme contract is missing: {required}",
                )
            )
    if "darkTheme:" in app or "ThemeMode.system" in app or "ThemeMode.dark" in app:
        violations.append(
            Violation(
                "ui/flutter/lib/app/netpilot_app.dart",
                "day/night or system theme switching is outside the product contract",
            )
        )
    for required in (
        "abstract final class NetPilotTheme",
        "static const Color brand",
        "static const double minimumTouchTarget = 48",
    ):
        if required not in theme:
            violations.append(
                Violation(
                    "ui/flutter/lib/app/netpilot_theme.dart",
                    f"single-theme design token is missing: {required}",
                )
            )
    if "enableDevelopmentSampleProfile: true" in main:
        violations.append(
            Violation(
                "ui/flutter/lib/main.dart",
                "production entry enables the fake development Profile action",
            )
        )
    if "onLoadSample: controller.loadSampleProfile" in presenter:
        violations.append(
            Violation(
                "ui/flutter/lib/home/home_page_presenter.dart",
                "product Profile workspace exposes the fake sample without test-only gating",
            )
        )
    pubspec = _read(repository, "ui/flutter/pubspec.yaml")
    if "assets/legal/" not in pubspec:
        violations.append(Violation("ui/flutter/pubspec.yaml", "Flutter legal assets are not declared"))

    android_strings = _read(repository, "ui/flutter/android/app/src/main/res/values/strings.xml")
    android_strings_zh = _read(
        repository,
        "ui/flutter/android/app/src/main/res/values-zh-rCN/strings.xml",
    )
    launcher_label = '<string name="app_name">NetPilot</string>'
    if launcher_label not in android_strings or launcher_label not in android_strings_zh:
        violations.append(
            Violation("ui/flutter/android/app/src/main/res", "launcher label is not the concise product name")
        )
    for verifier in (
        "scripts/assert_android_debug_apk.py",
        "scripts/assert_android_release.py",
    ):
        verifier_source = _read(repository, verifier)
        if "verify_android_legal_assets(args.apk)" not in verifier_source:
            violations.append(Violation(verifier, "APK verifier omits required legal assets"))

    return violations


def main() -> int:
    violations = check()
    if violations:
        print("repository_hygiene_status=failed", file=sys.stderr)
        for violation in violations:
            print(violation.render(), file=sys.stderr)
        return 1
    print("repository_hygiene_status=passed")
    print(f"repository_hygiene_document_count={len(EXPECTED_DOCS)}")
    print("repository_hygiene_private_yaml=external_only")
    print("repository_hygiene_release_stage=preview")
    return 0


if __name__ == "__main__":
    raise SystemExit(main())
