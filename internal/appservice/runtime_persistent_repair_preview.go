package appservice

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"math"
	"time"

	"github.com/seanbao/netpilot/internal/model"
	"github.com/seanbao/netpilot/internal/routing"
	"github.com/seanbao/netpilot/internal/rulerepair"
)

var ErrRuntimePersistentRepairPreview = errors.New("persistent repair: preview expired or must be reviewed again")

const runtimePersistentRepairPreviewLimit = 32

type RuntimePersistentRepairPreviewRequest struct {
	ComparisonReference        string
	SelectedCandidateReference string
	PersistentPermissions      *RuntimePersistentRepairScopedPermissionIntent
	Context                    RuntimeTemporaryTargetRouteContextRequest
	ExpectedCollectionRevision string
	ComparisonIdentitySHA256   string
	SelectedPath               model.PathRef
	// Nil requests the exact verified domain AND address, port and protocol.
	Scope *rulerepair.PersistentRepairScope
}

type RuntimePersistentRepairPriorityReview struct {
	Scoped       *rulerepair.ScopedPersistentRepairPreview
	RecordID     string
	Revision     uint64
	RecordSHA256 string
	Scope        rulerepair.PersistentRepairScope
	Path         string
}

type RuntimePersistentRepairPreview struct {
	Scoped             *rulerepair.ScopedPersistentRepairPreview
	ProfileID          string
	SourceStateVersion model.StateVersion
	CollectionRevision string
	PreviewID          string
	PreviewSHA256      string
	ValidUntilUnixMS   int64
	Reviewed           rulerepair.PersistentRepairPreview
	// Conservative: all enabled directives at the same original rule. If
	// predicates overlap, the new directive takes precedence on new flows.
	PotentialPriorityChanges []RuntimePersistentRepairPriorityReview
}

type runtimePersistentRepairPreviewLease struct {
	Scoped          *runtimePersistentRepairScopedPreviewLease
	Preview         RuntimePersistentRepairPreview
	Request         RuntimePersistentRepairPreviewRequest
	Reader          RuntimeTemporaryTargetRouteAuthorityReader
	NativeAuthority RuntimeTemporaryTargetRouteNativeAuthority
	Authority       routing.TemporaryTargetRouteAuthority
	Proposal        *rulerepair.PersistentRepairProposal
	CreatedAtUnixMS int64
}

type RuntimePersistentRepairReadResult struct {
	RestoredInputs         []rulerepair.PersistentRepairInput
	RestoredScopedInputs   []rulerepair.ScopedPersistentRepairInput
	RestoredInputsRevision string
	ProfileID              string
	SourceStateVersion     model.StateVersion
	ConfigurationRevision  string
	CollectionRevision     string
	Epoch                  uint64
	ObservedAtUnixMS       int64
	Records                []RuntimePersistentRepairStoredRecord
	ExecutionStatuses      map[string]RuntimePersistentRepairExecutionStatus
}

func runtimePersistentRepairClockLocked(store *stateStore, now int64) error {
	floor := store.runtimePersistentRepairClockUnixMS.Load()
	if v := store.state.RuntimePersistentRepairs; v != nil {
		floor = max(floor, v.ClockUnixMS)
	}
	if now <= 0 || now < floor {
		return routing.ErrTargetEvidenceClock
	}
	store.runtimePersistentRepairClockUnixMS.Store(now)
	return nil
}

func (s *Service) ReadRuntimePersistentRepairs(ctx context.Context, profileID string) (RuntimePersistentRepairReadResult, error) {
	return s.readRuntimePersistentRepairs(ctx, profileID, time.Now)
}

func (s *Service) readRuntimePersistentRepairs(ctx context.Context, profileID string, clock func() time.Time) (RuntimePersistentRepairReadResult, error) {
	return s.readRuntimePersistentRepairsWithExecution(ctx, profileID, clock, nil)
}

