package common

import (
	"reflect"

	C "github.com/metacubex/mihomo/constant"
)

// InspectRouteNativeLeaf reads private fields of exact built-in leaf objects.
// No Rule interface method, matcher, resolver or geodata/provider loader is
// invoked. An embedding/custom rule does not inherit this concrete allowlist.
func InspectRouteNativeLeaf(rule C.Rule) (C.RouteNativeRuleInspection, bool) {
	if rule == nil {
		return C.RouteNativeRuleInspection{}, false
	}
	v := reflect.ValueOf(rule)
	if v.Kind() != reflect.Pointer || v.IsNil() {
		return C.RouteNativeRuleInspection{}, false
	}
	var kind C.RuleType
	var value, adapter string
	var sourceIP, noResolve bool
	switch r := rule.(type) {
	case *Domain:
		kind, value, adapter = C.Domain, r.domain, r.adapter
	case *DomainSuffix:
		kind, value, adapter = C.DomainSuffix, r.suffix, r.adapter
	case *DomainKeyword:
		kind, value, adapter = C.DomainKeyword, r.keyword, r.adapter
	case *DomainRegex:
		if r.regex == nil {
			return C.RouteNativeRuleInspection{}, false
		}
		kind, value, adapter = C.DomainRegex, r.regex.String(), r.adapter
	case *DomainWildcard:
		kind, value, adapter = C.DomainWildcard, r.pattern, r.adapter
	case *GEOIP:
		sourceIP, noResolve = r.isSourceIP, r.noResolveIP
		kind, value, adapter = C.GEOIP, r.country, r.adapter
		if r.isSourceIP {
			kind = C.SrcGEOIP
		}
	case *GEOSITE:
		kind, value, adapter = C.GEOSITE, r.country, r.adapter
	case *ASN:
		sourceIP, noResolve = r.isSourceIP, r.noResolveIP
		kind, value, adapter = C.IPASN, r.asn, r.adapter
		if r.isSourceIP {
			kind = C.SrcIPASN
		}
	case *IPCIDR:
		sourceIP, noResolve = r.isSourceIP, r.noResolveIP
		if !r.ipnet.IsValid() {
			return C.RouteNativeRuleInspection{}, false
		}
		kind, value, adapter = C.IPCIDR, r.ipnet.String(), r.adapter
		if r.isSourceIP {
			kind = C.SrcIPCIDR
		}
	case *IPSuffix:
		sourceIP, noResolve = r.isSourceIP, r.noResolveIP
		kind, value, adapter = C.IPSuffix, r.payload, r.adapter
		if r.isSourceIP {
			kind = C.SrcIPSuffix
		}
	case *Port:
		switch r.ruleType {
		case C.SrcPort, C.DstPort, C.InPort:
		default:
			return C.RouteNativeRuleInspection{}, false
		}
		kind, value, adapter = r.ruleType, r.port, r.adapter
	case *Process:
		switch r.ruleType {
		case C.ProcessName, C.ProcessPath, C.ProcessNameRegex, C.ProcessPathRegex, C.ProcessNameWildcard, C.ProcessPathWildcard:
		default:
			return C.RouteNativeRuleInspection{}, false
		}
		kind, value, adapter = r.ruleType, r.pattern, r.adapter
	case *Uid:
		kind, value, adapter = C.Uid, r.oUid, r.adapter
	case *DSCP:
		kind, value, adapter = C.DSCP, r.payload, r.adapter
	case *NetworkType:
		if r.network != C.TCP && r.network != C.UDP {
			return C.RouteNativeRuleInspection{}, false
		}
		kind, value, adapter = C.Network, r.network.String(), r.adapter
	case *InName:
		kind, value, adapter = C.InName, r.payload, r.adapter
	case *InType:
		kind, value, adapter = C.InType, r.payload, r.adapter
	case *InUser:
		kind, value, adapter = C.InUser, r.payload, r.adapter
	case *RematchName:
		kind, value, adapter = C.RematchName, r.payload, r.adapter
	case *Match:
		kind, adapter = C.MATCH, r.adapter
	default:
		return C.RouteNativeRuleInspection{}, false
	}
	return C.RouteNativeRuleInspection{Kind: kind, Value: value, Adapter: adapter, SourceIP: sourceIP, NoResolveIP: noResolve}, true
}
