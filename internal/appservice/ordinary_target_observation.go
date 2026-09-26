package appservice

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"math"
	"net/netip"
	"reflect"
	"slices"
	"strings"
	"time"

	"github.com/seanbao/netpilot/internal/model"
	"github.com/seanbao/netpilot/internal/routing"
)

var ErrRuntimeOrdinaryTargetObservation = errors.New("ordinary target observation: private original source is unavailable or differs")

// The original batch can be checked again after a nonblocking reader lost a
// lock. Storage errors, elapsed deadlines and source mismatches stay distinct.
var ErrRuntimeOrdinaryObservationBusy = fmt.Errorf("ordinary observation lock busy: %w", context.DeadlineExceeded)

// ValidateRuntimeOrdinaryObservationBinding checks the independently compiled
// Core subject before the trusted Host apply/network lane seals Native custody.
// It never creates a learning scope, grant or execution plan.
func (s *Service) ValidateRuntimeOrdinaryObservationBinding(ctx context.Context, profile routing.ProfileIdentity, revision, artifact string, minimum model.StateVersion) error {
	if ctx == nil || ctx.Err() != nil || minimum.ValidateCommitted() != nil {
		return ErrRuntimeOrdinaryTargetObservation
	}
	store := s.stateStore()
	if !store.mu.TryLock() {
		return context.DeadlineExceeded
	}
	defer store.mu.Unlock()
	if err := store.ensureWritableLocked(); err != nil {
		return err
	}
	config, err := runtimeTargetConfigLocked(store, profile.ID, time.Now().UnixMilli())
	if err != nil || config.Profile == nil || config.Profile.ContentSHA256 != profile.ContentSHA256 || config.ConfigurationRevision != revision ||
		!config.StateVersion.Covers(minimum) || !runtimeCatalogArtifactIssuedLocked(store, config, artifact) {
		return ErrRuntimeOrdinaryTargetObservation
	}
	return ctx.Err()
}

// ValidateRuntimeOriginalAppliedObservationBinding admits only an exact
// original compiler snapshot, not another later preparation with equal bytes.
// The Host still must prove that this receipt passed its actual apply boundary;
// this method grants neither routing nor historical-source reconstruction.
func (s *Service) ValidateRuntimeOriginalAppliedObservationBinding(ctx context.Context, profile routing.ProfileIdentity, revision, artifact string, original model.StateVersion) error {
	if ctx == nil || ctx.Err() != nil || original.ValidateCommitted() != nil {
		return ErrRuntimeOrdinaryTargetObservation
	}
	store := s.stateStore()
	if !store.mu.TryLock() {
		return context.DeadlineExceeded
	}
	defer store.mu.Unlock()
	if err := store.ensureWritableLocked(); err != nil {
		return err
	}
	for i := len(store.runtimeArtifactIssued) - 1; i >= 0; i-- {
		ticket := store.runtimeArtifactIssued[i]
		if ticket.ProfileID == profile.ID && ticket.ProfileContentSHA256 == profile.ContentSHA256 && ticket.ConfigurationRevision == revision && ticket.ArtifactSHA256 == artifact && ticket.SourceStateVersion == original {
			return ctx.Err()
		}
	}
	return ErrRuntimeOrdinaryTargetObservation
}

// This Go-only composition port authenticates the complete exact original
// source AND facts. CheckCurrent must consult retained private Native custody and
// the original Host apply owner, not compare supplied labels or call into Core.
// No serialized event, lease, name or bool can implement this interface.
type RuntimeOrdinaryTargetObservationWitness interface {
	CheckCurrent() error
	Source() RuntimeOrdinaryTargetObservationSource
	Facts() RuntimeOrdinaryTargetObservationFacts
}

type RuntimeOrdinaryTargetObservationSource struct {
	Profile                          routing.ProfileIdentity                `json:"profile"`
	ConfigurationRevision            string                                 `json:"configuration_revision"`
	Publication                      RuntimeCatalogPublication              `json:"publication"`
	NetworkContext                   model.RuntimeNetworkContextObservation `json:"network_context"`
	DNSContextID                     string                                 `json:"dns_context_id"`
	IssuedAtUnixMS, ValidUntilUnixMS int64
	IdentitySHA256                   string `json:"identity_sha256,omitempty"`
}

type RuntimeOrdinaryTargetObservationFacts struct {
	Event                    RuntimeTargetEvent
	UID                      *uint32
	InboundID                string
	PeerIP                   string
	PeerPort                 uint16
	SentBytes, ReceivedBytes uint64
	MatchedDatagram          bool
}

