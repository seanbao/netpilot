package dns

import (
	"context"
	"errors"
	"net"
	"net/netip"
	"reflect"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"github.com/metacubex/mihomo/component/resolver"
	D "github.com/miekg/dns"
)

var (
	ErrDNSRecoveryUnsupported  = errors.New("configured DNS recovery is unsupported")
	ErrDNSRecoveryBudget       = errors.New("DNS recovery budget exhausted")
	ErrDNSRecoveryCacheChanged = errors.New("DNS recovery cache changed")
	ErrDNSRecoveryAnswer       = errors.New("DNS recovery answer cannot be applied")
)

type boundedRecoveryKey struct{}
type boundedRecovery struct {
	remaining atomic.Int32
	queries   atomic.Int32
	work      sync.WaitGroup
}

// BoundedDNSAnswer retains a native response and its exact prior cache state.
// Only the creating Resolver can apply it. No endpoint or reply is caller supplied.
type BoundedDNSAnswer struct {
	owner            *Resolver
	query            *D.Msg
	message          *D.Msg
	prior            *D.Msg
	priorExpiry      time.Time
	priorHit         bool
	priorRevision    uint64
	received         time.Time
	used             atomic.Bool
	ExchangeAttempts uint32
}

// ExchangeContextBounded executes the configured policy without the ordinary
// cache/singleflight/background refresh path. It is an explicit recovery API;
// ordinary ExchangeContext retains its native scheduling and response behavior.
// maxExchanges bounds UDP/TCP exchange admissions (including dial failures and
// truncated UDP retries); it is not a count of transmitted wire packets.
func (r *Resolver) ExchangeContextBounded(ctx context.Context, query *D.Msg, maxExchanges uint32) (answer *BoundedDNSAnswer, err error) {
	deadline, ok := ctx.Deadline()
	if r == nil || !ok || time.Until(deadline) > 5*time.Second || maxExchanges < 1 || maxExchanges > 8 || query == nil || len(query.Question) != 1 || query.Question[0].Qclass != D.ClassINET || !isIPRequest(query.Question[0]) {
		return nil, ErrDNSRecoveryUnsupported
	}
	if err = ctx.Err(); err != nil {
		return nil, err
	}
	if query.Question[0].Qtype == D.TypeAAAA && !r.ipv6 {
		return nil, resolver.ErrIPv6Disabled
	}
	clients := r.matchPolicy(query)
	if len(clients) == 0 {
		if r.shouldOnlyQueryFallback(query) {
			clients = r.fallback
		} else {
			clients = append(append([]dnsClient{}, r.main...), r.fallback...)
		}
	}
	if len(clients) == 0 || len(clients) > 8 {
		return nil, ErrDNSRecoveryUnsupported
	}
	for _, raw := range clients {
		c, valid := raw.(*client)
		if !valid || !boundedRecoveryClient(c) {
			return nil, ErrDNSRecoveryUnsupported
		}
	}
	query = query.Copy()
	r.cacheWriteMu.Lock()
	prior, expiry, hit := getMsgFromCache(r.cache, query.Question[0])
	priorRevision := r.cacheRevision
	r.cacheWriteMu.Unlock()
	bounded := &boundedRecovery{}
	bounded.remaining.Store(int32(maxExchanges))
	ctx, cancel := context.WithCancel(ctx)
	defer func() { cancel(); bounded.work.Wait() }()
	ctx = context.WithValue(ctx, boundedRecoveryKey{}, bounded)
	recorder, ctx := beginDNSQueryObservation(ctx, "dns_exchange", "configured_recovery", query)
	msg, err := r.ipExchange(ctx, query)
	received := time.Now()
	// Cancellation wins over a simultaneously returned response, and closing all
	// admitted wire connections is awaited before returning to the permit owner.
	if ctx.Err() != nil {
		msg, err = nil, ctx.Err()
	}
	if recorder != nil {
		recorder.Complete(ctx, dnsQueryObservationResult(query, msg, err))
	}
	cancel()
	bounded.work.Wait()
	if err != nil {
		return &BoundedDNSAnswer{ExchangeAttempts: uint32(bounded.queries.Load())}, err
	}
	return &BoundedDNSAnswer{owner: r, query: query, message: msg.Copy(), prior: prior, priorExpiry: expiry, priorHit: hit, priorRevision: priorRevision, received: received, ExchangeAttempts: uint32(bounded.queries.Load())}, nil
}

func boundedRecoveryClient(c *client) bool {
	ip, err := netip.ParseAddr(c.host)
	return err == nil && ip.IsValid() && !ip.IsUnspecified() && ip.Zone() == "" && c.dialer.SupportsBoundedRecovery() && (c.schema == "udp" || c.schema == "tcp")
}

func boundedBatchExchange(ctx context.Context, budget *boundedRecovery, clients []dnsClient, query *D.Msg) (*D.Msg, error) {
	ctx, cancel := context.WithCancel(ctx)
	defer cancel()
	results := make(chan result, len(clients))
	var workers sync.WaitGroup
	for _, raw := range clients {
		c, ok := raw.(*client)
		if !ok || !boundedRecoveryClient(c) {
			return nil, ErrDNSRecoveryUnsupported
		}
		workers.Add(1)
		go func() {
			defer workers.Done()
			msg, err := boundedClientExchange(ctx, budget, c, query.Copy())
			if err == nil && (msg.Rcode == D.RcodeServerFailure || msg.Rcode == D.RcodeRefused) {
				err = errors.New("configured DNS server rejected query")
			}
			results <- result{Msg: msg, Error: err}
		}()
	}
	defer workers.Wait()
	var first error
	for range clients {
		select {
		case <-ctx.Done():
			cancel()
			return nil, ctx.Err()
		case result := <-results:
			if result.Error == nil {
				cancel()
				return result.Msg, nil
			}
			if first == nil {
				first = result.Error
			}
		}
	}
	if first == nil {
		first = ErrDNSRecoveryUnsupported
	}
	return nil, first
}

