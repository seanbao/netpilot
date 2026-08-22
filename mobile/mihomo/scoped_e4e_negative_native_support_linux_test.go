//go:build linux && netpilot_transfer_lab

package mihomo

import (
	"fmt"
	"path/filepath"
	"reflect"
	"sort"
	"sync/atomic"
	"testing"
	"time"

	"github.com/seanbao/netpilot/internal/appservice"
	pb "github.com/seanbao/netpilot/internal/contract/gen/netpilot/v1"
	"github.com/seanbao/netpilot/internal/routing"
)

// Detached results of actual scoped learner reads. A nil Trial/Comparison is
// retained as nil; no private capability is encoded or synthesized from a plan.
type scopedE4ENegativeDecision struct {
	Label                     string
	ObservedUnixMS            int64
	Trial                     *appservice.RuntimeEnhancementTransferTrialMetadata
	Comparison                *routing.TargetTransferComparison
	ComparisonIdentitySHA256  string
	InitialAccountAbsenceFile string `json:",omitempty"`
}

type scopedE4EInitialRegistrySnapshot struct {
	RegistryIdentity               string
	Clock                          int64
	LegacyEntryIDs, ScopedEntryIDs []string
	TrialIdentitySHA256            string
	OriginalAccountFound           bool
}

func (d *scopedE4EDriver) initialRegistrySnapshot(t *testing.T) scopedE4EInitialRegistrySnapshot {
	t.Helper()
	owner := currentRouteAuthorityOwner.Load()
	if owner == nil || owner.transferTrials == nil {
		t.Fatal("original native owner/registry unavailable before trial")
	}
	r := owner.transferTrials
	r.mu.Lock()
	defer r.mu.Unlock()
	s := scopedE4EInitialRegistrySnapshot{RegistryIdentity: fmt.Sprintf("%p", r), Clock: r.clock,
		TrialIdentitySHA256: d.scope.originalTrial.IdentitySHA256, LegacyEntryIDs: []string{}, ScopedEntryIDs: []string{}}
	for identity := range r.entries {
		s.LegacyEntryIDs = append(s.LegacyEntryIDs, identity)
	}
	for identity := range r.scopedEntries {
		s.ScopedEntryIDs = append(s.ScopedEntryIDs, identity)
	}
	s.OriginalAccountFound = r.scopedEntries[s.TrialIdentitySHA256] != nil
	sort.Strings(s.LegacyEntryIDs)
	sort.Strings(s.ScopedEntryIDs)
	return s
}

// Before the first real native preparation no quota account exists. A pure
// public status read must keep Trial=nil, not manufacture used=0/remaining=3.
// This exact initial-phase exception does not apply after any trial resource.
func (d *scopedE4EDriver) initialNegativePage(t *testing.T, label string) *pb.ReadRuntimeEnhancementTargetCacheResponse {
	t.Helper()
	l := d.scope
	l.ensureSource(t)
	for _, resource := range d.proof.Resources {
		if resource.ActualSelection != nil && (resource.ActualSelection.ActualAttemptLane == "trial_candidate" || resource.ActualSelection.TrialIdentitySHA256 != "") {
			t.Fatal("initial account absence was requested after a real trial", label)
		}
	}
	before := d.initialRegistrySnapshot(t)
	if before.OriginalAccountFound {
		t.Fatal("initial public read already has a native trial account", before)
	}
	configBefore := enhancementGrantNativeConfig(t, l.f.service, l.f.profile.ID)
	grantsBefore, err := l.f.service.ReadEnhancementGrants(t.Context(), l.f.profile.ID)
	if err != nil {
		t.Fatal(err)
	}
	var next atomic.Uint32
	var diagnostics [32]atomic.Pointer[RuntimeEnhancementTransferCurrentDiagnostic]
	restore := SetRuntimeEnhancementTransferCurrentDiagnosticObserver(func(value RuntimeEnhancementTransferCurrentDiagnostic) {
		index := next.Add(1) - 1
		if index < uint32(len(diagnostics)) {
			copy := value
			diagnostics[index].Store(&copy)
		}
	})
	defer restore()
	page := d.readTargetPage(t, label, false)
	restore()
	after := d.initialRegistrySnapshot(t)
	configAfter := enhancementGrantNativeConfig(t, l.f.service, l.f.profile.ID)
	grantsAfter, err := l.f.service.ReadEnhancementGrants(t.Context(), l.f.profile.ID)
	if err != nil || !reflect.DeepEqual(before, after) || !reflect.DeepEqual(configBefore, configAfter) || !reflect.DeepEqual(grantsBefore, grantsAfter) {
		t.Fatal("initial public budget read mutated clock/entries/configuration/grant", label, err)
	}
	actualDiagnostics := []RuntimeEnhancementTransferCurrentDiagnostic{}
	absenceObserved := false
	for index := range diagnostics {
		if value := diagnostics[index].Load(); value != nil {
			actualDiagnostics = append(actualDiagnostics, *value)
			if value.TrialIdentitySHA256 == before.TrialIdentitySHA256 && value.Stage == "account_missing_or_mismatch" && value.SourceKnown && value.SourceCurrent && value.AccountChecked && !value.AccountFound && value.BudgetLockAcquired {
				absenceObserved = true
			}
		}
	}
	if next.Load() > uint32(len(diagnostics)) {
		t.Fatal("initial readonly diagnostic export exceeded bound")
	}
	file := label + ".account-absence.json"
	e4eWriteJSON(t, filepath.Join(d.output, file), map[string]any{"phase": label, "before_registry": before, "after_registry": after,
		"before_runtime_config": configBefore, "after_runtime_config": configAfter, "before_grants": grantsBefore, "after_grants": grantsAfter,
		"actual_read_diagnostics": actualDiagnostics, "scope": "initial readonly original-account absence only; no known used/active/remaining quota, no prepare/reserve/creation"})
	for i := range d.proof.NegativeDecisions {
		if d.proof.NegativeDecisions[i].Label == label {
			d.proof.NegativeDecisions[i].InitialAccountAbsenceFile = file
		}
	}
	transfer := page.Entries[0].Transfer
	if l.trial == nil {
		if transfer != nil && (transfer.Trial != nil || transfer.Current != nil && transfer.Current.Trial != nil) {
			t.Fatal("unissued application trial acquired quota", label)
		}
		return page
	}
	if !absenceObserved || transfer == nil || transfer.Current == nil || transfer.Current.SourceCurrent == nil || !*transfer.Current.SourceCurrent || transfer.Current.Trial != nil {
		t.Fatal("initial original account absence is unknown or status minted quota", label, actualDiagnostics, transfer)
	}
	return page
}

