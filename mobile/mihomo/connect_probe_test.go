package mihomo

import (
	"context"
	"errors"
	"reflect"
	"sync"
	"testing"
	"time"

	C "github.com/metacubex/mihomo/constant"
)

func TestConnectProbePathsRunsAtMostTwoCandidatesConcurrentlyWithoutBusinessWrites(t *testing.T) {
	started := make(chan string, 2)
	release := make(chan struct{})
	var lock sync.Mutex
	closed := map[string]int{}
	writes := map[string]int{}
	lookup := func(tag string) (C.Proxy, bool) {
		proxy := &connectProbeTestProxy{
			name: tag,
			dial: func(ctx context.Context, _ *C.Metadata) (C.Conn, error) {
				started <- tag
				select {
				case <-release:
					return &connectProbeTestConn{
						closeFn: func() {
							lock.Lock()
							closed[tag]++
							lock.Unlock()
						},
						writeFn: func() {
							lock.Lock()
							writes[tag]++
							lock.Unlock()
						},
					}, nil
				case <-ctx.Done():
					return nil, ctx.Err()
				}
			},
		}
		return proxy, true
	}

	done := make(chan []ConnectProbeResult, 1)
	go func() {
		results, err := connectProbePaths(
			context.Background(),
			[]string{"DIRECT", "AUTO"},
			"example.com",
			443,
			2*time.Second,
			lookup,
		)
		if err != nil {
			t.Errorf("connectProbePaths: %v", err)
		}
		done <- results
	}()

	seen := map[string]bool{}
	for len(seen) < 2 {
		select {
		case tag := <-started:
			seen[tag] = true
		case <-time.After(time.Second):
			t.Fatal("candidate probes did not start concurrently")
		}
	}
	close(release)
	results := <-done
	if len(results) != 2 || results[0].Tag != "DIRECT" || results[1].Tag != "AUTO" ||
		!results[0].Success || !results[1].Success {
		t.Fatalf("results = %#v", results)
	}
	lock.Lock()
	defer lock.Unlock()
	if !reflect.DeepEqual(closed, map[string]int{"DIRECT": 1, "AUTO": 1}) || len(writes) != 0 {
		t.Fatalf("connect-only probe closed=%#v writes=%#v", closed, writes)
	}
}

func TestConnectProbePathsIsBoundedAndReturnsSanitizedFailures(t *testing.T) {
	if _, err := connectProbePaths(
		context.Background(),
		[]string{"A", "B", "C"},
		"example.com",
		443,
		time.Second,
		func(string) (C.Proxy, bool) { return nil, false },
	); !errors.Is(err, ErrConnectProbeInput) {
		t.Fatalf("three-candidate error = %v", err)
	}

	results, err := connectProbePaths(
		context.Background(),
		[]string{"missing", "timeout"},
		"192.0.2.1",
		443,
		100*time.Millisecond,
		func(tag string) (C.Proxy, bool) {
			if tag == "missing" {
				return nil, false
			}
			return &connectProbeTestProxy{
				name: tag,
				dial: func(ctx context.Context, _ *C.Metadata) (C.Conn, error) {
					<-ctx.Done()
					return nil, errors.New("secret endpoint timeout detail")
				},
			}, true
		},
	)
	if err != nil {
		t.Fatal(err)
	}
	if len(results) != 2 || results[0].FailureCode != ConnectProbeFailurePathUnavailable ||
		results[1].FailureCode != ConnectProbeFailureTimeout {
		t.Fatalf("sanitized results = %#v", results)
	}
	for _, result := range results {
		if result.FailureCode == "secret endpoint timeout detail" {
			t.Fatalf("raw dial error leaked: %#v", result)
		}
	}
}

