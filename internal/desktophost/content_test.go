//go:build (linux && !android) || windows

package desktophost

import (
	"context"
	"errors"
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
	if tr.TLSHandshakeTimeout != 5*time.Second || tr.ResponseHeaderTimeout != 10*time.Second || client.Timeout != 20*time.Second {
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
