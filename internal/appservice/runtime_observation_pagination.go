package appservice

import (
	"context"
	"errors"
	"fmt"
	"reflect"
	"sort"
	"time"

	"github.com/seanbao/netpilot/internal/model"
)

const (
	DefaultRuntimeObservationPageSize   uint32 = 32
	MaxRuntimeObservationPageSize       uint32 = 32
	MaxRuntimeObservationPageTokenBytes        = maxRuntimePageTokenBytes
)

var (
	ErrRuntimeObservationPageRequest = errors.New(
		"runtime observation page selector is invalid",
	)
	ErrRuntimeObservationPageSize = errors.New(
		"runtime observation page size exceeds the supported maximum",
	)
	ErrRuntimeObservationPageToken = errors.New(
		"runtime observation continuation token is invalid or expired",
	)
	ErrRuntimeObservationOwner = errors.New(
		"runtime observation owner is invalid",
	)
	ErrRuntimeObservationOwnerStateVersion = errors.New(
		"runtime observation owner is outside the current Core state",
	)
	ErrRuntimeObservationMinimumStateVersion = errors.New(
		"runtime observation snapshot does not cover the minimum state version",
	)
	ErrRuntimeObservationSnapshotInvalid = errors.New(
		"runtime observation snapshot is inconsistent",
	)
	ErrRuntimeObservationSnapshotCapacity = errors.New(
		"runtime observation snapshot capacity is exhausted",
	)
	ErrRuntimeObservationSnapshotTooLarge = errors.New(
		"runtime observation snapshot exceeds its retention bound",
	)
)

type runtimeObservationSnapshot struct {
	owner                    model.RuntimeEvidenceOwner
	observations             []model.RuntimeObservation
	sourceTotal              int
	stateVersion             model.StateVersion
	minimumVersion           *model.StateVersion
	sourceRetentionSaturated bool
}

var runtimeObservationPageStoreSpec = runtimePageStoreSpec{
	kind:           runtimePageKindObservation,
	snapshotPrefix: "ros1_",
	cursorPrefix:   "roc1_",
	tokenError:     ErrRuntimeObservationPageToken,
	capacityError:  ErrRuntimeObservationSnapshotCapacity,
	tooLargeError:  ErrRuntimeObservationSnapshotTooLarge,
}