// Inert, immutable original diagnostics only. Source.ValidUntil is the
// original admission window. DiagnosticUntil is the existing raw-history
// 300-second retention measured once from the original observation, not a
// renewal of DNS, source custody, target evidence or permission.
// Configuration origin is frozen at admission under the same editable-config
// lock, outside the source identity; reads/restarts never fill it from current
// profile/catalogue state.
type RuntimeOrdinaryTargetObservationMetadata struct {
	Source                   RuntimeOrdinaryTargetObservationSource `json:"source"`
	ConfigurationSourceKind  string                                 `json:"configuration_source_kind,omitempty"`
	ConfigurationSourceName  string                                 `json:"configuration_source_name,omitempty"`
	SubscriptionURLSHA256    string                                 `json:"subscription_url_sha256,omitempty"`
	UID                      *uint32                                `json:"uid,omitempty"`
	InboundID                string                                 `json:"inbound_id"`
	PeerIP                   string                                 `json:"peer_ip,omitempty"`
	PeerPort                 uint16                                 `json:"peer_port,omitempty"`
	SentBytes, ReceivedBytes uint64
	MatchedDatagram          bool  `json:"matched_datagram,omitempty"`
	DiagnosticUntilUnixMS    int64 `json:"diagnostic_until_unix_ms"`
}

type runtimeOrdinaryTargetClearBarrier struct {
	ProfileID            string
	Target               routing.TargetIdentity
	ClearedThroughUnixNS int64
}

func ordinarySourceIdentity(source RuntimeOrdinaryTargetObservationSource) string {
	source.IdentitySHA256 = ""
	b, _ := json.Marshal(source)
	return "sha256:" + sha256Hex(b)
}

func cloneOrdinaryFacts(facts RuntimeOrdinaryTargetObservationFacts) RuntimeOrdinaryTargetObservationFacts {
	facts.Event.AdapterChain = slices.Clone(facts.Event.AdapterChain)
	if facts.UID != nil {
		uid := *facts.UID
		facts.UID = &uid
	}
	return facts
}

func readOrdinaryWitness(w RuntimeOrdinaryTargetObservationWitness) (source RuntimeOrdinaryTargetObservationSource, facts RuntimeOrdinaryTargetObservationFacts, err error) {
	defer func() {
		if recover() != nil {
			err = ErrRuntimeOrdinaryTargetObservation
		}
	}()
	if w == nil || reflect.ValueOf(w).Kind() == reflect.Pointer && reflect.ValueOf(w).IsNil() {
		return source, facts, ErrRuntimeOrdinaryTargetObservation
	}
	if err := w.CheckCurrent(); err != nil {
		return source, facts, err
	}
	return w.Source(), cloneOrdinaryFacts(w.Facts()), nil
}

func recheckOrdinaryWitness(ctx context.Context, w RuntimeOrdinaryTargetObservationWitness, source RuntimeOrdinaryTargetObservationSource, facts RuntimeOrdinaryTargetObservationFacts) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	currentSource, currentFacts, err := readOrdinaryWitness(w)
	if err != nil {
		return err
	}
	if currentSource != source || !reflect.DeepEqual(currentFacts, facts) {
		return ErrRuntimeOrdinaryTargetObservation
	}
	return nil
}

func validateOrdinarySource(source RuntimeOrdinaryTargetObservationSource) error {
	p := source.Publication
	if !runtimeCatalogBoundedText(source.Profile.ID, 128) || !validConfigurationRevision(source.Profile.ContentSHA256) ||
		!validConfigurationRevision(source.ConfigurationRevision) || !runtimeCatalogBoundedText(p.OwnerEpoch, 128) ||
		!validConfigurationRevision(p.ArtifactSHA256) || p.NativeEpoch == 0 || !validConfigurationRevision(p.RuleRevision) || !validConfigurationRevision(p.ProxyRevision) ||
		!runtimeCatalogBoundedText(source.DNSContextID, 256) || source.IssuedAtUnixMS <= 0 || source.ValidUntilUnixMS <= source.IssuedAtUnixMS ||
		source.IdentitySHA256 != "" && source.IdentitySHA256 != ordinarySourceIdentity(source) {
		return ErrRuntimeOrdinaryTargetObservation
	}
	config := &model.RuntimeConfig{Profile: &model.Profile{ContentSHA256: source.Profile.ContentSHA256}}
	if _, err := runtimeRankNetworkContext(config, "", &source.NetworkContext); err != nil {
		return ErrRuntimeOrdinaryTargetObservation
	}
	return nil
}

type ordinarySourceConfigIdentity struct {
	profile     routing.ProfileIdentity
	revision    string
	publication RuntimeCatalogPublication
}

