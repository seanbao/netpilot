package tunnel

import (
	"context"
	"errors"
	"fmt"
	"net"
	"net/netip"
	"path/filepath"
	"runtime"
	"sort"
	"strings"
	"sync"
	"time"

	"github.com/metacubex/mihomo/common/atomic"
	"github.com/metacubex/mihomo/common/dnspublication"
	N "github.com/metacubex/mihomo/common/net"
	"github.com/metacubex/mihomo/common/ruleauthority"
	"github.com/metacubex/mihomo/common/utils"
	"github.com/metacubex/mihomo/component/loopback"
	"github.com/metacubex/mihomo/component/nat"
	"github.com/metacubex/mihomo/component/process"
	"github.com/metacubex/mihomo/component/proxydialer"
	"github.com/metacubex/mihomo/component/resolver"
	"github.com/metacubex/mihomo/component/slowdown"
	"github.com/metacubex/mihomo/component/sniffer"
	C "github.com/metacubex/mihomo/constant"
	"github.com/metacubex/mihomo/constant/features"
	P "github.com/metacubex/mihomo/constant/provider"
	icontext "github.com/metacubex/mihomo/context"
	"github.com/metacubex/mihomo/log"
	"github.com/metacubex/mihomo/tunnel/statistic"

	"golang.org/x/exp/slices"
)

const (
	queueCapacity  = 64  // chan capacity tcpQueue and udpQueue
	senderCapacity = 128 // chan capacity of PacketSender
)

var (
	status        = atomic.NewInt32Enum(Suspend)
	udpInit       sync.Once
	udpQueues     []chan C.PacketAdapter
	natTable      = nat.New()
	rules         []C.Rule
	listeners     = make(map[string]C.InboundListener)
	subRules      map[string][]C.Rule
	proxies       = make(map[string]C.Proxy)
	providers     map[string]P.ProxyProvider
	ruleProviders map[string]P.RuleProvider
	configMux     sync.RWMutex

	// for compatibility, lazy init
	tcpQueue  chan C.ConnContext
	tcpInOnce sync.Once
	udpQueue  chan C.PacketAdapter
	udpInOnce sync.Once

	// Outbound Rule
	mode = atomic.NewInt32Enum(Rule)

	// default timeout for UDP session
	udpTimeout = 60 * time.Second

	findProcessMode = atomic.NewInt32Enum(process.FindProcessStrict)

	snifferDispatcher *sniffer.Dispatcher
	sniffingEnable    = false

	ruleUpdateCallback = utils.NewCallback[P.RuleProvider]()
)

type tunnel struct{}

var Tunnel = tunnel{}
var _ C.Tunnel = Tunnel
var _ P.Tunnel = Tunnel
var _ proxydialer.Tunnel = Tunnel

func (t tunnel) HandleTCPConn(conn net.Conn, metadata *C.Metadata) {
	t.HandleTCPConnContext(context.Background(), conn, metadata)
}

// Callers that already own cancellation keep that exact source through route
// validation and dialing. The short validation child never owns this parent.
func (t tunnel) HandleTCPConnContext(ctx context.Context, conn net.Conn, metadata *C.Metadata) {
	connCtx := icontext.NewConnContext(conn, metadata)
	handleTCPConnWithContext(ctx, connCtx)
}

func initUDP() {
	numUDPWorkers := 4
	if num := runtime.GOMAXPROCS(0); num > numUDPWorkers {
		numUDPWorkers = num
	}

	udpQueues = make([]chan C.PacketAdapter, numUDPWorkers)
	for i := 0; i < numUDPWorkers; i++ {
		queue := make(chan C.PacketAdapter, queueCapacity)
		udpQueues[i] = queue
		go processUDP(queue)
	}
}

func (t tunnel) HandleUDPPacket(packet C.UDPPacket, metadata *C.Metadata) {
	udpInit.Do(initUDP)

	packetAdapter := C.NewPacketAdapter(packet, metadata)
	if metadata.Type == C.TUN && androidOwnerRulesEnabled.Load() {
		fixMetadata(metadata)
		// Sample each packet before it can wait in a UDP worker queue.
		bound, ok := bindAndroidOwnerPacket(packetAdapter)
		if !ok {
			packetAdapter.Drop()
			return
		}
		packetAdapter = bound
	}
	enqueueUDPPacket(packetAdapter)
}

func enqueueUDPPacket(packetAdapter C.PacketAdapter) {
	key := packetAdapter.Key()

	hash := utils.MapHash(key)
	queueNo := uint(hash) % uint(len(udpQueues))

	select {
	case udpQueues[queueNo] <- packetAdapter:
	default:
		packetAdapter.Drop()
	}
}

func (t tunnel) NatTable() C.NatTable {
	return natTable
}

func (t tunnel) Proxies() map[string]C.Proxy {
	return Proxies()
}

func (t tunnel) Providers() map[string]P.ProxyProvider {
	return Providers()
}

func (t tunnel) RuleProviders() map[string]P.RuleProvider {
	return RuleProviders()
}

func (t tunnel) RuleUpdateCallback() *utils.Callback[P.RuleProvider] {
	return ruleUpdateCallback
}

func OnSuspend() {
	status.Store(Suspend)
}

func OnInnerLoading() {
	status.Store(Inner)
}

func OnRunning() {
	status.Store(Running)
}

func Status() TunnelStatus {
	return status.Load()
}

func SetSniffing(b bool) {
	configMux.Lock()
	defer configMux.Unlock()
	if snifferDispatcher.Enable() {
		sniffingEnable = b
	}
}

func IsSniffing() bool {
	return activeSniffer() != nil
}

func activeSniffer() *sniffer.Dispatcher {
	configMux.RLock()
	defer configMux.RUnlock()
	if sniffingEnable && snifferDispatcher.Enable() {
		return snifferDispatcher
	}
	return nil
}

// TCPIn return fan-in queue
// Deprecated: using Tunnel instead
func TCPIn() chan<- C.ConnContext {
	tcpInOnce.Do(func() {
		tcpQueue = make(chan C.ConnContext, queueCapacity)
		go func() {
			for connCtx := range tcpQueue {
				go handleTCPConn(connCtx)
			}
		}()
	})
	return tcpQueue
}

