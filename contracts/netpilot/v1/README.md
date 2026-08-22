# NetPilot bridge contract v1

This directory is the language-neutral source of truth for the next NetPilot
bridge. The Android production host uses this contract for typed profile and
runtime reads/mutations, mutation recovery, pure tunnel-artifact preparation,
UI preferences, permission status, platform-neutral tunnel status, and
independent Host diagnostics. Deferred operations remain disabled until they
receive a typed schema and production implementation.

## Contract invariants

- Every request and response uses `RequestEnvelope` or `ResponseEnvelope`.
- `protocol_version`, `schema_fingerprint`, and `request_id` are mandatory.
- Non-negotiation requests require a deadline. Mutations additionally require
  a `MutationRef`; transport request IDs are never mutation identities.
- `trace_context` is optional. When present, `traceparent` must be canonical
  W3C version 00 with non-zero trace/span IDs; `tracestate` must satisfy the W3C
  32-member/512-character limits. Invalid trace context is rejected rather
  than silently dropped. A response remains on the request trace and may use a
  new parent span ID.
- Exactly one request/response oneof member is present.
- A response must repeat the request ID and negotiated schema fingerprint.
- Business and platform failures use `StructuredError`; transport exceptions
  are reserved for an unusable channel.
- An operation backed by `DeferredOperationRequest` or
  `DeferredOperationResponse` must not be advertised as enabled.
- Operation enum numbers exactly match the corresponding execute oneof field
  numbers. The Go contract test enforces this invariant.
- Tunnel status separates Host-durable lifecycle intent from process-local
  runtime observation. `TunnelSessionExpectation` selects exactly one of
  `absent`, `session`, or `corrupt`; consumers must not derive durable state by
  overlaying volatile runtime fields.
- A tunnel session generation identifies one logical start/stop lineage and is
  used to reject stale lifecycle intents. Its revision is the compare-and-swap
  version for mutations within that generation. `corrupt` is a read-only
  status phase; recovery persists a new stopped generation.
- Core business state uses `StateVersion{lineage,generation}`, not the tunnel
  session generation. A version is ordered only against another version with
  the same canonical `s1:` lineage; equal numeric generations from different
  lineages are unrelated and must fail closed.
- Runtime monitor status exposes the typed `new` / `starting` / `connected` /
  `failed` / `stopped` connection lifecycle. Consumers must not infer startup
  or failure state from the coarse `runtime_monitor_active` component boolean.
- `LIST_RUNTIME_OBSERVATIONS` freezes one Core-owned retained window after
  filtering by the complete runtime evidence owner. Its opaque snapshot and
  continuation tokens are bearer capabilities with bounded lifetime; clients
  must validate stable owner, totals, StateVersion, capture time, ordering, and
  record identity on every page. Draining a snapshot proves only that retained
  window, not records already evicted before capture.
- `TunnelLifecycleSnapshot.artifact_apply` is the single authority for desired
  and applied artifact provenance. Core mutation `COMMITTED` remains owned by
  its durable receipt; the snapshot independently reports whether native apply
  is not required, pending, applied, or terminally failed for the durable
  tunnel session. Target/applied values are complete Core `StateVersion`
  witnesses and never profile-local counters.
- `GET_TUNNEL_STATUS` never carries platform diagnostics. `GET_HOST_DIAGNOSTICS`
  returns typed application and UI sections plus one typed platform extension.
  Optional scalar presence distinguishes an uncollected value from an observed
  zero or `false`; partial collector failures use `collection_issues`.
- Mutation capability metadata uses `mutation_ref_required`. A mutation ref
  binds its operation, canonical payload fingerprint, creation time, expiry,
  and 128-bit non-zero random nonce. Query/list recovery never returns the
  private canonical payload retained by Core.
- The journal privately retains each mutation's reservation and terminal
  versions. After `.prev` recovery creates a new Core lineage, public receipts
  are re-attested with the current witness version so authoritative reads and
  artifact preparation can prove the recovered state. This does not rewrite
  the mutation's private historical versions.

The host must validate these semantic invariants before dispatch. Protobuf
wire decoding alone is not sufficient validation.

## Reserved Host control execution

An Android Host with the complete durable platform-state provider advertises
`reserved_host_control_v1` in negotiation features. This adds two fixed execution
permits beyond the ordinary `limits.max_in_flight_requests`: one exclusively for
`STOP_TUNNEL`, and one shared by `GET_HOST_SNAPSHOT` and `QUERY_HOST_COMMAND`.
Stop and authority reads have separate bounded Host lanes, admission, execution,
deadline, and reply accounting. A stalled ordinary provider or snapshot read
must not consume the Stop permit. Transport cancellation still does not mean a
durable Stop was accepted or that VPN resources were released.

