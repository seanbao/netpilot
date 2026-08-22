package constant

import (
	"context"
	"errors"
	"net"
	"net/netip"
	"reflect"
	"sync/atomic"
	"time"

	"github.com/metacubex/mihomo/component/dialer"
)

// This is a restriction at actual adapter boundaries, not a consent API. Only
// tunnel's private scoped actor can be accepted as a scoped route selection.
type ScopedExecutionGuard interface {
	CheckAdapter(context.Context, *Metadata, ProxyAdapter, NetWork) (context.Context, error)
	CheckDirectDestination(context.Context, *Metadata, netip.Addr, NetWork) error
}

// Optional measurement at the actual DIRECT target socket. The receipt is
// privately constructed by the normal dialer, not caller-supplied timing.
// Failure/panic means unknown observation and cannot change a business dial.
type ScopedDirectConnectObserver interface {
	ObserveScopedDirectConnect(context.Context, *Metadata, net.Conn, *dialer.TCPConnectReceipt)
}

// Observation only. Tunnel must require the actual opaque outbound receipt;
// an implementation of this interface or a duration/JSON DTO is not authority.
type ScopedProxySetupReceipt interface {
	Matches(net.Conn) bool
	RequestedAddress() string
	Protocol() string
	Elapsed() time.Duration
	StartedAtUnixMS() int64
	FinishedAtUnixMS() int64
	Bind(any, uint64, net.Conn) bool
	BoundTo(any, uint64) bool
}

type ScopedProxySetupObserver interface {
	ObserveScopedProxySetup(context.Context, *Metadata, net.Conn, ScopedProxySetupReceipt)
}

const (
	ProxySetupSocks5Connect = "socks5_connect"
	ProxySetupHTTPConnect   = "http_connect"
)

type scopedProxySetupReceiptType struct{ actual reflect.Type }

var scopedProxySetupType atomic.Pointer[scopedProxySetupReceiptType]

// Cold Go-package composition only. Register the concrete opaque producer
// type once; neither metadata, JSON nor a protocol/name string can replace it.
// The origin check restricts registration; live checks use the Type object.
func RegisterScopedProxySetupReceiptType(actual reflect.Type) bool {
	contract := reflect.TypeOf((*ScopedProxySetupReceipt)(nil)).Elem()
	if actual == nil || actual.Kind() != reflect.Pointer || actual.Elem().Kind() != reflect.Struct || !actual.Implements(contract) ||
		actual.Elem().PkgPath() != "github.com/metacubex/mihomo/adapter/outbound" || actual.Elem().Name() != "ProxySetupReceipt" {
		return false
	}
	if old := scopedProxySetupType.Load(); old != nil {
		return old.actual == actual
	}
	if scopedProxySetupType.CompareAndSwap(nil, &scopedProxySetupReceiptType{actual: actual}) {
		return true
	}
	return scopedProxySetupType.Load().actual == actual
}

// Type identity alone is not a receipt: the actor must also require the
// original opaque handle's Matches/Bind/current owner/attempt/source checks.
func IsActualScopedProxySetupReceipt(observed ScopedProxySetupReceipt) bool {
	registered := scopedProxySetupType.Load()
	return registered != nil && observed != nil && reflect.TypeOf(observed) == registered.actual && !reflect.ValueOf(observed).IsNil()
}

func ScopedProxySetupObservationEnabled(ctx context.Context, m *Metadata) (enabled bool) {
	if ctx == nil || m == nil || m.RouteScopedExecution == nil || ctx.Err() != nil {
		return false
	}
	defer func() {
		if recover() != nil {
			enabled = false
		}
	}()
	actual, _ := ctx.Value(scopedExecutionGuardKey{}).(ScopedExecutionGuard)
	if actual == nil || actual != m.RouteScopedExecution {
		return false
	}
	_, enabled = actual.(ScopedProxySetupObserver)
	return enabled
}

func ObserveScopedProxySetup(ctx context.Context, m *Metadata, conn net.Conn, receipt ScopedProxySetupReceipt) {
	defer func() { _ = recover() }()
	if !ScopedProxySetupObservationEnabled(ctx, m) || !IsActualScopedProxySetupReceipt(receipt) || !receipt.Matches(conn) {
		return
	}
	actual, _ := ctx.Value(scopedExecutionGuardKey{}).(ScopedExecutionGuard)
	actual.(ScopedProxySetupObserver).ObserveScopedProxySetup(ctx, m, conn, receipt)
}

func ObserveScopedDirectConnect(ctx context.Context, m *Metadata, conn net.Conn, receipt *dialer.TCPConnectReceipt) {
	if m == nil || m.RouteScopedExecution == nil || receipt == nil || !receipt.Matches(conn) || ctx.Err() != nil {
		return
	}
	defer func() { _ = recover() }()
	actual, _ := ctx.Value(scopedExecutionGuardKey{}).(ScopedExecutionGuard)
	if actual == nil || actual != m.RouteScopedExecution {
		return
	}
	if observer, ok := actual.(ScopedDirectConnectObserver); ok {
		observer.ObserveScopedDirectConnect(ctx, m, conn, receipt)
	}
}

