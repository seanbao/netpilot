package dns

import (
	"context"
	"net"
	"sync/atomic"
	"testing"
	"testing/synctest"
	"time"

	"github.com/metacubex/mihomo/component/resolver"
	"github.com/metacubex/mihomo/component/trie"
	D "github.com/miekg/dns"
)

type resetCountingClient struct {
	systemResolverStoreTestClient
	resets int
}

func (c *resetCountingClient) ResetConnection() { c.resets++ }

func TestResetConnectionIncludesDistinctPolicyClients(t *testing.T) {
	shared, trieOnly, matcherOnly := &resetCountingClient{}, &resetCountingClient{}, &resetCountingClient{}
	tree := trie.New[[]dnsClient]()
	wrapped := warpClientWithDisableTypes(trieOnly, map[string]string{"disable-ipv6": "true"})
	for _, domain := range []string{"one.test", "two.test"} {
		if err := tree.Insert(domain, []dnsClient{shared, wrapped}); err != nil {
			t.Fatal(err)
		}
	}
	r := &Resolver{main: []dnsClient{shared}, fallback: []dnsClient{shared}, policy: []dnsPolicy{
		domainTriePolicy{tree}, domainMatcherPolicy{dnsClients: []dnsClient{shared, matcherOnly, nil}},
	}}
	r.defaultResolver = &Resolver{main: []dnsClient{shared}, defaultResolver: r}
	Resolvers{Resolver: r, DirectResolver: &Resolver{policy: r.policy}}.ResetConnection()
	if shared.resets != 1 || trieOnly.resets != 1 || matcherOnly.resets != 1 {
		t.Fatalf("reset counts: shared %d, trie %d, matcher %d", shared.resets, trieOnly.resets, matcherOnly.resets)
	}
}

type flushTestResolver struct {
	resolver.Resolver
	cleared atomic.Bool
	reset   chan bool
	gate    <-chan struct{}
}

func (r *flushTestResolver) ClearCache() {
	if r.gate != nil {
		<-r.gate
	}
	r.cleared.Store(true)
}
func (r *flushTestResolver) ResetConnection() { r.reset <- r.cleared.Load() }

func TestFlushCacheWithDefaultResolverClearsBeforeReturnAndReset(t *testing.T) {
	oldDefault, oldSystem := resolver.DefaultResolver, resolver.SystemResolver
	defer func() { resolver.DefaultResolver, resolver.SystemResolver = oldDefault, oldSystem }()
	synctest.Test(t, func(t *testing.T) {
		gate, returned := make(chan struct{}), make(chan struct{})
		def := &flushTestResolver{gate: gate, reset: make(chan bool, 1)}
		sys := &flushTestResolver{reset: make(chan bool, 1)}
		resolver.DefaultResolver, resolver.SystemResolver = def, sys
		go func() {
			FlushCacheWithDefaultResolver()
			close(returned)
		}()
		synctest.Wait()
		select {
		case <-returned:
			t.Error("flush returned while the configured cache was blocked")
		default:
		}
		if !sys.cleared.Load() || len(sys.reset) != 0 || len(def.reset) != 0 {
			t.Error("system bootstrap must be cleared first, then all caches before any reset")
		}
		close(gate)
		<-returned
		if !def.cleared.Load() || !<-def.reset || !<-sys.reset {
			t.Fatal("a cache clear or subsequent connection reset was lost")
		}
	})
}

func TestClearCacheRetiresBootstrapAndInflightAnswers(t *testing.T) {
	var requests atomic.Int32
	started, release := make(chan struct{}), make(chan struct{})
	bootstrap := controlledObservedDNS(t, func(w D.ResponseWriter, q *D.Msg) {
		n := requests.Add(1)
		if n == 1 {
			close(started)
			<-release
		}
		reply := new(D.Msg)
		reply.SetReply(q)
		reply.Answer = []D.RR{&D.A{Hdr: D.RR_Header{Name: q.Question[0].Name, Rrtype: D.TypeA, Class: D.ClassINET, Ttl: 60}, A: net.IPv4(192, 0, 2, byte(n))}}
		_ = w.WriteMsg(reply)
	})
	r := &Resolver{defaultResolver: bootstrap}
	bootstrap.defaultResolver = r // safe even if the resolver graph contains a cycle
	ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
	defer cancel()
	lookup := func() string {
		ips, err := bootstrap.LookupIPv4(ctx, "bootstrap.test")
		if err != nil || len(ips) != 1 {
			return ""
		}
		return ips[0].String()
	}
	old := make(chan string, 1)
	go func() { old <- lookup() }()
	<-started
	r.ClearCache()
	fresh := lookup()
	close(release)
	if prior := <-old; fresh != "192.0.2.2" || prior != "192.0.2.1" || lookup() != fresh {
		t.Fatalf("new lookup joined or cached an old answer: fresh %q, prior %q", fresh, prior)
	}
	r.ClearCache()
	if got := lookup(); got != "192.0.2.3" {
		t.Fatalf("bootstrap cache survived flush: %q", got)
	}
}
