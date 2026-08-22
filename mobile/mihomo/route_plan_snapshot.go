package mihomo

import (
	"encoding/json"
	"errors"
	"fmt"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"github.com/metacubex/mihomo/tunnel"
	"github.com/seanbao/netpilot/internal/routing"
)

var (
	ErrRoutePlanSnapshotStale    = errors.New("mihomo RoutePlanSnapshot generation is stale")
	ErrRoutePlanSnapshotConflict = errors.New("mihomo RoutePlanSnapshot generation conflicts")
	ErrRoutePlanSnapshotOwner    = errors.New("mihomo RoutePlanSnapshot owner differs; structural reload is required")
)

type RoutePlanSnapshotDisposition string

const (
	RoutePlanSnapshotInstalled  RoutePlanSnapshotDisposition = "installed"
	RoutePlanSnapshotIdempotent RoutePlanSnapshotDisposition = "idempotent"
)

type RoutePlanSnapshotInstallReceipt struct {
	ContentSHA256 string                       `json:"content_sha256"`
	Disposition   RoutePlanSnapshotDisposition `json:"disposition"`
	Generation    uint64                       `json:"generation"`
	PlanCount     uint32                       `json:"plan_count"`
}

type RoutePlanSnapshotStatus struct {
	AndroidNetworkGeneration uint64                         `json:"android_network_generation"`
	ContentSHA256            string                         `json:"content_sha256"`
	DefaultPlan              RoutePlanSnapshotDefaultStatus `json:"default_plan"`
	DroppedPlanCount         uint32                         `json:"dropped_plan_count"`
	Generation               uint64                         `json:"generation"`
	GraphSHA256              string                         `json:"graph_sha256"`
	Installed                bool                           `json:"installed"`
	NetworkContextID         string                         `json:"network_context_id"`
	NetworkGeneration        uint64                         `json:"network_generation"`
	PlanCount                uint32                         `json:"plan_count"`
	PolicySHA256             string                         `json:"policy_sha256"`
	ProfileID                string                         `json:"profile_id"`
	ProfileContentSHA256     string                         `json:"profile_content_sha256"`
	SourcePlanCount          uint32                         `json:"source_plan_count"`
	ValidUntilUnixMS         int64                          `json:"valid_until_unix_ms"`
}

type RoutePlanSnapshotPathStatus struct {
	Name string `json:"name"`
	Type string `json:"type"`
}

type RoutePlanSnapshotDefaultStatus struct {
	ConfidenceBPS          uint16                       `json:"confidence_bps"`
	ConstraintClass        string                       `json:"constraint_class"`
	ConstraintSource       string                       `json:"constraint_source"`
	EligibleCandidateCount uint16                       `json:"eligible_candidate_count"`
	EnforcementMode        string                       `json:"enforcement_mode"`
	HedgeDelayMS           uint32                       `json:"hedge_delay_ms"`
	Primary                RoutePlanSnapshotPathStatus  `json:"primary"`
	ReasonCode             string                       `json:"reason_code"`
	Secondary              *RoutePlanSnapshotPathStatus `json:"secondary,omitempty"`
	ValidUntilUnixMS       int64                        `json:"valid_until_unix_ms"`
}

type installedRoutePlanSnapshotState struct {
	defaultEntry         routing.RoutePlanSnapshotEntry
	entriesByFingerprint map[string]routing.RoutePlanSnapshotEntry
	snapshot             routing.RoutePlanSnapshot
}

var (
	routePlanSnapshotInstallMu sync.Mutex
	installedRoutePlanSnapshot atomic.Pointer[installedRoutePlanSnapshotState]
)

