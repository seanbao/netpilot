package tunnel

import (
	"context"
	"crypto/rand"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net"
	"net/netip"
	"strings"
	"sync/atomic"
	"syscall"
	"time"
	"unicode"

	"github.com/metacubex/mihomo/common/ruleauthority"
	"github.com/metacubex/mihomo/component/resolver"
	C "github.com/metacubex/mihomo/constant"
	"github.com/metacubex/mihomo/tunnel/statistic"
)

const RouteAttemptObservationSchemaVersion uint32 = 1

// RouteAttemptObservation is an adapter transport fact, never a TLS/HTTP or
// application success claim. TCP completion can still lose the dial race. UDP
// completion only creates an association; bidirectional_datagram settlement
// requires a successful send and an actual response from its unambiguous peer.
type RouteAttemptObservation struct {
	TransferTrialIdentitySHA256       string `json:"transfer_trial_identity_sha256,omitempty"`
	PersistentRecordID                string `json:"persistent_record_id,omitempty"`
	PersistentRecordRevision          uint64 `json:"persistent_record_revision,omitempty"`
	PersistentExecutionIdentitySHA256 string `json:"persistent_execution_identity_sha256,omitempty"`
	PersistentRoutesEpoch             uint64 `json:"persistent_routes_epoch,omitempty"`

	RouteSelectionKind               string   `json:"route_selection_kind,omitempty"`
	TemporaryRecordID                string   `json:"temporary_record_id,omitempty"`
	TemporaryRecordRevision          uint64   `json:"temporary_record_revision,omitempty"`
	TemporaryExecutionIdentitySHA256 string   `json:"temporary_execution_identity_sha256,omitempty"`
	TemporaryRoutesEpoch             uint64   `json:"temporary_routes_epoch,omitempty"`
	CatalogIdentitySHA256            string   `json:"catalog_identity_sha256,omitempty"`
	TemplateIdentitySHA256           string   `json:"template_identity_sha256,omitempty"`
	RuleSpace                        string   `json:"rule_space,omitempty"`
	RuleIndex                        uint32   `json:"rule_index"`
	RuleIndexKnown                   bool     `json:"rule_index_known,omitempty"`
	NativeEpoch                      uint64   `json:"native_epoch,omitempty"`
	RuleRevision                     string   `json:"rule_revision,omitempty"`
	ProxyRevision                    string   `json:"proxy_revision,omitempty"`
	OwnerEpoch                       string   `json:"owner_epoch,omitempty"`
	SchemaVersion                    uint32   `json:"schema_version"`
	AttemptID                        string   `json:"attempt_id"`
	Stage                            string   `json:"stage"`
	Host                             string   `json:"host,omitempty"`
	HostSource                       string   `json:"host_source,omitempty"`
	HostConfidence                   string   `json:"host_confidence,omitempty"`
	DNSValidUntilUnixMS              int64    `json:"dns_valid_until_unix_ms,omitempty"`
	OriginalIP                       string   `json:"original_ip,omitempty"`
	DestinationIsFakeIP              bool     `json:"destination_is_fake_ip,omitempty"`
	DestinationIP                    string   `json:"destination_ip,omitempty"`
	DestinationPort                  uint16   `json:"destination_port"`
	Transport                        string   `json:"transport"`
	InboundType                      string   `json:"inbound_type"`
	ResolutionKind                   string   `json:"resolution_kind,omitempty"`
	ResolutionMode                   string   `json:"resolution_mode,omitempty"`
	RuleFingerprint                  string   `json:"rule_fingerprint,omitempty"`
	OriginalAdapter                  string   `json:"original_adapter,omitempty"`
	PlanIdentity                     string   `json:"plan_identity,omitempty"`
	PlanGeneration                   uint64   `json:"plan_generation"`
	TargetScopeIdentity              string   `json:"target_scope_identity,omitempty"`
	TargetScopeEpoch                 uint64   `json:"target_scope_epoch"`
	TargetEpoch                      uint64   `json:"target_epoch"`
	CandidateAdapter                 string   `json:"candidate_adapter"`
	ActualAdapter                    string   `json:"actual_adapter,omitempty"`
	AdapterChain                     []string `json:"adapter_chain,omitempty"`
	StartedUnixNS                    int64    `json:"started_unix_ns"`
	ObservedUnixNS                   int64    `json:"observed_unix_ns"`
	EndedUnixNS                      int64    `json:"ended_unix_ns,omitempty"`
	ElapsedNS                        int64    `json:"elapsed_ns,omitempty"`
	DialOutcome                      string   `json:"dial_outcome"`
	FailureKind                      string   `json:"failure_kind,omitempty"`
	ContextState                     string   `json:"context_state,omitempty"`
	Disposition                      string   `json:"disposition,omitempty"`
	CancellationReason               string   `json:"cancellation_reason,omitempty"`
	ConnectionCloseRequested         bool     `json:"connection_close_requested,omitempty"`
	CloseFailureKind                 string   `json:"close_failure_kind,omitempty"`
	IdentityOmitted                  bool     `json:"identity_omitted,omitempty"`
}

