package runtimecatalog

import (
	"context"
	"time"

	"github.com/seanbao/netpilot/internal/appservice"
)

// This facet is available only on the trusted in-process reader. Captured JSON
// is not an execution credential; the exact private reference is rejoined to
// the native owner and slot without calling the control-lane page transport.
func (r *nativeRuntimeCatalogReader) ValidateRuntimeEnhancementExecutionSource(ctx context.Context, ref appservice.RuntimeEnhancementExecutionSourceReference) error {
	if ctx == nil {
		return appservice.ErrRuntimeCatalogSource
	}
	if err := ctx.Err(); err != nil {
		return err
	}
	// Keep the parent/child pair stable through the native check. Other
	// readers of that same generation need not queue behind a busy port.
	for !r.mu.TryRLock() {
		// Only an existing bounded caller may wait. No new deadline or read
		// window is created, and all exact reference checks remain after lock.
		if !appservice.RuntimeEnhancementExecutionSourceMayWait(ctx) {
			return appservice.RuntimeEnhancementSourceContention(ctx)
		}
		timer := time.NewTimer(100 * time.Microsecond)
		select {
		case <-ctx.Done():
			timer.Stop()
			return ctx.Err()
		case <-timer.C:
		}
	}
	defer r.mu.RUnlock()
	if err := ctx.Err(); err != nil {
		return err
	}
	if r.port.ExecutionSourceValidate == nil || r.capture == nil ||
		r.capture.CaptureID != ref.CatalogCaptureID || r.capture.Publication != ref.Publication {
		return appservice.ErrRuntimeCatalogSource
	}
	currentChild := r.enhancementCapture != nil && r.enhancementCatalogID == ref.CatalogCaptureID && r.enhancementCapture.CaptureID == ref.CaptureID &&
		r.enhancementCapture.CatalogCaptureID == ref.CatalogCaptureID && r.enhancementCapture.Publication == ref.Publication &&
		r.enhancementCapture.IssuedAtUnixMS == ref.IssuedAtUnixMS && r.enhancementCapture.ValidUntilUnixMS == ref.ValidUntilUnixMS
	if !currentChild {
		if r.port.RetainedExecutionSourceValidate == nil {
			return appservice.ErrRuntimeCatalogSource
		}
		// A changed read cache is not evidence that another source is valid.
		// Only Native's installed-only facet can authenticate the old exact
		// private cohort/session; ordinary current-source errors never use it.
		if err := r.port.RetainedExecutionSourceValidate(ctx, ref); err != nil {
			return err
		}
		return ctx.Err()
	}
	if err := ctx.Err(); err != nil {
		return err
	}
	if err := r.port.ExecutionSourceValidate(ctx, ref); err != nil {
		return err
	}
	return ctx.Err()
}