// ListRuntimeObservationPage freezes a complete exact-owner observation
// projection on the first request. Continuations never re-read mutable durable
// state or process-local live connections.
func (s *Service) ListRuntimeObservationPage(
	ctx context.Context,
	request model.RuntimeObservationPageRequest,
	now time.Time,
) (*model.RuntimeObservationPage, error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	if now.IsZero() {
		now = time.Now()
	}
	if now.UnixMilli() <= 0 {
		return nil, ErrRuntimeObservationSnapshotInvalid
	}

	if request.PageToken != "" {
		if request.Owner != nil ||
			request.PageSize != 0 ||
			request.MinimumStateVersion != nil {
			return nil, ErrRuntimeObservationPageRequest
		}
		window, err := s.runtimePages.continuationPage(
			runtimeObservationPageStoreSpec,
			request.PageToken,
			now,
		)
		if err != nil {
			return nil, err
		}
		return runtimeObservationPageFromWindow(window)
	}
	if request.Owner == nil {
		return nil, ErrRuntimeObservationPageRequest
	}
	if request.PageSize > MaxRuntimeObservationPageSize {
		return nil, ErrRuntimeObservationPageSize
	}
	if request.MinimumStateVersion != nil {
		if err := request.MinimumStateVersion.ValidateCommitted(); err != nil {
			return nil, fmt.Errorf(
				"%w: %v",
				ErrRuntimeObservationMinimumStateVersion,
				err,
			)
		}
	}
	pageSize := int(request.PageSize)
	if pageSize == 0 {
		pageSize = int(DefaultRuntimeObservationPageSize)
	}

	owner := *request.Owner
	if err := validateRuntimeEvidenceOwner(
		owner,
		owner.ProfileID,
		model.StateVersion{},
	); err != nil {
		return nil, fmt.Errorf("%w: %v", ErrRuntimeObservationOwner, err)
	}
	store := s.stateStore()
	store.mu.Lock()
	snapshot, err := captureRuntimeConfigSnapshotAtLocked(
		store,
		model.ListRuntimeConfigRequest{ProfileID: owner.ProfileID},
		now,
	)
	store.mu.Unlock()
	if err != nil {
		return nil, err
	}
	if err := ctx.Err(); err != nil {
		return nil, err
	}

	config := projectRuntimeConfigSnapshot(
		snapshot,
		model.ListRuntimeConfigRequest{ProfileID: owner.ProfileID},
	)
	if err := validateRuntimeEvidenceOwner(
		owner,
		config.ProfileID,
		config.StateVersion,
	); err != nil {
		return nil, fmt.Errorf(
			"%w: %v",
			ErrRuntimeObservationOwnerStateVersion,
			err,
		)
	}
	if request.MinimumStateVersion != nil &&
		!config.StateVersion.Covers(*request.MinimumStateVersion) {
		return nil, ErrRuntimeObservationMinimumStateVersion
	}

	matched := make([]model.RuntimeObservation, 0, len(config.Observations))
	identities := make(map[string]struct{}, len(config.Observations))
	for index, observation := range config.Observations {
		if !runtimeEvidenceMatchesOwner(observation.Provenance, owner) {
			continue
		}
		if err := validateRuntimeObservationSnapshotRecord(
			observation,
			owner,
			config.StateVersion,
			now.Unix(),
		); err != nil {
			return nil, fmt.Errorf(
				"%w: record %d: %v",
				ErrRuntimeObservationSnapshotInvalid,
				index,
				err,
			)
		}
		identity := runtimeEvidenceIdentityKey(observation.Provenance, observation.ID)
		if _, duplicate := identities[identity]; duplicate {
			return nil, fmt.Errorf(
				"%w: duplicate exact-owner record",
				ErrRuntimeObservationSnapshotInvalid,
			)
		}
		identities[identity] = struct{}{}
		matched = append(matched, cloneRuntimeObservationForPage(observation))
	}
	sortRuntimeObservationPageRecords(matched)
	retainedBytes := runtimeObservationSnapshotBytes(matched)

	frozen := &runtimeObservationSnapshot{
		owner:        owner,
		observations: matched,
		sourceTotal:  len(config.Observations),
		stateVersion: config.StateVersion,
		minimumVersion: cloneRuntimeObservationMinimum(
			request.MinimumStateVersion,
		),
		sourceRetentionSaturated: snapshot.observationRetentionSaturated,
	}
	window, err := s.runtimePages.firstPage(
		runtimeObservationPageStoreSpec,
		&runtimePageSnapshot{
			kind:          runtimePageKindObservation,
			pageSize:      pageSize,
			recordCount:   len(matched),
			retainedBytes: retainedBytes,
			payload:       frozen,
		},
		now,
	)
	if err != nil {
		return nil, err
	}
	return runtimeObservationPageFromWindow(window)
}

func validateRuntimeObservationSnapshotRecord(
	observation model.RuntimeObservation,
	owner model.RuntimeEvidenceOwner,
	maximumStateVersion model.StateVersion,
	nowUnixSeconds int64,
) error {
	if err := validateRuntimeEvidenceProvenance(
		observation.Provenance,
		owner.ProfileID,
		maximumStateVersion,
		model.RuntimeEvidenceProducerConnectionMonitor,
		model.RuntimeEvidenceProducerAutomaticProbe,
		model.RuntimeEvidenceProducerManualProbe,
		model.RuntimeEvidenceProducerStartupSelfTest,
	); err != nil {
		return err
	}
	normalized, valid := normalizeRuntimeObservation(
		observation,
		model.RuntimeObservation{},
		false,
		owner.ProfileID,
		nowUnixSeconds,
	)
	if !valid || !reflect.DeepEqual(normalized, observation) {
		return errors.New("runtime observation is not canonical")
	}
	return nil
}

