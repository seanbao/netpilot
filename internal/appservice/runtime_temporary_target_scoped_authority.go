package appservice

import (
	"context"
	"net/netip"
	"reflect"
	"time"

	"github.com/seanbao/netpilot/internal/model"
	"github.com/seanbao/netpilot/internal/routing"
)

// A manual review can list the whole supported native group, one branch per
// named backup group, and the separately authorized DIRECT exit. A subsequent
// confirmation selects one exact branch for future connections.
const MaxTemporaryTargetReviewCandidates = 64 + maxEnhancementGrantGroups + 1

func validateRuntimeTemporaryTargetScopedReference(req RuntimeTemporaryTargetRouteContextRequest) error {
	r := req.Scoped
	if r == nil || req.Observation != (RuntimeTemporaryTargetRouteObservationRef{}) ||
		!runtimeCatalogBoundedText(req.ProfileID, 128) || !validConfigurationRevision(req.ExpectedConfigurationRevision) ||
		r.ExpectedStateVersion.ValidateCommitted() != nil || !validConfigurationRevision(r.CatalogIdentitySHA256) ||
		!runtimeCatalogBoundedText(r.ObservationReference, 256) || !validRuntimeTemporaryTargetID(r.GrantRecordID, "egr1:") ||
		r.GrantRecordRevision == 0 || !validConfigurationRevision(r.GrantRecordSHA256) || !validConfigurationRevision(r.GrantSlotRevision) ||
		routing.ValidateTemporaryTargetMatchScope(routing.TemporaryTargetMatchScope{ExactTarget: &r.Target}) != nil {
		return ErrRuntimeTemporaryTargetRouteObservation
	}
	return nil
}

func temporaryScopedNativeCurrent(w RuntimeTemporaryTargetScopedPreparedWitness) (ok bool) {
	defer func() {
		if recover() != nil {
			ok = false
		}
	}()
	return w != nil && w.NativeCurrent()
}

func cloneTemporaryCandidates(rows []RuntimeTemporaryTargetScopedCandidate) []RuntimeTemporaryTargetScopedCandidate {
	rows = cloneStateSlice(rows)
	for i := range rows {
		rows[i].NativeChain = cloneScopedNativeChainMetadata(rows[i].NativeChain)
	}
	return rows
}

func cloneRuntimeTemporaryTargetScopedContext(v RuntimeTemporaryTargetScopedContext) RuntimeTemporaryTargetScopedContext {
	v.Grant = cloneRuntimeEnhancementBinding(v.Grant)
	v.Source.Rule.Dependencies = cloneStateSlice(v.Source.Rule.Dependencies)
	v.Source.Candidates = cloneTemporaryCandidates(v.Source.Candidates)
	v.Candidates = cloneTemporaryCandidates(v.Candidates)
	if v.SelectedCandidate != nil {
		selected := *v.SelectedCandidate
		selected.NativeChain = cloneScopedNativeChainMetadata(selected.NativeChain)
		v.SelectedCandidate = &selected
	}
	v.VerifiedAddresses = cloneStateSlice(v.VerifiedAddresses)
	return v
}

// Native preparation is deliberately outside the Core mutex. Its opaque grant
// may check Core Current while retaining actual branch actors. Neither a public
// source DTO nor the legacy target-learning snapshot enters this join.
func (s *Service) ResolveRuntimeScopedTemporaryTargetRouteContext(ctx context.Context, req RuntimeTemporaryTargetRouteContextRequest,
	reader RuntimeTemporaryTargetScopedPrepareReader) (RuntimeTemporaryTargetRouteContextResult, error) {
	result, _, err := s.resolveRuntimeScopedTemporaryTargetRouteContext(ctx, req, reader, time.Now, "")
	return result, err
}

