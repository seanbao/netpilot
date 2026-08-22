# Owned physical fair20 peer

This test tool starts only generated targetlab DNS, HTTPS and restricted CONNECT
endpoints. It does not install addresses, configure forwarding, calibrate paths,
access Android, run business requests, or claim reachability or acceptance.
Its control is bounded JSON lines on stdin; no control socket is opened.

`-pair-id`, `-listen-ip`, `-advertise-ip` and a fresh absolute `-out` are required
for new material. `-origin-ip` identifies the actual receiving local socket and
is required for a wildcard listener. The advertised positive target must be a
nonlocal IPv4 address. Private receiving addresses behind explicit NAT are
allowed. `-proxy-advertise-ip` and `-dns-advertise-ip` may be LAN addresses.

Public business/calibration HTTPS and refusal ports must be explicit when the
advertised target differs from its receiving origin. Forwarded numeric ports
must remain unchanged; this tool performs no NAT/router changes. Proxy/DNS
ports must likewise be explicit when their addresses differ from the origin.
Without NAT, zero ports can be bound ephemerally and then frozen in the actual
manifest before any measured arm. Private backends remain on loopback.

Physical DNS answers retain the original one-second TTL when no option is
provided. For a new stable-positive learning experiment, explicitly choose
`-dns-answer-ttl-seconds 60` (allowed range1–60) before preparing material. The
choice is part of both the public plan and manifest; prepared starts reject
overrides. Keep the one-second case for expiry coverage. This fixture option
does not change product cache, permission or observation deadlines.

The lifetime is explicit `-lifetime` in `(0,5h]`, defaulting to15minutes. Stdin EOF,
`close`, a signal, or expiry closes only this process's owned Lab. A successful
close requires known-zero active connections and terminated stdin processing.

## Offline preparation for a sequential full batch

Use `-prepare-only` plus all8 nonzero endpoint ports to create one pair's material
without listeners. Outputs are `manifest.json`, `peer.json`, `plan.json`, and the
separate private `owned-leaf-key.pem`. The directory is0700 and every file0600.
JSON/manifest/stdout exports never contain private key material. Keep the key in
that exact owned directory and exclude it from public evidence/sharing.

All60 pairs may be prepared before measurement with the same fixed port roles.
Start only the next pair after the previous exact peer's CLOSE and cleanup are
confirmed. Reuse with these flags:

```text
-plan <prepared-directory>/plan.json
-private-key <prepared-directory>/owned-leaf-key.pem
-expected-manifest-sha256 <previously-frozen64hex-hash>
-out <fresh-runtime-directory>
-lifetime <bounded-duration>
```

Prepared starts reject address/port overrides, retain the same CA/leaf, and
compare the actual listener manifest bytes with the frozen expected bytes before
publishing READY. They do not regenerate material. Keep one peer alive across
all three Android arms of that pair. Public key material alone cannot recreate
the private plan.

## Control protocol

Startup emits one small JSON object with `event:"ready"`, `pair_id`, actual
process identity, `manifest`/`peer` relative paths and the exact manifest hash.
Offline preparation instead emits `event:"prepared",listeners_started:false`.

```json
{"command":"snapshot","name":"health-0123456789abcdef-001","request_id":"health-001"}
{"command":"close","request_id":"close-001"}
```

`request_id` is optional and otherwise assigned `cmd-000001` style identities.
Snapshot names match `[a-z][a-z0-9-]{0,95}`. A snapshot writes the fresh immutable
`snapshot-<name>.json` and emits its relative `file`, counts, request ID and
sequence. Reusing a name yields a rejection and never overwrites evidence.
For polling, use unique snapshot names, retain early snapshots, and stage only
the original arrays from a qualified snapshot. The Python controller may add an
Android arm ID to a separate outer envelope; it must preserve source/proxy rows.

