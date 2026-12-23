package mihomo

import (
	"encoding/json"
	"errors"
	"fmt"
	"regexp"
	"strconv"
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
	OwnerEpoch    string                       `json:"owner_epoch,omitempty"`
	ContentSHA256 string                       `json:"content_sha256"`
	Disposition   RoutePlanSnapshotDisposition `json:"disposition"`
	Generation    uint64                       `json:"generation"`
	PlanCount     uint32                       `json:"plan_count"`
}

type RoutePlanSnapshotStatus struct {
	AutomaticRoutingState    string                          `json:"automatic_routing_state"`
	OverlayPlanCount         uint32                          `json:"overlay_plan_count,omitempty"`
	EnforcementMode          string                          `json:"enforcement_mode,omitempty"`
	CatalogIdentitySHA256    string                          `json:"catalog_identity_sha256,omitempty"`
	TemplateCount            uint32                          `json:"template_count,omitempty"`
	TargetPlanCount          uint32                          `json:"target_plan_count,omitempty"`
	TemporaryPlanCount       uint32                          `json:"temporary_plan_count,omitempty"`
	PersistentPlanCount      uint32                          `json:"persistent_plan_count,omitempty"`
	FixedOperationCount      uint32                          `json:"fixed_operation_count,omitempty"`
	DefaultEntryAbsent       bool                            `json:"default_entry_absent"`
	OwnerEpoch               string                          `json:"owner_epoch,omitempty"`
	AndroidNetworkGeneration uint64                          `json:"android_network_generation"`
	ContentSHA256            string                          `json:"content_sha256"`
	DefaultPlan              *RoutePlanSnapshotDefaultStatus `json:"default_plan"`
	DroppedPlanCount         uint32                          `json:"dropped_plan_count"`
	Generation               uint64                          `json:"generation"`
	GraphSHA256              string                          `json:"graph_sha256"`
	Installed                bool                            `json:"installed"`
	NetworkContextID         string                          `json:"network_context_id"`
	NetworkGeneration        uint64                          `json:"network_generation"`
	PlanCount                uint32                          `json:"plan_count"`
	PolicySHA256             string                          `json:"policy_sha256"`
	ProfileID                string                          `json:"profile_id"`
	ProfileContentSHA256     string                          `json:"profile_content_sha256"`
	SourcePlanCount          uint32                          `json:"source_plan_count"`
	ValidUntilUnixMS         int64                           `json:"valid_until_unix_ms"`
	ScopedReviewAtUnixMS     int64                           `json:"scoped_review_at_unix_ms,omitempty"`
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
	fixed                *nativeFixedRouteOperationCollection
	persistent           *nativePersistentTargetCollection
	temporary            *nativeTemporaryTargetCollection
	catalog              *installedRouteCatalogExecution
	ownerEpoch           string
	defaultEntry         routing.RoutePlanSnapshotEntry
	entriesByFingerprint map[string]routing.RoutePlanSnapshotEntry
	targetEntries        map[string]routing.RoutePlanSnapshotEntry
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
	return installRoutePlanSnapshotJSONForOwner(encoded, "")
}

// InstallRoutePlanSnapshotForOwnerJSON binds new selections to the exact Host
// producer owner. In-flight metadata/recorders retain their captured old owner.
func InstallRoutePlanSnapshotForOwnerJSON(encoded, ownerEpoch string) (string, error) {
	if !validRouteObservationOwnerEpoch(ownerEpoch) {
		return "", errors.New("route observation owner epoch is invalid")
	}
	return installRoutePlanSnapshotJSONForOwner(encoded, ownerEpoch)
}

var routeObservationOwnerEpochPattern = regexp.MustCompile(`^rm1:[0-9a-f]{32}:([1-9][0-9]{0,18})$`)

func validRouteObservationOwnerEpoch(value string) bool {
	parts := routeObservationOwnerEpochPattern.FindStringSubmatch(value)
	if parts == nil || strings.HasPrefix(value, "rm1:"+strings.Repeat("0", 32)+":") {
		return false
	}
	_, err := strconv.ParseUint(parts[1], 10, 63)
	return err == nil
}

