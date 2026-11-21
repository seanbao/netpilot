//go:build (linux && !android) || windows

package desktophost

import (
	"context"
	"crypto/x509"
	"errors"
	"io"
	"net"
	"net/http"
	"net/http/httptest"
	"net/netip"
	"slices"
	"strings"
	"testing"
	"time"
)

func TestSubscriptionDialAlternatesFamiliesWithinDeadline(t *testing.T) {
	ips := []netip.Addr{
		netip.MustParseAddr("fd00::1"), netip.MustParseAddr("fd00::2"),
		netip.MustParseAddr("192.168.1.1"), netip.MustParseAddr("192.168.1.2"),
	}
	ctx, cancel := context.WithTimeout(t.Context(), time.Second)
	defer cancel()
	var tried []string
	client, peer := net.Pipe()
	defer peer.Close()
	conn, err := dialSubscriptionIPs(ctx, ips, true, "tcp", "443", func(attempt context.Context, _, address string) (net.Conn, error) {
		tried = append(tried, address)
		if len(tried) == 1 {
			deadline, ok := attempt.Deadline()
			if !ok || time.Until(deadline) > time.Second/4 {
				t.Fatal("first attempt did not reserve time for other addresses")
			}
			<-attempt.Done() // A black-holed AAAA record.
			return nil, attempt.Err()
		}
		return client, attempt.Err()
	})
	defer client.Close()
	if err != nil || ctx.Err() != nil || conn != client || !slices.Equal(tried, []string{"[fd00::1]:443", "192.168.1.1:443"}) {
		t.Fatalf("failover: %v, %v", tried, err)
	}

	ctx, cancel = context.WithTimeout(t.Context(), time.Minute)
	defer cancel()
	tried = nil
	dial := func(attempt context.Context, _, address string) (net.Conn, error) {
		deadline, ok := attempt.Deadline()
		if !ok || time.Until(deadline) > 5*time.Second {
			t.Fatal("missing individual connection cap")
		}
		tried = append(tried, address)
		return nil, errors.New("unreachable")
	}
	_, _ = dialSubscriptionIPs(ctx, ips[2:], true, "tcp", "443", dial)
	if !slices.Equal(tried, []string{"192.168.1.1:443", "192.168.1.2:443"}) {
		t.Fatal("single-family fallback", tried)
	}
	tried = nil
	_, err = dialSubscriptionIPs(ctx, append(ips, netip.MustParseAddr("127.0.0.1")), true, "tcp", "443", dial)
	if err == nil || len(tried) != 0 {
		t.Fatal("dialed before checking every answer")
	}
}

func TestSubscriptionHTTPPolicy(t *testing.T) {
	client := fetchClient(false)
	tr := client.Transport.(*http.Transport)
	if tr.DialTLSContext == nil || tr.ResponseHeaderTimeout != 10*time.Second || client.Timeout != 20*time.Second {
		t.Fatal("unexpected subscription phase deadlines")
	}
	agent := make(chan string, 1)
	origin := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		agent <- r.UserAgent()
		_, _ = w.Write([]byte("profile"))
	}))
	defer origin.Close()
	ctx, cancel := context.WithTimeout(t.Context(), 3*time.Second)
	defer cancel()
	wantDeadline, _ := ctx.Deadline()
	fixture := origin.Client()
	fixture.Transport.(*http.Transport).DialContext = func(detached context.Context, network, addr string) (net.Conn, error) {
		if got, _ := detached.Value(subscriptionDialDeadline{}).(time.Time); !got.Equal(wantDeadline) {
			return nil, errors.New("lost the request's shorter dial deadline")
		}
		return new(net.Dialer).DialContext(detached, network, addr)
	}
	data, _, err := downloadSubscription(ctx, fixture, origin.URL)
	if err != nil || string(data) != "profile" {
		t.Fatal(string(data), err)
	}
	version, _, _ := strings.Cut(buildVersion(), "+")
	if got := <-agent; got != "NetPilot/"+version+" mihomo" {
		t.Fatal("unexpected subscription user agent", got)
	}
}

func TestSubscriptionTLSFailoverVerifiesHostname(t *testing.T) {
	stalled, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	defer stalled.Close()
	helloBytes := make(chan int64, 1)
	go func() {
		conn, err := stalled.Accept()
		if err != nil {
			return
		}
		defer conn.Close()
		n, _ := io.Copy(io.Discard, conn) // Accept the ClientHello but never answer it.
		helloBytes <- n
	}()
	origin := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Host != "example.com" || r.TLS.ServerName != r.Host {
			t.Errorf("unexpected HTTP host %q or TLS name %q", r.Host, r.TLS.ServerName)
		}
		io.WriteString(w, "profile")
	}))
	defer origin.Close()
	roots := x509.NewCertPool()
	roots.AddCert(origin.Certificate())
	client := fetchClient(true)
	tr := client.Transport.(*http.Transport)
	v6, v4 := netip.MustParseAddr("fd00::1"), netip.MustParseAddr("192.168.1.1")
	var tried []string
	tr.DialTLSContext = subscriptionTLSDialer(true, func(_ context.Context, _, host string) ([]netip.Addr, error) {
		if host == "example.com" {
			return []netip.Addr{v6, v4}, nil
		}
		return []netip.Addr{v4}, nil // Same trusted certificate, wrong hostname.
	}, func(ctx context.Context, network, addr string) (net.Conn, error) {
		tried = append(tried, addr)
		target := origin.Listener.Addr()
		if addr == "[fd00::1]:443" {
			target = stalled.Addr()
		}
		return new(net.Dialer).DialContext(ctx, network, target.String())
	}, roots)
	ctx, cancel := context.WithTimeout(t.Context(), 2*time.Second)
	defer cancel()
	data, _, err := downloadSubscription(ctx, client, "https://example.com/feed")
	if err != nil || string(data) != "profile" || !slices.Equal(tried, []string{"[fd00::1]:443", "192.168.1.1:443"}) {
		t.Fatalf("TLS fallback: %q, %v, %v", data, tried, err)
	}
	select {
	case n := <-helloBytes:
		if n == 0 {
			t.Fatal("first address never received a TLS handshake")
		}
	case <-ctx.Done():
		t.Fatal("stalled TLS connection was not closed")
	}
	if _, _, err := downloadSubscription(t.Context(), client, "https://other.invalid/feed"); err == nil {
		t.Fatal("accepted a certificate for another hostname")
	}
}
