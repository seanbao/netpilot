package mihomo

import (
	"context"
	"runtime"
	"time"

	"github.com/metacubex/mihomo/common/ruleauthority"

	"github.com/seanbao/netpilot/internal/appservice"
)

// Only callers already authorized to retry a busy check reach this point.
// Yield briefly to short-lived owners before paying for a timer. We hold no
// operations/state lock while yielding. The caller repeats every check under
// the same context; neither a yield nor a timer counts as validation.
func yieldForNativeSource(ctx context.Context, attempt int) error {
	// Only contention needs a delay. Reuse this guard's absolute cutoff
	// across all nested checks and recheck it after scheduler preemption.
	if err := ctx.Err(); err != nil {
		return err
	}
	wait := 100 * time.Microsecond
	until, limited := appservice.RuntimeEnhancementSourceWaitDeadline(ctx)
	if limited {
		wait = min(wait, time.Until(until))
		if wait <= 0 {
			return context.DeadlineExceeded
		}
	}
	if attempt < 3 {
		runtime.Gosched()
	} else {
		timer := time.NewTimer(wait)
		select {
		case <-ctx.Done():
			timer.Stop()
			return ctx.Err()
		case <-timer.C:
		}
	}
	if err := ctx.Err(); err != nil {
		return err
	}
	if limited && !time.Now().Before(until) {
		return context.DeadlineExceeded
	}
	return nil
}

// This fence is solely for already-minted established-flow observation. It
// does not validate a new dial, renew a read slot or reconstruct old consent.
// Native flow custody separately revalidates its retained actual branch and
// DNS/network identity; Core separately checks the original committed grant.
func ValidateRuntimeEnhancementObservationSource(ctx context.Context, ref appservice.RuntimeEnhancementExecutionSourceReference) error {
	for attempt := 0; ; attempt++ {
		err, busy := validateRuntimeEnhancementObservationSourceOnce(ctx, ref)
		if !busy || !appservice.RuntimeEnhancementExecutionSourceMayWait(ctx) {
			return err
		}
		if err := yieldForNativeSource(ctx, attempt); err != nil {
			return err
		}
	}
}

func validateRuntimeEnhancementObservationSourceOnce(ctx context.Context, ref appservice.RuntimeEnhancementExecutionSourceReference) (error, bool) {
	if ctx == nil {
		return errRouteAuthorityReadStale, false
	}
	if err := ctx.Err(); err != nil {
		return err, false
	}
	if !operations.TryRLock() {
		return appservice.RuntimeEnhancementSourceContention(ctx), true
	}
	defer operations.RUnlock()
	owner := currentRouteAuthorityOwner.Load()
	if owner == nil || owner.OwnerEpoch != ref.Publication.OwnerEpoch || owner.ArtifactSHA256 != ref.Publication.ArtifactSHA256 ||
		owner.ArtifactSHA256 != dnsLoadedArtifactSHA256 || owner.RuntimeToken != dnsRuntimeToken ||
		!ruleauthority.IsCurrent(ruleauthority.Source{NativeEpoch: ref.Publication.NativeEpoch, RuleRevision: ref.Publication.RuleRevision, ProxyRevision: ref.Publication.ProxyRevision}) {
		return errRouteAuthorityReadStale, false
	}
	if !state.mu.TryRLock() {
		return appservice.RuntimeEnhancementSourceContention(ctx), true
	}
	current := state.initialized && state.configLoaded && state.tun == owner.tun
	state.mu.RUnlock()
	if !current {
		return errRouteAuthorityReadStale, false
	}
	return ctx.Err(), false
}

// ValidateRuntimeEnhancementExecutionSource is deliberately not a JSON/read
// API. It joins the private parent/read slot to the retained real TUN and
// current native source. An already bounded caller may await transient locks
// without renewing that context or retiring a healthy slot. Branch UUIDs and
// members are checked by Native execution, not this constant-size source fence.
func ValidateRuntimeEnhancementExecutionSource(ctx context.Context, ref appservice.RuntimeEnhancementExecutionSourceReference) error {
	return validateRuntimeEnhancementExecutionSource(ctx, ref, false)
}

