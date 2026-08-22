# Restored repair inputs: Core SQLite binary fixtures

These 17 request/response pairs are emitted by
`TestProfileRepairInputBinaryRestorePaginationDeleteAndSQLiteReopen` in
`internal/controlv1/profile_repair_input_operations_test.go`.

The producer exports a real profile, adds ten valid portable editing inputs,
then previews and applies the backup through the actual Core protocol and
SQLite transaction. It reads two revision-bound pages, deletes one input,
closes and reopens the SQLite owner, queries and replays the original command,
and rejects unfenced pagination and stale delete/restore confirmations.

Portable editing inputs contain no network observations or execution grants.
These fixtures establish Core transaction and Android/Dart transport behavior;
they do not prove Android VPN routing, process recovery, or download recovery.
Android intent-file recovery is tested separately with the exact delete command.

Regenerate into a fresh directory using `NETPILOT_REPAIR_INPUT_FIXTURE_DIR` and
the named Go test with `CGO_ENABLED=1`. Only copy the actual bytes after success.
Keep the producing source hashes, log, schema identity, and byte hashes in
`provenance.json`. Do not edit binary timestamps, identities, or results.
