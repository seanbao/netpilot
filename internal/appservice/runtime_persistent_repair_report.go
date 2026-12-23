package appservice

import (
	"context"
	"encoding/json"
	"reflect"
	"sort"

	"github.com/seanbao/netpilot/internal/routing"
	"github.com/seanbao/netpilot/internal/rulerepair"
)

const runtimePersistentRepairReportWindowMS int64 = 300_000
const runtimePersistentRepairRecentLimit = 64

// Historical admitted dial facts, not fresh permission or application success.
// The compact execution retains the original scope and lease for restart audit;
// current source predicates are checked against private issuance before append.
type RuntimePersistentRepairUse struct {
	Event     RuntimeTargetEvent                     `json:"event"`
	Execution routing.PersistentTargetRouteExecution `json:"execution"`
}

func hasRuntimePersistentRepairFields(e RuntimeTargetEvent) bool {
	return e.RouteSelectionKind == "persistent" || e.PersistentRecordID != "" || e.PersistentRecordRevision != 0 || e.PersistentExecutionIdentitySHA256 != "" || e.PersistentRoutesEpoch != 0
}

func runtimePersistentRepairUseMatchesRecord(use RuntimePersistentRepairUse, r rulerepair.PersistentRepairRecord) bool {
	e, x := use.Event, use.Execution
	if validateRuntimeTargetRawEvent(e) != nil || routing.ValidatePersistentTargetRouteExecution(x) != nil || e.RouteSelectionKind != "persistent" ||
		e.TemporaryRecordID != "" || e.TemporaryRecordRevision != 0 || e.TemporaryExecutionIdentitySHA256 != "" || e.TemporaryRoutesEpoch != 0 ||
		e.PersistentRecordID != r.ID || e.PersistentRecordRevision != r.Revision || e.PersistentRoutesEpoch < r.Revision || e.PersistentExecutionIdentitySHA256 != x.IdentitySHA256 || e.PlanIdentity != x.IdentitySHA256 || e.PlanGeneration == 0 ||
		x.RecordID != r.ID || x.RecordRevision != r.Revision || x.RecordIdentitySHA256 != r.IdentitySHA256 || x.SavedAtUnixMS != r.SavedAtUnixMS || x.SourceBindingSHA256 != r.Reviewed.SourceBindingSHA256 ||
		x.VerifiedTarget != r.Reviewed.Target.Identity || x.VerifiedAddress != r.Reviewed.Target.Address || !reflect.DeepEqual(x.Scope, r.Reviewed.Scope) || runtimeTargetPathName(x.SelectedPath) != r.Reviewed.Path ||
		e.IdentityOmitted || e.TemplateIdentitySHA256 != "" || e.TargetScopeIdentity != "" || e.TargetScopeEpoch != 0 || e.TargetEpoch != 0 || e.Stage != "settled" || e.EndedUnixNS <= 0 ||
		e.StartedUnixNS/1_000_000 < x.IssuedAtUnixMS || e.StartedUnixNS/1_000_000 >= x.ValidUntilUnixMS || runtimeCatalogControlOutcome(e) {
		return false
	}
	a, b := x.Authority, x.Authority.Rule
	if a.Source.Profile.ID != r.Reviewed.ProfileID || a.Source.ConfigurationRevision != r.Reviewed.ConfigurationRevision || int(b.RuleIndex) != r.Reviewed.OriginalRuleIndex || b.RuleFingerprint != r.Reviewed.OriginalRuleFingerprint ||
		e.OwnerEpoch != a.Source.OwnerEpoch || e.CatalogIdentitySHA256 != a.CatalogIdentitySHA256 || e.NativeEpoch != a.Source.NativeEpoch || e.RuleRevision != a.Source.RuleRevision || e.ProxyRevision != a.Source.ProxyRevision ||
		e.RuleSpace != b.RuleSpace || e.RuleIndex != b.RuleIndex || !e.RuleIndexKnown || e.RuleFingerprint != b.RuleFingerprint || e.ResolutionKind != string(b.ResolutionKind) || e.ResolutionMode != "rule" ||
		e.OriginalAdapter != runtimeTargetPathName(b.OriginalPath) || e.CandidateAdapter != runtimeTargetPathName(x.SelectedPath) {
		return false
	}
	switch e.DialOutcome {
	case "returned_connection":
		if e.Transport != "tcp" {
			return false
		}
	case "returned_packet_connection":
		if e.Transport != "udp" {
			return false
		}
	case "failed", "cancelled", "deadline":
	default:
		return false
	}
	target, err := runtimeTargetDescriptor(e)
	if err != nil || target.Identity.Kind != routing.TargetDomain || target.Identity.Port != x.VerifiedTarget.Port || target.Identity.Protocol != x.VerifiedTarget.Protocol {
		return false
	}
	_, public := routing.PublicTargetAddress(e.DestinationIP)
	return public
}