func (s *Service) resolveRuntimeScopedTemporaryTargetRouteContext(ctx context.Context, req RuntimeTemporaryTargetRouteContextRequest,
	reader RuntimeTemporaryTargetScopedPrepareReader, clock func() time.Time, committedCandidate string) (RuntimeTemporaryTargetRouteContextResult, *runtimeTemporaryTargetScopedPreviewLease, error) {
	var zero RuntimeTemporaryTargetRouteContextResult
	if reader == nil || validateRuntimeTemporaryTargetScopedReference(req) != nil || ctx.Err() != nil {
		return zero, nil, ErrRuntimeTemporaryTargetRouteObservation
	}
	r := *req.Scoped
	req.Scoped = &r // Retain a value copy, never the caller's mutable pointer.
	grant, err := s.issueRuntimeEnhancementExecution(ctx, RuntimeEnhancementBindingRequest{ProfileID: req.ProfileID, RecordID: r.GrantRecordID,
		ExpectedStateVersion: r.ExpectedStateVersion, ExpectedConfigurationRevision: req.ExpectedConfigurationRevision,
		CatalogIdentitySHA256: r.CatalogIdentitySHA256}, clock)
	if err != nil || grant == nil || !grant.Current() {
		return zero, nil, ErrRuntimeTemporaryTargetRouteSource
	}
	binding := grant.Binding()
	if binding.RecordID != r.GrantRecordID || binding.RecordRevision != r.GrantRecordRevision || binding.RecordSHA256 != r.GrantRecordSHA256 || binding.SlotRevision != r.GrantSlotRevision {
		return zero, nil, ErrRuntimeTemporaryTargetRouteSource
	}
	witness, err := reader.PrepareRuntimeTemporaryTargetScoped(ctx, RuntimeTemporaryTargetScopedPrepareRequest{
		ObservationReference: r.ObservationReference, Target: r.Target, Grant: grant, CommittedCandidateReference: committedCandidate})
	if err != nil || witness == nil || witness.Grant() != grant || !temporaryScopedNativeCurrent(witness) || ctx.Err() != nil {
		return zero, nil, ErrRuntimeTemporaryTargetRouteSource
	}
	facts := cloneRuntimeTemporaryTargetScopedContext(RuntimeTemporaryTargetScopedContext{Source: witness.Facts()}).Source
	lease := &runtimeTemporaryTargetScopedPreviewLease{Witness: witness, Grant: grant, Request: req}
	store := s.stateStore()
	store.mu.Lock()
	defer store.mu.Unlock()
	clockSample := sampleRuntimeEnhancementControlClockLocked(store, clock)
	currentTime := clockSample.at
	now := currentTime.UnixMilli()
	if err := runtimeTemporaryTargetClockLocked(store, now); err != nil {
		return zero, nil, err
	}
	if store.versionLocked() != r.ExpectedStateVersion || !temporaryScopedGrantCoreCurrentWithFloorLocked(store, lease, currentTime, clockSample.floor, clockSample.epoch) ||
		!temporaryScopedFactsCurrentLocked(store, binding, r, facts, now) || !temporaryScopedNativeCurrent(witness) || ctx.Err() != nil {
		return zero, nil, ErrRuntimeTemporaryTargetRouteSource
	}
	finished := clock()
	if finished.Before(currentTime) || finished.UnixMilli() >= facts.ValidUntilUnixMS || ctx.Err() != nil {
		return zero, nil, ErrRuntimeTemporaryTargetRouteSource
	}
	if err := runtimeTemporaryTargetClockLocked(store, finished.UnixMilli()); err != nil {
		return zero, nil, err
	}
	context := cloneRuntimeTemporaryTargetScopedContext(RuntimeTemporaryTargetScopedContext{Grant: binding, Source: facts, Candidates: facts.Candidates})
	return RuntimeTemporaryTargetRouteContextResult{Scoped: &context, SourceStateVersion: store.versionLocked(), ConfigurationRevision: req.ExpectedConfigurationRevision,
		ResolvedAtUnixMS: now, SourceValidUntilUnixMS: facts.ValidUntilUnixMS}, lease, nil
}

