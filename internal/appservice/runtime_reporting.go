package appservice

import (
	"context"
	"errors"
	"fmt"
	"reflect"
	"regexp"
	"sort"
	"strings"
	"time"
	"unicode"

	"github.com/seanbao/netpilot/internal/model"
)

const maxRuntimeEvidenceBatchSize = 256

var (
	ErrRuntimeEvidenceBatchTooLarge = errors.New("runtime evidence batch exceeds limit")
	ErrRuntimeEvidenceProvenance    = errors.New("runtime evidence provenance is invalid")
	runtimeEvidenceIDPattern        = regexp.MustCompile(`^[A-Za-z0-9._:-]{1,128}$`)
	runtimeEvidenceSessionPattern   = regexp.MustCompile(`^[0-9a-f]{64}$`)
	runtimeEvidenceProducerPattern  = regexp.MustCompile(`^(rm1|ap1|mp1|sp1):([0-9a-f]{32})$`)
	runtimeEvidenceSHA256Pattern    = regexp.MustCompile(`^[0-9a-f]{64}$`)
)

func validateRuntimeEvidenceProvenance(
	provenance *model.RuntimeEvidenceProvenance,
	profileID string,
	maximumStateVersion model.StateVersion,
	allowedKinds ...model.RuntimeEvidenceProducerKind,
) error {
	if provenance == nil {
		return fmt.Errorf("%w: provenance is required", ErrRuntimeEvidenceProvenance)
	}
	if err := validateRuntimeEvidenceOwner(
		model.RuntimeEvidenceOwner{
			ProfileID:      provenance.ProfileID,
			TunnelSession:  provenance.TunnelSession,
			TunnelArtifact: provenance.TunnelArtifact,
		},
		profileID,
		maximumStateVersion,
	); err != nil {
		return err
	}
	producer := provenance.Producer
	match := runtimeEvidenceProducerPattern.FindStringSubmatch(producer.OpaqueID)
	if match == nil || strings.Trim(match[2], "0") == "" || producer.Generation == 0 {
		return fmt.Errorf("%w: producer reference is invalid", ErrRuntimeEvidenceProvenance)
	}
	expectedPrefix := map[model.RuntimeEvidenceProducerKind]string{
		model.RuntimeEvidenceProducerConnectionMonitor: "rm1",
		model.RuntimeEvidenceProducerAutomaticProbe:    "ap1",
		model.RuntimeEvidenceProducerManualProbe:       "mp1",
		model.RuntimeEvidenceProducerStartupSelfTest:   "sp1",
	}[producer.Kind]
	if expectedPrefix == "" || match[1] != expectedPrefix {
		return fmt.Errorf("%w: producer identity does not match its kind", ErrRuntimeEvidenceProvenance)
	}
	allowed := false
	for _, kind := range allowedKinds {
		if producer.Kind == kind {
			allowed = true
			break
		}
	}
	if !allowed {
		return fmt.Errorf("%w: producer kind %q is not allowed", ErrRuntimeEvidenceProvenance, producer.Kind)
	}
	return nil
}

func validateRuntimeEvidenceOwner(
	owner model.RuntimeEvidenceOwner,
	profileID string,
	maximumStateVersion model.StateVersion,
) error {
	if !validRuntimeEvidenceProfileID(profileID) || owner.ProfileID != profileID {
		return fmt.Errorf("%w: profile identity differs", ErrRuntimeEvidenceProvenance)
	}
	session := owner.TunnelSession
	if !runtimeEvidenceSessionPattern.MatchString(session.OpaqueID) ||
		strings.Trim(session.OpaqueID, "0") == "" ||
		session.Generation == 0 || session.Revision == 0 || session.UpdatedUnixMS <= 0 {
		return fmt.Errorf("%w: tunnel session is invalid", ErrRuntimeEvidenceProvenance)
	}
	artifact := owner.TunnelArtifact
	if !runtimeEvidenceSHA256Pattern.MatchString(artifact.ConfigSHA256) {
		return fmt.Errorf("%w: tunnel artifact hash is invalid", ErrRuntimeEvidenceProvenance)
	}
	if err := artifact.SourceStateVersion.ValidateCommitted(); err != nil {
		return fmt.Errorf("%w: tunnel artifact source version: %v", ErrRuntimeEvidenceProvenance, err)
	}
	if !maximumStateVersion.IsZero() && !maximumStateVersion.Covers(artifact.SourceStateVersion) {
		return fmt.Errorf("%w: tunnel artifact source is outside the current Core lineage", ErrRuntimeEvidenceProvenance)
	}
	return nil
}

