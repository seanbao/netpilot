package nat

import (
	"net/netip"
	"sync"
	"testing"

	C "github.com/metacubex/mihomo/constant"
)

// These are NAT-state units only; the separate 1025-source lab proves actual
// sockets/ACKs. The opaque state is not a route/grant or a serialized witness.
type sourceStateTestSender struct{ identity int }

func (*sourceStateTestSender) Send(p C.PacketAdapter)                  { p.Drop() }
func (*sourceStateTestSender) Process(C.PacketConn, C.WriteBackProxy)  {}
func (*sourceStateTestSender) Close()                                  {}
func (*sourceStateTestSender) DoSniff(*C.Metadata) error               { return nil }
func (*sourceStateTestSender) AddMapping(*C.Metadata, *C.Metadata)     {}
func (*sourceStateTestSender) RestoreReadFrom(a netip.Addr) netip.Addr { return a }

func TestNativeSourceStateBelongsToExactActualSenderEntry(t *testing.T) {
	table := New()
	old, replacement := &sourceStateTestSender{1}, &sourceStateTestSender{2}
	pending, complete, newer := &struct{ stage string }{"pending"}, &struct{ stage string }{"complete"}, &struct{ stage string }{"newer"}
	sender, loaded := table.GetOrCreateWithNativeSource("source", func() (C.PacketSender, any) { return old, pending })
	if loaded || sender != old {
		t.Fatal("first actual entry was not created")
	}
	_, loaded = table.GetOrCreateWithNativeSource("source", func() (C.PacketSender, any) {
		t.Fatal("an existing source invoked a replacement maker")
		return replacement, newer
	})
	if !loaded {
		t.Fatal("existing actual sender was not retained")
	}
	if sender, state, exists := table.LoadNativeSource("source"); !exists || sender != old || state != pending {
		t.Fatal("pending original slot was not visible with its actual sender")
	}
	if table.StoreNativeSource("source", replacement, newer) || !table.StoreNativeSource("source", old, complete) {
		t.Fatal("source state did not require exact sender")
	}
	table.Delete("source")
	if _, _, exists := table.LoadNativeSource("source"); exists {
		t.Fatal("retired actual entry retained separate source authority")
	}
	table.GetOrCreateWithNativeSource("source", func() (C.PacketSender, any) { return replacement, newer })
	if table.StoreNativeSource("source", old, nil) || table.StoreNativeSource("source", old, complete) {
		t.Fatal("late old sender cleared/replaced new sender source state")
	}
	if sender, state, exists := table.LoadNativeSource("source"); !exists || sender != replacement || state != newer {
		t.Fatal("source ABA lost new sender identity/state")
	}
}

func TestNativeSourceStateReadWriteIsBoundedMemoryOnly(t *testing.T) {
	table, sender := New(), &sourceStateTestSender{1}
	initial := &struct{ value int }{0}
	table.GetOrCreateWithNativeSource("source", func() (C.PacketSender, any) { return sender, initial })
	var group sync.WaitGroup
	for worker := 0; worker < 4; worker++ {
		group.Add(1)
		go func(worker int) {
			defer group.Done()
			for index := 0; index < 250; index++ {
				if !table.StoreNativeSource("source", sender, &struct{ value int }{worker*250 + index}) {
					t.Error("actual sender state unexpectedly rejected")
				}
				actual, state, exists := table.LoadNativeSource("source")
				if !exists || actual != sender || state == nil {
					t.Error("concurrent read borrowed or lost actual sender state")
				}
			}
		}(worker)
	}
	group.Wait()
}
