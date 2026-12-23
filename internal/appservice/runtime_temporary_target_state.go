package appservice

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"math"
	"sort"

	"github.com/seanbao/netpilot/internal/routing"
)

const (
	runtimeTemporaryTargetStateSchema   = 1
	runtimeTemporaryTargetActiveLimit   = 16
	runtimeTemporaryTargetTerminalLimit = 64
	runtimeTemporaryTargetStateMaxBytes = 2 * 1024 * 1024
	RuntimeTemporaryTargetActive        = "active"
	RuntimeTemporaryTargetRevoked       = "revoked"
	RuntimeTemporaryTargetExpired       = "expired"
	RuntimeTemporaryTargetInvalidated   = "invalidated"
)

var ErrRuntimeTemporaryTargetRouteCapacity = errors.New("temporary target route: bounded capacity exhausted")
var ErrRuntimeTemporaryTargetRouteConflict = errors.New("temporary target route: reviewed target slot changed")

// Record is immutable routing provenance. Revision below is the desired-state
// transition revision: revoking a record does not rewrite its original scope,
// path, creation time or digest. Neither field attests to native installation.
type RuntimeTemporaryTargetRouteStoredRecord struct {
	Scoped            *RuntimeTemporaryTargetScopedRecord       `json:"scoped,omitempty"`
	ScopedRecentUses  []RuntimeTemporaryTargetScopedUseFacts    `json:"scoped_recent_uses,omitempty"`
	RecentUses        []RuntimeTargetEvent                      `json:"recent_uses,omitempty"`
	Record            routing.TemporaryTargetRouteRecord        `json:"record"`
	Revision          uint64                                    `json:"revision"`
	State             string                                    `json:"state"`
	ChangedAtUnixMS   int64                                     `json:"changed_at_unix_ms"`
	SourceObservation RuntimeTemporaryTargetRouteObservationRef `json:"source_observation"`
}

type runtimeTemporaryTargetRouteState struct {
	SchemaVersion uint32                                    `json:"schema_version"`
	Epoch         uint64                                    `json:"epoch"`
	ClockUnixMS   int64                                     `json:"clock_unix_ms"`
	Records       []RuntimeTemporaryTargetRouteStoredRecord `json:"records"`
}

func cloneRuntimeTemporaryTargetRoutes(value *runtimeTemporaryTargetRouteState) *runtimeTemporaryTargetRouteState {
	if value == nil {
		return nil
	}
	clone := *value
	clone.Records = cloneStateSlice(value.Records)
	for i := range clone.Records {
		row := &clone.Records[i]
		row.Record.MatchScope = routing.CloneTemporaryTargetScope(row.Record.MatchScope)
		if row.Scoped != nil {
			record := *row.Scoped
			record.Source = cloneRuntimeTemporaryTargetScopedContext(record.Source)
			row.Scoped = &record
		}
		// Both use lists have omitempty in the durable schema.
		if len(row.RecentUses) == 0 {
			row.RecentUses = nil
		} else {
			row.RecentUses = cloneStateSlice(row.RecentUses)
			for j, event := range row.RecentUses {
				row.RecentUses[j] = cloneRecentEvent(event)
			}
		}
		if len(row.ScopedRecentUses) == 0 {
			row.ScopedRecentUses = nil
		} else {
			row.ScopedRecentUses = cloneStateSlice(row.ScopedRecentUses)
			for j := range row.ScopedRecentUses {
				use := &row.ScopedRecentUses[j]
				use.AdapterChain = cloneStateSlice(use.AdapterChain)
			}
		}
	}
	return &clone
}

