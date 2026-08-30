package tunnel

import (
	"context"
	"errors"
	"fmt"
	"net"
	"net/netip"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"github.com/metacubex/mihomo/common/ruleauthority"
	"github.com/metacubex/mihomo/component/nat"
	"github.com/metacubex/mihomo/component/resolver"
	"github.com/metacubex/mihomo/component/sniffer"
	C "github.com/metacubex/mihomo/constant"
	"github.com/metacubex/mihomo/log"
	"github.com/metacubex/mihomo/tunnel/statistic"
)

const MaxRouteScopedUDPAssociations = 1024
const MaxRouteScopedUDPAttempts = 3

var errRouteScopedUDPReturnedConnection = errors.New("scoped UDP adapter already returned an association; retry forbidden")

type routeScopedUDPObserver interface {
	AdmitRouteScopedUDPAssociation(*RouteScopedUDPAssociation) bool
	ObserveRouteScopedUDPOutcome(*RouteScopedUDPOutcome)
}

// The source/transport slot is stable for the admitted association, not a new
// DNS occurrence/lease on each packet. Its entry privately retains the original
// complete permit, occurrence and actual returned actor. Explicitly different
// hosts, addresses, ports or ingress owners can never borrow that socket.
type routeScopedUDPSlot struct {
	source, host, originalIP, specialProxy string
	port                                   uint16
	ingress                                C.Type
}

type routeScopedUDPEntry struct {
	slot        routeScopedUDPSlot
	sender      *packetSender
	metadata    *C.Metadata
	actor       *routeScopedProxy
	original    C.Proxy // Native hard-boundary exception, never an enhanced actor.
	closed      atomic.Bool
	association atomic.Pointer[RouteScopedUDPAssociation]
	mapping     resolver.FakeIPMappingObservation
}

type routeNativeUDPSource struct {
	sender  C.PacketSender
	proxy   C.Proxy
	slot    routeScopedUDPSlot
	source  ruleauthority.Source
	pending bool
}

func pendingRouteNativeUDPSource(key string, sender C.PacketSender, metadata *C.Metadata) any {
	slot, ok := routeScopedUDPMetadataSlot(key, metadata)
	if !ok {
		return nil
	}
	return &routeNativeUDPSource{sender: sender, slot: slot, pending: true}
}

func loadRouteNativeUDPSource(key string) (routeNativeUDPSource, bool) {
	if sender, value, exists := natTable.LoadNativeSource(key); exists {
		if source, ok := value.(*routeNativeUDPSource); ok && source != nil && source.sender == sender && source.slot.source == key {
			return *source, true
		}
	}
	routeNativeUDPSourceRecords.Lock()
	defer routeNativeUDPSourceRecords.Unlock()
	source, ok := routeNativeUDPSourceRecords.rows[key]
	return source, ok
}

var routeNativeUDPSourceRecords = struct {
	sync.Mutex
	rows map[string]routeNativeUDPSource
}{rows: make(map[string]routeNativeUDPSource)}

// Bounded read-only strong references to the original native source-key pc.
// They grant no execution/health permission and never close its socket. New
// scoped traffic cannot turn a source key into another original rule's grant.
func noteRouteNativeUDPSource(key string, sender C.PacketSender, proxy C.Proxy, m, dial *C.Metadata) {
	if sender == nil || proxy == nil || m == nil || dial == nil || len(key) > 256 {
		return
	}
	slot, ok := routeScopedUDPMetadataSlot(key, m)
	if !ok {
		return
	}
	source := routeNativeUDPSource{sender: sender, proxy: proxy, slot: slot,
		source: ruleauthority.Source{NativeEpoch: dial.RouteAuthorityEpoch, RuleRevision: dial.RouteAuthorityRuleRevision, ProxyRevision: dial.RouteAuthorityProxyRevision}}
	// This exact sender already owns a real NAT entry. Keep its immutable
	// original route there even when the optional read index reaches capacity.
	natTable.StoreNativeSource(key, sender, &source)
	routeNativeUDPSourceRecords.Lock()
	defer routeNativeUDPSourceRecords.Unlock()
	if _, exists := routeNativeUDPSourceRecords.rows[key]; exists || len(routeNativeUDPSourceRecords.rows) < MaxRouteScopedUDPAssociations {
		routeNativeUDPSourceRecords.rows[key] = source
	}
}

func forgetRouteNativeUDPSource(key string, sender C.PacketSender) {
	natTable.StoreNativeSource(key, sender, nil)
	routeNativeUDPSourceRecords.Lock()
	if prior, ok := routeNativeUDPSourceRecords.rows[key]; ok && prior.sender == sender {
		delete(routeNativeUDPSourceRecords.rows, key)
	}
	routeNativeUDPSourceRecords.Unlock()
}

