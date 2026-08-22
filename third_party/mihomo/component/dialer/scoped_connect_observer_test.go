package dialer_test

import (
	"context"
	"io"
	"net"
	"net/netip"
	"testing"
	"time"

	"github.com/metacubex/mihomo/adapter/outbound"
	D "github.com/metacubex/mihomo/component/dialer"
	C "github.com/metacubex/mihomo/constant"
)

// Restriction/observation plumbing, not a Native scoped permit constructor.
// The actual Native actor keeps its stricter global-destination guard intact.
type directConnectTestObserver struct {
	conn    net.Conn
	receipt *D.TCPConnectReceipt
	calls   int
}

func (*directConnectTestObserver) CheckAdapter(ctx context.Context, _ *C.Metadata, _ C.ProxyAdapter, _ C.NetWork) (context.Context, error) {
	return ctx, nil
}
func (*directConnectTestObserver) CheckDirectDestination(context.Context, *C.Metadata, netip.Addr, C.NetWork) error {
	return nil
}
func (o *directConnectTestObserver) ObserveScopedDirectConnect(_ context.Context, _ *C.Metadata, conn net.Conn, receipt *D.TCPConnectReceipt) {
	o.conn, o.receipt, o.calls = conn, receipt, o.calls+1
}

func TestDirectConnectObserverActualSocketAndNoOrdinarySideEffect(t *testing.T) {
	resolvedTestPreserve(t)
	listener, err := net.Listen("tcp4", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	defer listener.Close()
	serverDone := make(chan struct{})
	go func() {
		defer close(serverDone)
		for {
			peer, err := listener.Accept()
			if err != nil {
				return
			}
			_, _ = peer.Write([]byte("direct-original-body"))
			peer.Close()
		}
	}()
	t.Cleanup(func() { listener.Close(); <-serverDone })
	port := uint16(listener.Addr().(*net.TCPAddr).Port)
	observer := &directConnectTestObserver{}
	metadata := &C.Metadata{Type: C.INNER, NetWork: C.TCP, DstIP: netip.MustParseAddr("127.0.0.1"), DstPort: port, RouteScopedExecution: observer}
	ctx, cancel := context.WithTimeout(C.WithScopedExecutionGuard(t.Context(), observer), time.Second)
	defer cancel()
	direct := outbound.NewDirect()
	conn, err := direct.DialContext(ctx, metadata)
	if err != nil {
		t.Fatal(err)
	}
	body, err := io.ReadAll(conn)
	conn.Close()
	if err != nil || string(body) != "direct-original-body" || observer.calls != 1 || observer.receipt == nil || !observer.receipt.Matches(observer.conn) || observer.receipt.Destination().Port() != port {
		t.Fatal("actual Direct observer did not retain exact socket/body", err, observer.calls)
	}
	ordinary := metadata.Clone()
	ordinary.RouteScopedExecution = nil
	conn, err = direct.DialContext(t.Context(), ordinary)
	if err != nil {
		t.Fatal(err)
	}
	body, err = io.ReadAll(conn)
	conn.Close()
	if err != nil || string(body) != "direct-original-body" || observer.calls != 1 {
		t.Fatal("ordinary Direct acquired scoped observation or changed bytes", err)
	}
}
