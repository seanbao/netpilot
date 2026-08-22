package tunnel

import (
	"context"
	"errors"
	"sync"
	"time"

	C "github.com/metacubex/mihomo/constant"
)

// A trial is one pre-write adapter attempt. It never races or retries an
// application request. If it fails, normal baseline dialing proceeds under the
// original caller context and policy. Its credit is consumed even on failure.
func tryTCPTransferTrial(ctx context.Context, baseline C.Proxy, metadata *C.Metadata, onError func(C.Proxy, error)) (C.Conn, *C.Metadata, C.Proxy, bool) {
	if metadata == nil || metadata.RouteTransferTrialAdmission == nil || ctx.Err() != nil || !metadata.RoutePlanEnforced {
		return nil, metadata, baseline, false
	}
	admission := metadata.RouteTransferTrialAdmission
	metadata.RouteTransferTrialAdmission = nil // exactly one reservation per inbound flow
	reservation := beginTransferTrialSafely(admission, metadata)
	if reservation.Release == nil {
		return nil, metadata, baseline, false
	}
	keep := false
	defer func() {
		if !keep {
			reservation.Release()
		}
	}()
	if reservation.Candidate == "" || reservation.Candidate == baseline.Name() || reservation.DialTimeoutMS < 100 || reservation.DialTimeoutMS > 5_000 {
		return nil, metadata, baseline, false
	}
	configMux.RLock()
	candidate := proxies[reservation.Candidate]
	configMux.RUnlock()
	if candidate == nil {
		return nil, metadata, baseline, false
	}
	trial := metadata.Clone()
	trial.RouteTransferTrialIdentitySHA256 = reservation.IdentitySHA256
	trial.RouteTransferTrialAdmission = admission
	trial.RoutePlanRecommendedAdapter = candidate.Name()
	trial.RoutePlanSecondaryAdapter, trial.RoutePlanFallbackAdapters = "", nil
	trialCtx, cancel := context.WithTimeout(ctx, time.Duration(reservation.DialTimeoutMS)*time.Millisecond)
	defer cancel()
	if err := admitRouteCatalogDial(trialCtx, trial, candidate); err != nil {
		return nil, metadata, baseline, false
	}
	observation := beginRouteAttempt(trial, candidate)
	conn, err := candidate.DialContext(trialCtx, trial)
	// A local trial deadline or adapter failure ends this finite exploration;
	// otherwise the next user flow could repeat an already failed experiment.
	// Cancellation/deadline of the original caller is not path evidence. Do
	// this before releasing credit, including a late returned connection.
	if ctx.Err() == nil && (trialCtx.Err() != nil || err != nil || conn == nil) {
		retireTransferTrialSafely(reservation)
	}
	if conn != nil {
		// Every close path, including cancellation of a late result, owns
		// release. A failed close retains active credit conservatively.
		conn = &transferTrialConn{Conn: conn, release: reservation.Release}
		keep = true
	}
	observation.complete(trialCtx, conn, err)
	if late := rejectCancelledTCPRouteDialResult(trialCtx, tcpRouteDialResult{conn: conn, observation: observation}); late != nil {
		return nil, metadata, baseline, false
	}
	if err == nil && conn == nil {
		err = errors.New("transfer trial returned no connection")
	}
	if err != nil {
		var closeErr error
		if conn != nil {
			closeErr = conn.Close()
		}
		observation.settle("failed", "", conn != nil, closeErr)
		onError(candidate, err)
		return nil, metadata, baseline, false
	}
	observation.settleSelectedConnection(trial, "winner")
	trial.RoutePlanWinnerAdapter = candidate.Name()
	trial.RoutePlanApplied = candidate.Name() != trial.RouteOriginalAdapter
	return conn, trial, candidate, true
}

func retireTransferTrialSafely(reservation C.TransferTrialReservation) {
	defer func() { _ = recover() }()
	if reservation.Retire != nil {
		reservation.Retire()
	}
}

func beginTransferTrialSafely(admission C.TransferTrialAdmission, metadata *C.Metadata) (reservation C.TransferTrialReservation) {
	defer func() {
		if recover() != nil {
			reservation = C.TransferTrialReservation{}
		}
	}()
	return admission.Begin(metadata)
}

func transferTrialAllows(metadata *C.Metadata, candidate string) (allowed bool) {
	defer func() {
		if recover() != nil {
			allowed = false
		}
	}()
	return metadata.RouteTransferTrialAdmission.Allows(metadata, candidate)
}

type transferTrialConn struct {
	C.Conn
	release func()
	once    sync.Once
}

// Preserve optional early-handshake and half-close capabilities through the
// native wrappers. Relay still closes this wrapper to release its reservation.
func (c *transferTrialConn) Upstream() any { return c.Conn }

func (c *transferTrialConn) Close() error {
	err := c.Conn.Close()
	if err == nil {
		c.once.Do(c.release)
	}
	return err
}
