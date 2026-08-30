package netpilot

import (
	"context"
	"errors"
	"reflect"
	"sync/atomic"
	"testing"
	"time"

	"github.com/seanbao/netpilot/internal/appservice"
	"github.com/seanbao/netpilot/internal/model"
	"github.com/seanbao/netpilot/internal/routing"
	native "github.com/seanbao/netpilot/mobile/mihomo"
)

// This carrier has no authority; it checks only the exact production delegate
// copies its original error/times without invoking Current or a false ACK.
type scopedControllerIngestDiagnosticReceipt struct {
	enabled                    bool
	observed, acknowledgements int
	started, finished          int64
	err                        error
}

func (*scopedControllerIngestDiagnosticReceipt) Current() bool { panic("diagnostics called Current") }
func (*scopedControllerIngestDiagnosticReceipt) Lease() *appservice.RuntimeEnhancementExecutionLease {
	return nil
}
func (*scopedControllerIngestDiagnosticReceipt) Facts() appservice.RuntimeEnhancementTargetOutcome {
	return appservice.RuntimeEnhancementTargetOutcome{}
}
func (w *scopedControllerIngestDiagnosticReceipt) TargetIngestDiagnosticEnabled() bool {
	return w.enabled
}
func (w *scopedControllerIngestDiagnosticReceipt) ObserveTargetIngestFirstReturn(started, finished int64, err error) {
	w.observed++
	w.started, w.finished, w.err = started, finished, err
}
func (w *scopedControllerIngestDiagnosticReceipt) AcknowledgeSettledTargetOutcome() {
	w.acknowledgements++
}

func TestScopedControllerOriginalIngestReturnDiagnosticPreservesOriginalErrorAndACKBoundary(t *testing.T) {
	for _, enabled := range []bool{false, true} {
		w := &scopedControllerIngestDiagnosticReceipt{enabled: enabled}
		err := productionScopedEnhancements.ports.ingest(context.Background(), nil, []appservice.RuntimeEnhancementTargetOutcomeWitness{w})
		if err != appservice.ErrRuntimeEnhancementTargetLearning || w.acknowledgements != 0 || w.observed != map[bool]int{false: 0, true: 1}[enabled] {
			t.Fatal("production ingest diagnostic changed original error/ACK or opt-in", err, w)
		}
		if enabled && (w.err != err || w.started <= 0 || w.finished < w.started) {
			t.Fatal("original return timestamps/error lost", w)
		}
		if !enabled && (w.started != 0 || w.finished != 0 || w.err != nil) {
			t.Fatal("observer-off diagnosed inactive carrier", w)
		}
	}
}

