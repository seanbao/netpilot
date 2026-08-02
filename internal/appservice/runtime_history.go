package appservice

import (
	"fmt"
	"strings"
	"time"

	"github.com/seanbao/netpilot/internal/model"
)

func appendRuntimeChangeLocked(store *stateStore, profileID string, change model.RuntimeChange) {
	appendRuntimeChangeLockedAt(store, profileID, change, time.Now().Unix())
}

func appendRuntimeChangeLockedAt(
	store *stateStore,
	profileID string,
	change model.RuntimeChange,
	nowUnixSeconds int64,
) {
	profileID = strings.TrimSpace(profileID)
	if profileID == "" {
		return
	}
	change.ProfileID = profileID
	change.Kind = strings.ToLower(strings.TrimSpace(change.Kind))
	change.Action = strings.ToLower(strings.TrimSpace(change.Action))
	change.TargetID = strings.TrimSpace(change.TargetID)
	change.MatchKind = strings.ToUpper(strings.TrimSpace(change.MatchKind))
	change.MatchValue = strings.TrimSpace(change.MatchValue)
	change.SelectedPath = strings.TrimSpace(change.SelectedPath)
	change.Summary = strings.TrimSpace(change.Summary)
	change.RollbackAction = strings.TrimSpace(change.RollbackAction)
	if change.CreatedAt == 0 {
		change.CreatedAt = nowUnixSeconds
	}
	sequence := store.state.RuntimeChangeSequence[profileID]
	if sequence == ^uint64(0) {
		return
	}
	sequence++
	store.state.RuntimeChangeSequence[profileID] = sequence
	if change.ID == "" || runtimeChangeIDExists(
		store.state.RuntimeChanges[profileID],
		change.ID,
	) {
		change.ID = fmt.Sprintf(
			"change_v2_%016x_%s",
			sequence,
			shortHash([]byte(strings.Join([]string{
				"runtime-change-v2",
				profileID,
				fmt.Sprint(sequence),
				change.Kind,
				change.Action,
				change.TargetID,
				change.MatchKind,
				change.MatchValue,
				fmt.Sprint(change.CreatedAt),
			}, "|"))),
		)
	}
	change = cloneRuntimeChanges([]model.RuntimeChange{change})[0]
	changes := append(store.state.RuntimeChanges[profileID], change)
	if len(changes) > maxRuntimeChanges {
		changes = changes[len(changes)-maxRuntimeChanges:]
		store.state.RuntimeChangeRetentionSaturated[profileID] = true
	}
	store.state.RuntimeChanges[profileID] = changes
}

func runtimeChangeIDExists(changes []model.RuntimeChange, id string) bool {
	for _, change := range changes {
		if change.ID == id {
			return true
		}
	}
	return false
}

func runtimePolicySummary(policy model.RuntimePolicy) string {
	return fmt.Sprintf("enabled=%t strategy=%s candidates=%d log_level=%s ttl=%ds",
		policy.Enabled,
		firstNonEmpty(policy.Strategy, defaultStrategy),
		len(policy.CandidatePaths),
		firstNonEmpty(policy.LogLevel, defaultRuntimeLogLevel),
		policy.CacheTTLSeconds,
	)
}

func ruleOverlaySummary(rule model.RuleOverlay) string {
	pathMode := "candidate_paths"
	pathCount := len(rule.CandidatePaths)
	if rule.FixedPath != nil {
		pathMode = "fixed_path"
		pathCount = 1
	}
	return fmt.Sprintf("enabled=%t match=%s paths=%d mode=%s strategy=%s",
		rule.Enabled,
		strings.TrimSpace(strings.ToUpper(rule.Kind)+" "+rule.Value),
		pathCount,
		pathMode,
		firstNonEmpty(rule.Strategy, defaultStrategy),
	)
}

func runtimeChangePathLabel(path model.PathRef) string {
	if strings.EqualFold(path.Type, "direct") {
		return "DIRECT"
	}
	return strings.TrimSpace(path.Name)
}

func decisionCacheTargetID(cache *model.DecisionCache) string {
	if cache == nil {
		return ""
	}
	return cache.ID
}

func decisionCacheSelectedPath(cache *model.DecisionCache) string {
	if cache == nil {
		return ""
	}
	return runtimeChangePathLabel(cache.SelectedPath)
}