Flutter uses these permits only when the feature and all three enabled operation
capabilities are present. Each reserved client lane permits one execution and
one queued caller; overflow is retryable and sends no envelope. Without the
feature, the client preserves the original negotiated FIFO execution limit.
The mutation reference, exact session/Host version, durable receipt, and terminal
resource readback requirements are unchanged.

## Mutation payload fingerprint

`MutationRef.payload_fingerprint` is `sha256:` followed by the lowercase
SHA-256 of the operation's canonical typed JSON request. It never hashes the
protobuf wire bytes because protobuf field ordering is not a cross-language
canonical encoding. The envelope and `MutationRef` are excluded so a transport
retry retains the same payload identity.

One recursive algorithm covers all ten Core mutations: `save_profile`,
`activate_profile`, `rename_profile`, `delete_profile`,
`upsert_runtime_policy`, `upsert_rule_overlay`, `delete_rule_overlay`,
`clear_decision_cache`, `restore_decision_cache`, and
`clear_runtime_diagnostics`.

- Object keys use protobuf source field names and are sorted lexically at every
  nesting level.
- Fields without protobuf presence and empty repeated fields are omitted.
  Presence-aware scalar values are retained even when they equal a default.
- Repeated values preserve their wire order. Enum values use their protobuf
  symbols; integers and booleans use JSON scalar values.
- The encoding contains no insignificant whitespace. Strings use UTF-8 JSON
  escaping for quotation marks, reverse solidus, and control characters;
  `<`, `>`, `&`, U+2028, and U+2029 use lowercase `\u` escapes, and an
  unpaired UTF-16 surrogate is replaced by U+FFFD.

Go, Android, and Dart test this same algorithm against the canonical fixtures,
including nested messages, oneofs, optional false values, non-ASCII text, and
escaped input.

## Deterministic fingerprint

`schema.pb` is a source-info-free `FileDescriptorSet`. Its SHA-256 is the
runtime schema fingerprint stored in `schema.fingerprint`. The independent
`schema-source.sha256` detects a changed `.proto` file whose descriptor was not
regenerated.

The generator uses sorted paths relative to `contracts/`; it does not inspect
Git state or include absolute paths:

```bash
python3 scripts/check_bridge_contract.py --update
python3 scripts/check_bridge_contract.py
go test ./internal/contractschema
```

The committed descriptor is generated only with the `protoc` version pinned in
`toolchain.json`. `--update` also rewrites fixture fingerprints and canonicalizes
their JSON. Normal verification is read-only and byte-compares a fresh
descriptor with the committed artifact.

Buf lint configuration lives at `contracts/buf.yaml`. With the pinned Buf CLI:

```bash
buf lint contracts
```

## Generated language bindings (Phase 1A)

The committed bindings are generated from the same three proto sources into
dedicated roots:

- Go: `internal/contract/gen/netpilot/v1/`
- Dart: `ui/flutter/lib/bridge/gen/netpilot/v1/`
- Android Java lite: `ui/flutter/android/app/src/main/java/app/netpilot/contract/v1/`

Regenerate intentionally, then run the read-only reproducibility gate:

```bash
make bridge-bindings
make bridge-bindings-check
```

`bridge-bindings-check` generates all three trees in a temporary directory and
compares their exact file names and bytes with the committed trees. It never
rewrites source files. The generator requires the exact `protoc` version in
`toolchain.json`, builds `protoc-gen-go` from the module version and checksum in
`go.mod`/`go.sum`, and invokes `protoc-gen-dart` directly from the exact package
and archive checksum in `pubspec.lock`. No generator is selected implicitly
from a developer's global plugin directory. Dart generation is normalized by
the formatter in the pinned Flutter SDK; its exact Dart SDK version is also in
`toolchain.json`. `protoc_plugin` 22.1.0 is the pinned line that supports the
application's declared Dart 3.3 language floor.

Android uses protoc's Java `lite` output and the pinned
`protobuf-javalite` runtime. This keeps the full Java descriptor/reflection
runtime out of the APK; the tradeoff is that Android code consumes typed wire
messages rather than performing runtime descriptor reflection. The canonical
`schema.pb` and its Go descriptor tests remain the cross-language descriptor
authority. Gradle verifies the Java lite runtime JAR SHA-256 before Android
compilation.

The Go, Dart, and Kotlin smoke tests independently assert the committed schema
fingerprint plus proto3 optional presence, enum numbers, and oneof replacement
semantics. Production and tests consume the same committed bindings.

