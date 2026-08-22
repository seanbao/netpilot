package mihomo

import (
	"context"
	"encoding/json"
	"reflect"
	"time"

	"github.com/metacubex/mihomo/tunnel"
	"github.com/seanbao/netpilot/internal/appservice"
	"github.com/seanbao/netpilot/internal/rulerepair"
)

type nativePersistentScopedSource struct {
	preparation *nativeTemporaryScopedPreparation
	comparison  *nativeTemporaryScopedComparison
	projection  *ruleRepairProjection
	facts       rulerepair.ScopedPersistentRepairSourceFacts
}

func persistentScopedDetached[T any](v T) T {
	b, _ := json.Marshal(v)
	var out T
	_ = json.Unmarshal(b, &out)
	return out
}

func persistentScopedRole(row tunnel.RouteNativeObject) (r rulerepair.ScopedPersistentRouteRole, ok bool) {
	if !row.Complete || row.Name == "" || row.SemanticSHA256 == "" || row.DialerProxy != "" || row.DialerObjectID != "" {
		return r, false
	}
	r = rulerepair.ScopedPersistentRouteRole{SourceKind: "configured", Name: row.Name, Kind: row.Kind,
		ConfigurationSHA256: row.ConfigurationSHA256, SemanticSHA256: row.SemanticSHA256, MemberSetSHA256: row.MemberSetSHA256, ProviderName: row.ProviderName}
	if row.ProviderName != "" {
		r.SourceKind = "provider"
	}
	if row.Name == "DIRECT" && !row.IsGroup && row.Direction == "direct" && row.ProviderName == "" {
		r.SourceKind = "builtin"
	}
	return r, true
}

func persistentScopedRecipe(p *scopedEnhancementNativeProjection, actor *tunnel.RouteScopedExecution, originalDirection string) (r rulerepair.ScopedPersistentPathRecipe, err error) {
	if p == nil || actor == nil || !actor.NativeCurrent() {
		return r, appservice.ErrRuntimeTemporaryTargetRouteSource
	}
	refs := actor.RecipeObjectReferences()
	original, ok := persistentScopedRole(p.objects[refs.RootObjectID])
	if !ok {
		return r, appservice.ErrRuntimeTemporaryTargetRouteSource
	}
	selectedID := refs.CandidateRootObjectID
	if selectedID == "" {
		selectedID = refs.RootObjectID
	}
	selected, ok := persistentScopedRole(p.objects[selectedID])
	if !ok {
		return r, appservice.ErrRuntimeTemporaryTargetRouteSource
	}
	r = rulerepair.ScopedPersistentPathRecipe{SchemaVersion: 1, Kind: rulerepair.ScopedPersistentNativeRoot,
		OriginalRoot: original, SelectedRoot: selected, NestedBehavior: "native", OriginalDirection: originalDirection, SelectedDirection: actor.Direction()}
	if selectedID == refs.RootObjectID {
		if refs.RootMemberObjectID == "" {
			return r, appservice.ErrRuntimeTemporaryTargetRouteSource
		}
		member, ok := persistentScopedRole(p.objects[refs.RootMemberObjectID])
		if !ok {
			return r, appservice.ErrRuntimeTemporaryTargetRouteSource
		}
		found := false
		for _, id := range p.objects[refs.RootObjectID].EffectiveMembers {
			found = found || id == refs.RootMemberObjectID
		}
		if !found {
			return r, appservice.ErrRuntimeTemporaryTargetRouteSource
		}
		r.Kind, r.FirstMember = rulerepair.ScopedPersistentOriginalGroupMember, &member
	}
	r.IdentitySHA256 = rulerepair.ScopedPersistentPathRecipeIdentity(r)
	return r, rulerepair.ValidateScopedPersistentPathRecipe(r)
}

func persistentScopedRule(r appservice.RuntimeCatalogNativeRule) rulerepair.ScopedPersistentRuleAnchor {
	return rulerepair.ScopedPersistentRuleAnchor{BindingOrdinal: r.BindingOrdinal, RuleSpace: r.RuleSpace, RuleIndex: r.RuleIndex,
		RuleFingerprint: r.RuleFingerprint, ResolutionKind: r.ResolutionKind, OriginalAdapter: r.OriginalAdapter, Disposition: string(r.Disposition)}
}

func (w *nativePersistentScopedSource) NativeCurrent() bool {
	return w != nil && w.preparation != nil && w.comparison != nil && w.projection != nil && w.preparation.NativeCurrent() &&
		w.comparison.NativeCurrent() && w.projection.native.Current() && time.Now().UnixMilli() >= w.facts.IssuedAtUnixMS && time.Now().UnixMilli() < w.facts.ValidUntilUnixMS
}
func (w *nativePersistentScopedSource) Preparation() appservice.RuntimeTemporaryTargetScopedPreparedWitness {
	if w == nil {
		return nil
	}
	return w.preparation
}
func (w *nativePersistentScopedSource) Comparison() appservice.RuntimeTemporaryTargetScopedComparisonWitness {
	if w == nil {
		return nil
	}
	return w.comparison
}
func (w *nativePersistentScopedSource) Facts() rulerepair.ScopedPersistentRepairSourceFacts {
	if w == nil {
		return rulerepair.ScopedPersistentRepairSourceFacts{}
	}
	return persistentScopedDetached(w.facts)
}
func (*nativePersistentScopedSource) MarshalJSON() ([]byte, error) {
	return nil, appservice.ErrRuntimeTemporaryTargetRouteSource
}