func installRoutePlanSnapshotJSONForOwner(encoded, ownerEpoch string) (string, error) {
	operations.Lock()
	defer operations.Unlock()
	state.mu.RLock()
	active := state.initialized && state.configLoaded
	state.mu.RUnlock()
	if !active {
		return "", errors.New("mihomo configuration is not active")
	}
	receipt, err := installRoutePlanSnapshotForOwnerAt(encoded, ownerEpoch, time.Now().UnixMilli())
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
	if current.catalog != nil {
		catalog, err := tunnel.CurrentRouteAuthorityCatalog()
		owner := currentRouteAuthorityOwner.Load()
		if err != nil || catalog.Source() != current.catalog.source || owner == nil || owner.OwnerEpoch != current.ownerEpoch {
			return `{"installed":false}`, nil
		}
	}
	snapshot := current.snapshot
	validUntil, reviewAt := scopedEnhancementMaintenance(current, routing.RoutePlanSnapshotRefreshDeadline(snapshot))
	status := RoutePlanSnapshotStatus{
		AutomaticRoutingState:    string(routing.AutomaticRoutingMigrationRequired),
		OwnerEpoch:               current.ownerEpoch,
		AndroidNetworkGeneration: snapshot.AndroidNetworkGeneration,
		ContentSHA256:            snapshot.ContentSHA256,
		DefaultEntryAbsent:       snapshot.DefaultEntryAbsent,
		DroppedPlanCount:         snapshot.DroppedPlanCount,
		Generation:               snapshot.Generation,
		GraphSHA256:              snapshot.GraphSHA256,
		Installed:                true,
		NetworkContextID:         snapshot.NetworkContextID,
		NetworkGeneration:        snapshot.NetworkGeneration,
		PlanCount:                uint32(routing.RoutePlanSnapshotPlanCount(snapshot)),
		PolicySHA256:             snapshot.PolicySHA256,
		ProfileID:                snapshot.ProfileIdentity.ID,
		ProfileContentSHA256:     snapshot.ProfileIdentity.ContentSHA256,
		SourcePlanCount:          snapshot.SourcePlanCount,
		// This status field is a conservative maintenance deadline, not an
		// extension or rewrite of the canonical snapshot's execution validity.
		ValidUntilUnixMS: validUntil, ScopedReviewAtUnixMS: reviewAt,
	}
	if !snapshot.DefaultEntryAbsent {
		plan := routePlanSnapshotDefaultStatus(snapshot.DefaultEntry)
		status.DefaultPlan = &plan
	}
	if execution := snapshot.CatalogExecution; execution != nil {
		status.OverlayPlanCount = uint32(len(snapshot.Entries))
		status.EnforcementMode = string(execution.EnforcementMode)
		status.CatalogIdentitySHA256 = execution.CatalogIdentitySHA256
		status.TemplateCount = uint32(len(execution.Templates))
		status.TargetPlanCount = uint32(len(execution.TargetPlans))
		if execution.TemporaryTargetRoutes != nil {
			status.TemporaryPlanCount = uint32(len(execution.TemporaryTargetRoutes.Entries))
		}
		if execution.PersistentTargetRoutes != nil {
			status.PersistentPlanCount = uint32(len(execution.PersistentTargetRoutes.Entries))
		}
		if execution.FixedRouteOperations != nil {
			status.FixedOperationCount = uint32(len(execution.FixedRouteOperations.Entries))
		}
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
	return installRoutePlanSnapshotForOwnerAt(encoded, "", nowUnixMS)
}

func installRoutePlanSnapshotForOwnerAt(encoded, ownerEpoch string, nowUnixMS int64) (RoutePlanSnapshotInstallReceipt, error) {
	// Anchor elapsed validity before parsing or waiting for the install lock.
	// Preparation latency must not add time to an absolute record deadline.
	steadyStarted := time.Now()
	snapshot, err := routing.ParseCanonicalRoutePlanSnapshot([]byte(encoded))
	if err != nil {
		return RoutePlanSnapshotInstallReceipt{}, fmt.Errorf("parse RoutePlanSnapshot: %w", err)
	}
	routePlanSnapshotInstallMu.Lock()
	defer routePlanSnapshotInstallMu.Unlock()
	catalog, err := prepareInstalledRouteCatalogExecution(snapshot, ownerEpoch)
	if err != nil {
		return RoutePlanSnapshotInstallReceipt{}, err
	}
	if nowUnixMS <= 0 || routing.RoutePlanSnapshotRefreshDeadline(snapshot) <= nowUnixMS {
		return RoutePlanSnapshotInstallReceipt{}, ErrRoutePlanSnapshotStale
	}
	temporary, err := prepareInstalledTemporaryTargetCollection(snapshot, ownerEpoch, nowUnixMS, steadyStarted)
	if err != nil {
		return RoutePlanSnapshotInstallReceipt{}, err
	}
	persistent, err := prepareInstalledPersistentTargetCollection(snapshot, ownerEpoch, nowUnixMS, steadyStarted)
	if err != nil {
		return RoutePlanSnapshotInstallReceipt{}, err
	}
	fixed, err := prepareInstalledFixedRouteOperations(snapshot, ownerEpoch, nowUnixMS, steadyStarted)
	if err != nil {
		return RoutePlanSnapshotInstallReceipt{}, err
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
				if current.fixed != nil && !current.fixed.current(time.Now()) {
					return RoutePlanSnapshotInstallReceipt{}, ErrRoutePlanSnapshotStale
				}
				if current.persistent != nil && !current.persistent.liveAtInstall(time.Now()) {
					return RoutePlanSnapshotInstallReceipt{}, ErrRoutePlanSnapshotStale
				}
				if persistent != nil && !persistent.advanceClock(nowUnixMS) {
					return RoutePlanSnapshotInstallReceipt{}, ErrRoutePlanSnapshotStale
				}
				if current.temporary != nil && !current.temporary.liveAtInstall(time.Now()) {
					return RoutePlanSnapshotInstallReceipt{}, ErrRoutePlanSnapshotStale
				}
				if temporary != nil && !temporary.advanceClock(nowUnixMS) {
					return RoutePlanSnapshotInstallReceipt{}, ErrRoutePlanSnapshotStale
				}
				if current.ownerEpoch != ownerEpoch {
					replacement := *current
					replacement.ownerEpoch = ownerEpoch
					installedRoutePlanSnapshot.Store(&replacement)
				}
				receipt := routePlanSnapshotReceipt(snapshot, RoutePlanSnapshotIdempotent)
				receipt.OwnerEpoch = ownerEpoch
				return receipt, nil
			}
			// Time may expire evidence without changing Core's committed state.
			// Permit only an expired snapshot's renewal under the exact authority;
			// a still-live same-generation mutation remains a conflict.
			if routing.RoutePlanSnapshotRefreshDeadline(installed) > nowUnixMS || !sameRoutePlanSnapshotAuthority(snapshot, installed) {
				return RoutePlanSnapshotInstallReceipt{}, ErrRoutePlanSnapshotConflict
			}
		case snapshot.ProfileIdentity != installed.ProfileIdentity ||
			snapshot.GraphGeneration != installed.GraphGeneration ||
			snapshot.GraphSHA256 != installed.GraphSHA256:
			return RoutePlanSnapshotInstallReceipt{}, ErrRoutePlanSnapshotOwner
		}
	}
	entriesByFingerprint := make(map[string]routing.RoutePlanSnapshotEntry, len(snapshot.Entries))
	targetEntries := make(map[string]routing.RoutePlanSnapshotEntry)
	for _, entry := range snapshot.Entries {
		fingerprint := entry.Constraint.MatchedRuleFingerprint
		if entry.Target != nil {
			key, err := routing.RoutePlanTargetLookupKey(fingerprint, entry.Target.Identity)
			if err != nil {
				return RoutePlanSnapshotInstallReceipt{}, err
			}
			if _, duplicate := targetEntries[key]; duplicate {
				return RoutePlanSnapshotInstallReceipt{}, fmt.Errorf("duplicate target RoutePlanSnapshot entry")
			}
			targetEntries[key] = entry
			continue
		}
		if _, duplicate := entriesByFingerprint[fingerprint]; duplicate {
			return RoutePlanSnapshotInstallReceipt{}, fmt.Errorf("duplicate RoutePlanSnapshot fingerprint %q", fingerprint)
		}
		entriesByFingerprint[fingerprint] = entry
	}
	if persistent != nil && (!persistent.liveAtInstall(time.Now()) || !persistent.advanceClock(nowUnixMS) || persistent.projection != nil && !persistent.projection.native.Current()) {
		return RoutePlanSnapshotInstallReceipt{}, ErrRoutePlanSnapshotStale
	}
	if temporary != nil && (!temporary.liveAtInstall(time.Now()) || !temporary.advanceClock(nowUnixMS)) {
		return RoutePlanSnapshotInstallReceipt{}, ErrRoutePlanSnapshotStale
	}
	if catalog != nil {
		actual, err := tunnel.CurrentRouteAuthorityCatalog()
		if err != nil || actual.Source() != catalog.source || !actual.Current() {
			return RoutePlanSnapshotInstallReceipt{}, ErrRoutePlanSnapshotOwner
		}
	}
	installedRoutePlanSnapshot.Store(&installedRoutePlanSnapshotState{
		fixed:                fixed,
		persistent:           persistent,
		temporary:            temporary,
		catalog:              catalog,
		ownerEpoch:           ownerEpoch,
		defaultEntry:         snapshot.DefaultEntry,
		entriesByFingerprint: entriesByFingerprint,
		targetEntries:        targetEntries,
		snapshot:             snapshot,
	})
	if persistent != nil {
		retainedPersistentTargetFence = persistent
	}
	if temporary != nil {
		retainedTemporaryTargetFence = temporary
	}
	receipt := routePlanSnapshotReceipt(snapshot, RoutePlanSnapshotInstalled)
	receipt.OwnerEpoch = ownerEpoch
	return receipt, nil
}

