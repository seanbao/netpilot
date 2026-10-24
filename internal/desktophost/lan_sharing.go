//go:build (linux && !android) || windows

package desktophost

import (
	"cmp"
	"net"
	"net/netip"
	"slices"
	"strings"

	native "github.com/seanbao/netpilot/mobile/mihomo"
)

type lanInterface struct {
	name string
	ip   netip.Addr
	link int
}

func eligibleLanInterface(i net.Interface) bool {
	const active = net.FlagUp | net.FlagRunning
	if i.Flags&active != active || i.Flags&(net.FlagLoopback|net.FlagPointToPoint) != 0 {
		return false
	}
	name := strings.ToLower(i.Name)
	for _, prefix := range []string{"netpilot", "tun", "utun", "tap", "wg", "wintun", "wireguard", "tailscale"} {
		if strings.HasPrefix(name, prefix) {
			return false
		}
	}
	return true
}

func virtualLanLink(name string) bool {
	name = strings.ToLower(name)
	return strings.HasPrefix(name, "docker") || strings.HasPrefix(name, "veth") ||
		strings.HasPrefix(name, "br-") || strings.HasPrefix(name, "vethernet")
}

// The socket binds an address, so an IP present on two interfaces cannot carry
// interface-specific consent. Prefer a physical link and its IPv4 default route.
func detectDesktopLanInterfaces() []lanInterface {
	interfaces, err := net.Interfaces()
	if err != nil {
		return nil
	}
	var candidates []lanInterface
	links := make(map[int]bool)
	owners := make(map[netip.Addr]int)
	for _, i := range interfaces {
		if i.Flags&net.FlagUp == 0 {
			continue
		}
		addrs, err := i.Addrs()
		if err != nil {
			return nil
		}
		for _, addr := range addrs {
			p, err := netip.ParsePrefix(addr.String())
			ip := p.Addr().Unmap()
			if err != nil || !ip.Is4() || !ip.IsPrivate() {
				continue
			}
			if link, seen := owners[ip]; seen && link != i.Index {
				owners[ip] = -1
			} else {
				owners[ip] = i.Index
			}
			if eligibleLanInterface(i) {
				links[i.Index] = true
				candidates = append(candidates, lanInterface{i.Name, ip, i.Index})
			}
		}
	}
	candidates = slices.DeleteFunc(candidates, func(i lanInterface) bool { return owners[i.ip] != i.link })
	routes, _ := platformDefaultRoutes(links)
	metrics := make(map[int]uint64)
	for _, route := range routes {
		if old, ok := metrics[route.link]; route.gateway.Is4() && (!ok || route.metric < old) {
			metrics[route.link] = route.metric
		}
	}
	slices.SortFunc(candidates, func(a, b lanInterface) int {
		if av, bv := virtualLanLink(a.name), virtualLanLink(b.name); av != bv {
			if av {
				return 1
			}
			return -1
		}
		am, ar := metrics[a.link]
		bm, br := metrics[b.link]
		if ar != br {
			if ar {
				return -1
			}
			return 1
		}
		return cmp.Or(cmp.Compare(am, bm), cmp.Compare(a.link, b.link), a.ip.Compare(b.ip))
	})
	return candidates
}

type lanConsent struct {
	Owner      string `json:"owner_epoch"`
	Profile    string `json:"profile_id"`
	Generation uint64 `json:"network_generation"`
	Interface  string `json:"interfaceName"`
	Address    string `json:"address"`
}

type lanRequest struct {
	Action  string      `json:"action"`
	Enabled *bool       `json:"enabled"`
	Consent *lanConsent `json:"consent"`
}

type lanStatus struct {
	Enabled   bool       `json:"enabled"`
	Active    bool       `json:"active"`
	Reason    string     `json:"reason"`
	Address   string     `json:"address,omitempty"`
	Port      int32      `json:"port,omitempty"`
	Interface string     `json:"interfaceName,omitempty"`
	Consent   lanConsent `json:"consent"`
}

func (e *engine) stopLanSharing() {
	native.StopLanProxy()
	e.lanEnabled, e.lanInterface, e.lanIPv4 = false, "", ""
}

func (e *engine) validateLanSharing(links []lanInterface) bool {
	if e.lanEnabled {
		ep := native.LanProxyStatus()
		if ep.Active && ep.BindIP == e.lanIPv4 && slices.ContainsFunc(links, func(i lanInterface) bool {
			return i.name == e.lanInterface && i.ip.String() == e.lanIPv4
		}) {
			return true
		}
		e.stopLanSharing()
	}
	return false
}

func (e *engine) lanSharing(q lanRequest) *lanStatus {
	if q.Action != "status" && (q.Action != "set" || q.Enabled == nil) {
		return nil
	}
	session := native.LanProxySessionID()
	var links []lanInterface
	if e.in != nil && e.epoch != "" && session != 0 {
		links = e.lanInterfaces()
	}
	active := e.validateLanSharing(links)
	status := &lanStatus{Reason: "off", Consent: lanConsent{Owner: e.epoch, Profile: e.profile, Generation: e.network.generation}}
	if active {
		ep := native.LanProxyStatus()
		status.Enabled, status.Active, status.Reason = true, true, "active"
		status.Address, status.Port, status.Interface = ep.BindIP, ep.Port, e.lanInterface
		status.Consent.Interface, status.Consent.Address = e.lanInterface, e.lanIPv4
	} else if len(links) != 0 {
		status.Consent.Interface, status.Consent.Address = links[0].name, links[0].ip.String()
	}
	if q.Action == "status" || (q.Consent != nil && *q.Consent != status.Consent) {
		return status
	}
	if !*q.Enabled {
		e.stopLanSharing()
		return &lanStatus{Consent: status.Consent, Reason: "off"}
	}
	switch {
	case active:
		return status
	case e.in == nil || e.epoch == "" || session == 0:
		status.Reason = "vpn_inactive"
	case len(links) == 0:
		status.Reason = "no_lan_interface"
	default:
		// The native listener retries port zero only on address-in-use.
		ep, err := native.StartLanProxy(session, status.Consent.Address, 7890)
		if err == nil && ep.Active {
			e.lanEnabled, e.lanInterface, e.lanIPv4 = true, status.Consent.Interface, ep.BindIP
			if e.validateLanSharing(e.lanInterfaces()) {
				status.Enabled, status.Active, status.Reason = true, true, "active"
				status.Address, status.Port, status.Interface = ep.BindIP, ep.Port, e.lanInterface
				return status
			}
		}
		e.stopLanSharing()
		status.Reason = "start_failed"
	}
	return status
}