// InstallRoutePlanSnapshotJSON atomically installs an already canonical Core
// snapshot. It never reloads Mihomo configuration; subsequent rule-mode
// connections consume it through the single post-match selector.
func InstallRoutePlanSnapshotJSON(encoded string) (string, error) {
	operations.Lock()
	defer operations.Unlock()
	state.mu.RLock()
	active := state.initialized && state.configLoaded
	state.mu.RUnlock()
	if !active {
		return "", errors.New("mihomo configuration is not active")
	}
	receipt, err := installRoutePlanSnapshot(encoded)
	if err != nil {
		return "", err
	}
	payload, err := json.Marshal(receipt)
	if err != nil {
		return "", fmt.Errorf("encode RoutePlanSnapshot receipt: %w", err)
	}
	return string(payload), nil
}

func RoutePlanSnapshotStatusJSON() (string, error) {
	current := installedRoutePlanSnapshot.Load()
	if current == nil {
		return `{"installed":false}`, nil
	}
	snapshot := current.snapshot
	status := RoutePlanSnapshotStatus{
		AndroidNetworkGeneration: snapshot.AndroidNetworkGeneration,
		ContentSHA256:            snapshot.ContentSHA256,
		DefaultPlan:              routePlanSnapshotDefaultStatus(snapshot.DefaultEntry),
		DroppedPlanCount:         snapshot.DroppedPlanCount,
		Generation:               snapshot.Generation,
		GraphSHA256:              snapshot.GraphSHA256,
		Installed:                true,
		NetworkContextID:         snapshot.NetworkContextID,
		NetworkGeneration:        snapshot.NetworkGeneration,
		PlanCount:                uint32(1 + len(snapshot.Entries)),
		PolicySHA256:             snapshot.PolicySHA256,
		ProfileID:                snapshot.ProfileIdentity.ID,
		ProfileContentSHA256:     snapshot.ProfileIdentity.ContentSHA256,
		SourcePlanCount:          snapshot.SourcePlanCount,
		ValidUntilUnixMS:         routePlanSnapshotValidUntil(snapshot),
	}
	payload, err := json.Marshal(status)
	if err != nil {
		return "", fmt.Errorf("encode RoutePlanSnapshot status: %w", err)
	}
	return string(payload), nil
}

func routePlanSnapshotDefaultStatus(
	entry routing.RoutePlanSnapshotEntry,
) RoutePlanSnapshotDefaultStatus {
	status := RoutePlanSnapshotDefaultStatus{
		ConfidenceBPS:          entry.Plan.ConfidenceBPS,
		ConstraintClass:        string(entry.Constraint.Class),
		ConstraintSource:       string(entry.Constraint.Source),
		EligibleCandidateCount: entry.Plan.EligibleCandidateCount,
		EnforcementMode:        string(entry.Constraint.EnforcementMode),
		HedgeDelayMS:           entry.Plan.HedgeDelayMS,
		Primary:                routePlanSnapshotPathStatus(entry.Plan.Primary),
		ReasonCode:             string(entry.Plan.ReasonCode),
		ValidUntilUnixMS:       entry.Plan.ValidUntilUnixMS,
	}
	if entry.Plan.Secondary != nil {
		secondary := routePlanSnapshotPathStatus(*entry.Plan.Secondary)
		status.Secondary = &secondary
	}
	return status
}

func routePlanSnapshotPathStatus(path routing.BoundPathRef) RoutePlanSnapshotPathStatus {
	return RoutePlanSnapshotPathStatus{Name: path.Name, Type: string(path.Type)}
}

func ClearRoutePlanSnapshot() {
	operations.Lock()
	defer operations.Unlock()
	clearInstalledRoutePlanSnapshot()
}

func installRoutePlanSnapshot(encoded string) (RoutePlanSnapshotInstallReceipt, error) {
	return installRoutePlanSnapshotAt(encoded, time.Now().UnixMilli())
}

