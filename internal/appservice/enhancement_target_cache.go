package appservice

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"reflect"
	"slices"
	"sort"

	"github.com/seanbao/netpilot/internal/model"
	"github.com/seanbao/netpilot/internal/routing"
)

// Schema29 data is inert raw history, not execution permission. In particular
// no nativeAuthenticated RAM bit, private anchor, lease or actor is serialized.
type runtimeEnhancementTargetCacheState struct {
	SchemaVersion                          uint32 `json:"schema_version"`
	ObservedAtUnixMS, DiscardThroughUnixMS int64
	Entries                                []runtimeEnhancementTargetCacheStoredEntry
	Barriers                               []runtimeEnhancementTargetClearBarrier
	Saved                                  *runtimeEnhancementTargetCacheSaved
}
type runtimeEnhancementTargetCacheStoredEntry struct {
	ShortBudget               *runtimeShortExplorationBudget     `json:",omitempty"`
	PassiveQualification      *runtimeScopedPassiveQualification `json:",omitempty"`
	Key                       runtimeEnhancementLearningKey
	Candidates                []routing.ScopedNativeRankCandidate
	Snapshot                  routing.TargetEvidenceSnapshot
	LastUsedUnixMS            int64
	UDPTransfer               *udpTransferLedger                         `json:",omitempty"`
	Transfer                  *runtimeScopedTransferState                `json:",omitempty"`
	Adoptions                 []RuntimeEnhancementTargetTransferAdoption `json:",omitempty"`
	DatagramAttempts          []RuntimeEnhancementDatagramAttempt        `json:",omitempty"`
	DatagramAttemptsTruncated bool                                       `json:",omitempty"`
}
type runtimeEnhancementTargetClearBarrier struct {
	ProfileID       string
	Target          routing.TargetIdentity
	ClearedAtUnixMS int64
}
type runtimeEnhancementTargetCacheSaved struct {
	ID, ProfileID    string
	ValidUntilUnixMS int64
	Entries          []runtimeEnhancementTargetCacheStoredEntry
}

type RuntimeEnhancementTargetCacheRequest struct {
	ProfileID  string
	Target     *routing.TargetIdentity
	Address    *routing.TargetAddressFilter
	SnapshotID string
	NowUnixMS  int64
}
type RuntimeEnhancementTargetCacheEntry struct {
	ID, ProfileID, RecordID string
	Target                  routing.TargetIdentity
	// Outer validity is diagnostic availability, not DNS/health/permission.
	// Evidence summaries and transfer facts keep their original own deadlines.
	ObservedAtUnixMS, ValidUntilUnixMS int64
	Evidence                           routing.TargetEvidenceSnapshot
	Source                             RuntimeEnhancementTargetCacheSource
	LastTLSHelloRace                   *RuntimeEnhancementTLSHelloRace
	PathCandidates                     []RuntimeEnhancementTargetPathCandidate
	Transfer                           *RuntimeEnhancementTargetTransferEvidence
	SetupPriors                        []RuntimeEnhancementProxySetupPrior
	ResponseStartPriors                []RuntimeEnhancementResponseStartPrior
	DatagramAttempts                   []RuntimeEnhancementDatagramAttempt
	DatagramAttemptLimit               uint32
	DatagramAttemptsTruncated          bool
}
type RuntimeEnhancementTargetCacheReadResult struct {
	SourceStateVersion      model.StateVersion
	CacheRevision           string
	Entries                 []RuntimeEnhancementTargetCacheEntry
	SavedSnapshotID         string
	RestoreValidUntilUnixMS int64
	SavedTargets            []routing.TargetIdentity
}
type RuntimeEnhancementTargetCacheMutationResult struct {
	SourceStateVersion model.StateVersion
	SnapshotID         string
	AffectedTargets    uint32
}

func cloneRuntimeEnhancementTargetCacheState(v *runtimeEnhancementTargetCacheState) *runtimeEnhancementTargetCacheState {
	return cloneScopedCacheState(v)
}

