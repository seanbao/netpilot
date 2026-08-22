//go:build netpilot_native_composition

package netpilot

import (
	"context"
	"crypto/sha256"
	"errors"
	"reflect"
	"sync"
	"testing"
	"time"

	"github.com/metacubex/mihomo/common/ruleauthority"
	"github.com/metacubex/mihomo/tunnel"
	"github.com/seanbao/netpilot/internal/appservice"
	"github.com/seanbao/netpilot/internal/model"
	"github.com/seanbao/netpilot/internal/routing"
	native "github.com/seanbao/netpilot/mobile/mihomo"
)

// Only the worker wake is omitted for this independently owned publisher.
// Every consent, source, opaque preparation, native CAS, receipt and ACK uses
// the original production delegate. The fixture isolates the shared worker.
func compositionScopedFailureController() *scopedEnhancementController {
	productionScopedEnhancements.mu.Lock()
	ports := productionScopedEnhancements.ports
	productionScopedEnhancements.mu.Unlock()
	ports.wake = nil
	return &scopedEnhancementController{ports: ports}
}

type compositionScopedFlushRowScalar struct {
	Kind                                                       string
	FlowPresent, LeasePresent, ProfileMatches, ArtifactMatches bool
}

func compositionScopedFlushRow(f *compositionChainFixture, row appservice.RuntimeEnhancementTargetOutcomeWitness) compositionScopedFlushRowScalar {
	if row == nil {
		return compositionScopedFlushRowScalar{Kind: "missing"}
	}
	facts := row.Facts()
	kind := facts.Kind
	switch kind {
	case "adapter_error", "adapter_return", "target_tcp_connected", "transport_progress", "transport_closed", "datagram_bidirectional":
	default:
		kind = "other"
	}
	value := compositionScopedFlushRowScalar{Kind: kind, FlowPresent: facts.Flow != nil}
	if lease := row.Lease(); lease != nil {
		binding := lease.Binding() // Detached existing metadata, never Current.
		value.LeasePresent = true
		value.ProfileMatches = binding.ProfileID == f.profile
		value.ArtifactMatches = binding.Publication.ArtifactSHA256 == f.artifact
	}
	return value
}

func compositionScopedFlushError(err error) string {
	switch {
	case err == nil:
		return "none"
	case errors.Is(err, context.Canceled):
		return "context_cancelled"
	case errors.Is(err, context.DeadlineExceeded):
		return "context_deadline"
	case errors.Is(err, native.ErrScopedEnhancementUnavailable):
		return "native_scoped_unavailable"
	case errors.Is(err, appservice.ErrRuntimeEnhancementTargetLearning):
		return "core_learning_unavailable"
	case errors.Is(err, appservice.ErrRuntimeTemporaryTargetRouteSource):
		return "core_scoped_route_source"
	default:
		return "other"
	}
}

