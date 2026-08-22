package runtimecatalog

import (
	"context"
	"errors"
	"testing"

	"github.com/seanbao/netpilot/internal/appservice"
)

func TestEnhancementTargetNativePortRequiresEveryActualDelegate(t *testing.T) {
	for i := 0; i < 4; i++ {
		calls := 0
		port := NativePort{
			TargetCaptureRead: func(context.Context, appservice.RuntimeEnhancementTargetCaptureRequest) (appservice.RuntimeEnhancementTargetCapture, error) {
				calls++
				return appservice.RuntimeEnhancementTargetCapture{}, nil
			},
			TargetCaptureValidate: func(context.Context, appservice.RuntimeEnhancementTargetCapture) error { calls++; return nil },
			TargetChoicesRead: func(context.Context, appservice.RuntimeEnhancementTargetChoicesCaptureRequest) ([]appservice.RuntimeEnhancementTargetCapture, error) {
				calls++
				return nil, nil
			},
		}
		switch i {
		case 0:
			port.TargetCaptureRead = nil
		case 1:
			port.TargetCaptureValidate = nil
		case 2:
			port.TargetChoicesRead = nil
		}
		r := NewReader(port).(*nativeRuntimeCatalogReader)
		if r.RuntimeEnhancementTargetReviewSupported() != (i == 3) {
			t.Fatal("Go interface existence was mistaken for a real native capability")
		}
		_, readErr := r.ReadRuntimeEnhancementTargetCapture(context.Background(), appservice.RuntimeEnhancementTargetCaptureRequest{})
		validateErr := r.ValidateRuntimeEnhancementTargetCapture(context.Background(), appservice.RuntimeEnhancementTargetCapture{})
		_, choiceErr := r.ReadRuntimeEnhancementTargetChoices(context.Background(), appservice.RuntimeEnhancementTargetChoicesCaptureRequest{})
		if i < 3 && (calls != 0 || readErr == nil || validateErr == nil || choiceErr == nil) {
			t.Fatal("partial native ports synthesized support or called a remaining delegate")
		}
		if i == 3 && (calls != 3 || readErr != nil || validateErr != nil || choiceErr != nil) {
			t.Fatal("complete trusted delegates were not used")
		}
	}
}

func TestEnhancementTargetNativePortPreservesExactReferencesAndErrors(t *testing.T) {
	want := appservice.RuntimeEnhancementTargetCaptureRequest{CatalogCaptureID: "catalog", EnhancementCaptureID: "graph", ObservationReference: "actual-ref"}
	wantResult := appservice.RuntimeEnhancementTargetCapture{CaptureID: "actual-child", ObservationReference: "actual-ref", IssuedAtUnixMS: 17, ValidUntilUnixMS: 29}
	failure := errors.New("actual retained source unavailable")
	calls := 0
	r := NewReader(NativePort{
		TargetCaptureRead: func(ctx context.Context, q appservice.RuntimeEnhancementTargetCaptureRequest) (appservice.RuntimeEnhancementTargetCapture, error) {
			if q != want || ctx.Err() != nil {
				t.Fatal("reader changed the caller's exact selection or context")
			}
			calls++
			return wantResult, nil
		},
		TargetCaptureValidate: func(ctx context.Context, q appservice.RuntimeEnhancementTargetCapture) error {
			if q.CaptureID != wantResult.CaptureID || q.IssuedAtUnixMS != 17 || q.ValidUntilUnixMS != 29 {
				t.Fatal("validation renewed original metadata")
			}
			calls++
			return failure
		},
		TargetChoicesRead: func(context.Context, appservice.RuntimeEnhancementTargetChoicesCaptureRequest) ([]appservice.RuntimeEnhancementTargetCapture, error) {
			calls++
			return nil, failure
		},
	}).(*nativeRuntimeCatalogReader)
	result, e := r.ReadRuntimeEnhancementTargetCapture(context.Background(), want)
	if e != nil || result.CaptureID != wantResult.CaptureID {
		t.Fatal("actual capture was replaced", e)
	}
	if !errors.Is(r.ValidateRuntimeEnhancementTargetCapture(context.Background(), result), failure) {
		t.Fatal("native validation failure was hidden")
	}
	if _, e = r.ReadRuntimeEnhancementTargetChoices(context.Background(), appservice.RuntimeEnhancementTargetChoicesCaptureRequest{}); !errors.Is(e, failure) {
		t.Fatal("native list failure was hidden")
	}
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	if _, e = r.ReadRuntimeEnhancementTargetCapture(ctx, want); e == nil || calls != 3 {
		t.Fatal("cancelled read reached native or returned success")
	}
}
