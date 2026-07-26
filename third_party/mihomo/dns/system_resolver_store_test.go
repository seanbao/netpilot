package dns

import (
	"context"
	"fmt"
	"sync"
	"testing"

	D "github.com/miekg/dns"
)

type systemResolverStoreTestClient struct {
	address string
}

func (c *systemResolverStoreTestClient) ExchangeContext(
	context.Context,
	*D.Msg,
) (*D.Msg, error) {
	return nil, nil
}

func (c *systemResolverStoreTestClient) Address() string {
	return c.address
}

func (c *systemResolverStoreTestClient) ResetConnection() {}

func TestSystemResolverStoreSnapshotsDoNotAlias(t *testing.T) {
	store := &systemResolverStore{}
	first := &systemResolverStoreTestClient{address: "first"}
	second := &systemResolverStoreTestClient{address: "second"}
	input := []dnsClient{first}
	store.replace(input)

	input[0] = second
	snapshot := store.snapshot()
	if len(snapshot) != 1 || snapshot[0].Address() != "first" {
		t.Fatalf("stored snapshot = %#v, want isolated first client", snapshot)
	}

	snapshot[0] = second
	if got := store.snapshot()[0].Address(); got != "first" {
		t.Fatalf("snapshot mutation changed store to %q", got)
	}
}

func TestSystemResolverStoreConcurrentReplaceSnapshotAndReset(t *testing.T) {
	store := &systemResolverStore{}
	const iterations = 1000
	var workers sync.WaitGroup
	workers.Add(3)
	go func() {
		defer workers.Done()
		for i := 0; i < iterations; i++ {
			store.replace([]dnsClient{
				&systemResolverStoreTestClient{address: fmt.Sprintf("dns-%d", i)},
			})
		}
	}()
	go func() {
		defer workers.Done()
		for i := 0; i < iterations; i++ {
			for _, client := range store.snapshot() {
				_ = client.Address()
			}
		}
	}()
	go func() {
		defer workers.Done()
		for i := 0; i < iterations; i++ {
			store.resetConnections()
		}
	}()
	workers.Wait()
}
