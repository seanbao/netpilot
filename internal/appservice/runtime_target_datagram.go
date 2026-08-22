package appservice

import (
	"net/netip"

	"github.com/seanbao/netpilot/internal/routing"
)

// Native emits this terminal receipt once per association, after a successful
// send and a matching real peer response. The issued-plan and owner fences are
// still checked by the common reporter. UDP/443 is not evidence of QUIC, TLS,
// HTTP, a successful request, or a completed download.
func runtimeTargetMatchedDatagram(event RuntimeTargetEvent) bool {
	peer, err := netip.ParseAddr(event.DestinationIP)
	return err == nil && peer.Zone() == "" && !peer.IsUnspecified() && !peer.IsMulticast() &&
		event.Transport == "udp" && event.DestinationPort > 0 && event.Stage == "settled" &&
		event.Disposition == "bidirectional_datagram" && event.DialOutcome == "returned_packet_connection" &&
		event.ContextState == "" && event.CancellationReason == "" && event.FailureKind == "" && event.CloseFailureKind == "" &&
		!event.ConnectionCloseRequested && !event.IdentityOmitted && event.ActualAdapter != "" &&
		len(event.AdapterChain) > 0 && event.AdapterChain[0] == event.ActualAdapter
}

func runtimeTargetAvailabilityLevel(target routing.TargetIdentity) routing.TargetEvidenceLevel {
	if target.Protocol == routing.TargetUDP {
		return routing.TargetEvidenceBidirectional
	}
	return routing.TargetEvidenceDial
}
