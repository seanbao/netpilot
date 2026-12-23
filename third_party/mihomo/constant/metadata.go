package constant

import (
	"encoding/json"
	"fmt"
	"net"
	"net/netip"
	"strconv"
)

// SOCKS address types as defined in RFC 1928 section 5.
const (
	AtypIPv4       AddrType = 1
	AtypDomainName AddrType = 3
	AtypIPv6       AddrType = 4
)

const (
	TCP NetWork = iota
	UDP
	ALLNet
	InvalidNet = 0xff
)

const (
	HTTP Type = iota
	HTTPS
	SOCKS4
	SOCKS5
	SHADOWSOCKS
	SNELL
	VMESS
	VLESS
	REDIR
	TPROXY
	TROJAN
	TUNNEL
	TUN
	TUIC
	HYSTERIA2
	ANYTLS
	MIERU
	SUDOKU
	TRUSTTUNNEL
	INNER
)

type AddrType byte

func (a AddrType) String() string {
	switch a {
	case AtypIPv4:
		return "IPv4"
	case AtypDomainName:
		return "DomainName"
	case AtypIPv6:
		return "IPv6"
	default:
		return "Unknown"
	}
}

type NetWork int

func (n NetWork) String() string {
	switch n {
	case TCP:
		return "tcp"
	case UDP:
		return "udp"
	case ALLNet:
		return "all"
	default:
		return "invalid"
	}
}

func (n NetWork) MarshalJSON() ([]byte, error) {
	return json.Marshal(n.String())
}

type Type int

func (t Type) String() string {
	switch t {
	case HTTP:
		return "HTTP"
	case HTTPS:
		return "HTTPS"
	case SOCKS4:
		return "Socks4"
	case SOCKS5:
		return "Socks5"
	case SHADOWSOCKS:
		return "ShadowSocks"
	case SNELL:
		return "Snell"
	case VMESS:
		return "Vmess"
	case VLESS:
		return "Vless"
	case REDIR:
		return "Redir"
	case TPROXY:
		return "TProxy"
	case TROJAN:
		return "Trojan"
	case TUNNEL:
		return "Tunnel"
	case TUN:
		return "Tun"
	case TUIC:
		return "Tuic"
	case HYSTERIA2:
		return "Hysteria2"
	case ANYTLS:
		return "AnyTLS"
	case MIERU:
		return "Mieru"
	case SUDOKU:
		return "Sudoku"
	case TRUSTTUNNEL:
		return "TrustTunnel"
	case INNER:
		return "Inner"
	default:
		return "Unknown"
	}
}

func ParseType(t string) (*Type, error) {
	var res Type
	switch t {
	case "HTTP":
		res = HTTP
	case "HTTPS":
		res = HTTPS
	case "SOCKS4":
		res = SOCKS4
	case "SOCKS5":
		res = SOCKS5
	case "SHADOWSOCKS":
		res = SHADOWSOCKS
	case "SNELL":
		res = SNELL
	case "VMESS":
		res = VMESS
	case "VLESS":
		res = VLESS
	case "REDIR":
		res = REDIR
	case "TPROXY":
		res = TPROXY
	case "TROJAN":
		res = TROJAN
	case "TUNNEL":
		res = TUNNEL
	case "TUN":
		res = TUN
	case "TUIC":
		res = TUIC
	case "HYSTERIA2":
		res = HYSTERIA2
	case "ANYTLS":
		res = ANYTLS
	case "MIERU":
		res = MIERU
	case "SUDOKU":
		res = SUDOKU
	case "TRUSTTUNNEL":
		res = TRUSTTUNNEL
	case "INNER":
		res = INNER
	default:
		return nil, fmt.Errorf("unknown type: %s", t)
	}
	return &res, nil
}

func (t Type) MarshalJSON() ([]byte, error) {
	return json.Marshal(t.String())
}