// UDPIn return fan-in udp queue
// Deprecated: using Tunnel instead
func UDPIn() chan<- C.PacketAdapter {
	udpInOnce.Do(func() {
		udpQueue = make(chan C.PacketAdapter, queueCapacity)
		go func() {
			for packet := range udpQueue {
				Tunnel.HandleUDPPacket(packet, packet.Metadata())
			}
		}()
	})
	return udpQueue
}

// NatTable return nat table
func NatTable() C.NatTable {
	return natTable
}

// Rules return all rules
func Rules() []C.Rule {
	configMux.RLock()
	defer configMux.RUnlock()
	return rules
}

func Listeners() map[string]C.InboundListener {
	configMux.RLock()
	defer configMux.RUnlock()
	return listeners
}

// UpdateRules handle update rules
func UpdateRules(newRules []C.Rule, newSubRule map[string][]C.Rule, rp map[string]P.RuleProvider) {
	ruleauthority.ControlWriter.Lock()
	defer ruleauthority.ControlWriter.Unlock()
	UpdateRulesLocked(newRules, newSubRule, rp)
}

// UpdateRulesLocked is the configuration composite's actual table admission.
// The caller must hold ruleauthority.ControlWriter.
func UpdateRulesLocked(newRules []C.Rule, newSubRule map[string][]C.Rule, rp map[string]P.RuleProvider) {
	owners := make([]*ruleauthority.ProviderOwner, 0, len(rp))
	for _, provider := range rp {
		owners = append(owners, ruleauthority.ProviderOwnerOf(provider))
	}
	ruleauthority.ReplaceProviderOwnersLocked(ruleauthority.Rules, owners, func() {
		configMux.Lock()
		rules = newRules
		ruleProviders = rp
		subRules = newSubRule
		configMux.Unlock()
	})
}

// Proxies return all proxies
func Proxies() map[string]C.Proxy {
	configMux.RLock()
	defer configMux.RUnlock()
	return proxies
}

// Providers return all compatible providers
func Providers() map[string]P.ProxyProvider {
	configMux.RLock()
	defer configMux.RUnlock()
	return providers
}

// RuleProviders return all loaded rule providers
func RuleProviders() map[string]P.RuleProvider {
	configMux.RLock()
	defer configMux.RUnlock()
	return ruleProviders
}

// UpdateProxies handle update proxies
func UpdateProxies(newProxies map[string]C.Proxy, newProviders map[string]P.ProxyProvider) {
	ruleauthority.ControlWriter.Lock()
	defer ruleauthority.ControlWriter.Unlock()
	UpdateProxiesLocked(newProxies, newProviders)
}

// UpdateProxiesLocked requires ruleauthority.ControlWriter.
func UpdateProxiesLocked(newProxies map[string]C.Proxy, newProviders map[string]P.ProxyProvider) {
	owners := make([]*ruleauthority.ProviderOwner, 0, len(newProviders))
	for _, provider := range newProviders {
		owners = append(owners, ruleauthority.ProviderOwnerOf(provider))
	}
	ruleauthority.ReplaceProviderOwnersLocked(ruleauthority.Proxies, owners, func() {
		configMux.Lock()
		proxies = newProxies
		providers = newProviders
		configMux.Unlock()
	}, func() {
		// Only actual admitted tables can expose a named DNS client. Private
		// constructors/provider Initial may dial, but never publish by name.
		keys := make([]string, 0, len(newProxies))
		for name := range newProxies {
			keys = append(keys, name)
		}
		sort.Strings(keys)
		var static []*dnspublication.Participant
		for _, name := range keys {
			if proxy := newProxies[name]; proxy != nil {
				if adapter, ok := proxy.(dnspublication.Adapter); ok {
					static = append(static, adapter.DNSPublicationParticipant())
				}
			}
		}
		var published []dnspublication.ProviderMembers
		for name, provider := range newProviders {
			owner := ruleauthority.ProviderOwnerOf(provider)
			if provider == nil || owner == nil || !owner.ActivationMatches(owner.Activation()) {
				continue
			}
			members := dnspublication.ProviderMembers{Name: name, Owner: owner, Activation: owner.Activation()}
			for _, proxy := range provider.Proxies() {
				if proxy != nil {
					if adapter, ok := proxy.(dnspublication.Adapter); ok {
						members.Members = append(members.Members, adapter.DNSPublicationParticipant())
					}
				}
			}
			published = append(published, members)
		}
		dnspublication.ReplaceLocked(static, published)
	})
}

func UpdateListeners(newListeners map[string]C.InboundListener) {
	configMux.Lock()
	defer configMux.Unlock()
	listeners = newListeners
}

func UpdateSniffer(dispatcher *sniffer.Dispatcher) {
	configMux.Lock()
	snifferDispatcher = dispatcher
	sniffingEnable = dispatcher.Enable()
	configMux.Unlock()
}

// Mode return current mode
func Mode() TunnelMode {
	return mode.Load()
}

// SetMode change the mode of tunnel
func SetMode(m TunnelMode) {
	endAuthorityChange := ruleauthority.Begin(ruleauthority.Rules)
	defer endAuthorityChange()
	mode.Store(m)
}

func FindProcessMode() process.FindProcessMode {
	return findProcessMode.Load()
}

// SetFindProcessMode replace SetAlwaysFindProcess
// always find process info if legacyAlways = true or mode.Always() = true, may be increase many memory
func SetFindProcessMode(mode process.FindProcessMode) {
	findProcessMode.Store(mode)
}

func isHandle(t C.Type) bool {
	status := status.Load()
	return status == Running || (status == Inner && t == C.INNER)
}

func fixMetadata(metadata *C.Metadata) {
	// first unmap dstIP
	metadata.DstIP = metadata.DstIP.Unmap()
	// handle IP string on host
	if ip, err := netip.ParseAddr(metadata.Host); err == nil {
		metadata.DstIP = ip.Unmap()
		metadata.Host = ""
	}
}

func needLookupIP(metadata *C.Metadata) bool {
	return resolver.MappingEnabled() && metadata.Host == "" && metadata.DstIP.IsValid()
}