// RouteAttemptObserver must return immediately: no disk, network, channel wait
// or unbounded lock. The mobile consumer supplies a bounded TryLock buffer.
// Observer panics are contained and cannot change the chosen route.
type RouteAttemptObserver func(RouteAttemptObservation)

// Go-only observation custody. This is not a selector, grant or socket permit.
type RouteAttemptWitnessObserver func(*RouteAttemptObservationWitness)

type RouteAttemptObservationSourceFacts struct {
	MatchReference                              string
	Authority                                   ruleauthority.Source
	BindingOrdinal, RuleIndex                   uint32
	RuleSpace, RuleFingerprint, OriginalAdapter string
	RuleType, RuleProviderName                  string
	UID                                         uint32
	InboundType, ContextIdentitySHA256          string
	ObservedAtUnixMS, ValidUntilUnixMS          int64
}

type RouteAttemptDatagramFacts struct {
	PeerIP                   string
	PeerPort                 uint16
	SentBytes, ReceivedBytes uint64
}

// A value/JSON copy never reproduces the private self/recorder/match custody.
type RouteAttemptObservationWitness struct {
	self        *RouteAttemptObservationWitness
	recorder    *routeAttemptRecorder
	match       *RouteObservedTargetMatch
	holder      *routeAttemptObserverHolder
	observation RouteAttemptObservation
	source      RouteAttemptObservationSourceFacts
	datagram    *routeAttemptDatagramMatch
}

func (*RouteAttemptObservationWitness) MarshalJSON() ([]byte, error) {
	return nil, errRouteNativeBindingJSON
}
func (*RouteAttemptObservationWitness) UnmarshalJSON([]byte) error { return errRouteNativeBindingJSON }
func (w *RouteAttemptObservationWitness) Authentic() bool {
	return w != nil && w.self == w && w.recorder != nil && w.recorder.self == w.recorder && w.holder != nil && w.recorder.holder == w.holder &&
		w.match != nil && w.source.MatchReference != "" && w.source.MatchReference == w.match.reference && w.recorder.candidate == w.match.root
}
func (w *RouteAttemptObservationWitness) NativeCurrent() (valid bool) {
	defer func() {
		if recover() != nil {
			valid = false
		}
	}()
	return w.Authentic() && installedRouteAttemptObserver.Load() == w.holder && w.match.Current() &&
		w.match.matchesOriginalOccurrence(w.recorder.metadata) && time.Now().UnixMilli() < w.source.ValidUntilUnixMS
}
func (w *RouteAttemptObservationWitness) MatchesObservedContext(m *RouteObservedTargetMatch) bool {
	return w.Authentic() && w.match == m
}
func (w *RouteAttemptObservationWitness) Facts() RouteAttemptObservation {
	if w == nil || w.self != w {
		return RouteAttemptObservation{}
	}
	o := w.observation
	o.AdapterChain = append([]string(nil), o.AdapterChain...)
	return o
}
func (w *RouteAttemptObservationWitness) SourceFacts() RouteAttemptObservationSourceFacts {
	if !w.Authentic() {
		return RouteAttemptObservationSourceFacts{}
	}
	return w.source
}
func (w *RouteAttemptObservationWitness) MatchedDatagram() (RouteAttemptDatagramFacts, bool) {
	if !w.Authentic() || w.datagram == nil || w.observation.Disposition != "bidirectional_datagram" || w.datagram.sent == 0 || w.datagram.received == 0 {
		return RouteAttemptDatagramFacts{}, false
	}
	return RouteAttemptDatagramFacts{PeerIP: w.datagram.peer.Addr().String(), PeerPort: w.datagram.peer.Port(), SentBytes: w.datagram.sent, ReceivedBytes: w.datagram.received}, true
}