func runtimePersistentRepairIssuedMatch(ticket runtimePersistentRepairIssued, e RuntimeTargetEvent) (routing.PersistentTargetRouteExecution, bool) {
	var zero routing.PersistentTargetRouteExecution
	if ticket.Inspection == nil || ticket.Prepared[e.PersistentRecordID] == nil || ticket.Generation != e.PlanGeneration || ticket.Collection.Epoch != e.PersistentRoutesEpoch {
		return zero, false
	}
	// Select newest matching review, with the same original anchor and full
	// provider conjunction. A mere scope hash cannot admit a different target.
	for _, x := range ticket.Collection.Entries {
		p := ticket.Prepared[x.RecordID]
		if p == nil {
			continue
		}
		input := runtimeTemporaryTargetEventInput(e, x.Authority)
		match, err := p.Match(rulerepair.PersistentRepairMatchInput{RuleIndex: int(e.RuleIndex), RuleFingerprint: e.RuleFingerprint, OriginalPath: e.OriginalAdapter, Target: input.Target,
			Authority: rulerepair.RepairAuthority{Context: rulerepair.Context{SnapshotIdentity: ticket.Inspection.Identity(), OwnerEpoch: x.Authority.Source.OwnerEpoch, NetworkContextID: x.Authority.Network.OpaqueID, DNSContextID: routing.RoutePlanDNSContextID(x.Authority.Network.OpaqueID, x.Authority.Network.DNSEpoch)}, CanOverrideConcreteRule: true, AllowedPaths: []string{runtimeTargetPathName(x.SelectedPath)}}})
		if err == nil && match == rulerepair.Matches {
			if _, selected := ticket.Temporary.Select(input); selected {
				return zero, false
			}
			return x, x.RecordID == e.PersistentRecordID && x.RecordRevision == e.PersistentRecordRevision && x.IdentitySHA256 == e.PersistentExecutionIdentitySHA256
		}
	}
	return zero, false
}

func reportRuntimePersistentRepairEventsLocked(ctx context.Context, store *stateStore, req RuntimeTargetReportRequest) (RuntimeTargetReportResult, error) {
	if err := runtimePersistentRepairClockLocked(store, req.NowUnixMS); err != nil {
		return RuntimeTargetReportResult{}, err
	}
	config, err := runtimeBindingConfigLocked(store, req.ProfileID, req.NowUnixMS)
	if err != nil {
		return RuntimeTargetReportResult{}, err
	}
	result := RuntimeTargetReportResult{SourceStateVersion: config.StateVersion, ConfigurationRevision: config.ConfigurationRevision, Receipts: []RuntimeTargetEventReceipt{}}
	value := cloneRuntimePersistentRepairs(store.state.RuntimePersistentRepairs)
	changed := false
	for _, e := range req.Events {
		receipt := RuntimeTargetEventReceipt{AttemptID: e.AttemptID, Stage: e.Stage, ProducerTargetEpoch: e.TargetEpoch, Disposition: "rejected", ReasonCode: "persistent_unrecognized_execution"}
		process := func() {
			if validateRuntimeTargetRawEvent(e) != nil || e.RouteSelectionKind != "persistent" || e.IdentityOmitted || e.TemplateIdentitySHA256 != "" || e.TargetScopeIdentity != "" || e.TargetScopeEpoch != 0 || e.TargetEpoch != 0 || e.TemporaryRecordID != "" || e.TemporaryRecordRevision != 0 || e.TemporaryExecutionIdentitySHA256 != "" || e.TemporaryRoutesEpoch != 0 {
				receipt.ReasonCode = "persistent_invalid_event"
				return
			}
			if e.OwnerEpoch == "" || e.OwnerEpoch != req.ExpectedOwnerEpoch {
				receipt.ReasonCode = "source_owner_mismatch"
				return
			}
			if e.ObservedUnixNS/1_000_000 > req.NowUnixMS || e.ObservedUnixNS/1_000_000 <= req.NowUnixMS-runtimePersistentRepairReportWindowMS {
				receipt.ReasonCode = "event_clock_or_expiry"
				return
			}
			if e.Stage != "settled" {
				receipt.Disposition, receipt.ReasonCode = "ignored", "persistent_not_settled"
				return
			}
			if value == nil {
				return
			}
			index := -1
			for i, stored := range value.Records {
				if stored.Record.ID == e.PersistentRecordID {
					index = i
					break
				}
			}
			if index < 0 {
				return
			}
			var use RuntimePersistentRepairUse
			admitted := false
			for _, ticket := range store.runtimePersistentRepairIssued {
				x, ok := runtimePersistentRepairIssuedMatch(ticket, e)
				if !ok {
					continue
				}
				use = RuntimePersistentRepairUse{Event: e, Execution: x}
				if !runtimePersistentRepairUseMatchesRecord(use, value.Records[index].Record) {
					return
				}
				a := x.Authority
				accepted, err := runtimeCatalogCurrentLocked(ctx, store, config, a.CatalogIdentitySHA256)
				if err != nil || accepted.Catalog.Source != a.Source || req.ArtifactSHA256 != a.Source.ArtifactSHA256 {
					receipt.ReasonCode = "persistent_source_changed"
					return
				}
				network, err := runtimeRankNetworkContext(config, a.PolicySHA256, req.NetworkContext)
				if err != nil || network != a.Network {
					receipt.ReasonCode = "persistent_network_changed"
					return
				}
				admitted = true
				break
			}
			if !admitted {
				return
			}
			target, err := runtimeTargetDescriptor(e)
			if err != nil {
				return
			}
			receipt.Target = &target.Identity
			for _, stored := range value.Records {
				for _, prior := range stored.RecentUses {
					if prior.Event.AttemptID == e.AttemptID {
						if reflect.DeepEqual(prior, use) {
							receipt.Disposition, receipt.ReasonCode = "duplicate", "persistent_already_recorded"
						} else {
							receipt.ReasonCode = "conflicting_duplicate"
						}
						return
					}
				}
			}
			raw, _ := json.Marshal(use)
			var owned RuntimePersistentRepairUse
			_ = json.Unmarshal(raw, &owned)
			value.Records[index].RecentUses = append(value.Records[index].RecentUses, owned)
			pruneRuntimePersistentRepairUses(value)
			retained := false
			for _, u := range value.Records[index].RecentUses {
				if u.Event.AttemptID == e.AttemptID {
					retained = true
					break
				}
			}
			if !retained {
				receipt.Disposition, receipt.ReasonCode = "ignored", "persistent_history_window_full"
				return
			}
			changed = true
			receipt.Disposition, receipt.ReasonCode = "accepted", "persistent_dial_fact_only"
		}
		process()
		switch receipt.Disposition {
		case "accepted":
			result.AcceptedCount++
		case "duplicate":
			result.DuplicateCount++
		case "ignored":
			result.IgnoredCount++
		default:
			result.RejectedCount++
		}
		result.Receipts = append(result.Receipts, receipt)
	}
	if changed {
		value.ClockUnixMS = max(value.ClockUnixMS, req.NowUnixMS)
		if err := store.mutateAndSaveLocked(func() { store.state.RuntimePersistentRepairs = value }); err != nil {
			return RuntimeTargetReportResult{}, err
		}
		result.SourceStateVersion = store.versionLocked()
	}
	return result, nil
}

