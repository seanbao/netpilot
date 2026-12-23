package appservice

import (
	"strings"
	"testing"
	"time"

	"github.com/seanbao/netpilot/internal/importer/clash"
	"github.com/seanbao/netpilot/internal/model"
)

func TestDailySubscriptionRefreshPreservesOnlyEquivalentReviewedRanges(t *testing.T) {
	const id = "sample"
	const lineage = "s1:aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa"
	base := "proxies:\n - {name: node, type: http, server: one.example, port: 3128}\n - {name: second, type: http, server: two.example, port: 3128}\n - {name: spare, type: http, server: spare.example, port: 3129}\nproxy-groups:\n - {name: Proxy, type: select, proxies: [node, second]}\nrules:\n - DOMAIN,example.com,Proxy\n - MATCH,Proxy\n"
	store := func(content string) storedProfile {
		p, _, err := clash.ImportProfile("subscription", []byte(content))
		if err != nil {
			t.Fatal(err)
		}
		p.ID = id
		d := model.ProfileContentDescriptor{ContentSizeBytes: uint64(len(content)), ContentSHA256: "sha256:" + sha256Hex([]byte(content))}
		p.ContentSizeBytes, p.ContentSHA256 = d.ContentSizeBytes, d.ContentSHA256
		return storedProfile{Profile: p, ContentRef: d, Content: content, Subscription: &model.ProfileSubscriptionMetadata{
			URL: "https://source.example/sub", URLSHA256: "sha256:" + sha256Hex([]byte("https://source.example/sub")),
		}}
	}
	for _, tc := range []struct {
		name, updated string
		active        bool
	}{
		{"format", base + "# updated\n", true},
		{"unused standby", strings.Replace(base, "spare.example", "spare2.example", 1), true},
		{"later fixed rule", strings.Replace(base, " - MATCH", " - DOMAIN,work.example,Proxy\n - MATCH", 1), true},
		{"changed previous match", strings.Replace(base, " - DOMAIN,example.com", " - DOMAIN,new.example,Proxy\n - DOMAIN,example.com", 1), false},
		{"different node behind same name", strings.Replace(base, "one.example", "different.example", 1), false},
		{"changed fallback endpoint", strings.Replace(base, "two.example", "three.example", 1), false},
		{"reordered group", strings.Replace(base, "[node, second]", "[second, node]", 1), false},
		{"changed resolver", base + "dns: {enable: true}\n", false},
		{"replaced subscription identity", base + "# updated\n", false},
		{"changed subscription trust", base + "# updated\n", false},
	} {
		for _, preset := range []string{"group-direct-only", "group-failover", "direct-to-group", "direct-match-race"} {
			t.Run(preset+"/"+tc.name, func(t *testing.T) {
				original, updated := base, tc.updated
				directRace := preset == "direct-match-race"
				direct, failover := preset == "direct-to-group" || directRace, preset == "group-failover"
				if directRace {
					original = strings.Replace(original, "MATCH,Proxy", "MATCH,DIRECT", 1)
					updated = strings.Replace(updated, "MATCH,Proxy", "MATCH,DIRECT", 1)
				} else if direct {
					original = strings.Replace(original, "DOMAIN,example.com,Proxy", "DOMAIN,example.com,DIRECT", 1)
					updated = strings.Replace(updated, "DOMAIN,example.com,Proxy", "DOMAIN,example.com,DIRECT", 1)
				}
				before := emptyState()
				before.Profiles[id] = store(original)
				before.EnhancementGrants = &model.EnhancementGrantCollection{SchemaVersion: 1, Epoch: 2, ClockUnixMS: 1000, Migration: map[string]model.EnhancementMigrationReview{id: {State: model.EnhancementMigrationPendingReview, Reason: "explicit_scope_review_required"}}}
				r := enhancementFixtureRecord(t, before, lineage, id)
				proxyToDirect := !direct
				r.Permissions.WithinOriginalGroup = &failover
				hedge := failover || directRace
				r.Permissions.Hedge = &hedge
				r.Permissions.ProxyToDirect, r.Permissions.DirectToProxy = &proxyToDirect, &direct
				if direct {
					rule := r.Scope.Rule
					r.Permissions.OtherGroups = []model.EnhancementGrantGroupBinding{*rule.OriginalGroup}
					rule.OriginalAdapter, rule.OriginalAdapterType, rule.OriginalGroup = "DIRECT", "direct", nil
					if directRace {
						rule.Kind, rule.Value, rule.BindingOrdinal = "MATCH", "", 1
					}
				}
				r.Revision = 2
				r.IdentitySHA256 = enhancementGrantRecordSHA256(r)
				before.EnhancementGrants.ClockUnixMS = r.CreatedAtUnixMS
				before.EnhancementGrants.Slots = []model.EnhancementGrantSlot{{ProfileID: id, ScopeSHA256: enhancementGrantScopeSHA256(r.Scope), Revision: 2, State: model.EnhancementGrantActive, Reason: "explicit_review_confirm", ChangedAtUnixMS: r.CreatedAtUnixMS, Record: &r}}
				after := cloneStateFile(before)
				after.Profiles[id] = store(updated)
				switch tc.name {
				case "replaced subscription identity":
					after.Profiles[id].Subscription.SourceID = "sha256:" + strings.Repeat("b", 64)
				case "changed subscription trust":
					after.Profiles[id].Subscription.TrustedLANHTTPS = true
				}
				if err := reconcileEnhancementGrantLifecycle(before, &after, lineage); err != nil {
					t.Fatal(err)
				}
				s := after.EnhancementGrants.Slots[0]
				// Inserting a rule before MATCH changes which traffic reaches it.
				active := tc.active && !(directRace && tc.name == "later fixed rule")
				if (s.State == model.EnhancementGrantActive) != active {
					t.Fatal(s.State, s.Reason)
				}
				if active && (*s.Record.Permissions.Hedge != hedge || *s.Record.Permissions.WithinOriginalGroup != failover) {
					t.Fatal("grant permissions changed during refresh")
				}
				if active && (s.Record.Source.ContentSHA256 != after.Profiles[id].ContentRef.ContentSHA256 || s.Record.ReviewSHA256 != r.ReviewSHA256 || s.Record.Revision == r.Revision || s.Record.IdentitySHA256 == r.IdentitySHA256) {
					t.Fatal("invalid continuation of source consent")
				}
				if before.EnhancementGrants.Slots[0].Record.Source.ContentSHA256 != before.Profiles[id].ContentRef.ContentSHA256 {
					t.Fatal("previous snapshot was modified")
				}
				if err := validateEnhancementGrantBindings(&after, lineage); err != nil {
					t.Fatal(err)
				}
			})
		}
	}
}