// Metadata is used to store connection address
type Metadata struct {
	NetWork              NetWork    `json:"network"`
	Type                 Type       `json:"type"`
	SrcIP                netip.Addr `json:"sourceIP"`
	DstIP                netip.Addr `json:"destinationIP"`
	SrcGeoIP             []string   `json:"sourceGeoIP"`      // can be nil if never queried, empty slice if got no result
	DstGeoIP             []string   `json:"destinationGeoIP"` // can be nil if never queried, empty slice if got no result
	SrcIPASN             string     `json:"sourceIPASN"`
	DstIPASN             string     `json:"destinationIPASN"`
	SrcPort              uint16     `json:"sourcePort,string"`      // `,string` is used to compatible with old version json output
	DstPort              uint16     `json:"destinationPort,string"` // `,string` is used to compatible with old version json output
	InIP                 netip.Addr `json:"inboundIP"`
	InPort               uint16     `json:"inboundPort,string"` // `,string` is used to compatible with old version json output
	InName               string     `json:"inboundName"`
	InUser               string     `json:"inboundUser"`
	RematchName          string     `json:"rematchName"`
	Host                 string     `json:"host"`
	DNSMode              DNSMode    `json:"dnsMode"`
	Uid                  uint32     `json:"uid"`
	Process              string     `json:"process"`
	ProcessPath          string     `json:"processPath"`
	UnderlayGeneration   uint64     `json:"-"` // Embedded underlay at outbound dial entry.
	AndroidLANInbound    bool       `json:"-"` // Set only by the embedded sharing listener.
	AndroidOwnerVerified bool       `json:"-"`
	SpecialProxy         string     `json:"specialProxy"`
	SpecialRules         string     `json:"specialRules"`
	RemoteDst            string     `json:"remoteDestination"`
	DSCP                 uint8      `json:"dscp"`
	// Route-resolution evidence is written only after the real Mihomo rule match
	// and before outbound dial. It intentionally omits the raw rule payload.
	RouteResolutionKind  string `json:"routeResolutionKind,omitempty"`
	RouteResolutionMode  string `json:"routeResolutionMode,omitempty"`
	RouteOriginalAdapter string `json:"routeOriginalAdapter,omitempty"`
	RouteRuleFingerprint string `json:"routeRuleFingerprint,omitempty"`
	// Display-only attribution recorded when the selected connection is tracked.
	RouteSource       string `json:"routeSource,omitempty"`
	RouteChangeReason string `json:"routeChangeReason,omitempty"`
	RouteGrantSHA256  string `json:"routeGrantSha256,omitempty"`
	// Display evidence only. No identities, authority, or rankings are derived
	// from these fields, even when the chosen exit matches the original.
	RouteSelectionBasis         string `json:"routeSelectionBasis,omitempty"`
	RouteCandidateCount         uint8  `json:"routeCandidateCount,omitempty"`
	RouteDirectCandidate        bool   `json:"routeDirectCandidate,omitempty"`
	RouteDirectRaced            bool   `json:"routeDirectRaced,omitempty"`
	RouteServerHelloUS          int64  `json:"routeServerHelloUs,omitempty"`
	RouteDirectMissingIPVersion uint8  `json:"routeDirectMissingIpVersion,omitempty"`
	RouteTLSRaceSkip            string `json:"routeTLSRaceSkip,omitempty"`
	RouteSelectionDetail        string `json:"routeSelectionDetail,omitempty"`
	RoutePriorDeliveryGapMS     uint32 `json:"routePriorDeliveryGapMs,omitempty"`
	// Read-only receipt for this exact scoped attempt. Never serialized.
	RecordedStallFallback func() bool `json:"-"`
	// Structural authority is captured across the real match, never supplied by
	// an observer after matching. Zero means a publication overlapped the match.
	RouteAuthorityEpoch         uint64 `json:"routeAuthorityEpoch,omitempty"`
	RouteAuthorityRuleRevision  string `json:"routeAuthorityRuleRevision,omitempty"`
	RouteAuthorityProxyRevision string `json:"routeAuthorityProxyRevision,omitempty"`
	RouteRuleSpace              string `json:"routeRuleSpace,omitempty"`
	RouteRuleIndex              uint32 `json:"routeRuleIndex,omitempty"`
	RouteRuleIndexKnown         bool   `json:"routeRuleIndexKnown,omitempty"`
	// These describe the existing match-time Unwrap traversal, not a frozen
	// final dial node. Dynamic groups may choose differently at dial time.
	RouteMatchedAdapter                                    string                   `json:"routeMatchedAdapter,omitempty"`
	RouteMatchedAdapterKind                                string                   `json:"routeMatchedAdapterKind,omitempty"`
	RouteMatchedAdapterDisposition                         string                   `json:"routeMatchedAdapterDisposition,omitempty"`
	RoutePlanRecommendedAdapter                            string                   `json:"routePlanRecommendedAdapter,omitempty"`
	RoutePlanSecondaryAdapter                              string                   `json:"routePlanSecondaryAdapter,omitempty"`
	RoutePlanFallbackAdapters                              []string                 `json:"routePlanFallbackAdapters,omitempty"`
	RoutePlanWinnerAdapter                                 string                   `json:"routePlanWinnerAdapter,omitempty"`
	RoutePlanFailedAdapters                                []string                 `json:"routePlanFailedAdapters,omitempty"`
	RoutePlanIdentity                                      string                   `json:"routePlanIdentity,omitempty"`
	RoutePlanValidUntilUnixMS                              int64                    `json:"routePlanValidUntilUnixMs,omitempty"`
	RoutePlanEnforced                                      bool                     `json:"routePlanEnforced,omitempty"`
	RoutePlanSourceBound                                   bool                     `json:"routePlanSourceBound,omitempty"`
	RouteCatalogIdentitySHA256                             string                   `json:"routeCatalogIdentitySha256,omitempty"`
	RouteTemplateIdentitySHA256                            string                   `json:"routeTemplateIdentitySha256,omitempty"`
	RoutePersistentRecordID                                string                   `json:"routePersistentRecordId,omitempty"`
	RoutePersistentRecordRevision                          uint64                   `json:"routePersistentRecordRevision,omitempty"`
	RoutePersistentExecutionSHA256                         string                   `json:"routePersistentExecutionSha256,omitempty"`
	RoutePersistentRoutesEpoch                             uint64                   `json:"routePersistentRoutesEpoch,omitempty"`
	RoutePersistentAdmission                               PersistentRouteAdmission `json:"-"`
	RouteTransferTrialAdmission                            TransferTrialAdmission   `json:"-"`
	RouteTransferPathAdmission                             TransferPathAdmission    `json:"-"`
	RouteTransferTrialIdentitySHA256                       string                   `json:"routeTransferTrialIdentitySha256,omitempty"`
	RouteSelectionKind                                     string                   `json:"routeSelectionKind,omitempty"`
	RouteTemporaryRecordID                                 string                   `json:"routeTemporaryRecordId,omitempty"`
	RouteTemporaryRecordRevision                           uint64                   `json:"routeTemporaryRecordRevision,omitempty"`
	RouteTemporaryExecutionSHA256                          string                   `json:"routeTemporaryExecutionSha256,omitempty"`
	RouteTemporaryRoutesEpoch                              uint64                   `json:"routeTemporaryRoutesEpoch,omitempty"`
	RouteTemporaryAdmission                                TemporaryRouteAdmission  `json:"-"`
	RouteFixedRecordID                                     string                   `json:"routeFixedRecordId,omitempty"`
	RouteFixedExecutionIdentitySHA256                      string                   `json:"routeFixedExecutionIdentitySha256,omitempty"`
	RouteFixedOperationIdentitySHA256                      string                   `json:"routeFixedOperationIdentitySha256,omitempty"`
	RouteFixedAdmission                                    FixedRouteAdmission      `json:"-"`
	RouteScopedExecution                                   ScopedExecutionGuard     `json:"-"`
	RoutePlanGeneration                                    uint64                   `json:"routePlanGeneration,omitempty"`
	RouteOwnerEpoch                                        string                   `json:"routeOwnerEpoch,omitempty"`
	RouteAttemptID                                         string                   `json:"routeAttemptId,omitempty"`
	RouteAttemptOwnerEpoch                                 string                   `json:"routeAttemptOwnerEpoch,omitempty"`
	RouteTargetScopeIdentity                               string                   `json:"routeTargetScopeIdentity,omitempty"`
	RouteTargetScopeEpoch                                  uint64                   `json:"routeTargetScopeEpoch,omitempty"`
	RouteTargetEpoch                                       uint64                   `json:"routeTargetEpoch,omitempty"`
	RouteTargetTerminalCNAME, RouteTargetTerminalCaptureID string                   `json:"-"`
	RouteTargetHostSource                                  string                   `json:"routeTargetHostSource,omitempty"`
	RouteTargetHostConfidence                              string                   `json:"routeTargetHostConfidence,omitempty"`
	RouteTargetDNSValidUntilUnixMS                         int64                    `json:"routeTargetDnsValidUntilUnixMs,omitempty"`
	RouteTargetOriginalIP                                  string                   `json:"routeTargetOriginalIP,omitempty"`
	RouteTargetDestinationIsFakeIP                         bool                     `json:"routeTargetDestinationIsFakeIP,omitempty"`
	RoutePlanHedgeDelayMS                                  uint32                   `json:"routePlanHedgeDelayMs,omitempty"`
	RoutePlanApplied                                       bool                     `json:"routePlanApplied,omitempty"`
	RoutePlanHedged                                        bool                     `json:"routePlanHedged,omitempty"`

	// Pure removes the dialing host for address-pinned routes. Keep the
	// target evidence as a separate value so candidate clones cannot turn a
	// domain observation into an IP observation or borrow later DNS facts.
	routeTargetIdentity         RouteTargetIdentity
	routeTargetIdentityCaptured bool
	// Fixed-address diagnostics retain the original group-selection key even
	// though leaf adapters must receive an IP destination instead of a hostname.
	dialSelectionHost string

	RawSrcAddr net.Addr `json:"-"`
	RawDstAddr net.Addr `json:"-"`
	// Only domain rule
	SniffHost string `json:"sniffHost"`
}

