package appservice

import (
	"context"
	"fmt"
	"reflect"
	"strings"
	"unicode"
	"unicode/utf8"

	"github.com/seanbao/netpilot/internal/routing"
)

func validateRuntimeTargetRawEvent(event RuntimeTargetEvent) error {
	if event.OrdinaryObservation != nil {
		return fmt.Errorf("runtime target event: ordinary history is not execution evidence")
	}
	if event.Transport == "udp" && event.DialOutcome == "returned_connection" {
		return fmt.Errorf("runtime target event: UDP cannot claim a TCP connection result")
	}
	if !validRuntimeTargetRuleMetadata(event) {
		return fmt.Errorf("runtime target event: invalid historical rule metadata")
	}
	if event.TransferTrialIdentitySHA256 != "" && (!validConfigurationRevision(event.TransferTrialIdentitySHA256) ||
		event.RouteSelectionKind != "" || event.TargetEpoch == 0 || event.CatalogIdentitySHA256 == "" || event.Transport != "tcp") {
		return fmt.Errorf("runtime target event: invalid transfer trial identity")
	}
	if event.SchemaVersion != 1 || event.AttemptID == "" || len(event.AttemptID) > 128 || len(event.AdapterChain) > 8 ||
		event.StartedUnixNS <= 0 || event.ObservedUnixNS < event.StartedUnixNS || event.ElapsedNS < 0 || event.ElapsedNS > 120_000_000_000 ||
		event.EndedUnixNS != 0 && (event.EndedUnixNS < event.StartedUnixNS || event.EndedUnixNS > event.ObservedUnixNS) || event.DNSValidUntilUnixMS < 0 {
		return fmt.Errorf("runtime target event: invalid schema, capacity, or clock")
	}
	switch event.Stage {
	case "started", "completed", "settled", "cancel_requested":
	default:
		return fmt.Errorf("runtime target event: invalid stage")
	}
	for _, character := range event.AttemptID {
		if !(character >= 'a' && character <= 'z' || character >= 'A' && character <= 'Z' || character >= '0' && character <= '9' || strings.ContainsRune(":_.-", character)) {
			return fmt.Errorf("runtime target event: invalid attempt identity")
		}
	}
	values := []string{event.OwnerEpoch, event.Host, event.HostSource, event.HostConfidence, event.OriginalIP, event.DestinationIP, event.Transport, event.InboundType,
		event.RouteSelectionKind, event.PersistentRecordID, event.PersistentExecutionIdentitySHA256, event.TemporaryRecordID, event.TemporaryExecutionIdentitySHA256,
		event.CatalogIdentitySHA256, event.TemplateIdentitySHA256, event.RuleSpace, event.RuleRevision, event.ProxyRevision,
		event.ResolutionKind, event.ResolutionMode, event.RuleFingerprint, event.OriginalAdapter, event.PlanIdentity, event.TargetScopeIdentity,
		event.CandidateAdapter, event.ActualAdapter, event.DialOutcome, event.FailureKind, event.ContextState, event.Disposition, event.CancellationReason, event.CloseFailureKind}
	values = append(values, event.AdapterChain...)
	for _, value := range values {
		if len(value) > 512 || strings.Contains(value, "://") || strings.IndexFunc(value, unicode.IsControl) >= 0 {
			return fmt.Errorf("runtime target event: invalid bounded text")
		}
	}
	if strings.ContainsAny(event.Host, "/@?#") {
		return routing.ErrInvalidTarget
	}
	return nil
}

// Match metadata carries only the original Native rule kind and, for a
// directly matched RuleSet, its provider label. A logical rule's provider
// dependency set is not evidence of the provider that matched. The revision,
// if recorded by a future original producer, must be an exact content digest.
func validRuntimeTargetRuleMetadata(event RuntimeTargetEvent) bool {
	if event.RuleType != "" {
		switch event.RuleType {
		case "Domain", "DomainSuffix", "DomainKeyword", "DomainRegex", "DomainWildcard",
			"GeoSite", "GeoIP", "SrcGeoIP", "IPASN", "SrcIPASN", "IPCIDR", "SrcIPCIDR", "IPSuffix", "SrcIPSuffix",
			"SrcPort", "DstPort", "InPort", "DSCP", "InUser", "InName", "InType", "ProcessName", "ProcessPath",
			"ProcessNameRegex", "ProcessPathRegex", "ProcessNameWildcard", "ProcessPathWildcard", "RematchName",
			"RuleSet", "Network", "Uid", "SubRules", "Match", "AND", "OR", "NOT", "Unknown":
		default:
			return false
		}
	}
	if event.RuleProviderName != "" && (event.RuleType != "RuleSet" || !safeRuntimeHistoryLabel(event.RuleProviderName, 256)) {
		return false
	}
	return event.RuleProviderRevision == "" || event.RuleProviderName != "" && validConfigurationRevision(event.RuleProviderRevision)
}

