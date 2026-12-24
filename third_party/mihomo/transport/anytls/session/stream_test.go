package session

import (
	"context"
	"errors"
	"io"
	"net"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/metacubex/mihomo/transport/anytls/padding"
)

func TestRemoteFINWhileWriting(t *testing.T) {
	local, remote := net.Pipe()
	defer remote.Close()
	session := NewClientSession(local, nil)
	session.sendPadding = false
	defer session.Close()
	go io.Copy(io.Discard, remote)
	for i := 1; i <= 64; i++ {
		s := newStream(uint32(i), session)
		var releases atomic.Int32
		s.dieHook = func() { releases.Add(1) }
		start := make(chan struct{})
		var wg sync.WaitGroup
		wg.Add(2)
		go func() {
			defer wg.Done()
			<-start
			_, _ = s.Write([]byte("hello"))
		}()
		go func() {
			defer wg.Done()
			<-start
			s.closeLocally()
		}()
		close(start)
		wg.Wait()
		if _, err := s.Read(make([]byte, 1)); !errors.Is(err, net.ErrClosed) {
			t.Fatalf("read after FIN: %v", err)
		}
		if _, err := s.Write([]byte("after FIN")); !errors.Is(err, net.ErrClosed) {
			t.Fatalf("write after FIN: %v", err)
		}
		if s.PeerFIN() || !errors.Is(s.Close(), net.ErrClosed) || releases.Load() != 1 {
			t.Fatal("second close replaced the remote reason or released twice")
		}
	}
}

func TestReusedSessionPeerCloseAndPoolCleanup(t *testing.T) {
	var pad atomic.Pointer[padding.PaddingFactory]
	padding.UpdatePaddingScheme(padding.DefaultPaddingScheme, &pad)
	var dials atomic.Int32
	client := NewClient(context.Background(), func(context.Context) (net.Conn, error) {
		dials.Add(1)
		local, remote := net.Pipe()
		peer := NewServerSession(remote, func(s *Stream) {
			defer s.Close()
			var b [1]byte
			if _, err := io.ReadFull(s, b[:]); err == nil {
				_ = s.HandshakeSuccess()
				_, _ = s.Write(b[:])
			}
		}, &pad)
		go peer.Run()
		return local, nil
	}, &pad, time.Minute, time.Minute, 0)
	defer client.Close()
	for i := 0; i < 24; i++ {
		conn, err := client.CreateStream(context.Background())
		if err != nil {
			t.Fatal(err)
		}
		_ = conn.SetDeadline(time.Now().Add(2 * time.Second))
		if _, err := conn.Write([]byte{byte(i)}); err != nil {
			t.Fatal(err)
		}
		var b [1]byte
		if _, err := io.ReadFull(conn, b[:]); err != nil || b[0] != byte(i) {
			t.Fatalf("stream %d response: %d, %v", i, b[0], err)
		}
		if _, err := conn.Read(b[:]); !errors.Is(err, net.ErrClosed) {
			t.Fatalf("expected peer FIN: %v", err)
		}
		client.idleCleanupExpTime(time.Time{})
		_ = conn.Close()
	}
	if n := dials.Load(); n >= 24 {
		t.Fatal("no session was reused")
	}
}

func TestClientCloseDuringDialDoesNotPublishLateSession(t *testing.T) {
	var pad atomic.Pointer[padding.PaddingFactory]
	padding.UpdatePaddingScheme(padding.DefaultPaddingScheme, &pad)
	local, peer := net.Pipe()
	defer peer.Close()
	entered, release := make(chan struct{}), make(chan struct{})
	client := NewClient(context.Background(), func(context.Context) (net.Conn, error) {
		close(entered)
		<-release
		return local, nil
	}, &pad, time.Minute, time.Minute, 0)
	result := make(chan error, 1)
	go func() {
		_, err := client.CreateStream(context.Background())
		result <- err
	}()
	<-entered
	_ = client.Close()
	close(release)
	if err := <-result; !errors.Is(err, io.ErrClosedPipe) {
		t.Fatalf("late stream returned %v", err)
	}
	_ = peer.SetReadDeadline(time.Now().Add(time.Second))
	if _, err := peer.Read(make([]byte, 1)); !errors.Is(err, io.EOF) {
		t.Fatalf("late connection still open: %v", err)
	}
}
