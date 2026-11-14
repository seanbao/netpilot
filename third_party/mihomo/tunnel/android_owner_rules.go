package tunnel

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"net/netip"
	"strconv"
	"sync"
	"sync/atomic"

	"github.com/metacubex/mihomo/component/process"
	C "github.com/metacubex/mihomo/constant"
)

// AndroidConnectionOwnerResolver is installed by the Android embedded host.
// A zero UID is unknown. A known UID may have no uniquely attributable package.
type AndroidConnectionOwnerResolver func(context.Context, C.NetWork, netip.AddrPort, netip.AddrPort) (uint32, string)

var androidConnectionOwnerLookup atomic.Pointer[AndroidConnectionOwnerResolver]
var androidOwnerRulesEnabled atomic.Bool
var androidOwnerGeneration atomic.Uint64

// InvalidateAndroidOwnerPackets fences packets awaiting Binder or the UDP worker.
func InvalidateAndroidOwnerPackets() { androidOwnerGeneration.Add(1) }

var errAndroidRuleOwnerUnknown = errors.New("Android connection owner required by a rule could not be established")

func SetAndroidConnectionOwnerResolver(resolver AndroidConnectionOwnerResolver) {
	defer InvalidateAndroidOwnerPackets()
	if resolver == nil {
		androidConnectionOwnerLookup.Store(nil)
		return
	}
	androidConnectionOwnerLookup.Store(&resolver)
}

func SetAndroidOwnerRulesEnabled(enabled bool) {
	if androidOwnerRulesEnabled.Swap(enabled) != enabled {
		InvalidateAndroidOwnerPackets()
	}
}

func installAndroidOwnerRuleHelpers(ctx context.Context, metadata *C.Metadata, lookup AndroidConnectionOwnerResolver, helper *C.RuleMatchHelper) {
	if metadata.AndroidLANInbound && metadata.Type != C.TUN {
		// Suppress the whole rule that consults a local owner, even under NOT
		// or a wildcard that would otherwise match the empty process name.
		var consulted bool
		mark := func() { consulted = true }
		helper.FindUID, helper.FindProcess, helper.FindProcessPath = mark, mark, mark
		helper.SkipOwnerRule = func() bool {
			skip := consulted
			consulted = false
			return skip
		}
		return
	}
	// Destination IP may already be a DNS resolution, hosts override, or empty
	// after FakeIP lookup. Reuse the literal captured before this preprocessing.
	destination, _ := netip.ParseAddr(metadata.RouteTargetOriginalIP)
	source := netip.AddrPortFrom(metadata.SrcIP, metadata.SrcPort)
	target := netip.AddrPortFrom(destination, metadata.DstPort)
	network := metadata.NetWork
	mode := FindProcessMode()
	eligible := metadata.Type == C.TUN && mode != process.FindProcessOff &&
		validAndroidOwnerAddress(source) && validAndroidOwnerAddress(target)
	var attempted bool
	var uid uint32
	var pkg string
	var failure error
	resolve := func() {
		if attempted {
			return
		}
		attempted = true
		if eligible && metadata.AndroidOwnerVerified {
			uid, pkg = metadata.Uid, metadata.Process
		} else if eligible && lookup != nil {
			uid, pkg = lookup(ctx, network, source, target)
		}
		metadata.Uid, metadata.Process, metadata.ProcessPath = uid, pkg, ""
		metadata.AndroidOwnerVerified = uid != 0
	}
	helper.FindUID = func() {
		resolve()
		if uid == 0 {
			failure = errAndroidRuleOwnerUnknown
		}
	}
	helper.FindProcess = func() {
		resolve()
		if uid == 0 || pkg == "" {
			failure = errAndroidRuleOwnerUnknown
		}
	}
	helper.FindProcessPath = func() { failure = errAndroidRuleOwnerUnknown }
	helper.OwnerLookupError = func() error { return failure }
	if mode == process.FindProcessAlways {
		resolve()
	}
}

type androidOwnerPacket struct {
	C.PacketAdapter
	key        string
	generation uint64
}

func (p androidOwnerPacket) Key() string { return p.key }

// The native UDP table normally keys by source, and bypasses rule matching on
// an existing sender. Owner-specific routing must not reuse that sender across
// app identities or destinations, even when a socket port has been reused.
type androidUDPFlow struct {
	source, destination netip.AddrPort
	generation          uint64
}

var androidPendingUDP = struct {
	sync.Mutex
	flows map[androidUDPFlow][]C.PacketAdapter
}{flows: make(map[androidUDPFlow][]C.PacketAdapter)}

func enqueueAndroidOwnerPacket(packet C.PacketAdapter, dispatch func(C.PacketAdapter)) {
	m := packet.Metadata()
	key := androidUDPFlow{netip.AddrPortFrom(m.SrcIP, m.SrcPort), netip.AddrPortFrom(m.DstIP, m.DstPort), androidOwnerGeneration.Load()}
	if !validAndroidOwnerAddress(key.source) || !validAndroidOwnerAddress(key.destination) {
		packet.Drop()
		return
	}
	androidPendingUDP.Lock()
	queue, active := androidPendingUDP.flows[key]
	if len(queue) >= queueCapacity || (!active && len(androidPendingUDP.flows) >= queueCapacity) {
		androidPendingUDP.Unlock()
		packet.Drop()
		return
	}
	androidPendingUDP.flows[key] = append(queue, packet)
	androidPendingUDP.Unlock()
	if !active {
		go resolveAndroidUDPFlow(key, dispatch)
	}
}

func resolveAndroidUDPFlow(flow androidUDPFlow, dispatch func(C.PacketAdapter)) {
	for {
		androidPendingUDP.Lock()
		batch := androidPendingUDP.flows[flow]
		if len(batch) == 0 {
			delete(androidPendingUDP.flows, flow)
			androidPendingUDP.Unlock()
			return
		}
		// Only these packets predate the owner sample. Later arrivals need a fresh lookup.
		androidPendingUDP.flows[flow] = nil
		androidPendingUDP.Unlock()
		uid, pkg, key := flow.resolve()
		for _, packet := range batch {
			if uid == 0 || flow.generation != androidOwnerGeneration.Load() {
				packet.Drop()
				continue
			}
			m := packet.Metadata()
			m.Uid, m.Process, m.ProcessPath, m.AndroidOwnerVerified = uid, pkg, "", true
			dispatch(androidOwnerPacket{packet, key, flow.generation})
		}
	}
}

func (flow androidUDPFlow) resolve() (uint32, string, string) {
	lookup := androidConnectionOwnerLookup.Load()
	if lookup == nil || flow.generation != androidOwnerGeneration.Load() {
		return 0, "", ""
	}
	uid, pkg := (*lookup)(context.Background(), C.UDP, flow.source, flow.destination)
	if uid == 0 {
		return 0, "", ""
	}
	identity := strconv.FormatUint(uint64(uid), 10) + "\x00" + pkg + "\x00" + flow.source.String() + "\x00" + flow.destination.String()
	digest := sha256.Sum256([]byte(identity))
	key := "android-owner/" + hex.EncodeToString(digest[:])
	return uid, pkg, key
}

func validAndroidOwnerAddress(endpoint netip.AddrPort) bool {
	return endpoint.IsValid() && endpoint.Port() != 0 && endpoint.Addr().Zone() == "" && !endpoint.Addr().IsUnspecified()
}