func newRuntimeEnhancementTargetLearningStore(v *runtimeEnhancementTargetCacheState) *runtimeEnhancementTargetLearningStore {
	c := &runtimeEnhancementTargetLearningStore{savedAuthenticated: map[string]map[runtimeEnhancementLearningKey]bool{}}
	if v == nil {
		return c
	}
	view := &runtimeEnhancementTargetLearningView{entries: map[runtimeEnhancementLearningKey]runtimeEnhancementTargetLearningEntry{}, observedAt: v.ObservedAtUnixMS, discardThrough: v.DiscardThroughUnixMS, barriers: append([]runtimeEnhancementTargetClearBarrier{}, v.Barriers...)}
	for _, stored := range v.Entries {
		entry := runtimeEnhancementTargetLearningEntry{shortBudget: stored.ShortBudget, passiveQualification: stored.PassiveQualification, candidates: stored.Candidates, snapshot: stored.Snapshot, lastUsed: stored.LastUsedUnixMS, udpTransfer: cloneUDPTransferLedger(stored.UDPTransfer), transfer: cloneScopedTransferState(stored.Transfer), adoptions: cloneScopedAdoptions(stored.Adoptions), datagramAttempts: cloneScopedDatagramAttempts(stored.DatagramAttempts), datagramAttemptsTruncated: stored.DatagramAttemptsTruncated}
		entry.nativeAuthenticationOrigin = nativeAuthenticationRawLoad
		entry.paths = append([]routing.BoundPathRef{}, stored.Snapshot.Paths...)
		encoded, _ := json.Marshal(stored.Key)
		entry.order = string(encoded)
		view.entries[stored.Key] = entry
	}
	c.view.Store(view)
	return c
}
func runtimeEnhancementTargetCacheStateFromView(view *runtimeEnhancementTargetLearningView) *runtimeEnhancementTargetCacheState {
	v := &runtimeEnhancementTargetCacheState{SchemaVersion: 1, ObservedAtUnixMS: view.observedAt, DiscardThroughUnixMS: view.discardThrough, Barriers: append([]runtimeEnhancementTargetClearBarrier{}, view.barriers...)}
	for key, entry := range view.entries {
		v.Entries = append(v.Entries, runtimeEnhancementTargetCacheStoredEntry{ShortBudget: entry.shortBudget, PassiveQualification: entry.passiveQualification, Key: key, Candidates: entry.candidates, Snapshot: entry.snapshot, LastUsedUnixMS: entry.lastUsed, UDPTransfer: entry.udpTransfer, Transfer: entry.transfer, Adoptions: cloneScopedAdoptions(entry.adoptions), DatagramAttempts: cloneScopedDatagramAttempts(entry.datagramAttempts), DatagramAttemptsTruncated: entry.datagramAttemptsTruncated})
	}
	sort.Slice(v.Entries, func(i, j int) bool {
		a, _ := json.Marshal(v.Entries[i].Key)
		b, _ := json.Marshal(v.Entries[j].Key)
		return string(a) < string(b)
	})
	return cloneRuntimeEnhancementTargetCacheState(v)
}
func persistRuntimeEnhancementTargetLearningView(ctx context.Context, store *stateStore, cache *runtimeEnhancementTargetLearningStore, view *runtimeEnhancementTargetLearningView, savedOverride ...*runtimeEnhancementTargetCacheSaved) error {
	if ctx.Err() != nil {
		return ctx.Err()
	}
	if !store.mu.TryLock() {
		return context.DeadlineExceeded
	}
	defer store.mu.Unlock()
	if err := store.ensureWritableLocked(); err != nil {
		return err
	}
	evidenceMutation := beginRuntimeEnhancementAuthorityRuntimeEvidenceMutationLocked(store)
	defer endRuntimeEnhancementAuthorityRuntimeEvidenceMutationLocked(store, evidenceMutation)
	before := cloneStateFileForRuntimeMutation(store.state)
	next := runtimeEnhancementTargetCacheStateFromView(view)
	if len(savedOverride) != 0 {
		next.Saved = savedOverride[0]
	} else if previous := store.state.RuntimeScopedTargetCache; previous != nil && previous.Saved != nil {
		// Keep the candidate independent of the rollback image without cloning
		// active entries again just to retain the separately saved raw snapshot.
		next.Saved = cloneRuntimeEnhancementTargetCacheState(&runtimeEnhancementTargetCacheState{Saved: previous.Saved}).Saved
	}
	store.state.RuntimeScopedTargetCache = next
	invalidateRuntimeEnhancementTargetDeletedProfiles(&store.state)
	if err := validateRuntimeEnhancementTargetCacheState(&store.state); err != nil {
		store.state = before
		return err
	}
	if store.backend == nil {
		version, err := store.nextVersionLocked()
		if err != nil {
			store.state = before
			return err
		}
		store.setVersionLocked(version)
		publishRuntimeEnhancementAuthorityLocked(store)
		return nil
	}
	err := store.commitMutationLocked(before)
	if err != nil && persistenceWasInstalled(err) {
		// Even if durability is repaired before any flow reads Current(), an
		// installed-but-uncertain write cannot leave the previous authenticated
		// view active or promote newly loaded history. Preserve raw diagnostics
		// only; a future actual native outcome must establish new custody.
		inert := newRuntimeEnhancementTargetLearningStore(store.state.RuntimeScopedTargetCache)
		if view := inert.view.Load(); view != nil {
			for key, entry := range view.entries {
				entry.nativeAuthenticationOrigin = nativeAuthenticationUncertainPersist
				view.entries[key] = entry
			}
		}
		cache.savedAuthenticated = nil
		cache.view.Store(inert.view.Load())
	}
	return err
}
func validateRuntimeEnhancementTargetCacheState(state *stateFile) error {
	v := state.RuntimeScopedTargetCache
	if v == nil {
		return nil
	}
	if v.SchemaVersion != 1 || v.ObservedAtUnixMS <= 0 || v.DiscardThroughUnixMS < 0 || v.DiscardThroughUnixMS > v.ObservedAtUnixMS || len(v.Entries) > 256 {
		return ErrRuntimeEnhancementTargetLearning
	}
	validate := func(entries []runtimeEnhancementTargetCacheStoredEntry) error {
		pairs := 0
		seen := map[runtimeEnhancementLearningKey]bool{}
		for _, entry := range entries {
			key := entry.Key
			if b := entry.ShortBudget; b != nil && (key.Target.Protocol != routing.TargetTCP || b.StartedUnixMS <= 0 || b.StartedUnixMS > entry.LastUsedUnixMS || len(b.Reserved) != len(entry.Candidates) || slices.ContainsFunc(b.Reserved, func(n uint16) bool { return n > shortExplorationSamples })) {
				return ErrRuntimeEnhancementTargetLearning
			}
			if entry.PassiveQualification != nil && !validPassiveQualification(key, entry.Candidates, entry.Snapshot, entry.PassiveQualification) {
				return ErrRuntimeEnhancementTargetLearning
			}
			if seen[key] || key.AutomaticGroupSHA256 != "" && !validConfigurationRevision(key.AutomaticGroupSHA256) || key.CandidateWindow > routing.MaxPolicyPaths || state.Profiles[key.Scope.ProfileID].Profile == nil || len(entry.Candidates) == 0 || len(entry.Candidates) > 8 || len(entry.Snapshot.Leases) != 1 ||
				entry.LastUsedUnixMS <= 0 || entry.LastUsedUnixMS > v.ObservedAtUnixMS || entry.Snapshot.ObservedAtUnixMS > v.ObservedAtUnixMS || key.Target != entry.Snapshot.Leases[0].Target ||
				key.Scope.CollectionEpoch == 0 || key.Scope.SlotEpoch == 0 || key.Scope.RecordID == "" || key.RuleSpace == "" || key.OriginalAdapter == "" {
				return ErrRuntimeEnhancementTargetLearning
			}
			seen[key] = true
			if err := validateUDPTransferLedger(entry); err != nil {
				return err
			}
			if err := validateScopedTransferState(entry); err != nil {
				return err
			}
			if err := validateScopedAdoptions(entry); err != nil {
				return err
			}
			if err := validateScopedDatagramAttempts(entry); err != nil {
				return err
			}
			if err := routing.ValidateTargetEvidenceSnapshot(entry.Snapshot, entry.Snapshot.Scope, entry.Snapshot.ScopeEpoch, entry.Snapshot.ObservedAtUnixMS); err != nil {
				return err
			}
			paths := make([]routing.BoundPathRef, 0, len(entry.Candidates))
			for _, candidate := range entry.Candidates {
				path, err := routing.ScopedNativeCandidatePath(entry.Snapshot.Scope.Profile, entry.Snapshot.Paths[0].GraphGeneration, candidate)
				if err != nil {
					return ErrRuntimeEnhancementTargetLearning
				}
				paths = append(paths, path)
			}
			if !reflect.DeepEqual(paths, entry.Snapshot.Paths) {
				return ErrRuntimeEnhancementTargetLearning
			}
			if key.Scope.ProfileID != entry.Snapshot.Scope.Profile.ID || key.Scope.ContentSHA256 != entry.Snapshot.Scope.Profile.ContentSHA256 || key.Scope.ConfigurationRevision != entry.Snapshot.Scope.ConfigurationRevision || key.DNSContextID != entry.Snapshot.Scope.DNSContextID || key.Scope.Network.OpaqueID != entry.Snapshot.Scope.NetworkContextID {
				return ErrRuntimeEnhancementTargetLearning
			}
			pairsForEntry := map[routing.BoundPathRef]bool{}
			for _, record := range entry.Snapshot.Records {
				pairsForEntry[record.Key.Path] = true
			}
			pairs += len(pairsForEntry)
		}
		if pairs > 256 {
			return ErrRuntimeEnhancementTargetLearning
		}
		return nil
	}
	if err := validate(v.Entries); err != nil {
		return err
	}
	seenBarriers := map[runtimeEnhancementTargetClearBarrier]bool{}
	for _, barrier := range v.Barriers {
		if state.Profiles[barrier.ProfileID].Profile == nil || seenBarriers[barrier] || barrier.ClearedAtUnixMS <= 0 || barrier.ClearedAtUnixMS > v.ObservedAtUnixMS || barrier.Target != (routing.TargetIdentity{}) && routing.ValidateTargetIdentity(barrier.Target) != nil {
			return ErrRuntimeEnhancementTargetLearning
		}
		seenBarriers[barrier] = true
	}
	if v.Saved != nil {
		if v.Saved.ID == "" || v.Saved.ProfileID == "" || len(v.Saved.Entries) > 256 || v.Saved.ValidUntilUnixMS <= 0 {
			return ErrRuntimeEnhancementTargetLearning
		}
		if err := validate(v.Saved.Entries); err != nil {
			return err
		}
		for _, entry := range v.Saved.Entries {
			if entry.Key.Scope.ProfileID != v.Saved.ProfileID {
				return ErrRuntimeEnhancementTargetLearning
			}
		}
	}
	return nil
}