func installRoutePlanSnapshotAt(encoded string, nowUnixMS int64) (RoutePlanSnapshotInstallReceipt, error) {
	snapshot, err := routing.ParseCanonicalRoutePlanSnapshot([]byte(encoded))
	if err != nil {
		return RoutePlanSnapshotInstallReceipt{}, fmt.Errorf("parse RoutePlanSnapshot: %w", err)
	}
	routePlanSnapshotInstallMu.Lock()
	defer routePlanSnapshotInstallMu.Unlock()
	if nowUnixMS <= 0 || routePlanSnapshotValidUntil(snapshot) <= nowUnixMS {
		return RoutePlanSnapshotInstallReceipt{}, ErrRoutePlanSnapshotStale
	}
	current := installedRoutePlanSnapshot.Load()
	if current != nil {
		installed := current.snapshot
		order := compareRoutePlanSnapshotOrder(snapshot, installed)
		switch {
		case order < 0:
			return RoutePlanSnapshotInstallReceipt{}, ErrRoutePlanSnapshotStale
		case order == 0:
			if snapshot.ContentSHA256 == installed.ContentSHA256 {
				return routePlanSnapshotReceipt(snapshot, RoutePlanSnapshotIdempotent), nil
			}
			// Time may expire evidence without changing Core's committed state.
			// Permit only an expired snapshot's renewal under the exact authority;
			// a still-live same-generation mutation remains a conflict.
			if routePlanSnapshotValidUntil(installed) > nowUnixMS || !sameRoutePlanSnapshotAuthority(snapshot, installed) {
				return RoutePlanSnapshotInstallReceipt{}, ErrRoutePlanSnapshotConflict
			}
		case snapshot.ProfileIdentity != installed.ProfileIdentity ||
			snapshot.GraphGeneration != installed.GraphGeneration ||
			snapshot.GraphSHA256 != installed.GraphSHA256:
			return RoutePlanSnapshotInstallReceipt{}, ErrRoutePlanSnapshotOwner
		}
	}
	entriesByFingerprint := make(map[string]routing.RoutePlanSnapshotEntry, len(snapshot.Entries))
	for _, entry := range snapshot.Entries {
		fingerprint := entry.Constraint.MatchedRuleFingerprint
		if _, duplicate := entriesByFingerprint[fingerprint]; duplicate {
			return RoutePlanSnapshotInstallReceipt{}, fmt.Errorf("duplicate RoutePlanSnapshot fingerprint %q", fingerprint)
		}
		entriesByFingerprint[fingerprint] = entry
	}
	installedRoutePlanSnapshot.Store(&installedRoutePlanSnapshotState{
		defaultEntry:         snapshot.DefaultEntry,
		entriesByFingerprint: entriesByFingerprint,
		snapshot:             snapshot,
	})
	return routePlanSnapshotReceipt(snapshot, RoutePlanSnapshotInstalled), nil
}

func routePlanSnapshotValidUntil(snapshot routing.RoutePlanSnapshot) int64 {
	deadline := snapshot.DefaultEntry.Plan.ValidUntilUnixMS
	for _, entry := range snapshot.Entries {
		deadline = min(deadline, entry.Plan.ValidUntilUnixMS)
	}
	return deadline
}

func sameRoutePlanSnapshotAuthority(left routing.RoutePlanSnapshot, right routing.RoutePlanSnapshot) bool {
	return left.ProfileIdentity == right.ProfileIdentity &&
		left.GraphGeneration == right.GraphGeneration && left.GraphSHA256 == right.GraphSHA256 &&
		left.PolicySHA256 == right.PolicySHA256 && left.NetworkContextID == right.NetworkContextID &&
		left.AndroidNetworkGeneration == right.AndroidNetworkGeneration &&
		left.NetworkGeneration == right.NetworkGeneration && left.Generation == right.Generation
}

