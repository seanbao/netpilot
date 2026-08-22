package runtimecatalog

import (
	"context"
	"errors"
	"testing"

	"github.com/seanbao/netpilot/internal/appservice"
	"github.com/seanbao/netpilot/internal/routing"
)

type scopedTemporaryPortWitness struct {
	currentChecks int
	grant         *appservice.RuntimeEnhancementExecutionLease
}

func (w *scopedTemporaryPortWitness) NativeCurrent() bool { w.currentChecks++; return true }
func (w *scopedTemporaryPortWitness) Grant() *appservice.RuntimeEnhancementExecutionLease {
	return w.grant
}
func (*scopedTemporaryPortWitness) Facts() appservice.RuntimeTemporaryTargetScopedPreparedFacts {
	return appservice.RuntimeTemporaryTargetScopedPreparedFacts{}
}

type scopedTemporaryInstallationPortWitness struct{}

func (*scopedTemporaryInstallationPortWitness) NativeCurrent() bool { return true }
func (*scopedTemporaryInstallationPortWitness) Facts() appservice.RuntimeTemporaryTargetScopedInstallationFacts {
	return appservice.RuntimeTemporaryTargetScopedInstallationFacts{}
}
func (*scopedTemporaryInstallationPortWitness) Installed() []*appservice.RuntimeTemporaryTargetScopedExecutionLease {
	return nil
}

type scopedTemporaryComparisonPortWitness struct{}

func (*scopedTemporaryComparisonPortWitness) NativeCurrent() bool { return true }
func (*scopedTemporaryComparisonPortWitness) Facts() appservice.RuntimeTemporaryTargetScopedComparisonFacts {
	return appservice.RuntimeTemporaryTargetScopedComparisonFacts{}
}

func TestScopedTemporaryReaderDelegatesOriginalOpaqueWitnessesWithoutInspectingOrJSON(t *testing.T) {
	grant := &appservice.RuntimeEnhancementExecutionLease{} // Inert shape; this test grants nothing.
	prepared := &scopedTemporaryPortWitness{grant: grant}
	installed := &scopedTemporaryInstallationPortWitness{}
	comparison := &scopedTemporaryComparisonPortWitness{}
	legacyCalls, calls := 0, 0
	reader := &temporaryTargetReader{port: TemporaryTargetNativePort{
		Read: func() (string, error) { legacyCalls++; return "{}", nil },
		PrepareScoped: func(_ context.Context, r appservice.RuntimeTemporaryTargetScopedPrepareRequest) (appservice.RuntimeTemporaryTargetScopedPreparedWitness, error) {
			calls++
			if r.Grant != grant || r.ObservationReference != "actual-reference" {
				t.Fatal("original opaque grant/reference changed")
			}
			return prepared, nil
		},
		ReadScopedExecution: func(_ context.Context, profile string) (appservice.RuntimeTemporaryTargetScopedInstallationWitness, error) {
			calls++
			if profile != "p" {
				t.Fatal(profile)
			}
			return installed, nil
		},
		ReadScopedComparison: func(_ context.Context, ref string) (appservice.RuntimeTemporaryTargetScopedComparisonWitness, error) {
			calls++
			if ref != "actual-completed-reference" {
				t.Fatal(ref)
			}
			return comparison, nil
		},
	}}
	if w, err := reader.PrepareRuntimeTemporaryTargetScoped(context.Background(), appservice.RuntimeTemporaryTargetScopedPrepareRequest{Grant: grant, ObservationReference: "actual-reference"}); err != nil || w != prepared {
		t.Fatal("private prepared object was reconstructed", err)
	}
	if w, err := reader.ReadRuntimeTemporaryTargetScopedExecution(context.Background(), "p"); err != nil || w != installed {
		t.Fatal("actual installation object was reconstructed", err)
	}
	if w, err := reader.ReadRuntimeTemporaryTargetScopedComparison(context.Background(), "actual-completed-reference"); err != nil || w != comparison {
		t.Fatal("actual completed job object was reconstructed", err)
	}
	if calls != 3 || prepared.currentChecks != 0 || legacyCalls != 0 {
		t.Fatal("transport inspected authority, probed or borrowed legacy JSON")
	}
}