type routeAttemptDatagramMatch struct {
	peer           netip.AddrPort
	sent, received uint64
}

type routeAttemptObserverHolder struct {
	observe   RouteAttemptObserver
	witness   RouteAttemptWitnessObserver
	epoch     string
	next      atomic.Uint64
	exhausted atomic.Bool
}

var installedRouteAttemptObserver atomic.Pointer[routeAttemptObserverHolder]

func SetRouteAttemptObserver(observer RouteAttemptObserver) error {
	if observer == nil {
		ClearRouteAttemptObserver()
		return nil
	}
	var entropy [16]byte
	if _, err := rand.Read(entropy[:]); err != nil {
		return errors.New("route attempt observer identity unavailable")
	}
	installedRouteAttemptObserver.Store(&routeAttemptObserverHolder{observe: observer, epoch: hex.EncodeToString(entropy[:])})
	return nil
}

func ClearRouteAttemptObserver() { installedRouteAttemptObserver.Store(nil) }

func SetRouteAttemptWitnessObserver(observer RouteAttemptWitnessObserver) error {
	if observer == nil {
		ClearRouteAttemptObserver()
		return nil
	}
	var entropy [16]byte
	if _, err := rand.Read(entropy[:]); err != nil {
		return errors.New("route attempt observer identity unavailable")
	}
	installedRouteAttemptObserver.Store(&routeAttemptObserverHolder{witness: observer, epoch: hex.EncodeToString(entropy[:])})
	return nil
}

type routeAttemptRecorder struct {
	self                  *routeAttemptRecorder
	metadata              *C.Metadata
	candidate             C.Proxy
	match                 *RouteObservedTargetMatch
	source                RouteAttemptObservationSourceFacts
	datagram              atomic.Pointer[routeAttemptDatagramMatch]
	holder                *routeAttemptObserverHolder
	startedObservation    RouteAttemptObservation
	observation           RouteAttemptObservation
	started               time.Time
	settled               atomic.Bool
	cancellationPublished atomic.Bool
}

type routeAttemptCancellation struct{ reason string }
type routeAttemptHandle struct {
	recorder     atomic.Pointer[routeAttemptRecorder]
	cancellation atomic.Pointer[routeAttemptCancellation]
}

func (h *routeAttemptHandle) begin(metadata *C.Metadata, candidate C.Proxy) *routeAttemptRecorder {
	recorder := beginRouteAttempt(metadata, candidate)
	if recorder == nil {
		return nil
	}
	h.recorder.Store(recorder)
	if cancellation := h.cancellation.Load(); cancellation != nil {
		recorder.cancelRequested(cancellation.reason)
	}
	return recorder
}

func (h *routeAttemptHandle) cancel(reason string) {
	if h == nil {
		return
	}
	cancellation := &routeAttemptCancellation{reason: reason}
	if !h.cancellation.CompareAndSwap(nil, cancellation) {
		return
	}
	if recorder := h.recorder.Load(); recorder != nil {
		recorder.cancelRequested(reason)
	}
}

func beginRouteAttempt(metadata *C.Metadata, candidate C.Proxy) *routeAttemptRecorder {
	return beginRouteAttemptWithContext(nil, metadata, candidate)
}