func prepareMetadata(metadata *C.Metadata) error {
	metadata.RouteTargetTerminalCNAME, metadata.RouteTargetTerminalCaptureID = "", ""
	metadata.RouteTargetDNSValidUntilUnixMS = 0
	metadata.RouteTargetHostSource, metadata.RouteTargetHostConfidence = "destination_ip", "observed"
	if metadata.Host != "" {
		metadata.RouteTargetHostSource = "explicit"
		if metadata.SniffHost != "" && sameRouteTargetHost(metadata.Host, metadata.SniffHost) {
			metadata.RouteTargetHostSource = "sniffed"
		}
		if metadata.RouteTargetDestinationIsFakeIP {
			if original, err := netip.ParseAddr(metadata.RouteTargetOriginalIP); err == nil {
				mapping := resolver.FindHostMappingByIP(original)
				applyRouteTargetMappingEvidence(metadata, mapping, metadata.Host)
			} else {
				metadata.RouteTargetHostSource, metadata.RouteTargetHostConfidence = "unknown", "unverified"
			}
		}
	}
	// preprocess enhanced-mode metadata
	if needLookupIP(metadata) {
		host, exist := resolver.FindHostByIP(metadata.DstIP)
		// Use a separate evidence API so unsupported/expired/conflicted reverse
		// lookups retain native routing behavior without becoming trusted targets.
		mapping := resolver.FindHostMappingByIP(metadata.DstIP)
		applyRouteTargetMappingEvidence(metadata, mapping, host)
		if exist {
			metadata.Host = host
			metadata.DNSMode = C.DNSMapping
			if resolver.IsFakeIP(metadata.DstIP) {
				// only clear dstIP if it is confirmed to be a fake IP
				metadata.DstIP = netip.Addr{}
				metadata.DNSMode = C.DNSFakeIP
			} else if node, ok := resolver.DefaultHosts.Search(host, false); ok {
				// redir-host should lookup the hosts
				metadata.DstIP, _ = node.RandIP()
			} else if node != nil && node.IsDomain {
				metadata.Host = node.Domain
				if trustedRouteTargetHostConfidence(metadata.RouteTargetHostConfidence) {
					metadata.RouteTargetHostSource = "hosts"
				}
			}
		} else if resolver.IsFakeIP(metadata.DstIP) {
			return fmt.Errorf("fake DNS record %s missing", metadata.DstIP)
		}
	} else if node, ok := resolver.DefaultHosts.Search(metadata.Host, true); ok {
		// try use domain mapping
		metadata.Host = node.Domain
		if trustedRouteTargetHostConfidence(metadata.RouteTargetHostConfidence) {
			metadata.RouteTargetHostSource = "hosts"
		}
	}

	return nil
}

func captureRouteTargetOriginalAddress(metadata *C.Metadata) {
	if metadata.RouteTargetOriginalIP == "" && metadata.DstIP.IsValid() {
		metadata.RouteTargetOriginalIP = metadata.DstIP.Unmap().String()
	}
	if original, err := netip.ParseAddr(metadata.RouteTargetOriginalIP); err == nil {
		metadata.RouteTargetDestinationIsFakeIP = metadata.RouteTargetDestinationIsFakeIP || resolver.IsFakeIP(original)
	}
}

func sameRouteTargetHost(left, right string) bool {
	return strings.EqualFold(strings.TrimSuffix(left, "."), strings.TrimSuffix(right, "."))
}

func trustedRouteTargetHostConfidence(confidence string) bool {
	return confidence == "observed" || confidence == "corroborated" || confidence == "current_mapping"
}

func applyRouteTargetMappingEvidence(metadata *C.Metadata, mapping resolver.HostMappingEvidence, routedHost string) {
	metadata.RouteTargetTerminalCNAME, metadata.RouteTargetTerminalCaptureID = mapping.TerminalCNAME, mapping.TerminalCaptureID
	metadata.RouteTargetHostSource = mapping.Source
	metadata.RouteTargetHostConfidence = mapping.Confidence
	metadata.RouteTargetDNSValidUntilUnixMS = mapping.DNSValidUntilUnixMS
	metadata.RouteTargetDestinationIsFakeIP = metadata.RouteTargetDestinationIsFakeIP || mapping.DestinationIsFakeIP
	if routedHost != "" && mapping.Host != "" && !sameRouteTargetHost(routedHost, mapping.Host) {
		// Native lookup and evidence lookup can straddle a reassignment. Keep
		// the native host but do not combine it with the next owner's evidence.
		metadata.RouteTargetHostConfidence = "conflicted"
	}
}

func updateRouteTargetSniffedHostEvidence(metadata *C.Metadata, previousHost string) {
	if metadata.Host != "" && metadata.SniffHost != "" && sameRouteTargetHost(metadata.Host, metadata.SniffHost) &&
		!sameRouteTargetHost(metadata.Host, previousHost) {
		metadata.RouteTargetHostSource, metadata.RouteTargetHostConfidence = "sniffed", "observed"
		metadata.RouteTargetDNSValidUntilUnixMS = 0
	}
}

func resolveMetadata(metadata *C.Metadata) (proxy C.Proxy, rule C.Rule, err error) {
	proxy, rule, _, err = resolveMetadataWithObservedTarget(metadata)
	return
}

func resolveMetadataContext(ctx context.Context, metadata *C.Metadata) (proxy C.Proxy, rule C.Rule, err error) {
	proxy, rule, _, err = resolveMetadataWithObservedTargetContext(ctx, metadata)
	return
}

func resolveMetadataWithObservedTarget(metadata *C.Metadata) (proxy C.Proxy, rule C.Rule, observed *RouteObservedTargetMatch, err error) {
	return resolveMetadataWithObservedTargetContext(context.Background(), metadata)
}