func TestScopedTemporaryReaderMissingAndCancelledPortsFailClosedWithoutFallback(t *testing.T) {
	r := &temporaryTargetReader{}
	if v, err := r.PrepareRuntimeTemporaryTargetScoped(context.Background(), appservice.RuntimeTemporaryTargetScopedPrepareRequest{}); v != nil || !errors.Is(err, appservice.ErrRuntimeTemporaryTargetRouteSource) {
		t.Fatal(v, err)
	}
	if v, err := r.ReadRuntimeTemporaryTargetScopedExecution(context.Background(), "p"); v != nil || !errors.Is(err, appservice.ErrRuntimeTemporaryTargetRouteSource) {
		t.Fatal(v, err)
	}
	if v, err := r.ReadRuntimeTemporaryTargetScopedComparison(context.Background(), "ref"); v != nil || !errors.Is(err, appservice.ErrRuntimeTemporaryTargetRouteSource) {
		t.Fatal(v, err)
	}
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	if v, err := r.PrepareRuntimeTemporaryTargetScoped(ctx, appservice.RuntimeTemporaryTargetScopedPrepareRequest{}); v != nil || !errors.Is(err, context.Canceled) {
		t.Fatal(v, err)
	}
	if v, err := r.ReadRuntimeTemporaryTargetScopedExecution(ctx, "p"); v != nil || !errors.Is(err, context.Canceled) {
		t.Fatal(v, err)
	}
	if v, err := r.ReadRuntimeTemporaryTargetScopedComparison(ctx, "ref"); v != nil || !errors.Is(err, context.Canceled) {
		t.Fatal(v, err)
	}
}

func TestScopedTemporaryReaderCancellationAfterProducerDoesNotExposeReturnedWitness(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	r := &temporaryTargetReader{port: TemporaryTargetNativePort{PrepareScoped: func(context.Context, appservice.RuntimeTemporaryTargetScopedPrepareRequest) (appservice.RuntimeTemporaryTargetScopedPreparedWitness, error) {
		cancel()
		return &scopedTemporaryPortWitness{}, nil
	}}}
	if v, err := r.PrepareRuntimeTemporaryTargetScoped(ctx, appservice.RuntimeTemporaryTargetScopedPrepareRequest{}); v != nil || !errors.Is(err, context.Canceled) {
		t.Fatal(v, err)
	}
}

