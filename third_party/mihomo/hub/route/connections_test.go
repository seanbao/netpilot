package route

import (
	"context"
	"errors"
	"io"
	"net"
	"testing"
	"time"

	"github.com/gobwas/ws"
	"github.com/metacubex/http"
	"github.com/metacubex/http/httptest"
	"github.com/metacubex/mihomo/tunnel/statistic"
)

func TestControllerShutdownClosesConnectionsWebSocket(t *testing.T) {
	listener, err := net.Listen("tcp4", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	stop := launchController(&http.Server{Handler: router(false, "session-key", "", Cors{})}, listener, "test")
	t.Cleanup(stop)
	ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
	defer cancel()
	conn, buffered, _, err := ws.Dial(ctx, "ws://"+listener.Addr().String()+"/connections?token=session-key&interval=60000")
	if err != nil {
		t.Fatal(err)
	}
	defer conn.Close()
	conn.SetReadDeadline(time.Now().Add(3 * time.Second))
	var reader io.Reader = conn
	if buffered != nil {
		reader = buffered
	}
	if frame, err := ws.ReadFrame(reader); err != nil || frame.Header.OpCode != ws.OpText {
		t.Fatalf("initial connections snapshot: %v, %v", frame.Header, err)
	}
	stop()
	if _, err := ws.ReadFrame(reader); !errors.Is(err, io.EOF) {
		t.Fatalf("retired controller socket: got %v, want EOF", err)
	}
}

type closeTestTracker struct {
	statistic.Tracker
	err   error
	calls int
}

func (*closeTestTracker) ID() string                   { return "851cba40-367a-4802-9d37-88b603ddf59b" }
func (*closeTestTracker) Info() *statistic.TrackerInfo { return nil }
func (c *closeTestTracker) Close() error {
	c.calls++
	if c.err == nil {
		statistic.DefaultManager.Leave(c)
	}
	return c.err
}

func TestSingleConnectionCloseResult(t *testing.T) {
	c := &closeTestTracker{err: errors.New("socket close failed")}
	statistic.DefaultManager.Join(c)
	t.Cleanup(func() { statistic.DefaultManager.Leave(c) })
	router := connectionRouter()
	check := func(wantStatus, wantCalls int) {
		t.Helper()
		w := httptest.NewRecorder()
		router.ServeHTTP(w, httptest.NewRequest(http.MethodDelete, "/"+c.ID(), nil))
		if w.Code != wantStatus || c.calls != wantCalls {
			t.Fatalf("status %d, Close calls %d; want %d, %d", w.Code, c.calls, wantStatus, wantCalls)
		}
	}
	check(http.StatusInternalServerError, 1)
	c.err = nil
	check(http.StatusNoContent, 2)
	check(http.StatusNotFound, 2)
}

func TestBulkConnectionCloseReportsErrors(t *testing.T) {
	c := &closeTestTracker{err: errors.New("socket close failed")}
	statistic.DefaultManager.Join(c)
	t.Cleanup(func() { statistic.DefaultManager.Leave(c) })
	for _, status := range []int{http.StatusInternalServerError, http.StatusNoContent} {
		w := httptest.NewRecorder()
		connectionRouter().ServeHTTP(w, httptest.NewRequest(http.MethodDelete, "/", nil))
		if w.Code != status {
			t.Fatalf("bulk close status %d, want %d", w.Code, status)
		}
		c.err = nil
	}
}