// The source begins with actual original custody and the independently completed
// public manual ledger. Detached references or a short grant cannot mint it.
func ReadRuntimePersistentRepairScopedSource(ctx context.Context, req appservice.RuntimePersistentRepairScopedSourceRequest) (appservice.RuntimePersistentRepairScopedSourceWitness, error) {
	p, prepared := req.Preparation.(*nativeTemporaryScopedPreparation)
	c, compared := req.Comparison.(*nativeTemporaryScopedComparison)
	if ctx == nil || ctx.Err() != nil || !prepared || !compared || p == nil || c == nil || c.manual == nil || c.manual.prepared == nil ||
		c.manual.selected != c.manual.prepared.branches[req.SelectedCandidateReference] || req.SelectedCandidateReference != c.facts.SelectedCandidateReference || !p.NativeCurrent() || !c.NativeCurrent() {
		return nil, appservice.ErrRuntimeTemporaryTargetRouteSource
	}
	// Core may independently reissue a preparation for the SAME original
	// custody. Its new lease cannot replace the completed ledger's actors.
	origin := c.manual.prepared
	originalFacts, requestedFacts := origin.Facts(), p.Facts()
	originalFacts.IssuedAtUnixMS = requestedFacts.IssuedAtUnixMS
	if p.comparison != nil {
		if p.comparison != c {
			return nil, appservice.ErrRuntimeTemporaryTargetRouteSource
		}
		originalFacts.CaptureReference = requestedFacts.CaptureReference
		originalFacts.CatalogCaptureID, originalFacts.EnhancementCaptureID = requestedFacts.CatalogCaptureID, requestedFacts.EnhancementCaptureID
		originalFacts.ValidUntilUnixMS = requestedFacts.ValidUntilUnixMS
		originalFacts.Candidates = nil
		for _, candidate := range origin.facts.Candidates {
			if candidate.CandidateReference == c.facts.OriginalCandidateReference || candidate.CandidateReference == c.facts.SelectedCandidateReference {
				originalFacts.Candidates = append(originalFacts.Candidates, candidate)
			}
		}
	}
	if origin.observed != p.observed || origin.attempt != p.attempt ||
		!temporaryScopedSameConfirmedGrant(origin.grant.Binding(), p.grant.Binding()) || !reflect.DeepEqual(originalFacts, requestedFacts) ||
		p.branches[req.SelectedCandidateReference] == nil || !reflect.DeepEqual(c.manual.selected.NativeChainMetadata(), p.branches[req.SelectedCandidateReference].NativeChainMetadata()) {
		return nil, appservice.ErrRuntimeTemporaryTargetRouteSource
	}
	objects, err := projectScopedEnhancementNative(ctx, p.native)
	if err != nil {
		return nil, err
	}
	recipe, err := persistentScopedRecipe(objects, p.branches[req.SelectedCandidateReference], p.facts.OriginalDirection)
	if err != nil {
		return nil, err
	}
	b := p.grant.Binding()
	projection, err := captureRuleRepairProjection(b.ProfileID, b.ConfigurationRevision, b.Publication.ArtifactSHA256)
	if err != nil {
		return nil, err
	}
	now := time.Now().UnixMilli()
	w := &nativePersistentScopedSource{preparation: p, comparison: c, projection: projection,
		facts: rulerepair.ScopedPersistentRepairSourceFacts{SchemaVersion: 1, CaptureReference: temporaryScopedNativeReference("persistent-source", []string{p.facts.CaptureReference, c.facts.ComparisonReference, recipe.IdentitySHA256}),
			ProfileID: b.ProfileID, ProfileContentSHA256: b.ProfileContentSHA256, ConfigurationRevision: b.ConfigurationRevision, Rule: persistentScopedRule(p.facts.Rule), Recipe: recipe,
			ScopeSnapshot: projection.snapshot.Input(), ObservationReference: p.facts.ObservationReference, AttemptReference: p.facts.Observation.AttemptReference,
			OriginalCandidateReference: p.facts.OriginalCandidateReference, SelectedCandidateReference: req.SelectedCandidateReference, IssuedAtUnixMS: now,
			ValidUntilUnixMS: min(p.facts.ValidUntilUnixMS, c.facts.ValidUntilUnixMS)}}
	w.facts.SourceBindingSHA256 = rulerepair.ScopedPersistentRepairSourceBinding(w.facts)
	if _, err := rulerepair.ValidateScopedPersistentRepairSource(w.facts); err != nil {
		return nil, err
	}
	if !w.NativeCurrent() || !reflect.DeepEqual(c.manual.selected.NativeChainMetadata(), p.branches[req.SelectedCandidateReference].NativeChainMetadata()) || ctx.Err() != nil {
		return nil, appservice.ErrRuntimeTemporaryTargetRouteSource
	}
	return w, nil
}