func temporaryScopedGrantCoreCurrentLocked(store *stateStore, lease *runtimeTemporaryTargetScopedPreviewLease, now time.Time) bool {
	if store == nil || store.runtimeAuthority == nil {
		return false
	}
	return temporaryScopedGrantCoreCurrentWithFloorLocked(store, lease, now, store.enhancementRuntimeClockUnixMS, store.runtimeAuthority.clockEpoch.Load())
}

func temporaryScopedGrantCoreCurrentWithFloorLocked(store *stateStore, lease *runtimeTemporaryTargetScopedPreviewLease, now time.Time, observedClockFloor int64, observedClockEpoch uint64) bool {
	if lease == nil || lease.Grant == nil || lease.Grant.private == nil || lease.Grant.private.store != store ||
		lease.Grant.private.retired.Load() || lease.Witness == nil || lease.Witness.Grant() != lease.Grant {
		return false
	}
	return runtimeEnhancementExecutionCoreCurrentWithFloorLocked(lease.Grant.private, now, observedClockFloor, observedClockEpoch)
}

func temporaryScopedFactsCurrentLocked(store *stateStore, b RuntimeEnhancementBinding, ref RuntimeTemporaryTargetScopedContextReference,
	f RuntimeTemporaryTargetScopedPreparedFacts, now int64) bool {
	return temporaryScopedFactsCurrentWithHistoryLocked(store, b, ref, f, now, false)
}