func runtimeEvidenceMatchesOwner(
	provenance *model.RuntimeEvidenceProvenance,
	owner model.RuntimeEvidenceOwner,
) bool {
	return provenance != nil &&
		provenance.ProfileID == owner.ProfileID &&
		provenance.TunnelSession == owner.TunnelSession &&
		provenance.TunnelArtifact == owner.TunnelArtifact
}

func validRuntimeEvidenceProfileID(profileID string) bool {
	if profileID == "" || profileID != strings.TrimSpace(profileID) || len([]byte(profileID)) > 256 {
		return false
	}
	for _, character := range profileID {
		if unicode.IsControl(character) {
			return false
		}
	}
	return true
}

func cloneRuntimeEvidenceProvenance(
	provenance *model.RuntimeEvidenceProvenance,
) *model.RuntimeEvidenceProvenance {
	if provenance == nil {
		return nil
	}
	cloned := *provenance
	return &cloned
}

func runtimeEvidenceIdentityKey(
	provenance *model.RuntimeEvidenceProvenance,
	itemID string,
) string {
	if provenance == nil {
		return "unscoped\x00" + itemID
	}
	return strings.Join(
		[]string{
			provenance.ProfileID,
			provenance.TunnelSession.OpaqueID,
			fmt.Sprintf("%d", provenance.TunnelSession.Generation),
			fmt.Sprintf("%d", provenance.TunnelSession.Revision),
			fmt.Sprintf("%d", provenance.TunnelSession.UpdatedUnixMS),
			provenance.TunnelArtifact.ConfigSHA256,
			provenance.TunnelArtifact.SourceStateVersion.Lineage,
			fmt.Sprintf("%d", provenance.TunnelArtifact.SourceStateVersion.Generation),
			fmt.Sprintf("%t", provenance.TunnelArtifact.SmartRouting),
			provenance.Producer.OpaqueID,
			fmt.Sprintf("%d", provenance.Producer.Generation),
			string(provenance.Producer.Kind),
			itemID,
		},
		"\x00",
	)
}

func (s *Service) ReportMetricSamples(
	ctx context.Context,
	req model.ReportMetricSampleRequest,
) (*model.RuntimeConfig, error) {
	result, err := s.ReportMetricSamplesWithEvidence(ctx, req)
	if err != nil {
		return nil, err
	}
	return result.RuntimeConfig, nil
}

func (s *Service) ReportMetricSamplesWithEvidence(
	ctx context.Context,
	req model.ReportMetricSampleRequest,
) (*model.ReportMetricSamplesResult, error) {
	return s.reportMetricSamplesWithEvidenceAt(ctx, req, time.Now())
}

func (s *Service) reportMetricSamplesWithEvidenceAt(
	ctx context.Context,
	req model.ReportMetricSampleRequest,
	now time.Time,
) (*model.ReportMetricSamplesResult, error) {
	return s.reportMetricSamplesWithEvidenceAtHook(ctx, req, now, nil)
}

