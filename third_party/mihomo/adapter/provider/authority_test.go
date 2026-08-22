package provider

import (
	"sync"
	"testing"

	"github.com/metacubex/mihomo/common/ruleauthority"
	C "github.com/metacubex/mihomo/constant"
)

func TestPrivateProxyMembershipMutationPreservesAuthorityAndConcurrentVersions(t *testing.T) {
	first, second := newBlockingHealthCheckProxy(), newBlockingHealthCheckProxy()
	hc := NewHealthCheck(nil, "", 0, 0, true, nil)
	defer hc.close()
	p := &baseProvider{name: "same-provider", healthCheck: hc}
	before := ruleauthority.Read()
	p.setProxies([]C.Proxy{first})
	p.setProxies([]C.Proxy{second})
	after := ruleauthority.Read()
	if !ruleauthority.Current(before) || before.Source() != after.Source() || p.Version() != 2 || p.Proxies()[0] != second {
		t.Fatal("private provider changed process source or failed its actual membership/version replacement")
	}
	var wg sync.WaitGroup
	wg.Add(1)
	go func() {
		defer wg.Done()
		for i := 0; i < 300; i++ {
			p.setProxies([]C.Proxy{first, second})
			p.setProxies([]C.Proxy{second})
		}
	}()
	for i := 0; i < 300; i++ {
		token := ruleauthority.Read()
		members := p.Proxies()
		version := p.Version()
		if !ruleauthority.Current(token) || token.Source() != before.Source() || version < 2 ||
			len(members) == 1 && members[0] != second || len(members) == 2 && (members[0] != first || members[1] != second) ||
			len(members) != 1 && len(members) != 2 {
			t.Error("private concurrent getter lost native membership/version or changed process authority")
			break
		}
		// Proxies and Version are independent reads. Private content changes do
		// not move the process epoch; take the actual provider lock to test one
		// coherent local membership/version state rather than invent a join.
		p.mutex.RLock()
		count, coherentVersion := len(p.proxies), p.version
		p.mutex.RUnlock()
		if coherentVersion%2 == 0 && count != 1 || coherentVersion%2 == 1 && count != 2 {
			t.Error("actual locked private membership/version state became inconsistent")
			break
		}
	}
	wg.Wait()
	if p.Version() != 602 || p.Count() != 1 || p.Proxies()[0] != second || !ruleauthority.Current(before) || ruleauthority.Read().Source() != before.Source() {
		t.Fatal("600 actual concurrent private membership changes lost versions/content or invalidated authority")
	}
	p.setProxies([]C.Proxy{first})
	if p.Version() != 603 || p.Proxies()[0] != first || !ruleauthority.Current(before) || before.Source() != ruleauthority.Read().Source() {
		t.Fatal("actual private membership ABA changed process source or lost original member identity")
	}
}