func selectInstalledRoutePlan(resolution tunnel.RouteResolution) tunnel.RouteResolutionSelection {
	installed := installedRoutePlanSnapshot.Load()
	if installed == nil {
		return tunnel.RouteResolutionSelection{}
	}
	entry, found := installed.entriesByFingerprint[resolution.RuleFingerprint]
	if !found {
		switch resolution.Kind {
		case tunnel.RouteResolutionProfileFallback, tunnel.RouteResolutionUnmatched:
			entry = installed.defaultEntry
			found = true
		}
	}
	if !found || entry.Plan.ValidUntilUnixMS <= time.Now().UnixMilli() ||
		!sameRoutePlanAdapter(routePlanPathTag(entry.Constraint.OriginalPath), resolution.OriginalAdapter) {
		return tunnel.RouteResolutionSelection{}
	}
	recommended := routePlanPathTag(entry.Plan.Primary)
	if recommended == "" {
		return tunnel.RouteResolutionSelection{}
	}
	enforce := entry.Constraint.EnforcementMode == routing.RouteEnforcementEnforce &&
		(entry.Constraint.Class == routing.RuleConstraintAdaptive ||
			entry.Constraint.Class == routing.RuleConstraintFallback)
	secondary := ""
	hedgeDelayMS := uint32(0)
	fallbacks := make([]string, 0, max(len(entry.Plan.OrderedCandidates)-2, 0))
	if enforce && entry.Plan.Secondary != nil {
		secondary = routePlanPathTag(*entry.Plan.Secondary)
		if secondary != "" && !sameRoutePlanAdapter(secondary, recommended) {
			hedgeDelayMS = entry.Plan.HedgeDelayMS
		} else {
			secondary = ""
		}
		if secondary != "" {
			for _, path := range entry.Plan.OrderedCandidates[2:] {
				adapter := routePlanPathTag(path)
				if adapter != "" && !sameRoutePlanAdapter(adapter, recommended) &&
					!sameRoutePlanAdapter(adapter, secondary) {
					fallbacks = append(fallbacks, adapter)
				}
			}
		}
	}
	return tunnel.RouteResolutionSelection{
		Adapter:            recommended,
		Enforce:            enforce,
		FallbackAdapters:   fallbacks,
		HedgeDelayMS:       hedgeDelayMS,
		PlanIdentitySHA256: entry.PlanIdentitySHA256,
		SecondaryAdapter:   secondary,
		SnapshotGeneration: installed.snapshot.Generation,
	}
}

func routePlanPathTag(path routing.BoundPathRef) string {
	if path.Type == routing.PathTypeDirect {
		return "DIRECT"
	}
	return path.Name
}

func sameRoutePlanAdapter(left string, right string) bool {
	if left == "" || right == "" {
		return false
	}
	if left == "DIRECT" || right == "DIRECT" {
		return strings.EqualFold(left, right)
	}
	return left == right
}

func compareRoutePlanSnapshotOrder(left routing.RoutePlanSnapshot, right routing.RoutePlanSnapshot) int {
	if left.AndroidNetworkGeneration < right.AndroidNetworkGeneration {
		return -1
	}
	if left.AndroidNetworkGeneration > right.AndroidNetworkGeneration {
		return 1
	}
	if left.NetworkGeneration < right.NetworkGeneration {
		return -1
	}
	if left.NetworkGeneration > right.NetworkGeneration {
		return 1
	}
	if left.Generation < right.Generation {
		return -1
	}
	if left.Generation > right.Generation {
		return 1
	}
	return 0
}

func clearInstalledRoutePlanSnapshot() {
	routePlanSnapshotInstallMu.Lock()
	installedRoutePlanSnapshot.Store(nil)
	routePlanSnapshotInstallMu.Unlock()
}

func routePlanSnapshotReceipt(
	snapshot routing.RoutePlanSnapshot,
	disposition RoutePlanSnapshotDisposition,
) RoutePlanSnapshotInstallReceipt {
	return RoutePlanSnapshotInstallReceipt{
		ContentSHA256: snapshot.ContentSHA256,
		Disposition:   disposition,
		Generation:    snapshot.Generation,
		PlanCount:     uint32(1 + len(snapshot.Entries)),
	}
}