func TestDailySubscriptionRefreshRebindsConfirmedGrantToCurrentRuntime(t *testing.T) {
	svc, q, reader, now := enhancementRuleReviewTestFixture(t, nil)
	store := svc.stateStore()
	url := "https://updates.example/feed"
	setup := mutationRequestForTest(t, now, 91300, CoreMutationUpdateProfileSubscription, model.UpdateProfileSubscriptionRequest{
		ProfileID: q.ProfileID, ExpectedConfigurationRevision: q.ExpectedConfigurationRevision, URL: &url})
	if result := executeMutationForTest(t, svc, setup, now); result.State != MutationStateCommitted {
		t.Fatal(result.Error)
	}
	enhancementRuntimeTestIDs(reader)
	old := &enhancementExecutionTestReader{enhancementRuntimeTestReader: &enhancementRuntimeTestReader{enhancementReviewTestReader: reader}}
	current := enhancementResumeAdmit(t, svc, q.ProfileID, old, time.Now())
	config := runtimeConfigForMutationTest(t, svc, q.ProfileID)
	q.ExpectedConfigurationRevision, q.ExpectedStateVersion = config.ConfigurationRevision, config.StateVersion
	q.CatalogIdentitySHA256 = store.runtimeCatalogAccepted.Catalog.IdentitySHA256
	yes := true
	q.Permissions.ProxyToDirect, q.Permissions.Hedge = &yes, &yes
	review, err := svc.PreviewEnhancementRuleGrant(t.Context(), q)
	if err != nil {
		t.Fatal(err)
	}
	now = time.Now()
	confirm := mutationRequestForTest(t, now, 91301, CoreMutationConfirmEnhancementGrant,
		confirmEnhancementGrantMutationPayload{ProfileID: q.ProfileID, ReviewID: review.ReviewID, ReviewSHA256: review.ReviewSHA256,
			ExpectedCollectionRevision: review.CollectionRevision, ExpectedSlotRevision: review.SlotRevision})
	outcome := executeMutationForTest(t, svc, confirm, now)
	if outcome.State != MutationStateCommitted || outcome.EnhancementGrant == nil {
		t.Fatal(outcome.Error)
	}
	oldCollection := enhancementCollectionPrepare(t, svc, q.ProfileID, time.Now)
	if len(oldCollection.Leases()) != 1 {
		t.Fatal("missing original execution lease")
	}
	life := lifecycleForTest(t, svc, q.ProfileID)
	body := []byte(store.state.Profiles[q.ProfileID].Content + "\n# refreshed\n")
	lease := stageLifecycleBody(t, svc, body, now, "daily-equivalent-subscription")
	update := model.ProfileUpdateCommand{ProfileID: &q.ProfileID, ExpectedConfigurationRevision: life.ConfigurationRevision,
		Kind: model.ProfileUpdateYAML, ContentDescriptor: &lease.Descriptor, SubscriptionURLSHA256: life.Subscription.URLSHA256}
	apply := mutationRequestForTest(t, now, 91302, CoreMutationApplyProfileUpdate, model.ApplyProfileUpdateRequest{Command: update})
	apply.ProfileContentLease = &lease
	if result := executeMutationForTest(t, svc, apply, now); result.State != MutationStateCommitted {
		t.Fatal(result.Error)
	}
	if oldCollection.Current() || oldCollection.Leases()[0].Current() {
		t.Fatal("an old lease remained executable after subscription refresh")
	}
	newRuntime := enhancementResumeAdmitOwner(t, svc, q.ProfileID, current, time.Now(), "rm1:"+strings.Repeat("a", 32)+":3")
	leases := enhancementCollectionPrepare(t, svc, q.ProfileID, time.Now).Leases()
	if len(leases) != 1 || !leases[0].Current() {
		t.Fatalf("refreshed runtime did not recover the confirmed scope: %+v", store.state.EnhancementGrants.Slots)
	}
	b := leases[0].Binding()
	if b.RecordID != outcome.EnhancementGrant.RecordID || b.Publication != newRuntime.capture.Publication ||
		b.ProfileContentSHA256 != lease.Descriptor.ContentSHA256 || !*b.Permissions.WithinOriginalGroup || !*b.Permissions.Hedge {
		t.Fatal("resumed execution used the wrong consent, content, native source or permissions")
	}
}