// RouteScopedUDPAssociationLaneAvailable reports the profile's support for a
// known target host. An empty host reports whether pure-IP UDP can enter the
// lane. Actual admission checks the packet and the original rule occurrence.
func RouteScopedUDPAssociationLaneAvailable(host string) bool {
	return routeScopedUDPHostAvailable(activeSniffer(), host)
}

func routeScopedUDPHostAvailable(dispatcher *sniffer.Dispatcher, host string) bool {
	return dispatcher == nil || host != "" && !dispatcher.ForceDomain(host)
}

type routeScopedUDPSelectionContextKey struct{}

var routeScopedUDPAssociations = struct {
	sync.Mutex
	entries map[routeScopedUDPSlot]*routeScopedUDPEntry
}{entries: make(map[routeScopedUDPSlot]*routeScopedUDPEntry)}

type routeScopedUDPLaneProbe struct{ enabled func() bool }

var scopedUDPLaneProbe atomic.Pointer[routeScopedUDPLaneProbe]

// A pure composition hint, never permission. It avoids a second native match
// when no ordinary scoped UDP lane exists; a true hint still requires Select
// on the real synchronous occurrence and all original allocation guards.
func SetRouteScopedUDPLaneProbe(enabled func() bool) {
	if enabled == nil {
		scopedUDPLaneProbe.Store(nil)
		return
	}
	scopedUDPLaneProbe.Store(&routeScopedUDPLaneProbe{enabled: enabled})
}

func routeScopedUDPProbeEnabled() (enabled bool) {
	defer func() {
		if recover() != nil {
			enabled = false
		}
	}()
	p := scopedUDPLaneProbe.Load()
	return p != nil && p.enabled != nil && p.enabled()
}

func routeScopedUDPPacketSlot(p C.PacketAdapter) (routeScopedUDPSlot, bool) {
	if p == nil || p.Metadata() == nil || p.Metadata().NetWork != C.UDP || len(p.Key()) == 0 || len(p.Key()) > 256 {
		return routeScopedUDPSlot{}, false
	}
	m := p.Metadata()
	return routeScopedUDPMetadataSlot(p.Key(), m)
}

func routeScopedUDPMetadataSlot(source string, m *C.Metadata) (routeScopedUDPSlot, bool) {
	host := strings.ToLower(strings.TrimSuffix(m.Host, "."))
	if host == "" && m.DstIP.IsValid() && resolver.IsFakeIP(m.DstIP) {
		mapping := resolver.FindHostMappingByIP(m.DstIP)
		if mapping.Confidence != "current_mapping" || mapping.Host == "" || !mapping.DestinationIsFakeIP {
			return routeScopedUDPSlot{}, false
		}
		host = strings.ToLower(strings.TrimSuffix(mapping.Host, "."))
	}
	ip := m.DstIP.Unmap().String()
	if !m.DstIP.IsValid() {
		ip = ""
	}
	if len(host) > 253 || len(m.SpecialProxy) > 256 || m.DstPort == 0 || host == "" && ip == "" {
		return routeScopedUDPSlot{}, false
	}
	return routeScopedUDPSlot{source: source, host: host, originalIP: ip, specialProxy: m.SpecialProxy, port: m.DstPort, ingress: m.Type}, true
}