func sortRuntimeObservationPageRecords(observations []model.RuntimeObservation) {
	sort.SliceStable(observations, func(left, right int) bool {
		if observations[left].ObservedAt != observations[right].ObservedAt {
			return observations[left].ObservedAt > observations[right].ObservedAt
		}
		if observations[left].CreatedAt != observations[right].CreatedAt {
			return observations[left].CreatedAt > observations[right].CreatedAt
		}
		if observations[left].ID != observations[right].ID {
			return observations[left].ID < observations[right].ID
		}
		leftProducer := observations[left].Provenance.Producer
		rightProducer := observations[right].Provenance.Producer
		if leftProducer.OpaqueID != rightProducer.OpaqueID {
			return leftProducer.OpaqueID < rightProducer.OpaqueID
		}
		if leftProducer.Generation != rightProducer.Generation {
			return leftProducer.Generation < rightProducer.Generation
		}
		return leftProducer.Kind < rightProducer.Kind
	})
}

func runtimeObservationSnapshotBytes(
	observations []model.RuntimeObservation,
) int {
	total := 0
	for _, observation := range observations {
		// Include fixed bookkeeping and slice/string header slack in addition to
		// payload bytes so the bound remains conservative for in-memory retention.
		total += 512 +
			len(observation.ID) +
			len(observation.ProfileID) +
			len(observation.State) +
			len(observation.Host) +
			len(observation.Destination) +
			len(observation.Rule) +
			len(observation.Outbound) +
			len(observation.OutboundType) +
			len(observation.Reason)
		for _, chain := range observation.Chain {
			total += 32 + len(chain)
		}
		if transfer := observation.Transfer; transfer != nil {
			total += 128 + len(transfer.AttemptID) + len(transfer.NativeOwnerEpoch) + 128*len(transfer.Windows)
		}
		if provenance := observation.Provenance; provenance != nil {
			total += 256 +
				len(provenance.ProfileID) +
				len(provenance.TunnelSession.OpaqueID) +
				len(provenance.TunnelArtifact.ConfigSHA256) +
				len(provenance.TunnelArtifact.SourceStateVersion.Lineage) +
				len(provenance.Producer.OpaqueID) +
				len(provenance.Producer.Kind)
		}
	}
	return total
}

func runtimeObservationPageFromWindow(
	window runtimePageWindow,
) (*model.RuntimeObservationPage, error) {
	snapshot, ok := window.snapshot.payload.(*runtimeObservationSnapshot)
	if !ok || snapshot == nil ||
		window.start < 0 ||
		window.end < window.start ||
		window.end > len(snapshot.observations) {
		return nil, ErrRuntimeObservationSnapshotInvalid
	}
	observations := make(
		[]model.RuntimeObservation,
		0,
		window.end-window.start,
	)
	for _, observation := range snapshot.observations[window.start:window.end] {
		observations = append(observations, cloneRuntimeObservationForPage(observation))
	}
	return &model.RuntimeObservationPage{
		Owner:                    snapshot.owner,
		Observations:             observations,
		SourceTotal:              snapshot.sourceTotal,
		MatchedTotal:             len(snapshot.observations),
		NextPageToken:            window.nextPageToken,
		StateVersion:             snapshot.stateVersion,
		SnapshotID:               window.snapshot.id,
		SnapshotUnixMS:           window.snapshot.snapshotUnixMS,
		SourceRetentionSaturated: snapshot.sourceRetentionSaturated,
	}, nil
}

func cloneRuntimeObservationForPage(
	observation model.RuntimeObservation,
) model.RuntimeObservation {
	observation.Chain = append([]string(nil), observation.Chain...)
	observation.Provenance = cloneRuntimeEvidenceProvenance(observation.Provenance)
	observation.Transfer = model.CloneRuntimeTransferObservation(observation.Transfer)
	return observation
}

func cloneRuntimeObservationMinimum(
	version *model.StateVersion,
) *model.StateVersion {
	if version == nil {
		return nil
	}
	cloned := *version
	return &cloned
}
