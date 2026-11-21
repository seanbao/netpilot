package trusttunnel

import (
	"context"
	"io"
	"strings"
	"testing"

	"github.com/metacubex/http"
)

type testTransport struct {
	idleResets  int
	forceCloses int
}

func (t *testTransport) RoundTrip(*http.Request) (*http.Response, error) {
	return &http.Response{StatusCode: http.StatusOK, Body: io.NopCloser(strings.NewReader("ok"))}, nil
}

func (t *testTransport) CloseIdleConnections()  { t.idleResets++ }
func (t *testTransport) CloseHttp2Connections() { t.forceCloses++ }

func TestPoolResetVisitsEveryClientAndPreservesActiveStreams(t *testing.T) {
	first, second := &testTransport{}, &testTransport{}
	pool := &PoolClient{clients: []*Client{{roundTripper: first}, {roundTripper: second}}}
	pool.ResetConnections()
	if len(pool.clients) != 2 {
		t.Fatal("reset retired pooled clients")
	}
	for _, tr := range []*testTransport{first, second} {
		if tr.idleResets != 1 || tr.forceCloses != 0 {
			t.Fatalf("reset issued %d idle resets and %d force closes", tr.idleResets, tr.forceCloses)
		}
	}
}

func TestResetWaitsForEveryOpenConnectStreamToClose(t *testing.T) {
	ctx := context.Background()
	tr := &testTransport{}
	client := &Client{ctx: ctx, roundTripper: tr}
	open := func() io.Closer {
		t.Helper()
		conn, err := client.Dial(ctx, "stream.test:443")
		if err != nil {
			t.Fatal(err)
		}
		if _, err := io.ReadFull(conn, make([]byte, 2)); err != nil {
			t.Fatal(err)
		}
		return conn
	}
	first, second := open(), open()
	client.ResetConnections()
	first.Close()
	client.ResetConnections()
	if tr.idleResets != 0 {
		t.Fatal("reset an open CONNECT stream after its response headers arrived")
	}
	second.Close()
	if tr.idleResets != 1 || tr.forceCloses != 0 {
		t.Fatalf("last stream close issued %d idle resets and %d force closes", tr.idleResets, tr.forceCloses)
	}
}
