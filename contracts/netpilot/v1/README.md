# NetPilot Bridge Contract (`netpilot/v1`)

[中文主文档](../../../README.md) · [English README](../../../README_EN.md) · [系统架构](../../../docs/architecture.md)

`contracts/netpilot/v1/` is the language-neutral protocol source of truth connecting the Flutter UI, platform hosts (Android & Desktop Daemon), and Go Core. All production profile reads/mutations, mutation recovery, tunnel-artifact projections, scoped smart-routing grants, runtime telemetry, UI preferences, and host diagnostics travel over typed binary **`netpilot/control.v1`** Protobuf messages.

---

## 1. Wire Transport & Host Framing

- **Android in-process bridge**: Uses a single raw binary request/reply platform channel named `netpilot/control.v1`. Every request is one serialized `RequestEnvelope` and every reply is one serialized `ResponseEnvelope`—there is no JSON payload, method-name side channel, or secondary framing wrapper.
  - Requests move from Flutter's background isolate queue into a bounded asynchronous Android coordinator with isolated lanes for provider execution, fast-path negotiation/cancellation, and deadlines so a slow provider can never stall the platform queue.
  - Host bindings declare required and optional operations in `ui/flutter/lib/platform/android/android_control_v1_host_binding.dart` (e.g., `OPERATION_GET_HOST_DIAGNOSTICS` / `OP218` is required; `OPERATION_SET_SELECTOR_GROUP_SELECTION` is optional). Tombstones, host-internal operations, and unimplemented `DeferredOperation*` stubs are never advertised as enabled.
  - Because no enabled operation is cooperatively cancellable, `CancelResponse` truthfully reports only `already_completed`, `not_found`, or `not_cancellable`.
- **Desktop local IPC (`netpilot-desktopd`)**: Carries the exact same binary `RequestEnvelope` / `ResponseEnvelope` messages over peer-verified Unix Domain Sockets on Linux and authenticated loopback TCP on Windows. After the connection mode byte (`C`), frames use a 4-byte big-endian length prefix followed by the serialized envelope; push events use a separate stream connection.

---

## 2. Core Envelope & State Invariants

Every host and client must enforce these semantic invariants in addition to Protobuf wire decoding:

1. **Envelope completeness**: Every call uses `RequestEnvelope` / `ResponseEnvelope` with mandatory `protocol_version`, `schema_fingerprint`, `request_id`, and exactly one request/response `oneof` branch (whose enum number matches the `oneof` field tag—enforced by Go contract tests). Replies echo `request_id` and the negotiated `schema_fingerprint`.
2. **Deadlines, mutations, and trace context**: All non-negotiation requests require an explicit deadline. Every state-changing request requires a `MutationRef` (transport `request_id` values are never mutation identities). Optional `trace_context` must conform to canonical W3C `traceparent` v00 (non-zero trace/span IDs) and `tracestate` bounds (≤ 32 members / ≤ 512 chars); malformed trace headers are rejected rather than silently stripped.
3. **Structured errors**: Business and platform failures return `StructuredError`; transport exceptions are reserved strictly for an unusable channel.
4. **Core `StateVersion` vs. Tunnel generation**:
   - Core business state uses `StateVersion{lineage, generation}`. Versions are comparable only within the same canonical `s1:` lineage; equal numeric generations across different lineages are unrelated and fail closed.
   - `TunnelSessionExpectation` selects `absent`, `session`, or read-only `corrupt`, separating Host-durable lifecycle intent (generation + CAS revision) from volatile process-local runtime fields.
   - `TunnelLifecycleSnapshot.artifact_apply` is the sole authority for desired vs. applied native artifact provenance, carrying complete Core `StateVersion` witnesses rather than profile-local counters.
   - Runtime monitor lifecycle exposes typed `new` / `starting` / `connected` / `failed` / `stopped` states; `GET_TUNNEL_STATUS` never embeds platform diagnostics (`GET_HOST_DIAGNOSTICS` / `OP218` queries device, battery, looper, and `AndroidApplicationExitInfo` independently).

---

## 3. Durable Mutation Journal & Canonical Payload Fingerprint

### 3.1 Canonical Payload Fingerprinting

