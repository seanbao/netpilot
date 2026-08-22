package common

import C "github.com/metacubex/mihomo/constant"

func (d *Domain) InspectionParts() (string, string, []string, []C.Rule) {
	return "domain", d.domain, nil, nil
}
func (d *DomainSuffix) InspectionParts() (string, string, []string, []C.Rule) {
	return "domain_suffix", d.suffix, nil, nil
}
func (i *IPCIDR) InspectionParts() (string, string, []string, []C.Rule) {
	flags := []string{}
	if i.isSourceIP {
		flags = append(flags, "source_ip")
	}
	if i.noResolveIP {
		flags = append(flags, "no_resolve")
	}
	// No-resolve uses the address available at this rule, which may differ from
	// the address populated later. A final flow IP cannot reconstruct that fact.
	if len(flags) > 0 {
		return "opaque", i.ipnet.String(), flags, nil
	}
	return "ip_cidr", i.ipnet.Masked().String(), flags, nil
}
func (n *NetworkType) InspectionParts() (string, string, []string, []C.Rule) {
	return "network", n.network.String(), nil, nil
}
func (p *Port) InspectionParts() (string, string, []string, []C.Rule) {
	if p.ruleType != C.DstPort {
		return "opaque", p.port, nil, nil
	}
	return "port", p.port, nil, nil // ranges are conservatively opaque in the consumer
}
func (m *Match) InspectionParts() (string, string, []string, []C.Rule) { return "match", "", nil, nil }