// This cache lives only within one report's store lock and clock sample.
// Network/DNS custody, source identity and admission time are row-specific.
type ordinarySourceConfigCache map[ordinarySourceConfigIdentity]bool

func (cache ordinarySourceConfigCache) accepts(source RuntimeOrdinaryTargetObservationSource, now int64, verifyConfig func(RuntimeOrdinaryTargetObservationSource) bool) bool {
	if validateOrdinarySource(source) != nil || now < source.IssuedAtUnixMS || now >= source.ValidUntilUnixMS {
		return false
	}
	key := ordinarySourceConfigIdentity{source.Profile, source.ConfigurationRevision, source.Publication}
	verified, found := cache[key]
	if !found {
		verified = verifyConfig(source)
		cache[key] = verified
	}
	return verified
}

func ordinarySourceConfigMatchesLocked(store *stateStore, source RuntimeOrdinaryTargetObservationSource, now int64) bool {
	config, err := runtimeTargetConfigLocked(store, source.Profile.ID, now)
	return err == nil && config.Profile.ContentSHA256 == source.Profile.ContentSHA256 &&
		config.ConfigurationRevision == source.ConfigurationRevision &&
		runtimeCatalogArtifactIssuedLocked(store, config, source.Publication.ArtifactSHA256)
}

func ordinaryMetadata(stored storedProfile, source RuntimeOrdinaryTargetObservationSource, facts RuntimeOrdinaryTargetObservationFacts) *RuntimeOrdinaryTargetObservationMetadata {
	source.IdentitySHA256 = ordinarySourceIdentity(source)
	meta := &RuntimeOrdinaryTargetObservationMetadata{Source: source, UID: facts.UID, InboundID: facts.InboundID,
		PeerIP: facts.PeerIP, PeerPort: facts.PeerPort, SentBytes: facts.SentBytes, ReceivedBytes: facts.ReceivedBytes,
		MatchedDatagram: facts.MatchedDatagram, DiagnosticUntilUnixMS: facts.Event.ObservedUnixNS/1_000_000 + routing.DefaultTargetEvidenceLimits().TTLMS}
	if stored.Profile == nil {
		meta.ConfigurationSourceKind = "unknown"
	} else if stored.Subscription != nil {
		validated, err := profileSubscriptionMetadata(stored.Subscription.URL, stored.Subscription.TrustedLANHTTPS)
		if err != nil || validated.URLSHA256 != stored.Subscription.URLSHA256 || stored.Subscription.LastAppliedUnixSeconds <= 0 ||
			stored.Subscription.LastContentSHA256 != source.Profile.ContentSHA256 || stored.Profile.ContentSHA256 != source.Profile.ContentSHA256 ||
			stored.ContentRef.ContentSHA256 != source.Profile.ContentSHA256 {
			// Attaching a URL does not prove that this content came from it.
			// Manual replacement/restore can retain an older subscription link.
			meta.ConfigurationSourceKind = "unknown"
		} else {
			// A subscription's arbitrary source name can itself be a URL or
			// token. Keep only the actual validated URL's digest.
			meta.ConfigurationSourceKind = "subscription"
			meta.SubscriptionURLSHA256 = validated.URLSHA256
		}
	} else {
		meta.ConfigurationSourceKind = "file"
		if safeOrdinaryFileSourceName(stored.Profile.SourceName) {
			meta.ConfigurationSourceName = stored.Profile.SourceName
		}
	}
	return meta
}

func safeOrdinaryFileSourceName(value string) bool {
	if !safeRuntimeHistoryLabel(value, 128) {
		return false
	}
	for _, ch := range value {
		// A fixed common label alphabet behaves identically on Go, Dart and
		// older Android Unicode runtimes. Other editable names stay private.
		if !(ch >= 'A' && ch <= 'Z' || ch >= 'a' && ch <= 'z' || ch >= '0' && ch <= '9' ||
			ch >= 0x3400 && ch <= 0x4dbf || ch >= 0x4e00 && ch <= 0x9fff || strings.ContainsRune(" ._-", ch)) {
			return false
		}
	}
	lower := strings.ToLower(value)
	for _, private := range []string{"token", "secret", "password", "apikey"} {
		if strings.Contains(lower, private) {
			return false
		}
	}
	return true
}

func validOrdinaryConfigurationMetadata(meta *RuntimeOrdinaryTargetObservationMetadata) bool {
	switch meta.ConfigurationSourceKind {
	case "", "unknown":
		return meta.ConfigurationSourceName == "" && meta.SubscriptionURLSHA256 == ""
	case "file":
		return meta.SubscriptionURLSHA256 == "" && (meta.ConfigurationSourceName == "" || safeOrdinaryFileSourceName(meta.ConfigurationSourceName))
	case "subscription":
		return meta.ConfigurationSourceName == "" && validConfigurationRevision(meta.SubscriptionURLSHA256)
	default:
		return false
	}
}