func (s *Service) ReadRuntimePersistentRepairsWithExecution(ctx context.Context, profileID string, reader RuntimePersistentRepairExecutionReader) (RuntimePersistentRepairReadResult, error) {
	if scoped, ok := reader.(RuntimePersistentRepairScopedExecutionReader); ok {
		return s.ReadRuntimePersistentRepairsWithScopedExecution(ctx, profileID, scoped)
	}
	return s.readRuntimePersistentRepairsWithExecution(ctx, profileID, time.Now, reader)
}

func (s *Service) readRuntimePersistentRepairsWithExecution(ctx context.Context, profileID string, clock func() time.Time, reader RuntimePersistentRepairExecutionReader) (RuntimePersistentRepairReadResult, error) {
	var zero RuntimePersistentRepairReadResult
	if !runtimeCatalogBoundedText(profileID, 128) {
		return zero, ErrRuntimePersistentRepairConflict
	}
	if err := ctx.Err(); err != nil {
		return zero, err
	}
	store := s.stateStore()
	store.mu.Lock()
	defer store.mu.Unlock()
	now := clock().UnixMilli()
	if err := runtimePersistentRepairClockLocked(store, now); err != nil {
		return zero, err
	}
	revision, err := profileConfigurationRevision(store.state, profileID, store.version.Lineage)
	if err != nil {
		return zero, err
	}
	result := RuntimePersistentRepairReadResult{ProfileID: profileID, SourceStateVersion: store.versionLocked(), ConfigurationRevision: revision,
		CollectionRevision: runtimePersistentRepairRevision(store.state.RuntimePersistentRepairs, store.version.Lineage), Epoch: 1,
		ObservedAtUnixMS: now, Records: []RuntimePersistentRepairStoredRecord{}}
	inputs := store.state.Profiles[profileID].RepairInputs
	result.RestoredInputsRevision = profileRepairInputsRevision(inputs, profileID, store.version.Lineage)
	if inputs != nil {
		result.RestoredInputs = rulerepair.ClonePersistentRepairInputs(inputs.Items)
		result.RestoredScopedInputs = persistentScopedClone(inputs.ScopedItems)
	}
	if v := cloneRuntimePersistentRepairs(store.state.RuntimePersistentRepairs); v != nil {
		result.Epoch = v.Epoch
		for _, item := range v.Records {
			if item.ProfileID() == profileID {
				result.Records = append(result.Records, item)
			}
		}
	}
	observeRuntimePersistentRepairExecutionLocked(ctx, store, &result, reader, clock)
	return result, nil
}

func (s *Service) PreviewRuntimePersistentRepair(ctx context.Context, req RuntimePersistentRepairPreviewRequest, reader RuntimeTemporaryTargetRouteAuthorityReader) (RuntimePersistentRepairPreview, error) {
	// Current public authorization only accepts separately reviewed scoped
	// custody. V1 observations/names remain stored data, never fresh consent.
	if req.Context.Scoped == nil && req.ComparisonReference == "" {
		return RuntimePersistentRepairPreview{}, ErrRuntimePersistentRepairPreview
	}
	return s.previewRuntimePersistentRepair(ctx, req, reader, time.Now)
}

