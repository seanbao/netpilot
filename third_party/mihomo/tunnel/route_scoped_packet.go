package tunnel

import (
	"context"
	"errors"
	"fmt"
	"net/netip"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"github.com/metacubex/mihomo/common/ruleauthority"
	"github.com/metacubex/mihomo/common/transportstats"
	"github.com/metacubex/mihomo/component/nat"
	"github.com/metacubex/mihomo/component/resolver"
	"github.com/metacubex/mihomo/component/sniffer"
	C "github.com/metacubex/mihomo/constant"
	"github.com/metacubex/mihomo/log"
	"github.com/metacubex/mihomo/transport/socks5"
	"github.com/metacubex/mihomo/tunnel/statistic"
)

const MaxRouteScopedUDPAssociations = 1024
const MaxRouteScopedUDPAttempts = 3

var errRouteScopedUDPReturnedConnection = errors.New("scoped UDP adapter already returned an association; retry forbidden")
var errRouteScopedUDPAttemptBudget = errors.New("scoped UDP association setup budget exhausted")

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
	connection  atomic.Pointer[routeScopedUDPPacketConn]
	association atomic.Pointer[RouteScopedUDPAssociation]
	mapping     resolver.FakeIPMappingObservation
	lookupPin   resolver.FakeIPMappingPin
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

type routeScopedInitialKey struct{}

// Pass only the verified form of a fresh Initial to the synchronous
// selector. Retain neither the bytes nor any connection IDs. This hint
// never authorizes a retry: the actual writer rechecks each datagram.
func freshScopedQUICInitial(data []byte) string {
	if len(data) < 1200 || len(data) > maxQUICInitialBufferBytes || data[0]&0xc0 != 0xc0 {
		return ""
	}
	info, ok := sniffer.ClassifyQUICInitialForFallback(data)
	if !ok || !info.StartsClientHello || !info.InitialOnly || info.CoalescedZeroRTT {
		return ""
	}
	return info.State
}

func (r RouteResolution) ScopedQUICInitial() string {
	if !r.ScopedUDPAssociationLane() || r.nativeRuleContext.validation == nil {
		return ""
	}
	state, _ := r.nativeRuleContext.validation.Value(routeScopedInitialKey{}).(string)
	return state
}

