package tunnel

import (
	"context"
	"errors"
	"io"
	"sync"
	"time"

	N "github.com/metacubex/mihomo/common/net"
	C "github.com/metacubex/mihomo/constant"
	"github.com/metacubex/mihomo/tunnel/statistic"
)

type tcpRouteDialResult struct {
	conn        C.Conn
	err         error
	index       int
	metadata    *C.Metadata
	proxy       C.Proxy
	observation *routeAttemptRecorder
}

// rejectCancelledTCPRouteDialResult is the acceptance boundary for a completed
// adapter call. An adapter may return a connection after its caller cancelled;
// that result must be closed before it can become a route winner.
func rejectCancelledTCPRouteDialResult(ctx context.Context, result tcpRouteDialResult) error {
	if err := ctx.Err(); err != nil {
		result.closeCancelled("caller_cancelled", "caller_cancelled")
		return err
	}
	return nil
}

func (r tcpRouteDialResult) closeCancelled(reason, disposition string) {
	r.observation.cancelRequested(reason)
	var closeErr error
	if r.conn != nil {
		closeErr = r.conn.Close()
		disposition = "late_connection_closed"
	}
	r.observation.settle(disposition, reason, r.conn != nil, closeErr)
}

// completeTCPRouteHandshake is the sole general first write of inbound bytes to the
// selected outbound. It runs after the route dial winner is final; an error is terminal and must
// never cause another candidate to receive the same bytes.
func completeTCPRouteHandshake(
	inbound *N.BufferedConn,
	remote C.Conn,
	peekMutex *sync.Mutex,
) (int, error) {
	if !N.NeedHandshake(remote) {
		return 0, nil
	}
	peekMutex.Lock()
	defer peekMutex.Unlock()
	peekBytes, _ := inbound.Peek(inbound.Buffered())
	written, err := remote.Write(peekBytes)
	if err != nil {
		return 0, err
	}
	if written != len(peekBytes) {
		return 0, io.ErrShortWrite
	}
	peekLen := len(peekBytes)
	if peekLen > 0 {
		_, _ = inbound.Discard(peekLen)
	}
	return peekLen, nil
}

// dialTCPRoutePlan owns the only adaptive pre-handshake dial race. It never reads or writes
// inbound business bytes. A winner is selected solely from DialContext completion; the caller may
// perform a protocol-required first write only after this function has cancelled the loser.
// A path retirement is a control change before business bytes, so refresh the
// already matched rule once. The old cohort is tombstoned in Native and cannot
// be reselected by this refresh. Existing connected streams never enter here.
func dialTCPRoutePlan(ctx context.Context, primary C.Proxy, metadata *C.Metadata, onError func(C.Proxy, error)) (C.Conn, *C.Metadata, C.Proxy, error) {
	if metadata != nil && metadata.RouteScopedExecution != nil {
		return dialRouteScopedTCP(ctx, primary, metadata, 0)
	}
	if _, scoped := primary.(*routeScopedProxy); scoped {
		return nil, metadata, primary, C.ErrScopedExecutionRevoked
	}
	report := func(p C.Proxy, err error) {
		if !errors.Is(err, C.ErrTransferPathChanged) {
			onError(p, err)
		}
	}
	var err error
	primary, err = refreshRetiredTransferRoute(ctx, metadata, primary)
	if err != nil {
		return nil, metadata, primary, err
	}
	conn, selected, winner, err := dialTCPRoutePlanOnce(ctx, primary, metadata, report)
	if !errors.Is(err, C.ErrTransferPathChanged) {
		return conn, selected, winner, err
	}
	if conn != nil {
		_ = conn.Close()
	}
	primary, err = refreshRetiredTransferRoute(ctx, metadata, primary)
	if err != nil {
		return nil, metadata, primary, err
	}
	return dialTCPRoutePlanOnce(ctx, primary, metadata, report)
}

