package appservice

import (
	"context"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"net/netip"
	"slices"
	"strings"
	"time"

	"github.com/seanbao/netpilot/internal/dnsevidence"
	"github.com/seanbao/netpilot/internal/routing"
)

// ResolveRuntimeTemporaryTargetRouteContext resolves a retained actual match
// into CURRENT Core permission. It is read-only and cannot apply a route. A
// later preview/apply must repeat this join and add its own durable slot CAS.
func (s *Service) ResolveRuntimeTemporaryTargetRouteContext(ctx context.Context, req RuntimeTemporaryTargetRouteContextRequest,
	reader RuntimeTemporaryTargetRouteAuthorityReader) (RuntimeTemporaryTargetRouteContextResult, error) {
	return s.resolveRuntimeTemporaryTargetRouteContext(ctx, req, reader, time.Now)
}

func (s *Service) resolveRuntimeTemporaryTargetRouteContext(ctx context.Context, req RuntimeTemporaryTargetRouteContextRequest,
	reader RuntimeTemporaryTargetRouteAuthorityReader, clock func() time.Time) (RuntimeTemporaryTargetRouteContextResult, error) {
	store := s.stateStore()
	store.mu.Lock()
	defer store.mu.Unlock()
	return resolveRuntimeTemporaryTargetRouteContextLocked(ctx, store, req, reader, clock)
}

