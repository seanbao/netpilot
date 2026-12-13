package tunnel

import (
	"context"
	"errors"
	"net"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	N "github.com/metacubex/mihomo/common/net"
	C "github.com/metacubex/mihomo/constant"
	"github.com/metacubex/mihomo/tunnel/statistic"
)

func TestTCPRoutePlanPrimarySuccessDoesNotStartSecondary(t *testing.T) {
	var secondaryCalls atomic.Int32
	primary := &routeDialTestProxy{name: "PRIMARY", dial: successfulRouteDial("PRIMARY", nil)}
	secondary := &routeDialTestProxy{name: "SECONDARY", dial: func(context.Context, *C.Metadata) (C.Conn, error) {
		secondaryCalls.Add(1)
		return successfulRouteDial("SECONDARY", nil)(context.Background(), nil)
	}}
	restore := installRouteDialTestProxies(primary, secondary)
	t.Cleanup(restore)
	metadata := routeDialTestMetadata(200)

	conn, _, winner, err := dialTCPRoutePlan(context.Background(), primary, metadata, func(C.Proxy, error) {})
	if err != nil {
		t.Fatal(err)
	}
	defer conn.Close()
	if winner.Name() != "PRIMARY" || secondaryCalls.Load() != 0 || metadata.RoutePlanHedged ||
		metadata.RoutePlanWinnerAdapter != "PRIMARY" {
		t.Fatalf("winner=%s secondary_calls=%d metadata=%#v", winner.Name(), secondaryCalls.Load(), metadata)
	}
}

func TestTCPRoutePlanPrimaryFailureStartsSecondaryImmediately(t *testing.T) {
	primaryFailure := errors.New("primary unavailable")
	primary := &routeDialTestProxy{name: "PRIMARY", dial: func(context.Context, *C.Metadata) (C.Conn, error) {
		return nil, primaryFailure
	}}
	secondary := &routeDialTestProxy{name: "SECONDARY", dial: successfulRouteDial("SECONDARY", nil)}
	restore := installRouteDialTestProxies(primary, secondary)
	t.Cleanup(restore)
	metadata := routeDialTestMetadata(2_000)
	started := time.Now()

	conn, _, winner, err := dialTCPRoutePlan(context.Background(), primary, metadata, func(C.Proxy, error) {})
	if err != nil {
		t.Fatal(err)
	}
	defer conn.Close()
	if winner.Name() != "SECONDARY" || time.Since(started) >= 500*time.Millisecond ||
		metadata.RoutePlanWinnerAdapter != "SECONDARY" || !metadata.RoutePlanHedged {
		t.Fatalf("winner=%s elapsed=%s metadata=%#v", winner.Name(), time.Since(started), metadata)
	}
}

func TestTCPRoutePlanHedgeCancelsAndClosesLateLoser(t *testing.T) {
	releasePrimary := make(chan struct{})
	primaryConnReady := make(chan *routeDialTestConn, 1)
	primary := &routeDialTestProxy{name: "PRIMARY", dial: func(context.Context, *C.Metadata) (C.Conn, error) {
		<-releasePrimary // deliberately ignores cancellation until the test releases it
		conn := newRouteDialTestConn("PRIMARY")
		primaryConnReady <- conn
		return conn, nil
	}}
	secondary := &routeDialTestProxy{name: "SECONDARY", dial: successfulRouteDial("SECONDARY", nil)}
	restore := installRouteDialTestProxies(primary, secondary)
	t.Cleanup(restore)
	metadata := routeDialTestMetadata(50)

	conn, _, winner, err := dialTCPRoutePlan(context.Background(), primary, metadata, func(C.Proxy, error) {})
	if err != nil {
		t.Fatal(err)
	}
	defer conn.Close()
	if winner.Name() != "SECONDARY" || !metadata.RoutePlanHedged {
		t.Fatalf("winner=%s metadata=%#v", winner.Name(), metadata)
	}
	close(releasePrimary)
	late := <-primaryConnReady
	deadline := time.Now().Add(time.Second)
	for !late.closed.Load() && time.Now().Before(deadline) {
		time.Sleep(time.Millisecond)
	}
	if !late.closed.Load() {
		t.Fatal("late primary connection was not closed")
	}
}

func TestTCPRoutePlanReturnsAfterBothCandidatesFail(t *testing.T) {
	primaryFailure := errors.New("primary failed")
	secondaryFailure := errors.New("secondary failed")
	primary := &routeDialTestProxy{name: "PRIMARY", dial: func(context.Context, *C.Metadata) (C.Conn, error) {
		return nil, primaryFailure
	}}
	secondary := &routeDialTestProxy{name: "SECONDARY", dial: func(context.Context, *C.Metadata) (C.Conn, error) {
		return nil, secondaryFailure
	}}
	restore := installRouteDialTestProxies(primary, secondary)
	t.Cleanup(restore)
	metadata := routeDialTestMetadata(50)

	conn, _, _, err := dialTCPRoutePlan(context.Background(), primary, metadata, func(C.Proxy, error) {})
	if conn != nil || !errors.Is(err, primaryFailure) || !errors.Is(err, secondaryFailure) {
		t.Fatalf("conn=%#v err=%v", conn, err)
	}
}

