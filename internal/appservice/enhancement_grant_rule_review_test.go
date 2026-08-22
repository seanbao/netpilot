package appservice

import (
	"context"
	"reflect"
	"strings"
	"testing"
	"time"

	mihomocompiler "github.com/seanbao/netpilot/internal/compiler/mihomo"
	"github.com/seanbao/netpilot/internal/model"
	"github.com/seanbao/netpilot/internal/routing"
)

// These are trusted composition-port unit fixtures, not real native adapters,
// target match receipts, Android verification or authorized execution proofs.
func enhancementRuleReviewTestFixture(t *testing.T, modify func(*RuntimeCatalogCapture, *RuntimeEnhancementCapture)) (*Service, EnhancementRuleGrantReviewRequest, *enhancementReviewTestReader, time.Time) {
	t.Helper()
	svc, groupReq, reader, now := enhancementReviewTestFixture(t, nil)
	for i := range reader.capture.Rules {
		row := &reader.capture.Rules[i]
		row.BindingOrdinal, row.RuleDescriptorKnown = uint32(i), true
		row.RuleKind = "Domain"
		if i < 3 {
			row.RuleValue = []string{"a.example", "b.example", "c.example"}[i]
		} else {
			row.RuleKind, row.RuleValue = "Match", ""
		}
	}
	reader.graph.Roots = append(reader.graph.Roots, RuntimeEnhancementRoot{Name: "DIRECT", ObjectID: "n1"})
	if modify != nil {
		modify(&reader.capture, &reader.graph)
	}
	// Re-admit through the production trusted-reader boundary; descriptors are
	// never supplied through the public review or confirmation request.
	config := runtimeConfigForMutationTest(t, svc, groupReq.ProfileID)
	accepted, err := svc.AdmitRuntimeRouteCatalog(context.Background(), RuntimeCatalogAdmissionRequest{ProfileID: groupReq.ProfileID,
		ExpectedStateVersion: config.StateVersion, ExpectedConfigurationRevision: config.ConfigurationRevision,
		ExpectedOwnerEpoch: reader.capture.Publication.OwnerEpoch, ExpectedArtifactSHA256: reader.capture.Publication.ArtifactSHA256,
		NowUnixMS: now.UnixMilli()}, reader)
	if err != nil {
		t.Fatal(err)
	}
	reader.graph.Publication = reader.capture.Publication
	return svc, EnhancementRuleGrantReviewRequest{ProfileID: groupReq.ProfileID, ExpectedStateVersion: accepted.SourceStateVersion,
		ExpectedConfigurationRevision: config.ConfigurationRevision, CatalogIdentitySHA256: accepted.Catalog.IdentitySHA256,
		BindingOrdinal: 0, Permissions: groupReq.Permissions}, reader, now
}

func enhancementRuleReviewNode(t *testing.T, capture *RuntimeCatalogCapture, graph *RuntimeEnhancementCapture) {
	t.Helper()
	row := &capture.Rules[1]
	row.OriginalAdapter, row.AdapterKind, row.AdapterIsGroup = "demo-ss-1", "Shadowsocks", false
	fingerprint, err := mihomocompiler.RuntimeRuleFingerprint("DOMAIN", "b.example", model.PathRef{Type: "node", Name: "demo-ss-1"})
	if err != nil {
		t.Fatal(err)
	}
	row.RuleFingerprint = fingerprint
	graph.Roots = append(graph.Roots, RuntimeEnhancementRoot{Name: "demo-ss-1", ObjectID: "n2"})
	graph.Objects = append(graph.Objects, RuntimeEnhancementObject{ObjectID: "n2", Name: "demo-ss-1", Kind: "Shadowsocks", Complete: true,
		SemanticSHA256: "sha256:" + strings.Repeat("b", 64), Direction: "proxy"})
	graph.ObjectCount = uint32(len(graph.Objects))
}

