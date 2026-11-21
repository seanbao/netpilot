# NetPilot Preview Privacy Notice

> NetPilot’s distribution channel is GitHub Releases. This notice describes the current Preview.
> A formal release still requires the maintainer identity, contact channel, effective date,
> retention commitments, user-rights process and any applicable jurisdiction-specific information.

## Product boundary

NetPilot manages user-provided profiles locally on Android, Ubuntu Linux and Windows.
The Preview has no NetPilot cloud account, advertising SDK, analytics SDK or NetPilot telemetry service.
Routing, subscription checks and probes contact network endpoints as described below.

## Data stored on the device

NetPilot keeps the following data in Android app-private storage or in the desktop user’s account:

- imported Profile content and source-name metadata;
- policy, RuleOverlay, path-health, and RoutePlan state;
- Android tunnel command/effect and recovery state;
- bounded connection observations, metric samples, runtime changes, and diagnostic state;
- UI language and product preferences.

On Linux, the daemon stores data in `$XDG_DATA_HOME/netpilot` (normally `~/.local/share/netpilot`) and proxy settings in `$XDG_CONFIG_HOME/netpilot` (normally `~/.config/netpilot`). Windows uses `%LOCALAPPDATA%\NetPilot`. The Ubuntu package records a per-user TUN grant under `/var/lib/netpilot/tun-authorized-uids` when an administrator approves it.

Android backup is disabled for the application. Uninstalling the app or clearing its storage uses
Android's platform behavior to remove App-private state. Product actions can delete Profiles or
clear retained diagnostic data within their documented scope.

## Network data flows

Depending on the imported profile and user actions, data may leave the device through:

- ordinary VPN traffic to the destinations requested by the user's applications;
- DNS resolvers supplied by the profile or operating system;
- proxy nodes, proxy providers, and rule providers declared by the Profile;
- user-initiated or automatic path probes to the selected probe URL;
- subscription downloads and opt-in Android periodic checks of public HTTPS subscriptions. Trusted LAN sources are checked manually;
- remote services selected by the user.

With LAN sharing enabled, other devices on the eligible local network can send inbound HTTP or SOCKS5 connections through NetPilot. The connection QR gives those devices the proxy address and port. Enable sharing only on a network whose clients you trust.

NetPilot's default probe URL is a connectivity-check endpoint and can be changed by the user.
Candidate-probe success does not prove that browser traffic, Android routing, TUN, or DNS is usable.

## Subscription links and QR codes

On Android you can scan a subscription QR with the camera or select an image from the gallery. The app reads the link for review before you download the profile. Android file and text shares and supported subscription links can also open the import form. Opening an empty subscription form may read clipboard text to suggest a copied link. Selecting the suggestion fills the form. Downloading requires a separate action.

If you choose to display a subscription QR or copy its URL, it contains the full address, which can include an access token. Anyone who scans or receives it may be able to retrieve the subscription. Share it only with a trusted recipient.

## Diagnostics and exports

Ordinary screens omit node secrets and subscription credentials. Diagnostic summaries reduce the
amount of connection detail; full diagnostics may contain hostnames, timing, path, device, network,
and runtime context. Redaction reduces exposure but is not anonymization.

Custom routing paths receive aliases within each report. Profile source names
and custom probe expectations are withheld.

On Android you choose a document provider for exports. On desktop you choose a destination in the file-save dialog. A saved file is accessible according to the destination’s permissions and sync settings.

Raw YAML exports and profile backups are unencrypted and can contain node credentials. A backup also includes policies, rule overrides and app VPN scope. It excludes the subscription URL and connection history. Review diagnostic summaries locally and redact identifying details before posting a public issue.

## Private test data

Real test YAML is not repository source. Physical-device gates require an explicit ignored external
file through `NETPILOT_PRIVATE_YAML`; normal builds and the production APK must not contain it.

## Permissions and platform services

The Android app uses network access, network-state access, foreground-service support, notification
permission where required, boot recovery, and the system VPN service. Quick Settings is optional.
Permissions and system callbacks are used for the local VPN lifecycle and diagnostics described
above.

## Preview limitations

The privacy and dependency audit is not complete. Formal release remains blocked on a complete
SBOM, final third-party notices, a supported-device matrix, and accurate privacy and support
information for GitHub Releases.
