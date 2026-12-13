package appservice

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"math"
	"strings"
	"unicode"
	"unicode/utf8"

	"github.com/seanbao/netpilot/internal/model"
	"github.com/seanbao/netpilot/internal/routing"
)

// RuntimeCatalogSnapshotReference retains one already admitted private source.
// It is only a read fence, not consent or an execution lease. A fresh transport
// reader must not replace a still-current capture merely to rebuild a plan.
type RuntimeCatalogSnapshotReference struct {
	store         *stateStore
	accepted      *runtimeCatalogAccepted
	profile       string
	configuration string
	artifact      string
	capture       string
	publication   RuntimeCatalogPublication
}

// ReadRuntimeCatalogSnapshotReference checks a matching retained source through
// its original trusted reader. Owner is never inferred from the request artifact.
// A nil reference means absent or genuinely different configuration; a matching
// source validation error is never permission to re-admit in this same call.
func (s *Service) ReadRuntimeCatalogSnapshotReference(ctx context.Context, req RuntimeCatalogAdmissionRequest) (RuntimeCatalogAdmissionResult, *RuntimeCatalogSnapshotReference, error) {
	var zero RuntimeCatalogAdmissionResult
	if err := ctx.Err(); err != nil {
		return zero, nil, err
	}
	if req.ExpectedStateVersion.ValidateCommitted() != nil || !runtimeCatalogBoundedText(req.ProfileID, 256) ||
		!validConfigurationRevision(req.ExpectedConfigurationRevision) || !validConfigurationRevision(req.ExpectedArtifactSHA256) ||
		req.ExpectedOwnerEpoch != "" || req.NowUnixMS <= 0 {
		return zero, nil, ErrRuntimeCatalogFence
	}
	store := s.stateStore()
	store.mu.Lock()
	defer store.mu.Unlock()
	if err := store.ensureWritableLocked(); err != nil {
		return zero, nil, err
	}
	if req.ExpectedStateVersion != store.versionLocked() {
		return zero, nil, ErrRuntimeCatalogFence
	}
	config, err := runtimeTargetConfigLocked(store, req.ProfileID, req.NowUnixMS)
	if err != nil || config.ConfigurationRevision != req.ExpectedConfigurationRevision {
		return zero, nil, ErrRuntimeCatalogFence
	}
	accepted := store.runtimeCatalogAccepted
	if accepted == nil || accepted.Catalog.Source.Profile.ID != config.ProfileID ||
		accepted.Catalog.Source.Profile.ContentSHA256 != config.Profile.ContentSHA256 ||
		accepted.Catalog.Source.ConfigurationRevision != config.ConfigurationRevision || accepted.Publication.ArtifactSHA256 != req.ExpectedArtifactSHA256 {
		return zero, nil, nil
	}
	if err := runtimeTargetClockLocked(store, req.NowUnixMS); err != nil {
		return zero, nil, err
	}
	current, err := runtimeCatalogCurrentLocked(ctx, store, config, accepted.Catalog.IdentitySHA256)
	if err != nil {
		return zero, nil, err
	}
	if err := ctx.Err(); err != nil {
		return zero, nil, err
	}
	ref := &RuntimeCatalogSnapshotReference{store: store, accepted: current, profile: config.ProfileID,
		configuration: config.ConfigurationRevision, artifact: req.ExpectedArtifactSHA256,
		capture: current.CaptureID, publication: current.Publication}
	return RuntimeCatalogAdmissionResult{Catalog: cloneRuntimeCatalog(current.Catalog), SourceStateVersion: store.versionLocked()}, ref, nil
}

