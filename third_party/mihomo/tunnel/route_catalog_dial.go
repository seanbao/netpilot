package tunnel

import (
	"context"
	"errors"
	"net/netip"
	"strings"
	"time"

	"github.com/metacubex/mihomo/common/ruleauthority"
	C "github.com/metacubex/mihomo/constant"
)

var errRouteCatalogDialRevoked = errors.New("catalog route authority revoked before dial")

// A catalog choice was made before the real destination became local. Keep
// the already matched original path, without matching again on Pure's empty
// host or treating this policy boundary as a failed network attempt.
func retainRouteCatalogLocalOriginal(ctx context.Context, metadata *C.Metadata, selected C.Proxy) (C.Proxy, error) {
	var err error
	selected, err = refreshRetiredTemporaryRoute(ctx, metadata, selected)
	if err != nil {
		return selected, err
	}
	if metadata == nil || !metadata.RoutePlanEnforced || metadata.RouteCatalogIdentitySHA256 == "" || !routeCatalogDialLocalDestination(metadata) {
		return selected, nil
	}
	configMux.RLock()
	original := proxies[metadata.RouteOriginalAdapter]
	configMux.RUnlock()
	if metadata.RouteSelectionKind == "fixed_rule" {
		// The hard local boundary wins even if the installed fixed collection
		// has retired. Validate the authentic original publication, not the
		// fixed candidate capability, and preserve that publication's deadline.
		admission, ok := metadata.RouteFixedAdmission.(*routeFixedCapturedAdmission)
		if !ok || !admission.matches(metadata) {
			return selected, errRouteCatalogDialRevoked
		}
		ordinary := metadata.Clone()
		deadline := ordinary.RoutePlanValidUntilUnixMS
		clearRouteSelectionMetadata(ordinary)
		ordinary.RoutePlanEnforced, ordinary.RoutePlanSourceBound = true, true
		ordinary.RoutePlanValidUntilUnixMS = deadline
		if err := validateRouteCatalogDial(ctx, ordinary, original); err != nil {
			return selected, err
		}
		*metadata = *ordinary
		return original, nil
	}
	if err := validateRouteCatalogDial(ctx, metadata, original); err != nil {
		return selected, err
	}
	metadata.RouteCatalogIdentitySHA256, metadata.RouteTemplateIdentitySHA256 = "", ""
	metadata.RoutePlanRecommendedAdapter, metadata.RoutePlanSecondaryAdapter = "", ""
	metadata.RoutePlanFallbackAdapters, metadata.RoutePlanFailedAdapters = nil, nil
	metadata.RoutePlanIdentity, metadata.RouteOwnerEpoch = "", ""
	metadata.RoutePlanGeneration, metadata.RoutePlanHedgeDelayMS = 0, 0
	metadata.RouteTargetScopeIdentity = ""
	metadata.RouteTargetScopeEpoch, metadata.RouteTargetEpoch = 0, 0
	metadata.RoutePlanWinnerAdapter = ""
	metadata.RoutePlanApplied, metadata.RoutePlanHedged = false, false
	// The learning/choice ticket is gone, but every original adapter attempt
	// must still honor the captured publication and its original deadline.
	metadata.RoutePlanSourceBound = true
	return original, nil
}

func routeCatalogDialLocalDestination(metadata *C.Metadata) bool {
	target := metadata.RouteTargetIdentity()
	host := strings.ToLower(strings.TrimSuffix(target.Host, "."))
	if host == "localhost" || strings.HasSuffix(host, ".localhost") || strings.HasSuffix(host, ".local") {
		return true
	}
	values := []string{target.Host}
	if metadata.DstIP.IsValid() {
		values = append(values, metadata.DstIP.String())
	}
	if !target.DestinationIsFakeIP {
		values = append(values, target.OriginalIP)
	}
	for _, value := range values {
		if address, err := netip.ParseAddr(value); err == nil {
			address = address.Unmap()
			if !address.IsGlobalUnicast() || address.IsPrivate() || address.IsLoopback() || address.IsLinkLocalUnicast() {
				return true
			}
		}
	}
	return false
}

