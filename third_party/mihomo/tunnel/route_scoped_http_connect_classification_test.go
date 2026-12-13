package tunnel

import (
	"context"
	"errors"
	"fmt"
	"net"
	"os"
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
			if got := routeScopedTCPErrorKind(typed); got != want {
				t.Fatalf("typed%d got%s want%s", code, got, want)
			}
			if got := routeScopedTCPErrorKind(errors.New(typed.Error())); got != "dial_error" {
				t.Fatal("display text minted confirmed failure", got)
			}
			for ctxErr, expected := range map[error]string{context.Canceled: "cancelled", context.DeadlineExceeded: "dial_timeout"} {
				if got := routeScopedTCPErrorKind(errors.Join(ctxErr, typed)); got != expected {
					t.Fatal("incorrect control classification", got)
				}
			}
		})
	}
	if got := routeScopedTCPErrorKind(errors.Join(context.Canceled, syscall.ECONNREFUSED)); got != "cancelled" {
		t.Fatal("cancellation joined with refusal learned failure", got)
	}
	if got := routeScopedTCPErrorKind(fmt.Errorf("socket: %w", syscall.ECONNREFUSED)); got != "connection_refused" {
		t.Fatal("genuine refusal lost", got)
	}
	for _, err := range []error{os.ErrDeadlineExceeded, errRouteScopedTCPAttemptBudget, context.DeadlineExceeded} {
		if got := routeScopedTCPErrorKind(fmt.Errorf("attempt: %w", err)); got != "dial_timeout" {
			t.Fatalf("%v classified as %q", err, got)
		}
	}
	if got := routeScopedTCPErrorKind(nil); got != "" {
		t.Fatal("success invented error", got)
	}
}

func TestScopedTCPSocksReplyRequiresAnActualRefusal(t *testing.T) {
	refused := fmt.Errorf("adapter: %w", socks5.ErrConnectionRefused)
	if got := routeScopedTCPErrorKind(refused); got != "proxy_connect_rejected" {
		t.Fatalf("SOCKS5 refusal reported %q", got)
	}
	for _, err := range []error{
		errors.New(refused.Error()), socks5.ErrConnectionNotAllowed, socks5.ErrAuth,
	} {
		if got := routeScopedTCPErrorKind(err); got != "dial_error" {
			t.Errorf("%v reported %q", err, got)
		}
	}
}

func TestScopedTCPDialFailurePreservesTypedUnreachableAndReset(t *testing.T) {
	for cause, want := range map[error]string{
		syscall.ENETUNREACH: "network_unreachable", syscall.EHOSTUNREACH: "network_unreachable",
		syscall.ECONNRESET: "connection_reset", socks5.ErrHostUnreachable: "network_unreachable",
		socks5.ErrNetworkUnreachable: "network_unreachable",
	} {
		err := &net.OpError{Op: "dial", Net: "tcp", Err: cause}
		if got := routeScopedTCPErrorKind(err); got != want {
			t.Errorf("%v: got %q, want %q", err, got, want)
		}
		if got := routeScopedTCPErrorKind(errors.Join(context.Canceled, err)); got != "cancelled" {
			t.Errorf("cancelled %v classified as %q", err, got)
		}
		if got := routeScopedTCPErrorKind(errors.New(err.Error())); got != "dial_error" {
			t.Errorf("untyped %v classified as %q", err, got)
		}
	}
}
