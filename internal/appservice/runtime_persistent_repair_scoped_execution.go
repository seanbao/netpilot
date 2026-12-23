package appservice

import (
	"context"
	"errors"
	"sort"
	"sync/atomic"
	"time"

	"github.com/seanbao/netpilot/internal/routing"
	"github.com/seanbao/netpilot/internal/rulerepair"
)

type RuntimePersistentRepairScopedExecutionLease struct {
	private *runtimePersistentRepairScopedExecutionLease
}
type runtimePersistentRepairScopedExecutionLease struct {
	store       *stateStore
	lineage     string
	catalog     *runtimeCatalogAccepted
	stored      RuntimePersistentRepairStoredRecord
	publication RuntimeCatalogPublication
	binding     RuntimePersistentRepairScopedBindingWitness
	facts       RuntimePersistentRepairScopedBindingFacts
	matcher     *rulerepair.PreparedScopedPersistentRepairScope
	issued      time.Time
	validUntil  int64
	clock       func() time.Time
	retired     atomic.Bool
}

func (RuntimePersistentRepairScopedExecutionLease) MarshalJSON() ([]byte, error) {
	return nil, ErrRuntimeTemporaryTargetRouteSource
}
func (*RuntimePersistentRepairScopedExecutionLease) UnmarshalJSON([]byte) error {
	return ErrRuntimeTemporaryTargetRouteSource
}
func (l *RuntimePersistentRepairScopedExecutionLease) Record() *rulerepair.ScopedPersistentRepairRecord {
	if l == nil || l.private == nil {
		return nil
	}
	return persistentScopedClone(l.private.stored.Scoped)
}
func (l *RuntimePersistentRepairScopedExecutionLease) NativeBinding() RuntimePersistentRepairScopedBindingWitness {
	if l == nil || l.private == nil {
		return nil
	}
	return l.private.binding
}
func (l *RuntimePersistentRepairScopedExecutionLease) ValidUntilUnixMS() int64 {
	if l == nil || l.private == nil {
		return 0
	}
	return l.private.validUntil
}
func (l *RuntimePersistentRepairScopedExecutionLease) ActivationRevision() uint64 {
	if l == nil || l.private == nil {
		return 0
	}
	return l.private.stored.Revision
}
func (l *RuntimePersistentRepairScopedExecutionLease) Publication() RuntimeCatalogPublication {
	if l == nil || l.private == nil {
		return RuntimeCatalogPublication{}
	}
	return l.private.publication
}
func persistentScopedLeaseSourceCurrentLocked(p *runtimePersistentRepairScopedExecutionLease, now time.Time) bool {
	if p == nil || p.store == nil || p.stored.Scoped == nil || p.retired.Load() || p.store.lifecycle != stateLifecycleOpen || p.store.durabilityUncertain || p.store.version.Lineage != p.lineage || now.Before(p.issued) || now.UnixMilli() >= p.validUntil || now.UnixMilli() < p.store.runtimePersistentRepairClockUnixMS.Load() || p.store.runtimeCatalogAccepted != p.catalog || p.catalog == nil || p.catalog.Publication != p.publication {
		return false
	}
	return true
}

func persistentScopedLeaseCoreCurrentLocked(p *runtimePersistentRepairScopedExecutionLease, now time.Time) bool {
	if !persistentScopedLeaseSourceCurrentLocked(p, now) {
		return false
	}
	configuration, err := profileConfigurationRevision(p.store.state, p.stored.ProfileID(), p.lineage)
	if err != nil || configuration != p.stored.ConfigurationRevision() {
		return false
	}
	if p.store.state.RuntimePersistentRepairs == nil {
		return false
	}
	for _, r := range p.store.state.RuntimePersistentRepairs.Records {
		if r.Scoped != nil && r.RecordID() == p.stored.RecordID() && r.State == RuntimePersistentRepairEnabled && r.Revision == p.stored.Revision && r.RecordSHA256() == p.stored.RecordSHA256() {
			return true
		}
	}
	return false
}
func (l *RuntimePersistentRepairScopedExecutionLease) Current() bool {
	return l.CurrentReadStatus() == RuntimeScopedCurrentReady
}