func validateRuntimeTemporaryTargetRoutes(state *stateFile) error {
	value := state.RuntimeTemporaryTargetRoutes
	if value == nil {
		return nil
	}
	if value.SchemaVersion != runtimeTemporaryTargetStateSchema || value.Epoch == 0 || value.ClockUnixMS <= 0 ||
		len(value.Records) > runtimeTemporaryTargetActiveLimit+runtimeTemporaryTargetTerminalLimit {
		return errors.New("temporary target route: invalid state schema, clock, epoch or capacity")
	}
	encoded, err := json.Marshal(value)
	if err != nil || len(encoded) > runtimeTemporaryTargetStateMaxBytes {
		return ErrRuntimeTemporaryTargetRouteCapacity
	}
	seenIDs := map[string]bool{}
	activeSlots := map[string]bool{}
	active, terminal := 0, 0
	recentCount := 0
	for _, stored := range value.Records {
		record := stored.Record
		if stored.Scoped != nil {
			if err := validateTemporaryScopedStoredRecord(stored); err != nil {
				return err
			}
		} else {
			if _, err := routing.CanonicalTemporaryTargetRouteRecordBytes(record); err != nil {
				return err
			}
		}
		id, revision, created := temporaryStoredRecordID(stored), temporaryStoredRecordRevision(stored), temporaryStoredCreatedAt(stored)
		if seenIDs[id] || stored.Revision < revision || stored.Revision > value.Epoch ||
			stored.ChangedAtUnixMS < created || stored.ChangedAtUnixMS > value.ClockUnixMS {
			return ErrRuntimeTemporaryTargetRouteConflict
		}
		seenIDs[id] = true
		if len(stored.RecentUses)+len(stored.ScopedRecentUses) > 8 {
			return ErrRuntimeTemporaryTargetRouteCapacity
		}
		recentCount += len(stored.RecentUses) + len(stored.ScopedRecentUses)
		seenScopedAttempts := map[string]bool{}
		for _, use := range stored.ScopedRecentUses {
			if stored.Scoped == nil || seenScopedAttempts[use.AttemptReference] || !temporaryScopedUseMatchesRecord(use, *stored.Scoped) || use.SettledAtUnixMS > value.ClockUnixMS {
				return ErrRuntimeTemporaryTargetRouteObservation
			}
			seenScopedAttempts[use.AttemptReference] = true
		}
		seenAttempts := map[string]bool{}
		for _, event := range stored.RecentUses {
			if seenAttempts[event.AttemptID] || event.TemporaryRoutesEpoch > value.Epoch || event.ObservedUnixNS/1_000_000 > value.ClockUnixMS || !runtimeTemporaryTargetUseMatchesRecord(event, record) {
				return ErrRuntimeTemporaryTargetRouteObservation
			}
			seenAttempts[event.AttemptID] = true
		}
		profileID := temporaryStoredProfileID(stored)
		if stored.Scoped == nil {
			if err := validateRuntimeTemporaryTargetReference(RuntimeTemporaryTargetRouteContextRequest{ProfileID: profileID,
				ExpectedConfigurationRevision: record.Authority.Source.ConfigurationRevision, Observation: stored.SourceObservation}); err != nil {
				return err
			}
			// F13 will retain the same exact domain/port/protocol reference while
			// adding independently verified addresses; it may never widen the slot.
			if temporaryTargetScopeIdentity(record.MatchScope) != stored.SourceObservation.Target {
				return ErrRuntimeTemporaryTargetRouteObservation
			}
		}
		switch stored.State {
		case RuntimeTemporaryTargetActive:
			active++
			key := temporaryTargetSlotKey(profileID, temporaryStoredTarget(stored))
			if activeSlots[key] || stored.Revision != revision || stored.ChangedAtUnixMS != created ||
				state.Profiles[profileID].Profile == nil {
				return ErrRuntimeTemporaryTargetRouteConflict
			}
			activeSlots[key] = true
		case RuntimeTemporaryTargetRevoked, RuntimeTemporaryTargetExpired, RuntimeTemporaryTargetInvalidated:
			terminal++
			if stored.Revision <= revision {
				return ErrRuntimeTemporaryTargetRouteConflict
			}
		default:
			return errors.New("temporary target route: invalid desired state")
		}
	}
	if active > runtimeTemporaryTargetActiveLimit || terminal > runtimeTemporaryTargetTerminalLimit || recentCount > runtimeTemporaryTargetRecentLimit {
		return ErrRuntimeTemporaryTargetRouteCapacity
	}
	return nil
}

func temporaryTargetScopeIdentity(scope routing.TemporaryTargetMatchScope) routing.TargetIdentity {
	if scope.ExactTarget != nil {
		return *scope.ExactTarget
	}
	if scope.DomainAndVerifiedAddresses != nil {
		return scope.DomainAndVerifiedAddresses.Target
	}
	return routing.TargetIdentity{}
}