// Called before the original source-key NAT lookup. A miss or absent scope
// leaves that native table/path completely unchanged. Existing associations
// are found before consulting fresh consent/DNS clocks; they keep their real
// socket and never re-rank or replay application packets.
func handleRouteScopedUDPPacket(packet C.PacketAdapter, slot routeScopedUDPSlot, needsSniff bool) bool {
	routeScopedUDPAssociations.Lock()
	entry := routeScopedUDPAssociations.entries[slot]
	protectedSource := false
	if entry == nil {
		for key, retained := range routeScopedUDPAssociations.entries {
			if key.source == slot.source && retained.actor != nil && !retained.closed.Load() {
				protectedSource = true
				break
			}
		}
	}
	routeScopedUDPAssociations.Unlock()
	if entry != nil && !entry.closed.Load() {
		entry.sender.Send(packet)
		return true
	}
	if needsSniff && slot.host == "" {
		return false
	}
	originalSource, nativeSourceKnown := loadRouteNativeUDPSource(slot.source)
	// A known native association for this exact source/target and unchanged
	// structural publication owns its existing socket. A newly cached choice
	// or loopback exception must not rerank and migrate its held datagrams.
	// Changed targets/publications still cross the original hard boundaries below.
	if nativeSourceKnown && originalSource.slot == slot && (originalSource.pending || ruleauthority.IsCurrent(originalSource.source)) {
		return false
	}
	if !routeScopedUDPProbeEnabled() && !protectedSource && !nativeSourceKnown {
		return false
	}
	// Capture the original real pool/mapper observation before the rule match.
	// Later pin acquisition rejects a recycled or replaced mapping.
	var mapping resolver.FakeIPMappingObservation
	mappingRequired := packet.Metadata().DstIP.IsValid() && resolver.IsFakeIP(packet.Metadata().DstIP)
	if mappingRequired {
		mapping, _ = resolver.ObserveFakeIPMapping(packet.Metadata().DstIP)
	}
	m := packet.Metadata().Clone()
	if err := preHandleMetadata(m); err != nil {
		return false
	}
	ctx := context.Background()
	if !needsSniff {
		ctx = context.WithValue(ctx, routeScopedUDPSelectionContextKey{}, true)
	}
	proxy, rule, err := resolveMetadataContext(ctx, m)
	if err != nil || proxy == nil {
		return false
	}
	if proxy.Type() == C.Reject || proxy.Type() == C.RejectDrop {
		packet.Drop()
		return true // An original hard rejection cannot borrow an older source pc.
	}
	if needsSniff {
		return false // A known original REJECT has been checked; sniff in the native lane.
	}
	actor, scoped := proxy.(*routeScopedProxy)
	if !scoped {
		// Ordinary B's established native target/actor remains source-keyed.
		// A new hard boundary or different actual original proxy may not use it.
		exception := routeCatalogDialLocalDestination(m) || m.SpecialProxy != "" || nativeSourceKnown && originalSource.slot != slot && (originalSource.pending || originalSource.proxy != proxy)
		if !exception {
			return false
		}
	} else if actor.network != C.UDP || m.RouteScopedExecution != actor {
		packet.Drop()
		return true
	}
	if scoped && mappingRequired && (mapping == nil || !mapping.Current() || !sameRouteTargetHost(mapping.Host(), m.RouteTargetIdentity().Host)) {
		packet.Drop()
		return true
	}
	entry = &routeScopedUDPEntry{slot: slot, sender: newPacketSender(), metadata: m, actor: actor, mapping: mapping}
	if !scoped {
		entry.original = proxy
	}
	entry.sender.scopedUDP = entry
	retained, created := retainRouteScopedUDPEntry(entry)
	if retained != nil && !created {
		entry.sender.Close()
		retained.sender.Send(packet)
		return true
	}
	if retained == nil {
		entry.sender.Close()
		packet.Drop() // Bounded allocation failure cannot fall into another actor.
		return true
	}
	go entry.run(packet, rule)
	entry.sender.Send(packet)
	return true
}

// Constant-size registry bookkeeping only. The caller has already obtained a
// real synchronous selected actor; this function does not create permission.
func retainRouteScopedUDPEntry(e *routeScopedUDPEntry) (*routeScopedUDPEntry, bool) {
	routeScopedUDPAssociations.Lock()
	defer routeScopedUDPAssociations.Unlock()
	if prior := routeScopedUDPAssociations.entries[e.slot]; prior != nil && !prior.closed.Load() {
		return prior, false
	}
	if len(routeScopedUDPAssociations.entries) >= MaxRouteScopedUDPAssociations {
		return nil, false
	}
	routeScopedUDPAssociations.entries[e.slot] = e
	return e, true
}

func (e *routeScopedUDPEntry) remove() {
	e.closed.Store(true)
	routeScopedUDPAssociations.Lock()
	if routeScopedUDPAssociations.entries[e.slot] == e {
		delete(routeScopedUDPAssociations.entries, e.slot)
	}
	routeScopedUDPAssociations.Unlock()
}

func (e *routeScopedUDPEntry) accepts(packet C.PacketAdapter) bool {
	slot, ok := routeScopedUDPPacketSlot(packet)
	return e != nil && !e.closed.Load() && ok && slot == e.slot
}