func validateOrdinaryFacts(source RuntimeOrdinaryTargetObservationSource, facts RuntimeOrdinaryTargetObservationFacts, now int64) error {
	event := facts.Event
	p := source.Publication
	if event.OrdinaryObservation != nil || validateRuntimeTargetRawEvent(event) != nil ||
		event.OwnerEpoch != p.OwnerEpoch || event.NativeEpoch != p.NativeEpoch || event.RuleRevision != p.RuleRevision || event.ProxyRevision != p.ProxyRevision ||
		event.RuleIndexKnown && (!runtimeCatalogBoundedText(event.RuleSpace, 128) || !validConfigurationRevision(event.RuleFingerprint)) ||
		!event.RuleIndexKnown && (event.RuleFingerprint != "" || event.ResolutionKind != "unmatched" || event.RuleSpace != "" && !runtimeCatalogBoundedText(event.RuleSpace, 128)) ||
		!runtimeCatalogBoundedText(event.OriginalAdapter, 256) || !runtimeCatalogBoundedText(event.CandidateAdapter, 256) ||
		!runtimeCatalogBoundedText(event.InboundType, 128) || !runtimeCatalogBoundedText(facts.InboundID, 256) || event.IdentityOmitted ||
		event.RouteSelectionKind != "" || event.PersistentRecordID != "" || event.TemporaryRecordID != "" || event.TransferTrialIdentitySHA256 != "" ||
		event.PlanIdentity != "" || event.PlanGeneration != 0 || event.TargetScopeIdentity != "" || event.TargetScopeEpoch != 0 || event.TargetEpoch != 0 ||
		event.Transport != "tcp" && event.Transport != "udp" || event.ResolutionMode != "rule" ||
		event.ObservedUnixNS/1_000_000 > now || event.ObservedUnixNS/1_000_000 >= source.ValidUntilUnixMS ||
		event.ObservedUnixNS/1_000_000 > math.MaxInt64-routing.DefaultTargetEvidenceLimits().TTLMS ||
		event.ObservedUnixNS/1_000_000+routing.DefaultTargetEvidenceLimits().TTLMS <= now {
		return ErrRuntimeOrdinaryTargetObservation
	}
	descriptor, err := runtimeTargetDescriptor(event)
	if err != nil {
		return ErrRuntimeOrdinaryTargetObservation
	}
	if event.Transport == "tcp" {
		if facts.MatchedDatagram || facts.PeerIP != "" || facts.PeerPort != 0 {
			return ErrRuntimeOrdinaryTargetObservation
		}
		return nil
	}
	if !facts.MatchedDatagram {
		if event.Disposition == "bidirectional_datagram" || facts.PeerIP != "" || facts.PeerPort != 0 || facts.SentBytes != 0 || facts.ReceivedBytes != 0 {
			return ErrRuntimeOrdinaryTargetObservation
		}
		return nil // Association/no-reply history is not success or failure.
	}
	peer, err := netip.ParseAddr(facts.PeerIP)
	if err != nil || peer.Zone() != "" || peer.String() != facts.PeerIP || peer.IsUnspecified() || peer.IsMulticast() ||
		facts.PeerPort == 0 || facts.PeerPort != descriptor.Identity.Port || facts.SentBytes == 0 || facts.ReceivedBytes == 0 ||
		event.Disposition != "bidirectional_datagram" || descriptor.Identity.Kind != routing.TargetDomain && descriptor.Identity.Value != peer.String() ||
		descriptor.Identity.Family == routing.TargetFamilyIPv4 && !peer.Is4() || descriptor.Identity.Family == routing.TargetFamilyIPv6 && !peer.Is6() {
		return ErrRuntimeOrdinaryTargetObservation
	}
	return nil
}

func runtimeOrdinaryEvents(events []RuntimeTargetEvent) []RuntimeTargetEvent {
	var result []RuntimeTargetEvent
	for _, event := range events {
		if event.OrdinaryObservation != nil {
			result = append(result, event)
		}
	}
	return result
}

func ordinaryCleared(value *runtimeTargetLearningState, event RuntimeTargetEvent, target routing.TargetIdentity, profile string) bool {
	for _, barrier := range value.OrdinaryClearBarriers {
		if barrier.ProfileID == profile && barrier.Target == target && event.StartedUnixNS <= barrier.ClearedThroughUnixNS {
			return true
		}
	}
	return false
}