`MutationRef` binds the target operation, `payload_fingerprint`, creation/expiry timestamps, and a 128-bit non-zero random nonce. `MutationRef.payload_fingerprint` is `sha256:` followed by the lowercase SHA-256 of the operation's **canonical typed JSON request** (excluding the outer envelope and `MutationRef` so transport retries preserve payload identity, and avoiding non-deterministic Protobuf wire field ordering):

- Object keys use Protobuf source field names sorted lexically at every nesting level, with zero insignificant whitespace.
- Fields without Protobuf presence and empty repeated fields are omitted; presence-aware scalars are emitted even when equal to default values; repeated elements keep wire order; enums use Protobuf symbol names.
- Strings use UTF-8 JSON escaping with lowercase `\u` escapes for `<`, `>`, `&`, `U+2028`, and `U+2029` (unpaired UTF-16 surrogates map to `U+FFFD`).

Go, Dart, and Android JVM test suites validate this exact recursive encoder against shared canonical fixtures.

### 3.2 Journal Recovery & Post-Commit Hydration

- Profile and runtime writes commit through Go Core's single SQLite mutation journal (`QUERY_MUTATION` resumes reserved/running Core mutations; `LIST_MUTATIONS` pages a snapshot fenced by filter, `StateVersion`, and dedupe floor, invalidated on any subsequent Core write).
- After `.prev` database recovery creates a fresh Core lineage, public receipts are re-attested with the current witness version without rewriting private historical reservation versions.
- `PREPARE_TUNNEL_ARTIFACT` is a pure read-only snapshot projection (no `MutationRef`, no state write). After any commit, Dart hydrates UI state exclusively through read-only queries—if hydration fails, recovery retries only the reads and never re-submits the mutation.
- `startup_self_test_disabled` (optional field 7 of `UiPreferences` and `UpdateUiPreferencesRequest`) only controls automatic connectivity checks. Omitted patches leave it unchanged. Explicit false enables the checks. Earlier snapshots default to enabled.
- `LoadUiPreferences` maps to `UiPreferencesView` (intentionally excluding Core-owned profile IDs or YAML bodies; `profile_introduction_sha256` tracks pending onboarding guides via a 64-hex digest).

---

## 4. Reserved Lanes & Key Subsystem Contracts

### 4.1 Reserved Host Control Lane (`reserved_host_control_v1`)

Android hosts with the complete durable state provider advertise `reserved_host_control_v1`, reserving **two dedicated execution permits** outside `limits.max_in_flight_requests`:

- **1 exclusive permit** for `STOP_TUNNEL`;
- **1 shared permit** for `GET_HOST_SNAPSHOT` and `QUERY_HOST_COMMAND`.

Each reserved client lane admits one active call plus one queued caller (overflow returns retryable locally without sending an envelope), ensuring stalled ordinary operations can never block disconnecting the VPN.

### 4.2 Scoped Smart-Routing Grants (`OP157–OP161`)

- **`OP157` (`ReadEnhancementGrantChoices`)**: Reads bounded (`1–128`) proxy-group, rule-ordinal, or observed-target choices from the trusted in-process native catalog, fenced by expected profile, state, configuration, artifact, and owner references. Reuses a valid retained catalog across pagination so paging never retires active scoped actors.
- **`OP158` (`PreviewEnhancementGrant`)**: Reviews one group name, native rule occurrence ordinal (0-based), or exact target + `observation_ref` from `OP157`. Every permission boolean must be explicitly supplied (`all_rules` wildcards are rejected).
- **`OP159` / `OP160` (`Confirm` / `Revoke`)**: Commit or revoke via private review ID/hash and exact slot/collection CAS under a durable `MutationRef`. Revocation immediately invalidates the active execution lease; persisted consents across process restarts require fresh native CAS, lineage, and `RULESET` provider-proof revalidation before issuing a short execution lease.
- **`OP161` (`ReadEnhancementGrants`)**: Reports desired slots and provenance (`desired_state=active` indicates saved intent, distinct from live native installation or measured speedup).

### 4.3 Live Selector Overrides (`OP166–OP167`) & Subscription Checks (`OP228`)

