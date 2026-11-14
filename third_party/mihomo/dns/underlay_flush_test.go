package dns

import (
	"context"
	"io"
	"net"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/metacubex/http"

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

type switchingDNSClient struct {
	systemResolverStoreTestClient
	detached               atomic.Bool
	oldStarted, releaseOld chan struct{}
	requests               atomic.Int32
}

func (c *switchingDNSClient) ResetConnection() { c.detached.Store(true) }

func (c *switchingDNSClient) ExchangeContext(ctx context.Context, q *D.Msg) (*D.Msg, error) {
	n := c.requests.Add(1)
	answer := byte(2)
	if !c.detached.Load() {
		answer = 1
		if n == 1 {
			close(c.oldStarted)
			select {
			case <-c.releaseOld:
			case <-ctx.Done():
				return nil, ctx.Err()
			}
		}
	}
	reply := new(D.Msg)
	reply.SetReply(q)
	reply.Answer = []D.RR{&D.A{Hdr: D.RR_Header{Name: q.Question[0].Name, Rrtype: D.TypeA, Class: D.ClassINET, Ttl: 60}, A: net.IPv4(192, 0, 2, answer)}}
	return reply, nil
}

type flushTestResolver struct {
	*Resolver
	published, resume chan struct{}
}

func (r *flushTestResolver) ClearCache() {
	r.Resolver.ClearCache()
	close(r.published)
	<-r.resume
}

func TestUnderlayFlushDetachesBeforeConcurrentQueryCanFillNewGeneration(t *testing.T) {
	client := &switchingDNSClient{oldStarted: make(chan struct{}), releaseOld: make(chan struct{})}
	r := &flushTestResolver{NewResolverFromClient(client), make(chan struct{}), make(chan struct{})}
	oldDefault, oldSystem := resolver.DefaultResolver, resolver.SystemResolver
	defer func() { resolver.DefaultResolver, resolver.SystemResolver = oldDefault, oldSystem }()
	systemClient := &resetCountingClient{}
	resolver.DefaultResolver, resolver.SystemResolver = r, NewResolverFromClient(systemClient)
	ctx, cancel := context.WithTimeout(context.Background(), 4*time.Second)
	defer cancel()
	lookup := func() string {
		ips, err := r.LookupIPv4(ctx, "split.test")
		if err != nil || len(ips) != 1 {
			return ""
		}
		return ips[0].String()
	}
	old := make(chan string, 1)
	go func() { old <- lookup() }()
	select {
	case <-client.oldStarted:
	case <-ctx.Done():
		t.Fatal("old transport did not receive the request")
	}
	var flush sync.WaitGroup
	flush.Add(1)
	go func() { defer flush.Done(); FlushCacheWithDefaultResolver() }()
	<-r.published
	fresh := lookup() // Cache is already visible, but Flush has not returned yet.
	close(client.releaseOld)
	prior := <-old
	close(r.resume)
	flush.Wait()
	if prior != "192.0.2.1" || fresh != "192.0.2.2" || lookup() != fresh || client.requests.Load() != 2 || systemClient.resets != 1 {
		t.Fatalf("old reply %q, post-switch reply %q, requests %d", prior, fresh, client.requests.Load())
	}
}

type slowIdleTransport struct {
	http.RoundTripper
	started, release, closed chan struct{}
}

func (tr *slowIdleTransport) CloseIdleConnections() {
	close(tr.started)
	<-tr.release
	close(tr.closed)
}

func TestDoHResetDetachesWithoutWaitingForOldIdleConnections(t *testing.T) {
	old := &slowIdleTransport{started: make(chan struct{}), release: make(chan struct{}), closed: make(chan struct{})}
	doh := &dnsOverHTTPS{client: &http.Client{Transport: old}}
	defer func() { close(old.release); <-old.closed }()
	reset := make(chan struct{})
	go func() { doh.ResetConnection(); close(reset) }()
	<-old.started
	select {
	case <-reset:
	case <-time.After(time.Second):
		t.Fatal("detaching the client waited for idle connection cleanup")
	}
	if doh.client != nil {
		t.Fatal("old DoH client still published")
	}
}

func TestDoTConnectionBorrowedBeforeFlushCannotRejoinPool(t *testing.T) {
	client := &dnsOverTLS{}
	old, peer := net.Pipe()
	defer peer.Close()
	generation := client.generation
	client.ResetConnection()
	client.returnConnection(old, generation)
	if client.connections.Len() != 0 {
		t.Fatal("old TLS connection returned to new pool")
	}
	_ = peer.SetReadDeadline(time.Now().Add(time.Second))
	var buf [1]byte
	if _, err := peer.Read(buf[:]); err != io.EOF {
		t.Fatalf("old TLS connection remained open: %v", err)
	}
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
