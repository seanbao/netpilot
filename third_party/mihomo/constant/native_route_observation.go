package constant

import "context"

// Observation only. Failure/panic/unknown never changes a native dial result.
// The actual tunnel frame is private; an arbitrary observer grants no routing
// authority, cannot construct an observed match, and cannot submit Core facts.
type NativeRouteAdapterObserver interface {
	ObserveNativeRouteAdapter(context.Context, *Metadata, ProxyAdapter) context.Context
}

type nativeRouteAdapterObserverContextKey struct{}

func WithNativeRouteAdapterObserver(ctx context.Context, observer NativeRouteAdapterObserver) context.Context {
	return context.WithValue(ctx, nativeRouteAdapterObserverContextKey{}, observer)
}

func ObserveNativeRouteAdapter(ctx context.Context, metadata *Metadata, adapter ProxyAdapter) (next context.Context) {
	next = ctx
	observer, _ := ctx.Value(nativeRouteAdapterObserverContextKey{}).(NativeRouteAdapterObserver)
	if observer == nil {
		return
	}
	defer func() {
		if recover() != nil {
			next = ctx
		}
	}()
	return observer.ObserveNativeRouteAdapter(ctx, metadata, adapter)
}