// Restricts the original automatic group's first child edge without replacing
// its dial/failure/first-write framework or exposing execution authority.
type ScopedAutomaticGroupChildGuard interface {
	AutomaticGroupChild(context.Context, *Metadata, ProxyAdapter) (Proxy, error)
}

func GuardScopedAutomaticGroupChild(ctx context.Context, m *Metadata, group ProxyAdapter) (child Proxy, scoped bool, err error) {
	if m == nil || m.RouteScopedExecution == nil {
		return nil, false, nil
	}
	defer func() {
		if recover() != nil {
			child = nil
			scoped = true
			err = ErrScopedExecutionRevoked
		}
	}()
	guard, _ := ctx.Value(scopedExecutionGuardKey{}).(ScopedExecutionGuard)
	if guard == nil || guard != m.RouteScopedExecution || ctx.Err() != nil {
		return nil, true, ErrScopedExecutionRevoked
	}
	actual, ok := guard.(ScopedAutomaticGroupChildGuard)
	if !ok {
		return nil, true, ErrScopedExecutionRevoked
	}
	child, err = actual.AutomaticGroupChild(ctx, m, group)
	if child == nil && err == nil {
		err = ErrScopedExecutionRevoked
	}
	return child, true, err
}

// Only actual Direct asks for this target-address restriction. Installing it
// on arbitrary proxy server endpoints would reject legitimate local proxies
// and conflate endpoint address with the business destination.
func ScopedExecutionDirectDestinationGuard(ctx context.Context, m *Metadata) (guard dialer.ResolvedDestinationGuard, err error) {
	if m == nil || m.RouteScopedExecution == nil {
		return nil, nil
	}
	defer func() {
		if recover() != nil {
			guard, err = nil, ErrScopedExecutionRevoked
		}
	}()
	actual, _ := ctx.Value(scopedExecutionGuardKey{}).(ScopedExecutionGuard)
	if actual == nil || actual != m.RouteScopedExecution || ctx.Err() != nil {
		return nil, ErrScopedExecutionRevoked
	}
	return &scopedDirectDestinationRestriction{guard: actual, metadata: m}, nil
}

type scopedDirectDestinationRestriction struct {
	guard    ScopedExecutionGuard
	metadata *Metadata
}

func (g *scopedDirectDestinationRestriction) CheckResolvedDestination(ctx context.Context, network string, destination netip.Addr, _ string, lazy bool) (err error) {
	defer func() {
		if recover() != nil {
			err = ErrScopedExecutionRevoked
		}
	}()
	if lazy || (network != "tcp" && network != "tcp4" && network != "tcp6") || ctx.Err() != nil {
		return ErrScopedExecutionRevoked
	}
	return g.guard.CheckDirectDestination(ctx, g.metadata, destination, TCP)
}

func GuardScopedExecutionDirectPacket(ctx context.Context, m *Metadata, destination netip.Addr) (err error) {
	if m == nil || m.RouteScopedExecution == nil {
		return nil
	}
	defer func() {
		if recover() != nil {
			err = ErrScopedExecutionRevoked
		}
	}()
	guard, _ := ctx.Value(scopedExecutionGuardKey{}).(ScopedExecutionGuard)
	if guard == nil || guard != m.RouteScopedExecution || ctx.Err() != nil {
		return ErrScopedExecutionRevoked
	}
	return guard.CheckDirectDestination(ctx, m, destination, UDP)
}

var ErrScopedExecutionRevoked = errors.Join(errors.New("scoped execution fence retired"), ErrTransferPathChanged)

type scopedExecutionGuardKey struct{}

func WithScopedExecutionGuard(ctx context.Context, guard ScopedExecutionGuard) context.Context {
	return context.WithValue(ctx, scopedExecutionGuardKey{}, guard)
}

func GuardScopedExecutionAdapterDial(ctx context.Context, m *Metadata, p ProxyAdapter, network NetWork) (next context.Context, err error) {
	guard, _ := ctx.Value(scopedExecutionGuardKey{}).(ScopedExecutionGuard)
	if guard == nil {
		// A scoped metadata admission cannot silently lose its context restriction.
		if m != nil && m.RouteScopedExecution != nil {
			return ctx, ErrScopedExecutionRevoked
		}
		return ctx, nil
	}
	defer func() {
		if recover() != nil {
			next, err = ctx, ErrScopedExecutionRevoked
		}
	}()
	if ctx.Err() != nil {
		return ctx, errors.Join(ErrScopedExecutionRevoked, ctx.Err())
	}
	return guard.CheckAdapter(ctx, m, p, network)
}