func TestScopedTemporaryComparisonPreparePreservesOriginalRequestAcrossPersistentDecorator(t *testing.T) {
	for _, persistent := range []bool{false, true} {
		t.Run(map[bool]string{false: "temporary", true: "persistent"}[persistent], func(t *testing.T) {
			grant := &appservice.RuntimeEnhancementExecutionLease{} // Inert; no execution authority.
			prepared := &scopedTemporaryPortWitness{grant: grant}
			request := appservice.RuntimeTemporaryTargetScopedComparisonPrepareRequest{
				ComparisonReference: "original-completed-job", SelectedCandidateReference: "original-opaque-branch",
				ObservationReference: "original-observation", Grant: grant,
				Target: routing.TargetIdentity{Kind: routing.TargetDomain, Value: "target.example", Port: 443, Protocol: routing.TargetTCP, Family: routing.TargetFamilyAny},
			}
			record := &appservice.RuntimeTemporaryTargetScopedRecordAuthority{} // Opaque inert identity only.
			recordRequest := appservice.RuntimeTemporaryTargetScopedRecordPrepareRequest{Record: record, Grant: grant}
			calls, fallbackCalls := 0, 0
			base := NewTemporaryTargetReader(TemporaryTargetNativePort{
				PrepareComparison: func(ctx context.Context, got appservice.RuntimeTemporaryTargetScopedComparisonPrepareRequest) (appservice.RuntimeTemporaryTargetScopedPreparedWitness, error) {
					calls++
					if ctx != t.Context() || got != request {
						t.Fatal("original context, refs, target or opaque grant changed")
					}
					return prepared, nil
				},
				PrepareRecord: func(ctx context.Context, got appservice.RuntimeTemporaryTargetScopedRecordPrepareRequest) (appservice.RuntimeTemporaryTargetScopedPreparedWitness, error) {
					calls++
					if ctx != t.Context() || got != recordRequest {
						t.Fatal("committed record authority or fresh opaque grant changed")
					}
					return prepared, nil
				},
				PrepareScoped: func(context.Context, appservice.RuntimeTemporaryTargetScopedPrepareRequest) (appservice.RuntimeTemporaryTargetScopedPreparedWitness, error) {
					fallbackCalls++
					return prepared, nil
				},
				Read: func() (string, error) { fallbackCalls++; return "{}", nil },
			})
			if persistent {
				base = NewScopedPersistentRepairReader(base, ScopedPersistentRepairNativePort{})
			}
			reader := base.(appservice.RuntimeTemporaryTargetScopedComparisonPrepareReader)
			if got, err := reader.PrepareRuntimeTemporaryTargetScopedComparison(t.Context(), request); err != nil || got != prepared {
				t.Fatal("comparison producer witness was replaced", got, err)
			}
			if got, err := base.(appservice.RuntimeTemporaryTargetScopedRecordPrepareReader).PrepareRuntimeTemporaryTargetScopedRecord(t.Context(), recordRequest); err != nil || got != prepared {
				t.Fatal("committed record producer witness was replaced", got, err)
			}
			if calls != 2 || fallbackCalls != 0 || prepared.currentChecks != 0 {
				t.Fatal("comparison transport recaptured or inspected native authority", calls, fallbackCalls, prepared.currentChecks)
			}
		})
	}
}

func TestScopedTemporaryRecordPrepareMissingAndCancelledNeverUsesOtherProducer(t *testing.T) {
	for _, persistent := range []bool{false, true} {
		for _, scenario := range []string{"missing", "missing-witness", "cancelled-before", "cancelled-after"} {
			t.Run(map[bool]string{false: "temporary/", true: "persistent/"}[persistent]+scenario, func(t *testing.T) {
				ctx, cancel := context.WithCancel(t.Context())
				defer cancel()
				fallbackCalls := 0
				port := TemporaryTargetNativePort{PrepareComparison: func(context.Context, appservice.RuntimeTemporaryTargetScopedComparisonPrepareRequest) (appservice.RuntimeTemporaryTargetScopedPreparedWitness, error) {
					fallbackCalls++
					return &scopedTemporaryPortWitness{}, nil
				}}
				if scenario != "missing" {
					port.PrepareRecord = func(context.Context, appservice.RuntimeTemporaryTargetScopedRecordPrepareRequest) (appservice.RuntimeTemporaryTargetScopedPreparedWitness, error) {
						if scenario == "cancelled-after" {
							cancel()
							return &scopedTemporaryPortWitness{}, nil
						}
						return nil, nil
					}
				}
				if scenario == "cancelled-before" {
					cancel()
				}
				base := NewTemporaryTargetReader(port)
				if persistent {
					base = NewScopedPersistentRepairReader(base, ScopedPersistentRepairNativePort{})
				}
				got, err := base.(appservice.RuntimeTemporaryTargetScopedRecordPrepareReader).PrepareRuntimeTemporaryTargetScopedRecord(ctx, appservice.RuntimeTemporaryTargetScopedRecordPrepareRequest{})
				want := appservice.ErrRuntimeTemporaryTargetRouteSource
				if scenario == "cancelled-before" || scenario == "cancelled-after" {
					want = context.Canceled
				}
				if got != nil || !errors.Is(err, want) || fallbackCalls != 0 {
					t.Fatal("record producer admitted missing/cancelled authority or borrowed a comparison", got, err, fallbackCalls)
				}
			})
		}
	}
}

