package tunnel

import (
	"context"
	"errors"
	"fmt"
	"testing"

	C "github.com/metacubex/mihomo/constant"
)

func TestRouteAttemptHTTPConnectFailureRequiresTypedAllowlistedStatus(t *testing.T) {
	for _, code := range []int{400, 403, 405, 407, 429, 500, 501, 502, 503, 504, 505} {
		t.Run(fmt.Sprint(code), func(t *testing.T) {
			want := "other"
			if code == 403 || code == 502 || code == 503 || code == 504 {
				want = "proxy_connect_rejected"
			}
			err := fmt.Errorf("adapter connect: %w", &C.HTTPConnectError{StatusCode: code, Status: fmt.Sprintf("%d response", code)})
			if got := routeAttemptFailureKind(err); got != want {
				t.Fatalf("typed CONNECT status %d = %q; want %q", code, got, want)
			}
			if got := routeAttemptFailureKind(errors.New(err.Error())); got != "other" {
				t.Fatalf("plain HTTP/error text inferred as CONNECT rejection: %q", got)
			}
		})
	}
	for _, tc := range []struct {
		cause error
		want  string
	}{{context.Canceled, "cancelled"}, {context.DeadlineExceeded, "deadline"}} {
		err := errors.Join(tc.cause, &C.HTTPConnectError{StatusCode: 503, Status: "503 Service Unavailable"})
		if got := routeAttemptFailureKind(err); got != tc.want {
			t.Fatalf("caller context lost to proxy rejection: %q; want %q", got, tc.want)
		}
	}
}

func TestRouteAttemptHTTPConnectRejectionIsRecordedBeforeSuccessfulRetry(t *testing.T) {
	observed := routeAttemptTestObserver(t)
	calls := 0
	proxy := &routeDialTestProxy{name: "GROUP", dial: func(context.Context, *C.Metadata) (C.Conn, error) {
		calls++
		if calls == 1 {
			return nil, &C.HTTPConnectError{StatusCode: 403, Status: "403 Forbidden"}
		}
		return newRouteDialTestConn("LEAF"), nil
	}}
	metadata := routeDialTestMetadata(0)
	metadata.RoutePlanSecondaryAdapter = ""
	conn, _, _, err := dialTCPRoutePlan(context.Background(), proxy, metadata, func(C.Proxy, error) {})
	if err != nil {
		t.Fatal(err)
	}
	defer conn.Close()
	events := routeAttemptTestCollect(t, observed, 2)
	if len(events) != 6 || events[2].Stage != "settled" || events[2].FailureKind != "proxy_connect_rejected" || events[2].DialOutcome != "failed" || events[2].Disposition != "failed" || events[2].ActualAdapter != "" {
		t.Fatalf("CONNECT rejection was not preserved as failed dial: %+v", events)
	}
	if events[5].Disposition != "winner" || events[5].DialOutcome != "returned_connection" || events[5].FailureKind != "" || events[5].ActualAdapter != "LEAF" || events[2].AttemptID == events[5].AttemptID {
		t.Fatalf("successful retry lost separate factual outcome: %+v", events)
	}
}
