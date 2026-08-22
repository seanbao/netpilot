# Core raw transfer observation binary fixture

This request/response pair is exported by the real Core executor in
`TestExecutorTransferObservationBinaryRoundTripAndInvalidIsolation`. It contains
one valid raw transfer and one malformed companion; Core accepts the first and
ignores the second. Kotlin and Dart decode the same captured bytes and check
exact nanoseconds, counters, native owner and uint64 attempt identity.

The input byte counters are a controlled protocol fixture. This does not prove
a real download, target-event admission, path quality or Android VPN behavior.
Regenerate into an empty directory with `NETPILOT_TRANSFER_FIXTURE_DIR` while
running that Go test, then copy the passed capture and update provenance.