func resolveMetadataWithObservedTargetContext(ctx context.Context, metadata *C.Metadata) (proxy C.Proxy, rule C.Rule, observed *RouteObservedTargetMatch, err error) {
	if ctx == nil {
		err = fmt.Errorf("route resolution context missing")
		return
	}
	if err = ctx.Err(); err != nil {
		return
	}
	clearMatchedRuleAuthority(metadata)
	matchAuthority := ruleauthority.Read()
	currentMode := Mode()
	if metadata.SpecialProxy != "" {
		var exist bool
		proxy, exist = proxies[metadata.SpecialProxy]
		if !exist {
			err = fmt.Errorf("proxy %s not found", metadata.SpecialProxy)
		}
		if err == nil && proxy != nil {
			bindMatchedRuleAuthority(metadata, matchAuthority)
			resolution := publishRouteResolution(metadata, proxy.Name(), rule, currentMode, metadata.SpecialProxy)
			proxy = applyRouteResolutionSelection(metadata, proxy, resolution)
		}
		return
	}
	var (
		resolved             bool
		attemptProcessLookup = metadata.Type != C.INNER
	)

	if node, ok := resolver.DefaultHosts.Search(metadata.Host, false); ok {
		metadata.DstIP, _ = node.RandIP()
		resolved = true
	}

	helper := C.RuleMatchHelper{
		ResolveIP: func() {
			if !resolved && metadata.Host != "" && !metadata.Resolved() {
				ctx, cancel := context.WithTimeout(context.Background(), resolver.DefaultDNSTimeout)
				defer cancel()
				ip, err := resolvePreMatchIP(ctx, metadata)
				if err != nil {
					log.Debugln("[DNS] resolve %s error: %s", metadata.Host, err.Error())
				} else {
					log.Debugln("[DNS] %s --> %s", metadata.Host, ip.String())
					metadata.DstIP = ip
				}
				resolved = true
			}
		},
		FindProcess: func() {
			if attemptProcessLookup {
				attemptProcessLookup = false
				if !features.CMFA {
					// normal check for process
					uid, path, err := process.FindProcessName(metadata.NetWork.String(), metadata.SrcIP, int(metadata.SrcPort))
					if err != nil {
						log.Debugln("[Process] find process error for %s: %v", metadata.String(), err)
					} else {
						metadata.Process = filepath.Base(path)
						metadata.ProcessPath = path
						metadata.Uid = uid

						if pkg, err := process.FindPackageName(metadata); err == nil { // for android (not CMFA) package names
							metadata.Process = pkg
						}
					}
				} else {
					// check package names
					pkg, err := process.FindPackageName(metadata)
					if err != nil {
						log.Debugln("[Process] find process error for %s: %v", metadata.String(), err)
					} else {
						metadata.Process = pkg
					}
				}
			}
		},
		CheckPassRule: checkPassRule(metadata, proxies),
	}

	if androidOwnerRulesEnabled.Load() {
		var lookup AndroidConnectionOwnerResolver
		if androidOwner := androidConnectionOwnerLookup.Load(); androidOwner != nil {
			lookup = *androidOwner
		}
		installAndroidOwnerRuleHelpers(ctx, metadata, lookup, &helper)
	} else {
		switch FindProcessMode() {
		case process.FindProcessAlways:
			helper.FindProcess()
			helper.FindProcess = nil
		case process.FindProcessOff:
			helper.FindProcess = nil
		}
	}

	switch currentMode {
	case Direct:
		proxy = proxies["DIRECT"]
	case Global:
		proxy = proxies["GLOBAL"]
	// Rule
	default:
		proxy, rule, err = match(metadata, helper)
	}
	if err == nil && proxy != nil {
		bindMatchedRuleAuthority(metadata, matchAuthority)
		resolution := publishRouteResolution(metadata, proxy.Name(), rule, currentMode, "")
		observed = observeActualTargetMatch(metadata, proxy, rule, resolution)
		proxy = applyRouteResolutionSelectionWithNativeRulesContext(ctx, metadata, proxy, resolution, helper)
	}
	return
}

// processUDP starts a loop to handle udp packet
func processUDP(queue chan C.PacketAdapter) {
	for conn := range queue {
		handleUDPConn(conn)
	}
}