func validateRuntimeOrdinaryTargetHistory(state *stateFile, value *runtimeTargetLearningState) error {
	if len(value.OrdinaryClearBarriers) > routing.MaxTargetEvidenceEntries {
		return ErrRuntimeOrdinaryTargetObservation
	}
	seen := map[runtimeOrdinaryTargetClearBarrier]bool{}
	for _, barrier := range value.OrdinaryClearBarriers {
		if state.Profiles[barrier.ProfileID].Profile == nil || routing.ValidateTargetIdentity(barrier.Target) != nil || barrier.ClearedThroughUnixNS <= 0 || seen[barrier] {
			return ErrRuntimeOrdinaryTargetObservation
		}
		seen[barrier] = true
	}
	identities := map[string]bool{}
	for _, event := range value.RecentEvents {
		meta := event.OrdinaryObservation
		if meta == nil {
			if value.ObservationOnly {
				return ErrRuntimeOrdinaryTargetObservation
			}
			continue
		}
		copy := event
		copy.OrdinaryObservation = nil
		facts := RuntimeOrdinaryTargetObservationFacts{Event: copy, UID: meta.UID, InboundID: meta.InboundID, PeerIP: meta.PeerIP, PeerPort: meta.PeerPort,
			SentBytes: meta.SentBytes, ReceivedBytes: meta.ReceivedBytes, MatchedDatagram: meta.MatchedDatagram}
		key := meta.Source.IdentitySHA256 + "/" + event.AttemptID + "/" + event.Stage
		if state.Profiles[meta.Source.Profile.ID].Profile == nil || !validOrdinaryConfigurationMetadata(meta) || validateOrdinarySource(meta.Source) != nil ||
			meta.Source.IdentitySHA256 != ordinarySourceIdentity(meta.Source) || validateOrdinaryFacts(meta.Source, facts, event.ObservedUnixNS/1_000_000) != nil ||
			meta.DiagnosticUntilUnixMS != event.ObservedUnixNS/1_000_000+routing.DefaultTargetEvidenceLimits().TTLMS || identities[key] {
			return ErrRuntimeOrdinaryTargetObservation
		}
		identities[key] = true
		descriptor, _ := runtimeTargetDescriptor(event)
		if ordinaryCleared(value, event, descriptor.Identity, meta.Source.Profile.ID) {
			return ErrRuntimeOrdinaryTargetObservation
		}
	}
	return nil
}

func pruneRuntimeOrdinaryDeletedProfiles(state *stateFile, value *runtimeTargetLearningState) {
	kept := value.RecentEvents[:0]
	for _, event := range value.RecentEvents {
		if event.OrdinaryObservation == nil || state.Profiles[event.OrdinaryObservation.Source.Profile.ID].Profile != nil {
			kept = append(kept, event)
		}
	}
	value.RecentEvents = kept
	barriers := value.OrdinaryClearBarriers[:0]
	for _, b := range value.OrdinaryClearBarriers {
		if state.Profiles[b.ProfileID].Profile != nil {
			barriers = append(barriers, b)
		}
	}
	value.OrdinaryClearBarriers = barriers
}

// This diagnostic subject hash is a clear CAS, never a source capability.
// It includes original rows and retained clear barriers so clear/ABA cannot
// silently become valid again. A read or restart does not change this subject.
func ordinaryObservationSubject(value *runtimeTargetLearningState, profile string, target *routing.TargetIdentity) string {
	var events []RuntimeTargetEvent
	var barriers []runtimeOrdinaryTargetClearBarrier
	if value != nil {
		for _, event := range value.RecentEvents {
			if event.OrdinaryObservation == nil || event.OrdinaryObservation.Source.Profile.ID != profile {
				continue
			}
			descriptor, err := runtimeTargetDescriptor(event)
			if err == nil && (target == nil || descriptor.Identity == *target) {
				events = append(events, event)
			}
		}
		for _, b := range value.OrdinaryClearBarriers {
			if b.ProfileID == profile && (target == nil || b.Target == *target) {
				barriers = append(barriers, b)
			}
		}
	}
	b, _ := json.Marshal(struct {
		ProfileID string
		Target    *routing.TargetIdentity
		Events    []RuntimeTargetEvent
		Barriers  []runtimeOrdinaryTargetClearBarrier
	}{profile, target, events, barriers})
	return "sha256:" + sha256Hex(b)
}