func (m *Metadata) RemoteAddress() string {
	return net.JoinHostPort(m.String(), strconv.FormatUint(uint64(m.DstPort), 10))
}

// WithFixedDialAddress freezes only the outbound destination. It grants no
// routing permission; the caller must validate the address and current rules.
func (m *Metadata) WithFixedDialAddress(address netip.Addr) *Metadata {
	copyM := *m
	copyM.dialSelectionHost = m.DialSelectionHost()
	copyM.routeTargetIdentity = m.RouteTargetIdentity()
	copyM.routeTargetIdentityCaptured = true
	copyM.Host, copyM.SniffHost, copyM.DstIP = "", "", address
	return &copyM
}

// DialSelectionHost preserves configured group hashing for fixed-address
// diagnostics. Ordinary traffic continues to use the original Host field.
func (m *Metadata) DialSelectionHost() string {
	if m.dialSelectionHost != "" {
		return m.dialSelectionHost
	}
	return m.Host
}

func (m *Metadata) SourceAddress() string {
	return net.JoinHostPort(m.SrcIP.String(), strconv.FormatUint(uint64(m.SrcPort), 10))
}

func (m *Metadata) SourceAddrPort() netip.AddrPort {
	return netip.AddrPortFrom(m.SrcIP.Unmap(), m.SrcPort)
}