// A profile deletion retires its raw cache and undo snapshot in the same Core
// transaction; unrelated profile data and facts remain untouched.
func invalidateRuntimeEnhancementTargetDeletedProfiles(state *stateFile) {
	v := state.RuntimeScopedTargetCache
	if v == nil {
		return
	}
	// Published cache containers are retained by read snapshots. Profile
	// deletion must replace, never overwrite their slices or Saved pointer.
	next := *v
	entries := make([]runtimeEnhancementTargetCacheStoredEntry, 0, len(v.Entries))
	for _, entry := range v.Entries {
		if state.Profiles[entry.Key.Scope.ProfileID].Profile != nil {
			entries = append(entries, entry)
		}
	}
	next.Entries = entries
	barriers := make([]runtimeEnhancementTargetClearBarrier, 0, len(v.Barriers))
	for _, barrier := range v.Barriers {
		if state.Profiles[barrier.ProfileID].Profile != nil {
			barriers = append(barriers, barrier)
		}
	}
	next.Barriers = barriers
	if v.Saved != nil && state.Profiles[v.Saved.ProfileID].Profile == nil {
		next.Saved = nil
	}
	if len(entries) == len(v.Entries) && len(barriers) == len(v.Barriers) && next.Saved == v.Saved {
		return
	}
	state.RuntimeScopedTargetCache = &next
}