func (l *RuntimePersistentRepairScopedExecutionLease) CurrentReadStatus() RuntimeScopedCurrentStatus {
	if l == nil || l.private == nil || l.private.retired.Load() {
		return RuntimeScopedCurrentUnavailable
	}
	if !l.private.store.mu.TryLock() {
		return RuntimeScopedCurrentStoreBusy
	}
	p := l.private
	defer p.store.mu.Unlock()
	now := p.clock()
	if !persistentScopedLeaseCoreCurrentLocked(p, now) {
		p.retired.Store(true)
		return RuntimeScopedCurrentUnavailable
	}
	if persistentScopedNativeCurrent(p.binding) && p.clock().UnixMilli() < p.validUntil {
		return RuntimeScopedCurrentReady
	}
	return RuntimeScopedCurrentUnavailable
}
func (l *RuntimePersistentRepairScopedExecutionLease) MatchesScope(rule rulerepair.ScopedPersistentRuleAnchor, target routing.TargetIdentity, address string, fake bool) bool {
	return l != nil && l.private != nil && l.private.stored.Scoped != nil && rule == l.private.stored.Scoped.Reviewed.Rule && l.private.matcher.Match(target, address, fake) == rulerepair.Matches
}

func (s *Service) PrepareRuntimePersistentRepairScopedExecution(ctx context.Context, req RuntimePersistentRepairScopedExecutionRequest, reader RuntimePersistentRepairScopedBindingReader) (*RuntimePersistentRepairScopedExecutionLease, error) {
	return s.prepareRuntimePersistentRepairScopedExecution(ctx, req, reader, time.Now)
}
func (s *Service) prepareRuntimePersistentRepairScopedExecution(ctx context.Context, req RuntimePersistentRepairScopedExecutionRequest, reader RuntimePersistentRepairScopedBindingReader, clock func() time.Time) (*RuntimePersistentRepairScopedExecutionLease, error) {
	if ctx == nil || ctx.Err() != nil || reader == nil || req.ExpectedStateVersion.ValidateCommitted() != nil {
		return nil, ErrRuntimePersistentRepairConflict
	}
	store := s.stateStore()
	store.mu.Lock()
	configuration, err := profileConfigurationRevision(store.state, req.ProfileID, store.version.Lineage)
	catalog := store.runtimeCatalogAccepted
	if err != nil || configuration != req.ExpectedConfigurationRevision || store.versionLocked() != req.ExpectedStateVersion || req.ExpectedCollectionRevision != runtimePersistentRepairRevision(store.state.RuntimePersistentRepairs, store.version.Lineage) || catalog == nil || catalog.Catalog.IdentitySHA256 != req.CatalogIdentitySHA256 {
		store.mu.Unlock()
		return nil, ErrRuntimePersistentRepairConflict
	}
	var stored RuntimePersistentRepairStoredRecord
	if v := store.state.RuntimePersistentRepairs; v != nil {
		for _, r := range v.Records {
			if r.Scoped != nil && r.RecordID() == req.RecordID && r.ProfileID() == req.ProfileID && r.State == RuntimePersistentRepairEnabled && r.Revision == req.ExpectedRecordRevision && r.RecordSHA256() == req.ExpectedRecordSHA256 {
				stored = persistentScopedClone(r)
			}
		}
	}
	if stored.Scoped == nil {
		store.mu.Unlock()
		return nil, ErrRuntimePersistentRepairConflict
	}
	lineage := store.version.Lineage
	publication := catalog.Publication
	capture := catalog.CaptureID
	store.mu.Unlock()
	w, err := reader.PrepareRuntimePersistentRepairScopedBinding(ctx, RuntimePersistentRepairScopedBindingRequest{Record: persistentScopedClone(stored.Scoped), ProfileID: req.ProfileID, ConfigurationRevision: configuration, CatalogCaptureID: capture, Publication: publication})
	if errors.Is(err, rulerepair.ErrPersistentRepairNeedsReview) {
		if retireErr := retireRuntimeScopedPersistentRepair(store, stored, clock()); retireErr != nil {
			return nil, retireErr
		}
		return nil, err
	}
	if err != nil || w == nil || !persistentScopedNativeCurrent(w) {
		return nil, ErrRuntimeTemporaryTargetRouteSource
	}
	facts := persistentScopedClone(w.Facts())
	now := clock()
	actualContent := rulerepair.ScopedPersistentRepairSourceBinding(rulerepair.ScopedPersistentRepairSourceFacts{ProfileID: req.ProfileID, ProfileContentSHA256: stored.Scoped.Reviewed.ProfileContentSHA256, ConfigurationRevision: configuration, Rule: facts.Rule, Recipe: stored.Scoped.Reviewed.Recipe, ScopeSnapshot: facts.ScopeSnapshot})
	if actualContent != facts.SourceBindingSHA256 || facts.SourceBindingSHA256 != stored.Scoped.Reviewed.SourceBindingSHA256 || facts.RecipeIdentitySHA256 != stored.Scoped.Reviewed.Recipe.IdentitySHA256 || facts.Rule != stored.Scoped.Reviewed.Rule || stored.NativeBinding != nil && stored.NativeBinding.OwnerEpoch == publication.OwnerEpoch && (stored.NativeBinding.RuleRevision != publication.RuleRevision || stored.NativeBinding.ProxyRevision != publication.ProxyRevision) {
		if err := retireRuntimeScopedPersistentRepair(store, stored, now); err != nil {
			return nil, err
		}
		return nil, rulerepair.ErrPersistentRepairNeedsReview
	}
	if facts.ProfileID != req.ProfileID || facts.ConfigurationRevision != configuration || facts.SourceBindingSHA256 != stored.Scoped.Reviewed.SourceBindingSHA256 || facts.RecipeIdentitySHA256 != stored.Scoped.Reviewed.Recipe.IdentitySHA256 || facts.Rule != stored.Scoped.Reviewed.Rule || facts.Publication != publication || !runtimeCatalogBoundedText(facts.NetworkContextID, 256) || !runtimeCatalogBoundedText(facts.DNSContextID, 256) || facts.IssuedAtUnixMS <= 0 || now.UnixMilli() < facts.IssuedAtUnixMS || now.UnixMilli() >= facts.ValidUntilUnixMS || facts.ValidUntilUnixMS-facts.IssuedAtUnixMS > 30000 {
		return nil, ErrRuntimeTemporaryTargetRouteSource
	}
	matcher, err := rulerepair.PrepareScopedPersistentRepairScope(facts.ScopeSnapshot, *stored.Scoped)
	if err != nil {
		return nil, err
	}
	if err := rememberRuntimeScopedPersistentNativeBinding(store, stored, publication); err != nil {
		return nil, err
	}
	stored.NativeBinding = &RuntimePersistentRepairNativeBinding{OwnerEpoch: publication.OwnerEpoch, RuleRevision: publication.RuleRevision, ProxyRevision: publication.ProxyRevision}
	p := &runtimePersistentRepairScopedExecutionLease{store: store, lineage: lineage, catalog: catalog, stored: stored, publication: publication, binding: w, facts: facts, matcher: matcher, issued: now, validUntil: min(now.UnixMilli()+30000, facts.ValidUntilUnixMS), clock: clock}
	store.mu.Lock()
	defer store.mu.Unlock()
	if !persistentScopedLeaseCoreCurrentLocked(p, clock()) || !persistentScopedNativeCurrent(w) || ctx.Err() != nil {
		return nil, ErrRuntimeTemporaryTargetRouteSource
	}
	return &RuntimePersistentRepairScopedExecutionLease{private: p}, nil
}