// These detached values exercise only the no-publication filter. They cannot
// issue consent, prepare a collection or replace the original Current checks.
func TestScopedControllerSameCapturedBindingAllowsOnlyForwardGeneration(t *testing.T) {
	before := appservice.RuntimeEnhancementExecutionCollectionBinding{
		ProfileID: "profile", ProfileContentSHA256: "content", ConfigurationRevision: "configuration",
		CatalogIdentitySHA256: "catalog", CollectionRevision: "collection", CaptureID: "capture", CatalogCaptureID: "catalog_capture",
		IssuedAtUnixMS: 1000, ValidUntilUnixMS: 2000,
		SourceStateVersion: model.StateVersion{Lineage: "s1:11111111111111111111111111111111", Generation: 9},
	}
	after := before
	after.SourceStateVersion.Generation++
	if !scopedEnhancementSameCapturedBinding(before, before) || !scopedEnhancementSameCapturedBinding(before, after) {
		t.Fatal("valid same-lineage observation generation caused replacement")
	}
	for name, change := range map[string]func(*appservice.RuntimeEnhancementExecutionCollectionBinding){
		"zero":     func(b *appservice.RuntimeEnhancementExecutionCollectionBinding) { b.SourceStateVersion.Generation = 0 },
		"rollback": func(b *appservice.RuntimeEnhancementExecutionCollectionBinding) { b.SourceStateVersion.Generation = 8 },
		"lineage": func(b *appservice.RuntimeEnhancementExecutionCollectionBinding) {
			b.SourceStateVersion.Lineage = "s1:22222222222222222222222222222222"
		},
		"profile":         func(b *appservice.RuntimeEnhancementExecutionCollectionBinding) { b.ProfileID += "changed" },
		"content":         func(b *appservice.RuntimeEnhancementExecutionCollectionBinding) { b.ProfileContentSHA256 += "changed" },
		"config":          func(b *appservice.RuntimeEnhancementExecutionCollectionBinding) { b.ConfigurationRevision += "changed" },
		"catalog":         func(b *appservice.RuntimeEnhancementExecutionCollectionBinding) { b.CatalogIdentitySHA256 += "changed" },
		"consent":         func(b *appservice.RuntimeEnhancementExecutionCollectionBinding) { b.CollectionRevision += "changed" },
		"capture":         func(b *appservice.RuntimeEnhancementExecutionCollectionBinding) { b.CaptureID += "changed" },
		"catalog_capture": func(b *appservice.RuntimeEnhancementExecutionCollectionBinding) { b.CatalogCaptureID += "changed" },
		"issued":          func(b *appservice.RuntimeEnhancementExecutionCollectionBinding) { b.IssuedAtUnixMS++ },
		"deadline":        func(b *appservice.RuntimeEnhancementExecutionCollectionBinding) { b.ValidUntilUnixMS++ },
	} {
		t.Run(name, func(t *testing.T) {
			changed := after
			change(&changed)
			if scopedEnhancementSameCapturedBinding(before, changed) {
				t.Fatal("changed source passed no-publication filter")
			}
		})
	}
}

// The literals below deliberately have no executable authority. These tests
// cover the production controller's handoff/CAS orchestration only. Core and
// native collection suites independently cover real issuance and socket use.
func scopedControllerFixture(t *testing.T) (*scopedEnhancementController, *appservice.Service, *model.RuntimeConfig, *model.RuntimeNetworkContextObservation, appservice.RuntimeRoutePlanSnapshotResult, *[]string) {
	t.Helper()
	service := appservice.New()
	t.Cleanup(func() { _ = service.Close() })
	config := &model.RuntimeConfig{ProfileID: "profile", ConfigurationRevision: "sha256:configuration"}
	network := &model.RuntimeNetworkContextObservation{AndroidNetworkGeneration: 7, Revision: 3, Transport: "wifi", IPv4Available: true, DNSEpoch: 4, RouteEpoch: 5}
	result := appservice.RuntimeRoutePlanSnapshotResult{ProfileID: config.ProfileID,
		SourceStateVersion: model.StateVersion{Lineage: "sv1:11111111111111111111111111111111", Generation: 9},
		Snapshot:           routing.RoutePlanSnapshot{CatalogExecution: &routing.RouteCatalogExecution{CatalogIdentitySHA256: "catalog"}}}
	// Obtain an actual valid lineage independently of the fake handoff objects.
	profile, err := service.SaveProfile(context.Background(), model.ImportProfileRequest{SourceName: "controller.yaml", Content: "rules:\n  - MATCH,DIRECT\n"})
	if err != nil {
		t.Fatal(err)
	}
	current, err := service.RuntimeConfig(context.Background(), model.ListRuntimeConfigRequest{ProfileID: profile.ID})
	if err != nil {
		t.Fatal(err)
	}
	result.SourceStateVersion = current.StateVersion
	calls := []string{}
	c := &scopedEnhancementController{ports: scopedEnhancementControllerPorts{
		prepareCore: func(_ context.Context, gotService *appservice.Service, req appservice.RuntimeEnhancementExecutionCollectionRequest) (*appservice.RuntimeEnhancementExecutionCollection, error) {
			calls = append(calls, "core")
			if gotService != service || req.ProfileID != config.ProfileID || req.ExpectedStateVersion != result.SourceStateVersion || req.ExpectedConfigurationRevision != config.ConfigurationRevision || req.CatalogIdentitySHA256 != result.Snapshot.CatalogExecution.CatalogIdentitySHA256 || req.NetworkContext == network || !reflect.DeepEqual(req.NetworkContext, network) {
				t.Fatal("controller lost exact validated fences or retained caller observation pointer")
			}
			return &appservice.RuntimeEnhancementExecutionCollection{}, nil
		},
		hasScopes: func(*appservice.RuntimeEnhancementExecutionCollection) bool { return true },
		prepareLearner: func(context.Context, *appservice.Service, *appservice.RuntimeEnhancementExecutionCollection) (*appservice.RuntimeEnhancementTargetLearner, error) {
			calls = append(calls, "learner")
			return &appservice.RuntimeEnhancementTargetLearner{}, nil
		},
		prepare: func(context.Context, *appservice.RuntimeEnhancementExecutionCollection, *appservice.RuntimeEnhancementTargetLearner) (*native.ScopedEnhancementExecutionCollection, error) {
			calls = append(calls, "prepare")
			return &native.ScopedEnhancementExecutionCollection{}, nil
		},
		install: func(context.Context, *native.ScopedEnhancementExecutionCollection, *native.ScopedEnhancementExecutionCollection) error {
			calls = append(calls, "install")
			return nil
		},
		clear: func(context.Context, *appservice.RuntimeEnhancementExecutionCollection, *native.ScopedEnhancementExecutionCollection) error {
			calls = append(calls, "clear")
			return nil
		},
		empty: func() bool { return false },
	}}
	return c, service, config, network, result, &calls
}