func (s *Service) reportMetricSamplesWithEvidenceAtHook(
	ctx context.Context,
	req model.ReportMetricSampleRequest,
	now time.Time,
	afterCapture func(),
) (*model.ReportMetricSamplesResult, error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	nowUnixSeconds := now.Unix()
	if nowUnixSeconds <= 0 {
		return nil, fmt.Errorf("metric sample: clock is invalid")
	}
	if len(req.Samples) > maxRuntimeEvidenceBatchSize {
		return nil, fmt.Errorf("%w: metric samples=%d limit=%d", ErrRuntimeEvidenceBatchTooLarge, len(req.Samples), maxRuntimeEvidenceBatchSize)
	}
	if !validRuntimeEvidenceProfileID(req.ProfileID) {
		return nil, fmt.Errorf("%w: explicit profile identity is required", ErrRuntimeEvidenceProvenance)
	}
	store := s.stateStore()
	store.mu.Lock()
	profileID := req.ProfileID
	if _, ok := store.state.Profiles[profileID]; !ok {
		store.mu.Unlock()
		return nil, fmt.Errorf("metric sample: %w: %q", ErrProfileNotFound, profileID)
	}
	if err := validateRuntimeEvidenceProvenance(
		req.Provenance,
		profileID,
		store.versionLocked(),
		model.RuntimeEvidenceProducerConnectionMonitor,
		model.RuntimeEvidenceProducerAutomaticProbe,
		model.RuntimeEvidenceProducerManualProbe,
	); err != nil {
		store.mu.Unlock()
		return nil, err
	}
	for index := range req.Samples {
		if req.Samples[index].ProfileID != profileID || req.Samples[index].Provenance != nil {
			store.mu.Unlock()
			return nil, fmt.Errorf(
				"%w: metric sample %d must match the batch profile and omit item provenance",
				ErrRuntimeEvidenceProvenance,
				index,
			)
		}
	}
	provenance := cloneRuntimeEvidenceProvenance(req.Provenance)
	if expiredCount := expiredDecisionCacheCount(store.state.DecisionCache[profileID], nowUnixSeconds); expiredCount > 0 {
		store.mu.Unlock()
		return nil, &DecisionCacheExpiryReconciliationRequiredError{
			ProfileID:             profileID,
			EvaluationUnixSeconds: nowUnixSeconds,
			ExpiredCount:          expiredCount,
		}
	}
	decisionCacheChanged := false
	acceptedCount := 0
	ignoredCount := 0
	duplicateCount := 0
	policy := runtimePolicyForProfile(store, profileID, pathsForStoredProfile(store, profileID))
	knownPaths := knownPathMap(pathsForStoredProfile(store, profileID))
	previousSamples := store.state.MetricSamples[profileID]
	nextSamples := append([]model.MetricSample(nil), previousSamples...)
	nextMetricRetentionSaturated :=
		store.state.MetricSampleRetentionSaturated[profileID]
	existingByID := make(map[string]model.MetricSample, len(nextSamples)+len(req.Samples))
	for _, sample := range nextSamples {
		if sample.ID != "" {
			existingByID[runtimeEvidenceIdentityKey(sample.Provenance, sample.ID)] = sample
		}
	}
	if policy.Enabled {
		for _, sample := range req.Samples {
			if !validRuntimeEvidenceID(sample.ID) {
				ignoredCount++
				continue
			}
			sample.Provenance = cloneRuntimeEvidenceProvenance(provenance)
			evidenceKey := runtimeEvidenceIdentityKey(sample.Provenance, sample.ID)
			if previous, exists := existingByID[evidenceKey]; exists && sample.RecordedAt == 0 {
				sample.RecordedAt = previous.RecordedAt
			}
			normalized, ok := normalizeMetricSample(sample, profileID, knownPaths, nowUnixSeconds)
			if !ok {
				ignoredCount++
				continue
			}
			evidenceKey = runtimeEvidenceIdentityKey(normalized.Provenance, normalized.ID)
			if previous, exists := existingByID[evidenceKey]; exists {
				if reflect.DeepEqual(previous, normalized) {
					duplicateCount++
				} else {
					ignoredCount++
				}
				continue
			}
			nextSamples = append(nextSamples, normalized)
			existingByID[evidenceKey] = normalized
			acceptedCount++
		}
	} else {
		ignoredCount = len(req.Samples)
	}
	if len(nextSamples) > maxMetricSamples {
		nextSamples = nextSamples[len(nextSamples)-maxMetricSamples:]
		nextMetricRetentionSaturated = true
	}
	needsMutation := acceptedCount > 0 || (!policy.Enabled && (len(previousSamples) > 0 || len(store.state.DecisionCache[profileID]) > 0))
	var err error
	if needsMutation {
		err = store.mutateAndSaveRuntimeLocked(func() {
			if !policy.Enabled {
				decisionCacheChanged = len(store.state.DecisionCache[profileID]) > 0
				store.state.DecisionCache[profileID] = nil
				store.state.MetricSamples[profileID] = nil
				delete(
					store.state.MetricSampleRetentionSaturated,
					profileID,
				)
				return
			}
			previousCaches := cloneDecisionCaches(store.state.DecisionCache[profileID])
			store.state.MetricSamples[profileID] = nextSamples
			if nextMetricRetentionSaturated {
				store.state.MetricSampleRetentionSaturated[profileID] = true
			} else {
				delete(
					store.state.MetricSampleRetentionSaturated,
					profileID,
				)
			}
			s.rebuildDecisionCachesLockedAt(store, profileID, nowUnixSeconds)
			changes := decisionCacheRuntimeChanges(previousCaches, store.state.DecisionCache[profileID])
			decisionCacheChanged = len(changes) > 0
			for _, change := range changes {
				change.CreatedAt = nowUnixSeconds
				appendRuntimeChangeLockedAt(store, profileID, change, nowUnixSeconds)
			}
		})
	}
	if err == nil && decisionCacheChanged {
		// DecisionCache remains durable learning/explanation state and OP133 must
		// observe its exact Core generation. It is no longer executable YAML state,
		// so this durability barrier never sets ExecutableRouteChanged or triggers
		// an Android Reload consequence.
		err = store.flushPendingRuntimeSaveLocked()
	}
	configRequest := runtimeConfigRequestForReport(profileID, req.MaxObservations, req.MaxMetricSamples)
	var snapshot runtimeConfigSnapshot
	if err == nil {
		snapshot, err = captureRuntimeConfigSnapshotLocked(store, configRequest)
	}
	store.mu.Unlock()
	if err != nil {
		return nil, err
	}
	if afterCapture != nil {
		afterCapture()
	}
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	config := projectRuntimeConfigSnapshot(snapshot)
	return &model.ReportMetricSamplesResult{
		EvidenceBatchID:        req.EvidenceBatchID,
		Provenance:             cloneRuntimeEvidenceProvenance(provenance),
		RuntimeConfig:          config,
		ExecutableRouteChanged: false,
		CommittedStateVersion:  snapshot.stateVersion,
		CommittedUnixSeconds:   0,
		NextDecisionExpiryUnixSeconds: nextDecisionExpiryAt(
			config.DecisionCache,
			nowUnixSeconds,
		),
		AcceptedCount:  acceptedCount,
		IgnoredCount:   ignoredCount,
		DuplicateCount: duplicateCount,
	}, nil
}

