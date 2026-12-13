package httpmask

import (
	"encoding/base64"
	"io"
	"net"
	"net/http"
	"net/http/httptest"
	"strconv"
	"sync/atomic"
	"testing"
	"time"

	mhttp "github.com/metacubex/http"
)

func TestPullExhaustsConsecutiveUnsuccessfulRequests(t *testing.T) {
	for _, mode := range []string{"poll", "stream"} {
		t.Run(mode, func(t *testing.T) {
			var requests atomic.Int32
			server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				if r.URL.Path != "/pull" {
					w.WriteHeader(http.StatusNoContent)
					return
				}
				if requests.Add(1) > 13 {
					// Hard stop on the first extra request, even on the unmodified implementation.
					w.WriteHeader(http.StatusBadRequest)
					return
				}
				w.WriteHeader(http.StatusServiceUnavailable)
			}))
			defer server.Close()
			c := newTestPullConn(server.URL, mode)
			defer c.Close()
			done := make(chan error, 1)
			go func() {
				var b [1]byte
				_, err := c.Read(b[:])
				done <- err
			}()
			select {
			case err := <-done:
				if err == nil || requests.Load() != 13 {
					t.Fatalf("maintenance requests=%d; user read returned %v", requests.Load(), err)
				}
			case <-time.After(8 * time.Second):
				t.Fatal("read did not return the exhausted transport failure")
			}
		})
	}
}

func TestPullRecoversAcrossInterruptedBodyAndCancelsActiveRead(t *testing.T) {
	for _, mode := range []string{"poll", "stream"} {
		mode := mode
		t.Run(mode, func(t *testing.T) {
			t.Parallel()
			var requests atomic.Int32
			blocked, canceled := make(chan struct{}), make(chan struct{})
			server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				if r.URL.Path != "/pull" {
					w.WriteHeader(http.StatusNoContent)
					return
				}
				n := requests.Add(1)
				switch n {
				case 8, 16:
					payload := "A"
					if n == 16 {
						payload = "B"
					}
					if mode == "poll" {
						payload = base64.StdEncoding.EncodeToString([]byte(payload)) + "\n"
					}
					if n == 8 {
						// End the first successful response early, after delivering A.
						w.Header().Set("Content-Length", strconv.Itoa(len(payload)+10))
					}
					_, _ = io.WriteString(w, payload)
				case 17:
					close(blocked)
					<-r.Context().Done()
					close(canceled)
				default:
					w.WriteHeader(http.StatusServiceUnavailable)
				}
			}))
			defer server.Close()
			c := newTestPullConn(server.URL, mode)
			defer c.Close()
			done := make(chan error, 1)
			var body [2]byte
			go func() {
				_, err := io.ReadFull(c, body[:])
				done <- err
			}()
			select {
			case err := <-done:
				if err != nil || string(body[:]) != "AB" {
					t.Fatalf("received %q, err %v", body, err)
				}
			case <-time.After(10 * time.Second):
				t.Fatal("interrupted data did not recover")
			}
			select {
			case <-blocked:
			case <-time.After(3 * time.Second):
				t.Fatal("new pull did not start")
			}
			c.Close()
			select {
			case <-canceled:
			case <-time.After(3 * time.Second):
				t.Fatal("close did not cancel in-flight server request")
			}
			if got := requests.Load(); got != 17 {
				t.Fatalf("requests after final client close = %d", got)
			}
		})
	}
}

func newTestPullConn(url, mode string) net.Conn {
	info := &sessionDialInfo{
		client:   &mhttp.Client{},
		pullURL:  url + "/pull",
		pushURL:  url + "/push",
		closeURL: url + "/close",
		finURL:   url + "/finish",
	}
	if mode == "poll" {
		return newPollConnFromInfo(info)
	}
	return newStreamSplitConnFromInfo(info)
}