func (e *routeScopedUDPEntry) run(first C.PacketAdapter, rule C.Rule) {
	ctx, cancel := context.WithTimeout(context.Background(), C.DefaultUDPTimeout)
	defer cancel()
	m := e.metadata.Pure()
	var pin resolver.FakeIPMappingPin
	transferred := false
	defer func() {
		if pin != nil && !transferred {
			pin.Release()
		}
	}()
	var raw C.PacketConn
	var err error
	if e.actor != nil {
		if e.mapping != nil {
			pin, err = e.mapping.AcquirePin()
			if err != nil {
				e.remove()
				e.sender.Close()
				logRouteScopedUDPSetupFailure("mapping_pin", 0, err)
				return
			}
		}
		raw, err = e.actor.ListenPacketContext(ctx, m)
	} else {
		// The actual original match, not a named enhanced candidate. Native
		// catalog/local/fixed admission remains independently checked.
		proxy := e.original
		proxy, err = retainRouteCatalogLocalOriginal(ctx, m, proxy)
		if err == nil {
			err = admitRouteCatalogDial(ctx, m, proxy)
		}
		if err == nil {
			raw, _, err = listenRoutePacket(ctx, proxy, m)
		}
	}
	if err != nil || raw == nil {
		e.remove()
		e.sender.Close()
		logRouteScopedUDPSetupFailure("association_setup", 0, err)
		return
	}
	conn, ok := raw.(*routeScopedUDPPacketConn)
	if e.actor != nil && !ok { // Only the genuine returned actor may bind an association.
		_ = raw.Close()
		e.remove()
		e.sender.Close()
		logRouteScopedUDPSetupFailure("actor_binding", 0, errRouteScopedUDPReturnedConnection)
		return
	}
	var observedActor *routeScopedProxy
	if ok {
		conn.mappingPin = pin
		transferred = true
		e.association.Store(conn.association)
		observedActor = conn.association.actor
	}
	logMetadata(e.metadata, rule, raw)
	recordObservedRouteSource(e.metadata, raw.Chains(), observedActor, observedActor != e.actor)
	pc := statistic.NewUDPTracker(raw, statistic.DefaultManager, e.metadata, rule, 0, 0, true)
	e.sender.AddMapping(first.Metadata(), m)
	writeBack := nat.NewWriteBackProxy(first)
	go handleUDPToLocalWithCleanup(writeBack, pc, e.sender, m.AddrPort(), nil, func() { e.remove() })
	e.sender.Process(pc, writeBack)
}

type routeScopedUDPSetupLog struct {
	stage, kind string
	attempt     int
}

// The existing logger can block behind a slow subscriber. Keep that work off
// the packet/cleanup path, with one lazy worker and a fixed pending bound.
var routeScopedUDPSetupLogs = make(chan routeScopedUDPSetupLog, 16)
var routeScopedUDPSetupLogWorkerStarted atomic.Bool

func runRouteScopedUDPSetupLogWorker() {
	for event := range routeScopedUDPSetupLogs {
		if routeSelectionDiagnosticsEnabled() {
			log.Debugln("[NetPilotScopedUDP] stage=%s attempt=%d error=%s", event.stage, event.attempt, event.kind)
		}
	}
}

// Reuse the existing DEBUG channel and typed error projection. Raw adapter
// errors may contain destinations or credentials, so never queue their text
// or references. This is best-effort diagnostics: a full queue drops the event
// and absence of a log cannot establish a business outcome or complete trace.
func logRouteScopedUDPSetupFailure(stage string, attempt int, err error) {
	if !routeSelectionDiagnosticsEnabled() {
		return
	}
	switch stage {
	case "mapping_pin", "association_setup", "candidate_setup", "actor_binding":
	default:
		stage = "unspecified"
	}
	kind := routeSelectionDiagnosticDialError(err)
	if errors.Is(err, errRouteScopedUDPReturnedConnection) {
		kind = "returned_connection"
	} else if err == nil {
		kind = "missing_association"
	}
	select {
	case routeScopedUDPSetupLogs <- routeScopedUDPSetupLog{stage: stage, attempt: attempt, kind: kind}:
		if routeScopedUDPSetupLogWorkerStarted.CompareAndSwap(false, true) {
			go runRouteScopedUDPSetupLogWorker()
		}
	default:
	}
}

type RouteScopedUDPAssociationFacts struct {
	Permit                       RouteScopedPermitFacts
	Resolution                   RouteResolution
	BindingOrdinal               uint32
	CandidateIdentity, AttemptID string
	StartedAtUnixMS              int64
	AdapterChain                 []string
	RequestedAddress             string
	PeerIP                       string
	PeerPort                     uint16
	Candidates                   []RouteScopedCandidateFact
}

// Opaque actual returned association. It is neither a UDP dial permission nor
// a replacement DNS mapping. The actor/metadata/peer/pc strong refs are private.
type RouteScopedUDPAssociation struct {
	actor    *routeScopedProxy
	metadata *C.Metadata
	facts    RouteScopedUDPAssociationFacts
	peer     netip.AddrPort
	closedAt atomic.Int64
	admitted bool
	matched  atomic.Pointer[RouteScopedUDPOutcome]
}