// Labels never carry a URL, path, query, credential assignment or controls.
// This is a conservative diagnostic boundary, independent of editable names.
func safeRuntimeHistoryLabel(value string, limit int) bool {
	if value == "" || len(value) > limit || !utf8.ValidString(value) || value == "." || value == ".." ||
		strings.ContainsAny(value, ":/\\@?#%&=") || strings.TrimFunc(value, runtimeHistoryWhiteSpace) != value {
		return false
	}
	for _, ch := range value {
		if ch <= 0x1f || ch >= 0x7f && ch <= 0x9f {
			return false
		}
	}
	return true
}

// Fixed Unicode White_Space set, shared with Android/Dart diagnostic readers.
// It avoids platform-version character tables and Dart's extra FEFF trimming.
func runtimeHistoryWhiteSpace(ch rune) bool {
	return ch >= 0x09 && ch <= 0x0d || ch == 0x20 || ch == 0x85 || ch == 0xa0 || ch == 0x1680 ||
		ch >= 0x2000 && ch <= 0x200a || ch == 0x2028 || ch == 0x2029 || ch == 0x202f || ch == 0x205f || ch == 0x3000
}

func runtimeTargetDescriptor(event RuntimeTargetEvent) (routing.TargetDescriptor, error) {
	destination := event.DestinationIP
	if event.DestinationIsFakeIP {
		destination = event.OriginalIP
	}
	host, source, confidence := event.Host, routing.TargetSource(event.HostSource), routing.TargetConfidence(event.HostConfidence)
	switch event.HostConfidence {
	case "expired", "conflicted", "missing", "unverified":
		if event.DestinationIsFakeIP {
			return routing.TargetDescriptor{}, routing.ErrInvalidTarget
		}
		host, source, confidence = "", routing.TargetSourceIP, ""
	}
	if host == "" {
		source = routing.TargetSourceIP
	}
	return routing.NormalizeTarget(routing.TargetInput{Hostname: host, DestinationIP: destination,
		Port: event.DestinationPort, Protocol: routing.TargetProtocol(strings.ToLower(event.Transport)), Family: routing.TargetFamilyAny,
		Source: source, Confidence: confidence,
		DNSValidUntilUnixMS: event.DNSValidUntilUnixMS, DestinationIsFakeIP: event.DestinationIsFakeIP,
		NowUnixMS: event.StartedUnixNS / 1_000_000})
}

func runtimeTargetPathName(path routing.BoundPathRef) string {
	if path.Type == routing.PathTypeDirect {
		return "DIRECT"
	}
	return path.Name
}

