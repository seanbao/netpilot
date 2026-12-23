package tunnel

import (
	"context"
	"errors"
	"net"
	"syscall"
	"testing"

	"github.com/metacubex/mihomo/component/resolver"
)

func TestLookupFailureCannotAttestNodeRefusalOrTimeout(t *testing.T) {
	for _, tc := range []struct {
		err  error
		want string
	}{
		{resolver.ErrIPNotFound, "dns_failure"},
		{resolver.ErrIPv6Disabled, "dns_failure"},
		{errors.Join(&net.DNSError{IsTimeout: true}, context.DeadlineExceeded), "dns_timeout"},
		{errors.Join(&net.DNSError{}, syscall.ECONNREFUSED), "dns_failure"},
		{errors.Join(&net.DNSError{}, context.Canceled), "cancelled"},
	} {
		if kind := routeAttemptFailureKind(tc.err); kind != tc.want {
			t.Errorf("%v classified %q instead of %q", tc.err, kind, tc.want)
		}
		if kind := routeScopedTCPErrorKind(tc.err); kind == "connection_refused" || kind == "dial_timeout" {
			t.Errorf("DNS was learned as path failure %q", kind)
		}
		if !shouldStopRetry(tc.err) {
			t.Errorf("ordinary dial would repeat the same DNS failure: %v", tc.err)
		}
	}
	if shouldStopRetry(syscall.ECONNREFUSED) || routeScopedTCPErrorKind(syscall.ECONNREFUSED) != "connection_refused" {
		t.Fatal("real refusal lost")
	}
}