func boundedClientExchange(ctx context.Context, budget *boundedRecovery, c *client, query *D.Msg) (*D.Msg, error) {
	network := c.schema
	for {
		if err := ctx.Err(); err != nil {
			return nil, err
		}
		if budget.remaining.Add(-1) < 0 {
			return nil, ErrDNSRecoveryBudget
		}
		budget.queries.Add(1)
		recorder, observedContext := beginDNSQueryObservation(ctx, "dns_upstream", network, query)
		msg, err := boundedWireExchange(observedContext, c, network, query)
		if recorder != nil {
			recorder.Complete(observedContext, dnsQueryObservationResult(query, msg, err))
		}
		if err != nil {
			return nil, err
		}
		if network == "udp" && msg.Truncated {
			network = "tcp"
			continue
		}
		return msg, nil
	}
}

func boundedWireExchange(ctx context.Context, c *client, network string, query *D.Msg) (*D.Msg, error) {
	conn, err := c.dialer.DialContext(ctx, network, net.JoinHostPort(c.host, c.port))
	if err != nil {
		return nil, err
	}
	defer conn.Close()
	closed := make(chan struct{})
	stop := context.AfterFunc(ctx, func() { _ = conn.Close(); close(closed) })
	defer func() {
		if !stop() {
			<-closed
		}
	}()
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	deadline, _ := ctx.Deadline()
	_ = conn.SetDeadline(deadline)
	dc := &D.Client{UDPSize: 4096, Timeout: time.Until(deadline)}
	msg, _, err := dc.ExchangeWithConn(query, &D.Conn{Conn: conn, UDPSize: 4096})
	if ctx.Err() != nil {
		return nil, ctx.Err()
	}
	return msg, err
}

// ApplyBoundedRecovery must be called under the mobile owner/config/network CAS
// lock. Its independent cache CAS also rejects a newer ordinary query result.
func (r *Resolver) ApplyBoundedRecovery(answer *BoundedDNSAnswer) error {
	if answer == nil || answer.owner != r || answer.message == nil || answer.query == nil || !answer.used.CompareAndSwap(false, true) {
		return ErrDNSRecoveryAnswer
	}
	if !validBoundedRecoveryQuestionAndRecords(answer.query, answer.message) {
		return ErrDNSRecoveryAnswer
	}
	result := dnsQueryObservationResult(answer.query, answer.message, nil)
	if answer.message.Truncated || answer.message.Rcode != D.RcodeSuccess || result.Outcome != "response" || !result.ResponseTTLKnown || result.ResponseMinTTLSeconds == 0 {
		return ErrDNSRecoveryAnswer
	}
	elapsed := uint64((time.Since(answer.received) + time.Second - 1) / time.Second)
	msg := answer.message.Copy()
	for _, records := range [][]D.RR{msg.Answer, msg.Ns, msg.Extra} {
		for _, rr := range records {
			if rr.Header().Rrtype == D.TypeOPT {
				continue
			}
			if uint64(rr.Header().Ttl) <= elapsed {
				return ErrDNSRecoveryAnswer
			}
			rr.Header().Ttl -= uint32(elapsed)
		}
	}
	r.cacheWriteMu.Lock()
	defer r.cacheWriteMu.Unlock()
	current, expiry, hit := getMsgFromCache(r.cache, answer.query.Question[0])
	if r.cacheRevision == ^uint64(0) || r.cacheRevision != answer.priorRevision || hit != answer.priorHit || !expiry.Equal(answer.priorExpiry) || !reflect.DeepEqual(current, answer.prior) {
		return ErrDNSRecoveryCacheChanged
	}
	putMsgToCache(r.cache, answer.query.Question[0], msg)
	r.cacheRevision++
	return nil
}

// Recovery accepts only an answer to its exact INET address question. The
// observation formatter deliberately reports raw returned RRs, so its TTL
// summary alone is not permission to apply a reply to the ordinary cache.
func validBoundedRecoveryQuestionAndRecords(query, reply *D.Msg) bool {
	if len(query.Question) != 1 || len(reply.Question) != 1 || !reply.Response || query.Opcode != reply.Opcode {
		return false
	}
	q, response := query.Question[0], reply.Question[0]
	if q.Qclass != D.ClassINET || (q.Qtype != D.TypeA && q.Qtype != D.TypeAAAA) || q.Qtype != response.Qtype || q.Qclass != response.Qclass || !strings.EqualFold(q.Name, response.Name) {
		return false
	}
	for _, rr := range reply.Answer {
		if rr == nil || rr.Header().Class != D.ClassINET {
			return false
		}
		switch rr.(type) {
		case *D.A:
			if q.Qtype != D.TypeA || rr.Header().Rrtype != D.TypeA {
				return false
			}
		case *D.AAAA:
			if q.Qtype != D.TypeAAAA || rr.Header().Rrtype != D.TypeAAAA {
				return false
			}
		case *D.CNAME:
			if rr.Header().Rrtype != D.TypeCNAME {
				return false
			}
		}
	}
	return true
}
