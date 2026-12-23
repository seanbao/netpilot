package netpilot

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"reflect"
	"sync"
	"time"

	"github.com/seanbao/netpilot/internal/appservice"
	native "github.com/seanbao/netpilot/mobile/mihomo"
)

// The same binary Core composition owns this holder and terminal-report lane.
// There is no serialized installer, caller epoch, requested active bit or
// adapter name. Every publication consumes Core's full opaque collection.
type temporaryTargetScopedController struct {
	schedule              scopedLeaseSchedule
	mu                    sync.Mutex
	service               *appservice.Service
	owned                 *native.TemporaryTargetScopedExecutionCollection
	profile               string
	observationSequence   uint64
	observationRetryUntil time.Time
}

var productionTemporaryTargets temporaryTargetScopedController

// This is failure-location evidence only. A lower source may return
// DeadlineExceeded on contention while this original context is still live.
// It does not classify the underlying failure as elapsed time or retryable.
type temporaryTargetScopedRefreshStageError struct {
	stage           string
	cause           error
	causeClass      string
	contextErr      error
	deadlinePresent bool
	deadlineValid   bool
}

func (e *temporaryTargetScopedRefreshStageError) Error() string {
	return fmt.Sprintf("temporary target scoped refresh stage=%s cause=%s ctx_err=%s deadline_present=%t deadline_valid=%t",
		e.stage, e.causeClass, temporaryTargetScopedRefreshErrorClass(e.contextErr), e.deadlinePresent, e.deadlineValid)
}

func (e *temporaryTargetScopedRefreshStageError) Unwrap() error { return e.cause }

func temporaryTargetScopedRefreshErrorClass(err error) string {
	switch {
	case err == nil:
		return "none"
	case errors.Is(err, context.DeadlineExceeded):
		return "deadline_exceeded"
	case errors.Is(err, context.Canceled):
		return "canceled"
	case errors.Is(err, appservice.ErrRuntimeTemporaryTargetRouteSource):
		return "source"
	default:
		return "other"
	}
}

func temporaryTargetScopedRefreshFailure(ctx context.Context, stage string, cause error) error {
	if cause == nil {
		return nil
	}
	// Neither request values nor arbitrary lower error text enter diagnostics.
	switch stage {
	case "flush", "read", "ownerRead", "ownerDecode", "catalog", "reader", "corePrepare", "nativePrepare", "install", "completion":
	default:
		stage = "unknown"
	}
	e := &temporaryTargetScopedRefreshStageError{stage: stage, cause: cause, causeClass: temporaryTargetScopedRefreshErrorClass(cause)}
	if ctx != nil {
		e.contextErr = ctx.Err()
		deadline, present := ctx.Deadline()
		e.deadlinePresent = present
		e.deadlineValid = present && time.Now().Before(deadline)
	}
	return e
}

func (c *temporaryTargetScopedController) flushLocked(ctx context.Context, service *appservice.Service) error {
	if c.service != service {
		return nil
	}
	for batch := 0; batch < 2; batch++ {
		rows, busy := native.DrainRuntimeTemporaryTargetScopedUsesWithStatus(128)
		if busy {
			return appservice.ErrRuntimeEnhancementControlBusy
		}
		if len(rows) == 0 {
			return nil
		}
		profiles := make(map[string][]appservice.RuntimeTemporaryTargetScopedUseWitness)
		for _, row := range rows {
			if row == nil || row.Execution() == nil {
				continue
			}
			r := row.Execution().Record()
			if r != nil {
				profiles[r.ProfileID] = append(profiles[r.ProfileID], row)
			}
		}
		for profile, group := range profiles {
			result, err := service.ReportRuntimeScopedTemporaryTargetUses(ctx, profile, group)
			if err != nil {
				return err
			}
			native.AcknowledgeRuntimeTemporaryTargetScopedUses(group, result)
			if native.RuntimeTemporaryTargetScopedUsesPending(group) {
				return appservice.ErrRuntimeTemporaryTargetRouteSource
			}
		}
		if len(rows) < 128 {
			return nil
		}
	}
	return ctx.Err()
}

func (c *temporaryTargetScopedController) flush(ctx context.Context, service *appservice.Service) error {
	if c == nil || ctx == nil || ctx.Err() != nil || service == nil || !c.mu.TryLock() {
		return appservice.ErrRuntimeTemporaryTargetRouteSource
	}
	defer c.mu.Unlock()
	return c.flushLocked(ctx, service)
}