func scopedControllerRequest(config *model.RuntimeConfig, network *model.RuntimeNetworkContextObservation, result appservice.RuntimeRoutePlanSnapshotResult) appservice.RuntimeEnhancementExecutionCollectionRequest {
	request := appservice.RuntimeEnhancementExecutionCollectionRequest{ProfileID: config.ProfileID, ExpectedStateVersion: result.SourceStateVersion,
		ExpectedConfigurationRevision: config.ConfigurationRevision, NetworkContext: network}
	if result.Snapshot.CatalogExecution != nil {
		request.CatalogIdentitySHA256 = result.Snapshot.CatalogExecution.CatalogIdentitySHA256
	}
	return request
}

func TestScopedControllerRenewalCannotInstallAfterRegistryClearedDuringCoreIssuance(t *testing.T) {
	c, service, config, network, result, calls := scopedControllerFixture(t)
	old := &native.ScopedEnhancementExecutionCollection{}
	c.owned, c.service = old, service
	c.ports.empty = func() bool { return true }
	c.mu.Lock()
	err := c.refreshLocked(t.Context(), service, scopedControllerRequest(config, network, result), old)
	c.mu.Unlock()
	if !errors.Is(err, native.ErrScopedEnhancementCollectionConflict) || c.owned != old || c.service != service || !reflect.DeepEqual(*calls, []string{"core"}) {
		t.Fatal("lifecycle clear converted renewal CAS into a fresh installation or lost the original holder", err, *calls)
	}
}

func TestScopedControllerReissuesCompleteCohortAndReplacesExactOwnedToken(t *testing.T) {
	c, service, config, network, result, calls := scopedControllerFixture(t)
	old, next := &native.ScopedEnhancementExecutionCollection{}, &native.ScopedEnhancementExecutionCollection{}
	c.owned = old
	c.ports.prepare = func(context.Context, *appservice.RuntimeEnhancementExecutionCollection, *appservice.RuntimeEnhancementTargetLearner) (*native.ScopedEnhancementExecutionCollection, error) {
		*calls = append(*calls, "prepare")
		return next, nil
	}
	c.ports.install = func(_ context.Context, got, expected *native.ScopedEnhancementExecutionCollection) error {
		*calls = append(*calls, "install")
		if got != next || expected != old || c.owned != old {
			t.Fatal("publication does not CAS against exact retained token")
		}
		return nil
	}
	if err := c.refresh(context.Background(), service, scopedControllerRequest(config, network, result), result); err != nil || c.owned != next || c.learner == nil || c.service != service || !reflect.DeepEqual(*calls, []string{"core", "learner", "prepare", "install"}) {
		t.Fatalf("refresh err=%v calls=%v owned=%p", err, *calls, c.owned)
	}
}