// A pre-clear observation can still be delivered by a short-lived source
// lease, or by an established flow that outlived that lease. Keep exact
// cutoffs for both. The snapshot byte budget also applies to bursts of clears.
func (cache *runtimeEnhancementTargetLearningStore) compactClearBarriers(view *runtimeEnhancementTargetLearningView, now int64) {
	if len(view.barriers) == 0 {
		return
	}
	cache.flowsMu.Lock()
	defer cache.flowsMu.Unlock()
	retained := view.barriers[:0]
	for _, barrier := range view.barriers {
		keep := now-barrier.ClearedAtUnixMS < maxEnhancementCaptureLifetimeMS
		if !keep {
			for flow := range cache.flows {
				f := flow.private
				if !f.retired.Load() && now < max(f.positiveUntil, scopedFlowTrialDeadline(flow)) &&
					barrier.blocks(f.key, f.facts.StartedAtUnixMS) {
					keep = true
					break
				}
			}
		}
		if keep {
			retained = append(retained, barrier)
		}
	}
	view.barriers = retained
}

func (cache *runtimeEnhancementTargetLearningStore) addClearBarrier(view *runtimeEnhancementTargetLearningView, req RuntimeEnhancementTargetCacheRequest) {
	cache.compactClearBarriers(view, req.NowUnixMS)
	barrier := runtimeEnhancementTargetClearBarrier{ProfileID: req.ProfileID, ClearedAtUnixMS: req.NowUnixMS}
	if req.Target != nil {
		barrier.Target = *req.Target
	}
	retained := view.barriers[:0]
	for _, old := range view.barriers {
		if old.ProfileID != req.ProfileID || req.Target != nil && old.Target != barrier.Target {
			retained = append(retained, old)
		}
	}
	view.barriers = append(retained, barrier)
}

func (b runtimeEnhancementTargetClearBarrier) blocks(key runtimeEnhancementLearningKey, started int64) bool {
	return b.ProfileID == key.Scope.ProfileID && (b.Target == (routing.TargetIdentity{}) || b.Target == key.Target) && started <= b.ClearedAtUnixMS
}

func runtimeEnhancementTargetCleared(view *runtimeEnhancementTargetLearningView, key runtimeEnhancementLearningKey, started int64) bool {
	for _, barrier := range view.barriers {
		if barrier.blocks(key, started) {
			return true
		}
	}
	return false
}
func validRuntimeEnhancementTargetCacheRequest(store *stateStore, req RuntimeEnhancementTargetCacheRequest) error {
	if req.NowUnixMS <= 0 || store.state.Profiles[req.ProfileID].Profile == nil ||
		req.Target != nil && routing.ValidateTargetIdentity(*req.Target) != nil ||
		req.Address != nil && (req.Target != nil || req.Address.Validate() != nil) {
		return ErrRuntimeEnhancementTargetLearning
	}
	if v := store.state.RuntimeScopedTargetCache; v != nil && req.NowUnixMS < v.ObservedAtUnixMS {
		return routing.ErrTargetEvidenceClock
	}
	return nil
}
func scopedCacheEntryUntil(entry runtimeEnhancementTargetCacheStoredEntry) int64 {
	until := int64(0)
	if entry.Transfer != nil {
		until = entry.Transfer.Decision.ValidUntilUnixMS
	}
	for _, record := range entry.Snapshot.Records {
		for _, event := range record.Events {
			until = max(until, event.ValidUntilUnixMS)
		}
	}
	return until
}

func scopedCacheDiagnosticUntil(entry runtimeEnhancementTargetCacheStoredEntry) int64 {
	return max(scopedCacheEntryUntil(entry), scopedAdoptionHistoryUntil(entry.Adoptions), scopedDatagramDiagnosticUntil(entry.DatagramAttempts), entry.UDPTransfer.until())
}