// historical is used only after a real opaque completed-comparison witness or
// committed-record authority has authenticated the original occurrence. It
// does not make an expired observation/DNS lease current or relax the new
// <=30s grant/native permit. Public facts can never select this lane.
func temporaryScopedFactsCurrentWithHistoryLocked(store *stateStore, b RuntimeEnhancementBinding, ref RuntimeTemporaryTargetScopedContextReference,
	f RuntimeTemporaryTargetScopedPreparedFacts, now int64, historical bool) bool {
	if f.SchemaVersion != 1 || !runtimeCatalogBoundedText(f.CaptureReference, 256) || f.ObservationReference != ref.ObservationReference ||
		f.Target.Identity != ref.Target || f.Publication != b.Publication || f.CatalogCaptureID != b.CatalogCaptureID || f.EnhancementCaptureID != b.CaptureID ||
		f.IssuedAtUnixMS < b.IssuedAtUnixMS || f.ValidUntilUnixMS > b.ValidUntilUnixMS || f.IssuedAtUnixMS <= 0 ||
		f.ValidUntilUnixMS <= f.IssuedAtUnixMS || f.ValidUntilUnixMS-f.IssuedAtUnixMS > 30_000 || now < f.IssuedAtUnixMS || now >= f.ValidUntilUnixMS ||
		f.OriginalObservedAtUnixMS <= 0 || f.OriginalObservedAtUnixMS > f.IssuedAtUnixMS || f.OriginalObservedAtUnixMS > f.Observation.SettledAtUnixMS ||
		f.ObservationValidUntilUnixMS <= f.OriginalObservedAtUnixMS || f.ObservationValidUntilUnixMS-f.OriginalObservedAtUnixMS > 30_000 ||
		!historical && (f.ValidUntilUnixMS > f.ObservationValidUntilUnixMS || now >= f.ObservationValidUntilUnixMS) ||
		!runtimeCatalogBoundedText(f.NetworkContextID, 256) || !runtimeCatalogBoundedText(f.DNSContextID, 256) ||
		len(f.Candidates) == 0 || len(f.Candidates) > MaxTemporaryTargetReviewCandidates ||
		!runtimeCatalogBoundedText(f.OriginalCandidateReference, 256) || f.OriginalDirection != "direct" && f.OriginalDirection != "proxy" {
		return false
	}
	// Reuse only the provenance validator, not the grant preview or a forged
	// capture registry entry. Every fact is still authenticated by NativeCurrent.
	parent := RuntimeEnhancementCapture{CaptureID: b.CaptureID, CatalogCaptureID: b.CatalogCaptureID, Publication: b.Publication,
		IssuedAtUnixMS: b.IssuedAtUnixMS, ValidUntilUnixMS: b.ValidUntilUnixMS}
	if !historical && !enhancementTargetCaptureCurrent(RuntimeEnhancementTargetCapture{SchemaVersion: 1, Complete: true, CaptureID: f.CaptureReference,
		CatalogCaptureID: f.CatalogCaptureID, EnhancementCaptureID: f.EnhancementCaptureID, Publication: f.Publication,
		ObservationReference: f.ObservationReference, IssuedAtUnixMS: f.IssuedAtUnixMS, ValidUntilUnixMS: f.ValidUntilUnixMS,
		Target: f.Target, DNSContextID: f.DNSContextID, Rule: f.Rule}, ref.Target, ref.ObservationReference, parent, now) {
		return false
	}
	if historical && !temporaryScopedHistoricalTargetValid(f.Target) {
		return false
	}
	accepted := store.runtimeCatalogAccepted
	if accepted == nil || accepted.Catalog.IdentitySHA256 != b.CatalogIdentitySHA256 {
		return false
	}
	count := 0
	for _, row := range accepted.NativeRules {
		if reflect.DeepEqual(row, f.Rule) {
			count++
		}
	}
	if count != 1 || f.Rule.Disabled || f.Rule.Disposition != routing.RouteCatalogRoute || !f.Rule.RuleDescriptorKnown ||
		f.Rule.ResolutionKind != routing.RuleResolutionConcreteRule && f.Rule.ResolutionKind != routing.RuleResolutionProfileFallback {
		return false
	}
	if b.Scope.Kind == "group" {
		if b.Scope.Group == nil || !f.Rule.AdapterIsGroup || f.Rule.OriginalAdapter != b.Scope.Group.Name {
			return false
		}
	} else if rule := enhancementScopeRule(b.Scope); rule == nil || rule.BindingOrdinal != f.Rule.BindingOrdinal ||
		rule.RuleSpace != f.Rule.RuleSpace || rule.RuleFingerprint != f.Rule.RuleFingerprint || rule.OriginalAdapter != f.Rule.OriginalAdapter ||
		rule.Kind != f.Rule.RuleKind || rule.Value != f.Rule.RuleValue {
		return false
	}
	if target, has := enhancementScopeTarget(b.Scope); has && target != ref.Target {
		return false
	}
	// Preview and execution must use the same unique owner as normal routing.
	// Losing the owner's runtime anchor never promotes a broader permission.
	if !temporaryScopedSoleGrantOwnerLocked(store, b, f) {
		return false
	}
	if !temporaryScopedObservationShapeValid(f.Observation, f.OriginalObservedAtUnixMS, now) ||
		!historical && !temporaryScopedObservationValid(f.Observation, f.OriginalObservedAtUnixMS, now) {
		return false
	}
	if f.Target.Identity.Kind != routing.TargetDomain && f.Target.Identity.Value != f.Observation.DestinationIP ||
		f.Target.Identity.Protocol == routing.TargetTCP && f.Observation.DialOutcome == "returned_packet_connection" ||
		f.Target.Identity.Protocol == routing.TargetUDP && f.Observation.DialOutcome == "returned_connection" {
		return false
	}
	seen, original := map[string]bool{}, false
	for _, candidate := range f.Candidates {
		if seen[candidate.CandidateReference] || !temporaryScopedCandidateAllowed(b, f, candidate) {
			return false
		}
		seen[candidate.CandidateReference] = true
		original = original || candidate.CandidateReference == f.OriginalCandidateReference && candidate.Direction == f.OriginalDirection && candidate.RootName == f.Rule.OriginalAdapter
	}
	return original
}

