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

type androidUDPIngress struct {
	source, destination netip.AddrPort
	generation          uint64
}

// An overlapping arrival can reassign the tuple before Binder samples it.
// Only the first packet waits for Binder, and only an uncontested sample is usable.
var androidUDPIngressOwners = struct {
	sync.Mutex
	uncontested map[androidUDPIngress]bool
}{uncontested: make(map[androidUDPIngress]bool)}

// The native UDP table normally keys by source, and bypasses rule matching on
// an existing sender. Owner-specific routing must not reuse that sender across
// app identities or destinations, even when a socket port has been reused.
func bindAndroidOwnerPacket(packet C.PacketAdapter) (androidOwnerPacket, bool) {
	generation := androidOwnerGeneration.Load()
	m := packet.Metadata()
	source := netip.AddrPortFrom(m.SrcIP, m.SrcPort)
	destination := netip.AddrPortFrom(m.DstIP, m.DstPort)
	lookup := androidConnectionOwnerLookup.Load()
	if lookup == nil || !validAndroidOwnerAddress(source) || !validAndroidOwnerAddress(destination) {
		return androidOwnerPacket{}, false
	}
	ingress := androidUDPIngress{source, destination, generation}
	androidUDPIngressOwners.Lock()
	if _, active := androidUDPIngressOwners.uncontested[ingress]; active {
		androidUDPIngressOwners.uncontested[ingress] = false
		androidUDPIngressOwners.Unlock()
		return androidOwnerPacket{}, false
	}
	if len(androidUDPIngressOwners.uncontested) >= queueCapacity {
		androidUDPIngressOwners.Unlock()
		return androidOwnerPacket{}, false
	}
	androidUDPIngressOwners.uncontested[ingress] = true
	androidUDPIngressOwners.Unlock()

	uid, pkg := (*lookup)(context.Background(), C.UDP, source, destination)
	androidUDPIngressOwners.Lock()
	unique := androidUDPIngressOwners.uncontested[ingress]
	delete(androidUDPIngressOwners.uncontested, ingress)
	androidUDPIngressOwners.Unlock()
	if !unique || uid == 0 || pkg == "" || generation != androidOwnerGeneration.Load() {
		return androidOwnerPacket{}, false
	}

	m.Uid, m.Process, m.ProcessPath, m.AndroidOwnerVerified = uid, pkg, "", true
	identity := strconv.FormatUint(generation, 10) + "\x00" + strconv.FormatUint(uint64(uid), 10) + "\x00" + pkg + "\x00" + source.String() + "\x00" + destination.String()
	digest := sha256.Sum256([]byte(identity))
	return androidOwnerPacket{packet, "android-owner/" + hex.EncodeToString(digest[:]), generation}, true
}

func validAndroidOwnerAddress(endpoint netip.AddrPort) bool {
	return endpoint.IsValid() && endpoint.Port() != 0 && endpoint.Addr().Zone() == "" && !endpoint.Addr().IsUnspecified()
}
