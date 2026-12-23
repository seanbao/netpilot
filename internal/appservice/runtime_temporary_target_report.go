package appservice

import (
	"context"
	"encoding/json"
	"reflect"
	"sort"
	"strings"

	"github.com/seanbao/netpilot/internal/routing"
)

const runtimeTemporaryTargetRecentLimit = 64
const runtimeTemporaryTargetIssuedLimit = 32
const runtimeTemporaryTargetReportWindowMS int64 = 300_000

// Issuance is process-local and independent of learning. Clearing target
// evidence may retire automatic tickets, but cannot revoke a user directive or
// make a still-live temporary execution impersonate a new learning generation.
type runtimeTemporaryTargetIssued struct {
	Generation             uint64
	SnapshotIdentitySHA256 string
	Collection             routing.TemporaryTargetRouteCollection
	Prepared               routing.PreparedTemporaryTargetRouteCollection
	ValidUntil             int64
}

func rememberRuntimeTemporaryTargetIssuanceLocked(store *stateStore, snapshot routing.RoutePlanSnapshot, now int64) error {
	retained := store.runtimeTemporaryTargetIssued[:0]
	for _, old := range store.runtimeTemporaryTargetIssued {
		if old.ValidUntil > now-runtimeTemporaryTargetReportWindowMS {
			retained = append(retained, old)
		}
	}
	store.runtimeTemporaryTargetIssued = retained
	if snapshot.CatalogExecution == nil || snapshot.CatalogExecution.TemporaryTargetRoutes == nil {
		return nil
	}
	encoded, err := routing.CanonicalTemporaryTargetRouteCollectionBytes(*snapshot.CatalogExecution.TemporaryTargetRoutes)
	if err != nil {
		return err
	}
	owned, err := routing.ParseCanonicalTemporaryTargetRouteCollection(encoded)
	if err != nil {
		return err
	}
	prepared, err := routing.PrepareTemporaryTargetRouteCollection(owned)
	if err != nil {
		return err
	}
	store.runtimeTemporaryTargetIssued = append(retained, runtimeTemporaryTargetIssued{Generation: snapshot.Generation, SnapshotIdentitySHA256: snapshot.ContentSHA256, Collection: owned, Prepared: prepared, ValidUntil: snapshot.CatalogExecution.ValidUntilUnixMS})
	if len(store.runtimeTemporaryTargetIssued) > runtimeTemporaryTargetIssuedLimit {
		store.runtimeTemporaryTargetIssued = store.runtimeTemporaryTargetIssued[len(store.runtimeTemporaryTargetIssued)-runtimeTemporaryTargetIssuedLimit:]
	}
	return nil
}

func hasRuntimeTemporaryTargetFields(event RuntimeTargetEvent) bool {
	return event.RouteSelectionKind != "" || event.TemporaryRecordID != "" || event.TemporaryRecordRevision != 0 || event.TemporaryExecutionIdentitySHA256 != "" || event.TemporaryRoutesEpoch != 0
}