func temporaryScopedSoleGrantOwnerLocked(store *stateStore, b RuntimeEnhancementBinding, f RuntimeTemporaryTargetScopedPreparedFacts) bool {
	if store.state.EnhancementGrants == nil {
		return false
	}
	selected := b.Scope.Specificity()
	if selected == 0 {
		return false
	}
	for _, slot := range store.state.EnhancementGrants.Slots {
		if slot.ProfileID != b.ProfileID || slot.Record == nil || slot.Record.ID == b.RecordID || slot.State == model.EnhancementGrantRevoked ||
			slot.Record.Source.ConfigurationRevision != b.ConfigurationRevision {
			continue
		}
		scope := slot.Record.Scope
		if scope.Specificity() < selected {
			continue
		}
		if target, has := enhancementScopeTarget(scope); has {
			rule := enhancementScopeRule(scope)
			if target == f.Target.Identity && rule != nil && rule.BindingOrdinal == f.Rule.BindingOrdinal && rule.RuleSpace == f.Rule.RuleSpace && rule.RuleFingerprint == f.Rule.RuleFingerprint && rule.OriginalAdapter == f.Rule.OriginalAdapter {
				return false
			}
			continue
		}
		if slot.State != model.EnhancementGrantActive {
			continue
		}
		if scope.Kind == "group" && scope.Group != nil && f.Rule.AdapterIsGroup && scope.Group.Name == f.Rule.OriginalAdapter {
			return false
		}
		if scope.Kind == "rule" && scope.Rule != nil && scope.Rule.BindingOrdinal == f.Rule.BindingOrdinal && scope.Rule.RuleSpace == f.Rule.RuleSpace && scope.Rule.RuleFingerprint == f.Rule.RuleFingerprint && scope.Rule.OriginalAdapter == f.Rule.OriginalAdapter {
			return false
		}
	}
	return true
}

func temporaryScopedObservationValid(o RuntimeTemporaryTargetScopedObservation, issued, now int64) bool {
	return temporaryScopedObservationShapeValid(o, issued, now) && now-o.SettledAtUnixMS < 30_000
}

func temporaryScopedObservationShapeValid(o RuntimeTemporaryTargetScopedObservation, issued, now int64) bool {
	if !runtimeCatalogBoundedText(o.AttemptReference, 256) || o.StartedAtUnixMS <= 0 || o.SettledAtUnixMS < o.StartedAtUnixMS ||
		o.SettledAtUnixMS > now || o.SettledAtUnixMS < issued {
		return false
	}
	switch o.DialOutcome {
	case "failed", "cancelled", "deadline", "returned_connection", "returned_packet_connection":
	default:
		return false
	}
	address, err := netip.ParseAddr(o.DestinationIP)
	if err != nil {
		return false
	}
	identity := routing.TargetIdentity{Kind: routing.TargetIPv6, Value: address.String(), Family: routing.TargetFamilyIPv6, Protocol: routing.TargetTCP, Port: 443}
	if address.Is4() {
		identity.Kind, identity.Family = routing.TargetIPv4, routing.TargetFamilyIPv4
	}
	if routing.ValidateTemporaryTargetMatchScope(routing.TemporaryTargetMatchScope{ExactTarget: &identity}) != nil {
		return false
	}
	original, err := netip.ParseAddr(o.OriginalDestinationIP)
	return err == nil && (o.DestinationIsFakeIP && original.Unmap() != address.Unmap() || !o.DestinationIsFakeIP && original.Unmap() == address.Unmap())
}