func handleUDPConn(packet C.PacketAdapter) {
	if !isHandle(packet.Metadata().Type) {
		packet.Drop()
		return
	}

	metadata := packet.Metadata()
	if !metadata.Valid() {
		packet.Drop()
		log.Warnln("[Metadata] not valid: %#v", metadata)
		return
	}
	fixMetadata(metadata)                       // fix some metadata not set via metadata.SetRemoteAddr or metadata.SetRemoteAddress
	captureRouteTargetOriginalAddress(metadata) // UDP sniffing may clear DstIP before preprocessing.
	bound, verified := packet.(androidOwnerPacket)
	if (verified && bound.generation != androidOwnerGeneration.Load()) ||
		(!verified && metadata.Type == C.TUN && androidOwnerRulesEnabled.Load()) {
		packet.Drop()
		return
	}
	dispatcher := activeSniffer()
	slot, slotOK := routeScopedUDPPacketSlot(packet)
	needsSniff := dispatcher != nil && dispatcher.RequiresUDPSniff(metadata, slot.host)
	if slotOK {
		scopeAllowed := !needsSniff && routeScopedUDPHostAvailable(dispatcher, slot.host)
		if handleRouteScopedUDPPacket(packet, slot, needsSniff, scopeAllowed) {
			return
		}
	}
	// A verified FakeIP mapping can be used for scoped admission. On a native
	// miss, retain the configured sniffing policy for the original packet too.
	if !needsSniff && dispatcher != nil && metadata.Host == "" && slot.host != "" {
		needsSniff = dispatcher.RequiresUDPSniff(metadata, "")
	}

	if err := preHandleMetadata(metadata.Clone()); err != nil { // precheck without modify metadata
		packet.Drop()
		log.Debugln("[Metadata PreHandle] error: %s", err)
		return
	}

	key := packet.Key()
	if needsSniff {
		// Sniffed metadata can choose a different rule even for this same source.
		// The sniffer and its socket belong to the original destination.
		key = fmt.Sprintf("sniff/%q/%d/%q/%q/%q/%s/%q", key, metadata.Type, metadata.SpecialProxy,
			metadata.SpecialRules, slot.host, metadata.DstIP.Unmap(), metadata.RemoteAddress())
	}
	var packetSource *packetSender
	sender, loaded := natTable.GetOrCreateWithNativeSource(key, func() (C.PacketSender, any) {
		sender := newPacketSender()
		packetSource = sender
		if needsSniff {
			return dispatcher.UDPSniff(packet, sender, slot.host), nil
		}
		return sender, pendingRouteNativeUDPSource(key, sender, metadata)
	})
	if !loaded {
		dial := func() (C.PacketConn, C.WriteBackProxy, error) {
			originMetadata := metadata  // save origin metadata
			metadata = metadata.Clone() // don't modify PacketAdapter's metadata

			if err := sender.DoSniff(metadata); err != nil {
				log.Warnln("[UDP] DoSniff error: %s", err.Error())
				return nil, nil, err
			}

			_ = preHandleMetadata(metadata) // error was pre-checked

			proxy, rule, observedMatch, err := resolveMetadataWithObservedTarget(metadata)
			if err != nil {
				log.Warnln("[UDP] Parse metadata failed: %s", err.Error())
				return nil, nil, err
			}
			// A scoped UDP actor may only live in the independently target-bound
			// association lane above, never the source-key native NAT table.
			if metadata.RouteScopedExecution != nil {
				return nil, nil, C.ErrScopedExecutionRevoked
			}

			ctx, cancel := context.WithTimeout(context.Background(), C.DefaultUDPTimeout)
			defer cancel()
			if observedMatch != nil {
				ctx = context.WithValue(ctx, routeObservedTargetMatchContextKey{}, observedMatch)
			}
			proxy, err = retainRouteCatalogLocalOriginal(ctx, metadata, proxy)
			if err != nil {
				return nil, nil, err
			}
			dialMetadata := metadata.Pure()
			var attempt *routeAttemptRecorder
			rawPc, err := retry(ctx, func(ctx context.Context) (C.PacketConn, error) {
				if err := admitRouteCatalogDial(ctx, dialMetadata, proxy); err != nil {
					cancel()
					return nil, err
				}
				var conn C.PacketConn
				var err error
				metadata.UnderlayGeneration = statistic.UnderlayGeneration()
				conn, attempt, err = listenRoutePacket(ctx, proxy, dialMetadata)
				if errors.Is(err, C.ErrScopedExecutionRevoked) {
					cancel()
				}
				return conn, err
			}, func(err error) {
				if errors.Is(err, C.ErrScopedExecutionRevoked) {
					return
				}
				logMetadataErr(metadata, rule, proxy, err)
			})
			if err != nil {
				return nil, nil, err
			}
			if dialMetadata.RouteScopedExecution != nil {
				if err := admitRouteScopedDial(ctx, dialMetadata, proxy); err != nil {
					_ = rawPc.Close()
					return nil, nil, err
				}
			}
			logMetadata(metadata, rule, rawPc)

			recordObservedRouteSource(metadata, rawPc.Chains(), nil, false)
			pc := statistic.NewUDPTracker(rawPc, statistic.DefaultManager, metadata, rule, 0, 0, true)
			if pc == nil {
				return nil, nil, statistic.ErrUnderlayChanged
			}
			if dialMetadata.RouteScopedExecution != nil {
				if err := admitRouteScopedDial(ctx, dialMetadata, proxy); err != nil {
					_ = pc.Close()
					return nil, nil, err
				}
			}

			sender.AddMapping(originMetadata, dialMetadata)
			oAddrPort := dialMetadata.AddrPort()
			var writeBackProxy C.WriteBackProxy
			if needsSniff {
				writeBackProxy = nat.NewWriteBackProxyForNATKey(packet, key)
			} else {
				noteRouteNativeUDPSource(key, sender, proxy, originMetadata, dialMetadata)
				writeBackProxy = nat.NewWriteBackProxy(packet)
			}
			observation := newRoutePacketObservation(attempt, originMetadata, dialMetadata)
			packetSource.observation = observation

			go handleUDPToLocal(writeBackProxy, pc, sender, key, oAddrPort, observation)
			return pc, writeBackProxy, nil
		}

		go func() {
			pc, proxy, err := dial()
			if err != nil {
				sender.Close()
				natTable.Delete(key)
				return
			}
			sender.Process(pc, proxy)
		}()
	}
	sender.Send(packet) // nonblocking
}

func handleTCPConn(connCtx C.ConnContext) {
	handleTCPConnWithContext(context.Background(), connCtx)
}