// Validate fences the exact retained capture after plan construction. Equal
// semantic catalog hashes cannot conceal a replacement capture or source ABA.
func (r *RuntimeCatalogSnapshotReference) Validate(ctx context.Context, version model.StateVersion) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	if r == nil || r.store == nil || r.accepted == nil || version.ValidateCommitted() != nil {
		return ErrRuntimeCatalogFence
	}
	store := r.store
	store.mu.Lock()
	defer store.mu.Unlock()
	if err := store.ensureWritableLocked(); err != nil {
		return err
	}
	if store.versionLocked() != version || store.runtimeCatalogAccepted != r.accepted ||
		r.accepted.CaptureID != r.capture || r.accepted.Publication != r.publication {
		return ErrRuntimeCatalogFence
	}
	config, err := runtimeTargetConfigLocked(store, r.profile, store.runtimeTargetClockUnixMS)
	if err != nil || config.ConfigurationRevision != r.configuration || r.accepted.Publication.ArtifactSHA256 != r.artifact {
		return ErrRuntimeCatalogFence
	}
	if _, err := runtimeCatalogCurrentLocked(ctx, store, config, r.accepted.Catalog.IdentitySHA256); err != nil {
		return err
	}
	return ctx.Err()
}

// AdmitRuntimeRouteCatalog reads the actual runtime through a trusted port.
// Request identity only fences the expected owner/configuration; it is never
// accepted as evidence that native loaded those bytes or matched those rules.
func (s *Service) AdmitRuntimeRouteCatalog(ctx context.Context, req RuntimeCatalogAdmissionRequest, reader RuntimeCatalogReader) (RuntimeCatalogAdmissionResult, error) {
	if err := ctx.Err(); err != nil {
		return RuntimeCatalogAdmissionResult{}, err
	}
	if reader == nil || req.ExpectedStateVersion.ValidateCommitted() != nil || req.ProfileID == "" ||
		!validConfigurationRevision(req.ExpectedConfigurationRevision) || !validConfigurationRevision(req.ExpectedArtifactSHA256) || req.NowUnixMS <= 0 {
		return RuntimeCatalogAdmissionResult{}, ErrRuntimeCatalogFence
	}
	capture, err := reader.ReadRuntimeRouteCatalog(ctx)
	if err != nil {
		return RuntimeCatalogAdmissionResult{}, runtimeCatalogReadError(err)
	}
	if !capture.Complete || !runtimeCatalogBoundedText(capture.CaptureID, 128) ||
		capture.Publication.OwnerEpoch != req.ExpectedOwnerEpoch || capture.Publication.ArtifactSHA256 != req.ExpectedArtifactSHA256 {
		return RuntimeCatalogAdmissionResult{}, ErrRuntimeCatalogSource
	}
	if capture.RuleObjectCount > routing.MaxRouteCatalogRules || len(capture.Rules) > routing.MaxRouteCatalogBindings {
		return RuntimeCatalogAdmissionResult{}, ErrRuntimeCatalogCapacity
	}
	if err := reader.ValidateRuntimeRouteCatalog(ctx, capture.CaptureID, capture.Publication); err != nil {
		return RuntimeCatalogAdmissionResult{}, runtimeCatalogReadError(err)
	}
	store := s.stateStore()
	store.mu.Lock()
	defer store.mu.Unlock()
	if req.ExpectedStateVersion != store.versionLocked() {
		return RuntimeCatalogAdmissionResult{}, withEnhancementGrantReadRejection(ErrRuntimeCatalogFence, "catalog_admission.state_version")
	}
	if err := runtimeTargetClockLocked(store, req.NowUnixMS); err != nil {
		return RuntimeCatalogAdmissionResult{}, err
	}
	config, err := runtimeTargetConfigLocked(store, req.ProfileID, req.NowUnixMS)
	if err != nil {
		return RuntimeCatalogAdmissionResult{}, err
	}
	if config.ConfigurationRevision != req.ExpectedConfigurationRevision {
		return RuntimeCatalogAdmissionResult{}, withEnhancementGrantReadRejection(ErrRuntimeCatalogFence, "catalog_admission.configuration")
	}
	if !config.RuntimePolicy.Enabled {
		return RuntimeCatalogAdmissionResult{}, withEnhancementGrantReadRejection(ErrRuntimeCatalogFence, "catalog_admission.policy")
	}
	if !runtimeCatalogArtifactIssuedLocked(store, config, capture.Publication.ArtifactSHA256) {
		return RuntimeCatalogAdmissionResult{}, withEnhancementGrantReadRejection(ErrRuntimeCatalogFence, "catalog_admission.artifact")
	}
	graph, err := routing.BuildPathGraph(config.Profile, runtimeProfileGraphGeneration(config.Profile.ContentSHA256))
	if err != nil {
		return RuntimeCatalogAdmissionResult{}, err
	}
	source := routing.RouteCatalogSource{Profile: graph.ProfileIdentity, ConfigurationRevision: config.ConfigurationRevision,
		OwnerEpoch: capture.Publication.OwnerEpoch, ArtifactSHA256: capture.Publication.ArtifactSHA256,
		NativeEpoch: capture.Publication.NativeEpoch, RuleRevision: capture.Publication.RuleRevision, ProxyRevision: capture.Publication.ProxyRevision}
	rows, err := runtimeCatalogBindNativeRows(graph, capture.Rules)
	if err != nil {
		return RuntimeCatalogAdmissionResult{}, err
	}
	catalog, err := routing.BuildRouteCatalog(routing.RouteCatalogBuildInput{Graph: graph, Source: source, Rules: rows,
		RuleObjectCount: capture.RuleObjectCount, Complete: true})
	if err != nil {
		return RuntimeCatalogAdmissionResult{}, err
	}
	previous := store.runtimeCatalogAccepted
	if previous != nil && previous.Publication.OwnerEpoch == capture.Publication.OwnerEpoch {
		if capture.Publication.NativeEpoch < previous.Publication.NativeEpoch ||
			capture.Publication.NativeEpoch == previous.Publication.NativeEpoch && capture.Publication != previous.Publication {
			return RuntimeCatalogAdmissionResult{}, ErrRuntimeCatalogSource
		}
	}
	// Check after all pages, mapping and Core state validation. A publication
	// during capture must not enter the accepted catalog or issuance registry.
	if err := ctx.Err(); err != nil {
		return RuntimeCatalogAdmissionResult{}, err
	}
	if err := reader.ValidateRuntimeRouteCatalog(ctx, capture.CaptureID, capture.Publication); err != nil {
		return RuntimeCatalogAdmissionResult{}, runtimeCatalogReadError(err)
	}
	previousIdentity := ""
	if previous != nil {
		previousIdentity = previous.Catalog.IdentitySHA256
	} else if learning := runtimeTargetCommittedLearning(store); learning != nil {
		// A fresh capture token can revoke the previous read while the native
		// publication is unchanged. Preserve that exact durable learning scope;
		// owner/config/provider changes are already in the catalog identity.
		previousIdentity = learning.CatalogIdentitySHA256
	}
	changed := previousIdentity != catalog.IdentitySHA256
	if changed {
		learning := cloneRuntimeTargetLearning(runtimeTargetCommittedLearning(store))
		if learning != nil {
			// A changed publication retires only legacy execution evidence.
			// Ordinary rows keep their immutable original owner/source and their
			// independent diagnostic retention; they cannot initialize a scope.
			if !learning.ObservationOnly {
				if learning.ScopeEpoch == math.MaxUint64 {
					return RuntimeCatalogAdmissionResult{}, ErrRuntimeCatalogFence
				}
				learning.ScopeEpoch++
			}
			learning.RecentEvents = runtimeOrdinaryEvents(learning.RecentEvents)
			learning.ObservationOnly = learning.ObservationOnly || len(learning.RecentEvents) != 0 || len(learning.OrdinaryClearBarriers) != 0
			learning.Snapshot, learning.ObservedBindings, learning.TargetColdFloors = nil, nil, nil
			learning.TransferDecisions = nil
			learning.ColdPlanFloor = 0
			if learning.ObservationOnly {
				learning.CatalogIdentitySHA256 = "" // Current catalog lives only in the independent accepted source.
			} else {
				learning.CatalogIdentitySHA256 = catalog.IdentitySHA256
			}
			if err := store.mutateAndSaveLocked(func() { store.state.RuntimeTargetLearning = learning }); err != nil {
				return RuntimeCatalogAdmissionResult{}, err
			}
		}
		store.runtimeCatalogIssued = nil
		store.runtimeTargetIssued = nil
	}
	authorityMutation := beginRuntimeEnhancementAuthorityMutationLocked(store)
	defer endRuntimeEnhancementAuthorityMutationLocked(store, authorityMutation)
	store.runtimeCatalogAccepted = &runtimeCatalogAccepted{admittedStore: store, Catalog: catalog, NativeRules: cloneRuntimeCatalogNativeRules(capture.Rules), CaptureID: capture.CaptureID, Publication: capture.Publication, Reader: reader}
	admitEnhancementConsentOwnerLocked(store, store.runtimeCatalogAccepted)
	return RuntimeCatalogAdmissionResult{Catalog: cloneRuntimeCatalog(catalog), SourceStateVersion: store.versionLocked()}, nil
}