// Trusted native readers never call back into Core. Holding the Core lock
// across this bounded read lets preview/apply join the slot CAS atomically.
func resolveRuntimeTemporaryTargetRouteContextLocked(ctx context.Context, store *stateStore, req RuntimeTemporaryTargetRouteContextRequest,
	reader RuntimeTemporaryTargetRouteAuthorityReader, clock func() time.Time) (RuntimeTemporaryTargetRouteContextResult, error) {
	var zero RuntimeTemporaryTargetRouteContextResult
	if reader == nil {
		return zero, ErrRuntimeTemporaryTargetRouteSource
	}
	if validateRuntimeTemporaryTargetReference(req) != nil {
		return zero, ErrRuntimeTemporaryTargetRouteObservation
	}
	if err := ctx.Err(); err != nil {
		return zero, err
	}
	native, err := reader.ReadRuntimeTemporaryTargetRouteAuthority(ctx)
	if err != nil {
		return zero, fmt.Errorf("%w: %v", ErrRuntimeTemporaryTargetRouteSource, err)
	}
	if err := validateRuntimeTemporaryTargetNative(native); err != nil {
		return zero, err
	}
	now := clock().UnixMilli()
	if err := runtimeTargetClockLocked(store, now); err != nil {
		return zero, err
	}
	config, err := runtimeBindingConfigLocked(store, req.ProfileID, now)
	if err != nil {
		return zero, err
	}
	if config.ConfigurationRevision != req.ExpectedConfigurationRevision || !config.RuntimePolicy.Enabled ||
		!runtimeCatalogArtifactIssuedLocked(store, config, native.Publication.ArtifactSHA256) {
		return zero, ErrRuntimeTemporaryTargetRouteSource
	}
	learning := runtimeTargetCommittedLearning(store)
	if learning == nil || learning.Snapshot == nil || learning.Snapshot.Scope.Profile.ID != req.ProfileID ||
		learning.Snapshot.Scope.ConfigurationRevision != config.ConfigurationRevision || learning.ScopeEpoch != req.Observation.ScopeEpoch ||
		runtimeTargetLeaseEpoch(*learning.Snapshot, req.Observation.Target) != req.Observation.TargetEpoch {
		return zero, ErrRuntimeTemporaryTargetRouteObservation
	}
	scopeID, err := routing.TargetEvidenceScopeSHA256(learning.Snapshot.Scope)
	if err != nil || scopeID != req.Observation.ScopeIdentitySHA256 || now < learning.Snapshot.ObservedAtUnixMS {
		return zero, ErrRuntimeTemporaryTargetRouteObservation
	}
	accepted, err := runtimeCatalogCurrentLocked(ctx, store, config, learning.CatalogIdentitySHA256)
	if err != nil {
		return zero, err
	}
	if native.Publication != accepted.Publication {
		return zero, ErrRuntimeTemporaryTargetRouteSource
	}
	var ticket *runtimeCatalogIssued
	for i := len(store.runtimeCatalogIssued) - 1; i >= 0; i-- {
		candidate := &store.runtimeCatalogIssued[i]
		if candidate.Result.BaselineSnapshot.ContentSHA256 == native.SnapshotIdentitySHA256 &&
			candidate.Result.BaselineSnapshot.Generation == native.SnapshotGeneration {
			ticket = candidate
			break
		}
	}
	if ticket == nil || ticket.Result.CatalogIdentitySHA256 != accepted.Catalog.IdentitySHA256 ||
		ticket.Context.Catalog.Source != accepted.Catalog.Source || ticket.Context.LearningScope.Scope != learning.Snapshot.Scope ||
		ticket.Context.LearningScope.Epoch != learning.ScopeEpoch || now < ticket.IssuedAtUnixMS || now >= ticket.ValidUntilUnixMS ||
		ticket.Context.Policy.EnforcementMode != routing.RouteEnforcementEnforce {
		return zero, ErrRuntimeTemporaryTargetRouteSource
	}
	network := ticket.Context.Network
	if native.DNSCapture.AndroidNetworkGeneration != network.AndroidNetworkGeneration ||
		native.DNSCapture.NetworkGeneration != network.Generation || native.DNSCapture.DNSEpoch != network.DNSEpoch {
		return zero, ErrRuntimeTemporaryTargetRouteSource
	}
	event, binding, err := runtimeTemporaryTargetObservedPair(learning, req.Observation, now)
	if err != nil {
		return zero, err
	}
	if err := reader.ValidateRuntimeTemporaryTargetRouteDestination(ctx, native, event.DestinationIP); err != nil {
		return zero, fmt.Errorf("%w: %v", ErrRuntimeTemporaryTargetRouteSource, err)
	}
	validUntil := min(ticket.ValidUntilUnixMS, event.ObservedUnixNS/1_000_000+learning.Snapshot.Limits.TTLMS)
	if event.OwnerEpoch != native.Publication.OwnerEpoch || event.NativeEpoch != native.Publication.NativeEpoch ||
		event.RuleRevision != native.Publication.RuleRevision || event.ProxyRevision != native.Publication.ProxyRevision ||
		runtimeCatalogExcluded(ticket.Result.ExcludedBindings, binding.RuleSpace, *binding.RuleIndex, binding.RuleFingerprint) {
		return zero, ErrRuntimeTemporaryTargetRouteSource
	}
	constraint, err := runtimeCatalogConstraint(ticket.Context, binding.RuleSpace, *binding.RuleIndex, binding.RuleFingerprint, binding.OriginalPath)
	if err != nil {
		return zero, err
	}
	rule := routing.TemporaryTargetRuleBinding{RuleSpace: binding.RuleSpace, RuleIndex: *binding.RuleIndex, RuleIndexKnown: true,
		RuleFingerprint: binding.RuleFingerprint, ResolutionKind: routing.RuleResolutionKind(event.ResolutionKind), OriginalPath: binding.OriginalPath}
	current := routing.TemporaryTargetRouteContext{Graph: ticket.Context.Graph, Policy: ticket.Context.Policy, Catalog: accepted.Catalog,
		Network: network, Constraint: constraint, NowUnixMS: now}
	authority, err := routing.BuildTemporaryTargetRouteAuthority(current, rule)
	if err != nil {
		return zero, err
	}
	allowed := make([]routing.BoundPathRef, 0, len(constraint.AllowedPaths))
	for _, path := range constraint.AllowedPaths {
		if !slices.Contains(constraint.ForbiddenPaths, path) && !slices.Contains(current.Policy.ForbiddenPaths, path) {
			allowed = append(allowed, path)
		}
	}
	if len(allowed) == 0 {
		return zero, routing.ErrNoCandidateScope
	}
	// Validate after Core lookup/constraint work. Returning an old installed
	// snapshot or a DNS capture replaced during this read grants no context.
	if err := reader.ValidateRuntimeTemporaryTargetRouteAuthority(ctx, native); err != nil {
		return zero, fmt.Errorf("%w: %v", ErrRuntimeTemporaryTargetRouteSource, err)
	}
	if err := accepted.Reader.ValidateRuntimeRouteCatalog(ctx, accepted.CaptureID, accepted.Publication); err != nil {
		return zero, fmt.Errorf("%w: %v", ErrRuntimeTemporaryTargetRouteSource, err)
	}
	if err := ctx.Err(); err != nil {
		return zero, err
	}
	completed := clock().UnixMilli()
	if err := runtimeTargetClockLocked(store, completed); err != nil {
		return zero, err
	}
	if completed >= validUntil {
		return zero, ErrRuntimeTemporaryTargetRouteSource
	}
	result := RuntimeTemporaryTargetRouteContextResult{SourceStateVersion: config.StateVersion, ConfigurationRevision: config.ConfigurationRevision,
		Context: current, Rule: rule, MatchScope: routing.TemporaryTargetMatchScope{ExactTarget: &req.Observation.Target}, Authority: authority,
		AllowedCandidates: allowed, Observation: req.Observation, NativeAuthority: native, ResolvedAtUnixMS: now, SourceValidUntilUnixMS: validUntil}
	// Detach the graph, policy, catalog dependency slices and exact-target arm.
	// No caller can modify the accepted catalog or Core issuance registry.
	encoded, err := json.Marshal(result)
	if err != nil {
		return zero, err
	}
	var detached RuntimeTemporaryTargetRouteContextResult
	if err := json.Unmarshal(encoded, &detached); err != nil {
		return zero, err
	}
	return detached, nil
}