func (s *Service) previewRuntimePersistentRepair(ctx context.Context, req RuntimePersistentRepairPreviewRequest, reader RuntimeTemporaryTargetRouteAuthorityReader, clock func() time.Time) (RuntimePersistentRepairPreview, error) {
	if req.Context.Scoped != nil || req.ComparisonReference != "" {
		return s.previewRuntimeScopedPersistentRepair(ctx, req, reader, clock)
	}
	if req.ComparisonReference != "" || req.SelectedCandidateReference != "" || req.PersistentPermissions != nil {
		return RuntimePersistentRepairPreview{}, ErrRuntimePersistentRepairPreview
	}
	var zero RuntimePersistentRepairPreview
	if !validConfigurationRevision(req.ExpectedCollectionRevision) || !validConfigurationRevision(req.ComparisonIdentitySHA256) {
		return zero, ErrRuntimePersistentRepairPreview
	}
	store := s.stateStore()
	store.mu.Lock()
	defer store.mu.Unlock()
	now := clock().UnixMilli()
	if err := runtimePersistentRepairClockLocked(store, now); err != nil {
		return zero, err
	}
	if now > math.MaxInt64-30_000 {
		return zero, ErrRuntimePersistentRepairPreview
	}
	if req.ExpectedCollectionRevision != runtimePersistentRepairRevision(store.state.RuntimePersistentRepairs, store.version.Lineage) {
		return zero, ErrRuntimePersistentRepairConflict
	}
	resolved, source, proof, _, authority, err := resolveRuntimePersistentRepairLocked(ctx, store, req, reader, clock)
	if err != nil {
		return zero, err
	}
	scope, err := rulerepair.ExactPersistentRepairScope(rulerepair.Target{Identity: proof.Target, Address: proof.DestinationIP})
	if err != nil {
		return zero, err
	}
	if req.Scope != nil {
		scope = *req.Scope
	}
	proposal, err := rulerepair.PreviewPersistentRepairFromComparison(source, proof, authority, scope, now)
	if err != nil {
		return zero, err
	}
	view := proposal.View()
	result := RuntimePersistentRepairPreview{ProfileID: req.Context.ProfileID, SourceStateVersion: resolved.SourceStateVersion,
		CollectionRevision: req.ExpectedCollectionRevision, Reviewed: view,
		ValidUntilUnixMS:         min(now+30_000, resolved.SourceValidUntilUnixMS, view.ReviewUntilUnixMS),
		PotentialPriorityChanges: []RuntimePersistentRepairPriorityReview{}}
	active := 0
	if v := cloneRuntimePersistentRepairs(store.state.RuntimePersistentRepairs); v != nil {
		for _, item := range v.Records {
			if item.State != RuntimePersistentRepairRevoked {
				active++
			}
			if item.Scoped != nil {
				continue
			}
			prior := item.Record.Reviewed
			if item.State == RuntimePersistentRepairEnabled && prior.ProfileID == view.ProfileID && prior.OriginalRuleIndex == view.OriginalRuleIndex && prior.OriginalRuleFingerprint == view.OriginalRuleFingerprint {
				result.PotentialPriorityChanges = append(result.PotentialPriorityChanges, RuntimePersistentRepairPriorityReview{RecordID: item.Record.ID,
					Revision: item.Revision, RecordSHA256: item.Record.IdentitySHA256, Scope: prior.Scope, Path: prior.Path})
			}
		}
	}
	if active >= runtimePersistentRepairActiveLimit {
		return zero, ErrRuntimePersistentRepairCapacity
	}
	completed := clock().UnixMilli()
	if err := runtimePersistentRepairClockLocked(store, completed); err != nil {
		return zero, err
	}
	if completed >= result.ValidUntilUnixMS {
		return zero, ErrRuntimePersistentRepairPreview
	}
	for id, lease := range store.runtimePersistentRepairPreviews {
		if completed >= lease.Preview.ValidUntilUnixMS {
			delete(store.runtimePersistentRepairPreviews, id)
		}
	}
	if len(store.runtimePersistentRepairPreviews) >= runtimePersistentRepairPreviewLimit {
		return zero, ErrRuntimePersistentRepairCapacity
	}
	result.PreviewID, err = freshRuntimeTemporaryTargetID("prp1:")
	if err != nil {
		return zero, err
	}
	b, err := json.Marshal(result)
	if err != nil {
		return zero, err
	}
	h := sha256.Sum256(b)
	result.PreviewSHA256 = "sha256:" + hex.EncodeToString(h[:])
	// Neither request slices nor returned presentation can mutate the retained
	// command capability. No lease is restored from durable records on restart.
	b, _ = json.Marshal(result)
	var retained RuntimePersistentRepairPreview
	if err := json.Unmarshal(b, &retained); err != nil {
		return zero, err
	}
	retainedScope := proposal.View().Scope
	req.Scope = &retainedScope
	if store.runtimePersistentRepairPreviews == nil {
		store.runtimePersistentRepairPreviews = map[string]runtimePersistentRepairPreviewLease{}
	}
	store.runtimePersistentRepairPreviews[result.PreviewID] = runtimePersistentRepairPreviewLease{Preview: retained, Request: req, Reader: reader,
		NativeAuthority: resolved.NativeAuthority, Authority: resolved.Authority, Proposal: proposal, CreatedAtUnixMS: now}
	return result, nil
}

