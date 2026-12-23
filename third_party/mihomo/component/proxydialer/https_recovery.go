package proxydialer

import (
	"context"
	"errors"
	"net"
	"time"

	"github.com/metacubex/http"
	C "github.com/metacubex/mihomo/constant"
	"github.com/metacubex/mihomo/tunnel/statistic"
	"github.com/metacubex/tls"
)

// Only the configured automatic fallback group can mint a retry. A selector
// may name that group; its own other members are never enumerated.
type httpsGroup interface {
	PrepareHTTPSRetry() (bind func(context.Context) context.Context, allChecksFailed bool)
}

func automaticHTTPSGroup(root C.ProxyAdapter) httpsGroup {
	if root == nil {
		return nil
	}
	if root.Type() == C.Selector {
		if p, ok := root.(C.Proxy); ok {
			root = p.Adapter()
		}
		selected, ok := root.(interface{ ManualProbeChild(*C.Metadata) C.Proxy })
		if !ok {
			return nil
		}
		root = selected.ManualProbeChild(&C.Metadata{Type: C.INNER, NetWork: C.TCP})
	}
	if root == nil || root.Type() != C.Fallback {
		return nil
	}
	if p, ok := root.(C.Proxy); ok {
		root = p.Adapter()
	}
	target, _ := root.(httpsGroup)
	return target
}

const maxFirstHTTPSAttempt = 1500 * time.Millisecond

type dnsWaiterKey struct{}

// WithDNSWaiterDeadline remembers only a time, never the first caller's
// identity, route, cancellation or credentials. An exchange shared by other
// callers keeps its original deadline. Long or very short waits do not
// benefit from rescheduling the two handshakes.
func WithDNSWaiterDeadline(exchange context.Context, deadline time.Time) context.Context {
	if deadline.IsZero() {
		return exchange
	}
	left := time.Until(deadline)
	if left < maxFirstHTTPSAttempt || left >= 3*maxFirstHTTPSAttempt {
		return exchange
	}
	return context.WithValue(exchange, dnsWaiterKey{}, deadline)
}

// Transport detaches a pending dial from the request for connection reuse.
// A second attempt must never outlive the DNS exchange that paid for it.
type httpsParentKey struct{}

func WithHTTPSParent(ctx context.Context) context.Context {
	return context.WithValue(ctx, httpsParentKey{}, ctx)
}

// BindBootstrapHTTPS applies only to a private provider client with a
// concrete, already bound dialer. This keeps routing inside its candidate.
func BindBootstrapHTTPS(ctx context.Context, t *http.Transport, d C.Dialer) {
	p, ok := d.(proxyDialer)
	if !ok {
		return
	}
	bindTLSRecovery(t, ctx, func(context.Context) C.ProxyAdapter { return p.proxy }, p.DialContext, func(context.Context) context.Context { return ctx })
}

func BindDNSHTTPS(ctx context.Context, t *http.Transport, root func(context.Context) C.ProxyAdapter) {
	bindTLSRecovery(t, ctx, root, t.DialContext, func(dial context.Context) context.Context {
		if parent, ok := dial.Value(httpsParentKey{}).(context.Context); ok {
			return parent
		}
		return dial
	})
}

type dialHTTPS func(context.Context, string, string) (net.Conn, error)

func bindTLSRecovery(t *http.Transport, ctx context.Context, root func(context.Context) C.ProxyAdapter, dial dialHTTPS, parent func(context.Context) context.Context) {
	if t.DialTLSContext != nil || dial == nil || t.TLSClientConfig == nil || automaticHTTPSGroup(root(ctx)) == nil {
		return
	}
	t.DialTLSContext = func(call context.Context, network, address string) (net.Conn, error) {
		host, _, err := net.SplitHostPort(address)
		if err != nil {
			return nil, err
		}
		cfg := t.TLSClientConfig.Clone()
		if cfg.ServerName == "" {
			cfg.ServerName = host
		}
		ctx := parent(call)
		limit := t.TLSHandshakeTimeout
		if limit <= 0 {
			limit = C.DefaultTLSTimeout
		}
		ctx, stop := context.WithTimeout(ctx, limit)
		defer stop()
		group := func() httpsGroup { return automaticHTTPSGroup(root(ctx)) }
		return startHTTPS(ctx, group, func(attempt context.Context) (net.Conn, error) {
			raw, err := dial(attempt, network, address)
			if err != nil {
				if raw != nil {
					_ = raw.Close()
				}
				return nil, err
			}
			c := tls.Client(raw, cfg)
			if err = c.HandshakeContext(attempt); err != nil {
				_ = raw.Close()
				return nil, err
			}
			return c, nil
		})
	}
}

// One serial retry within the caller's deadline. HTTP has not received a
// connection yet: no DNS message, provider credential or body can be replayed.
func startHTTPS(ctx context.Context, group func() httpsGroup, dial func(context.Context) (net.Conn, error)) (net.Conn, error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	generation := statistic.UnderlayGeneration()
	owner := group()
	deadline, ok := ctx.Deadline()
	if owner == nil || !ok || time.Until(deadline) < 2*time.Second {
		return dial(ctx)
	}
	retry, degraded := owner.PrepareHTTPSRetry()
	if retry == nil {
		return dial(ctx)
	}
	// Keep at least half the remaining deadline for a reachable sibling.
	// Only an expired first dial permits a second; never follow a TLS
	// certificate error, an HTTP status or the caller's cancellation.
	budget := time.Until(deadline) / 2
	if budget > maxFirstHTTPSAttempt {
		budget = maxFirstHTTPSAttempt
	}
	// A shared DoH exchange can have five seconds while a waiting socket
	// has only two. If the entire group failed its independent health
	// check, leave room for the second handshake and the waiting dial.
	// This is a scheduling hint, never a deadline for the shared answer.
	if degraded {
		if at, found := ctx.Value(dnsWaiterKey{}).(time.Time); found {
			if left := time.Until(at); left >= maxFirstHTTPSAttempt && left/3 < budget {
				budget = left / 3
			}
		}
	}
	first, cancel := context.WithTimeout(ctx, budget)
	conn, err := dial(first)
	expired := errors.Is(first.Err(), context.DeadlineExceeded)
	cancel()
	if !expired || !errors.Is(err, context.DeadlineExceeded) || conn != nil || ctx.Err() != nil || generation != statistic.UnderlayGeneration() || group() != owner {
		return conn, err
	}
	return dial(retry(ctx))
}