func dialTCPRoutePlanOnce(
	ctx context.Context,
	primary C.Proxy,
	metadata *C.Metadata,
	onError func(C.Proxy, error),
) (C.Conn, *C.Metadata, C.Proxy, error) {
	clearRouteAttemptBinding(metadata)
	metadata.RouteTransferTrialIdentitySHA256 = ""
	if conn, selected, winner, ok := tryTCPTransferTrial(ctx, primary, metadata, onError); ok {
		return conn, selected, winner, nil
	}
	secondary := routePlanSecondaryProxy(metadata, primary)
	if secondary == nil {
		attemptCtx, cancelAttempt := context.WithCancel(ctx)
		defer cancelAttempt()
		var selectedObservation *routeAttemptRecorder
		conn, err := retry(attemptCtx, func(ctx context.Context) (C.Conn, error) {
			if err := admitRouteCatalogDial(ctx, metadata, primary); err != nil {
				cancelAttempt() // Stop retry backoff without attributing a dial failure.
				return nil, err
			}
			observation := beginRouteAttempt(metadata, primary)
			actualMatchAttempt := beginRouteObservedTCPAttempt(ctx, metadata, primary)
			observedContext := ctx
			if actualMatchAttempt != nil {
				observedContext = C.WithNativeRouteAdapterObserver(ctx, actualMatchAttempt)
			}
			metadata.UnderlayGeneration = statistic.UnderlayGeneration()
			conn, err := primary.DialContext(observedContext, metadata)
			actualMatchAttempt.settle(ctx, metadata, conn, err)
			observation.complete(ctx, conn, err)
			if errors.Is(err, C.ErrTransferPathChanged) {
				cancelAttempt()
				tcpRouteDialResult{conn: conn, observation: observation}.closeCancelled("catalog_revoked", "loser_cancelled")
				return nil, err
			}
			if ctxErr := rejectCancelledTCPRouteDialResult(ctx, tcpRouteDialResult{conn: conn, observation: observation}); ctxErr != nil {
				return nil, ctxErr
			}
			if err != nil {
				var closeErr error
				if conn != nil {
					closeErr = conn.Close()
				}
				observation.settle("failed", "", conn != nil, closeErr)
				return nil, err
			} else {
				selectedObservation = observation
			}
			return conn, err
		}, func(err error) {
			onError(primary, err)
		})
		if errors.Is(err, C.ErrTransferPathChanged) {
			return nil, metadata, primary, err
		}
		if ctxErr := rejectCancelledTCPRouteDialResult(ctx, tcpRouteDialResult{conn: conn, observation: selectedObservation}); ctxErr != nil {
			return nil, metadata, primary, ctxErr
		}
		if err == nil && conn == nil {
			err = errors.New("route dial returned no connection")
			onError(primary, err)
			selectedObservation.settle("failed", "", false, nil)
		}
		if err == nil && conn != nil {
			selectedObservation.settleSelectedConnection(metadata, "winner")
			metadata.RoutePlanWinnerAdapter = primary.Name()
			if primary.Name() != metadata.RouteOriginalAdapter {
				metadata.RoutePlanApplied = true
			}
		}
		return conn, metadata, primary, err
	}

	primaryCtx, cancelPrimary := context.WithCancel(ctx)
	defer cancelPrimary()
	secondaryCtx, cancelSecondary := context.WithCancel(ctx)
	defer cancelSecondary()
	results := make(chan tcpRouteDialResult, 2)
	primaryAttempt, secondaryAttempt := &routeAttemptHandle{}, &routeAttemptHandle{}
	start := func(index int, dialCtx context.Context, proxy C.Proxy, handle *routeAttemptHandle) {
		dialMetadata := metadata.Clone()
		go func() {
			if err := admitRouteCatalogDial(dialCtx, dialMetadata, proxy); err != nil {
				results <- tcpRouteDialResult{err: err, index: index, metadata: dialMetadata, proxy: proxy}
				return
			}
			observation := handle.begin(dialMetadata, proxy)
			dialMetadata.UnderlayGeneration = statistic.UnderlayGeneration()
			conn, err := proxy.DialContext(dialCtx, dialMetadata)
			observation.complete(dialCtx, conn, err)
			if err != nil {
				onError(proxy, err)
			}
			results <- tcpRouteDialResult{
				conn: conn, err: err, index: index, metadata: dialMetadata, proxy: proxy, observation: observation,
			}
		}()
	}

	start(0, primaryCtx, primary, primaryAttempt)
	timer := time.NewTimer(time.Duration(metadata.RoutePlanHedgeDelayMS) * time.Millisecond)
	defer timer.Stop()
	secondaryStarted := false
	pending := 1
	errorsSeen := make([]error, 0, 2)
	failedAdapters := make([]string, 0, 2)
	startSecondary := func() {
		if secondaryStarted || ctx.Err() != nil {
			return
		}
		secondaryStarted = true
		metadata.RoutePlanHedged = true
		pending++
		start(1, secondaryCtx, secondary, secondaryAttempt)
	}

	for pending > 0 {
		select {
		case <-ctx.Done():
			primaryAttempt.cancel("caller_cancelled")
			if secondaryStarted {
				secondaryAttempt.cancel("caller_cancelled")
			}
			cancelPrimary()
			cancelSecondary()
			metadata.RoutePlanFailedAdapters = append([]string(nil), failedAdapters...)
			drainLosingTCPRouteDials(results, pending, "caller_cancelled")
			return nil, metadata, primary, ctx.Err()
		case <-timer.C:
			startSecondary()
		case result := <-results:
			pending--
			if errors.Is(result.err, errRouteCatalogDialRevoked) || errors.Is(result.err, C.ErrTransferPathChanged) {
				primaryAttempt.cancel("catalog_revoked")
				secondaryAttempt.cancel("catalog_revoked")
				cancelPrimary()
				cancelSecondary()
				result.closeCancelled("catalog_revoked", "loser_cancelled")
				metadata.RoutePlanFailedAdapters = append([]string(nil), failedAdapters...)
				drainLosingTCPRouteDials(results, pending, "catalog_revoked")
				return nil, metadata, primary, result.err
			}
			if ctxErr := rejectCancelledTCPRouteDialResult(ctx, result); ctxErr != nil {
				primaryAttempt.cancel("caller_cancelled")
				if secondaryStarted {
					secondaryAttempt.cancel("caller_cancelled")
				}
				cancelPrimary()
				cancelSecondary()
				metadata.RoutePlanFailedAdapters = append([]string(nil), failedAdapters...)
				drainLosingTCPRouteDials(results, pending, "caller_cancelled")
				return nil, metadata, primary, ctxErr
			}
			if result.err == nil && result.conn != nil {
				if result.index == 0 {
					if secondaryStarted {
						secondaryAttempt.cancel("race_loser")
					}
					cancelSecondary()
				} else {
					primaryAttempt.cancel("race_loser")
					cancelPrimary()
				}
				metadata.RoutePlanWinnerAdapter = result.proxy.Name()
				metadata.RoutePlanHedged = secondaryStarted
				metadata.RoutePlanFailedAdapters = append([]string(nil), failedAdapters...)
				if result.proxy.Name() != metadata.RouteOriginalAdapter {
					metadata.RoutePlanApplied = true
				}
				copyTCPRouteDialOutcome(result.metadata, metadata)
				result.observation.settleSelectedConnection(result.metadata, "winner")
				drainLosingTCPRouteDials(results, pending, "race_loser")
				return result.conn, result.metadata, result.proxy, nil
			}
			if result.err == nil {
				result.err = errors.New("adaptive candidate dial returned no connection")
				onError(result.proxy, result.err)
			}
			if result.err != nil {
				var closeErr error
				if result.conn != nil {
					closeErr = result.conn.Close()
				}
				result.observation.settle("failed", "", result.conn != nil, closeErr)
				errorsSeen = append(errorsSeen, result.err)
				failedAdapters = appendRouteDialFailure(failedAdapters, result.proxy.Name())
			}
			if result.index == 0 && !secondaryStarted {
				if !timer.Stop() {
					select {
					case <-timer.C:
					default:
					}
				}
				startSecondary()
			}
		}
	}
	cancelPrimary()
	cancelSecondary()
	for _, fallback := range routePlanFallbackProxies(metadata, primary, secondary) {
		// Preserve confirmed failures if cancellation or retirement interrupts
		// this fallback. Neither event is a failure of its pending adapter.
		metadata.RoutePlanFailedAdapters = append([]string(nil), failedAdapters...)
		if err := ctx.Err(); err != nil {
			return nil, metadata, primary, err
		}
		fallbackMetadata := metadata.Clone()
		if err := admitRouteCatalogDial(ctx, fallbackMetadata, fallback); err != nil {
			return nil, metadata, primary, err
		}
		observation := beginRouteAttempt(fallbackMetadata, fallback)
		fallbackMetadata.UnderlayGeneration = statistic.UnderlayGeneration()
		conn, err := fallback.DialContext(ctx, fallbackMetadata)
		observation.complete(ctx, conn, err)
		if errors.Is(err, C.ErrTransferPathChanged) {
			tcpRouteDialResult{conn: conn, observation: observation}.closeCancelled("catalog_revoked", "loser_cancelled")
			return nil, metadata, primary, err
		}
		if ctxErr := rejectCancelledTCPRouteDialResult(ctx, tcpRouteDialResult{conn: conn, observation: observation}); ctxErr != nil {
			return nil, metadata, primary, ctxErr
		}
		if err == nil && conn != nil {
			metadata.RoutePlanWinnerAdapter = fallback.Name()
			metadata.RoutePlanHedged = true
			metadata.RoutePlanApplied = fallback.Name() != metadata.RouteOriginalAdapter
			copyTCPRouteDialOutcome(fallbackMetadata, metadata)
			observation.settleSelectedConnection(fallbackMetadata, "winner")
			return conn, fallbackMetadata, fallback, nil
		}
		var closeErr error
		if conn != nil {
			closeErr = conn.Close()
		}
		observation.settle("failed", "", conn != nil, closeErr)
		if err == nil {
			err = errors.New("adaptive fallback dial returned no connection")
		}
		onError(fallback, err)
		errorsSeen = append(errorsSeen, err)
		failedAdapters = appendRouteDialFailure(failedAdapters, fallback.Name())
	}
	if len(errorsSeen) == 0 {
		errorsSeen = append(errorsSeen, errors.New("adaptive route dial returned no connection"))
	}
	metadata.RoutePlanFailedAdapters = append([]string(nil), failedAdapters...)
	return nil, metadata, primary, errors.Join(errorsSeen...)
}