func TestScopedControllerFailureDoesNotDiscardPreviousOwnership(t *testing.T) {
	for _, stage := range []string{"core", "learner", "prepare", "install", "clear"} {
		t.Run(stage, func(t *testing.T) {
			c, service, config, network, result, _ := scopedControllerFixture(t)
			old := &native.ScopedEnhancementExecutionCollection{}
			c.owned = old
			oldLearner := &appservice.RuntimeEnhancementTargetLearner{}
			c.learner, c.service = oldLearner, service
			failure := errors.New("actual handoff failed")
			switch stage {
			case "core":
				c.ports.prepareCore = func(context.Context, *appservice.Service, appservice.RuntimeEnhancementExecutionCollectionRequest) (*appservice.RuntimeEnhancementExecutionCollection, error) {
					return nil, failure
				}
			case "prepare":
				c.ports.prepare = func(context.Context, *appservice.RuntimeEnhancementExecutionCollection, *appservice.RuntimeEnhancementTargetLearner) (*native.ScopedEnhancementExecutionCollection, error) {
					return nil, failure
				}
			case "learner":
				c.ports.prepareLearner = func(context.Context, *appservice.Service, *appservice.RuntimeEnhancementExecutionCollection) (*appservice.RuntimeEnhancementTargetLearner, error) {
					return nil, failure
				}
			case "install":
				c.ports.install = func(context.Context, *native.ScopedEnhancementExecutionCollection, *native.ScopedEnhancementExecutionCollection) error {
					return failure
				}
			case "clear":
				c.ports.hasScopes = func(*appservice.RuntimeEnhancementExecutionCollection) bool { return false }
				c.ports.clear = func(context.Context, *appservice.RuntimeEnhancementExecutionCollection, *native.ScopedEnhancementExecutionCollection) error {
					return failure
				}
			}
			if err := c.refresh(context.Background(), service, scopedControllerRequest(config, network, result), result); !errors.Is(err, failure) || c.owned != old || c.learner != oldLearner || c.service != service {
				t.Fatalf("failed %s discarded ownership, err=%v", stage, err)
			}
		})
	}
}

func TestScopedControllerLifecycleClearResetsOnlyObservedEmptyRegistry(t *testing.T) {
	c, service, config, network, result, calls := scopedControllerFixture(t)
	c.owned = &native.ScopedEnhancementExecutionCollection{}
	c.ports.empty = func() bool { return true }
	c.ports.install = func(_ context.Context, _ *native.ScopedEnhancementExecutionCollection, expected *native.ScopedEnhancementExecutionCollection) error {
		*calls = append(*calls, "install")
		if expected != nil {
			t.Fatal("stale lifecycle token retained")
		}
		return native.ErrScopedEnhancementCollectionConflict
	}
	if err := c.refresh(context.Background(), service, scopedControllerRequest(config, network, result), result); !errors.Is(err, native.ErrScopedEnhancementCollectionConflict) || c.owned != nil {
		t.Fatalf("raced unrelated installation was overwritten: %v", err)
	}
}

func TestScopedControllerEmptyCohortClearsOnlyItsExactToken(t *testing.T) {
	c, service, config, network, result, calls := scopedControllerFixture(t)
	old := &native.ScopedEnhancementExecutionCollection{}
	c.owned = old
	c.ports.hasScopes = func(*appservice.RuntimeEnhancementExecutionCollection) bool { return false }
	c.ports.clear = func(_ context.Context, _ *appservice.RuntimeEnhancementExecutionCollection, expected *native.ScopedEnhancementExecutionCollection) error {
		*calls = append(*calls, "clear")
		if expected != old {
			t.Fatal("unknown clear token")
		}
		return nil
	}
	if err := c.refresh(context.Background(), service, scopedControllerRequest(config, network, result), result); err != nil || c.owned != nil || !reflect.DeepEqual(*calls, []string{"core", "clear"}) {
		t.Fatalf("empty clear err=%v calls=%v", err, *calls)
	}
	*calls = nil
	if err := c.refresh(context.Background(), service, scopedControllerRequest(config, network, result), result); err != nil || !reflect.DeepEqual(*calls, []string{"core"}) {
		t.Fatalf("unowned empty cohort cleared unrelated scopes: %v %v", err, *calls)
	}
}