func handleTCPConnWithContext(parent context.Context, connCtx C.ConnContext) {
	if !isHandle(connCtx.Metadata().Type) {
		_ = connCtx.Conn().Close()
		return
	}

	defer func(conn net.Conn) {
		_ = conn.Close()
	}(connCtx.Conn())
	if parent != nil && parent.Done() != nil {
		stopClose := context.AfterFunc(parent, func() { _ = connCtx.Conn().Close() })
		defer stopClose()
	}

	metadata := connCtx.Metadata()
	if !metadata.Valid() {
		log.Warnln("[Metadata] not valid: %#v", metadata)
		return
	}
	fixMetadata(metadata) // fix some metadata not set via metadata.SetRemoteAddr or metadata.SetRemoteAddress

	preHandleFailed := false
	preHandleErr, dnsObservationContext := preHandleMetadataObserved(metadata)
	if preHandleErr != nil {
		log.Debugln("[Metadata PreHandle] error: %s", preHandleErr)
		preHandleFailed = true
	}

	conn := connCtx.Conn()
	conn.ResetPeeked() // reset before sniffer
	if dispatcher := activeSniffer(); dispatcher != nil {
		// Try to sniff a domain when `preHandleMetadata` failed, this is usually
		// caused by a "Fake DNS record missing" error when enhanced-mode is fake-ip.
		previousHost := metadata.Host
		sniff := func() bool { return dispatcher.TCPSniff(conn, metadata) }
		sniffed := false
		if preHandleFailed {
			sniffed = observePreMatchSniff(dnsObservationContext, metadata, sniff)
		} else {
			sniffed = sniff()
		}
		if sniffed {
			if !preHandleFailed {
				updateRouteTargetSniffedHostEvidence(metadata, previousHost)
				// Only this successful native TCP parser call confirms the
				// observed target, including a different SNI on a shared IP.
				// Keep the native Host/DstIP and override-destination semantics.
				if metadata.NetWork == C.TCP && metadata.SniffHost != "" {
					metadata.RouteTargetHostSource, metadata.RouteTargetHostConfidence = "sniffed", "observed"
					metadata.RouteTargetDNSValidUntilUnixMS = 0
				}
			}
			// we now have a domain name
			preHandleFailed = false
		}
	}

	// If both trials have failed, we can do nothing but give up
	if preHandleFailed {
		log.Debugln("[Metadata PreHandle] failed to sniff a domain for connection %s --> %s, give up",
			metadata.SourceDetail(), metadata.RemoteAddress())
		return
	}

	inspectionDeadline := time.Now().Add(tlsHelloInspectionBudget)
	peekMutex := sync.Mutex{}
	if !conn.Peeked() {
		peekMutex.Lock()
		go func() {
			defer peekMutex.Unlock()
			_ = conn.SetReadDeadline(inspectionDeadline.Add(-50 * time.Millisecond))
			_, _ = conn.Peek(1)
			_ = conn.SetReadDeadline(time.Time{})
		}()
	}

	if parent == nil || parent.Err() != nil {
		return
	}
	// Route validation borrows the actual caller parent directly. Preserve
	// the existing transport timeout's separate dial-stage anchor below.
	proxy, rule, observedMatch, err := resolveMetadataWithObservedTargetContext(parent, metadata)
	if err != nil {
		log.Warnln("[Metadata] parse failed: %s", err.Error())
		return
	}

	if actor, ok := proxy.(*routeScopedProxy); ok && actor == metadata.RouteScopedExecution {
		// Keep all ordered attempts, including late observation admission,
		// under the same original decision. Cancellation, a failed dial or a
		// full observation queue must release it when the handler finishes.
		defer actor.discardPendingSelection()
	}
	dialMetadata := metadata
	pureDialMetadata := false
	if len(metadata.Host) > 0 {
		if node, ok := resolver.DefaultHosts.Search(metadata.Host, false); ok {
			if dstIp, _ := node.RandIP(); !resolver.IsFakeIP(dstIp) {
				dialMetadata.DstIP = dstIp
				dialMetadata.DNSMode = C.DNSHosts
				pureDialMetadata = true
			}
		}
	}

	var peekLen int

	ctx, cancel := context.WithTimeout(parent, C.DefaultTCPTimeout)
	defer cancel()
	if observedMatch != nil {
		ctx = context.WithValue(ctx, routeObservedTargetMatchContextKey{}, observedMatch)
	}
	proxy, err = retainRouteCatalogLocalOriginal(ctx, metadata, proxy)
	if err != nil {
		return
	}
	if pureDialMetadata {
		dialMetadata = metadata.Pure()
	}
	nextScopedAttempt := 0
	var plain *scopedTLSHandoff
	var tlsRaceSkip string
	var handoff scopedTCPHandoffRelease
	if scoped, ok := proxy.(*routeScopedProxy); ok && dialMetadata.RouteScopedExecution == scoped {
		if scoped.execution != nil {
			if observer, ok := scoped.execution.permit.(interface{ BeginRouteScopedTCPHandoff() func() }); ok {
				handoff = observer.BeginRouteScopedTCPHandoff()
				defer handoff.finish()
			}
		}
		race, why := claimScopedTLSHelloRace(ctx, scoped)
		tlsRaceSkip = why
		if race != nil {
			hello, why := inspectScopedClientHello(conn, &peekMutex, inspectionDeadline)
			tlsRaceSkip = why
			if why == "non_tls" {
				if ticket, ok := scoped.selectionTicket.(interface{ NoteNonTLSOpening() }); ok {
					ticket.NoteNonTLSOpening()
				}
				if dial, release := race.plainOpening(); dial != nil {
					var finishAttempts context.CancelFunc
					ctx, finishAttempts = context.WithTimeout(ctx, RouteScopedTCPOverallBudget)
					defer finishAttempts()
					plain, nextScopedAttempt = dial.run(ctx, dialMetadata, nil, nil)
					release()
					if plain == nil && (nextScopedAttempt == 0 || nextScopedAttempt > len(scoped.fallbacks)) {
						return
					}
				}
			}
			if hello != nil {
				var finishAttempts context.CancelFunc
				ctx, finishAttempts = context.WithTimeout(ctx, RouteScopedTCPOverallBudget)
				defer finishAttempts()
				winner, exhausted := race.run(ctx, dialMetadata, conn, hello)
				if winner != nil {
					if parent.Done() != nil {
						stopClose := context.AfterFunc(parent, func() { _ = winner.conn.Close() })
						defer stopClose()
					}
					metadata.UnderlayGeneration = winner.metadata.UnderlayGeneration
					copyTCPRouteDialOutcome(metadata, winner.metadata)
					metadata.RouteScopedExecution = winner.actor
					if winner.metadata.DstIP.IsValid() {
						metadata.DstIP = winner.metadata.DstIP
					}
					handoff.finish()
					if winner.primaryOnly {
						tlsRaceSkip = "primary_ready"
					}
					relayTrackedTCP(conn, winner.conn, metadata, rule, winner.actor, &peekMutex, winner.upload, winner.download, tlsRaceSkip)
					return
				}
				if exhausted == 0 || exhausted > len(scoped.fallbacks) {
					return
				}
				nextScopedAttempt = exhausted
			}
		}
	}
	dialStartedAt := time.Now()
	// A cancelled hedge may report its error after the winner is published.
	// Its logger must not read the flow while the winning address is copied.
	errorMetadata := metadata.Clone()
	var remoteConn C.Conn
	var winningMetadata *C.Metadata
	var winningProxy C.Proxy
	if plain != nil {
		remoteConn, winningMetadata, winningProxy = plain.conn, plain.metadata, plain.actor
	} else if nextScopedAttempt > 0 {
		remoteConn, winningMetadata, winningProxy, err = dialRouteScopedTCP(ctx, proxy, dialMetadata, nextScopedAttempt)
	} else {
		remoteConn, winningMetadata, winningProxy, err = dialTCPRoutePlan(ctx, proxy, dialMetadata, func(candidate C.Proxy, err error) {
			logMetadataErr(errorMetadata, rule, candidate, err)
		})
	}
	finishRouteObservedTCPAttempt(observedMatch, winningMetadata, winningProxy, remoteConn, err)
	copyTCPRouteDialOutcome(metadata, winningMetadata)
	if err != nil {
		rememberFailedTCPRoutePlan(metadata, rule, proxy, dialStartedAt)
		return
	}
	if parent.Done() != nil {
		stopClose := context.AfterFunc(parent, func() { _ = remoteConn.Close() })
		defer stopClose()
	}
	dialMetadata = winningMetadata
	metadata.UnderlayGeneration = winningMetadata.UnderlayGeneration
	if dialMetadata.RouteScopedExecution != nil {
		proxy = winningProxy // Exact retained scoped actor, never a name relookup.
	}
	// Publish only the selected candidate's resolved address. Host remains the
	// inbound target; Pure's empty dialing host is never copied into the flow.
	if dialMetadata.DstIP.IsValid() {
		metadata.DstIP = dialMetadata.DstIP
	}
	if dialMetadata.RouteScopedExecution != nil {
		if err := admitRouteScopedPreRelay(ctx, dialMetadata, proxy, false); err != nil {
			_ = remoteConn.Close()
			return
		}
	}
	peekLen, err = completeTCPRouteHandshake(conn, remoteConn, &peekMutex)
	if err != nil {
		_ = remoteConn.Close()
		for _, chain := range remoteConn.Chains() {
			if chain == "REJECT" {
				err = nil
				break
			}
		}
		return
	}
	if dialMetadata.RouteScopedExecution != nil && peekLen == 0 {
		if err := admitRouteScopedPreRelay(ctx, dialMetadata, proxy, true); err != nil {
			_ = remoteConn.Close()
			return
		}
	}
	scoped, _ := winningProxy.(*routeScopedProxy)
	handoff.finish()
	relayTrackedTCP(conn, remoteConn, metadata, rule, scoped, &peekMutex, peekLen, 0, tlsRaceSkip)
}