func beginRouteAttemptWithContext(ctx context.Context, metadata *C.Metadata, candidate C.Proxy) *routeAttemptRecorder {
	clearRouteAttemptBinding(metadata)
	holder := installedRouteAttemptObserver.Load()
	if holder == nil || holder.exhausted.Load() {
		return nil
	}
	sequence := holder.next.Add(1)
	if sequence == 0 {
		holder.exhausted.Store(true)
		return nil
	}
	started := time.Now()
	observation := RouteAttemptObservation{SchemaVersion: RouteAttemptObservationSchemaVersion, AttemptID: holder.epoch + ":" + sequenceString(sequence), Stage: "started", StartedUnixNS: started.UnixNano(), DialOutcome: "pending"}
	observation.ObservedUnixNS = observation.StartedUnixNS
	clean := func(value string, limit int, host bool) string {
		if len(value) > limit || strings.Contains(value, "://") || strings.IndexFunc(value, unicode.IsControl) >= 0 || host && strings.ContainsAny(value, "/@?#") {
			observation.IdentityOmitted = true
			return ""
		}
		return value
	}
	if candidate != nil {
		observation.CandidateAdapter = clean(candidate.Name(), 512, false)
	}
	if metadata != nil {
		observation.TransferTrialIdentitySHA256 = clean(metadata.RouteTransferTrialIdentitySHA256, 80, false)
		observation.RouteSelectionKind = clean(metadata.RouteSelectionKind, 32, false)
		observation.PersistentRecordID = clean(metadata.RoutePersistentRecordID, 64, false)
		observation.PersistentRecordRevision = metadata.RoutePersistentRecordRevision
		observation.PersistentExecutionIdentitySHA256 = clean(metadata.RoutePersistentExecutionSHA256, 80, false)
		observation.PersistentRoutesEpoch = metadata.RoutePersistentRoutesEpoch
		observation.TemporaryRecordID = clean(metadata.RouteTemporaryRecordID, 64, false)
		observation.TemporaryRecordRevision = metadata.RouteTemporaryRecordRevision
		observation.TemporaryExecutionIdentitySHA256 = clean(metadata.RouteTemporaryExecutionSHA256, 80, false)
		observation.TemporaryRoutesEpoch = metadata.RouteTemporaryRoutesEpoch
		target := metadata.RouteTargetIdentity()
		observation.OwnerEpoch = clean(metadata.RouteOwnerEpoch, 64, false)
		observation.Host = clean(target.Host, 253, true)
		observation.HostSource = clean(target.HostSource, 64, false)
		observation.HostConfidence = clean(target.HostConfidence, 64, false)
		observation.DNSValidUntilUnixMS = target.DNSValidUntilUnixMS
		observation.DestinationIsFakeIP = target.DestinationIsFakeIP
		if target.OriginalIP != "" {
			if original, err := netip.ParseAddr(target.OriginalIP); err == nil && original.Zone() == "" {
				observation.OriginalIP = original.Unmap().String()
			} else {
				observation.IdentityOmitted = true
			}
		}
		if metadata.DstIP.IsValid() {
			observation.DestinationIP = metadata.DstIP.String()
		}
		observation.DestinationPort, observation.Transport = metadata.DstPort, metadata.NetWork.String()
		observation.InboundType = clean(metadata.Type.String(), 64, false)
		observation.ResolutionKind, observation.ResolutionMode = clean(metadata.RouteResolutionKind, 64, false), clean(metadata.RouteResolutionMode, 64, false)
		observation.RuleFingerprint = clean(metadata.RouteRuleFingerprint, 80, false)
		observation.OriginalAdapter = clean(metadata.RouteOriginalAdapter, 512, false)
		observation.PlanIdentity, observation.PlanGeneration = clean(metadata.RoutePlanIdentity, 80, false), metadata.RoutePlanGeneration
		observation.TargetScopeIdentity = clean(metadata.RouteTargetScopeIdentity, 80, false)
		observation.TargetScopeEpoch, observation.TargetEpoch = metadata.RouteTargetScopeEpoch, metadata.RouteTargetEpoch
		if metadata.RouteCatalogIdentitySHA256 != "" {
			observation.CatalogIdentitySHA256 = clean(metadata.RouteCatalogIdentitySHA256, 80, false)
			observation.TemplateIdentitySHA256 = clean(metadata.RouteTemplateIdentitySHA256, 80, false)
			observation.RuleSpace = clean(metadata.RouteRuleSpace, 512, false)
			observation.RuleIndex, observation.RuleIndexKnown = metadata.RouteRuleIndex, metadata.RouteRuleIndexKnown
			observation.NativeEpoch = metadata.RouteAuthorityEpoch
			observation.RuleRevision = clean(metadata.RouteAuthorityRuleRevision, 80, false)
			observation.ProxyRevision = clean(metadata.RouteAuthorityProxyRevision, 80, false)
		}
	}
	recorder := &routeAttemptRecorder{holder: holder, startedObservation: observation, observation: observation, started: started}
	recorder.self = recorder
	recorder.candidate = candidate
	if metadata != nil {
		recorder.metadata = metadata.Clone()
	}
	recorder.retainObservationSource(ctx)
	recorder.publish(observation)
	return recorder
}