func runtimeTemporaryTargetUseMatchesRecord(e RuntimeTargetEvent, r routing.TemporaryTargetRouteRecord) bool {
	if validateRuntimeTargetRawEvent(e) != nil || hasRuntimePersistentRepairFields(e) || e.RouteSelectionKind != "temporary" || e.TemporaryRecordID != r.RecordID || e.TemporaryRecordRevision != r.Revision || e.TemporaryRoutesEpoch < r.Revision ||
		!validConfigurationRevision(e.TemporaryExecutionIdentitySHA256) || e.PlanIdentity != e.TemporaryExecutionIdentitySHA256 || e.PlanGeneration == 0 ||
		e.TemplateIdentitySHA256 != "" || e.TargetScopeIdentity != "" || e.TargetScopeEpoch != 0 || e.TargetEpoch != 0 || e.IdentityOmitted ||
		e.Stage != "settled" || e.EndedUnixNS <= 0 || e.StartedUnixNS/1_000_000 < r.CreatedAtUnixMS || e.StartedUnixNS/1_000_000 >= r.ExpiresAtUnixMS || runtimeCatalogControlOutcome(e) {
		return false
	}
	a, b := r.Authority, r.Authority.Rule
	if e.OwnerEpoch != a.Source.OwnerEpoch || e.CatalogIdentitySHA256 != a.CatalogIdentitySHA256 || e.NativeEpoch != a.Source.NativeEpoch ||
		e.RuleRevision != a.Source.RuleRevision || e.ProxyRevision != a.Source.ProxyRevision || e.RuleSpace != b.RuleSpace || e.RuleIndex != b.RuleIndex || !e.RuleIndexKnown ||
		e.RuleFingerprint != b.RuleFingerprint || e.ResolutionKind != string(b.ResolutionKind) || e.ResolutionMode != "rule" || e.OriginalAdapter != runtimeTargetPathName(b.OriginalPath) || e.CandidateAdapter != runtimeTargetPathName(r.SelectedPath) {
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
	return routing.MatchTemporaryTargetRouteScope(r.MatchScope, runtimeTemporaryTargetEventInput(e, r.Authority))
}

func runtimeTemporaryTargetEventInput(event RuntimeTargetEvent, authority routing.TemporaryTargetRouteAuthority) routing.TemporaryTargetRouteMatchInput {
	now := event.StartedUnixNS / 1_000_000
	return routing.TemporaryTargetRouteMatchInput{Authority: authority, NowUnixMS: now, OriginalDestinationIP: event.OriginalIP, OriginalDestinationIsFakeIP: event.DestinationIsFakeIP,
		Target: routing.TargetInput{Hostname: event.Host, DestinationIP: event.DestinationIP, Port: event.DestinationPort, Protocol: routing.TargetProtocol(strings.ToLower(event.Transport)),
			Family: routing.TargetFamilyAny, Source: routing.TargetSource(event.HostSource), Confidence: routing.TargetConfidence(event.HostConfidence),
			DNSValidUntilUnixMS: event.DNSValidUntilUnixMS, DestinationIsFakeIP: event.DestinationIsFakeIP, NowUnixMS: now}}
}

func runtimeTargetEventClass(event RuntimeTargetEvent) int {
	if hasRuntimePersistentRepairFields(event) {
		return 2
	}
	if hasRuntimeTemporaryTargetFields(event) {
		return 1
	}
	return 0
}

func (s *Service) reportRuntimeTargetEventsLocked(ctx context.Context, store *stateStore, req RuntimeTargetReportRequest) (RuntimeTargetReportResult, error) {
	groups := [3]RuntimeTargetReportRequest{req, req, req}
	for i := range groups {
		groups[i].Events = nil
	}
	for _, event := range req.Events {
		kind := runtimeTargetEventClass(event)
		groups[kind].Events = append(groups[kind].Events, event)
	}
	if len(groups[1].Events) == 0 && len(groups[2].Events) == 0 {
		return reportRuntimeAutomaticTargetEvidenceLocked(ctx, store, req)
	}
	var results [3]RuntimeTargetReportResult
	var combined RuntimeTargetReportResult
	for _, kind := range []int{2, 1, 0} {
		if len(groups[kind].Events) == 0 {
			continue
		}
		var result RuntimeTargetReportResult
		var err error
		switch kind {
		case 2:
			result, err = reportRuntimePersistentRepairEventsLocked(ctx, store, groups[kind])
		case 1:
			result, err = reportRuntimeTemporaryTargetEventsLocked(ctx, store, groups[kind])
		default:
			result, err = reportRuntimeAutomaticTargetEvidenceLocked(ctx, store, groups[kind])
		}
		if err != nil {
			return RuntimeTargetReportResult{}, err
		}
		results[kind] = result
		combined = result
	}
	combined.AcceptedCount, combined.DuplicateCount, combined.IgnoredCount, combined.RejectedCount = 0, 0, 0, 0
	for _, r := range results {
		combined.AcceptedCount += r.AcceptedCount
		combined.DuplicateCount += r.DuplicateCount
		combined.IgnoredCount += r.IgnoredCount
		combined.RejectedCount += r.RejectedCount
	}
	combined.Receipts = make([]RuntimeTargetEventReceipt, 0, len(req.Events))
	var cursor [3]int
	for _, e := range req.Events {
		kind := runtimeTargetEventClass(e)
		combined.Receipts = append(combined.Receipts, results[kind].Receipts[cursor[kind]])
		cursor[kind]++
	}
	return combined, nil
}

func reportRuntimeTemporaryTargetEventsLocked(ctx context.Context, store *stateStore, req RuntimeTargetReportRequest) (RuntimeTargetReportResult, error) {
	if err := runtimeTemporaryTargetClockLocked(store, req.NowUnixMS); err != nil {
		return RuntimeTargetReportResult{}, err
	}
	config, err := runtimeBindingConfigLocked(store, req.ProfileID, req.NowUnixMS)
	if err != nil {
		return RuntimeTargetReportResult{}, err
	}
	result := RuntimeTargetReportResult{SourceStateVersion: config.StateVersion, ConfigurationRevision: config.ConfigurationRevision, Receipts: []RuntimeTargetEventReceipt{}}
	value := cloneRuntimeTemporaryTargetRoutes(store.state.RuntimeTemporaryTargetRoutes)
	changed := false
	for _, event := range req.Events {
		receipt := RuntimeTargetEventReceipt{AttemptID: event.AttemptID, Stage: event.Stage, ProducerTargetEpoch: event.TargetEpoch, Disposition: "rejected", ReasonCode: "temporary_unrecognized_execution"}
		process := func() {
			if validateRuntimeTargetRawEvent(event) != nil || event.RouteSelectionKind != "temporary" || event.IdentityOmitted || event.TargetScopeIdentity != "" || event.TargetScopeEpoch != 0 || event.TargetEpoch != 0 || event.TemplateIdentitySHA256 != "" {
				receipt.ReasonCode = "temporary_invalid_event"
				return
			}
			if event.OwnerEpoch == "" || event.OwnerEpoch != req.ExpectedOwnerEpoch {
				receipt.ReasonCode = "source_owner_mismatch"
				return
			}
			if event.ObservedUnixNS/1_000_000 > req.NowUnixMS || event.ObservedUnixNS/1_000_000 <= req.NowUnixMS-runtimeTemporaryTargetReportWindowMS {
				receipt.ReasonCode = "event_clock_or_expiry"
				return
			}
			if event.Stage != "settled" {
				receipt.Disposition, receipt.ReasonCode = "ignored", "temporary_not_settled"
				return
			}
			if value == nil {
				return
			}
			index := -1
			for i, stored := range value.Records {
				if stored.Record.RecordID == event.TemporaryRecordID && runtimeTemporaryTargetUseMatchesRecord(event, stored.Record) {
					index = i
					break
				}
			}
			if index < 0 {
				return
			}
			r := value.Records[index].Record
			accepted, err := runtimeCatalogCurrentLocked(ctx, store, config, r.Authority.CatalogIdentitySHA256)
			if err != nil || accepted.Catalog.Source != r.Authority.Source || req.ArtifactSHA256 != r.Authority.Source.ArtifactSHA256 {
				receipt.ReasonCode = "temporary_source_changed"
				return
			}
			network, err := runtimeRankNetworkContext(config, r.Authority.PolicySHA256, req.NetworkContext)
			if err != nil || network != r.Authority.Network {
				receipt.ReasonCode = "temporary_network_changed"
				return
			}
			admitted := false
			for _, ticket := range store.runtimeTemporaryTargetIssued {
				if ticket.Generation != event.PlanGeneration || ticket.Collection.Epoch != event.TemporaryRoutesEpoch {
					continue
				}
				handle, ok := ticket.Prepared.Select(runtimeTemporaryTargetEventInput(event, r.Authority))
				if ok && handle.RecordID() == r.RecordID && handle.RecordRevision() == r.Revision && handle.RecordIdentitySHA256() == r.IdentitySHA256 && handle.IdentitySHA256() == event.TemporaryExecutionIdentitySHA256 {
					admitted = true
					break
				}
			}
			if !admitted {
				return
			}
			target := temporaryTargetScopeIdentity(r.MatchScope)
			receipt.Target = &target
			for _, prior := range value.Records[index].RecentUses {
				if prior.AttemptID == event.AttemptID {
					if reflect.DeepEqual(prior, event) {
						receipt.Disposition, receipt.ReasonCode = "duplicate", "temporary_already_recorded"
					} else {
						receipt.ReasonCode = "conflicting_duplicate"
					}
					return
				}
			}
			event.AdapterChain = append([]string(nil), event.AdapterChain...)
			value.Records[index].RecentUses = append(value.Records[index].RecentUses, event)
			pruneRuntimeTemporaryTargetUses(value)
			retained := false
			for _, use := range value.Records[index].RecentUses {
				if use.AttemptID == event.AttemptID {
					retained = true
					break
				}
			}
			if !retained {
				receipt.Disposition, receipt.ReasonCode = "ignored", "temporary_history_window_full"
				return
			}
			changed = true
			receipt.Disposition, receipt.ReasonCode = "accepted", "temporary_dial_fact_only"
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
		if err := store.mutateAndSaveLocked(func() { store.state.RuntimeTemporaryTargetRoutes = value }); err != nil {
			return RuntimeTargetReportResult{}, err
		}
		result.SourceStateVersion = store.versionLocked()
	}
	return result, nil
}

func pruneRuntimeTemporaryTargetUses(value *runtimeTemporaryTargetRouteState) {
	count := 0
	for i := range value.Records {
		scoped := value.Records[i].ScopedRecentUses
		sort.Slice(scoped, func(i, j int) bool {
			if scoped[i].SettledAtUnixMS != scoped[j].SettledAtUnixMS {
				return scoped[i].SettledAtUnixMS > scoped[j].SettledAtUnixMS
			}
			return scoped[i].AttemptReference > scoped[j].AttemptReference
		})
		if len(scoped) > 8 {
			scoped = scoped[:8]
			value.Records[i].ScopedRecentUses = scoped
		}
		count += len(scoped)
		uses := value.Records[i].RecentUses
		sort.Slice(uses, func(i, j int) bool {
			if uses[i].ObservedUnixNS != uses[j].ObservedUnixNS {
				return uses[i].ObservedUnixNS > uses[j].ObservedUnixNS
			}
			return uses[i].AttemptID > uses[j].AttemptID
		})
		if len(uses) > 8 {
			uses = uses[:8]
			value.Records[i].RecentUses = uses
		}
		count += len(uses)
	}
	for {
		encoded, _ := json.Marshal(value)
		if count <= runtimeTemporaryTargetRecentLimit && len(encoded) <= runtimeTemporaryTargetStateMaxBytes {
			return
		}
		oldestRecord, oldestUse, oldestTime := -1, -1, int64(0)
		oldestScoped := false
		for i, record := range value.Records {
			for j, event := range record.RecentUses {
				if oldestRecord < 0 || event.ObservedUnixNS < oldestTime {
					oldestRecord, oldestUse, oldestTime = i, j, event.ObservedUnixNS
					oldestScoped = false
				}
			}
			for j, use := range record.ScopedRecentUses {
				if oldestRecord < 0 || use.SettledAtUnixMS*1_000_000 < oldestTime {
					oldestRecord, oldestUse, oldestTime, oldestScoped = i, j, use.SettledAtUnixMS*1_000_000, true
				}
			}
		}
		if oldestRecord < 0 {
			return
		}
		if oldestScoped {
			uses := value.Records[oldestRecord].ScopedRecentUses
			value.Records[oldestRecord].ScopedRecentUses = append(uses[:oldestUse], uses[oldestUse+1:]...)
		} else {
			uses := value.Records[oldestRecord].RecentUses
			value.Records[oldestRecord].RecentUses = append(uses[:oldestUse], uses[oldestUse+1:]...)
		}
		count--
	}
}