func temporaryTargetSlotKey(profileID string, target routing.TargetIdentity) string {
	key, _ := routing.TargetIdentityKey(target)
	return profileID + "\x00" + key
}

// Retained target slots use their own last transition. For a never-created or
// evicted slot, the collection epoch is a bounded tombstone floor. Consequently
// pruning history can invalidate an old empty-slot review but cannot revive it.
func runtimeTemporaryTargetSlotRevision(state *runtimeTemporaryTargetRouteState, lineage, profileID string, target routing.TargetIdentity) string {
	epoch, last := uint64(1), uint64(0)
	if state != nil {
		epoch = state.Epoch
		for _, item := range state.Records {
			if temporaryStoredProfileID(item) == profileID && temporaryStoredTarget(item) == target && item.Revision > last {
				last = item.Revision
			}
		}
	}
	if last != 0 {
		epoch = last
	}
	return temporaryTargetSlotDigest(lineage, profileID, target, epoch)
}

func temporaryTargetSlotDigest(lineage, profileID string, target routing.TargetIdentity, epoch uint64) string {
	encoded, _ := json.Marshal(struct {
		Lineage, Slot string
		Revision      uint64
	}{lineage, temporaryTargetSlotKey(profileID, target), epoch})
	sum := sha256.Sum256(encoded)
	return "sha256:" + hex.EncodeToString(sum[:])
}

func nextRuntimeTemporaryTargetEpoch(value *runtimeTemporaryTargetRouteState) (uint64, error) {
	if value.Epoch == math.MaxUint64 {
		return 0, ErrRuntimeTemporaryTargetRouteCapacity
	}
	value.Epoch++
	return value.Epoch, nil
}

func terminateRuntimeTemporaryTargetRecord(value *runtimeTemporaryTargetRouteState, index int, state string, now int64) error {
	if value.Records[index].State != RuntimeTemporaryTargetActive {
		return nil
	}
	revision, err := nextRuntimeTemporaryTargetEpoch(value)
	if err != nil {
		return err
	}
	value.Records[index].Revision, value.Records[index].State, value.Records[index].ChangedAtUnixMS = revision, state, now
	value.ClockUnixMS = max(value.ClockUnixMS, now)
	return nil
}

func pruneRuntimeTemporaryTargetHistory(value *runtimeTemporaryTargetRouteState) {
	sort.Slice(value.Records, func(i, j int) bool { return value.Records[i].Revision > value.Records[j].Revision })
	terminal := 0
	kept := value.Records[:0]
	for _, record := range value.Records {
		if record.State != RuntimeTemporaryTargetActive {
			terminal++
			if terminal > runtimeTemporaryTargetTerminalLimit {
				continue
			}
		}
		kept = append(kept, record)
	}
	value.Records = kept
	pruneRuntimeTemporaryTargetUses(value)
}

// Called in the same transaction as all profile/policy mutations. Restoring
// identical YAML or re-enabling optimization cannot resurrect a retired slot.
// Expiry/source reconciliation uses its own independent state, never learning.
func invalidateRuntimeTemporaryTargetConfiguration(state *stateFile, lineage string) error {
	value := state.RuntimeTemporaryTargetRoutes
	if value == nil {
		return nil
	}
	for i, stored := range value.Records {
		if stored.State != RuntimeTemporaryTargetActive {
			continue
		}
		profileID := temporaryStoredProfileID(stored)
		revision, err := profileConfigurationRevision(*state, profileID, lineage)
		enabled := state.RuntimePolicy[profileID].Enabled
		if bundle, ok := state.RoutingPolicy[profileID]; ok {
			enabled = bundle.RuntimePolicy.Enabled
		}
		if err == nil && revision == temporaryStoredConfigurationRevision(stored) && (stored.Scoped != nil || enabled) {
			continue
		}
		if err := terminateRuntimeTemporaryTargetRecord(value, i, RuntimeTemporaryTargetInvalidated, value.ClockUnixMS); err != nil {
			return err
		}
	}
	pruneRuntimeTemporaryTargetHistory(value)
	return nil
}