func runtimeCatalogBindNativeRows(graph routing.PathGraph, native []RuntimeCatalogNativeRule) ([]routing.RouteCatalogRule, error) {
	paths := make(map[string]routing.BoundPathRef)
	for _, root := range graph.Roots {
		paths[string(root.Path.Type)+"\x00"+root.Path.Name] = root.Path
		for _, member := range root.Members {
			paths[string(member.Type)+"\x00"+member.Name] = member
		}
	}
	rows := make([]routing.RouteCatalogRule, 0, len(native))
	for _, source := range native {
		if len(source.Dependencies) > routing.MaxRouteCatalogDependencies {
			return nil, ErrRuntimeCatalogCapacity
		}
		row := routing.RouteCatalogRule{RuleSpace: source.RuleSpace, RuleIndex: source.RuleIndex, RuleFingerprint: source.RuleFingerprint,
			ResolutionKind: source.ResolutionKind, ActualAdapter: source.OriginalAdapter, Disposition: source.Disposition, Disabled: source.Disabled,
			Dependencies: append([]routing.RouteCatalogDependency{}, source.Dependencies...)}
		if row.Disposition == routing.RouteCatalogRoute {
			if !runtimeCatalogBoundedText(source.AdapterKind, 128) {
				return nil, ErrRuntimeCatalogSource
			}
			kind, name := routing.PathTypeNode, source.OriginalAdapter
			if source.AdapterIsGroup {
				kind = routing.PathTypeProxyGroup
			} else if source.OriginalAdapter == "DIRECT" && source.AdapterKind == "Direct" {
				kind, name = routing.PathTypeDirect, ""
			}
			if path, exists := paths[string(kind)+"\x00"+name]; exists {
				row.OriginalPath = &path
			} else {
				// The actual native outlet remains visible, but Core has no bound
				// graph path. Do not guess permission or discard unrelated rows.
				row.Disposition = routing.RouteCatalogUnavailable
			}
		}
		rows = append(rows, row)
	}
	return rows, nil
}