func (s *Service) ReportRuntimeObservations(ctx context.Context, req model.ReportRuntimeObservationRequest) (*model.RuntimeConfig, error) {
	// This convenience method promises a complete RuntimeConfig. The explicit
	// receipt-only option belongs to ReportRuntimeObservationsWithEvidence.
	req.ReceiptOnly = false
	result, err := s.ReportRuntimeObservationsWithEvidence(ctx, req)
	if err != nil {
		return nil, err
	}
	return result.RuntimeConfig, nil
}

func (s *Service) ReportRuntimeObservationsWithEvidence(ctx context.Context, req model.ReportRuntimeObservationRequest) (*model.ReportRuntimeObservationsResult, error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	if len(req.Observations) > maxRuntimeEvidenceBatchSize {
		return nil, fmt.Errorf("%w: runtime observations=%d limit=%d", ErrRuntimeEvidenceBatchTooLarge, len(req.Observations), maxRuntimeEvidenceBatchSize)
	}
	if !validRuntimeEvidenceProfileID(req.ProfileID) {
		return nil, fmt.Errorf("%w: explicit profile identity is required", ErrRuntimeEvidenceProvenance)
	}
	store := s.stateStore()
	store.mu.Lock()
	profileID := req.ProfileID
	if _, ok := store.state.Profiles[profileID]; !ok {
		store.mu.Unlock()
		return nil, fmt.Errorf("runtime observation: %w: %q", ErrProfileNotFound, profileID)
	}
	if err := validateRuntimeEvidenceProvenance(
		req.Provenance,
		profileID,
		store.versionLocked(),
		model.RuntimeEvidenceProducerConnectionMonitor,
	); err != nil {
		store.mu.Unlock()
		return nil, err
	}
	for index := range req.Observations {
		if req.Observations[index].ProfileID != profileID ||
			req.Observations[index].Provenance != nil {
			store.mu.Unlock()
			return nil, fmt.Errorf(
				"%w: runtime observation %d must match the batch profile and omit item provenance",
				ErrRuntimeEvidenceProvenance,
				index,
			)
		}
	}
	provenance := cloneRuntimeEvidenceProvenance(req.Provenance)
	if err := store.ensureWritableLocked(); err != nil {
		store.mu.Unlock()
		return nil, err
	}
	observedNow := time.Now()
	now := observedNow.Unix()
	history := runtimeObservationUpserts{base: store.state.Observations[profileID], batch: req.Observations}
	// All batch-level validation precedes this point. The process-local view
	// settles even if a durable write fails, and normalized rows own their
	// nested fields. Update it under the store lock without copying every flow.
	live := store.liveRuntimeObservationsLocked(profileID)
	logLevel := defaultRuntimeLogLevel
	if policy, ok := store.state.RuntimePolicy[profileID]; ok {
		logLevel = normalizeRuntimeLogLevel(policy.LogLevel)
	}
	acceptedCount := 0
	ignoredCount := 0
	duplicateCount := 0
	historyChanged := false
	for _, observation := range req.Observations {
		if !validRuntimeEvidenceID(observation.ID) {
			ignoredCount++
			continue
		}
		observation.Provenance = cloneRuntimeEvidenceProvenance(provenance)
		evidenceKey := runtimeEvidenceIdentityKey(observation.Provenance, observation.ID)
		livePrevious, exists := live[evidenceKey]
		previous := livePrevious.observation
		if !exists {
			previous, exists = history.lookup(evidenceKey)
		}
		normalized, ok := normalizeRuntimeObservation(observation, previous, exists, profileID, now)
		if !ok {
			ignoredCount++
			continue
		}
		if normalized.State != "closed" {
			if current, exists := live[evidenceKey]; exists && reflect.DeepEqual(current.observation, normalized) {
				duplicateCount++
				continue
			}
			live[evidenceKey] = processRuntimeObservation{observation: normalized, seenAt: now}
			acceptedCount++
			continue
		}

		processPrevious, hadProcessObservation := live[evidenceKey]
		processChanged := !hadProcessObservation ||
			!reflect.DeepEqual(processPrevious.observation, normalized)
		if processChanged {
			live[evidenceKey] = processRuntimeObservation{observation: normalized, seenAt: now}
		}
		stored, wasStored := history.lookup(evidenceKey)
		durableChanged := false
		// Every close belongs in the bounded process-local view. Durable history is
		// governed only by the logging policy, even when an upstream keyed buffer
		// coalesced away the active event and Core first observes the close.
		if shouldRetainRuntimeObservationHistory(logLevel, normalized) {
			if !wasStored || !reflect.DeepEqual(stored, normalized) {
				history.upsertRuntimeObservation(evidenceKey, normalized)
				historyChanged = true
				durableChanged = true
			}
		} else if wasStored {
			history.remove(evidenceKey)
			historyChanged = true
			durableChanged = true
		}
		if !processChanged && !durableChanged {
			duplicateCount++
			continue
		}
		acceptedCount++
	}
	compactLiveRuntimeObservations(live, now)
	if len(live) == 0 {
		delete(store.liveObservations, profileID)
	}
	var err error
	if historyChanged || len(history.base) > maxObservations {
		nextObservations := history.ordered()
		if len(nextObservations) > maxObservations {
			nextObservations = nextObservations[len(nextObservations)-maxObservations:]
		}
		err = store.mutateAndSaveRuntimeLocked(func() {
			store.state.Observations[profileID] = nextObservations
		})
	}
	// This uses only process-local windows plus an independently committed
	// native admission. A history write failure grants no execution authority.
	reconcileRuntimeTargetTransfersLocked(store, profileID, observedNow.UnixMilli())
	if err == nil {
		err = commitRuntimeTransferSamplesLocked(store, observedNow.UnixMilli())
	}
	configRequest := runtimeConfigRequestForReport(profileID, req.MaxObservations, req.MaxMetricSamples)
	var snapshot runtimeConfigSnapshot
	var receipt *model.RuntimeObservationReportReceipt
	if err == nil {
		if req.ReceiptOnly {
			// versionLocked is the committed baseline even when a batched runtime
			// save remains pending. Keep the exact same linearization as the full
			// response without cloning history or preparing a discarded query.
			if store.runtimeSavePending && store.runtimeSaveBaseline == nil {
				err = errors.New("runtime config: pending runtime baseline is missing")
			} else {
				receipt = &model.RuntimeObservationReportReceipt{
					ProfileID: profileID, CommittedStateVersion: store.versionLocked(),
				}
			}
		} else {
			snapshot, err = captureRuntimeConfigSnapshotLocked(store, configRequest)
		}
	}
	store.mu.Unlock()
	if err != nil {
		return nil, err
	}
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	result := &model.ReportRuntimeObservationsResult{
		EvidenceBatchID: req.EvidenceBatchID,
		Provenance:      cloneRuntimeEvidenceProvenance(provenance),
		Receipt:         receipt,
		AcceptedCount:   acceptedCount,
		IgnoredCount:    ignoredCount,
		DuplicateCount:  duplicateCount,
	}
	if !req.ReceiptOnly {
		result.RuntimeConfig = projectRuntimeConfigSnapshot(snapshot)
	}
	return result, nil
}

