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

// This facet requires an actual scoped proxy/socket setup failure before any
// association was returned. Close and idle observations cannot supply it.
type RuntimeEnhancementTargetDatagramSetupFailureWitness interface {
	TargetDatagramSetupFailed() bool
}

// The Native owner attests a fully written, verified client Initial and the
// closed egress with no matching reply or later encryption level observed.
type RuntimeEnhancementTargetQUICInitialTimeoutWitness interface {
	TargetQUICInitialTimeout() (RuntimeEnhancementTargetDatagramExchange, bool)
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
	FirstReplyElapsedMS               uint32
	QUICInitialState                  string
	QUICInitialFallbackUsed           bool
	QUICInitialAttemptCount           uint32
}

const RuntimeEnhancementDatagramAttemptLimit uint32 = 16

// Detached diagnostic facts from a matched exchange, setup failure or Initial timeout.
// Loading or displaying them cannot recreate an association or warm Rank.
type RuntimeEnhancementDatagramAttempt struct {
	AttemptID, CandidateIdentity                        string
	PeerIP                                              string
	PeerPort                                            uint16
	SentBytes, ReceivedBytes                            uint64
	StartedAtUnixMS, ObservedAtUnixMS, ValidUntilUnixMS int64
	AdapterChain                                        []string
	Stage                                               string `json:",omitempty"` // Empty denotes a matched exchange, including older histories.
	FirstReplyElapsedMS                                 uint32 `json:",omitempty"`
	QUICInitialState                                    string `json:",omitempty"`
	QUICInitialFallbackUsed                             bool   `json:",omitempty"`
	QUICInitialAttemptCount                             uint32 `json:",omitempty"`
}

func scopedDatagramSetupFailure(w RuntimeEnhancementTargetOutcomeWitness, facts RuntimeEnhancementTargetOutcome) (valid bool) {
	defer func() {
		if recover() != nil {
			valid = false
		}
	}()
	typed, ok := w.(RuntimeEnhancementTargetDatagramSetupFailureWitness)
	return ok && facts.Kind == "adapter_error" && facts.Query.Target.Identity.Protocol == routing.TargetUDP &&
		facts.Flow == nil && facts.Trial == nil && len(facts.Windows) == 0 && facts.UploadBytes == 0 && facts.DownloadBytes == 0 &&
		facts.ElapsedMS == 0 && len(facts.AdapterChain) == 0 && typed.TargetDatagramSetupFailed() && enhancementLearningWitnessCurrent(w)
}

func scopedDatagramExchange(w RuntimeEnhancementTargetOutcomeWitness, facts RuntimeEnhancementTargetOutcome) (exchange RuntimeEnhancementTargetDatagramExchange, valid bool) {
	defer func() {
		if recover() != nil {
			valid = false
		}
	}()
	target := facts.Query.Target.Identity
	if target.Protocol != routing.TargetUDP ||
		facts.ErrorKind != "" || facts.Flow != nil || facts.Trial != nil || len(facts.Windows) != 0 {
		return exchange, false
	}
	var confirmed bool
	switch facts.Kind {
	case "datagram_bidirectional":
		if typed, ok := w.(RuntimeEnhancementTargetDatagramExchangeWitness); ok {
			exchange, confirmed = typed.TargetDatagramExchange()
		}
		confirmed = confirmed && exchange.ReceivedBytes > 0
	case routing.TargetFailureQUICInitialTimeout:
		if typed, ok := w.(RuntimeEnhancementTargetQUICInitialTimeoutWitness); ok {
			exchange, confirmed = typed.TargetQUICInitialTimeout()
		}
		confirmed = confirmed && exchange.ReceivedBytes == 0 && exchange.FirstReplyElapsedMS == 0 &&
			validQUICInitialTimeout(exchange.QUICInitialState, exchange.QUICInitialAttemptCount) && len(facts.AdapterChain) > 0
	}
	if !confirmed || !validScopedDatagramPeer(target, exchange.PeerIP, exchange.PeerPort) ||
		exchange.AttemptID != facts.AttemptID || exchange.CandidateIdentity != facts.CandidateIdentity ||
		exchange.StartedAtUnixMS != facts.StartedAtUnixMS || exchange.ObservedAtUnixMS != facts.ObservedAtUnixMS ||
		exchange.SentBytes == 0 || exchange.SentBytes != facts.UploadBytes || exchange.ReceivedBytes != facts.DownloadBytes ||
		!validScopedDatagramTiming(exchange.FirstReplyElapsedMS, exchange.QUICInitialState) ||
		!validScopedDatagramFallback(exchange.QUICInitialState, exchange.QUICInitialFallbackUsed, exchange.QUICInitialAttemptCount) ||
		!validScopedDatagramChain(facts.AdapterChain) {
		return exchange, false
	}
	return exchange, enhancementLearningWitnessCurrent(w)
}