func runtimeCatalogReadError(err error) error {
	if errors.Is(err, ErrRuntimeCatalogReadUnavailable) || errors.Is(err, context.Canceled) || errors.Is(err, context.DeadlineExceeded) {
		return err
	}
	return fmt.Errorf("%w: %v", ErrRuntimeCatalogSource, err)
}

func cloneRuntimeCatalogNativeRules(rows []RuntimeCatalogNativeRule) []RuntimeCatalogNativeRule {
	result := append([]RuntimeCatalogNativeRule{}, rows...)
	for i := range result {
		result[i].Dependencies = append([]routing.RouteCatalogDependency{}, rows[i].Dependencies...)
	}
	return result
}

func runtimeCatalogCurrentLocked(ctx context.Context, store *stateStore, config *model.RuntimeConfig, identity string) (*runtimeCatalogAccepted, error) {
	accepted := store.runtimeCatalogAccepted
	if accepted == nil || identity != accepted.Catalog.IdentitySHA256 || accepted.Catalog.Source.Profile.ID != config.ProfileID ||
		accepted.Catalog.Source.Profile.ContentSHA256 != config.Profile.ContentSHA256 || accepted.Catalog.Source.ConfigurationRevision != config.ConfigurationRevision ||
		!config.RuntimePolicy.Enabled {
		return nil, ErrRuntimeCatalogFence
	}
	if err := accepted.Reader.ValidateRuntimeRouteCatalog(ctx, accepted.CaptureID, accepted.Publication); err != nil {
		// Failure to acquire a bounded native/Core read is not evidence that
		// its publication changed. Never consume custody on caller cancellation.
		if cancelled := ctx.Err(); cancelled != nil {
			return nil, cancelled
		}
		if errors.Is(err, context.Canceled) || errors.Is(err, context.DeadlineExceeded) {
			return nil, err
		}
		withdrawRuntimeCatalogLocked(store, accepted, errors.Is(err, ErrRuntimeCatalogSource))
		if errors.Is(err, ErrRuntimeCatalogReadUnavailable) {
			return nil, err
		}
		return nil, fmt.Errorf("%w: %v", ErrRuntimeCatalogSource, err)
	}
	return accepted, nil
}

