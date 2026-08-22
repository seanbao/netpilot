package targetlab

import (
	"bytes"
	"crypto/tls"
	"crypto/x509"
	"encoding/hex"
	"encoding/json"
	"encoding/pem"
	"errors"
	"fmt"
	"io"
	"net"
	"net/netip"
	"strconv"
	"strings"
)

// PhysicalPairPorts are listener ports, also used unchanged by advertised
// authorities. NAT must explicitly forward the same numeric public ports.
// Private ports are loopback-only backend ports and need no public forwarding.
type PhysicalPairPorts struct {
	BusinessPublic     int `json:"business_public"`
	BusinessPrivate    int `json:"business_private"`
	BusinessRefusal    int `json:"business_refusal"`
	CalibrationPublic  int `json:"calibration_public"`
	CalibrationPrivate int `json:"calibration_private"`
	CalibrationRefusal int `json:"calibration_refusal"`
	Proxy              int `json:"proxy"`
	DNS                int `json:"dns"`
}

type PhysicalPairSpec struct {
	PairID           string            `json:"pair_id"`
	ListenIP         string            `json:"listen_ip"`
	AdvertiseIP      string            `json:"direct_ipv4"`
	OriginIPv4       string            `json:"origin_ipv4"`
	ProxyAdvertiseIP string            `json:"proxy_advertise_ip"`
	DNSAdvertiseIP   string            `json:"dns_advertise_ip"`
	Ports            PhysicalPairPorts `json:"requested_ports"`
	// Zero preserves the original one-second answer and legacy serialized bytes.
	// A nonzero value is chosen before material generation and frozen in the plan.
	DNSAnswerTTLSeconds int    `json:"dns_answer_ttl_seconds,omitempty"`
	DownloadScenario    string `json:"download_scenario,omitempty"`
}

// PhysicalPairPlan is test-tool material, generated once before measured arms.
// Its independent contract permits explicit NAT/LAN controls; StablePairPlan's
// documentation alias and closed namespace restrictions remain unchanged.
type PhysicalPairPlan struct {
	Version        int              `json:"schema_version"`
	Spec           PhysicalPairSpec `json:"spec"`
	CAPEM          string           `json:"ca_pem"`
	CertificatePEM string           `json:"certificate_pem"`
	CASHA256       string           `json:"ca_sha256"`
	LeafSHA256     string           `json:"tls_leaf_sha256"`
	PrivateKeyPEM  string           `json:"-"`
}

func NewPhysicalPairPlan(spec PhysicalPairSpec) (*PhysicalPairPlan, error) {
	if spec.OriginIPv4 == "" && spec.ListenIP != "0.0.0.0" {
		spec.OriginIPv4 = spec.ListenIP
	}
	if spec.ProxyAdvertiseIP == "" {
		spec.ProxyAdvertiseIP = spec.AdvertiseIP
	}
	if spec.DNSAdvertiseIP == "" {
		spec.DNSAdvertiseIP = spec.AdvertiseIP
	}
	if err := validatePhysicalSpec(spec); err != nil {
		return nil, err
	}
	cert, ca, err := certificate(append(stablePairHosts(spec.PairID), physicalDownloadHosts(spec)...))
	if err != nil {
		return nil, err
	}
	key, err := x509.MarshalPKCS8PrivateKey(cert.PrivateKey)
	if err != nil {
		return nil, err
	}
	caBlock, _ := pem.Decode(ca)
	if caBlock == nil {
		return nil, errors.New("physical fixture CA unavailable")
	}
	plan := &PhysicalPairPlan{Version: 1, Spec: spec, CAPEM: string(ca),
		CertificatePEM: string(pem.EncodeToMemory(&pem.Block{Type: "CERTIFICATE", Bytes: cert.Certificate[0]})),
		PrivateKeyPEM:  string(pem.EncodeToMemory(&pem.Block{Type: "PRIVATE KEY", Bytes: key})),
		CASHA256:       hash(caBlock.Bytes), LeafSHA256: hash(cert.Certificate[0])}
	if _, err := plan.validate(); err != nil {
		return nil, err
	}
	return plan, nil
}

