package mihomo

import (
	"context"
	"reflect"
	"testing"
	"time"

	"github.com/metacubex/mihomo/common/ruleauthority"
	C "github.com/metacubex/mihomo/constant"
	"github.com/metacubex/mihomo/tunnel"
	"github.com/seanbao/netpilot/internal/appservice"
	"github.com/seanbao/netpilot/internal/model"
)

// These tests cross the real issued artifact, Mihomo parser, schema-2 native
// rule descriptor, trusted reader, Core preview and public journal command.
// The retained TUN is a host fixture, NOT Android/VPN or enhanced-route proof.
// No rule is matched for a target, no path is dialed, and no grant is seeded.
func TestEnhancementRuleGrantActualNativeIntegration(t *testing.T) {
	for _, tc := range []struct {
		name, kind, value, adapter, adapterType string
		ordinal                                 uint32
		within, directToProxy                   bool
		otherGroups                             []string
	}{
		{"first_direct_descriptor_confirm_is_desired_only", "Domain", "direct.example", "DIRECT", "direct", 0, false, true, []string{"Review"}},
		{"first_match_descriptor_confirm_is_desired_only", "Match", "", "Review", "group", 2, true, false, []string{}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			f := newEnhancementGrantNativeFixture(t)
			ctx := context.Background()
			before := enhancementGrantNativeConfig(t, f.service, f.profile.ID)
			source := ruleauthority.Read()
			choices := readEnhancementRuleNativeChoices(t, f, before, source)
			choice := choices[tc.ordinal]
			deny := false
			review, err := f.service.PreviewEnhancementRuleGrant(ctx, appservice.EnhancementRuleGrantReviewRequest{
				ProfileID: f.profile.ID, ExpectedStateVersion: before.StateVersion, ExpectedConfigurationRevision: before.ConfigurationRevision,
				CatalogIdentitySHA256: f.catalog.Catalog.IdentitySHA256, BindingOrdinal: choice.BindingOrdinal,
				Permissions: appservice.EnhancementGrantPermissionIntent{WithinOriginalGroup: &tc.within, OtherGroupNames: tc.otherGroups,
					DirectToProxy: &tc.directToProxy, ProxyToDirect: &deny, ActiveProbe: &deny, Hedge: &deny}})
			if err != nil {
				t.Fatal(err)
			}
			if review.Scope.Kind != "rule" || review.Scope.Rule == nil || review.Scope.Group != nil || review.Scope.Target != nil {
				t.Fatalf("preview manufactured a different scope or target match: %+v", review.Scope)
			}
			binding := review.Scope.Rule
			if binding.RuleSpace != "main" || binding.BindingOrdinal != tc.ordinal || binding.Kind != tc.kind || binding.Value != tc.value ||
				binding.RuleFingerprint != choice.RuleFingerprint || binding.RuleFingerprint != f.catalog.Catalog.Rules[tc.ordinal].RuleFingerprint ||
				binding.Kind != choice.Kind || binding.Value != choice.Value || binding.OriginalAdapter != choice.OriginalAdapter || binding.OriginalAdapter != tc.adapter || binding.OriginalAdapterType != tc.adapterType {
				t.Fatalf("review lost exact actual native descriptor/occurrence: %+v", binding)
			}
			assertEnhancementRuleNativeCaptureBinding(t, f, review)
			if tc.adapterType == "group" {
				if binding.OriginalGroup == nil || binding.OriginalGroup.Name != "Review" || binding.OriginalGroup.SemanticSHA256 != binding.OriginalAdapterSHA256 ||
					review.OriginalGroup.Name != "Review" || review.OriginalGroup.RawSelected != "Inner" || review.OriginalGroup.SelectionMode != "selector" || review.OriginalGroup.EffectiveMemberCount != 2 {
					t.Fatal("MATCH review did not preserve the actual original nested manual group")
				}
			} else if binding.OriginalGroup != nil || !reflect.DeepEqual(review.OriginalGroup, appservice.EnhancementGrantOriginalGroup{}) {
				t.Fatal("ordinary DIRECT descriptor borrowed a fabricated original group")
			}
			if review.Permissions.WithinOriginalGroup == nil || *review.Permissions.WithinOriginalGroup != tc.within ||
				review.Permissions.DirectToProxy == nil || *review.Permissions.DirectToProxy != tc.directToProxy ||
				review.Permissions.ProxyToDirect == nil || *review.Permissions.ProxyToDirect || review.Permissions.ActiveProbe == nil || *review.Permissions.ActiveProbe ||
				review.Permissions.Hedge == nil || *review.Permissions.Hedge || len(review.Permissions.OtherGroups) != len(tc.otherGroups) {
				t.Fatal("descriptor review changed explicit cross-group/direction/probe/hedge choices")
			}
			for i, group := range review.Permissions.OtherGroups {
				if group.Name != tc.otherGroups[i] || group.SemanticSHA256 == "" || group.MemberSetSHA256 == "" {
					t.Fatal("explicit other group was not bound to actual captured semantics")
				}
			}
			if after := enhancementGrantNativeConfig(t, f.service, f.profile.ID); !reflect.DeepEqual(before, after) {
				t.Fatal("read-only first native rule preview changed desired configuration")
			}
			req := enhancementGrantNativeConfirm(t, f, review, 42002+uint64(tc.ordinal))
			outcome, err := f.service.ExecuteCoreMutation(ctx, req)
			if err != nil || outcome == nil || outcome.State != appservice.MutationStateCommitted || !outcome.Terminal || outcome.Replayed ||
				outcome.EnhancementGrant == nil || outcome.EnhancementGrant.State != model.EnhancementGrantActive {
				t.Fatalf("public native-backed rule confirmation: %v %+v", err, outcome)
			}
			grants, err := f.service.ReadEnhancementGrants(ctx, f.profile.ID)
			if err != nil || len(grants.Slots) != 1 || grants.Slots[0].Record == nil {
				t.Fatalf("public confirmed desired rule read: %v %+v", err, grants)
			}
			slot, record := grants.Slots[0], grants.Slots[0].Record
			if slot.State != model.EnhancementGrantActive || slot.ScopeSHA256 != review.ScopeSHA256 || record.Origin != "explicit_review_confirm" ||
				record.ID != outcome.EnhancementGrant.RecordID || record.Revision != outcome.EnhancementGrant.Revision || record.IdentitySHA256 != outcome.EnhancementGrant.RecordSHA256 ||
				record.Source.ProfileID != f.profile.ID || record.Source.ContentSHA256 != f.profile.ContentSHA256 || record.Source.ConfigurationRevision != before.ConfigurationRevision ||
				record.ReviewSHA256 != review.ReviewSHA256 || !reflect.DeepEqual(record.Scope, review.Scope) || !reflect.DeepEqual(record.Permissions, review.Permissions) {
				t.Fatalf("confirmed desired rule changed occurrence, provenance or choices: %+v", record)
			}
			replay, err := f.service.ExecuteCoreMutation(ctx, req)
			if err != nil || replay == nil || !replay.Replayed || replay.State != appservice.MutationStateCommitted || replay.StateVersion != outcome.StateVersion ||
				!reflect.DeepEqual(replay.EnhancementGrant, outcome.EnhancementGrant) {
				t.Fatalf("journal replay reacquired or changed confirmation: %v %+v", err, replay)
			}
			again, err := f.service.ReadEnhancementGrants(ctx, f.profile.ID)
			if err != nil || !reflect.DeepEqual(grants, again) {
				t.Fatal("terminal replay mutated desired rule metadata")
			}
			grants.Slots[0].Record.Scope.Rule.Kind = "caller-mutated-descriptor"
			*grants.Slots[0].Record.Permissions.DirectToProxy = !tc.directToProxy
			detached, err := f.service.ReadEnhancementGrants(ctx, f.profile.ID)
			if err != nil || !reflect.DeepEqual(again, detached) {
				t.Fatal("public read leaked mutable descriptor or permission pointers")
			}
			config := enhancementGrantNativeConfig(t, f.service, f.profile.ID)
			if config.ConfigurationRevision != before.ConfigurationRevision || !reflect.DeepEqual(config.Profile, f.profile) || len(config.DecisionCache) != 0 {
				t.Fatal("rule confirmation changed original imported source or created a target choice")
			}
			plans, err := f.service.BuildRuntimeCatalogRoutePlans(ctx, appservice.RuntimeCatalogPlanRequest{ProfileID: f.profile.ID,
				ExpectedStateVersion: config.StateVersion, CatalogIdentitySHA256: f.catalog.Catalog.IdentitySHA256, NowUnixMS: time.Now().UnixMilli(),
				NetworkContext: &model.RuntimeNetworkContextObservation{AndroidNetworkGeneration: 7, Revision: 3, Transport: "wifi", IPv4Available: true, DNSEpoch: 3, RouteEpoch: 3}})
			if err != nil || plans.BaselineSnapshot.CatalogExecution == nil || plans.BaselineSnapshot.CatalogExecution.AutomaticRoutingState.GrantsAutomaticRouting() ||
				len(plans.TargetPlans) != 0 || len(plans.Templates) != 2 || len(plans.BaselineSnapshot.Entries) != 0 {
				t.Fatalf("desired rule confirmation became global automatic execution: %v %+v", err, plans)
			}
			for _, template := range plans.Templates {
				if len(template.OrderedCandidates) != 1 || template.OrderedCandidates[0] != template.OriginalPath || template.Secondary != nil || template.HedgeDelayMS != 0 {
					t.Fatalf("desired metadata broadened original-first execution order: %+v", template)
				}
			}
			assertEnhancementRuleNativeOriginalUnchanged(t, f, source)
		})
	}
	t.Run("actual_reject_and_invalid_occurrence_cannot_be_reviewed", func(t *testing.T) {
		f := newEnhancementGrantNativeFixture(t)
		ctx := context.Background()
		before := enhancementGrantNativeConfig(t, f.service, f.profile.ID)
		source := ruleauthority.Read()
		readEnhancementRuleNativeChoices(t, f, before, source)
		allow, deny := true, false
		base := appservice.EnhancementRuleGrantReviewRequest{ProfileID: f.profile.ID, ExpectedStateVersion: before.StateVersion,
			ExpectedConfigurationRevision: before.ConfigurationRevision, CatalogIdentitySHA256: f.catalog.Catalog.IdentitySHA256,
			Permissions: appservice.EnhancementGrantPermissionIntent{WithinOriginalGroup: &deny, OtherGroupNames: []string{"Review"},
				DirectToProxy: &allow, ProxyToDirect: &deny, ActiveProbe: &deny, Hedge: &deny}}
		for _, ordinal := range []uint32{1, 3, ^uint32(0)} {
			req := base
			req.BindingOrdinal = ordinal
			if _, err := f.service.PreviewEnhancementRuleGrant(ctx, req); err == nil {
				t.Fatalf("REJECT or unavailable/out-of-bound native occurrence %d became grant scope", ordinal)
			}
		}
		missing := base
		missing.Permissions.Hedge = nil
		if _, err := f.service.PreviewEnhancementRuleGrant(ctx, missing); err == nil {
			t.Fatal("missing explicit permission was silently converted to denial")
		}
		fabricatedGroup := base
		fabricatedGroup.Permissions.WithinOriginalGroup = &allow
		if _, err := f.service.PreviewEnhancementRuleGrant(ctx, fabricatedGroup); err == nil {
			t.Fatal("ordinary DIRECT rule acquired fabricated within-group authority")
		}
		grants, err := f.service.ReadEnhancementGrants(ctx, f.profile.ID)
		if err != nil || len(grants.Slots) != 0 || !reflect.DeepEqual(before, enhancementGrantNativeConfig(t, f.service, f.profile.ID)) {
			t.Fatal("invalid rule review mutated desired grants or configuration")
		}
		assertEnhancementRuleNativeOriginalUnchanged(t, f, source)
	})
	t.Run("actual_nested_manual_aba_rejects_old_rule_review", func(t *testing.T) {
		f := newEnhancementGrantNativeFixture(t)
		ctx := context.Background()
		config := enhancementGrantNativeConfig(t, f.service, f.profile.ID)
		choices := readEnhancementRuleNativeChoices(t, f, config, ruleauthority.Read())
		allow, deny := true, false
		req := appservice.EnhancementRuleGrantReviewRequest{ProfileID: f.profile.ID, ExpectedStateVersion: config.StateVersion,
			ExpectedConfigurationRevision: config.ConfigurationRevision, CatalogIdentitySHA256: f.catalog.Catalog.IdentitySHA256, BindingOrdinal: choices[2].BindingOrdinal,
			Permissions: appservice.EnhancementGrantPermissionIntent{WithinOriginalGroup: &allow, OtherGroupNames: []string{},
				DirectToProxy: &deny, ProxyToDirect: &deny, ActiveProbe: &deny, Hedge: &deny}}
		review, err := f.service.PreviewEnhancementRuleGrant(ctx, req)
		if err != nil {
			t.Fatal(err)
		}
		source := ruleauthority.Read()
		f.inner.ForceSet("DIRECT")
		f.inner.ForceSet("local-proxy")
		if ruleauthority.Current(source) {
			t.Fatal("real manual selection ABA did not invalidate original native source")
		}
		command := enhancementGrantNativeConfirm(t, f, review, 42009)
		outcome, err := f.service.ExecuteCoreMutation(ctx, command)
		if err != nil || outcome == nil || !outcome.Terminal || outcome.State != appservice.MutationStateRejectedTerminal || outcome.ErrorCode != "conflict" || outcome.EnhancementGrant != nil {
			t.Fatalf("old rule review survived actual nested manual source ABA: %v %+v", err, outcome)
		}
		grants, err := f.service.ReadEnhancementGrants(ctx, f.profile.ID)
		if err != nil || len(grants.Slots) != 0 {
			t.Fatal("rejected actual rule review produced desired authorization")
		}
		replay, err := f.service.ExecuteCoreMutation(ctx, command)
		if err != nil || replay == nil || !replay.Replayed || replay.State != outcome.State || replay.ErrorCode != outcome.ErrorCode || replay.EnhancementGrant != nil || replay.StateVersion != outcome.StateVersion {
			t.Fatalf("rejected replay revived native rule consent: %v %+v", err, replay)
		}
		req.ExpectedStateVersion = enhancementGrantNativeConfig(t, f.service, f.profile.ID).StateVersion
		if _, err := f.service.PreviewEnhancementRuleGrant(ctx, req); err == nil {
			t.Fatal("stale admitted catalog silently reacquired rule review authority")
		}
		assertEnhancementRuleNativeOriginalUnchanged(t, f, ruleauthority.Read())
	})
}