// Read returns non-executable, detached evidence; actual health still requires
// an opaque current confirmed learner/lease and private native receipt custody.
func (s *Service) ReadRuntimeEnhancementTargetCache(ctx context.Context, req RuntimeEnhancementTargetCacheRequest) (RuntimeEnhancementTargetCacheReadResult, error) {
	if ctx == nil || ctx.Err() != nil {
		return RuntimeEnhancementTargetCacheReadResult{}, ErrRuntimeEnhancementTargetLearning
	}
	store := s.stateStore()
	store.mu.Lock()
	if ctx.Err() != nil {
		store.mu.Unlock()
		return RuntimeEnhancementTargetCacheReadResult{}, ctx.Err()
	}
	if err := validRuntimeEnhancementTargetCacheRequest(store, req); err != nil {
		store.mu.Unlock()
		return RuntimeEnhancementTargetCacheReadResult{}, err
	}
	snapshot := captureScopedCacheReadSnapshotLocked(store, req)
	store.mu.Unlock()
	// Raw cache containers and live views are immutable once published. All
	// serialization, hashing, reduction and native callbacks run off Core.mu.
	v := cloneRuntimeEnhancementTargetCacheState(snapshot.state)
	result := RuntimeEnhancementTargetCacheReadResult{SourceStateVersion: snapshot.version, CacheRevision: runtimeEnhancementTargetCacheRevision(v), Entries: []RuntimeEnhancementTargetCacheEntry{}}
	defer stripScopedCacheReadPageHandles(&result)
	if v == nil {
		return result, nil
	}
	for _, entry := range v.Entries {
		if entry.Key.Scope.ProfileID != req.ProfileID || req.Target != nil && entry.Key.Target != *req.Target ||
			req.Address != nil && !req.Address.Matches(entry.Key.Target) || scopedCacheDiagnosticUntil(entry) <= req.NowUnixMS {
			continue
		}
		entry.Adoptions = scopedAdoptionsAt(entry.Adoptions, req.NowUnixMS)
		encoded, _ := json.Marshal(entry.Key)
		h := sha256.Sum256(encoded)
		evidence, err := runtimeEnhancementTargetEvidenceAt(entry.Snapshot, req.NowUnixMS)
		if err != nil {
			return RuntimeEnhancementTargetCacheReadResult{}, err
		}
		row := RuntimeEnhancementTargetCacheEntry{ID: "sha256:" + hex.EncodeToString(h[:]), ProfileID: req.ProfileID, RecordID: entry.Key.Scope.RecordID, Target: entry.Key.Target,
			ObservedAtUnixMS: entry.Snapshot.ObservedAtUnixMS, ValidUntilUnixMS: scopedCacheDiagnosticUntil(entry), Evidence: evidence,
			Source: scopedTransferReadSource(entry.Key), PathCandidates: []RuntimeEnhancementTargetPathCandidate{}, Transfer: scopedTransferReadEvidence(entry, req.NowUnixMS)}
		row.DatagramAttempts = scopedDatagramAttemptsAt(entry.DatagramAttempts, req.NowUnixMS)
		row.DatagramAttemptLimit, row.DatagramAttemptsTruncated = RuntimeEnhancementDatagramAttemptLimit, entry.DatagramAttemptsTruncated
		captured := snapshot.entries[entry.Key]
		if r := captured.live.lastTLSHelloRace; r != nil && captured.live.nativeAuthenticated && r.ObservedAtUnixMS <= req.NowUnixMS && req.NowUnixMS-r.ObservedAtUnixMS < defaultTransferDecisionTTLMS {
			frozen := *r
			row.LastTLSHelloRace = &frozen
		}
		var current *RuntimeEnhancementTargetTransferCurrent
		if row.Transfer != nil {
			current = readScopedTransferCurrentPageSnapshot(ctx, captured, entry, req.NowUnixMS)
			row.Transfer.Current = current
		} else if captured.live.nativeAuthenticated && (len(captured.live.proxySetups) != 0 || len(captured.live.responseStarts) != 0) {
			current = readScopedTransferCurrentPageSnapshot(ctx, captured, entry, req.NowUnixMS)
		}
		if snapshot.pageCurrents == nil {
			snapshot.pageCurrents = make(map[runtimeEnhancementLearningKey]*RuntimeEnhancementTargetTransferCurrent)
		}
		snapshot.pageCurrents[entry.Key] = current
		row.SetupPriors = readScopedProxySetupPriorsSnapshot(captured.live, entry, evidence, current, req.NowUnixMS)
		row.ResponseStartPriors = readScopedResponseStartPriorsSnapshot(captured.live, entry, evidence, current, req.NowUnixMS)
		for _, candidate := range entry.Candidates {
			path, err := routing.ScopedNativeCandidatePath(entry.Snapshot.Scope.Profile, entry.Snapshot.Paths[0].GraphGeneration, candidate)
			if err != nil {
				return RuntimeEnhancementTargetCacheReadResult{}, err
			}
			row.PathCandidates = append(row.PathCandidates, RuntimeEnhancementTargetPathCandidate{Path: path, CandidateIdentity: candidate.Identity})
		}
		result.Entries = append(result.Entries, row)
		snapshot.rowKeys = append(snapshot.rowKeys, entry.Key)
	}
	if v.Saved != nil && v.Saved.ProfileID == req.ProfileID && v.Saved.ValidUntilUnixMS > req.NowUnixMS {
		result.SavedSnapshotID, result.RestoreValidUntilUnixMS = v.Saved.ID, v.Saved.ValidUntilUnixMS
		seen := map[routing.TargetIdentity]bool{}
		for _, entry := range v.Saved.Entries {
			if !seen[entry.Key.Target] {
				seen[entry.Key.Target] = true
				result.SavedTargets = append(result.SavedTargets, entry.Key.Target)
			}
		}
		sort.Slice(result.SavedTargets, func(i, j int) bool {
			a, _ := json.Marshal(result.SavedTargets[i])
			b, _ := json.Marshal(result.SavedTargets[j])
			return string(a) < string(b)
		})
	}
	finalizeScopedCacheReadSnapshot(store, snapshot, req, &result)
	if req.Target != nil && len(result.Entries) > 1 {
		orderScopedTargetCacheEntries(result.Entries)
	}
	return result, nil
}

// Exact-target detail reads put the authorization the reader could still
// establish first. Sort only the detached presentation rows, after final
// checks may have withdrawn Current facets. Stable ties keep the stored key
// order; neither the stored cache nor an already frozen page is reordered.
func orderScopedTargetCacheEntries(entries []RuntimeEnhancementTargetCacheEntry) {
	hasCurrentPermission := func(entry RuntimeEnhancementTargetCacheEntry) bool {
		if entry.Transfer == nil || entry.Transfer.Current == nil {
			return false
		}
		current := entry.Transfer.Current
		return current.SourceCurrent != nil && *current.SourceCurrent &&
			current.PermissionCurrent != nil && *current.PermissionCurrent
	}
	sort.SliceStable(entries, func(i, j int) bool {
		left, right := entries[i], entries[j]
		leftCurrent, rightCurrent := hasCurrentPermission(left), hasCurrentPermission(right)
		if leftCurrent != rightCurrent {
			return leftCurrent
		}
		return left.ObservedAtUnixMS > right.ObservedAtUnixMS
	})
}