// ReportRuntimeOrdinaryTargetObservations never calls a reducer, planner,
// target registration, transfer admission or permission constructor. It works
// with SmartRouting/RuntimePolicy/grants disabled over the original Native lane.
func (s *Service) ReportRuntimeOrdinaryTargetObservations(ctx context.Context, witnesses []RuntimeOrdinaryTargetObservationWitness, now time.Time) (RuntimeTargetReportResult, error) {
	if ctx == nil || ctx.Err() != nil || now.IsZero() || len(witnesses) > routing.MaxTargetEvidenceBatch {
		return RuntimeTargetReportResult{}, ErrRuntimeOrdinaryTargetObservation
	}
	store := s.stateStore()
	if !store.mu.TryLock() {
		return RuntimeTargetReportResult{}, ErrRuntimeOrdinaryObservationBusy
	}
	defer store.mu.Unlock()
	if err := store.ensureWritableLocked(); err != nil {
		return RuntimeTargetReportResult{}, err
	}
	if err := runtimeTargetClockLocked(store, now.UnixMilli()); err != nil {
		return RuntimeTargetReportResult{}, err
	}
	value := cloneRuntimeTargetLearning(store.state.RuntimeTargetLearning)
	if value == nil {
		value = &runtimeTargetLearningState{SchemaVersion: runtimeTargetStateSchema, ScopeEpoch: 1, ObservationOnly: true}
	}
	if value.Snapshot == nil && !value.ObservationOnly {
		value.ObservationOnly = true
	}
	result := RuntimeTargetReportResult{SourceStateVersion: store.versionLocked(), Receipts: []RuntimeTargetEventReceipt{}}
	type captured struct {
		w      RuntimeOrdinaryTargetObservationWitness
		source RuntimeOrdinaryTargetObservationSource
		facts  RuntimeOrdinaryTargetObservationFacts
	}
	var accepted []captured
	var counted []struct {
		index int
		event RuntimeTargetEvent
	}
	nowMS := now.UnixMilli()
	configs := make(ordinarySourceConfigCache)
	verifyConfig := func(source RuntimeOrdinaryTargetObservationSource) bool {
		return ordinarySourceConfigMatchesLocked(store, source, nowMS)
	}
	for _, w := range witnesses {
		source, facts, err := readOrdinaryWitness(w)
		if errors.Is(err, ErrRuntimeOrdinaryObservationBusy) {
			return RuntimeTargetReportResult{}, err
		}
		event := facts.Event
		receipt := RuntimeTargetEventReceipt{AttemptID: event.AttemptID, Stage: event.Stage, ProducerTargetEpoch: event.TargetEpoch, Disposition: "rejected", ReasonCode: "ordinary_source_unavailable"}
		if err != nil || !configs.accepts(source, nowMS, verifyConfig) || validateOrdinaryFacts(source, facts, nowMS) != nil {
			result.RejectedCount++
			result.Receipts = append(result.Receipts, receipt)
			continue
		}
		if result.ConfigurationRevision == "" {
			result.ConfigurationRevision = source.ConfigurationRevision
		}
		descriptor, _ := runtimeTargetDescriptor(event)
		receipt.Target = &descriptor.Identity
		if ordinaryCleared(value, event, descriptor.Identity, source.Profile.ID) {
			receipt.ReasonCode = "ordinary_history_cleared"
			result.RejectedCount++
			result.Receipts = append(result.Receipts, receipt)
			continue
		}
		// The configuration cache checked profile/content/revision and
		// issued artifact under this lock. Callers supply no origin fields.
		event.OrdinaryObservation = ordinaryMetadata(store.state.Profiles[source.Profile.ID], source, facts)
		duplicate, conflict := false, false
		for _, old := range value.RecentEvents {
			if old.OrdinaryObservation != nil && old.OrdinaryObservation.Source.IdentitySHA256 == event.OrdinaryObservation.Source.IdentitySHA256 && old.AttemptID == event.AttemptID && old.Stage == event.Stage {
				duplicate, conflict = true, !reflect.DeepEqual(old, event)
				break
			}
		}
		if duplicate {
			if err := recheckOrdinaryWitness(ctx, w, source, facts); err != nil {
				return RuntimeTargetReportResult{}, err
			}
			if conflict {
				receipt.ReasonCode = "conflicting_duplicate"
				result.RejectedCount++
			} else {
				receipt.Disposition, receipt.ReasonCode = "duplicate", "ordinary_already_recorded"
				result.DuplicateCount++
			}
			if !conflict {
				counted = append(counted, struct {
					index int
					event RuntimeTargetEvent
				}{len(result.Receipts), event})
			}
			result.Receipts = append(result.Receipts, receipt)
			continue
		}
		value.RecentEvents = append(value.RecentEvents, event)
		if len(value.RecentEvents) > runtimeTargetRecentLimit {
			value.RecentEvents = value.RecentEvents[len(value.RecentEvents)-runtimeTargetRecentLimit:]
		}
		accepted = append(accepted, captured{w, source, facts})
		counted = append(counted, struct {
			index int
			event RuntimeTargetEvent
		}{len(result.Receipts), event})
		receipt.Disposition, receipt.ReasonCode = "accepted", "ordinary_native_history_only"
		result.AcceptedCount++
		result.Receipts = append(result.Receipts, receipt)
	}
	if len(accepted) == 0 {
		return result, nil
	}
	// A legal large batch may evict an earlier duplicate or staged row from
	// the same 256-history budget. Such a row is not a durable receipt/ACK.
	for _, row := range counted {
		retained := false
		for _, current := range value.RecentEvents {
			if reflect.DeepEqual(current, row.event) {
				retained = true
				break
			}
		}
		if retained {
			continue
		}
		i := row.index
		receipt := result.Receipts[i]
		if receipt.Disposition == "accepted" {
			result.AcceptedCount--
		} else if receipt.Disposition == "duplicate" {
			result.DuplicateCount--
		} else {
			continue
		}
		result.IgnoredCount++
		result.Receipts[i].Disposition, result.Receipts[i].ReasonCode = "ignored", "ordinary_history_retention_lost"
	}
	for _, c := range accepted {
		if err := recheckOrdinaryWitness(ctx, c.w, c.source, c.facts); err != nil {
			return RuntimeTargetReportResult{}, err
		}
	}
	validation := stateFile{Profiles: store.state.Profiles, RuntimeTargetLearning: value}
	if err := validateRuntimeTargetLearningState(&validation); err != nil {
		return RuntimeTargetReportResult{}, err
	}
	if err := store.mutateAndSaveLocked(func() { store.state.RuntimeTargetLearning = value }); err != nil {
		return RuntimeTargetReportResult{}, err
	}
	for _, c := range accepted {
		if err := recheckOrdinaryWitness(ctx, c.w, c.source, c.facts); err != nil {
			return RuntimeTargetReportResult{}, err
		}
	}
	result.SourceStateVersion = store.versionLocked()
	return result, nil
}

