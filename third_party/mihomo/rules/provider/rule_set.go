package provider

import (
	"net/netip"

	C "github.com/metacubex/mihomo/constant"
	P "github.com/metacubex/mihomo/constant/provider"
	"github.com/metacubex/mihomo/rules/common"
)

type RuleSet struct {
	common.Base
	providers        map[string]P.RuleProvider
	ruleProviderName string
	adapter          string
	isSrc            bool
	noResolveIP      bool
}

func (rs *RuleSet) RuleType() C.RuleType {
	return C.RuleSet
}

func (rs *RuleSet) Match(metadata *C.Metadata, helper C.RuleMatchHelper) (bool, string) {
	if rs.providers != nil {
		helper.RuleProvider = func(name string) C.RuleProviderMatcher { return rs.providers[name] }
	}
	var provider C.RuleProviderMatcher
	if helper.RuleProvider != nil {
		provider = helper.RuleProvider(rs.ruleProviderName)
	} else {
		provider = tunnel.RuleProviders()[rs.ruleProviderName]
	}
	if provider == nil {
		return false, ""
	}
	if rs.isSrc {
		metadata.SwapSrcDst()
		defer metadata.SwapSrcDst()
		helper.ResolveIP = nil
	} else if rs.noResolveIP {
		helper.ResolveIP = nil
	}
	return provider.Match(metadata, helper), rs.adapter
}

// MatchDomain implements C.DomainMatcher
func (rs *RuleSet) MatchDomain(domain string) bool {
	ok, _ := rs.Match(&C.Metadata{Host: domain}, C.RuleMatchHelper{})
	return ok
}

// MatchIp implements C.IpMatcher
func (rs *RuleSet) MatchIp(ip netip.Addr) bool {
	ok, _ := rs.Match(&C.Metadata{DstIP: ip}, C.RuleMatchHelper{})
	return ok
}

func (rs *RuleSet) Adapter() string {
	return rs.adapter
}

func (rs *RuleSet) Payload() string {
	return rs.ruleProviderName
}

func (rs *RuleSet) ProviderNames() []string {
	return []string{rs.ruleProviderName}
}

func NewRuleSet(ruleProviderName string, adapter string, isSrc bool, noResolveIP bool, providers ...map[string]P.RuleProvider) (*RuleSet, error) {
	rs := &RuleSet{
		Base:             common.Base{},
		ruleProviderName: ruleProviderName,
		adapter:          adapter,
		isSrc:            isSrc,
		noResolveIP:      noResolveIP,
	}
	if len(providers) != 0 {
		rs.providers = providers[0]
	}
	return rs, nil
}

var _ C.Rule = (*RuleSet)(nil)