func TestTCPRoutePlanClosesConnectionReturnedWithRetiredPath(t *testing.T) {
	for _, lane := range []string{"single", "hedged", "fallback"} {
		t.Run(lane, func(t *testing.T) {
			retired := newRouteDialTestConn("retired")
			t.Cleanup(func() { _ = retired.Close() })
			returnRetired := func(context.Context, *C.Metadata) (C.Conn, error) { return retired, C.ErrTransferPathChanged }
			fail := func(context.Context, *C.Metadata) (C.Conn, error) { return nil, errors.New("connection unavailable") }
			primary := &routeDialTestProxy{name: "PRIMARY", dial: fail}
			secondary := &routeDialTestProxy{name: "SECONDARY", dial: fail}
			fallback := &routeDialTestProxy{name: "FALLBACK", dial: returnRetired}
			t.Cleanup(installRouteDialTestProxies(primary, secondary, fallback))
			m := routeDialTestMetadata(2000)
			switch lane {
			case "single":
				m.RoutePlanSecondaryAdapter = ""
				primary.dial = returnRetired
			case "hedged":
				secondary.dial = returnRetired
			case "fallback":
				m.RoutePlanFallbackAdapters = []string{"FALLBACK"}
			}
			conn, _, _, err := dialTCPRoutePlanOnce(t.Context(), primary, m, func(C.Proxy, error) {})
			if !errors.Is(err, C.ErrTransferPathChanged) || conn != nil || !retired.closed.Load() || retired.writeCalls.Load() != 0 {
				t.Fatal("retired path did not close a returned connection before refresh", err, retired.closed.Load())
			}
		})
	}
}

func TestTCPRoutePlanTriesThirdCandidateOnlyAfterFirstTwoFail(t *testing.T) {
	primaryFailure := errors.New("primary failed")
	secondaryFailure := errors.New("secondary failed")
	secondaryStarted := make(chan struct{})
	releaseSecondary := make(chan struct{})
	var fallbackCalls atomic.Int32
	primary := &routeDialTestProxy{name: "PRIMARY", dial: func(context.Context, *C.Metadata) (C.Conn, error) {
		return nil, primaryFailure
	}}
	secondary := &routeDialTestProxy{name: "SECONDARY", dial: func(context.Context, *C.Metadata) (C.Conn, error) {
		close(secondaryStarted)
		<-releaseSecondary
		return nil, secondaryFailure
	}}
	fallback := &routeDialTestProxy{name: "FALLBACK", dial: successfulRouteDial("FALLBACK", &fallbackCalls)}
	restore := installRouteDialTestProxies(primary, secondary, fallback)
	t.Cleanup(restore)
	metadata := routeDialTestMetadata(50)
	metadata.RoutePlanFallbackAdapters = []string{"FALLBACK"}
	type outcome struct {
		conn   C.Conn
		winner C.Proxy
		err    error
	}
	completed := make(chan outcome, 1)
	go func() {
		conn, _, winner, err := dialTCPRoutePlan(context.Background(), primary, metadata, func(C.Proxy, error) {})
		completed <- outcome{conn: conn, winner: winner, err: err}
	}()
	<-secondaryStarted
	if fallbackCalls.Load() != 0 {
		t.Fatal("third candidate started before secondary failure")
	}
	close(releaseSecondary)
	result := <-completed
	if result.err != nil {
		t.Fatal(result.err)
	}
	defer result.conn.Close()
	if result.winner.Name() != "FALLBACK" || fallbackCalls.Load() != 1 ||
		metadata.RoutePlanWinnerAdapter != "FALLBACK" ||
		len(metadata.RoutePlanFailedAdapters) != 2 {
		t.Fatalf("winner=%s fallback_calls=%d metadata=%#v", result.winner.Name(), fallbackCalls.Load(), metadata)
	}
}

func TestTCPRoutePlanNeverReplaysPeekedBusinessBytesAfterWinnerWrite(t *testing.T) {
	payload := []byte("POST /device-control HTTP/1.1\r\n\r\ncommand=once")
	winnerConn := newRouteDialTestConn("PRIMARY")
	winnerConn.needHandshake = true
	winnerConn.writeErr = errors.New("first write outcome unknown")
	var secondaryCalls atomic.Int32
	primary := &routeDialTestProxy{name: "PRIMARY", dial: func(context.Context, *C.Metadata) (C.Conn, error) {
		return winnerConn, nil
	}}
	secondary := &routeDialTestProxy{name: "SECONDARY", dial: successfulRouteDial("SECONDARY", &secondaryCalls)}
	restore := installRouteDialTestProxies(primary, secondary)
	t.Cleanup(restore)
	metadata := routeDialTestMetadata(2_000)
	inboundRaw, inboundPeer := net.Pipe()
	defer inboundRaw.Close()
	defer inboundPeer.Close()
	inbound := N.NewBufferedConn(inboundRaw)
	writeDone := make(chan struct{})
	go func() {
		_, _ = inboundPeer.Write(payload)
		close(writeDone)
	}()
	if _, err := inbound.Peek(1); err != nil {
		t.Fatal(err)
	}

	remote, _, _, err := dialTCPRoutePlan(context.Background(), primary, metadata, func(C.Proxy, error) {})
	if err != nil {
		t.Fatal(err)
	}
	_, writeErr := completeTCPRouteHandshake(inbound, remote, &sync.Mutex{})
	_ = remote.Close()
	<-writeDone
	if !errors.Is(writeErr, winnerConn.writeErr) || winnerConn.writeCalls.Load() != 1 ||
		string(winnerConn.written) != string(payload) || secondaryCalls.Load() != 0 {
		t.Fatalf(
			"write_err=%v calls=%d bytes=%q secondary_calls=%d",
			writeErr,
			winnerConn.writeCalls.Load(),
			winnerConn.written,
			secondaryCalls.Load(),
		)
	}
}

