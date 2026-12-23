package dns

import (
	"context"
	"encoding/binary"
	"errors"
	"io"
	"net"
	"net/netip"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/metacubex/http"
	"github.com/metacubex/quic-go"
	"github.com/metacubex/tls"

	"github.com/metacubex/mihomo/component/ca"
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
	doh := &dnsOverHTTPS{}
	doh.client.current = &http.Client{Transport: old}
	defer func() { close(old.release); <-old.closed }()
	reset := make(chan struct{})
	go func() { doh.ResetConnection(); close(reset) }()
	<-old.started
	select {
	case <-reset:
	case <-time.After(time.Second):
		t.Fatal("detaching the client waited for idle connection cleanup")
	}
	if doh.client.current != nil {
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

// The first dial deliberately ignores cancellation until the test releases it.
// The next dial fails locally before any socket is opened.
type stalledBootstrap struct {
	resolver.Resolver
	started  chan context.Context
	release  chan struct{}
	attempts atomic.Int32
}

func (b *stalledBootstrap) Invalid() bool { return true }
func (b *stalledBootstrap) LookupIPv4(ctx context.Context, host string) ([]netip.Addr, error) {
	return b.LookupIP(ctx, host)
}

func (b *stalledBootstrap) LookupIP(ctx context.Context, _ string) ([]netip.Addr, error) {
	if b.attempts.Add(1) == 1 {
		b.started <- ctx
		<-b.release
	}
	return nil, resolver.ErrIPNotFound
}

func TestUnderlayResetDuringEncryptedDNSDial(t *testing.T) {
	for _, kind := range []string{"DoQ", "DoH3"} {
		t.Run(kind, func(t *testing.T) {
			b := &stalledBootstrap{started: make(chan context.Context, 1), release: make(chan struct{})}
			var client dnsClient
			if kind == "DoQ" {
				client = newDoQ("bootstrap.test:853", b, nil, nil, "")
			} else {
				client = newDoHClient("https://bootstrap.test:443/dns-query", b, true, map[string]string{"h3": "true"}, nil, "")
			}
			ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
			defer cancel()
			defer close(b.release)
			query := func() error {
				_, err := client.ExchangeContext(ctx, new(D.Msg).SetQuestion("query.test.", D.TypeA))
				return err
			}
			old := make(chan error, 1)
			go func() { old <- query() }()
			var dialCtx context.Context
			select {
			case dialCtx = <-b.started:
			case err := <-old:
				t.Fatalf("dial ended before reaching bootstrap: %v", err)
			case <-ctx.Done():
				t.Fatal("dial did not start")
			}
			reset := make(chan struct{})
			go func() { client.ResetConnection(); close(reset) }()
			select {
			case <-reset:
			case <-ctx.Done():
				t.Fatal("reset waited for a network operation")
			}
			if !errors.Is(dialCtx.Err(), context.Canceled) {
				t.Fatalf("retired dial still running: %v", dialCtx.Err())
			}
			if err := query(); err == nil || ctx.Err() != nil || b.attempts.Load() != 2 {
				t.Fatalf("new query did not start independently: %v, dials %d", err, b.attempts.Load())
			}
			b.release <- struct{}{}
			select {
			case err := <-old:
				if !errors.Is(err, context.Canceled) || b.attempts.Load() != 2 {
					t.Fatalf("retired query retried or published: %v, dials %d", err, b.attempts.Load())
				}
			case <-ctx.Done():
				t.Fatal("retired query did not finish")
			}
		})
	}
}

func TestUnderlayLateDialCannotReplaceSharedTransport(t *testing.T) {
	ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
	defer cancel()
	var cache transportCache[int]
	started, release := make(chan struct{}), make(chan struct{})
	defer close(release)
	old, fresh := 1, 2
	var disposed atomic.Int32
	dispose := func(conn *int) error {
		if conn != &old {
			t.Error("new transport disposed")
		}
		disposed.Add(1)
		return nil
	}
	done := make(chan error, 1)
	go func() {
		_, _, err := cache.get(ctx, 0, func(context.Context) (*int, error) {
			close(started)
			<-release
			return &old, nil
		}, dispose)
		done <- err
	}()
	select {
	case <-started:
	case <-ctx.Done():
		t.Fatal("old dial did not start")
	}
	cache.detach(false)
	generation := cache.generation.Load()
	var dials atomic.Int32
	open := func(context.Context) (*int, error) {
		dials.Add(1)
		return &fresh, nil
	}
	var wg sync.WaitGroup
	for i := 0; i < 32; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			conn, _, err := cache.get(ctx, generation, open, dispose)
			if err != nil || conn != &fresh {
				t.Errorf("fresh query failed: %v", err)
			}
		}()
	}
	wg.Wait()
	release <- struct{}{}
	if err := <-done; !errors.Is(err, context.Canceled) || disposed.Load() != 1 {
		t.Fatalf("late dial: %v, disposed %d", err, disposed.Load())
	}
	if _, _, err := cache.get(ctx, 0, open, dispose); !errors.Is(err, context.Canceled) {
		t.Fatalf("retired query used new network: %v", err)
	}
	if conn, reused, err := cache.get(ctx, generation, open, dispose); err != nil || !reused || conn != &fresh || dials.Load() != 1 {
		t.Fatalf("shared connection lost: %v, reused %t, dials %d", err, reused, dials.Load())
	}
}