func TestScopedTemporaryComparisonPrepareMissingErrorAndCancellationNeverFallback(t *testing.T) {
	for _, persistent := range []bool{false, true} {
		for _, scenario := range []string{"missing", "nil-context", "cancelled-before", "cancelled-after", "producer-error", "missing-witness"} {
			t.Run(map[bool]string{false: "temporary/", true: "persistent/"}[persistent]+scenario, func(t *testing.T) {
				ctx, cancel := context.WithCancel(t.Context())
				defer cancel()
				var requestContext context.Context = ctx
				calls, fallbackCalls := 0, 0
				want := appservice.ErrRuntimeTemporaryTargetRouteSource
				if scenario == "cancelled-before" || scenario == "cancelled-after" {
					want = context.Canceled
				}
				port := TemporaryTargetNativePort{
					PrepareScoped: func(context.Context, appservice.RuntimeTemporaryTargetScopedPrepareRequest) (appservice.RuntimeTemporaryTargetScopedPreparedWitness, error) {
						fallbackCalls++
						return &scopedTemporaryPortWitness{}, nil
					},
					Read: func() (string, error) { fallbackCalls++; return "{}", nil },
				}
				if scenario != "missing" {
					port.PrepareComparison = func(context.Context, appservice.RuntimeTemporaryTargetScopedComparisonPrepareRequest) (appservice.RuntimeTemporaryTargetScopedPreparedWitness, error) {
						calls++
						if scenario == "cancelled-after" {
							cancel()
							return &scopedTemporaryPortWitness{}, nil
						}
						if scenario == "producer-error" {
							return nil, want
						}
						return nil, nil
					}
				}
				if scenario == "nil-context" {
					requestContext = nil
				} else if scenario == "cancelled-before" {
					cancel()
				}
				base := NewTemporaryTargetReader(port)
				if persistent {
					base = NewScopedPersistentRepairReader(base, ScopedPersistentRepairNativePort{})
				}
				got, err := base.(appservice.RuntimeTemporaryTargetScopedComparisonPrepareReader).
					PrepareRuntimeTemporaryTargetScopedComparison(requestContext, appservice.RuntimeTemporaryTargetScopedComparisonPrepareRequest{})
				if got != nil || !errors.Is(err, want) || fallbackCalls != 0 {
					t.Fatal("missing/error/cancelled producer exposed a witness or borrowed legacy authority", got, err, fallbackCalls)
				}
				wantCalls := 0
				if scenario == "cancelled-after" || scenario == "producer-error" || scenario == "missing-witness" {
					wantCalls = 1
				}
				if calls != wantCalls {
					t.Fatal("comparison producer invoked with invalid context", calls, wantCalls)
				}
			})
		}
	}
	// Hiding the optional method must not let the persistent wrapper use the
	// embedded ordinary preparation as a substitute comparison producer.
	base := struct {
		appservice.RuntimeTemporaryTargetRouteAuthorityReader
	}{NewTemporaryTargetReader(TemporaryTargetNativePort{})}
	wrapped := NewScopedPersistentRepairReader(base, ScopedPersistentRepairNativePort{}).(appservice.RuntimeTemporaryTargetScopedComparisonPrepareReader)
	if got, err := wrapped.PrepareRuntimeTemporaryTargetScopedComparison(t.Context(), appservice.RuntimeTemporaryTargetScopedComparisonPrepareRequest{}); got != nil || !errors.Is(err, appservice.ErrRuntimeTemporaryTargetRouteSource) {
		t.Fatal("missing optional comparison port did not fail closed", got, err)
	}
}