func (*RouteScopedUDPAssociation) MarshalJSON() ([]byte, error) {
	return nil, errRouteNativeBindingJSON
}
func (*RouteScopedUDPAssociation) UnmarshalJSON([]byte) error { return errRouteNativeBindingJSON }
func (a *RouteScopedUDPAssociation) Facts() RouteScopedUDPAssociationFacts {
	if a == nil {
		return RouteScopedUDPAssociationFacts{}
	}
	f := a.facts
	f.AdapterChain = append([]string(nil), f.AdapterChain...)
	f.Candidates = append([]RouteScopedCandidateFact(nil), f.Candidates...)
	return f
}
func (a *RouteScopedUDPAssociation) ClosedAtUnixMS() int64 {
	if a == nil {
		return 0
	}
	return a.closedAt.Load()
}

// Exact original matched receipt, retained only for the existing observer
// retry budget. Reading it never recreates an event/time or sends a packet.
func (a *RouteScopedUDPAssociation) MatchedOutcome() *RouteScopedUDPOutcome {
	if a == nil {
		return nil
	}
	return a.matched.Load()
}
func (a *RouteScopedUDPAssociation) NativeCurrent() bool {
	if a == nil || a.actor == nil || a.actor.execution == nil || !a.actor.leafInvoked.Load() ||
		a.actor.network != C.UDP || !a.actor.matchesMetadata(a.metadata) || !a.peer.IsValid() {
		return false
	}
	e := a.actor.execution
	if e.chain == nil || e.baselineChain == nil || !e.chain.NativeCurrent() || !e.baselineChain.NativeCurrent() {
		return false
	}
	ctx, cancel := context.WithTimeout(context.Background(), MaxRouteScopedValidationDuration)
	defer cancel()
	return e.ReadObservationSource(ctx) == nil
}

type RouteScopedUDPOutcomeFacts struct {
	RouteScopedUDPAssociationFacts
	Kind, ErrorKind            string
	ObservedAtUnixMS           int64
	UploadBytes, DownloadBytes uint64
	FirstReplyElapsedMS        uint32
	QUICInitialState           string
}

type routeScopedUDPFailedSetup struct {
	actor    *routeScopedProxy
	metadata *C.Metadata
}

// Bidirectional receipts require a real full write and matching pre-DNAT
// read. Setup failures have their own custody and never own an association.
type RouteScopedUDPOutcome struct {
	association *RouteScopedUDPAssociation
	failedSetup *routeScopedUDPFailedSetup
	facts       RouteScopedUDPOutcomeFacts
	matched     bool
	claimed     atomic.Bool
}

func (*RouteScopedUDPOutcome) MarshalJSON() ([]byte, error) { return nil, errRouteNativeBindingJSON }
func (*RouteScopedUDPOutcome) UnmarshalJSON([]byte) error   { return errRouteNativeBindingJSON }
func (o *RouteScopedUDPOutcome) Facts() RouteScopedUDPOutcomeFacts {
	if o == nil {
		return RouteScopedUDPOutcomeFacts{}
	}
	f := o.facts
	f.AdapterChain = append([]string(nil), f.AdapterChain...)
	f.Candidates = append([]RouteScopedCandidateFact(nil), f.Candidates...)
	return f
}
func (o *RouteScopedUDPOutcome) Association() *RouteScopedUDPAssociation {
	if o == nil {
		return nil
	}
	return o.association
}
func (o *RouteScopedUDPOutcome) ObservationCustody() RouteScopedObservationCustody {
	if o != nil {
		if o.failedSetup != nil {
			return o.failedSetup.actor.observationCustody
		}
		if o.association != nil && o.association.actor != nil {
			return o.association.actor.observationCustody
		}
	}
	return nil
}
func (o *RouteScopedUDPOutcome) Current() bool {
	if o == nil || o.facts.ObservedAtUnixMS < o.facts.StartedAtUnixMS {
		return false
	}
	if failure := o.failedSetup; failure != nil {
		p := failure.actor
		return p.leafInvoked.Load() && p.network == C.UDP && o.facts.Permit == p.execution.facts && o.facts.CandidateIdentity == p.execution.candidateIdentity &&
			o.facts.AttemptID == p.udpAttemptID() && p.current(context.Background(), failure.metadata)
	}
	return o.association != nil && o.association.admitted && o.association.NativeCurrent() &&
		o.facts.Permit == o.association.facts.Permit && o.facts.AttemptID == o.association.facts.AttemptID
}
func (o *RouteScopedUDPOutcome) ConcreteSetupFailure() bool {
	return o != nil && o.failedSetup != nil && o.facts.Kind == "adapter_error" && o.Current()
}
func (o *RouteScopedUDPOutcome) Claim() bool {
	return o.Current() && o.claimed.CompareAndSwap(false, true)
}
func (o *RouteScopedUDPOutcome) MatchedBidirectional() bool {
	return o != nil && o.association != nil && o.matched && o.Current() && o.facts.Kind == "datagram_bidirectional" && o.facts.UploadBytes > 0 && o.facts.DownloadBytes > 0 &&
		o.facts.PeerIP == o.association.peer.Addr().String() && o.facts.PeerPort == o.association.peer.Port()
}