// Copies only this original flush's delegate returns. No callback logs, repeats
// a drain/Current, inspects a new source or changes a returned opaque receipt.
func compositionScopedCaptureOriginalFlush(t *testing.T, f *compositionChainFixture) error {
	t.Helper()
	c := f.controller
	original := c.ports
	defer func() { c.ports = original }()
	drainChainsCalls, chainRows, retireCalls := 0, 0, 0
	accepted, ignored, settledRows, settledTrue := 0, 0, 0, 0
	var retireErr, ingestErr error
	drainCalls, drainedRows, learnerCalls, ingestCalls, observationCalls := 0, 0, 0, 0, 0
	learnerCurrent, observationPending := false, false
	var scalars [256]compositionScopedFlushRowScalar
	captured, overflow := 0, false
	if original.drainChains != nil {
		c.ports.drainChains = func(limit int) []appservice.RuntimeEnhancementTargetChainRetirementWitness {
			rows := original.drainChains(limit)
			drainChainsCalls++
			chainRows += len(rows)
			return rows
		}
	}
	if original.retireChains != nil {
		c.ports.retireChains = func(ctx context.Context, learner *appservice.RuntimeEnhancementTargetLearner, rows []appservice.RuntimeEnhancementTargetChainRetirementWitness) (appservice.RuntimeEnhancementTargetChainRetirementResult, error) {
			result, err := original.retireChains(ctx, learner, rows)
			retireCalls++
			accepted += result.Accepted
			ignored += result.Ignored
			settledRows += len(result.Settled)
			for _, settled := range result.Settled {
				if settled {
					settledTrue++
				}
			}
			retireErr = err
			return result, err
		}
	}
	if original.drain != nil {
		c.ports.drain = func(limit int) []appservice.RuntimeEnhancementTargetOutcomeWitness {
			rows := original.drain(limit)
			drainCalls++
			drainedRows += len(rows)
			for _, row := range rows {
				if captured < len(scalars) {
					scalars[captured] = compositionScopedFlushRow(f, row)
					captured++
				} else {
					overflow = true
				}
			}
			return rows
		}
	}
	if original.learnerCurrent != nil {
		c.ports.learnerCurrent = func(learner *appservice.RuntimeEnhancementTargetLearner) bool {
			current := original.learnerCurrent(learner)
			learnerCalls++
			learnerCurrent = current
			return current
		}
	}
	if original.ingest != nil {
		c.ports.ingest = func(ctx context.Context, learner *appservice.RuntimeEnhancementTargetLearner, rows []appservice.RuntimeEnhancementTargetOutcomeWitness) error {
			err := original.ingest(ctx, learner, rows)
			ingestCalls++
			ingestErr = err
			return err
		}
	}
	if original.observationPending != nil {
		c.ports.observationPending = func() bool {
			pending := original.observationPending()
			observationCalls++
			observationPending = pending
			return pending
		}
	}
	err := c.flush(t.Context(), f.service) // Exactly the original helper call.
	t.Logf("original scoped helper flush: error_code=%s chain_drain_calls=%d chain_rows=%d retire_calls=%d retire_error_code=%s accepted=%d ignored=%d settled_rows=%d settled_true=%d outcome_drain_calls=%d outcome_rows=%d learner_current_calls=%d learner_current=%t ingest_calls=%d ingest_error_code=%s observation_pending_calls=%d observation_pending=%t pending_rows=%d pending_learner_eq_current=%t scalar_overflow=%t", compositionScopedFlushError(err),
		drainChainsCalls, chainRows, retireCalls, compositionScopedFlushError(retireErr), accepted, ignored, settledRows, settledTrue,
		drainCalls, drainedRows, learnerCalls, learnerCurrent, ingestCalls, compositionScopedFlushError(ingestErr),
		observationCalls, observationPending, len(c.pending), c.pendingLearner == c.learner, overflow)
	for i := 0; i < captured; i++ {
		t.Logf("original scoped helper drained[%d]: %+v", i, scalars[i])
	}
	for i := 0; i < min(len(c.pending), 64); i++ {
		t.Logf("original scoped helper pending[%d]: %+v", i, compositionScopedFlushRow(f, c.pending[i]))
	}
	return err
}