func (r *routeAttemptRecorder) retainObservationSource(ctx context.Context) {
	if r == nil || r.match != nil || ctx == nil || r.metadata == nil || r.metadata.RouteScopedExecution != nil || r.metadata.RouteSelectionKind != "" {
		return
	}
	m, _ := ctx.Value(routeObservedTargetMatchContextKey{}).(*RouteObservedTargetMatch)
	if m == nil || !m.Current() || m.root != r.candidate || !m.matchesOriginalOccurrence(r.metadata) || r.started.Before(m.observed) || !r.started.Before(m.observed.Add(30*time.Second)) {
		return
	}
	f := m.Facts()
	until := f.ValidUntilUnixMS
	if deadline := r.metadata.RoutePlanValidUntilUnixMS; deadline > 0 && deadline < until {
		until = deadline
	}
	// Hash actual match-time UID/inbound/subrule facts, not a reconstructed DTO.
	for _, value := range []string{m.metadata.InName, m.metadata.InUser, m.metadata.SpecialRules, m.metadata.SpecialProxy, m.metadata.Process, m.metadata.ProcessPath} {
		if len(value) > 512 {
			return
		}
	}
	contextBytes, err := json.Marshal(struct {
		UID                                                              uint32
		InName, InUser, SpecialRules, SpecialProxy, Process, ProcessPath string
		InIP, SrcIP                                                      netip.Addr
		InPort, SrcPort                                                  uint16
	}{m.metadata.Uid, m.metadata.InName, m.metadata.InUser, m.metadata.SpecialRules, m.metadata.SpecialProxy, m.metadata.Process, m.metadata.ProcessPath, m.metadata.InIP, m.metadata.SrcIP, m.metadata.InPort, m.metadata.SrcPort})
	if err != nil {
		return
	}
	digest := sha256.Sum256(contextBytes)
	r.match = m
	r.source = RouteAttemptObservationSourceFacts{MatchReference: f.Reference, Authority: f.Resolution.AuthoritySource, BindingOrdinal: f.Binding.BindingOrdinal, RuleIndex: f.Binding.RuleIndex,
		RuleSpace: f.Binding.RuleSpace, RuleFingerprint: f.Binding.RuleFingerprint, OriginalAdapter: f.Binding.OriginalAdapter,
		RuleType: f.Resolution.RuleType, RuleProviderName: f.Resolution.RuleProviderName, UID: m.metadata.Uid, InboundType: m.metadata.Type.String(), ContextIdentitySHA256: "sha256:" + hex.EncodeToString(digest[:]), ObservedAtUnixMS: f.ObservedAtUnixMS, ValidUntilUnixMS: until}
}

func (r *routeAttemptRecorder) cancelRequested(reason string) {
	if r == nil || r.settled.Load() || !r.cancellationPublished.CompareAndSwap(false, true) {
		return
	}
	observation := r.startedObservation
	observation.Stage, observation.CancellationReason = "cancel_requested", reason
	observation.DialOutcome = ""
	observation.ObservedUnixNS = time.Now().UnixNano()
	r.publish(observation)
}

func sequenceString(value uint64) string {
	var digits [20]byte
	cursor := len(digits)
	for {
		cursor--
		digits[cursor] = byte(value%10) + '0'
		value /= 10
		if value == 0 {
			return string(digits[cursor:])
		}
	}
}