func TestEnhancementGrantRuleReviewPrivateOccurrenceAndNoConsent(t *testing.T) {
	svc, req, reader, now := enhancementRuleReviewTestFixture(t, nil)
	store := svc.stateStore()
	before, version := cloneStateFile(store.state), store.versionLocked()
	review, err := svc.previewEnhancementRuleGrant(context.Background(), req, func() time.Time { return now })
	if err != nil {
		t.Fatal(err)
	}
	rule := review.Scope.Rule
	if review.Scope.Kind != "rule" || review.Scope.Group != nil || review.Scope.Target != nil || rule == nil || rule.BindingOrdinal != 0 ||
		rule.RuleSpace != "main" || rule.Kind != "Domain" || rule.Value != "a.example" || rule.RuleFingerprint != reader.capture.Rules[0].RuleFingerprint ||
		rule.OriginalAdapterType != "group" || rule.OriginalAdapter != "AUTO" || rule.OriginalAdapterSHA256 != reader.graph.Objects[0].SemanticSHA256 ||
		rule.OriginalGroup == nil || *rule.OriginalGroup != enhancementGroupBinding("AUTO", reader.graph.Objects[0]) ||
		*review.Permissions.DirectToProxy || *review.Permissions.ProxyToDirect || *review.Permissions.ActiveProbe || *review.Permissions.Hedge {
		t.Fatal("rule review fabricated binding or inferred independent permissions")
	}
	if !reflect.DeepEqual(before, store.state) || store.versionLocked() != version || len(store.state.EnhancementGrants.Slots) != 0 {
		t.Fatal("review created consent or mutated committed state")
	}
	lease := store.enhancementGrantPreviews[review.ReviewID]
	review.Scope.Rule.Value, review.Scope.Rule.OriginalGroup.Name = "caller mutation", "caller group"
	reader.capture.Rules[0].RuleValue = "reader buffer mutation"
	if lease.Scope.Rule.Value != "a.example" || lease.Scope.Rule.OriginalGroup.Name != "AUTO" || lease.NativeRule.RuleValue != "a.example" ||
		store.runtimeCatalogAccepted.NativeRules[0].RuleValue != "a.example" {
		t.Fatal("caller or trusted-reader buffer mutated private accepted/review facts")
	}
}

func TestEnhancementGrantRuleReviewDuplicatePredicatesRemainSeparate(t *testing.T) {
	svc, req, _, now := enhancementRuleReviewTestFixture(t, func(c *RuntimeCatalogCapture, _ *RuntimeEnhancementCapture) {
		c.Rules[2] = c.Rules[0]
		c.Rules[2].BindingOrdinal, c.Rules[2].RuleIndex = 2, 2
	})
	first, err := svc.previewEnhancementRuleGrant(context.Background(), req, func() time.Time { return now })
	if err != nil {
		t.Fatal(err)
	}
	req.BindingOrdinal = 2
	second, err := svc.previewEnhancementRuleGrant(context.Background(), req, func() time.Time { return now.Add(time.Millisecond) })
	if err != nil {
		t.Fatal(err)
	}
	if first.Scope.Rule.RuleFingerprint != second.Scope.Rule.RuleFingerprint || first.Scope.Rule.Kind != second.Scope.Rule.Kind ||
		first.Scope.Rule.Value != second.Scope.Rule.Value || first.ScopeSHA256 == second.ScopeSHA256 || first.SlotRevision == second.SlotRevision {
		t.Fatal("identical predicates aliased actual output occurrences")
	}
}

func TestEnhancementGrantRuleReviewSubRuleOutputOrdinalNotRowIndex(t *testing.T) {
	svc, req, _, now := enhancementRuleReviewTestFixture(t, func(c *RuntimeCatalogCapture, _ *RuntimeEnhancementCapture) {
		for _, i := range []int{0, 1} {
			c.Rules[i].RuleIndex, c.Rules[i].RuleKind, c.Rules[i].RuleValue = 0, "SubRules", "(Domain,a.example),business"
		}
	})
	req.BindingOrdinal = 1
	no, yes := false, true
	req.Permissions.WithinOriginalGroup, req.Permissions.DirectToProxy = &no, &yes
	review, err := svc.previewEnhancementRuleGrant(context.Background(), req, func() time.Time { return now })
	if err != nil {
		t.Fatal(err)
	}
	if review.Scope.Rule.BindingOrdinal != 1 || review.Scope.Rule.Kind != "SubRules" || review.Scope.Rule.OriginalAdapter != "DIRECT" ||
		review.Scope.Rule.OriginalAdapterType != "direct" || review.Scope.Rule.OriginalGroup != nil {
		t.Fatal("rule index selected the wrong SUB-RULE output")
	}
}