// Public choices supply real captured occurrence references without creating
// an enhancement read slot, consent or a target-first-match assertion.
func readEnhancementRuleNativeChoices(t *testing.T, f enhancementGrantNativeFixture, config model.RuntimeConfig, source ruleauthority.Token) map[uint32]appservice.EnhancementRuleChoice {
	t.Helper()
	result := map[uint32]appservice.EnhancementRuleChoice{}
	for _, expected := range []struct {
		ordinal                          uint32
		kind, value, adapter, nativeKind string
		isGroup                          bool
	}{
		{0, "Domain", "direct.example", "DIRECT", "Direct", false},
		{2, "Match", "", "Review", "Selector", true},
	} {
		req := appservice.EnhancementRuleChoicesRequest{ProfileID: f.profile.ID, ExpectedStateVersion: config.StateVersion,
			ExpectedConfigurationRevision: config.ConfigurationRevision, CatalogIdentitySHA256: f.catalog.Catalog.IdentitySHA256,
			Offset: expected.ordinal, Limit: 1}
		page, err := f.service.ReadEnhancementRuleChoices(context.Background(), req)
		if err != nil || page.ProfileID != f.profile.ID || page.SourceStateVersion != config.StateVersion || page.ConfigurationRevision != config.ConfigurationRevision ||
			page.CatalogIdentitySHA256 != f.catalog.Catalog.IdentitySHA256 || page.TotalBindings != 3 || page.NextOffset != expected.ordinal+1 || len(page.Choices) != 1 {
			t.Fatalf("public current native rule choice page: %v %+v", err, page)
		}
		choice := page.Choices[0]
		if !choice.DescriptorKnown || choice.BindingOrdinal != expected.ordinal || choice.RuleSpace != "main" || choice.RuleIndex != expected.ordinal ||
			choice.Kind != expected.kind || choice.Value != expected.value || choice.OriginalAdapter != expected.adapter || choice.AdapterKind != expected.nativeKind ||
			choice.AdapterIsGroup != expected.isGroup || choice.Disabled || choice.Disposition != "route" || choice.RuleFingerprint != f.catalog.Catalog.Rules[expected.ordinal].RuleFingerprint {
			t.Fatalf("public page did not preserve actual descriptor/occurrence/output: %+v", choice)
		}
		result[choice.BindingOrdinal] = choice
		originalPage := page
		originalPage.Choices = append([]appservice.EnhancementRuleChoice{}, page.Choices...)
		page.Choices[0].Kind, page.Choices[0].RuleFingerprint = "caller-mutated-kind", "caller-mutated-fingerprint"
		again, err := f.service.ReadEnhancementRuleChoices(context.Background(), req)
		if err != nil || !reflect.DeepEqual(originalPage, again) {
			t.Fatal("public choices leaked mutable private native descriptor state")
		}
	}
	operations.Lock()
	inspection := currentRouteNativeInspection
	operations.Unlock()
	if inspection != nil || !reflect.DeepEqual(config, enhancementGrantNativeConfig(t, f.service, f.profile.ID)) {
		t.Fatal("public rule display choices pre-created first enhancement capture or mutated desired state")
	}
	grants, err := f.service.ReadEnhancementGrants(context.Background(), f.profile.ID)
	if err != nil || len(grants.Slots) != 0 {
		t.Fatal("public display choice read created rule consent")
	}
	assertEnhancementRuleNativeOriginalUnchanged(t, f, source)
	return result
}