func compactLiveRuntimeObservations(
	observations map[string]processRuntimeObservation,
	nowUnixSeconds int64,
) map[string]processRuntimeObservation {
	for id, observation := range observations {
		if runtimeObservationIsExpired(observation, nowUnixSeconds) {
			delete(observations, id)
		}
	}
	if len(observations) <= maxLiveRuntimeObservations {
		return observations
	}
	type receivedObservation struct {
		id     string
		seenAt int64
	}
	ordered := make([]receivedObservation, 0, len(observations))
	for id, observation := range observations {
		ordered = append(ordered, receivedObservation{id: id, seenAt: observation.seenAt})
	}
	sort.Slice(ordered, func(left, right int) bool {
		if ordered[left].seenAt != ordered[right].seenAt {
			return ordered[left].seenAt < ordered[right].seenAt
		}
		return ordered[left].id < ordered[right].id
	})
	for _, observation := range ordered[:len(ordered)-maxLiveRuntimeObservations] {
		delete(observations, observation.id)
	}
	return observations
}

func shouldRetainRuntimeObservationHistory(logLevel string, observation model.RuntimeObservation) bool {
	if observation.State != "closed" {
		return false
	}
	switch normalizeRuntimeLogLevel(logLevel) {
	case "debug", "info":
		return true
	default:
		return observation.Suspect || strings.TrimSpace(observation.Reason) != ""
	}
}