func TestScopedControllerCancellationAfterPublicationRetainsAcknowledgedToken(t *testing.T) {
	c, service, config, network, result, _ := scopedControllerFixture(t)
	ctx, cancel := context.WithCancel(context.Background())
	c.ports.install = func(context.Context, *native.ScopedEnhancementExecutionCollection, *native.ScopedEnhancementExecutionCollection) error {
		cancel()
		return nil
	}
	if err := c.refresh(ctx, service, scopedControllerRequest(config, network, result), result); !errors.Is(err, context.Canceled) || c.owned == nil {
		t.Fatalf("acknowledged publication lost after cancellation: %v", err)
	}
}

func TestScopedControllerRejectsInvalidContextAndConcurrentRefreshBeforeIssuance(t *testing.T) {
	c, service, config, network, result, calls := scopedControllerFixture(t)
	c.mu.Lock()
	if err := c.refresh(context.Background(), service, scopedControllerRequest(config, network, result), result); err == nil || len(*calls) != 0 {
		t.Fatal("concurrent refresh issued authority")
	}
	c.mu.Unlock()
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	for _, candidate := range []context.Context{nil, ctx} {
		if err := c.refresh(candidate, service, scopedControllerRequest(config, network, result), result); err == nil || len(*calls) != 0 {
			t.Fatal("cancelled refresh reached issuance")
		}
	}
	for name, mutate := range map[string]func(*appservice.RuntimeEnhancementExecutionCollectionRequest){
		"foreign_profile":         func(r *appservice.RuntimeEnhancementExecutionCollectionRequest) { r.ProfileID = "foreign" },
		"foreign_state_version":   func(r *appservice.RuntimeEnhancementExecutionCollectionRequest) { r.ExpectedStateVersion.Generation++ },
		"foreign_catalog":         func(r *appservice.RuntimeEnhancementExecutionCollectionRequest) { r.CatalogIdentitySHA256 = "foreign" },
		"missing_network":         func(r *appservice.RuntimeEnhancementExecutionCollectionRequest) { r.NetworkContext = nil },
		"missing_config_revision": func(r *appservice.RuntimeEnhancementExecutionCollectionRequest) { r.ExpectedConfigurationRevision = "" },
	} {
		t.Run(name, func(t *testing.T) {
			request := scopedControllerRequest(config, network, result)
			mutate(&request)
			if err := c.refresh(context.Background(), service, request, result); err == nil || len(*calls) != 0 {
				t.Fatal("unvalidated request borrowed canonical result or reached Core issuance")
			}
		})
	}
	result.Snapshot.CatalogExecution = nil
	if err := c.refresh(context.Background(), service, scopedControllerRequest(config, network, result), result); err == nil || len(*calls) != 0 {
		t.Fatal("noncatalog projection reached issuance")
	}
}

type scopedControllerTestOutcome struct{}

type scopedControllerDatagramOutcome struct {
	scopedControllerTestOutcome
	kind    string
	pending bool
}

func (w *scopedControllerDatagramOutcome) Facts() appservice.RuntimeEnhancementTargetOutcome {
	return appservice.RuntimeEnhancementTargetOutcome{Kind: w.kind}
}

func (w *scopedControllerDatagramOutcome) DatagramObservationPending() bool { return w.pending }

