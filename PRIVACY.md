# NetPilot Privacy Notice (Preview)

> NetPilot is a local-first open-source VPN and proxy client distributed in **Preview** via GitHub Releases.

## Local-Only Design

NetPilot manages user-supplied Clash / Mihomo profiles locally on Android, Ubuntu Linux, and Windows.

- **No NetPilot cloud account** or remote sync service;
- **No advertising SDK, analytics SDK, or background telemetry** reporting to NetPilot;
- **No bundled proxy nodes or subscription services** — all network endpoints come from the profile or URLs you configure.

## Data Stored on Your Device

NetPilot stores operational data strictly inside Android app-private storage (with Android cloud auto-backup disabled) or your local desktop user directory:

- Imported profile YAML content, subscription metadata, and up to five local profile versions;
- Routing policy settings, scoped smart-routing permissions, rule overlays, and local drafts;
- Tunnel lifecycle/recovery state and bounded recent connection observations, path-health samples, and diagnostic records;
- UI language and local app preferences.

Desktop paths:
- **Linux**: `$XDG_DATA_HOME/netpilot` (`~/.local/share/netpilot`) and `$XDG_CONFIG_HOME/netpilot` (`~/.config/netpilot`); optional administrator-approved per-user TUN grants are recorded in `/var/lib/netpilot/tun-authorized-uids`.
- **Windows**: `%LOCALAPPDATA%\NetPilot`.

Uninstalling the app or clearing app storage removes app-private data on Android. Within the app, you can delete profiles, revoke permissions, or clear retained diagnostic observations at any time.

## Network Activity

Depending on your imported profile and explicit actions, network traffic leaves your device only toward endpoints you or your profile select:

- Application traffic routed through `DIRECT` or your configured proxy nodes;
- DNS resolvers configured in your profile or provided by the operating system;
- Proxy providers and rule providers declared in your YAML profile;
- Connectivity probe URLs when running candidate probes or user-initiated **Access Check** runs;
- Subscription HTTPS URLs during manual downloads or opt-in periodic checks for public HTTPS sources (trusted LAN HTTPS sources are checked manually only).

When **LAN sharing** is enabled by you, devices on your local network can connect to NetPilot's local HTTP / SOCKS5 proxy port shown in the connection QR code. Enable LAN sharing only on networks you trust.

## Subscriptions, Backups, and Diagnostic Exports

- **Clipboard & QR codes**: The subscription form reads clipboard contents only when you tap paste. Camera/gallery QR scanning previews the decoded link before fetching. Sharing a subscription QR code exposes the full subscription URL (including any token), so share it only with trusted devices.
- **Backups & raw YAML exports**: Exported YAML files and profile backups are unencrypted and may contain proxy credentials, policies, rule overlays, and per-app VPN scope (subscription URLs and runtime connection history are excluded from backups).
- **Diagnostic exports**: Everyday UI screens hide node secrets and subscription tokens. Summary diagnostic exports omit per-connection hostnames and target details, whereas full diagnostic exports may include hostnames, timing, path names, and network context. Always review and redact sensitive identifiers locally before sharing any diagnostic export publicly.

## Android Permissions

The Android client requests standard permissions solely to operate the local VPN lifecycle and user-selected features: `VpnService`, internet and network-state access, foreground service execution, optional notifications, boot/process recovery, Quick Settings tile integration, and optional camera access when scanning QR codes.