func TestEnhancementGrantRuleReviewDirectNodeRequireIndependentChoices(t *testing.T) {
	for _, original := range []string{"direct", "node"} {
		t.Run(original, func(t *testing.T) {
			var modify func(*RuntimeCatalogCapture, *RuntimeEnhancementCapture)
			if original == "node" {
				modify = func(c *RuntimeCatalogCapture, g *RuntimeEnhancementCapture) { enhancementRuleReviewNode(t, c, g) }
			}
			svc, req, _, now := enhancementRuleReviewTestFixture(t, modify)
			req.BindingOrdinal = 1
			if _, err := svc.previewEnhancementRuleGrant(context.Background(), req, func() time.Time { return now }); err == nil {
				t.Fatal("direct/node granted within-group semantics")
			}
			no, yes := false, true
			req.Permissions.WithinOriginalGroup = &no
			if original == "direct" {
				req.Permissions.DirectToProxy = &yes
			} else {
				req.Permissions.ProxyToDirect = &yes
			}
			review, err := svc.previewEnhancementRuleGrant(context.Background(), req, func() time.Time { return now.Add(time.Millisecond) })
			if err != nil {
				t.Fatal(err)
			}
			if review.Scope.Rule.OriginalAdapterType != original || review.Scope.Rule.OriginalGroup != nil || review.OriginalGroup.Name != "" ||
				*review.Permissions.WithinOriginalGroup || len(review.Permissions.OtherGroups) != 0 || *review.Permissions.ActiveProbe || *review.Permissions.Hedge ||
				original == "direct" && *review.Permissions.ProxyToDirect || original == "node" && *review.Permissions.DirectToProxy {
				t.Fatal("direction permission inferred group, opposite direction, probe or hedge")
			}
		})
	}
}