func TestScopedControllerRetriesUnsettledQUICInitialTimeout(t *testing.T) {
	witness := &scopedControllerDatagramOutcome{kind: "quic_initial_timeout", pending: true}
	if !scopedUnsettledTerminal(witness) {
		t.Fatal("controller dropped a native timeout awaiting durable settlement")
	}
	witness.pending = false
	if scopedUnsettledTerminal(witness) {
		t.Fatal("controller retried a settled timeout")
	}
	witness.kind, witness.pending = "association_closed", true
	if scopedUnsettledTerminal(witness) || scopedUnsettledNonFlowFailure(witness) {
		t.Fatal("ordinary UDP closure entered failure settlement")
	}
}

type scopedControllerTerminalOutcome struct {
	until int64
	flow  *appservice.RuntimeEnhancementTargetFlow
}

func (w *scopedControllerTerminalOutcome) Current() bool { return false }
func (w *scopedControllerTerminalOutcome) Lease() *appservice.RuntimeEnhancementExecutionLease {
	return nil
}
func (w *scopedControllerTerminalOutcome) Facts() appservice.RuntimeEnhancementTargetOutcome {
	return appservice.RuntimeEnhancementTargetOutcome{Kind: "transport_closed", Flow: w.flow}
}
func (w *scopedControllerTerminalOutcome) TerminalObservationRetryUntilUnixMS() int64 { return w.until }
func (w *scopedControllerTerminalOutcome) TerminalObservationPending() bool {
	return time.Now().UnixMilli() < w.until
}

// Literal harness objects here have no Core/native authority. This independently
// verifies controller retry scheduling; real socket/source/ACK tests live in
// mobile/mihomo and Core's actual SQLite rollback tests remain authoritative.
func TestScopedControllerIgnoredTerminalRetriesOriginalRowWithoutDeadlineRebase(t *testing.T) {
	c, service, _, _, _, _ := scopedControllerFixture(t)
	learner := &appservice.RuntimeEnhancementTargetLearner{}
	c.learner, c.service = learner, service
	w := &scopedControllerTerminalOutcome{until: time.Now().Add(40 * time.Millisecond).UnixMilli(), flow: &appservice.RuntimeEnhancementTargetFlow{}}
	drained, attempts := false, 0
	c.ports.learnerCurrent = func(*appservice.RuntimeEnhancementTargetLearner) bool { return false }
	c.ports.drain = func(int) []appservice.RuntimeEnhancementTargetOutcomeWitness {
		if drained {
			return nil
		}
		drained = true
		return []appservice.RuntimeEnhancementTargetOutcomeWitness{w}
	}
	c.ports.ingest = func(_ context.Context, got *appservice.RuntimeEnhancementTargetLearner, rows []appservice.RuntimeEnhancementTargetOutcomeWitness) error {
		attempts++
		if got != learner || len(rows) != 1 || rows[0] != w {
			t.Fatal("retry changed row or learner")
		}
		return nil
	}
	if err := c.flush(context.Background(), service); err == nil || len(c.pending) != 1 || attempts != 1 {
		t.Fatal("ignored terminal treated nil error as ACK")
	}
	originalBudget := c.pendingUntil
	if err := c.flush(context.Background(), service); err == nil || attempts != 2 || c.pendingUntil != originalBudget {
		t.Fatal("exact row retry rebased batch deadline")
	}
	if wait := time.Until(time.UnixMilli(w.until + 2)); wait > 0 {
		time.Sleep(wait)
	}
	if err := c.flush(context.Background(), service); err != nil || attempts != 2 || len(c.pending) != 0 {
		t.Fatal("expired original terminal gained another ingest/ACK", err)
	}
}

