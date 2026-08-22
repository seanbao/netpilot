package targetverify

import (
	"context"
	"crypto/x509"
	"io"
	"log"
	"net"
	"net/http"
	"net/http/httptest"
	"strconv"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/seanbao/netpilot/internal/routing"
)

func fixture(t *testing.T, handler http.HandlerFunc) (*Engine, Request, Dial) {
	t.Helper()
	server := httptest.NewUnstartedServer(handler)
	server.Config.ErrorLog = log.New(io.Discard, "", 0)
	server.StartTLS()
	t.Cleanup(server.Close)
	roots := x509.NewCertPool()
	roots.AddCert(server.Certificate())
	host, portText, err := net.SplitHostPort(server.Listener.Addr().String())
	if err != nil {
		t.Fatal(err)
	}
	port, _ := strconv.Atoi(portText)
	req := Request{Target: routing.TargetIdentity{Kind: routing.TargetIPv4, Value: host, Port: uint16(port), Protocol: routing.TargetTCP, Family: routing.TargetFamilyIPv4}, Paths: []string{"authorized"}, Timeout: 2 * time.Second}
	dial := func(ctx context.Context, path string, target routing.TargetIdentity) (net.Conn, error) {
		if path != "authorized" || target != req.Target {
			t.Errorf("path or target changed: %s %+v", path, target)
		}
		return (&net.Dialer{}).DialContext(ctx, "tcp", server.Listener.Addr().String())
	}
	return New(roots), req, dial
}

func contract(req *Request, body string) {
	c := HTTPContract{Path: "/check", StatusCode: 200, BodySHA256: hash([]byte(body)), BodyLimit: MaxBodyBytes}
	c.ID = ContractID(req.Target, c)
	req.HTTP = &c
}

func layer(t *testing.T, result Result, name, outcome, code string) {
	t.Helper()
	for _, got := range result.Layers {
		if got.Name == name && got.Outcome == outcome && got.Failure == code {
			return
		}
	}
	t.Fatalf("missing %s/%s/%s in %+v", name, outcome, code, result)
}

func run(t *testing.T, engine *Engine, req Request, dial Dial) Result {
	t.Helper()
	results, err := engine.Verify(context.Background(), req, dial, func() bool { return true })
	if err != nil || len(results) != 1 {
		t.Fatalf("%+v %v", results, err)
	}
	return results[0]
}

func TestTLSOnlyVerifiesIdentityWithoutSendingHTTP(t *testing.T) {
	var requests atomic.Int64
	engine, req, dial := fixture(t, func(http.ResponseWriter, *http.Request) { requests.Add(1) })
	r := run(t, engine, req, dial)
	layer(t, r, "adapter", "returned_connection", "")
	layer(t, r, "tls", "verified", "")
	if requests.Load() != 0 || !validHash(r.CertificateSHA256) || !r.ContextValid || r.ReadBytes <= 0 || r.WrittenBytes <= 0 {
		t.Fatalf("not verified without HTTP: %+v requests=%d", r, requests.Load())
	}
}

func TestHTTPContractChecksCompleteBodyWithoutBusinessCredentials(t *testing.T) {
	var got atomic.Pointer[http.Request]
	body := strings.Repeat("bounded verified response\n", 100)
	engine, req, dial := fixture(t, func(w http.ResponseWriter, r *http.Request) {
		got.Store(r.Clone(context.Background()))
		_, _ = io.WriteString(w, body)
	})
	contract(&req, body)
	r := run(t, engine, req, dial)
	layer(t, r, "http", "verified", "")
	request := got.Load()
	if request == nil || request.Method != "GET" || request.URL.RequestURI() != "/check" || request.ContentLength != 0 || request.Header.Get("Cookie") != "" || request.Header.Get("Authorization") != "" || request.Header.Get("Proxy-Authorization") != "" || request.Header.Get("Accept-Encoding") != "identity" {
		t.Fatalf("unexpected request: %+v", request)
	}
	if !r.BodyComplete || r.BodyBytes != int64(len(body)) || r.BodySHA256 != req.HTTP.BodySHA256 || r.HTTPContractID != req.HTTP.ID {
		t.Fatalf("wrong complete result: %+v", r)
	}
}