- **Selector overrides (`OP110` / `OP130` / `OP166` / `OP167`)**: Core compiles `profile.store-selected: false` and persists group selections in SQLite via `OP166` (fenced by editable `configuration_revision`, control revision, and `MutationRef`), applying live session changes when profile and session match while leaving active socket closure as an explicit separate choice. `OP167` reads live groups and active selections.
- **Background subscription check opt-in (`OP228`)**: Host-local idempotent read/write keyed by saved profile ID, URL digest, and immutable source ID (no Core `MutationRef`; excludes raw URLs, tokens, and YAML payloads).

### 4.4 Runtime Observations, Target Cache & Rule Draft Catalog

- **Observation & route review (`OP117`, `OP118`, `OP123`, `LIST_RUNTIME_OBSERVATIONS`)**: The runtime monitor acknowledges exact observation versions accepted by `OP118` before refreshing plans (`OP123`, supporting single-host or up to 16 batch `additional_hosts` evaluated atomically against one snapshot) or reporting metrics (`OP117`). `LIST_RUNTIME_OBSERVATIONS` pages a frozen Core-owned window via bounded bearer continuation tokens.
- **Per-connection routing evidence**. `RuntimeRouteDecision.selection_detail` (12) identifies the reason captured at selection time. Only the matching final branch can retain it. Unrecognized or missing detail is treated as unavailable. `prior_delivery_gap_ms` (13) is a historical timing bound for `RECENT` and `HISTORY` only. Zero means unavailable. Neither field grants permission, updates rankings or measures time saved on the current request. `direct_candidate` records eligibility and `direct_raced` records actual participation.
- **Target cache paging (`READ_RUNTIME_ENHANCEMENT_TARGET_CACHE`)**: Accepts either `first` or an opaque `page_token` (≤ 8 list rows or ≤ 2 exact-target rows per page, ≤ 60 KiB reply, backed by a 2-minute process-local store capped at 32 snapshots / 32 MiB / 4,096 rows). Read tokens carry zero mutation authority.
- **Local rule draft metadata catalog (`ReadRuleDraftRequest`)**: Global metadata listing requires explicit `all_profiles_metadata = true` with empty `profile_id` and absent `rule_id`, returning metadata only (≤ 256 entries total, ≤ 16 per profile, ≤ 1 MiB). Ordinary single-profile reads return ≤ 16 bounded 48 KiB draft bodies; conditional deletion binds `expected_write_id`, preserving orphan drafts for inspection or copy after profile deletion.

---

## 5. Deterministic Descriptors, Codegen & Fixtures

### 5.1 Schema Fingerprint Verification

`schema.pb` is a deterministic, source-info-free `FileDescriptorSet` built with the pinned `protoc` version in `toolchain.json`. Its SHA-256 digest is recorded in `schema.fingerprint`, paired with `schema-source.sha256` to catch unregenerated `.proto` edits:

```bash
# Recompute descriptors and canonicalize testdata fixtures after intentional .proto edits
python3 scripts/check_bridge_contract.py --update

# Run read-only schema, fingerprint, and lint verification
python3 scripts/check_bridge_contract.py
go test ./internal/contractschema
buf lint contracts
```

### 5.2 Reproducible Multi-Language Bindings

Generated bindings are committed into three dedicated trees using exact pinned generator checksums from `toolchain.json`, `go.mod`, and `pubspec.lock` (Android uses `protobuf-javalite` verified by SHA-256 to keep full reflection descriptors out of the APK):

- **Go**: `internal/contract/gen/netpilot/v1/`
- **Dart**: `ui/flutter/lib/bridge/gen/netpilot/v1/`
- **Android Java Lite**: `ui/flutter/android/app/src/main/java/app/netpilot/contract/v1/`

```bash
make bridge-bindings
make bridge-bindings-check
```

### 5.3 Canonical Fixtures (`testdata/`)

`contracts/netpilot/v1/testdata/` holds **223 canonical ProtoJSON fixtures** (109 `.request.json` `RequestEnvelope` files and 114 `.response.json` `ResponseEnvelope` files) exercising negotiation, cancellation, structured errors, canonical `MutationRef` hashing, scoped grants, diagnostics (`OP218`/`OP219`), and recovery pagination across Go, Dart, and Kotlin/Java tests.