func assertEnhancementRuleNativeCaptureBinding(t *testing.T, f enhancementGrantNativeFixture, review appservice.EnhancementGrantReview) {
	t.Helper()
	inspection := f.privateReviewSession(t)
	operations.Lock()
	defer operations.Unlock()
	native, owner := currentRouteAuthorityRead, currentRouteAuthorityOwner.Load()
	if currentRouteNativeInspection != nil || inspection.catalog != native || inspection.owner != owner || native == nil || owner == nil ||
		inspection.header.CatalogCaptureID != native.header.CaptureID || inspection.header.Source != native.header.Source ||
		inspection.header.LoadedArtifactSHA256 != owner.ArtifactSHA256 || inspection.header.NativeRuntimeToken != owner.RuntimeToken || inspection.header.OwnerEpoch != owner.OwnerEpoch {
		t.Fatal("rule preview changed the global slot or lost its exact private source/catalog/owner binding")
	}
	if native.header.SchemaVersion != 2 || review.ValidUntilUnixMS <= inspection.header.IssuedAtUnixMS ||
		review.ValidUntilUnixMS > inspection.header.ValidUntilUnixMS || inspection.header.IssuedAtUnixMS <= 0 {
		t.Fatal("first rule preview did not retain schema-2 actual source/native issuance deadline")
	}
	binding := review.Scope.Rule
	rows, err := native.catalog.Page(0, tunnel.MaxRouteAuthorityPageSize)
	if err != nil || int(binding.BindingOrdinal) >= len(rows) {
		t.Fatal("actual native rule occurrence unavailable after preview")
	}
	row := rows[binding.BindingOrdinal]
	if !row.RuleDescriptorKnown || row.BindingOrdinal != binding.BindingOrdinal || row.RuleSpace != binding.RuleSpace || row.RuleFingerprint != binding.RuleFingerprint ||
		row.RuleKind != binding.Kind || row.RuleValue != binding.Value || row.OriginalAdapter != binding.OriginalAdapter {
		t.Fatalf("review descriptor differs from exact actual parsed native occurrence: %+v %+v", row, binding)
	}
	roots, err := inspection.inspection.Roots()
	if err != nil {
		t.Fatal(err)
	}
	objects, err := inspection.inspection.Page(0, tunnel.MaxRouteAuthorityPageSize)
	if err != nil {
		t.Fatal(err)
	}
	var objectID string
	for _, root := range roots {
		if root.Name == binding.OriginalAdapter {
			objectID = root.ObjectID
		}
	}
	found := false
	for _, object := range objects {
		if object.ObjectID == objectID {
			found = object.Complete && object.SemanticSHA256 == binding.OriginalAdapterSHA256
			if binding.OriginalGroup != nil && (object.MemberSetSHA256 != binding.OriginalGroup.MemberSetSHA256 || object.SemanticSHA256 != binding.OriginalGroup.SemanticSHA256) {
				t.Fatal("rule original group binding differs from actual native ordered member semantics")
			}
		}
	}
	if !found {
		t.Fatal("rule original adapter semantic hash did not originate in actual private native capture")
	}
}