// PAGE fences remain available through final validity/withdrawal scrubbing,
// then leave the detached DTO before any public return or frozen JSON clone.
func stripScopedCacheReadPageHandles(result *RuntimeEnhancementTargetCacheReadResult) {
	for i := range result.Entries {
		entry := &result.Entries[i]
		for j := range entry.SetupPriors {
			entry.SetupPriors[j].pageSamples = nil
		}
		for j := range entry.ResponseStartPriors {
			entry.ResponseStartPriors[j].pageSamples = nil
		}
		if entry.Transfer != nil && entry.Transfer.Current != nil {
			entry.Transfer.Current.pageChains = nil
		}
	}
}

type runtimeScopedCacheReadSnapshot struct {
	state         *runtimeEnhancementTargetCacheState
	version       model.StateVersion
	accepted      *runtimeCatalogAccepted
	learning      *runtimeEnhancementTargetLearningStore
	view          *runtimeEnhancementTargetLearningView
	configuration string
	entries       map[runtimeEnhancementLearningKey]runtimeScopedTransferReadSnapshot
	rowKeys       []runtimeEnhancementLearningKey
	pageCurrents  map[runtimeEnhancementLearningKey]*RuntimeEnhancementTargetTransferCurrent
}

func captureScopedCacheReadSnapshotLocked(store *stateStore, req RuntimeEnhancementTargetCacheRequest) runtimeScopedCacheReadSnapshot {
	s := runtimeScopedCacheReadSnapshot{state: store.state.RuntimeScopedTargetCache, version: store.versionLocked(), accepted: store.runtimeCatalogAccepted,
		learning: store.scopedEnhancementLearning, entries: make(map[runtimeEnhancementLearningKey]runtimeScopedTransferReadSnapshot)}
	s.configuration, _ = profileConfigurationRevision(store.state, req.ProfileID, s.version.Lineage)
	if s.learning != nil {
		s.view = s.learning.view.Load()
	}
	if s.state != nil {
		for _, entry := range s.state.Entries {
			if entry.Key.Scope.ProfileID != req.ProfileID || req.Target != nil && entry.Key.Target != *req.Target ||
				req.Address != nil && !req.Address.Matches(entry.Key.Target) || scopedCacheDiagnosticUntil(entry) <= req.NowUnixMS {
				continue
			}
			s.entries[entry.Key] = captureScopedTransferReadSnapshotLocked(store, entry.Key, req.NowUnixMS)
		}
	}
	return s
}

// Final authorization facets are observations only. Busy/changed authority
// yields unknown, never a stale true or a blocking retry. Historical evidence,
// the frozen state version/cache revision and original deadlines remain intact.
func finalizeScopedCacheReadSnapshot(store *stateStore, snapshot runtimeScopedCacheReadSnapshot, req RuntimeEnhancementTargetCacheRequest, result *RuntimeEnhancementTargetCacheReadResult) {
	valid := false
	if store.mu.TryLock() {
		configuration, err := profileConfigurationRevision(store.state, req.ProfileID, store.version.Lineage)
		valid = err == nil && configuration == snapshot.configuration && store.version.Lineage == snapshot.version.Lineage &&
			store.versionLocked().Generation >= snapshot.version.Generation && store.lifecycle == stateLifecycleOpen && !store.durabilityUncertain &&
			store.state.RuntimeScopedTargetCache == snapshot.state &&
			store.runtimeCatalogAccepted == snapshot.accepted && store.scopedEnhancementLearning == snapshot.learning &&
			(snapshot.learning == nil || snapshot.learning.view.Load() == snapshot.view)
		if valid {
			for key, captured := range snapshot.entries {
				current := captureScopedTransferReadSnapshotLocked(store, key, req.NowUnixMS)
				if !scopedTransferReadAuthorityEqual(current, captured) {
					valid = false
					break
				}
			}
		}
		store.mu.Unlock()
	}
	if valid {
		// Transfer-only decisive-write fences do not revoke independent source,
		// grant permission or setup/response priors. They withdraw only receipt
		// custody and executable trial budget. Do not invoke another native read.
		for i := range result.Entries {
			entry := &result.Entries[i]
			if i < len(snapshot.rowKeys) {
				captured := snapshot.entries[snapshot.rowKeys[i]]
				pageCurrent := snapshot.pageCurrents[snapshot.rowKeys[i]]
				live := captured.live
				withdrawn := scopedTransferChainWithdrawn(live) || !scopedComparisonWriteCurrent(live) ||
					live.trial != nil && live.trial.private != nil && live.trial.private.suspended.Load()
				if withdrawn && entry.Transfer != nil && entry.Transfer.Current != nil {
					value := false
					entry.Transfer.Current.ReceiptCustodyCurrent = &value
					// Preserve an already observed exact retired registry budget as
					// truthful history, not executable allowance. Live/unknown credit
					// remains unavailable after known withdrawal.
					budget := entry.Transfer.Current.Trial
					if budget == nil || budget.Retired == nil || !*budget.Retired {
						entry.Transfer.Current.Trial = nil
					}
				}
				for j := range entry.SetupPriors {
					prior := &entry.SetupPriors[j]
					prior.SourceCurrent = scopedPageRecheckCurrent(pageCurrent, prior.pageSamples, prior.SourceCurrent)
					if prior.SourceCurrent == nil && prior.EligibleForRank != nil && *prior.EligibleForRank {
						value := false
						prior.EligibleForRank = &value
						if prior.State == "waiting_prior_current" {
							prior.State = "observed_only"
						}
					}
					if scopedTransferCandidateChainWithdrawn(live, prior.CandidateIdentity) {
						value, eligible := false, false
						prior.SourceCurrent, prior.EligibleForRank, prior.State = &value, &eligible, "historical"
					}
				}
				for j := range entry.ResponseStartPriors {
					prior := &entry.ResponseStartPriors[j]
					prior.SourceCurrent = scopedPageRecheckCurrent(pageCurrent, prior.pageSamples, prior.SourceCurrent)
					if prior.SourceCurrent == nil && prior.EligibleForRank != nil && *prior.EligibleForRank {
						value := false
						prior.EligibleForRank = &value
						if prior.State == "waiting_prior_current" {
							prior.State = "observed_only"
						}
					}
					if scopedTransferCandidateChainWithdrawn(live, prior.CandidateIdentity) {
						value, eligible := false, false
						prior.SourceCurrent, prior.EligibleForRank, prior.State = &value, &eligible, "historical"
					}
				}
			}
		}
		return
	}
	for i := range result.Entries {
		entry := &result.Entries[i]
		if entry.Transfer != nil && entry.Transfer.Current != nil {
			entry.Transfer.Current.SourceCurrent, entry.Transfer.Current.PermissionCurrent, entry.Transfer.Current.ReceiptCustodyCurrent = nil, nil, nil
			entry.Transfer.Current.Trial = nil
		}
		for j := range entry.SetupPriors {
			prior := &entry.SetupPriors[j]
			prior.SourceCurrent, prior.PermissionCurrent = nil, nil
			if prior.EligibleForRank != nil {
				value := false
				prior.EligibleForRank = &value
			}
			if prior.ValidUntilUnixMS > req.NowUnixMS && (prior.State == "waiting_prior_current" || prior.State == "historical") {
				prior.State = "observed_only"
			}
		}
		for j := range entry.ResponseStartPriors {
			prior := &entry.ResponseStartPriors[j]
			prior.SourceCurrent, prior.PermissionCurrent = nil, nil
			if prior.EligibleForRank != nil {
				value := false
				prior.EligibleForRank = &value
			}
			if prior.ValidUntilUnixMS > req.NowUnixMS && (prior.State == "waiting_prior_current" || prior.State == "historical") {
				prior.State = "observed_only"
			}
		}
	}
}

