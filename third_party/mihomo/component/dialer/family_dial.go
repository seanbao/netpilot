package dialer

import (
	"context"
	"errors"
	"fmt"
	"net"
	"net/netip"

	"github.com/metacubex/mihomo/component/resolver"
)

// A concurrent, guarded connection already races every resolved address.
// Let it try the same addresses as the resolver completes each family.
// Explicit family order, single-stack, lazy and bootstrap dials keep their
// usual resolver contract. There is still one collector and one deadline.
func dialFamilies(ctx context.Context, host, port string, opt option, r resolver.FamilyResolver) (net.Conn, error) {
	ctx, cancel := context.WithCancel(ctx)
	defer cancel()
	type answer struct {
		ips []netip.Addr
		err error
	}
	answers := make(chan answer, 3) // A, AAAA and one completion
	go func() {
		if ctx.Err() != nil {
			return
		}
		err := r.LookupIPForDial(ctx, host, func(ips []netip.Addr) {
			if len(ips) > 0 {
				select {
				case answers <- answer{ips: ips}:
				case <-ctx.Done():
				}
			}
		})
		select {
		case answers <- answer{err: err}:
		case <-ctx.Done():
		}
	}()
	results := make(chan dialResult)
	pending := 0
	var errs []error
	for answers != nil || pending > 0 {
		select {
		case <-ctx.Done():
			return nil, ctx.Err()
		case a := <-answers:
			if len(a.ips) == 0 {
				answers = nil
				if a.err != nil {
					errs = append(errs, fmt.Errorf("dns resolve failed: %w", a.err))
				}
				continue
			}
			for _, ip := range a.ips {
				pending++
				go func(dst netip.Addr) {
					if ctx.Err() != nil {
						return
					}
					c, err := dialContext(ctx, "tcp", dst.Unmap(), port, opt)
					select {
					case results <- dialResult{Conn: c, error: err}:
					case <-ctx.Done():
						if c != nil {
							_ = c.Close()
						}
					}
				}(ip)
			}
		case res := <-results:
			pending--
			if res.Conn != nil && res.error == nil && ctx.Err() == nil {
				return res.Conn, nil
			}
			if res.Conn != nil {
				_ = res.Conn.Close()
			}
			if res.error != nil {
				errs = append(errs, res.error)
			}
		}
	}
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	if len(errs) == 0 {
		return nil, ErrorNoIpAddress
	}
	return nil, errors.Join(errs...)
}