// RestorePhysicalPairPlan loads the exact canonical public plan and separate
// owned key. It does not regenerate material, open listeners or alter a plan.
func RestorePhysicalPairPlan(public, private []byte) (*PhysicalPairPlan, error) {
	if len(public) == 0 || len(public) > 64*1024 || len(private) == 0 || len(private) > 16*1024 {
		return nil, errors.New("bounded prepared physical material required")
	}
	var plan PhysicalPairPlan
	decoder := json.NewDecoder(bytes.NewReader(public))
	decoder.DisallowUnknownFields()
	if err := decoder.Decode(&plan); err != nil {
		return nil, errors.New("prepared physical public plan malformed")
	}
	var extra any
	if decoder.Decode(&extra) != io.EOF {
		return nil, errors.New("prepared physical public plan has trailing data")
	}
	canonical, err := json.MarshalIndent(plan, "", "  ")
	if err != nil || !bytes.Equal(append(canonical, '\n'), public) {
		return nil, errors.New("prepared physical plan bytes are not the exact canonical export")
	}
	plan.PrivateKeyPEM = string(private)
	if _, err := plan.validate(); err != nil {
		return nil, err
	}
	return &plan, nil
}

// ExpectedManifest freezes the same public identity Start will publish, without
// binding endpoints. Every role must be explicit; later Start must independently
// prove it obtained these ports and retained these exact bytes and certificates.
func (plan *PhysicalPairPlan) ExpectedManifest() (Manifest, error) {
	if _, err := plan.validate(); err != nil {
		return Manifest{}, err
	}
	for _, port := range []int{plan.Spec.Ports.BusinessPublic, plan.Spec.Ports.BusinessPrivate, plan.Spec.Ports.BusinessRefusal,
		plan.Spec.Ports.CalibrationPublic, plan.Spec.Ports.CalibrationPrivate, plan.Spec.Ports.CalibrationRefusal, plan.Spec.Ports.Proxy, plan.Spec.Ports.DNS} {
		if port == 0 {
			return Manifest{}, errors.New("offline prepare requires all endpoint ports fixed before measured arms")
		}
	}
	manifest := initialManifest(plan.Spec.PairID)
	manifest.EvidenceLevel = "controlled_physical_peer_not_reachability_or_android_acceptance"
	manifest.CA = plan.CAPEM
	manifest.ProxyAddress = net.JoinHostPort(plan.Spec.ProxyAdvertiseIP, strconv.Itoa(plan.Spec.Ports.Proxy))
	manifest.DNSAddress = net.JoinHostPort(plan.Spec.DNSAdvertiseIP, strconv.Itoa(plan.Spec.Ports.DNS))
	manifest.DNSAnswerTTLSeconds = plan.Spec.DNSAnswerTTLSeconds
	manifest.DownloadScenario = plan.Spec.DownloadScenario
	for _, scope := range []string{"business", "calibration"} {
		for _, name := range []string{"alpha", "beta", "health", "gamma", "delta"} {
			port, condition := plan.Spec.Ports.port(scope, "public"), "both"
			if name == "alpha" {
				condition = "direct_only"
			}
			if name == "beta" {
				port, condition = plan.Spec.Ports.port(scope, "refusal"), "proxy_only"
			}
			target := Target{Name: name, Scope: scope, Condition: condition,
				URL: "https://" + net.JoinHostPort(name+"."+scope+"."+plan.Spec.PairID+".targetlab.test", strconv.Itoa(port))}
			manifest.Targets = append(manifest.Targets, target)
			if name == "health" && scope == "business" {
				manifest.HealthURL = target.URL + "/v1/health"
			}
		}
	}
	if plan.Spec.DownloadScenario != "" {
		for _, scope := range []string{"business", "calibration"} {
			for _, name := range []string{"download", "download-proxy-only"} {
				condition, _, _, _ := physicalDownloadScene(plan.Spec.DownloadScenario)
				port := plan.Spec.Ports.port(scope, "public")
				if name == "download-proxy-only" {
					port, condition = plan.Spec.Ports.port(scope, "refusal"), "proxy_only"
				}
				target := Target{Name: name, Scope: scope, Condition: condition, URL: "https://" + net.JoinHostPort(name+"."+scope+"."+plan.Spec.PairID+".targetlab.test", strconv.Itoa(port))}
				manifest.DownloadTargets = append(manifest.DownloadTargets, physicalDownloadDestination(target, plan.Spec.DownloadScenario).target)
			}
		}
	}
	return manifest, nil
}