func (r *routeAttemptRecorder) complete(ctx context.Context, conn C.Connection, err error) {
	if r == nil {
		return
	}
	r.retainObservationSource(ctx)
	r.observation.Stage = "completed"
	r.observation.EndedUnixNS = time.Now().UnixNano()
	r.observation.ObservedUnixNS = r.observation.EndedUnixNS
	r.observation.ElapsedNS = time.Since(r.started).Nanoseconds()
	if errors.Is(err, C.ErrTransferPathChanged) {
		// The group never reached the leaf adapter. This is cancellation of
		// stale authority, not evidence of an unreachable/slow network path.
		r.observation.DialOutcome, r.observation.FailureKind = "cancelled", "cancelled"
		r.publish(r.observation)
		r.settle("caller_cancelled", "transfer_path_changed", false, nil)
		return
	}
	// A non-nil C.Conn is exactly the adapter API's result. REJECT can return
	// a local nopConn and some adapters defer their handshake until first write;
	// this is not independent proof of an external TCP/TLS connection.
	r.observation.DialOutcome = "returned_connection"
	if r.observation.Transport == "udp" {
		// A packet association can exist without sending a packet or receiving
		// a response. It never establishes target reachability or QUIC success.
		r.observation.DialOutcome = "returned_packet_connection"
	}
	if err != nil {
		r.observation.DialOutcome, r.observation.FailureKind = "failed", routeAttemptFailureKind(err)
	}
	if err == nil && conn == nil {
		r.observation.DialOutcome, r.observation.FailureKind = "failed", "missing_connection"
	}
	if r.observation.FailureKind == "cancelled" || r.observation.FailureKind == "deadline" {
		r.observation.DialOutcome = r.observation.FailureKind
	}
	if ctx.Err() != nil {
		r.observation.ContextState = routeAttemptFailureKind(ctx.Err())
	}
	if conn != nil {
		for index, name := range conn.Chains() {
			if index >= 8 {
				r.observation.IdentityOmitted = true
				break
			}
			if len(name) > 512 || strings.Contains(name, "://") || strings.IndexFunc(name, unicode.IsControl) >= 0 {
				r.observation.IdentityOmitted = true
				break
			}
			r.observation.AdapterChain = append(r.observation.AdapterChain, name)
		}
		if len(r.observation.AdapterChain) > 0 {
			r.observation.ActualAdapter = r.observation.AdapterChain[0]
		}
	}
	r.publish(r.observation)
}

func (r *routeAttemptRecorder) settle(disposition, cancellationReason string, closeRequested bool, closeErr error) bool {
	if r == nil || !r.settled.CompareAndSwap(false, true) {
		return false
	}
	r.observation.Stage, r.observation.Disposition = "settled", disposition
	r.observation.ObservedUnixNS = time.Now().UnixNano()
	r.observation.CancellationReason = cancellationReason
	r.observation.ConnectionCloseRequested = closeRequested
	if closeErr != nil {
		r.observation.CloseFailureKind = routeAttemptFailureKind(closeErr)
	}
	r.publish(r.observation)
	return true
}

func clearRouteAttemptBinding(metadata *C.Metadata) {
	if metadata != nil {
		metadata.RouteAttemptID, metadata.RouteAttemptOwnerEpoch = "", ""
	}
}

// Only the selected connection can carry an attempt link into byte snapshots.
// The owner was captured before dialing; never borrow a newer metadata owner.
// This link is not authority or application success: Core must separately admit
// the matching settled event and its target, scope, artifact and actual path.
func (r *routeAttemptRecorder) settleSelectedConnection(metadata *C.Metadata, disposition string) {
	if r == nil {
		clearRouteAttemptBinding(metadata)
		return
	}
	if !r.settle(disposition, "", false, nil) {
		return
	}
	clearRouteAttemptBinding(metadata)
	if metadata == nil {
		return
	}
	o := r.observation
	if o.IdentityOmitted || o.OwnerEpoch == "" || o.AttemptID == "" || o.ActualAdapter == "" || o.ContextState != "" {
		return
	}
	if !(disposition == "winner" && o.Transport == "tcp" && o.DialOutcome == "returned_connection") &&
		!(disposition == "association_created" && o.Transport == "udp" && o.DialOutcome == "returned_packet_connection") {
		return
	}
	metadata.RouteAttemptID, metadata.RouteAttemptOwnerEpoch = o.AttemptID, o.OwnerEpoch
}

func (r *routeAttemptRecorder) publish(observation RouteAttemptObservation) {
	// The consumer receives its own chain; it cannot mutate later stages.
	observation.AdapterChain = append([]string(nil), observation.AdapterChain...)
	defer func() { _ = recover() }()
	if r.holder.witness != nil {
		w := &RouteAttemptObservationWitness{recorder: r, match: r.match, holder: r.holder, observation: observation, source: r.source, datagram: r.datagram.Load()}
		w.self = w
		r.holder.witness(w)
	} else if r.holder.observe != nil {
		r.holder.observe(observation)
	}
}