type routeScopedUDPPacketConn struct {
	C.PacketConn
	association          *RouteScopedUDPAssociation
	writeMu              sync.Mutex
	mu                   sync.Mutex
	pendingWrite         time.Time
	firstWrite           time.Time
	firstReply           time.Time
	firstPacketInspected bool
	quicInitialState     string
	sent, received       uint64
	published            bool
	closeOnce            sync.Once
	mappingPin           resolver.FakeIPMappingPin
}

// outcome is called under mu or before the wrapper is shared with the sender.
func (c *routeScopedUDPPacketConn) outcome(kind string, matched bool, up, down uint64) *RouteScopedUDPOutcome {
	return &RouteScopedUDPOutcome{association: c.association, matched: matched,
		facts: RouteScopedUDPOutcomeFacts{RouteScopedUDPAssociationFacts: c.association.Facts(), Kind: kind,
			ObservedAtUnixMS: time.Now().UnixMilli(), UploadBytes: up, DownloadBytes: down,
			FirstReplyElapsedMS: c.firstReplyElapsedMS(), QUICInitialState: c.quicInitialState}}
}
func (c *routeScopedUDPPacketConn) firstReplyElapsedMS() uint32 {
	if c.firstWrite.IsZero() || c.firstReply.IsZero() {
		return 0
	}
	ms := c.firstReply.Sub(c.firstWrite).Milliseconds()
	if ms < 1 {
		return 1 // Reserve zero for an unobserved reply.
	}
	if ms > 120000 {
		return 120000
	}
	return uint32(ms)
}
func (p *routeScopedProxy) publishUDPOutcome(o *RouteScopedUDPOutcome) {
	if o == nil {
		return
	}
	defer func() { _ = recover() }()
	if observer, ok := p.execution.permit.(routeScopedUDPObserver); ok {
		observer.ObserveRouteScopedUDPOutcome(o)
	}
}
func (c *routeScopedUDPPacketConn) matchedLocked() *RouteScopedUDPOutcome {
	if c.published || c.sent == 0 || c.received == 0 {
		return nil
	}
	c.published = true
	outcome := c.outcome("datagram_bidirectional", true, c.sent, c.received)
	c.association.matched.Store(outcome)
	return outcome
}
func (c *routeScopedUDPPacketConn) WriteTo(data []byte, addr net.Addr) (int, error) {
	c.writeMu.Lock()
	defer c.writeMu.Unlock()
	peer, ok := routePacketPeer(addr)
	if !ok || peer != c.association.peer || c.association.closedAt.Load() != 0 {
		return 0, C.ErrScopedExecutionRevoked
	}
	c.mu.Lock()
	if !c.firstPacketInspected {
		info, _ := sniffer.InspectQUICInitial(data)
		c.quicInitialState = info.State
		c.firstPacketInspected = true
	}
	if len(data) > 0 {
		c.pendingWrite = time.Now()
	}
	c.mu.Unlock()
	n, err := c.PacketConn.WriteTo(data, addr)
	c.mu.Lock()
	if err == nil && n == len(data) && n > 0 {
		if c.firstWrite.IsZero() {
			c.firstWrite = c.pendingWrite
		}
		c.sent += uint64(n)
	} else if c.sent == 0 {
		c.received = 0
		c.firstReply = time.Time{}
	}
	c.pendingWrite = time.Time{}
	o := c.matchedLocked()
	c.mu.Unlock()
	c.association.actor.publishUDPOutcome(o)
	return n, err
}
func (c *routeScopedUDPPacketConn) observeReply(n int, addr net.Addr) {
	now := time.Now()
	peer, ok := routePacketPeer(addr)
	if n <= 0 || !ok || peer != c.association.peer {
		return
	}
	c.mu.Lock()
	if c.sent > 0 && !now.Before(c.firstWrite) || !c.pendingWrite.IsZero() && !now.Before(c.pendingWrite) {
		if c.firstReply.IsZero() {
			c.firstReply = now
		}
		c.received += uint64(n)
	}
	o := c.matchedLocked()
	c.mu.Unlock()
	c.association.actor.publishUDPOutcome(o)
}
func (c *routeScopedUDPPacketConn) ReadFrom(data []byte) (int, net.Addr, error) {
	n, peer, err := c.PacketConn.ReadFrom(data)
	if err == nil {
		c.observeReply(n, peer)
	}
	return n, peer, err
}
func (c *routeScopedUDPPacketConn) WaitReadFrom() ([]byte, func(), net.Addr, error) {
	data, put, peer, err := c.PacketConn.WaitReadFrom()
	if err == nil {
		c.observeReply(len(data), peer)
	}
	return data, put, peer, err
}
func (c *routeScopedUDPPacketConn) Close() (err error) {
	c.closeOnce.Do(func() {
		defer func() {
			if c.mappingPin != nil {
				c.mappingPin.Release()
			}
		}()
		err = c.PacketConn.Close()
		c.association.closedAt.Store(time.Now().UnixMilli())
		c.mu.Lock()
		outcome := c.outcome("association_closed", false, 0, 0)
		c.mu.Unlock()
		c.association.actor.publishUDPOutcome(outcome)
	})
	return err
}

