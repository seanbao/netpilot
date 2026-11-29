package tunnel

import (
	"context"
	"errors"
	"fmt"
	"syscall"
	"testing"

	C "github.com/metacubex/mihomo/constant"
	"github.com/metacubex/mihomo/transport/socks5"
)

func TestScopedTCPErrorKindRequiresTypedCONNECTAndKeepsCancellationUnknown(t *testing.T) {
	for _, code := range []int{400, 403, 405, 407, 429, 500, 501, 502, 503, 504, 505} {
		t.Run(fmt.Sprint(code), func(t *testing.T) {
			typed := fmt.Errorf("adapter: %w", &C.HTTPConnectError{StatusCode: code, Status: fmt.Sprintf("%d proxy status", code)})
			want := "dial_error"
			if code == 403 || code == 502 || code == 503 || code == 504 {
				want = "proxy_connect_rejected"
			}
			if got := routeScopedTCPErrorKind(typed, false); got != want {
				t.Fatalf("typed%d got%s want%s", code, got, want)
			}
			if got := routeScopedTCPErrorKind(errors.New(typed.Error()), false); got != "dial_error" {
				t.Fatal("display text minted confirmed failure", got)
			}
			for _, ctxErr := range []error{context.Canceled, context.DeadlineExceeded} {
				if got := routeScopedTCPErrorKind(errors.Join(ctxErr, typed), false); got != "dial_error" {
					t.Fatal("caller control state learned target failure", got)
				}
			}
		})
	}
	if got := routeScopedTCPErrorKind(errors.Join(context.Canceled, syscall.ECONNREFUSED), false); got != "dial_error" {
		t.Fatal("cancellation joined with refusal learned failure", got)
	}
	if got := routeScopedTCPErrorKind(fmt.Errorf("socket: %w", syscall.ECONNREFUSED), false); got != "connection_refused" {
		t.Fatal("genuine refusal lost", got)
	}
	if got := routeScopedTCPErrorKind(nil, false); got != "" {
		t.Fatal("success invented error", got)
	}
}

func TestScopedTCPSocksReplyRequiresAnActualRefusal(t *testing.T) {
	refused := fmt.Errorf("adapter: %w", socks5.ErrConnectionRefused)
	if got := routeScopedTCPErrorKind(refused, false); got != "proxy_connect_rejected" {
		t.Fatalf("SOCKS5 refusal reported %q", got)
	}
	for _, err := range []error{
		errors.New(refused.Error()), socks5.ErrConnectionNotAllowed, socks5.ErrAuth,
		errors.Join(context.Canceled, refused), errors.Join(context.DeadlineExceeded, refused),
	} {
		if got := routeScopedTCPErrorKind(err, false); got != "dial_error" {
			t.Errorf("%v reported %q", err, got)
		}
	}
}