func (c *temporaryTargetScopedController) flushOwned(ctx context.Context) error {
	if c == nil || ctx == nil || ctx.Err() != nil {
		return appservice.ErrRuntimeTemporaryTargetRouteSource
	}
	ctx, cancel := context.WithTimeout(ctx, 2*time.Second)
	defer cancel()
	// A concurrent maintenance read also takes this mutex. Cooperate within
	// the existing control budget instead of reporting that read as source loss.
	if err := lockScopedLeaseRenewal(ctx, &c.mu); err != nil {
		return appservice.ErrRuntimeTemporaryTargetRouteSource
	}
	defer c.mu.Unlock()
	if ctx.Err() != nil {
		return appservice.ErrRuntimeTemporaryTargetRouteSource
	}
	if c.service == nil {
		native.AcknowledgeRuntimeTemporaryTargetObservation(native.RuntimeTemporaryTargetObservationSequence())
		return nil
	}
	if err := c.flushLocked(ctx, c.service); err != nil {
		return err
	}
	if !native.RuntimeTemporaryTargetObservationPending() {
		return nil
	}
	sequence := native.RuntimeTemporaryTargetObservationSequence()
	if native.TemporaryTargetScopedExecutionRegistryEmpty() || c.profile == "" {
		native.AcknowledgeRuntimeTemporaryTargetObservation(sequence)
		return nil
	}
	if c.observationSequence != sequence {
		c.observationSequence = sequence
		c.observationRetryUntil = time.Now().Add(500 * time.Millisecond)
	}
	if !time.Now().Before(c.observationRetryUntil) {
		native.AcknowledgeRuntimeTemporaryTargetObservation(sequence)
		return nil
	}
	if err := c.refreshLocked(ctx, c.service, c.profile); err != nil {
		return err
	}
	native.AcknowledgeRuntimeTemporaryTargetObservation(sequence)
	return nil
}

func (c *temporaryTargetScopedController) refresh(parent context.Context, service *appservice.Service, profile string) (err error) {
	defer func() {
		if recover() != nil {
			err = appservice.ErrRuntimeTemporaryTargetRouteSource
		}
	}()
	if c == nil || parent == nil || parent.Err() != nil || service == nil || !c.mu.TryLock() {
		return appservice.ErrRuntimeTemporaryTargetRouteSource
	}
	defer c.mu.Unlock()
	return c.refreshLocked(parent, service, profile)
}

func (c *temporaryTargetScopedController) refreshLocked(parent context.Context, service *appservice.Service, profile string) error {
	ctx, cancel := context.WithTimeout(parent, 2*time.Second)
	defer cancel()
	if err := c.flushLocked(ctx, service); err != nil {
		return temporaryTargetScopedRefreshFailure(ctx, "flush", err)
	}
	read, err := service.ReadRuntimeTemporaryTargetRoute(ctx, appservice.RuntimeTemporaryTargetRouteReadRequest{ProfileID: profile})
	if err != nil {
		return temporaryTargetScopedRefreshFailure(ctx, "read", err)
	}
	ownerJSON, err := native.RouteAuthorityOwnerJSON()
	if err != nil {
		return temporaryTargetScopedRefreshFailure(ctx, "ownerRead", err)
	}
	var owner struct {
		OwnerEpoch     string `json:"owner_epoch"`
		ArtifactSHA256 string `json:"artifact_sha256"`
	}
	if err := json.Unmarshal([]byte(ownerJSON), &owner); err != nil {
		return temporaryTargetScopedRefreshFailure(ctx, "ownerDecode", err)
	}
	catalogRequest := appservice.RuntimeCatalogAdmissionRequest{ProfileID: profile, ExpectedStateVersion: read.SourceStateVersion, ExpectedConfigurationRevision: read.ConfigurationRevision,
		ExpectedOwnerEpoch: owner.OwnerEpoch, ExpectedArtifactSHA256: owner.ArtifactSHA256, NowUnixMS: time.Now().UnixMilli()}
	catalog, found, err := service.ReadEnhancementGrantCatalogReference(ctx, catalogRequest)
	if err != nil || !found {
		// Capture expiry is refreshed from the actual native parser/owner. This
		// is metadata admission, not a new grant, DNS query or socket attempt.
		catalog, err = service.AdmitRuntimeRouteCatalog(ctx, catalogRequest, newNativeRuntimeCatalogReader())
		if err != nil {
			return temporaryTargetScopedRefreshFailure(ctx, "catalog", err)
		}
	}
	reader, ok := newNativeTemporaryTargetReader().(appservice.RuntimeTemporaryTargetScopedPrepareReader)
	if !ok {
		return temporaryTargetScopedRefreshFailure(ctx, "reader", appservice.ErrRuntimeTemporaryTargetRouteSource)
	}
	leases := make([]*appservice.RuntimeTemporaryTargetScopedExecutionLease, 0, 16)
	for _, stored := range read.Records {
		if stored.Scoped == nil || stored.State != appservice.RuntimeTemporaryTargetActive {
			continue
		}
		r := stored.Scoped
		reference := r.Source.Source.ObservationReference
		request := appservice.RuntimeTemporaryTargetScopedExecutionRequest{ProfileID: profile, RecordID: r.RecordID, ExpectedRecordRevision: r.Revision,
			ExpectedRecordSHA256: r.IdentitySHA256, ExpectedSlotRevision: read.RecordSlotRevisions[r.RecordID], ExpectedStateVersion: read.SourceStateVersion,
			ExpectedConfigurationRevision: read.ConfigurationRevision, CatalogIdentitySHA256: catalog.Catalog.IdentitySHA256, ObservationReference: reference}
		lease, prepareErr := service.PrepareRuntimeScopedTemporaryTargetExecution(ctx, request, reader)
		if prepareErr != nil {
			// Renew preparation only from a genuinely new ordinary match of the
			// same target/rule. No synthetic metadata, DNS, UID or probe occurs.
			choices, choiceErr := service.ReadEnhancementTargetChoices(ctx, appservice.EnhancementTargetChoicesRequest{ProfileID: profile, ExpectedStateVersion: read.SourceStateVersion,
				ExpectedConfigurationRevision: read.ConfigurationRevision, CatalogIdentitySHA256: catalog.Catalog.IdentitySHA256, Limit: 128, Target: &r.Source.Source.Target.Identity})
			if choiceErr == nil {
				for _, choice := range choices.Choices {
					if choice.ObservationReference == reference || !reflect.DeepEqual(choice.NativeRule, r.Source.Source.Rule) {
						continue
					}
					request.ObservationReference = choice.ObservationReference
					lease, prepareErr = service.PrepareRuntimeScopedTemporaryTargetExecution(ctx, request, reader)
					if prepareErr == nil {
						break
					}
				}
			}
		}
		if prepareErr != nil || lease == nil {
			continue // Exact active slot stays pending; it grants no actor.
		}
		leases = append(leases, lease)
	}
	core, err := prepareTemporaryTargetScopedStateCollection(ctx, appservice.RuntimeTemporaryTargetScopedExecutionCollectionRequest{ProfileID: profile,
		ExpectedStateVersion: read.SourceStateVersion, ExpectedConfigurationRevision: read.ConfigurationRevision, CatalogIdentitySHA256: catalog.Catalog.IdentitySHA256,
		ExpectedCollectionEpoch: read.Epoch, PreparedLeases: leases}, service.LearningWriterRelease, service.PrepareRuntimeTemporaryTargetScopedStateCollection)
	if err != nil {
		return temporaryTargetScopedRefreshFailure(ctx, "corePrepare", err)
	}
	expected := c.owned
	if native.TemporaryTargetScopedExecutionRegistryEmpty() {
		expected = nil
	}
	next, err := native.PrepareTemporaryTargetScopedStateCollection(ctx, core, expected)
	if err != nil {
		return temporaryTargetScopedRefreshFailure(ctx, "nativePrepare", err)
	}
	if err := native.InstallTemporaryTargetScopedExecutionCollection(ctx, next, expected); err != nil {
		return temporaryTargetScopedRefreshFailure(ctx, "install", err)
	}
	c.owned, c.service, c.profile = next, service, profile
	c.schedule.publish(c.makeRenewalLocked())
	productionScopedEnhancements.startWorker()
	return temporaryTargetScopedRefreshFailure(ctx, "completion", ctx.Err())
}