## Binary exchange host

The production component uses one raw binary request/reply channel named
`netpilot/control.v1`. Each message is exactly one serialized `RequestEnvelope`;
each reply is exactly one serialized `ResponseEnvelope`. There is no JSON,
method-name side channel, or additional framing layer.

The Android registrar copies requests from a serial Flutter background task
queue into a bounded asynchronous host coordinator. Provider execution,
fast-path negotiation/cancellation, and deadlines use separate bounded lanes,
so a non-cooperative provider cannot block the Flutter platform queue or a
deadline response. Late provider completion still reaches the Core journal;
only one reply can cross the channel.

The Android Flutter binding currently negotiates 40 required operations and 3
optional operations. The optional set is Update UI Preferences, Apply Tunnel
Preferences, and List Host Commands. The authoritative inventory is
`ui/flutter/lib/platform/android/android_control_v1_host_binding.dart`, rather
than a duplicate list in this document. `OPERATION_GET_HOST_DIAGNOSTICS`
(OP218) is required. The dispatcher enables an advertised operation only when
its production provider is installed and its metadata can be reported
truthfully; tombstones, Host-internal operations, deferred operations, and
operations outside the binding inventory are not advertised to Flutter.

Negotiation returns truthful owner, size, deadline, mutation-ref, and
cancellation metadata. No enabled operation is cooperatively cancellable.
`CancelResponse` therefore reports only the observed `already_completed`,
`not_found`, or `not_cancellable` state.

All ten profile and runtime writes reserve and commit through Core's single
durable mutation journal. `QUERY_MUTATION` resumes a safe reserved/running
Core-only mutation; `LIST_MUTATIONS` pages a snapshot bound to the filter,
actual Core `StateVersion`, dedupe floor, and snapshot time. Any Core write
invalidates an older page token. Business state is not
duplicated into public journal results: every write result contains only
`profile_id` plus the mutation receipt, while a query contains only the receipt
and optional terminal error. A normal write always creates a new intent; only
an explicit resume handle, or a transport retry inside the same call, may reuse
its mutation ref. Equal payloads do not imply equal user intent.

The six runtime commands, `GET_RUNTIME_CONFIG`, and
`PREPARE_TUNNEL_ARTIFACT` cross Android as the original binary envelope and
execute in Core. Artifact preparation is a pure snapshot projection: it does
not require `MutationRef`, write business state, or advance `StateVersion`.
The requested minimum must share the current lineage and cannot be in the
future; the returned source version must cover it. Android revalidates the
correlated Core response, then reconciles the committed `StateVersion` against
the durable tunnel session. Replays already covered by the applied version
cannot repeat native apply; failed apply remains pending with bounded backoff,
and startup mutation listing resubmits committed witnesses after process
recreation.

After a commit, Dart hydrates authoritative profile or runtime state through
independent read-only operations. If those reads fail, recovery remains in a
post-commit hydration state and retries only the reads; it never sends the
business mutation again.

Tunnel lifecycle and runtime evidence use only `TunnelLifecycleSnapshot` and
`TunnelRuntimeSnapshot`. Host diagnostics are fetched independently through
OP218. Android device, battery, main-looper, native-input, and process-exit
evidence lives under `AndroidHostDiagnostics`; process exits use
`AndroidApplicationExitInfo`, preserving reason, timestamp, importance, memory,
status, and description without a dynamic key/value map.

The production `MainActivity` registers this channel. Dart and Android remain
independently testable through injected exchanges/providers. The production
Flutter-to-Android and Android-to-Core paths remain protobuf binary end to end;
the retired profile and mutation-recovery journal JSON providers and adapters
are absent. Flutter development fixtures may still use map-shaped business
data, but those maps are neither transport payloads nor OP214/OP218 state
truth.

`LoadUiPreferences` maps to a dedicated Dart `UiPreferencesView`. The typed
response intentionally excludes profile ID, source name, and profile content;
the Flutter bridge has no cross-authority aggregate that combines these Core
and Host values. Profile startup performs mutation list/query recovery first,
then rebuilds UI state from typed preferences, profile list, and a read-only
runtime-config lookup; it never re-saves YAML during restoration.

## Fixtures

`testdata` contains 137 canonical ProtoJSON envelopes, including OP218 and
OP219 coverage. File names ending in
`.request.json` decode as `RequestEnvelope`; `.response.json` decode as
`ResponseEnvelope`. Fixtures exercise negotiation, cancellation, structured
errors, typed reads, canonical mutation refs/receipts, and recovery paging.
