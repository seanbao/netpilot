package netpilot

import (
	"context"
	"encoding/json"
	"sync"
	"time"

	"github.com/seanbao/netpilot/internal/appservice"
	native "github.com/seanbao/netpilot/mobile/mihomo"
)

type persistentTargetScopedController struct {
	schedule              scopedLeaseSchedule
	mu                    sync.Mutex
	service               *appservice.Service
	profile               string
	owned                 *native.PersistentRepairScopedExecutionCollection
	observationSequence   uint64
	observationRetryUntil time.Time
}

var productionPersistentRepairs persistentTargetScopedController

func (c *persistentTargetScopedController) flushLocked(ctx context.Context) error {
	if c.service == nil {
		return nil
	}
	for batch := 0; batch < 2; batch++ {
		rows, busy := native.DrainRuntimePersistentRepairScopedUsesWithStatus(128)
		if busy {
			return appservice.ErrRuntimeEnhancementControlBusy
		}
		if len(rows) == 0 {
			return nil
		}
		groups := map[string][]appservice.RuntimePersistentRepairScopedUseWitness{}
		for _, row := range rows {
			if row != nil && row.Execution() != nil {
				if record := row.Execution().Record(); record != nil {
					groups[record.Reviewed.ProfileID] = append(groups[record.Reviewed.ProfileID], row)
				}
			}
		}
		for profile, group := range groups {
			result, err := c.service.ReportRuntimeScopedPersistentRepairUses(ctx, profile, group)
			if err != nil {
				return err
			}
			native.AcknowledgeRuntimePersistentRepairScopedUses(group, result)
			if native.RuntimePersistentRepairScopedUsesPending(group) {
				return appservice.ErrRuntimeTemporaryTargetRouteSource
			}
		}
		if len(rows) < 128 {
			return nil
		}
	}
	return ctx.Err()
}
func (c *persistentTargetScopedController) flushOwned(parent context.Context) error {
	if c == nil || parent == nil || parent.Err() != nil {
		return appservice.ErrRuntimeTemporaryTargetRouteSource
	}
	ctx, cancel := context.WithTimeout(parent, 2*time.Second)
	defer cancel()
	// Maintenance reads share this mutex; retain the same bounded control
	// admission and original receipt authority rather than failing on one read.
	if err := lockScopedLeaseRenewal(ctx, &c.mu); err != nil {
		return appservice.ErrRuntimeTemporaryTargetRouteSource
	}
	defer c.mu.Unlock()
	if ctx.Err() != nil {
		return appservice.ErrRuntimeTemporaryTargetRouteSource
	}
	if err := c.flushLocked(ctx); err != nil {
		return err
	}
	if c.service != nil && c.profile != "" && native.RuntimePersistentRepairScopedObservationPending() {
		sequence := native.RuntimePersistentRepairScopedObservationSequence()
		if c.observationSequence != sequence {
			c.observationSequence = sequence
			c.observationRetryUntil = time.Now().Add(500 * time.Millisecond)
		}
		if !time.Now().Before(c.observationRetryUntil) {
			native.AcknowledgeRuntimePersistentRepairScopedObservation(sequence)
			return nil
		}
		if err := c.refreshLocked(ctx, c.service, c.profile); err != nil {
			return err
		}
		native.AcknowledgeRuntimePersistentRepairScopedObservation(sequence)
	}
	return ctx.Err()
}
func (c *persistentTargetScopedController) refresh(parent context.Context, service *appservice.Service, profile string) (err error) {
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
func (c *persistentTargetScopedController) refreshLocked(parent context.Context, service *appservice.Service, profile string) error {
	ctx, cancel := context.WithTimeout(parent, 2*time.Second)
	defer cancel()
	if c.service == service {
		if err := c.flushLocked(ctx); err != nil {
			return err
		}
	}
	read, err := service.ReadRuntimePersistentRepairs(ctx, profile)
	if err != nil {
		return err
	}
	ownerJSON, err := native.RouteAuthorityOwnerJSON()
	if err != nil {
		return err
	}
	var owner struct {
		OwnerEpoch     string `json:"owner_epoch"`
		ArtifactSHA256 string `json:"artifact_sha256"`
	}
	if err := json.Unmarshal([]byte(ownerJSON), &owner); err != nil {
		return err
	}
	request := appservice.RuntimeCatalogAdmissionRequest{ProfileID: profile, ExpectedStateVersion: read.SourceStateVersion, ExpectedConfigurationRevision: read.ConfigurationRevision, ExpectedOwnerEpoch: owner.OwnerEpoch, ExpectedArtifactSHA256: owner.ArtifactSHA256, NowUnixMS: time.Now().UnixMilli()}
	catalog, found, err := service.ReadEnhancementGrantCatalogReference(ctx, request)
	if err != nil || !found {
		catalog, err = service.AdmitRuntimeRouteCatalog(ctx, request, newNativeRuntimeCatalogReader())
		if err != nil {
			return err
		}
	}
	reader, ok := newNativeTemporaryTargetReader().(appservice.RuntimePersistentRepairScopedBindingReader)
	if !ok {
		return appservice.ErrRuntimeTemporaryTargetRouteSource
	}
	if err := service.ReconcileRuntimePersistentRepairScopedBindings(ctx, appservice.RuntimePersistentRepairScopedExecutionCollectionRequest{ProfileID: profile, ExpectedStateVersion: read.SourceStateVersion, ExpectedConfigurationRevision: read.ConfigurationRevision, CatalogIdentitySHA256: catalog.Catalog.IdentitySHA256, ExpectedCollectionRevision: read.CollectionRevision}, reader); err != nil {
		return err
	}
	// A verified source change is a durable NeedsReview transition. Re-read
	// that independent commit before preparing the remaining current records.
	read, err = service.ReadRuntimePersistentRepairs(ctx, profile)
	if err != nil {
		return err
	}
	leases := make([]*appservice.RuntimePersistentRepairScopedExecutionLease, 0, len(read.Records))
	for _, stored := range read.Records {
		if stored.Scoped == nil || stored.State != appservice.RuntimePersistentRepairEnabled {
			continue
		}
		lease, err := service.PrepareRuntimePersistentRepairScopedExecution(ctx, appservice.RuntimePersistentRepairScopedExecutionRequest{ProfileID: profile, RecordID: stored.RecordID(), ExpectedRecordRevision: stored.Revision, ExpectedRecordSHA256: stored.RecordSHA256(), ExpectedCollectionRevision: read.CollectionRevision, ExpectedConfigurationRevision: read.ConfigurationRevision, ExpectedStateVersion: read.SourceStateVersion, CatalogIdentitySHA256: catalog.Catalog.IdentitySHA256}, reader)
		if err != nil {
			return err
		}
		leases = append(leases, lease)
	}
	core, err := service.PrepareRuntimePersistentRepairScopedCollection(ctx, appservice.RuntimePersistentRepairScopedExecutionCollectionRequest{ProfileID: profile, ExpectedStateVersion: read.SourceStateVersion, ExpectedConfigurationRevision: read.ConfigurationRevision, CatalogIdentitySHA256: catalog.Catalog.IdentitySHA256, ExpectedCollectionRevision: read.CollectionRevision, PreparedLeases: leases})
	if err != nil {
		return err
	}
	expected := c.owned
	if native.PersistentRepairScopedExecutionRegistryEmpty() {
		expected = nil
	}
	next, err := native.PreparePersistentRepairScopedExecutionCollection(ctx, core)
	if err != nil {
		return err
	}
	if err := native.InstallPersistentRepairScopedExecutionCollection(ctx, next, expected); err != nil {
		return err
	}
	c.owned, c.service, c.profile = next, service, profile
	c.schedule.publish(c.makeRenewalLocked())
	productionScopedEnhancements.startWorker()
	return ctx.Err()
}
