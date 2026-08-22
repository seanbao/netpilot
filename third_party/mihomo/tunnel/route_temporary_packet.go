package tunnel

import (
	"context"
	"errors"

	C "github.com/metacubex/mihomo/constant"
)

func listenTemporaryRoutePacket(ctx context.Context, proxy C.Proxy, metadata *C.Metadata) (C.PacketConn, error) {
	conn, _, err := listenRoutePacket(ctx, proxy, metadata)
	return conn, err
}

// Admission is checked by the UDP retry worker immediately before this call.
// Ordinary attempts remain unsettled until a matched two-way exchange or close;
// allocating a socket is never target reachability. Directives retain their
// separate association-use receipt and do not enter automatic learning. Fixed
// operations have their own admission; their real two-way/close facts remain
// without any automatic target scope and cannot borrow a directive kind.
func listenRoutePacket(ctx context.Context, proxy C.Proxy, metadata *C.Metadata) (C.PacketConn, *routeAttemptRecorder, error) {
	clearRouteAttemptBinding(metadata)
	if metadata != nil && metadata.RouteScopedExecution != nil {
		if err := admitRouteScopedDial(ctx, metadata, proxy); err != nil {
			return nil, nil, err
		}
		conn, err := proxy.ListenPacketContext(ctx, metadata)
		if err != nil {
			return nil, nil, err
		}
		if err := admitRouteScopedDial(ctx, metadata, proxy); err != nil {
			if conn != nil {
				_ = conn.Close()
			}
			return nil, nil, err
		}
		return conn, nil, nil
	}
	if _, scoped := proxy.(*routeScopedProxy); scoped {
		return nil, nil, C.ErrScopedExecutionRevoked
	}
	if metadata == nil {
		conn, err := proxy.ListenPacketContext(ctx, metadata)
		return conn, nil, err
	}
	directive := isTargetDirectiveKind(metadata.RouteSelectionKind)
	fixed := metadata.RouteSelectionKind == "fixed_rule"
	if fixed {
		if metadata.RouteOwnerEpoch == "" || metadata.RouteFixedRecordID == "" || metadata.RoutePlanIdentity == "" {
			return nil, nil, errRouteCatalogDialRevoked
		}
		if err := admitRouteCatalogDial(ctx, metadata, proxy); err != nil {
			return nil, nil, err
		}
	}
	// Ordinary observation is not enhancement permission and does not require
	// a legacy plan/scope. The original connection/route/retry remains unchanged.
	ordinaryUnbound := !directive && !fixed && (metadata.RouteOwnerEpoch == "" || metadata.RoutePlanIdentity == "" || metadata.RouteTargetScopeIdentity == "" || metadata.RouteTargetScopeEpoch == 0)
	observation := beginRouteAttemptWithContext(ctx, metadata, proxy)
	conn, err := proxy.ListenPacketContext(ctx, metadata)
	observation.complete(ctx, conn, err)
	if ordinaryUnbound {
		// Observation never closes, cancels or replaces an ordinary result.
		if err != nil || conn == nil || ctx.Err() != nil {
			observation.settle("failed", "", false, nil)
		}
		return conn, observation, err
	}
	if ctx.Err() != nil || err != nil || conn == nil {
		var closeErr error
		if conn != nil {
			closeErr = conn.Close()
		}
		if ctx.Err() != nil {
			observation.settle("cancelled", routeAttemptFailureKind(ctx.Err()), conn != nil, closeErr)
			return nil, nil, ctx.Err()
		}
		observation.settle("failed", "", conn != nil, closeErr)
		if err == nil {
			err = errors.New("route packet dial returned no connection")
		}
		return nil, nil, err
	}
	if directive {
		observation.settleSelectedConnection(metadata, "association_created")
		return conn, nil, nil
	}
	return conn, observation, nil
}