// Only the coordinator's final outcome is copied. Candidate addresses and
// identity fields remain isolated; a losing attempt must not redirect the
// winner or replace the inbound flow's domain.
func copyTCPRouteDialOutcome(destination, outcome *C.Metadata) {
	if destination == nil || outcome == nil || destination == outcome {
		return
	}
	destination.RoutePlanWinnerAdapter = outcome.RoutePlanWinnerAdapter
	destination.RoutePlanApplied = outcome.RoutePlanApplied
	destination.RoutePlanHedged = outcome.RoutePlanHedged
	destination.RoutePlanFailedAdapters = append([]string(nil), outcome.RoutePlanFailedAdapters...)
	// handleTCPConn tracks the inbound metadata, which can differ from Pure's
	// metadata or a race winner's clone. Preserve the selected stream's original
	// observer owner; a current metadata owner is not the dial's source identity.
	destination.RouteAttemptID = outcome.RouteAttemptID
	destination.RouteAttemptOwnerEpoch = outcome.RouteAttemptOwnerEpoch
	destination.RouteTransferTrialIdentitySHA256 = outcome.RouteTransferTrialIdentitySHA256
}

func appendRouteDialFailure(failed []string, adapter string) []string {
	for _, existing := range failed {
		if existing == adapter {
			return failed
		}
	}
	return append(failed, adapter)
}

