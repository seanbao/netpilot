# NetPilot Preview Privacy Notice

> NetPilot’s distribution channel is GitHub Releases. This notice describes the current Preview.
> A formal release still requires the maintainer identity, contact channel, effective date,
> retention commitments, user-rights process and any applicable jurisdiction-specific information.

## Product boundary

NetPilot manages a user-provided Clash/mihomo profile on Android. The current source does not define
a NetPilot cloud account, advertising SDK, analytics SDK, or NetPilot-operated telemetry endpoint.
This does not mean the app is offline: its core purpose is to route user traffic to endpoints chosen
by the imported profile and user policy.

## Data stored on the device

NetPilot may write the following to App-private storage:

- imported Profile content and source-name metadata;
- policy, RuleOverlay, path-health, and RoutePlan state;
- Android tunnel command/effect and recovery state;
- bounded connection observations, metric samples, runtime changes, and diagnostic state;
- UI language and product preferences.

Android backup is disabled for the application. Uninstalling the app or clearing its storage uses
Android's platform behavior to remove App-private state. Product actions can delete Profiles or
clear retained diagnostic data within their documented scope.

## Network data flows

Depending on the imported profile and user actions, data may leave the device through:

- ordinary VPN traffic to the destinations requested by the user's applications;
- DNS resolvers configured by the Profile or current Android network;
- proxy nodes, proxy providers, and rule providers declared by the Profile;
- user-initiated or automatic path probes to the selected probe URL;
- remote enterprise or self-managed services selected by the user.

NetPilot's default probe URL is a connectivity-check endpoint and can be changed by the user.
Candidate-probe success does not prove that browser traffic, Android routing, TUN, or DNS is usable.

## Diagnostics and exports

Ordinary screens omit node secrets and subscription credentials. Diagnostic summaries reduce the
amount of connection detail; full diagnostics may contain hostnames, timing, path, device, network,
and runtime context. Redaction reduces exposure but is not anonymization.

Custom routing paths receive aliases within each report. Profile source names
and custom probe expectations are withheld.

Export occurs only after a user action through Android's document provider. Once exported or shared,
the file is outside App-private storage and is controlled by the selected provider and recipient.
Review exported diagnostics before sharing them.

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