func pruneRuntimePersistentRepairUses(value *runtimePersistentRepairState) {
	count := 0
	for i := range value.Records {
		uses := value.Records[i].RecentUses
		sort.Slice(uses, func(i, j int) bool {
			if uses[i].Event.ObservedUnixNS != uses[j].Event.ObservedUnixNS {
				return uses[i].Event.ObservedUnixNS > uses[j].Event.ObservedUnixNS
			}
			return uses[i].Event.AttemptID > uses[j].Event.AttemptID
		})
		if len(uses) > 8 {
			uses = uses[:8]
		}
		value.Records[i].RecentUses = uses
		count += len(uses)
		scoped := value.Records[i].ScopedRecentUses
		sort.Slice(scoped, func(i, j int) bool {
			if scoped[i].EndedAtUnixMS != scoped[j].EndedAtUnixMS {
				return scoped[i].EndedAtUnixMS > scoped[j].EndedAtUnixMS
			}
			return scoped[i].AttemptReference > scoped[j].AttemptReference
		})
		if len(scoped) > 8 {
			scoped = scoped[:8]
		}
		value.Records[i].ScopedRecentUses = scoped
		count += len(scoped)
	}
	for {
		encoded, _ := json.Marshal(value)
		if count <= runtimePersistentRepairRecentLimit && len(encoded) <= runtimePersistentRepairMaxBytes {
			return
		}
		ri, ui, at := -1, -1, int64(0)
		isScoped := false
		for i, r := range value.Records {
			for j, u := range r.RecentUses {
				if stamp := u.Event.ObservedUnixNS / 1_000_000; ri < 0 || stamp < at {
					ri, ui, at, isScoped = i, j, stamp, false
				}
			}
			for j, u := range r.ScopedRecentUses {
				if ri < 0 || u.EndedAtUnixMS < at {
					ri, ui, at, isScoped = i, j, u.EndedAtUnixMS, true
				}
			}
		}
		if ri < 0 {
			return
		}
		if isScoped {
			uses := value.Records[ri].ScopedRecentUses
			value.Records[ri].ScopedRecentUses = append(uses[:ui], uses[ui+1:]...)
		} else {
			uses := value.Records[ri].RecentUses
			value.Records[ri].RecentUses = append(uses[:ui], uses[ui+1:]...)
		}
		count--
	}
}