func TestDoQReusesConnectionAcrossQueriesButNotNetworkChanges(t *testing.T) {
	cert, key, _, err := ca.NewRandomTLSKeyPair(ca.KeyPairTypeP256)
	if err != nil {
		t.Fatal(err)
	}
	pair, err := tls.X509KeyPair([]byte(cert), []byte(key))
	if err != nil {
		t.Fatal(err)
	}
	listener, err := quic.ListenAddr("127.0.0.1:0", &tls.Config{
		Certificates: []tls.Certificate{pair}, NextProtos: []string{NextProtoDQ},
	}, nil)
	if err != nil {
		t.Fatal(err)
	}
	defer listener.Close()
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	client := newDoQ(listener.Addr().String(), nil, map[string]string{"skip-cert-verify": "true"}, nil, "")
	defer client.Close()
	var old *quic.Conn
	for network := 0; network < 2; network++ {
		var server *quic.Conn
		for query := 0; query < 2; query++ {
			request := new(D.Msg).SetQuestion("loopback.test.", D.TypeA)
			done := make(chan error, 1)
			go func() {
				reply, err := client.ExchangeContext(ctx, request)
				if err == nil && (!reply.Response || reply.Id != request.Id) {
					err = D.ErrId
				}
				done <- err
			}()
			if server == nil {
				server, err = listener.Accept(ctx)
				if err != nil {
					t.Fatal(err)
				}
			}
			stream, err := server.AcceptStream(ctx)
			if err != nil {
				t.Fatal(err)
			}
			deadline, _ := ctx.Deadline()
			_ = stream.SetDeadline(deadline)
			frame, err := io.ReadAll(stream)
			if err != nil || len(frame) < 14 || int(binary.BigEndian.Uint16(frame)) != len(frame)-2 || binary.BigEndian.Uint16(frame[2:]) != 0 {
				t.Fatalf("invalid DoQ frame: len %d err %v", len(frame), err)
			}
			frame[4] |= 0x80 // QR bit: empty answer with the same question
			if _, err = stream.Write(frame); err != nil {
				t.Fatal(err)
			}
			_ = stream.Close()
			if err = <-done; err != nil {
				t.Fatal(err)
			}
			if old != nil && query == 0 {
				fresh, config := client.conn.current, client.getQUICConfig()
				client.closeConnWithError(old, quic.Err0RTTRejected)
				if old == fresh || client.conn.current != fresh || client.getQUICConfig() != config {
					t.Fatal("retired request evicted new QUIC connection or tokens")
				}
			}
		}
		old = client.conn.current
		client.ResetConnection()
	}
}
