package http

import (
	"context"
	"fmt"
	"io"
	"net"
	stdhttp "net/http"
	"net/http/httptest"
	"net/netip"
	"testing"
	"time"
)

type defaultsLoopbackDialer struct{}

func (defaultsLoopbackDialer) DialContext(ctx context.Context, network, address string) (net.Conn, error) {
	host, _, err := net.SplitHostPort(address)
	if err != nil || net.ParseIP(host) == nil || !net.ParseIP(host).IsLoopback() {
		return nil, fmt.Errorf("test dialer rejects non-loopback address %q", address)
	}
	return (&net.Dialer{}).DialContext(ctx, network, address)
}

func (defaultsLoopbackDialer) ListenPacket(context.Context, string, string, netip.AddrPort) (net.PacketConn, error) {
	return nil, fmt.Errorf("UDP is not part of the loopback HTTP fixture")
}

func TestHTTPUserAgentDefaultsUseRealRequestAndRespectExplicitHeader(t *testing.T) {
	old := UA()
	t.Cleanup(func() { SetUA(old) })
	private, empty := "candidate-private-agent", ""
	for _, tc := range []struct {
		name   string
		header map[string][]string
		option *string
		want   []string
	}{
		{name: "private-option-is-independent", option: &private, want: []string{private, private}},
		{name: "custom-header-precedes-private-option", header: map[string][]string{"user-agent": {"custom-header-agent"}}, option: &private, want: []string{"custom-header-agent", "custom-header-agent"}},
		{name: "explicit-empty-header-precedes-private-option", header: map[string][]string{"User-Agent": {""}}, option: &private, want: []string{"", ""}},
		{name: "explicit-nil-header-precedes-private-option", header: map[string][]string{"uSeR-AgEnT": nil}, option: &private, want: []string{"", ""}},
		{name: "explicit-empty-list-header-precedes-private-option", header: map[string][]string{"USER-AGENT": {}}, option: &private, want: []string{"", ""}},
		{name: "explicit-empty-option-does-not-borrow-global", option: &empty, want: []string{"", ""}},
		{name: "no-option-keeps-current-global-default", want: []string{"formal-global-before", "formal-global-after"}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			observed := make(chan string, 2)
			server := httptest.NewServer(stdhttp.HandlerFunc(func(w stdhttp.ResponseWriter, r *stdhttp.Request) {
				observed <- r.Header.Get("User-Agent")
				_, _ = io.WriteString(w, "actual-loopback-body")
			}))
			defer server.Close()
			options := []Option{WithDialer(defaultsLoopbackDialer{})}
			if tc.option != nil {
				options = append(options, WithUserAgent(*tc.option))
			}
			for i, global := range []string{"formal-global-before", "formal-global-after"} {
				SetUA(global)
				ctx, cancel := context.WithTimeout(t.Context(), 5*time.Second)
				response, err := HttpRequest(ctx, server.URL, "GET", tc.header, nil, options...)
				if err != nil {
					cancel()
					t.Fatal("actual loopback request", err)
				}
				body, readErr := io.ReadAll(response.Body)
				_ = response.Body.Close()
				cancel()
				if readErr != nil || response.StatusCode != stdhttp.StatusOK || string(body) != "actual-loopback-body" {
					t.Fatalf("actual HTTP result status=%d body=%q error=%v", response.StatusCode, body, readErr)
				}
				if got := <-observed; got != tc.want[i] {
					t.Fatalf("wire User-Agent=%q, want %q with global=%q", got, tc.want[i], global)
				}
			}
		})
	}
}