func runtimeTargetIssuedEntry(store *stateStore, req RuntimeTargetReportRequest, learning *runtimeTargetLearningState, event RuntimeTargetEvent, target routing.TargetIdentity) (routing.RoutePlanSnapshotEntry, error) {
	scopeID, _ := routing.TargetEvidenceScopeSHA256(learning.Snapshot.Scope)
	if event.TargetScopeIdentity != scopeID || event.TargetScopeEpoch != learning.ScopeEpoch || event.ResolutionMode != "rule" || event.IdentityOmitted {
		return routing.RoutePlanSnapshotEntry{}, routing.ErrTargetEvidenceFence
	}
	for i := len(store.runtimeTargetIssued) - 1; i >= 0; i-- {
		ticket := store.runtimeTargetIssued[i]
		snapshot := ticket.Result.Snapshot
		if snapshot.Generation != event.PlanGeneration || ticket.ArtifactSHA256 != req.ArtifactSHA256 || snapshot.LearningScope == nil ||
			snapshot.LearningScope.Scope != learning.Snapshot.Scope || snapshot.LearningScope.Epoch != learning.ScopeEpoch ||
			event.StartedUnixNS/1_000_000 < ticket.IssuedAtUnixMS {
			continue
		}
		for _, entry := range append([]routing.RoutePlanSnapshotEntry{snapshot.DefaultEntry}, snapshot.Entries...) {
			if entry.PlanIdentitySHA256 != event.PlanIdentity || entry.Constraint.MatchedRuleFingerprint != event.RuleFingerprint ||
				runtimeTargetPathName(entry.Constraint.OriginalPath) != event.OriginalAdapter || event.StartedUnixNS/1_000_000 >= entry.Plan.ValidUntilUnixMS {
				continue
			}
			if entry.Constraint.Class != routing.RuleConstraintFallback && entry.Constraint.Class != routing.RuleConstraintAdaptive {
				continue
			}
			if entry.Constraint.Class == routing.RuleConstraintFallback && event.ResolutionKind != "profile_fallback" && event.ResolutionKind != "unmatched" {
				continue
			}
			if entry.Constraint.Class == routing.RuleConstraintAdaptive && event.ResolutionKind != "concrete_rule" && event.ResolutionKind != "profile_fallback" {
				continue
			}
			if entry.Target == nil && event.TargetEpoch != 0 || entry.Target != nil && (entry.Target.Identity != target || entry.Target.Epoch != event.TargetEpoch) {
				continue
			}
			for _, candidate := range entry.Plan.OrderedCandidates {
				if runtimeTargetPathName(candidate) == event.CandidateAdapter {
					return entry, nil
				}
			}
		}
	}
	return routing.RoutePlanSnapshotEntry{}, routing.ErrTargetEvidenceFence
}

func runtimeTargetObservation(event RuntimeTargetEvent, descriptor routing.TargetDescriptor, entry routing.RoutePlanSnapshotEntry, learning *runtimeTargetLearningState, artifact string) (routing.TargetObservation, error) {
	transport := strings.ToLower(event.Transport)
	if transport != "tcp" && transport != "udp" {
		return routing.TargetObservation{}, fmt.Errorf("unsupported_transport")
	}
	if event.EndedUnixNS <= 0 || event.ObservedUnixNS-event.EndedUnixNS > 300_000_000_000 {
		return routing.TargetObservation{}, routing.ErrTargetEvidenceClock
	}
	var path routing.BoundPathRef
	for _, candidate := range entry.Plan.OrderedCandidates {
		if runtimeTargetPathName(candidate) == event.CandidateAdapter {
			path = candidate
		}
	}
	started, observed := event.StartedUnixNS/1_000_000, event.ObservedUnixNS/1_000_000
	level := routing.TargetEvidenceDial
	outcome, failure, confidence := routing.TargetEvidenceUnknown, "", uint16(0)
	if transport == "udp" {
		if !runtimeTargetMatchedDatagram(event) {
			return routing.TargetObservation{}, fmt.Errorf("unverified_packet_exchange")
		}
		level, outcome, confidence = routing.TargetEvidenceBidirectional, routing.TargetEvidenceSuccess, 10_000
	} else if event.CancellationReason != "" || event.ContextState == "cancelled" || event.DialOutcome == "cancelled" || strings.Contains(event.Disposition, "closed") {
		outcome = routing.TargetEvidenceCancelled
	} else if event.Disposition == "winner" && event.DialOutcome == "returned_connection" && event.ContextState == "" && !event.ConnectionCloseRequested {
		outcome, confidence = routing.TargetEvidenceSuccess, 10_000
	} else if event.Disposition == "failed" && event.ContextState != "cancelled" && event.DialOutcome != "returned_connection" {
		// Local permissions, DNS resolution, unknown errors and caller deadlines
		// cannot establish that this particular target/path is unreachable.
		switch event.FailureKind {
		case "connection_refused":
			outcome, failure, confidence = routing.TargetEvidenceFailure, "dial_refused", 10_000
		case "timeout":
			outcome, failure, confidence = routing.TargetEvidenceFailure, "dial_timeout", 10_000
		case "connection_reset":
			outcome, failure, confidence = routing.TargetEvidenceFailure, "dial_error", 10_000
		case "proxy_connect_rejected":
			// An explicit proxy CONNECT rejection is a target/path dial fact,
			// not node-global health or an origin HTTP result. A late response
			// after the caller's deadline cannot establish this failure.
			if event.DialOutcome == "failed" && event.ContextState == "" && !event.ConnectionCloseRequested {
				outcome, failure, confidence = routing.TargetEvidenceFailure, "dial_error", 10_000
			}
		}
	}
	until := observed + learning.Snapshot.Limits.TTLMS
	if descriptor.DNSValidUntilUnixMS > 0 && descriptor.DNSValidUntilUnixMS < until {
		until = descriptor.DNSValidUntilUnixMS
	}
	return routing.TargetObservation{Key: routing.TargetEvidenceKey{Target: descriptor.Identity, Path: path, Level: level},
		Target: descriptor, Scope: learning.Snapshot.Scope, ScopeEpoch: learning.ScopeEpoch, TargetEpoch: event.TargetEpoch,
		PlanGeneration: event.PlanGeneration, PlanIdentitySHA256: event.PlanIdentity,
		// The observer currently identifies attempts, not multi-attempt flows.
		// Reuse the actual attempt ID as an attempt-scoped correlation key only.
		RequestID: event.AttemptID, AttemptID: event.AttemptID, ArtifactSHA256: artifact, Source: routing.TargetEvidencePassive,
		Outcome: outcome, FailureCode: failure, ConfidenceBPS: confidence, StartedAtUnixMS: started, ObservedAtUnixMS: observed,
		ValidUntilUnixMS: until, LatencyMS: uint32(event.ElapsedNS / 1_000_000)}, nil
}

