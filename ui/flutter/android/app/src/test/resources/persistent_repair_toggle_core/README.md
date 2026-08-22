# Persistent repair disable/resume wire fixtures

These 27 real request/response pairs come from
`TestPersistentRepairToggleBinaryCoreNativeHTTPAndRevocation`. The test joins the
actual Core journal and native TCP handler: initial repair, disable, original-path
TLS failure on a new request, resume, full HTTP body on the saved path, and revoke.
Scope and original priority are retained; each resume uses a new activation revision.

The input is a controlled local pipe/CONNECT/TLS fixture, not Android TUN or public
download evidence. Core journal storage in this pipeline is memory-backed. Private
Android intent-file restart is tested independently with these exact commands.

Regenerate into a fresh directory with `NETPILOT_PERSISTENT_REPAIR_TOGGLE_FIXTURE_DIR`.
After the test passes, copy the captured bytes and update `provenance.json`. Do not
edit binary fields or timestamps. Kotlin and Dart consume the messages independently.
