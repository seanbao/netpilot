package appservice

import (
	"net/netip"
	"slices"

	"github.com/seanbao/netpilot/internal/routing"
)

// This optional trusted port reads private Native association custody. Kind,
// counters, a JSON DTO or an allocated PacketConn cannot attest a matched
// datagram exchange. A successful full WriteTo and an actual pre-DNAT reply
// from the same peer must already have been correlated by that Native owner.
type RuntimeEnhancementTargetDatagramExchangeWitness interface {
	TargetDatagramExchange() (RuntimeEnhancementTargetDatagramExchange, bool)
}

// Core invokes this only for the exact current privately authenticated event
// retained by the durable committed view. An ignored row/nilerror is not ACK.
type RuntimeEnhancementTargetDatagramSettlementWitness interface {
	SettleTargetDatagramExchange(RuntimeEnhancementTargetDatagramExchange)
}

func settleScopedDatagramExchange(w RuntimeEnhancementTargetOutcomeWitness, exact RuntimeEnhancementTargetDatagramExchange) {
	defer func() { _ = recover() }()
	if sink, ok := w.(RuntimeEnhancementTargetDatagramSettlementWitness); ok {
		sink.SettleTargetDatagramExchange(exact)
	}
}

type RuntimeEnhancementTargetDatagramExchange struct {
	AttemptID, CandidateIdentity      string
	StartedAtUnixMS, ObservedAtUnixMS int64
	SentBytes, ReceivedBytes          uint64
	PeerIP                            string
	PeerPort                          uint16
}

const RuntimeEnhancementDatagramAttemptLimit uint32 = 16

// Detached diagnostic facts from an accepted private matched exchange. These
// values contain no lease, native custody, source-current bit or permission.
// Loading or displaying them cannot recreate an association or warm Rank.
type RuntimeEnhancementDatagramAttempt struct {
	AttemptID, CandidateIdentity                        string
	PeerIP                                              string
	PeerPort                                            uint16
	SentBytes, ReceivedBytes                            uint64
	StartedAtUnixMS, ObservedAtUnixMS, ValidUntilUnixMS int64
	AdapterChain                                        []string
}

func scopedDatagramExchange(w RuntimeEnhancementTargetOutcomeWitness, facts RuntimeEnhancementTargetOutcome) (exchange RuntimeEnhancementTargetDatagramExchange, valid bool) {
	defer func() {
		if recover() != nil {
			valid = false
		}
	}()
	typed, ok := w.(RuntimeEnhancementTargetDatagramExchangeWitness)
	if !ok || facts.Query.Target.Identity.Protocol != routing.TargetUDP || facts.Kind != "datagram_bidirectional" ||
		facts.ErrorKind != "" || facts.Flow != nil || facts.Trial != nil || len(facts.Windows) != 0 {
		return exchange, false
	}
	exchange, matched := typed.TargetDatagramExchange()
	peer, err := netip.ParseAddr(exchange.PeerIP)
	if !matched || err != nil || peer.Zone() != "" || peer.String() != exchange.PeerIP ||
		!peer.IsGlobalUnicast() || peer.IsPrivate() || peer.IsLoopback() || peer.IsLinkLocalUnicast() ||
		exchange.PeerPort != facts.Query.Target.Identity.Port || exchange.PeerPort == 0 ||
		exchange.AttemptID != facts.AttemptID || exchange.CandidateIdentity != facts.CandidateIdentity ||
		exchange.StartedAtUnixMS != facts.StartedAtUnixMS || exchange.ObservedAtUnixMS != facts.ObservedAtUnixMS ||
		exchange.SentBytes == 0 || exchange.ReceivedBytes == 0 || exchange.SentBytes != facts.UploadBytes || exchange.ReceivedBytes != facts.DownloadBytes {
		return exchange, false
	}
	target := facts.Query.Target.Identity
	if target.Kind != routing.TargetDomain && target.Value != peer.String() || target.Family == routing.TargetFamilyIPv4 && !peer.Is4() || target.Family == routing.TargetFamilyIPv6 && !peer.Is6() {
		return exchange, false
	}
	if !validScopedDatagramChain(facts.AdapterChain) {
		return exchange, false
	}
	return exchange, enhancementLearningWitnessCurrent(w)
}