func routePlanSnapshotValidUntil(snapshot routing.RoutePlanSnapshot) int64 {
	deadline := snapshot.DefaultEntry.Plan.ValidUntilUnixMS
	if snapshot.DefaultEntryAbsent && snapshot.CatalogExecution != nil {
		deadline = snapshot.CatalogExecution.ValidUntilUnixMS
	}
	if execution := snapshot.CatalogExecution; execution != nil && execution.FixedRouteOperations != nil {
		deadline = min(deadline, execution.FixedRouteOperations.ValidUntilUnixMS)
	}
	for _, entry := range snapshot.Entries {
		deadline = min(deadline, entry.Plan.ValidUntilUnixMS)
	}
	if execution := snapshot.CatalogExecution; execution != nil && execution.TemporaryTargetRoutes != nil {
		// The host uses this deadline to republish expired records. A refreshed
		// baseline must not postpone removal of an earlier temporary execution.
		for _, entry := range execution.TemporaryTargetRoutes.Entries {
			deadline = min(deadline, entry.ValidUntilUnixMS)
		}
	}
	if execution := snapshot.CatalogExecution; execution != nil && execution.PersistentTargetRoutes != nil {
		for _, entry := range execution.PersistentTargetRoutes.Entries {
			deadline = min(deadline, entry.ValidUntilUnixMS)
		}
	}
	return deadline
}

