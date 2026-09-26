package route

import (
	"errors"
	"net"
	"testing"
	"time"

	"github.com/metacubex/http"
)

func TestControllerServeDistinguishesShutdownFromListenerFailure(t *testing.T) {
	listen := func(t *testing.T) net.Listener {
		t.Helper()
		l, err := net.Listen("tcp4", "127.0.0.1:0")
		if err != nil {
			t.Fatal(err)
		}
		t.Cleanup(func() { _ = l.Close() })
		return l
	}
	t.Run("normal shutdown", func(t *testing.T) {
		l := listen(t)
		server := &http.Server{Handler: http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
			w.WriteHeader(http.StatusNoContent)
		})}
		t.Cleanup(func() { _ = server.Close() })
		done := make(chan error, 1)
		go func() { done <- serveController(server, l) }()
		client := &http.Client{Timeout: 3 * time.Second}
		res, err := client.Get("http://" + l.Addr().String())
		if err != nil {
			t.Fatal(err)
		}
		res.Body.Close()
		if err := server.Close(); err != nil {
			t.Fatal(err)
		}
		select {
		case err := <-done:
			if err != nil {
				t.Fatalf("intentional controller shutdown reported an error: %v", err)
			}
		case <-time.After(3 * time.Second):
			t.Fatal("controller listener did not stop")
		}
	})
	t.Run("unexpected listener failure", func(t *testing.T) {
		l := listen(t)
		if err := l.Close(); err != nil {
			t.Fatal(err)
		}
		if err := serveController(&http.Server{}, l); !errors.Is(err, net.ErrClosed) {
			t.Fatalf("lost the actual listener error: %v", err)
		}
	})
}