// Resolver sockets, host protection and underlay retirement precede any
// transport observation for the candidate. They can end this attempt, but
// cannot attest a failed TCP or UDP path.
func preDialFailure(err error) bool {
	return err != nil && (resolver.IsLookupError(err) || localSocketRejection(err))
}

func localSocketRejection(err error) bool {
	return errors.Is(err, C.ErrSocketProtection) || errors.Is(err, statistic.ErrUnderlayChanged)
}

func routeAttemptFailureKind(err error) string {
	switch {
	case err == nil:
		return ""
	case errors.Is(err, context.Canceled):
		return "cancelled"
	case resolver.IsLookupError(err):
		switch resolver.DNSFailureKind(err) {
		case "deadline_exceeded", "timeout":
			return "dns_timeout"
		}
		return "dns_failure"
	case errors.Is(err, context.DeadlineExceeded):
		return "deadline"
	case errors.Is(err, syscall.ECONNREFUSED):
		return "connection_refused"
	case errors.Is(err, syscall.ENETUNREACH), errors.Is(err, syscall.EHOSTUNREACH):
		return "network_unreachable"
	case errors.Is(err, syscall.EACCES), errors.Is(err, syscall.EPERM):
		return "permission_denied"
	case errors.Is(err, syscall.ECONNRESET):
		return "connection_reset"
	case errors.Is(err, io.EOF):
		return "end_of_stream"
	case errors.Is(err, C.ErrNotSupport):
		return "unsupported"
	}
	var connect *C.HTTPConnectError
	if errors.As(err, &connect) {
		// These responses establish only that this CONNECT attempt was
		// rejected. Authentication, method support and other statuses remain
		// unknown; ordinary HTTP responses never produce this error type.
		switch connect.StatusCode {
		case 403, 502, 503, 504:
			return "proxy_connect_rejected"
		default:
			return "other"
		}
	}
	var network net.Error
	if errors.As(err, &network) && network.Timeout() {
		return "timeout"
	}
	return "other"
}

// Kept in process, separate from passive dial/response latency and adoption.
// A retry request commits a connection but has no normal ServerHello wait.
type RouteScopedTLSHelloReceipt struct {
	source                           RouteScopedExecutionPermit
	ticket                           RouteScopedTCPSelectionTicket
	ids                              [2]string
	winner                           string
	attemptID                        string
	dial, helloWait                  time.Duration
	unansweredLead                   time.Duration
	peerWaitLowerBound               time.Duration
	cleanup                          time.Time
	hedged, retry, beatWrittenDirect bool
}

func newScopedTLSHelloReceipt(r *scopedTLSRace, attempts []*scopedTLSAttempt, winner *scopedTLSAttempt, ack time.Time) *RouteScopedTLSHelloReceipt {
	v := &RouteScopedTLSHelloReceipt{source: winner.actor.execution.permit, ticket: winner.actor.selectionTicket,
		ids:    [2]string{r.actors[0].execution.candidateIdentity, r.actors[1].execution.candidateIdentity},
		winner: winner.actor.execution.candidateIdentity, attemptID: fmt.Sprintf("native-scoped-tcp-v1:%d", winner.actor.attemptID.Load()),
		dial: winner.dialFinished.Sub(winner.dialStarted), cleanup: ack, retry: winner.response.retry}
	// Report the winner and its actual competitor, including a replacement
	// after a failed socket. Purely serial fallback has no hedge timing.
	for _, a := range attempts[1:] {
		if a == winner || a.peer == winner && a.overlappedPeer {
			v.ids = [2]string{a.peer.actor.execution.candidateIdentity, a.actor.execution.candidateIdentity}
			v.hedged = a.overlappedPeer
		}
	}
	if !v.retry {
		v.helloWait = winner.response.complete.Sub(winner.helloWritten)
		// A hedge can be recorded as soon as the second dial overlaps.
		// Delaying DIRECT on future sites needs stronger evidence. Both
		// original paths must have written the full hello without error
		// before the proxy's verified answer. A late write during cleanup,
		// a failed dial and a partial first reply do not qualify.
		if len(attempts) == 2 && winner == attempts[0] && winner.helloSent &&
			winner.actor.execution.direction == "proxy" && !winner.response.complete.After(ack) {
			p, end := attempts[1], winner.response.complete
			v.beatWrittenDirect = p.peer == winner && p.overlappedPeer && !p.replacement &&
				p.actor.execution.direction == "direct" && p.helloSent && !p.canFallback() && !p.response.retry &&
				!p.dialStarted.IsZero() && !p.helloWritten.Before(p.dialStarted) && p.helloWritten.Before(end) &&
				(p.firstDown.IsZero() || p.firstDown.After(end)) &&
				(!p.cancelledAt.Before(end) || p.verified && p.response.complete.After(end))
		}
		// Both workers have joined. Only the original, still silent dial
		// can establish a lower bound. A fast refusal, partial reply, HRR
		// or replacement has no such meaning. Never invent a loser RTT.
		if len(attempts) == 2 && winner == attempts[1] && winner.overlappedPeer &&
			winner.peer == attempts[0] && !winner.peer.canFallback() && winner.peer.firstDown.IsZero() &&
			!winner.peer.dialStarted.IsZero() && winner.dialStarted.After(winner.peer.dialStarted) {
			v.unansweredLead = winner.dialStarted.Sub(winner.peer.dialStarted)
			// The earlier dial was still outstanding when this complete
			// ServerHello arrived. Cleanup and scheduler lag cannot extend
			// the bound. It includes any time waiting for the proxy itself.
			end := winner.response.complete
			if !winner.helloWritten.Before(winner.dialStarted) && !end.Before(winner.helloWritten) && !end.After(ack) &&
				!winner.peer.cancelledAt.Before(end) && v.unansweredLead >= time.Millisecond {
				if bound := end.Sub(winner.peer.dialStarted); bound <= RouteScopedTCPOverallBudget {
					v.peerWaitLowerBound = bound
				}
			}
		}
	}
	return v
}