// Catalog publication permits the next attempt, not every future attempt in a
// hedge/fallback sequence. Run this in the worker immediately before starting
// the adapter call. A rejected admission is not a failed network observation.
func admitRouteCatalogDial(ctx context.Context, metadata *C.Metadata, candidate C.Proxy) error {
	if metadata != nil && metadata.RouteScopedExecution != nil {
		return admitRouteScopedDial(ctx, metadata, candidate)
	}
	if _, scoped := candidate.(*routeScopedProxy); scoped {
		return C.ErrScopedExecutionRevoked
	}
	if !transferPathAllows(metadata) {
		return C.ErrTransferPathChanged
	}
	if metadata != nil && metadata.RoutePlanEnforced && metadata.RouteCatalogIdentitySHA256 != "" && routeCatalogDialLocalDestination(metadata) {
		// The entry must restore the original route before any adaptive worker
		// starts. A newly discovered local address cannot borrow this ticket.
		return errRouteCatalogDialRevoked
	}
	return validateRouteCatalogDial(ctx, metadata, candidate)
}

func validateRouteCatalogDial(ctx context.Context, metadata *C.Metadata, candidate C.Proxy) (err error) {
	if err := ctx.Err(); err != nil {
		return err
	}
	if metadata != nil && metadata.RouteTransferTrialAdmission != nil &&
		(candidate == nil || !transferTrialAllows(metadata, candidate.Name())) {
		return errRouteCatalogDialRevoked
	}
	if metadata != nil && metadata.RouteSelectionKind != "" {
		if !metadata.RoutePlanEnforced || candidate == nil {
			return errRouteCatalogDialRevoked
		}
		if metadata.RouteSelectionKind == "fixed_rule" {
			if !fixedRouteAdmissionAllows(metadata, candidate.Name()) {
				return errRouteCatalogDialRevoked
			}
		} else if !isTargetDirectiveKind(metadata.RouteSelectionKind) || !targetRouteAdmissionAllows(metadata, candidate.Name()) {
			return errRouteCatalogDialRevoked
		}
	}
	if metadata == nil || !metadata.RoutePlanEnforced || metadata.RouteCatalogIdentitySHA256 == "" && !metadata.RoutePlanSourceBound {
		return nil
	}
	defer func() {
		if recover() != nil {
			err = errRouteCatalogDialRevoked
		}
	}()
	if metadata.RoutePlanValidUntilUnixMS <= time.Now().UnixMilli() || candidate == nil {
		return errRouteCatalogDialRevoked
	}
	source := ruleauthority.Source{NativeEpoch: metadata.RouteAuthorityEpoch,
		RuleRevision: metadata.RouteAuthorityRuleRevision, ProxyRevision: metadata.RouteAuthorityProxyRevision}
	if !ruleauthority.IsCurrent(source) {
		return errRouteCatalogDialRevoked
	}
	configMux.RLock()
	original, currentCandidate := proxies[metadata.RouteOriginalAdapter], proxies[candidate.Name()]
	configMux.RUnlock()
	if !comparableSame(candidate, currentCandidate) || !catalogProxyRoutable(original, metadata) || !catalogProxyRoutable(candidate, metadata) ||
		metadata.NetWork == C.UDP && !candidate.SupportUDP() ||
		!ruleauthority.IsCurrent(source) || metadata.RoutePlanValidUntilUnixMS <= time.Now().UnixMilli() {
		return errRouteCatalogDialRevoked
	}
	if isTargetDirectiveKind(metadata.RouteSelectionKind) && !targetRouteAdmissionAllows(metadata, candidate.Name()) {
		return errRouteCatalogDialRevoked
	}
	if metadata.RouteSelectionKind == "fixed_rule" && !fixedRouteAdmissionAllows(metadata, candidate.Name()) {
		return errRouteCatalogDialRevoked
	}
	return ctx.Err()
}
