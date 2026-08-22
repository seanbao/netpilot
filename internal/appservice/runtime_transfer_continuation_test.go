package appservice

import (
	"context"
	"fmt"
	"reflect"
	"strings"
	"testing"
	"time"

	"github.com/seanbao/netpilot/internal/model"
	"github.com/seanbao/netpilot/internal/routing"
)

// Public admission and report seams, with real elapsed fixture windows. This
// proves Core behavior, not native throughput or Android download completion.
func continuationReport(t *testing.T, svc *Service, req RuntimeCatalogPlanRequest, plans RuntimeCatalogPlanResult, row uint32, path routing.BoundPathRef, n int, rate int64, rawFirst bool) model.RuntimeObservation {
	t.Helper()
	event := runtimeCatalogTestEvent(t, plans, row, plans.TargetPlans[0].Binding.TargetIdentity.Value, runtimeTargetPathName(path),
		strings.Repeat("b", 32)+fmt.Sprintf(":%d", n), "returned_connection", time.Now().UnixMilli())
	event.DestinationIP, event.AdapterChain = "198.51.100.1", []string{"DIRECT"}
	if path.Type != routing.PathTypeDirect {
		event.AdapterChain, event.ActualAdapter = []string{"node-a", "AUTO"}, "node-a"
	}
	raw := catalogTransferRaw(event, req.ProfileID, 3)
	for i := range raw.Transfer.Windows {
		raw.Transfer.Windows[i].DownloadStartBytes = int64(i) * rate
		raw.Transfer.Windows[i].DownloadEndBytes = int64(i+1) * rate
	}
	raw.DownloadBytes = 3 * rate
	admit := func() {
		time.Sleep(time.Until(time.Unix(0, event.ObservedUnixNS)))
		if r := runtimeCatalogTestReport(t, svc, req, time.Now().UnixMilli(), event); r.AcceptedCount != 1 {
			t.Fatal("continuation admission", r)
		}
	}
	if !rawFirst {
		admit()
	}
	time.Sleep(time.Until(time.Unix(0, raw.Transfer.Windows[2].ObservedUnixNS)) + 10*time.Millisecond)
	if rawFirst {
		before := cloneRuntimeTargetLearning(svc.stateStore().state.RuntimeTargetLearning)
		reportTargetTransferFixture(t, svc, raw, false)
		if !reflect.DeepEqual(before.TransferDecisions, svc.stateStore().state.RuntimeTargetLearning.TransferDecisions) {
			t.Fatal("unadmitted window altered evidence")
		}
		admit()
	}
	return raw
}

func TestTransferContinuationRepeatedReversalsUseLatestEvidence(t *testing.T) {
	currentScopedContinuationRepeatedReversals(t)
}

