# Scoped persistent repair over DIRECT

These seven request/response pairs come from a single execution of
`TestPersistentProxyToDirectSaveUseAndReturnToOriginalRule` in `mobile/mihomo`.
The native test runs its TLS origin and failing proxy inside a loopback-only
Linux network namespace. It reads the empty collection, previews and saves a
repair, checks installation and actual socket use, and revokes the repair.
It also verifies that the next connection returns to the original proxy.

The Flutter journey reads the original protobuf messages and checks each UI
mutation against its captured command and receipt. It checks the recorded
descriptor and reuses the Execute bodies in the test client. Set
`NETPILOT_SCOPED_PERSISTENT_NATIVE_EXPORT_DIR` to a fresh directory when running
the Go test with the `netpilot_verification_lab` tag to collect another run.