func (s *Service) ClearRuntimeEnhancementTargetCache(ctx context.Context, req RuntimeEnhancementTargetCacheRequest) (RuntimeEnhancementTargetCacheMutationResult, error) {
	if ctx == nil || ctx.Err() != nil {
		return RuntimeEnhancementTargetCacheMutationResult{}, ErrRuntimeEnhancementTargetLearning
	}
	store := s.stateStore()
	if !store.mu.TryLock() {
		return RuntimeEnhancementTargetCacheMutationResult{}, context.DeadlineExceeded
	}
	if err := validRuntimeEnhancementTargetCacheRequest(store, req); err != nil {
		store.mu.Unlock()
		return RuntimeEnhancementTargetCacheMutationResult{}, err
	}
	cache := store.scopedEnhancementLearning
	if cache == nil {
		cache = newRuntimeEnhancementTargetLearningStore(store.state.RuntimeScopedTargetCache)
		store.scopedEnhancementLearning = cache
	}
	store.mu.Unlock()
	if !cache.mu.TryLock() {
		return RuntimeEnhancementTargetCacheMutationResult{}, context.DeadlineExceeded
	}
	defer cache.mu.Unlock()
	previous := cache.view.Load()
	if previous == nil {
		previous = &runtimeEnhancementTargetLearningView{entries: map[runtimeEnhancementLearningKey]runtimeEnhancementTargetLearningEntry{}}
	}
	next := newRuntimeEnhancementTargetLearningStore(runtimeEnhancementTargetCacheStateFromView(previous)).view.Load()
	next.observedAt = req.NowUnixMS
	saved := &runtimeEnhancementTargetCacheSaved{ProfileID: req.ProfileID}
	auth := map[runtimeEnhancementLearningKey]bool{}
	for key, entry := range previous.entries {
		if key.Scope.ProfileID == req.ProfileID && (req.Target == nil || key.Target == *req.Target) {
			saved.Entries = append(saved.Entries, runtimeEnhancementTargetCacheStoredEntry{ShortBudget: entry.shortBudget, PassiveQualification: entry.passiveQualification, Key: key, Candidates: entry.candidates, Snapshot: entry.snapshot, LastUsedUnixMS: entry.lastUsed, UDPTransfer: entry.udpTransfer, Transfer: entry.transfer, Adoptions: cloneScopedAdoptions(entry.adoptions), DatagramAttempts: cloneScopedDatagramAttempts(entry.datagramAttempts), DatagramAttemptsTruncated: entry.datagramAttemptsTruncated})
			saved.ValidUntilUnixMS = max(saved.ValidUntilUnixMS, scopedCacheDiagnosticUntil(saved.Entries[len(saved.Entries)-1]))
			auth[key] = entry.nativeAuthenticated
			delete(next.entries, key)
		} else {
			// Preserve the original immutable same-process record, including
			// its private observations/fences; no raw history gains authority.
			next.entries[key] = entry
		}
	}
	cache.addClearBarrier(next, req)
	var persistErr error
	if len(saved.Entries) != 0 {
		sort.Slice(saved.Entries, func(i, j int) bool {
			a, _ := json.Marshal(saved.Entries[i].Key)
			b, _ := json.Marshal(saved.Entries[j].Key)
			return string(a) < string(b)
		})
		encoded, _ := json.Marshal(saved)
		h := sha256.Sum256(encoded)
		saved.ID = "sha256:" + hex.EncodeToString(h[:])
		persistErr = persistRuntimeEnhancementTargetLearningView(ctx, store, cache, next, saved)
	} else {
		// An empty clear still installs a barrier against in-flight outcomes.
		persistErr = persistRuntimeEnhancementTargetLearningView(ctx, store, cache, next)
	}
	if persistErr != nil {
		return RuntimeEnhancementTargetCacheMutationResult{}, persistErr
	}
	store.mu.Lock()
	version := store.versionLocked()
	store.mu.Unlock()
	if saved.ID != "" {
		cache.savedAuthenticated = map[string]map[runtimeEnhancementLearningKey]bool{saved.ID: auth}
	}
	cache.view.Store(next)
	unique := map[routing.TargetIdentity]bool{}
	for _, entry := range saved.Entries {
		unique[entry.Key.Target] = true
	}
	return RuntimeEnhancementTargetCacheMutationResult{SourceStateVersion: version, SnapshotID: saved.ID, AffectedTargets: uint32(len(unique))}, nil
}
func (s *Service) RestoreRuntimeEnhancementTargetCache(ctx context.Context, req RuntimeEnhancementTargetCacheRequest) (RuntimeEnhancementTargetCacheMutationResult, error) {
	if ctx == nil || ctx.Err() != nil {
		return RuntimeEnhancementTargetCacheMutationResult{}, ErrRuntimeEnhancementTargetLearning
	}
	store := s.stateStore()
	store.mu.Lock()
	if err := validRuntimeEnhancementTargetCacheRequest(store, req); err != nil {
		store.mu.Unlock()
		return RuntimeEnhancementTargetCacheMutationResult{}, err
	}
	v := cloneRuntimeEnhancementTargetCacheState(store.state.RuntimeScopedTargetCache)
	cache := store.scopedEnhancementLearning
	if cache == nil {
		cache = newRuntimeEnhancementTargetLearningStore(v)
		store.scopedEnhancementLearning = cache
	}
	store.mu.Unlock()
	if v == nil || v.Saved == nil || v.Saved.ProfileID != req.ProfileID || v.Saved.ID != req.SnapshotID || v.Saved.ValidUntilUnixMS <= req.NowUnixMS {
		return RuntimeEnhancementTargetCacheMutationResult{}, errors.New("scoped cache: saved facts unavailable or expired")
	}
	if !cache.mu.TryLock() {
		return RuntimeEnhancementTargetCacheMutationResult{}, context.DeadlineExceeded
	}
	defer cache.mu.Unlock()
	// The saved snapshot may have changed while waiting for the cache writer.
	if !store.mu.TryLock() {
		return RuntimeEnhancementTargetCacheMutationResult{}, context.DeadlineExceeded
	}
	v = cloneRuntimeEnhancementTargetCacheState(store.state.RuntimeScopedTargetCache)
	store.mu.Unlock()
	if v == nil || v.Saved == nil || v.Saved.ProfileID != req.ProfileID || v.Saved.ID != req.SnapshotID || v.Saved.ValidUntilUnixMS <= req.NowUnixMS {
		return RuntimeEnhancementTargetCacheMutationResult{}, errors.New("scoped cache: saved facts changed or expired")
	}
	previous := cache.view.Load()
	next := newRuntimeEnhancementTargetLearningStore(runtimeEnhancementTargetCacheStateFromView(previous)).view.Load()
	next.observedAt = req.NowUnixMS
	for key, entry := range previous.entries {
		// Undo does not reload or renew records that were never cleared.
		next.entries[key] = entry
	}
	changed := map[routing.TargetIdentity]bool{}
	for _, stored := range v.Saved.Entries {
		if scopedCacheDiagnosticUntil(stored) <= req.NowUnixMS {
			continue
		}
		if _, exists := next.entries[stored.Key]; exists {
			// Undo never replaces newer post-clear evidence or active cooling.
			continue
		}
		entry := runtimeEnhancementTargetLearningEntry{shortBudget: stored.ShortBudget, passiveQualification: stored.PassiveQualification, candidates: stored.Candidates, paths: stored.Snapshot.Paths, snapshot: stored.Snapshot, lastUsed: stored.LastUsedUnixMS, nativeAuthenticated: cache.savedAuthenticated[req.SnapshotID][stored.Key], udpTransfer: cloneUDPTransferLedger(stored.UDPTransfer), transfer: cloneScopedTransferState(stored.Transfer), adoptions: cloneScopedAdoptions(stored.Adoptions), datagramAttempts: cloneScopedDatagramAttempts(stored.DatagramAttempts), datagramAttemptsTruncated: stored.DatagramAttemptsTruncated}
		if !entry.nativeAuthenticated {
			entry.nativeAuthenticationOrigin = nativeAuthenticationRawLoad
		}
		encoded, _ := json.Marshal(stored.Key)
		entry.order = string(encoded)
		next.entries[stored.Key] = entry
		changed[stored.Key.Target] = true
	}
	pruneEnhancementLearningView(next, req.NowUnixMS)
	if err := persistRuntimeEnhancementTargetLearningView(ctx, store, cache, next); err != nil {
		return RuntimeEnhancementTargetCacheMutationResult{}, err
	}
	cache.view.Store(next)
	store.mu.Lock()
	version := store.versionLocked()
	store.mu.Unlock()
	return RuntimeEnhancementTargetCacheMutationResult{SourceStateVersion: version, SnapshotID: req.SnapshotID, AffectedTargets: uint32(len(changed))}, nil
}