// Authorityless orchestration harness; no Core/native issuance or ACK proof.
func TestScopedControllerExpiredMixedBatchRetainsExactFutureTerminalDeadline(t *testing.T) {
	c, service, _, _, _, _ := scopedControllerFixture(t)
	learner := &appservice.RuntimeEnhancementTargetLearner{}
	c.learner, c.service = learner, service
	ordinary := &scopedControllerTestOutcome{}
	terminal := &scopedControllerTerminalOutcome{until: time.Now().Add(time.Second).UnixMilli(), flow: &appservice.RuntimeEnhancementTargetFlow{}}
	deadline := terminal.until
	expiredBatch := time.Now().Add(-time.Millisecond)
	c.pending, c.pendingLearner, c.pendingUntil = []appservice.RuntimeEnhancementTargetOutcomeWitness{ordinary, terminal}, learner, expiredBatch
	c.ports.drain = func(int) []appservice.RuntimeEnhancementTargetOutcomeWitness { return nil }
	c.ports.learnerCurrent = func(*appservice.RuntimeEnhancementTargetLearner) bool { return false }
	attempts := 0
	c.ports.ingest = func(_ context.Context, got *appservice.RuntimeEnhancementTargetLearner, rows []appservice.RuntimeEnhancementTargetOutcomeWitness) error {
		attempts++
		if got != learner || len(rows) != 1 || rows[0] != terminal {
			t.Fatal("expired ordinary row survived or terminal changed")
		}
		return nil // A nil return is deliberately not settlement ACK.
	}
	for want := 1; want <= 2; want++ {
		if err := c.flush(context.Background(), service); err == nil || attempts != want || len(c.pending) != 1 || c.pending[0] != terminal ||
			c.pendingLearner != learner || terminal.until != deadline || !c.pendingUntil.Equal(expiredBatch) {
			t.Fatal("expired batch discarded original future terminal or rebased custody", err, attempts)
		}
	}
}

func (scopedControllerTestOutcome) Current() bool                                       { return false }
func (scopedControllerTestOutcome) Lease() *appservice.RuntimeEnhancementExecutionLease { return nil }
func (scopedControllerTestOutcome) Facts() appservice.RuntimeEnhancementTargetOutcome {
	return appservice.RuntimeEnhancementTargetOutcome{}
}

func TestScopedControllerFlushUsesOwnedLearnerAndBoundedOpaqueBatches(t *testing.T) {
	c, service, _, _, _, _ := scopedControllerFixture(t)
	learner := &appservice.RuntimeEnhancementTargetLearner{}
	c.learner, c.service = learner, service
	remaining, drained, ingested := 300, 0, 0
	c.ports.learnerCurrent = func(got *appservice.RuntimeEnhancementTargetLearner) bool {
		if got != learner {
			t.Fatal("flush substituted learner")
		}
		return true
	}
	c.ports.drain = func(limit int) []appservice.RuntimeEnhancementTargetOutcomeWitness {
		if limit != 64 {
			t.Fatal("native dequeue not bounded by Core batch limit")
		}
		count := min(limit, remaining)
		remaining -= count
		drained += count
		out := make([]appservice.RuntimeEnhancementTargetOutcomeWitness, count)
		for i := range out {
			out[i] = scopedControllerTestOutcome{}
		}
		return out
	}
	c.ports.ingest = func(ctx context.Context, got *appservice.RuntimeEnhancementTargetLearner, out []appservice.RuntimeEnhancementTargetOutcomeWitness) error {
		if got != learner || ctx.Err() != nil || len(out) > 64 {
			t.Fatal("flush lost exact learner or batch context")
		}
		ingested += len(out)
		return nil
	}
	other := appservice.New()
	t.Cleanup(func() { _ = other.Close() })
	if err := c.flush(context.Background(), other); err != nil || drained != 0 {
		t.Fatal("foreign Service drained owned facts")
	}
	if err := c.flush(context.Background(), service); err != nil || drained != 256 || ingested != 256 || remaining != 44 {
		t.Fatalf("unbounded/lost flush: %v drained=%d ingested=%d remaining=%d", err, drained, ingested, remaining)
	}
	// These authorityless witnesses deliberately never enter real Core. A stale
	// learner is disposal-only; no old receipts are reassigned to a fresh source.
	c.ports.learnerCurrent = func(*appservice.RuntimeEnhancementTargetLearner) bool { return false }
	if err := c.flush(context.Background(), service); err == nil || remaining != 0 || ingested != 256 || len(c.pending) != 44 {
		t.Fatal("current-false receipt reached learner or lost bounded retry")
	}
	c.pendingUntil = time.Now().Add(-time.Millisecond)
	if err := c.flush(context.Background(), service); err != nil || len(c.pending) != 0 || ingested != 256 {
		t.Fatal("stale bounded batch blocked new catalog forever or became failure")
	}
}

