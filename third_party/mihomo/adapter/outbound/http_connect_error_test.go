package outbound

import (
	"bufio"
	"context"
	"errors"
	"fmt"
	"net"
	"net/http"
	"testing"
	"time"

	C "github.com/metacubex/mihomo/constant"
)

func TestHTTPConnectResponseRetainsTypedStatusAndLegacyText(t *testing.T) {
	for _, tc := range []struct {
		status string
		code   int
		want   string
	}{
		{"200 Connection established", 200, ""},
		{"403 Forbidden", 403, "can not connect remote err code: 403"},
		{"502 Upstream unavailable here", 502, "502 Upstream unavailable here"},
		{"503 Service Unavailable", 503, "503 Service Unavailable"},
		{"504 Gateway Timeout", 504, "504 Gateway Timeout"},
		{"407 Proxy Authentication Required", 407, "HTTP need auth"},
		{"405 Method Not Allowed", 405, "CONNECT method not allowed by proxy"},
		{"500 Internal Server Error", 500, "500 Internal Server Error"},
		{"501 Not Implemented", 501, "501 Not Implemented"},
		{"400 Bad Request", 400, "can not connect remote err code: 400"},
	} {
		t.Run(tc.status, func(t *testing.T) {
			proxy, err := NewHttp(HttpOption{Name: "http-proxy", Server: "127.0.0.1", Port: 8080})
			if err != nil {
				t.Fatal(err)
			}
			client, server := net.Pipe()
			defer client.Close()
			defer server.Close()
			if err := client.SetDeadline(time.Now().Add(2 * time.Second)); err != nil {
				t.Fatal(err)
			}
			if err := server.SetDeadline(time.Now().Add(2 * time.Second)); err != nil {
				t.Fatal(err)
			}
			done := make(chan error, 1)
			go func() {
				request, err := http.ReadRequest(bufio.NewReader(server))
				if err == nil && (request.Method != "CONNECT" || request.Host != "target.example:443" || request.RequestURI != "target.example:443") {
					err = fmt.Errorf("unexpected CONNECT request: %+v", request)
				}
				if err == nil {
					_, err = fmt.Fprintf(server, "HTTP/1.1 %s\r\nContent-Length: 0\r\n\r\n", tc.status)
				}
				done <- err
			}()
			conn, err := proxy.StreamConnContext(context.Background(), client, &C.Metadata{Host: "target.example", DstPort: 443})
			if serverErr := <-done; serverErr != nil {
				t.Fatal(serverErr)
			}
			if tc.code == 200 {
				if err != nil || conn != client {
					t.Fatalf("successful CONNECT: conn=%v, err=%v", conn, err)
				}
				return
			}
			var connect *C.HTTPConnectError
			if conn != nil || !errors.As(err, &connect) || connect.StatusCode != tc.code || connect.Status != tc.status || err.Error() != tc.want {
				t.Fatalf("CONNECT response: conn=%v, typed=%+v, error=%v; want %q", conn, connect, err, tc.want)
			}
		})
	}
}