func sameRoutePlanSnapshotAuthority(left routing.RoutePlanSnapshot, right routing.RoutePlanSnapshot) bool {
	return left.ProfileIdentity == right.ProfileIdentity &&
		left.GraphGeneration == right.GraphGeneration && left.GraphSHA256 == right.GraphSHA256 &&
		left.PolicySHA256 == right.PolicySHA256 && left.NetworkContextID == right.NetworkContextID &&
		left.AndroidNetworkGeneration == right.AndroidNetworkGeneration &&
		left.NetworkGeneration == right.NetworkGeneration && left.DNSEpoch == right.DNSEpoch &&
		left.Generation == right.Generation && sameRoutePlanLearningScope(left.LearningScope, right.LearningScope)
}

func sameRoutePlanLearningScope(left, right *routing.RoutePlanLearningScope) bool {
	if left == nil || right == nil {
		return left == nil && right == nil
	}
	return *left == *right
}

func selectInstalledRoutePlan(resolution tunnel.RouteResolution) tunnel.RouteResolutionSelection {
	return SelectScopedEnhancementRoutePlan(resolution)
}

func selectInstalledRoutePlanBaseline(resolution tunnel.RouteResolution) tunnel.RouteResolutionSelection {
	installed := installedRoutePlanSnapshot.Load()
	if installed == nil {
		return tunnel.RouteResolutionSelection{DiagnosticReason: "snapshot_missing"}
	}
	if installed.catalog != nil {
		return selectInstalledCatalogRoutePlan(installed, resolution, time.Now().UnixMilli())
	}
	return selectInstalledLegacyRoutePlan(installed, resolution)
}