func TestUntrustedCertificateCannotBecomeSuccessfulTLS(t *testing.T) {
	_, req, dial := fixture(t, func(http.ResponseWriter, *http.Request) { t.Error("HTTP must not be written") })
	r := run(t, New(x509.NewCertPool()), req, dial)
	layer(t, r, "tls", "failed", "certificate_invalid")
	if r.CertificateSHA256 != "" {
		t.Fatal("unverified certificate promoted")
	}
}

func TestWrongHostnameCannotBorrowTrustedChain(t *testing.T) {
	engine, req, dial := fixture(t, func(http.ResponseWriter, *http.Request) { t.Error("HTTP must not be written") })
	original := req.Target
	req.Target.Kind, req.Target.Value, req.Target.Family = routing.TargetDomain, "wrong.invalid", routing.TargetFamilyAny
	dialWrong := func(ctx context.Context, path string, _ routing.TargetIdentity) (net.Conn, error) {
		return dial(ctx, path, original)
	}
	r := run(t, engine, req, dialWrong)
	layer(t, r, "tls", "failed", "certificate_invalid")
}

func TestHTTPMismatchRedirectAndTruncationStayDistinctFromTLS(t *testing.T) {
	for _, kind := range []string{"body", "redirect", "truncated", "oversize", "encoding"} {
		t.Run(kind, func(t *testing.T) {
			var requests atomic.Int64
			engine, req, dial := fixture(t, func(w http.ResponseWriter, r *http.Request) {
				requests.Add(1)
				switch kind {
				case "redirect":
					w.Header().Set("Location", "https://other.invalid/private")
					w.WriteHeader(302)
				case "truncated":
					w.Header().Set("Content-Length", "100")
					_, _ = io.WriteString(w, "short")
				case "oversize":
					_, _ = io.WriteString(w, strings.Repeat("x", MaxBodyBytes+100))
				case "encoding":
					w.Header().Set("Content-Encoding", "gzip")
					_, _ = io.WriteString(w, "expected")
				default:
					_, _ = io.WriteString(w, "wrong")
				}
			})
			contract(&req, "expected")
			r := run(t, engine, req, dial)
			layer(t, r, "tls", "verified", "")
			code, outcome := "contract_mismatch", "failed"
			if kind == "truncated" {
				code = "transport_failed"
			}
			if kind == "oversize" {
				code, outcome = "byte_budget_exhausted", "unknown"
			}
			layer(t, r, "http", outcome, code)
			if (kind == "truncated" || kind == "oversize") && r.BodyComplete {
				t.Fatalf("partial body promoted: %+v", r)
			}
			if requests.Load() != 1 || r.ReadBytes > MaxReadBytes || r.WrittenBytes > MaxWriteBytes {
				t.Fatalf("unexpected replay or budget: %+v count=%d", r, requests.Load())
			}
		})
	}
}

func TestRateBudgetDoesNotResetWhenCallerRetries(t *testing.T) {
	engine := New(nil)
	now := time.Now()
	engine.now = func() time.Time { return now }
	req := Request{Target: routing.TargetIdentity{Kind: routing.TargetDomain, Value: "example.test", Port: 443, Protocol: routing.TargetTCP, Family: routing.TargetFamilyAny}, Paths: []string{"a"}, Timeout: time.Second}
	dial := func(context.Context, string, routing.TargetIdentity) (net.Conn, error) { return nil, io.EOF }
	for range MaxJobsPerMinute {
		if _, err := engine.Verify(context.Background(), req, dial, func() bool { return true }); err != nil {
			t.Fatal(err)
		}
	}
	if _, err := engine.Verify(context.Background(), req, dial, func() bool { return true }); err != ErrRate {
		t.Fatalf("rate error=%v", err)
	}
	now = now.Add(time.Minute)
	if _, err := engine.Verify(context.Background(), req, dial, func() bool { return true }); err != nil {
		t.Fatal(err)
	}
}

func TestContextChangeAfterDialClosesWithoutTLS(t *testing.T) {
	var current atomic.Bool
	current.Store(true)
	left, right := net.Pipe()
	defer right.Close()
	req := Request{Target: routing.TargetIdentity{Kind: routing.TargetDomain, Value: "example.test", Port: 443, Protocol: routing.TargetTCP, Family: routing.TargetFamilyAny}, Paths: []string{"allowed"}, Timeout: time.Second}
	results, err := New(nil).Verify(context.Background(), req, func(context.Context, string, routing.TargetIdentity) (net.Conn, error) {
		current.Store(false)
		return left, nil
	}, current.Load)
	if err != nil {
		t.Fatal(err)
	}
	layer(t, results[0], "adapter", "unknown", "context_changed")
	if results[0].ContextValid {
		t.Fatal("changed context remains current")
	}
	_ = right.SetReadDeadline(time.Now().Add(time.Second))
	b := make([]byte, 1)
	if n, err := right.Read(b); n != 0 || err != io.EOF {
		t.Fatalf("leaked connection or TLS bytes: %d %v", n, err)
	}
}