func TestFailedTCPRoutePlanPublishesZeroByteTerminalFeedback(t *testing.T) {
	statistic.DefaultManager.ResetRecentlyClosed()
	t.Cleanup(statistic.DefaultManager.ResetRecentlyClosed)
	metadata := routeDialTestMetadata(150)
	metadata.RoutePlanFailedAdapters = []string{"PRIMARY", "SECONDARY"}
	primary := &routeDialTestProxy{name: "PRIMARY"}

	rememberFailedTCPRoutePlan(metadata, nil, primary, time.Now().Add(-time.Second))

	snapshot := statistic.DefaultManager.SnapshotWithRecentlyClosed(5 * time.Second)
	var found *statistic.TrackerInfo
	for _, info := range snapshot.Connections {
		if info.Metadata != nil && info.Metadata.RoutePlanGeneration == metadata.RoutePlanGeneration {
			found = info
			break
		}
	}
	if found == nil || found.UploadTotal.Load() != 0 || found.DownloadTotal.Load() != 0 ||
		len(found.Metadata.RoutePlanFailedAdapters) != 2 || found.Chain.String() != "PRIMARY" {
		t.Fatalf("failed route feedback = %#v", found)
	}
}

func routeDialTestMetadata(delayMS uint32) *C.Metadata {
	return &C.Metadata{
		NetWork:                     C.TCP,
		Host:                        "example.com",
		DstPort:                     443,
		RouteOriginalAdapter:        "PRIMARY",
		RoutePlanRecommendedAdapter: "PRIMARY",
		RoutePlanSecondaryAdapter:   "SECONDARY",
		RoutePlanHedgeDelayMS:       delayMS,
		RoutePlanIdentity:           "sha256:test",
		RoutePlanGeneration:         1,
	}
}

func installRouteDialTestProxies(candidates ...C.Proxy) func() {
	previousProxies := Proxies()
	previousProviders := Providers()
	installed := map[string]C.Proxy{"DIRECT": &routeDialTestProxy{name: "DIRECT"}}
	for _, candidate := range candidates {
		installed[candidate.Name()] = candidate
	}
	UpdateProxies(installed, nil)
	return func() { UpdateProxies(previousProxies, previousProviders) }
}

func successfulRouteDial(name string, called *atomic.Int32) func(context.Context, *C.Metadata) (C.Conn, error) {
	return func(context.Context, *C.Metadata) (C.Conn, error) {
		if called != nil {
			called.Add(1)
		}
		return newRouteDialTestConn(name), nil
	}
}

type routeDialTestProxy struct {
	C.Proxy
	name string
	dial func(context.Context, *C.Metadata) (C.Conn, error)
}

func (p *routeDialTestProxy) Name() string { return p.name }
func (p *routeDialTestProxy) DialContext(ctx context.Context, metadata *C.Metadata) (C.Conn, error) {
	if p.dial == nil {
		return nil, errors.New("test proxy has no dial function")
	}
	return p.dial(ctx, metadata)
}

type routeDialTestConn struct {
	N.ExtendedConn
	name          string
	peer          net.Conn
	closed        atomic.Bool
	needHandshake bool
	writeCalls    atomic.Int32
	written       []byte
	writeErr      error
}

func newRouteDialTestConn(name string) *routeDialTestConn {
	left, right := net.Pipe()
	return &routeDialTestConn{ExtendedConn: N.NewExtendedConn(left), name: name, peer: right}
}

func (c *routeDialTestConn) Close() error {
	c.closed.Store(true)
	_ = c.peer.Close()
	return c.ExtendedConn.Close()
}
func (c *routeDialTestConn) NeedHandshake() bool { return c.needHandshake }
func (c *routeDialTestConn) Write(payload []byte) (int, error) {
	c.writeCalls.Add(1)
	c.written = append(c.written, payload...)
	if c.writeErr != nil {
		return 0, c.writeErr
	}
	return len(payload), nil
}
func (c *routeDialTestConn) Chains() C.Chain               { return C.Chain{c.name} }
func (c *routeDialTestConn) ProviderChains() C.Chain       { return nil }
func (c *routeDialTestConn) AppendToChains(C.ProxyAdapter) {}
func (c *routeDialTestConn) RemoteDestination() string     { return "example.com:443" }