// PhysicalAdvertiseIPv4 validates a positive target's declaration only. It
// neither installs an address/route nor proves reachability or path conditions.
func PhysicalAdvertiseIPv4(raw string) error {
	address, err := physicalIPv4(raw, false)
	if err != nil || !address.IsGlobalUnicast() || address.IsPrivate() || address.IsLoopback() || address.IsLinkLocalUnicast() {
		return errors.New("physical positive target requires a nonlocal IPv4 declaration")
	}
	for _, prefix := range []string{"0.0.0.0/8", "100.64.0.0/10", "192.0.0.0/24", "192.0.2.0/24", "192.88.99.0/24", "198.18.0.0/15", "198.51.100.0/24", "203.0.113.0/24", "240.0.0.0/4"} {
		if netip.MustParsePrefix(prefix).Contains(address) {
			return errors.New("physical positive target cannot use a reserved or documentation address")
		}
	}
	return nil
}

func physicalIPv4(raw string, wildcard bool) (netip.Addr, error) {
	address, err := netip.ParseAddr(raw)
	if err != nil || !address.Is4() || address.String() != raw || address.IsMulticast() || (!wildcard && address.IsUnspecified()) {
		return netip.Addr{}, errors.New("physical fixture requires canonical literal IPv4 addresses")
	}
	return address, nil
}

func validatePhysicalSpec(spec PhysicalPairSpec) error {
	if spec.DownloadScenario != "" && !PhysicalDownloadScenarioSupported(spec.DownloadScenario) {
		return errors.New("unsupported physical download scenario")
	}
	if spec.DNSAnswerTTLSeconds < 0 || spec.DNSAnswerTTLSeconds > 60 {
		return errors.New("physical DNS answer TTL must be omitted or within1..60seconds")
	}
	if len(spec.PairID) != 16 || strings.ToLower(spec.PairID) != spec.PairID {
		return errors.New("physical fixture needs an exact16hex pair identity")
	}
	if _, err := hex.DecodeString(spec.PairID); err != nil {
		return errors.New("physical fixture pair identity is malformed")
	}
	listen, err := physicalIPv4(spec.ListenIP, true)
	if err != nil {
		return err
	}
	origin, err := physicalIPv4(spec.OriginIPv4, false)
	if err != nil || (!listen.IsUnspecified() && listen != origin) {
		return errors.New("physical origin must identify the concrete receiving listener address")
	}
	if err := PhysicalAdvertiseIPv4(spec.AdvertiseIP); err != nil {
		return err
	}
	for _, address := range []string{spec.ProxyAdvertiseIP, spec.DNSAdvertiseIP} {
		value, err := physicalIPv4(address, false)
		if err != nil || value.IsLoopback() {
			return errors.New("physical control endpoints require explicit non-loopback IPv4; LAN is allowed")
		}
	}
	ports := []int{spec.Ports.BusinessPublic, spec.Ports.BusinessPrivate, spec.Ports.BusinessRefusal,
		spec.Ports.CalibrationPublic, spec.Ports.CalibrationPrivate, spec.Ports.CalibrationRefusal, spec.Ports.Proxy, spec.Ports.DNS}
	for _, port := range ports {
		if port < 0 || port > 65535 {
			return errors.New("physical listener port is outside0..65535")
		}
	}
	// Distinct explicit TCP roles avoid hidden cross-scope/listener collisions.
	seen := map[int]bool{}
	for _, port := range ports[:7] {
		if port != 0 && seen[port] {
			return errors.New("physical TCP listener roles require distinct explicit ports")
		}
		seen[port] = port != 0
	}
	if spec.AdvertiseIP != spec.OriginIPv4 {
		for _, port := range []int{spec.Ports.BusinessPublic, spec.Ports.BusinessRefusal, spec.Ports.CalibrationPublic, spec.Ports.CalibrationRefusal} {
			if port == 0 {
				return errors.New("NAT public endpoints require explicit same-number forwarded listener ports")
			}
		}
	}
	if spec.ProxyAdvertiseIP != spec.OriginIPv4 && spec.Ports.Proxy == 0 || spec.DNSAdvertiseIP != spec.OriginIPv4 && spec.Ports.DNS == 0 {
		return errors.New("translated control endpoints require explicit frozen listener ports")
	}
	return nil
}