// Setup ends on either handoff or an early return. An established tunnel
// must never hold up maintenance for the lifetime of a long-lived stream.
type scopedTCPHandoffRelease func()

func (r *scopedTCPHandoffRelease) finish() {
	if done := *r; done != nil {
		*r = nil
		done()
	}
}

func relayTrackedTCP(conn *N.BufferedConn, remoteConn C.Conn, metadata *C.Metadata, rule C.Rule, scoped *routeScopedProxy, peekMutex *sync.Mutex, up, down int, tlsRaceSkip string) {
	logMetadata(metadata, rule, remoteConn)
	recordObservedRouteSource(metadata, remoteConn.Chains(), scoped, false)
	if metadata.RouteSelectionBasis != "" && metadata.RouteSelectionBasis != "tls_race" {
		metadata.RouteTLSRaceSkip = tlsRaceSkip
	}
	tracker := statistic.NewTCPTracker(remoteConn, statistic.DefaultManager, metadata, rule, int64(up), int64(down), true)
	if tracker == nil {
		return
	}
	remoteConn = tracker
	defer func(remoteConn C.Conn) {
		_ = remoteConn.Close()
	}(remoteConn)

	_ = conn.SetReadDeadline(time.Now()) // stop unfinished peek
	peekMutex.Lock()
	defer peekMutex.Unlock()
	_ = conn.SetReadDeadline(time.Time{}) // reset
	handleSocket(conn, remoteConn)
}

func rememberFailedTCPRoutePlan(
	metadata *C.Metadata,
	rule C.Rule,
	primary C.Proxy,
	startedAt time.Time,
) {
	if metadata == nil || primary == nil || metadata.RoutePlanGeneration == 0 ||
		len(metadata.RoutePlanFailedAdapters) == 0 || startedAt.IsZero() {
		return
	}
	terminalMetadata := metadata.Clone()
	terminalMetadata.RoutePlanFallbackAdapters = append(
		[]string(nil),
		metadata.RoutePlanFallbackAdapters...,
	)
	terminalMetadata.RoutePlanFailedAdapters = append(
		[]string(nil),
		metadata.RoutePlanFailedAdapters...,
	)
	info := &statistic.TrackerInfo{
		UUID:          utils.NewUUIDV4(),
		Metadata:      terminalMetadata,
		UploadTotal:   atomic.NewInt64(0),
		DownloadTotal: atomic.NewInt64(0),
		Start:         startedAt,
		Chain:         C.Chain{primary.Name()},
	}
	if rule != nil {
		info.Rule = rule.RuleType().String()
		info.RulePayload = rule.Payload()
	}
	statistic.DefaultManager.RememberClosedInfo(info, time.Now())
}

func logMetadataErr(metadata *C.Metadata, rule C.Rule, proxy C.ProxyAdapter, err error) {
	if rule == nil {
		log.Warnln("[%s] dial %s %s --> %s error: %s", strings.ToUpper(metadata.NetWork.String()), proxy.Name(), metadata.SourceDetail(), metadata.RemoteAddress(), err.Error())
	} else {
		log.Warnln("[%s] dial %s (match %s/%s) %s --> %s error: %s", strings.ToUpper(metadata.NetWork.String()), proxy.Name(), rule.RuleType().String(), rule.Payload(), metadata.SourceDetail(), metadata.RemoteAddress(), err.Error())
	}
}

func logMetadata(metadata *C.Metadata, rule C.Rule, remoteConn C.Connection) {
	switch {
	case metadata.SpecialProxy != "":
		log.Infoln("[%s] %s --> %s using %s", strings.ToUpper(metadata.NetWork.String()), metadata.SourceDetail(), metadata.RemoteAddress(), remoteConn.Chains().String())
	case rule != nil:
		if rule.Payload() != "" {
			log.Infoln("[%s] %s --> %s match %s using %s", strings.ToUpper(metadata.NetWork.String()), metadata.SourceDetail(), metadata.RemoteAddress(), fmt.Sprintf("%s(%s)", rule.RuleType().String(), rule.Payload()), remoteConn.Chains().String())
		} else {
			log.Infoln("[%s] %s --> %s match %s using %s", strings.ToUpper(metadata.NetWork.String()), metadata.SourceDetail(), metadata.RemoteAddress(), rule.RuleType().String(), remoteConn.Chains().String())
		}
	case mode.Load() == Global:
		log.Infoln("[%s] %s --> %s using GLOBAL", strings.ToUpper(metadata.NetWork.String()), metadata.SourceDetail(), metadata.RemoteAddress())
	case mode.Load() == Direct:
		log.Infoln("[%s] %s --> %s using DIRECT", strings.ToUpper(metadata.NetWork.String()), metadata.SourceDetail(), metadata.RemoteAddress())
	default:
		log.Infoln("[%s] %s --> %s doesn't match any rule using %s", strings.ToUpper(metadata.NetWork.String()), metadata.SourceDetail(), metadata.RemoteAddress(), remoteConn.Chains().String())
	}
}