Each snapshot/final bundle has `schema_version:1`, `pair_id`,
`manifest_sha256`, `source_receipts`, `proxy_receipts`, snapshot times and a
read-only owned resource observation. Snapshot never triggers traffic.
Close atomically exports `final-receipts.json` and `cleanup.json`, then emits
`event:"closed"`. Unknown termination or missing evidence stays unknown and
returns failure. All exports refuse preexisting file names.

Source-only tests are in `physical_pair_fixture_test.go` and `main_test.go`.
Compilation, live controlled calibration, phone transport, final resource and
formal fair20 audit remain separate verification layers.

## Existing runner over SSH

`run_android_scoped_authority_fair20.py` retains the local-peer path and offers
one explicit `ssh-exec-v1` transport. Supply all five additional options:

```text
--peer-ssh-host tester@peer.example.test
--peer-remote-root <absolute-remote-parent>/netpilot-fair20-<global16hex-run-id>
--peer-known-hosts <already-verified-known-hosts-file>
--remote-peer-binary <already-built-Linux-peer-for-the-remote-architecture>
--remote-peer-build-provenance <retained-original-build-json>
```

The existing `--peer-binary` remains the local executable used for offline
preparation. Local and remote build bytes may differ by architecture. The
remote host needs Python3, and must already own the declared receiving address
and expose the explicitly frozen eight role ports. This transport does not
change networking, firewall rules, existing services, APKs or VPN permissions.
SSH uses strict host checking, no PTY, no connection retry and no multiplexed
connection. The selected host must already be authorized and trusted.

Build provenance is an original `netpilot.fair20-peer-build.v1` JSON receipt with
`artifact_sha256`, equal `source_before_sha256`/`source_after_sha256`, `goos` set
to `linux`, matching `goarch` (`amd64` or `arm64`), `go_version`, the actual build
`argv` array and `exit_code:0`. The adapter checks the retained executable's
SHA and ELF architecture; it does not build or manufacture this receipt.

In full mode the runner prepares all60 independent plans before dispatch,
uploads their exact plan/key/manifest bytes into a fresh0700 run root, and
checks0600 material. Private key contents stay out of control/public exports.
Prepared starts use the existing peer unchanged via SSH `exec`, with JSON
commands over stdin. Local SSH process identity and remote READY/peer process
identity are recorded separately. Raw remote `/proc` stat before/after,
startticks, host boot and executable SHA bind the remote producer; its PID is
never changed to the local SSH PID.

Every raw snapshot is downloaded, hash checked and archived before staging an
Android health envelope. Close is sent once. Original SSH exit0, unchanged
final receipts, known-zero close and remote process termination must precede
deleting that exact pair's uploaded material/runtime files. Only then may the
next frozen peer become READY, before the old pair's Android receipt wait is
released. After all pairs, the owned binary and empty remote run root are
removed. The independent verifier rechecks raw operations and this ordering.

Preparation/upload failures retain the exact root, request and partial outputs
for inspection. Unknown close observations reuse the same handle and never
resend close. Unknown deletion is inspected read-only and stops further peers,
even if absence is subsequently observed; an uncertain original operation is
not promoted to a successful batch. The operator must inspect and finish any
remaining owned remote cleanup after failed/partial runs.

The Android runner checks the original one-test JUnit result even when ADB
exits0. Failed, skipped and zero-test runs retain their failure and available
final checkpoints, then close the same peer; they cannot enter the successful
batch finish path. `--dns-answer-ttl-seconds` forwards only an explicitly chosen
TTL to each offline peer preparation; omission retains the existing behavior.

The existing health15s, pair-receipt60s and producer-close5s budgets are unchanged;
uploads occur before measurement. SSH/fetch time is separate from producer
close elapsed time. A remote physical smoke and then a full batch are still
required. Current Android `verifyHealth` and independent `health()` additionally
assume source receipt wall time falls within the Android arm window. This
adapter preserves producer timestamps and does not solve clock skew; that
existing Android assumption must be reviewed separately before claiming
unsynchronized-host support. IPv6, QUIC, E4e, energy and whole Goal acceptance
remain outside this IPv4 E1/E2/E3 transport matrix.