func runtimeConfigRequestForReport(profileID string, maxObservations int, maxMetricSamples int) model.ListRuntimeConfigRequest {
	return model.ListRuntimeConfigRequest{
		ProfileID:        profileID,
		MaxObservations:  maxObservations,
		MaxMetricSamples: maxMetricSamples,
	}
}

func validRuntimeEvidenceID(value string) bool {
	return runtimeEvidenceIDPattern.MatchString(value)
}

func normalizeRuntimeObservation(
	observation model.RuntimeObservation,
	previous model.RuntimeObservation,
	hasPrevious bool,
	profileID string,
	now int64,
) (model.RuntimeObservation, bool) {
	if !validRuntimeEvidenceID(observation.ID) ||
		(observation.ProfileID != "" && observation.ProfileID != profileID) ||
		observation.UploadBytes < 0 || observation.DownloadBytes < 0 ||
		observation.CreatedAt < 0 || observation.ObservedAt < 0 || observation.ClosedAt < 0 {
		return model.RuntimeObservation{}, false
	}
	for _, value := range []string{
		observation.State,
		observation.Network,
		observation.Host,
		observation.Destination,
		observation.Rule,
		observation.Outbound,
		observation.OutboundType,
		observation.Reason,
	} {
		if strings.TrimSpace(value) != value || len(value) > 2048 {
			return model.RuntimeObservation{}, false
		}
	}
	if len(observation.Chain) > 64 {
		return model.RuntimeObservation{}, false
	}
	for _, value := range observation.Chain {
		if strings.TrimSpace(value) == "" || strings.TrimSpace(value) != value || len(value) > 512 {
			return model.RuntimeObservation{}, false
		}
	}
	observation.ProfileID = profileID
	observation.State = strings.ToLower(observation.State)
	observation.Network = strings.ToLower(observation.Network)
	switch observation.RouteSource {
	case model.RuntimeRouteSourceYAML, model.RuntimeRouteSourceNetPilot:
	default:
		observation.RouteSource = ""
	}
	if observation.RouteSource == "" || len(observation.RouteOriginalAdapter) > 512 ||
		strings.TrimSpace(observation.RouteOriginalAdapter) != observation.RouteOriginalAdapter {
		observation.RouteOriginalAdapter = ""
	}
	if observation.RouteOriginalAdapter == "" || len(observation.RouteOriginalLeaf) > 512 ||
		strings.TrimSpace(observation.RouteOriginalLeaf) != observation.RouteOriginalLeaf {
		observation.RouteOriginalLeaf = ""
	}
	if observation.RouteSource != model.RuntimeRouteSourceNetPilot || observation.RouteOriginalAdapter == "" {
		observation.RouteChangeReason, observation.RouteGrantSHA256 = "", ""
	}
	if !strings.HasPrefix(observation.RouteGrantSHA256, "sha256:") ||
		!runtimeEvidenceSHA256Pattern.MatchString(strings.TrimPrefix(observation.RouteGrantSHA256, "sha256:")) {
		observation.RouteGrantSHA256 = ""
	}
	switch observation.RouteChangeReason {
	case model.RuntimeRouteFallback, model.RuntimeRouteTransferComparison, model.RuntimeRouteTrial:
	default:
		observation.RouteChangeReason = ""
	}
	switch observation.Network {
	case "", "tcp", "udp":
	default:
		return model.RuntimeObservation{}, false
	}
	if observation.State == "" {
		observation.State = "closed"
	}
	switch observation.State {
	case "new", "active", "closed":
	default:
		return model.RuntimeObservation{}, false
	}
	if hasPrevious {
		observation = mergeRuntimeObservation(previous, observation)
	} else if observation.DownloadBytes > 0 && provisionalNoReply(observation.Reason) {
		observation.Suspect, observation.Reason = false, ""
	}
	if observation.ObservedAt == 0 {
		observation.ObservedAt = firstNonZeroInt64(observation.ClosedAt, observation.CreatedAt, now)
	}
	if observation.State == "closed" && observation.ClosedAt == 0 {
		observation.ClosedAt = now
	}
	if hasPrevious && runtimeObservationRegresses(previous, observation) {
		return model.RuntimeObservation{}, false
	}
	if model.ValidateRuntimeTransfer(observation) != nil || (hasPrevious && runtimeTransferRegresses(previous, observation)) {
		return model.RuntimeObservation{}, false
	}
	// Failure classification belongs to the platform observer. Core cannot tell
	// a network failure from an intentional stop/reload that closes an active
	// connection with upload but no download, so it must not infer Suspect from
	// byte counters alone.
	// Runtime observations outlive the reporting call in either the process-local
	// realtime window or durable history. Detach mutable nested fields at
	// this ownership boundary so callers cannot mutate Core state after return.
	observation.Chain = append([]string(nil), observation.Chain...)
	observation.Provenance = cloneRuntimeEvidenceProvenance(observation.Provenance)
	observation.Transfer = model.CloneRuntimeTransferObservation(observation.Transfer)
	return observation, true
}