func validateRuntimeTemporaryTargetReference(req RuntimeTemporaryTargetRouteContextRequest) error {
	ref := req.Observation
	if req.Scoped != nil || !runtimeCatalogBoundedText(req.ProfileID, 128) || !validConfigurationRevision(req.ExpectedConfigurationRevision) ||
		!validConfigurationRevision(ref.ScopeIdentitySHA256) || ref.ScopeEpoch == 0 || ref.TargetEpoch == 0 ||
		!runtimeCatalogBoundedText(ref.AttemptID, 128) || ref.Stage != "settled" {
		return ErrRuntimeTemporaryTargetRouteObservation
	}
	return routing.ValidateTemporaryTargetMatchScope(routing.TemporaryTargetMatchScope{ExactTarget: &ref.Target})
}

func validateRuntimeTemporaryTargetNative(value RuntimeTemporaryTargetRouteNativeAuthority) error {
	if !validConfigurationRevision(value.SnapshotIdentitySHA256) || value.SnapshotGeneration == 0 ||
		!runtimeTemporaryTargetNativeToken(value.DNSRuntimeToken) || !runtimeTemporaryTargetNativeToken(value.SystemDNSPublicationToken) ||
		!dnsevidence.ValidCapture(value.DNSCapture) || value.DNSCapture.OwnerEpoch != value.Publication.OwnerEpoch ||
		value.DNSCapture.ArtifactSHA256 != value.Publication.ArtifactSHA256 {
		return ErrRuntimeTemporaryTargetRouteSource
	}
	return nil
}

func runtimeTemporaryTargetNativeToken(value string) bool {
	if len(value) != 32 || value != strings.ToLower(value) || value == strings.Repeat("0", 32) {
		return false
	}
	_, err := hex.DecodeString(value)
	return err == nil
}