func (m *Metadata) SourceDetail() string {
	if m.Type == INNER {
		return fmt.Sprintf("%s", MihomoName)
	}

	switch {
	case m.Process != "" && m.Uid != 0:
		return fmt.Sprintf("%s(%s, uid=%d)", m.SourceAddress(), m.Process, m.Uid)
	case m.Uid != 0:
		return fmt.Sprintf("%s(uid=%d)", m.SourceAddress(), m.Uid)
	case m.Process != "":
		return fmt.Sprintf("%s(%s)", m.SourceAddress(), m.Process)
	default:
		return fmt.Sprintf("%s", m.SourceAddress())
	}
}

func (m *Metadata) SourceValid() bool {
	return m.SrcPort != 0 && m.SrcIP.IsValid()
}

func (m *Metadata) AddrType() AddrType {
	switch true {
	case m.Host != "" || !m.DstIP.IsValid():
		return AtypDomainName
	case m.DstIP.Is4():
		return AtypIPv4
	default:
		return AtypIPv6
	}
}

func (m *Metadata) Resolved() bool {
	return m.DstIP.IsValid()
}

func (m *Metadata) RuleHost() string {
	if len(m.SniffHost) == 0 {
		return m.Host
	} else {
		return m.SniffHost
	}
}

// Pure is used to solve unexpected behavior
// when dialing proxy connection in DNSMapping mode.
func (m *Metadata) Pure() *Metadata {
	if (m.DNSMode == DNSMapping || m.DNSMode == DNSHosts) && m.DstIP.IsValid() {
		copyM := *m
		copyM.routeTargetIdentity = m.RouteTargetIdentity()
		copyM.routeTargetIdentityCaptured = true
		copyM.Host = ""
		return &copyM
	}

	return m
}

