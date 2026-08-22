package dns

import (
	"net/netip"
	"time"

	D "github.com/miekg/dns"
)

// VerificationAddresses exposes only a validated answer to the exact configured
// lookup. It never applies recovery or writes an ordinary DNS cache. The expiry
// is the actual received-time plus minimum reachable CNAME/address TTL.
func (answer *BoundedDNSAnswer) VerificationAddresses() ([]netip.Addr, time.Time, error) {
	if answer == nil || answer.query == nil || answer.message == nil ||
		!validBoundedRecoveryQuestionAndRecords(answer.query, answer.message) ||
		answer.message.Truncated || answer.message.Rcode != D.RcodeSuccess {
		return nil, time.Time{}, ErrDNSRecoveryAnswer
	}
	result := dnsQueryObservationResult(answer.query, answer.message, nil)
	if result.Outcome != "response" || !result.ResponseTTLKnown || result.ResponseMinTTLSeconds == 0 {
		return nil, time.Time{}, ErrDNSRecoveryAnswer
	}
	expiry := answer.received.Add(time.Duration(result.ResponseMinTTLSeconds) * time.Second)
	if !time.Now().Before(expiry) {
		return nil, time.Time{}, ErrDNSRecoveryAnswer
	}
	ips := make([]netip.Addr, 0, len(result.Addresses))
	for _, value := range result.Addresses {
		ip, err := netip.ParseAddr(value)
		if err != nil || !ip.IsValid() || ip.IsUnspecified() || ip.Zone() != "" {
			return nil, time.Time{}, ErrDNSRecoveryAnswer
		}
		ips = append(ips, ip)
	}
	if len(ips) == 0 {
		return nil, time.Time{}, ErrDNSRecoveryAnswer
	}
	return ips, expiry, nil
}