func (s *Service) ReportRuntimeTargetEvidence(ctx context.Context, req RuntimeTargetReportRequest) (RuntimeTargetReportResult, error) {
	if err := ctx.Err(); err != nil {
		return RuntimeTargetReportResult{}, err
	}
	if len(req.Events) > routing.MaxTargetEvidenceBatch || !validConfigurationRevision(req.ArtifactSHA256) || req.NetworkContext == nil {
		return RuntimeTargetReportResult{}, routing.ErrInvalidTargetEvidence
	}
	for _, event := range req.Events {
		if event.OrdinaryObservation != nil {
			return RuntimeTargetReportResult{}, routing.ErrInvalidTargetEvidence
		}
	}
	store := s.stateStore()
	store.mu.Lock()
	defer store.mu.Unlock()
	return s.reportRuntimeTargetEventsLocked(ctx, store, req)
}

func reportRuntimeAutomaticTargetEvidenceLocked(ctx context.Context, store *stateStore, req RuntimeTargetReportRequest) (RuntimeTargetReportResult, error) {
	config, learning, err := runtimeTargetCurrentLocked(ctx, store, req.ProfileID, req.NetworkContext, req.NowUnixMS)
	if err != nil {
		if err != routing.ErrTargetEvidenceFence {
			return RuntimeTargetReportResult{}, err
		}
		// A legal current reporter may drain facts emitted by an earlier
		// configuration/network/owner. Retire them explicitly; never attribute
		// them to today's scope merely to make transport delivery succeed.
		config, configErr := runtimeTargetConfigLocked(store, req.ProfileID, req.NowUnixMS)
		if configErr != nil {
			return RuntimeTargetReportResult{}, configErr
		}
		if _, contextErr := runtimeRankNetworkContext(config, "", req.NetworkContext); contextErr != nil {
			return RuntimeTargetReportResult{}, contextErr
		}
		result := RuntimeTargetReportResult{SourceStateVersion: config.StateVersion, ConfigurationRevision: config.ConfigurationRevision,
			Receipts: make([]RuntimeTargetEventReceipt, 0, len(req.Events))}
		reason := "stale_learning_scope"
		if !config.RuntimePolicy.Enabled {
			reason = "learning_disabled"
		}
		for _, event := range req.Events {
			eventReason := reason
			if event.OwnerEpoch == "" || req.ExpectedOwnerEpoch == "" || event.OwnerEpoch != req.ExpectedOwnerEpoch {
				eventReason = "source_owner_mismatch"
			}
			result.Receipts = append(result.Receipts, RuntimeTargetEventReceipt{AttemptID: event.AttemptID, Stage: event.Stage,
				ProducerTargetEpoch: event.TargetEpoch, Disposition: "rejected", ReasonCode: eventReason})
			result.RejectedCount++
		}
		return result, nil
	}
	scopeID, _ := routing.TargetEvidenceScopeSHA256(learning.Snapshot.Scope)
	result := RuntimeTargetReportResult{SourceStateVersion: config.StateVersion, ConfigurationRevision: config.ConfigurationRevision,
		ScopeIdentitySHA256: scopeID, ScopeEpoch: learning.ScopeEpoch, Receipts: []RuntimeTargetEventReceipt{}}
	changed := false
	var transferAdmissions []runtimeTransferAdmission
	for _, event := range req.Events {
		receipt := RuntimeTargetEventReceipt{AttemptID: event.AttemptID, Stage: event.Stage, ProducerTargetEpoch: event.TargetEpoch, Disposition: "rejected"}
		process := func() error {
			if event.OwnerEpoch == "" || req.ExpectedOwnerEpoch == "" || event.OwnerEpoch != req.ExpectedOwnerEpoch {
				receipt.ReasonCode = "source_owner_mismatch"
				return routing.ErrTargetEvidenceFence
			}
			if event.TargetScopeIdentity != scopeID || event.TargetScopeEpoch != learning.ScopeEpoch {
				receipt.ReasonCode = "stale_learning_scope"
				return routing.ErrTargetEvidenceFence
			}
			if err := validateRuntimeTargetRawEvent(event); err != nil {
				receipt.ReasonCode = "invalid_event"
				return err
			}
			if event.ObservedUnixNS/1_000_000 > req.NowUnixMS || event.ObservedUnixNS/1_000_000 <= req.NowUnixMS-learning.Snapshot.Limits.TTLMS {
				receipt.ReasonCode = "event_clock_or_expiry"
				return routing.ErrTargetEvidenceClock
			}
			// Intermediate lifecycle facts are diagnostic-only. They never count as
			// a failure or an independent sample in the target evidence reducer.
			if event.Stage != "settled" {
				receipt.Disposition, receipt.ReasonCode = "ignored", "not_settled"
				return nil
			}
			// Creating/closing a UDP association, including a silent timeout,
			// establishes no target availability and must not allocate a lease.
			if event.Transport == "udp" && event.Disposition != "bidirectional_datagram" {
				receipt.Disposition, receipt.ReasonCode = "ignored", "udp_association_only"
				return nil
			}
			descriptor, err := runtimeTargetDescriptor(event)
			if err != nil {
				receipt.ReasonCode = "unverified_target"
				return err
			}
			receipt.Target = &descriptor.Identity
			var entry routing.RoutePlanSnapshotEntry
			var catalogAuthority *runtimeCatalogEventAuthority
			if learning.CatalogIdentitySHA256 != "" || event.CatalogIdentitySHA256 != "" {
				entry, catalogAuthority, err = runtimeCatalogIssuedEntry(ctx, store, config, req, learning, event, descriptor.Identity)
			} else {
				entry, err = runtimeTargetIssuedEntry(store, req, learning, event, descriptor.Identity)
			}
			if err != nil {
				receipt.ReasonCode = "unrecognized_source_plan"
				return err
			}
			for _, prior := range learning.RecentEvents {
				if prior.OrdinaryObservation != nil {
					continue
				}
				if prior.AttemptID == event.AttemptID && prior.Stage == event.Stage {
					if !reflect.DeepEqual(prior, event) {
						receipt.ReasonCode = "conflicting_duplicate"
						return routing.ErrTargetEvidenceFence
					}
					receipt.Disposition, receipt.ReasonCode = "duplicate", "already_recorded"
					receipt.AcceptedTargetEpoch = runtimeTargetLeaseEpoch(*learning.Snapshot, descriptor.Identity)
					return nil
				}
			}
			observation, err := runtimeTargetObservation(event, descriptor, entry, learning, req.ArtifactSHA256)
			if err != nil {
				receipt.ReasonCode = "unsupported_or_invalid_dial"
				return err
			}
			previous := *learning.Snapshot
			var updated routing.TargetEvidenceSnapshot
			if event.TargetEpoch == 0 {
				floor := learning.ColdPlanFloor
				for _, barrier := range learning.TargetColdFloors {
					if barrier.Target == descriptor.Identity && barrier.MinimumGeneration > floor {
						floor = barrier.MinimumGeneration
					}
				}
				updated, err = routing.AdmitColdTargetEvidence(routing.ColdTargetEvidenceInput{Previous: previous, Scope: previous.Scope, ScopeEpoch: previous.ScopeEpoch,
					Target: descriptor.Identity, SourcePlanIdentitySHA256: event.PlanIdentity, SourcePlanGeneration: event.PlanGeneration,
					MinimumPlanGeneration: floor, NowUnixMS: req.NowUnixMS, Events: []routing.TargetObservation{observation}})
			} else {
				updated, err = routing.ReduceTargetEvidence(routing.ReduceTargetEvidenceInput{Previous: previous, Scope: previous.Scope, ScopeEpoch: previous.ScopeEpoch,
					NowUnixMS: req.NowUnixMS, Events: []routing.TargetObservation{observation}})
			}
			if err != nil {
				receipt.ReasonCode = "learning_fence_or_invalid_fact"
				return err
			}
			bindings := runtimeCatalogPruneBindings(learning, updated)
			if catalogAuthority != nil {
				bindings, err = runtimeCatalogObserveBinding(bindings, *catalogAuthority, updated, descriptor.Identity)
				if err != nil {
					receipt.ReasonCode = "catalog_binding_fence_or_capacity"
					return err
				}
			}
			evicted := false
			for _, lease := range previous.Leases {
				if runtimeTargetLeaseEpoch(updated, lease.Target) == 0 {
					evicted = true
				}
			}
			if evicted {
				floor, err := runtimeTargetNextSourceGeneration(store)
				if err != nil {
					return err
				}
				learning.ColdPlanFloor = floor
				floors := learning.TargetColdFloors[:0]
				for _, barrier := range learning.TargetColdFloors {
					if runtimeTargetLeaseEpoch(updated, barrier.Target) > 0 {
						floors = append(floors, barrier)
					}
				}
				learning.TargetColdFloors = floors
			}
			learning.Snapshot = &updated
			learning.ObservedBindings = bindings
			pruneRuntimeTransferDecisions(learning, req.NowUnixMS)
			event.AdapterChain = append([]string(nil), event.AdapterChain...)
			learning.RecentEvents = append(learning.RecentEvents, event)
			if len(learning.RecentEvents) > runtimeTargetRecentLimit {
				learning.RecentEvents = learning.RecentEvents[len(learning.RecentEvents)-runtimeTargetRecentLimit:]
			}
			changed = true
			receipt.Disposition, receipt.ReasonCode = "accepted", "dial_layer_only"
			if observation.Key.Level == routing.TargetEvidenceBidirectional {
				receipt.ReasonCode = "matched_datagram_exchange_only"
			}
			receipt.AcceptedTargetEpoch = runtimeTargetLeaseEpoch(updated, descriptor.Identity)
			if admission, ok := runtimeTransferWinnerAdmission(event, observation, receipt.AcceptedTargetEpoch, config.StateVersion); ok {
				bindRuntimeTransferCatalogAdmission(&admission, catalogAuthority)
				transferAdmissions = append(transferAdmissions, admission)
			}
			return nil
		}
		_ = process()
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
		if err := store.mutateAndSaveLocked(func() { store.state.RuntimeTargetLearning = learning }); err != nil {
			return RuntimeTargetReportResult{}, err
		}
		result.SourceStateVersion = store.versionLocked()
	}
	for i := range transferAdmissions {
		transferAdmissions[i].AdmissionStateVersion = result.SourceStateVersion
	}
	admitRuntimeTargetTransfersLocked(store, transferAdmissions, req.NowUnixMS)
	reconcileRuntimeTargetTransfersLocked(store, req.ProfileID, req.NowUnixMS)
	if err := commitRuntimeTransferSamplesLocked(store, req.NowUnixMS); err != nil {
		return RuntimeTargetReportResult{}, err
	}
	result.SourceStateVersion = store.versionLocked()
	return result, nil
}