func assertEnhancementRuleNativeOriginalUnchanged(t *testing.T, f enhancementGrantNativeFixture, source ruleauthority.Token) {
	t.Helper()
	outer, err := f.outer.RouteNativeGroupInspection()
	if err != nil || outer.RawSelected != "Inner" || !ruleauthority.Current(source) {
		t.Fatal("rule review or confirmation changed actual outer manual selection/native source")
	}
	inner, err := f.inner.RouteNativeGroupInspection()
	if err != nil || inner.RawSelected != "local-proxy" || installedRoutePlanSnapshot.Load() != nil {
		t.Fatal("rule review or confirmation changed nested selection or installed an execution snapshot")
	}
}

// A newly parsed selector may have no explicit selection. Its first effective
// member remains the real original path; cross-group-only consent is independent
// from in-group permission and either DIRECT conversion permission.
func TestEnhancementRuleGrantEmptySelectorsCrossGroupOnlyActualSQLitePreview(t *testing.T) {
	const content = `mode: rule
proxies:
  - {name: local-proxy, type: socks5, server: 127.0.0.1, port: 9, udp: true}
proxy-groups:
  - {name: Inner, type: select, proxies: [local-proxy]}
  - {name: Review, type: select, proxies: [Inner]}
  - {name: 备用组, type: select, proxies: [local-proxy]}
rules:
  - MATCH,Review
`
	svc, err := appservice.Open(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	f := newEnhancementGrantNativeFixtureWithInitialChoice(t, content, "RUNTIME_STRATEGY_LATENCY_FIRST", model.TunnelArtifactOwnerRuleResolutionUnavailable, svc, false)
	ctx := context.Background()
	before := enhancementGrantNativeConfig(t, svc, f.profile.ID)
	beforeGrants, err := svc.ReadEnhancementGrants(ctx, f.profile.ID)
	if err != nil || len(beforeGrants.Slots) != 0 {
		t.Fatalf("unexpected initial grants: %v", err)
	}
	source := ruleauthority.Read()
	for name, want := range map[string]string{"Review": "Inner", "Inner": "local-proxy", "备用组": "local-proxy"} {
		proxy := tunnel.Proxies()[name]
		inspector, ok := proxy.Adapter().(interface {
			RouteNativeGroupInspection() (C.RouteNativeGroupInspection, error)
		})
		if !ok {
			t.Fatalf("actual selector %s unavailable", name)
		}
		facts, err := inspector.RouteNativeGroupInspection()
		if err != nil || facts.RawSelected != "" || facts.SelectionMode != "selector" || len(facts.EffectiveMembers) != 1 || facts.EffectiveMembers[0].Name() != want {
			t.Fatalf("selector %s lost unselected first-member fallback: %+v %v", name, facts, err)
		}
		if current := proxy.Adapter().(interface{ Now() string }).Now(); current != want {
			t.Fatalf("actual selector %s fallback=%q want=%q", name, current, want)
		}
	}
	if !ruleauthority.Current(source) {
		t.Fatal("read-only fallback lookup changed native source")
	}
	page, err := svc.ReadEnhancementRuleChoices(ctx, appservice.EnhancementRuleChoicesRequest{ProfileID: f.profile.ID,
		ExpectedStateVersion: before.StateVersion, ExpectedConfigurationRevision: before.ConfigurationRevision,
		CatalogIdentitySHA256: f.catalog.Catalog.IdentitySHA256, Offset: 0, Limit: 1})
	if err != nil || page.ProfileID != f.profile.ID || page.SourceStateVersion != before.StateVersion || page.ConfigurationRevision != before.ConfigurationRevision || page.CatalogIdentitySHA256 != f.catalog.Catalog.IdentitySHA256 || page.TotalBindings != 1 || page.NextOffset != 1 || len(page.Choices) != 1 {
		t.Fatalf("one actual MATCH choice read: %v %+v", err, page)
	}
	choice := page.Choices[0]
	if choice.BindingOrdinal != 0 || choice.RuleIndex != 0 || choice.RuleSpace != "main" || choice.Kind != "Match" || choice.Value != "" || choice.OriginalAdapter != "Review" || choice.AdapterKind != "Selector" || !choice.AdapterIsGroup || !choice.DescriptorKnown || choice.Disabled || choice.Disposition != "route" || choice.RuleFingerprint != f.catalog.Catalog.Rules[0].RuleFingerprint {
		t.Fatalf("unexpected actual MATCH descriptor: %+v", choice)
	}
	operations.Lock()
	inspection := currentRouteNativeInspection
	operations.Unlock()
	if inspection != nil || !ruleauthority.Current(source) || !reflect.DeepEqual(before, enhancementGrantNativeConfig(t, svc, f.profile.ID)) {
		t.Fatal("one read pre-created enhancement capture or changed source/configuration")
	}
	deny := false
	review, err := svc.PreviewEnhancementRuleGrant(ctx, appservice.EnhancementRuleGrantReviewRequest{
		ProfileID: f.profile.ID, ExpectedStateVersion: before.StateVersion, ExpectedConfigurationRevision: before.ConfigurationRevision,
		CatalogIdentitySHA256: f.catalog.Catalog.IdentitySHA256, BindingOrdinal: choice.BindingOrdinal,
		Permissions: appservice.EnhancementGrantPermissionIntent{WithinOriginalGroup: &deny, OtherGroupNames: []string{"备用组"}, DirectToProxy: &deny, ProxyToDirect: &deny, ActiveProbe: &deny, Hedge: &deny},
	})
	if err != nil {
		t.Fatalf("fresh cross-group-only Preview failed: %v", err)
	}
	if review.OriginalGroup.Name != "Review" || review.OriginalGroup.RawSelected != "" || review.OriginalGroup.SelectionMode != "selector" || review.OriginalGroup.EffectiveMemberCount != 1 || review.Scope.Rule == nil || review.Scope.Rule.OriginalAdapter != "Review" {
		t.Fatalf("review changed original unselected selector: %+v", review)
	}
	p := review.Permissions
	if p.WithinOriginalGroup == nil || *p.WithinOriginalGroup || p.DirectToProxy == nil || *p.DirectToProxy || p.ProxyToDirect == nil || *p.ProxyToDirect || p.ActiveProbe == nil || *p.ActiveProbe || p.Hedge == nil || *p.Hedge || len(p.OtherGroups) != 1 || p.OtherGroups[0].Name != "备用组" || p.OtherGroups[0].SemanticSHA256 == "" || p.OtherGroups[0].MemberSetSHA256 == "" {
		t.Fatal("Preview inferred unrelated permissions or lost exact other-group binding")
	}
	assertEnhancementRuleNativeCaptureBinding(t, f, review)
	if after := enhancementGrantNativeConfig(t, svc, f.profile.ID); !reflect.DeepEqual(before, after) {
		t.Fatal("Preview changed desired state")
	}
	afterGrants, err := svc.ReadEnhancementGrants(ctx, f.profile.ID)
	if err != nil || !reflect.DeepEqual(beforeGrants, afterGrants) {
		t.Fatal("read-only Preview created or changed consent")
	}
	if !ruleauthority.Current(source) || installedRoutePlanSnapshot.Load() != nil {
		t.Fatal("Preview changed native source or installed an execution plan")
	}
	for name, want := range map[string]string{"Review": "Inner", "Inner": "local-proxy", "备用组": "local-proxy"} {
		proxy := tunnel.Proxies()[name]
		facts, err := proxy.Adapter().(interface {
			RouteNativeGroupInspection() (C.RouteNativeGroupInspection, error)
		}).RouteNativeGroupInspection()
		if err != nil || facts.RawSelected != "" || len(facts.EffectiveMembers) != 1 || facts.EffectiveMembers[0].Name() != want || proxy.Adapter().(interface{ Now() string }).Now() != want {
			t.Fatalf("Preview changed actual selector %s", name)
		}
	}
	// No Confirm, probe, route installation or dial is invoked by this journey.
}
