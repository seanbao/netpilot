# Exact historical descriptor snapshots

These are retained public schema bytes, not descriptors regenerated from the
current source. Each is accepted only by its explicitly named reader:

- `owner-cycle-d4fd.schema.pb`: SHA-256 `d4fda0574594aeee54406b080a271a0fc9071cdd4fa4378b3edfb056f92e1c11`, 190248 bytes; original owner-cycle contract.
- `authority-ccf9.schema.pb`: SHA-256 `ccf9eb9e94212d571dabc615f59f701bb143c59f073ffca820f4e6f87f2e5a46`, 192079 bytes; authority schema before profile-settings additions.
- `six-count-d52e.schema.pb`: SHA-256 `d52e035864bb0c552f618cf6a44ad10ecf9d175604fd9b46ed6c695c961241ad`, 192867 bytes; six-count schema before P11 historical rule/source additions.
- `p11-3080.schema.pb`: SHA-256 `3080db6d04f2b02132fd754bc1a506aa93b61a546a44ab61813b2662f0e9af48`, 193172 bytes; P11 schema before stable-underlay and RULE-SET-provider recovery proofs. Accepted only by `HistoricalP11Protocol`.

- `pre-receipt-8c15.schema.pb`: SHA-256 `8c15be426843b79faec1f4105e4a3d9050e348b8c933d74d07224a6627e971c7`, 193293 bytes; exact recovery-proof schema before OP117 receipt-only projection. Accepted only by `HistoricalPreReceiptProtocol`.

- `pre-draft-metadata-acec.schema.pb`: SHA-256 `acec89af195f7f17931dee75da2645327cf5c8bbfa3f9583695f4e47b3ae5479`, 193572 bytes; exact OP117-receipt schema before local draft metadata. Copied byte-for-byte from retained preparation-8202 source, not regenerated. Accepted only by `HistoricalPreDraftMetadataProtocol`.

- `pre-address-lookup-5adc.schema.pb`: SHA-256 `5adc43c712acef43c49f40aafd9265576b6b3fb1da39098a4113f4b8b1fb20fa`, 193947 bytes. This is the descriptor copied byte-for-byte from the retained 8232 build source. Only `HistoricalPreAddressLookupProtocol` accepts it.

- `pre-profile-introduction-66d6.schema.pb`: SHA-256 `66d60a49380790429f1a97773bb7b7f11b46b404e1d09081153b5ece70b0b6e8`, 194341 bytes. Copied byte-for-byte from the frozen 8239 build source. Only `HistoricalPreProfileIntroductionProtocol` accepts it.

- `pre-subscription-check-ed03.schema.pb`: SHA-256 `ed03751571368d80505cc4d7de042a679408515cb9d14691b6b6307849c50504`, 194543 bytes. Copied byte-for-byte from the frozen 8250 build source. Only `HistoricalPreSubscriptionCheckProtocol` accepts it.

- `pre-trusted-lan-subscription-75b9.schema.pb`: SHA-256 `75b9ca5963a314ad12416f48c52862297124a6f98df285278aa9a0efee5de07b`, 195588 bytes. Verified identical to the frozen 8253 build source. `HistoricalPreTrustedLANSubscriptionProtocol` accepts these original bytes.

- `pre-route-source-574d.schema.pb` has SHA-256 `574df6b9d6d3521db0ef9270567c3b8bb17ce296e8d84d9078f025d1fbe0b1f0`. It is the exact descriptor used by 8260 and is read by `HistoricalPreRouteSourceProtocol`.

- `pre-selector-overrides-fa17.schema.pb` is the exact pre-Wave V2-1 descriptor with SHA-256 `fa1717cbcc90764e303c58f01b7c88b5fe30f42d2621880c4f7fcfe07773edee`. `HistoricalPreSelectorOverridesProtocol` reads those original bytes.

- `pre-live-selectors-25f7.schema.pb` is the exact pre-Wave V3-1 descriptor
  with SHA-256 `25f703ec7d12009bf28b946a23c35bce56748ea50e344eb0f38652e79ad898aa`. It is
  accepted by `HistoricalPreLiveSelectorsProtocol`.

- `pre-tls-race-a7de.schema.pb` preserves the descriptor from commit `25561acc` for `HistoricalPreTLSRaceProtocol`. Removing the optional cache field 14 and its six-field message recovers these bytes exactly.

- `pre-monitor-batch-3677.schema.pb` preserves the exact 200668 bytes from commit
  `3654a2e58` for `HistoricalPreMonitorBatchProtocol`. Removing only OP123
  request field 4, response field 19, RuntimeHostPlan, RuntimeRouteDecision
  fields 5–9 and RuntimeRouteSelectionBasis recovers that descriptor byte for byte.

- `pre-selection-detail-d71f.schema.pb` preserves the descriptor used by 8338.
  Removing the three additional `RuntimeRouteSelectionBasis` values (11–13)
  reproduces its exact bytes for `HistoricalPreSelectionDetailProtocol`.

- `pre-direct-family-c938.schema.pb` preserves the 8346 descriptor. Removing
  only field 10 from `RuntimeRouteDecision` recovers the exact bytes used by
  `HistoricalPreDirectFamilyProtocol`.

- `pre-race-skip-f9c3.schema.pb` preserves the 8358 descriptor with SHA-256
  `f9c3949d336be8deb2d21ef15a0b98f35e6e92fa81a30dd97945e05151646afe`. Removing
  `RuntimeRouteDecision` field 11 and `RuntimeTLSRaceSkip` restores the bytes read
  by `HistoricalPreRaceSkipProtocol`.