func scopedDatagramExchangeCurrent(w RuntimeEnhancementTargetOutcomeWitness, facts RuntimeEnhancementTargetOutcome) bool {
	_, valid := scopedDatagramExchange(w, facts)
	return valid
}

func scopedDatagramExactCurrent(w RuntimeEnhancementTargetOutcomeWitness, exact RuntimeEnhancementTargetDatagramExchange, chain []string) bool {
	facts := w.Facts()
	current, valid := scopedDatagramExchange(w, facts)
	return valid && current == exact && slices.Equal(facts.AdapterChain, chain)
}

func validScopedDatagramChain(chain []string) bool {
	if len(chain) > 8 {
		return false
	}
	for _, name := range chain {
		if !runtimeCatalogBoundedText(name, 256) {
			return false
		}
	}
	return true
}

func cloneScopedDatagramAttempts(values []RuntimeEnhancementDatagramAttempt) []RuntimeEnhancementDatagramAttempt {
	if len(values) == 0 {
		return nil // Preserve the omitted raw shape for older inert histories.
	}
	result := slices.Clone(values)
	for i := range result {
		result[i].AdapterChain = slices.Clone(result[i].AdapterChain)
	}
	return result
}

func scopedDatagramAttemptsAt(values []RuntimeEnhancementDatagramAttempt, now int64) []RuntimeEnhancementDatagramAttempt {
	kept := cloneScopedDatagramAttempts(values)
	result := kept[:0]
	for _, value := range kept {
		if value.ObservedAtUnixMS <= now && value.ValidUntilUnixMS > now {
			result = append(result, value)
		}
	}
	if len(result) == 0 {
		return nil
	}
	return result
}

func scopedDatagramDiagnosticUntil(values []RuntimeEnhancementDatagramAttempt) int64 {
	until := int64(0)
	for _, value := range values {
		until = max(until, value.ValidUntilUnixMS)
	}
	return until
}

func scopedDatagramAttemptFromExchange(exact RuntimeEnhancementTargetDatagramExchange, until int64, chain []string) RuntimeEnhancementDatagramAttempt {
	return RuntimeEnhancementDatagramAttempt{AttemptID: exact.AttemptID, CandidateIdentity: exact.CandidateIdentity,
		PeerIP: exact.PeerIP, PeerPort: exact.PeerPort, SentBytes: exact.SentBytes, ReceivedBytes: exact.ReceivedBytes,
		StartedAtUnixMS: exact.StartedAtUnixMS, ObservedAtUnixMS: exact.ObservedAtUnixMS, ValidUntilUnixMS: until,
		AdapterChain: slices.Clone(chain)}
}

func scopedDatagramAttemptRetained(entry runtimeEnhancementTargetLearningEntry, exact RuntimeEnhancementTargetDatagramExchange, chain []string) (found, matches bool) {
	for _, value := range entry.datagramAttempts {
		if value.AttemptID == exact.AttemptID {
			want := scopedDatagramAttemptFromExchange(exact, value.ValidUntilUnixMS, chain)
			return true, value.CandidateIdentity == want.CandidateIdentity && value.PeerIP == want.PeerIP && value.PeerPort == want.PeerPort &&
				value.SentBytes == want.SentBytes && value.ReceivedBytes == want.ReceivedBytes && value.StartedAtUnixMS == want.StartedAtUnixMS &&
				value.ObservedAtUnixMS == want.ObservedAtUnixMS && slices.Equal(value.AdapterChain, want.AdapterChain)
		}
	}
	return false, false
}

