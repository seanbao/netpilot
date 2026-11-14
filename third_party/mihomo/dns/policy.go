package dns

import (
	"github.com/metacubex/mihomo/component/trie"
	C "github.com/metacubex/mihomo/constant"
)

type dnsPolicy interface {
	Match(domain string) []dnsClient
	forEachClientList(func([]dnsClient))
}

type domainTriePolicy struct {
	*trie.DomainTrie[[]dnsClient]
}

func (p domainTriePolicy) Match(domain string) []dnsClient {
	record := p.DomainTrie.Search(domain)
	if record != nil {
		return record.Data()
	}
	return nil
}

type domainMatcherPolicy struct {
	matcher    C.DomainMatcher
	dnsClients []dnsClient
}

func (p domainTriePolicy) forEachClientList(visit func([]dnsClient)) {
	if p.IsEmpty() {
		return
	}
	p.Foreach(func(_ string, clients []dnsClient) bool {
		visit(clients)
		return true
	})
}

func (p domainMatcherPolicy) forEachClientList(visit func([]dnsClient)) {
	visit(p.dnsClients)
}

func (p domainMatcherPolicy) Match(domain string) []dnsClient {
	if p.matcher.MatchDomain(domain) {
		return p.dnsClients
	}
	return nil
}