// These are historical provenance fields, not a DNS authorization at now.
// The new native permit must independently require a current trusted mapping
// and the exact verified address before a future allocation.
func temporaryScopedHistoricalTargetValid(d routing.TargetDescriptor) bool {
	if routing.ValidateTemporaryTargetMatchScope(routing.TemporaryTargetMatchScope{ExactTarget: &d.Identity}) != nil || d.DNSValidUntilUnixMS < 0 {
		return false
	}
	if d.Identity.Kind != routing.TargetDomain {
		return d.Source == routing.TargetSourceIP && d.Confidence == routing.TargetConfidenceObserved && d.DNSValidUntilUnixMS == 0
	}
	switch d.Source {
	case routing.TargetSourceExplicit, routing.TargetSourceSniffed:
		return d.Confidence == routing.TargetConfidenceObserved || d.Confidence == routing.TargetConfidenceCorroborated
	case routing.TargetSourceDNS:
		return d.DNSValidUntilUnixMS > 0 && (d.Confidence == routing.TargetConfidenceObserved || d.Confidence == routing.TargetConfidenceCorroborated)
	case routing.TargetSourceFakeIP:
		return d.Confidence == routing.TargetConfidenceCurrentMapping && d.DNSValidUntilUnixMS == 0
	case routing.TargetSourceHosts:
		return d.DNSValidUntilUnixMS == 0 && (d.Confidence == routing.TargetConfidenceCurrentMapping ||
			d.Confidence == routing.TargetConfidenceObserved || d.Confidence == routing.TargetConfidenceCorroborated) ||
			d.DNSValidUntilUnixMS > 0 && d.Confidence == routing.TargetConfidenceCorroborated
	}
	return false
}

func temporaryScopedCandidateAllowed(b RuntimeEnhancementBinding, f RuntimeTemporaryTargetScopedPreparedFacts, c RuntimeTemporaryTargetScopedCandidate) bool {
	if !runtimeCatalogBoundedText(c.CandidateReference, 256) || !runtimeCatalogBoundedText(c.RootName, 256) ||
		!enhancementRuntimeIdentity(c.RootRuntimeIdentity) || !runtimeCatalogBoundedText(c.LeafName, 256) ||
		!temporaryScopedNativeChainShapeValid(c.NativeChain) || c.Direction != "direct" && c.Direction != "proxy" {
		return false
	}
	root := false
	for _, retained := range b.Roots {
		root = root || retained.Name == c.RootName && retained.RuntimeIdentity == c.RootRuntimeIdentity
	}
	if !root {
		return false
	}
	original := c.CandidateReference == f.OriginalCandidateReference && c.RootName == f.Rule.OriginalAdapter && c.Direction == f.OriginalDirection
	if !original {
		if c.Direction == "proxy" && f.OriginalDirection == "direct" && (b.Permissions.DirectToProxy == nil || !*b.Permissions.DirectToProxy) {
			return false
		}
		if c.Direction == "direct" && f.OriginalDirection == "proxy" && (b.Permissions.ProxyToDirect == nil || !*b.Permissions.ProxyToDirect) {
			return false
		}
		if c.RootName == f.Rule.OriginalAdapter && (b.Permissions.WithinOriginalGroup == nil || !*b.Permissions.WithinOriginalGroup || !f.Rule.AdapterIsGroup) {
			return false
		}
	}
	return true
}

// Leaf/DIRECT actors have no selection edges. Do not fabricate generation1
// to make them look like an automatic group. Any real selection edge still
// has its own positive monotonic generation; actual completeness and custody
// are independently checked by the trusted native prepared witness.
func temporaryScopedNativeChainShapeValid(m RuntimeEnhancementTargetNativeChainMetadata) bool {
	if len(m.AdapterChain) == 0 || len(m.AdapterChain) > 8 || len(m.Generations) > 8 {
		return false
	}
	for _, name := range m.AdapterChain {
		if !runtimeCatalogBoundedText(name, 256) {
			return false
		}
	}
	seen := map[string]bool{}
	for _, generation := range m.Generations {
		if !runtimeCatalogBoundedText(generation.ObjectIdentity, 256) || !runtimeCatalogBoundedText(generation.ChildIdentity, 256) ||
			generation.Generation == 0 || seen[generation.ObjectIdentity] {
			return false
		}
		seen[generation.ObjectIdentity] = true
	}
	return true
}
