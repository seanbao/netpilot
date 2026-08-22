package constant

import (
	"context"
	"errors"
)

var ErrTransferPathChanged = errors.New("transfer evidence path changed before dial")

// Native owns this opaque restriction. It cannot authorize an adapter or
// choose a replacement. CheckChain receives the ACTUAL traversal at the
// TCP/UDP adapter boundary, closing the gap between an Unwrap peek and a
// group dial. CheckChain must enforce its own current typed restrictions;
// applying a TCP-only restriction to UDP does not grant UDP permission.
type TransferPathAdmission interface {
	Allows(*Metadata) bool
	CheckChain(*Metadata, []string, bool) bool
}

type transferDialChainKey struct{}

func GuardTransferAdapterDial(ctx context.Context, m *Metadata, p ProxyAdapter) (next context.Context, err error) {
	if m == nil || m.RouteTransferPathAdmission == nil {
		return ctx, nil
	}
	defer func() {
		if recover() != nil {
			next, err = ctx, ErrTransferPathChanged
		}
	}()
	if err := ctx.Err(); err != nil {
		// Preserve cancellation identity while native health/observers still
		// recognize this pre-allocation control rejection, not target failure.
		return ctx, errors.Join(ErrTransferPathChanged, err)
	}
	parent, _ := ctx.Value(transferDialChainKey{}).([]string)
	if len(parent) >= 8 {
		return ctx, ErrTransferPathChanged
	}
	chain := append(append([]string(nil), parent...), p.Name())
	terminal := true
	switch p.Type() {
	case Selector, URLTest, Fallback, LoadBalance:
		terminal = false
	}
	// The guard receives a detached view. Its retained/mutated callback input
	// cannot alter the immutable prefix passed to a nested adapter invocation.
	allowed := m.RouteTransferPathAdmission.CheckChain(m, append([]string(nil), chain...), terminal)
	if err := ctx.Err(); err != nil {
		return ctx, errors.Join(ErrTransferPathChanged, err)
	}
	if !allowed {
		return ctx, ErrTransferPathChanged
	}
	return context.WithValue(ctx, transferDialChainKey{}, chain), nil
}