// Only the adapter's trusted installed-custody facet may validate a replaced
// child. This never falls back to a same-looking current public capture.
func ValidateInstalledScopedExecutionSource(ctx context.Context, ref appservice.RuntimeEnhancementExecutionSourceReference) error {
	return validateRuntimeEnhancementExecutionSource(ctx, ref, true)
}

func validateRuntimeEnhancementExecutionSource(ctx context.Context, ref appservice.RuntimeEnhancementExecutionSourceReference, installedOnly bool) error {
	for attempt := 0; ; attempt++ {
		err, busy := validateRuntimeEnhancementExecutionSourceOnce(ctx, ref, installedOnly)
		if !busy {
			return err
		}
		if !appservice.RuntimeEnhancementExecutionSourceMayWait(ctx) {
			return err
		}
		// The one-shot check releases operations before reporting state busy.
		// Each retry reads the complete original owner/capture/source again.
		if err := yieldForNativeSource(ctx, attempt); err != nil {
			return err
		}
	}
}

func validateRuntimeEnhancementExecutionSourceOnce(ctx context.Context, ref appservice.RuntimeEnhancementExecutionSourceReference, installedOnly bool) (error, bool) {
	if ctx == nil {
		return errRouteAuthorityReadStale, false
	}
	if err := ctx.Err(); err != nil {
		return err, false
	}
	if !operations.TryRLock() {
		return appservice.RuntimeEnhancementSourceContention(ctx), true
	}
	defer operations.RUnlock()
	s, parent, owner := currentRouteNativeInspection, currentRouteAuthorityRead, currentRouteAuthorityOwner.Load()
	if installedOnly || s == nil || s.header.CaptureID != ref.CaptureID {
		s = installedScopedInspectionForSourceLocked(ref)
	}
	if s == nil || parent == nil || owner == nil || s.inspection == nil || parent.catalog == nil || s.revoked.Load() || s.catalog != parent || s.owner != owner ||
		s.header.CaptureID != ref.CaptureID || s.header.CatalogCaptureID != ref.CatalogCaptureID || parent.header.CaptureID != ref.CatalogCaptureID ||
		s.header.Source.NativeEpoch != ref.Publication.NativeEpoch || s.header.Source.RuleRevision != ref.Publication.RuleRevision ||
		s.header.Source.ProxyRevision != ref.Publication.ProxyRevision || s.header.LoadedArtifactSHA256 != ref.Publication.ArtifactSHA256 ||
		s.header.NativeRuntimeToken != owner.RuntimeToken || s.header.OwnerEpoch != ref.Publication.OwnerEpoch ||
		s.header.IssuedAtUnixMS != ref.IssuedAtUnixMS || s.header.ValidUntilUnixMS != ref.ValidUntilUnixMS ||
		owner.ArtifactSHA256 != ref.Publication.ArtifactSHA256 || owner.OwnerEpoch != ref.Publication.OwnerEpoch ||
		dnsLoadedArtifactSHA256 != ref.Publication.ArtifactSHA256 || dnsRuntimeToken != owner.RuntimeToken || parent.header.NativeRuntimeToken != owner.RuntimeToken ||
		s.header.Source != parent.header.Source || s.inspection.Source() != s.header.Source ||
		parent.header.LoadedArtifactSHA256 != owner.ArtifactSHA256 || !s.inspection.Current() || !parent.catalog.Current() {
		return errRouteAuthorityReadStale, false
	}
	now := time.Now()
	if s.header.IssuedAtUnixMS <= 0 || s.header.IssuedAtUnixMS != s.created.UnixMilli() || s.header.ValidUntilUnixMS != s.deadline.UnixMilli() ||
		s.deadline.Sub(s.created) != routeNativeInspectionReadLifetime || now.Before(s.created) || !now.Before(s.deadline) {
		s.revoked.Store(true)
		return errRouteAuthorityReadStale, false
	}
	if !state.mu.TryRLock() {
		return appservice.RuntimeEnhancementSourceContention(ctx), true
	}
	current := state.initialized && state.configLoaded && state.tun == owner.tun && state.tun == parent.tun
	state.mu.RUnlock()
	if !current {
		return errRouteAuthorityReadStale, false
	}
	return ctx.Err(), false
}