// These are the same real Core/catalog/native inputs used by fixture.refresh,
// kept separate only so a failed controller return can be asserted directly.
func compositionScopedRefreshInputs(t *testing.T, f *compositionChainFixture) (appservice.RuntimeEnhancementExecutionCollectionRequest, appservice.RuntimeRoutePlanSnapshotResult) {
	t.Helper()
	if err := compositionScopedCaptureOriginalFlush(t, f); err != nil {
		t.Fatal("settle actual source before preparing refresh input", err)
	}
	config, err := f.service.RuntimeConfig(t.Context(), model.ListRuntimeConfigRequest{ProfileID: f.profile})
	if err != nil {
		t.Fatal(err)
	}
	catalog, err := f.service.AdmitRuntimeRouteCatalog(t.Context(), appservice.RuntimeCatalogAdmissionRequest{ProfileID: f.profile,
		ExpectedStateVersion: config.StateVersion, ExpectedConfigurationRevision: config.ConfigurationRevision,
		ExpectedOwnerEpoch: f.owner, ExpectedArtifactSHA256: f.artifact, NowUnixMS: time.Now().UnixMilli()}, newNativeRuntimeCatalogReader())
	if err != nil {
		t.Fatal("actual refresh catalog", err)
	}
	plans, err := f.service.BuildRuntimeCatalogRoutePlans(t.Context(), appservice.RuntimeCatalogPlanRequest{ProfileID: f.profile,
		ExpectedStateVersion: config.StateVersion, CatalogIdentitySHA256: catalog.Catalog.IdentitySHA256,
		NetworkContext: f.network, NowUnixMS: time.Now().UnixMilli()})
	if err != nil {
		t.Fatal("actual refresh plans", err)
	}
	canonical, err := routing.CanonicalRoutePlanSnapshotBytes(plans.BaselineSnapshot)
	if err != nil {
		t.Fatal(err)
	}
	if _, err = native.InstallRoutePlanSnapshotForOwnerJSON(string(canonical), f.owner); err != nil {
		t.Fatal("actual original catalog installation", err)
	}
	return appservice.RuntimeEnhancementExecutionCollectionRequest{ProfileID: f.profile, ExpectedStateVersion: plans.SourceStateVersion,
			ExpectedConfigurationRevision: config.ConfigurationRevision, CatalogIdentitySHA256: catalog.Catalog.IdentitySHA256, NetworkContext: f.network},
		appservice.RuntimeRoutePlanSnapshotResult{CanonicalPayload: canonical, ProfileID: f.profile,
			SourceStateVersion: plans.SourceStateVersion, Snapshot: plans.BaselineSnapshot}
}

