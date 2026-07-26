package tunnel

import (
	"context"
	"errors"
	"io"
	"sync"
	"time"

	N "github.com/metacubex/mihomo/common/net"
	C "github.com/metacubex/mihomo/constant"
)

type tcpRouteDialResult struct {
	conn     C.Conn
	err      error
	index    int
	metadata *C.Metadata
	proxy    C.Proxy
}

// completeTCPRouteHandshake is the first and only point allowed to copy inbound bytes to the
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
func dialTCPRoutePlan(
	ctx context.Context,
	primary C.Proxy,
	metadata *C.Metadata,
	onError func(C.Proxy, error),
) (C.Conn, *C.Metadata, C.Proxy, error) {
	secondary := routePlanSecondaryProxy(metadata, primary)
	if secondary == nil {
		conn, err := retry(ctx, func(ctx context.Context) (C.Conn, error) {
			return primary.DialContext(ctx, metadata)
		}, func(err error) {
			onError(primary, err)
		})
		if err == nil && conn == nil {
			err = errors.New("route dial returned no connection")
			onError(primary, err)
		}
		if err == nil && conn != nil {
			metadata.RoutePlanWinnerAdapter = primary.Name()
			if primary.Name() != metadata.RouteOriginalAdapter {
				metadata.RoutePlanApplied = true
			}
		}
		return conn, metadata, primary, err
	}

	primaryCtx, cancelPrimary := context.WithCancel(ctx)
	secondaryCtx, cancelSecondary := context.WithCancel(ctx)
	results := make(chan tcpRouteDialResult, 2)
	start := func(index int, dialCtx context.Context, proxy C.Proxy) {
		dialMetadata := metadata.Clone()
		go func() {
			conn, err := proxy.DialContext(dialCtx, dialMetadata)
			if err != nil {
				onError(proxy, err)
			}
			results <- tcpRouteDialResult{
				conn: conn, err: err, index: index, metadata: dialMetadata, proxy: proxy,
			}
		}()
	}

	start(0, primaryCtx, primary)
	timer := time.NewTimer(time.Duration(metadata.RoutePlanHedgeDelayMS) * time.Millisecond)
	defer timer.Stop()
	secondaryStarted := false
	pending := 1
	errorsSeen := make([]error, 0, 2)
	failedAdapters := make([]string, 0, 2)
	startSecondary := func() {
		if secondaryStarted {
			return
		}
		secondaryStarted = true
		metadata.RoutePlanHedged = true
		pending++
		start(1, secondaryCtx, secondary)
	}

	for pending > 0 {
		select {
		case <-ctx.Done():
			cancelPrimary()
			cancelSecondary()
			failedAdapters = appendRouteDialFailure(failedAdapters, primary.Name())
			if secondaryStarted {
				failedAdapters = appendRouteDialFailure(failedAdapters, secondary.Name())
			}
			metadata.RoutePlanFailedAdapters = append([]string(nil), failedAdapters...)
			drainLosingTCPRouteDials(results, pending)
			return nil, metadata, primary, ctx.Err()
		case <-timer.C:
			startSecondary()
		case result := <-results:
			pending--
			if result.err == nil && result.conn != nil {
				if result.index == 0 {
					cancelSecondary()
				} else {
					cancelPrimary()
				}
				metadata.RoutePlanWinnerAdapter = result.proxy.Name()
				metadata.RoutePlanHedged = secondaryStarted
				metadata.RoutePlanFailedAdapters = append([]string(nil), failedAdapters...)
				if result.proxy.Name() != metadata.RouteOriginalAdapter {
					metadata.RoutePlanApplied = true
				}
				drainLosingTCPRouteDials(results, pending)
				return result.conn, result.metadata, result.proxy, nil
			}
			if result.err == nil {
				result.err = errors.New("adaptive candidate dial returned no connection")
				onError(result.proxy, result.err)
			}
			if result.err != nil {
				if result.conn != nil {
					_ = result.conn.Close()
				}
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
		if err := ctx.Err(); err != nil {
			return nil, metadata, primary, err
		}
		fallbackMetadata := metadata.Clone()
		conn, err := fallback.DialContext(ctx, fallbackMetadata)
		if err == nil && conn != nil {
			metadata.RoutePlanWinnerAdapter = fallback.Name()
			metadata.RoutePlanHedged = true
			metadata.RoutePlanApplied = fallback.Name() != metadata.RouteOriginalAdapter
			metadata.RoutePlanFailedAdapters = append([]string(nil), failedAdapters...)
			return conn, fallbackMetadata, fallback, nil
		}
		if conn != nil {
			_ = conn.Close()
		}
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

func drainLosingTCPRouteDials(results <-chan tcpRouteDialResult, pending int) {
	if pending <= 0 {
		return
	}
	go func() {
		for ; pending > 0; pending-- {
			result := <-results
			if result.conn != nil {
				_ = result.conn.Close()
			}
		}
	}()
}
