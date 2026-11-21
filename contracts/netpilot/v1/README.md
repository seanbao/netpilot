# NetPilot bridge contract v1

## Current enhancement grant journey (OP157–161)

OP157 reads bounded (1–128) group, rule or observed target choices from a trusted in-process
native catalog. Expected profile, committed state, configuration, artifact and
owner references fence that source; they do not supply native facts. An already
valid retained catalog is reused so pagination does not retire installed scoped
actors. Cold admission uses the trusted outcome-flush hook before reading native
source. Group choices read current child metadata without refreshing it; an
expired child needs a new explicit Preview or committed-collection maintenance,
not automatic renewal by a metadata read.

OP158 reviews one group name, a native rule occurrence ordinal (including zero), or an exact target identity with its native `observation_ref` from OP157. The target and observation must match the current trusted source. A typed address alone cannot grant permission. Each independent permission boolean must be present, including explicit false. An empty other-group list requests no cross-group permission. Preview and Confirm do not accept `all_rules`.

OP159 confirms only the private review ID/hash and exact slot/collection CAS via
the durable `MutationRef`. OP160 revokes the exact record ID/revision/hash with
slot/collection CAS. QueryMutation also returns their typed desired receipt.
Mutation replay cannot reconstruct a private review or execution lease. A valid
persisted consent may become a revalidation candidate after a verified reopen or
a trusted, previously unseen runtime-owner incarnation. A fresh trusted native
source must revalidate the original slot/collection CAS, lineage, semantics,
permissions, revocation and expiry before issuing a new short execution lease;
this does not replay Confirm, rewrite the saved permission or extend its expiry.
Unknown current facts remain pending; observed semantic changes and corrupt
recovery do not silently restore authority. RULESET restoration additionally
requires matching trusted provider-content/behavior proofs in the saved binding
and current source; legacy missing proofs are not upgraded by name.
Passive health can influence a new connection only after current native branch
semantics and the opaque stable underlay proof are revalidated, within the
original fact lifetime. Old process-local custody, setup/response priors and
transfer/comparison credit are not restored. These source rules still require
integration and physical-device acceptance.
Persisted raw history alone is not a completion witness. Restart health reuse
must intersect the original events with a versioned, event-bound qualification
written after final trusted-source validation. Missing or invalid qualification
keeps facts diagnostic; it never refreshes their timestamps or expiry and never
recreates receipt custody.
OP161 reads desired slots and record provenance while stopped or running;
`desired_state=active` is not `executionCurrent`, native installation, per-flow
qualification or measured routing improvement. Opaque leases remain inside Go.
Newly confirmed collections require the next valid OP133 BuildRoutePlanSnapshot
to be issued and installed by trusted composition. Revoke immediately denies
the old private lease's Current check. This source contract does not establish
Android/JNI/UI integration or actual device effects.

This directory is the language-neutral source of truth for the next NetPilot
bridge. The Android production host uses this contract for typed profile and
runtime reads/mutations, mutation recovery, pure tunnel-artifact preparation,
UI preferences, permission status, platform-neutral tunnel status, and
independent Host diagnostics. Deferred operations remain disabled until they
receive a typed schema and production implementation.

## Background subscription check settings (OP228)

Android Host accepts the saved profile ID, URL digest, and immutable source
ID. An absent `enabled` reads settings for that source, and an explicit
boolean idempotently sets its local opt-in. OP228 does not use a Core mutation
reference. It cannot change a subscription URL or apply a configuration.
Disabled settings and enabled sources that have not been checked report zero
time and `SUBSCRIPTION_CHECK_STATUS_UNSPECIFIED`. Check outcomes contain a
timestamp and an enum; URL credentials and downloaded YAML are excluded.

## Live selector groups and saved overrides (OP166/OP167)

OP130 exposes declared group members and the source default. OP110 returns
profile-local overrides in group-name order. An absent snapshot represents
revision zero. Every committed selection or reset advances the control
revision, including a reset of an empty collection. OP166 requires the
editable configuration revision, an explicit control revision, one action,
and a durable `MutationRef`. An exact execute replay returns the original
selector revision and intent flags. Query and list use the durable receipt,
and OP110 reads the current overrides independently.

