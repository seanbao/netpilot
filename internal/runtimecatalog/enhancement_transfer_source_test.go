package runtimecatalog

import (
	"context"
	"errors"
	"reflect"
	"testing"

	"github.com/seanbao/netpilot/internal/appservice"
)

// Port composition tests, not native registry or execution evidence.
func TestScopedTransferCurrentPortMissingOrCancelledIsUnknown(t *testing.T) {
	calls := 0
	r := NewReader(NativePort{}).(appservice.RuntimeEnhancementTargetTransferCurrentReader)
	v, err := r.ReadRuntimeEnhancementTargetTransferCurrent(context.Background(), appservice.RuntimeEnhancementTargetTransferCurrentRequest{})
	if err == nil || v.SourceCurrent != nil || v.Trial != nil {
		t.Fatal("missing native port fabricated current source or zero allowance")
	}
	r = NewReader(NativePort{TransferCurrentRead: func(context.Context, appservice.RuntimeEnhancementTargetTransferCurrentRequest) (appservice.RuntimeEnhancementTargetTransferCurrentObservation, error) {
		calls++
		return appservice.RuntimeEnhancementTargetTransferCurrentObservation{}, nil
	}}).(appservice.RuntimeEnhancementTargetTransferCurrentReader)
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	for _, ctx := range []context.Context{nil, ctx} {
		v, err := r.ReadRuntimeEnhancementTargetTransferCurrent(ctx, appservice.RuntimeEnhancementTargetTransferCurrentRequest{})
		if err == nil || calls != 0 || v.SourceCurrent != nil || v.Trial != nil {
			t.Fatal("cancelled composition called native or invented status")
		}
	}
}

func TestScopedTransferCurrentPortForwardsExactPrivatePointerAndOriginalFacts(t *testing.T) {
	trial := &appservice.RuntimeEnhancementTransferTrial{} // Unissued; forwarding cannot grant it.
	want := appservice.RuntimeEnhancementTargetTransferCurrentRequest{ProfileID: "profile", RecordID: "record", ScopeSHA256: "scope", Trial: trial}
	known := false
	used, active, remaining := uint32(3), uint32(0), uint32(0)
	wantResult := appservice.RuntimeEnhancementTargetTransferCurrentObservation{SourceCurrent: &known, ObservedAtUnixMS: 29,
		Trial: &appservice.RuntimeEnhancementTrialBudgetObservation{IdentitySHA256: "original", ObservedAtUnixMS: 17, UsedConnections: &used, ActiveConnections: &active, RemainingConnections: &remaining}}
	failure := errors.New("native current source unavailable")
	calls := 0
	r := NewReader(NativePort{TransferCurrentRead: func(ctx context.Context, q appservice.RuntimeEnhancementTargetTransferCurrentRequest) (appservice.RuntimeEnhancementTargetTransferCurrentObservation, error) {
		if !reflect.DeepEqual(q, want) || q.Trial != trial || ctx.Err() != nil {
			t.Fatal("port changed exact source or reconstructed trial custody")
		}
		calls++
		return wantResult, failure
	}}).(appservice.RuntimeEnhancementTargetTransferCurrentReader)
	v, err := r.ReadRuntimeEnhancementTargetTransferCurrent(context.Background(), want)
	if !errors.Is(err, failure) || calls != 1 || v.SourceCurrent == nil || *v.SourceCurrent || v.Trial != wantResult.Trial || v.ObservedAtUnixMS != 29 || v.Trial.ObservedAtUnixMS != 17 {
		t.Fatal("port hidden source error, renewed original times or invented remaining credit")
	}
}