func (RouteScopedTLSHelloReceipt) MarshalJSON() ([]byte, error) {
	return nil, errRouteNativeBindingJSON
}
func (*RouteScopedTLSHelloReceipt) UnmarshalJSON([]byte) error          { return errRouteNativeBindingJSON }
func (r *RouteScopedTLSHelloReceipt) CandidateIdentities() [2]string    { return r.ids }
func (r *RouteScopedTLSHelloReceipt) WinnerIdentity() string            { return r.winner }
func (r *RouteScopedTLSHelloReceipt) AttemptID() string                 { return r.attemptID }
func (r *RouteScopedTLSHelloReceipt) DialDuration() time.Duration       { return r.dial }
func (r *RouteScopedTLSHelloReceipt) UnansweredLead() time.Duration     { return r.unansweredLead }
func (r *RouteScopedTLSHelloReceipt) BeatWrittenDirect() bool           { return r != nil && r.beatWrittenDirect }
func (r *RouteScopedTLSHelloReceipt) PeerWaitLowerBound() time.Duration { return r.peerWaitLowerBound }
func (r *RouteScopedTLSHelloReceipt) TLSHelloWait() (time.Duration, bool) {
	return r.helloWait, !r.retry
}
func (r *RouteScopedTLSHelloReceipt) CleanupAcknowledgedAt() time.Time { return r.cleanup }
func (r *RouteScopedTLSHelloReceipt) Hedged() bool                     { return r.hedged }

func (r *RouteScopedTLSHelloReceipt) BelongsTo(source RouteScopedExecutionPermit) bool {
	return r != nil && r.ticket != nil && sameScopedPermit(r.source, source)
}

// The promoted actor retains its own receipt. A later race on the same
// session cannot lend its result to a different socket or target.
func (o *RouteScopedTCPOutcome) TLSHelloReceipt() *RouteScopedTLSHelloReceipt {
	r := o.TLSHelloParticipation()
	if r == nil || r.retry {
		return nil
	}
	return r
}

// TLSHelloParticipation identifies the actual pair even when an HRR
// committed the socket. An HRR supplies no ServerHello elapsed time.
func (o *RouteScopedTCPOutcome) TLSHelloParticipation() *RouteScopedTLSHelloReceipt {
	if o == nil || o.actor == nil {
		return nil
	}
	r := o.actor.helloReceipt
	if r == nil || !r.hedged || r.cleanup.IsZero() || r.attemptID != o.facts.AttemptID || r.winner != o.facts.CandidateIdentity {
		return nil
	}
	return r
}
