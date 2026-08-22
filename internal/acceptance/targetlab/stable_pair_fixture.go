package targetlab

import (
	"crypto/sha256"
	"crypto/tls"
	"crypto/x509"
	"encoding/hex"
	"encoding/json"
	"encoding/pem"
	"errors"
	"fmt"
	"net"
	"strings"
)

// StablePairPlan is fixture-only. All three fresh namespaces share its exact
// public identity/material. PrivateKeyPEM is NEVER serialized in manifest/YAML.
type StablePairPlan struct {
	Version                                                   int    `json:"version"`
	PairID                                                    string `json:"pair_id"`
	Address                                                   string `json:"address"`
	BusinessPublic, BusinessPrivate, BusinessRefusal          int
	CalibrationPublic, CalibrationPrivate, CalibrationRefusal int
	Proxy, DNS                                                int
	CAPEM                                                     string `json:"ca_pem"`
	CertificatePEM                                            string `json:"certificate_pem"`
	PrivateKeyPEM                                             string `json:"-"`
	CASHA256, LeafSHA256                                      string
}

func StablePairID(global, scenario string, block int) (string, error) {
	if !requestID.MatchString("req-"+global+global) || len(global) != 16 || block < 1 || block > 20 ||
		scenario != "E1" && scenario != "E2" && scenario != "E3" {
		return "", errors.New("invalid fixed pair identity")
	}
	sum := sha256.Sum256([]byte(fmt.Sprintf("%s/%s/%d", global, scenario, block)))
	return hex.EncodeToString(sum[:])[:16], nil
}

func stablePairHosts(pair string) []string {
	hosts := []string{}
	for _, scope := range []string{"business", "calibration"} {
		for _, name := range []string{"alpha", "beta", "health", "gamma", "delta"} {
			hosts = append(hosts, name+"."+scope+"."+pair+".targetlab.test")
		}
	}
	return hosts
}

// Parent calls exactly ONCE per pair before any measured child. Child startup
// only validates/loads this material, never silently generates replacement CA.
func NewStablePairPlan(pair string) (*StablePairPlan, error) {
	if len(pair) != 16 || strings.ToLower(pair) != pair {
		return nil, errors.New("invalid pair")
	}
	if _, err := hex.DecodeString(pair); err != nil {
		return nil, err
	}
	cert, ca, err := certificate(stablePairHosts(pair))
	if err != nil {
		return nil, err
	}
	key, err := x509.MarshalPKCS8PrivateKey(cert.PrivateKey)
	if err != nil {
		return nil, err
	}
	leaf := pem.EncodeToMemory(&pem.Block{Type: "CERTIFICATE", Bytes: cert.Certificate[0]})
	plan := &StablePairPlan{Version: 2, PairID: pair, Address: "198.51.100.20", BusinessPublic: 8443, BusinessPrivate: 8444, BusinessRefusal: 8445,
		CalibrationPublic: 9443, CalibrationPrivate: 9444, CalibrationRefusal: 9445, Proxy: 3128, DNS: 1053, CAPEM: string(ca), CertificatePEM: string(leaf),
		PrivateKeyPEM: string(pem.EncodeToMemory(&pem.Block{Type: "PRIVATE KEY", Bytes: key}))}
	caBlock, _ := pem.Decode(ca)
	if caBlock == nil || caBlock.Type != "CERTIFICATE" {
		return nil, errors.New("generated CA is unavailable")
	}
	plan.CASHA256 = hash(caBlock.Bytes)
	plan.LeafSHA256 = hash(cert.Certificate[0])
	_, err = plan.validate()
	return plan, err
}

func (p *StablePairPlan) validate() (tls.Certificate, error) {
	fail := func() (tls.Certificate, error) {
		return tls.Certificate{}, errors.New("stable fixture identity/material/endpoint mismatch")
	}
	if p == nil || p.Version != 2 || p.Address != "198.51.100.20" || len(p.PairID) != 16 || strings.ToLower(p.PairID) != p.PairID {
		return fail()
	}
	if _, err := hex.DecodeString(p.PairID); err != nil {
		return fail()
	}
	if p.BusinessPublic != 8443 || p.BusinessPrivate != 8444 || p.BusinessRefusal != 8445 || p.CalibrationPublic != 9443 ||
		p.CalibrationPrivate != 9444 || p.CalibrationRefusal != 9445 || p.Proxy != 3128 || p.DNS != 1053 {
		return fail()
	}
	cert, err := validateFixtureTLSMaterial(fixtureTLSMaterial{p.PairID, p.CAPEM, p.CertificatePEM, p.PrivateKeyPEM, p.CASHA256, p.LeafSHA256})
	if err != nil {
		return fail()
	}
	return cert, nil
}

func (p *StablePairPlan) PublicSHA256() (string, error) {
	if _, err := p.validate(); err != nil {
		return "", err
	}
	bytes, err := json.Marshal(p)
	if err != nil {
		return "", err
	}
	return hash(bytes), nil
}

// Config integration keeps the default random launcher behavior untouched.
func validateStableConfig(config Config) error {
	if config.Stable == nil {
		return nil
	}
	if config.EnableExtended || config.EnableDownloads || config.ProtocolProxyAliasIPv4 != "" ||
		config.ListenIP != config.Stable.Address || config.AdvertiseIP != config.Stable.Address {
		return errors.New("partial stable fixture is forbidden")
	}
	if err := validateStableEnvironment(); err != nil {
		return err
	}
	_, err := config.Stable.validate()
	return err
}

// Fixed documentation addresses may only be used inside the driver's closed
// namespace. Normal launchers never accept Stable on a host/public interface.
func validateStableEnvironment() error {
	interfaces, err := net.Interfaces()
	if err != nil || len(interfaces) != 1 || interfaces[0].Name != "lo" {
		return errors.New("stable fixture requires a closed loopback-only namespace")
	}
	addresses, err := interfaces[0].Addrs()
	if err != nil {
		return err
	}
	hasAlias := false
	for _, address := range addresses {
		ip, network, err := net.ParseCIDR(address.String())
		if err != nil {
			return err
		}
		if ip.IsLoopback() {
			continue
		}
		ones, bits := network.Mask.Size()
		if ip.String() != "198.51.100.20" || ones != 32 || bits != 32 {
			return errors.New("unexpected nonlocal address in stable fixture namespace")
		}
		hasAlias = true
	}
	if !hasAlias {
		return errors.New("stable fixture documentation alias is missing")
	}
	return nil
}
func stablePort(config Config, scope, kind string) int {
	if config.Stable == nil {
		return 0
	}
	p := config.Stable
	switch kind {
	case "proxy":
		return p.Proxy
	case "dns":
		return p.DNS
	case "public":
		if scope == "business" {
			return p.BusinessPublic
		}
		return p.CalibrationPublic
	case "private":
		if scope == "business" {
			return p.BusinessPrivate
		}
		return p.CalibrationPrivate
	case "refusal":
		if scope == "business" {
			return p.BusinessRefusal
		}
		return p.CalibrationRefusal
	}
	panic("unknown stable fixture port role")
}
func stableListen(config Config, scope, kind, ip string) (net.Listener, error) {
	return net.Listen("tcp4", net.JoinHostPort(ip, fmt.Sprint(stablePort(config, scope, kind))))
}