func (plan *PhysicalPairPlan) validate() (tls.Certificate, error) {
	fail := func() (tls.Certificate, error) {
		return tls.Certificate{}, errors.New("physical fixture material or frozen identity changed")
	}
	if plan == nil || plan.Version != 1 || validatePhysicalSpec(plan.Spec) != nil {
		return fail()
	}
	cert, err := validateFixtureTLSMaterial(fixtureTLSMaterial{plan.Spec.PairID, plan.CAPEM, plan.CertificatePEM,
		plan.PrivateKeyPEM, plan.CASHA256, plan.LeafSHA256}, physicalDownloadHosts(plan.Spec)...)
	if err != nil {
		return fail()
	}
	return cert, nil
}

func validatePhysicalConfig(config Config) error {
	if config.Physical == nil {
		return nil
	}
	if config.Stable != nil || config.EnableExtended || config.EnableDownloads || config.ProtocolProxyAliasIPv4 != "" ||
		config.ListenIPv6 != "" || config.AdvertiseIPv6 != "" || config.ListenIP != config.Physical.Spec.ListenIP ||
		config.AdvertiseIP != config.Physical.Spec.AdvertiseIP {
		return errors.New("physical pair cannot mix fixture contracts, addresses or additional protocols")
	}
	_, err := config.Physical.validate()
	return err
}

func labPort(config Config, scope, kind string) int {
	if config.Physical == nil {
		return stablePort(config, scope, kind)
	}
	return config.Physical.Spec.Ports.port(scope, kind)
}

func labListen(config Config, scope, kind, address string) (net.Listener, error) {
	if config.Physical == nil {
		return stableListen(config, scope, kind, address)
	}
	return net.Listen("tcp4", net.JoinHostPort(address, strconv.Itoa(labPort(config, scope, kind))))
}

func (ports PhysicalPairPorts) port(scope, kind string) int {
	switch kind {
	case "proxy":
		return ports.Proxy
	case "dns":
		return ports.DNS
	case "public":
		if scope == "business" {
			return ports.BusinessPublic
		}
		return ports.CalibrationPublic
	case "private":
		if scope == "business" {
			return ports.BusinessPrivate
		}
		return ports.CalibrationPrivate
	case "refusal":
		if scope == "business" {
			return ports.BusinessRefusal
		}
		return ports.CalibrationRefusal
	}
	panic("unknown physical fixture port role")
}

func (lab *Lab) recordPhysicalPort(scope, kind string, port int) {
	if lab.physicalPorts == nil {
		return
	}
	ports := lab.physicalPorts
	switch kind {
	case "proxy":
		ports.Proxy = port
	case "dns":
		ports.DNS = port
	case "public":
		if scope == "business" {
			ports.BusinessPublic = port
		} else {
			ports.CalibrationPublic = port
		}
	case "private":
		if scope == "business" {
			ports.BusinessPrivate = port
		} else {
			ports.CalibrationPrivate = port
		}
	case "refusal":
		if scope == "business" {
			ports.BusinessRefusal = port
		} else {
			ports.CalibrationRefusal = port
		}
	default:
		panic("unknown physical fixture port role")
	}
}

// PhysicalPorts returns the exact bound endpoint roles after Start completed.
// It neither rebinds ports nor creates a routing or reachability claim.
func (lab *Lab) PhysicalPorts() (PhysicalPairPorts, error) {
	if lab == nil || lab.physicalPorts == nil {
		return PhysicalPairPorts{}, fmt.Errorf("not a physical pair")
	}
	return *lab.physicalPorts, nil
}