func (d *scopedE4EDriver) negativeDecision(t *testing.T, label string) appservice.RuntimeEnhancementTargetHealth {
	t.Helper()
	l := d.scope
	h := l.health(t)
	observation := scopedE4ENegativeDecision{Label: label, ObservedUnixMS: time.Now().UnixMilli(), ComparisonIdentitySHA256: h.ComparisonIdentitySHA256}
	if h.Trial != nil {
		metadata := h.Trial.Metadata()
		observation.Trial = &metadata
		if l.trial == nil {
			l.trial, l.originalTrial = h.Trial, metadata
		}
		if metadata != l.originalTrial || metadata.MaxNewConnections != 3 || metadata.MaxConcurrentConnections != 1 || metadata.DialTimeoutMS != 1000 {
			t.Fatal("negative condition replaced/refilled original finite trial", label, metadata)
		}
	}
	if h.TransferComparison != nil {
		comparison := *h.TransferComparison
		observation.Comparison = &comparison
	}
	d.proof.NegativeDecisions = append(d.proof.NegativeDecisions, observation)
	// A complete equal-speed cohort may legitimately be comparison_ready.
	// Preserve that actual comparison; only actual preferred-path adoption is
	// prohibited by the negative contract and checked on native selections.
	return h
}

func (d *scopedE4EDriver) negativePage(t *testing.T, label string, used uint32) *pb.ReadRuntimeEnhancementTargetCacheResponse {
	t.Helper()
	var page *pb.ReadRuntimeEnhancementTargetCacheResponse
	if label == "negative-baselines" && used == 0 {
		page = d.initialNegativePage(t, label)
	} else {
		page = d.readTargetPage(t, label, false)
	}
	transfer := page.Entries[0].Transfer
	if transfer == nil {
		if d.scope.trial != nil {
			t.Fatal("actual issued trial vanished from public negative page", label)
		}
		return page
	}
	if d.scope.trial == nil {
		if transfer.Trial != nil {
			t.Fatal("public negative page fabricated an unissued trial", label, transfer)
		}
		return page
	}
	original := d.scope.originalTrial
	if transfer.Trial == nil || transfer.Trial.IdentitySha256 != original.IdentitySHA256 ||
		transfer.Trial.IssuedAtUnixMs != original.IssuedAtUnixMS || transfer.Trial.ValidUntilUnixMs != original.ValidUntilUnixMS ||
		transfer.Trial.MaxNewConnections != 3 || transfer.Trial.MaxConcurrentConnections != 1 || transfer.Trial.DialTimeoutMs != 1000 {
		t.Fatal("public negative page changed original trial identity/lifetime/budget", label, transfer)
	}
	if label == "negative-baselines" && used == 0 {
		return page
	}
	if transfer.Current == nil || transfer.Current.Trial == nil {
		t.Fatal("negative finite trial budget is unknown, not proven exhausted", label)
	}
	budget := transfer.Current.Trial
	if budget.IdentitySha256 != original.IdentitySHA256 || budget.UsedConnections == nil || budget.ActiveConnections == nil || budget.RemainingConnections == nil ||
		*budget.UsedConnections != used || *budget.ActiveConnections != 0 || *budget.RemainingConnections != 3-used {
		t.Fatal("actual negative trial quota was refilled, omitted or consumed by another resource", label, budget)
	}
	return page
}