func TestConnectProbePathsReturnsAtDeadlineWhenAdapterIgnoresContext(t *testing.T) {
	release := make(chan struct{})
	dialReturned := make(chan struct{})
	started := time.Now()
	results, err := connectProbePaths(
		context.Background(),
		[]string{"stuck"},
		"example.com",
		443,
		100*time.Millisecond,
		func(string) (C.Proxy, bool) {
			return &connectProbeTestProxy{
				name: "stuck",
				dial: func(context.Context, *C.Metadata) (C.Conn, error) {
					<-release
					close(dialReturned)
					return nil, errors.New("late private adapter detail")
				},
			}, true
		},
	)
	elapsed := time.Since(started)
	if err != nil || len(results) != 1 || results[0].FailureCode != ConnectProbeFailureTimeout ||
		elapsed < 80*time.Millisecond || elapsed > 500*time.Millisecond {
		t.Fatalf("deadline results=%#v elapsed=%s err=%v", results, elapsed, err)
	}
	close(release)
	select {
	case <-dialReturned:
	case <-time.After(time.Second):
		t.Fatal("late adapter did not return after release")
	}
	deadline := time.Now().Add(time.Second)
	for len(connectProbeDialSlots) != 0 && time.Now().Before(deadline) {
		time.Sleep(time.Millisecond)
	}
	if len(connectProbeDialSlots) != 0 {
		t.Fatal("late adapter retained its global bounded dial slot")
	}
}

func TestParseConnectProbeRequestRejectsAmbiguousTargetsAndTags(t *testing.T) {
	tests := []struct {
		tagsJSON string
		host     string
		port     int32
		timeout  int32
	}{
		{tagsJSON: `[]`, host: "example.com", port: 443, timeout: 1000},
		{tagsJSON: `["DIRECT","DIRECT"]`, host: "example.com", port: 443, timeout: 1000},
		{tagsJSON: `["DIRECT","AUTO","EXTRA"]`, host: "example.com", port: 443, timeout: 1000},
		{tagsJSON: `["DIRECT"]`, host: "https://example.com/", port: 443, timeout: 1000},
		{tagsJSON: `["DIRECT"]`, host: "example.com", port: 0, timeout: 1000},
		{tagsJSON: `["DIRECT"]`, host: "example.com", port: 443, timeout: 30_001},
	}
	for index, test := range tests {
		if _, err := parseConnectProbeRequest(test.tagsJSON, test.host, test.port, test.timeout); !errors.Is(err, ErrConnectProbeInput) {
			t.Fatalf("invalid request %d error = %v", index, err)
		}
	}
	request, err := parseConnectProbeRequest(`["DIRECT","AUTO"]`, "2001:db8::1", 443, 5000)
	if err != nil || !reflect.DeepEqual(request.Tags, []string{"DIRECT", "AUTO"}) ||
		request.Host != "2001:db8::1" || request.Timeout != 5*time.Second {
		t.Fatalf("valid request = %#v err=%v", request, err)
	}
}

func FuzzParseConnectProbeRequest(f *testing.F) {
	f.Add(`["DIRECT","AUTO"]`, "example.com", int32(443), int32(5_000))
	f.Add(`["DIRECT"]`, "2001:db8::1", int32(443), int32(100))
	f.Add(`not-json`, "https://example.com/", int32(0), int32(30_001))
	f.Fuzz(func(t *testing.T, tagsJSON string, host string, port int32, timeoutMS int32) {
		if len(tagsJSON) > 4_096 || len(host) > 512 {
			t.Skip()
		}
		request, err := parseConnectProbeRequest(tagsJSON, host, port, timeoutMS)
		if err != nil {
			return
		}
		if len(request.Tags) == 0 || len(request.Tags) > maxConnectProbeCandidates ||
			request.Port == 0 || request.Timeout < minConnectProbeTimeoutMS*time.Millisecond ||
			request.Timeout > maxConnectProbeTimeoutMS*time.Millisecond {
			t.Fatalf("successful parse escaped bounds: %#v", request)
		}
	})
}

type connectProbeTestProxy struct {
	C.Proxy
	name string
	dial func(context.Context, *C.Metadata) (C.Conn, error)
}

func (p *connectProbeTestProxy) Name() string { return p.name }
func (p *connectProbeTestProxy) DialContext(ctx context.Context, metadata *C.Metadata) (C.Conn, error) {
	return p.dial(ctx, metadata)
}

type connectProbeTestConn struct {
	C.Conn
	closeFn func()
	writeFn func()
}

func (c *connectProbeTestConn) Close() error {
	c.closeFn()
	return nil
}

func (c *connectProbeTestConn) Write(payload []byte) (int, error) {
	c.writeFn()
	return len(payload), nil
}

var _ func(string, string, int32, int32) (string, error) = ConnectProbePathsJSON