func runtimeTemporaryTargetObservedPair(learning *runtimeTargetLearningState, ref RuntimeTemporaryTargetRouteObservationRef, now int64) (RuntimeTargetEvent, routing.RouteObservedBinding, error) {
	if learning == nil || learning.ObservationOnly || learning.Snapshot == nil {
		return RuntimeTargetEvent{}, routing.RouteObservedBinding{}, ErrRuntimeTemporaryTargetRouteObservation
	}
	var event RuntimeTargetEvent
	found := false
	for _, candidate := range learning.RecentEvents {
		if candidate.OrdinaryObservation != nil {
			continue
		}
		if candidate.AttemptID == ref.AttemptID && candidate.Stage == ref.Stage {
			if found {
				return RuntimeTargetEvent{}, routing.RouteObservedBinding{}, ErrRuntimeTemporaryTargetRouteObservation
			}
			event, found = candidate, true
		}
	}
	reject := func() (RuntimeTargetEvent, routing.RouteObservedBinding, error) {
		return RuntimeTargetEvent{}, routing.RouteObservedBinding{}, ErrRuntimeTemporaryTargetRouteObservation
	}
	if !found || validateRuntimeTargetRawEvent(event) != nil || event.IdentityOmitted || !event.RuleIndexKnown || event.ResolutionMode != "rule" ||
		event.CatalogIdentitySHA256 != learning.CatalogIdentitySHA256 || event.TargetScopeIdentity != ref.ScopeIdentitySHA256 || event.TargetScopeEpoch != ref.ScopeEpoch ||
		event.TargetEpoch != 0 && event.TargetEpoch != ref.TargetEpoch || event.ObservedUnixNS/1_000_000 > now ||
		event.ObservedUnixNS/1_000_000 <= now-learning.Snapshot.Limits.TTLMS || runtimeCatalogControlOutcome(event) {
		return reject()
	}
	// Historical DNS validity proves the original match only. It is evaluated
	// at the admitted attempt, never extended to today or the future directive.
	// Every eventual new flow still needs its own current domain/address proof.
	descriptor, err := runtimeTargetDescriptor(event)
	if err != nil || descriptor.Identity != ref.Target || runtimeCatalogLocalTarget(event, descriptor.Identity) {
		return reject()
	}
	actual, err := netip.ParseAddr(event.DestinationIP)
	if err != nil {
		return reject()
	}
	if event.DestinationIsFakeIP {
		original, err := netip.ParseAddr(event.OriginalIP)
		if err != nil || original.Unmap() == actual.Unmap() {
			return reject()
		}
	}
	actualTarget := routing.TargetIdentity{Value: actual.String(), Port: ref.Target.Port, Protocol: ref.Target.Protocol, Kind: routing.TargetIPv6, Family: routing.TargetFamilyIPv6}
	if actual.Is4() {
		actualTarget.Kind, actualTarget.Family = routing.TargetIPv4, routing.TargetFamilyIPv4
	}
	// Reuse the model's conservative public-address boundary without creating
	// an address-verification claim or a domain/address conjunction scope.
	if routing.ValidateTemporaryTargetMatchScope(routing.TemporaryTargetMatchScope{ExactTarget: &actualTarget}) != nil {
		return reject()
	}
	for _, binding := range learning.ObservedBindings {
		if binding.CatalogIdentitySHA256 == learning.CatalogIdentitySHA256 && binding.RuleSpace == event.RuleSpace && binding.RuleIndex != nil &&
			*binding.RuleIndex == event.RuleIndex && binding.RuleFingerprint == event.RuleFingerprint && runtimeTargetPathName(binding.OriginalPath) == event.OriginalAdapter &&
			binding.ScopeIdentitySHA256 == ref.ScopeIdentitySHA256 && binding.ScopeEpoch == ref.ScopeEpoch && binding.TargetIdentity == ref.Target && binding.TargetEpoch == ref.TargetEpoch {
			return event, binding, nil
		}
	}
	return reject()
}