func routePlanFallbackProxies(metadata *C.Metadata, primary C.Proxy, secondary C.Proxy) []C.Proxy {
	if metadata == nil || len(metadata.RoutePlanFallbackAdapters) == 0 {
		return nil
	}
	fallbackCapacity := len(metadata.RoutePlanFallbackAdapters)
	if fallbackCapacity > 6 {
		fallbackCapacity = 6
	}
	result := make([]C.Proxy, 0, fallbackCapacity)
	seen := map[string]struct{}{primary.Name(): {}, secondary.Name(): {}}
	configMux.RLock()
	defer configMux.RUnlock()
	for _, name := range metadata.RoutePlanFallbackAdapters {
		if len(result) == 6 {
			break
		}
		if _, duplicate := seen[name]; duplicate {
			continue
		}
		proxy := proxies[name]
		if proxy == nil {
			continue
		}
		seen[name] = struct{}{}
		result = append(result, proxy)
	}
	return result
}

func routePlanSecondaryProxy(metadata *C.Metadata, primary C.Proxy) C.Proxy {
	if metadata == nil || metadata.NetWork != C.TCP || metadata.RoutePlanSecondaryAdapter == "" ||
		metadata.RoutePlanSecondaryAdapter == primary.Name() ||
		metadata.RoutePlanHedgeDelayMS < 50 || metadata.RoutePlanHedgeDelayMS > 2_000 {
		return nil
	}
	configMux.RLock()
	secondary := proxies[metadata.RoutePlanSecondaryAdapter]
	configMux.RUnlock()
	return secondary
}

func drainLosingTCPRouteDials(results <-chan tcpRouteDialResult, pending int, reason string) {
	if pending <= 0 {
		return
	}
	go func() {
		for ; pending > 0; pending-- {
			result := <-results
			var closeErr error
			disposition := "loser_failed"
			if result.conn != nil {
				closeErr = result.conn.Close()
				disposition = "late_connection_closed"
			} else if reason == "caller_cancelled" {
				disposition = "caller_cancelled"
			} else if errors.Is(result.err, context.Canceled) || errors.Is(result.err, context.DeadlineExceeded) {
				disposition = "loser_cancelled"
			}
			result.observation.settle(disposition, reason, result.conn != nil, closeErr)
		}
	}()
}