func ordinaryEventsAt(value *runtimeTargetLearningState, profile string, target *routing.TargetIdentity, now int64) []RuntimeTargetEvent {
	var result []RuntimeTargetEvent
	if value == nil {
		return result
	}
	for _, event := range value.RecentEvents {
		meta := event.OrdinaryObservation
		if meta == nil || meta.Source.Profile.ID != profile || meta.DiagnosticUntilUnixMS <= now || event.ObservedUnixNS/1_000_000 > now {
			continue
		}
		descriptor, err := runtimeTargetDescriptor(event)
		if err != nil || target != nil && descriptor.Identity != *target || ordinaryCleared(value, event, descriptor.Identity, profile) {
			continue
		}
		result = append(result, event)
	}
	// Detach all nested metadata, UID and chain values from the durable subject.
	if len(result) != 0 {
		b, _ := json.Marshal(result)
		_ = json.Unmarshal(b, &result)
	}
	return result
}

func ordinaryRuntimeTargetReadResult(config *model.RuntimeConfig, value *runtimeTargetLearningState, now int64) RuntimeTargetReadResult {
	return RuntimeTargetReadResult{ObservationOnly: true, ObservationSourceSHA256: ordinaryObservationSubject(value, config.ProfileID, nil),
		SourceStateVersion: config.StateVersion, ConfigurationRevision: config.ConfigurationRevision, RecentEvents: ordinaryEventsAt(value, config.ProfileID, nil, now)}
}

func clearOrdinaryRuntimeTargetLocked(ctx context.Context, store *stateStore, req RuntimeTargetClearRequest) (RuntimeTargetReadResult, error) {
	if ctx.Err() != nil || req.NowUnixMS <= 0 || req.NowUnixMS > math.MaxInt64/1_000_000 || req.ExpectedScopeEpoch != 0 || req.ExpectedTargetEpoch != 0 ||
		req.ExpectedStateVersion.ValidateCommitted() != nil || req.ExpectedStateVersion != store.versionLocked() || !validConfigurationRevision(req.ExpectedObservationSourceSHA256) {
		return RuntimeTargetReadResult{}, routing.ErrTargetEvidenceFence
	}
	if err := runtimeTargetClockLocked(store, req.NowUnixMS); err != nil {
		return RuntimeTargetReadResult{}, err
	}
	config, err := runtimeTargetConfigLocked(store, req.ProfileID, req.NowUnixMS)
	value := cloneRuntimeTargetLearning(runtimeTargetCommittedLearning(store))
	if err != nil || config.ConfigurationRevision != req.ExpectedConfigurationRevision || value == nil ||
		ordinaryObservationSubject(value, req.ProfileID, &req.Target) != req.ExpectedObservationSourceSHA256 {
		return RuntimeTargetReadResult{}, routing.ErrTargetEvidenceFence
	}
	if err := clearOrdinaryTargetRows(value, req.ProfileID, req.Target, ordinaryClearThroughMS(req.NowUnixMS)); err != nil {
		return RuntimeTargetReadResult{}, err
	}
	validation := stateFile{Profiles: store.state.Profiles, RuntimeTargetLearning: value}
	if err := validateRuntimeTargetLearningState(&validation); err != nil {
		return RuntimeTargetReadResult{}, err
	}
	if err := store.mutateAndSaveLocked(func() { store.state.RuntimeTargetLearning = value }); err != nil {
		return RuntimeTargetReadResult{}, err
	}
	config.StateVersion = store.versionLocked()
	return RuntimeTargetReadResult{ObservationOnly: value.ObservationOnly, ObservationSourceSHA256: ordinaryObservationSubject(value, req.ProfileID, &req.Target),
		SourceStateVersion: config.StateVersion, ConfigurationRevision: config.ConfigurationRevision, RecentEvents: ordinaryEventsAt(value, req.ProfileID, nil, req.NowUnixMS)}, nil
}

