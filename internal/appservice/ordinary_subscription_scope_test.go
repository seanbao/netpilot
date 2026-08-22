package appservice

import (
	"strings"
	"testing"

	"github.com/seanbao/netpilot/internal/importer/clash"
	"github.com/seanbao/netpilot/internal/model"
)

func TestDailySubscriptionRefreshPreservesOnlyEquivalentReviewedRanges(t *testing.T) {
	const id = "sample"
	const lineage = "s1:aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa"
	base := "proxies:\n - {name: node, type: http, server: one.example, port: 3128}\n - {name: spare, type: http, server: spare.example, port: 3129}\nproxy-groups:\n - {name: Proxy, type: select, proxies: [node]}\nrules:\n - DOMAIN,example.com,Proxy\n - MATCH,Proxy\n"
	store := func(content string) storedProfile {
		p, _, err := clash.ImportProfile("subscription", []byte(content))
		if err != nil {
			t.Fatal(err)
		}
		p.ID = id
		d := model.ProfileContentDescriptor{ContentSizeBytes: uint64(len(content)), ContentSHA256: "sha256:" + sha256Hex([]byte(content))}
		p.ContentSizeBytes, p.ContentSHA256 = d.ContentSizeBytes, d.ContentSHA256
		return storedProfile{Profile: p, ContentRef: d, Content: content, Subscription: &model.ProfileSubscriptionMetadata{URL: "https://source.example/sub"}}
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
		{"changed resolver", base + "dns: {enable: true}\n", false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			before := emptyState()
			before.Profiles[id] = store(base)
			before.EnhancementGrants = &model.EnhancementGrantCollection{SchemaVersion: 1, Epoch: 2, ClockUnixMS: 1000, Migration: map[string]model.EnhancementMigrationReview{id: {State: model.EnhancementMigrationPendingReview, Reason: "explicit_scope_review_required"}}}
			r := enhancementFixtureRecord(t, before, lineage, id)
			no, yes := false, true
			r.Permissions.WithinOriginalGroup = &no
			r.Permissions.ProxyToDirect = &yes
			r.Revision = 2
			r.IdentitySHA256 = enhancementGrantRecordSHA256(r)
			before.EnhancementGrants.ClockUnixMS = r.CreatedAtUnixMS
			before.EnhancementGrants.Slots = []model.EnhancementGrantSlot{{ProfileID: id, ScopeSHA256: enhancementGrantScopeSHA256(r.Scope), Revision: 2, State: model.EnhancementGrantActive, Reason: "explicit_review_confirm", ChangedAtUnixMS: r.CreatedAtUnixMS, Record: &r}}
			after := cloneStateFile(before)
			after.Profiles[id] = store(tc.updated)
			if err := reconcileEnhancementGrantLifecycle(before, &after, lineage); err != nil {
				t.Fatal(err)
			}
			s := after.EnhancementGrants.Slots[0]
			if (s.State == model.EnhancementGrantActive) != tc.active {
				t.Fatal(s.State, s.Reason)
			}
			if tc.active && (s.Record.Source.ContentSHA256 != after.Profiles[id].ContentRef.ContentSHA256 || s.Record.ReviewSHA256 != r.ReviewSHA256 || s.Record.Revision == r.Revision || s.Record.IdentitySHA256 == r.IdentitySHA256) {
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