// ApplyRuntimeSelectorChange accepts a successor only from the in-app native
// selector operation. A successful switch always retires the old execution
// handles, even when resetting to the same effective member.
func (s *Service) ApplyRuntimeSelectorChange(change func() (RuntimeCatalogPublication, RuntimeCatalogPublication, error)) error {
	store := s.stateStore()
	store.mu.Lock()
	defer store.mu.Unlock()
	if err := store.ensureWritableLocked(); err != nil {
		return err
	}
	previous, next, err := change()
	if err != nil || previous.NativeEpoch == 0 {
		return err
	}
	accepted := store.runtimeCatalogAccepted
	if accepted != nil && accepted.Publication != previous {
		return nil
	}
	prepareSelectorConsentRecheckLocked(store, accepted, previous, next)
	if accepted != nil {
		withdrawRuntimeCatalogLocked(store, accepted, true)
	}
	return nil
}

func withdrawRuntimeCatalogLocked(store *stateStore, accepted *runtimeCatalogAccepted, sourceChanged bool) {
	mutation := beginRuntimeEnhancementAuthorityMutationLocked(store)
	defer endRuntimeEnhancementAuthorityMutationLocked(store, mutation)
	if sourceChanged {
		// Retire every private consent anchor from this publication, including
		// when a selector reset later restores the same effective member.
		for id, anchor := range store.enhancementGrantCommitted {
			if anchor.Publication == accepted.Publication {
				delete(store.enhancementGrantCommitted, id)
			}
		}
	}
	store.runtimeCatalogAccepted = nil
	store.runtimeCatalogIssued = nil
}

func cloneRuntimeCatalog(value routing.RouteCatalog) routing.RouteCatalog {
	encoded, err := json.Marshal(value)
	if err != nil {
		panic(err)
	}
	var clone routing.RouteCatalog
	if err := json.Unmarshal(encoded, &clone); err != nil {
		panic(err)
	}
	return clone
}

func runtimeCatalogBoundedText(value string, limit int) bool {
	return value != "" && len(value) <= limit && value == strings.TrimSpace(value) && utf8.ValidString(value) && strings.IndexFunc(value, unicode.IsControl) < 0
}