func runtimeObservationRegresses(previous model.RuntimeObservation, next model.RuntimeObservation) bool {
	return runtimeObservationLifecycleRank(next.State) < runtimeObservationLifecycleRank(previous.State) ||
		(previous.CreatedAt != 0 && next.CreatedAt != 0 && next.CreatedAt != previous.CreatedAt) ||
		(previous.Network != "" && next.Network != previous.Network) ||
		next.ObservedAt < previous.ObservedAt ||
		(previous.State == "closed" && next.State == "closed" &&
			previous.ClosedAt != 0 && next.ClosedAt != 0 && next.ClosedAt < previous.ClosedAt) ||
		next.UploadBytes < previous.UploadBytes ||
		next.DownloadBytes < previous.DownloadBytes
}

func runtimeObservationLifecycleRank(state string) int {
	switch strings.ToLower(strings.TrimSpace(state)) {
	case "new":
		return 1
	case "active":
		return 2
	case "closed":
		return 3
	default:
		return 0
	}
}

// Replacements move to the tail with their merged payload. Keep the original
// slice immutable for rollback and compact superseded positions once per batch.
type runtimeObservationUpserts struct {
	base, appended []model.RuntimeObservation
	batch          []model.RuntimeObservation
	byID           map[string]int
	removed        map[int]bool
	reported       map[string]model.RuntimeObservation
}

func (h *runtimeObservationUpserts) index() {
	if h.byID != nil {
		return
	}
	// A small report can arrive against a full retained history. Only rows
	// with an incoming ID can match, even across different producer epochs.
	var wanted map[string]bool
	if h.batch != nil {
		wanted = make(map[string]bool, len(h.batch))
		for i := range h.batch {
			wanted[h.batch[i].ID] = true
		}
	}
	h.byID = make(map[string]int)
	for i := range h.base {
		row := &h.base[i]
		if row.ID == "" || (wanted != nil && !wanted[row.ID]) {
			continue
		}
		h.byID[runtimeEvidenceIdentityKey(row.Provenance, row.ID)] = i
	}
}

func (h *runtimeObservationUpserts) row(index int) model.RuntimeObservation {
	if index < len(h.base) {
		return h.base[index]
	}
	return h.appended[index-len(h.base)]
}

