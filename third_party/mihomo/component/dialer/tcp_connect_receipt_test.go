package dialer_test

import (
	"context"
	"encoding/json"
	"io"
	"net"
	"net/netip"
	"testing"
	"time"

	D "github.com/metacubex/mihomo/component/dialer"
)

func TestTCPConnectReceiptRealReturnedSocketAndNoJSONAuthority(t *testing.T) {
	listener, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	defer listener.Close()
	accepted := make(chan net.Conn, 1)
	go func() { conn, _ := listener.Accept(); accepted <- conn }()
	collector := D.NewTCPConnectCollector()
	ctx, cancel := context.WithTimeout(t.Context(), time.Second)
	defer cancel()
	conn, err := D.DialContext(ctx, "tcp4", listener.Addr().String(), D.WithTCPConnectCollector(collector))
	if err != nil {
		t.Fatal(err)
	}
	defer conn.Close()
	peer := <-accepted
	if peer == nil {
		t.Fatal("real socket not accepted")
	}
	defer peer.Close()
	if _, ok := conn.(*net.TCPConn); !ok {
		t.Fatal("observation changed actual socket interfaces")
	}
	a, b := net.Pipe()
	if collector.TakeWinner(a) != nil {
		t.Fatal("unrelated connection selected a real winner receipt")
	}
	a.Close()
	b.Close()
	copyOfCollector := *collector
	receipt := copyOfCollector.TakeWinner(conn)
	if receipt == nil || !receipt.Matches(conn) || receipt.Matches(peer) || receipt.Destination().String() != listener.Addr().String() || receipt.Elapsed() < 0 || receipt.Elapsed() > time.Second {
		t.Fatal("missing exact normal socket/target/monotonic measurement")
	}
	if collector.TakeWinner(conn) != nil {
		t.Fatal("receipt was extracted more than once")
	}
	if copyOfCollector.TakeWinner(conn) != nil {
		t.Fatal("copied collector refilled consumed private receipt")
	}
	collector.Discard()
	if _, err := json.Marshal(receipt); err == nil {
		t.Fatal("private constructor receipt serialized")
	}
	var literal D.TCPConnectReceipt
	if json.Unmarshal([]byte(`{"elapsed_ms":1}`), &literal) == nil || literal.Matches(conn) {
		t.Fatal("caller metadata constructed an actual connect receipt")
	}
	go func() { _, _ = peer.Write([]byte("unchanged-business-data")) }()
	body := make([]byte, len("unchanged-business-data"))
	if _, err := io.ReadFull(conn, body); err != nil || string(body) != "unchanged-business-data" {
		t.Fatal("observing connection timing changed business bytes", err)
	}
	owner := &struct{ value int }{1}
	copyOfReceipt := *receipt
	if !receipt.Bind(owner, 7, conn) || !copyOfReceipt.BoundTo(owner, 7) || copyOfReceipt.Bind(owner, 8, conn) || copyOfReceipt.BoundTo(owner, 8) {
		t.Fatal("copied receipt rebound an original socket to another attempt")
	}
	if receipt.Matches(conn) {
		t.Fatal("bound receipt retained the socket reference instead of its join")
	}
}

func TestTCPConnectReceiptCustomAndCancelledDialRemainUnknown(t *testing.T) {
	for _, cancelled := range []bool{false, true} {
		t.Run(map[bool]string{false: "custom", true: "cancelled"}[cancelled], func(t *testing.T) {
			collector := D.NewTCPConnectCollector()
			ctx, cancel := context.WithCancel(t.Context())
			defer cancel()
			if cancelled {
				cancel()
			}
			var other net.Conn
			custom := D.NetDialerFunc(func(context.Context, string, string) (net.Conn, error) {
				a, b := net.Pipe()
				other = b
				return a, nil
			})
			conn, _ := D.DialContext(ctx, "tcp4", "127.0.0.1:443", D.WithTCPConnectCollector(collector), D.WithNetDialer(custom))
			if conn != nil {
				defer conn.Close()
			}
			if other != nil {
				defer other.Close()
			}
			if collector.TakeWinner(conn) != nil {
				t.Fatal("custom/cancelled return became normal target connection proof")
			}
		})
	}
}

func TestTCPConnectReceiptParallelRaceSelectsOnlyExactWinner(t *testing.T) {
	resolvedTestPreserve(t)
	D.SetTcpConcurrent(true)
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
			peer.Close()
		}
	}()
	t.Cleanup(func() { listener.Close(); <-serverDone })
	_, port, _ := net.SplitHostPort(listener.Addr().String())
	collector := D.NewTCPConnectCollector()
	ctx, cancel := context.WithTimeout(t.Context(), time.Second)
	defer cancel()
	conn, err := D.DialContext(ctx, "tcp4", "winner.example:"+port,
		D.WithResolver(&resolvedTestResolver{ips: []netip.Addr{netip.MustParseAddr("127.0.0.1"), netip.MustParseAddr("127.0.0.1")}}),
		D.WithTCPConnectCollector(collector))
	if err != nil {
		t.Fatal(err)
	}
	defer conn.Close()
	receipt := collector.TakeWinner(conn)
	if receipt == nil || !receipt.Matches(conn) || receipt.Destination().String() != listener.Addr().String() {
		t.Fatal("parallel winner did not retain its own actual socket measurement")
	}
	// Delayed successful losers are closed by the existing race algorithm;
	// they cannot refill a sealed collector or yield a second receipt.
	time.Sleep(10 * time.Millisecond)
	if collector.TakeWinner(conn) != nil {
		t.Fatal("late parallel result refilled an extracted receipt")
	}
}

func TestTCPConnectReceiptLazyTFOIsNotACompletedTargetConnect(t *testing.T) {
	resolvedTestPreserve(t)
	collector := D.NewTCPConnectCollector()
	ctx, cancel := context.WithTimeout(t.Context(), time.Second)
	defer cancel()
	conn, err := D.DialContext(ctx, "tcp4", "127.0.0.1:443", D.WithTFO(true), D.WithTCPConnectCollector(collector))
	if err != nil {
		t.Fatal(err)
	}
	defer conn.Close()
	if collector.TakeWinner(conn) != nil {
		t.Fatal("unopened TFO wrapper constructed a completed TCP receipt")
	}
}

func TestTCPConnectCollectorReuseCannotSealAnotherDial(t *testing.T) {
	listener, err := net.Listen("tcp4", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	defer listener.Close()
	accepted := make(chan net.Conn, 1)
	go func() { peer, _ := listener.Accept(); accepted <- peer }()
	collector := D.NewTCPConnectCollector()
	first, err := D.DialContext(t.Context(), "tcp4", listener.Addr().String(), D.WithTCPConnectCollector(collector))
	if err != nil {
		t.Fatal(err)
	}
	defer first.Close()
	peer := <-accepted
	if peer == nil {
		t.Fatal("first real socket missing")
	}
	defer peer.Close()
	cancelled, cancel := context.WithCancel(t.Context())
	cancel()
	second, _ := D.DialContext(cancelled, "tcp4", listener.Addr().String(), D.WithTCPConnectCollector(collector))
	if second != nil {
		second.Close()
	}
	if collector.TakeWinner(second) != nil {
		t.Fatal("reused/cancelled dial borrowed first receipt")
	}
	if receipt := collector.TakeWinner(first); receipt == nil || !receipt.Matches(first) {
		t.Fatal("reused failing call erased original real winner")
	}
}