func TestNativeCompositionScopedChainRetirementOriginalFailureAndSourceLossKeepACKBoundary(t *testing.T) {
	c := compositionScopedFailureController()
	f := newCompositionChainFixtureWithController(t, c)
	root := tunnel.Proxies()["Review"].Adapter().(interface{ Now() string })
	if root.Now() != "Inner" || c.owned == nil || !c.owned.Installed() || !c.owned.Current() {
		t.Fatal("genuine original publisher was not installed/current")
	}
	for i := 0; i < 3; i++ {
		f.download(t)
	}
	baseline := f.transfer(t)
	if baseline.Trial == nil || baseline.State != "trial_issued" {
		t.Fatal("actual baseline did not issue its private finite trial", baseline.State)
	}
	trial := *baseline.Trial
	f.refresh(t)
	for i := 0; i < 3; i++ {
		f.download(t)
	}
	comparison := f.transfer(t)
	if comparison.State != "comparison_ready" || comparison.ComparisonIdentitySHA256 == "" || f.slow.Load() != 3 || f.fast.Load() != 3 ||
		comparison.Current == nil || comparison.Current.Trial == nil || comparison.Current.Trial.IdentitySHA256 != trial.IdentitySHA256 ||
		comparison.Current.Trial.UsedConnections == nil || *comparison.Current.Trial.UsedConnections != 3 ||
		comparison.Current.Trial.RemainingConnections == nil || *comparison.Current.Trial.RemainingConnections != 0 {
		t.Fatal("actual spent trial/comparison missing", comparison.State)
	}
	f.download(t) // Real normal use retains the original comparison chain guard.
	f.refresh(t)
	source := ruleauthority.Read()
	cancelledHealth, cancelHealth := context.WithCancel(t.Context())
	cancelHealth()
	_, _ = tunnel.Proxies()["Inner"].URLTest(cancelledHealth, "https://"+f.host+"/fixture", nil)
	if root.Now() != "alternate" || ruleauthority.Read() != source {
		t.Fatal("actual automatic generation transition missing")
	}

	c.mu.Lock()
	defer c.mu.Unlock()
	original := c.ports
	defer func() { c.ports = original }()
	body, metadata, err := f.exchange(t)
	if err != nil || sha256.Sum256(body) != sha256.Sum256(f.body) || metadata.RouteScopedExecution == nil {
		t.Fatal("actual changed-chain complete TLS body", err)
	}
	parent, cancel := context.WithCancel(t.Context())
	defer cancel()
	var firstRows []appservice.RuntimeEnhancementTargetChainRetirementWitness
	var firstResult appservice.RuntimeEnhancementTargetChainRetirementResult
	var firstErr error
	drains, retires := 0, 0
	c.ports.drainChains = func(limit int) []appservice.RuntimeEnhancementTargetChainRetirementWitness {
		drains++
		firstRows = original.drainChains(limit)
		cancel() // Only after the actual non-destructive drain has returned.
		return firstRows
	}
	c.ports.retireChains = func(ctx context.Context, learner *appservice.RuntimeEnhancementTargetLearner, rows []appservice.RuntimeEnhancementTargetChainRetirementWitness) (appservice.RuntimeEnhancementTargetChainRetirementResult, error) {
		retires++
		firstResult, firstErr = original.retireChains(ctx, learner, rows)
		return firstResult, firstErr
	}
	err = c.flushLocked(parent, f.service)
	if drains != 1 || retires != 1 || len(firstRows) == 0 || firstErr == nil || err != firstErr || parent.Err() == nil {
		t.Fatal("original retirement cancellation was not propagated exactly once", drains, retires, len(firstRows), err, firstErr)
	}
	for _, settled := range firstResult.Settled {
		if settled {
			t.Fatal("cancelled original retirement acquired a durable ACK")
		}
	}
	for _, row := range firstRows {
		facts := row.Facts()
		if !row.Current() || row.Lease() == nil || row.OriginalChainCustody() == nil || facts.Guard == nil || facts.Guard.Metadata().ComparisonIdentitySHA256 != comparison.ComparisonIdentitySHA256 {
			t.Fatal("cancellation changed the original sealed native row")
		}
	}

	var secondRows []appservice.RuntimeEnhancementTargetChainRetirementWitness
	var secondResult appservice.RuntimeEnhancementTargetChainRetirementResult
	var secondErr error
	drains, retires = 0, 0
	c.ports.drainChains = func(limit int) []appservice.RuntimeEnhancementTargetChainRetirementWitness {
		drains++
		secondRows = original.drainChains(limit)
		native.StopTun() // Real source loss AFTER the original rows are drained.
		return secondRows
	}
	c.ports.retireChains = func(ctx context.Context, learner *appservice.RuntimeEnhancementTargetLearner, rows []appservice.RuntimeEnhancementTargetChainRetirementWitness) (appservice.RuntimeEnhancementTargetChainRetirementResult, error) {
		retires++
		secondResult, secondErr = original.retireChains(ctx, learner, rows)
		return secondResult, secondErr
	}
	err = c.flushLocked(t.Context(), f.service)
	if drains != 1 || retires != 1 || len(secondRows) != len(firstRows) || secondErr != nil ||
		!errors.Is(err, native.ErrScopedEnhancementUnavailable) || secondResult.Accepted != 0 ||
		secondResult.Ignored != len(secondRows) || len(secondResult.Settled) != len(secondRows) {
		t.Fatal("actual source-lost per-row retirement result", drains, retires, len(secondRows), secondResult, err, secondErr)
	}
	for i, row := range secondRows {
		if row != firstRows[i] || secondResult.Settled[i] || row.Current() {
			t.Fatal("source loss replaced or ACKed the original native row", i)
		}
	}
	if !native.ScopedEnhancementExecutionRegistryEmpty() || c.owned.Installed() {
		t.Fatal("actual Stop did not retire the owned publication")
	}
	if owner, err := native.RouteAuthorityOwnerJSON(); err == nil || owner != "" {
		t.Fatal("actual Stop did not withdraw the native owner", err)
	}
	// Permanent owner withdrawal is not a transient Current decline or an ACK.
	if remaining := native.DrainScopedEnhancementChainRetirements(64); len(remaining) != 0 {
		t.Fatal("actual stopped owner still exposed original unACKed retirement rows", len(remaining))
	}
	if remaining := native.DrainScopedEnhancementTCPOutcomes(64); len(remaining) != 0 {
		t.Fatal("actual stopped owner still exposed original unACKed TCP/terminal rows", len(remaining))
	}
	t.Logf("actual public consent/3 baseline/3 trial/comparison/automatic generation -> original retirement cancellation then real Stop: rows=%d ignored=%d; no synthetic result or ACK; host composition only", len(secondRows), secondResult.Ignored)
}

