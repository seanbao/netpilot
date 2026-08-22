# Core temporary route wire fixtures

These 13 request/response pairs were exported by the real Go Core/native control pipeline in
`mobile/mihomo/temporary_target_control_test.go`. They cover preview, apply and exact replay,
journal query, pending installation, confirmed installation, pending revocation, confirmed
removal, and unavailable native observation. The test uses a controlled TUN and admitted
observations; these files are not real-network or Android-device proof.

The current schema fingerprint, producer evidence, and unedited capture hashes are recorded in `provenance.json`.
Android validates every pair through its binary Core adapter. Dart checks the actual mutation
fingerprints and compact query results. Timestamps and immutable identities are retained as
historical fixtures; no replay against a live runtime is permitted by these tests.

Regenerate into an empty directory using `NETPILOT_TEMPORARY_ROUTE_FIXTURE_DIR` while running
`TestCatalogPipelineRealCoreControlInstallsConcreteRulesWithRejectDefault`. Review both consumers
when replacing fixtures. Production code does not read this environment variable or these files.