- `pre-background-handshake-f83f.schema.pb` preserves the 8361 descriptor.
  Removing field 7 (`background_handshake`) from the permission intent and
  reviewed permissions exactly recovers the descriptor with SHA-256
  `f83f5627be16af3370ce0ed2bf334be48f34e94f88efd889c9ced521aabc8cb2`. Earlier saved preferences cannot
  start background connections.

- `pre-selection-context-0f26.schema.pb` retains the 8368 descriptor, SHA-256
  `0f26843f68615b07afa2d3b83d1ced0d4b9ec34f73859b754b133eb94ea87b45`.
  Removing only `RuntimeSelectionDetail` and `RuntimeRouteDecision` fields 12
  and 13 restores the original bytes. These observations confer no authority.

- `pre-startup-check-08f7.schema.pb` retains the 8363 descriptor, SHA-256
  `08f7cb153cb1649d6e3458daf1facbd4d507a263f0afc1f176a07f16d1121df7`.
  Removing optional field 7 and its synthetic oneof from both `UiPreferences`
  and `UpdateUiPreferencesRequest` restores these bytes exactly.

The default `Protocol` accepts current schema SHA-256
`0f26843f68615b07afa2d3b83d1ced0d4b9ec34f73859b754b133eb94ea87b45`.
Removing OP167 and the additive QUIC fields recovers the pinned pre-Wave V3-1 descriptor.
From that V2 descriptor, removing OP166, the selector group projections, and the additive UDP
diagnostic fields reproduces the exact pre-Wave V2-1 descriptor. All 225 pinned
historical pairs retain their original bytes and decoded bodies, with no
selector intent or UDP diagnostic evidence supplied by the replay adapter.

From the pre-Wave V2-1 descriptor, removing `RuntimeMonitorStatus.session_node_traffic` and its two messages reproduces the 8261–8262 descriptor.
Then removing `RuntimeObservation.route_source` and `route_decision` with their message and enums reproduces the exact 8260 descriptor.
Removing the five additive subscription consent and source-owner fields from the 8260 descriptor reproduces the exact frozen 8253 descriptor.

In the 8253 descriptor, removing OP228, its two messages and status enum, and `ProfileSubscriptionMetadata.source_id`
recovers the exact frozen 8250 descriptor. The 225 pinned pairs retain their
original bytes and decoded bodies. The historical replay allowlist excludes
OP228. Historical OP134 responses lack a subscription source identity and
provide no background-check consent or authority.

In the 8250 descriptor, removing only the optional `profile_introduction_sha256` fields (6) and their
synthetic oneofs from `UiPreferences` and `UpdateUiPreferencesRequest` recovers
the exact frozen 8239 descriptor. UI preference operations are outside the
historical fixture allowlist. The 225 pairs still decode identically.

In the 8239 descriptor,
Removing exactly `RuntimeTargetAddressFilter` and its four fields in the OP142
and OP162 first-page selectors and responses recovers the exact 8232 descriptor.
All 225 pinned pairs across the 14 historical families, plus the seven retained
8232 proxy-to-direct pairs, have identical decoded facts across the addition.
Their original envelopes and provenance retain the producer fingerprints.

The earlier OP221 local draft catalog adds only
`RuleDraftMetadata`, explicitly optional `ReadRuleDraftRequest.all_profiles_metadata`,
`ReadRuleDraftResponse.metadata`, and the flag's synthetic oneof. Removing exactly
these descriptors reproduces the complete acec snapshot. All 14 pinned historical
fixture families exclude OP221 from their allowed-body closure, and original
request/response bytes decode identically. Raw captures and provenance remain
historical; only the test transport header is derived after this reviewed proof.

The prior OP117 change remains proved against frozen acec and 8c15 snapshots.
Removing only its receipt request flag, response receipt, receipt message and
synthetic oneof reproduces every retained 8c15 byte. Historical requests do not
become receipt-only acknowledgements.

The frozen 8c15-to-P11 proof remains unchanged: removing only
`RuntimeNetworkContextSnapshot.stable_underlay_sha256` (9) and
`EnhancementGrantRuleBinding.rule_provider_semantic_sha256` (10) reproduces the
complete pinned P11 bytes. Missing historical proofs remain absent and cannot
establish current recovered authority. Tests retain both exact comparisons.

The P11 snapshot was copied byte-for-byte from the retained original source at
`tmp/consent-and-runtime-deadline-delivery-20261021/next-experience-batch/empty-selection-cross-group-preview/source/contracts/netpilot/v1/schema.pb`,
not regenerated from current source. Its original reports and verifier identities
remain historical.

Tests require descriptor bytes and request/response fingerprints to match the
same version; cross-version or mixed-header receipts are rejected. Historical
readers can inspect original-version wire facts, not promote old reports to
current acceptance. Old full-run evidence retains its original verifier identity.

The upgrade-retention consumer selects one of these exact bytes from the retained
original checkpoint fingerprint and checks every original request/response header
against that same reader. There is no decoder probing or current-schema fallback.

- `pre-trial-pacing-5d3f.schema.pb` is the 203696-byte descriptor delivered in 8369, SHA-256 `5d3f363dfdf744c01b3962a74df0828b4c7b0172d6d8f000d317ae9519fee4a7`. Only `HistoricalPrePacingProtocol` reads it. Version 8370 adds eight display values to `RuntimeSelectionDetail`.
