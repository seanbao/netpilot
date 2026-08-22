package constant

import (
	"context"
	"errors"
	"reflect"
	"testing"
	"time"
)

type transferGuardAdapter struct {
	ProxyAdapter
	name  string
	kind  AdapterType
	reads int
}

func (p *transferGuardAdapter) Name() string      { p.reads++; return p.name }
func (p *transferGuardAdapter) Type() AdapterType { p.reads++; return p.kind }

type transferGuardAdmission struct {
	check func(*Metadata, []string, bool) bool
	calls int
}

func (*transferGuardAdmission) Allows(*Metadata) bool {
	panic("adapter traversal must not re-peek native group selection through Allows")
}
func (a *transferGuardAdmission) CheckChain(m *Metadata, chain []string, terminal bool) bool {
	a.calls++
	return a.check(m, chain, terminal)
}

func TestTransferAdapterGuardTCPUDPChainAndCallbackIsolation(t *testing.T) {
	for _, network := range []NetWork{TCP, UDP} {
		t.Run(network.String(), func(t *testing.T) {
			m := &Metadata{NetWork: network}
			var retained [][]string
			a := &transferGuardAdmission{check: func(got *Metadata, chain []string, terminal bool) bool {
				if got != m || terminal != (len(chain) == 2) || len(chain) > 2 || chain[0] != "root" || len(chain) == 2 && chain[1] != "leaf" {
					t.Fatalf("actual guarded traversal differs: %v terminal=%t", chain, terminal)
				}
				retained = append(retained, chain)
				chain[0] = "callback-mutated"
				return true
			}}
			m.RouteTransferPathAdmission = a
			original := context.Background()
			root := &transferGuardAdapter{name: "root", kind: Selector}
			ctx, err := GuardTransferAdapterDial(original, m, root)
			if err != nil || ctx == original {
				t.Fatal("valid actual group traversal did not retain private prefix", err)
			}
			retained[0][0] = "late-callback-mutated"
			leaf := &transferGuardAdapter{name: "leaf", kind: Direct}
			if _, err := GuardTransferAdapterDial(ctx, m, leaf); err != nil || a.calls != 2 || root.reads != 2 || leaf.reads != 2 {
				t.Fatal("guard callback changed subsequent actual traversal", err)
			}
			if ctx.Value(transferDialChainKey{}).([]string)[0] != "root" {
				t.Fatal("callback input aliased private context chain")
			}
		})
	}
}

func TestTransferAdapterGuardCancellationIsControlBeforeCallbacks(t *testing.T) {
	for _, network := range []NetWork{TCP, UDP} {
		for _, deadline := range []bool{false, true} {
			name := network.String() + "/cancelled"
			if deadline {
				name = network.String() + "/deadline"
			}
			t.Run(name, func(t *testing.T) {
				ctx, cancel := context.WithCancel(context.Background())
				want := context.Canceled
				if deadline {
					cancel()
					ctx, cancel = context.WithDeadline(context.Background(), time.Now().Add(-time.Second))
					want = context.DeadlineExceeded
				} else {
					cancel()
				}
				defer cancel()
				a := &transferGuardAdmission{check: func(*Metadata, []string, bool) bool { t.Fatal("cancelled guard callback executed"); return true }}
				p := &transferGuardAdapter{name: "leaf", kind: Direct}
				m := &Metadata{NetWork: network, RouteTransferPathAdmission: a}
				next, err := GuardTransferAdapterDial(ctx, m, p)
				if next != ctx || !errors.Is(err, ErrTransferPathChanged) || !errors.Is(err, want) || a.calls != 0 || p.reads != 0 {
					t.Fatal("cancelled control restriction lost identity or touched adapter", err)
				}
			})
		}
	}
	for _, allowed := range []bool{false, true} {
		t.Run(map[bool]string{false: "cancel_during_denial", true: "cancel_during_acceptance"}[allowed], func(t *testing.T) {
			ctx, cancel := context.WithCancel(context.Background())
			defer cancel()
			a := &transferGuardAdmission{check: func(*Metadata, []string, bool) bool { cancel(); return allowed }}
			m := &Metadata{NetWork: UDP, RouteTransferPathAdmission: a}
			next, err := GuardTransferAdapterDial(ctx, m, &transferGuardAdapter{name: "leaf", kind: Direct})
			if next != ctx || !errors.Is(err, ErrTransferPathChanged) || !errors.Is(err, context.Canceled) || a.calls != 1 {
				t.Fatal("callback-time cancellation became an admitted allocation", err)
			}
		})
	}
}

func TestTransferAdapterGuardNoRestrictionAndFailureBounds(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	for _, m := range []*Metadata{nil, {NetWork: UDP, RoutePlanEnforced: true}} {
		// Metadata flags are not a typed admission. The unchanged native lane
		// remains responsible for ordinary cancellation and routing decisions.
		next, err := GuardTransferAdapterDial(ctx, m, nil)
		if next != ctx || err != nil {
			t.Fatal("missing restriction changed ordinary native behavior", err)
		}
	}
	for _, mode := range []string{"denied", "panic", "nil_adapter"} {
		t.Run(mode, func(t *testing.T) {
			a := &transferGuardAdmission{check: func(*Metadata, []string, bool) bool {
				if mode == "panic" {
					panic("opaque restriction panic")
				}
				return mode != "denied"
			}}
			m := &Metadata{NetWork: UDP, RouteTransferPathAdmission: a}
			var p ProxyAdapter = &transferGuardAdapter{name: "leaf", kind: Direct}
			if mode == "nil_adapter" {
				p = nil
			}
			base := context.Background()
			next, err := GuardTransferAdapterDial(base, m, p)
			if next != base || !errors.Is(err, ErrTransferPathChanged) {
				t.Fatal("malformed/denied typed restriction failed open", err)
			}
		})
	}
	a := &transferGuardAdmission{check: func(_ *Metadata, chain []string, terminal bool) bool {
		if terminal || len(chain) < 1 || len(chain) > 8 {
			t.Fatal("unexpected bounded group chain")
		}
		return true
	}}
	m := &Metadata{NetWork: UDP, RouteTransferPathAdmission: a}
	current := context.Background()
	for i := 0; i < 8; i++ {
		next, err := GuardTransferAdapterDial(current, m, &transferGuardAdapter{name: "group", kind: Selector})
		if err != nil {
			t.Fatal("valid bounded prefix rejected", err)
		}
		current = next
	}
	p := &transferGuardAdapter{name: "overflow", kind: Direct}
	prior := append([]string(nil), current.Value(transferDialChainKey{}).([]string)...)
	if next, err := GuardTransferAdapterDial(current, m, p); next != current || !errors.Is(err, ErrTransferPathChanged) || p.reads != 0 || a.calls != 8 || !reflect.DeepEqual(prior, current.Value(transferDialChainKey{})) {
		t.Fatal("overbound chain invoked callback or extended traversal", err)
	}
}
