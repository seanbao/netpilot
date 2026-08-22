package tunnel

import (
	"context"
	"net/netip"

	"github.com/metacubex/mihomo/component/resolver"
	C "github.com/metacubex/mihomo/constant"
)

func dnsObservationTarget(metadata *C.Metadata) resolver.DNSObservationTarget {
	target := resolver.DNSObservationTarget{Host: metadata.Host, HostSource: metadata.RouteTargetHostSource, HostConfidence: metadata.RouteTargetHostConfidence, DNSValidUntilUnixMS: metadata.RouteTargetDNSValidUntilUnixMS, OriginalIP: metadata.RouteTargetOriginalIP, DestinationIsFakeIP: metadata.RouteTargetDestinationIsFakeIP, DestinationPort: metadata.DstPort, Transport: metadata.NetWork.String()}
	if metadata.DstIP.IsValid() {
		target.DestinationIP = metadata.DstIP.String()
	}
	return target
}

func preHandleMetadata(metadata *C.Metadata) error {
	err, _ := preHandleMetadataObserved(metadata)
	return err
}

func preHandleMetadataObserved(metadata *C.Metadata) (err error, ctx context.Context) {
	captureRouteTargetOriginalAddress(metadata)
	r, ctx := resolver.BeginDNSObservation(context.Background(), resolver.DNSObservation{DNSObservationTarget: dnsObservationTarget(metadata), Phase: "pre_match_mapping"})
	err = prepareMetadata(metadata)
	target := dnsObservationTarget(metadata)
	result := resolver.DNSObservationResult{Err: err, Target: &target, ResponseCode: -1, Outcome: "prepared"}
	if err != nil {
		result.FailureKind = "fake_ip_mapping_missing"
	} else if !trustedRouteTargetHostConfidence(target.HostConfidence) {
		result.Outcome = "identity_unverified"
	}
	r.Complete(ctx, result)
	return err, ctx
}

func resolvePreMatchIP(ctx context.Context, metadata *C.Metadata) (ip netip.Addr, err error) {
	r, ctx := resolver.BeginDNSObservation(ctx, resolver.DNSObservation{DNSObservationTarget: dnsObservationTarget(metadata), Phase: "pre_match_resolve"})
	ip, err = resolver.ResolveIP(ctx, metadata.Host)
	target := dnsObservationTarget(metadata)
	result := resolver.DNSObservationResult{Err: err, Target: &target, ResponseCode: -1, Outcome: "resolved"}
	if ip.IsValid() {
		target.DestinationIP = ip.String()
		result.Addresses = []string{ip.String()}
	}
	r.Complete(ctx, result)
	return
}

func observePreMatchSniff(ctx context.Context, metadata *C.Metadata, sniff func() bool) bool {
	r, ctx := resolver.BeginDNSObservation(ctx, resolver.DNSObservation{DNSObservationTarget: dnsObservationTarget(metadata), Phase: "pre_match_sniff"})
	previousHost := metadata.Host
	recovered := sniff()
	if recovered {
		updateRouteTargetSniffedHostEvidence(metadata, previousHost)
	}
	target := dnsObservationTarget(metadata)
	result := resolver.DNSObservationResult{Target: &target, ResponseCode: -1, Outcome: "unresolved", FailureKind: "sniff_no_host"}
	if recovered {
		result.Outcome, result.FailureKind = "host_recovered", ""
	}
	r.Complete(ctx, result)
	return recovered
}