// Cooperate only before Core obtains its collection-admission Store lock. The
// exact request and refresh context remain fixed; no other stage is replayed.
func prepareTemporaryTargetScopedStateCollection(ctx context.Context, request appservice.RuntimeTemporaryTargetScopedExecutionCollectionRequest,
	writerRelease func() <-chan struct{},
	prepare func(context.Context, appservice.RuntimeTemporaryTargetScopedExecutionCollectionRequest) (*appservice.RuntimeTemporaryTargetScopedStateCollection, error)) (*appservice.RuntimeTemporaryTargetScopedStateCollection, error) {
	if ctx == nil || prepare == nil || writerRelease == nil {
		return nil, appservice.ErrRuntimeTemporaryTargetRouteSource
	}
	if _, bounded := ctx.Deadline(); !bounded {
		return nil, appservice.ErrRuntimeTemporaryTargetRouteSource
	}
	backoff := time.Millisecond
	for {
		if err := ctx.Err(); err != nil {
			return nil, err
		}
		core, err := prepare(ctx, request)
		if !appservice.IsRuntimeTemporaryTargetScopedCollectionAdmissionBusy(err) {
			return core, err
		}
		if core != nil {
			return nil, appservice.ErrRuntimeTemporaryTargetRouteSource
		}
		// An actual busy store signals its next release. Only admission
		// is retried. This signal has no authority and cannot refresh the
		// request, lease or parent deadline.
		if ready := writerRelease(); ready != nil {
			select {
			case <-ctx.Done():
				return nil, ctx.Err()
			case <-ready:
			}
			continue
		}
		// A release may beat registration. Keep a bounded fallback for
		// repeated handoffs instead of spinning on a missed edge.
		timer := time.NewTimer(backoff)
		backoff = min(2*backoff, scopedLearningRetry)
		select {
		case <-ctx.Done():
			timer.Stop()
			return nil, ctx.Err()
		case <-timer.C:
		}
	}
}