func validScopedDatagramPeer(target routing.TargetIdentity, ip string, port uint16) bool {
	peer, err := netip.ParseAddr(ip)
	return err == nil && peer.Zone() == "" && peer.String() == ip &&
		peer.IsGlobalUnicast() && !peer.IsPrivate() && !peer.IsLoopback() && !peer.IsLinkLocalUnicast() &&
		port != 0 && port == target.Port && (target.Kind == routing.TargetDomain || target.Value == ip) &&
		(target.Family != routing.TargetFamilyIPv4 || peer.Is4()) && (target.Family != routing.TargetFamilyIPv6 || peer.Is6())
}

func knownQUICInitial(state string) bool {
	return state == "quic_v1_initial" || state == "quic_v2_initial"
}

func validScopedDatagramFallback(state string, used bool, attempts uint32) bool {
	return attempts <= 3 && (!used || attempts >= 2 && knownQUICInitial(state))
}

func validQUICInitialTimeout(state string, attempts uint32) bool {
	return knownQUICInitial(state) && attempts >= 1 && attempts < 3
}

func validScopedDatagramTiming(elapsed uint32, initialState string) bool {
	switch initialState {
	case "", "quic_v1_initial", "quic_v2_initial", "non_quic":
		return elapsed <= 120000
	default:
		return false
	}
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
	stage := ""
	if exact.ReceivedBytes == 0 {
		stage = routing.TargetFailureQUICInitialTimeout
	}
	return RuntimeEnhancementDatagramAttempt{AttemptID: exact.AttemptID, CandidateIdentity: exact.CandidateIdentity,
		PeerIP: exact.PeerIP, PeerPort: exact.PeerPort, SentBytes: exact.SentBytes, ReceivedBytes: exact.ReceivedBytes,
		StartedAtUnixMS: exact.StartedAtUnixMS, ObservedAtUnixMS: exact.ObservedAtUnixMS, ValidUntilUnixMS: until,
		Stage: stage, AdapterChain: slices.Clone(chain), FirstReplyElapsedMS: exact.FirstReplyElapsedMS, QUICInitialState: exact.QUICInitialState,
		QUICInitialFallbackUsed: exact.QUICInitialFallbackUsed, QUICInitialAttemptCount: exact.QUICInitialAttemptCount}
}

func scopedDatagramAttemptRetained(entry runtimeEnhancementTargetLearningEntry, exact RuntimeEnhancementTargetDatagramExchange, chain []string) (found, matches bool) {
	value, found := lookupScopedDatagramAttempt(entry, exact.AttemptID)
	if !found {
		return false, false
	}
	want := scopedDatagramAttemptFromExchange(exact, value.ValidUntilUnixMS, chain)
	if !slices.Equal(value.AdapterChain, want.AdapterChain) {
		return true, false
	}
	// Compare the scalar facts without aliasing the persisted chain.
	return true, value.Stage == want.Stage && value.CandidateIdentity == want.CandidateIdentity && value.PeerIP == want.PeerIP && value.PeerPort == want.PeerPort &&
		value.SentBytes == want.SentBytes && value.ReceivedBytes == want.ReceivedBytes && value.StartedAtUnixMS == want.StartedAtUnixMS &&
		value.ObservedAtUnixMS == want.ObservedAtUnixMS && value.FirstReplyElapsedMS == want.FirstReplyElapsedMS && value.QUICInitialState == want.QUICInitialState &&
		value.QUICInitialFallbackUsed == want.QUICInitialFallbackUsed && value.QUICInitialAttemptCount == want.QUICInitialAttemptCount
}

func lookupScopedDatagramAttempt(entry runtimeEnhancementTargetLearningEntry, attemptID string) (RuntimeEnhancementDatagramAttempt, bool) {
	for _, value := range entry.datagramAttempts {
		if value.AttemptID == attemptID {
			return value, true
		}
	}
	return RuntimeEnhancementDatagramAttempt{}, false
}