OP166 saves or resets a profile’s selection in Core SQLite. A running host applies the committed selection to the live native selector when the profile and session match. Closing existing connections is a separate explicit request. A durable receipt establishes the saved revision. OP167 (`READ_LIVE_SELECTOR_GROUPS`) reads current groups, members and selections from the running session. Compilation sets `profile.store-selected: false` so Core owns saved selections.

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
- `READ_RUNTIME_ENHANCEMENT_TARGET_CACHE` uses exactly one `first` or opaque
  `page_token` selector. Retired offset/revision request fields are reserved,
  not a compatibility paging path. Core captures the original scoped read
  once; list pages contain at most 8 rows, exact-target pages at most 2, and
  replies remain within 60 KiB. Continuations preserve snapshot ID/time,
  Profile/target, source version, raw cache revision, read revision and saved
  scope even when current records are cleared or their evidence expires.
  The shared process-local store remains 32 snapshots, 32 MiB and 4,096 rows with a two-minute lifetime,
  with an additional 2 MiB scoped-snapshot ceiling. Expired, evicted or foreign
  cursors fail; consumers must not silently reopen a First query.
  Optional `Current` facets describe the snapshot capture time, not live
  execution authority. Only Native budget observation may differ by at most
  1000ms. Core alone owns read custody; Host does not maintain a second cursor
  registry, and the client checks exact cross-page continuity. Clear/restore
  requires a fresh mutation review and raw CAS, never authority from a read
  token. Native epoch and graph generation are nonzero uint64 identities,
  including values above the signed64-bit boundary.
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

One recursive algorithm covers typed Core mutations, including selector
selection and reset.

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
application's declared Dart 3.4 language floor.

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

The Android production bridge uses one raw binary request/reply channel named
`netpilot/control.v1`. Each message is exactly one serialized `RequestEnvelope`;
each reply is exactly one serialized `ResponseEnvelope`. There is no JSON,
method-name side channel, or additional framing layer.

Desktop hosts carry the same protobuf envelopes over local daemon IPC. Linux verifies the peer on a Unix-domain socket. Windows uses authenticated loopback TCP. After the control mode byte (`C`), each request and reply has a four-byte big-endian length followed by the serialized envelope. Events use a separate connection.

The Android registrar copies requests from a serial Flutter background task
queue into a bounded asynchronous host coordinator. Provider execution,
fast-path negotiation/cancellation, and deadlines use separate bounded lanes,
so a non-cooperative provider cannot block the Flutter platform queue or a
deadline response. Late provider completion still reaches the Core journal;
only one reply can cross the channel.

The Android Flutter binding defines its required and optional operations in
`ui/flutter/lib/platform/android/android_control_v1_host_binding.dart`.
`OPERATION_SET_SELECTOR_GROUP_SELECTION` is optional.
`OPERATION_GET_HOST_DIAGNOSTICS`
(OP218) is required. The dispatcher enables an advertised operation only when
its production provider is installed and its metadata can be reported
truthfully; tombstones, Host-internal operations, deferred operations, and
operations outside the binding inventory are not advertised to Flutter.

Negotiation returns truthful owner, size, deadline, mutation-ref, and
cancellation metadata. No enabled operation is cooperatively cancellable.
`CancelResponse` therefore reports only the observed `already_completed`,
`not_found`, or `not_cancellable` state.

Profile and runtime writes reserve and commit through Core's single
durable mutation journal. `QUERY_MUTATION` resumes a safe reserved/running
Core-only mutation. `LIST_MUTATIONS` pages a snapshot bound to the filter,
actual Core `StateVersion`, dedupe floor, and snapshot time. Any Core write
invalidates an older page token. Public journal results carry durable receipts
and compact, operation-specific metadata. A normal write creates a new intent. Only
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
and Host values. The optional UI-only `profile_introduction_sha256` stores a
lowercase 64-hex checkpoint for an unfinished import guide. An empty checkpoint
means no guide is pending, and a preference update that omits the field keeps
the current value. Profile startup performs mutation list/query recovery first,
then rebuilds UI state from typed preferences, profile list, and a read-only
runtime-config lookup; it never re-saves YAML during restoration.

## Fixtures

`testdata` contains 223 canonical ProtoJSON fixtures (109 requests and 114 responses), including OP218 and
OP219 coverage. File names ending in
`.request.json` decode as `RequestEnvelope`; `.response.json` decode as
`ResponseEnvelope`. Fixtures exercise negotiation, cancellation, structured
errors, typed reads, canonical mutation refs/receipts, and recovery paging.

## Local draft metadata catalog

`ReadRuleDraftRequest.all_profiles_metadata` must be explicitly present and true
for a global catalog. This query requires an empty `profile_id` and absent
`rule_id`; an empty ordinary request never means a wildcard. The response contains
only `metadata` (at most 256 entries, at most 16 per profile), never JSON bodies.
The native response is bounded to 1 MiB, within the existing 2 MiB dispatcher
limit. Each metadata entry binds one profile/slot/write ID, saved timestamp,
content size and SHA-256. Opening content uses the existing exact profile/slot
read and checks all these fields before presenting copy or discard controls.

Ordinary reads return only `documents`, at most 16 bounded 48 KiB bodies for one
profile. `DeleteRuleDraftRequest.expected_write_id` keeps its existing conditional
delete behavior. Catalog observation never grants a rule submission authority,
changes an editor CAS baseline or permits cross-profile restoration. Deleting a
profile retains working documents; users can inspect, copy or explicitly discard
unavailable-profile drafts through Local drafts. Metadata is not a disk snapshot;
the private file continues to contain only document bodies.