func TestNativeCompositionSameCapturedSourceRefreshDuringActualCONNECT(t *testing.T) {
	testNativeCompositionSameCapturedSourceRefreshDuringActualCONNECT(t, false)
}

func TestNativeCompositionSameCapturedSourceTelemetryRefreshKeepsActualCONNECT(t *testing.T) {
	testNativeCompositionSameCapturedSourceRefreshDuringActualCONNECT(t, true)
}

func testNativeCompositionSameCapturedSourceRefreshDuringActualCONNECT(t *testing.T, advanceTelemetry bool) {
	c := compositionScopedFailureController()
	ports := c.ports
	var firstRequest appservice.RuntimeEnhancementExecutionCollectionRequest
	var firstCore *appservice.RuntimeEnhancementExecutionCollection
	c.ports.prepareCore = func(ctx context.Context, svc *appservice.Service, req appservice.RuntimeEnhancementExecutionCollectionRequest) (*appservice.RuntimeEnhancementExecutionCollection, error) {
		value, err := ports.prepareCore(ctx, svc, req)
		if firstCore == nil && err == nil {
			firstRequest, firstCore = req, value
		}
		return value, err
	}
	f := newCompositionChainFixtureWithController(t, c)
	old := c.owned
	oldLearner := c.learner
	if firstCore == nil || old == nil || !old.Current() || !old.Installed() || len(firstCore.Leases()) != 1 {
		t.Fatal("original public-confirmed actual source was not current")
	}
	firstBinding := firstCore.Binding()
	firstLease := firstCore.Leases()[0].Binding()
	request, result := firstRequest, f.lastRefreshResult // No re-Admit/read/capture here.
	beforeSource := ruleauthority.Read()
	beforeConfig, err := f.service.RuntimeConfig(t.Context(), model.ListRuntimeConfigRequest{ProfileID: f.profile})
	if err != nil || beforeConfig.StateVersion != request.ExpectedStateVersion || !firstCore.Current() {
		t.Fatal("original captured request fence no longer current; not a same-input test", err)
	}
	wantOriginal := int64(1)
	if advanceTelemetry {
		f.download(t) // Actual complete TLS business, original controller Ingest/ACK.
		if err := c.flush(t.Context(), f.service); err != nil {
			t.Fatal("actual telemetry flush", err)
		}
		fresh, err := f.service.RuntimeConfig(t.Context(), model.ListRuntimeConfigRequest{ProfileID: f.profile})
		if err != nil || fresh.StateVersion.Lineage != beforeConfig.StateVersion.Lineage || fresh.StateVersion.Generation <= beforeConfig.StateVersion.Generation ||
			fresh.ConfigurationRevision != beforeConfig.ConfigurationRevision || ruleauthority.Read() != beforeSource || !firstCore.Current() ||
			!reflect.DeepEqual(firstCore.Binding(), firstBinding) || !reflect.DeepEqual(firstCore.Leases()[0].Binding(), firstLease) {
			t.Fatal("actual telemetry changed source/config/permission/capture/deadline instead of only Core generation", err)
		}
		plans, err := f.service.BuildRuntimeCatalogRoutePlans(t.Context(), appservice.RuntimeCatalogPlanRequest{ProfileID: f.profile,
			ExpectedStateVersion: fresh.StateVersion, CatalogIdentitySHA256: firstRequest.CatalogIdentitySHA256,
			NetworkContext: f.network, NowUnixMS: time.Now().UnixMilli()})
		if err != nil {
			t.Fatal("same accepted catalog/fresh committed route plans", err)
		}
		canonical, err := routing.CanonicalRoutePlanSnapshotBytes(plans.BaselineSnapshot)
		if err != nil {
			t.Fatal(err)
		}
		request.ExpectedStateVersion = fresh.StateVersion
		result = appservice.RuntimeRoutePlanSnapshotResult{ProfileID: f.profile, SourceStateVersion: plans.SourceStateVersion,
			Snapshot: plans.BaselineSnapshot, CanonicalPayload: canonical}
		wantOriginal++
	}
	expectedRequest := request
	started, resume := make(chan struct{}), make(chan struct{})
	var release sync.Once
	f.beforeCONNECTReply = func() {
		close(started)
		<-resume // Real owned CONNECT peer has connected upstream, no reply yet.
	}
	t.Cleanup(func() { release.Do(func() { close(resume) }) })
	type completion struct {
		body   []byte
		scoped bool
		err    error
	}
	done := make(chan completion, 1)
	go func() {
		body, metadata, err := f.exchange(t)
		done <- completion{body, metadata.RouteScopedExecution != nil, err}
	}()
	select {
	case <-started:
	case <-time.After(2 * time.Second):
		release.Do(func() { close(resume) })
		t.Fatal("real original CONNECT never reached its reply gate")
	}
	beforeOldCurrent, beforeOldInstalled := old.Current(), old.Installed()
	if !beforeOldCurrent || !beforeOldInstalled || ruleauthority.Read() != beforeSource || f.slow.Load() != wantOriginal || f.fast.Load() != 0 {
		release.Do(func() { close(resume) })
		t.Fatal("old source changed before actual refresh")
	}
	prepareCalls, installCalls := 0, 0
	var sameBinding, afterPrepareCurrent, beforeInstallCurrent, afterInstallCurrent bool
	c.ports.prepareCore = func(ctx context.Context, svc *appservice.Service, req appservice.RuntimeEnhancementExecutionCollectionRequest) (*appservice.RuntimeEnhancementExecutionCollection, error) {
		prepareCalls++
		value, err := ports.prepareCore(ctx, svc, req)
		if err == nil && value != nil && len(value.Leases()) == 1 {
			binding := value.Binding()
			generationValid := reflect.DeepEqual(binding.SourceStateVersion, firstBinding.SourceStateVersion)
			if advanceTelemetry {
				generationValid = binding.SourceStateVersion.Lineage == firstBinding.SourceStateVersion.Lineage &&
					binding.SourceStateVersion.Generation > firstBinding.SourceStateVersion.Generation && binding.SourceStateVersion == expectedRequest.ExpectedStateVersion
				binding.SourceStateVersion = firstBinding.SourceStateVersion
			}
			sameBinding = generationValid && reflect.DeepEqual(req, expectedRequest) && reflect.DeepEqual(binding, firstBinding) &&
				reflect.DeepEqual(value.Leases()[0].Binding(), firstLease) && reflect.DeepEqual(value.Planning(), firstCore.Planning())
		}
		afterPrepareCurrent = old.Current()
		return value, err // The original delegate/result is never replaced.
	}
	c.ports.install = func(ctx context.Context, next, expected *native.ScopedEnhancementExecutionCollection) error {
		installCalls++
		beforeInstallCurrent = old.Current()
		err := ports.install(ctx, next, expected)
		afterInstallCurrent = old.Current()
		return err
	}
	err = c.refresh(t.Context(), f.service, request, result)
	c.ports = ports
	release.Do(func() { close(resume) })
	var completed completion
	select {
	case completed = <-done:
	case <-time.After(10 * time.Second):
		t.Fatal("original CONNECT/TLS business worker did not terminate")
	}
	afterConfig, configErr := f.service.RuntimeConfig(t.Context(), model.ListRuntimeConfigRequest{ProfileID: f.profile})
	if err != nil || prepareCalls != 1 || installCalls != 0 || !sameBinding || !afterPrepareCurrent || configErr != nil ||
		afterConfig.ConfigurationRevision != beforeConfig.ConfigurationRevision || ruleauthority.Read() != beforeSource ||
		c.owned != old || c.learner != oldLearner || !c.owned.Installed() || !c.owned.Current() || !reflect.DeepEqual(request, expectedRequest) || !reflect.DeepEqual(firstCore.Binding().Publication, firstBinding.Publication) {
		t.Fatal("refresh changed capture/catalog/consent/config/network/source; not product same-source RED", err, configErr, sameBinding)
	}
	t.Logf("same complete captured request/binding: before_current=%t before_installed=%t after_prepare_current=%t install_calls=%d before_install_current=%t after_install_current=%t unchanged_old_current=%t original_CONNECT=%d alternate_CONNECT=%d", beforeOldCurrent, beforeOldInstalled, afterPrepareCurrent, installCalls, beforeInstallCurrent, afterInstallCurrent, old.Current(), f.slow.Load(), f.fast.Load())
	if completed.err != nil || !completed.scoped || sha256.Sum256(completed.body) != sha256.Sum256(f.body) || f.slow.Load() != wantOriginal || f.fast.Load() != 0 {
		t.Fatal("coherent same-source refresh discarded original in-flight CONNECT/TLS business", completed.err, len(completed.body))
	}
}