// Both preview and journal commit rejoin the Core-admitted business event,
// exact native completed comparison and retained original rule/provider objects.
// The UI supplies content references, never source snapshots or permission bits.
func resolveRuntimePersistentRepairLocked(ctx context.Context, store *stateStore, req RuntimePersistentRepairPreviewRequest, reader RuntimeTemporaryTargetRouteAuthorityReader, clock func() time.Time) (
	resolved RuntimeTemporaryTargetRouteContextResult, source rulerepair.PersistentRepairSource, proof routing.FixedAddressComparison, snapshot *rulerepair.Snapshot, authority rulerepair.RepairAuthority, err error) {
	resolved, err = resolveRuntimeTemporaryTargetRouteContextLocked(ctx, store, req.Context, reader, clock)
	if err != nil {
		return
	}
	if resolved.Context.Constraint.Class != routing.RuleConstraintAdaptive || resolved.Rule.ResolutionKind != routing.RuleResolutionConcreteRule || resolved.Rule.RuleSpace != "main" {
		err = rulerepair.ErrDenied
		return
	}
	var selected routing.BoundPathRef
	found := false
	for _, path := range resolved.AllowedCandidates {
		if path.Type == routing.PathTypeDirect {
			authority.AllowedPaths = append(authority.AllowedPaths, "DIRECT")
		} else {
			authority.AllowedPaths = append(authority.AllowedPaths, path.Name)
		}
		if string(path.Type) == req.SelectedPath.Type && path.Name == req.SelectedPath.Name {
			selected, found = path, true
		}
	}
	if !found {
		err = routing.ErrNoCandidateScope
		return
	}
	if err = joinRuntimeTargetComparisonLocked(ctx, store, &resolved, req.ComparisonIdentitySHA256, selected, reader, clock); err != nil {
		return
	}
	comparisonReader, ok := reader.(RuntimeTargetComparisonReader)
	sourceReader, sourceOK := reader.(RuntimePersistentRepairSourceReader)
	if !ok || !sourceOK {
		err = ErrRuntimeTemporaryTargetRouteSource
		return
	}
	proof, err = comparisonReader.ReadRuntimeTargetComparison(ctx, resolved.NativeAuthority, req.ComparisonIdentitySHA256)
	if err != nil {
		return
	}
	if proof.IdentitySHA256 != req.ComparisonIdentitySHA256 || proof.SelectedPath != selected {
		err = rulerepair.ErrFence
		return
	}
	source, err = sourceReader.ReadRuntimePersistentRepairSource(ctx, resolved.NativeAuthority, req.ComparisonIdentitySHA256)
	if err != nil {
		return
	}
	snapshot, err = rulerepair.ValidatePersistentRepairSource(source, proof)
	if err != nil {
		return
	}
	authority.Context = rulerepair.Context{SnapshotIdentity: snapshot.Identity(), OwnerEpoch: resolved.Authority.Source.OwnerEpoch,
		NetworkContextID: resolved.NativeAuthority.DNSCapture.NetworkContextID, DNSContextID: resolved.NativeAuthority.DNSCapture.DNSContextID}
	authority.CanOverrideConcreteRule = true // Derived only from the Core constraint above.
	if err = reader.ValidateRuntimeTemporaryTargetRouteAuthority(ctx, resolved.NativeAuthority); err != nil {
		return
	}
	completed := clock().UnixMilli()
	if err = runtimePersistentRepairClockLocked(store, completed); err != nil {
		return
	}
	if completed >= resolved.SourceValidUntilUnixMS || completed < proof.VerifiedAtUnixMS {
		err = ErrRuntimePersistentRepairPreview
		return
	}
	err = ctx.Err()
	return
}
