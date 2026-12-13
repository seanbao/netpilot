package mihomo

import (
	"github.com/metacubex/mihomo/tunnel"
	"github.com/seanbao/netpilot/internal/routing"
)

// routeResolutionTarget only interprets provenance supplied by the resolver
// owner for this connection. It never reuses an IP-to-domain guess from the
// learning cache. Untrusted ordinary mappings can fall back to a real IP;
// synthetic addresses cannot become executable IP targets.
func routeResolutionTarget(resolution tunnel.RouteResolution, nowUnixMS int64) (routing.TargetDescriptor, error) {
	host, address := resolution.Host, resolution.DestinationIP
	source := routing.TargetSource(resolution.HostSource)
	confidence := routing.TargetConfidence(resolution.HostConfidence)
	if resolution.DestinationIsFakeIP {
		address = resolution.OriginalDestinationIP
	}
	switch resolution.HostConfidence {
	case "expired", "conflicted", "missing", "unverified":
		if resolution.DestinationIsFakeIP {
			return routing.TargetDescriptor{}, routing.ErrInvalidTarget
		}
		host, source, confidence = "", routing.TargetSourceIP, ""
	}
	if host == "" {
		source = routing.TargetSourceIP
	}
	return routing.NormalizeTarget(routing.TargetInput{
		Hostname: host, DestinationIP: address, Port: resolution.DestinationPort,
		Protocol: routing.TargetProtocol(resolution.Network), Family: routing.TargetFamilyAny,
		Source: source, Confidence: confidence, NowUnixMS: nowUnixMS,
		DNSValidUntilUnixMS: resolution.DNSValidUntilUnixMS, DestinationIsFakeIP: resolution.DestinationIsFakeIP,
	})
}

// Native rules can still match the routed name when an expired or conflicting
// mapping leaves only a literal IP for learning. The name may block a broader
// grant under an explicit override. It cannot authorize that override or
// supply an identity to Rank, the learner or an outbound.
func unverifiedScopedDomain(r tunnel.RouteResolution, resolved routing.TargetDescriptor, now int64) routing.TargetIdentity {
	if r.Host == "" || resolved.Identity.Kind == routing.TargetDomain {
		return routing.TargetIdentity{}
	}
	name, err := routing.NormalizeTarget(routing.TargetInput{
		Hostname: r.Host, Port: r.DestinationPort, Protocol: routing.TargetProtocol(r.Network),
		Source: routing.TargetSourceExplicit, Confidence: routing.TargetConfidenceObserved, NowUnixMS: now,
	})
	if err != nil || name.Identity.Kind != routing.TargetDomain {
		return routing.TargetIdentity{}
	}
	return name.Identity
}
