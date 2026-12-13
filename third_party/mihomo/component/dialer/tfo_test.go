package dialer

import (
	"context"
	"errors"
	"io"
	"net"
	"os"
	"sync/atomic"
	"testing"
	"time"
)

func TestTFOCloseWhileFirstWritesAreDialing(t *testing.T) {
	ctx, cancel := context.WithCancel(t.Context())
	defer cancel()
	started, release := make(chan struct{}), make(chan struct{})
	stream, peer := net.Pipe()
	defer peer.Close()
	var dials atomic.Int32
	conn := newTFOConn(ctx, cancel, func(_ context.Context, _ []byte) (net.Conn, error) {
		dials.Add(1)
		close(started)
		<-release // An adapter can finish after its cancellation.
		return stream, nil
	})
	writes := make(chan error, 2)
	for i := 0; i < 2; i++ {
		go func() { _, err := conn.Write([]byte("first")); writes <- err }()
	}
	<-started
	if err := conn.Close(); err != nil {
		t.Fatal(err)
	}
	close(release)
	for i := 0; i < 2; i++ {
		if err := <-writes; !errors.Is(err, io.ErrClosedPipe) {
			t.Fatal("a cancelled early write escaped", err)
		}
	}
	_ = peer.SetReadDeadline(time.Now().Add(time.Second))
	if _, err := peer.Read(make([]byte, 1)); !errors.Is(err, io.EOF) || dials.Load() != 1 || conn.Upstream() != nil {
		t.Fatal("late stream leaked or early data was sent twice", err, dials.Load())
	}
}

func TestTFOExpiredDeadlineCanBeClearedBeforeFirstWrite(t *testing.T) {
	stream, peer := net.Pipe()
	defer peer.Close()
	ctx, cancel := context.WithCancel(t.Context())
	var dials int
	var firstData string
	conn := newTFOConn(ctx, cancel, func(_ context.Context, early []byte) (net.Conn, error) {
		dials++
		firstData = string(early)
		return stream, nil
	})
	defer conn.Close()
	if err := conn.SetDeadline(time.Now().Add(-time.Second)); err != nil {
		t.Fatal(err)
	}
	if n, err := conn.Write([]byte("hello")); n != 0 || !errors.Is(err, os.ErrDeadlineExceeded) || dials != 0 {
		t.Fatalf("expired early write returned (%d, %v), dials %d", n, err, dials)
	}
	if err := conn.SetDeadline(time.Time{}); err != nil {
		t.Fatal(err)
	}
	if n, err := conn.Write([]byte("hello")); n != 5 || err != nil || dials != 1 || firstData != "hello" {
		t.Fatalf("renewed early write returned (%d, %v), dials %d, data %q", n, err, dials, firstData)
	}
}

func TestTFOReadDeadlineBeforeAndAfterFirstWrite(t *testing.T) {
	stream, peer := net.Pipe()
	defer peer.Close()
	ctx, cancel := context.WithCancel(t.Context())
	conn := newTFOConn(ctx, cancel, func(context.Context, []byte) (net.Conn, error) { return stream, nil })
	defer conn.Close()

	read := func() <-chan error {
		done := make(chan error, 1)
		go func() { _, err := conn.Read(make([]byte, 1)); done <- err }()
		return done
	}
	checkTimeout := func(done <-chan error) {
		t.Helper()
		select {
		case err := <-done:
			if !errors.Is(err, os.ErrDeadlineExceeded) {
				t.Fatalf("read returned %v, want deadline exceeded", err)
			}
		case <-time.After(time.Second):
			t.Fatal("read remained blocked after deadline")
		}
	}
	pending := read()
	if err := conn.SetReadDeadline(time.Now()); err != nil {
		t.Fatal(err)
	}
	checkTimeout(pending)
	if err := conn.SetReadDeadline(time.Now().Add(30 * time.Millisecond)); err != nil {
		t.Fatal(err)
	}
	if n, err := conn.Write([]byte("hello")); n != 5 || err != nil {
		t.Fatalf("early write with independent read deadline returned (%d, %v)", n, err)
	}
	checkTimeout(read())
	if err := conn.SetReadDeadline(time.Time{}); err != nil {
		t.Fatal(err)
	}
	go peer.Write([]byte("x"))
	if err := <-read(); err != nil {
		t.Fatal("read after clearing deadline", err)
	}
}

func TestTFOWriteDeadlineCanChangeDuringDial(t *testing.T) {
	stream, peer := net.Pipe()
	defer peer.Close()
	ctx, cancel := context.WithCancel(t.Context())
	started, release := make(chan struct{}), make(chan struct{})
	conn := newTFOConn(ctx, cancel, func(ctx context.Context, _ []byte) (net.Conn, error) {
		close(started)
		select {
		case <-ctx.Done():
			return nil, ctx.Err()
		case <-release:
			return stream, nil
		}
	})
	defer conn.Close()
	first := make(chan error, 1)
	go func() { _, err := conn.Write([]byte("early")); first <- err }()
	<-started
	if err := conn.SetWriteDeadline(time.Now().Add(60 * time.Millisecond)); err != nil {
		t.Fatal(err)
	}
	if err := conn.SetWriteDeadline(time.Time{}); err != nil {
		t.Fatal(err)
	}
	select {
	case err := <-first:
		t.Fatalf("cleared deadline interrupted pending early write: %v", err)
	case <-time.After(90 * time.Millisecond):
	}
	if err := conn.SetWriteDeadline(time.Now().Add(30 * time.Millisecond)); err != nil {
		t.Fatal(err)
	}
	close(release)
	if err := <-first; err != nil {
		t.Fatal(err)
	}
	done := make(chan error, 1)
	go func() { _, err := conn.Write([]byte("next")); done <- err }()
	select {
	case err := <-done:
		if !errors.Is(err, os.ErrDeadlineExceeded) {
			t.Fatalf("published socket write returned %v, want deadline exceeded", err)
		}
	case <-time.After(time.Second):
		t.Fatal("pending write deadline was lost on socket publication")
	}
}

func TestTFOWriteDeadlineCancelsDialAndRejectsLateSocket(t *testing.T) {
	stream, peer := net.Pipe()
	defer peer.Close()
	ctx, cancel := context.WithCancel(t.Context())
	started := make(chan struct{})
	var dials atomic.Int32
	conn := newTFOConn(ctx, cancel, func(ctx context.Context, early []byte) (net.Conn, error) {
		dials.Add(1)
		close(started)
		<-ctx.Done()
		return stream, nil
	})
	defer conn.Close()
	first := make(chan error, 1)
	go func() { _, err := conn.Write([]byte("early")); first <- err }()
	<-started
	if err := conn.SetWriteDeadline(time.Now().Add(20 * time.Millisecond)); err != nil {
		t.Fatal(err)
	}
	select {
	case err := <-first:
		if !errors.Is(err, os.ErrDeadlineExceeded) {
			t.Fatalf("interrupted early write returned %v, want deadline exceeded", err)
		}
	case <-time.After(time.Second):
		t.Fatal("deadline failed to cancel the in-progress early write")
	}
	if err := conn.SetWriteDeadline(time.Time{}); err != nil {
		t.Fatal(err)
	}
	if n, err := conn.Write([]byte("early")); n != 0 || !errors.Is(err, os.ErrDeadlineExceeded) || dials.Load() != 1 {
		t.Fatalf("write after interrupted dial returned (%d, %v), dials %d", n, err, dials.Load())
	}
	if _, err := peer.Read(make([]byte, 1)); !errors.Is(err, io.EOF) {
		t.Fatalf("late socket was not closed: %v", err)
	}
}
