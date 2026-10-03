package outboundgroup

import (
	"context"
	"errors"
	"sync/atomic"
	"testing"

	"github.com/metacubex/mihomo/common/utils"
	C "github.com/metacubex/mihomo/constant"
)

type selectorDelayMember struct {
	C.Proxy
	name  string
	calls atomic.Int32
}

func (m *selectorDelayMember) Name() string { return m.name }

func (m *selectorDelayMember) URLTest(context.Context, string, utils.IntRanges[uint16]) (uint16, error) {
	m.calls.Add(1)
	return 10, nil
}

func TestBoundedSelectorDelayChecksTheRosterBeforeProbing(t *testing.T) {
	first := &selectorDelayMember{name: "First"}
	second := &selectorDelayMember{name: "Second"}
	selector := &Selector{GroupBase: &GroupBase{providerProxies: []C.Proxy{first, first, second}}}
	ctx := context.Background()
	if _, err := selector.BoundedURLTest(ctx, "", nil, 1); !errors.Is(err, ErrSelectorDelayMemberLimit) {
		t.Fatalf("oversized roster error = %v", err)
	}
	if first.calls.Load() != 0 || second.calls.Load() != 0 {
		t.Fatal("admission must precede every probe")
	}
	delays, err := selector.BoundedURLTest(ctx, "", nil, 2)
	if err != nil || len(delays) != 2 || first.calls.Load() != 1 || second.calls.Load() != 1 {
		t.Fatalf("each unique member should be tested once: %v, %v", delays, err)
	}
}