var routeScopedUDPAssociations = struct {
	sync.Mutex
	entries  map[routeScopedUDPSlot]*routeScopedUDPEntry
	bySource map[string]int // live enhanced actors only
}{entries: make(map[routeScopedUDPSlot]*routeScopedUDPEntry), bySource: make(map[string]int)}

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
// socket after the pre-handshake Initial window and never rerank.
func handleRouteScopedUDPPacket(packet C.PacketAdapter, slot routeScopedUDPSlot, needsSniff, scopeAllowed bool) bool {
	routeScopedUDPAssociations.Lock()
	entry := routeScopedUDPAssociations.entries[slot]
	protectedSource := routeScopedUDPAssociations.bySource[slot.source] > 0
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
	// Protect the same mapping across lookup, selection and socket
	// setup. This is address custody only. An original rule, rejection,
	// lost slot or declined grant immediately gives it back.
	var mapping resolver.FakeIPMappingObservation
	var lookupPin resolver.FakeIPMappingPin
	ip := packet.Metadata().DstIP
	mappingRequired := ip.IsValid() && resolver.IsFakeIP(ip)
	if mappingRequired && scopeAllowed {
		mapping, lookupPin = resolver.LookupFakeIPForUDP(ip)
		if lookupPin != nil {
			defer func() {
				if lookupPin != nil {
					lookupPin.Release()
				}
			}()
		}
	}
	m := packet.Metadata().Clone()
	if err := preHandleMetadata(m); err != nil {
		return false
	}
	ctx := context.Background()
	if scopeAllowed {
		ctx = context.WithValue(ctx, routeScopedUDPSelectionContextKey{}, true)
		if !needsSniff && (!mappingRequired || mapping != nil) {
			if state := freshScopedQUICInitial(packet.Data()); state != "" {
				ctx = context.WithValue(ctx, routeScopedInitialKey{}, state)
			}
		}
	}
	proxy, rule, err := resolveMetadataContext(ctx, m)
	if err != nil || proxy == nil {
		return false
	}
	actor, scoped := proxy.(*routeScopedProxy)
	if scoped {
		// A drop or a concurrent winner for this slot never reaches run.
		defer func() { actor.discardUnstartedSelection() }()
	}
	if proxy.Type() == C.Reject || proxy.Type() == C.RejectDrop {
		packet.Drop()
		return true // An original hard rejection cannot borrow an older source pc.
	}
	if needsSniff {
		return false // A known original REJECT has been checked; sniff in the native lane.
	}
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
	if scoped && mappingRequired && (mapping == nil || mapping.IP() != ip || !mapping.Current() || !sameRouteTargetHost(mapping.Host(), slot.host) || !sameRouteTargetHost(mapping.Host(), m.RouteTargetIdentity().Host)) {
		packet.Drop()
		return true
	}
	entry = &routeScopedUDPEntry{slot: slot, sender: newPacketSender(), metadata: m, actor: actor}
	if !scoped {
		entry.original = proxy
	} else {
		entry.mapping, entry.lookupPin = mapping, lookupPin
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
	if scoped {
		lookupPin = nil
	}
	actor = nil // The retained entry now owns the decision.
	go entry.run(packet, rule)
	entry.sender.Send(packet)
	return true
}

// Constant-size registry bookkeeping only. The caller has already obtained a
// real synchronous selected actor; this function does not create permission.
func retainRouteScopedUDPEntry(e *routeScopedUDPEntry) (*routeScopedUDPEntry, bool) {
	routeScopedUDPAssociations.Lock()
	defer routeScopedUDPAssociations.Unlock()
	if prior := routeScopedUDPAssociations.entries[e.slot]; prior != nil {
		return prior, false
	}
	if len(routeScopedUDPAssociations.entries) >= MaxRouteScopedUDPAssociations {
		return nil, false
	}
	routeScopedUDPAssociations.entries[e.slot] = e
	if e.actor != nil {
		routeScopedUDPAssociations.bySource[e.slot.source]++
	}
	return e, true
}

func (e *routeScopedUDPEntry) remove() {
	routeScopedUDPAssociations.Lock()
	defer routeScopedUDPAssociations.Unlock()
	e.removeLocked()
}

func (e *routeScopedUDPEntry) removeLocked() {
	e.closed.Store(true)
	if routeScopedUDPAssociations.entries[e.slot] != e {
		return
	}
	delete(routeScopedUDPAssociations.entries, e.slot)
	if e.actor != nil {
		counts := routeScopedUDPAssociations.bySource
		counts[e.slot.source]--
		if counts[e.slot.source] == 0 {
			delete(counts, e.slot.source)
		}
	}
}

// CloseRouteScopedUDPAssociations closes logical associations, including those
// whose previous egress tracker has been retired while a retry is dialing.
func CloseRouteScopedUDPAssociations() {
	routeScopedUDPAssociations.Lock()
	entries := make([]*routeScopedUDPEntry, 0, len(routeScopedUDPAssociations.entries))
	for _, e := range routeScopedUDPAssociations.entries {
		if e.actor != nil {
			e.removeLocked()
			entries = append(entries, e)
		}
	}
	routeScopedUDPAssociations.Unlock()

	// Cancel all dials before closing any socket, which may block.
	for _, e := range entries {
		e.sender.Close()
		if conn := e.connection.Load(); conn != nil {
			conn.cancel()
		}
	}
	for _, e := range entries {
		if conn := e.connection.Load(); conn != nil {
			_ = conn.Close()
		}
	}
}

func (e *routeScopedUDPEntry) accepts(packet C.PacketAdapter) bool {
	slot, ok := routeScopedUDPPacketSlot(packet)
	return e != nil && !e.closed.Load() && ok && slot == e.slot
}

func (e *routeScopedUDPEntry) run(first C.PacketAdapter, rule C.Rule) {
	ctx, cancel := context.WithTimeout(e.sender.ctx, C.DefaultUDPTimeout)
	defer cancel()
	generation := statistic.UnderlayGeneration()
	m := e.metadata.Pure()
	pin := e.lookupPin
	e.lookupPin = nil
	started, transferred := false, false
	defer func() {
		if !transferred {
			if started {
				e.actor.discardPendingSelection()
			} else {
				e.actor.discardUnstartedSelection()
			}
			if pin != nil {
				pin.Release()
			}
		}
	}()
	var raw C.PacketConn
	var err error
	var mapped *routeScopedUDPMappedTarget
	if e.actor != nil {
		if e.mapping != nil {
			if pin == nil {
				pin, err = e.mapping.AcquirePin()
			} else if !e.mapping.Current() {
				err = resolver.ErrFakeIPMappingCustody
			}
			if err != nil || pin == nil {
				e.remove()
				e.sender.Close()
				logRouteScopedUDPSetupFailure("mapping_pin", 0, err)
				return
			}
		}
		// Keep the unresolved query only for a pinned, authoritative
		// mapping. An explicit destination or a resolved rule is fixed.
		if pin != nil && len(e.actor.fallbacks) > 0 && m.DNSMode == C.DNSFakeIP && !m.DstIP.IsValid() {
			mapped = &routeScopedUDPMappedTarget{query: m.Clone(), source: e.mapping}
		}
		started = true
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
	cancel()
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
	var pc C.PacketConn
	if ok {
		conn.mu.Lock()
		conn.mappingPin, conn.mapped = pin, mapped
		transferred = true
		e.connection.Store(conn)
		if e.closed.Load() {
			conn.mu.Unlock()
			_ = conn.Close()
			e.remove()
			return
		}
		conn.track = func(attempt *routeScopedUDPAttempt) bool {
			association := attempt.association
			metadata := e.metadata.Clone()
			// The tracker's peer is the current socket's destination, while
			// the sender still owns its one ingress NAT mapping.
			metadata.DstIP = association.metadata.DstIP
			metadata.UnderlayGeneration = association.metadata.UnderlayGeneration
			recordObservedRouteSource(metadata, attempt.raw.Chains(), association.actor, association.actor != e.actor)
			tracker := statistic.NewScopedUDPTracker(attempt.raw, conn, statistic.DefaultManager, metadata, rule)
			if tracker == nil {
				return false
			}
			attempt.io, attempt.tracker = tracker, tracker
			e.association.Store(association)
			return true
		}
		published := conn.track(conn.active)
		conn.mu.Unlock()
		if !published {
			_ = conn.Close()
			e.remove()
			e.sender.Close()
			return
		}
		pc = conn
	} else {
		recordObservedRouteSource(e.metadata, raw.Chains(), nil, false)
		metadata := e.metadata.Clone()
		metadata.UnderlayGeneration = generation
		tracked := statistic.NewUDPTracker(raw, statistic.DefaultManager, metadata, rule, 0, 0, true)
		if tracked == nil {
			e.remove()
			e.sender.Close()
			return
		}
		pc = tracked
	}
	logMetadata(e.metadata, rule, raw)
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
	timedOut atomic.Pointer[RouteScopedUDPOutcome]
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

// QUICInitialTimeoutOutcome retains the exact closed pre-handshake attempt for
// the same bounded observer retry lane as a matching reply.
func (a *RouteScopedUDPAssociation) QUICInitialTimeoutOutcome() *RouteScopedUDPOutcome {
	if a == nil {
		return nil
	}
	return a.timedOut.Load()
}
func (a *RouteScopedUDPAssociation) NativeCurrent() bool {
	return a.nativeCurrent(context.Background())
}

func (a *RouteScopedUDPAssociation) nativeCurrent(ctx context.Context) bool {
	if ctx == nil || ctx.Err() != nil || a == nil || a.actor == nil || a.actor.execution == nil || !a.actor.leafInvoked.Load() ||
		a.actor.network != C.UDP || !a.actor.matchesMetadata(a.metadata) || !a.peer.IsValid() {
		return false
	}
	ctx, cancel := context.WithTimeout(ctx, MaxRouteScopedValidationDuration)
	defer cancel()
	return a.actor.execution.observationChainsCurrent(ctx)
}

// Completed passive packet counters, copied by value across the observation boundary.
type RouteScopedUDPWindow struct {
	Sequence                                                   int64
	StartedUnixNS                                              int64
	Elapsed                                                    time.Duration
	UploadBytes, DownloadBytes, UploadPackets, DownloadPackets uint64
}

type RouteScopedUDPOutcomeFacts struct {
	RouteScopedUDPAssociationFacts
	Kind, ErrorKind            string
	ObservedAtUnixMS           int64
	UploadBytes, DownloadBytes uint64
	FirstReplyElapsedMS        uint32
	QUICInitialState           string
	QUICInitialFallbackUsed    bool
	QUICInitialAttemptCount    uint32
}

type routeScopedUDPFailedSetup struct {
	actor    *routeScopedProxy
	metadata *C.Metadata
}

// Bidirectional receipts require a real full write and matching pre-DNAT
// read. Setup failures have their own custody and never own an association.
type RouteScopedUDPOutcome struct {
	transport   transportstats.Sample
	association *RouteScopedUDPAssociation
	failedSetup *routeScopedUDPFailedSetup
	facts       RouteScopedUDPOutcomeFacts
	windows     []RouteScopedUDPWindow
	matched     bool
	claimed     atomic.Bool
	progress    *scopedQUICProgress
}

// QUICProgress retains only detached timing evidence, never the packet,
// association, permission or socket. The first value is zero until a short
// exchange. The second is the time of a repeated wait, cleared by delivery.
// The last value only confirms enough downstream bytes to stop watching.
func (o *RouteScopedUDPOutcome) QUICProgress() func() (waitMS uint32, waitingSinceUnixMS int64, delivered bool) {
	if o == nil || o.progress == nil || o.association == nil || o.association.MatchedOutcome() != o {
		return nil
	}
	return o.progress.snapshot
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
func (a *RouteScopedUDPAssociation) SelectionTicket() RouteScopedTCPSelectionTicket {
	if a == nil || a.actor == nil {
		return nil
	}
	return a.actor.selectionTicket
}

// The snapshot belongs to the physical socket that produced the original
// exchange. Reading it cannot mutate its slots or claim another association.
func (o *RouteScopedUDPOutcome) EstablishedWindows() []RouteScopedUDPWindow {
	if o == nil || o.association == nil || o.facts.Kind != "datagram_windows" || !o.Current() ||
		!o.association.MatchedOutcome().MatchedBidirectional() {
		return nil
	}
	return append([]RouteScopedUDPWindow(nil), o.windows...)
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
	return o.CurrentForLearning(context.Background())
}

// Setup failures retain the original actor. Only the asynchronous learning
// consumer supplies a bounded wait context for that actor's source locks.
func (o *RouteScopedUDPOutcome) CurrentForLearning(ctx context.Context) bool {
	if ctx == nil || ctx.Err() != nil || o == nil || o.facts.ObservedAtUnixMS < o.facts.StartedAtUnixMS {
		return false
	}
	if failure := o.failedSetup; failure != nil {
		p := failure.actor
		return p.leafInvoked.Load() && p.network == C.UDP && o.facts.Permit == p.execution.facts && o.facts.CandidateIdentity == p.execution.candidateIdentity &&
			o.facts.AttemptID == p.udpAttemptID() && p.currentWithSourceBudget(ctx, failure.metadata, nil, nil, scopedBoundedSourceCheck(ctx))
	}
	return o.association != nil && o.association.admitted && o.association.nativeCurrent(ctx) &&
		o.facts.Permit == o.association.facts.Permit && o.facts.AttemptID == o.association.facts.AttemptID && ctx.Err() == nil
}
func (o *RouteScopedUDPOutcome) ConcreteSetupFailure() bool {
	return o.ConcreteSetupFailureForLearning(context.Background())
}
func (o *RouteScopedUDPOutcome) ConcreteSetupFailureForLearning(ctx context.Context) bool {
	return o != nil && o.failedSetup != nil && o.facts.Kind == "adapter_error" && o.CurrentForLearning(ctx)
}
func (o *RouteScopedUDPOutcome) Claim() bool {
	return o.Current() && o.claimed.CompareAndSwap(false, true)
}
func (o *RouteScopedUDPOutcome) MatchedBidirectional() bool {
	return o.MatchedBidirectionalForLearning(context.Background())
}
func (o *RouteScopedUDPOutcome) MatchedBidirectionalForLearning(ctx context.Context) bool {
	return o != nil && o.association != nil && o.matched && o.CurrentForLearning(ctx) && o.facts.Kind == "datagram_bidirectional" && o.facts.UploadBytes > 0 && o.facts.DownloadBytes > 0 &&
		o.facts.PeerIP == o.association.peer.Addr().String() && o.facts.PeerPort == o.association.peer.Port()
}

func (o *RouteScopedUDPOutcome) VerifiedQUICInitialTimeout() bool {
	return o.VerifiedQUICInitialTimeoutForLearning(context.Background())
}
func (o *RouteScopedUDPOutcome) VerifiedQUICInitialTimeoutForLearning(ctx context.Context) bool {
	return o != nil && o.association != nil && o.association.QUICInitialTimeoutOutcome() == o && o.CurrentForLearning(ctx)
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
	if preDialFailure(err) || errors.Is(err, context.Canceled) || errors.Is(err, context.DeadlineExceeded) ||
		errors.Is(err, C.ErrScopedExecutionRevoked) || errors.Is(err, C.ErrTransferPathChanged) {
		return nil
	}
	binding, ok := LookupRouteAuthorityBinding(p.resolution)
	if !ok {
		return nil
	}
	kind := routeAttemptFailureKind(err)
	switch {
	case errors.Is(err, errRouteScopedUDPAttemptBudget), kind == "timeout":
		kind = "dial_timeout"
	case errors.Is(err, socks5.ErrNetworkUnreachable), errors.Is(err, socks5.ErrHostUnreachable):
		kind = "network_unreachable"
	case kind == "connection_refused", kind == "proxy_connect_rejected", kind == "network_unreachable", kind == "connection_reset":
	default:
		kind = "dial_error"
	}
	return &RouteScopedUDPOutcome{
		failedSetup: &routeScopedUDPFailedSetup{actor: p, metadata: m.Clone()},
		facts: RouteScopedUDPOutcomeFacts{RouteScopedUDPAssociationFacts: p.udpAttemptFacts(binding.BindingOrdinal, started),
			Kind: "adapter_error", ErrorKind: kind, ObservedAtUnixMS: time.Now().UnixMilli()},
	}
}

func listenRouteScopedPacket(parent context.Context, p *routeScopedProxy, m *C.Metadata) (*routeScopedUDPAttempt, *RouteScopedUDPOutcome, error) {
	ctx, cancel := context.WithTimeoutCause(parent, 2*time.Second, errRouteScopedUDPAttemptBudget)
	defer cancel()
	if p == nil || p.network != C.UDP || !p.allocationCurrent(ctx, m) || m.RouteScopedExecution != p ||
		!p.attemptID.CompareAndSwap(0, routeScopedTCPAttemptSequence.Add(1)) {
		return nil, nil, C.ErrScopedExecutionRevoked
	}
	ctx = C.WithScopedExecutionGuard(ctx, p)
	if !p.touchRootAfterAdmission(ctx, m) {
		return nil, nil, C.ErrScopedExecutionRevoked
	}
	generation := statistic.UnderlayGeneration()
	started := time.Now()
	pc, err := p.entry.ListenPacketContext(p.meterContext(ctx), m)
	current := p.leafInvoked.Load() && p.allocationCurrent(ctx, m) && ctx.Err() == nil
	if err != nil || pc == nil || !current {
		if pc != nil {
			_ = pc.Close()
			return nil, nil, errors.Join(errRouteScopedUDPReturnedConnection, err, C.ErrScopedExecutionRevoked)
		}
		if err != nil {
			// An expired candidate cannot authorize evidence itself. Check
			// the original caller and scope before attributing a setup timeout.
			if context.Cause(ctx) == errRouteScopedUDPAttemptBudget && !preDialFailure(err) && !errors.Is(err, C.ErrTransferPathChanged) &&
				p.leafInvoked.Load() && p.allocationCurrent(parent, m) {
				return nil, p.udpSetupError(m, started, errRouteScopedUDPAttemptBudget), err
			}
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
	a.metadata.UnderlayGeneration = generation
	if observer, ok := p.execution.permit.(routeScopedUDPObserver); ok && a.NativeCurrent() {
		a.admitted = observer.AdmitRouteScopedUDPAssociation(a)
	}
	attempt := &routeScopedUDPAttempt{raw: pc, io: pc, association: a, samplingStopped: true}
	if a.admitted {
		attempt.meter = p.link.Promote()
	}
	if observer, ok := p.execution.permit.(interface {
		RouteScopedUDPSamplingControl(*RouteScopedUDPAssociation) func() bool
	}); ok && a.admitted {
		attempt.samplingControl = observer.RouteScopedUDPSamplingControl(a)
		attempt.samplingStopped = attempt.samplingControl == nil
	}
	return attempt, nil, nil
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
	sequence := routeScopedUDPDialSequence{actors: actors}
	attempt, err := sequence.listen(ctx, m, 0)
	if attempt == nil {
		return nil, err
	}
	*m = *attempt.association.metadata.Clone()
	connCtx, cancel := context.WithCancel(context.Background())
	conn := &routeScopedUDPPacketConn{
		active: attempt, peer: attempt.association.peer, attemptLimit: uint32(len(actors)),
		ctx: connCtx, cancel: cancel, timeout: routeScopedQUICInitialTimeout(),
		dialNext: func(ctx context.Context, prior *routeScopedUDPAttempt, query *C.Metadata) (*routeScopedUDPAttempt, error) {
			return sequence.listen(ctx, query, int(prior.ordinal))
		},
	}
	if attempt.ordinal == 1 && len(actors) > 1 && conn.timeout == defaultRouteScopedQUICInitialTimeout {
		if ticket := attempt.association.SelectionTicket(); isRouteScopedCoreTicket(ticket) {
			first, second := actors[0].execution.candidateIdentity, actors[1].execution.candidateIdentity
			var wait time.Duration
			if source, ok := ticket.(interface {
				QUICChallengerWait(string, string) time.Duration
			}); ok {
				wait = source.QUICChallengerWait(first, second)
			}
			if source, ok := ticket.(interface {
				QUICConfirmedWait(string, string, string) time.Duration
			}); ok && wait == 0 {
				wait = source.QUICConfirmedWait(first, second, conn.peer.Addr().String())
			}
			if wait >= 450*time.Millisecond && wait < conn.timeout {
				conn.challengerWait = wait
			}
		}
	}
	attempt.publish(attempt.outcome("datagram_association_created", "", 0, 0))
	return conn, nil
}

type routeScopedUDPDialSequence struct {
	actors []*routeScopedProxy
}

func (s routeScopedUDPDialSequence) listen(ctx context.Context, m *C.Metadata, from int) (*routeScopedUDPAttempt, error) {
	last := C.ErrScopedExecutionRevoked
	p := s.actors[0]
	for index := from; index < len(s.actors); index++ {
		actor := s.actors[index]
		if actor == nil || ctx.Err() != nil || !sameScopedPermit(actor.execution.permit, p.execution.permit) || actor.resolution != p.resolution {
			return nil, C.ErrScopedExecutionRevoked
		}
		attemptMetadata := m.Clone()
		attemptMetadata.RouteScopedExecution = actor
		attempt, failure, err := listenRouteScopedPacket(ctx, actor, attemptMetadata)
		// The receipt expires 500 ms from the actual failure, while the
		// next authorized setup alone can take two seconds. Hand the
		// original receipt to the asynchronous consumer before proceeding.
		// The native permit, chain and original ticket remain authoritative
		// for each successor. No data or dial is repeated here.
		if failure != nil {
			actor.publishUDPOutcome(failure)
		}
		if attempt != nil {
			attempt.ordinal = uint32(index + 1)
			return attempt, nil
		}
		logRouteScopedUDPSetupFailure("candidate_setup", index+1, err)
		if errors.Is(err, C.ErrTransferPathChanged) || errors.Is(err, errRouteScopedUDPReturnedConnection) || ctx.Err() != nil {
			return nil, err
		}
		last = err
	}
	return nil, last
}

// All ordered actors share the same Core decision ticket and are independently
// qualified before association allocation.
func BindRouteScopedUDPSelectionTicket(ctx context.Context, s *RouteScopedSelection, ticket RouteScopedTCPSelectionTicket) bool {
	return bindRouteScopedSelectionTicket(ctx, s, ticket, C.UDP)
}

func BindRankedRouteScopedUDPSelection(ctx context.Context, s *RouteScopedSelection, ticket RouteScopedTCPSelectionTicket, rankBasis string) bool {
	if !BindRouteScopedUDPSelectionTicket(ctx, s, ticket) {
		return false
	}
	// Preserve the primary's display reason while the occurrence is still
	// private. A later socket has its own actor and is reported as fallback.
	// A label cannot qualify, reorder or veto a datagram association.
	if rankBasis != "" && len(rankBasis) <= 128 {
		s.actor.selectionFacts.RankBasis = rankBasis
		s.actor.selectionFacts.RankSelectedCandidateIdentity = s.actor.execution.candidateIdentity
		s.actor.attemptLane = "rank_selected"
	}
	return true
}