func TestScopedControllerPendingRetryPreservesExactWitnessAndNeverTransfersLearner(t *testing.T) {
	c, service, _, _, _, _ := scopedControllerFixture(t)
	learner := &appservice.RuntimeEnhancementTargetLearner{}
	c.learner, c.service = learner, service
	witness := &scopedControllerTestOutcome{}
	drains, attempts := 0, 0
	c.ports.learnerCurrent = func(*appservice.RuntimeEnhancementTargetLearner) bool { return true }
	c.ports.drain = func(int) []appservice.RuntimeEnhancementTargetOutcomeWitness {
		drains++
		if drains == 1 {
			return []appservice.RuntimeEnhancementTargetOutcomeWitness{witness}
		}
		return nil
	}
	c.ports.ingest = func(_ context.Context, got *appservice.RuntimeEnhancementTargetLearner, out []appservice.RuntimeEnhancementTargetOutcomeWitness) error {
		attempts++
		if got != learner || len(out) != 1 || out[0] != witness {
			t.Fatal("retry changed custody or assigned receipt to another learner")
		}
		if attempts == 1 {
			return context.DeadlineExceeded
		}
		return nil
	}
	if err := c.flush(context.Background(), service); !errors.Is(err, context.DeadlineExceeded) || len(c.pending) != 1 {
		t.Fatal("transient writer contention lost actual dequeued receipt")
	}
	until := c.pendingUntil
	if err := c.flush(context.Background(), service); err != nil || attempts != 2 || drains != 1 || len(c.pending) != 0 {
		t.Fatal("bounded exact pending batch not retried", err)
	}
	// A reissue must not recover facts using a new lease/learner or new deadline.
	c.pending, c.pendingLearner, c.pendingUntil = []appservice.RuntimeEnhancementTargetOutcomeWitness{witness}, learner, until
	c.learner = &appservice.RuntimeEnhancementTargetLearner{}
	if err := c.flush(context.Background(), service); err != nil || attempts != 2 || len(c.pending) != 0 {
		t.Fatal("old pending receipt transferred to a replacement learner")
	}
}

func TestScopedControllerWorkerRetriesBusyWakeAndRemainsSingleLane(t *testing.T) {
	c, service, _, _, _, _ := scopedControllerFixture(t)
	c.learner, c.service = &appservice.RuntimeEnhancementTargetLearner{}, service
	wake := make(chan struct{}, 1)
	done := make(chan struct{})
	var pending, ingested atomic.Int32
	pending.Store(1)
	c.ports.learnerCurrent = func(*appservice.RuntimeEnhancementTargetLearner) bool { return true }
	c.ports.drain = func(int) []appservice.RuntimeEnhancementTargetOutcomeWitness {
		if pending.Swap(0) == 1 {
			return []appservice.RuntimeEnhancementTargetOutcomeWitness{scopedControllerTestOutcome{}}
		}
		return nil
	}
	c.ports.ingest = func(context.Context, *appservice.RuntimeEnhancementTargetLearner, []appservice.RuntimeEnhancementTargetOutcomeWitness) error {
		ingested.Add(1)
		return nil
	}
	c.mu.Lock()
	go func() { defer close(done); c.runWorker(wake) }()
	wake <- struct{}{}
	time.Sleep(10 * time.Millisecond)
	if ingested.Load() != 0 {
		c.mu.Unlock()
		t.Fatal("worker bypassed controller serialization")
	}
	c.mu.Unlock()
	deadline := time.After(time.Second)
	for ingested.Load() == 0 {
		select {
		case <-deadline:
			close(wake)
			<-done
			t.Fatal("busy wake lost its bounded retry")
		case <-time.After(10 * time.Millisecond):
		}
	}
	close(wake)
	<-done
	if ingested.Load() != 1 {
		t.Fatal("single native receipt ingested more than once")
	}
}
