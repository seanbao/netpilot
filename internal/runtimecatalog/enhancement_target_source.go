package runtimecatalog

import (
	"context"

	"github.com/seanbao/netpilot/internal/appservice"
)

// Optional real-match facets only. A reader does not acquire TARGET support
// just because its Go type implements these methods: all actual native ports
// must be present. No endpoint matcher or JSON assertion is a substitute.
func (r *nativeRuntimeCatalogReader) RuntimeEnhancementTargetReviewSupported() bool {
	return r != nil && r.port.TargetCaptureRead != nil && r.port.TargetCaptureValidate != nil && r.port.TargetChoicesRead != nil
}

func (r *nativeRuntimeCatalogReader) targetCaptureSupported() bool {
	return r != nil && r.port.TargetCaptureRead != nil && r.port.TargetCaptureValidate != nil &&
		(r.privateReview || r.port.TargetChoicesRead != nil)
}

func (r *nativeRuntimeCatalogReader) ReadRuntimeEnhancementTargetCapture(ctx context.Context, req appservice.RuntimeEnhancementTargetCaptureRequest) (appservice.RuntimeEnhancementTargetCapture, error) {
	if ctx == nil || ctx.Err() != nil || !r.targetCaptureSupported() {
		return appservice.RuntimeEnhancementTargetCapture{}, appservice.ErrRuntimeCatalogSource
	}
	return r.port.TargetCaptureRead(ctx, req)
}

func (r *nativeRuntimeCatalogReader) ValidateRuntimeEnhancementTargetCapture(ctx context.Context, capture appservice.RuntimeEnhancementTargetCapture) error {
	if ctx == nil || ctx.Err() != nil || !r.targetCaptureSupported() {
		return appservice.ErrRuntimeCatalogSource
	}
	return r.port.TargetCaptureValidate(ctx, capture)
}

func (r *nativeRuntimeCatalogReader) ReadRuntimeEnhancementTargetChoices(ctx context.Context, req appservice.RuntimeEnhancementTargetChoicesCaptureRequest) ([]appservice.RuntimeEnhancementTargetCapture, error) {
	if ctx == nil || ctx.Err() != nil || !r.RuntimeEnhancementTargetReviewSupported() {
		return nil, appservice.ErrRuntimeCatalogSource
	}
	return r.port.TargetChoicesRead(ctx, req)
}