type RuntimePersistentRepairScopedExecutionCollection struct {
	private *runtimePersistentRepairScopedExecutionCollection
}
type runtimePersistentRepairScopedExecutionCollection struct {
	store   *stateStore
	lineage string
	catalog *runtimeCatalogAccepted
	binding RuntimePersistentRepairScopedExecutionCollectionBinding
	leases  []*RuntimePersistentRepairScopedExecutionLease
	issued  time.Time
	clock   func() time.Time
	retired atomic.Bool
}

func (RuntimePersistentRepairScopedExecutionCollection) MarshalJSON() ([]byte, error) {
	return nil, ErrRuntimeTemporaryTargetRouteSource
}
func (*RuntimePersistentRepairScopedExecutionCollection) UnmarshalJSON([]byte) error {
	return ErrRuntimeTemporaryTargetRouteSource
}
func (c *RuntimePersistentRepairScopedExecutionCollection) Binding() RuntimePersistentRepairScopedExecutionCollectionBinding {
	if c == nil || c.private == nil {
		return RuntimePersistentRepairScopedExecutionCollectionBinding{}
	}
	return persistentScopedClone(c.private.binding)
}
func (c *RuntimePersistentRepairScopedExecutionCollection) Leases() []*RuntimePersistentRepairScopedExecutionLease {
	if c == nil || c.private == nil {
		return nil
	}
	return append([]*RuntimePersistentRepairScopedExecutionLease{}, c.private.leases...)
}
func persistentScopedCollectionCoreCurrentLocked(p *runtimePersistentRepairScopedExecutionCollection, now time.Time) bool {
	if p == nil || p.store == nil || p.retired.Load() || p.store.lifecycle != stateLifecycleOpen || p.store.durabilityUncertain || p.store.version.Lineage != p.lineage || p.store.runtimeCatalogAccepted != p.catalog || p.catalog == nil || p.catalog.Publication != p.binding.Publication || now.Before(p.issued) || now.UnixMilli() >= p.binding.ValidUntilUnixMS || p.binding.CollectionRevision != runtimePersistentRepairRevision(p.store.state.RuntimePersistentRepairs, p.lineage) {
		return false
	}
	// All installed records belong to the same profile. Hash its policy once
	// and join the two sets in linear time instead of rescanning and hashing
	// the full configuration for each candidate on every adapter boundary.
	configuration, err := profileConfigurationRevision(p.store.state, p.binding.ProfileID, p.lineage)
	if err != nil || configuration != p.binding.ConfigurationRevision {
		return false
	}
	index := make(map[string]*runtimePersistentRepairScopedExecutionLease, len(p.leases))
	for _, l := range p.leases {
		if l == nil || l.private == nil || l.private.store != p.store ||
			!persistentScopedLeaseSourceCurrentLocked(l.private, now) ||
			l.private.stored.ProfileID() != p.binding.ProfileID || l.private.stored.ConfigurationRevision() != configuration {
			return false
		}
		id := l.private.stored.RecordID()
		if index[id] != nil {
			return false
		}
		index[id] = l.private
	}
	if v := p.store.state.RuntimePersistentRepairs; v != nil {
		for _, r := range v.Records {
			if r.Scoped == nil || r.ProfileID() != p.binding.ProfileID || r.State != RuntimePersistentRepairEnabled {
				continue
			}
			id := r.RecordID()
			lease := index[id]
			if lease == nil || r.Revision != lease.stored.Revision || r.RecordSHA256() != lease.stored.RecordSHA256() {
				return false
			}
			delete(index, id)
		}
	}
	if len(index) != 0 {
		return false
	}
	for _, l := range p.leases {
		if !persistentScopedNativeCurrent(l.private.binding) {
			return false
		}
	}
	return true
}