func (d *scopedE4EDriver) completeNegative(t *testing.T, result *e4eArmResult, finishHeld func()) {
	t.Helper()
	l := d.scope
	condition, ok := e4eNegativeConditions[result.NegativeScenario]
	if !ok || result.Direction != "proxy_to_direct" || result.NegativeCondition == nil || *result.NegativeCondition != condition {
		t.Fatal("actual scoped negative arm has no exact original condition")
	}
	d.negativeDecision(t, "negative-baselines")
	d.negativePage(t, "negative-baselines", 0)
	for i := 0; i < 3; i++ {
		h := d.negativeDecision(t, fmt.Sprintf("negative-before-comparison-%d", i))
		path, lane := l.original, "ordinary"
		if h.Trial != nil {
			path, lane = "DIRECT", "trial_candidate"
		}
		identity := fmt.Sprintf("learning-comparison-%d", i)
		r := d.download(t, "download.example", identity, path, lane)
		result.Learning = append(result.Learning, r)
		selection := d.proof.Resources[len(d.proof.Resources)-1].ActualSelection
		if selection == nil || selection.RankBasis == string(routing.RoutePlanReasonTargetTransfer) {
			t.Fatal("actual negative resource adopted an unproved comparison", identity, selection)
		}
		if lane == "trial_candidate" {
			if selection.TrialIdentitySHA256 != l.originalTrial.IdentitySHA256 {
				t.Fatal("negative actual trial has another identity", identity, selection)
			}
			result.TrialIDs = append(result.TrialIDs, selection.TrialIdentitySHA256)
		}
		d.negativeDecision(t, fmt.Sprintf("negative-comparison-%d", i))
		d.negativePage(t, fmt.Sprintf("negative-comparison-%d", i), uint32(len(result.TrialIDs)))
	}
	if len(result.TrialIDs) > 3 || condition.RequireThreeTrials && len(result.TrialIDs) != 3 {
		t.Fatal("original negative trial count was changed", result.NegativeScenario, len(result.TrialIDs))
	}
	result.Warm = d.download(t, "download.example", "warm", l.original, "ordinary")
	selection := d.proof.Resources[len(d.proof.Resources)-1].ActualSelection
	if selection == nil || selection.RankBasis == string(routing.RoutePlanReasonTargetTransfer) || selection.TrialIdentitySHA256 != "" {
		t.Fatal("negative warm resource claimed speed or consumed new trial credit", selection)
	}
	d.negativeDecision(t, "negative-warm")
	d.negativePage(t, "negative-warm", uint32(len(result.TrialIDs)))
	result.Others = append(result.Others, d.download(t, "proxy-only.example", "other-warm", "AUTO", "ungranted"))
	finishHeld()
	result.HeldPreserved = true
	d.negativeDecision(t, "after-held")
	d.negativePage(t, "after-held", uint32(len(result.TrialIDs)))
	l.checkPermission(t)
	e4eCheckReceipts(t, d.lab, 10)
	e4eCheckSocketReceipts(t, d.lab, 10)
	if result.ResourceCount != 10 || len(d.lab.clients) != 10 || len(result.Learning) != 5 || len(d.proof.Resources) != 10 || len(d.lab.accepted) != 0 {
		t.Fatal("scoped negative complete-resource denominator changed or used legacy events")
	}
	for _, resource := range d.proof.Resources {
		large := resource.Host == "download.example" && resource.ID != "held-original"
		if large && condition.ClientChunkDelayUS != 0 {
			if resource.ReadPauseCount != 65 || resource.ReadPauseNS < 65*condition.ClientChunkDelayUS*1000 || resource.ReadPauseNS >= resource.FinishedUnixNS-resource.StartedUnixNS {
				t.Fatal("negative application pacing did not occur during actual body consumption", resource.ID, resource.ReadPauseCount, resource.ReadPauseNS)
			}
		} else if resource.ReadPauseCount != 0 || resource.ReadPauseNS != 0 {
			t.Fatal("negative pacing affected a held/proxy-only resource or another condition", resource.ID)
		}
	}
	result.PolicyUnchanged, result.Passed = true, true
}