func TestEnhancementGrantRuleReviewRejectsUnknownOrNonExecutableBindings(t *testing.T) {
	for name, alter := range map[string]func(*EnhancementRuleGrantReviewRequest, *runtimeCatalogAccepted, *enhancementReviewTestReader){
		"unknown_ordinal": func(q *EnhancementRuleGrantReviewRequest, _ *runtimeCatalogAccepted, _ *enhancementReviewTestReader) {
			q.BindingOrdinal = 99
		},
		"ordinal_capacity": func(q *EnhancementRuleGrantReviewRequest, _ *runtimeCatalogAccepted, _ *enhancementReviewTestReader) {
			q.BindingOrdinal = routing.MaxRouteCatalogBindings
		},
		"unknown_descriptor": func(_ *EnhancementRuleGrantReviewRequest, a *runtimeCatalogAccepted, _ *enhancementReviewTestReader) {
			a.NativeRules[0].RuleDescriptorKnown = false
		},
		"missing_kind": func(_ *EnhancementRuleGrantReviewRequest, a *runtimeCatalogAccepted, _ *enhancementReviewTestReader) {
			a.NativeRules[0].RuleKind = ""
		},
		"unsupported_kind": func(_ *EnhancementRuleGrantReviewRequest, a *runtimeCatalogAccepted, _ *enhancementReviewTestReader) {
			a.NativeRules[0].RuleKind = "Unknown"
		},
		"missing_value": func(_ *EnhancementRuleGrantReviewRequest, a *runtimeCatalogAccepted, _ *enhancementReviewTestReader) {
			a.NativeRules[0].RuleValue = ""
		},
		"oversize_value": func(_ *EnhancementRuleGrantReviewRequest, a *runtimeCatalogAccepted, _ *enhancementReviewTestReader) {
			a.NativeRules[0].RuleValue = strings.Repeat("a", 1025)
		},
		"disabled": func(_ *EnhancementRuleGrantReviewRequest, a *runtimeCatalogAccepted, _ *enhancementReviewTestReader) {
			a.NativeRules[0].Disabled = true
		},
		"reject": func(_ *EnhancementRuleGrantReviewRequest, a *runtimeCatalogAccepted, _ *enhancementReviewTestReader) {
			a.NativeRules[0].Disposition = routing.RouteCatalogReject
		},
		"managed": func(_ *EnhancementRuleGrantReviewRequest, a *runtimeCatalogAccepted, _ *enhancementReviewTestReader) {
			a.NativeRules[0].Disposition = routing.RouteCatalogManaged
		},
		"unknown_disposition": func(_ *EnhancementRuleGrantReviewRequest, a *runtimeCatalogAccepted, _ *enhancementReviewTestReader) {
			a.NativeRules[0].Disposition = routing.RouteCatalogUnknown
		},
		"unavailable": func(_ *EnhancementRuleGrantReviewRequest, a *runtimeCatalogAccepted, _ *enhancementReviewTestReader) {
			a.NativeRules[0].Disposition = routing.RouteCatalogUnavailable
		},
		"special_proxy": func(_ *EnhancementRuleGrantReviewRequest, a *runtimeCatalogAccepted, _ *enhancementReviewTestReader) {
			a.NativeRules[0].ResolutionKind = routing.RuleResolutionSpecialProxy
		},
		"engine_mode": func(_ *EnhancementRuleGrantReviewRequest, a *runtimeCatalogAccepted, _ *enhancementReviewTestReader) {
			a.NativeRules[0].ResolutionKind = routing.RuleResolutionEngineMode
		},
		"native_unavailable_dependency": func(_ *EnhancementRuleGrantReviewRequest, a *runtimeCatalogAccepted, _ *enhancementReviewTestReader) {
			a.NativeRules[0].Dependencies = []routing.RouteCatalogDependency{{Available: false}}
		},
		"core_unavailable_dependency": func(_ *EnhancementRuleGrantReviewRequest, a *runtimeCatalogAccepted, _ *enhancementReviewTestReader) {
			a.Catalog.Rules[0].Dependencies = []routing.RouteCatalogDependency{{Available: false}}
		},
		"core_unbound": func(_ *EnhancementRuleGrantReviewRequest, a *runtimeCatalogAccepted, _ *enhancementReviewTestReader) {
			a.Catalog.Rules = nil
		},
		"duplicate_ordinal": func(_ *EnhancementRuleGrantReviewRequest, a *runtimeCatalogAccepted, _ *enhancementReviewTestReader) {
			a.NativeRules[2].BindingOrdinal = 0
		},
		"fake_group_flag": func(_ *EnhancementRuleGrantReviewRequest, a *runtimeCatalogAccepted, _ *enhancementReviewTestReader) {
			a.NativeRules[0].AdapterIsGroup = false
		},
		"fake_adapter_kind": func(_ *EnhancementRuleGrantReviewRequest, a *runtimeCatalogAccepted, _ *enhancementReviewTestReader) {
			a.NativeRules[0].AdapterKind = "Socks5"
		},
		"fake_root_name": func(_ *EnhancementRuleGrantReviewRequest, _ *runtimeCatalogAccepted, r *enhancementReviewTestReader) {
			r.graph.Objects[0].Name = "OTHER"
		},
		"duplicate_root": func(_ *EnhancementRuleGrantReviewRequest, _ *runtimeCatalogAccepted, r *enhancementReviewTestReader) {
			r.graph.Roots = append(r.graph.Roots, r.graph.Roots[0])
		},
		"duplicate_object": func(_ *EnhancementRuleGrantReviewRequest, _ *runtimeCatalogAccepted, r *enhancementReviewTestReader) {
			r.graph.Objects = append(r.graph.Objects, r.graph.Objects[0])
		},
		"same_other_group": func(q *EnhancementRuleGrantReviewRequest, _ *runtimeCatalogAccepted, _ *enhancementReviewTestReader) {
			q.Permissions.OtherGroupNames = []string{"AUTO"}
		},
		"unknown_other_group": func(q *EnhancementRuleGrantReviewRequest, _ *runtimeCatalogAccepted, _ *enhancementReviewTestReader) {
			q.Permissions.OtherGroupNames = []string{"GLOBAL"}
		},
		"missing_choice": func(q *EnhancementRuleGrantReviewRequest, _ *runtimeCatalogAccepted, _ *enhancementReviewTestReader) {
			q.Permissions.ActiveProbe = nil
		},
		"all_denied": func(q *EnhancementRuleGrantReviewRequest, _ *runtimeCatalogAccepted, _ *enhancementReviewTestReader) {
			no := false
			q.Permissions.WithinOriginalGroup = &no
		},
	} {
		t.Run(name, func(t *testing.T) {
			svc, req, r, now := enhancementRuleReviewTestFixture(t, nil)
			store := svc.stateStore()
			alter(&req, store.runtimeCatalogAccepted, r)
			if _, err := svc.previewEnhancementRuleGrant(context.Background(), req, func() time.Time { return now }); err == nil {
				t.Fatal("unknown/non-executable binding or implicit permission admitted")
			}
			if len(store.enhancementGrantPreviews) != 0 || len(store.state.EnhancementGrants.Slots) != 0 {
				t.Fatal("rejected review retained consent or capability")
			}
		})
	}
}