// Retained historical body for source-fidelity audit, not executable authority.
func legacyTransferContinuationRepeatedReversals(t *testing.T) {
	for _, row := range []uint32{0, 1} {
		for _, rawFirst := range []bool{false, true} {
			t.Run(fmt.Sprintf("row%d-rawFirst%t", row, rawFirst), func(t *testing.T) {
				t.Parallel()
				store, err := newFileStore(t.TempDir())
				if err != nil {
					t.Fatal(err)
				}
				svc, req, _, _, plans, reports := promotedTransferFixture(t, store, row)
				defer svc.Close()
				original := cloneRuntimeTargetLearning(store.state.RuntimeTargetLearning).TransferDecisions[0]
				guard := plans.TargetPlans[0].TransferPathGuard
				baseline, candidate := *original.Baseline, original.Trial.Candidate
				phases := []struct {
					path         routing.BoundPathRef
					rate         int64
					want         routing.BoundPathRef
					upper, lower uint64
				}{
					{candidate, 128_000, baseline, 128_000, 256_000},
					{baseline, 64_000, candidate, 64_000, 128_000},
					{candidate, 32_000, baseline, 32_000, 64_000},
					{baseline, 32_000, baseline, 0, 0}, // equal intervals withdraw, no invented opposite advantage
					{baseline, 128_000, baseline, 32_000, 128_000},
				}
				var firstReviews []runtimeTransferReview
				for phase, p := range phases {
					for n := 1; n <= 3; n++ {
						raw := continuationReport(t, svc, req, plans, row, p.path, phase*3+n, p.rate, rawFirst)
						reportTargetTransferFixture(t, svc, raw, false)
						reports = append(reports, raw)
						req.NowUnixMS = time.Now().UnixMilli()
						plans = runtimeCatalogTestBuild(t, svc, req)
						d := store.state.RuntimeTargetLearning.TransferDecisions[0]
						if !reflect.DeepEqual(original.Samples, d.Samples) || !reflect.DeepEqual(original.Trial, d.Trial) ||
							!reflect.DeepEqual(original.Baseline, d.Baseline) || original.CreatedUnixMS != d.CreatedUnixMS || original.ValidUntilUnixMS != d.ValidUntilUnixMS || original.RelearnAfterUnixMS != d.RelearnAfterUnixMS {
							t.Fatal("continuation changed immutable cohort, identity, lifetime or allowance")
						}
						if err := validateRuntimeTransferDecisions(store.state.RuntimeTargetLearning); err != nil {
							t.Fatalf("phase %d stream %d: %v", phase, n, err)
						}
						if phase > 0 {
							if !reflect.DeepEqual(firstReviews, d.Reviews) || d.ReviewContinuation == nil {
								t.Fatal("continuation overwrote first review history")
							}
							wantGeneration := uint32(phase)
							if n == 3 {
								wantGeneration++
							}
							if d.ReviewContinuation.Generation != wantGeneration {
								t.Fatal("wrong evidence generation", d.ReviewContinuation.Generation, wantGeneration)
							}
						}
						if n < 3 {
							continue
						}
						if phase == 0 {
							firstReviews = cloneRuntimeTargetLearning(store.state.RuntimeTargetLearning).TransferDecisions[0].Reviews
						}
						comparison := runtimeTransferComparison(store.state.RuntimeTargetLearning, d.Binding, req.NowUnixMS)
						if p.lower == 0 {
							if comparison != nil || plans.TargetPlans[0].Plan.ReasonCode == routing.RoutePlanReasonTargetTransfer {
								t.Fatal("equal intervals recovered stale preference")
							}
						} else if comparison == nil || comparison.Candidate != p.want || comparison.BaselineUpperBPS != p.upper || comparison.CandidateLowerBPS != p.lower || plans.TargetPlans[0].Plan.Primary != p.want {
							t.Fatalf("phase %d reused superseded samples or failed routing: comparison=%+v plan=%+v", phase, comparison, plans.TargetPlans[0].Plan)
						}
						if plans.TargetPlans[0].TransferTrial != nil {
							t.Fatal("new review reissued credits")
						}
						if g := plans.TargetPlans[0].TransferPathGuard; g != nil && !reflect.DeepEqual(g, guard) {
							t.Fatal("review minted another native guard")
						}
						loaded, err := store.coreState.Load()
						if err != nil || !reflect.DeepEqual(loaded.state.RuntimeTargetLearning.TransferDecisions, store.state.RuntimeTargetLearning.TransferDecisions) {
							t.Fatal("persisted comparison/watermarks lost", err)
						}
					}
				}
				before := cloneRuntimeTargetLearning(store.state.RuntimeTargetLearning)
				version := store.versionLocked()
				for _, raw := range reports {
					reportTargetTransferFixture(t, svc, raw, true)
				}
				if !reflect.DeepEqual(before, store.state.RuntimeTargetLearning) || store.versionLocked() != version {
					t.Fatal("history replay changed current evidence")
				}
				if runtimeTransferComparison(before, before.TransferDecisions[0].Binding, original.ValidUntilUnixMS) != nil {
					t.Fatal("continuation renewed original TTL")
				}
				testTransferContinuationCorruption(t, before)
				changed := changedTransferReport(t, svc, req, plans, row, baseline, true, rawFirst)
				reportTargetTransferFixture(t, svc, changed, false)
				req.NowUnixMS = time.Now().UnixMilli()
				plans = runtimeCatalogTestBuild(t, svc, req)
				d := store.state.RuntimeTargetLearning.TransferDecisions[0]
				if d.ReviewInvalidatedBy == nil || runtimeTransferComparison(store.state.RuntimeTargetLearning, d.Binding, req.NowUnixMS) != nil || plans.TargetPlans[0].TransferPathGuard != nil {
					t.Fatal("actual identity change retained current comparison")
				}
				if err := validateRuntimeTransferDecisions(store.state.RuntimeTargetLearning); err != nil {
					t.Fatal(err)
				}
			})
		}
	}
}