func TestNativeCompositionScopedRefreshOriginalStageCancellationPreservesAcknowledgedOwner(t *testing.T) {
	for _, stage := range []string{"prepare_core", "prepare_learner", "prepare_native", "install_source_lost"} {
		t.Run(stage, func(t *testing.T) {
			c := compositionScopedFailureController()
			f := newCompositionChainFixtureWithController(t, c)
			if c.owned == nil || !c.owned.Installed() || !c.owned.Current() || c.owned.Len() != 1 {
				t.Fatal("genuine reviewed scope was not the actual installed publisher")
			}
			request, result := compositionScopedRefreshInputs(t, f)
			beforeOwned, beforeLearner, beforeService := c.owned, c.learner, c.service
			beforePending, beforePendingLearner, beforeUntil := c.pending, c.pendingLearner, c.pendingUntil
			original := c.ports
			defer func() { c.ports = original }()
			parent, cancel := context.WithCancel(t.Context())
			defer cancel()
			calls, installs := 0, 0
			var delegateErr, installErr error
			var preparedNative *native.ScopedEnhancementExecutionCollection
			c.ports.install = func(ctx context.Context, next, expected *native.ScopedEnhancementExecutionCollection) error {
				installs++
				installErr = original.install(ctx, next, expected)
				return installErr
			}
			switch stage {
			case "prepare_core":
				c.ports.prepareCore = func(ctx context.Context, service *appservice.Service, req appservice.RuntimeEnhancementExecutionCollectionRequest) (*appservice.RuntimeEnhancementExecutionCollection, error) {
					calls++
					value, err := original.prepareCore(ctx, service, req)
					delegateErr = err
					if err == nil && value != nil {
						cancel()
					}
					return value, err
				}
			case "prepare_learner":
				c.ports.prepareLearner = func(ctx context.Context, service *appservice.Service, core *appservice.RuntimeEnhancementExecutionCollection) (*appservice.RuntimeEnhancementTargetLearner, error) {
					calls++
					value, err := original.prepareLearner(ctx, service, core)
					delegateErr = err
					if err == nil && value != nil {
						cancel()
					}
					return value, err
				}
			case "prepare_native", "install_source_lost":
				c.ports.prepare = func(ctx context.Context, core *appservice.RuntimeEnhancementExecutionCollection, learner *appservice.RuntimeEnhancementTargetLearner) (*native.ScopedEnhancementExecutionCollection, error) {
					calls++
					value, err := original.prepare(ctx, core, learner)
					delegateErr, preparedNative = err, value
					if err == nil && value != nil {
						if stage == "prepare_native" {
							cancel()
						} else {
							native.StopTun()
						}
					}
					return value, err
				}
			}
			err := c.refresh(parent, f.service, request, result)
			if calls != 1 || delegateErr != nil || err == nil || c.owned != beforeOwned || c.learner != beforeLearner || c.service != beforeService ||
				!reflect.DeepEqual(c.pending, beforePending) || c.pendingLearner != beforePendingLearner || c.pendingUntil != beforeUntil {
				t.Fatal("actual failed preparation replaced its acknowledged owner", stage, calls, installs, err, delegateErr)
			}
			if stage == "install_source_lost" {
				if installs != 1 || installErr == nil || err != installErr || preparedNative == nil || preparedNative.Installed() || beforeOwned.Installed() ||
					!native.ScopedEnhancementExecutionRegistryEmpty() || parent.Err() != nil {
					t.Fatal("actual stopped-source native CAS was not preserved", installs, err, installErr)
				}
			} else if installs != 0 || parent.Err() == nil || !errors.Is(err, native.ErrScopedEnhancementUnavailable) || !beforeOwned.Installed() ||
				preparedNative != nil && preparedNative.Installed() {
				t.Fatal("pre-install cancellation acknowledged an unpublished token", stage, installs, err)
			}
			t.Logf("actual scoped refresh stage=%s original_delegate_calls=%d native_install_calls=%d acknowledged_holder_preserved=true; host composition only", stage, calls, installs)
		})
	}

	t.Run("actual_empty_chain_drain_then_cancel", func(t *testing.T) {
		c := compositionScopedFailureController()
		f := newCompositionChainFixtureWithController(t, c)
		if c.owned == nil || !c.owned.Installed() || !c.owned.Current() {
			t.Fatal("genuine installed source missing before control cancellation")
		}
		c.mu.Lock()
		defer c.mu.Unlock()
		original := c.ports
		defer func() { c.ports = original }()
		parent, cancel := context.WithCancel(t.Context())
		defer cancel()
		drains, retires, ingests, outcomeDrains := 0, 0, 0, 0
		c.ports.drainChains = func(limit int) []appservice.RuntimeEnhancementTargetChainRetirementWitness {
			drains++
			rows := original.drainChains(limit)
			if len(rows) != 0 {
				t.Fatal("fresh actual fixture unexpectedly had a chain retirement")
			}
			cancel()
			return rows
		}
		c.ports.retireChains = func(ctx context.Context, learner *appservice.RuntimeEnhancementTargetLearner, rows []appservice.RuntimeEnhancementTargetChainRetirementWitness) (appservice.RuntimeEnhancementTargetChainRetirementResult, error) {
			retires++
			return original.retireChains(ctx, learner, rows)
		}
		c.ports.drain = func(limit int) []appservice.RuntimeEnhancementTargetOutcomeWitness {
			outcomeDrains++
			return original.drain(limit)
		}
		c.ports.ingest = func(ctx context.Context, learner *appservice.RuntimeEnhancementTargetLearner, rows []appservice.RuntimeEnhancementTargetOutcomeWitness) error {
			ingests++
			return original.ingest(ctx, learner, rows)
		}
		before := c.owned
		err := c.flushLocked(parent, f.service)
		if !errors.Is(err, context.Canceled) || drains != 1 || retires != 0 || outcomeDrains != 0 || ingests != 0 ||
			c.owned != before || !before.Installed() || len(c.pending) != 0 {
			t.Fatal("actual cancellation did not precede outcome drain/ingest", err, drains, retires, outcomeDrains, ingests)
		}
		t.Log("actual empty native chain drain -> parent cancellation -> original loop cancellation; not a synthetic deadline or wall-clock2s proof")
	})
}