func retainScopedDatagramAttempt(entry runtimeEnhancementTargetLearningEntry, attempt RuntimeEnhancementDatagramAttempt) runtimeEnhancementTargetLearningEntry {
	next := cloneScopedDatagramAttempts(entry.datagramAttempts)
	next = append(next, attempt)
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
		target := entry.Key.Target
		level, outcome := routing.TargetEvidenceBidirectional, routing.TargetEvidenceSuccess
		switch value.Stage {
		case "":
			if !validScopedDatagramPeer(target, value.PeerIP, value.PeerPort) ||
				value.SentBytes == 0 || value.ReceivedBytes == 0 || !validScopedDatagramTiming(value.FirstReplyElapsedMS, value.QUICInitialState) {
				return ErrRuntimeEnhancementTargetLearning
			}
		case routing.TargetFailureQUICInitialTimeout:
			level, outcome = routing.TargetEvidenceDial, routing.TargetEvidenceFailure
			if !validScopedDatagramPeer(target, value.PeerIP, value.PeerPort) || value.SentBytes == 0 || value.ReceivedBytes != 0 ||
				value.FirstReplyElapsedMS != 0 || !validQUICInitialTimeout(value.QUICInitialState, value.QUICInitialAttemptCount) ||
				len(value.AdapterChain) == 0 {
				return ErrRuntimeEnhancementTargetLearning
			}
		case "adapter_error":
			level, outcome = routing.TargetEvidenceDial, routing.TargetEvidenceFailure
			if value.PeerIP != "" || value.PeerPort != 0 || value.SentBytes != 0 || value.ReceivedBytes != 0 ||
				value.FirstReplyElapsedMS != 0 || value.QUICInitialState != "" || len(value.AdapterChain) != 0 || value.QUICInitialAttemptCount != 0 {
				return ErrRuntimeEnhancementTargetLearning
			}
		default:
			return ErrRuntimeEnhancementTargetLearning
		}
		if seen[value.AttemptID] || !runtimeCatalogBoundedText(value.AttemptID, 256) || !runtimeCatalogBoundedText(value.CandidateIdentity, 256) ||
			value.StartedAtUnixMS <= 0 || value.ObservedAtUnixMS < value.StartedAtUnixMS ||
			value.ObservedAtUnixMS > entry.LastUsedUnixMS || value.ValidUntilUnixMS <= value.ObservedAtUnixMS || !validScopedDatagramChain(value.AdapterChain) ||
			!validScopedDatagramFallback(value.QUICInitialState, value.QUICInitialFallbackUsed, value.QUICInitialAttemptCount) {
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
						event.Key.Level == level && event.Outcome == outcome && event.LatencyMS == 0 &&
						(event.FailureCode == routing.TargetFailureQUICInitialTimeout) == (value.Stage == routing.TargetFailureQUICInitialTimeout) &&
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

func scopedDatagramObservationRetained(entry runtimeEnhancementTargetLearningEntry, facts RuntimeEnhancementTargetOutcome) bool {
	level, outcome := routing.TargetEvidenceBidirectional, routing.TargetEvidenceSuccess
	if facts.Kind == "adapter_error" || facts.Kind == routing.TargetFailureQUICInitialTimeout {
		level, outcome = routing.TargetEvidenceDial, routing.TargetEvidenceFailure
	}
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
			if event.AttemptID == facts.AttemptID && event.Key.Level == level && event.Outcome == outcome && event.Key.Path == selected && event.Key.Target == facts.Query.Target.Identity && event.ObservedAtUnixMS == facts.ObservedAtUnixMS && event.StartedAtUnixMS == facts.StartedAtUnixMS {
				return true
			}
		}
	}
	return false
}

// DatagramSamplingEnabled reads the published exact protocol-bearing control.
// Existing packet associations never reacquire sampling after observing a pause.
func (t *RuntimeEnhancementTargetSelectionTicket) DatagramSamplingEnabled() bool {
	if t == nil || t.private == nil {
		return false
	}
	p := t.private
	return p.key.Target.Protocol == routing.TargetUDP && scopedTransferControlEnabled(p.learner.collection.private.store, p.key.Scope.ProfileID, p.key.Target)
}