func TestEnhancementGrantRuleReviewConfirmIsDesiredOnlyAndReplayDoesNotRefresh(t *testing.T) {
	svc, req, _, now := enhancementRuleReviewTestFixture(t, nil)
	review, err := svc.previewEnhancementRuleGrant(context.Background(), req, func() time.Time { return now })
	if err != nil {
		t.Fatal(err)
	}
	command := mutationRequestForTest(t, now, 860001, CoreMutationConfirmEnhancementGrant,
		confirmEnhancementGrantMutationPayload{ProfileID: req.ProfileID, ReviewID: review.ReviewID, ReviewSHA256: review.ReviewSHA256,
			ExpectedCollectionRevision: review.CollectionRevision, ExpectedSlotRevision: review.SlotRevision})
	outcome, err := svc.executeCoreMutationAt(context.Background(), command, now.Add(time.Millisecond))
	if err != nil || outcome == nil || outcome.State != MutationStateCommitted || outcome.EnhancementGrant == nil {
		t.Fatalf("confirm: %v %+v", err, outcome)
	}
	store := svc.stateStore()
	read, err := svc.ReadEnhancementGrants(context.Background(), req.ProfileID)
	if err != nil || len(read.Slots) != 1 || !reflect.DeepEqual(read.Slots[0].Record.Scope, review.Scope) ||
		!reflect.DeepEqual(read.Slots[0].Record.Permissions, review.Permissions) || read.Slots[0].Record.Origin != "explicit_review_confirm" ||
		read.Slots[0].Record.Source.ConfigurationRevision != review.ConfigurationRevision || len(store.enhancementGrantPreviews) != 0 {
		t.Fatal("confirmation changed reviewed binding/permissions or retained ephemeral review")
	}
	config := runtimeConfigForMutationTest(t, svc, req.ProfileID)
	if len(config.DecisionCache) != 0 || len(store.runtimeCatalogIssued) != 0 {
		t.Fatal("desired confirmation fabricated target learning or executable route")
	}
	store.runtimeCatalogAccepted = nil
	replayed, err := svc.executeCoreMutationAt(context.Background(), command, now.Add(31*time.Second))
	if err != nil || !replayed.Replayed || replayed.EnhancementGrant.RecordID != outcome.EnhancementGrant.RecordID || len(store.enhancementGrantPreviews) != 0 {
		t.Fatal("desired journal replay attempted to reissue native authority")
	}
}

func TestEnhancementGrantRuleReviewAcceptedOccurrenceABAPermanentlyConsumesLease(t *testing.T) {
	for _, change := range []string{"ordinal", "descriptor", "adapter", "dependency"} {
		t.Run(change, func(t *testing.T) {
			svc, req, _, now := enhancementRuleReviewTestFixture(t, nil)
			review, err := svc.previewEnhancementRuleGrant(context.Background(), req, func() time.Time { return now })
			if err != nil {
				t.Fatal(err)
			}
			store := svc.stateStore()
			lease := store.enhancementGrantPreviews[review.ReviewID]
			original := *cloneEnhancementReviewNativeRule(&store.runtimeCatalogAccepted.NativeRules[0])
			switch change {
			case "ordinal":
				store.runtimeCatalogAccepted.NativeRules[0].BindingOrdinal = 31
			case "descriptor":
				store.runtimeCatalogAccepted.NativeRules[0].RuleValue = "different.example"
			case "adapter":
				store.runtimeCatalogAccepted.NativeRules[0].OriginalAdapter = "DIRECT"
			case "dependency":
				store.runtimeCatalogAccepted.NativeRules[0].Dependencies = []routing.RouteCatalogDependency{{Name: "missing", Available: false}}
			}
			if err := validateEnhancementGrantReviewLeaseLocked(context.Background(), store, lease, now.Add(time.Millisecond)); err == nil {
				t.Fatal("private accepted occurrence change did not retire review")
			}
			store.runtimeCatalogAccepted.NativeRules[0] = original
			if err := validateEnhancementGrantReviewLeaseLocked(context.Background(), store, lease, now.Add(2*time.Millisecond)); err == nil || len(store.enhancementGrantPreviews) != 0 {
				t.Fatal("native row ABA revived consumed review")
			}
		})
	}
}