func selectInstalledLegacyRoutePlan(installed *installedRoutePlanSnapshotState, resolution tunnel.RouteResolution) tunnel.RouteResolutionSelection {
	diagnosticReason := "rule_entry"
	entry, found := installed.entriesByFingerprint[resolution.RuleFingerprint]
	if !found {
		switch resolution.Kind {
		case tunnel.RouteResolutionProfileFallback, tunnel.RouteResolutionUnmatched:
			if !installed.snapshot.DefaultEntryAbsent {
				entry = installed.defaultEntry
				found = true
				diagnosticReason = "cold_fallback"
			}
		}
	}
	if !found {
		return tunnel.RouteResolutionSelection{DiagnosticReason: "no_authorized_entry"}
	}
	if entry.Plan.ValidUntilUnixMS <= time.Now().UnixMilli() {
		return tunnel.RouteResolutionSelection{DiagnosticReason: "snapshot_expired"}
	}
	if !sameRoutePlanAdapter(routePlanPathTag(entry.Constraint.OriginalPath), resolution.OriginalAdapter) {
		return tunnel.RouteResolutionSelection{DiagnosticReason: "original_adapter_mismatch"}
	}
	if entry.Constraint.Class != routing.RuleConstraintFixed {
		// A legacy selected candidate list or MATCH fallback is not a scoped
		// grant. Fixed user overlays already execute through the native YAML;
		// their immutable observation entry is left intact below.
		return tunnel.RouteResolutionSelection{DiagnosticReason: "scope_grant_required"}
	}
	if entry.Constraint.Class == routing.RuleConstraintFallback || entry.Constraint.Class == routing.RuleConstraintAdaptive {
		if target, err := routeResolutionTarget(resolution, time.Now().UnixMilli()); err == nil {
			key, keyErr := routing.RoutePlanTargetLookupKey(resolution.RuleFingerprint, target.Identity)
			if selected, exists := installed.targetEntries[key]; keyErr == nil && exists &&
				selected.Plan.ValidUntilUnixMS > time.Now().UnixMilli() &&
				sameRoutePlanAdapter(routePlanPathTag(selected.Constraint.OriginalPath), resolution.OriginalAdapter) {
				entry = selected
				diagnosticReason = "target_entry"
			}
		}
	}
	recommended := routePlanPathTag(entry.Plan.Primary)
	if recommended == "" {
		return tunnel.RouteResolutionSelection{DiagnosticReason: "recommended_adapter_empty"}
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
	selection := tunnel.RouteResolutionSelection{
		ValidUntilUnixMS:   entry.Plan.ValidUntilUnixMS,
		DiagnosticReason:   diagnosticReason,
		OwnerEpoch:         installed.ownerEpoch,
		Adapter:            recommended,
		Enforce:            enforce,
		FallbackAdapters:   fallbacks,
		HedgeDelayMS:       hedgeDelayMS,
		PlanIdentitySHA256: entry.PlanIdentitySHA256,
		SecondaryAdapter:   secondary,
		SnapshotGeneration: installed.snapshot.Generation,
	}
	if learning := installed.snapshot.LearningScope; learning != nil {
		selection.TargetScopeIdentity = learning.IdentitySHA256
		selection.TargetScopeEpoch = learning.Epoch
		if entry.Target != nil {
			selection.TargetEpoch = entry.Target.Epoch
		}
	}
	return selection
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
	clearInstalledScopedEnhancements()
	clearInstalledTemporaryTargetScopedHolder()
	clearInstalledPersistentTargetScopedHolder()
}

func routePlanSnapshotReceipt(
	snapshot routing.RoutePlanSnapshot,
	disposition RoutePlanSnapshotDisposition,
) RoutePlanSnapshotInstallReceipt {
	return RoutePlanSnapshotInstallReceipt{
		ContentSHA256: snapshot.ContentSHA256,
		Disposition:   disposition,
		Generation:    snapshot.Generation,
		PlanCount:     uint32(routing.RoutePlanSnapshotPlanCount(snapshot)),
	}
}