func checkPassRule(metadata *C.Metadata, proxies map[string]C.Proxy) func(string) bool {
	return func(adapterName string) bool {
		adapter, ok := proxies[adapterName]
		if !ok {
			return false
		}
		for a := adapter; a != nil; a = a.Unwrap(metadata, false) {
			if a.Type() == C.PassRule {
				return true
			}
		}
		return false
	}
}

func match(metadata *C.Metadata, helper C.RuleMatchHelper) (C.Proxy, C.Rule, error) {
	configMux.RLock()
	defer configMux.RUnlock()
	return matchRules(metadata, helper, proxies, rules, subRules)
}

func matchRules(metadata *C.Metadata, helper C.RuleMatchHelper, proxies map[string]C.Proxy, rules []C.Rule, subRules map[string][]C.Rule) (C.Proxy, C.Rule, error) {
	var rematchChain []string
	for {
		var rematchProxy C.Proxy
		var rematchRule C.Rule
	GetRules:
		for ruleIndex, rule := range getRules(metadata, rules, subRules) {
			matched, ada := rule.Match(metadata, helper)
			if helper.SkipOwnerRule != nil && helper.SkipOwnerRule() {
				continue
			}
			if helper.OwnerLookupError != nil {
				if err := helper.OwnerLookupError(); err != nil {
					return nil, nil, err
				}
			}
			if matched {
				adapter, ok := proxies[ada]
				if !ok {
					continue
				}

				// parse multi-layer nesting
				var matchedAdapter C.Proxy
				for adapter := adapter; adapter != nil; adapter = adapter.Unwrap(metadata, false) {
					matchedAdapter = adapter
					if adapter.Type() == C.Pass {
						log.Debugln("%s match Pass rule", adapter.Name())
						continue GetRules
					}
					if adapter.Type() == C.Rematch {
						log.Debugln("%s match Rematch rule", adapter.Name())
						rematchProxy = adapter
						rematchRule = rule
						break GetRules
					}
				}

				if metadata.NetWork == C.UDP && !adapter.SupportUDP() {
					log.Debugln("%s UDP is not supported", adapter.Name())
					continue
				}

				metadata.RouteRuleSpace = "main"
				if _, ok := subRules[metadata.SpecialRules]; ok {
					metadata.RouteRuleSpace = "sub:" + metadata.SpecialRules
				}
				metadata.RouteRuleIndex, metadata.RouteRuleIndexKnown = uint32(ruleIndex), true
				if matchedAdapter != nil {
					metadata.RouteMatchedAdapter, metadata.RouteMatchedAdapterKind = matchedAdapter.Name(), matchedAdapter.Type().String()
					metadata.RouteMatchedAdapterDisposition = routeAuthorityAdapterDisposition(matchedAdapter.Type())
					if routeAuthorityIsGroup(matchedAdapter.Type()) {
						metadata.RouteMatchedAdapterDisposition = "unknown"
					}
				}
				return adapter, rule, nil
			}
		}
		if rematchProxy != nil {
			if slices.Contains(rematchChain, rematchProxy.Name()) {
				log.Warnln("[Rule] rematch cycle detected on %s", rematchProxy.Name())
				return rematchProxy, rematchRule, nil
			}
			rematchChain = append(rematchChain, rematchProxy.Name())
			conn, err := rematchProxy.DialContext(context.Background(), metadata) // not a real connection, just for metadata update
			if conn != nil {
				_ = conn.Close()
			}
			if err != nil {
				log.Warnln("[Rule] rematch proxy %s failed to update metadata: %s", rematchProxy.Name(), err)
				return rematchProxy, rematchRule, nil
			}
			log.Debugln("[Rule] rematch proxy %s update metadata to rematch-name=%q sub-rule=%q", rematchProxy.Name(), metadata.InName, metadata.SpecialRules)
			continue
		}
		original := proxies["DIRECT"]
		// A genuine unmatched fallback has no rule/index. Capture its real
		// native outlet without fabricating a catalog row for a fixed MATCH.
		for outlet, depth := original, 0; outlet != nil && depth < 64; outlet, depth = outlet.Unwrap(metadata, false), depth+1 {
			metadata.RouteMatchedAdapter, metadata.RouteMatchedAdapterKind = outlet.Name(), outlet.Type().String()
			metadata.RouteMatchedAdapterDisposition = routeAuthorityAdapterDisposition(outlet.Type())
			if routeAuthorityIsGroup(outlet.Type()) {
				metadata.RouteMatchedAdapterDisposition = "unknown"
			}
		}
		return original, nil, nil
	}
}

func getRules(metadata *C.Metadata, rules []C.Rule, subRules map[string][]C.Rule) []C.Rule {
	if sr, ok := subRules[metadata.SpecialRules]; ok {
		log.Debugln("[Rule] use %s rules", metadata.SpecialRules)
		return sr
	} else {
		log.Debugln("[Rule] use default rules")
		return rules
	}
}

func shouldStopRetry(err error) bool {
	return preDialFailure(err) || errors.Is(err, loopback.ErrReject)

}

func retry[T any](ctx context.Context, ft func(context.Context) (T, error), fe func(err error)) (t T, err error) {
	s := slowdown.New()
	for i := 0; i < 10; i++ {
		t, err = ft(ctx)
		if err != nil {
			if fe != nil {
				fe(err)
			}
			if shouldStopRetry(err) {
				return
			}
			if s.Wait(ctx) == nil {
				continue
			} else {
				return
			}
		} else {
			break
		}
	}
	return
}
