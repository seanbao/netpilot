# Contributing to NetPilot

NetPilot is currently a Preview project. Contributions must preserve its Android-first product
scope, Ubuntu amd64 and Windows x64 Desktop Previews, explicit evidence boundaries, and `GPL-3.0-only` licensing.

## Licensing

By submitting a contribution, you represent that you have the right to contribute it and agree
that the contribution is licensed under `GPL-3.0-only`, unless the file is clearly identified as
third-party material under another compatible license.

Do not copy code, documentation, media, fixtures, protocol data, or generated artifacts without
recording their source, version, copyright, license, and modification status. Do not replace or
remove upstream notices.

Before accepting contributions from employees, contractors, or organizations, confirm that the
contributor has the necessary authority. A future commercial dual-license model would require a
separate contributor agreement and is not implied by this document.

## Change requirements

- Keep ordinary UI simple and advanced controls on the same Core-owned behavior model.
- Preserve imported Clash/mihomo static-rule boundaries.
- Keep route selection inside the canonical Core/RoutePlan path.
- Bind Android results to exact source, artifact, fixture, device, and run identity.
- Add focused tests and run `make verify-local` after the final source change.
- Update current product, architecture, verification, privacy, and third-party documentation when
  their contracts change.

For `make verify-local`, prepare the Linux toolchain layout and offline caches described in the [development environment](README_EN.md#development-environment). For desktop changes, exercise the daemon, the Flutter bundle and the platform runner. Build the Ubuntu `.deb` with `make desktop-deb-linux` and review the Polkit helper, TUN launcher and install/remove hooks. On native Windows x64, `.\scripts\package_desktop_windows.ps1 -BuildInstaller` builds the ZIP and Program Files installer. Record the Wintun and bundled MSVC runtime versions and hashes. Report host tests, package checks and native installation or networking tests separately. Formal signing and release acceptance remain open.

## Repository hygiene

Never submit private YAML, credentials, signing material, diagnostics containing user data, APKs,
AARs, test databases, local evidence, or generated build caches. Run:

```bash
python3 scripts/check_repository_hygiene.py
```

The embedded Mihomo fork is governed by `third_party/mihomo/NETPILOT_PATCH.md`; modifications there
must preserve its upstream identity, GPL license, notices, and targeted regression tests.