func TestCancellationRetainsBoundOnUncooperativeDialsAndClosesLateConnections(t *testing.T) {
	engine := New(nil)
	req := Request{Target: routing.TargetIdentity{Kind: routing.TargetDomain, Value: "example.test", Port: 443, Protocol: routing.TargetTCP, Family: routing.TargetFamilyAny}, Paths: []string{"a", "b", "c"}, Timeout: time.Second}
	ctx, cancel := context.WithCancel(context.Background())
	started := make(chan struct{}, 2)
	release := make(chan struct{})
	var calls atomic.Int64
	peers := make(chan net.Conn, 2)
	dial := func(context.Context, string, routing.TargetIdentity) (net.Conn, error) {
		calls.Add(1)
		started <- struct{}{}
		<-release
		left, right := net.Pipe()
		peers <- right
		return left, nil
	}
	done := make(chan []Result, 1)
	go func() { result, _ := engine.Verify(ctx, req, dial, func() bool { return true }); done <- result }()
	for range 2 {
		<-started
	}
	cancel()
	select {
	case results := <-done:
		for _, r := range results {
			layer(t, r, "check", "unknown", "canceled")
		}
	case <-time.After(time.Second):
		t.Fatal("cancel blocked")
	}
	if engine.InFlightCalls() != 2 {
		t.Fatal("cancelled result falsely implied native cleanup")
	}
	results, err := engine.Verify(context.Background(), req, dial, func() bool { return true })
	if err != nil {
		t.Fatal(err)
	}
	for _, r := range results {
		layer(t, r, "check", "unknown", "capacity_unavailable")
	}
	if calls.Load() != 2 {
		t.Fatalf("unbounded dials: %d", calls.Load())
	}
	close(release)
	for range 2 {
		peer := <-peers
		_ = peer.SetReadDeadline(time.Now().Add(time.Second))
		b := make([]byte, 1)
		if n, err := peer.Read(b); n != 0 || err != io.EOF {
			t.Fatalf("late conn leaked: %d %v", n, err)
		}
		peer.Close()
	}
	deadline := time.Now().Add(time.Second)
	for engine.InFlightCalls() != 0 && time.Now().Before(deadline) {
		time.Sleep(time.Millisecond)
	}
	if engine.InFlightCalls() != 0 {
		t.Fatal("closed late adapters retained a slot")
	}
}

func TestInvalidInputCannotIssueNetworkWork(t *testing.T) {
	req := Request{Target: routing.TargetIdentity{Kind: routing.TargetDomain, Value: "example.test", Port: 443, Protocol: routing.TargetTCP, Family: routing.TargetFamilyAny}, Paths: []string{"a"}, Timeout: time.Second}
	contract(&req, "expected")
	for _, mutate := range []func(*Request){
		func(r *Request) { r.Paths = []string{"a", "a"} },
		func(r *Request) { r.Timeout = 16 * time.Second },
		func(r *Request) { r.Target.Protocol = routing.TargetUDP },
		func(r *Request) { r.HTTP.Path = "/check?token=secret" },
		func(r *Request) { r.HTTP.Path = "https://u:p@example.test/check" },
		func(r *Request) { r.HTTP.Path = "//other.test/check" },
		func(r *Request) { r.HTTP.BodyLimit = MaxBodyBytes + 1 },
		func(r *Request) { r.HTTP.StatusCode = 302 },
		func(r *Request) { r.HTTP.ID = strings.Repeat("a", 64) },
		func(r *Request) { r.Target.Value = "another.test" },
	} {
		candidate := req
		c := *req.HTTP
		candidate.HTTP = &c
		mutate(&candidate)
		_, err := New(nil).Verify(context.Background(), candidate, func(context.Context, string, routing.TargetIdentity) (net.Conn, error) {
			t.Error("invalid request dialed")
			return nil, nil
		}, func() bool { return true })
		if err != ErrInput {
			t.Fatalf("unexpected error: %v", err)
		}
	}
}