func (h *runtimeObservationUpserts) lookup(key string) (model.RuntimeObservation, bool) {
	// A repeated input in this report compares against the preceding
	// normalized input, including when persistence retained extra fields.
	if row, exists := h.reported[key]; exists {
		return row, true
	}
	h.index()
	index, exists := h.byID[key]
	if !exists {
		return model.RuntimeObservation{}, false
	}
	return h.row(index), true
}

func (h *runtimeObservationUpserts) remove(key string) {
	if h.removed == nil {
		h.removed = make(map[int]bool)
	}
	h.removed[h.byID[key]] = true
	delete(h.byID, key)
	delete(h.reported, key)
}

func (h *runtimeObservationUpserts) upsertRuntimeObservation(key string, next model.RuntimeObservation) {
	merged := next
	if next.ID != "" {
		h.index()
		if index, exists := h.byID[key]; exists {
			merged = mergeRuntimeObservation(h.row(index), next)
			h.remove(key)
		}
		h.byID[key] = len(h.base) + len(h.appended)
		if h.reported == nil {
			h.reported = make(map[string]model.RuntimeObservation)
		}
		h.reported[key] = next
	}
	h.appended = append(h.appended, merged)
}

func (h *runtimeObservationUpserts) ordered() []model.RuntimeObservation {
	var result []model.RuntimeObservation
	if count := len(h.base) + len(h.appended) - len(h.removed); count > 0 {
		result = make([]model.RuntimeObservation, 0, count)
	}
	for index, row := range h.base {
		if !h.removed[index] {
			result = append(result, row)
		}
	}
	for index, row := range h.appended {
		if !h.removed[len(h.base)+index] {
			result = append(result, row)
		}
	}
	return result
}

func mergeRuntimeObservation(previous model.RuntimeObservation, next model.RuntimeObservation) model.RuntimeObservation {
	if next.Transfer == nil {
		// Keep the last known windows and their original timestamps. Missing
		// telemetry supplies neither zero progress nor a refreshed measurement.
		next.Transfer = model.CloneRuntimeTransferObservation(previous.Transfer)
	}
	if next.Provenance == nil {
		next.Provenance = cloneRuntimeEvidenceProvenance(previous.Provenance)
	}
	if next.ProfileID == "" {
		next.ProfileID = previous.ProfileID
	}
	if next.State == "" {
		next.State = previous.State
	}
	if next.Network == "" {
		next.Network = previous.Network
	}
	if next.Host == "" {
		next.Host = previous.Host
	}
	if next.Destination == "" {
		next.Destination = previous.Destination
	}
	if next.Rule == "" {
		next.Rule = previous.Rule
	}
	if next.Outbound == "" {
		next.Outbound = previous.Outbound
	}
	if next.OutboundType == "" {
		next.OutboundType = previous.OutboundType
	}
	if len(next.Chain) == 0 {
		next.Chain = previous.Chain
	}
	if next.CreatedAt == 0 {
		next.CreatedAt = previous.CreatedAt
	}
	if next.ObservedAt == 0 {
		next.ObservedAt = firstNonZeroInt64(previous.ObservedAt, previous.ClosedAt, previous.CreatedAt)
	}
	if next.ClosedAt == 0 && next.State == "closed" {
		next.ClosedAt = previous.ClosedAt
	}
	// An early no-reply observation is provisional. A later positive read
	// on this exact connection supersedes it, as does a platform-reported
	// clean Close during cancellation or shutdown.
	// Never clear independent failures or a recorded fallback on that basis.
	if provisionalNoReply(previous.Reason) && (next.DownloadBytes > 0 || next.State == "closed" && !next.Suspect) {
		previous.Suspect, previous.Reason = false, ""
	}
	if provisionalNoReply(next.Reason) && (next.DownloadBytes > 0 || previous.Suspect && previous.Reason != "" && !provisionalNoReply(previous.Reason)) {
		next.Suspect, next.Reason = false, ""
	}
	next.Suspect = next.Suspect || previous.Suspect
	if next.Reason == "" {
		next.Reason = previous.Reason
	}
	return next
}

func provisionalNoReply(reason string) bool {
	switch strings.TrimSpace(reason) {
	case "active_without_downstream_traffic", "closed_without_downstream_traffic", "closed without downstream traffic", "sustained_without_downstream_traffic":
		return true
	}
	return false
}
