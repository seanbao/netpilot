package tunnel

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"net/netip"
	"strconv"
	"sync/atomic"

	"github.com/metacubex/mihomo/component/process"
	C "github.com/metacubex/mihomo/constant"
)

// AndroidConnectionOwnerResolver is installed by the Android embedded host.
// A zero UID is unknown. A known UID may have no uniquely attributable package.
type AndroidConnectionOwnerResolver func(context.Context, C.NetWork, netip.AddrPort, netip.AddrPort) (uint32, string)

var androidConnectionOwnerLookup atomic.Pointer[AndroidConnectionOwnerResolver]
var androidOwnerRulesEnabled atomic.Bool

var errAndroidRuleOwnerUnknown = errors.New("Android connection owner required by a rule could not be established")

func SetAndroidConnectionOwnerResolver(resolver AndroidConnectionOwnerResolver) {
	if resolver == nil {
		androidConnectionOwnerLookup.Store(nil)
		return
	}
	androidConnectionOwnerLookup.Store(&resolver)
}

func SetAndroidOwnerRulesEnabled(enabled bool) {
	androidOwnerRulesEnabled.Store(enabled)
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
	key string
}

func (p androidOwnerPacket) Key() string { return p.key }

// The native UDP table normally keys by source, and bypasses rule matching on
// an existing sender. Owner-specific routing must not reuse that sender across
// app identities or destinations, even when a socket port has been reused.
func bindAndroidOwnerPacket(packet C.PacketAdapter) (C.PacketAdapter, bool) {
	metadata := packet.Metadata()
	if !androidOwnerRulesEnabled.Load() || metadata.Type != C.TUN {
		return packet, true
	}
	lookup := androidConnectionOwnerLookup.Load()
	source := netip.AddrPortFrom(metadata.SrcIP, metadata.SrcPort)
	destination := netip.AddrPortFrom(metadata.DstIP, metadata.DstPort)
	if lookup == nil || !validAndroidOwnerAddress(source) || !validAndroidOwnerAddress(destination) {
		return nil, false
	}
	uid, pkg := (*lookup)(context.Background(), C.UDP, source, destination)
	if uid == 0 {
		return nil, false
	}
	metadata.Uid, metadata.Process, metadata.ProcessPath = uid, pkg, ""
	metadata.AndroidOwnerVerified = true
	identity := strconv.FormatUint(uint64(uid), 10) + "\x00" + pkg + "\x00" + source.String() + "\x00" + destination.String()
	digest := sha256.Sum256([]byte(identity))
	key := "android-owner/" + hex.EncodeToString(digest[:])
	return androidOwnerPacket{PacketAdapter: packet, key: key}, true
}

func validAndroidOwnerAddress(endpoint netip.AddrPort) bool {
	return endpoint.IsValid() && endpoint.Port() != 0 && endpoint.Addr().Zone() == "" && !endpoint.Addr().IsUnspecified()
}
