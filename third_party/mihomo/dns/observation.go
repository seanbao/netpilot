package dns

import (
	"context"
	"net/netip"

	"github.com/metacubex/mihomo/component/resolver"
	D "github.com/miekg/dns"
)

func beginDNSQueryObservation(ctx context.Context, phase, kind string, msg *D.Msg) (*resolver.DNSObservationRecorder, context.Context) {
	if resolver.BootstrapFromContext(ctx) != nil {
		return nil, ctx
	}
	o := resolver.DNSObservation{Phase: phase, ResolverKind: kind}
	if msg != nil && len(msg.Question) > 0 {
		q := msg.Question[0]
		o.Host, o.HostSource, o.HostConfidence = q.Name, "dns_question", "observed"
		o.QueryType, o.QueryClass = q.Qtype, q.Qclass
	}
	return resolver.BeginDNSObservation(ctx, o)
}

// observeClientExchange wraps exactly one existing resolver client API call.
// DoH reuse, system aggregation, UDP-to-TCP fallback and local RCODE policy
// remain native behavior: this event does not claim a wire packet was sent.
func observeClientExchange(ctx context.Context, client dnsClient, query *D.Msg) (msg *D.Msg, err error) {
	r, ctx := beginDNSQueryObservation(ctx, "dns_upstream", observationClientKind(client), query)
	if r != nil {
		defer func() { r.Complete(ctx, dnsQueryObservationResult(query, msg, err)) }()
	}
	return client.ExchangeContext(ctx, query)
}

func observationClientKind(c dnsClient) string {
	switch c := c.(type) {
	case *client:
		if c.schema == "udp" {
			return "udp"
		}
		return "tcp"
	case *dnsOverTLS:
		return "tls"
	case *dnsOverHTTPS:
		return "https"
	case *dnsOverQUIC:
		return "quic"
	case *systemClient:
		return "system"
	case *dhcpClient:
		return "dhcp"
	case rcodeClient:
		return "local_rcode"
	case *clientWithEdns0Subnet:
		return observationClientKind(c.dnsClient)
	case *clientWithDisableTypes:
		return "query_type_policy"
	default:
		return "unknown"
	}
}

func dnsQueryObservationResult(query, msg *D.Msg, err error) resolver.DNSObservationResult {
	result := resolver.DNSObservationResult{Err: err, ResponseCode: -1}
	if msg == nil {
		result.Outcome = "unknown"
		return result
	}
	result.ResponseCode, result.AnswerCount = msg.Rcode, len(msg.Answer)
	result.Outcome = "response"
	if msg.Rcode != D.RcodeSuccess {
		result.Outcome = "failed"
		switch msg.Rcode {
		case D.RcodeNameError:
			result.FailureKind = "rcode_name_error"
		case D.RcodeServerFailure:
			result.FailureKind = "rcode_server_failure"
		case D.RcodeRefused:
			result.FailureKind = "rcode_refused"
		case D.RcodeFormatError:
			result.FailureKind = "rcode_format_error"
		case D.RcodeNotImplemented:
			result.FailureKind = "rcode_not_implemented"
		default:
			result.FailureKind = "rcode_other"
		}
	}
	if query == nil || len(query.Question) == 0 {
		return result
	}
	q := query.Question[0]
	allAddressTTLsVerified := true
	for _, rr := range msg.Answer {
		var ip netip.Addr
		switch rr := rr.(type) {
		case *D.A:
			ip, _ = netip.AddrFromSlice(rr.A)
		case *D.AAAA:
			ip, _ = netip.AddrFromSlice(rr.AAAA)
		default:
			continue
		}
		if !ip.IsValid() {
			continue
		}
		if len(result.Addresses) < 16 {
			result.Addresses = append(result.Addresses, ip.Unmap().String())
		} else {
			result.AddressesOmitted = true
		}
		if ttl, verified := mappingAnswerTTL(q.Name, rr.Header().Name, rr.Header().Ttl, msg.Answer); verified {
			if !result.ResponseTTLKnown || ttl < result.ResponseMinTTLSeconds {
				result.ResponseMinTTLSeconds = ttl
			}
			result.ResponseTTLKnown = true
		} else {
			allAddressTTLsVerified = false
		}
	}
	// The address list reflects the native returned message. Never attach a
	// verified minimum TTL to unrelated addresses or a truncated observation.
	if !allAddressTTLsVerified || result.AddressesOmitted {
		result.ResponseTTLKnown, result.ResponseMinTTLSeconds = false, 0
	}
	if msg.Rcode == D.RcodeSuccess && (q.Qtype == D.TypeA || q.Qtype == D.TypeAAAA) && len(result.Addresses) == 0 {
		// NOERROR/NODATA is a returned DNS response, not an adapter failure.
		result.Outcome, result.FailureKind = "no_address", "no_address"
	}
	return result
}