// RouteTargetIdentity is observation provenance, never a dialing address.
// DestinationIP deliberately remains on Metadata: only the actual candidate
// address may establish where an attempt is being sent.
type RouteTargetIdentity struct {
	Host                string
	HostSource          string
	HostConfidence      string
	DNSValidUntilUnixMS int64
	OriginalIP          string
	DestinationIsFakeIP bool
}

func (m *Metadata) RouteTargetIdentity() RouteTargetIdentity {
	if m.routeTargetIdentityCaptured {
		return m.routeTargetIdentity
	}
	host := m.Host
	// Native successful TCP sniffing annotates this occurrence separately
	// from its dialing Host. An unverified SniffHost alone is not evidence.
	if m.NetWork == TCP && m.RouteTargetHostSource == "sniffed" && m.RouteTargetHostConfidence == "observed" && m.SniffHost != "" {
		host = m.SniffHost
	}
	return RouteTargetIdentity{Host: host, HostSource: m.RouteTargetHostSource,
		HostConfidence: m.RouteTargetHostConfidence, DNSValidUntilUnixMS: m.RouteTargetDNSValidUntilUnixMS,
		OriginalIP: m.RouteTargetOriginalIP, DestinationIsFakeIP: m.RouteTargetDestinationIsFakeIP}
}

func (m *Metadata) Clone() *Metadata {
	copyM := *m
	return &copyM
}

func (m *Metadata) AddrPort() netip.AddrPort {
	return netip.AddrPortFrom(m.DstIP.Unmap(), m.DstPort)
}

func (m *Metadata) UDPAddr() *net.UDPAddr {
	if m.NetWork != UDP || !m.DstIP.IsValid() {
		return nil
	}
	return net.UDPAddrFromAddrPort(m.AddrPort())
}

func (m *Metadata) String() string {
	if m.Host != "" {
		return m.Host
	} else if m.DstIP.IsValid() {
		return m.DstIP.String()
	} else {
		return "<nil>"
	}
}

func (m *Metadata) Valid() bool {
	return m.Host != "" || m.DstIP.IsValid()
}

func (m *Metadata) SetRemoteAddr(addr net.Addr) error {
	if addr == nil {
		return nil
	}
	if rawAddr, ok := addr.(interface{ RawAddr() net.Addr }); ok {
		if rawAddr := rawAddr.RawAddr(); rawAddr != nil {
			if err := m.SetRemoteAddr(rawAddr); err == nil {
				return nil
			}
		}
	}
	if addr, ok := addr.(interface{ AddrPort() netip.AddrPort }); ok { // *net.TCPAddr, *net.UDPAddr, M.Socksaddr
		if addrPort := addr.AddrPort(); addrPort.Port() != 0 {
			m.DstPort = addrPort.Port()
			if addrPort.IsValid() { // sing's M.Socksaddr maybe return an invalid AddrPort if it's a DomainName
				m.DstIP = addrPort.Addr().Unmap()
				return nil
			} else {
				if addr, ok := addr.(interface{ AddrString() string }); ok { // must be sing's M.Socksaddr
					m.Host = addr.AddrString() // actually is M.Socksaddr.Fqdn
					return nil
				}
			}
		}
	}
	return m.SetRemoteAddress(addr.String())
}

func (m *Metadata) SetRemoteAddress(rawAddress string) error {
	host, port, err := net.SplitHostPort(rawAddress)
	if err != nil {
		return err
	}

	var uint16Port uint16
	if port, err := strconv.ParseUint(port, 10, 16); err == nil {
		uint16Port = uint16(port)
	}

	if ip, err := netip.ParseAddr(host); err != nil {
		m.Host = host
		m.DstIP = netip.Addr{}
	} else {
		m.Host = ""
		m.DstIP = ip.Unmap()
	}
	m.DstPort = uint16Port

	return nil
}

func (m *Metadata) SwapSrcDst() {
	m.SrcIP, m.DstIP = m.DstIP, m.SrcIP
	m.SrcPort, m.DstPort = m.DstPort, m.SrcPort
	m.SrcIPASN, m.DstIPASN = m.DstIPASN, m.SrcIPASN
	m.SrcGeoIP, m.DstGeoIP = m.DstGeoIP, m.SrcGeoIP
}