func testTransferContinuationCorruption(t *testing.T, value *runtimeTargetLearningState) {
	t.Helper()
	for name, mutate := range map[string]func(*runtimeTransferDecision){
		"orphan":         func(d *runtimeTransferDecision) { d.RetiredAtUnixMS = 0 },
		"generation":     func(d *runtimeTransferDecision) { d.ReviewContinuation.Generation = 0 },
		"old source":     func(d *runtimeTransferDecision) { d.ReviewContinuation.Latest[0].Source = "initial_baseline" },
		"duplicate path": func(d *runtimeTransferDecision) { d.ReviewContinuation.Latest[1] = d.ReviewContinuation.Latest[0] },
		"old admission":  func(d *runtimeTransferDecision) { d.ReviewContinuation.Latest[0].Samples[0].AdmissionUnixNS = 1 },
		"trial marker": func(d *runtimeTransferDecision) {
			d.ReviewContinuation.Latest[0].Samples[0].Sample.TrialIdentitySHA256 = d.Trial.IdentitySHA256
		},
		"foreign node": func(d *runtimeTransferDecision) {
			d.ReviewContinuation.Latest[0].Samples[0].Sample.AdapterChain = []string{"other"}
		},
		"old floor":          func(d *runtimeTransferDecision) { d.ReviewContinuation.AdmissionFloorUnixNS = 1 },
		"missing watermarks": func(d *runtimeTransferDecision) { d.ReviewContinuation.Pending = nil },
		"forged comparison": func(d *runtimeTransferDecision) {
			d.ReviewContinuation.CurrentComparisonIdentitySHA256 = "sha256:" + strings.Repeat("e", 64)
		},
		"unbounded paths": func(d *runtimeTransferDecision) {
			d.ReviewContinuation.Latest = append(d.ReviewContinuation.Latest, d.ReviewContinuation.Latest[0])
		},
	} {
		bad := cloneRuntimeTargetLearning(value)
		mutate(&bad.TransferDecisions[0])
		if validateRuntimeTransferDecisions(bad) == nil {
			t.Fatal("corrupt continuation accepted", name)
		}
	}
}

func TestTransferContinuationWriteFailureDoesNotPublishPreviousComparison(t *testing.T) {
	currentScopedContinuationWriteFailure(t)
}

// Retained historical body for source-fidelity audit, not executable authority.
func legacyTransferContinuationWriteFailure(t *testing.T) {
	t.Parallel()
	store, err := newFileStore(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	svc, req, _, _, plans, _ := promotedTransferFixture(t, store, 1)
	defer svc.Close()
	original := store.state.RuntimeTargetLearning.TransferDecisions[0]
	for n := 1; n <= 5; n++ {
		path, rate := original.Trial.Candidate, int64(128_000)
		if n > 3 {
			path, rate = *original.Baseline, 64_000
		}
		reportTargetTransferFixture(t, svc, continuationReport(t, svc, req, plans, 1, path, n, rate, false), false)
		req.NowUnixMS = time.Now().UnixMilli()
		plans = runtimeCatalogTestBuild(t, svc, req)
	}
	raw := continuationReport(t, svc, req, plans, 1, *original.Baseline, 6, 64_000, false)
	before := cloneRuntimeTargetLearning(store.state.RuntimeTargetLearning)
	db := store.coreState.history.db
	if _, err := db.Exec("CREATE TRIGGER fail_continuation BEFORE UPDATE ON core_business_state BEGIN SELECT RAISE(ABORT,'injected review failure'); END"); err != nil {
		t.Fatal(err)
	}
	report := withRuntimeObservationReportProvenanceForTest(svc, model.ReportRuntimeObservationRequest{ProfileID: req.ProfileID, Observations: []model.RuntimeObservation{raw}})
	if _, err := svc.ReportRuntimeObservationsWithEvidence(context.Background(), report); err == nil {
		t.Fatal("write failure ignored")
	}
	if !reflect.DeepEqual(before.TransferDecisions, store.state.RuntimeTargetLearning.TransferDecisions) {
		t.Fatal("failed commit partially changed comparison")
	}
	req.ExpectedStateVersion, req.NowUnixMS = store.versionLocked(), time.Now().UnixMilli()
	if result, err := svc.BuildRuntimeCatalogRoutePlans(context.Background(), req); err == nil || len(result.TargetPlans) != 0 {
		t.Fatal("write failure returned executable stale plan")
	}
	if _, err := db.Exec("DROP TRIGGER fail_continuation"); err != nil {
		t.Fatal(err)
	}
	plans = runtimeCatalogTestBuild(t, svc, req)
	if plans.TargetPlans[0].Plan.Primary != original.Trial.Candidate || store.state.RuntimeTargetLearning.TransferDecisions[0].ReviewContinuation.Generation != 2 {
		t.Fatal("retry did not atomically replace current comparison")
	}
}