func clearOrdinaryTargetRows(value *runtimeTargetLearningState, profile string, target routing.TargetIdentity, throughNS int64) error {
	index := -1
	for i, old := range value.OrdinaryClearBarriers {
		if old.ProfileID == profile && old.Target == target {
			index = i
			throughNS = max(throughNS, old.ClearedThroughUnixNS)
			break
		}
	}
	if index < 0 && len(value.OrdinaryClearBarriers) >= routing.MaxTargetEvidenceEntries {
		return ErrRuntimeOrdinaryTargetObservation
	}
	var kept []RuntimeTargetEvent
	for _, event := range value.RecentEvents {
		if event.OrdinaryObservation != nil && event.OrdinaryObservation.Source.Profile.ID == profile {
			descriptor, err := runtimeTargetDescriptor(event)
			if err == nil && descriptor.Identity == target {
				// Exact already-stored facts cannot reappear even if the caller
				// supplied only a millisecond clock or its clock is behind the
				// original within-millisecond Native observation.
				throughNS = max(throughNS, event.StartedUnixNS, event.ObservedUnixNS)
				continue
			}
		}
		kept = append(kept, event)
	}
	value.RecentEvents = kept
	barrier := runtimeOrdinaryTargetClearBarrier{ProfileID: profile, Target: target, ClearedThroughUnixNS: throughNS}
	if index >= 0 {
		value.OrdinaryClearBarriers[index] = barrier
	} else {
		value.OrdinaryClearBarriers = append(value.OrdinaryClearBarriers, barrier)
	}
	return nil
}

func ordinaryClearThroughMS(ms int64) int64 {
	ns := ms * 1_000_000
	if ns > math.MaxInt64-999999 {
		return math.MaxInt64
	}
	return ns + 999999 // Direct API's explicit millisecond precision is inclusive.
}

func appendOrdinaryTargetPage(page *RuntimeTargetEvidencePage, learning *runtimeTargetLearningState, selected *routing.TargetIdentity, now int64) {
	events := ordinaryEventsAt(learning, page.ProfileID, selected, now)
	if learning != nil {
		page.Retention.RawRetentionSaturated = len(learning.RecentEvents) >= runtimeTargetRecentLimit
	}
	if len(events) == 0 {
		return
	}
	counts := map[routing.TargetIdentity]uint32{}
	order := []routing.TargetIdentity{}
	for _, event := range events {
		descriptor, _ := runtimeTargetDescriptor(event)
		if page.SelectedAddress != nil && !page.SelectedAddress.Matches(descriptor.Identity) {
			continue
		}
		if counts[descriptor.Identity] == 0 {
			order = append(order, descriptor.Identity)
		}
		counts[descriptor.Identity]++
	}
	for _, target := range order {
		subject := ordinaryObservationSubject(learning, page.ProfileID, &target)
		// A zero-epoch identity groups raw rows only. It is never a lease.
		item := RuntimeTargetPageItem{ObservationOnly: true, ObservationSourceSHA256: subject,
			Lease: routing.TargetEvidenceLease{Target: target}, RetainedEventCount: counts[target]}
		if selected == nil {
			page.Items = append(page.Items, item)
			continue
		}
		page.TargetFound = true
		for _, event := range events {
			descriptor, _ := runtimeTargetDescriptor(event)
			if descriptor.Identity != target {
				continue
			}
			row := item
			copy := event
			row.RawEvent = &copy
			page.Items = append(page.Items, row)
		}
	}
}