func (c *RuntimePersistentRepairScopedExecutionCollection) Current() bool {
	return c.CurrentReadStatus() == RuntimeScopedCurrentReady
}

func (c *RuntimePersistentRepairScopedExecutionCollection) CurrentReadStatus() RuntimeScopedCurrentStatus {
	if c == nil || c.private == nil || c.private.retired.Load() {
		return RuntimeScopedCurrentUnavailable
	}
	if !c.private.store.mu.TryLock() {
		return RuntimeScopedCurrentStoreBusy
	}
	p := c.private
	defer p.store.mu.Unlock()
	if persistentScopedCollectionCoreCurrentLocked(p, p.clock()) {
		return RuntimeScopedCurrentReady
	}
	return RuntimeScopedCurrentUnavailable
}
func (s *Service) PrepareRuntimePersistentRepairScopedCollection(ctx context.Context, req RuntimePersistentRepairScopedExecutionCollectionRequest) (*RuntimePersistentRepairScopedExecutionCollection, error) {
	if ctx == nil || ctx.Err() != nil || req.ExpectedStateVersion.ValidateCommitted() != nil {
		return nil, ErrRuntimePersistentRepairConflict
	}
	store := s.stateStore()
	store.mu.Lock()
	defer store.mu.Unlock()
	catalog := store.runtimeCatalogAccepted
	now := time.Now()
	configuration, err := profileConfigurationRevision(store.state, req.ProfileID, store.version.Lineage)
	if err != nil || configuration != req.ExpectedConfigurationRevision || store.versionLocked() != req.ExpectedStateVersion || catalog == nil || catalog.Catalog.IdentitySHA256 != req.CatalogIdentitySHA256 || req.ExpectedCollectionRevision != runtimePersistentRepairRevision(store.state.RuntimePersistentRepairs, store.version.Lineage) {
		return nil, ErrRuntimePersistentRepairConflict
	}
	epoch := uint64(1)
	if v := store.state.RuntimePersistentRepairs; v != nil {
		epoch = v.Epoch
	}
	p := &runtimePersistentRepairScopedExecutionCollection{store: store, lineage: store.version.Lineage, catalog: catalog, issued: now, clock: time.Now, leases: append([]*RuntimePersistentRepairScopedExecutionLease{}, req.PreparedLeases...), binding: RuntimePersistentRepairScopedExecutionCollectionBinding{ProfileID: req.ProfileID, ConfigurationRevision: configuration, CatalogIdentitySHA256: req.CatalogIdentitySHA256, CollectionRevision: req.ExpectedCollectionRevision, Epoch: epoch, Publication: catalog.Publication, IssuedAtUnixMS: now.UnixMilli(), ValidUntilUnixMS: now.UnixMilli() + 30000, RecordIDs: []string{}}}
	sort.Slice(p.leases, func(i, j int) bool {
		if p.leases[i] == nil || p.leases[i].private == nil {
			return false
		}
		if p.leases[j] == nil || p.leases[j].private == nil {
			return true
		}
		return p.leases[i].private.stored.SavedRevision() > p.leases[j].private.stored.SavedRevision()
	})
	for _, l := range p.leases {
		if l == nil || l.private == nil {
			return nil, ErrRuntimePersistentRepairConflict
		}
		p.binding.ValidUntilUnixMS = min(p.binding.ValidUntilUnixMS, l.ValidUntilUnixMS())
		p.binding.RecordIDs = append(p.binding.RecordIDs, l.private.stored.RecordID())
	}
	if !persistentScopedCollectionCoreCurrentLocked(p, now) || ctx.Err() != nil {
		return nil, ErrRuntimeTemporaryTargetRouteSource
	}
	collection := &RuntimePersistentRepairScopedExecutionCollection{private: p}
	retained := store.runtimePersistentRepairIssued[:0]
	for _, ticket := range store.runtimePersistentRepairIssued {
		if ticket.ValidUntilUnixMS > now.UnixMilli()-runtimePersistentRepairReportWindowMS {
			retained = append(retained, ticket)
		}
	}
	store.runtimePersistentRepairIssued = append(retained, runtimePersistentRepairIssued{Scoped: collection, ValidUntilUnixMS: p.binding.ValidUntilUnixMS})
	if len(store.runtimePersistentRepairIssued) > runtimePersistentRepairIssuedLimit {
		store.runtimePersistentRepairIssued = store.runtimePersistentRepairIssued[len(store.runtimePersistentRepairIssued)-runtimePersistentRepairIssuedLimit:]
	}
	return collection, nil
}