func (p *routeScopedProxy) udpAttemptID() string {
	return fmt.Sprintf("native-scoped-udp-v1:%d", p.attemptID.Load())
}

func (p *routeScopedProxy) udpAttemptFacts(bindingOrdinal uint32, started time.Time) RouteScopedUDPAssociationFacts {
	return RouteScopedUDPAssociationFacts{
		Permit: p.execution.facts, Resolution: p.resolution, BindingOrdinal: bindingOrdinal,
		CandidateIdentity: p.execution.candidateIdentity, AttemptID: p.udpAttemptID(),
		StartedAtUnixMS: started.UnixMilli(), Candidates: append([]RouteScopedCandidateFact(nil), p.candidateFacts...),
	}
}

func (p *routeScopedProxy) udpSetupError(m *C.Metadata, started time.Time, err error) *RouteScopedUDPOutcome {
	if errors.Is(err, context.Canceled) || errors.Is(err, context.DeadlineExceeded) ||
		errors.Is(err, C.ErrScopedExecutionRevoked) || errors.Is(err, C.ErrTransferPathChanged) {
		return nil
	}
	binding, ok := LookupRouteAuthorityBinding(p.resolution)
	if !ok {
		return nil
	}
	kind := routeAttemptFailureKind(err)
	if kind != "connection_refused" && kind != "proxy_connect_rejected" {
		kind = "dial_error"
	}
	return &RouteScopedUDPOutcome{
		failedSetup: &routeScopedUDPFailedSetup{actor: p, metadata: m.Clone()},
		facts: RouteScopedUDPOutcomeFacts{RouteScopedUDPAssociationFacts: p.udpAttemptFacts(binding.BindingOrdinal, started),
			Kind: "adapter_error", ErrorKind: kind, ObservedAtUnixMS: time.Now().UnixMilli()},
	}
}

func listenRouteScopedPacket(ctx context.Context, p *routeScopedProxy, m *C.Metadata) (C.PacketConn, *RouteScopedUDPOutcome, error) {
	if p == nil || p.network != C.UDP || !p.allocationCurrent(ctx, m) || m.RouteScopedExecution != p ||
		!p.attemptID.CompareAndSwap(0, routeScopedTCPAttemptSequence.Add(1)) {
		return nil, nil, C.ErrScopedExecutionRevoked
	}
	ctx = C.WithScopedExecutionGuard(ctx, p)
	if !p.touchRoot(ctx, m) {
		return nil, nil, C.ErrScopedExecutionRevoked
	}
	started := time.Now()
	pc, err := p.entry.ListenPacketContext(ctx, m)
	current := p.leafInvoked.Load() && p.allocationCurrent(ctx, m) && ctx.Err() == nil
	if err != nil || pc == nil || !current {
		if pc != nil {
			_ = pc.Close()
			return nil, nil, errors.Join(errRouteScopedUDPReturnedConnection, err, C.ErrScopedExecutionRevoked)
		}
		if err != nil {
			if current {
				return nil, p.udpSetupError(m, started, err), err
			}
			return nil, nil, err
		}
		return nil, nil, C.ErrScopedExecutionRevoked
	}
	if p.entry != p.execution.candidateRoot {
		pc.AppendToChains(p.execution.candidateRoot)
	}
	peer := m.AddrPort()
	if !peer.IsValid() || peer.Addr().Zone() != "" || !peer.Addr().IsGlobalUnicast() || peer.Addr().IsPrivate() || peer.Addr().IsLoopback() || peer.Addr().IsLinkLocalUnicast() {
		_ = pc.Close()
		return nil, nil, errors.Join(errRouteScopedUDPReturnedConnection, C.ErrScopedExecutionRevoked)
	}
	binding, ok := LookupRouteAuthorityBinding(p.resolution)
	if !ok {
		_ = pc.Close()
		return nil, nil, errors.Join(errRouteScopedUDPReturnedConnection, C.ErrScopedExecutionRevoked)
	}
	facts := p.udpAttemptFacts(binding.BindingOrdinal, started)
	facts.AdapterChain = append([]string(nil), pc.Chains()...)
	facts.RequestedAddress, facts.PeerIP, facts.PeerPort = peer.Addr().String(), peer.Addr().String(), peer.Port()
	a := &RouteScopedUDPAssociation{actor: p, metadata: m.Clone(), peer: peer, facts: facts}
	if observer, ok := p.execution.permit.(routeScopedUDPObserver); ok && a.NativeCurrent() {
		a.admitted = observer.AdmitRouteScopedUDPAssociation(a)
	}
	result := &routeScopedUDPPacketConn{PacketConn: pc, association: a}
	p.publishUDPOutcome(result.outcome("datagram_association_created", false, 0, 0))
	return result, nil, nil
}