func retainScopedDatagramAttempt(entry runtimeEnhancementTargetLearningEntry, exact RuntimeEnhancementTargetDatagramExchange, until int64, chain []string) runtimeEnhancementTargetLearningEntry {
	next := cloneScopedDatagramAttempts(entry.datagramAttempts)
	next = append(next, scopedDatagramAttemptFromExchange(exact, until, chain))
	if len(next) > int(RuntimeEnhancementDatagramAttemptLimit) {
		next = next[len(next)-int(RuntimeEnhancementDatagramAttemptLimit):]
		entry.datagramAttemptsTruncated = true
	}
	entry.datagramAttempts = next
	return entry
}

func validateScopedDatagramAttempts(entry runtimeEnhancementTargetCacheStoredEntry) error {
	if len(entry.DatagramAttempts) > int(RuntimeEnhancementDatagramAttemptLimit) || len(entry.DatagramAttempts) != 0 && entry.Key.Target.Protocol != routing.TargetUDP {
		return ErrRuntimeEnhancementTargetLearning
	}
	seen := map[string]bool{}
	for _, value := range entry.DatagramAttempts {
		peer, err := netip.ParseAddr(value.PeerIP)
		target := entry.Key.Target
		if seen[value.AttemptID] || !runtimeCatalogBoundedText(value.AttemptID, 256) || !runtimeCatalogBoundedText(value.CandidateIdentity, 256) ||
			err != nil || peer.Zone() != "" || peer.String() != value.PeerIP || !peer.IsGlobalUnicast() || peer.IsPrivate() || peer.IsLoopback() || peer.IsLinkLocalUnicast() ||
			value.PeerPort == 0 || value.PeerPort != target.Port || target.Kind != routing.TargetDomain && target.Value != peer.String() ||
			target.Family == routing.TargetFamilyIPv4 && !peer.Is4() || target.Family == routing.TargetFamilyIPv6 && !peer.Is6() ||
			value.SentBytes == 0 || value.ReceivedBytes == 0 || value.StartedAtUnixMS <= 0 || value.ObservedAtUnixMS < value.StartedAtUnixMS ||
			value.ObservedAtUnixMS > entry.LastUsedUnixMS || value.ValidUntilUnixMS <= value.ObservedAtUnixMS || !validScopedDatagramChain(value.AdapterChain) {
			return ErrRuntimeEnhancementTargetLearning
		}
		seen[value.AttemptID] = true
		index := -1
		for i, candidate := range entry.Candidates {
			if candidate.Identity == value.CandidateIdentity {
				index = i
				break
			}
		}
		joined := false
		if index >= 0 && index < len(entry.Snapshot.Paths) {
			for _, record := range entry.Snapshot.Records {
				for _, event := range record.Events {
					if event.AttemptID == value.AttemptID && event.Key.Target == target && event.Key.Path == entry.Snapshot.Paths[index] &&
						event.Key.Level == routing.TargetEvidenceBidirectional && event.Outcome == routing.TargetEvidenceSuccess && event.LatencyMS == 0 &&
						event.StartedAtUnixMS == value.StartedAtUnixMS && event.ObservedAtUnixMS == value.ObservedAtUnixMS && event.ValidUntilUnixMS == value.ValidUntilUnixMS {
						joined = true
					}
				}
			}
		}
		if !joined {
			return ErrRuntimeEnhancementTargetLearning
		}
	}
	return nil
}

func scopedDatagramExchangeRetained(entry runtimeEnhancementTargetLearningEntry, facts RuntimeEnhancementTargetOutcome) bool {
	var selected routing.BoundPathRef
	for i, candidate := range entry.candidates {
		if candidate.Identity == facts.CandidateIdentity && i < len(entry.paths) {
			selected = entry.paths[i]
			break
		}
	}
	if selected == (routing.BoundPathRef{}) {
		return false
	}
	for _, record := range entry.snapshot.Records {
		for _, event := range record.Events {
			if event.AttemptID == facts.AttemptID && event.Key.Level == routing.TargetEvidenceBidirectional && event.Outcome == routing.TargetEvidenceSuccess && event.Key.Path == selected && event.Key.Target == facts.Query.Target.Identity && event.ObservedAtUnixMS == facts.ObservedAtUnixMS && event.StartedAtUnixMS == facts.StartedAtUnixMS {
				return true
			}
		}
	}
	return false
}
