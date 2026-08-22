# Persistent repair scope draft documents

These two binary `RuleDraftDocument` messages are exported by the actual Dart
draft codec in `test/persistent_repair_draft_test.dart`. They contain raw editable
text and distinct conditional-write identities for the same profile and target.
They contain no runtime observation, comparison, preview, acknowledgement or
mutation authority. Do not hand-edit the binary files.

From `ui/flutter`, run the test with `NETPILOT_REPAIR_DRAFT_FIXTURE_DIR` pointing to
a fresh output directory. After a successful run, copy the two documents here and
refresh `provenance.json`. `AndroidPersistentRepairDraftStoreTest` consumes these
exact bytes through the production private file store, including reopen, identical
retry, competing-write rejection and conditional deletion beside an ordinary draft.

This demonstrates the Dart document / Android file boundary on the host. It is not
Android process-restart, VPN, Core repair execution or business-download evidence.