func PrepareRouteScopedUDPSequence(ctx context.Context, ordered []*RouteScopedSelection) *RouteScopedSelection {
	if len(ordered) == 0 || len(ordered) > MaxRouteScopedUDPAttempts {
		return nil
	}
	for _, s := range ordered {
		if s == nil || s.actor == nil || s.actor.network != C.UDP || s.trial != nil {
			return nil
		}
	}
	// The shared pure occurrence/permit/set validator performs no TCP I/O.
	return PrepareRouteScopedTCPSequence(ctx, ordered)
}

func listenRouteScopedPacketSequence(ctx context.Context, p *routeScopedProxy, m *C.Metadata) (C.PacketConn, error) {
	if ctx == nil || m == nil || p == nil || p.network != C.UDP || m.RouteScopedExecution != p {
		return nil, C.ErrScopedExecutionRevoked
	}
	actors := append([]*routeScopedProxy{p}, p.fallbacks...)
	if len(actors) > MaxRouteScopedUDPAttempts {
		return nil, C.ErrScopedExecutionRevoked
	}
	// Publish only after the already chosen setup sequence settles. Control
	// ingestion can then inform later associations without interrupting this one.
	var failures [MaxRouteScopedUDPAttempts]*RouteScopedUDPOutcome
	defer func() {
		for i, failure := range failures {
			if failure != nil {
				actors[i].publishUDPOutcome(failure)
			}
		}
	}()
	var last error
	for index, actor := range actors {
		if actor == nil || ctx.Err() != nil || !sameScopedPermit(actor.execution.permit, p.execution.permit) || actor.resolution != p.resolution {
			return nil, C.ErrScopedExecutionRevoked
		}
		attemptMetadata := m.Clone()
		attemptMetadata.RouteScopedExecution = actor
		attemptCtx, cancel := context.WithTimeout(ctx, 2*time.Second)
		pc, failure, err := listenRouteScopedPacket(attemptCtx, actor, attemptMetadata)
		cancel()
		failures[index] = failure
		if pc != nil {
			*m = *attemptMetadata
			return pc, err
		}
		logRouteScopedUDPSetupFailure("candidate_setup", index+1, err)
		if errors.Is(err, C.ErrScopedExecutionRevoked) || errors.Is(err, errRouteScopedUDPReturnedConnection) || ctx.Err() != nil {
			return nil, err
		}
		last = err
	}
	return nil, last
}

// Same Core decision ticket, never a UDP transfer trial or data replay.
// Each ordered actor is independently qualified before association allocation.
func BindRouteScopedUDPSelectionTicket(ctx context.Context, s *RouteScopedSelection, ticket RouteScopedTCPSelectionTicket) bool {
	if ctx == nil || ctx.Err() != nil || s == nil || s.actor == nil || s.actor.network != C.UDP ||
		s.trial != nil || !s.NativeAdmissionCurrentWithContext(ctx) || s.actor.selectionTicket != nil ||
		ticket == nil || !routeScopedSelectionTicketCurrentWithContext(ctx, ticket) {
		return false
	}
	all := append([]*RouteScopedSelection{s}, s.sequence...)
	for _, actor := range all {
		if actor == nil || actor.actor == nil || actor.actor.network != C.UDP || actor.trial != nil ||
			!actor.NativeAdmissionCurrentWithContext(ctx) || actor.occurrence != s.occurrence || actor.actor.selectionTicket != nil ||
			!sameScopedPermit(actor.actor.execution.permit, s.actor.execution.permit) {
			return false
		}
	}
	for _, actor := range all {
		actor.actor.selectionTicket = ticket
	}
	return true
}