func TestEnhancementGrantRuleReviewImportedPendingNeverSilentlyRebinds(t *testing.T) {
	svc, req, _, now := enhancementRuleReviewTestFixture(t, nil)
	review, err := svc.previewEnhancementRuleGrant(context.Background(), req, func() time.Time { return now })
	if err != nil {
		t.Fatal(err)
	}
	store := svc.stateStore()
	// Storage-only imported provenance: this seed deliberately does not prove
	// native permission. An identical new review may not silently replace it.
	record := enhancementFixtureRecord(t, store.state, store.version.Lineage, req.ProfileID)
	record.Scope, record.Permissions = review.Scope, review.Permissions
	record.Source.ProfileID, record.Source.ConfigurationRevision = "foreign-storage-profile", "sha256:"+strings.Repeat("f", 64)
	record.CreatedAtUnixMS, record.IdentitySHA256 = now.UnixMilli(), ""
	record.IdentitySHA256 = enhancementGrantRecordSHA256(record)
	store.mu.Lock()
	err = store.mutateAndSaveLocked(func() {
		v := cloneEnhancementGrants(store.state.EnhancementGrants)
		v.Epoch, v.ClockUnixMS = record.Revision, now.Add(time.Millisecond).UnixMilli()
		v.Slots = append(v.Slots, model.EnhancementGrantSlot{ProfileID: req.ProfileID, ScopeSHA256: review.ScopeSHA256, Revision: record.Revision,
			State: model.EnhancementGrantImportedPendingReview, Reason: "storage_only_imported_provenance", ChangedAtUnixMS: v.ClockUnixMS, Record: &record})
		store.state.EnhancementGrants, store.enhancementGrantPreviews = v, nil
	})
	store.mu.Unlock()
	if err != nil {
		t.Fatal(err)
	}
	before := cloneEnhancementGrants(store.state.EnhancementGrants)
	req.ExpectedStateVersion = store.versionLocked()
	if _, err := svc.previewEnhancementRuleGrant(context.Background(), req, func() time.Time { return now.Add(2 * time.Millisecond) }); err == nil ||
		!reflect.DeepEqual(before, store.state.EnhancementGrants) || len(store.enhancementGrantPreviews) != 0 {
		t.Fatal("imported pending metadata silently became a new reviewed grant or lost provenance")
	}
}

func TestEnhancementGrantRuleReviewTargetArmCannotBeConfirmed(t *testing.T) {
	svc, req, _, now := enhancementRuleReviewTestFixture(t, nil)
	review, err := svc.previewEnhancementRuleGrant(context.Background(), req, func() time.Time { return now })
	if err != nil {
		t.Fatal(err)
	}
	store := svc.stateStore()
	lease := store.enhancementGrantPreviews[review.ReviewID]
	lease.Scope = model.EnhancementGrantScope{Kind: "target", Target: &model.EnhancementGrantTargetBinding{
		Kind: "domain", Value: "a.example", Port: 443, Protocol: "tcp", Family: "any", Rule: *review.Scope.Rule}}
	lease.Review.Scope, lease.Review.ScopeSHA256 = lease.Scope, enhancementGrantScopeSHA256(lease.Scope)
	lease.Review.SlotRevision = enhancementGrantSlotRevision(store.state.EnhancementGrants, store.version.Lineage, req.ProfileID, lease.Review.ScopeSHA256)
	lease.Review.ReviewSHA256 = enhancementGrantReviewSHA256(lease)
	store.enhancementGrantPreviews[review.ReviewID] = lease
	command := mutationRequestForTest(t, now, 860002, CoreMutationConfirmEnhancementGrant,
		confirmEnhancementGrantMutationPayload{ProfileID: req.ProfileID, ReviewID: review.ReviewID, ReviewSHA256: lease.Review.ReviewSHA256,
			ExpectedCollectionRevision: lease.Review.CollectionRevision, ExpectedSlotRevision: lease.Review.SlotRevision})
	outcome, err := svc.executeCoreMutationAt(context.Background(), command, now.Add(time.Millisecond))
	if err != nil || outcome.State != MutationStateRejectedTerminal || len(store.state.EnhancementGrants.Slots) != 0 {
		t.Fatal("target assertion without actual first-match receipt became consent")
	}
}
